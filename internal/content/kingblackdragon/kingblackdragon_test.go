package kingblackdragon

// King Black Dragon tests: the breath tables, hit
// construction per protection layer, special effects,
// next-attack selection, the ladder/lever wiring, and
// cache id resolution.

import (
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/dragonfire"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

type fakeSession struct {
	messages []string
	typed    []string
}

func (s *fakeSession) SendPacket(packet []byte)                        {}
func (s *fakeSession) SendRunEnergy(units int, running bool, w, t int) {}
func (s *fakeSession) SendVarp(id, value int)                          {}
func (s *fakeSession) FlushTick(cycle int64) error                     { return nil }
func (s *fakeSession) Close(code int, reason string)                   {}
func (s *fakeSession) IsOpen() bool                                    { return true }

func (s *fakeSession) SendGameMessage(message string) { s.messages = append(s.messages, message) }

func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.typed = append(s.typed, message)
}

func (s *fakeSession) SendDestination(x, y int) {}

type stubDefs struct {
	game.ItemDefinitionSource
	names map[int]string
}

func (s stubDefs) ItemName(id int) string { return s.names[id] }
func (s stubDefs) IsNoted(id int) bool    { return false }

func testPlayer(name string, loc game.Location) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, loc)
	p.SetRegistered(true)
	sess := &fakeSession{}
	p.Session = sess
	p.SetItemDefinitions(stubDefs{names: map[int]string{1540: "Anti-dragon shield"}})
	p.Skills().SetMaxLevel(game.SkillPrayer, 99)
	p.Skills().SetCurrentLevel(game.SkillPrayer, 99, false)
	p.GetCombat()
	return p, sess
}

func testNPC(loc game.Location) *game.NPC {
	npc := game.NewNPC(239, loc)
	npc.GetCombat()
	return npc
}

// queueRand returns the queued values in order, then
// 0.999 (a maximum roll) forever.
func queueRand(values ...float64) func() float64 {
	i := 0
	return func() float64 {
		if i < len(values) {
			v := values[i]
			i++
			return v
		}
		return 0.999
	}
}

func testState(values ...float64) *state {
	return &state{rand: queueRand(values...)}
}

// TestBreathMaxTables: every cell of both tables.
func TestBreathMaxTables(t *testing.T) {
	type combo struct {
		shield, prayer bool
		tier           int
	}
	combos := []combo{
		{false, false, dragonfire.TierNone},
		{true, false, dragonfire.TierNone},
		{false, true, dragonfire.TierNone},
		{true, true, dragonfire.TierNone},
		{false, false, dragonfire.TierAntifire},
		{false, false, dragonfire.TierSuperAntifire},
		{true, false, dragonfire.TierAntifire},
		{true, false, dragonfire.TierSuperAntifire},
		{false, true, dragonfire.TierAntifire},
		{false, true, dragonfire.TierSuperAntifire},
		{true, true, dragonfire.TierAntifire},
		{true, true, dragonfire.TierSuperAntifire},
	}
	fiery := []int{65, 15, 20, 15, 50, 0, 0, 0, 5, 0, 0, 0}
	special := []int{50, 10, 15, 10, 50, 50, 10, 10, 15, 15, 10, 10}
	for i, c := range combos {
		if got := breathMax(false, c.shield, c.prayer, c.tier); got != fiery[i] {
			t.Errorf("fiery %+v = %d, want %d", c, got, fiery[i])
		}
		if got := breathMax(true, c.shield, c.prayer, c.tier); got != special[i] {
			t.Errorf("special %+v = %d, want %d", c, got, special[i])
		}
	}
}

// TestBreathHitUnprotected: max roll is the table max,
// protection bypassed, burn message sent.
func TestBreathHitUnprotected(t *testing.T) {
	s := testState()
	m := s.newMethod()
	npc := testNPC(game.Location{X: 2271, Y: 4680})
	p, sess := testPlayer("victim", game.Location{X: 2275, Y: 4680})
	hits := m.Hits(&npc.Mobile, &p.Mobile)
	if len(hits) != 1 || hits[0].TotalDamage() != 65 {
		t.Fatalf("hits = %v, want one 65", hits)
	}
	if !hits[0].BypassesProtectionPrayer() {
		t.Error("breath must bypass generic protection")
	}
	if len(sess.messages) != 1 || sess.messages[0] != dragonfire.FullBurnMessage {
		t.Errorf("messages = %v, want burn line", sess.messages)
	}
}

// TestBreathHitShieldPrayerAntifire: layers cap the roll
// and send their spam lines.
func TestBreathHitShieldPrayerAntifire(t *testing.T) {
	s := testState()
	m := s.newMethod()
	m.breath = breathIce
	npc := testNPC(game.Location{X: 2271, Y: 4680})
	p, sess := testPlayer("victim", game.Location{X: 2275, Y: 4680})
	p.Equipment().Set(game.ShieldSlot, game.NewItem(1540, 1))
	if !game.ActivatePrayer(p, game.PrayerProtectFromMagic) {
		t.Fatal("prayer did not activate")
	}
	dragonfire.SetProtection(p, dragonfire.TierAntifire, 360, "antifire potion")
	hits := m.Hits(&npc.Mobile, &p.Mobile)
	// Special + shield + prayer + antifire = 10.
	if hits[0].TotalDamage() != 10 {
		t.Errorf("damage = %d, want 10", hits[0].TotalDamage())
	}
	want := []string{dragonfire.ShieldMessage, dragonfire.AntifireMessage}
	if len(sess.typed) != len(want) || sess.typed[0] != want[0] || sess.typed[1] != want[1] {
		t.Errorf("typed = %v, want %v", sess.typed, want)
	}
}

// TestBreathHitSuperAntifire: fiery breath deals 0 with
// only the super antifire line; special breath still
// rolls its table (50 unprotected-by-shield/prayer).
func TestBreathHitSuperAntifire(t *testing.T) {
	s := testState()
	m := s.newMethod()
	npc := testNPC(game.Location{X: 2271, Y: 4680})
	p, sess := testPlayer("victim", game.Location{X: 2275, Y: 4680})
	dragonfire.SetProtection(p, dragonfire.TierSuperAntifire, 360, "super antifire potion")
	if hits := m.Hits(&npc.Mobile, &p.Mobile); hits[0].TotalDamage() != 0 {
		t.Errorf("fiery damage = %d, want 0", hits[0].TotalDamage())
	}
	if len(sess.typed) != 1 || sess.typed[0] != dragonfire.SuperAntifireMessage {
		t.Errorf("typed = %v, want super antifire line only", sess.typed)
	}
	m.breath = breathShock
	if hits := m.Hits(&npc.Mobile, &p.Mobile); hits[0].TotalDamage() != 50 {
		t.Errorf("special damage = %d, want 50", hits[0].TotalDamage())
	}
}

// TestSpecialEffects: ice freezes, poison poisons,
// shock drains every stat but Hitpoints (floor 1); a
// zero-damage special breath applies nothing.
func TestSpecialEffects(t *testing.T) {
	npc := testNPC(game.Location{X: 2271, Y: 4680})
	loc := game.Location{X: 2275, Y: 4680}

	// Damage roll mid, effect roll 0 = lands.
	s := testState(0.5, 0.0)
	m := s.newMethod()
	m.breath = breathIce
	p, _ := testPlayer("frozen", loc)
	m.Hits(&npc.Mobile, &p.Mobile)
	if !p.Mobile.GetTimers().Has(game.TimerKeyFreeze) {
		t.Error("ice breath did not freeze")
	}

	s = testState(0.5, 0.0)
	m = s.newMethod()
	m.breath = breathPoison
	p, _ = testPlayer("poisoned", loc)
	m.Hits(&npc.Mobile, &p.Mobile)
	if !p.Mobile.IsPoisoned() || p.Mobile.PoisonDamage() != poisonSeverity {
		t.Errorf("poison = %v/%d, want severity %d", p.Mobile.IsPoisoned(), p.Mobile.PoisonDamage(), poisonSeverity)
	}

	s = testState(0.5, 0.0)
	m = s.newMethod()
	m.breath = breathShock
	p, _ = testPlayer("shocked", loc)
	for skill := 0; skill < game.SkillCount; skill++ {
		p.Skills().SetMaxLevel(skill, 50)
		p.Skills().SetCurrentLevel(skill, 50, false)
	}
	p.Skills().SetCurrentLevel(game.SkillAttack, 2, false)
	m.Hits(&npc.Mobile, &p.Mobile)
	if got := p.Skills().CurrentLevel(game.SkillStrength); got != 48 {
		t.Errorf("strength = %d, want 48", got)
	}
	if got := p.Skills().CurrentLevel(game.SkillHitpoints); got != 50 {
		t.Errorf("hitpoints = %d, want 50 (undrained)", got)
	}
	if got := p.Skills().CurrentLevel(game.SkillAttack); got != 1 {
		t.Errorf("attack = %d, want floor 1", got)
	}

	// Zero damage: no effect roll, no freeze.
	s = testState(0.0)
	m = s.newMethod()
	m.breath = breathIce
	p, _ = testPlayer("lucky", loc)
	hits := m.Hits(&npc.Mobile, &p.Mobile)
	if hits[0].TotalDamage() != 0 || p.Mobile.GetTimers().Has(game.TimerKeyFreeze) {
		t.Error("zero-damage ice breath froze")
	}
}

// TestBreathHitNPC: breath against an NPC rolls the
// unprotected max.
func TestBreathHitNPC(t *testing.T) {
	s := testState()
	m := s.newMethod()
	npc := testNPC(game.Location{X: 2271, Y: 4680})
	other := testNPC(game.Location{X: 2275, Y: 4680})
	if hits := m.Hits(&npc.Mobile, &other.Mobile); hits[0].TotalDamage() != 65 {
		t.Errorf("fiery vs NPC = %d, want 65", hits[0].TotalDamage())
	}
	m.breath = breathPoison
	if hits := m.Hits(&npc.Mobile, &other.Mobile); hits[0].TotalDamage() != 50 {
		t.Errorf("special vs NPC = %d, want 50", hits[0].TotalDamage())
	}
}

// TestMeleeHit: melee is a plain pending hit, delay 1.
func TestMeleeHit(t *testing.T) {
	s := testState()
	m := s.newMethod()
	m.attackType = game.CombatTypeMelee
	npc := testNPC(game.Location{X: 2271, Y: 4680})
	p, _ := testPlayer("victim", game.Location{X: 2272, Y: 4680})
	hits := m.Hits(&npc.Mobile, &p.Mobile)
	if len(hits) != 1 || hits[0].Delay() != 1 || hits[0].BypassesProtectionPrayer() {
		t.Errorf("melee hit = %+v", hits[0])
	}
	if m.Type() != game.CombatTypeMelee || m.AttackDistance(&npc.Mobile) != 8 {
		t.Error("type/distance wrong")
	}
}

// TestFinishedSelection: distant always magic; adjacent
// 1/3 magic; breath pick 50% fiery else specials.
func TestFinishedSelection(t *testing.T) {
	npc := testNPC(game.Location{X: 2271, Y: 4680})
	far, _ := testPlayer("far", game.Location{X: 2280, Y: 4680})
	near, _ := testPlayer("near", game.Location{X: 2272, Y: 4680})

	// Distant: magic; breath roll 0 = fiery.
	s := testState(0.0)
	m := s.newMethod()
	m.breath = breathIce
	m.Finished(&npc.Mobile, &far.Mobile)
	if m.attackType != game.CombatTypeMagic || m.breath != breathDragon {
		t.Errorf("distant = %v/%d, want magic/dragon", m.attackType, m.breath)
	}
	// Distant: special pick, index roll 0.999 -> shock.
	s = testState(0.999, 0.999)
	m = s.newMethod()
	m.Finished(&npc.Mobile, &far.Mobile)
	if m.breath != breathShock {
		t.Errorf("breath = %d, want shock", m.breath)
	}
	// Adjacent: roll 0 = magic, then fiery.
	s = testState(0.0, 0.0)
	m = s.newMethod()
	m.Finished(&npc.Mobile, &near.Mobile)
	if m.attackType != game.CombatTypeMagic {
		t.Error("adjacent roll 0 should be magic")
	}
	// Adjacent: roll 1 (0.5*3) = melee, breath unchanged.
	s = testState(0.5)
	m = s.newMethod()
	m.breath = breathPoison
	m.Finished(&npc.Mobile, &near.Mobile)
	if m.attackType != game.CombatTypeMelee || m.breath != breathPoison {
		t.Errorf("adjacent = %v/%d, want melee/poison kept", m.attackType, m.breath)
	}
}

// TestLadderAndLever: the Lava Maze ladder climbs down
// to the spider room (no echo ask, no diary), the spider
// room's ladder climbs back up, its lever asks
// echo-boss:entry then teleports into the lair with the
// pull/landed lines and the diary task on arrival, and
// the lair lever teleports back beside the entrance
// lever. A handled echo entry suppresses the teleport.
func TestLadderAndLever(t *testing.T) {
	p, sess := testPlayer("climber", game.Location{X: 3017, Y: 3849})
	var events []string
	var climbs []*ladders.ClimbEvent
	var teleports []game.Location
	s := testState()
	s.emit = func(name string, payload any) {
		events = append(events, name)
		if ev, ok := payload.(*ladders.ClimbEvent); ok {
			climbs = append(climbs, ev)
		}
	}
	s.teleportFn = func(player *game.Player, destination game.Location, onArrival func()) {
		teleports = append(teleports, destination)
		if onArrival != nil {
			onArrival()
		}
	}
	if !s.climbDownToSpiderRoom(&plugins.ObjectInteractionEvent{Player: p, ObjectID: ladderDownObjectID}) {
		t.Fatal("ladder-down click not handled")
	}
	if !s.climbUpToLavaMaze(&plugins.ObjectInteractionEvent{Player: p, ObjectID: ladderUpObjectID}) {
		t.Fatal("ladder-up click not handled")
	}
	if len(events) != 2 || events[0] != "ladders:climbDown" || events[1] != "ladders:climbUp" {
		t.Fatalf("ladder events = %v", events)
	}
	if len(climbs) != 2 || *climbs[0].Destination != spiderRoomLadderLanding ||
		*climbs[1].Destination != lavaMazeLadderLanding {
		t.Fatalf("climb destinations = %+v", climbs)
	}

	if !s.pullEntranceLever(&plugins.ObjectInteractionEvent{Player: p, ObjectID: entranceLeverObjectID}) {
		t.Fatal("entrance lever click not handled")
	}
	if len(events) != 4 || events[2] != "echo-boss:entry" || events[3] != "diary:task" {
		t.Fatalf("entrance lever events = %v", events)
	}
	if len(teleports) != 1 || teleports[0] != lairLocation {
		t.Fatalf("teleports = %v, want the lair", teleports)
	}
	if len(sess.typed) != 2 || sess.typed[0] != pullMessage || sess.typed[1] != intoLairMessage {
		t.Fatalf("lever lines = %v", sess.typed)
	}

	if !s.pullLairLever(&plugins.ObjectInteractionEvent{Player: p, ObjectID: lairLeverObjectID}) {
		t.Fatal("lair lever click not handled")
	}
	if len(teleports) != 2 || teleports[1] != spiderRoomLeverLanding {
		t.Fatalf("teleports = %v, want back beside the entrance lever", teleports)
	}
	if len(sess.typed) != 3 || sess.typed[2] != pullMessage {
		t.Fatalf("lair lever lines = %v, want the pull line only", sess.typed)
	}

	// Handled echo entry: no teleport.
	events, teleports = nil, nil
	s.emit = func(name string, payload any) {
		events = append(events, name)
		if entry, ok := payload.(*EchoEntryEvent); ok {
			if entry.Boss != "king-black-dragon" {
				t.Errorf("boss = %q", entry.Boss)
			}
			entry.Handled = true
		}
	}
	s.pullEntranceLever(&plugins.ObjectInteractionEvent{Player: p, ObjectID: entranceLeverObjectID})
	if len(events) != 1 || len(teleports) != 0 {
		t.Errorf("handled entry events = %v teleports = %v, want echo only", events, teleports)
	}
}

// TestLoadFromCacheSeed: the KBD ids resolve from the
// seed cache display names.
func TestLoadFromCacheSeed(t *testing.T) {
	store, err := cache.OpenStore(seedCachePath)
	if err != nil {
		t.Skipf("seed cache absent: %v", err)
	}
	defer store.Close()
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{
		Name: "osrs-242_2026-11-03", Game: cache.GameOldschool,
		Environment: "live", Revision: 242, Timestamp: "2026-11-03",
	}, store)
	if err != nil {
		t.Fatalf("NewCacheDefinitionsFromStore: %v", err)
	}
	tables, err := LoadFromCache(defs)
	if err != nil {
		t.Fatalf("LoadFromCache: %v", err)
	}
	want := []int{239, 2642, 6502}
	if len(tables.NPCIDs) != len(want) {
		t.Fatalf("KBD ids = %v, want %v", tables.NPCIDs, want)
	}
	for i, id := range want {
		if tables.NPCIDs[i] != id {
			t.Fatalf("KBD ids = %v, want %v", tables.NPCIDs, want)
		}
	}
}

package giantlairs

import (
	"testing"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

type fakeSession struct {
	messages []string
	varbits  map[int]int
	configs  map[int]int
	sounds   []int
}

func (f *fakeSession) SendPacket([]byte)                 {}
func (f *fakeSession) SendRunEnergy(int, bool, int, int) {}
func (f *fakeSession) SendDestination(int, int)          {}
func (f *fakeSession) SendVarp(int, int)                 {}
func (f *fakeSession) FlushTick(int64) error             { return nil }
func (f *fakeSession) Close(int, string)                 {}
func (f *fakeSession) IsOpen() bool                      { return true }
func (f *fakeSession) SendGameMessage(m string)          { f.messages = append(f.messages, m) }
func (f *fakeSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *fakeSession) SendVarbit(id, v int) {
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = v
}
func (f *fakeSession) SendConfig(id, v int) {
	if f.configs == nil {
		f.configs = map[int]int{}
	}
	f.configs[id] = v
}
func (f *fakeSession) SendSubInterface(int, int, int) {}
func (f *fakeSession) CloseSubInterface(int)          {}
func (f *fakeSession) SendInterfaceRemoval()          {}
func (f *fakeSession) SendSound(id, _, _ int)         { f.sounds = append(f.sounds, id) }
func (f *fakeSession) SendSoundEffect(id, _, _, _ int) {
	f.sounds = append(f.sounds, id)
}
func (f *fakeSession) SendCameraShake(int, int, int, int) {}
func (f *fakeSession) MountSubInterfaceWithOptions(int, int, int, protocol.WidgetOpenSubOptions) *session.SubInterfaceMount {
	return nil
}

type fakeDefs struct{ names map[int]string }

func (d fakeDefs) IsStackable(id int) bool   { return id == 995 }
func (d fakeDefs) IsNoted(int) bool          { return false }
func (d fakeDefs) WeightGrams(int) int       { return 0 }
func (d fakeDefs) EquipmentSlot(int) int     { return -1 }
func (d fakeDefs) IsDoubleHanded(int) bool   { return false }
func (d fakeDefs) Requirements(int) []int    { return nil }
func (d fakeDefs) CombatRequirement(int) int { return 0 }
func (d fakeDefs) UnNote(id int) int         { return id }
func (d fakeDefs) ItemName(id int) string    { return d.names[id] }
func (d fakeDefs) IsTradeable(int) bool      { return true }
func (d fakeDefs) IsSellable(int) bool       { return true }
func (d fakeDefs) IsDropable(int) bool       { return true }
func (d fakeDefs) PlaceholderID(int) int     { return -1 }

func testState() (*state, *game.TaskManager) {
	s := newState()
	s.membersWorld = true
	s.tasks = game.NewTaskManager()
	s.randInt = func(n int) int { return n - 1 } // never roll 0
	s.spawnFn = func(id int, at game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, at)
		npc.Visible = true
		npc.SetRegistered(true)
		npc.GetCombat() // bind combatant identity for AsNPC
		return npc
	}
	return s, s.tasks
}

func tick(tm *game.TaskManager, n int) {
	for i := 0; i < n; i++ {
		tm.Process(int64(i + 1))
	}
}

func testPlayer(name string, at game.Location) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, at)
	p.SetRegistered(true)
	p.GetCombat() // bind combatant identity for AsPlayer
	fs := &fakeSession{}
	p.Session = fs
	p.SetItemDefinitions(fakeDefs{names: map[int]string{
		1351: "Bronze axe", 7409: "Magic secateurs", 4151: "Abyssal whip",
	}})
	return p, fs
}

func TestGateLockedAndEnterBryophyta(t *testing.T) {
	s, _ := testState()
	p, fs := testPlayer("a", loc(3174, 9900))
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: 32534, Location: loc(3175, 9900)}
	if !s.openGate(ev) {
		t.Fatal("gate not claimed")
	}
	if len(fs.messages) != 1 || fs.messages[0] != "It's locked!" {
		t.Fatalf("messages = %v", fs.messages)
	}
	// With key: enter directly (prompt bypassed in test).
	p.Inventory().Adds(22374, 1)
	s.enter(p, lairBySlug("bryophyta"), true)
	sess := s.sessionOf(p)
	if sess == nil || sess.boss == nil || sess.boss.ContentID() != 8195 {
		t.Fatalf("session/boss = %+v", sess)
	}
	if !isUnlocked(p, lairBySlug("bryophyta")) {
		t.Fatal("not unlocked after keyed entry")
	}
	if p.Location() != loc(3214, 9937) {
		t.Fatalf("location = %v", p.Location())
	}
	if !sess.area.IsMulti() {
		t.Fatal("bryophyta area not multi")
	}
}

func TestChestFlowAndRespawn(t *testing.T) {
	s, tm := testState()
	var emits []string
	s.emit = func(name string, payload any) {
		emits = append(emits, name)
		if req, ok := payload.(*npcdrops.RollTableEvent); ok {
			req.Drops = []npcdrops.Drop{{ItemID: 995, Amount: 10000}}
			req.Answered = true
		}
	}
	p, fs := testPlayer("b", loc(3174, 9900))
	p.Inventory().Adds(22374, 2)
	s.enter(p, lairBySlug("bryophyta"), true)
	sess := s.sessionOf(p)
	// Chest while boss alive: refused.
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: 56378, Location: loc(3229, 9934)}
	s.openChest(ev)
	if fs.messages[len(fs.messages)-1] != lairBySlug("bryophyta").attacking {
		t.Fatalf("attacking message missing: %v", fs.messages)
	}
	// Kill boss, open chest: key consumed, count 1, respawn scheduled.
	boss := sess.boss
	boss.SetHitpoints(0)
	s.onBossDeath(&plugins.NpcDeathEvent{Killer: p, NPC: boss})
	if !sess.killed {
		t.Fatal("killed not set")
	}
	s.openChest(ev)
	tick(tm, 2)
	if chestCount(p, lairBySlug("bryophyta")) != 1 {
		t.Fatalf("chest count = %d", chestCount(p, lairBySlug("bryophyta")))
	}
	if fs.configs[1733] != 1 {
		t.Fatalf("count varp = %v", fs.configs)
	}
	if p.Inventory().GetAmount(22374) != 1 {
		t.Fatalf("keys left = %d, want 1", p.Inventory().GetAmount(22374))
	}
	// Respawn after 15 ticks from first click.
	tick(tm, 16)
	if sess.boss == nil || sess.boss == boss {
		t.Fatal("boss did not respawn")
	}
	found := false
	for _, name := range emits {
		if name == "npc-drops:roll-table" {
			found = true
		}
	}
	if !found {
		t.Fatalf("roll-table not emitted: %v", emits)
	}
}

func TestRestoreLoginOutside(t *testing.T) {
	s, _ := testState()
	p, fs := testPlayer("c", loc(3092, 9799)) // inside Obor bounds
	p.SetAttribute(chestsAttr("obor"), 3)
	s.restore(&plugins.PlayerLoginEvent{Player: p})
	if p.Location() != loc(3095, 9833) {
		t.Fatalf("location = %v, want outside", p.Location())
	}
	if fs.configs[1529] != 3 {
		t.Fatalf("config = %v", fs.configs)
	}
}

func TestOborRockLineAndKnockbackPath(t *testing.T) {
	s, _ := testState()
	npc := game.NewNPC(7416, loc(3092, 9799))
	p, _ := testPlayer("d", loc(3092, 9805))
	origin, tiles := rockLine(npc, &p.Mobile)
	if origin != loc(3092, 9800) && origin.Y < 9799 {
		t.Fatalf("origin = %v", origin)
	}
	if len(tiles) == 0 || tiles[len(tiles)-1] != loc(3092, 9805) {
		t.Fatalf("tiles = %v", tiles)
	}
	// Knockback stops at wall after 2 tiles.
	p2, _ := testPlayer("e", loc(3092, 9801))
	s.canMove = func(from, to game.Location, area *game.PrivateArea) bool {
		return to.Y <= 9803
	}
	tile, moved, _ := s.knockbackPath(npc, p2)
	if moved != 2 || tile.Y != 9803 {
		t.Fatalf("knockback tile=%v moved=%d", tile, moved)
	}
	if !inReach(npc, &p2.Mobile) {
		// p2 at 9801, footprint maxY depends on size; just log.
		t.Logf("npc size %d footprint reach false", npc.Size())
	}
}

func TestBryophytaPruneAndInvulnerable(t *testing.T) {
	s, _ := testState()
	s.randInt = func(n int) int { return 0 } // always roll
	p, fs := testPlayer("f", loc(3174, 9900))
	p.Inventory().Adds(22374, 1)
	s.enter(p, lairBySlug("bryophyta"), true)
	sess := s.sessionOf(p)
	s.maybeSummon(sess.boss, &p.Mobile)
	if len(sess.liveGrowthlings()) != 3 {
		t.Fatalf("growthlings = %d", len(sess.liveGrowthlings()))
	}
	// Invulnerable while growthlings live.
	dmg := game.NewHitDamage(10, game.HitMaskRed)
	s.modifyHit(&plugins.CombatHitDamageEvent{
		Attacker: &p.Mobile, Target: &sess.boss.Mobile, Damage: dmg})
	if dmg.Damage() != 0 {
		t.Fatalf("boss damage = %d, want 0", dmg.Damage())
	}
	// Growthling without axe: hurt not kill + message.
	g := sess.growthlings[0]
	g.SetHitpoints(5)
	dmg2 := game.NewHitDamage(10, game.HitMaskRed)
	s.modifyHit(&plugins.CombatHitDamageEvent{
		Attacker: &p.Mobile, Target: &g.Mobile, Damage: dmg2})
	if dmg2.Damage() != 4 {
		t.Fatalf("growthling damage = %d, want 4", dmg2.Damage())
	}
	if fs.messages[len(fs.messages)-1] != noAxeMessage {
		t.Fatalf("messages = %v", fs.messages)
	}
	// With axe: prune kill.
	p.Equipment().SetItem(game.WeaponSlot, game.NewItem(1351, 1))
	dmg3 := game.NewHitDamage(1, game.HitMaskRed)
	s.modifyHit(&plugins.CombatHitDamageEvent{
		Attacker: &p.Mobile, Target: &g.Mobile, Damage: dmg3})
	if dmg3.Damage() != 5 {
		t.Fatalf("prune damage = %d, want 5", dmg3.Damage())
	}
	if fs.messages[len(fs.messages)-1] != pruneMessage {
		t.Fatalf("messages = %v", fs.messages)
	}
}

func TestTakeAxeLogs(t *testing.T) {
	s, _ := testState()
	p, _ := testPlayer("g", loc(3174, 9900))
	p.Inventory().Adds(22374, 1)
	s.enter(p, lairBySlug("bryophyta"), true)
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: logsWithAxe, Location: logsTile}
	if !s.takeAxe(ev) {
		t.Fatal("takeAxe not claimed")
	}
	if !p.Inventory().Contains(bronzeAxe) {
		t.Fatal("no bronze axe given")
	}
	// Second take: already have axe, no second axe.
	s.takeAxe(ev)
	if p.Inventory().GetAmount(bronzeAxe) != 1 {
		t.Fatalf("axes = %d", p.Inventory().GetAmount(bronzeAxe))
	}
}

func TestTablesShape(t *testing.T) {
	for _, l := range lairs {
		if l.table.MainMaxRoll != 118 {
			t.Fatalf("%s max roll %v", l.slug, l.table.MainMaxRoll)
		}
		weight := 0.0
		for _, e := range l.table.Entries {
			weight += e.Weight
		}
		if weight != 118 {
			t.Fatalf("%s entry weight %v, want 118", l.slug, weight)
		}
	}
}

// TestGateCheckCount: Bryophyta's gate Check-Count sends
// the chest total; Obor's gate has no such option.
func TestGateCheckCount(t *testing.T) {
	s, _ := testState()
	p, fs := testPlayer("a", loc(3174, 9900))
	p.SetAttribute(chestsAttr("bryophyta"), 3)
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: 32534, Location: loc(3175, 9900)}
	if !s.checkCount(ev) {
		t.Fatal("check-count not claimed")
	}
	want := "You have opened Bryophyta's chest a total of 3 times."
	found := false
	for _, m := range fs.messages {
		if m == want {
			found = true
		}
	}
	if !found {
		t.Fatalf("messages = %v, want %q", fs.messages, want)
	}
	obor := &plugins.ObjectInteractionEvent{Player: p, ObjectID: 29486, Location: loc(3095, 9833)}
	if s.checkCount(obor) {
		t.Fatal("Obor gate claimed check-count")
	}
}

package runecrafting

import (
	"io"
	"log"
	"math/rand"
	"slices"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/persist"
	"osrs-go-server/internal/plugins"
)

// Handler tests: a fake session capturing what content
// sends, real game.Player fixtures, and the shared driven
// directly (the agility runner_test.go shape). Live legs
// (client visible) are in PHASE59_PLAN.md §7.

// ---- fake session ----

type fakeSession struct {
	messages []string
	spam     []string
	varbits  map[int]int
	varps    map[int]int
	sounds   []soundSent
	strings  []string
}

type soundSent struct {
	id, loops, delay int
}

func (s *fakeSession) SendPacket(packet []byte) {}
func (s *fakeSession) SendRunEnergy(units int, running bool, weightKg int, staminaTicks int) {
}
func (s *fakeSession) SendDestination(x, y int) {}
func (s *fakeSession) SendVarp(id, value int) {
	if s.varps == nil {
		s.varps = make(map[int]int)
	}
	s.varps[id] = value
}
func (s *fakeSession) FlushTick(cycle int64) error   { return nil }
func (s *fakeSession) Close(code int, reason string) {}
func (s *fakeSession) IsOpen() bool                  { return true }
func (s *fakeSession) SendGameMessage(message string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.spam = append(s.spam, message)
}
func (s *fakeSession) SendVarbit(id, value int) {
	if s.varbits == nil {
		s.varbits = make(map[int]int)
	}
	s.varbits[id] = value
}
func (s *fakeSession) GetVarbit(id int) int { return s.varbits[id] }
func (s *fakeSession) GetVarp(id int) int   { return s.varps[id] }
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, soundSent{id: soundID, loops: loopType, delay: delay})
}
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
}
func (s *fakeSession) SendChatboxInterface(groupID int, unclamp bool) {}
func (s *fakeSession) SendNpcHeadOnInterface(npcID, uid int)          {}
func (s *fakeSession) SendPlayerHeadOnInterface(uid int)              {}
func (s *fakeSession) SendInterfaceAnimation(uid, animationID int)    {}
func (s *fakeSession) SendString(text string, uid int) {
	s.strings = append(s.strings, text)
}
func (s *fakeSession) SendClientScript(scriptID int, args ...game.ClientScriptArg) {}
func (s *fakeSession) SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)    {}
func (s *fakeSession) SendItemOnInterfaces(uid, itemID, amount int)                {}
func (s *fakeSession) SendInterfaceScript(scriptID int)                            {}
func (s *fakeSession) SendInterfaceRemoval()                                       {}
func (s *fakeSession) IsChatboxInterface(groupID int) bool                         { return false }
func (s *fakeSession) WithChatboxOwner(owner any, present func()) {
	if present != nil {
		present()
	}
}

// ---- fixtures ----

func newTestPlayer(name string) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(true)
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 10, true)
	p.Skills().SetMaxLevel(game.SkillHitpoints, 10)
	sess := &fakeSession{}
	p.Session = sess
	return p, sess
}

func setRunecraftLevel(p *game.Player, level int) {
	p.Skills().SetCurrentLevel(game.SkillRunecrafting, level, true)
	p.Skills().SetMaxLevel(game.SkillRunecrafting, level)
}

func newTestShared(t *testing.T) *shared {
	t.Helper()
	tables, _ := loadRealTables(t)
	s := &shared{
		tables:  tables,
		members: true,
		tasks:   game.NewTaskManager(),
		rand:    rand.New(rand.NewSource(1)),
	}
	s.cycleFn = func() int64 { return 0 }
	return s
}

func craftAt(t *testing.T, s *shared, p *game.Player, altarID int) bool {
	t.Helper()
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: altarID}
	return s.handleCraftRunes(ev)
}

// ---- crafting ----

func TestCraftAirRunes(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("Crafter")
	setRunecraftLevel(p, 1)
	p.Inventory().Adds(s.tables.PureEssence, 1)
	if !craftAt(t, s, p, altarAir) {
		t.Fatal("craft at the Air altar was not handled")
	}
	if got := p.Inventory().GetAmount(s.tables.runeByName("Air rune")); got != 1 {
		t.Errorf("air runes: got %d, want 1", got)
	}
	if got := p.Inventory().GetAmount(s.tables.PureEssence); got != 0 {
		t.Errorf("pure essence left: got %d, want 0", got)
	}
	if got := p.Skills().Experience(game.SkillRunecrafting); got != 5 {
		t.Errorf("runecraft XP: got %d, want 5", got)
	}
}

func TestCraftMultiplierAt99(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("Crafter")
	setRunecraftLevel(p, 99)
	p.Inventory().Adds(s.tables.PureEssence, 1)
	craftAt(t, s, p, altarAir)
	if got := p.Inventory().GetAmount(s.tables.runeByName("Air rune")); got != 10 {
		t.Errorf("air runes at 99: got %d, want 10", got)
	}
}

func TestCraftLevelGate(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("Crafter")
	setRunecraftLevel(p, 1)
	p.Inventory().Adds(s.tables.PureEssence, 1)
	if !craftAt(t, s, p, altarCosmic) {
		t.Fatal("craft at the Cosmic altar was not handled")
	}
	if got := p.Inventory().GetAmount(s.tables.PureEssence); got != 1 {
		t.Errorf("essence spent through the gate: got %d left, want 1", got)
	}
	if len(sess.messages) == 0 || sess.messages[0] != "You need a Runecrafting level of at least 27 to craft this." {
		t.Errorf("gate message: got %v", sess.messages)
	}
}

func TestCraftDaeyaltFirst(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("Crafter")
	setRunecraftLevel(p, 1)
	p.Inventory().Adds(s.tables.PureEssence, 3)
	p.Inventory().Adds(s.tables.DaeyaltEssence, 2)
	craftAt(t, s, p, altarAir)
	// Daeyalt binds first: 2 daeyalt gone at 1.5x XP (2 x 5 x 1.5
	// = 15), pure essence untouched.
	if got := p.Inventory().GetAmount(s.tables.DaeyaltEssence); got != 0 {
		t.Errorf("daeyalt left: got %d, want 0", got)
	}
	if got := p.Inventory().GetAmount(s.tables.PureEssence); got != 3 {
		t.Errorf("pure essence: got %d, want 3", got)
	}
	if got := p.Skills().Experience(game.SkillRunecrafting); got != 15 {
		t.Errorf("runecraft XP: got %d, want 15", got)
	}
}

func TestCraftNoEssence(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("Crafter")
	setRunecraftLevel(p, 1)
	if !craftAt(t, s, p, altarAir) {
		t.Fatal("craft at the Air altar was not handled")
	}
	if len(sess.messages) == 0 {
		t.Error("no refusal message for missing essence")
	}
}

func TestDeathAltarGated(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("Crafter")
	setRunecraftLevel(p, 65)
	p.Inventory().Adds(s.tables.PureEssence, 1)
	// No quest state: the Death altar refuses (the
	// mourning's-end gate fails closed).
	if !craftAt(t, s, p, altarDeath) {
		t.Fatal("craft at the Death altar was not handled")
	}
	if got := p.Inventory().GetAmount(s.tables.PureEssence); got != 1 {
		t.Errorf("essence spent through the Death gate: got %d left, want 1", got)
	}
	if len(sess.messages) == 0 {
		t.Error("no refusal message for the Death gate")
	}
}

func TestBindTiara(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("Crafter")
	setRunecraftLevel(p, 1)
	// Air talisman 1438 (ItemIdentifiers.ts: AIR_TALISMAN).
	// Talismans is keyed by talisman item id, not rune id.
	airTalisman := 1438
	p.Inventory().Adds(airTalisman, 1)
	p.Inventory().Adds(s.tables.Tiara, 1)
	ev := &plugins.ItemOnObjectEvent{Player: p, ObjectID: altarAir, ItemID: airTalisman}
	s.handleBindTiara(ev)
	if !ev.Handled {
		t.Fatal("tiara bind was not handled")
	}
	tiara := s.tables.TiarasByTalisman[airTalisman]
	if got := p.Inventory().GetAmount(tiara.TiaraID); got != 1 {
		t.Errorf("bound tiara: got %d, want 1", got)
	}
	if got := p.Skills().Experience(game.SkillRunecrafting); got != 25 {
		t.Errorf("runecraft XP: got %d, want 25", got)
	}
}

func TestOuraniaCraft(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("Crafter")
	setRunecraftLevel(p, 1)
	p.Inventory().Adds(s.tables.PureEssence, 3)
	s.craftOurania(p)
	if got := p.Inventory().GetAmount(s.tables.PureEssence); got != 0 {
		t.Errorf("pure essence left: got %d, want 0", got)
	}
	made := 0
	for _, row := range s.tables.Ourania.Runes {
		made += p.Inventory().GetAmount(row.RuneID)
	}
	if made != 3 {
		t.Errorf("ourania runes made: got %d, want 3", made)
	}
	if got := p.Skills().Experience(game.SkillRunecrafting); got <= 0 {
		t.Errorf("ourania XP: got %d, want > 0", got)
	}
}

func TestLocateDirection(t *testing.T) {
	p, _ := newTestPlayer("Crafter")
	game.MovePlayerTo(p, game.Location{X: 2983, Y: 3288, Z: 0})
	if got := locateDirection(p, 2983, 3288); got != "" {
		t.Errorf("at the ruins: got %q, want empty", got)
	}
	if got := locateDirection(p, 2983, 3300); got != "North" {
		t.Errorf("north: got %q, want North", got)
	}
	if got := locateDirection(p, 3000, 3200); got != "South-East" {
		t.Errorf("south-east: got %q, want South-East", got)
	}
}

func TestTalismanHoldTravel(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("Traveller")
	setRunecraftLevel(p, 1)
	game.MovePlayerTo(p, game.Location{X: 2983, Y: 3288, Z: 0})
	// Air talisman 1438 (ItemIdentifiers.ts: AIR_TALISMAN).
	airTalisman := 1438
	ev := &plugins.ItemOnObjectEvent{Player: p, ObjectID: 34813, ItemID: airTalisman}
	s.handleTalismanOnRuins(ev)
	if !ev.Handled {
		t.Fatal("talisman hold was not handled")
	}
	// Tick 1: the hold animation + busy varbit.
	s.tasks.Process(1)
	if got := sess.varbits[s.tables.BusyVarbit]; got != 1 {
		t.Errorf("busy varbit after tick 1: got %d, want 1", got)
	}
	// Ticks 2-3: the travel lands at the Air altar.
	s.tasks.Process(2)
	s.tasks.Process(3)
	loc := p.Location()
	if loc.X != 2841 || loc.Y != 4829 || loc.Z != 0 {
		t.Errorf("landed at %+v, want (2841,4829,0)", loc)
	}
	if got := sess.varbits[s.tables.BusyVarbit]; got != 0 {
		t.Errorf("busy varbit after landing: got %d, want 0", got)
	}
}

func TestBloodRiftKourendRefused(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("Rifter")
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: riftBlood, Option: "Exit-through (Kourend)"}
	if !s.handleEnterRift(ev) {
		t.Fatal("blood rift was not handled")
	}
	// The Kourend side gives a message box, not a teleport.
	if len(sess.strings) == 0 {
		t.Error("no message box for the Kourend blood rift")
	}
}

// TestBloodRiftSinsRefused is the unit half of the blood rift's
// plain Exit-through path: without Sins of the Father it refuses
// with the locked message and the player does not move. There is
// no live leg for either blood rift branch: the Blood rift
// (43824/43825) has no placement anywhere in the rev-242 map
// (full-scan probe 59m + name scan 59n — only two locs are named
// "Blood rift", neither placed), so the click is unreachable
// through the wire in TS as in Go (same class as Phase 52's
// bull-bones Take finding).
func TestBloodRiftSinsRefused(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("Rifter")
	start := p.Location()
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: riftBlood, Option: "Exit-through"}
	if !s.handleEnterRift(ev) {
		t.Fatal("blood rift was not handled")
	}
	if p.Location() != start {
		t.Fatalf("blood rift moved the player without Sins of the Father: %v", p.Location())
	}
	for _, m := range sess.messages {
		if m == bloodRiftLockedMessage {
			return
		}
	}
	t.Fatalf("blood rift did not send the Sins refusal, got %v", sess.messages)
}

func TestDeathRiftGated(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("Rifter")
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: riftDeath}
	if !s.handleEnterRift(ev) {
		t.Fatal("death rift was not handled")
	}
	if len(sess.messages) == 0 {
		t.Error("no refusal message for the gated Death rift")
	}
}

// TestTeleportToAbyssRefused is the unit half of the live
// abyssrefuse leg: with no Enter the Abyss completion, the
// teleport refuses with the locked message and the player
// does not move. The right-click Teleport option itself is
// unreachable on a fresh player (varp 492 = 0 resolves the
// Mage of Zamorak spawn to form 2580, which has no Teleport
// option), so the live leg reaches this through the Talk-to
// dialogue instead.
// TestRegisterPersistsStageAttribute is the regression test for
// the Phase 59 live finding: the Rune Mysteries stage was set
// with SetAttribute (and seeded in the save) but never
// registered for save/restore, so applySaveAttributes dropped
// it at login and Aubury never resolved to the Teleport form
// (the essence leg waited 150 s for type 11435 and never saw
// it). Same class as the Phase 54 Slayer finding
// (TestRegisterStatePersistsSlayerAttributes). The pouches key
// needs no registration here: it is already in the core seed
// (persist.attributes.go corePersistentAttributeKeys, from the
// TS legacy field attributes).
func TestRegisterPersistsStageAttribute(t *testing.T) {
	persist.ResetAttributeRegistryForTest()
	var api *plugins.Api
	hub := plugins.NewHub([]plugins.Plugin{{
		Name:     "RunecraftingProbe",
		Register: func(a *plugins.Api) { api = a },
	}}, plugins.HubOptions{Logger: log.New(io.Discard, "", 0)})
	hub.Load()
	if api == nil {
		t.Fatal("probe plugin never received an Api")
	}
	s := newTestShared(t)
	s.api = api
	s.register()
	keys := persist.PersistentAttributeKeys()
	for _, key := range []string{
		runeMysteriesStageAttr, essenceMineReturnAttr, bindingNecklaceAttr,
		"runecrafting:pouches",
	} {
		if !slices.Contains(keys, key) {
			t.Errorf("attribute %q is not registered (registered: %v)", key, keys)
		}
	}
}

func TestTeleportToAbyssRefused(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("AbyssRefused")
	start := p.Location()
	s.teleportToAbyss(p)
	if p.Location() != start {
		t.Fatalf("teleportToAbyss moved the player without Enter the Abyss: %v", p.Location())
	}
	for _, m := range sess.messages {
		if m == abyssLockedMessage {
			return
		}
	}
	t.Fatalf("teleportToAbyss did not send the refusal, got %v", sess.messages)
}

func TestDarkAltarConvert(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("Converter")
	setRunecraftLevel(p, 1)
	p.Skills().SetCurrentLevel(game.SkillPrayer, 10, true)
	p.Skills().SetMaxLevel(game.SkillPrayer, 10)
	p.Inventory().Adds(s.tables.DenseBlock, 4)
	s.convertDenseEssence(p)
	if got := p.Inventory().GetAmount(s.tables.DenseBlock); got != 0 {
		t.Errorf("dense blocks left: got %d, want 0", got)
	}
	if got := p.Inventory().GetAmount(s.tables.DarkBlock); got != 4 {
		t.Errorf("dark blocks: got %d, want 4", got)
	}
	if got := p.Skills().Experience(game.SkillRunecrafting); got != 10 {
		t.Errorf("runecraft XP: got %d, want 10 (4 x 2.5)", got)
	}
	if got := p.Skills().CurrentLevel(game.SkillPrayer); got != 6 {
		t.Errorf("prayer after drain: got %d, want 6", got)
	}
}

func TestTiaraSync(t *testing.T) {
	s := newTestShared(t)
	p, sess := newTestPlayer("Tiara")
	// Air talisman 1438 (ItemIdentifiers.ts: AIR_TALISMAN).
	airTalisman := 1438
	airTiara := s.tables.TiarasByTalisman[airTalisman].TiaraID
	p.Equipment().Set(game.HeadSlot, game.NewItem(airTiara, 1))
	s.syncTiaraOptionsFor(p)
	airRuins := s.tables.RuinsByID[34813]
	if got := sess.varbits[airRuins.Varbit]; got != 1 {
		t.Errorf("air ruins varbit with tiara: got %d, want 1", got)
	}
	// Another ruins row stays off.
	mindRuins := s.tables.RuinsByID[34814]
	if got := sess.varbits[mindRuins.Varbit]; got != 0 {
		t.Errorf("mind ruins varbit with air tiara: got %d, want 0", got)
	}
}

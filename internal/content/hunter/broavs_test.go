package hunter

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Broavs tests: the permitted gates, the build refusal
// without tools, release and pick-up, and the capture tick.

func broavPlayer(t *testing.T, s *shared, level int) *game.Player {
	t.Helper()
	p := newTestPlayer("Broav")
	setHunterLevel(p, level)
	return p
}

func TestBroavPermittedGates(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := broavPlayer(t, s, 61)
	if s.broavPermitted(p) {
		t.Errorf("level 61: got permitted, want false")
	}
	setHunterLevel(p, 62)
	if s.broavPermitted(p) {
		t.Errorf("level 62 without the quest: got permitted, want false")
	}
	p.SetAttribute("quest.while_guthix_sleeps.stage", 1)
	if !s.broavPermitted(p) {
		t.Errorf("level 62 with the quest started: got false, want permitted")
	}
	// A broav item carried blocks a second catch (owns).
	p.Inventory().Adds(s.hunterItemID("BROAV"), 1)
	if s.broavPermitted(p) {
		t.Errorf("player carrying a broav: got permitted, want false")
	}
	p.Inventory().DeleteNumber(s.hunterItemID("BROAV"), 1)
	// A laid trap does NOT block permitted (TS owns() checks
	// carried / banked / released only, not traps).
	s.ensureBroavState()
	s.broavState.traps[p] = &broavTrap{player: p, state: "empty"}
	if !s.broavPermitted(p) {
		t.Errorf("player with a broav trap: got false, want permitted")
	}
	delete(s.broavState.traps, p)
	// A released broav following the player also blocks it.
	npc := game.NewNPC(s.hunterNPCID("BROAV"), p.Location())
	s.broavState.released[npc] = p
	if s.broavPermitted(p) {
		t.Errorf("player with a released broav: got permitted, want false")
	}
}

func TestBroavBuildNeedsTools(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := broavPlayer(t, s, 62)
	p.SetAttribute("quest.while_guthix_sleeps.stage", 1)
	// The broav pit base is loc 53272, whose transforms
	// start at PIT_5 (53273) — verified against the rev-242
	// cache. PIT_5 itself is the transformed state.
	pitID := 53272
	base := game.NewGameObject(pitID, p.Location(), 10, 0, nil)
	if !s.broavBuild(&plugins.ObjectInteractionEvent{Player: p, Object: base, ObjectID: pitID}) {
		t.Errorf("broav build without tools: got false, want true (claimed with the refusal)")
	}
	s.ensureBroavState()
	if len(s.broavState.traps) != 0 {
		t.Errorf("broav build without tools laid a trap")
	}
}

func TestBroavReleaseAndPickup(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := broavPlayer(t, s, 62)
	p.SetAttribute("quest.while_guthix_sleeps.stage", 1)
	broavID := s.hunterItemID("BROAV")
	p.Inventory().Adds(broavID, 1)
	// Release with no spawn seam: claimed, item kept.
	if !s.broavRelease(&plugins.PluginItemActionEvent{Player: p, ItemID: broavID}) {
		t.Errorf("broav release: got false, want true")
	}
	if !p.Inventory().Contains(broavID) {
		t.Errorf("release without a spawn seam consumed the broav")
	}
	// Pick up a released broav standing nearby.
	npc := game.NewNPC(s.hunterNPCID("BROAV"), p.Location())
	npc.SetRegistered(true)
	npc.Visible = true
	npc.Hitpoints = 10
	s.ensureBroavState()
	s.broavState.released[npc] = p
	if !s.broavPickup(&plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: npc.ContentID()}) {
		t.Fatalf("broav pick-up: got false")
	}
	if _, ok := s.broavState.released[npc]; ok {
		t.Errorf("pick-up left the broav in the released map")
	}
	if !p.Inventory().Contains(broavID) {
		t.Errorf("pick-up did not give the broav back")
	}
}

func TestBroavCaptureTick(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := broavPlayer(t, s, 62)
	p.SetAttribute("quest.while_guthix_sleeps.stage", 1)
	s.registerGroundItem = func(item *game.ItemOnGround) {}
	s.deregisterGroundItem = func(item *game.ItemOnGround) {}
	pitID := 53272
	base := game.NewGameObject(pitID, p.Location(), 10, 0, nil)
	p.Inventory().Adds(s.tables.KnifeIDs[0], 1)
	p.Inventory().Adds(s.hunterItemID("LOGS"), 1)
	if !s.broavBuild(&plugins.ObjectInteractionEvent{Player: p, Object: base, ObjectID: pitID}) {
		t.Fatalf("broav build: got false")
	}
	for i := 0; i < 4 && len(s.broavState.traps) == 0; i++ {
		s.tick++
		s.processActions()
	}
	trap, ok := s.broavState.traps[p]
	if !ok {
		t.Fatalf("broav trap never built")
	}
	// Bait it, then step to the capture tick.
	fungus := s.hunterItemID("MORT_MYRE_FUNGUS")
	p.Inventory().Adds(fungus, 1)
	if !s.broavBait(&plugins.ObjectInteractionEvent{Player: p, Object: trap.object, ObjectID: trap.object.ID()}) {
		t.Fatalf("broav bait: got false")
	}
	// Baiting takes a tick (begin 1).
	for i := 0; i < 3 && trap.state != "baited"; i++ {
		s.tick++
		s.processActions()
	}
	if trap.state != "baited" {
		t.Errorf("bait did not mark the trap baited: state %q", trap.state)
	}
	s.tick = trap.capture
	s.processBroavs()
	if trap.state != "caught" {
		t.Errorf("broav capture tick: trap state %q, want caught", trap.state)
	}
	if trap.object == nil || trap.object.ID() != s.hunterLocID("COLLAPSED_TRAP_10") {
		t.Errorf("caught broav trap loc: got %v, want the collapsed trap", trap.object)
	}
	// Dismantling the caught trap returns the logs and the
	// fungus but not the knife.
	if !s.broavDismantle(&plugins.ObjectInteractionEvent{Player: p, Object: trap.object, ObjectID: trap.object.ID()}) {
		t.Fatalf("broav dismantle: got false")
	}
	for i := 0; i < 4; i++ {
		s.tick++
		s.processActions()
	}
	if _, ok := s.broavState.traps[p]; ok {
		t.Errorf("dismantled broav trap still laid")
	}
}

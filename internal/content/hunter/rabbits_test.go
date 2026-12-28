package hunter

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Rabbits tests: flushing a hole (gated on the ferret),
// the cooldown, and a run catching on a rabbit snare.

func rabbitHole(t *testing.T, s *shared) *game.GameObject {
	t.Helper()
	holeID := s.hunterLocID("RABBIT_HOLE")
	if holeID <= 0 {
		t.Skip("RABBIT_HOLE does not resolve in this cache")
	}
	return game.NewGameObject(holeID, game.Location{X: 2323, Y: 3533, Z: 0}, 10, 0, nil)
}

func flushPlayer(t *testing.T, s *shared) *game.Player {
	t.Helper()
	p := newTestPlayer("Ferret")
	setHunterLevel(p, 27)
	p.SetLocation(game.Location{X: 2323, Y: 3533, Z: 0})
	p.SetAttribute("quest.eagles_peak.stage", 2)
	return p
}

func TestRabbitFlushNeedsFerret(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := flushPlayer(t, s)
	hole := rabbitHole(t, s)
	if !s.rabbitFlush(&plugins.ObjectInteractionEvent{Player: p, Object: hole, ObjectID: hole.ID()}) {
		t.Errorf("flush without a ferret: got false, want true (claimed with the refusal)")
	}
	s.ensureRabbitState()
	if len(s.rabbitState.holes) != 0 {
		t.Errorf("flush without a ferret registered a hole")
	}
}

func TestRabbitFlushAndCooldown(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := flushPlayer(t, s)
	p.Inventory().Adds(s.hunterItemID("FERRET"), 1)
	stub := mathRandFloat64
	mathRandFloat64 = func() float64 { return 0 }
	defer func() { mathRandFloat64 = stub }()
	hole := rabbitHole(t, s)
	if !s.rabbitFlush(&plugins.ObjectInteractionEvent{Player: p, Object: hole, ObjectID: hole.ID()}) {
		t.Fatalf("flush with a ferret: got false")
	}
	for i := 0; i < 4; i++ {
		s.tick++
		s.processActions()
	}
	s.ensureRabbitState()
	if _, ok := s.rabbitState.holes[hole]; !ok {
		t.Fatalf("flush did not register the hole")
	}
	// A second flush on the same hole refuses (the cooldown).
	if !s.rabbitFlush(&plugins.ObjectInteractionEvent{Player: p, Object: hole, ObjectID: hole.ID()}) {
		t.Errorf("second flush: got false, want true (claimed with the refusal)")
	}
	if _, ok := s.rabbitState.holes[hole]; !ok {
		t.Errorf("second flush cleared the hole")
	}
}

func TestRabbitRunCatchesOnSnare(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := flushPlayer(t, s)
	s.registerGroundItem = func(item *game.ItemOnGround) {}
	s.deregisterGroundItem = func(item *game.ItemOnGround) {}
	trap := layTrap(t, s, p, "rabbit")
	s.ensureRabbitState()
	run := &rabbitRun{player: p, trap: trap, due: s.tick + 1}
	s.rabbitState.runs[run] = true
	s.tick = run.due
	s.processRabbits()
	if trap.state != "caught" {
		t.Errorf("rabbit run on a snare: trap state %q, want caught", trap.state)
	}
	if trap.creature == nil || trap.creature.Key != "RABBIT" {
		t.Errorf("rabbit run creature: got %v, want the RABBIT row", trap.creature)
	}
}

func TestRabbitUseFerretOnHole(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := flushPlayer(t, s)
	hole := rabbitHole(t, s)
	if !s.rabbitUse(&plugins.ItemOnObjectEvent{Player: p, Object: hole, ObjectID: hole.ID(), ItemID: s.hunterItemID("FERRET")}) {
		t.Errorf("ferret on a hole: got false, want true")
	}
	other := game.NewGameObject(s.hunterLocID("ROCK_167"), p.Location(), 10, 0, nil)
	if s.rabbitUse(&plugins.ItemOnObjectEvent{Player: p, Object: other, ObjectID: other.ID(), ItemID: s.hunterItemID("FERRET")}) {
		t.Errorf("ferret on a rock: got true, want false")
	}
}

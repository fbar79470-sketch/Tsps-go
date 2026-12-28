package areas

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 150 upstream triage: the guard's empty bowl lands on
// one of the recorded tiles and despawns after 75 ticks.
func TestPhase150GuardBowlDrop(t *testing.T) {
	s := testState()
	s.ground = game.NewGroundItemManager(game.GroundItemManagerConfig{})
	s.rand = func() float64 { return 0.99 }
	p, _ := newPlayer(game.Location{X: 3084, Y: 3244, Z: 0})
	s.guardDropBowl(p)
	items := s.ground.Items()
	if len(items) != 1 {
		t.Fatalf("bowl drops = %d, want 1", len(items))
	}
	if items[0].Position != guardBowlTiles[2] {
		t.Errorf("bowl at %v, want %v", items[0].Position, guardBowlTiles[2])
	}
	if got := items[0].EffectiveDespawnDelay(); got != 75 {
		t.Errorf("bowl despawn = %d, want 75", got)
	}
}

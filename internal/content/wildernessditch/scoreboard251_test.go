package wildernessditch

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 251: scheduled jumps count lifetime by
// direction; a guarded click counts blocked only.
func TestDitchScoreboard251(t *testing.T) {
	tasks := game.NewTaskManager()
	hub := loadHub(t, tasks)
	p, _ := newTestPlayer("alice", 3089, 3520)
	ditch := game.Location{X: 3090, Y: 3521, Z: 0}
	board := ditchScoreboard251(p)
	if board["crossings"] != 0 || board["northOfDitch"] != false {
		t.Fatalf("fresh board = %v", board)
	}
	if !hub.EmitObjectInteraction(
		crossEvent(p, ditch, 0, p.Location())) {
		t.Fatal("Cross not handled")
	}
	board = ditchScoreboard251(p)
	if board["crossings"] != 1 || board["northbound"] != 1 ||
		board["lastDirection"] != "north" {
		t.Fatalf("after jump board = %v", board)
	}
	// Immediate second Cross hits the click-delay guard:
	// blocked counts, crossings do not.
	if !hub.EmitObjectInteraction(
		crossEvent(p, ditch, 0, p.Location())) {
		t.Fatal("second Cross not handled")
	}
	board = ditchScoreboard251(p)
	if board["crossings"] != 1 || board["blocked"] != 1 {
		t.Fatalf("after blocked board = %v", board)
	}
	if line := ditchScoreboardLine251(p); line == "" {
		t.Fatal("empty scoreboard line")
	}
	if nilBoard := ditchScoreboard251(nil); nilBoard["crossings"] != 0 {
		t.Fatalf("nil board = %v", nilBoard)
	}
}

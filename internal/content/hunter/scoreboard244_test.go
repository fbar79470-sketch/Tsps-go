package hunter

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 244: Hunter rumours scoreboard.

func TestHunterRumoursScoreboard244(t *testing.T) {
	s := newShared(nil)
	p := game.NewPlayer("phase244hunter",
		game.Location{X: 3200, Y: 3200, Z: 0})
	board := s.scoreboard244(p)
	if board["completed"] != 0 || board["assignments"] != 0 ||
		board["activeHunter"] != "" ||
		board["rumoursToEnhanced"] != 100 ||
		board["rumoursToPerfected"] != 250 ||
		board["outfitComplete"] != false {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Read-only: asking allocates no rumour state.
	if p.GetAttribute(rumourAttribute) != nil {
		t.Fatalf("scoreboard allocated rumour state")
	}
	p.SetAttribute(rumourAttribute, map[string]any{
		"completed": 130, "active": 5, "outfit": 4,
		"enhanced": true, "tornEnhanced": true,
		"assignments": map[string]any{
			"5": map[string]any{"task": 3},
			"0": map[string]any{"task": 1},
			"9": "junk",
		},
	})
	board = s.scoreboard244(p)
	if board["completed"] != 130 || board["assignments"] != 2 ||
		board["activeHunter"] != "Wolf" ||
		board["activeTier"] != "master" ||
		board["outfitPieces"] != 4 ||
		board["outfitComplete"] != true ||
		board["enhanced"] != true ||
		board["perfected"] != false ||
		board["rumoursToEnhanced"] != 0 ||
		board["rumoursToPerfected"] != 120 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := s.scoreboardLine244(p)
	if !strings.Contains(line, "130 completed") ||
		!strings.Contains(line, "active rumour for Wolf") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := s.scoreboard244(nil); board["completed"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

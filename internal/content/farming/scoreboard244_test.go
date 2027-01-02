package farming

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 244: Tithe Farm scoreboard.

func TestTitheScoreboard244(t *testing.T) {
	s := newShared(nil)
	p := game.NewPlayer("phase244tithe",
		game.Location{X: 1820, Y: 3500, Z: 0})
	board := s.titheScoreboard244(p)
	if board["points"] != 0 || board["pointsCap"] != titheMaxPoints ||
		board["pointsEarned"] != 0 ||
		board["fruitDeposited"] != 0 ||
		board["inFarm"] != true ||
		board["bologaUnlocked"] != false {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Read-only: asking creates no farm state.
	if p.GetAttribute(farmAttribute) != nil {
		t.Fatalf("scoreboard created farm state")
	}
	p.SetAttribute(farmAttribute, map[string]any{
		"tithe": map[string]any{
			"points": 500, "score": 42, "bologa": true,
			"pointsEarned": 1250, "fruitDeposited": 300,
		},
	})
	board = s.titheScoreboard244(p)
	if board["points"] != 500 || board["sackScore"] != 42 ||
		board["pointsEarned"] != 1250 ||
		board["fruitDeposited"] != 300 ||
		board["bologaUnlocked"] != true {
		t.Fatalf("scoreboard = %v", board)
	}
	line := s.titheScoreboardLine244(p)
	if !strings.Contains(line, "500 of 16000 reward point(s)") ||
		!strings.Contains(line, "grape blessings unlocked") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := s.titheScoreboard244(nil); board["points"] != 0 ||
		board["inFarm"] != false {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

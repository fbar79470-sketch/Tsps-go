package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 245: Tai Bwo Wannai Cleanup scoreboard.

func TestTaiBwoScoreboard245(t *testing.T) {
	p := game.NewPlayer("phase245taibwo",
		game.Location{X: 2800, Y: 3100, Z: 0})
	board := taiBwoScoreboard245(p)
	if board["favourPoints"] != 0 ||
		board["favourPercentage"] != 0 ||
		board["favourEarned"] != 0 ||
		board["gabootyUnlocked"] != false ||
		board["percentageToGabooty"] != 60 ||
		board["pointsToGabooty"] != 600 {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Gains count capped credited points lifetime;
	// spending counts nothing.
	taiBwoGain196(p, 450)
	taiBwoGain196(p, -50)
	board = taiBwoScoreboard245(p)
	if board["favourPoints"] != 400 ||
		board["favourPercentage"] != 40 ||
		board["favourEarned"] != 450 ||
		board["percentageToGabooty"] != 20 ||
		board["pointsToGabooty"] != 200 {
		t.Fatalf("scoreboard = %v", board)
	}
	// A gain past the cap credits only what landed.
	taiBwoGain196(p, 10000)
	board = taiBwoScoreboard245(p)
	if board["favourPoints"] != taiBwoMaxPoints196 ||
		board["favourPercentage"] != 100 ||
		board["favourEarned"] != 1050 ||
		board["gabootyUnlocked"] != true ||
		board["pointsToGabooty"] != 0 {
		t.Fatalf("capped scoreboard = %v", board)
	}
	line := taiBwoScoreboardLine245(p)
	if !strings.Contains(line, "100% village favour") ||
		!strings.Contains(line, "Gabooty will trade") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := taiBwoScoreboard245(nil); board["favourPoints"] != 0 ||
		board["gabootyUnlocked"] != false {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

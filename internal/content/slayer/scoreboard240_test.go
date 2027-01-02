package slayer

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 240: Slayer scoreboard.

func TestSlayerScoreboard240(t *testing.T) {
	s := newShared(nil)
	p := game.NewPlayer("phase240slayer",
		game.Location{X: 3094, Y: 3503})

	board := s.scoreboard240(p)
	if board["points"] != 0 ||
		board["pointsCap"] != slayerPointsCap ||
		board["pointsEarned"] != 0 ||
		board["tasksCompleted"] != 0 || board["task"] != "" {
		t.Fatalf("empty scoreboard = %v", board)
	}

	// Grants count lifetime (capped at the points cap);
	// spending points and completing tasks across masters
	// keep the record.
	s.grantPoints(p, 15)
	s.grantPoints(p, -5)
	noteTaskCompleted240(p)
	noteTaskCompleted240(p)
	noteTaskCompleted240(nil)

	board = s.scoreboard240(p)
	if board["pointsEarned"] != 15 ||
		board["tasksCompleted"] != 2 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := s.scoreboardLine240(p)
	if !strings.Contains(line, "15 earned lifetime over 2 task(s)") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := s.scoreboard240(nil); board["points"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

package achievementdiaries

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 241: Achievement Diaries scoreboard.

func TestDiariesScoreboard241(t *testing.T) {
	s := testState(t)
	p, _ := testPlayer(game.Location{X: 3222, Y: 3218})

	board := s.scoreboard241(p)
	if board["tasksCompleted"] != 0 ||
		board["diariesTotal"] != 12 ||
		board["tiersTotal"] != 48 ||
		board["tasksTotal"] == 0 {
		t.Fatalf("empty scoreboard = %v", board)
	}
	tasksTotal := board["tasksTotal"].(int)

	// Completing every Lumbridge easy task moves the
	// totals and the easy tier count.
	lumbridge := s.tables.ByKey["lumbridge"]
	for _, task := range lumbridge.Tiers["easy"].Tasks {
		s.completeTask(p, "lumbridge", task.Key)
	}
	board = s.scoreboard241(p)
	if board["tasksCompleted"] != len(lumbridge.Tiers["easy"].Tasks) ||
		board["tasksTotal"] != tasksTotal ||
		board["tiersCompleted"] != 1 ||
		board["easyTiersCompleted"] != 1 ||
		board["diariesCompleted"] != 0 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := s.scoreboardLine241(p)
	if !strings.Contains(line, "1 of 48 tier(s)") ||
		!strings.Contains(line, "0 of 12 diaries complete") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := s.scoreboard241(nil); board["tasksCompleted"] != 0 ||
		board["diariesTotal"] != 12 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

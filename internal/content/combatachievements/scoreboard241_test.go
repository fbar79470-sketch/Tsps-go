package combatachievements

import (
	"strings"
	"testing"
)

// Phase 241: Combat Achievements scoreboard.

func TestCombatAchievementsScoreboard241(t *testing.T) {
	s := testState()
	p, _ := testPlayer()

	board := s.scoreboard241(p)
	if board["points"] != 0 || board["totalPoints"] != 6 ||
		board["tasksTotal"] != 4 ||
		board["nextTier"] != "Easy" ||
		board["pointsToNextTier"] != 2 {
		t.Fatalf("empty scoreboard = %v", board)
	}

	s.complete(p, s.load().taskNamed("Pray for Success"), false)
	s.complete(p, s.load().taskNamed("Barrows Novice"), false)

	board = s.scoreboard241(p)
	if board["points"] != 2 || board["tasksCompleted"] != 2 ||
		board["easyTasks"] != 2 || board["easyTasksTotal"] != 2 ||
		board["mediumTasks"] != 0 ||
		board["tiersClaimable"] != 1 ||
		board["nextTier"] != "Easy" ||
		board["pointsToNextTier"] != 0 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := s.scoreboardLine241(p)
	if !strings.Contains(line, "2 point(s) of 6 over 2 of 4 task(s)") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := s.scoreboard241(nil); board["points"] != 0 ||
		board["tasksTotal"] != 4 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

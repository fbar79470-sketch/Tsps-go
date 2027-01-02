package museum

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 242: Varrock Museum scoreboard.

func TestMuseumScoreboard242(t *testing.T) {
	s := newState()
	p := game.NewPlayer("tester", game.Location{X: 3222, Y: 3218})

	board := s.scoreboard242(p)
	if board["kudos"] != 0 || board["kudosMax"] != 166 ||
		board["kudosRemaining"] != 166 ||
		board["artefactsTotal"] != 5 ||
		board["reportsTotal"] != 15 ||
		board["quizCasesTotal"] != 14 ||
		board["relicsTotal"] != 8 {
		t.Fatalf("empty scoreboard = %v", board)
	}

	p.SetAttribute(kudosAttr, 100)
	s.writeState(p, museumState{
		Displayed: []int{displayArtefacts[0].itemID},
		Minas:     []string{"demon_slayer", "hazeel_cult"},
	})
	quiz := quizState{Cases: map[string]int{}, Rewarded: true}
	quiz.Cases[quizCases[0].varbit] = 3
	s.writeQuizState(p, quiz)
	p.SetAttribute(salvagingAttr, 0b101)
	board = s.scoreboard242(p)
	if board["kudos"] != 100 || board["kudosRemaining"] != 66 ||
		board["artefactsDisplayed"] != 1 ||
		board["reportsCompleted"] != 2 ||
		board["quizCasesCompleted"] != 1 ||
		board["quizRewarded"] != true ||
		board["relicsClaimed"] != 2 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := s.scoreboardLine242(p)
	if !strings.Contains(line, "100 of 166 Kudos") ||
		!strings.Contains(line, "2 of 8 relic(s) claimed") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := s.scoreboard242(nil); board["kudos"] != 0 ||
		board["kudosMax"] != 166 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

package duelarena

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 241: Duel Arena scoreboard.

func TestDuelScoreboard241(t *testing.T) {
	s := &state{}
	p := game.NewPlayer("phase241duel",
		game.Location{X: 3365, Y: 3265})

	board := s.scoreboard241(p)
	if board["legacyDuels"] != 0 ||
		board["rewardPointsEarned"] != 0 ||
		board["rewardPointsCap"] != rankedData.pointsCap {
		t.Fatalf("empty scoreboard = %v", board)
	}

	p.SetAttribute(legacyWinsAttr, 3)
	p.SetAttribute(legacyLossesAttr, 2)
	p.SetAttribute(winsAttr, 4)
	p.SetAttribute(participationAttr, 6)
	p.SetAttribute(rankedWinsAttr, 5)
	p.SetAttribute(rankedParticipationAttr, 5)

	// Ranked-match grants count lifetime (capped at the
	// points cap); spending keeps the record.
	s.grantMatchPoints241(p, 30)
	s.grantMatchPoints241(p, rankedData.pointsCap)
	s.addPoints(p, -100)

	board = s.scoreboard241(p)
	if board["legacyDuels"] != 5 ||
		board["unrankedLosses"] != 2 ||
		board["rankedLosses"] != 0 ||
		board["rewardPoints"] != rankedData.pointsCap-100 ||
		board["rewardPointsEarned"] != rankedData.pointsCap {
		t.Fatalf("scoreboard = %v", board)
	}
	line := s.scoreboardLine241(p)
	if !strings.Contains(line, "legacy 3 win(s)/2 loss(es)") ||
		!strings.Contains(line, "earned lifetime") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := s.scoreboard241(nil); board["legacyWins"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
	noteRewardPointsEarned241(nil, 5)
}

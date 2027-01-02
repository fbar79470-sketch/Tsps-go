package construction

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 245: Mahogany Homes scoreboard.

func TestMahoganyScoreboard245(t *testing.T) {
	p := game.NewPlayer("phase245mahogany",
		game.Location{X: 3200, Y: 3200, Z: 0})
	board := mahoganyScoreboard245(p)
	if board["points"] != 0 || board["pointsEarned"] != 0 ||
		board["contractsCompleted"] != 0 ||
		board["activeContract"] != false ||
		board["rewardsTotal"] != len(mahoganyRewards) {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Read-only: asking creates no contract state.
	if p.GetAttribute(mahoganyContractAttribute) != nil {
		t.Fatalf("scoreboard created contract state")
	}
	p.SetAttribute(mahoganyPointsAttribute, 450)
	p.SetAttribute(mahoganyPointsEarnedAttribute, 900)
	p.SetAttribute(mahoganyCompletedAttribute, 37)
	p.SetAttribute(mahoganyLastTierAttribute, 2)
	p.SetAttribute(mahoganyContractAttribute, map[string]any{
		"home": "varrock_north", "tier": 1,
		"states": map[string]any{"1": mahoganyBroken, "2": mahoganyBuilt, "3": mahoganyEmpty},
	})
	board = mahoganyScoreboard245(p)
	if board["points"] != 450 || board["pointsEarned"] != 900 ||
		board["contractsCompleted"] != 37 ||
		board["activeContract"] != true ||
		board["contractTier"] != "Novice" ||
		board["contractRemaining"] != 2 ||
		board["contractWorkTotal"] != 3 ||
		board["lastTier"] != "Adept" ||
		board["rewardsAffordable"] != 4 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := mahoganyScoreboardLine245(p)
	if !strings.Contains(line, "450 Carpenter point(s) held") ||
		!strings.Contains(line, "2 of 3 job(s) left") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := mahoganyScoreboard245(nil); board["points"] != 0 ||
		board["activeContract"] != false {
		t.Fatalf("nil scoreboard = %v", board)
	}
	// A finished contract counts its credited points
	// lifetime; a repeat reward counts nothing.
	s := &shared{}
	contract := &mahoganyContract{
		home: "varrock_north", tier: 0,
		states: map[int]int{1: mahoganyRepaired},
	}
	s.setContract(p, contract)
	s.reward(p, contract)
	s.reward(p, contract)
	if got := numInt(p.GetAttribute(mahoganyPointsEarnedAttribute)); got != 902 {
		t.Fatalf("points earned after reward = %d, want 902", got)
	}
	if got := numInt(p.GetAttribute(mahoganyPointsAttribute)); got != 452 {
		t.Fatalf("points after reward = %d, want 452", got)
	}
}

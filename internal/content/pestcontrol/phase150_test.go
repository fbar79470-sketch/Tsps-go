package pestcontrol

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 150 upstream triage: pest hitpoints table and the
// Combat Achievement commendation bonus.
func TestPhase150PestHitpointsAndBonus(t *testing.T) {
	if pestHitpoints["splatter"][0] != 13 || pestHitpoints["brawler"][2] != 113 ||
		pestHitpoints["spinner"][1] != 53 {
		t.Fatalf("pest hitpoints table wrong: %v", pestHitpoints)
	}
	p := game.NewPlayer("phase150", game.Location{})
	m := &match{s: &state{emit: func(name string, payload any) {
		if req, ok := payload.(*combatAchievementsTierRequest); ok && req.Tier == "Medium" {
			req.Claimed, req.CurrentThresholdMet = true, true
		}
	}}}
	if got := m.commendationsFor(p, 3); got != 5 {
		t.Errorf("commendations with Medium CA = %d, want 5", got)
	}
	plain := &match{s: &state{}}
	if got := plain.commendationsFor(p, 3); got != 3 {
		t.Errorf("commendations without CA = %d, want 3", got)
	}
}

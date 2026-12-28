package slayer

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 150 upstream triage: elite CA superior chance, diary
// master points, Double Trouble, Cave kraken thrall immunity.
func TestPhase150SlayerFixes(t *testing.T) {
	p, _ := newTestPlayer("phase150")
	s := &shared{emit: func(name string, payload any) {
		switch req := payload.(type) {
		case *CombatAchievementsTierEvent:
			req.Claimed, req.CurrentThresholdMet = true, true
		case *DiaryCompleteEvent:
			req.Complete = true
		}
	}}
	if rule := s.spawnRule(p, nil); rule.Chance != 150 {
		t.Errorf("elite superior chance = %d, want 150", rule.Chance)
	}
	plain := &shared{}
	if rule := plain.spawnRule(p, nil); rule.Chance != superiorChance {
		t.Errorf("plain superior chance = %d, want %d", rule.Chance, superiorChance)
	}
	if got := s.basePoints(p, &Master{ID: 6, Points: 12}); got != 15 {
		t.Errorf("Nieve diary points = %d, want 15", got)
	}
	if got := s.basePoints(p, &Master{ID: konarID, Points: 18}); got != 20 {
		t.Errorf("Konar diary points = %d, want 20", got)
	}
	if got := plain.basePoints(p, &Master{ID: 6, Points: 12}); got != 12 {
		t.Errorf("Nieve plain points = %d, want 12", got)
	}
	if !isThrallImmuneMonster("Cave kraken") {
		t.Error("Cave kraken not thrall-immune")
	}
	// Double Trouble: a Dusk kill counts as two with the
	// unlock bought, one without it.
	s.tables = &Tables{
		Unlocks:  map[int]*UnlockRow{1: {Row: 1, Bit: 3, Name: "Double Trouble"}},
		VarpIDs:  map[string]int{"slayer_rewards_unlocks": 42},
		npcNames: map[int]string{7888: "Dusk", 7889: "Dawn"},
	}
	dusk := game.NewNPC(7888, game.Location{})
	if got := s.unlockKills(p, dusk); got != 1 {
		t.Errorf("unlockKills without unlock = %d, want 1", got)
	}
	p.Session.(*fakeSession).varps[42] = 1 << 3
	if got := s.unlockKills(p, dusk); got != 2 {
		t.Errorf("unlockKills with Double Trouble = %d, want 2", got)
	}
	if got := s.unlockKills(p, game.NewNPC(7889, game.Location{})); got != 1 {
		t.Errorf("unlockKills Dawn = %d, want 1", got)
	}
}

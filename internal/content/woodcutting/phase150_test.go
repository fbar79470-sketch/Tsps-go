package woodcutting

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 150 upstream triage: the Wilderness Ent's medium
// Wilderness Diary cut-chance bonus.
func TestPhase150EntDiaryChance(t *testing.T) {
	p := game.NewPlayer("phase150", game.Location{})
	w := &woodcutting{emit: func(name string, payload any) {
		if req, ok := payload.(*DiaryCompleteRequest); ok {
			if req.Diary != "wilderness" || req.Tier != "medium" {
				t.Errorf("diary query = %s/%s, want wilderness/medium", req.Diary, req.Tier)
			}
			req.Complete = true
		}
	}}
	e := newEntTrunk(w)
	if got := e.diaryChanceMultiplier(p, Ents.NPCs[6594]); got != 1.15 {
		t.Errorf("wilderness ent multiplier = %v, want 1.15", got)
	}
	if got := e.diaryChanceMultiplier(p, Ents.NPCs[7234]); got != 1 {
		t.Errorf("guild ent multiplier = %v, want 1", got)
	}
	plain := newEntTrunk(&woodcutting{})
	if got := plain.diaryChanceMultiplier(p, Ents.NPCs[6594]); got != 1 {
		t.Errorf("no-diary multiplier = %v, want 1", got)
	}
}

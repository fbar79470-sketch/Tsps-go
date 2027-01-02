package construction

import (
	"osrs-go-server/internal/game"
	"testing"
)

// ---- carpenter outfit ----

func TestCarpenterOutfitMultiplier(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("Carpenter")
	// No outfit: multiplier 1.
	if got := s.xpMultiplier(p); got != 1 {
		t.Errorf("xpMultiplier with no outfit = %v; want 1", got)
	}
	// Full set: 1 + 0.4 + 0.8 + 0.6 + 0.2 + 0.5 = 1.025.
	for _, piece := range carpenterPieces {
		p.Equipment().Set(piece.slot, game.NewItem(s.carpenterPieceID(piece.gameval), 1))
	}
	if got := s.xpMultiplier(p); got != 1.025 {
		t.Errorf("xpMultiplier with the full set = %v; want 1.025", got)
	}
}

func TestCarpenterEpsilon(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("CarpenterEps")
	for _, piece := range carpenterPieces {
		p.Equipment().Set(piece.slot, game.NewItem(s.carpenterPieceID(piece.gameval), 1))
	}
	// 400 XP x 1.025 = 410.00000000000006 in float64; the
	// epsilon makes the grant 410, not 409.
	if got := s.withBonusXP(p, 400); got != 410 {
		t.Errorf("withBonusXP(400) with the full set = %d; want 410", got)
	}
	// A single piece: 400 x 1.004 = 401.6 -> 401.
	p2, _ := c1TestPlayer("CarpenterHat")
	p2.Equipment().Set(game.HeadSlot, game.NewItem(s.carpenterPieceID("construction_hat"), 1))
	if got := s.withBonusXP(p2, 400); got != 401 {
		t.Errorf("withBonusXP(400) with only the hat = %d; want 401", got)
	}
}

func TestCarpenterOutfitEvent(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("CarpenterEvent")
	for _, piece := range carpenterPieces {
		p.Equipment().Set(piece.slot, game.NewItem(s.carpenterPieceID(piece.gameval), 1))
	}
	payload := map[string]any{"player": p, "multiplier": 1.0}
	s.answerMultiplier(payload)
	if got, _ := payload["multiplier"].(float64); got != 1.025 {
		t.Errorf("multiplier after the event = %v; want 1.025", got)
	}
	payload2 := map[string]any{"player": p, "setTexts": []any{}}
	s.answerEquipmentEffects(payload2)
	texts, _ := payload2["setTexts"].([]any)
	if len(texts) != 1 {
		t.Errorf("setTexts = %v; want one carpenter line", texts)
	}
}

// Phase 208: EquipmentStats emits the typed request; the
// carpenter answerer appends its line there too.
func TestCarpenterEquipmentEffectsTyped208(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("CarpenterTyped208")
	for _, piece := range carpenterPieces {
		p.Equipment().Set(piece.slot, game.NewItem(s.carpenterPieceID(piece.gameval), 1))
	}
	req := &game.EquipmentEffectsRequest{Player: p}
	s.answerEquipmentEffects(req)
	if len(req.Lines) != 1 {
		t.Errorf("typed Lines = %v, want one carpenter line", req.Lines)
	}
}

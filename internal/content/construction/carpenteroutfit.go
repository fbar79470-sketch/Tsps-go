package construction

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — CarpenterOutfit.Construction.js (56 lines): the
// carpenter's outfit — Construction XP bonus while building.
//
// HEAD construction_hat +0.4%, BODY construction_shirt
// +0.8%, LEGS construction_trousers +0.6%, FEET
// construction_boots +0.2%; the full set adds +0.5% (2.5%
// total). Grants are whole XP: withBonusXP applies the
// multiplier with the Firemaking +1e-6 epsilon so a fractional
// grant (e.g. 400 x 1.025 = 410.00000000000006) truncates to
// the right whole number.

// carpenterPieces are the outfit pieces by equipment slot.
var carpenterPieces = []struct {
	slot     int
	gameval  string
	bonusPct float64
}{
	{game.HeadSlot, "construction_hat", 0.4},
	{game.BodySlot, "construction_shirt", 0.8},
	{game.LegSlot, "construction_trousers", 0.6},
	{game.FeetSlot, "construction_boots", 0.2},
}

// carpenterPieceID resolves an outfit piece's item id. The
// objID resolver already caches per gameval name.
func (s *shared) carpenterPieceID(gameval string) int {
	return s.objID(gameval, "")
}

// xpMultiplier returns a player's Construction XP
// multiplier from the carpenter's outfit
// (CarpenterOutfit.Construction.js:12-30).
func (s *shared) xpMultiplier(p *game.Player) float64 {
	if p == nil {
		return 1
	}
	multiplier := 1.0
	worn := 0
	for _, piece := range carpenterPieces {
		if p.Equipment().ItemAt(piece.slot).ID() == s.carpenterPieceID(piece.gameval) {
			multiplier += piece.bonusPct / 100
			worn++
		}
	}
	if worn == len(carpenterPieces) {
		multiplier += 0.5 / 100
	}
	return multiplier
}

// withBonusXP applies the carpenter's outfit multiplier to a
// whole-XP grant (CarpenterOutfit.Construction.js:32-40).
// The +1e-6 epsilon is the Firemaking treatment: float64
// multiplication can land a hair under the whole number
// (400 x 1.025 = 409.99999999999994), and truncating that
// would pay 409 instead of 410. A method (not a package
// function) so it resolves piece ids through the shared
// that owns the tables.
func (s *shared) withBonusXP(p *game.Player, xp int) int {
	return int(float64(xp)*s.xpMultiplier(p) + 1e-6)
}

// answerMultiplier answers the construction:outfit-multiplier
// query (CarpenterOutfit.Construction.js:42-48): the payload
// is a map with player + multiplier, multiplied in place.
func (s *shared) answerMultiplier(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := m["player"].(*game.Player)
	if p == nil {
		return
	}
	multiplier, _ := m["multiplier"].(float64)
	if multiplier == 0 {
		multiplier = 1
	}
	m["multiplier"] = multiplier * s.xpMultiplier(p)
}

// answerEquipmentEffects appends the outfit's set text to
// the equipment:effects payload
// (CarpenterOutfit.Construction.js:50-56).
func (s *shared) answerEquipmentEffects(payload any) {
	// Phase 208: EquipmentStats emits the typed request;
	// the map shape is kept for other emitters.
	var p *game.Player
	var req *game.EquipmentEffectsRequest
	var m map[string]any
	switch event := payload.(type) {
	case *game.EquipmentEffectsRequest:
		req = event
		if req != nil {
			p = req.Player
		}
	case map[string]any:
		m = event
		p, _ = m["player"].(*game.Player)
	}
	if p == nil || p.Equipment() == nil {
		return
	}
	worn := 0
	for _, piece := range carpenterPieces {
		if p.Equipment().ItemAt(piece.slot).ID() == s.carpenterPieceID(piece.gameval) {
			worn++
		}
	}
	if worn == 0 {
		return
	}
	if req != nil {
		req.Lines = append(req.Lines,
			"Carpenter's outfit: +2.5% Construction XP (full set)")
		return
	}
	texts, _ := m["setTexts"].([]any)
	texts = append(texts, "Carpenter's outfit: +2.5% Construction XP (full set)")
	m["setTexts"] = texts
}

// registerCarpenterOutfit wires the carpenter's outfit
// (CarpenterOutfit.Construction.js attachCarpenterOutfit).
func (s *shared) registerCarpenterOutfit(api *plugins.Api) {
	api.OnCustomEvent("construction:outfit-multiplier", func(payload any) {
		s.answerMultiplier(payload)
	})
	api.OnCustomEvent("equipment:effects", func(payload any) {
		s.answerEquipmentEffects(payload)
	})
}

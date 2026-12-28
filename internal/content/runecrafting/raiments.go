package runecrafting

// Raiments of the Eye (Raiments.Runecrafting.js, 71 lines):
// extra runes when crafting at an altar. Each worn piece
// (hat, robe top, robe bottoms, boots, in any dye) is
// worth 10% and the full set 20% more, 60% in all. The
// bonus is floor(R/10)*M for the R runes made before it,
// with M 1, 2, 3 or 6 for 1, 2, 3 or 4 pieces; when 10
// does not divide R there is a chance of one more share,
// (R mod 10)/10. Bonus runes give no extra XP.

import (
	"strings"

	"osrs-go-server/internal/game"
)

// raimentPieces is PIECES (Raiments.Runecrafting.js:29-34):
// the equipment slot and the cache-name prefix each piece
// (and its dyed forms) starts with.
var raimentPieces = []struct {
	slot   int
	prefix string
}{
	{slot: game.HeadSlot, prefix: "Hat of the Eye"},
	{slot: game.BodySlot, prefix: "Robe top of the Eye"},
	{slot: game.LegSlot, prefix: "Robe bottoms of the Eye"},
	{slot: game.FeetSlot, prefix: "Boots of the Eye"},
}

// raimentMultiplierByPieces is MULTIPLIER_BY_PIECES
// (Raiments.Runecrafting.js:31): 10% each, and the set's
// 20% on top of the fourth.
var raimentMultiplierByPieces = []int{0, 1, 2, 3, 6}

// raimentSetText is SET_TEXT (Raiments.Runecrafting.js:33):
// the full set in the equipment effects panel (enum 3047).
const raimentSetText = 30

// raimentPieceName is pieceName
// (Raiments.Runecrafting.js:40-43): the worn item's cache
// name, "" when nothing is worn there.
func (s *shared) raimentPieceName(p *game.Player, slot int) string {
	t := s.tablesOrNil()
	if t == nil || p == nil {
		return ""
	}
	id := p.Equipment().ItemAt(slot).ID()
	if id <= 0 {
		return ""
	}
	if def := t.defs.GetItem(id); def != nil {
		return def.Name
	}
	return ""
}

// piecesWorn is piecesWorn
// (Raiments.Runecrafting.js:46-50): how many of the four
// pieces the player wears.
func (s *shared) piecesWorn(p *game.Player) int {
	if p == nil {
		return 0
	}
	worn := 0
	for _, piece := range raimentPieces {
		if strings.HasPrefix(s.raimentPieceName(p, piece.slot), piece.prefix) {
			worn++
		}
	}
	return worn
}

// bonusFor is bonusFor (Raiments.Runecrafting.js:58-64):
// the bonus runes for `runes` made with `pieces` worn — a
// whole floor(R/10) share per M, plus the remainder's
// chance of one more.
func bonusFor(runes, pieces int, randFloat func() float64) int {
	multiplier := 0
	if pieces >= 0 && pieces < len(raimentMultiplierByPieces) {
		multiplier = raimentMultiplierByPieces[pieces]
	}
	if multiplier <= 0 || runes <= 0 {
		return 0
	}
	whole := runes / 10
	remainder := runes % 10
	extra := 0
	if remainder > 0 && randFloat()*10 < float64(remainder) {
		extra = 1
	}
	return (whole + extra) * multiplier
}

// bonusRunes is bonusRunes
// (Raiments.Runecrafting.js:67-69): the bonus runes a
// player's raiments add to `runes` made at an altar.
func (s *shared) bonusRunes(p *game.Player, runes int) int {
	return bonusFor(runes, s.piecesWorn(p), s.rand.Float64)
}

// addRaimentsSetText is addSetText
// (Raiments.Runecrafting.js:52-54): the full set adds its
// line to the equipment effects panel.
func (s *shared) addRaimentsSetText(payload any) {
	req, ok := payload.(*game.EquipmentEffectsRequest)
	if !ok || req == nil {
		return
	}
	if s.piecesWorn(req.Player) == len(raimentPieces) {
		req.SetTexts = append(req.SetTexts, raimentSetText)
	}
}

// registerRaiments wires the raiments hook
// (Raiments.Runecrafting.js:36-38).
func (s *shared) registerRaiments() {
	if s.api == nil {
		return
	}
	s.api.OnCustomEvent("equipment:effects", s.addRaimentsSetText)
}

package gracefuloutfit

// Phase 251 gap fix: Graceful outfit scoreboard.
//
// The outfit's standing left no record — pieces worn,
// the live restore bonus and whether the full-set bonus
// was active were visible only indirectly through run
// energy and the equipment panel. ::graceful /
// graceful:scoreboard now report the standing anywhere;
// a worn-signature change that lands on a positive
// bonus counts one activation lifetime (a change to
// the full six-piece set counts separately, and the
// per-tick restore calls with an unchanged signature
// count nothing). Read-only otherwise.

import (
	"fmt"
	"math"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime graceful totals (Phase 251).
const (
	activationsAttr251 = "graceful:activations"
	fullSetAttr251     = "graceful:full-set-activations"
	bestPiecesAttr251  = "graceful:best-pieces"
)

func attr251(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	switch v := p.GetAttribute(key).(type) {
	case int:
		if v > 0 {
			return v
		}
	case float64:
		if v > 0 {
			return int(v)
		}
	}
	return 0
}

func bump251(p *game.Player, key string) {
	if p != nil {
		p.SetAttribute(key, attr251(p, key)+1)
	}
}

// wornPieces251 lists the graceful pieces currently
// worn (prefix names, PIECES order) and their total
// Wiki weight in kg.
func wornPieces251(p *game.Player) ([]string, float64) {
	worn := []string{}
	weight := 0.0
	if p == nil || p.Equipment() == nil {
		return worn, weight
	}
	for _, pc := range pieces {
		name := itemName(p, p.Equipment().ItemAt(pc.slot))
		if name != "" && strings.HasPrefix(name, pc.prefix) {
			worn = append(worn, pc.prefix)
			weight += pc.weightKg
		}
	}
	return worn, weight
}

// effectivePieces251 derives the effective piece count
// (worn plus a substitute cape) from the bonus itself,
// so recording never re-runs the skillcape query the
// restore modifier just made: any bonus beyond the worn
// pieces' own percents (and the set bonus at six) means
// a substitute cape is counting.
func effectivePieces251(worn []string, bonus float64) (int, bool) {
	own := 0.0
	for _, pc := range pieces {
		for _, prefix := range worn {
			if prefix == pc.prefix {
				own += pc.percent
			}
		}
	}
	if len(worn) >= len(pieces) {
		return len(worn), false
	}
	if bonus-own > 0.001 {
		return len(worn) + 1, true
	}
	return len(worn), false
}

// recordActivation251 counts one signature change that
// landed on a positive bonus, the full-set subset, and
// the best piece count seen. Called only from the
// restore modifier's cache-miss path, never per tick.
func (s *outfit) recordActivation251(p *game.Player, bonus float64) {
	if p == nil || bonus <= 0 {
		return
	}
	worn, _ := wornPieces251(p)
	count, _ := effectivePieces251(worn, bonus)
	bump251(p, activationsAttr251)
	if count >= len(pieces) {
		bump251(p, fullSetAttr251)
	}
	if count > attr251(p, bestPiecesAttr251) {
		p.SetAttribute(bestPiecesAttr251, count)
	}
}

// gracefulScoreboard251 is the scoreboard snapshot:
// lifetime activations, pieces worn of six, the live
// restore bonus and worn weight. Read-only.
func (s *outfit) gracefulScoreboard251(p *game.Player) map[string]any {
	board := map[string]any{
		"activations": 0, "fullSetActivations": 0,
		"bestPieces": 0, "piecesWorn": 0,
		"piecesTotal": len(pieces), "fullSet": false,
		"substituteCape": false, "bonusPercent": 0,
		"weightKg": 0.0, "wornPieces": []string{},
	}
	if p == nil {
		return board
	}
	board["activations"] = attr251(p, activationsAttr251)
	board["fullSetActivations"] = attr251(p, fullSetAttr251)
	board["bestPieces"] = attr251(p, bestPiecesAttr251)
	worn, weight := wornPieces251(p)
	bonus := s.energyRestoreBonus(p)
	count, substitute := effectivePieces251(worn, bonus)
	board["piecesWorn"] = count
	board["fullSet"] = count >= len(pieces)
	board["substituteCape"] = substitute
	board["bonusPercent"] = int(math.Round(bonus * 100))
	board["weightKg"] = weight
	board["wornPieces"] = worn
	return board
}

// gracefulScoreboardLine251 renders the scoreboard.
func (s *outfit) gracefulScoreboardLine251(p *game.Player) string {
	board := s.gracefulScoreboard251(p)
	return fmt.Sprintf(
		"Graceful: %d/%d piece(s) worn, +%d%% run "+
			"energy restore; %d activation(s) lifetime.",
		board["piecesWorn"], board["piecesTotal"],
		board["bonusPercent"], board["activations"])
}

func (s *outfit) registerGracefulScoreboard251(api *plugins.Api) {
	for _, key := range []string{
		activationsAttr251, fullSetAttr251,
		bestPiecesAttr251,
	} {
		api.PersistAttribute(key, 0)
	}
	api.RegisterCommand("graceful",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.gracefulScoreboardLine251(event.Player))
			return true
		}, game.RightsNone, "Graceful outfit scoreboard")
	// graceful:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("graceful:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.gracefulScoreboard251(p) {
				req[key] = value
			}
		})
}

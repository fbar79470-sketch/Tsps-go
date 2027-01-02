package smallbatch

// Phase 236 gap fixes: chef/forger Demonic Pacts and the
// Giants' Foundry scoreboard (Pest Control's scoreboard
// lands in its own package, pestcontrol/scoreboard236.go).
//
//   - Only echo/leech/sparing/siphon/momentum/swift/greed/
//     fury/ward/aegis/precision/focus/sorcery/devotion/
//     endurance/vitality/reaper/delver/forager/angler/
//     trapper/pilferer/runesmith/alchemist/artisan pacts
//     existed (Phases 223-235); ::league pact refused the
//     rest, and Cooking/Smithing had no boost pact. Chef
//     (Cooking) and forger (Smithing) join them on the same
//     landed-hit seam. Firemaking/Fletching/Farming/
//     Construction still have none.
//   - Giants' Foundry tracked reputation, swords and the
//     preform with no scoreboard, and spending reputation
//     in Kovac's shop erased the only record of earning
//     it. ::foundry / giants-foundry:scoreboard now report
//     the standing and handing in a sword counts a
//     lifetime reputation-earned total.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Chef / forger pacts ----------------------------------------------------

// pactChef236 is the chef pact: Cooking +1 per landed
// hit, capped like aegis/precision (Phase 228), so it
// tops current Cooking up to at most max+5 and never
// lowers a higher boost.
func pactChef236(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "chef", game.SkillCooking)
}

// pactForger236 is the forger pact: Smithing +1 per
// landed hit.
func pactForger236(event *plugins.CombatHitResolvedEvent) int {
	return pactBoost228(event, "forger", game.SkillSmithing)
}

func registerLeaguePacts236(api *plugins.Api) {
	api.OnCombatHitResolved(
		func(event *plugins.CombatHitResolvedEvent) {
			pactChef236(event)
			pactForger236(event)
		})
}

// --- Giants' Foundry scoreboard ---------------------------------------------

const foundryReputationEarnedAttr236 = "giants-foundry:reputation-earned"

// foundryBladeReputation236 is the colossal blade's shop
// price, the headline reward the scoreboard measures
// against (batch198_items.go reward shop).
const foundryBladeReputation236 = 5000

// foundryReputationEarned236 records handing in a sword:
// rep more lifetime reputation earned, a total spending
// cannot erase. No such counter existed before.
func foundryReputationEarned236(p *game.Player, rep int) {
	if p == nil || rep <= 0 {
		return
	}
	p.SetAttribute(foundryReputationEarnedAttr236,
		attrInt194(p, foundryReputationEarnedAttr236)+rep)
}

// foundryScoreboard236 is the scoreboard snapshot: the
// asking player's reputation held and earned lifetime,
// swords handed in, the preform in progress (tier, tool
// stage, temperature), and colossal-blade standing.
func foundryScoreboard236(p *game.Player) map[string]any {
	board := map[string]any{
		"reputation": 0, "reputationEarned": 0, "swords": 0,
		"preformTier": 0, "toolStage": 0, "temperature": 0,
		"bladeAffordable":       false,
		"bladeReputationNeeded": foundryBladeReputation236,
	}
	if p == nil {
		return board
	}
	reputation := attrInt194(p, "giants-foundry:reputation")
	if reputation < 0 {
		reputation = 0
	}
	board["reputation"] = reputation
	board["reputationEarned"] = attrInt194(p,
		foundryReputationEarnedAttr236)
	board["swords"] = attrInt194(p, "giants-foundry:swords")
	board["preformTier"] = attrInt194(p,
		"giants-foundry:preform-tier")
	board["toolStage"] = attrInt194(p, "giants-foundry:tool-stage")
	board["temperature"] = attrInt194(p,
		"giants-foundry:temperature")
	board["bladeAffordable"] =
		reputation >= foundryBladeReputation236
	if reputation < foundryBladeReputation236 {
		board["bladeReputationNeeded"] =
			foundryBladeReputation236 - reputation
	} else {
		board["bladeReputationNeeded"] = 0
	}
	return board
}

// foundryScoreboardLine236 renders the scoreboard.
func foundryScoreboardLine236(p *game.Player) string {
	board := foundryScoreboard236(p)
	line := fmt.Sprintf(
		"Giants' Foundry: %d reputation held (%d earned "+
			"lifetime), %d sword(s) handed in.",
		board["reputation"], board["reputationEarned"],
		board["swords"])
	if tier, _ := board["preformTier"].(int); tier > 0 {
		line += fmt.Sprintf(
			" Preform tier %d at tool stage %d, "+
				"temperature %d.",
			tier, board["toolStage"], board["temperature"])
	}
	if affordable, _ := board["bladeAffordable"].(bool); affordable {
		line += " Colossal blade affordable."
	} else {
		line += fmt.Sprintf(
			" Colossal blade needs %d more reputation.",
			board["bladeReputationNeeded"])
	}
	return line
}

func registerFoundry236(api *plugins.Api) {
	api.PersistAttribute(foundryReputationEarnedAttr236, 0)
	api.RegisterCommand("foundry",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				foundryScoreboardLine236(event.Player))
			return true
		}, game.RightsNone, "Giants' Foundry scoreboard")
	// giants-foundry:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("giants-foundry:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range foundryScoreboard236(p) {
				req[key] = value
			}
		})
}

package construction

// Phase 245 gap fix: Mahogany Homes scoreboard.
//
// Carpenter points were spent in Amy's reward shop and
// the contract standing (active home/tier, work left,
// contracts completed) was visible only in contractor
// dialogue and the completion message; no player
// scoreboard reported it, and lifetime points earned
// were never counted (spending erased the record).
// ::mahogany / mahogany-homes:scoreboard now report it
// anywhere; a finished contract counts its credited
// points into the persisted lifetime total (shop
// spending counts nothing). Read-only otherwise:
// derived from the persisted contract/points/completed
// attributes without allocating contract state.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// mahoganyPointsEarnedAttribute is the persisted
// lifetime Carpenter points total (Phase 245).
const mahoganyPointsEarnedAttribute = "construction:carpenter-points-earned"

// mahoganyTierName245 names a tier index, "" when out
// of range (a stale contract tier must not panic the
// scoreboard).
func mahoganyTierName245(index int) string {
	if index < 0 || index >= len(mahoganyTiers) {
		return ""
	}
	return mahoganyTiers[index].Name
}

// mahoganyScoreboard245 is the scoreboard snapshot:
// points held and earned lifetime, contracts completed
// against the cap, the active contract (home, city,
// tier, work left of total), the last tier taken, and
// how many shop rewards the points held afford.
// Read-only.
func mahoganyScoreboard245(p *game.Player) map[string]any {
	board := map[string]any{
		"points": 0, "pointsEarned": 0,
		"contractsCompleted": 0,
		"contractsCap":       mahoganyCompletedCap,
		"activeContract":     false,
		"contractHome":       "", "contractCity": "",
		"contractTier": "", "contractTierIndex": -1,
		"contractRemaining": 0, "contractWorkTotal": 0,
		"lastTier": "", "lastTierIndex": -1,
		"rewardsAffordable": 0,
		"rewardsTotal":      len(mahoganyRewards),
	}
	if p == nil {
		return board
	}
	points := numInt(p.GetAttribute(mahoganyPointsAttribute))
	if points < 0 {
		points = 0
	}
	board["points"] = points
	earned := numInt(p.GetAttribute(mahoganyPointsEarnedAttribute))
	if earned < 0 {
		earned = 0
	}
	board["pointsEarned"] = earned
	completed := numInt(p.GetAttribute(mahoganyCompletedAttribute))
	if completed < 0 {
		completed = 0
	}
	if completed > mahoganyCompletedCap {
		completed = mahoganyCompletedCap
	}
	board["contractsCompleted"] = completed
	if contract := contractOf(p); contract != nil {
		board["activeContract"] = true
		board["contractHome"] = contract.home
		if home := mahoganyHomeByKey[contract.home]; home != nil {
			board["contractCity"] = home.city
		}
		board["contractTier"] = mahoganyTierName245(contract.tier)
		board["contractTierIndex"] = contract.tier
		board["contractRemaining"] = mahoganyRemaining(contract)
		board["contractWorkTotal"] = len(contract.states)
	}
	if raw := p.GetAttribute(mahoganyLastTierAttribute); raw != nil {
		index := numInt(raw)
		board["lastTier"] = mahoganyTierName245(index)
		board["lastTierIndex"] = index
	}
	affordable := 0
	for i := range mahoganyRewards {
		if points >= mahoganyRewards[i].cost {
			affordable++
		}
	}
	board["rewardsAffordable"] = affordable
	return board
}

// mahoganyScoreboardLine245 renders the scoreboard.
func mahoganyScoreboardLine245(p *game.Player) string {
	board := mahoganyScoreboard245(p)
	line := fmt.Sprintf(
		"Mahogany Homes: %d Carpenter point(s) held "+
			"(%d earned lifetime), %d contract(s) completed",
		board["points"], board["pointsEarned"],
		board["contractsCompleted"])
	if board["activeContract"] == true {
		line += fmt.Sprintf(
			"; active %s contract at %s, %d of %d job(s) left",
			board["contractTier"], board["contractHome"],
			board["contractRemaining"],
			board["contractWorkTotal"])
		if city, _ := board["contractCity"].(string); city != "" {
			line += " (" + city + ")"
		}
	} else {
		line += "; no active contract"
	}
	line += fmt.Sprintf("; %d of %d reward(s) affordable.",
		board["rewardsAffordable"], board["rewardsTotal"])
	return line
}

func registerMahoganyScoreboard245(api *plugins.Api) {
	api.PersistAttribute(mahoganyPointsEarnedAttribute, 0)
	api.RegisterCommand("mahogany",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				mahoganyScoreboardLine245(event.Player))
			return true
		}, game.RightsNone, "Mahogany Homes scoreboard")
	// mahogany-homes:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("mahogany-homes:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range mahoganyScoreboard245(p) {
				req[key] = value
			}
		})
}

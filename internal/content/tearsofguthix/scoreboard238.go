package tearsofguthix

// Phase 238 gap fix: Tears of Guthix scoreboard.
//
// Drinking tracked only the personal best and overwrote
// the last-visit record, so visits and tears collected
// had no lifetime record and there was no scoreboard.
// ::tears / tears-of-guthix:scoreboard now report the
// standing, and drinking counts the visit and its tears
// into persisted lifetime totals.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	visitsAttr238         = "tears-of-guthix:visits"
	tearsCollectedAttr238 = "tears-of-guthix:tears-collected"
)

// noteDrink238 records drinking from the bowl: one more
// lifetime visit and tears more tears collected, totals
// the last-visit overwrite cannot erase. No such
// counters existed before.
func noteDrink238(p *game.Player, tears int) {
	if p == nil {
		return
	}
	p.SetAttribute(visitsAttr238,
		attrNumber(p, visitsAttr238)+1)
	if tears > 0 {
		p.SetAttribute(tearsCollectedAttr238,
			attrNumber(p, tearsCollectedAttr238)+tears)
	}
}

// scoreboard238 is the scoreboard snapshot: lifetime
// visits, tears collected and personal best, stories
// told to Juna, and the last visit's day (0 for never).
func scoreboard238(p *game.Player) map[string]any {
	board := map[string]any{
		"visits": 0, "tearsCollected": 0, "personalBest": 0,
		"stories": 0, "lastVisitDay": int64(0),
	}
	if p == nil {
		return board
	}
	board["visits"] = attrNumber(p, visitsAttr238)
	board["tearsCollected"] = attrNumber(p,
		tearsCollectedAttr238)
	board["personalBest"] = attrNumber(p,
		personalBestAttribute)
	board["stories"] = stories(p)
	if last, ok := p.GetAttribute(
		lastVisitAttribute).(map[string]any); ok {
		switch day := last["day"].(type) {
		case int64:
			board["lastVisitDay"] = day
		case int:
			board["lastVisitDay"] = int64(day)
		case float64:
			board["lastVisitDay"] = int64(day)
		}
	}
	return board
}

// scoreboardLine238 renders the scoreboard.
func scoreboardLine238(p *game.Player) string {
	board := scoreboard238(p)
	return fmt.Sprintf(
		"Tears of Guthix: %d visit(s), %d tear(s) "+
			"collected lifetime, personal best %d, "+
			"%d stor(ies) told to Juna.",
		board["visits"], board["tearsCollected"],
		board["personalBest"], board["stories"])
}

func registerScoreboard238(api *plugins.Api) {
	api.PersistAttribute(visitsAttr238, 0)
	api.PersistAttribute(tearsCollectedAttr238, 0)
	api.RegisterCommand("tears",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				scoreboardLine238(event.Player))
			return true
		}, game.RightsNone, "Tears of Guthix scoreboard")
	// tears-of-guthix:scoreboard {player, ...}: fills
	// the snapshot fields into the request map.
	api.OnCustomEvent("tears-of-guthix:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range scoreboard238(p) {
				req[key] = value
			}
		})
}

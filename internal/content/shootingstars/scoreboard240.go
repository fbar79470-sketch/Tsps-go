package shootingstars

// Phase 240 gap fix: Shooting Stars scoreboard.
//
// Stardust was spent with Dusuri and charged into
// celestial rings with no scoreboard and no lifetime
// record of dust mined or successful attempts (only the
// owner ::star world report existed). ::stars /
// shooting-stars:scoreboard now report the standing, and
// every successful attempt counts its dust and itself
// into persisted lifetime totals spending cannot erase.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	stardustEarnedAttr240 = "shooting-stars:stardust-earned"
	successesAttr240      = "shooting-stars:successes"
)

// noteDust240 records one successful attempt: its dust
// joins the lifetime earned total and the success count
// rises.
func noteDust240(p *game.Player, points int) {
	if p == nil || points <= 0 {
		return
	}
	p.SetAttribute(stardustEarnedAttr240,
		attributeInt(p, stardustEarnedAttr240)+points)
	p.SetAttribute(successesAttr240,
		attributeInt(p, successesAttr240)+1)
}

// scoreboard240 is the scoreboard snapshot: dust carried
// and earned lifetime, successes, stars personally
// found, discovery bonus left, and the Dusuri/mined
// flags. Read-only.
func (s *stars) scoreboard240(p *game.Player) map[string]any {
	board := map[string]any{
		"stardustCarried": 0, "stardustEarned": 0,
		"successes": 0, "starsFound": 0, "bonusDust": 0,
		"traderMet": false, "mined": false,
	}
	if p == nil {
		return board
	}
	if s.tablesOK() && p.Inventory() != nil {
		board["stardustCarried"] =
			p.Inventory().GetAmount(s.tables.StardustID)
	}
	board["stardustEarned"] = attributeInt(p, stardustEarnedAttr240)
	board["successes"] = attributeInt(p, successesAttr240)
	board["starsFound"] = attributeInt(p, StarsFoundAttribute)
	board["bonusDust"] = bonusDust(p)
	board["traderMet"] = hasMetTrader(p)
	board["mined"] = hasMined(p)
	return board
}

// scoreboardLine240 renders the scoreboard.
func (s *stars) scoreboardLine240(p *game.Player) string {
	board := s.scoreboard240(p)
	return fmt.Sprintf(
		"Shooting Stars: %d stardust carried, %d mined "+
			"lifetime over %d successful attempt(s); "+
			"%d star(s) personally found, %d bonus dust left.",
		board["stardustCarried"], board["stardustEarned"],
		board["successes"], board["starsFound"],
		board["bonusDust"])
}

func (s *stars) registerScoreboard240(api *plugins.Api) {
	api.PersistAttribute(stardustEarnedAttr240, 0)
	api.PersistAttribute(successesAttr240, 0)
	api.RegisterCommand("stars",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.scoreboardLine240(event.Player))
			return true
		}, game.RightsNone, "Shooting Stars scoreboard")
	// shooting-stars:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("shooting-stars:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.scoreboard240(p) {
				req[key] = value
			}
		})
}

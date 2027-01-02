package castlewars

// Phase 240 gap fix: Castle Wars scoreboard command.
//
// Games/wins/losses lived only on the lobby scoreboard
// object, and tickets were spent in the reward shop with
// no lifetime record of tickets earned. ::castlewars /
// castlewars:scoreboard now report the standing anywhere,
// and every ticket delivered at game end counts into a
// persisted lifetime total spending cannot erase.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const ticketsEarnedAttr240 = "castlewars:tickets-earned"

// noteTickets240 records tickets delivered to a real
// player (bots earn no record, matching player-result).
func noteTickets240(p *game.Player, delivered int) {
	if p == nil || delivered <= 0 || p.IsPlayerBot() {
		return
	}
	p.SetAttribute(ticketsEarnedAttr240,
		scoreboardCount(p, ticketsEarnedAttr240)+delivered)
}

// scoreboard240 is the scoreboard snapshot: the player's
// games/wins/losses/ties, tickets carried and earned
// lifetime, and both teams' season wins. Read-only.
func (s *state) scoreboard240(p *game.Player) map[string]any {
	totals := s.scoreboardTotals()
	board := map[string]any{
		"games": 0, "wins": 0, "losses": 0, "ties": 0,
		"ticketsCarried": 0, "ticketsEarned": 0,
		"saradominSeasonWins": totals[teamSaradomin],
		"zamorakSeasonWins":   totals[teamZamorak],
	}
	if p == nil {
		return board
	}
	games := scoreboardCount(p, scoreboardGamesKey)
	wins := scoreboardCount(p, scoreboardWinsKey)
	losses := scoreboardCount(p, scoreboardLossesKey)
	ties := games - wins - losses
	if ties < 0 {
		ties = 0
	}
	board["games"] = games
	board["wins"] = wins
	board["losses"] = losses
	board["ties"] = ties
	if inv := p.Inventory(); inv != nil {
		board["ticketsCarried"] = inv.GetAmount(itemCastleWarsTicket)
	}
	board["ticketsEarned"] = scoreboardCount(p, ticketsEarnedAttr240)
	return board
}

// scoreboardLine240 renders the scoreboard.
func (s *state) scoreboardLine240(p *game.Player) string {
	board := s.scoreboard240(p)
	return fmt.Sprintf(
		"Castle Wars: %d game(s), %d won, %d lost, %d tied; "+
			"%d ticket(s) carried, %d earned lifetime. "+
			"Season wins: Saradomin %d, Zamorak %d.",
		board["games"], board["wins"], board["losses"],
		board["ties"], board["ticketsCarried"],
		board["ticketsEarned"], board["saradominSeasonWins"],
		board["zamorakSeasonWins"])
}

func (s *state) registerScoreboard240(api *plugins.Api) {
	api.PersistAttribute(ticketsEarnedAttr240, 0)
	api.RegisterCommand("castlewars",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.scoreboardLine240(event.Player))
			return true
		}, game.RightsNone, "Castle Wars scoreboard")
	// castlewars:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("castlewars:scoreboard",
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

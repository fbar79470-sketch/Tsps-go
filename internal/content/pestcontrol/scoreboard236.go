package pestcontrol

// Phase 236 gap fix: Pest Control scoreboard.
//
// Commendation points, the waiting boat and the live match
// were tracked with no scoreboard, and wins were never
// counted at all (pest-control:won fired for diaries, but
// no per-player total existed). ::pestcontrol /
// pest-control:scoreboard now report the standing, and a
// rewarded win increments the persisted wins counter.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const winsAttr236 = "pest-control:wins"

// getWins236 reads the persisted wins counter, tolerating
// a float64 round-trip through the save like getPoints.
func getWins236(p *game.Player) int {
	if p == nil {
		return 0
	}
	switch v := p.GetAttribute(winsAttr236).(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return 0
}

// noteWin236 records a rewarded win in the lifetime wins
// counter, which never existed before.
func noteWin236(p *game.Player) {
	if p == nil {
		return
	}
	p.SetAttribute(winsAttr236, getWins236(p)+1)
}

// scoreboard236 is the scoreboard snapshot: commendation
// points held and their cap, lifetime rewarded wins,
// whether the player is in a match, and the boat they are
// waiting on ("" when none).
func scoreboard236(p *game.Player) map[string]any {
	board := map[string]any{
		"points": 0, "pointsCap": maxCommendations,
		"wins": 0, "inMatch": false, "waitingBoat": "",
	}
	if p == nil {
		return board
	}
	board["points"] = getPoints(p)
	board["wins"] = getWins236(p)
	board["inMatch"] = p.GetAttribute(matchAttr) != nil
	if boat, ok := p.GetAttribute(waitingBoatAttr).(string); ok {
		board["waitingBoat"] = boat
	}
	return board
}

// scoreboardLine236 renders the scoreboard.
func scoreboardLine236(p *game.Player) string {
	board := scoreboard236(p)
	line := fmt.Sprintf(
		"Pest Control: %d/%d commendation point(s), "+
			"%d win(s).",
		board["points"], board["pointsCap"], board["wins"])
	if inMatch, _ := board["inMatch"].(bool); inMatch {
		line += " In a match."
	} else if boat, _ := board["waitingBoat"].(string); boat != "" {
		line += fmt.Sprintf(" Waiting on the %s boat.", boat)
	}
	return line
}

func (s *state) registerScoreboard236(api *plugins.Api) {
	api.PersistAttribute(winsAttr236, 0)
	api.RegisterCommand("pestcontrol",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				scoreboardLine236(event.Player))
			return true
		}, game.RightsNone, "Pest Control scoreboard")
	// pest-control:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("pest-control:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range scoreboard236(p) {
				req[key] = value
			}
		})
}

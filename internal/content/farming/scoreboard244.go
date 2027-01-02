package farming

// Phase 244 gap fix: Tithe Farm scoreboard + lifetime
// points/fruit.
//
// Reward points were spent in Gricoller's shop (and
// refunded for outfit pieces) and the sack score reset
// on leaving, so no lifetime record survived; the
// standing was visible only on the in-farm overlay and
// the deposit message. ::tithe / tithe-farm:scoreboard
// now report it anywhere, and a fruit deposit counts
// its capped credited points and fruit into the
// persisted lifetime totals (outfit refunds count
// nothing).

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// titheScoreboard244 is the scoreboard snapshot:
// points held against the cap, lifetime points earned
// and fruit deposited, the current sack score, the
// Bologa unlock and whether the player is in the
// field. Read-only: the stored tithe map is read
// without creating the farm state.
func (s *shared) titheScoreboard244(p *game.Player) map[string]any {
	board := map[string]any{
		"points": 0, "pointsCap": titheMaxPoints,
		"pointsEarned": 0, "fruitDeposited": 0,
		"sackScore": 0, "bologaUnlocked": false,
		"inFarm": false,
	}
	if p == nil {
		return board
	}
	board["inFarm"] = titheInField(p)
	farm, _ := p.GetAttribute(farmAttribute).(map[string]any)
	score, _ := farm["tithe"].(map[string]any)
	if score == nil {
		return board
	}
	board["points"] = stInt(score, "points")
	board["pointsEarned"] = stInt(score, "pointsEarned")
	board["fruitDeposited"] = stInt(score, "fruitDeposited")
	board["sackScore"] = stInt(score, "score")
	board["bologaUnlocked"] = stBool(score, "bologa")
	return board
}

// titheScoreboardLine244 renders the scoreboard.
func (s *shared) titheScoreboardLine244(p *game.Player) string {
	board := s.titheScoreboard244(p)
	line := fmt.Sprintf(
		"Tithe Farm: %d of %d reward point(s), "+
			"%d point(s) earned and %d fruit deposited lifetime, "+
			"%d fruit in the sack",
		board["points"], board["pointsCap"],
		board["pointsEarned"], board["fruitDeposited"],
		board["sackScore"])
	if board["bologaUnlocked"] == true {
		line += "; grape blessings unlocked"
	}
	return line + "."
}

func (s *shared) registerScoreboard244(api *plugins.Api) {
	api.RegisterCommand("tithe",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.titheScoreboardLine244(event.Player))
			return true
		}, game.RightsNone, "Tithe Farm scoreboard")
	// tithe-farm:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("tithe-farm:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.titheScoreboard244(p) {
				req[key] = value
			}
		})
}

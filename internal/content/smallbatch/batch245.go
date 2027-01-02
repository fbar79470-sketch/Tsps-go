package smallbatch

// Phase 245 gap fix: Tai Bwo Wannai Cleanup
// scoreboard.
//
// Village favour was visible only in the hack message
// and Gabooty's dialogue, and the distance to his 60%
// trading gate was never derived; favour spent through
// spend-favour also erased the earning record, with no
// lifetime total. ::taibwo /
// tai-bwo-wannai-cleanup:scoreboard now report the
// standing anywhere; a favour gain counts its capped
// credited points into the persisted lifetime total
// (spending counts nothing). Read-only otherwise.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// taiBwoFavourEarnedAttr245 is the persisted lifetime
// favour points credited (Phase 245).
const taiBwoFavourEarnedAttr245 = "tai-bwo-wannai-cleanup:favour-earned"

// taiBwoGabootyGate245 is Gabooty's trading gate, in
// favour percentage (batch196_world.go Trade).
const taiBwoGabootyGate245 = 60

// taiBwoScoreboard245 is the scoreboard snapshot:
// favour points against the cap and as a percentage,
// lifetime points credited, Gabooty's gate state with
// the percentage/points still needed, and whether
// Gabooty has been asked. Read-only.
func taiBwoScoreboard245(p *game.Player) map[string]any {
	board := map[string]any{
		"favourPoints": 0, "favourMax": taiBwoMaxPoints196,
		"favourPercentage": 0, "favourEarned": 0,
		"gabootyGate":         taiBwoGabootyGate245,
		"gabootyUnlocked":     false,
		"percentageToGabooty": taiBwoGabootyGate245,
		"pointsToGabooty":     taiBwoGabootyGate245 * 10,
		"askedGabooty":        false,
	}
	if p == nil {
		return board
	}
	points := attrInt194(p, taiBwoFavourAttr196)
	if points < 0 {
		points = 0
	}
	if points > taiBwoMaxPoints196 {
		points = taiBwoMaxPoints196
	}
	percentage := taiBwoPercentage196(points)
	board["favourPoints"] = points
	board["favourPercentage"] = percentage
	earned := attrInt194(p, taiBwoFavourEarnedAttr245)
	if earned < 0 {
		earned = 0
	}
	board["favourEarned"] = earned
	board["gabootyUnlocked"] = percentage >= taiBwoGabootyGate245
	toGate := taiBwoGabootyGate245 - percentage
	if toGate < 0 {
		toGate = 0
	}
	board["percentageToGabooty"] = toGate
	pointsToGate := taiBwoGabootyGate245*10 - points
	if pointsToGate < 0 {
		pointsToGate = 0
	}
	board["pointsToGabooty"] = pointsToGate
	board["askedGabooty"] = attrBool194(
		p, "tai-bwo-wannai-cleanup:asked-gabooty")
	return board
}

// taiBwoScoreboardLine245 renders the scoreboard.
func taiBwoScoreboardLine245(p *game.Player) string {
	board := taiBwoScoreboard245(p)
	line := fmt.Sprintf(
		"Tai Bwo Wannai Cleanup: %d%% village favour "+
			"(%d of %d point(s), %d credited lifetime)",
		board["favourPercentage"], board["favourPoints"],
		board["favourMax"], board["favourEarned"])
	if board["gabootyUnlocked"] == true {
		line += "; Gabooty will trade with you."
	} else {
		line += fmt.Sprintf(
			"; %d%% favour to Gabooty's trading gate.",
			board["percentageToGabooty"])
	}
	return line
}

func registerTaiBwoScoreboard245(api *plugins.Api) {
	api.PersistAttribute(taiBwoFavourEarnedAttr245, 0)
	api.RegisterCommand("taibwo",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				taiBwoScoreboardLine245(event.Player))
			return true
		}, game.RightsNone, "Tai Bwo Wannai Cleanup scoreboard")
	// tai-bwo-wannai-cleanup:scoreboard {player, ...}:
	// fills the snapshot fields into the request map.
	api.OnCustomEvent("tai-bwo-wannai-cleanup:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range taiBwoScoreboard245(p) {
				req[key] = value
			}
		})
}

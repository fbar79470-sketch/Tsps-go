package barrows

// Phase 238 gap fix: Barrows scoreboard.
//
// The run tracked reward points, tunnel kills, brothers
// killed and the lifetime chest count with no scoreboard,
// and starting a fresh run after looting reset points and
// kills with no lifetime record of either. ::barrows /
// barrows:scoreboard now report the standing, and looting
// the chest counts the run's points and kills into
// persisted lifetime totals (the looted flag already
// guards against counting one chest twice).

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	pointsEarnedAttr238 = "barrows:points-earned"
	killsEarnedAttr238  = "barrows:kills-earned"
)

// noteChest238 records looting the reward chest: the
// run's points and tunnel kills join the lifetime
// totals a fresh run cannot erase. No such counters
// existed before.
func noteChest238(p *game.Player, r *run) {
	if p == nil || r == nil {
		return
	}
	if r.points > 0 {
		n, _ := attrInt(p.GetAttribute(pointsEarnedAttr238))
		p.SetAttribute(pointsEarnedAttr238, n+r.points)
	}
	if r.kills > 0 {
		n, _ := attrInt(p.GetAttribute(killsEarnedAttr238))
		p.SetAttribute(killsEarnedAttr238, n+r.kills)
	}
}

// scoreboard238 is the scoreboard snapshot: lifetime
// chests looted, points and tunnel kills earned, and the
// run in progress (points, kills, brothers killed of
// six, tunnel brother index, chest looted). Read-only:
// asking never starts a run.
func scoreboard238(p *game.Player) map[string]any {
	board := map[string]any{
		"chests": 0, "pointsEarned": 0, "killsEarned": 0,
		"points": 0, "kills": 0, "brothersKilled": 0,
		"brothersTotal": len(brothers), "tunnel": -1,
		"looted": false,
	}
	if p == nil {
		return board
	}
	if n, ok := attrInt(p.GetAttribute(pointsEarnedAttr238)); ok {
		board["pointsEarned"] = n
	}
	if n, ok := attrInt(p.GetAttribute(killsEarnedAttr238)); ok {
		board["killsEarned"] = n
	}
	if r := decodeRun(p.GetAttribute(attribute)); r != nil {
		board["chests"] = r.chests
		board["points"] = r.points
		board["kills"] = r.kills
		board["brothersKilled"] = len(r.killed)
		board["tunnel"] = r.tunnel
		board["looted"] = r.looted
	}
	return board
}

// scoreboardLine238 renders the scoreboard.
func scoreboardLine238(p *game.Player) string {
	board := scoreboard238(p)
	line := fmt.Sprintf(
		"Barrows: %d chest(s) looted, %d reward point(s) "+
			"and %d tunnel kill(s) earned lifetime.",
		board["chests"], board["pointsEarned"],
		board["killsEarned"])
	if looted, _ := board["looted"].(bool); looted {
		line += " This run's chest is looted."
	} else if tunnel, _ := board["tunnel"].(int); tunnel >= 0 {
		line += fmt.Sprintf(
			" This run: %d point(s), %d kill(s), "+
				"%d of %d brother(s) killed.",
			board["points"], board["kills"],
			board["brothersKilled"], board["brothersTotal"])
	}
	return line
}

func registerScoreboard238(api *plugins.Api) {
	api.PersistAttribute(pointsEarnedAttr238, 0)
	api.PersistAttribute(killsEarnedAttr238, 0)
	api.RegisterCommand("barrows",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				scoreboardLine238(event.Player))
			return true
		}, game.RightsNone, "Barrows scoreboard")
	// barrows:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("barrows:scoreboard",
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

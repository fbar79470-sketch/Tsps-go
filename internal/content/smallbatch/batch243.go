package smallbatch

// Phase 243 gap fix: PvP scoreboard.
//
// The PvP record (kills, deaths, streaks, Elo) was
// visible only in the custom Character Summary side
// journal — off unless enabled, and its interface
// transport is still a named gap — plus the pvp:stats
// query other plugins ask. No player scoreboard
// reported the standing, and total kills/deaths were
// never derived. ::pvp / pvp:scoreboard now report it
// anywhere. Read-only: derived from the persisted
// pvp:* counters pvpStats188 already reads.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// pvpScoreboard243 is the scoreboard snapshot: the
// pvp:stats record plus derived total kills (player +
// bot) and total deaths (PvP + bot + other).
// Read-only.
func pvpScoreboard243(p *game.Player) map[string]any {
	stats := pvpStats188(p)
	board := map[string]any{}
	for key, value := range stats {
		board[key] = value
	}
	board["totalKills"] = stats["playerKills"].(int) +
		stats["botKills"].(int)
	board["totalDeaths"] = stats["pvpDeaths"].(int) +
		stats["botDeaths"].(int) +
		stats["otherDeaths"].(int)
	return board
}

// pvpScoreboardLine243 renders the scoreboard.
func pvpScoreboardLine243(p *game.Player) string {
	board := pvpScoreboard243(p)
	return fmt.Sprintf(
		"PvP: %d player kill(s), %d bot kill(s), "+
			"%d death(s) to players (KDR %.2f); "+
			"Elo %d, killstreak %d.",
		board["playerKills"], board["botKills"],
		board["pvpDeaths"], board["kdr"],
		board["elo"], board["killstreak"])
}

func registerPvpScoreboard243(api *plugins.Api) {
	api.RegisterCommand("pvp",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				pvpScoreboardLine243(event.Player))
			return true
		}, game.RightsNone, "PvP scoreboard")
	// pvp:scoreboard {player, ...}: fills the snapshot
	// fields into the request map.
	api.OnCustomEvent("pvp:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range pvpScoreboard243(p) {
				req[key] = value
			}
		})
}

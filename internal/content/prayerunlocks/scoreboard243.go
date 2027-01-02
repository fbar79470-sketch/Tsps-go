package prayerunlocks

// Phase 243 gap fix: Prayer unlocks scoreboard.
//
// Which gated prayers a player had unlocked was
// visible only in the prayer book itself; no player
// scoreboard reported the standing, and the unlocked
// count against the gated total was never derived.
// ::prayers / prayer-unlocks:scoreboard now report it
// anywhere. Read-only: the effective unlock state the
// book shows (scrollUnlocked / knightWavesUnlocked,
// live bypasses included, exactly as syncUnlocks
// sends it), never a grant.

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// scoreboard243 is the scoreboard snapshot: scroll
// prayers unlocked (locking and upgrade split) against
// their totals, each scroll prayer's effective state
// by name, Knight Waves (Chivalry/Piety), and the
// gated total across scrolls plus Knight Waves.
// Read-only.
func (u *prayerUnlocks) scoreboard243(p *game.Player) map[string]any {
	board := map[string]any{
		"scrollsUnlocked": 0, "scrollsTotal": 0,
		"lockingUnlocked": 0, "lockingTotal": 0,
		"upgradesUnlocked": 0, "upgradesTotal": 0,
		"knightWaves":   false,
		"gatedUnlocked": 0, "gatedTotal": 0,
	}
	for _, scroll := range u.scrolls() {
		row := scroll
		board["scrollsTotal"] =
			board["scrollsTotal"].(int) + 1
		if row.Upgrades {
			board["upgradesTotal"] =
				board["upgradesTotal"].(int) + 1
		} else {
			board["lockingTotal"] =
				board["lockingTotal"].(int) + 1
		}
		unlocked := p != nil && u.scrollUnlocked(p, &row)
		board[strings.ToLower(
			strings.ReplaceAll(row.Name, " ", ""))] = unlocked
		if !unlocked {
			continue
		}
		board["scrollsUnlocked"] =
			board["scrollsUnlocked"].(int) + 1
		if row.Upgrades {
			board["upgradesUnlocked"] =
				board["upgradesUnlocked"].(int) + 1
		} else {
			board["lockingUnlocked"] =
				board["lockingUnlocked"].(int) + 1
		}
	}
	knightWaves := p != nil && u.knightWavesUnlocked(p)
	board["knightWaves"] = knightWaves
	board["gatedTotal"] = board["scrollsTotal"].(int) + 2
	board["gatedUnlocked"] = board["scrollsUnlocked"].(int)
	if knightWaves {
		board["gatedUnlocked"] =
			board["gatedUnlocked"].(int) + 2
	}
	return board
}

// scoreboardLine243 renders the scoreboard.
func (u *prayerUnlocks) scoreboardLine243(p *game.Player) string {
	board := u.scoreboard243(p)
	knightWaves := "locked"
	if board["knightWaves"].(bool) {
		knightWaves = "unlocked"
	}
	return fmt.Sprintf(
		"Prayer unlocks: %d of %d gated prayer(s) "+
			"unlocked (%d of %d scroll(s), Knight Waves "+
			"Chivalry/Piety %s).",
		board["gatedUnlocked"], board["gatedTotal"],
		board["scrollsUnlocked"], board["scrollsTotal"],
		knightWaves)
}

func (u *prayerUnlocks) registerScoreboard243(api *plugins.Api) {
	api.RegisterCommand("prayers",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				u.scoreboardLine243(event.Player))
			return true
		}, game.RightsNone, "Prayer unlocks scoreboard")
	// prayer-unlocks:scoreboard {player, ...}: fills
	// the snapshot fields into the request map.
	api.OnCustomEvent("prayer-unlocks:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range u.scoreboard243(p) {
				req[key] = value
			}
		})
}

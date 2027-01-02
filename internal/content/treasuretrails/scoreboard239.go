package treasuretrails

// Phase 239 gap fix: Treasure Trails scoreboard.
//
// Completed-casket counts were tracked per tier and STASH
// units built were persisted, but nothing reported the
// standing: no total across tiers, no scoreboard.
// ::clues / treasure-trails:scoreboard now report each
// tier's completions, the total, and STASH units built.
// Read-only; asking opens nothing.

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// scoreboard239 is the scoreboard snapshot: completions
// per tier (beginner through master), the total across
// tiers, and STASH units built.
func scoreboard239(p *game.Player) map[string]any {
	board := map[string]any{"total": 0, "stashBuilt": 0}
	for _, t := range tiers {
		board[t.name] = 0
	}
	if p == nil {
		return board
	}
	total := 0
	for _, t := range tiers {
		n := intAttr(p, completedAttr(t))
		board[t.name] = n
		total += n
	}
	board["total"] = total
	board["stashBuilt"] = len(stashBuilt(p))
	return board
}

// scoreboardLine239 renders the scoreboard.
func scoreboardLine239(p *game.Player) string {
	board := scoreboard239(p)
	var parts []string
	for _, t := range tiers {
		parts = append(parts,
			fmt.Sprintf("%s %d", t.label, board[t.name]))
	}
	return fmt.Sprintf(
		"Treasure Trails: %d casket(s) completed total "+
			"(%s); %d STASH unit(s) built.",
		board["total"], strings.Join(parts, ", "),
		board["stashBuilt"])
}

func registerScoreboard239(api *plugins.Api) {
	api.RegisterCommand("clues",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				scoreboardLine239(event.Player))
			return true
		}, game.RightsNone, "Treasure Trails scoreboard")
	// treasure-trails:scoreboard {player, ...}: fills
	// the snapshot fields into the request map.
	api.OnCustomEvent("treasure-trails:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range scoreboard239(p) {
				req[key] = value
			}
		})
}

package charterships

// Phase 246 gap fix: Charter Ships scoreboard.
//
// Voyages and fares paid left no record — only the
// previous destination (for Charter-to) and the
// skip-confirmation setting persisted, both visible only
// at a trader. ::charter / charter-ships:scoreboard now
// report the standing anywhere; a paid fare counts the
// voyage and coins into persisted lifetime totals (a
// refused/unpaid fare counts nothing). Read-only
// otherwise.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime charter totals (Phase 246).
const (
	voyagesAttr246    = "charter-ships:voyages"
	coinsSpentAttr246 = "charter-ships:coins-spent"
)

func attr246(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	n, _ := attrInt(p.GetAttribute(key))
	if n < 0 {
		return 0
	}
	return n
}

// charterScoreboard246 is the scoreboard snapshot:
// lifetime voyages/coins, previous destination, current
// port, skip-confirmation, destinations total/available
// from here, and coins held. Read-only.
func charterScoreboard246(p *game.Player) map[string]any {
	board := map[string]any{
		"voyages": 0, "coinsSpent": 0,
		"previousDestination":     0,
		"previousDestinationName": "",
		"currentPort":             "",
		"currentPortName":         "",
		"atPort":                  false,
		"skipConfirmation":        false,
		"destinationsTotal":       0,
		"destinationsAvailable":   0,
		"coinsHeld":               0,
	}
	if p == nil {
		return board
	}
	board["voyages"] = attr246(p, voyagesAttr246)
	board["coinsSpent"] = attr246(p, coinsSpentAttr246)
	previous := attr246(p, previousDestAttr)
	board["previousDestination"] = previous
	port := portOf(p)
	if port != nil {
		board["currentPort"] = port.slug
		board["currentPortName"] = port.name
		board["atPort"] = true
	}
	dests := destinations()
	board["destinationsTotal"] = len(dests)
	availableCount := 0
	for _, dest := range dests {
		if dest == nil {
			continue
		}
		if previous != 0 && dest.id == previous {
			board["previousDestinationName"] = dest.name
		}
		if dest != port && available(p, port, dest) {
			availableCount++
		}
	}
	board["destinationsAvailable"] = availableCount
	board["skipConfirmation"] = skipConfirmation(p)
	if inv := p.Inventory(); inv != nil {
		board["coinsHeld"] = inv.GetAmount(coinsID)
	}
	return board
}

// charterScoreboardLine246 renders the scoreboard.
func charterScoreboardLine246(p *game.Player) string {
	board := charterScoreboard246(p)
	line := fmt.Sprintf(
		"Charter Ships: %d voyage(s), %s coin(s) in fares lifetime",
		board["voyages"], formatCoins(board["coinsSpent"].(int)))
	if board["previousDestinationName"] != "" {
		line += fmt.Sprintf("; last sailed to %s",
			board["previousDestinationName"])
	}
	if board["atPort"] == true {
		line += fmt.Sprintf("; at %s, %d destination(s) available",
			board["currentPortName"], board["destinationsAvailable"])
	}
	return line + "."
}

func registerCharterScoreboard246(api *plugins.Api) {
	api.PersistAttribute(voyagesAttr246, 0)
	api.PersistAttribute(coinsSpentAttr246, 0)
	api.RegisterCommand("charter",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				charterScoreboardLine246(event.Player))
			return true
		}, game.RightsNone, "Charter Ships scoreboard")
	// charter-ships:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("charter-ships:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range charterScoreboard246(p) {
				req[key] = value
			}
		})
}

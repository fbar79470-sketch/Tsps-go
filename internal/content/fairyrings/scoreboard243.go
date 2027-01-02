package fairyrings

// Phase 243 gap fix: Fairy Ring scoreboard.
//
// Travel-log progress (codes used, favourites, last
// destination) was visible only inside the dial/travel-
// log interfaces at a ring; no player scoreboard
// reported the standing, and codes used against the
// destination total (or the remainder) were never
// derived. ::fairyrings / fairy-rings:scoreboard now
// report it anywhere. Read-only: derived from the
// stored used/favourites/last records and the loaded
// ring table.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// scoreboard243 is the scoreboard snapshot: distinct
// destination codes used against the destination
// total, the remainder, favourite slots filled against
// their cap, and the last code travelled to.
// Read-only.
func (s *state) scoreboard243(p *game.Player) map[string]any {
	destinations := map[string]bool{}
	for _, dest := range s.destinations() {
		destinations[dest.Code] = true
	}
	board := map[string]any{
		"codesUsed": 0, "codesTotal": len(destinations),
		"codesRemaining": len(destinations),
		"favourites":     0, "favouritesMax": maxFavourites,
		"lastCode": "",
	}
	if p == nil {
		return board
	}
	used := map[string]bool{}
	for _, code := range s.codeList(p, usedCodesAttr) {
		if destinations[code] {
			used[code] = true
		}
	}
	board["codesUsed"] = len(used)
	board["codesRemaining"] = len(destinations) - len(used)
	favourites := 0
	for _, code := range s.favouriteSlots(p) {
		if code != "" {
			favourites++
		}
	}
	board["favourites"] = favourites
	if last, ok := p.GetAttribute(lastCodeAttr).(string); ok {
		if _, known := s.rings[last]; known {
			board["lastCode"] = last
		}
	}
	return board
}

// scoreboardLine243 renders the scoreboard.
func (s *state) scoreboardLine243(p *game.Player) string {
	board := s.scoreboard243(p)
	line := fmt.Sprintf(
		"Fairy rings: %d of %d destination code(s) used, "+
			"%d favourite(s) of %d set",
		board["codesUsed"], board["codesTotal"],
		board["favourites"], board["favouritesMax"])
	if last := board["lastCode"].(string); last != "" {
		line += "; last destination " + spacedCode(last)
	}
	return line + "."
}

func (s *state) registerScoreboard243(api *plugins.Api) {
	api.RegisterCommand("fairyrings",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.scoreboardLine243(event.Player))
			return true
		}, game.RightsNone, "Fairy Ring scoreboard")
	// fairy-rings:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("fairy-rings:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.scoreboard243(p) {
				req[key] = value
			}
		})
}

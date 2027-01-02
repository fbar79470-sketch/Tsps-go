package gnomegliders

// Phase 248 gap fix: Gnome Gliders scoreboard.
//
// Flights taken left no record — the previous stop was
// visible only as the pilots' "Glider-to" option, and a
// locked stop was indistinguishable from an unlocked one
// away from the map. ::glider / gnome-gliders:scoreboard
// now report the standing anywhere; a departure counts
// the flight (and quick flights) and the route into
// persisted lifetime totals (a refused departure counts
// nothing). Read-only otherwise.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime glider totals (Phase 248).
const (
	flightsAttr248      = "gnome-gliders:flights"
	quickFlightsAttr248 = "gnome-gliders:quick-flights"
	lastFromAttr248     = "gnome-gliders:last-from"
	lastToAttr248       = "gnome-gliders:last-to"
)

func attr248(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	var n int
	switch v := p.GetAttribute(key).(type) {
	case int:
		n = v
	case int64:
		n = int(v)
	case float64:
		n = int(v)
	}
	if n < 0 {
		return 0
	}
	return n
}

func attrString248(p *game.Player, key string) string {
	if p == nil {
		return ""
	}
	s, _ := p.GetAttribute(key).(string)
	return s
}

// currentStop248 is the stop whose landing the player
// stands within pilotRange of on the same plane, or -1.
func currentStop248(p *game.Player) int {
	if p == nil {
		return -1
	}
	at := p.Location()
	best, bestDistance := -1, pilotRange+1
	for i, dest := range destinations {
		if at.Z != dest.landing.Z {
			continue
		}
		if d := at.Distance(dest.landing); d < bestDistance {
			best, bestDistance = i, d
		}
	}
	return best
}

// gliderScoreboard248 is the scoreboard snapshot: lifetime
// flights/quick flights, last route, previous stop,
// unlocked stops, Grand Tree gate, and current stop.
// Read-only; asking opens no map.
func (g *gliders) gliderScoreboard248(p *game.Player) map[string]any {
	board := map[string]any{
		"flights": 0, "quickFlights": 0,
		"lastFrom": "", "lastTo": "",
		"previousDestination": "", "previousIndex": -1,
		"destinationsTotal":    len(destinations),
		"destinationsUnlocked": 0, "destinationsLocked": 0,
		"grandTreeComplete": false,
		"currentStop":       "", "atStop": false,
		"flying": false, "mapOpen": false,
		"pilotsTotal": len(pilotNames()),
	}
	if p == nil {
		return board
	}
	board["flights"] = attr248(p, flightsAttr248)
	board["quickFlights"] = attr248(p, quickFlightsAttr248)
	board["lastFrom"] = attrString248(p, lastFromAttr248)
	board["lastTo"] = attrString248(p, lastToAttr248)
	if previous, ok := p.GetAttribute(previousAttr).(int); ok &&
		previous >= 0 && previous < len(destinations) {
		board["previousIndex"] = previous
		board["previousDestination"] = destinations[previous].name
	}
	unlocked := 0
	for _, dest := range destinations {
		if dest.quest == "" ||
			(g.api != nil && g.unlocked(p, dest)) {
			unlocked++
		}
	}
	board["destinationsUnlocked"] = unlocked
	board["destinationsLocked"] = len(destinations) - unlocked
	if g.api != nil {
		board["grandTreeComplete"] =
			g.questComplete(p, grandTreeQuest)
	}
	if stop := currentStop248(p); stop >= 0 {
		board["currentStop"] = destinations[stop].name
		board["atStop"] = true
	}
	if st := g.states[p]; st != nil {
		board["flying"] = st.flying
		board["mapOpen"] = st.origin >= 0
	}
	return board
}

// gliderScoreboardLine248 renders the scoreboard.
func (g *gliders) gliderScoreboardLine248(p *game.Player) string {
	board := g.gliderScoreboard248(p)
	return fmt.Sprintf(
		"Gnome Gliders: %d flight(s) lifetime (%d quick); "+
			"%d of %d stop(s) unlocked.",
		board["flights"], board["quickFlights"],
		board["destinationsUnlocked"],
		board["destinationsTotal"])
}

func (g *gliders) registerGliderScoreboard248(api *plugins.Api) {
	api.PersistAttribute(flightsAttr248, 0)
	api.PersistAttribute(quickFlightsAttr248, 0)
	api.PersistAttribute(lastFromAttr248, "")
	api.PersistAttribute(lastToAttr248, "")
	api.RegisterCommand("glider",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				g.gliderScoreboardLine248(event.Player))
			return true
		}, game.RightsNone, "Gnome Gliders scoreboard")
	// gnome-gliders:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("gnome-gliders:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range g.gliderScoreboard248(p) {
				req[key] = value
			}
		})
}

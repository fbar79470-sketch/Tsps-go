package magiccarpets

// Phase 247 gap fix: Magic Carpets scoreboard.
//
// Flights taken and fares paid left no record — the fare
// was visible only in the travel menu at a station, and a
// free (Desert diary) flight was indistinguishable from
// never having flown. ::carpet / magic-carpets:scoreboard
// now report the standing anywhere; a departure counts the
// flight, its fare and the route into persisted lifetime
// totals (a refused departure counts nothing). Read-only
// otherwise.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime carpet totals (Phase 247).
const (
	flightsAttr247     = "magic-carpets:flights"
	coinsSpentAttr247  = "magic-carpets:coins-spent"
	freeFlightsAttr247 = "magic-carpets:free-flights"
	lastFromAttr247    = "magic-carpets:last-from"
	lastToAttr247      = "magic-carpets:last-to"
)

func attr247(p *game.Player, key string) int {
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

func attrString247(p *game.Player, key string) string {
	if p == nil {
		return ""
	}
	s, _ := p.GetAttribute(key).(string)
	return s
}

func stationName247(key string) string {
	if st := stationByKey(key); st != nil {
		return st.label
	}
	return ""
}

// stationAt247 is the station whose takeoff tile the player
// stands within stationRange of, or nil.
func stationAt247(p *game.Player) *station {
	if p == nil {
		return nil
	}
	at := p.Location()
	var nearest *station
	nearestDistance := stationRange + 1
	for i := range stations {
		st := &stations[i]
		if st.takeoff[0] == 0 && st.takeoff[1] == 0 {
			continue
		}
		d := max(abs(st.takeoff[0]-at.X), abs(st.takeoff[1]-at.Y))
		if d < nearestDistance {
			nearest, nearestDistance = st, d
		}
	}
	return nearest
}

// carpetScoreboard247 is the scoreboard snapshot: lifetime
// flights/fares/free flights, last route, current station
// and fare, destinations from here, and coins held.
// Read-only.
func (s *state) carpetScoreboard247(p *game.Player) map[string]any {
	board := map[string]any{
		"flights": 0, "coinsSpent": 0, "freeFlights": 0,
		"lastFrom": "", "lastFromName": "",
		"lastTo": "", "lastToName": "",
		"currentStation": "", "currentStationName": "",
		"atStation": false, "riding": false,
		"currentFare": 0, "destinationsFromHere": 0,
		"stationsTotal": len(stations), "routesTotal": len(routes),
		"coinsHeld": 0,
	}
	if p == nil {
		return board
	}
	board["flights"] = attr247(p, flightsAttr247)
	board["coinsSpent"] = attr247(p, coinsSpentAttr247)
	board["freeFlights"] = attr247(p, freeFlightsAttr247)
	board["lastFrom"] = attrString247(p, lastFromAttr247)
	board["lastFromName"] = stationName247(board["lastFrom"].(string))
	board["lastTo"] = attrString247(p, lastToAttr247)
	board["lastToName"] = stationName247(board["lastTo"].(string))
	board["riding"] = s.riding(p) != nil
	board["currentFare"] = s.fareFor(p)
	if st := stationAt247(p); st != nil {
		board["currentStation"] = st.key
		board["currentStationName"] = st.label
		board["atStation"] = true
		board["destinationsFromHere"] = len(s.destinations(p, st))
	}
	if inv := p.Inventory(); inv != nil {
		board["coinsHeld"] = inv.GetAmount(coinsID)
	}
	return board
}

// carpetScoreboardLine247 renders the scoreboard.
func (s *state) carpetScoreboardLine247(p *game.Player) string {
	board := s.carpetScoreboard247(p)
	return fmt.Sprintf(
		"Magic Carpets: %d flight(s) lifetime (%d coin(s) in "+
			"fares, %d free); current fare %d coin(s).",
		board["flights"], board["coinsSpent"],
		board["freeFlights"], board["currentFare"])
}

func (s *state) registerCarpetScoreboard247(api *plugins.Api) {
	api.PersistAttribute(flightsAttr247, 0)
	api.PersistAttribute(coinsSpentAttr247, 0)
	api.PersistAttribute(freeFlightsAttr247, 0)
	api.PersistAttribute(lastFromAttr247, "")
	api.PersistAttribute(lastToAttr247, "")
	api.RegisterCommand("carpet",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.carpetScoreboardLine247(event.Player))
			return true
		}, game.RightsNone, "Magic Carpets scoreboard")
	// magic-carpets:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("magic-carpets:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.carpetScoreboard247(p) {
				req[key] = value
			}
		})
}

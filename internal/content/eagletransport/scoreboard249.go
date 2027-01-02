package eagletransport

// Phase 249 gap fix: Eagle Transport scoreboard.
//
// Flights left no record — whether Eagles' Peak was done
// and a rope carried was visible only at the eagle, and
// which eyrie the player stood in was nowhere reported.
// ::eagles / eagle-transport:scoreboard now report the
// standing anywhere; a departure counts the flight and
// route lifetime (a refused departure counts nothing).
// Read-only otherwise.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime eagle-transport totals (Phase 249).
const (
	flightsAttr249  = "eagle-transport:flights"
	outboundAttr249 = "eagle-transport:outbound-flights"
	returnsAttr249  = "eagle-transport:return-flights"
	lastFromAttr249 = "eagle-transport:last-from"
	lastToAttr249   = "eagle-transport:last-to"
)

func attr249(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	n, _ := attrNumber(p.GetAttribute(key))
	if n < 0 {
		return 0
	}
	return int(n)
}

func attrString249(p *game.Player, key string) string {
	if p == nil {
		return ""
	}
	s, _ := p.GetAttribute(key).(string)
	return s
}

// originKey249 is the eyrie a departing eagle stands in:
// the Peak for an outbound eagle, else the far eyrie
// (owned eagle's home, else the box its tile is in).
func (s *state) originKey249(npc *game.NPC, toKey string) string {
	if toKey != "peak" {
		return "peak"
	}
	if npc == nil {
		return ""
	}
	s.mu.Lock()
	home, owned := s.home[npc]
	s.mu.Unlock()
	if owned {
		return home
	}
	for i := range eyries {
		if eyries[i].box.contains(npc.Location()) {
			return eyries[i].key
		}
	}
	return ""
}

// recordFlight249 counts one departure lifetime.
func (s *state) recordFlight249(p *game.Player, npc *game.NPC, toKey string) {
	if p == nil {
		return
	}
	p.SetAttribute(flightsAttr249, attr249(p, flightsAttr249)+1)
	if toKey == "peak" {
		p.SetAttribute(returnsAttr249, attr249(p, returnsAttr249)+1)
	} else {
		p.SetAttribute(outboundAttr249, attr249(p, outboundAttr249)+1)
	}
	p.SetAttribute(lastFromAttr249, s.originKey249(npc, toKey))
	p.SetAttribute(lastToAttr249, toKey)
}

// currentEyrie249 is the eyrie the player stands in
// ("peak", a far eyrie key, or "").
func currentEyrie249(p *game.Player) string {
	if p == nil {
		return ""
	}
	loc := p.Location()
	if peakBox.contains(loc) {
		return "peak"
	}
	for i := range eyries {
		if eyries[i].box.contains(loc) {
			return eyries[i].key
		}
	}
	return ""
}

// eagleScoreboard249 is the scoreboard snapshot: lifetime
// flights by direction, last route, quest/rope gates,
// and the eyrie stood in. Read-only.
func (s *state) eagleScoreboard249(p *game.Player) map[string]any {
	board := map[string]any{
		"flights": 0, "outboundFlights": 0, "returnFlights": 0,
		"lastFrom": "", "lastTo": "",
		"questComplete": false, "ropeHeld": false,
		"eyriesTotal": len(eyries), "destinationsTotal": len(eyries) + 1,
		"currentEyrie": "", "atEyrie": false, "travelling": false,
		"desertUnblocked": false, "vineStage": 0,
	}
	if p == nil {
		return board
	}
	board["flights"] = attr249(p, flightsAttr249)
	board["outboundFlights"] = attr249(p, outboundAttr249)
	board["returnFlights"] = attr249(p, returnsAttr249)
	board["lastFrom"] = attrString249(p, lastFromAttr249)
	board["lastTo"] = attrString249(p, lastToAttr249)
	board["questComplete"] = s.questComplete(p)
	if ids := s.resolveIDs(); ids.rope >= 0 && p.Inventory() != nil {
		board["ropeHeld"] = p.Inventory().Contains(ids.rope)
	}
	current := currentEyrie249(p)
	board["currentEyrie"] = current
	board["atEyrie"] = current != ""
	board["travelling"] = s.travelling(p)
	board["desertUnblocked"] = p.GetAttribute(desertAttribute) == true
	board["vineStage"] = s.vineStage(p)
	return board
}

// eagleScoreboardLine249 renders the scoreboard.
func (s *state) eagleScoreboardLine249(p *game.Player) string {
	board := s.eagleScoreboard249(p)
	return fmt.Sprintf(
		"Eagle Transport: %d flight(s) lifetime "+
			"(%d out, %d back); quest complete: %v.",
		board["flights"], board["outboundFlights"],
		board["returnFlights"], board["questComplete"])
}

func (s *state) registerEagleScoreboard249(api *plugins.Api) {
	api.PersistAttribute(flightsAttr249, 0)
	api.PersistAttribute(outboundAttr249, 0)
	api.PersistAttribute(returnsAttr249, 0)
	api.PersistAttribute(lastFromAttr249, "")
	api.PersistAttribute(lastToAttr249, "")
	api.RegisterCommand("eagles",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.eagleScoreboardLine249(event.Player))
			return true
		}, game.RightsNone, "Eagle Transport scoreboard")
	// eagle-transport:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("eagle-transport:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.eagleScoreboard249(p) {
				req[key] = value
			}
		})
}

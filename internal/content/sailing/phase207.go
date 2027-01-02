package sailing

import (
	"osrs-go-server/internal/game"
)

// Phase 207 gap fixes: the static-ship and shipyard cores
// landed, but the quest-facing seams had no listeners —
// Pandemonium's shipyard visit fell back to a tile
// teleport and its tutorial voyage played at the dock,
// and The Red Reef's Zenith/pirate ships never spawned.
// Sailing answers them from beginVisit and the static
// ship spawn/board/leave core. Quest ships are owner-only
// and tracked per player so repeated requests (Red Reef
// asks on every spawn sync) reuse the live ship.

// registerPhase207 wires the Phase 207 seams.
func (s *shared) registerPhase207() {
	s.api.OnCustomEvent("sailing:shipyard-visit", s.shipyardVisit207)
	s.api.OnCustomEvent("sailing:pandemonium-tutorial-ship", s.tutorialShip207)
	s.api.OnCustomEvent("sailing:red-reef-ships", s.redReefShips207)
	s.api.OnCustomEvent("sailing:leave-static-ship", s.leaveStaticShip207)
}

// questShip207 returns the player's live quest ship by
// id, spawning it owner-only when absent or disposed.
func (s *shared) questShip207(p *game.Player, id string) *staticShip {
	if s.questShips == nil {
		s.questShips = map[*game.Player]map[string]*staticShip{}
	}
	ships := s.questShips[p]
	if ships == nil {
		ships = map[string]*staticShip{}
		s.questShips[p] = ships
	}
	if ship := ships[id]; ship != nil && ship.boat != nil {
		if manager := s.boatManager(); manager != nil &&
			manager.GetBoat(ship.boat.EntityIndex) == ship.boat {
			return ship
		}
	}
	ship := s.spawnStaticShip(id, p, true, nil, nil, nil, 0, 0)
	if ship == nil {
		delete(ships, id)
		return nil
	}
	ships[id] = ship
	return ship
}

// shipyardVisit207 answers "sailing:shipyard-visit"
// {player, dock, slot?, questVisit, accepted}: the visit
// begins for the boat docked at the named dock (the
// named slot when given, else the first boat moored
// there). No dock or no such boat reads refused and the
// quest keeps its tile-teleport fallback.
func (s *shared) shipyardVisit207(payload any) {
	m, p := payloadMap206(payload)
	if m == nil || p == nil {
		return
	}
	m["accepted"] = false
	dockID, _ := m["dock"].(string)
	dock := s.dockByID(dockID)
	if dock == nil {
		return
	}
	slot, named := m["slot"]
	boatSlot := -1
	if named {
		boatSlot = payloadInt206(slot)
		if boat := ownedBoatAt(p, boatSlot); boat == nil ||
			boat.Location.Kind != game.BoatLocationDocked ||
			boat.Location.Dock != dock.ID {
			return
		}
	} else if state := p.GetSailing(); state != nil {
		for i := range state.Boats {
			boat := &state.Boats[i]
			if boat.Location.Kind == game.BoatLocationDocked &&
				boat.Location.Dock == dock.ID {
				boatSlot = boat.Slot
				break
			}
		}
	}
	if boatSlot < 0 {
		return
	}
	questVisit, _ := m["questVisit"].(bool)
	s.beginVisit(p, dock, boatSlot, p.Location(), questVisit)
	m["accepted"] = true
	m["slot"] = boatSlot
}

// tutorialShip207 answers
// "sailing:pandemonium-tutorial-ship" {player, ship,
// atWreck, accepted, boat}: the tutorial static ship
// spawns owner-only (or is reused), the player boards
// it and gets its supplied panel, so take-helm and
// set-supplied-sails — which require a static owner-only
// boat the player is aboard — answer from here on.
func (s *shared) tutorialShip207(payload any) {
	m, p := payloadMap206(payload)
	if m == nil || p == nil {
		return
	}
	m["accepted"] = false
	id, _ := m["ship"].(string)
	if id == "" {
		id = "pandemonium_tutorial_ship"
	}
	ship := s.questShip207(p, id)
	if ship == nil {
		return
	}
	manager := s.boatManager()
	if manager == nil {
		return
	}
	if manager.GetBoatAboard(&p.Mobile) != ship.boat {
		if refusal := s.boardStaticShip(p, ship); refusal != "" {
			// Aboard another static ship: step off it
			// and board this one.
			s.leaveStaticShip(p)
			if refusal := s.boardStaticShip(p, ship); refusal != "" {
				return
			}
		}
	}
	s.boardSuppliedPanel(&boardSuppliedPanelRequest{
		Player: p, Boat: ship.boat,
	})
	m["accepted"] = true
	m["boat"] = ship.boat
}

// redReefShips207 answers "sailing:red-reef-ships"
// {player, ships, accepted}: each named ship spawns
// owner-only (or is reused) at its captured placement.
// Sinking still arrives through sailing:ship-sunk.
func (s *shared) redReefShips207(payload any) {
	m, p := payloadMap206(payload)
	if m == nil || p == nil {
		return
	}
	m["accepted"] = false
	ids, _ := m["ships"].([]string)
	if len(ids) == 0 {
		return
	}
	for _, id := range ids {
		if s.questShip207(p, id) == nil {
			return
		}
	}
	m["accepted"] = true
}

// leaveStaticShip207 answers "sailing:leave-static-ship"
// {player, ship}: the player steps off the static ship
// back to where they boarded from.
func (s *shared) leaveStaticShip207(payload any) {
	m, p := payloadMap206(payload)
	if m == nil || p == nil {
		return
	}
	m["left"] = s.leaveStaticShip(p)
}

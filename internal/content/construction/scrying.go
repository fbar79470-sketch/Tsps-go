package construction

import (
	"fmt"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — Scrying.Construction.js (139 lines): the
// scrying pool. Upstream has ONLY the Scry view — no
// pool-restore or spellbook-swap options exist in the file,
// so none are ported (the task note claiming they work is
// inaccurate against upstream; the shooting-stars forecast
// branch belongs to Study's telescope, not Scrying, and it
// fails closed there too).
//
// Scrying looks through the room's directed portal frames
// (the c1-portal-destinations extra state) and the entrance
// portal, then returns to the recorded tile after 50 ticks
// (or on logout, to the house exit).

// scryViewTiles are the view tiles for named destinations
// (Scrying.Construction.js VIEW_TILES).
var scryViewTiles = map[string]game.Location{
	"lumbridge":          {X: 3219, Y: 3217, Z: 0},
	"falador":            {X: 2960, Y: 3385, Z: 0},
	"the grand exchange": {X: 3161, Y: 3479, Z: 0},
	"seers' village":     {X: 2724, Y: 3487, Z: 0},
	"arceuus library":    {X: 1637, Y: 3844, Z: 0},
}

// scryState is one player's in-progress scry.
type scryState struct {
	returnTile game.Location
	house      *House
}

// scryingPlayers are the players currently scrying, keyed by
// player.
var scryingPlayers sync.Map // *game.Player -> scryState

// scryPoolAt returns the scrying pool an event clicked, when
// the player is in a house.
func (s *shared) scryPoolAt(ev *plugins.ObjectInteractionEvent) (*House, bool) {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return nil, false
	}
	house, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil || b.Key != "SCRYING_POOL" {
		return nil, false
	}
	return house, true
}

// scryViewTile returns the view tile for a destination name:
// a named tile, else the teleport spell's landing tile
// (Scrying.Construction.js:40-50).
func (s *shared) scryViewTile(name string) (game.Location, bool) {
	if tile, ok := scryViewTiles[name]; ok {
		return tile, true
	}
	spell, ok := game.LookupTeleportSpell(name)
	if !ok {
		return game.Location{}, false
	}
	return spell.Destination, true
}

// scryAdventurers counts other players within 15 tiles of a
// tile (Scrying.Construction.js:52-58).
func scryAdventurers(p *game.Player, tile game.Location) int {
	count := 0
	for _, other := range p.LocalPlayers() {
		if other == p {
			continue
		}
		loc := other.Location()
		dx, dy := loc.X-tile.X, loc.Y-tile.Y
		if loc.Z == tile.Z && dx >= -15 && dx <= 15 && dy >= -15 && dy <= 15 {
			count++
		}
	}
	return count
}

// scryMenu opens the scry menu
// (Scrying.Construction.js:60-78).
func (s *shared) scryMenu(ev *plugins.ObjectInteractionEvent) bool {
	house, ok := s.scryPoolAt(ev)
	if !ok {
		return false
	}
	p := ev.Player
	if isBuildingMode(p) {
		p.SendMessage("You cannot use the scrying pool while in building mode.")
		return true
	}
	destinations := portalDestinations(house.Save)
	pairs := make([]any, 0, (len(destinations)+1)*2)
	for _, name := range destinations {
		name := name
		pairs = append(pairs, name, func() { s.scryView(p, house, name) })
	}
	pairs = append(pairs, "Entrance portal", func() { s.scryView(p, house, "entrance portal") })
	s.multiPrompt(p, "Scry", pairs...)
	return true
}

// scryView views a destination through the pool
// (Scrying.Construction.js:80-110).
func (s *shared) scryView(p *game.Player, house *House, name string) {
	if houseFor(p) != house {
		return
	}
	var tile game.Location
	if name == "entrance portal" {
		x, y := 0, 0
		if s.tables != nil {
			x, y = s.tables.HouseExit(house.Save)
		}
		tile = game.Location{X: x, Y: y, Z: 0}
	} else {
		var ok bool
		tile, ok = s.scryViewTile(name)
		if !ok {
			p.SendMessage("You look through the pool, but you don't see anything interesting.")
			return
		}
	}
	returnTile := p.Location()
	game.MovePlayerTo(p, tile)
	p.SendInterface(s.ifaceID("poh_scrying_pool"))
	say(p, "You view "+name+"...")
	if count := scryAdventurers(p, tile); count > 0 {
		p.SendMessage(fmt.Sprintf("You see %d adventurers in the area.", count))
	}
	scryingPlayers.Store(p, scryState{returnTile: returnTile, house: house})
	s.schedule(50, func() { s.endScry(p) })
}

// endScry returns a scrying player to their recorded tile
// (Scrying.Construction.js:112-120).
func (s *shared) endScry(p *game.Player) {
	raw, ok := scryingPlayers.LoadAndDelete(p)
	if !ok {
		return
	}
	state := raw.(scryState)
	p.CloseInterruptibleInterfaces()
	game.MovePlayerTo(p, state.returnTile)
}

// scryLogout returns a scrying player to the house exit on
// logout (Scrying.Construction.js:122-130).
func (s *shared) scryLogout(ev *plugins.PlayerLogoutEvent) {
	if ev == nil || ev.Player == nil {
		return
	}
	raw, ok := scryingPlayers.LoadAndDelete(ev.Player)
	if !ok {
		return
	}
	state := raw.(scryState)
	// Without tables there is no exit tile; skip the move
	// rather than dropping the player at (0, 0).
	if s.tablesOK() && state.house != nil {
		x, y := s.tables.HouseExit(state.house.Save)
		game.MovePlayerTo(ev.Player, game.Location{X: x, Y: y, Z: 0})
	}
}

// registerScrying wires the scrying pool
// (Scrying.Construction.js attachScrying:132-139).
func (s *shared) registerScrying(api *plugins.Api) {
	api.OnObjectInteractionNamed("Scrying pool", map[string]plugins.ObjectInteractionHandler{
		"Scry": func(ev *plugins.ObjectInteractionEvent) bool { return s.scryMenu(ev) },
	})
	api.OnPlayerLogout(func(ev *plugins.PlayerLogoutEvent) {
		s.scryLogout(ev)
	})
}

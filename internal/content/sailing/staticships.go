// Static world-entity ships (StaticShips.Sailing.js +
// StaticShipHooks.Sailing.js): the Red Reef's Zenith and
// pirate boats and the Pandemonium tutorial ship. Hull,
// deck and locs are the cache's template chunks; boarding
// uses a real BoatDeckArea.
package sailing

import (
	"math"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// staticShip is one spawned static ship (StaticShips).
type staticShip struct {
	definition   StaticShipRow
	boat         *game.Boat
	spec         game.BoatSpec
	hitpoints    int
	maxHitpoints int
	npcs         []*game.NPC
}

// staticReturn is where a player was before boarding a
// static ship, for the return trip.
type staticReturn struct {
	ship     *staticShip
	player   *game.Player
	area     *game.Area
	location game.Location
}

// staticState is the slice state: spawned ships by entity
// index and id, and boarding returns by player index.
type staticState struct {
	byEntity map[int]*staticShip
	byID     map[string]*staticShip
	returns  map[int]*staticReturn
}

const staticBoardRange = 8

// staticShip returns the live ship at an entity index
// (StaticShips.get).
func (s *shared) staticShip(entityIndex int) *staticShip {
	ship := s.staticState.byEntity[entityIndex]
	if ship == nil {
		return nil
	}
	manager := s.boatManager()
	if manager == nil || manager.GetBoat(entityIndex) != ship.boat {
		return nil
	}
	return ship
}

// templateLocations reads a definition's template chunks:
// their locs and walkable tiles (StaticShips.Sailing.js:
// 23-71).
func (s *shared) templateLocations(definition *StaticShipRow) (locs []game.BoatDeckLoc, walkable []game.DeckTile) {
	zoneCountX := int(math.Ceil(float64(definition.SizeX) / 8))
	zoneCountY := int(math.Ceil(float64(definition.SizeZ) / 8))
	for zoneX := 0; zoneX < zoneCountX; zoneX++ {
		for zoneY := 0; zoneY < zoneCountY; zoneY++ {
			chunkX := definition.TemplateChunkX + zoneX
			chunkY := definition.TemplateChunkY + zoneY
			region := game.ReadTemplateRegion(((chunkX >> 3) << 8) | (chunkY >> 3))
			if region == nil {
				continue
			}
			localChunkX := chunkX & 7
			localChunkY := chunkY & 7
			for plane := 0; plane < 4; plane++ {
				for _, loc := range region.Chunks[game.TemplateChunkKey(plane, localChunkX, localChunkY)] {
					blocks := false
					if s.tables != nil && s.tables.defs != nil {
						if obj := s.tables.defs.GetObject(loc.ID); obj != nil {
							blocks = obj.ClipType != 0
						}
					}
					locs = append(locs, game.BoatDeckLoc{
						ID: loc.ID, X: zoneX*8 + (loc.LocalX & 7), Y: zoneY*8 + (loc.LocalY & 7),
						Level: plane, Shape: loc.Type, Rotation: loc.Face, Blocks: blocks,
					})
				}
			}
			if definition.WalkableTiles != nil {
				continue
			}
			plane := definition.DeckLevel
			for x := 0; x < 8; x++ {
				for y := 0; y < 8; y++ {
					sourceX := (localChunkX << 3) + x
					sourceY := (localChunkY << 3) + y
					setting := region.Settings[(plane<<12)|(sourceX<<6)|sourceY]
					if definition.Walkable != "all" && setting == 0 {
						continue
					}
					walkable = append(walkable, game.DeckTile{X: zoneX*8 + x, Y: zoneY*8 + y})
				}
			}
		}
	}
	return locs, walkable
}

// staticDeckLocs converts a definition's authored deck locs
// (StaticShips.Sailing.js:73-78).
func (s *shared) staticDeckLocs(definition *StaticShipRow) []game.BoatDeckLoc {
	var out []game.BoatDeckLoc
	for _, loc := range definition.DeckLocs {
		converted := deckLoc(loc)
		if s.tables != nil && s.tables.defs != nil {
			if obj := s.tables.defs.GetObject(loc.ID); obj != nil {
				converted.Blocks = obj.ClipType != 0
			}
		}
		out = append(out, converted)
	}
	return out
}

// staticSpecFor builds a static ship's spec
// (StaticShips.Sailing.js:80-103).
func (s *shared) staticSpecFor(definition *StaticShipRow) game.BoatSpec {
	locs, walkable := s.templateLocations(definition)
	additions := s.staticDeckLocs(definition)
	replaced := func(loc game.BoatDeckLoc) bool {
		for _, add := range additions {
			if add.X == loc.X && add.Y == loc.Y && add.Level == loc.Level && add.Shape == loc.Shape {
				return true
			}
		}
		return false
	}
	var kept []game.BoatDeckLoc
	for _, loc := range locs {
		if !replaced(loc) {
			kept = append(kept, loc)
		}
	}
	tiles := walkable
	if definition.WalkableTiles != nil {
		tiles = nil
		for _, tile := range definition.WalkableTiles {
			tiles = append(tiles, game.DeckTile{X: tile[0], Y: tile[1]})
		}
	}
	return game.BoatSpec{
		Type:           definition.ID,
		ConfigID:       definition.ConfigID,
		TemplateChunkX: definition.TemplateChunkX,
		TemplateChunkY: definition.TemplateChunkY,
		SizeX:          definition.SizeX,
		SizeZ:          definition.SizeZ,
		Hull: game.BoatHull{
			OffsetX: definition.Hull.OffsetX, OffsetY: definition.Hull.OffsetY,
			Width: definition.Hull.Width, Length: definition.Hull.Length,
		},
		DeckCentreX:  definition.DeckCentreX,
		DeckCentreY:  definition.DeckCentreY,
		DeckLevel:    definition.DeckLevel,
		WalkableDeck: tiles,
		BoardingTile: game.DeckTile{X: definition.BoardingTile.X, Y: definition.BoardingTile.Y},
		Locs:         append(kept, additions...),
		SyncLocs:     additions,
	}
}

// deckLocation is a deck tile's world location
// (StaticShips.Sailing.js deckLocation).
func (s *shared) deckLocation(ship *staticShip, x, y int) game.Location {
	return game.Location{X: ship.boat.DeckBaseX() + x, Y: ship.boat.DeckBaseY() + y, Z: 0}
}

// addDeckNpc spawns an NPC on a ship's deck
// (StaticShips.Sailing.js:181-195).
func (s *shared) addDeckNpc(ship *staticShip, npcID, x, y int, owner *game.Player, shared bool, face *int) *game.NPC {
	location := s.deckLocation(ship, x, y)
	var spawnOwner *game.Player
	if !shared && owner != nil {
		spawnOwner = owner
	}
	npc := s.api.SpawnNpc(npcID, location, spawnOwner)
	if npc == nil {
		return nil
	}
	if face != nil {
		npc.SetFace(game.Direction(*face))
	}
	if manager := s.boatManager(); manager != nil {
		if deck := manager.GetDeck(ship.boat); deck != nil {
			deck.Enter(npc)
		}
	}
	return npc
}

// spawnDeckNpcs spawns the NPCs a ship's data places on its
// deck (StaticShips.Sailing.js:105-115).
func (s *shared) spawnDeckNpcs(ship *staticShip, owner *game.Player) []*game.NPC {
	var npcs []*game.NPC
	for _, row := range ship.definition.DeckNPCs {
		if npc := s.addDeckNpc(ship, row.ID, row.X, row.Y, owner, owner == nil, row.Face); npc != nil {
			npcs = append(npcs, npc)
		}
	}
	return npcs
}

// spawnStaticShip spawns a fixed ship from the data file
// (StaticShips.Sailing.js:117-149). A zero fineX/fineY uses
// the definition's.
func (s *shared) spawnStaticShip(id string, owner *game.Player, ownerOnly bool, entityIndex *int, fineX, fineY *int, level, angle int) *staticShip {
	if !s.ready() {
		return nil
	}
	var definition *StaticShipRow
	for i := range s.tables.StaticShips {
		if s.tables.StaticShips[i].ID == id {
			definition = &s.tables.StaticShips[i]
			break
		}
	}
	if definition == nil {
		return nil
	}
	spec := s.staticSpecFor(definition)
	maxHitpoints := int(definition.Hitpoints)
	if definition.Sailing != nil {
		stats, ok := s.tables.boatStatsForRow(definition.Sailing.SidepanelBoatType)
		if !ok {
			return nil
		}
		maxHitpoints = stats.Hitpoints
	}
	placement := game.BoatPlacement{FineX: definition.FineX, FineY: definition.FineY, Level: level, Angle: angle}
	if fineX != nil {
		placement.FineX = *fineX
	}
	if fineY != nil {
		placement.FineY = *fineY
	}
	ownerIndex := -1
	if owner != nil {
		ownerIndex = owner.GetIndex()
	}
	manager := s.boatManager()
	if manager == nil {
		return nil
	}
	var boat *game.Boat
	if entityIndex != nil {
		boat = manager.SpawnStatic(ownerIndex, spec, placement, *entityIndex)
	} else {
		boat = manager.SpawnStatic(ownerIndex, spec, placement)
	}
	if boat == nil {
		return nil
	}
	boat.OwnerOnly = ownerOnly
	ship := &staticShip{
		definition: *definition, boat: boat, spec: spec,
		hitpoints: maxHitpoints, maxHitpoints: maxHitpoints,
	}
	s.staticState.byEntity[boat.EntityIndex] = ship
	s.staticState.byID[id] = ship
	ship.npcs = s.spawnDeckNpcs(ship, owner)
	return ship
}

// staticCanSee reports whether a player may see and use a
// ship (StaticShips.Sailing.js canSee).
func (s *shared) staticCanSee(p *game.Player, ship *staticShip) bool {
	if ship == nil || ship.boat == nil {
		return false
	}
	manager := s.boatManager()
	return manager != nil && manager.GetBoat(ship.boat.EntityIndex) == ship.boat && manager.CanSeeBoat(&p.Mobile, ship.boat)
}

// staticInRange is the main-world range from the player's
// root tile to the ship's centre (StaticShips.Sailing.js
// inRange).
func (s *shared) staticInRange(p *game.Player, ship *staticShip, rangeTiles int) bool {
	manager := s.boatManager()
	if manager == nil {
		return false
	}
	root := manager.RootLocation(&p.Mobile)
	target := game.Location{X: ship.boat.TileX(), Y: ship.boat.TileY(), Z: ship.boat.Level}
	return root.IsWithinDistance(target, rangeTiles)
}

// leaveDeck takes a player off a boat deck, if aboard one.
func (s *shared) leaveDeck(p *game.Player) {
	manager := s.boatManager()
	if manager == nil {
		return
	}
	aboard := manager.GetBoatAboard(&p.Mobile)
	if aboard == nil {
		return
	}
	if deck := manager.GetDeck(aboard); deck != nil && deck.HasMember(p) {
		deck.Leave(p, false)
	}
}

// boardStaticShip boards a ship at its captured tile
// (StaticShips.Sailing.js:197-213). It returns a refusal
// message, or "".
func (s *shared) boardStaticShip(p *game.Player, ship *staticShip) string {
	if !s.staticCanSee(p, ship) {
		return "That ship is no longer there."
	}
	manager := s.boatManager()
	if aboard := manager.GetBoatAboard(&p.Mobile); aboard != nil && s.staticShip(aboard.EntityIndex) != nil {
		return "You're already on a ship."
	}
	previous := &staticReturn{ship: ship, player: p, area: p.Area(), location: p.Location()}
	s.leaveDeck(p)
	if deck := manager.GetDeck(ship.boat); deck != nil {
		deck.Enter(p)
	}
	s.staticState.returns[p.GetIndex()] = previous
	game.MovePlayerTo(p, s.deckLocation(ship, ship.spec.BoardingTile.X, ship.spec.BoardingTile.Y))
	return ""
}

// staticFallback is the player's own boat deck, or their
// last dock return point (StaticShips.Sailing.js
// fallbackDestination).
func (s *shared) staticFallback(p *game.Player) (*game.BoatDeckArea, game.Location) {
	core := s.sailingCore()
	manager := s.boatManager()
	if core != nil && manager != nil {
		if boat := core.InstanceFor(p); boat != nil && manager.GetBoat(boat.EntityIndex) == boat {
			deck := manager.GetDeck(boat)
			if spec, ok := manager.GetSpec(boat); ok && deck != nil {
				return deck, game.Location{X: boat.DeckBaseX() + spec.BoardingTile.X, Y: boat.DeckBaseY() + spec.BoardingTile.Y, Z: 0}
			}
		}
		return nil, core.ReturnLocation(p)
	}
	return nil, game.DefaultRespawnLocation
}

// restoreStaticReturn restores a stored return
// (StaticShips.Sailing.js restore).
func (s *shared) restoreStaticReturn(p *game.Player, previous *staticReturn) {
	if previous != nil && previous.area == nil {
		game.MovePlayerTo(p, previous.location)
		return
	}
	if previous != nil && previous.area != nil {
		manager := s.boatManager()
		if manager != nil {
			if boat := manager.GetBoatAboard(&p.Mobile); boat == nil {
				// The stored area is a deck only when its
				// boat is still live; recover it through the
				// deck whose area it is.
				for _, candidate := range manager.All() {
					if deck := manager.GetDeck(candidate); deck != nil && deck.Area == previous.area {
						deck.Enter(p)
						game.MovePlayerTo(p, previous.location)
						return
					}
				}
			}
		}
	}
	deck, location := s.staticFallback(p)
	if deck != nil {
		deck.Enter(p)
	}
	game.MovePlayerTo(p, location)
}

// leaveStaticShip returns the player to where they boarded
// from (StaticShips.Sailing.js leave).
func (s *shared) leaveStaticShip(p *game.Player) bool {
	manager := s.boatManager()
	if manager == nil {
		return false
	}
	current := manager.GetBoatAboard(&p.Mobile)
	if current == nil || s.staticShip(current.EntityIndex) == nil {
		return false
	}
	previous := s.staticState.returns[p.GetIndex()]
	delete(s.staticState.returns, p.GetIndex())
	s.leaveDeck(p)
	s.restoreStaticReturn(p, previous)
	return true
}

// disposeStaticShip evacuates every passenger, then
// removes the ship and its live deck (StaticShips.Sailing.
// js dispose).
func (s *shared) disposeStaticShip(ship *staticShip) {
	if ship == nil {
		return
	}
	manager := s.boatManager()
	if manager != nil {
		if deck := manager.GetDeck(ship.boat); deck != nil {
			for _, p := range deck.GetPlayers() {
				s.leaveStaticShip(p)
			}
		}
	}
	for _, npc := range ship.npcs {
		s.removeDeckNpc(ship.boat, npc)
	}
	ship.npcs = nil
	for index, previous := range s.staticState.returns {
		if previous.ship != ship {
			continue
		}
		p := previous.player
		if p != nil && p.Area() == nil && game.IsDeckTile(p.Location().X, p.Location().Y) {
			s.restoreStaticReturn(p, previous)
		}
		delete(s.staticState.returns, index)
	}
	delete(s.staticState.byEntity, ship.boat.EntityIndex)
	if s.staticState.byID[ship.definition.ID] == ship {
		delete(s.staticState.byID, ship.definition.ID)
	}
	if manager != nil {
		manager.Dispose(ship.boat)
	}
}

// damageStaticShip applies damage; sunk is true only for
// the hit that takes it from positive HP to zero
// (StaticShips.Sailing.js damage).
func (s *shared) damageStaticShip(ship *staticShip, amount int) (dealt, hitpoints int, sunk, alreadySunk bool) {
	if ship == nil || ship.hitpoints <= 0 {
		hp := 0
		if ship != nil {
			hp = ship.hitpoints
		}
		return 0, hp, false, true
	}
	dealt = amount
	if dealt < 0 {
		dealt = 0
	}
	if dealt > ship.hitpoints {
		dealt = ship.hitpoints
	}
	ship.hitpoints -= dealt
	return dealt, ship.hitpoints, ship.hitpoints <= 0, false
}

// forgetStaticPlayer steps a logging-out player off any
// static deck and removes their owner-only ships
// (StaticShips.Sailing.js forget).
func (s *shared) forgetStaticPlayer(p *game.Player) {
	previous := s.staticState.returns[p.GetIndex()]
	manager := s.boatManager()
	if manager != nil {
		if aboard := manager.GetBoatAboard(&p.Mobile); aboard != nil && s.staticShip(aboard.EntityIndex) != nil {
			s.leaveStaticShip(p)
		}
	}
	var owned []*staticShip
	for _, ship := range s.staticState.byEntity {
		if ship.boat.OwnerOnly && ship.boat.OwnerPlayerID == p.GetIndex() {
			owned = append(owned, ship)
		}
	}
	for _, ship := range owned {
		s.disposeStaticShip(ship)
	}
	location := p.Location()
	if p.Area() == nil && game.IsDeckTile(location.X, location.Y) {
		if previous != nil && previous.area == nil {
			p.SetLocation(previous.location)
		} else {
			_, fallback := s.staticFallback(p)
			p.SetLocation(fallback)
		}
	}
	delete(s.staticState.returns, p.GetIndex())
}

// staticShipInteract is boarding for any spawned static
// ship (StaticShipHooks.Sailing.js interact).
func (s *shared) staticShipInteract(event *plugins.WorldEntityInteractionEvent) {
	if event == nil || event.ClickType != 1 || event.Player == nil {
		return
	}
	ship := s.staticShip(event.EntityIndex)
	if ship == nil || (ship.definition.Boardable != nil && !*ship.definition.Boardable) || !s.staticCanSee(event.Player, ship) {
		return
	}
	if !s.staticInRange(event.Player, ship, staticBoardRange) {
		event.Player.SendMessage("You can't reach that ship.")
		event.Handled = true
		return
	}
	if manager := s.boatManager(); manager != nil && manager.GetBoatAboard(&event.Player.Mobile) == ship.boat {
		s.leaveStaticShip(event.Player)
	} else if refusal := s.boardStaticShip(event.Player, ship); refusal != "" {
		event.Player.SendMessage(refusal)
	}
	event.Handled = true
}

// registerStaticShips wires the static ships
// (StaticShipHooks.Sailing.js register).
func (s *shared) registerStaticShips() {
	s.staticState.byEntity = map[int]*staticShip{}
	s.staticState.byID = map[string]*staticShip{}
	s.staticState.returns = map[int]*staticReturn{}
	s.registerShipCombat()
	s.api.OnWorldEntityInteraction(s.staticShipInteract)
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			s.forgetStaticPlayer(event.Player)
		}
	})
}

package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/sailing"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

// installSailingTables resolves the Sailing content tables
// against the loaded cache definitions and installs them on
// the registered Sailing plugin, plus the members-world
// flag. It runs before hub Load (see newPluginHub):
// Register builds the hook registrations from the tables,
// so a call after Load is too late for it. With nil defs
// (NoCache mode) the tables stay uninstalled and every
// Sailing handler degrades to a no-op, the same
// no-definitions degradation as the rest of the server; the
// members-world flag is still installed, as it does not
// depend on the cache.
//
// Sailing is members-only (Members: true on the plugin) —
// the flag gates the members-only branches as TS does it.
// LoadFromCache fails the boot on an unresolvable name (the
// Construction precedent): TS fails the load the same way
// (Cargo.Sailing.js).
func installSailingTables(worldDef *config.World, defs *cache.CacheDefinitions) error {
	if worldDef != nil {
		sailing.SetMembersWorld(worldDef.MembersWorld)
	}
	if defs == nil {
		return nil
	}
	tables, err := sailing.LoadFromCache(defs)
	if err != nil {
		return err
	}
	sailing.SetTables(tables)
	return nil
}

// installSailingWorldSeams installs the world seams on the
// Sailing plugin (the hunterwiring.go precedent): the task
// manager, the world process cycle, the player and NPC
// lists, the blocked-tile check (tileBeside), the object
// registry (charting spots, wrecks and trial locs register
// through it) and the NPC spawn queues (crew, static-ship
// and creature NPCs). It runs after the RegionManager is
// installed and before the engine starts.
func installSailingWorldSeams(world *game.World) {
	if world == nil {
		return
	}
	sailing.SetWorldSeams(world.Tasks(), world.ProcessCycle, world.Players().All, world.NPCs().All,
		func(pos game.Location, area *game.PrivateArea) bool {
			return world.RegionManager().BlockedInArea(pos, area)
		})
	sailing.SetObjectSeams(world.GameObjects().Register, world.GameObjects().Deregister)
	sailing.SetNpcSpawnSeams(world.QueueAddNPC, func(n *game.NPC) { world.QueueRemoveNPC(n.Index) })
}

// registerSailingContent registers the boat types and docks
// with the sailing engine, installs the built spec
// resolver, and wires the can-bank-item gate (phase 62).
// It runs after InstallSailing (see sailingwiring.go):
// InstallSailing creates the runtime, this gives it the
// content. With no tables installed (NoCache mode) the
// registration is a no-op and boats stay unspawnable.
// sailingDropWarning adapts the hub custom-event emit to
// the drop listener's item:drop-warning seam
// (DropItemPacketListener.ts:103).
func sailingDropWarning(hub *plugins.Hub) func(*game.DropWarningRequest) {
	return func(request *game.DropWarningRequest) {
		hub.EmitCustomEvent(game.DropWarningEventName, request)
	}
}

func registerSailingContent(hub *plugins.Hub, core *game.Sailing) {
	sailing.RegisterContent(core)
	if hub != nil {
		game.SetCanBankItemGate(hub.EmitCanBankItem)
		game.SetCanBankGate(hub.EmitCanBank)
	}
}

// installSailingDeckDeps wires the boat-deck object seams
// onto a Deps value (the object listener's deck branches,
// ObjectActionPacketListener.ts:102-155, 197-240): the
// hub's deck-reach registries, BoatManager.rootLocation,
// the other-deck loc resolution (onOtherDeck), ownOnly,
// the deck still-stands check, and the wait task schedule.
// It runs after InstallObjectListeners (which replaces
// deps.ObjectHooks wholesale), beside
// installWorldEntityListenerDeps. A nil manager leaves the
// boat seams unset and the deck branches inert.
func installSailingDeckDeps(deps *listeners.Deps, hub *plugins.Hub, manager *game.BoatManager, defs listeners.ObjectDefinitionSource, tasks *game.TaskManager) {
	if deps == nil {
		return
	}
	if hub != nil {
		deps.ObjectHooks.DeckReach = hub.DeckReach
		deps.ObjectHooks.UsableFromDeck = hub.UsableFromDeck
	}
	if tasks != nil {
		deps.ObjectHooks.ScheduleTask = tasks.Schedule
	}
	if manager == nil {
		return
	}
	deps.ObjectHooks.RootLocation = func(p *game.Player) game.Location {
		return manager.RootLocation(&p.Mobile)
	}
	deps.ObjectHooks.OwnOnlyBoat = func(p *game.Player, boat *game.Boat) bool {
		return boat.OwnerOnly && boat.OwnerPlayerID == p.GetIndex()
	}
	deps.ObjectHooks.DeckObjectStands = func(boat *game.Boat, obj listeners.ObjectEntry) bool {
		deck := manager.GetDeck(boat)
		if deck == nil {
			return false
		}
		for _, entry := range deck.GetObjects() {
			if listeners.ObjectEntry(entry) == obj {
				return true
			}
		}
		return false
	}
	deps.ObjectHooks.OtherDeckObject = func(p *game.Player, id, x, y int) (listeners.ObjectEntry, *game.Boat) {
		return otherDeckObject(manager, defs, p, id, x, y)
	}
}

// otherDeckObject ports onOtherDeck
// (ObjectActionPacketListener.ts:205-240): the clicked loc
// on a boat's deck other than the one the player is on,
// and that boat. The NPC ships' decks (a Barracuda Trial's
// rum boats) and the player's own owner-only boat (the one
// shown in the shipyard): never another player's boat.
func otherDeckObject(manager *game.BoatManager, defs listeners.ObjectDefinitionSource, p *game.Player, id, x, y int) (listeners.ObjectEntry, *game.Boat) {
	own := p.PrivateArea()
	matches := func(entry *game.GameObject) bool {
		if entry.ID() == id {
			return true
		}
		if defs == nil {
			return false
		}
		def, ok := defs.ObjectForPlayer(entry.ID(), p)
		return ok && def.ID() == id
	}
	ownOnly := func(boat *game.Boat) bool {
		return boat.OwnerOnly && boat.OwnerPlayerID == p.GetIndex()
	}
	var ships []*game.Boat
	for _, boat := range manager.All() {
		if !boat.Static && !ownOnly(boat) {
			continue
		}
		deck := manager.GetDeck(boat)
		if deck == nil || deck.PrivateArea == own {
			continue
		}
		if !manager.CanSeeBoat(&p.Mobile, boat) {
			continue
		}
		ships = append(ships, boat)
	}
	if len(ships) == 0 {
		return nil, nil
	}
	if game.IsDeckTile(x, y) {
		for _, boat := range ships {
			if !boat.ContainsDeckTile(x, y) {
				continue
			}
			for _, entry := range manager.GetDeck(boat).GetObjects() {
				loc := entry.Location()
				if loc.X == x && loc.Y == y && matches(entry) {
					return entry, boat
				}
			}
		}
	}
	// The tile didn't match (a click on a ship drawn at sea
	// may come in other coordinates): the nearest NPC ship
	// close by with that loc on its deck.
	root := manager.RootLocation(&p.Mobile)
	var bestObj *game.GameObject
	var bestBoat *game.Boat
	bestDistance := 0
	for _, boat := range ships {
		// The player's own boat is a drawn deck in the
		// shipyard: only its exact tile counts.
		if ownOnly(boat) {
			continue
		}
		distance := max(absInt(boat.TileX()-root.X), absInt(boat.TileY()-root.Y))
		if distance > otherDeckSearchTiles || (bestBoat != nil && bestDistance <= distance) {
			continue
		}
		for _, entry := range manager.GetDeck(boat).GetObjects() {
			if !matches(entry) {
				continue
			}
			if defs != nil {
				def, ok := defs.ObjectForPlayer(entry.ID(), p)
				if !ok || !hasAnyInteraction(def) {
					continue
				}
			}
			bestObj, bestBoat, bestDistance = entry, boat, distance
			break
		}
	}
	if bestBoat != nil {
		return bestObj, bestBoat
	}
	return nil, nil
}

// otherDeckSearchTiles is OTHER_DECK_SEARCH_TILES: how far
// off an NPC ship can be for a click on its loc to find it
// by id.
const otherDeckSearchTiles = 32

func hasAnyInteraction(def listeners.ObjectDefinition) bool {
	for _, option := range def.Interactions() {
		if option != "" {
			return true
		}
	}
	return false
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

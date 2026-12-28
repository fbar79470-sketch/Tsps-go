package construction

import (
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Construction is the Go port of the upstream Construction entry
// plugin (Construction.plugin.js, 13 lines, members: true) and
// its units (12,306 lines): Core, Ids, Data, StorageState,
// Estate, House, Instance, Servants, Storage, MahoganyHomes and
// the room-facility / play-room / service units. See
// PHASE60_PLAN.md for the scope boundary: Retrieval
// (Retrieval.Construction.js) is NOT ported — it is required by
// nothing anywhere in the whole server tree.
//
// Tables are transcribed into Go source with round-trip tests
// (the Phase 33/54/59 precedent) — the 15 construction JSONs
// and the Layouts / Worklist JS modules are NEVER copied into
// the repo as assets.
//
// The house save ("construction:house") is a map[string]any,
// never a Go struct: the persist layer rejects structs
// (persist/attributes.go: validateAttributeValue) — the farming
// precedent (internal/content/farming/farming.go).
//
// Handlers degrade to a no-op while the tables are uninstalled
// (NoCache mode), the same no-definitions degradation as the
// rest of the server.
//
// Slice A lands the data + state + scaffold only
// (PHASE60_PLAN.md §4.2): the transcribed tables, the cache DB
// 110/111/112 resolution, the lookup maps, the default house,
// the House / RoomSave map-backed types, the houseFor registry,
// and this scaffold. Slices B/C/D add their registerXxx methods
// and the coordinator wires them into register() at merge; this
// file's register() calls ONLY Slice A's registrations for now.

// shared is the package singleton: the tables, the members flag,
// the world seams installed by cmd/server, and the per-player
// state TS keeps in WeakMaps.
type shared struct {
	api    *plugins.Api
	emit   func(name string, payload any)
	tables *Tables
	// members is the members-world flag (world.MembersWorld).
	members bool
	// tasks is the installed TaskManager fallback (the api's
	// GetTaskManager wins when the hub is loaded; the herblore
	// taskManager precedent).
	tasks *game.TaskManager
	// cycleFunc answers the world process cycle (world.ProcessCycle).
	cycleFunc func() int64
	// playersFunc answers the connected players (world.Players().All,
	// the farming precedent): visit/refusal lookups and adverts.
	playersFunc func() []*game.Player
	// regions is the installed RegionManager (furniture/door clipping
	// in the house, RegionManager.AddObjectClippingInArea).
	regions *game.RegionManager
	// objects is the installed world object registry: house objects
	// are registered with it (playerUpdate=true) so client clicks on
	// furniture, doors and hotspots resolve through the listener's
	// registry lookup (listeners/objectaction.go) — a private-area
	// object never reaches the tile map (game/objects.go mapAdd),
	// so house objects are built with a nil private area and
	// tracked on the house instead (see instance.go).
	objects *game.ObjectRegistry
	// extra is the lazily resolved id set house.go's extraIDs
	// fills from the cache (viewer varbits, room-creation and
	// viewer interfaces, chair sequences, estate-agent varbits).
	extra *extraIDs
	// Per-player state (TS WeakMaps; the agility shared-map precedent).
	loading          map[*game.Player]bool
	houseOptionsOpen map[*game.Player]bool
	kickVisible      map[*game.Player]bool
	adverts          map[*game.Player]*advert
	lastAdvertised   map[int64]int64
	lastVisited      map[*game.Player]*game.Player
	pendingFurniture map[*game.Player]*pendingFurnitureMenu
	pendingRooms     map[*game.Player]*pendingRoomMenu
	viewers          map[*game.Player]*houseViewer
	roomPreviews     map[*game.Player][]*game.GameObject
	seated           map[*game.Player]*chairSeat
	portalClicks     map[*game.Player]game.Location
	boardLocations   map[*game.Player]int
	// instances maps a runtime House to its live instance
	// (instance.go); activeHouses (state.go) maps players to
	// their House.
	instances map[*House]*PlayerHouseInstance
}

// nowMillis is the wall clock in milliseconds (TS Date.now);
// tests replace it to drive the advert timers.
var nowMillis = func() int64 { return time.Now().UnixMilli() }

func newShared() *shared {
	return &shared{
		loading:          map[*game.Player]bool{},
		houseOptionsOpen: map[*game.Player]bool{},
		kickVisible:      map[*game.Player]bool{},
		adverts:          map[*game.Player]*advert{},
		lastAdvertised:   map[int64]int64{},
		lastVisited:      map[*game.Player]*game.Player{},
		pendingFurniture: map[*game.Player]*pendingFurnitureMenu{},
		pendingRooms:     map[*game.Player]*pendingRoomMenu{},
		viewers:          map[*game.Player]*houseViewer{},
		roomPreviews:     map[*game.Player][]*game.GameObject{},
		seated:           map[*game.Player]*chairSeat{},
		portalClicks:     map[*game.Player]game.Location{},
		boardLocations:   map[*game.Player]int{},
		instances:        map[*House]*PlayerHouseInstance{},
	}
}

// plugin is the package singleton, initialized at package load
// so the Set* installers work before hub Load
// (installConstructionTables runs before Load, as Firemaking's
// wiring comment explains).
var plugin = newShared()

func init() {
	plugins.Register(Plugin)
}

// Plugin is the registered Construction plugin value.
var Plugin = plugin.plugin()

func (s *shared) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Construction",
		Description: "Construction: player-owned houses — rooms, furniture, servants, and Mahogany Homes.",
		Members:     true,
		Register: func(api *plugins.Api) {
			s.api = api
			s.emit = api.EmitCustomEvent
			s.register()
		},
	}
}

// SetTables installs the loaded tables on the package plugin
// (the Firemaking SetTables precedent; cmd/server calls it
// from installConstructionTables).
func SetTables(t *Tables) {
	if plugin != nil {
		plugin.tables = t
	}
}

// SetMembersWorld installs the members-world flag on the
// package plugin (the Firemaking SetMembersWorld precedent).
func SetMembersWorld(members bool) { plugin.members = members }

// SetWorldSeams installs the world seams on the package plugin.
// All of them may be nil: the handlers degrade.
func SetWorldSeams(tasks *game.TaskManager, cycle func() int64, players func() []*game.Player, regions *game.RegionManager, objects *game.ObjectRegistry) {
	if plugin == nil {
		return
	}
	plugin.tasks = tasks
	plugin.cycleFunc = cycle
	plugin.playersFunc = players
	plugin.regions = regions
	plugin.objects = objects
}

// taskManager returns the TaskManager to schedule on: the
// hub's first (the herblore taskManager precedent), else the
// installed fallback. Nil schedules nothing.
func (s *shared) taskManager() *game.TaskManager {
	if s == nil {
		return nil
	}
	if s.api != nil {
		if tm := s.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return s.tasks
}

// cycle returns the world process cycle (world.ProcessCycle),
// or 0 without the seam.
func (s *shared) cycle() int64 {
	if s == nil || s.cycleFunc == nil {
		return 0
	}
	return s.cycleFunc()
}

// players returns the connected players, or nil without the seam.
func (s *shared) players() []*game.Player {
	if s == nil || s.playersFunc == nil {
		return nil
	}
	return s.playersFunc()
}

// tablesOK lives in altars.go (shared by every unit in this
// package).

// register attaches the plugin: persist attributes first, then
// each slice's registrations (the coordinator wires the calls at
// merge; slices implement registerXxx without calling them).
func (s *shared) register() {
	if s.api == nil {
		return
	}
	s.api.PersistAttribute(HOUSE_ATTRIBUTE, defaultHouse())
	s.api.PersistAttribute(DECORATIONS_ATTRIBUTE, map[string]any{})
	// Slice B: house core + instance.
	s.registerHouse(s.api)
	s.registerRooms(s.api)
	s.registerFurniture(s.api)
	s.registerEstate(s.api)
	s.registerCommands(s.api)
	// Slice C2: play rooms, dungeon, menagerie.
	s.registerGamesRoom(s.api)
	s.registerCombatRoom(s.api)
	s.registerCombatRing(s.api)
	s.registerRangingGames(s.api)
	s.registerElementalBalance(s.api)
	s.registerAttackStone(s.api)
	s.registerMenagerie(s.api)
	s.registerPetForms(s.api)
	s.registerDungeon(s.api)
	s.registerTreasureHunt(s.api)
	s.registerPrizes(s.api)
	s.registerHangman(s.api)
	s.registerJester(s.api)
	s.registerClockworkToys(s.api)
	// Slice D: people + services.
	s.registerServants(s.api)
	s.registerStorage(s.api)
	s.registerMahoganyHomes(s.api)
	// Slice C1: room facilities.
	s.registerAltars(s.api)
	s.registerLectern(s.api)
	s.registerKitchen(s.api)
	s.registerWorkbench(s.api)
	s.registerWorkshop(s.api)
	s.registerStudy(s.api)
	s.registerBookcase(s.api)
	s.registerMounted(s.api)
	s.registerTrophies(s.api)
	s.registerCapeHanger(s.api)
	s.registerScrying(s.api)
	s.registerTea(s.api)
	s.registerTipJar(s.api)
	s.registerThroneRoom(s.api)
	s.registerJewelleryBox(s.api)
	s.registerNexus(s.api)
	s.registerPortals(s.api)
	s.registerStairs(s.api)
	s.registerSuperiorGarden(s.api)
	s.registerGardenPlants(s.api)
	s.registerDecorations(s.api)
	s.registerCarpenterOutfit(s.api)
}

package sailing

// Sailing is the Go port of the upstream Sailing entry
// plugin and its units (108 files / 20,617 lines, members:
// true): boat building and upgrades at shipyards,
// shipwrights and their workbench, lost schematics, the
// sidepanel and boat selection, gangplank boarding, helm
// sailing with trim and wind catchers, anchors, boat
// teleport and summon, facilities (cargo hold, kegs,
// crystal extractor, cannons), cargo and tools, port tasks
// and bounties, crew, charting, salvaging and shipwrecks,
// sea combat and creatures, static ships, the Clue Turtle
// and the Barracuda Trials.
//
// The sailing ENGINE mechanisms (boat movement, wind,
// template regions/instancing, world entities, projectile
// and camera encoders) were ported in Phase 21 and live in
// internal/game; this package is the skill content on top
// of them (PHASE62_PLAN.md §1.2).
//
// Tables are transcribed into Go source with round-trip
// tests (the Phase 33/54/59 precedent) — the 16 data JSONs
// are NEVER copied into the repo as assets; gen_tables.go
// re-emits tables_data.go from them.
//
// Handlers degrade to a no-op while the tables are
// uninstalled (NoCache mode), the same no-definitions
// degradation as the rest of the server.

import (
	"math/rand"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// mathRandFloat64 is the live random source (Math.random in
// TS); tests replace it with a seeded function.
var mathRandFloat64 = rand.Float64

// Persistent attribute keys (upstream persistAttribute
// calls; Go's persist layer matches exact keys).
const (
	attrLastTeleportedBoat       = "sailing:last-teleported-boat"
	attrCargoDrawStacked         = "sailing:cargo-draw-stacked"
	attrCargoQuantityMode        = "sailing:cargo-quantity-mode"
	attrCargoWarningDismissed    = "sailing:cargo-warning-dismissed"
	attrRecoveryWarningDismissed = "sailing:recovery-cost-warning-dismissed"
	attrLastSummonedBoat         = "sailing:last-summoned-boat"
	attrSchematics               = "sailing:schematics"
	attrDuckResetAt              = "charting:duck-reset-at"
	attrDrinkNoWarning           = "charting:drink-no-warning"
	attrFishierArena             = "charting:fishier-arena"
	attrFishierRewards           = "charting:fishier-rewards"
	attrPoteenReward             = "charting:poteen-reward"
	attrWeatherStation           = "charting:weather-station"
	attrPendingBagRewards        = "port-tasks:pending-bag-rewards"
	attrPendingCoinBags          = "port-tasks:pending-coin-bags"
	attrLogFirstOpened           = "port-tasks:log-first-opened"
	attrLogTab                   = "port-tasks:log-tab"
	// attrToolsUnlocked is Commands.Sailing.js's
	// TOOLS_UNLOCKED_ATTRIBUTE.
	attrToolsUnlocked = "sailing:tools-unlocked"
)

// shared is the package singleton: the tables, the members
// flag, the world seams installed by cmd/server, and the
// per-slice state.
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
	// cycleFunc answers the world process cycle.
	cycleFunc func() int64
	// playersFunc answers the online players.
	playersFunc func() []*game.Player
	// npcsFunc answers the online NPCs.
	npcsFunc func() []*game.NPC
	// blockedFunc answers whether a tile is blocked in a
	// private area (RegionManager.BlockedInArea).
	blockedFunc func(pos game.Location, area *game.PrivateArea) bool
	// registerGroundItem registers a ground item stack;
	// deregisterGroundItem removes one.
	registerGroundItem   func(item *game.ItemOnGround)
	deregisterGroundItem func(item *game.ItemOnGround)
	// addObject/deregisterObject queue object adds/removes
	// with the world object registry.
	addObject        func(obj *game.GameObject, playerUpdate bool)
	deregisterObject func(obj *game.GameObject, playerUpdate bool)
	// addNPC/removeNPC queue NPC adds/removes with the world
	// (world.QueueAddNPC / QueueRemoveNPC).
	addNPC    func(*game.NPC)
	removeNPC func(*game.NPC)
	// nowFunc answers the wall clock; tests replace it.
	nowFunc func() time.Time

	// Slice state, one field per slice as they land.
	panelState    *panelState
	shipyardState *shipyardState
	helmState     *helmState
	cargoState    *cargoState
	crewState     *crewState
	chartState    *chartState
	salvageState  *salvageState
	seaState      *seaState
	trialState    *trialState
	staticState   *staticState
	// questShips tracks owner-only quest static ships
	// per player by ship id (Phase 207).
	questShips    map[*game.Player]map[string]*staticShip
	portTaskState *portTaskState
	selection     *selectionState
}

func newShared(api *plugins.Api) *shared {
	return &shared{
		api:           api,
		nowFunc:       time.Now,
		panelState:    &panelState{},
		shipyardState: &shipyardState{},
		helmState:     &helmState{},
		cargoState:    &cargoState{},
		crewState:     &crewState{},
		chartState:    &chartState{},
		salvageState:  &salvageState{},
		seaState:      &seaState{},
		trialState:    &trialState{},
		staticState:   &staticState{},
		portTaskState: &portTaskState{},
		selection:     &selectionState{pending: map[*game.Player]*selectionPending{}},
	}
}

// plugin is the package singleton, initialized at package
// load so the Set* installers work before hub Load.
var plugin = newShared(nil)

func init() {
	plugins.Register(Plugin)
}

// Plugin is the registered Sailing plugin value.
var Plugin = plugin.plugin()

func (s *shared) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Sailing",
		Description: "Sailing: boat building, shipyards and shipwrights, helm sailing, facilities, cargo, port tasks, crew, charting, salvaging, sea combat, static ships and the Barracuda Trials.",
		Members:     true,
		Register: func(api *plugins.Api) {
			s.api = api
			s.emit = api.EmitCustomEvent
			s.register()
		},
	}
}

// register wires every slice, in the entry plugin's order
// (Sailing.plugin.js:8-35).
func (s *shared) register() {
	s.registerPanel()
	s.registerWarnings()
	s.registerStaticShips()
	s.registerSelection()
	s.registerGangplank()
	s.registerHelm()
	s.registerAnchor()
	s.registerTravel()
	s.registerCrystal()
	s.registerKegs()
	s.registerCargo()
	s.registerPortTasks()
	s.registerCrew()
	s.registerCharting()
	s.registerSalvaging()
	s.registerSeaCombat()
	s.registerClueTurtle()
	s.registerShipyard()
	s.registerShipwright()
	s.registerWorkbench()
	s.registerSchematics()
	s.registerTrials()
	s.registerCommands()
	s.registerPhase206()
	s.registerPhase207()
}

// SetTables installs the loaded tables on the package
// plugin (the Firemaking SetTables precedent; cmd/server
// calls it from installSailingTables).
func SetTables(t *Tables) {
	if plugin != nil {
		plugin.tables = t
	}
}

// SetMembersWorld installs the members-world flag.
func SetMembersWorld(members bool) { plugin.members = members }

// SetWorldSeams installs the world seams. All may be nil:
// the handlers degrade.
func SetWorldSeams(tasks *game.TaskManager, cycle func() int64, players func() []*game.Player, npcs func() []*game.NPC, blocked func(pos game.Location, area *game.PrivateArea) bool) {
	if plugin == nil {
		return
	}
	plugin.tasks = tasks
	plugin.cycleFunc = cycle
	plugin.playersFunc = players
	plugin.npcsFunc = npcs
	plugin.blockedFunc = blocked
}

// SetRegisterGroundItem installs the ground-item register
// seam.
func SetRegisterGroundItem(fn func(item *game.ItemOnGround)) {
	if plugin != nil {
		plugin.registerGroundItem = fn
	}
}

// SetDeregisterGroundItem installs the ground-item
// deregister seam.
func SetDeregisterGroundItem(fn func(item *game.ItemOnGround)) {
	if plugin != nil {
		plugin.deregisterGroundItem = fn
	}
}

// SetObjectSeams installs the object registry seams.
func SetObjectSeams(add, remove func(obj *game.GameObject, playerUpdate bool)) {
	if plugin != nil {
		plugin.addObject = add
		plugin.deregisterObject = remove
	}
}

// SetNpcSpawnSeams installs the runtime NPC add/remove
// seams (world.QueueAddNPC / QueueRemoveNPC).
func SetNpcSpawnSeams(add, remove func(*game.NPC)) {
	if plugin != nil {
		plugin.addNPC = add
		plugin.removeNPC = remove
	}
}

// taskManager returns the TaskManager to schedule on: the
// hub's first (the herblore taskManager precedent), else
// the installed fallback. Nil schedules nothing.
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

// cycle returns the world process cycle, or 0 when no cycle
// seam is installed.
func (s *shared) cycle() int64 {
	if s == nil || s.cycleFunc == nil {
		return 0
	}
	return s.cycleFunc()
}

// players returns the online players, or nil.
func (s *shared) players() []*game.Player {
	if s == nil || s.playersFunc == nil {
		return nil
	}
	return s.playersFunc()
}

// npcs returns the online NPCs, or nil.
func (s *shared) npcs() []*game.NPC {
	if s == nil || s.npcsFunc == nil {
		return nil
	}
	return s.npcsFunc()
}

// sailingCore returns the game Sailing engine, resolved at
// call time (never captured at Register: InstallSailing
// runs after plugin Load in cmd/server).
func (s *shared) sailingCore() *game.Sailing {
	if s == nil || s.api == nil {
		return nil
	}
	core := s.api.Core()
	if core == nil {
		return nil
	}
	return core.Sailing()
}

// boatManager returns the game BoatManager, or nil.
func (s *shared) boatManager() *game.BoatManager {
	core := s.sailingCore()
	if core == nil {
		return nil
	}
	return core.BoatManager()
}

// ready reports whether the tables are installed.
func (s *shared) ready() bool {
	return s != nil && s.tables != nil
}

// emitEvent emits a custom event through the hub.
func (s *shared) emitEvent(name string, payload any) {
	if s != nil && s.emit != nil {
		s.emit(name, payload)
	}
}

package hunter

// Hunter is the Go port of the upstream Hunter entry plugin
// and its unit files (9,927 lines, members: true): Context
// (305), Data (142), Runtime (88), Traps, Pitfalls, Rabbits,
// Broavs, Dungeon, Catching, Implings, MagicBoxes, Matthias,
// Tracking, Birdhouses, Aerial, Annette, Ceto, Crabs,
// DriftNets, Herbiboar, Rumours, Overworld, LuckyLoot and
// ImplingTracker.
//
// Tables are transcribed into Go source with round-trip tests
// (the Phase 33/54/59 precedent) — the seven data JSONs and
// the ROWS of Data.Hunter.js are NEVER copied into the repo
// as assets; gen_tables.go re-emits tables_data.go from them.
//
// Handlers degrade to a no-op while the tables are uninstalled
// (NoCache mode), the same no-definitions degradation as the
// rest of the server.

import (
	"math/rand"
	"time"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// mathRandFloat64 is the live random source (Math.random in TS);
// tests replace it with a seeded function.
var mathRandFloat64 = rand.Float64

// Persistent attribute keys (the slice ATTRIBUTE constants;
// Hunter.plugin.js's persistAttribute("...*") forms have no Go
// equivalent — Go's persist layer matches exact keys only —
// and every slice stores a single value under its exact key,
// so the exact keys are registered here).
const (
	// birdhouseAttribute is Birdhouses.Hunter.js ATTRIBUTE.
	birdhouseAttribute = "hunter.birdhouses"
	// crabAttribute is Crabs.Hunter.js ATTRIBUTE.
	crabAttribute = "hunter.crabs"
	// driftNetAttribute is DriftNets.Hunter.js ATTRIBUTE.
	driftNetAttribute = "hunter.drift-nets"
	// rumourAttribute is Rumours.Hunter.js ATTRIBUTE.
	rumourAttribute = "hunter.rumours"
	// trackingChargesAttribute is Tracking.Hunter.js ATTRIBUTE.
	trackingChargesAttribute = "hunter.pursuit-charges"
	// aerialFeedAttribute is Aerial.Hunter.js ATTRIBUTE.
	aerialFeedAttribute = "hunter.aerial-feed"
	// aerialCatchesAttribute is Aerial.Hunter.js's
	// "hunter.aerial-catches" counter.
	aerialCatchesAttribute = "hunter.aerial-catches"
	// herbiboarCountAttribute is Herbiboar.Hunter.js
	// COUNT_ATTRIBUTE.
	herbiboarCountAttribute = "hunter.herbiboars"
	// matthiasAttribute is Matthias.Hunter.js ATTRIBUTE.
	matthiasAttribute = "hunter:falconry-invested"
	// implingTotalsAttribute is ImplingTracker.Hunter.js
	// TOTALS_ATTRIBUTE.
	implingTotalsAttribute = "hunter:impling-totals"
)

// shared is the package singleton: the tables, the members flag,
// the world seams installed by cmd/server, and the per-player
// state TS keeps in H.players / H.actions / H.reserved /
// H.hidden plus one state field per slice.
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
	// playersFunc answers the online players (world.Players().All()).
	playersFunc func() []*game.Player
	// npcsFunc answers the online NPCs (world.NPCs().All()).
	npcsFunc func() []*game.NPC
	// registerGroundItem registers a ground item stack (the
	// agility registerGroundItem precedent); deregisterGroundItem
	// removes one (the prayer SetDeregisterGroundItem precedent).
	registerGroundItem   func(item *game.ItemOnGround)
	deregisterGroundItem func(item *game.ItemOnGround)
	// addObject/deregisterObject queue object adds/removes with
	// the world object registry (GameObjectRegistry.Register /
	// Deregister, installed by SetObjectSeams).
	addObject        func(obj *game.GameObject, playerUpdate bool)
	deregisterObject func(obj *game.GameObject, playerUpdate bool)
	// addNPC/removeNPC queue NPC adds/removes with the world
	// (world.QueueAddNPC / QueueRemoveNPC, installed by
	// SetNpcSpawnSeams).
	addNPC    func(*game.NPC)
	removeNPC func(*game.NPC)
	// nowFunc answers the wall clock (time.Now in production);
	// tests replace it with a fake clock.
	nowFunc func() time.Time
	// task is the running per-tick Hunter task (Runtime start).
	task *game.Task
	// tick is the Hunter task's counter (Runtime.Hunter.js H.tick).
	tick int64
	// players is the set of online players Hunter tracks
	// (Runtime.Hunter.js H.players): added on login and by
	// begin(), removed on logout.
	players map[*game.Player]bool
	// actions is the running timed action per player
	// (Context.Hunter.js H.actions).
	actions map[*game.Player]*hunterAction
	// reserved is the set of reserved NPCs (Context.Hunter.js
	// H.reserved, plan §1.4: map[*game.NPC]bool — TS keys the
	// Map by NPC).
	reserved map[*game.NPC]bool
	// hidden maps a hidden NPC to its hide state
	// (Context.Hunter.js H.hidden).
	hidden map[*game.NPC]*hiddenState
	// trapState is the Traps slice state (Traps.Hunter.js).
	trapState *trapState
	// pitfallState is the Pitfalls slice state (Pitfalls.Hunter.js).
	pitfallState *pitfallState
	// rabbitState is the Rabbits slice state (Rabbits.Hunter.js).
	rabbitState *rabbitState
	// broavState is the Broavs slice state (Broavs.Hunter.js).
	broavState *broavState
	// dungeonState is the Dungeon slice state (Dungeon.Hunter.js).
	dungeonState *dungeonState
	// catchingState is the Catching slice state (Catching.Hunter.js).
	catchingState *catchingState
	// implingState is the Implings slice state (ImplingTracker.Hunter.js
	// + Overworld.Hunter.js impling spawns).
	implingState *implingState
	// magicBoxState is the MagicBoxes slice state (MagicBoxes.Hunter.js).
	magicBoxState *magicBoxState
	// trackingState is the Tracking slice state (Tracking.Hunter.js).
	trackingState *trackingState
	// birdhouseState is the Birdhouses slice state (Birdhouses.Hunter.js).
	birdhouseState *birdhouseState
	// aerialState is the Aerial slice state (Aerial.Hunter.js).
	aerialState *aerialState
	// annetteState is the Annette slice state (Annette.Hunter.js).
	annetteState *annetteState
	// cetoState is the Ceto slice state (Ceto.Hunter.js).
	cetoState *cetoState
	// crabState is the Crabs slice state (Crabs.Hunter.js).
	crabState *crabState
	// driftNetState is the DriftNets slice state (DriftNets.Hunter.js).
	driftNetState *driftNetState
	// herbiboarState is the Herbiboar slice state (Herbiboar.Hunter.js).
	herbiboarState *herbiboarState
	// rumourState is the Rumours slice state (Rumours.Hunter.js).
	rumourState *rumourState
}

// Slice state placeholders. Each slice owns its state's
// contents; Worker B–D expand the struct declared here (a
// second declaration in a slice file would not compile).

// trapState is the Traps slice state (Traps.Hunter.js H.traps).
type trapState struct {
	traps map[*hunterTrap]bool
}

// pitfallState is the Pitfalls slice state (Pitfalls.Hunter.js
// teased / lastPit / runs / later).
type pitfallState struct {
	teased  map[*game.NPC]*pitTease
	lastPit map[*game.NPC]*game.GameObject
	runs    map[*game.NPC]*pitRun
	later   []pitLater
}

// rabbitState is the Rabbits slice state (Rabbits.Hunter.js
// holes / runs).
type rabbitState struct {
	holes map[*game.GameObject]int64
	runs  map[*rabbitRun]bool
}

// broavState is the Broavs slice state (Broavs.Hunter.js
// traps / released).
type broavState struct {
	traps    map[*game.Player]*broavTrap
	released map[*game.NPC]*game.Player
}

// dungeonState is the Dungeon slice state (Dungeon.Hunter.js traps).
type dungeonState struct {
	traps map[*game.Player]*dungeonTrap
}

// catchingState is the Catching slice state (Catching.Hunter.js):
// the falcon out with a player, the caught falcons by NPC, the
// players wearing a falconer's glove, and the per-player pending
// jar-loot rolls (pendingLoot, a WeakMap in TS).
type catchingState struct {
	falcons     map[*game.Player]*falconState
	caught      map[*game.NPC]*falconState
	gloved      map[*game.Player]bool
	pendingLoot map[*game.Player]map[int][]itemAmount
}

// implingState is the Implings slice state (Overworld.Hunter.js
// spawned + ImplingTracker.Hunter.js totals, which live on the
// player attribute, not here): the spawned overworld implings
// and their manifest/remove ticks.
type implingState struct {
	spawned map[*game.NPC]*overworldSpawn
}

// magicBoxState is the MagicBoxes slice state
// (MagicBoxes.Hunter.js): MagicBoxes has no runtime state in
// TS (REFUSED is a data set, kept as a const in magicboxes.go);
// the only per-load state is the resolved Bank-form interface
// group and inventory UID (widget 478, child 3), resolved from
// the cache at registration.
type magicBoxState struct {
	formInterface    int
	formInventoryUID int
	formResolved     bool
}

// trackingState is the Tracking slice state (Tracking.Hunter.js
// trails): the active pursuit trail per player.
type trackingState struct {
	trails map[*game.Player]*trackingTrail
}

// birdhouseState is the Birdhouses slice state (Birdhouses.Hunter.js
// bases / lastConfigs / seedLow / seedHigh).
type birdhouseState struct {
	bases       map[int]int
	lastConfigs map[*game.Player]map[int]int
	seedLow     map[int]bool
	seedHigh    map[int]bool
}

// aerialState is the Aerial slice state (Aerial.Hunter.js
// borrowed).
type aerialState struct {
	borrowed map[*game.Player]bool
}

// annetteState is the Annette slice state (Annette.Hunter.js
// openedAt).
type annetteState struct {
	openedAt map[*game.Player]*game.GameObject
}

// cetoState is the Ceto slice state (Ceto.Hunter.js): Ceto
// keeps no module state; the struct holds the resolved-id
// cache used by the handlers.
type cetoState struct{}

// crabState is the Crabs slice state (Crabs.Hunter.js bases /
// active / rendered). active is keyed by the trap object's
// id; each run keeps its state map so process/cleanup can
// reset the trap.
type crabState struct {
	bases    map[int]*cache.LocType
	active   map[int]*crabRun
	rendered map[*game.Player]map[int]int
}

// driftNetState is the DriftNets slice state (DriftNets.Hunter.js
// bases / sessions / chasing).
type driftNetState struct {
	bases    map[int]int
	sessions map[*game.Player]*driftSession
	chasing  map[*game.NPC]*driftChase
}

// herbiboarState is the Herbiboar slice state (Herbiboar.Hunter.js
// hunts).
type herbiboarState struct {
	hunts map[*game.Player]*herbHunt
}

// rumourState is the Rumours slice state (Rumours.Hunter.js
// pendingSacks).
type rumourState struct {
	pendingSacks map[*game.Player]map[int][]itemAmount
}

func newShared(tables *Tables) *shared {
	return &shared{
		tables:         tables,
		players:        map[*game.Player]bool{},
		actions:        map[*game.Player]*hunterAction{},
		reserved:       map[*game.NPC]bool{},
		hidden:         map[*game.NPC]*hiddenState{},
		trapState:      &trapState{},
		pitfallState:   &pitfallState{},
		rabbitState:    &rabbitState{},
		broavState:     &broavState{},
		dungeonState:   &dungeonState{},
		catchingState:  &catchingState{},
		implingState:   &implingState{},
		magicBoxState:  &magicBoxState{},
		trackingState:  &trackingState{},
		birdhouseState: &birdhouseState{},
		aerialState:    &aerialState{},
		annetteState:   &annetteState{},
		cetoState:      &cetoState{},
		crabState:      &crabState{},
		driftNetState:  &driftNetState{},
		herbiboarState: &herbiboarState{},
		rumourState:    &rumourState{},
		nowFunc:        time.Now,
	}
}

// plugin is the package singleton, initialized at package load
// so the Set* installers work before hub Load.
var plugin = newShared(nil)

func init() {
	plugins.Register(Plugin)
}

// Plugin is the registered Hunter plugin value.
var Plugin = plugin.plugin()

func (s *shared) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Hunter",
		Description: "Hunter: traps, pitfalls, rabbits, broavs, the falconry dungeon, catching, implings, magic boxes, tracking, birdhouses, aerial fishing, crabs, drift nets, herbiboar and rumours.",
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
// from installHunterTables).
func SetTables(t *Tables) {
	if plugin != nil {
		plugin.tables = t
	}
}

// SetMembersWorld installs the members-world flag on the
// package plugin (the Firemaking SetMembersWorld precedent).
func SetMembersWorld(members bool) { plugin.members = members }

// SetWorldSeams installs the world seams on the package plugin
// (the Slayer SetWilderness / SetNpcSlayerLevel precedent).
// All of them may be nil: the handlers degrade.
func SetWorldSeams(tasks *game.TaskManager, cycle func() int64, players func() []*game.Player, npcs func() []*game.NPC) {
	if plugin == nil {
		return
	}
	plugin.tasks = tasks
	plugin.cycleFunc = cycle
	plugin.playersFunc = players
	plugin.npcsFunc = npcs
}

// SetRegisterGroundItem installs the ground-item register seam
// (the agility SetRegisterGroundItem precedent in
// cmd/server/server.go).
func SetRegisterGroundItem(fn func(item *game.ItemOnGround)) {
	if plugin != nil {
		plugin.registerGroundItem = fn
	}
}

// SetDeregisterGroundItem installs the ground-item deregister
// seam (the prayer SetDeregisterGroundItem precedent in
// cmd/server/server.go).
func SetDeregisterGroundItem(fn func(item *game.ItemOnGround)) {
	if plugin != nil {
		plugin.deregisterGroundItem = fn
	}
}

// SetObjectSeams installs the object registry seams
// (GameObjectRegistry.Register / Deregister with playerUpdate).
func SetObjectSeams(add, remove func(obj *game.GameObject, playerUpdate bool)) {
	if plugin != nil {
		plugin.addObject = add
		plugin.deregisterObject = remove
	}
}

// SetNpcSpawnSeams installs the runtime NPC add/remove seams
// (world.QueueAddNPC / QueueRemoveNPC).
func SetNpcSpawnSeams(add, remove func(*game.NPC)) {
	if plugin != nil {
		plugin.addNPC = add
		plugin.removeNPC = remove
	}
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

// cycle returns the world process cycle, or the Hunter tick
// when no cycle seam is installed.
func (s *shared) cycle() int64 {
	if s == nil {
		return 0
	}
	if s.cycleFunc != nil {
		return s.cycleFunc()
	}
	return s.tick
}

// memberOK reports whether the world is a members world (the
// entry plugin is members: true, as TS).
func (s *shared) memberOK() bool {
	return s != nil && s.members
}

// tablesOK reports whether the tables are installed; handlers
// fail closed without them.
func (s *shared) tablesOK() bool {
	return s != nil && s.tables != nil
}

// register wires every hook (Runtime.Hunter.js register —
// attach-only, one line per hook, wired to named functions).
// The per-slice registrars are implemented in the slice files.
func (s *shared) register() {
	api := s.api
	if api == nil {
		return
	}
	api.PersistAttribute(birdhouseAttribute, map[string]any{})
	api.PersistAttribute(crabAttribute, map[string]any{})
	api.PersistAttribute(driftNetAttribute, map[string]any{"nets": map[string]any{}, "stored": 0, "until": 0})
	api.PersistAttribute(rumourAttribute)
	api.PersistAttribute(trackingChargesAttribute)
	api.PersistAttribute(aerialFeedAttribute)
	api.PersistAttribute(herbiboarCountAttribute)
	api.PersistAttribute(matthiasAttribute, false)
	api.PersistAttribute(implingTotalsAttribute, map[string]any{})
	// Quest stages the Hunter slices read (the runecrafting
	// PersistAttribute precedent): without registration
	// applySaveAttributes drops a seeded stage at login, so
	// box traps stay locked (Eagles' Peak) and the herbiboar
	// hunt never starts (Bone Voyage) — found live in Phase
	// 61 (the box-trap lay refused with the Eagles' Peak
	// message despite a seeded stage 6).
	api.PersistAttribute("quest.eagles_peak.stage", 0)
	api.PersistAttribute("quest.bone_voyage.stage", 0)
	s.registerRuntime(api)
	s.registerTraps(api)
	s.registerPitfalls(api)
	s.registerRabbits(api)
	s.registerBroavs(api)
	s.registerDungeon(api)
	s.registerCatching(api)
	s.registerImplings(api)
	s.registerMagicBoxes(api)
	s.registerMatthias(api)
	s.registerTracking(api)
	s.registerBirdhouses(api)
	s.registerAerial(api)
	s.registerAnnette(api)
	s.registerCeto(api)
	s.registerCrabs(api)
	s.registerDriftNets(api)
	s.registerHerbiboar(api)
	s.registerRumours(api)
	s.registerScoreboard244(api)
}

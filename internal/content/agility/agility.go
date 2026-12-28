package agility

import (
	"math/rand"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Agility is the Go port of the upstream Agility entry plugin
// (Agility.plugin.js, 852 lines, members: true) and its units:
// Constants (55), ObstacleRunner (474), Steps (84), courses/ (21
// files, 3,505 lines), shortcuts/ (12 files, 1,316 lines), plus
// data/agility-shortcuts.json (142,580 bytes, 322 entries).
// See PHASE58_PLAN.md for the scope boundary: the full
// ObstacleRunner lands here; AgilityDispenser, the Brimhaven Arena,
// Hallowed Sepulchre, and the Werewolf/Colossal-Wyrm area plugins
// do NOT.
//
// Tables are transcribed into Go source with round-trip tests (the
// Phase 33 precedent) — agility-shortcuts.json and the course
// definitions are NEVER copied into the repo as assets.
//
// Handlers degrade to a no-op while the tables are uninstalled
// (NoCache mode), the same no-definitions degradation as the
// rest of the server.

// randIntn is the live random source (Math.random in TS); tests
// replace it with a seeded function.
var randIntn = rand.Intn

// mathRandFloat64 is the live float random source; tests replace it.
var mathRandFloat64 = rand.Float64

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
	// nowFunc answers the wall clock (mark cooldowns are
	// whole-clock-minute based); nil means time.Now.
	nowFunc func() time.Time
	// runs is the running obstacle per player (the runner's busy
	// lock, ObstacleRunner.Agility.js:91-93: the
	// "agility.obstacle" attribute is set while a run plays).
	runs map[*game.Player]*obstacleRun
	// crossingUntil is the holdAgilityCrossing window per player
	// (attr agility:crossing-until, world cycles).
	crossingUntil map[*game.Player]int64
	// lastTile is the tile each player last stepped onto
	// (Agility.plugin.js stepOntoTile: an attempt fires only
	// on a NEW tile).
	lastTile map[*game.Player]game.Location
	// logoutCompletions marks players whose in-progress
	// obstacle is being fast-forwarded by a logout
	// (Agility.plugin.js finishObstacleOnLogout: the Yanille
	// grapple check must not fire for a logout completion).
	logoutCompletions map[*game.Player]bool
	// marks is the course marks spawned for each player
	// (Agility.plugin.js spawnedMarks: the manager has no
	// owned-by query in Go, so the package tracks what it
	// spawned; logout pauses their aging, login resumes it).
	marks map[*game.Player][]*game.ItemOnGround
}

func newShared() *shared {
	return &shared{
		runs:              map[*game.Player]*obstacleRun{},
		crossingUntil:     map[*game.Player]int64{},
		lastTile:          map[*game.Player]game.Location{},
		logoutCompletions: map[*game.Player]bool{},
		marks:             map[*game.Player][]*game.ItemOnGround{},
	}
}

// registerGroundItem adds a ground stack to the world (the
// firemaking precedent: installed through
// SetRegisterGroundItem by cmd/server; nil means uninstalled
// and marks/items that overflow go nowhere).
var registerGroundItem func(item *game.ItemOnGround)

// SetRegisterGroundItem installs the ground-stack adder on the
// package plugin (the firemaking precedent).
func SetRegisterGroundItem(fn func(item *game.ItemOnGround)) {
	registerGroundItem = fn
}

// plugin is the package singleton, initialized at package load
// so the Set* installers work before hub Load
// (installAgilityTables runs before Load, as Firemaking's
// wiring comment explains).
var plugin = newShared()

func init() {
	plugins.Register(Plugin)
}

// Plugin is the registered Agility plugin value.
var Plugin = plugin.plugin()

func (s *shared) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Agility",
		Description: "Agility: rooftop/agility courses, obstacles, shortcuts, and marks of grace.",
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
// from installAgilityTables).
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
func SetWorldSeams(tasks *game.TaskManager, cycle func() int64) {
	if plugin == nil {
		return
	}
	plugin.tasks = tasks
	plugin.cycleFunc = cycle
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

// now returns the wall clock in Unix milliseconds.
func (s *shared) now() int64 {
	if s == nil || s.nowFunc == nil {
		return time.Now().UnixMilli()
	}
	return s.nowFunc().UnixMilli()
}

// register attaches the plugin: persist attributes first, then
// the hook registration (registerHooks, in hooks.go).
func (s *shared) register() {
	if s.api == nil {
		return
	}
	s.api.PersistAttribute(attrProgress, nil)
	s.api.PersistAttribute(attrLaps, nil)
	s.api.PersistAttribute(attrLapCounterOff, false)
	s.api.PersistAttribute(attrMarkCooldown, 0)
	s.api.PersistAttribute(attrPyramidTop, false)
	s.api.PersistAttribute(attrPrifddinasPortal, 0)
	s.api.PersistAttribute(attrEnergyCarry, 0)
	s.registerHooks()
}

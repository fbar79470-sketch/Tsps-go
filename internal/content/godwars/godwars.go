// Package godwars is the Go port of the GodWars plugin
// (server/plugins/bosses/GodWars.plugin.js + the godwars/
// units Common, Dungeon, Chambers, Crossings, Combat, Bandos,
// Armadyl, Saradomin, Zamorak, Keys, Rules and
// data/godwars.json; PHASE91_PLAN.md carries the census): the
// dungeon and its essence, the camp crossings, the generals'
// chambers (shared, or a private instance) and the generals'
// and bodyguards' fights. The WildernessGodWarsBoulder entry
// (areas/) is the second plugin value in this package.
//
// Nex is a separate upstream plugin (the Ancient Prison) and
// is NOT ported here; Zaros's essence row is, so a Nex port
// can credit it. Residuals (fail-closed, PHASE91_PLAN.md):
// NpcRivalries, Ironman mode and Combat Achievements are
// unported, so the rivalries emit is unheard, the ironman
// occupied-chamber refusal never fires and the ecumenical
// key rate stays 1/60; the Wilderness diary is unported, so
// the key limit stays 3.
package godwars

import (
	"math/rand/v2"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ChamberSpawn is one general/bodyguard spawn row, filtered
// from npc-spawns.json by the coordinator (Chambers
// loadChamberSpawns reads the file; Go reads the loaded
// definition store).
type ChamberSpawn struct {
	ID      int
	X, Y, Z int
}

// state is the per-registration state (TS module-level state
// across the godwars units).
type state struct {
	api   *plugins.Api
	emit  func(name string, payload any)
	tasks *game.TaskManager
	// randInt is Misc.randomInclusive, injectable in tests.
	randInt func(min, max int) int
	// nowMs is Date.now, injectable in tests.
	nowMs func() int64
	// cycleFn overrides Core.Cycle in tests.
	cycleFn func() int64
	// npcsFn is World.getNpcs (chamber reset scan), installed
	// by the coordinator through SetWorldSeams.
	npcsFn func() []*game.NPC
	// playersFn is World.getPlayers (room-wide attacks).
	playersFn func() []*game.Player
	// spawns is faction key -> chamber spawn rows.
	spawns map[string][]ChamberSpawn

	// occupants is faction key -> players in its shared chamber.
	occupants map[string]map[*game.Player]bool
	// instances is player -> their private chamber.
	instances map[*game.Player]*chamberInstance
	// chamberNPCs marks private-instance NPCs for respawn.
	chamberNPCs map[*game.NPC]*chamberMark
	// serial numbers private chambers (unique keys upstream).
	serial int
	// lastBoulderMove is the wilderness boulder's per-player
	// last-move cycle (one move a tick).
	lastBoulderMove map[*game.Player]int64
	// altarTeleporting is players between an altar
	// Teleport's cast and its end (one at a time).
	altarTeleporting map[*game.Player]bool
}

func newState() *state {
	return &state{
		randInt: func(min, max int) int {
			return min + rand.IntN(max-min+1)
		},
		nowMs:            func() int64 { return time.Now().UnixMilli() },
		occupants:        map[string]map[*game.Player]bool{},
		instances:        map[*game.Player]*chamberInstance{},
		chamberNPCs:      map[*game.NPC]*chamberMark{},
		lastBoulderMove:  map[*game.Player]int64{},
		altarTeleporting: map[*game.Player]bool{},
	}
}

var shared = newState()

// SetChamberSpawns installs the npc-spawns.json rows the
// private chambers spawn from (general/bodyguard rows inside
// each room box are kept, in file order). The coordinator
// calls it after the definition load; nil clears.
func SetChamberSpawns(rows []ChamberSpawn) {
	shared.spawns = map[string][]ChamberSpawn{}
	for _, f := range factions {
		ids := map[int]bool{f.general: true}
		for _, id := range f.bodyguards {
			ids[id] = true
		}
		for _, row := range rows {
			if ids[row.ID] && f.room.contains(game.Location{X: row.X, Y: row.Y, Z: row.Z}) {
				shared.spawns[f.key] = append(shared.spawns[f.key], row)
			}
		}
	}
}

// SetWorldSeams installs the world NPC list the shared-chamber
// reset scans (World.getNpcs).
func SetWorldSeams(npcs func() []*game.NPC, players func() []*game.Player) {
	shared.npcsFn = npcs
	shared.playersFn = players
}

func init() {
	plugins.Register(Plugin)
	plugins.Register(BoulderPlugin)
}

// Plugin is the registered GodWars plugin value.
var Plugin = shared.plugin()

// BoulderPlugin is the registered WildernessGodWarsBoulder
// plugin value.
var BoulderPlugin = shared.boulderPlugin()

func (s *state) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "GodWars",
		Description: "God Wars Dungeon: the dungeon and its essence, camp crossings, the generals' shared or private chambers, and the generals' and bodyguards' fights.",
		Members:     true,
		Register: func(api *plugins.Api) {
			s.api = api
			s.emit = api.EmitCustomEvent
			s.attachDungeon(api)
			s.attachChambers(api)
			s.attachCrossings(api)
			s.attachBandos(api)
			s.attachArmadyl(api)
			s.attachSaradomin(api)
			s.attachZamorak(api)
			s.attachKeys(api)
			registerScoreboard239(api)
		},
	}
}

// emitEvent emits a custom event through the state's seam.
func (s *state) emitEvent(name string, payload any) {
	if s == nil {
		return
	}
	if s.emit != nil {
		s.emit(name, payload)
		return
	}
	if s.api != nil {
		s.api.EmitCustomEvent(name, payload)
	}
}

// taskManager is the installed TaskManager (Api.GetTaskManager,
// else the test fallback).
func (s *state) taskManager() *game.TaskManager {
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

// cycle is the current process cycle, 0 with no source.
func (s *state) cycle() int64 {
	if s == nil {
		return 0
	}
	if s.cycleFn != nil {
		return s.cycleFn()
	}
	if s.api != nil && s.api.Core() != nil {
		return s.api.Core().Cycle()
	}
	return 0
}

// later is Common.later: a one-shot task after ticks, owned
// by owner (nil unowned). With no TaskManager installed the
// action never runs (fail closed).
func (s *state) later(owner *game.Player, ticks int, action func()) {
	tm := s.taskManager()
	if tm == nil || action == nil {
		return
	}
	task := game.NewTask(ticks, func(int64) bool { action(); return true })
	if owner != nil {
		task.Key = owner
	}
	task.Name = "godwars:later"
	tm.Schedule(task)
}

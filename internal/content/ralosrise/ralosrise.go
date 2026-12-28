// Prayer training at Ralos' Rise and the Teomat
// (RalosRise.plugin.js, 577 lines with its three units, at
// upstream commit bfd81e3): blessing bones and wine at the
// exposed altar (ExposedAltar.RalosRise.js), breaking
// blessed bones into shards with a chisel
// (BlessedBones.RalosRise.js), and sacrificing the shards
// at the libation bowl (LibationBowl.RalosRise.js). Data:
// plugins/skills/data/ralos-rise.json and the blessed rows
// of data/bones.json (tables.go).
//
// THE LOOP SHAPE: the prayer/smithing precedent — per-player
// sessions maps plus ONE global 1-tick TaskManager task
// (ensureTask / processTick) advancing both loops. Each
// session carries an elapsed-tick counter exactly as the TS
// Task classes do (++tick % interval): the counter freezes
// while the level-up pop-up holds the session, and the
// interval is read once at loop start through
// skillactions.ActionInterval. Walk-stop is the SetSkill
// session Cancel (movement stops the player's skill action)
// plus the stillStanding movement guard in processTick.
//
// RESIDUALS (recorded, not silent):
//   - (a) No SkillLevelUp emitter exists in Go, so the
//     level-up pop-up never pauses a loop yet: both pause
//     handlers are registered anyway, exactly as TS
//     registers pauseBreaking/pauseSacrificing, so they
//     start working the moment the emitter lands.
//   - (b) Soul-shard XP truncates to whole XP per action
//     (count*55/10): TS keeps the fraction (one soul shard
//     is 5.5 XP there, 5 here) — the Go-wide
//     XP-integer-truncation class.
//   - (c) Sunfire wine has no Go producer yet (a
//     pre-existing gap outside this plugin): the sunfire
//     paths are unit-tested, live-unreachable until wine
//     making lands.
package ralosrise

import (
	"math/rand/v2"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/plugins/skillactions"
)

// ralos is the plugin's per-registration state: the TS
// module-level state (api, the two sessions WeakMaps, the
// lastBreak/lastSacrifice stamps) as struct fields, per
// the Phase 21 race fix. One instance serves the
// registered Plugin value; tests build their own with
// newRalos.
type ralos struct {
	api  *plugins.Api
	emit func(name string, payload any)
	// tables carries the loaded rows. Nil until the
	// coordinator installs them (SetTables, before hub
	// Load — the prayer wiring precedent); a nil table
	// makes every handler degrade to a no-op (object and
	// item handlers fall through), and no breakable-name
	// hooks register.
	tables *Tables
	// tasks is the directly-set TaskManager override (unit
	// tests set it); production leaves it nil and resolves
	// through the api instead — a Register-time capture
	// would read nil, because the TaskManager installs
	// after Load.
	tasks *game.TaskManager
	// breakSessions maps each breaking player to their
	// active break-down loop (the TS BlessedBones sessions
	// WeakMap). The global 1-tick task advances them all.
	breakSessions map[*game.Player]*breakSession
	// bowlSessions maps each sacrificing player to their
	// active bowl loop (the TS LibationBowl sessions
	// WeakMap).
	bowlSessions map[*game.Player]*bowlSession
	// lastBreak stamps the world cycle of each player's
	// last break-down: one a tick (TS lastBreak WeakMap).
	lastBreak map[*game.Player]int64
	// lastSacrifice stamps the world cycle of each
	// player's last sacrifice: one a tick (TS lastSacrifice
	// WeakMap).
	lastSacrifice map[*game.Player]int64
	// taskScheduled guards ensureTask: the 1-tick global
	// task schedules once, on the first loop.
	taskScheduled bool
	// cycleFunc is the unit-test world-cycle override;
	// production leaves it nil and reads Api.Core().Cycle()
	// (the cooking precedent).
	cycleFunc func() int64
	// randFloat is the injectable Zealot's roll source
	// (TS Math.random); production leaves it nil and rolls
	// math/rand/v2.
	randFloat func() float64
}

// newRalos builds a ralos instance.
func newRalos() *ralos {
	return &ralos{
		breakSessions: make(map[*game.Player]*breakSession),
		bowlSessions:  make(map[*game.Player]*bowlSession),
		lastBreak:     make(map[*game.Player]int64),
		lastSacrifice: make(map[*game.Player]int64),
	}
}

// shared is the instance behind Plugin; SetTables operates
// on it.
var shared = newRalos()

func init() {
	plugins.Register(Plugin)
}

// SetTables installs the loaded tables for the registered
// Plugin value (TS: the data files, resolved at load).
// cmd/server calls it before hub Load; it defaults to nil.
func SetTables(t *Tables) { shared.tables = t }

// TablesInstalled returns the installed tables for the
// registered Plugin value (for tests).
func TablesInstalled() *Tables { return shared.tables }

// Plugin is the registered RalosRise plugin value.
var Plugin = shared.plugin()

func (r *ralos) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "RalosRise",
		Description: "Prayer training at Ralos' Rise: blessing bones and wine at the altar, breaking blessed bones into shards and the libation bowl.",
		Members:     true,
		Register: func(api *plugins.Api) {
			r.api = api
			r.emit = api.EmitCustomEvent
			r.register(api)
		},
	}
}

// register wires the hooks (RalosRise.plugin.js register:
// Common.init plus the three units' attach): the bowl's
// persisted attributes, the altar and bowl object actions,
// the breakable-name item hooks, the soul-shard
// item-on-object, the login resend, the level-up pauses,
// and the loop stops. Attach-only, per the TS register
// shape.
func (r *ralos) register(api *plugins.Api) {
	api.PersistAttribute(ChargeAttribute, 0)
	api.PersistAttribute(WineTypeAttribute, 0)
	api.OnObjectInteractionNamed("Exposed altar", map[string]plugins.ObjectInteractionHandler{
		"Bless": r.bless,
	})
	api.OnObjectInteractionNamed("Libation bowl", map[string]plugins.ObjectInteractionHandler{
		"Fill":      r.fill,
		"Sacrifice": r.sacrificeOption,
		"Check":     r.check,
	})
	// The breakable hooks register per cache display name
	// (BlessedBones attach): with no tables installed there
	// are no names, and the hooks stay unregistered (the
	// no-definitions degradation).
	if r.tables != nil {
		for _, name := range r.tables.BreakableNames {
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
				"Break-down": r.breakDown,
			}, nil)
			api.OnItemOnItemNamed("Chisel", name, r.chiselOnBone, nil)
		}
	}
	noted := false
	api.OnItemOnObject(r.useOnBowl, &plugins.ItemUseFilter{Noted: &noted})
	api.OnPlayerLogin(r.login)
	api.OnCustomEvent(skillactions.LevelUpPopupOpenedEventName, r.pauseBreaking)
	api.OnCustomEvent(skillactions.LevelUpPopupOpenedEventName, r.pauseSacrificing)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			r.stopLoops(event.Player)
		}
	})
	api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
		if event != nil {
			r.stopLoops(event.Player)
		}
	})
	api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
		if event != nil {
			r.stopLoops(event.Player)
		}
	})
}

// stopLoops ends both of a player's loops (the TS tasks are
// keyed to the player and end with them).
func (r *ralos) stopLoops(player *game.Player) {
	r.stopBreaking(player)
	r.stopSacrificing(player)
}

// ---- small helpers ----

// emitEvent emits a custom event through the captured emit
// func; a nil emit (before Register) drops the emit, which
// is the no-hooks default for every query (the mining
// precedent).
func (r *ralos) emitEvent(name string, payload any) {
	if r == nil || r.emit == nil {
		return
	}
	r.emit(name, payload)
}

// currentCycle reads the world process cycle (TS
// World.getProcessCycle): the test override when set, else
// Api.Core().Cycle().
func (r *ralos) currentCycle() int64 {
	if r == nil {
		return 0
	}
	if r.cycleFunc != nil {
		return r.cycleFunc()
	}
	if r.api != nil {
		if core := r.api.Core(); core != nil {
			return core.Cycle()
		}
	}
	return 0
}

// roll draws one Zealot's roll in [0, 1) (TS Math.random).
func (r *ralos) roll() float64 {
	if r != nil && r.randFloat != nil {
		return r.randFloat()
	}
	return rand.Float64()
}

// taskManager resolves the world's TaskManager lazily: the
// hub installs it after plugin Load (nil until installed,
// per the hub contract), so a Register-time capture reads
// nil in production. The live Api value wins when present;
// the directly-set tasks field is the unit-test override.
func (r *ralos) taskManager() *game.TaskManager {
	if r == nil {
		return nil
	}
	if r.api != nil {
		if tm := r.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return r.tasks
}

// ensureTask schedules the 1-tick global RalosRiseTask
// once, on the lazily-resolved TaskManager. Idempotent. A
// nil TaskManager schedules nothing and retries on the
// next call (the prayer ensureTask shape).
func (r *ralos) ensureTask() {
	if r.taskScheduled {
		return
	}
	tm := r.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		r.processTick(cycle)
		return false
	})
	task.Name = "RalosRiseTask"
	tm.Schedule(task)
	r.taskScheduled = true
}

// processTick runs one tick of the global RalosRiseTask:
// every loop session is advanced; a session that ends (or
// whose player is gone, dead, or walked off) is stopped.
func (r *ralos) processTick(cycle int64) {
	for player, sess := range r.breakSessions {
		if sess == nil || !stillStanding(player, sess.startLocation) {
			r.stopBreaking(player)
			continue
		}
		if sess.levelUpPaused {
			continue
		}
		sess.elapsed++
		if sess.elapsed%sess.interval != 0 {
			continue
		}
		if !r.breakOne(player, sess.itemID) {
			r.stopBreaking(player)
		}
	}
	for player, sess := range r.bowlSessions {
		if sess == nil || !stillStanding(player, sess.startLocation) {
			r.stopSacrificing(player)
			continue
		}
		if sess.levelUpPaused {
			continue
		}
		sess.elapsed++
		if sess.elapsed%sess.interval != 0 {
			continue
		}
		if !r.offer(player, sess.kind) {
			r.stopSacrificing(player)
		}
	}
}

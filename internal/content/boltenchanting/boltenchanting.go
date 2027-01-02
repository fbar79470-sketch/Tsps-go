// Package boltenchanting is the Go port of BoltEnchanting
// (BoltEnchanting.plugin.js, 13 lines, plus
// boltenchanting/Cast.BoltEnchanting.js, 172 lines, at
// upstream commit bfd81e3): the Enchant Crossbow Bolt
// spellbook entry ("Crossbow Bolt Enchantments") that turns
// gem-tipped bolts into enchanted bolts, ten per cast, up
// to ten sets from one menu choice. Data:
// data/bolt-enchanting.json, transcribed in data.go.
//
// THE LOOP SHAPE: the enchantjewellery precedent — a
// per-player sessions map plus ONE global 1-tick TaskManager
// task (ensureTask / processTick). The first set casts on
// choosing, the second 2 ticks later and the rest every 3
// ticks (Cast.BoltEnchanting.js:24-25, 111-130). The TS
// task checks only registration and hitpoints, so the loop
// does not stop on movement or an open interface here
// either (unlike Charge Orbs, whose TS task checks both).
//
// THE CAST PATH: TS builds one BoltSpell (a core.Spell
// subclass) per gem and pays through Spell.canCast. Go has
// no registered utility spell for these rows, so cast.go
// restates Spell.canCast locally (the lunar/arceuus
// precedent): level, the onSpellDisabled gate, the
// spellbook, rune bypass + "magic:spell-cost", the rune
// source, "magic:rune-saving", endSpellbookSwap and
// "magic:cast-committed". Bolt spells use no shared cast
// delay and no per-spell cooldown (the base Spell's
// usesSharedCastDelay is false; BoltSpell sets neither).
//
// RESIDUALS (recorded, not silent):
//   - (a) XP truncates to int at the grant site (17.5 -> 17,
//     29.5 -> 29): the Go-wide XP-integer-truncation class.
//   - (b) The members gate is enforced directly
//     (SetMembersWorld, the enchantjewellery precedent):
//     no FreeToPlay onSpellDisabled answerer exists in Go
//     yet, so the package sends FreeToPlay's line itself.
package boltenchanting

import (
	"sync/atomic"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// boltSession is one player's running enchant
// (Cast.BoltEnchanting.js startEnchanting's Task, retained
// in the running WeakMap): the recipe, the sets still to
// cast after the next one, and the world cycle of the next
// cast.
type boltSession struct {
	recipe     *boltRecipe
	remaining  int
	nextCastAt int64
}

// bolter is the plugin's per-registration state: the TS
// module-level state (api, the running WeakMap) as struct
// fields, per the Phase 21 race fix. One instance serves
// the registered Plugin value; tests build their own with
// newBolter.
type bolter struct {
	api  *plugins.Api
	emit func(name string, payload any)
	// tasks is the directly-set TaskManager override (unit
	// tests set it); production leaves it nil and resolves
	// through the api instead — a Register-time capture
	// would read nil, because the TaskManager installs
	// after Load.
	tasks *game.TaskManager
	// membersWorld defaults true: the TS no-world fixture
	// path allows everything, and the dev world is a
	// members world. cmd/server installs the real flag
	// through SetMembersWorld before hub Load.
	membersWorld bool
	// sessions maps each enchanting player to their active
	// set loop (the TS running WeakMap). The global 1-tick
	// task advances them all.
	sessions map[*game.Player]*boltSession
	// taskScheduled guards ensureTask: the 1-tick global
	// task schedules once, on the first startEnchanting.
	taskScheduled bool
	// cycleFunc is the unit-test world-cycle override;
	// production leaves it nil and reads Api.Core().Cycle()
	// (the ralosrise precedent).
	cycleFunc func() int64
	// lastCycle is the world cycle of the last processTick,
	// the now() fallback before the Api clock is wired.
	lastCycle atomic.Int64
}

// newBolter builds a bolter instance.
func newBolter() *bolter {
	return &bolter{
		membersWorld: true,
		sessions:     make(map[*game.Player]*boltSession),
	}
}

// shared is the instance behind Plugin; SetMembersWorld
// operates on it.
var shared = newBolter()

func init() {
	plugins.Register(Plugin)
}

// SetMembersWorld installs the members-world flag for the
// registered Plugin value (TS: WorldDefinition.
// isMembersWorld()). cmd/server calls it before hub Load
// with the world definition's flag; it defaults true.
func SetMembersWorld(members bool) { shared.membersWorld = members }

// MembersWorld reports the installed members-world flag
// (the shared instance's view, for tests).
func MembersWorld() bool { return shared.membersWorld }

// Plugin is the registered BoltEnchanting plugin value
// (BoltEnchanting.plugin.js: name, description, members).
var Plugin = shared.plugin()

func (b *bolter) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "BoltEnchanting",
		Description: "The Enchant Crossbow Bolt spell, which enchants gem bolts ten at a time from the spellbook.",
		Members:     true,
		Register: func(api *plugins.Api) {
			b.api = api
			b.emit = api.EmitCustomEvent
			b.register(api)
		},
	}
}

// register wires the hooks (BoltEnchanting.plugin.js
// register, via Cast.BoltEnchanting.js attach): the
// onSpellCast family, the startup task, and the loop
// stops. Attach-only, per the TS register shape.
func (b *bolter) register(api *plugins.Api) {
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { b.ensureTask() })
	api.OnSpellCast(b.castBoltEnchantments)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			b.stopEnchanting(event.Player)
		}
	})
	api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
		if event != nil {
			b.stopEnchanting(event.Player)
		}
	})
	api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
		if event != nil {
			b.stopEnchanting(event.Player)
		}
	})
	b.registerBoltScoreboard248(api)
}

// ---- small helpers ----

// emitEvent emits a custom event through the captured emit
// func; a nil emit (before Register) drops the emit, which
// is the no-hooks default for every query (the mining
// precedent).
func (b *bolter) emitEvent(name string, payload any) {
	if b == nil || b.emit == nil {
		return
	}
	b.emit(name, payload)
}

// now is the cast-time clock: the test override when set,
// else Api.Core().Cycle(), else the last processTick's
// cycle.
func (b *bolter) now() int64 {
	if b == nil {
		return 0
	}
	if b.cycleFunc != nil {
		return b.cycleFunc()
	}
	if b.api != nil {
		if core := b.api.Core(); core != nil {
			if cycle := core.Cycle(); cycle != 0 {
				return cycle
			}
		}
	}
	return b.lastCycle.Load()
}

// taskManager resolves the world's TaskManager lazily: the
// hub installs it after plugin Load (nil until installed,
// per the hub contract), so a Register-time capture reads
// nil in production. The live Api value wins when present;
// the directly-set tasks field is the unit-test override.
func (b *bolter) taskManager() *game.TaskManager {
	if b == nil {
		return nil
	}
	if b.api != nil {
		if tm := b.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return b.tasks
}

// ensureTask schedules the 1-tick global BoltEnchantingTask
// once, on the lazily-resolved TaskManager. Idempotent. A
// nil TaskManager schedules nothing and retries on the
// next call (the enchantjewellery ensureTask shape).
func (b *bolter) ensureTask() {
	if b.taskScheduled {
		return
	}
	tm := b.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		b.processTick(cycle)
		return false
	})
	task.Name = "BoltEnchantingTask"
	tm.Schedule(task)
	b.taskScheduled = true
}

// stopEnchanting ends a player's set loop
// (Cast.BoltEnchanting.js stopEnchanting). A player with
// no session is a no-op.
func (b *bolter) stopEnchanting(player *game.Player) {
	if player == nil {
		return
	}
	delete(b.sessions, player)
}

// sessionFor returns the player's active set session, or
// nil (tests assert on loop state).
func (b *bolter) sessionFor(player *game.Player) *boltSession {
	if b == nil {
		return nil
	}
	return b.sessions[player]
}

// processTick runs one tick of the global
// BoltEnchantingTask: every session is advanced; a session
// whose player is gone or dead, whose cast fails, or
// whose sets run out is stopped (the TS task's execute,
// Cast.BoltEnchanting.js:120-126).
func (b *bolter) processTick(cycle int64) {
	b.lastCycle.Store(cycle)
	for player, sess := range b.sessions {
		if player == nil || !player.IsRegistered() || player.Skills() == nil ||
			player.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
			b.stopEnchanting(player)
			continue
		}
		if cycle < sess.nextCastAt {
			continue
		}
		if !b.castOnce(player, sess.recipe) {
			b.stopEnchanting(player)
			continue
		}
		sess.remaining--
		if sess.remaining <= 0 {
			b.stopEnchanting(player)
			continue
		}
		sess.nextCastAt = cycle + castTicks
	}
}

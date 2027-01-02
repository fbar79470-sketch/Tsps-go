// Package craftingspells is the Go port of CraftingSpells
// (CraftingSpells.plugin.js, 14 lines, plus
// craftingspells/Data.CraftingSpells.js (20),
// ChargeOrbs.CraftingSpells.js (118) and
// Lunar.CraftingSpells.js (194), at upstream commit
// bfd81e3): spells that make Crafting materials — Charge
// Water/Earth/Fire/Air Orb on the four obelisks, and the
// Lunar Spin Flax, Tan Leather and Superglass Make. Data:
// data/crafting-spells.json, transcribed in chargeorbs.go
// and lunar.go. (The other Lunar crafting-flavoured
// spells — String Jewellery, Plank Make, Bake Pie,
// Humidify — are LunarSpells.ts core spells, already
// ported in internal/content/lunar; they are not part of
// this plugin upstream and are not duplicated here.)
//
// THE LOOP SHAPES: the enchantjewellery precedent —
// per-player session maps plus ONE global 1-tick
// TaskManager task (ensureTask / processTick). Charge
// Orbs repeats every 6 ticks while the player stays put
// with no interface open (ChargeOrbs.CraftingSpells.js:
// 69-93); a Lunar cast clicked during its cast cooldown
// (Spin Flax 5 ticks, Tan Leather 3) queues and casts
// when the cooldown ends (Lunar.CraftingSpells.js:
// 160-191).
//
// THE CAST PATH: TS builds ChargeOrbSpell /
// LunarCraftingSpell (core.Spell subclasses) and pays
// through Spell.canCast, including the Lunar spells'
// getCastCooldown attributes. Go registers no utility
// spell for these rows, so cast.go restates Spell.canCast
// locally (the lunar/arceuus precedent), cooldown stamps
// included.
//
// DEVIATIONS AND RESIDUALS (recorded, not silent):
//   - (a) "magic:spell-batch" has NO Go consumer (grep
//     over internal/, 2026-12-06): convert emits the
//     request exactly as TS does and reads the batch back,
//     so an unanswered emit leaves the table batch — the
//     batches are implemented directly in the handler,
//     with the seam preserved for a future answerer (the
//     enchantjewellery "magic:enchant-pieces" shape).
//   - (b) "diary:is-complete" has no Go answerer, so Tan
//     Leather's hard Fremennik Diary gate fails closed,
//     exactly as TS gates on the unanswered query.
//   - (c) The members gate is enforced directly
//     (SetMembersWorld, the enchantjewellery precedent):
//     no FreeToPlay onSpellDisabled answerer exists in Go
//     yet.
//   - (d) Superglass Make's overflow glass drops through
//     game.Hooks.DropGroundItem (the thieving forceAdd
//     precedent): Go's container has no forceAdd; a nil
//     hook drops the overflow silently.
//   - (e) Spell and obelisk resolution on the
//     onSpellOnObject event reads the cache through the
//     installed Tables (LoadFromCache / SetTables, the
//     farming precedent). With no tables installed the
//     handler falls back to the transcribed spell widget
//     ids and obelisk loc ids, so the plugin still casts;
//     the coordinator should install the tables so name
//     resolution matches TS exactly.
package craftingspells

import (
	"math/rand/v2"
	"sync/atomic"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// chargeSession is one player's running orb charging
// (ChargeOrbs.CraftingSpells.js ChargingTask, retained on
// the "crafting-spells:charging" attribute): the spell,
// the world cycle of the next cast, and the tile the loop
// started on.
type chargeSession struct {
	spell         *craftSpell
	nextCastAt    int64
	startLocation game.Location
}

// queuedCast is one player's waiting Lunar cast
// (Lunar.CraftingSpells.js queuedCasts): the spell and the
// world cycle it casts on.
type queuedCast struct {
	spell  *craftSpell
	castAt int64
}

// crafter is the plugin's per-registration state: the TS
// module-level state (api, the charging attributes, the
// queuedCasts Map) as struct fields, per the Phase 21
// race fix. One instance serves the registered Plugin
// value; tests build their own with newCrafter.
type crafter struct {
	api  *plugins.Api
	emit func(name string, payload any)
	// tables carries the loaded cache resolution (spell
	// widgets, obelisk locs, the defs the event-time name
	// lookups read). Nil until the coordinator installs
	// them (SetTables, before hub Load); a nil table makes
	// resolution fall back to the transcribed ids.
	tables *Tables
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
	// charging maps each charging player to their active
	// orb loop. The global 1-tick task advances them all.
	charging map[*game.Player]*chargeSession
	// queued maps each player to their one waiting Lunar
	// cast (the TS queuedCasts Map).
	queued map[*game.Player]*queuedCast
	// taskScheduled guards ensureTask: the 1-tick global
	// task schedules once, on the first loop or queue.
	taskScheduled bool
	// cycleFunc is the unit-test world-cycle override;
	// production leaves it nil and reads Api.Core().Cycle()
	// (the ralosrise precedent).
	cycleFunc func() int64
	// lastCycle is the world cycle of the last processTick,
	// the now() fallback before the Api clock is wired.
	lastCycle atomic.Int64
	// randFloat is the injectable Superglass bonus-roll
	// source (TS Math.random); production leaves it nil
	// and rolls math/rand/v2.
	randFloat func() float64
}

// newCrafter builds a crafter instance.
func newCrafter() *crafter {
	return &crafter{
		membersWorld: true,
		charging:     make(map[*game.Player]*chargeSession),
		queued:       make(map[*game.Player]*queuedCast),
	}
}

// shared is the instance behind Plugin; SetTables and
// SetMembersWorld operate on it.
var shared = newCrafter()

func init() {
	plugins.Register(Plugin)
}

// SetTables installs the loaded tables for the registered
// Plugin value (TS: the data file and cache lookups,
// resolved at load). cmd/server calls it before hub Load;
// it defaults to nil.
func SetTables(t *Tables) { shared.tables = t }

// TablesInstalled returns the installed tables for the
// registered Plugin value (for tests).
func TablesInstalled() *Tables { return shared.tables }

// SetMembersWorld installs the members-world flag for the
// registered Plugin value (TS: WorldDefinition.
// isMembersWorld()). cmd/server calls it before hub Load
// with the world definition's flag; it defaults true.
func SetMembersWorld(members bool) { shared.membersWorld = members }

// MembersWorld reports the installed members-world flag
// (the shared instance's view, for tests).
func MembersWorld() bool { return shared.membersWorld }

// Plugin is the registered CraftingSpells plugin value
// (CraftingSpells.plugin.js: name, description, members).
var Plugin = shared.plugin()

func (c *crafter) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "CraftingSpells",
		Description: "Spells that make crafting materials: Lunar Spin Flax, Tan Leather and Superglass Make, and Charge Orb on the obelisks.",
		Members:     true,
		Register: func(api *plugins.Api) {
			c.api = api
			c.emit = api.EmitCustomEvent
			c.register(api)
		},
	}
}

// register wires the hooks (CraftingSpells.plugin.js
// register, via the Lunar and ChargeOrbs attach
// functions): the onSpellCast and onSpellOnObject
// families, the startup task, and the loop stops.
// Attach-only, per the TS register shape.
func (c *crafter) register(api *plugins.Api) {
	c.registerCraftScoreboard249(api)
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { c.ensureTask() })
	api.OnSpellCast(c.castLunarCraftingSpell)
	api.OnSpellOnObject(c.chargeOrb)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			c.stopAll(event.Player)
		}
	})
	api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
		if event != nil {
			c.stopAll(event.Player)
		}
	})
	api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
		if event != nil {
			c.stopAll(event.Player)
		}
	})
}

// stopAll ends a player's charging loop and drops any
// queued cast (the TS tasks are keyed to the player and
// end with them).
func (c *crafter) stopAll(player *game.Player) {
	c.stopCharging(player)
	if player != nil {
		delete(c.queued, player)
	}
}

// ---- small helpers ----

// emitEvent emits a custom event through the captured emit
// func; a nil emit (before Register) drops the emit, which
// is the no-hooks default for every query (the mining
// precedent).
func (c *crafter) emitEvent(name string, payload any) {
	if c == nil || c.emit == nil {
		return
	}
	c.emit(name, payload)
}

// now is the cast-time clock: the test override when set,
// else Api.Core().Cycle(), else the last processTick's
// cycle.
func (c *crafter) now() int64 {
	if c == nil {
		return 0
	}
	if c.cycleFunc != nil {
		return c.cycleFunc()
	}
	if c.api != nil {
		if core := c.api.Core(); core != nil {
			if cycle := core.Cycle(); cycle != 0 {
				return cycle
			}
		}
	}
	return c.lastCycle.Load()
}

// roll draws one Superglass bonus roll in [0, 1) (TS
// Math.random).
func (c *crafter) roll() float64 {
	if c != nil && c.randFloat != nil {
		return c.randFloat()
	}
	return rand.Float64()
}

// taskManager resolves the world's TaskManager lazily: the
// hub installs it after plugin Load (nil until installed,
// per the hub contract), so a Register-time capture reads
// nil in production. The live Api value wins when present;
// the directly-set tasks field is the unit-test override.
func (c *crafter) taskManager() *game.TaskManager {
	if c == nil {
		return nil
	}
	if c.api != nil {
		if tm := c.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return c.tasks
}

// ensureTask schedules the 1-tick global
// CraftingSpellsTask once, on the lazily-resolved
// TaskManager. Idempotent. A nil TaskManager schedules
// nothing and retries on the next call (the
// enchantjewellery ensureTask shape).
func (c *crafter) ensureTask() {
	if c.taskScheduled {
		return
	}
	tm := c.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		c.processTick(cycle)
		return false
	})
	task.Name = "CraftingSpellsTask"
	tm.Schedule(task)
	c.taskScheduled = true
}

// processTick runs one tick of the global
// CraftingSpellsTask: charging loops advance (the TS
// ChargingTask execute, ChargeOrbs.CraftingSpells.js:
// 77-84) and due queued casts fire (the TS queue task,
// Lunar.CraftingSpells.js:167-191).
func (c *crafter) processTick(cycle int64) {
	c.lastCycle.Store(cycle)
	for player, sess := range c.charging {
		if player == nil || !player.IsRegistered() || player.Skills() == nil ||
			player.Skills().CurrentLevel(game.SkillHitpoints) <= 0 ||
			player.GetInterfaceId() != -1 ||
			!player.Location().Equals(sess.startLocation) {
			c.stopCharging(player)
			continue
		}
		if cycle < sess.nextCastAt {
			continue
		}
		if !c.chargeOnce(player, sess.spell) {
			c.stopCharging(player)
			continue
		}
		sess.nextCastAt = cycle + chargeIntervalTicks
	}
	for player, queued := range c.queued {
		if cycle < queued.castAt {
			continue
		}
		delete(c.queued, player)
		c.castQueued(player, queued.spell)
	}
}

// playerAlive reports whether the player may still cast:
// registered with hitpoints above 0 (the TS tasks'
// isRegistered / getHitpoints checks).
func playerAlive(player *game.Player) bool {
	return player != nil && player.IsRegistered() && player.Skills() != nil &&
		player.Skills().CurrentLevel(game.SkillHitpoints) > 0
}

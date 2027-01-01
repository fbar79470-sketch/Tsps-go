// Package arceuus is the Go port of the Arceuus spellbook's
// self-cast spells (ArceuusSpells.ts SELF_SPELLS :170-254,
// ArceuusOfferings.ts, ArceuusUtilities.ts, and the A Kingdom
// Divided lock ArceuusQuestLock.plugin.js; Phase 63, Slice C),
// the nine Resurrect thrall self-casts (Slice D2, summoning
// through the engine's game.SummonThrall), and the
// reanimation item spells with the Reanimation plugin's
// Prayer XP reward and Zealot's robes (ArceuusItemSpells.ts,
// Reanimation.plugin.js; Slice D2, reanimation.go). The
// combat spells, teleports and the thrall system itself are
// engine work (internal/game combat_spells_arceuus.go,
// combat_spells_teleports.go, combat_thralls.go).
//
// The nineteen self-casts here: Ward of Arceuus, Mark of
// Darkness, Lesser/Greater Corruption (prime + the
// accurate-hit application), Demonic/Sinister Offering,
// Death Charge, Degrime, Shadow Veil, Vile Vigour, and the
// nine Resurrect thralls.
//
// THE LOOP SHAPE: the Lunar precedent — per-player timer
// sessions plus ONE global 1-tick TaskManager task
// (ensureTask / processTick). The Mark countdown, the
// corruption drains and the Death Charge expiry all pace on
// it; TS runs a Task per effect (ArceuusSpells.ts placeMark /
// startDeathCharge / applyCorruption), unkeyed to the player
// so a click does not cancel it — the sessions here are the
// same shape (token-guarded, never keyed to a click).
// Cast-time stamps read the last tick's cycle (a.now): at
// most one tick stale in production, where the task ticks
// every tick from server startup.
//
// RESIDUALS (recorded, not silent):
//   - (a) The A Kingdom Divided lock fails closed: no
//     quest:is-complete answers exist in Go, so every
//     non-open Arceuus spell refuses with the quest message
//     until a quest system answers (PHASE63_PLAN.md §1.6).
//     The "magic:spell-unlocked" lift is honoured when a
//     plugin answers it, and the world's
//     quests:equipment-requirements switch lifts the lock.
//   - (b) XP grants truncate to int at the call site (the
//     known integer-truncation gap): offerings sum their
//     tenths before one truncated grant (TS keeps the
//     fraction, e.g. one bones offering is 13.5 XP there,
//     13 here), and Degrime's half-XP truncates the same
//     way. Every Magic XP value in the table is whole.
//   - (c) Vile Vigour's Prayer cost rounds a partial percent
//     up to a whole point: TS stores fractional current
//     levels (SkillManager.setCurrentLevel keeps the float)
//     and spends e.g. 0.5 Prayer for the last half percent;
//     Go levels are ints, so the last partial percent costs
//     1 point. Whole-percent conversions are exact.
//   - (d) Death Charge's special-attack bar refresh has no
//     Go seam (CombatSpecial.updateBar is skipped in game,
//     combat.go): the energy itself is set, the bar redraws
//     on the next special-attack interface update.
//   - (e) The cast-committed context's tick reads a.now()
//     (last tick's cycle); the game-side context store is
//     not written, so nothing reads the paid-cast context
//     back (the Lunar residual (h) shape).
//   - (f) The "skills:level-boost" payload is this
//     package's own LevelBoostRequest (the fletching /
//     cooking / crafting / herblore shape, restated): no
//     answerer exists in Go yet, so Degrime's boost reads
//     0 until one lands.
package arceuus

import (
	"math/rand/v2"
	"sync/atomic"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- attribute keys (ArceuusSpells.ts:161-169, SELF_SPELLS) ----

// The mark/ward/shadow-veil expiry stamps live in game
// (game.ArceuusMarkUntilAttribute / ArceuusWardUntilAttribute
// / ArceuusShadowVeilUntilAttribute): the engine reads mark
// and ward (grasps, demonbanes, Ward reduction), Thieving
// reads shadow veil. The keys below are content-only.

// markTokenAttribute is ArceuusSpells.MARK_TOKEN
// ("arceuus:mark-token", ArceuusSpells.ts:169): the recast
// counter that retires the previous Mark countdown.
const markTokenAttribute = "arceuus:mark-token"

// corruptionAttribute is ArceuusSpells.CORRUPTION
// ("arceuus:corruption", ArceuusSpells.ts:166): the primed
// drain count (6 lesser, 12 greater), cleared on application.
const corruptionAttribute = "arceuus:corruption"

// corruptionMarkedAttribute is ArceuusSpells.
// CORRUPTION_MARKED ("arceuus:corruption-marked",
// ArceuusSpells.ts:167): whether the caster had Mark of
// Darkness at prime time (fixed at casting, Wiki).
const corruptionMarkedAttribute = "arceuus:corruption-marked"

// deathChargeUntilAttribute is ArceuusSpells.
// DEATH_CHARGE_UNTIL ("arceuus:death-charge-until",
// ArceuusSpells.ts:162): the cycle the charge runs to;
// cleared (nil) when a kill spends it.
const deathChargeUntilAttribute = "arceuus:death-charge-until"

// deathChargeTokenAttribute is ArceuusSpells.
// DEATH_CHARGE_TOKEN ("arceuus:death-charge-token",
// ArceuusSpells.ts:163): the recast counter for the expiry
// task.
const deathChargeTokenAttribute = "arceuus:death-charge-token"

// selfImbueAnimation is SELF_IMBUE (ArceuusSpells.ts:62):
// the cache's self-cast Arceuus animation
// (human_cast_selfimbue), 8970.
const selfImbueAnimation = 8970

// ---- the plugin ----

// arceuus is the plugin's per-registration state: the TS
// module-level state (api, the timer sessions) as struct
// fields, per the Phase 21 race fix. One instance serves the
// registered Plugin value; tests build their own with
// newArceuus.
type arceuus struct {
	api  *plugins.Api
	emit func(name string, payload any)
	// tasks is the directly-set TaskManager override (unit
	// tests set it); production leaves it nil and resolves
	// through the api instead — a Register-time capture
	// would read nil, because the TaskManager installs
	// after Load.
	tasks *game.TaskManager
	// spellNameResolver resolves a spell id to its cache
	// spell name for the AKD lock (TS
	// CacheDefinitions.getSpellName(-1, spellId),
	// ArceuusQuestLock.plugin.js:44). Installed by
	// cmd/server wiring (SetSpellNameResolver); nil (or a
	// false answer) means unresolved, and the lock does not
	// apply (TS returns on a missing name). Unit tests set
	// a fake.
	spellNameResolver func(spellID int) (string, bool)
	// varbitResolver resolves a varbit gameval name to its
	// id for Death Charge's spellbook varbits (TS
	// CacheDefinitions.getVarbitId, ArceuusSpells.ts:372).
	// Installed by cmd/server wiring (SetVarbitResolver);
	// nil or unresolved sends nothing (TS sends only when
	// the id resolves).
	varbitResolver func(name string) (int, bool)
	// randFloat is the corruption coin and the Zealot's
	// robes roll (TS Math.random); unit tests set it for
	// determinism.
	randFloat func() float64
	// zealotPieces is the resolved Zealot's robes item-id
	// set the head-save roll counts (Reanimation.plugin.js:
	// 42, CacheDefinitions.getObjId per piece name).
	// Installed by cmd/server wiring (SetZealotPieces); nil
	// or empty counts no pieces, so no head is saved.
	zealotPieces map[int]bool
	// spawnNpc is the reanimation spawn override (unit
	// tests set it); production leaves it nil and spawns
	// through the Api's world spawner.
	spawnNpc func(id int, loc game.Location, owner *game.Player) *game.NPC
	// marks holds each player's Mark of Darkness countdown.
	marks map[*game.Player]*markSession
	// corruptions holds every running corruption drain
	// (TS submits one Task per application; two drains on
	// one target run independently).
	corruptions []*corruptionSession
	// deathCharges holds each player's Death Charge expiry.
	deathCharges map[*game.Player]*deathChargeSession
	// taskScheduled guards ensureTask: the 1-tick global
	// task schedules once, on the first session start.
	taskScheduled bool
	// lastCycle is the world cycle of the last processTick:
	// the cast-time clock (see the package doc). Updated on
	// the tick goroutine; read anywhere.
	lastCycle atomic.Int64
}

// markSession is one Mark of Darkness countdown
// (ArceuusSpells.placeMark's Task, ArceuusSpells.ts:334-359):
// the token that retires it on recast, and the ticks left.
type markSession struct {
	token int64
	left  int
}

// corruptionSession is one corruption drain (the Task in
// ArceuusSpells.applyCorruption, ArceuusSpells.ts:423-447):
// the target, the drain amounts, the next index, the tick
// spacing (10, or 5 when marked) and the next drain's cycle.
type corruptionSession struct {
	target *game.Player
	drains []int
	index  int
	delay  int64
	nextAt int64
}

// deathChargeSession is one Death Charge expiry (the Task in
// ArceuusSpells.startDeathCharge, ArceuusSpells.ts:381-404):
// the token and the cycle the 100 ticks run out.
type deathChargeSession struct {
	token     int64
	expiresAt int64
}

// newArceuus builds an arceuus instance.
func newArceuus() *arceuus {
	return &arceuus{
		randFloat:    rand.Float64,
		marks:        make(map[*game.Player]*markSession),
		deathCharges: make(map[*game.Player]*deathChargeSession),
	}
}

// shared is the instance behind Plugin.
var shared = newArceuus()

func init() {
	plugins.Register(Plugin)
	plugins.Register(QuestLockPlugin)
	plugins.Register(ReanimationPlugin)
}

// Plugin is the registered Arceuus plugin value. Members:
// every Arceuus spell is members (TS Spell.ts:78:
// non-Normal books are members-only).
var Plugin = shared.plugin()

// QuestLockPlugin is ArceuusQuestLock, split out of the
// Arceuus registration in Phase 200: it owns the
// onSpellDisabled A Kingdom Divided lock (questlock.go).
// No members flag upstream.
var QuestLockPlugin = shared.questLockPlugin()

// ReanimationPlugin is Reanimation, split out in Phase 200:
// it owns the Prayer-XP kill reward and the Zealot's-robes
// head-consumed answer (reanimation.go). Members upstream.
var ReanimationPlugin = shared.reanimationPlugin()

func (a *arceuus) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Arceuus",
		Description: "The Arceuus spellbook self-casts and reanimations: Ward, Mark of Darkness, corruption, offerings, Death Charge, Degrime, Shadow Veil, Vile Vigour, the Resurrect thralls and the ensouled-head reanimation casts.",
		Members:     true,
		Register: func(api *plugins.Api) {
			a.api = api
			a.emit = api.EmitCustomEvent
			a.register(api)
		},
	}
}

func (a *arceuus) questLockPlugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "ArceuusQuestLock",
		Description: "Blocks the Arceuus combat and utility spells until A Kingdom Divided is done, except Ghostly Grasp, Inferior Demonbane, teleports and reanimation.",
		Register: func(api *plugins.Api) {
			a.api = api
			a.emit = api.EmitCustomEvent
			api.OnSpellDisabled(a.lockArceuusSpell)
		},
	}
}

func (a *arceuus) reanimationPlugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Reanimation",
		Description: "Gives Prayer XP to the caster who kills a creature reanimated by an Arceuus ensouled-head spell.",
		Members:     true,
		Register: func(api *plugins.Api) {
			a.api = api
			a.emit = api.EmitCustomEvent
			api.OnCustomEvent(headConsumedEvent, a.onHeadConsumed)
			api.OnNpcDeath(a.rewardReanimationKill)
		},
	}
}

// register wires the Arceuus hooks: the onSpellCast self-cast
// route (the Resurrect thralls ride it), the onSpellOnItem
// reanimation route, the onNpcDeath Death Charge trigger, the
// startup task, and the engine's accurate-hit corruption
// seam. The seam assignment is the Load-time wiring the
// engine reads at call time (combat_hitqueue.go
// notifyAccuratePlayerHit reads Hooks.OnAccuratePlayerHit
// per hit, never a snapshot). The quest lock and the
// reanimation reward register under their own upstream
// entries (QuestLockPlugin / ReanimationPlugin, Phase 200).
func (a *arceuus) register(api *plugins.Api) {
	api.OnSpellCast(a.handleSpellCast)
	api.OnSpellOnItem(a.castReanimationOnItem)
	api.OnNpcDeath(a.onNpcDeath)
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { a.ensureTask() })
	game.Hooks.OnAccuratePlayerHit = a.applyCorruption
}

// SetSpellNameResolver installs the cache-backed spell-name
// resolver the AKD lock reads (cmd/server wiring:
// CacheDefinitions.GetSpellName(-1, id)). A nil resolver
// clears it (every name unresolved, the lock inert — the
// NoCache degradation).
func SetSpellNameResolver(resolver func(spellID int) (string, bool)) {
	shared.spellNameResolver = resolver
}

// SetVarbitResolver installs the cache-backed varbit-name
// resolver Death Charge's varbits read (cmd/server wiring:
// CacheDefinitions.GetVarbitId). A nil resolver clears it
// (no varbit is sent).
func SetVarbitResolver(resolver func(name string) (int, bool)) {
	shared.varbitResolver = resolver
}

// emitEvent emits a custom event through the captured emit
// func; a nil emit (before Register) drops the emit, which
// is the no-hooks default for every query (the Lunar
// emitEvent shape). Query payloads keep their defaults when
// unanswered, so an unanswered quest query fails closed and
// an unanswered level-boost query reads 0.
func (a *arceuus) emitEvent(name string, payload any) {
	if a == nil || a.emit == nil {
		return
	}
	a.emit(name, payload)
}

// taskManager resolves the world's TaskManager lazily: the
// hub installs it after plugin Load (nil until installed, per
// the hub contract), so a Register-time capture reads nil in
// production. The live Api value wins when present; the
// directly-set tasks field is the unit-test override (the
// Lunar taskManager pattern).
func (a *arceuus) taskManager() *game.TaskManager {
	if a == nil {
		return nil
	}
	if a.api != nil {
		if tm := a.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return a.tasks
}

// ensureTask schedules the 1-tick global ArceuusTask once, on
// the lazily-resolved TaskManager. Idempotent. A nil
// TaskManager schedules nothing and retries on the next call
// (the Lunar ensureTask shape).
func (a *arceuus) ensureTask() {
	if a.taskScheduled {
		return
	}
	tm := a.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		a.processTick(cycle)
		return false
	})
	task.Name = "ArceuusTask"
	tm.Schedule(task)
	a.taskScheduled = true
}

// now is the cast-time clock: the world cycle of the last
// processTick (see the package doc). 0 before the first
// tick.
func (a *arceuus) now() int64 {
	if a == nil {
		return 0
	}
	return a.lastCycle.Load()
}

// processTick advances the timer sessions one tick: the Mark
// countdowns, the corruption drains and the Death Charge
// expiries (the TS per-effect Tasks, folded onto the one
// 1-tick task).
func (a *arceuus) processTick(cycle int64) {
	a.lastCycle.Store(cycle)
	a.processMarks()
	a.processCorruptions(cycle)
	a.processDeathCharges(cycle)
}

// ---- shared helpers ----

// attrCycle reads a cycle-valued player attribute as an
// int64: 0 when absent or of another shape (the Lunar
// attrCycle shape, restated).
func attrCycle(player *game.Player, key string) int64 {
	if player == nil {
		return 0
	}
	switch v := player.GetAttribute(key).(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	default:
		return 0
	}
}

// attrInt reads an int-valued player attribute: 0 when
// absent or of another shape.
func attrInt(player *game.Player, key string) int {
	return int(attrCycle(player, key))
}

// hitpointsOf reads a player's current Hitpoints through
// the skill manager (0 when the manager is missing).
func hitpointsOf(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().CurrentLevel(game.SkillHitpoints)
}

// addMagicXP grants Magic XP (the known integer-truncation
// gap: every Arceuus Magic XP value is whole, residual
// (b)).
func addMagicXP(player *game.Player, xp int) {
	if player == nil || xp <= 0 {
		return
	}
	if skills := player.Skills(); skills != nil {
		skills.AddExperiences(game.SkillMagic, xp)
	}
}

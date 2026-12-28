// Package lunar is the Go port of the Lunar spellbook core
// (LunarSpells.ts, 855 lines, commit bfd81e3; Phase 51,
// Worker L): the 18 non-teleport entries — 10 self-cast and 8
// targeted — plus the Vengeance and Vengeance Other casts and
// Spellbook Swap.
//
// The 15 Lunar teleports (8 single + 7 group) are Worker T's,
// and the satellites stay with their content owners (Cure
// Me/Other/Group, Farming spells, Lunar crafting spells —
// Phase 51 §2.3). Arceuus is Phase 52.
//
// THE LOOP SHAPE: the Enchant Jewellery precedent — per-player
// sessions plus ONE global 1-tick TaskManager task (ensureTask
// / processTick). The task's Action receives the world cycle
// from TaskManager.Process, so the repeat casts, the Dream
// heal pulse and the Spellbook Swap expiry all pace on the
// same clock. Cast-time stamps read the last tick's cycle
// (l.now): at most one tick stale in production, where the
// task ticks every tick from server startup.
//
// RESIDUALS (recorded, not silent):
//   - (a) Dream Mentor gates fail closed: no quest:is-complete
//     answers exist in Go, so the seven Dream Mentor spells
//     refuse with the quest message until a quest system
//     answers. The "magic:spell-unlocked" lift (a league
//     relic) is honoured when a plugin answers it.
//   - (b) The Vengeance effect-timer frame has no Go seam
//     (game.TeleBlockApply's SendEffectTimer comment): the
//     30-second cooldown is a cycle-stamped attribute, and no
//     effect-timer frame is sent on either vengeance cast.
//     The cooldown is session-only: the save's
//     LastVengeanceTimer scalar has no live reader in Go.
//   - (c) Monster Examine's live click route is unwired: the
//     Go hub has no onSpellOnNpc family (cmd/server/
//     spellwiring.go leaves EmitSpellOnNpc unset), so the
//     listener's scripted route cannot reach a handler. The
//     examine DATA path (MonsterStats + the 522/1179 send) is
//     ported and unit-tested; the click route and the 522:17
//     close-button route (listeners.go, Worker T's file) wait
//     on the hub family.
//   - (d) The potion shares ("potions:share") have no Go
//     answerer: the cast refuses with "You can't share that
//     potion." until the potions owner answers the event.
//   - (e) A lunar repeat ends when the player walks away,
//     dies, logs out, or casts another Lunar spell; other
//     actions (a non-Lunar cast, combat) do not interrupt it
//     in Go, where TS cancels the task on any action —
//     there is no Go seam observing those.
//   - (f) XP grants truncate to int at the call site (the
//     known integer-truncation gap); every Lunar XP value is
//     whole, so no cast loses XP here.
//   - (g) No SkillLevelUp emitter exists in Go, so a repeat
//     continues through a level-up, where TS pauses it until
//     the pop-up closes.
//   - (h) The "magic:cast-committed" context's tick reads
//     l.now() (last tick's cycle); the game-side context
//     store is not written, so nothing reads the paid-cast
//     context back.
package lunar

import (
	"sync/atomic"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- attribute keys (LunarSpells.ts / EffectSpells.ts) ----

// spellbookSwapAttribute is the lunar:spellbook-swap flag
// (Spell.ts:17-24, endSpellbookSwap; LunarSpells.ts swapTo):
// the cycle the swap expires at. The game package reads the
// same key (game's spellbookSwapAttribute) to end the swap on
// any paid cast, so the value must be present, never just a
// session-map entry.
const spellbookSwapAttribute = "lunar:spellbook-swap"

// magicImbueUntilAttribute is "lunar:magic-imbue-until"
// (LunarSpells.ts castMagicImbue / castSwapTo): the cycle the
// Magic Imbue effect runs to. Spellbook Swap clears it (the
// effect ends, not the cooldown).
const magicImbueUntilAttribute = "lunar:magic-imbue-until"

// magicImbueReadyAtAttribute is MAGIC_IMBUE_READY_AT_ATTRIBUTE
// (LunarSpells.ts:119): the cycle Magic Imbue may next be cast
// at. Its own clock, so Spellbook Swap ending the effect keeps
// the cooldown.
const magicImbueReadyAtAttribute = "lunar:magic-imbue-ready-at"

// healGroupReadyAtAttribute is "lunar:heal-group-ready-at"
// (LunarSpells.ts castHealGroup): the cycle Heal Group may
// next be cast at.
const healGroupReadyAtAttribute = "lunar:heal-group-ready-at"

// vengeanceReadyAtAttribute is the Go home of the Vengeance
// cooldown (EffectSpells.ts vengeanceOnCooldown /
// startVengeanceCooldown: a 30-second SecondsTimer in TS):
// the cycle a vengeance spell may next be cast at. The
// cycle-stamped TeleBlock precedent (game combat_spells.go:
// teleBlockUntilAttribute); residual (b).
const vengeanceReadyAtAttribute = "lunar:vengeance-ready-at"

// acceptAidAttribute is "accept-aid" (LunarSpells.ts
// acceptsAid): a target accepts aid unless the attribute is
// strictly false.
const acceptAidAttribute = "accept-aid"

// ---- the plugin ----

// lunar is the plugin's per-registration state: the TS
// module-level state (api, the sessions) as struct fields, per
// the Phase 21 race fix. One instance serves the registered
// Plugin value; tests build their own with newLunar.
type lunar struct {
	api  *plugins.Api
	emit func(name string, payload any)
	// tasks is the directly-set TaskManager override (unit
	// tests set it); production leaves it nil and resolves
	// through the api instead — a Register-time capture would
	// read nil, because the TaskManager installs after Load.
	tasks *game.TaskManager
	// wilderness / areaManager are the directly-set
	// single-way-PvP overrides (unit tests set them); the live
	// values resolve lazily from the api (the standardeffects
	// resolveWilderness pattern).
	wilderness  *game.Wilderness
	areaManager *game.AreaManager
	// nearby is the directly-set nearby-players override
	// (unit tests set it); production reads the player's
	// LocalPlayers, the world-maintained local list, which
	// covers the 1-2 tile aid radii.
	nearby func(*game.Player) []*game.Player
	// sessions maps each player with a running Lunar loop or
	// swap to its session (the enchant sessions-map shape).
	// The global 1-tick task advances them all.
	sessions map[*game.Player]*lunarSession
	// taskScheduled guards ensureTask: the 1-tick global task
	// schedules once, on the first session start.
	taskScheduled bool
	// lastCycle is the world cycle of the last processTick:
	// the cast-time clock (see the package doc). Updated on
	// the tick goroutine; read anywhere.
	lastCycle atomic.Int64
}

// newLunar builds a lunar instance.
func newLunar() *lunar {
	return &lunar{
		sessions: make(map[*game.Player]*lunarSession),
	}
}

// shared is the instance behind Plugin.
var shared = newLunar()

func init() {
	plugins.Register(Plugin)
}

// Plugin is the registered Lunar plugin value: name,
// description, and members flag verbatim (LunarSpells.ts:
// every LunarSpell sets members = true).
var Plugin = shared.plugin()

func (l *lunar) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Lunar",
		Description: "The Lunar spellbook core: the 18 non-teleport spells, Vengeance and Vengeance Other, and Spellbook Swap.",
		Members:     true,
		Register: func(api *plugins.Api) {
			l.api = api
			l.emit = api.EmitCustomEvent
			l.register(api)
		},
	}
}

// register wires the hooks (LunarSpells.ts register, via
// NetworkBuilder.ts:1060-1075, 786-806, and the
// MagicOnItemPacketListener onSpellOnItem family): the
// onSpellCast self-cast route (which carries the Spellbook
// Swap quick-pick op id), the spell-on-item route, the
// spell-on-player custom event, the disconnect stop, and the
// startup task (the enchant register shape). The game-side
// HandleSelfSpell route is installed here too, so a click
// that reaches HandleSelfSpell without an onSpellCast emit
// (an unwired SpellHooks) still casts.
func (l *lunar) register(api *plugins.Api) {
	game.RegisterLunarSelfCastHandler(l.handleSelfCast)
	api.OnSpellCast(l.handleSpellCast)
	api.OnSpellOnItem(l.handleSpellOnItem)
	api.OnCustomEvent("magic:spell-on-player", l.handleSpellOnPlayer)
	api.OnPlayerDisconnect(l.disconnect)
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { l.ensureTask() })
}

// disconnect stops the player's Lunar loop or swap
// (LunarSpells.ts: a Task keyed to the player ends with them;
// the enchant disconnect precedent). A swap left in the
// session map would otherwise hold a dead player pointer.
func (l *lunar) disconnect(event *plugins.PlayerDisconnectEvent) {
	if event == nil {
		return
	}
	l.stopSession(event.Player)
}

// emitEvent emits a custom event through the captured emit
// func; a nil emit (before Register) drops the emit, which is
// the no-hooks default for every query (the mining precedent).
// Query payloads keep their defaults when unanswered, so an
// unanswered quest query fails closed and an unanswered
// potion-share query refuses.
func (l *lunar) emitEvent(name string, payload any) {
	if l == nil || l.emit == nil {
		return
	}
	l.emit(name, payload)
}

// taskManager resolves the world's TaskManager lazily: the hub
// installs it after plugin Load (nil until installed, per the
// hub contract — cmd/server installs it from the built world),
// so a Register-time capture reads nil in production. The live
// Api value wins when present; the directly-set tasks field is
// the unit-test override. (The cooking/fletching taskManager
// pattern, Phase 32 hub-contract lesson: lazy resolution,
// Schedule only on the tick goroutine.)
func (l *lunar) taskManager() *game.TaskManager {
	if l == nil {
		return nil
	}
	if l.api != nil {
		if tm := l.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return l.tasks
}

// ensureTask schedules the 1-tick global LunarTask once, on
// the lazily-resolved TaskManager. Idempotent. A nil
// TaskManager schedules nothing and retries on the next call
// (the mining / smithing ensureTask shape).
func (l *lunar) ensureTask() {
	if l.taskScheduled {
		return
	}
	tm := l.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		l.processTick(cycle)
		return false
	})
	task.Name = "LunarTask"
	tm.Schedule(task)
	l.taskScheduled = true
}

// now is the cast-time clock: the world cycle of the last
// processTick (see the package doc). 0 before the first tick.
func (l *lunar) now() int64 {
	if l == nil {
		return 0
	}
	return l.lastCycle.Load()
}

// resolveWilderness returns the world's Wilderness, or nil
// (the standardeffects resolveWilderness pattern: the live
// Api value wins when present; the directly-set wilderness
// field is the unit-test override). A nil Wilderness reads
// as "not in the Wilderness" for the single-way PvP gates —
// in production the Wilderness is always installed.
func (l *lunar) resolveWilderness() *game.Wilderness {
	if l == nil {
		return nil
	}
	if l.wilderness != nil {
		return l.wilderness
	}
	if l.api != nil {
		if am, ok := l.api.GetAreaManager().(*game.AreaManager); ok && am != nil {
			return am.Wilderness()
		}
	}
	return nil
}

// resolveAreaManager returns the world's AreaManager, or nil
// (the resolveWilderness shape, for the multi-combat check).
func (l *lunar) resolveAreaManager() *game.AreaManager {
	if l == nil {
		return nil
	}
	if l.areaManager != nil {
		return l.areaManager
	}
	if l.api != nil {
		if am, ok := l.api.GetAreaManager().(*game.AreaManager); ok && am != nil {
			return am
		}
	}
	return nil
}

// nearbyPlayers returns the players around player (the
// World.getPlayers() iteration LunarSpells.forNearbyPlayers
// does, narrowed to the local list). The test override wins;
// production reads LocalPlayers, the world-maintained local
// list.
func (l *lunar) nearbyPlayers(player *game.Player) []*game.Player {
	if l != nil && l.nearby != nil {
		return l.nearby(player)
	}
	if player == nil {
		return nil
	}
	return player.LocalPlayers()
}

// ---- shared helpers ----

// attrCycle reads a cycle-valued player attribute as an
// int64: 0 when absent or of another shape (the game
// attributeTick shape, restated — attributeTick is
// unexported in game).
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

// hitpointsOf reads a player's current Hitpoints through the
// skill manager (0 when the manager is missing).
func hitpointsOf(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().CurrentLevel(game.SkillHitpoints)
}

// maxHitpointsOf reads a player's max Hitpoints (0 when the
// manager is missing).
func maxHitpointsOf(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().MaxLevel(game.SkillHitpoints)
}

// setHitpoints sets a player's current Hitpoints (the
// playerCombatant.SetHitpoints shape: SkillManager.
// SetCurrentLevel with refresh).
func setHitpoints(player *game.Player, hp int) {
	if player == nil || player.Skills() == nil {
		return
	}
	player.Skills().SetCurrentLevel(game.SkillHitpoints, hp, true)
}

// heal restores hitpoints, capped at the max — a boosted
// player keeps its boosted cap (the game healMobile shape,
// restated: healMobile is unexported in game). A
// non-positive amount heals nothing.
func heal(player *game.Player, amount int) {
	if player == nil || amount <= 0 {
		return
	}
	current := hitpointsOf(player)
	cap := maxHitpointsOf(player)
	if current > cap {
		cap = current
	}
	if current+amount > cap {
		amount = cap - current
	}
	if amount > 0 {
		setHitpoints(player, current+amount)
	}
}

// addMagicXP grants Magic XP (the known integer-truncation
// gap: every Lunar XP value is whole, residual (f)).
func addMagicXP(player *game.Player, xp int) {
	if player == nil || xp <= 0 {
		return
	}
	if skills := player.Skills(); skills != nil {
		skills.AddExperiences(game.SkillMagic, xp)
	}
}

// acceptsAid reports whether target accepts aid
// (LunarSpells.ts acceptsAid): the "accept-aid" attribute is
// not strictly false (absent reads true).
func acceptsAid(player *game.Player) bool {
	if player == nil {
		return false
	}
	return player.GetAttribute(acceptAidAttribute) != false
}

// inDuel reports whether the player is in a duel
// (LunarSpells.ts inDuel: the two duelists' alone). A nil
// Dueling reads as not in a duel.
func inDuel(player *game.Player) bool {
	if player == nil {
		return false
	}
	dueling := player.Dueling()
	return dueling != nil && dueling.InDuel()
}

// sameInstance reports whether target shares the caster's
// private world (LunarSpells.ts sameInstance): the PrivateArea
// pointers compare equal, nil == nil included.
func sameInstance(player, target *game.Player) bool {
	if player == nil || target == nil {
		return false
	}
	return player.PrivateArea() == target.PrivateArea()
}

// inSingleWayPvp reports whether the player stands on
// single-way PvP ground (LunarSpells.ts inSingleWayPvp): in
// the Wilderness and outside multi-combat. A nil Wilderness
// reads as not in the Wilderness (production always installs
// one); a nil AreaManager reads as not multi-combat.
func (l *lunar) inSingleWayPvp(player *game.Player) bool {
	if player == nil {
		return false
	}
	wilderness := l.resolveWilderness()
	if wilderness == nil || !wilderness.IsIn(player) {
		return false
	}
	if am := l.resolveAreaManager(); am != nil && am.InMulti(player) {
		return false
	}
	return true
}

// magicTabSender is the session-side magic-tab send, reached
// through a type assertion on the player's Session (the
// cooking varbitSender / enchant tabSwitch precedent):
// PacketSender.sendMagicTabInterface mounts an interface in
// the magic tab (session/interface_sender.go).
type magicTabSender interface {
	SendMagicTabInterface(interfaceID int)
}

// clientScriptSender is the session-side client-script send,
// reached through a type assertion on the player's Session
// (the enchant tabSwitch precedent).
type clientScriptSender interface {
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
}

// varbitReader is the session-side varbit read, reached
// through a type assertion on the player's Session (the game
// VarbitReader shape, restated: GetVarbit returns the current
// value of a varbit, 0 when the session has none).
type varbitReader interface {
	GetVarbit(id int) int
}

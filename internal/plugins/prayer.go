// Prayer gate: the onPrayerDisabled hub family (phase 64).
// It mirrors onSpellDisabled (spells.go) in shape: a
// first-answer gate on the "disabled" answer key
// (PluginManager.ts:1639-1652 firstAnswer, applied at
// :1689-1695 emitPrayerDisabled; gates.go), so the first
// non-null answer wins and later hooks never run. The emit
// site is PrayerHandler.canUse (PrayerHandler.ts:320-329),
// through the game-side CombatHooks.PrayerDisabled seam,
// wired in cmd/server/combatwiring.go; PrayerUnlocks'
// lock gate is its first consumer.
//
// Unlike the spell gates, the answer carries a refusal
// message: emitPrayerDisabled maps a disabled answer to
// { message, messageBox } after the gate runs
// (PluginManager.ts:1692-1694), and canUse shows the
// message in the chatbox, or in a statement dialogue when
// messageBox is set (PrayerHandler.ts:324-327). The hub
// emit returns that mapped triple; the game side delivers
// it (internal/game combat_prayer.go).
//
// The event mirrors PluginPrayerDisabledEvent
// (PluginTypes.ts:370-377): the player, the prayer, the
// disabled answer, and the optional message/messageBox a
// disabling hook sets. Prayer is the prayer id int (the
// game package's prayer ids, combat_prayer.go Prayer*
// constants): TS passes the PrayerData object, whose
// prayerId is the id content keys on. Disabled is a *bool:
// nil is TS null (undecided), non-nil is the hook's answer.
// A hook sets Disabled through BoolPtr (gates.go).

package plugins

import (
	"osrs-go-server/internal/game"
)

// PrayerDisabledEvent is the payload of the
// onPrayerDisabled hooks. It mirrors
// PluginPrayerDisabledEvent (PluginTypes.ts:370-377).
type PrayerDisabledEvent struct {
	Player *game.Player
	// Prayer is the prayer id (game Prayer* constants).
	Prayer   int
	Disabled *bool
	// Message is shown to the player when Disabled is
	// true. Empty reads as the emit's default message
	// (see EmitPrayerDisabled).
	Message string
	// MessageBox shows Message in a statement dialogue
	// rather than the chatbox.
	MessageBox bool
}

// defaultPrayerDisabledMessage is the refusal
// emitPrayerDisabled returns when a hook disables a prayer
// without giving a message (PluginManager.ts:1693).
const defaultPrayerDisabledMessage = "You cannot use that prayer here."

// OnPrayerDisabled registers a prayer-disabled hook,
// mirroring onPrayerDisabled (PluginTypes.ts:1140). Hooks
// run in registration order through the first-answer gate
// (EmitPrayerDisabled): the first non-null Disabled wins
// and later hooks never run. A nil handler is ignored
// silently, mirroring the createApi guard
// (PluginManager.ts:3841-3843). The TS registration stores
// the handler bare — unlike onCanTeleport and its kin it
// wraps no player guard around it — so the stored handler
// is the plugin's own; the emit always carries a player
// (canUse passes one), and a panicking hook is recovered
// by executeHook like every other family's.
func (a *Api) OnPrayerDisabled(handler func(*PrayerDisabledEvent)) {
	if handler == nil {
		return
	}
	if !a.canRegister("onPrayerDisabled") {
		return
	}
	a.hub.hooks.addPrayerDisabled(hookEntry[*PrayerDisabledEvent]{pluginName: a.name, handler: handler})
}

// EmitPrayerDisabled runs the onPrayerDisabled hooks in
// registration order through the first-answer gate and
// returns the mapped refusal, mirroring
// PluginManager.emitPrayerDisabled (PluginManager.ts:
// 1689-1695) with label "prayer_disabled": a first answer
// of true disables the prayer and yields the event's
// message (defaultPrayerDisabledMessage when the hook set
// none) and messageBox flag; any other outcome — a first
// answer of false, or no answer at all (TS null) — yields
// not-disabled with no message. A nil Hub or a Hub without
// a registry is a no-op returning not-disabled. This is an
// emit, not a registration: it has no load-phase gate.
//
// The message default collapses one TS nuance: TS uses
// `event.message ?? default`, so a hook that sets an
// explicit empty string keeps it (canUse then shows an
// empty line). Go's string cannot distinguish unset from
// explicitly empty, so empty reads as unset and takes the
// default — the brief's Go-form reading of the emit.
//
// The production call site is PrayerHandler.canUse
// (PrayerHandler.ts:322), through the game-side
// CombatHooks.PrayerDisabled seam (see the file header).
func (h *Hub) EmitPrayerDisabled(player *game.Player, prayer int) (disabled bool, message string, messageBox bool) {
	if h == nil || h.hooks == nil {
		return false, "", false
	}
	event := &PrayerDisabledEvent{Player: player, Prayer: prayer}
	answer := runFirstAnswerGate(h.Logger(), "prayer_disabled", h.hooks.snapshotPrayerDisabled(), event,
		func(e *PrayerDisabledEvent) *bool { return e.Disabled })
	if answer == nil || !*answer {
		return false, "", false
	}
	message = event.Message
	if message == "" {
		message = defaultPrayerDisabledMessage
	}
	return true, message, event.MessageBox
}

// --- hookRegistry storage for the onPrayerDisabled family ---

func (r *hookRegistry) addPrayerDisabled(e hookEntry[*PrayerDisabledEvent]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.prayerDisabled = append(r.prayerDisabled, e)
}

func (r *hookRegistry) snapshotPrayerDisabled() []hookEntry[*PrayerDisabledEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]hookEntry[*PrayerDisabledEvent](nil), r.prayerDisabled...)
}

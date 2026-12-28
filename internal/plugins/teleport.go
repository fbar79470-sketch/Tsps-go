package plugins

import (
	"osrs-go-server/internal/game"
)

// teleport.go — the onCanTeleport hub family (phase 58):
// the teleport gate Agility's blockTeleportMidObstacle uses.
// It mirrors onCanAttack (combat.go) in shape, but the emit
// contract differs: TS emitCanTeleport is a first-answer gate
// (PluginManager.ts:1379-1392; gates.go), so the first
// non-null answer wins and later hooks never run — unlike the
// allow-veto gate, the answer is NOT reset between hooks.
// The emit site is TeleportHandler.canTeleport, through the
// game-side OnCanTeleport seam, wired in cmd/server
// spellwiring.go.

// CanTeleportEvent is the payload of the onCanTeleport hooks.
// It mirrors PluginCanTeleportEvent (PluginTypes.ts:323-331):
// the teleporting player, the Wilderness level limit the
// caller enforces (0 when none), the landing tile when the
// caller knows it, the spell name when the teleport comes
// from a spell cast, and the allow answer. Allow is a *bool:
// nil is TS null (undecided), non-nil is the hook's answer.
// A hook sets Allow through BoolPtr (gates.go).
type CanTeleportEvent struct {
	Player               *game.Player
	WildernessLevelLimit int
	Destination          game.Location
	SpellName            string
	Allow                *bool
}

// OnCanTeleport registers a can-teleport hook, mirroring
// onCanTeleport (PluginTypes.ts:1110). Hooks run in
// registration order through the first-answer gate
// (EmitCanTeleport): the first non-null answer wins and later
// hooks never run. A nil handler is ignored silently,
// mirroring the createApi guard
// (PluginManager.ts:3581-3593). The stored handler wraps the
// plugin's with the TS guard: an event without a player never
// reaches the plugin's handler.
func (a *Api) OnCanTeleport(handler func(*CanTeleportEvent)) {
	if handler == nil {
		return
	}
	if !a.canRegister("onCanTeleport") {
		return
	}
	a.hub.hooks.addCanTeleport(hookEntry[*CanTeleportEvent]{pluginName: a.name, handler: func(event *CanTeleportEvent) {
		if event == nil || event.Player == nil {
			return
		}
		handler(event)
	}})
}

// EmitCanTeleport runs the onCanTeleport hooks in registration
// order through the first-answer gate and returns the first
// non-null answer: false denies, true allows, nil is no
// opinion (TS null — the caller keeps its own default). A nil
// Hub or a Hub without a registry is a no-op returning nil.
// This is an emit, not a registration: it has no load-phase
// gate.
func (h *Hub) EmitCanTeleport(player *game.Player, wildernessLevelLimit int, destination game.Location, spellName string) *bool {
	if h == nil || h.hooks == nil {
		return nil
	}
	event := &CanTeleportEvent{Player: player, WildernessLevelLimit: wildernessLevelLimit, Destination: destination, SpellName: spellName}
	return runFirstAnswerGate(h.Logger(), "can_teleport", h.hooks.snapshotCanTeleport(), event,
		func(e *CanTeleportEvent) *bool { return e.Allow })
}

func (r *hookRegistry) addCanTeleport(e hookEntry[*CanTeleportEvent]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.canTeleport = append(r.canTeleport, e)
}

func (r *hookRegistry) snapshotCanTeleport() []hookEntry[*CanTeleportEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]hookEntry[*CanTeleportEvent](nil), r.canTeleport...)
}

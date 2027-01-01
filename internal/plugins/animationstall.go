package plugins

import (
	"osrs-go-server/internal/game"
)

// animationstall.go — the onAnimationStall hub family
// (Phase 190 gap fix): TS emitAnimationStall runs every
// hook over the measured swing event, letting content
// change kind/ticks/holdsHits (PluginManager.ts:1815,
// Combat.ts onAnimationStarted). The emit site is
// game.Combat.OnAnimationStarted through
// Hooks.OnAnimationStall, wired in cmd/server.

// OnAnimationStall registers an animation-stall hook,
// mirroring onAnimationStall. Hooks run in registration
// order, all of them, mutating the shared event. A nil
// handler is ignored; an event without a player never
// reaches the handler.
func (a *Api) OnAnimationStall(handler func(*game.AnimationStallEvent)) {
	if handler == nil {
		return
	}
	if !a.canRegister("onAnimationStall") {
		return
	}
	a.hub.hooks.addAnimationStall(hookEntry[*game.AnimationStallEvent]{pluginName: a.name, handler: func(event *game.AnimationStallEvent) {
		if event == nil || event.Player == nil {
			return
		}
		handler(event)
	}})
}

// EmitAnimationStall runs the hooks in registration order
// over the event. A nil Hub or registry is a no-op.
func (h *Hub) EmitAnimationStall(event *game.AnimationStallEvent) {
	if h == nil || h.hooks == nil || event == nil || event.Player == nil {
		return
	}
	emitHooks(h.Logger(), "animation_stall", h.hooks.snapshotAnimationStall(), event)
}

func (r *hookRegistry) addAnimationStall(e hookEntry[*game.AnimationStallEvent]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.animationStall = append(r.animationStall, e)
}

func (r *hookRegistry) snapshotAnimationStall() []hookEntry[*game.AnimationStallEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]hookEntry[*game.AnimationStallEvent](nil), r.animationStall...)
}

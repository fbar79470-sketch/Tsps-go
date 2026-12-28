package plugins

import "osrs-go-server/internal/game"

// The player-option family (Phase 88 batch 3, ReportAbuse):
// onPlayerOption / emitPlayerOption
// (PluginManager.ts:1738-1750). The listener routes
// right-click options 4-8 here after walking to the
// target; the first handler to set Handled wins.

// PlayerOptionEvent is PluginPlayerOptionEvent: Option is
// the 1-based right-click slot.
type PlayerOptionEvent struct {
	Player  *game.Player
	Target  *game.Player
	Option  int
	Handled bool
}

// OnPlayerOption registers a player-option handler.
func (a *Api) OnPlayerOption(handler func(*PlayerOptionEvent)) {
	if handler == nil || !a.canRegister("onPlayerOption") {
		return
	}
	a.hub.hooks.addPlayerOption(hookEntry[*PlayerOptionEvent]{pluginName: a.name, handler: func(event *PlayerOptionEvent) {
		if event == nil || event.Player == nil || event.Target == nil {
			return
		}
		handler(event)
	}})
}

// EmitPlayerOption runs the player-option hooks in
// registration order until one handles the click.
func (h *Hub) EmitPlayerOption(event *PlayerOptionEvent) bool {
	if h == nil || h.hooks == nil || event == nil || event.Player == nil || event.Target == nil || event.Handled {
		return false
	}
	return runHandledGate(h.Logger(), "player_option", h.hooks.snapshotPlayerOption(), event,
		func(e *PlayerOptionEvent) bool { return e.Handled })
}

func (r *hookRegistry) addPlayerOption(e hookEntry[*PlayerOptionEvent]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.playerOption = append(r.playerOption, e)
}

func (r *hookRegistry) snapshotPlayerOption() []hookEntry[*PlayerOptionEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	matched := make([]hookEntry[*PlayerOptionEvent], len(r.playerOption))
	copy(matched, r.playerOption)
	return matched
}

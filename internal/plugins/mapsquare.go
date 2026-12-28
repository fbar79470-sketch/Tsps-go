// Map-square change: the onPlayerMapSquareChange hub
// family (phase 78, seam S3). A player entered a
// different 64x64 map square (or plane), by walking or
// teleporting (PluginTypes.ts:41-46): content spread over
// the map syncs here instead of checking every player
// every tick. The emit site is World.onPlayerMoved
// (World.ts:309-328) through the game-side
// WorldHooks.OnPlayerMapSquareChange seam, wired in
// cmd/server/pluginwiring.go; Demon Slayer's sewer key and
// Dragon Slayer are the F2P consumers.
//
// The emit runs every hook in registration order — there
// is no handled flag — and fires for bots too: TS emits
// outside the unwatched-bot region-refresh skip
// (World.ts:320-325), and the Go emit site keeps that
// order (refresh first, then emit).
package plugins

import (
	"osrs-go-server/internal/game"
)

// PlayerMapSquareChangeEvent is the payload of the
// onPlayerMapSquareChange hooks. It mirrors
// PluginPlayerMapSquareChangeEvent (PluginTypes.ts:41-46):
// the player, the tile they crossed from, and the tile
// they crossed to. Previous and Location are game.Location
// values (TS Location objects; the value copy cannot be
// mutated by a hook, where TS hooks share the object —
// no upstream hook mutates them).
type PlayerMapSquareChangeEvent struct {
	Player   *game.Player
	Previous game.Location
	Location game.Location
}

// OnPlayerMapSquareChange registers a map-square-change
// hook, mirroring onPlayerMapSquareChange
// (PluginTypes.ts:1006) and its createApi registration
// (PluginManager.ts:3191-3195): the handler runs once per
// map square crossed, not per tile. A nil handler is
// ignored silently, mirroring the createApi guard.
func (a *Api) OnPlayerMapSquareChange(handler func(*PlayerMapSquareChangeEvent)) {
	if handler == nil {
		return
	}
	if !a.canRegister("onPlayerMapSquareChange") {
		return
	}
	a.hub.hooks.addPlayerMapSquareChange(hookEntry[*PlayerMapSquareChangeEvent]{pluginName: a.name, handler: handler})
}

// EmitPlayerMapSquareChange runs the
// onPlayerMapSquareChange hooks in registration order,
// mirroring PluginManager.emitPlayerMapSquareChange
// (PluginManager.ts:812-816) with label
// "map_square_change". A nil event or nil Player runs no
// hooks (a Go-only guard; TS always passes both from
// World.onPlayerMoved). A nil Hub or a Hub without a
// registry is a no-op. This is an emit, not a
// registration: it has no load-phase gate.
//
// The production call site is World.onPlayerMoved's
// crossing branch (internal/game/active_regions.go),
// through the WorldHooks seam the coordinator wires.
func (h *Hub) EmitPlayerMapSquareChange(event *PlayerMapSquareChangeEvent) {
	if h == nil || h.hooks == nil || event == nil || event.Player == nil {
		return
	}
	emitHooks(h.Logger(), "map_square_change", h.hooks.snapshotPlayerMapSquareChange(), event)
}

// --- hookRegistry storage for the onPlayerMapSquareChange family ---

func (r *hookRegistry) addPlayerMapSquareChange(e hookEntry[*PlayerMapSquareChangeEvent]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.playerMapSquareChange = append(r.playerMapSquareChange, e)
}

func (r *hookRegistry) snapshotPlayerMapSquareChange() []hookEntry[*PlayerMapSquareChangeEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]hookEntry[*PlayerMapSquareChangeEvent](nil), r.playerMapSquareChange...)
}

// NPC route hooks: the Go form of the onNpcRoute family of
// PluginApi (PluginTypes.ts:1068) that the engine can fire since
// phase 61: onNpcRoute (plain form only), plus the Hub emit
// EmitNpcRoute. TS declares only the plain overload, so no
// OnNpcRouteNamed exists (the itemonnpc.go precedent: the same
// holds there, PluginTypes.ts:1206).
//
// The family rides the walk-to path of every NPC click and
// item-on-NPC use: NPCOptionPacketListener.executeOption
// (NPCOptionPacketListener.ts:67-71) and UseItemPacketListener
// .itemOnNpc (UseItemPacketListener.ts:157-177) both build the
// route event (range 1, ignoreProjectileClip false) and fire it
// before walking. The Go route event already exists in the
// listeners package (NpcRouteRequest, internal/listeners/npc.go)
// and the cmd/server adapter in dialoguewiring.go maps it onto
// this event.
//
// The emit ports PluginManager.emitNpcRoute
// (PluginManager.ts:1235-1243) with label "npc_route": every
// hook runs in registration order; afterwards the range is
// clamped to 1..24 (a non-integer range reads 1 — Go ints are
// always integers, so the clamp is the whole sanitizer).
// Unlike the gates, the range is NOT reset between hooks: a
// later hook sees (and may overwrite) an earlier hook's range.

package plugins

import (
	"osrs-go-server/internal/game"
)

// NpcRouteEvent is the payload of the onNpcRoute hooks. It
// mirrors PluginNpcRouteEvent (PluginTypes.ts:169-189): the
// player, the target NPC, the definition this player sees (the
// transform-resolved form — Go carries its name, the
// NpcInteractionEvent precedent: the hub never needs the whole
// Definition), the target NPC's content id, the target index,
// the click type (0 on item-on-NPC routes, 1-5 on clicks), the
// NPC's tile at click time, the used inventory item's id on
// item-on-NPC routes (0 on click paths), the walk range (1 by
// default, clamped to 1..24 by the emit), whether the route
// ignores the normal projectile clip within range, and the
// handled flag (carried by the TS base event; the route emit
// ignores it — the walk always runs).
type NpcRouteEvent struct {
	Player               *game.Player
	NPC                  *game.NPC
	DefinitionName       string
	NpcID                int
	NpcIndex             int
	ClickType            int
	Location             game.Location
	ItemID               int
	Range                int
	IgnoreProjectileClip bool
	Handled              bool
}

// OnNpcRoute registers an NPC-route hook, mirroring onNpcRoute
// (PluginTypes.ts:1068). Hooks run in registration order
// through EmitNpcRoute and may raise Range (clamped to 1..24
// by the emit) or set IgnoreProjectileClip; the listener reads
// both back after the call. A nil handler is ignored silently,
// mirroring the createApi guard (PluginManager.ts:3581-3593).
// The stored handler wraps the plugin's with the TS guard: an
// event without a player or NPC never reaches the plugin's
// handler (emitNpcRoute returns early, PluginManager.ts:1236).
func (a *Api) OnNpcRoute(handler func(*NpcRouteEvent)) {
	if handler == nil {
		return
	}
	if !a.canRegister("onNpcRoute") {
		return
	}
	a.hub.hooks.addNpcRoute(hookEntry[*NpcRouteEvent]{pluginName: a.name, handler: func(event *NpcRouteEvent) {
		if event == nil || event.Player == nil || event.NPC == nil {
			return
		}
		handler(event)
	}})
}

// EmitNpcRoute runs the onNpcRoute hooks in registration order
// and clamps the event's Range to 1..24, mirroring
// PluginManager.emitNpcRoute (PluginManager.ts:1235-1243) with
// label "npc_route". A nil Hub, a Hub without a registry, or a
// nil event is a no-op (the nil-event guard is Go-only; TS has
// no nil-event equivalent). This is an emit, not a
// registration: it has no load-phase gate. The production call
// sites are the NPC-option listener's route event and the
// item-on-NPC listener's route event, through the cmd/server
// adapter.
func (h *Hub) EmitNpcRoute(event *NpcRouteEvent) {
	if h == nil || h.hooks == nil || event == nil {
		return
	}
	emitHooks(h.Logger(), "npc_route", h.hooks.snapshotNpcRoute(), event)
	if event.Range < 1 {
		event.Range = 1
	}
	if event.Range > 24 {
		event.Range = 24
	}
}

func (r *hookRegistry) addNpcRoute(e hookEntry[*NpcRouteEvent]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.npcRoute = append(r.npcRoute, e)
}

func (r *hookRegistry) snapshotNpcRoute() []hookEntry[*NpcRouteEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]hookEntry[*NpcRouteEvent](nil), r.npcRoute...)
}

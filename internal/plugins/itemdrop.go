// Item drop policy: the onItemDropPolicy hub family
// (phase 78, seam S3). Before a dropped item lands —
// droppable or not — the drop listener offers it to the
// policy hooks (DropItemPacketListener.ts:76-92): a hook
// that sets Handled owns the drop (the Restless Ghost
// skull's destroy prompt is the F2P consumer); a hook
// that clears DropToGround lets the drop proceed but
// keeps the item off the floor (it is still discarded).
// The emit site is the drop listener
// (internal/listeners/drop.go) through the Deps.DropPolicy
// seam, wired in cmd/server.
//
// The event type lives in the game package
// (game.ItemDropPolicyRequest) because the listeners
// package builds it and must not import plugins — the
// DropWarningRequest precedent. ItemDropEvent aliases it
// so content reads the TS name.
package plugins

import (
	"osrs-go-server/internal/game"
)

// ItemDropEvent is the payload of the onItemDropPolicy
// hooks. It mirrors PluginItemDropEvent
// (PluginTypes.ts:846-854): the player, the interface the
// click arrived on, the item and its id, the inventory
// slot, whether it may land on the ground, and the
// handled flag a hook sets to own the drop.
type ItemDropEvent = game.ItemDropPolicyRequest

// OnItemDropPolicy registers an item-drop-policy hook,
// mirroring onItemDropPolicy (PluginTypes.ts:1220) and
// its createApi registration (PluginManager.ts:4296-4315):
// the stored handler is wrapped in the TS guard — a
// pre-handled event or a nil player never reaches the
// handler, so a hook that claims the drop stops every
// later hook. (The TS integer checks on slot/itemId/
// interfaceId degenerate: Go ints are always integers,
// and the item-presence check degenerates to the value
// the listener built.) A nil handler is ignored silently,
// mirroring the createApi guard.
func (a *Api) OnItemDropPolicy(handler func(*ItemDropEvent)) {
	if handler == nil {
		return
	}
	if !a.canRegister("onItemDropPolicy") {
		return
	}
	a.hub.hooks.addItemDropPolicy(hookEntry[*ItemDropEvent]{pluginName: a.name, handler: func(event *ItemDropEvent) {
		if event == nil || event.Handled || event.Player == nil {
			return
		}
		handler(event)
	}})
}

// EmitItemDropPolicy runs the onItemDropPolicy hooks in
// registration order and reports whether one claimed the
// drop, mirroring PluginManager.emitItemDropPolicy
// (PluginManager.ts:2045-2050) with label "item_drop":
// every hook runs until one sets Handled (the
// registration wrapper then skips the rest). A nil event
// returns false; a pre-handled event returns true without
// running hooks, as the TS loop does. A nil Hub or a Hub
// without a registry returns false. This is an emit, not
// a registration: it has no load-phase gate.
//
// The production call site is the drop listener, through
// the Deps.DropPolicy seam the coordinator wires to this
// method.
func (h *Hub) EmitItemDropPolicy(event *ItemDropEvent) bool {
	if h == nil || h.hooks == nil || event == nil {
		return false
	}
	emitHooks(h.Logger(), "item_drop", h.hooks.snapshotItemDropPolicy(), event)
	return event.Handled
}

// --- hookRegistry storage for the onItemDropPolicy family ---

func (r *hookRegistry) addItemDropPolicy(e hookEntry[*ItemDropEvent]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.itemDropPolicy = append(r.itemDropPolicy, e)
}

func (r *hookRegistry) snapshotItemDropPolicy() []hookEntry[*ItemDropEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]hookEntry[*ItemDropEvent](nil), r.itemDropPolicy...)
}

// EmitItemDropPolicy runs the drop-policy hooks for a
// plugin (PluginManager.emitItemDropPolicy), DestroyItem's
// confirmation re-run.
func (a *Api) EmitItemDropPolicy(event *ItemDropEvent) bool {
	if a == nil || a.hub == nil {
		return false
	}
	return a.hub.EmitItemDropPolicy(event)
}

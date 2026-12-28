// Ground-item hooks: the Go form of the onGroundItemPickup and
// onGroundItemClick families of PluginApi (PluginTypes.ts:1191-1193)
// that the pickup listener and the second ground-item option route
// fire since phase 52.
//
// TS contracts (PluginManager.ts, commit bfd81e3):
//
//   - emitGroundItemPickup (1908-1913): runs ALL hooks, returns
//     handled === true. The registration wrapper
//     (4067-4075) skips a hook when the event is nil, already
//     handled, or lacks player/groundItem, and ignores the
//     handler's return value: a pickup handler claims the
//     pickup by setting event.handled.
//   - emitGroundItemInteraction (1995-2015): short-circuits on
//     handled (the emit loop breaks once handled), and returns
//     false outright for a nil event, a missing player or
//     groundItem, or an already-handled event. The click
//     registration wrapper (3038-3074) files the hook under its
//     (itemId, clickType) key and skips it unless the event's
//     clickType and groundItemId match; a handler claims the
//     click unless it returns exactly false (result !== false
//     claims, so an undefined return claims too).
//   - Both families share one event shape,
//     PluginGroundItemInteractionEvent (PluginTypes.ts:822-829):
//     the player, the ground item, its item id, the click type,
//     the tile, and the handled flag. Go keeps the one shape
//     too: GroundItemClickEvent is an alias of
//     GroundItemPickupEvent.
//
// The production call sites are the pickup listener's pickup()
// (pickup emit, clickType 1 — ItemOnGroundManager.pickup:236-238)
// and the second-option route (click emit, clickType = the
// option index — SecondGroundItemOptionPacketListener.ts:6-54),
// both through the cmd/server adapter (see
// grounditemlistenerwiring.go); Api.OnGroundItemPickup and
// Api.OnGroundItemClick expose the registrations to content.

package plugins

import (
	"osrs-go-server/internal/game"
)

// GroundItemPickupEvent is the payload of the ground-item
// pickup and click hooks. It mirrors
// PluginGroundItemInteractionEvent (PluginTypes.ts:822-829):
// the player, the ground item stack, its item id, the click
// type (1 for a pickup — ItemOnGroundManager.pickup:236-238 —
// the option index for a click), the tile the click named,
// and the handled flag. A pickup handler claims the pickup
// by setting Handled; a click handler claims by returning
// true (see GroundItemClickHandler).
type GroundItemPickupEvent struct {
	Player       *game.Player
	GroundItem   *game.ItemOnGround
	GroundItemID int
	ClickType    int
	Location     game.Location
	Handled      bool
}

// GroundItemClickEvent is the payload of the onGroundItemClick
// hooks: the same TS event shape as the pickup event (see
// GroundItemPickupEvent), so it is an alias, not a second
// struct.
type GroundItemClickEvent = GroundItemPickupEvent

// GroundItemClickHandler is an onGroundItemClick handler:
// false falls through, any other result claims the click
// (the emit sets Handled). It mirrors the handler shape of
// the onGroundItemClick overload (PluginTypes.ts:1188-1192),
// whose TS handler returns void | boolean — the Go bool is
// the claim, as for NpcClickHandler: a return of exactly
// false falls through and every other return (including
// undefined) claims the event (PluginManager.ts:3067-3070).
type GroundItemClickHandler func(*GroundItemClickEvent) bool

// groundItemClickHook is one onGroundItemClick registration:
// the hook entry plus the ground-item ids and click type it
// covers, in registration order (the Go form of one
// ground-item click binding, keyed itemId:clickType —
// PluginManager.ts:3061-3063).
type groundItemClickHook struct {
	entry     hookEntry[*GroundItemClickEvent]
	itemIDs   map[int]struct{}
	clickType int
}

// --- hookRegistry storage for the ground-item families (see hooks.go) ---

func (r *hookRegistry) addGroundItemPickup(e hookEntry[*GroundItemPickupEvent]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.groundItemPickup = append(r.groundItemPickup, e)
}

func (r *hookRegistry) snapshotGroundItemPickup() []hookEntry[*GroundItemPickupEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]hookEntry[*GroundItemPickupEvent](nil), r.groundItemPickup...)
}

func (r *hookRegistry) addGroundItemClick(e groundItemClickHook) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.groundItemClick = append(r.groundItemClick, e)
}

func (r *hookRegistry) snapshotGroundItemClick(itemID, clickType int) []hookEntry[*GroundItemClickEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var matched []hookEntry[*GroundItemClickEvent]
	for _, hook := range r.groundItemClick {
		if hook.clickType != clickType {
			continue
		}
		if _, ok := hook.itemIDs[itemID]; !ok {
			continue
		}
		matched = append(matched, hook.entry)
	}
	return matched
}

// OnGroundItemPickup registers a pickup hook, mirroring
// onGroundItemPickup (PluginTypes.ts:1193; registration
// PluginManager.ts:4067-4075): the handler claims the pickup
// by setting event.Handled; unclaimed pickups proceed to the
// transfer. The emit runs ALL hooks even after one claims
// the pickup (PluginManager.ts:1908-1913), but the
// registration wrapper skips a hook once the event is
// handled (PluginManager.ts:4072), so a later hook never
// sees a claimed event. A nil handler is ignored silently,
// mirroring the createApi guard (PluginManager.ts:4068).
func (a *Api) OnGroundItemPickup(handler func(*GroundItemPickupEvent)) {
	if handler == nil {
		return
	}
	if !a.canRegister("onGroundItemPickup") {
		return
	}
	a.hub.hooks.addGroundItemPickup(hookEntry[*GroundItemPickupEvent]{pluginName: a.name, handler: func(event *GroundItemPickupEvent) {
		if event == nil || event.Handled || event.Player == nil || event.GroundItem == nil {
			return
		}
		handler(event)
	}})
}

// OnGroundItemClick registers a click hook for itemIDs at
// clickType, mirroring onGroundItemClick
// (PluginTypes.ts:1188-1192; registration
// PluginManager.ts:4040-4065): the hook runs only for the
// registered item ids at the registered click type, and
// claims the click unless the handler returns false. The
// validation mirrors the onNpcClick precedent
// (npcinteraction.go): ids below 0 are dropped with a
// warning, a click type outside 1-5 (the five ground-item
// options) registers nothing, and an empty valid set
// registers nothing. A nil handler is ignored silently,
// mirroring the createApi guard.
func (a *Api) OnGroundItemClick(itemIDs []int, clickType int, handler GroundItemClickHandler) {
	if handler == nil {
		return
	}
	if !a.canRegister("onGroundItemClick") {
		return
	}
	valid := make([]int, 0, len(itemIDs))
	for _, id := range itemIDs {
		if id >= 0 {
			valid = append(valid, id)
		}
	}
	if len(valid) == 0 || clickType < 1 || clickType > 5 {
		if a != nil && a.hub != nil {
			if logger := a.hub.Logger(); logger != nil {
				logger.Printf("[plugins] %s attempted invalid ground-item click hook registration itemIds=%s clickType=%d", a.name, jsonString(itemIDs), clickType)
			}
		}
		return
	}
	if len(valid) != len(itemIDs) {
		if a != nil && a.hub != nil {
			if logger := a.hub.Logger(); logger != nil {
				logger.Printf("[plugins] %s ground-item click hook registration dropped invalid ids (kept %d/%d): itemIds=%s", a.name, len(valid), len(itemIDs), jsonString(itemIDs))
			}
		}
	}
	ids := make(map[int]struct{}, len(valid))
	for _, id := range valid {
		ids[id] = struct{}{}
	}
	a.hub.hooks.addGroundItemClick(groundItemClickHook{
		entry: hookEntry[*GroundItemClickEvent]{pluginName: a.name, handler: func(event *GroundItemClickEvent) {
			if event == nil {
				return
			}
			if handler(event) {
				event.Handled = true
			}
		}},
		itemIDs:   ids,
		clickType: clickType,
	})
}

// EmitGroundItemPickup runs a pickup through the registered
// hooks and reports whether one claimed it, mirroring
// PluginManager.emitGroundItemPickup
// (PluginManager.ts:1908-1913) with label
// "ground_item_pickup": EVERY hook runs (no short-circuit);
// each hook's registration wrapper skips once the event is
// handled. A nil Hub, a Hub without a registry, or a nil
// event returns false (the nil-event guard is Go-only; TS
// has no nil-event equivalent). The production call site is
// the pickup listener's pickup(), through the cmd/server
// adapter.
func (h *Hub) EmitGroundItemPickup(event *GroundItemPickupEvent) bool {
	if h == nil || h.hooks == nil || event == nil {
		return false
	}
	emitHooks(h.Logger(), "ground_item_pickup", h.hooks.snapshotGroundItemPickup(), event)
	return event.Handled
}

// EmitGroundItemClick runs a ground-item click through the
// registered hooks for its (item id, click type) and reports
// whether one claimed it, mirroring
// PluginManager.emitGroundItemInteraction
// (PluginManager.ts:1995-2015) with label
// "ground_item_interaction": the emit short-circuits on
// handled, and a nil event, a missing player or ground item,
// or an already-handled event returns false without running
// any hook. A nil Hub or a Hub without a registry yields
// false. The production call site is the second-option route,
// through the cmd/server adapter.
func (h *Hub) EmitGroundItemClick(event *GroundItemClickEvent) bool {
	if h == nil || h.hooks == nil || event == nil || event.Player == nil || event.GroundItem == nil || event.Handled {
		return false
	}
	return runHandledGate(h.Logger(), "ground_item_interaction", h.hooks.snapshotGroundItemClick(event.GroundItemID, event.ClickType), event,
		func(e *GroundItemClickEvent) bool { return e.Handled })
}

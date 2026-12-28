// Item-on-ground-item hooks: the Go form of the onItemOnGroundItem
// family of PluginApi (PluginTypes.ts:1207) that the engine can fire
// since phase 53: onItemOnGroundItem (plain form only), plus the Hub
// emit EmitItemOnGroundItem. There is NO Api emitItemOnGroundItem
// member in PluginTypes.ts (only emitItemOnObject, at 1407) and no
// createApi passthrough for it, so content registers handlers and
// the listener fires the hub emit; no Api.EmitItemOnGroundItem is
// invented. The same holds for the named form: TS declares only the
// plain overload, so no OnItemOnGroundItemNamed exists.
//
// The family rides the INVENTORY_USE_ON packet (opcode 241), not a
// packet of its own: ClientProtocol.ts:912-925 decodes kind 2 (the
// "ground" target) as an inventory_use_on with a ground target, and
// NetworkBuilder.ts:848-851 dispatches it to
// UseItemPacketListener.itemOnGroundItem
// (UseItemPacketListener.ts:94-113). The Go decode already handles
// kind 2 (protocol.DecodeInventoryUseOn); the listener route lives
// in internal/listeners/useitem.go and the cmd/server adapter in
// objectlistenerwiring.go.
//
// The emit ports PluginManager.emitItemOnGroundItem
// (PluginManager.ts:1946-1961) with label "item_on_ground_item":
// every hook runs in registration order; each hook's registration
// wrapper skips once the event is handled. A nil Hub, a Hub
// without a registry, or a nil event returns false (the nil-event
// guard is Go-only; TS has no nil-event equivalent). The production
// call site is the inventory-use-on listener's item-on-ground-item
// route, through the cmd/server adapter.

package plugins

import (
	"osrs-go-server/internal/game"
)

// PluginItemOnGroundItemEvent is the payload of the
// onItemOnGroundItem hooks. It mirrors
// PluginItemOnGroundItemEvent (PluginTypes.ts:813-820): the
// player, the used inventory item (the inventory stack as it
// stood when the use was clicked — TS captures the Item
// reference; Go carries a value copy, so a handler that mutates
// the item writes it back through the inventory), its id, the
// ground item's id, the ground tile (z is the player's plane),
// and the handled flag. TS carries no inventory slot on this
// event, so Go carries none either.
type PluginItemOnGroundItemEvent struct {
	Player          *game.Player
	InventoryItem   game.Item
	InventoryItemID int
	GroundItemID    int
	Location        game.Location
	Handled         bool
}

// OnItemOnGroundItem registers a plain item-on-ground-item hook,
// mirroring onItemOnGroundItem (PluginTypes.ts:1207). The handler
// claims the use by setting event.Handled; unclaimed uses fall
// through to the next hook in registration order
// (EmitItemOnGroundItem) and, when no hook claims the use, do
// nothing silently — itemOnGroundItem has no fallback message
// (UseItemPacketListener.ts:94-113 ignores the emit's return).
// filter is optional (nil means no filter): a noted restriction
// applies to BOTH ids (PluginManager.ts:4186-4198: the hook is
// skipped when either item's noted state differs from the
// filter). A nil handler is ignored silently, mirroring the
// createApi guard (PluginManager.ts:4186-4188).
func (a *Api) OnItemOnGroundItem(handler func(*PluginItemOnGroundItemEvent), filter *ItemUseFilter) {
	if handler == nil {
		return
	}
	if !a.canRegister("onItemOnGroundItem") {
		return
	}
	noted, _ := itemUseFilterValues(filter)
	a.hub.hooks.addItemOnGroundItem(hookEntry[*PluginItemOnGroundItemEvent]{pluginName: a.name, handler: func(event *PluginItemOnGroundItemEvent) {
		if event == nil || event.Handled || event.Player == nil || event.InventoryItem.ID() < 0 {
			return
		}
		if noted != nil {
			if _, isNoted := a.hub.itemInfo(event.InventoryItemID); isNoted != *noted {
				return
			}
			if _, isNoted := a.hub.itemInfo(event.GroundItemID); isNoted != *noted {
				return
			}
		}
		handler(event)
	}})
}

// EmitItemOnGroundItem runs an item-on-ground-item use through
// the registered hooks and reports whether one claimed it,
// mirroring PluginManager.emitItemOnGroundItem
// (PluginManager.ts:1946-1961) with label "item_on_ground_item":
// every hook runs in registration order; each hook's registration
// wrapper skips once the event is handled. A nil Hub, a Hub
// without a registry, or a nil event returns false (the
// nil-event guard is Go-only; TS has no nil-event equivalent).
//
// The production call site is the inventory-use-on listener's
// item-on-ground-item route. There is no Api emit passthrough:
// PluginTypes.ts declares no emitItemOnGroundItem member (only
// emitItemOnObject, at 1407).
func (h *Hub) EmitItemOnGroundItem(event *PluginItemOnGroundItemEvent) bool {
	if h == nil || h.hooks == nil || event == nil {
		return false
	}
	emitHooks(h.Logger(), "item_on_ground_item", h.hooks.snapshotItemOnGroundItem(), event)
	return event.Handled
}

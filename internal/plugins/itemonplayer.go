// Item-on-player hooks: the Go form of the onItemOnPlayer
// family of PluginApi (PluginTypes.ts:1205) that the engine can
// fire since phase 61: onItemOnPlayer (plain form only), plus
// the Hub emit EmitItemOnPlayer. TS declares only the plain
// overload, so no OnItemOnPlayerNamed exists (the itemonnpc.go
// precedent: the same holds there, PluginTypes.ts:1206).
//
// The family rides the OPPLAYER_U packet (opcode 32) and the
// player kind of INVENTORY_USE_ON (241): ClientProtocol.ts
// decodes item_on_player, and NetworkBuilder.ts dispatches both
// to UseItemPacketListener.itemOnPlayer
// (UseItemPacketListener.ts:131-155). The Go decode already
// handles both (protocol.DecodeItemOnPlayer,
// DecodeInventoryUseOn); the listener route lives in
// internal/listeners/useitem.go and the cmd/server adapter in
// objectlistenerwiring.go.
//
// The emit ports PluginManager.emitItemOnPlayer
// (PluginManager.ts:1939-1944) with label "item_on_player":
// every hook runs in registration order; each hook's
// registration wrapper skips once the event is handled. A nil
// Hub, a Hub without a registry, or a nil event returns false
// (the nil-event guard is Go-only; TS has no nil-event
// equivalent). The production call site is the item-on-player
// listener's arrival closure, through the cmd/server adapter.

package plugins

import (
	"osrs-go-server/internal/game"
)

// PluginItemOnPlayerEvent is the payload of the onItemOnPlayer
// hooks. It mirrors PluginItemOnPlayerEvent
// (PluginTypes.ts:733-743): the player, the target player, the
// target index, the source widget id, the used inventory item
// (the inventory stack as it stood when the use was clicked —
// TS captures the Item reference; Go carries a value copy, so
// a handler that mutates the item writes it back through the
// inventory), its id and slot, and the handled flag.
type PluginItemOnPlayerEvent struct {
	Player      *game.Player
	Target      *game.Player
	TargetIndex int
	InterfaceID int
	Item        game.Item
	ItemID      int
	Slot        int
	Handled     bool
}

// OnItemOnPlayer registers a plain item-on-player hook,
// mirroring onItemOnPlayer (PluginTypes.ts:1205). The handler
// claims the use by setting event.Handled; unclaimed uses fall
// through to the next hook in registration order
// (EmitItemOnPlayer) and, when no hook claims the use, do
// nothing silently — itemOnPlayer has no fallback message
// (UseItemPacketListener.ts:131-155 ignores the emit's
// return). filter is optional (nil means no filter): a noted
// restriction applies to the used item's id
// (PluginManager.ts:4146-4162: the hook is skipped when the
// item's noted state differs from the filter). A nil handler is
// ignored silently, mirroring the createApi guard
// (PluginManager.ts:4146-4148).
func (a *Api) OnItemOnPlayer(handler func(*PluginItemOnPlayerEvent), filter *ItemUseFilter) {
	if handler == nil {
		return
	}
	if !a.canRegister("onItemOnPlayer") {
		return
	}
	noted, _ := itemUseFilterValues(filter)
	a.hub.hooks.addItemOnPlayer(hookEntry[*PluginItemOnPlayerEvent]{pluginName: a.name, handler: func(event *PluginItemOnPlayerEvent) {
		if event == nil || event.Handled || event.Player == nil || event.Target == nil || event.Item.ID() < 0 {
			return
		}
		if noted != nil {
			if _, isNoted := a.hub.itemInfo(event.ItemID); isNoted != *noted {
				return
			}
		}
		handler(event)
	}})
}

// EmitItemOnPlayer runs an item-on-player use through the
// registered hooks and reports whether one claimed it,
// mirroring PluginManager.emitItemOnPlayer
// (PluginManager.ts:1939-1944) with label "item_on_player":
// every hook runs in registration order; each hook's
// registration wrapper skips once the event is handled. A nil
// Hub, a Hub without a registry, or a nil event returns false
// (the nil-event guard is Go-only; TS has no nil-event
// equivalent).
//
// The production call site is the item-on-player listener's
// arrival closure. There is no Api emit passthrough:
// PluginTypes.ts declares no emitItemOnPlayer member (only
// emitItemOnObject, at 1407).
func (h *Hub) EmitItemOnPlayer(event *PluginItemOnPlayerEvent) bool {
	if h == nil || h.hooks == nil || event == nil {
		return false
	}
	emitHooks(h.Logger(), "item_on_player", h.hooks.snapshotItemOnPlayer(), event)
	return event.Handled
}

func (r *hookRegistry) addItemOnPlayer(e hookEntry[*PluginItemOnPlayerEvent]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.itemOnPlayer = append(r.itemOnPlayer, e)
}

func (r *hookRegistry) snapshotItemOnPlayer() []hookEntry[*PluginItemOnPlayerEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]hookEntry[*PluginItemOnPlayerEvent](nil), r.itemOnPlayer...)
}

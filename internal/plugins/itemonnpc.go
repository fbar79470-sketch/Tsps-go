// Item-on-NPC hooks: the Go form of the onItemOnNpc family of
// PluginApi (PluginTypes.ts:1206) that the engine can fire since
// phase 54: onItemOnNpc (plain form only), plus the Hub emit
// EmitItemOnNpc. TS declares only the plain overload, so no
// OnItemOnNpcNamed exists (the itemongrounditem.go precedent:
// the same holds there, PluginTypes.ts:1207).
//
// The family rides the OPNPC_U packet (opcode 36) and the npc
// kind of INVENTORY_USE_ON (241): ClientProtocol.ts:628-635
// decodes item_on_npc, and NetworkBuilder.ts:777-779 / 845
// dispatches both to UseItemPacketListener.itemOnNpc
// (UseItemPacketListener.ts:148-191). The Go decode already
// handles both (protocol.DecodeItemOnNpc, DecodeInventoryUseOn);
// the listener route lives in internal/listeners/useitem.go and
// the cmd/server adapter in objectlistenerwiring.go.
//
// The emit ports PluginManager.emitItemOnNpc
// (PluginManager.ts:1932-1937) with label "item_on_npc": every
// hook runs in registration order; each hook's registration
// wrapper skips once the event is handled. A nil Hub, a Hub
// without a registry, or a nil event returns false (the nil-event
// guard is Go-only; TS has no nil-event equivalent). The
// production call site is the item-on-NPC listener's arrival
// closure, through the cmd/server adapter.

package plugins

import (
	"osrs-go-server/internal/game"
)

// PluginItemOnNpcEvent is the payload of the onItemOnNpc hooks.
// It mirrors PluginItemOnNpcEvent (PluginTypes.ts:744-762): the
// player, the target NPC, the definition this player sees (the
// transform-resolved form — Go carries its name, the
// NpcInteractionEvent precedent: the hub never needs the whole
// Definition), the target NPC's content id, the target index,
// the used inventory item (the inventory stack as it stood when
// the use was clicked — TS captures the Item reference; Go
// carries a value copy, so a handler that mutates the item
// writes it back through the inventory), its id and slot, the
// source widget id, and the handled flag.
type PluginItemOnNpcEvent struct {
	Player         *game.Player
	Target         *game.NPC
	DefinitionName string
	NpcID          int
	TargetIndex    int
	Item           game.Item
	ItemID         int
	Slot           int
	InterfaceID    int
	Handled        bool
}

// OnItemOnNpc registers a plain item-on-NPC hook, mirroring
// onItemOnNpc (PluginTypes.ts:1206). The handler claims the use
// by setting event.Handled; unclaimed uses fall through to the
// next hook in registration order (EmitItemOnNpc) and, when no
// hook claims the use, do nothing silently — itemOnNpc has no
// fallback message (UseItemPacketListener.ts:148-191 ignores
// the emit's return). filter is optional (nil means no filter):
// a noted restriction applies to the used item's id
// (PluginManager.ts:4146-4162: the hook is skipped when the
// item's noted state differs from the filter). A nil handler is
// ignored silently, mirroring the createApi guard
// (PluginManager.ts:4146-4148).
func (a *Api) OnItemOnNpc(handler func(*PluginItemOnNpcEvent), filter *ItemUseFilter) {
	if handler == nil {
		return
	}
	if !a.canRegister("onItemOnNpc") {
		return
	}
	noted, _ := itemUseFilterValues(filter)
	a.hub.hooks.addItemOnNpc(hookEntry[*PluginItemOnNpcEvent]{pluginName: a.name, handler: func(event *PluginItemOnNpcEvent) {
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

// EmitItemOnNpc runs an item-on-NPC use through the registered
// hooks and reports whether one claimed it, mirroring
// PluginManager.emitItemOnNpc (PluginManager.ts:1932-1937) with
// label "item_on_npc": every hook runs in registration order;
// each hook's registration wrapper skips once the event is
// handled. A nil Hub, a Hub without a registry, or a nil event
// returns false (the nil-event guard is Go-only; TS has no
// nil-event equivalent).
//
// The production call site is the item-on-NPC listener's arrival
// closure. There is no Api emit passthrough: PluginTypes.ts
// declares no emitItemOnNpc member (only emitItemOnObject, at
// 1407).
func (h *Hub) EmitItemOnNpc(event *PluginItemOnNpcEvent) bool {
	if h == nil || h.hooks == nil || event == nil {
		return false
	}
	emitHooks(h.Logger(), "item_on_npc", h.hooks.snapshotItemOnNpc(), event)
	return event.Handled
}

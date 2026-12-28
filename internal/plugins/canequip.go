// Equip gates: the onCanEquip / onCanUnequip hub families
// (phase 61). They mirror onCanTeleport (teleport.go) in shape:
// first-answer gates (PluginManager.ts:1627-1637 emitCanEquip,
// 1706-1715 emitCanUnequip; gates.go), so the first non-null
// answer wins and later hooks never run. The emit sites are
// EquipPacketListener.equip (lines 164-167) and .unequip
// (lines 244-247), through the listeners' CanEquipGate /
// CanUnequipGate seams, wired in cmd/server/equipmentwiring.go;
// Hunter's falcon/cormorant blocks are their first consumers.
//
// The event mirrors PluginCanEquipEvent /
// PluginCanUnequipEvent (PluginTypes.ts:522-535): the player,
// the equipment slot, the item being equipped (or the worn
// item being removed), and the allow answer. Allow is a *bool:
// nil is TS null (undecided), non-nil is the hook's answer. A
// hook sets Allow through BoolPtr (gates.go).

package plugins

import (
	"osrs-go-server/internal/game"
)

// CanEquipEvent is the payload of the onCanEquip hooks. It
// mirrors PluginCanEquipEvent (PluginTypes.ts:522-527): the
// player, the equipment slot the item would occupy, the item
// being equipped, and the allow answer (nil undecided).
type CanEquipEvent struct {
	Player *game.Player
	Slot   int
	Item   game.Item
	Allow  *bool
}

// CanUnequipEvent is the payload of the onCanUnequip hooks. It
// mirrors PluginCanUnequipEvent (PluginTypes.ts:529-534): the
// player, the equipment slot the item is worn in, the worn item
// being removed, and the allow answer (nil undecided).
type CanUnequipEvent struct {
	Player *game.Player
	Slot   int
	Item   game.Item
	Allow  *bool
}

// OnCanEquip registers a can-equip hook, mirroring onCanEquip
// (PluginTypes.ts:1135). Hooks run in registration order
// through the first-answer gate (EmitCanEquip): the first
// non-null answer wins and later hooks never run. A nil handler
// is ignored silently, mirroring the createApi guard
// (PluginManager.ts:3581-3593). The stored handler wraps the
// plugin's with the TS guard: an event without a player never
// reaches the plugin's handler.
func (a *Api) OnCanEquip(handler func(*CanEquipEvent)) {
	if handler == nil {
		return
	}
	if !a.canRegister("onCanEquip") {
		return
	}
	a.hub.hooks.addCanEquip(hookEntry[*CanEquipEvent]{pluginName: a.name, handler: func(event *CanEquipEvent) {
		if event == nil || event.Player == nil {
			return
		}
		handler(event)
	}})
}

// OnCanUnequip registers a can-unequip hook, mirroring
// onCanUnequip (PluginTypes.ts:1143). The contract is the
// first-answer gate, as for OnCanEquip.
func (a *Api) OnCanUnequip(handler func(*CanUnequipEvent)) {
	if handler == nil {
		return
	}
	if !a.canRegister("onCanUnequip") {
		return
	}
	a.hub.hooks.addCanUnequip(hookEntry[*CanUnequipEvent]{pluginName: a.name, handler: func(event *CanUnequipEvent) {
		if event == nil || event.Player == nil {
			return
		}
		handler(event)
	}})
}

// EmitCanEquip runs the onCanEquip hooks in registration order
// through the first-answer gate and returns the first non-null
// answer: false denies, true allows, nil is no opinion (TS
// null — the caller keeps its own default, which is to
// proceed). A nil Hub or a Hub without a registry is a no-op
// returning nil. This is an emit, not a registration: it has
// no load-phase gate.
func (h *Hub) EmitCanEquip(player *game.Player, slot int, item game.Item) *bool {
	if h == nil || h.hooks == nil {
		return nil
	}
	event := &CanEquipEvent{Player: player, Slot: slot, Item: item}
	return runFirstAnswerGate(h.Logger(), "can_equip", h.hooks.snapshotCanEquip(), event,
		func(e *CanEquipEvent) *bool { return e.Allow })
}

// EmitCanUnequip runs the onCanUnequip hooks in registration
// order through the first-answer gate and returns the first
// non-null answer: false denies, true allows, nil is no
// opinion (TS null — the caller proceeds). A nil Hub or a Hub
// without a registry is a no-op returning nil.
func (h *Hub) EmitCanUnequip(player *game.Player, slot int, item game.Item) *bool {
	if h == nil || h.hooks == nil {
		return nil
	}
	event := &CanUnequipEvent{Player: player, Slot: slot, Item: item}
	return runFirstAnswerGate(h.Logger(), "can_unequip", h.hooks.snapshotCanUnequip(), event,
		func(e *CanUnequipEvent) *bool { return e.Allow })
}

func (r *hookRegistry) addCanEquip(e hookEntry[*CanEquipEvent]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.canEquip = append(r.canEquip, e)
}

func (r *hookRegistry) snapshotCanEquip() []hookEntry[*CanEquipEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]hookEntry[*CanEquipEvent](nil), r.canEquip...)
}

func (r *hookRegistry) addCanUnequip(e hookEntry[*CanUnequipEvent]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.canUnequip = append(r.canUnequip, e)
}

func (r *hookRegistry) snapshotCanUnequip() []hookEntry[*CanUnequipEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]hookEntry[*CanUnequipEvent](nil), r.canUnequip...)
}

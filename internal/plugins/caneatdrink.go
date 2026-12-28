// Eat/drink gates: the onCanEat / onCanDrink hub families
// (phase 69). They mirror onCanEquip (canequip.go) in shape:
// first-answer gates (PluginManager.ts:1404-1416 emitCanEat,
// 1442-1454 emitCanDrink; gates.go), so the first non-null
// answer wins and later hooks never run. The emit sites are
// the Food and Potions content (Food.plugin.js mayEat,
// Potions.plugin.js canDrink/canEat), through Api.EmitCanEat
// and Api.EmitCanDrink; duel/minigame restrictions are their
// future consumers.
//
// The event mirrors PluginCanEatEvent / PluginCanDrinkEvent
// (PluginTypes.ts:398-402, 411-415): the player, the item id,
// and the allow answer. Allow is a *bool: nil is TS null
// (undecided), non-nil is the hook's answer. A hook sets Allow
// through BoolPtr (gates.go).

package plugins

import (
	"osrs-go-server/internal/game"
)

// CanEatEvent is the payload of the onCanEat hooks. It mirrors
// PluginCanEatEvent (PluginTypes.ts:398-402): the player, the
// item id being eaten, and the allow answer (nil undecided).
type CanEatEvent struct {
	Player *game.Player
	ItemID int
	Allow  *bool
}

// CanDrinkEvent is the payload of the onCanDrink hooks. It
// mirrors PluginCanDrinkEvent (PluginTypes.ts:411-415): the
// player, the item id being drunk, and the allow answer (nil
// undecided).
type CanDrinkEvent struct {
	Player *game.Player
	ItemID int
	Allow  *bool
}

// OnCanEat registers a can-eat hook, mirroring onCanEat
// (PluginTypes.ts:1112). Hooks run in registration order
// through the first-answer gate (EmitCanEat): the first
// non-null answer wins and later hooks never run. A nil
// handler is ignored silently, mirroring the createApi guard
// (PluginManager.ts:3545-3557). The stored handler wraps the
// plugin's with the TS guard: an event without a player never
// reaches the plugin's handler.
func (a *Api) OnCanEat(handler func(*CanEatEvent)) {
	if handler == nil {
		return
	}
	if !a.canRegister("onCanEat") {
		return
	}
	a.hub.hooks.addCanEat(hookEntry[*CanEatEvent]{pluginName: a.name, handler: func(event *CanEatEvent) {
		if event == nil || event.Player == nil {
			return
		}
		handler(event)
	}})
}

// OnCanDrink registers a can-drink hook, mirroring onCanDrink
// (PluginTypes.ts:1116). The contract is the first-answer
// gate, as for OnCanEat.
func (a *Api) OnCanDrink(handler func(*CanDrinkEvent)) {
	if handler == nil {
		return
	}
	if !a.canRegister("onCanDrink") {
		return
	}
	a.hub.hooks.addCanDrink(hookEntry[*CanDrinkEvent]{pluginName: a.name, handler: func(event *CanDrinkEvent) {
		if event == nil || event.Player == nil {
			return
		}
		handler(event)
	}})
}

// EmitCanEat runs the onCanEat hooks in registration order
// through the first-answer gate and returns the first non-null
// answer: false denies, true allows, nil is no opinion (TS
// null — the caller keeps its own default, which is to
// proceed). A nil Hub or a Hub without a registry is a no-op
// returning nil. This is an emit, not a registration: it has
// no load-phase gate.
func (h *Hub) EmitCanEat(player *game.Player, itemID int) *bool {
	if h == nil || h.hooks == nil {
		return nil
	}
	event := &CanEatEvent{Player: player, ItemID: itemID}
	return runFirstAnswerGate(h.Logger(), "can_eat", h.hooks.snapshotCanEat(), event,
		func(e *CanEatEvent) *bool { return e.Allow })
}

// EmitCanDrink runs the onCanDrink hooks in registration order
// through the first-answer gate and returns the first non-null
// answer: false denies, true allows, nil is no opinion (TS
// null — the caller proceeds). A nil Hub or a Hub without a
// registry is a no-op returning nil.
func (h *Hub) EmitCanDrink(player *game.Player, itemID int) *bool {
	if h == nil || h.hooks == nil {
		return nil
	}
	event := &CanDrinkEvent{Player: player, ItemID: itemID}
	return runFirstAnswerGate(h.Logger(), "can_drink", h.hooks.snapshotCanDrink(), event,
		func(e *CanDrinkEvent) *bool { return e.Allow })
}

// EmitCanEat is the Api form of Hub.EmitCanEat, mirroring the
// PluginApi emitCanEat member (PluginTypes.ts:1395;
// PluginManager.ts:4687).
func (a *Api) EmitCanEat(player *game.Player, itemID int) *bool {
	if a == nil || a.hub == nil {
		return nil
	}
	return a.hub.EmitCanEat(player, itemID)
}

// EmitCanDrink is the Api form of Hub.EmitCanDrink, mirroring
// the PluginApi emitCanDrink member (PluginTypes.ts:1396;
// PluginManager.ts:4688).
func (a *Api) EmitCanDrink(player *game.Player, itemID int) *bool {
	if a == nil || a.hub == nil {
		return nil
	}
	return a.hub.EmitCanDrink(player, itemID)
}

func (r *hookRegistry) addCanEat(e hookEntry[*CanEatEvent]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.canEat = append(r.canEat, e)
}

func (r *hookRegistry) snapshotCanEat() []hookEntry[*CanEatEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]hookEntry[*CanEatEvent](nil), r.canEat...)
}

func (r *hookRegistry) addCanDrink(e hookEntry[*CanDrinkEvent]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.canDrink = append(r.canDrink, e)
}

func (r *hookRegistry) snapshotCanDrink() []hookEntry[*CanDrinkEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]hookEntry[*CanDrinkEvent](nil), r.canDrink...)
}

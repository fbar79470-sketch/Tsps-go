// Bank-item gate: the onCanBankItem hub family (phase 62).
// It mirrors onCanEquip (canequip.go) in shape: a
// first-answer gate (PluginManager.ts:1524-1532
// emitCanBankItem; gates.go), so the first non-null answer
// wins and later hooks never run. The emit sites are the
// bank deposits (Bank.ts:396 deposit, 447
// depositFromSlots, 722 depositDragged, and depositItems),
// through the game package's CanBankItemGate seam, wired in
// cmd/server; the port tasks' cargo block is its first
// consumer (Cargo.PortTasks.js canBankCargo), and the
// crew's Bank-cargo job queries it quietly
// (BankCargo.Crew.js:63).
//
// The event mirrors PluginCanBankItemEvent
// (PluginTypes.ts:463-469): the player, the item being
// deposited, the allow answer, and the quiet flag (a
// policy query: refuse without telling the player why).
// Allow is a *bool: nil is TS null (undecided), non-nil is
// the hook's answer. A hook sets Allow through BoolPtr
// (gates.go).

package plugins

import (
	"osrs-go-server/internal/game"
)

// CanBankItemEvent is the payload of the onCanBankItem
// hooks. It mirrors PluginCanBankItemEvent
// (PluginTypes.ts:463-469).
type CanBankItemEvent struct {
	Player *game.Player
	Item   game.Item
	Allow  *bool
	// Quiet marks a policy query (e.g. the crew's
	// Bank-cargo): refuse without telling the player why.
	Quiet bool
}

// OnCanBankItem registers a can-bank-item hook, mirroring
// onCanBankItem (PluginTypes.ts:1123). Hooks run in
// registration order through the first-answer gate
// (EmitCanBankItem): the first non-null answer wins and
// later hooks never run. A nil handler is ignored
// silently, mirroring the createApi guard
// (PluginManager.ts:3757-3763). The stored handler wraps
// the plugin's with the TS guard: an event without a
// player never reaches the plugin's handler.
func (a *Api) OnCanBankItem(handler func(*CanBankItemEvent)) {
	if handler == nil {
		return
	}
	if !a.canRegister("onCanBankItem") {
		return
	}
	a.hub.hooks.addCanBankItem(hookEntry[*CanBankItemEvent]{pluginName: a.name, handler: func(event *CanBankItemEvent) {
		if event == nil || event.Player == nil {
			return
		}
		handler(event)
	}})
}

// EmitCanBankItem runs the onCanBankItem hooks in
// registration order through the first-answer gate and
// returns the first non-null answer: false denies, true
// allows, nil is no opinion (TS null — the caller keeps
// its own default, which is to proceed). A nil Hub or a
// Hub without a registry is a no-op returning nil. This is
// an emit, not a registration: it has no load-phase gate.
func (h *Hub) EmitCanBankItem(player *game.Player, item game.Item, quiet bool) *bool {
	if h == nil || h.hooks == nil {
		return nil
	}
	event := &CanBankItemEvent{Player: player, Item: item, Quiet: quiet}
	return runFirstAnswerGate(h.Logger(), "can_bank_item", h.hooks.snapshotCanBankItem(), event,
		func(e *CanBankItemEvent) *bool { return e.Allow })
}

// EmitCanBankItem runs the onCanBankItem hooks and returns
// the first non-null answer, mirroring the PluginApi
// emitCanBankItem member (PluginTypes.ts:1398) and its
// createApi passthrough (PluginManager.ts:4690). It
// delegates to Hub.EmitCanBankItem. A nil Api or a nil hub
// yields nil.
func (a *Api) EmitCanBankItem(player *game.Player, item game.Item, quiet bool) *bool {
	if a == nil || a.hub == nil {
		return nil
	}
	return a.hub.EmitCanBankItem(player, item, quiet)
}

// --- hookRegistry storage for the onCanBankItem family ---

func (r *hookRegistry) addCanBankItem(e hookEntry[*CanBankItemEvent]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.canBankItem = append(r.canBankItem, e)
}

func (r *hookRegistry) snapshotCanBankItem() []hookEntry[*CanBankItemEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	matched := make([]hookEntry[*CanBankItemEvent], len(r.canBankItem))
	copy(matched, r.canBankItem)
	return matched
}

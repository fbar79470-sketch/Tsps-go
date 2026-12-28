package plugins

import "osrs-go-server/internal/game"

// The can-bank gate (Phase 88 batch 2, BankPin):
// onCanBank / emitCanBank (PluginTypes.ts:455-460,
// PluginManager.ts:1510-1522). First decided answer wins;
// nil is undecided (banking proceeds). The bank-open emit
// site is game.bankOpen through the game package's
// CanBankGate seam, wired in cmd/server.

// CanBankEvent is PluginCanBankEvent: Source names who
// asks ("open" for Bank.open, "deposit-box", ...; ""
// for any other check).
type CanBankEvent struct {
	Player *game.Player
	Allow  *bool
	Source string
}

// OnCanBank registers a can-bank handler.
func (a *Api) OnCanBank(handler func(*CanBankEvent)) {
	if handler == nil || !a.canRegister("onCanBank") {
		return
	}
	a.hub.hooks.addCanBank(hookEntry[*CanBankEvent]{pluginName: a.name, handler: func(event *CanBankEvent) {
		if event == nil || event.Player == nil {
			return
		}
		handler(event)
	}})
}

// EmitCanBank runs the can-bank gate for a plugin
// (api.emitCanBank).
func (a *Api) EmitCanBank(player *game.Player, source string) *bool {
	if a == nil || a.hub == nil {
		return nil
	}
	return a.hub.EmitCanBank(player, source)
}

// EmitCanBank runs the can-bank gate: the first decided
// answer, or nil when no hook decides.
func (h *Hub) EmitCanBank(player *game.Player, source string) *bool {
	if h == nil || h.hooks == nil || player == nil {
		return nil
	}
	event := &CanBankEvent{Player: player, Source: source}
	return runFirstAnswerGate(h.Logger(), "can_bank", h.hooks.snapshotCanBank(), event,
		func(e *CanBankEvent) *bool { return e.Allow })
}

func (r *hookRegistry) addCanBank(e hookEntry[*CanBankEvent]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.canBank = append(r.canBank, e)
}

func (r *hookRegistry) snapshotCanBank() []hookEntry[*CanBankEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	matched := make([]hookEntry[*CanBankEvent], len(r.canBank))
	copy(matched, r.canBank)
	return matched
}

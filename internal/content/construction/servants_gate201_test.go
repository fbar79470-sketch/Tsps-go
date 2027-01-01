package construction

import (
	"testing"

	"osrs-go-server/internal/plugins"
)

// Phase 201: servant banking asks the hub can-bank gates,
// so a denying gate (BankPin) actually refuses.
func TestServantBankGates201(t *testing.T) {
	p, _ := c1TestPlayer("ServantGate201")
	var api *plugins.Api
	deny := false
	hub := plugins.NewHub([]plugins.Plugin{{
		Name: "ServantGate201",
		Register: func(a *plugins.Api) {
			api = a
			a.OnCanBank(func(event *plugins.CanBankEvent) {
				if deny {
					no := false
					event.Allow = &no
				}
			})
			a.OnCanBankItem(func(event *plugins.CanBankItemEvent) {
				if deny {
					no := false
					event.Allow = &no
				}
			})
		},
	}}, plugins.HubOptions{})
	hub.Load()
	s := &shared{api: api}
	if !s.canBank(p) || s.bankRefusesItem(p, 995) {
		t.Fatal("undecided gate should pass")
	}
	deny = true
	if s.canBank(p) {
		t.Fatal("denying can-bank gate bypassed")
	}
	if !s.bankRefusesItem(p, 995) {
		t.Fatal("denying can-bank-item gate bypassed")
	}
}

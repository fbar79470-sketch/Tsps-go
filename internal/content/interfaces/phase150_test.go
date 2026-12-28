package interfaces

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The price checker refuses to open while fighting something
// alive, and opens once the fight is over.
func TestPriceCheckerRefusesInCombat(t *testing.T) {
	batch4Reset(t)
	hub := batch4Hub(t)
	p, sess := testPlayer()
	p.GetCombat()
	npc := game.NewNPC(1, game.Location{X: 3201, Y: 3200})
	npc.GetCombat()
	npc.SetRegistered(true)
	npc.SetHitpoints(10)
	p.GetCombat().SetTarget(&npc.Mobile)
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: priceCheckerOpenButton, Action: 1,
	})
	if len(sess.ifaceOpens) != 0 {
		t.Fatalf("opened in combat: %v", sess.ifaceOpens)
	}
	if lastMessage(sess) != "You cannot open the price checker screen while in combat." {
		t.Fatalf("message = %q", lastMessage(sess))
	}
	p.GetCombat().SetTarget(nil)
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: priceCheckerOpenButton, Action: 1,
	})
	if len(sess.ifaceOpens) != 1 {
		t.Fatalf("did not open after fight: %v", sess.ifaceOpens)
	}
}

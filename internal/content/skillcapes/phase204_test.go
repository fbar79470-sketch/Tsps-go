package skillcapes

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 204 gap fix: skillcapes:buy/-hood (the Mudfoot's
// Big Adventure Defence-cape dialogue options).

func TestSkillcapeBuyHoodEvents204(t *testing.T) {
	s := newState()
	defence := capeBySkill["DEFENCE"]

	// No 99: refused, coins kept.
	p := newCapeTestPlayer()
	set99s(p, "ATTACK")
	giveItem(p, game.CoinsItemID, 99000)
	s.buyEvent(map[string]any{"player": p, "skill": "DEFENCE"})
	if p.Inventory().ContainsNumber(defence.Cape) || coins(p) != 99000 {
		t.Fatal("cape sold without 99 Defence")
	}

	// 99 + coins: cape and hood, coins taken.
	set99s(p, "DEFENCE")
	req := map[string]any{"player": p, "skill": "DEFENCE"}
	s.buyEvent(req)
	if req["handled"] != true ||
		!p.Inventory().ContainsNumber(defence.Cape) ||
		!p.Inventory().ContainsNumber(defence.Hood) ||
		coins(p) != 0 {
		t.Fatalf("buy failed: handled=%v coins=%d", req["handled"], coins(p))
	}

	// Hood reissue for an owner; refused without the cape.
	p.Inventory().DeleteNumber(defence.Hood, 1)
	hood := map[string]any{"player": p, "skill": "defence"}
	s.hoodEvent(hood)
	if hood["handled"] != true ||
		!p.Inventory().ContainsNumber(defence.Hood) {
		t.Fatal("hood not reissued to cape owner")
	}
	other := newCapeTestPlayer()
	set99s(other, "DEFENCE")
	s.hoodEvent(map[string]any{"player": other, "skill": "DEFENCE"})
	if other.Inventory().ContainsNumber(defence.Hood) {
		t.Fatal("hood given without the cape")
	}
}

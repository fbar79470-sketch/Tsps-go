package construction

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"testing"
)

// ---- tip jar ----

func TestTipJarEmpty(t *testing.T) {
	s, _ := c1TestShared(t)
	p, sess := c1TestPlayer("TipOwner")
	c1House(t, s, p, "SKILL_HALL", map[string]string{"jar": "TIP_JAR"})
	jarID := c1ObjectID(s, "TIP_JAR")
	if jarID == 0 {
		t.Skip("TIP_JAR has no loc id")
	}
	if !s.tipJarUse(c1ObjEvent(p, jarID, "Use")) {
		t.Fatal("tipJarUse should claim the jar")
	}
	if !sess.hasMessage("Your tip jar is empty.") {
		t.Errorf("messages = %v; want the empty-jar line", sess.messages)
	}
}

func TestTipJarTip(t *testing.T) {
	s, _ := c1TestShared(t)
	owner, _ := c1TestPlayer("TipOwner2")
	guest, _ := c1TestPlayer("TipGuest")
	house := c1House(t, s, owner, "SKILL_HALL", map[string]string{"jar": "TIP_JAR"})
	setActiveHouse(guest, house)
	t.Cleanup(func() { setActiveHouse(guest, nil) })
	coins := s.objID("coins", "Coins")
	if coins == 0 {
		t.Skip("coins did not resolve")
	}
	guest.Inventory().Adds(coins, 1000)
	// Tip directly (the amount prompt is bypassed here).
	s.tipJarTip(guest, house, 250)
	state := tipJarOf(house.Save)
	if state.Coins != 250 {
		t.Errorf("jar coins = %d; want 250", state.Coins)
	}
	if got := guest.Inventory().GetAmount(coins); got != 750 {
		t.Errorf("guest coins = %d; want 750", got)
	}
}

func TestTipJarIronmanFailsClosed(t *testing.T) {
	s, _ := c1TestShared(t)
	// With no ironman:mode producer the mode stays "none",
	// so the player is treated as non-ironman.
	p, _ := c1TestPlayer("TipIron")
	if s.isIronman(p) {
		t.Error("isIronman should be false with no producer")
	}
}

func TestTipJarBankOnLogout(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("TipBank")
	house := c1House(t, s, p, "SKILL_HALL", map[string]string{"jar": "TIP_JAR"})
	saveTipJar(house.Save, tipJarState{Coins: 500, BankOnLogout: true})
	s.tipJarLogout(&plugins.PlayerLogoutEvent{Player: p})
	state := tipJarOf(house.Save)
	if state.Coins != 0 {
		t.Errorf("jar coins after logout bank = %d; want 0", state.Coins)
	}
	bank := p.Bank(game.BankGetTabForItem(p, s.objID("coins", "Coins")))
	if bank == nil || bank.GetAmount(s.objID("coins", "Coins")) < 500 {
		t.Error("the jar's coins should be banked on logout")
	}
}

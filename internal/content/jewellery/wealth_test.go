package jewellery

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestWealthImbueAndDeath(t *testing.T) {
	p, s := player()
	p.Inventory().Adds(11980, 1) // ring of wealth (5)
	p.Inventory().Adds(ringOfWealthScrollID, 1)
	ev := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: ringOfWealthScrollID, UsedItemSlot: 1,
		UsedWithItemID: 11980, UsedWithItemSlot: 0,
	}
	handleWealthImbue(ev)
	if ev.Handled || !s.has("You need 50,000 coins") {
		t.Fatalf("poor imbue handled=%v msgs=%v", ev.Handled, s.messages)
	}
	p.Inventory().Adds(coinsID, imbueCostCoins)
	handleWealthImbue(ev)
	if !ev.Handled || !p.Inventory().Contains(20786) ||
		p.Inventory().Contains(ringOfWealthScrollID) ||
		p.Inventory().GetAmount(coinsID) != 0 || !s.has("You imbue your ring of wealth.") {
		t.Fatalf("imbue inv=%v msgs=%v", p.Inventory().GetValidItems(), s.messages)
	}
	// Death: imbued -> unimbued + coins in ExtraDrops (PvM).
	dev := &plugins.PlayerDeathItemDropEvent{
		Player: p, Item: game.NewItem(20786, 1), Kept: true,
	}
	removeWealthImbueOnDeath(dev)
	if dev.Item.ID() != 11980 || len(dev.ExtraDrops) != 1 ||
		dev.ExtraDrops[0].ID() != coinsID || dev.ExtraDrops[0].Amount() != imbueCostCoins {
		t.Fatalf("death dev=%+v", dev)
	}
	// PvP: killer takes the coins.
	killer, _ := player()
	dev2 := &plugins.PlayerDeathItemDropEvent{
		Player: p, Killer: killer, Item: game.NewItem(12785, 1),
	}
	removeWealthImbueOnDeath(dev2)
	if dev2.Item.ID() != 2572 || killer.Inventory().GetAmount(coinsID) != imbueCostCoins ||
		len(dev2.ExtraDrops) != 0 {
		t.Fatalf("pvp death dev=%+v killerCoins=%d", dev2, killer.Inventory().GetAmount(coinsID))
	}
}

func TestLightbearerRestoreAndSwap(t *testing.T) {
	tm := game.NewTaskManager()
	game.SetSpecialRestoreTasks(tm)
	t.Cleanup(func() { game.SetSpecialRestoreTasks(nil) })
	p, _ := player()
	p.GetCombat().SetSpecialPercentage(50)
	if game.SpecialRestoreDelayFor(&p.Mobile) != 50 {
		t.Fatal("no ring delay != 50")
	}
	rememberLightbearer(p)
	if !game.EnsureSpecialRestore(&p.Mobile) {
		t.Fatal("restore not started")
	}
	if got := game.SpecialRestoreTicksRemaining(&p.Mobile); got != 50 {
		t.Fatalf("remaining = %d, want 50", got)
	}
	// Ring on with >25 left: restart at 25.
	p.Equipment().Set(game.RingSlot, game.NewItem(game.LightbearerID, 1))
	if game.SpecialRestoreDelayFor(&p.Mobile) != 25 {
		t.Fatal("worn delay != 25")
	}
	restartLightbearerTimer(p)
	if got := game.SpecialRestoreTicksRemaining(&p.Mobile); got != 25 {
		t.Fatalf("after swap-on remaining = %d, want 25", got)
	}
	// 25 ticks: +10%, repeat stays 25 while worn.
	for i := int64(1); i <= 25; i++ {
		tm.Process(i)
	}
	if p.GetCombat().SpecialPercentage() != 60 {
		t.Fatalf("energy = %d, want 60", p.GetCombat().SpecialPercentage())
	}
	// Ring off: always restart full 50.
	p.Equipment().Set(game.RingSlot, game.NewItem(-1, 0))
	restartLightbearerTimer(p)
	if got := game.SpecialRestoreTicksRemaining(&p.Mobile); got != 50 {
		t.Fatalf("after swap-off remaining = %d, want 50", got)
	}
}

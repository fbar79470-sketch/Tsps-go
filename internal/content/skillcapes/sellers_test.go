package skillcapes

// Tests for Sellers + Trimming, mirroring upstream
// tests/skillcapes.test.cjs where it covers them (master
// sale, Master Crafter lines, Captain Harlan, shop copies,
// trimming, Brother Jered).

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// sellerDefinition is a master NPC definition by name.
type sellerDefinition struct{ name string }

func (d sellerDefinition) ID() int            { return 0 }
func (d sellerDefinition) Name() string       { return d.name }
func (d sellerDefinition) Actions() []string  { return []string{"Talk-to"} }
func (d sellerDefinition) Size() int          { return 1 }
func (d sellerDefinition) IsAttackable() bool { return false }

func sellerConditionFor(s *state, p *game.Player, master, text string) *bool {
	return s.sellerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{
			Player: p, Definition: sellerDefinition{master},
		},
		Text: text,
	})
}

func TestMastersSellCapeAndHood(t *testing.T) {
	s := newState()
	mining := capeBySkill["MINING"]

	one := newCapeTestPlayer()
	set99s(one, "MINING")
	giveItem(one, game.CoinsItemID, 99000)
	if got := sellerConditionFor(s, one, "Gadrin", "If the player has 99 Mining:"); got == nil || !*got {
		t.Errorf("has 99 Mining = %v, want true", got)
	}
	if got := sellerConditionFor(s, one, "Gadrin", "If the player has at least 99,000 coins and enough inventory space:"); got == nil || !*got {
		t.Errorf("coins+space = %v, want true", got)
	}
	if got := sellerConditionFor(s, one, "Gadrin", "If the player does not have at least 99,000 coins:"); got == nil || *got {
		t.Errorf("does not have coins = %v, want false", got)
	}
	action := &game.NpcDialogueActionEvent{
		Player: one, DefinitionName: "Gadrin", Text: "a Mining cape and hood",
	}
	s.sellerAction(action)
	if !one.Inventory().ContainsNumber(mining.Cape) {
		t.Error("buyer should hold the mining cape")
	}
	if !one.Inventory().ContainsNumber(mining.Hood) {
		t.Error("buyer should hold the mining hood")
	}
	if coins(one) != 0 {
		t.Errorf("coins after sale = %d, want 0", coins(one))
	}
	if !action.Handled {
		t.Error("hand-out action should be handled")
	}

	// Trimmed with a second 99.
	two := newCapeTestPlayer()
	set99s(two, "MINING", "COOKING")
	giveItem(two, game.CoinsItemID, 100000)
	s.sellerAction(&game.NpcDialogueActionEvent{
		Player: two, DefinitionName: "Gadrin", Text: "a Mining cape and hood",
	})
	if !two.Inventory().ContainsNumber(mining.Trimmed) {
		t.Error("second 99 should sell the trimmed cape")
	}

	// Poor: refused, coins untouched.
	poor := newCapeTestPlayer()
	set99s(poor, "MINING")
	giveItem(poor, game.CoinsItemID, 5)
	if got := sellerConditionFor(s, poor, "Gadrin", "If the player does not have at least 99,000 coins:"); got == nil || !*got {
		t.Errorf("poor does-not-have = %v, want true", got)
	}
	if s.sell(poor, mining) {
		t.Error("sell to a poor player should refuse")
	}
	if coins(poor) != 5 || poor.Inventory().ContainsNumber(mining.Cape) {
		t.Error("refused sale should change nothing")
	}

	// Full inventory (coins not exactly the price, so no slot
	// frees): refused.
	full := newCapeTestPlayer()
	set99s(full, "MINING")
	giveItem(full, game.CoinsItemID, 100000)
	for full.Inventory().GetFreeSlots() > 1 {
		giveItem(full, mining.Hood, 1)
	}
	if hasRoom(full) {
		t.Fatal("one free slot with spare coins should not fit cape+hood")
	}
	if s.sell(full, mining) {
		t.Error("sell without room should refuse")
	}
	// Exactly the price in coins frees the coin slot.
	exact := newCapeTestPlayer()
	set99s(exact, "MINING")
	giveItem(exact, game.CoinsItemID, price)
	for exact.Inventory().GetFreeSlots() > 1 {
		giveItem(exact, mining.Hood, 1)
	}
	if !hasRoom(exact) {
		t.Error("exact-price coins should free a slot for cape+hood")
	}
	if !s.sell(exact, mining) {
		t.Error("exact-price sale should succeed")
	}
}

func TestMasterCrafterLines(t *testing.T) {
	s := newState()
	crafting := capeBySkill["CRAFTING"]
	sale := "Excellent! Wear that cape with pride my friend."
	buyer := newCapeTestPlayer()
	set99s(buyer, "CRAFTING")
	giveItem(buyer, game.CoinsItemID, 99000)
	s.sellerLine(&game.NpcDialogueLineEvent{
		Player: buyer, DefinitionName: "Master Crafter", Text: "Not the sale line",
	})
	if coins(buyer) != 99000 {
		t.Fatal("non-sale line should not sell")
	}
	s.sellerLine(&game.NpcDialogueLineEvent{
		Player: buyer, DefinitionName: "Master Crafter", Text: sale,
	})
	if coins(buyer) != 0 || !buyer.Inventory().ContainsNumber(crafting.Cape) ||
		!buyer.Inventory().ContainsNumber(crafting.Hood) {
		t.Error("sale line should sell cape and hood for 99,000")
	}

	hood := "Most certainly, and free of charge!"
	another := newCapeTestPlayer()
	set99s(another, "CRAFTING")
	s.sellerLine(&game.NpcDialogueLineEvent{
		Player: another, DefinitionName: "Master Crafter", Text: hood,
	})
	if another.Inventory().ContainsNumber(crafting.Hood) {
		t.Error("hood line without the cape should give nothing")
	}
	giveItem(another, crafting.Cape, 1)
	s.sellerLine(&game.NpcDialogueLineEvent{
		Player: another, DefinitionName: "Master Crafter", Text: hood,
	})
	if !another.Inventory().ContainsNumber(crafting.Hood) {
		t.Error("hood line with the cape should reissue the hood")
	}
}

func TestSellerVariants(t *testing.T) {
	s := newState()
	variant := func(p *game.Player, master string) string {
		choice := s.sellerVariant(&plugins.NpcDialogueContext{
			Player: p, Definition: sellerDefinition{master},
		})
		if choice == nil {
			return ""
		}
		return choice.Variant
	}
	buyer := newCapeTestPlayer()
	set99s(buyer, "DEFENCE")
	giveItem(buyer, game.CoinsItemID, 99000)
	if got := variant(buyer, "Captain Harlan"); got != "with-99-defence" {
		t.Errorf("Harlan variant = %q, want with-99-defence", got)
	}
	s.sellerAction(&game.NpcDialogueActionEvent{
		Player: buyer, DefinitionName: "Captain Harlan", Text: "a Defence cape and hood",
	})
	if !buyer.Inventory().ContainsNumber(capeBySkill["DEFENCE"].Cape) {
		t.Error("Harlan should sell the defence cape")
	}
	woodcutter := newCapeTestPlayer()
	set99s(woodcutter, "WOODCUTTING")
	if got := variant(woodcutter, "Wilfred"); got != "99-woodcutting" {
		t.Errorf("Wilfred variant = %q, want 99-woodcutting", got)
	}
	// Without 99: Sloane names a without-99 variant, Ajjat
	// does not (no answer, transcript default plays).
	novice := newCapeTestPlayer()
	set99s(novice)
	if got := variant(novice, "Sloane"); got != "dialogue-without-99-strength" {
		t.Errorf("Sloane without 99 = %q", got)
	}
	if got := variant(novice, "Ajjat"); got != "" {
		t.Errorf("Ajjat without 99 = %q, want no answer", got)
	}
	// Sailing: bought variant after the first purchase.
	sailor := newCapeTestPlayer()
	set99s(sailor, "SAILING")
	if got := variant(sailor, "Brass Hand Harry"); got != "initial-99-dialogue" {
		t.Errorf("Harry before buying = %q", got)
	}
	giveItem(sailor, game.CoinsItemID, 99000)
	if !s.sell(sailor, capeBySkill["SAILING"]) {
		t.Fatal("sailing sale should succeed")
	}
	if sailor.GetAttribute(sailingPurchasedAttr) != true {
		t.Error("sailing purchase should set the attribute")
	}
	if got := variant(sailor, "Brass Hand Harry"); got != "standard-dialogue-after-buying-a-sailing-skillcape" {
		t.Errorf("Harry after buying = %q", got)
	}
}

func TestHoodReclaimRepeatGuard(t *testing.T) {
	s := newState()
	cycle := int64(100)
	s.cycleFn = func() int64 { return cycle }
	p := newCapeTestPlayer()
	set99s(p, "MINING")
	giveItem(p, capeBySkill["MINING"].Cape, 1)
	action := func() {
		s.sellerAction(&game.NpcDialogueActionEvent{
			Player: p, DefinitionName: "Gadrin", Text: "a Mining hood",
		})
	}
	action()
	action() // narrated repeat inside the guard window
	if got := p.Inventory().GetAmount(capeBySkill["MINING"].Hood); got != 1 {
		t.Errorf("hoods = %d, want 1 inside the repeat window", got)
	}
	cycle += hoodRepeatTicks
	action()
	if got := p.Inventory().GetAmount(capeBySkill["MINING"].Hood); got != 2 {
		t.Errorf("hoods = %d, want 2 after the window", got)
	}
	// No free slot: no hood, and the guard is not armed.
	full := newCapeTestPlayer()
	for full.Inventory().GetFreeSlots() > 0 {
		giveItem(full, capeBySkill["MINING"].Cape, 1)
	}
	s.giveHood(full, capeBySkill["MINING"])
	if full.Inventory().ContainsNumber(capeBySkill["MINING"].Hood) {
		t.Error("full inventory should get no hood")
	}
}

func TestShopMasterCopies(t *testing.T) {
	s := newState()
	if len(shopMasters) != 5 {
		t.Fatalf("shopMasters = %d, want 5", len(shopMasters))
	}
	hickton := shopMasters[baseShopIDs["Hickton's Archery Emporium."]]
	fletching := capeBySkill["FLETCHING"]
	if hickton.cape != fletching {
		t.Fatal("Hickton should sell the fletching cape")
	}
	if shopCapes[hickton.untrimmed].capeID != fletching.Cape ||
		shopCapes[hickton.trimmed].capeID != fletching.Trimmed {
		t.Error("Hickton copies should stock untrimmed then trimmed")
	}
	// Copy ids run 1600-1609 in cape order.
	for id := skillcapeShopFirstID; id < skillcapeShopFirstID+10; id++ {
		if _, ok := shopCapes[id]; !ok {
			t.Errorf("shopCapes missing copy id %d", id)
		}
	}

	// Opening: 99 opens the copy and vetoes the base shop;
	// without 99 nothing happens; a second 99 opens trimmed.
	var opened []int
	s.openShopFn = func(p *game.Player, shopID int) bool {
		opened = append(opened, shopID)
		return true
	}
	baseID := baseShopIDs["Hickton's Archery Emporium."]
	novice := newCapeTestPlayer()
	set99s(novice)
	event := &plugins.CanShopEvent{Player: novice, ShopID: baseID, HasShopID: true}
	s.openSkillcapeShop(event)
	if event.Allow != nil || len(opened) != 0 {
		t.Error("without 99 the base shop should open untouched")
	}
	master := newCapeTestPlayer()
	set99s(master, "FLETCHING")
	event = &plugins.CanShopEvent{Player: master, ShopID: baseID, HasShopID: true}
	s.openSkillcapeShop(event)
	if event.Allow == nil || *event.Allow {
		t.Error("with 99 the base shop should be vetoed")
	}
	if len(opened) != 1 || opened[0] != hickton.untrimmed {
		t.Errorf("opened = %v, want untrimmed copy %d", opened, hickton.untrimmed)
	}
	set99s(master, "FLETCHING", "COOKING")
	event = &plugins.CanShopEvent{Player: master, ShopID: baseID, HasShopID: true}
	s.openSkillcapeShop(event)
	if len(opened) != 2 || opened[1] != hickton.trimmed {
		t.Errorf("opened = %v, want trimmed copy %d second", opened, hickton.trimmed)
	}
	// A copy that cannot open (no definition yet) leaves the
	// base shop to open.
	s.openShopFn = func(p *game.Player, shopID int) bool { return false }
	event = &plugins.CanShopEvent{Player: master, ShopID: baseID, HasShopID: true}
	s.openSkillcapeShop(event)
	if event.Allow != nil {
		t.Error("unopenable copy should not veto the base shop")
	}

	// Buy limit: two free slots per cape.
	crowded := newCapeTestPlayer()
	for crowded.Inventory().GetFreeSlots() > 1 {
		giveItem(crowded, game.CoinsItemID, 1)
		giveItem(crowded, fletching.Hood, 1)
		if crowded.Inventory().GetFreeSlots() <= 1 {
			break
		}
	}
	limit := &game.ShopBuyLimitEvent{
		Player: crowded, ShopID: hickton.untrimmed,
		ItemID: fletching.Cape, Limit: 1,
	}
	s.limitCapePurchase(limit)
	if limit.Limit != 0 || limit.Message != hoodSlotsMessage {
		t.Errorf("limit = %d/%q, want 0 with the hood message", limit.Limit, limit.Message)
	}
	roomy := newCapeTestPlayer()
	limit = &game.ShopBuyLimitEvent{
		Player: roomy, ShopID: hickton.untrimmed,
		ItemID: fletching.Cape, Limit: 1,
	}
	s.limitCapePurchase(limit)
	if limit.Limit != 1 {
		t.Errorf("roomy limit = %d, want 1", limit.Limit)
	}

	// Hood lands with the purchase.
	s.hoodWithCape(&game.ShopPurchaseEvent{
		Player: roomy, ShopID: hickton.untrimmed,
		ItemID: fletching.Cape, Amount: 1,
	})
	if !roomy.Inventory().ContainsNumber(fletching.Hood) {
		t.Error("cape purchase should bring the free hood")
	}
}

func TestBrotherJeredBlessing(t *testing.T) {
	s := newState()
	p := newCapeTestPlayer()
	for i := 0; i < 28; i++ {
		giveItem(p, unblessedSymbol, 1)
	}
	if got := sellerConditionFor(s, p, "Brother Jered", "If the player does not have 99 Prayer:"); got == nil || *got {
		t.Errorf("does-not-have-99 with a symbol = %v, want false", got)
	}
	if got := sellerConditionFor(s, p, "Brother Jered", "If the player is carrying an unblessed symbol:"); got == nil || !*got {
		t.Errorf("carrying = %v, want true", got)
	}
	action := &game.NpcDialogueActionEvent{
		Player: p, DefinitionName: "Brother Jered", StepID: blessingStepID,
	}
	s.sellerAction(action)
	if !action.Handled {
		t.Error("blessing action should be handled")
	}
	if p.Inventory().GetAmount(unblessedSymbol) != 27 ||
		p.Inventory().GetAmount(holySymbol) != 1 {
		t.Errorf("symbols = %d unblessed / %d holy, want 27/1",
			p.Inventory().GetAmount(unblessedSymbol), p.Inventory().GetAmount(holySymbol))
	}
	empty := newCapeTestPlayer()
	s.sellerAction(&game.NpcDialogueActionEvent{
		Player: empty, DefinitionName: "Brother Jered", StepID: blessingStepID,
	})
	if empty.Inventory().ContainsNumber(holySymbol) {
		t.Error("blessing with no symbol should give nothing")
	}
}

func TestTrimmingSecond99(t *testing.T) {
	attack := capeBySkill["ATTACK"]
	agility := capeBySkill["AGILITY"]
	strength := capeBySkill["STRENGTH"]

	p := newCapeTestPlayer()
	set99s(p, "ATTACK", "STRENGTH")
	equipCape(p, attack.Cape)
	giveItem(p, agility.Cape, 1)
	p.Bank(0).Adds(strength.Cape, 1)
	trimOwned(p)
	if capeSlotID(p) != attack.Trimmed {
		t.Errorf("worn cape = %d, want trimmed %d", capeSlotID(p), attack.Trimmed)
	}
	if !p.Inventory().ContainsNumber(agility.Trimmed) {
		t.Error("carried cape should trim")
	}
	if !p.Bank(0).ContainsNumber(strength.Trimmed) {
		t.Error("banked cape should trim")
	}

	// One 99 keeps it untrimmed.
	one := newCapeTestPlayer()
	set99s(one, "ATTACK")
	giveItem(one, attack.Cape, 1)
	trimOwned(one)
	if !one.Inventory().ContainsNumber(attack.Cape) {
		t.Error("one 99 should keep the cape untrimmed")
	}

	// Worn agility variant trims to the trimmed worn id.
	worn := newCapeTestPlayer()
	set99s(worn, "AGILITY", "ATTACK")
	equipCape(worn, agility.Worn)
	trimOwned(worn)
	if capeSlotID(worn) != agility.TrimmedWorn {
		t.Errorf("worn agility = %d, want %d", capeSlotID(worn), agility.TrimmedWorn)
	}
}

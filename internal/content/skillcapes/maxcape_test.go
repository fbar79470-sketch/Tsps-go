package skillcapes

// Tests for MaxCape: Mac's sale and buy-back gates, combining
// (hood gate, locked vs loss warning, not-blessed and preset
// refusals), disassembling, spare hoods, and the transcript hooks.
// Mirrors upstream tests/skillcapes.test.cjs where it covers these.

import (
	"encoding/json"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// testMaxUnit builds a maxUnit with captured prompts/messages and
// a controllable maxed answer.
func testMaxUnit(maxedAnswer bool) (*maxUnit, *promptCapture, *[]string) {
	u := newMaxUnit(&state{})
	prompts := &promptCapture{}
	messages := &[]string{}
	u.prompt = prompts.prompt
	u.maxedFn = func(*game.Player) bool { return maxedAnswer }
	u.nameFn = func(_ *game.Player, id int) string {
		if name := testItemNames[id]; name != "" {
			return name
		}
		return "item"
	}
	u.boxFn = func(_ *game.Player, text string) { *messages = append(*messages, "box: "+text) }
	u.msgFn = func(_ *game.Player, text string) { *messages = append(*messages, text) }
	return u, prompts, messages
}

func TestMaxCapeBuyGates(t *testing.T) {
	ensureMaxTables(t)

	// Not maxed: no sale however rich.
	u, _, _ := testMaxUnit(false)
	p := newCapeTestPlayer()
	giveItem(p, game.CoinsItemID, maxPrice)
	if u.buyMaxCape(p) {
		t.Fatal("sold to a player without every 99")
	}

	// Maxed but short on coins.
	u, _, _ = testMaxUnit(true)
	p = newCapeTestPlayer()
	giveItem(p, game.CoinsItemID, maxPrice-1)
	if u.buyMaxCape(p) {
		t.Fatal("sold for less than the price")
	}

	// Maxed and rich but only one free slot (coins stack in one,
	// 26 junk items leave one): upstream checks space before
	// taking the coins, so this refuses.
	p = newCapeTestPlayer()
	giveItem(p, game.CoinsItemID, maxPrice)
	for i := 0; i < 26; i++ {
		giveItem(p, 2000+i, 1)
	}
	if free := p.Inventory().GetFreeSlots(); free != 1 {
		t.Fatalf("free slots = %d, want 1 for this gate", free)
	}
	if u.buyMaxCape(p) {
		t.Fatal("sold without two free slots")
	}
	if macCoins(p) != maxPrice {
		t.Fatal("coins taken on a refused sale")
	}

	// The sale itself: cape and hood for the full price.
	p = newCapeTestPlayer()
	giveItem(p, game.CoinsItemID, maxPrice)
	if !u.buyMaxCape(p) {
		t.Fatal("refused a maxed player with the price and room")
	}
	if !p.Inventory().Contains(maxCapeID) || !p.Inventory().Contains(maxHoodID) {
		t.Fatalf("inventory = %v, want max cape and hood", heldIDs(p))
	}
	if macCoins(p) != 0 {
		t.Fatalf("coins left = %d, want 0", macCoins(p))
	}
}

func TestMaxCapeSellBack(t *testing.T) {
	ensureMaxTables(t)
	u, _, messages := testMaxUnit(true)

	// Plain cape + hood: 80% back, both gone.
	p := newCapeTestPlayer()
	giveItem(p, game.CoinsItemID, maxPrice)
	if !u.buyMaxCape(p) {
		t.Fatal("buy failed")
	}
	if !u.sellBack(p) {
		t.Fatal("sell-back refused")
	}
	if macCoins(p) != maxSellBack {
		t.Fatalf("coins = %d, want sell-back %d", macCoins(p), maxSellBack)
	}
	if p.Inventory().Contains(maxCapeID) || p.Inventory().Contains(maxHoodID) {
		t.Fatalf("inventory = %v, want cape and hood gone", heldIDs(p))
	}

	// Combined cape: the item inside comes back too, hood or not.
	p = newCapeTestPlayer()
	giveItem(p, testInfernalMax, 1)
	if !u.sellBack(p) {
		t.Fatal("combined sell-back refused")
	}
	if macCoins(p) != maxSellBack || !p.Inventory().Contains(testInfernalCape) {
		t.Fatalf("coins %d inventory %v, want %d and the infernal cape back",
			macCoins(p), heldIDs(p), maxSellBack)
	}
	if p.Inventory().Contains(testInfernalMax) {
		t.Fatal("combined cape kept after sell-back")
	}

	// No cape carried: nothing to sell.
	if u.sellBack(newCapeTestPlayer()) {
		t.Fatal("sold a cape the player does not carry")
	}

	// Full inventory, combined cape, no coins stack: the coins and
	// the returned item need two slots, the cape frees one.
	p = newCapeTestPlayer()
	giveItem(p, testInfernalMax, 1)
	for i := 0; i < 27; i++ {
		giveItem(p, 3000+i, 1)
	}
	*messages = nil
	if u.sellBack(p) {
		t.Fatal("sold back into a full inventory")
	}
	if len(*messages) != 1 || !strings.Contains((*messages)[0], "enough room") {
		t.Fatalf("messages = %v, want the room refusal", *messages)
	}
	if !p.Inventory().Contains(testInfernalMax) {
		t.Fatal("cape taken on a refused sell-back")
	}
}

func TestMaxCapeCombine(t *testing.T) {
	ensureMaxTables(t)
	u, prompts, messages := testMaxUnit(true)
	combine := func(p *game.Player, item int) *plugins.PluginItemOnItemEvent {
		ev := &plugins.PluginItemOnItemEvent{
			Player: p, UsedItemID: item, UsedWithItemID: maxCapeID,
			UsedItem: game.NewItem(item, 1), UsedWithItem: game.NewItem(maxCapeID, 1),
		}
		u.combineOnUse(ev)
		return ev
	}

	// No max hood carried: refused before any prompt.
	p := newCapeTestPlayer()
	giveItem(p, maxCapeID, 1)
	giveItem(p, testInfernalCape, 1)
	ev := combine(p, testInfernalCape)
	if !ev.Handled || prompts.calls != 0 {
		t.Fatalf("handled=%v prompts=%d, want handled with no prompt", ev.Handled, prompts.calls)
	}
	if len(*messages) != 1 || (*messages)[0] != "You need your max cape hood to be able to combine those." {
		t.Fatalf("messages = %v, want the hood refusal", *messages)
	}

	// With the hood: the loss warning, and Yes combines.
	giveItem(p, maxHoodID, 1)
	combine(p, testInfernalCape)
	if prompts.title != "You will lose your Infernal cape if you proceed!" {
		t.Fatalf("prompt title = %q, want the loss warning", prompts.title)
	}
	prompts.pick(t, "Yes - combine this item with your max cape and lose it.")
	if !p.Inventory().Contains(testInfernalMax) || !p.Inventory().Contains(testInfernalHood) {
		t.Fatalf("inventory = %v, want combined cape and hood", heldIDs(p))
	}
	if p.Inventory().Contains(testInfernalCape) || p.Inventory().Contains(maxCapeID) || p.Inventory().Contains(maxHoodID) {
		t.Fatalf("inventory = %v, want the ingredients consumed", heldIDs(p))
	}

	// Disassemble returns max cape, item and max hood.
	u.disassembleMaxCape(p, combinedForCape(testInfernalMax))
	if !p.Inventory().Contains(maxCapeID) || !p.Inventory().Contains(testInfernalCape) || !p.Inventory().Contains(maxHoodID) {
		t.Fatalf("inventory = %v, want max cape, infernal cape and max hood back", heldIDs(p))
	}

	// A locked (Trouver) item combines without the loss warning.
	p = newCapeTestPlayer()
	giveItem(p, maxCapeID, 1)
	giveItem(p, maxHoodID, 1)
	giveItem(p, testInfernalLock, 1)
	combine(p, testInfernalLock)
	if prompts.title != "Combine your Infernal cape (l) with your max cape?" {
		t.Fatalf("locked prompt title = %q, want no loss warning", prompts.title)
	}
	prompts.pick(t, "Yes - combine this item with your max cape.")
	if !p.Inventory().Contains(testInfernalMaxLk) {
		t.Fatalf("inventory = %v, want the locked combined cape", heldIDs(p))
	}

	// An unblessed quiver is refused by name.
	p = newCapeTestPlayer()
	giveItem(p, maxCapeID, 1)
	giveItem(p, maxHoodID, 1)
	giveItem(p, testNotBlessed, 1)
	*messages = nil
	ev = combine(p, testNotBlessed)
	if !ev.Handled || len(*messages) != 1 ||
		(*messages)[0] != "You can only combine a Blessed dizana's quiver with a max cape." {
		t.Fatalf("handled=%v messages=%v, want the not-blessed refusal", ev.Handled, *messages)
	}

	// An unrelated item falls through unhandled.
	ev = combine(p, 1000)
	if ev.Handled {
		t.Fatal("claimed an unrelated item-on-max-cape use")
	}
}

func TestMaxCapeCombinePresetRefused(t *testing.T) {
	ensureMaxTables(t)
	u, prompts, messages := testMaxUnit(true)
	p := newCapeTestPlayer()
	giveItem(p, maxCapeID, 1)
	giveItem(p, maxHoodID, 1)
	preset := game.NewItem(testInfernalCape, 1)
	preset.SetMetaValue(game.ItemPresetMeta, json.RawMessage("true"))
	p.Inventory().SetItem(2, preset)
	ev := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: testInfernalCape, UsedWithItemID: maxCapeID,
		UsedItem: preset, UsedWithItem: game.NewItem(maxCapeID, 1),
	}
	u.combineOnUse(ev)
	if !ev.Handled || prompts.calls != 0 {
		t.Fatalf("handled=%v prompts=%d, want handled with no prompt", ev.Handled, prompts.calls)
	}
	if len(*messages) != 1 || (*messages)[0] != maxPresetText {
		t.Fatalf("messages = %v, want the preset refusal", *messages)
	}

	// Even at Yes, only an unrestricted copy is consumed: with a
	// preset copy first and a plain copy second, the plain one goes.
	giveItem(p, testInfernalCape, 1)
	u.combineMaxCape(p, combinedForItem(testInfernalCape))
	if !p.Inventory().Contains(testInfernalMax) {
		t.Fatalf("inventory = %v, want the combined cape", heldIDs(p))
	}
	remaining := p.Inventory().ItemAt(2)
	if remaining.ID() != testInfernalCape || !remaining.IsPresetItem() {
		t.Fatalf("slot 2 = id %d preset %v, want the preset copy untouched",
			remaining.ID(), remaining.IsPresetItem())
	}
}

func TestMaxCapeDisassembleKnife(t *testing.T) {
	ensureMaxTables(t)
	u, prompts, messages := testMaxUnit(true)
	p := newCapeTestPlayer()
	giveItem(p, testInfernalMax, 1)
	// Full inventory: disassembly needs a slot for the item.
	for i := 0; i < 27; i++ {
		giveItem(p, 4000+i, 1)
	}
	u.disassembleMaxCape(p, combinedForCape(testInfernalMax))
	if len(*messages) != 1 || !strings.Contains((*messages)[0], "enough inventory space") {
		t.Fatalf("messages = %v, want the space refusal", *messages)
	}
	if !p.Inventory().Contains(testInfernalMax) {
		t.Fatal("cape taken on a refused disassembly")
	}

	// Knife on a combined cape claims the use and opens the
	// statement chain (the prompt itself is behind the dialogue
	// continue, so only the claim is asserted here).
	p = newCapeTestPlayer()
	giveItem(p, testInfernalMax, 1)
	ev := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: maxKnifeID, UsedWithItemID: testInfernalMax,
		UsedItem: game.NewItem(maxKnifeID, 1), UsedWithItem: game.NewItem(testInfernalMax, 1),
	}
	u.disassembleOnUse(ev)
	if !ev.Handled {
		t.Fatal("knife on combined cape not handled")
	}
	_ = prompts
	// Knife on anything else falls through.
	ev = &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: maxKnifeID, UsedWithItemID: maxCapeID,
		UsedItem: game.NewItem(maxKnifeID, 1), UsedWithItem: game.NewItem(maxCapeID, 1),
	}
	u.disassembleOnUse(ev)
	if ev.Handled {
		t.Fatal("claimed knife on the plain max cape")
	}
}

func TestMacHoodHandout(t *testing.T) {
	ensureMaxTables(t)
	u, prompts, messages := testMaxUnit(true)

	// No max cape anywhere: refused.
	p := newCapeTestPlayer()
	u.chooseMaxHood(p)
	if len(*messages) != 1 || (*messages)[0] != "You don't have a max cape." {
		t.Fatalf("messages = %v, want the no-cape refusal", *messages)
	}

	// One cape (worn): its hood directly, no prompt.
	p = newCapeTestPlayer()
	equipCape(p, maxWornID)
	u.chooseMaxHood(p)
	if prompts.calls != 0 || !p.Inventory().Contains(maxHoodID) {
		t.Fatalf("prompts=%d inventory=%v, want the max hood handed over", prompts.calls, heldIDs(p))
	}

	// Two capes: a choice prompt, each giving its own hood.
	p = newCapeTestPlayer()
	giveItem(p, maxCapeID, 1)
	p.Bank(0).Adds(testInfernalMax, 1)
	u.chooseMaxHood(p)
	if prompts.title != "Select an option" || len(prompts.options) != 2 {
		t.Fatalf("prompt = %q %v, want a two-cape choice", prompts.title, prompts.options)
	}
	prompts.pick(t, "Infernal max cape")
	if !p.Inventory().Contains(testInfernalHood) {
		t.Fatalf("inventory = %v, want the infernal hood", heldIDs(p))
	}
}

// macDefinition is a plugins.NpcDefinition double named Mac.
type macDefinition struct{ name string }

func (d macDefinition) ID() int            { return 1053 }
func (d macDefinition) Name() string       { return d.name }
func (d macDefinition) Actions() []string  { return []string{"Talk-to"} }
func (d macDefinition) Size() int          { return 1 }
func (d macDefinition) IsAttackable() bool { return false }

func TestMacTranscriptHooks(t *testing.T) {
	ensureMaxTables(t)
	u, prompts, _ := testMaxUnit(true)
	ctx := func(p *game.Player) *plugins.NpcDialogueContext {
		return &plugins.NpcDialogueContext{Player: p, NpcID: 1053, Definition: macDefinition{"Mac"}}
	}

	// Variant by carried cape.
	p := newCapeTestPlayer()
	if got := u.macVariant(ctx(p)); got == nil || got.Variant != macNoCapeVariant {
		t.Fatalf("variant = %+v, want the no-cape variant", got)
	}
	giveItem(p, maxCapeID, 1)
	if got := u.macVariant(ctx(p)); got == nil || got.Variant != macHasCapeVariant {
		t.Fatalf("variant = %+v, want the has-cape variant", got)
	}
	other := &plugins.NpcDialogueContext{Player: p, Definition: macDefinition{"Hans"}}
	if got := u.macVariant(other); got != nil {
		t.Fatalf("variant for Hans = %+v, want nil", got)
	}

	// Conditions, in upstream's test shape.
	ask := func(p *game.Player, text string) *bool {
		return u.macCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: *ctx(p), Text: text,
		})
	}
	if got := ask(p, "If the player has a total level of 2376:"); got == nil || !*got {
		t.Fatal("maxed condition should answer true")
	}
	u2, _, _ := testMaxUnit(false)
	ask2 := func(text string) *bool {
		return u2.macCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: *ctx(p), Text: text,
		})
	}
	if got := ask2("If the player has a total level of 2376:"); got == nil || *got {
		t.Fatal("unmaxed condition should answer false")
	}
	if got := ask2("If the player does not have a total level of 2376:"); got == nil || !*got {
		t.Fatal("unmaxed negative condition should answer true")
	}
	giveItem(p, game.CoinsItemID, 123)
	if got := ask(p, "If the player has at least 2,376,000 coins:"); got == nil || *got {
		t.Fatal("coin condition should answer false with 123 coins")
	}
	if got := ask(p, "Some unrelated prose:"); got != nil {
		t.Fatalf("unrelated condition = %v, want nil", *got)
	}

	// The coin-count line blank.
	line := &game.NpcDialogueLineEvent{
		Player: p, DefinitionName: "Mac",
		Text: "How about [amount of coins in inventory] gold?",
	}
	u.macLine(line)
	if line.Text != "How about 123 gold?" {
		t.Fatalf("line = %q, want the coin count filled", line.Text)
	}

	// Hand-over action buys; a refused buy ends the conversation.
	buyer := newCapeTestPlayer()
	giveItem(buyer, game.CoinsItemID, maxPrice)
	action := &game.NpcDialogueActionEvent{
		Player: buyer, DefinitionName: "Mac", Text: "Mac hands over his cape and hood.",
	}
	u.macAction(action)
	if !buyer.Inventory().Contains(maxCapeID) {
		t.Fatal("hand-over did not sell the cape")
	}
	poor := newCapeTestPlayer()
	action = &game.NpcDialogueActionEvent{
		Player: poor, DefinitionName: "Mac", Text: "Mac hands over his cape and hood.",
	}
	u.macAction(action)
	if !action.Handled || !action.End {
		t.Fatal("refused hand-over should be handled and end the dialogue")
	}

	// Item on Mac: a cape asks the sell question with the price.
	seller := newCapeTestPlayer()
	giveItem(seller, maxCapeID, 1)
	giveItem(seller, maxHoodID, 1)
	ev := &plugins.PluginItemOnNpcEvent{
		Player: seller, DefinitionName: "Mac", NpcID: 1053, ItemID: maxCapeID,
	}
	u.itemOnMac(ev)
	if !ev.Handled || prompts.title != "Sell your max cape and hood back?" {
		t.Fatalf("handled=%v prompt=%q, want the sell question", ev.Handled, prompts.title)
	}
	prompts.pick(t, "Yes - receive 1,900,800 coins.")
	if macCoins(seller) != maxSellBack || seller.Inventory().Contains(maxCapeID) {
		t.Fatalf("coins %d inventory %v, want the sale done", macCoins(seller), heldIDs(seller))
	}

	// The transcript menu placeholder is intercepted the same way.
	seller = newCapeTestPlayer()
	giveItem(seller, testInfernalMax, 1)
	menu := &game.NpcDialogueMenuEvent{
		Player: seller, DefinitionName: "Mac",
		Prompt: "Sell your [max cape variant] and hood back?",
	}
	u.askSaleByTalking(menu)
	if !menu.Handled || prompts.title != "Sell your Infernal max cape and hood back?" {
		t.Fatalf("handled=%v prompt=%q, want the intercepted sell question", menu.Handled, prompts.title)
	}
}

func TestMaxCapeTeleportsNeedMaxed(t *testing.T) {
	ensureMaxTables(t)
	u, _, messages := testMaxUnit(false)
	p := newCapeTestPlayer()
	giveItem(p, maxCapeID, 1)
	ev := &plugins.PluginItemActionEvent{
		Player: p, ItemID: maxCapeID, Option: "Teleports", ClickType: 3,
	}
	u.maxCapeOption(ev)
	if !ev.Handled {
		t.Fatal("Teleports option not handled")
	}
	if len(*messages) != 1 || (*messages)[0] != "box: "+maxNotMaxedText {
		t.Fatalf("messages = %v, want the not-maxed box", *messages)
	}
	// An unknown option falls through.
	ev = &plugins.PluginItemActionEvent{Player: p, ItemID: maxCapeID, Option: "Wear", ClickType: 1}
	u.maxCapeOption(ev)
	if ev.Handled {
		t.Fatal("claimed an unknown max cape option")
	}
}

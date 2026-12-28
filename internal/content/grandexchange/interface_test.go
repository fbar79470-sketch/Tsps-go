package grandexchange

// Interface tests: opening, starting and confirming offers,
// bank payment, collecting, aborting, history and the
// banker Collect entry. Behaviour mirrors upstream
// tests/grand-exchange*.test.cjs where they cover these
// paths; the market maths itself is core_test.go's.

import (
	"encoding/json"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Fixture items: a sword (guide 100, sell quote 90, noted
// form), stackable arrows, an untradeable, and the whip id
// for the real buy-limit table.
const (
	testSword       = 1001
	testSwordNote   = 1002
	testArrows      = 1003
	testUntradeable = 1004
	ifaceWhip       = 4151
)

type ifaceFixtureDefs struct{}

func (ifaceFixtureDefs) IsStackable(id int) bool {
	return id == coinsID || id == platinumTokenID || id == testArrows || id == testSwordNote
}
func (ifaceFixtureDefs) IsNoted(id int) bool       { return id == testSwordNote }
func (ifaceFixtureDefs) WeightGrams(int) int       { return 0 }
func (ifaceFixtureDefs) EquipmentSlot(int) int     { return -1 }
func (ifaceFixtureDefs) IsDoubleHanded(int) bool   { return false }
func (ifaceFixtureDefs) Requirements(int) []int    { return nil }
func (ifaceFixtureDefs) CombatRequirement(int) int { return 0 }
func (ifaceFixtureDefs) IsTradeable(id int) bool   { return id != testUntradeable }
func (ifaceFixtureDefs) IsSellable(int) bool       { return true }
func (ifaceFixtureDefs) IsDropable(int) bool       { return true }
func (ifaceFixtureDefs) PlaceholderID(int) int     { return -1 }
func (ifaceFixtureDefs) UnNote(id int) int {
	if id == testSwordNote {
		return testSword
	}
	return id
}
func (ifaceFixtureDefs) NoteID(id int) int {
	if id == testSword {
		return testSwordNote
	}
	return -1
}
func (ifaceFixtureDefs) ItemName(id int) string {
	switch id {
	case coinsID:
		return "Coins"
	case platinumTokenID:
		return "Platinum token"
	case testSword, testSwordNote:
		return "Test sword"
	case testArrows:
		return "Test arrows"
	case testUntradeable:
		return "Test untradeable"
	case ifaceWhip:
		return "Abyssal whip"
	}
	return ""
}
func (ifaceFixtureDefs) ItemExamine(id int) string {
	if id == testSword {
		return "A test sword."
	}
	return ""
}
func (ifaceFixtureDefs) ItemValue(int) int                  { return 0 }
func (ifaceFixtureDefs) ItemBloodMoneyValue(int) int        { return 0 }
func (ifaceFixtureDefs) ItemHasGrandExchangeValue(int) bool { return true }
func (ifaceFixtureDefs) ItemGrandExchangeValue(id int) int {
	switch id {
	case testSword:
		return 100
	case testArrows:
		return 10
	case ifaceWhip:
		return 100
	case coinsID, platinumTokenID:
		return 1
	}
	return 0
}
func (ifaceFixtureDefs) ItemGrandExchangeSellValue(id int) int {
	if id == testSword {
		return 90
	}
	return ifaceFixtureDefs{}.ItemGrandExchangeValue(id)
}
func (ifaceFixtureDefs) ItemHighAlchValue(int) int     { return 0 }
func (ifaceFixtureDefs) ItemHasHighAlchValue(int) bool { return false }
func (ifaceFixtureDefs) ItemLowAlchValue(int) int      { return 0 }
func (ifaceFixtureDefs) ItemHasLowAlchValue(int) bool  { return false }

// geFakeSender records everything the interface sends.
type geFakeSender struct {
	player   *game.Player
	varbits  map[int]int
	varps    map[int]int
	mounts   []geMount
	subs     []geMount
	removals int
	flags    []geFlags
	hidden   map[int]bool
	sounds   []geSound
	messages []string
	packets  int
	prompts  []string
	aborts   int
	closed   []int
}

type geMount struct {
	target, group, typ int
	options            protocol.WidgetOpenSubOptions
}

type geFlags struct {
	uid, from, to, flags int
}

type geSound struct {
	id, delay int
}

func newGEFakeSender() *geFakeSender {
	return &geFakeSender{varbits: map[int]int{}, varps: map[int]int{}, hidden: map[int]bool{}}
}

func (f *geFakeSender) SendVarbit(id, value int) { f.varbits[id] = value }
func (f *geFakeSender) GetVarbit(id int) int     { return f.varbits[id] }
func (f *geFakeSender) SendVarp(id, value int)   { f.varps[id] = value }
func (f *geFakeSender) SendVarpLong(id int, value int64) {
	f.varps[id] = int(value)
}
func (f *geFakeSender) SendPacket([]byte) { f.packets++ }
func (f *geFakeSender) SendSubInterface(target, group, typ int) {
	f.subs = append(f.subs, geMount{target: target, group: group, typ: typ})
}
func (f *geFakeSender) MountSubInterfaceWithOptions(target, group, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount {
	f.mounts = append(f.mounts, geMount{target, group, typ, options})
	return nil
}
func (f *geFakeSender) CloseSubInterface(target int) { f.closed = append(f.closed, target) }
func (f *geFakeSender) SendInterfaceRemoval() {
	f.removals++
	if f.player != nil {
		f.player.SetInterfaceId(-1)
	}
}
func (f *geFakeSender) SendInterfaceFlagsRange(uid, from, to, flags int) {
	f.flags = append(f.flags, geFlags{uid, from, to, flags})
}
func (f *geFakeSender) SendInterfaceDisplayState(uid int, hidden bool) { f.hidden[uid] = hidden }
func (f *geFakeSender) SendSound(id, volume, delay int) {
	f.sounds = append(f.sounds, geSound{id, delay})
}
func (f *geFakeSender) SendInventory(int, int, []protocol.ItemSlot) {}
func (f *geFakeSender) SendEnterAmountPrompt(title string) {
	f.prompts = append(f.prompts, title)
}
func (f *geFakeSender) AbortInputPrompt() { f.aborts++ }

// SessionPort + chat legs.
func (f *geFakeSender) SendRunEnergy(int, bool, int, int) {}
func (f *geFakeSender) SendDestination(int, int)          {}
func (f *geFakeSender) FlushTick(int64) error             { return nil }
func (f *geFakeSender) Close(int, string)                 {}
func (f *geFakeSender) IsOpen() bool                      { return true }
func (f *geFakeSender) SendGameMessage(message string) {
	f.messages = append(f.messages, message)
}
func (f *geFakeSender) SendTypedGameMessage(int, string, string) {}
func (f *geFakeSender) CloseChatboxFor(any) bool                 { return true }

func (f *geFakeSender) lastMessage() string {
	if len(f.messages) == 0 {
		return ""
	}
	return f.messages[len(f.messages)-1]
}

func (f *geFakeSender) hasMessage(want string) bool {
	for _, message := range f.messages {
		if message == want {
			return true
		}
	}
	return false
}

// newIfaceTestState is a members-world state on a fixed clock.
func newIfaceTestState() *state {
	s := newState()
	s.membersWorld = true
	s.nowFn = func() int64 { return 1_700_000_000_000 }
	s.randomFn = func() float64 { return 0.5 }
	return s
}

func newIfaceTestPlayer() (*game.Player, *geFakeSender) {
	p := game.NewPlayer("ge", game.Location{X: 3165, Y: 3487, Z: 0})
	p.SetItemDefinitions(ifaceFixtureDefs{})
	sender := newGEFakeSender()
	sender.player = p
	p.Session = sender
	return p, sender
}

func ifaceGive(p *game.Player, id, amount int) { p.Inventory().Adds(id, amount) }

func TestOpenGrandExchangeMountsAndFlags(t *testing.T) {
	s := newIfaceTestState()
	p, sender := newIfaceTestPlayer()
	if !s.openGrandExchange(p) {
		t.Fatal("openGrandExchange returned false")
	}
	if p.GetInterfaceId() != geInterface {
		t.Fatalf("interfaceId = %d, want %d", p.GetInterfaceId(), geInterface)
	}
	if len(sender.mounts) != 1 || sender.mounts[0].target != mainModalUID || sender.mounts[0].group != geInterface {
		t.Fatalf("mounts = %+v, want the offers screen on the main modal", sender.mounts)
	}
	if got := sender.mounts[0].options.Varps[selectedItemVarp]; got != -1 {
		t.Errorf("mount selected item varp = %d, want -1", got)
	}
	side := false
	for _, sub := range sender.subs {
		if sub.target == sideModalUID && sub.group == geSide && sub.typ == 3 {
			side = true
		}
	}
	if !side {
		t.Errorf("subs = %+v, want the side panel mount", sender.subs)
	}
	if sender.varbits[taxRateVB] != 20 {
		t.Errorf("tax rate varbit = %d, want 20", sender.varbits[taxRateVB])
	}
	if !sender.hasMessage("Grand Exchange: live guide prices. Fills depend on trade volume and your price; buy limits reset every four hours.") {
		t.Errorf("messages = %v, want the welcome line", sender.messages)
	}
	collectFlags := false
	for _, flag := range sender.flags {
		if flag.uid == uid(24) && flag.from == 2 && flag.to == 3 && flag.flags == 14 {
			collectFlags = true
		}
	}
	if !collectFlags {
		t.Errorf("flags = %+v, want the collection-slot flags", sender.flags)
	}
}

func TestStartBuyAndChooseItem(t *testing.T) {
	s := newIfaceTestState()
	p, _ := newIfaceTestPlayer()
	s.openGrandExchange(p)
	s.start(p, false, 0, -1)
	draft := s.draft(p)
	if draft == nil || draft.Sell || draft.ItemID != -1 {
		t.Fatalf("draft = %+v, want an empty buy draft", draft)
	}
	if !s.isSearching(p) {
		t.Fatal("buy start should open the item search")
	}
	action := p.GetEnteredSyntaxAction()
	if action == nil {
		t.Fatal("no entered-syntax action armed")
	}
	action.Execute("1001")
	if draft.ItemID != testSword || draft.Price != 100 || draft.Quantity != 1 {
		t.Errorf("draft after pick = %+v, want sword at guide 100 x1", draft)
	}
	if s.isSearching(p) {
		t.Error("search should close after a pick")
	}
	// A noted or untradeable pick is not a real pick.
	s.start(p, false, 1, -1)
	draft = s.draft(p)
	p.GetEnteredSyntaxAction().Execute("1002")
	if draft.ItemID != -1 {
		t.Errorf("noted pick set itemId %d, want -1", draft.ItemID)
	}
	p.GetEnteredSyntaxAction().Execute("1004")
	if draft.ItemID != -1 {
		t.Errorf("untradeable pick set itemId %d, want -1", draft.ItemID)
	}
}

func TestConfirmBuyDeductsCoinsAndCreatesOffer(t *testing.T) {
	s := newIfaceTestState()
	p, sender := newIfaceTestPlayer()
	ifaceGive(p, coinsID, 1000)
	s.openGrandExchange(p)
	s.start(p, false, 0, testSword)
	draft := s.draft(p)
	draft.Quantity = 5
	s.confirm(p, draft, nil)
	if got := p.Inventory().GetAmount(coinsID); got != 500 {
		t.Errorf("coins = %d, want 500 after a 5 x 100 buy", got)
	}
	placed := s.completedOffers(p)[0]
	if placed == nil || placed.Sell || placed.ItemID != testSword || placed.Quantity != 5 || placed.Total != 500 {
		t.Fatalf("placed offer = %+v, want buy 5 swords for 500", placed)
	}
	if !placed.LimitOnFill {
		t.Error("buy offer should count against the limit on fill")
	}
	if s.draft(p) != nil {
		t.Error("draft should clear after placing")
	}
	if !sender.hasMessage("Offer placed. It will fill when the market meets your price.") {
		t.Errorf("messages = %v, want the placed line", sender.messages)
	}
	if len(sender.sounds) != 1 || sender.sounds[0].id != soundOfferPlaced {
		t.Errorf("sounds = %+v, want the offer-placed sound", sender.sounds)
	}
}

func TestConfirmBuyLimitRefusal(t *testing.T) {
	s := newIfaceTestState()
	p, sender := newIfaceTestPlayer()
	s.openGrandExchange(p)
	s.start(p, false, 0, ifaceWhip)
	draft := s.draft(p)
	draft.Quantity = 100000
	s.confirm(p, draft, nil)
	if !strings.Contains(sender.lastMessage(), "every 4 hours") {
		t.Errorf("message = %q, want the buy-limit refusal", sender.lastMessage())
	}
	if len(s.completedOffers(p)) != 0 {
		t.Error("no offer should be placed past the limit")
	}
}

func TestConfirmSellOneStackAndPresetRefusals(t *testing.T) {
	s := newIfaceTestState()
	p, sender := newIfaceTestPlayer()
	// Two stacks of a stackable: only the first counts.
	p.Inventory().SetItem(0, game.NewItem(testArrows, 5))
	p.Inventory().SetItem(1, game.NewItem(testArrows, 5))
	s.openGrandExchange(p)
	s.start(p, true, 0, testArrows)
	draft := s.draft(p)
	draft.Quantity = 8
	s.confirm(p, draft, nil)
	if sender.lastMessage() != "Trade one item stack at a time." {
		t.Errorf("message = %q, want the one-stack refusal", sender.lastMessage())
	}
	if p.Inventory().GetAmount(testArrows) != 10 {
		t.Error("refused sell must not take items")
	}
	// A preset copy never sells.
	p2, sender2 := newIfaceTestPlayer()
	p2.Inventory().SetItem(0, game.NewItemWithMeta(testSword, 1,
		map[string]json.RawMessage{game.ItemPresetMeta: json.RawMessage("true")}))
	s.openGrandExchange(p2)
	s.start(p2, true, 0, testSword)
	s.confirm(p2, s.draft(p2), nil)
	if sender2.lastMessage() != presetText {
		t.Errorf("message = %q, want the preset refusal", sender2.lastMessage())
	}
}

func TestConfirmBuyBankPayment(t *testing.T) {
	s := newIfaceTestState()
	p, _ := newIfaceTestPlayer()
	ifaceGive(p, coinsID, 100) // inventory short of the 500 total
	p.Bank(0).Adds(coinsID, 10000)
	s.openGrandExchange(p)
	s.start(p, false, 0, testSword)
	draft := s.draft(p)
	draft.Quantity = 5
	s.confirm(p, draft, nil)
	if got := p.Inventory().GetAmount(coinsID); got != 0 {
		t.Errorf("inventory coins = %d, want 0 (inventory pays first)", got)
	}
	if got := p.Bank(0).GetAmount(coinsID); got != 9600 {
		t.Errorf("bank coins = %d, want 9600", got)
	}
	if s.completedOffers(p)[0] == nil {
		t.Error("bank-paid offer should be placed")
	}
}

func TestConfirmBuyBankTokensAndChange(t *testing.T) {
	s := newIfaceTestState()
	p, _ := newIfaceTestPlayer()
	// No coins anywhere; one bank token pays a 500 buy and
	// the 500 change lands in the bank as coins.
	p.Bank(0).Adds(platinumTokenID, 1)
	s.openGrandExchange(p)
	s.start(p, false, 0, testSword)
	draft := s.draft(p)
	draft.Quantity = 5
	s.confirm(p, draft, nil)
	if s.completedOffers(p)[0] == nil {
		t.Fatal("token-paid offer should be placed")
	}
	if got := p.Bank(0).GetAmount(platinumTokenID); got != 0 {
		t.Errorf("bank tokens = %d, want 0", got)
	}
	coins := 0
	for tab := 0; tab < game.TotalBankTabs; tab++ {
		coins += p.Bank(tab).GetAmount(coinsID)
	}
	if coins != 500 {
		t.Errorf("bank change coins = %d, want 500", coins)
	}
}

func TestConfirmPriceWarningFlow(t *testing.T) {
	s := newIfaceTestState()
	p, _ := newIfaceTestPlayer()
	ifaceGive(p, coinsID, 5000)
	s.openGrandExchange(p)
	s.start(p, false, 0, testSword)
	draft := s.draft(p)
	draft.Price = 1001 // over 10x the guide of 100
	s.confirm(p, draft, nil)
	if len(s.completedOffers(p)) != 0 {
		t.Fatal("warned offer must not place before the answer")
	}
	if !p.GetDialogueManager().IsActive() {
		t.Fatal("price warning dialogue should be open")
	}
	p.GetDialogueManager().Advance()
	p.GetDialogueManager().HandleOption(game.DialogueOption(1))
	if s.completedOffers(p)[0] == nil {
		t.Error("accepting the warning should place the offer")
	}
	if got := p.Inventory().GetAmount(coinsID); got != 5000-1001 {
		t.Errorf("coins = %d, want %d", got, 5000-1001)
	}
}

// ifaceFinishedBuy plants a finished buy offer in a slot.
func ifaceFinishedBuy(s *state, p *game.Player, slot, itemID, quantity int, total, traded int64) *offer {
	o := &offer{
		Slot: slot, ItemID: itemID, Quantity: quantity, Price: 100,
		Total: total, Finished: true, Traded: &traded,
	}
	s.completedOffers(p)[slot] = o
	return o
}

func TestCollectItemNotesBankAndPart(t *testing.T) {
	s := newIfaceTestState()
	p, sender := newIfaceTestPlayer()
	s.openGrandExchange(p)
	// Bought 5 swords for 450 of a 500 bid: items + 50 refund.
	ifaceFinishedBuy(s, p, 0, testSword, 5, 500, 450)
	s.setViewing(p, 0)
	// Part collect: only the item slot (notes for a stack).
	part := 0
	s.collect(p, 1, 0, false, &part, nil)
	if got := p.Inventory().GetAmount(testSwordNote); got != 5 {
		t.Errorf("notes = %d, want 5", got)
	}
	if got := p.Inventory().GetAmount(coinsID); got != 0 {
		t.Errorf("coins = %d, want 0 before the refund part", got)
	}
	if s.completedOffers(p)[0] == nil {
		t.Fatal("offer should remain until every part is taken")
	}
	// The refund part.
	part = 1
	s.collect(p, 1, 0, false, &part, nil)
	if got := p.Inventory().GetAmount(coinsID); got != 50 {
		t.Errorf("refund coins = %d, want 50", got)
	}
	if s.completedOffers(p)[0] != nil {
		t.Error("fully collected offer should clear")
	}
	if !sender.hasMessage("Collected 50 x Coins.") {
		t.Errorf("messages = %v, want the collected line", sender.messages)
	}
	// Collect to bank.
	ifaceFinishedBuy(s, p, 1, testSword, 2, 200, 200)
	s.collect(p, 3, 1, false, nil, nil)
	banked := 0
	for tab := 0; tab < game.TotalBankTabs; tab++ {
		banked += p.Bank(tab).GetAmount(testSword)
	}
	if banked != 2 {
		t.Errorf("banked swords = %d, want 2", banked)
	}
}

func TestAbortReturnsInput(t *testing.T) {
	s := newIfaceTestState()
	p, sender := newIfaceTestPlayer()
	ifaceGive(p, coinsID, 1000)
	s.openGrandExchange(p)
	s.start(p, false, 0, testSword)
	draft := s.draft(p)
	draft.Quantity = 5
	s.confirm(p, draft, nil)
	s.abort(p, 0)
	if !sender.hasMessage("Abort request acknowledged. Please be aware that your offer may have already been completed.") {
		t.Errorf("messages = %v, want the abort line", sender.messages)
	}
	s.collect(p, 1, 0, false, nil, nil)
	if got := p.Inventory().GetAmount(coinsID); got != 1000 {
		t.Errorf("coins = %d, want the 500 input back (1000 total)", got)
	}
	if s.completedOffers(p)[0] != nil {
		t.Error("aborted offer should clear after collecting")
	}
}

func TestCollectAllSounds(t *testing.T) {
	s := newIfaceTestState()
	p, sender := newIfaceTestPlayer()
	s.openGrandExchange(p)
	ifaceFinishedBuy(s, p, 0, testSword, 5, 500, 450)
	ifaceFinishedBuy(s, p, 1, testArrows, 10, 100, 100)
	s.collectAll(p, 1)
	if len(sender.sounds) != 2 ||
		sender.sounds[0] != (geSound{soundCollectItems, 0}) ||
		sender.sounds[1] != (geSound{soundCollectCoins, collectAllDelay}) {
		t.Errorf("sounds = %+v, want one items then delayed coins", sender.sounds)
	}
	if got := p.Inventory().GetAmount(testSwordNote); got != 5 {
		t.Errorf("notes = %d, want 5 (collect-all notes a stack)", got)
	}
	if got := p.Inventory().GetAmount(testArrows); got != 10 {
		t.Errorf("arrows = %d, want 10", got)
	}
	if len(s.completedOffers(p)) != 0 {
		t.Error("collect-all should empty every offer")
	}
}

func TestHistoryOpenAndRepeatBuy(t *testing.T) {
	s := newIfaceTestState()
	p, _ := newIfaceTestPlayer()
	s.setTradeHistory(p, []historyEntry{
		{ItemID: testSword, Sell: false, Quantity: 5, Total: 500, Tax: 0, CompletedAt: 1},
	})
	if !s.openHistory(p) {
		t.Fatal("openHistory returned false")
	}
	if p.GetInterfaceId() != geHistory || !s.isHistoryOpen(p) {
		t.Fatalf("interfaceId = %d historyOpen = %v, want history open", p.GetInterfaceId(), s.isHistoryOpen(p))
	}
	// A row click repeats the buy.
	s.handleHistoryButton(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: historyUID(3), Slot: 0, HasSlot: true, Action: 1,
	})
	if p.GetInterfaceId() != geInterface {
		t.Fatalf("interfaceId = %d, want the exchange after repeat", p.GetInterfaceId())
	}
	draft := s.draft(p)
	if draft == nil || draft.Sell || draft.ItemID != testSword {
		t.Errorf("draft = %+v, want a repeat buy of the sword", draft)
	}
}

func TestCollectFromNpcBankerVsNonBanker(t *testing.T) {
	s := newIfaceTestState()
	p, _ := newIfaceTestPlayer()
	// Death's Collect falls through.
	if s.collectFromNpc(&plugins.NpcInteractionEvent{
		Player: p, DefinitionName: "Death", Actions: []string{"Collect"},
	}) {
		t.Error("non-banker Collect should fall through")
	}
	if p.GetInterfaceId() == geCollect {
		t.Error("collection box should not open for Death")
	}
	// A banker's Collect opens the box.
	if !s.collectFromNpc(&plugins.NpcInteractionEvent{
		Player: p, DefinitionName: "Banker", Actions: []string{"Bank", "Collect"},
	}) {
		t.Fatal("banker Collect should claim")
	}
	if p.GetInterfaceId() != geCollect {
		t.Errorf("interfaceId = %d, want the collection box", p.GetInterfaceId())
	}
	// A bank-named NPC without a Bank option still counts.
	p2, _ := newIfaceTestPlayer()
	if !s.collectFromNpc(&plugins.NpcInteractionEvent{
		Player: p2, DefinitionName: "Bank chest keeper", Actions: []string{"Collect"},
	}) {
		t.Error("bank-named Collect should claim")
	}
}

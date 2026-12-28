package interfaces

import (
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Batch 4 tests: BossHud, BuffTimers, BankSpace,
// PriceChecker, CustomShops, MaxHitsInterface, Omnishop.

// batch4Hub loads the full plugin list plus test stubs.
func batch4Hub(t *testing.T, extra ...plugins.Plugin) *plugins.Hub {
	t.Helper()
	list := append([]plugins.Plugin{{
		Name: "Wilderness", Register: func(*plugins.Api) {},
	}}, Plugins()...)
	list = append(list, extra...)
	hub := plugins.NewHub(list, plugins.HubOptions{})
	hub.Load()
	return hub
}

// batch4Reset restores shared batch-4 state after a test.
func batch4Reset(t *testing.T) {
	t.Helper()
	shared.mu.Lock()
	members := shared.membersWorld
	list, open := shared.customShopList, shared.customShopOpen
	source := shared.omnishopSource
	wilderness := shared.wilderness
	save := shared.saveRequester
	shared.mu.Unlock()
	t.Cleanup(func() {
		shared.mu.Lock()
		shared.membersWorld = members
		shared.customShopList, shared.customShopOpen = list, open
		shared.omnishopSource = source
		shared.wilderness = wilderness
		shared.saveRequester = save
		shared.bossHudStates = map[*game.Player]*bossHudState{}
		shared.bossNpcIDs = map[int]bool{}
		shared.bossWatchers = map[*game.NPC]map[*game.Player]bool{}
		shared.buffTimerStates = map[*game.Player][]buffTimerValue{}
		shared.buffEffectStates = map[*game.Player]map[string]int{}
		shared.bankSpaceMenus = map[*game.Player][]func(){}
		shared.priceCheckers = map[*game.Player]*priceChecker{}
		shared.customShopSelect = map[*game.Player]int{}
		shared.maxHitsSignatures = map[*game.Player]string{}
		shared.omnishopShops = map[int]*omnishopShop{}
		shared.mu.Unlock()
	})
}

// batch4Defs extends fakeItemDefs with the batch-4
// capabilities (stackable/sellable/noted/note/examine).
type batch4Defs struct {
	fakeItemDefs
	stackable map[int]bool
	sellable  map[int]bool
	noted     map[int]bool
	noteID    map[int]int
	examines  map[int]string
}

func (d batch4Defs) IsStackable(id int) bool   { return d.stackable[id] }
func (d batch4Defs) IsSellable(id int) bool    { return d.sellable[id] }
func (d batch4Defs) IsNoted(id int) bool       { return d.noted[id] }
func (d batch4Defs) NoteID(id int) int         { return d.noteID[id] }
func (d batch4Defs) ItemExamine(id int) string { return d.examines[id] }

func hasWidgetScript(sess *fakeSender, id int) bool {
	for _, script := range sess.widgetScripts {
		if script == id {
			return true
		}
	}
	return false
}

func lastMessage(sess *fakeSender) string {
	if len(sess.messages) == 0 {
		return ""
	}
	return sess.messages[len(sess.messages)-1]
}

func TestBossHudShowUpdateExtraHide(t *testing.T) {
	batch4Reset(t)
	hub := batch4Hub(t)
	p, sess := testPlayer()
	hub.EmitCustomEvent("boss-hud:show", map[string]any{
		"player": p, "npcId": 1234, "current": 50, "maximum": 100,
		"colours": []int{1, 2, 3},
	})
	if sess.varps[bossHudNPCVarp] != 1234 || sess.varbits[bossHudCurrentVarbit] != 50 ||
		sess.varbits[bossHudMaximumVarbit] != 100 || sess.varbits[bossHudBossVarbit] != 1 {
		t.Fatalf("show sends varps=%v varbits=%v", sess.varps, sess.varbits)
	}
	if len(sess.colours) != 3 || sess.colours[0] != [2]int{bossUID(14), 1} {
		t.Fatalf("colours = %v", sess.colours)
	}
	if !hasWidgetScript(sess, bossHudOpenScript) || !hasWidgetScript(sess, bossHudFadeInScript) {
		t.Fatalf("scripts = %v", sess.widgetScripts)
	}
	// Unchanged update: no redraw. Changed current + colours: redraw.
	hub.EmitCustomEvent("boss-hud:update", map[string]any{
		"player": p, "current": 50, "colours": []int{1, 2, 3},
	})
	if hasWidgetScript(sess, bossHudRedrawScript) {
		t.Fatal("unchanged update redrew")
	}
	hub.EmitCustomEvent("boss-hud:update", map[string]any{
		"player": p, "current": 40, "colours": []any{4, 5, 6},
	})
	if sess.varbits[bossHudCurrentVarbit] != 40 || !hasWidgetScript(sess, bossHudRedrawScript) {
		t.Fatalf("update varbits=%v scripts=%v", sess.varbits, sess.widgetScripts)
	}
	// Extra bar show/hide.
	hub.EmitCustomEvent("boss-hud:extra", map[string]any{
		"player": p, "current": 5, "maximum": 10, "colours": []int{7, 8, 9},
	})
	if sess.varps[bossHudExtraVarp] != 1 || sess.varbits[bossHudExtraCurrent] != 5 ||
		sess.varbits[bossHudExtraMaximum] != 10 {
		t.Fatalf("extra sends varps=%v varbits=%v", sess.varps, sess.varbits)
	}
	found := false
	for _, script := range sess.scripts {
		if script.id == bossHudExtraRedraw {
			found = true
		}
	}
	if !found {
		t.Fatalf("extra redraw script missing: %+v", sess.scripts)
	}
	hub.EmitCustomEvent("boss-hud:extra", map[string]any{"player": p, "hidden": true})
	if sess.varps[bossHudExtraVarp] != 0 {
		t.Fatalf("extra hide varp = %v", sess.varps)
	}
	// Delayed hide clears after its ticks; a fresh show cancels it.
	hub.EmitCustomEvent("boss-hud:hide", map[string]any{"player": p, "afterTicks": 2})
	shared.bossProcess(p)
	if sess.varps[bossHudNPCVarp] != 1234 {
		t.Fatal("hide cleared early")
	}
	shared.bossProcess(p)
	if sess.varps[bossHudNPCVarp] != -1 || !sess.display[bossHudHP] {
		t.Fatalf("hide clear varps=%v display=%v", sess.varps, sess.display)
	}
	hub.EmitCustomEvent("boss-hud:show", map[string]any{
		"player": p, "npcId": 1234, "current": 10, "maximum": 100,
	})
	hub.EmitCustomEvent("boss-hud:hide", map[string]any{"player": p, "afterTicks": 2})
	hub.EmitCustomEvent("boss-hud:show", map[string]any{
		"player": p, "npcId": 1234, "current": 9, "maximum": 100,
	})
	for i := 0; i < 4; i++ {
		shared.bossProcess(p)
	}
	if sess.varps[bossHudNPCVarp] != 1234 || sess.varbits[bossHudCurrentVarbit] != 9 {
		t.Fatal("show did not cancel the pending hide")
	}
}

func TestBossHudStandardOverlay(t *testing.T) {
	batch4Reset(t)
	hub := batch4Hub(t)
	p, sess := testPlayer()
	npc := game.NewNPC(42, game.Location{X: 3222, Y: 3219})
	npc.SetHitpoints(7)
	// Bind combatant identities, as the combat tick does.
	p.GetCombat()
	npc.GetCombat()
	hub.EmitCustomEvent("combat:hit-rolled", &game.CombatHitRolledEvent{
		Attacker: &p.Mobile, Target: &npc.Mobile,
	})
	if sess.varps[bossHudNPCVarp] != 42 || sess.varbits[bossHudCurrentVarbit] != 7 ||
		sess.varbits[bossHudMaximumVarbit] != 10 || sess.varbits[bossHudBossVarbit] != 0 {
		t.Fatalf("standard show varps=%v varbits=%v", sess.varps, sess.varbits)
	}
	npc.SetHitpoints(3)
	hub.EmitCustomEvent("combat:damage-applied", &game.CombatDamageAppliedEvent{
		Target: &npc.Mobile,
	})
	if sess.varbits[bossHudCurrentVarbit] != 3 {
		t.Fatalf("damage update varbit = %d", sess.varbits[bossHudCurrentVarbit])
	}
	// Idle fade after 8 ticks, clear 4 ticks later.
	for i := 0; i < bossHudStandardFade; i++ {
		shared.bossProcess(p)
	}
	if !hasWidgetScript(sess, bossHudFadeOutScript) {
		t.Fatalf("idle fade scripts = %v", sess.widgetScripts)
	}
	for i := 0; i < bossHudHideAfterTicks; i++ {
		shared.bossProcess(p)
	}
	if sess.varps[bossHudNPCVarp] != -1 {
		t.Fatal("standard overlay did not clear")
	}
	// Disabled standard overlay stays hidden.
	p2, sess2 := testPlayer()
	p2.GetCombat()
	sess2.varbits[bossHudStandardDisable] = 1
	hub.EmitCustomEvent("combat:hit-rolled", &game.CombatHitRolledEvent{
		Attacker: &p2.Mobile, Target: &npc.Mobile,
	})
	if len(sess2.varpSends) != 0 {
		t.Fatalf("disabled overlay sent %v", sess2.varpSends)
	}
	// Boss mode wins over the standard leg.
	hub.EmitCustomEvent("boss-hud:show", map[string]any{
		"player": p, "npcId": 999, "current": 1, "maximum": 2,
	})
	hub.EmitCustomEvent("combat:hit-rolled", &game.CombatHitRolledEvent{
		Attacker: &p.Mobile, Target: &npc.Mobile,
	})
	if sess.varps[bossHudNPCVarp] != 999 {
		t.Fatal("standard leg overrode boss mode")
	}
}

func TestBuffTimers(t *testing.T) {
	batch4Reset(t)
	hub := batch4Hub(t)
	hub.SetCycleSource(func() int64 { return 1000 })
	p, sess := testPlayer()
	now := nowMillis()
	p.SetAttribute("potions:stamina:end", now+61000)
	p.SetAttribute("combat:dragonfire:protection", map[string]any{
		"tier": 2, "endsAt": now + 120000,
	})
	p.SetAttribute("tele-block:until", int64(1100))
	p.SetAttribute("charge:until", int64(1010))
	p.SetAttribute("potions:divine:state", map[string]any{
		"endsAt": now + 60000,
		"targets": []any{
			map[string]any{"skillIndex": 0, "endsAt": now + 60000, "base": 99},
			map[string]any{"skillIndex": 2, "endsAt": now + 60000},
			map[string]any{"skillIndex": 1, "endsAt": now + 60000},
		},
	})
	p.Equipment().SetItem(game.AmmunitionSlot, game.NewItem(886, 50))
	shared.buffSync(p, true)
	for id, want := range map[int]int{
		buffAntifireSecondsVarp: 120, buffAntifireTypeVarp: 2,
		buffTeleblockSecondsVarp: 60, buffStaminaSecondsVarp: 61,
		buffChargeVarp: 5, buffAmmoTypeVarp: 886, buffAmmoAmountVarp: 50,
		buffAmmoWeaponVarp: -1, buffGroupGatheringVarp: -1,
	} {
		if sess.varps[id] != want {
			t.Errorf("varp %d = %d, want %d", id, sess.varps[id], want)
		}
	}
	for id, want := range map[int]int{
		buffSuperAntifireVarbit: 10, buffAntifireVarbit: 0,
		buffTeleblockVarbit: 100, buffStaminaDuration: 11,
		buffStaminaActiveVarbit: 1, 8429: 100, buffDivineAttackBase: 99,
		13663: 100,
	} {
		if sess.varbits[id] != want {
			t.Errorf("varbit %d = %d, want %d", id, sess.varbits[id], want)
		}
	}
	// Unchanged tick sends nothing new.
	sends := len(sess.varpSends)
	shared.buffSync(p, false)
	if len(sess.varpSends) != sends {
		t.Fatalf("unchanged sync resent varps: %v", sess.varpSends[sends:])
	}
	// Expiry clears.
	p.SetAttribute("potions:stamina:end", nil)
	shared.buffSync(p, false)
	if sess.varps[buffStaminaSecondsVarp] != 0 || sess.varbits[buffStaminaActiveVarbit] != 0 {
		t.Fatalf("stamina expiry varps=%v varbits=%v", sess.varps, sess.varbits)
	}
}

func TestBankSpaceCapacityTooltipFull(t *testing.T) {
	batch4Reset(t)
	hub := batch4Hub(t)
	SetMembersWorld(true)
	p, sess := testPlayer()
	p.EmitCustomEvent = hub.EmitCustomEvent
	// Members base 900 + 40 Jagex Account, no PIN, no blocks.
	if got := game.BankCapacity(p); got != 940 {
		t.Fatalf("members capacity = %d, want 940", got)
	}
	p.SetAttribute("bank-pin:hash", "set")
	if got := game.BankCapacity(p); got != 960 {
		t.Fatalf("members+PIN capacity = %d, want 960", got)
	}
	p.SetAttribute(bankSpaceBlocksAttr, 2)
	if got := game.BankCapacity(p); got != 1060 {
		t.Fatalf("members+PIN+2 blocks = %d, want 1060", got)
	}
	SetMembersWorld(false)
	if got := game.BankCapacity(p); got != 560 {
		t.Fatalf("f2p+PIN+2 blocks = %d, want 560", got)
	}
	SetMembersWorld(true)
	// Opened: capacity text + tooltip script.
	hub.EmitCustomEvent("bank:opened", game.BankOpenedEvent{Player: p})
	if sess.strings[bankSpaceCapacityTxt] != "1060" {
		t.Fatalf("capacity text = %q", sess.strings[bankSpaceCapacityTxt])
	}
	found := false
	for _, script := range sess.scripts {
		if script.id == bankSpaceTooltipScr &&
			strings.Contains(script.args[0].StringValue(), "Members' capacity: 900") &&
			strings.Contains(script.args[0].StringValue(), "+100 that you've purchased.") {
			found = true
		}
	}
	if !found {
		t.Fatalf("tooltip script missing: %+v", sess.scripts)
	}
	// Full without a PIN rewrites the message; with one it stands.
	p2, _ := testPlayer()
	full := &game.BankFullEvent{Player: p2, Message: "Not enough space in bank."}
	hub.EmitCustomEvent("bank:full", full)
	if full.Message != bankSpaceData.fullWithoutPin {
		t.Fatalf("full message = %q", full.Message)
	}
	full = &game.BankFullEvent{Player: p, Message: "Not enough space in bank."}
	hub.EmitCustomEvent("bank:full", full)
	if full.Message != "Not enough space in bank." {
		t.Fatalf("full message with PIN = %q", full.Message)
	}
	// Login sends the bought-blocks varbit.
	hub.EmitPlayerLogin(&plugins.PlayerLoginEvent{Player: p, Username: p.Username})
	if sess.varbits[bankSpaceBlocksVarbit] != 2 {
		t.Fatalf("blocks varbit = %d", sess.varbits[bankSpaceBlocksVarbit])
	}
}

func TestBankSpaceBankerMenuAndPurchase(t *testing.T) {
	batch4Reset(t)
	hub := batch4Hub(t)
	SetMembersWorld(true)
	p, sess := testPlayer()
	p.EmitCustomEvent = hub.EmitCustomEvent
	// Menu insertion after the collect line.
	notice := &game.NpcDialogueMenuEvent{Player: p, Options: []definition.DialogueOptionStep{
		{Text: bankSpaceData.bankerAfter[0]},
		{Text: bankSpaceData.bankerAfter[1]},
		{Text: bankSpaceData.bankerAfter[2]},
		{Text: "What is this place?"},
	}}
	hub.EmitCustomEvent("npc-dialogue:menu", notice)
	if len(notice.Options) != 5 || notice.Options[3].Text != bankSpaceData.bankerChoice {
		t.Fatalf("menu options = %+v", notice.Options)
	}
	// Offer line rewrite.
	line := &game.NpcDialogueLineEvent{Player: p, Text: bankSpaceData.bankerOffer}
	hub.EmitCustomEvent("npc-dialogue:line", line)
	if !strings.Contains(line.Text, "up to 450 additional") {
		t.Fatalf("offer line = %q", line.Text)
	}
	// Open the purchase menu through the dialogue action.
	action := &game.NpcDialogueActionEvent{
		Player: p, Action: "open_interface", Target: bankSpaceTarget, NPCID: 5455,
	}
	hub.EmitCustomEvent("npc-dialogue:action", action)
	if !action.Handled || p.GetInterfaceId() != bankSpaceMenuGroup {
		t.Fatalf("action handled=%v interface=%d", action.Handled, p.GetInterfaceId())
	}
	if len(sess.subOpens) == 0 || sess.subOpens[len(sess.subOpens)-1] !=
		[3]int{bankSpaceMainModal, bankSpaceMenuGroup, 0} {
		t.Fatalf("menu mount = %v", sess.subOpens)
	}
	// Purchase one block: 600k in inventory + 500k in bank.
	p.SetItemDefinitions(batch4Defs{stackable: map[int]bool{bankSpaceCoinsID: true}})
	p.Inventory().Adds(bankSpaceCoinsID, 600000)
	p.Bank(0).Adds(bankSpaceCoinsID, 500000)
	saved := ""
	SetSaveRequester(func(_ *game.Player, reason string) { saved = reason })
	shared.bankSpacePurchase(p, 1, bankSpaceCostOf(p, 1))
	if bankSpaceBlocks(p) != 1 || sess.varbits[bankSpaceBlocksVarbit] != 1 {
		t.Fatalf("blocks = %d varbit %d", bankSpaceBlocks(p), sess.varbits[bankSpaceBlocksVarbit])
	}
	if p.Inventory().GetAmount(bankSpaceCoinsID) != 0 ||
		p.Bank(0).GetAmount(bankSpaceCoinsID) != 100000 {
		t.Fatalf("coins inv=%d bank=%d", p.Inventory().GetAmount(bankSpaceCoinsID),
			p.Bank(0).GetAmount(bankSpaceCoinsID))
	}
	if saved != "bank-space-purchase" {
		t.Fatalf("save reason = %q", saved)
	}
	if got := game.BankCapacity(p); got != 990 {
		t.Fatalf("capacity after purchase = %d, want 990", got)
	}
}

func TestPriceCheckerDepositWithdrawReturn(t *testing.T) {
	batch4Reset(t)
	hub := batch4Hub(t)
	p, sess := testPlayer()
	p.SetItemDefinitions(batch4Defs{
		fakeItemDefs: fakeItemDefs{ge: map[int]int{4151: 1500000, 995: 1, 11849: 0}},
		stackable:    map[int]bool{995: true},
		sellable:     map[int]bool{4151: true, 995: true, 11849: true},
	})
	p.Inventory().Adds(4151, 2)
	p.Inventory().Adds(995, 100)
	p.Inventory().Adds(11849, 1)
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: priceCheckerOpenButton, Action: 1,
	})
	if len(sess.ifaceOpens) != 1 || sess.ifaceOpens[0] != priceCheckerGroup {
		t.Fatalf("iface opens = %v", sess.ifaceOpens)
	}
	// The fake sender does not set the interface id; the real
	// session's SendInterface does.
	p.SetInterfaceId(priceCheckerGroup)
	checker := shared.priceCheckerOf(p)
	// Deposit one whip from its slot (action 1).
	slot := p.Inventory().GetSlotForItemID(4151)
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: priceCheckerSideItems, Action: 1,
		ItemID: 4151, HasItemID: true, Slot: slot, HasSlot: true,
	})
	if checker.amountOf(4151) != 1 || p.Inventory().GetAmount(4151) != 1 {
		t.Fatalf("checker whip=%d inv=%d", checker.amountOf(4151), p.Inventory().GetAmount(4151))
	}
	if sess.strings[priceCheckerOutput] !=
		"Total guide price:<br><col=ffffff>1,500,000</col>" {
		t.Fatalf("total = %q", sess.strings[priceCheckerOutput])
	}
	if len(sess.inventories) == 0 || sess.inventories[len(sess.inventories)-1].id != priceCheckerInventoryID {
		t.Fatalf("inventory sends = %+v", sess.inventories)
	}
	// Worthless item refused; deposit-all takes the rest with value.
	slot = p.Inventory().GetSlotForItemID(11849)
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: priceCheckerSideItems, Action: 1,
		ItemID: 11849, HasItemID: true, Slot: slot, HasSlot: true,
	})
	if lastMessage(sess) != "There's no point pricechecking that item. It has no value." {
		t.Fatalf("message = %q", lastMessage(sess))
	}
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: priceCheckerDepositAll, Action: 1,
	})
	if checker.amountOf(4151) != 2 || checker.amountOf(995) != 100 ||
		checker.amountOf(11849) != 0 {
		t.Fatalf("after deposit-all whip=%d coins=%d mark=%d",
			checker.amountOf(4151), checker.amountOf(995), checker.amountOf(11849))
	}
	// Withdraw the coins (action 4 = all).
	coinSlot := -1
	for i, item := range checker.items {
		if item.ID() == 995 {
			coinSlot = i
		}
	}
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: priceCheckerContainer, Action: 4,
		ItemID: 995, HasItemID: true, Slot: coinSlot, HasSlot: true,
	})
	if checker.amountOf(995) != 0 || p.Inventory().GetAmount(995) != 100 {
		t.Fatalf("withdraw coins checker=%d inv=%d", checker.amountOf(995),
			p.Inventory().GetAmount(995))
	}
	// Close returns the whips.
	hub.EmitCustomEvent("interface:closed", game.InterfaceClosedEvent{
		Player: p, InterfaceID: priceCheckerGroup,
	})
	if checker.amountOf(4151) != 0 || p.Inventory().GetAmount(4151) != 2 {
		t.Fatalf("return whip checker=%d inv=%d", checker.amountOf(4151),
			p.Inventory().GetAmount(4151))
	}
}

func TestPriceCheckerReturnOverflowDrops(t *testing.T) {
	batch4Reset(t)
	batch4Hub(t)
	p, sess := testPlayer()
	p.SetItemDefinitions(batch4Defs{
		fakeItemDefs: fakeItemDefs{ge: map[int]int{4151: 10}},
		sellable:     map[int]bool{4151: true},
	})
	checker := shared.priceCheckerOf(p)
	checker.add(game.NewItem(4151, 1))
	// Fill the inventory so nothing fits back.
	for slot := 0; slot < p.Inventory().Capacity(); slot++ {
		p.Inventory().SetItem(slot, game.NewItem(1000+slot, 1))
	}
	dropped := []game.Item{}
	old := game.Hooks.DropGroundItem
	game.Hooks.DropGroundItem = func(item game.Item, _ game.Location, _ *game.Player) {
		dropped = append(dropped, item)
	}
	defer func() { game.Hooks.DropGroundItem = old }()
	shared.priceCheckerReturn(p, priceCheckerGroup)
	if len(dropped) != 1 || dropped[0].ID() != 4151 {
		t.Fatalf("dropped = %v", dropped)
	}
	if lastMessage(sess) !=
		"Your inventory is full, so your items from the price checker have been placed on the ground." {
		t.Fatalf("message = %q", lastMessage(sess))
	}
}

func TestCustomShopsOpenSelectToggleDelivery(t *testing.T) {
	batch4Reset(t)
	hub := batch4Hub(t)
	p, sess := testPlayer()
	p.SetItemDefinitions(batch4Defs{
		noteID:       map[int]int{4151: 4152},
		noted:        map[int]bool{4152: true},
		fakeItemDefs: fakeItemDefs{unNote: map[int]int{4152: 4151}},
	})
	opened := []int{}
	SetCustomShopSource(
		func() []CustomShopEntry {
			return []CustomShopEntry{
				{ID: 13, Name: "PK Weapon Shop", IconItemID: 13652},
				{ID: 14, Name: "Skilling Shop", IconItemID: -1},
			}
		},
		func(_ *game.Player, shopID, targetUID int) bool {
			opened = append(opened, shopID)
			if targetUID != csUID(csShopContainer) {
				t.Errorf("target uid = %d", targetUID)
			}
			p.SetInterfaceId(customShopsShopMain)
			return true
		},
	)
	shared.customShopsOpen(p, shared.customShopSelected(p, shared.customShops()))
	if len(opened) != 1 || opened[0] != 13 {
		t.Fatalf("opened = %v", opened)
	}
	if sess.strings[csUID(csLabelStart)] != "<col=ffffff>PK Weapon Shop</col>" ||
		sess.strings[csUID(csLabelStart+1)] != "Skilling Shop" {
		t.Fatalf("labels = %q %q", sess.strings[csUID(csLabelStart)],
			sess.strings[csUID(csLabelStart+1)])
	}
	if sess.strings[csUID(csNotedToggle)] != "Buy noted: <col=ff9040>Off</col>" {
		t.Fatalf("toggle = %q", sess.strings[csUID(csNotedToggle)])
	}
	if !sess.display[csUID(csLabelStart+2)] {
		t.Fatal("empty row not hidden")
	}
	// Select the second row.
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: csUID(csLabelStart + 1), Action: 1,
	})
	if len(opened) != 2 || opened[1] != 14 ||
		sess.strings[csUID(csLabelStart+1)] != "<col=ffffff>Skilling Shop</col>" {
		t.Fatalf("select opened=%v label=%q", opened, sess.strings[csUID(csLabelStart+1)])
	}
	// Toggle buy-noted on; delivery from the selected shop notes.
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: csUID(csNotedToggle), Action: 1,
	})
	if p.GetAttribute(customShopsBuyNotedAttr) != true ||
		sess.strings[csUID(csNotedToggle)] != "Buy noted: <col=00ff00>On</col>" {
		t.Fatalf("toggle on attr=%v text=%q", p.GetAttribute(customShopsBuyNotedAttr),
			sess.strings[csUID(csNotedToggle)])
	}
	delivery := &game.ShopDeliveryEvent{Player: p, ShopID: 14, ItemID: 4151, DeliverID: 4151, Amount: 1}
	hub.EmitCustomEvent("shop:delivery", delivery)
	if delivery.DeliverID != 4152 {
		t.Fatalf("deliver id = %d, want note 4152", delivery.DeliverID)
	}
	other := &game.ShopDeliveryEvent{Player: p, ShopID: 13, ItemID: 4151, DeliverID: 4151, Amount: 1}
	hub.EmitCustomEvent("shop:delivery", other)
	if other.DeliverID != 4151 {
		t.Fatal("other shop's delivery was noted")
	}
	// No source: nothing available.
	SetCustomShopSource(nil, nil)
	p2, sess2 := testPlayer()
	shared.customShopsOpen(p2, shared.customShopSelected(p2, shared.customShops()))
	if lastMessage(sess2) != "No custom shops are available." {
		t.Fatalf("message = %q", lastMessage(sess2))
	}
}

type batch4Spell struct {
	id     int
	maxHit int
}

func (s batch4Spell) SpellID() int                    { return s.id }
func (s batch4Spell) MaximumHit() int                 { return s.maxHit }
func (s batch4Spell) BaseExperience() int             { return 0 }
func (s batch4Spell) SplashExperience() int           { return 0 }
func (s batch4Spell) AttackSpeed() int                { return 0 }
func (s batch4Spell) HitDelay() int                   { return -1 }
func (s batch4Spell) CanCast(*game.Player, bool) bool { return true }
func (s batch4Spell) CanCastOnTarget(*game.Player, *game.Mobile) bool {
	return true
}
func (s batch4Spell) StartCast(*game.Mobile, *game.Mobile)             {}
func (s batch4Spell) FinishCast(*game.Mobile, *game.Mobile, bool, int) {}
func (s batch4Spell) SpellRadius() int                                 { return 0 }

func TestMaxHitsInterface(t *testing.T) {
	batch4Reset(t)
	batch4Hub(t)
	game.RegisterCombatSpellNamed(990001, "TEST_BOLT", batch4Spell{id: 990001, maxHit: 12})
	game.RegisterCombatSpellNamed(990002, "TEST_BIND", batch4Spell{id: 990002, maxHit: 0})
	defer game.UnregisterCombatSpell(990001)
	defer game.UnregisterCombatSpell(990002)
	if got := maxHitsSpellName("FIRE_BOLT"); got != "Fire Bolt" {
		t.Fatalf("spell name = %q", got)
	}
	p, sess := testPlayer()
	shared.maxHitsOpen(p)
	if p.GetAttribute(maxHitsCloseAttr) != maxHitsGroup {
		t.Fatalf("close attr = %v", p.GetAttribute(maxHitsCloseAttr))
	}
	if len(sess.subOpens) != 1 || sess.subOpens[0] != [3]int{maxHitsOverlayHost, maxHitsGroup, 1} {
		t.Fatalf("mount = %v", sess.subOpens)
	}
	if !strings.HasPrefix(sess.strings[mhUID(mhMeleeNormal)], "Max hit: ") ||
		!strings.HasPrefix(sess.strings[mhUID(mhRangedNormal)], "Max hit: ") {
		t.Fatalf("normal rows = %q %q", sess.strings[mhUID(mhMeleeNormal)],
			sess.strings[mhUID(mhRangedNormal)])
	}
	if sess.strings[mhUID(mhMeleeSpecial)] != "No special\nattack available" {
		t.Fatalf("melee special = %q", sess.strings[mhUID(mhMeleeSpecial)])
	}
	foundBolt, foundBind := false, false
	for row := 0; row < maxHitsMagicRows; row++ {
		text := sess.strings[mhUID(mhMagicRowStart+row)]
		if strings.HasPrefix(text, "Test Bolt: ") {
			foundBolt = true
		}
		if strings.HasPrefix(text, "Test Bind") {
			foundBind = true
		}
	}
	if !foundBolt || foundBind {
		t.Fatalf("magic rows bolt=%v bind=%v", foundBolt, foundBind)
	}
	// Signature gate: an unchanged process render sends nothing.
	sess.strings = map[int]string{}
	shared.maxHitsRender(p, false)
	if len(sess.strings) != 0 {
		t.Fatalf("unchanged render sent %v", sess.strings)
	}
	shared.maxHitsRender(p, true)
	if len(sess.strings) == 0 {
		t.Fatal("forced render sent nothing")
	}
}

// fakeOmnishopSource is an in-memory cache DB for Omnishop.
type fakeOmnishopSource struct {
	rows       map[int]*cache.DbRowType
	names      map[int]string
	ids        map[string]int
	columns    map[string]int
	nextColumn int
	varps      map[string]int
	components map[string]int
	enums      map[int]map[int]int
}

func newFakeOmnishopSource() *fakeOmnishopSource {
	return &fakeOmnishopSource{
		rows: map[int]*cache.DbRowType{}, names: map[int]string{},
		ids: map[string]int{}, columns: map[string]int{}, nextColumn: 1,
		varps: map[string]int{
			omnishopVarpSelected: 3869, omnishopVarpSideSelected: 3870,
			omnishopVarpLastShop: 3874,
		},
		components: map[string]int{
			omnishopCompList: (819 << 16) | 10, omnishopCompRequestInfo: (819 << 16) | 11,
			omnishopCompSideItems: (806 << 16) | 0, omnishopCompSideInfo: (806 << 16) | 1,
			omnishopCompSideClose: (806 << 16) | 2,
			omnishopCompBuy[0]:    (819 << 16) | 20, omnishopCompBuy[1]: (819 << 16) | 21,
			omnishopCompBuy[2]: (819 << 16) | 22, omnishopCompBuy[3]: (819 << 16) | 23,
			omnishopCompSell[0]: (806 << 16) | 30, omnishopCompSell[1]: (806 << 16) | 31,
			omnishopCompSell[2]: (806 << 16) | 32, omnishopCompSell[3]: (806 << 16) | 33,
		},
		enums: map[int]map[int]int{omnishopQuantityEnum: {7: 3}},
	}
}

func (f *fakeOmnishopSource) col(table, column string) int {
	key := table + "/" + column
	if id, ok := f.columns[key]; ok {
		return id
	}
	f.columns[key] = f.nextColumn
	f.nextColumn++
	return f.columns[key]
}

func (f *fakeOmnishopSource) set(rowID int, table, column string, values ...any) {
	row := f.rows[rowID]
	if row == nil {
		row = cache.NewDbRowType(rowID)
		f.rows[rowID] = row
	}
	row.Columns[f.col(table, column)] = values
}

func (f *fakeOmnishopSource) dbRowID(name string) (int, bool) {
	id, ok := f.ids[name]
	return id, ok
}
func (f *fakeOmnishopSource) dbRowName(id int) string { return f.names[id] }
func (f *fakeOmnishopSource) dbRow(id int) *cache.DbRowType {
	return f.rows[id]
}
func (f *fakeOmnishopSource) dbColumn(table, column string) int {
	return f.col(table, column)
}
func (f *fakeOmnishopSource) enumValue(enumID, key int) (int, bool) {
	value, ok := f.enums[enumID][key]
	return value, ok
}
func (f *fakeOmnishopSource) varpID(name string) (int, bool) {
	id, ok := f.varps[name]
	return id, ok
}
func (f *fakeOmnishopSource) componentID(name string) (int, bool) {
	id, ok := f.components[name]
	return id, ok
}

// omnishopFixture builds shop row 100: whip (100 coins,
// sellable), restricted mark (10, ultimate-restricted),
// noted dragon bones capped at 2 (5), single ticket (1).
func omnishopFixture() *fakeOmnishopSource {
	f := newFakeOmnishopSource()
	f.ids["test_shop"] = 100
	f.names[100] = "test_shop"
	f.names[200], f.names[201], f.names[202], f.names[203] =
		"whip", "mark", "bones", "ticket"
	f.set(100, omnishopTableShop, "omnishop_shop_stock", 200, 201, 202, 203)
	f.set(100, omnishopTableShop, "omnishop_buy_q1", 7)
	stock := func(row, obj, base int) {
		f.set(row, omnishopTableStock, "omnishop_stock_obj", obj)
		f.set(row, omnishopTableStock, "omnishop_stock_cost", 300, base)
	}
	stock(200, 4151, 100)
	f.set(200, omnishopTableStock, "omnishop_stock_sellable", 1)
	stock(201, 11849, 10)
	f.set(201, omnishopTableStock, "omnishop_stock_restricted", 1)
	f.set(201, omnishopTableStock, "omnishop_stock_restricted_uim", 1)
	stock(202, 536, 5)
	f.set(202, omnishopTableStock, "omnishop_stock_sold_noted", 1)
	f.set(202, omnishopTableStock, "omnishop_stock_max_purchase", 2)
	stock(203, 4154, 1)
	f.set(203, omnishopTableStock, "omnishop_stock_transaction_multiplier", 0)
	f.set(300, omnishopTableCurrency, "omnishop_currency_name_plural", "coins")
	f.set(300, omnishopTableCurrency, "omnishop_currency_obj", 995)
	return f
}

func zigzagVarints(values ...int) []byte {
	out := []byte{}
	for _, value := range values {
		u := uint32((value << 1) ^ (value >> 31))
		for {
			b := byte(u & 0x7f)
			u >>= 7
			if u == 0 {
				out = append(out, b)
				break
			}
			out = append(out, b|0x80)
		}
	}
	return out
}

func TestOmnishopOpenBuySell(t *testing.T) {
	batch4Reset(t)
	source := omnishopFixture()
	shared.mu.Lock()
	shared.omnishopSource = source
	shared.mu.Unlock()
	ultimate := false
	claim := false
	claimedBalance := 1000
	saves := 0
	hub := batch4Hub(t, plugins.Plugin{
		Name: "OmnishopOwnerStub",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("omnishop:describe", func(payload any) {
				payload.(*game.OmnishopDescribeRequest).Description = "A test item."
			})
			api.OnCustomEvent("omnishop:currency", func(payload any) {
				if !claim {
					return
				}
				request := payload.(*game.OmnishopCurrencyRequest)
				request.Balance = claimedBalance
				request.Set = func(value int) { claimedBalance = value }
			})
			api.OnCustomEvent("ironman:mode", func(payload any) {
				if ultimate {
					payload.(map[string]any)["mode"] = "ultimate"
				}
			})
			api.OnCustomEvent("persistence:save", func(any) { saves++ })
		},
	})
	p, sess := testPlayer()
	p.SetItemDefinitions(batch4Defs{
		stackable: map[int]bool{995: true},
		noteID:    map[int]int{536: 537},
		examines:  map[int]string{4151: "A weapon from the Abyss."},
	})
	p.Inventory().Adds(995, 250)
	request := &game.OmnishopOpenRequest{Player: p, Shop: "test_shop"}
	hub.EmitCustomEvent("omnishop:open", request)
	if !request.Handled || p.GetInterfaceId() != omnishopMain {
		t.Fatalf("open handled=%v interface=%d", request.Handled, p.GetInterfaceId())
	}
	if sess.varps[3874] != 100 || sess.varps[3869] != -1 || sess.varps[3870] != -1 {
		t.Fatalf("open varps = %v", sess.varps)
	}
	if len(sess.subOpens) != 2 || sess.subOpens[0] != [3]int{omnishopMainModal, omnishopMain, 0} ||
		sess.subOpens[1] != [3]int{omnishopSideModal, omnishopSide, omnishopSideType} {
		t.Fatalf("mounts = %v", sess.subOpens)
	}
	list := source.components[omnishopCompList]
	// Buy quantity button 1 is enum-driven: 3 at 100 coins,
	// 250 held, so two land and the third is too poor.
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: list, Action: 2, Slot: 0, HasSlot: true,
	})
	if p.Inventory().GetAmount(4151) != 2 || p.Inventory().GetAmount(995) != 50 {
		t.Fatalf("buy whip=%d coins=%d", p.Inventory().GetAmount(4151),
			p.Inventory().GetAmount(995))
	}
	if lastMessage(sess) != "You don't have enough coins." {
		t.Fatalf("message = %q", lastMessage(sess))
	}
	if saves == 0 {
		t.Fatal("persistence:save not emitted")
	}
	// Request-info trigger answers with the description.
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: source.components[omnishopCompRequestInfo],
		ScriptTrigger: true, ArgsData: zigzagVarints(100, 0),
	})
	if !hasWidgetScript(sess, omnishopScriptInfoUpdate) {
		t.Fatalf("info script missing: %v", sess.widgetScripts)
	}
	args := sess.widgetArgs[len(sess.widgetArgs)-1]
	if len(args) != 7 || args[3] != protocol.ScriptArgString("A test item.") {
		t.Fatalf("info args = %+v", args)
	}
	// Examine op.
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: list, Action: 10, Slot: 0, HasSlot: true,
	})
	if lastMessage(sess) != "A weapon from the Abyss." {
		t.Fatalf("examine = %q", lastMessage(sess))
	}
	// Restricted mark: select, buy once, second buy refused.
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: list, Action: 1, Slot: 12, HasSlot: true,
	})
	if sess.varps[3869] != 1 {
		t.Fatalf("selected varp = %d", sess.varps[3869])
	}
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: source.components[omnishopCompBuy[0]], Action: 1,
	})
	if p.Inventory().GetAmount(11849) != 1 || p.Inventory().GetAmount(995) != 40 {
		t.Fatalf("mark=%d coins=%d", p.Inventory().GetAmount(11849),
			p.Inventory().GetAmount(995))
	}
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: source.components[omnishopCompBuy[0]], Action: 1,
	})
	if lastMessage(sess) != omnishopMsgRestricted {
		t.Fatalf("restricted message = %q", lastMessage(sess))
	}
	// Sell one whip back at the 40% refund.
	whipSlot := p.Inventory().GetSlotForItemID(4151)
	side := source.components[omnishopCompSideItems]
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: side, Action: 1, Slot: whipSlot, HasSlot: true,
	})
	if sess.varps[3870] != whipSlot || !hasWidgetScript(sess, omnishopScriptSideSetup) {
		t.Fatalf("side select varp=%d scripts=%v", sess.varps[3870], sess.widgetScripts)
	}
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: source.components[omnishopCompSell[0]], Action: 1,
	})
	if p.Inventory().GetAmount(4151) != 1 || p.Inventory().GetAmount(995) != 80 {
		t.Fatalf("sell whip=%d coins=%d", p.Inventory().GetAmount(4151),
			p.Inventory().GetAmount(995))
	}
	if sess.varps[3870] != -1 {
		t.Fatalf("side selected after sell = %d", sess.varps[3870])
	}
	// Not sellable side item refused.
	markSlot := p.Inventory().GetSlotForItemID(11849)
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: side, Action: 2, Slot: markSlot, HasSlot: true,
	})
	if lastMessage(sess) != omnishopMsgNotSellable {
		t.Fatalf("sell refusal = %q", lastMessage(sess))
	}
	// Noted bones capped at max purchase 2 (buy-50 op).
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: list, Action: 5, Slot: 24, HasSlot: true,
	})
	if p.Inventory().GetAmount(537) != 2 || p.Inventory().GetAmount(995) != 70 {
		t.Fatalf("noted bones=%d coins=%d", p.Inventory().GetAmount(537),
			p.Inventory().GetAmount(995))
	}
	// Single ticket: buy-10 op still buys one.
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: list, Action: 4, Slot: 36, HasSlot: true,
	})
	if p.Inventory().GetAmount(4154) != 1 || p.Inventory().GetAmount(995) != 69 {
		t.Fatalf("ticket=%d coins=%d", p.Inventory().GetAmount(4154),
			p.Inventory().GetAmount(995))
	}
	// Ultimate Ironman cannot buy the restricted mark.
	ultimate = true
	p2, sess2 := testPlayer()
	p2.Inventory().Adds(995, 100)
	hub.EmitCustomEvent("omnishop:open", &game.OmnishopOpenRequest{Player: p2, Shop: "100"})
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p2, ButtonID: list, Action: 2, Slot: 12, HasSlot: true,
	})
	if lastMessage(sess2) != omnishopMsgUltimate || p2.Inventory().GetAmount(11849) != 0 {
		t.Fatalf("ultimate message=%q mark=%d", lastMessage(sess2),
			p2.Inventory().GetAmount(11849))
	}
	ultimate = false
	// Claimed currency: the owner balance pays and refunds.
	claim = true
	p3, _ := testPlayer()
	p3.SetItemDefinitions(batch4Defs{stackable: map[int]bool{995: true}})
	hub.EmitCustomEvent("omnishop:open", &game.OmnishopOpenRequest{Player: p3, Shop: "test_shop"})
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p3, ButtonID: list, Action: 2, Slot: 0, HasSlot: true,
	})
	// Quantity 3 at 100 from the claimed 1000.
	if claimedBalance != 700 || p3.Inventory().GetAmount(4151) != 3 ||
		p3.Inventory().GetAmount(995) != 0 {
		t.Fatalf("claimed balance=%d whip=%d coins=%d", claimedBalance,
			p3.Inventory().GetAmount(4151), p3.Inventory().GetAmount(995))
	}
	whipSlot = p3.Inventory().GetSlotForItemID(4151)
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p3, ButtonID: side, Action: 2, Slot: whipSlot, HasSlot: true,
	})
	if claimedBalance != 740 || p3.Inventory().GetAmount(4151) != 2 {
		t.Fatalf("claimed refund balance=%d whip=%d", claimedBalance,
			p3.Inventory().GetAmount(4151))
	}
	// Unknown shop does not open.
	bad := &game.OmnishopOpenRequest{Player: p3, Shop: "nope"}
	hub.EmitCustomEvent("omnishop:open", bad)
	if bad.Handled {
		t.Fatal("unknown shop handled")
	}
}

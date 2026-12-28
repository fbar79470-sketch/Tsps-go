package grandexchange

// The exchange interface itself (GrandExchange.plugin.js:
// openGrandExchange / openCollectionBox / openHistory, home,
// refresh, start, chooseItem, the history screen and the
// register wiring for commands, clerks, booths and buttons).
// Confirming an offer is confirm.go; collecting is collect.go.

import (
	"regexp"
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Widget children and scripts the interface drives
// (GrandExchange.plugin.js head).
var (
	setupDescUID      = uid(27) // ge_offers:setup_desc
	detailsDescUID    = uid(16) // ge_offers:details_desc
	setupFeeInfoUID   = uid(29)
	detailsFeeInfoUID = uid(18)
	feePopupUID       = uid(32)
)

const (
	setDescriptionScript = 5730
	popupInterface       = 289
	popupTextScript      = 4212
	historyResetScript   = 1644
	historyEntryScript   = 1645
	historyRefreshScript = 1646
)

// feeInformation is FEE_INFORMATION verbatim (the OSRS fee
// popup text, issue #2983 screenshots).
const feeInformation = "Convenience Fees|" +
	"The Grand Exchange charges a fee for selling most items. This is typically 2% of the amount paid for each item, or 5,000,000 coins, whichever is lower.<br><br>" +
	"For very cheap items, a 2% fee rounds down to zero, so you don't pay any fee on them.<br><br>" +
	"When you offer items for sale, the menu shows how much money you'll receive once the fee is paid, and how this was calculated. However, you may receive more money than expected, if the buyer is offering a higher price; when this happens, the fee is calculated off the amount they paid.<br><br>" +
	"A few items are completely exempt from fees, such as bonds or various basic tools - no fee is charged when they are sold.|" +
	"Close"

// Button lists (COLLECTION_BUTTONS / EXCHANGE_BUTTONS /
// HISTORY_BUTTONS). Child 34 is the offer setup panel; its
// quantity and price controls are dynamic children (slot 1-13).
var collectionButtons = func() []int {
	buttons := make([]int, 10)
	for i := range buttons {
		buttons[i] = collectUID(i + 3)
	}
	return buttons
}()

var exchangeButtons = func() []int {
	buttons := []int{setupFeeInfoUID, detailsFeeInfoUID, uid(3), uid(4), uid(6), uid(23), uid(24), uid(26), uid(30), uid(34)}
	for i := 0; i < 8; i++ {
		buttons = append(buttons, uid(i+7))
	}
	return buttons
}()

var historyButtons = []int{historyUID(2), historyUID(3)}

// --- per-player interface state (the TS WeakMaps/Sets) ------

func (s *state) draft(p *game.Player) *offer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.drafts[p]
}

func (s *state) setDraft(p *game.Player, o *offer) {
	s.mu.Lock()
	s.drafts[p] = o
	s.mu.Unlock()
}

func (s *state) clearDraft(p *game.Player) {
	s.mu.Lock()
	delete(s.drafts, p)
	s.mu.Unlock()
}

// viewingSlot is viewing.get(player): the slot whose offer
// details are open, or -1.
func (s *state) viewingSlot(p *game.Player) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slot, ok := s.viewing[p]; ok {
		return slot
	}
	return -1
}

func (s *state) setViewing(p *game.Player, slot int) {
	s.mu.Lock()
	s.viewing[p] = slot
	s.mu.Unlock()
}

func (s *state) clearViewing(p *game.Player) {
	s.mu.Lock()
	delete(s.viewing, p)
	s.mu.Unlock()
}

func (s *state) isSearching(p *game.Player) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.searching[p]
}

func (s *state) setSearching(p *game.Player, on bool) {
	s.mu.Lock()
	if on {
		s.searching[p] = true
	} else {
		delete(s.searching, p)
	}
	s.mu.Unlock()
}

func (s *state) isHistoryOpen(p *game.Player) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.historyOpen[p]
}

func (s *state) setHistoryOpen(p *game.Player, on bool) {
	s.mu.Lock()
	if on {
		s.historyOpen[p] = true
	} else {
		delete(s.historyOpen, p)
	}
	s.mu.Unlock()
}

// draftActive is active(player, offer): the exchange is open
// on this draft.
func (s *state) draftActive(p *game.Player, o *offer) bool {
	return p.GetInterfaceId() == geInterface && s.draft(p) == o
}

// sendFlags is sendInterfaceFlags(uid, flags); the skeleton
// sender carries only the range form, so the single-widget
// packet goes through SendPacket.
func sendFlags(p *game.Player, widgetUID, flags int) {
	if snd := senderOf(p); snd != nil {
		snd.SendPacket(protocol.EncodeWidgetSetFlags(widgetUID, flags))
	}
}

// --- entry guards -------------------------------------------

// refusedEntry is refusedEntry: "grand-exchange:can-open"
// lets other content keep a player out.
func (s *state) refusedEntry(p *game.Player) bool {
	request := map[string]any{"player": p, "allow": true, "message": nil}
	s.emit("grand-exchange:can-open", request)
	if allow, _ := request["allow"].(bool); allow {
		return false
	}
	if message, _ := request["message"].(string); message != "" {
		p.SendMessage(message)
	}
	return true
}

// pinLocked emits the "bank-pin:guard" request (the Bank PIN
// guards trading at the exchange, Wiki: Bank_PIN); a locked
// PIN asks first, then resume reopens. delay is sent only
// when non-nil (the collection box passes 0).
func (s *state) pinLocked(p *game.Player, delay *int, resume func()) bool {
	pin := map[string]any{"player": p, "feature": "grand-exchange", "resume": resume}
	if delay != nil {
		pin["delay"] = *delay
	}
	s.emit("bank-pin:guard", pin)
	locked, _ := pin["locked"].(bool)
	return locked
}

// --- opening -------------------------------------------------

// openGrandExchange is openGrandExchange: the offers screen
// with the side inventory panel.
func (s *state) openGrandExchange(p *game.Player) bool {
	if s.refusedEntry(p) {
		return true
	}
	if s.pinLocked(p, nil, func() { s.openGrandExchange(p) }) {
		return true
	}
	if id := p.GetInterfaceId(); id == geInterface || id == geHistory || id == geCollect {
		if snd := senderOf(p); snd != nil {
			snd.SendInterfaceRemoval()
		}
		s.setHistoryOpen(p, false)
	}
	if p.Busy() {
		p.SendMessage("Finish what you are doing before opening the Grand Exchange.")
		return true
	}
	p.MovementQueue().Reset(true)
	p.Skills().StopSkillable()
	s.home(p)
	snd := senderOf(p)
	p.SetInterfaceId(geInterface)
	if snd != nil {
		snd.SendVarbit(taxRateVB, 1000/taxDivisor)
		snd.SendVarpLong(priceLongVarp, 1)
	}
	// The GE on-load script reads these before it creates offer
	// widgets. Varp 1151=0 is a real item (Dwarf remains), so
	// clearing it later is visibly too late.
	varps := s.allMarketVarps(p)
	varps[selectedItemVarp] = -1
	mountWithOptions(p, mainModalUID, geInterface, 0, protocol.WidgetOpenSubOptions{
		Varps:   varps,
		Varbits: map[int]int{sellVB: 0, quantityVB: 1, selectedSlotVB: 0},
	})
	if snd != nil {
		snd.SendSubInterface(sideModalUID, geSide, 3)
		// Keep the server value in sync for clients that process
		// transmitters only after the sub-interface has mounted.
		snd.SendVarp(selectedItemVarp, -1)
	}
	sendInterfaceScript(p, 786, nil, nil, nil, s.allCollections(p))
	p.Inventory().RefreshItems()
	if snd != nil {
		// Scripts 794/798: child 2 views offers; children 3/4
		// create buy/sell offers.
		for child := 7; child <= 14; child++ {
			snd.SendInterfaceFlagsRange(uid(child), 2, 4, 2)
		}
		snd.SendInterfaceFlagsRange(uid(26), 0, 16, 2)
	}
	sendFlags(p, uid(30), 2)
	sendFlags(p, uid(4), 2)
	sendFlags(p, setupFeeInfoUID, 2)
	sendFlags(p, detailsFeeInfoUID, 2)
	if snd != nil {
		// Script 816 creates backgrounds at 0/1 and collection
		// items at 2/3. Bits 1-3 enable Collect-notes,
		// Collect-items, and Bank.
		snd.SendInterfaceFlagsRange(uid(24), 2, 3, 14)
		// Scripts 793/819 create the Collect button under 6
		// (ops 1-2) and Abort/Modify under 23.
		snd.SendInterfaceFlagsRange(uid(6), 0, 1, 6)
		snd.SendInterfaceFlagsRange(uid(23), 0, 1, 2)
		// Same item operations as the normal inventory panel.
		snd.SendInterfaceFlagsRange(geSide<<16, 0, 27, 1086)
	}
	p.SendMessage("Grand Exchange: live guide prices. Fills depend on trade volume and your price; buy limits reset every four hours.")
	return true
}

// openCollectionBox is openCollectionBox: the collection box
// on its own (any banker or booth's Collect).
func (s *state) openCollectionBox(p *game.Player) bool {
	// A locked Bank PIN asks first, under the Grand Exchange's
	// title; the right PIN opens the box at once.
	delay := 0
	if s.pinLocked(p, &delay, func() { s.openCollectionBox(p) }) {
		return true
	}
	snd := senderOf(p)
	if id := p.GetInterfaceId(); id == geInterface || id == geHistory || id == geCollect {
		if snd != nil {
			snd.SendInterfaceRemoval()
		}
	}
	if p.Busy() {
		p.SendMessage("Finish what you are doing before opening the Collection Box.")
		return true
	}
	p.MovementQueue().Reset(true)
	p.Skills().StopSkillable()
	s.home(p)
	p.SetInterfaceId(geCollect)
	mountWithOptions(p, mainModalUID, geCollect, 0, protocol.WidgetOpenSubOptions{
		Varps: s.allMarketVarps(p),
	})
	s.refreshCollectionBox(p)
	if snd != nil {
		// Script 789 puts the two collection items at dynamic
		// children 3 and 4.
		for child := 5; child <= 12; child++ {
			snd.SendInterfaceFlagsRange(collectUID(child), 3, 4, 14)
		}
	}
	sendFlags(p, collectUID(3), 2)
	sendFlags(p, collectUID(4), 2)
	if snd != nil {
		// Children 5-12 are slots 1-8; script 789 draws all of
		// them, so hide the members-only ones.
		for child := 5; child <= 12; child++ {
			snd.SendInterfaceDisplayState(collectUID(child), child-5 >= s.usableSlots())
		}
	}
	return true
}

// openHistory is openHistory: the clerk's History option, the
// trade history on its own, without the offers screen. Wiki:
// Bank_PIN guards trading at the exchange, not this list of
// past trades; its Exchange and Buy-offer buttons go through
// openGrandExchange, which asks for the PIN.
func (s *state) openHistory(p *game.Player) bool {
	if s.refusedEntry(p) {
		return true
	}
	if id := p.GetInterfaceId(); id == geInterface || id == geHistory || id == geCollect {
		if snd := senderOf(p); snd != nil {
			snd.SendInterfaceRemoval()
		}
		s.setHistoryOpen(p, false)
	}
	if p.Busy() {
		p.SendMessage("Finish what you are doing before opening the Grand Exchange.")
		return true
	}
	p.MovementQueue().Reset(true)
	p.Skills().StopSkillable()
	s.home(p)
	p.SetInterfaceId(geHistory)
	s.showHistory(p)
	return true
}

// --- screens -------------------------------------------------

// home is home: back to the offers list, no draft, no search.
func (s *state) home(p *game.Player) {
	s.closeSearch(p)
	s.clearDraft(p)
	s.clearViewing(p)
	if snd := senderOf(p); snd != nil {
		snd.AbortInputPrompt()
		snd.SendVarp(selectedItemVarp, -1)
		snd.SendVarbit(sellVB, 0)
		snd.SendVarbit(quantityVB, 1)
		snd.SendVarpLong(priceLongVarp, 1)
		snd.SendVarbit(selectedSlotVB, 0)
	}
}

// feeLabel is feeLabel: the convenience-fee line under a sell
// offer's item.
func (s *state) feeLabel(p *game.Player, o *offer) string {
	if o.Sell && o.ItemID > 0 {
		if s.taxExempt(p, o.ItemID) {
			return "Convenience fee: None"
		}
		return "Convenience fee: 2%"
	}
	return ""
}

// examine is examine: the item's examine text for the
// description script.
func examine(p *game.Player, itemID int) string {
	if itemID > 0 {
		return examineText(p, itemID)
	}
	return ""
}

// refresh is refresh: the draft offer's setup screen state.
func (s *state) refresh(p *game.Player, o *offer) {
	if snd := senderOf(p); snd != nil {
		snd.SendVarp(selectedItemVarp, o.ItemID)
		snd.SendVarbit(taxRateVB, taxRateValue(s, p, o.ItemID))
		snd.SendVarbit(sellVB, boolInt(o.Sell))
		snd.SendVarbit(quantityVB, o.Quantity)
		price := int64(1)
		if o.ItemID > 0 {
			price = int64(s.offerPrice(p, o))
		}
		snd.SendVarpLong(priceLongVarp, price)
		snd.SendVarbit(selectedSlotVB, o.Slot+1)
	}
	sendInterfaceScript(p, setDescriptionScript, []protocol.ScriptArg{
		protocol.ScriptArgString(examine(p, o.ItemID)),
		protocol.ScriptArgString(s.feeLabel(p, o)),
		protocol.ScriptArgInt(setupDescUID),
		protocol.ScriptArgInt(setupFeeInfoUID),
	}, nil, nil, nil)
}

// taxRateValue is the TAX_RATE varbit: 0 for a fee-exempt
// item, else 1000/TAX_DIVISOR (script 779 scales by 1,000).
func taxRateValue(s *state, p *game.Player, itemID int) int {
	if s.taxExempt(p, itemID) {
		return 0
	}
	return 1000 / taxDivisor
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// showCompleted is showCompleted: an existing offer's details
// screen.
func (s *state) showCompleted(p *game.Player, slot int) {
	o, ok := s.completedOffers(p)[slot]
	if !ok {
		return
	}
	s.clearDraft(p)
	s.setViewing(p, slot)
	if snd := senderOf(p); snd != nil {
		snd.AbortInputPrompt()
		snd.SendVarbit(taxRateVB, taxRateValue(s, p, o.ItemID))
		snd.SendVarp(selectedItemVarp, -1)
		snd.SendVarbit(selectedSlotVB, 0)
		snd.SendVarbit(selectedSlotVB, slot+1)
	}
	sendInterfaceScript(p, setDescriptionScript, []protocol.ScriptArg{
		protocol.ScriptArgString(examine(p, o.ItemID)),
		protocol.ScriptArgString(s.feeLabel(p, o)),
		protocol.ScriptArgInt(detailsDescUID),
		protocol.ScriptArgInt(detailsFeeInfoUID),
	}, nil, nil, nil)
}

// showHistory is showHistory: the trade-history list over
// whichever screen is open.
func (s *state) showHistory(p *game.Player) {
	s.setHistoryOpen(p, true)
	sendClientScript(p, 2524, -1, -1)
	if snd := senderOf(p); snd != nil {
		snd.SendSubInterface(mainModalUID, geHistory, 0)
	}
	sendClientScript(p, historyResetScript)
	entries := s.tradeHistory(p)
	if len(entries) > historyLimit {
		entries = entries[:historyLimit]
	}
	for index, entry := range entries {
		// Script 1645 takes four ints followed by the gross
		// total and tax as longs.
		total := entry.Total
		if total < 0 {
			total = 0
		}
		fee := entry.Tax
		if fee < 0 {
			fee = 0
		}
		sendInterfaceScript(p, historyEntryScript, []protocol.ScriptArg{
			protocol.ScriptArgInt(index),
			protocol.ScriptArgInt(entry.ItemID),
			protocol.ScriptArgInt(boolInt(entry.Sell)),
			protocol.ScriptArgInt(entry.Quantity),
			protocol.ScriptArgLong(total),
			protocol.ScriptArgLong(fee),
		}, nil, nil, nil)
	}
	sendClientScript(p, historyRefreshScript)
	if snd := senderOf(p); snd != nil {
		snd.SendInterfaceFlagsRange(historyUID(3), 0, 234, 1026)
	}
}

// closeSearch is closeSearch: the item search prompt goes
// away.
func (s *state) closeSearch(p *game.Player) {
	if !s.isSearching(p) {
		return
	}
	s.setSearching(p, false)
	p.SetEnteredSyntaxAction(nil)
	sendClientScript(p, 138)
}

// chooseItem is chooseItem: the buy item search (script 750).
func (s *state) chooseItem(p *game.Player, o *offer) {
	if o.Sell {
		p.SendMessage("Choose an item from your inventory to sell.")
		return
	}
	p.SetEnteredSyntaxAction(&game.EnteredSyntaxAction{Execute: func(input string) {
		if !s.draftActive(p, o) {
			return
		}
		id, err := strconv.Atoi(input)
		if err != nil {
			return
		}
		// The client search lists tradeable, unnoted items only;
		// anything else is not a real pick.
		if !s.exchangeable(p, id) || isNoted(p, id) {
			return
		}
		s.closeSearch(p)
		o.ItemID = id
		o.Quantity = 1
		o.Price = guideBuyPrice(p, id)
		s.refresh(p, o)
	}})
	s.setSearching(p, true)
	// Script 750's first int reaches oc_find (via 752) as its
	// tradable-only flag.
	sendInterfaceScript(p, 750, []protocol.ScriptArg{
		protocol.ScriptArgString("Grand Exchange Item Search"),
		protocol.ScriptArgInt(1),
		protocol.ScriptArgInt(-1),
		protocol.ScriptArgInt(0),
	}, nil, nil, nil)
}

// start is start: a new draft offer in a slot, moving to a
// free slot when the asked one is taken.
func (s *state) start(p *game.Player, sell bool, slot, itemID int) {
	if slot >= s.usableSlots() {
		p.SendMessage("You need to be on a members' world to use this slot.")
		return
	}
	if _, taken := s.completedOffers(p)[slot]; taken {
		free := -1
		for i := 0; i < s.usableSlots(); i++ {
			if _, ok := s.completedOffers(p)[i]; !ok {
				free = i
				break
			}
		}
		if free < 0 {
			p.SendMessage("Collect an offer before creating another one.")
			return
		}
		slot = free
	}
	o := &offer{Sell: sell, Slot: slot, ItemID: itemID, Quantity: 1, Price: 1}
	if itemID > 0 {
		if sell {
			o.Price = guideSellPrice(p, itemID)
		} else {
			o.Price = guideBuyPrice(p, itemID)
		}
	}
	s.setDraft(p, o)
	if snd := senderOf(p); snd != nil {
		snd.AbortInputPrompt()
	}
	s.refresh(p, o)
	if itemID < 0 {
		s.chooseItem(p, o)
	}
}

// --- clerk dialogue ------------------------------------------

// The clerk's Talk-to transcript: its conditions on the
// reminder setting, the lines that set it, and the choice
// that opens the exchange (REMINDERS_CONDITION etc.).
var (
	remindersConditionRe = regexp.MustCompile(`^If the player has Exchange collection reminders on login (on|off):$`)
	remindersOnLineRe    = regexp.MustCompile(`^Okay, when you log in, we'll send you a message about any items`)
	remindersOffLineRe   = regexp.MustCompile(`^Okay, when you log in, you will no longer be reminded`)
)

// collectionRemindersOn is remindersOn: on unless turned off.
func collectionRemindersOn(p *game.Player) bool {
	on, isBool := p.GetAttribute(remindersAttr).(bool)
	return !isBool || on
}

// clerkCondition is clerkCondition: Talk-to's reminder
// options, each offered only while the setting is the other
// way.
func (s *state) clerkCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Definition == nil || event.Definition.Name() != clerkName {
		return nil
	}
	match := remindersConditionRe.FindStringSubmatch(event.Text)
	if match == nil {
		return nil
	}
	answer := collectionRemindersOn(event.Player) == (match[1] == "on")
	return &answer
}

// clerkLine is clerkLine: the clerk's confirmation line sets
// the reminder.
func (s *state) clerkLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event.DefinitionName != clerkName || !event.Step.HasNPC {
		return
	}
	if remindersOnLineRe.MatchString(event.Step.NPCText) {
		event.Player.SetAttribute(remindersAttr, true)
	} else if remindersOffLineRe.MatchString(event.Step.NPCText) {
		event.Player.SetAttribute(remindersAttr, false)
	}
}

// clerkAction is clerkAction: "I'd like to set up trade
// offers please." — the chat closes and the exchange opens.
func (s *state) clerkAction(payload any) {
	action, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || action.Action != "open_interface" || action.Target != exchangeTarget {
		return
	}
	action.Handled = true
	// No current dialogue tells transcript playback to stop here.
	action.Player.GetDialogueManager().Reset()
	if snd := senderOf(action.Player); snd != nil {
		snd.SendInterfaceRemoval()
	}
	s.openGrandExchange(action.Player)
}

// collectAction is collectAction: a bank NPC's "I'd like to
// collect items." — the chat closes and the collection box
// opens.
func (s *state) collectAction(payload any) {
	action, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || action.Handled || action.Action != "open_interface" || action.Target != collectionTarget {
		return
	}
	action.Handled = true
	action.Player.GetDialogueManager().Reset()
	if snd := senderOf(action.Player); snd != nil {
		snd.SendInterfaceRemoval()
	}
	s.openCollectionBox(action.Player)
}

// --- registration --------------------------------------------

// attachInterface wires the exchange's own hooks in TS
// register order (the login/process/logout/endpoint legs are
// core.go's).
func attachInterface(s *state, api *plugins.Api) {
	api.RegisterCommand("ge", func(event *game.CommandEvent) bool {
		return s.openGrandExchange(event.Player)
	}, 0, "Open the Grand Exchange")
	api.RegisterCommand("gecollect", func(event *game.CommandEvent) bool {
		return s.openCollectionBox(event.Player)
	}, 0, "Open the Grand Exchange collection box")

	api.OnNpcInteraction(clerkName, map[string]plugins.NpcInteractionHandler{
		"Exchange": func(event *plugins.NpcInteractionEvent) bool {
			return s.openGrandExchange(event.Player)
		},
		"History": func(event *plugins.NpcInteractionEvent) bool {
			return s.openHistory(event.Player)
		},
	})
	api.OnNpcDialogueCondition(s.clerkCondition)
	api.OnCustomEvent("npc-dialogue:line", s.clerkLine)
	api.OnCustomEvent("npc-dialogue:action", s.clerkAction)
	api.OnCustomEvent("npc-dialogue:action", s.collectAction)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Collect": func(event *plugins.NpcInteractionEvent) bool {
			return s.collectFromNpc(event)
		},
	})
	api.OnObjectInteraction(func(event *plugins.ObjectInteractionEvent) {
		s.collectFromObject(event)
	})
	api.OnObjectInteractionNamed(boothName, map[string]plugins.ObjectInteractionHandler{
		"Exchange": func(event *plugins.ObjectInteractionEvent) bool {
			return s.openGrandExchange(event.Player)
		},
		"Collect": func(event *plugins.ObjectInteractionEvent) bool {
			return s.openCollectionBox(event.Player)
		},
	})

	api.OnInterfaceActionButton(collectionButtons, func(event *plugins.InterfaceActionClickEvent) bool {
		return s.handleCollectionButton(event)
	})
	api.OnItemFirstAction(func(event *plugins.PluginItemActionEvent) bool {
		return s.handleInventoryItem(event)
	})
	api.OnInterfaceActionButton([]int{geSide << 16}, func(event *plugins.InterfaceActionClickEvent) bool {
		return event.Action == 1 && s.handleInventoryItem(&plugins.PluginItemActionEvent{
			Player: event.Player, ItemID: event.ItemID, Slot: event.Slot,
		})
	})
	api.OnInterfaceActionButton(exchangeButtons, func(event *plugins.InterfaceActionClickEvent) bool {
		return s.handleExchangeButton(event)
	})
	api.OnInterfaceActionButton(historyButtons, func(event *plugins.InterfaceActionClickEvent) bool {
		return s.handleHistoryButton(event)
	})
	api.OnCustomEvent("interface:closed", func(payload any) {
		// The map form bankpin.go reads, and the game package's
		// struct form (SetInterfaceId's emit).
		var p *game.Player
		interfaceID := -1
		switch event := payload.(type) {
		case map[string]any:
			p, _ = event["player"].(*game.Player)
			interfaceID = attrInt(event["interfaceId"])
		case game.InterfaceClosedEvent:
			p, interfaceID = event.Player, event.InterfaceID
		case *game.InterfaceClosedEvent:
			if event != nil {
				p, interfaceID = event.Player, event.InterfaceID
			}
		}
		if p != nil && interfaceID == geHistory {
			s.setHistoryOpen(p, false)
		}
	})
}

package grandexchange

// Collecting and aborting offers, and the button handlers
// (GrandExchange.plugin.js: collectionOutputId, collect,
// abort, collectAll, refreshCollectionBox,
// handleCollectionButton, handleInventoryItem,
// handleExchangeButton, handleHistoryButton, offersBanking,
// collectFromNpc, collectFromObject).

import (
	"fmt"
	"regexp"
	"sort"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// collectionOutputId is collectionOutputId. Script 9909's
// collection menu: a single noteable item offers
// Collect-item (1) and Collect-note (2); a stack offers
// Collect-notes (1) and Collect-items (2). A non-noteable
// item only has Collect (2) and Bank (3).
func collectionOutputId(p *game.Player, baseID int, amount int64, action int, forceNotes bool) int {
	note := noteID(p, baseID)
	noteable := note >= 0 && isNoted(p, note)
	if !noteable || action == 3 {
		return baseID
	}
	// Collect-all notes a stack but not a single item: notes
	// begin at two in a slot (rsprox 1521: one bought item
	// arrives as the item).
	if forceNotes {
		if amount > 1 {
			return note
		}
		return baseID
	}
	if action == 2 {
		if amount == 1 {
			return note
		}
		return baseID
	}
	if action == 1 {
		if amount > 1 {
			return note
		}
		return baseID
	}
	return baseID
}

// refreshCollectionBox is refreshCollectionBox: redraw the
// open collection box (script 788).
func (s *state) refreshCollectionBox(p *game.Player) {
	if p.GetInterfaceId() != geCollect {
		return
	}
	sendInterfaceScript(p, 788, []protocol.ScriptArg{
		protocol.ScriptArgInt(collectUID(0)),
		protocol.ScriptArgInt(1011),
		protocol.ScriptArgInt(collectUID(3)),
		protocol.ScriptArgInt(collectUID(4)),
		protocol.ScriptArgInt(collectUID(13)),
	}, s.allMarketVarps(p), nil, s.allCollections(p))
}

// collect is collect: a finished offer's payout, every part
// not yet taken, or with part only that collection slot
// (rsprox_transcripts/236/03950.txt: 465:24 sub 2 takes the
// item, sub 3 later the refunded coins). heard, when given,
// collects the sounds instead of playing them (collect-all
// plays the union once). It returns false only for the
// can-bank refusal (collect-all breaks on it); TS returns
// undefined everywhere else.
func (s *state) collect(p *game.Player, action, slot int, forceNotes bool, part *int, heard map[int]bool) bool {
	o := s.completedOffers(p)[slot]
	if o == nil || !o.Finished {
		return true
	}
	taken := o.Collected
	all := s.payout(p, o)
	type wantedPart struct {
		paid  coinStack
		index int
	}
	var wanted []wantedPart
	for index, paid := range all {
		already := false
		for _, done := range taken {
			if done == index {
				already = true
			}
		}
		if !already && (part == nil || index == *part) {
			wanted = append(wanted, wantedPart{paid, index})
		}
	}
	if len(wanted) == 0 {
		return true
	}
	// A bank collection must obey the same account
	// restrictions as bank access.
	if action == 3 && s.canBankRefused(p, "grand-exchange-collect") {
		return false
	}
	inventory := p.Inventory()
	type collectedPart struct {
		outputID    int
		amount      int64
		destination game.Container
	}
	var parts []collectedPart
	// Each part lands on a copy first, so a collection that
	// does not fit hands over nothing.
	type settableContainer interface {
		game.Container
		SetItems(items []game.Item)
	}
	results := map[game.Container]settableContainer{}
	for _, want := range wanted {
		paid := want.paid
		baseID := paid.itemID
		if baseID != coinsID && baseID != platinumTokenID {
			baseID = unNote(p, paid.itemID)
		}
		outputID := collectionOutputId(p, baseID, paid.amount, action, forceNotes)
		var destination game.Container = inventory
		if action == 3 {
			destination = p.Bank(game.BankGetTabForItem(p, baseID))
		}
		result, ok := results[destination]
		if !ok {
			if action == 3 {
				bank := game.NewBank(p)
				bank.SetItems(destination.Items())
				result = bank
			} else {
				inv := game.NewInventory(p)
				inv.SetItems(destination.Items())
				result = inv
			}
			results[destination] = result
		}
		before := result.GetAmount(outputID)
		result.Add(game.NewItem(outputID, int(paid.amount)), false)
		if int64(before)+paid.amount > maxInt || int64(result.GetAmount(outputID)) != int64(before)+paid.amount {
			where := "inventory"
			if action == 3 {
				where = "bank"
			}
			p.SendMessage(fmt.Sprintf("You do not have enough %s space to collect that offer.", where))
			return true
		}
		parts = append(parts, collectedPart{outputID, paid.amount, destination})
	}
	for destination, result := range results {
		destination.(settableContainer).SetItems(result.Items())
	}
	if action != 3 {
		inventory.RefreshItems()
	}
	// Plugins may change what the collection hands over (e.g.
	// a bought bond arrives untradeable) before the offer is
	// cleared and saved below.
	for _, part := range parts {
		destination := "inventory"
		if action == 3 {
			destination = "bank"
		}
		s.emit("ge:offer-collected", map[string]any{
			"player":      p,
			"itemId":      part.outputID,
			"amount":      part.amount,
			"destination": destination,
			"container":   part.destination,
			// The item handed back from an aborted sell offer
			// (not bought); an aborted buy returns coins.
			"returned": o.Sell && o.Aborted,
		})
	}
	for _, part := range parts {
		sound := soundCollectItems
		if part.outputID == coinsID || part.outputID == platinumTokenID {
			sound = soundCollectCoins
		}
		if heard != nil {
			heard[sound] = true
		} else {
			playSound(p, sound, 0)
		}
	}
	remaining := len(all) - len(taken) - len(wanted)
	if remaining > 0 {
		collected := append([]int{}, taken...)
		for _, want := range wanted {
			collected = append(collected, want.index)
		}
		o.Collected = collected
	} else {
		delete(s.completedOffers(p), slot)
	}
	s.persistOffers(p)
	if remaining > 0 {
		sendInterfaceScript(p, 786, nil, s.marketVarps(slot, o), nil,
			map[int]protocol.ScriptInventorySnapshot{collections[slot]: s.collection(p, o)})
		s.refreshCollectionBox(p)
		for _, part := range parts {
			p.SendMessage(fmt.Sprintf("Collected %s x %s.", formatCount(part.amount), itemName(p, part.outputID)))
		}
		return true
	}
	sendInterfaceScript(p, 786, nil, s.marketVarps(slot, nil), nil,
		map[int]protocol.ScriptInventorySnapshot{collections[slot]: s.collection(p, nil)})
	if p.GetInterfaceId() == geInterface {
		s.home(p)
	}
	s.refreshCollectionBox(p)
	for _, part := range parts {
		p.SendMessage(fmt.Sprintf("Collected %s x %s.", formatCount(part.amount), itemName(p, part.outputID)))
	}
	return true
}

// abort is abort (465:23, dynamic child 0): an offer still
// trading stops; its input waits in the collection.
func (s *state) abort(p *game.Player, slot int) {
	o := s.completedOffers(p)[slot]
	if o == nil || o.Finished {
		p.SendMessage("That offer has already completed.")
		return
	}
	o.Finished = true
	o.Aborted = true
	if !o.Sell {
		s.releaseLimit(p, o, s.now())
	}
	s.persistOffers(p)
	sendInterfaceScript(p, 786, nil, s.marketVarps(slot, o), nil,
		map[int]protocol.ScriptInventorySnapshot{collections[slot]: s.collection(p, o)})
	s.refreshCollectionBox(p)
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(selectedSlotVB, 0)
		snd.SendVarbit(selectedSlotVB, slot+1)
	}
	p.SendMessage("Abort request acknowledged. Please be aware that your offer may have already been completed.")
}

// collectAll is collectAll, the Collect button (465:6,
// dynamic child 0): op 1 to the inventory (a slot of two or
// more as notes, a single item as the item), op 2 to the
// bank. One sound of each kind however many offers it
// empties; the coins sound is delayed.
func (s *state) collectAll(p *game.Player, action int) {
	to := 1
	if action == 2 {
		to = 3
	}
	heard := map[int]bool{}
	slots := make([]int, 0, len(s.completedOffers(p)))
	for slot := range s.completedOffers(p) {
		slots = append(slots, slot)
	}
	sort.Ints(slots)
	for _, slot := range slots {
		if !s.collect(p, to, slot, to == 1, nil, heard) {
			break
		}
	}
	// Items, then coins: the order of the capture's
	// single-offer collect.
	if heard[soundCollectItems] {
		playSound(p, soundCollectItems, 0)
	}
	if heard[soundCollectCoins] {
		playSound(p, soundCollectCoins, collectAllDelay)
	}
}

// --- banker / booth entry ------------------------------------

var bankNameRe = regexp.MustCompile(`(?i)\bbank\b`)

// offersBanking is offersBanking: Collect on anything that
// also banks (Wiki: Bank, "Collection") — every banker,
// booth, bank chest, counter or bank animal, whatever its
// name. Other Collect options (Death, a coral) fall through.
func offersBanking(actions []string, name string) bool {
	hasCollect, hasBank := false, false
	for _, action := range actions {
		if action == "Collect" {
			hasCollect = true
		}
		if action == "Bank" {
			hasBank = true
		}
	}
	return hasCollect && (hasBank || bankNameRe.MatchString(name))
}

// collectFromNpc is collectFromNpc (onAnyNpcInteraction
// Collect).
func (s *state) collectFromNpc(event *plugins.NpcInteractionEvent) bool {
	if !offersBanking(event.Actions, event.DefinitionName) {
		return false
	}
	return s.openCollectionBox(event.Player)
}

// collectFromObject is collectFromObject (the plain
// onObjectInteraction hook).
func (s *state) collectFromObject(event *plugins.ObjectInteractionEvent) {
	if event.Handled || event.Definition == nil {
		return
	}
	options := event.Definition.Interactions()
	index := event.ClickType - 1
	if index < 0 || index >= len(options) || options[index] != "Collect" {
		return
	}
	if !offersBanking(options, event.Definition.Name()) {
		return
	}
	event.Handled = true
	s.openCollectionBox(event.Player)
}

// --- button handlers -----------------------------------------

// handleCollectionButton is handleCollectionButton: the
// collection box's Collect-all and per-slot collects.
func (s *state) handleCollectionButton(event *plugins.InterfaceActionClickEvent) bool {
	p := event.Player
	if p.GetInterfaceId() != geCollect {
		return true
	}
	child := event.ButtonID & 0xffff
	if (child == 3 || child == 4) && event.Action == 1 {
		action := 1
		if child == 4 {
			action = 2
		}
		s.collectAll(p, action)
	} else if child >= 5 && child <= 12 && event.Slot == 3 && event.Action >= 1 && event.Action <= 3 {
		s.collect(p, event.Action, child-5, false, nil, nil)
	}
	return true
}

// handleInventoryItem is handleInventoryItem: clicking an
// inventory item starts a sell offer for it. Preset (and
// other untradeable or unbankable) copies never sell.
func (s *state) handleInventoryItem(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	// The cache has used both 467:0 and the normal inventory
	// id for this mounted panel. The item/slot validation is
	// the reliable discriminator.
	if p.GetInterfaceId() != geInterface {
		return false
	}
	if s.isHistoryOpen(p) {
		return true
	}
	items := p.Inventory().Items()
	if event.Slot < 0 || event.Slot >= len(items) {
		return false
	}
	item := items[event.Slot]
	if item.ID() == event.ItemID && s.validItem(p, event.ItemID) {
		if !s.exchangeable(p, event.ItemID) {
			// rsprox 226/01671.txt:24807, 232/03215.txt:42779.
			p.SendMessage("You can't trade that item on the Grand Exchange.")
			return true
		}
		if restricted(item) {
			p.SendMessage(presetText)
			return true
		}
		slot := 0
		if draft := s.draft(p); draft != nil {
			slot = draft.Slot
		}
		s.start(p, true, slot, unNote(p, event.ItemID))
		return true
	}
	return false
}

// handleExchangeButton is handleExchangeButton: every click
// on the offers screen.
func (s *state) handleExchangeButton(event *plugins.InterfaceActionClickEvent) bool {
	p := event.Player
	buttonID, slot, action := event.ButtonID, event.Slot, event.Action
	if p.GetInterfaceId() != geInterface {
		return true
	}
	if s.isHistoryOpen(p) {
		return true
	}
	// Sub 2 and 3 are the offer's two collection slots; each
	// click takes only its own.
	if buttonID == uid(24) && action >= 1 && action <= 3 {
		var part *int
		if slot == 2 || slot == 3 {
			index := slot - 2
			part = &index
		}
		s.collect(p, action, s.viewingSlot(p), false, part, nil)
		return true
	}
	// Child 1 of 465:6 is Repeat Offer (script 793), not
	// handled here.
	if buttonID == uid(6) && slot == 0 && (action == 1 || action == 2) {
		s.collectAll(p, action)
		return true
	}
	if buttonID == uid(23) && action == 1 {
		if slot == 0 {
			s.abort(p, s.viewingSlot(p))
		} else {
			p.SendMessage("To change an offer, abort it, collect, and place a new one.")
		}
		return true
	}
	if action != 1 {
		return true
	}
	if buttonID == setupFeeInfoUID || buttonID == detailsFeeInfoUID {
		o := s.draft(p)
		if o == nil {
			o = s.completedOffers(p)[s.viewingSlot(p)]
		}
		if o != nil && o.Sell && o.ItemID > 0 {
			if snd := senderOf(p); snd != nil {
				snd.AbortInputPrompt()
			}
			p.SetEnteredAmountAction(&game.EnteredAmountAction{
				AcceptsZero: true,
				Execute: func(int) {
					if snd := senderOf(p); snd != nil {
						snd.CloseSubInterface(feePopupUID)
					}
				},
			})
			if snd := senderOf(p); snd != nil {
				snd.SendSubInterface(feePopupUID, popupInterface, 1)
			}
			sendInterfaceScript(p, popupTextScript, []protocol.ScriptArg{
				protocol.ScriptArgString(feeInformation),
				protocol.ScriptArgInt(feePopupUID),
			}, nil, nil, nil)
		}
		return true
	}
	if buttonID == uid(3) {
		s.showHistory(p)
		return true
	}
	if buttonID == uid(4) {
		s.home(p)
		return true
	}
	child := buttonID & 0xffff
	if child >= 7 && child <= 14 {
		// Script 798 assigns Buy to child 3 and Sell to child 4.
		offerSlot := child - 7
		if _, ok := s.completedOffers(p)[offerSlot]; ok {
			s.showCompleted(p, offerSlot)
		} else if slot == 3 || slot == 4 {
			s.start(p, slot == 4, offerSlot, -1)
		}
		return true
	}
	o := s.draft(p)
	if o == nil {
		return true
	}
	if buttonID == uid(30) {
		s.confirm(p, o, nil)
		return true
	}
	// This dynamic child is sent without a slot by some client
	// revisions.
	if buttonID == uid(26) && (!event.HasSlot || slot <= 0) {
		s.chooseItem(p, o)
		return true
	}
	if !s.validItem(p, o.ItemID) {
		return true
	}
	// Script 773: quantity -1/+1/+1/+10/+100/All-or-1K/custom.
	if slot >= 1 && slot <= 6 {
		delta := []int{-1, 1, 1, 10, 100, 1000}[slot-1]
		if slot == 6 && o.Sell {
			quantity := 0
			for _, item := range p.Inventory().Items() {
				if item.ID() > 0 && unNote(p, item.ID()) == o.ItemID {
					quantity += item.Amount()
				}
			}
			o.Quantity = quantity
		} else {
			o.Quantity += delta
			if delta > 1 && o.Quantity-delta == 1 {
				o.Quantity--
			}
		}
		if o.Quantity < 1 {
			o.Quantity = 1
		}
		if o.Quantity > maxInt {
			o.Quantity = maxInt
		}
	} else if slot == 7 {
		p.SetEnteredAmountAction(&game.EnteredAmountAction{Execute: func(amount int) {
			// handleTradeQuantity
			if !s.draftActive(p, o) || amount < 1 || amount > maxInt {
				return
			}
			o.Quantity = amount
			s.refresh(p, o)
		}})
		if snd := senderOf(p); snd != nil {
			snd.SendEnterAmountPrompt("How many would you like to trade?")
		}
	} else if slot >= 8 && slot <= 13 {
		if slot == 12 {
			p.SetEnteredAmountAction(&game.EnteredAmountAction{Execute: func(amount int) {
				// handleOfferPrice
				if !s.draftActive(p, o) || amount < 1 || amount > maxInt {
					return
				}
				o.Price = amount
				s.refresh(p, o)
			}})
			prompt := "How much would you like to pay for each item?"
			if o.Sell {
				prompt = "How much would you like to sell each item for?"
			}
			if snd := senderOf(p); snd != nil {
				snd.SendEnterAmountPrompt(prompt)
			}
		} else {
			o.Price = s.changePrice(p, o, slot)
		}
	}
	s.refresh(p, o)
	return true
}

// handleHistoryButton is handleHistoryButton: back to the
// exchange, or a history row's repeat buy.
func (s *state) handleHistoryButton(event *plugins.InterfaceActionClickEvent) bool {
	p := event.Player
	if !s.isHistoryOpen(p) || event.Action != 1 {
		return true
	}
	if event.ButtonID == historyUID(2) {
		s.openGrandExchange(p)
		return true
	}
	if event.ButtonID != historyUID(3) || event.Slot < 0 {
		return true
	}
	// Script 1645 creates six dynamic children per history
	// row; the widget action slot is the child index within
	// that list.
	entries := s.tradeHistory(p)
	index := event.Slot / 6
	if index >= len(entries) {
		return true
	}
	entry := entries[index]
	if !s.exchangeable(p, entry.ItemID) {
		return true
	}
	s.openGrandExchange(p)
	if !s.isHistoryOpen(p) && p.GetInterfaceId() == geInterface {
		s.start(p, false, 0, entry.ItemID)
	}
	return true
}

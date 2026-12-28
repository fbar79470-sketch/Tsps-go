package grandexchange

// Confirming an offer (GrandExchange.plugin.js: confirm,
// bankPayment, tokensNeeded, priceWarning,
// freeWorldBuyRefused). Everything runs on container copies;
// the live inventory and bank change only once the offer
// goes through.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

// All Settings 297/298: set to 1, the price warning is off
// (BUY_WARNING_DISABLED_VARBIT / SELL_WARNING_DISABLED_VARBIT).
const (
	buyWarningDisabledVB  = 14700
	sellWarningDisabledVB = 14701
	priceWarningFactor    = 10
)

// warnedOffer is the offer as the player accepted its price
// warning ({ itemId, price, quantity }).
type warnedOffer struct {
	itemID   int
	price    int
	quantity int
}

// freeWorldBuyRefused is freeWorldBuyRefused. Wiki: Grand
// Exchange: "free players may only purchase free-to-play
// items, and not members' items"; selling has no
// restriction. Every buy offer reaches confirm, however the
// item was picked. TSPS wording for the line.
func (s *state) freeWorldBuyRefused(p *game.Player, o *offer) bool {
	if o.Sell || s.isMembersWorld() {
		return false
	}
	if !s.isMembersItem(unNote(p, o.ItemID)) {
		return false
	}
	p.SendMessage("You can only buy free-to-play items on a free world.")
	return true
}

// priceWarning is priceWarning: All Settings 297 and 298
// (the rows' own text) — a buy offer more than 10 times the
// guide price, or a sell offer under 10% of it, asks first.
// Ours: the warning's wording.
func (s *state) priceWarning(p *game.Player, o *offer, unitPrice int) string {
	guide := s.guidePrice(p, o)
	snd := senderOf(p)
	varbit := func(id int) int {
		if snd == nil {
			return 0
		}
		return snd.GetVarbit(id)
	}
	if !o.Sell && varbit(buyWarningDisabledVB) == 0 && unitPrice > guide*priceWarningFactor {
		return fmt.Sprintf("Your offer is more than %d times the guide price.", priceWarningFactor)
	}
	if o.Sell && varbit(sellWarningDisabledVB) == 0 && unitPrice*priceWarningFactor < guide {
		return fmt.Sprintf("Your offer is less than %d%% of the guide price.", 100/priceWarningFactor)
	}
	return ""
}

type dialogueOptionActionFunc func(option game.DialogueOption)

func (fn dialogueOptionActionFunc) ExecuteOption(option game.DialogueOption) {
	if fn != nil {
		fn(option)
	}
}

type chatboxCloser interface {
	CloseChatboxFor(owner any) bool
}

// confirmWarning is ValueWarning.confirm: text in an item
// box, then title over two options; proceed runs on the
// first option only. Only the chatbox closes (the Exchange
// stays open behind the warning).
func confirmWarning(p *game.Player, itemID int, text, title, yes, no string, proceed func()) {
	owner := &struct{}{}
	chain := game.NewDialogueChainBuilder()
	if itemID > 0 {
		chain.Add(game.NewItemStatementDialogue(0, itemID, text))
	} else {
		chain.Add(game.NewStatementDialogue(0, text))
	}
	chain.Add(game.NewOptionDialogue(1, dialogueOptionActionFunc(func(option game.DialogueOption) {
		if closer, ok := p.Session.(chatboxCloser); ok {
			closer.CloseChatboxFor(owner)
		}
		if int(option) == 1 && proceed != nil {
			proceed()
		}
	}), yes, no).SetTitle(title))
	p.GetDialogueManager().StartDialogues(chain, owner)
}

// tokensNeeded is tokensNeeded: platinum tokens a buy of
// total coins needs beyond the held coins (0 if coins cover
// it); ok is false when unaffordable (TS null).
func tokensNeeded(inventory *game.Inventory, total int64) (tokens int64, ok bool) {
	shortfall := total - int64(inventory.GetAmount(coinsID))
	if shortfall <= 0 {
		return 0, true
	}
	tokens = (shortfall + coinsPerToken - 1) / coinsPerToken
	if tokens <= int64(inventory.GetAmount(platinumTokenID)) {
		return tokens, true
	}
	return 0, false
}

// stackRef is one plain stack: its slot and amount.
type stackRef struct {
	slot   int
	amount int
}

// plainStacks is plainStacks: plain (not preset, untradeable
// or unbankable) stacks of id in a container.
func plainStacks(container game.Container, id int) []stackRef {
	var stacks []stackRef
	for slot, item := range container.Items() {
		if item.ID() == id && item.Amount() > 0 && !restricted(item) {
			stacks = append(stacks, stackRef{slot, item.Amount()})
		}
	}
	return stacks
}

func plainTotal(container game.Container, id int) int64 {
	var sum int64
	for _, stack := range plainStacks(container, id) {
		sum += int64(stack.amount)
	}
	return sum
}

// realBankTabs is realBankTabs: every tab but the search tab.
func realBankTabs() []int {
	tabs := make([]int, 0, game.TotalBankTabs-1)
	for tab := 0; tab < game.TotalBankTabs; tab++ {
		if tab != game.BankSearchTabIndex {
			tabs = append(tabs, tab)
		}
	}
	return tabs
}

// bankFreeSlots is Bank.freeSlots(player): capacity minus
// the slots used across the real tabs, floored at 0.
func bankFreeSlots(p *game.Player) int {
	used := 0
	for _, tab := range realBankTabs() {
		for _, item := range p.Bank(tab).Items() {
			if item.ID() >= 0 {
				used++
			}
		}
	}
	if free := game.BankCapacity(p) - used; free > 0 {
		return free
	}
	return 0
}

// bankPaymentResult is bankPayment's { inventory, banks }.
type bankPaymentResult struct {
	inventory *game.Inventory
	banks     map[int]*game.Bank
}

// bankPayment is bankPayment. Wiki: Grand Exchange (Changes,
// 14 June 2023): "Buy offers can now use the coins from the
// player's bank as payment; coins in the player's inventory
// take precedence". Update:GE_Improvements:_Beyond_Max_Cash
// adds platinum tokens to the mix, taken "in whichever
// inventory it's taking from", with change in coins. So a
// buy the inventory cannot cover takes its plain coins and
// tokens, then the bank's coins, then the bank's tokens
// (change into the bank). Everything runs on copies; the
// result is committed only once the offer goes through. A
// non-empty message says why it cannot be paid.
func (s *state) bankPayment(p *game.Player, inventory *game.Inventory, total int64) (*bankPaymentResult, string) {
	result := game.NewInventory(p)
	result.SetItems(inventory.Items())
	left := total
	var restrictedValue int64
	for _, coin := range []struct {
		id    int
		value int64
	}{{coinsID, 1}, {platinumTokenID, coinsPerToken}} {
		for _, stack := range plainStacks(inventory, coin.id) {
			result.DeleteAtSlot(stack.slot, stack.amount, false)
			left -= int64(stack.amount) * coin.value
		}
		restrictedValue += (int64(inventory.GetAmount(coin.id)) - plainTotal(inventory, coin.id)) * coin.value
	}
	banks := map[int]*game.Bank{}
	copyTab := func(tab int) *game.Bank {
		if _, ok := banks[tab]; !ok {
			bank := game.NewBank(p)
			bank.SetItems(p.Bank(tab).Items())
			banks[tab] = bank
		}
		return banks[tab]
	}
	type coinStackAt struct {
		tab, slot, amount int
	}
	var coinStacks []coinStackAt
	var bankCoins int64
	for _, tab := range realBankTabs() {
		for _, stack := range plainStacks(p.Bank(tab), coinsID) {
			coinStacks = append(coinStacks, coinStackAt{tab, stack.slot, stack.amount})
			bankCoins += int64(stack.amount)
		}
	}
	if left <= bankCoins {
		for _, stack := range coinStacks {
			if left <= 0 {
				break
			}
			taken := left
			if int64(stack.amount) < taken {
				taken = int64(stack.amount)
			}
			copyTab(stack.tab).DeleteAtSlot(stack.slot, int(taken), false)
			left -= taken
		}
	} else {
		// Whole tokens pay what the bank's coins cannot; the
		// change (under 1,000) is what the bank's plain coins
		// come to afterwards.
		short := left - bankCoins
		freed := 0
		for _, tab := range realBankTabs() {
			for _, stack := range plainStacks(p.Bank(tab), platinumTokenID) {
				if short <= 0 {
					break
				}
				taken := (short + coinsPerToken - 1) / coinsPerToken
				if int64(stack.amount) < taken {
					taken = int64(stack.amount)
				}
				copyTab(tab).DeleteAtSlot(stack.slot, int(taken), false)
				if int(taken) == stack.amount {
					freed++
				}
				short -= taken * coinsPerToken
			}
		}
		if short > 0 {
			// Preset or other restricted copies are never spent;
			// say so when they are what is missing.
			var restrictedBank int64
			for _, tab := range realBankTabs() {
				bank := p.Bank(tab)
				for _, coin := range []struct {
					id    int
					value int64
				}{{coinsID, 1}, {platinumTokenID, coinsPerToken}} {
					restrictedBank += (int64(bank.GetAmount(coin.id)) - plainTotal(bank, coin.id)) * coin.value
				}
			}
			if restrictedValue+restrictedBank >= short {
				return nil, presetText
			}
			return nil, "You do not have enough coins."
		}
		change := -short
		// Change goes where the bank keeps its coins, as collect
		// picks it. Only the copies have changed so far, so this
		// reads the live tabs. (BankGetTabForItem falls back to
		// tab 0 where TS returns -1.)
		coinTab := game.BankGetTabForItem(p, coinsID)
		if bankCoins > 0 {
			// One coin stack is left holding the change, so it
			// needs no new slot.
			keep := coinStacks[0]
			for _, stack := range coinStacks {
				if stack.tab == coinTab {
					keep = stack
					break
				}
			}
			for _, stack := range coinStacks {
				if stack.tab == keep.tab && stack.slot == keep.slot && change > 0 {
					bank := copyTab(stack.tab)
					item := bank.ItemAt(stack.slot)
					item.SetAmount(int(change))
					bank.SetItem(stack.slot, item)
				} else {
					copyTab(stack.tab).DeleteAtSlot(stack.slot, stack.amount, false)
				}
			}
		} else if change > 0 {
			bank := copyTab(coinTab)
			// A coins placeholder takes the change in place;
			// otherwise it needs a free slot, counting the token
			// stacks this payment empties.
			held := -1
			for slot, item := range bank.Items() {
				if item.Amount() == 0 && item.ID() >= 0 &&
					(item.ID() == coinsID || game.SharesPlaceholder(item.ID(), coinsID)) {
					held = slot
					break
				}
			}
			slot := held
			if slot < 0 {
				if bankFreeSlots(p)+freed > 0 {
					slot = bank.FreeSlot()
				} else {
					slot = -1
				}
			}
			if slot < 0 {
				return nil, "You don't have enough bank space for your change."
			}
			bank.SetItem(slot, game.NewItem(coinsID, int(change)))
		}
		left = 0
	}
	for _, bank := range banks {
		bank.SortItems()
	}
	return &bankPaymentResult{inventory: result, banks: banks}, ""
}

// canBankRefused is emitCanBank(...) === false: the bank's
// own access rules (an unentered Bank PIN, an Ultimate
// Ironman, a duel) refuse; undecided proceeds.
func (s *state) canBankRefused(p *game.Player, source string) bool {
	if s.api == nil {
		return false
	}
	allow := s.api.EmitCanBank(p, source)
	return allow != nil && !*allow
}

// confirm is confirm: place the draft offer. warned is the
// offer as the player accepted its price warning; the
// Exchange stays open behind the warning, so an offer edited
// since is checked again.
func (s *state) confirm(p *game.Player, o *offer, warned *warnedOffer) {
	if !s.draftActive(p, o) || !s.exchangeable(p, o.ItemID) {
		return
	}
	if s.freeWorldBuyRefused(p, o) {
		return
	}
	amount := o.Quantity
	unitPrice := s.offerPrice(p, o)
	o.Price = unitPrice
	total := int64(amount) * int64(unitPrice)
	if unitPrice < 1 || unitPrice > maxInt || amount < 1 || amount > maxInt || total > maxTrade {
		p.SendMessage("Choose a smaller quantity (maximum trade value is 2,149,631,130,647 coins).")
		return
	}
	if !o.Sell {
		remaining := s.remainingLimit(p, o.ItemID, s.now())
		if int64(amount) > remaining {
			p.SendMessage(fmt.Sprintf("You can only buy %d of that item every 4 hours (%d remaining).",
				s.itemLimit(p, o.ItemID), remaining))
			return
		}
	}
	inventory := p.Inventory()
	inputID := coinsID
	inputAmount := total
	if o.Sell {
		inputID = o.ItemID
		inputAmount = int64(amount)
	}
	matchesInput := func(item game.Item) bool {
		return item.ID() == inputID ||
			(o.Sell && item.ID() > 0 && unNote(p, item.ID()) == inputID)
	}
	var heldAmount int64
	for _, item := range inventory.Items() {
		if matchesInput(item) {
			heldAmount += int64(item.Amount())
		}
	}
	var tokens int64
	tokensOK := true
	if !o.Sell {
		tokens, tokensOK = tokensNeeded(inventory, total)
	}
	if o.Sell && heldAmount < inputAmount {
		p.SendMessage("You do not have enough of that item.")
		return
	}
	// The inventory is short: the rest comes from the bank,
	// under the bank's own access rules as collecting to the
	// bank uses.
	var fromBank *bankPaymentResult
	if !tokensOK {
		var message string
		fromBank, message = s.bankPayment(p, inventory, total)
		if message != "" {
			p.SendMessage(message)
			return
		}
		if s.canBankRefused(p, "grand-exchange-buy") {
			return
		}
	}
	accepted := warned != nil && warned.itemID == o.ItemID && warned.price == unitPrice && warned.quantity == amount
	warning := ""
	if !accepted {
		warning = s.priceWarning(p, o, unitPrice)
	}
	if warning != "" {
		confirmWarning(p, o.ItemID,
			warning+"<br>Are you sure you want to place this offer?",
			"Place this offer?", "Yes, place the offer.", "No, don't place the offer.",
			func() {
				s.confirm(p, o, &warnedOffer{itemID: o.ItemID, price: unitPrice, quantity: amount})
			})
		return
	}
	// Plugins may veto an offer (e.g. an untradeable item that
	// cannot be listed).
	confirmation := map[string]any{
		"player": p, "itemId": o.ItemID, "sell": o.Sell,
		"quantity": amount, "accepted": true,
	}
	s.emit("ge:offer-confirmed", confirmation)
	if accepted, _ := confirmation["accepted"].(bool); !accepted {
		return
	}

	// Use the normal container rules on a copy: failed/full
	// trades never remove live items.
	var result *game.Inventory
	if fromBank != nil {
		// Already worked out on copies by bankPayment; committed
		// with the inventory below.
		result = fromBank.inventory
	} else {
		result = game.NewInventory(p)
		result.SetItems(inventory.Items())
	}
	if fromBank != nil {
		// Nothing left to take.
	} else if tokens > 0 {
		shortfall := total - int64(inventory.GetAmount(coinsID))
		result.Deleted(coinsID, inventory.GetAmount(coinsID), false)
		result.Deleted(platinumTokenID, int(tokens), false)
		// The coin stack was emptied and the change is under
		// 1,000, so it cannot overflow; it can still have no slot
		// to land in when the inventory is full.
		change := tokens*coinsPerToken - shortfall
		result.Add(game.NewItem(coinsID, int(change)), false)
		if int64(result.GetAmount(coinsID)) != change {
			p.SendMessage("You don't have enough inventory space for your change.")
			return
		}
	} else {
		// An offer's input comes from one stack; a delete by id
		// would run on into the next.
		plain := func(item game.Item) bool {
			return matchesInput(item) && item.Amount() > 0 && !restricted(item)
		}
		hasFirst := false
		var plainSum int64
		for _, item := range inventory.Items() {
			if plain(item) {
				hasFirst = true
				plainSum += int64(item.Amount())
			}
		}
		if !hasFirst || (plainSum < inputAmount && !isStackable(p, inputID)) {
			p.SendMessage(presetText)
			return
		}
		// Keep the one-stack restriction for each stackable form,
		// while accepting notes and items together.
		seen := map[int]bool{}
		inputSlots := map[int]bool{}
		var usableTotal int64
		for slot, item := range inventory.Items() {
			if !plain(item) {
				continue
			}
			id := item.ID()
			if isStackable(p, id) && seen[id] {
				continue
			}
			seen[id] = true
			inputSlots[slot] = true
			usableTotal += int64(item.Amount())
		}
		if usableTotal < inputAmount {
			p.SendMessage("Trade one item stack at a time.")
			return
		}
		left := inputAmount
		for slot, item := range result.Items() {
			if left <= 0 || !inputSlots[slot] {
				continue
			}
			taken := left
			if int64(item.Amount()) < taken {
				taken = int64(item.Amount())
			}
			result.DeleteAtSlot(slot, int(taken), false)
			left -= taken
		}
	}
	inventory.SetItems(result.Items())
	inventory.RefreshItems()
	if fromBank != nil {
		for tab, bank := range fromBank.banks {
			p.Bank(tab).SetItems(bank.Items())
		}
	}
	delay := s.fillDelayMs(p, o)
	now := s.now()
	// A buy counts against the limit from now (pendingBuys)
	// and opens or joins a window when it fills.
	finished := &offer{
		Sell: o.Sell, Slot: o.Slot, ItemID: o.ItemID,
		Quantity: o.Quantity, Price: o.Price, Total: total,
		PlacedAt: now, LimitOnFill: !o.Sell,
	}
	if delay != nil {
		completesAt := now + *delay
		finished.CompletesAt = &completesAt
	}
	s.completedOffers(p)[o.Slot] = finished
	s.persistOffers(p)
	s.clearDraft(p)
	s.setViewing(p, o.Slot)
	if snd := senderOf(p); snd != nil {
		snd.AbortInputPrompt()
	}
	varps := s.marketVarps(o.Slot, finished)
	varps[selectedItemVarp] = -1
	sendInterfaceScript(p, 786, nil, varps, map[int]int{
		selectedSlotVB: o.Slot + 1,
		taxRateVB:      taxRateValue(s, p, o.ItemID),
	}, map[int]protocol.ScriptInventorySnapshot{
		collections[o.Slot]: s.collection(p, finished),
	})
	sendInterfaceScript(p, setDescriptionScript, []protocol.ScriptArg{
		protocol.ScriptArgString(examine(p, o.ItemID)),
		protocol.ScriptArgString(s.feeLabel(p, o)),
		protocol.ScriptArgInt(detailsDescUID),
		protocol.ScriptArgInt(detailsFeeInfoUID),
	}, nil, nil, nil)
	p.SendMessage("Offer placed. It will fill when the market meets your price.")
	playSound(p, soundOfferPlaced, 0)
	s.scheduleCompletion(p, finished)
}

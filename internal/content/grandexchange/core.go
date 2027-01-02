package grandexchange

import (
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Core of the GrandExchange plugin: prices, fill math, buy
// limits, tax, payout/collection, completion scheduling,
// login restore + collection reminders and the item-prices
// resource. Ported from GrandExchange.plugin.js; comments
// cite the TS function each piece mirrors. The interface
// (interface.go) and the Sets/Prices units sit on top.

// attachCore wires the exchange core in TS register order
// (the market table is compiled in, so loadMarketData has
// no Go counterpart). Interface handlers are attachInterface.
func attachCore(s *state, api *plugins.Api) {
	api.PersistAttribute(offersAttr, map[string]any{})
	api.PersistAttribute(limitsAttr, map[string]any{})
	api.PersistAttribute(historyAttr, []any{})
	api.PersistAttribute(remindersAttr, true)
	api.PersistAttribute(remindedAtAttr)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event.Player != nil {
			s.login(event.Player)
		}
	})
	// TS onPlayerProcess: leaving the exchange interface
	// closes an open item search (closeSearch) and drops the
	// history flag.
	api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
		p := event.Player
		if p == nil {
			return
		}
		iface := p.GetInterfaceId()
		s.mu.Lock()
		closeSearch := s.searching[p] && iface != geInterface
		if closeSearch {
			delete(s.searching, p)
		}
		if s.historyOpen[p] && iface != geInterface && iface != geHistory {
			delete(s.historyOpen, p)
		}
		s.mu.Unlock()
		if closeSearch {
			p.SetEnteredSyntaxAction(nil)
			sendClientScript(p, 138)
		}
	})
	// TS onPlayerLogout clears searching/historyOpen and the
	// completion timers; the Go per-player maps go with them
	// so a relogin reloads offers from the attribute.
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		p := event.Player
		if p == nil {
			return
		}
		s.mu.Lock()
		delete(s.searching, p)
		delete(s.historyOpen, p)
		for _, timer := range s.timers[p] {
			timer.Stop()
		}
		delete(s.timers, p)
		delete(s.loaded, p)
		delete(s.drafts, p)
		delete(s.viewing, p)
		s.mu.Unlock()
	})
	api.RegisterContentEndpoint("item-prices", func(url.Values, []string) any {
		return s.itemPricesResource()
	})
}

// --- prices -------------------------------------------------

// guidePrice is guidePrice(offer): the sell low for a sell
// offer, the buy quote otherwise (price/sellPrice).
func guidePrice(p *game.Player, o *offer) int {
	if o == nil || o.ItemID <= 0 {
		return 1
	}
	if o.Sell {
		return guideSellPrice(p, o.ItemID)
	}
	return guideBuyPrice(p, o.ItemID)
}

// offerPrice is offerPrice(offer): the price stored on the
// offer, or the guide for offers saved before prices were
// adjustable.
func offerPrice(p *game.Player, o *offer) int {
	if o != nil && o.Price > 0 {
		return min(maxInt, o.Price)
	}
	return guidePrice(p, o)
}

// fillUnitPrice is fillUnitPrice(offer): the unit price an
// offer trades at (Wiki: Grand Exchange) — a buy pays the
// market price when its bid is higher and gets the
// difference back, a sell receives the market price when
// that is higher than its ask.
func fillUnitPrice(p *game.Player, o *offer) int {
	own := offerPrice(p, o)
	market := guidePrice(p, o)
	if o != nil && o.Sell {
		return max(own, market)
	}
	return min(own, market)
}

// tradedTotal is tradedTotal(offer): the coins a finished
// trade moved; saves from before fill prices have only the
// offer's own total.
func tradedTotal(o *offer) int64 {
	if o == nil {
		return 0
	}
	if o.Traded != nil {
		return *o.Traded
	}
	return o.Total
}

// coinStack is one payout stack ({itemId, amount} in TS).
type coinStack struct {
	itemID int
	amount int64
}

// coinStacks is coinStacks(total): a full stack and over is
// paid as platinum tokens plus the remaining coins.
func coinStacks(total int64) []coinStack {
	if total <= 0 {
		return nil
	}
	if total <= maxInt {
		return []coinStack{{itemID: coinsID, amount: total}}
	}
	tokens := min(int64(maxInt), total/coinsPerToken)
	return []coinStack{
		{itemID: platinumTokenID, amount: tokens},
		{itemID: coinsID, amount: total - tokens*coinsPerToken},
	}
}

// changePrice is changePrice(offer, slot): scripts 773/779
// price controls -1, +1, -5%, guide, +5% (custom entry is
// handled separately).
func changePrice(p *game.Player, o *offer, slot int) int {
	current := offerPrice(p, o)
	switch slot {
	case 8:
		return max(1, current-1)
	case 9:
		return min(maxInt, current+1)
	case 10:
		return max(1, int(math.Floor(float64(current)*0.95)))
	case 11:
		return guidePrice(p, o)
	case 13:
		return min(maxInt, int(math.Ceil(float64(current)*1.05)))
	}
	return current
}

// --- buy limits ---------------------------------------------

// limitKey is limitKey(itemId): limits count the unnoted item.
func limitKey(p *game.Player, itemID int) int {
	return unNote(p, itemID)
}

// limitsMap is the limits attribute object, created when
// asked (recordLimit's get-or-create).
func limitsMap(p *game.Player, create bool) map[string]any {
	if raw, ok := p.GetAttribute(limitsAttr).(map[string]any); ok {
		return raw
	}
	if !create {
		return nil
	}
	raw := map[string]any{}
	p.SetAttribute(limitsAttr, raw)
	return raw
}

func parseLimitEntry(v any) (limitEntry, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return limitEntry{}, false
	}
	start, startOK := attrNum(m["start"])
	amount, amountOK := attrNum(m["amount"])
	if !startOK || !amountOK {
		return limitEntry{}, false
	}
	return limitEntry{Start: int64(start), Amount: int(amount)}, true
}

// limitEntryAt is limitEntry(player, itemId, now): the open
// window for the item, if any.
func limitEntryAt(p *game.Player, itemID int, now int64) (limitEntry, bool) {
	entry, ok := parseLimitEntry(limitsMap(p, false)[strconv.Itoa(limitKey(p, itemID))])
	if !ok || now-entry.Start >= limitWindowMs {
		return limitEntry{}, false
	}
	return entry, true
}

// pendingBuys is pendingBuys(player, itemId): unfilled buys
// of the item that will fill — they count against the limit
// now, but open no window until they fill. A bid the market
// never meets (no completesAt) buys nothing, so it holds
// nothing.
func (s *state) pendingBuys(p *game.Player, itemID int) int {
	key := limitKey(p, itemID)
	pending := 0
	for _, o := range s.completedOffers(p) {
		if o != nil && o.LimitOnFill && !o.Sell && !o.Finished && o.CompletesAt != nil &&
			limitKey(p, o.ItemID) == key {
			pending += o.Quantity
		}
	}
	return pending
}

// remainingLimit is remainingLimit(player, itemId, now);
// math.MaxInt64 is TS Infinity.
func (s *state) remainingLimit(p *game.Player, itemID int, now int64) int64 {
	limit := s.itemLimit(p, itemID)
	if limit == math.MaxInt64 {
		return math.MaxInt64
	}
	used := int64(0)
	if entry, ok := limitEntryAt(p, itemID, now); ok {
		used = int64(entry.Amount)
	}
	return max(0, limit-used-int64(s.pendingBuys(p, itemID)))
}

// recordLimit is recordLimit(player, itemId, amount, now),
// including the offline-fill window rules: a fill counted
// after a later one opens the window at the earlier fill,
// and a fill from before the current window (in a window
// that has already closed) is not counted into it.
func recordLimit(p *game.Player, itemID, amount int, now int64) {
	limits := limitsMap(p, true)
	key := strconv.Itoa(limitKey(p, itemID))
	raw, isMap := limits[key].(map[string]any)
	entry, parsed := parseLimitEntry(raw)
	switch {
	case parsed && abs64(now-entry.Start) < limitWindowMs:
		entry.Amount += amount
		// A fill counted after a later one (offline
		// completions) is the first item bought, so the
		// window opens there.
		if now < entry.Start {
			entry.Start = now
		}
		if isMap {
			raw["start"] = entry.Start
			raw["amount"] = entry.Amount
		} else {
			limits[key] = map[string]any{"start": entry.Start, "amount": entry.Amount}
		}
	case parsed && now < entry.Start:
		// A fill from before the current window, in a window
		// that has already closed: the current window never
		// held it.
		return
	default:
		limits[key] = map[string]any{"start": now, "amount": amount}
	}
	p.SetAttribute(limitsAttr, limits)
}

// countFilledBuy is countFilledBuy(player, offer, now):
// Wiki (Grand Exchange/Buying limits): "This timer is based
// on the first item bought in the 4-hour slot." Offers fill
// whole, so a buy is counted in the window open at its
// fill, or opens one there.
func countFilledBuy(p *game.Player, o *offer, now int64) {
	if o == nil || o.Sell || !o.LimitOnFill {
		return
	}
	at := now
	if o.CompletesAt != nil {
		at = min(*o.CompletesAt, now)
	}
	recordLimit(p, o.ItemID, o.Quantity, at)
}

// releaseLimit is releaseLimit(player, offer, now): an
// aborted buy bought nothing (offers fill whole), so its
// quantity no longer counts against the limit (Wiki).
// Offers counted at their fill are pending until then and
// need nothing; this frees older saves' offers, counted
// when they were placed.
func releaseLimit(p *game.Player, o *offer, now int64) {
	if o == nil || o.LimitOnFill {
		return
	}
	entry, ok := limitEntryAt(p, o.ItemID, now)
	// Only the window the offer was counted in; a later
	// window never held it. Older saves have no placedAt.
	if !ok || o.PlacedAt < entry.Start {
		return
	}
	limits := limitsMap(p, false)
	key := strconv.Itoa(limitKey(p, o.ItemID))
	amount := max(0, entry.Amount-o.Quantity)
	if raw, isMap := limits[key].(map[string]any); isMap {
		raw["amount"] = amount
	} else {
		limits[key] = map[string]any{"start": entry.Start, "amount": amount}
	}
	p.SetAttribute(limitsAttr, limits)
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// --- tax ----------------------------------------------------

// taxExemptNames / taxExemptPrefixes are TAX_EXEMPT_NAMES /
// TAX_EXEMPT_PREFIXES (Wiki: Grand_Exchange#Exempt_from_tax).
// These are item names, not ids, so every tradeable version
// of an item (a bond variant, a noted stack) is covered;
// dose and charge counts make the prefix names vary, but
// the whole item is exempt.
var taxExemptNames = map[string]bool{
	"Old school bond":              true,
	"Games necklace(8)":            true,
	"Ring of dueling(8)":           true,
	"Ardougne teleport":            true,
	"Camelot teleport":             true,
	"Civitas illa fortis teleport": true,
	"Falador teleport":             true,
	"Kourend castle teleport":      true,
	"Lumbridge teleport":           true,
	"Teleport to house":            true,
	"Varrock teleport":             true,
	"Bass":                         true,
	"Bread":                        true,
	"Bronze arrow":                 true,
	"Bronze dart":                  true,
	"Cake":                         true,
	"Cooked chicken":               true,
	"Cooked meat":                  true,
	"Herring":                      true,
	"Iron arrow":                   true,
	"Iron dart":                    true,
	"Lobster":                      true,
	"Mackerel":                     true,
	"Meat pie":                     true,
	"Mind rune":                    true,
	"Pike":                         true,
	"Salmon":                       true,
	"Shrimps":                      true,
	"Steel arrow":                  true,
	"Steel dart":                   true,
	"Tuna":                         true,
	"Chisel":                       true,
	"Gardening trowel":             true,
	"Glassblowing pipe":            true,
	"Hammer":                       true,
	"Needle":                       true,
	"Pestle and mortar":            true,
	"Rake":                         true,
	"Saw":                          true,
	"Secateurs":                    true,
	"Seed dibber":                  true,
	"Shears":                       true,
	"Spade":                        true,
}

var taxExemptPrefixes = []string{"Energy potion", "Watering can"}

// taxExempt is taxExempt(itemId), by the unnoted item's name.
func taxExempt(p *game.Player, itemID int) bool {
	if itemID <= 0 {
		return false
	}
	name := itemName(p, unNote(p, itemID))
	if taxExemptNames[name] {
		return true
	}
	for _, prefix := range taxExemptPrefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// tax is tax(offer): the convenience fee on a sell offer —
// 2% of the sale price per item, rounded down and capped
// at 5M per item. Exempt items, buy offers and aborted
// offers pay nothing.
func tax(p *game.Player, o *offer) int64 {
	if o == nil || !o.Sell || o.Aborted || taxExempt(p, o.ItemID) {
		return 0
	}
	quantity := max(0, o.Quantity)
	if quantity == 0 {
		return 0
	}
	// The fee is on the price the item sold for
	// (FEE_INFORMATION). Saved offers from before fill
	// prices, or before adjustable prices, use their own
	// price, or the unit price they sold at, not today's
	// guide.
	var unitPrice int64
	switch {
	case o.Traded != nil:
		unitPrice = min(int64(maxInt), floorDiv(*o.Traded, int64(quantity)))
	case o.Price > 0:
		unitPrice = min(int64(maxInt), int64(o.Price))
	default:
		unitPrice = floorDiv(o.Total, int64(quantity))
	}
	perItem := min(int64(taxCap), floorDiv(unitPrice, taxDivisor))
	return perItem * int64(quantity)
}

// floorDiv is Math.floor(a / b) for b > 0.
func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// --- payout and collection ----------------------------------

// payout is payout(offer): what a finished offer hands
// over, as item stacks — the trade's result, or for an
// aborted offer what was put in. A sale pays its total less
// the Grand Exchange tax. Coin totals over a full stack are
// paid as platinum tokens plus the remaining coins.
func payout(p *game.Player, o *offer) []coinStack {
	if o == nil {
		return nil
	}
	if o.Aborted {
		if o.Sell {
			return []coinStack{{itemID: o.ItemID, amount: int64(o.Quantity)}}
		}
		return coinStacks(o.Total)
	}
	// A bought item comes with the coins bid over the price
	// it traded at.
	if !o.Sell {
		return append([]coinStack{{itemID: o.ItemID, amount: int64(o.Quantity)}},
			coinStacks(o.Total-tradedTotal(o))...)
	}
	paid := coinStacks(max(0, tradedTotal(o)-tax(p, o)))
	if len(paid) == 0 {
		return []coinStack{{itemID: coinsID, amount: 0}}
	}
	return paid
}

// collectedParts is collectedParts(offer): parts of a
// finished offer already taken one at a time from its two
// collection slots (saved with the offer).
func collectedParts(o *offer) []int {
	if o == nil {
		return nil
	}
	return o.Collected
}

// collection is collection(offer): the offer's two
// collection slots, minus the parts already taken.
func collection(p *game.Player, o *offer) protocol.ScriptInventorySnapshot {
	snapshot := protocol.ScriptInventorySnapshot{Capacity: 2, Slots: []protocol.ItemSlot{}}
	if o == nil || !o.Finished {
		return snapshot
	}
	taken := collectedParts(o)
	for slot, stack := range payout(p, o) {
		skip := false
		for _, part := range taken {
			if part == slot {
				skip = true
				break
			}
		}
		if !skip {
			snapshot.Slots = append(snapshot.Slots, protocol.ItemSlot{
				Slot: slot, ItemID: stack.itemID, Quantity: int(stack.amount),
			})
		}
	}
	return snapshot
}

// allCollections is allCollections(player): every slot's
// collection inventory.
func (s *state) allCollections(p *game.Player) map[int]protocol.ScriptInventorySnapshot {
	inventories := make(map[int]protocol.ScriptInventorySnapshot, 8)
	slots := s.completedOffers(p)
	for slot := 0; slot < 8; slot++ {
		inventories[collections[slot]] = collection(p, slots[slot])
	}
	return inventories
}

// --- market varps -------------------------------------------

// marketVarps is marketVarps(slot, offer): the stockmarket
// varps the client draws one offer slot from.
func marketVarps(p *game.Player, slot int, o *offer) map[int]int {
	base := marketBase + slot*marketStride
	varps := map[int]int{}
	if slot >= 0 && slot < len(offerItems) {
		varps[offerItems[slot]] = -1
		varps[offerItems[slot]+1] = 0
	}
	itemID, quantity, price, state := -1, 0, 0, 0
	tradedQty, tradedCoins, sell := 0, 0, 0
	if o != nil {
		itemID = o.ItemID
		quantity = o.Quantity
		price = offerPrice(p, o)
		if o.Finished {
			state = finishedState
		} else {
			state = 2
		}
		// An aborted offer traded nothing (the client draws
		// its bar red).
		if o.Finished && !o.Aborted {
			tradedQty = o.Quantity
			tradedCoins = int(min(int64(maxInt), tradedTotal(o)))
		}
		if o.Sell {
			sell = 1
		}
	}
	varps[base] = price
	varps[base+1] = quantity
	varps[base+2] = tradedQty
	varps[base+3] = tradedCoins
	varps[base+4] = sell
	varps[base+5] = state
	varps[base+6] = itemID
	return varps
}

// allMarketVarps is allMarketVarps(player).
func (s *state) allMarketVarps(p *game.Player) map[int]int {
	varps := map[int]int{}
	slots := s.completedOffers(p)
	for slot := 0; slot < 8; slot++ {
		for id, value := range marketVarps(p, slot, slots[slot]) {
			varps[id] = value
		}
	}
	return varps
}

// --- history and completion ---------------------------------

// recordHistory is recordHistory(player, offer): prepend
// the finished trade to the history attribute, capped at
// historyLimit. The caller saves.
func (s *state) recordHistory(p *game.Player, o *offer) bool {
	if o == nil || o.HistoryRecorded || !o.Finished || o.Aborted {
		return false
	}
	total := tradedTotal(o)
	if o.ItemID <= 0 || o.Quantity <= 0 || total < 0 {
		return false
	}
	completedAt := o.CompletedAt
	if completedAt == 0 && o.CompletesAt != nil {
		completedAt = *o.CompletesAt
	}
	if completedAt == 0 {
		completedAt = s.now()
	}
	entryTax := tax(p, o)
	history := append([]historyEntry{{
		ItemID:      o.ItemID,
		Sell:        o.Sell,
		Quantity:    o.Quantity,
		Total:       total,
		Tax:         entryTax,
		CompletedAt: completedAt,
	}}, s.tradeHistory(p)...)
	if len(history) > historyLimit {
		history = history[:historyLimit]
	}
	s.setTradeHistory(p, history)
	o.HistoryRecorded = true
	// Phase 247: a recorded row counts lifetime (history
	// itself is capped, so totals would otherwise age out).
	countTrade247(p, o, total, entryTax)
	return true
}

// scheduleCompletion is scheduleCompletion(player, offer):
// arm the fill timer (TS setTimeout), or record history for
// an already-finished offer. A nil completesAt never fills.
func (s *state) scheduleCompletion(p *game.Player, o *offer) {
	if o == nil {
		return
	}
	if o.Finished || o.CompletesAt == nil {
		if s.recordHistory(p, o) {
			s.persistOffers(p)
		}
		return
	}
	delay := max(0, *o.CompletesAt-s.now())
	s.mu.Lock()
	if s.timers[p] == nil {
		s.timers[p] = map[int]*time.Timer{}
	}
	if old := s.timers[p][o.Slot]; old != nil {
		old.Stop()
	}
	// The callback identifies its own timer to deregister;
	// the atomic hand-off keeps that read race-free when the
	// delay is already due (completeOffer then serializes on
	// s.mu, held here until registration is done).
	var timerPtr atomic.Pointer[time.Timer]
	timer := time.AfterFunc(time.Duration(delay)*time.Millisecond, func() {
		s.completeOffer(p, o, timerPtr.Load())
	})
	timerPtr.Store(timer)
	s.timers[p][o.Slot] = timer
	s.mu.Unlock()
}

// completeOffer is scheduleCompletion's timer body.
func (s *state) completeOffer(p *game.Player, o *offer, timer *time.Timer) {
	s.mu.Lock()
	if timers := s.timers[p]; timers != nil && timers[o.Slot] == timer {
		delete(timers, o.Slot)
	}
	s.mu.Unlock()
	if s.completedOffers(p)[o.Slot] != o {
		return
	}
	// A second timer for the same offer (e.g. rescheduled on
	// login) must not re-save and re-announce an
	// already-completed offer.
	if o.Finished {
		return
	}
	o.Finished = true
	o.CompletedAt = s.now()
	countFilledBuy(p, o, o.CompletedAt)
	traded := int64(o.Quantity) * int64(fillUnitPrice(p, o))
	if o.Sell {
		traded = min(maxTrade, traded)
	} else {
		traded = min(o.Total, traded)
	}
	o.Traded = &traded
	s.recordHistory(p, o)
	s.persistOffers(p)
	s.refreshCollectionBox(p)
	if o.Slot >= 0 && o.Slot < len(collections) {
		sendInterfaceScript(p, 786, nil, marketVarps(p, o.Slot, o), nil,
			map[int]protocol.ScriptInventorySnapshot{collections[o.Slot]: collection(p, o)})
	}
	s.mu.Lock()
	viewingSlot, viewing := s.viewing[p]
	_, drafting := s.drafts[p]
	s.mu.Unlock()
	if p.GetInterfaceId() == geInterface && viewing && viewingSlot == o.Slot && !drafting {
		if sender := senderOf(p); sender != nil {
			sender.SendVarbit(selectedSlotVB, 0)
			sender.SendVarbit(selectedSlotVB, o.Slot+1)
		}
	}
	verb := "Bought"
	if o.Sell {
		verb = "Sold"
	}
	p.SendMessage(verb + " " + formatCount(int64(o.Quantity)) + " x " +
		itemName(p, o.ItemID) + ". Click Collect.")
}

// restoreCompletedOffers is restoreCompletedOffers({player}):
// offers that filled while offline complete in the order
// they filled, not slot order — the buy-limit window opens
// at the first item bought (Wiki), so a later fill in a
// lower slot must not open it first.
func (s *state) restoreCompletedOffers(p *game.Player) {
	slots := s.completedOffers(p)
	ordered := make([]*offer, 0, len(slots))
	for slot := 0; slot < 8; slot++ {
		if o := slots[slot]; o != nil {
			ordered = append(ordered, o)
		}
	}
	// Any out-of-range slot keys in a save follow, in slot
	// order (JS Object.values integer-key order).
	extra := make([]int, 0)
	for slot := range slots {
		if slot < 0 || slot >= 8 {
			extra = append(extra, slot)
		}
	}
	sort.Ints(extra)
	for _, slot := range extra {
		ordered = append(ordered, slots[slot])
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		return completesAtOrInf(ordered[i]) < completesAtOrInf(ordered[j])
	})
	historyUpdated := false
	for _, o := range ordered {
		if o.Finished {
			if s.recordHistory(p, o) {
				historyUpdated = true
			}
		} else {
			s.scheduleCompletion(p, o)
		}
	}
	if historyUpdated {
		s.persistOffers(p)
	}
}

func completesAtOrInf(o *offer) int64 {
	if o == nil || o.CompletesAt == nil {
		return math.MaxInt64
	}
	return *o.CompletesAt
}

// --- collection reminder and login --------------------------

// collectionReminder is collectionReminder(player):
// "Grand Exchange collection: <col=ef1020>1,609,993
// coins</col>" — what the collection box holds. "" when it
// holds nothing (TS null).
func (s *state) collectionReminder(p *game.Player) string {
	var coins int64
	amounts := map[int]int64{}
	var order []int
	slots := s.completedOffers(p)
	for slot := 0; slot < 8; slot++ {
		for _, item := range collection(p, slots[slot]).Slots {
			if item.Quantity <= 0 {
				continue
			}
			if item.ItemID == coinsID {
				coins += int64(item.Quantity)
			} else {
				if _, seen := amounts[item.ItemID]; !seen {
					order = append(order, item.ItemID)
				}
				amounts[item.ItemID] += int64(item.Quantity)
			}
		}
	}
	var parts []string
	if coins > 0 {
		parts = append(parts, formatCount(coins)+" coins")
	}
	// Ours: items are listed after the coins as
	// "quantity x name".
	for _, itemID := range order {
		parts = append(parts, formatCount(amounts[itemID])+" x "+itemName(p, itemID))
	}
	if len(parts) == 0 {
		return ""
	}
	return "Grand Exchange collection: <col=ef1020>" + strings.Join(parts, ", ") + "</col>"
}

// remindersOn is remindersOn(player).
func remindersOn(p *game.Player) bool {
	return p.GetAttribute(remindersAttr) != false
}

// remindCollection is remindCollection({player}, now): the
// login reminder, not repeated within two minutes (world
// hops).
func (s *state) remindCollection(p *game.Player, now int64) {
	if p.IsPlayerBot() || !remindersOn(p) {
		return
	}
	if last, ok := attrNum(p.GetAttribute(remindedAtAttr)); ok {
		lastAt := int64(last)
		if now >= lastAt && now-lastAt < reminderCooldown {
			return
		}
	}
	text := s.collectionReminder(p)
	if text == "" {
		return
	}
	p.SetAttribute(remindedAtAttr, now)
	p.SendMessage(text)
}

// login is login(event). The reminder covers what was
// already waiting; an offer that completes after login
// announces itself.
func (s *state) login(p *game.Player) {
	s.restoreCompletedOffers(p)
	s.remindCollection(p, s.now())
}

// --- item-prices resource -----------------------------------

// ItemPriceSource answers the definition facts
// itemPricesResource needs without a player: the guide
// value (ItemDefinition.getGrandExchangeValue), whether a
// quote exists (the raw grandExchangeValue > 0), and
// whether the id is a note (isNoted). The cache facade
// (ObjType) carries none of these — its Price is the store
// value, not the quote — so cmd/server wiring installs this
// over the definition store (batch 3). Until then the
// endpoint answers an empty object rather than wrong prices.
type ItemPriceSource func(id int) (value int, quoted, noted bool)

var (
	itemPriceMu     sync.RWMutex
	itemPriceSource ItemPriceSource
	quotedPrices    map[string]int
)

// SetItemPriceSource installs the item-prices definition
// source and drops any cached resource.
func SetItemPriceSource(fn ItemPriceSource) {
	itemPriceMu.Lock()
	itemPriceSource = fn
	quotedPrices = nil
	itemPriceMu.Unlock()
}

// itemPricesResource is itemPricesResource(): /api/item-prices,
// the guide price of every quoted item, as the GE charges
// it. The rev 241 client reads guide prices with
// stockmarket_value from a table it loads itself; items not
// listed fall back to their store value there, as price()
// does here. Cached after the first build (TS quotedPrices).
func (s *state) itemPricesResource() map[string]int {
	itemPriceMu.RLock()
	cached, source := quotedPrices, itemPriceSource
	itemPriceMu.RUnlock()
	if cached != nil {
		return cached
	}
	if source == nil {
		return map[string]int{}
	}
	s.mu.Lock()
	defs := s.defs
	s.mu.Unlock()
	if defs == nil {
		return map[string]int{}
	}
	prices := buildItemPrices(defs.GetCounts().Items, source)
	itemPriceMu.Lock()
	if quotedPrices == nil {
		quotedPrices = prices
	}
	cached = quotedPrices
	itemPriceMu.Unlock()
	return cached
}

func buildItemPrices(count int, source ItemPriceSource) map[string]int {
	prices := map[string]int{}
	for id := 0; id < count; id++ {
		value, quoted, noted := source(id)
		if noted || !quoted {
			continue
		}
		prices[strconv.Itoa(id)] = clampPrice(value)
	}
	return prices
}

// formatCount is Number.toLocaleString("en-US") for counts.
func formatCount(n int64) string {
	if n < 0 {
		return "-" + formatCount(-n)
	}
	digits := strconv.FormatInt(n, 10)
	var out strings.Builder
	for i, digit := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out.WriteByte(',')
		}
		out.WriteRune(digit)
	}
	return out.String()
}

// --- state-method forms -------------------------------------
// The interface batch calls the core through the state;
// these delegate to the free functions above.

func (s *state) guidePrice(p *game.Player, o *offer) int { return guidePrice(p, o) }
func (s *state) offerPrice(p *game.Player, o *offer) int { return offerPrice(p, o) }
func (s *state) changePrice(p *game.Player, o *offer, slot int) int {
	return changePrice(p, o, slot)
}
func (s *state) taxExempt(p *game.Player, itemID int) bool { return taxExempt(p, itemID) }
func (s *state) payout(p *game.Player, o *offer) []coinStack {
	return payout(p, o)
}
func (s *state) collection(p *game.Player, o *offer) protocol.ScriptInventorySnapshot {
	return collection(p, o)
}
func (s *state) releaseLimit(p *game.Player, o *offer, now int64) {
	releaseLimit(p, o, now)
}

// marketVarps is marketVarps(slot, offer) without a player:
// placed offers carry their price, so only a
// pre-adjustable-price save (Price 0) loses the guide
// fallback here; allMarketVarps and completion pass the
// player and stay exact.
func (s *state) marketVarps(slot int, o *offer) map[int]int {
	return marketVarps(nil, slot, o)
}

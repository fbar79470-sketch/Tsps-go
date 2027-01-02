package toxicblowpipe

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Charging, checking, unloading, uncharging, dismantling:
// ToxicBlowpipe.plugin.js chargeScales/chargeDarts/
// checkBlowpipe/unloadBlowpipe/unchargeBlowpipe/
// dismantleBlowpipe/openConfirm/confirmPrompt/itemOnItem/
// fillCharges. Items are read live from their slot and
// written back (value semantics; see the package comment).

// slotItem reads the inventory item at slot, or an invalid
// item when out of range.
func slotItem(p *game.Player, slot int) game.Item {
	if slot < 0 || slot >= p.Inventory().Capacity() {
		return game.NewItem(-1, 0)
	}
	return p.Inventory().ItemAt(slot)
}

func itemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	pipeOnLeft := isPipe(event.UsedItemID)
	pipeOnRight := isPipe(event.UsedWithItemID)
	if !pipeOnLeft && !pipeOnRight {
		return
	}
	pipeSlot, otherSlot := event.UsedWithItemSlot, event.UsedItemSlot
	otherID := event.UsedItemID
	if pipeOnLeft {
		pipeSlot, otherSlot = event.UsedItemSlot, event.UsedWithItemSlot
		otherID = event.UsedWithItemID
	}
	pipeItem := slotItem(p, pipeSlot)
	otherItem := slotItem(p, otherSlot)
	if !isPipe(pipeItem.ID()) {
		return
	}
	kind := kindOf(pipeItem)
	if kind != nil && kind.rejects && poisonedDartName.MatchString(p.ItemName(otherID)) {
		event.Handled = true
		p.SendMessage(poisonText)
		return
	}
	// Preset copies never load: Unload and Uncharge pay back
	// plain scales and darts.
	if (otherID == scalesItem || isDart(otherID)) && restricted(otherItem) {
		event.Handled = true
		p.SendMessage(presetText)
		return
	}
	if otherID == scalesItem && kind != nil && kind.scales {
		event.Handled = true
		chargeScales(p, pipeSlot, otherSlot)
		return
	}
	if isDart(otherID) {
		event.Handled = true
		chargeDarts(p, pipeSlot, otherSlot)
	}
}

func chargeScales(p *game.Player, pipeSlot, scaleSlot int) {
	pipeItem := slotItem(p, pipeSlot)
	current := readState(pipeItem).Scales
	if current >= maxScales {
		p.SendMessage("Your blowpipe cannot hold any more scales.")
		return
	}
	scaleItem := slotItem(p, scaleSlot)
	add := scaleItem.Amount()
	if add > maxScales-current {
		add = maxScales - current
	}
	if add <= 0 {
		return
	}
	// Only the stack used pays, by its slot.
	p.Inventory().DeleteAtSlot(scaleSlot, add, true)
	updateState(&pipeItem, func(st state) state {
		st.Scales += add
		return st
	})
	p.Inventory().SetItem(pipeSlot, pipeItem)
	add252(p, scalesLoadedAttr252, add)
	refreshState(p, pipeSlot, false)
	checkBlowpipe(p, pipeItem)
}

func chargeDarts(p *game.Player, pipeSlot, dartSlot int) {
	pipeItem := slotItem(p, pipeSlot)
	dartItem := slotItem(p, dartSlot)
	dartID := dartItem.ID()
	st := readState(pipeItem)
	if st.DartAmount >= maxDarts && st.DartID == dartID {
		p.SendMessage("Your blowpipe cannot hold any more darts.")
		return
	}
	inv := p.Inventory()
	swapping := st.DartAmount > 0 && st.DartID != dartID
	returned := game.NewItem(st.DartID, st.DartAmount)
	// A swap that loads the whole new stack frees its slot
	// for the old darts, unless they would merge into a stack.
	freesSlot := swapping && dartItem.Amount() <= maxDarts &&
		!hasSameStack(inv, returned)
	if swapping && inv.GetAddableAmount(returned) < st.DartAmount && !freesSlot {
		p.SendMessage("You need more inventory space to swap the loaded darts.")
		return
	}
	room := maxDarts - st.DartAmount
	if swapping {
		room = maxDarts
	}
	add := dartItem.Amount()
	if add > room {
		add = room
	}
	if add <= 0 {
		return
	}
	inv.DeleteAtSlot(dartSlot, add, true)
	if swapping {
		inv.Add(returned, true)
		// Only the darts come out: the scales stay.
		updateState(&pipeItem, func(st state) state {
			st.DartID, st.DartAmount = -1, 0
			return st
		})
	}
	updateState(&pipeItem, func(st state) state {
		st.DartID = dartID
		st.DartAmount += add
		return st
	})
	inv.SetItem(pipeSlot, pipeItem)
	recordDartsLoaded252(p, dartID, add)
	refreshState(p, pipeSlot, false)
	checkBlowpipe(p, pipeItem)
	if emit != nil {
		emit("toxic-blowpipe:darts-loaded", map[string]any{
			"player": p, "itemId": dartID, "amount": add,
		})
	}
}

// sameStack is the plugin sameStack: id and metadata match
// (Item.Equals compares canonical meta).
func sameStack(held, item game.Item) bool {
	return held.ID() == item.ID() && held.Equals(item)
}

func hasSameStack(inv *game.Inventory, item game.Item) bool {
	for _, held := range inv.Items() {
		if held.IsValid() && sameStack(held, item) {
			return true
		}
	}
	return false
}

func formatAmount(value int) string {
	if value < 0 {
		value = 0
	}
	s := fmt.Sprintf("%d", value)
	var out []byte
	for i, digit := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, digit)
	}
	return string(out)
}

// checkBlowpipe prints the Check line; a fully empty pipe
// prints nothing.
func checkBlowpipe(p *game.Player, item game.Item) bool {
	st := readState(item)
	var parts []string
	if st.DartAmount > 0 && isDart(st.DartID) {
		name := p.ItemName(st.DartID)
		if name == "" {
			name = "darts"
		}
		parts = append(parts, fmt.Sprintf("Darts: <col=007f00>%s x %s</col>.", name, formatAmount(st.DartAmount)))
	} else if st.Scales > 0 {
		parts = append(parts, "Darts: <col=007f00>None</col>.")
	}
	if st.Scales > 0 {
		percent := float64(st.Scales) / maxScales * 100
		parts = append(parts, fmt.Sprintf("Scales: <col=007f00>%s (%.1f%%)</col>.", formatAmount(st.Scales), percent))
	}
	if len(parts) > 0 {
		p.SendMessage(strings.Join(parts, " "))
	}
	return true
}

type returnStack struct{ itemID, amount int }

func dartsToReturn(item game.Item) []returnStack {
	st := readState(item)
	if st.DartAmount > 0 && isDart(st.DartID) {
		return []returnStack{{st.DartID, st.DartAmount}}
	}
	return nil
}

func everythingToReturn(item game.Item) []returnStack {
	st := readState(item)
	var stacks []returnStack
	if st.Scales > 0 {
		stacks = append(stacks, returnStack{scalesItem, st.Scales})
	}
	if st.DartAmount > 0 && isDart(st.DartID) {
		stacks = append(stacks, returnStack{st.DartID, st.DartAmount})
	}
	return stacks
}

// canReturnAll is the plugin canReturnAll: free slots for
// non-merging stacks plus stack headroom.
func canReturnAll(inv *game.Inventory, stacks []returnStack) bool {
	needed := 0
	for _, stack := range stacks {
		if stack.amount <= 0 {
			continue
		}
		if !hasSameStack(inv, game.NewItem(stack.itemID, stack.amount)) {
			needed++
		}
	}
	if inv.GetFreeSlots() < needed {
		return false
	}
	for _, stack := range stacks {
		if stack.amount > 0 && inv.GetAddableAmount(game.NewItem(stack.itemID, stack.amount)) < stack.amount {
			return false
		}
	}
	return true
}

func removeDarts(p *game.Player, slot int) {
	pipeItem := slotItem(p, slot)
	st := readState(pipeItem)
	if st.DartAmount > 0 && isDart(st.DartID) {
		p.Inventory().Add(game.NewItem(st.DartID, st.DartAmount), true)
	}
	updateState(&pipeItem, func(st state) state {
		st.DartID, st.DartAmount = -1, 0
		return st
	})
	p.Inventory().SetItem(slot, pipeItem)
	refreshState(p, slot, false)
}

func removeEverything(p *game.Player, slot int) {
	pipeItem := slotItem(p, slot)
	st := readState(pipeItem)
	if st.Scales > 0 {
		p.Inventory().Add(game.NewItem(scalesItem, st.Scales), true)
	}
	if st.DartAmount > 0 && isDart(st.DartID) {
		p.Inventory().Add(game.NewItem(st.DartID, st.DartAmount), true)
	}
	writeState(&pipeItem, state{DartID: -1})
	p.Inventory().SetItem(slot, pipeItem)
	refreshState(p, slot, false)
}

// pendingPrompt is one open unload/uncharge confirmation.
type pendingPrompt struct {
	slot      int
	itemID    int
	meta      string // canonical meta fingerprint of the pipe
	getStacks func(game.Item) []returnStack
	apply     func(p *game.Player, slot int)
}

var pendingPrompts = map[*game.Player]*pendingPrompt{}

func metaFingerprint(item game.Item) string {
	raw, ok := item.GetMetaValue(metaKey)
	if !ok {
		return ""
	}
	return string(raw)
}

func openConfirm(p *game.Player, item game.Item, slot int, warning string,
	getStacks func(game.Item) []returnStack, apply func(p *game.Player, slot int)) {
	sender, _ := p.Session.(game.DialogueSender)
	if sender == nil {
		return
	}
	// Closing whatever prompt is open first, so the player's
	// Yes answers this prompt (group 584 is shared with the
	// destroy confirmation).
	sender.SendInterfaceRemoval()
	pendingPrompts[p] = &pendingPrompt{
		slot: slot, itemID: item.ID(), meta: metaFingerprint(item),
		getStacks: getStacks, apply: apply,
	}
	sender.SendChatboxInterface(confirmGrp, false)
	sender.SendClientScript(confirmScr,
		game.ClientScriptInt(item.ID()),
		game.ClientScriptInt(item.Amount()),
		game.ClientScriptString("Are you sure you want to uncharge it?"),
		game.ClientScriptString(warning))
}

// confirmPrompt answers the chatbox resume: action 1 Yes,
// 0 No.
func confirmPrompt(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.Action != 0 && event.Action != 1 {
		return false
	}
	p := event.Player
	pending := pendingPrompts[p]
	sender, _ := p.Session.(game.DialogueSender)
	if pending == nil || sender == nil || !sender.IsChatboxInterface(confirmGrp) {
		return false
	}
	delete(pendingPrompts, p)
	sender.SendInterfaceRemoval()
	if event.Action != 1 {
		return true
	}
	pipeItem := slotItem(p, pending.slot)
	if pipeItem.ID() == pending.itemID && metaFingerprint(pipeItem) == pending.meta {
		// The inventory can fill up while the prompt is open:
		// re-check the return as it stands now.
		if !canReturnAll(p.Inventory(), pending.getStacks(pipeItem)) {
			p.SendMessage(noSpace)
		} else {
			pending.apply(p, pending.slot)
		}
	}
	return true
}

// forgetPrompt drops a pending prompt when the destroy
// confirmation replaces it (destroy-item:prompt; no Go
// producer yet — registered anyway).
func forgetPrompt(payload any) {
	if event, ok := payload.(map[string]any); ok {
		if p, ok := event["player"].(*game.Player); ok {
			delete(pendingPrompts, p)
		}
	}
}

// actionItem resolves an item-action event to the live
// inventory item. The worn-item route does not reach named
// item actions in Go (listeners equipment branch gap), so
// inventory slots only — as upstream's handlers read the
// inventory item too.
func actionItem(event *plugins.PluginItemActionEvent) (*game.Player, game.Item, bool) {
	if event == nil || event.Player == nil {
		return nil, game.Item{}, false
	}
	item := slotItem(event.Player, event.Slot)
	return event.Player, item, item.ID() == event.ItemID && isPipe(item.ID())
}

func checkAction(event *plugins.PluginItemActionEvent) bool {
	p, item, ok := actionItem(event)
	if !ok {
		return true
	}
	bump252(p, checksAttr252)
	return checkBlowpipe(p, item)
}

func unloadAction(event *plugins.PluginItemActionEvent) bool {
	p, item, ok := actionItem(event)
	if !ok {
		return true
	}
	stacks := dartsToReturn(item)
	if len(stacks) == 0 {
		return true
	}
	if !canReturnAll(p.Inventory(), stacks) {
		p.SendMessage(noSpace)
		return true
	}
	slot := event.Slot
	openConfirm(p, item, slot, "If you uncharge the blowpipe, all darts will fall out.",
		dartsToReturn, removeDarts)
	return true
}

func unchargeAction(event *plugins.PluginItemActionEvent) bool {
	p, item, ok := actionItem(event)
	if !ok {
		return true
	}
	st := readState(item)
	if st.Scales <= 0 && st.DartAmount <= 0 {
		return true
	}
	if !canReturnAll(p.Inventory(), everythingToReturn(item)) {
		p.SendMessage(noSpace)
		return true
	}
	slot := event.Slot
	openConfirm(p, item, slot, "If you uncharge the blowpipe, all scales and darts will fall out.",
		everythingToReturn, removeEverything)
	return true
}

// dismantleAction: the empty toxic blowpipe becomes 20,000
// scales. No prompt or message.
func dismantleAction(event *plugins.PluginItemActionEvent) bool {
	p, item, ok := actionItem(event)
	if !ok || item.ID() != 12924 {
		return false
	}
	slot := event.Slot
	if restricted(item) {
		p.SendMessage(presetText)
		return true
	}
	inv := p.Inventory()
	scales := game.NewItem(scalesItem, dismantle)
	if hasSameStack(inv, scales) {
		if inv.GetAddableAmount(scales) < dismantle {
			p.SendMessage(noSpace)
			return true
		}
		inv.DeleteAtSlot(slot, 1, true)
		inv.Add(scales, true)
	} else {
		inv.SetItem(slot, scales)
		inv.RefreshItems()
	}
	bump252(p, dismantlesAttr252)
	return true
}

// fillCharges answers item:fill-charges: a full pipe, dragon
// darts. The payload carries the item by pointer so the
// fill writes back.
func fillCharges(payload any) {
	event, ok := payload.(map[string]any)
	if !ok {
		return
	}
	item, ok := event["item"].(*game.Item)
	if !ok || item == nil || !isPipe(item.ID()) {
		return
	}
	kind := kindOf(*item)
	scales := 0
	if kind != nil && kind.scales {
		scales = maxScales
	}
	writeState(item, state{Scales: scales, DartID: 11230, DartAmount: maxDarts})
	event["handled"] = true
}

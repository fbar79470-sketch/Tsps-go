package farming

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// SeedBox is the Go port of SeedBox.Farming.js (164 lines):
// the seed box's contents window (hosidius_seedbox over
// seed_box, six slots, Withdraw 1/3/4/X/All, examine on op
// 10, drag-to-reorder). The box is six fixed slots: a new
// kind goes into the first free slot, a kind taken out in
// full leaves its slot free, and dragging one slot onto
// another swaps them.

// seedBoxSession is one open seed box (SeedBox SESSIONS):
// the box item and its inventory slot.
type seedBoxSession struct {
	box  game.Item
	slot int
}

// seedBoxEntry is one stored seed kind (SeedBox entriesOf):
// the seed id and the stored count.
type seedBoxEntry struct {
	seed   int
	amount int
}

const (
	seedBoxSlotsCount       = 6
	seedBoxOpX              = 4
	seedBoxOpAll            = 5
	seedBoxOpExamine        = 10
	seedBoxMaxAmount        = 2147483647
	seedBoxInterfaceInvInit = 149
)

// seedBoxAmounts are the fixed withdraw amounts for ops
// 1-3 (SeedBox AMOUNTS).
var seedBoxAmounts = []int{1, 3, 4}

// seedBoxOpFlags are the seed-layer op flags (SeedBox
// OP_FLAGS): ops 1-5 + 10, depth 1, drag target.
const seedBoxOpFlags = (1 << 1) | (1 << 2) | (1 << 3) | (1 << 4) | (1 << 5) | (1 << 10) | (1 << 17) | (1 << 20)

// seedBoxSlots returns the six slots in order, nil for a
// free one (SeedBox slotsOf): the saved slot order first,
// then the remaining kinds by item id into the free slots.
func seedBoxSlots(box game.Item) []*seedBoxEntry {
	stored := storedMap(box)
	slots := make([]*seedBoxEntry, seedBoxSlotsCount)
	placed := map[int]bool{}
	var order []int
	if raw, ok := box.GetMetaValue("farming:slots"); ok && len(raw) > 0 {
		_ = json.Unmarshal(raw, &order)
	}
	for slot, id := range order {
		if slot >= seedBoxSlotsCount {
			break
		}
		if count := stored[strconv.Itoa(id)]; count > 0 && !placed[id] {
			slots[slot] = &seedBoxEntry{seed: id, amount: count}
			placed[id] = true
		}
	}
	rest := make([]seedBoxEntry, 0, len(stored))
	for idStr, count := range stored {
		id, _ := strconv.Atoi(idStr)
		if count > 0 && !placed[id] {
			rest = append(rest, seedBoxEntry{seed: id, amount: count})
		}
	}
	sort.Slice(rest, func(i, j int) bool { return rest[i].seed < rest[j].seed })
	for _, entry := range rest {
		free := -1
		for i, slot := range slots {
			if slot == nil {
				free = i
				break
			}
		}
		if free < 0 {
			break
		}
		entry := entry
		slots[free] = &entry
	}
	return slots
}

// seedBoxEntries returns the stored kinds in slot order
// (SeedBox entriesOf).
func seedBoxEntries(box game.Item) []seedBoxEntry {
	out := make([]seedBoxEntry, 0, seedBoxSlotsCount)
	for _, entry := range seedBoxSlots(box) {
		if entry != nil {
			out = append(out, *entry)
		}
	}
	return out
}

// seedBoxEntries is the method form of seedBoxEntries
// (Guild entriesOf / Patches plantFromBox call it on the
// shared state).
func (s *shared) seedBoxEntries(item game.Item) []seedBoxEntry {
	return seedBoxEntries(item)
}

// arrangeSeedBox saves the slot order after the contents
// changed (SeedBox arrange): new kinds take the first free
// slots, emptied kinds free theirs. The item must be
// written back into its container afterwards.
func (s *shared) arrangeSeedBox(item *game.Item) {
	arrangeSeedBox(item, seedBoxSlots(*item))
}

// arrangeSeedBox saves a given slot order on a box item.
func arrangeSeedBox(item *game.Item, slots []*seedBoxEntry) {
	if item == nil {
		return
	}
	order := make([]int, 0, len(slots))
	for _, entry := range slots {
		if entry == nil {
			order = append(order, -1)
		} else {
			order = append(order, entry.seed)
		}
	}
	for len(order) > 0 && order[len(order)-1] == -1 {
		order = order[:len(order)-1]
	}
	if len(order) == 0 {
		item.SetMetaValue("farming:slots", nil)
		return
	}
	raw, _ := json.Marshal(order)
	item.SetMetaValue("farming:slots", raw)
}

// seedBoxAmount returns how many of id a box holds
// (SeedBox amountOf).
func seedBoxAmount(box game.Item, id int) int {
	return storedMap(box)[strconv.Itoa(id)]
}

// seedBoxTake takes amount of id out of a box item
// (SeedBox take): the item must be written back
// afterwards.
func seedBoxTake(box *game.Item, id, amount int) {
	if box == nil {
		return
	}
	stored := storedMap(*box)
	stored[strconv.Itoa(id)] -= amount
	if stored[strconv.Itoa(id)] <= 0 {
		delete(stored, strconv.Itoa(id))
	}
	setStoredMap(box, stored)
	arrangeSeedBox(box, seedBoxSlots(*box))
}

// seedBoxCurrent returns the player's live seed-box
// session (SeedBox current): the interface still open and
// the slot still holding the same box.
func (s *shared) seedBoxCurrent(p *game.Player) *seedBoxSession {
	if p == nil {
		return nil
	}
	session := s.seedBoxSessions[p]
	if session == nil || p.GetInterfaceId() != ifaceSeedBox {
		return nil
	}
	sender, ok := p.Session.(interfaceSender)
	if !ok || !sender.IsSubInterfaceOpen(ifaceSeedBox) {
		return nil
	}
	if p.Inventory().ForSlot(session.slot).ID() != session.box.ID() {
		return nil
	}
	return session
}

// seedBoxSync sends the box's contents (SeedBox sync).
func (s *shared) seedBoxSync(p *game.Player, box game.Item) {
	if p == nil {
		return
	}
	sender, ok := p.Session.(inventorySender)
	if !ok {
		return
	}
	slots := make([]protocol.ItemSlot, 0, seedBoxSlotsCount)
	for i, entry := range seedBoxSlots(box) {
		if entry == nil {
			continue
		}
		slots = append(slots, protocol.ItemSlot{Slot: i, ItemID: entry.seed, Quantity: entry.amount})
	}
	sender.SendInventory(s.tables.InventoryID("seed_box"), seedBoxSlotsCount, slots)
}

// openSeedBoxInterface opens the seed box window (SeedBox
// open): the player's open seed box, over the seed_box
// inventory, with the busy varbit set while it is open.
func (s *shared) openSeedBoxInterface(p *game.Player) {
	if p == nil || !s.tablesOK() {
		return
	}
	box, slot, ok := s.openSeedBoxItem(p)
	if !ok {
		return
	}
	if playerBusy(p) && s.seedBoxCurrent(p) == nil {
		return
	}
	s.seedBoxSessions[p] = &seedBoxSession{box: box, slot: slot}
	s.seedBoxSync(p, box)
	sender, ok := p.Session.(interfaceSender)
	if !ok {
		return
	}
	if busy := s.tables.VarbitID("busy"); busy >= 0 {
		sendVarbit(p, busy, 1)
	}
	p.SetInterfaceId(ifaceSeedBox)
	layer := s.tables.ComponentID("hosidius_seedbox:seed_layer")
	sideModal := s.tables.ComponentID("toplevel_osrs_stretch:sidemodal")
	if sideModal >= 0 {
		sender.SendSubInterface(sideModal, ifaceSeedBox, 0)
	}
	if layer >= 0 {
		sender.SendInterfaceFlagsRange(layer, 0, seedBoxSlotsCount-1, seedBoxOpFlags)
		args := []game.ClientScriptArg{
			game.ClientScriptInt(layer),
			game.ClientScriptInt(s.tables.InventoryID("seed_box")),
			game.ClientScriptInt(2),
			game.ClientScriptInt(3),
			game.ClientScriptInt(1),
			game.ClientScriptInt(-1),
			game.ClientScriptString("Withdraw 1"),
			game.ClientScriptString("Withdraw 3"),
			game.ClientScriptString("Withdraw 4"),
			game.ClientScriptString("Withdraw X"),
			game.ClientScriptString("Withdraw All"),
		}
		sender.SendInterfaceScriptWithArgs(seedBoxInterfaceInvInit, args...)
	}
}

// seedBoxButton handles the seed box close button
// (SeedBox click, close_button): a simple click closes
// the window.
func (s *shared) seedBoxButton(event *plugins.ButtonClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ButtonID == s.tables.ComponentID("hosidius_seedbox:close_button") {
		if sender, ok := event.Player.Session.(interfaceSender); ok {
			sender.SendInterfaceRemoval()
		}
	}
}

// seedBoxWidgetAction handles seed-layer clicks (SeedBox
// click): ops 1-3 withdraw 1/3/4, op 4 prompts for X, op
// 5 withdraws all, op 10 examines.
func (s *shared) seedBoxWidgetAction(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	layer := s.tables.ComponentID("hosidius_seedbox:seed_layer")
	if event.ButtonID == s.tables.ComponentID("hosidius_seedbox:close_button") {
		if op := seedBoxOp(event); op == 1 {
			if sender, ok := p.Session.(interfaceSender); ok {
				sender.SendInterfaceRemoval()
			}
		}
		return
	}
	if event.ButtonID != layer {
		return
	}
	session := s.seedBoxCurrent(p)
	if session == nil {
		return
	}
	slots := seedBoxSlots(session.box)
	if event.Slot < 0 || event.Slot >= len(slots) {
		return
	}
	entry := slots[event.Slot]
	if entry == nil {
		return
	}
	if event.HasItemID && event.ItemID != entry.seed {
		return
	}
	p.SetEnteredAmountAction(nil)
	op := seedBoxOp(event)
	switch {
	case op == seedBoxOpExamine:
		if def := s.tables.defs.GetItem(entry.seed); def != nil && def.Examine != nil {
			p.SendMessage(*def.Examine)
		}
	case op == seedBoxOpX:
		s.seedBoxPrompt(p, session, entry.seed)
	case op == seedBoxOpAll:
		s.seedBoxWithdraw(p, session, entry.seed, seedBoxMaxAmount)
	case op >= 1 && op <= len(seedBoxAmounts):
		s.seedBoxWithdraw(p, session, entry.seed, seedBoxAmounts[op-1])
	}
}

// seedBoxOp returns the click's op: OpID when present,
// else the action (SeedBox click op).
func seedBoxOp(event *plugins.InterfaceActionClickEvent) int {
	if event.HasOpID {
		return event.OpID
	}
	return event.Action
}

// seedBoxWithdraw takes seeds out of the box (SeedBox
// withdraw).
func (s *shared) seedBoxWithdraw(p *game.Player, session *seedBoxSession, id, requested int) {
	if p == nil || session == nil {
		return
	}
	box := p.Inventory().ForSlot(session.slot)
	if seedBoxAmount(box, id) <= 0 || s.seedBoxCurrent(p) != session {
		return
	}
	amount := minInt(seedBoxAmount(box, id), requested)
	amount = minInt(amount, p.Inventory().GetAddableAmount(game.NewItem(id, amount)))
	if amount <= 0 {
		p.SendMessage("Your inventory is full.")
		return
	}
	p.Inventory().AddItem(game.NewItem(id, amount))
	seedBoxTake(&box, id, amount)
	p.Inventory().SetItem(session.slot, box)
	session.box = box
	spam(p, fmt.Sprintf("Emptied %d x %s to your inventory.", amount, s.itemName(id)))
	p.Inventory().RefreshItems()
	s.seedBoxSync(p, box)
}

// seedBoxPrompt prompts for a withdraw amount (SeedBox
// prompt).
func (s *shared) seedBoxPrompt(p *game.Player, session *seedBoxSession, id int) {
	if p == nil || session == nil {
		return
	}
	var action *game.EnteredAmountAction
	action = &game.EnteredAmountAction{
		AcceptsZero: false,
		Execute: func(amount int) {
			if s.seedBoxCurrent(p) != session || p.GetEnteredAmountAction() != action {
				return
			}
			p.SetEnteredAmountAction(nil)
			if amount > 0 {
				s.seedBoxWithdraw(p, session, id, minInt(seedBoxMaxAmount, amount))
			}
		},
	}
	p.SetEnteredAmountAction(action)
	if sender, ok := p.Session.(packetSender); ok {
		sender.SendPacket(protocol.EncodeRunClientScript(108, []protocol.ScriptArg{protocol.ScriptArgString("Enter amount:")}))
	}
}

// seedBoxDrag swaps two box slots on a drag (SeedBox
// drag): a drop on a free slot moves the kind there. It
// reports whether the drag was on the seed layer (claimed),
// even when the session check fails.
func (s *shared) seedBoxDrag(p *game.Player, drag protocol.WidgetDrag) bool {
	if p == nil {
		return false
	}
	layer := s.tables.ComponentID("hosidius_seedbox:seed_layer")
	if drag.SourceWidgetID != int32(layer) || drag.TargetWidgetID != int32(layer) {
		return false
	}
	session := s.seedBoxCurrent(p)
	if session == nil {
		return true
	}
	from, to := drag.SourceSlot, drag.TargetSlot
	slots := seedBoxSlots(session.box)
	if from < 0 || from >= len(slots) || to < 0 || to >= len(slots) || from == to || slots[from] == nil {
		return true
	}
	slots[from], slots[to] = slots[to], slots[from]
	box := p.Inventory().ForSlot(session.slot)
	arrangeSeedBox(&box, slots)
	p.Inventory().SetItem(session.slot, box)
	session.box = box
	s.seedBoxSync(p, box)
	return true
}

// seedBoxInterfaceClosed lists the box's contents on close
// (SeedBox closed): "The seed box contains:" plus one
// "N x Seed." line per kind, or "The seed box is empty."
func (s *shared) seedBoxInterfaceClosed(p *game.Player) {
	if p == nil {
		return
	}
	session := s.seedBoxSessions[p]
	if session == nil {
		return
	}
	delete(s.seedBoxSessions, p)
	if busy := s.tables.VarbitID("busy"); busy >= 0 {
		sendVarbit(p, busy, 0)
	}
	entries := seedBoxEntries(session.box)
	if len(entries) == 0 {
		spam(p, "The seed box is empty.")
		return
	}
	spam(p, "The seed box contains:")
	for _, entry := range entries {
		spam(p, fmt.Sprintf("%d x %s.", entry.amount, s.itemName(entry.seed)))
	}
}

// seedBoxLogout clears the seed-box session on logout
// (SeedBox logout).
func (s *shared) seedBoxLogout(p *game.Player) {
	if p == nil {
		return
	}
	delete(s.seedBoxSessions, p)
}

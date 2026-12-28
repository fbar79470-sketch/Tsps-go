package hunter

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// MagicBoxes.Hunter.js — the imp-in-a-box: the Bank form
// (widget 478), the imp banks up to two items or stacks, and
// the Tele Block / Wilderness-30 / banned-item refusals.
// Citations are line numbers in MagicBoxes.Hunter.js.

// MagicBoxes constants (MagicBoxes.Hunter.js:9-16).
const (
	// magicBoxFormInterface is MagicBoxes.Hunter.js FORM_INTERFACE
	// (bank_deposit_imp, widget 478).
	magicBoxFormInterface = 478
	// magicBoxFormChild is the form's inventory child (3).
	magicBoxFormChild = 3
	// magicBoxFormFlags is MagicBoxes.Hunter.js FORM_FLAGS (0x402:
	// Op1 Deposit and Op10 Examine, as the capture's if_setevents).
	magicBoxFormFlags = 0x402
	// magicBoxOpDeposit is MagicBoxes.Hunter.js OP_DEPOSIT.
	magicBoxOpDeposit = 1
	// magicBoxOpExamine is MagicBoxes.Hunter.js OP_EXAMINE.
	magicBoxOpExamine = 10
)

// magicBoxRefusedNames is MagicBoxes.Hunter.js REFUSED: items
// the Wiki lists the imp refusing; it says "including", so
// this is the listed part only.
var magicBoxRefusedNames = map[string]bool{
	"looting bag": true, "karamjan rum": true, "bloated toad": true,
	"glowing fungus": true, "gnomeball": true, "skeletal gorilla bones": true,
	"book of knowledge": true, "book of arcane knowledge": true,
	"ana in a barrel": true, "plague sample": true, "jim's wet cloth": true,
}

// magicBoxRefusedKeys is MagicBoxes.Hunter.js REFUSED_IDS:
// listed items whose name other items share (the Stick is
// 4179, the Unholy symbol Icthlarin's Little Helper's 4683,
// the Lamp the random events' genie's 2528).
var magicBoxRefusedKeys = []string{"STICK", "UNHOLY_SYMBOL_3", "LAMP"}

// magicBoxFormSender is the session surface the Bank form
// needs (the farming interfaceSender precedent).
type magicBoxFormSender interface {
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
}

// magicBoxFormInterfaceID answers the form's interface group:
// the cache-resolved id when registration resolved it, else
// the TS constant 478.
func (s *shared) magicBoxFormInterfaceID() int {
	if s.magicBoxState != nil && s.magicBoxState.formResolved && s.magicBoxState.formInterface > 0 {
		return s.magicBoxState.formInterface
	}
	return magicBoxFormInterface
}

// magicBoxFormInventoryUID answers the form's inventory UID:
// (group << 16) | 3, cache-resolved when available.
func (s *shared) magicBoxFormInventoryUID() int {
	if s.magicBoxState != nil && s.magicBoxState.formResolved && s.magicBoxState.formInventoryUID > 0 {
		return s.magicBoxState.formInventoryUID
	}
	return (magicBoxFormInterface << 16) | magicBoxFormChild
}

// registerMagicBoxes wires the MagicBoxes hooks
// (Hunter.plugin.js: the Imp-in-a-box item actions and the
// Bank-form interface button).
func (s *shared) registerMagicBoxes(api *plugins.Api) {
	if s.magicBoxState == nil {
		s.magicBoxState = &magicBoxState{}
	}
	for _, name := range []string{"Imp-in-a-box(2)", "Imp-in-a-box(1)"} {
		api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
			"Bank-all": s.magicBoxExplain,
			"Bank":     s.magicBoxOpen,
			"Talk-to":  s.magicBoxExplain,
			"Release":  s.magicBoxRelease,
		}, nil)
	}
	// The form's component ids resolve from the cache at load
	// (widget 478, inventory in child 3): the group id comes
	// from the "bank_deposit_imp" interface gameval. If it
	// cannot be resolved, the form button is not registered
	// (fail closed — the Bank click then only sends the
	// interface, never a deposit).
	if s.tablesOK() && s.tables.defs != nil {
		if group, ok, _ := s.tables.defs.GetInterfaceId("bank_deposit_imp"); ok && group > 0 {
			s.magicBoxState.formInterface = group
			s.magicBoxState.formInventoryUID = (group << 16) | magicBoxFormChild
			s.magicBoxState.formResolved = true
			api.OnInterfaceActionButton([]int{s.magicBoxState.formInventoryUID}, s.magicBoxFormClick)
		}
	}
}

// magicBoxIs is MagicBoxes.Hunter.js isBox.
func (s *shared) magicBoxIs(id int) bool {
	return id > 0 && (id == s.resolveItemID("IMP_IN_A_BOX_2_") || id == s.resolveItemID("IMP_IN_A_BOX_1_"))
}

// magicBoxHeld is MagicBoxes.Hunter.js heldBox: the first
// imp-in-a-box in the inventory, or -1.
func (s *shared) magicBoxHeld(p *game.Player) int {
	if p == nil {
		return -1
	}
	for _, item := range p.Inventory().Items() {
		if s.magicBoxIs(item.ID()) {
			return item.ID()
		}
	}
	return -1
}

// magicBoxBlocked is MagicBoxes.Hunter.js blocked: the imp's
// refusals that do not depend on the item.
//
// DEVIATIONS: (1) the Wilderness-30 refusal cannot be
// evaluated — no wilderness-level seam is installed for
// Hunter (Worker A installed none, and cmd/server wiring is
// outside this slice), so a player deep in the Wilderness is
// not refused here. (2) the can-bank gate
// (H.api.emitCanBank) has no Go equivalent — onCanBank /
// onCanBankItem stay table-only in Go (plugins/shops.go), and
// the bank flows treat an unanswered gate as allow — so the
// imp proceeds when nothing answers it, as TS does with no
// grave/items.
func (s *shared) magicBoxBlocked(p *game.Player) bool {
	if p == nil {
		return true
	}
	if game.TeleBlockIsBlocked(p) {
		p.SendMessage("The imp refuses to bank while you are teleblocked.")
		return true
	}
	return false
}

// magicBoxRefuses is MagicBoxes.Hunter.js refuses.
func (s *shared) magicBoxRefuses(p *game.Player, itemID int) bool {
	if p == nil || !s.tablesOK() {
		return true
	}
	name := strings.ToLower(s.tables.itemName(itemID))
	refused := itemID == s.resolveItemID("MAGIC_BOX") || s.magicBoxIs(itemID) ||
		magicBoxRefusedNames[name]
	if !refused {
		for _, key := range magicBoxRefusedKeys {
			if id := s.resolveItemID(key); id > 0 && id == itemID {
				refused = true
				break
			}
		}
	}
	if refused {
		p.SendMessage("The imp refuses to bank that.")
		return true
	}
	return s.magicBoxBlocked(p)
}

// magicBoxBankSlot is MagicBoxes.Hunter.js bankSlot: banks the
// stack in `slot`; true when the imp delivered it.
func (s *shared) magicBoxBankSlot(p *game.Player, slot int) bool {
	if p == nil || !s.tablesOK() {
		return false
	}
	box := s.magicBoxHeld(p)
	item := p.Inventory().ItemAt(slot)
	if box < 0 || item.ID() <= 0 {
		return false
	}
	itemID := item.ID()
	if s.magicBoxRefuses(p, itemID) {
		return false
	}
	next := s.resolveItemID("MAGIC_BOX")
	if box == s.resolveItemID("IMP_IN_A_BOX_2_") {
		next = s.resolveItemID("IMP_IN_A_BOX_1_")
	}
	if next <= 0 || !s.exchange(p, []itemAmount{{ID: box, Amount: 1}}, []itemAmount{{ID: next, Amount: 1}}, false) {
		return false
	}
	before := p.Inventory().GetAmount(itemID)
	// TS Bank.deposit(player, itemId, slot, amount, true): the
	// ignore flag bypasses the isOpen gate — the imp banks
	// without the bank interface open.
	game.BankDeposit(p, itemID, slot, item.Amount(), true)
	if p.Inventory().GetAmount(itemID) >= before {
		return false
	}
	s.exchange(p, []itemAmount{{ID: box, Amount: 1}}, []itemAmount{{ID: next, Amount: 1}}, true)
	if next == s.resolveItemID("MAGIC_BOX") {
		p.SendMessage("The imp banks your item and escapes.")
	} else {
		p.SendMessage("The imp banks your item. It will deliver one more item or stack.")
	}
	return true
}

// magicBoxUse is MagicBoxes.Hunter.js use, the MagicBoxes step
// of the item-use dispatch (Runtime.Hunter.js itemUse): use an
// imp-in-a-box on an inventory item.
func (s *shared) magicBoxUse(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	pair := [2]int{event.UsedItemID, event.UsedWithItemID}
	box, other := -1, -1
	for i, id := range pair {
		if s.magicBoxIs(id) {
			box, other = id, pair[1-i]
			break
		}
	}
	if box < 0 {
		return false
	}
	event.Handled = true
	slot := -1
	for i, item := range event.Player.Inventory().Items() {
		if item.ID() == other {
			slot = i
			break
		}
	}
	if slot >= 0 {
		s.magicBoxBankSlot(event.Player, slot)
	}
	return true
}

// magicBoxOpen is MagicBoxes.Hunter.js open ("Bank"): the
// negotiation form listing the inventory.
//
// DEVIATION: Go has no sendItemContainer /
// clearItemOnInterface seam (no content sends an inventory
// into a widget uid), so the form opens with its option flags
// set but the inventory grid is not populated from here; the
// deposit clicks still bank by slot. The refresh after a
// deposit likewise cannot repopulate the grid — it only
// closes the form when no box is held.
func (s *shared) magicBoxOpen(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if s.magicBoxBlocked(p) {
		return true
	}
	group := s.magicBoxFormInterfaceID()
	p.SendInterface(group)
	if sender, ok := p.Session.(magicBoxFormSender); ok {
		sender.SendInterfaceFlagsRange(s.magicBoxFormInventoryUID(), 0, 27, magicBoxFormFlags)
	}
	return true
}

// magicBoxFormClick is MagicBoxes.Hunter.js formClick.
func (s *shared) magicBoxFormClick(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return true
	}
	p := event.Player
	if p.GetInterfaceId() != s.magicBoxFormInterfaceID() {
		return true
	}
	op := event.Action
	if event.HasOpID {
		op = event.OpID
	}
	switch op {
	case magicBoxOpExamine:
		if item := p.Inventory().ItemAt(event.Slot); item.ID() > 0 && s.tablesOK() && s.tables.defs != nil {
			if def := s.tables.defs.GetItem(item.ID()); def != nil {
				if def.Examine != nil && *def.Examine != "" {
					p.SendMessage(*def.Examine)
				} else {
					p.SendMessage(def.Name)
				}
			}
		}
	case magicBoxOpDeposit:
		s.magicBoxBankSlot(p, event.Slot)
	}
	s.magicBoxRefreshForm(p)
	return true
}

// magicBoxRefreshForm is MagicBoxes.Hunter.js refreshForm
// (see magicBoxOpen for the missing container-send deviation).
func (s *shared) magicBoxRefreshForm(p *game.Player) {
	if p == nil {
		return
	}
	if s.magicBoxHeld(p) < 0 {
		p.CloseInterface(s.magicBoxFormInterfaceID())
	}
}

// magicBoxExplain is MagicBoxes.Hunter.js explain ("Bank-all"
// / "Talk-to").
func (s *shared) magicBoxExplain(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	event.Player.SendMessage("Use an imp-in-a-box on an inventory item to send that item or stack to your bank.")
	return true
}

// magicBoxRelease is MagicBoxes.Hunter.js release.
func (s *shared) magicBoxRelease(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	if !s.magicBoxIs(event.ItemID) {
		return false
	}
	if s.exchange(event.Player, []itemAmount{{ID: event.ItemID, Amount: 1}}, []itemAmount{{ID: s.resolveItemID("MAGIC_BOX"), Amount: 1}}, true) {
		event.Player.SendMessage("You release the imp.")
	}
	return true
}

// Cargo hold interface (CargoHold.Sailing.js): opening a
// boat's hold, withdrawing and depositing by the selected
// quantity, the deposit buttons, and the tools
// compartment. What the hold accepts lives in cargo.go.
package sailing

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Interface groups, children and modals
// (CargoHold.Sailing.js:17-31).
const (
	cargoHoldGroup      = 943
	cargoSideGroup      = 944
	cargoMainModal      = (161 << 16) | 16
	cargoSideModal      = (161 << 16) | 74
	cargoToggleStacks   = 3
	cargoHoldItems      = 10
	cargoDepositCargo   = 13
	cargoDepositSalvage = 14
	cargoDepositInv     = 15
	cargoHoldTools      = 18
	cargoSideItems      = 1
	cargoSideDismiss    = 8
	cargoHoldGridSlots  = 239
	cargoItemOps        = 0x47e
	cargoIfEventOp1     = 1 << 1

	varpCargoInventory   = 5204
	varpCargoWhitelist   = 5205
	varbitCargoQuantity  = 4430
	varbitCargoWarnOff   = 19123
	varbitCargoStacked   = 19592
	scriptCargoModalBg   = 917
	scriptCargoSteel     = 227
	cargoSoundOpen       = 10907
	cargoSoundDepositAll = 10905
	cargoSoundTool       = 2582
	cargoSoundNothing    = 2277
	cargoSeqPickupTable  = 832 // human_pickuptable (Ledger.PortTasks.js:12)

	cargoCannotStore = "The cargo hold cannot store that item."
	cargoPresetText  = "Preset items cannot be used for this." // PoweredStaff PRESET_TEXT

	// cargoToolRefuseSlot is the crowbar's tools slot, the
	// one tool with refuseIfHeld (sailing-cargo.json tools;
	// tables.go's CargoToolRow does not transcribe it).
	cargoToolRefuseSlot = 3
)

// cargoQuantityButtonModes maps the 1/5/10/X/All buttons
// to depositbox modes (CargoHold.Sailing.js:33).
var cargoQuantityButtonModes = map[int]int{20: 0, 21: 1, 22: 4, 23: 3, 24: 2}

// cargoQuantityModeAmounts maps modes to amounts; mode 3
// (X) prompts (CargoHold.Sailing.js:34-35).
var cargoQuantityModeAmounts = map[int]int{0: 1, 1: 5, 4: 10, 2: int(^uint(0) >> 1)}

const cargoModeX = 3

// cargoHoldNames are every cargo-hold tier's loc name
// (CargoHold.Sailing.js:63).
var cargoHoldNames = []string{
	"Basic cargo hold", "Oak cargo hold", "Teak cargo hold", "Mahogany cargo hold",
	"Camphor cargo hold", "Ironwood cargo hold", "Rosewood cargo hold",
}

// cargoSoundsTakeCrate play when a crate leaves the hold
// (CargoHold.Sailing.js:52).
var cargoSoundsTakeCrate = []int{10903, 10908}

// cargoSession is one player's open cargo-hold interface.
type cargoSession struct {
	boatSlot int
}

// canTakeToolRequest is "sailing:can-take-tool"
// (CargoHold.Sailing.js:306-308): answerers set Allowed
// false (and message the player themselves).
type canTakeToolRequest struct {
	Player  *game.Player
	Slot    int
	Allowed bool
}

// cargoChangedEvent is "sailing:cargo-changed"
// (CargoHold.Sailing.js:401-405): something else put cargo
// in the hold.
type cargoChangedEvent struct {
	Player *game.Player
}

// registerCargoHold wires the cargo-hold interface
// (CargoHold.Sailing.js:412-422).
func (s *shared) registerCargoHold() {
	if s.cargoState.open == nil {
		s.cargoState.open = map[*game.Player]*cargoSession{}
	}
	s.api.PersistAttribute(attrCargoQuantityMode)
	s.api.PersistAttribute(attrCargoWarningDismissed)
	s.api.PersistAttribute(attrCargoDrawStacked)
	actions := map[string]plugins.ObjectInteractionHandler{
		"Open":         s.cargoHoldOpen,
		"Deposit-all":  s.cargoHoldDepositAllFromLoc,
		"Deposit-held": s.cargoHoldDepositHeld,
	}
	for _, name := range cargoHoldNames {
		s.api.OnObjectInteractionNamed(name, actions)
	}
	s.api.OnInterfaceActionClick(s.cargoClickHold)
	s.api.OnCustomEvent("sailing:cargo-changed", s.cargoChanged)
	s.api.OnCustomEvent(game.InterfaceClosedEventName, s.cargoInterfaceClosed)
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			delete(s.cargoState.open, event.Player)
		}
	})
}

// cargoHoldUID builds a widget uid.
func cargoHoldUID(group, child int) int { return (group << 16) | child }

// cargoHeldBoat returns the boat whose hold the player has
// open (or is standing on) (CargoHold.Sailing.js:66-68).
func (s *shared) cargoHeldBoat(p *game.Player) *game.OwnedBoat {
	core := s.sailingCore()
	if core == nil || core.InstanceAboard(p) == nil {
		return nil
	}
	return core.ActiveBoat(p)
}

// cargoHoldIsOpen reports whether the hold interface is
// open (CargoHold.Sailing.js:70-72).
func (s *shared) cargoHoldIsOpen(p *game.Player) bool {
	return p.GetInterfaceId() == cargoHoldGroup && s.cargoHeldBoat(p) != nil
}

// cargoQuantityModeOf returns the selected quantity mode
// (CargoHold.Sailing.js:74-77).
func cargoQuantityModeOf(p *game.Player) int {
	mode := portAttrIntOf(p, attrCargoQuantityMode)
	if mode == cargoModeX {
		return mode
	}
	if _, ok := cargoQuantityModeAmounts[mode]; ok {
		return mode
	}
	return 0
}

// cargoWhitelistMask marks inventory slots the side panel
// lets deposit (CargoHold.Sailing.js:80-87).
func (s *shared) cargoWhitelistMask(p *game.Player) int {
	mask := 0
	for slot, item := range p.Inventory().Items() {
		if item.IsValid() && s.isStorable(item.ID()) {
			mask |= 1 << slot
		}
	}
	return mask
}

// cargoHoldRefresh sends the hold's contents, what can be
// deposited and the sidepanel's repair kits
// (CargoHold.Sailing.js:89-94).
func (s *shared) cargoHoldRefresh(p *game.Player, boat *game.OwnedBoat) {
	s.sendCargoInventory(p, boat)
	sendVarp(p, varpCargoWhitelist, s.cargoWhitelistMask(p))
	sendVarbit(p, varbitSidepanelRepairKits, repairKitUses(boat))
}

// cargoHoldOpen opens the hold (CargoHold.Sailing.js:
// 96-117).
func (s *shared) cargoHoldOpen(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return true
	}
	p := event.Player
	boat := s.cargoHeldBoat(p)
	if boat == nil {
		return true
	}
	s.sendToolUnlocks(p)
	sendVarp(p, varpCargoInventory, inventoryIDOf(boat))
	s.cargoHoldRefresh(p, boat)
	playSound(p, cargoSoundOpen, 0)
	sendClientScript(p, scriptCargoModalBg, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	p.SetInterfaceId(cargoHoldGroup)
	sendSubInterface(p, cargoMainModal, cargoHoldGroup, 0)
	sendSubInterface(p, cargoSideModal, cargoSideGroup, 3)
	sendInterfaceFlags(p, cargoHoldUID(cargoHoldGroup, cargoHoldItems), 0, cargoHoldGridSlots, cargoItemOps)
	sendInterfaceFlags(p, cargoHoldUID(cargoSideGroup, cargoSideItems), 0, 27, cargoItemOps)
	sendInterfaceFlags(p, cargoHoldUID(cargoHoldGroup, cargoHoldTools), 0, 4, cargoIfEventOp1)
	sendString(p, strconv.Itoa(s.capacityOf(boat)), cargoHoldUID(cargoHoldGroup, 5))
	sendClientScript(p, scriptCargoSteel,
		game.ClientScriptInt(cargoHoldUID(cargoHoldGroup, 1)),
		game.ClientScriptString("Cargo Hold: "+s.boatName(boat)))
	sendVarbit(p, varbitCargoQuantity, cargoQuantityModeOf(p))
	sendVarbit(p, varbitCargoWarnOff, map[bool]int{true: 1, false: 0}[portAttrBoolOf(p, attrCargoWarningDismissed)])
	sendVarbit(p, varbitCargoStacked, map[bool]int{true: 1, false: 0}[portAttrBoolOf(p, attrCargoDrawStacked)])
	s.cargoState.open[p] = &cargoSession{boatSlot: boat.Slot}
	return true
}

// cargoToggleStacks flips how the hold grid is drawn
// (CargoHold.Sailing.js:119-124).
func (s *shared) cargoToggleStacks(p *game.Player) {
	stacked := !portAttrBoolOf(p, attrCargoDrawStacked)
	p.SetAttribute(attrCargoDrawStacked, stacked)
	sendVarbit(p, varbitCargoStacked, map[bool]int{true: 1, false: 0}[stacked])
}

// cargoOpAmount returns the amount an item op asks for;
// ok is false for X, which prompts (CargoHold.Sailing.js:
// 129-139).
func cargoOpAmount(p *game.Player, op int) (int, bool) {
	if op == 1 {
		mode := cargoQuantityModeOf(p)
		if mode == cargoModeX {
			return 0, false
		}
		return cargoQuantityModeAmounts[mode], true
	}
	amount, ok := map[int]int{2: 1, 3: 5, 4: 10, 6: int(^uint(0) >> 1)}[op]
	return amount, ok
}

// cargoIsAmountPrompt reports whether an op prompts for an
// amount (CargoHold.Sailing.js:137-139).
func cargoIsAmountPrompt(p *game.Player, op int) bool {
	return op == 5 || (op == 1 && cargoQuantityModeOf(p) == cargoModeX)
}

// cargoWithdraw withdraws from the hold
// (CargoHold.Sailing.js:141-159).
func (s *shared) cargoWithdraw(p *game.Player, slot, itemID, amount int) {
	boat := s.cargoHeldBoat(p)
	if boat == nil || slot < 0 || slot >= len(boat.Cargo) {
		return
	}
	entry := boat.Cargo[slot]
	if entry == nil || entry.ID != itemID || amount <= 0 {
		return
	}
	if s.portIsCrate(itemID) {
		s.cargoWithdrawCrate(p, boat, slot, itemID)
		return
	}
	inventory := p.Inventory()
	room := inventory.GetFreeSlots()
	if s.isStackable(itemID) {
		if inventory.Contains(itemID) || inventory.GetFreeSlots() > 0 {
			room = int(^uint(0) >> 1)
		} else {
			room = 0
		}
	}
	wanted := min(amount, room, countIn(boat, itemID))
	if wanted <= 0 {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	taken := s.takeCargo(boat, slot, itemID, wanted)
	inventory.Add(game.NewItem(itemID, taken), true)
	s.cargoHoldRefresh(p, boat)
}

// cargoWithdrawCrate takes a courier crate into the
// player's hands and closes the hold
// (CargoHold.Sailing.js:163-176).
func (s *shared) cargoWithdrawCrate(p *game.Player, boat *game.OwnedBoat, slot, itemID int) {
	if _, held := s.portHeldCrate(p); held || !portHandsFree(p) {
		p.SendMessage("You cannot pick up any cargo as your hands are full.")
		return
	}
	if s.takeCargo(boat, slot, itemID, 1) != 1 {
		return
	}
	taskSlot := -1
	for i, held := range s.portSlots(p) {
		if held == nil {
			continue
		}
		if task := s.portTaskByID(held.ID); task != nil && task.Crate == itemID {
			taskSlot = i
			break
		}
	}
	sendInterfaceRemoval(p)
	delete(s.cargoState.open, p)
	s.cargoPickUpFromTable(p)
	for _, sound := range cargoSoundsTakeCrate {
		playSound(p, sound, 0)
	}
	s.portCarryCrate(p, itemID, taskSlot)
}

// cargoPickUpFromTable plays human_pickuptable
// (CargoHold.Sailing.js:178-180).
func (s *shared) cargoPickUpFromTable(p *game.Player) {
	seq := cargoSeqPickupTable
	if s.tables != nil && s.tables.defs != nil {
		if id, found, err := s.tables.defs.GetSeqId("human_pickuptable"); err == nil && found {
			seq = id
		}
	}
	p.PerformAnimation(seq, 0)
}

// cargoHoldDepositHeld deposits the carried crate into
// the hold (CargoHold.Sailing.js:185-201).
func (s *shared) cargoHoldDepositHeld(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return true
	}
	p := event.Player
	boat := s.cargoHeldBoat(p)
	crate, held := s.portHeldCrate(p)
	if boat == nil || !held {
		return true
	}
	if s.storeCargo(boat, crate, 1) != 1 {
		p.SendMessage("Your cargo hold is too full to hold any more cargo.")
		return true
	}
	s.cargoPickUpFromTable(p)
	s.portPutDownCrate(p)
	s.later(p, 1, func() {
		playSound(p, cargoSoundDepositAll, 0)
		p.SendMessage("You deposit some cargo into the cargo hold.")
	})
	return true
}

// cargoRestrictedItem reports whether a copy keeps its
// restrictions (preset, untradeable or unbankable), so
// the hold would hand it back plain (PoweredStaff
// restricted).
func cargoRestrictedItem(item game.Item) bool {
	return item.IsPresetItem() || item.IsUntradeable() || item.IsUnbankable()
}

// cargoPlainAmount counts unrestricted copies of an item
// (PoweredStaff plainAmount).
func cargoPlainAmount(inventory *game.Inventory, itemID int) int {
	total := 0
	for _, item := range inventory.Items() {
		if item.ID() == itemID && !cargoRestrictedItem(item) {
			total += item.Amount()
		}
	}
	return total
}

// cargoTakePlain takes from unrestricted copies only
// (PoweredStaff takePlain).
func cargoTakePlain(inventory *game.Inventory, itemID, amount int) {
	left := amount
	for slot, item := range inventory.Items() {
		if left <= 0 {
			return
		}
		if item.ID() != itemID || cargoRestrictedItem(item) {
			continue
		}
		taken := min(left, item.Amount())
		inventory.DeleteAtSlot(slot, taken, true)
		left -= taken
	}
}

// cargoDeposit deposits from the inventory
// (CargoHold.Sailing.js:203-221).
func (s *shared) cargoDeposit(p *game.Player, slot, itemID, amount int) {
	boat := s.cargoHeldBoat(p)
	item := p.Inventory().ItemAt(slot)
	if boat == nil || !item.IsValid() || item.ID() != itemID || amount <= 0 {
		return
	}
	if !s.isStorable(itemID) {
		p.SendMessage(cargoCannotStore)
		return
	}
	if cargoRestrictedItem(item) {
		p.SendMessage(cargoPresetText)
		return
	}
	if tool := s.toolFor(itemID); tool != nil {
		s.cargoStoreTool(p, tool, itemID)
	} else {
		s.cargoStoreItem(p, boat, itemID, amount)
	}
	s.cargoHoldRefresh(p, boat)
}

// cargoStoreItem moves up to amount of an item into the
// hold (CargoHold.Sailing.js:223-230).
func (s *shared) cargoStoreItem(p *game.Player, boat *game.OwnedBoat, itemID, amount int) int {
	wanted := min(amount, cargoPlainAmount(p.Inventory(), itemID))
	stored := s.storeCargo(boat, itemID, wanted)
	if stored > 0 {
		cargoTakePlain(p.Inventory(), itemID, stored)
	}
	if stored < wanted {
		p.SendMessage("Your cargo hold is full.")
	}
	return stored
}

// cargoToolText names a tool in the compartment's lines
// (CargoHold.Sailing.js:232-236).
func (s *shared) cargoToolText(tool *CargoToolRow) string {
	switch tool.Slot {
	case 0:
		return "your captain's log"
	case 1:
		return "a spyglass"
	case 2:
		return "your current duck"
	case 3:
		return "a crowbar"
	case 4:
		return "some diving gear"
	}
	name := "tool"
	if len(tool.Give) > 0 {
		name = strings.ToLower(s.portItemName(tool.Give[0]))
	}
	return "a " + name
}

// cargoToolsContains reports whether a tool slot is in
// the compartment.
func cargoToolsContains(p *game.Player, slot int) bool {
	for _, held := range p.GetSailing().Tools {
		if held == slot {
			return true
		}
	}
	return false
}

// cargoStoredToolParts returns the parts of a tool the
// compartment holds (CargoHold.Sailing.js:242-249).
func (s *shared) cargoStoredToolParts(p *game.Player, tool *CargoToolRow) []int {
	if !cargoToolsContains(p, tool.Slot) {
		return nil
	}
	missing := map[int]bool{}
	for _, id := range p.GetSailing().MissingToolParts {
		missing[id] = true
	}
	var parts []int
	for _, id := range tool.Give {
		if !missing[id] {
			parts = append(parts, id)
		}
	}
	return parts
}

// cargoSetMissingToolParts marks tool parts missing or
// present (CargoHold.Sailing.js:251-257).
func cargoSetMissingToolParts(p *game.Player, ids []int, isMissing bool) {
	state := p.GetSailing()
	missing := map[int]bool{}
	for _, id := range state.MissingToolParts {
		missing[id] = true
	}
	for _, id := range ids {
		if isMissing {
			missing[id] = true
		} else {
			delete(missing, id)
		}
	}
	if len(missing) == 0 {
		state.MissingToolParts = nil
		return
	}
	state.MissingToolParts = state.MissingToolParts[:0]
	for id := range missing {
		state.MissingToolParts = append(state.MissingToolParts, id)
	}
}

// cargoStoreTool puts an item in the tools compartment
// (CargoHold.Sailing.js:263-288).
func (s *shared) cargoStoreTool(p *game.Player, tool *CargoToolRow, itemID int) bool {
	inventory := p.Inventory()
	state := p.GetSailing()
	if len(tool.Give) > 1 {
		accepted := false
		for _, id := range tool.Give {
			if id == itemID {
				accepted = true
			}
		}
		if !accepted || !inventory.Contains(itemID) {
			return false
		}
		for _, part := range s.cargoStoredToolParts(p, tool) {
			if part == itemID {
				p.SendMessage("You already have " + s.cargoToolText(tool) + " in your tools compartment.")
				return false
			}
		}
		if !cargoToolsContains(p, tool.Slot) {
			state.Tools = append(state.Tools, tool.Slot)
			cargoSetMissingToolParts(p, tool.Give, true)
		}
		inventory.Delete(itemID, 1)
		cargoSetMissingToolParts(p, []int{itemID}, false)
		return true
	}
	if cargoToolsContains(p, tool.Slot) {
		p.SendMessage("You already have " + s.cargoToolText(tool) + " in your tools compartment.")
		return false
	}
	held := -1
	for _, id := range tool.Accept {
		if inventory.Contains(id) {
			held = id
			break
		}
	}
	if held < 0 {
		return false
	}
	inventory.Delete(held, 1)
	state.Tools = append(state.Tools, tool.Slot)
	return true
}

// cargoToolRefuse plays the refusal sound and message
// (CargoHold.Sailing.js:290-293).
func cargoToolRefuse(p *game.Player, message string) {
	playSound(p, cargoSoundNothing, 0)
	p.SendMessage(message)
}

// cargoTakeTool takes a tool from the compartment
// (CargoHold.Sailing.js:295-319).
func (s *shared) cargoTakeTool(p *game.Player, slot int) {
	tool := s.toolAt(slot)
	if tool == nil || !cargoToolsContains(p, tool.Slot) {
		return
	}
	request := &canTakeToolRequest{Player: p, Slot: tool.Slot, Allowed: true}
	s.emitEvent("sailing:can-take-tool", request)
	if !request.Allowed {
		return
	}
	inventory := p.Inventory()
	parts := s.cargoStoredToolParts(p, tool)
	if tool.Slot == cargoToolRefuseSlot {
		for _, id := range tool.Accept {
			if inventory.Contains(id) {
				cargoToolRefuse(p, "You already have "+s.cargoToolText(tool)+" in your inventory.")
				return
			}
		}
	}
	if inventory.GetFreeSlots() < len(parts) {
		slots := "one free slot"
		if len(parts) != 1 {
			slots = "two free slots"
		}
		cargoToolRefuse(p, "You need "+slots+" to take "+s.cargoToolText(tool)+" from the tools compartment.")
		return
	}
	state := p.GetSailing()
	for i, held := range state.Tools {
		if held == tool.Slot {
			state.Tools = append(state.Tools[:i], state.Tools[i+1:]...)
			break
		}
	}
	cargoSetMissingToolParts(p, tool.Give, false)
	for _, id := range parts {
		inventory.Add(game.NewItem(id, 1), true)
	}
	p.SendMessage("You collect " + s.cargoToolText(tool) + " from the tools compartment.")
	playSound(p, cargoSoundTool, 0)
	if boat := s.cargoHeldBoat(p); boat != nil {
		s.cargoHoldRefresh(p, boat)
	}
}

// cargoDepositAll deposits everything storable, or one
// category (CargoHold.Sailing.js:321-346).
func (s *shared) cargoDepositAll(p *game.Player, category string) {
	boat := s.cargoHeldBoat(p)
	if boat == nil {
		return
	}
	inventory := p.Inventory()
	seen := map[int]bool{}
	var ids []int
	for _, item := range inventory.Items() {
		if item.ID() < 0 || seen[item.ID()] {
			continue
		}
		seen[item.ID()] = true
		if category != "" {
			if s.categoryOf(item.ID()) == category {
				ids = append(ids, item.ID())
			}
		} else if s.isStorable(item.ID()) {
			ids = append(ids, item.ID())
		}
	}
	if len(ids) == 0 {
		playSound(p, cargoSoundNothing, 0)
		if category != "" {
			p.SendMessage("You have no " + category + " to deposit.")
		} else {
			p.SendMessage("You have nothing suitable to deposit.")
		}
		return
	}
	for _, id := range ids {
		if tool := s.toolFor(id); tool != nil {
			if inventory.Contains(id) {
				s.cargoStoreTool(p, tool, id)
			}
		} else if plain := cargoPlainAmount(inventory, id); plain > 0 && s.cargoStoreItem(p, boat, id, plain) == 0 {
			break
		}
	}
	playSound(p, cargoSoundDepositAll, 0)
	s.cargoHoldRefresh(p, boat)
}

// cargoExamine examines an item (CargoHold.Sailing.js:
// 378-381).
func (s *shared) cargoExamine(p *game.Player, itemID int) {
	text := "Nothing interesting happens."
	if s.tables != nil && s.tables.defs != nil {
		if def := s.tables.defs.GetItem(itemID); def != nil {
			if def.Examine != nil && *def.Examine != "" {
				text = *def.Examine
			} else if def.Name != "" {
				text = def.Name
			}
		}
	}
	p.SendMessage(text)
}

// cargoItemOp runs an item op: withdraw or deposit by the
// op's amount (CargoHold.Sailing.js:383-390).
func (s *shared) cargoItemOp(p *game.Player, op, slot, itemID int, withdraw bool) {
	if op == 10 {
		s.cargoExamine(p, itemID)
		return
	}
	move := s.cargoDeposit
	if withdraw {
		move = s.cargoWithdraw
	}
	if withdraw && s.portIsCrate(itemID) {
		s.cargoWithdraw(p, slot, itemID, 1)
		return
	}
	if cargoIsAmountPrompt(p, op) {
		portArmAmountPrompt(p, func(amount int) { move(p, slot, itemID, amount) })
		return
	}
	if amount, ok := cargoOpAmount(p, op); ok {
		move(p, slot, itemID, amount)
	}
}

// cargoSetQuantityMode sets the quantity mode
// (CargoHold.Sailing.js:392-395).
func cargoSetQuantityMode(p *game.Player, mode int) {
	p.SetAttribute(attrCargoQuantityMode, mode)
	sendVarbit(p, varbitCargoQuantity, mode)
}

// cargoHoldButton handles the hold's buttons
// (CargoHold.Sailing.js:397-405).
func (s *shared) cargoHoldButton(p *game.Player, childID, slot int) {
	switch childID {
	case cargoToggleStacks:
		s.cargoToggleStacks(p)
	case cargoDepositInv:
		s.cargoDepositAll(p, "")
	case cargoDepositSalvage:
		s.cargoDepositAll(p, "salvage")
	case cargoDepositCargo:
		s.cargoDepositAll(p, "cargo")
	case cargoHoldTools:
		s.cargoTakeTool(p, slot)
	default:
		if mode, ok := cargoQuantityButtonModes[childID]; ok {
			cargoSetQuantityMode(p, mode)
		}
	}
}

// cargoClickHold handles hold and side-panel clicks
// (CargoHold.Sailing.js:407-425). Widget-target drags
// (the bank-drag form) deposit/withdraw by their source
// and target slots.
func (s *shared) cargoClickHold(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.GroupID != cargoHoldGroup && event.GroupID != cargoSideGroup {
		return
	}
	p := event.Player
	if !s.cargoHoldIsOpen(p) {
		return
	}
	event.Handled = true
	if event.HasTargetWidgetID {
		s.cargoDragHold(p, event)
		return
	}
	slot := -1
	if event.HasSlot {
		slot = event.Slot
	}
	switch {
	case event.GroupID == cargoHoldGroup && event.ChildID == cargoHoldItems:
		itemID := event.ItemID
		if !event.HasItemID {
			itemID = -1
			if boat := s.cargoHeldBoat(p); boat != nil && slot >= 0 && slot < len(boat.Cargo) && boat.Cargo[slot] != nil {
				itemID = boat.Cargo[slot].ID
			}
		}
		s.cargoItemOp(p, event.Action, slot, itemID, true)
	case event.GroupID == cargoSideGroup && event.ChildID == cargoSideItems:
		itemID := event.ItemID
		if !event.HasItemID {
			itemID = p.Inventory().ItemAt(slot).ID()
		}
		s.cargoItemOp(p, event.Action, slot, itemID, false)
	case event.GroupID == cargoSideGroup && event.ChildID == cargoSideDismiss:
		p.SetAttribute(attrCargoWarningDismissed, true)
		sendVarbit(p, varbitCargoWarnOff, 1)
	case event.GroupID == cargoHoldGroup:
		s.cargoHoldButton(p, event.ChildID, slot)
	}
}

// cargoDragHold handles a widget-target drag onto or out
// of the hold grid: onto the hold deposits the dragged
// item, out of the hold withdraws it, each by the
// selected quantity.
func (s *shared) cargoDragHold(p *game.Player, event *plugins.InterfaceActionClickEvent) {
	targetGroup := int(event.TargetWidgetID >> 16)
	sourceGroup := int(event.SourceWidgetID >> 16)
	switch {
	case targetGroup == cargoHoldGroup && event.HasSourceSlot:
		itemID := p.Inventory().ItemAt(event.SourceSlot).ID()
		if event.HasSourceItemID {
			itemID = event.SourceItemID
		}
		s.cargoItemOp(p, 1, event.SourceSlot, itemID, false)
	case sourceGroup == cargoHoldGroup && event.HasSourceSlot:
		itemID := -1
		if boat := s.cargoHeldBoat(p); boat != nil && event.SourceSlot >= 0 && event.SourceSlot < len(boat.Cargo) && boat.Cargo[event.SourceSlot] != nil {
			itemID = boat.Cargo[event.SourceSlot].ID
		}
		if event.HasSourceItemID {
			itemID = event.SourceItemID
		}
		s.cargoItemOp(p, 1, event.SourceSlot, itemID, true)
	}
}

// cargoHoldDepositAllFromLoc is the hold loc's
// Deposit-all op (CargoHold.Sailing.js:427-430).
func (s *shared) cargoHoldDepositAllFromLoc(event *plugins.ObjectInteractionEvent) bool {
	if event != nil && event.Player != nil {
		s.cargoDepositAll(event.Player, "")
	}
	return true
}

// cargoChanged refreshes an open hold when something else
// put cargo in it (CargoHold.Sailing.js:401-405).
func (s *shared) cargoChanged(payload any) {
	p := portEventPlayer(payload)
	if p == nil {
		return
	}
	if boat := s.cargoHeldBoat(p); boat != nil && s.cargoHoldIsOpen(p) {
		s.cargoHoldRefresh(p, boat)
	}
}

// cargoInterfaceClosed drops the session when the hold
// closes.
func (s *shared) cargoInterfaceClosed(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if ok && event.Player != nil && event.InterfaceID == cargoHoldGroup {
		delete(s.cargoState.open, event.Player)
	}
}

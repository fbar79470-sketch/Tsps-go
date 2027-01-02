// Ledger tables (porttasks/Ledger.PortTasks.js):
// Take-cargo puts a held task's crate in the player's
// hands; Deposit-cargo delivers it at its destination, and
// the last crate completes the task for XP and a bag.
package sailing

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	ledgerSeqPickup       = 832 // human_pickuptable (Ledger.PortTasks.js:12)
	ledgerSoundPickup     = 2739
	ledgerSoundComplete   = 10791
	ledgerRewardBagChance = 1.0 / 5
	portSharkPaint        = 32090
	portSharkPaintChance  = 1.0 / 36

	ledgerHandsFull   = "You cannot pick up any cargo as your hands are full."
	ledgerCrewHelp    = ", but your crew can help with that."
	ledgerCrewDropOff = "Your crew drop off the cargo that needed to be delivered here."
	ledgerNoCargo     = "There is no cargo available for you to collect here."
	ledgerWhichCargo  = "Which cargo would you like to take?"

	ledgerDepositWarningSetting = 463
	ledgerDepositWarningVarbit  = 18137
	ledgerDepositTitle          = "Deposit the cargo?"
)

// ledgerBagXP sizes reward bags by a task's base XP
// (Ledger.PortTasks.js:16).
var ledgerBagXP = []float64{400, 1000, 2500, 6000}

// ledgerNumberWords spells crate counts in the boxes
// (Ledger.PortTasks.js:25).
var ledgerNumberWords = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}

var ledgerDepositOptions = []string{"Yes.", "Yes, and don't ask again.", "No."}

// attachPortLedger wires the ledger tables
// (Ledger.PortTasks.js:306-316).
func (s *shared) attachPortLedger() {
	s.api.PersistAttribute(attrPortUnclaimed)
	s.api.PersistAttribute(attrPortCompleted)
	s.api.OnObjectInteractionNamed("Ledger table", map[string]plugins.ObjectInteractionHandler{
		"Take-cargo":      s.portTakeCargoOp,
		"Take-last-cargo": s.portTakeLastCargo,
		"Take-any-cargo":  s.portTakeAnyCargo,
		"Deposit-cargo":   s.portDepositCargo,
	})
}

// portItemBox shows an item statement box
// (Ledger.PortTasks.js:35-38).
func portItemBox(p *game.Player, itemID int, text string) {
	chain := game.NewDialogueChainBuilder().Add(game.NewItemStatementDialogue(0, itemID, text))
	p.GetDialogueManager().StartDialogues(chain)
}

// portStatement shows a statement box
// (Ledger.PortTasks.js:40-42).
func portStatement(p *game.Player, text string) {
	chain := game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text))
	p.GetDialogueManager().StartDialogues(chain)
}

// portPickupFeedback plays the pickup animation and sound
// (Ledger.PortTasks.js:44-47).
func portPickupFeedback(p *game.Player) {
	p.PerformAnimation(ledgerSeqPickup, 0)
	playSound(p, ledgerSoundPickup, 15)
}

// portMoreToGo spells the crates still to go
// (Ledger.PortTasks.js:50-55).
func portMoreToGo(left int, verb string) string {
	if left <= 0 {
		return ""
	}
	if left == 1 {
		return " There is one more crate of this type to " + verb + "."
	}
	word := ""
	if left < len(ledgerNumberWords) {
		word = ledgerNumberWords[left]
	} else {
		word = portFormatThousands(left)
	}
	return " There are " + word + " more crates of this type to " + verb + "."
}

// portCollectable is one collectable task at a dock: its
// slot index, slot and task (Ledger.PortTasks.js:61-67).
type portCollectable struct {
	index int
	slot  *portTaskSlot
	task  *PortTaskRow
}

// portCollectableAt lists held tasks with a crate still to
// collect at a dock; crew-carried crates count as
// collected (Ledger.PortTasks.js:61-67).
func (s *shared) portCollectableAt(p *game.Player, dockID string) []portCollectable {
	var options []portCollectable
	for i, slot := range s.portSlots(p) {
		if slot == nil {
			continue
		}
		task := s.portTaskByID(slot.ID)
		if task == nil || task.Type != "courier" || task.CargoPort != dockID {
			continue
		}
		if slot.Taken+s.portCrewAmount(p, i) < task.Amount {
			options = append(options, portCollectable{index: i, slot: slot, task: task})
		}
	}
	return options
}

// portTakeable returns the crates takeable at a location,
// or nil after the box saying why not
// (Ledger.PortTasks.js:69-82).
func (s *shared) portTakeable(p *game.Player, location game.Location) (*PortRow, []portCollectable) {
	if _, held := s.portHeldCrate(p); held || !portHandsFree(p) {
		portStatement(p, ledgerHandsFull)
		return nil, nil
	}
	dock := s.portDockAt(location.X, location.Y)
	var options []portCollectable
	if dock != nil {
		options = s.portCollectableAt(p, dock.ID)
	}
	if len(options) == 0 {
		portStatement(p, ledgerNoCargo)
		return nil, nil
	}
	return dock, options
}

// portCargoOption labels a crate choice with its
// destination (Ledger.PortTasks.js:84-88).
func (s *shared) portCargoOption(task *PortTaskRow) string {
	name := s.portCrateName(task.Crate)
	destination := task.Destination
	if dock := s.dockByID(task.Destination); dock != nil {
		destination = dock.Name
	}
	if name != "" {
		name = strings.ToUpper(name[:1]) + name[1:]
	}
	return name + " (" + destination + ")."
}

// portTakeCargo takes a crate in one of the three modes:
// "choose", "last" or "any" (Ledger.PortTasks.js:95-108).
func (s *shared) portTakeCargo(p *game.Player, location game.Location, mode string) {
	dock, options := s.portTakeable(p, location)
	if dock == nil {
		return
	}
	var chosen *portCollectable
	switch mode {
	case "last":
		last := portAttrIntOr(p, attrPortLastSlot, -1)
		for i := range options {
			if options[i].index == last {
				chosen = &options[i]
				break
			}
		}
	case "any":
		at := int(mathRandFloat64() * float64(len(options)))
		if at >= len(options) {
			at = len(options) - 1
		}
		chosen = &options[at]
	}
	if chosen != nil || len(options) == 1 {
		pick := options[0]
		if chosen != nil {
			pick = *chosen
		}
		s.portTake(p, dock, pick)
		return
	}
	s.portChooseCargo(p, location, options)
}

// portChooseCargo asks which cargo to take
// (Ledger.PortTasks.js:110-126).
func (s *shared) portChooseCargo(p *game.Player, location game.Location, options []portCollectable) {
	owner := &struct{}{}
	type pickRef struct {
		index  int
		taskID int
	}
	picks := make([]pickRef, len(options))
	labels := make([]string, len(options))
	for i, option := range options {
		picks[i] = pickRef{index: option.index, taskID: option.task.ID}
		labels[i] = s.portCargoOption(option.task)
	}
	chain := game.NewDialogueChainBuilder().Add(game.NewOptionDialogue(0, dialogueOptionActionFunc(func(option game.DialogueOption) {
		closeChatboxFor(p, owner)
		at := int(option) - 1
		if at < 0 || at >= len(picks) {
			return
		}
		pick := picks[at]
		dock, current := s.portTakeable(p, location)
		if dock == nil {
			return
		}
		for _, candidate := range current {
			if candidate.index == pick.index && candidate.task.ID == pick.taskID {
				s.portTake(p, dock, candidate)
				return
			}
		}
	}), labels...).SetTitle(ledgerWhichCargo))
	p.GetDialogueManager().StartDialogues(chain, owner)
}

// portTake picks up one crate (Ledger.PortTasks.js:
// 128-142).
func (s *shared) portTake(p *game.Player, dock *PortRow, pick portCollectable) {
	held := s.portSlots(p)
	if held[pick.index] == nil {
		return
	}
	held[pick.index].Taken++
	s.portSetSlots(p, held)
	p.SetAttribute(attrPortLastSlot, pick.index)
	portPickupFeedback(p)
	s.portCarryCrate(p, pick.task.Crate, pick.index)
	left := pick.task.Amount - held[pick.index].Taken - s.portCrewAmount(p, pick.index)
	pickup := &portTasksCargoTakenEvent{Player: p, Index: pick.index, Task: pick.task, Dock: dock, Left: left}
	s.emitEvent("port-tasks:cargo-taken", pickup)
	more := portMoreToGo(left, "collect")
	text := more
	if pickup.Helped > 0 && more != "" {
		text = more[:len(more)-1] + ledgerCrewHelp
	}
	portItemBox(p, pick.task.Crate, "You pick up a "+s.portCrateName(pick.task.Crate)+"."+text)
}

func (s *shared) portTakeCargoOp(event *plugins.ObjectInteractionEvent) bool {
	if event != nil && event.Player != nil {
		s.portTakeCargo(event.Player, event.Location, "choose")
	}
	return true
}

func (s *shared) portTakeLastCargo(event *plugins.ObjectInteractionEvent) bool {
	if event != nil && event.Player != nil {
		s.portTakeCargo(event.Player, event.Location, "last")
	}
	return true
}

func (s *shared) portTakeAnyCargo(event *plugins.ObjectInteractionEvent) bool {
	if event != nil && event.Player != nil {
		s.portTakeCargo(event.Player, event.Location, "any")
	}
	return true
}

// portRewardBagFor picks a finished task's bag: a coin
// bag, or 1 in 5 the destination's reward bag
// (Ledger.PortTasks.js:157-162).
func (s *shared) portRewardBagFor(task *PortTaskRow) int {
	size := 0
	for _, xp := range ledgerBagXP {
		if task.XP >= xp {
			size++
		}
	}
	reward := 0
	if bags := s.tables.PortTasks.RewardBags[task.Destination]; size < len(bags) {
		reward = bags[size]
	}
	if mathRandFloat64() < ledgerRewardBagChance && reward > 0 {
		return reward
	}
	if size < len(s.tables.PortTasks.CoinBags) {
		return s.tables.PortTasks.CoinBags[size]
	}
	return 0
}

// portGive gives a reward, or keeps it for Claim-rewards
// when the inventory is full (Ledger.PortTasks.js:
// 164-171).
func (s *shared) portGive(p *game.Player, itemID int) {
	inventory := p.Inventory()
	if inventory.GetFreeSlots() > 0 || (inventory.GetAmount(itemID) > 0 && s.isStackable(itemID)) {
		inventory.AddItem(game.NewItem(itemID, 1))
		return
	}
	s.portWriteUnclaimed(p, append(s.portUnclaimedOf(p), itemID))
}

// portCountCompletion counts a completion in all and today
// (Ledger.PortTasks.js:174-181; the day restarts at
// midnight UTC).
func (s *shared) portCountCompletion(p *game.Player) {
	today := s.nowFunc().UTC().Format("2006-01-02")
	saved, _ := s.portCompletedOf(p)
	next := portCompleted{Total: saved.Total + 1, Day: today, Today: 1}
	if saved.Day == today {
		next.Today = saved.Today + 1
	}
	p.SetAttribute(attrPortCompleted, encodePortAttr(next))
	sendVarp(p, varpPortTasksCompleted, next.Total)
	sendVarbit(p, varbitPortCompletedToday, next.Today)
}

// portCompleteTask finishes a courier task
// (Ledger.PortTasks.js:183-207).
func (s *shared) portCompleteTask(p *game.Player, index int, task *PortTaskRow) {
	held := s.portSlots(p)
	held[index] = nil
	s.portSetSlots(p, held)
	grantSailingXP(p, task.XP)
	if !portTaskNoReward(task) {
		s.portGive(p, s.portRewardBagFor(task))
		if mathRandFloat64() < portSharkPaintChance {
			s.portGive(p, portSharkPaint)
		}
	}
	s.portCountCompletion(p)
	s.portTaskCompleted215(p, task)
	s.portReplaceOnBoard(p, task)
	playSound(p, ledgerSoundComplete, 0)
	if portTaskQuestDelivery(task) {
		portItemBox(p, task.Crate, "You deliver the "+s.portCrateName(task.Crate)+".")
		return
	}
	p.SendMessage("You have finished the " + portBlue(task.Name) + " port task.")
	portItemBox(p, task.Crate, "You deliver the "+s.portCrateName(task.Crate)+" and complete your courier task!")
}

// portReturnable returns the carried crate's slot when
// this dock is where it was picked up, or -1
// (Ledger.PortTasks.js:209-216).
func (s *shared) portReturnable(p *game.Player, crate int, dock *PortRow) int {
	carriedIndex := portAttrIntOr(p, attrPortCarriedSlot, -1)
	if carriedIndex < 0 {
		return -1
	}
	held := s.portSlots(p)
	if carriedIndex >= len(held) || held[carriedIndex] == nil {
		return -1
	}
	source := s.portTaskByID(held[carriedIndex].ID)
	if source != nil && source.Type == "courier" && source.Crate == crate &&
		dock != nil && source.CargoPort == dock.ID && held[carriedIndex].Taken > held[carriedIndex].Delivered {
		return carriedIndex
	}
	return -1
}

// portReturnToSource sets a crate down at its source port
// (Ledger.PortTasks.js:218-228).
func (s *shared) portReturnToSource(p *game.Player, crate int, dock *PortRow) {
	if held, ok := s.portHeldCrate(p); !ok || held != crate {
		return
	}
	index := s.portReturnable(p, crate, dock)
	if index < 0 {
		return
	}
	held := s.portSlots(p)
	held[index].Taken--
	s.portSetSlots(p, held)
	s.portPutDownCrate(p)
	portPickupFeedback(p)
	portItemBox(p, crate, "You deposit the "+s.portCrateName(crate)+".")
}

// portDepositWarningText is the deposit-warning box text
// (Ledger.PortTasks.js:252-254).
func (s *shared) portDepositWarningText(crate int) string {
	return "Are you sure you wish to deposit the " + s.portCrateName(crate) +
		" here? If you obtained this cargo from a different port, you will have to return to that port to re-acquire it."
}

// portDepositWarning asks before setting a crate down away
// from its destination (Ledger.PortTasks.js:230-250).
func (s *shared) portDepositWarning(p *game.Player, crate int, dock *PortRow) {
	owner := &struct{}{}
	chain := game.NewDialogueChainBuilder().
		Add(game.NewStatementDialogue(0, s.portDepositWarningText(crate))).
		Add(game.NewOptionDialogue(1, dialogueOptionActionFunc(func(option game.DialogueOption) {
			closeChatboxFor(p, owner)
			choice := int(option)
			if choice == 2 {
				s.emitEvent("settings:set", map[string]any{"player": p, "settingId": ledgerDepositWarningSetting, "value": 1})
			}
			if choice == 1 || choice == 2 {
				s.portReturnToSource(p, crate, dock)
			}
		}), ledgerDepositOptions...).SetTitle(ledgerDepositTitle))
	p.GetDialogueManager().StartDialogues(chain, owner)
}

// portDepositCargo delivers the carried crate at a ledger
// table (Ledger.PortTasks.js:256-304).
func (s *shared) portDepositCargo(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return true
	}
	p := event.Player
	crate, held := s.portHeldCrate(p)
	if !held {
		return true
	}
	dock := s.portDockAt(event.Location.X, event.Location.Y)
	slots := s.portSlots(p)
	index := -1
	for i, slot := range slots {
		if slot == nil {
			continue
		}
		task := s.portTaskByID(slot.ID)
		if task != nil && task.Crate == crate && dock != nil && task.Destination == dock.ID && slot.Delivered < slot.Taken {
			index = i
			break
		}
	}
	if index < 0 {
		if s.portReturnable(p, crate, dock) < 0 {
			p.SendMessage("This cargo isn't for delivery here.")
			return true
		}
		if getVarbit(p, ledgerDepositWarningVarbit) != 0 {
			s.portReturnToSource(p, crate, dock)
			return true
		}
		s.portDepositWarning(p, crate, dock)
		return true
	}
	task := s.portTaskByID(slots[index].ID)
	if crew := s.portCrewCargo(p)[index]; crew != nil && crew.Crate == crate && crew.Amount > 0 {
		handIn := &portTasksCrewDeliveredEvent{
			Player: p, Index: index, Crate: crew.Crate, Amount: crew.Amount,
			BoatSlot: crew.BoatSlot, Taken: crew.Amount,
		}
		s.portSetCrewCargo(p, index, nil)
		s.emitEvent("port-tasks:crew-delivered", handIn)
		taken := max(0, min(crew.Amount, handIn.Taken))
		slots[index].Delivered += taken
		if taken > 0 {
			p.SendMessage(ledgerCrewDropOff)
		}
	}
	slots[index].Delivered++
	portPickupFeedback(p)
	s.portPutDownCrate(p)
	if slots[index].Delivered < task.Amount {
		s.portSetSlots(p, slots)
		portItemBox(p, crate, "You deliver the "+s.portCrateName(crate)+"."+portMoreToGo(task.Amount-slots[index].Delivered, "deliver"))
		return true
	}
	s.portCompleteTask(p, index, task)
	return true
}

// The boat selection interface (BoatSelection.Sailing.js):
// choosing which of your boats to board at a gangplank or
// to recover at a shipwright (interface 934).
package sailing

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

const (
	selectionGroup      = 934
	selectionBoats      = 5
	selectionBoardMate  = 8
	selectionMainModal  = (161 << 16) | 16
	varbitSelectionMode = 18553
	varpCurrentDock     = 5005
	varpTeleportDock    = 5006
	varbitBusy          = 12393

	scriptMainModalOpen    = 2524
	scriptSelectionInit    = 8621
	scriptRestoreChatInput = 2158

	ifEventPauseButtonOp1 = (1 << 0) | (1 << 1)
	selectionMaxBoats     = 5
)

// Boat selection modes (BoatSelection.Sailing.js MODE).
const (
	selectionCustomise      = 2
	selectionBoard          = 3
	selectionRecover        = 5
	selectionSummon         = 6
	selectionTeleportToBoat = 8
	selectionDestroy        = 9
	selectionBankCargo      = 11
)

// selectionPending is one player's pending boat choice.
type selectionPending struct {
	onChoose      func(slot int)
	onBoardFriend func()
	mode          int
}

// selectionState holds pending choices per player.
type selectionState struct {
	pending map[*game.Player]*selectionPending
}

// inventorySender is the session's inventory send surface.
type inventorySender interface {
	SendInventory(inventoryID, capacity int, slots []protocol.ItemSlot)
}

// sendCargoInventory sends a boat's hold as its sent
// inventory (BoatSelection.Sailing.js:40-42).
func (s *shared) sendCargoInventory(p *game.Player, boat *game.OwnedBoat) {
	sender, ok := p.Session.(inventorySender)
	if !ok {
		return
	}
	capacity := s.capacityOf(boat)
	var slots []protocol.ItemSlot
	for i, slot := range boat.Cargo {
		if slot == nil || i >= capacity {
			continue
		}
		slots = append(slots, protocol.ItemSlot{Slot: i, ItemID: slot.ID, Quantity: slot.Amount})
	}
	sender.SendInventory(sentInventoryIDOf(boat), capacity, slots)
}

// openBoatSelection opens the interface in mode at dock;
// onChoose runs with the chosen boat's slot (from 0), and
// onBoardFriend (Board mode) for its "Board friend's boat"
// button (BoatSelection.Sailing.js:38-55).
func (s *shared) openBoatSelection(p *game.Player, mode int, dock *PortRow, onChoose func(slot int), onBoardFriend func()) {
	s.sendBoatVarbits(p)
	state := p.GetSailing()
	if state != nil {
		for i := range state.Boats {
			s.sendCargoInventory(p, &state.Boats[i])
		}
	}
	selectionDBRow := -1
	if dock != nil {
		selectionDBRow = dock.SelectionDBRow
	}
	if mode == selectionSummon {
		sendVarp(p, varpTeleportDock, selectionDBRow)
	}
	sendVarbit(p, varbitSelectionMode, mode)
	sendVarp(p, varpCurrentDock, selectionDBRow)
	if busyWhileOpen(mode) {
		sendVarbit(p, varbitBusy, 1)
	}
	sendClientScript(p, scriptMainModalOpen, game.ClientScriptInt(-1), game.ClientScriptInt(-3))
	p.SetInterfaceId(selectionGroup)
	sendSubInterface(p, selectionMainModal, selectionGroup, 0)
	sendClientScript(p, scriptSelectionInit)
	sendInterfaceFlags(p, (selectionGroup<<16)|selectionBoats, 1, selectionMaxBoats, ifEventPauseButtonOp1)
	if onBoardFriend != nil {
		sendInterfaceFlags(p, (selectionGroup<<16)|selectionBoardMate, -1, -1, ifEventOp1)
	}
	s.selection.pending[p] = &selectionPending{onChoose: onChoose, onBoardFriend: onBoardFriend, mode: mode}
}

// busyWhileOpen: Summon and Teleport to Boat set busy while
// open (BoatSelection.Sailing.js:57-60).
func busyWhileOpen(mode int) bool {
	return mode == selectionSummon || mode == selectionTeleportToBoat
}

// resetSelection clears what opening set
// (BoatSelection.Sailing.js:63-69).
func (s *shared) resetSelection(p *game.Player, mode int) {
	delete(s.selection.pending, p)
	sendVarbit(p, varbitSelectionMode, 0)
	sendVarp(p, varpCurrentDock, -1)
	if mode == selectionSummon {
		sendVarp(p, varpTeleportDock, -1)
	}
	sendClientScript(p, scriptRestoreChatInput)
}

// closeSelection closes after a choice; busy stays on for a
// summon or a teleport (BoatSelection.Sailing.js:71-75).
func (s *shared) closeSelection(p *game.Player, mode int) {
	s.resetSelection(p, mode)
	sendInterfaceRemoval(p)
}

// selectionClosed handles a close without a choice
// (BoatSelection.Sailing.js:78-83).
func (s *shared) selectionClosed(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok || event.Player == nil || event.InterfaceID != selectionGroup {
		return
	}
	open := s.selection.pending[event.Player]
	if open == nil {
		return
	}
	s.resetSelection(event.Player, open.mode)
	if busyWhileOpen(open.mode) {
		sendVarbit(event.Player, varbitBusy, 0)
	}
}

// chooseBoat handles a choice: a pause-button resume
// (action = slot) or an op 1 click (slot)
// (BoatSelection.Sailing.js:86-105).
func (s *shared) chooseBoat(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil || event.GroupID != selectionGroup {
		return
	}
	if event.ChildID != selectionBoats && event.ChildID != selectionBoardMate {
		return
	}
	event.Handled = true
	p := event.Player
	open := s.selection.pending[p]
	if open == nil || p.GetInterfaceId() != selectionGroup {
		return
	}
	if event.ChildID == selectionBoardMate {
		if open.onBoardFriend == nil {
			return
		}
		s.closeSelection(p, open.mode)
		open.onBoardFriend()
		return
	}
	chosen := event.Action
	if event.HasSlot && event.Slot > 0 {
		chosen = event.Slot
	}
	if chosen < 1 || chosen > selectionMaxBoats {
		return
	}
	s.closeSelection(p, open.mode)
	open.onChoose(chosen - 1)
}

// registerSelection wires the boat selection interface
// (BoatSelection.Sailing.js:113-121).
func (s *shared) registerSelection() {
	s.selection = &selectionState{pending: map[*game.Player]*selectionPending{}}
	s.api.OnInterfaceActionClick(s.chooseBoat)
	s.api.OnCustomEvent(game.InterfaceClosedEventName, s.selectionClosed)
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			delete(s.selection.pending, event.Player)
		}
	})
}

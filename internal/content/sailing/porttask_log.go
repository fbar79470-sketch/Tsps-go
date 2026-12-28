// The Captain's log (porttasks/Log.PortTasks.js): the
// cache's log interface (935), drawn by native CS2 from
// the held task slots; only the current selection is
// transient here.
package sailing

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	logGroup           = 935 // LOG (Log.PortTasks.js:7)
	logMenuChild       = 7
	logCloseChild      = 8
	logTasksChild      = 16
	logBackChild       = 23
	logCancelChild     = 25
	logFloaterUID      = (161 << 16) | 18
	varbitLogTab       = 18572
	varbitLogFirst     = 18573
	varbitLogOpened    = 19135
	varbitLogWarnOff   = 18130
	scriptLogHidePopup = 8709
	scriptLogRedraw    = 8663
	logIfEventOp1      = 1 << 1
)

// portLogSelection is the log's selected task slot.
type portLogSelection struct {
	index int
	slot  portTaskSlot
}

// attachPortLog wires the Captain's log
// (Log.PortTasks.js:126-135).
func (s *shared) attachPortLog() {
	s.api.PersistAttribute(attrLogTab, 0)
	s.api.PersistAttribute(attrLogFirstOpened, false)
	s.api.OnItemActionNamed("Captain's log", map[string]plugins.ItemActionHandler{
		"View-tasks":  s.portLogViewTasks,
		"View-charts": s.portLogViewCharts,
	}, nil)
	s.api.OnInterfaceActionClick(s.portClickLog)
	s.api.OnCustomEvent("port-tasks:slots-changed", s.portLogSlotsChanged)
	s.api.OnCustomEvent(game.InterfaceClosedEventName, s.portLogInterfaceClosed)
	s.api.OnPlayerLogin(s.portLogLogin)
	s.api.OnPlayerLogout(s.portLogLogout)
}

// portLogIsOpen reports whether the log interface is
// mounted: the session's sub-interface tracking when it
// answers, else this slice's open record.
func (s *shared) portLogIsOpen(p *game.Player) bool {
	if w, ok := p.Session.(interface{ IsSubInterfaceOpen(int) bool }); ok {
		return w.IsSubInterfaceOpen(logGroup)
	}
	return s.portTaskState.logOpen[p]
}

// portLogClearSelection clears the log selection
// (Log.PortTasks.js:25-28).
func (s *shared) portLogClearSelection(p *game.Player) {
	delete(s.portTaskState.logSelections, p)
	sendVarbit(p, varbitLogOpened, 0)
}

// portLogOpen opens the log on a tab (Log.PortTasks.js:
// 30-44).
func (s *shared) portLogOpen(p *game.Player, tab int) {
	sendInterfaceRemoval(p)
	s.portLogClearSelection(p)
	p.SetAttribute(attrLogTab, tab)
	p.SetAttribute(attrLogFirstOpened, true)
	s.portSendSlots(p)
	completed, _ := s.portCompletedOf(p)
	sendVarp(p, varpPortTasksCompleted, completed.Total)
	sendVarbit(p, varbitLogFirst, 1)
	sendVarbit(p, varbitLogTab, tab)
	sendSubInterface(p, logFloaterUID, logGroup, 1)
	sendInterfaceFlags(p, (logGroup<<16)|logMenuChild, 10, 12, logIfEventOp1)
	sendInterfaceFlags(p, (logGroup<<16)|logTasksChild, 0, 12, logIfEventOp1)
	sendClientScript(p, scriptLogHidePopup)
	s.portTaskState.logOpen[p] = true
}

// portLogCanRead reports whether the log item can be read
// (Log.PortTasks.js:46-49).
func (s *shared) portLogCanRead(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || portPlayerBusy(event.Player) {
		return false
	}
	current := event.Player.Inventory().ItemAt(event.Slot)
	return current.ID() == event.ItemID && current.Amount() > 0
}

func (s *shared) portLogViewTasks(event *plugins.PluginItemActionEvent) bool {
	if s.portLogCanRead(event) {
		s.portLogOpen(event.Player, 1)
	}
	return true
}

func (s *shared) portLogViewCharts(event *plugins.PluginItemActionEvent) bool {
	if s.portLogCanRead(event) {
		s.portLogOpen(event.Player, 0)
	}
	return true
}

// portLogValidSelection reports whether a selection still
// matches the held slots (Log.PortTasks.js:54-58).
func (s *shared) portLogValidSelection(p *game.Player, selected *portLogSelection) bool {
	if selected == nil || s.portTaskState.logSelections[p] != selected || !s.portLogIsOpen(p) {
		return false
	}
	held := s.portSlots(p)[selected.index]
	return held != nil && *held == selected.slot
}

// portLogFinishCancellation cancels the selected task
// (Log.PortTasks.js:60-63).
func (s *shared) portLogFinishCancellation(p *game.Player, selected *portLogSelection) {
	if s.portLogValidSelection(p, selected) {
		s.portCancel(p, selected.index)
	}
}

// portLogSlotsChanged redraws the mounted log after a
// slot change (Log.PortTasks.js:67-73).
func (s *shared) portLogSlotsChanged(payload any) {
	p := portEventPlayer(payload)
	if p == nil || !s.portLogIsOpen(p) {
		return
	}
	s.portLogClearSelection(p)
	sendClientScript(p, scriptLogRedraw)
	sendClientScript(p, scriptLogHidePopup)
}

// portLogCancelSelected asks before cancelling the
// selected task (Log.PortTasks.js:75-88).
func (s *shared) portLogCancelSelected(p *game.Player) {
	selected := s.portTaskState.logSelections[p]
	if !s.portLogValidSelection(p, selected) {
		return
	}
	task := s.portTaskByID(selected.slot.ID)
	if task == nil || !portTaskCancellable(task) {
		return
	}
	if getVarbit(p, varbitLogWarnOff) == 1 {
		s.portLogFinishCancellation(p, selected)
		return
	}
	s.api.SendMultiChatboxPrompt(p, "Cancel this port task?",
		"Yes, cancel the task.", plugins.PromptCallback(func(*game.Player, int, string) {
			s.portLogFinishCancellation(p, selected)
		}),
		"No, keep the task.", plugins.PromptCallback(func(*game.Player, int, string) {}))
}

// portClickLog handles log clicks (Log.PortTasks.js:
// 92-115).
func (s *shared) portClickLog(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil || event.GroupID != logGroup || event.Action != 1 {
		return
	}
	p := event.Player
	if !s.portLogIsOpen(p) {
		return
	}
	event.Handled = true
	slot := -1
	if event.HasSlot {
		slot = event.Slot
	}
	switch event.ChildID {
	case logCloseChild:
		s.portLogClearSelection(p)
		p.CloseInterface(logGroup)
		delete(s.portTaskState.logOpen, p)
	case logBackChild:
		s.portLogClearSelection(p)
	case logMenuChild:
		if slot == 10 || slot == 12 {
			s.portLogClearSelection(p)
			tab := 0
			if slot == 12 {
				tab = 1
			}
			p.SetAttribute(attrLogTab, tab)
			sendVarbit(p, varbitLogTab, tab)
		}
	case logTasksChild:
		s.portLogClearSelection(p)
		if slot < 0 || slot >= portSlotLimit(p) {
			return
		}
		held := s.portSlots(p)[slot]
		if held == nil || s.portTaskByID(held.ID) == nil {
			return
		}
		s.portTaskState.logSelections[p] = &portLogSelection{index: slot, slot: *held}
		sendVarbit(p, varbitLogOpened, slot+1)
	case logCancelChild:
		s.portLogCancelSelected(p)
	}
}

// portLogInterfaceClosed tracks the log closing by any
// route.
func (s *shared) portLogInterfaceClosed(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok || event.Player == nil || event.InterfaceID != logGroup {
		return
	}
	delete(s.portTaskState.logOpen, event.Player)
	delete(s.portTaskState.logSelections, event.Player)
}

// portLogLogin sends the log's persisted state
// (Log.PortTasks.js:117-122).
func (s *shared) portLogLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	delete(s.portTaskState.logSelections, p)
	sendVarbit(p, varbitLogTab, portAttrIntOf(p, attrLogTab))
	first := 0
	if portAttrBoolOf(p, attrLogFirstOpened) {
		first = 1
	}
	sendVarbit(p, varbitLogFirst, first)
	sendVarbit(p, varbitLogOpened, 0)
}

// portLogLogout clears the log selection
// (Log.PortTasks.js:124).
func (s *shared) portLogLogout(event *plugins.PlayerLogoutEvent) {
	if event != nil && event.Player != nil {
		delete(s.portTaskState.logSelections, event.Player)
		delete(s.portTaskState.logOpen, event.Player)
	}
}

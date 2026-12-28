// Notice boards (porttasks/Board.PortTasks.js): Inspect
// opens the board (941) with the player's eight tasks for
// it; clicking one opens its details (942), whose Accept
// answers the count dialog with 1.
package sailing

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	boardGroup          = 941 // BOARD (Board.PortTasks.js:7)
	boardTasksChild     = 3
	boardPopupChild     = 5
	taskInfoGroup       = 942
	boardMainModal      = (161 << 16) | 16
	scriptBoardOpen     = 2524
	scriptBoardInit     = 8912
	scriptTaskInfo      = 8900
	boardChildrenPerRow = 6
	boardIfEventOp1     = 1 << 1
)

// attachPortBoard wires the notice boards
// (Board.PortTasks.js:129-135).
func (s *shared) attachPortBoard() {
	s.api.PersistAttribute(attrPortBoards)
	s.api.OnObjectInteractionNamed("Notice board", map[string]plugins.ObjectInteractionHandler{
		"Inspect": s.portInspectBoard,
	})
	s.api.OnInterfaceActionClick(s.portClickBoard)
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			delete(s.portTaskState.openBoards, event.Player)
		}
	})
}

// portPickRows picks count rows from a pool at random,
// none repeated and none excluded (Board.PortTasks.js:
// 29-37).
func portPickRows(pool []int, count int, exclude []int) []int {
	excluded := map[int]bool{}
	for _, row := range exclude {
		excluded[row] = true
	}
	var left []int
	for _, row := range pool {
		if !excluded[row] {
			left = append(left, row)
		}
	}
	var picked []int
	for len(picked) < count && len(left) > 0 {
		at := int(mathRandFloat64() * float64(len(left)))
		if at >= len(left) {
			at = len(left) - 1
		}
		picked = append(picked, left[at])
		left = append(left[:at], left[at+1:]...)
	}
	return picked
}

// portBoardTasks returns the player's eight tasks on a
// board, drawn at random from its pool and kept
// (Board.PortTasks.js:42-51).
func (s *shared) portBoardTasks(p *game.Player, dockID string) []int {
	pool := s.tables.PortTasks.Boards[dockID]
	boards := s.portBoardsOf(p)
	inPool := map[int]bool{}
	for _, row := range pool {
		inPool[row] = true
	}
	var rows []int
	for _, row := range boards[dockID] {
		if inPool[row] {
			rows = append(rows, row)
		}
	}
	if len(rows) < portBoardSize {
		rows = append(rows, portPickRows(pool, portBoardSize-len(rows), rows)...)
	}
	boards[dockID] = rows
	s.portWriteBoards(p, boards)
	return rows
}

// portReplaceOnBoard redraws a finished task's board entry
// (Board.PortTasks.js:53-62).
func (s *shared) portReplaceOnBoard(p *game.Player, task *PortTaskRow) {
	if task == nil {
		return
	}
	boards := s.portBoardsOf(p)
	rows := boards[task.Board]
	at := -1
	for i, row := range rows {
		if row == task.Row {
			at = i
			break
		}
	}
	if at < 0 {
		return
	}
	next := portPickRows(s.tables.PortTasks.Boards[task.Board], 1, rows)
	if len(next) == 0 {
		return
	}
	rows[at] = next[0]
	boards[task.Board] = rows
	s.portWriteBoards(p, boards)
}

// portOpenBoard opens a board interface
// (Board.PortTasks.js:64-73).
func (s *shared) portOpenBoard(p *game.Player, dockID string) {
	rows := s.portBoardTasks(p, dockID)
	s.portTaskState.openBoards[p] = dockID
	sendClientScript(p, scriptBoardOpen, game.ClientScriptInt(-1), game.ClientScriptInt(-3))
	p.SetInterfaceId(boardGroup)
	sendSubInterface(p, boardMainModal, boardGroup, 0)
	args := make([]game.ClientScriptArg, len(rows))
	for i, row := range rows {
		args[i] = game.ClientScriptInt(row)
	}
	sendClientScript(p, scriptBoardInit, args...)
	sendInterfaceFlags(p, (boardGroup<<16)|boardTasksChild, 0, portBoardSize*boardChildrenPerRow, boardIfEventOp1)
}

// portInspectBoard opens the board at a notice board loc
// (Board.PortTasks.js:75-81).
func (s *shared) portInspectBoard(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !s.ready() {
		return false
	}
	if !s.portIsBoardLoc(event.ObjectID) {
		return false
	}
	dock := s.portDockAt(event.Location.X, event.Location.Y)
	if dock == nil || s.tables.PortTasks.Boards[dock.ID] == nil {
		return false
	}
	s.portOpenBoard(event.Player, dock.ID)
	return true
}

// portClickBoard opens a clicked task's details
// (Board.PortTasks.js:83-97).
func (s *shared) portClickBoard(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil || event.GroupID != boardGroup || event.ChildID != boardTasksChild {
		return
	}
	event.Handled = true
	p := event.Player
	dockID, open := s.portTaskState.openBoards[p]
	if !open || p.GetInterfaceId() != boardGroup {
		return
	}
	slot := -1
	if event.HasSlot {
		slot = event.Slot
	}
	rows := s.portBoardTasks(p, dockID)
	index := slot / boardChildrenPerRow
	if slot < 0 || index >= len(rows) {
		return
	}
	task := s.portTaskByRow(rows[index])
	if task == nil {
		return
	}
	popupUID := (boardGroup << 16) | boardPopupChild
	sendSubInterface(p, popupUID, taskInfoGroup, 1)
	sendClientScript(p, scriptTaskInfo,
		game.ClientScriptInt(popupUID), game.ClientScriptInt(task.Row),
		game.ClientScriptInt(0), game.ClientScriptInt(0))
	accepted := task
	p.SetEnteredAmountAction(&game.EnteredAmountAction{Execute: func(amount int) {
		s.portAnswerTask(p, dockID, accepted, amount)
	}})
}

// portTaskRefusal returns why a task can't be taken, or ""
// (Board.PortTasks.js:99-110).
func (s *shared) portTaskRefusal(p *game.Player, task *PortTaskRow) string {
	if sailingMaxLevel(p) < task.Level {
		return fmt.Sprintf("You need a Sailing level of %d to take on this task.", task.Level)
	}
	held := s.portSlots(p)
	for _, slot := range held {
		if slot != nil && slot.ID == task.ID {
			return "You have already accepted this task."
		}
	}
	limit := portSlotLimit(p)
	full := true
	for i := 0; i < limit && i < len(held); i++ {
		if held[i] == nil {
			full = false
			break
		}
	}
	if full {
		return "You can't take on any more port tasks right now."
	}
	return ""
}

// portAnswerTask answers the task-details count dialog:
// 1 accepts (Board.PortTasks.js:112-127).
func (s *shared) portAnswerTask(p *game.Player, dockID string, task *PortTaskRow, amount int) {
	closeSubInterface(p, (boardGroup<<16)|boardPopupChild)
	if amount != 1 {
		return
	}
	if refused := s.portTaskRefusal(p, task); refused != "" {
		p.SendMessage(refused)
		return
	}
	held := s.portSlots(p)
	free := -1
	for i, slot := range held {
		if slot == nil && i < portSlotLimit(p) {
			free = i
			break
		}
	}
	if free < 0 {
		return
	}
	held[free] = &portTaskSlot{ID: task.ID}
	s.portSetSlots(p, held)
	if task.Type == "bounty" {
		s.emitEvent("port-tasks:bounty-accepted", &portTasksBountyAcceptedEvent{Player: p, Index: free, Task: task})
	}
	p.SendMessage("You have accepted the " + portBlue(task.Name) + " port task.")
	s.portOpenBoard(p, dockID)
}

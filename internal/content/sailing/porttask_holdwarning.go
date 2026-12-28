// The cargo-in-hold disembark warning
// (porttasks/HoldWarning.PortTasks.js): disembarking at a
// port while the hold still has a crate to deliver there
// asks first. The gangplank slice calls portHoldWarn
// before disembarking.
package sailing

import (
	"osrs-go-server/internal/game"
)

const (
	holdWarningSetting     = 467 // HoldWarning.PortTasks.js:10
	holdWarningDontAsk     = 18144
	holdWarningSession     = 19120
	holdWarningSessionAttr = "port-tasks:hold-warning-off"
	holdWarningTitle       = "Some cargo for this port is still in the cargo hold."
)

var holdWarningOptions = []string{
	"Disembark anyway.",
	"Disembark anyway, and don't ask again.",
	"Disembark anyway, and don't ask again this session.",
	"Remain on the boat.",
}

// portCargoForPort reports whether a courier task has a
// crate in this boat's hold still owed at a dock
// (HoldWarning.PortTasks.js:20-27).
func (s *shared) portCargoForPort(p *game.Player, boat *game.OwnedBoat, dockID string) bool {
	if boat == nil {
		return false
	}
	for _, slot := range s.portSlots(p) {
		if slot == nil {
			continue
		}
		task := s.portTaskByID(slot.ID)
		if task != nil && task.Type == "courier" && task.Destination == dockID &&
			slot.Taken > slot.Delivered && countIn(boat, task.Crate) > 0 {
			return true
		}
	}
	return false
}

// portHoldWarningAsks reports whether the warning applies
// (HoldWarning.PortTasks.js:29-33).
func (s *shared) portHoldWarningAsks(p *game.Player, boat *game.OwnedBoat, dockID string) bool {
	return s.portCargoForPort(p, boat, dockID) &&
		!portAttrBoolOf(p, holdWarningSessionAttr) &&
		getVarbit(p, holdWarningDontAsk) == 0
}

// portHoldWarn asks before disembarking when the warning
// applies; proceed runs on any disembark answer. It
// reports whether it asked (HoldWarning.PortTasks.js:
// 39-64).
func (s *shared) portHoldWarn(p *game.Player, boat *game.OwnedBoat, dockID string, proceed func()) bool {
	if !s.portHoldWarningAsks(p, boat, dockID) {
		return false
	}
	prompt := &holdWarningPrompt{
		Player: p, Boat: boat, DockID: dockID,
		Title: holdWarningTitle, Options: append([]string(nil), holdWarningOptions...),
	}
	s.emitEvent("port-tasks:hold-warning", prompt)
	var options []string
	for _, option := range prompt.Options {
		for _, known := range holdWarningOptions {
			if option == known {
				options = append(options, option)
				break
			}
		}
	}
	owner := &struct{}{}
	chain := game.NewDialogueChainBuilder().Add(game.NewOptionDialogue(0, dialogueOptionActionFunc(func(option game.DialogueOption) {
		closeChatboxFor(p, owner)
		at := int(option) - 1
		if at < 0 || at >= len(options) {
			return
		}
		choice := 0
		for i, known := range holdWarningOptions {
			if options[at] == known {
				choice = i + 1
				break
			}
		}
		if choice == 2 {
			s.emitEvent("settings:set", map[string]any{"player": p, "settingId": holdWarningSetting, "value": 1})
		}
		if choice == 3 {
			p.SetAttribute(holdWarningSessionAttr, true)
			sendVarbit(p, holdWarningSession, 1)
		}
		if choice >= 1 && choice <= 3 && proceed != nil {
			proceed()
		}
	}), options...).SetTitle(prompt.Title))
	p.GetDialogueManager().StartDialogues(chain, owner)
	return true
}

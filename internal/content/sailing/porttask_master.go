// Port masters (porttasks/PortMaster.PortTasks.js):
// Claim-rewards hands in finished bounties and pays out
// kept-back rewards; Cancel-task drops a held task and
// its crates.
package sailing

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// attachPortMaster wires the port masters
// (PortMaster.PortTasks.js:70-74).
func (s *shared) attachPortMaster() {
	s.api.OnNpcInteraction("Port master", map[string]plugins.NpcInteractionHandler{
		"Claim-rewards": s.portClaimRewards,
		"Cancel-task":   s.portCancelTask,
	})
}

// portMasterSay shows a port master's line
// (PortMaster.PortTasks.js:9-12).
func portMasterSay(p *game.Player, npcID int, text string) {
	chain := game.NewDialogueChainBuilder().Add(game.NewNpcDialogue(0, npcID, text))
	p.GetDialogueManager().StartDialogues(chain)
}

// portClaimRewards hands in bounties and unclaimed
// rewards (PortMaster.PortTasks.js:15-36).
func (s *shared) portClaimRewards(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return true
	}
	p := event.Player
	handedIn := s.portClaimBounties(p)
	unclaimed := s.portUnclaimedOf(p)
	if len(unclaimed) == 0 {
		if handedIn {
			portMasterSay(p, event.NpcID, "Thanks, sailor. Here's your payment.")
		} else {
			portMasterSay(p, event.NpcID, "According to my records, you don't have any port task rewards to claim.")
		}
		return true
	}
	var kept []int
	for _, itemID := range unclaimed {
		if p.Inventory().GetFreeSlots() > 0 {
			p.Inventory().AddItem(game.NewItem(itemID, 1))
		} else {
			kept = append(kept, itemID)
		}
	}
	s.portWriteUnclaimed(p, kept)
	portMasterSay(p, event.NpcID, "Thanks, sailor. Here's your payment.")
	return true
}

// portCancel drops a held task and its crates: in the
// player's hands, with the crew, and in their boats'
// holds (PortMaster.PortTasks.js:39-57).
func (s *shared) portCancel(p *game.Player, index int) bool {
	held := s.portSlots(p)
	if index < 0 || index >= len(held) || held[index] == nil {
		return false
	}
	task := s.portTaskByID(held[index].ID)
	if task == nil || !portTaskCancellable(task) {
		return false
	}
	held[index] = nil
	s.portSetSlots(p, held)
	s.portSetCrewCargo(p, index, nil)
	s.emitEvent("port-tasks:cancelled", &portTasksCancelledEvent{Player: p, Index: index, Task: task})
	if task.Crate != 0 {
		if crate, ok := s.portHeldCrate(p); ok && crate == task.Crate {
			s.portPutDownCrate(p)
		}
		if state := p.GetSailing(); state != nil {
			for i := range state.Boats {
				boat := &state.Boats[i]
				s.takeCargo(boat, 0, task.Crate, countIn(boat, task.Crate))
			}
		}
	}
	p.SendMessage("You have cancelled the " + portBlue(task.Name) + " port task.")
	return true
}

// portCancelTask asks which task to cancel
// (PortMaster.PortTasks.js:59-68).
func (s *shared) portCancelTask(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return true
	}
	p := event.Player
	type cancellable struct {
		index int
		task  *PortTaskRow
	}
	var held []cancellable
	for i, slot := range s.portSlots(p) {
		if slot == nil {
			continue
		}
		if task := s.portTaskByID(slot.ID); task != nil && portTaskCancellable(task) {
			held = append(held, cancellable{index: i, task: task})
		}
	}
	if len(held) == 0 {
		portMasterSay(p, event.NpcID, "I'm afraid you don't have any assigned tasks for me to cancel.")
		return true
	}
	var pairs []any
	for _, entry := range held {
		index := entry.index
		pairs = append(pairs, entry.task.Name, plugins.PromptCallback(func(*game.Player, int, string) {
			s.portCancel(p, index)
		}))
	}
	pairs = append(pairs, "Never mind", plugins.PromptCallback(func(*game.Player, int, string) {}))
	s.api.SendMultiChatboxPrompt(p, "Cancel which task?", pairs...)
	return true
}

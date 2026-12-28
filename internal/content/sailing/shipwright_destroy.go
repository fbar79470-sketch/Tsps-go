// Scrapping a boat at a shipwright (shipwright/
// Destroy.Shipwright.js): the conversation's Destroy Boat
// target opens the boat selection, and the transcript's
// own confirmation (projected with the chosen boat's cargo
// warning) destroys it. Shipwright Seb doesn't scrap
// boats; his dock's is the shipyard.
package sailing

import (
	"fmt"
	"strconv"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	destroyTarget        = "Destroy Boat"
	destroyConfirmAction = "shipwright-destroy-confirm"
	destroyDeclineAction = "shipwright-destroy-decline"
	destroyYesOption     = "Yes, destroy it."
	noBoatsCondition     = "If the player doesn't own any boats:"
)

// destroyQuote is one destroy in progress: the shipwright,
// the boats offered, and the boat chosen. The session is
// stamped into the projected confirmation's action steps
// (their ID), so a stale confirmation can't destroy a
// later choice.
type destroyQuote struct {
	npc      *game.NPC
	npcID    int
	rawNpcID int
	name     string
	session  int
	offered  map[int]bool
	selected *int
	warned   bool
	cancel   func() bool
}

var destroyQuotes = map[*game.Player]*destroyQuote{}
var destroySession int

// ordinaryShipwright reports whether a shipwright scraps
// boats: Junior Jim and the ordinary shipwrights, not Seb
// (Destroy.Shipwright.js:23-24).
func ordinaryShipwright(name string) bool {
	return name == "Junior Jim" ||
		(strings.HasPrefix(name, "Shipwright ") && name != "Shipwright Seb")
}

// destroyDialogueAction answers the Destroy Boat target
// (Destroy.Shipwright.js:27-50).
func (s *shared) destroyDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.Action != "open_interface" ||
		event.Target != destroyTarget || !ordinaryShipwright(event.DefinitionName) {
		return
	}
	event.Handled = true
	event.End = true
	p := event.Player
	// Mid-Pandemonium the tutorial raft must not be
	// scrapped; the target is only offered after it.
	if !s.pandemoniumDone(p) {
		return
	}
	destroySession++
	quote := &destroyQuote{
		npc: event.NPC, npcID: event.NPCID, name: event.DefinitionName,
		session: destroySession, offered: map[int]bool{},
	}
	if event.NPC != nil {
		quote.rawNpcID = event.NPC.ID
	}
	for _, boat := range p.GetSailing().Boats {
		quote.offered[boat.Slot] = true
	}
	if len(quote.offered) == 0 {
		return
	}
	destroyQuotes[p] = quote
	s.later(p, 1, func() { s.openDestroySelection(p, quote) })
}

// destroyNearby reports whether the destroy can still run
// with this shipwright (Destroy.Shipwright.js:53-63). The
// resolved form's name is rechecked in TS; Go compares the
// NPC's ids (the same NPC object, its content and raw id).
func (s *shared) destroyNearby(p *game.Player, quote *destroyQuote) bool {
	return destroyQuotes[p] == quote && present(p) && !playerBusy(p) &&
		quote.npc != nil && quote.npc.IsRegistered() &&
		quote.npc.ID == quote.rawNpcID && quote.npc.ContentID() == quote.npcID &&
		p.PrivateArea() == quote.npc.PrivateArea() &&
		p.Location().IsWithinDistance(quote.npc.Location(), 5)
}

// openDestroySelection opens the boat selection for the
// destroy (Destroy.Shipwright.js:66-79).
func (s *shared) openDestroySelection(p *game.Player, quote *destroyQuote) {
	if !s.destroyNearby(p, quote) || p.GetDialogueManager().IsActive() || hasInterruptibleInterface(p) {
		delete(destroyQuotes, p)
		return
	}
	s.openBoatSelection(p, selectionDestroy, s.dockNear(p, 32), func(slot int) {
		s.chooseDestroy(p, quote, slot)
	}, nil)
}

// chooseDestroy projects the transcript's confirmation for
// the chosen boat (Destroy.Shipwright.js:82-95).
func (s *shared) chooseDestroy(p *game.Player, quote *destroyQuote, slot int) {
	if !s.destroyNearby(p, quote) || ownedBoatAt(p, slot) == nil || !quote.offered[slot] {
		delete(destroyQuotes, p)
		return
	}
	quote.selected = &slot
	request := &game.StartNamedRequest{
		Player:         p,
		NPC:            quote.npc,
		NPCID:          quote.npcID,
		HasNPCID:       true,
		DefinitionName: quote.name,
		VariantPage:    quote.name,
		HasVariant:     true,
		Exact:          true,
		Select: func(steps []definition.DialogueStep) []definition.DialogueStep {
			return s.destroyConfirmation(p, quote, steps)
		},
	}
	s.emitEvent("npc-dialogue:start", request)
	quote.cancel = request.Cancel
	if !request.Handled {
		delete(destroyQuotes, p)
	}
}

// destroyConfirmation projects the steps after the Destroy
// Boat target into the confirmation: the cargo warning
// when the boat holds cargo, then the choice with the
// destroy actions stamped in (Destroy.Shipwright.js:40-52).
func (s *shared) destroyConfirmation(p *game.Player, quote *destroyQuote, steps []definition.DialogueStep) []definition.DialogueStep {
	after, found := destroyAfter(steps)
	if !found {
		return nil
	}
	var menu *definition.DialogueStep
	for i := range after {
		if after[i].Type == "choice" && hasDestroyYes(after[i]) {
			step := after[i]
			menu = &step
			break
		}
	}
	if menu == nil {
		return nil
	}
	projected := *menu
	projected.Options = make([]definition.DialogueOptionStep, len(menu.Options))
	for i, option := range menu.Options {
		action := destroyDeclineAction
		if option.Text == destroyYesOption {
			action = destroyConfirmAction
		}
		projected.Options[i] = option
		projected.Options[i].Steps = append([]definition.DialogueStep{{
			Type:   "action",
			Action: action,
			ID:     fmt.Sprintf("destroy:%d", quote.session),
		}}, option.Steps...)
	}
	boat := ownedBoatAt(p, *quote.selected)
	warned := boat != nil && boatHasCargo(boat)
	quote.warned = warned
	var warning *definition.DialogueStep
	for i := range after {
		if after[i].Type != "condition" {
			continue
		}
		for j := range after[i].Steps {
			if after[i].Steps[j].HasNPC {
				step := after[i].Steps[j]
				warning = &step
				break
			}
		}
		break
	}
	switch {
	case warned && warning != nil:
		return []definition.DialogueStep{*warning, projected}
	case warned:
		return nil
	default:
		return []definition.DialogueStep{projected}
	}
}

// destroyAfter finds the confirmation steps: the nested
// steps of the step following the Destroy Boat
// open_interface step, searching nested bodies and option
// branches (Destroy.Shipwright.js:30-39).
func destroyAfter(steps []definition.DialogueStep) ([]definition.DialogueStep, bool) {
	for i, step := range steps {
		if step.Action == "open_interface" && step.Target == destroyTarget {
			if i+1 < len(steps) {
				return steps[i+1].Steps, true
			}
			return nil, true
		}
		if found, ok := destroyAfter(step.Steps); ok {
			return found, true
		}
		for _, option := range step.Options {
			if found, ok := destroyAfter(option.Steps); ok {
				return found, true
			}
		}
	}
	return nil, false
}

func hasDestroyYes(step definition.DialogueStep) bool {
	for _, option := range step.Options {
		if option.Text == destroyYesOption {
			return true
		}
	}
	return false
}

// destroySessionOf reads the session a destroy action step
// was stamped with.
func destroySessionOf(stepID string) (int, bool) {
	rest, ok := strings.CutPrefix(stepID, "destroy:")
	if !ok {
		return 0, false
	}
	session, err := strconv.Atoi(rest)
	return session, err == nil
}

// destroyAction answers the projected confirmation's
// actions (Destroy.Shipwright.js:131-147).
func (s *shared) destroyAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Action != destroyConfirmAction && event.Action != destroyDeclineAction {
		return
	}
	event.Handled = true
	p := event.Player
	quote := destroyQuotes[p]
	session, stamped := destroySessionOf(event.StepID)
	valid := quote != nil && stamped && session == quote.session &&
		event.NPC == quote.npc && quote.selected != nil &&
		s.destroyNearby(p, quote) && ownedBoatAt(p, *quote.selected) != nil &&
		quote.offered[*quote.selected]
	if valid {
		boat := ownedBoatAt(p, *quote.selected)
		if boatHasCargo(boat) {
			// The warning must have been shown: a boat
			// loaded since the choice voids the quote.
			valid = destroyWarned(quote)
		}
	}
	delete(destroyQuotes, p)
	if event.Action == destroyDeclineAction || !valid {
		event.End = true
		return
	}
	boat := ownedBoatAt(p, *quote.selected)
	request := &canDestroyBoatEvent{Player: p, Owned: boat, Allow: true}
	s.emitEvent("sailing:can-destroy-boat", request)
	core := s.sailingCore()
	if request.Allow && core != nil && core.RemoveOwnedBoat(p, *quote.selected) {
		s.sendBoatVarbits(p)
	} else {
		event.End = true
	}
}

// destroyWarned reports whether the quote's confirmation
// carried the cargo warning (recorded when projected).
func destroyWarned(quote *destroyQuote) bool {
	return quote.warned
}

// destroyCondition answers the transcript's no-boats
// condition (Destroy.Shipwright.js:150-153).
func (s *shared) destroyCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.Definition == nil {
		return nil
	}
	if !ordinaryShipwright(event.Definition.Name()) || event.Text != noBoatsCondition {
		return nil
	}
	answer := len(event.Player.GetSailing().Boats) == 0
	return &answer
}

// cancelDestroy drops a destroy and cancels its playback
// (Destroy.Shipwright.js cancel).
func cancelDestroy(p *game.Player) {
	quote := destroyQuotes[p]
	if quote == nil {
		return
	}
	delete(destroyQuotes, p)
	if quote.cancel != nil {
		quote.cancel()
	}
}

// registerDestroyBoat wires the destroy
// (Destroy.Shipwright.js register).
func (s *shared) registerDestroyBoat() {
	s.api.OnCustomEvent("npc-dialogue:action", s.destroyDialogueAction)
	s.api.OnCustomEvent("npc-dialogue:action", s.destroyAction)
	s.api.OnNpcDialogueCondition(s.destroyCondition)
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			cancelDestroy(event.Player)
		}
	})
	s.api.OnCustomEvent(game.InterfaceChangedEventName, func(payload any) {
		event, ok := payload.(game.InterfaceChangedEvent)
		if !ok || event.Player == nil {
			return
		}
		if event.InterfaceID != -1 && event.InterfaceID != selectionGroup {
			cancelDestroy(event.Player)
		}
	})
}

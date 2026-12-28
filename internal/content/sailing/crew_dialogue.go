package sailing

// The crew dialogue dispatch: Recruit, Registrar and
// BankCargo each register dialogue variant/condition hooks
// and npc-dialogue handlers upstream; Go registers one of
// each and dispatches by NPC id, in Crew.Sailing.js's
// attach order (Recruit, Registrar, ..., BankCargo). The
// registrar's ids never overlap a crewmate's forms, and the
// BankCargo conditions are the cargo-hold ones Recruit
// declines, so the dispatch is observably the upstream
// registration order.

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// crewDialogueVariant is the onNpcDialogueVariant hook:
// the registrar's variant, else a crewmate's.
func (s *shared) crewDialogueVariant(event *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if event == nil || event.Player == nil {
		return nil
	}
	if choice := s.crewRegistrarVariant(event.Player, event.NpcID); choice != nil {
		return choice
	}
	return s.crewSelectVariant(event.Player, event.NpcID)
}

// crewDialogueCondition is the onNpcDialogueCondition
// hook: the registrar's answer, else a crewmate's (with
// BankCargo answering the cargo-hold conditions Recruit
// declines).
func (s *shared) crewDialogueCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if answer := s.crewRegistrarCondition(event.Player, event.NpcID, event.Text); answer != nil {
		return answer
	}
	if answer := s.crewAnswerCondition(event.Player, event.NpcID, event.Text); answer != nil {
		return answer
	}
	return s.crewBankCargoCondition(event.Player, event.NpcID, event.Text)
}

// crewDialogueAction is the npc-dialogue:action handler:
// Recruit's recruit messages and markers, the Registrar's
// Crew Management interface, BankCargo's Move Cargo to
// Bank.
func (s *shared) crewDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	s.crewOnAction(event)
	if event.Handled {
		return
	}
	s.crewRegistrarAction(event)
	if event.Handled {
		return
	}
	s.crewBankCargoAction(event)
}

// crewDialogueLine is the npc-dialogue:line handler
// (Recruit's skipped steps).
func (s *shared) crewDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	s.crewOnLine(event)
}

// registerCrewDialogue wires the shared dialogue hooks.
// Called from registerCrewRecruit's unit slot in
// Crew.Sailing.js's order.
func (s *shared) registerCrewDialogue() {
	s.api.OnNpcDialogueVariant(s.crewDialogueVariant)
	s.api.OnNpcDialogueCondition(s.crewDialogueCondition)
	s.api.OnCustomEvent("npc-dialogue:action", s.crewDialogueAction)
	s.api.OnCustomEvent("npc-dialogue:line", s.crewDialogueLine)
}

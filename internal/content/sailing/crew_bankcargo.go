package sailing

// A dock crewmate banking a boat's cargo hold
// (crew/BankCargo.Crew.js): Bank-cargo, or "Can you help
// bank my cargo hold contents?": with no boat at this dock
// the crewmate says so; with every hold empty, their
// "nothing to move" line; otherwise "Move all available
// items from your cargo hold to your bank?" (Yes/No), after
// the boat selection in its bank cargo mode (11) when more
// than one boat is docked here. Yes: their first line
// without continue as the screen fades; 3 ticks later the
// moving box; at 7 the cargo goes to the bank and the
// screen fades back in; at 10 their closing line, by
// whether the bank had room. The lines are the crewmate's
// transcript's (through the crewTranscriptSteps seam; the
// moving box's captured text stands in when the seam is
// unwired).
//
// At least one crewmate must have Deckhandiness 2 or higher
// to use Bank Cargo (Wiki, Crew Management); the refusal
// line is upstream's own wording.

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// BankCargo.Crew.js:19-36.
const (
	crewMoveCargoTarget = "Move Cargo to Bank"
	crewBankPrompt      = "Move all available items from your cargo hold to your bank?"
	crewBankDockRange   = 16
	crewBankNoBoat      = "Your boat isn't docked here."
	crewBankFadeCycles  = 50
	crewBankNoDeckhand  = "None of your crew is a good enough deckhand to bank your cargo."
	crewBankKeptInHold  = "Your crew left some cargo in the hold: it can't be put in your bank."
	crewBankMovingTicks = 3
	crewBankMovedTicks  = 7
	crewBankDoneTicks   = 10
	crewBankMovingText  = "Your crew start moving the contents of the cargo hold..."
)

// crewBoatsAt is the player's boats docked at a dock
// (BankCargo.Crew.js:42-44).
func (s *shared) crewBoatsAt(p *game.Player, dock *PortRow) []*game.OwnedBoat {
	state := p.GetSailing()
	if state == nil || dock == nil {
		return nil
	}
	var boats []*game.OwnedBoat
	for i := range state.Boats {
		boat := &state.Boats[i]
		if boat.Location.Kind == game.BoatLocationDocked && boat.Location.Dock == dock.ID {
			boats = append(boats, boat)
		}
	}
	return boats
}

// crewHoldEmpty reports a hold with nothing in it
// (BankCargo.Crew.js:46-48).
func crewHoldEmpty(boat *game.OwnedBoat) bool {
	if boat == nil {
		return true
	}
	for _, slot := range boat.Cargo {
		if slot != nil && slot.Amount > 0 {
			return false
		}
	}
	return true
}

// crewMoveToBank moves a boat's cargo into the bank, as
// much as fits (BankCargo.Crew.js:50-76): a full bank, or
// a stack at its maximum, leaves the rest in the hold, and
// so does what the bank refuses (asked quietly through
// onCanBankItem, so no refusal per slot). fitted: everything
// the bank accepts went; kept: the slots it refused.
func (s *shared) crewMoveToBank(p *game.Player, boat *game.OwnedBoat) (fitted bool, kept int) {
	fitted = true
	for index, slot := range boat.Cargo {
		if slot == nil || slot.Amount <= 0 {
			continue
		}
		held := game.NewItem(slot.ID, slot.Amount)
		if held.IsUnbankable() {
			kept++
			continue
		}
		if answer := s.api.EmitCanBankItem(p, held, true); answer != nil && !*answer {
			kept++
			continue
		}
		tab := game.BankGetTabForItem(p, slot.ID)
		bank := p.Bank(tab)
		if bank == nil {
			fitted = false
			continue
		}
		moving := bank.GetAddableAmount(game.NewItem(slot.ID, slot.Amount))
		if moving > 0 {
			bank.Add(game.NewItem(slot.ID, moving), false)
		}
		if moving >= slot.Amount {
			boat.Cargo[index] = nil
			continue
		}
		slot.Amount -= moving
		fitted = false
	}
	if game.BankIsOpen(p) {
		if bank := p.Bank(game.BankCurrentTab(p)); bank != nil {
			bank.RefreshItems()
		}
	}
	return fitted, kept
}

// crewPortSteps is the crewmate's at-port variant steps:
// where their bank-cargo conversation lives
// (BankCargo.Crew.js:78-83).
func (s *shared) crewPortSteps(p *game.Player, crew *CrewRow) []definition.DialogueStep {
	for _, rule := range crew.Variants {
		if rule.At != "dock" {
			continue
		}
		if rule.Ghostspeak != nil && *rule.Ghostspeak != s.crewHearsGhosts(p) {
			continue
		}
		return s.crewVariantSteps(crew.Page, rule.Variant)
	}
	return nil
}

// crewLinesUnder is the NPC lines under a transcript
// condition, in order (BankCargo.Crew.js:85-89).
func crewLinesUnder(steps []definition.DialogueStep, condition *regexp.Regexp) []string {
	found := crewFindStep(steps, func(step definition.DialogueStep) bool {
		return step.Type == "condition" && condition.MatchString(step.Text)
	})
	if found == nil {
		return nil
	}
	var lines []string
	for _, step := range found.Steps {
		if step.HasNPC {
			lines = append(lines, step.NPCText)
		}
	}
	return lines
}

var (
	crewBankChoicePattern = regexp.MustCompile(`(?i)move all available items`)
	crewBankYesPattern    = regexp.MustCompile(`(?i)^yes`)
	crewBankFittedPattern = regexp.MustCompile(`(?i)(bank has space|there is sufficient room)`)
	crewBankFullPattern   = regexp.MustCompile(`(?i)(doesn't have space|insufficient room)`)
	crewBankEmptyPattern  = regexp.MustCompile(`(?i)cargo hold is already empty`)
	crewBankItemsPattern  = regexp.MustCompile(`(?i)items in the cargo hold`)
)

// crewYesBranch is what the transcript says once Yes is
// chosen: the prompt, the working line, the moving box and
// the result lines (BankCargo.Crew.js:91-104).
type crewYesBranch struct {
	prompt  string
	working string
	moving  string
	fitted  string
	full    string
}

func (s *shared) crewYesBranchOf(p *game.Player, crew *CrewRow) crewYesBranch {
	branch := crewYesBranch{prompt: crewBankPrompt, moving: crewBankMovingText}
	steps := s.crewPortSteps(p, crew)
	choice := crewFindStep(steps, func(step definition.DialogueStep) bool {
		return step.Type == "choice" && crewBankChoicePattern.MatchString(step.Prompt)
	})
	if choice == nil {
		return branch
	}
	if choice.Prompt != "" {
		branch.prompt = choice.Prompt
	}
	var yes []definition.DialogueStep
	for _, option := range choice.Options {
		if crewBankYesPattern.MatchString(option.Text) {
			yes = option.Steps
			break
		}
	}
	for _, step := range yes {
		if branch.working == "" && step.HasNPC {
			branch.working = step.NPCText
		}
		if step.Type == "message" && step.Text != "" {
			branch.moving = step.Text
		}
	}
	if lines := crewLinesUnder(yes, crewBankFittedPattern); len(lines) > 0 {
		branch.fitted = lines[0]
	}
	if lines := crewLinesUnder(yes, crewBankFullPattern); len(lines) > 0 {
		branch.full = lines[0]
	}
	return branch
}

// crewBankHeadOf is the chathead for a dock crewmate's
// lines (BankCargo.Crew.js:106-108).
func crewBankHeadOf(npc *game.NPC, crew *CrewRow) int {
	if npc != nil {
		return npc.ContentID()
	}
	return crew.NPCs.Dock
}

// crewBankSay says a line as the crewmate, with or without
// "Click here to continue" (BankCargo.Crew.js:110-125).
// The held form returns the waiting dialogue, kept current
// so nothing closes it.
func (s *shared) crewBankSay(p *game.Player, npcID int, crew *CrewRow, text string, canContinue bool) *game.ActionDialogue {
	dialogue := game.NewNpcDialogue(0, npcID, text).WithSpeakerName(crew.Name)
	if canContinue {
		p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(dialogue))
		return nil
	}
	waiting := game.NewActionDialogue(0, game.DialogueActionFunc(func() {
		if text != "" {
			dialogue.SendHeld(p)
		}
	}))
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(waiting))
	return waiting
}

// crewBankNoBoat answers with no boat at this dock:
// Jenkins' captured lines, or a plain message for the
// others (BankCargo.Crew.js:127-139).
func (s *shared) crewBankNoBoat(p *game.Player, npcID int, crew *CrewRow) {
	lines, captured := crewNoBoatLines[crew.ID]
	if !captured {
		p.SendMessage(crewBankNoBoat)
		return
	}
	said := lines.withoutGhostspeak
	if s.crewHearsGhosts(p) {
		said = lines.ghostspeak
	}
	chain := game.NewDialogueChainBuilder()
	for i, step := range said {
		if step.npc != "" {
			chain.Add(game.NewNpcDialogue(i, npcID, step.npc).WithSpeakerName(crew.Name))
		} else {
			chain.Add(game.NewStatementDialogue(i, step.message))
		}
	}
	p.GetDialogueManager().StartDialogues(chain)
}

// crewBankBoat runs the Yes path: the crew move the cargo,
// timed as live (BankCargo.Crew.js:141-163).
func (s *shared) crewBankBoat(p *game.Player, npcID int, crew *CrewRow, boat *game.OwnedBoat) {
	branch := s.crewYesBranchOf(p, crew)
	waiting := s.crewBankSay(p, npcID, crew, branch.working, false)
	busy := func() bool {
		return p.GetDialogueManager().GetCurrent() == game.Dialogue(waiting)
	}
	s.fade(p, true, crewBankFadeCycles, false)
	sendVarbit(p, varbitBusy, 1)
	fitted, kept := true, 0
	s.crewCountdown(crewBankMovingTicks, func() {
		if busy() && branch.moving != "" {
			game.SendStatementDialogue(p, branch.moving, false)
		}
	})
	s.crewCountdown(crewBankMovedTicks, func() {
		fitted, kept = s.crewMoveToBank(p, boat)
		s.fade(p, false, crewBankFadeCycles, false)
	})
	s.crewCountdown(crewBankDoneTicks, func() {
		sendVarbit(p, varbitBusy, 0)
		result := branch.full
		if fitted {
			result = branch.fitted
		}
		if kept > 0 {
			p.SendMessage(crewBankKeptInHold)
		}
		if !busy() {
			return
		}
		if result != "" {
			s.crewBankSay(p, npcID, crew, result, true)
		} else {
			sendInterfaceRemoval(p)
		}
	})
}

// crewBankConfirm asks the move confirmation
// (BankCargo.Crew.js:165-169).
func (s *shared) crewBankConfirm(p *game.Player, npcID int, crew *CrewRow, boat *game.OwnedBoat) {
	s.api.SendMultiChatboxPrompt(p, s.crewYesBranchOf(p, crew).prompt,
		"Yes.", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
			s.crewBankBoat(player, npcID, crew, boat)
		}),
		"No.", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {}))
}

// crewHasDeckhand reports a recruited crewmate with
// Deckhandiness 2 (a boat's keg of whirlpool surprise
// counts) (BankCargo.Crew.js:171-181).
func (s *shared) crewHasDeckhand(p *game.Player, boats []*game.OwnedBoat) bool {
	for _, crew := range s.crewRows() {
		row := s.crewByID(crew.ID)
		if !s.crewIsRecruited(p, row.ID) {
			continue
		}
		if len(boats) == 0 {
			if s.crewBaseStat(row, crewStatDeckhandiness) >= 2 {
				return true
			}
			continue
		}
		for _, boat := range boats {
			if s.crewStatOf(boat, row, crewStatDeckhandiness) >= 2 {
				return true
			}
		}
	}
	return false
}

// crewStartBanking banks from the dock: the boat docked
// here (or the one chosen when there are several), then
// the confirmation (BankCargo.Crew.js:183-206). checked:
// the transcript has already answered whether the hold is
// empty.
func (s *shared) crewStartBanking(p *game.Player, npc *game.NPC, crew *CrewRow, checked bool) {
	npcID := crewBankHeadOf(npc, crew)
	dock := s.dockNear(p, crewBankDockRange)
	var boats []*game.OwnedBoat
	if dock != nil {
		boats = s.crewBoatsAt(p, dock)
	}
	if !s.crewHasDeckhand(p, boats) {
		p.SendMessage(crewBankNoDeckhand)
		return
	}
	if len(boats) == 0 {
		s.crewBankNoBoat(p, npcID, crew)
		return
	}
	var loaded []*game.OwnedBoat
	for _, boat := range boats {
		if !crewHoldEmpty(boat) {
			loaded = append(loaded, boat)
		}
	}
	if len(loaded) == 0 {
		if checked {
			return
		}
		if lines := crewLinesUnder(s.crewPortSteps(p, crew), crewBankEmptyPattern); len(lines) > 0 {
			s.crewBankSay(p, npcID, crew, lines[0], true)
		}
		return
	}
	if len(boats) == 1 {
		s.crewBankConfirm(p, npcID, crew, boats[0])
		return
	}
	s.openBoatSelection(p, selectionBankCargo, dock, func(slot int) {
		for _, boat := range boats {
			if boat.Slot == slot {
				s.crewBankConfirm(p, npcID, crew, boat)
			}
		}
	}, nil)
}

// crewOnDock is the crewmate a dock NPC id belongs to
// (BankCargo.Crew.js:208-211).
func (s *shared) crewOnDock(npcID int) *CrewRow {
	crew, at := s.crewByNPC(npcID)
	if at == "dock" {
		return crew
	}
	return nil
}

// crewBankCargoAction runs the transcript's "Move Cargo to
// Bank" interface a tick later (BankCargo.Crew.js:213-221).
func (s *shared) crewBankCargoAction(event *game.NpcDialogueActionEvent) {
	crew := s.crewOnDock(event.NPCID)
	if crew == nil || event.Action != "open_interface" || event.Target != crewMoveCargoTarget {
		return
	}
	event.Handled = true
	event.End = true
	p, npc := event.Player, event.NPC
	s.crewCountdown(1, func() { s.crewStartBanking(p, npc, crew, true) })
}

// crewBankCargoCondition answers the cargo-hold conditions
// over the boats docked here (BankCargo.Crew.js:223-231).
func (s *shared) crewBankCargoCondition(p *game.Player, npcID int, text string) *bool {
	if s.crewOnDock(npcID) == nil {
		return nil
	}
	condition := strings.ToLower(text)
	dock := s.dockNear(p, crewBankDockRange)
	empty := true
	if dock != nil {
		for _, boat := range s.crewBoatsAt(p, dock) {
			if !crewHoldEmpty(boat) {
				empty = false
			}
		}
	}
	if crewBankEmptyPattern.MatchString(condition) {
		return &empty
	}
	if crewBankItemsPattern.MatchString(condition) {
		value := !empty
		return &value
	}
	return nil
}

// crewBankCargo is the Bank-cargo option: straight to
// banking (BankCargo.Crew.js:233-238).
func (s *shared) crewBankCargo(event *plugins.NpcInteractionEvent) bool {
	crew := s.crewOnDock(event.NpcID)
	if crew == nil {
		return false
	}
	s.crewStartBanking(event.Player, event.NPC, crew, false)
	return true
}

// registerCrewBankCargo wires BankCargo.Crew.js. Upstream
// registers Bank-cargo on the crewmates' names; the handler
// resolves the dock crewmate from the NPC id, so the
// generic surface carries it identically.
func (s *shared) registerCrewBankCargo() {
	s.api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Bank-cargo": s.crewBankCargo,
	})
}

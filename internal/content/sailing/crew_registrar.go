package sailing

// The Crew Registrar and crew management (interface 938),
// as live (crew/Registrar.Crew.js): Manage-crew, or "Can I
// manage my crew?" in the registrar's transcript, opens the
// interface; its client scripts draw the crew and recruits
// from the crew varbits and table 173, so the server sends
// only varbits. A crew list click selects a slot (18311,
// from 0), a recruits list click a crewmate (18310, from
// 1); Assign puts that crewmate in that slot and Clear
// empties it (its job too).

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Registrar.Crew.js:21-23.
const (
	crewRegistrarPage       = "Crew Registrar"
	crewRegistrarNotRecruit = "You haven't recruited that crew member, so you can't add them to your current crew."
)

// The registrar's Talk-to forms (15244 resolves to them by
// the Pandemonium's progress; Registrar.Crew.js:22).
var crewRegistrarIDs = map[int]bool{15245: true, 15246: true}

// crewOpenManagement opens crew management
// (Registrar.Crew.js:25-36).
func (s *shared) crewOpenManagement(p *game.Player) {
	sendVarbit(p, varbitCrewSelectedCrew, 1)
	s.crewSendVarbits(p)
	sendClientScript(p, scriptCrewMainModalOpen, game.ClientScriptInt(-1), game.ClientScriptInt(-2))
	p.SetInterfaceId(crewRegistrarGroup)
	sendSubInterface(p, crewManagementMainModal, crewRegistrarGroup, 0)
	sendInterfaceFlags(p, (crewRegistrarGroup<<16)|crewRegistrarCrewListChild, 0, crewMaxSlots, ifEventOp1Crew)
	sendInterfaceFlags(p, (crewRegistrarGroup<<16)|crewRegistrarRecruitsChild, 0, crewRegistrarRecruits-1, ifEventOp1Crew)
	sendVarbit(p, varbitBusy, 1)
}

// crewManageCrew is the registrar's Manage-crew option
// (Registrar.Crew.js:38-40).
func (s *shared) crewManageCrew(event *plugins.NpcInteractionEvent) bool {
	s.crewOpenManagement(event.Player)
	return true
}

// crewRegistrarVariant picks the registrar's transcript
// variant (Registrar.Crew.js:42-45).
func (s *shared) crewRegistrarVariant(p *game.Player, npcID int) *plugins.NpcDialogueVariantChoice {
	if !crewRegistrarIDs[npcID] {
		return nil
	}
	variant := "before-completing-pandemonium"
	if s.crewPandemoniumDone(p) {
		variant = "standard-dialogue"
	}
	return plugins.DialogueVariantOnPage(crewRegistrarPage, variant)
}

var crewRegistrar40Pattern = regexp.MustCompile(`(?i)^(with|without) 40 sailing`)

// crewRegistrarCondition answers "With 40 Sailing:" /
// "Without 40 Sailing:" (Registrar.Crew.js:47-53).
func (s *shared) crewRegistrarCondition(p *game.Player, npcID int, text string) *bool {
	if !crewRegistrarIDs[npcID] {
		return nil
	}
	match := crewRegistrar40Pattern.FindStringSubmatch(text)
	if match == nil {
		return nil
	}
	has := sailingLevel(p) >= 40
	value := has
	if strings.ToLower(match[1]) != "with" {
		value = !has
	}
	return &value
}

// crewRegistrarAction runs the transcript's "Crew
// Management" interface step a tick later
// (Registrar.Crew.js:55-64).
func (s *shared) crewRegistrarAction(event *game.NpcDialogueActionEvent) {
	if !crewRegistrarIDs[event.NPCID] || event.Action != "open_interface" || event.Target != "Crew Management" {
		return
	}
	event.Handled = true
	event.End = true
	p := event.Player
	s.crewCountdown(1, func() { s.crewOpenManagement(p) })
}

// crewAssignSlot puts a crewmate in a slot
// (Registrar.Crew.js:66-82).
func (s *shared) crewAssignSlot(p *game.Player, slot, crewID int) {
	if !s.crewIsRecruited(p, crewID) {
		p.SendMessage(crewRegistrarNotRecruit)
		return
	}
	if slot < 0 || slot >= s.crewSlotLimit(p) {
		return
	}
	s.crewUpdate(p, true, func(saved *crewSaved) {
		if saved.slots[slot] == crewID {
			return
		}
		// A crewmate in another slot moves to this one.
		for previous, id := range saved.slots {
			if id == crewID {
				saved.slots[previous] = 0
				saved.positions[previous] = crewPositionIdle
			}
		}
		saved.slots[slot] = crewID
		saved.positions[slot] = crewPositionIdle
	})
	s.crewEmitChanged(p)
}

// crewClearSlot empties a slot (Registrar.Crew.js:84-91).
func (s *shared) crewClearSlot(p *game.Player, slot int) {
	if slot < 0 || slot >= crewMaxSlots {
		return
	}
	s.crewUpdate(p, true, func(saved *crewSaved) {
		saved.slots[slot] = 0
		saved.positions[slot] = crewPositionIdle
	})
	s.crewEmitChanged(p)
}

// crewClickManagement handles crew management clicks
// (Registrar.Crew.js:93-115).
func (s *shared) crewClickManagement(event *plugins.InterfaceActionClickEvent) {
	if event.GroupID != crewRegistrarGroup {
		return
	}
	p := event.Player
	if p.GetInterfaceId() != crewRegistrarGroup {
		return
	}
	event.Handled = true
	slot := -1
	if event.HasSlot {
		slot = event.Slot
	}
	switch event.ChildID {
	case crewRegistrarCrewListChild:
		if slot >= 0 && slot < crewMaxSlots {
			sendVarbit(p, varbitCrewSelectedSlot, slot)
		}
	case crewRegistrarRecruitsChild:
		if slot >= 0 && slot < crewRegistrarRecruits {
			sendVarbit(p, varbitCrewSelectedCrew, slot+1)
		}
	case crewRegistrarAssignChild:
		s.crewAssignSlot(p, getVarbit(p, varbitCrewSelectedSlot), getVarbit(p, varbitCrewSelectedCrew))
	case crewRegistrarClearChild:
		s.crewClearSlot(p, getVarbit(p, varbitCrewSelectedSlot))
	}
}

// crewManagementClosedBusy clears busy when crew
// management closes (Registrar.Crew.js:117-119). The
// deck's settle on the same close is Deck.Crew.js's
// handler in crew_deck.go.
func (s *shared) crewManagementClosedBusy(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok {
		return
	}
	if event.InterfaceID == crewRegistrarGroup {
		sendVarbit(event.Player, varbitBusy, 0)
	}
}

// registerCrewRegistrar wires Registrar.Crew.js.
func (s *shared) registerCrewRegistrar() {
	s.api.OnNpcInteraction("Crew Registrar", map[string]plugins.NpcInteractionHandler{
		"Manage-crew": s.crewManageCrew,
	})
	s.api.OnInterfaceActionClick(s.crewClickManagement)
	s.api.OnCustomEvent(game.InterfaceClosedEventName, s.crewManagementClosedBusy)
}

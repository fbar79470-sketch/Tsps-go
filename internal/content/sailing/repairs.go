// Shipwright Seb's repairs (shipwrightrepairs/
// Repair.ShipwrightRepairs.js): at the shipyard, the boat
// being customised is repaired for 50 coins per missing
// hitpoint, from the inventory or the bank. The quote
// comes from Seb's own conversation, projected with the
// fee. Slice G's BoatHp owns the heal at sea; the shipyard
// heal here mirrors it (damage down, HP varbits sent).
package sailing

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	sebName           = "Shipwright Seb"
	sebPage           = "Shipwright Seb"
	repairQuestion    = "Could you help me repair my boat?"
	repairBegin       = "sailing-seb-repair-begin"
	repairCommit      = "sailing-seb-repair-commit"
	repairDecline     = "sailing-seb-repair-decline"
	repairCostPerHP   = 50
	attrRepairWarning = "sailing:repair-warning-dismissed"
	repairWarningVB   = "boat_repair_cost_warning_dismissed"
	sebGameval        = "sailing_shipyard_manager_vis"

	bringBoatText    = "Bring a boat to the shipyard before asking for repairs."
	staleQuoteText   = "That repair quote is no longer valid. Ask me for a new quote."
	paymentFailedTxt = "Your payment could not be completed. Ask me for a new quote."
)

// repairQuote is one repair quote: the boat's damage and
// fee when asked, stamped into the projected confirmation
// (its action steps' ID), so a stale confirmation can't
// charge a later quote.
type repairQuote struct {
	damage  int
	fee     int
	boat    *game.OwnedBoat
	npc     *game.NPC
	session int
	cancel  func() bool
}

var repairQuotes = map[*game.Player]*repairQuote{}
var repairSession int
var repairAuthorising = map[*game.Player]bool{}

// repairWarningVarbit resolves the cost-warning varbit.
func (s *shared) repairWarningVarbit() int {
	if s.tables == nil || s.tables.defs == nil {
		return -1
	}
	if id, ok, err := s.tables.defs.GetVarbitId(repairWarningVB); err == nil && ok {
		return id
	}
	return -1
}

// sebNPCID resolves Shipwright Seb's npc id.
func (s *shared) sebNPCID() int {
	if s.tables == nil || s.tables.defs == nil {
		return -1
	}
	if id, ok, err := s.tables.defs.GetNpcId(sebGameval); err == nil && ok {
		return id
	}
	return -1
}

// repairDismissed reports whether the repair cost warning
// is turned off.
func repairDismissed(p *game.Player) bool {
	switch value := p.GetAttribute(attrRepairWarning).(type) {
	case bool:
		return value
	case float64:
		return value != 0
	case int:
		return value != 0
	case int64:
		return value != 0
	}
	return false
}

// syncRepairPreference sends the warning varbit from the
// attribute (Repair.ShipwrightRepairs.js syncPreference).
func (s *shared) syncRepairPreference(p *game.Player) {
	if id := s.repairWarningVarbit(); id >= 0 {
		value := 0
		if repairDismissed(p) {
			value = 1
		}
		sendVarbit(p, id, value)
	}
}

// repairEligible reports whether the visited boat can be
// quoted for repairs (Repair.ShipwrightRepairs.js:53-64).
func (s *shared) repairEligible(p *game.Player, npc *game.NPC, boat *game.OwnedBoat) bool {
	if boat == nil || s.tables == nil {
		return false
	}
	if !present(p) || p.Skills() == nil || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 ||
		playerBusy(p) || npc == nil || !npc.IsRegistered() ||
		!p.Location().IsWithinDistance(npc.Location(), 5) {
		return false
	}
	if s.visitedBoat(p) != boat {
		return false
	}
	if boat.Location.Kind != game.BoatLocationDocked {
		return false
	}
	if boat.Damage != math.Trunc(boat.Damage) || boat.Damage < 0 {
		return false
	}
	return boat.Damage < float64(s.tables.boatStats(boat).Hitpoints)
}

// repairTalk is Seb's Talk-to: his conversation with the
// repair question answered by the quote
// (Repair.ShipwrightRepairs.js:67-78).
func (s *shared) repairTalk(event *plugins.NpcInteractionEvent) bool {
	request := &game.StartNamedRequest{
		Player:         event.Player,
		NPC:            event.NPC,
		NPCID:          s.sebNPCID(),
		HasNPCID:       true,
		DefinitionName: sebName,
		VariantPage:    sebPage,
		HasVariant:     true,
		Exact:          true,
		Select:         projectRepairTalk,
	}
	s.emitEvent("npc-dialogue:start", request)
	return request.Handled
}

// projectRepairTalk rewrites the repair question's branch
// to the quote's begin action (top-level choice steps
// only) (Repair.ShipwrightRepairs.js:81-91).
func projectRepairTalk(steps []definition.DialogueStep) []definition.DialogueStep {
	out := make([]definition.DialogueStep, len(steps))
	copy(out, steps)
	for i := range out {
		if out[i].Type != "choice" {
			continue
		}
		options := make([]definition.DialogueOptionStep, len(out[i].Options))
		copy(options, out[i].Options)
		for j := range options {
			if options[j].Text == repairQuestion {
				options[j].Steps = []definition.DialogueStep{{Type: "action", Action: repairBegin}}
			}
		}
		out[i].Options = options
	}
	return out
}

// repairBeginAction quotes the repair and projects Seb's
// confirmation (Repair.ShipwrightRepairs.js:94-108).
func (s *shared) repairBeginAction(event *game.NpcDialogueActionEvent) {
	p := event.Player
	delete(repairQuotes, p)
	boat := s.visitedBoat(p)
	if !s.repairEligible(p, event.NPC, boat) {
		game.SendStatementDialogue(p, bringBoatText, true)
		event.Handled = true
		event.End = true
		return
	}
	damage := int(boat.Damage)
	repairSession++
	quote := &repairQuote{damage: damage, fee: damage * repairCostPerHP, boat: boat, npc: event.NPC, session: repairSession}
	if damage > 0 {
		repairQuotes[p] = quote
	}
	request := &game.StartNamedRequest{
		Player:         p,
		NPC:            event.NPC,
		NPCID:          s.sebNPCID(),
		HasNPCID:       true,
		DefinitionName: sebName,
		VariantPage:    sebPage,
		HasVariant:     true,
		Exact:          true,
		Select: func(steps []definition.DialogueStep) []definition.DialogueStep {
			return s.repairQuoteSteps(p, quote, steps)
		},
	}
	s.emitEvent("npc-dialogue:start", request)
	quote.cancel = request.Cancel
	event.Handled = true
	event.End = true
}

// repairQuoteSteps projects the transcript's repair branch
// into the quote's confirmation
// (Repair.ShipwrightRepairs.js:111-142). A transcript
// without the branch projects nothing (TS throws).
func (s *shared) repairQuoteSteps(p *game.Player, quote *repairQuote, steps []definition.DialogueStep) []definition.DialogueStep {
	branch, choice, ok := repairBranch(steps)
	if !ok {
		return nil
	}
	if quote.damage == 0 {
		for _, step := range branch {
			if step.Type == "condition" {
				return step.Steps
			}
		}
		return nil
	}
	fee := groupThousands(quote.fee)
	completion := append([]definition.DialogueStep(nil), choice.Options[0].Steps...)
	projected := *choice
	projected.Prompt = strings.ReplaceAll(choice.Prompt, "[..]", fee)
	projected.Options = make([]definition.DialogueOptionStep, len(choice.Options))
	for i, option := range choice.Options {
		projected.Options[i] = option
		if i <= 1 {
			remember := 0
			if i == 1 {
				remember = 1
			}
			projected.Options[i].Steps = append([]definition.DialogueStep{{
				Type:   "action",
				Action: repairCommit,
				ID:     fmt.Sprintf("repair:%d:%d", quote.session, remember),
			}}, completion...)
		} else {
			projected.Options[i].Steps = append([]definition.DialogueStep{{
				Type:   "action",
				Action: repairDecline,
				ID:     fmt.Sprintf("repair:%d:0", quote.session),
			}}, option.Steps...)
		}
	}
	if repairDismissed(p) {
		return completion
	}
	var out []definition.DialogueStep
	for _, step := range branch {
		if step.Type == "condition" {
			continue
		}
		if step.Type == "choice" {
			out = append(out, projected)
			continue
		}
		if step.HasNPC {
			step.NPCText = strings.ReplaceAll(step.NPCText, "[..]", fee)
		}
		out = append(out, step)
	}
	return out
}

// repairBranch finds the repair question's branch and its
// choice step (Repair.ShipwrightRepairs.js:112-119).
func repairBranch(steps []definition.DialogueStep) ([]definition.DialogueStep, *definition.DialogueStep, bool) {
	for _, step := range steps {
		for _, option := range step.Options {
			if option.Text != repairQuestion {
				continue
			}
			for i := range option.Steps {
				if option.Steps[i].Type == "choice" {
					choice := option.Steps[i]
					return option.Steps, &choice, true
				}
			}
			return nil, nil, false
		}
	}
	return nil, nil, false
}

// repairStamp reads a repair action step's session and
// remember flag.
func repairStamp(stepID string) (session int, remember bool, ok bool) {
	rest, found := strings.CutPrefix(stepID, "repair:")
	if !found {
		return 0, false, false
	}
	parts := strings.Split(rest, ":")
	if len(parts) != 2 {
		return 0, false, false
	}
	session, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, false, false
	}
	return session, parts[1] == "1", true
}

// validRepairQuote reports whether a quote can still be
// charged (Repair.ShipwrightRepairs.js:145-152).
func (s *shared) validRepairQuote(p *game.Player, npc *game.NPC, quote *repairQuote) bool {
	return quote != nil && repairQuotes[p] == quote &&
		s.repairEligible(p, npc, quote.boat) && int(quote.boat.Damage) == quote.damage
}

// repairCommitAction charges the quote and repairs the
// boat (Repair.ShipwrightRepairs.js:155-183).
func (s *shared) repairCommitAction(event *game.NpcDialogueActionEvent) {
	p := event.Player
	event.Handled = true
	session, remember, stamped := repairStamp(event.StepID)
	quote := repairQuotes[p]
	if !stamped || quote == nil || event.NPC != quoteNPC(quote, event) || session != quote.session {
		game.SendStatementDialogue(p, staleQuoteText, true)
		event.End = true
		return
	}
	if !s.validRepairQuote(p, event.NPC, quote) {
		delete(repairQuotes, p)
		game.SendStatementDialogue(p, staleQuoteText, true)
		event.End = true
		return
	}
	s.finishRepair(p, event, quote, remember, false)
}

// quoteNPC returns the quote's NPC for the identity check
// (the event's NPC when the quote carries none).
func quoteNPC(quote *repairQuote, event *game.NpcDialogueActionEvent) *game.NPC {
	if quote == nil || quote.npc == nil {
		return event.NPC
	}
	return quote.npc
}

// finishRepair pays the fee and heals the boat. Resumed
// means the Bank PIN asked first and the completion steps
// replay after (Repair.ShipwrightRepairs.js:155-183).
func (s *shared) finishRepair(p *game.Player, event *game.NpcDialogueActionEvent, quote *repairQuote, remember, resumed bool) {
	inventory := p.Inventory()
	if inventory == nil || inventory.GetAmount(coinsItemID) < quote.fee {
		// The bank pays only with the PIN's leave.
		repairAuthorising[p] = true
		locked := s.bankPinLocked(p, "repair-boat", func() {
			delete(repairAuthorising, p)
			if s.validRepairQuote(p, event.NPC, quote) {
				s.finishRepair(p, event, quote, remember, true)
			}
		})
		if locked {
			// The PIN dialogue replaces this one; the quote
			// stands for the resume.
			if quote.cancel != nil {
				quote.cancel()
			}
			if p.GetDialogueManager().IsActive() {
				p.GetDialogueManager().Reset()
			}
			return
		}
		delete(repairAuthorising, p)
		bank := p.Bank(game.BankGetTabForItem(p, coinsItemID))
		if bank == nil || bank.GetAmount(coinsItemID) < quote.fee {
			delete(repairQuotes, p)
			game.SendStatementDialogue(p, fmt.Sprintf(
				"You need %s coins in your inventory or bank to repair this boat.", groupThousands(quote.fee)), true)
			event.End = true
			return
		}
	}
	delete(repairQuotes, p)
	funds, ok := s.takeRepairFee(p, quote.fee)
	if !ok {
		game.SendStatementDialogue(p, paymentFailedTxt, true)
		event.End = true
		return
	}
	boat := quote.boat
	boat.Damage -= float64(quote.damage)
	maxHP := s.tables.boatStats(boat).Hitpoints
	boat.Hitpoints = float64(maxInt(0, maxHP-int(boat.Damage)))
	sendVarbit(p, varbitSidepanelBoatHP, int(boat.Hitpoints))
	sendVarbit(p, storedHP+boat.Slot, int(boat.Hitpoints))
	if remember {
		p.SetAttribute(attrRepairWarning, true)
		s.syncRepairPreference(p)
	}
	s.refreshShownBoat(p)
	if funds != nil {
		funds.RefreshItems()
	}
	if resumed {
		// The PIN dialogue took the transcript's place;
		// replay the completion.
		request := &game.StartNamedRequest{
			Player:         p,
			NPC:            event.NPC,
			NPCID:          s.sebNPCID(),
			HasNPCID:       true,
			DefinitionName: sebName,
			VariantPage:    sebPage,
			HasVariant:     true,
			Exact:          true,
			Select: func(steps []definition.DialogueStep) []definition.DialogueStep {
				_, choice, ok := repairBranch(steps)
				if !ok {
					return nil
				}
				return append([]definition.DialogueStep(nil), choice.Options[0].Steps...)
			},
		}
		s.emitEvent("npc-dialogue:start", request)
	}
}

// coinContainer is the container surface the fee taking
// needs (the inventory and a bank tab both carry it).
type coinContainer interface {
	GetAmount(itemID int) int
	Items() []game.Item
	DeleteAtSlot(slot, amount int, refresh bool)
	RefreshItems()
}

// takeRepairFee takes the fee across the actual coin
// stacks (inventory, then the bank tab), deleting per slot
// without refreshing until the caller does
// (Repair.ShipwrightRepairs.js takeFee). It returns the
// container to refresh.
func (s *shared) takeRepairFee(p *game.Player, fee int) (coinContainer, bool) {
	inventory := p.Inventory()
	if inventory != nil && inventory.GetAmount(coinsItemID) >= fee {
		if takeCoins(inventory, fee) {
			return inventory, true
		}
		return nil, false
	}
	bank := p.Bank(game.BankGetTabForItem(p, coinsItemID))
	if bank != nil && bank.GetAmount(coinsItemID) >= fee && takeCoins(bank, fee) {
		return bank, true
	}
	return nil, false
}

// takeCoins deletes an amount of coins across a
// container's coin stacks, slot by slot.
func takeCoins(container coinContainer, fee int) bool {
	remaining := fee
	items := container.Items()
	for slot, item := range items {
		if remaining <= 0 {
			break
		}
		if item.ID() != coinsItemID || item.Amount() <= 0 {
			continue
		}
		take := item.Amount()
		if take > remaining {
			take = remaining
		}
		container.DeleteAtSlot(slot, take, false)
		remaining -= take
	}
	return remaining == 0
}

// repairDeclineAction drops the quote
// (Repair.ShipwrightRepairs.js:186-189).
func (s *shared) repairDeclineAction(event *game.NpcDialogueActionEvent) {
	event.Handled = true
	session, _, stamped := repairStamp(event.StepID)
	quote := repairQuotes[event.Player]
	if !stamped || quote == nil || event.NPC != quoteNPC(quote, event) || session != quote.session {
		game.SendStatementDialogue(event.Player, staleQuoteText, true)
		event.End = true
		return
	}
	delete(repairQuotes, event.Player)
}

// repairDialogueAction routes Seb's repair actions.
func (s *shared) repairDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.DefinitionName != sebPage {
		return
	}
	switch event.Action {
	case repairBegin:
		s.repairBeginAction(event)
	case repairCommit:
		s.repairCommitAction(event)
	case repairDecline:
		s.repairDeclineAction(event)
	}
}

// cancelRepair drops a quote and cancels its playback.
func cancelRepair(p *game.Player) {
	quote := repairQuotes[p]
	if quote == nil {
		return
	}
	delete(repairQuotes, p)
	if quote.cancel != nil {
		quote.cancel()
	}
}

// registerRepairs wires Seb's repairs
// (Repair.ShipwrightRepairs.js register).
func (s *shared) registerRepairs() {
	s.api.PersistAttribute(attrRepairWarning, false)
	s.api.OnNpcInteraction(sebName, map[string]plugins.NpcInteractionHandler{
		"Repair-boat": func(event *plugins.NpcInteractionEvent) bool {
			s.repairBeginAction(&game.NpcDialogueActionEvent{Player: event.Player, NPC: event.NPC})
			return true
		},
		"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
			return s.repairTalk(event)
		},
	})
	s.api.OnCustomEvent("npc-dialogue:action", s.repairDialogueAction)
	s.api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			s.syncRepairPreference(event.Player)
		}
	})
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			cancelRepair(event.Player)
			delete(repairAuthorising, event.Player)
		}
	})
	s.api.OnCustomEvent(game.InterfaceChangedEventName, func(payload any) {
		event, ok := payload.(game.InterfaceChangedEvent)
		if !ok || event.Player == nil || event.InterfaceID < 0 {
			return
		}
		if _, quoted := repairQuotes[event.Player]; quoted && !repairAuthorising[event.Player] {
			cancelRepair(event.Player)
		}
	})
}

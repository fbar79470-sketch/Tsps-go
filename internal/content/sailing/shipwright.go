// The shipwrights (Shipwright.Sailing.js): buying boats
// (shipwright_shop.go), recovering them, and the dialogue
// targets their conversations offer. The recovery costs a
// fee by the boat's damage and a port wizard brings it
// back; a boat recovered with cargo aboard loses it.
package sailing

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	coinsItemID        = 995
	juniorJimHead      = 14972
	animWizardIn       = 715
	animWizardCast     = 725
	animWizardOut      = 714
	graphicWizardIn    = 1299
	graphicWizardCast  = 3546
	graphicWizardOut   = 111
	soundWizardIn      = 201
	soundWizardCast    = 10900
	soundWizardOut     = 200
	wizardCastDelay    = 10
	wizardPlayerDelay  = 35
	wizardOutAnimDelay = 18
	wizardOutDelay     = 19
	wizardSayTicks     = 2
	wizardCastTicks    = 3
	wizardDoneTicks    = 5
	wizardLeaveTicks   = 6
	wizardGoneTicks    = 9

	varbitRecoveryCostWarning = 18139
	attrRecoveryCostDismissed = "sailing:recovery-cost-warning-dismissed"

	lostCargoText = "the port wizard won't have been able to recover any fish, salvage, crates or bounty parts from your cargo hold."
)

// portWizards are the port wizards who bring a recovered
// boat back (Shipwright.Sailing.js:28).
var portWizards = []int{15378, 15379, 15380}

// wizardLines are what the wizard says as he arrives
// (Shipwright.Sailing.js:41-45).
var wizardLines = []string{
	"Another recovery? This won't take long...",
	"Need a recovery? One moment please...",
	"Recovery is it? Right, give me a moment...",
}

// shipwrightLines are a shipwright's recovery lines; the
// Junior Jim set is Jim's own (Shipwright.Sailing.js:54-65).
type shipwrightLines struct {
	warning string
	keep    string
	lost    func(where, cause string) string
}

var ordinaryLines = shipwrightLines{
	warning: "Ah, it seems there's something in the cargo hold of that boat. If the port wizard recovers the boat, any fish, salvage, crates or bounty parts will be lost.",
	keep:    "Understandable. Come back at any time.",
	lost: func(where, cause string) string {
		because := "it was lost at sea"
		if cause == "capsized" {
			because = "it had capsized"
		}
		return fmt.Sprintf("All done! The boat is now docked here at %s. However, I'm afraid that because %s, %s", where, because, lostCargoText)
	},
}

var juniorJimLines = shipwrightLines{
	warning: "It seems there's something in the cargo hold of that boat, mate. If the port wizard recovers the boat, any fish, salvage, crates or bounty parts will be lost.",
	keep:    "No worries, mate. Come back at any time.",
	lost: func(where, cause string) string {
		because := "was lost at sea"
		if cause == "capsized" {
			because = "had capsized"
		}
		return fmt.Sprintf("All done! The boat is now docked here at %s, but there's bad news, mate. Because the boat %s, %s", where, because, lostCargoText)
	},
}

// dockTheName is a dock's name with a leading "The "
// lowered (BoatShop.Sailing.js MESSAGE.delivered,
// Shipwright.Sailing.js closing).
func dockTheName(dock *PortRow) string {
	if strings.HasPrefix(dock.Name, "The ") {
		return "the " + strings.TrimPrefix(dock.Name, "The ")
	}
	return dock.Name
}

// dockWhere is the recovery dialogue's dock name.
func dockWhere(dock *PortRow) string {
	return dockTheName(dock)
}

// linesFor returns a shipwright's line set by name.
func linesFor(name string) shipwrightLines {
	if name == "Junior Jim" {
		return juniorJimLines
	}
	return ordinaryLines
}

// npcLines pages an NPC's lines into dialogue entries
// (SailingContent.Sailing.js npcLines).
func npcLines(npcID int, speaker string, lines []string) []game.Dialogue {
	var out []game.Dialogue
	for _, line := range lines {
		for _, page := range game.CharacterPages(line) {
			out = append(out, game.NewNpcDialogue(len(out), npcID, page).WithSpeakerName(speaker))
		}
	}
	return out
}

// playerLines pages the player's lines (playerLines).
func playerLines(lines []string) []game.Dialogue {
	var out []game.Dialogue
	for _, line := range lines {
		for _, page := range game.CharacterPages(line) {
			out = append(out, game.NewPlayerDialogue(len(out), page))
		}
	}
	return out
}

// chainOf builds a dialogue chain from entries.
func chainOf(entries []game.Dialogue) *game.DialogueChainBuilder {
	builder := game.NewDialogueChainBuilder()
	for _, entry := range entries {
		builder.Add(entry)
	}
	return builder
}

// recoverContext is one recovery in progress: the
// shipwright and dock it runs at.
type recoverContext struct {
	npc   *game.NPC
	head  int
	name  string
	dock  *PortRow
	lines shipwrightLines
}

// pay takes a fee from the player's bank first, then
// their inventory (Shipwright.Sailing.js pay).
func pay(p *game.Player, fee int, service string) bool {
	if fee <= 0 {
		return true
	}
	bank := p.Bank(game.BankGetTabForItem(p, coinsItemID))
	if bank != nil && bank.GetAmount(coinsItemID) >= fee {
		bank.Delete(coinsItemID, fee)
		p.SendMessage("Payment has been taken from your bank.")
		return true
	}
	inventory := p.Inventory()
	if inventory != nil && inventory.GetAmount(coinsItemID) >= fee {
		inventory.Delete(coinsItemID, fee)
		return true
	}
	p.SendMessage(fmt.Sprintf("You need %d coins to %s.", fee, service))
	return false
}

// recoverBoat is a shipwright's Recover-boat: choose the
// boat, then recover it here (Shipwright.Sailing.js:95-112).
func (s *shared) recoverBoat(p *game.Player, npc *game.NPC, name string) bool {
	dock := s.dockForShipwright(name)
	if dock == nil {
		return false
	}
	if s.bankPinLocked(p, "boat-recovery", func() { s.recoverBoat(p, npc, name) }) {
		return true
	}
	head := 0
	if npc != nil {
		head = npc.ID
	}
	if name == "Junior Jim" {
		head = juniorJimHead
	}
	ctx := recoverContext{npc: npc, head: head, name: name, dock: dock, lines: linesFor(name)}
	s.openBoatSelection(p, selectionRecover, dock, func(slot int) {
		s.recoverSlot(p, ctx, slot)
	}, nil)
	return true
}

// recoverSlot recovers the boat in slot at the shipwright's
// dock, asking first when cargo would be lost or the cost
// warning is still on (Shipwright.Sailing.js:115-136).
func (s *shared) recoverSlot(p *game.Player, ctx recoverContext, slot int) {
	core := s.sailingCore()
	if core == nil {
		return
	}
	if refusal := core.RecoverRefusal(p, slot, ctx.dock.ID); refusal != "" {
		p.SendMessage(refusal)
		return
	}
	// The choice was made in the selection, a tick ago:
	// check the boat can still be recovered before asking
	// for the fee.
	s.later(p, 1, func() {
		if !present(p) {
			return
		}
		if refusal := core.RecoverRefusal(p, slot, ctx.dock.ID); refusal != "" {
			p.SendMessage(refusal)
			return
		}
		boat := ownedBoatAt(p, slot)
		if boat == nil || s.tables == nil {
			return
		}
		fee := s.tables.recoveryFee(boat)
		if boatHasCargo(boat) {
			s.warnCargo(p, ctx, slot, fee)
			return
		}
		if !s.recoveryCostDismissed(p) {
			s.confirmCost(p, ctx, slot, fee)
			return
		}
		s.recoverNow(p, ctx, slot)
	})
}

// boatHasCargo reports whether anything is in the boat's
// hold (Shipwright.Sailing.js recoverSlot).
func boatHasCargo(boat *game.OwnedBoat) bool {
	for _, slot := range boat.Cargo {
		if slot != nil && slot.Amount > 0 {
			return true
		}
	}
	return false
}

// recoveryCostDismissed reports whether the player turned
// the recovery cost warning off (the persistent attribute
// round-trips as a JSON number or bool).
func (s *shared) recoveryCostDismissed(p *game.Player) bool {
	switch value := p.GetAttribute(attrRecoveryCostDismissed).(type) {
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

// warnCargo asks before recovering a boat with cargo
// aboard (Shipwright.Sailing.js:221-239).
func (s *shared) warnCargo(p *game.Player, ctx recoverContext, slot, fee int) {
	entries := npcLines(ctx.head, ctx.name, []string{ctx.lines.warning})
	title := fmt.Sprintf("Recover your boat for %s coins? Some cargo will be lost.", groupThousands(fee))
	menu := game.NewOptionDialogue(len(entries), dialogueOptionActionFunc(func(option game.DialogueOption) {
		// The resume delivers the option's 1-based position.
		if option == 1 {
			s.recoverNext(p, ctx, slot)
			return
		}
		keep := append(playerLines([]string{"I won't bother then. I'd like to keep my cargo."}),
			npcLines(ctx.head, ctx.name, []string{ctx.lines.keep})...)
		keep = append(keep, game.NewEndDialogue(len(keep)))
		p.GetDialogueManager().StartDialogues(chainOf(keep))
	}), "Yes, recover it without cargo.", "No, I'd like to keep my cargo.")
	menu.SetTitle(title)
	entries = append(entries, menu)
	p.GetDialogueManager().StartDialogues(chainOf(entries))
}

// confirmCost asks before charging the recovery fee
// (Shipwright.Sailing.js:242-259).
func (s *shared) confirmCost(p *game.Player, ctx recoverContext, slot, fee int) {
	yes := fmt.Sprintf("Yes, pay %s coins.", groupThousands(fee))
	menu := game.NewOptionDialogue(0, dialogueOptionActionFunc(func(option game.DialogueOption) {
		if option == 2 {
			p.SetAttribute(attrRecoveryCostDismissed, 1)
			sendVarbit(p, varbitRecoveryCostWarning, 1)
		}
		if option == 1 || option == 2 {
			s.recoverNext(p, ctx, slot)
			return
		}
		s.closeRecoverMenu(p)
	}), yes, yes[:len(yes)-1]+" and don't ask again.", "No, don't pay.")
	menu.SetTitle(fmt.Sprintf("Recover your boat for %s coins?", groupThousands(fee)))
	p.GetDialogueManager().StartDialogues(chainOf([]game.Dialogue{menu}))
}

// recoverNext closes the menu and recovers a tick later
// (Shipwright.Sailing.js:202-208).
func (s *shared) recoverNext(p *game.Player, ctx recoverContext, slot int) {
	s.closeRecoverMenu(p)
	s.later(p, 1, func() {
		if present(p) {
			s.recoverNow(p, ctx, slot)
		}
	})
}

// closeRecoverMenu closes a recovery question's menu so
// the recovery can run a tick later
// (Shipwright.Sailing.js:178-182).
func (s *shared) closeRecoverMenu(p *game.Player) {
	closeChatboxFor(p, p)
	p.GetDialogueManager().Reset()
}

// recoverNow charges the fee and recovers the boat; the
// wizard brings it back (Shipwright.Sailing.js:185-196).
func (s *shared) recoverNow(p *game.Player, ctx recoverContext, slot int) {
	core := s.sailingCore()
	if core == nil {
		return
	}
	if refusal := core.RecoverRefusal(p, slot, ctx.dock.ID); refusal != "" {
		p.SendMessage(refusal)
		return
	}
	boat := ownedBoatAt(p, slot)
	if boat == nil || s.tables == nil {
		return
	}
	if !pay(p, s.tables.recoveryFee(boat), "recover that boat") {
		return
	}
	// Where the boat is recovered from, for the shipwright's
	// parting line: only a sunk boat reads as lost.
	cause := "docked"
	if boat.Location.Kind == game.BoatLocationSunk {
		cause = "lost"
		if s.tables.isCapsized(boat) {
			cause = "capsized"
		}
	}
	if refusal := core.Recover(p, slot, ctx.dock.ID); refusal != "" {
		p.SendMessage(refusal)
		return
	}
	s.dropLostOnRecovery(boat)
	s.sendBoatVarbits(p)
	s.castRecovery(p, ctx, cause)
}

// castRecovery plays the port wizard bringing the boat
// back (Shipwright.Sailing.js:134-168). The wizard's steps
// run even if the player logs out, as upstream keys them
// to the wizard.
func (s *shared) castRecovery(p *game.Player, ctx recoverContext, cause string) {
	wizardID := portWizards[int(mathRandFloat64()*float64(len(portWizards)))%len(portWizards)]
	line := wizardLines[int(mathRandFloat64()*float64(len(wizardLines)))%len(wizardLines)]
	spot := s.tileBeside(p.Location(), nil, false)
	wizard := s.api.SpawnNpc(wizardID, spot, nil)
	if wizard == nil {
		return
	}
	at := p.Location()
	wizard.SetPositionToFace(&at)
	wizard.PerformAnimation(animWizardIn, 0)
	wizard.PerformGraphic(graphicWizardIn, 0, 0)
	playSound(p, soundWizardIn, 0)
	s.scheduleWizard(wizardSayTicks, func() {
		if wizard.IsRegistered() {
			wizard.ForceChat(line)
		}
	})
	s.scheduleWizard(wizardCastTicks, func() {
		if wizard.IsRegistered() {
			wizard.PerformAnimation(animWizardCast, wizardCastDelay)
			wizard.PerformGraphic(graphicWizardCast, 0, wizardCastDelay)
		}
		if present(p) {
			playSound(p, soundWizardCast, wizardPlayerDelay)
		}
	})
	s.scheduleWizard(wizardDoneTicks, func() {
		if present(p) && !p.GetDialogueManager().IsActive() {
			s.recoveredLines(p, ctx, cause)
		}
	})
	s.scheduleWizard(wizardLeaveTicks, func() {
		if wizard.IsRegistered() {
			wizard.PerformAnimation(animWizardOut, wizardOutAnimDelay)
			wizard.PerformGraphic(graphicWizardOut, 0, wizardOutDelay)
		}
		if present(p) {
			playSound(p, soundWizardOut, wizardOutAnimDelay)
		}
	})
	s.scheduleWizard(wizardGoneTicks, func() {
		if wizard.IsRegistered() && s.removeNPC != nil {
			s.removeNPC(wizard)
		}
	})
}

// scheduleWizard runs a wizard step after ticks, keyed to
// nothing (the wizard's own task in TS).
func (s *shared) scheduleWizard(ticks int, action func()) {
	manager := s.taskManager()
	if manager == nil {
		return
	}
	manager.Schedule(game.NewTask(ticks, func(cycle int64) bool {
		action()
		return true
	}))
}

// recoveredLines is the shipwright's closing dialogue
// after the wizard's cast (Shipwright.Sailing.js:120-131).
func (s *shared) recoveredLines(p *game.Player, ctx recoverContext, cause string) {
	where := dockWhere(ctx.dock)
	var entries []game.Dialogue
	if cause == "docked" {
		entries = append(npcLines(ctx.head, ctx.name,
			[]string{fmt.Sprintf("All done! The boat is now docked here at %s.", where)}),
			playerLines([]string{"Thanks!"})...)
	} else {
		entries = append(npcLines(ctx.head, ctx.name, []string{ctx.lines.lost(where, cause)}),
			playerLines([]string{"Ah, I see. Thanks anyway."})...)
	}
	entries = append(entries, game.NewEndDialogue(len(entries)))
	p.GetDialogueManager().StartDialogues(chainOf(entries))
}

// stillWith reports whether a dialogue target's service
// can open: the player and the shipwright are still there,
// with nothing else open (Shipwright.Sailing.js:266-274).
func stillWith(p *game.Player, npc *game.NPC) bool {
	return present(p) && !playerBusy(p) && npc != nil && npc.IsRegistered() &&
		p.Location().IsWithinDistance(npc.Location(), 5) &&
		!p.GetDialogueManager().IsActive() && !hasInterruptibleInterface(p)
}

// shipwrightDialogueAction answers the shipwright
// conversations' open_interface targets: the Boat
// Emporium, customisation and recovery
// (Shipwright.Sailing.js:277-303).
func (s *shared) shipwrightDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.Action != "open_interface" {
		return
	}
	var service func(p *game.Player, npc *game.NPC, name string) bool
	switch event.Target {
	case "Boat Emporium":
		service = func(p *game.Player, npc *game.NPC, name string) bool {
			return s.openBoatShop(p, name)
		}
	case "Boat Customisation":
		service = func(p *game.Player, npc *game.NPC, name string) bool {
			return s.customiseBoat(p, npc, name)
		}
	case "Recover Boat":
		service = s.recoverBoat
	default:
		return
	}
	event.Handled = true
	event.End = true
	p, npc, name := event.Player, event.NPC, event.DefinitionName
	s.later(p, 1, func() {
		if stillWith(p, npc) {
			service(p, npc, name)
		}
	})
}

// registerShipwright wires the shipwrights
// (Shipwright.Sailing.js register + BoatShop bind +
// shipwright/Destroy + shipwright/Pandemonium +
// shipwrightrepairs/Repair).
func (s *shared) registerShipwright() {
	s.api.PersistAttribute(attrRecoveryCostDismissed, 0)
	for _, shipwright := range s.shipwrightNames() {
		s.api.OnNpcInteraction(shipwright, map[string]plugins.NpcInteractionHandler{
			"Buy-boat": func(event *plugins.NpcInteractionEvent) bool {
				return s.unlessBeforePandemonium(event, func() bool {
					return s.openBoatShop(event.Player, event.DefinitionName)
				})
			},
			"Recover-boat": func(event *plugins.NpcInteractionEvent) bool {
				return s.unlessBeforePandemonium(event, func() bool {
					return s.recoverBoat(event.Player, event.NPC, event.DefinitionName)
				})
			},
		})
	}
	s.api.OnNpcDialogueVariant(s.selectPandemoniumVariant)
	s.api.OnCustomEvent("npc-dialogue:action", s.shipwrightDialogueAction)
	s.api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil && s.recoveryCostDismissed(event.Player) {
			sendVarbit(event.Player, varbitRecoveryCostWarning, 1)
		}
	})
	s.registerBoatShop()
	s.registerDestroyBoat()
	s.registerRepairs()
}

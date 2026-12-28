package sailing

import (
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func shipwrightTestNPC(name string, loc game.Location) *game.NPC {
	npc := game.NewNPC(14972, loc)
	npc.SetRegistered(true)
	return npc
}

// advanceDialogueToOptions advances a dialogue chain until
// an option menu is current.
func advanceDialogueToOptions(t *testing.T, p *game.Player) {
	t.Helper()
	manager := p.GetDialogueManager()
	for i := 0; i < 20; i++ {
		if _, isOptions := manager.GetCurrent().(*game.OptionDialogue); isOptions {
			return
		}
		if !manager.IsActive() {
			t.Fatal("dialogue ended before the options")
		}
		manager.Advance()
	}
	t.Fatal("no option menu after 20 advances")
}

func TestBoatShopBuy(t *testing.T) {
	s, _, hub := newSailingTestWorld(t)
	answerQuests(hub, map[string]bool{"pandemonium": true})
	p, _ := newSailingTestPlayer("buyer")
	p.SetItemDefinitions(portTestDefs{s: s})
	dock := shipyardTestDock(t, s)
	setTestLevels(p, 99, 1)

	stocks := s.boatShopStocks()
	if len(stocks) == 0 {
		t.Fatal("the boat shop has no stock")
	}
	var raft *boatShopStock
	for i := range stocks {
		if boat, ok := s.boatForStock(stocks[i].name); ok && boat.Type == "raft" {
			raft = &stocks[i]
		}
	}
	if raft == nil {
		t.Fatal("no raft in the boat shop stock")
	}

	// The omnishop describe/can-buy handlers answer.
	describe := &omnishopDescribeRequest{Player: p, Shop: boatShopName, Stock: raft.name}
	s.describeBoatStock(describe)
	if describe.Description == "" {
		t.Fatal("describe produced no text")
	}
	buyingAt[p] = dock
	canBuy := &omnishopCanBuyRequest{Player: p, Shop: boatShopName, Stock: raft.name}
	s.canBuyBoat(canBuy)
	if canBuy.Cancel || !canBuy.Unlock {
		t.Fatalf("can-buy = %+v, want allowed unlock", canBuy)
	}

	// Buying through the menu fallback pays and delivers.
	for _, cost := range raft.costs {
		p.Inventory().Adds(cost.itemID, cost.amount)
	}
	s.buyFromMenu(p, dock, *raft)
	boats := p.GetSailing().Boats
	if len(boats) != 1 || boats[0].Type != "raft" {
		t.Fatalf("boats = %+v, want one raft", boats)
	}
	if boats[0].Location.Kind != game.BoatLocationDocked || boats[0].Location.Dock != dock.ID {
		t.Fatalf("boat location = %+v, want docked at %s", boats[0].Location, dock.ID)
	}
	for _, cost := range raft.costs {
		if held := p.Inventory().GetAmount(cost.itemID); held != 0 {
			t.Fatalf("cost item %d held = %d after buying, want 0", cost.itemID, held)
		}
	}

	// A second raft at Sailing 1 is refused for slots.
	setTestLevels(p, 1, 1)
	p.Inventory().Adds(995, 1000000)
	s.buyFromMenu(p, dock, *raft)
	if len(p.GetSailing().Boats) != 1 {
		t.Fatal("the slot-refused buy delivered a boat")
	}
}

func TestShipwrightRecoverWithCargo(t *testing.T) {
	s, core, hub := newSailingTestWorld(t)
	answerQuests(hub, map[string]bool{"pandemonium": true})
	spawned := 0
	hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		spawned++
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		return npc
	})
	s.removeNPC = func(npc *game.NPC) { npc.SetRegistered(false) }

	p, session := newSailingTestPlayer("recoverer")
	dock := shipyardTestDock(t, s)
	boat := giveTestBoat(t, s, core, p, "skiff", dock.ID)
	// Lost at sea with cargo aboard and some damage.
	boat.Location = game.DockedBoatLocation("port_sarim")
	boat.Damage = 10
	boat.Cargo = []*game.CargoSlot{{ID: lostCargoItem(t, s), Amount: 5}}
	fee := s.tables.recoveryFee(boat)
	p.Inventory().Adds(995, fee+100)
	p.SetAttribute(attrRecoveryCostDismissed, 1)

	npc := shipwrightTestNPC(dock.Shipwright, p.Location())
	ctx := recoverContext{npc: npc, head: npc.ID, name: dock.Shipwright, dock: dock, lines: linesFor(dock.Shipwright)}

	var cycle int64
	s.recoverSlot(p, ctx, boat.Slot)
	tickSailingTasks(s, &cycle, 1)

	// The cargo warning asks first.
	advanceDialogueToOptions(t, p)
	if !p.GetDialogueManager().HandleResume(game.OptionsWidgetID, 1) {
		t.Fatal("the cargo menu did not take the resume")
	}
	tickSailingTasks(s, &cycle, wizardGoneTicks+2)

	if boat.Location.Kind != game.BoatLocationDocked || boat.Location.Dock != dock.ID {
		t.Fatalf("boat location = %+v, want docked at %s", boat.Location, dock.ID)
	}
	if held := p.Inventory().GetAmount(995); held != 100 {
		t.Fatalf("coins = %d, want %d after the %d fee", held, 100, fee)
	}
	if s.holdsLostOnRecovery(boat) {
		t.Fatal("the cargo survived the recovery")
	}
	// The shipwright's closing line plays (a boat at sea
	// reads as docked, so the plain thanks).
	if !p.GetDialogueManager().IsActive() {
		t.Fatal("the closing dialogue did not play")
	}
	if spawned != 1 {
		t.Fatalf("wizards spawned = %d, want 1", spawned)
	}
	_ = session
}

func TestShipwrightRecoverCostWarning(t *testing.T) {
	s, core, hub := newSailingTestWorld(t)
	answerQuests(hub, map[string]bool{"pandemonium": true})
	p, session := newSailingTestPlayer("payer")
	dock := shipyardTestDock(t, s)
	boat := giveTestBoat(t, s, core, p, "raft", dock.ID)
	boat.Location = game.DockedBoatLocation("port_sarim")
	fee := s.tables.recoveryFee(boat)
	p.Inventory().Adds(995, fee)

	npc := shipwrightTestNPC(dock.Shipwright, p.Location())
	ctx := recoverContext{npc: npc, head: npc.ID, name: dock.Shipwright, dock: dock, lines: linesFor(dock.Shipwright)}

	var cycle int64
	s.recoverSlot(p, ctx, boat.Slot)
	tickSailingTasks(s, &cycle, 1)
	advanceDialogueToOptions(t, p)
	// "Yes, pay … and don't ask again."
	if !p.GetDialogueManager().HandleResume(game.OptionsWidgetID, 2) {
		t.Fatal("the cost menu did not take the resume")
	}
	tickSailingTasks(s, &cycle, 2)
	if boat.Location.Kind != game.BoatLocationDocked {
		t.Fatalf("boat location = %+v, want docked", boat.Location)
	}
	if !s.recoveryCostDismissed(p) {
		t.Fatal("the cost warning was not dismissed")
	}
	if session.varbits[varbitRecoveryCostWarning] != 1 {
		t.Fatalf("cost-warning varbit = %d, want 1", session.varbits[varbitRecoveryCostWarning])
	}
}

func destroyFixtureSteps() []definition.DialogueStep {
	return []definition.DialogueStep{
		{Type: "action", Action: "open_interface", Target: destroyTarget},
		{Type: "jump", Steps: []definition.DialogueStep{
			{Type: "condition", Text: "If the boat has cargo:", Steps: []definition.DialogueStep{
				{HasNPC: true, NPCText: "Your boat still has cargo aboard."},
			}},
			{Type: "choice", Prompt: "Destroy it?", Options: []definition.DialogueOptionStep{
				{Text: destroyYesOption, Steps: []definition.DialogueStep{{HasNPC: true, NPCText: "Done."}}},
				{Text: "No, keep it.", Steps: []definition.DialogueStep{{HasNPC: true, NPCText: "Very well."}}},
			}},
		}},
	}
}

func TestDestroyBoat(t *testing.T) {
	s, core, hub := newSailingTestWorld(t)
	answerQuests(hub, map[string]bool{"pandemonium": true})
	p, _ := newSailingTestPlayer("scrapper")
	dock := shipyardTestDock(t, s)
	boat := giveTestBoat(t, s, core, p, "raft", dock.ID)
	p.SetLocation(game.Location{X: dock.ShipyardReturn.X, Y: dock.ShipyardReturn.Y, Z: 0})
	npc := shipwrightTestNPC(dock.Shipwright, p.Location())

	// The no-boats condition answers false while a boat is owned.
	answer := s.destroyCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, Definition: npcDefinitionStub{name: dock.Shipwright}},
		Text:               noBoatsCondition,
	})
	if answer == nil || *answer {
		t.Fatalf("no-boats condition = %v, want false", answer)
	}

	// The transcript start is faked: run the projection.
	var projected []definition.DialogueStep
	hub.SubscribeCustomEvent("npc-dialogue:start", func(payload any) {
		request, ok := payload.(*game.StartNamedRequest)
		if !ok {
			return
		}
		request.Handled = true
		request.Cancel = func() bool { return true }
		if request.Select != nil {
			projected = request.Select(destroyFixtureSteps())
		}
	})

	// The Destroy Boat target opens the selection.
	s.destroyDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, NPC: npc, NPCID: npc.ContentID(), DefinitionName: dock.Shipwright,
		Action: "open_interface", Target: destroyTarget,
	})
	var cycle int64
	tickSailingTasks(s, &cycle, 1)
	quote := destroyQuotes[p]
	if quote == nil {
		t.Fatal("no destroy quote after the target")
	}
	// The session clears the interface id when the
	// selection closes; the fake session does not.
	p.SetInterfaceId(-1)
	s.chooseDestroy(p, quote, boat.Slot)
	if len(projected) != 1 || projected[0].Type != "choice" {
		t.Fatalf("projected = %+v, want the choice alone (no cargo)", projected)
	}
	yes := projected[0].Options[0]
	if len(yes.Steps) == 0 || yes.Steps[0].Action != destroyConfirmAction {
		t.Fatalf("yes branch = %+v, want the confirm action first", yes.Steps)
	}

	// Confirming destroys the boat.
	s.destroyAction(&game.NpcDialogueActionEvent{
		Player: p, NPC: npc, Action: destroyConfirmAction, StepID: yes.Steps[0].ID,
	})
	if len(p.GetSailing().Boats) != 0 {
		t.Fatal("the boat survived the destroy")
	}
	if destroyQuotes[p] != nil {
		t.Fatal("the quote survived the destroy")
	}

	// With no boats the condition answers true.
	answer = s.destroyCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, Definition: npcDefinitionStub{name: dock.Shipwright}},
		Text:               noBoatsCondition,
	})
	if answer == nil || !*answer {
		t.Fatalf("no-boats condition = %v, want true", answer)
	}
}

type npcDefinitionStub struct{ name string }

func (d npcDefinitionStub) ID() int            { return 14972 }
func (d npcDefinitionStub) Name() string       { return d.name }
func (d npcDefinitionStub) Actions() []string  { return nil }
func (d npcDefinitionStub) Size() int          { return 1 }
func (d npcDefinitionStub) IsAttackable() bool { return false }

// lostCargoItem returns a cargo item lost on recovery.
func lostCargoItem(t *testing.T, s *shared) int {
	t.Helper()
	for itemID, category := range s.tables.CargoItemCategory {
		if row, ok := s.tables.Cargo.Categories[category]; ok && row.LostOnRecovery {
			return itemID
		}
	}
	t.Fatal("no cargo item is lost on recovery")
	return 0
}

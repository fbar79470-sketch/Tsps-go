package sailing

import (
	"strconv"
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
)

func repairFixtureSteps() []definition.DialogueStep {
	return []definition.DialogueStep{
		{Type: "choice", Prompt: "Select an option", Options: []definition.DialogueOptionStep{
			{Text: repairQuestion, Steps: []definition.DialogueStep{
				{HasNPC: true, NPCText: "That'll be [..] coins to fix her up."},
				{Type: "condition", Text: "If the boat is undamaged:", Steps: []definition.DialogueStep{
					{HasNPC: true, NPCText: "She's in fine shape already."},
				}},
				{Type: "choice", Prompt: "Pay [..] coins?", Options: []definition.DialogueOptionStep{
					{Text: "Yes, pay.", Steps: []definition.DialogueStep{{HasNPC: true, NPCText: "There you go, good as new."}}},
					{Text: "Yes, pay, and don't ask again.", Steps: []definition.DialogueStep{{HasNPC: true, NPCText: "There you go, good as new."}}},
					{Text: "No, thanks.", Steps: []definition.DialogueStep{{HasNPC: true, NPCText: "Suit yourself."}}},
				}},
			}},
			{Text: "Goodbye.", Steps: []definition.DialogueStep{{HasNPC: true, NPCText: "See you."}}},
		}},
	}
}

func TestSebRepair(t *testing.T) {
	s, core, hub := newSailingTestWorld(t)
	p, _ := newSailingTestPlayer("sailor")
	dock := shipyardTestDock(t, s)
	boat := giveTestBoat(t, s, core, p, "skiff", dock.ID)
	boat.Damage = 10
	boat.Hitpoints = float64(s.tables.boatStats(boat).Hitpoints - 10)

	var cycle int64
	enterTestShipyard(t, s, p, dock, boat.Slot, &cycle)
	seb := game.NewNPC(s.sebNPCID(), game.Location{X: shipyardArrival.X + 1, Y: shipyardArrival.Y, Z: 0})
	seb.SetRegistered(true)
	p.SetLocation(shipyardArrival)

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
			projected = request.Select(repairFixtureSteps())
		}
	})

	p.Inventory().Adds(995, 500)
	s.repairBeginAction(&game.NpcDialogueActionEvent{Player: p, NPC: seb})
	quote := repairQuotes[p]
	if quote == nil || quote.fee != 500 || quote.damage != 10 {
		t.Fatalf("quote = %+v, want 10 damage for 500 coins", quote)
	}
	if len(projected) != 2 || projected[1].Type != "choice" {
		t.Fatalf("projected = %+v, want the fee line and the choice", projected)
	}
	if projected[0].NPCText != "That'll be 500 coins to fix her up." {
		t.Fatalf("fee line = %q", projected[0].NPCText)
	}
	commit := projected[1].Options[0].Steps[0]
	if commit.Action != repairCommit {
		t.Fatalf("first option step = %+v, want the commit action", commit)
	}

	s.repairCommitAction(&game.NpcDialogueActionEvent{Player: p, NPC: seb, Action: repairCommit, StepID: commit.ID})
	if boat.Damage != 0 {
		t.Fatalf("damage = %v after the repair, want 0", boat.Damage)
	}
	if boat.Hitpoints != float64(s.tables.boatStats(boat).Hitpoints) {
		t.Fatalf("hitpoints = %v, want full", boat.Hitpoints)
	}
	if held := p.Inventory().GetAmount(995); held != 0 {
		t.Fatalf("coins = %d after paying, want 0", held)
	}
	if repairQuotes[p] != nil {
		t.Fatal("the quote survived the repair")
	}
}

func TestSebRepairRefusals(t *testing.T) {
	s, core, hub := newSailingTestWorld(t)
	hub.SubscribeCustomEvent("npc-dialogue:start", func(payload any) {
		if request, ok := payload.(*game.StartNamedRequest); ok {
			request.Handled = true
			request.Cancel = func() bool { return true }
			if request.Select != nil {
				request.Select(repairFixtureSteps())
			}
		}
	})
	p, _ := newSailingTestPlayer("stranded")
	dock := shipyardTestDock(t, s)
	boat := giveTestBoat(t, s, core, p, "raft", dock.ID)
	seb := game.NewNPC(s.sebNPCID(), p.Location())
	seb.SetRegistered(true)

	// No visit: no quote.
	s.repairBeginAction(&game.NpcDialogueActionEvent{Player: p, NPC: seb})
	if repairQuotes[p] != nil {
		t.Fatal("a quote was made without a shipyard visit")
	}

	// Undamaged: the undamaged branch, no quote stored.
	var cycle int64
	enterTestShipyard(t, s, p, dock, boat.Slot, &cycle)
	p.SetLocation(shipyardArrival)
	seb.SetLocation(game.Location{X: shipyardArrival.X + 1, Y: shipyardArrival.Y, Z: 0})
	s.repairBeginAction(&game.NpcDialogueActionEvent{Player: p, NPC: seb})
	if repairQuotes[p] != nil {
		t.Fatal("a quote was stored for an undamaged boat")
	}

	// Damaged but broke: the fee refusal.
	boat.Damage = 4
	s.repairBeginAction(&game.NpcDialogueActionEvent{Player: p, NPC: seb})
	quote := repairQuotes[p]
	if quote == nil {
		t.Fatal("no quote for the damaged boat")
	}
	s.repairCommitAction(&game.NpcDialogueActionEvent{
		Player: p, NPC: seb, Action: repairCommit,
		StepID: "repair:" + strconv.Itoa(quote.session) + ":0",
	})
	if boat.Damage != 4 {
		t.Fatalf("damage = %v, want 4 (unpaid)", boat.Damage)
	}
	if repairQuotes[p] != nil {
		t.Fatal("the quote survived the fee refusal")
	}
}

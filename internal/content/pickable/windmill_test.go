package pickable

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func clickNamed(h *harness, p *game.Player, id int, name, option string, at game.Location) bool {
	obj := game.NewGameObject(id, at, 10, 0, nil)
	h.objects.at[at] = obj
	return h.hub.EmitObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, Object: obj, Definition: fakeDef{id: id, name: name, acts: []string{option}},
		ObjectID: id, ClickType: 1, Option: option, HasOption: true, Location: at,
	})
}

func hasVarbit(s *fakeSession, id, v int) bool {
	for _, vb := range s.varbits {
		if vb == [2]int{id, v} {
			return true
		}
	}
	return false
}

func TestWindmillGrainToFlour(t *testing.T) {
	h := setup(t, 0)
	p, s := player()
	p.Inventory().Adds(grainItem, 2)
	p.Inventory().Adds(potItem, 1)
	hopper := game.Location{X: 3166, Y: 3305, Z: 2}
	controls := game.Location{X: 3166, Y: 3306, Z: 2}
	bin := game.Location{X: 3166, Y: 3305}

	// Operate empty first.
	clickNamed(h, p, 24961, "Hopper controls", "Operate", controls)
	if s.messages[len(s.messages)-1] != "You operate the empty hopper. Nothing interesting happens." {
		t.Fatalf("messages = %v", s.messages)
	}
	// Fill, fill again refused, operate, empty bin.
	clickNamed(h, p, 1781, "Hopper", "Fill", hopper)
	if p.Inventory().GetAmount(grainItem) != 1 || hopperContents(p) != "grain" {
		t.Fatal("hopper not filled")
	}
	clickNamed(h, p, 1781, "Hopper", "Fill", hopper)
	if s.messages[len(s.messages)-1] != "There is already grain in the hopper." {
		t.Fatalf("messages = %v", s.messages)
	}
	clickNamed(h, p, 24961, "Hopper controls", "Operate", controls)
	if flourAmount(p) != 1 || hopperContents(p) != "" {
		t.Fatalf("flour = %d hopper = %q", flourAmount(p), hopperContents(p))
	}
	if !hasVarbit(s, flourCountVarbit, 1) || !hasVarbit(s, flourStateVarbit, 1) {
		t.Fatalf("varbits = %v", s.varbits)
	}
	clickNamed(h, p, 1782, "Flour bin", "Empty", bin)
	if p.Inventory().GetAmount(potOfFlourItem) != 1 || p.Inventory().GetAmount(potItem) != 0 {
		t.Fatal("pot of flour not given")
	}
	if flourAmount(p) != 0 || !hasVarbit(s, flourStateVarbit, 0) {
		t.Fatalf("flour = %d varbits = %v", flourAmount(p), s.varbits)
	}
	if s.messages[len(s.messages)-1] != "You fill a pot with the last of the flour in the bin." {
		t.Fatalf("messages = %v", s.messages)
	}
	// Empty bin again.
	clickNamed(h, p, 1782, "Flour bin", "Empty", bin)
	if s.messages[len(s.messages)-1] != "The flour bin is already empty. You need to place wheat in the hopper upstairs first." {
		t.Fatalf("messages = %v", s.messages)
	}
}

func TestWindmillSweetcornAndKindGuard(t *testing.T) {
	h := setup(t, 0)
	p, s := player()
	p.Inventory().Adds(sweetcornItem, 1)
	p.Inventory().Adds(potItem, 1)
	hopper := game.Location{X: 3166, Y: 3305, Z: 2}
	controls := game.Location{X: 3166, Y: 3306, Z: 2}
	bin := game.Location{X: 3166, Y: 3305}
	obj := game.NewGameObject(1781, hopper, 10, 0, nil)
	h.objects.at[hopper] = obj
	ev := &plugins.ItemOnObjectEvent{
		Player: p, Object: obj, ObjectID: 1781,
		Item: game.NewItem(sweetcornItem, 1), ItemID: sweetcornItem, Location: hopper,
	}
	h.hub.EmitItemOnObject(ev)
	if !ev.Handled || hopperContents(p) != "sweetcorn" {
		t.Fatalf("handled=%v hopper=%q", ev.Handled, hopperContents(p))
	}
	clickNamed(h, p, 24961, "Hopper controls", "Operate", controls)
	if !hasVarbit(s, cornflourCountVarbit, 1) {
		t.Fatalf("varbits = %v", s.varbits)
	}
	// Grain into cornflour bin refused at operate.
	p.Inventory().Adds(grainItem, 1)
	clickNamed(h, p, 1781, "Hopper", "Fill", hopper)
	clickNamed(h, p, 24961, "Hopper controls", "Operate", controls)
	if s.messages[len(s.messages)-1] != "The flour bin contains a different type of flour; empty it first." {
		t.Fatalf("messages = %v", s.messages)
	}
	clickNamed(h, p, 1782, "Flour bin", "Empty", bin)
	if p.Inventory().GetAmount(potOfCornflourItem) != 1 {
		t.Fatal("pot of cornflour not given")
	}
}

func TestWindmillLoginSyncAndFullBin(t *testing.T) {
	h := setup(t, 0)
	_ = h
	p, s := player()
	p.SetAttribute(flourAttribute, 4)
	syncFlourOnLogin(&plugins.PlayerLoginEvent{Player: p, Username: "tester"})
	if !hasVarbit(s, flourCountVarbit, 4) || !hasVarbit(s, flourStateVarbit, 1) {
		t.Fatalf("varbits = %v", s.varbits)
	}
	// Full bin refuses operate, hopper keeps grain.
	p.SetAttribute(flourAttribute, maxFlour)
	p.Inventory().Adds(grainItem, 1)
	clickNamed(h, p, 1781, "Hopper", "Fill", game.Location{X: 3166, Y: 3305, Z: 2})
	clickNamed(h, p, 24961, "Hopper controls", "Operate", game.Location{X: 3166, Y: 3306, Z: 2})
	if hopperContents(p) != "grain" {
		t.Fatal("grain lost on full-bin operate")
	}
	if s.messages[len(s.messages)-1] != "The flour bin downstairs is full, I should empty it first." {
		t.Fatalf("messages = %v", s.messages)
	}
}

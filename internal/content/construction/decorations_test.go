package construction

import (
	"osrs-go-server/internal/plugins"
	"testing"
)

// ---- decorations ----

func TestDecorationsPlantAndDig(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("Decorations")
	c1House(t, s, p, "GARDEN", map[string]string{})
	if len(holidayDoc.Decorations) == 0 {
		t.Skip("no holiday decorations")
	}
	dec := holidayDoc.Decorations[0]
	itemID := s.objID(dec.Item, "")
	if itemID == 0 {
		t.Skipf("decoration item %s did not resolve", dec.Item)
	}
	p.Inventory().Adds(itemID, 1)
	ev := &plugins.PluginItemActionEvent{Player: p, ItemID: itemID, Option: "Plant"}
	if !s.plantDecoration(ev) {
		t.Fatal("plantDecoration should claim the item")
	}
	if len(decorationsOf(p)) != 1 {
		t.Fatalf("planted decorations = %v; want 1", decorationsOf(p))
	}
	// Dig it up: the loc id resolves to the decoration's loc.
	locID := s.locID(dec.Loc)
	if locID == 0 {
		t.Skipf("decoration loc %s did not resolve", dec.Loc)
	}
	loc := p.Location()
	digEv := c1ObjEvent(p, locID, "Dig-up")
	digEv.Location = loc
	if !s.digUpDecoration(digEv) {
		t.Fatal("digUpDecoration should claim the planted decoration")
	}
	if len(decorationsOf(p)) != 0 {
		t.Errorf("planted decorations after dig-up = %v; want none", decorationsOf(p))
	}
	if !p.Inventory().Contains(itemID) {
		t.Error("the decoration item should be back in the inventory")
	}
}

func TestDecorationsGuestRefusal(t *testing.T) {
	s, _ := c1TestShared(t)
	owner, _ := c1TestPlayer("DecorOwner")
	guest, _ := c1TestPlayer("DecorGuest")
	house := c1House(t, s, owner, "GARDEN", map[string]string{})
	setActiveHouse(guest, house)
	t.Cleanup(func() { setActiveHouse(guest, nil) })
	if len(holidayDoc.Decorations) == 0 {
		t.Skip("no holiday decorations")
	}
	dec := holidayDoc.Decorations[0]
	itemID := s.objID(dec.Item, "")
	if itemID == 0 {
		t.Skipf("decoration item %s did not resolve", dec.Item)
	}
	guest.Inventory().Adds(itemID, 1)
	ev := &plugins.PluginItemActionEvent{Player: guest, ItemID: itemID, Option: "Plant"}
	if !s.plantDecoration(ev) {
		t.Fatal("plantDecoration should claim the item even to refuse it")
	}
	if len(decorationsOf(guest)) != 0 {
		t.Error("a guest should not plant decorations")
	}
}

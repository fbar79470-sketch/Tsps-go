package hunter

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestAerialFishTable(t *testing.T) {
	tables, _ := loadRealTables(t)
	if len(tables.AerialFish) == 0 {
		t.Fatal("no aerial fish rows")
	}
	for _, row := range tables.AerialFish {
		if row.Item <= 0 || row.Hunter < 35 {
			t.Errorf("aerial fish row %+v looks wrong", row)
		}
		if _, ok := tables.AerialFishByItem[row.Item]; !ok {
			t.Errorf("aerial fish item %d missing from AerialFishByItem", row.Item)
		}
	}
	if tables.AerialFishingSpot <= 0 {
		t.Error("aerial fishing spot did not resolve")
	}
}

func TestAerialEquipmentGate(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("aerial")
	s.ensureAerialState()

	// Nothing borrowed: the gate leaves the event alone.
	ev := &plugins.CanEquipEvent{Player: p, Slot: game.WeaponSlot, Item: game.NewItem(0, 0)}
	s.aerialEquipment(ev)
	if ev.Allow != nil {
		t.Error("aerial gate blocked equipping with no cormorant borrowed")
	}
	// Borrowed: equipping is refused.
	s.aerialState.borrowed[p] = true
	ev2 := &plugins.CanEquipEvent{Player: p, Slot: game.WeaponSlot, Item: game.NewItem(0, 0)}
	s.aerialEquipment(ev2)
	if ev2.Allow == nil || *ev2.Allow {
		t.Error("aerial gate did not refuse equipping with a cormorant borrowed")
	}
	// Unequip is refused the same way.
	ev3 := &plugins.CanUnequipEvent{Player: p, Slot: game.ShieldSlot, Item: game.NewItem(0, 0)}
	s.aerialUnequip(ev3)
	if ev3.Allow == nil || *ev3.Allow {
		t.Error("aerial gate did not refuse unequipping with a cormorant borrowed")
	}
	// A first-answer gate already set: the gate leaves it alone.
	denied := false
	ev4 := &plugins.CanEquipEvent{Player: p, Slot: game.WeaponSlot, Item: game.NewItem(0, 0), Allow: &denied}
	s.aerialEquipment(ev4)
	if *ev4.Allow {
		t.Error("aerial gate overwrote an earlier gate's answer")
	}
}

func TestAerialBorrowedState(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("aerial2")
	s.ensureAerialState()
	if s.aerialBorrowed(p) {
		t.Error("fresh player shows as borrowing a cormorant")
	}
	s.aerialState.borrowed[p] = true
	if !s.aerialBorrowed(p) {
		t.Error("borrowed player does not show as borrowing")
	}
}

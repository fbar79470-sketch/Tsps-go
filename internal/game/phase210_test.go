package game

import "testing"

// Phase 210: equipment:changed carries the diffed change
// detail (first refresh is the baseline, so login-worn gear
// is not an equip act).
func TestEquipmentChangeDetail210(t *testing.T) {
	p := testPlayerWithDefs(nil)
	eq := p.Equipment()
	eq.Set(CapeSlot, NewItem(10071, 1))
	eq.RefreshItems()
	if c := p.LastEquipmentChange(); c.ItemID != 0 || c.Slot != -1 || c.Equipped {
		t.Fatalf("baseline change = %+v, want no detail", c)
	}
	eq.Set(CapeSlot, NewItem(10073, 1))
	eq.RefreshItems()
	if c := p.LastEquipmentChange(); !c.Equipped || c.ItemID != 10073 || c.Slot != CapeSlot {
		t.Fatalf("equip change = %+v, want equipped 10073 cape", c)
	}
	eq.RefreshItems()
	if c := p.LastEquipmentChange(); c.ItemID != 0 || c.Slot != -1 {
		t.Fatalf("no-diff change = %+v, want no detail", c)
	}
	eq.Set(CapeSlot, NewItem(0, 0))
	eq.RefreshItems()
	if c := p.LastEquipmentChange(); c.Equipped || c.ItemID != 10073 || c.Slot != CapeSlot {
		t.Fatalf("removal change = %+v, want removed 10073 cape", c)
	}
	// The returned event is a copy.
	c := p.LastEquipmentChange()
	c.ItemID = 1
	if p.LastEquipmentChange().ItemID == 1 {
		t.Fatal("LastEquipmentChange returned the player's own event")
	}
}

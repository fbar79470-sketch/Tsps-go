package game

import "testing"

// Phase 208: a transformed player's equipment refresh also
// sends the worn inventory (Equipment.ts:72-74).
func TestTransformedEquipmentRefresh208(t *testing.T) {
	p := NewPlayer("worn208", Location{X: 3200, Y: 3200})
	var kinds []ContainerKind
	p.Equipment().SetRefreshHook(func(ev RefreshEvent) {
		kinds = append(kinds, ev.Kind)
	})
	p.Equipment().RefreshItems()
	if len(kinds) != 1 || kinds[0] != ContainerEquipment {
		t.Fatalf("human refresh kinds = %v, want [equipment]", kinds)
	}
	kinds = nil
	p.SetNpcTransformationID(1469)
	p.Equipment().RefreshItems()
	if len(kinds) != 2 || kinds[1] != ContainerWornInventory {
		t.Fatalf("transformed refresh kinds = %v, want [equipment worn]", kinds)
	}
	kinds = nil
	p.SetNpcTransformationID(-1)
	p.Equipment().RefreshItems()
	if len(kinds) != 1 {
		t.Fatalf("reverted refresh kinds = %v, want [equipment]", kinds)
	}
}

package herblore

import "testing"

// Phase 150 upstream triage: grinding room counts the slots
// the ground items free; a non-stacking product that would
// not fit in them is refused with a full inventory.
func TestPhase150GrindRoom(t *testing.T) {
	h, _, _ := newTestHerblore()
	p, _ := newTestPlayer("phase150")
	give(p, idPestle, 1)
	give(p, idLavaScale, 1)
	for p.Inventory().GetFreeSlots() > 0 {
		give(p, idGarlic, 1)
	}
	// One scale makes three non-stacking products but frees
	// only its own slot.
	row := &GrindRow{ItemID: idLavaScale, ProductID: idGarlic, Amount: [2]int{3, 3}}
	if h.grindOne(p, row, 1, 0, false) {
		t.Fatal("grind succeeded without room for the product")
	}
	if countOf(p, idLavaScale) != 1 {
		t.Fatal("scale consumed by refused grind")
	}
	// A stacking product fits the freed slot.
	row.ProductID = idLavaShard
	if !h.grindOne(p, row, 1, 0, false) {
		t.Fatal("grind refused with room in the freed slot")
	}
	if countOf(p, idLavaShard) != 3 {
		t.Fatalf("shards = %d, want 3", countOf(p, idLavaShard))
	}
}

package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 207: construction:costume-retrieve counts and
// retrieves a holiday item family from costume storage
// so Diango does not duplicate it.
func TestCostumeRetrieve207(t *testing.T) {
	s := newShared()
	p := game.NewPlayer("costume207",
		game.Location{X: 3089, Y: 3524, Z: 0})
	// A stored family member (alternate style) in the
	// fancy dress box.
	setCostumeStored(p, "FANCY_DRESS_BOX", map[int]int{1038: 1})

	inspect := map[string]any{"player": p,
		"itemIds": []int{1038, 1040}, "outputId": 1040,
		"mode": "inspect", "count": 0}
	s.costumeRetrieve207(inspect)
	if inspect["count"] != 1 {
		t.Fatalf("inspect count = %v, want 1", inspect["count"])
	}
	if p.Inventory().GetAmount(1040) != 0 {
		t.Fatal("inspect gave the item")
	}

	retrieve := map[string]any{"player": p,
		"itemIds": []int{1038, 1040}, "outputId": 1040,
		"mode": "retrieve", "count": 0}
	s.costumeRetrieve207(retrieve)
	if retrieve["taken"] != true || retrieve["count"] != 0 {
		t.Fatalf("retrieve: %v", retrieve)
	}
	if p.Inventory().GetAmount(1040) != 1 {
		t.Fatal("retrieved item not in inventory")
	}
	if stored := costumeStored(p, "FANCY_DRESS_BOX"); len(stored) != 0 {
		t.Fatalf("storage after retrieve: %v", stored)
	}

	// Nothing stored: count 0, not taken (Diango's free
	// reclaim path stands).
	empty := map[string]any{"player": p,
		"itemIds": []int{1038, 1040}, "outputId": 1040,
		"mode": "retrieve", "count": 0}
	s.costumeRetrieve207(empty)
	if empty["count"] != 0 || empty["taken"] == true {
		t.Fatalf("empty retrieve: %v", empty)
	}
}

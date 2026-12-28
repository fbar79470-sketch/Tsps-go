package construction

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestClockworkToyIDs(t *testing.T) {
	ids := installC2IDs(t)
	unwound, wound, npcID := clockworkToyIDs("soldier")
	if unwound != 9001 || wound != 9011 || npcID != 9021 {
		t.Errorf("clockworkToyIDs soldier: got %d/%d/%d, want 9001/9011/9021", unwound, wound, npcID)
	}
	// An unknown kind resolves to -1s.
	unwound, wound, npcID = clockworkToyIDs("dragon")
	if unwound != -1 || wound != -1 || npcID != -1 {
		t.Errorf("clockworkToyIDs unknown: got %d/%d/%d, want -1/-1/-1", unwound, wound, npcID)
	}
	_ = ids
}

func TestClockworkSlotOf(t *testing.T) {
	p := newC2Player("toymaker")
	inv := p.Inventory()
	inv.Adds(9001, 1)
	inv.RefreshItems()
	slot := inv.GetSlotForItemID(9001)
	if slot < 0 {
		t.Fatal("setup: toy soldier not in inventory")
	}
	// The clicked slot wins when it still holds the item.
	if got := clockworkSlotOf(inv, 9001, slot); got != slot {
		t.Errorf("clockworkSlotOf clicked: got %d, want %d", got, slot)
	}
	// A stale slot falls back to the item's first slot.
	if got := clockworkSlotOf(inv, 9001, -1); got != slot {
		t.Errorf("clockworkSlotOf fallback: got %d, want %d", got, slot)
	}
	// A missing item has no slot.
	if got := clockworkSlotOf(inv, 999999, -1); got != -1 {
		t.Errorf("clockworkSlotOf missing: got %d, want -1", got)
	}
}

func TestClockworkStartHeading(t *testing.T) {
	p := newC2Player("toymaker")
	// Facing south (the default): the soldier/doll head south.
	if got := clockworkStartHeading(p, clockworkToys["soldier"]); got != [2]int{0, -1} && got != [2]int{0, 1} {
		t.Errorf("clockworkStartHeading soldier: got %v, want a cardinal step", got)
	}
	// The mouse always takes a diagonal.
	got := clockworkStartHeading(p, clockworkToys["mouse"])
	if got[0] == 0 || got[1] == 0 {
		t.Errorf("clockworkStartHeading mouse: got %v, want a diagonal", got)
	}
}

func TestClockworkNewWalkBounds(t *testing.T) {
	npc := game.NewNPC(9021, game.Location{X: 3200, Y: 3200, Z: 0})
	owner := newC2Player("owner")
	for i := 0; i < 50; i++ {
		w := clockworkNewWalk(npc, clockworkToys["soldier"], owner, [2]int{0, 1})
		if w.lasts < clockworkMinWalkTicks || w.lasts > clockworkMaxWalkTicks {
			t.Errorf("clockworkNewWalk lasts: got %d, want %d..%d", w.lasts, clockworkMinWalkTicks, clockworkMaxWalkTicks)
		}
		if w.task == nil {
			t.Error("clockworkNewWalk: nil task")
		}
	}
}

func TestClockworkForgetUnknown(t *testing.T) {
	npc := game.NewNPC(9021, game.Location{X: 3200, Y: 3200, Z: 0})
	// Forgetting an unreleased toy returns nil, no panic.
	if got := clockworkForget(npc); got != nil {
		t.Errorf("clockworkForget unknown: got %+v, want nil", got)
	}
}

func TestPickUpClockworkToyNotReleased(t *testing.T) {
	p := newC2Player("owner")
	npc := game.NewNPC(9021, game.Location{X: 3200, Y: 3200, Z: 0})
	// A toy that was never released has no Pick-up.
	if got := pickUpClockworkToy(&plugins.NpcInteractionEvent{Player: p, NPC: npc}); got {
		t.Error("pickUpClockworkToy unreleased: got true, want false")
	}
}

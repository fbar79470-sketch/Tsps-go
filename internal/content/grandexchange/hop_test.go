package grandexchange

import (
	"encoding/json"
	"testing"
	"time"
)

// Phase 180 multiworld GE: offers live in the character save,
// so with central saves an offer placed on one world completes
// and collects on another, exactly once. This simulates the hop:
// world 1 persists the offer attribute, the save round-trips
// through JSON (the central store), world 2 logs in fresh.
func TestOfferCompletesAfterWorldHop(t *testing.T) {
	now := time.Now().UnixMilli()

	// World 1: buy offer placed, completes while offline.
	world1 := newState()
	p1 := newGETestPlayer()
	completesAt := now - 1000 // already due at next login
	placed := &offer{
		Slot: 0, ItemID: testPriced, Quantity: 3, Price: 100,
		Total: 300, PlacedAt: now - 60_000, CompletesAt: &completesAt,
	}
	world1.loaded[p1] = map[int]*offer{0: placed}
	world1.persistOffers(p1)

	// Save round-trip through JSON, as the central store does.
	raw, err := json.Marshal(p1.GetAttribute(offersAttr))
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}

	// World 2: fresh state + player, login restores and the
	// past-due offer completes.
	world2 := newState()
	p2 := newGETestPlayer()
	p2.SetAttribute(offersAttr, saved)
	world2.login(p2)
	deadline := time.Now().Add(2 * time.Second)
	for {
		slots := world2.completedOffers(p2)
		if slots[0] != nil && slots[0].Finished {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("offer did not complete after hop")
		}
		time.Sleep(time.Millisecond)
	}
	if history := world2.tradeHistory(p2); len(history) != 1 || history[0].Quantity != 3 {
		t.Fatalf("history = %+v", history)
	}
	collection := collection(p2, world2.completedOffers(p2)[0])
	found := false
	for _, slot := range collection.Slots {
		if slot.ItemID == testPriced && slot.Quantity == 3 {
			found = true
		}
	}
	if !found {
		t.Fatalf("collection missing bought items: %+v", collection.Slots)
	}

	// Hop back: re-serialize world 2's attributes, login on a
	// third fresh state. No second completion, no second
	// history row, collection unchanged (no dupe).
	raw, err = json.Marshal(map[string]any{
		offersAttr:  p2.GetAttribute(offersAttr),
		historyAttr: p2.GetAttribute(historyAttr),
	})
	if err != nil {
		t.Fatal(err)
	}
	var saved2 map[string]any
	if err := json.Unmarshal(raw, &saved2); err != nil {
		t.Fatal(err)
	}
	world3 := newState()
	p3 := newGETestPlayer()
	p3.SetAttribute(offersAttr, saved2[offersAttr])
	p3.SetAttribute(historyAttr, saved2[historyAttr])
	world3.login(p3)
	time.Sleep(50 * time.Millisecond)
	if history := world3.tradeHistory(p3); len(history) != 1 {
		t.Fatalf("history after second hop = %+v", history)
	}
	slots := world3.completedOffers(p3)
	if !slots[0].Finished || !slots[0].HistoryRecorded {
		t.Fatalf("offer state after second hop = %+v", slots[0])
	}
}

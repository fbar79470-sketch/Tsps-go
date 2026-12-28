package construction

import (
	"testing"

	"osrs-go-server/internal/plugins"
)

// ---- kitchen ----

func TestKitchenTakeFromLarder(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("Kitchen")
	c1House(t, s, p, "KITCHEN", map[string]string{"larder": "OAK_LARDER"})
	if len(kitchenDoc.Larders) == 0 {
		t.Skip("kitchenDoc has no larders")
	}
	var itemID int
	for _, items := range kitchenDoc.Larders {
		if len(items) > 0 {
			itemID = items[0].ItemID
		}
	}
	if itemID == 0 {
		t.Skip("no larder items")
	}
	s.kitchenTake(p, itemID)
	if !p.Inventory().Contains(itemID) {
		t.Errorf("inventory should contain larder item %d", itemID)
	}
}

func TestKitchenSearchRefusesOutsideHouse(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("KitchenOut")
	// No house: the search falls through.
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: c1ObjectID(s, "OAK_LARDER"), Option: "Search"}
	if s.kitchenSearch(ev) {
		t.Error("kitchenSearch should not claim outside a house")
	}
}

func TestKitchenSearchInHouse(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("KitchenIn")
	c1House(t, s, p, "KITCHEN", map[string]string{"larder": "OAK_LARDER"})
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: c1ObjectID(s, "OAK_LARDER"), Option: "Search"}
	if !s.kitchenSearch(ev) {
		t.Error("kitchenSearch should claim the larder in a house")
	}
}

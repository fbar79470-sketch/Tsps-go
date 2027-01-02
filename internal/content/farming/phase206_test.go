package farming

import "testing"

// Phase 206: farming:use-water answered in Construction's
// map shape ({player, check, used}) as well as the typed
// request, so POH garden planting can find the can.
func TestUseWaterMapShape206(t *testing.T) {
	tables, defs := loadRealTables(t)
	tables.defs = defs
	s := newShared(tables)
	p := newTestPlayer("water206")

	// No can: used stays false.
	req := map[string]any{"player": p, "check": true, "used": false}
	s.onUseWater(req)
	if req["used"] != false {
		t.Fatalf("no-can used = %v", req["used"])
	}

	// Watering can(8) in inventory: check finds it.
	p.Inventory().Adds(5340, 1)
	req = map[string]any{"player": p, "check": true, "used": false}
	s.onUseWater(req)
	if req["used"] != true {
		t.Fatalf("check used = %v, want true", req["used"])
	}
}

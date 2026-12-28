package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Regression (live-found in Phase 60 verification):
// nearbyHouseLocation iterated HousePortalIDs — portal OBJECT
// ids (15478, 15477, ...) — but looked them up with
// locationByID, which matches Locations.ID (1..13), so every
// lookup missed and the function always returned -1. Every
// portal click (menu / enter / building mode / visit) then
// returned false without effect: no player could enter a
// house through a house portal. locationByPortal matches on
// the Portal loc id instead (diary portal -> Yanille).
func TestNearbyHouseLocationPortalIDs(t *testing.T) {
	tables, _ := sharedRealTables(t)
	old := plugin
	plugin = newShared()
	SetTables(tables)
	t.Cleanup(func() { plugin = old })
	s := plugin

	// Beside the Rimmington portal (tables: 2954,3224).
	p := game.NewPlayer("tester", game.Location{X: 2956, Y: 3226, Z: 0})
	if got := s.nearbyHouseLocation(p); got != 1 {
		t.Errorf("nearbyHouseLocation beside Rimmington portal: got %d, want 1", got)
	}
	// Far from every portal: no location.
	far := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200, Z: 0})
	if got := s.nearbyHouseLocation(far); got != -1 {
		t.Errorf("nearbyHouseLocation far away: got %d, want -1", got)
	}
	// Portal id -> location id.
	if loc := locationByPortal(15478); loc == nil || loc.ID != 1 {
		t.Errorf("locationByPortal(15478): got %+v, want Rimmington (ID 1)", loc)
	}
	if loc := locationByPortal(15477); loc == nil || loc.ID != 2 {
		t.Errorf("locationByPortal(15477): got %+v, want Taverley (ID 2)", loc)
	}
	// Diary portal -> Yanille (ID 6).
	if loc := locationByPortal(plugin.tables.DiaryPortalID); loc == nil || loc.ID != YanilleHouseLocationID {
		t.Errorf("locationByPortal(diary): got %+v, want Yanille (ID %d)", loc, YanilleHouseLocationID)
	}
	// A location id is NOT a portal id: no match.
	if loc := locationByPortal(1); loc != nil {
		t.Errorf("locationByPortal(1): got %+v, want nil", loc)
	}
}

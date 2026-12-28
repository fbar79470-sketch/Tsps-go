package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Regression (live-found in Phase 60 verification):
// refreshHotspots registered only DOOR hotspot ghosts, so a
// click on a build hotspot (e.g. the garden BIG_TREE ghost
// 15362) missed the object lookup entirely — the dev client
// heard "@red@Object with id 15362 does not exist." — and no
// build menu could ever open. The hotspotObjects comment
// promises ghosts are registered in building mode; the
// furniture-hotspot branch was missing.
func TestRefreshHotspotsRegistersBuildGhosts(t *testing.T) {
	tables, _ := sharedRealTables(t)
	old := plugin
	plugin = newShared()
	SetTables(tables)
	t.Cleanup(func() { plugin = old })

	house := &House{Save: defaultHouse()}
	inst := plugin.allocateHouse(house)
	t.Cleanup(func() { inst.destroy() })
	inst.buildingMode = true
	p := game.NewPlayer("tester", game.Location{X: 0, Y: 0, Z: 0})
	inst.refreshHotspots(p)

	// The default house's garden has an unfurnished BIG_TREE
	// hotspot (template ghost 15362); it must be registered
	// so clicks resolve. The furnished CENTERPIECE ghost
	// (15361, holding the EXIT_PORTAL) must NOT be registered:
	// the built portal stands on the same tile, and
	// registering the ghost would evict it from the object
	// registry (same type, area and owner) — live-found when
	// the built chair 6752 vanished from Find.
	found := map[int]bool{}
	for _, obj := range inst.hotspotObjects {
		found[obj.ID()] = true
	}
	if !found[15362] {
		t.Errorf("refreshHotspots in building mode: hotspotObjects has no BIG_TREE ghost 15362 (got %v)", keysOf(found))
	}
	if found[15361] {
		t.Errorf("refreshHotspots in building mode: furnished CENTERPIECE ghost 15361 registered, want none (it would evict the exit portal)")
	}

	// Out of building mode no ghosts are registered at all.
	inst.buildingMode = false
	inst.refreshHotspots(p)
	if len(inst.hotspotObjects) != 0 {
		t.Errorf("refreshHotspots outside building mode: got %d hotspot objects, want 0", len(inst.hotspotObjects))
	}
}

func keysOf(m map[int]bool) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

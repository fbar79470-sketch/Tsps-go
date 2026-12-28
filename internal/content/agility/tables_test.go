package agility

import (
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// tables_test.go — load-proven resolution against the real
// rev-242 cache (the farming tables_test.go precedent): the
// §1.7 gameval names resolve to the probed ids, the lap bonuses
// follow the TS per-index-MAX rule, ByTile holds only the
// Pyramid stone blocks, and every shortcut compiles.

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

// loadRealTables loads the tables against the real rev-242 cache,
// skipping when the seed cache is absent.
func loadRealTables(t *testing.T) *Tables {
	t.Helper()
	store, err := cache.OpenStore(seedCachePath)
	if err != nil {
		t.Skipf("seed cache absent (%v)", err)
	}
	defer store.Close()
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{
		Name: "osrs-242_2026-11-03", Game: cache.GameOldschool,
		Environment: "live", Revision: 242, Timestamp: "2026-11-03",
	}, store)
	if err != nil {
		t.Fatalf("NewCacheDefinitionsFromStore: %v", err)
	}
	return LoadFromCache(defs)
}

func TestLoadResolvedIDs(t *testing.T) {
	tables := loadRealTables(t)
	if len(tables.resolveErr) != 0 {
		t.Errorf("resolveErr = %v, want none", tables.resolveErr)
	}
	want := map[string]int{
		"MarkOfGraceItem":    11849,
		"PyramidTopItem":     6970,
		"CrystalShardItem":   23962,
		"MithrilGrappleItem": 9419,
		"StickItem":          4179,
		"GraceNPC":           5919,
		"TrainerNPC":         5927,
	}
	got := map[string]int{
		"MarkOfGraceItem":    tables.MarkOfGraceItem,
		"PyramidTopItem":     tables.PyramidTopItem,
		"CrystalShardItem":   tables.CrystalShardItem,
		"MithrilGrappleItem": tables.MithrilGrappleItem,
		"StickItem":          tables.StickItem,
		"GraceNPC":           tables.GraceNPC,
		"TrainerNPC":         tables.TrainerNPC,
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s = %d, want %d", k, got[k], w)
		}
	}
	if len(tables.ObjectNames) == 0 {
		t.Error("ObjectNames is empty")
	}
	// Spot-check names the option interactions match by.
	if tables.ObjectNames[23145] != "gnome_log_balance1" {
		t.Errorf("ObjectNames[23145] = %q, want gnome_log_balance1", tables.ObjectNames[23145])
	}
	if tables.ObjectNames[10857] != "agility_pyramid_steps1" {
		t.Errorf("ObjectNames[10857] = %q, want agility_pyramid_steps1", tables.ObjectNames[10857])
	}
	if tables.ObjectNames[17074] != "xbows_jungletree_karamja_basic" {
		t.Errorf("ObjectNames[17074] = %q, want xbows_jungletree_karamja_basic", tables.ObjectNames[17074])
	}
}

func TestLapBonuses(t *testing.T) {
	tables := loadRealTables(t)
	want := map[string]int{
		"gnome": 500, "barbarian": 463, "ape-atoll": 3000,
		"wilderness": 4989,
	}
	for _, c := range tables.Courses {
		if c == nil {
			continue
		}
		if w, ok := want[c.Key]; ok {
			if c.LapBonusTenths != w {
				t.Errorf("%s: LapBonusTenths = %d, want %d", c.Key, c.LapBonusTenths, w)
			}
			continue
		}
		if c.LapBonusTenths != 0 {
			t.Errorf("%s: LapBonusTenths = %d, want 0", c.Key, c.LapBonusTenths)
		}
	}
}

func TestByTileHoldsOnlyStoneBlocks(t *testing.T) {
	tables := loadRealTables(t)
	// The Pyramid has 20 stone-block tiles (4 groups x 5).
	if len(tables.ByTile) != 20 {
		t.Errorf("ByTile entries = %d, want 20", len(tables.ByTile))
	}
	for tile, entries := range tables.ByTile {
		for _, o := range entries {
			if len(o.ObjectIDs) != 0 || o.NPCName != "" {
				t.Errorf("ByTile[%v] holds an object/NPC entry (%v)", tile, o.ObjectIDs)
			}
			if o.Index != 0 {
				t.Errorf("ByTile[%v] index = %d, want 0 (stone blocks)", tile, o.Index)
			}
		}
	}
	// Barbarian walls and Prifddinas portals have At tiles but
	// must NOT be tile obstacles.
	for _, tile := range []game.Location{
		{X: 2536, Y: 3553, Z: 0}, {X: 2539, Y: 3553, Z: 0}, {X: 2542, Y: 3553, Z: 0},
	} {
		if _, ok := tables.ByTile[tile]; ok {
			t.Errorf("ByTile holds Barbarian wall tile %v", tile)
		}
	}
}

func TestCompiledShortcutsAtLoad(t *testing.T) {
	tables := loadRealTables(t)
	if tables.ShortcutCompileErr != nil {
		t.Fatalf("ShortcutCompileErr = %v", tables.ShortcutCompileErr)
	}
	if len(tables.CompiledShortcuts) != 322 {
		t.Errorf("CompiledShortcuts = %d, want 322", len(tables.CompiledShortcuts))
	}
	for _, s := range tables.Shortcuts {
		if tables.CompiledShortcuts[s] == nil {
			t.Errorf("no compiled form for %q", s.Name)
		}
	}
}

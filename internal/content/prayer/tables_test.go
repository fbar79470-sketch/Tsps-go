// Prayer table tests: the transcribed rows resolve against
// the real rev-242 cache, and the ground-only bones carry
// Bury as ground option 3.
package prayer

import (
	"testing"

	"osrs-go-server/internal/cache"
)

// ---- load-proven tables (real rev-242 cache) ----

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

// loadRealTables loads the tables against the real rev-242
// cache, skipping when the seed cache is absent (the mining
// tables_test.go precedent).
func loadRealTables(t *testing.T) (*Tables, *cache.CacheDefinitions) {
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
	tables, err := LoadFromCache(defs)
	if err != nil {
		t.Fatalf("LoadFromCache: %v", err)
	}
	return tables, defs
}

// fixtureResolver maps every transcribed gameval to a
// deterministic fake id (bones 1000+, ashes 2000+), with a
// separate range per kind (the woodcutting fixture
// precedent). No live cache is involved.
type fixtureResolver struct{ ids map[string]int }

func (r fixtureResolver) ObjID(name string) (int, bool, error) {
	id, ok := r.ids[name]
	return id, ok, nil
}

func newFixtureResolver() fixtureResolver {
	ids := make(map[string]int, len(boneRows)+len(ashRows))
	for i, row := range boneRows {
		ids[row.Obj] = 1000 + i
	}
	for i, row := range ashRows {
		ids[row.Obj] = 2000 + i
	}
	return fixtureResolver{ids: ids}
}

// fixtureID returns the fixture id for a gameval.
func fixtureID(obj string) int {
	return newFixtureResolver().ids[obj]
}

// loadFixtureTables loads the tables over the fixture
// resolver.
func loadFixtureTables(t *testing.T) *Tables {
	t.Helper()
	tables, err := Load(newFixtureResolver())
	if err != nil {
		t.Fatalf("Load(fixture) = %v", err)
	}
	return tables
}

func TestBoneRowCount(t *testing.T) {
	if len(boneRows) != 37 {
		t.Errorf("bone rows = %d, want 37 (bones.json:4-40)", len(boneRows))
	}
	if len(ashRows) != 5 {
		t.Errorf("ash rows = %d, want 5 (ashes.json:4-8)", len(ashRows))
	}
}

func TestLoadFromCacheReal(t *testing.T) {
	tables, defs := loadRealTables(t)
	if len(tables.Bones) != 37 {
		t.Errorf("bones = %d, want 37", len(tables.Bones))
	}
	if len(tables.Ashes) != 5 {
		t.Errorf("ashes = %d, want 5", len(tables.Ashes))
	}
	// Spot values against the JSON: bones 4.5 XP / restore 1,
	// superior dragon bones 150 XP / restore 5 / level 70,
	// bat bones 5.3 XP, dorgesh bones 15.1 XP and uncrushable.
	checks := []struct {
		obj     string
		xp      int
		restore int
		level   int
	}{
		{"bones", 45, 1, 0},
		{"bat_bones", 53, 1, 0},
		{"big_bones", 150, 2, 0},
		{"dorgesh_construction_bone", 151, 0, 0},
		{"dragon_bones", 720, 4, 0},
		{"dragon_bones_superior", 1500, 5, 70},
	}
	for _, want := range checks {
		id, ok, err := defs.GetObjId(want.obj)
		if err != nil || !ok {
			t.Fatalf("GetObjId(%q) = %d, %v, %v", want.obj, id, ok, err)
		}
		row := tables.BoneFor(id)
		if row == nil {
			t.Errorf("BoneFor(%q id %d) = nil", want.obj, id)
			continue
		}
		if row.XPTenths != want.xp || row.Restore != want.restore || row.Level != want.level {
			t.Errorf("%q = %+v, want xp %d restore %d level %d", want.obj, row, want.xp, want.restore, want.level)
		}
	}
	// Ash spot values: fiendish 10, infernal 110.
	for _, want := range []struct {
		obj string
		xp  int
	}{{"fiendish_ashes", 100}, {"vile_ashes", 250}, {"infernal_ashes", 1100}} {
		id, ok, err := defs.GetObjId(want.obj)
		if err != nil || !ok {
			t.Fatalf("GetObjId(%q) = %d, %v, %v", want.obj, id, ok, err)
		}
		row := tables.AshFor(id)
		if row == nil {
			t.Errorf("AshFor(%q id %d) = nil", want.obj, id)
			continue
		}
		if row.XPTenths != want.xp {
			t.Errorf("%q xp = %d, want %d", want.obj, row.XPTenths, want.xp)
		}
	}
	// Every bone and ash id is distinct and positive.
	seen := make(map[int]string)
	for id, row := range tables.Bones {
		if id <= 0 {
			t.Errorf("bone %q resolved to id %d", row.Obj, id)
		}
		if prev, dup := seen[id]; dup {
			t.Errorf("id %d shared by %q and %q", id, prev, row.Obj)
		}
		seen[id] = row.Obj
	}
	for id, row := range tables.Ashes {
		if id <= 0 {
			t.Errorf("ash %q resolved to id %d", row.Obj, id)
		}
		if prev, dup := seen[id]; dup {
			t.Errorf("id %d shared by %q and %q", id, prev, row.Obj)
		}
		seen[id] = row.Obj
	}
	// Ground-only rows: exactly bull and giant bones.
	ids := tables.GroundOnlyBoneIDs()
	if len(ids) != 2 {
		t.Fatalf("ground-only ids = %v, want 2", ids)
	}
	for _, obj := range []string{"bull_bones", "giant_bones"} {
		id, _, _ := defs.GetObjId(obj)
		found := false
		for _, got := range ids {
			if got == id {
				found = true
			}
		}
		if !found {
			t.Errorf("ground-only ids %v lack %q (%d)", ids, obj, id)
		}
		if row := tables.BoneFor(id); row == nil || !row.GroundOnly {
			t.Errorf("BoneFor(%q) groundOnly = false", obj)
		}
		if row := tables.InventoryBoneFor(id); row != nil {
			t.Errorf("InventoryBoneFor(%q) = %+v, want nil", obj, row)
		}
	}
	// The no-crush rows are exactly the two dorgesh bones.
	for _, obj := range []string{"dorgesh_construction_bone", "dorgesh_construction_bone_curved"} {
		id, _, _ := defs.GetObjId(obj)
		if row := tables.BoneFor(id); row == nil || !row.NoCrush {
			t.Errorf("BoneFor(%q) NoCrush = false", obj)
		}
	}
	if id, _, _ := defs.GetObjId("bones"); tables.BoneFor(id).NoCrush {
		t.Errorf("BoneFor(bones) NoCrush = true, want false")
	}
	// Known ids cross-check the cache (bones is 526).
	if id, _, _ := defs.GetObjId("bones"); id != 526 {
		t.Errorf("GetObjId(bones) = %d, want 526", id)
	}
	// Ground-only bones carry Bury as ground option 3
	// (groundActions index 2); ordinary bones carry Take.
	for _, obj := range []string{"bull_bones", "giant_bones"} {
		id, _, _ := defs.GetObjId(obj)
		def := defs.GetItem(id)
		if def == nil {
			t.Fatalf("GetItem(%q id %d) = nil", obj, id)
		}
		if len(def.GroundActions) < 3 || def.GroundActions[2] != "Bury" {
			t.Errorf("%q groundActions = %v, want Bury at index 2", obj, def.GroundActions)
		}
	}
	id, _, _ := defs.GetObjId("bones")
	if def := defs.GetItem(id); def == nil || len(def.GroundActions) < 3 || def.GroundActions[2] != "Take" {
		t.Errorf("bones groundActions = %v, want Take at index 2", def.GroundActions)
	}
}

func TestLoadFixtureTables(t *testing.T) {
	tables := loadFixtureTables(t)
	if len(tables.Bones) != 37 || len(tables.Ashes) != 5 {
		t.Fatalf("fixture tables: bones %d ashes %d, want 37/5", len(tables.Bones), len(tables.Ashes))
	}
	if row := tables.BoneFor(fixtureID("dragon_bones_superior")); row == nil || row.Level != 70 || row.XPTenths != 1500 {
		t.Errorf("superior row = %+v, want level 70 xp 1500", row)
	}
	if row := tables.InventoryBoneFor(fixtureID("bull_bones")); row != nil {
		t.Errorf("fixture InventoryBoneFor(bull_bones) = %+v, want nil", row)
	}
	if got := tables.GroundOnlyBoneIDs(); len(got) != 2 || got[0] != fixtureID("bull_bones") || got[1] != fixtureID("giant_bones") {
		t.Errorf("fixture ground-only ids = %v", got)
	}
}

func TestLoadUnknownGamevalFailsClosed(t *testing.T) {
	r := newFixtureResolver()
	delete(r.ids, "bones")
	if _, err := Load(r); err == nil {
		t.Error("Load with a missing gameval = nil error, want a failure naming bones")
	}
	if _, err := Load(nil); err == nil {
		t.Error("Load(nil) = nil error, want a failure")
	}
	if _, err := LoadFromCache(nil); err == nil {
		t.Error("LoadFromCache(nil) = nil error, want a failure")
	}
}

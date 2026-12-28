// Ectofuntus table tests: the transcribed rows resolve
// against the real rev-242 cache, and the bone links
// round-trip onto the bonemeal rows.
package ectofuntus

import (
	"testing"

	"osrs-go-server/internal/cache"
)

// ---- load-proven tables (real rev-242 cache) ----

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

// loadRealTables loads the tables against the real rev-242
// cache, skipping when the seed cache is absent (the
// prayer tables_test.go precedent).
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

func TestRowCounts(t *testing.T) {
	if len(bonemealRows) != 31 {
		t.Errorf("bonemeal rows = %d, want 31 (bones.json:44-74)", len(bonemealRows))
	}
	if len(boneLinks) != 35 {
		t.Errorf("bone links = %d, want 35 (bones.json:4-40 minus ground-only)", len(boneLinks))
	}
}

// TestRoundTripLinks: every bone link lands on a bonemeal
// row, the three many-to-one pots carry their bones, and
// the ground-only bones have no mapping (the TS test's
// ground-only case).
func TestRoundTripLinks(t *testing.T) {
	tables := loadFixtureTables(t)
	if len(tables.Bonemeal) != 31 {
		t.Errorf("bonemeal pots = %d, want 31", len(tables.Bonemeal))
	}
	if len(tables.BoneToPot) != 35 {
		t.Errorf("bone links = %d, want 35", len(tables.BoneToPot))
	}
	for boneID, potID := range tables.BoneToPot {
		if tables.WorshipFor(potID) == nil {
			t.Errorf("bone %d links to pot %d with no worship row", boneID, potID)
		}
	}
	bigPot := fixtureID("pot_bonemeal_big")
	for _, bone := range []string{"big_bones", "dorgesh_construction_bone", "dorgesh_construction_bone_curved"} {
		if got := tables.BonemealFor(fixtureID(bone)); got != bigPot {
			t.Errorf("BonemealFor(%s) = %d, want big pot %d", bone, got, bigPot)
		}
	}
	if got := tables.BonemealFor(fixtureID("babywyrm_bones")); got != fixtureID("pot_bonemeal_babydragon") {
		t.Errorf("babywyrm pot = %d, want babydragon pot", got)
	}
	if got := tables.BonemealFor(fixtureID("strykewyrm_bones")); got != fixtureID("pot_bonemeal_wyrm") {
		t.Errorf("strykewyrm pot = %d, want wyrm pot", got)
	}
	for _, groundOnly := range []string{"bull_bones", "giant_bones"} {
		if got := tables.BonemealFor(fixtureID(groundOnly)); got != 0 {
			t.Errorf("BonemealFor(%s) = %d, want 0 (ground-only)", groundOnly, got)
		}
	}
	// Spot XP/level values against the JSON.
	if row := tables.WorshipFor(fixtureID("pot_bonemeal_bat")); row == nil || row.XPTenths != 212 {
		t.Errorf("bat row = %+v, want 212 tenths", row)
	}
	if row := tables.WorshipFor(fixtureID("pot_bonemeal_dragon_superior")); row == nil || row.XPTenths != 6000 || row.Level != 70 {
		t.Errorf("superior row = %+v, want 6000 tenths level 70", row)
	}
	if row := tables.WorshipFor(fixtureID("pot_bonemeal")); row == nil || row.XPTenths != 180 || row.Level != 0 {
		t.Errorf("plain row = %+v, want 180 tenths level 0", row)
	}
}

// TestLoadFailsClosed: an unresolved gameval fails Load
// with the name listed.
func TestLoadFailsClosed(t *testing.T) {
	r := newFixtureResolver()
	delete(r.seqs, "ahoy_prayer")
	delete(r.locs, "ahoy_grinder_chute")
	tables, err := Load(r)
	if err == nil {
		t.Fatalf("Load with missing gamevals = %v, want error", tables)
	}
	if tables != nil {
		t.Errorf("Load tables = %v, want nil on failure", tables)
	}
}

// TestLoadFromCacheReal: the tables resolve against the
// rev-242 cache, with the coordinator-probed ids.
func TestLoadFromCacheReal(t *testing.T) {
	tables, defs := loadRealTables(t)
	if len(tables.Bonemeal) != 31 {
		t.Errorf("bonemeal pots = %d, want 31", len(tables.Bonemeal))
	}
	if len(tables.BoneToPot) != 35 {
		t.Errorf("bone links = %d, want 35", len(tables.BoneToPot))
	}
	// Coordinator probe facts (rev 242).
	checks := []struct {
		what string
		got  int
		want int
	}{
		{"ahoy_bone_dump", tables.SeqBoneDump, 1649},
		{"ahoy_bone_grind", tables.SeqBoneGrind, 1648},
		{"ahoy_fillbucket_bonedust", tables.SeqFillBonedust, 1650},
		{"ahoy_prayer", tables.SeqPrayer, 1651},
		{"ahoy_ecto_teleport", tables.SeqEctoTeleport, 878},
		{"quest_ahoy_human_filling_bucket", tables.SeqFillingBucket, 4471},
		{"human_pickupfloor", tables.SeqPickupFloor, 827},
		{"ectophial_pour_spotanim", tables.SpotanimPour, 1273},
		{"ahoy_ectotokens_base", tables.VarbitTokensBase, 4769},
		{"ahoy_ectotokens_more", tables.VarbitTokensMore, 5671},
		{"ahoy_grinder_status", tables.VarbitGrinderStatus, 210},
		{"busy", tables.VarbitBusy, 12393},
		{"ahoy_ectofuntus", tables.LocEctofuntus, 16648},
		{"ahoy_grinder_loader", tables.LocLoader, 16654},
		{"ahoy_grinder_handle", tables.LocGrinderHandle, 16655},
		{"ahoy_grinder_chute", tables.LocBin, 16656},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d", c.what, c.got, c.want)
		}
	}
	if len(tables.ZealotPieces) != 4 {
		t.Errorf("zealot pieces = %v, want 4", tables.ZealotPieces)
	}
	// Real-cache round trip: big bones grind to the big
	// pot; the ground-only bones map nowhere.
	bigBones, ok, err := defs.GetObjId("big_bones")
	if err != nil || !ok {
		t.Fatalf("GetObjId(big_bones) = %d, %v, %v", bigBones, ok, err)
	}
	bigPot, ok, err := defs.GetObjId("pot_bonemeal_big")
	if err != nil || !ok {
		t.Fatalf("GetObjId(pot_bonemeal_big) = %d, %v, %v", bigPot, ok, err)
	}
	if got := tables.BonemealFor(bigBones); got != bigPot {
		t.Errorf("real BonemealFor(big_bones) = %d, want %d", got, bigPot)
	}
	for _, groundOnly := range []string{"bull_bones", "giant_bones"} {
		id, ok, err := defs.GetObjId(groundOnly)
		if err != nil || !ok {
			t.Fatalf("GetObjId(%s) = %d, %v, %v", groundOnly, id, ok, err)
		}
		if got := tables.BonemealFor(id); got != 0 {
			t.Errorf("real BonemealFor(%s) = %d, want 0", groundOnly, got)
		}
	}
}

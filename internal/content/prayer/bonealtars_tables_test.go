// BoneAltars table tests: the transcribed bone-altars.json
// values round-trip against the JSON's, resolve over a
// fixture resolver, fail closed on unknown gamevals, and
// resolve to the coordinator-probed ids in the real rev-242
// cache (seq 3705, spotanim 624, chaosaltar 411, Zealot's
// robes 25434/25436/25438/25440).
package prayer

import (
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// baFixtureResolver maps the BoneAltars gamevals to
// deterministic fake ids, one range per kind.
type baFixtureResolver struct {
	seq      map[string]int
	spotanim map[string]int
	loc      map[string]int
	obj      map[string]int
}

func (r baFixtureResolver) SeqID(name string) (int, bool, error) {
	id, ok := r.seq[name]
	return id, ok, nil
}
func (r baFixtureResolver) SpotanimID(name string) (int, bool, error) {
	id, ok := r.spotanim[name]
	return id, ok, nil
}
func (r baFixtureResolver) LocID(name string) (int, bool, error) {
	id, ok := r.loc[name]
	return id, ok, nil
}
func (r baFixtureResolver) ObjID(name string) (int, bool, error) {
	id, ok := r.obj[name]
	return id, ok, nil
}

const (
	baFixtureSeqID      = 9001
	baFixtureSpotanimID = 9002
	baFixtureChaosLocID = 7001
)

func newBAFixtureResolver() baFixtureResolver {
	obj := make(map[string]int, len(boneAltarsZealotPieces))
	for i, piece := range boneAltarsZealotPieces {
		obj[piece] = 8001 + i
	}
	return baFixtureResolver{
		seq:      map[string]int{boneAltarsSeqGameval: baFixtureSeqID},
		spotanim: map[string]int{boneAltarsSpotanimGameval: baFixtureSpotanimID},
		loc:      map[string]int{"chaosaltar": baFixtureChaosLocID},
		obj:      obj,
	}
}

func baFixtureZealotID(piece string) int {
	return newBAFixtureResolver().obj[piece]
}

// loadBAFixtureTables loads the BoneAltars tables over the
// fixture resolver.
func loadBAFixtureTables(t *testing.T) *BoneAltarsTables {
	t.Helper()
	tables, err := LoadBoneAltars(newBAFixtureResolver())
	if err != nil {
		t.Fatalf("LoadBoneAltars(fixture) = %v", err)
	}
	return tables
}

// TestBoneAltarsTranscriptionRoundTrip pins every
// transcribed value to bone-altars.json's (lines 3-21) and
// the set text to BoneAltars.plugin.js:81-82.
func TestBoneAltarsTranscriptionRoundTrip(t *testing.T) {
	if boneAltarsSeqGameval != "human_bone_sacrifice" {
		t.Errorf("seq gameval = %q, want human_bone_sacrifice (bone-altars.json:3)", boneAltarsSeqGameval)
	}
	if boneAltarsSpotanimGameval != "poh_bone_sacrifice" {
		t.Errorf("spotanim gameval = %q, want poh_bone_sacrifice (bone-altars.json:4)", boneAltarsSpotanimGameval)
	}
	if boneAltarsSoundID != 958 {
		t.Errorf("sound = %d, want 958 (bone-altars.json:5)", boneAltarsSoundID)
	}
	if boneAltarsIntervalTicks != 4 {
		t.Errorf("intervalTicks = %d, want 4 (bone-altars.json:6)", boneAltarsIntervalTicks)
	}
	if boneAltarsMessage != "The gods accept your offering." {
		t.Errorf("message = %q (bone-altars.json:7)", boneAltarsMessage)
	}
	wantPieces := []string{"shades_prayer_helm", "shades_prayer_top", "shades_prayer_bottom", "shades_prayer_boots"}
	if len(boneAltarsZealotPieces) != len(wantPieces) {
		t.Fatalf("zealot pieces = %v, want %v (bone-altars.json:9)", boneAltarsZealotPieces, wantPieces)
	}
	for i, want := range wantPieces {
		if boneAltarsZealotPieces[i] != want {
			t.Errorf("zealot piece %d = %q, want %q", i, boneAltarsZealotPieces[i], want)
		}
	}
	if boneAltarsZealotChancePerPiece != 0.0125 {
		t.Errorf("chancePerPiece = %v, want 0.0125 (bone-altars.json:10)", boneAltarsZealotChancePerPiece)
	}
	if zealotSetText != 27 {
		t.Errorf("zealot set text = %d, want 27 (BoneAltars.plugin.js:82)", zealotSetText)
	}
	if len(boneAltarsAltarRows) != 1 {
		t.Fatalf("altar rows = %d, want 1 (bone-altars.json:12-22)", len(boneAltarsAltarRows))
	}
	row := boneAltarsAltarRows[0]
	want := boneAltarsAltarRow{
		Name: "Chaos altar", Loc: "chaosaltar",
		X: 2947, Y: 3820, Z: 0,
		XPScale: 3.5, SpareChance: 0.5,
		SpareMessage: "The Dark Lord spares your sacrifice but still rewards you for your efforts.",
	}
	if row != want {
		t.Errorf("altar row = %+v, want %+v (bone-altars.json:13-21)", row, want)
	}
}

func TestLoadBoneAltarsFixture(t *testing.T) {
	tables := loadBAFixtureTables(t)
	if tables.SeqID != baFixtureSeqID || tables.SpotanimID != baFixtureSpotanimID {
		t.Errorf("seq/spotanim = %d/%d, want %d/%d", tables.SeqID, tables.SpotanimID, baFixtureSeqID, baFixtureSpotanimID)
	}
	if tables.SoundID != 958 || tables.IntervalTicks != 4 || tables.Message != boneAltarsMessage {
		t.Errorf("sound/interval/message = %d/%d/%q", tables.SoundID, tables.IntervalTicks, tables.Message)
	}
	if tables.ZealotPieceCount != 4 || len(tables.ZealotIDs) != 4 || tables.ZealotChancePerPiece != 0.0125 {
		t.Errorf("zealot = %d pieces, %d ids, %v chance", tables.ZealotPieceCount, len(tables.ZealotIDs), tables.ZealotChancePerPiece)
	}
	for _, piece := range boneAltarsZealotPieces {
		if !tables.ZealotIDs[baFixtureZealotID(piece)] {
			t.Errorf("ZealotIDs lacks %q", piece)
		}
	}
	// The Chaos altar matches strictly on loc id + tile
	// (bone-altars.test.cjs "only the Chaos Temple's altar
	// takes bones").
	chaos := game.Location{X: 2947, Y: 3820, Z: 0}
	altar := tables.altarAt(baFixtureChaosLocID, chaos)
	if altar == nil {
		t.Fatal("altarAt(chaosaltar, 2947,3820,0) = nil")
	}
	if altar.SpareChance != 0.5 || altar.SpareMessage != boneAltarsAltarRows[0].SpareMessage {
		t.Errorf("chaos altar spare = %v/%q", altar.SpareChance, altar.SpareMessage)
	}
	blessing := altar.Blessing(&BoneRow{Obj: "bones", XPTenths: 45})
	if blessing == nil || blessing.Scale != 3.5 || blessing.Message != boneAltarsMessage {
		t.Errorf("chaos blessing = %+v, want scale 3.5 + the file message", blessing)
	}
	// The same altar elsewhere (the Wilderness chaos temple
	// at 3239, 3608) does not take bones; neither does
	// another loc at the Chaos tile, nor the Chaos loc on
	// another plane.
	if got := tables.altarAt(baFixtureChaosLocID, game.Location{X: 3239, Y: 3608, Z: 0}); got != nil {
		t.Error("altarAt(chaosaltar, 3239,3608,0) should be nil")
	}
	if got := tables.altarAt(baFixtureChaosLocID+1, chaos); got != nil {
		t.Error("altarAt(other loc, chaos tile) should be nil")
	}
	if got := tables.altarAt(baFixtureChaosLocID, game.Location{X: 2947, Y: 3820, Z: 1}); got != nil {
		t.Error("altarAt(chaosaltar, z=1) should be nil")
	}
	var nilTables *BoneAltarsTables
	if got := nilTables.altarAt(baFixtureChaosLocID, chaos); got != nil {
		t.Error("nil tables altarAt should be nil")
	}
}

func TestLoadBoneAltarsUnknownFailsClosed(t *testing.T) {
	r := newBAFixtureResolver()
	delete(r.seq, boneAltarsSeqGameval)
	if _, err := LoadBoneAltars(r); err == nil {
		t.Error("LoadBoneAltars with a missing seq = nil error, want a failure")
	}
	r = newBAFixtureResolver()
	delete(r.loc, "chaosaltar")
	if _, err := LoadBoneAltars(r); err == nil {
		t.Error("LoadBoneAltars with a missing loc = nil error, want a failure")
	}
	if _, err := LoadBoneAltars(nil); err == nil {
		t.Error("LoadBoneAltars(nil) = nil error, want a failure")
	}
	if _, err := LoadBoneAltarsFromCache(nil); err == nil {
		t.Error("LoadBoneAltarsFromCache(nil) = nil error, want a failure")
	}
}

// TestLoadBoneAltarsFromCacheReal resolves the tables
// against the real rev-242 cache and pins the
// coordinator-probed ids. The store stays open until the
// test ends (the construction c1LoadTables shape): the
// seq/spotanim/loc gameval lookups read the store lazily,
// unlike the obj index loadRealTables relies on.
func TestLoadBoneAltarsFromCacheReal(t *testing.T) {
	store, err := cache.OpenStore(seedCachePath)
	if err != nil {
		t.Skipf("seed cache absent (%v)", err)
	}
	t.Cleanup(func() { store.Close() })
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{
		Name: "osrs-242_2026-11-03", Game: cache.GameOldschool,
		Environment: "live", Revision: 242, Timestamp: "2026-11-03",
	}, store)
	if err != nil {
		t.Fatalf("NewCacheDefinitionsFromStore: %v", err)
	}
	tables, err := LoadBoneAltarsFromCache(defs)
	if err != nil {
		t.Fatalf("LoadBoneAltarsFromCache: %v", err)
	}
	if tables.SeqID != 3705 {
		t.Errorf("SeqID = %d, want 3705 (human_bone_sacrifice)", tables.SeqID)
	}
	if tables.SpotanimID != 624 {
		t.Errorf("SpotanimID = %d, want 624 (poh_bone_sacrifice)", tables.SpotanimID)
	}
	if len(tables.Altars) != 1 || tables.Altars[0].id != 411 {
		t.Errorf("altars = %+v, want one altar with loc id 411 (chaosaltar)", tables.Altars)
	}
	wantZealot := map[int]bool{25434: true, 25436: true, 25438: true, 25440: true}
	if len(tables.ZealotIDs) != len(wantZealot) {
		t.Fatalf("ZealotIDs = %v, want %v", tables.ZealotIDs, wantZealot)
	}
	for id := range wantZealot {
		if !tables.ZealotIDs[id] {
			t.Errorf("ZealotIDs = %v, want %v", tables.ZealotIDs, wantZealot)
		}
	}
	// Every piece resolves to a distinct positive id.
	seen := make(map[int]string)
	for _, piece := range boneAltarsZealotPieces {
		id, ok, err := defs.GetObjId(piece)
		if err != nil || !ok || id <= 0 {
			t.Fatalf("GetObjId(%q) = %d, %v, %v", piece, id, ok, err)
		}
		if prev, dup := seen[id]; dup {
			t.Errorf("zealot id %d shared by %q and %q", id, prev, piece)
		}
		seen[id] = piece
	}
}

// Quest metadata tests: name normalization, the native
// index parent walk, and the real rev-242 table.
package quests

import (
	"testing"

	"osrs-go-server/internal/cache"
)

func TestNormalizeNames(t *testing.T) {
	if got := normalizeQuestName("Doric's Quest"); got != "doricsquest" {
		t.Fatalf("normalize = %q", got)
	}
	if got := plainQuestName("The Grand Tree"); got != "grand tree" {
		t.Fatalf("plain = %q", got)
	}
	if got := plainQuestName("Another Slice of H.A.M."); got != "another slice of h a m" {
		t.Fatalf("plain punctuation = %q", got)
	}
	if got := plainQuestName("  Recipe   for Disaster "); got != "recipe for disaster" {
		t.Fatalf("plain spaces = %q", got)
	}
}

func TestNativeIndexParentWalk(t *testing.T) {
	h := newHarness(t)
	meta := fixtureMetadata()
	index := meta.NativeIndex(h.rt.quests)
	// Doric's row and its subquest row both resolve to
	// Doric's Quest (parent walk).
	quest := h.dorics(t)
	if index[11] != quest {
		t.Fatalf("index[11] = %v, want Doric's Quest", index[11])
	}
	if index[14] != quest {
		t.Fatalf("index[14] (subquest) = %v, want Doric's Quest", index[14])
	}
	if _, ok := index[13]; ok {
		t.Fatal("miniquest row resolved to a quest")
	}
	if got := meta.RowByCacheID(11); got == nil || got.DisplayName != "Doric's Quest" {
		t.Fatalf("RowByCacheID(11) = %+v", got)
	}
	if got := meta.RowByCacheID(-1); got != nil {
		t.Fatal("RowByCacheID(-1) resolved")
	}
	if got := meta.RowForQuest("Doric's Quest"); got == nil || got.RowID != 100 {
		t.Fatalf("RowForQuest = %+v", got)
	}
	if max, ok := meta.MaxID(); !ok || max != 14 {
		t.Fatalf("MaxID = %d,%v want 14,true", max, ok)
	}
	// A parent cycle does not loop forever.
	cycle := fixtureMetadata()
	cycle.rows = append(cycle.rows, &Row{RowID: 300, ID: 40, DisplayName: "Cycle A", ParentQuest: []int{301}})
	cycle.rows = append(cycle.rows, &Row{RowID: 301, ID: 41, DisplayName: "Cycle B", ParentQuest: []int{300}})
	cycle.byRowID[300] = cycle.rows[len(cycle.rows)-2]
	cycle.byRowID[301] = cycle.rows[len(cycle.rows)-1]
	if _, ok := cycle.NativeIndex(h.rt.quests)[40]; ok {
		t.Fatal("cycle row resolved")
	}
}

// TestMetadataRealCache spot-checks the loader against
// the real rev-242 cache (the seed cache the smoke
// harness uses). It skips when the seed cache is absent.
func TestMetadataRealCache(t *testing.T) {
	const seedCache = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"
	store, err := cache.OpenStore(seedCache)
	if err != nil {
		t.Skipf("seed cache absent (%v)", err)
	}
	defer store.Close()
	defs, err := cache.NewCacheDefinitionsFromStore(cacheInfo242(t), store)
	if err != nil {
		t.Fatal(err)
	}
	meta, err := LoadMetadata(defs)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(meta.Rows()); got != 219 {
		t.Fatalf("rows = %d, want 219", got)
	}
	if max, ok := meta.MaxID(); !ok || max != 219 {
		t.Fatalf("MaxID = %d,%v want 219,true", max, ok)
	}
	doric := meta.RowForQuest("Doric's Quest")
	if doric == nil {
		t.Fatal("Doric's Quest row missing")
	}
	if doric.ID != 11 || !doric.EndStatePresent || doric.EndState != 100 ||
		doric.QuestPoints != 1 || doric.Type != 0 || doric.HasParent() ||
		!doric.StartCoordPresent || doric.StartCoord != 48369018 ||
		!doric.MapElementPresent || doric.MapElement != 726 || !doric.Released() {
		t.Fatalf("doric row = %+v", doric)
	}
	if got := meta.RowByCacheID(11); got != doric {
		t.Fatal("RowByCacheID(11) is not the Doric row")
	}
	// Header totals over released rows: QP total and the
	// main-quest count are stable cache facts at rev 242.
	main, totalQP := 0, 0
	for _, row := range meta.Rows() {
		if !row.Released() {
			continue
		}
		totalQP += row.QuestPoints
		if row.Type == 0 && !row.HasParent() {
			main++
		}
	}
	t.Logf("rev-242 header facts: main=%d totalQP=%d", main, totalQP)
	if main <= 0 || totalQP <= 0 {
		t.Fatalf("header facts main=%d totalQP=%d", main, totalQP)
	}
}

// cacheInfo242 mirrors the cache package's testInfo for
// the seed cache revision.
func cacheInfo242(t *testing.T) cache.CacheInfo {
	t.Helper()
	return cache.CacheInfo{
		Name:        "osrs-242_2026-11-03",
		Game:        cache.GameOldschool,
		Environment: "live",
		Revision:    242,
		Timestamp:   "2026-11-03",
	}
}

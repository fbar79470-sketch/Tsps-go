// PrayerUnlocks table tests: the transcribed scroll
// rows resolve against the real rev-242 cache to their
// cited ItemIdentifiers / literal ids, and the loader's
// fallback and fail-closed paths behave.
package prayerunlocks

import (
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// fixtureResolver maps gamevals to the cited ids
// (ItemIdentifiers constants and TS literal varbit /
// seq / spotanim numbers), written out independently of
// scrollDefs so the round-trip pins the transcription
// both ways.
type fixtureResolver struct {
	objs      map[string]int
	seqs      map[string]int
	spotanims map[string]int
	varbits   map[string]int
}

func (r fixtureResolver) ObjID(name string) (int, bool, error) {
	id, ok := r.objs[name]
	return id, ok, nil
}
func (r fixtureResolver) SeqID(name string) (int, bool, error) {
	id, ok := r.seqs[name]
	return id, ok, nil
}
func (r fixtureResolver) SpotanimID(name string) (int, bool, error) {
	id, ok := r.spotanims[name]
	return id, ok, nil
}
func (r fixtureResolver) VarbitID(name string) (int, bool, error) {
	id, ok := r.varbits[name]
	return id, ok, nil
}

func newFixtureResolver() fixtureResolver {
	return fixtureResolver{
		objs: map[string]int{
			"raids_prayerscroll_preserve": 21047,
			"raids_prayerscroll":          21034,
			"raids_prayerscroll_augury":   21079,
			"deadeye_prayer_scroll":       30626,
			"mystic_vigour_prayer_scroll": 30627,
		},
		seqs: map[string]int{
			"human_male_prayer_scroll_read_01_deadeye":       12019,
			"human_male_prayer_scroll_read_01_mystic_vigour": 12020,
		},
		spotanims: map[string]int{
			"vfx_human_prayer_scroll_read_01_deadeye":       3228,
			"vfx_human_prayer_scroll_read_02_mystic_vigour": 3229,
		},
		varbits: map[string]int{
			"prayer_preserve_unlocked":      5453,
			"prayer_rigour_unlocked":        5451,
			"prayer_augury_unlocked":        5452,
			"prayer_deadeye_unlocked":       16097,
			"prayer_mystic_vigour_unlocked": 16098,
			"kr_knightwaves_state":          3909,
		},
	}
}

func loadFixtureTables(t *testing.T) *Tables {
	t.Helper()
	tables, err := Load(newFixtureResolver())
	if err != nil {
		t.Fatalf("Load(fixture) = %v", err)
	}
	return tables
}

// expectedRows is the transcribed table written out in
// full (PrayerUnlocks.plugin.js:74-101 + constants
// :25-38), the round-trip target.
var expectedRows = []ScrollRow{
	{ItemID: 21047, ItemName: "Torn prayer scroll", Prayer: game.PrayerPreserve, Name: "Preserve", PromptLabel: "Preserve", Attribute: "prayer:preserve-unlocked", Varbit: 5453},
	{ItemID: 21034, ItemName: "Dexterous prayer scroll", Prayer: game.PrayerRigour, Name: "Rigour", PromptLabel: "Rigour", Attribute: "prayer:rigour-unlocked", Varbit: 5451},
	{ItemID: 21079, ItemName: "Arcane prayer scroll", Prayer: game.PrayerAugury, Name: "Augury", PromptLabel: "Augury", Attribute: "prayer:augury-unlocked", Varbit: 5452},
	{ItemID: 30626, ItemName: "Deadeye prayer scroll", Prayer: game.PrayerEagleEye, Name: "Deadeye", PromptLabel: "Deadeye", Attribute: "prayer:deadeye-unlocked", Varbit: 16097, Upgrades: true, ReadLevel: 62, Seq: 12019, Spotanim: 3228},
	{ItemID: 30627, ItemName: "Mystic vigour prayer scroll", Prayer: game.PrayerMysticMight, Name: "Mystic Vigour", PromptLabel: "Mystic vigour", Attribute: "prayer:mystic-vigour-unlocked", Varbit: 16098, Upgrades: true, ReadLevel: 63, Seq: 12020, Spotanim: 3229},
}

func TestScrollRowCount(t *testing.T) {
	if len(scrollDefs) != 5 {
		t.Errorf("scroll defs = %d, want 5 (PrayerUnlocks.plugin.js:74-101)", len(scrollDefs))
	}
	locking, upgrades := 0, 0
	for _, def := range scrollDefs {
		if def.upgrades {
			upgrades++
		} else {
			locking++
		}
	}
	if locking != 3 || upgrades != 2 {
		t.Errorf("locking/upgrades = %d/%d, want 3/2", locking, upgrades)
	}
}

func TestLoadRoundTrip(t *testing.T) {
	tables := loadFixtureTables(t)
	if len(tables.Fallbacks) != 0 {
		t.Errorf("fallbacks = %v, want none", tables.Fallbacks)
	}
	if tables.KnightWavesVarbit != 3909 {
		t.Errorf("KnightWavesVarbit = %d, want 3909", tables.KnightWavesVarbit)
	}
	if len(tables.Scrolls) != len(expectedRows) {
		t.Fatalf("rows = %d, want %d", len(tables.Scrolls), len(expectedRows))
	}
	for i, want := range expectedRows {
		if got := tables.Scrolls[i]; got != want {
			t.Errorf("row %d = %+v, want %+v", i, got, want)
		}
	}
	// Exact-id lookup: noted ids find nothing.
	if tables.ScrollFor(21035) != nil || tables.ScrollFor(21048) != nil || tables.ScrollFor(21080) != nil {
		t.Error("noted scroll ids resolved to rows, want nil (noted parity)")
	}
	if row := tables.ScrollFor(21034); row == nil || row.Name != "Rigour" {
		t.Errorf("ScrollFor(21034) = %v, want the Rigour row", row)
	}
	// Locking lookup: upgrades never lock their slot.
	if tables.LockingScroll(game.PrayerEagleEye) != nil || tables.LockingScroll(game.PrayerMysticMight) != nil {
		t.Error("upgrade slots have locking rows, want nil")
	}
	if tables.LockingScroll(game.PrayerZeal) != nil || tables.LockingScroll(game.PrayerChivalry) != nil {
		t.Error("Zeal/Chivalry have locking rows, want nil")
	}
	if row := tables.LockingScroll(game.PrayerAugury); row == nil || row.ItemID != 21079 {
		t.Errorf("LockingScroll(Augury) = %v, want item 21079", row)
	}
}

func TestLoadObjFallback(t *testing.T) {
	r := newFixtureResolver()
	delete(r.objs, "raids_prayerscroll")
	tables, err := Load(r)
	if err != nil {
		t.Fatalf("Load with a missing obj gameval = %v, want the ItemIdentifiers fallback", err)
	}
	if len(tables.Fallbacks) != 1 || tables.Fallbacks[0] != "raids_prayerscroll" {
		t.Errorf("fallbacks = %v, want [raids_prayerscroll]", tables.Fallbacks)
	}
	if row := tables.ScrollFor(21034); row == nil || row.Name != "Rigour" {
		t.Errorf("ScrollFor(21034) after fallback = %v, want the Rigour row", row)
	}
}

func TestLoadMissingFailsClosed(t *testing.T) {
	r := newFixtureResolver()
	delete(r.varbits, "prayer_rigour_unlocked")
	delete(r.seqs, "human_male_prayer_scroll_read_01_deadeye")
	delete(r.varbits, "kr_knightwaves_state")
	_, err := Load(r)
	if err == nil {
		t.Fatal("Load with missing varbit/seq gamevals succeeded, want fail-closed")
	}
	for _, name := range []string{"prayer_rigour_unlocked", "human_male_prayer_scroll_read_01_deadeye", "kr_knightwaves_state"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not list missing %q", err, name)
		}
	}
}

func TestLoadDuplicateItemFails(t *testing.T) {
	r := newFixtureResolver()
	r.objs["raids_prayerscroll_augury"] = 21034
	if _, err := Load(r); err == nil {
		t.Fatal("Load with two scrolls resolving to one item id succeeded, want failure")
	}
}

func TestDefaultTables(t *testing.T) {
	tables := defaultTables()
	if tables.KnightWavesVarbit != 3909 {
		t.Errorf("KnightWavesVarbit = %d, want 3909", tables.KnightWavesVarbit)
	}
	if len(tables.Scrolls) != len(expectedRows) {
		t.Fatalf("rows = %d, want %d", len(tables.Scrolls), len(expectedRows))
	}
	for i, want := range expectedRows {
		if got := tables.Scrolls[i]; got != want {
			t.Errorf("default row %d = %+v, want %+v", i, got, want)
		}
	}
}

// ---- load-proven tables (real rev-242 cache) ----

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

// loadRealTables loads the tables against the real
// rev-242 cache, skipping when the seed cache is absent
// (the prayer tables_test.go precedent).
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

func TestLoadFromCacheReal(t *testing.T) {
	tables, defs := loadRealTables(t)
	if len(tables.Fallbacks) != 0 {
		t.Errorf("fallbacks = %v, want none in rev 242 (every scroll gameval resolves)", tables.Fallbacks)
	}
	if len(tables.Scrolls) != len(expectedRows) {
		t.Fatalf("rows = %d, want %d", len(tables.Scrolls), len(expectedRows))
	}
	for i, want := range expectedRows {
		if got := tables.Scrolls[i]; got != want {
			t.Errorf("row %d = %+v, want %+v (gameval resolution must land on the cited ids)", i, got, want)
		}
	}
	// The cache display names and Read actions ground
	// the named registration + noted parity: every
	// scroll carries Read, its noted form (where one
	// exists) does not.
	for _, row := range tables.Scrolls {
		item := defs.GetItem(row.ItemID)
		if item == nil {
			t.Fatalf("GetItem(%d) = nil", row.ItemID)
		}
		if item.Name != row.ItemName {
			t.Errorf("item %d name = %q, want %q", row.ItemID, item.Name, row.ItemName)
		}
		if !hasAction(item.InventoryActions, "Read") {
			t.Errorf("item %d actions = %q, want Read present", row.ItemID, item.InventoryActions)
		}
		if item.Note > 0 && item.Note != row.ItemID {
			noted := defs.GetItem(item.Note)
			if noted == nil {
				t.Fatalf("GetItem(noted %d) = nil", item.Note)
			}
			if hasAction(noted.InventoryActions, "Read") {
				t.Errorf("noted item %d actions = %q, want no Read (noted parity)", item.Note, noted.InventoryActions)
			}
			if tables.ScrollFor(item.Note) != nil {
				t.Errorf("ScrollFor(noted %d) resolved, want nil", item.Note)
			}
		}
	}
}

func hasAction(actions []string, want string) bool {
	for _, action := range actions {
		if action == want {
			return true
		}
	}
	return false
}

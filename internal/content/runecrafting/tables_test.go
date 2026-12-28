package runecrafting

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"osrs-go-server/internal/cache"
)

// Tables tests: the transcribed tables round-tripped against
// the upstream sources (the Phase 33/54 precedent) —
// runecrafting-ruins.json and ourania-altar.json — plus
// load-proven resolution against the real rev-242 cache and
// pinned ids from the TS identifiers.

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

func dataDir() string {
	if dir := os.Getenv("TSPS_DATA_DIR"); dir != "" {
		return dir
	}
	return "/home/hatch/tsps-bfd81e3/server/plugins/skills/data"
}

// loadRealTables loads the tables against the real rev-242
// cache, skipping when the seed cache is absent (the
// farming tables_test.go precedent).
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

// ---- round-trip against the upstream JSONs ----

func TestRuinsRoundTrip(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(dataDir(), "runecrafting-ruins.json"))
	if err != nil {
		t.Skipf("upstream data absent (%v)", err)
	}
	var rows []ruinsRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("decode ruins json: %v", err)
	}
	if len(rows) != len(ruinsRows) {
		t.Fatalf("ruins rows: got %d, want %d", len(rows), len(ruinsRows))
	}
	for i, want := range rows {
		got := ruinsRows[i]
		if !reflect.DeepEqual(got, want) {
			t.Errorf("ruins row %d: got %+v, want %+v", i, got, want)
		}
	}
}

func TestOuraniaRoundTrip(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(dataDir(), "ourania-altar.json"))
	if err != nil {
		t.Skipf("upstream data absent (%v)", err)
	}
	var doc struct {
		Rolls  int            `json:"rolls"`
		Runes  []ouraniaRune  `json:"runes"`
		Levels []ouraniaLevel `json:"levels"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode ourania json: %v", err)
	}
	if doc.Rolls != ouraniaRolls {
		t.Errorf("rolls: got %d, want %d", doc.Rolls, ouraniaRolls)
	}
	if len(doc.Runes) != len(ouraniaRunes) {
		t.Fatalf("ourania runes: got %d, want %d", len(doc.Runes), len(ouraniaRunes))
	}
	for i, want := range doc.Runes {
		if got := ouraniaRunes[i]; got != want {
			t.Errorf("ourania rune %d: got %+v, want %+v", i, got, want)
		}
	}
	if len(doc.Levels) != len(ouraniaLevels) {
		t.Fatalf("ourania levels: got %d, want %d", len(doc.Levels), len(ouraniaLevels))
	}
	for i, want := range doc.Levels {
		got := ouraniaLevels[i]
		if got.Level != want.Level || len(got.Weights) != len(want.Weights) {
			t.Errorf("ourania level %d: got %+v, want %+v", i, got, want)
			continue
		}
		for j, w := range want.Weights {
			if got.Weights[j] != w {
				t.Errorf("ourania level %d weight %d: got %d, want %d", i, j, got.Weights[j], w)
			}
		}
	}
}

// ---- load-proven resolution + pinned ids ----

func TestLoadedTableCounts(t *testing.T) {
	tables, _ := loadRealTables(t)
	if got := len(tables.Altars); got != 15 {
		t.Errorf("altars: got %d, want 15", got)
	}
	if got := len(tables.Talismans); got != 12 {
		t.Errorf("talismans: got %d, want 12", got)
	}
	if got := len(tables.Ruins); got != 13 {
		t.Errorf("ruins: got %d, want 13", got)
	}
	if got := len(tables.ExitPortals); got != 12 {
		t.Errorf("exit portals: got %d, want 12", got)
	}
	if got := len(tables.RiftRunes); got != 13 {
		t.Errorf("rift runes: got %d, want 13", got)
	}
	if got := len(tables.AbyssObstacles); got != 6 {
		t.Errorf("abyss obstacles: got %d, want 6", got)
	}
	if got := len(tables.Pouches); got != 5 {
		t.Errorf("pouches: got %d, want 5", got)
	}
	if got := len(tables.Ourania.Runes); got != 14 {
		t.Errorf("ourania runes: got %d, want 14", got)
	}
	if got := len(tables.Ourania.Levels); got != 11 {
		t.Errorf("ourania levels: got %d, want 11", got)
	}
	if tables.Ourania.Rolls != 10000 {
		t.Errorf("ourania rolls: got %d, want 10000", tables.Ourania.Rolls)
	}
}

func TestPinnedIDs(t *testing.T) {
	tables, defs := loadRealTables(t)
	// Altar, portal, rift and obstacle object ids
	// (ObjectIdentifiers.ts).
	pinned := []struct {
		got, want int
		name      string
	}{
		{altarAir, 34760, "altarAir"}, {altarMind, 34761, "altarMind"},
		{altarWater, 34762, "altarWater"}, {altarEarth, 34763, "altarEarth"},
		{altarFire, 34764, "altarFire"}, {altarBody, 34765, "altarBody"},
		{altarCosmic, 34766, "altarCosmic"}, {altarLaw, 34767, "altarLaw"},
		{altarNature, 34768, "altarNature"}, {altarChaos, 34769, "altarChaos"},
		{altarDeath, 34770, "altarDeath"}, {altarAstral, 34771, "altarAstral"},
		{altarWrath, 34772, "altarWrath"}, {altarBlood, 43479, "altarBlood"},
		{bloodAltar, 27978, "bloodAltar"}, {darkAltar, 27979, "darkAltar"},
		{ouraniaAltar, 29631, "ouraniaAltar"}, {essenceMinePortal, 34825, "essenceMinePortal"},
	}
	for _, pin := range pinned {
		if pin.got != pin.want {
			t.Errorf("%s: got %d, want %d", pin.name, pin.got, pin.want)
		}
	}
	// Rune, essence and talisman item ids
	// (ItemIdentifiers.ts).
	if got := tables.runeByName("Air rune"); got != 556 {
		t.Errorf("air rune: got %d, want 556", got)
	}
	if got := tables.runeByName("Blood rune"); got != 565 {
		t.Errorf("blood rune: got %d, want 565", got)
	}
	if got := tables.runeByName("Wrath rune"); got != 21880 {
		t.Errorf("wrath rune: got %d, want 21880", got)
	}
	if tables.RuneEssence != 1436 {
		t.Errorf("rune essence: got %d, want 1436", tables.RuneEssence)
	}
	if tables.PureEssence != 7936 {
		t.Errorf("pure essence: got %d, want 7936", tables.PureEssence)
	}
	if tables.DaeyaltEssence != 24704 {
		t.Errorf("daeyalt essence: got %d, want 24704", tables.DaeyaltEssence)
	}
	if tables.GuardianEssence != 26879 {
		t.Errorf("guardian essence: got %d, want 26879", tables.GuardianEssence)
	}
	if tables.AbyssalNeedle != 26813 {
		t.Errorf("abyssal needle: got %d, want 26813", tables.AbyssalNeedle)
	}
	if tables.AbyssalLanternRedwood != 26848 {
		t.Errorf("redwood lantern: got %d, want 26848", tables.AbyssalLanternRedwood)
	}
	if tables.BindingNecklace != 5521 {
		t.Errorf("binding necklace: got %d, want 5521", tables.BindingNecklace)
	}
	if tables.Tinderbox != 590 {
		t.Errorf("tinderbox: got %d, want 590", tables.Tinderbox)
	}
	// Pouch item ids (gameval names).
	for i, want := range []int{5509, 5510, 5512, 5514, 26784} {
		if got := tables.Pouches[i].ItemID; got != want {
			t.Errorf("pouch %q item: got %d, want %d", tables.Pouches[i].Key, got, want)
		}
	}
	for i, want := range []int{0, 5511, 5513, 5515, 26786} {
		if got := tables.Pouches[i].DegradedID; got != want {
			t.Errorf("pouch %q degraded: got %d, want %d", tables.Pouches[i].Key, got, want)
		}
	}
	// Pouch varbits (gameval names, probed against the cache).
	for i, want := range []int{603, 604, 605, 606, 13682} {
		if got := tables.Pouches[i].Varbit; got != want {
			t.Errorf("pouch %q varbit: got %d, want %d", tables.Pouches[i].Key, got, want)
		}
	}
	for i, want := range []int{2088, 2089, 2090, 2091, 13684} {
		if got := tables.Pouches[i].TypeVarbit; got != want {
			t.Errorf("pouch %q type varbit: got %d, want %d", tables.Pouches[i].Key, got, want)
		}
	}
	if tables.Pouches[4].DecayVarbit != 13683 {
		t.Errorf("colossal decay varbit: got %d, want 13683", tables.Pouches[4].DecayVarbit)
	}
	if tables.BusyVarbit != 12393 {
		t.Errorf("busy varbit: got %d, want 12393", tables.BusyVarbit)
	}
	// Ruins transform varbits (rc_no_tally_required_*).
	for _, row := range tables.Ruins {
		def := defs.GetObject(row.RuinsID)
		if def == nil {
			t.Errorf("ruins %q: no cache definition", row.Name)
			continue
		}
		if row.Varbit != def.TransformVarbit {
			t.Errorf("ruins %q varbit: got %d, want %d", row.Name, row.Varbit, def.TransformVarbit)
		}
	}
	// Every ruins row resolves to a destination.
	for _, row := range tables.Ruins {
		if row.Destination == [3]int{} {
			t.Errorf("ruins %q: no destination", row.Name)
		}
	}
	// Wrath has a ruins-hold row (talisman 22118) but no
	// TALISMANS row: Locate and the talisman-name dispatch
	// never see it.
	if _, ok := tables.Talismans[22118]; ok {
		t.Error("wrath talisman must have no TALISMANS row")
	}
	if row := tables.RuinsByID[34824]; row == nil || row.TalismanID != 22118 {
		t.Errorf("wrath ruins: got %+v, want talisman 22118", row)
	}
	// Abyssal bracelets, most charges first.
	wantBracelets := []int{11095, 11097, 11099, 11101, 11103}
	for i, want := range wantBracelets {
		if got := tables.AbyssalBracelets[i]; got != want {
			t.Errorf("bracelet %d: got %d, want %d", i, got, want)
		}
	}
}

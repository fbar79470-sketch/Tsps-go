package farming

import (
	"encoding/json"
	"os"
	"sort"
	"testing"

	"osrs-go-server/internal/cache"
)

// Tables tests: the transcribed tables round-tripped against
// the upstream source (the Phase 33 precedent) —
// farming-data.json (rev 237) and geomancy-panels.json —
// plus load-proven resolution against the real rev-242 cache.

// ---- load-proven tables (real rev-242 cache) ----

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

const farmingDataPath = "/home/hatch/tsps-bfd81e3/server/plugins/skills/data/farming-data.json"
const geomancyPanelsPath = "/home/hatch/tsps-bfd81e3/server/plugins/skills/farming/data/geomancy-panels.json"

// loadRealTables loads the tables against the real rev-242 cache,
// skipping when the seed cache is absent (the thieving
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
	return LoadFromCache(defs), defs
}

func TestLoadedTableCounts(t *testing.T) {
	tables, _ := loadRealTables(t)
	if got := len(tables.Crops); got != 82 {
		t.Errorf("crops: got %d, want 82", got)
	}
	if got := len(tables.Patches); got != 110 {
		t.Errorf("patches: got %d, want 110", got)
	}
	if got := len(tables.Panels); got != 107 {
		t.Errorf("panels: got %d, want 107", got)
	}
	if got := len(tables.BelladonnaHandwear); got != 99 {
		t.Errorf("handwear: got %d, want 99", got)
	}
	if got := len(tables.Scenery); got != 40 {
		t.Errorf("scenery: got %d, want 40", got)
	}
	wantContracts := []int{7, 8, 4}
	if len(tables.Contracts) != len(wantContracts) {
		t.Fatalf("contract tiers: got %d, want %d", len(tables.Contracts), len(wantContracts))
	}
	for i, want := range wantContracts {
		if got := len(tables.Contracts[i]); got != want {
			t.Errorf("contracts tier %d: got %d rows, want %d", i, got, want)
		}
	}
	for name, table := range map[string][]SeedPack{
		"low": tables.SeedPackLow, "medium": tables.SeedPackMedium,
		"high": tables.SeedPackHigh, "herbs": tables.SeedPackHerbs,
	} {
		want := map[string]int{"low": 31, "medium": 19, "high": 14, "herbs": 11}[name]
		if got := len(table); got != want {
			t.Errorf("seed pack %s: got %d rows, want %d", name, got, want)
		}
	}
	if len(tables.TitheShop) < 15 {
		t.Errorf("tithe shop: got %d rows, want at least 15", len(tables.TitheShop))
	}
}

func TestLoadedTableSpotIDs(t *testing.T) {
	tables, _ := loadRealTables(t)
	checks := []struct {
		what string
		got  int
		want int
	}{
		{"seed vault loc", tables.LocID("kebos_farming_guild_seed_vault"), 26206},
		{"Otto npc", tables.NpcID("brut_otto"), 2914},
		{"Gricoller npc", tables.NpcID("hosidius_tithe_farmer"), 6920},
		{"Hespori npc", tables.NpcID("hespori"), 8583},
		{"seed_vault_category varbit", tables.VarbitID("seed_vault_category"), 8171},
		{"farmguild_contract_type varbit", tables.VarbitID("farmguild_contract_type"), 7963},
		{"seed_vault_selected_qty varp", tables.VarpID("seed_vault_selected_qty"), 2195},
		{"seed_vault inventory", tables.InventoryID("seed_vault"), 626},
		{"seed_box inventory", tables.InventoryID("seed_box"), 573},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("%s: got %d, want %d", check.what, check.got, check.want)
		}
	}
	if got := tables.ComponentID("seed_vault:obj_list"); got < 0 {
		t.Errorf("seed_vault:obj_list component unresolved")
	}
	if got := tables.ComponentID("hosidius_seedbox:seed_layer"); got < 0 {
		t.Errorf("hosidius_seedbox:seed_layer component unresolved")
	}
}

// TestPanelEnumOrder verifies the plan §6 residual: the
// geomancy panel index is the enum-1235 KEY for the panel's
// _back component uid — the keys are sparse (0..187 for 107
// panels), so the row position is not the index.
func TestPanelEnumOrder(t *testing.T) {
	tables, defs := loadRealTables(t)
	rows, err := defs.GetEnumValues(geomancyPanelEnum)
	if err != nil {
		t.Fatalf("GetEnumValues(1235): %v", err)
	}
	if len(rows) != len(tables.Panels) {
		t.Fatalf("enum 1235: got %d entries, want %d panels", len(rows), len(tables.Panels))
	}
	seen := map[int]string{}
	for _, panel := range tables.Panels {
		if panel.Index < 0 {
			t.Errorf("panel %s: Index unresolved (-1)", panel.Name)
			continue
		}
		if other, dup := seen[panel.Index]; dup {
			t.Errorf("panels %s and %s share enum index %d", panel.Name, other, panel.Index)
		}
		seen[panel.Index] = panel.Name
		back, ok, err := defs.GetComponentId("farming_view:" + panel.Name + "_back")
		if err != nil || !ok {
			t.Errorf("panel %s: _back component unresolved (%v)", panel.Name, err)
			continue
		}
		if numInt(rows[panel.Index]) != back {
			t.Errorf("panel %s: enum[%d] = %v, want _back %d", panel.Name, panel.Index, rows[panel.Index], back)
		}
		if panel.Picture < 0 {
			t.Errorf("panel %s: _pic component unresolved", panel.Name)
		}
		if panel.Patch == nil {
			t.Errorf("panel %s: no patch at its origin tile", panel.Name)
		}
	}
}

func TestLoadedCropSpotChecks(t *testing.T) {
	tables, _ := loadRealTables(t)
	potato := tables.Crops["POTATO"]
	if potato == nil {
		t.Fatal("POTATO crop missing")
	}
	if potato.Level != 1 || potato.SeedCount != 3 || potato.Minutes != 10 || potato.Stages != 4 {
		t.Errorf("POTATO: level %d seedCount %d minutes %d stages %d, want 1/3/10/4",
			potato.Level, potato.SeedCount, potato.Minutes, potato.Stages)
	}
	if potato.Seed != tables.ItemID("Potato seed") {
		t.Errorf("POTATO seed: got %d, want ItemID(Potato seed)", potato.Seed)
	}
	if potato.Produce != tables.ItemID("Potato") {
		t.Errorf("POTATO produce: got %d, want ItemID(Potato)", potato.Produce)
	}
	oak := tables.Crops["OAK"]
	if oak == nil {
		t.Fatal("OAK crop missing")
	}
	// Live-found (Phase 57): CropBySeed must find a tree by
	// its SEED (Acorn 5312), not just by its sapling — the
	// pot lookup scans crops by c.seed (TS Services 291).
	// The Seeds map holds saplings only, so the fallback
	// scan in CropBySeed carries the tree seeds.
	if got := tables.CropBySeed(tables.ItemID("Acorn")); got == nil || got.Key != "OAK" {
		t.Errorf("CropBySeed(Acorn): got %v, want OAK", got)
	}
	if got := tables.CropBySeed(oak.Sapling); got == nil || got.Key != "OAK" {
		t.Errorf("CropBySeed(oak sapling): got %v, want OAK", got)
	}
	if oak.Seedling <= 0 || oak.WateredSeedling <= 0 || oak.Sapling <= 0 {
		t.Errorf("OAK seedling chain: seedling %d watered %d sapling %d, want all > 0",
			oak.Seedling, oak.WateredSeedling, oak.Sapling)
	}
	if got := tables.CropBySeed(potato.Seed); got != potato {
		t.Errorf("CropBySeed(POTATO seed): got %v, want POTATO", got)
	}
	if got := tables.CropByWateredSeedling(oak.WateredSeedling); got != oak {
		t.Errorf("CropByWateredSeedling(OAK): got %v, want OAK", got)
	}
	if got := tables.CropByProduce(potato.Produce); got != potato {
		t.Errorf("CropByProduce(POTATO produce): got %v, want POTATO", got)
	}
}

// ---- round-trip against the upstream source JSON ----

type farmingDataJSON struct {
	Revision int `json:"revision"`
	Timing   map[string]struct {
		Name    string `json:"name"`
		Type    string `json:"type"`
		Minutes int    `json:"minutes"`
		Stages  int    `json:"stages"`
		Regrow  int    `json:"regrow"`
		Lives   int    `json:"lives"`
	} `json:"timing"`
	States  map[string]map[string]map[string][]*int `json:"states"`
	Patches []struct {
		ID     int    `json:"id"`
		Type   string `json:"type"`
		Varbit int    `json:"varbit"`
		X      int    `json:"x"`
		Y      int    `json:"y"`
		Z      int    `json:"z"`
		MaxX   int    `json:"maxX"`
		MaxY   int    `json:"maxY"`
	} `json:"patches"`
	Scenery []struct {
		ID    int `json:"id"`
		X     int `json:"x"`
		Y     int `json:"y"`
		Z     int `json:"z"`
		Shape int `json:"shape"`
		Face  int `json:"face"`
	} `json:"scenery"`
}

func loadFarmingData(t *testing.T) farmingDataJSON {
	t.Helper()
	raw, err := os.ReadFile(farmingDataPath)
	if err != nil {
		t.Skipf("farming-data.json absent (%v)", err)
	}
	var data farmingDataJSON
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("farming-data.json: %v", err)
	}
	return data
}

func TestRoundTripTiming(t *testing.T) {
	data := loadFarmingData(t)
	if data.Revision != 237 {
		t.Errorf("farming-data.json revision: got %d, want 237", data.Revision)
	}
	if len(timingRows) != len(data.Timing) {
		t.Fatalf("timing rows: got %d, want %d", len(timingRows), len(data.Timing))
	}
	byKey := make(map[string]timingRow, len(timingRows))
	for _, row := range timingRows {
		if _, dup := byKey[row.Key]; dup {
			t.Errorf("duplicate timing key %s", row.Key)
		}
		byKey[row.Key] = row
	}
	for key, want := range data.Timing {
		got, ok := byKey[key]
		if !ok {
			t.Errorf("timing %s missing from transcription", key)
			continue
		}
		if got.Name != want.Name || got.Type != want.Type || got.Minutes != want.Minutes ||
			got.Stages != want.Stages || got.Regrow != want.Regrow || got.Lives != want.Lives {
			t.Errorf("timing %s: got %+v, want %+v", key, got, want)
		}
	}
}

func TestRoundTripPatches(t *testing.T) {
	data := loadFarmingData(t)
	if len(patchRows) != len(data.Patches) {
		t.Fatalf("patch rows: got %d, want %d", len(patchRows), len(data.Patches))
	}
	for i, want := range data.Patches {
		got := patchRows[i]
		if got.ID != want.ID || got.Type != want.Type || got.Varbit != want.Varbit ||
			got.X != want.X || got.Y != want.Y || got.Z != want.Z ||
			got.MaxX != want.MaxX || got.MaxY != want.MaxY {
			t.Errorf("patch %d: got %+v, want %+v", i, got, want)
		}
	}
}

func TestRoundTripStates(t *testing.T) {
	data := loadFarmingData(t)
	want := 0
	for _, crops := range data.States {
		for _, states := range crops {
			want += len(states)
		}
	}
	if len(stateTables) != want {
		t.Fatalf("state rows: got %d, want %d", len(stateTables), want)
	}
	byKey := make(map[string]stateTable, len(stateTables))
	for _, row := range stateTables {
		byKey[row.Type+"\x00"+row.Crop+"\x00"+row.State] = row
	}
	for typ, crops := range data.States {
		for crop, states := range crops {
			for state, values := range states {
				got, ok := byKey[typ+"\x00"+crop+"\x00"+state]
				if !ok {
					t.Errorf("state %s/%s/%s missing from transcription", typ, crop, state)
					continue
				}
				if len(got.Values) != len(values) {
					t.Errorf("state %s/%s/%s: got %d values, want %d", typ, crop, state, len(got.Values), len(values))
					continue
				}
				for i, value := range values {
					wantValue := -1
					if value != nil {
						wantValue = *value
					}
					if got.Values[i] != wantValue {
						t.Errorf("state %s/%s/%s[%d]: got %d, want %d", typ, crop, state, i, got.Values[i], wantValue)
					}
				}
			}
		}
	}
}

func TestRoundTripScenery(t *testing.T) {
	data := loadFarmingData(t)
	if len(sceneryRows) != len(data.Scenery) {
		t.Fatalf("scenery rows: got %d, want %d", len(sceneryRows), len(data.Scenery))
	}
	for i, want := range data.Scenery {
		got := sceneryRows[i]
		if got.LocID != want.ID || got.X != want.X || got.Y != want.Y || got.Z != want.Z ||
			got.Type != want.Shape || got.Face != want.Face {
			t.Errorf("scenery %d: got %+v, want %+v", i, got, want)
		}
	}
}

func TestRoundTripPanels(t *testing.T) {
	raw, err := os.ReadFile(geomancyPanelsPath)
	if err != nil {
		t.Skipf("geomancy-panels.json absent (%v)", err)
	}
	var panels map[string][]int
	if err := json.Unmarshal(raw, &panels); err != nil {
		t.Fatalf("geomancy-panels.json: %v", err)
	}
	if len(geomancyPanels) != len(panels) {
		t.Fatalf("panels: got %d, want %d", len(geomancyPanels), len(panels))
	}
	byName := make(map[string]geomancyPanel, len(geomancyPanels))
	for _, row := range geomancyPanels {
		byName[row.Name] = row
	}
	names := make([]string, 0, len(panels))
	for name := range panels {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		coords := panels[name]
		got, ok := byName[name]
		if !ok {
			t.Errorf("panel %s missing from transcription", name)
			continue
		}
		if len(coords) < 2 || got.X != coords[0] || got.Y != coords[1] {
			t.Errorf("panel %s: got (%d,%d), want %v", name, got.X, got.Y, coords)
		}
		if len(coords) >= 3 && got.Z != coords[2] {
			t.Errorf("panel %s: got z %d, want %d", name, got.Z, coords[2])
		}
		if len(coords) < 3 && got.Z != 0 {
			t.Errorf("panel %s: got z %d, want 0", name, got.Z)
		}
	}
}

func TestRoundTripHandwearAndContracts(t *testing.T) {
	if len(belladonnaHandwearNames) != 99 {
		t.Errorf("handwear names: got %d, want 99", len(belladonnaHandwearNames))
	}
	seen := map[string]bool{}
	for _, name := range belladonnaHandwearNames {
		if seen[name] {
			t.Errorf("duplicate handwear name %q", name)
		}
		seen[name] = true
	}
	// Contracts: tiers [7, 8, 4] rows, each row's crops
	// non-empty with a reward tier of 1..5 (Guild CONTRACTS).
	if len(contractTiers) != 3 {
		t.Fatalf("contract tiers: got %d, want 3", len(contractTiers))
	}
	for tier, rows := range contractTiers {
		for _, row := range rows {
			if len(row.Crops) == 0 {
				t.Errorf("contract tier %d level %d: no crops", tier, row.Level)
			}
			if row.Count < 1 || row.Count > 5 {
				t.Errorf("contract tier %d level %d: reward tier %d out of range", tier, row.Level, row.Count)
			}
		}
	}
}

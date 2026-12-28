package sailing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// Tables tests: the transcribed tables round-tripped
// against the 16 upstream data JSONs (the Phase 33/54/59
// precedent), and load-proven resolution against the real
// rev-242 cache (cargo category names, workbench and
// reward-bag gamevals, schematic gamevals), plus the boat
// registration + spec resolver the content installs.

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

func dataDir() string {
	if dir := os.Getenv("TSPS_DATA_DIR"); dir != "" {
		return dir
	}
	return "/home/hatch/tsps-bfd81e3/server/plugins/skills/sailing/data"
}

// loadRealTables loads the tables against the real rev-242
// cache, skipping when the seed cache is absent (the
// hunter tables_test.go precedent).
func loadRealTables(t *testing.T) (*Tables, *cache.CacheDefinitions) {
	t.Helper()
	store, err := cache.OpenStore(seedCachePath)
	if err != nil {
		t.Skipf("seed cache absent (%v)", err)
	}
	// The store stays open for the test: Sailing reads db
	// rows lazily at runtime (parts/facilities), unlike
	// Hunter's pre-resolved tables.
	t.Cleanup(func() { store.Close() })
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

func readJSON(t *testing.T, name string, dst any) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dataDir(), name))
	if err != nil {
		t.Skipf("upstream data absent (%v)", err)
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != fileSHAsForTest[name] {
		t.Fatalf("%s: SHA-256 %s, want %s (PHASE62_PLAN.md §1.3)", name, got, fileSHAsForTest[name])
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

// fileSHAsForTest mirrors gen_tables.go's SHA table
// (PHASE62_PLAN.md §1.3).
var fileSHAsForTest = map[string]string{
	"barracuda-trials.json":      "7d7396defa32fd795a742068e1e8a4fc8ca4e3159afd5cfa474eeee25739eacb",
	"boats.json":                 "8102a3ee7b56f34fa2dcfb2e05b34b3e7a6777bdfaef391b9f3f8d50601f0906",
	"charting.json":              "b393d609c429c9c89b8f1e6dd7e06baa0fcffff9e8e81452d7ed4e445811516a",
	"lost-schematics.json":       "efd9d4557cec5783ea5ac7156b0b5261d7f41d1e3be87cdc1da834f22309cf04",
	"port-reward-bags.json":      "ea02f54c962915483ed0bc22a8fb1223b56e33d3d01e83f1ea1c958ca1b7baba",
	"port-tasks.json":            "94d0283f12fbecd2a1a1d0457c405515d1f1eb40a263963407334f4e69751f0b",
	"sailing-boat-names.json":    "28a488ec071b130909cb52f2b500aae870e16db132097078f856c0b07d5f026b",
	"sailing-cargo.json":         "9333446aafe59f8951a06741c0797ec1a7255d3424260d1c6d63fac7ea2d3e94",
	"sailing-crew.json":          "d993eed9a8daf119944ed24070004d7b46255498096d4f135bce1cf976f0907a",
	"sailing-docks.json":         "d4a27daedc2cfd50ff015b355521a68436ff9e243e1496ccebd6da17d1ae61fa",
	"sailing-parts.json":         "17021e882e2eedd91daa21b5d7af1709cf47fd9f872540c6458eb95f15a072dc",
	"sailing-ports.json":         "8d9062d0bb752ca9788bfe8f994e39fc046e5d80d4631f74394442a650fa5df5",
	"sailing-salvage.json":       "0a51c3647f3b3637653c26ecf876a3570c1229cf1dead2a1327c2e10bc204dbc",
	"sea-combat.json":            "852bcafd7a7ec3da5cd8b58de2dae2a25455d191f90c7aed19ff07667ff3d596",
	"shipwrights-workbench.json": "1fe1a4eaa29930f2b421cab6cf2bbe89f47c3c72485f502c1d74d87287de49c7",
	"static-ships.json":          "dca8b1b2baef109cb4465c5ed58fa352ef48ee92ad56c3d0531f0b3ddfd17317",
}

// jsonEqual compares two decoded values by their JSON
// form: the heterogeneous any fields (workbench material
// amounts, charting camera shots) decode numbers as
// float64 upstream and transcribe as ints, which DeepEqual
// would call different though the JSON is identical.
func jsonEqual(a, b any) bool {
	rawA, errA := json.Marshal(a)
	rawB, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(rawA) == string(rawB)
}

// ---- JSON round-trips ----

func TestBoatsRoundTrip(t *testing.T) {
	var want []BoatTypeRow
	readJSON(t, "boats.json", &want)
	if !reflect.DeepEqual(want, rawBoats) {
		t.Fatalf("boats.json round-trip mismatch: %d rows upstream, %d transcribed", len(want), len(rawBoats))
	}
	if len(rawBoats) != 3 {
		t.Fatalf("boats: got %d types, want 3", len(rawBoats))
	}
}

func TestPortsRoundTrip(t *testing.T) {
	var wantPorts []PortRow
	readJSON(t, "sailing-ports.json", &wantPorts)
	if !reflect.DeepEqual(wantPorts, rawPorts) {
		t.Fatalf("sailing-ports.json round-trip mismatch")
	}
	if len(rawPorts) != 61 {
		t.Fatalf("ports: got %d, want 61", len(rawPorts))
	}
	var wantExtras []DockExtraRow
	readJSON(t, "sailing-docks.json", &wantExtras)
	if !reflect.DeepEqual(wantExtras, rawDockExtras) {
		t.Fatalf("sailing-docks.json round-trip mismatch")
	}
	if len(rawDockExtras) != 16 {
		t.Fatalf("dock extras: got %d, want 16", len(rawDockExtras))
	}
}

func TestPartsAndNamesRoundTrip(t *testing.T) {
	var wantParts PartsXPDoc
	readJSON(t, "sailing-parts.json", &wantParts)
	if !reflect.DeepEqual(wantParts, rawPartsXP) {
		t.Fatalf("sailing-parts.json round-trip mismatch")
	}
	if got := rawPartsXP.FacilityXP["Bronze cannon"]; got != 157 {
		t.Errorf("Bronze cannon facility XP: got %v, want 157", got)
	}
	if got := rawPartsXP.TrimXP[0]; got != 10.5 {
		t.Errorf("trim XP[0]: got %v, want 10.5", got)
	}
	var wantNames BoatNamesDoc
	readJSON(t, "sailing-boat-names.json", &wantNames)
	if !reflect.DeepEqual(wantNames, rawBoatNames) {
		t.Fatalf("sailing-boat-names.json round-trip mismatch")
	}
	if len(rawBoatNames.Words) != 3 {
		t.Errorf("boat name word lists: got %d, want 3", len(rawBoatNames.Words))
	}
}

func TestCargoRoundTrip(t *testing.T) {
	var want CargoDoc
	readJSON(t, "sailing-cargo.json", &want)
	if !reflect.DeepEqual(want, rawCargo) {
		t.Fatalf("sailing-cargo.json round-trip mismatch")
	}
	if len(rawCargo.Tools) != 5 {
		t.Errorf("cargo tools: got %d, want 5", len(rawCargo.Tools))
	}
	if got := len(rawCargo.Categories["fish"].Names); got != 47 {
		t.Errorf("fish category names: got %d, want 47", got)
	}
}

func TestCrewRoundTrip(t *testing.T) {
	var want CrewDoc
	readJSON(t, "sailing-crew.json", &want)
	if !reflect.DeepEqual(want, rawCrew) {
		t.Fatalf("sailing-crew.json round-trip mismatch")
	}
	if len(rawCrew.Crew) != 10 {
		t.Errorf("crew: got %d, want 10", len(rawCrew.Crew))
	}
	if len(rawCrew.SlotLevels) != 5 {
		t.Errorf("crew slot levels: got %d, want 5", len(rawCrew.SlotLevels))
	}
}

func TestSchematicsRoundTrip(t *testing.T) {
	var want []SchematicRow
	readJSON(t, "lost-schematics.json", &want)
	if !reflect.DeepEqual(want, rawSchematics) {
		t.Fatalf("lost-schematics.json round-trip mismatch")
	}
	if len(rawSchematics) != 12 {
		t.Errorf("schematics: got %d, want 12", len(rawSchematics))
	}
}

func TestWorkbenchRoundTrip(t *testing.T) {
	var want WorkbenchDoc
	readJSON(t, "shipwrights-workbench.json", &want)
	if !jsonEqual(want, rawWorkbench) {
		t.Fatalf("shipwrights-workbench.json round-trip mismatch")
	}
	if got := len(rawWorkbench.Recipes["hull"]); got != 14 {
		t.Errorf("hull recipes: got %d, want 14", got)
	}
	if got := len(rawWorkbench.Recipes["kits"]); got != 7 {
		t.Errorf("kit recipes: got %d, want 7", got)
	}
}

func TestStaticShipsRoundTrip(t *testing.T) {
	var want []StaticShipRow
	readJSON(t, "static-ships.json", &want)
	if !reflect.DeepEqual(want, rawStaticShips) {
		t.Fatalf("static-ships.json round-trip mismatch")
	}
	if len(rawStaticShips) != 9 {
		t.Errorf("static ships: got %d, want 9", len(rawStaticShips))
	}
}

func TestChartingRoundTrip(t *testing.T) {
	var want ChartingDoc
	readJSON(t, "charting.json", &want)
	if !jsonEqual(want, rawCharting) {
		t.Fatalf("charting.json round-trip mismatch")
	}
	if len(rawCharting.Spots) != 358 {
		t.Errorf("charting spots: got %d, want 358", len(rawCharting.Spots))
	}
	if got := rawCharting.XP["spyglass"]; got != 50 {
		t.Errorf("spyglass XP: got %v, want 50", got)
	}
	// Mermaid answers normalize int-or-array entries.
	spot := rawCharting.Spots["mermaid_guide_catherby_bay"]
	if spot.Mermaid == nil || len(spot.Mermaid.Answers) != 2 || len(spot.Mermaid.Answers[1]) != 2 {
		t.Errorf("catherby mermaid answers: %+v", spot.Mermaid)
	}
}

func TestPortTasksRoundTrip(t *testing.T) {
	var want PortTasksDoc
	readJSON(t, "port-tasks.json", &want)
	if !reflect.DeepEqual(want, rawPortTasks) {
		t.Fatalf("port-tasks.json round-trip mismatch")
	}
	if len(rawPortTasks.Tasks) != 604 {
		t.Errorf("port tasks: got %d, want 604", len(rawPortTasks.Tasks))
	}
	if len(rawPortTasks.BoardLocs) != 23 {
		t.Errorf("board locs: got %d, want 23", len(rawPortTasks.BoardLocs))
	}
	var wantBags RewardBagsDoc
	readJSON(t, "port-reward-bags.json", &wantBags)
	if !reflect.DeepEqual(wantBags, rawRewardBags) {
		t.Fatalf("port-reward-bags.json round-trip mismatch")
	}
	if len(rawRewardBags.Tiers) != 5 {
		t.Errorf("reward tiers: got %d, want 5", len(rawRewardBags.Tiers))
	}
}

func TestSalvageRoundTrip(t *testing.T) {
	var want SalvageDoc
	readJSON(t, "sailing-salvage.json", &want)
	if !reflect.DeepEqual(want, rawSalvage) {
		t.Fatalf("sailing-salvage.json round-trip mismatch")
	}
	if len(rawSalvage.Wrecks) != 8 {
		t.Errorf("wreck types: got %d, want 8", len(rawSalvage.Wrecks))
	}
	if len(rawSalvage.Salvage) != 8 {
		t.Errorf("salvage tables: got %d, want 8", len(rawSalvage.Salvage))
	}
}

func TestSeaCombatRoundTrip(t *testing.T) {
	var want SeaCombatDoc
	readJSON(t, "sea-combat.json", &want)
	if !reflect.DeepEqual(want, rawSeaCombat) {
		t.Fatalf("sea-combat.json round-trip mismatch")
	}
	if len(rawSeaCombat.Cannonballs) != 8 {
		t.Errorf("cannonballs: got %d, want 8", len(rawSeaCombat.Cannonballs))
	}
	if len(rawSeaCombat.Creatures) != 23 {
		t.Errorf("sea creatures: got %d, want 23", len(rawSeaCombat.Creatures))
	}
}

func TestTrialsRoundTrip(t *testing.T) {
	var want TrialsDoc
	readJSON(t, "barracuda-trials.json", &want)
	if !reflect.DeepEqual(want, rawTrials) {
		t.Fatalf("barracuda-trials.json round-trip mismatch")
	}
	if len(rawTrials.Trials) != 3 {
		t.Errorf("trials: got %d, want 3", len(rawTrials.Trials))
	}
	if len(rawTrials.Ranks) != 4 {
		t.Errorf("trial ranks: got %d, want 4", len(rawTrials.Ranks))
	}
}

// ---- Real-cache load ----

func TestLoadFromCacheReal(t *testing.T) {
	tables, _ := loadRealTables(t)
	if len(tables.Boats) != 3 || len(tables.Ports) != 61 {
		t.Fatalf("loaded %d boats, %d ports", len(tables.Boats), len(tables.Ports))
	}
	// Dock extras merged: Port Sarim has a shipwright.
	sarim := tables.PortByID["port_sarim"]
	if sarim == nil || sarim.Shipwright != "Shipwright Sam" {
		t.Errorf("port_sarim shipwright: %+v", sarim)
	}
	pandemonium := tables.PortByID["the_pandemonium"]
	if pandemonium == nil || pandemonium.ShipyardReturn == nil {
		t.Errorf("the_pandemonium shipyard return: %+v", pandemonium)
	}
	// Cargo categories resolved to item ids by name.
	if len(tables.CargoItemCategory) == 0 {
		t.Errorf("cargo item categories unresolved")
	}
	for category, row := range tables.Cargo.Categories {
		// Every listed name resolves (resolveCargoCategories
		// errors otherwise), and every id carrying a listed
		// name or prefix maps — duplicate display names mean
		// ids >= names (phase 62 live fix).
		if len(row.ItemIDs) < len(row.Names) {
			t.Errorf("cargo category %s: %d ids for %d names", category, len(row.ItemIDs), len(row.Names))
		}
	}
	if tables.CargoItemCategory[31971] != "supplies" {
		t.Errorf("teak repair kit 31971 category = %q, want supplies", tables.CargoItemCategory[31971])
	}
	// Schematics resolved by gameval.
	for _, row := range tables.Schematics {
		if row.ItemID <= 0 {
			t.Errorf("schematic %s unresolved", row.Key)
		}
	}
	// Workbench recipes resolved.
	for menu, recipes := range tables.Workbench.Recipes {
		for _, recipe := range recipes {
			if recipe.ProductID <= 0 {
				t.Errorf("workbench %s recipe %s unresolved", menu, recipe.Item)
			}
			if len(recipe.MaterialIDs) != len(recipe.Materials) {
				t.Errorf("workbench %s recipe %s: %d material ids for %d materials", menu, recipe.Item, len(recipe.MaterialIDs), len(recipe.Materials))
			}
		}
	}
	// Reward bag rolls resolved.
	for _, tier := range tables.RewardBags.Tiers {
		for _, roll := range tier.Shared {
			if roll.ItemID <= 0 {
				t.Errorf("reward roll %s unresolved", roll.Item)
			}
		}
	}
}

func TestBoatRegistrationAndSpec(t *testing.T) {
	tables, _ := loadRealTables(t)
	manager := game.NewBoatManager(nil)
	core := game.NewSailing(manager, game.Location{X: 3222, Y: 3218, Z: 0})
	for i := range tables.Boats {
		core.RegisterBoatType(boatSpec(&tables.Boats[i]))
	}
	for i := range tables.Ports {
		core.RegisterDock(sailingDock(&tables.Ports[i]))
	}
	core.SetSpecResolver(func(boat game.OwnedBoat, base game.BoatSpec) game.BoatSpec {
		return tables.builtSpec(boat, base)
	})
	if _, ok := core.GetDock("port_sarim"); !ok {
		t.Fatalf("port_sarim dock not registered")
	}
	boat := game.OwnedBoat{Slot: 0, Type: "raft", Location: game.DockedBoatLocation("port_sarim")}
	spec, ok := core.SpecFor(boat)
	if !ok {
		t.Fatalf("SpecFor raft failed")
	}
	if spec.Type != "raft" || len(spec.Locs) == 0 {
		t.Errorf("raft spec: type %q, %d locs", spec.Type, len(spec.Locs))
	}
	stats := tables.boatStats(&boat)
	if stats.Hitpoints <= 0 {
		t.Errorf("raft hitpoints: got %d, want > 0", stats.Hitpoints)
	}
	if capacity := tables.cargoCapacityOf(&boat); capacity != 20 {
		t.Errorf("raft cargo capacity: got %d, want 20 (basic raft hold)", capacity)
	}
	hotspots := tables.hotspotsOf("sloop")
	if len(hotspots) == 0 {
		t.Errorf("sloop hotspots: got none")
	}
	if fee := tables.recoveryFee(&boat); fee < 0 {
		t.Errorf("raft recovery fee: got %d", fee)
	}
}

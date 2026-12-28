package construction

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"osrs-go-server/internal/cache"
)

// Tables tests: the transcribed tables round-tripped against
// the upstream sources (the Phase 33/54/59 precedent) — the 15
// construction JSONs — plus load-proven resolution against the
// real rev-242 cache and pinned ids from the TS identifiers.

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

func dataDir() string {
	if dir := os.Getenv("TSPS_DATA_DIR"); dir != "" {
		return dir
	}
	return "/home/hatch/tsps-bfd81e3/server/plugins/skills/construction/data"
}

func readJSON(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dataDir(), name))
	if err != nil {
		t.Skipf("upstream data absent (%v)", err)
	}
	return raw
}

// loadRealTables loads the tables against the real rev-242
// cache, skipping when the seed cache is absent (the farming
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

// ---- round-trip against the upstream JSONs ----

func TestFurnitureRoundTrip(t *testing.T) {
	var rows []FurnitureRow
	if err := json.Unmarshal(readJSON(t, "furniture.json"), &rows); err != nil {
		t.Fatalf("decode furniture json: %v", err)
	}
	if len(rows) != len(furnitureRows) {
		t.Fatalf("furniture rows: got %d, want %d", len(rows), len(furnitureRows))
	}
	for i, want := range rows {
		if got := furnitureRows[i]; !reflect.DeepEqual(got, want) {
			t.Errorf("furniture row %d (%s): got %+v, want %+v", i, want.Key, got, want)
		}
	}
}

func TestHotspotsRoundTrip(t *testing.T) {
	var rows []HotspotRow
	if err := json.Unmarshal(readJSON(t, "hotspots.json"), &rows); err != nil {
		t.Fatalf("decode hotspots json: %v", err)
	}
	if len(rows) != len(hotspotsRows) {
		t.Fatalf("hotspots rows: got %d, want %d", len(rows), len(hotspotsRows))
	}
	for i, want := range rows {
		if got := hotspotsRows[i]; !reflect.DeepEqual(got, want) {
			t.Errorf("hotspots row %d (%s): got %+v, want %+v", i, want.Key, got, want)
		}
	}
}

func TestRoomsRoundTrip(t *testing.T) {
	var rows []RoomRow
	if err := json.Unmarshal(readJSON(t, "rooms.json"), &rows); err != nil {
		t.Fatalf("decode rooms json: %v", err)
	}
	if len(rows) != len(roomsRows) {
		t.Fatalf("rooms rows: got %d, want %d", len(rows), len(roomsRows))
	}
	for i, want := range rows {
		if got := roomsRows[i]; !reflect.DeepEqual(got, want) {
			t.Errorf("rooms row %d (%s): got %+v, want %+v", i, want.Key, got, want)
		}
	}
}

func TestHouseStylesRoundTrip(t *testing.T) {
	var rows []HouseStyleRow
	if err := json.Unmarshal(readJSON(t, "house-styles.json"), &rows); err != nil {
		t.Fatalf("decode house-styles json: %v", err)
	}
	if len(rows) != len(houseStylesRows) {
		t.Fatalf("house-styles rows: got %d, want %d", len(rows), len(houseStylesRows))
	}
	for i, want := range rows {
		if got := houseStylesRows[i]; !reflect.DeepEqual(got, want) {
			t.Errorf("house-styles row %d (%s): got %+v, want %+v", i, want.Name, got, want)
		}
	}
}

func TestHouseLocationsRoundTrip(t *testing.T) {
	var rows []HouseLocationRow
	if err := json.Unmarshal(readJSON(t, "house-locations.json"), &rows); err != nil {
		t.Fatalf("decode house-locations json: %v", err)
	}
	if len(rows) != len(houseLocationsRows) {
		t.Fatalf("house-locations rows: got %d, want %d", len(rows), len(houseLocationsRows))
	}
	for i, want := range rows {
		if got := houseLocationsRows[i]; !reflect.DeepEqual(got, want) {
			t.Errorf("house-locations row %d (%s): got %+v, want %+v", i, want.Name, got, want)
		}
	}
}

func TestServantsRoundTrip(t *testing.T) {
	var doc ServantsDoc
	if err := json.Unmarshal(readJSON(t, "servants.json"), &doc); err != nil {
		t.Fatalf("decode servants json: %v", err)
	}
	if !reflect.DeepEqual(doc, servantsData) {
		t.Errorf("servants doc mismatch:\n got %+v\nwant %+v", doc, servantsData)
	}
}

func TestWorkbenchRoundTrip(t *testing.T) {
	var doc WorkbenchData
	if err := json.Unmarshal(readJSON(t, "workbench.json"), &doc); err != nil {
		t.Fatalf("decode workbench json: %v", err)
	}
	if !reflect.DeepEqual(doc, workbenchDoc) {
		t.Errorf("workbench doc mismatch:\n got %+v\nwant %+v", doc, workbenchDoc)
	}
}

func TestWorkshopRoundTrip(t *testing.T) {
	var doc WorkshopData
	if err := json.Unmarshal(readJSON(t, "workshop.json"), &doc); err != nil {
		t.Fatalf("decode workshop json: %v", err)
	}
	if !reflect.DeepEqual(doc, workshopDoc) {
		t.Errorf("workshop doc mismatch:\n got %+v\nwant %+v", doc, workshopDoc)
	}
}

func TestMahoganyRoundTrip(t *testing.T) {
	var doc MahoganyData
	if err := json.Unmarshal(readJSON(t, "mahogany-homes.json"), &doc); err != nil {
		t.Fatalf("decode mahogany-homes json: %v", err)
	}
	if !reflect.DeepEqual(doc, mahoganyDoc) {
		t.Errorf("mahogany doc mismatch:\n got %+v\nwant %+v", doc, mahoganyDoc)
	}
}

func TestLecternRoundTrip(t *testing.T) {
	var doc LecternData
	if err := json.Unmarshal(readJSON(t, "lectern.json"), &doc); err != nil {
		t.Fatalf("decode lectern json: %v", err)
	}
	if !reflect.DeepEqual(doc, lecternDoc) {
		t.Errorf("lectern doc mismatch:\n got %+v\nwant %+v", doc, lecternDoc)
	}
}

func TestKitchenRoundTrip(t *testing.T) {
	var doc KitchenData
	if err := json.Unmarshal(readJSON(t, "kitchen.json"), &doc); err != nil {
		t.Fatalf("decode kitchen json: %v", err)
	}
	if !reflect.DeepEqual(doc, kitchenDoc) {
		t.Errorf("kitchen doc mismatch:\n got %+v\nwant %+v", doc, kitchenDoc)
	}
}

func TestJewelleryRoundTrip(t *testing.T) {
	var doc JewelleryData
	if err := json.Unmarshal(readJSON(t, "jewellery-box.json"), &doc); err != nil {
		t.Fatalf("decode jewellery-box json: %v", err)
	}
	if !reflect.DeepEqual(doc, jewelleryDoc) {
		t.Errorf("jewellery doc mismatch:\n got %+v\nwant %+v", doc, jewelleryDoc)
	}
}

func TestTrophyRoundTrip(t *testing.T) {
	var doc map[string]TrophyXP
	if err := json.Unmarshal(readJSON(t, "trophy-experience.json"), &doc); err != nil {
		t.Fatalf("decode trophy-experience json: %v", err)
	}
	if !reflect.DeepEqual(doc, trophyExperience) {
		t.Errorf("trophy doc mismatch:\n got %+v\nwant %+v", doc, trophyExperience)
	}
}

func TestHolidayRoundTrip(t *testing.T) {
	var doc HolidayData
	if err := json.Unmarshal(readJSON(t, "holiday-decorations.json"), &doc); err != nil {
		t.Fatalf("decode holiday-decorations json: %v", err)
	}
	if !reflect.DeepEqual(doc, holidayDoc) {
		t.Errorf("holiday doc mismatch:\n got %+v\nwant %+v", doc, holidayDoc)
	}
}

func TestTemplateChunksRoundTrip(t *testing.T) {
	var doc TemplateChunksData
	if err := json.Unmarshal(readJSON(t, "template-chunks.json"), &doc); err != nil {
		t.Fatalf("decode template-chunks json: %v", err)
	}
	if !reflect.DeepEqual(doc, templateChunksDoc) {
		t.Errorf("template chunks doc mismatch:\n got %+v\nwant %+v", doc, templateChunksDoc)
	}
}

// The Layouts / Worklist JS modules are transcribed as Go
// literals with citations (PHASE60_PLAN.md §1.2), not generated
// from JSON: assert their shape and spot values instead of a
// full round-trip.
func TestLayoutsHandData(t *testing.T) {
	if len(layoutsData) != 12 {
		t.Fatalf("layouts clients: got %d, want 12", len(layoutsData))
	}
	for client, tiers := range layoutsData {
		if len(tiers) != 4 {
			t.Errorf("layouts %s: got %d tiers, want 4", client, len(tiers))
		}
	}
	jess := layoutsData["Jess"]
	if len(jess) == 0 || len(jess[0]) == 0 || jess[0][0] != "33330011" {
		t.Errorf("layouts Jess beginner first: got %v, want [33330011 ...]", jess)
	}
}

func TestWorklistHandData(t *testing.T) {
	if len(worklistData.Woods) != 4 || worklistData.Woods[0] != "Wooden" {
		t.Errorf("worklist woods: got %v", worklistData.Woods)
	}
	if len(worklistData.Furniture) != 14 {
		t.Errorf("worklist furniture: got %d entries, want 14", len(worklistData.Furniture))
	}
	if pair := worklistData.Furniture["bookcase"]; pair != [2]string{"bookcase", "bookcases"} {
		t.Errorf("worklist bookcase: got %v", pair)
	}
	if len(worklistData.Repairs) != 6 || worklistData.Repairs["clock"] != "clock" {
		t.Errorf("worklist repairs: got %v", worklistData.Repairs)
	}
}

func TestFurnitureGroupsHandData(t *testing.T) {
	if len(furnitureGroups) != 12 {
		t.Fatalf("furniture groups: got %d, want 12", len(furnitureGroups))
	}
	chairs := furnitureGroups["PARLOUR_CHAIRS"]
	if len(chairs) != 7 || chairs[0] != "CRUDE_WOODEN_CHAIR" || chairs[6] != "MAHOGANY_ARMCHAIR" {
		t.Errorf("parlour chairs: got %v", chairs)
	}
	if len(furnitureGroups["GUARDS"]) != 7 {
		t.Errorf("dungeon guards: got %v", furnitureGroups["GUARDS"])
	}
}

// ---- load-proven resolution against the real cache ----

func TestLoadedTableCounts(t *testing.T) {
	tables, _ := loadRealTables(t)
	if got := len(tables.Buildables); got != 482 {
		t.Errorf("buildables: got %d, want 482", got)
	}
	if got := len(tables.Rooms); got != 28 {
		t.Errorf("rooms: got %d, want 28", got)
	}
	if got := len(tables.Hotspots); got != 146 {
		t.Errorf("hotspots: got %d, want 146", got)
	}
	if got := len(tables.Styles); got != 13 {
		t.Errorf("styles: got %d, want 13", got)
	}
	if got := len(tables.Locations); got != 9 {
		t.Errorf("locations: got %d, want 9", got)
	}
	if got := len(tables.Servants); got != 5 {
		t.Errorf("servants: got %d, want 5", got)
	}
}

func TestLoadedRoomLevelsAndCosts(t *testing.T) {
	tables, _ := loadRealTables(t)
	// poh_room (111) supplies level/cost; every room resolves.
	for _, room := range tables.Rooms {
		if room.Level < 1 {
			t.Errorf("room %s: level %d, want >= 1", room.Key, room.Level)
		}
		if room.Cost < 0 {
			t.Errorf("room %s: cost %d, want >= 0", room.Key, room.Cost)
		}
		if _, ok := tables.RoomRowByID[room.ID]; !ok {
			t.Errorf("room %s (id %d): no poh_room row", room.Key, room.ID)
		}
	}
	parlour := tables.RoomByKey["PARLOUR"]
	if parlour == nil {
		t.Fatal("PARLOUR room missing")
	}
	if parlour.Level != 1 {
		t.Errorf("PARLOUR level: got %d, want 1", parlour.Level)
	}
	if parlour.Cost != 1000 {
		t.Errorf("PARLOUR cost: got %d, want 1000", parlour.Cost)
	}
	garden := tables.RoomByKey["GARDEN"]
	if garden == nil {
		t.Fatal("GARDEN room missing")
	}
	if garden.Level != 1 {
		t.Errorf("GARDEN level: got %d, want 1", garden.Level)
	}
}

func TestLoadedBuildableLevelsAndMaterials(t *testing.T) {
	tables, _ := loadRealTables(t)
	// Every buildable with a cache menu row resolves a name and
	// a Construction level from table furniture (110).
	for _, b := range tables.Buildables {
		if b.Name == "" {
			t.Errorf("buildable %s: empty name", b.Key)
		}
		if b.MenuRowID != 0 && b.InvalidLevels {
			t.Errorf("buildable %s (menu row %d): invalid cache levels", b.Key, b.MenuRowID)
		}
		if b.Level < 1 {
			t.Errorf("buildable %s: level %d, want >= 1", b.Key, b.Level)
		}
	}
	chair := tables.BuildableByKey["OAK_CHAIR"]
	if chair == nil {
		t.Fatal("OAK_CHAIR buildable missing")
	}
	if chair.Name != "Oak chair" {
		t.Errorf("OAK_CHAIR name: got %q, want %q", chair.Name, "Oak chair")
	}
	if chair.Level != 19 {
		t.Errorf("OAK_CHAIR level: got %d, want 19 (cache row 5520: [22 19])", chair.Level)
	}
	if len(chair.Materials) != 1 || chair.Materials[0] != (Material{ItemID: 8778, Amount: 2}) {
		t.Errorf("OAK_CHAIR materials: got %v, want [{8778 2}] (oak planks)", chair.Materials)
	}
	// The no-menu-row storage units keep the hand data.
	unit := tables.BuildableByKey["SMALL_STORAGE_UNIT"]
	if unit == nil {
		t.Fatal("SMALL_STORAGE_UNIT buildable missing")
	}
	if unit.Level != 30 || unit.MenuItemID != 21037 {
		t.Errorf("SMALL_STORAGE_UNIT: level %d menu item %d, want 30 / 21037", unit.Level, unit.MenuItemID)
	}
	if unit.Name != "small storage unit" {
		t.Errorf("SMALL_STORAGE_UNIT name: got %q, want %q", unit.Name, "small storage unit")
	}
	// The exit portal is a garden centrepiece: experience 100,
	// and the cache supplies its materials (10 iron bars).
	portal := tables.BuildableByKey["EXIT_PORTAL"]
	if portal == nil {
		t.Fatal("EXIT_PORTAL buildable missing")
	}
	if portal.Experience != 100 || len(portal.Materials) != 1 || portal.Materials[0] != (Material{ItemID: 2351, Amount: 10}) {
		t.Errorf("EXIT_PORTAL: experience %d materials %v, want 100 / [{2351 10}]", portal.Experience, portal.Materials)
	}
}

func TestLoadedViewerFurniture(t *testing.T) {
	tables, _ := loadRealTables(t)
	// poh_hotspot (112) builddata in viewer slot order.
	garden := tables.RoomByKey["GARDEN"]
	viewer := tables.ViewerFurniture[garden.ID]
	if len(viewer) == 0 {
		t.Fatalf("GARDEN viewer furniture: empty")
	}
	if len(viewer) != len(garden.Hotspots) {
		t.Errorf("GARDEN viewer rows: got %d, want %d (hotspots)", len(viewer), len(garden.Hotspots))
	}
	for i, choices := range viewer {
		if len(choices) == 0 {
			t.Errorf("GARDEN viewer row %d: no choices", i)
		}
	}
}

func TestLoadedLookups(t *testing.T) {
	tables, _ := loadRealTables(t)
	// HOTSPOT_BY_OBJECT_ID: the garden centrepiece loc resolves.
	portal := tables.HotspotByObjectID[15361]
	if portal == nil || portal.Key != "CENTERPIECE" {
		t.Errorf("hotspot for loc 15361: got %+v, want CENTERPIECE", portal)
	}
	// hotspotIn: the room's own hotspots decide what a loc is
	// there (Data.Construction.js).
	if got := tables.HotspotIn("GARDEN", 15361); got == nil || got.Key != "CENTERPIECE" {
		t.Errorf("hotspotIn(GARDEN, 15361): got %+v, want CENTERPIECE", got)
	}
	if got := tables.HotspotIn("PARLOUR", 15361); got != nil {
		t.Errorf("hotspotIn(PARLOUR, 15361): got %+v, want nil", got)
	}
	if got := tables.HotspotIn("NO_SUCH_ROOM", 15361); got != nil {
		t.Errorf("hotspotIn(unknown room, 15361): got %+v, want nil", got)
	}
	// Room-door hotspot ids include every style's door hotspots.
	if !tables.RoomDoorHotspotIDs[15313] {
		t.Error("room door hotspots: missing style door hotspot 15313")
	}
	if len(tables.RoomDoorHotspotIDs) == 0 {
		t.Error("room door hotspots: empty")
	}
	// House portal ids: one per location plus the diary portal.
	if len(tables.HousePortalIDs) != 10 {
		t.Errorf("house portal ids: got %d, want 10", len(tables.HousePortalIDs))
	}
	if tables.YanillePortalID == 0 {
		t.Error("Yanille portal id: 0")
	}
}

func TestLoadedResolvedIDs(t *testing.T) {
	tables, _ := loadRealTables(t)
	// Pinned against the TS identifiers (ItemIdentifiers.ts /
	// NpcIdentifiers.ts).
	pinned := []struct {
		name string
		got  int
		want int
	}{
		{"HammerID", tables.HammerID, 2347},
		{"CoinsID", tables.CoinsID, 995},
		{"TinderboxID", tables.TinderboxID, 590},
		{"ChiefServantNPCID", tables.ChiefServantNPCID, 3095},
	}
	for _, p := range pinned {
		if p.got != p.want {
			t.Errorf("%s: got %d, want %d", p.name, p.got, p.want)
		}
	}
	// Servant NPC ids (NpcIdentifiers.ts: RICK 221, MAID 223,
	// COOK 225, BUTLER 227, DEMON_BUTLER 229).
	wantNPC := map[string]int{
		"poh_servant_dogsbody":     221,
		"poh_servant_waiter_woman": 223,
		"poh_servant_cook_woman":   225,
		"poh_servant_maitre_d_man": 227,
		"poh_servant_demon":        229,
	}
	for _, def := range tables.Servants {
		if want := wantNPC[def.Key]; def.NPCID != want {
			t.Errorf("servant %s NPC id: got %d, want %d", def.Key, def.NPCID, want)
		}
		if def.FoodID <= 0 {
			t.Errorf("servant %s: food id %d", def.Key, def.FoodID)
		}
	}
	// Tools: hammers dragon-to-bronze nails in TS order.
	if len(tables.Hammers) != 3 || len(tables.Saws) != 4 || len(tables.NailIDs) != 8 {
		t.Errorf("tools: hammers %d saws %d nails %d, want 3/4/8",
			len(tables.Hammers), len(tables.Saws), len(tables.NailIDs))
	}
	for _, id := range append(append(append([]int{}, tables.Hammers...), tables.Saws...), tables.NailIDs...) {
		if id <= 0 {
			t.Errorf("tool id: got %d, want > 0", id)
		}
	}
	// Interfaces, varbits, sequences: all resolved.
	checks := []struct {
		name string
		got  int
	}{
		{"ExitPortalID", tables.ExitPortalID},
		{"DiaryPortalID", tables.DiaryPortalID},
		{"GardenCenterpieceHotspotID", tables.GardenCenterpieceHotspotID},
		{"BuildAnimationID", tables.BuildAnimationID},
		{"RemoveAnimationID", tables.RemoveAnimationID},
		{"HourglassAnimationID", tables.HourglassAnimationID},
		{"HouseLockedVarbit", tables.HouseLockedVarbit},
		{"BoardLastLocVarbit", tables.BoardLastLocVarbit},
		{"BoardAdvertisingVarbit", tables.BoardAdvertisingVarbit},
		{"OptionsLocation", tables.OptionsVarbits.Location},
		{"OptionsStyle", tables.OptionsVarbits.Style},
		{"OptionsBuildingMode", tables.OptionsVarbits.BuildingMode},
		{"OptionsTeleportOutside", tables.OptionsVarbits.TeleportOutside},
		{"OptionsDefaultBuildingMode", tables.OptionsVarbits.DefaultBuildingMode},
		{"OptionsDoors", tables.OptionsVarbits.Doors},
		{"MinimapStateVarbit", tables.MinimapStateVarbit},
		{"BusyVarbit", tables.BusyVarbit},
		{"ServantTypeVarbit", tables.ServantTypeVarbit},
		{"ServantPayVarbit", tables.ServantPayVarbit},
		{"ServantLastTaskVarbit", tables.ServantLastTaskVarbit},
		{"FurnitureBuildInterface", tables.FurnitureBuildInterface},
		{"BoardInterface", tables.BoardInterface},
		{"OptionsInterface", tables.OptionsInterface},
		{"SettingsSideInterface", tables.SettingsSideInterface},
		{"LoadingInterface", tables.LoadingInterface},
		{"BoardRowComponent", tables.BoardRowComponent},
		{"BoardHourglassComponent", tables.BoardHourglassComponent},
		{"BoardAddRemoveComponent", tables.BoardAddRemoveComponent},
		{"BoardRefreshComponent", tables.BoardRefreshComponent},
		{"SettingsTargetUID", tables.SettingsTargetUID},
		{"OverlayAtmosphereUID", tables.OverlayAtmosphereUID},
	}
	for _, c := range checks {
		if c.got <= 0 {
			t.Errorf("%s: got %d, want > 0", c.name, c.got)
		}
	}
	if want := (tables.FurnitureBuildInterface << 16) | 2; tables.FurnitureBuildListUID != want {
		t.Errorf("FurnitureBuildListUID: got %d, want %d", tables.FurnitureBuildListUID, want)
	}
	// Style blueprint item ids resolve (Estate.Construction.js).
	for _, style := range tables.Styles {
		if style.Blueprint != "" && style.BlueprintItemID <= 0 {
			t.Errorf("style %s: blueprint %q unresolved", style.Name, style.Blueprint)
		}
	}
}

func TestLoadedEstateLookups(t *testing.T) {
	tables, _ := loadRealTables(t)
	// houseLocation defaults to the first location (Rimmington)
	// when the save has none (Estate.Construction.js).
	loc := tables.HouseLocation(nil)
	if loc == nil || loc.Name != "Rimmington" {
		t.Errorf("default house location: got %+v, want Rimmington", loc)
	}
	loc = tables.HouseLocation(map[string]any{"location": 1})
	if loc == nil || loc.Name != "Rimmington" {
		t.Errorf("location 1: got %+v, want Rimmington", loc)
	}
	x, y := tables.HouseExit(map[string]any{"location": 1})
	if x != 2954 || y != 3224 {
		t.Errorf("Rimmington exit: got (%d, %d), want (2954, 3224)", x, y)
	}
	if idx := tables.HouseStyleIndex(nil); idx != 0 {
		t.Errorf("default style index: got %d, want 0", idx)
	}
	if idx := tables.HouseStyleIndex(map[string]any{"style": 5}); idx != 5 {
		t.Errorf("style index 5: got %d, want 5", idx)
	}
	if idx := tables.HouseStyleIndex(map[string]any{"style": 99}); idx != 0 {
		t.Errorf("style index 99: got %d, want 0", idx)
	}
}

// ---- cacheLevels / cacheMaterials unit tests (no cache) ----

func TestCacheLevels(t *testing.T) {
	col := 7
	row := func(values ...any) *cache.DbRowType {
		r := cache.NewDbRowType(1)
		r.Columns[col] = values
		return r
	}
	level, secondary, invalid := cacheLevels(row(int32(22), int32(45)), col)
	if level != 45 || invalid || len(secondary) != 0 {
		t.Errorf("single Construction pair: level %d secondary %v invalid %v", level, secondary, invalid)
	}
	level, secondary, invalid = cacheLevels(row(int32(22), int32(45), int32(5), int32(10)), col)
	if level != 45 || invalid || len(secondary) != 1 || secondary[0] != (LevelPair{StatID: 5, Level: 10}) {
		t.Errorf("Construction + secondary: level %d secondary %v invalid %v", level, secondary, invalid)
	}
	for name, values := range map[string][]any{
		"empty":            {},
		"odd":              {int32(22)},
		"no construction":  {int32(5), int32(10)},
		"two construction": {int32(22), int32(10), int32(22), int32(20)},
		"zero level":       {int32(22), int32(0)},
		"non-integer stat": {"x", int32(10)},
	} {
		level, _, invalid := cacheLevels(row(values...), col)
		if level != 1 || !invalid {
			t.Errorf("%s: level %d invalid %v, want 1 / true", name, level, invalid)
		}
	}
}

func TestCacheMaterials(t *testing.T) {
	col := 3
	row := cache.NewDbRowType(1)
	row.Columns[col] = []any{int32(100), int32(2), int32(32923), int32(5), int32(200), int32(1)}
	materials := cacheMaterials(row, col)
	want := []Material{
		{ItemID: 100, Amount: 2},
		{Amount: 5, Source: "NAILS"},
		{ItemID: 200, Amount: 1},
	}
	if !reflect.DeepEqual(materials, want) {
		t.Errorf("materials: got %+v, want %+v", materials, want)
	}
	// A trailing unpaired value is dropped (Data.Construction.js).
	row.Columns[col] = []any{int32(100), int32(2), int32(300)}
	if got := cacheMaterials(row, col); len(got) != 1 {
		t.Errorf("odd pairs: got %+v, want 1 material", got)
	}
}

// LoadFromCache with a nil defs loads the hand data only
// (NoCache mode).
func TestLoadFromCacheNilDefs(t *testing.T) {
	tables, err := LoadFromCache(nil)
	if err != nil {
		t.Fatalf("LoadFromCache(nil): %v", err)
	}
	if len(tables.Buildables) != 482 || len(tables.Rooms) != 28 {
		t.Errorf("nil-defs load: %d buildables, %d rooms", len(tables.Buildables), len(tables.Rooms))
	}
	if tables.HotspotIn("GARDEN", 15361) == nil {
		t.Error("nil-defs load: hotspotIn(GARDEN, 15361) is nil")
	}
}

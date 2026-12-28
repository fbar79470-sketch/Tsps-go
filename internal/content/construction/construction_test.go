package construction

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// testRegionSource adapts the seed cache's maps/definitions to
// the game template seams (the cmd/server cacheRegionSources
// precedent, which lives in package main and is not importable
// here). Template regions read CacheMaps directly in TS
// (TemplateRegionData.ts), so the template source is the
// unwrapped cache source.
type testRegionSource struct {
	maps *cache.CacheMaps
	defs *cache.CacheDefinitions
}

func (s *testRegionSource) RegionIDs() []int {
	if s.maps == nil {
		return nil
	}
	return s.maps.GetRegionIDs()
}

func (s *testRegionSource) RegionData(regionID int) (terrain, objects []byte, ok bool) {
	if s.maps == nil {
		return nil, nil, false
	}
	data, ok := s.maps.GetRegion(regionID)
	if !ok {
		return nil, nil, false
	}
	return data.TerrainData, data.ObjectData, true
}

func (s *testRegionSource) ObjectDef(id int) (game.ObjectDef, bool) {
	if s.defs == nil || id < 0 || id >= s.defs.GetCounts().Objects {
		return game.ObjectDef{}, false
	}
	def := s.defs.GetObject(id)
	if def == nil {
		return game.ObjectDef{}, false
	}
	return game.ObjectDef{SizeX: def.SizeX, SizeY: def.SizeY, ClipType: def.ClipType, BlocksProjectile: def.BlocksProjectile}, true
}

// sharedRealTables loads the real tables + template source
// once for the whole test process and shares them across
// tests: each loadRealTables call costs ~35s under -race
// (a full cache-definitions build), and fifteen Slice B
// tests reloading it pushed the package past Go's 10-minute
// test timeout. The store stays open for the test process
// (the template source reads region bytes through it).
var (
	sharedTablesOnce sync.Once
	sharedTables     *Tables
	sharedDefs       *cache.CacheDefinitions
	sharedTablesSkip string
)

func sharedRealTables(t *testing.T) (*Tables, *cache.CacheDefinitions) {
	t.Helper()
	sharedTablesOnce.Do(func() {
		store, err := cache.OpenStore(seedCachePath)
		if err != nil {
			sharedTablesSkip = "seed cache absent"
			return
		}
		keys, err := cache.LoadKeys(filepath.Join(seedCachePath, "keys.json"))
		if err != nil {
			store.Close()
			sharedTablesSkip = "cache keys absent"
			return
		}
		defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{
			Name: "osrs-242_2026-11-03", Game: cache.GameOldschool,
			Environment: "live", Revision: 242, Timestamp: "2026-11-03",
		}, store)
		if err != nil {
			store.Close()
			sharedTablesSkip = "NewCacheDefinitionsFromStore failed"
			return
		}
		tables, err := LoadFromCache(defs)
		if err != nil {
			store.Close()
			sharedTablesSkip = "LoadFromCache failed"
			return
		}
		maps, err := cache.NewCacheMapsFromStore(store, keys)
		if err != nil {
			store.Close()
			sharedTablesSkip = "NewCacheMapsFromStore failed"
			return
		}
		src := &testRegionSource{maps: maps, defs: defs}
		game.SetTemplateRegionSource(src, true)
		game.SetTemplateObjectDefSource(src)
		sharedTables, sharedDefs = tables, defs
	})
	if sharedTablesSkip != "" {
		t.Skipf("%s", sharedTablesSkip)
	}
	return sharedTables, sharedDefs
}

// Slice B tests: palette packing, room-cap rules, room
// place/remove/move rules, door masks, furniture choices
// and build-material gates, the max-house layout, and the
// advertisement row format. Table-backed tests use the
// real rev-242 cache via loadRealTables (tables_test.go)
// and skip when it is absent.

// ---- palette (palette.go) ----

func TestPackTemplateChunkRoundTrip(t *testing.T) {
	// packTemplateChunk (Palette.Construction.js
	// packTemplateChunk :26-34): 26-bit
	// plane<<24 | chunkX<<14 | chunkY<<3 | rotation<<1.
	packed := packTemplateChunk(100, 200, 2, 3)
	if packed>>24 != 2 {
		t.Errorf("packed plane: got %d, want 2", packed>>24)
	}
	if (packed>>14)&0x3ff != 100 {
		t.Errorf("packed chunkX: got %d, want 100", (packed>>14)&0x3ff)
	}
	if (packed>>3)&0x7ff != 200 {
		t.Errorf("packed chunkY: got %d, want 200", (packed>>3)&0x7ff)
	}
	if (packed>>1)&3 != 3 {
		t.Errorf("packed rotation: got %d, want 3", (packed>>1)&3)
	}
}

func TestRotateChunk(t *testing.T) {
	// rotateChunkX/Y (Palette.Construction.js
	// rotateChunkX/rotateChunkY :36-40): a 90-degree turn
	// maps (x, y) to (7-y, x) on an 8-wide chunk.
	for rotation := 0; rotation < 4; rotation++ {
		x, y := rotateHotspot(2, 5, rotation)
		if x < 0 || x > 7 || y < 0 || y > 7 {
			t.Errorf("rotateHotspot(2,5,%d) = (%d,%d), out of the 8x8 chunk", rotation, x, y)
		}
	}
	// Palette.Construction.js rotateChunkX/rotateChunkY
	// :14-30: rotation 1 maps (x, y) to (y, 7-x), rotation
	// 2 to (7-x, 7-y), rotation 3 to (7-y, x).
	if x, y := rotateHotspot(2, 5, 1); x != 5 || y != 5 {
		t.Errorf("rotateHotspot(2,5,1) = (%d,%d), want (5,5)", x, y)
	}
	if x, y := rotateHotspot(2, 5, 2); x != 5 || y != 2 {
		t.Errorf("rotateHotspot(2,5,2) = (%d,%d), want (5,2)", x, y)
	}
	if x, y := rotateHotspot(2, 5, 3); x != 2 || y != 2 {
		t.Errorf("rotateHotspot(2,5,3) = (%d,%d), want (2,2)", x, y)
	}
	if x, y := rotateHotspot(2, 5, 4); x != 2 || y != 5 {
		t.Errorf("rotateHotspot(2,5,4) = (%d,%d), want (2,5): rotation wraps", x, y)
	}
}

func TestEmptyHousePalette(t *testing.T) {
	palette := emptyHousePalette()
	if len(palette) != HousePlanes || len(palette[0]) != HouseSceneChunks || len(palette[0][0]) != HouseSceneChunks {
		t.Fatalf("empty palette shape: got %dx%dx%d, want %dx%dx%d", len(palette), len(palette[0]), len(palette[0][0]), HousePlanes, HouseSceneChunks, HouseSceneChunks)
	}
	for plane := range palette {
		for x := range palette[plane] {
			for y := range palette[plane][x] {
				if palette[plane][x][y] != -1 {
					t.Fatalf("empty palette[%d][%d][%d] = %d, want -1", plane, x, y, palette[plane][x][y])
				}
			}
		}
	}
}

// ---- room cap (instance.go) ----

func TestGetMaxRooms(t *testing.T) {
	// Instance.Construction.js getMaxRooms :874-879.
	cases := []struct{ level, want int }{
		{1, 24}, {25, 24}, {26, 25}, {32, 26}, {50, 29}, {95, 36}, {96, 37}, {98, 37}, {99, 38}, {126, 38},
	}
	for _, c := range cases {
		if got := getMaxRooms(c.level); got != c.want {
			t.Errorf("getMaxRooms(%d) = %d, want %d", c.level, got, c.want)
		}
	}
}

// testInstance builds a PlayerHouseInstance over the
// default house save with the real tables installed, plus
// the seed cache as the template-region source (door masks
// and template objects need it). Tables are loaded once
// and shared (sharedRealTables).
func testInstance(t *testing.T) (*shared, *PlayerHouseInstance) {
	t.Helper()
	tables, _ := sharedRealTables(t)
	old := plugin
	plugin = newShared()
	SetTables(tables)
	t.Cleanup(func() { plugin = old })
	return plugin, &PlayerHouseInstance{house: &House{Save: defaultHouse()}}
}

func TestCanPlaceRoom(t *testing.T) {
	s, inst := testInstance(t)
	_ = s
	parlour := plugin.tables.RoomByKey["PARLOUR"]
	if parlour == nil {
		t.Fatal("PARLOUR missing from tables")
	}
	// Occupied cell.
	if problem := inst.canPlaceRoom(parlour, RoomPosition{Floor: 1, X: 4, Y: 5}, 99); problem == nil {
		t.Error("canPlaceRoom on the occupied parlour cell: got nil, want a refusal")
	}
	// Outside the 8x8x3 grid.
	if problem := inst.canPlaceRoom(parlour, RoomPosition{Floor: 1, X: 8, Y: 0}, 99); problem == nil {
		t.Error("canPlaceRoom outside the grid: got nil, want a refusal")
	}
	// Too low a level: the throne room needs 99.
	throne := plugin.tables.RoomByKey["THRONE_ROOM"]
	if throne == nil {
		t.Fatal("THRONE_ROOM missing from tables")
	}
	if problem := inst.canPlaceRoom(throne, RoomPosition{Floor: 1, X: 4, Y: 6}, 1); problem == nil {
		t.Error("canPlaceRoom throne room at level 1: got nil, want a refusal")
	} else if msg, _ := problem.(string); !strings.Contains(msg, "Construction level") {
		t.Errorf("canPlaceRoom level refusal: got %v, want a Construction-level message", problem)
	}
	// Free cell, high level: placeable.
	if problem := inst.canPlaceRoom(parlour, RoomPosition{Floor: 1, X: 4, Y: 6}, 99); problem != nil {
		t.Errorf("canPlaceRoom free cell at 99: got %v, want nil", problem)
	}
	// Upper floor needs support below.
	if problem := inst.canPlaceRoom(parlour, RoomPosition{Floor: 2, X: 0, Y: 0}, 99); problem == nil {
		t.Error("canPlaceRoom on an unsupported upper cell: got nil, want a refusal")
	}
}

func TestCanRemoveRoom(t *testing.T) {
	_, inst := testInstance(t)
	// The garden holds the only exit portal: it cannot go.
	if problem := inst.canRemoveRoom(RoomPosition{Floor: 1, X: 4, Y: 4}); problem == nil {
		t.Error("canRemoveRoom on the only-exit-portal garden: got nil, want a refusal")
	}
	// The parlour has no such protection.
	if problem := inst.canRemoveRoom(RoomPosition{Floor: 1, X: 4, Y: 5}); problem != nil {
		t.Errorf("canRemoveRoom on the parlour: got %v, want nil", problem)
	}
	// Nothing there.
	if problem := inst.canRemoveRoom(RoomPosition{Floor: 1, X: 0, Y: 0}); problem == nil {
		t.Error("canRemoveRoom on an empty cell: got nil, want a refusal")
	}
}

func TestCanMoveRoom(t *testing.T) {
	_, inst := testInstance(t)
	// Moving the parlour onto the garden fails.
	if problem := inst.canMoveRoom(RoomPosition{Floor: 1, X: 4, Y: 5}, RoomPosition{Floor: 1, X: 4, Y: 4}, 99); problem == nil {
		t.Error("canMoveRoom onto an occupied cell: got nil, want a refusal")
	}
	// Moving it to a free cell is allowed.
	if problem := inst.canMoveRoom(RoomPosition{Floor: 1, X: 4, Y: 5}, RoomPosition{Floor: 1, X: 4, Y: 6}, 99); problem != nil {
		t.Errorf("canMoveRoom to a free cell: got %v, want nil", problem)
	}
}

func TestRoomPlaceRemoveMove(t *testing.T) {
	_, inst := testInstance(t)
	parlour := plugin.tables.RoomByKey["PARLOUR"]
	if parlour == nil {
		t.Fatal("PARLOUR missing from tables")
	}
	pos := RoomPosition{Floor: 1, X: 4, Y: 6}
	inst.placeRoom(pos, parlour, 0)
	if room := inst.getRoom(pos); room == nil || room.Key() != "PARLOUR" {
		t.Fatalf("placeRoom: got %+v, want PARLOUR at (1,4,6)", room)
	}
	if rotation := inst.rotateRoom(pos, 1); rotation != 1 {
		t.Errorf("rotateRoom: rotation got %d, want 1", rotation)
	}
	if room := inst.getRoom(pos); room.Rotation() != 1 {
		t.Errorf("rotateRoom: room rotation got %d, want 1", room.Rotation())
	}
	to := RoomPosition{Floor: 1, X: 5, Y: 6}
	if !inst.moveRoom(pos, to, 1, 99) {
		t.Fatal("moveRoom to a free cell: got false, want true")
	}
	if inst.getRoom(pos) != nil {
		t.Error("moveRoom: old cell still occupied")
	}
	if room := inst.getRoom(to); room == nil || room.Key() != "PARLOUR" {
		t.Fatalf("moveRoom: got %+v at the new cell, want PARLOUR", room)
	}
	inst.removeRoom(to)
	if inst.getRoom(to) != nil {
		t.Error("removeRoom: cell still occupied")
	}
}

func TestDoorMasks(t *testing.T) {
	_, inst := testInstance(t)
	// Gardens are outdoors: all four doorways.
	if mask := inst.templateDoorMask("GARDEN"); mask != 15 {
		t.Errorf("templateDoorMask(GARDEN) = %d, want 15 (outdoors)", mask)
	}
	// The parlour's mask comes from its template; it must
	// have at least one doorway.
	if mask := inst.templateDoorMask("PARLOUR"); mask == 0 {
		t.Error("templateDoorMask(PARLOUR) = 0, want at least one doorway")
	}
	// The garden next to the parlour sees the parlour's door.
	if mask := inst.getAdjacentDoorMask(RoomPosition{Floor: 1, X: 4, Y: 4}); mask == 0 {
		t.Error("getAdjacentDoorMask(garden) = 0, want the parlour's doorway")
	}
}

func TestFitsHouseDimensions(t *testing.T) {
	_, inst := testInstance(t)
	// The default house (garden + parlour) spans 2 cells;
	// at level 1 the size is min(7, 3+0) = 3, so a third
	// cell in line still fits but a far cell does not.
	if !inst.fitsHouseDimensions(RoomPosition{Floor: 1, X: 4, Y: 6}, 1, nil) {
		t.Error("fitsHouseDimensions(1,4,6) at level 1: got false, want true")
	}
	if inst.fitsHouseDimensions(RoomPosition{Floor: 1, X: 0, Y: 0}, 1, nil) {
		t.Error("fitsHouseDimensions(1,0,0) at level 1: got true, want false")
	}
}

// ---- furniture choices (furniture.go) ----

func TestHotspotChoices(t *testing.T) {
	s, _ := testInstance(t)
	parlour := s.tables.RoomByKey["PARLOUR"]
	if parlour == nil || len(parlour.Hotspots) == 0 {
		t.Fatal("PARLOUR has no hotspots in the tables")
	}
	for _, hotspotKey := range parlour.Hotspots {
		choices := s.hotspotChoices(hotspotKey)
		for _, choice := range choices {
			if choice == nil || choice.MenuRowID == 0 {
				t.Errorf("hotspotChoices(%s): choice with no menu row: %+v", hotspotKey, choice)
			}
		}
	}
	// An unknown hotspot has no choices.
	if choices := s.hotspotChoices("NO_SUCH_HOTSPOT"); len(choices) != 0 {
		t.Errorf("hotspotChoices(unknown) = %d choices, want 0", len(choices))
	}
}

func TestFurnitureCreationText(t *testing.T) {
	s, _ := testInstance(t)
	text := s.furnitureCreationText(&Buildable{Key: "WOODEN_CHAIR", Name: "Wooden chair", Level: 1, Experience: 10})
	if !strings.Contains(text, "Wooden chair") {
		t.Errorf("furnitureCreationText: got %q, want it to name the piece", text)
	}
}

// ---- build-material gates (furniture.go) ----

func TestGetBuildMaterialsNoTools(t *testing.T) {
	s, _ := testInstance(t)
	p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200, Z: 0})
	house := &House{Save: defaultHouse()}
	// The crude wooden chair is the level-1 chair (the plain
	// wooden chair needs level 8).
	buildable := s.tables.BuildableByKey["CRUDE_WOODEN_CHAIR"]
	if buildable == nil {
		t.Skip("CRUDE_WOODEN_CHAIR missing from tables")
	}
	_, problem := s.getBuildMaterials(p, house, nil, buildable)
	if problem == nil {
		t.Fatal("getBuildMaterials with no hammer or saw: got nil, want a refusal")
	}
	text, _ := problem.(string)
	if !strings.Contains(strings.ToLower(text), "hammer") && !strings.Contains(strings.ToLower(text), "saw") {
		t.Errorf("getBuildMaterials no-tools refusal: got %q, want it to name the missing tool", problem)
	}
}

// ---- max house (maxhouse.go) ----

func TestMaxLayout(t *testing.T) {
	s, _ := testInstance(t)
	save := defaultHouse()
	rooms := s.maxLayout(save)
	garden := rooms[1][4][4]
	if garden == nil || garden.Key() != "GARDEN" {
		t.Fatalf("maxLayout garden: got %+v, want GARDEN at (1,4,4)", garden)
	}
	if garden.Furniture("CENTERPIECE") != "EXIT_PORTAL" {
		t.Errorf("maxLayout garden centrepiece: got %q, want EXIT_PORTAL", garden.Furniture("CENTERPIECE"))
	}
	count := 0
	for plane := 0; plane < 3; plane++ {
		for x := 0; x < 8; x++ {
			for y := 0; y < 8; y++ {
				if rooms[plane][x][y] != nil {
					count++
					if len(rooms[plane][x][y].FurnitureMap()) == 0 {
						t.Errorf("maxLayout room %s at (%d,%d,%d) has no furniture", rooms[plane][x][y].Key(), plane, x, y)
					}
				}
			}
		}
	}
	if count < 20 {
		t.Errorf("maxLayout room count: got %d, want at least 20", count)
	}
}

// ---- adverts (house.go) ----

func TestAdvertisementRow(t *testing.T) {
	s, _ := testInstance(t)
	_ = s
	p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200, Z: 0})
	row := s.advertisementRow(p)
	// name|location|level|altar|nexus|jewellery|pool|
	// spellbook|armour|time| (House.Construction.js
	// advertisementRow).
	parts := strings.Split(row, "|")
	if len(parts) < 10 {
		t.Fatalf("advertisementRow: got %q, want at least 10 |-separated fields", row)
	}
	if parts[0] != "tester" {
		t.Errorf("advertisementRow name: got %q, want tester", parts[0])
	}
}

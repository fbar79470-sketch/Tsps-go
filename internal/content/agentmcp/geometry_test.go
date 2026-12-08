package agentmcp

import (
	"math"
	"testing"
)

func tilesEqual(t *testing.T, got, want []geoTile) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("tiles = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tiles[%d] = %v, want %v (all: %v)", i, got[i], want[i], got)
		}
	}
}

func hasTile(tiles []geoTile, x, y int) bool {
	for _, tl := range tiles {
		if tl.X == x && tl.Y == y {
			return true
		}
	}
	return false
}

func TestGeoLine(t *testing.T) {
	tilesEqual(t, geoLine(0, 0, 3, 3), []geoTile{{0, 0}, {1, 1}, {2, 2}, {3, 3}})
	tilesEqual(t, geoLine(5, 5, 5, 5), []geoTile{{5, 5}})
	// Shallow slope rounds half up: y = 0, 0.5->1, 1.
	tilesEqual(t, geoLine(0, 0, 2, 1), []geoTile{{0, 0}, {1, 1}, {2, 1}})
	tilesEqual(t, geoLine(3, 0, 0, 0), []geoTile{{3, 0}, {2, 0}, {1, 0}, {0, 0}})
}

func TestGeoRing(t *testing.T) {
	ring := geoRing(10, 10, 4, 1, 0, 0)
	if !hasTile(ring, 14, 10) || !hasTile(ring, 10, 14) || !hasTile(ring, 6, 10) {
		t.Fatalf("ring missing cardinal tiles: %v", ring)
	}
	if hasTile(ring, 10, 10) {
		t.Fatal("ring includes its centre")
	}
	// A 90-degree gap centred east (angle 0) opens the east side.
	gapped := geoRing(10, 10, 4, 1, 90, 0)
	if hasTile(gapped, 14, 10) {
		t.Fatal("gap did not open east")
	}
	if !hasTile(gapped, 6, 10) || !hasTile(gapped, 10, 14) {
		t.Fatal("gap removed tiles outside the arc")
	}
	// Thickness grows outward: radius 4 thickness 3 reaches 5.
	thick := geoRing(10, 10, 4, 3, 0, 0)
	if !hasTile(thick, 15, 10) || !hasTile(thick, 13, 10) {
		t.Fatalf("thick ring wrong: %v", thick)
	}
	if len(thick) <= len(ring) {
		t.Fatal("thick ring not larger than thin ring")
	}
}

func TestGeoBox(t *testing.T) {
	box := geoBox(0, 0, 4, 4, "", 1)
	if len(box) != 16 {
		t.Fatalf("5x5 outline = %d tiles, want 16", len(box))
	}
	if hasTile(box, 2, 2) {
		t.Fatal("box includes interior")
	}
	door := geoBox(0, 0, 4, 4, "south", 1)
	if len(door) != 15 || hasTile(door, 2, 0) {
		t.Fatalf("south door wrong: %v", door)
	}
	wide := geoBox(0, 0, 4, 4, "east", 3)
	if hasTile(wide, 4, 1) || hasTile(wide, 4, 2) || hasTile(wide, 4, 3) || !hasTile(wide, 4, 0) {
		t.Fatalf("east door width 3 wrong: %v", wide)
	}
	// Corners normalize.
	tilesEqual(t, geoBox(2, 2, 0, 0, "", 1), geoBox(0, 0, 2, 2, "", 1))
}

func TestGeoTowerRepeatedAvenue(t *testing.T) {
	tower := geoTower(10, 20, 3, 2)
	if len(tower) != 6 || tower[0] != (geoTile{10, 20}) || tower[5] != (geoTile{12, 21}) {
		t.Fatalf("tower = %v", tower)
	}
	tilesEqual(t, geoRepeated(0, 0, 8, 0, 4), []geoTile{{0, 0}, {4, 0}, {8, 0}})
	avenue := geoAvenue(0, 0, 8, 0, 3, 4)
	tilesEqual(t, avenue, []geoTile{{0, 3}, {0, -3}, {4, 3}, {4, -3}, {8, 3}, {8, -3}})
	vertical := geoAvenue(0, 0, 0, 8, 2, 8)
	tilesEqual(t, vertical, []geoTile{{2, 0}, {-2, 0}, {2, 8}, {-2, 8}})
}

func TestGeoRotate(t *testing.T) {
	in := []geoTile{{11, 10}, {12, 10}}
	tilesEqual(t, geoRotate(in, 90, 10, 10), []geoTile{{10, 9}, {10, 8}})
	tilesEqual(t, geoRotate(in, 180, 10, 10), []geoTile{{9, 10}, {8, 10}})
	tilesEqual(t, geoRotate(in, 360, 10, 10), in)
	// TS turns = degrees/90 fractionally: 45 still turns once.
	tilesEqual(t, geoRotate(in, 45, 10, 10), []geoTile{{10, 9}, {10, 8}})
	if in[0] != (geoTile{11, 10}) {
		t.Fatal("geoRotate mutated its input")
	}
}

func TestFacingAndFootprint(t *testing.T) {
	if facingFor(10, 10, 14, 11) != 1 || facingFor(10, 10, 11, 14) != 0 || facingFor(10, 10, 12, 12) != 0 {
		t.Fatal("facingFor wrong")
	}
	if w, h := footprint(10, 0, 2, 3); w != 2 || h != 3 {
		t.Fatalf("footprint even = %d,%d", w, h)
	}
	if w, h := footprint(10, 1, 2, 3); w != 3 || h != 2 {
		t.Fatalf("footprint odd = %d,%d", w, h)
	}
	if w, h := footprint(0, 1, 2, 3); w != 1 || h != 1 {
		t.Fatalf("footprint wall = %d,%d", w, h)
	}
	if w, h := footprint(22, 3, 2, 3); w != 3 || h != 2 {
		t.Fatalf("footprint decor = %d,%d", w, h)
	}
}

func TestRotateLocAndOffset(t *testing.T) {
	// A 2-wide loc at dx=1 in a 5x4 template, one turn:
	// dx'=dy=0, dy'=5-1-2=2, face 0->1.
	got := rotateLoc(locAt{DX: 1, DY: 0, Z: 2, Type: 10, Face: 0}, 1, 5, 4, 2, 1)
	if got != (locAt{DX: 0, DY: 2, Z: 2, Type: 10, Face: 1}) {
		t.Fatalf("rotateLoc = %+v", got)
	}
	// Four turns come home.
	if back := rotateLoc(got, 3, 4, 5, 2, 1); back != (locAt{DX: 1, DY: 0, Z: 2, Type: 10, Face: 0}) {
		t.Fatalf("rotateLoc round trip = %+v", back)
	}
	if x, y := rotateOffset(1, 0, 1, 5, 4); x != 0 || y != 3 {
		t.Fatalf("rotateOffset = %d,%d", x, y)
	}
	if x, y := rotateOffset(1, 0, 4, 5, 4); x != 1 || y != 0 {
		t.Fatalf("rotateOffset full turn = %d,%d", x, y)
	}
}

func TestWallPathCorner(t *testing.T) {
	pieces, openings := wallPath([][2]int{{0, 0}, {2, 0}, {2, 2}}, false, nil, "left", "")
	want := []wallPiece{{0, 0, 0, 3}, {1, 0, 2, 2}, {1, 1, 0, 2}}
	if len(openings) != 0 || len(pieces) != len(want) {
		t.Fatalf("pieces = %v openings = %v", pieces, openings)
	}
	for i := range want {
		if pieces[i] != want[i] {
			t.Fatalf("pieces[%d] = %+v, want %+v", i, pieces[i], want[i])
		}
	}
	// Right side puts the walls on the other tiles and adds a
	// corner post at the outside of the turn.
	pieces, _ = wallPath([][2]int{{0, 0}, {2, 0}, {2, 2}}, false, nil, "right", "")
	want = []wallPiece{{0, -1, 0, 1}, {1, -1, 0, 1}, {2, 0, 0, 0}, {2, 1, 0, 0}, {2, -1, 1, 0}}
	if len(pieces) != len(want) {
		t.Fatalf("right pieces = %v", pieces)
	}
	for i := range want {
		if pieces[i] != want[i] {
			t.Fatalf("right pieces[%d] = %+v, want %+v", i, pieces[i], want[i])
		}
	}
}

func TestWallPathGapAndDiagonal(t *testing.T) {
	pieces, openings := wallPath([][2]int{{0, 0}, {2, 0}, {2, 2}}, false, [][2]int{{1, 0}}, "left", "")
	if len(openings) != 1 || openings[0] != (wallPiece{1, 0, 0, 3}) {
		t.Fatalf("openings = %v", openings)
	}
	// The gapped edge leaves tile (1,0) with only its east wall.
	found := false
	for _, p := range pieces {
		if p.X == 1 && p.Y == 0 {
			found = p == wallPiece{1, 0, 0, 2}
		}
	}
	if !found {
		t.Fatalf("gapped corner piece wrong: %v", pieces)
	}
	pieces, _ = wallPath([][2]int{{0, 0}, {2, 2}}, false, nil, "left", "")
	want := []wallPiece{{0, 0, 9, 2}, {1, 1, 9, 2}}
	if len(pieces) != 2 || pieces[0] != want[0] || pieces[1] != want[1] {
		t.Fatalf("diagonal pieces = %v", pieces)
	}
}

func TestWallPathClosedFacing(t *testing.T) {
	square := [][2]int{{0, 0}, {4, 0}, {4, 4}, {0, 4}}
	out, _ := wallPath(square, true, nil, "left", "out")
	if len(out) == 0 || out[0] != (wallPiece{0, -1, 0, 1}) {
		t.Fatalf("facing out first piece = %v", out)
	}
	in, _ := wallPath(square, true, nil, "left", "in")
	// Tile (0,0) takes the bottom run's south wall and the
	// closing run's west wall: an L corner, face 3.
	if len(in) == 0 || in[0] != (wallPiece{0, 0, 2, 3}) {
		t.Fatalf("facing in first piece = %v", in)
	}
}

func TestHipRoof(t *testing.T) {
	pieces := hipRoof(0, 0, 5, 5, 2)
	if len(pieces) != 25 {
		t.Fatalf("5x5 roof = %d pieces, want 25", len(pieces))
	}
	byType := map[int]int{}
	var flat *roofPiece
	corners := map[geoTile]roofPiece{}
	for i, p := range pieces {
		byType[p.Type]++
		if p.Type == roofFlat {
			flat = &pieces[i]
		}
		if p.Type == roofEaveCorner {
			corners[geoTile{p.X, p.Y}] = p
		}
		if p.Z != 2 {
			t.Fatalf("piece %+v not on plane 2", p)
		}
	}
	if byType[roofEave] != 12 || byType[roofEaveCorner] != 4 || byType[roofSlope] != 4 || byType[roofSlopeCorner] != 4 || byType[roofFlat] != 1 {
		t.Fatalf("roof type counts = %v", byType)
	}
	if flat == nil || *flat != (roofPiece{2, 2, 2, roofFlat, 0}) {
		t.Fatalf("flat = %+v", flat)
	}
	if corners[geoTile{0, 0}].Face != 1 || corners[geoTile{4, 0}].Face != 0 ||
		corners[geoTile{4, 4}].Face != 3 || corners[geoTile{0, 4}].Face != 2 {
		t.Fatalf("eave corner faces = %v", corners)
	}
	// A 1-wide roof is all flat tops on its plane.
	thin := hipRoof(0, 0, 3, 1, 2)
	if len(thin) != 3 {
		t.Fatalf("thin roof = %v", thin)
	}
	for _, p := range thin {
		if p.Type != roofFlat || p.Z != 2 {
			t.Fatalf("thin piece = %+v", p)
		}
	}
	// A 7x7 roof climbs: eaves+slopes on plane 2, slopes on 3.
	big := hipRoof(0, 0, 7, 7, 2)
	planes := map[int]bool{}
	for _, p := range big {
		planes[p.Z] = true
	}
	if !planes[2] || !planes[3] {
		t.Fatalf("7x7 roof planes = %v", planes)
	}
}

func TestLevelPlan(t *testing.T) {
	heightAt := func(x, y int) *int {
		if x == 2 && y == 2 {
			return nil
		}
		h := 10
		if x == 0 && y == 0 {
			h = 20
		}
		return &h
	}
	res := levelPlan(heightAt, 0, 0, 1, 1, 1, nil)
	if res.Level == nil || *res.Level != 10 {
		t.Fatalf("level = %v", res.Level)
	}
	if res.Spread != 10 || res.Unknown != 1 || res.Moved != 2 {
		t.Fatalf("spread/unknown/moved = %d/%d/%d", res.Spread, res.Unknown, res.Moved)
	}
	if len(res.Tiles) != 25 {
		t.Fatalf("tiles = %d, want 25", len(res.Tiles))
	}
	none := levelPlan(func(x, y int) *int { return nil }, 0, 0, 1, 1, 2, nil)
	if none.Level != nil || len(none.Tiles) != 0 || none.Unknown != 9 {
		t.Fatalf("none-known plan = %+v", none)
	}
	// Blend ring moves partway; keep() protects its tile.
	heights := func(x, y int) *int {
		h := 10
		if x == -1 && y == 0 || x == 3 && y == 0 {
			h = 20
		}
		return &h
	}
	keep := func(x, y int) bool { return x == -1 && y == 0 }
	res = levelPlan(heights, 0, 0, 1, 1, 1, keep)
	for _, tl := range res.Tiles {
		if tl.X == -1 && tl.Y == 0 {
			t.Fatal("kept tile was levelled")
		}
		if tl.X == 3 && tl.Y == 0 && tl.Height != 15 {
			t.Fatalf("blend tile height = %d, want 15", tl.Height)
		}
	}
}

func TestFurnishPlan(t *testing.T) {
	ladder := 100
	room := furnishRoom{X0: 0, Y0: 0, X1: 4, Y1: 4, Door: "south", DoorX: 2, DoorY: 0, Ladder: &ladder}
	items := []furnishItem{
		{ID: 200, Place: "wall", Size: [2]int{1, 2}, HasSize: true},
		{ID: 300, Place: "corner"},
		{ID: 400, Place: "centre", Chairs: []int{401, 402}},
		{ID: 500, Place: "bogus"},
	}
	placed, skipped := furnishPlan(room, items)
	want := []furnishPlaced{
		{ID: 100, X: 1, Y: 4, Face: 1, Role: "ladder"},
		{ID: 200, X: 4, Y: 2, Face: 0, Role: "wall"},
		{ID: 300, X: 0, Y: 0, Face: 0, Role: "corner"},
		{ID: 400, X: 1, Y: 2, Face: 0, Role: "centre"},
		{ID: 401, X: 1, Y: 1, Face: 1, Role: "chair"},
		{ID: 402, X: 1, Y: 3, Face: 3, Role: "chair"},
	}
	if len(placed) != len(want) {
		t.Fatalf("placed = %+v", placed)
	}
	for i := range want {
		if placed[i] != want[i] {
			t.Fatalf("placed[%d] = %+v, want %+v", i, placed[i], want[i])
		}
	}
	if len(skipped) != 0 {
		t.Fatalf("skipped = %+v (bogus place must be ignored)", skipped)
	}
	// A room that is all corridor fits nothing.
	narrow := furnishRoom{X0: 0, Y0: 0, X1: 0, Y1: 2, Door: "south", DoorX: 0, DoorY: 0}
	placed, skipped = furnishPlan(narrow, []furnishItem{{ID: 200, Place: "wall"}})
	if len(placed) != 0 || len(skipped) != 1 || skipped[0].Role != "wall" {
		t.Fatalf("narrow placed=%+v skipped=%+v", placed, skipped)
	}
}

func TestJSNumber(t *testing.T) {
	cases := []struct {
		in   string
		want float64
		ok   bool
	}{
		{"", 0, true},
		{"  42 ", 42, true},
		{"-3.5", -3.5, true},
		{".5", 0.5, true},
		{"5.", 5, true},
		{"1e3", 1000, true},
		{"0x1F", 31, true},
		{"0b101", 5, true},
		{"0o17", 15, true},
		{"-0x10", 0, false},
		{"12a", 0, false},
		{"1_000", 0, false},
		{"0x", 0, false},
		{".", 0, false},
		{"+", 0, false},
	}
	for _, c := range cases {
		got, ok := jsNumber(c.in)
		if ok != c.ok || ok && got != c.want {
			t.Errorf("jsNumber(%q) = %v,%v want %v,%v", c.in, got, ok, c.want, c.ok)
		}
	}
	if v, ok := jsNumber("Infinity"); !ok || !math.IsInf(v, 1) {
		t.Errorf("Infinity = %v,%v", v, ok)
	}
	if v, ok := jsNumber("-Infinity"); !ok || !math.IsInf(v, -1) {
		t.Errorf("-Infinity = %v,%v", v, ok)
	}
	if v, ok := jsNumber("1e999"); !ok || !math.IsInf(v, 1) {
		t.Errorf("1e999 = %v,%v, want +Inf", v, ok)
	}
}

func TestNormalizeRectEdit(t *testing.T) {
	minX, minY, maxX, maxY, err := normalizeRectEdit(10, 20, 5, 15)
	if err != nil || minX != 5 || minY != 15 || maxX != 10 || maxY != 20 {
		t.Fatalf("rect = %d,%d,%d,%d,%v", minX, minY, maxX, maxY, err)
	}
	if _, _, _, _, err := normalizeRectEdit(-1, 0, 5, 5); err == nil ||
		err.Error() != "Tile x1=-1 is outside the world (0-16383)" {
		t.Fatalf("x1 err = %v", err)
	}
	if _, _, _, _, err := normalizeRectEdit(0, 0, 5, 20000); err == nil ||
		err.Error() != "Tile y2=20000 is outside the world (0-16383)" {
		t.Fatalf("y2 err = %v", err)
	}
	if _, _, _, _, err := normalizeRectEdit(0, 0, 100, 100); err == nil ||
		err.Error() != "Rectangle covers 10201 tiles; split it under 4096" {
		t.Fatalf("area err = %v", err)
	}
	// Exactly 4096 tiles passes.
	if _, _, _, _, err := normalizeRectEdit(0, 0, 63, 63); err != nil {
		t.Fatalf("4096-tile rect rejected: %v", err)
	}
}

package agentmcp

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
)

// Phase 72b: the loc-sizes.json verbatim import (Tyler
// approved 2026-12-09). Generated from the cache by
// client/scripts/cache/dump-loc-sizes.ts; regenerate,
// don't edit. These tests pin the exact approved bytes
// and the loader/lookup semantics (EditSizes.AgentMcp.js).

const locSizesSHA256 = "8009d57ba03ffcb1305984b8e0e568538abaa41197ae0bd44016042dd3497274"

func TestLocSizesImportHash(t *testing.T) {
	raw, err := os.ReadFile("../../../data/definitions/loc-sizes.json")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != locSizesSHA256 {
		t.Fatalf("loc-sizes.json SHA-256 = %s, want approved %s", got, locSizesSHA256)
	}
	if len(raw) != 2214247 {
		t.Fatalf("loc-sizes.json size = %d, want 2214247", len(raw))
	}
}

func loadRealLocSizes(t *testing.T) *LocSizes {
	t.Helper()
	raw, err := os.ReadFile("../../../data/definitions/loc-sizes.json")
	if err != nil {
		t.Fatal(err)
	}
	sizes, err := ParseLocSizes(raw)
	if err != nil {
		t.Fatal(err)
	}
	return sizes
}

func TestLocSizesParseReal(t *testing.T) {
	sizes := loadRealLocSizes(t)
	if sizes.Count() == 0 {
		t.Fatal("no locs parsed")
	}
	// Every entry carries at least one shape with
	// non-negative dimensions.
	for id, byShape := range sizes.byID {
		if len(byShape) == 0 {
			t.Fatalf("loc %d has no shapes", id)
		}
		for shape, size := range byShape {
			if shape < 0 || shape > 22 {
				t.Fatalf("loc %d shape %d out of range", id, shape)
			}
			if size.Width < 0 || size.Depth < 0 || size.Height < 0 {
				t.Fatalf("loc %d shape %d negative size %+v", id, shape, size)
			}
		}
	}
}

func TestLocSizesLookup(t *testing.T) {
	sizes, err := ParseLocSizes([]byte(`{"locs": {
		"10": [[0, 128, 16, 296, 296], [2, 128, 128, 296, 296]],
		"11": [[10, 64, 64, 100, 100]],
		"12": [[10, 64, 64, 100, 100], [0, 128, 16, 200, 200]]
	}}`))
	if err != nil {
		t.Fatal(err)
	}
	if size, ok := sizes.SizeOf(10, 0); !ok || size.Height != 296 {
		t.Fatalf("SizeOf(10,0) = %+v,%v", size, ok)
	}
	if _, ok := sizes.SizeOf(10, 9); ok {
		t.Fatal("SizeOf(10,9) answered without a shape-9 model")
	}
	// A single scenery model answers for the scenery
	// shapes.
	if size, ok := sizes.SizeOf(11, 22); !ok || size.Height != 100 {
		t.Fatalf("SizeOf(11,22) = %+v,%v", size, ok)
	}
	if size, ok := sizes.SizeOf(11, 11); !ok || size.Height != 100 {
		t.Fatalf("SizeOf(11,11) = %+v,%v", size, ok)
	}
	// Two models: no scenery fallback.
	if _, ok := sizes.SizeOf(12, 22); ok {
		t.Fatal("SizeOf(12,22) answered with two models")
	}
	if got := sizes.SizesOf(10); len(got) != 2 || got["0"].Height != 296 {
		t.Fatalf("SizesOf(10) = %v", got)
	}
	if got := sizes.SizesOf(999); got != nil {
		t.Fatalf("SizesOf(999) = %v, want nil", got)
	}
	// A nil index reads as the absent file.
	var absent *LocSizes
	if _, ok := absent.SizeOf(10, 0); ok {
		t.Fatal("nil index answered SizeOf")
	}
	if got := absent.SizesOf(10); got != nil {
		t.Fatalf("nil index SizesOf = %v", got)
	}
	if absent.Count() != 0 {
		t.Fatal("nil index Count != 0")
	}
}

func TestLocSizeDifference(t *testing.T) {
	a := LocSize{Width: 128, Depth: 16, Height: 296, Top: 296}
	b := LocSize{Width: 100, Depth: 16, Height: 250, Top: 300}
	if got := locSizeDifference(a, b); got != 46 {
		t.Fatalf("difference = %d, want 46", got)
	}
	if got := locSizeDifference(a, a); got != 0 {
		t.Fatalf("self difference = %d, want 0", got)
	}
}

func syntheticSizes(t *testing.T) *LocSizes {
	t.Helper()
	sizes, err := ParseLocSizes([]byte(`{"locs": {
		"10": [[0, 128, 16, 296, 296]],
		"11": [[0, 128, 16, 296, 296]],
		"12": [[0, 128, 16, 286, 296]],
		"13": [[0, 128, 16, 196, 296]],
		"14": [[2, 128, 128, 296, 296]]
	}}`))
	if err != nil {
		t.Fatal(err)
	}
	return sizes
}

func TestFindSimilarLocsTool(t *testing.T) {
	saved := rt.seams
	rt.seams = Seams{LocSizes: syntheticSizes(t)}
	defer func() { rt.seams = saved }()

	out, err := call71bTool(t, "find_similar_locs", `{"id":10,"shape":0}`)
	if err != nil {
		t.Fatal(err)
	}
	result := out.(map[string]any)
	if result["count"] != 2 {
		t.Fatalf("count = %v, want 2 (%v)", result["count"], result)
	}
	matches := result["matches"].([]map[string]any)
	if matches[0]["id"] != 11 || matches[0]["difference"] != 0 {
		t.Fatalf("match[0] = %v, want id 11 diff 0", matches[0])
	}
	if matches[1]["id"] != 12 || matches[1]["difference"] != 10 {
		t.Fatalf("match[1] = %v, want id 12 diff 10", matches[1])
	}
	if size := result["size"].(LocSize); size.Height != 296 {
		t.Fatalf("size = %+v", size)
	}
	// Tolerance 0 keeps only the exact match; limit
	// slices after ranking.
	out, err = call71bTool(t, "find_similar_locs", `{"id":10,"shape":0,"tolerance":0}`)
	if err != nil {
		t.Fatal(err)
	}
	if got := out.(map[string]any)["count"]; got != 1 {
		t.Fatalf("tolerance 0 count = %v, want 1", got)
	}
	// Errors name the measured shapes, or the missing
	// model.
	if _, err := call71bTool(t, "find_similar_locs", `{"id":10,"shape":9}`); err == nil ||
		err.Error() != "No size for loc 10 in shape 9; it has shapes 0" {
		t.Fatalf("shape error = %v", err)
	}
	if _, err := call71bTool(t, "find_similar_locs", `{"id":999}`); err == nil ||
		err.Error() != "No size for loc 999 in shape 10; it has no measured model" {
		t.Fatalf("unmeasured error = %v", err)
	}
}

func TestCaptureSizeWarnings(t *testing.T) {
	sizes, err := ParseLocSizes([]byte(`{"locs": {
		"10": [[0, 128, 16, 296, 296]],
		"11": [[2, 128, 128, 400, 400]],
		"12": [[0, 128, 16, 300, 300]]
	}}`))
	if err != nil {
		t.Fatal(err)
	}
	saved := rt.seams
	rt.seams = Seams{LocSizes: sizes}
	defer func() { rt.seams = saved }()

	style := &editStyle{Wall: 10, Corner: intPtr(11), Door: intPtr(12)}
	wallSize, warnings := captureSizeWarnings(style)
	if size, ok := wallSize.(LocSize); !ok || size.Height != 296 {
		t.Fatalf("wallSize = %v", wallSize)
	}
	if len(warnings) != 1 || warnings[0] != "corner 11 is 400 tall, the wall 296" {
		t.Fatalf("warnings = %v", warnings)
	}
	// Unmeasured wall: null size, no warnings.
	wallSize, warnings = captureSizeWarnings(&editStyle{Wall: 999})
	if wallSize != nil || len(warnings) != 0 {
		t.Fatalf("unmeasured wallSize=%v warnings=%v", wallSize, warnings)
	}
}

func TestPlanHouseRealGaps(t *testing.T) {
	sizes, err := ParseLocSizes([]byte(`{"locs": {
		"23818": [[0, 128, 16, 400, 400]],
		"9999": [[12, 128, 128, 200, 200]]
	}}`))
	if err != nil {
		t.Fatal(err)
	}
	saved := rt.seams
	rt.seams = Seams{LocSizes: sizes}
	defer func() { rt.seams = saved }()

	style := &editStyle{Wall: 23818, Corner: intPtr(23818), Door: intPtr(11773), Roof: intPtr(9999)}
	_, edits, _, err := planHouse(style, "tall", 100, 200, 6, 5, 1, "south", 1, true, nil, false, false)
	if err != nil {
		t.Fatal(err)
	}
	// Wall 400 tall -> gap 50 on plane 1; roof slope
	// 200 -> gap 25 on planes 2-3.
	seen := map[int]int{}
	for _, e := range edits {
		if e.Kind == "height" {
			seen[e.Plane] = e.LocID
		}
	}
	if seen[1] != 50 || seen[2] != 25 || seen[3] != 25 {
		t.Fatalf("height gaps by plane = %v, want 1:50 2:25 3:25", seen)
	}
}

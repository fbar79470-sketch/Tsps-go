package agentmcp

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestCollapsePlacements(t *testing.T) {
	in := []placement{
		{ID: 1, X: 10, Y: 10, Z: 0, Type: 10, Face: 0},
		{ID: 2, X: 11, Y: 10, Z: 0, Type: 10, Face: 0},
		{ID: 3, X: 10, Y: 10, Z: 0, Type: 10, Face: 2}, // same slot as first: wins, moves last
		{ID: 4, X: 10, Y: 10, Z: 0, Type: 0, Face: 0},  // different type: own slot
	}
	out, overlapped := collapsePlacements(in)
	if overlapped != 1 || len(out) != 3 {
		t.Fatalf("collapsed = %v overlapped %d", out, overlapped)
	}
	if out[0].ID != 2 || out[1].ID != 3 || out[2].ID != 4 {
		t.Fatalf("order = %v, want ids 2,3,4", out)
	}
}

func TestApplyPlacementsGuards(t *testing.T) {
	big := make([]placement, maxBatch+1)
	if _, err := applyPlacements(big); err == nil ||
		err.Error() != fmt.Sprintf("Batch of %d exceeds %d; split the build", maxBatch+1, maxBatch) {
		t.Fatalf("batch err = %v", err)
	}
	res, err := applyPlacements(nil)
	if err != nil {
		t.Fatal(err)
	}
	if res["placed"] != 0 || res["persisted"] != 0 || res["overlapped"] != 0 || res["replaced"] != 0 {
		t.Fatalf("empty result = %v", res)
	}
	if skipped, ok := res["skipped"].([]any); !ok || len(skipped) != 0 {
		t.Fatalf("skipped = %v, want []", res["skipped"])
	}
	// An impossible id fails validation before anything is placed.
	_, err = applyPlacements([]placement{{ID: 1 << 30, X: 100, Y: 100, Z: 0, Type: 10, Face: 0}})
	if err == nil || !strings.Contains(err.Error(), "Nothing was placed: 1 placement(s) are invalid") ||
		!strings.Contains(err.Error(), "Unknown object id 1073741824") {
		t.Fatalf("invalid err = %v", err)
	}
	// Validation order is id before tile (TS validate), and
	// every invalid placement is reported with its index.
	_, err = applyPlacements([]placement{
		{ID: 1 << 30, X: -1, Y: 100, Z: 0, Type: 10, Face: 0},
		{ID: 1 << 30, X: 100, Y: 100, Z: 9, Type: 10, Face: 0},
	})
	if err == nil || !strings.Contains(err.Error(), "Nothing was placed: 2 placement(s) are invalid") ||
		!strings.Contains(err.Error(), `"index":0`) || !strings.Contains(err.Error(), `"index":1`) ||
		!strings.Contains(err.Error(), "Unknown object id 1073741824") {
		t.Fatalf("order err = %v", err)
	}
}

func TestResolveValueAndNumeric(t *testing.T) {
	params := map[string]any{"radius": 4, "name": "gate"}
	if v, err := resolveValue("$radius", params); err != nil || v != 4 {
		t.Fatalf("$radius = %v,%v", v, err)
	}
	if v, err := resolveValue("-$radius", params); err != nil || v != -4.0 {
		t.Fatalf("-$radius = %v,%v", v, err)
	}
	if v, err := resolveValue("plain", params); err != nil || v != "plain" {
		t.Fatalf("plain = %v,%v", v, err)
	}
	if _, err := resolveValue("$missing", params); err == nil || err.Error() != `Unknown parameter "missing"` {
		t.Fatalf("missing err = %v", err)
	}
	if _, err := resolveValue("-$name", params); err == nil ||
		err.Error() != `Cannot negate the non-number parameter "name"` {
		t.Fatalf("negate err = %v", err)
	}
	if n, err := numeric(undefinedValue, params, 7); err != nil || n != 7 {
		t.Fatalf("numeric fallback = %d,%v", n, err)
	}
	if n, err := numeric("-2", params, 0); err != nil || n != -2 {
		t.Fatalf("numeric string = %d,%v", n, err)
	}
	if n, err := numeric(2.5, params, 0); err != nil || n != 3 {
		t.Fatalf("numeric round half up = %d,%v", n, err)
	}
	if _, err := numeric("abc", params, 0); err == nil || err.Error() != `Expected a number, got "abc"` {
		t.Fatalf("numeric err = %v", err)
	}
}

func TestMaterialID(t *testing.T) {
	params := map[string]any{"wall": "castle_wall"}
	if id, err := materialID("$wall", params); err != nil || id != 16519 {
		t.Fatalf("material $wall = %d,%v", id, err)
	}
	if id, err := materialID(42, params); err != nil || id != 42 {
		t.Fatalf("material numeric = %d,%v", id, err)
	}
	if id, err := materialID("1234", params); err != nil || id != 1234 {
		t.Fatalf("material numeric string = %d,%v", id, err)
	}
	_, err := materialID("mithril", params)
	if err == nil || !strings.HasPrefix(err.Error(), `Unknown material "mithril"; known: castle_wall, battlement`) {
		t.Fatalf("material err = %v", err)
	}
}

func TestPlanPresetHouse(t *testing.T) {
	plan, err := planPreset(presets["house"], 100, 200, map[string]any{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	// 5x5 outline (16) minus the south doorway (1).
	if len(plan) != 15 {
		t.Fatalf("house placements = %d, want 15: %v", len(plan), plan)
	}
	for _, p := range plan {
		if p.ID != 16519 {
			t.Fatalf("house placement id = %d", p.ID)
		}
		if p.X == 102 && p.Y == 200 {
			t.Fatal("doorway tile was placed")
		}
		if p.Z != 0 || p.Type != 10 {
			t.Fatalf("placement = %+v", p)
		}
	}
	summary := summarizePlacements(plan)
	if summary["count"] != 15 {
		t.Fatalf("summary count = %v", summary["count"])
	}
	bounds, _ := summary["bounds"].(map[string]any)
	if bounds["x1"] != 100 || bounds["y1"] != 200 || bounds["x2"] != 104 || bounds["y2"] != 204 {
		t.Fatalf("bounds = %v", bounds)
	}
	byID, _ := summary["byObjectId"].(map[string]int)
	if byID["16519"] != 15 {
		t.Fatalf("byObjectId = %v", byID)
	}
	// Params override: a 3x3 house with a north door.
	small, err := planPreset(presets["house"], 0, 0, map[string]any{"width": 3, "height": 3, "doorSide": "north"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(small) != 7 {
		t.Fatalf("small house = %d, want 7", len(small))
	}
	for _, p := range small {
		if p.X == 1 && p.Y == 2 {
			t.Fatal("north doorway placed")
		}
	}
}

func TestPlanPresetTowerAndGatehouse(t *testing.T) {
	plan, err := planPreset(presets["tower"], 50, 50, map[string]any{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Body 3x3 battlement + parapet box grown by 2 (5x5 outline).
	body, parapet := 0, 0
	for _, p := range plan {
		switch p.ID {
		case 2832:
			body++
		case 16519:
			parapet++
			if p.X < 49 || p.X > 53 || p.Y < 49 || p.Y > 53 {
				t.Fatalf("parapet outside grown box: %+v", p)
			}
		default:
			t.Fatalf("unexpected id %d", p.ID)
		}
	}
	if body != 9 || parapet != 16 {
		t.Fatalf("body=%d parapet=%d, want 9/16", body, parapet)
	}
	gate, err := planPreset(presets["gatehouse"], 10, 10, map[string]any{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(gate) != 4 {
		t.Fatalf("gatehouse = %v", gate)
	}
	// The gate column carries face 1; others face the origin rule.
	for _, p := range gate {
		if p.ID == 37 && (p.X != 10 || p.Y != 10 || p.Face != 1) {
			t.Fatalf("gate placement = %+v", p)
		}
	}
}

func TestPlanPresetTieredCityRepeat(t *testing.T) {
	plan, err := planPreset(presets["tiered_city"], 1000, 1000, map[string]any{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	gates := 0
	for _, p := range plan {
		if p.ID == 37 {
			gates++
			if p.Face != 1 {
				t.Fatalf("gate face = %d", p.Face)
			}
		}
	}
	if gates != 4 {
		t.Fatalf("gates = %d, want one per radius (4)", gates)
	}
	// Overriding radii with a single ring repeats once.
	one, err := planPreset(presets["tiered_city"], 1000, 1000,
		map[string]any{"radii": []any{5}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	gates = 0
	for _, p := range one {
		if p.ID == 37 {
			gates++
			if p.X != 1005 || p.Y != 1000 {
				t.Fatalf("single-ring gate at %+v", p)
			}
		}
	}
	if gates != 1 {
		t.Fatalf("single-ring gates = %d", gates)
	}
}

func TestExpandPartShapes(t *testing.T) {
	tiles, err := expandPart(map[string]any{"shape": "line", "x1": 0, "y1": 0, "x2": 2, "y2": 2}, 10, 10, map[string]any{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	tilesEqual(t, tiles, []geoTile{{10, 10}, {11, 11}, {12, 12}})
	// Rotation applies around the origin.
	tiles, err = expandPart(map[string]any{"shape": "column", "dx": 2, "dy": 0}, 10, 10, map[string]any{}, 90)
	if err != nil {
		t.Fatal(err)
	}
	tilesEqual(t, tiles, []geoTile{{10, 8}})
	if _, err := expandPart(map[string]any{"shape": "spiral"}, 0, 0, map[string]any{}, 0); err == nil ||
		err.Error() != `Unknown shape "spiral"` {
		t.Fatalf("shape err = %v", err)
	}
	// Ring gap params flow through numeric().
	tiles, err = expandPart(map[string]any{
		"shape": "ring", "radius": 4, "thickness": 1, "gapDegrees": 90, "gapAngle": 0,
	}, 10, 10, map[string]any{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if hasTile(tiles, 14, 10) || !hasTile(tiles, 6, 10) {
		t.Fatalf("ring gap tiles = %v", tiles)
	}
}

func TestPlanBuildAndListPresetsTools(t *testing.T) {
	s := NewServer()
	registerEditBuildTools(s)
	call := func(name, args string) (any, *rpcError) {
		params, _ := json.Marshal(map[string]any{"name": name, "arguments": json.RawMessage(args)})
		return s.toolsCall(params)
	}
	res, rpcErr := call("plan_build", `{"preset":"house","x":100,"y":200}`)
	if rpcErr != nil {
		t.Fatalf("plan_build rpc error: %+v", rpcErr)
	}
	text := toolResultText(t, res)
	if !strings.Contains(text, `"count":15`) || !strings.Contains(text, `"preset":"house"`) {
		t.Fatalf("plan_build result = %s", text)
	}
	// Handler errors surface as isError tool results, not RPC errors.
	res, rpcErr = call("plan_build", `{"preset":"castle","x":0,"y":0}`)
	if rpcErr != nil {
		t.Fatalf("plan_build unknown preset rpc error: %+v", rpcErr)
	}
	if text = toolResultText(t, res); !strings.Contains(text, `Unknown preset "castle"`) ||
		strings.Contains(text, "known:") {
		t.Fatalf("plan_build unknown preset = %s", text)
	}
	res, rpcErr = call("list_presets", `{}`)
	if rpcErr != nil {
		t.Fatalf("list_presets rpc error: %+v", rpcErr)
	}
	text = toolResultText(t, res)
	for _, want := range []string{`"castle_wall"`, `"id":16519`, `"tiered_city"`, `"parts":6`, `"radii":[8,13,18,23]`} {
		if !strings.Contains(text, want) {
			t.Fatalf("list_presets missing %s in %s", want, text)
		}
	}
	// build_shape without id or material fails before any tick work.
	res, rpcErr = call("build_shape", `{"shape":"box","x":0,"y":0}`)
	if rpcErr != nil {
		t.Fatalf("build_shape guard rpc error: %+v", rpcErr)
	}
	if text = toolResultText(t, res); !strings.Contains(text, "Give either `id`") {
		t.Fatalf("build_shape guard = %s", text)
	}
}

// toolResultText extracts the text content of an MCP tool result.
func toolResultText(t *testing.T, res any) string {
	t.Helper()
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil || len(decoded.Content) == 0 {
		t.Fatalf("tool result shape = %s (%v)", raw, err)
	}
	return decoded.Content[0].Text
}

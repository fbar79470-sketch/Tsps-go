package agentmcp

import (
	"strings"
	"testing"
)

func TestSerializeTemplate(t *testing.T) {
	tmpl := &editTemplate{
		Name:         "hut",
		About:        "small",
		Source:       templateSource{X: 3200, Y: 3200, Planes: []int{0, 1}},
		Width:        3,
		Height:       2,
		OriginHeight: intPtr(100),
		Objects: []tmplObject{
			{ID: 100, DX: 0, DY: 0, Z: 0, Type: 0, Face: 1},
			{ID: 101, DX: 2, DY: 1, Z: 1, Type: 10, Face: 0},
		},
		Tiles: []tmplTile{
			{DX: 0, DY: 0, Z: 0, Overlay: &tmplOverlay{ID: 81, Shape: 0, Rotation: 0}, Height: intPtr(100)},
		},
	}
	body, err := serializeTemplate(tmpl)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n" +
		"  \"name\": \"hut\",\n" +
		"  \"about\": \"small\",\n" +
		"  \"source\": {\"x\":3200,\"y\":3200,\"planes\":[0,1]},\n" +
		"  \"width\": 3,\n" +
		"  \"height\": 2,\n" +
		"  \"originHeight\": 100,\n" +
		"  \"objects\": [\n" +
		"    {\"id\":100,\"dx\":0,\"dy\":0,\"z\":0,\"type\":0,\"face\":1},\n" +
		"    {\"id\":101,\"dx\":2,\"dy\":1,\"z\":1,\"type\":10,\"face\":0}\n" +
		"  ],\n" +
		"  \"tiles\": [\n" +
		"    {\"dx\":0,\"dy\":0,\"z\":0,\"overlay\":{\"id\":81,\"shape\":0,\"rotation\":0},\"underlay\":null,\"height\":100,\"flag\":null}\n" +
		"  ]\n" +
		"}\n"
	if body != want {
		t.Errorf("serialize =\n%s\nwant\n%s", body, want)
	}

	// Empty arrays serialize inline; round-trips through parse.
	empty := &editTemplate{Name: "e", Source: templateSource{Planes: []int{0}}, Objects: []tmplObject{}, Tiles: []tmplTile{}}
	body, err = serializeTemplate(empty)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "  \"objects\": [],\n") || !strings.Contains(body, "\"originHeight\": null") {
		t.Errorf("empty serialize =\n%s", body)
	}
	parsed, err := parseTemplate([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Name != "e" || len(parsed.Objects) != 0 || parsed.OriginHeight != nil {
		t.Errorf("round trip = %+v", parsed)
	}
}

func TestPlanPaste(t *testing.T) {
	tmpl := &editTemplate{
		Name:         "hut",
		Width:        3,
		Height:       2,
		OriginHeight: intPtr(100),
		Objects: []tmplObject{
			{ID: 100, DX: 0, DY: 0, Z: 0, Type: 0, Face: 1},
			{ID: 101, DX: 1, DY: 1, Z: 3, Type: 10, Face: 0},
		},
		Tiles: []tmplTile{
			{DX: 0, DY: 0, Z: 0, Overlay: &tmplOverlay{ID: 81, Shape: 2, Rotation: 1}, Flag: intPtr(7), Height: intPtr(90), Underlay: intPtr(5)},
			{DX: 1, DY: 0, Z: 1, Height: intPtr(37)},
			{DX: 2, DY: 0, Z: 3, Height: intPtr(12)},
		},
	}

	// Rotation must be a multiple of 90.
	if _, err := planPaste(tmpl, 100, 200, 0, 45, "keep", "floors", nil); err == nil || err.Error() != "Rotation 45 must be a multiple of 90" {
		t.Errorf("rotation error = %v", err)
	}

	// floors mode, plane offset 1: the z=3 object and tile drop
	// (level 4), upper-plane heights come along, flags mask to
	// kept bits (7 & ~3 = 4), ground height/underlay stay out.
	plan, err := planPaste(tmpl, 100, 200, 1, 0, "keep", "floors", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.placements) != 1 {
		t.Fatalf("placements = %d, want 1 (z=3 object dropped at plane 1)", len(plan.placements))
	}
	p := plan.placements[0]
	if p.ID != 100 || p.X != 100 || p.Y != 200 || p.Z != 1 || p.Type != 0 {
		t.Errorf("placement = %+v", p)
	}
	if plan.bounds["x2"] != 102 || plan.bounds["y2"] != 201 {
		t.Errorf("bounds = %v", plan.bounds)
	}
	kinds := map[string][]terrainEdit{}
	for _, e := range plan.edits {
		kinds[e.Kind] = append(kinds[e.Kind], e)
	}
	if len(kinds["terrain"]) != 1 || kinds["terrain"][0].LocID != 81 || kinds["terrain"][0].Shape != 2 || kinds["terrain"][0].Rotation != 1 {
		t.Errorf("terrain edits = %+v", kinds["terrain"])
	}
	if len(kinds["flag"]) != 1 || kinds["flag"][0].LocID != 4 {
		t.Errorf("flag edits = %+v, want one with locId 4", kinds["flag"])
	}
	if len(kinds["height"]) != 1 || kinds["height"][0].LocID != 37 || kinds["height"][0].Plane != 2 {
		t.Errorf("height edits = %+v, want the z=1 gap height at plane 2", kinds["height"])
	}
	if len(kinds["underlay"]) != 0 {
		t.Errorf("floors mode should not carry underlays: %+v", kinds["underlay"])
	}

	// all mode with baseHeight: heights shift by base-origin
	// (120-100=20) and clamp; underlays come along.
	plan, err = planPaste(tmpl, 100, 200, 0, 90, "keep", "all", intPtr(120))
	if err != nil {
		t.Fatal(err)
	}
	if plan.bounds["x2"] != 101 || plan.bounds["y2"] != 202 {
		t.Errorf("rotated bounds = %v, want width/height swapped", plan.bounds)
	}
	found := map[string]bool{}
	for _, e := range plan.edits {
		switch e.Kind {
		case "terrain":
			if e.Rotation != 2 { // (1 + 1 turn) & 3
				t.Errorf("overlay rotation = %d, want 2", e.Rotation)
			}
			found["terrain"] = true
		case "underlay":
			if e.LocID != 5 {
				t.Errorf("underlay = %d, want 5", e.LocID)
			}
			found["underlay"] = true
		case "height":
			found["height"] = true
			if e.LocID == 110 { // 90 + 20
				found["shifted"] = true
			}
		}
	}
	if !found["terrain"] || !found["underlay"] || !found["shifted"] {
		t.Errorf("all-mode edits missing kinds: %v (edits %+v)", found, plan.edits)
	}

	// none mode: no terrain edits at all.
	plan, err = planPaste(tmpl, 100, 200, 0, 0, "keep", "none", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.edits) != 0 {
		t.Errorf("none mode edits = %+v", plan.edits)
	}
}

func TestTemplateFileName(t *testing.T) {
	if _, err := templateFile("Bad Name"); err == nil || !strings.Contains(err.Error(), `Template name "Bad Name" must be lowercase letters, digits, - or _`) {
		t.Errorf("templateFile error = %v", err)
	}
	t.Setenv("AGENT_MCP_TEMPLATES_DIR", "/tmp/tmpls")
	file, err := templateFile("hut-1")
	if err != nil {
		t.Fatal(err)
	}
	if file != "/tmp/tmpls/hut-1.json" {
		t.Errorf("file = %q", file)
	}
}

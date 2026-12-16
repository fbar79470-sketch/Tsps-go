package agentmcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTallyMostCommon(t *testing.T) {
	tally := newTallyMap()
	if tally.mostCommon() != nil {
		t.Error("empty tally mostCommon should be nil")
	}
	for _, id := range []int{5, 9, 5, 9, 7} {
		tally.add(id)
	}
	// 5 and 9 tie at 2; earliest inserted (5) wins.
	if got := tally.mostCommon(); got == nil || *got != 5 {
		t.Errorf("mostCommon = %v, want 5", got)
	}
	tally.add(9)
	if got := tally.mostCommon(); got == nil || *got != 9 {
		t.Errorf("mostCommon after extra 9 = %v, want 9", got)
	}
	variants := tally.variants(9, 8)
	if len(variants) != 2 || variants[0] != (styleVariant{ID: 5, Count: 2}) || variants[1] != (styleVariant{ID: 7, Count: 1}) {
		t.Errorf("variants = %+v, want [{5 2} {7 1}]", variants)
	}
	if got := tally.variants(9, 1); len(got) != 1 {
		t.Errorf("capped variants len = %d, want 1", len(got))
	}
}

func TestEditStyleJSONOrderAndNulls(t *testing.T) {
	style := &editStyle{
		About:    "test",
		Source:   styleSource{X: 1, Y: 2, X2: 3, Y2: 4, Plane: 0},
		Wall:     100,
		Corner:   intPtr(101),
		Variants: []styleVariant{{ID: 7, Count: 2}},
	}
	raw, err := json.Marshal(style)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"about":"test","source":{"x":1,"y":2,"x2":3,"y2":4,"plane":0},"wall":100,"corner":101,"post":null,"diagonal":null,"door":null,"gate":null,"floor":null,"roof":null,"window":null,"variants":[{"id":7,"count":2}]}`
	if string(raw) != want {
		t.Errorf("style JSON = %s\nwant %s", raw, want)
	}
}

func TestStylesFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "edit-styles.json")
	t.Setenv("AGENT_MCP_STYLES_FILE", file)

	// Missing file: seeds only.
	styles, err := readStyles()
	if err != nil {
		t.Fatal(err)
	}
	if len(styles) != 6 {
		t.Fatalf("seed styles = %d, want 6", len(styles))
	}
	if styles["varrock-house"].Wall != 23818 {
		t.Errorf("varrock-house wall = %d, want 23818", styles["varrock-house"].Wall)
	}

	// Write merged set; sorted keys, one compact style per line.
	styles["aaa-test"] = &editStyle{About: "a", Wall: 1, Variants: []styleVariant{}}
	if err := writeStyles(styles); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	body := string(data)
	if !strings.HasPrefix(body, "{\n  \"aaa-test\": ") {
		t.Errorf("styles file should start with sorted first key, got %.60q", body)
	}
	if !strings.HasSuffix(body, "\n}\n") {
		t.Errorf("styles file should end with }\\n, got %q", body[len(body)-8:])
	}

	// File wins per name over the seed.
	styles2, err := readStyles()
	if err != nil {
		t.Fatal(err)
	}
	if len(styles2) != 7 || styles2["aaa-test"].Wall != 1 {
		t.Errorf("round trip styles = %d entries, aaa-test wall %v", len(styles2), styles2["aaa-test"])
	}

	// Empty set writes "{}\n".
	if err := writeStyles(map[string]*editStyle{}); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(file)
	if string(data) != "{}\n" {
		t.Errorf("empty styles file = %q, want {}\n", data)
	}

	if _, err := styleNamed("no-such-style"); err == nil || !strings.Contains(err.Error(), `No style "no-such-style"; list_styles shows what exists`) {
		t.Errorf("styleNamed error = %v", err)
	}
}

func TestPlanWallInvariants(t *testing.T) {
	style := &editStyle{
		Wall:   100,
		Corner: intPtr(101),
		Gate:   intPtr(102),
	}
	points := [][2]int{{10, 10}, {14, 10}, {14, 14}, {10, 14}}
	placements, openings := planWall(style, points, true, [][2]int{{10, 10}}, 0, 2, 1, "left", "out")
	if len(placements) == 0 {
		t.Fatal("planWall produced no placements")
	}
	gates := 0
	for _, p := range placements {
		if p.Z != 1 {
			t.Errorf("placement z = %d, want 1", p.Z)
		}
		if p.Type == 2 && p.ID != 101 {
			t.Errorf("corner piece id = %d, want 101", p.ID)
		}
		if p.Type != 2 && p.Type != 9 && p.ID != 100 && p.ID != 102 {
			t.Errorf("wall piece id = %d, want 100 or gate 102", p.ID)
		}
		if p.ID == 102 {
			gates++
			if p.Type != 0 {
				t.Errorf("hung gate type = %d, want 0", p.Type)
			}
		}
	}
	if len(openings) > 0 && gates == 0 {
		t.Error("openings exist but no gate was hung")
	}

	// gateDoors off (nil gate/door): nothing hung.
	bare := &editStyle{Wall: 100, Corner: intPtr(101)}
	placements2, _ := planWall(bare, points, true, [][2]int{{10, 10}}, 0, 2, 0, "left", "out")
	for _, p := range placements2 {
		if p.ID == 102 {
			t.Error("bare style hung a gate")
		}
	}
}

func TestTilePointsParse(t *testing.T) {
	var pts tilePoints
	if err := json.Unmarshal([]byte(`[[1,2],[3,4]]`), &pts); err != nil {
		t.Fatal(err)
	}
	if len(pts) != 2 || pts[1] != [2]int{3, 4} {
		t.Errorf("points = %v", pts)
	}
	if err := json.Unmarshal([]byte(`[[1,2,3]]`), &pts); err == nil {
		t.Error("3-element point should fail")
	}
}

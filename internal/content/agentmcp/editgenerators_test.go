package agentmcp

import (
	"encoding/json"
	"testing"
)

func TestEnclosureGates(t *testing.T) {
	points, gate := enclosure(10, 20, 30, 40, "south")
	if len(points) != 4 || points[0] != [2]int{10, 20} || points[2] != [2]int{30, 40} {
		t.Errorf("points = %v", points)
	}
	// midX = 20, midY = 30.
	if gate != [2]int{20, 20} {
		t.Errorf("south gate = %v, want [20 20]", gate)
	}
	if _, g := enclosure(10, 20, 30, 40, "east"); g != [2]int{30, 30} {
		t.Errorf("east gate = %v, want [30 30]", g)
	}
	if _, g := enclosure(10, 20, 30, 40, "north"); g != [2]int{21, 40} {
		t.Errorf("north gate = %v, want [21 40]", g)
	}
	if _, g := enclosure(10, 20, 30, 40, "west"); g != [2]int{10, 31} {
		t.Errorf("west gate = %v, want [10 31]", g)
	}
}

func TestCheckArea(t *testing.T) {
	if err := checkArea(0, 0, 4, 4, 4); err != nil {
		t.Errorf("checkArea ok = %v", err)
	}
	if err := checkArea(-1, 0, 4, 4, 4); err == nil || err.Error() != "Tile x=-1 is outside the world" {
		t.Errorf("checkArea x error = %v", err)
	}
	if err := checkArea(16320, 0, 4, 4, 4); err == nil || err.Error() != "Tile x=16320 is outside the world" {
		t.Errorf("checkArea x+64 error = %v", err)
	}
	if err := checkArea(0, 0, 3, 4, 4); err == nil || err.Error() != "Needs at least 4x4 tiles" {
		t.Errorf("checkArea min error = %v", err)
	}
}

func TestPickStone(t *testing.T) {
	stones := []int{404, 405, 400, 403}
	if got := pickStone(stones, 0); got != 404 {
		t.Errorf("pickStone(seed 0) = %d, want 404 (imul 0 -> index 0)", got)
	}
	// Deterministic and in range across seeds.
	for seed := -1000; seed < 100000; seed += 37 {
		a, b := pickStone(stones, seed), pickStone(stones, seed)
		if a != b {
			t.Fatalf("pickStone not deterministic at seed %d", seed)
		}
		found := false
		for _, s := range stones {
			if s == a {
				found = true
			}
		}
		if !found {
			t.Fatalf("pickStone(seed %d) = %d not in list", seed, a)
		}
	}
}

func TestResolveCrop(t *testing.T) {
	if id, err := resolveCrop(nil); err != nil || id != 313 {
		t.Errorf("default crop = %d, %v; want 313 wheat", id, err)
	}
	if id, err := resolveCrop(json.RawMessage(`"potato"`)); err != nil || id != 312 {
		t.Errorf("potato = %d, %v", id, err)
	}
	if id, err := resolveCrop(json.RawMessage(`999`)); err != nil || id != 999 {
		t.Errorf("numeric crop = %d, %v", id, err)
	}
	if _, err := resolveCrop(json.RawMessage(`"rice"`)); err == nil || err.Error() != `Unknown crop "rice"; known: wheat, cabbage, potato` {
		t.Errorf("unknown crop error = %v", err)
	}
}

func TestPlanGraveyardCounts(t *testing.T) {
	style := &editStyle{Wall: 980, Corner: intPtr(980), Gate: intPtr(1558)}
	// 6x6 yard, spacing 2, gate south: inner offsets 1..4,
	// odd offsets 1 and 3 on both axes; the path column
	// (offset 3 = midX) is excluded, leaving 1x2 = 2 stones.
	placements, edits, summary, err := planGraveyard(style, "lumbridge-fence", 100, 200, 6, 6, "south", 2, false)
	if err != nil {
		t.Fatal(err)
	}
	if summary["stones"] != 2 {
		t.Errorf("stones = %v, want 2", summary["stones"])
	}
	if summary["label"] != "graveyard lumbridge-fence" {
		t.Errorf("label = %v", summary["label"])
	}
	// Path edits: one per path tile (6 tiles), no flatten edits.
	if len(edits) != 6 {
		t.Errorf("edits = %d, want 6 path tiles", len(edits))
	}
	for _, e := range edits {
		if e.Kind != "terrain" || e.LocID != 1 || e.TileX != 103 {
			t.Errorf("path edit = %+v", e)
		}
	}
	tombstones, trees := 0, 0
	for _, p := range placements {
		if p.ID == 402 {
			tombstones++
			if p.X != 103 || p.Y != 205 {
				t.Errorf("tombstone at %d,%d want far end 103,205", p.X, p.Y)
			}
		}
		if p.ID == 1286 || p.ID == 1288 {
			trees++
		}
	}
	if tombstones != 1 || trees != 2 {
		t.Errorf("tombstones=%d trees=%d, want 1 and 2", tombstones, trees)
	}
}

func TestPlanFarmCounts(t *testing.T) {
	style := &editStyle{Wall: 980, Corner: intPtr(980), Gate: intPtr(1558)}
	// 5x5, gate south: rows are x offsets; offset 2 is the
	// walkway and midX offset 2 is also the middle, so columns
	// 0,1,3,4 plant: 4*5 = 20 crops.
	placements, edits, summary, err := planFarm(style, "lumbridge-fence", 100, 200, 5, 5, "south", 313, false)
	if err != nil {
		t.Fatal(err)
	}
	crops, scarecrows, hay := 0, 0, 0
	for _, p := range placements {
		switch p.ID {
		case 313:
			crops++
		case 297:
			scarecrows++
			if p.X != 102 || p.Y != 202 {
				t.Errorf("scarecrow at %d,%d want 102,202", p.X, p.Y)
			}
		case 304:
			hay++
			if p.X != 100 || p.Y != 200 {
				t.Errorf("hay at %d,%d want 100,200", p.X, p.Y)
			}
		}
	}
	if crops != 20 || scarecrows != 1 || hay != 1 {
		t.Errorf("crops=%d scarecrows=%d hay=%d, want 20/1/1", crops, scarecrows, hay)
	}
	if len(edits) != 0 {
		t.Errorf("edits = %d, want 0 without flatten", len(edits))
	}
	if summary["crop"] != 313 {
		t.Errorf("summary crop = %v", summary["crop"])
	}
}

func TestPlanHouseEditsAndWindows(t *testing.T) {
	style := &editStyle{Wall: 23818, Corner: intPtr(23818), Door: intPtr(11773), Window: intPtr(4501)}
	// 6x5, one storey, no roof, no furnish, no flatten.
	placements, edits, summary, err := planHouse(style, "varrock-house", 100, 200, 6, 5, 1, "south", 1, false, nil, false, false)
	if err != nil {
		t.Fatal(err)
	}
	// windowEvery 1: every type-0 wall piece gets a window.
	walls, windows := 0, 0
	for _, p := range placements {
		if p.Type == 0 && p.ID == 23818 {
			walls++
		}
		if p.Type == 4 {
			windows++
			if p.ID != 4501 {
				t.Errorf("window id = %d", p.ID)
			}
		}
	}
	if walls == 0 || windows != walls {
		t.Errorf("walls=%d windows=%d, want equal and nonzero", walls, windows)
	}
	if summary["windows"] != windows {
		t.Errorf("summary windows = %v, want %d", summary["windows"], windows)
	}
	if summary["roof"] != false {
		t.Errorf("summary roof = %v, want false", summary["roof"])
	}
	// Edits: interior 4x3 tiles x (floor+flag) = 24, plus
	// height gaps on plane 1 over (6+1)x(5+1) = 42.
	floors, flags, heights := 0, 0, 0
	for _, e := range edits {
		switch e.Kind {
		case "terrain":
			floors++
			if e.LocID != 81 || e.Plane != 0 {
				t.Errorf("floor edit = %+v", e)
			}
		case "flag":
			flags++
			if e.LocID != 4 {
				t.Errorf("indoor flag edit = %+v", e)
			}
		case "height":
			heights++
			if e.LocID != 37 || e.Plane != 1 {
				t.Errorf("height edit = %+v, want wall gap 37 on plane 1", e)
			}
		}
	}
	if floors != 12 || flags != 12 || heights != 42 {
		t.Errorf("floors=%d flags=%d heights=%d, want 12/12/42", floors, flags, heights)
	}
}

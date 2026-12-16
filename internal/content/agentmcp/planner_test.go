package agentmcp

import "testing"

// fakeClip builds a clipFunc from a per-tile flag map; tiles
// outside the given bounds report BLOCKED (outside the map).
func fakeClip(bounds Tile, flags map[Tile]int32) clipFunc {
	return func(x, y, z int) int32 {
		if x < 0 || y < 0 || x > bounds.X || y > bounds.Y || z != bounds.Z {
			return clipBlocked
		}
		return flags[Tile{X: x, Y: y, Z: z}]
	}
}

func noTransports(Tile) []*Transport { return nil }

func TestPlanTravelOpenField(t *testing.T) {
	clip := fakeClip(Tile{X: 20, Y: 20}, nil)
	plan := planTravel(Tile{X: 2, Y: 2}, Tile{X: 12, Y: 2}, clip, noTransports, nil, nil, 1)
	if plan == nil {
		t.Fatal("open-field plan returned nil")
	}
	last := plan.Steps[len(plan.Steps)-1]
	if last.Chebyshev(Tile{X: 12, Y: 2}) > 1 {
		t.Fatalf("plan ends at %v, want within 1 of (12,2)", last.Tile)
	}
	if plan.Cost > 11 {
		t.Fatalf("cost = %d, want <= 11 (diagonal-optimal)", plan.Cost)
	}
	legs := toLegs(plan.Steps)
	if len(legs) != 1 || legs[0].Kind != "walk" {
		t.Fatalf("legs = %+v, want one walk leg", legs)
	}
}

func TestPlanTravelWallNeedsDoor(t *testing.T) {
	// Vertical wall at x=10 (wallWest on x=10 tiles, wallEast on
	// x=9), no door: no route. With a door at (10,5): route
	// crosses there via a map-door edge.
	flags := map[Tile]int32{}
	for y := 0; y <= 20; y++ {
		flags[Tile{X: 10, Y: y}] = wallWest
		flags[Tile{X: 9, Y: y}] = wallEast
	}
	clip := fakeClip(Tile{X: 20, Y: 20}, flags)
	from, to := Tile{X: 5, Y: 5}, Tile{X: 15, Y: 5}
	if plan := planTravel(from, to, clip, noTransports, nil, nil, 1); plan != nil {
		t.Fatalf("walled plan = %+v, want nil (no door)", plan)
	}
	doorAt := func(tile Tile) *Transport {
		if tile.X == 10 && tile.Y == 5 {
			return &Transport{Type: "map-door", Menu: "Open Door", ID: 1535, ObjectTile: tile, Ticks: -1}
		}
		return nil
	}
	plan := planTravel(from, to, clip, noTransports, doorAt, nil, 1)
	if plan == nil {
		t.Fatal("door plan returned nil")
	}
	legs := toLegs(plan.Steps)
	var doorLegs int
	for _, l := range legs {
		if l.Kind == "transport" && l.Transport.MapDoor {
			doorLegs++
			if l.Arrive != (Tile{X: 10, Y: 5}) {
				t.Fatalf("door arrive = %v, want (10,5)", l.Arrive)
			}
		}
	}
	if doorLegs != 1 {
		t.Fatalf("map-door legs = %d, want 1 (legs %+v)", doorLegs, legs)
	}
}

func TestPlanTravelTransportPlaneChange(t *testing.T) {
	// Two planes; only a ladder transport joins them.
	clip := func(x, y, z int) int32 {
		if x < 0 || y < 0 || x > 20 || y > 20 || z > 1 {
			return clipBlocked
		}
		return 0
	}
	ladder := &Transport{Type: "transports", From: Tile{X: 5, Y: 5, Z: 0}, To: Tile{X: 5, Y: 5, Z: 1}, Menu: "Climb-up Ladder", ID: 100, Ticks: -1}
	at := func(tile Tile) []*Transport {
		if tile == ladder.From {
			return []*Transport{ladder}
		}
		return nil
	}
	plan := planTravel(Tile{X: 2, Y: 2, Z: 0}, Tile{X: 8, Y: 8, Z: 1}, clip, at, nil, nil, 1)
	if plan == nil {
		t.Fatal("ladder plan returned nil")
	}
	legs := toLegs(plan.Steps)
	if len(legs) != 3 {
		t.Fatalf("legs = %d, want walk+transport+walk", len(legs))
	}
	if legs[1].Transport != ladder || legs[1].Arrive.Z != 1 {
		t.Fatalf("middle leg = %+v, want the ladder to plane 1", legs[1])
	}
	// Unusable ladder => no route.
	none := func(*Transport) bool { return false }
	if plan := planTravel(Tile{X: 2, Y: 2, Z: 0}, Tile{X: 8, Y: 8, Z: 1}, clip, at, nil, none, 1); plan != nil {
		t.Fatal("unusable-ladder plan should be nil")
	}
}

func TestPlanTravelDiagonalNeverCrossesWall(t *testing.T) {
	// A wall corner: diagonal NE from (5,5) to (6,6) is barred
	// by the corner flags on (6,6); planner must go around.
	flags := map[Tile]int32{
		{X: 6, Y: 6}: wallSouthWest | wallSouth | wallWest,
		{X: 6, Y: 5}: wallWest,
		{X: 5, Y: 6}: wallSouth,
	}
	clip := fakeClip(Tile{X: 12, Y: 12}, flags)
	plan := planTravel(Tile{X: 5, Y: 5}, Tile{X: 6, Y: 6}, clip, noTransports, nil, nil, 0)
	if plan == nil {
		t.Fatal("corner plan returned nil")
	}
	// Direct diagonal would be 1 step / cost 1; going around the
	// corner takes more.
	if plan.Cost <= 1 {
		t.Fatalf("cost = %d, want > 1 (diagonal must not cross the corner)", plan.Cost)
	}
}

func TestSkipPlanAreaChangeMargins(t *testing.T) {
	tiles := make([]Tile, 21)
	for i := range tiles {
		tiles[i] = Tile{X: i, Y: 0}
	}
	areaAt := func(tile Tile) string {
		if tile.X >= 10 {
			return "b"
		}
		return "a"
	}
	steps := skipPlan(tiles, areaAt, nil)
	// Change at i=10 marks 7..12 walked (i-margin .. i+margin-1).
	// TS grouping: skip 0->6 (6 tiles >= minSkip), walk 6->12,
	// skip 12->20.
	want := []skipStep{{Skip: true, Index: 6}, {Skip: false, Index: 12}, {Skip: true, Index: 20}}
	if len(steps) != len(want) {
		t.Fatalf("steps = %+v, want %+v", steps, want)
	}
	for i := range want {
		if steps[i] != want[i] {
			t.Fatalf("step %d = %+v, want %+v", i, steps[i], want[i])
		}
	}
}

func TestSkipPlanUnsafeTileWalks(t *testing.T) {
	tiles := make([]Tile, 21)
	for i := range tiles {
		tiles[i] = Tile{X: i, Y: 0}
	}
	unsafe := func(tile Tile) bool { return tile.X == 10 }
	steps := skipPlan(tiles, func(Tile) string { return "a" }, unsafe)
	// Unsafe at 10 splits: skip 0->10 (10 tiles), walk 10->11,
	// then 11->20 is a 9-tile skip... TS grouping: end walks
	// while !walk[end+1]==skipping. From at=0: skipping=true
	// (walk[1]=false), end advances while !walk[end+1]; stops at
	// end=9 (walk[10]=true). skip 0->9. Then at=9: skipping =
	// !walk[10] = false; end=10; !walk[11]==false? walk[11]=
	// false so !walk[11]=true != false, stop. walk 9->10. Then
	// at=10: skipping=!walk[11]=true; end to 20. skip 10->20.
	want := []skipStep{{Skip: true, Index: 9}, {Skip: false, Index: 10}, {Skip: true, Index: 20}}
	if len(steps) != len(want) {
		t.Fatalf("steps = %+v, want %+v", steps, want)
	}
	for i := range want {
		if steps[i] != want[i] {
			t.Fatalf("step %d = %+v, want %+v", i, steps[i], want[i])
		}
	}
}

func TestPlanRouteLongDoorWaypoints(t *testing.T) {
	flags := map[Tile]int32{}
	for y := 0; y <= 30; y++ {
		flags[Tile{X: 15, Y: y}] = wallWest
		flags[Tile{X: 14, Y: y}] = wallEast
	}
	clip := fakeClip(Tile{X: 30, Y: 30}, flags)
	isDoor := func(tile Tile) bool { return tile.X == 15 && tile.Y == 10 }
	plan := planRouteLong(Tile{X: 2, Y: 10}, Tile{X: 28, Y: 10}, clip, isDoor, false, 2)
	if plan == nil {
		t.Fatal("long plan returned nil")
	}
	var doorPoints []routeWaypoint
	for _, wp := range plan.Waypoints {
		if wp.Door {
			doorPoints = append(doorPoints, wp)
		}
	}
	if len(doorPoints) != 1 || doorPoints[0].Tile != (Tile{X: 15, Y: 10}) {
		t.Fatalf("door waypoints = %+v, want one at (15,10)", doorPoints)
	}
	// Without the door: no exact route; near-goal fallback only
	// within 10 tiles — goal is 13 past the wall, so nil.
	if plan := planRouteLong(Tile{X: 2, Y: 10}, Tile{X: 28, Y: 10}, clip, nil, false, 2); plan != nil {
		t.Fatalf("doorless plan = %+v, want nil", plan)
	}
	// Near-goal fallback: goal just past the wall (within 10 of
	// the closest reachable tile) settles for the near tile.
	plan = planRouteLong(Tile{X: 2, Y: 10}, Tile{X: 20, Y: 10}, clip, nil, false, 2)
	if plan == nil {
		t.Fatal("near-goal plan returned nil, want fallback plan")
	}
	if plan = planRouteLong(Tile{X: 2, Y: 10}, Tile{X: 20, Y: 10}, clip, nil, true, 2); plan != nil {
		t.Fatal("exactOnly near-goal plan should be nil")
	}
}

func TestPlanRouteLongWaypointSpacing(t *testing.T) {
	clip := fakeClip(Tile{X: 60, Y: 10}, nil)
	plan := planRouteLong(Tile{X: 0, Y: 5}, Tile{X: 50, Y: 5}, clip, nil, false, 2)
	if plan == nil {
		t.Fatal("spacing plan returned nil")
	}
	// 4-directional: path is 51 tiles (goalReach 2 stops at
	// x=48). Waypoints every 12 tiles + end.
	if plan.Tiles < 40 {
		t.Fatalf("tiles = %d, want ~49", plan.Tiles)
	}
	if len(plan.Waypoints) < 3 || len(plan.Waypoints) > 6 {
		t.Fatalf("waypoints = %d, want 3..6", len(plan.Waypoints))
	}
	last := plan.Waypoints[len(plan.Waypoints)-1]
	if last.Chebyshev(Tile{X: 50, Y: 5}) > 2 {
		t.Fatalf("last waypoint %v not within goalReach of (50,5)", last.Tile)
	}
}

func TestTransportCost(t *testing.T) {
	door := &Transport{From: Tile{X: 1, Y: 1}, To: Tile{X: 2, Y: 1}, Ticks: -1}
	if door.Cost() != 4 {
		t.Fatalf("door cost = %d, want 4", door.Cost())
	}
	boat := &Transport{From: Tile{X: 1, Y: 1}, To: Tile{X: 50, Y: 1}, Ticks: 30}
	if boat.Cost() != 30 {
		t.Fatalf("boat cost = %d, want 30 (ticks)", boat.Cost())
	}
	span := &Transport{From: Tile{X: 1, Y: 1}, To: Tile{X: 11, Y: 1}, Ticks: -1}
	if span.Cost() != 10 {
		t.Fatalf("span cost = %d, want 10 (chebyshev)", span.Cost())
	}
}

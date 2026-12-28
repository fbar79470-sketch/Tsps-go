package castlewars

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Route table sanity: both teams, variant count, endpoints
// and step-shape invariants over every transcribed route.

func TestBotRouteTablesEndpoints(t *testing.T) {
	for _, tc := range []struct {
		team         team
		doorApproach game.Location
		enemyStand   game.Location
		tunnelEnd    game.Location
	}{
		{teamSaradomin, cwLoc(2371, 3118, 0), cwLoc(2370, 3133, 3), cwLoc(2369, 3126, 0)},
		{teamZamorak, cwLoc(2428, 3089, 0), cwLoc(2429, 3074, 3), cwLoc(2430, 3081, 0)},
	} {
		routes := attackerRoutes(tc.team)
		if len(routes) != 4 {
			t.Fatalf("team %d: %d attacker variants, want 4", tc.team, len(routes))
		}
		for v, route := range routes {
			if len(route) == 0 || route[0].kind != routeBarrier {
				t.Errorf("team %d variant %d: starts %+v, want spawn barrier", tc.team, v, route[0])
			}
			last := route[len(route)-1]
			want := tc.doorApproach
			if v == 2 {
				want = tc.tunnelEnd // tunnel surfaces inside
			}
			if last.to != want {
				t.Errorf("team %d variant %d: ends %v, want %v", tc.team, v, last.to, want)
			}
		}
		// Variant 3 is the bridge route again (door-only).
		if len(routes[3]) != len(routes[0]) {
			t.Errorf("team %d: variant 3 len %d, want variant 0 len %d",
				tc.team, len(routes[3]), len(routes[0]))
		}
		raid := cwBotAttackerRaidRoute(tc.team)
		if last := raid[len(raid)-1]; last.to != tc.enemyStand {
			t.Errorf("team %d: raid ends %v, want enemy stand %v", tc.team, last.to, tc.enemyStand)
		}
		out := flagOutRoute(tc.team)
		if last := out[len(out)-1]; last.to != tc.enemyStand {
			t.Errorf("team %d: flagOut ends %v, want %v", tc.team, last.to, tc.enemyStand)
		}
		home := flagHomeRoute(tc.team)
		if last := home[len(home)-1]; last.to != teams[tc.team].standLocation {
			t.Errorf("team %d: flagHome ends %v, want own stand %v",
				tc.team, last.to, teams[tc.team].standLocation)
		}
		for name, route := range map[string][]routeStep{
			"guard":       cwBotGuardRoute(tc.team),
			"carryHome":   cwBotCarryHomeRoute(tc.team),
			"carryInside": cwBotCarryInsideRoute(tc.team),
		} {
			if last := route[len(route)-1]; last.to != teams[tc.team].standLocation {
				t.Errorf("team %d %s ends %v, want own stand", tc.team, name, last.to)
			}
		}
		if got := cwBotDoormanRoute(tc.team); got[len(got)-1].to != doormanPostLoc(tc.team) {
			t.Errorf("team %d: doorman route ends %v, want post %v",
				tc.team, got[len(got)-1].to, doormanPostLoc(tc.team))
		}
		if got := cwBotSideDoorRoute(tc.team); got[len(got)-1].to != sideDoorPostLoc(tc.team) {
			t.Errorf("team %d: side-door route ends %v, want post %v",
				tc.team, got[len(got)-1].to, sideDoorPostLoc(tc.team))
		}
		if got := cwBotEnemyCirculationRoute(tc.team); got[len(got)-1].to != tc.enemyStand {
			t.Errorf("team %d: circulation ends %v, want enemy stand", tc.team, got[len(got)-1].to)
		}
		if got := cwBotEnemyDoorApproach(tc.team); got != tc.doorApproach {
			t.Errorf("team %d: door approach %v, want %v", tc.team, got, tc.doorApproach)
		}
	}
	if attackerRoutes(teamNone) != nil || flagOutRoute(teamNone) != nil ||
		defenderPostLocs(teamNone) != nil || guardPostLoc(teamNone) != (game.Location{}) {
		t.Error("teamNone accessors should be nil/zero")
	}
}

func TestBotRoutePosts(t *testing.T) {
	if got := guardPostLoc(teamSaradomin); got != cwLoc(2429, 3074, 3) {
		t.Errorf("sara guard post %v", got)
	}
	if got := guardPostLoc(teamZamorak); got != cwLoc(2370, 3133, 3) {
		t.Errorf("zam guard post %v", got)
	}
	if got := doormanPostLoc(teamSaradomin); got != cwLoc(2426, 3089, 0) {
		t.Errorf("sara doorman post %v", got)
	}
	if got := doormanPostLoc(teamZamorak); got != cwLoc(2372, 3118, 0) {
		t.Errorf("zam doorman post %v", got)
	}
	if got := sideDoorPostLoc(teamSaradomin); got != cwLoc(2416, 3073, 0) {
		t.Errorf("sara side-door post %v", got)
	}
	if got := sideDoorPostLoc(teamZamorak); got != cwLoc(2383, 3134, 0) {
		t.Errorf("zam side-door post %v", got)
	}
	if got := battlementPostLoc(teamSaradomin, roleArcher, 0); got != cwLoc(2415, 3085, 0) {
		t.Errorf("sara archer post 0 %v", got)
	}
	if got := battlementPostLoc(teamSaradomin, roleArcher, 3); got != cwLoc(2415, 3081, 0) {
		t.Errorf("sara archer post 3 (parity) %v", got)
	}
	if got := battlementPostLoc(teamZamorak, roleMage, 1); got != cwLoc(2384, 3128, 0) {
		t.Errorf("zam mage post 1 %v", got)
	}
	if got := battlementPostLoc(teamZamorak, roleCatapult, 0); got != catapultPostLoc(teamZamorak) {
		t.Errorf("catapult battlement post %v, want %v", got, catapultPostLoc(teamZamorak))
	}
	if got := battlementPostLoc(teamSaradomin, roleGuard, 0); got != (game.Location{}) {
		t.Errorf("guard battlement post %v, want zero", got)
	}
	if got := catapultPostLoc(teamSaradomin); got != cwLoc(2415, 3087, 0) {
		t.Errorf("sara catapult post %v", got)
	}
	if got := catapultPostLoc(teamZamorak); got != cwLoc(2384, 3120, 0) {
		t.Errorf("zam catapult post %v", got)
	}
	for _, tm := range []team{teamSaradomin, teamZamorak} {
		posts := defenderPostLocs(tm)
		if len(posts) != 15 {
			t.Fatalf("team %d: %d defender posts, want 15", tm, len(posts))
		}
		floors := [4]int{}
		for _, post := range posts {
			floors[post.Z]++
		}
		if floors != [4]int{3, 7, 4, 1} {
			t.Errorf("team %d: defender post floors %v, want [3 7 4 1]", tm, floors)
		}
	}
}

func TestBotRouteStepInvariants(t *testing.T) {
	var all [][]routeStep
	for _, tm := range []team{teamSaradomin, teamZamorak} {
		all = append(all, attackerRoutes(tm)...)
		all = append(all,
			flagOutRoute(tm), flagHomeRoute(tm), cwBotAttackerRaidRoute(tm),
			cwBotGuardRoute(tm), cwBotDoormanRoute(tm), cwBotSideDoorRoute(tm),
			cwBotBattlementRoute(tm), cwBotDescentRoute(tm), cwBotCarryHomeRoute(tm),
			cwBotCarryInsideRoute(tm), cwBotEnemyCirculationRoute(tm),
			defenderPostRoute(tm, defenderPostLocs(tm)[14], 0),
			defenderPostRoute(tm, defenderPostLocs(tm)[0], 3),
		)
	}
	stonesSeen := 0
	for _, route := range all {
		for _, step := range route {
			switch step.kind {
			case routeWalk:
			case routeClimb:
				if step.objectID == 0 {
					t.Errorf("climb %v -> %v has no object id", step.stand, step.to)
				}
			case routeBarrier:
				if step.objectID != objBarrierSara && step.objectID != objBarrierZam {
					t.Errorf("barrier step object %d", step.objectID)
				}
			case routeDoor:
				if len(step.stones) < 1 || len(step.stones) > 2 {
					t.Errorf("door step leaves %v", step.stones)
				}
			case routeStones:
				stonesSeen++
				chain := append([]game.Location{step.stand}, step.stones...)
				chain = append(chain, step.to)
				for i := 1; i < len(chain); i++ {
					d := abs(chain[i].X-chain[i-1].X) + abs(chain[i].Y-chain[i-1].Y)
					if d != 1 {
						t.Errorf("stones chain %v: hop %d is %d tiles", chain, i, d)
					}
				}
			default:
				t.Errorf("unknown step kind %q", step.kind)
			}
		}
	}
	if stonesSeen == 0 {
		t.Error("no stones step in any route")
	}
}

func TestDefenderPostRouteShape(t *testing.T) {
	post := defenderPostLocs(teamSaradomin)[14] // z3
	route := defenderPostRoute(teamSaradomin, post, 0)
	// barrier exit + 3 climbs + exact walk.
	if len(route) != 5 || route[0].kind != routeBarrier {
		t.Fatalf("up route %+v", route)
	}
	for i := 1; i <= 3; i++ {
		if route[i].kind != routeClimb || route[i].stand.Z != i-1 || route[i].to.Z != i {
			t.Errorf("up route step %d %+v", i, route[i])
		}
	}
	if last := route[4]; last.kind != routeWalk || last.to != post || last.stand != post {
		t.Errorf("up route final step %+v, want exact walk to %v", last, post)
	}
	ground := defenderPostLocs(teamZamorak)[0] // z0
	route = defenderPostRoute(teamZamorak, ground, 3)
	if len(route) != 5 {
		t.Fatalf("down route %+v", route)
	}
	for i := 1; i <= 3; i++ {
		if route[i].kind != routeClimb || route[i].stand.Z != 4-i || route[i].to.Z != 3-i {
			t.Errorf("down route step %d %+v", i, route[i])
		}
	}
	same := defenderPostRoute(teamZamorak, ground, 0)
	if len(same) != 2 || same[1].to != ground {
		t.Errorf("same-floor route %+v", same)
	}
}

// Returned routes are copies: runner mutation of a stones
// step must not leak into the cached table.
func TestBotRouteCopyIsolation(t *testing.T) {
	route := attackerRoutes(teamSaradomin)[1]
	for i := range route {
		if route[i].kind == routeStones {
			route[i].stones = route[i].stones[:1]
			route[i].stand = cwLoc(1, 1, 0)
		}
	}
	fresh := attackerRoutes(teamSaradomin)[1]
	for _, step := range fresh {
		if step.kind == routeStones && (len(step.stones) != 5 || step.stand != cwLoc(2420, 3122, 0)) {
			t.Errorf("cached stones step mutated: %+v", step)
		}
	}
}

// --- Runner -------------------------------------------------

func botRouteTestState(cycle *int64) *state {
	s := newState()
	s.cycleFn = func() int64 { return *cycle }
	return s
}

func TestRunBotRouteWalkAdvanceAndGoal(t *testing.T) {
	var cycle int64
	s := botRouteTestState(&cycle)
	p := game.NewPlayer("walker", cwLoc(2400, 3100, 0))
	st := &botState{team: teamSaradomin, practice: &practiceState{role: practiceScorer}}
	beginRoute(st, []routeStep{
		cwWalk(2401, 3100, 0), // within one tile: advances
		cwWalk(2410, 3100, 0),
	})
	if !runBotRoute(s, p, st) {
		t.Fatal("route should be busy walking to the far tile")
	}
	if st.cursor != 1 {
		t.Fatalf("cursor %d, want 1", st.cursor)
	}
	if st.practice.goal == nil || *st.practice.goal != cwLoc(2410, 3100, 0) {
		t.Fatalf("practice goal %v, want far tile", st.practice.goal)
	}
	p.SetLocation(cwLoc(2409, 3100, 0)) // within one tile
	if runBotRoute(s, p, st) {
		t.Fatal("route should be done within one tile")
	}
	if st.cursor != 2 || st.routeActive {
		t.Fatalf("cursor %d active %v, want done", st.cursor, st.routeActive)
	}
	if st.practice.goal != nil {
		t.Fatal("practice goal should clear on done")
	}
}

func TestRunBotRouteExactWalkAndFloorResume(t *testing.T) {
	var cycle int64
	s := botRouteTestState(&cycle)
	p := game.NewPlayer("exact", cwLoc(2400, 3100, 0))
	st := &botState{team: teamSaradomin}
	beginRoute(st, []routeStep{
		cwWalk(2400, 3100, 1),      // another floor: skipped by resume
		cwWalkExact(2401, 3100, 0), // adjacent is not enough
	})
	if !runBotRoute(s, p, st) {
		t.Fatal("exact walk should still be busy adjacent")
	}
	if st.cursor != 1 {
		t.Fatalf("cursor %d, want resume at 1", st.cursor)
	}
	p.SetLocation(cwLoc(2401, 3100, 0))
	if runBotRoute(s, p, st) {
		t.Fatal("exact walk should finish on the tile")
	}
}

func TestRunBotRouteClimbFallback(t *testing.T) {
	var cycle int64
	s := botRouteTestState(&cycle)
	// On the staircase tile, no object registry: the runner
	// climbs directly to the landing tile.
	p := game.NewPlayer("climber", cwLoc(2419, 3080, 1))
	st := &botState{team: teamSaradomin}
	beginRoute(st, []routeStep{cwClimb(2419, 3080, 1, 2419, 3077, 0)})
	if !runBotRoute(s, p, st) {
		t.Fatal("climb tick should report busy")
	}
	if p.Location() != cwLoc(2419, 3077, 0) {
		t.Fatalf("after climb at %v, want landing tile", p.Location())
	}
	if runBotRoute(s, p, st) {
		t.Fatal("route should be done after landing")
	}
	if st.cursor != 1 {
		t.Fatalf("cursor %d, want 1", st.cursor)
	}
}

func TestRunBotRouteClimbLandedByFloor(t *testing.T) {
	var cycle int64
	s := botRouteTestState(&cycle)
	p := game.NewPlayer("landed", cwLoc(2430, 3080, 2))
	st := &botState{team: teamSaradomin}
	beginRoute(st, []routeStep{
		cwClimb(2428, 3081, 1, 2430, 3080, 2),
		cwWalk(2430, 3080, 2),
	})
	if runBotRoute(s, p, st) {
		t.Fatal("landed climb + walk should finish")
	}
	if st.cursor != 2 {
		t.Fatalf("cursor %d, want 2", st.cursor)
	}
}

func TestRunBotRouteBarrierSkipAndPass(t *testing.T) {
	var cycle int64
	s := botRouteTestState(&cycle)
	barrier := cwBarrier(objBarrierSara, 2426, 3080, 1, 2426, 3081, 1)

	// Outside the respawn room the pass is skipped.
	p := game.NewPlayer("outside", cwLoc(2426, 3081, 1))
	st := &botState{team: teamSaradomin}
	beginRoute(st, []routeStep{barrier, cwWalk(2426, 3081, 1)})
	if runBotRoute(s, p, st) || st.cursor != 2 {
		t.Fatalf("barrier outside spawn: cursor %d, want skipped to done", st.cursor)
	}

	// On the stand tile inside, the click arms the cooldown
	// and the route stays busy until the crossing lands
	// outside the bounds.
	p2 := game.NewPlayer("inside", cwLoc(2426, 3080, 1))
	st2 := &botState{team: teamSaradomin}
	beginRoute(st2, []routeStep{barrier, cwWalk(2426, 3081, 1)})
	if !runBotRoute(s, p2, st2) {
		t.Fatal("barrier pass should be busy")
	}
	if st2.nextClickCycle != cycle+botClickTicks {
		t.Fatalf("nextClickCycle %d, want %d", st2.nextClickCycle, cycle+botClickTicks)
	}
	p2.SetLocation(cwLoc(2426, 3081, 1))
	if runBotRoute(s, p2, st2) || st2.cursor != 2 {
		t.Fatalf("after crossing: cursor %d, want done", st2.cursor)
	}
}

func TestRunBotRouteStonesCrossing(t *testing.T) {
	var cycle int64
	s := botRouteTestState(&cycle)
	route := attackerRoutes(teamSaradomin)[1]
	var stones routeStep
	for _, step := range route {
		if step.kind == routeStones {
			stones = step
		}
	}
	// Start on the far bank end: direction flips, then each
	// hop lands on the next stone.
	p := game.NewPlayer("hopper", stones.to)
	st := &botState{team: teamSaradomin}
	beginRoute(st, []routeStep{stones, cwWalk(2420, 3122, 0)})
	for i := 0; i < 12 && runBotRoute(s, p, st); i++ {
		// Simulate the queued hop/walk landing.
		if queue := p.MovementQueue(); queue.Size() > 0 {
			points := queue.Points()
			p.SetLocation(points[len(points)-1])
			queue.Reset(true)
		}
		cycle++
	}
	if st.cursor != 2 {
		t.Fatalf("cursor %d at %v, want crossed to done", st.cursor, p.Location())
	}
	if p.Location() != cwLoc(2420, 3122, 0) {
		t.Fatalf("ended at %v, want the near bank end", p.Location())
	}
}

func TestRunBotRouteStuckTimeout(t *testing.T) {
	var cycle int64
	s := botRouteTestState(&cycle)
	p := game.NewPlayer("stuck", cwLoc(2400, 3100, 0))
	st := &botState{team: teamSaradomin}
	beginRoute(st, []routeStep{cwWalk(2410, 3100, 0)})
	if !runBotRoute(s, p, st) {
		t.Fatal("first tick should be busy")
	}
	// No movement, queue drained: past the stuck timeout
	// the route reports not busy with the cursor unmoved.
	p.MovementQueue().Reset(true)
	cycle += botStuckTimeoutTick + 1
	if runBotRoute(s, p, st) {
		t.Fatal("stuck route should report not busy")
	}
	if st.cursor != 0 || st.routeActive {
		t.Fatalf("cursor %d active %v, want stuck at 0", st.cursor, st.routeActive)
	}
}

func TestWalkBotTowardsArrival(t *testing.T) {
	var cycle int64
	s := botRouteTestState(&cycle)
	p := game.NewPlayer("towards", cwLoc(2400, 3100, 0))
	st := &botState{team: teamSaradomin, practice: &practiceState{}}
	if !walkBotTowards(s, p, st, cwLoc(2410, 3100, 0)) {
		t.Fatal("far target should report travelling")
	}
	if st.practice.goal == nil || *st.practice.goal != cwLoc(2410, 3100, 0) {
		t.Fatalf("practice goal %v", st.practice.goal)
	}
	if walkBotTowards(s, p, st, cwLoc(2401, 3101, 0)) {
		t.Fatal("adjacent target should report arrived")
	}
	if !walkBotTowards(s, p, st, cwLoc(2400, 3100, 1)) {
		t.Fatal("another floor should report travelling")
	}
}

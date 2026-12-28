package agility

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// shortcutdata_test.go — compiler tests for the ShortcutData port
// (PHASE58_PLAN.md §5.1): between (ends + via + forward/back
// cross), stile, literal steps, script+params dispatch, failOf
// (both forms, cross+hit), requires alternatives
// (skills/equipped/items/quest/diary/slayerTask), strict load
// validation (unknown key/animation/macro/script throws), and
// template binding (macros, relative tiles, tokens).

func findShortcut(t *testing.T, name string, objectID int) (*shortcutEntry, *shortcutRaw) {
	t.Helper()
	for i, e := range shortcutDefinitions {
		if e.Name != name {
			continue
		}
		if objectID != 0 {
			found := false
			for _, id := range e.ObjectIDs {
				if id == objectID {
					found = true
				}
			}
			if !found {
				continue
			}
		}
		var raw *shortcutRaw
		if i < len(shortcutTemplates) {
			raw = shortcutTemplates[i]
		}
		return e, raw
	}
	t.Fatalf("no shortcut %q (object %d) in the table", name, objectID)
	return nil, nil
}

func testCtx(playerLoc, objLoc game.Location, objID int) *stepContext {
	player := game.NewPlayer("tester", playerLoc)
	obj := game.NewGameObject(objID, objLoc, 10, 0, nil)
	return &stepContext{Player: player, Object: obj}
}

func mustCompile(t *testing.T, entry *shortcutEntry, raw *shortcutRaw) *compiledShortcut {
	t.Helper()
	compiled, err := build(entry, raw)
	if err != nil {
		t.Fatalf("build %q: %v", entry.Name, err)
	}
	return compiled
}

func mustSteps(t *testing.T, compiled *compiledShortcut, ctx *stepContext) []step {
	t.Helper()
	steps, err := compiled.StepsFn(ctx)
	if err != nil {
		t.Fatalf("StepsFn %q: %v", compiled.Entry.Name, err)
	}
	return steps
}

func TestCompileAllShortcuts(t *testing.T) {
	compiled, err := CompileAllShortcuts()
	if err != nil {
		t.Fatalf("CompileAllShortcuts: %v", err)
	}
	if len(compiled) != 322 {
		t.Fatalf("compiled %d shortcuts, want 322", len(compiled))
	}
	for _, c := range compiled {
		if c.StepsFn == nil {
			t.Errorf("%q: nil StepsFn", c.Entry.Name)
		}
	}
}

func TestBetweenHoleForwardAndBack(t *testing.T) {
	// The Hole rows share one name/object; take the at
	// [2344,3651,0] row, whose cross is the hole macro.
	var entry *shortcutEntry
	var raw *shortcutRaw
	for i, e := range shortcutDefinitions {
		if e.Name == "Hole (Draynor Manor and Falador walls)" && e.At != nil && e.At.Y == 3651 {
			entry, raw = e, shortcutTemplates[i]
			break
		}
	}
	if entry == nil {
		t.Fatal("Hole row at [2344,3651,0] not in the table")
	}
	compiled := mustCompile(t, entry, raw)
	if compiled.Entry.Between.Ends != [2]game.Location{{X: 2344, Y: 3650, Z: 0}, {X: 2344, Y: 3655, Z: 0}} {
		t.Fatalf("ends = %v", compiled.Entry.Between.Ends)
	}
	// South of the ends: cross north, from (2344,3650) to (2344,3655).
	steps := mustSteps(t, compiled, testCtx(game.Location{X: 2344, Y: 3649, Z: 0}, game.Location{X: 2344, Y: 3651, Z: 0}, 12656))
	if len(steps) != 5 {
		t.Fatalf("forward steps = %d, want 5 (hole macro)", len(steps))
	}
	if steps[0].kind != stepSound || steps[0].soundID != pipeSound {
		t.Errorf("step 0 = %+v, want pipe sound %d", steps[0], pipeSound)
	}
	if steps[1].kind != stepMove || steps[1].moveTo != (game.Location{X: 2344, Y: 3651, Z: 0}) || steps[1].moveAnim != ShortcutAnim["DUCK"] {
		t.Errorf("step 1 = %+v, want DUCK move to (2344,3651)", steps[1])
	}
	if steps[2].kind != stepMove || steps[2].moveTo != (game.Location{X: 2344, Y: 3654, Z: 0}) || steps[2].moveAnim != ShortcutAnim["INVISIBLE"] {
		t.Errorf("step 2 = %+v, want INVISIBLE move to (2344,3654)", steps[2])
	}
	if steps[4].kind != stepMove || steps[4].moveTo != (game.Location{X: 2344, Y: 3655, Z: 0}) || steps[4].moveAnim != ShortcutAnim["EMERGE"] {
		t.Errorf("step 4 = %+v, want EMERGE move to (2344,3655)", steps[4])
	}
	// North of the ends: cross south, from (2344,3655) to (2344,3650).
	steps = mustSteps(t, compiled, testCtx(game.Location{X: 2344, Y: 3656, Z: 0}, game.Location{X: 2344, Y: 3651, Z: 0}, 12656))
	if steps[1].moveTo != (game.Location{X: 2344, Y: 3654, Z: 0}) || steps[4].moveTo != (game.Location{X: 2344, Y: 3650, Z: 0}) {
		t.Errorf("back steps = %v, want the reversed hole", steps)
	}
	// Route is the nearer end.
	route := compiled.RouteFn(testCtx(game.Location{X: 2344, Y: 3649, Z: 0}, game.Location{X: 2344, Y: 3651, Z: 0}, 12656))
	if route == nil || *route != (game.Location{X: 2344, Y: 3650, Z: 0}) {
		t.Errorf("route = %v, want (2344,3650,0)", route)
	}
}

func TestBetweenViaAndHops(t *testing.T) {
	// Champions' Guild: hops ["...via", "to"] over one via tile.
	entry, raw := findShortcut(t, "Stepping stone (Champions' Guild)", 16533)
	compiled := mustCompile(t, entry, raw)
	if compiled.StartMsg == nil || compiled.StartMsg.Text != "You attempt to balance on the stepping stone." {
		t.Fatalf("StartMsg = %+v", compiled.StartMsg)
	}
	if compiled.EndMsg == nil || compiled.EndMsg.Text != "You manage to make it to the other side of the river." {
		t.Fatalf("EndMsg = %+v", compiled.EndMsg)
	}
	steps := mustSteps(t, compiled, testCtx(game.Location{X: 3148, Y: 3363, Z: 0}, game.Location{X: 3151, Y: 3363, Z: 0}, 16533))
	// hops: jump to via, wait, jump to far end.
	if len(steps) != 3 {
		t.Fatalf("steps = %d, want 3", len(steps))
	}
	if steps[0].kind != stepMove || steps[0].moveTo != (game.Location{X: 3151, Y: 3363, Z: -1}) {
		t.Errorf("step 0 = %+v, want jump to via (3151,3363)", steps[0])
	}
	if steps[1].kind != stepWait || steps[1].waitTicks != 1 {
		t.Errorf("step 1 = %+v, want wait 1", steps[1])
	}
	if steps[2].kind != stepMove || steps[2].moveTo != (game.Location{X: 3155, Y: 3363, Z: 0}) {
		t.Errorf("step 2 = %+v, want jump to (3155,3363)", steps[2])
	}
	// Fence (Varrock): hurdle via0->via1; the via order reverses.
	entry, raw = findShortcut(t, "Fence (Varrock)", 16518)
	compiled = mustCompile(t, entry, raw)
	steps = mustSteps(t, compiled, testCtx(game.Location{X: 3240, Y: 3339, Z: 0}, game.Location{X: 3240, Y: 3335, Z: 0}, 16518))
	// hurdle: face near, move near, jump, wait, move far.
	if len(steps) != 5 {
		t.Fatalf("forward hurdle steps = %d, want 5", len(steps))
	}
	if steps[1].moveTo != (game.Location{X: 3240, Y: 3335, Z: -1}) || steps[4].moveTo != (game.Location{X: 3240, Y: 3334, Z: -1}) {
		t.Errorf("forward hurdle = %v, want near (3240,3335) far (3240,3334)", steps)
	}
	steps = mustSteps(t, compiled, testCtx(game.Location{X: 3240, Y: 3330, Z: 0}, game.Location{X: 3240, Y: 3335, Z: 0}, 16518))
	if steps[1].moveTo != (game.Location{X: 3240, Y: 3334, Z: -1}) || steps[4].moveTo != (game.Location{X: 3240, Y: 3335, Z: -1}) {
		t.Errorf("back hurdle = %v, want near (3240,3334) far (3240,3335)", steps)
	}
}

func TestBetweenDirectionalCross(t *testing.T) {
	entry, raw := findShortcut(t, "Balancing ledge (Yanille Agility dungeon)", 0)
	compiled := mustCompile(t, entry, raw)
	// Forward (south end first): LEDGE_TURN then LEDGE_WALK.
	steps := mustSteps(t, compiled, testCtx(game.Location{X: 2580, Y: 9511, Z: 0}, game.Location{X: 2580, Y: 9516, Z: 0}, 0))
	if len(steps) != 4 || steps[0].animID != Anim["LEDGE_TURN"] || steps[0].animDelay != 15 {
		t.Fatalf("forward steps = %+v, want LEDGE_TURN first", steps)
	}
	if *steps[2].renderID != Anim["LEDGE_WALK"] {
		t.Errorf("forward render = %v, want LEDGE_WALK", steps[2].renderID)
	}
	if steps[3].walk[0] != (game.Location{X: 2580, Y: 9520, Z: 0}) {
		t.Errorf("forward walk = %v, want to (2580,9520,0)", steps[3].walk)
	}
	// Back (north end first): LEDGE_STEP_OFF then LEDGE_WALK_BACK.
	steps = mustSteps(t, compiled, testCtx(game.Location{X: 2580, Y: 9521, Z: 0}, game.Location{X: 2580, Y: 9516, Z: 0}, 0))
	if len(steps) != 4 || steps[0].animID != Anim["LEDGE_STEP_OFF"] {
		t.Fatalf("back steps = %+v, want LEDGE_STEP_OFF first", steps)
	}
	if *steps[2].renderID != Anim["LEDGE_WALK_BACK"] {
		t.Errorf("back render = %v, want LEDGE_WALK_BACK", steps[2].renderID)
	}
}

func TestBetweenTemplatedEnds(t *testing.T) {
	entry, raw := findShortcut(t, "Stile (Falador road)", 7527)
	compiled := mustCompile(t, entry, raw)
	// Ends are {object:[-1,0,0]} / {object:[2,0,0]} off the loc.
	steps := mustSteps(t, compiled, testCtx(game.Location{X: 3041, Y: 3305, Z: 0}, game.Location{X: 3043, Y: 3305, Z: 0}, 7527))
	if len(steps) != 1 || steps[0].kind != stepMove || steps[0].moveTo != (game.Location{X: 3045, Y: 3305, Z: 0}) {
		t.Errorf("steps = %+v, want climbOver to (3045,3305,0)", steps)
	}
	route := compiled.RouteFn(testCtx(game.Location{X: 3041, Y: 3305, Z: 0}, game.Location{X: 3043, Y: 3305, Z: 0}, 7527))
	if route == nil || *route != (game.Location{X: 3042, Y: 3305, Z: 0}) {
		t.Errorf("route = %v, want (3042,3305,0)", route)
	}
}

func TestStile(t *testing.T) {
	entry, raw := findShortcut(t, "Stile (Lumbridge)", 12982)
	compiled := mustCompile(t, entry, raw)
	// Axis y, before -1, after 2: ends (x,y-1) / (x,y+2).
	ctx := testCtx(game.Location{X: 3200, Y: 3240, Z: 0}, game.Location{X: 3200, Y: 3242, Z: 0}, 12982)
	steps := mustSteps(t, compiled, ctx)
	if len(steps) != 1 || steps[0].kind != stepMove || steps[0].moveTo != (game.Location{X: 3200, Y: 3244, Z: 0}) || steps[0].moveAnim != ShortcutAnim["CLIMB_OVER"] {
		t.Errorf("steps = %+v, want climbOver to (3200,3244,0)", steps)
	}
	route := compiled.RouteFn(ctx)
	if route == nil || *route != (game.Location{X: 3200, Y: 3241, Z: 0}) {
		t.Errorf("route = %v, want (3200,3241,0)", route)
	}
	if compiled.EndMsg == nil || compiled.EndMsg.Text != "You climb over the stile." {
		t.Errorf("EndMsg = %+v, want the stile default", compiled.EndMsg)
	}
	// Kandarin has no axis: a 1x1 object falls back to "x".
	entry, raw = findShortcut(t, "Stile (Kandarin)", 993)
	compiled = mustCompile(t, entry, raw)
	ctx = testCtx(game.Location{X: 2700, Y: 3300, Z: 0}, game.Location{X: 2702, Y: 3300, Z: 0}, 993)
	steps = mustSteps(t, compiled, ctx)
	if len(steps) != 1 || steps[0].moveTo != (game.Location{X: 2704, Y: 3300, Z: 0}) {
		t.Errorf("Kandarin steps = %+v, want climbOver to (2704,3300,0)", steps)
	}
}

func TestLiteralStepsClimbMacro(t *testing.T) {
	entry, raw := findShortcut(t, "Barbarian Outpost ladder (down from the balancing ledge platform)", 0)
	compiled := mustCompile(t, entry, raw)
	steps := mustSteps(t, compiled, testCtx(game.Location{X: 2532, Y: 3545, Z: 1}, game.Location{X: 2532, Y: 3545, Z: 1}, 16682))
	if len(steps) != 3 {
		t.Fatalf("steps = %d, want 3 (climb macro)", len(steps))
	}
	if steps[0].kind != stepAnim || steps[0].animID != Anim["CLIMB_DOWN"] {
		t.Errorf("step 0 = %+v, want anim CLIMB_DOWN (827)", steps[0])
	}
	if steps[1].kind != stepWait || steps[1].waitTicks != 1 {
		t.Errorf("step 1 = %+v, want wait 1", steps[1])
	}
	if steps[2].kind != stepTele || steps[2].teleTo != (game.Location{X: 2532, Y: 3546, Z: 0}) {
		t.Errorf("step 2 = %+v, want tele (2532,3546,0)", steps[2])
	}
}

func TestScriptMonkeyBars(t *testing.T) {
	entry, raw := findShortcut(t, "Monkeybars (Edgeville Dungeon)", 0)
	compiled := mustCompile(t, entry, raw)
	// Obj on the south bar (y 9964): walk north to 9969.
	ctx := testCtx(game.Location{X: 3000, Y: 9964, Z: 0}, game.Location{X: 3000, Y: 9964, Z: 0}, 0)
	route := compiled.RouteFn(ctx)
	if route == nil || *route != (game.Location{X: 3001, Y: 9964, Z: 0}) {
		t.Errorf("route = %v, want (3001,9964,0)", route)
	}
	steps := mustSteps(t, compiled, ctx)
	if len(steps) != 5 {
		t.Fatalf("steps = %d, want 5", len(steps))
	}
	if steps[0].animID != Anim["MONKEY_BARS_JUMP"] || steps[1].renderID == nil || *steps[1].renderID != Anim["MONKEY_BARS_CROSS"] {
		t.Errorf("steps[0:2] = %+v", steps[:2])
	}
	if steps[2].walk[0] != (game.Location{X: 3001, Y: 9969, Z: -1}) {
		t.Errorf("walk = %v, want (3001,9969)", steps[2].walk)
	}
	if steps[3].renderID != nil || steps[4].animID != Anim["MONKEY_BARS_DROP"] {
		t.Errorf("steps[3:5] = %+v", steps[3:])
	}
	// Obj on the north bar: walk south.
	ctx = testCtx(game.Location{X: 3000, Y: 9969, Z: 0}, game.Location{X: 3000, Y: 9969, Z: 0}, 0)
	steps = mustSteps(t, compiled, ctx)
	if steps[2].walk[0] != (game.Location{X: 3001, Y: 9964, Z: -1}) {
		t.Errorf("north-bar walk = %v, want (3001,9964)", steps[2].walk)
	}
}

func TestScriptBarbarianPipe(t *testing.T) {
	entry, raw := findShortcut(t, "Barbarian Outpost pipe", 0)
	compiled := mustCompile(t, entry, raw)
	// North of the line (y 3561): route south, squeeze south.
	ctx := testCtx(game.Location{X: 2552, Y: 3562, Z: 0}, game.Location{X: 2552, Y: 3560, Z: 0}, 0)
	route := compiled.RouteFn(ctx)
	if route == nil || *route != (game.Location{X: 2552, Y: 3561, Z: 0}) {
		t.Errorf("north route = %v, want (2552,3561,0)", route)
	}
	steps := mustSteps(t, compiled, ctx)
	if len(steps) != 2 || steps[1].moveTo != (game.Location{X: 2552, Y: 3558, Z: 0}) || steps[1].moveDir != 2 {
		t.Errorf("north steps = %+v, want southward squeeze", steps)
	}
	// South of the line: route north, squeeze north.
	ctx = testCtx(game.Location{X: 2552, Y: 3557, Z: 0}, game.Location{X: 2552, Y: 3560, Z: 0}, 0)
	steps = mustSteps(t, compiled, ctx)
	if len(steps) != 2 || steps[1].moveTo != (game.Location{X: 2552, Y: 3561, Z: 0}) || steps[1].moveDir != 0 {
		t.Errorf("south steps = %+v, want northward squeeze", steps)
	}
}

func TestScriptBrimhavenRiverLevel(t *testing.T) {
	entry, raw := findShortcut(t, "Stepping stones (Eastern Brimhaven Dungeon)", 0)
	compiled := mustCompile(t, entry, raw)
	if compiled.LevelFn == nil {
		t.Fatal("LevelFn = nil, want the river level function")
	}
	// North crossing (obj y > 9531), clicked the first rock
	// (x 2688): the forward route leads away from the island
	// (level 1); the reverse route leads to it (level 56).
	ctx := testCtx(game.Location{X: 2690, Y: 9547, Z: 0}, game.Location{X: 2688, Y: 9547, Z: 0}, 0)
	if got := compiled.LevelFn(ctx); got != 1 {
		t.Errorf("north forward level = %d, want 1", got)
	}
	// Same crossing, clicked a far rock: the return is to the
	// island.
	ctx = testCtx(game.Location{X: 2682, Y: 9548, Z: 0}, game.Location{X: 2684, Y: 9548, Z: 0}, 0)
	if got := compiled.LevelFn(ctx); got != 56 {
		t.Errorf("north return level = %d, want 56", got)
	}
	steps := mustSteps(t, compiled, ctx)
	if len(steps) == 0 || steps[0].kind != stepMove {
		t.Errorf("river steps = %+v, want hops", steps)
	}
}

func TestFailStepsAndCrossHit(t *testing.T) {
	// Low/high + steps: the Lumbridge Swamp Caves stepping stone.
	entry, raw := findShortcut(t, "Stepping stone (Lumbridge Swamp Caves)", 5949)
	compiled := mustCompile(t, entry, raw)
	if compiled.Fail == nil {
		t.Fatal("Fail = nil")
	}
	if compiled.Fail.Fail.Low != 51 || compiled.Fail.Fail.High != 252 || compiled.Fail.Fail.XPTenths != 10 {
		t.Errorf("Fail = %+v, want low 51 high 252 xp 1", compiled.Fail.Fail)
	}
	failSteps, err := compiled.Fail.StepsFn(testCtx(game.Location{}, game.Location{}, 5949))
	if err != nil {
		t.Fatalf("fail steps: %v", err)
	}
	if len(failSteps) != 5 {
		t.Fatalf("fail steps = %d, want 5", len(failSteps))
	}
	if failSteps[0].animID != Anim["BALANCE_FALL"] || failSteps[2].hitKind != hitRange || failSteps[2].hitMin != 1 || failSteps[2].hitMax != 3 {
		t.Errorf("fail steps = %+v", failSteps)
	}
	if failSteps[3].msg != "You slip and fall." || failSteps[3].msgKind != msgPlain {
		t.Errorf("fail msg = %+v, want plain 'You slip and fall.'", failSteps[3])
	}
	// The extinguishLights macro is a no-op run step (no
	// LightSources plugin); it must still be present and safe.
	if failSteps[4].kind != stepRun || failSteps[4].run == nil {
		t.Errorf("fail step 4 = %+v, want the extinguishLights no-op run", failSteps[4])
	}
	failSteps[4].run(testCtx(game.Location{}, game.Location{}, 5949))

	// Cross + hit: the Edgeville pipe still crosses, taking [1,4].
	entry, raw = findShortcut(t, "Obstacle pipe (Edgeville Dungeon)", 16511)
	compiled = mustCompile(t, entry, raw)
	if compiled.Fail == nil || !compiled.Fail.Fail.Cross {
		t.Fatalf("Fail = %+v, want cross:true", compiled.Fail)
	}
	failSteps, err = compiled.Fail.StepsFn(testCtx(game.Location{X: 3149, Y: 9906, Z: 0}, game.Location{X: 3149, Y: 9906, Z: 0}, 16511))
	if err != nil {
		t.Fatalf("fail steps: %v", err)
	}
	if len(failSteps) == 0 {
		t.Fatal("cross-fail steps are empty")
	}
	last := failSteps[len(failSteps)-1]
	if last.kind != stepHit || last.hitKind != hitRange || last.hitMin != 1 || last.hitMax != 4 {
		t.Errorf("last fail step = %+v, want hit [1,4]", last)
	}
	// The success steps come first (pipe macro).
	if failSteps[0].kind != stepMove || failSteps[0].moveAnim != Anim["SQUEEZE_PIPE"] {
		t.Errorf("fail steps[0] = %+v, want the pipe squeeze first", failSteps[0])
	}

	// Cross + percent hit, twice: the Cairn Isle rock slide.
	entry, raw = findShortcut(t, "Rock slide (Cairn Isle, heading east)", 2231)
	compiled = mustCompile(t, entry, raw)
	if compiled.Fail == nil || compiled.Fail.Fail.HitKind != hitPercent || compiled.Fail.Fail.HitPercent != 5 || compiled.Fail.Fail.HitPlus != 1 {
		t.Fatalf("Fail = %+v, want percent 5 plus 1", compiled.Fail)
	}
	if compiled.Fail.EndMsg == nil || compiled.Fail.EndMsg.Text != "You fall and hurt yourself." {
		t.Errorf("Fail EndMsg = %+v", compiled.Fail.EndMsg)
	}
	failSteps, err = compiled.Fail.StepsFn(testCtx(game.Location{X: 2792, Y: 2978, Z: 0}, game.Location{X: 2792, Y: 2978, Z: 0}, 2231))
	if err != nil {
		t.Fatalf("fail steps: %v", err)
	}
	if len(failSteps) < 2 {
		t.Fatalf("fail steps = %d, want success + 2 hits", len(failSteps))
	}
	for _, st := range failSteps[len(failSteps)-2:] {
		if st.kind != stepHit || st.hitKind != hitPercent || st.hitPercent != 5 || st.hitPlus != 1 {
			t.Errorf("hit step = %+v, want percent 5 plus 1", st)
		}
	}
}

func TestFailBaseChanceForm(t *testing.T) {
	// No JSON entry uses baseChance; the linear form is covered
	// synthetically through failOf's inputs.
	entry := &shortcutEntry{
		Name: "synthetic", ObjectIDs: []int{1}, Level: 10,
		Fail:  &failBranch{BaseChance: 0.5, NeverFailLevel: 60, FromLevel: 30, XPTenths: 20},
		Steps: nil,
	}
	compiled, err := build(entry, &shortcutRaw{Steps: []any{map[string]any{"wait": 1}}})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if compiled.Fail == nil || compiled.Fail.Fail.BaseChance != 0.5 || compiled.Fail.Fail.NeverFailLevel != 60 || compiled.Fail.Fail.FromLevel != 30 {
		t.Fatalf("Fail = %+v, want the linear form preserved", compiled.Fail)
	}
}

func TestRequiresAlternatives(t *testing.T) {
	// Strong Tree: grapple (skills + equipped) vs barehanded
	// (skills + script params).
	entry, raw := findShortcut(t, "Strong Tree (Karamja)", 17074)
	compiled := mustCompile(t, entry, raw)
	if len(compiled.Requires) != 2 {
		t.Fatalf("Requires = %d, want 2", len(compiled.Requires))
	}
	grapple, barehanded := compiled.Requires[0], compiled.Requires[1]
	if grapple.Method != "grapple" || barehanded.Method != "barehanded" {
		t.Fatalf("methods = %q, %q", grapple.Method, barehanded.Method)
	}
	if len(grapple.Skills) != 3 || grapple.Skills[0] != (skillReq{Skill: "Agility", Level: 53}) {
		t.Errorf("grapple skills = %+v", grapple.Skills)
	}
	if len(grapple.Equipped) != 2 ||
		grapple.Equipped[0].Slot != "weapon" || grapple.Equipped[0].NameContains != "crossbow" ||
		grapple.Equipped[0].Message != "You need a crossbow equipped to do that." ||
		grapple.Equipped[1].Slot != "ammunition" || len(grapple.Equipped[1].ItemIDs) != 1 ||
		grapple.Equipped[1].ItemIDs[0] != 9419 ||
		grapple.Equipped[1].Message != "You need a mithril grapple tipped bolt with a rope to do that." {
		t.Errorf("grapple equipped = %+v, want crossbow-by-name + 9419 ammunition", grapple.Equipped)
	}
	if len(barehanded.Skills) != 1 || barehanded.Skills[0] != (skillReq{Skill: "Agility", Level: 78}) {
		t.Errorf("barehanded skills = %+v", barehanded.Skills)
	}
	// The barehanded alternative re-runs the script with its
	// params: a barehanded climb, not a grapple.
	if barehanded.StepsFn == nil {
		t.Fatal("barehanded StepsFn = nil")
	}
	ctx := testCtx(game.Location{X: 2874, Y: 3142, Z: 0}, game.Location{X: 2873, Y: 3134, Z: 0}, 17074)
	steps := barehanded.StepsFn(ctx)
	if len(steps) != 2 || steps[0].kind != stepMove || steps[0].moveAnim != Anim["CLIMB_ROCKS"] || steps[1].animID != -1 {
		t.Errorf("barehanded steps = %+v, want the climb", steps)
	}
	// The grapple alternative has no own steps: the entry's
	// scripted crossing stands.
	if grapple.StepsFn != nil {
		t.Errorf("grapple StepsFn set, want nil (entry script applies)")
	}
	// Quest alternative: the full list is kept (both keys).
	entry, raw = findShortcut(t, "Rocks (Tree Gnome Stronghold, up)", 0)
	compiled = mustCompile(t, entry, raw)
	if len(compiled.Requires) == 0 || len(compiled.Requires[0].Quests) != 2 ||
		compiled.Requires[0].Quests[0].Key != "grand_tree" ||
		compiled.Requires[0].Quests[1].Key != "tree_gnome_village" {
		t.Errorf("quest alternative = %+v, want grand_tree + tree_gnome_village", compiled.Requires)
	}
	// Diary alternative: enforce:false, never enforced.
	found := false
	for _, e := range shortcutDefinitions {
		for _, alt := range e.Requires {
			if alt.Diary != nil {
				found = true
				if alt.Diary.Enforce {
					t.Errorf("%s: Diary.Enforce = true, want false", e.Name)
				}
				key := alt.Diary.Key + ":" + alt.Diary.Tier
				if key != "falador:easy" && key != "falador:medium" && key != "falador:hard" && key != "desert:elite" && key != "wilderness:medium" {
					t.Errorf("%s: Diary = %q", e.Name, key)
				}
			}
		}
	}
	if !found {
		t.Error("no diary alternative found in the table")
	}
	// SlayerTask: no JSON entry uses it; the field survives the
	// compiler synthetically.
	entry = &shortcutEntry{
		Name: "synthetic", ObjectIDs: []int{1}, Level: 1,
		Requires: []requireAlt{{Skills: []skillReq{{Skill: "Agility", Level: 50}}, SlayerTask: true}},
	}
	compiled, err := build(entry, &shortcutRaw{Steps: []any{map[string]any{"wait": 1}}})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if len(compiled.Requires) != 1 || !compiled.Requires[0].SlayerTask {
		t.Errorf("Requires = %+v, want SlayerTask preserved", compiled.Requires)
	}
}

func TestTemplateBinding(t *testing.T) {
	// Bridge (Mausoleum): coordinate route + relative tiles.
	entry, raw := findShortcut(t, "Bridge (Mausoleum)", 5159)
	compiled := mustCompile(t, entry, raw)
	ctx := testCtx(game.Location{X: 3000, Y: 3550, Z: 0}, game.Location{X: 3005, Y: 3550, Z: 0}, 5159)
	route := compiled.RouteFn(ctx)
	if route == nil || *route != (game.Location{X: 3005, Y: 3558, Z: 0}) {
		t.Errorf("route = %v, want (object.x,3558,0) = (3005,3558,0)", route)
	}
	steps := mustSteps(t, compiled, ctx)
	if len(steps) != 6 {
		t.Fatalf("steps = %d, want 6", len(steps))
	}
	if steps[0].kind != stepWalk || steps[0].walk[0] != (game.Location{X: 3000, Y: 3551, Z: -1}) {
		t.Errorf("step 0 = %+v, want walk to pos+[0,1]", steps[0])
	}
	if steps[3].kind != stepTele || steps[3].teleTo != (game.Location{X: 3000, Y: 3554, Z: 0}) {
		t.Errorf("step 3 = %+v, want tele to pos+[0,4,0]", steps[3])
	}
	// Level message itembox: Rocks (Crandor).
	entry, raw = findShortcut(t, "Rocks (Crandor)", 0)
	compiled = mustCompile(t, entry, raw)
	if compiled.LevelMsg == nil || compiled.LevelMsg.Kind != msgItembox || compiled.LevelMsg.Item != 6517 {
		t.Errorf("LevelMsg = %+v, want itembox 6517", compiled.LevelMsg)
	}
	if compiled.LevelMsg.Text != "You need an Agility level of at least 84 to climb up these rocks." {
		t.Errorf("LevelMsg text = %q", compiled.LevelMsg.Text)
	}
	// Refuse: mesbox form (Waterbirth, from below).
	entry, raw = findShortcut(t, "Crevice (Waterbirth Island Dungeon, from below)", 53258)
	compiled = mustCompile(t, entry, raw)
	if compiled.Precondition == nil {
		t.Fatal("Precondition = nil")
	}
	if got := compiled.Precondition(testCtx(game.Location{}, game.Location{}, 53258)); got != "You try to go up the crevice, but it's slippery and you slide back down. Looks like this is one way only." {
		t.Errorf("refusal = %q", got)
	}
	if !compiled.RefuseMesbox {
		t.Error("RefuseMesbox = false, want true")
	}
	steps = mustSteps(t, compiled, testCtx(game.Location{}, game.Location{}, 53258))
	if len(steps) != 0 {
		t.Errorf("refuse steps = %d, want 0", len(steps))
	}
	// Refuse: plain string form.
	entry, raw = findShortcut(t, "Rocks (God Wars Dungeon path, from above)", 16545)
	compiled = mustCompile(t, entry, raw)
	if compiled.Precondition == nil {
		t.Fatal("Precondition = nil")
	}
	if got := compiled.Precondition(testCtx(game.Location{}, game.Location{}, 16545)); got != "You can't go up that way!" {
		t.Errorf("refusal = %q, want the plain string", got)
	}
	if compiled.RefuseMesbox {
		t.Error("RefuseMesbox = true, want false for the plain form")
	}
}

func TestStrictValidation(t *testing.T) {
	// Unknown animation in a steps template.
	entry := &shortcutEntry{Name: "bad-anim", ObjectIDs: []int{1}, Level: 1}
	_, err := build(entry, &shortcutRaw{Steps: []any{map[string]any{"anim": "NO_SUCH_ANIM"}}})
	if err == nil {
		t.Error("unknown animation did not throw")
	}
	// Unknown macro.
	_, err = build(entry, &shortcutRaw{Steps: []any{map[string]any{"use": "nope", "args": []any{}}}})
	if err == nil {
		t.Error("unknown macro did not throw")
	}
	// Unknown script.
	entry = &shortcutEntry{Name: "bad-script", ObjectIDs: []int{1}, Level: 1, Script: "noSuchScript"}
	_, err = build(entry, nil)
	if err == nil {
		t.Error("unknown script did not throw")
	}
	// Unknown animation inside a between cross template.
	entry = &shortcutEntry{Name: "bad-cross", ObjectIDs: []int{1}, Level: 1,
		Between: &betweenSpec{Ends: [2]game.Location{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}}}}
	_, err = build(entry, &shortcutRaw{Cross: []any{map[string]any{"anim": "ALSO_NO_SUCH_ANIM"}}})
	if err == nil {
		t.Error("unknown animation in cross did not throw")
	}
	// No kind at all.
	entry = &shortcutEntry{Name: "no-kind", ObjectIDs: []int{1}, Level: 1}
	_, err = build(entry, nil)
	if err == nil {
		t.Error("kindless entry did not throw")
	}
	// CompileAllShortcuts lists every bad entry: corrupt one
	// table row's template in place, then restore it.
	stepsIdx := -1
	for i, e := range shortcutDefinitions {
		if e.Name == "Barbarian Outpost ladder (down from the balancing ledge platform)" {
			stepsIdx = i
		}
	}
	if stepsIdx < 0 {
		t.Fatal("ladder entry not in the table")
	}
	savedSteps := shortcutTemplates[stepsIdx]
	shortcutTemplates[stepsIdx] = &shortcutRaw{Steps: []any{map[string]any{"anim": "NO_SUCH_ANIM"}}}
	_, err = CompileAllShortcuts()
	shortcutTemplates[stepsIdx] = savedSteps
	if err == nil {
		t.Fatal("CompileAllShortcuts did not fail on the corrupted entry")
	}
	if !strings.Contains(err.Error(), "Barbarian Outpost ladder") {
		t.Errorf("CompileAllShortcuts error does not name the bad entry: %v", err)
	}
	// And the uncorrupted table compiles clean.
	if _, err := CompileAllShortcuts(); err != nil {
		t.Fatalf("CompileAllShortcuts after restore: %v", err)
	}
}

func TestShortcutAnimTable(t *testing.T) {
	// Spot-check the ShortcutAnim ids against Builders.Agility.js.
	want := map[string]int{
		"CLIMB_OVER": 839, "SQUEEZE_WINDOW": 746, "DUCK": 2589,
		"INVISIBLE": 2590, "EMERGE": 2591, "CREVICE_IN": 2594,
		"FIRE_GRAPPLE": 4455, "GRAPPLE_GRAPHIC": 760,
		"CLIMB_TRELLIS": 12091, "GRAPPLE_CLIMB": 1779,
		"SWIM_HOLE_LEAVE": 7706,
	}
	for name, id := range want {
		if ShortcutAnim[name] != id {
			t.Errorf("ShortcutAnim[%q] = %d, want %d", name, ShortcutAnim[name], id)
		}
	}
	if len(ShortcutAnim) < 35 {
		t.Errorf("ShortcutAnim has %d ids, want at least 35", len(ShortcutAnim))
	}
}

func TestWildernessRidgeScripts(t *testing.T) {
	entry, raw := findShortcut(t, "Wilderness Agility Course door (to the course)", 23555)
	compiled := mustCompile(t, entry, raw)
	if compiled.EndMsg == nil || compiled.EndMsg.Text != "You skillfully balance across the ridge..." {
		t.Errorf("EndMsg = %+v", compiled.EndMsg)
	}
	steps := mustSteps(t, compiled, testCtx(game.Location{X: 2998, Y: 3917, Z: 0}, game.Location{X: 2998, Y: 3917, Z: 0}, 23555))
	if len(steps) != 3 {
		t.Fatalf("steps = %d, want 3", len(steps))
	}
	if steps[0].kind != stepMsg || steps[0].msg != "You go through the gate and try to edge over the ridge..." {
		t.Errorf("step 0 = %+v", steps[0])
	}
	if steps[1].kind != stepRun || steps[1].run == nil {
		t.Errorf("step 1 = %+v, want the ridge-door run step", steps[1])
	}
	// The ridge swap has no Go seam: the run is a documented
	// no-op and must not panic.
	steps[1].run(testCtx(game.Location{X: 2998, Y: 3917, Z: 0}, game.Location{X: 2998, Y: 3917, Z: 0}, 23555))
	if steps[2].kind != stepWalk || steps[2].walk[0] != (game.Location{X: 2998, Y: 3931, Z: -1}) {
		t.Errorf("step 2 = %+v, want the ridge walk", steps[2])
	}
}

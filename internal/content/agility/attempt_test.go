package agility

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// attempt_test.go — unit tests for the entry-plugin attempt
// flow (Agility.plugin.js): the OSRS success roll, the usable
// gates, lap tracking, the attempt run, the teleport block,
// and Grace's toggle. Fixtures (newTestPlayer, newTestShared,
// fakeSession) come from runner_test.go; tables from
// LoadFromCache(nil) index without a cache.

func TestSkillingChance(t *testing.T) {
	// low 10, high 100: level 1 -> (1 + floor(10 + 0.5)) / 256.
	if got := skillingChance(10, 100, 1); got != 11.0/256 {
		t.Errorf("level 1 = %v, want %v", got, 11.0/256)
	}
	// Level 99 -> (1 + floor(100 + 0.5)) / 256.
	if got := skillingChance(10, 100, 99); got != 101.0/256 {
		t.Errorf("level 99 = %v, want %v", got, 101.0/256)
	}
	// Level 50 -> (1 + floor(5 + 50 + 0.5)) / 256.
	if got := skillingChance(10, 100, 50); got != 56.0/256 {
		t.Errorf("level 50 = %v, want %v", got, 56.0/256)
	}
	// Levels clamp to 1-99.
	if got := skillingChance(10, 100, 0); got != skillingChance(10, 100, 1) {
		t.Errorf("level 0 = %v, want level-1 %v", got, skillingChance(10, 100, 1))
	}
	if got := skillingChance(10, 100, 120); got != skillingChance(10, 100, 99) {
		t.Errorf("level 120 = %v, want level-99 %v", got, skillingChance(10, 100, 99))
	}
}

func TestRollSuccessNoFail(t *testing.T) {
	p, _ := newTestPlayer("Roll")
	if !rollSuccess(p, nil, 1) {
		t.Error("no fail block must always succeed")
	}
}

func TestRollSuccessLinear(t *testing.T) {
	old := mathRandFloat64
	defer func() { mathRandFloat64 = old }()
	p, _ := newTestPlayer("Roll")
	p.Skills().SetCurrentLevel(game.SkillAgility, 10, false)
	fail := &failBranch{BaseChance: 75, FromLevel: 10, NeverFailLevel: 30}
	// At the requirement the chance is 75%: 0.5 succeeds, 0.8 fails.
	mathRandFloat64 = func() float64 { return 0.5 }
	if !rollSuccess(p, fail, 10) {
		t.Error("rand 0.5 at 75% must succeed")
	}
	mathRandFloat64 = func() float64 { return 0.8 }
	if rollSuccess(p, fail, 10) {
		t.Error("rand 0.8 at 75% must fail")
	}
	// At the never-fail level it always succeeds.
	p.Skills().SetCurrentLevel(game.SkillAgility, 30, false)
	mathRandFloat64 = func() float64 { return 0.99 }
	if !rollSuccess(p, fail, 10) {
		t.Error("never-fail level must always succeed")
	}
}

func TestRollSuccessLowHigh(t *testing.T) {
	old := mathRandFloat64
	defer func() { mathRandFloat64 = old }()
	p, _ := newTestPlayer("Roll")
	p.Skills().SetCurrentLevel(game.SkillAgility, 1, false)
	fail := &failBranch{Low: 10, High: 100}
	// Level 1 chance is 11/256 (~0.043): 0.01 succeeds, 0.05 fails.
	mathRandFloat64 = func() float64 { return 0.01 }
	if !rollSuccess(p, fail, 1) {
		t.Error("rand 0.01 at 11/256 must succeed")
	}
	mathRandFloat64 = func() float64 { return 0.05 }
	if rollSuccess(p, fail, 1) {
		t.Error("rand 0.05 at 11/256 must fail")
	}
}

func TestUsableCourseLevel(t *testing.T) {
	s := newTestShared()
	p, _ := newTestPlayer("Usable")
	p.Skills().SetCurrentLevel(game.SkillAgility, 29, false)
	entry := &obstacleEntry{Level: 30}
	if _, refusal := s.usableCourse(p, entry, &stepContext{Player: p}); refusal != "You need an Agility level of at least 30 to attempt this." {
		t.Errorf("refusal = %q, want the level line", refusal)
	}
	p.Skills().SetCurrentLevel(game.SkillAgility, 30, false)
	if res, refusal := s.usableCourse(p, entry, &stepContext{Player: p}); res == nil || refusal != "" {
		t.Errorf("usable at level 30: res=%v refusal=%q", res, refusal)
	}
}

func TestUsableCourseRequires(t *testing.T) {
	s := newTestShared()
	p, _ := newTestPlayer("Usable")
	p.Skills().SetCurrentLevel(game.SkillAgility, 52, false)
	p.Skills().SetCurrentLevel(game.SkillStrength, 37, false)
	p.Skills().SetCurrentLevel(game.SkillRanged, 19, false)
	entry := &obstacleEntry{
		Level: 11,
		Requires: []requireAlt{{
			Method: "grapple",
			Skills: []skillReq{{Skill: "Agility", Level: 11}, {Skill: "Strength", Level: 37}, {Skill: "Ranged", Level: 19}},
			Equipped: []equippedCheck{
				{Slot: "ammunition", ItemIDs: []int{9419}, Message: "You need a mithril grapple tipped bolt with a rope to do that."},
			},
		}, {
			Method: "barehanded",
			Skills: []skillReq{{Skill: "Agility", Level: 52}},
		}},
	}
	ctx := &stepContext{Player: p}
	// No grapple equipped: the grapple alternative refuses, the
	// barehanded alternative wins (first met alternative).
	res, refusal := s.usableCourse(p, entry, ctx)
	if refusal != "" || res == nil || res.method != "barehanded" {
		t.Fatalf("no grapple: res=%v method=%q refusal=%q, want barehanded", res, resMethod(res), refusal)
	}
	// With the grapple equipped the first alternative wins.
	p.Equipment().Set(game.AmmunitionSlot, game.NewItem(9419, 1))
	res, refusal = s.usableCourse(p, entry, ctx)
	if refusal != "" || res == nil || res.method != "grapple" {
		t.Fatalf("grapple: res=%v method=%q refusal=%q, want grapple", res, resMethod(res), refusal)
	}
}

func resMethod(res *resolvedAttempt) string {
	if res == nil {
		return "<nil>"
	}
	return res.method
}

func TestUsableCourseRequiresRefusal(t *testing.T) {
	s := newTestShared()
	p, _ := newTestPlayer("Usable")
	p.Skills().SetCurrentLevel(game.SkillAgility, 10, false)
	entry := &obstacleEntry{
		Level: 11,
		Requires: []requireAlt{{
			Method: "grapple",
			Skills: []skillReq{{Skill: "Agility", Level: 11}},
		}},
	}
	if _, refusal := s.usableCourse(p, entry, &stepContext{Player: p}); refusal != "You need an Agility level of at least 11 to attempt this." {
		t.Errorf("refusal = %q, want the skill line", refusal)
	}
}

func TestContinuesLap(t *testing.T) {
	gnome := &course{Key: "gnome", Name: "Gnome Stronghold"}
	adv := &course{Key: "shayzien-adv", Name: "Shayzien Advanced", SharesWith: "shayzien", SharesThrough: 3}
	cases := []struct {
		name     string
		progress *progressState
		course   *course
		index    int
		want     bool
	}{
		{"no progress", nil, gnome, 2, false},
		{"same course next", &progressState{Course: "gnome", Index: 1}, gnome, 2, true},
		{"same course gap", &progressState{Course: "gnome", Index: 1}, gnome, 3, false},
		{"shared within through", &progressState{Course: "shayzien", Index: 3}, adv, 4, true},
		{"shared past through", &progressState{Course: "shayzien", Index: 4}, adv, 5, false},
		{"other course", &progressState{Course: "gnome", Index: 1}, adv, 2, false},
	}
	for _, c := range cases {
		if got := continuesLap(c.progress, c.course, c.index); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	anyOrder := &course{Key: "pyramid", Name: "Agility Pyramid", AnyOrder: true}
	if !continuesLap(&progressState{Course: "pyramid", Index: 5}, anyOrder, 3) {
		t.Error("anyOrder course: any obstacle continues the lap")
	}
}

func TestAdvanceCourseLap(t *testing.T) {
	s := newTestShared()
	s.tables = LoadFromCache(nil)
	p, sess := newTestPlayer("Lap")
	course := &course{
		Key: "test", Name: "Test", Level: 1, LapBonusTenths: 0,
		Obstacles: []*obstacleEntry{{Index: 1}, {Index: 2}},
	}
	// Obstacle 1 starts the lap.
	s.finishObstacle(p, &resolvedAttempt{course: course, index: 1, xpTenths: 0}, true, true, false)
	if got := getProgress(p); got == nil || got.Course != "test" || got.Index != 1 {
		t.Fatalf("after obstacle 1: progress = %+v, want {test 1}", got)
	}
	// Obstacle 2 is the final index: the lap completes.
	s.finishObstacle(p, &resolvedAttempt{course: course, index: 2, xpTenths: 0}, true, true, false)
	if got := getProgress(p); got != nil {
		t.Errorf("after the lap: progress = %+v, want nil", got)
	}
	if laps := getLaps(p); laps["test"] != 1 {
		t.Errorf("laps = %v, want test:1", laps)
	}
	wantMsg := "Your Test lap count is: <col=ff0000>1</col>."
	found := false
	for _, m := range sess.messages {
		if m == wantMsg {
			found = true
		}
	}
	if !found {
		t.Errorf("messages = %v, want the lap-count line %q", sess.messages, wantMsg)
	}
}

func TestAdvanceCourseBrokenLap(t *testing.T) {
	s := newTestShared()
	s.tables = LoadFromCache(nil)
	p, _ := newTestPlayer("Lap")
	course := &course{
		Key: "test", Name: "Test", Level: 1,
		Obstacles: []*obstacleEntry{{Index: 1}, {Index: 2}, {Index: 3}},
	}
	setProgress(p, "test", 1)
	// Obstacle 3 does not follow obstacle 1: the lap breaks.
	s.finishObstacle(p, &resolvedAttempt{course: course, index: 3, xpTenths: 0}, true, true, false)
	if got := getProgress(p); got != nil {
		t.Errorf("after a broken lap: progress = %+v, want nil", got)
	}
	if laps := getLaps(p); laps["test"] != 0 {
		t.Errorf("laps = %v, want no lap recorded", laps)
	}
}

func TestAttemptObstacleRefusal(t *testing.T) {
	s := newTestShared()
	s.tables = LoadFromCache(nil)
	p, sess := newTestPlayer("Attempt")
	p.Skills().SetCurrentLevel(game.SkillAgility, 1, false)
	entry := &obstacleEntry{Level: 30, Steps: []step{{kind: stepAnim, animID: 828}}}
	ctx := &stepContext{Player: p, Obstacle: entry}
	res, refusal := s.usableCourse(p, entry, ctx)
	if res != nil || refusal == "" {
		t.Fatalf("usable = %v %q, want a refusal", res, refusal)
	}
	// attemptObstacle re-runs the gate and refuses without a run.
	s.attemptObstacle(p, ctx, &resolvedAttempt{course: &course{}, level: 30}, 1, loc(0, 0, 0))
	if len(s.runs) != 0 {
		t.Errorf("runs = %d, want 0 (refused)", len(s.runs))
	}
	want := "You need an Agility level of at least 30 to attempt this."
	found := false
	for _, m := range sess.messages {
		if m == want {
			found = true
		}
	}
	if !found {
		t.Errorf("messages = %v, want the refusal %q", sess.messages, want)
	}
}

func TestAttemptObstacleRunsAndPaysXP(t *testing.T) {
	s := newTestShared()
	s.tables = LoadFromCache(nil)
	p, sess := newTestPlayer("Attempt")
	p.Skills().SetCurrentLevel(game.SkillAgility, 30, false)
	entry := &obstacleEntry{
		Level:    30,
		XPtenths: 100,
		Steps:    []step{{kind: stepAnim, animID: 828}},
	}
	ctx := &stepContext{Player: p, Obstacle: entry}
	res, refusal := s.usableCourse(p, entry, ctx)
	if res == nil || refusal != "" {
		t.Fatalf("usable = %v %q, want a resolution", res, refusal)
	}
	before := p.Skills().Experience(game.SkillAgility)
	s.attemptObstacle(p, ctx, res, 1, loc(0, 0, 0))
	run := s.runs[p]
	if run == nil {
		t.Fatal("no run started")
	}
	for !run.finished {
		run.execute()
	}
	if got := p.Skills().Experience(game.SkillAgility) - before; got != 10 {
		t.Errorf("Agility XP gained = %d, want 10 (100 tenths, whole-XP truncation)", got)
	}
	_ = sess
}

func TestBlockTeleportMidObstacle(t *testing.T) {
	s := newTestShared()
	p, _ := newTestPlayer("Block")
	// Not busy: no opinion.
	event := &plugins.CanTeleportEvent{Player: p}
	s.blockTeleportMidObstacle(event)
	if event.Allow != nil {
		t.Errorf("idle: Allow = %v, want nil", *event.Allow)
	}
	// Busy: denied.
	s.run(stepContext{Player: p}, []step{{kind: stepWait, waitTicks: 5}}, runOptions{Agility: true})
	run := s.runs[p]
	if run == nil {
		t.Fatal("no run started")
	}
	run.execute()
	event = &plugins.CanTeleportEvent{Player: p}
	s.blockTeleportMidObstacle(event)
	if event.Allow == nil || *event.Allow {
		t.Errorf("busy: Allow = %v, want false", event.Allow)
	}
	for !run.finished {
		run.execute()
	}
	event = &plugins.CanTeleportEvent{Player: p}
	s.blockTeleportMidObstacle(event)
	if event.Allow != nil {
		t.Errorf("after finish: Allow = %v, want nil", *event.Allow)
	}
}

func TestToggleLapCounter(t *testing.T) {
	s := newTestShared()
	p, _ := newTestPlayer("Grace")
	event := &plugins.NpcInteractionEvent{Player: p, NpcID: 5919}
	if !s.toggleLapCounter(event) {
		t.Fatal("toggle returned false")
	}
	if !attrBoolValue(p, attrLapCounterOff) {
		t.Error("after first toggle: lap counter is on, want off")
	}
	if !s.toggleLapCounter(event) {
		t.Fatal("second toggle returned false")
	}
	if attrBoolValue(p, attrLapCounterOff) {
		t.Error("after second toggle: lap counter is off, want on")
	}
}

func TestFindObstacle(t *testing.T) {
	s := newTestShared()
	s.tables = LoadFromCache(nil)
	p, _ := newTestPlayer("Find")
	p.Skills().SetCurrentLevel(game.SkillAgility, 99, false)
	// Every indexed entry with an `at` tile and no requires
	// alternative resolves on that tile.
	found := 0
	for id, entries := range s.tables.ByObject {
		for _, entry := range entries {
			if entry.At == nil || len(entry.Requires) > 0 {
				continue
			}
			res, _ := s.findObstacle(nil, id, *entry.At, p)
			if res == nil {
				t.Errorf("findObstacle(%d, %v) = nil, want an obstacle", id, *entry.At)
			}
			found++
			break
		}
		if found >= 3 {
			break
		}
	}
	if found == 0 {
		t.Fatal("no `at` entries found to test")
	}
	if res, _ := s.findObstacle(nil, 999999, loc(0, 0, 0), p); res != nil {
		t.Errorf("findObstacle(unknown) = %v, want nil", res)
	}
}

// TestFindObstacleSetsObject is the phase 58 live-found fix:
// the clicked object must reach the step context. Before the
// fix, ctx.Object was never set, so ctxObjLoc always returned
// (0,0,0) and the pyramid stairs landings map never fired —
// every stairs climb used the pyramidHigher fallback from the
// player's tile. The player stands NORTH of stair 2 here, where
// the fallback (3356,2837,2) differs from the map's landing
// (3356,2835,2), so the test distinguishes them.
func TestFindObstacleSetsObject(t *testing.T) {
	s := newTestShared()
	s.tables = LoadFromCache(nil)
	p, _ := newTestPlayer("Stairs")
	p.Skills().SetCurrentLevel(game.SkillAgility, 99, false)
	p.SetLocation(loc(3356, 2834, 1)) // north of stair 2
	obj := fakeObject{id: 10857, loc: loc(3356, 2833, 1), typ: 10}
	res, ctx := s.findObstacle(obj, 10857, loc(3356, 2833, 1), p)
	if res == nil {
		t.Fatal("findObstacle(stair 2) = nil, want the stairs entry")
	}
	if ctx == nil || ctx.Object == nil {
		t.Fatal("findObstacle ctx.Object is nil, want the clicked stairs")
	}
	if got := ctxObjLoc(ctx); got != loc(3356, 2833, 1) {
		t.Errorf("ctxObjLoc = %v, want (3356,2833,1)", got)
	}
	if res.object == nil {
		t.Error("resolvedAttempt.object is nil, want the clicked stairs (finishObstacle ctx)")
	}
	if res.stepsFn == nil {
		t.Fatal("stairs stepsFn is nil")
	}
	steps, err := res.stepsFn(ctx)
	if err != nil {
		t.Fatalf("stepsFn: %v", err)
	}
	if len(steps) == 0 || steps[0].kind != stepTele {
		t.Fatalf("steps[0] = %+v, want a tele step", steps)
	}
	if steps[0].teleTo != loc(3356, 2835, 2) {
		t.Errorf("stairs tele = %v, want the landings map (3356,2835,2), not the fallback (3356,2837,2)", steps[0].teleTo)
	}
}

// TestRouteToObstacleObjectTile is the phase 58 live-found
// fix: a route tile that IS the object's own tile (the Falador
// rough wall, the Slayer Tower ivy) must not be set as the
// walk destination — the tile is occupied, the WalkToTile
// there never arrives, and the attempt silently never runs.
// The destination stays unset so the default object routing
// approaches the object instead. A route tile that is NOT the
// object tile (the Gnome log) is still set.
func TestRouteToObstacleObjectTile(t *testing.T) {
	s := newTestShared()
	s.tables = LoadFromCache(nil)
	p, _ := newTestPlayer("Route")
	p.Skills().SetCurrentLevel(game.SkillAgility, 52, false)
	p.SetLocation(loc(3033, 3389, 0))
	wall := fakeObject{id: 17049, loc: loc(3033, 3390, 0), typ: 0}
	ev := &plugins.ObjectRouteEvent{Player: p, Object: wall, ObjectID: 17049, ClickType: 1}
	s.routeToObstacle(ev)
	if ev.Destination != nil {
		t.Errorf("grapple wall destination = %v, want nil (route is the object tile)", *ev.Destination)
	}
	p.SetLocation(loc(2474, 3436, 0))
	log := fakeObject{id: 23145, loc: loc(2474, 3435, 0), typ: 22}
	ev2 := &plugins.ObjectRouteEvent{Player: p, Object: log, ObjectID: 23145, ClickType: 1}
	s.routeToObstacle(ev2)
	if ev2.Destination == nil || *ev2.Destination != loc(2474, 3436, 0) {
		t.Errorf("gnome log destination = %v, want (2474,3436,0)", ev2.Destination)
	}
}

func TestSkillMessage(t *testing.T) {
	if got := skillMessage("agility", 30); got != "You need an Agility level of at least 30 to attempt this." {
		t.Errorf("got %q", got)
	}
	if got := skillMessage("strength", 37); !strings.Contains(got, "a Strength level") {
		t.Errorf("got %q, want the 'a' article", got)
	}
}

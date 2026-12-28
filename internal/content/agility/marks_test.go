package agility

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

// marks_test.go — unit tests for marks of grace
// (Agility.plugin.js:402-521): the lap-end roll, the
// cooldown, the overlevel cut, course-mark recognition, the
// pickup credit, and the logout/login aging pause.

func markTestShared(t *testing.T) *shared {
	t.Helper()
	s := newTestShared()
	s.tables = LoadFromCache(nil)
	s.tables.MarkOfGraceItem = 11849
	return s
}

func markCourse() *course {
	return &course{
		Key:   "test",
		Name:  "Test",
		Level: 30,
		Marks: &marksSpec{
			ChanceNum: 1, ChanceDen: 1,
			Tiles: []game.Location{loc(1, 2, 3)},
		},
	}
}

func TestRollMarkOfGraceNoMarks(t *testing.T) {
	s := markTestShared(t)
	p, _ := newTestPlayer("Mark")
	if got := s.rollMarkOfGrace(p, &course{Key: "test", Name: "Test"}); len(got) != 0 {
		t.Errorf("no marks = %v, want none", got)
	}
}

func TestRollMarkOfGraceCooldown(t *testing.T) {
	s := markTestShared(t)
	p, _ := newTestPlayer("Mark")
	p.SetAttribute(attrMarkCooldown, s.clockMinute()+10)
	if got := s.rollMarkOfGrace(p, markCourse()); len(got) != 0 {
		t.Errorf("cooldown active = %v, want none", got)
	}
}

func TestRollMarkOfGraceSpawns(t *testing.T) {
	oldRand := mathRandFloat64
	oldIntn := randIntn
	oldRegister := registerGroundItem
	defer func() {
		mathRandFloat64 = oldRand
		randIntn = oldIntn
		registerGroundItem = oldRegister
	}()
	mathRandFloat64 = func() float64 { return 0 }
	randIntn = func(int) int { return 0 }
	var spawned []*game.ItemOnGround
	registerGroundItem = func(item *game.ItemOnGround) { spawned = append(spawned, item) }

	s := markTestShared(t)
	p, _ := newTestPlayer("Mark")
	course := markCourse()
	found := s.rollMarkOfGrace(p, course)
	if len(found) != 1 || found[0] != [2]int{11849, 1} {
		t.Fatalf("spawned items = %v, want [[11849 1]]", found)
	}
	if len(spawned) != 1 {
		t.Fatalf("ground stacks = %d, want 1", len(spawned))
	}
	stack := spawned[0]
	if stack.ItemID != 11849 || stack.GoesGlobal {
		t.Errorf("stack = id %d goesGlobal %v, want 11849 owner-only", stack.ItemID, stack.GoesGlobal)
	}
	if stack.EffectiveDespawnDelay() != 1000 {
		t.Errorf("despawn = %d, want 1000", stack.EffectiveDespawnDelay())
	}
	if stack.Position != loc(1, 2, 3) {
		t.Errorf("position = %v, want (1,2,3)", stack.Position)
	}
	if got := attrIntValue(p, attrMarkCooldown); int64(got) != s.clockMinute()+3 {
		t.Errorf("cooldown = %d, want minute+3", got)
	}
	if !s.isCourseMark(stack) {
		t.Error("spawned stack is not recognised as a course mark")
	}
	if len(s.marks[p]) != 1 {
		t.Errorf("tracked marks = %d, want 1", len(s.marks[p]))
	}
}

func TestRollMarkOfGraceOverlevel(t *testing.T) {
	oldRand := mathRandFloat64
	defer func() { mathRandFloat64 = oldRand }()
	s := markTestShared(t)
	p, _ := newTestPlayer("Mark")
	p.Skills().SetMaxLevel(game.SkillAgility, 60)
	course := markCourse()
	course.Marks.ChanceNum, course.Marks.ChanceDen = 2, 3
	course.Marks.OverlevelPenalty = true
	// Max 60 is 30 over the course level 30: chance 2/3 cut to
	// a fifth (2/15 ~ 0.133); rand 0.5 fails, and the diary
	// reroll chance is 0.
	mathRandFloat64 = func() float64 { return 0.5 }
	if got := s.rollMarkOfGrace(p, course); len(got) != 0 {
		t.Errorf("overlevel rand 0.5 = %v, want none", got)
	}
	// The same roll succeeds without the penalty.
	course.Marks.OverlevelPenalty = false
	if got := s.rollMarkOfGrace(p, course); len(got) != 1 {
		t.Errorf("no-penalty rand 0.5 = %v, want a mark", got)
	}
}

func TestIsCourseMark(t *testing.T) {
	s := markTestShared(t)
	mark := func(id int, global bool, delay int) *game.ItemOnGround {
		stack := game.NewItemOnGround(game.GroundItemSeenByPlayer, "Mark", loc(1, 2, 3), id, 1, nil, global, -1, false, nil)
		stack.SetDespawnDelay(delay)
		return stack
	}
	if !s.isCourseMark(mark(11849, false, 1000)) {
		t.Error("owner-only mark with 1000-tick despawn must count")
	}
	if s.isCourseMark(mark(11849, true, 1000)) {
		t.Error("a public mark must not count")
	}
	if s.isCourseMark(mark(11849, false, 300)) {
		t.Error("a mark with the default despawn must not count")
	}
	if s.isCourseMark(mark(1234, false, 1000)) {
		t.Error("another item with a 1000-tick despawn must not count")
	}
	if s.isCourseMark(nil) {
		t.Error("nil must not count")
	}
}

func TestCourseOfMark(t *testing.T) {
	s := markTestShared(t)
	for _, c := range s.tables.Courses {
		if c == nil || c.Marks == nil || len(c.Marks.Tiles) == 0 {
			continue
		}
		if got := s.courseOfMark(c.Marks.Tiles[0]); got != c {
			t.Errorf("courseOfMark(%v) = %v, want %v", c.Marks.Tiles[0], got, c)
		}
		return
	}
	t.Fatal("no course with mark tiles found")
}

func TestCreditMarkTaken(t *testing.T) {
	s := markTestShared(t)
	var course *course
	var tile game.Location
	for _, c := range s.tables.Courses {
		if c != nil && c.Marks != nil && len(c.Marks.Tiles) > 0 {
			course, tile = c, c.Marks.Tiles[0]
			break
		}
	}
	if course == nil {
		t.Fatal("no course with mark tiles found")
	}
	p, _ := newTestPlayer("Mark")
	stack := game.NewItemOnGround(game.GroundItemSeenByPlayer, p.Username, tile, 11849, 1, nil, false, -1, false, nil)
	stack.SetDespawnDelay(1000)

	var emitted []string
	s.emit = func(name string, payload any) { emitted = append(emitted, name) }
	s.creditMarkTaken(&listeners.GroundItemsTakenEvent{
		Player: p, GroundItem: stack, Source: "pickup", ItemID: 11849, Amount: 1,
	})
	found := false
	for _, name := range emitted {
		if name == CollectionLogObtainEventName {
			found = true
		}
	}
	if !found {
		t.Errorf("emitted = %v, want collection-log:obtain", emitted)
	}
	// No listener makes the find finish the lap by default.
	if laps := getLaps(p); laps[course.Key] != 0 {
		t.Errorf("laps = %v, want no lap without a completesLap answer", laps)
	}

	// A listener that completes the lap records and pays it.
	s.emit = func(name string, payload any) {
		emitted = append(emitted, name)
		if req, ok := payload.(*MarkTakenRequest); ok {
			req.CompletesLap = true
		}
	}
	s.creditMarkTaken(&listeners.GroundItemsTakenEvent{
		Player: p, GroundItem: stack, Source: "pickup", ItemID: 11849, Amount: 1,
	})
	if laps := getLaps(p); laps[course.Key] != 1 {
		t.Errorf("laps = %v, want %s:1 after a completing find", laps, course.Key)
	}

	// A telegrab logs the find but never finishes the lap.
	p2, _ := newTestPlayer("Mark2")
	s.emit = func(name string, payload any) {
		if req, ok := payload.(*MarkTakenRequest); ok {
			req.CompletesLap = true
		}
	}
	s.creditMarkTaken(&listeners.GroundItemsTakenEvent{
		Player: p2, GroundItem: stack, Source: "telegrab", ItemID: 11849, Amount: 1,
	})
	if laps := getLaps(p2); laps[course.Key] != 0 {
		t.Errorf("telegrab laps = %v, want none", laps)
	}
}

func TestPauseResumeMarks(t *testing.T) {
	oldRand := mathRandFloat64
	oldIntn := randIntn
	oldRegister := registerGroundItem
	defer func() {
		mathRandFloat64 = oldRand
		randIntn = oldIntn
		registerGroundItem = oldRegister
	}()
	mathRandFloat64 = func() float64 { return 0 }
	randIntn = func(int) int { return 0 }
	registerGroundItem = func(item *game.ItemOnGround) {}

	s := markTestShared(t)
	p, _ := newTestPlayer("Mark")
	if got := s.rollMarkOfGrace(p, markCourse()); len(got) != 1 {
		t.Fatalf("roll = %v, want a mark", got)
	}
	stack := s.marks[p][0]
	s.pauseMarksOnLogout(&plugins.PlayerLogoutEvent{Player: p})
	if !stack.AgingPaused {
		t.Error("after logout: AgingPaused is false, want true")
	}
	s.resumeMarksOnLogin(&plugins.PlayerLoginEvent{Player: p})
	if stack.AgingPaused {
		t.Error("after login: AgingPaused is true, want false")
	}
}

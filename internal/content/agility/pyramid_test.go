package agility

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// pyramid_test.go — unit tests for the Agility Pyramid's
// location helpers and top/level varbit sync
// (AgilityPyramid.Agility.js:238-310).

func pyramidPlayer(t *testing.T, x, y, z int) (*game.Player, *fakeSession) {
	t.Helper()
	p := game.NewPlayer("Pyramid", game.Location{X: x, Y: y, Z: z})
	p.SetRegistered(true)
	sess := &fakeSession{}
	p.Session = sess
	return p, sess
}

func TestOnPyramid(t *testing.T) {
	cases := []struct {
		loc  game.Location
		want bool
	}{
		{loc(3045, 4700, 0), true},  // interior, ground floor
		{loc(3038, 4690, 3), true},  // interior corner, top floor
		{loc(3052, 4705, 0), true},  // interior corner
		{loc(3037, 4700, 0), false}, // just west of the interior
		{loc(3360, 2840, 0), false}, // exterior, ground floor
		{loc(3360, 2840, 1), true},  // exterior, first floor
		{loc(3380, 2856, 2), true},  // exterior corner
		{loc(3381, 2840, 1), false}, // just east of the exterior
		{loc(3200, 3200, 0), false}, // Lumbridge
	}
	for _, c := range cases {
		if got := onPyramid(c.loc); got != c.want {
			t.Errorf("onPyramid(%v) = %v, want %v", c.loc, got, c.want)
		}
	}
}

func TestSyncPyramidTop(t *testing.T) {
	s := newTestShared()
	// On the pyramid with the top taken: the varbit re-sends.
	p, sess := pyramidPlayer(t, 3045, 4700, 0)
	p.SetAttribute(attrPyramidTop, true)
	s.syncPyramidTop(&plugins.PlayerLoginEvent{Player: p})
	if sess.varbits[pyramidTopVarbit] != 1 {
		t.Errorf("on pyramid: varbit 1556 = %d, want 1", sess.varbits[pyramidTopVarbit])
	}
	// Off the pyramid with the top taken: the top clears.
	p2, sess2 := pyramidPlayer(t, 3200, 3200, 0)
	p2.SetAttribute(attrPyramidTop, true)
	s.syncPyramidTop(&plugins.PlayerLoginEvent{Player: p2})
	if p2.GetAttribute(attrPyramidTop) != false {
		t.Error("off pyramid: top attribute stayed true, want false")
	}
	if sess2.varbits[pyramidTopVarbit] != 0 {
		t.Errorf("off pyramid: varbit 1556 = %d, want 0", sess2.varbits[pyramidTopVarbit])
	}
	// Top not taken: nothing sent.
	p3, sess3 := pyramidPlayer(t, 3045, 4700, 0)
	s.syncPyramidTop(&plugins.PlayerLoginEvent{Player: p3})
	if _, ok := sess3.varbits[pyramidTopVarbit]; ok {
		t.Error("top not taken: varbit 1556 was sent, want nothing")
	}
}

func TestSyncPyramidLevel(t *testing.T) {
	s := newTestShared()
	// Interior ground floor on the top square: level 2.
	p, sess := pyramidPlayer(t, 3045, 4700, 0)
	s.syncPyramidLevel(&plugins.PlayerLoginEvent{Player: p})
	if sess.varbits[pyramidLevelVarbit] != 2 {
		t.Errorf("interior ground: varbit 1550 = %d, want 2", sess.varbits[pyramidLevelVarbit])
	}
	// Exterior first floor: level 1.
	p2, sess2 := pyramidPlayer(t, 3360, 2840, 1)
	s.syncPyramidLevel(&plugins.PlayerLoginEvent{Player: p2})
	if sess2.varbits[pyramidLevelVarbit] != 1 {
		t.Errorf("exterior first: varbit 1550 = %d, want 1", sess2.varbits[pyramidLevelVarbit])
	}
	// Off the pyramid: nothing sent.
	p3, sess3 := pyramidPlayer(t, 3200, 3200, 0)
	s.syncPyramidLevel(&plugins.PlayerLoginEvent{Player: p3})
	if _, ok := sess3.varbits[pyramidLevelVarbit]; ok {
		t.Error("off pyramid: varbit 1550 was sent, want nothing")
	}
}

func TestClearPyramidTop(t *testing.T) {
	s := newTestShared()
	p, sess := pyramidPlayer(t, 3200, 3200, 0)
	p.SetAttribute(attrPyramidTop, true)
	s.clearPyramidTop(p)
	if p.GetAttribute(attrPyramidTop) != false {
		t.Error("off pyramid: top attribute stayed true, want false")
	}
	if sess.varbits[pyramidTopVarbit] != 0 {
		t.Errorf("off pyramid: varbit 1556 = %d, want 0", sess.varbits[pyramidTopVarbit])
	}
	// On the pyramid it stays taken.
	p2, sess2 := pyramidPlayer(t, 3045, 4700, 0)
	p2.SetAttribute(attrPyramidTop, true)
	s.clearPyramidTop(p2)
	if p2.GetAttribute(attrPyramidTop) != true {
		t.Error("on pyramid: top attribute cleared, want true")
	}
	if _, ok := sess2.varbits[pyramidTopVarbit]; ok {
		t.Error("on pyramid: varbit 1556 was sent, want nothing")
	}
}

func TestLeavePyramid(t *testing.T) {
	s := newTestShared()
	p, sess := pyramidPlayer(t, 3364, 2830, 0)
	p.SetAttribute(attrPyramidTop, true)
	s.leavePyramid(p)
	if p.GetAttribute(attrPyramidTop) != false {
		t.Error("after leaving: top attribute stayed true, want false")
	}
	if sess.varbits[pyramidTopVarbit] != 0 {
		t.Errorf("after leaving: varbit 1556 = %d, want 0", sess.varbits[pyramidTopVarbit])
	}
	if sess.varbits[pyramidLevelVarbit] != 0 {
		t.Errorf("after leaving: varbit 1550 = %d, want 0", sess.varbits[pyramidLevelVarbit])
	}
}

func TestPyramidCompletionXP(t *testing.T) {
	p, _ := newTestPlayer("Pyramid")
	p.Skills().SetMaxLevel(game.SkillAgility, 1)
	if got := pyramidCompletionXP(p); got != 308 {
		t.Errorf("level 1 = %d, want 308", got)
	}
	p.Skills().SetMaxLevel(game.SkillAgility, 30)
	if got := pyramidCompletionXP(p); got != 540 {
		t.Errorf("level 30 = %d, want 540", got)
	}
	p.Skills().SetMaxLevel(game.SkillAgility, 99)
	if got := pyramidCompletionXP(p); got != 1000 {
		t.Errorf("level 99 = %d, want 1000 (capped)", got)
	}
}

func TestPyramidLevelOf(t *testing.T) {
	if got := pyramidLevelOf(loc(3045, 4700, 0)); got != 2 {
		t.Errorf("top square ground = %d, want 2", got)
	}
	if got := pyramidLevelOf(loc(3360, 2840, 1)); got != 1 {
		t.Errorf("exterior first = %d, want 1", got)
	}
	if got := pyramidLevelOf(loc(3360, 2840, 3)); got != 3 {
		t.Errorf("exterior third = %d, want 3", got)
	}
}

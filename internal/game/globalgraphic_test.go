package game

import (
	"testing"
)

// graphicFakeSession records tile-graphic sends through the
// GlobalGraphicSender extension, on top of the package
// fakeSession's SessionPort.
type graphicFakeSession struct {
	*fakeSession
	graphics []graphicCall
}

type graphicCall struct {
	graphicID, height, delay, x, y, level int
}

func newGraphicFakeSession() *graphicFakeSession {
	return &graphicFakeSession{fakeSession: newFakeSession()}
}

func (f *graphicFakeSession) SendGraphic(graphicID, height, delay, x, y, level int) {
	f.graphics = append(f.graphics, graphicCall{graphicID, height, delay, x, y, level})
}

func graphicTestPlayer(name string, loc Location) (*Player, *graphicFakeSession) {
	p := NewPlayer(name, loc)
	sess := newGraphicFakeSession()
	p.Session = sess
	return p, sess
}

func TestSendGlobalGraphicGates(t *testing.T) {
	near, nearSess := graphicTestPlayer("near", Location{X: 3205, Y: 3200})
	far, farSess := graphicTestPlayer("far", Location{X: 3220, Y: 3200})
	otherLevel, otherSess := graphicTestPlayer("up", Location{X: 3205, Y: 3200, Z: 1})
	bot, botSess := graphicTestPlayer("bot", Location{X: 3205, Y: 3200})
	bot.IsBot = true
	nosess, _ := graphicTestPlayer("nosess", Location{X: 3205, Y: 3200})
	nosess.Session = nil
	old := networkPlayerSource
	SetNetworkPlayerSource(func() []*Player { return []*Player{near, far, otherLevel, bot, nosess} })
	defer SetNetworkPlayerSource(old)

	loc := Location{X: 3200, Y: 3200, Z: 0}
	SendGlobalGraphic(2582, 50, 0, loc, nil)
	if len(nearSess.graphics) != 1 {
		t.Errorf("near heard %d, want 1", len(nearSess.graphics))
	} else if nearSess.graphics[0] != (graphicCall{2582, 50, 0, 3200, 3200, 0}) {
		t.Errorf("near send = %+v", nearSess.graphics[0])
	}
	if len(farSess.graphics) != 0 {
		t.Errorf("far (20 tiles, view distance 15) heard %d, want 0", len(farSess.graphics))
	}
	if len(otherSess.graphics) != 0 {
		t.Errorf("other level heard %d, want 0", len(otherSess.graphics))
	}
	if len(botSess.graphics) != 0 {
		t.Errorf("bot heard %d, want 0", len(botSess.graphics))
	}
	// A graphic id of 0 or less sends nothing.
	before := len(nearSess.graphics)
	SendGlobalGraphic(0, 50, 0, loc, nil)
	SendGlobalGraphic(-1, 50, 0, loc, nil)
	if len(nearSess.graphics) != before {
		t.Error("graphic id <= 0 sent")
	}
	// A session without the GlobalGraphicSender extension drops.
	plain, _ := graphicTestPlayer("plain", Location{X: 3205, Y: 3200})
	plain.Session = newFakeSession()
	SetNetworkPlayerSource(func() []*Player { return []*Player{plain} })
	SendGlobalGraphic(2582, 50, 0, loc, nil)
	// No panic, no send: the plain fake records nothing graphic.
	// No source installed: nothing sends.
	SetNetworkPlayerSource(nil)
	SendGlobalGraphic(2582, 50, 0, loc, nil)
	if len(nearSess.graphics) != before {
		t.Error("unwired source sent")
	}
}

func TestSendGlobalGraphicAreaMatching(t *testing.T) {
	areaA := NewArea("a", nil)
	areaB := NewArea("b", nil)
	inA, sessA := graphicTestPlayer("inA", Location{X: 3200, Y: 3200})
	inA.SetArea(areaA)
	inB, sessB := graphicTestPlayer("inB", Location{X: 3200, Y: 3200})
	inB.SetArea(areaB)
	mainWorld, sessMain := graphicTestPlayer("main", Location{X: 3200, Y: 3200})
	old := networkPlayerSource
	SetNetworkPlayerSource(func() []*Player { return []*Player{inA, inB, mainWorld} })
	defer SetNetworkPlayerSource(old)

	loc := Location{X: 3200, Y: 3200, Z: 0}
	// Source area A: only A members see it.
	SendGlobalGraphic(2582, 50, 0, loc, areaA)
	if len(sessA.graphics) != 1 || len(sessB.graphics) != 0 || len(sessMain.graphics) != 0 {
		t.Errorf("area A graphic seen A=%d B=%d main=%d, want 1/0/0", len(sessA.graphics), len(sessB.graphics), len(sessMain.graphics))
	}
	// Source area nil (main world): only main-world players see it.
	SendGlobalGraphic(2582, 50, 0, loc, nil)
	if len(sessA.graphics) != 1 || len(sessB.graphics) != 0 || len(sessMain.graphics) != 1 {
		t.Errorf("main-world graphic seen A=%d B=%d main=%d, want 1/0/1", len(sessA.graphics), len(sessB.graphics), len(sessMain.graphics))
	}
}

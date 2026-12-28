package dwarfcannon

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Using a same-kind part on an unfinished cannon resumes
// setup; repeated uses while a part is pending do not
// double-schedule, and the other kind falls through.
func TestCannonSetupResume(t *testing.T) {
	h := newHarness(t)
	p, _ := h.player("resume", centre)
	giveParts(p, kinds["plain"])
	h.s.setUp(p, 6)
	h.tick()
	h.tick() // base placed, stand pending
	c := h.s.cannonOf(p)
	if c == nil || c.stage != 1 || !c.partPending {
		t.Fatalf("after base: %+v", c)
	}
	ev := &plugins.ItemOnObjectEvent{
		Player: p, ObjectID: 7, ItemID: 8,
		Object: game.NewGameObject(7, c.sw, 10, 0, nil),
	}
	if !h.s.resumeAction(ev) {
		t.Fatal("resume not claimed")
	}
	if !c.partPending {
		t.Fatal("pending cleared by duplicate resume")
	}
	// Other kind's part falls through.
	ev.ItemID = kinds["ornament"].parts[1]
	if h.s.resumeAction(ev) {
		t.Fatal("ornament part claimed on plain cannon")
	}
	// Setup still completes on schedule.
	for i := 0; i < 10; i++ {
		h.tick()
	}
	if c.stage != 4 {
		t.Fatalf("stage = %d, want 4", c.stage)
	}
}

type unchargedStaff struct{ fakeMethod }

func (unchargedStaff) PoweredStaffCharged(*game.Player) bool { return false }

// An uncharged powered staff counts as melee for cannon
// accuracy even with higher ranged.
func TestUnchargedPoweredStaffMeleeAccuracy(t *testing.T) {
	m := unchargedStaff{fakeMethod{typ: game.CombatTypeMagic, powered: true}}
	p := game.NewPlayer("x", centre)
	if got := accuracyStyleFor(m, p, 200, 100); got != game.CombatTypeMelee {
		t.Fatalf("uncharged staff style = %v, want melee", got)
	}
}

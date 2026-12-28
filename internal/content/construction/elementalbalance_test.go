package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

func TestBalanceShown(t *testing.T) {
	forms := balanceTierIDs{
		white: 100,
		red:   [6]int{101, 102, 103, 104, 105, 106},
		blue:  [6]int{111, 112, 113, 114, 115, 116},
		green: [6]int{121, 122, 123, 124, 125, 126},
		cyan:  [6]int{131, 132, 133, 134, 135, 136},
	}
	// Balanced shows white.
	if got := balanceShown(forms, 0, 0); got != 100 {
		t.Errorf("balanceShown(0,0): got %d, want white 100", got)
	}
	// Fire-dominant shows the red form at the shade.
	if got := balanceShown(forms, 3, 0); got != 103 {
		t.Errorf("balanceShown(3,0): got %d, want red shade 3 (103)", got)
	}
	// Water-dominant shows the blue form.
	if got := balanceShown(forms, -2, 0); got != 112 {
		t.Errorf("balanceShown(-2,0): got %d, want blue shade 2 (112)", got)
	}
	// Earth-dominant shows green; wind shows cyan.
	if got := balanceShown(forms, 0, 4); got != 124 {
		t.Errorf("balanceShown(0,4): got %d, want green shade 4 (124)", got)
	}
	if got := balanceShown(forms, 0, -1); got != 131 {
		t.Errorf("balanceShown(0,-1): got %d, want cyan shade 1 (131)", got)
	}
	// The stronger axis wins a tie between axes.
	if got := balanceShown(forms, 2, 2); got != 102 {
		t.Errorf("balanceShown(2,2): got %d, want red shade 2 (102)", got)
	}
}

func TestShiftBalance(t *testing.T) {
	// shiftBalance reports true only when the orb is
	// balanced (both axes 0) after the shift.
	b := &balanceState{}
	if shiftBalance(b, "fire", 1, 2) {
		t.Error("shiftBalance fire +2 from 0: got balanced, want false")
	}
	if b.fire != 2 {
		t.Errorf("shiftBalance fire +2: fire=%d, want 2", b.fire)
	}
	// Shifting past the clamp stays at 6.
	shiftBalance(b, "fire", 1, 6)
	if b.fire != 6 {
		t.Errorf("shiftBalance clamp: fire=%d, want 6", b.fire)
	}
	// Shifting back to zero balances the orb.
	if !shiftBalance(b, "fire", -1, 6) {
		t.Error("shiftBalance back to 0: got unbalanced, want balanced")
	}
	if b.fire != 0 {
		t.Errorf("shiftBalance back to 0: fire=%d, want 0", b.fire)
	}
	// The earth axis is independent.
	c := &balanceState{}
	if shiftBalance(c, "earth", -1, 3) {
		t.Error("shiftBalance earth -3: got balanced, want false")
	}
	if c.earth != -3 {
		t.Errorf("shiftBalance earth -3: earth=%d, want -3", c.earth)
	}
	// An unknown axis changes nothing.
	if shiftBalance(c, "void", 1, 1) {
		t.Error("shiftBalance unknown axis on unbalanced orb: got balanced, want false")
	}
	if c.earth != -3 {
		t.Errorf("shiftBalance unknown axis: earth=%d, want -3", c.earth)
	}
}

func TestClampInt(t *testing.T) {
	if got := clampInt(9, -6, 6); got != 6 {
		t.Errorf("clampInt(9): got %d, want 6", got)
	}
	if got := clampInt(-9, -6, 6); got != -6 {
		t.Errorf("clampInt(-9): got %d, want -6", got)
	}
	if got := clampInt(3, -6, 6); got != 3 {
		t.Errorf("clampInt(3): got %d, want 3", got)
	}
}

func TestCastOnBalanceUnknownSpell(t *testing.T) {
	p := newC2Player("caster")
	// No balance orb NPC: the cast is unhandled and allowed
	// (the hook is uncalled in production — no spell-on-NPC
	// hook exists — so this is the fail-closed shape).
	handled, allow := castOnBalance(p, nil, 1152)
	if handled || !allow {
		t.Errorf("castOnBalance(nil npc): handled=%v allow=%v, want false/true", handled, allow)
	}
}

func TestDistanceChebyshev(t *testing.T) {
	a := game.Location{X: 3200, Y: 3200, Z: 0}
	b := game.Location{X: 3203, Y: 3201, Z: 0}
	if got := distanceChebyshev(a, b); got != 3 {
		t.Errorf("distanceChebyshev: got %d, want 3", got)
	}
	if got := distanceChebyshev(a, a); got != 0 {
		t.Errorf("distanceChebyshev same: got %d, want 0", got)
	}
}

func TestResetBalance(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "GAMES_ROOM", map[string]string{"CENTREPIECE": "LESSER_MAGICAL_BALANCE"})
	// A live balance ends only in building mode.
	balanceMu.Lock()
	balances[h] = &balanceState{tier: "LESSER"}
	balanceMu.Unlock()
	t.Cleanup(func() {
		balanceMu.Lock()
		delete(balances, h)
		balanceMu.Unlock()
	})
	resetBalance(h)
	balanceMu.Lock()
	_, still := balances[h]
	balanceMu.Unlock()
	if !still {
		t.Error("resetBalance outside building mode: balance ended, want kept")
	}
	h.BuildingMode = true
	resetBalance(h)
	balanceMu.Lock()
	_, still = balances[h]
	balanceMu.Unlock()
	if still {
		t.Error("resetBalance in building mode: balance survives, want ended")
	}
}

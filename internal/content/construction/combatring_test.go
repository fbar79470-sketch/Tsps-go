package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

func TestRingOfRope(t *testing.T) {
	ids := installC2IDs(t)
	if got := ringOfRope(ids, 9301); got != "BOXING" {
		t.Errorf("ringOfRope(9301): got %q, want BOXING", got)
	}
	if got := ringOfRope(ids, 9999); got != "" {
		t.Errorf("ringOfRope unknown: got %q, want empty", got)
	}
	if got := ringOfRope(nil, 9301); got != "" {
		t.Errorf("ringOfRope nil ids: got %q, want empty", got)
	}
}

func TestRingRule(t *testing.T) {
	if got := ringRule("boxing"); got != "boxing" {
		t.Errorf("ringRule boxing: got %q, want boxing", got)
	}
	if got := ringRule("fencing"); got != "fencing" {
		t.Errorf("ringRule fencing: got %q, want fencing", got)
	}
	if got := ringRule("combat"); got != "" {
		t.Errorf("ringRule combat: got %q, want empty", got)
	}
}

func TestSignOf(t *testing.T) {
	if got := signOf(-5); got != -1 {
		t.Errorf("signOf(-5): got %d, want -1", got)
	}
	if got := signOf(0); got != 0 {
		t.Errorf("signOf(0): got %d, want 0", got)
	}
	if got := signOf(7); got != 1 {
		t.Errorf("signOf(7): got %d, want 1", got)
	}
}

func TestRackItems(t *testing.T) {
	ids := installC2IDs(t)
	gloves := rackItems(ids, "GLOVE_RACK")
	if len(gloves) != 2 {
		t.Fatalf("rackItems GLOVE_RACK: got %d rows, want 2", len(gloves))
	}
	if gloves[0][0] != "Red boxing gloves" || gloves[0][1] != 2001 {
		t.Errorf("rackItems GLOVE_RACK[0]: got %v, want Red boxing gloves/2001", gloves[0])
	}
	if got := rackItems(ids, "NOPE"); len(got) != 0 {
		t.Errorf("rackItems unknown: got %d rows, want 0", len(got))
	}
	if got := rackItems(nil, "GLOVE_RACK"); len(got) != 0 {
		t.Errorf("rackItems nil ids: got %d rows, want 0", len(got))
	}
}

func TestAllowedInRing(t *testing.T) {
	ids := installC2IDs(t)
	p := newC2Player("bare")
	// Boxing with bare hands is allowed.
	if !allowedInRing(p, "boxing", ids) {
		t.Error("allowedInRing boxing bare-handed: got false, want true")
	}
	// Fencing with bare hands is allowed too.
	if !allowedInRing(p, "fencing", ids) {
		t.Error("allowedInRing fencing bare-handed: got false, want true")
	}
	// An unknown rule has no restrictions.
	if !allowedInRing(p, "wrestling", ids) {
		t.Error("allowedInRing unknown rule: got false, want true")
	}
}

func TestAllowBountyHunterWeapons(t *testing.T) {
	// The payload is an emit-only map: in a combat ring the
	// area is allowed, elsewhere it is not.
	inside := map[string]any{"allowed": false}
	// No ring membership without a house: stays disallowed.
	allowBountyHunterWeapons(inside)
	if inside["allowed"] != false {
		t.Error("allowBountyHunterWeapons outside ring: got allowed, want false")
	}
	// A non-map payload is ignored, never a panic.
	allowBountyHunterWeapons("not a map")
	allowBountyHunterWeapons(nil)
	_ = game.Location{}
}

func TestLeftCombatRoom(t *testing.T) {
	p := newC2Player("leaver")
	// Leaving with no house must not panic.
	leftCombatRoom(p)
}

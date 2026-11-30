package construction

import (
	"testing"
)

func TestDummyNPCID(t *testing.T) {
	ids := installC2IDs(t)
	if got := dummyNPCID(ids, "COMBAT_DUMMY"); got != 1001 {
		t.Errorf("dummyNPCID COMBAT_DUMMY: got %d, want 1001", got)
	}
	if got := dummyNPCID(ids, "UNDEAD_COMBAT_DUMMY"); got != 1002 {
		t.Errorf("dummyNPCID UNDEAD_COMBAT_DUMMY: got %d, want 1002", got)
	}
	if got := dummyNPCID(ids, "NOPE"); got != -1 {
		t.Errorf("dummyNPCID unknown: got %d, want -1", got)
	}
	if got := dummyNPCID(nil, "COMBAT_DUMMY"); got != -1 {
		t.Errorf("dummyNPCID nil ids: got %d, want -1", got)
	}
}

func TestTendDummiesNoHouse(t *testing.T) {
	p := newC2Player("loner")
	// No active house: nothing to tend, no panic.
	tendDummies(p)
}

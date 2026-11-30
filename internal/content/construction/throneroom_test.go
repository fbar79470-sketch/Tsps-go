package construction

import (
	"testing"
)

// ---- throne room ----

func TestThroneLever(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("ThroneLever")
	c1House(t, s, p, "THRONE_ROOM", map[string]string{"LEVER": "OAK_LEVER"})
	leverID := c1ObjectID(s, "OAK_LEVER")
	if leverID == 0 {
		t.Skip("LEVER has no loc id")
	}
	if !s.pullLever(c1ObjEvent(p, leverID, "Pull")) {
		t.Fatal("pullLever should claim the lever")
	}
}

func TestThroneTrapdoorNoOubliette(t *testing.T) {
	s, _ := c1TestShared(t)
	p, sess := c1TestPlayer("ThroneTrap")
	c1House(t, s, p, "THRONE_ROOM", map[string]string{"trap": "TRAP_TRAPDOOR"})
	trapID := c1ObjectID(s, "TRAP_TRAPDOOR")
	if trapID == 0 {
		t.Skip("TRAP_TRAPDOOR has no loc id")
	}
	if !s.trapdoorDrop(c1ObjEvent(p, trapID, "Drop")) {
		t.Fatal("trapdoorDrop should claim the trapdoor")
	}
	if !sess.hasMessage("There is no oubliette below.") {
		t.Errorf("messages = %v; want the no-oubliette refusal", sess.messages)
	}
}

func TestThroneTrapdoorDropsVictim(t *testing.T) {
	s, _ := c1TestShared(t)
	owner, _ := c1TestPlayer("ThroneOwner")
	victim, _ := c1TestPlayer("ThroneVictim")
	house := c1House(t, s, owner, "THRONE_ROOM", map[string]string{"trap": "TRAP_TRAPDOOR"})
	setActiveHouse(victim, house)
	t.Cleanup(func() { setActiveHouse(victim, nil) })
	// An oubliette below the throne room (floor 0).
	SetRoomAt(house.Save, 0, 4, 4, "OUBLIETTE", 0)
	trapID := c1ObjectID(s, "TRAP_TRAPDOOR")
	if trapID == 0 {
		t.Skip("TRAP_TRAPDOOR has no loc id")
	}
	before := victim.Location()
	if !s.trapdoorDrop(c1ObjEvent(owner, trapID, "Drop")) {
		t.Fatal("trapdoorDrop should claim the trapdoor")
	}
	got := victim.Location()
	if got.Z != before.Z-1 || got.X != before.X || got.Y != before.Y {
		t.Errorf("victim location = %+v; want one floor below %+v", got, before)
	}
}

func TestChallengeModeFlag(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("ThroneChallenge")
	house := c1House(t, s, p, "THRONE_ROOM", map[string]string{})
	// Challenge mode lives in Slice C2's dungeon state
	// (Dungeon.Construction.js stateOf(house).challenge), not
	// in the house save.
	if inChallengeMode(house) {
		t.Error("challenge mode should start off")
	}
	setChallengeMode(house, true)
	if !inChallengeMode(house) {
		t.Error("challenge mode should be on after setting it")
	}
	setChallengeMode(house, false)
	if inChallengeMode(house) {
		t.Error("challenge mode should be off after clearing it")
	}
}

package construction

import (
	"osrs-go-server/internal/content/ladders"
	"testing"
)

// ---- stairs ----

func TestStairsClimbUp(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("StairsUp")
	c1House(t, s, p, "SKILL_HALL", map[string]string{"stairs": "OAK_STAIRCASE_UP"})
	stairID := c1ObjectID(s, "OAK_STAIRCASE_UP")
	if stairID == 0 {
		t.Skip("OAK_STAIRCASE_UP has no loc id")
	}
	before := p.Location()
	if !s.climbStair(c1ObjEvent(p, stairID, "Climb")) {
		t.Fatal("climbStair should claim the staircase")
	}
	got := p.Location()
	if got.Z != before.Z+1 || got.X != before.X || got.Y != before.Y {
		t.Errorf("location after climbing = %+v; want one floor above %+v", got, before)
	}
}

func TestStairsClimbDown(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("StairsDown")
	c1House(t, s, p, "SKILL_HALL", map[string]string{"stairs": "OAK_STAIRCASE_DOWN"})
	stairID := c1ObjectID(s, "OAK_STAIRCASE_DOWN")
	if stairID == 0 {
		t.Skip("OAK_STAIRCASE_DOWN has no loc id")
	}
	before := p.Location()
	if !s.climbStair(c1ObjEvent(p, stairID, "Climb")) {
		t.Fatal("climbStair should claim the staircase")
	}
	got := p.Location()
	if got.Z != before.Z-1 {
		t.Errorf("location after climbing down = %+v; want Z %d", got, before.Z-1)
	}
}

func TestStairsLadderAnimatesFirst(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("StairsLadder")
	c1House(t, s, p, "SKILL_HALL", map[string]string{"ladder": "OAK_LADDER"})
	ladderID := c1ObjectID(s, "OAK_LADDER")
	if ladderID == 0 {
		t.Skip("OAK_LADDER has no loc id")
	}
	before := p.Location()
	if !s.climbStair(c1ObjEvent(p, ladderID, "Climb")) {
		t.Fatal("climbStair should claim the ladder")
	}
	// Ladders move a tick later: not yet moved.
	if p.Location() != before {
		t.Error("a ladder should not move the player until a tick later")
	}
	// Tick the shared's task manager: the move lands.
	for i := 1; i <= 3; i++ {
		s.tasks.Process(int64(i))
	}
	if p.Location().Z != before.Z+1 {
		t.Errorf("location after the ladder tick = %+v; want one floor above %+v", p.Location(), before)
	}
}

func TestStairsBuildFailsClosed(t *testing.T) {
	s, _ := c1TestShared(t)
	p, sess := c1TestPlayer("StairsBuild")
	house := c1House(t, s, p, "SKILL_HALL", map[string]string{"stairs": "OAK_STAIRCASE_UP"})
	house.BuildingMode = true
	stairID := c1ObjectID(s, "OAK_STAIRCASE_UP")
	if stairID == 0 {
		t.Skip("OAK_STAIRCASE_UP has no loc id")
	}
	if !s.buildRoomThroughStair(c1ObjEvent(p, stairID, "Build")) {
		t.Fatal("buildRoomThroughStair should claim the build")
	}
	if !sess.hasMessage("You cannot connect a room here.") {
		t.Errorf("messages = %v; want the cannot-connect refusal", sess.messages)
	}
}

func TestStairsRoomRemovalWarning(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("StairsWarn")
	house := c1House(t, s, p, "SKILL_HALL", map[string]string{"stairs": "OAK_STAIRCASE_UP"})
	room := house.RoomAt(1, 4, 4)
	ev := &RoomRemovingEvent{Player: p, House: house, Position: RoomPosition{Floor: 1, X: 4, Y: 4}, Room: room}
	s.stairRemovalWarning(ev)
	if ev.Warning == "" {
		t.Error("removing a room with a staircase should warn")
	}
}

func TestStairsLadderClaim(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("StairsClaim")
	c1House(t, s, p, "SKILL_HALL", map[string]string{"stairs": "OAK_STAIRCASE_UP"})
	stairID := c1ObjectID(s, "OAK_STAIRCASE_UP")
	if stairID == 0 {
		t.Skip("OAK_STAIRCASE_UP has no loc id")
	}
	req := &ladders.ClimbClaimEvent{Player: p, ObjectID: stairID}
	s.claimHouseLadder(req)
	if !req.Handled {
		t.Error("claimHouseLadder should claim a house staircase")
	}
	// Outside a house: no claim.
	guest, _ := c1TestPlayer("StairsGuest")
	req2 := &ladders.ClimbClaimEvent{Player: guest, ObjectID: stairID}
	s.claimHouseLadder(req2)
	if req2.Handled {
		t.Error("claimHouseLadder should not claim outside a house")
	}
}

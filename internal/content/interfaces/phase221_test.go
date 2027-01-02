package interfaces

import (
	"path/filepath"
	"testing"

	"osrs-go-server/internal/plugins"
)

// Phase 221 gap fixes: kicked/leaving members are
// removed once the removal period lapses.

func TestGroupingRemovalSweep221(t *testing.T) {
	t.Setenv("OSRS_GROUPS_FILE",
		filepath.Join(t.TempDir(), "groups.json"))
	resetGroupStoreForTest()
	now := int64(1_700_000_000_000)
	old := groupNow
	groupNow = func() int64 { return now }
	defer func() { groupNow = old }()
	hub := plugins.NewHub(append([]plugins.Plugin{{
		Name: "Wilderness", Register: func(*plugins.Api) {},
	}}, Plugins()...), plugins.HubOptions{})
	hub.Load()
	leader, _ := testPlayer()
	leader.Username = "leader221"
	member, _ := testPlayer()
	member.Username = "member221"
	third, _ := testPlayer()
	third.Username = "third221"

	create := map[string]any{"player": leader}
	hub.EmitCustomEvent("grouping:create", create)
	if create["created"] != true {
		t.Fatalf("grouping:create: %v", create)
	}
	me := groupIdentify(leader)
	them := groupIdentify(member)
	other := groupIdentify(third)
	group := groupOf(me.profile, me.account)
	if group == nil || them == nil || other == nil {
		t.Fatal("group or identities missing")
	}
	shared.mu.Lock()
	for _, id := range []*groupIdentity{them, other} {
		group.members[id.account] = true
		group.joined[id.account] = now
		groupMembersOf[groupSlot(me.profile, id.account)] = group
	}
	groupsSaveLocked()
	shared.mu.Unlock()

	// Kick the member: marked with a timestamp, still
	// listed inside the period.
	kick := map[string]any{"player": leader, "target": "member221"}
	hub.EmitCustomEvent("grouping:kick", kick)
	if kick["kicked"] != true || !group.kicked[them.account] ||
		group.kickedAt[them.account] != now {
		t.Fatalf("kick mark: %v at=%d", kick,
			group.kickedAt[them.account])
	}
	if removed := groupSweepRemovals(now + groupRemovalPeriod - 1); removed != 0 ||
		!group.members[them.account] {
		t.Fatalf("early sweep removed %d", removed)
	}
	// Period lapsed: removed, group survives.
	if removed := groupSweepRemovals(now + groupRemovalPeriod); removed != 1 ||
		group.members[them.account] ||
		groupOf(me.profile, them.account) != nil {
		t.Fatalf("sweep removed %d member=%v", removed,
			group.members[them.account])
	}

	// Leaving leader: handover skips a kicked successor
	// and lands on the remaining member.
	shared.mu.Lock()
	group.members[them.account] = true
	group.joined[them.account] = now
	group.kicked[them.account] = true
	group.kickedAt[them.account] = now
	groupMembersOf[groupSlot(me.profile, them.account)] = group
	group.leaving[me.account] = true
	group.leavingAt[me.account] = now
	group.stepDown = them.account
	groupsSaveLocked()
	shared.mu.Unlock()
	if removed := groupSweepRemovals(now + groupRemovalPeriod); removed != 2 {
		t.Fatalf("leader sweep removed %d", removed)
	}
	if group.leader != other.account ||
		!group.members[other.account] ||
		group.members[me.account] || group.members[them.account] {
		t.Fatalf("handover wrong: leader=%d members=%v",
			group.leader, group.members)
	}

	// Legacy mark with no timestamp: stamped on first
	// sweep, removed only a full period later; a sole
	// member's group dissolves.
	shared.mu.Lock()
	group.leaving[other.account] = true
	delete(group.leavingAt, other.account)
	groupsSaveLocked()
	shared.mu.Unlock()
	if removed := groupSweepRemovals(now); removed != 0 ||
		group.leavingAt[other.account] != now {
		t.Fatalf("legacy stamp: removed %d at=%d", removed,
			group.leavingAt[other.account])
	}
	if removed := groupSweepRemovals(now + groupRemovalPeriod); removed != 1 ||
		groupOf(me.profile, other.account) != nil {
		t.Fatalf("dissolve sweep removed %d", removed)
	}
}

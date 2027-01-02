package interfaces

import (
	"path/filepath"
	"testing"

	"osrs-go-server/internal/plugins"
)

// Phase 225 gap fix: group matchmaking queues form a
// group at the target size.

func TestGroupingMatchmaking225(t *testing.T) {
	t.Setenv("OSRS_GROUPS_FILE",
		filepath.Join(t.TempDir(), "groups.json"))
	resetGroupStoreForTest()
	matchMu225.Lock()
	matchQueues225 = map[string]*matchQueue225{}
	matchMu225.Unlock()
	hub := plugins.NewHub(append([]plugins.Plugin{{
		Name: "Wilderness", Register: func(*plugins.Api) {},
	}}, Plugins()...), plugins.HubOptions{})
	hub.Load()
	one, _ := testPlayer()
	one.Username = "match225one"
	two, _ := testPlayer()
	two.Username = "match225two"
	three, _ := testPlayer()
	three.Username = "match225tre"

	// First player queues at position 1, no group yet.
	req := map[string]any{"player": one, "activity": "cox225", "size": 2}
	hub.EmitCustomEvent("grouping:matchmake", req)
	if req["queued"] != true || req["matched"] != false ||
		req["position"] != 1 {
		t.Fatalf("first queue: %v", req)
	}
	// Re-queueing the same activity reports the position;
	// another activity refuses until unqueue.
	req = map[string]any{"player": one, "activity": "cox225"}
	hub.EmitCustomEvent("grouping:matchmake", req)
	if req["queued"] != true || req["position"] != 1 {
		t.Fatalf("re-queue: %v", req)
	}
	req = map[string]any{"player": one, "activity": "tob225"}
	hub.EmitCustomEvent("grouping:matchmake", req)
	if req["queued"] != false || req["reason"] == "" {
		t.Fatalf("second activity: %v", req)
	}
	// Cancel dequeues; cancelling again reports false.
	req = map[string]any{"player": one}
	hub.EmitCustomEvent("grouping:matchmake-cancel", req)
	if req["cancelled"] != true {
		t.Fatalf("cancel: %v", req)
	}
	req = map[string]any{"player": one}
	hub.EmitCustomEvent("grouping:matchmake-cancel", req)
	if req["cancelled"] != false {
		t.Fatalf("second cancel: %v", req)
	}

	// Two queued players form a group, first leads, both
	// leave the queue.
	if queued, matched, pos, refusal := matchmake225(one, "cox225", 2); !queued || matched || pos != 1 || refusal != "" {
		t.Fatalf("queue one: %v %v %d %q", queued, matched, pos, refusal)
	}
	if queued, matched, _, refusal := matchmake225(two, "cox225", 2); queued || !matched || refusal != "" {
		t.Fatalf("queue two: %v %v %q", queued, matched, refusal)
	}
	me := groupIdentify(one)
	them := groupIdentify(two)
	group := groupOf(me.profile, me.account)
	if group == nil || group.leader != me.account ||
		!group.members[them.account] ||
		groupOf(them.profile, them.account) != group {
		t.Fatalf("matched group wrong: %+v", group)
	}
	if activity, _ := matchQueued225(one); activity != "" {
		t.Fatalf("leader still queued for %s", activity)
	}
	if activity, _ := matchQueued225(two); activity != "" {
		t.Fatalf("member still queued for %s", activity)
	}
	// A grouped player cannot queue again.
	if _, _, _, refusal := matchmake225(one, "tob225", 2); refusal == "" {
		t.Fatal("grouped player queued")
	}
	// Default size is 2; a lone third player waits, and
	// logout dequeues them.
	if queued, matched, pos, _ := matchmake225(three, "toa225", 0); !queued || matched || pos != 1 {
		t.Fatalf("queue three: %v %v %d", queued, matched, pos)
	}
	hub.EmitPlayerLogout(&plugins.PlayerLogoutEvent{Player: three, Username: three.Username})
	if activity, _ := matchQueued225(three); activity != "" {
		t.Fatalf("logout left player queued for %s", activity)
	}
	// Target size caps at the group cap.
	if got := matchTarget225("cox225", 99); got != groupMemberCap {
		t.Fatalf("target cap = %d", got)
	}
}

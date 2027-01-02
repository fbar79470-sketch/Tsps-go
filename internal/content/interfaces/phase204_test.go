package interfaces

import (
	"path/filepath"
	"testing"

	"osrs-go-server/internal/plugins"
)

// Phase 204 gap fixes: the grouping:* GroupIronman event
// surface and the grouping:can-join ask.

func TestGroupingEvents204(t *testing.T) {
	t.Setenv("OSRS_GROUPS_FILE", filepath.Join(t.TempDir(), "groups.json"))
	resetGroupStoreForTest()
	hub := testHub(t)
	leader, _ := testPlayer()
	leader.Username = "leader204"
	member, _ := testPlayer()
	member.Username = "member204"

	create := map[string]any{"player": leader}
	hub.EmitCustomEvent("grouping:create", create)
	if create["created"] != true {
		t.Fatalf("grouping:create: %v", create)
	}
	// Seat the member directly (invite needs presence).
	me := groupIdentify(leader)
	them := groupIdentify(member)
	group := groupOf(me.profile, me.account)
	if group == nil || them == nil {
		t.Fatal("group or member identity missing")
	}
	shared.mu.Lock()
	group.members[them.account] = true
	group.joined[them.account] = 1
	groupMembersOf[groupSlot(me.profile, them.account)] = group
	groupsSaveLocked()
	shared.mu.Unlock()

	rename := map[string]any{"player": leader, "name": "  Iron Pals  "}
	hub.EmitCustomEvent("grouping:rename", rename)
	if rename["renamed"] != true || group.name != "Iron Pals" {
		t.Fatalf("rename: %v name=%q", rename, group.name)
	}
	// Non-leader rename refused.
	rename = map[string]any{"player": member, "name": "Nope"}
	hub.EmitCustomEvent("grouping:rename", rename)
	if rename["renamed"] == true || group.name != "Iron Pals" {
		t.Fatal("member renamed the group")
	}

	promote := map[string]any{"player": leader, "target": "member204"}
	hub.EmitCustomEvent("grouping:promote", promote)
	if promote["promoted"] != true || group.stepDown != them.account {
		t.Fatalf("promote: %v stepDown=%d", promote, group.stepDown)
	}
	get := map[string]any{"player": leader}
	hub.EmitCustomEvent("grouping:get", get)
	snap, _ := get["group"].(map[string]any)
	if snap["name"] != "Iron Pals" {
		t.Fatalf("snapshot name: %v", snap["name"])
	}
	if sd, _ := snap["stepDown"].(map[string]any); sd == nil ||
		sd["successor"] != "member204" {
		t.Fatalf("snapshot stepDown: %v", snap["stepDown"])
	}
	cancel := map[string]any{"player": leader}
	hub.EmitCustomEvent("grouping:cancel-step-down", cancel)
	if cancel["cancelled"] != true || group.stepDown != 0 {
		t.Fatalf("cancel-step-down: %v", cancel)
	}

	kick := map[string]any{"player": leader, "target": "member204"}
	hub.EmitCustomEvent("grouping:kick", kick)
	if kick["kicked"] != true || !group.kicked[them.account] ||
		!group.members[them.account] {
		t.Fatalf("kick mark: %v kicked=%v member=%v",
			kick, group.kicked[them.account], group.members[them.account])
	}
	unkick := map[string]any{"player": leader, "target": "member204"}
	hub.EmitCustomEvent("grouping:unkick", unkick)
	if unkick["unkicked"] != true || group.kicked[them.account] {
		t.Fatalf("unkick: %v", unkick)
	}

	of := map[string]any{"name": "member204", "groups": []any{}}
	hub.EmitCustomEvent("grouping:of-account", of)
	groups, _ := of["groups"].([]any)
	if len(groups) != 1 {
		t.Fatalf("of-account groups: %v", of["groups"])
	}

	// can-join: unanswered allows; a refusing answerer
	// (the GroupIronman restrictions shape) blocks.
	if allowed, _ := groupCanJoin("invite", member, leader, group); !allowed {
		t.Fatal("can-join refused with no answerer")
	}
	stub := plugins.Plugin{
		Name: "CanJoinStub204",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("grouping:can-join", func(payload any) {
				m := payload.(map[string]any)
				m["allowed"] = false
				m["reason"] = "Variant mismatch."
			})
		},
	}
	hub2 := plugins.NewHub(append(append([]plugins.Plugin{
		{Name: "Wilderness", Register: func(*plugins.Api) {}},
	}, Plugins()...), stub), plugins.HubOptions{})
	hub2.Load()
	if allowed, reason := groupCanJoin("join", member, leader, group); allowed ||
		reason != "Variant mismatch." {
		t.Fatalf("can-join refusal: allowed=%v reason=%q", allowed, reason)
	}
}

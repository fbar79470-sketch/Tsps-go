package interfaces

import (
	"path/filepath"
	"testing"

	"osrs-go-server/internal/plugins"
)

// Phase 205 gap fixes: grouping:leave/-stay/-disband and
// the persisted leaving flag.

func TestGroupingLeaveStayDisband205(t *testing.T) {
	t.Setenv("OSRS_GROUPS_FILE", filepath.Join(t.TempDir(), "groups.json"))
	resetGroupStoreForTest()
	period := true
	list := append([]plugins.Plugin{{
		Name: "Wilderness", Register: func(*plugins.Api) {},
	}, {
		Name: "LeavingPeriod205",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("grouping:leaving-period", func(payload any) {
				if m, ok := payload.(map[string]any); ok && !period {
					m["period"] = false
				}
			})
		},
	}}, Plugins()...)
	hub := plugins.NewHub(list, plugins.HubOptions{})
	hub.Load()
	leader, _ := testPlayer()
	leader.Username = "leader205"
	member, _ := testPlayer()
	member.Username = "member205"

	create := map[string]any{"player": leader}
	hub.EmitCustomEvent("grouping:create", create)
	if create["created"] != true {
		t.Fatalf("grouping:create: %v", create)
	}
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

	// No leaving-period answerer: period stands, so the
	// member is marked leaving and stays listed.
	leave := map[string]any{"player": member}
	hub.EmitCustomEvent("grouping:leave", leave)
	if leave["left"] != true || !group.leaving[them.account] ||
		!group.members[them.account] {
		t.Fatalf("leave mark: %v leaving=%v member=%v",
			leave, group.leaving[them.account], group.members[them.account])
	}
	get := map[string]any{"player": member}
	hub.EmitCustomEvent("grouping:get", get)
	snap, _ := get["group"].(map[string]any)
	rows, _ := snap["members"].([]map[string]any)
	seenLeaving := false
	for _, row := range rows {
		if row["name"] == "Member205" && row["leaving"] == true {
			seenLeaving = true
		}
	}
	if !seenLeaving {
		t.Fatalf("snapshot leaving flag: %v", rows)
	}

	// Stay cancels the pending leave.
	stay := map[string]any{"player": member}
	hub.EmitCustomEvent("grouping:stay", stay)
	if stay["staying"] != true || group.leaving[them.account] {
		t.Fatalf("stay: %v leaving=%v", stay, group.leaving[them.account])
	}
	stay = map[string]any{"player": member}
	hub.EmitCustomEvent("grouping:stay", stay)
	if stay["staying"] == true {
		t.Fatal("stay without a pending leave accepted")
	}

	// With the period answered false (unformed group),
	// leave is immediate.
	period = false
	leave = map[string]any{"player": member}
	hub.EmitCustomEvent("grouping:leave", leave)
	if leave["left"] != true || group.members[them.account] {
		t.Fatalf("immediate leave: %v member=%v",
			leave, group.members[them.account])
	}

	// Non-leader disband refused; leader disband dissolves.
	disband := map[string]any{"player": member}
	hub.EmitCustomEvent("grouping:disband", disband)
	if disband["disbanded"] == true {
		t.Fatal("non-leader disbanded the group")
	}
	disband = map[string]any{"player": leader}
	hub.EmitCustomEvent("grouping:disband", disband)
	if disband["disbanded"] != true ||
		groupOf(me.profile, me.account) != nil {
		t.Fatalf("disband: %v", disband)
	}
}

package agentmcp

import (
	"sort"
	"testing"

	"tsps-go/internal/game"
)

// TestToolInventory pins the tool set: the 41 Phase 70 core
// tools, the 36 Phase 71a Edit*/Cache tools, and the 8 Phase
// 71b Load/Perf/Vision tools (85 total). EditSizes'
// find_similar_locs is held out pending Tyler's
// loc-sizes.json import decision; QuestHelper's 3 tools are
// excluded (unported Java-bridge runtime).
func TestToolInventory(t *testing.T) {
	want := []string{
		"login", "logout", "disconnect",
		"list_players", "observe", "plan_route", "walk_to", "interact",
		"npc_option", "object_option", "ground_item_option",
		"inventory_option", "use_item", "close_interface", "chat",
		"send_packet", "wait_ticks",
		"travel_to",
		"dialogue", "dialogue_continue", "dialogue_choose", "dialogue_amount",
		"bank", "bank_withdraw", "bank_deposit",
		"shop", "shop_buy", "shop_sell",
		"social", "friend", "friend_rank", "private_message",
		"clan_chat_setup", "clan_chat",
		"command", "can_attack", "set_npc_hitpoints", "can_teleport",
		"player_option", "cast_spell", "advance_time",
		"search_objects", "describe_object", "place_object",
		"remove_object", "clear_area", "restore_area",
		"list_placed_objects",
		"place_objects", "build_shape", "build_preset", "plan_build",
		"list_presets",
		"search_npcs", "describe_npc", "spawn_npc", "remove_npc",
		"list_spawned_npcs",
		"capture_style", "list_styles", "build_wall",
		"find_buildings", "capture_template", "list_templates",
		"paste_template",
		"build_house", "build_graveyard", "build_farm",
		"describe_tile", "paint_ground", "set_height",
		"clear_terrain", "list_region_packs",
		"cache_kinds", "cache_inspect", "cache_search",
		"cache_used_by",
		"load_spawn", "load_despawn", "load_status",
		"server_perf", "plugin_perf", "perf_sample",
		"vision_screenshot", "vision_clip",
	}
	if len(want) != 85 {
		t.Fatalf("want list has %d tools, expected 85", len(want))
	}
	got := NewToolServer().ToolNames()
	if len(got) != 85 {
		t.Fatalf("registered %d tools, want 85: %v", len(got), got)
	}
	sort.Strings(want)
	sort.Strings(got)
	for i := range want {
		if want[i] != got[i] {
			t.Fatalf("tool[%d] = %q, want %q (got %v)", i, got[i], want[i], got)
		}
	}
}

// TestRightsOverrideAutosaveSafe pins the grant mechanism: the
// override lives only in memory; setting, normal-player reset,
// command re-elevation and logout clearing never touch any
// persisted state (there is no save to mutate by construction).
func TestRightsOverrideAutosaveSafe(t *testing.T) {
	p := &game.Player{}
	if _, ok := RightsOverride(p); ok {
		t.Fatal("fresh player has a rights override")
	}
	rt.setRights(p, game.RightsDeveloper)
	if id, ok := RightsOverride(p); !ok || id != game.RightsDeveloper {
		t.Fatalf("override = %d,%v want developer", id, ok)
	}
	rt.normalPlayer(p)
	if id, _ := RightsOverride(p); id != game.RightsNone {
		t.Fatalf("normal player override = %d, want none", id)
	}
	seen := -1
	err := rt.withDeveloper(p, func() error {
		seen, _ = RightsOverride(p)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen != game.RightsDeveloper {
		t.Fatalf("withDeveloper saw %d, want developer", seen)
	}
	if id, _ := RightsOverride(p); id != game.RightsNone {
		t.Fatalf("after withDeveloper override = %d, want restored none", id)
	}
	rt.onLogout(p)
	if _, ok := RightsOverride(p); ok {
		t.Fatal("logout left a rights override")
	}
}

// TestGrantSkipsBots: bot players never receive the grant.
func TestGrantSkipsBots(t *testing.T) {
	t.Setenv("AGENT_MCP", "1")
	bot := &game.Player{IsBot: true}
	rt.grantDeveloper(bot)
	if _, ok := RightsOverride(bot); ok {
		t.Fatal("bot received a rights override")
	}
	human := &game.Player{}
	rt.grantDeveloper(human)
	if id, ok := RightsOverride(human); !ok || id != game.RightsDeveloper {
		t.Fatal("human login did not receive the developer grant")
	}
	rt.clearRights(human)
}

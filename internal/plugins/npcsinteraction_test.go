package plugins

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// onNpcsInteraction tests (phase 78, seam S3): the
// name-list registration over the shared name hooks,
// grounded in PluginManager.ts:3155-3180, 3498-3508 and
// PluginTypes.ts:1079-1082. Fixtures: newTestHub /
// testPlayer.

func npcsEvent(player *game.Player, npc *game.NPC, name, action string) *NpcInteractionEvent {
	return &NpcInteractionEvent{
		Player: player, NPC: npc, NpcID: 364, ClickType: 1,
		Location: npc.Location(), DefinitionName: name, Action: action,
	}
}

func TestOnNpcsInteractionMatchesEveryListedName(t *testing.T) {
	h, _ := newTestHub()
	player := testPlayer("sailor")
	npc := game.NewNPC(364, game.Location{X: 3029, Y: 3217, Z: 0})
	var seen []string
	newApi(h, "Pirates").OnNpcsInteraction([]string{"Seaman Lorris", "Seaman Thresnor", "Captain Tobias"},
		map[string]NpcInteractionHandler{
			"Travel": func(ev *NpcInteractionEvent) bool {
				seen = append(seen, ev.DefinitionName)
				return true
			},
		})
	for _, name := range []string{"Seaman Lorris", "Seaman Thresnor", "Captain Tobias"} {
		if !h.EmitNpcInteraction(npcsEvent(player, npc, name, "Travel")) {
			t.Fatalf("%s Travel unhandled, want claimed", name)
		}
	}
	if len(seen) != 3 {
		t.Fatalf("seen = %v, want all three names", seen)
	}
	// An unlisted name and an unlisted action fall through.
	if h.EmitNpcInteraction(npcsEvent(player, npc, "Seaman Morris", "Travel")) {
		t.Error("unlisted name handled, want fall-through")
	}
	if h.EmitNpcInteraction(npcsEvent(player, npc, "Seaman Lorris", "Talk-to")) {
		t.Error("unlisted action handled, want fall-through")
	}
}

func TestOnNpcsInteractionInvalidAndDuplicateNames(t *testing.T) {
	h, logs := newTestHub()
	player := testPlayer("sailor")
	npc := game.NewNPC(364, game.Location{X: 3029, Y: 3217, Z: 0})
	calls := 0
	// One empty name (dropped, warned) and one duplicate
	// (collapsed by the name set, no double registration:
	// a false return must not run the handler twice).
	newApi(h, "Pirates").OnNpcsInteraction([]string{"", "Seaman Lorris", "Seaman Lorris"},
		map[string]NpcInteractionHandler{
			"Travel": func(*NpcInteractionEvent) bool { calls++; return false },
		})
	if !strings.Contains(logs.String(), "dropped 1 invalid name") {
		t.Fatalf("logs = %q, want the invalid-name warning", logs.String())
	}
	if h.EmitNpcInteraction(npcsEvent(player, npc, "Seaman Lorris", "Travel")) {
		t.Fatal("false return claimed the click")
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1 (duplicate name collapsed)", calls)
	}

	// Nil actions and all-invalid names register nothing.
	h2, _ := newTestHub()
	newApi(h2, "Nil").OnNpcsInteraction([]string{"Seaman Lorris"}, nil)
	newApi(h2, "Empty").OnNpcsInteraction([]string{""}, map[string]NpcInteractionHandler{
		"Travel": func(*NpcInteractionEvent) bool { return true },
	})
	newApi(h2, "NilAction").OnNpcsInteraction([]string{"Seaman Lorris"}, map[string]NpcInteractionHandler{
		"Travel": nil,
	})
	if h2.EmitNpcInteraction(npcsEvent(player, npc, "Seaman Lorris", "Travel")) {
		t.Fatal("invalid registrations handled the click, want none registered")
	}
}

func TestOnNpcsInteractionOrderAgainstAnyHooks(t *testing.T) {
	h, _ := newTestHub()
	player := testPlayer("sailor")
	npc := game.NewNPC(364, game.Location{X: 3029, Y: 3217, Z: 0})
	var order []string
	// Registered first, but the any list runs last (TS
	// emitNpcInteraction order): the name hook wins.
	newApi(h, "Any").OnAnyNpcInteraction(map[string]NpcInteractionHandler{
		"Travel": func(*NpcInteractionEvent) bool { order = append(order, "any"); return true },
	})
	newApi(h, "Pirates").OnNpcsInteraction([]string{"Seaman Lorris"}, map[string]NpcInteractionHandler{
		"Travel": func(*NpcInteractionEvent) bool { order = append(order, "name"); return true },
	})
	if !h.EmitNpcInteraction(npcsEvent(player, npc, "Seaman Lorris", "Travel")) {
		t.Fatal("unhandled, want the name hook to claim")
	}
	if len(order) != 1 || order[0] != "name" {
		t.Fatalf("order = %v, want [name] only", order)
	}
}

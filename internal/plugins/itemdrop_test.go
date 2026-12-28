package plugins

import (
	"testing"

	"osrs-go-server/internal/game"
)

// onItemDropPolicy tests (phase 78, seam S3): the
// registration wrapper guard, the handled short-circuit,
// and dropToGround mutation, grounded in
// PluginManager.ts:2045-2050, 4296-4315 and
// PluginTypes.ts:846-854, 1220. The listener integration
// is tested in internal/listeners. Fixtures: newTestHub /
// testPlayer.

func dropEvent(player *game.Player) *ItemDropEvent {
	return &ItemDropEvent{
		Player: player, InterfaceID: game.InventoryInterfaceID,
		Item: game.NewItem(550, 1), ItemID: 550, Slot: 3, DropToGround: true,
	}
}

func TestOnItemDropPolicyHandledStopsLaterHooks(t *testing.T) {
	h, _ := newTestHub()
	player := testPlayer("dropper")
	var order []string
	newApi(h, "Pass").OnItemDropPolicy(func(ev *ItemDropEvent) { order = append(order, "pass") })
	newApi(h, "Claim").OnItemDropPolicy(func(ev *ItemDropEvent) {
		order = append(order, "claim")
		ev.Handled = true
	})
	newApi(h, "After").OnItemDropPolicy(func(ev *ItemDropEvent) { order = append(order, "after") })
	newApi(h, "Nil").OnItemDropPolicy(nil)

	if !h.EmitItemDropPolicy(dropEvent(player)) {
		t.Fatal("emit = false, want handled")
	}
	if len(order) != 2 || order[0] != "pass" || order[1] != "claim" {
		t.Fatalf("order = %v, want [pass claim] (handled stops later hooks)", order)
	}
}

func TestOnItemDropPolicyDropToGroundAndGuards(t *testing.T) {
	h, _ := newTestHub()
	player := testPlayer("dropper")
	newApi(h, "KeepOffFloor").OnItemDropPolicy(func(ev *ItemDropEvent) { ev.DropToGround = false })
	event := dropEvent(player)
	if h.EmitItemDropPolicy(event) {
		t.Fatal("emit = true, want unhandled")
	}
	if event.DropToGround {
		t.Fatal("DropToGround still true, want the hook's false to stick")
	}

	// Pre-handled: returns true, no hook runs.
	ran := false
	h2, _ := newTestHub()
	newApi(h2, "Watch").OnItemDropPolicy(func(*ItemDropEvent) { ran = true })
	pre := dropEvent(player)
	pre.Handled = true
	if !h2.EmitItemDropPolicy(pre) || ran {
		t.Fatalf("pre-handled = (handled, ran %v), want (true, false)", ran)
	}
	// Nil player: the wrapper guard skips the handler.
	noPlayer := dropEvent(nil)
	if h2.EmitItemDropPolicy(noPlayer) || ran {
		t.Fatalf("nil player ran the hook (ran %v), want skipped", ran)
	}
	if h2.EmitItemDropPolicy(nil) {
		t.Fatal("nil event = handled, want false")
	}
	var nilHub *Hub
	if nilHub.EmitItemDropPolicy(dropEvent(player)) {
		t.Fatal("nil hub = handled, want false")
	}
}

package plugins

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Ground-item-family tests: the registration methods, emits,
// and gate contracts in grounditem.go, grounded in
// PluginManager.ts (emitGroundItemPickup 1908-1913,
// emitGroundItemInteraction 1995-2015, registration guards
// 3038-3074 and 4067-4075) and PluginTypes.ts (event shape
// 822-829, onGroundItemClick 1188-1192, onGroundItemPickup
// 1193). Fixtures only: newTestHub and testPlayer come from
// api_test.go / hooks_test.go.

func testGroundItemEvent(player *game.Player) *GroundItemPickupEvent {
	stack := game.NewItemOnGround(game.GroundItemSeenByEveryone, "", game.Location{X: 10, Y: 20, Z: 0}, 526, 1, nil, false, -1, false, nil)
	return &GroundItemPickupEvent{
		Player:       player,
		GroundItem:   stack,
		GroundItemID: 526,
		ClickType:    1,
		Location:     game.Location{X: 10, Y: 20, Z: 0},
	}
}

func TestOnGroundItemPickupRunsAllHooks(t *testing.T) {
	h, _ := newTestHub()
	player := testPlayer("picker")
	calls := 0
	newApi(h, "First").OnGroundItemPickup(func(ev *GroundItemPickupEvent) {
		calls++
		if ev.Player != player || ev.GroundItemID != 526 || ev.ClickType != 1 {
			t.Errorf("event = %+v, want player + 526 + clickType 1", ev)
		}
		ev.Handled = true
	})
	// The pickup emit runs ALL hooks (PluginManager.ts:
	// 1908-1913): the second hook still runs after the first
	// claims, but the registration wrapper skips it once the
	// event is handled (PluginManager.ts:4072), so it sees a
	// handled event and must not run its body.
	secondRan := false
	newApi(h, "Second").OnGroundItemPickup(func(ev *GroundItemPickupEvent) {
		secondRan = true
	})
	if !h.EmitGroundItemPickup(testGroundItemEvent(player)) {
		t.Fatal("EmitGroundItemPickup = false, want true (first hook claimed)")
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	if secondRan {
		t.Error("second hook ran on a handled pickup event, want it skipped by the wrapper")
	}
	// No hooks: false. Nil event / nil hub: false.
	h2, _ := newTestHub()
	if h2.EmitGroundItemPickup(testGroundItemEvent(player)) {
		t.Fatal("EmitGroundItemPickup with no hooks = true, want false")
	}
	if h2.EmitGroundItemPickup(nil) {
		t.Fatal("EmitGroundItemPickup(nil) = true, want false")
	}
	var nilHub *Hub
	if nilHub.EmitGroundItemPickup(testGroundItemEvent(player)) {
		t.Fatal("nil hub EmitGroundItemPickup = true, want false")
	}
	// A nil handler registers nothing.
	newApi(h2, "Nil").OnGroundItemPickup(nil)
	if h2.EmitGroundItemPickup(testGroundItemEvent(player)) {
		t.Fatal("nil handler claimed a pickup, want no claim")
	}
}

func TestOnGroundItemClickShortCircuits(t *testing.T) {
	h, _ := newTestHub()
	player := testPlayer("clicker")
	calls := 0
	newApi(h, "Bury").OnGroundItemClick([]int{526}, 3, func(ev *GroundItemClickEvent) bool {
		calls++
		if ev.Player != player || ev.GroundItemID != 526 || ev.ClickType != 3 {
			t.Errorf("event = %+v, want player + 526 + clickType 3", ev)
		}
		return true
	})
	newApi(h, "Second").OnGroundItemClick([]int{526}, 3, func(*GroundItemClickEvent) bool {
		calls++
		return true
	})
	ev := testGroundItemEvent(player)
	ev.ClickType = 3
	if !h.EmitGroundItemClick(ev) {
		t.Fatal("EmitGroundItemClick = false, want true (first hook claimed)")
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1 (short-circuit on handled)", calls)
	}
	// A wrong item id or click type matches nothing.
	ev2 := testGroundItemEvent(player)
	ev2.ClickType = 3
	ev2.GroundItemID = 999
	if h.EmitGroundItemClick(ev2) {
		t.Fatal("EmitGroundItemClick for an unregistered item = true, want false")
	}
	ev3 := testGroundItemEvent(player)
	ev3.ClickType = 2
	if h.EmitGroundItemClick(ev3) {
		t.Fatal("EmitGroundItemClick for an unregistered clickType = true, want false")
	}
	// A handler returning false falls through: the emit
	// reports unclaimed.
	h2, _ := newTestHub()
	newApi(h2, "FallsThrough").OnGroundItemClick([]int{526}, 3, func(*GroundItemClickEvent) bool { return false })
	ev4 := testGroundItemEvent(player)
	ev4.ClickType = 3
	if h2.EmitGroundItemClick(ev4) {
		t.Fatal("EmitGroundItemClick with a false-returning hook = true, want false")
	}
	// Guards: nil event, missing player/groundItem, and an
	// already-handled event all return false without running
	// hooks (PluginManager.ts:1997-1999).
	if h.EmitGroundItemClick(nil) {
		t.Fatal("EmitGroundItemClick(nil) = true, want false")
	}
	ev5 := testGroundItemEvent(player)
	ev5.Player = nil
	if h.EmitGroundItemClick(ev5) {
		t.Fatal("EmitGroundItemClick with nil player = true, want false")
	}
	ev6 := testGroundItemEvent(player)
	ev6.GroundItem = nil
	if h.EmitGroundItemClick(ev6) {
		t.Fatal("EmitGroundItemClick with nil ground item = true, want false")
	}
	ev7 := testGroundItemEvent(player)
	ev7.ClickType = 3
	ev7.Handled = true
	if h.EmitGroundItemClick(ev7) {
		t.Fatal("EmitGroundItemClick with a pre-handled event = true, want false")
	}
	var nilHub *Hub
	if nilHub.EmitGroundItemClick(ev) {
		t.Fatal("nil hub EmitGroundItemClick = true, want false")
	}
}

func TestOnGroundItemClickRegistrationValidation(t *testing.T) {
	h, buf := newTestHub()
	player := testPlayer("clicker")
	// No valid ids, or a click type outside 1-5, registers
	// nothing (and logs a warning, mirroring the onNpcClick
	// precedent).
	newApi(h, "Bad").OnGroundItemClick([]int{-1}, 3, func(*GroundItemClickEvent) bool { return true })
	newApi(h, "BadType").OnGroundItemClick([]int{526}, 6, func(*GroundItemClickEvent) bool { return true })
	ev := testGroundItemEvent(player)
	ev.ClickType = 3
	if h.EmitGroundItemClick(ev) {
		t.Fatal("invalid registrations claimed a click, want none registered")
	}
	if buf.Len() == 0 {
		t.Error("no warning logged for the invalid registrations, want a warning")
	}
	// A nil handler registers nothing.
	newApi(h, "Nil").OnGroundItemClick([]int{526}, 3, nil)
	if h.EmitGroundItemClick(ev) {
		t.Fatal("nil handler claimed a click, want no claim")
	}
}

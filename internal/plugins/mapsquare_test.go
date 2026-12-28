package plugins

import (
	"testing"

	"osrs-go-server/internal/game"
)

// onPlayerMapSquareChange tests (phase 78, seam S3):
// registration order, the run-all emit, and the nil
// guards, grounded in PluginManager.ts:812-816,
// 3191-3195 and PluginTypes.ts:41-46, 1006. The crossing
// detection itself is tested in internal/game
// (active_regions). Fixtures: newTestHub / testPlayer.

func TestOnPlayerMapSquareChangeRunsAllInOrder(t *testing.T) {
	h, _ := newTestHub()
	player := testPlayer("walker")
	var order []string
	var got *PlayerMapSquareChangeEvent
	newApi(h, "First").OnPlayerMapSquareChange(func(ev *PlayerMapSquareChangeEvent) {
		order = append(order, "first")
		got = ev
	})
	newApi(h, "Second").OnPlayerMapSquareChange(func(ev *PlayerMapSquareChangeEvent) {
		order = append(order, "second")
	})
	// A nil handler registers nothing and does not panic.
	newApi(h, "Nil").OnPlayerMapSquareChange(nil)

	prev := game.Location{X: 3200, Y: 3200, Z: 0}
	next := game.Location{X: 3264, Y: 3200, Z: 0}
	h.EmitPlayerMapSquareChange(&PlayerMapSquareChangeEvent{Player: player, Previous: prev, Location: next})
	if len(order) != 2 || order[0] != "first" || order[1] != "second" {
		t.Fatalf("order = %v, want [first second]", order)
	}
	if got == nil || got.Player != player || got.Previous != prev || got.Location != next {
		t.Fatalf("event = %+v, want player with prev/next tiles", got)
	}
}

func TestEmitPlayerMapSquareChangeGuards(t *testing.T) {
	h, _ := newTestHub()
	calls := 0
	newApi(h, "Watch").OnPlayerMapSquareChange(func(*PlayerMapSquareChangeEvent) { calls++ })
	h.EmitPlayerMapSquareChange(nil)
	h.EmitPlayerMapSquareChange(&PlayerMapSquareChangeEvent{})
	var nilHub *Hub
	nilHub.EmitPlayerMapSquareChange(&PlayerMapSquareChangeEvent{Player: testPlayer("x")})
	if calls != 0 {
		t.Fatalf("calls = %d, want 0 for nil event/player/hub", calls)
	}
}

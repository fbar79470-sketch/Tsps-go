package plugins

import (
	"testing"

	"osrs-go-server/internal/game"
)

// NPC-route family tests: the registration method and emit in
// npcroute.go, grounded in PluginManager.emitNpcRoute
// (PluginManager.ts:1235-1243) and PluginTypes.ts
// (PluginNpcRouteEvent 169-189, overload 1068). Fixtures only.

func TestEmitNpcRouteRaisesRange(t *testing.T) {
	h, _ := newTestHub()
	api := newApi(h, "P")
	api.OnNpcRoute(func(ev *NpcRouteEvent) { ev.Range = 9 })
	npc := game.NewNPC(100, game.Location{X: 3090, Y: 3524, Z: 0})
	ev := &NpcRouteEvent{
		Player:    testObjectPlayer(),
		NPC:       npc,
		NpcID:     100,
		ClickType: 1,
		Location:  game.Location{X: 3090, Y: 3524, Z: 0},
		Range:     1,
	}
	h.EmitNpcRoute(ev)
	if ev.Range != 9 {
		t.Fatalf("Range = %d, want 9 (hook-raised range must survive the emit)", ev.Range)
	}
}

func TestEmitNpcRouteClampsRange(t *testing.T) {
	h, _ := newTestHub()
	api := newApi(h, "P")
	api.OnNpcRoute(func(ev *NpcRouteEvent) { ev.Range = 99 })
	api.OnNpcRoute(func(ev *NpcRouteEvent) { ev.Range = 0 })
	npc := game.NewNPC(100, game.Location{X: 3090, Y: 3524, Z: 0})
	ev := &NpcRouteEvent{Player: testObjectPlayer(), NPC: npc, NpcID: 100, Range: 1}
	h.EmitNpcRoute(ev)
	// The last hook wins (no reset between hooks), then the
	// emit clamps to 1..24.
	if ev.Range != 1 {
		t.Fatalf("Range = %d, want 1 (0 clamped up)", ev.Range)
	}
	ev2 := &NpcRouteEvent{Player: testObjectPlayer(), NPC: npc, NpcID: 100, Range: 1}
	h2, _ := newTestHub()
	newApi(h2, "P").OnNpcRoute(func(ev *NpcRouteEvent) { ev.Range = 99 })
	h2.EmitNpcRoute(ev2)
	if ev2.Range != 24 {
		t.Fatalf("Range = %d, want 24 (99 clamped down)", ev2.Range)
	}
}

func TestEmitNpcRouteNilGuards(t *testing.T) {
	h, _ := newTestHub()
	api := newApi(h, "P")
	ran := false
	api.OnNpcRoute(func(ev *NpcRouteEvent) { ran = true })
	// No player: the wrapper skips the hook, the emit still
	// clamps the range.
	ev := &NpcRouteEvent{NPC: game.NewNPC(100, game.Location{}), Range: 30}
	h.EmitNpcRoute(ev)
	if ran {
		t.Fatal("hook ran for a player-less event, want it skipped")
	}
	if ev.Range != 24 {
		t.Fatalf("Range = %d, want 24 (clamp still applies)", ev.Range)
	}
	var nilHub *Hub
	nilHub.EmitNpcRoute(ev)
	h.EmitNpcRoute(nil)
	api.OnNpcRoute(nil)
}

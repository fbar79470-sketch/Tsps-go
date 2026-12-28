package plugins

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Item-on-player family tests: the registration method and emit
// in itemonplayer.go, grounded in PluginManager.emitItemOnPlayer
// (PluginManager.ts:1939-1944) and PluginTypes.ts
// (PluginItemOnPlayerEvent 733-743, overload 1205). Fixtures
// only.

func TestEmitItemOnPlayerPlain(t *testing.T) {
	h, _ := newTestHub()
	api := newApi(h, "P")
	var order []string
	api.OnItemOnPlayer(func(ev *PluginItemOnPlayerEvent) {
		order = append(order, "main-1")
	}, nil)
	api.OnItemOnPlayer(func(ev *PluginItemOnPlayerEvent) {
		order = append(order, "main-2")
		ev.Handled = true
	}, nil)
	// A plain handler after a claim is skipped by the wrapper.
	api.OnItemOnPlayer(func(ev *PluginItemOnPlayerEvent) {
		order = append(order, "main-3")
	}, nil)
	ev := &PluginItemOnPlayerEvent{
		Player:      testObjectPlayer(),
		Target:      testObjectPlayer(),
		TargetIndex: 5,
		Item:        game.NewItem(995, 1),
		ItemID:      995,
		Slot:        0,
		InterfaceID: 3214,
	}
	if !h.EmitItemOnPlayer(ev) {
		t.Fatal("a claiming plain hook must make the emit return true")
	}
	if len(order) != 2 || order[0] != "main-1" || order[1] != "main-2" {
		t.Fatalf("order = %v, want [main-1 main-2]", order)
	}
	if ev.TargetIndex != 5 || ev.ItemID != 995 || ev.Slot != 0 {
		t.Fatalf("event = %+v, want 5/995/0", ev)
	}
	// Unhandled uses fall through silently: no claim, no error.
	h2, _ := newTestHub()
	api2 := newApi(h2, "P")
	ran := false
	api2.OnItemOnPlayer(func(ev *PluginItemOnPlayerEvent) { ran = true }, nil)
	ev2 := &PluginItemOnPlayerEvent{
		Player: testObjectPlayer(),
		Target: testObjectPlayer(),
		Item:   game.NewItem(995, 1),
		ItemID: 995,
		Slot:   0,
	}
	if h2.EmitItemOnPlayer(ev2) || !ran {
		t.Fatalf("unhandled emit must return false after running hooks: handled=%v ran=%v", ev2.Handled, ran)
	}
	// Nil guards: a nil hub, a nil event, and a nil handler run nothing.
	var nilHub *Hub
	if nilHub.EmitItemOnPlayer(ev2) {
		t.Fatal("nil Hub emit must return false")
	}
	if h.EmitItemOnPlayer(nil) {
		t.Fatal("nil event emit must return false")
	}
	api.OnItemOnPlayer(nil, nil)
}

func TestEmitItemOnPlayerNilTargetSkipped(t *testing.T) {
	h, _ := newTestHub()
	ran := false
	newApi(h, "P").OnItemOnPlayer(func(ev *PluginItemOnPlayerEvent) { ran = true }, nil)
	ev := &PluginItemOnPlayerEvent{
		Player: testObjectPlayer(),
		Target: nil,
		Item:   game.NewItem(995, 1),
		ItemID: 995,
	}
	if h.EmitItemOnPlayer(ev) || ran {
		t.Fatal("a nil-target event must skip hooks and return false")
	}
}

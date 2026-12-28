package plugins

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Item-on-NPC family tests: the registration method and emit in
// itemonnpc.go, grounded in PluginManager.ts (emitItemOnNpc
// 1932-1937, onItemOnNpc 4146-4162) and PluginTypes.ts
// (PluginItemOnNpcEvent 744-762, overload 1206). Fixtures only.

func TestEmitItemOnNpcPlain(t *testing.T) {
	h, _ := newTestHub()
	api := newApi(h, "P")
	var order []string
	api.OnItemOnNpc(func(ev *PluginItemOnNpcEvent) {
		order = append(order, "main-1")
	}, nil)
	api.OnItemOnNpc(func(ev *PluginItemOnNpcEvent) {
		order = append(order, "main-2")
		ev.Handled = true
	}, nil)
	// A plain handler after a claim is skipped by the wrapper.
	api.OnItemOnNpc(func(ev *PluginItemOnNpcEvent) {
		order = append(order, "main-3")
	}, nil)
	npc := game.NewNPC(100, game.Location{X: 3090, Y: 3524, Z: 0})
	ev := &PluginItemOnNpcEvent{
		Player:         testObjectPlayer(),
		Target:         npc,
		DefinitionName: "Bob",
		NpcID:          100,
		TargetIndex:    300,
		Item:           game.NewItem(995, 1),
		ItemID:         995,
		Slot:           0,
		InterfaceID:    3214,
	}
	if !h.EmitItemOnNpc(ev) {
		t.Fatal("a claiming plain hook must make the emit return true")
	}
	if len(order) != 2 || order[0] != "main-1" || order[1] != "main-2" {
		t.Fatalf("order = %v, want [main-1 main-2]", order)
	}
	if ev.DefinitionName != "Bob" || ev.NpcID != 100 || ev.TargetIndex != 300 {
		t.Fatalf("event = %+v, want Bob/100/300", ev)
	}
	// Unhandled uses fall through silently: no claim, no error.
	h2, _ := newTestHub()
	api2 := newApi(h2, "P")
	ran := false
	api2.OnItemOnNpc(func(ev *PluginItemOnNpcEvent) { ran = true }, nil)
	ev2 := &PluginItemOnNpcEvent{
		Player:      testObjectPlayer(),
		Target:      npc,
		NpcID:       100,
		TargetIndex: 300,
		Item:        game.NewItem(995, 1),
		ItemID:      995,
		Slot:        0,
		InterfaceID: 3214,
	}
	if h2.EmitItemOnNpc(ev2) || !ran {
		t.Fatalf("unhandled emit must return false after running hooks: handled=%v ran=%v", ev2.Handled, ran)
	}
	// Nil guards: a nil hub, a nil event, and a nil handler run nothing.
	var nilHub *Hub
	if nilHub.EmitItemOnNpc(ev2) {
		t.Fatal("nil Hub emit must return false")
	}
	if h.EmitItemOnNpc(nil) {
		t.Fatal("nil event emit must return false")
	}
	api.OnItemOnNpc(nil, nil)
}

func TestOnItemOnNpcNotedFilter(t *testing.T) {
	h, _ := newTestHub()
	h.SetItemResolver(func(id int) (string, bool) {
		// 996 is the noted coins; 995 is unnoted.
		switch id {
		case 995:
			return "Coins", false
		case 996:
			return "Coins", true
		default:
			return "Coins", false
		}
	})
	api := newApi(h, "P")
	ran := false
	noted := false
	api.OnItemOnNpc(func(ev *PluginItemOnNpcEvent) {
		ran = true
		ev.Handled = true
	}, &ItemUseFilter{Noted: &noted})
	npc := game.NewNPC(100, game.Location{X: 3090, Y: 3524, Z: 0})
	ev := &PluginItemOnNpcEvent{
		Player:      testObjectPlayer(),
		Target:      npc,
		NpcID:       100,
		TargetIndex: 300,
		Item:        game.NewItem(995, 1),
		ItemID:      995,
		Slot:        0,
		InterfaceID: 3214,
	}
	if !h.EmitItemOnNpc(ev) || !ran {
		t.Fatalf("unnoted item must match the noted:false filter: handled=%v ran=%v", ev.Handled, ran)
	}
	// A noted item fails the same filter.
	ran = false
	ev.ItemID = 996
	ev.Item = game.NewItem(996, 1)
	ev.Handled = false
	if h.EmitItemOnNpc(ev) || ran {
		t.Fatalf("noted item must skip the noted:false filter: handled=%v ran=%v", ev.Handled, ran)
	}
}

func TestEmitItemOnNpcNilGuards(t *testing.T) {
	h, _ := newTestHub()
	api := newApi(h, "P")
	ran := false
	api.OnItemOnNpc(func(ev *PluginItemOnNpcEvent) { ran = true }, nil)
	npc := game.NewNPC(100, game.Location{X: 3090, Y: 3524, Z: 0})
	// A nil-player event runs no hooks.
	ev := &PluginItemOnNpcEvent{
		Target:      npc,
		NpcID:       100,
		TargetIndex: 300,
		Item:        game.NewItem(995, 1),
		ItemID:      995,
		Slot:        0,
	}
	if h.EmitItemOnNpc(ev) || ran {
		t.Fatalf("a nil-player event must run no hooks: handled=%v ran=%v", ev.Handled, ran)
	}
	// A nil-target event runs no hooks.
	ev.Player = testObjectPlayer()
	ev.Target = nil
	if h.EmitItemOnNpc(ev) || ran {
		t.Fatalf("a nil-target event must run no hooks: handled=%v ran=%v", ev.Handled, ran)
	}
	// An empty inventory item (id -1) is the Go form of TS's
	// !event.item guard: no hooks run.
	ev.Target = npc
	ev.Item = game.NewItem(-1, 0)
	if h.EmitItemOnNpc(ev) || ran {
		t.Fatalf("an empty-item event must run no hooks: handled=%v ran=%v", ev.Handled, ran)
	}
}

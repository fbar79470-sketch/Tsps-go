package plugins

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Item-on-ground-item family tests: the registration method and
// emit in itemongrounditem.go, grounded in PluginManager.ts
// (emitItemOnGroundItem 1946-1961, onItemOnGroundItem 4186-4198)
// and PluginTypes.ts (PluginItemOnGroundItemEvent 813-820,
// overload 1207). Fixtures only.

func TestEmitItemOnGroundItemPlain(t *testing.T) {
	h, _ := newTestHub()
	api := newApi(h, "P")
	var order []string
	api.OnItemOnGroundItem(func(ev *PluginItemOnGroundItemEvent) {
		order = append(order, "main-1")
	}, nil)
	api.OnItemOnGroundItem(func(ev *PluginItemOnGroundItemEvent) {
		order = append(order, "main-2")
		ev.Handled = true
	}, nil)
	// A plain handler after a claim is skipped by the wrapper.
	api.OnItemOnGroundItem(func(ev *PluginItemOnGroundItemEvent) {
		order = append(order, "main-3")
	}, nil)
	ev := &PluginItemOnGroundItemEvent{
		Player:          testObjectPlayer(),
		InventoryItem:   game.NewItem(590, 1),
		InventoryItemID: 590,
		GroundItemID:    1511,
		Location:        game.Location{X: 3090, Y: 3524, Z: 0},
	}
	if !h.EmitItemOnGroundItem(ev) {
		t.Fatal("a claiming plain hook must make the emit return true")
	}
	if len(order) != 2 || order[0] != "main-1" || order[1] != "main-2" {
		t.Fatalf("order = %v, want [main-1 main-2]", order)
	}
	if ev.Location != (game.Location{X: 3090, Y: 3524, Z: 0}) {
		t.Fatalf("location = %+v, want the ground tile", ev.Location)
	}
	// Unhandled uses fall through silently: no claim, no error.
	h2, _ := newTestHub()
	api2 := newApi(h2, "P")
	ran := false
	api2.OnItemOnGroundItem(func(ev *PluginItemOnGroundItemEvent) { ran = true }, nil)
	ev2 := &PluginItemOnGroundItemEvent{
		Player:          testObjectPlayer(),
		InventoryItem:   game.NewItem(590, 1),
		InventoryItemID: 590,
		GroundItemID:    1511,
	}
	if h2.EmitItemOnGroundItem(ev2) || !ran {
		t.Fatalf("unhandled emit must return false after running hooks: handled=%v ran=%v", ev2.Handled, ran)
	}
	// Nil guards: a nil hub, a nil event, and a nil handler run nothing.
	var nilHub *Hub
	if nilHub.EmitItemOnGroundItem(ev2) {
		t.Fatal("nil Hub emit must return false")
	}
	if h.EmitItemOnGroundItem(nil) {
		t.Fatal("nil event emit must return false")
	}
	api.OnItemOnGroundItem(nil, nil)
}

func TestOnItemOnGroundItemNotedFilter(t *testing.T) {
	h, _ := newTestHub()
	h.SetItemResolver(func(id int) (string, bool) {
		// 1512 is the noted logs; 1511 is unnoted.
		switch id {
		case 590:
			return "Tinderbox", false
		case 1512:
			return "Logs", true
		default:
			return "Logs", false
		}
	})
	api := newApi(h, "P")
	ran := false
	noted := false
	api.OnItemOnGroundItem(func(ev *PluginItemOnGroundItemEvent) {
		ran = true
		ev.Handled = true
	}, &ItemUseFilter{Noted: &noted})
	ev := &PluginItemOnGroundItemEvent{
		Player:          testObjectPlayer(),
		InventoryItem:   game.NewItem(590, 1),
		InventoryItemID: 590,
		GroundItemID:    1511,
	}
	if !h.EmitItemOnGroundItem(ev) || !ran {
		t.Fatalf("unnoted pair must match the noted:false filter: handled=%v ran=%v", ev.Handled, ran)
	}
	// A noted ground item fails the same filter (TS checks both ids).
	ran = false
	ev.GroundItemID = 1512
	ev.Handled = false
	if h.EmitItemOnGroundItem(ev) || ran {
		t.Fatalf("noted ground item must skip the noted:false filter: handled=%v ran=%v", ev.Handled, ran)
	}
}

func TestEmitItemOnGroundItemNilPlayerGuard(t *testing.T) {
	h, _ := newTestHub()
	api := newApi(h, "P")
	ran := false
	api.OnItemOnGroundItem(func(ev *PluginItemOnGroundItemEvent) { ran = true }, nil)
	ev := &PluginItemOnGroundItemEvent{
		InventoryItem:   game.NewItem(590, 1),
		InventoryItemID: 590,
		GroundItemID:    1511,
	}
	if h.EmitItemOnGroundItem(ev) || ran {
		t.Fatalf("a nil-player event must run no hooks: handled=%v ran=%v", ev.Handled, ran)
	}
	// An empty inventory item (id -1) is the Go form of TS's
	// !event.inventoryItem guard: no hooks run.
	ev.Player = testObjectPlayer()
	ev.InventoryItem = game.NewItem(-1, 0)
	if h.EmitItemOnGroundItem(ev) || ran {
		t.Fatalf("an empty-inventory-item event must run no hooks: handled=%v ran=%v", ev.Handled, ran)
	}
}

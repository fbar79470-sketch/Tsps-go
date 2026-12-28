package main

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

// TestObjectHooksItemOnGroundItemTranslates pins the
// listener-to-hub event translation for the onItemOnGroundItem
// family (phase 53): every field reaches the hook, the hook's
// claim copies back, and a nil hub yields the zero (no-hooks)
// hook set.
func TestObjectHooksItemOnGroundItemTranslates(t *testing.T) {
	var got *plugins.PluginItemOnGroundItemEvent
	hub := plugins.NewHub([]plugins.Plugin{{
		Name: "ItemOnGroundItemProbe",
		Register: func(api *plugins.Api) {
			api.OnItemOnGroundItem(func(ev *plugins.PluginItemOnGroundItemEvent) {
				got = ev
				ev.Handled = true
			}, nil)
		},
	}}, plugins.HubOptions{Logger: discardLogger()})
	hub.Load()

	hooks := ObjectHooks(hub)
	if hooks.EmitItemOnGroundItem == nil {
		t.Fatal("ObjectHooks must install EmitItemOnGroundItem")
	}
	p := game.NewPlayer("testplayer", game.Location{X: 3000, Y: 3000})
	ev := &listeners.ItemOnGroundItemEvent{
		Player:          p,
		InventoryItem:   game.NewItem(590, 1),
		InventoryItemID: 590,
		GroundItemID:    1511,
		Location:        game.Location{X: 3090, Y: 3524, Z: 0},
	}
	if !hooks.EmitItemOnGroundItem(ev) {
		t.Fatal("emit returned unhandled")
	}
	if !ev.Handled {
		t.Fatal("Handled did not copy back to the listener event")
	}
	if got == nil {
		t.Fatal("hook never ran")
	}
	if got.Player != p || got.InventoryItemID != 590 || got.GroundItemID != 1511 ||
		got.Location != (game.Location{X: 3090, Y: 3524, Z: 0}) {
		t.Fatalf("translated event = %+v, want all fields copied", got)
	}
	if got.InventoryItem.ID() != 590 || got.InventoryItem.Amount() != 1 {
		t.Fatalf("translated item = %v, want 590x1", got.InventoryItem)
	}

	// A nil hub yields the zero value: no emit is installed.
	if ObjectHooks(nil).EmitItemOnGroundItem != nil {
		t.Fatal("nil hub installed an item-on-ground-item seam")
	}
}

// TestObjectManagerFiremakingAdditions pins the phase-53
// ObjectManagerAPI additions on the registry adapter:
// MapObjectsAt reads the region-syncing tile lookup,
// ExistsObject is the get()+identity check, and Definition
// resolves through the installed resolver (nil without one).
func TestObjectManagerFiremakingAdditions(t *testing.T) {
	registry := game.NewObjectRegistry()
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	obj := game.NewGameObject(100, loc, 10, 0, nil)
	// playerUpdate=true: the spawn performs, so the object
	// enters the tile map (MapObjects.add) as well as the
	// world indexes — a playerUpdate=false registration
	// leaves the tile map untouched.
	registry.Register(obj, true)

	mgr := NewObjectManager(registry)
	if mgr == nil {
		t.Fatal("NewObjectManager must not return nil for a live registry")
	}
	// ObjectsAt sees the runtime registration; MapObjectsAt
	// reads the tile map, which the live spawn entered
	// (MapObjects.getObjectsAt after the region sync).
	if at := mgr.ObjectsAt(loc); len(at) != 1 || at[0] != plugins.GameObject(obj) {
		t.Fatalf("ObjectsAt = %v, want the registered object", at)
	}
	if at := mgr.MapObjectsAt(loc); len(at) != 1 || at[0] != plugins.GameObject(obj) {
		t.Fatalf("MapObjectsAt = %v, want the spawned object", at)
	}
	if len(mgr.MapObjectsAt(game.Location{X: 3201, Y: 3200, Z: 0})) != 0 {
		t.Fatal("MapObjectsAt on an empty tile must return nothing")
	}
	if !mgr.ExistsObject(obj) {
		t.Fatal("ExistsObject must report a registered object")
	}
	other := game.NewGameObject(100, loc, 10, 0, nil)
	if mgr.ExistsObject(other) {
		t.Fatal("ExistsObject must not report a different instance")
	}
	if mgr.ExistsObject(nil) {
		t.Fatal("ExistsObject must not report a nil object")
	}
	// Get(id, loc) + identity serves the still-standing check
	// too: the registered instance reads back under its id.
	if got := mgr.Get(100, loc); got != plugins.GameObject(obj) {
		t.Fatalf("Get = %v, want the registered object", got)
	}
	// No resolver installed: Definition returns nil.
	if mgr.Definition(100, nil) != nil {
		t.Fatal("Definition without a resolver must return nil")
	}

	// With a resolver, Definition answers through it.
	defs := NewObjectManagerWithDefinitions(registry, func(id int, player *game.Player) plugins.ObjectDefinition {
		if id == 100 {
			return stubObjectDef{id: 100, name: "Oak tree"}
		}
		return nil
	})
	def := defs.Definition(100, nil)
	if def == nil || def.Name() != "Oak tree" {
		t.Fatalf("Definition = %v, want the Oak tree def", def)
	}
	if defs.Definition(999, nil) != nil {
		t.Fatal("Definition for an unknown id must return nil")
	}
	if NewObjectManager(nil) != nil || NewObjectManagerWithDefinitions(nil, nil) != nil {
		t.Fatal("a nil registry must yield a nil manager")
	}
}

// stubObjectDef is a minimal plugins.ObjectDefinition for the
// adapter tests.
type stubObjectDef struct {
	id   int
	name string
}

func (d stubObjectDef) ID() int                   { return d.id }
func (d stubObjectDef) Name() string              { return d.name }
func (d stubObjectDef) SizeX() int                { return 1 }
func (d stubObjectDef) SizeY() int                { return 1 }
func (d stubObjectDef) BlockingMask() int         { return 0 }
func (d stubObjectDef) Interactions() []string    { return nil }
func (d stubObjectDef) IsClippedDecoration() bool { return false }

func TestObjectHooksItemOnItemTranslates(t *testing.T) {
	var got *plugins.PluginItemOnItemEvent
	hub := plugins.NewHub([]plugins.Plugin{{
		Name: "ItemOnItemProbe",
		Register: func(api *plugins.Api) {
			api.OnItemOnItem(func(ev *plugins.PluginItemOnItemEvent) {
				got = ev
				ev.Handled = true
			}, nil)
		},
	}}, plugins.HubOptions{Logger: discardLogger()})
	hub.Load()

	hooks := ObjectHooks(hub)
	if hooks.EmitItemOnItem == nil {
		t.Fatal("ObjectHooks must install EmitItemOnItem")
	}
	p := game.NewPlayer("testplayer", game.Location{X: 3000, Y: 3000})
	ev := &listeners.ItemOnItemEvent{
		Player:           p,
		UsedItem:         game.NewItem(23962, 5),
		UsedItemID:       23962,
		UsedItemSlot:     0,
		UsedWithItem:     game.NewItem(23673, 1),
		UsedWithItemID:   23673,
		UsedWithItemSlot: 1,
	}
	if !hooks.EmitItemOnItem(ev) {
		t.Fatal("emit returned unhandled")
	}
	if !ev.Handled {
		t.Fatal("Handled did not copy back to the listener event")
	}
	if got == nil {
		t.Fatal("hook never ran")
	}
	if got.Player != p || got.UsedItemID != 23962 || got.UsedItemSlot != 0 ||
		got.UsedWithItemID != 23673 || got.UsedWithItemSlot != 1 {
		t.Fatalf("translated event = %+v, want all fields copied", got)
	}
	if got.UsedItem.ID() != 23962 || got.UsedItem.Amount() != 5 ||
		got.UsedWithItem.ID() != 23673 || got.UsedWithItem.Amount() != 1 {
		t.Fatalf("translated items = %v / %v, want 23962x5 / 23673x1", got.UsedItem, got.UsedWithItem)
	}

	// A nil hub yields the zero value: no emit is installed.
	if ObjectHooks(nil).EmitItemOnItem != nil {
		t.Fatal("nil hub installed an item-on-item seam")
	}
}

// stubNpcDef is a minimal listeners.NpcDefinition for the
// adapter tests.
type stubNpcDef struct {
	id   int
	name string
}

func (d stubNpcDef) ID() int            { return d.id }
func (d stubNpcDef) Name() string       { return d.name }
func (d stubNpcDef) Actions() []string  { return []string{"Talk-to"} }
func (d stubNpcDef) Size() int          { return 1 }
func (d stubNpcDef) IsAttackable() bool { return false }

// TestObjectHooksItemOnNpcTranslates pins the
// listener-to-hub event translation for the onItemOnNpc family
// (phase 54): every field reaches the hook, the definition
// name resolves (and stays empty when the definition is nil),
// the hook's claim copies back, and a nil hub yields the zero
// (no-hooks) hook set.
func TestObjectHooksItemOnNpcTranslates(t *testing.T) {
	var got *plugins.PluginItemOnNpcEvent
	hub := plugins.NewHub([]plugins.Plugin{{
		Name: "ItemOnNpcProbe",
		Register: func(api *plugins.Api) {
			api.OnItemOnNpc(func(ev *plugins.PluginItemOnNpcEvent) {
				got = ev
				ev.Handled = true
			}, nil)
		},
	}}, plugins.HubOptions{Logger: discardLogger()})
	hub.Load()

	hooks := ObjectHooks(hub)
	if hooks.EmitItemOnNpc == nil {
		t.Fatal("ObjectHooks must install EmitItemOnNpc")
	}
	p := game.NewPlayer("testplayer", game.Location{X: 3000, Y: 3000})
	npc := game.NewNPC(100, game.Location{X: 3001, Y: 3000, Z: 0})
	ev := &listeners.ItemOnNpcEvent{
		Player:      p,
		Target:      npc,
		Definition:  stubNpcDef{id: 100, name: "Bob"},
		NpcID:       100,
		TargetIndex: 300,
		Item:        game.NewItem(995, 1),
		ItemID:      995,
		Slot:        0,
		InterfaceID: 3214,
	}
	if !hooks.EmitItemOnNpc(ev) {
		t.Fatal("emit returned unhandled")
	}
	if !ev.Handled {
		t.Fatal("Handled did not copy back to the listener event")
	}
	if got == nil {
		t.Fatal("hook never ran")
	}
	if got.Player != p || got.Target != npc || got.DefinitionName != "Bob" ||
		got.NpcID != 100 || got.TargetIndex != 300 || got.ItemID != 995 ||
		got.Slot != 0 || got.InterfaceID != 3214 {
		t.Fatalf("translated event = %+v, want all fields copied", got)
	}
	if got.Item.ID() != 995 || got.Item.Amount() != 1 {
		t.Fatalf("translated item = %v, want 995x1", got.Item)
	}

	// A nil definition leaves the name empty and no name
	// hook matches — but the emit still runs.
	got = nil
	ev2 := &listeners.ItemOnNpcEvent{
		Player:      p,
		Target:      npc,
		Definition:  nil,
		NpcID:       100,
		TargetIndex: 300,
		Item:        game.NewItem(995, 1),
		ItemID:      995,
		Slot:        0,
		InterfaceID: 3214,
	}
	if !hooks.EmitItemOnNpc(ev2) {
		t.Fatal("nil-definition emit returned unhandled")
	}
	if got == nil || got.DefinitionName != "" {
		t.Fatalf("nil-definition event = %+v, want an empty name", got)
	}

	// A nil hub yields the zero value: no emit is installed.
	if ObjectHooks(nil).EmitItemOnNpc != nil {
		t.Fatal("nil hub installed an item-on-npc seam")
	}
}

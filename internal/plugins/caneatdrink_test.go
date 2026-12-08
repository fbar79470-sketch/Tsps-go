package plugins

import (
	"testing"
)

// Eat/drink gate family tests: the registration methods and
// emits in caneatdrink.go, grounded in
// PluginManager.emitCanEat (PluginManager.ts:1404-1416) and
// emitCanDrink (1442-1454) and PluginTypes.ts
// (PluginCanEatEvent 398-402, PluginCanDrinkEvent 411-415).
// Fixtures only.

func TestEmitCanEatFirstAnswerGate(t *testing.T) {
	h, _ := newTestHub()
	api := newApi(h, "P")
	secondRan := false
	api.OnCanEat(func(ev *CanEatEvent) { ev.Allow = BoolPtr(false) })
	api.OnCanEat(func(ev *CanEatEvent) { secondRan = true })
	player := testObjectPlayer()
	if got := h.EmitCanEat(player, 385); got == nil || *got {
		t.Fatalf("deny answer = %v, want false", got)
	}
	if secondRan {
		t.Fatal("a hook after a deny ran, want first-answer short-circuit")
	}
	// An allow also short-circuits (first-answer, not veto).
	h2, _ := newTestHub()
	api2 := newApi(h2, "Allow")
	secondRan2 := false
	api2.OnCanEat(func(ev *CanEatEvent) { ev.Allow = BoolPtr(true) })
	api2.OnCanEat(func(ev *CanEatEvent) { secondRan2 = true })
	if got := h2.EmitCanEat(player, 385); got == nil || !*got {
		t.Fatalf("allow answer = %v, want true", got)
	}
	if secondRan2 {
		t.Fatal("a hook after an allow ran, want first-answer short-circuit")
	}
	// Silence is undecided, and the item id reads through.
	h3, _ := newTestHub()
	seenItem := 0
	newApi(h3, "Silent").OnCanEat(func(ev *CanEatEvent) { seenItem = ev.ItemID })
	if got := h3.EmitCanEat(player, 3144); got != nil {
		t.Fatalf("silent answer = %v, want nil", got)
	}
	if seenItem != 3144 {
		t.Fatalf("seen item = %d, want 3144", seenItem)
	}
	var nilHub *Hub
	if nilHub.EmitCanEat(player, 385) != nil {
		t.Fatal("nil Hub emit must return nil")
	}
	api.OnCanEat(nil)
}

func TestEmitCanDrinkFirstAnswerGate(t *testing.T) {
	h, _ := newTestHub()
	api := newApi(h, "P")
	secondRan := false
	api.OnCanDrink(func(ev *CanDrinkEvent) { ev.Allow = BoolPtr(false) })
	api.OnCanDrink(func(ev *CanDrinkEvent) { secondRan = true })
	player := testObjectPlayer()
	if got := h.EmitCanDrink(player, 12695); got == nil || *got {
		t.Fatalf("deny answer = %v, want false", got)
	}
	if secondRan {
		t.Fatal("a hook after a deny ran, want first-answer short-circuit")
	}
	// The Api form reaches the same gate.
	if got := api.EmitCanDrink(player, 12695); got == nil || *got {
		t.Fatalf("Api deny answer = %v, want false", got)
	}
	// Eat and drink are separate families.
	if got := h.EmitCanEat(player, 12695); got != nil {
		t.Fatalf("canEat answer after canDrink deny = %v, want nil", got)
	}
	// An event without a player never reaches the handler.
	ran := false
	newApi(h, "Guard").OnCanDrink(func(ev *CanDrinkEvent) { ran = true })
	h.EmitCanDrink(nil, 12695)
	if ran {
		t.Fatal("a nil-player event reached the handler")
	}
	var nilHub *Hub
	if nilHub.EmitCanDrink(player, 12695) != nil {
		t.Fatal("nil Hub emit must return nil")
	}
	api.OnCanDrink(nil)
}

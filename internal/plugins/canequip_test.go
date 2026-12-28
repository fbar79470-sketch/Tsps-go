package plugins

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Equip-gate family tests: the registration methods and emits in
// canequip.go, grounded in PluginManager.emitCanEquip
// (PluginManager.ts:1627-1637) and emitCanUnequip (1706-1715)
// and PluginTypes.ts (PluginCanEquipEvent 522-527,
// PluginCanUnequipEvent 529-534). Fixtures only.

func TestEmitCanEquipFirstAnswerGate(t *testing.T) {
	h, _ := newTestHub()
	api := newApi(h, "P")
	secondRan := false
	api.OnCanEquip(func(ev *CanEquipEvent) { ev.Allow = BoolPtr(false) })
	api.OnCanEquip(func(ev *CanEquipEvent) { secondRan = true })
	player := testObjectPlayer()
	if got := h.EmitCanEquip(player, game.WeaponSlot, game.NewItem(995, 1)); got == nil || *got {
		t.Fatalf("deny answer = %v, want false", got)
	}
	if secondRan {
		t.Fatal("a hook after a deny ran, want first-answer short-circuit")
	}
	// An allow also short-circuits (first-answer, not veto).
	h2, _ := newTestHub()
	api2 := newApi(h2, "Allow")
	secondRan2 := false
	api2.OnCanEquip(func(ev *CanEquipEvent) { ev.Allow = BoolPtr(true) })
	api2.OnCanEquip(func(ev *CanEquipEvent) { secondRan2 = true })
	if got := h2.EmitCanEquip(player, game.WeaponSlot, game.NewItem(995, 1)); got == nil || !*got {
		t.Fatalf("allow answer = %v, want true", got)
	}
	if secondRan2 {
		t.Fatal("a hook after an allow ran, want first-answer short-circuit")
	}
	// Silence is undecided.
	h3, _ := newTestHub()
	newApi(h3, "Silent").OnCanEquip(func(ev *CanEquipEvent) {})
	if got := h3.EmitCanEquip(player, game.WeaponSlot, game.NewItem(995, 1)); got != nil {
		t.Fatalf("silent answer = %v, want nil", got)
	}
	var nilHub *Hub
	if nilHub.EmitCanEquip(player, game.WeaponSlot, game.NewItem(995, 1)) != nil {
		t.Fatal("nil Hub emit must return nil")
	}
}

func TestEmitCanUnequipFirstAnswerGate(t *testing.T) {
	h, _ := newTestHub()
	api := newApi(h, "P")
	secondRan := false
	api.OnCanUnequip(func(ev *CanUnequipEvent) { ev.Allow = BoolPtr(false) })
	api.OnCanUnequip(func(ev *CanUnequipEvent) { secondRan = true })
	player := testObjectPlayer()
	if got := h.EmitCanUnequip(player, game.WeaponSlot, game.NewItem(995, 1)); got == nil || *got {
		t.Fatalf("deny answer = %v, want false", got)
	}
	if secondRan {
		t.Fatal("a hook after a deny ran, want first-answer short-circuit")
	}
	// The gate reads the slot and item through.
	h2, _ := newTestHub()
	var seenSlot, seenItem int
	newApi(h2, "Watch").OnCanUnequip(func(ev *CanUnequipEvent) {
		seenSlot, seenItem = ev.Slot, ev.Item.ID()
	})
	h2.EmitCanUnequip(player, game.ShieldSlot, game.NewItem(1234, 1))
	if seenSlot != game.ShieldSlot || seenItem != 1234 {
		t.Fatalf("seen slot/item = %d/%d, want %d/1234", seenSlot, seenItem, game.ShieldSlot)
	}
	var nilHub *Hub
	if nilHub.EmitCanUnequip(player, game.WeaponSlot, game.NewItem(995, 1)) != nil {
		t.Fatal("nil Hub emit must return nil")
	}
	api.OnCanEquip(nil)
	api.OnCanUnequip(nil)
}

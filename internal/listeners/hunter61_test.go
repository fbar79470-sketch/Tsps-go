package listeners

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

// Phase 61 hub-family listener tests: the onCanEquip /
// onCanUnequip gate seams in equip.go, the onItemOnPlayer
// route in useitem.go, and the onNpcRoute seam in npc.go
// (EquipPacketListener.ts:164-167, 244-247;
// UseItemPacketListener.ts:131-155;
// NPCOptionPacketListener.ts:67-77). Fixtures only.

func TestCanEquipGateDeniesEquip(t *testing.T) {
	oldEquip, oldUnequip := CanEquipGate, CanUnequipGate
	t.Cleanup(func() { CanEquipGate, CanUnequipGate = oldEquip, oldUnequip })
	p := testPlayer()
	p.SetItemDefinitions(fixtureDefs())
	setInv(p, 0, itemBronzeSword, 1)
	CanEquipGate = func(pl *game.Player, slot int, item game.Item) *bool {
		denied := false
		return &denied
	}
	if equip(p, itemBronzeSword, 0, game.InventoryInterfaceID) {
		t.Fatal("equip succeeded under a denying can-equip gate, want refusal")
	}
	if got := p.Equipment().ItemAt(game.WeaponSlot); got.ID() != -1 {
		t.Fatalf("weapon slot = %+v, want empty after refused equip", got)
	}
	if got := p.Inventory().ItemAt(0); got.ID() != itemBronzeSword {
		t.Fatalf("inventory slot 0 = %+v, want the sword still there", got)
	}
	// An allowing gate lets the same equip through.
	allowed := true
	CanEquipGate = func(pl *game.Player, slot int, item game.Item) *bool { return &allowed }
	if !equip(p, itemBronzeSword, 0, game.InventoryInterfaceID) {
		t.Fatal("equip refused under an allowing can-equip gate, want success")
	}
	// A nil gate (no hooks) proceeds, the no-hooks default.
	CanEquipGate = nil
	setInv(p, 1, itemIronSword, 1)
	if !equip(p, itemIronSword, 1, game.InventoryInterfaceID) {
		t.Fatal("equip refused with no gate installed, want success")
	}
}

func TestCanUnequipGateDeniesUnequip(t *testing.T) {
	oldEquip, oldUnequip := CanEquipGate, CanUnequipGate
	t.Cleanup(func() { CanEquipGate, CanUnequipGate = oldEquip, oldUnequip })
	p := testPlayer()
	p.SetItemDefinitions(fixtureDefs())
	setEq(p, game.WeaponSlot, itemBronzeSword, 1)
	denied := false
	CanUnequipGate = func(pl *game.Player, slot int, item game.Item) *bool { return &denied }
	if unequip(p, game.WeaponSlot) {
		t.Fatal("unequip succeeded under a denying can-unequip gate, want refusal")
	}
	if got := p.Equipment().ItemAt(game.WeaponSlot); got.ID() != itemBronzeSword {
		t.Fatalf("weapon slot = %+v, want the sword still worn", got)
	}
	allowed := true
	CanUnequipGate = func(pl *game.Player, slot int, item game.Item) *bool { return &allowed }
	if !unequip(p, game.WeaponSlot) {
		t.Fatal("unequip refused under an allowing can-unequip gate, want success")
	}
}

func TestItemOnPlayerRoutesAndEmits(t *testing.T) {
	p := testPlayer()
	target := testPlayer()
	target.SetLocation(game.Location{X: 3090, Y: 3524, Z: 0})
	target.SetRegistered(true)
	setInv(p, 0, itemPlain, 1)
	lookup := &fakePlayerLookup{players: map[int]*game.Player{7: target}}
	fired := false
	var seen *ItemOnPlayerEvent
	deps := Deps{
		Players: lookup,
		ObjectHooks: ObjectHooks{EmitItemOnPlayer: func(ev *ItemOnPlayerEvent) bool {
			fired = true
			seen = ev
			ev.Handled = true
			return true
		}},
	}
	msg := protocol.ItemOnPlayer{TargetIndex: 7, ItemID: itemPlain, Slot: 0, WidgetID: 3214}
	if !itemOnPlayer(p, msg.TargetIndex, msg.ItemID, msg.Slot, int(msg.WidgetID), deps) {
		t.Fatal("itemOnPlayer refused a verified use, want the walk to start")
	}
	// The target stands on the adjacent tile, so WalkToEntity
	// resolves at once (MovementQueue.ts:1535-1539): the
	// arrival closure — and the emit — already ran.
	if !fired {
		t.Fatal("onItemOnPlayer never fired on arrival, want the emit")
	}
	if seen == nil || seen.Target != target || seen.ItemID != itemPlain || seen.Slot != 0 {
		t.Fatalf("event = %+v, want target/itemPlain/0", seen)
	}
}

func TestItemOnPlayerDropViaHandle(t *testing.T) {
	// Item-on-player with no player lookup wired drops with
	// ReasonUseItem (see useitem.go), queuing no movement.
	// Payload: ShortAddLE + ShortAddLE + ShortAdd + Int + ByteAdd.
	p := testPlayer()
	got := Handle(p, game.TurnPacket{Opcode: protocol.NativeOpPlayerU, Payload: zeros(11)}, 1, Deps{})
	if got.Reason != ReasonUseItem {
		t.Fatalf("item-on-player = %+v, want ReasonUseItem", got)
	}
	if p.MovementQueue().WalkToPending() {
		t.Fatal("item-on-player must not queue a walk-to")
	}
	// Nil player: the pure drop, no dereference.
	got = Handle(nil, game.TurnPacket{Opcode: protocol.NativeOpPlayerU, Payload: zeros(11)}, 1, Deps{})
	if got.Reason != ReasonNoPlayer {
		t.Fatalf("item-on-player nil player = %+v, want ReasonNoPlayer", got)
	}
}

func TestNpcRouteHookRaisesRange(t *testing.T) {
	npc := game.NewNPC(100, game.Location{X: 3095, Y: 3524, Z: 0})
	npc.Hitpoints = 10
	def := talkToDef()
	lookup := &fakeNpcLookup{find: func(index int) *game.NPC { return npc }}
	defs := &fakeNpcDefs{defs: map[int]*fakeNpcDef{100: def}}
	var seenRange int
	hooks := NpcHooks{EmitNpcRoute: func(req *NpcRouteRequest) {
		seenRange = req.Range
		req.Range = 9
	}}
	deps := Deps{NPCs: lookup, NpcDefs: defs, NpcHooks: hooks}
	p := testPlayer()
	// The player stands 6 tiles from the NPC: out of the
	// default range 1, inside the hook-raised range 9.
	p.SetLocation(game.Location{X: 3089, Y: 3524, Z: 0})
	msg := protocol.NpcOption{Index: 3, ClickType: 1}
	if got := npcAction(p, msg, 1, deps); got != npcStarted {
		t.Fatalf("npcAction = %v, want npcStarted", got)
	}
	if seenRange != 1 {
		t.Fatalf("route hook saw Range = %d, want 1 (the default before hooks)", seenRange)
	}
	if !p.MovementQueue().WalkToPending() {
		t.Fatal("npcAction queued no walk-to under a raised route range, want a walk")
	}
}

package listeners

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Drop-policy listener tests (phase 78, seam S3): the
// onItemDropPolicy emit site, the handled exits, and
// dropToGround=false, grounded in
// DropItemPacketListener.ts:76-120. Fixtures: testPlayer /
// fixtureDefs / setInv / newManagerStore from
// implemented_test.go.

func TestDropPolicyHandledKeepsItem(t *testing.T) {
	p := testPlayer()
	p.SetItemDefinitions(fixtureDefs())
	setInv(p, 5, itemPlain, 3)
	store := newManagerStore()
	discarded := 0
	seams := dropSeams{
		ground: store,
		policy: func(ev *game.ItemDropPolicyRequest) bool {
			if ev.Player != p || ev.ItemID != itemPlain || ev.Slot != 5 ||
				ev.InterfaceID != game.InventoryInterfaceID || !ev.DropToGround {
				t.Errorf("policy event = %+v, want the drop's facts", ev)
			}
			ev.Handled = true
			return true
		},
		discarded: func(*game.ItemDiscardedEvent) { discarded++ },
	}
	if got := dropItemChecked(p, itemPlain, game.InventoryInterfaceID, 5, seams, nil, false); got != dropHandled {
		t.Fatalf("dropItemChecked = %v, want dropHandled", got)
	}
	if got := p.Inventory().ItemAt(5); got.ID() != itemPlain || got.Amount() != 3 {
		t.Errorf("slot = %+v, want the item kept (hook owns the drop)", got)
	}
	if len(store.Items()) != 0 {
		t.Error("ground stack registered despite the claim")
	}
	if discarded != 0 {
		t.Errorf("discarded fired %d times, want 0 (item kept)", discarded)
	}
}

func TestDropPolicyHandledConsumedDiscards(t *testing.T) {
	p := testPlayer()
	p.SetItemDefinitions(fixtureDefs())
	setInv(p, 5, itemPlain, 3)
	var discarded *game.ItemDiscardedEvent
	seams := dropSeams{
		ground: newManagerStore(),
		policy: func(ev *game.ItemDropPolicyRequest) bool {
			// The hook consumes the item itself (the skull
			// prompt's yes path shape).
			p.Inventory().SetItem(5, game.NewItem(-1, 0))
			ev.Handled = true
			return true
		},
		discarded: func(ev *game.ItemDiscardedEvent) { discarded = ev },
	}
	if got := dropItemChecked(p, itemPlain, game.InventoryInterfaceID, 5, seams, nil, false); got != dropHandled {
		t.Fatalf("dropItemChecked = %v, want dropHandled", got)
	}
	if discarded == nil || discarded.Player != p || discarded.Item.ID() != itemPlain || discarded.Item.Amount() != 3 {
		t.Fatalf("discarded = %+v, want the consumed stack", discarded)
	}
}

func TestDropPolicyDropToGroundFalse(t *testing.T) {
	p := testPlayer()
	p.SetItemDefinitions(fixtureDefs())
	setInv(p, 5, itemPlain, 3)
	store := newManagerStore()
	warned := false
	discarded := 0
	seams := dropSeams{
		ground: store,
		policy: func(ev *game.ItemDropPolicyRequest) bool {
			ev.DropToGround = false
			return false
		},
		warn: func(req *game.DropWarningRequest) {
			warned = true
			req.Warned = true
		},
		discarded: func(*game.ItemDiscardedEvent) { discarded++ },
	}
	if got := dropItemChecked(p, itemPlain, game.InventoryInterfaceID, 5, seams, nil, false); got != dropDone {
		t.Fatalf("dropItemChecked = %v, want dropDone", got)
	}
	if len(store.Items()) != 0 {
		t.Error("item landed on the ground despite dropToGround=false")
	}
	if got := p.Inventory().ItemAt(5); got.ID() != -1 {
		t.Errorf("slot = %+v, want cleared", got)
	}
	if warned {
		t.Error("drop warning ran despite dropToGround=false")
	}
	if discarded != 1 {
		t.Errorf("discarded fired %d times, want 1", discarded)
	}
}

func TestDropPolicySeesUndroppable(t *testing.T) {
	p := testPlayer()
	p.SetItemDefinitions(fixtureDefs())
	setInv(p, 5, itemUndroppable, 1)
	seen := false
	seams := dropSeams{
		ground: newManagerStore(),
		policy: func(ev *game.ItemDropPolicyRequest) bool {
			seen = true
			ev.Handled = true
			return true
		},
	}
	if got := dropItemChecked(p, itemUndroppable, game.InventoryInterfaceID, 5, seams, nil, false); got != dropHandled {
		t.Fatalf("dropItemChecked = %v, want dropHandled (policy before droppable check)", got)
	}
	if !seen {
		t.Fatal("policy never saw the undroppable item")
	}
}

func TestDropNormalFiresDiscarded(t *testing.T) {
	p := testPlayer()
	p.SetItemDefinitions(fixtureDefs())
	setInv(p, 5, itemPlain, 3)
	store := newManagerStore()
	discarded := 0
	seams := dropSeams{
		ground:    store,
		discarded: func(*game.ItemDiscardedEvent) { discarded++ },
	}
	if got := dropItemChecked(p, itemPlain, game.InventoryInterfaceID, 5, seams, nil, false); got != dropDone {
		t.Fatalf("dropItemChecked = %v, want dropDone", got)
	}
	if len(store.Items()) != 1 || discarded != 1 {
		t.Fatalf("stacks=%d discarded=%d, want 1/1", len(store.Items()), discarded)
	}
}

package toxicblowpipe

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

// Ground pickup into the pipe (pickupDarts/pickupScales via
// TakeInto.js takeInto): all-or-nothing, meta must be null,
// the can-store and take policies consulted, the taken
// report emitted, the stack deregistered, the pickup sound
// played. The revalidation tail of takeInto (world
// membership, visibility, identity) collapses to the checks
// Go state supports: the ground item still carries the same
// id/amount/meta and the room still fits.

var (
	busyGroundItems = map[*game.ItemOnGround]bool{}
	busyPlayers     = map[*game.Player]bool{}
)

func takeInto(event *plugins.GroundItemPickupEvent, room func() int, store func(amount int) int) bool {
	p := event.Player
	ground := event.GroundItem
	if p == nil || ground == nil {
		return false
	}
	if ground.Meta != nil {
		return false
	}
	amount := ground.Amount
	if amount <= 0 || room() < amount {
		return false
	}
	if busyGroundItems[ground] || busyPlayers[p] {
		event.Handled = true
		return false
	}
	itemID := ground.ItemID
	busyGroundItems[ground] = true
	busyPlayers[p] = true
	event.Handled = true
	defer func() {
		delete(busyGroundItems, ground)
		delete(busyPlayers, p)
	}()
	if emit != nil {
		permission := map[string]any{"player": p, "groundItem": ground, "allow": true}
		emit("ground-item:can-store", permission)
		if permission["allow"] != true {
			return false
		}
		request := &listeners.GroundItemsTakeEvent{
			Player: p, GroundItem: ground, Source: "pickup",
			ItemID: itemID, Amount: amount, Discard: 0, Allow: true,
		}
		emit("ground-items:take", request)
		if !request.Allow || request.Error != nil || request.Amount != amount || request.Discard != 0 {
			return false
		}
	}
	if ground.ItemID != itemID || ground.Amount != amount || ground.Meta != nil || room() < amount {
		return false
	}
	if store(amount) != amount {
		return false
	}
	if deregisterGroundItem != nil {
		deregisterGroundItem(ground)
	} else {
		ground.PendingRemoval = true
	}
	if emit != nil {
		emit("ground-items:taken", &listeners.GroundItemsTakenEvent{
			Player: p, GroundItem: ground, Source: "pickup",
			ItemID: itemID, Amount: amount, Discarded: 0,
		})
	}
	game.SendSound(p, game.SoundPickUpItem)
	return true
}

// usesScales is the plugin usesScales (scale-user name
// regex, noted excluded). Go item names come from the
// player's definition source; an unknown name reads "".
func usesScales(p *game.Player, item game.Item) bool {
	if item.ID() < 0 {
		return false
	}
	if pair, ok := pipeByItem[item.ID()]; ok {
		return pair.kind.scales
	}
	return scaleUserNames.MatchString(p.ItemName(item.ID()))
}

func pickupIntoBlowpipe(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.GroundItemID == scalesItem {
		pickupScales(event)
	} else if isDart(event.GroundItemID) {
		pickupDarts(event, event.GroundItemID)
	}
}

// pickupDarts: picked-up darts go into a carried pipe
// already loaded with that dart, worn first, while the
// ammo-picking setting (varbit 5697) is on.
func pickupDarts(event *plugins.GroundItemPickupEvent, dartID int) {
	p := event.Player
	reader, _ := p.Session.(game.VarbitReader)
	if reader == nil || reader.GetVarbit(ammoVarbit) != 1 {
		return
	}
	// Locate the pipe: worn first, then inventory slots.
	worn := false
	slot := -1
	if item, ok := equippedPipe(p); ok && readState(item).DartID == dartID {
		worn = true
	} else {
		for i, held := range p.Inventory().Items() {
			if held.IsValid() && isPipe(held.ID()) && readState(held).DartID == dartID {
				slot = i
				break
			}
		}
		if slot < 0 {
			return
		}
	}
	current := func() (game.Item, bool) {
		if worn {
			item, ok := equippedPipe(p)
			return item, ok && readState(item).DartID == dartID
		}
		item := slotItem(p, slot)
		return item, isPipe(item.ID()) && readState(item).DartID == dartID
	}
	takeInto(event,
		func() int {
			item, ok := current()
			if !ok {
				return 0
			}
			return maxDarts - readState(item).DartAmount
		},
		func(amount int) int {
			item, _ := current()
			updateState(&item, func(st state) state {
				st.DartAmount += amount
				return st
			})
			if worn {
				writeEquipped(p, item)
			} else {
				p.Inventory().SetItem(slot, item)
			}
			refreshState(p, slot, worn)
			return amount
		})
}

// pickupScales: picked-up scales go into an inventory pipe
// when it is the only scale user carried.
func pickupScales(event *plugins.GroundItemPickupEvent) {
	p := event.Player
	inv := p.Inventory()
	slot := -1
	users := 0
	for i, held := range inv.Items() {
		if !held.IsValid() || !usesScales(p, held) {
			continue
		}
		users++
		if pair, ok := pipeByItem[held.ID()]; ok && pair.kind.scales {
			slot = i
		} else {
			slot = -1
		}
	}
	if users != 1 || slot < 0 {
		return
	}
	takeInto(event,
		func() int {
			item := slotItem(p, slot)
			if !isPipe(item.ID()) {
				return 0
			}
			return maxScales - readState(item).Scales
		},
		func(amount int) int {
			item := slotItem(p, slot)
			updateState(&item, func(st state) state {
				st.Scales += amount
				return st
			})
			inv.SetItem(slot, item)
			refreshState(p, slot, false)
			return amount
		})
}

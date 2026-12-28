// Coconut milk: a hammer on a coconut, and a half coconut
// on an empty vial (Coconut.Herblore.js).
package herblore

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// coconutUse handles item-on-item for coconuts
// (Coconut.Herblore.js attachCoconut, :59): one handler
// tries the hammer split, then the milk pour. It claims
// the use when either pair matches.
func (h *herblore) coconutUse(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if h.splitCoconut(event) || h.pourMilk(event) {
		event.Handled = true
	}
}

// splitCoconut handles a hammer on a coconut, either way
// round (Coconut.Herblore.js splitCoconut, :16): the
// clicked coconut splits now, the rest one a tick. It
// returns false when the pair is not hammer + coconut.
func (h *herblore) splitCoconut(event *plugins.PluginItemOnItemEvent) bool {
	player := event.Player
	t := h.tablesOrNil()
	if t == nil {
		return false
	}
	if !((event.UsedItemID == t.HammerID && event.UsedWithItemID == t.CoconutID) ||
		(event.UsedItemID == t.CoconutID && event.UsedWithItemID == t.HammerID)) {
		return false
	}
	if !h.membersWorld() {
		h.message(player, "To use this item please login to a members' world.")
		return true
	}
	h.cancelTasks(player)
	split := func() bool {
		inv := player.Inventory()
		if inv == nil || !inv.Contains(t.HammerID) {
			return false
		}
		slot := -1
		for i, item := range inv.Items() {
			if item.ID() == t.CoconutID {
				slot = i
				break
			}
		}
		if slot < 0 {
			return false
		}
		inv.SetItem(slot, game.NewItem(t.CoconutHalfID, 1))
		// TS refreshes after the swap (Coconut.Herblore.js
		// splitCoconut, :16); without it the client never
		// sees the half until relogin.
		inv.RefreshItems()
		return true
	}
	if split() {
		h.run(player, func(tick int64) bool { return split() })
	}
	return true
}

// pourMilk handles a half coconut on an empty vial, either
// way round (Coconut.Herblore.js pourMilk, :40): coconut
// milk in the vial's slot, a shell in the half's. Both are
// silent (no message, no XP). It returns false when the
// pair is not half coconut + empty vial.
func (h *herblore) pourMilk(event *plugins.PluginItemOnItemEvent) bool {
	player := event.Player
	t := h.tablesOrNil()
	if t == nil {
		return false
	}
	if !((event.UsedItemID == t.CoconutHalfID && event.UsedWithItemID == t.VialEmptyID) ||
		(event.UsedItemID == t.VialEmptyID && event.UsedWithItemID == t.CoconutHalfID)) {
		return false
	}
	inv := player.Inventory()
	if inv == nil {
		return true
	}
	halfSlot := event.UsedWithItemSlot
	vialSlot := event.UsedItemSlot
	if event.UsedItemID == t.CoconutHalfID {
		halfSlot = event.UsedItemSlot
		vialSlot = event.UsedWithItemSlot
	}
	if inv.ForSlot(halfSlot).ID() != t.CoconutHalfID || inv.ForSlot(vialSlot).ID() != t.VialEmptyID {
		return true
	}
	// Go has no restricted item meta, so the preset refusal
	// cannot fire; the slot check above is the live gate.
	inv.SetItem(vialSlot, game.NewItem(t.VialCoconutMilkID, 1))
	inv.SetItem(halfSlot, game.NewItem(t.CoconutShellID, 1))
	// TS refreshes after the swaps (Coconut.Herblore.js
	// pourMilk, :40); without it the client never sees the
	// milk or the shell until relogin.
	inv.RefreshItems()
	return true
}

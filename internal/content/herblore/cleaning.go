// Herb cleaning: "Clean" on a grimy herb (Cleaning.Herblore.js).
package herblore

import (
	"math/rand/v2"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// cleanSounds are the four herb cleaning sounds
// (Cleaning.Herblore.js: CLEAN_SOUNDS); live plays one at
// random each time.
var cleanSounds = []int{3920, 3921, 3922, 3923}

// cleanHerb handles "Clean" on a grimy herb
// (Cleaning.Herblore.js clean, :11): the herb is swapped
// for its clean one in the same slot, with one of four
// cleaning sounds and the spam-filtered message naming the
// grimy herb. There is no delay: several clicks in one tick
// each clean a herb. It returns false when the item is not
// a grimy herb (the use falls through); every other path
// returns true (handled).
func (h *herblore) cleanHerb(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	herb := h.herbFor(event.ItemID)
	if herb == nil {
		return false
	}
	if !h.canUseHerblore(player) {
		return true
	}
	name := player.ItemName(event.ItemID)
	if h.level(player) < herb.Level {
		h.message(player, "You need level "+itoa(herb.Level)+" Herblore to clean the "+name+".")
		return true
	}
	inv := player.Inventory()
	if inv == nil {
		return true
	}
	if inv.ItemAt(event.Slot).ID() != event.ItemID {
		return true
	}
	// Content may clean every herb of the kind in one click
	// ("skills:actions-per-cycle", a league relic's all at
	// once).
	actions := h.actionsPerCycle(player, "clean", nil)
	slots := []int{event.Slot}
	for i, item := range inv.Items() {
		if i != event.Slot && item.ID() == event.ItemID {
			slots = append(slots, i)
		}
	}
	for _, at := range slots[:minInt(actions, len(slots))] {
		inv.SetItem(at, game.NewItem(herb.CleanID, 1))
		h.grantXp(player, herb.XPTenths)
		h.emitProduced(player, herb.CleanID, 1, herb.XPTenths, "clean")
	}
	// TS refreshes the inventory after the swaps
	// (Cleaning.Herblore.js clean, :11); without it the
	// client never sees the clean herb until relogin.
	inv.RefreshItems()
	sound(player, cleanSounds[rand.IntN(len(cleanSounds))])
	h.spam(player, "You clean the "+name+".")
	return true
}

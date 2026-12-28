// Guthix balance: silver dust for Guthix balance potions
// (GuthixBalance.Herblore.js).
package herblore

import (
	"osrs-go-server/internal/plugins"
)

// silverGrindSound is the silver-grind sound
// (GuthixBalance.Herblore.js ids, :11: sound 1133).
const silverGrindSound = 1133

// useOnGrinder handles a silver bar used on the Ectofuntus
// bone grinder (GuthixBalance.Herblore.js grindSilver,
// :24): the bar is ground into silver dust. The
// grinder's own bone round (Grinder.Ectofuntus.js) ignores
// anything that is not a bone, so this only takes silver
// bars. It claims the use when the item is a silver bar on
// a grinder object; other items and objects fall through.
func (h *herblore) useOnGrinder(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	t := h.tablesOrNil()
	if t == nil {
		return
	}
	if event.ItemID != t.SilverBarID || !t.GrinderLocIDs[event.ObjectID] {
		return
	}
	event.Handled = true
	inv := player.Inventory()
	if inv == nil || !inv.Contains(t.SilverBarID) {
		return
	}
	inv.Delete(t.SilverBarID, 1)
	inv.Adds(t.SilverDustID, 1)
	animate(player, t.SilverSeqID)
	sound(player, silverGrindSound)
	h.spam(player, "You grind the silver bar into dust.")
}

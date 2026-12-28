// Secondary grinding: a pestle and mortar on a Herblore
// secondary (Grinding.Herblore.js).
package herblore

import (
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

const (
	// grindAnimation is the grinding animation
	// (Grinding.Herblore.js: GRIND_ANIMATION,
	// "human_herbing_grind").
	grindAnimation = "human_herbing_grind"
	// maxItemAmount is the largest item amount
	// (Grinding.Herblore.js: MAX_ITEM_AMOUNT, 2**31-1).
	maxItemAmount = 2147483647
)

// grindAmount returns how many one grind makes, rolled
// evenly in the row's range; a diaryBonus diary (lava
// scales, the hard Wilderness Diary) gives half as many
// again, rounded down (Grinding.Herblore.js amount,
// :13-26).
func (h *herblore) grindAmount(player *game.Player, grind *GrindRow) int {
	low, high := grind.Amount[0], grind.Amount[1]
	rolled := low
	if high > low {
		rolled = low + rand.IntN(high-low+1)
	}
	if grind.DiaryBonus == "" {
		return rolled
	}
	diary, tier, ok := strings.Cut(grind.DiaryBonus, ":")
	if !ok {
		return rolled
	}
	if h.diaryComplete(player, diary, tier) {
		return rolled * 3 / 2
	}
	return rolled
}

// onlyRestrictedGrind reports whether the inventory holds
// the grindable item only as preset (restricted) copies
// (Grinding.Herblore.js onlyRestricted, :30): grinding
// would turn them into a plain, tradeable product, so it
// is refused, as Mixing does. Go has no restricted item
// meta, so this never fires.
func (h *herblore) onlyRestrictedGrind(player *game.Player, grind *GrindRow) bool {
	if player == nil || grind == nil || player.Inventory() == nil {
		return false
	}
	inv := player.Inventory()
	return inv.GetAmount(grind.ItemID) > 0 && inv.GetAmount(grind.ItemID) <= 0
}

// grindOne grinds requested of the item (Grinding.Herblore.js
// grindOne, :35-60). toolID is the tool that must be held
// (0 for the pestle); withFeedback false skips the
// animation, sound and message (the knife path). It returns
// false when nothing was ground.
func (h *herblore) grindOne(player *game.Player, grind *GrindRow, requested, toolID int, withFeedback bool) bool {
	if player == nil || grind == nil || player.Inventory() == nil {
		return false
	}
	t := h.tablesOrNil()
	if t == nil {
		return false
	}
	inv := player.Inventory()
	// Only unrestricted copies are ground; a preset copy of
	// the same item stays put (Go has no restricted meta, so
	// plainAmount is GetAmount).
	held := inv.GetAmount(grind.ItemID)
	tool := toolID
	if tool == 0 {
		tool = t.PestleID
	}
	if held <= 0 || inv.GetAmount(tool) <= 0 {
		return false
	}
	stack := stackableOf(player, grind.ItemID)
	used := minInt(held, requested)
	var made int
	if grind.Amount[0] == grind.Amount[1] {
		made = used * h.grindAmount(player, grind)
	} else {
		for n := 0; n < used; n++ {
			made += h.grindAmount(player, grind)
		}
	}
	product := game.NewItem(grind.ProductID, made)
	// Room for the product once the ground items leave: each
	// non-stacking item ground frees its slot, a stack frees
	// one only when it is used up; a stacking product with no
	// stack held can take a whole new stack in a freed slot
	// (Grinding.Herblore.js: grindOne).
	freedSlots := used
	if stack {
		freedSlots = 0
		if used == held {
			freedSlots = 1
		}
	}
	var room int
	if stackableOf(player, grind.ProductID) {
		if inv.GetAmount(grind.ProductID) > 0 || freedSlots == 0 {
			room = inv.GetAddableAmount(product)
		} else {
			room = maxItemAmount
		}
	} else {
		room = inv.GetAddableAmount(product) + freedSlots
	}
	if room < made {
		inv.Full()
		return false
	}
	inv.Delete(grind.ItemID, used)
	inv.Adds(grind.ProductID, made)
	if withFeedback {
		animate(player, t.GrindSeqID)
		sound(player, mixSound)
		text := grind.Message
		if used < held && grind.PartialMessage != "" {
			text = grind.PartialMessage
		}
		h.spam(player, strings.Replace(text, "{count}", itoa(made), 1))
	}
	return true
}

// grind handles item-on-item for grinding
// (Grinding.Herblore.js grind, :64): a pestle and
// mortar on a secondary, or a secondary on its alternate
// tool (chocolate + knife). Crystal shards prompt for a
// quantity and crush that many at once; the rest grind at
// once, then two ticks later, then every three ticks until
// none are left or the player does something else. It
// claims the use when a grindable pair is found; other
// pairs fall through to the coconut handler.
func (h *herblore) grind(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	t := h.tablesOrNil()
	if t == nil {
		return
	}
	var found *GrindRow
	alternateTool := 0
	if event.UsedItemID == t.PestleID || event.UsedWithItemID == t.PestleID {
		other := event.UsedItemID
		if event.UsedItemID == t.PestleID {
			other = event.UsedWithItemID
		}
		found = h.grindFor(other)
	} else {
		used := h.grindFor(event.UsedItemID)
		usedWith := h.grindFor(event.UsedWithItemID)
		if used != nil && used.AlternateToolID != 0 && used.AlternateToolID == event.UsedWithItemID {
			found = used
			alternateTool = event.UsedWithItemID
		} else if usedWith != nil && usedWith.AlternateToolID != 0 && usedWith.AlternateToolID == event.UsedItemID {
			found = usedWith
			alternateTool = event.UsedItemID
		}
	}
	if found == nil {
		return
	}
	event.Handled = true
	h.cancelTasks(player)
	if h.onlyRestrictedGrind(player, found) {
		h.message(player, presetRefusal)
		return
	}
	if found.QuantityPrompt != "" {
		held := player.Inventory().GetAmount(found.ItemID)
		player.SetEnteredAmountAction(&game.EnteredAmountAction{
			Execute: func(quantity int) {
				if quantity <= 0 {
					return
				}
				h.grindOne(player, found, minInt(quantity, held), 0, true)
			},
		})
		if player.Session != nil {
			player.Session.SendPacket(protocol.EncodeRunClientScript(108, []protocol.ScriptArg{
				protocol.ScriptArgString(strings.Replace(found.QuantityPrompt, "{count}", itoa(held), 1)),
			}))
		}
		return
	}
	// Wiki (Chocolate dust, under both the knife and the
	// pestle): auto-crushing is 0, then 2, then 3 ticks. The
	// knife's animation, sound and message are not captured,
	// so it converts without the pestle's feedback.
	withFeedback := alternateTool == 0
	if !h.grindOne(player, found, 1, alternateTool, withFeedback) {
		return
	}
	// Common.run's first step is the tick after the click:
	// the second grind is 2 ticks on.
	wait := 2
	h.run(player, func(tick int64) bool {
		wait--
		if wait > 0 {
			return true
		}
		wait = 3
		return h.grindOne(player, found, 1, alternateTool, withFeedback)
	})
}

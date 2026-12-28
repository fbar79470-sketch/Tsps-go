package jewellery

import (
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lightbearer + RingOfWealth (Phase 112): the two item plugins
// whose teleport half landed with Jewellery (Phase 100).
// Transcribed from Lightbearer.plugin.js (54) and
// RingOfWealth.plugin.js (308); no verbatim import.

const (
	ringOfWealthScrollID = 12783
	imbueCostCoins       = 50000
	coinsID              = 995
)

// imbuedWealthIDs is IMBUED_RING_IDS.
var imbuedWealthIDs = map[int]bool{
	12785: true, 20786: true, 20787: true, 20788: true,
	20789: true, 20790: true, 21458: true, 21459: true,
}

// unimbuedWealthIDs is UNIMBUED_RING_IDS (death-imbue form).
var unimbuedWealthIDs = map[int]int{
	12785: 2572, 20786: 11980, 20787: 11982, 20788: 11984,
	20789: 11986, 20790: 11988, 21458: 21456, 21459: 21457,
}

// imbueTargetIDs maps an unimbued ring to its imbued form
// (CHARGED_RINGS imbuedId + uncharged 2572 -> 12785).
var imbueTargetIDs = map[int]int{
	2572: 12785, 11980: 20786, 11982: 20787, 11984: 20788,
	11986: 20789, 11988: 20790, 21456: 21458, 21457: 21459,
}

// IsRingOfWealth reports any wealth ring id, charged or not.
func IsRingOfWealth(id int) bool {
	return imbuedWealthIDs[id] || imbueTargetIDs[id] != 0
}

// IsImbuedRingOfWealth reports an imbued wealth ring id.
func IsImbuedRingOfWealth(id int) bool { return imbuedWealthIDs[id] }

func wornRingID(player *game.Player) int {
	if player == nil || player.Equipment() == nil {
		return -1
	}
	return player.Equipment().ItemAt(game.RingSlot).ID()
}

// IsWearingRingOfWealth is isWearingRingOfWealth.
func IsWearingRingOfWealth(player *game.Player) bool {
	return IsRingOfWealth(wornRingID(player))
}

// IsWearingImbuedRingOfWealth is isWearingImbuedRingOfWealth.
func IsWearingImbuedRingOfWealth(player *game.Player) bool {
	return imbuedWealthIDs[wornRingID(player)]
}

// AutoCollectCurrencies is autoCollectCurrencies: on unless
// the Features toggle stored false.
func AutoCollectCurrencies(player *game.Player) bool {
	return player == nil || player.GetAttribute(wealthAutoCollectAttr) != false
}

// imbueWealth is RingOfWealth.imbue over the inventory slot.
func imbueWealth(player *game.Player, ringSlot, ringID int) bool {
	imbuedID := imbueTargetIDs[ringID]
	if imbuedID == 0 || imbuedWealthIDs[ringID] {
		return false
	}
	inv := player.Inventory()
	if inv.GetAmount(coinsID) < imbueCostCoins {
		player.SendMessage("You need 50,000 coins to imbue this ring.")
		return false
	}
	inv.DeleteNumber(ringOfWealthScrollID, 1)
	inv.DeleteNumber(coinsID, imbueCostCoins)
	inv.Set(ringSlot, game.NewItem(imbuedID, 1))
	inv.RefreshItems()
	player.Equipment().RefreshItems()
	player.SendMessage("You imbue your ring of wealth.")
	return true
}

func handleWealthImbue(event *plugins.PluginItemOnItemEvent) {
	var ringSlot, ringID int
	switch {
	case event.UsedItemID == ringOfWealthScrollID:
		ringSlot, ringID = event.UsedWithItemSlot, event.UsedWithItemID
	case event.UsedWithItemID == ringOfWealthScrollID:
		ringSlot, ringID = event.UsedItemSlot, event.UsedItemID
	default:
		return
	}
	if !IsRingOfWealth(ringID) || imbuedWealthIDs[ringID] {
		return
	}
	// Slot may have shifted if scroll deletion... imbue reads
	// coins first, deletes scroll+coins, then writes the slot;
	// deletions never move other slots in this container.
	event.Handled = imbueWealth(event.Player, ringSlot, ringID)
}

// removeWealthImbueOnDeath is removeImbueOnDeath: imbue always
// lost, paid out as 50,000 coins.
func removeWealthImbueOnDeath(event *plugins.PlayerDeathItemDropEvent) {
	unimbuedID := unimbuedWealthIDs[event.Item.ID()]
	if unimbuedID == 0 {
		return
	}
	event.Item = game.NewItem(unimbuedID, event.Item.Amount())
	coins := game.NewItem(coinsID, imbueCostCoins)
	killer := event.Killer
	if killer != nil && killer != event.Player {
		if game.DeathLootOwner(event.Player, killer) == killer {
			killer.Inventory().Adds(coinsID, imbueCostCoins)
		} else if game.Hooks.DropGroundItem != nil {
			game.Hooks.DropGroundItem(coins, event.Location, event.Player)
		}
		return
	}
	event.ExtraDrops = append(event.ExtraDrops, coins)
}

// RingOfWealthPlugin is the RingOfWealth plugin value; its
// item-action half rides the Jewellery plugin (Phase 100).
var RingOfWealthPlugin = plugins.Plugin{
	Name:        "RingOfWealth",
	Description: "Handles the ring of wealth: charge counts, imbuing for 50,000 coins, teleport destinations, drop-collection settings and the ring's crumbling.",
	Members:     true,
	Register: func(api *plugins.Api) {
		api.OnItemOnItem(handleWealthImbue, nil)
		api.OnPlayerDeathItemDrop(removeWealthImbueOnDeath)
	},
}

// --- Lightbearer ---

var (
	lightbearerMu   sync.Mutex
	lightbearerWorn = map[*game.Player]bool{}
)

// restartLightbearerTimer is restartTimerOnSwap.
func restartLightbearerTimer(player *game.Player) {
	if player == nil {
		return
	}
	worn := game.WearsLightbearer(&player.Mobile)
	lightbearerMu.Lock()
	previous, seen := lightbearerWorn[player]
	lightbearerWorn[player] = worn
	lightbearerMu.Unlock()
	if !seen || previous == worn {
		return
	}
	period := game.SpecialRestoreDelayFor(&player.Mobile)
	if worn && game.SpecialRestoreTicksRemaining(&player.Mobile) <= period {
		return
	}
	game.RestartSpecialRestore(&player.Mobile, period)
}

func rememberLightbearer(player *game.Player) {
	if player == nil {
		return
	}
	lightbearerMu.Lock()
	lightbearerWorn[player] = game.WearsLightbearer(&player.Mobile)
	lightbearerMu.Unlock()
}

// LightbearerPlugin is the Lightbearer plugin value; the
// delay modifier itself resolves in game.SpecialRestoreDelayFor.
var LightbearerPlugin = plugins.Plugin{
	Name:        "Lightbearer",
	Description: "Makes a worn Lightbearer ring restore special attack energy every 25 ticks instead of every 50.",
	Members:     true,
	Register: func(api *plugins.Api) {
		api.OnCustomEvent("equipment:changed", func(payload any) {
			if event, ok := payload.(*game.EquipmentChangedEvent); ok {
				restartLightbearerTimer(event.Player)
			}
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			rememberLightbearer(event.Player)
		})
	},
}

func init() {
	plugins.Register(RingOfWealthPlugin)
	plugins.Register(LightbearerPlugin)
}

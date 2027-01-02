package sawmill

// Phase 246 gap fix: Sawmill scoreboard.
//
// Planks made were visible only in the inventory, coins
// and coupons spent left no record, and the remembered
// amount was menu-only. ::sawmill / sawmill:scoreboard
// now report the standing anywhere; a conversion counts
// its planks, coins, coupons and vouchers into persisted
// lifetime totals (a refused conversion counts nothing).
// Read-only otherwise.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime sawmill totals (Phase 246).
const (
	planksMadeAttr246      = "sawmill:planks-made"
	coinsSpentAttr246      = "sawmill:coins-spent"
	couponsRedeemedAttr246 = "sawmill:coupons-redeemed"
	vouchersUsedAttr246    = "sawmill:vouchers-used"
)

func attr246(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	n, _ := attributeInt(p.GetAttribute(key))
	if n < 0 {
		return 0
	}
	return n
}

// sawmillScoreboard246 is the scoreboard snapshot:
// lifetime planks/coins/coupons/vouchers, logs/planks/
// coins held, the remembered menu amount, and the
// cheapest plank row. Read-only.
func sawmillScoreboard246(p *game.Player) map[string]any {
	cheapest := planks[0]
	for _, row := range planks[1:] {
		if row.cost < cheapest.cost {
			cheapest = row
		}
	}
	board := map[string]any{
		"planksMade": 0, "coinsSpent": 0,
		"couponsRedeemed": 0, "vouchersUsed": 0,
		"logsHeld": 0, "planksHeld": 0, "coinsHeld": 0,
		"lastAmount":    0,
		"cheapestPlank": cheapest.name,
		"cheapestCost":  cheapest.cost,
	}
	if p == nil {
		return board
	}
	board["planksMade"] = attr246(p, planksMadeAttr246)
	board["coinsSpent"] = attr246(p, coinsSpentAttr246)
	board["couponsRedeemed"] = attr246(p, couponsRedeemedAttr246)
	board["vouchersUsed"] = attr246(p, vouchersUsedAttr246)
	board["logsHeld"] = logsHeld(p)
	if inv := p.Inventory(); inv != nil {
		held := 0
		for _, row := range planks {
			held += inv.GetAmount(row.plank)
		}
		board["planksHeld"] = held
		board["coinsHeld"] = inv.GetAmount(coinsID)
	}
	board["lastAmount"] = attr246(p, lastAmountAttribute)
	return board
}

// sawmillScoreboardLine246 renders the scoreboard.
func sawmillScoreboardLine246(p *game.Player) string {
	board := sawmillScoreboard246(p)
	return fmt.Sprintf(
		"Sawmill: %d plank(s) made lifetime (%s coin(s), "+
			"%d coupon(s), %d voucher(s)); %d log(s) and "+
			"%d plank(s) held.",
		board["planksMade"], thousands(board["coinsSpent"].(int)),
		board["couponsRedeemed"], board["vouchersUsed"],
		board["logsHeld"], board["planksHeld"])
}

func registerSawmillScoreboard246(api *plugins.Api) {
	api.PersistAttribute(planksMadeAttr246, 0)
	api.PersistAttribute(coinsSpentAttr246, 0)
	api.PersistAttribute(couponsRedeemedAttr246, 0)
	api.PersistAttribute(vouchersUsedAttr246, 0)
	api.RegisterCommand("sawmill",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				sawmillScoreboardLine246(event.Player))
			return true
		}, game.RightsNone, "Sawmill scoreboard")
	// sawmill:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("sawmill:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range sawmillScoreboard246(p) {
				req[key] = value
			}
		})
}

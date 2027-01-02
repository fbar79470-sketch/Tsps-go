package grandexchange

// Phase 247 gap fix: Grand Exchange scoreboard.
//
// Trade history is capped at historyLimit rows, so lifetime
// trades, quantities, coin totals and tax paid were lost as
// rows aged out, and the standing was visible only inside
// the exchange interface. ::exchange /
// grand-exchange:scoreboard now report the standing
// anywhere; a recorded history row counts into persisted
// lifetime totals (unfinished/aborted offers count
// nothing). Read-only otherwise.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime exchange totals (Phase 247).
const (
	tradesAttr247       = "grand-exchange:trades"
	buysAttr247         = "grand-exchange:buys"
	sellsAttr247        = "grand-exchange:sells"
	buyQuantityAttr247  = "grand-exchange:buy-quantity"
	sellQuantityAttr247 = "grand-exchange:sell-quantity"
	buyTotalAttr247     = "grand-exchange:buy-total"
	sellTotalAttr247    = "grand-exchange:sell-total"
	taxPaidAttr247      = "grand-exchange:tax-paid"
)

func attr247(p *game.Player, key string) int64 {
	if p == nil {
		return 0
	}
	if n := attrInt64(p.GetAttribute(key)); n > 0 {
		return n
	}
	return 0
}

// countTrade247 folds one recorded history row into the
// persisted lifetime totals (Phase 247).
func countTrade247(p *game.Player, o *offer, total, taxPaid int64) {
	p.SetAttribute(tradesAttr247, attr247(p, tradesAttr247)+1)
	p.SetAttribute(taxPaidAttr247, attr247(p, taxPaidAttr247)+taxPaid)
	if o.Sell {
		p.SetAttribute(sellsAttr247, attr247(p, sellsAttr247)+1)
		p.SetAttribute(sellQuantityAttr247,
			attr247(p, sellQuantityAttr247)+int64(o.Quantity))
		p.SetAttribute(sellTotalAttr247,
			attr247(p, sellTotalAttr247)+total)
		return
	}
	p.SetAttribute(buysAttr247, attr247(p, buysAttr247)+1)
	p.SetAttribute(buyQuantityAttr247,
		attr247(p, buyQuantityAttr247)+int64(o.Quantity))
	p.SetAttribute(buyTotalAttr247,
		attr247(p, buyTotalAttr247)+total)
}

// exchangeScoreboard247 is the scoreboard snapshot:
// lifetime trades/quantities/totals/tax, history rows held
// against the cap, offer slots by state, and coins held.
// Read-only.
func (s *state) exchangeScoreboard247(p *game.Player) map[string]any {
	board := map[string]any{
		"trades": int64(0), "buys": int64(0), "sells": int64(0),
		"buyQuantity": int64(0), "sellQuantity": int64(0),
		"buyTotal": int64(0), "sellTotal": int64(0),
		"taxPaid":        int64(0),
		"historyEntries": 0, "historyLimit": historyLimit,
		"activeOffers": 0, "finishedOffers": 0,
		"abortedOffers": 0,
		"slotsTotal":    s.usableSlots(), "slotsFree": s.usableSlots(),
		"coinsHeld": 0,
	}
	if p == nil {
		return board
	}
	board["trades"] = attr247(p, tradesAttr247)
	board["buys"] = attr247(p, buysAttr247)
	board["sells"] = attr247(p, sellsAttr247)
	board["buyQuantity"] = attr247(p, buyQuantityAttr247)
	board["sellQuantity"] = attr247(p, sellQuantityAttr247)
	board["buyTotal"] = attr247(p, buyTotalAttr247)
	board["sellTotal"] = attr247(p, sellTotalAttr247)
	board["taxPaid"] = attr247(p, taxPaidAttr247)
	board["historyEntries"] = len(s.tradeHistory(p))
	used := 0
	for _, o := range s.completedOffers(p) {
		if o == nil {
			continue
		}
		used++
		switch {
		case o.Aborted:
			board["abortedOffers"] = board["abortedOffers"].(int) + 1
		case o.Finished:
			board["finishedOffers"] = board["finishedOffers"].(int) + 1
		default:
			board["activeOffers"] = board["activeOffers"].(int) + 1
		}
	}
	if free := s.usableSlots() - used; free > 0 {
		board["slotsFree"] = free
	} else {
		board["slotsFree"] = 0
	}
	if inv := p.Inventory(); inv != nil {
		board["coinsHeld"] = inv.GetAmount(coinsID)
	}
	return board
}

// exchangeScoreboardLine247 renders the scoreboard.
func (s *state) exchangeScoreboardLine247(p *game.Player) string {
	board := s.exchangeScoreboard247(p)
	return fmt.Sprintf(
		"Grand Exchange: %d trade(s) lifetime (%d buy(s) for "+
			"%s coin(s), %d sell(s) for %s coin(s), %s tax); "+
			"%d active, %d finished offer(s).",
		board["trades"], board["buys"],
		formatCount(board["buyTotal"].(int64)),
		board["sells"], formatCount(board["sellTotal"].(int64)),
		formatCount(board["taxPaid"].(int64)),
		board["activeOffers"], board["finishedOffers"])
}

func (s *state) registerExchangeScoreboard247(api *plugins.Api) {
	api.PersistAttribute(tradesAttr247, 0)
	api.PersistAttribute(buysAttr247, 0)
	api.PersistAttribute(sellsAttr247, 0)
	api.PersistAttribute(buyQuantityAttr247, 0)
	api.PersistAttribute(sellQuantityAttr247, 0)
	api.PersistAttribute(buyTotalAttr247, 0)
	api.PersistAttribute(sellTotalAttr247, 0)
	api.PersistAttribute(taxPaidAttr247, 0)
	api.RegisterCommand("exchange",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.exchangeScoreboardLine247(event.Player))
			return true
		}, game.RightsNone, "Grand Exchange scoreboard")
	// grand-exchange:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("grand-exchange:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.exchangeScoreboard247(p) {
				req[key] = value
			}
		})
}

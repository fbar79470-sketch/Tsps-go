package grandexchange

import (
	"math"
	"sort"

	"osrs-go-server/internal/game"
)

// marketQuote is marketQuote(itemId): the {volume, limit}
// row for the item's unnoted id from the transcribed table
// (market_data.go; TS loadMarketData reads the JSON file).
// ok is false when the item has no row (TS {}).
func (s *state) marketQuote(p *game.Player, itemID int) (volume, limit int, ok bool) {
	base := int32(unNote(p, itemID))
	i := sort.Search(len(marketIDs), func(i int) bool { return marketIDs[i] >= base })
	if i >= len(marketIDs) || marketIDs[i] != base {
		return 0, 0, false
	}
	return int(marketVolumes[i]), int(marketLimits[i]), true
}

// itemLimit is itemLimit(itemId): the 4-hour buy limit;
// math.MaxInt64 is TS Infinity (no row, or a limit of 0).
func (s *state) itemLimit(p *game.Player, itemID int) int64 {
	_, limit, ok := s.marketQuote(p, itemID)
	if !ok || limit <= 0 {
		return math.MaxInt64
	}
	return int64(limit)
}

// fillDelayMs is fillDelayMs(offer, random): how long a
// placed offer takes to fill, or nil for an offer the market
// never meets (a passive price that loses the fillChance
// roll). shortcut: approximate liquidity from guide-price
// distance, replace with an order book if queue order matters
// (TS comment). Random is drawn in TS order: the passive
// roll first (only when aggressiveness < 0), then the delay
// spread.
func (s *state) fillDelayMs(p *game.Player, o *offer) *int64 {
	guide := float64(guidePrice(p, o))
	unitPrice := float64(offerPrice(p, o))
	distance := (unitPrice - guide) / guide
	aggressiveness := distance
	fillChance := unitPrice / guide
	if o.Sell {
		aggressiveness = -distance
		fillChance = guide / unitPrice
	}
	if aggressiveness < 0 && s.random() >= fillChance {
		return nil
	}

	volume, _, _ := s.marketQuote(p, o.ItemID)
	quantity := math.Max(1, float64(o.Quantity))
	var delay float64
	if volume > 0 {
		delay = quantity / (float64(volume) / 1440) * 60_000 * (0.75 + 0.75*s.random()) * guideDelayFactor
	} else {
		delay = illiquidMinMs + s.random()*(illiquidMaxMs-illiquidMinMs)
	}
	maxDelay := float64(offerMaxDelayMs)
	if s.api != nil {
		if configured, ok := attrNum(s.api.GetPluginConfig(maxTradeDelayKey, offerMaxDelayMs)); ok &&
			!math.IsNaN(configured) && !math.IsInf(configured, 0) &&
			configured >= offerMinDelayMs && configured <= maxInt {
			maxDelay = configured
		}
	}
	volumeDelay := math.Max(offerMinDelayMs, math.Min(maxDelay, delay))
	priceFactor := math.Exp(-priceSensitivity * aggressiveness)
	result := int64(math.Round(math.Max(offerMinDelayMs, math.Min(maxDelay, volumeDelay*priceFactor))))
	return &result
}

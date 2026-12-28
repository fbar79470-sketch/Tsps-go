package grandexchange

// Tests for the exchange core, mirroring upstream
// tests/grand-exchange.test.cjs where it covers tax,
// payout, fill delay, limits and history.

import (
	"fmt"
	"math"
	"testing"
	"time"

	"osrs-go-server/internal/game"
)

// Fixture items. 4151/2/801 have real market-table rows
// (whip volume 6207 limit 70; cannonball high volume; 801
// volume 0); 1001/9999 have none (illiquid).
const (
	testWhip       = 4151
	testWhipNote   = 1005
	testPriced     = 1001 // buy 100, sell 90, no market row
	testHammer     = 1002 // tax exempt by name
	testEnergyPot  = 1003 // tax exempt by prefix
	testBond       = 1004 // tax exempt by name
	testCannonball = 2
	testIlliquid   = 801 // market row with volume 0
	testUnlimited  = 995 // coins: no market row, no limit
)

type geFixtureItem struct {
	name   string
	buy    int
	sell   int
	unnote int
	noted  bool
	noteID int
}

var geFixtureItems = map[int]geFixtureItem{
	testWhip:       {name: "Abyssal whip", buy: 1_500_000, sell: 1_490_000, noteID: testWhipNote},
	testWhipNote:   {name: "Abyssal whip", buy: 1_500_000, sell: 1_490_000, unnote: testWhip, noted: true},
	testPriced:     {name: "Priced item", buy: 100, sell: 90},
	testHammer:     {name: "Hammer", buy: 100, sell: 100},
	testEnergyPot:  {name: "Energy potion(4)", buy: 100, sell: 100},
	testBond:       {name: "Old school bond", buy: 100, sell: 100},
	testCannonball: {name: "Cannonball", buy: 200, sell: 190},
	testIlliquid:   {name: "Illiquid item", buy: 100, sell: 100},
	testUnlimited:  {name: "Coins", buy: 1, sell: 1},
}

// geFixtureDefs is a game.ShopItemDefinitionSource plus the
// NoteID / sell-value capabilities.
type geFixtureDefs struct{}

func (geFixtureDefs) item(id int) geFixtureItem {
	if item, ok := geFixtureItems[id]; ok {
		return item
	}
	return geFixtureItem{name: fmt.Sprintf("Item %d", id), buy: 100, sell: 100}
}
func (d geFixtureDefs) IsStackable(int) bool    { return true }
func (d geFixtureDefs) IsNoted(id int) bool     { return d.item(id).noted }
func (geFixtureDefs) WeightGrams(int) int       { return 0 }
func (geFixtureDefs) EquipmentSlot(int) int     { return -1 }
func (geFixtureDefs) IsDoubleHanded(int) bool   { return false }
func (geFixtureDefs) Requirements(int) []int    { return nil }
func (geFixtureDefs) CombatRequirement(int) int { return 0 }
func (geFixtureDefs) IsTradeable(int) bool      { return true }
func (geFixtureDefs) IsSellable(int) bool       { return true }
func (geFixtureDefs) IsDropable(int) bool       { return true }
func (d geFixtureDefs) UnNote(id int) int {
	if unnote := d.item(id).unnote; unnote > 0 {
		return unnote
	}
	return id
}
func (geFixtureDefs) PlaceholderID(int) int       { return -1 }
func (d geFixtureDefs) ItemName(id int) string    { return d.item(id).name }
func (geFixtureDefs) ItemExamine(int) string      { return "" }
func (d geFixtureDefs) ItemValue(id int) int      { return d.item(id).buy }
func (geFixtureDefs) ItemBloodMoneyValue(int) int { return 0 }
func (geFixtureDefs) ItemHasGrandExchangeValue(int) bool {
	return true
}
func (d geFixtureDefs) ItemGrandExchangeValue(id int) int {
	return d.item(id).buy
}
func (geFixtureDefs) ItemHighAlchValue(int) int     { return 0 }
func (geFixtureDefs) ItemHasHighAlchValue(int) bool { return false }
func (geFixtureDefs) ItemLowAlchValue(int) int      { return 0 }
func (geFixtureDefs) ItemHasLowAlchValue(int) bool  { return false }
func (d geFixtureDefs) NoteID(id int) int {
	if noteID := d.item(id).noteID; noteID > 0 {
		return noteID
	}
	return -1
}
func (d geFixtureDefs) ItemGrandExchangeSellValue(id int) int {
	return d.item(id).sell
}

func newGETestPlayer() *game.Player {
	p := game.NewPlayer("ge", game.Location{X: 3164, Y: 3487, Z: 0})
	p.SetItemDefinitions(geFixtureDefs{})
	return p
}

// seqRandom draws the given values in order, then repeats
// the last (TS tests pass () => 0.5 style stubs).
func seqRandom(values ...float64) func() float64 {
	i := 0
	return func() float64 {
		value := values[min(i, len(values)-1)]
		i++
		return value
	}
}

func int64Ptr(v int64) *int64 { return &v }

func TestMarketDataTable(t *testing.T) {
	if len(marketIDs) != 4539 || len(marketVolumes) != 4539 || len(marketLimits) != 4539 {
		t.Fatalf("market table = %d/%d/%d entries, want 4539 each",
			len(marketIDs), len(marketVolumes), len(marketLimits))
	}
	for i := 1; i < len(marketIDs); i++ {
		if marketIDs[i] <= marketIDs[i-1] {
			t.Fatalf("marketIDs not strictly sorted at %d: %d after %d", i, marketIDs[i], marketIDs[i-1])
		}
	}
	s := newState()
	p := newGETestPlayer()
	for _, tc := range []struct {
		id, volume, limit int
		ok                bool
	}{
		{2, 39100230, 11000, true},
		{4151, 6207, 70, true},
		{801, 0, 7000, true},
		{34727, 318, 0, true},
		{995, 0, 0, false},
		{1001, 0, 0, false},
	} {
		volume, limit, ok := s.marketQuote(p, tc.id)
		if volume != tc.volume || limit != tc.limit || ok != tc.ok {
			t.Errorf("marketQuote(%d) = %d/%d/%v, want %d/%d/%v",
				tc.id, volume, limit, ok, tc.volume, tc.limit, tc.ok)
		}
	}
	// A note quotes as its item.
	if volume, limit, ok := s.marketQuote(p, testWhipNote); !ok || volume != 6207 || limit != 70 {
		t.Errorf("marketQuote(note) = %d/%d/%v, want whip row", volume, limit, ok)
	}
	if limit := s.itemLimit(p, testWhip); limit != 70 {
		t.Errorf("itemLimit(whip) = %d, want 70", limit)
	}
	// Limit 0 and no row are both Infinity.
	for _, id := range []int{34727, testUnlimited} {
		if limit := s.itemLimit(p, id); limit != math.MaxInt64 {
			t.Errorf("itemLimit(%d) = %d, want MaxInt64 (Infinity)", id, limit)
		}
	}
}

func TestTax(t *testing.T) {
	p := newGETestPlayer()
	for _, tc := range []struct {
		name string
		o    *offer
		want int64
	}{
		{"2% per item", &offer{Sell: true, ItemID: testWhip, Quantity: 2, Price: 1_500_000}, 60_000},
		{"cap 5M per item", &offer{Sell: true, ItemID: testWhip, Quantity: 3, Price: maxInt}, 15_000_000},
		{"floor under 50", &offer{Sell: true, ItemID: testWhip, Quantity: 10, Price: 49}, 0},
		{"floor at 50", &offer{Sell: true, ItemID: testWhip, Quantity: 10, Price: 50}, 10},
		{"exempt name", &offer{Sell: true, ItemID: testHammer, Quantity: 5, Price: 10_000}, 0},
		{"exempt prefix", &offer{Sell: true, ItemID: testEnergyPot, Quantity: 5, Price: 10_000}, 0},
		{"exempt bond", &offer{Sell: true, ItemID: testBond, Quantity: 1, Price: 10_000_000}, 0},
		{"exempt noted", &offer{Sell: true, ItemID: testWhipNote, Quantity: 1, Price: 1_500_000}, 30_000},
		{"buy pays none", &offer{ItemID: testWhip, Quantity: 1, Price: 1_500_000}, 0},
		{"aborted pays none", &offer{Sell: true, Aborted: true, ItemID: testWhip, Quantity: 1, Price: 1_500_000}, 0},
		{"zero quantity", &offer{Sell: true, ItemID: testWhip, Price: 1_500_000}, 0},
		// Traded total wins over the offer price: unit
		// floor(10000/3)=3333, per item 66.
		{"on traded price", &offer{Sell: true, ItemID: testWhip, Quantity: 3, Price: 1, Traded: int64Ptr(10_000)}, 198},
		// Pre-adjustable-price save: unit from total.
		{"on total fallback", &offer{Sell: true, ItemID: testWhip, Quantity: 4, Total: 10_000}, 200},
	} {
		if got := tax(p, tc.o); got != tc.want {
			t.Errorf("tax %s = %d, want %d", tc.name, got, tc.want)
		}
	}
	if taxExempt(p, 0) || taxExempt(p, -1) {
		t.Error("taxExempt(non-positive) = true, want false")
	}
}

func TestPayoutAndCoinStacks(t *testing.T) {
	p := newGETestPlayer()
	for _, tc := range []struct {
		name string
		o    *offer
		want []coinStack
	}{
		{"buy with refund", &offer{ItemID: testWhip, Quantity: 5, Total: 10_000, Traded: int64Ptr(8_000)},
			[]coinStack{{testWhip, 5}, {coinsID, 2_000}}},
		{"buy at bid", &offer{ItemID: testWhip, Quantity: 5, Total: 10_000, Traded: int64Ptr(10_000)},
			[]coinStack{{testWhip, 5}}},
		{"sell less tax", &offer{Sell: true, ItemID: testWhip, Quantity: 1, Price: 10_000, Traded: int64Ptr(10_000)},
			[]coinStack{{coinsID, 9_800}}},
		{"sell exempt", &offer{Sell: true, ItemID: testHammer, Quantity: 1, Price: 500, Traded: int64Ptr(500)},
			[]coinStack{{coinsID, 500}}},
		{"sell for nothing", &offer{Sell: true, ItemID: testWhip, Quantity: 1, Traded: int64Ptr(0)},
			[]coinStack{{coinsID, 0}}},
		{"aborted sell returns item", &offer{Sell: true, Aborted: true, ItemID: testWhip, Quantity: 3},
			[]coinStack{{testWhip, 3}}},
		{"aborted buy returns coins", &offer{Aborted: true, ItemID: testWhip, Quantity: 3, Total: 12_345},
			[]coinStack{{coinsID, 12_345}}},
		{"buy refund over max", &offer{ItemID: testWhip, Quantity: 1, Total: maxTrade, Traded: int64Ptr(0)},
			[]coinStack{{testWhip, 1}, {platinumTokenID, maxInt}, {coinsID, maxInt}}},
	} {
		got := payout(p, tc.o)
		if len(got) != len(tc.want) {
			t.Errorf("payout %s = %v, want %v", tc.name, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("payout %s = %v, want %v", tc.name, got, tc.want)
				break
			}
		}
	}
	if got := coinStacks(0); got != nil {
		t.Errorf("coinStacks(0) = %v, want nil", got)
	}
	if got := coinStacks(-5); got != nil {
		t.Errorf("coinStacks(-5) = %v, want nil", got)
	}
	if got := coinStacks(maxInt); len(got) != 1 || got[0] != (coinStack{coinsID, maxInt}) {
		t.Errorf("coinStacks(MAX) = %v, want one coin stack", got)
	}
	// MAX + 1000: 2,147,484 tokens and 647 coins.
	if got := coinStacks(maxInt + 1000); len(got) != 2 ||
		got[0] != (coinStack{platinumTokenID, 2_147_484}) || got[1] != (coinStack{coinsID, 647}) {
		t.Errorf("coinStacks(MAX+1000) = %v, want tokens+coins", got)
	}
}

func TestGuideOfferAndFillPrices(t *testing.T) {
	p := newGETestPlayer()
	if got := guidePrice(p, &offer{ItemID: testPriced}); got != 100 {
		t.Errorf("buy guide = %d, want 100", got)
	}
	if got := guidePrice(p, &offer{Sell: true, ItemID: testPriced}); got != 90 {
		t.Errorf("sell guide = %d, want 90", got)
	}
	if got := guidePrice(p, &offer{}); got != 1 {
		t.Errorf("no-item guide = %d, want 1", got)
	}
	for _, tc := range []struct {
		o    *offer
		want int
	}{
		{&offer{ItemID: testPriced, Price: 150}, 100},           // buy over guide pays guide
		{&offer{ItemID: testPriced, Price: 80}, 80},             // buy under guide pays bid
		{&offer{Sell: true, ItemID: testPriced, Price: 80}, 90}, // sell under guide gets guide
		{&offer{Sell: true, ItemID: testPriced, Price: 120}, 120},
		{&offer{ItemID: testPriced}, 100}, // unset price: guide
	} {
		if got := fillUnitPrice(p, tc.o); got != tc.want {
			t.Errorf("fillUnitPrice(%+v) = %d, want %d", tc.o, got, tc.want)
		}
	}
	if got := offerPrice(p, &offer{ItemID: testPriced, Price: maxInt + 5}); got != maxInt {
		t.Errorf("offerPrice over MAX = %d, want MAX", got)
	}
	if got := tradedTotal(&offer{Total: 42}); got != 42 {
		t.Errorf("tradedTotal fallback = %d, want 42", got)
	}
	if got := tradedTotal(&offer{Total: 42, Traded: int64Ptr(7)}); got != 7 {
		t.Errorf("tradedTotal traded = %d, want 7", got)
	}
}

func TestChangePrice(t *testing.T) {
	p := newGETestPlayer()
	o := &offer{ItemID: testPriced, Price: 100}
	for slot, want := range map[int]int{8: 99, 9: 101, 10: 95, 11: 100, 13: 105, 12: 100, 0: 100} {
		if got := changePrice(p, o, slot); got != want {
			t.Errorf("changePrice slot %d = %d, want %d", slot, got, want)
		}
	}
	if got := changePrice(p, &offer{ItemID: testPriced, Price: 1}, 8); got != 1 {
		t.Errorf("changePrice -1 at 1 = %d, want 1", got)
	}
	if got := changePrice(p, &offer{ItemID: testPriced, Price: maxInt}, 9); got != maxInt {
		t.Errorf("changePrice +1 at MAX = %d, want MAX", got)
	}
	if got := changePrice(p, &offer{ItemID: testPriced, Price: maxInt}, 13); got != maxInt {
		t.Errorf("changePrice +5%% at MAX = %d, want MAX", got)
	}
	// 101: -5% floors to 95, +5% ceils to 107.
	o.Price = 101
	if got := changePrice(p, o, 10); got != 95 {
		t.Errorf("changePrice -5%% of 101 = %d, want 95", got)
	}
	if got := changePrice(p, o, 13); got != 107 {
		t.Errorf("changePrice +5%% of 101 = %d, want 107", got)
	}
	// Guide slot on a sell offer is the sell guide.
	if got := changePrice(p, &offer{Sell: true, ItemID: testPriced, Price: 50}, 11); got != 90 {
		t.Errorf("changePrice guide (sell) = %d, want 90", got)
	}
}

func TestFillDelayMs(t *testing.T) {
	p := newGETestPlayer()
	s := newState()

	// Passive buy at half the guide: fillChance 0.5, a roll
	// at or above it never fills.
	s.randomFn = seqRandom(0.5)
	if got := s.fillDelayMs(p, &offer{ItemID: testPriced, Quantity: 1, Price: 50}); got != nil {
		t.Errorf("passive buy delay = %v, want nil (never)", *got)
	}
	// Winning the roll still waits the max: priceFactor
	// exp(25) clamps the illiquid delay to the config max.
	s.randomFn = seqRandom(0.49, 0.5)
	if got := s.fillDelayMs(p, &offer{ItemID: testPriced, Quantity: 1, Price: 50}); got == nil || *got != offerMaxDelayMs {
		t.Errorf("passive buy won roll delay = %v, want max %d", got, offerMaxDelayMs)
	}
	// Passive sell at double the sell guide: same.
	s.randomFn = seqRandom(0.5)
	if got := s.fillDelayMs(p, &offer{Sell: true, ItemID: testPriced, Quantity: 1, Price: 180}); got != nil {
		t.Errorf("passive sell delay = %v, want nil (never)", *got)
	}
	// At guide the passive roll is not drawn: one random
	// value feeds the illiquid spread only.
	s.randomFn = seqRandom(0.5)
	if got := s.fillDelayMs(p, &offer{ItemID: testIlliquid, Quantity: 1, Price: 100}); got == nil || *got != 180_000 {
		t.Errorf("illiquid at guide delay = %v, want 180000", got)
	}
	s.randomFn = seqRandom(0)
	if got := s.fillDelayMs(p, &offer{ItemID: testIlliquid, Quantity: 1, Price: 100}); got == nil || *got != illiquidMinMs {
		t.Errorf("illiquid min delay = %v, want %d", got, illiquidMinMs)
	}
	// Aggressive buy clamps to the minimum.
	s.randomFn = seqRandom(0.5)
	if got := s.fillDelayMs(p, &offer{ItemID: testPriced, Quantity: 1, Price: 110}); got == nil || *got != offerMinDelayMs {
		t.Errorf("aggressive buy delay = %v, want min %d", got, offerMinDelayMs)
	}
	// 1% over guide: illiquid 180s * exp(-0.5).
	s.randomFn = seqRandom(0.5)
	want := int64(math.Round(180_000 * math.Exp(-0.5)))
	if got := s.fillDelayMs(p, &offer{ItemID: testPriced, Quantity: 1, Price: 101}); got == nil || *got != want {
		t.Errorf("1%% over guide delay = %v, want %d", got, want)
	}
	// High volume at guide clamps to the minimum.
	s.randomFn = seqRandom(0.5)
	if got := s.fillDelayMs(p, &offer{ItemID: testCannonball, Quantity: 1, Price: 200}); got == nil || *got != offerMinDelayMs {
		t.Errorf("high-volume delay = %v, want min %d", got, offerMinDelayMs)
	}
	// Volume math: quantity / (volume/1440) minutes, spread
	// 1.125 at random 0.5, guide factor 0.1.
	s.randomFn = seqRandom(0.5)
	volumeDelay := 100.0 / (6207.0 / 1440) * 60_000 * 1.125 * guideDelayFactor
	want = int64(math.Round(volumeDelay))
	if got := s.fillDelayMs(p, &offer{ItemID: testWhip, Quantity: 100, Price: 1_500_000}); got == nil || *got != want {
		t.Errorf("volume delay = %v, want %d", got, want)
	}
	// A huge quantity clamps to the max delay.
	s.randomFn = seqRandom(0.5)
	if got := s.fillDelayMs(p, &offer{ItemID: testWhip, Quantity: 1_000_000, Price: 1_500_000}); got == nil || *got != offerMaxDelayMs {
		t.Errorf("huge quantity delay = %v, want max %d", got, offerMaxDelayMs)
	}
}

func TestLimits(t *testing.T) {
	s := newState()
	p := newGETestPlayer()
	const t0 = int64(1_700_000_000_000)

	if got := s.remainingLimit(p, testWhip, t0); got != 70 {
		t.Fatalf("initial remaining = %d, want 70", got)
	}
	recordLimit(p, testWhip, 30, t0)
	if got := s.remainingLimit(p, testWhip, t0); got != 40 {
		t.Errorf("remaining after 30 = %d, want 40", got)
	}
	recordLimit(p, testWhip, 50, t0+1000)
	if got := s.remainingLimit(p, testWhip, t0+1000); got != 0 {
		t.Errorf("remaining over limit = %d, want 0", got)
	}
	if got := s.remainingLimit(p, testWhip, t0+limitWindowMs-1); got != 0 {
		t.Errorf("remaining at window end-1 = %d, want 0", got)
	}
	if got := s.remainingLimit(p, testWhip, t0+limitWindowMs); got != 70 {
		t.Errorf("remaining after window = %d, want 70", got)
	}
	recordLimit(p, testWhip, 20, t0+limitWindowMs)
	if got := s.remainingLimit(p, testWhip, t0+limitWindowMs); got != 50 {
		t.Errorf("remaining in new window = %d, want 50", got)
	}
	// The note shares the item's window.
	if got := s.remainingLimit(p, testWhipNote, t0+limitWindowMs); got != 50 {
		t.Errorf("remaining via note = %d, want 50", got)
	}

	// Pending fills reserve against the limit; never-fill,
	// finished, sell and legacy offers do not.
	p2 := newGETestPlayer()
	slots := s.completedOffers(p2)
	future := t0 + 60_000
	slots[0] = &offer{ItemID: testWhip, Quantity: 10, LimitOnFill: true, CompletesAt: &future}
	slots[1] = &offer{ItemID: testWhip, Quantity: 10, LimitOnFill: true} // never fills
	slots[2] = &offer{ItemID: testWhip, Quantity: 10, LimitOnFill: true, Finished: true, CompletesAt: &future}
	slots[3] = &offer{Sell: true, ItemID: testWhip, Quantity: 10, LimitOnFill: true, CompletesAt: &future}
	slots[4] = &offer{ItemID: testWhip, Quantity: 10, CompletesAt: &future} // legacy
	if got := s.pendingBuys(p2, testWhip); got != 10 {
		t.Errorf("pendingBuys = %d, want 10", got)
	}
	if got := s.remainingLimit(p2, testWhip, t0); got != 60 {
		t.Errorf("remaining with pending = %d, want 60", got)
	}

	// Offline fills counted out of order: the window opens
	// at the earlier fill.
	p3 := newGETestPlayer()
	recordLimit(p3, testWhip, 10, t0+1000)
	recordLimit(p3, testWhip, 5, t0)
	if entry, ok := limitEntryAt(p3, testWhip, t0); !ok || entry.Start != t0 || entry.Amount != 15 {
		t.Errorf("offline window = %+v/%v, want start t0 amount 15", entry, ok)
	}
	if got := s.remainingLimit(p3, testWhip, t0+limitWindowMs); got != 70 {
		t.Errorf("remaining after offline window = %d, want 70", got)
	}
	// A fill from before the current window is not counted
	// into it.
	p4 := newGETestPlayer()
	recordLimit(p4, testWhip, 10, t0+2*limitWindowMs)
	recordLimit(p4, testWhip, 5, t0)
	if entry, ok := limitEntryAt(p4, testWhip, t0+2*limitWindowMs); !ok || entry.Amount != 10 {
		t.Errorf("closed-window fill counted: %+v/%v, want amount 10", entry, ok)
	}

	// countFilledBuy counts at the fill time, not login.
	p5 := newGETestPlayer()
	filledAt := t0
	countFilledBuy(p5, &offer{ItemID: testWhip, Quantity: 7, LimitOnFill: true, CompletesAt: &filledAt}, t0+5000)
	if entry, ok := limitEntryAt(p5, testWhip, t0+5000); !ok || entry.Start != t0 || entry.Amount != 7 {
		t.Errorf("countFilledBuy window = %+v/%v, want start t0 amount 7", entry, ok)
	}
	countFilledBuy(p5, &offer{Sell: true, ItemID: testWhip, Quantity: 7, LimitOnFill: true}, t0)
	countFilledBuy(p5, &offer{ItemID: testWhip, Quantity: 7}, t0) // legacy: counted at placement
	if entry, _ := limitEntryAt(p5, testWhip, t0); entry.Amount != 7 {
		t.Errorf("countFilledBuy sell/legacy counted: amount %d, want 7", entry.Amount)
	}

	// releaseLimit frees a legacy offer's counted quantity,
	// only in its own window.
	p6 := newGETestPlayer()
	recordLimit(p6, testWhip, 30, t0)
	releaseLimit(p6, &offer{ItemID: testWhip, Quantity: 10, PlacedAt: t0}, t0+1000)
	if entry, _ := limitEntryAt(p6, testWhip, t0+1000); entry.Amount != 20 {
		t.Errorf("after release amount = %d, want 20", entry.Amount)
	}
	releaseLimit(p6, &offer{ItemID: testWhip, Quantity: 10, PlacedAt: t0, LimitOnFill: true}, t0+1000)
	releaseLimit(p6, &offer{ItemID: testWhip, Quantity: 10, PlacedAt: t0 - 1000}, t0+1000)
	if entry, _ := limitEntryAt(p6, testWhip, t0+1000); entry.Amount != 20 {
		t.Errorf("limitOnFill/earlier-window release changed amount to %d, want 20", entry.Amount)
	}

	// Unlimited items stay unlimited.
	recordLimit(p6, testUnlimited, 1_000_000, t0)
	if got := s.remainingLimit(p6, testUnlimited, t0); got != math.MaxInt64 {
		t.Errorf("unlimited remaining = %d, want MaxInt64", got)
	}
}

func TestRecordHistory(t *testing.T) {
	s := newState()
	s.nowFn = func() int64 { return 999 }
	p := newGETestPlayer()

	sell := &offer{Sell: true, ItemID: testWhip, Quantity: 2, Price: 10_000,
		Finished: true, CompletedAt: 123, Traded: int64Ptr(20_000)}
	if !s.recordHistory(p, sell) {
		t.Fatal("recordHistory(sell) = false, want true")
	}
	history := s.tradeHistory(p)
	if len(history) != 1 || history[0].Tax != 400 || history[0].Total != 20_000 ||
		history[0].CompletedAt != 123 || !history[0].Sell {
		t.Errorf("history = %+v, want one taxed sell row", history)
	}
	if s.recordHistory(p, sell) {
		t.Error("recordHistory twice = true, want false")
	}
	if s.recordHistory(p, &offer{ItemID: testWhip, Quantity: 1}) {
		t.Error("recordHistory unfinished = true, want false")
	}
	if s.recordHistory(p, &offer{ItemID: testWhip, Quantity: 1, Finished: true, Aborted: true}) {
		t.Error("recordHistory aborted = true, want false")
	}

	// Cap at 40, newest first; completedAt falls back to
	// completesAt, then now.
	entries := make([]historyEntry, historyLimit)
	for i := range entries {
		entries[i] = historyEntry{ItemID: testWhip, Quantity: 1, Total: int64(i), CompletedAt: int64(i)}
	}
	s.setTradeHistory(p, entries)
	completesAt := int64(555)
	buy := &offer{ItemID: testPriced, Quantity: 3, Finished: true, Total: 300, CompletesAt: &completesAt}
	if !s.recordHistory(p, buy) {
		t.Fatal("recordHistory(buy) = false, want true")
	}
	history = s.tradeHistory(p)
	if len(history) != historyLimit {
		t.Fatalf("history len = %d, want %d", len(history), historyLimit)
	}
	if history[0].ItemID != testPriced || history[0].CompletedAt != 555 {
		t.Errorf("history head = %+v, want the new buy at 555", history[0])
	}
	if history[historyLimit-1].Total != historyLimit-2 {
		t.Errorf("history tail total = %d, want %d (oldest dropped)",
			history[historyLimit-1].Total, historyLimit-2)
	}
}

func TestCollectionAndMarketVarps(t *testing.T) {
	s := newState()
	p := newGETestPlayer()
	buy := &offer{Slot: 2, ItemID: testWhip, Quantity: 5, Total: 10_000,
		Finished: true, Traded: int64Ptr(8_000)}
	got := collection(p, buy)
	if got.Capacity != 2 || len(got.Slots) != 2 ||
		got.Slots[0].Slot != 0 || got.Slots[0].ItemID != testWhip || got.Slots[0].Quantity != 5 ||
		got.Slots[1].Slot != 1 || got.Slots[1].ItemID != coinsID || got.Slots[1].Quantity != 2_000 {
		t.Errorf("collection = %+v, want item + refund slots", got)
	}
	buy.Collected = []int{0}
	if got = collection(p, buy); len(got.Slots) != 1 || got.Slots[0].Slot != 1 {
		t.Errorf("collection after taking part 0 = %+v, want coins only", got)
	}
	buy.Collected = []int{1}
	if got = collection(p, buy); len(got.Slots) != 1 || got.Slots[0].Slot != 0 {
		t.Errorf("collection after taking part 1 = %+v, want item only", got)
	}
	if got = collection(p, &offer{ItemID: testWhip, Quantity: 5}); len(got.Slots) != 0 || got.Capacity != 2 {
		t.Errorf("unfinished collection = %+v, want empty capacity 2", got)
	}
	if got = collection(p, nil); len(got.Slots) != 0 || got.Capacity != 2 {
		t.Errorf("nil collection = %+v, want empty capacity 2", got)
	}

	s.completedOffers(p)[2] = buy
	all := s.allCollections(p)
	if len(all) != 8 || len(all[collections[2]].Slots) != 1 {
		t.Errorf("allCollections = %v, want 8 inventories with slot 2 holding one part", all)
	}

	varps := marketVarps(p, 2, buy)
	base := marketBase + 2*marketStride
	for id, want := range map[int]int{
		offerItems[2]: -1, offerItems[2] + 1: 0,
		base: 1_500_000, base + 1: 5, base + 2: 5, base + 3: 8_000,
		base + 4: 0, base + 5: finishedState, base + 6: testWhip,
	} {
		if varps[id] != want {
			t.Errorf("marketVarps[%d] = %d, want %d", id, varps[id], want)
		}
	}
	empty := marketVarps(p, 0, nil)
	if empty[marketBase+6] != -1 || empty[marketBase+5] != 0 || empty[marketBase] != 0 {
		t.Errorf("empty marketVarps = %v, want item -1 state 0 price 0", empty)
	}
	aborted := marketVarps(p, 1, &offer{Sell: true, ItemID: testWhip, Quantity: 2, Finished: true, Aborted: true})
	base = marketBase + marketStride
	if aborted[base+2] != 0 || aborted[base+3] != 0 || aborted[base+4] != 1 || aborted[base+5] != finishedState {
		t.Errorf("aborted marketVarps = %v, want traded 0 sell 1 finished", aborted)
	}
	if got := s.allMarketVarps(p); len(got) != 8*9 {
		t.Errorf("allMarketVarps = %d entries, want %d", len(got), 8*9)
	}
}

func TestReminderAndFormatCount(t *testing.T) {
	for n, want := range map[int64]string{
		0: "0", 999: "999", 1000: "1,000", 1_609_993: "1,609,993",
		-12_345: "-12,345", 2_147_483_647: "2,147,483,647",
	} {
		if got := formatCount(n); got != want {
			t.Errorf("formatCount(%d) = %q, want %q", n, got, want)
		}
	}

	s := newState()
	p := newGETestPlayer()
	if got := s.collectionReminder(p); got != "" {
		t.Errorf("empty reminder = %q, want \"\"", got)
	}
	slots := s.completedOffers(p)
	slots[0] = &offer{ItemID: testWhip, Quantity: 2, Total: 10_000, Finished: true, Traded: int64Ptr(8_000)}
	slots[1] = &offer{Sell: true, ItemID: testHammer, Quantity: 1, Price: 500, Finished: true, Traded: int64Ptr(500)}
	want := "Grand Exchange collection: <col=ef1020>2,500 coins, 2 x Abyssal whip</col>"
	if got := s.collectionReminder(p); got != want {
		t.Errorf("reminder = %q, want %q", got, want)
	}

	if !remindersOn(p) {
		t.Error("remindersOn default = false, want true")
	}
	const now = int64(1_700_000_000_000)
	s.remindCollection(p, now)
	if got := p.GetAttribute(remindedAtAttr); got != now {
		t.Errorf("remindedAt = %v, want %d", got, now)
	}
	// Within the cooldown the reminder is not repeated.
	s.remindCollection(p, now+60_000)
	if got := p.GetAttribute(remindedAtAttr); got != now {
		t.Errorf("remindedAt within cooldown = %v, want unchanged %d", got, now)
	}
	s.remindCollection(p, now+reminderCooldown)
	if got := p.GetAttribute(remindedAtAttr); got != now+reminderCooldown {
		t.Errorf("remindedAt after cooldown = %v, want %d", got, now+reminderCooldown)
	}
	// Reminders off, and bots, get nothing.
	p.SetAttribute(remindersAttr, false)
	if remindersOn(p) {
		t.Error("remindersOn after off = true, want false")
	}
	s.remindCollection(p, now+2*reminderCooldown)
	if got := p.GetAttribute(remindedAtAttr); got != now+reminderCooldown {
		t.Errorf("remindedAt with reminders off = %v, want unchanged", got)
	}
}

func TestItemPricesResource(t *testing.T) {
	prices := buildItemPrices(5, func(id int) (int, bool, bool) {
		switch id {
		case 0:
			return 100, true, false
		case 1:
			return 200, true, true // noted: skipped
		case 2:
			return 300, false, false // unquoted: skipped
		case 3:
			return 0, true, false // quoted at 0: price() clamps to 1
		default:
			return maxInt + 5, true, false
		}
	})
	want := map[string]int{"0": 100, "3": 1, "4": maxInt}
	if len(prices) != len(want) {
		t.Fatalf("buildItemPrices = %v, want %v", prices, want)
	}
	for key, value := range want {
		if prices[key] != value {
			t.Errorf("buildItemPrices[%q] = %d, want %d", key, prices[key], value)
		}
	}
	// No source installed (or no definitions): empty, never
	// invented store values.
	SetItemPriceSource(nil)
	defer SetItemPriceSource(nil)
	if got := newState().itemPricesResource(); len(got) != 0 {
		t.Errorf("itemPricesResource without source = %v, want empty", got)
	}
	SetItemPriceSource(func(int) (int, bool, bool) { return 100, true, false })
	if got := newState().itemPricesResource(); len(got) != 0 {
		t.Errorf("itemPricesResource without definitions = %v, want empty", got)
	}
}

func TestScheduleCompletionFires(t *testing.T) {
	s := newState()
	saved := make(chan string, 4)
	s.saveRequester = func(p *game.Player, reason string) { saved <- reason }
	p := newGETestPlayer()
	completesAt := time.Now().UnixMilli() + 10
	buy := &offer{Slot: 0, ItemID: testPriced, Quantity: 3, Price: 150, Total: 450,
		LimitOnFill: true, CompletesAt: &completesAt}
	s.completedOffers(p)[0] = buy
	s.scheduleCompletion(p, buy)
	select {
	case reason := <-saved:
		if reason != "grand-exchange" {
			t.Errorf("save reason = %q, want grand-exchange", reason)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("completion timer did not fire")
	}
	if !buy.Finished || buy.Traded == nil || *buy.Traded != 300 {
		t.Errorf("completed buy = %+v traded %v, want finished traded 300 (guide price)", buy, buy.Traded)
	}
	if history := s.tradeHistory(p); len(history) != 1 || history[0].Total != 300 {
		t.Errorf("history after completion = %+v, want one row of 300", history)
	}
	if entry, ok := limitEntryAt(p, testPriced, time.Now().UnixMilli()); !ok || entry.Amount != 3 {
		t.Errorf("limit after fill = %+v/%v, want amount 3", entry, ok)
	}

	// Already finished: history is recorded, no timer.
	done := &offer{Slot: 2, ItemID: testPriced, Quantity: 1, Finished: true, Total: 100, CompletedAt: 42}
	s.completedOffers(p)[2] = done
	s.scheduleCompletion(p, done)
	if !done.HistoryRecorded {
		t.Error("finished offer history not recorded by scheduleCompletion")
	}
	select {
	case <-saved:
	case <-time.After(time.Second):
		t.Fatal("finished-offer history did not request a save")
	}

	// An offer no longer in the slot (collected/replaced)
	// does not complete.
	stray := &offer{Slot: 1, ItemID: testPriced, Quantity: 1, Price: 100, Total: 100,
		CompletesAt: int64Ptr(time.Now().UnixMilli())}
	s.scheduleCompletion(p, stray)
	time.Sleep(60 * time.Millisecond)
	if stray.Finished {
		t.Error("stray offer completed, want identity check to stop it")
	}
}

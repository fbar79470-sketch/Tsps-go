package game

// Omnishop custom-event payloads (Omnishop.plugin.js): the
// shared shapes the Omnishop interface plugin emits and shop
// owners (Farming rewards, Sailing boat shop) answer. Field
// names follow the TS request objects; handlers receive the
// pointer form and mutate the answer fields in place.

// OmnishopOpenRequest is the "omnishop:open" payload
// ({ player, shop, handled }): Shop is the shop's DB row
// name (or its row id as a decimal string); Handled reports
// the shop opened.
type OmnishopOpenRequest struct {
	Player  *Player
	Shop    string
	Handled bool
}

// OmnishopCurrencyRequest is the "omnishop:currency" query
// ({ player, shop, currency, itemId, balance, set }): the
// currency's owner answers Balance and Set. ItemID is the
// currency's obj (-1 when it has none). InventoryCost, when
// set, reports how many ItemID leave the inventory when
// that much currency is spent (a mixed wallet);
// RefundItemID is the inventory item a refund pays in
// (-1/0 when none).
type OmnishopCurrencyRequest struct {
	Player        *Player
	Shop          string
	Currency      int
	ItemID        int
	Balance       int
	Set           func(int)
	InventoryCost func(amount int) int
	RefundItemID  int
}

// OmnishopDescribeRequest is the "omnishop:describe" query
// ({ player, shop, stock, description }): the info panel's
// text for one stock row.
type OmnishopDescribeRequest struct {
	Player      *Player
	Shop        string
	Stock       string
	Description string
}

// OmnishopCanBuyRequest is the "omnishop:can-buy" query
// ({ player, shop, stock, itemId, cancel, unlock }): before
// each unit is paid for; Cancel refuses it, Unlock says it
// takes no inventory space.
type OmnishopCanBuyRequest struct {
	Player *Player
	Shop   string
	Stock  string
	ItemID int
	Cancel bool
	Unlock bool
}

// OmnishopPurchaseRequest is the "omnishop:purchase" emit
// ({ player, shop, stock, itemId, handled }): once a unit
// is paid for; Handled means the owner gave something else
// (an unlock), so no item is handed over.
type OmnishopPurchaseRequest struct {
	Player  *Player
	Shop    string
	Stock   string
	ItemID  int
	Handled bool
}

// OmnishopUnitsRequest is the "omnishop:units" query
// ({ player, shop, stock, single }): a
// transaction-multiplier-0 row buys one unit an order; its
// owner sets Single false where live buys the clicked
// amount.
type OmnishopUnitsRequest struct {
	Player *Player
	Shop   string
	Stock  string
	Single bool
}

// OmnishopCanSellRequest is the "omnishop:can-sell" query
// ({ player, shop, stock, itemId, cancel }): the owner can
// refuse a sale.
type OmnishopCanSellRequest struct {
	Player *Player
	Shop   string
	Stock  string
	ItemID int
	Cancel bool
}

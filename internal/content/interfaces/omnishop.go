package interfaces

import (
	"strconv"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Omnishop (Omnishop.plugin.js, 513 lines): Jagex's shared
// reward shop (819 + side 806), drawn by the client from
// the cache DB tables (39 shop, 40 stock, 41 currency).
// The server opens it, keeps the selection varps and
// balances right, and does the buying and selling; shops
// plug in through the omnishop:* custom events (payloads
// in game/omnishop_events.go). Component and varp ids
// resolve by gameval name through the cache definitions;
// unresolved, the shop does not open (fail-closed).

const (
	omnishopMain         = 819
	omnishopSide         = 806
	omnishopMainModal    = (161 << 16) | 16
	omnishopSideModal    = (161 << 16) | 74
	omnishopSideType     = 3
	omnishopShopAttr     = "omnishop:shop"
	omnishopListPerEntry = 12
	omnishopQuantityEnum = 5844
	omnishopInheritRate  = -2147483648
)

var omnishopQuantities = []int{1, 5, 10, 50}

const (
	omnishopScriptBackground = 917
	omnishopScriptMainInit   = 7140
	omnishopScriptSideInit   = 7246
	omnishopScriptInfoUpdate = 9772
	omnishopScriptRedraw     = 501
	omnishopScriptSideSetup  = 7253
	omnishopScriptSideClose  = 7256
	omnishopEventOps         = (1 << 1) | (1 << 2) | (1 << 3) | (1 << 4) | (1 << 5) | (1 << 6) | (1 << 10)
	omnishopEventSideOps     = omnishopEventOps | (1 << 17) | (1 << 20)
	omnishopFirstQuantityOp  = 2
	omnishopExamineOp        = 10
	omnishopMsgRestricted    = "You cannot buy any more of that item."
	omnishopMsgNoSpace       = "You don't have enough inventory space."
	omnishopMsgNotSellable   = "You can't sell that item to this shop."
	omnishopMsgUltimate      = "Ultimate Ironmen can't buy that."
	omnishopTableShop        = "omnishop_shop_data"
	omnishopTableStock       = "omnishop_stock_data"
	omnishopTableCurrency    = "omnishop_currency_data"
	omnishopVarpSelected     = "omnishop_selected_id"
	omnishopVarpSideSelected = "omnishop_selected_side_id"
	omnishopVarpLastShop     = "omnishop_lastshop"
	omnishopCompList         = "omnishop_main:list"
	omnishopCompRequestInfo  = "omnishop_main:trigger_request_info"
	omnishopCompSideItems    = "omnishop_side:items"
	omnishopCompSideInfo     = "omnishop_side:info_layer"
	omnishopCompSideClose    = "omnishop_side:info_close"
)

var (
	omnishopCompBuy  = []string{"omnishop_main:button_1", "omnishop_main:button_2", "omnishop_main:button_3", "omnishop_main:button_4"}
	omnishopCompSell = []string{"omnishop_side:button_1", "omnishop_side:button_2", "omnishop_side:button_3", "omnishop_side:button_4"}
)

// omnishopSource is the cache surface the shop reads.
type omnishopSource interface {
	dbRowID(name string) (int, bool)
	dbRowName(id int) string
	dbRow(id int) *cache.DbRowType
	dbColumn(table, column string) int
	enumValue(enumID, key int) (int, bool)
	varpID(name string) (int, bool)
	componentID(name string) (int, bool)
}

type cacheOmnishopSource struct{ defs *cache.CacheDefinitions }

func (c cacheOmnishopSource) dbRowID(name string) (int, bool) {
	id, ok, err := c.defs.GetDbRowId(name)
	return id, err == nil && ok
}

func (c cacheOmnishopSource) dbRowName(id int) string {
	name, ok, err := c.defs.GetDbRowName(id)
	if err != nil || !ok {
		return ""
	}
	return name
}

func (c cacheOmnishopSource) dbRow(id int) *cache.DbRowType {
	row, err := c.defs.GetDbRow(id)
	if err != nil {
		return nil
	}
	return row
}

func (c cacheOmnishopSource) dbColumn(table, column string) int {
	tableID, ok, err := c.defs.GetDbTableId(table)
	if err != nil || !ok {
		return -1
	}
	id, ok, err := c.defs.GetDbColumn(tableID, column)
	if err != nil || !ok {
		return -1
	}
	return id
}

func (c cacheOmnishopSource) enumValue(enumID, key int) (int, bool) {
	values, err := c.defs.GetEnumValues(enumID)
	if err != nil {
		return 0, false
	}
	value, ok := attrInt(values[key])
	return value, ok
}

func (c cacheOmnishopSource) varpID(name string) (int, bool) {
	id, ok, err := c.defs.GetVarpId(name)
	return id, err == nil && ok
}

func (c cacheOmnishopSource) componentID(name string) (int, bool) {
	id, ok, err := c.defs.GetComponentId(name)
	return id, err == nil && ok
}

func (s *state) omnishopVarpID(name string) (int, bool) {
	if source := s.omnishopCache(); source != nil {
		return source.varpID(name)
	}
	return s.varpID(name)
}

func (s *state) omnishopComponentID(name string) (int, bool) {
	if source := s.omnishopCache(); source != nil {
		return source.componentID(name)
	}
	return s.componentID(name)
}

func (s *state) omnishopCache() omnishopSource {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.omnishopSource != nil {
		return s.omnishopSource
	}
	if s.defs == nil {
		return nil
	}
	return cacheOmnishopSource{defs: s.defs}
}

type omnishopCost struct {
	currency int
	amount   int
	refund   int
}

type omnishopStock struct {
	index       int
	row         int
	itemID      int
	costs       []omnishopCost
	restricted  bool
	restrictedU bool
	single      bool
	amount      int
	maxPurchase int
	buyable     bool
	sellable    bool
	noted       bool
}

type omnishopShop struct {
	row        int
	name       string
	stock      []*omnishopStock
	quantities []int
}

func omnishopValues(source omnishopSource, row *cache.DbRowType, table, name string) []any {
	if row == nil {
		return nil
	}
	column := source.dbColumn(table, name)
	if column < 0 {
		return nil
	}
	return row.Column(column)
}

func omnishopInt(source omnishopSource, row *cache.DbRowType, table, name string, fallback int) int {
	if row == nil {
		return fallback
	}
	column := source.dbColumn(table, name)
	if column < 0 {
		return fallback
	}
	return row.Int(column, fallback)
}

func omnishopCostRate(source omnishopSource, shop, stock *cache.DbRowType, buying bool) int {
	suffix, fallback := "sell", 400
	if buying {
		suffix, fallback = "buy", 1000
	}
	override := omnishopInt(source, stock, omnishopTableStock,
		"omnishop_stock_cost_mod_"+suffix, omnishopInheritRate)
	rate := override
	if override == omnishopInheritRate {
		rate = omnishopInt(source, shop, omnishopTableShop,
			"omnishop_shop_cost_mod_"+suffix, fallback)
	}
	if rate < 100 {
		rate = 100
	}
	return rate
}

func omnishopBuyQuantities(source omnishopSource, row *cache.DbRowType) []int {
	out := make([]int, len(omnishopQuantities))
	for index, fallback := range omnishopQuantities {
		out[index] = fallback
		code := omnishopInt(source, row, omnishopTableShop,
			"omnishop_buy_q"+strconv.Itoa(index+1), -1)
		if code > 0 {
			if amount, ok := source.enumValue(omnishopQuantityEnum, code); ok && amount > 0 {
				out[index] = amount
			}
		}
	}
	return out
}

// omnishopShopOf reads a shop row once (cached).
func (s *state) omnishopShopOf(rowID int) *omnishopShop {
	s.mu.Lock()
	cached := s.omnishopShops[rowID]
	s.mu.Unlock()
	if cached != nil {
		return cached
	}
	source := s.omnishopCache()
	if source == nil {
		return nil
	}
	row := source.dbRow(rowID)
	if row == nil {
		return nil
	}
	shop := &omnishopShop{
		row: rowID, name: source.dbRowName(rowID),
		quantities: omnishopBuyQuantities(source, row),
	}
	for index, rawID := range omnishopValues(source, row, omnishopTableShop, "omnishop_shop_stock") {
		stockID, _ := attrInt(rawID)
		stockRow := source.dbRow(stockID)
		entry := &omnishopStock{index: index, row: stockID}
		cost := omnishopValues(source, stockRow, omnishopTableStock, "omnishop_stock_cost")
		for i := 0; i+1 < len(cost); i += 2 {
			currency, _ := attrInt(cost[i])
			base, _ := attrInt(cost[i+1])
			amount := base * omnishopCostRate(source, row, stockRow, true) / 1000
			if base > 0 && amount < 1 {
				amount = 1
			}
			if amount < 0 {
				amount = 0
			}
			entry.costs = append(entry.costs, omnishopCost{
				currency: currency, amount: amount,
				refund: base * omnishopCostRate(source, row, stockRow, false) / 1000,
			})
		}
		entry.itemID = omnishopInt(source, stockRow, omnishopTableStock, "omnishop_stock_obj", -1)
		entry.restricted = omnishopInt(source, stockRow, omnishopTableStock, "omnishop_stock_restricted", 0) == 1 ||
			omnishopInt(source, stockRow, omnishopTableStock, "omnishop_stock_restricted_category", 0) > 0
		entry.restrictedU = omnishopInt(source, stockRow, omnishopTableStock, "omnishop_stock_restricted_uim", 0) == 1
		multiplier := omnishopInt(source, stockRow, omnishopTableStock, "omnishop_stock_transaction_multiplier", 1)
		entry.single = multiplier == 0
		entry.amount = multiplier
		if entry.amount < 1 {
			entry.amount = 1
		}
		entry.maxPurchase = omnishopInt(source, stockRow, omnishopTableStock, "omnishop_stock_max_purchase", 0)
		viewOnly := omnishopInt(source, stockRow, omnishopTableStock, "omnishop_stock_view_only", 0) == 1
		entry.buyable = omnishopInt(source, stockRow, omnishopTableStock, "omnishop_stock_buyable", 1) == 1 && !viewOnly
		entry.sellable = omnishopInt(source, stockRow, omnishopTableStock, "omnishop_stock_sellable", 0) == 1 && !viewOnly
		entry.noted = omnishopInt(source, stockRow, omnishopTableStock, "omnishop_stock_sold_noted", 0) == 1
		shop.stock = append(shop.stock, entry)
	}
	s.mu.Lock()
	s.omnishopShops[rowID] = shop
	s.mu.Unlock()
	return shop
}

func (s *state) omnishopCurrencyName(currency int) string {
	source := s.omnishopCache()
	if source == nil {
		return ""
	}
	row := source.dbRow(currency)
	values := omnishopValues(source, row, omnishopTableCurrency, "omnishop_currency_name_plural")
	if len(values) > 0 {
		if name, ok := values[0].(string); ok {
			return name
		}
	}
	return ""
}

func (s *state) omnishopCurrencyObj(currency int) int {
	source := s.omnishopCache()
	if source == nil {
		return -1
	}
	return omnishopInt(source, source.dbRow(currency), omnishopTableCurrency, "omnishop_currency_obj", -1)
}

type omnishopWallet struct {
	balance       int
	set           func(int)
	itemID        int // inventory item form, -1 when claimed/none
	paymentItemID int
	inventoryCost func(int) int
	refundItemID  int
}

// omnishopWalletOf is wallet(): the owner's claimed
// currency, else the obj item in the inventory, else nil.
func (s *state) omnishopWalletOf(p *game.Player, shop *omnishopShop, currency int) *omnishopWallet {
	obj := s.omnishopCurrencyObj(currency)
	itemID := -1
	if obj > 0 {
		itemID = obj
	}
	request := &game.OmnishopCurrencyRequest{
		Player: p, Shop: shop.name, Currency: currency, ItemID: itemID, RefundItemID: -1,
	}
	s.emit("omnishop:currency", request)
	if request.Set != nil {
		refund := request.RefundItemID
		if refund <= 0 {
			refund = -1
		}
		return &omnishopWallet{
			balance: request.Balance, set: request.Set,
			paymentItemID: obj, inventoryCost: request.InventoryCost,
			refundItemID: refund,
		}
	}
	if obj > 0 {
		inventory := p.Inventory()
		return &omnishopWallet{
			itemID: obj, balance: inventory.GetAmount(obj),
			set: func(value int) {
				delta := value - inventory.GetAmount(obj)
				if delta < 0 {
					inventory.Delete(obj, -delta)
				} else if delta > 0 {
					inventory.Adds(obj, delta)
				}
				inventory.RefreshItems()
			},
		}
	}
	return nil
}

func (s *state) omnishopDescription(p *game.Player, shop *omnishopShop, entry *omnishopStock) string {
	source := s.omnishopCache()
	stockName := ""
	if source != nil {
		stockName = source.dbRowName(entry.row)
	}
	request := &game.OmnishopDescribeRequest{Player: p, Shop: shop.name, Stock: stockName}
	s.emit("omnishop:describe", request)
	return request.Description
}

func (s *state) omnishopOpenShop(p *game.Player, name string) bool {
	source := s.omnishopCache()
	if source == nil || p == nil {
		return false
	}
	rowID, ok := source.dbRowID(name)
	if !ok {
		if numeric, err := strconv.Atoi(name); err == nil {
			rowID, ok = numeric, true
		}
	}
	if !ok {
		return false
	}
	shop := s.omnishopShopOf(rowID)
	if shop == nil {
		return false
	}
	lastShop, ok1 := s.omnishopVarpID(omnishopVarpLastShop)
	selected, ok2 := s.omnishopVarpID(omnishopVarpSelected)
	sideSelected, ok3 := s.omnishopVarpID(omnishopVarpSideSelected)
	list, ok4 := s.omnishopComponentID(omnishopCompList)
	sideItems, ok5 := s.omnishopComponentID(omnishopCompSideItems)
	sideInfo, ok6 := s.omnishopComponentID(omnishopCompSideInfo)
	if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6) {
		return false
	}
	sender := senderOf(p)
	if sender == nil {
		return false
	}
	p.SetAttribute(omnishopShopAttr, shop.row)
	sender.SendVarp(lastShop, shop.row)
	sender.SendVarp(selected, -1)
	sender.SendVarp(sideSelected, -1)
	sendWidgetInts(p, omnishopScriptBackground, -1, -3)
	p.SetInterfaceId(omnishopMain)
	sender.SendSubInterface(omnishopMainModal, omnishopMain, 0)
	sender.SendSubInterface(omnishopSideModal, omnishopSide, omnishopSideType)
	sendWidgetInts(p, omnishopScriptMainInit, shop.row, -1, -1)
	sendWidgetInts(p, omnishopScriptSideInit, shop.row)
	sender.SendInterfaceFlagsRange(list, 0, len(shop.stock)*omnishopListPerEntry, omnishopEventOps)
	sender.SendInterfaceFlagsRange(sideItems, 0, 28, omnishopEventSideOps)
	sender.SendInterfaceFlagsRange(sideInfo, 0, 0, 1<<1)
	return true
}

func (s *state) omnishopOpenFor(p *game.Player) *omnishopShop {
	if p == nil || p.GetInterfaceId() != omnishopMain {
		return nil
	}
	rowID, ok := attrInt(p.GetAttribute(omnishopShopAttr))
	if !ok {
		return nil
	}
	return s.omnishopShopOf(rowID)
}

func (s *state) omnishopIsUltimate(p *game.Player) bool {
	query := map[string]any{"player": p, "mode": "none"}
	s.emit("ironman:mode", query)
	return query["mode"] == "ultimate"
}

func omnishopOwns(p *game.Player, itemID int) bool {
	if p.Inventory().Contains(itemID) || p.Equipment().Contains(itemID) {
		return true
	}
	for _, bank := range bankSpaceTabs(p) {
		if bank.Contains(itemID) {
			return true
		}
	}
	return false
}

func omnishopRedraw(p *game.Player, shop *omnishopShop) {
	for i := 0; i < 3; i++ {
		sendWidgetInts(p, omnishopScriptRedraw, shop.row)
	}
}

// omnishopPreview is a copy of the inventory for space
// checks (new Inventory(player).setItems(copied)).
func omnishopPreview(p *game.Player) *game.Inventory {
	preview := game.NewInventory(p)
	preview.SetItems(p.Inventory().Items())
	return preview
}

func (s *state) omnishopStockName(entry *omnishopStock) string {
	if source := s.omnishopCache(); source != nil {
		return source.dbRowName(entry.row)
	}
	return ""
}

// omnishopBuyOne: one unit — checks, payment, item. False
// stops the rest of the order.
func (s *state) omnishopBuyOne(p *game.Player, shop *omnishopShop, entry *omnishopStock) bool {
	if !entry.buyable {
		return false
	}
	if entry.restrictedU && s.omnishopIsUltimate(p) {
		p.SendMessage(omnishopMsgUltimate)
		return false
	}
	if entry.restricted && omnishopOwns(p, entry.itemID) {
		p.SendMessage(omnishopMsgRestricted)
		return false
	}
	stockName := s.omnishopStockName(entry)
	check := &game.OmnishopCanBuyRequest{
		Player: p, Shop: shop.name, Stock: stockName, ItemID: entry.itemID}
	s.emit("omnishop:can-buy", check)
	if check.Cancel {
		return false
	}
	type payment struct {
		cost   omnishopCost
		wallet *omnishopWallet
	}
	payments := []payment{}
	for _, cost := range entry.costs {
		if cost.amount <= 0 {
			continue
		}
		wallet := s.omnishopWalletOf(p, shop, cost.currency)
		if wallet == nil || wallet.balance < cost.amount {
			p.SendMessage("You don't have enough " + s.omnishopCurrencyName(cost.currency) + ".")
			return false
		}
		payments = append(payments, payment{cost, wallet})
	}
	itemID := entry.itemID
	if entry.noted {
		if source := p.ItemDefinitions(); source != nil {
			if notes, ok := source.(interface{ NoteID(id int) int }); ok {
				if noteID := notes.NoteID(entry.itemID); noteID > 0 {
					itemID = noteID
				}
			}
		}
	}
	inventory := p.Inventory()
	if !check.Unlock {
		preview := omnishopPreview(p)
		for _, pay := range payments {
			if pay.wallet.inventoryCost != nil {
				if pay.wallet.paymentItemID > 0 {
					preview.Deleted(pay.wallet.paymentItemID, pay.wallet.inventoryCost(pay.cost.amount), false)
				}
			} else if pay.wallet.itemID > 0 {
				preview.Deleted(pay.wallet.itemID, pay.cost.amount, false)
			}
		}
		if preview.GetAddableAmount(game.NewItem(itemID, entry.amount)) < entry.amount {
			p.SendMessage(omnishopMsgNoSpace)
			return false
		}
	}
	for _, pay := range payments {
		pay.wallet.set(pay.wallet.balance - pay.cost.amount)
	}
	request := &game.OmnishopPurchaseRequest{
		Player: p, Shop: shop.name, Stock: stockName, ItemID: entry.itemID}
	s.emit("omnishop:purchase", request)
	if !request.Handled {
		inventory.Adds(itemID, entry.amount)
		inventory.RefreshItems()
		s.emit("collection-log:obtain", map[string]any{
			"player": p, "itemId": entry.itemID, "amount": entry.amount})
	}
	// A purchase handler may have closed the shop.
	if s.omnishopOpenFor(p) != nil {
		omnishopRedraw(p, shop)
	}
	return true
}

func (s *state) omnishopBuy(p *game.Player, shop *omnishopShop, entry *omnishopStock, quantity int) {
	units := quantity
	if entry.single {
		request := &game.OmnishopUnitsRequest{
			Player: p, Shop: shop.name, Stock: s.omnishopStockName(entry), Single: true}
		s.emit("omnishop:units", request)
		if request.Single {
			units = 1
		}
	} else if entry.maxPurchase > 0 && quantity > entry.maxPurchase {
		units = entry.maxPurchase
	}
	for unit := 0; unit < units; unit++ {
		if !s.omnishopBuyOne(p, shop, entry) {
			break
		}
	}
	s.emit("persistence:save", map[string]any{"player": p, "reason": "omnishop"})
}

func (s *state) omnishopSelect(p *game.Player, entry *omnishopStock) {
	if selected, ok := s.omnishopVarpID(omnishopVarpSelected); ok {
		if sender := senderOf(p); sender != nil {
			sender.SendVarp(selected, entry.index)
		}
	}
}

// omnishopTriggerInts decodes if_triggeroplocal arguments:
// ints as zigzag varints.
func omnishopTriggerInts(argsData []byte) []int {
	ints := []int{}
	value, shift := 0, 0
	for _, b := range argsData {
		value |= int(b&0x7f) << shift
		shift += 7
		if b&0x80 != 0 {
			continue
		}
		ints = append(ints, (value>>1)^-(value&1))
		value, shift = 0, 0
	}
	return ints
}

func (s *state) omnishopRequestInfo(event *plugins.InterfaceActionClickEvent) bool {
	if !event.ScriptTrigger {
		return true
	}
	shop := s.omnishopOpenFor(event.Player)
	ints := omnishopTriggerInts(event.ArgsData)
	if shop == nil || len(ints) < 2 || shop.row != ints[0] ||
		ints[1] < 0 || ints[1] >= len(shop.stock) {
		return true
	}
	entry := shop.stock[ints[1]]
	if sender := senderOf(event.Player); sender != nil {
		sender.SendWidgetScript(omnishopScriptInfoUpdate, []protocol.ScriptArg{
			protocol.ScriptArgInt(shop.row),
			protocol.ScriptArgInt(-1),
			protocol.ScriptArgInt(entry.index),
			protocol.ScriptArgString(s.omnishopDescription(event.Player, shop, entry)),
			protocol.ScriptArgInt(1),
			protocol.ScriptArgInt(0),
			protocol.ScriptArgInt(1),
		})
	}
	return true
}

func omnishopExamine(p *game.Player, itemID int) {
	if source := p.ItemDefinitions(); source != nil {
		if examines, ok := source.(interface{ ItemExamine(id int) string }); ok {
			if text := examines.ItemExamine(itemID); text != "" {
				p.SendMessage(text)
			}
		}
	}
}

func (s *state) omnishopClickList(event *plugins.InterfaceActionClickEvent) bool {
	shop := s.omnishopOpenFor(event.Player)
	if shop == nil || !event.HasSlot {
		return true
	}
	index := event.Slot / omnishopListPerEntry
	if index < 0 || index >= len(shop.stock) {
		return true
	}
	entry := shop.stock[index]
	switch {
	case event.Action == 1:
		s.omnishopSelect(event.Player, entry)
	case event.Action == omnishopExamineOp:
		omnishopExamine(event.Player, entry.itemID)
	default:
		if quantity := event.Action - omnishopFirstQuantityOp; quantity >= 0 &&
			quantity < len(shop.quantities) {
			s.omnishopBuy(event.Player, shop, entry, shop.quantities[quantity])
		}
	}
	return true
}

func (s *state) omnishopClickBuy(event *plugins.InterfaceActionClickEvent) bool {
	shop := s.omnishopOpenFor(event.Player)
	if shop == nil {
		return true
	}
	index := -1
	for i, name := range omnishopCompBuy {
		if id, ok := s.omnishopComponentID(name); ok && id == event.ButtonID {
			index = i
		}
	}
	selected, ok := s.omnishopVarpID(omnishopVarpSelected)
	if index < 0 || !ok {
		return true
	}
	sender := senderOf(event.Player)
	if sender == nil {
		return true
	}
	entryIndex := sender.GetVarp(selected)
	if entryIndex >= 0 && entryIndex < len(shop.stock) {
		s.omnishopBuy(event.Player, shop, shop.stock[entryIndex], shop.quantities[index])
	}
	return true
}

func omnishopStockFor(shop *omnishopShop, itemID int) *omnishopStock {
	for _, entry := range shop.stock {
		if entry.itemID == itemID && entry.sellable {
			return entry
		}
	}
	for _, entry := range shop.stock {
		if entry.itemID == itemID {
			return entry
		}
	}
	return nil
}

func (s *state) omnishopCanSell(p *game.Player, shop *omnishopShop, entry *omnishopStock) bool {
	if entry == nil || !entry.sellable {
		return false
	}
	request := &game.OmnishopCanSellRequest{
		Player: p, Shop: shop.name, Stock: s.omnishopStockName(entry), ItemID: entry.itemID}
	s.emit("omnishop:can-sell", request)
	return !request.Cancel
}

func (s *state) omnishopSell(p *game.Player, shop *omnishopShop, slot, quantity int) {
	inventory := p.Inventory()
	if slot < 0 || slot >= inventory.Capacity() {
		p.SendMessage(omnishopMsgNotSellable)
		return
	}
	item := inventory.ItemAt(slot)
	entry := omnishopStockFor(shop, item.ID())
	if !s.omnishopCanSell(p, shop, entry) {
		p.SendMessage(omnishopMsgNotSellable)
		return
	}
	for unit := 0; unit < quantity && inventory.ItemAt(slot).ID() == entry.itemID; unit++ {
		type payment struct {
			cost   omnishopCost
			wallet *omnishopWallet
		}
		payments := []payment{}
		for _, cost := range entry.costs {
			if cost.refund > 0 {
				payments = append(payments, payment{cost, s.omnishopWalletOf(p, shop, cost.currency)})
			}
		}
		preview := omnishopPreview(p)
		preview.DeleteAtSlot(slot, 1, false)
		fits := true
		for _, pay := range payments {
			refundID := -1
			if pay.wallet != nil {
				if pay.wallet.itemID > 0 {
					refundID = pay.wallet.itemID
				} else {
					refundID = pay.wallet.refundItemID
				}
			}
			if pay.wallet == nil ||
				(refundID > 0 && preview.GetAddableAmount(game.NewItem(refundID, pay.cost.refund)) < pay.cost.refund) {
				fits = false
				break
			}
			if refundID > 0 {
				preview.Add(game.NewItem(refundID, pay.cost.refund), false)
			}
		}
		if !fits {
			p.SendMessage(omnishopMsgNoSpace)
			break
		}
		inventory.DeleteAtSlot(slot, 1, true)
		for _, pay := range payments {
			pay.wallet.set(pay.wallet.balance + pay.cost.refund)
		}
		omnishopRedraw(p, shop)
	}
	inventory.RefreshItems()
	sendWidgetInts(p, omnishopScriptSideClose)
	s.emit("persistence:save", map[string]any{"player": p, "reason": "omnishop"})
}

func (s *state) omnishopSelectSide(p *game.Player, shop *omnishopShop, slot int) {
	if slot < 0 || slot >= p.Inventory().Capacity() {
		return
	}
	item := p.Inventory().ItemAt(slot)
	if item.ID() <= 0 {
		return
	}
	entry := omnishopStockFor(shop, item.ID())
	sender := senderOf(p)
	if sender == nil {
		return
	}
	if sideSelected, ok := s.omnishopVarpID(omnishopVarpSideSelected); ok {
		sender.SendVarp(sideSelected, slot)
	}
	sellable := -1
	if s.omnishopCanSell(p, shop, entry) {
		sellable = 1
	}
	entryIndex := -1
	description := ""
	if entry != nil {
		entryIndex = entry.index
		description = s.omnishopDescription(p, shop, entry)
	} else if source := p.ItemDefinitions(); source != nil {
		if examines, ok := source.(interface{ ItemExamine(id int) string }); ok {
			description = examines.ItemExamine(item.ID())
		}
	}
	sender.SendWidgetScript(omnishopScriptSideSetup, []protocol.ScriptArg{
		protocol.ScriptArgInt(slot),
		protocol.ScriptArgInt(shop.row),
		protocol.ScriptArgInt(1),
		protocol.ScriptArgInt(0),
		protocol.ScriptArgInt(sellable),
		protocol.ScriptArgInt(entryIndex),
		protocol.ScriptArgString(description),
	})
}

func (s *state) omnishopClickSide(event *plugins.InterfaceActionClickEvent) bool {
	shop := s.omnishopOpenFor(event.Player)
	if shop == nil || !event.HasSlot {
		return true
	}
	slot := event.Slot
	switch {
	case event.Action == 1:
		s.omnishopSelectSide(event.Player, shop, slot)
	case event.Action == omnishopExamineOp:
		if slot >= 0 && slot < event.Player.Inventory().Capacity() {
			omnishopExamine(event.Player, event.Player.Inventory().ItemAt(slot).ID())
		}
	default:
		if quantity := event.Action - omnishopFirstQuantityOp; quantity >= 0 &&
			quantity < len(omnishopQuantities) {
			s.omnishopSell(event.Player, shop, slot, omnishopQuantities[quantity])
		}
	}
	return true
}

func (s *state) omnishopClickSell(event *plugins.InterfaceActionClickEvent) bool {
	shop := s.omnishopOpenFor(event.Player)
	if shop == nil {
		return true
	}
	index := -1
	for i, name := range omnishopCompSell {
		if id, ok := s.omnishopComponentID(name); ok && id == event.ButtonID {
			index = i
		}
	}
	sideSelected, ok := s.omnishopVarpID(omnishopVarpSideSelected)
	sender := senderOf(event.Player)
	if index < 0 || !ok || sender == nil {
		return true
	}
	slot := sender.GetVarp(sideSelected)
	if slot < 0 {
		return true
	}
	s.omnishopSell(event.Player, shop, slot, omnishopQuantities[index])
	sender.SendVarp(sideSelected, -1)
	return true
}

// OmnishopPlugin is the Omnishop entry. Button components
// resolve by gameval name at register time (they move
// between revisions); with no cache definitions installed
// the click legs stay unregistered and open fails closed.
var OmnishopPlugin = plugins.Plugin{
	Name:        "Omnishop",
	Description: "Opens Jagex's shared reward shop interface from the cache's shop data, tracks currency balances and handles buying and selling for other plugins' shops.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnCustomEvent("omnishop:open", func(payload any) {
			request, ok := payload.(*game.OmnishopOpenRequest)
			if !ok || request == nil || request.Handled || request.Player == nil {
				return
			}
			request.Handled = shared.omnishopOpenShop(request.Player, request.Shop)
		})
		register := func(names []string, handler plugins.InterfaceActionButtonHandler) {
			ids := []int{}
			for _, name := range names {
				if id, ok := shared.omnishopComponentID(name); ok {
					ids = append(ids, id)
				}
			}
			if len(ids) > 0 {
				api.OnInterfaceActionButton(ids, handler)
			}
		}
		register([]string{omnishopCompList}, shared.omnishopClickList)
		register([]string{omnishopCompRequestInfo}, shared.omnishopRequestInfo)
		register(omnishopCompBuy, shared.omnishopClickBuy)
		register([]string{omnishopCompSideItems}, shared.omnishopClickSide)
		register(omnishopCompSell, shared.omnishopClickSell)
		register([]string{omnishopCompSideClose}, func(event *plugins.InterfaceActionClickEvent) bool {
			if sideSelected, ok := shared.omnishopVarpID(omnishopVarpSideSelected); ok {
				if sender := senderOf(event.Player); sender != nil {
					sender.SendVarp(sideSelected, -1)
				}
			}
			return true
		})
	},
}

// The Boat Emporium (BoatShop.Sailing.js): buying a boat
// from a shipwright. Upstream it plugs into the omnishop
// (interface 819) through custom events; the Go server has
// no omnishop engine yet, so the handlers are registered
// for it and opening the shop falls back to a chatbox menu
// over the same cache stock, paying the same costs and
// delivering the same way.
package sailing

import (
	"fmt"
	"strings"

	"tsps-go/internal/cache"
	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

const (
	boatShopName       = "sailing_boat_shop"
	soundBoatDelivered = 2114
)

// slotLevels is how many boats a Sailing level can own
// (BoatShop.Sailing.js:26).
var slotLevels = []int{1, 15, 50, 78, 91}

// omnishopOpenRequest is the "omnishop:open" emit; an
// omnishop engine answers Handled. Unanswered, the shop
// falls back to the chatbox menu.
type omnishopOpenRequest struct {
	Player  *game.Player
	Shop    string
	Handled bool
}

// omnishopDescribeRequest is the "omnishop:describe" query.
type omnishopDescribeRequest struct {
	Player      *game.Player
	Shop        string
	Stock       string
	Description string
}

// omnishopCanBuyRequest is the "omnishop:can-buy" query.
type omnishopCanBuyRequest struct {
	Player *game.Player
	Shop   string
	Stock  string
	ItemID int
	Cancel bool
	Unlock bool
}

// omnishopPurchaseRequest is the "omnishop:purchase" emit.
type omnishopPurchaseRequest struct {
	Player  *game.Player
	Shop    string
	Stock   string
	ItemID  int
	Handled bool
}

// boatShopStock is one boat for sale, read from the
// omnishop cache tables (the Omnishop.plugin.js shopOf
// reading): the deed item, the boat type row it describes,
// and its costs.
type boatShopStock struct {
	name      string
	deedID    int
	boatRowID int
	costs     []boatShopCost
}

type boatShopCost struct {
	itemID int
	amount int
	name   string
}

// buyingAt remembers which dock a player is buying at
// (BoatShop.Sailing.js buyingAt).
var buyingAt = map[*game.Player]*PortRow{}

// boatShopStocks reads the boat shop's stock from the
// cache: shop row sailing_boat_shop (table 39), its stock
// rows (table 40), each describing a boat type row.
func (s *shared) boatShopStocks() []boatShopStock {
	if !s.ready() || s.tables.defs == nil {
		return nil
	}
	defs := s.tables.defs
	shopRowID, ok, err := defs.GetDbRowId(boatShopName)
	if err != nil || !ok {
		return nil
	}
	shopRow := s.tables.dbRow(shopRowID)
	if shopRow == nil {
		return nil
	}
	shopCol := func(name string) int {
		if id, ok, err := defs.GetDbColumn(39, name); err == nil && ok {
			return id
		}
		return -1
	}
	stockCol := func(name string) int {
		if id, ok, err := defs.GetDbColumn(40, name); err == nil && ok {
			return id
		}
		return -1
	}
	currencyCol := func(name string) int {
		if id, ok, err := defs.GetDbColumn(41, name); err == nil && ok {
			return id
		}
		return -1
	}
	rate := func(stock *cache.DbRowType, suffix string, fallback int) int {
		override := stock.Int(stockCol("omnishop_stock_cost_mod_"+suffix), -2147483648)
		if override != -2147483648 {
			return maxInt(100, override)
		}
		return maxInt(100, shopRow.Int(shopCol("omnishop_shop_cost_mod_"+suffix), fallback))
	}
	var stocks []boatShopStock
	for _, value := range shopRow.Column(shopCol("omnishop_shop_stock")) {
		stockID, ok := dbValueInt(value)
		if !ok {
			continue
		}
		stockRow := s.tables.dbRow(stockID)
		if stockRow == nil {
			continue
		}
		stockName, _, _ := defs.GetDbRowName(stockID)
		stock := boatShopStock{
			name:      stockName,
			deedID:    stockRow.Int(stockCol("omnishop_stock_obj"), -1),
			boatRowID: stockRow.Int(stockCol("omnishop_stock_description_dynamic"), -1),
		}
		cost := stockRow.Column(stockCol("omnishop_stock_cost"))
		buyRate := rate(stockRow, "buy", 1000)
		for i := 0; i+1 < len(cost); i += 2 {
			currencyID, okCurrency := dbValueInt(cost[i])
			amount, okAmount := dbValueInt(cost[i+1])
			if !okCurrency || !okAmount {
				continue
			}
			price := amount * buyRate / 1000
			if amount > 0 && price < 1 {
				price = 1
			}
			currencyRow := s.tables.dbRow(currencyID)
			if currencyRow == nil {
				continue
			}
			stock.costs = append(stock.costs, boatShopCost{
				itemID: currencyRow.Int(currencyCol("omnishop_currency_obj"), -1),
				amount: price,
				name:   currencyRow.String(currencyCol("omnishop_currency_name_plural")),
			})
		}
		stocks = append(stocks, stock)
	}
	return stocks
}

func dbValueInt(value any) (int, bool) {
	switch typed := value.(type) {
	case int:
		return typed, true
	case int32:
		return int(typed), true
	case int64:
		return int(typed), true
	case float64:
		return int(typed), true
	}
	return 0, false
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// boatForStock returns the boat type a stock row describes
// (BoatShop.Sailing.js boatOf): its
// omnishop_stock_description_dynamic is the boat's row in
// the boat type table (166), which is the type's
// sidepanelBoatType.
func (s *shared) boatForStock(stock string) (*BoatTypeRow, bool) {
	if !s.ready() || s.tables.defs == nil || stock == "" {
		return nil, false
	}
	stockRowID, ok, err := s.tables.defs.GetDbRowId(stock)
	if err != nil || !ok {
		return nil, false
	}
	stockRow := s.tables.dbRow(stockRowID)
	if stockRow == nil {
		return nil, false
	}
	column, ok, err := s.tables.defs.GetDbColumn(40, "omnishop_stock_description_dynamic")
	if err != nil || !ok {
		return nil, false
	}
	boatRowID := stockRow.Int(column, -1)
	if s.tables.dbRow(boatRowID) == nil {
		return nil, false
	}
	for i := range s.tables.Boats {
		if s.tables.Boats[i].SidepanelBoatType == boatRowID {
			return &s.tables.Boats[i], true
		}
	}
	return nil, false
}

// boatRowField reads a boat type row's db field as an int
// (BoatShop.Sailing.js int(row, name, 0)).
func (s *shared) boatRowField(rowID int, name string) int {
	if s.tables == nil || s.tables.defs == nil {
		return 0
	}
	row := s.tables.dbRow(rowID)
	if row == nil {
		return 0
	}
	column, ok, err := s.tables.defs.GetDbColumn(166, name)
	if err != nil || !ok {
		return 0
	}
	return row.Int(column, 0)
}

// boatRowString reads a boat type row's db field as a
// string.
func (s *shared) boatRowString(rowID int, name string) string {
	if s.tables == nil || s.tables.defs == nil {
		return ""
	}
	row := s.tables.dbRow(rowID)
	if row == nil {
		return ""
	}
	column, ok, err := s.tables.defs.GetDbColumn(166, name)
	if err != nil || !ok {
		return ""
	}
	return row.String(column)
}

// describeBoatStock is the omnishop info panel's text for
// a boat (BoatShop.Sailing.js describe).
func (s *shared) describeBoatStock(payload any) {
	request, ok := payload.(*omnishopDescribeRequest)
	if !ok || request.Shop != boatShopName {
		return
	}
	boat, ok := s.boatForStock(request.Stock)
	if !ok {
		return
	}
	lines := []string{
		fmt.Sprintf("Sailing level: %d", s.boatRowField(boat.SidepanelBoatType, "level_required")),
		fmt.Sprintf("Size: %s", s.boatRowString(boat.SidepanelBoatType, "size_desc")),
		fmt.Sprintf("Player capacity: %d", s.boatRowField(boat.SidepanelBoatType, "player_capacity")),
		fmt.Sprintf("Crew capacity: %d", s.boatRowField(boat.SidepanelBoatType, "crew_capacity")),
		fmt.Sprintf("Facility slots: %d", s.boatRowField(boat.SidepanelBoatType, "facility_amount")),
	}
	if boat.ShopNote != "" {
		lines = append(lines, "", boat.ShopNote)
	}
	request.Description = strings.Join(lines, "<br>")
}

// canBuyBoat is the omnishop buy check: a boat is an
// unlock (no inventory space), refused without the Sailing
// level or a free boat slot (BoatShop.Sailing.js canBuy).
func (s *shared) canBuyBoat(payload any) {
	request, ok := payload.(*omnishopCanBuyRequest)
	if !ok || request.Shop != boatShopName {
		return
	}
	request.Unlock = true
	boat, ok := s.boatForStock(request.Stock)
	dock := buyingAt[request.Player]
	if !ok || dock == nil || request.Player == nil {
		request.Cancel = true
		return
	}
	if refused := s.boatBuyRefusal(request.Player, boat); refused != "" {
		request.Player.SendMessage(refused)
		request.Cancel = true
	}
}

// boatBuyRefusal is why a boat can't be bought, or ""
// (BoatShop.Sailing.js canBuy's two refusals).
func (s *shared) boatBuyRefusal(p *game.Player, boat *BoatTypeRow) string {
	level := s.boatRowField(boat.SidepanelBoatType, "level_required")
	if p.Skills() == nil || p.Skills().MaxLevel(game.SkillSailing) < level {
		return fmt.Sprintf("You need a Sailing level of %d to buy %s.", level,
			s.boatRowString(boat.SidepanelBoatType, "inline_name"))
	}
	if owned := len(p.GetSailing().Boats); owned >= s.slotsFor(p) {
		return "You don't have a free boat slot."
	}
	return ""
}

// slotsFor is how many boats the player's Sailing level
// can own (BoatShop.Sailing.js slotsFor).
func (s *shared) slotsFor(p *game.Player) int {
	if p == nil || p.Skills() == nil {
		return 0
	}
	level := p.Skills().MaxLevel(game.SkillSailing)
	slots := 0
	for _, required := range slotLevels {
		if level >= required {
			slots++
		}
	}
	return slots
}

// deliverBoat hands over a paid-for boat: it's delivered
// docked at the dock the player is buying at, named at
// random (BoatShop.Sailing.js deliver).
func (s *shared) deliverBoat(payload any) {
	request, ok := payload.(*omnishopPurchaseRequest)
	if !ok || request.Shop != boatShopName {
		return
	}
	request.Handled = true
	boat, ok := s.boatForStock(request.Stock)
	dock := buyingAt[request.Player]
	if !ok || dock == nil || request.Player == nil {
		return
	}
	s.deliverBoughtBoat(request.Player, boat, dock, request.ItemID)
}

// deliverBoughtBoat gives a bought boat and shows the
// deed's message box (BoatShop.Sailing.js deliver).
func (s *shared) deliverBoughtBoat(p *game.Player, boat *BoatTypeRow, dock *PortRow, deedID int) {
	core := s.sailingCore()
	if core == nil {
		return
	}
	if _, ok := core.GiveBoat(p, boat.Type, dock.ID, s.randomBoatName()); !ok {
		return
	}
	s.sendBoatVarbits(p)
	playSound(p, soundBoatDelivered, 0)
	sendInterfaceRemoval(p)
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewItemStatementDialogue(0, deedID,
			fmt.Sprintf("Your brand new boat has been delivered to %s.", dockTheName(dock)))))
}

// openBoatShop opens the Boat Emporium at a shipwright's
// dock (BoatShop.Sailing.js openShop): the omnishop if an
// engine answers, else the chatbox menu.
func (s *shared) openBoatShop(p *game.Player, name string) bool {
	dock := s.dockForShipwright(name)
	if dock == nil {
		return false
	}
	buyingAt[p] = dock
	request := &omnishopOpenRequest{Player: p, Shop: boatShopName}
	s.emitEvent("omnishop:open", request)
	if request.Handled {
		return true
	}
	s.openBoatShopMenu(p, dock)
	return true
}

// openBoatShopMenu is the chatbox fallback: the shop's
// boats at their prices, bought one at a time.
func (s *shared) openBoatShopMenu(p *game.Player, dock *PortRow) {
	stocks := s.boatShopStocks()
	if len(stocks) == 0 {
		return
	}
	args := []any{"What would you like to buy?"}
	for _, stock := range stocks {
		stock := stock
		label := stock.name
		if s.tables != nil && s.tables.defs != nil {
			if item := s.tables.defs.GetItem(stock.deedID); item != nil && item.Name != "" {
				label = item.Name
			}
		}
		if price := stockPriceLabel(stock); price != "" {
			label = fmt.Sprintf("%s (%s)", label, price)
		}
		args = append(args, label, plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
			s.buyFromMenu(player, dock, stock)
		}))
	}
	args = append(args, "Cancel.", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {}))
	s.api.SendMultiChatboxPrompt(p, args[0].(string), args[1:]...)
}

func stockPriceLabel(stock boatShopStock) string {
	var parts []string
	for _, cost := range stock.costs {
		if cost.amount > 0 {
			parts = append(parts, fmt.Sprintf("%s %s", groupThousands(cost.amount), cost.name))
		}
	}
	return strings.Join(parts, ", ")
}

// buyFromMenu buys one boat from the chatbox menu: the
// can-buy checks, the costs from the inventory (the
// omnishop's obj-currency wallet), then delivery.
func (s *shared) buyFromMenu(p *game.Player, dock *PortRow, stock boatShopStock) {
	boat, ok := s.boatForStock(stock.name)
	if !ok {
		return
	}
	if refused := s.boatBuyRefusal(p, boat); refused != "" {
		p.SendMessage(refused)
		return
	}
	inventory := p.Inventory()
	for _, cost := range stock.costs {
		if cost.amount <= 0 {
			continue
		}
		if cost.itemID < 0 || inventory == nil || inventory.GetAmount(cost.itemID) < cost.amount {
			p.SendMessage(fmt.Sprintf("You don't have enough %s.", cost.name))
			return
		}
	}
	for _, cost := range stock.costs {
		if cost.amount > 0 {
			inventory.Delete(cost.itemID, cost.amount)
		}
	}
	s.deliverBoughtBoat(p, boat, dock, stock.deedID)
}

// groupThousands formats a number en-GB style (1,000,000)
// (the Intl.NumberFormat("en-GB") of the TS units).
func groupThousands(value int) string {
	digits := fmt.Sprintf("%d", value)
	sign := ""
	if strings.HasPrefix(digits, "-") {
		sign = "-"
		digits = digits[1:]
	}
	var out []byte
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, byte(d))
	}
	return sign + string(out)
}

// registerBoatShop wires the Boat Emporium's omnishop
// handlers (BoatShop.Sailing.js register).
func (s *shared) registerBoatShop() {
	s.api.OnCustomEvent("omnishop:describe", s.describeBoatStock)
	s.api.OnCustomEvent("omnishop:can-buy", s.canBuyBoat)
	s.api.OnCustomEvent("omnishop:purchase", s.deliverBoat)
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			delete(buyingAt, event.Player)
		}
	})
}

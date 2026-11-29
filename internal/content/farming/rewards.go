package farming

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

// Rewards is the Go port of Rewards.Farming.js (261 lines):
// the Tithe Farm reward shop (Farmer Gricoller's Rewards)
// and the outfit refunds. There is no omnishop engine in
// Go, so the shop is a menu shop (plan §1.6): a choose
// list with point costs read from the same
// omnishop_stock_data db rows, buying via the menu. The
// native omnishop_main interface is NOT STARTED. The
// omnishop:* custom-event handlers below are registered so
// a future omnishop engine can drive the same stock logic;
// their payload types are defined here (no Go omnishop
// payloads exist yet).

// rewardsShop is the omnishop db table (Rewards SHOP).
const rewardsShop = "tithe_shop_data"

// rewardsShopID is the shop id of "Farmer Gricoller's
// Rewards" (shops.json:1438, NPC 6920, currency TITHE).
const rewardsShopID = 1438

// rewardsCurrencyRow is the omnishop_currency_tithe_points
// db row (cache-probed 4982).
const rewardsCurrencyRow = 4982

// rewardsVarbitAutoWeed is farming_blockweeds (5557):
// 0 locked, 1 unlocked off, 2 unlocked on.
const rewardsVarbitAutoWeed = 5557

// rewardsDescriptions are the shop stock descriptions
// (Rewards descriptions), keyed by stock-row name.
var rewardsDescriptions = map[string]string{
	"tithe_shop_farmers_hat":           "The farmer's strawhat grants 0.4% bonus Farming experience.",
	"tithe_shop_farmers_torso":         "The farmer's torso grants 0.8% bonus Farming experience.",
	"tithe_shop_farmers_legs":          "The farmer's boro trousers grant 0.6% bonus Farming experience.",
	"tithe_shop_farmers_feet":          "The farmer's boots grant 0.2% bonus Farming experience.",
	"tithe_shop_compost":               "A noted bucket of compost for one Tithe point.",
	"tithe_shop_supercompost":          "A noted bucket of supercompost for five Tithe points.",
	"tithe_shop_grape_seed":            "A grape seed for planting in the Hosidius Vinery.",
	"tithe_shop_grape_blessing":        "Twenty Bologa's blessings per Tithe point, after Bologa has agreed to bless your grapes.",
	"tithe_shop_herb_box":              "A herb box containing seven herbs.",
	"tithe_shop_seed_pack":             "A tier-three seed pack containing seeds from Tithe Farm's reward table.",
	"tithe_shop_seed_box":              "Stores up to six kinds of seed.",
	"tithe_shop_herb_sack":             "Stores grimy herbs. Requires a base Herblore level of 58.",
	"tithe_shop_watering_can":          "Gricoller's can holds 1,000 doses of water.",
	"tithe_shop_watering_can_recharge": "Refill the Gricoller's can in your inventory.",
	"tithe_shop_autoweed":              "Unlock Auto-weed so raked patches will no longer regrow weeds. It does not remove existing weeds.",
	"tithe_shop_autoweed_toggle":       "Toggle your unlocked Auto-weed for free.",
}

// outfitRefund is one outfit-refund answer (Rewards
// outfitRefund): the piece's name and its points cost.
type outfitRefund struct {
	name string
	cost int
}

// rewardsSync sends the reward-points and auto-weed
// varbits (Rewards sync).
func (s *shared) rewardsSync(p *game.Player) {
	if p == nil {
		return
	}
	score := s.titheScore(p)
	farm := s.farmFor(p)
	sendVarbit(p, titheVarbitPoints, stInt(score, "points"))
	autoWeed := 0
	if stBool(score, "autoWeedUnlocked") {
		autoWeed = 1
		if stBool(farm, "autoWeed") {
			autoWeed = 2
		}
	}
	sendVarbit(p, rewardsVarbitAutoWeed, autoWeed)
}

// rewardsCurrent reports whether the shop session is
// still live (Rewards current): the same Gricoller within
// 5 tiles, the player alive, idle and placed. The TS
// interface-id check (omnishop_main open) has no menu-shop
// form and is skipped.
func (s *shared) rewardsCurrent(p *game.Player) bool {
	if p == nil {
		return false
	}
	npc := s.rewardsNPC[p]
	if npc == nil {
		return false
	}
	return p.Status() == game.PlayerStatusNone &&
		p.Skills().CurrentLevel(game.SkillHitpoints) > 0 &&
		!p.NeedsPlacement &&
		!p.Teleporting() &&
		p.ForceMovement() == nil &&
		p.Location().IsWithinDistance(npc.Location(), 5)
}

// openRewards opens the Tithe reward shop at Gricoller
// (Rewards open): the menu-shop form. The TS
// "omnishop:open" emit has no Go consumer.
func (s *shared) openRewards(p *game.Player, event *plugins.NpcInteractionEvent) {
	if p == nil || event == nil || event.NPC == nil {
		return
	}
	if playerBusy(p) || !p.Location().IsWithinDistance(event.NPC.Location(), 5) {
		return
	}
	s.rewardsNPC[p] = event.NPC
	s.rewardsSync(p)
	s.rewardsMenu(p, event.NPC)
}

// rewardsStockNames returns the shop stock-row names in a
// stable order (cost, then name): the Tables map has no
// order, and the menu needs one.
func (s *shared) rewardsStockNames() []string {
	names := make([]string, 0, len(s.tables.TitheShop))
	for name := range s.tables.TitheShop {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := s.tables.TitheShop[names[i]], s.tables.TitheShop[names[j]]
		if a.Cost != b.Cost {
			return a.Cost < b.Cost
		}
		return names[i] < names[j]
	})
	return names
}

// rewardsStockLabel is the menu label for a stock row:
// the item name (or the description's lead for unlocks)
// plus the points cost.
func (s *shared) rewardsStockLabel(stock string) string {
	row := s.tables.TitheShop[stock]
	name := s.itemName(row.Obj)
	if name == "" {
		name = strings.TrimPrefix(stock, "tithe_shop_")
		name = strings.ReplaceAll(name, "_", " ")
	}
	return fmt.Sprintf("%s (%d points)", name, row.Cost)
}

// rewardsMenu shows the Tithe reward menu shop (the menu
// form of Rewards open): each stock row is a buy entry,
// and buying re-shows the menu.
func (s *shared) rewardsMenu(p *game.Player, npc *game.NPC) {
	if p == nil || npc == nil || !s.tablesOK() {
		return
	}
	entries := make([]choiceEntry, 0, len(s.tables.TitheShop))
	for _, stock := range s.rewardsStockNames() {
		stock := stock
		entries = append(entries, choiceEntry{
			text: s.rewardsStockLabel(stock),
			action: func() {
				if !s.rewardsCurrent(p) {
					return
				}
				if !s.rewardsCanBuyStock(p, stock) {
					s.rewardsMenu(p, npc)
					return
				}
				cost := s.tables.TitheShop[stock].Cost
				score := s.titheScore(p)
				score["points"] = stInt(score, "points") - cost
				s.rewardsApplyPurchase(p, stock)
				if s.rewardsCurrent(p) {
					s.rewardsMenu(p, npc)
				}
			},
		})
	}
	points := stInt(s.titheScore(p), "points")
	s.choose(p, entries, fmt.Sprintf("Tithe Farm Rewards — %d points", points))
}

// rewardsReward resolves a stock row to its item (Rewards
// reward): the female alternate for farmer outfit pieces,
// the noted form when sold noted, the transaction
// multiplier as the amount.
func (s *shared) rewardsReward(p *game.Player, stock string) game.Item {
	row := s.tables.TitheShop[stock]
	id := row.Obj
	if row.AlternateObj > 0 && p != nil && !p.Appearance().IsMale() && strings.HasPrefix(stock, "tithe_shop_farmers_") {
		id = row.AlternateObj
	}
	if row.SoldNoted != 0 {
		if def := s.tables.defs.GetItem(id); def != nil && def.Note >= 0 {
			id = def.Note
		}
	}
	amount := row.Multiplier
	if amount < 1 {
		amount = 1
	}
	return game.NewItem(id, amount)
}

// rewardsOwnedFamily reports whether the player owns any
// of the named items anywhere (Rewards ownedFamily):
// inventory, equipment or any bank tab.
func (s *shared) rewardsOwnedFamily(p *game.Player, names []string) bool {
	if p == nil {
		return false
	}
	ids := map[int]bool{}
	for _, name := range names {
		if id := s.tables.ItemID(name); id >= 0 {
			ids[id] = true
		}
	}
	contains := func(items []game.Item) bool {
		for _, item := range items {
			if ids[item.ID()] {
				return true
			}
		}
		return false
	}
	if contains(p.Inventory().GetValidItems()) || contains(p.Equipment().GetValidItems()) {
		return true
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if contains(p.Bank(tab).GetValidItems()) {
			return true
		}
	}
	return false
}

// rewardsCanBuyStock runs the buy gates for a stock row
// (Rewards canBuy): it messages the refusal and returns
// false, or returns true. The points cost itself is
// checked by the caller (the menu deducts it).
func (s *shared) rewardsCanBuyStock(p *game.Player, stock string) bool {
	if p == nil || !s.tablesOK() {
		return false
	}
	if !s.rewardsCurrent(p) {
		return false
	}
	score := s.titheScore(p)
	switch stock {
	case "tithe_shop_herb_sack":
		if p.Skills().MaxLevel(game.SkillHerblore) < 58 {
			p.SendMessage("You need a base Herblore level of 58.")
			return false
		}
	case "tithe_shop_grape_blessing":
		if !stBool(score, "bologa") {
			p.SendMessage("First arrange for Bologa to bless your grapes.")
			return false
		}
	}
	if stock == "tithe_shop_seed_box" && s.rewardsOwnedFamily(p, []string{"Seed box", "Open seed box"}) {
		p.SendMessage("You cannot buy any more of that item.")
		return false
	}
	if stock == "tithe_shop_herb_sack" && s.rewardsOwnedFamily(p, []string{"Herb sack", "Open herb sack", "Silklined herb sack", "Open silklined herb sack"}) {
		p.SendMessage("You cannot buy any more of that item.")
		return false
	}
	if stock == "tithe_shop_autoweed" && stBool(score, "autoWeedUnlocked") {
		p.SendMessage("You have already unlocked Auto-weed.")
		return false
	}
	if stock == "tithe_shop_autoweed_toggle" && !stBool(score, "autoWeedUnlocked") {
		p.SendMessage("Unlock Auto-weed first.")
		return false
	}
	unlock := stock == "tithe_shop_autoweed" || stock == "tithe_shop_autoweed_toggle" || stock == "tithe_shop_watering_can_recharge"
	if stock == "tithe_shop_watering_can_recharge" && !p.Inventory().Contains(s.tables.ItemID("Gricoller's can")) {
		p.SendMessage("Bring Gricoller's can in your inventory first.")
		return false
	}
	if !unlock {
		item := s.rewardsReward(p, stock)
		if p.Inventory().GetAddableAmount(item) < item.Amount() {
			p.SendMessage("You don't have enough inventory space.")
			return false
		}
	}
	return true
}

// rewardsApplyPurchase applies a purchase (Rewards
// purchase): the points were already deducted by the
// caller. The collection-log emits have no Go consumer yet.
func (s *shared) rewardsApplyPurchase(p *game.Player, stock string) {
	if p == nil {
		return
	}
	farm := s.farmFor(p)
	score := s.titheScore(p)
	switch stock {
	case "tithe_shop_autoweed":
		score["autoWeedUnlocked"] = true
		farm["autoWeed"] = true
	case "tithe_shop_autoweed_toggle":
		farm["autoWeed"] = !stBool(farm, "autoWeed")
	case "tithe_shop_watering_can_recharge":
		for slot := 0; slot < p.Inventory().Capacity(); slot++ {
			item := p.Inventory().ForSlot(slot)
			if item.ID() == s.tables.ItemID("Gricoller's can") {
				if raw, err := json.Marshal(1000); err == nil {
					item.SetMetaValue("farming:water", raw)
				}
				p.Inventory().SetItem(slot, item)
			}
		}
	case "tithe_shop_seed_pack":
		s.giveSeedPack(p, 3, true)
		s.ask("collection-log:obtain", map[string]any{"player": p, "itemId": s.tables.ItemID("Seed pack"), "amount": 1})
	default:
		item := s.rewardsReward(p, stock)
		if stock == "tithe_shop_watering_can" {
			if raw, err := json.Marshal(1000); err == nil {
				item.SetMetaValue("farming:water", raw)
			}
		}
		p.Inventory().AddItem(item)
		s.ask("collection-log:obtain", map[string]any{"player": p, "itemId": item.ID(), "amount": item.Amount()})
	}
	p.Inventory().RefreshItems()
	s.rewardsSync(p)
}

// rewardsOutfitRefund answers the outfit refund for an
// item id (Rewards outfitRefund): 80% of the piece's
// points cost. Nil when the item is not a Tithe outfit
// piece.
func (s *shared) rewardsOutfitRefund(itemID int) *outfitRefund {
	if !s.tablesOK() {
		return nil
	}
	for _, part := range []string{"hat", "torso", "legs", "feet"} {
		row, ok := s.tables.TitheShop["tithe_shop_farmers_"+part]
		if !ok {
			continue
		}
		if itemID != row.Obj && itemID != row.AlternateObj {
			continue
		}
		return &outfitRefund{name: s.itemName(itemID), cost: row.Cost}
	}
	return nil
}

// rewardsCanShop answers the can-shop gate (Rewards
// canShop): the Tithe shop never opens as a generic shop;
// a nearby Gricoller opens the menu shop instead.
func (s *shared) rewardsCanShop(event *plugins.CanShopEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !event.HasShopID || event.ShopID != rewardsShopID {
		return
	}
	allow := false
	event.Allow = &allow
	p := event.Player
	for _, npc := range s.worldNPCs() {
		// 6920 is Farmer Gricoller (hosidius_tithe_farmer,
		// cache-probed in the plan §1.7).
		if npc == nil || npc.ID != 6920 || npc.Hitpoints <= 0 {
			continue
		}
		if !p.Location().IsWithinDistance(npc.Location(), 5) {
			continue
		}
		if npc.Area() != nil && npc.Area() != p.Area() {
			continue
		}
		s.openRewards(p, &plugins.NpcInteractionEvent{Player: p, NPC: npc})
		return
	}
}

// worldNPCs answers the online NPCs (the can-shop scan):
// nil when the world seam is not installed.
func (s *shared) worldNPCs() []*game.NPC {
	if s == nil || s.npcsFunc == nil {
		return nil
	}
	return s.npcsFunc()
}

// rewardsButton handles Tithe shop button clicks (the
// native omnishop_main interface): a no-op — the native
// interface is NOT STARTED; the shop is a menu shop.
func (s *shared) rewardsButton(event *plugins.ButtonClickEvent) {}

// rewardsWidgetAction handles Tithe shop widget actions:
// a no-op — the native interface is NOT STARTED.
func (s *shared) rewardsWidgetAction(event *plugins.InterfaceActionClickEvent) {}

// rewardsLogin syncs the reward varbits on login
// (Rewards login).
func (s *shared) rewardsLogin(p *game.Player) {
	s.rewardsSync(p)
}

// rewardsLogout clears the shop session on logout
// (Rewards logout).
func (s *shared) rewardsLogout(p *game.Player) {
	if p == nil {
		return
	}
	delete(s.rewardsNPC, p)
}

// ---------------------------------------------------------------------------
// Omnishop custom events (Rewards currency / describe /
// canBuy / purchase): the payloads a future omnishop engine
// would send. No Go omnishop engine exists yet; the
// handlers answer the same stock logic the menu shop uses.
// ---------------------------------------------------------------------------

// omnishopCurrencyRequest is the "omnishop:currency"
// payload (Rewards currency): the shop, the currency db
// row, the balance answer and the setter.
type omnishopCurrencyRequest struct {
	Player   *game.Player
	Shop     string
	Currency int
	Balance  int
	Set      func(int)
}

// rewardsCurrency answers "omnishop:currency" (Rewards
// currency): the Tithe points balance, clamped 0-16000.
func (s *shared) rewardsCurrency(payload any) {
	req, ok := payload.(*omnishopCurrencyRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	if req.Shop != rewardsShop || req.Currency != rewardsCurrencyRow {
		return
	}
	score := s.titheScore(req.Player)
	req.Balance = stInt(score, "points")
	req.Set = func(value int) {
		if value < 0 {
			value = 0
		}
		if value > titheMaxPoints {
			value = titheMaxPoints
		}
		score["points"] = value
		s.rewardsSync(req.Player)
	}
}

// omnishopDescribeRequest is the "omnishop:describe"
// payload (Rewards describe).
type omnishopDescribeRequest struct {
	Player      *game.Player
	Shop        string
	Stock       string
	Description string
}

// rewardsDescribe answers "omnishop:describe" (Rewards
// describe).
func (s *shared) rewardsDescribe(payload any) {
	req, ok := payload.(*omnishopDescribeRequest)
	if !ok || req == nil {
		return
	}
	if req.Shop == rewardsShop {
		req.Description = rewardsDescriptions[req.Stock]
	}
}

// omnishopCanBuyRequest is the "omnishop:can-buy" payload
// (Rewards canBuy): Cancel refuses the buy, Unlock marks
// an unlock purchase (no item, no inventory check).
type omnishopCanBuyRequest struct {
	Player *game.Player
	Shop   string
	Stock  string
	Cancel bool
	Unlock bool
}

// rewardsCanBuy answers "omnishop:can-buy" (Rewards
// canBuy).
func (s *shared) rewardsCanBuy(payload any) {
	req, ok := payload.(*omnishopCanBuyRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	if req.Shop != rewardsShop {
		return
	}
	req.Cancel = true
	if !s.rewardsCanBuyStock(req.Player, req.Stock) {
		return
	}
	req.Unlock = req.Stock == "tithe_shop_autoweed" ||
		req.Stock == "tithe_shop_autoweed_toggle" ||
		req.Stock == "tithe_shop_watering_can_recharge"
	req.Cancel = false
}

// omnishopPurchaseRequest is the "omnishop:purchase"
// payload (Rewards purchase).
type omnishopPurchaseRequest struct {
	Player  *game.Player
	Shop    string
	Stock   string
	Handled bool
}

// rewardsPurchase answers "omnishop:purchase" (Rewards
// purchase): the points were already taken by the shop.
func (s *shared) rewardsPurchase(payload any) {
	req, ok := payload.(*omnishopPurchaseRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	if req.Shop != rewardsShop {
		return
	}
	req.Handled = true
	s.rewardsApplyPurchase(req.Player, req.Stock)
}

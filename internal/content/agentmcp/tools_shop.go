package agentmcp

// Shop tools: shop, shop_buy, shop_sell (Shop.AgentMcp.js).
// Widget ids: main 300 (buy child 16), side 301 (sell child 0).

import (
	"encoding/json"
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

const (
	shopMainGroup = 300
	shopSideGroup = 301
	shopBuyChild  = 16
)

// openShop returns the player's open shop or the TS error.
func (rt *runtime) openShop(p *game.Player) (*game.OpenShop, error) {
	if rt.seams.Shops == nil {
		return nil, fmt.Errorf("No shop is open; interact with a shopkeeper (option Trade) first")
	}
	shop := rt.seams.Shops.GetOpenShop(p)
	if shop == nil {
		return nil, fmt.Errorf("No shop is open; interact with a shopkeeper (option Trade) first")
	}
	return shop, nil
}

func registerShopTools(s *Server) {
	tool(s, "shop",
		"List the open shop's stock: name, amount in stock and price, plus the currency it trades in.",
		schemaObject(map[string]any{"player": playerSchema()}, "player"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return nil, err
				}
				shop, err := rt.openShop(p)
				if err != nil {
					return nil, err
				}
				items := []map[string]any{}
				for _, e := range shop.Stock {
					items = append(items, map[string]any{
						"name": rt.itemName(e.ItemID), "amount": e.Amount, "price": e.Price,
					})
				}
				return map[string]any{"name": shop.Name, "currency": shop.Currency, "items": items}, nil
			})
		})

	tool(s, "shop_buy",
		"Buy an item from the open shop by name.",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"item":   schemaString("Shop item name"),
			"amount": schemaInt("Amount to buy (default 1)", intPtr(1), nil),
		}, "player", "item"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
				Item   string `json:"item"`
				Amount *int   `json:"amount"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			amount := intOr(args.Amount, 1)
			if amount < 1 {
				amount = 1
			}
			steps, err := clicks(amount, []int{50, 10, 5, 1})
			if err != nil {
				return nil, err
			}
			var itemID int
			err = rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return err
				}
				shop, err := rt.openShop(p)
				if err != nil {
					return err
				}
				var names []string
				found := false
				for _, e := range shop.Stock {
					n := rt.itemName(e.ItemID)
					names = append(names, n)
					if strings.EqualFold(n, args.Item) {
						itemID = e.ItemID
						found = true
					}
				}
				if !found {
					return byNameError(args.Item, "the shop", names)
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			return rt.clickEach(args.Player, steps, true, func(p *game.Player, step int) ([]protocol.Packet, bool) {
				shop, err := rt.openShop(p)
				if err != nil {
					return nil, false
				}
				for i, e := range shop.Stock {
					if e.ItemID == itemID {
						pkt := buildWidgetActionPacket(widgetActionInput{
							WidgetID: (shopMainGroup << 16) | shopBuyChild,
							GroupID:  shopMainGroup, ChildID: shopBuyChild,
							Option: fmt.Sprintf("Buy %d", step), ButtonNum: 1,
							Slot: i + 1, ItemID: itemID,
						})
						return []protocol.Packet{pkt}, true
					}
				}
				return nil, false
			})
		})

	tool(s, "shop_sell",
		"Sell an inventory item to the open shop by name. amount is a number or \"all\".",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"item":   schemaString("Inventory item name"),
			"amount": amountSchema(),
		}, "player", "item"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Player string `json:"player"`
				Item   string `json:"item"`
				Amount amount `json:"amount"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			if !args.Amount.All && args.Amount.N == 0 {
				args.Amount.N = 1
			}
			var itemID, total int
			stackable := false
			err := rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return err
				}
				if _, err := rt.openShop(p); err != nil {
					return err
				}
				_, item, err := rt.inventorySlot(p, args.Item, -1)
				if err != nil {
					return err
				}
				itemID = item.ID()
				total = p.Inventory().GetAmount(itemID)
				if rt.seams.Store != nil {
					stackable = rt.seams.Store.Item(itemID).IsStackable()
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			steps, err := clicks(args.Amount.count(total), []int{50, 10, 5, 1})
			if err != nil {
				return nil, err
			}
			return rt.clickEach(args.Player, steps, stackable, func(p *game.Player, step int) ([]protocol.Packet, bool) {
				for slot, it := range p.Inventory().Items() {
					if it.IsValid() && it.ID() == itemID {
						pkt := buildWidgetActionPacket(widgetActionInput{
							WidgetID: shopSideGroup << 16,
							GroupID:  shopSideGroup, ChildID: 0,
							Option: fmt.Sprintf("Sell %d", step), ButtonNum: 1,
							Slot: slot, ItemID: itemID,
						})
						return []protocol.Packet{pkt}, true
					}
				}
				return nil, false
			})
		})
}

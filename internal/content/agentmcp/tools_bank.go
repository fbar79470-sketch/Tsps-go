package agentmcp

// Bank tools: bank, bank_withdraw, bank_deposit
// (Bank.AgentMcp.js). Widget ids: main 12 (items child 12,
// deposit-inventory child 47), side 15 (items child 3).

import (
	"encoding/json"
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

const (
	bankMainGroup             = 12
	bankSideGroup             = 15
	bankItemsChild            = 12
	bankSideItemsChild        = 3
	bankDepositInventoryChild = 47
)

type bankEntry struct {
	Slot   int // display slot (layout index)
	ID     int
	Name   string
	Amount int
	ItemID int // display item id (placeholder-aware)
}

// bankEntries lists the open bank in display order. Tick only.
func (rt *runtime) bankEntries(p *game.Player) ([]bankEntry, error) {
	if !game.BankIsOpen(p) {
		return nil, fmt.Errorf("The bank is not open; interact with a Bank booth or Banker (option Bank) first")
	}
	layout := game.BankLayout(p)
	out := []bankEntry{}
	for i, e := range layout {
		if e.Item.Amount() <= 0 {
			continue
		}
		out = append(out, bankEntry{
			Slot:   i,
			ID:     e.Item.ID(),
			Name:   rt.itemName(e.Item.ID()),
			Amount: e.Item.Amount(),
			ItemID: game.BankDisplayItemID(p, e.Item),
		})
	}
	return out, nil
}

func registerBankTools(s *Server) {
	tool(s, "bank", "List the items in the open bank (name, amount).",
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
				entries, err := rt.bankEntries(p)
				if err != nil {
					return nil, err
				}
				out := []map[string]any{}
				for _, e := range entries {
					out = append(out, map[string]any{"name": e.Name, "amount": e.Amount})
				}
				return out, nil
			})
		})

	tool(s, "bank_withdraw",
		"Withdraw an item from the open bank by name. amount is a number or \"all\".",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"item":   schemaString("Bank item name"),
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
			var entry bankEntry
			err := rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return err
				}
				entries, err := rt.bankEntries(p)
				if err != nil {
					return err
				}
				var names []string
				found := false
				for _, e := range entries {
					names = append(names, e.Name)
					if strings.EqualFold(e.Name, args.Item) {
						entry = e
						found = true
					}
				}
				if !found {
					return byNameError(args.Item, "the bank", names)
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			all := args.Amount.All || args.Amount.N >= entry.Amount
			widgetID := (bankMainGroup << 16) | bankItemsChild
			if all {
				pkt := buildWidgetActionPacket(widgetActionInput{
					WidgetID: widgetID, GroupID: bankMainGroup, ChildID: bankItemsChild,
					Option: "Withdraw-All", ButtonNum: 1, Slot: entry.Slot, ItemID: entry.ItemID,
				})
				if err := rt.sendToPlayer(args.Player, pkt); err != nil {
					return nil, err
				}
				sleepTicks(rt.cycle, 1)
				return rt.statusOf(args.Player)
			}
			// Withdraw-X: Go arms the amount prompt on the click,
			// so the amount follows a tick later (outcome parity
			// with TS's single dispatch).
			pkt := buildWidgetActionPacket(widgetActionInput{
				WidgetID: widgetID, GroupID: bankMainGroup, ChildID: bankItemsChild,
				Option: "Withdraw-X", ButtonNum: 1, Slot: entry.Slot, ItemID: entry.ItemID,
			})
			if err := rt.sendToPlayer(args.Player, pkt); err != nil {
				return nil, err
			}
			sleepTicks(rt.cycle, 1)
			if err := rt.sendToPlayer(args.Player, buildDialogueAmountPacket(args.Amount.N)); err != nil {
				return nil, err
			}
			sleepTicks(rt.cycle, 1)
			return rt.statusOf(args.Player)
		})

	tool(s, "bank_deposit",
		"Deposit an inventory item into the open bank by name (amount is a number or \"all\"), or everything in the inventory when item is omitted.",
		schemaObject(map[string]any{
			"player": playerSchema(),
			"item":   schemaString("Inventory item name (omit to deposit everything)"),
			"amount": amountSchema(),
		}, "player"),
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
			if args.Item == "" {
				pkt := buildWidgetActionPacket(widgetActionInput{
					WidgetID: (bankMainGroup << 16) | bankDepositInventoryChild,
					GroupID:  bankMainGroup, ChildID: bankDepositInventoryChild,
					ButtonNum: 1, Slot: -1, ItemID: -1,
				})
				err := rt.onTickErr(func() error {
					p, err := rt.findPlayer(args.Player)
					if err != nil {
						return err
					}
					if _, err := rt.bankEntries(p); err != nil {
						return err
					}
					return rt.sendPackets(p, []protocol.Packet{pkt})
				})
				if err != nil {
					return nil, err
				}
				sleepTicks(rt.cycle, 1)
				return rt.statusOf(args.Player)
			}
			var slot, itemID, total int
			err := rt.onTickErr(func() error {
				p, err := rt.findPlayer(args.Player)
				if err != nil {
					return err
				}
				if _, err := rt.bankEntries(p); err != nil {
					return err
				}
				var item game.Item
				slot, item, err = rt.inventorySlot(p, args.Item, -1)
				if err != nil {
					return err
				}
				itemID = item.ID()
				total = p.Inventory().GetAmount(itemID)
				return nil
			})
			if err != nil {
				return nil, err
			}
			all := args.Amount.All || args.Amount.N >= total
			option := "Deposit-X"
			if all {
				option = "Deposit-All"
			}
			pkt := buildWidgetActionPacket(widgetActionInput{
				WidgetID: (bankSideGroup << 16) | bankSideItemsChild,
				GroupID:  bankSideGroup, ChildID: bankSideItemsChild,
				Option: option, ButtonNum: 1, Slot: slot, ItemID: itemID,
			})
			if err := rt.sendToPlayer(args.Player, pkt); err != nil {
				return nil, err
			}
			sleepTicks(rt.cycle, 1)
			if !all {
				if err := rt.sendToPlayer(args.Player, buildDialogueAmountPacket(args.Amount.N)); err != nil {
					return nil, err
				}
				sleepTicks(rt.cycle, 1)
			}
			return rt.statusOf(args.Player)
		})
}

// sendToPlayer marshals one packet send onto the tick.
func (rt *runtime) sendToPlayer(username string, pkt protocol.Packet) error {
	return rt.onTickErr(func() error {
		p, err := rt.findPlayer(username)
		if err != nil {
			return err
		}
		return rt.sendPackets(p, []protocol.Packet{pkt})
	})
}

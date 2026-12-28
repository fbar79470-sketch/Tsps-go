package interfaces

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// PriceChecker (PriceChecker.plugin.js, 351 lines): the
// price checker (464 + side 238) opened from the worn-items
// tab; deposit items to see each guide price (script 785)
// and the total, and get everything back on close (what
// doesn't fit goes on the ground, through the
// DropGroundItem hook).
//
// The checker container is a plain 28-slot item list here
// (TS subclasses ItemContainer, DEFAULT stacking); moves
// are slot-by-slot with each piece's own meta, as upstream.

const (
	priceCheckerGroup       = 464
	priceCheckerSideGroup   = 238
	priceCheckerSideModal   = (161 << 16) | 74
	priceCheckerContainer   = (priceCheckerGroup << 16) | 2
	priceCheckerSideItems   = (priceCheckerSideGroup << 16) | 0
	priceCheckerOpenButton  = (387 << 16) | 3
	priceCheckerDepositAll  = (priceCheckerGroup << 16) | 10
	priceCheckerOutput      = (priceCheckerGroup << 16) | 12
	priceCheckerSlots       = 28
	priceCheckerInventoryID = 90
	priceCheckerItemFlags   = 1086
)

type priceChecker struct {
	player *game.Player
	items  []game.Item
}

func (s *state) priceCheckerOf(p *game.Player) *priceChecker {
	if p == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	checker := s.priceCheckers[p]
	if checker == nil {
		checker = &priceChecker{player: p, items: make([]game.Item, priceCheckerSlots)}
		for i := range checker.items {
			checker.items[i] = game.NewItem(-1, 0)
		}
		s.priceCheckers[p] = checker
	}
	return checker
}

// priceCheckerGEValue is getGrandExchangeValue through the
// player's definition source (0 with no source/capability).
func priceCheckerGEValue(p *game.Player, id int) int {
	source, ok := p.ItemDefinitions().(interface {
		ItemGrandExchangeValue(id int) int
	})
	if !ok || source == nil {
		return 0
	}
	value := source.ItemGrandExchangeValue(id)
	if value < 0 {
		return 0
	}
	if value > 0x7fffffff {
		return 0x7fffffff
	}
	return value
}

func priceCheckerSellable(p *game.Player, item game.Item) bool {
	return item.IsSellable(p.ItemDefinitions())
}

func priceCheckerStackable(p *game.Player, id int) bool {
	source := p.ItemDefinitions()
	return source != nil && source.IsStackable(id)
}

// addable is getAddableAmount for the checker's DEFAULT
// stacking: a stackable merges into its stack, anything
// else needs free slots (meta-distinct stacks don't merge,
// the container rule).
func (c *priceChecker) addable(piece game.Item) int {
	if priceCheckerStackable(c.player, piece.ID()) {
		for _, held := range c.items {
			if held.ID() == piece.ID() && held.Amount() > 0 {
				return piece.Amount()
			}
		}
	}
	free := 0
	for _, held := range c.items {
		if held.ID() < 0 || held.Amount() <= 0 {
			free++
		}
	}
	if priceCheckerStackable(c.player, piece.ID()) {
		if free > 0 {
			return piece.Amount()
		}
		return 0
	}
	if free < piece.Amount() {
		return free
	}
	return piece.Amount()
}

// add places a piece the addable check already cleared.
func (c *priceChecker) add(piece game.Item) {
	if priceCheckerStackable(c.player, piece.ID()) {
		for i := range c.items {
			if c.items[i].ID() == piece.ID() && c.items[i].Amount() > 0 {
				c.items[i].SetAmount(c.items[i].Amount() + piece.Amount())
				return
			}
		}
	}
	left := piece.Amount()
	for i := range c.items {
		if left <= 0 {
			return
		}
		if c.items[i].ID() < 0 || c.items[i].Amount() <= 0 {
			take := left
			if !priceCheckerStackable(c.player, piece.ID()) {
				take = 1
			}
			placed := piece.Clone()
			placed.SetAmount(take)
			c.items[i] = placed
			left -= take
		}
	}
}

func (c *priceChecker) amountOf(id int) int {
	total := 0
	for _, held := range c.items {
		if held.ID() == id {
			total += held.Amount()
		}
	}
	return total
}

func (c *priceChecker) open() {
	p := c.player
	opening := p.Status() != game.PlayerStatusPriceChecking ||
		p.GetInterfaceId() != priceCheckerGroup
	p.SetStatus(game.PlayerStatusPriceChecking)
	p.MovementQueue().Reset(true)
	sender := senderOf(p)
	if sender != nil {
		sender.SendInterface(priceCheckerGroup)
		sender.SendSubInterface(priceCheckerSideModal, priceCheckerSideGroup, 3)
		sender.SendWidgetScript(149, []protocol.ScriptArg{
			protocol.ScriptArgInt(priceCheckerSideItems),
			protocol.ScriptArgInt(93), protocol.ScriptArgInt(4),
			protocol.ScriptArgInt(7), protocol.ScriptArgInt(1),
			protocol.ScriptArgInt(-1),
			protocol.ScriptArgString("Add"), protocol.ScriptArgString("Add-5"),
			protocol.ScriptArgString("Add-10"), protocol.ScriptArgString("Add-All"),
			protocol.ScriptArgString("Add-X"),
		})
	}
	c.refresh()
	if opening {
		game.SendSound(p, game.SoundContainerOpen)
	}
}

func (c *priceChecker) refresh() {
	p := c.player
	sender := senderOf(p)
	if sender == nil {
		return
	}
	prices := make([]protocol.ScriptArg, 0, priceCheckerSlots)
	slots := make([]protocol.ItemSlot, 0, priceCheckerSlots)
	var total int64
	for slot, item := range c.items {
		slots = append(slots, protocol.ItemSlot{Slot: slot, ItemID: item.ID(), Quantity: item.Amount()})
		if !item.IsValid() {
			prices = append(prices, protocol.ScriptArgLong(0))
			continue
		}
		value := int64(priceCheckerGEValue(p, item.ID()))
		prices = append(prices, protocol.ScriptArgLong(value*int64(item.Amount())))
		total += value * int64(item.Amount())
	}
	sender.SendInterfaceFlagsRange(priceCheckerContainer, 0, priceCheckerSlots-1, priceCheckerItemFlags)
	sender.SendInterfaceFlagsRange(priceCheckerSideItems, 0, priceCheckerSlots-1, priceCheckerItemFlags)
	sender.SendInventory(priceCheckerInventoryID, priceCheckerSlots, slots)
	sender.SendWidgetScript(785, prices)
	sender.SendString("Total guide price:<br><col=ffffff>"+
		formatCoins64(total)+"</col>", priceCheckerOutput)
	// sendItemContainer(inventory): the main inventory
	// snapshot.
	p.Inventory().RefreshItems()
}

func (c *priceChecker) full() {
	c.player.SendMessage("The pricechecker cannot hold any more items.")
}

// depositFrom moves up to amount of the inventory item in
// slot (and an unstackable's sellable copies elsewhere)
// into the checker, slot by slot.
func (c *priceChecker) depositFrom(slot, amount int) int {
	p := c.player
	inventory := p.Inventory()
	if slot < 0 || slot >= inventory.Capacity() {
		return 0
	}
	first := inventory.ItemAt(slot)
	if first.ID() <= 0 {
		return 0
	}
	id := first.ID()
	stackable := priceCheckerStackable(p, id)
	order := []int{slot}
	for index := 0; index < inventory.Capacity(); index++ {
		if index != slot {
			order = append(order, index)
		}
	}
	left, moved := amount, 0
	for _, index := range order {
		if left <= 0 {
			break
		}
		source := inventory.ItemAt(index)
		if source.ID() != id || !priceCheckerSellable(p, source) {
			continue
		}
		take := left
		if source.Amount() < take {
			take = source.Amount()
		}
		piece := source.Clone()
		piece.SetAmount(take)
		if c.addable(piece) < take {
			c.full()
			break
		}
		inventory.DeleteAtSlot(index, take, false)
		c.add(piece)
		left -= take
		moved += take
		if stackable {
			break
		}
	}
	return moved
}

func (c *priceChecker) isOpen() bool {
	return c.player.Status() == game.PlayerStatusPriceChecking &&
		c.player.GetInterfaceId() == priceCheckerGroup
}

func (c *priceChecker) depositAll() {
	if !c.isOpen() {
		return
	}
	p := c.player
	inventory := p.Inventory()
	movedAny := false
	for slot := 0; slot < inventory.Capacity(); slot++ {
		item := inventory.ItemAt(slot)
		if item.ID() <= 0 || !priceCheckerSellable(p, item) ||
			priceCheckerGEValue(p, item.ID()) <= 0 {
			continue
		}
		if c.depositFrom(slot, item.Amount()) > 0 {
			movedAny = true
		}
	}
	c.refresh()
	inventory.RefreshItems()
	if movedAny {
		game.SendSound(p, game.SoundDropItem)
	}
}

func (c *priceChecker) deposit(id, amount, slot int) bool {
	if !c.isOpen() {
		return false
	}
	p := c.player
	if slot < 0 || slot >= p.Inventory().Capacity() {
		return true
	}
	source := p.Inventory().ItemAt(slot)
	if source.ID() == id {
		if !priceCheckerSellable(p, source) {
			p.SendMessage("That item cannot be pricechecked because it isn't sellable.")
			return true
		}
		if priceCheckerGEValue(p, id) == 0 {
			p.SendMessage("There's no point pricechecking that item. It has no value.")
			return true
		}
		if c.depositFrom(slot, amount) > 0 {
			game.SendSound(p, game.SoundDropItem)
		}
		c.refresh()
		p.Inventory().RefreshItems()
	}
	return true
}

// withdraw moves up to amount of the checker's item in
// slot (and its other copies) back, each with its own meta.
func (c *priceChecker) withdraw(id, amount, slot int) bool {
	if !c.isOpen() {
		return false
	}
	p := c.player
	if slot >= 0 && slot < priceCheckerSlots && c.items[slot].ID() == id {
		inventory := p.Inventory()
		stackable := priceCheckerStackable(p, id)
		order := []int{slot}
		for index := 0; index < priceCheckerSlots; index++ {
			if index != slot {
				order = append(order, index)
			}
		}
		left, moved := amount, false
		for _, index := range order {
			if left <= 0 {
				break
			}
			source := c.items[index]
			if source.ID() != id {
				continue
			}
			take := left
			if source.Amount() < take {
				take = source.Amount()
			}
			piece := source.Clone()
			piece.SetAmount(take)
			if addable := inventory.GetAddableAmount(piece); addable < take {
				take = addable
			}
			if take <= 0 {
				inventory.Full()
				break
			}
			piece.SetAmount(take)
			c.deleteAtSlot(index, take)
			inventory.Add(piece, false)
			left -= take
			moved = true
			if stackable {
				break
			}
		}
		c.refresh()
		inventory.RefreshItems()
		if moved {
			game.SendSound(p, game.SoundPickUpItem)
		}
	}
	return true
}

func (c *priceChecker) deleteAtSlot(slot, amount int) {
	held := &c.items[slot]
	if amount >= held.Amount() {
		c.items[slot] = game.NewItem(-1, 0)
		return
	}
	held.SetAmount(held.Amount() - amount)
}

// returnItems hands everything back on close (or logout):
// what doesn't fit goes on the floor.
func (s *state) priceCheckerReturn(p *game.Player, interfaceID int) {
	if interfaceID != priceCheckerGroup || p == nil {
		return
	}
	s.mu.Lock()
	checker := s.priceCheckers[p]
	s.mu.Unlock()
	if checker == nil {
		return
	}
	inventory := p.Inventory()
	dropped := false
	for slot, item := range checker.items {
		if !item.IsValid() {
			continue
		}
		returned := item.Clone()
		addable := inventory.GetAddableAmount(returned)
		checker.deleteAtSlot(slot, returned.Amount())
		if addable >= returned.Amount() {
			inventory.Add(returned, false)
			continue
		}
		dropped = true
		if addable > 0 {
			kept := returned.Clone()
			kept.SetAmount(addable)
			inventory.Add(kept, false)
			returned.SetAmount(returned.Amount() - addable)
		}
		if game.Hooks.DropGroundItem != nil {
			game.Hooks.DropGroundItem(returned, p.Location(), p)
		}
	}
	inventory.RefreshItems()
	if dropped {
		p.SendMessage("Your inventory is full, so your items from the price checker have been placed on the ground.")
	}
}

var priceCheckerAmounts = map[int]int{1: 1, 2: 5, 3: 10, 4: int(^uint(0) >> 1)}

// priceCheckerClick is the deposit/withdraw op routing:
// ops 1-4 fixed amounts, op 5 (X) prompts.
func (s *state) priceCheckerClick(event *plugins.InterfaceActionClickEvent, deposit bool) bool {
	p := event.Player
	if p.GetInterfaceId() != priceCheckerGroup || !event.HasItemID || !event.HasSlot {
		return false
	}
	checker := s.priceCheckerOf(p)
	itemID, slot := event.ItemID, event.Slot
	if deposit {
		if slot < 0 || slot >= p.Inventory().Capacity() ||
			p.Inventory().ItemAt(slot).ID() != itemID {
			return false
		}
	} else if slot < 0 || slot >= priceCheckerSlots || checker.items[slot].ID() != itemID {
		return false
	}
	amount, fixed := priceCheckerAmounts[event.Action]
	if !fixed {
		verb := "withdraw"
		if deposit {
			verb = "deposit"
		}
		p.SetEnteredAmountAction(&game.EnteredAmountAction{
			Execute: func(entered int) {
				if entered > 0 {
					if deposit {
						checker.deposit(itemID, entered, slot)
					} else {
						checker.withdraw(itemID, entered, slot)
					}
				}
			},
		})
		if sender := senderOf(p); sender != nil {
			sender.SendEnterAmountPrompt("How many would you like to " + verb + "?")
		}
		return true
	}
	held := checker.amountOf(itemID)
	if deposit {
		held = p.Inventory().GetAmount(itemID)
	}
	if amount > held {
		amount = held
	}
	if amount > 0 {
		if deposit {
			checker.deposit(itemID, amount, slot)
		} else {
			checker.withdraw(itemID, amount, slot)
		}
	}
	return true
}

// inLiveCombat is CombatFactory.inLiveCombat: the player's
// target or attacker is registered with hitpoints left (a
// dying NPC counts until it is removed).
func inLiveCombat(p *game.Player) bool {
	if p == nil {
		return false
	}
	combat := p.GetCombat()
	if combat == nil {
		return false
	}
	for _, other := range []*game.Mobile{combat.Target(), combat.Attacker()} {
		if other == nil || !other.IsRegistered() {
			continue
		}
		if npc := other.AsNPC(); npc != nil {
			if npc.Dying || npc.CurrentHitpoints() > 0 {
				return true
			}
			continue
		}
		if op := other.AsPlayer(); op != nil && op.Skills() != nil &&
			op.Skills().CurrentLevel(game.SkillHitpoints) > 0 {
			return true
		}
	}
	return false
}

// PriceCheckerPlugin is the PriceChecker entry.
var PriceCheckerPlugin = plugins.Plugin{
	Name:        "PriceChecker",
	Description: "Price checker opened from the worn-items tab: deposit items to see each value and the total, and get them back on close.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnCustomEvent("interface:closed", func(payload any) {
			if event, ok := payload.(game.InterfaceClosedEvent); ok {
				shared.priceCheckerReturn(event.Player, event.InterfaceID)
			}
		})
		api.OnInterfaceActionButton(
			[]int{priceCheckerOpenButton, priceCheckerDepositAll},
			func(event *plugins.InterfaceActionClickEvent) bool {
				p := event.Player
				switch event.ButtonID {
				case priceCheckerOpenButton:
					// Live refuses while fighting something alive
					// and opens once the fight is over.
					if inLiveCombat(p) {
						p.SendMessage("You cannot open the price checker screen while in combat.")
						return true
					}
					if p.Busy() {
						if sender := senderOf(p); sender != nil {
							sender.SendInterfaceRemoval()
						}
					}
					shared.priceCheckerOf(p).open()
					return true
				case priceCheckerDepositAll:
					shared.priceCheckerOf(p).depositAll()
					return true
				}
				return false
			})
		api.OnInterfaceActionButton([]int{priceCheckerSideItems},
			func(event *plugins.InterfaceActionClickEvent) bool {
				return shared.priceCheckerClick(event, true)
			})
		api.OnInterfaceActionButton([]int{priceCheckerContainer},
			func(event *plugins.InterfaceActionClickEvent) bool {
				return shared.priceCheckerClick(event, false)
			})
	},
}

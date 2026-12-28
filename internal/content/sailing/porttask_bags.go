// Port coin bags and reward bags
// (porttasks/Bags.PortTasks.js + porttasks/Loot.PortTasks.js).
// A blocked opening keeps its roll through bank transfers
// and logout, rather than rerolling.
package sailing

import (
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// portCoinBagRanges are the coins by bag size, tiny to
// huge (Bags.PortTasks.js:8).
var portCoinBagRanges = [][2]int{{800, 1200}, {1600, 2400}, {2400, 3600}, {3600, 5400}, {6400, 9600}}

// pendingBagReward is a kept reward-bag roll
// (Loot.PortTasks.js:31-35).
type pendingBagReward struct {
	ItemID int `json:"itemId"`
	Amount int `json:"amount"`
}

// attachPortBags wires the bags (Bags.PortTasks.js:
// 79-88). Upstream registers by item name; the Go handler
// keys on the bag item ids and the Open option, which is
// the same surface without a name-index dependency.
func (s *shared) attachPortBags() {
	s.api.PersistAttribute(attrPendingBagRewards, map[string]any{})
	s.api.PersistAttribute(attrPendingCoinBags, map[string]any{})
	s.api.OnItemAction(s.portOpenBag)
}

// portCoinBagSize returns a coin bag's size, or -1.
func (s *shared) portCoinBagSize(itemID int) int {
	if !s.ready() {
		return -1
	}
	for size, id := range s.tables.PortTasks.CoinBags {
		if id == itemID {
			return size
		}
	}
	return -1
}

// portRewardBagPortSize returns a reward bag's port and
// size (Loot.PortTasks.js:5-13).
func (s *shared) portRewardBagPortSize(itemID int) (string, int, bool) {
	if !s.ready() {
		return "", 0, false
	}
	for port, ids := range s.tables.PortTasks.RewardBags {
		for size, id := range ids {
			if id == itemID {
				return port, size, true
			}
		}
	}
	return "", 0, false
}

// portRewardTable returns a reward bag's loot table, or
// nil when the size/port combination has none
// (Loot.PortTasks.js:5-13).
func (s *shared) portRewardTable(itemID int) (*RewardTierRow, []RewardRollRow) {
	port, size, ok := s.portRewardBagPortSize(itemID)
	if !ok || size >= len(s.tables.RewardBags.Tiers) {
		return nil, nil
	}
	tier := &s.tables.RewardBags.Tiers[size]
	local, ok := tier.Ports[port]
	if !ok || len(local) == 0 {
		return nil, nil
	}
	return tier, local
}

// portChooseRoll picks a weighted roll row, or nil when
// the roll falls past them (Loot.PortTasks.js:15-22).
func portChooseRoll(rows []RewardRollRow, total int) *RewardRollRow {
	roll := int(mathRandFloat64() * float64(total))
	for i := range rows {
		roll -= rows[i].Weight
		if roll < 0 {
			return &rows[i]
		}
	}
	return nil
}

// portRollReward rolls a reward bag: the shared table at
// its total weight, else the port's local table
// (Loot.PortTasks.js:24-29).
func portRollReward(tier *RewardTierRow, local []RewardRollRow) *pendingBagReward {
	row := portChooseRoll(tier.Shared, tier.TotalWeight)
	if row == nil {
		total := 0
		for _, entry := range local {
			total += entry.Weight
		}
		row = portChooseRoll(local, total)
	}
	if row == nil {
		return nil
	}
	amount := row.Min + int(mathRandFloat64()*float64(row.Max-row.Min+1))
	return &pendingBagReward{ItemID: row.ItemID, Amount: amount}
}

// portValidReward validates a kept roll against the
// current table (Loot.PortTasks.js:31-35).
func portValidReward(tier *RewardTierRow, local []RewardRollRow, reward *pendingBagReward) bool {
	if reward == nil {
		return false
	}
	for _, rows := range [][]RewardRollRow{tier.Shared, local} {
		for _, row := range rows {
			if row.ItemID == reward.ItemID && reward.Amount >= row.Min && reward.Amount <= row.Max {
				return true
			}
		}
	}
	return false
}

// portPendingCoinsOf returns kept coin-bag rolls by bag
// id (Bags.PortTasks.js:21-24).
func (s *shared) portPendingCoinsOf(p *game.Player) map[int]int {
	pending := map[int]int{}
	var stored map[string]int
	if p != nil && decodePortAttr(p.GetAttribute(attrPendingCoinBags), &stored) {
		for key, coins := range stored {
			if id, err := strconv.Atoi(key); err == nil {
				pending[id] = coins
			}
		}
	}
	return pending
}

// portWritePendingCoins stores kept coin-bag rolls.
func (s *shared) portWritePendingCoins(p *game.Player, pending map[int]int) {
	stored := map[string]int{}
	for id, coins := range pending {
		stored[strconv.Itoa(id)] = coins
	}
	p.SetAttribute(attrPendingCoinBags, encodePortAttr(stored))
}

// portPendingRewardsOf returns kept reward-bag rolls by
// bag id (Bags.PortTasks.js:53-55).
func (s *shared) portPendingRewardsOf(p *game.Player) map[int]*pendingBagReward {
	pending := map[int]*pendingBagReward{}
	var stored map[string]*pendingBagReward
	if p != nil && decodePortAttr(p.GetAttribute(attrPendingBagRewards), &stored) {
		for key, reward := range stored {
			if id, err := strconv.Atoi(key); err == nil {
				pending[id] = reward
			}
		}
	}
	return pending
}

// portWritePendingRewards stores kept reward-bag rolls.
func (s *shared) portWritePendingRewards(p *game.Player, pending map[int]*pendingBagReward) {
	stored := map[string]*pendingBagReward{}
	for id, reward := range pending {
		stored[strconv.Itoa(id)] = reward
	}
	p.SetAttribute(attrPendingBagRewards, encodePortAttr(stored))
}

// portBagOption returns the clicked inventory option text
// for a bag click.
func (s *shared) portBagOption(event *plugins.PluginItemActionEvent) string {
	if s.tables != nil && s.tables.defs != nil {
		if def := s.tables.defs.GetItem(event.ItemID); def != nil {
			index := event.ClickType - 1
			if index >= 0 && index < len(def.InventoryActions) {
				return def.InventoryActions[index]
			}
		}
	}
	return event.Option
}

// portBagPlannedAddable reports how much of output fits
// with the clicked bag removed, planning on a copy so the
// live inventory is untouched until the drop fits
// (Bags.PortTasks.js:25-33, 57-65).
func portBagPlannedAddable(p *game.Player, slot int, output game.Item) int {
	planned := game.NewInventory(p)
	planned.SetItems(p.Inventory().Items())
	planned.DeleteAtSlot(slot, 1, false)
	return planned.GetAddableAmount(output)
}

// portOpenBag opens a coin or reward bag
// (Bags.PortTasks.js:12-77).
func (s *shared) portOpenBag(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || !s.ready() {
		return
	}
	size := s.portCoinBagSize(event.ItemID)
	_, _, isReward := s.portRewardBagPortSize(event.ItemID)
	if size < 0 && !isReward {
		return
	}
	if s.portBagOption(event) != "Open" {
		return
	}
	if event.InterfaceID != game.InventoryInterfaceID && event.InterfaceID != 149<<16 {
		return
	}
	event.Handled = true
	p := event.Player
	item := p.Inventory().ItemAt(event.Slot)
	if item.ID() != event.ItemID || item.Amount() < 1 || portPlayerBusy(p) {
		return
	}
	if size >= 0 {
		s.portOpenCoinBag(p, event.Slot, event.ItemID, size)
	} else {
		s.portOpenRewardBag(p, event.Slot, event.ItemID)
	}
}

// portOpenCoinBag opens a port coin bag
// (Bags.PortTasks.js:12-42).
func (s *shared) portOpenCoinBag(p *game.Player, slot, itemID, size int) {
	if size >= len(portCoinBagRanges) {
		return
	}
	low, high := portCoinBagRanges[size][0], portCoinBagRanges[size][1]
	pending := s.portPendingCoinsOf(p)
	coins, kept := pending[itemID]
	if !kept || coins < low || coins > high {
		coins = low + int(mathRandFloat64()*float64(high-low+1))
	}
	payout := game.NewItem(portCoinsItemID, coins)
	if portBagPlannedAddable(p, slot, payout) != coins {
		pending[itemID] = coins
		s.portWritePendingCoins(p, pending)
		p.Inventory().Full()
		return
	}
	p.Inventory().DeleteAtSlot(slot, 1, false)
	p.Inventory().Add(payout, false)
	p.Inventory().RefreshItems()
	delete(pending, itemID)
	s.portWritePendingCoins(p, pending)
	p.SendMessage("You open the bag and find " + portFormatThousands(coins) + " coins.")
}

// portOpenRewardBag opens a port reward bag
// (Bags.PortTasks.js:44-77).
func (s *shared) portOpenRewardBag(p *game.Player, slot, itemID int) {
	tier, local := s.portRewardTable(itemID)
	if tier == nil {
		p.SendMessage("This reward bag has no supported loot table.")
		return
	}
	pending := s.portPendingRewardsOf(p)
	reward := pending[itemID]
	if !portValidReward(tier, local, reward) {
		reward = portRollReward(tier, local)
	}
	if reward == nil || reward.ItemID < 0 {
		return
	}
	output := game.NewItem(reward.ItemID, reward.Amount)
	if portBagPlannedAddable(p, slot, output) < reward.Amount {
		pending[itemID] = reward
		s.portWritePendingRewards(p, pending)
		p.Inventory().Full()
		return
	}
	p.Inventory().DeleteAtSlot(slot, 1, false)
	p.Inventory().Add(output, false)
	p.Inventory().RefreshItems()
	delete(pending, itemID)
	s.portWritePendingRewards(p, pending)
	p.SendMessage("You open the bag and find " + portFormatThousands(reward.Amount) + " x " + s.portItemName(reward.ItemID) + ".")
}

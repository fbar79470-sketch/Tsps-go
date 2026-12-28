package grandexchange

// The Grand Exchange pricing experts' Prices option
// (Prices.GrandExchange.js): ge_pricelist (237), a list of
// guide prices. Each expert's list is a cache inventory
// whose stack counts are the items' guide prices; script
// 799 (ge_pricelist) draws it under the list's title.
//
// priceLists transcribes data/ge-price-lists.json
// (SHA-256
// ad47fadae49144c0f4b14431c368df006586c4d6195438a803243e7f360d0bcd),
// in file order.

import (
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

const (
	pricelistInterface = 237 // ge_pricelist
	// pricelistList is ge_pricelist:list, taking Examine
	// (op 10) on each entry.
	pricelistList       = (pricelistInterface << 16) | 2
	pricelistListEvents = 1 << 10
	pricelistExamineOp  = 10
	// pricelistDisplayMode switches the list between its
	// two layouts.
	pricelistDisplayMode   = (pricelistInterface << 16) | 4
	pricelistDisplayModeVB = 4440 // ge_pricelist_mode
	scriptMainModalOpen    = 2524
	scriptPricelist        = 799
)

// priceList is one expert's list (a ge-price-lists.json
// entry).
type priceList struct {
	inventory int
	title     string
	items     []int
}

var priceLists = map[string]priceList{
	"Farid Morrisane (ores and bars)": {inventory: 118, title: "Ores and Bars", items: []int{436, 438, 440, 442, 444, 447, 449, 451, 453, 434, 2349, 2351, 2353, 2355, 2357, 2359, 2361, 2363, 1623, 1607, 1621, 1605, 1619, 1603, 1617, 1601, 1631, 1615, 6571, 6573, 19496, 19493}},
	"Murky Matt (runes)":              {inventory: 119, title: "Runes", items: []int{1436, 7936, 554, 555, 556, 557, 558, 559, 560, 561, 562, 563, 564, 565, 566, 9075, 21880, 4695, 4696, 4697, 4698, 4694, 4699}},
	"Bob Barter (herbs)":              {inventory: 120, title: "Herbs and Potions", items: []int{229, 227, 199, 249, 201, 251, 203, 253, 205, 255, 207, 257, 3049, 2998, 209, 259, 211, 261, 213, 263, 3051, 3000, 215, 265, 2485, 2481, 217, 267, 219, 269, 30094, 30097, 2428, 2436, 113, 2440, 2432, 2442, 2430, 3024, 2434, 3032, 9739, 12695, 2450, 6685, 26340, 27202, 2452, 11951, 21978, 22209, 3008, 3016, 12625, 187, 5937, 5940, 2446, 2448, 5943, 5952, 12905, 12913, 2444, 3040, 9998, 2438, 13064, 13066, 22461, 24635, 22449, 24623, 23685, 23697, 23709, 23721, 23733, 23745}},
	"Relobo Blinyo (logs)":            {inventory: 433, title: "Logs", items: []int{1511, 2862, 1521, 1519, 6333, 1517, 6332, 10810, 1515, 1513, 19669}},
	"Hofuthand (weapons and armour)":  {inventory: 434, title: "Weapons and Armour", items: []int{13012, 13014, 13024, 13026, 21882, 21885, 1149, 11335, 3140, 21892, 4087, 4585, 11840, 7158, 1187, 21895, 12865, 12871, 12881, 12877, 12873, 12883, 12879, 12875, 4151, 12004, 11235, 4587, 6739, 11920, 13576, 21009, 13652, 4153, 11908, 22290, 12900, 22294, 11926, 11924, 11785, 11838, 11802, 11804, 11806, 11808, 26233, 11826, 11832, 11828, 11834, 11830, 11836, 13235, 13237, 13239, 31088, 11284, 22003, 12817, 12821, 12825, 12924, 12929, 11791, 12902, 12863, 13265, 13263, 20716, 20724, 20997, 21000, 21003, 21006, 21012, 21015, 21018, 21021, 21024, 22438, 22481, 22324, 22486, 24488, 24417, 24422, 26235, 26374, 26382, 26384, 26386, 27355, 26219, 27277, 25985, 28919, 29424}},
}

// priceExpertNames is Object.keys(LISTS), in file order.
var priceExpertNames = []string{
	"Farid Morrisane (ores and bars)",
	"Murky Matt (runes)",
	"Bob Barter (herbs)",
	"Relobo Blinyo (logs)",
	"Hofuthand (weapons and armour)",
}

// openPriceLists is the list open per player (TS open
// WeakMap): its NPC's entry in priceLists.
var (
	openPriceListsMu sync.Mutex
	openPriceLists   = map[*game.Player]priceList{}
)

// openPrices is openPrices: the expert's list of guide
// prices under its title.
func (s *state) openPrices(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	list, ok := priceLists[event.DefinitionName]
	if !ok || p == nil {
		return false
	}
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	sender := senderOf(p)
	if sender != nil {
		sender.SendInterfaceRemoval()
	}
	p.SetInterfaceId(pricelistInterface)
	openPriceListsMu.Lock()
	openPriceLists[p] = list
	openPriceListsMu.Unlock()
	if sender != nil {
		slots := make([]protocol.ItemSlot, len(list.items))
		for i, id := range list.items {
			slots[i] = protocol.ItemSlot{Slot: i, ItemID: id, Quantity: guideBuyPrice(p, id)}
		}
		sender.SendInventory(list.inventory, len(list.items), slots)
	}
	sendInterfaceScript(p, scriptMainModalOpen,
		[]protocol.ScriptArg{protocol.ScriptArgInt(-1), protocol.ScriptArgInt(-1)}, nil, nil, nil)
	if sender != nil {
		sender.SendSubInterface(mainModalUID, pricelistInterface, 0)
	}
	sendInterfaceScript(p, scriptPricelist,
		[]protocol.ScriptArg{protocol.ScriptArgInt(list.inventory), protocol.ScriptArgString(list.title)}, nil, nil, nil)
	if sender != nil {
		sender.SendInterfaceFlagsRange(pricelistList, 0, len(list.items)-1, pricelistListEvents)
	}
	return true
}

// openPriceList is openList: the player's list while
// ge_pricelist is their interface.
func openPriceList(p *game.Player) (priceList, bool) {
	if p == nil || p.GetInterfaceId() != pricelistInterface {
		return priceList{}, false
	}
	openPriceListsMu.Lock()
	defer openPriceListsMu.Unlock()
	list, ok := openPriceLists[p]
	return list, ok
}

// examinePrice is examine: Examine on a list entry examines
// that item.
func (s *state) examinePrice(event *plugins.InterfaceActionClickEvent) bool {
	list, ok := openPriceList(event.Player)
	if !ok || clickOp(event) != pricelistExamineOp || !event.HasSlot ||
		event.Slot < 0 || event.Slot >= len(list.items) {
		return false
	}
	game.ExamineItem(event.Player, list.items[event.Slot], 1, shopSource(event.Player))
	return true
}

// togglePriceDisplay is toggleDisplay: the display mode
// button toggles ge_pricelist_mode while the list is open.
func (s *state) togglePriceDisplay(event *plugins.InterfaceActionClickEvent) bool {
	if _, ok := openPriceList(event.Player); !ok {
		return false
	}
	sender := senderOf(event.Player)
	if sender == nil {
		return true
	}
	value := 1
	if sender.GetVarbit(pricelistDisplayModeVB) != 0 {
		value = 0
	}
	sender.SendVarbit(pricelistDisplayModeVB, value)
	return true
}

// attachPrices is the Prices unit's attach; the guide price
// is guideBuyPrice (TS price).
func attachPrices(s *state, api *plugins.Api) {
	api.OnNpcsInteraction(priceExpertNames, map[string]plugins.NpcInteractionHandler{
		"Prices": s.openPrices,
	})
	api.OnInterfaceActionButton([]int{pricelistList}, s.examinePrice)
	api.OnInterfaceActionButton([]int{pricelistDisplayMode}, s.togglePriceDisplay)
}

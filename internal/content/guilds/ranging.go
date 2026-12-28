package guilds

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// RangingGuild (areas/RangingGuild.plugin.js, members): the
// diagonal guild door (40 Ranged, doorman refusal; Doors'
// pass-through gate carries the opener across) and the
// archery ticket exchange interface that replaces shop 1461.
const (
	rangingRequiredLevel  = 40
	rangingDoorID         = 11665 // GUILD_DOOR
	rangingDoormanID      = 6057
	rangingRefusalVariant = "standard-dialogue-attempting-to-enter-the-ranging-guild-without-40-ranged"

	ticketExchangeShopID    = 1461
	ticketExchangeInterface = 2
	ticketExchangeRows      = (2 << 16) | 2
	ticketExchangeRowFlags  = 0x43e
	ticketQuantityVarbit    = 6348
	archeryTicketID         = 1464
	maxStack                = 2147483647
)

// rangingDoorTile is the door leaf's tile; the fence runs
// diagonally, so inside is the larger x-y half-plane within
// the guild's ground-floor bounds.
var rangingDoorTile = game.Location{X: 2658, Y: 3438, Z: 0}

func rangingInsideGuild(loc game.Location) bool {
	return loc.Z == 0 && loc.X >= 2653 && loc.X <= 2687 &&
		loc.Y >= 3412 && loc.Y <= 3443 &&
		loc.X-loc.Y > rangingDoorTile.X-rangingDoorTile.Y
}

func (s *state) rangingGuardDoor(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Handled || request.ObjectID != rangingDoorID || request.Player == nil {
		return
	}
	player := request.Player
	if rangingInsideGuild(player.Location()) {
		return // leaving is never stopped
	}
	current, _ := skillLevels(player, game.SkillRanged)
	if current >= rangingRequiredLevel {
		s.diaryTask(player, "kandarin", "enter-the-ranging-guild")
		return
	}
	request.Handled = true
	s.startDialogue(player, rangingDoormanID, rangingRefusalVariant)
}

// ticketRow is one ticket-exchange row: item id, ticket
// cost per set, items per set. Transcribed from
// areas/data/ranging-guild-ticket-exchange.json (item names
// resolved through the upstream identifier table).
type ticketRow struct {
	itemID  int
	tickets int
	perSet  int
}

var ticketExchangeItems = []ticketRow{
	{47, 140, 30},   // Barb bolttips
	{1133, 150, 1},  // Studded body
	{892, 2000, 50}, // Rune arrow
	{1169, 100, 1},  // Coif
	{1135, 2400, 1}, // Green d'hide body
	{829, 2000, 20}, // Adamant javelin
}

// ticketSender is the session surface the exchange uses.
type ticketSender interface {
	SendInterface(id int)
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendVarbit(id, value int)
	GetVarbit(id int) int
	IsSubInterfaceOpen(groupID int) bool
	SendEnterAmountPrompt(title string)
}

func ticketSenderOf(player *game.Player) ticketSender {
	if player == nil || player.Session == nil {
		return nil
	}
	s, _ := player.Session.(ticketSender)
	return s
}

func (s *state) openTicketExchange(player *game.Player) {
	sender := ticketSenderOf(player)
	if sender == nil {
		return
	}
	sender.SendInterface(ticketExchangeInterface)
	sender.SendInterfaceFlagsRange(ticketExchangeRows, 0, len(ticketExchangeItems)-1, ticketExchangeRowFlags)
}

// rangingCanShop denies shop 1461 and opens the ticket
// exchange interface instead.
func (s *state) rangingCanShop(event *plugins.CanShopEvent) {
	if event == nil || !event.HasShopID || event.ShopID != ticketExchangeShopID || event.Player == nil {
		return
	}
	allow := false
	event.Allow = &allow
	s.openTicketExchange(event.Player)
}

var ticketItemOptions = map[string]string{
	"value": "value", "buy 1": "buy1", "buy 5": "buy5", "buy x": "buyX",
}

// ticketOptionsByQuantity maps quantity mode -> action ->
// meaning; script 3640's default options cover other modes.
var ticketOptionsByQuantity = []map[int]string{
	{1: "value", 3: "buy1", 4: "buy5", 5: "buyX"},
	{1: "buy1", 2: "value", 4: "buy5", 5: "buyX"},
	{1: "buy5", 2: "value", 3: "buy1", 5: "buyX"},
	{1: "buyX", 2: "value", 3: "buy1", 4: "buy5"},
}

func ticketRowFromClick(event *plugins.InterfaceActionClickEvent) *ticketRow {
	if !event.HasGroupID || event.GroupID != ticketExchangeInterface ||
		!event.HasChildID || event.ChildID != ticketExchangeRows&0xffff {
		return nil
	}
	if !event.HasSlot || event.Slot < 0 || event.Slot >= len(ticketExchangeItems) {
		return nil
	}
	row := &ticketExchangeItems[event.Slot]
	if event.HasItemID && event.ItemID >= 0 && event.ItemID != row.itemID {
		return nil
	}
	return row
}

func ticketActionFromClick(player *game.Player, event *plugins.InterfaceActionClickEvent) string {
	if event.HasOption {
		if action, ok := ticketItemOptions[strings.TrimSpace(lower(event.Option))]; ok {
			return action
		}
	}
	mode := 0
	if sender := ticketSenderOf(player); sender != nil {
		mode = sender.GetVarbit(ticketQuantityVarbit)
	}
	options := ticketOptionsByQuantity[0]
	if mode >= 0 && mode < len(ticketOptionsByQuantity) {
		options = ticketOptionsByQuantity[mode]
	}
	return options[event.Action]
}

func ticketMaximumSets(player *game.Player, row *ticketRow) int {
	inv := player.Inventory()
	if inv == nil {
		return 0
	}
	affordable := inv.GetAmount(archeryTicketID) / row.tickets
	if affordable < 1 {
		return 0
	}
	addable := inv.GetAddableAmount(game.NewItem(row.itemID, maxStack))
	return min(affordable, addable/row.perSet)
}

func ticketBuySets(player *game.Player, row *ticketRow, requested int) int {
	if requested < 1 {
		return 0
	}
	maximum := ticketMaximumSets(player, row)
	if maximum < 1 {
		if player.Inventory().GetAmount(archeryTicketID) < row.tickets {
			player.SendMessage("You don't have enough Archery tickets.")
		} else {
			player.SendMessage("You couldn't hold all those items.")
		}
		return 0
	}
	sets := min(requested, maximum)
	inv := player.Inventory()
	inv.DeleteNumber(archeryTicketID, sets*row.tickets)
	inv.Adds(row.itemID, sets*row.perSet)
	return sets
}

func thousands(n int) string {
	s := fmt.Sprintf("%d", n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func itemExamine(player *game.Player, id int) string {
	if player == nil || id <= 0 {
		return ""
	}
	if src, ok := player.ItemDefinitions().(interface{ ItemExamine(int) string }); ok && src != nil {
		return src.ItemExamine(id)
	}
	return ""
}

// rangingTicketClick handles interface 2 clicks while it is
// open: quantity-mode children 6-9, then the item rows.
func (s *state) rangingTicketClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	sender := ticketSenderOf(player)
	if sender == nil || !sender.IsSubInterfaceOpen(ticketExchangeInterface) {
		return
	}
	if event.HasGroupID && event.GroupID == ticketExchangeInterface &&
		event.HasChildID && event.ChildID >= 6 && event.ChildID <= 9 && event.Action == 1 {
		event.Handled = true
		sender.SendVarbit(ticketQuantityVarbit, event.ChildID-6)
		return
	}
	row := ticketRowFromClick(event)
	if row == nil {
		return
	}
	if event.Action == 10 || (event.HasOption && strings.TrimSpace(lower(event.Option)) == "examine") {
		event.Handled = true
		player.SendMessage(itemExamine(player, row.itemID))
		return
	}
	action := ticketActionFromClick(player, event)
	if action == "" {
		return
	}
	event.Handled = true
	switch action {
	case "value":
		player.SendMessage(fmt.Sprintf("%s %s cost %s Archery tickets.",
			thousands(row.perSet), player.ItemName(row.itemID), thousands(row.tickets)))
	case "buy1":
		ticketBuySets(player, row, 1)
	case "buy5":
		ticketBuySets(player, row, 5)
	default: // buyX
		maximum := ticketMaximumSets(player, row)
		if maximum < 1 {
			ticketBuySets(player, row, 1)
			return
		}
		player.SetEnteredAmountAction(&game.EnteredAmountAction{
			Execute: func(amount int) {
				if sender := ticketSenderOf(player); sender == nil || !sender.IsSubInterfaceOpen(ticketExchangeInterface) {
					return
				}
				ticketBuySets(player, row, min(maximum, max(0, amount)))
			},
		})
		sender.SendEnterAmountPrompt(fmt.Sprintf("How many sets would you like to buy? (0 - %s)", thousands(maximum)))
	}
}

// RangingGuildPlugin is the registered RangingGuild plugin.
var RangingGuildPlugin = plugins.Plugin{
	Name:        "RangingGuild",
	Description: "Lets players through the Ranging Guild door only with 40 Ranged, the doorman turning others away.",
	Members:     true,
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnCustomEvent("door:toggle", shared.rangingGuardDoor)
		api.OnCanShop(shared.rangingCanShop)
		api.OnInterfaceActionClick(shared.rangingTicketClick)
	},
}

func init() { plugins.Register(RangingGuildPlugin) }

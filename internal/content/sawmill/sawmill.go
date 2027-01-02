// Package sawmill is the Go port of Sawmill
// (plugins/npcs/Sawmill.plugin.js, 187 lines, plus
// plugins/npcs/data/sawmill.json, 28 lines, transcribed
// below — no verbatim import; Phase 96, PHASE96_PLAN.md).
//
// Sawmill operators: Buy-plank (and Talk-to's "Yes, please
// make me some planks.") opens the skillmulti menu; the
// choice converts plank by plank on the spot — a coupon for
// that plank pays the fee instead of coins (used before a
// voucher, which is then kept), otherwise coins, and a
// carried voucher doubles one log when there is room for
// the extra plank. A log used on an operator makes one
// plank straight away. A carried plank sack takes planks
// before the inventory ("storage:gather"; no Go answerer
// for the sack yet, so Stored stays 0 — named gap).
// Trade / housing supplies open the Construction supplies
// shop (shops.json), not this plugin.
package sawmill

import (
	"fmt"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	lastAmountAttribute = "sawmill:last-amount"
	sawdustLifetime     = 200 // rsprox: 199 ticks left on its first tick
	sawdustID           = 9468
	coinsID             = 995
	voucherID           = 28628
	menuTitle           = "How many do you wish to make?"
	menuMode            = 0
	chatTypeSpam        = 105 // protocol.ChatTypeSpam

	noLogsMessage    = "You'll need to bring me some more logs."
	noCoinsMessage   = "Those planks cost %d coins. You don't have enough money for all of them."
	couponsMessage   = "You redeem %d sawmill coupons to pay for some planks."
	normalPlankID    = 960
	mahoganyPlankID  = 8782
	mahoganyDiaryAmt = 20
)

type plankRow struct {
	name   string
	log    int
	plank  int
	cost   int
	coupon int // 0 = none (rosewood)
}

// planks is sawmill.json's planks table, transcribed.
var planks = []plankRow{
	{"Wood", 1511, 960, 100, 32083},
	{"Oak", 1521, 8778, 250, 32085},
	{"Teak", 6333, 8780, 500, 34068},
	{"Mahogany", 6332, 8782, 1500, 34070},
	{"Camphor", 32904, 31432, 2500, 34072},
	{"Ironwood", 32907, 31435, 5000, 34074},
	{"Rosewood", 32910, 31438, 7500, 0},
}

var operators = map[string]bool{
	"Sawmill operator": true,
	"Sawmill Operator": true,
}

func priceLabel(row plankRow) string {
	return fmt.Sprintf("%s - %sgp", row.name, thousands(row.cost))
}

func thousands(n int) string {
	s := strconv.Itoa(n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func rowForLog(logID int) *plankRow {
	for i := range planks {
		if planks[i].log == logID {
			return &planks[i]
		}
	}
	return nil
}

type shared struct {
	api  *plugins.Api
	emit func(name string, payload any)
}

var instance = &shared{}

// Ground-item seams for the sawdust stack, installed by
// cmd/server like firemaking's. GetGroundItem has no
// private-area scoping in Go (the firemaking precedent).
var (
	registerGroundItem func(*game.ItemOnGround)
	getGroundItem      func(owner string, itemID int, loc game.Location) *game.ItemOnGround
)

// SetRegisterGroundItem installs the ground-stack register.
func SetRegisterGroundItem(fn func(*game.ItemOnGround)) { registerGroundItem = fn }

// SetGetGroundItem installs the ground-stack lookup.
func SetGetGroundItem(fn func(owner string, itemID int, loc game.Location) *game.ItemOnGround) {
	getGroundItem = fn
}

func (s *shared) emitEvent(name string, payload any) {
	if s != nil && s.emit != nil {
		s.emit(name, payload)
	}
}

func say(player *game.Player, npcID int, text string) {
	if player == nil || player.GetDialogueManager() == nil {
		return
	}
	player.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewNpcDialogue(0, npcID, text)).
		Add(game.NewEndDialogue(1)))
}

// givePlank: a carried plank sack takes the plank first
// ("storage:gather"); otherwise the inventory does.
func (s *shared) givePlank(player *game.Player, plankID int) {
	req := &woodcutting.StorageGatherRequest{Player: player, ItemID: plankID, Amount: 1}
	s.emitEvent("storage:gather", req)
	if req.Stored == 0 {
		player.Inventory().Adds(plankID, 1)
	}
}

// convert makes planks plank-by-plank until the amount, the
// logs, or the coins and coupons run out. Returns made
// (voucher doubles count 2).
func (s *shared) convert(player *game.Player, npcID int, row *plankRow, amount int) int {
	if player == nil || row == nil {
		return 0
	}
	inv := player.Inventory()
	if inv == nil {
		return 0
	}
	if !inv.Contains(row.log) {
		say(player, npcID, noLogsMessage)
		return 0
	}
	made, redeemed := 0, 0
	coinsSpent, vouchersUsed := 0, 0 // Phase 246 lifetime totals
	shortOfCoins := false
	for i := 0; i < amount && inv.Contains(row.log); i++ {
		if row.coupon != 0 && inv.Contains(row.coupon) {
			inv.Delete(row.coupon, 1)
			inv.Delete(row.log, 1)
			s.givePlank(player, row.plank)
			made++
			redeemed++
			continue
		}
		if inv.GetAmount(coinsID) < row.cost {
			shortOfCoins = true
			break
		}
		inv.Delete(coinsID, row.cost)
		coinsSpent += row.cost
		inv.Delete(row.log, 1)
		doubled := inv.Contains(voucherID) && inv.GetFreeSlots() >= 2
		if doubled {
			inv.Delete(voucherID, 1)
			vouchersUsed++
		}
		s.givePlank(player, row.plank)
		if doubled {
			s.givePlank(player, row.plank)
			made += 2
		} else {
			made++
		}
	}
	if redeemed > 0 {
		player.SendTypedMessage(chatTypeSpam, fmt.Sprintf(couponsMessage, redeemed), "")
	}
	if shortOfCoins {
		say(player, npcID, fmt.Sprintf(noCoinsMessage, row.cost))
	}
	if made > 0 {
		// Phase 246: count the conversion lifetime.
		player.SetAttribute(planksMadeAttr246,
			attr246(player, planksMadeAttr246)+made)
		player.SetAttribute(coinsSpentAttr246,
			attr246(player, coinsSpentAttr246)+coinsSpent)
		player.SetAttribute(couponsRedeemedAttr246,
			attr246(player, couponsRedeemedAttr246)+redeemed)
		player.SetAttribute(vouchersUsedAttr246,
			attr246(player, vouchersUsedAttr246)+vouchersUsed)
		s.dropSawdust(player)
	}
	if made > 0 && row.plank == normalPlankID {
		s.emitEvent("diary:task", map[string]any{
			"player": player, "diary": "varrock",
			"task": "make-a-normal-plank-at-the-sawmill",
		})
	}
	if row.plank == mahoganyPlankID && made >= mahoganyDiaryAmt {
		s.emitEvent("diary:task", map[string]any{
			"player": player, "diary": "varrock",
			"task": "make-20-mahogany-planks-in-one-go",
		})
	}
	return made
}

func (s *shared) dropSawdust(player *game.Player) {
	if registerGroundItem == nil {
		return
	}
	loc := player.Location()
	if getGroundItem != nil && getGroundItem("", sawdustID, loc) != nil {
		return
	}
	dust := game.NewItemOnGround(game.GroundItemSeenByEveryone, "", loc,
		sawdustID, 1, nil, false, -1, false, nil)
	dust.SetDespawnDelay(sawdustLifetime)
	registerGroundItem(dust)
}

func logsHeld(player *game.Player) int {
	inv := player.Inventory()
	if inv == nil {
		return 0
	}
	sum := 0
	for _, row := range planks {
		sum += inv.GetAmount(row.log)
	}
	return sum
}

func (s *shared) openPlankMenu(player *game.Player, npcID int) {
	if player == nil {
		return
	}
	maxAmount := logsHeld(player)
	lastAmount := maxAmount
	if remembered, ok := attributeInt(player.GetAttribute(lastAmountAttribute)); ok && remembered > 0 {
		lastAmount = remembered
	}
	items := make([]int, len(planks))
	labels := make([]string, len(planks))
	for i, row := range planks {
		items[i] = row.log
		labels[i] = priceLabel(row)
	}
	menu := game.NewCreationMenu(menuTitle, items, func(logID, amount int) {
		player.SetAttribute(lastAmountAttribute, amount)
		s.convert(player, npcID, rowForLog(logID), amount)
	}, game.CreationMenuOptions{
		Labels: labels, MaxAmount: &maxAmount, LastAmount: &lastAmount, Mode: menuMode,
	})
	if player.Session == nil {
		return
	}
	sender, ok := player.Session.(game.CreationMenuSender)
	if !ok {
		return
	}
	lastItem, hasLastItem := player.CreationMenuLastItem()
	sender.SendCreationMenu(menu, player.ItemName, lastItem, hasLastItem)
}

// attributeInt coerces a saved attribute with the
// Number.isInteger rule (int, or integral float).
func attributeInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		if n == float64(int(n)) {
			return int(n), true
		}
	}
	return 0, false
}

func (s *shared) buyPlank(e *plugins.NpcInteractionEvent) bool {
	s.openPlankMenu(e.Player, e.NpcID)
	return true
}

// useLogOnOperator: a log used on an operator becomes one
// plank on the spot, as captured (no menu).
func (s *shared) useLogOnOperator(e *plugins.PluginItemOnNpcEvent) {
	row := rowForLog(e.ItemID)
	if row == nil || !operators[e.DefinitionName] {
		return
	}
	e.Handled = true
	s.convert(e.Player, e.NpcID, row, 1)
}

// plankMaking handles Talk-to's "Yes, please make me some
// planks." — the transcript's Plank-making action. The
// conversation closes the chatbox as it ends, so the menu
// opens the tick after.
func (s *shared) plankMaking(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Action != "open_interface" || event.Target != "Plank-making" {
		return
	}
	if !operators[event.DefinitionName] {
		return
	}
	event.Handled = true
	event.End = true
	player, npcID := event.Player, event.NPCID
	if s.api == nil {
		return
	}
	tm := s.api.GetTaskManager()
	if tm == nil {
		return
	}
	tm.Schedule(game.NewTask(1, func(int64) bool {
		if player != nil && player.IsRegistered() &&
			(player.GetDialogueManager() == nil || !player.GetDialogueManager().IsActive()) &&
			!hasInterruptibleInterface(player) {
			s.openPlankMenu(player, npcID)
		}
		return true
	}))
}

func hasInterruptibleInterface(player *game.Player) bool {
	if player == nil || player.Session == nil {
		return false
	}
	sender, ok := player.Session.(interface{ HasInterruptibleInterface() bool })
	return ok && sender.HasInterruptibleInterface()
}

// Plugin is the registered Sawmill plugin value.
var Plugin = plugins.Plugin{
	Name:        "Sawmill",
	Description: "Sawmill operators: Buy-plank turns logs and coins into planks, with the amount menu and the Wiki's refusal messages.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.api = api
		instance.emit = api.EmitCustomEvent
		api.PersistAttribute(lastAmountAttribute)
		api.OnNpcInteraction("Sawmill operator", map[string]plugins.NpcInteractionHandler{
			"Buy-plank": instance.buyPlank,
		})
		api.OnNpcInteraction("Sawmill Operator", map[string]plugins.NpcInteractionHandler{
			"Buy-plank": instance.buyPlank,
		})
		api.OnCustomEvent("npc-dialogue:action", instance.plankMaking)
		noted := false
		api.OnItemOnNpc(instance.useLogOnOperator, &plugins.ItemUseFilter{Noted: &noted})
		registerSawmillScoreboard246(api)
	},
}

func init() { plugins.Register(Plugin) }

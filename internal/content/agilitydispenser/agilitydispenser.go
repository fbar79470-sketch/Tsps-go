// The Wilderness Agility Course's Agility dispenser
// (AgilityDispenser.plugin.js, 304 lines, at upstream
// commit bfd81e3): a completed lap (heard through
// "agility:lap") makes a Wilderness agility ticket
// available at the dispenser and, once the 150,000-coin
// fee is paid, a reward too, adding one to the reward
// streak. Tag hands over the ticket and sends the
// streak-tiered noted loot into an open looting bag (with
// a free slot an unnoted extra, 1/40 a medium clue); Pay
// takes the fee (and gives a looting bag to a player
// without one) and leaving the course loses it; Redeem
// trades every ticket for Agility XP. The flags and the
// streak are the recorded varbits, kept as saved
// attributes and resent at login.
//
// RESIDUALS (recorded, not silent):
//   - (a) No treasure-trails or looting-bag consumer
//     exists in Go (Phase 66 scope boundary): the emits
//     fire unanswered and TS's fallbacks apply — a paid
//     Tag always answers the "no-bag" box today, and the
//     clue award is the plain medium scroll unless the
//     player already carries one.
//   - (b) The Brimhaven Arena is a different plugin's
//     ground and stays unported; this dispenser is the
//     Wilderness course's, whose obstacles Phase 58
//     ported, so its lap and obstacle-start events are
//     live.
package agilitydispenser

import (
	"math/rand/v2"
	"strconv"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The dispenser's saved attributes
// (AgilityDispenser.plugin.js:12-16).
const (
	// DepositAttribute is the paid-fee flag.
	DepositAttribute = "agility-dispenser:deposit"
	// RewardAttribute is the unclaimed-reward flag.
	RewardAttribute = "agility-dispenser:reward"
	// TicketAttribute is the unclaimed-ticket flag.
	TicketAttribute = "agility-dispenser:ticket"
	// PaymentWarningAttribute is the "don't ask again"
	// flag.
	PaymentWarningAttribute = "agility-dispenser:payment-warning"
	// StreakAttribute is the reward streak length.
	StreakAttribute = "agility-dispenser:streak"
)

// courseKey is the Wilderness course's agility:lap course
// key (AgilityDispenser.plugin.js:11 COURSE_KEY).
const courseKey = "wilderness"

// stateName names one of the five dispenser states, the
// TS ATTRIBUTES keys (AgilityDispenser.plugin.js:18-21).
type stateName int

const (
	stateDeposit stateName = iota
	stateReward
	stateTicket
	statePaymentWarning
	stateStreak
)

// attributeKeys maps each state to its saved attribute,
// in ATTRIBUTES order (the login resend walks this
// order).
var attributeKeys = []struct {
	state stateName
	key   string
}{
	{stateDeposit, DepositAttribute},
	{stateReward, RewardAttribute},
	{stateTicket, TicketAttribute},
	{statePaymentWarning, PaymentWarningAttribute},
	{stateStreak, StreakAttribute},
}

// dispenser is the plugin's per-registration state: the
// TS module-level state (api, the paid Set, the watcher)
// as struct fields, per the Phase 21 race fix. One
// instance serves the registered Plugin value; tests
// build their own with newDispenser.
type dispenser struct {
	api  *plugins.Api
	emit func(name string, payload any)
	// tables carries the loaded rows. Nil until the
	// coordinator installs them (SetTables, before hub
	// Load — the ralosrise wiring precedent); a nil table
	// degrades the dispenser options to fall-through
	// (no ticket id is known), while the lap, login and
	// logout bookkeeping still maintains the attributes
	// (their varbit sends are skipped without ids).
	tables *Tables
	// tasks is the directly-set TaskManager override
	// (unit tests set it); production leaves it nil and
	// resolves through the api instead — a Register-time
	// capture would read nil, because the TaskManager
	// installs after Load.
	tasks *game.TaskManager
	// paid is the set of players whose fee is live (TS
	// the paid Set): the watcher forfeits their payment
	// when they leave the course.
	paid map[*game.Player]bool
	// watching reports whether the paid-player watch task
	// is running (TS watcher != null).
	watching bool
	// prompt is the directly-set multi-chatbox prompt
	// override (unit tests set it); production leaves it
	// nil and resolves Api.SendMultiChatboxPrompt at call
	// time.
	prompt func(player *game.Player, title string, pairs ...any) bool
	// randFloat is the injectable roll source (TS
	// Math.random); production leaves it nil and rolls
	// math/rand/v2.
	randFloat func() float64
}

// newDispenser builds a dispenser instance.
func newDispenser() *dispenser {
	return &dispenser{paid: make(map[*game.Player]bool)}
}

// shared is the instance behind Plugin; SetTables
// operates on it.
var shared = newDispenser()

// registerGroundItem adds a ground stack to the world
// (the firemaking precedent: installed through
// SetRegisterGroundItem by cmd/server; nil means
// uninstalled and a give() overflow goes nowhere).
var registerGroundItem func(item *game.ItemOnGround)

// SetRegisterGroundItem installs the ground-stack adder
// on the package plugin (the firemaking precedent).
func SetRegisterGroundItem(fn func(item *game.ItemOnGround)) {
	registerGroundItem = fn
}

func init() {
	plugins.Register(Plugin)
}

// SetTables installs the loaded tables for the registered
// Plugin value (TS: the data file, resolved at load).
// cmd/server calls it before hub Load; it defaults to
// nil.
func SetTables(t *Tables) { shared.tables = t }

// TablesInstalled returns the installed tables for the
// registered Plugin value (for tests).
func TablesInstalled() *Tables { return shared.tables }

// Plugin is the registered AgilityDispenser plugin value.
var Plugin = shared.plugin()

func (d *dispenser) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "AgilityDispenser",
		Description: "The Wilderness Agility Course dispenser: lap tickets, the 150,000 coin fee and reward streak, and tag, pay and redeem for loot or XP.",
		Members:     true,
		Register: func(api *plugins.Api) {
			d.api = api
			d.emit = api.EmitCustomEvent
			d.register(api)
		},
	}
}

// register wires the hooks (AgilityDispenser.plugin.js
// register, lines 293-304): the five persisted
// attributes, the lap and obstacle-start listeners, the
// dispenser's Tag/Pay/Redeem options, and login/logout.
// Attach-only, per the TS register shape.
func (d *dispenser) register(api *plugins.Api) {
	api.PersistAttribute(DepositAttribute, 0)
	api.PersistAttribute(RewardAttribute, 0)
	api.PersistAttribute(TicketAttribute, 0)
	api.PersistAttribute(PaymentWarningAttribute, 0)
	api.PersistAttribute(StreakAttribute, 0)
	api.OnCustomEvent(agility.LapEventName, d.onLap)
	api.OnCustomEvent(agility.ObstacleStartEventName, d.onObstacleStart)
	api.OnObjectInteractionNamed("Agility dispenser", map[string]plugins.ObjectInteractionHandler{
		"Tag":    d.tag,
		"Pay":    d.pay,
		"Redeem": d.redeem,
	})
	api.OnPlayerLogin(d.login)
	api.OnPlayerLogout(d.logout)
}

// ---- small helpers ----

// emitEvent emits a custom event through the captured
// emit func; a nil emit (before Register) drops the
// emit, which is the no-hooks default for every query
// (the ralosrise precedent).
func (d *dispenser) emitEvent(name string, payload any) {
	if d == nil || d.emit == nil {
		return
	}
	d.emit(name, payload)
}

// roll draws one roll in [0, 1) (TS Math.random).
func (d *dispenser) roll() float64 {
	if d != nil && d.randFloat != nil {
		return d.randFloat()
	}
	return rand.Float64()
}

// taskManager resolves the world's TaskManager lazily:
// the hub installs it after plugin Load (nil until
// installed, per the hub contract), so a Register-time
// capture reads nil in production. The live Api value
// wins when present; the directly-set tasks field is the
// unit-test override.
func (d *dispenser) taskManager() *game.TaskManager {
	if d == nil {
		return nil
	}
	if d.api != nil {
		if tm := d.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return d.tasks
}

// attributeInt reads a persisted integer attribute (TS
// Number(player.getAttribute(key)) || 0): the save
// restore may hand back int or float64, both read here.
func attributeInt(player *game.Player, key string) int {
	if player == nil {
		return 0
	}
	switch value := player.GetAttribute(key).(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	case float32:
		return int(value)
	case uint64:
		return int(value)
	}
	return 0
}

// get reads one dispenser state (TS get,
// AgilityDispenser.plugin.js:28).
func (d *dispenser) get(player *game.Player, state stateName) int {
	for _, entry := range attributeKeys {
		if entry.state == state {
			return attributeInt(player, entry.key)
		}
	}
	return 0
}

// varbitID resolves a state's varbit id from the tables
// (-1 without tables: the send is skipped).
func (d *dispenser) varbitID(state stateName) int {
	if d == nil || d.tables == nil {
		return -1
	}
	switch state {
	case stateDeposit:
		return d.tables.DepositVarbit
	case stateReward:
		return d.tables.RewardVarbit
	case stateTicket:
		return d.tables.TicketVarbit
	case statePaymentWarning:
		return d.tables.PaymentWarningVarbit
	case stateStreak:
		return d.tables.StreakVarbit
	}
	return -1
}

// varbitSender is the session's varbit send seam (the
// slayer precedent: no-op without one).
type varbitSender interface{ SendVarbit(id, value int) }

// sendVarbit sends one varbit (no-op without a session,
// a sender, or a resolved id).
func sendVarbit(player *game.Player, id, value int) {
	if player == nil || player.Session == nil || id < 0 {
		return
	}
	if sender, ok := player.Session.(varbitSender); ok {
		sender.SendVarbit(id, value)
	}
}

// set writes one dispenser state and sends its varbit
// (TS set, AgilityDispenser.plugin.js:33-36).
func (d *dispenser) set(player *game.Player, state stateName, value int) {
	if player == nil {
		return
	}
	for _, entry := range attributeKeys {
		if entry.state == state {
			player.SetAttribute(entry.key, value)
			break
		}
	}
	sendVarbit(player, d.varbitID(state), value)
}

// messageBox shows a message box over the chatbox (TS
// messageBox, AgilityDispenser.plugin.js:38-41): a
// statement dialogue whose line also lands in the chat
// log with <br> stripped (game.SendStatementDialogue's
// sendBoxChatLine, the ralosrise precedent).
func messageBox(player *game.Player, text string) {
	if player == nil {
		return
	}
	game.SendStatementDialogue(player, text, true)
}

// itemName reads an item's display name through the
// player's installed definition source (TS itemName,
// AgilityDispenser.plugin.js:29: ItemDefinition.forId(id)
// .getName(); Player.ItemName is the Go route to the
// same Store).
func itemName(player *game.Player, id int) string {
	if player == nil {
		return ""
	}
	return player.ItemName(id)
}

// stackable answers IsStackable through the player's
// definition source (TS ItemDefinition.forId(id)
// .isStackable()), defaulting false without one.
func stackable(player *game.Player, id int) bool {
	if player == nil {
		return false
	}
	if src := player.ItemDefinitions(); src != nil {
		return src.IsStackable(id)
	}
	return false
}

// weighted picks one entry by weight (TS weighted,
// AgilityDispenser.plugin.js:43-51): a roll in
// [0, total), weights subtracted in order, the last
// entry on an exact-boundary roll. weightOf reads each
// entry's weight.
func (d *dispenser) weightedIndex(count int, weightOf func(i int) int) int {
	total := 0
	for i := 0; i < count; i++ {
		total += weightOf(i)
	}
	roll := d.roll() * float64(total)
	for i := 0; i < count; i++ {
		roll -= float64(weightOf(i))
		if roll < 0 {
			return i
		}
	}
	return count - 1
}

// between draws a uniform integer in [low, high] (TS
// between, AgilityDispenser.plugin.js:53).
func (d *dispenser) between(low, high int) int {
	return low + int(d.roll()*float64(high-low+1))
}

// rollReward rolls one paid lap's noted resource and
// noted armour by the streak's tier (TS rollReward,
// AgilityDispenser.plugin.js:62-67). Nil without tables.
func (d *dispenser) rollReward(streak int) []LootItem {
	if d == nil || d.tables == nil {
		return nil
	}
	tier := d.tables.TierFor(streak)
	if tier == nil || len(tier.Resources) == 0 || len(tier.Armour) == 0 {
		return nil
	}
	resource := tier.Resources[d.weightedIndex(len(tier.Resources), func(i int) int { return tier.Resources[i].Weight })]
	armour := tier.Armour[d.weightedIndex(len(tier.Armour), func(i int) int { return tier.Armour[i].Weight })]
	return []LootItem{
		{ID: resource.NotedID, Amount: d.between(resource.Low, resource.High)},
		{ID: armour.NotedID, Amount: 1},
	}
}

// give hands an item over: into the inventory, or the
// player's own ground item on their tile when it won't
// fit (TS give, AgilityDispenser.plugin.js:70-78). The
// inventory add defers its refresh: every give caller
// refreshes once at the end, as TS's refreshItems calls
// do (the TS packet tests count one snapshot per Tag).
func give(player *game.Player, id, amount int) {
	if player == nil || id <= 0 || amount <= 0 {
		return
	}
	inventory := player.Inventory()
	if inventory.GetFreeSlots() > 0 || (stackable(player, id) && inventory.GetAmount(id) > 0) {
		inventory.Add(game.NewItem(id, amount), false)
		return
	}
	if registerGroundItem != nil {
		registerGroundItem(game.NewItemOnGround(
			game.GroundItemSeenByPlayer, player.Username, player.Location(),
			id, amount, nil, false, -1, false, nil))
	}
}

// formatXP renders an XP amount with en-US thousands
// separators (TS xp.toLocaleString("en-US")).
func formatXP(xp int) string {
	if xp < 0 {
		return "-" + formatXP(-xp)
	}
	digits := strconv.Itoa(xp)
	if len(digits) <= 3 {
		return digits
	}
	var out []byte
	for i, digit := range []byte(digits) {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, digit)
	}
	return string(out)
}

package construction

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Servants is the Go port of the upstream Servants unit
// (Servants.Construction.js, 831 lines): hiring at the
// Servants' Guild, the Chief servant, and the hired servant's
// work in the house — pay, tasks (fetch from bank, cook,
// un-note items, sawmill run), servant dialogue, following
// and teleporting within the house.
//
// The servant lives in the house save map under "servant"
// ({id, pay, cargo, lastTask, greet}) plus "servantMoney"
// for the money bag; the save stays a map[string]any, never
// a Go struct (the persist rule, PHASE60_PLAN.md §2).
//
// Dialogue plays through the DialogueChainBuilder (the
// slayer say() precedent): each NPC line carries the
// servant's real NPC id, so the speaker resolves from the
// NPC definition instead of speaking as NPC id 0 (the
// Phase 54 lesson — the named-playback StartNamedRequest
// carries DefinitionName + DefinitionID for the same reason,
// and the builder path needs the same real id).
//
// Gaps (fail closed, no engine code invented):
//   - No NPC removal seam exists in Go (no RemoveNpc/
//     Despawn on Api or game.NPC): a dismissed or
//     leaving servant is hidden with Visible=false; the
//     NPC object stays registered until a despawn seam
//     lands.
//   - No house-instance entry location exists in Slice A
//     (Slice B's PlayerHouseInstance): greetGuests cannot
//     walk the servant to the door, and the servant spawns
//     at the owner's location.
//   - No furniture-at lookup exists in Slice A (Slice B's
//     getFurnitureAt): the bell-pull and money-bag clicks
//     match by object name/id against the tables instead.

// ---------------------------------------------------------------------------
// Constants (Servants.Construction.js)
// ---------------------------------------------------------------------------

// ServantFullPay is the work a wage buys (Servants.Construction.js:33-36):
// 16 points; an errand costs 2, sending held items back 1.
const ServantFullPay = 16
const servantErrandCost = 2
const servantTakeBackCost = 1

// servantMealCost is the pay cost of a served meal
// (Servants.Construction.js:37: tea 1, dinner 2, drinks 0).
var servantMealCost = map[string]int{"tea": 1, "dinner": 2, "drinks": 0}

// servantMealTicks is the wait for a meal
// (Servants.Construction.js:39: tea 40 ticks, drinks 27;
// dinner takes the servant's own ticks).
var servantMealTicks = map[string]int{"tea": 40, "drinks": 27}

// servantTaskTypes are the last-task varbit values
// (Servants.Construction.js:40).
var servantTaskTypes = map[string]int{"bank": 1, "unnote": 2, "fetch": 3, "sawmill": 4}

// servantTaskLabels are the repeat-task menu labels
// (Servants.Construction.js:41).
var servantTaskLabels = map[string]string{
	"bank": "Take to bank", "unnote": "Un-note",
	"fetch": "Fetch from bank", "sawmill": "Take to sawmill",
}

// servantTeas are the cup-of-tea item ids by kitchen tier
// (Servants.Construction.js:59: CUP_OF_TEA_9/11/13 —
// ItemIdentifiers.ts:6879/6882/6885).
var servantTeas = [3]int{7730, 7733, 7736}

// servantDrinks maps a kitchen barrel buildable key to the
// drink item id (Servants.Construction.js:60-62: BEER_3,
// CIDER_3, ASGARNIAN_ALE_3, GREENMANS_ALE_3,
// DRAGON_BITTER_3, CHEFS_DELIGHT_3 —
// ItemIdentifiers.ts:6889-6903).
var servantDrinks = map[string]int{
	"BEER_BARREL": 7740, "CIDER_BARREL": 7752,
	"ASGARNIAN_ALE_BARREL": 7744, "GREENMANS_ALE_BARREL": 7746,
	"DRAGON_BITTER_BARREL": 7748, "CHEFS_DELIGHT_BARREL": 7754,
}

// servantHouseItems are the house cups and drinks that cannot
// leave the house (Servants.Construction.js:63-65: the teas
// and their +1 dose-down, EMPTY_CUP_3 7728,
// PORCELAIN_CUP_2 7732, PORCELAIN_CUP_3 7735,
// BEER_GLASS_4 7742, and the drinks above).
var servantHouseItems = []int{
	7730, 7731, 7733, 7734, 7736, 7737, 7728, 7732, 7735, 7742,
	7740, 7752, 7744, 7746, 7748, 7754,
}

// servantFetchLabels are the fetch menu's material labels
// (Servants.Construction.js:49-51), in menu order.
var servantFetchLabels = []string{
	"Wooden planks", "Oak planks", "Teak planks", "Mahogany planks",
	"Soft clay", "Limestone brick", "Steel bar", "Cloth",
	"Gold leaf", "Marble block", "Magic housing stone",
}

// servantFetchMaterialNames are the fetch materials' display
// names, in the same order as servantFetchLabels
// (Servants.Construction.js:47-48: PLANK, OAK_PLANK,
// TEAK_PLANK, MAHOGANY_PLANK, SOFT_CLAY, LIMESTONE_BRICK,
// STEEL_BAR, BOLT_OF_CLOTH, GOLD_LEAF, MARBLE_BLOCK,
// MAGIC_STONE).
var servantFetchMaterialNames = []string{
	"Plank", "Oak plank", "Teak plank", "Mahogany plank",
	"Soft clay", "Limestone brick", "Steel bar", "Bolt of cloth",
	"Gold leaf", "Marble block", "Magic stone",
}

// servantFetchPages are the fetch list's pages
// (Servants.Construction.js:53: "More..." on the last one
// goes back to the first).
var servantFetchPages = [][2]int{{0, 4}, {4, 8}, {8, 11}}

// servantSawmillLogs are the sawmill log display names in
// recipe order (Servants.Construction.js:54-58).
var servantSawmillLogs = []string{
	"Logs", "Oak logs", "Teak logs", "Mahogany logs",
	"Camphor logs", "Ironwood logs", "Rosewood logs",
}

// servantSawmillFees are the sawmill fees per log, in the
// same order (Servants.Construction.js:54-58: 100/250/500/
// 1500/2500/5000/7500).
var servantSawmillFees = []int{100, 250, 500, 1500, 2500, 5000, 7500}

// servantSawmillPlanks are the sawmill output plank display
// names, in the same order.
var servantSawmillPlanks = []string{
	"Plank", "Oak plank", "Teak plank", "Mahogany plank",
	"Camphor plank", "Ironwood plank", "Rosewood plank",
}

// servantMoneyBagMax is the money bag's cap
// (Servants.Construction.js changeServantMoney: 3,000,000).
const servantMoneyBagMax = 3000000

// servantMoneyBagKey is the money-bag buildable key
// (Servants.Construction.js: SERVANTS_MONEYBAG).
const servantMoneyBagKey = "SERVANTS_MONEYBAG"

// ---------------------------------------------------------------------------
// Resolved ids (filled at register from the cache; 0 means
// uninstalled — every use degrades to a refusal)
// ---------------------------------------------------------------------------

// servantFetchIDs are the fetch material item ids, resolved
// in servantFetchMaterialNames order.
var servantFetchIDs []int

// servantSawmillRecipes maps a log item id to [plank id, fee].
var servantSawmillRecipes = map[int][2]int{}

// ---------------------------------------------------------------------------
// Runtime state (the TS WeakMap runtimes)
// ---------------------------------------------------------------------------

// servantRuntime is one hired servant's live state
// (Servants.Construction.js runtimes: the house, the
// spawned NPC, whether the beds are gone, the errand's due
// cycle, the meal in progress, the dinner on the table, and
// a guest being guided).
type servantRuntime struct {
	house *House
	npc   *game.NPC
	// absent is set when the servant beds are gone
	// (processServant: a replaced bed takes effect on the
	// next house entry).
	absent bool
	// due is the cycle the servant returns from an errand;
	// dueSet reports an errand is out.
	due    int64
	dueSet bool
	// meal is the meal being made (kind, item, ready cycle).
	mealKind   string
	mealItemID int
	mealReady  int64
	// tableItemID is the dinner waiting on the dining table
	// (0 when none).
	tableItemID int
	// guideGuest is the guest being guided (nil when none).
	// The guide itself fails closed (no player-follow seam
	// in Go — see guide); the field only guards errands
	// while a guide is in progress.
	guideGuest *game.Player
}

// servantRuntimes is the live servant per house owner.
var servantRuntimes = map[*game.Player]*servantRuntime{}

// ---------------------------------------------------------------------------
// Save accessors (the save is a map[string]any)
// ---------------------------------------------------------------------------

// servantState returns the house save's servant map, or nil.
func servantState(save map[string]any) map[string]any {
	if save == nil {
		return nil
	}
	state, _ := save["servant"].(map[string]any)
	return state
}

// servantDefFor returns the hired servant's definition, or
// nil when none is hired (Servants.Construction.js
// definition: SERVANTS.find(s => s.id === save.servant?.id)).
func servantDefFor(tables *Tables, save map[string]any) *ServantDef {
	state := servantState(save)
	if state == nil || tables == nil {
		return nil
	}
	id := numInt(state["id"])
	for i := range tables.Servants {
		if tables.Servants[i].NPCID == id {
			return &tables.Servants[i]
		}
	}
	return nil
}

// servantPayLeft returns the work left before the next wage
// (Servants.Construction.js payLeft: saves from before the
// counter held `uses` — 8 a wage — and migrate to pay).
func servantPayLeft(state map[string]any) int {
	if state == nil {
		return 0
	}
	if pay, ok := state["pay"].(int); ok {
		return pay
	}
	if pay, ok := state["pay"].(float64); ok {
		return int(pay)
	}
	uses := numInt(state["uses"])
	pay := ServantFullPay - servantErrandCost*uses
	if pay < 0 {
		pay = 0
	}
	state["pay"] = pay
	delete(state, "uses")
	return pay
}

// servantCharge spends pay points, floored at 0
// (Servants.Construction.js charge).
func servantCharge(state map[string]any, cost int) {
	if state == nil {
		return
	}
	left := servantPayLeft(state) - cost
	if left < 0 {
		left = 0
	}
	state["pay"] = left
}

// servantMoney returns the money bag's balance.
func servantMoney(save map[string]any) int {
	if save == nil {
		return 0
	}
	return numInt(save["servantMoney"])
}

// servantCargo returns the servant's cargo map, or nil.
// Cargo is {itemId, amount, bank} (Servants.Construction.js
// startServantTask).
func servantCargo(state map[string]any) map[string]any {
	if state == nil {
		return nil
	}
	cargo, _ := state["cargo"].(map[string]any)
	return cargo
}

// servantLastTask returns the servant's last task map, or nil.
func servantLastTask(state map[string]any) map[string]any {
	if state == nil {
		return nil
	}
	task, _ := state["lastTask"].(map[string]any)
	return task
}

// ---------------------------------------------------------------------------
// House scans (Servants.Construction.js rooms/has)
// ---------------------------------------------------------------------------

// roomsOf returns every non-empty room cell of a house save
// (Servants.Construction.js rooms: save.rooms.flat(2)).
func roomsOf(save map[string]any) []*RoomSave {
	if save == nil {
		return nil
	}
	floors, _ := save["rooms"].([]any)
	var out []*RoomSave
	for floor := range floors {
		xs, _ := floors[floor].([]any)
		for x := range xs {
			ys, _ := xs[x].([]any)
			for y := range ys {
				if room := RoomAt(save, floor, x, y); room != nil {
					out = append(out, room)
				}
			}
		}
	}
	return out
}

// houseHasFurniture reports whether any room of the save has
// built furniture whose key satisfies pred
// (Servants.Construction.js has: rooms(save).some(...)). The
// predicate tests BUILDABLE keys — the furniture map's values,
// per TS keys(r) (Servants.Construction.js:65: Object.values of
// room.furniture) — never the hotspot keys.
func houseHasFurniture(save map[string]any, pred func(key string) bool) bool {
	for _, room := range roomsOf(save) {
		for _, buildable := range room.FurnitureMap() {
			if pred(buildable) {
				return true
			}
		}
	}
	return false
}

// hasServantBeds reports whether the house has two bedrooms
// with beds (Servants.Construction.js hasServantBeds).
func hasServantBeds(save map[string]any) bool {
	count := 0
	for _, room := range roomsOf(save) {
		if room.Key() != "BEDROOM" {
			continue
		}
		for _, buildable := range room.FurnitureMap() {
			if strings.HasSuffix(buildable, "_BED") {
				count++
				break
			}
		}
	}
	return count >= 2
}

// hasBellPull reports whether the house has a bell pull
// (Servants.Construction.js hasBellPull).
func hasBellPull(save map[string]any) bool {
	return houseHasFurniture(save, func(key string) bool {
		return strings.HasSuffix(key, "BELL_PULL")
	})
}

// hasMoneyBag reports whether the house has a servant's
// money bag (Servants.Construction.js payFromMoneyBag /
// changeServantMoney: has(save, "SERVANTS_MONEYBAG")).
func hasMoneyBag(save map[string]any) bool {
	return houseHasFurniture(save, func(key string) bool {
		return key == servantMoneyBagKey
	})
}

// ---------------------------------------------------------------------------
// Dialogue lines (data/servants.json, via servantsData)
// ---------------------------------------------------------------------------

// servantLines returns a situation's lines for a speaker
// (Servants.Construction.js linesOf: one [text, chathead]
// pair or a list of them; none when the servant has no line
// for the situation).
func servantLines(speaker, situation string) []ServantLine {
	speakers := servantsData.Speakers
	if speakers == nil {
		return nil
	}
	sp, ok := speakers[speaker]
	if !ok {
		return nil
	}
	return sp.Lines[situation]
}

// servantMessage returns a plain-string message
// (servants.json messages).
func servantMessage(key string) string {
	return servantsData.Messages[key]
}

// servantFill fills {sir}/{Sir}/{he} in a line
// (Servants.Construction.js fill: male unless the
// appearance says otherwise; other {name} blanks come
// from vars).
func servantFill(p *game.Player, text string, vars map[string]string) string {
	male := true
	if p != nil && p.Appearance() != nil {
		male = p.Appearance().IsMale()
	}
	replacer := func(name string) string {
		switch name {
		case "sir":
			if male {
				return "sir"
			}
			return "madam"
		case "Sir":
			if male {
				return "Sir"
			}
			return "Madam"
		case "he":
			if male {
				return "he"
			}
			return "she"
		}
		if vars != nil {
			if v, ok := vars[name]; ok {
				return v
			}
		}
		return "{" + name + "}"
	}
	var out strings.Builder
	for {
		i := strings.Index(text, "{")
		if i < 0 {
			out.WriteString(text)
			break
		}
		j := strings.Index(text[i:], "}")
		if j < 0 {
			out.WriteString(text)
			break
		}
		out.WriteString(text[:i])
		out.WriteString(replacer(text[i+1 : i+j]))
		text = text[i+j+1:]
	}
	return out.String()
}

// ---------------------------------------------------------------------------
// Dialogue plumbing (the converse/menu/amountPrompt helpers)
// ---------------------------------------------------------------------------

// servantStep is one converse step: an NPC line, a player
// line, or a message box (Servants.Construction.js
// converse: { npc, lines } | { player: line } |
// { mesbox: text }).
type servantStep struct {
	npcID     int
	npcLines  []ServantLine
	player    *ServantLine
	mesbox    string
	mesboxSet bool
}

// servantNPCStep builds an NPC step for a servant situation
// (Servants.Construction.js npcSays).
func servantNPCStep(def *ServantDef, situation string, npcID int) servantStep {
	if def == nil {
		return servantStep{}
	}
	if npcID == 0 {
		npcID = def.NPCID
	}
	return servantStep{npcID: npcID, npcLines: servantLines(def.Key, situation)}
}

// servantPlayerStep builds a player step
// (Servants.Construction.js playerSays).
func servantPlayerStep(situation string) servantStep {
	lines := servantLines("player", situation)
	if len(lines) == 0 {
		return servantStep{}
	}
	line := lines[0]
	return servantStep{player: &line}
}

// servantMesboxStep builds a message-box step.
func servantMesboxStep(text string) servantStep {
	return servantStep{mesbox: text, mesboxSet: true}
}

// converse plays a conversation, then onEnd once its last
// line is continued (Servants.Construction.js converse).
// A step with no lines is skipped; an empty conversation
// runs onEnd at once. vars fill {cost}-style blanks.
func (s *shared) converse(p *game.Player, steps []servantStep, onEnd func(), vars map[string]string) {
	if p == nil {
		return
	}
	dm := p.GetDialogueManager()
	if dm == nil {
		if onEnd != nil {
			onEnd()
		}
		return
	}
	builder := game.NewDialogueChainBuilder()
	index := 0
	for _, step := range steps {
		if step.mesboxSet {
			builder.Add(game.NewStatementDialogue(index, servantFill(p, step.mesbox, vars)))
			index++
			continue
		}
		if step.player != nil {
			builder.Add(game.NewPlayerDialogue(index, servantFill(p, step.player.Text, vars)))
			index++
			continue
		}
		for _, line := range step.npcLines {
			// The NPC id rides on every line: the playback
			// resolves the speaker from the NPC definition
			// (the Phase 54 lesson — never id 0).
			builder.Add(game.NewNpcDialogue(index, step.npcID, servantFill(p, line.Text, vars)))
			index++
		}
	}
	if index == 0 {
		if onEnd != nil {
			onEnd()
		}
		return
	}
	if onEnd != nil {
		builder.Add(game.NewActionDialogue(index, game.DialogueActionFunc(onEnd)))
	} else {
		builder.Add(game.NewEndDialogue(index))
	}
	dm.StartDialogues(builder)
}

// adaptMenuPairs converts servant menu (string, callback)
// pairs to the (string, PromptCallback) pairs
// Api.SendMultiChatboxPrompt requires. The servant call
// sites pass bare func() callbacks (the TS shape); a bare
// func() fails the API's PromptCallback assertion and the
// prompt is silently dropped, so every func() is wrapped.
// Values that already are PromptCallback pass through.
func adaptMenuPairs(pairs ...any) []any {
	adapted := make([]any, 0, len(pairs))
	for i := 0; i+1 < len(pairs); i += 2 {
		switch cb := pairs[i+1].(type) {
		case plugins.PromptCallback:
			adapted = append(adapted, pairs[i], cb)
		case func():
			f := cb
			adapted = append(adapted, pairs[i], plugins.PromptCallback(func(*game.Player, int, string) { f() }))
		default:
			adapted = append(adapted, pairs[i], pairs[i+1])
		}
	}
	return adapted
}

// servantMenu shows a multi-option chatbox menu
// (Servants.Construction.js menu: api.sendMultiChatboxPrompt).
// The API takes (string, PromptCallback) pairs; the servant
// call sites pass bare func() callbacks (the TS shape), so
// they are adapted here — the single funnel for every servant
// menu. Without the adaptation the API's PromptCallback
// assertion fails and NO servant menu ever appears (found
// live 2026-11-30: Rick's greeting advanced but the hire menu
// never arrived; the cooking gnome precedent wraps its
// callbacks as plugins.PromptCallback the same way).
func (s *shared) servantMenu(p *game.Player, title string, pairs ...any) {
	if s == nil || s.api == nil || p == nil {
		return
	}
	s.api.SendMultiChatboxPrompt(p, title, adaptMenuPairs(pairs...)...)
}

// servantAmountPrompt asks for an amount, then runs action
// (Servants.Construction.js amountPrompt: the enter-amount
// prompt, zero accepted; the seedbox prompt precedent for
// the packet).
func (s *shared) servantAmountPrompt(p *game.Player, action func(amount int)) {
	if p == nil {
		return
	}
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		AcceptsZero: true,
		Execute: func(count int) {
			if count < 0 {
				count = 0
			}
			action(count)
		},
	})
	if sender, ok := p.Session.(packetSender); ok {
		sender.SendPacket(protocol.EncodeRunClientScript(108, []protocol.ScriptArg{
			protocol.ScriptArgString("Enter amount:"),
		}))
	}
}

// packetSender is the session's raw-packet port (the
// farming packetSender precedent).
type packetSender interface {
	SendPacket(packet []byte)
}

// ---------------------------------------------------------------------------
// Persisting (Servants.Construction.js persist)
// ---------------------------------------------------------------------------

// persistServant saves the house save and syncs the servant
// varbits (Servants.Construction.js persist: SERVANT_TYPE,
// SERVANT_PAY, SERVANT_LAST_TASK).
func (s *shared) persistServant(p *game.Player) {
	if p == nil {
		return
	}
	save := houseSaveFor(p)
	if save == nil {
		return
	}
	p.SetAttribute(HOUSE_ATTRIBUTE, save)
	if s == nil || s.tables == nil {
		return
	}
	def := servantDefFor(s.tables, save)
	state := servantState(save)
	servantType := 0
	pay := 0
	lastTask := 0
	if def != nil {
		servantType = def.Type
		pay = servantPayLeft(state)
		if task := servantLastTask(state); task != nil {
			kind, _ := task["kind"].(string)
			lastTask = servantTaskTypes[kind]
		}
	}
	sendVarbit(p, s.tables.ServantTypeVarbit, servantType)
	sendVarbit(p, s.tables.ServantPayVarbit, pay)
	sendVarbit(p, s.tables.ServantLastTaskVarbit, lastTask)
}

// sendVarbit sends a varbit when the session supports it
// (the farming sendVarbit precedent). Id 0 is dropped:
// varbitID returns 0 for an unknown name, and sending varbit 0
// would write a real varbit.
func sendVarbit(p *game.Player, id, value int) {
	if p == nil || id <= 0 || p.Session == nil {
		return
	}
	if w, ok := p.Session.(varbitSender); ok {
		w.SendVarbit(id, value)
	}
}

// varbitSender is the session's varbit port (the agility
// seams.go precedent).
type varbitSender interface {
	SendVarbit(id, value int)
}

// ---------------------------------------------------------------------------
// Pay (Servants.Construction.js payFromMoneyBag / payServant)
// ---------------------------------------------------------------------------

// payFromMoneyBag pays the wage from the money bag when the
// work is used up (Servants.Construction.js payFromMoneyBag).
// It reports whether the servant is paid up.
func (s *shared) payFromMoneyBag(p *game.Player) bool {
	if p == nil || s == nil || s.tables == nil {
		return false
	}
	save := houseSaveFor(p)
	state := servantState(save)
	def := servantDefFor(s.tables, save)
	if def == nil || state == nil {
		return false
	}
	if servantPayLeft(state) > 0 {
		return true
	}
	if !hasMoneyBag(save) || servantMoney(save) < def.Wage {
		return false
	}
	save["servantMoney"] = servantMoney(save) - def.Wage
	state["pay"] = ServantFullPay
	s.persistServant(p)
	p.SendMessage(servantFill(p, servantMessage("moneyBagPaid"), map[string]string{
		"coins": formatCoins(servantMoney(save)),
	}))
	return true
}

// payServant pays the wage from the inventory
// (Servants.Construction.js payServant). It reports whether
// the servant is paid.
func (s *shared) payServant(p *game.Player) bool {
	if p == nil || s == nil || s.tables == nil {
		return false
	}
	save := houseSaveFor(p)
	state := servantState(save)
	def := servantDefFor(s.tables, save)
	if def == nil || state == nil {
		return false
	}
	if servantPayLeft(state) > 0 || s.payFromMoneyBag(p) {
		return true
	}
	inv := p.Inventory()
	if inv == nil || inv.GetAmount(s.tables.CoinsID) < def.Wage {
		return false
	}
	inv.Delete(s.tables.CoinsID, def.Wage)
	state["pay"] = ServantFullPay
	s.persistServant(p)
	return true
}

// formatCoins formats a coin amount with thousands
// separators (Servants.Construction.js coins: en-US locale).
func formatCoins(amount int) string {
	if amount < 0 {
		return "-" + formatCoins(-amount)
	}
	text := fmt.Sprintf("%d", amount)
	var out []byte
	for i, c := range text {
		if i > 0 && (len(text)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, byte(c))
	}
	return string(out)
}

// ---------------------------------------------------------------------------
// Hiring and firing (Servants.Construction.js hire / fireServant)
// ---------------------------------------------------------------------------

// hireResult is the outcome of a hire attempt, for the
// dialogue layer and the tests.
type hireResult int

const (
	hireOK hireResult = iota
	hireLevelTooLow
	hireAlreadyHired
	hireNoBedroom
	hireCannotPay
	hireNotAtGuild
)

// hireServantGate checks the hire gates without paying
// (Servants.Construction.js hire: the level, already-hired,
// bedroom and wage gates; the guild proximity and
// no-private-area checks live in the talk handler).
func (s *shared) hireServantGate(p *game.Player, def *ServantDef) hireResult {
	if p == nil || def == nil || s == nil || s.tables == nil {
		return hireNotAtGuild
	}
	save := houseSaveFor(p)
	if servantDefFor(s.tables, save) != nil {
		return hireAlreadyHired
	}
	if p.Skills() == nil || p.Skills().MaxLevel(game.SkillConstruction) < def.Level {
		return hireLevelTooLow
	}
	if !houseOwned(save) || !hasServantBeds(save) {
		return hireNoBedroom
	}
	if inv := p.Inventory(); inv == nil || inv.GetAmount(s.tables.CoinsID) < def.Wage {
		return hireCannotPay
	}
	return hireOK
}

// houseOwned reports whether the house save is owned
// (Servants.Construction.js hire: save.owned === false).
func houseOwned(save map[string]any) bool {
	if save == nil {
		return false
	}
	owned, _ := save["owned"].(bool)
	return owned
}

// hireServant pays the wage and records the hire
// (Servants.Construction.js hire's onEnd: re-checks the
// gates, then takes the coins and sets save.servant).
func (s *shared) hireServant(p *game.Player, def *ServantDef) bool {
	if s == nil || s.tables == nil || p == nil || def == nil {
		return false
	}
	save := houseSaveFor(p)
	if s.hireServantGate(p, def) != hireOK {
		return false
	}
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	inv.Delete(s.tables.CoinsID, def.Wage)
	inv.RefreshItems()
	save["servant"] = map[string]any{"id": def.NPCID, "pay": ServantFullPay}
	s.persistServant(p)
	return true
}

// fireServant dismisses the servant (Servants.Construction.js
// fireServant: the bank must take the cargo first). It
// reports whether the servant was dismissed.
func (s *shared) fireServant(p *game.Player) bool {
	if p == nil || s == nil || s.tables == nil {
		return false
	}
	save := houseSaveFor(p)
	if servantDefFor(s.tables, save) == nil {
		return false
	}
	if !s.bankCargo(p) {
		p.SendMessage("Make room in your bank for the items your servant is holding before dismissing them.")
		return false
	}
	if runtime := servantRuntimes[p]; runtime != nil {
		s.removeServantNPC(runtime)
		delete(servantRuntimes, p)
	}
	delete(save, "servant")
	s.persistServant(p)
	return true
}

// ---------------------------------------------------------------------------
// Runtime context (Servants.Construction.js ownerContext / present)
// ---------------------------------------------------------------------------

// ownerContext returns the player's servant runtime when the
// player is home, in their own house, with beds and a hired
// servant (Servants.Construction.js ownerContext).
func (s *shared) ownerContext(p *game.Player) *servantRuntime {
	if p == nil || s == nil || s.tables == nil {
		return nil
	}
	runtime := servantRuntimes[p]
	if runtime == nil || runtime.absent {
		return nil
	}
	house := houseFor(p)
	if house == nil || runtime.house != house || house.Owner != p {
		return nil
	}
	if !hasServantBeds(house.Save) || servantDefFor(s.tables, house.Save) == nil {
		return nil
	}
	return runtime
}

// servantPresent reports whether a menu choice or continued
// line may still act: the servant is still there and home,
// and no errand is out (Servants.Construction.js present).
func (s *shared) servantPresent(p *game.Player, runtime *servantRuntime) bool {
	return s.ownerContext(p) == runtime && runtime != nil && runtime.npc != nil && !runtime.dueSet
}

// spawnServantNPC spawns the hired servant at a location
// (Servants.Construction.js spawn: wanderRadius 0, no spawn
// while absent, out on an errand, or unhired).
func (s *shared) spawnServantNPC(p *game.Player, runtime *servantRuntime, loc game.Location) {
	if p == nil || runtime == nil || s == nil || s.api == nil {
		return
	}
	if runtime.npc != nil || runtime.absent || runtime.dueSet {
		return
	}
	def := servantDefFor(s.tables, runtime.house.Save)
	if def == nil {
		return
	}
	npc := s.api.SpawnNpc(def.NPCID, loc, p)
	if npc == nil {
		return
	}
	// NPC.Visible defaults to false in Go (the hespori
	// precedent): a dynamically spawned NPC must be made
	// visible or no sync pass ever includes it.
	npc.Visible = true
	if coord := npc.MovementCoordinator(); coord != nil {
		coord.SetRadius(0)
	}
	runtime.npc = npc
}

// removeServantNPC hides the servant's NPC (no NPC removal
// seam exists in Go — see the file header; Visible=false
// keeps it out of every player's local list).
func (s *shared) removeServantNPC(runtime *servantRuntime) {
	if runtime == nil || runtime.npc == nil {
		return
	}
	npc := runtime.npc
	runtime.npc = nil
	npc.Visible = false
	npc.SetFollowing(nil)
}

// ---------------------------------------------------------------------------
// Entering and leaving the house
// (Servants.Construction.js enterServantHouse / leaveServantHouse)
// ---------------------------------------------------------------------------

// EnterServantHouse starts the servant runtime when the owner
// enters their house (Servants.Construction.js
// enterServantHouse). Guests are greeted when the servant is
// set to greet. Slice B calls this on house entry.
func (s *shared) EnterServantHouse(p *game.Player, house *House) {
	if p == nil || house == nil || s == nil || s.tables == nil {
		return
	}
	if house.Owner != p {
		if house.Owner != nil {
			if runtime := servantRuntimes[house.Owner]; runtime != nil && runtime.npc != nil {
				if greet, _ := servantState(house.Save)["greet"].(bool); greet {
					runtime.npc.ForceChat(fmt.Sprintf("Welcome to %s's house!", house.Owner.GetDisplayName()))
				}
			}
		}
		return
	}
	if servantDefFor(s.tables, house.Save) == nil {
		return
	}
	if old := servantRuntimes[p]; old != nil && old.house == house {
		return
	}
	runtime := &servantRuntime{house: house, absent: !hasServantBeds(house.Save)}
	servantRuntimes[p] = runtime
	s.spawnServantNPC(p, runtime, p.Location())
}

// LeaveServantHouse clears the servant runtime when the owner
// leaves (Servants.Construction.js leaveServantHouse: also
// called by the instance leave hook — teleporting and
// disconnecting cannot strand cargo). House cups and drinks
// are confiscated from anyone leaving.
func (s *shared) LeaveServantHouse(p *game.Player, house *House) {
	if p == nil || house == nil {
		return
	}
	if inv := p.Inventory(); inv != nil {
		for _, id := range servantHouseItems {
			if amount := inv.GetAmount(id); amount > 0 {
				inv.Delete(id, amount)
			}
		}
		inv.RefreshItems()
	}
	if house.Owner != p {
		return
	}
	if runtime := servantRuntimes[p]; runtime != nil {
		delete(servantRuntimes, p)
		s.removeServantNPC(runtime)
	}
	if servantState(house.Save)["cargo"] != nil {
		s.bankCargo(p)
	}
}

// ---------------------------------------------------------------------------
// Calling the servant (Servants.Construction.js callServant)
// ---------------------------------------------------------------------------

// CallServant calls the servant to the owner
// (Servants.Construction.js callServant: needs a hired
// servant, two bedrooms with beds, and a bell pull; a busy
// servant says it is not back yet).
func (s *shared) CallServant(p *game.Player) {
	runtime := s.ownerContext(p)
	if runtime == nil {
		p.SendMessage("You need a hired servant and two bedrooms with beds in your own house.")
		return
	}
	if !hasBellPull(runtime.house.Save) {
		p.SendMessage("You need a bell-pull in your dining room to call your servant.")
		return
	}
	if runtime.dueSet || runtime.mealKind != "" {
		p.SendMessage(servantMessage("notBack"))
		return
	}
	s.spawnServantNPC(p, runtime, p.Location())
	if runtime.npc == nil {
		return
	}
	// TS teleports the servant to the owner
	// (npc.moveTo): Go has no NPC teleport seam, so the
	// servant's location is set directly (Mobile.SetLocation)
	// and it follows from there.
	runtime.npc.SetLocation(p.Location())
	s.ownerTalk(p, runtime, true)
}

// CallServantFromOptions is House Options' Call Servant
// (Servants.Construction.js callServantFromOptions). It
// reports whether the servant was called (the panel then
// closes); a refusal leaves it open.
func (s *shared) CallServantFromOptions(p *game.Player) bool {
	house := houseFor(p)
	if house == nil || house.Owner != p {
		p.SendMessage("You're not in a house. You can't call your servant from here.")
		return false
	}
	if s == nil || s.tables == nil || servantDefFor(s.tables, house.Save) == nil {
		p.SendMessage("You must hire a servant from the Servants' Guild in Ardougne first.")
		return false
	}
	if !hasBellPull(house.Save) {
		p.SendMessage("You need a bell pull in your house to be able to call your servant like this.")
		return false
	}
	runtime := s.ownerContext(p)
	if runtime != nil && (runtime.dueSet || runtime.mealKind != "") {
		p.SendMessage(servantMessage("notBack"))
		return false
	}
	if runtime == nil {
		p.SendMessage("You need a hired servant and two bedrooms with beds in your own house.")
		return false
	}
	p.SendMessage(servantMessage("onTheWay"))
	s.CallServant(p)
	return true
}

// ---------------------------------------------------------------------------
// Cargo delivery (Servants.Construction.js deliver / handOver)
// ---------------------------------------------------------------------------

// deliverCargo hands over what the servant carries; it
// returns how many items it still holds
// (Servants.Construction.js deliver: bank cargo stays in
// the bank run; the rest goes to the inventory).
func (s *shared) deliverCargo(p *game.Player) int {
	if p == nil {
		return 0
	}
	save := houseSaveFor(p)
	state := servantState(save)
	cargo := servantCargo(state)
	if cargo == nil {
		return 0
	}
	if bank, _ := cargo["bank"].(bool); bank {
		return 0
	}
	inv := p.Inventory()
	if inv == nil {
		return numInt(cargo["amount"])
	}
	itemID := numInt(cargo["itemId"])
	amount := numInt(cargo["amount"])
	before := inv.GetAmount(itemID)
	stackable := false
	if defs := p.ItemDefinitions(); defs != nil {
		stackable = defs.IsStackable(itemID)
	}
	space := inv.GetFreeSlots()
	if stackable && (inv.Contains(itemID) || space > 0) {
		space = 1 << 30
	}
	take := amount
	if take > space {
		take = space
	}
	if take > 0 {
		inv.Adds(itemID, take)
		inv.RefreshItems()
	}
	cargo["amount"] = amount - (inv.GetAmount(itemID) - before)
	if numInt(cargo["amount"]) <= 0 {
		delete(state, "cargo")
	}
	s.persistServant(p)
	if runtime := servantRuntimes[p]; runtime != nil && runtime.npc != nil {
		if servantCargo(state) != nil {
			runtime.npc.SetFollowing(p)
		} else {
			runtime.npc.SetFollowing(nil)
		}
	}
	if cargo := servantCargo(state); cargo != nil {
		return numInt(cargo["amount"])
	}
	return 0
}

// handOver has the servant hand its items over, or say it
// will wait while the inventory is full
// (Servants.Construction.js handOver).
func (s *shared) handOver(p *game.Player, runtime *servantRuntime, asked bool) {
	def := servantDefFor(s.tables, runtime.house.Save)
	held := s.deliverCargo(p)
	if held == 0 {
		s.converse(p, []servantStep{servantNPCStep(def, "returned", 0)}, nil, nil)
		return
	}
	if asked {
		p.SendMessage(servantMessage("noInventorySpace"))
	}
	prompt := func() {
		if !s.servantPresent(p, runtime) || servantCargo(servantState(houseSaveFor(p))) == nil {
			return
		}
		s.servantMenu(p, "Select an option",
			"Take them back to the bank", func() {
				s.converse(p, []servantStep{
					servantPlayerStep("takeBack"),
					servantNPCStep(def, "takeBack", 0),
				}, func() {
					if s.servantPresent(p, runtime) {
						s.returnCargo(p)
					}
				}, nil)
			},
			"Thanks", func() {
				s.converse(p, []servantStep{servantPlayerStep("thanks")}, nil, nil)
			})
	}
	s.converse(p, []servantStep{servantNPCStep(def, "returnedFull", 0)}, prompt,
		map[string]string{"count": fmt.Sprintf("%d", held)})
}

// returnCargo sends held items back to the bank
// (Servants.Construction.js returnCargo: costs 1 pay point
// and takes the servant's ticks).
func (s *shared) returnCargo(p *game.Player) {
	runtime := s.ownerContext(p)
	if runtime == nil || runtime.dueSet {
		return
	}
	save := houseSaveFor(p)
	state := servantState(save)
	def := servantDefFor(s.tables, save)
	if state == nil || servantCargo(state) == nil || def == nil {
		return
	}
	servantCargo(state)["bank"] = true
	servantCharge(state, servantTakeBackCost)
	runtime.dueSet = true
	runtime.due = s.cycle() + int64(def.Ticks)
	s.removeServantNPC(runtime)
	s.persistServant(p)
	s.scheduleServantReturn(p, runtime, def.Ticks)
}

// scheduleServantReturn schedules the servant's return from
// an errand after ticks ticks (the TaskManager precedent:
// the due cycle in TS is a world-cycle comparison in
// processServant; a task fires the return without needing
// the cycle seam every tick).
func (s *shared) scheduleServantReturn(p *game.Player, runtime *servantRuntime, ticks int) {
	if s == nil || ticks <= 0 {
		return
	}
	tm := s.taskManager()
	if tm == nil {
		return
	}
	tm.Schedule(game.NewTask(ticks, func(cycle int64) bool {
		if servantRuntimes[p] != runtime || !runtime.dueSet {
			return true
		}
		s.returnFromErrand(p, runtime)
		return true
	}))
}

// returnFromErrand brings the servant back from an errand
// (Servants.Construction.js returnFromErrand: the money bag
// pays a wage that is due, then the servant hands over what
// it brought).
func (s *shared) returnFromErrand(p *game.Player, runtime *servantRuntime) {
	runtime.dueSet = false
	s.spawnServantNPC(p, runtime, p.Location())
	state := servantState(runtime.house.Save)
	if state == nil {
		return
	}
	if servantCargo(state) == nil || cargoIsBank(servantCargo(state)) {
		if servantCargo(state) != nil {
			s.bankCargo(p)
		}
		return
	}
	if runtime.npc == nil {
		return
	}
	if !s.payFromMoneyBag(p) {
		s.demandWage(p, runtime)
		return
	}
	s.handOver(p, runtime, false)
}

// cargoIsBank reports whether cargo is a bank run.
func cargoIsBank(cargo map[string]any) bool {
	if cargo == nil {
		return false
	}
	bank, _ := cargo["bank"].(bool)
	return bank
}

// ---------------------------------------------------------------------------
// Tasks (Servants.Construction.js startServantTask / carriable)
// ---------------------------------------------------------------------------

// ServantTask is one servant errand: bank, unnote, fetch or
// sawmill (Servants.Construction.js startServantTask's task).
type ServantTask struct {
	Kind   string
	ItemID int
	Amount int
}

// carriable reports whether the servant may carry an item
// (Servants.Construction.js carriable: no bones, no house
// cups/drinks, nothing unbankable, and the bank must accept
// it). The bones check needs the item name from the cache;
// without tables it is skipped (fail open, documented).
func (s *shared) carriable(p *game.Player, itemID int) bool {
	unnoted := itemID
	if defs := p.ItemDefinitions(); defs != nil {
		unnoted = defs.UnNote(itemID)
	}
	for _, id := range servantHouseItems {
		if id == unnoted {
			return false
		}
	}
	if s.isBones(unnoted) {
		return false
	}
	if s.bankRefusesItem(p, itemID) {
		return false
	}
	return true
}

// isBones reports whether an item is bones, by name
// (Servants.Construction.js isBones: /\bbones\b/i on the
// item name). Without tables the name is unknown and the
// answer is false.
func (s *shared) isBones(itemID int) bool {
	if s == nil || s.tables == nil || s.tables.defs == nil {
		return false
	}
	item := s.tables.defs.GetItem(itemID)
	if item == nil {
		return false
	}
	name := strings.ToLower(item.Name)
	for _, word := range strings.FieldsFunc(name, func(r rune) bool {
		return r < 'a' || r > 'z'
	}) {
		if word == "bones" {
			return true
		}
	}
	return false
}

// bankRefusesItem reports whether the bank refuses an item
// (the "bank-pin:guard" / emitCanBankItem answerers). No
// producer answers in Go yet, so nothing is refused.
func (s *shared) bankRefusesItem(p *game.Player, itemID int) bool {
	if s == nil || s.api == nil || p == nil {
		return false
	}
	// The emitCanBankItem gate is emit-only in Go: an
	// unanswered gate passes (the same fail-open as the
	// bank-pin guard below).
	req := map[string]any{"player": p, "itemId": itemID, "refused": false}
	s.api.EmitCustomEvent("bank:can-bank-item", req)
	refused, _ := req["refused"].(bool)
	return refused
}

// bankPinLocked emits the bank-PIN guard for a servant bank
// feature (Servants.Construction.js fetchMenu: the
// "bank-pin:guard" custom event). Unanswered it is unlocked.
func (s *shared) bankPinLocked(p *game.Player, feature string) bool {
	if s == nil || s.api == nil || p == nil {
		return false
	}
	req := map[string]any{"player": p, "feature": feature, "locked": false}
	s.api.EmitCustomEvent("bank-pin:guard", req)
	locked, _ := req["locked"].(bool)
	return locked
}

// canBank reports whether the player may bank right now
// (Servants.Construction.js emitCanBank). Unanswered it
// passes.
func (s *shared) canBank(p *game.Player) bool {
	if s == nil || s.api == nil || p == nil {
		return true
	}
	req := map[string]any{"player": p, "allowed": true}
	s.api.EmitCustomEvent("bank:can-bank", req)
	allowed, _ := req["allowed"].(bool)
	return allowed
}

// startServantTask sends the servant on an errand
// (Servants.Construction.js startServantTask). It reports
// whether the errand started.
func (s *shared) startServantTask(p *game.Player, task ServantTask) bool {
	runtime := s.ownerContext(p)
	if runtime == nil || s == nil || s.tables == nil {
		return false
	}
	save := houseSaveFor(p)
	state := servantState(save)
	def := servantDefFor(s.tables, save)
	if state == nil || def == nil || runtime.dueSet || runtime.guideGuest != nil || runtime.mealKind != "" {
		return false
	}
	if task.Amount < 1 || task.ItemID < 1 {
		return false
	}
	if !s.payFromMoneyBag(p) {
		return false
	}
	if servantCargo(state) != nil {
		return false
	}
	if !s.canBank(p) {
		return false
	}
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	unnoted := task.ItemID
	if defs := p.ItemDefinitions(); defs != nil {
		unnoted = defs.UnNote(task.ItemID)
	}
	if !s.carriable(p, task.ItemID) {
		return false
	}
	amount := task.Amount
	if amount > def.Capacity {
		amount = def.Capacity
	}
	output := unnoted
	cost := 0
	var sources []int // inventory slots holding the item
	if task.Kind == "fetch" {
		if !servantFetchIDsHas(task.ItemID) {
			return false
		}
		amount = minInt(amount, s.bankAmount(p, task.ItemID))
	} else {
		// The sources are the inventory slots holding the
		// item (noted or not, per the kind).
		for slot := 0; slot < 28; slot++ {
			if item := inv.ItemAt(slot); item.ID() == task.ItemID && item.Amount() > 0 {
				sources = append(sources, slot)
			}
		}
		held := 0
		for _, slot := range sources {
			held += inv.ItemAt(slot).Amount()
		}
		if amount > held {
			amount = held
		}
		if task.Kind == "unnote" {
			if defs := p.ItemDefinitions(); defs == nil || !defs.IsNoted(task.ItemID) {
				return false
			}
		}
		if task.Kind == "sawmill" {
			recipe, ok := servantSawmillRecipes[unnoted]
			if !ok || def.Level < 30 {
				return false
			}
			if defs := p.ItemDefinitions(); defs != nil && defs.IsNoted(task.ItemID) {
				return false
			}
			output, cost = recipe[0], recipe[1]
			if coins := inv.GetAmount(s.tables.CoinsID); amount > coins/cost {
				amount = coins / cost
			}
		}
	}
	if amount <= 0 {
		return false
	}
	if task.Kind == "bank" {
		if s.cargoBank(p, unnoted) == nil {
			return false
		}
	}
	remaining := amount
	if task.Kind == "fetch" {
		remaining = s.takeFromBank(p, task.ItemID, amount)
		_ = remaining
	} else {
		for _, slot := range sources {
			if remaining <= 0 {
				break
			}
			held := inv.ItemAt(slot).Amount()
			take := minInt(remaining, held)
			if take > 0 {
				inv.DeleteAtSlot(slot, take, false)
			}
			remaining -= take
		}
		inv.RefreshItems()
	}
	if cost > 0 {
		inv.Delete(s.tables.CoinsID, cost*amount)
		inv.RefreshItems()
	}
	state["cargo"] = map[string]any{"itemId": output, "amount": amount, "bank": task.Kind == "bank"}
	state["lastTask"] = map[string]any{"kind": task.Kind, "itemId": task.ItemID, "amount": amount}
	servantCharge(state, servantErrandCost)
	runtime.dueSet = true
	runtime.due = s.cycle() + int64(def.Ticks)
	s.removeServantNPC(runtime)
	s.persistServant(p)
	s.scheduleServantReturn(p, runtime, def.Ticks)
	return true
}

// servantFetchIDsHas reports whether an item id is a fetchable
// material (Servants.Construction.js MATERIALS).
func servantFetchIDsHas(itemID int) bool {
	for _, id := range servantFetchIDs {
		if id == itemID {
			return true
		}
	}
	return false
}

// takeFromBank removes up to amount of an item from the
// player's bank tabs (the fetch leg of startServantTask).
// It returns how many it could not take.
func (s *shared) takeFromBank(p *game.Player, itemID, amount int) int {
	if p == nil {
		return amount
	}
	remaining := amount
	for tab := 0; tab < game.BankSearchTabIndex && tab < p.BankCount() && remaining > 0; tab++ {
		bank := p.Bank(tab)
		if bank == nil {
			continue
		}
		held := bank.GetAmount(itemID)
		if held <= 0 {
			continue
		}
		take := minInt(remaining, held)
		bank.Delete(itemID, take)
		remaining -= take
	}
	return remaining
}

// minInt returns the smaller of a and b.
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ---------------------------------------------------------------------------
// Meals (Servants.Construction.js serve / prepare / offerMeal)
// ---------------------------------------------------------------------------

// kitchenFor returns the kitchen room a meal is made in
// (Servants.Construction.js kitchenFor: drinks need a
// barrel; tea and dinner need a larder, shelves and a
// stove; tea needs a sink too).
func kitchenFor(save map[string]any, kind string) *RoomSave {
	for _, room := range roomsOf(save) {
		if room.Key() != "KITCHEN" {
			continue
		}
		keys := room.FurnitureMap()
		has := func(pred func(string) bool) bool {
			for _, buildable := range keys {
				if pred(buildable) {
					return true
				}
			}
			return false
		}
		if kind == "drinks" {
			if has(func(key string) bool { _, ok := servantDrinks[key]; return ok }) {
				return room
			}
			continue
		}
		if !has(func(key string) bool { return strings.Contains(key, "LARDER") }) {
			continue
		}
		if !has(func(key string) bool { return strings.Contains(key, "SHELVES") }) {
			continue
		}
		if !has(func(key string) bool {
			return strings.Contains(key, "OVEN") || strings.Contains(key, "RANGE") || strings.Contains(key, "FIREPIT_WITH")
		}) {
			continue
		}
		if kind == "tea" && !has(func(key string) bool {
			return strings.Contains(key, "SINK") || strings.Contains(key, "PUMP")
		}) {
			continue
		}
		return room
	}
	return nil
}

// hasDiningTable reports whether the house has a dining-room
// table (Servants.Construction.js hasDiningTable).
func hasDiningTable(save map[string]any) bool {
	for _, room := range roomsOf(save) {
		if room.Key() != "DINING_ROOM" {
			continue
		}
		for _, buildable := range room.FurnitureMap() {
			if strings.Contains(buildable, "TABLE") {
				return true
			}
		}
	}
	return false
}

// serveMenu offers tea, dinner or drinks
// (Servants.Construction.js serveMenu).
func (s *shared) serveMenu(p *game.Player, runtime *servantRuntime) {
	if p == nil || runtime == nil {
		return
	}
	act := func(kind string) func() {
		return func() {
			if s.servantPresent(p, runtime) {
				s.serve(p, runtime, kind)
			}
		}
	}
	s.servantMenu(p, "Select an option",
		"Tea", act("tea"),
		"Dinner", act("dinner"),
		"Drinks", act("drinks"))
}

// serve starts a meal (Servants.Construction.js serve: the
// servant agrees, takes its pay, then finds out whether the
// kitchen is good enough; dinner checks the dining table
// first, before any pay).
func (s *shared) serve(p *game.Player, runtime *servantRuntime, kind string) {
	if !s.servantPresent(p, runtime) || runtime.mealKind != "" || (kind == "dinner" && runtime.tableItemID != 0) {
		return
	}
	save := runtime.house.Save
	def := servantDefFor(s.tables, save)
	state := servantState(save)
	if def == nil || state == nil {
		return
	}
	refuse := func(situation, fallback string) {
		steps := []servantStep{servantNPCStep(def, situation, 0)}
		if len(steps[0].npcLines) == 0 && fallback != "" {
			p.SendMessage(fallback)
		}
		s.converse(p, steps, nil, nil)
	}
	if kind == "drinks" {
		if kitchenFor(save, "drinks") == nil {
			s.converse(p, []servantStep{
				servantPlayerStep("drinks"),
			}, func() {
				refuse("noDrinks", "You need a kitchen with a barrel for your servant to serve drinks.")
			}, nil)
			return
		}
		s.converse(p, []servantStep{
			servantPlayerStep("drinks"),
			servantNPCStep(def, "drinks", 0),
		}, func() { s.prepareMeal(p, runtime, "drinks") }, nil)
		return
	}
	s.converse(p, []servantStep{servantNPCStep(def, kind, 0)}, func() {
		if !s.servantPresent(p, runtime) {
			return
		}
		if kind == "dinner" && !hasDiningTable(save) {
			refuse("noDiningTable", "You need a dining table for your servant to serve dinner.")
			return
		}
		servantCharge(state, servantMealCost[kind])
		s.persistServant(p)
		if kitchenFor(save, kind) == nil {
			s.converse(p, []servantStep{
				servantNPCStep(def, "noKitchen", 0),
				servantMesboxStep(servantMessage("kitchen")),
			}, nil, nil)
			return
		}
		s.prepareMeal(p, runtime, kind)
	}, nil)
}

// prepareMeal starts the meal timer
// (Servants.Construction.js prepare: the servant works in
// the kitchen; tea and drinks are brought to the owner,
// dinner waits on the table).
func (s *shared) prepareMeal(p *game.Player, runtime *servantRuntime, kind string) {
	save := runtime.house.Save
	room := kitchenFor(save, kind)
	if !s.servantPresent(p, runtime) || room == nil || runtime.mealKind != "" || (kind == "dinner" && runtime.tableItemID != 0) {
		return
	}
	def := servantDefFor(s.tables, save)
	built := map[string]bool{}
	for _, buildable := range room.FurnitureMap() {
		built[buildable] = true
	}
	tier := 0
	if built["TEAK_SHELVES_2"] {
		tier = 2
	} else if built["WOODEN_SHELVES_3"] || built["OAK_SHELVES_2"] || built["TEAK_SHELVES_1"] {
		tier = 1
	}
	var itemID int
	switch kind {
	case "tea":
		itemID = servantTeas[tier]
	case "dinner":
		itemID = def.FoodID
	case "drinks":
		for buildable := range built {
			if drink, ok := servantDrinks[buildable]; ok {
				itemID = drink
				break
			}
		}
	}
	ticks, ok := servantMealTicks[kind]
	if !ok {
		ticks = def.Ticks
	}
	runtime.mealKind = kind
	runtime.mealItemID = itemID
	runtime.mealReady = s.cycle() + int64(ticks)
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(game.NewTask(ticks, func(cycle int64) bool {
			if servantRuntimes[p] != runtime || runtime.mealKind == "" {
				return true
			}
			s.mealReady(p, runtime)
			return true
		}))
	}
}

// mealReady finishes a meal (Servants.Construction.js
// processServant's meal branch: dinner goes on the table,
// tea and drinks are offered to the owner).
func (s *shared) mealReady(p *game.Player, runtime *servantRuntime) {
	kind := runtime.mealKind
	itemID := runtime.mealItemID
	runtime.mealKind = ""
	runtime.mealItemID = 0
	if kind == "dinner" {
		runtime.tableItemID = itemID
		return
	}
	if runtime.npc == nil {
		return
	}
	runtime.npc.SetLocation(p.Location())
	s.offerMeal(p, runtime, kind, itemID)
}

// offerMeal brings the tea or drinks to the owner
// (Servants.Construction.js offerMeal).
func (s *shared) offerMeal(p *game.Player, runtime *servantRuntime, kind string, itemID int) {
	def := servantDefFor(s.tables, runtime.house.Save)
	still := func() bool { return s.servantPresent(p, runtime) }
	if kind == "tea" {
		s.converse(p, []servantStep{servantNPCStep(def, "teaReady", 0)}, func() {
			s.servantMenu(p, "Select an option",
				"Yes please", func() {
					s.converse(p, []servantStep{servantPlayerStep("yesPlease")}, func() {
						if still() {
							s.giveMealItem(p, itemID+1)
						}
					}, nil)
				},
				"No thanks", func() {
					s.converse(p, []servantStep{servantPlayerStep("noThanks")}, func() {
						if still() {
							s.giveMealItem(p, itemID)
						}
					}, nil)
				},
				"Actually I don't want any", func() {
					s.converse(p, []servantStep{servantPlayerStep("dontWantAny")}, nil, nil)
				})
		}, nil)
		return
	}
	s.converse(p, []servantStep{servantNPCStep(def, "drinksReady", 0)}, func() {
		s.servantMenu(p, "Select an option",
			"Yes please", func() {
				s.converse(p, []servantStep{
					servantPlayerStep("drinkYes"),
					servantNPCStep(def, "drinkServed", 0),
				}, func() {
					if !still() {
						return
					}
					s.giveMealItem(p, itemID)
				}, nil)
			},
			"No thanks", func() {
				s.converse(p, []servantStep{servantPlayerStep("noThanks")}, nil, nil)
			},
			"Something else", func() {
				if still() {
					s.mainMenu(p, runtime)
				}
			})
	}, nil)
}

// giveMealItem gives the owner one meal item
// (Servants.Construction.js give: a full inventory refuses
// with the no-space line).
func (s *shared) giveMealItem(p *game.Player, itemID int) bool {
	inv := p.Inventory()
	if inv == nil || inv.GetFreeSlots() == 0 {
		p.SendMessage(servantMessage("noInventorySpace"))
		return false
	}
	inv.Adds(itemID, 1)
	inv.RefreshItems()
	return true
}

// ---------------------------------------------------------------------------
// Talking to the servant (Servants.Construction.js ownerTalk etc.)
// ---------------------------------------------------------------------------

// repeatable reports whether the last task can be repeated:
// the item has to be where the task takes it from
// (Servants.Construction.js repeatable).
func (s *shared) repeatable(p *game.Player, task map[string]any) bool {
	if task == nil {
		return false
	}
	kind, _ := task["kind"].(string)
	if servantTaskTypes[kind] == 0 {
		return false
	}
	itemID := numInt(task["itemId"])
	if kind == "fetch" {
		return s.bankAmount(p, itemID) > 0
	}
	inv := p.Inventory()
	return inv != nil && inv.GetAmount(itemID) > 0
}

// taskLabel renders a repeat-task menu line
// (Servants.Construction.js taskLabel).
func (s *shared) taskLabel(p *game.Player, task map[string]any) string {
	kind, _ := task["kind"].(string)
	label := servantTaskLabels[kind]
	itemID := numInt(task["itemId"])
	name := fmt.Sprintf("item %d", itemID)
	if defs := p.ItemDefinitions(); defs != nil {
		unnoted := defs.UnNote(itemID)
		if s != nil && s.tables != nil && s.tables.defs != nil {
			if item := s.tables.defs.GetItem(unnoted); item != nil && item.Name != "" {
				name = item.Name
			}
		}
	}
	return fmt.Sprintf("%s: %d x %s", label, numInt(task["amount"]), name)
}

// ownerTalk is Talk-to (and the bell or Call Servant) on the
// hired servant (Servants.Construction.js ownerTalk: the
// wage when it is due, the held items, else a repeat of the
// last task or the greeting and menu).
func (s *shared) ownerTalk(p *game.Player, runtime *servantRuntime, rang bool) {
	save := runtime.house.Save
	state := servantState(save)
	def := servantDefFor(s.tables, save)
	if def == nil || state == nil || runtime.npc == nil || runtime.mealKind != "" {
		return
	}
	if servantPayLeft(state) == 0 && !s.payFromMoneyBag(p) {
		s.demandWage(p, runtime)
		return
	}
	if cargo := servantCargo(state); cargo != nil && !cargoIsBank(cargo) {
		s.handOver(p, runtime, true)
		return
	}
	last := servantLastTask(state)
	if s.repeatable(p, last) {
		s.servantMenu(p, "Repeat last task?",
			s.taskLabel(p, last), func() {
				if s.servantPresent(p, runtime) {
					s.startServantTask(p, servantTaskFromMap(last))
				}
			},
			"Something else...", func() {
				if s.servantPresent(p, runtime) {
					s.mainMenu(p, runtime)
				}
			})
		return
	}
	situation := "ready"
	if rang {
		situation = "rang"
	}
	s.converse(p, []servantStep{servantNPCStep(def, situation, 0)}, func() {
		if s.servantPresent(p, runtime) {
			s.mainMenu(p, runtime)
		}
	}, nil)
}

// servantTaskFromMap decodes a saved last-task map.
func servantTaskFromMap(task map[string]any) ServantTask {
	if task == nil {
		return ServantTask{}
	}
	kind, _ := task["kind"].(string)
	return ServantTask{Kind: kind, ItemID: numInt(task["itemId"]), Amount: numInt(task["amount"])}
}

// demandWage asks for the wage when the work is used up
// (Servants.Construction.js demandWage).
func (s *shared) demandWage(p *game.Player, runtime *servantRuntime) {
	save := runtime.house.Save
	def := servantDefFor(s.tables, save)
	if def == nil {
		return
	}
	situation := "payDemand"
	if hasMoneyBag(save) {
		if lines := servantLines(def.Key, "payDemandMoneyBag"); len(lines) > 0 {
			situation = "payDemandMoneyBag"
		}
	}
	steps := []servantStep{servantNPCStep(def, situation, 0)}
	if len(steps[0].npcLines) == 0 {
		p.SendMessage(fmt.Sprintf("Your servant requires %s coins.", formatCoins(def.Wage)))
	}
	var options []any
	if inv := p.Inventory(); inv != nil && inv.GetAmount(s.tables.CoinsID) >= def.Wage {
		text := fmt.Sprintf("Okay, here's %s coins.", formatCoins(def.Wage))
		options = append(options, text, func() {
			s.converse(p, []servantStep{{player: &ServantLine{Text: text, Chathead: "chatneu1"}}}, func() {
				if !s.servantPresent(p, runtime) || !s.payServant(p) {
					return
				}
				s.converse(p, []servantStep{servantNPCStep(def, "paid", 0)}, func() {
					if s.servantPresent(p, runtime) && servantCargo(servantState(houseSaveFor(p))) != nil {
						s.handOver(p, runtime, false)
					}
				}, nil)
			}, nil)
		})
	}
	options = append(options,
		"I'll pay you later.", func() {
			s.converse(p, []servantStep{servantPlayerStep("payLater")}, nil, nil)
		},
		"You're fired!", func() { s.confirmFire(p, runtime) })
	s.converse(p, steps, func() {
		s.servantMenu(p, "Select an option", options...)
	}, nil)
}

// confirmFire asks whether the servant is really fired
// (Servants.Construction.js confirmFire).
func (s *shared) confirmFire(p *game.Player, runtime *servantRuntime) {
	def := servantDefFor(s.tables, runtime.house.Save)
	s.servantMenu(p, "Do you really want to fire your servant?",
		"Yes", func() {
			s.converse(p, []servantStep{
				servantPlayerStep("fired"),
				servantNPCStep(def, "fired", 0),
			}, func() {
				if s.ownerContext(p) == runtime {
					s.fireServant(p)
				}
			}, nil)
		},
		"No", func() {})
}

// mainMenu is the servant's main menu
// (Servants.Construction.js mainMenu).
func (s *shared) mainMenu(p *game.Player, runtime *servantRuntime) {
	def := servantDefFor(s.tables, runtime.house.Save)
	act := func(fn func()) func() {
		return func() {
			if s.servantPresent(p, runtime) {
				fn()
			}
		}
	}
	s.servantMenu(p, "Select an option",
		"Serve...", act(func() { s.serveMenu(p, runtime) }),
		"Go to the bank...", act(func() { s.bankMenu(p, runtime) }),
		"Go to the sawmill...", act(func() {
			s.converse(p, []servantStep{servantNPCStep(def, "sawmill", 0)}, nil, nil)
		}),
		"Greet guests", act(func() {
			s.converse(p, []servantStep{
				servantPlayerStep("greet"),
				servantNPCStep(def, "greet", 0),
			}, func() { s.greetGuests(p, runtime) }, nil)
		}),
		"You're fired", act(func() { s.confirmFire(p, runtime) }))
}

// greetGuests sets the servant to greet guests
// (Servants.Construction.js greetGuests: the servant walks
// to the house entry — Slice B's entry location does not
// exist yet, so the servant stays where it is; the greet
// flag itself is saved).
func (s *shared) greetGuests(p *game.Player, runtime *servantRuntime) {
	if !s.servantPresent(p, runtime) {
		return
	}
	servantState(runtime.house.Save)["greet"] = true
	if runtime.npc != nil {
		runtime.npc.SetFollowing(nil)
	}
	s.persistServant(p)
}

// bankMenu offers the bank errands
// (Servants.Construction.js bankMenu).
func (s *shared) bankMenu(p *game.Player, runtime *servantRuntime) {
	def := servantDefFor(s.tables, runtime.house.Save)
	s.servantMenu(p, "Select an option",
		"Take something to the bank", func() {
			s.converse(p, []servantStep{
				servantPlayerStep("takeToBank"),
				servantNPCStep(def, "takeToBank", 0),
			}, nil, nil)
		},
		"Bring something from the bank", func() {
			s.converse(p, []servantStep{servantPlayerStep("fetchFromBank")}, func() {
				ask := func() {
					if s.servantPresent(p, runtime) {
						s.converse(p, []servantStep{servantNPCStep(def, "fetchFromBank", 0)}, func() {
							s.fetchMenu(p, runtime, 0)
						}, nil)
					}
				}
				if s.bankPinLocked(p, "servant") {
					return
				}
				ask()
			}, nil)
		})
}

// fetchMenu lists the fetchable materials, paged
// (Servants.Construction.js fetchMenu).
func (s *shared) fetchMenu(p *game.Player, runtime *servantRuntime, page int) {
	if !s.servantPresent(p, runtime) {
		return
	}
	if page < 0 || page >= len(servantFetchPages) {
		page = 0
	}
	from, to := servantFetchPages[page][0], servantFetchPages[page][1]
	var options []any
	for i := from; i < to && i < len(servantFetchLabels); i++ {
		index := i
		options = append(options, servantFetchLabels[index], func() {
			s.fetchMaterial(p, runtime, servantFetchIDs[index])
		})
	}
	options = append(options, "More...", func() {
		s.fetchMenu(p, runtime, (page+1)%len(servantFetchPages))
	})
	s.servantMenu(p, "Select an option", options...)
}

// fetchMaterial asks how many of a material to fetch
// (Servants.Construction.js fetchMaterial).
func (s *shared) fetchMaterial(p *game.Player, runtime *servantRuntime, itemID int) {
	if !s.servantPresent(p, runtime) {
		return
	}
	def := servantDefFor(s.tables, runtime.house.Save)
	if s.bankAmount(p, itemID) == 0 {
		steps := []servantStep{servantNPCStep(def, "noneInBank", 0)}
		if len(steps[0].npcLines) == 0 {
			p.SendMessage("You don't have any of those in your bank.")
		}
		s.converse(p, steps, nil, nil)
		return
	}
	s.servantAmountPrompt(p, func(amount int) {
		if !s.servantPresent(p, runtime) {
			return
		}
		if amount == 0 {
			s.converse(p, []servantStep{servantNPCStep(def, "zeroFetch", 0)}, nil, nil)
			return
		}
		task := ServantTask{Kind: "fetch", ItemID: itemID, Amount: amount}
		if amount > def.Capacity {
			s.converse(p, []servantStep{servantNPCStep(def, "overCapacity", 0)}, func() {
				s.startServantTask(p, task)
			}, nil)
			return
		}
		s.startServantTask(p, task)
	})
}

// ---------------------------------------------------------------------------
// Guild and chief (Servants.Construction.js guildTalk / chiefTalk)
// ---------------------------------------------------------------------------

// atServantNPC reports whether the player is close enough to
// the NPC to talk (Servants.Construction.js atNpc: same
// private area, same floor, within 6 tiles).
func atServantNPC(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	if event.Player.PrivateArea() != event.NPC.PrivateArea() {
		return false
	}
	pl, nl := event.Player.Location(), event.NPC.Location()
	return pl.Z == nl.Z && pl.Distance(nl) <= 6
}

// guildTalk is the Servants' Guild conversation
// (Servants.Construction.js guildTalk).
func (s *shared) guildTalk(p *game.Player, npcID int, def *ServantDef) {
	s.converse(p, []servantStep{servantNPCStep(def, "greeting", npcID)}, func() {
		s.servantMenu(p, "Select an option",
			"What can you do?", func() {
				s.converse(p, []servantStep{
					servantPlayerStep("whatCanYouDo"),
					servantNPCStep(def, "whatCanYouDo", npcID),
				}, nil, nil)
			},
			"Tell me about your previous jobs", func() {
				s.converse(p, []servantStep{
					servantPlayerStep("previousJobs"),
					servantNPCStep(def, "previousJobs", npcID),
				}, nil, nil)
			},
			"You're hired!", func() { s.hireTalk(p, npcID, def) })
	}, nil)
}

// hireTalk runs the hiring conversation
// (Servants.Construction.js hire).
func (s *shared) hireTalk(p *game.Player, npcID int, def *ServantDef) {
	save := houseSaveFor(p)
	switch s.hireServantGate(p, def) {
	case hireLevelTooLow:
		s.converse(p, []servantStep{servantNPCStep(def, "levelTooLow", npcID)}, nil,
			map[string]string{"level": fmt.Sprintf("%d", def.Level)})
	case hireAlreadyHired:
		s.converse(p, []servantStep{servantMesboxStep(servantMessage("alreadyHired"))}, nil, nil)
	case hireNoBedroom:
		s.converse(p, []servantStep{servantMesboxStep(servantMessage("noBedroom"))}, nil, nil)
	case hireCannotPay:
		situation := "cannotPay"
		if hasMoneyBag(save) {
			situation = "cannotPayMoneyBag"
		}
		s.converse(p, []servantStep{
			servantPlayerStep(situation),
			servantNPCStep(def, "cannotPay", npcID),
		}, nil, nil)
	case hireOK:
		s.converse(p, []servantStep{
			servantPlayerStep("hired"),
			servantNPCStep(def, "hired", npcID),
		}, func() {
			s.hireServant(p, def)
		}, nil)
	}
}

// chiefTalk is the Chief servant's conversation
// (Servants.Construction.js chiefTalk).
func (s *shared) chiefTalk(p *game.Player, npcID int) {
	chief := "chief"
	says := func(situation string) servantStep {
		return servantStep{npcID: npcID, npcLines: servantLines(chief, situation)}
	}
	playerSays := func(situation string) servantStep {
		lines := servantLines(chief, situation)
		if len(lines) == 0 {
			return servantStep{}
		}
		line := lines[0]
		return servantStep{player: &line}
	}
	hired := s != nil && s.tables != nil && servantDefFor(s.tables, houseSaveFor(p)) != nil
	var first []any
	if hired {
		first = []any{"I'd like to dismiss my servant, please.", func() {
			s.converse(p, []servantStep{playerSays("playerDismiss"), says("dismissSure")}, func() {
				s.servantMenu(p, "Select an option",
					"Yes, I want to dismiss my servant.", func() {
						s.converse(p, []servantStep{playerSays("playerDismissYes")}, func() {
							if s.fireServant(p) {
								s.converse(p, []servantStep{says("dismissed")}, nil, nil)
							}
						}, nil)
					},
					"No, I'll keep my servant for now.", func() {
						s.converse(p, []servantStep{playerSays("playerDismissNo")}, nil, nil)
					})
			}, nil)
		}}
	} else {
		first = []any{"Tell me about servants.", func() {
			s.converse(p, []servantStep{playerSays("playerAbout"), says("aboutServants")}, nil, nil)
		}}
	}
	s.converse(p, []servantStep{says("welcome")}, func() {
		options := append([]any{}, first...)
		options = append(options,
			"Can I hire a servant?", func() {
				save := houseSaveFor(p)
				answer := "canHire"
				if !houseOwned(save) {
					answer = "noHouse"
				} else if servantDefFor(s.tables, save) != nil {
					answer = "hasServant"
				} else if !hasServantBeds(save) {
					answer = "noBedrooms"
				}
				s.converse(p, []servantStep{playerSays("playerHire"), says(answer)}, nil, nil)
			},
			"Thank you.", func() {
				s.converse(p, []servantStep{playerSays("playerThanks")}, nil, nil)
			})
		s.servantMenu(p, "Select an option", options...)
	}, nil)
}

// ---------------------------------------------------------------------------
// Guests (Servants.Construction.js guestMenu / guide)
// ---------------------------------------------------------------------------

// guestMenu is the servant's menu for a guest
// (Servants.Construction.js guestMenu).
func (s *shared) guestMenu(guest *game.Player, runtime *servantRuntime) {
	if runtime.dueSet || (servantPayLeft(servantState(runtime.house.Save)) == 0 && !s.payFromMoneyBag(runtime.house.Owner)) {
		guest.SendMessage("The servant is busy.")
		return
	}
	s.servantMenu(guest, "How may I help you?",
		"Take me to the owner", func() { s.guide(guest, runtime, false) },
		"Show me the way out", func() { s.guide(guest, runtime, true) },
		"Nothing, thanks", func() {})
}

// guide has the servant walk a guest to the owner or out
// (Servants.Construction.js guide). FAILS CLOSED: Go has
// no player-follow seam (only NPC.SetFollowing exists —
// game/npc_interaction.go — so a guest cannot be made to
// follow the servant, and the servant cannot lead them).
// The guest is told so instead of being left following
// nothing.
func (s *shared) guide(guest *game.Player, runtime *servantRuntime, outside bool) {
	if guest == nil || runtime == nil || runtime.house == nil || runtime.house.Owner == nil {
		return
	}
	if houseFor(guest) != runtime.house || runtime.dueSet || runtime.npc == nil {
		return
	}
	if servantPayLeft(servantState(runtime.house.Save)) == 0 && !s.payFromMoneyBag(runtime.house.Owner) {
		return
	}
	if servantCargo(servantState(runtime.house.Save)) != nil {
		return
	}
	guest.SendMessage("The servant cannot show you the way right now.")
}

// ---------------------------------------------------------------------------
// Item on servant (Servants.Construction.js itemOnServant)
// ---------------------------------------------------------------------------

// itemOnServant handles using an item on the hired servant
// (Servants.Construction.js itemOnServant: bank, un-note, or
// sawmill, with the amount prompt).
func (s *shared) itemOnServant(event *plugins.PluginItemOnNpcEvent) bool {
	if event == nil || event.Player == nil || s == nil || s.tables == nil {
		return false
	}
	p := event.Player
	runtime := s.ownerContext(p)
	if runtime == nil || event.Target != runtime.npc {
		return false
	}
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	item := inv.ItemAt(event.Slot)
	if item.ID() == 0 || item.ID() != event.ItemID || runtime.dueSet || runtime.mealKind != "" {
		return true
	}
	save := runtime.house.Save
	state := servantState(save)
	def := servantDefFor(s.tables, save)
	if def == nil || state == nil {
		return false
	}
	if servantPayLeft(state) == 0 && !s.payFromMoneyBag(p) {
		s.demandWage(p, runtime)
		return true
	}
	defs := p.ItemDefinitions()
	unnoted := event.ItemID
	if defs != nil {
		unnoted = defs.UnNote(event.ItemID)
	}
	if s.isBones(unnoted) {
		s.converse(p, []servantStep{servantNPCStep(def, "bones", 0)}, nil, nil)
		return true
	}
	if !s.carriable(p, event.ItemID) {
		p.SendMessage("Your servant cannot carry that item.")
		return true
	}
	ask := func(kind string) func() {
		return func() {
			if !s.servantPresent(p, runtime) {
				return
			}
			if !s.bankHasRoom(p, unnoted) {
				s.converse(p, []servantStep{servantNPCStep(def, "bankFull", 0)}, nil, nil)
				return
			}
			s.servantAmountPrompt(p, func(amount int) {
				if !s.servantPresent(p, runtime) {
					return
				}
				if amount == 0 {
					situation := "zeroBank"
					if kind == "unnote" {
						situation = "zeroFetch"
					}
					s.converse(p, []servantStep{servantNPCStep(def, situation, 0)}, nil, nil)
					return
				}
				task := ServantTask{Kind: kind, ItemID: event.ItemID, Amount: amount}
				if kind == "bank" {
					s.converse(p, []servantStep{servantNPCStep(def, "banking", 0)}, func() {
						if s.servantPresent(p, runtime) {
							s.startServantTask(p, task)
						}
					}, nil)
					return
				}
				s.startServantTask(p, task)
			})
		}
	}
	noted := defs != nil && defs.IsNoted(event.ItemID)
	_, isLog := servantSawmillRecipes[unnoted]
	switch {
	case noted:
		s.converse(p, []servantStep{servantNPCStep(def, "askNote", 0)}, func() {
			s.servantMenu(p, "Select an option",
				"Yes", ask("unnote"),
				"No, just take it to the bank.", ask("bank"),
				"No, never mind.", func() {
					s.converse(p, []servantStep{servantPlayerStep("neverMind")}, nil, nil)
				})
		}, nil)
	case isLog && def.Level >= 30:
		s.converse(p, []servantStep{servantNPCStep(def, "askLogs", 0)}, func() {
			s.servantMenu(p, "Select an option",
				"Sawmill", func() { s.sawmillPrompt(p, runtime, event.ItemID) },
				"Bank", ask("bank"),
				"Never mind", func() {
					s.converse(p, []servantStep{servantPlayerStep("neverMindLogs")}, nil, nil)
				})
		}, nil)
	default:
		s.converse(p, []servantStep{servantNPCStep(def, "askBank", 0)}, func() {
			s.servantMenu(p, "Select an option",
				"Yes", ask("bank"),
				"No", func() {
					s.converse(p, []servantStep{servantPlayerStep("no")}, nil, nil)
				})
		}, nil)
	}
	return true
}

// bankHasRoom reports whether the bank can take an item
// (Servants.Construction.js bankHasRoom: a tab holding it,
// or one with a free slot).
func (s *shared) bankHasRoom(p *game.Player, itemID int) bool {
	return s.cargoBank(p, itemID) != nil
}

// sawmillPrompt asks how many logs to take to the sawmill
// (Servants.Construction.js sawmill: the amount, the fee,
// and the player's agreement).
func (s *shared) sawmillPrompt(p *game.Player, runtime *servantRuntime, logs int) {
	if !s.servantPresent(p, runtime) {
		return
	}
	def := servantDefFor(s.tables, runtime.house.Save)
	recipe, ok := servantSawmillRecipes[logs]
	if !ok {
		return
	}
	fee := recipe[1]
	s.servantAmountPrompt(p, func(amount int) {
		if !s.servantPresent(p, runtime) || amount == 0 {
			return
		}
		inv := p.Inventory()
		if inv == nil {
			return
		}
		count := minInt(amount, def.Capacity)
		count = minInt(count, inv.GetAmount(logs))
		if count == 0 {
			return
		}
		cost := count * fee
		s.converse(p, []servantStep{servantNPCStep(def, "sawmillCost", 0)}, func() {
			if !s.servantPresent(p, runtime) {
				return
			}
			if inv.GetAmount(s.tables.CoinsID) < cost {
				s.converse(p, []servantStep{servantPlayerStep("cannotAfford")}, nil, nil)
				return
			}
			s.servantMenu(p, fmt.Sprintf("Convert the planks for %d coins?", cost),
				"Yes", func() {
					s.converse(p, []servantStep{servantNPCStep(def, "sawmillStart", 0)}, func() {
						if s.servantPresent(p, runtime) {
							s.startServantTask(p, ServantTask{Kind: "sawmill", ItemID: logs, Amount: count})
						}
					}, nil)
				},
				"No", func() {})
		}, map[string]string{"cost": fmt.Sprintf("%d", cost)})
	})
}

// ---------------------------------------------------------------------------
// Money bag (Servants.Construction.js changeServantMoney)
// ---------------------------------------------------------------------------

// changeServantMoney deposits (positive) or withdraws
// (negative) coins from the servant's money bag
// (Servants.Construction.js changeServantMoney: deposits
// round down to 100s, capped at 3,000,000; withdrawals
// take only what the inventory can hold). It reports
// whether the bag changed.
func (s *shared) changeServantMoney(p *game.Player, amount int) bool {
	house := houseFor(p)
	if house == nil || house.Owner != p || !hasMoneyBag(house.Save) {
		return false
	}
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	balance := servantMoney(house.Save)
	if amount > 0 {
		amount = minInt(amount, inv.GetAmount(s.tables.CoinsID))
		amount = minInt(amount, servantMoneyBagMax-balance)
		amount = amount / 100 * 100
		if amount == 0 {
			return false
		}
		inv.Delete(s.tables.CoinsID, amount)
		house.Save["servantMoney"] = balance + amount
	} else {
		if !s.canBank(p) {
			return false
		}
		want := -amount
		if want > balance {
			want = balance
		}
		addable := inv.GetAddableAmount(game.NewItem(s.tables.CoinsID, want))
		if addable <= 0 {
			return false
		}
		inv.Adds(s.tables.CoinsID, addable)
		house.Save["servantMoney"] = balance - addable
	}
	inv.RefreshItems()
	s.persistServant(p)
	p.SendMessage(fmt.Sprintf("Your servant's money bag contains %d coins.", servantMoney(house.Save)))
	return true
}

// servantFurnitureClick handles clicks on servant furniture
// (Servants.Construction.js useServantFurniture: the bell
// pull calls the servant; the money bag opens its menu).
// Without Slice B's getFurnitureAt the clicked object is
// matched by its loc id against the tables' buildable locs.
func (s *shared) servantFurnitureClick(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || s == nil || s.tables == nil {
		return false
	}
	house := houseFor(event.Player)
	if house == nil {
		return false
	}
	if s.isBellPullLoc(event.ObjectID) {
		s.CallServant(event.Player)
		return true
	}
	if s.isMoneyBagLoc(event.ObjectID) {
		if house.Owner != event.Player {
			event.Player.SendMessage("Only the house owner can use the money bag.")
			return true
		}
		p := event.Player
		s.servantMenu(p, fmt.Sprintf("Money bag: %d coins", servantMoney(house.Save)),
			"Deposit coins", func() {
				s.servantAmountPrompt(p, func(amount int) {
					if amount > 0 {
						s.changeServantMoney(p, amount)
					}
				})
			},
			"Withdraw coins", func() {
				s.servantAmountPrompt(p, func(amount int) {
					if amount > 0 {
						s.changeServantMoney(p, -amount)
					}
				})
			},
			"Cancel", func() {})
		return true
	}
	return false
}

// isBellPullLoc reports whether a loc id is a bell-pull
// buildable (any *_BELL_PULL furniture).
func (s *shared) isBellPullLoc(locID int) bool {
	for _, b := range s.tables.Buildables {
		if !strings.HasSuffix(b.Key, "BELL_PULL") {
			continue
		}
		for _, id := range b.ObjectIDs {
			if id == locID {
				return true
			}
		}
	}
	return false
}

// isMoneyBagLoc reports whether a loc id is the servant's
// money bag buildable.
func (s *shared) isMoneyBagLoc(locID int) bool {
	b := s.tables.BuildableByKey[servantMoneyBagKey]
	if b == nil {
		return false
	}
	for _, id := range b.ObjectIDs {
		if id == locID {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Per-tick processing (Servants.Construction.js processServant)
// ---------------------------------------------------------------------------

// processServant runs the servant's per-tick work
// (Servants.Construction.js processServant: leaving the
// house, lost beds, the meal, the dinner on the table, the
// guide, and following the owner with cargo). Errand and
// meal timing run on TaskManager tasks instead (see
// scheduleServantReturn / prepareMeal).
func (s *shared) processServant(p *game.Player) {
	runtime := servantRuntimes[p]
	if runtime == nil {
		return
	}
	if houseFor(p) != runtime.house {
		s.LeaveServantHouse(p, runtime.house)
		return
	}
	if !hasServantBeds(runtime.house.Save) {
		runtime.absent = true
		s.removeServantNPC(runtime)
		if servantCargo(servantState(runtime.house.Save)) != nil {
			s.bankCargo(p)
		}
		runtime.dueSet = false
		return
	}
	if runtime.absent {
		return
	}
	if runtime.dueSet {
		return
	}
	if runtime.tableItemID != 0 {
		// Dinner waits on the table until someone seated
		// there has room for it (Servants.Construction.js
		// processServant). Seating is Slice B's chair
		// state (House.isSeatedForDinner) — without it
		// the dinner stays on the table; see the file
		// header gap.
		_ = runtime
	}
	state := servantState(runtime.house.Save)
	if state != nil && servantCargo(state) != nil && !cargoIsBank(servantCargo(state)) {
		if runtime.npc != nil {
			runtime.npc.SetFollowing(p)
		}
	}
}

// ---------------------------------------------------------------------------
// Talk dispatch and login (Servants.Construction.js talk / login)
// ---------------------------------------------------------------------------

// talkServantNPC dispatches a first-click on a servant NPC
// (Servants.Construction.js talk: guild servants, the chief,
// and the hired servant in the house).
func (s *shared) talkServantNPC(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || s == nil || s.tables == nil {
		return false
	}
	def := servantDefForID(s.tables, event.NpcID)
	if def == nil && event.NpcID != s.tables.ChiefServantNPCID {
		return false
	}
	if !atServantNPC(event) {
		return true
	}
	p := event.Player
	house := houseFor(p)
	if house != nil {
		runtime := servantRuntimes[house.Owner]
		if runtime != nil && runtime.npc == event.NPC {
			if house.Owner == p {
				if s.ownerContext(p) == runtime && !runtime.dueSet {
					s.ownerTalk(p, runtime, false)
				}
			} else {
				s.guestMenu(p, runtime)
			}
		}
		return true
	}
	if event.NpcID == s.tables.ChiefServantNPCID {
		s.chiefTalk(p, event.NpcID)
		return true
	}
	if def != nil {
		s.guildTalk(p, event.NpcID, def)
	}
	return true
}

// servantDefForID finds a servant definition by NPC id or its
// +1 morph (Servants.Construction.js talk: SERVANTS.find(s
// => s.id === event.npcId || s.id + 1 === event.npcId)).
func servantDefForID(tables *Tables, npcID int) *ServantDef {
	if tables == nil {
		return nil
	}
	for i := range tables.Servants {
		if tables.Servants[i].NPCID == npcID || tables.Servants[i].NPCID+1 == npcID {
			return &tables.Servants[i]
		}
	}
	return nil
}

// loginServant banks stranded cargo on login
// (Servants.Construction.js login).
func (s *shared) loginServant(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	save := houseSaveFor(event.Player)
	if servantState(save) == nil {
		return
	}
	s.bankCargo(event.Player)
	s.persistServant(event.Player)
}

// playerProcessServant ticks the servant runtime for a player
// (the OnPlayerProcess entry for processServant).
func (s *shared) playerProcessServant(event *plugins.PlayerProcessEvent) {
	if event == nil || event.Player == nil {
		return
	}
	s.processServant(event.Player)
}

// ---------------------------------------------------------------------------
// Registration
// ---------------------------------------------------------------------------

// registerServants wires Servants (the coordinator wires this
// into register() at merge; do not call it from here).
func (s *shared) registerServants(api *plugins.Api) {
	if api == nil {
		return
	}
	api.OnPlayerLogin(s.loginServant)
	api.OnPlayerProcess(s.playerProcessServant)
	api.OnItemOnNpc(func(event *plugins.PluginItemOnNpcEvent) {
		event.Handled = s.itemOnServant(event)
	}, nil)
	api.OnObjectInteraction(func(event *plugins.ObjectInteractionEvent) {
		event.Handled = s.servantFurnitureClick(event)
	})
	s.resolveServantIDs()
	if s.tables == nil {
		return
	}
	var npcIDs []int
	for _, def := range s.tables.Servants {
		npcIDs = append(npcIDs, def.NPCID, def.NPCID+1)
	}
	if s.tables.ChiefServantNPCID > 0 {
		npcIDs = append(npcIDs, s.tables.ChiefServantNPCID)
	}
	if len(npcIDs) > 0 {
		api.OnNpcClick(npcIDs, 1, s.talkServantNPC)
	}
}

// resolveServantIDs fills the fetch-material and sawmill
// lookups from the cache (gameval first, display name
// fallback — the tables.go resolver precedent).
func (s *shared) resolveServantIDs() {
	servantFetchIDs = nil
	servantSawmillRecipes = map[int][2]int{}
	if s == nil || s.tables == nil || s.tables.defs == nil {
		return
	}
	defs := s.tables.defs
	resolve := func(gameval, display string) int {
		if id, ok, err := defs.GetObjId(gameval); err == nil && ok && id > 0 {
			return id
		}
		if s.tables.itemsByName != nil {
			if id, ok := s.tables.itemsByName[strings.ToLower(display)]; ok && id > 0 {
				return id
			}
		}
		return 0
	}
	gamevals := []string{"plank", "plank_oak", "plank_teak", "plank_mahogany",
		"soft_clay", "limestone_brick", "steel_bar", "bolt_of_cloth",
		"gold_leaf", "marble_block", "magic_stone"}
	for i, name := range servantFetchMaterialNames {
		servantFetchIDs = append(servantFetchIDs, resolve(gamevals[i], name))
	}
	logGamevals := []string{"logs", "oak_logs", "teak_logs", "mahogany_logs",
		"camphor_logs", "ironwood_logs", "rosewood_logs"}
	plankGamevals := []string{"plank", "plank_oak", "plank_teak", "plank_mahogany",
		"plank_camphor", "plank_ironwood", "plank_rosewood"}
	for i, name := range servantSawmillLogs {
		logID := resolve(logGamevals[i], name)
		plankID := resolve(plankGamevals[i], servantSawmillPlanks[i])
		if logID > 0 && plankID > 0 {
			servantSawmillRecipes[logID] = [2]int{plankID, servantSawmillFees[i]}
		}
	}
}

// ---------------------------------------------------------------------------
// Exported entry points (the TS module.exports surface, for
// Slice B's house enter/leave/call paths)
// ---------------------------------------------------------------------------

// CallServant calls the owner's servant to them.
func CallServant(p *game.Player) { plugin.CallServant(p) }

// CallServantFromOptions is House Options' Call Servant.
func CallServantFromOptions(p *game.Player) bool { return plugin.CallServantFromOptions(p) }

// PayServant pays the servant's wage from the inventory.
func PayServant(p *game.Player) bool { return plugin.payServant(p) }

// StartServantTask sends the servant on an errand.
func StartServantTask(p *game.Player, task ServantTask) bool {
	return plugin.startServantTask(p, task)
}

// FireServant dismisses the servant.
func FireServant(p *game.Player) bool { return plugin.fireServant(p) }

// ChangeServantMoney deposits/withdraws money-bag coins.
func ChangeServantMoney(p *game.Player, amount int) bool {
	return plugin.changeServantMoney(p, amount)
}

// EnterServantHouse starts the servant runtime on entry.
func EnterServantHouse(p *game.Player, house *House) { plugin.EnterServantHouse(p, house) }

// LeaveServantHouse clears the servant runtime on leaving.
func LeaveServantHouse(p *game.Player, house *House) { plugin.LeaveServantHouse(p, house) }

// ProcessServant runs the servant's per-tick work.
func ProcessServant(p *game.Player) { plugin.processServant(p) }

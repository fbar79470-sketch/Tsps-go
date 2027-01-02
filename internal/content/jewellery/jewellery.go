// Package jewellery is the Go port of Jewellery
// (plugins/items/Jewellery.plugin.js, 326 lines, plus
// Teleports.Jewellery.js, 350, Recharge.Jewellery.js, 123, and
// RechargeDragonstone.Jewellery.js, 105; Phase 100,
// PHASE100_PLAN.md). Charged and eternal teleport jewellery:
// Rub and worn-option teleports, destination prompts, charge
// counts, Check messages, fountain/totem recharging and the
// Recharge Dragonstone Lunar spell. The piece table and item
// ids are transcribed (ItemIdentifiers.ts), no verbatim import.
//
// Ring of wealth teleports ride the destinations table here;
// imbue/death-imbue (RingOfWealth) and Lightbearer landed
// Phase 112 in wealth.go; coin collection/RDT in npcdrops.
package jewellery

import (
	"math/rand"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	defaultWildernessLevel   = 20
	dragonstoneWilderness    = 30
	lockedDestinationMessage = "You have not yet unlocked that destination."
	zeahVisitedVarbit        = 4897 // zeah_playerhasvisited
	farmingGuildIntermediate = 45
	promptPageSize           = 5
	firstWornOptionClick     = 2
	chargeColour             = "7f007f"
	ardougneHardRechargeTask = "recharge-some-jewellery-at-the-totem-in-the-lege"
	wealthAutoCollectAttr    = "ring-of-wealth-auto-collect"
)

var countWords = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}

type destination struct {
	label string
	// menu is the Rub menu's text where the game words it
	// differently from the label (ring of dueling).
	menu          string
	aliases       []string
	tile          game.Location
	tileKind      string // "", "corporeal", "farming", "respawn"
	questKey      string
	kourend       bool
	colosseumRank string
	lockedMessage string
}

type rechargeRule struct {
	heroes          bool
	totem           bool
	wealth          bool
	questKey        string // "" = no quest gate
	spellNeedsQuest bool
	eternalChance   int
}

type piece struct {
	key               string
	noun              string
	unit              string // default "charge"
	digits            bool
	charged           [][2]int // {itemId, charges}, most first
	spent             int      // 0 = crumbles on last charge
	rechargeable      bool
	recharge          *rechargeRule
	eternal           []int
	wildernessLevel   int // 0 = default
	rubMessage        string
	emptyMessage      string
	lastChargeMessage string
	confirmWilderness bool
	teleportOptions   []string // default ["Rub"]
	subOps            []string
	// actionRows are a Rub submenu's action rows (slayer
	// ring: Contact Master, Partner, Open Log); its Teleport
	// submenu rows are the destinations.
	actionRows []string
	// nowhereMenu is the Rub menu's nowhere row text.
	nowhereMenu  string
	destinations []destination
	// nextOverride maps a charged id to the id one charge leaves
	// (ring of wealth variants whose next id is not charges-1's).
	nextOverride map[int]int
	// silentCharges suppresses the per-charge count message
	// (ring of wealth only speaks on the last charge).
	silentCharges bool
}

func loc(x, y, z int) game.Location { return game.Location{X: x, Y: y, Z: z} }

var gloryDestinations = []destination{
	{label: "Edgeville", tile: loc(3087, 3496, 0)},
	{label: "Karamja", tile: loc(2918, 3176, 0)},
	{label: "Draynor Village", tile: loc(3105, 3251, 0)},
	{label: "Al Kharid", tile: loc(3293, 3163, 0)},
}

// pieces is Teleports.Jewellery.js JEWELLERY, transcribed, plus
// the ring of wealth over RING_OF_WEALTH_DESTINATIONS.
var pieces = []*piece{
	{
		key: "glory", noun: "amulet",
		charged:           [][2]int{{11978, 6}, {11976, 5}, {1712, 4}, {1710, 3}, {1708, 2}, {1706, 1}},
		spent:             1704,
		rechargeable:      true,
		recharge:          &rechargeRule{heroes: true, questKey: "heroes_quest", eternalChance: 25000},
		eternal:           []int{19707},
		wildernessLevel:   dragonstoneWilderness,
		rubMessage:        "You rub the amulet...",
		emptyMessage:      "Your amulet hasn't got any charges left.",
		lastChargeMessage: "You use your amulet's last charge.",
		destinations:      gloryDestinations,
	},
	{
		key: "glory_trimmed", noun: "amulet",
		charged:           [][2]int{{11964, 6}, {11966, 5}, {10354, 4}, {10356, 3}, {10358, 2}, {10360, 1}},
		spent:             10362,
		rechargeable:      true,
		recharge:          &rechargeRule{heroes: true, questKey: "heroes_quest", eternalChance: 25000},
		wildernessLevel:   dragonstoneWilderness,
		rubMessage:        "You rub the amulet...",
		emptyMessage:      "Your amulet hasn't got any charges left.",
		lastChargeMessage: "You use your amulet's last charge.",
		destinations:      gloryDestinations,
	},
	{
		key: "games", noun: "games necklace", unit: "use",
		charged:           [][2]int{{3853, 8}, {3855, 7}, {3857, 6}, {3859, 5}, {3861, 4}, {3863, 3}, {3865, 2}, {3867, 1}},
		rubMessage:        "You rub the necklace...",
		emptyMessage:      "Your necklace hasn't got any charges left.",
		lastChargeMessage: "Your games necklace crumbles to dust.",
		destinations: []destination{
			{label: "Burthorpe", tile: loc(2898, 3552, 0)},
			{label: "Barbarian Outpost", tile: loc(2519, 3572, 0)},
			{label: "Corporeal Beast", tile: loc(2967, 4381, 2), tileKind: "corporeal"},
			{label: "Tears of Guthix", tile: loc(3245, 9500, 2), questKey: "tears_of_guthix"},
			{label: "Wintertodt Camp", tile: loc(1627, 3941, 0), kourend: true},
		},
	},
	{
		key: "dueling", noun: "ring of dueling", unit: "use",
		charged:           [][2]int{{2552, 8}, {2554, 7}, {2556, 6}, {2558, 5}, {2560, 4}, {2562, 3}, {2564, 2}, {2566, 1}},
		rubMessage:        "You rub the ring...",
		emptyMessage:      "Your ring hasn't got any charges left.",
		lastChargeMessage: "Your ring of dueling crumbles to dust.",
		nowhereMenu:       "Nowhere.",
		destinations: []destination{
			{label: "Emir's Arena", menu: "Emir's Arena.", aliases: []string{"Duel Arena", "PvP Arena"}, tile: loc(3315, 3235, 0)},
			{label: "Castle Wars", menu: "Castle Wars Arena.", tile: loc(2440, 3090, 0)},
			{label: "Ferox Enclave", menu: "Ferox Enclave.", tile: loc(3151, 3636, 0)},
			{label: "Fortis Colosseum", menu: "Fortis Colosseum.", tile: loc(1793, 3107, 0), colosseumRank: "Hero",
				lockedMessage: "This destination is unlocked by reaching <col=ff0000>Hero</col> status in the Fortis<br>Colosseum."},
		},
	},
	{
		key: "skills", noun: "skills necklace",
		charged:           [][2]int{{11968, 6}, {11970, 5}, {11105, 4}, {11107, 3}, {11109, 2}, {11111, 1}},
		spent:             11113,
		rechargeable:      true,
		recharge:          &rechargeRule{totem: true, questKey: "legends_quest", spellNeedsQuest: true},
		wildernessLevel:   dragonstoneWilderness,
		emptyMessage:      "You will need to recharge your skills necklace before you can use it again.",
		lastChargeMessage: "You use your skills necklace's last charge.",
		destinations: []destination{
			{label: "Fishing Guild", tile: loc(2613, 3389, 0)},
			{label: "Mining Guild", tile: loc(3048, 9763, 0)},
			{label: "Crafting Guild", tile: loc(2935, 3295, 0)},
			{label: "Cooking Guild", tile: loc(3143, 3439, 0)},
			{label: "Woodcutting Guild", tile: loc(1661, 3505, 0), kourend: true},
			{label: "Farming Guild", tile: loc(1248, 3719, 0), tileKind: "farming", kourend: true},
		},
	},
	{
		key: "combat", noun: "combat bracelet",
		charged:           [][2]int{{11972, 6}, {11974, 5}, {11118, 4}, {11120, 3}, {11122, 2}, {11124, 1}},
		spent:             11126,
		rechargeable:      true,
		recharge:          &rechargeRule{totem: true, questKey: "legends_quest", spellNeedsQuest: true},
		wildernessLevel:   dragonstoneWilderness,
		rubMessage:        "You rub the bracelet...",
		emptyMessage:      "You will need to recharge your combat bracelet before you can use it again.",
		lastChargeMessage: "You use your combat bracelet's last charge.",
		destinations: []destination{
			{label: "Warriors' Guild", tile: loc(2882, 3547, 0)},
			{label: "Champions' Guild", tile: loc(3192, 3367, 0)},
			{label: "Monastery", aliases: []string{"Edgeville Monastery"}, tile: loc(3052, 3487, 0)},
			{label: "Ranging Guild", tile: loc(2655, 3443, 0)},
		},
	},
	{
		key: "burning", noun: "burning amulet", unit: "use",
		charged:           [][2]int{{21166, 5}, {21169, 4}, {21171, 3}, {21173, 2}, {21175, 1}},
		rubMessage:        "You rub the amulet...",
		emptyMessage:      "Your amulet hasn't got any charges left.",
		lastChargeMessage: "Your burning amulet crumbles away.",
		confirmWilderness: true,
		destinations: []destination{
			{label: "Chaos Temple", tile: loc(3235, 3637, 0)},
			{label: "Bandit Camp", tile: loc(3038, 3651, 0)},
			{label: "Lava Maze", tile: loc(3027, 3839, 0)},
		},
	},
	{
		key: "digsite", noun: "Digsite Pendant", unit: "use",
		charged:           [][2]int{{11194, 5}, {11193, 4}, {11192, 3}, {11191, 2}, {11190, 1}},
		rubMessage:        "You rub the pendant...",
		emptyMessage:      "Your pendant hasn't got any charges left.",
		lastChargeMessage: "Your Digsite Pendant crumbles to dust.",
		destinations: []destination{
			{label: "Digsite", tile: loc(3340, 3445, 0)},
			{label: "Fossil Island", tile: loc(3763, 3870, 1), questKey: "bone_voyage"},
			{label: "Lithkren Dungeon", aliases: []string{"Lithkren"}, tile: loc(3547, 10456, 0), questKey: "dragon_slayer_ii"},
		},
	},
	{
		key: "passage", noun: "necklace of passage", unit: "use",
		charged:           [][2]int{{21146, 5}, {21149, 4}, {21151, 3}, {21153, 2}, {21155, 1}},
		rubMessage:        "You rub the necklace...",
		emptyMessage:      "Your necklace hasn't got any charges left.",
		lastChargeMessage: "Your necklace of passage crumbles away.",
		destinations: []destination{
			{label: "Wizards' Tower", tile: loc(3113, 3177, 0)},
			{label: "The Outpost", tile: loc(2428, 3349, 0)},
			{label: "Eagles' Eyrie", tile: loc(3406, 3157, 0)},
			{label: "Wyrmscraig", tile: loc(2592, 2220, 0)},
		},
	},
	{
		key: "slayer", noun: "Slayer ring", digits: true,
		charged:           [][2]int{{11866, 8}, {11867, 7}, {11868, 6}, {11869, 5}, {11870, 4}, {11871, 3}, {11872, 2}, {11873, 1}},
		spent:             4155, // enchanted gem
		eternal:           []int{21268},
		wildernessLevel:   dragonstoneWilderness,
		rubMessage:        "You rub the ring...",
		emptyMessage:      "Your ring hasn't got any charges left.",
		lastChargeMessage: "Your Slayer ring has worn out.",
		// Rub's submenu rows are actions; Teleport's are the
		// destinations. A bare Teleport click offers the list.
		teleportOptions: []string{"Teleport"},
		actionRows:      []string{"master", "partner", "log"},
		destinations: []destination{
			{label: "Slayer Tower", tile: loc(3429, 3538, 0), questKey: "priest_in_peril"},
			{label: "Fremennik Slayer Dungeon", aliases: []string{"Fremennik Dungeon"}, tile: loc(2807, 10002, 0)},
			{label: "Tarn's Lair", tile: loc(3185, 4601, 0), questKey: "haunted_mine"},
			{label: "Stronghold Slayer Cave", aliases: []string{"Stronghold"}, tile: loc(2431, 3424, 0)},
			{label: "Dark Beasts", tile: loc(2027, 4637, 0), questKey: "mournings_end_part_ii"},
			{label: "Wyrmscraig Cavern", tile: loc(2581, 8633, 0), questKey: "fallen_from_grace"},
		},
	},
	{
		key: "returning", noun: "ring of returning", unit: "use",
		charged:           [][2]int{{21129, 5}, {21132, 4}, {21134, 3}, {21136, 2}, {21138, 1}},
		emptyMessage:      "Your ring hasn't got any charges left.",
		lastChargeMessage: "Your ring of returning crumbles to dust.",
		destinations: []destination{
			{label: "Respawn point", tileKind: "respawn"},
		},
	},
	{
		key: "wealth", noun: "ring of wealth", unit: "use",
		charged: [][2]int{
			{11980, 5}, {11982, 4}, {11984, 3}, {11986, 2}, {11988, 1},
			{20786, 5}, {20787, 4}, {20788, 3}, {20789, 2}, {20790, 1},
			{21456, 5}, {21457, 1}, {21458, 5}, {21459, 1},
		},
		spent:           2572,
		rechargeable:    true,
		recharge:        &rechargeRule{wealth: true},
		wildernessLevel: dragonstoneWilderness,
		emptyMessage:    "Your ring of wealth has no charges left.",
		// RingOfWealth.consumeCharge speaks only on the last charge.
		lastChargeMessage: "Your ring of wealth has run out of charges.",
		silentCharges:     true,
		nextOverride: map[int]int{
			11988: 2572, 20790: 12785, 21456: 11982, 21457: 2572,
			21458: 20787, 21459: 12785,
		},
		destinations: []destination{
			{label: "Grand Exchange", tile: loc(3163, 3478, 0)},
			{label: "Miscellania", tile: loc(2534, 3862, 0), questKey: "throne_of_miscellania"},
			{label: "Falador Park", aliases: []string{"Falador"}, tile: loc(2995, 3375, 0)},
			{label: "Dondakan", aliases: []string{"Dondakan's Rock"}, tile: loc(2824, 10168, 0), questKey: "between_a_rock"},
		},
	},
}

// wealthSpentIDs are the uncharged ring of wealth ids (plain and
// imbued); both read as 0 charges for the empty message.
var wealthSpentIDs = []int{2572, 12785}

// wealthActions is RingOfWealth ACTIONS order (cache params
// 451-456): Miscellania, Grand Exchange, Falador, Dondakan,
// Boss Log, Coin Collection. Indexes into wealth destinations;
// -1 boss log, -2 coin collection.
var wealthActions = []int{1, 0, 2, 3, -1, -2}

type entry struct {
	piece   *piece
	charges int // -1 = eternal
}

var byItem = func() map[int]*entry {
	m := map[int]*entry{}
	for _, p := range pieces {
		for _, c := range p.charged {
			m[c[0]] = &entry{piece: p, charges: c[1]}
		}
		for _, id := range p.eternal {
			m[id] = &entry{piece: p, charges: -1}
		}
		if p.rechargeable && p.spent != 0 {
			if _, ok := m[p.spent]; !ok {
				m[p.spent] = &entry{piece: p, charges: 0}
			}
		}
	}
	for _, id := range wealthSpentIDs {
		m[id] = &entry{piece: pieceByKey("wealth"), charges: 0}
	}
	return m
}()

func pieceByKey(key string) *piece {
	for _, p := range pieces {
		if p.key == key {
			return p
		}
	}
	return nil
}

type shared struct {
	api  *plugins.Api
	emit func(name string, payload any)
	rand func() float64
}

var instance = &shared{rand: rand.Float64}

func (s *shared) emitEvent(name string, payload any) {
	if s != nil && s.emit != nil {
		s.emit(name, payload)
	}
}

func (p *piece) unitName() string {
	if p.unit != "" {
		return p.unit
	}
	return "charge"
}

func (p *piece) wildLimit() int {
	if p.wildernessLevel != 0 {
		return p.wildernessLevel
	}
	return defaultWildernessLevel
}

// nextItemID is the id one charge leaves behind (0 = crumbles).
func (p *piece) nextItemID(itemID, charges int) int {
	if next, ok := p.nextOverride[itemID]; ok {
		return next
	}
	if charges == 1 {
		return p.spent
	}
	for _, c := range p.charged {
		if c[1] == charges-1 {
			return c[0]
		}
	}
	return p.spent
}

func chargeMessage(p *piece, charges int) string {
	unit := p.unitName()
	switch {
	case charges < 0:
		return "No charges were used since it holds unlimited charges."
	case charges == 1:
		return p.lastChargeMessage
	case charges == 2:
		return "Your " + p.noun + " has one " + unit + " left."
	}
	left := charges - 1
	count := ""
	if p.digits || left >= len(countWords) {
		count = itoa(left)
	} else {
		count = countWords[left]
	}
	return "Your " + p.noun + " has " + count + " " + unit + "s left."
}

func checkMessage(p *piece, charges int) string {
	unit := p.unitName()
	if charges < 0 {
		return "Your " + p.noun + " has unlimited " + unit + "s."
	}
	plural := "s"
	if charges == 1 {
		plural = ""
	}
	return "Your " + p.noun + " has " + itoa(charges) + " " + unit + plural + " left."
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// container is the inventory/equipment surface charge use needs.
type container interface {
	Items() []game.Item
	SetItem(slot int, item game.Item)
	DeleteAtSlot(slot, amount int, refresh bool)
	RefreshItems()
}

func containersOf(player *game.Player) []container {
	var out []container
	if player == nil {
		return out
	}
	if inv := player.Inventory(); inv != nil {
		out = append(out, inv)
	}
	if eq := player.Equipment(); eq != nil {
		out = append(out, eq)
	}
	return out
}

// findItem locates an item by id in inventory, then equipment
// (upstream findItem's id fallback; Go items are values).
func findItem(player *game.Player, itemID int) (container, int, bool) {
	for _, c := range containersOf(player) {
		for slot, item := range c.Items() {
			if item.ID() == itemID {
				return c, slot, true
			}
		}
	}
	return nil, -1, false
}

// useCharge spends one charge on arrival, swapping in the next
// item or crumbling the last one.
func (s *shared) useCharge(player *game.Player, castID int) {
	c, slot, ok := findItem(player, castID)
	if !ok {
		return
	}
	e := byItem[c.Items()[slot].ID()]
	if e == nil || e.charges == 0 {
		return
	}
	p := e.piece
	if !p.silentCharges || e.charges == 1 {
		player.SendMessage("<col=" + chargeColour + ">" + chargeMessage(p, e.charges) + "</col>")
	}
	if e.charges < 0 {
		return
	}
	bump253(player, chargesUsedAttr253)
	nextID := p.nextItemID(castID, e.charges)
	if nextID == 0 {
		bump253(player, crumblesAttr253)
	}
	equipped := player.Equipment() != nil && c == container(player.Equipment())
	if nextID != 0 {
		c.SetItem(slot, game.NewItem(nextID, 1))
	} else if equipped {
		c.SetItem(slot, game.NewItem(-1, 0))
	} else {
		c.DeleteAtSlot(slot, 1, false)
	}
	c.RefreshItems()
}

func (s *shared) questComplete(player *game.Player, key string) bool {
	query := &game.QuestStateRequest{Player: player, Key: key}
	s.emitEvent("quest:is-complete", query)
	return query.Complete
}

func (s *shared) colosseumRankReached(player *game.Player, rank string) bool {
	request := map[string]any{"player": player, "rank": rank, "reached": false}
	s.emitEvent("colosseum:has-rank", request)
	reached, _ := request["reached"].(bool)
	return reached
}

func visitedKourend(player *game.Player) bool {
	if player == nil {
		return false
	}
	if reader, ok := player.Session.(interface{ GetVarbit(int) int }); ok {
		return reader.GetVarbit(zeahVisitedVarbit) > 0
	}
	return false
}

func statement(player *game.Player, text string) {
	if player == nil || player.GetDialogueManager() == nil {
		return
	}
	player.GetDialogueManager().StartDialogues(
		game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text)))
}

func (s *shared) destinationTile(player *game.Player, dest *destination) game.Location {
	switch dest.tileKind {
	case "corporeal":
		request := map[string]any{"player": player, "tile": dest.tile}
		s.emitEvent("corporeal:teleport-destination", request)
		if tile, ok := request["tile"].(game.Location); ok {
			return tile
		}
		return dest.tile
	case "farming":
		if player != nil && player.Skills() != nil &&
			player.Skills().MaxLevel(game.SkillFarming) >= farmingGuildIntermediate {
			return loc(1248, 3725, 0)
		}
		return dest.tile
	case "respawn":
		return game.DefaultRespawnLocation
	}
	return dest.tile
}

// teleport runs the locked checks, teleport requirements and the
// confirm flow; the charge goes on arrival.
func (s *shared) teleport(player *game.Player, itemID int, dest *destination) {
	e := byItem[itemID]
	if e == nil || player == nil {
		return
	}
	if _, _, ok := findItem(player, itemID); !ok {
		return
	}
	p := e.piece
	if e.charges == 0 {
		player.SendMessage(p.emptyMessage)
		return
	}
	if dest.colosseumRank != "" && !s.colosseumRankReached(player, dest.colosseumRank) {
		statement(player, dest.lockedMessage)
		return
	}
	if (dest.questKey != "" && !s.questComplete(player, dest.questKey)) ||
		(dest.kourend && !visitedKourend(player)) {
		statement(player, lockedDestinationMessage)
		return
	}
	target := s.destinationTile(player, dest)
	if !game.CheckTeleportReqs(player, target, p.wildLimit(), "") {
		return
	}
	game.ConfirmTeleport(player, target, func(*game.Item) {
		game.Teleport(player, target, game.TeleportTypeNormal, func() {
			s.useCharge(player, itemID)
			recordTeleport253(player, p.key, dest.label)
			s.emitEvent("jewellery:teleport-arrival", map[string]any{
				"player": player, "key": p.key, "label": dest.label,
			})
		}, nil)
	}, p.wildLimit(), game.TeleportConfirmOptions{Item: itemID})
}

// confirmAndTeleport asks first for Wilderness destinations
// (burning amulet).
func (s *shared) confirmAndTeleport(player *game.Player, itemID int, dest *destination) {
	e := byItem[itemID]
	if e == nil || !e.piece.confirmWilderness {
		s.teleport(player, itemID, dest)
		return
	}
	target := s.destinationTile(player, dest)
	level := (&game.Wilderness{}).LevelAt(target.X, target.Y)
	if s.api == nil {
		return
	}
	s.api.SendMultiChatboxPrompt(player,
		"That's in level "+itoa(level)+" Wilderness.",
		"Okay, teleport to level "+itoa(level)+" Wilderness.",
		plugins.PromptCallback(func(*game.Player, int, string) {
			s.teleport(player, itemID, dest)
		}),
		"No.", plugins.PromptCallback(func(*game.Player, int, string) {}),
	)
}

// promptDestinations shows the destination list, paging with
// "More..." when it does not fit five options.
func (s *shared) promptDestinations(player *game.Player, itemID int, dests []destination, includeNowhere bool) {
	s.promptDestinationsFor(player, itemID, nil, dests, includeNowhere)
}

func (s *shared) promptDestinationsFor(player *game.Player, itemID int, piece *piece, dests []destination, includeNowhere bool) {
	if s.api == nil {
		return
	}
	type option struct {
		label string
		run   func()
	}
	var options []option
	for i := range dests {
		dest := &dests[i]
		label := dest.label
		if dest.menu != "" {
			label = dest.menu
		}
		options = append(options, option{label, func() {
			s.confirmAndTeleport(player, itemID, dest)
		}})
	}
	if includeNowhere {
		nowhere := "Nowhere"
		if piece != nil && piece.nowhereMenu != "" {
			nowhere = piece.nowhereMenu
		}
		options = append(options, option{nowhere, func() {}})
	}
	page := options
	if len(options) > promptPageSize {
		rest := dests[promptPageSize-1:]
		page = append(append([]option{}, options[:promptPageSize-1]...),
			option{"More...", func() {
				s.promptDestinationsFor(player, itemID, piece, rest, includeNowhere)
			}})
	}
	pairs := make([]any, 0, len(page)*2)
	for _, opt := range page {
		run := opt.run
		pairs = append(pairs, opt.label, plugins.PromptCallback(
			func(*game.Player, int, string) { run() }))
	}
	s.api.SendMultiChatboxPrompt(player, "Where would you like to teleport to?", pairs...)
}

func (s *shared) rub(player *game.Player, itemID int) {
	e := byItem[itemID]
	if e == nil {
		return
	}
	if e.charges == 0 {
		player.SendMessage(e.piece.emptyMessage)
		return
	}
	if e.piece.rubMessage != "" {
		player.SendMessage(e.piece.rubMessage)
	}
	dests := e.piece.destinations
	if len(dests) == 1 {
		s.confirmAndTeleport(player, itemID, &dests[0])
		return
	}
	s.promptDestinationsFor(player, itemID, e.piece, dests, len(dests) < promptPageSize)
}

func normalise(text string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.ToLower(text), "teleport to "))
}

func destinationNamed(p *piece, name string) *destination {
	wanted := normalise(name)
	if wanted == "" {
		return nil
	}
	for i := range p.destinations {
		dest := &p.destinations[i]
		if normalise(dest.label) == wanted {
			return dest
		}
		for _, alias := range dest.aliases {
			if normalise(alias) == wanted {
				return dest
			}
		}
	}
	return nil
}

func (p *piece) options() []string {
	if len(p.teleportOptions) > 0 {
		return p.teleportOptions
	}
	return []string{"Rub"}
}

// subOp is a Rub submenu action (slayer ring Check/Teleport/
// Master/Partner/Log; Master, Partner and Log aren't built).
func (s *shared) subOp(player *game.Player, itemID int, e *entry, action string) {
	switch action {
	case "teleport":
		s.rub(player, itemID)
	case "check":
		bump253(player, checksAttr253)
		player.SendMessage(checkMessage(e.piece, e.charges))
		if e.piece.key == "slayer" {
			s.emitEvent("slayer:check", map[string]any{"player": player, "handled": false})
		}
	default:
		player.SendMessage("Nothing interesting happens.")
	}
}

// wealthAction runs one ring of wealth ACTIONS entry.
func (s *shared) wealthAction(player *game.Player, itemID, action int) bool {
	p := pieceByKey("wealth")
	switch {
	case action >= 0 && action < len(p.destinations):
		s.teleport(player, itemID, &p.destinations[action])
	case action == -1:
		player.SendMessage("Boss log is not available yet.")
	case action == -2:
		enabled := player.GetAttribute(wealthAutoCollectAttr) == false
		player.SetAttribute(wealthAutoCollectAttr, enabled)
		word := "now"
		if !enabled {
			word = "no longer"
		}
		player.SendMessage("Your ring of wealth will " + word + " collect currency drops.")
	default:
		return false
	}
	return true
}

func (s *shared) handleAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	e := byItem[event.ItemID]
	if e == nil {
		return
	}
	player, itemID := event.Player, event.ItemID
	p := e.piece
	equipped := event.InterfaceID == game.EquipmentInventoryInterfaceID

	if p.key == "wealth" {
		s.handleWealthAction(event, e, equipped)
		return
	}

	if equipped {
		// Worn options: match by name, falling back to position
		// when the click carries no option text (cache params
		// 451+ have no Go accessor; see PHASE100_PLAN.md).
		if named := destinationNamed(p, event.Option); named != nil {
			event.Handled = true
			s.confirmAndTeleport(player, itemID, named)
			return
		}
		if event.Option != "" {
			for _, opt := range p.options() {
				if normalise(opt) == normalise(event.Option) {
					event.Handled = true
					s.rub(player, itemID)
					return
				}
			}
			return
		}
		if idx := event.ClickType - firstWornOptionClick; idx >= 0 && idx < len(p.destinations) {
			event.Handled = true
			s.confirmAndTeleport(player, itemID, &p.destinations[idx])
		}
		return
	}

	if event.SubOpID > 0 && len(p.actionRows) > 0 && normalise(event.Option) == "rub" {
		if event.SubOpID-1 < len(p.actionRows) {
			event.Handled = true
			s.subOp(player, itemID, e, p.actionRows[event.SubOpID-1])
		}
		return
	}
	if event.SubOpID > 0 && len(p.subOps) > 0 {
		if event.SubOpID-1 < len(p.subOps) {
			event.Handled = true
			s.subOp(player, itemID, e, p.subOps[event.SubOpID-1])
		}
		return
	}
	if event.SubOpID > 0 {
		if event.SubOpID-1 < len(p.destinations) {
			event.Handled = true
			if p.rubMessage != "" && e.charges != 0 {
				player.SendMessage(p.rubMessage)
			}
			s.confirmAndTeleport(player, itemID, &p.destinations[event.SubOpID-1])
		}
		return
	}
	if named := destinationNamed(p, event.Option); named != nil {
		event.Handled = true
		s.confirmAndTeleport(player, itemID, named)
		return
	}
	for _, opt := range p.options() {
		if normalise(opt) == normalise(event.Option) {
			event.Handled = true
			s.rub(player, itemID)
			return
		}
	}
}

// handleWealthAction is RingOfWealth's item-action routing:
// named/sub-op/worn ACTIONS first, then Rub prompt, Features.
func (s *shared) handleWealthAction(event *plugins.PluginItemActionEvent, e *entry, equipped bool) {
	player, itemID := event.Player, event.ItemID
	option := strings.ToLower(event.Option)

	// Named destination / boss log / coin collection.
	if named := destinationNamed(e.piece, event.Option); named != nil {
		event.Handled = true
		s.teleport(player, itemID, named)
		return
	}
	if strings.HasPrefix(option, "boss log") {
		event.Handled = true
		s.wealthAction(player, itemID, -1)
		return
	}
	if strings.HasPrefix(option, "coin collection") {
		event.Handled = true
		s.wealthAction(player, itemID, -2)
		return
	}
	if event.SubOpID > 0 && event.SubOpID-1 < len(wealthActions) {
		event.Handled = true
		s.wealthAction(player, itemID, wealthActions[event.SubOpID-1])
		return
	}
	if equipped {
		if idx := event.ClickType - firstWornOptionClick; idx >= 0 && idx < len(wealthActions) {
			event.Handled = true
			s.wealthAction(player, itemID, wealthActions[idx])
		}
		return
	}
	if option == "rub" || event.ClickType == 1 {
		event.Handled = true
		s.rub(player, itemID)
		return
	}
	if option == "features" || event.ClickType == 2 {
		event.Handled = true
		if s.api == nil {
			return
		}
		state := "On"
		if player.GetAttribute(wealthAutoCollectAttr) == false {
			state = "Off"
		}
		s.api.SendMultiChatboxPrompt(player, "Ring of wealth features",
			"Currency collection: "+state,
			plugins.PromptCallback(func(*game.Player, int, string) {
				s.wealthAction(player, itemID, -2)
			}),
			"Cancel", plugins.PromptCallback(func(*game.Player, int, string) {}),
		)
		return
	}
	if event.ClickType == 3 {
		event.Handled = true
		s.rub(player, itemID)
	}
}

// Plugin is the registered Jewellery plugin value.
var Plugin = plugins.Plugin{
	Name:        "Jewellery",
	Description: "Runs charged and eternal jewellery such as dueling rings, games necklaces and glories: Rub and worn-option teleports, charge counts and Check messages.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.api = api
		instance.emit = api.EmitCustomEvent
		api.OnItemAction(instance.handleAction)
		api.OnItemOnObject(instance.rechargeAtFountain, nil)
		api.OnSpellCast(instance.castRechargeDragonstone)
		registerJewelleryScoreboard253(api)
	},
}

func init() { plugins.Register(Plugin) }

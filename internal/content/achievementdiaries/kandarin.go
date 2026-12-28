package achievementdiaries

import (
	"math/rand"
	"reflect"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Kandarin task wiring (KandarinDiary.AchievementDiaries.js +
// KandarinDiaryFinish.AchievementDiaries.js): 37 of the 43
// catalogue tasks. Already credited elsewhere in Go: Galahad's
// tea (Holy Grail), both agility laps (Agility courses), the
// Ranging Guild entry (Guilds), stringing a maple shortbow in
// Seers' bank (Fletching's data-driven diaries). No TS listener
// here and no Go producer: create a Mind helmet (Elemental
// Workshop II upstream, unported). Fail-closed as in TS: the
// Barbarian Assault wave-complete and granite-body-bought
// listeners and the fairy-rings:travelled listener are wired
// but nothing produces their events yet (no Barbarian Assault
// or fairy rings in Go); the BA blackboard read likewise
// always refuses, since no Go content sets the BA role-level
// attributes.
//
// Ordered tasks follow the Wiki's "completing or updating any
// other task in-between these steps will reset the progress"
// rule as upstream implements it: a pending sequence is dropped
// only when another task newly completes (diary:task-completed,
// the Go form of TS's diary:task completed answer). Repeated,
// rejected and private attempts leave it intact; this file's
// own credit clears its sequence before that event arrives.
const (
	kandarinDiary = "kandarin"

	kandarinElementalsAttribute = "kandarin-diary:workshop-elementals"
	kandarinFlaxAttribute       = "kandarin-diary:flax-picked"
	kandarinAgentAttribute      = "kandarin-diary:seers-agent-style"

	kandarinRawMackerelID      = 353
	kandarinLeapingSturgeonID  = 11332
	kandarinCoalItemID         = 453
	kandarinAdamantSpearID     = 1245
	kandarinRuneHastaID        = 11377
	kandarinWaterOrbID         = 571
	kandarinFlaxItemID         = 1779
	kandarinEarthElementalID   = 1366
	kandarinCandleItemID       = 36
	kandarinStewItemID         = 2003
	kandarinMeatPieItemID      = 2332
	kandarinBeerItemID         = 1917
	kandarinRawBassID          = 363
	kandarinCookedBassID       = 365
	kandarinCookedSharkID      = 385
	kandarinMapleLogsID        = 1517
	kandarinChewedBonesID      = 11338
	kandarinYewLongbowUID      = 66
	kandarinYewLongbowID       = 855
	kandarinIritPotionUnfID    = 101
	kandarinSuperantipoison3ID = 181
	kandarinStaminaMix2ID      = 12633
	kandarinTinyNetID          = 6674
	kandarinFishbowlSeaweedID  = 6669
	kandarinGraniteBodyID      = 10564
	kandarinCookingGauntletsID = 775
	kandarinLockpickID         = 1523
	kandarinSteelArrowtipsID   = 41

	kandarinHemensterChestObjectID = 11742
	kandarinAquariumObjectID       = 10091
	kandarinBaBlackboardObjectID   = 20134

	kandarinSharksRequired = 5
	kandarinFlaxRequired   = 5
	kandarinAllElementals  = 15
)

var kandarinPetFishIDs = []int{6670, 6671, 6672}

var kandarinElementalBits = map[string]int{
	"Earth elemental": 1, "Water elemental": 2,
	"Air elemental": 4, "Fire elemental": 8,
}

// Kandarin bounds (both upstream files), plane as named.
var (
	kandarinCatherbyFishingBox  = area{2820, 2870, 3410, 3445, 0}
	kandarinOttoGrottoBox       = area{2480, 2530, 3460, 3520, 0}
	kandarinSeersOrganBox       = area{2689, 2695, 3459, 3463, 0}
	kandarinWaterfallDungeonBox = area{2540, 2600, 9860, 9910, 0}
	kandarinShadowDungeonBox    = area{2680, 2760, 5040, 5120, 0}
	kandarinSeersFlaxFieldBox   = area{2734, 2753, 3435, 3455, 0}
	kandarinCoalTrucksBox       = area{2568, 2618, 3468, 3512, 0}
	kandarinJutePatchBox        = area{2664, 2669, 3523, 3528, 0}
	kandarinCatherbyFlowerPatch = game.Location{X: 2809, Y: 3463, Z: 0}
	kandarinCatherbyHerbPatch   = game.Location{X: 2813, Y: 3463, Z: 0}
	kandarinWorkshopBox         = area{2680, 2745, 9860, 9920, 0}
	kandarinCatherbyBox         = area{2810, 2870, 3410, 3460, 0}
	kandarinSeersVillageBox     = area{2670, 2780, 3430, 3530, 0}
	kandarinSeersBankRoofBox    = area{2720, 2732, 3486, 3495, 3}
	kandarinSeersCourthouseBox  = area{2731, 2740, 3464, 3473, 0}
)

var (
	kandarinWaterObeliskShoreTile = game.Location{X: 2840, Y: 3434, Z: 0}
	kandarinHemensterChestTile    = game.Location{X: 2639, Y: 3424, Z: 0}
	kandarinSeersAgentTile        = game.Location{X: 2737, Y: 3502, Z: 0}
)

// kandarinPending is KandarinDiaryFinish's pending WeakMap:
// the ordered sequences' per-player progress. It lives at
// package level because the shared state struct is not this
// slice's to edit.
type kandarinPending struct {
	bass        bool
	sharks      int
	sharkCooks  int
	yewLogs     bool
	yewUnstrung bool
	iritUnf     bool
	graniteBody bool
}

var (
	kandarinPendingMu sync.Mutex
	kandarinPendings  = map[playerKey]*kandarinPending{}
	// Hemenster chest relock: the Wiki's 90 seconds, kept per
	// account (by username) so relogging does not reset it.
	kandarinChestMu     sync.Mutex
	kandarinChestLooted = map[string]time.Time{}
)

const kandarinChestRelock = 90 * time.Second

func kandarinAbs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func kandarinState(player *game.Player) *kandarinPending {
	kandarinPendingMu.Lock()
	defer kandarinPendingMu.Unlock()
	pending := kandarinPendings[player]
	if pending == nil {
		pending = &kandarinPending{}
		kandarinPendings[player] = pending
	}
	return pending
}

func kandarinPeek(player *game.Player) *kandarinPending {
	kandarinPendingMu.Lock()
	defer kandarinPendingMu.Unlock()
	return kandarinPendings[player]
}

// kandarinCredit is KandarinDiary's credit: registered, alive.
func (s *state) kandarinCredit(player *game.Player, task string) {
	if player == nil || !player.IsRegistered() || hitpoints(player) <= 0 {
		return
	}
	s.completeDiaryTask(player, kandarinDiary, task)
}

// kandarinActive is KandarinDiaryFinish's active()+credit:
// registered, alive, not on the dying return.
func kandarinActive(player *game.Player) bool {
	return player != nil && player.IsRegistered() &&
		hitpoints(player) > 0 && !player.IsDying()
}

func (s *state) kandarinFinishCredit(player *game.Player, task string) {
	if kandarinActive(player) {
		s.completeDiaryTask(player, kandarinDiary, task)
	}
}

// kandarinDiaryProgress drops the ordered sequences when any
// task newly completes (see the file header).
func (s *state) kandarinDiaryProgress(payload any) {
	player := payloadPlayer(payload)
	if player == nil {
		return
	}
	kandarinPendingMu.Lock()
	delete(kandarinPendings, player)
	kandarinPendingMu.Unlock()
}

// --- KandarinDiary ---

func (s *state) kandarinFished(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player == nil || player.PrivateArea() != nil {
		return
	}
	at := player.Location()
	if itemID == kandarinRawMackerelID && inside(at, kandarinCatherbyFishingBox) {
		s.kandarinCredit(player, "catch-a-mackerel-at-catherby")
	} else if itemID == kandarinLeapingSturgeonID && inside(at, kandarinOttoGrottoBox) {
		s.kandarinCredit(player, "catch-a-leaping-sturgeon")
	}
	// KandarinDiaryFinish's ordered catch-and-cook sequences.
	if !kandarinActive(player) || !inside(at, kandarinCatherbyBox) {
		return
	}
	pending := kandarinState(player)
	if itemID == kandarinRawBassID && !pending.bass {
		pending.bass = true
		s.notifyTaskProgress(player, kandarinDiary, "catch-and-cook-a-bass-in-catherby")
	} else if itemID == rawSharkID && pending.sharks < kandarinSharksRequired {
		pending.sharks++
		s.notifyTaskProgress(player, kandarinDiary,
			"fish-and-cook-5-sharks-in-catherby-using-the-coo")
	}
}

// kandarinPatchLocation reads a farming payload's patch tile.
func kandarinPatchLocation(payload any) (game.Location, bool) {
	patch, ok := payloadField(payload, "Patch")
	if !ok || patch == nil {
		return game.Location{}, false
	}
	x, xOK := payloadInt(patch, "X")
	y, yOK := payloadInt(patch, "Y")
	z, _ := payloadInt(patch, "Z")
	if !xOK || !yOK {
		return game.Location{}, false
	}
	return game.Location{X: x, Y: y, Z: z}, true
}

func (s *state) kandarinPlanted(payload any) {
	player := payloadPlayer(payload)
	crop, _ := payloadString(payload, "Crop")
	patch, ok := kandarinPatchLocation(payload)
	if player != nil && crop == "JUTE" && ok && inside(patch, kandarinJutePatchBox) {
		s.kandarinCredit(player, "plant-some-jute-seeds-in-the-patch-north-of-mcgr")
	}
}

func (s *state) kandarinHarvested(payload any) {
	player := payloadPlayer(payload)
	crop, _ := payloadString(payload, "Crop")
	patch, ok := kandarinPatchLocation(payload)
	if player == nil || !ok {
		return
	}
	if crop == "LIMPWURT" && patch == kandarinCatherbyFlowerPatch {
		s.kandarinCredit(player, "pick-some-limpwurt-root-from-the-farming-patch-i")
	} else if crop == "DWARF_WEED" && patch == kandarinCatherbyHerbPatch {
		s.kandarinCredit(player, "pick-some-dwarf-weed-from-the-herb-patch-at-cath")
	}
}

func (s *state) kandarinMined(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && itemID == kandarinCoalItemID && player.PrivateArea() == nil &&
		inside(player.Location(), kandarinCoalTrucksBox) {
		s.kandarinCredit(player, "mine-some-coal-near-the-coal-trucks")
	}
}

func (s *state) kandarinSmithed(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player == nil || player.PrivateArea() != nil ||
		!inside(player.Location(), kandarinOttoGrottoBox) {
		return
	}
	if itemID == kandarinAdamantSpearID {
		s.kandarinCredit(player, "smith-an-adamant-spear-at-otto-s-grotto")
	} else if itemID == kandarinRuneHastaID {
		s.kandarinCredit(player, "smith-a-rune-hasta-at-otto-s-grotto")
	}
}

func (s *state) kandarinCrafted(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && itemID == kandarinWaterOrbID {
		s.kandarinCredit(player, "charge-a-water-orb")
	}
}

func (s *state) kandarinPicked(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	plant, _ := payloadString(payload, "Plant")
	if player == nil || itemID != kandarinFlaxItemID || plant != "Flax" ||
		player.PrivateArea() != nil ||
		!inside(player.Location(), kandarinSeersFlaxFieldBox) {
		return
	}
	previous := attributeInt(player, kandarinFlaxAttribute)
	picked := previous + 1
	if picked > kandarinFlaxRequired {
		picked = kandarinFlaxRequired
	}
	player.SetAttribute(kandarinFlaxAttribute, picked)
	if picked == kandarinFlaxRequired {
		s.kandarinCredit(player, "collect-five-flax-from-the-seers-flax-fields")
	} else if picked > previous {
		s.notifyTaskProgress(player, kandarinDiary,
			"collect-five-flax-from-the-seers-flax-fields")
	}
}

func (s *state) kandarinBAWave(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.kandarinCredit(player, "complete-a-wave-of-barbarian-assault")
	}
}

func (s *state) kandarinObstacle(payload any) {
	player := payloadPlayer(payload)
	shortcut, _ := payloadString(payload, "Shortcut")
	if player == nil {
		return
	}
	if shortcut == "Log balance (Coal Trucks)" {
		s.kandarinCredit(player, "cross-the-coal-truck-log-shortcut")
	}
	// KandarinDiaryFinish's water obelisk grapple: the mith
	// grapple, not the 72-Agility barehanded climb, landing on
	// the Catherby shore tile.
	method, _ := payloadString(payload, "Method")
	if kandarinActive(player) && shortcut == "Crossbow Tree" &&
		method == "grapple" && player.Location() == kandarinWaterObeliskShoreTile {
		s.kandarinFinishCredit(player,
			"use-the-grapple-shortcut-to-get-from-the-water-o")
	}
}

func (s *state) kandarinFairyRing(payload any) {
	player := payloadPlayer(payload)
	code, _ := payloadString(payload, "Code")
	if player != nil && code == "ALS" {
		s.kandarinCredit(player, "travel-to-mcgrubor-s-wood-by-fairy-ring")
	}
}

func (s *state) kandarinTeleported(payload any) {
	player := payloadPlayer(payload)
	if !kandarinActive(player) {
		return
	}
	name, _ := payloadString(payload, "Name")
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "camelot teleport":
		s.kandarinCredit(player, "teleport-to-camelot")
	case "catherby teleport", "tele group catherby":
		s.kandarinCredit(player, "teleport-to-catherby")
	}
}

func (s *state) kandarinNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil {
		return
	}
	killer, npc := event.Killer, event.NPC
	if killer == nil || npc == nil || killer.PrivateArea() != nil ||
		npc.PrivateArea() != nil {
		return
	}
	name := npcDefinitionName(npc)
	at := npc.Location()
	switch {
	case name == "Fire giant" && inside(at, kandarinWaterfallDungeonBox):
		s.kandarinCredit(killer, "kill-a-fire-giant-inside-baxtorian-waterfall")
	case name == "Shadow Hound" && inside(at, kandarinShadowDungeonBox):
		s.kandarinCredit(killer, "kill-a-shadow-hound-in-the-shadow-dungeon")
	case name == "Mithril dragon":
		s.kandarinCredit(killer, "kill-a-mithril-dragon")
	default:
		bit, isElemental := kandarinElementalBits[name]
		if !isElemental || !inside(at, kandarinWorkshopBox) {
			return
		}
		if name == "Earth elemental" && npc.ContentID() != kandarinEarthElementalID {
			return
		}
		previous := attributeInt(killer, kandarinElementalsAttribute)
		killed := previous | bit
		killer.SetAttribute(kandarinElementalsAttribute, killed)
		if killed == kandarinAllElementals {
			s.kandarinCredit(killer, "defeat-one-of-each-elemental-in-the-workshop")
		} else if killed != previous {
			s.notifyTaskProgress(killer, kandarinDiary,
				"defeat-one-of-each-elemental-in-the-workshop")
		}
	}
}

func (s *state) kandarinPlayOrgan(event *plugins.ObjectInteractionEvent) bool {
	if event != nil && event.Player != nil && inside(event.Location, kandarinSeersOrganBox) {
		s.kandarinCredit(event.Player, "play-the-organ-in-seers-church")
	}
	return false // fall through to the organ's own Play behaviour
}

func (s *state) kandarinTalkSherlock(event *plugins.NpcInteractionEvent) bool {
	if event != nil && event.Player != nil {
		s.kandarinCredit(event.Player, "speak-to-sherlock")
	}
	return false // let the normal conversation continue
}

// --- KandarinDiaryFinish ---

// kandarinDialoguePage reports whether the payload's pages
// name the given transcript page.
func kandarinDialoguePage(payload any, page string) bool {
	value, ok := payloadField(payload, "Pages")
	if !ok || value == nil {
		return false
	}
	pages := reflect.ValueOf(value)
	if pages.Kind() != reflect.Slice && pages.Kind() != reflect.Array {
		return false
	}
	for i := 0; i < pages.Len(); i++ {
		if name, ok := payloadString(pages.Index(i).Interface(), "Page"); ok &&
			name == page {
			return true
		}
	}
	return false
}

// kandarinResolveCandleShop is resolveCandleShop: the first
// shop definition named "Candle Shop", or -1.
func (s *state) kandarinResolveCandleShop() int {
	if s.api == nil || s.api.Core() == nil {
		return -1
	}
	registry := s.api.Core().ShopDefinition()
	if registry == nil {
		return -1
	}
	for _, definition := range registry.All() {
		if definition != nil && definition.Name() == "Candle Shop" {
			return definition.ID()
		}
	}
	return -1
}

func (s *state) kandarinOpenCandleShop(payload any) {
	handled, _ := payloadBool(payload, "Handled")
	action, _ := payloadString(payload, "Action")
	target, _ := payloadString(payload, "Target")
	if handled || action != "open_interface" || target != "Candle Shop" {
		return
	}
	shopID := s.kandarinResolveCandleShop()
	if shopID < 0 {
		return
	}
	player := payloadPlayer(payload)
	if player == nil {
		return
	}
	// Ending this action closes the chatbox, which also closes
	// any shop opened under it: answer now, open once settled.
	setPayloadField(payload, "Handled", true)
	setPayloadField(payload, "End", true)
	s.schedule(1, func() {
		if !player.IsRegistered() || player.GetInterfaceId() != -1 {
			return
		}
		if s.api != nil && s.api.Core() != nil {
			if manager := s.api.Core().ShopManager(); manager != nil {
				manager.Open(player, shopID, true)
			}
		}
	})
}

func (s *state) kandarinCandlePurchased(payload any) {
	player := payloadPlayer(payload)
	shopID, _ := payloadInt(payload, "ShopID")
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && itemID == kandarinCandleItemID &&
		shopID == s.kandarinResolveCandleShop() {
		s.kandarinFinishCredit(player, "buy-a-candle-from-the-chandler-in-catherby")
	}
}

func (s *state) kandarinHarryDialogue(payload any) {
	handled, _ := payloadBool(payload, "Handled")
	player := payloadPlayer(payload)
	if handled || player == nil || !kandarinDialoguePage(payload, "Harry") {
		return
	}
	action, _ := payloadString(payload, "Action")
	stepID, _ := payloadString(payload, "StepID")
	if action != "receive" || stepID != "2WT853" {
		return
	}
	inventory := player.Inventory()
	if inventory == nil {
		return
	}
	if !inventory.Contains(kandarinTinyNetID) {
		if inventory.GetAmount(coinsID) < 10 {
			player.SendMessage("You need 10 coins to buy a tiny net.")
			setPayloadField(payload, "Handled", true)
			setPayloadField(payload, "End", true)
			return
		}
		if inventory.IsFull() {
			player.SendMessage("You need a free inventory slot for the tiny net.")
			setPayloadField(payload, "Handled", true)
			setPayloadField(payload, "End", true)
			return
		}
		inventory.DeleteNumber(coinsID, 10)
		inventory.Adds(kandarinTinyNetID, 1)
	}
	setPayloadField(payload, "Handled", true)
}

// kandarinFishPet is the Aquarium (id 10091) "Fish-in": Wiki
// Fishbowl (pet), 10 Fishing, 1 xp, tiny net, bowl with seaweed.
func (s *state) kandarinFishPet(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || !kandarinActive(event.Player) ||
		event.ObjectID != kandarinAquariumObjectID {
		return false
	}
	player := event.Player
	inventory := player.Inventory()
	if inventory == nil {
		return false
	}
	if !inventory.Contains(kandarinTinyNetID) {
		player.SendMessage("You need a tiny net to catch a pet fish.")
		return true
	}
	if !inventory.Contains(kandarinFishbowlSeaweedID) {
		player.SendMessage("You need a fishbowl with water and seaweed in it.")
		return true
	}
	level := player.Skills().CurrentLevel(game.SkillFishing)
	if level < 10 {
		player.SendMessage("You need a Fishing level of at least 10 to catch a pet fish.")
		return true
	}
	// The type depends on Fishing level (spinefish needs 70);
	// exact low-level weights are not published, so
	// bluefish/greenfish split evenly until then.
	roll := rand.Float64()
	petID := kandarinPetFishIDs[0]
	switch {
	case level >= 70 && roll >= 0.8:
		petID = kandarinPetFishIDs[2]
	case level >= 70 && roll >= 0.4, level < 70 && roll >= 0.5:
		petID = kandarinPetFishIDs[1]
	}
	inventory.DeleteNumber(kandarinFishbowlSeaweedID, 1)
	inventory.Adds(petID, 1)
	player.Skills().AddExperiences(game.SkillFishing, 1)
	s.kandarinFinishCredit(player, "get-a-pet-fish-from-harry-in-catherby")
	return true
}

type kandarinFood struct {
	cost, item int
	receive    string
}

var kandarinForesterFood = map[string]kandarinFood{
	"vK7RXN": {20, kandarinStewItemID, "EKnotq"},
	"V1d7Na": {16, kandarinMeatPieItemID, "Y4aArb"},
	"jEvkgA": {2, kandarinBeerItemID, "4KV5Yt"},
}

func (s *state) kandarinForesterArms(payload any) {
	handled, _ := payloadBool(payload, "Handled")
	player := payloadPlayer(payload)
	if handled || player == nil ||
		!kandarinDialoguePage(payload, "Bartender (Forester's Arms)") {
		return
	}
	action, _ := payloadString(payload, "Action")
	stepID, _ := payloadString(payload, "StepID")
	var food kandarinFood
	found := false
	if action == "give" {
		food, found = kandarinForesterFood[stepID]
	} else {
		for _, entry := range kandarinForesterFood {
			if entry.receive == stepID {
				food, found = entry, true
			}
		}
	}
	if !found {
		return
	}
	inventory := player.Inventory()
	if inventory == nil {
		return
	}
	if action == "give" {
		coins := inventory.GetAmount(coinsID)
		if coins < food.cost {
			player.SendMessage("You don't have enough coins.")
			setPayloadField(payload, "Handled", true)
			setPayloadField(payload, "End", true)
			return
		}
		free := inventory.GetFreeSlots()
		if coins == food.cost {
			free++
		}
		if free < 1 {
			player.SendMessage("You need a free inventory slot.")
			setPayloadField(payload, "Handled", true)
			setPayloadField(payload, "End", true)
			return
		}
		inventory.DeleteNumber(coinsID, food.cost)
		setPayloadField(payload, "Handled", true)
	} else if action == "receive" {
		inventory.Adds(food.item, 1)
		if food.item == kandarinStewItemID {
			s.kandarinFinishCredit(player, "buy-a-stew-from-the-seers-pub")
		}
		setPayloadField(payload, "Handled", true)
	}
}

func (s *state) kandarinCooked(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if !kandarinActive(player) || player.PrivateArea() != nil ||
		!inside(player.Location(), kandarinCatherbyBox) {
		return
	}
	pending := kandarinState(player)
	if itemID == kandarinCookedBassID && pending.bass {
		pending.bass = false
		s.kandarinFinishCredit(player, "catch-and-cook-a-bass-in-catherby")
	} else if itemID == kandarinCookedSharkID &&
		player.Equipment().Get(game.HandsSlot).ID() == kandarinCookingGauntletsID &&
		pending.sharks > 0 {
		pending.sharks--
		pending.sharkCooks++
		if pending.sharkCooks >= kandarinSharksRequired {
			pending.sharks, pending.sharkCooks = 0, 0
			s.kandarinFinishCredit(player,
				"fish-and-cook-5-sharks-in-catherby-using-the-coo")
		} else {
			s.notifyTaskProgress(player, kandarinDiary,
				"fish-and-cook-5-sharks-in-catherby-using-the-coo")
		}
	}
}

func (s *state) kandarinChopped(payload any) {
	player := payloadPlayer(payload)
	logID, _ := payloadInt(payload, "LogID")
	if !kandarinActive(player) || logID != yewLogsID ||
		!inside(player.Location(), kandarinSeersVillageBox) {
		return
	}
	pending := kandarinState(player)
	if !pending.yewLogs {
		pending.yewLogs = true
		s.notifyTaskProgress(player, kandarinDiary,
			"create-a-yew-longbow-from-scratch-around-seers-v")
	}
}

func (s *state) kandarinFletched(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if !kandarinActive(player) || !inside(player.Location(), kandarinSeersVillageBox) {
		return
	}
	pending := kandarinState(player)
	if itemID == kandarinYewLongbowUID && pending.yewLogs {
		pending.yewUnstrung = true
		s.notifyTaskProgress(player, kandarinDiary,
			"create-a-yew-longbow-from-scratch-around-seers-v")
	} else if itemID == kandarinYewLongbowID && pending.yewUnstrung {
		pending.yewLogs, pending.yewUnstrung = false, false
		s.kandarinFinishCredit(player,
			"create-a-yew-longbow-from-scratch-around-seers-v")
	}
}

func (s *state) kandarinMixed(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if !kandarinActive(player) || player.PrivateArea() != nil {
		return
	}
	at := player.Location()
	// The stamina mix is Herblore's barbarian recipe; this
	// credits one made on the bank roof.
	if itemID == kandarinStaminaMix2ID && inside(at, kandarinSeersBankRoofBox) {
		s.kandarinFinishCredit(player,
			"mix-a-stamina-mix-on-top-of-the-seers-village-ba")
	}
	if !inside(at, kandarinSeersVillageBox) && !inside(at, kandarinCatherbyBox) {
		return
	}
	pending := kandarinState(player)
	if itemID == kandarinIritPotionUnfID {
		if !pending.iritUnf {
			pending.iritUnf = true
			s.notifyTaskProgress(player, kandarinDiary,
				"create-a-super-antipoison-potion-from-scratch-in")
		}
	} else if itemID == kandarinSuperantipoison3ID && pending.iritUnf {
		pending.iritUnf = false
		s.kandarinFinishCredit(player,
			"create-a-super-antipoison-potion-from-scratch-in")
	}
}

func (s *state) kandarinHemensterChest(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.ObjectID != kandarinHemensterChestObjectID ||
		!kandarinActive(event.Player) || event.Location != kandarinHemensterChestTile {
		return false
	}
	player := event.Player
	key := strings.ToLower(player.Username)
	now := time.Now()
	kandarinChestMu.Lock()
	relock, looted := kandarinChestLooted[key]
	if looted && !now.Before(relock) {
		delete(kandarinChestLooted, key)
		looted = false
	}
	kandarinChestMu.Unlock()
	if looted {
		player.SendMessage("The chest is empty.")
		return true
	}
	inventory := player.Inventory()
	if inventory == nil {
		return true
	}
	if player.Skills().CurrentLevel(game.SkillThieving) < 47 {
		player.SendMessage("You need a Thieving level of at least 47 to steal from this chest.")
		return true
	}
	if !inventory.Contains(kandarinLockpickID) {
		player.SendMessage("You need a lockpick to open this chest.")
		return true
	}
	rewards := []struct{ id, amount int }{{kandarinSteelArrowtipsID, 5}, {coinsID, 20}}
	slotsNeeded := 0
	for _, reward := range rewards {
		if !inventory.Contains(reward.id) {
			slotsNeeded++
		}
		if inventory.GetAddableAmount(game.NewItem(reward.id, reward.amount)) < reward.amount {
			player.SendMessage("You need room in your inventory for the loot.")
			return true
		}
	}
	if inventory.GetFreeSlots() < slotsNeeded {
		player.SendMessage("You need room in your inventory for the loot.")
		return true
	}
	for _, reward := range rewards {
		inventory.Adds(reward.id, reward.amount)
	}
	player.Skills().AddExperiences(game.SkillThieving, 150)
	kandarinChestMu.Lock()
	for other, until := range kandarinChestLooted {
		if !until.After(now) {
			delete(kandarinChestLooted, other)
		}
	}
	kandarinChestLooted[key] = now.Add(kandarinChestRelock)
	kandarinChestMu.Unlock()
	s.kandarinFinishCredit(player, "steal-from-the-chest-in-hemenster")
	return true
}

func (s *state) kandarinHouseRedecorated(payload any) {
	player := payloadPlayer(payload)
	style, _ := payloadString(payload, "Style")
	if !kandarinActive(player) || style != "Fancy stone" {
		return
	}
	at, ok := payloadLocation(payload, "Location")
	if !ok {
		if npc := npcField(payload, "NPC"); npc != nil {
			at, ok = npc.Location(), true
		}
	}
	if !ok || at.Z != kandarinSeersAgentTile.Z ||
		kandarinAbs(at.X-kandarinSeersAgentTile.X) > 4 || kandarinAbs(at.Y-kandarinSeersAgentTile.Y) > 4 {
		return
	}
	player.SetAttribute(kandarinAgentAttribute, style)
	s.kandarinFinishCredit(player,
		"have-the-seers-estate-agent-decorate-your-house")
}

func (s *state) kandarinBlackboard(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Handled ||
		event.ObjectID != kandarinBaBlackboardObjectID || !kandarinActive(event.Player) {
		return false
	}
	for _, role := range []string{"attacker", "collector", "defender", "healer"} {
		level := attributeInt(event.Player, "barbarian-assault:level-"+role)
		if level < 5 {
			event.Player.SendMessage(
				"You must reach level 5 in every Barbarian Assault role first.")
			return true
		}
	}
	s.kandarinFinishCredit(event.Player,
		"read-the-blackboard-at-barbarian-assault-after-r")
	return true
}

func (s *state) kandarinGraniteBodyBought(payload any) {
	player := payloadPlayer(payload)
	if !kandarinActive(player) {
		return
	}
	pending := kandarinState(player)
	if !pending.graniteBody {
		pending.graniteBody = true
		s.notifyTaskProgress(player, kandarinDiary,
			"purchase-and-equip-a-granite-body-from-barbarian")
	}
}

func (s *state) kandarinEquipmentChanged(payload any) {
	player := payloadPlayer(payload)
	if !kandarinActive(player) {
		return
	}
	pending := kandarinPeek(player)
	if player.Equipment().Get(game.BodySlot).ID() == kandarinGraniteBodyID &&
		pending != nil && pending.graniteBody {
		pending.graniteBody = false
		s.kandarinFinishCredit(player,
			"purchase-and-equip-a-granite-body-from-barbarian")
	}
}

func (s *state) kandarinBurned(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	bow, _ := payloadBool(payload, "Bow")
	if kandarinActive(player) && itemID == kandarinMapleLogsID && bow &&
		inside(player.Location(), kandarinSeersVillageBox) {
		s.kandarinFinishCredit(player,
			"burn-some-maple-logs-with-a-bow-in-seers-village")
	}
}

func (s *state) kandarinPyreBuilt(payload any) {
	player := payloadPlayer(payload)
	logsID, _ := payloadInt(payload, "LogsID")
	bonesID, _ := payloadInt(payload, "BonesID")
	if kandarinActive(player) && logsID == magicLogsID && bonesID == kandarinChewedBonesID {
		s.kandarinFinishCredit(player,
			"construct-a-pyre-ship-from-magic-logs-col-800000")
	}
}

// kandarinCourthouseEntered is the courthouse Area's postEnter
// (cache walls 38848, south doors 25825/25827).
func (s *state) kandarinCourthouseEntered(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if game.PrayerActive(&event.Player.Mobile, game.PrayerPiety) {
		s.kandarinFinishCredit(event.Player,
			"enter-the-seers-village-courthouse-with-piety-tu")
	}
}

// registerKandarin wires the Kandarin + Finish listeners.
func (s *state) registerKandarin(api *plugins.Api) {
	api.PersistAttribute(kandarinElementalsAttribute, 0)
	api.PersistAttribute(kandarinFlaxAttribute, 0)
	api.PersistAttribute(kandarinAgentAttribute, nil)
	api.OnCustomEvent("diary:task-completed", s.kandarinDiaryProgress)
	api.OnCustomEvent("fishing:success", s.kandarinFished)
	api.OnCustomEvent("world:picked", s.kandarinPicked)
	api.OnCustomEvent("farming:planted", s.kandarinPlanted)
	api.OnCustomEvent("farming:harvested", s.kandarinHarvested)
	api.OnCustomEvent("mining:success", s.kandarinMined)
	api.OnCustomEvent("smithing:success", s.kandarinSmithed)
	api.OnCustomEvent("crafting:made", s.kandarinCrafted)
	api.OnCustomEvent("barbarian-assault:wave-complete", s.kandarinBAWave)
	api.OnCustomEvent("agility:obstacle", s.kandarinObstacle)
	api.OnCustomEvent("fairy-rings:travelled", s.kandarinFairyRing)
	api.OnCustomEvent("spell:teleport-arrival", s.kandarinTeleported)
	api.OnNpcDeath(s.kandarinNpcDeath)
	api.OnObjectInteractionNamed("Church organ",
		map[string]plugins.ObjectInteractionHandler{"Play": s.kandarinPlayOrgan})
	api.OnNpcInteraction("Sherlock",
		map[string]plugins.NpcInteractionHandler{"Talk-to": s.kandarinTalkSherlock})
	api.OnCustomEvent("shop:purchase", s.kandarinCandlePurchased)
	api.OnCustomEvent("npc-dialogue:action", s.kandarinHarryDialogue)
	api.OnCustomEvent("npc-dialogue:action", s.kandarinForesterArms)
	api.OnCustomEvent("npc-dialogue:action", s.kandarinOpenCandleShop)
	api.OnCustomEvent("cooking:success", s.kandarinCooked)
	api.OnCustomEvent("woodcutting:success", s.kandarinChopped)
	api.OnCustomEvent("fletching:made", s.kandarinFletched)
	api.OnCustomEvent("herblore:made", s.kandarinMixed)
	api.OnCustomEvent("equipment:changed", s.kandarinEquipmentChanged)
	api.OnCustomEvent("construction:house-redecorated", s.kandarinHouseRedecorated)
	api.OnCustomEvent("barbarian-assault:granite-body-bought", s.kandarinGraniteBodyBought)
	api.OnCustomEvent("firemaking:success", s.kandarinBurned)
	api.OnCustomEvent("barbarian-pyre:built", s.kandarinPyreBuilt)
	api.OnZoneEnter(zoneOf(kandarinSeersCourthouseBox), s.kandarinCourthouseEntered)
	api.OnObjectInteractionNamed("Aquarium",
		map[string]plugins.ObjectInteractionHandler{"Fish-in": s.kandarinFishPet})
	api.OnObjectInteractionNamed("Chest", map[string]plugins.ObjectInteractionHandler{
		"Open": s.kandarinHemensterChest, "Search for traps": s.kandarinHemensterChest,
	})
	api.OnObjectInteractionNamed("Blackboard",
		map[string]plugins.ObjectInteractionHandler{"Read": s.kandarinBlackboard})
}

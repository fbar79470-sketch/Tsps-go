package achievementdiaries

import (
	"math"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Kourend & Kebos task wiring (KourendKebosDiary +
// KourendDiaryActivitiesFinish + KourendDiarySkillsFinish +
// KourendDiaryTravelFinish .AchievementDiaries.js; diary key
// "kourend" in the catalogue, 43 tasks). Fail-closed as in TS:
// the Arceuus Library, Piscarilius crane, Captain Ginea and
// Captain Khaled listeners are wired but nothing produces their
// events yet, as are the Veos ferry route (ferries:arrived only
// carries musa-point-port-sarim in Go), Tyss's spellbook switch,
// Kharedst's memoirs and the CIR fairy ring (no
// fairy-rings:travelled producer). The Hosidius house entry
// reads poh:entered's location as TS's portal index 8; Go's
// payload carries the entry tile (guest entry only), so that
// task stays fail-closed until the payload exports the portal.
// Already credited elsewhere in Go: Kourend Castle altar
// (Prayer), Shayzien agility lap (Agility), Woodcutting Guild
// entry + redwood logs (Woodcutting guild), Logavano at the
// Tithe Farm (Farming). No TS listener here and no Go producer:
// Sandcrab, Wintertodt, Chambers of Xeric raid.
const (
	kourendDiary = "kourend"

	kourendAnglerAttribute    = "kourend-kebos:anglerfish-caught"
	kourendCelastrusAttribute = "kourend:celastrus-harvested"
	kourendMemoirsAttribute   = "kourend-travel-finish:memoirs-cities"

	lovakiteOreID        = 13356
	rawAnglerfishID      = 13439
	anglerfishID         = 13441
	chinchompaNPCID      = 2910
	adamantiteBarID      = 2361
	bloodRuneID          = 565
	bluegillID           = 22826
	volcanicSulphurID    = 13571
	apeAtollTeleportID   = 19631
	celastrusBarkID      = 22935
	battlestaffID        = 1391
	hosidiusHousePortal  = 8
	bloodAltarObjectID   = 27978
	forsakenTowerFurnace = 56366
	denseEssenceBoulder  = 27990
	brokenFishingCrane   = 27555
	captainGineaNPCID    = 6895
)

var strengthPotionIDs = map[int]bool{113: true, 115: true, 117: true, 119: true}

// Sam, Professor Gracklebone and Villia: the Arceuus Library
// customers.
var libraryCustomerIDs = map[int]bool{7049: true, 7048: true, 7047: true}

var kourendMemoirsCities = []string{
	"hosidius", "piscarilius", "shayzien", "lovakengj", "arceuus",
}

// Kourend bounds (the four upstream modules), plane 0.
var (
	mountKaruulmMine     = area{1265, 1295, 3800, 3825, 0}
	hosidiusStalls       = area{1755, 1810, 3585, 3620, 0}
	riverMolch           = area{1180, 1300, 3660, 3780, 0}
	kourendWoodland      = area{1450, 1520, 3480, 3530, 0}
	mahoganyNorthOfGuild = area{1225, 1250, 3758, 3785, 0}
	shayzienCrypts       = area{1460, 1605, 9890, 10000, 0}
	lizardmanTemple      = area{1280, 1345, 10080, 10110, 0}
	karuulmSlayerDungeon = area{1230, 1350, 10120, 10290, 0}
	quidamortemTrolls    = area{1200, 1260, 3470, 3530, 0}
	greatKourend         = area{1100, 1900, 3300, 4200, 0}
	molchIsland          = area{1350, 1400, 3600, 3650, 0}
	farmingGuildPlanting = area{1216, 1279, 3712, 3775, 0}
	farmingGuildZone     = area{1237, 1269, 3723, 3746, 0}
	lovakengjPub         = game.Location{X: 1570, Y: 3760, Z: 0}
	lovakengjPubRadius   = 8.0
)

// kourendEligible is the modules' eligible/active check.
func kourendEligible(player *game.Player, allowPrivate bool) bool {
	return player != nil && player.IsRegistered() && hitpoints(player) > 0 &&
		!player.IsDying() && (allowPrivate || player.PrivateArea() == nil)
}

// kourendComplete is the modules' complete(): eligible, then
// the diary:task emit (answered by this package).
func (s *state) kourendComplete(player *game.Player, task string, allowPrivate bool) {
	if !kourendEligible(player, allowPrivate) {
		return
	}
	s.completeDiaryTask(player, kourendDiary, task)
}

func kourendNear(at, centre game.Location, radius float64) bool {
	return at.Z == centre.Z &&
		math.Hypot(float64(at.X-centre.X), float64(at.Y-centre.Y)) <= radius
}

// KourendKebosDiary.

func (s *state) kourendMined(payload any) {
	player := payloadPlayer(payload)
	if !kourendEligible(player, false) {
		return
	}
	itemID, _ := payloadInt(payload, "ItemID")
	at, ok := payloadLocation(payload, "Location")
	if itemID == ironOreID && ok && inside(at, mountKaruulmMine) {
		s.kourendComplete(player, "mine-some-iron-at-the-mount-karuulm-mine", false)
	}
	if itemID == lovakiteOreID {
		s.kourendComplete(player, "mine-some-lovakite", false)
	}
	if itemID == volcanicSulphurID {
		s.kourendComplete(player, "mine-some-volcanic-sulphur", false)
	}
}

func (s *state) kourendThieved(payload any) {
	player := payloadPlayer(payload)
	method, _ := payloadString(payload, "Method")
	stall, _ := payloadString(payload, "Stall")
	at, ok := payloadLocation(payload, "Location")
	if player == nil || method != "stall" || stall != "Fruit Stall" ||
		!ok || !inside(at, hosidiusStalls) {
		return
	}
	s.kourendComplete(player, "steal-from-a-hosidius-food-stall", false)
}

func (s *state) kourendShopOpened(payload any) {
	player := payloadPlayer(payload)
	shopName, _ := payloadString(payload, "ShopName")
	if player != nil && shopName == "Warrens General Store" {
		s.kourendComplete(player, "browse-the-warrens-general-store", false)
	}
}

func (s *state) kourendHerbloreMade(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && strengthPotionIDs[itemID] &&
		kourendNear(player.Location(), lovakengjPub, lovakengjPubRadius) {
		s.kourendComplete(player, "create-a-strength-potion-in-the-lovakengj-pub", false)
	}
}

func (s *state) kourendFished(payload any) {
	player := payloadPlayer(payload)
	if !kourendEligible(player, false) {
		return
	}
	itemID, _ := payloadInt(payload, "ItemID")
	if itemID == rawTroutID && inside(player.Location(), riverMolch) {
		s.kourendComplete(player, "fish-a-trout-from-the-river-molch", false)
	}
	if itemID == rawAnglerfishID && !attributeBool(player, kourendAnglerAttribute) {
		player.SetAttribute(kourendAnglerAttribute, true)
		s.notifyTaskProgress(player, kourendDiary,
			"catch-an-anglerfish-and-cook-it-whilst-in-great")
	}
	// ActivitiesFinish: bluegill on Molch Island.
	if itemID == bluegillID && inside(player.Location(), molchIsland) {
		s.kourendComplete(player, "catch-a-bluegill-on-molch-island", false)
	}
}

func (s *state) kourendCooked(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player == nil || itemID != anglerfishID ||
		!inside(player.Location(), greatKourend) ||
		!attributeBool(player, kourendAnglerAttribute) {
		return
	}
	player.SetAttribute(kourendAnglerAttribute, false)
	s.kourendComplete(player, "catch-an-anglerfish-and-cook-it-whilst-in-great", false)
}

func (s *state) kourendHunter(payload any) {
	player := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "NpcId")
	if player != nil && npcID == chinchompaNPCID &&
		inside(player.Location(), kourendWoodland) {
		s.kourendComplete(player, "catch-a-chinchompa-in-the-kourend-woodland", false)
	}
}

func (s *state) kourendChopped(payload any) {
	player := payloadPlayer(payload)
	logID, _ := payloadInt(payload, "LogID")
	if player != nil && logID == mahoganyLogsID &&
		inside(player.Location(), mahoganyNorthOfGuild) {
		s.kourendComplete(player, "chop-some-mahogany-logs-north-of-the-farming-gui", false)
	}
}

func (s *state) kourendFairyRing(payload any) {
	player := payloadPlayer(payload)
	code, _ := payloadString(payload, "Code")
	if player != nil && code == "CIR" {
		s.kourendComplete(player, "travel-to-the-fairy-ring-south-of-mount-karuulm", false)
	}
}

func (s *state) kourendHouseEntered(payload any) {
	player := payloadPlayer(payload)
	// TS's location is the house-portal index (8 = Hosidius);
	// Go's poh:entered carries the entry tile instead, which
	// payloadInt cannot read, so this stays fail-closed.
	location, ok := payloadInt(payload, "Location")
	if player != nil && ok && location == hosidiusHousePortal {
		s.kourendComplete(player, "enter-your-player-owned-house-from-hosidius", true)
	}
}

func (s *state) kourendObstacle(payload any) {
	player := payloadPlayer(payload)
	objectID, _ := payloadInt(payload, "ObjectID")
	if player != nil && objectID == denseEssenceBoulder {
		s.kourendComplete(player, "use-the-boulder-leap-in-the-arceuus-essence-mine", false)
	}
}

func (s *state) kourendSmelted(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	furnaceID, _ := payloadInt(payload, "FurnaceID")
	if player != nil && itemID == adamantiteBarID && furnaceID == forsakenTowerFurnace {
		s.kourendComplete(player, "smelt-an-adamantite-bar-in-the-forsaken-tower", false)
	}
}

func (s *state) kourendRunecrafted(payload any) {
	player := payloadPlayer(payload)
	runeID, _ := payloadInt(payload, "RuneID")
	altarID, _ := payloadInt(payload, "AltarID")
	if player != nil && runeID == bloodRuneID && altarID == bloodAltarObjectID {
		s.kourendComplete(player, "craft-one-or-more-blood-runes-from-dark-essence", false)
	}
}

func (s *state) kourendMonsterExamined(payload any) {
	player := payloadPlayer(payload)
	npc := npcField(payload, "NPC")
	if player != nil && npc != nil && npcDefinitionName(npc) == "Mountain troll" &&
		inside(npc.Location(), quidamortemTrolls) {
		s.kourendComplete(player, "cast-monster-examine-on-a-troll-south-of-mount-q", false)
	}
}

func (s *state) kourendNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil {
		return
	}
	killer, npc := event.Killer, event.NPC
	if killer == nil || npc == nil {
		return
	}
	name := npcDefinitionName(npc)
	ownBoss := (name == "Skotizo" || name == "Alchemical Hydra") &&
		npc.PrivateArea() == killer.PrivateArea()
	if !kourendEligible(killer, ownBoss) {
		return
	}
	at := npc.Location()
	switch {
	case name == "Lizardman":
		s.kourendComplete(killer, "kill-a-lizardman", false)
	case name == "Lizardman shaman" && inside(at, lizardmanTemple):
		s.kourendComplete(killer, "kill-a-lizardman-shaman-in-the-lizardman-temple", false)
	case name == "Zombie" && inside(at, shayzienCrypts):
		s.kourendComplete(killer, "kill-a-zombie-in-the-shayzien-crypts", false)
	case name == "Wyrm" && inside(at, karuulmSlayerDungeon):
		s.kourendComplete(killer, "kill-a-wyrm-in-the-karuulm-slayer-dungeon", false)
	case (name == "Hydra" && inside(at, karuulmSlayerDungeon)) || name == "Alchemical Hydra":
		s.kourendComplete(killer, "kill-a-hydra-in-the-karuulm-slayer-dungeon", ownBoss)
	case name == "Skotizo":
		s.kourendComplete(killer, "defeat-skotizo-in-the-catacombs-of-kourend", ownBoss)
	}
}

// KourendDiaryActivitiesFinish (bluegill rides kourendFished).

func (s *state) kourendCraneRepaired(payload any) {
	player := payloadPlayer(payload)
	objectID, _ := payloadInt(payload, "ObjectID")
	if player != nil && objectID == brokenFishingCrane {
		s.kourendComplete(player, "repair-a-piscarilius-crane", false)
	}
}

func (s *state) kourendIntelligenceDelivered(payload any) {
	player := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "NpcId")
	count, ok := payloadInt(payload, "Count")
	if player != nil && npcID == captainGineaNPCID && ok && count > 0 {
		s.kourendComplete(player, "deliver-some-intelligence-to-captain-ginea", false)
	}
}

func (s *state) kourendArtefactDelivered(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.kourendComplete(player, "deliver-an-artefact-to-captain-khaled", false)
	}
}

func (s *state) kourendBookHandedIn(payload any) {
	player := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "NpcId")
	// Phase 212: the Arceuus Library producer sends the
	// customer name, not the NPC id (its own customer-id
	// is a 1/2/3 index); accept either shape.
	customer, _ := payloadString(payload, "Customer")
	if player != nil && (libraryCustomerIDs[npcID] ||
		libraryCustomerNames212[customer]) {
		s.kourendComplete(player, "hand-in-a-book-at-the-arceuus-library", false)
	}
}

// libraryCustomerNames212 are the Arceuus Library
// customers by name, beside libraryCustomerIDs.
var libraryCustomerNames212 = map[string]bool{
	"Sam": true, "Professor Gracklebone": true, "Villia": true,
}

// KourendDiarySkillsFinish (sulphur rides kourendMined).

func (s *state) kourendSaltpetreDug(payload any) {
	player := payloadPlayer(payload)
	amount, ok := payloadInt(payload, "Amount")
	if player != nil && ok && amount > 0 {
		s.kourendComplete(player, "dig-up-some-saltpetre", false)
	}
}

func (s *state) kourendTabletMade(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && itemID == apeAtollTeleportID {
		s.kourendComplete(player, "create-an-ape-atoll-teleport-tablet", false)
	}
}

func (s *state) kourendHarvested(payload any) {
	player := payloadPlayer(payload)
	crop, _ := payloadString(payload, "Crop")
	itemID, _ := payloadInt(payload, "ItemID")
	amount, _ := payloadInt(payload, "Amount")
	patch, ok := payloadField(payload, "Patch")
	if !kourendEligible(player, false) || crop != "CELASTRUS" ||
		itemID != celastrusBarkID || amount <= 0 || !ok || patch == nil {
		return
	}
	x, xOK := payloadInt(patch, "X")
	y, yOK := payloadInt(patch, "Y")
	z, _ := payloadInt(patch, "Z")
	if xOK && yOK && inside(game.Location{X: x, Y: y, Z: z}, farmingGuildPlanting) {
		player.SetAttribute(kourendCelastrusAttribute, true)
	}
}

func (s *state) kourendFletched(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && itemID == battlestaffID &&
		attributeBool(player, kourendCelastrusAttribute) &&
		inside(player.Location(), farmingGuildPlanting) {
		s.kourendComplete(player, "create-your-own-battlestaff-from-scratch-within", false)
	}
}

// KourendDiaryTravelFinish.

func (s *state) kourendFerriedArrived(payload any) {
	player := payloadPlayer(payload)
	route, _ := payloadString(payload, "Route")
	if player != nil && route == "kourend-landsend" {
		s.kourendComplete(player, "take-a-boat-to-land-s-end", false)
	}
}

func (s *state) kourendSpellbookSwitched(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.kourendComplete(player, "switch-to-the-necromancy-spellbook-at-tyss", false)
	}
}

func (s *state) kourendFarmingGuildEntered(event *plugins.ZoneEvent) {
	if event != nil && event.Player != nil {
		s.kourendComplete(event.Player, "enter-the-farming-guild", false)
	}
}

func (s *state) kourendMemoirsTeleported(payload any) {
	player := payloadPlayer(payload)
	city, _ := payloadString(payload, "City")
	if !kourendEligible(player, false) {
		return
	}
	known := false
	for _, name := range kourendMemoirsCities {
		if city == name {
			known = true
		}
	}
	if !known {
		return
	}
	seen := stringList(player.GetAttribute(kourendMemoirsAttribute))
	for _, name := range seen {
		if name == city {
			return
		}
	}
	seen = append(seen, city)
	player.SetAttribute(kourendMemoirsAttribute, seen)
	if len(seen) >= len(kourendMemoirsCities) {
		s.kourendComplete(player, "use-kharedst-s-memoirs-to-teleport-to-all-five-c", false)
	} else {
		s.notifyTaskProgress(player, kourendDiary,
			"use-kharedst-s-memoirs-to-teleport-to-all-five-c")
	}
}

func (s *state) kourendXericsTalisman(payload any) {
	player := payloadPlayer(payload)
	destination, _ := payloadString(payload, "Destination")
	if player != nil && destination == "heart" {
		s.kourendComplete(player, "teleport-to-xeric-s-heart-using-xeric-s-talisman", false)
	}
}

// registerKourend wires the Kourend & Kebos + ActivitiesFinish +
// SkillsFinish + TravelFinish listeners.
func (s *state) registerKourend(api *plugins.Api) {
	api.PersistAttribute(kourendAnglerAttribute, false)
	api.PersistAttribute(kourendCelastrusAttribute, false)
	api.PersistAttribute(kourendMemoirsAttribute, []string{})
	api.OnCustomEvent("mining:success", s.kourendMined)
	api.OnCustomEvent("thieving:success", s.kourendThieved)
	api.OnCustomEvent("shop:opened", s.kourendShopOpened)
	api.OnCustomEvent("herblore:made", s.kourendHerbloreMade)
	api.OnCustomEvent("fishing:success", s.kourendFished)
	api.OnCustomEvent("cooking:success", s.kourendCooked)
	api.OnCustomEvent("hunter:success", s.kourendHunter)
	api.OnCustomEvent("woodcutting:success", s.kourendChopped)
	api.OnCustomEvent("fairy-rings:travelled", s.kourendFairyRing)
	api.OnCustomEvent("poh:entered", s.kourendHouseEntered)
	api.OnCustomEvent("agility:obstacle", s.kourendObstacle)
	api.OnCustomEvent("smelting:success", s.kourendSmelted)
	api.OnCustomEvent("runecrafting:success", s.kourendRunecrafted)
	api.OnCustomEvent("magic:monster-examine", s.kourendMonsterExamined)
	api.OnCustomEvent("piscarilius-crane:repaired", s.kourendCraneRepaired)
	api.OnCustomEvent("intelligence-gathering:delivered", s.kourendIntelligenceDelivered)
	api.OnCustomEvent("stealing-artefacts:handed-in", s.kourendArtefactDelivered)
	api.OnCustomEvent("arceuus-library:book-handed-in", s.kourendBookHandedIn)
	api.OnCustomEvent("farming:harvested", s.kourendHarvested)
	api.OnCustomEvent("mining:saltpetre", s.kourendSaltpetreDug)
	api.OnCustomEvent("construction:tablet-made", s.kourendTabletMade)
	api.OnCustomEvent("fletching:made", s.kourendFletched)
	api.OnCustomEvent("ferries:arrived", s.kourendFerriedArrived)
	api.OnCustomEvent("tyss:spellbook-switched", s.kourendSpellbookSwitched)
	api.OnCustomEvent("kharedst:teleported", s.kourendMemoirsTeleported)
	api.OnCustomEvent("xerics-talisman:teleported", s.kourendXericsTalisman)
	api.OnZoneEnter(zoneOf(farmingGuildZone), s.kourendFarmingGuildEntered)
	api.OnNpcDeath(s.kourendNpcDeath)
}

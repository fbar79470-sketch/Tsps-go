package achievementdiaries

import (
	"encoding/json"
	"math"
	"math/rand/v2"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Ardougne task wiring (the 29 Ardougne*.AchievementDiaries.js
// modules, 1,850 lines): 29 of the diary's 42 catalogue tasks.
// Already credited elsewhere in Go: Cromperty (Runecrafting),
// cake stall (Actions, lumbridge.go), East Ardougne altar
// (Prayer), Legends' Guild totem (Jewellery), monkey cage
// (Monkey Madness), Yanille POH portal (Construction) and the
// rooftop lap (Agility). No Ardougne-module listener and no Go
// producer: silk trader, Fishing Trawler trip, Tindel Marchant,
// Ardougne lever, Probita and swordchick.
//
// Fail-closed as in TS: the balloon, Fishing Trawler catch,
// Nightmare Zone imbue and sand-pit listeners are wired but
// nothing produces their events yet; the fairy-ring landings
// read teleport:landed's source/code, which Go's payload does
// not carry (no fairy-ring system); Ice Barrage needs a Castle
// Wars area, which Go does not register; Bert, death runes,
// Watchtower and the Iban upgrade sit behind quests Go has not
// ported (Hand in the Sand, Mourning's End Part II, Watchtower,
// Underground Pass), so their quest gates never answer true —
// the Iban task still completes by equipping an upgraded staff,
// as upstream allows.
//
// Go payload adaptations (named, not silent): smithing reads
// StationObjectID/BarID where TS reads objectId/inputs; the
// crossbow string reads the player's tile beside the Witchaven
// wheel where TS reads the station and inputs (Go's
// crafting:spun carries neither; a crossbow string can only be
// spun from sinew/roots); the salve equip check also reads the
// worn amulet, since Go's equipment:changed carries no change
// detail; the Magic Guild credit checks Magic 66 itself,
// since Go has no movement-guard seam to block the doorway.
const (
	ardougneDiary = "ardougne"

	ardougneBertIntroAttribute    = "ardougne-bert-sand:intro-seen"
	ardougneBertDeliveryAttribute = "ardougne-bert-sand:last-delivery"
	ardougneBertQuestStage        = "quest.hand_in_the_sand.stage"

	ardougneAleckShopID     = 1007
	ardougneBertNPCID       = 5815
	ardougneBert2NPCID      = 5819
	ardougneDarkMageNPCID   = 7752
	ardougneDarkMage2NPCID  = 7753
	ardougneMasterFarmerID  = 5730
	ardougneRedSalamanderID = 2904

	ardougneBucketOfSandID   = 1783
	ardougneCoinsID          = 995
	ardougneAdamantiteOreID  = 449
	ardougneUncutSapphireID  = 1623
	ardougneDeathRuneID      = 560
	ardougneRawMantaID       = 389
	ardougneCookedMantaID    = 391
	ardougneYewStockID       = 9452
	ardougneRuniteLimbsID    = 9431
	ardougneRuniteBarID      = 2363
	ardougneCrossbowStringID = 9438
	ardougneRuniteCrossbowU  = 9465
	ardougneRuneCrossbowID   = 9185
	ardougneIbansStaffID     = 1409
	ardougneIbansStaffBroken = 1410
	ardougneIbansStaffUID    = 12658
	ardougneIbansStaffOID    = 33330
	ardougneIbansStaffUOID   = 33332
	ardougneSalveID          = 4081
	ardougneSalveIID         = 12017
	ardougneSalveEID         = 10588
	ardougneSalveEIID        = 12018
	ardougneDragonSqID       = 1187
	ardougneLockpickID       = 1523
	ardougneCaveNightshadeID = 2398

	ardougneSandpitObjectID   = 10814
	ardougneDeathAltarID      = 34770
	ardougneCastleChestID     = 11739
	ardougneAnvilObjectID     = 2097
	ardougneSpinningWheelID   = 8748
	ardougneYanilleDoorID     = 11728
	ardougneMagicGuildDoorID  = 1732
	ardougneMagicGuildDoor2ID = 1733
)

var (
	ardougneYewLogIDs    = map[int]bool{1515: true, 1516: true, 13983: true}
	ardougneStringMatIDs = map[int]bool{
		9436: true, 6043: true, 6045: true, 6047: true, 6049: true,
	}
	ardougnePlatformFishIDs = map[int]bool{
		317: true, 321: true, 327: true, 345: true,
	}
	ardougnePlatformSpots = [][2]int{
		{2789, 3273}, {2790, 3273}, {2794, 3283}, {2795, 3279},
	}
	ardougneNightshadeSpawns = [][2]int{{2528, 9415}, {2530, 9462}}
	ardougneCastleChestTiles = map[game.Location]bool{
		{X: 2588, Y: 3291, Z: 1}: true,
		{X: 2588, Y: 3302, Z: 1}: true,
	}
	ardougneMithrilAnvils = map[[2]int]bool{
		{2650, 3164}: true, {2652, 3164}: true, {2652, 3166}: true,
		{2613, 3078}: true, {2613, 3081}: true, {2616, 3081}: true,
		{2499, 3332}: true, {2501, 3330}: true,
	}
	ardougneWestAnvils = map[[2]int]bool{
		{2499, 3332}: true, {2501, 3330}: true,
	}
	ardougneRuniteAnvils = map[[2]int]bool{
		{2613, 3078}: true, {2613, 3081}: true, {2616, 3081}: true,
	}
	ardougneGrappleObjectIDs = map[int]bool{
		17047: true, 17049: true, 17050: true,
	}
	// Ardougne bounds, plane 0.
	ardougnePortKhazard = area{2632, 2687, 3156, 3170, 0}
	ardougneYanille     = area{2528, 2610, 3060, 3155, 0}
	ardougneWitchaven   = area{2690, 2760, 3230, 3310, 0}
	ardougneUnicornPen  = area{2626, 2640, 3258, 3275, 0}
)

// ardougneActive is the modules' isActivePlayer: registered,
// alive, not dying (no private-area term).
func ardougneActive(player *game.Player) bool {
	return player != nil && player.IsRegistered() &&
		hitpoints(player) > 0 && !player.IsDying()
}

// ardougneQuest asks quest:is-complete / quest:is-started the
// Falador way (map payload; unanswered reads false).
func (s *state) ardougneQuest(player *game.Player, key string, started bool) bool {
	field, event := "complete", "quest:is-complete"
	if started {
		field, event = "started", "quest:is-started"
	}
	request := map[string]any{"player": player, "key": key, field: nil}
	s.emit(event, request)
	answer, _ := request[field].(bool)
	return answer
}

// ardougnePayloadLocation reads a Location field, falling back
// to the player's tile when the payload carries none.
func ardougnePayloadLocation(payload any, player *game.Player) (game.Location, bool) {
	if at, ok := payloadLocation(payload, "Location"); ok {
		return at, true
	}
	if player != nil {
		return player.Location(), true
	}
	return game.Location{}, false
}

// ardougneHasInput reads an inputs array ({itemId, amount}
// entries, struct or map) for one item.
func ardougneHasInput(payload any, itemIDs map[int]bool) bool {
	value, ok := payloadField(payload, "Inputs")
	if !ok || value == nil {
		return false
	}
	entries, ok := ardougneSlice(value)
	if !ok {
		return false
	}
	for _, entry := range entries {
		itemID, _ := payloadInt(entry, "ItemID")
		amount, _ := payloadInt(entry, "Amount")
		if itemIDs[itemID] && amount > 0 {
			return true
		}
	}
	return false
}

func ardougneSlice(value any) ([]any, bool) {
	switch v := value.(type) {
	case []any:
		return v, true
	case []map[string]any:
		out := make([]any, len(v))
		for i, entry := range v {
			out[i] = entry
		}
		return out, true
	}
	// Struct slices (fletching's []PlanInput) by reflection-free
	// type switch on the shapes Go producers actually send is
	// not possible without importing them; payloadField already
	// handed us the value, so walk it generically.
	return ardougneReflectSlice(value)
}

// ardougnePatchMatches reads a farming patch payload field.
func ardougnePatchMatches(payload any, id int, kind string, x, y, z int) bool {
	patch, ok := payloadField(payload, "Patch")
	if !ok || patch == nil {
		return false
	}
	patchID, _ := payloadInt(patch, "ID")
	patchType, _ := payloadString(patch, "Type")
	px, _ := payloadInt(patch, "X")
	py, _ := payloadInt(patch, "Y")
	pz, _ := payloadInt(patch, "Z")
	return patchID == id && patchType == kind && px == x && py == y && pz == z
}

func ardougneNear(at game.Location, x, y, radius int) bool {
	return math.Abs(float64(at.X-x)) <= float64(radius) &&
		math.Abs(float64(at.Y-y)) <= float64(radius)
}

// --- Aleck's Hunter Emporium ---

func (s *state) ardougneShopOpened(payload any) {
	player := payloadPlayer(payload)
	shopID, _ := payloadInt(payload, "ShopID")
	if player == nil || shopID != ardougneAleckShopID || !eligible(player) {
		return
	}
	at := player.Location()
	if at.Z == 0 && ardougneNear(at, 2568, 3082, 8) {
		s.completeDiaryTask(player, ardougneDiary,
			"view-aleck-s-hunter-emporium-in-yanille")
	}
}

// --- Balloon to Castle Wars ---

func (s *state) ardougneBalloonArrived(payload any) {
	player := payloadPlayer(payload)
	station, _ := payloadString(payload, "Station")
	opensRoute, _ := payloadBool(payload, "OpensRoute")
	logout, _ := payloadBool(payload, "Logout")
	if player == nil || station != "castle" || opensRoute {
		return
	}
	origin, ok := payloadField(payload, "Origin")
	if !ok || origin == nil {
		return
	}
	originStation, _ := payloadString(origin, "Station")
	originPublic, _ := payloadBool(origin, "IsPublic")
	switch originStation {
	case "entrana", "taverley", "craft", "varrock", "gnome":
	default:
		return
	}
	if !originPublic || originStation == station {
		return
	}
	if !player.IsRegistered() && !logout {
		return
	}
	if hitpoints(player) <= 0 || player.IsDying() {
		return
	}
	if player.Location() == (game.Location{X: 2459, Y: 3110, Z: 0}) {
		s.completeDiaryTask(player, ardougneDiary,
			"travel-to-castlewars-by-hot-air-balloon")
	}
}

// --- Death runes ---

func (s *state) ardougneRunecrafted(payload any) {
	player := payloadPlayer(payload)
	source, _ := payloadString(payload, "Source")
	altarID, _ := payloadInt(payload, "AltarID")
	runeID, _ := payloadInt(payload, "RuneID")
	rolls, rollsOK := payloadInt(payload, "Rolls")
	if !ardougneActive(player) || source != "altar" ||
		altarID != ardougneDeathAltarID || runeID != ardougneDeathRuneID ||
		!rollsOK || rolls <= 0 {
		return
	}
	if s.ardougneQuest(player, "mournings_end_part_ii", false) {
		s.completeDiaryTask(player, ardougneDiary,
			"craft-some-death-runes-from-essence")
	}
}

// --- Fishing Platform ---

func (s *state) ardougneFished(payload any) {
	player := payloadPlayer(payload)
	skill, _ := payloadInt(payload, "Skill")
	itemID, _ := payloadInt(payload, "ItemID")
	source, _ := payloadString(payload, "Source")
	if player == nil || skill != game.SkillFishing ||
		!ardougnePlatformFishIDs[itemID] || source == "fishing-trawler" ||
		!eligible(player) {
		return
	}
	at := player.Location()
	if at.Z != 0 {
		return
	}
	nearSpot := false
	for _, spot := range ardougnePlatformSpots {
		if ardougneNear(at, spot[0], spot[1], 2) {
			nearSpot = true
			break
		}
	}
	if nearSpot && s.ardougneQuest(player, "sea_slug", true) {
		s.completeDiaryTask(player, ardougneDiary,
			"catch-any-fish-on-the-fishing-platform")
	}
}

// --- Pickpocketing: Hero + Master Farmer ---

func (s *state) ardougneThieved(payload any) {
	player := payloadPlayer(payload)
	kind, _ := payloadString(payload, "Kind")
	succeeded, _ := payloadBool(payload, "Succeeded")
	npc := npcField(payload, "NPC")
	if kind != "pickpocket" || !succeeded || player == nil || npc == nil ||
		!eligible(player) || !npc.IsRegistered() ||
		npcHitpoints(npc) <= 0 || npc.PrivateArea() != nil {
		return
	}
	if npcDefinitionName(npc) == "Hero" {
		s.completeDiaryTask(player, ardougneDiary, "pickpocket-a-hero")
	}
	if npc.ContentID() == ardougneMasterFarmerID {
		at := npc.Location()
		if at.Z == 0 && ardougneNear(at, 2636, 3364, 3) {
			s.completeDiaryTask(player, ardougneDiary,
				"pickpocket-the-master-farmer-north-of-ardougne")
		}
	}
}

// --- Nightshade ---

func (s *state) ardougneGroundTaken(payload any) {
	player := payloadPlayer(payload)
	source, _ := payloadString(payload, "Source")
	itemID, _ := payloadInt(payload, "ItemID")
	amount, _ := payloadInt(payload, "Amount")
	if player == nil || !eligible(player) ||
		(source != "pickup" && source != "telegrab") ||
		itemID != ardougneCaveNightshadeID || amount <= 0 {
		return
	}
	value, ok := payloadField(payload, "GroundItem")
	if !ok || value == nil {
		return
	}
	ground, ok := value.(*game.ItemOnGround)
	if !ok || ground == nil || !ground.StaticSpawn ||
		ground.ItemID != ardougneCaveNightshadeID ||
		ground.Position.Z != 0 {
		return
	}
	for _, spawn := range ardougneNightshadeSpawns {
		if ground.Position.X == spawn[0] && ground.Position.Y == spawn[1] {
			s.completeDiaryTask(player, ardougneDiary,
				"collect-some-nightshade-from-the-skavid-caves")
			return
		}
	}
}

// --- Farming: palm health, poison ivy, strawberries, torstol ---

func (s *state) ardougneHealthChecked(payload any) {
	player := payloadPlayer(payload)
	crop, _ := payloadString(payload, "Crop")
	kind, _ := payloadString(payload, "Type")
	if player == nil || crop != "PALM" || kind != "FRUIT_TREE" ||
		!eligible(player) ||
		!ardougnePatchMatches(payload, 7963, "FRUIT_TREE", 2489, 3179, 0) {
		return
	}
	s.completeDiaryTask(player, ardougneDiary,
		"check-the-health-of-a-palm-tree-near-tree-gnome")
}

func (s *state) ardougneHarvested(payload any) {
	player := payloadPlayer(payload)
	crop, _ := payloadString(payload, "Crop")
	if player == nil || !eligible(player) {
		return
	}
	switch crop {
	case "POISON_IVY":
		if ardougnePatchMatches(payload, 7580, "BUSH", 2617, 3225, 0) {
			s.completeDiaryTask(player, ardougneDiary,
				"pick-some-poison-ivy-berries-from-the-patch-sout")
		}
	case "STRAWBERRY":
		patch, ok := payloadField(payload, "Patch")
		if !ok || patch == nil {
			return
		}
		patchID, _ := payloadInt(patch, "ID")
		patchType, _ := payloadString(patch, "Type")
		x, _ := payloadInt(patch, "X")
		y, _ := payloadInt(patch, "Y")
		z, _ := payloadInt(patch, "Z")
		if patchType == "ALLOTMENT" && (patchID == 8554 || patchID == 8555) &&
			x >= 2662 && x <= 2671 && y >= 3370 && y <= 3379 && z == 0 {
			s.completeDiaryTask(player, ardougneDiary,
				"harvest-some-strawberries-from-the-ardougne-farm")
		}
	case "TORSTOL":
		if ardougnePatchMatches(payload, 8152, "HERB", 2670, 3374, 0) {
			s.completeDiaryTask(player, ardougneDiary,
				"pick-some-torstol-from-the-patch-north-of-ardoug")
		}
	}
}

// --- Red salamander ---

func (s *state) ardougneHunted(payload any) {
	player := payloadPlayer(payload)
	method, _ := payloadString(payload, "Method")
	npcID, _ := payloadInt(payload, "NpcId")
	if ardougneActive(player) && method == "red" &&
		npcID == ardougneRedSalamanderID {
		s.completeDiaryTask(player, ardougneDiary, "catch-a-red-salamander")
	}
}

// --- Teleport spells: Ardougne + Watchtower ---

func (s *state) ardougneTeleportArrival(payload any) {
	player := payloadPlayer(payload)
	name, _ := payloadString(payload, "Name")
	if player == nil || !ardougneActive(player) {
		return
	}
	at := player.Location()
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "ardougne teleport":
		if at.Z == 0 && ardougneNear(at, 2661, 3302, 2) &&
			s.ardougneQuest(player, "plague_city", false) {
			s.completeDiaryTask(player, ardougneDiary,
				"cast-the-ardougne-teleport-spell")
		}
	case "watchtower teleport":
		if at.Z == 2 && ardougneNear(at, 2933, 4712, 2) &&
			s.ardougneQuest(player, "watchtower", false) {
			s.completeDiaryTask(player, ardougneDiary,
				"teleport-to-the-watchtower")
		}
	}
}

// --- Fairy-ring landings: unicorn pen + necromancer island ---

func (s *state) ardougneTeleportLanded(payload any) {
	player := payloadPlayer(payload)
	source, _ := payloadString(payload, "Source")
	code, _ := payloadString(payload, "Code")
	fromInstance, _ := payloadBool(payload, "FromInstance")
	from, fromOK := payloadLocation(payload, "From")
	to, toOK := payloadLocation(payload, "To")
	if player == nil || source != "fairy-ring" || fromInstance ||
		!eligible(player) || !fromOK || !toOK {
		return
	}
	current := player.Location()
	if current != to || from == to {
		return
	}
	switch code {
	case "BIS":
		if inside(to, ardougneUnicornPen) {
			s.completeDiaryTask(player, ardougneDiary,
				"enter-the-unicorn-pen-in-ardougne-zoo-using-fair")
		}
	case "AIR":
		if to == (game.Location{X: 2700, Y: 3247, Z: 0}) {
			s.completeDiaryTask(player, ardougneDiary,
				"visit-the-island-east-of-the-necromancer-s-tower")
		}
	}
}

// --- Yanille grapple ---

func (s *state) ardougneYanilleGrapple(payload any) {
	player := payloadPlayer(payload)
	objectID, _ := payloadInt(payload, "ObjectID")
	method, _ := payloadString(payload, "Method")
	at, atOK := payloadLocation(payload, "Location")
	start, startOK := payloadLocation(payload, "Start")
	if player == nil || method != "grapple" ||
		!ardougneGrappleObjectIDs[objectID] || !atOK || !startOK ||
		!eligible(player) {
		return
	}
	current := player.Location()
	crossings := []struct{ object, start, landing game.Location }{
		{game.Location{X: 2556, Y: 3074, Z: 0},
			game.Location{X: 2556, Y: 3075, Z: 0},
			game.Location{X: 2556, Y: 3073, Z: 1}},
		{game.Location{X: 2556, Y: 3073, Z: 0},
			game.Location{X: 2556, Y: 3072, Z: 0},
			game.Location{X: 2556, Y: 3074, Z: 1}},
	}
	for _, crossing := range crossings {
		if at == crossing.object && start == crossing.start &&
			current == crossing.landing {
			s.completeDiaryTask(player, ardougneDiary,
				"grapple-over-yanille-s-south-wall")
			return
		}
	}
}

// --- Smithing: mithril platebody + dragon sq shield (+ limbs) ---

func (s *state) ardougneSmithed(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	amount, _ := payloadInt(payload, "Amount")
	// Rune-crossbow limbs ride the same event.
	if itemID == ardougneRuniteLimbsID && amount > 0 {
		s.ardougneMadeLimbs(payload)
	}
	skill, _ := payloadInt(payload, "Skill")
	source, _ := payloadString(payload, "Source")
	objectID, _ := payloadInt(payload, "ObjectID")
	if objectID == 0 {
		objectID, _ = payloadInt(payload, "StationObjectID")
	}
	at, atOK := payloadLocation(payload, "Location")
	if player == nil || !eligible(player) || source != "anvil" ||
		objectID != ardougneAnvilObjectID || !atOK || at.Z != 0 ||
		skill != game.SkillSmithing {
		return
	}
	playerAt := player.Location()
	if playerAt.Z != 0 || !ardougneNear(playerAt, at.X, at.Y, 1) {
		return
	}
	tile := [2]int{at.X, at.Y}
	if itemID == mithrilPlatebodyID && ardougneMithrilAnvils[tile] {
		s.completeDiaryTask(player, ardougneDiary,
			"smith-a-mithril-platebody-near-ardougne")
		return
	}
	if itemID == ardougneDragonSqID && ardougneWestAnvils[tile] &&
		s.ardougneQuest(player, "plague_city", true) {
		s.completeDiaryTask(player, ardougneDiary,
			"smith-a-dragon-sq-shield-in-west-ardougne")
	}
}

// --- Salve amulet + Iban's staff equipment checks ---

func (s *state) ardougneSalveImbued(payload any) {
	player := payloadPlayer(payload)
	baseID, _ := payloadInt(payload, "BaseItemID")
	imbuedID, _ := payloadInt(payload, "ImbuedItemID")
	if !ardougneActive(player) {
		return
	}
	if (baseID == ardougneSalveID && imbuedID == ardougneSalveIID) ||
		(baseID == ardougneSalveEID && imbuedID == ardougneSalveEIID) {
		s.completeDiaryTask(player, ardougneDiary,
			"imbue-a-salve-amulet-at-nightmare-zone-or-equip")
	}
}

func (s *state) ardougneEquipmentChanged(payload any) {
	player := payloadPlayer(payload)
	if !ardougneActive(player) {
		return
	}
	// Salve: the detailed payload when it carries one, else the
	// worn amulet (Go's refresh emit has no change detail).
	equipped, _ := payloadBool(payload, "Equipped")
	itemID, _ := payloadInt(payload, "ItemID")
	slot, slotOK := payloadInt(payload, "Slot")
	salveWorn := player.Equipment().Get(game.AmuletSlot).ID()
	if (equipped && slotOK && slot == game.AmuletSlot &&
		(itemID == ardougneSalveIID || itemID == ardougneSalveEIID)) ||
		(!equipped && itemID == 0 &&
			(salveWorn == ardougneSalveIID || salveWorn == ardougneSalveEIID)) {
		s.completeDiaryTask(player, ardougneDiary,
			"imbue-a-salve-amulet-at-nightmare-zone-or-equip")
	}
	// Iban's upgraded staff, read off the weapon slot as upstream.
	if player.Equipment().Get(game.WeaponSlot).ID() == ardougneIbansStaffUID {
		s.completeDiaryTask(player, ardougneDiary,
			"equip-iban-s-upgraded-staff-or-upgrade-an-iban-s")
	}
}

// --- Ice Barrage in Castle Wars ---

func (s *state) ardougneHitResolved(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	attacker := event.Attacker.AsPlayer()
	target := event.Target.AsPlayer()
	if attacker == nil || target == nil || attacker == target ||
		attacker.IsPlayerBot() || target.IsPlayerBot() ||
		!attacker.IsRegistered() ||
		attacker.PrivateArea() != nil || target.PrivateArea() != nil {
		return
	}
	area := attacker.Area()
	if area == nil || area.GetName() != "Castle Wars" ||
		target.Area() != area {
		return
	}
	hit, ok := event.Hit.(*game.PendingHit)
	if !ok || hit == nil || !hit.HandleAfterHitEffects() ||
		!hit.IsAccurate() {
		return
	}
	spellID, accurate := hitSpellID(event)
	if spellID == iceBarrageSpellID && accurate {
		s.completeDiaryTask(attacker, ardougneDiary,
			"cast-ice-barrage-on-another-player-within-castle")
	}
}

// ardougneReflectSlice walks a struct slice (fletching inputs,
// trawler fish) into []any for payloadField reads.
func ardougneReflectSlice(value any) ([]any, bool) {
	v := reflect.ValueOf(value)
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil, false
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return nil, false
	}
	out := make([]any, v.Len())
	for i := range out {
		out[i] = v.Index(i).Interface()
	}
	return out, true
}

// --- Elite task progress (ArdougneEliteTaskProgress) ---
//
// Session-only stage store for the manta and rune-crossbow
// sequences. Package-level because the shared state struct is
// not this slice's to edit; keyed by player identity like the
// TS WeakMap, cleared on logout/disconnect and whenever any
// other diary task completes or progresses.

const (
	ardougneMantaTask    = "catch-a-manta-ray-in-the-fishing-trawler-and-coo"
	ardougneCrossbowTask = "make-a-rune-crossbow-yourself-from-scratch-withi"
)

type ardougneStage struct {
	task  string
	stage string
}

var (
	ardougneStageMu sync.Mutex
	ardougneStages  = map[playerKey]ardougneStage{}
)

func ardougneStageTask(task string) bool {
	return task == ardougneMantaTask || task == ardougneCrossbowTask
}

func ardougneRecordStage(player *game.Player, task, stage string) {
	if player == nil || !player.IsRegistered() ||
		!ardougneStageTask(task) || strings.TrimSpace(stage) == "" {
		return
	}
	ardougneStageMu.Lock()
	defer ardougneStageMu.Unlock()
	if current, ok := ardougneStages[player]; ok &&
		current.task == task && current.stage == stage {
		return
	}
	ardougneStages[player] = ardougneStage{task: task, stage: stage}
}

func ardougneQueryStage(player *game.Player, task string) (string, bool) {
	if player == nil || !player.IsRegistered() || !ardougneStageTask(task) {
		return "", false
	}
	ardougneStageMu.Lock()
	defer ardougneStageMu.Unlock()
	current, ok := ardougneStages[player]
	if !ok || current.task != task {
		return "", false
	}
	return current.stage, true
}

func ardougneClearStage(player *game.Player, task string) {
	if player == nil || !player.IsRegistered() || !ardougneStageTask(task) {
		return
	}
	ardougneStageMu.Lock()
	defer ardougneStageMu.Unlock()
	if current, ok := ardougneStages[player]; ok && current.task == task {
		delete(ardougneStages, player)
	}
}

func ardougneForgetStage(player *game.Player) {
	if player == nil {
		return
	}
	ardougneStageMu.Lock()
	delete(ardougneStages, player)
	ardougneStageMu.Unlock()
}

// ardougneResetForOtherTask is resetForOtherTask/completedTask:
// progress for one elite task dies when another task moves.
func ardougneResetForOtherTask(player *game.Player, diary, task string, completed bool) {
	if player == nil || !player.IsRegistered() {
		return
	}
	ardougneStageMu.Lock()
	defer ardougneStageMu.Unlock()
	progress, ok := ardougneStages[player]
	if !ok {
		return
	}
	if progress.task != task || diary != ardougneDiary ||
		(completed && diary == ardougneDiary && ardougneStageTask(task)) {
		delete(ardougneStages, player)
	}
}

func (s *state) ardougneStageEvent(payload any) {
	player := payloadPlayer(payload)
	task, _ := payloadString(payload, "Task")
	stage, _ := payloadString(payload, "Stage")
	ardougneRecordStage(player, task, stage)
}

func (s *state) ardougneStageQuery(payload any) {
	player := payloadPlayer(payload)
	task, _ := payloadString(payload, "Task")
	if stage, ok := ardougneQueryStage(player, task); ok {
		setPayloadField(payload, "Result", map[string]any{"stage": stage})
	} else {
		setPayloadField(payload, "Result", nil)
	}
}

func (s *state) ardougneStageClear(payload any) {
	player := payloadPlayer(payload)
	task, _ := payloadString(payload, "Task")
	ardougneClearStage(player, task)
}

func (s *state) ardougneTaskCompleted(payload any) {
	player := payloadPlayer(payload)
	diary, _ := payloadString(payload, "Diary")
	task, _ := payloadString(payload, "Task")
	ardougneResetForOtherTask(player, diary, task, true)
}

func (s *state) ardougneTaskProgressed(payload any) {
	player := payloadPlayer(payload)
	diary, _ := payloadString(payload, "Diary")
	task, _ := payloadString(payload, "Task")
	ardougneResetForOtherTask(player, diary, task, false)
}

// --- Elite manta ray ---

func (s *state) ardougneMantaCaught(payload any) {
	player := payloadPlayer(payload)
	if player == nil {
		return
	}
	// Each award replaces the stored net reward.
	ardougneClearStage(player, ardougneMantaTask)
	if !eligible(player) {
		return
	}
	fishValue, ok := payloadField(payload, "Fish")
	if !ok || fishValue == nil {
		return
	}
	fish, ok := ardougneSlice(fishValue)
	if !ok {
		return
	}
	for _, entry := range fish {
		itemID, _ := payloadInt(entry, "ItemID")
		amount, _ := payloadInt(entry, "Amount")
		if itemID == ardougneRawMantaID && amount > 0 {
			ardougneRecordStage(player, ardougneMantaTask, "caught")
			return
		}
	}
}

func (s *state) ardougneMantaCooked(payload any) {
	player := payloadPlayer(payload)
	if player == nil {
		return
	}
	stage, ok := ardougneQueryStage(player, ardougneMantaTask)
	if !ok || stage != "caught" {
		return
	}
	rawID, _ := payloadInt(payload, "RawID")
	itemID, _ := payloadInt(payload, "ItemID")
	amount, _ := payloadInt(payload, "Amount")
	at, atOK := payloadLocation(payload, "Location")
	if !eligible(player) || rawID != ardougneRawMantaID ||
		itemID != ardougneCookedMantaID || amount <= 0 ||
		!atOK || !inside(at, ardougnePortKhazard) {
		return
	}
	// The diary:task-completed emit clears the stage.
	s.completeDiaryTask(player, ardougneDiary, ardougneMantaTask)
}

// --- Elite rune crossbow ---

func ardougneCrossbowFlags(player *game.Player) map[string]bool {
	flags := map[string]bool{}
	stage, ok := ardougneQueryStage(player, ardougneCrossbowTask)
	if !ok {
		return flags
	}
	var values []string
	if err := json.Unmarshal([]byte(stage), &values); err != nil {
		return flags
	}
	for _, value := range values {
		switch value {
		case "stock", "limbs", "string", "unstrung":
			flags[value] = true
		default:
			return map[string]bool{}
		}
	}
	return flags
}

func ardougneSaveCrossbowFlags(player *game.Player, flags map[string]bool) {
	if len(flags) == 0 {
		ardougneClearStage(player, ardougneCrossbowTask)
		return
	}
	values := make([]string, 0, len(flags))
	for flag := range flags {
		values = append(values, flag)
	}
	sort.Strings(values)
	encoded, err := json.Marshal(values)
	if err == nil {
		ardougneRecordStage(player, ardougneCrossbowTask, string(encoded))
	}
}

func ardougneUpdateCrossbowFlag(player *game.Player, flag string, valid bool) {
	flags := ardougneCrossbowFlags(player)
	if valid {
		flags[flag] = true
	} else {
		delete(flags, flag)
	}
	ardougneSaveCrossbowFlags(player, flags)
}

func ardougneInStockTown(at game.Location) bool {
	return inside(at, ardougneYanille) || inside(at, ardougneWitchaven)
}

func (s *state) ardougneFletchingMade(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	amount, _ := payloadInt(payload, "Amount")
	if player == nil || amount <= 0 {
		return
	}
	switch itemID {
	case ardougneYewStockID:
		at, ok := ardougnePayloadLocation(payload, player)
		valid := eligible(player) && ok && ardougneInStockTown(at) &&
			ardougneHasInput(payload, ardougneYewLogIDs)
		ardougneUpdateCrossbowFlag(player, "stock", valid)
	case ardougneRuniteCrossbowU:
		flags := ardougneCrossbowFlags(player)
		ardougneClearStage(player, ardougneCrossbowTask)
		if !eligible(player) ||
			!ardougneHasInput(payload, map[int]bool{ardougneYewStockID: true}) ||
			!ardougneHasInput(payload, map[int]bool{ardougneRuniteLimbsID: true}) ||
			!flags["stock"] || !flags["limbs"] {
			return
		}
		next := map[string]bool{"unstrung": true}
		if flags["string"] {
			next["string"] = true
		}
		ardougneSaveCrossbowFlags(player, next)
	case ardougneRuneCrossbowID:
		flags := ardougneCrossbowFlags(player)
		ardougneClearStage(player, ardougneCrossbowTask)
		at, ok := ardougnePayloadLocation(payload, player)
		if !eligible(player) || !flags["unstrung"] || !flags["string"] ||
			!ardougneHasInput(payload, map[int]bool{ardougneRuniteCrossbowU: true}) ||
			!ardougneHasInput(payload, map[int]bool{ardougneCrossbowStringID: true}) ||
			!ok || !ardougneInStockTown(at) {
			return
		}
		s.completeDiaryTask(player, ardougneDiary, ardougneCrossbowTask)
	}
}

func (s *state) ardougneMadeLimbs(payload any) {
	player := payloadPlayer(payload)
	skill, _ := payloadInt(payload, "Skill")
	stationID, _ := payloadInt(payload, "StationObjectID")
	if stationID == 0 {
		stationID, _ = payloadInt(payload, "ObjectID")
	}
	at, atOK := payloadLocation(payload, "Location")
	barID, _ := payloadInt(payload, "BarID")
	hasBar := barID == ardougneRuniteBarID ||
		ardougneHasInput(payload, map[int]bool{ardougneRuniteBarID: true})
	valid := eligible(player) && skill == game.SkillSmithing &&
		stationID == ardougneAnvilObjectID && atOK && at.Z == 0 &&
		ardougneRuniteAnvils[[2]int{at.X, at.Y}] && hasBar
	ardougneUpdateCrossbowFlag(player, "limbs", valid)
}

func (s *state) ardougneSpun(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	amount, _ := payloadInt(payload, "Amount")
	if player == nil || itemID != ardougneCrossbowStringID || amount <= 0 {
		return
	}
	// Detailed payload (station + inputs) when present; Go's
	// crafting:spun carries neither, so fall back to the
	// player's tile beside the Witchaven wheel.
	stationID, stationOK := payloadInt(payload, "StationObjectID")
	at, atOK := payloadLocation(payload, "Location")
	var valid bool
	if stationOK && stationID != 0 && atOK {
		valid = eligible(player) && stationID == ardougneSpinningWheelID &&
			at == (game.Location{X: 2731, Y: 3278, Z: 0}) &&
			ardougneHasInput(payload, ardougneStringMatIDs)
	} else {
		playerAt := player.Location()
		valid = eligible(player) && playerAt.Z == 0 &&
			ardougneNear(playerAt, 2731, 3278, 2)
	}
	ardougneUpdateCrossbowFlag(player, "string", valid)
}

// --- Bert's sand (ArdougneBertSandDiary) ---

func ardougneBertQuestComplete(player *game.Player) bool {
	return player != nil &&
		attributeInt(player, ardougneBertQuestStage) >= 160
}

func (s *state) ardougneUltimateIronman(player *game.Player) bool {
	request := map[string]any{"player": player, "mode": "none"}
	s.emit("ironman:mode", request)
	mode, _ := request["mode"].(string)
	if mode == "ultimate" {
		return true
	}
	attr, _ := player.GetAttribute("ironman:mode").(string)
	return attr == "ultimate"
}

// ardougneDeliveryBank is deliveryBank: the first non-search
// bank tab that can take all 84 buckets of sand.
func ardougneDeliveryBank(player *game.Player) *game.Bank {
	if player == nil {
		return nil
	}
	item := game.NewItem(ardougneBucketOfSandID, 84)
	for tab := 0; tab < player.BankCount(); tab++ {
		if tab == game.BankSearchTabIndex {
			continue
		}
		if bank := player.Bank(tab); bank != nil &&
			bank.GetAddableAmount(item) >= 84 {
			return bank
		}
	}
	return nil
}

func (s *state) ardougneHasDeliverySpace(player *game.Player) bool {
	return !s.ardougneUltimateIronman(player) &&
		ardougneDeliveryBank(player) != nil
}

func ardougneToday() string {
	return time.Now().UTC().Format("2006-01-02")
}

// ardougnePayBertClaim is payClaim: claim the day before the
// bank mutation, verify the full 84 landed, roll back on a
// partial add.
func (s *state) ardougnePayBertClaim(player *game.Player) bool {
	day := ardougneToday()
	if last, _ := player.GetAttribute(ardougneBertDeliveryAttribute).(string); last == day {
		return false
	}
	if !s.ardougneHasDeliverySpace(player) {
		return false
	}
	bank := ardougneDeliveryBank(player)
	if bank == nil {
		return false
	}
	item := game.NewItem(ardougneBucketOfSandID, 84)
	before := bank.GetAmount(ardougneBucketOfSandID)
	if bank.GetAddableAmount(item) < 84 {
		return false
	}
	previous := player.GetAttribute(ardougneBertDeliveryAttribute)
	player.SetAttribute(ardougneBertDeliveryAttribute, day)
	bank.Add(item, true)
	added := bank.GetAmount(ardougneBucketOfSandID) - before
	if added != 84 {
		if added > 0 {
			bank.DeleteNumber(ardougneBucketOfSandID, added)
			bank.RefreshItems()
		}
		player.SetAttribute(ardougneBertDeliveryAttribute, previous)
		return false
	}
	s.completeDiaryTask(player, ardougneDiary,
		"claim-buckets-of-sand-from-bert-in-yanille")
	return true
}

func (s *state) ardougneBertVariant(
	event *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if event == nil || (event.NpcID != ardougneBertNPCID &&
		event.NpcID != ardougneBert2NPCID) ||
		!ardougneBertQuestComplete(event.Player) {
		return nil
	}
	if attributeBool(event.Player, ardougneBertIntroAttribute) {
		return plugins.DialogueVariant(
			"subsequent-times-following-completion-of-the-hand-in-the-sand")
	}
	return plugins.DialogueVariant("after-the-hand-in-the-sand")
}

func (s *state) ardougneBertCondition(
	event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil ||
		!ardougneBertQuestComplete(event.Player) {
		return nil
	}
	var answer bool
	switch {
	case strings.Contains(event.Text,
		"no space for the sand in their bank, or is an Ultimate Ironman"):
		answer = !s.ardougneHasDeliverySpace(event.Player)
	case strings.Contains(event.Text, "space for the sand in their bank"):
		answer = s.ardougneHasDeliverySpace(event.Player)
	case strings.Contains(event.Text, "already claimed their sand for the day"):
		last, _ := event.Player.GetAttribute(
			ardougneBertDeliveryAttribute).(string)
		answer = last == ardougneToday()
	default:
		return nil
	}
	return &answer
}

func (s *state) ardougneBertConditionEvent(payload any) {
	player := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "NpcId")
	stepID, _ := payloadString(payload, "StepID")
	if player == nil || (npcID != ardougneBertNPCID &&
		npcID != ardougneBert2NPCID) ||
		!ardougneBertQuestComplete(player) || stepID != "C_Ed6h" {
		return
	}
	s.ardougnePayBertClaim(player)
}

func (s *state) ardougneBertDialogueAction(payload any) {
	player := payloadPlayer(payload)
	stepID, _ := payloadString(payload, "StepID")
	if player == nil || !ardougneBertQuestComplete(player) {
		return
	}
	if stepID == "Z7jI9d" {
		player.SetAttribute(ardougneBertIntroAttribute, true)
	}
}

func (s *state) ardougneSandPitFilled(payload any) {
	player := payloadPlayer(payload)
	objectID, _ := payloadInt(payload, "ObjectID")
	at, ok := payloadLocation(payload, "Location")
	if player == nil || objectID != ardougneSandpitObjectID || !ok ||
		at != (game.Location{X: 2542, Y: 3103, Z: 0}) ||
		!s.ardougneUltimateIronman(player) {
		return
	}
	s.completeDiaryTask(player, ardougneDiary,
		"claim-buckets-of-sand-from-bert-in-yanille")
}

func (s *state) ardougneBertSandOption(
	event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		event.NpcID != ardougneBert2NPCID ||
		!ardougneBertQuestComplete(event.Player) {
		return false
	}
	player := event.Player
	switch {
	case s.ardougnePayBertClaim(player):
		player.SendMessage("Bert delivers the sand to your bank.")
	case func() bool {
		last, _ := player.GetAttribute(ardougneBertDeliveryAttribute).(string)
		return last == ardougneToday()
	}():
		player.SendMessage("Bert has already delivered your sand today.")
	case s.ardougneUltimateIronman(player):
		player.SendMessage(
			"As an Ultimate Ironman, use a bucket on Bert's sandpit.")
	case !s.ardougneHasDeliverySpace(player):
		player.SendMessage("Your bank has no room for the sand.")
	}
	return true
}

// --- Iban's staff (ArdougneIbanStaffDiary) ---

func ardougneIsDarkMage(npcID int) bool {
	return npcID == ardougneDarkMageNPCID || npcID == ardougneDarkMage2NPCID
}

func ardougneHasIbanStaff(player *game.Player) bool {
	if player == nil || player.Inventory() == nil {
		return false
	}
	for _, item := range player.Inventory().GetValidItems() {
		name := strings.ToLower(player.ItemName(item.ID()))
		if strings.Contains(name, "iban") && strings.Contains(name, "staff") {
			return true
		}
	}
	return false
}

func ardougneHasRechargeableIbanStaff(player *game.Player) bool {
	if player == nil || player.Inventory() == nil {
		return false
	}
	inv := player.Inventory()
	return inv.Contains(ardougneIbansStaffID) ||
		inv.Contains(ardougneIbansStaffUID) ||
		inv.Contains(ardougneIbansStaffOID) ||
		inv.Contains(ardougneIbansStaffUOID)
}

// ardougneCoinPlan is coinPaymentPlan: slot/amount pairs that
// cover amount, or nil.
func ardougneCoinPlan(player *game.Player, amount int) [][2]int {
	if player == nil || player.Inventory() == nil {
		return nil
	}
	remaining := amount
	plan := [][2]int{}
	for slot, item := range player.Inventory().Items() {
		if remaining <= 0 {
			break
		}
		if item.ID() != ardougneCoinsID || item.Amount() <= 0 {
			continue
		}
		consumed := remaining
		if item.Amount() < consumed {
			consumed = item.Amount()
		}
		plan = append(plan, [2]int{slot, consumed})
		remaining -= consumed
	}
	if remaining != 0 {
		return nil
	}
	return plan
}

func (s *state) ardougneIbanVariant(
	event *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if event == nil || !ardougneIsDarkMage(event.NpcID) ||
		!ardougneActive(event.Player) {
		return nil
	}
	if s.ardougneQuest(event.Player, "underground_pass", false) {
		return plugins.DialogueVariant(
			"standard-dialogue-post-quest-dialogue")
	}
	return nil
}

func (s *state) ardougneIbanCondition(
	event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || !ardougneIsDarkMage(event.NpcID) ||
		!ardougneActive(event.Player) {
		return nil
	}
	onPage := false
	for _, page := range event.Pages {
		if page.Page == "Dark Mage" {
			onPage = true
			break
		}
	}
	if !onPage || !s.ardougneQuest(event.Player, "underground_pass", false) {
		return nil
	}
	player := event.Player
	inv := player.Inventory()
	var answer bool
	switch event.StepID {
	case "Se9Rip":
		answer = !ardougneHasIbanStaff(player)
	case "XQwCyF":
		answer = ardougneHasRechargeableIbanStaff(player)
	case "cu2yI4":
		answer = inv != nil && inv.Contains(ardougneIbansStaffID)
	case "sndc6v":
		answer = inv != nil && inv.Contains(ardougneIbansStaffID) &&
			ardougneCoinPlan(player, 200000) != nil
	case "MEuVEB":
		answer = inv != nil && inv.Contains(ardougneIbansStaffBroken)
	case "e094cD":
		answer = inv != nil && inv.Contains(ardougneIbansStaffBroken) &&
			ardougneCoinPlan(player, 400000) != nil
	default:
		return nil
	}
	return &answer
}

func (s *state) ardougneIbanUpgrade(payload any) {
	player := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "NpcId")
	stepID, _ := payloadString(payload, "StepID")
	handled, _ := payloadBool(payload, "Handled")
	var staffID, cost int
	switch stepID {
	case "ALBm9G":
		staffID, cost = ardougneIbansStaffID, 200000
	case "XcNnsJ":
		staffID, cost = ardougneIbansStaffBroken, 400000
	default:
		return
	}
	if handled || player == nil || !ardougneIsDarkMage(npcID) ||
		!ardougneActive(player) {
		return
	}
	setPayloadField(payload, "Handled", true)
	if !s.ardougneQuest(player, "underground_pass", false) {
		player.SendMessage("You must complete Underground Pass before " +
			"the Dark Mage can upgrade your staff.")
		return
	}
	inv := player.Inventory()
	if inv == nil || !inv.Contains(staffID) {
		if staffID == ardougneIbansStaffBroken {
			player.SendMessage(
				"You need to have the broken Iban's staff in your inventory.")
		} else {
			player.SendMessage(
				"You need to have Iban's staff in your inventory.")
		}
		return
	}
	payment := ardougneCoinPlan(player, cost)
	if payment == nil {
		player.SendMessage("You need " + ardougneComma(cost) +
			" coins to upgrade Iban's staff.")
		return
	}
	inv.Deleted(staffID, 1, false)
	for _, step := range payment {
		item := game.NewItem(ardougneCoinsID, step[1])
		inv.DeletedItem(&item, step[0], false)
	}
	inv.Add(game.NewItem(ardougneIbansStaffUID, 1), false)
	inv.RefreshItems()
	s.completeDiaryTask(player, ardougneDiary,
		"equip-iban-s-upgraded-staff-or-upgrade-an-iban-s")
	player.SendMessage("The mage summons the power of Zamorak and " +
		"upgrades your Staff of Iban.")
}

// ardougneComma is toLocaleString("en-US") for the two costs.
func ardougneComma(value int) string {
	if value == 200000 {
		return "200,000"
	}
	if value == 400000 {
		return "400,000"
	}
	return "0"
}

// --- Ardougne Castle chest ---

var (
	ardougneChestMu       sync.Mutex
	ardougneChestNextAt   = map[game.Location]time.Time{}
	ardougneChestBusy     = map[game.Location]bool{}
	ardougneChestCooldown = 500 * time.Second
)

func ardougneChestHasRoom(player *game.Player, loot []game.Item) bool {
	inv := player.Inventory()
	if inv == nil {
		return false
	}
	required := 0
	for _, item := range loot {
		if inv.GetAddableAmount(item) < item.Amount() {
			return false
		}
		stackable := item.ID() == ardougneCoinsID
		if defs := player.ItemDefinitions(); defs != nil {
			stackable = defs.IsStackable(item.ID())
		}
		if stackable && inv.GetAmount(item.ID()) > 0 {
			continue
		}
		if stackable {
			required++
		} else {
			required += item.Amount()
		}
	}
	return inv.GetFreeSlots() >= required
}

func ardougneObjectOption(event *plugins.ObjectInteractionEvent) string {
	if event.HasOption && event.Option != "" {
		return strings.ToLower(strings.TrimSpace(event.Option))
	}
	if event.Definition != nil && event.ClickType >= 1 &&
		event.ClickType <= len(event.Definition.Interactions()) {
		return strings.ToLower(strings.TrimSpace(
			event.Definition.Interactions()[event.ClickType-1]))
	}
	return ""
}

func (s *state) ardougneCastleChest(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil ||
		event.ObjectID != ardougneCastleChestID ||
		!ardougneCastleChestTiles[event.Location] {
		return
	}
	// Claim every option on these exact placements.
	event.Handled = true
	player := event.Player
	switch ardougneObjectOption(event) {
	case "search for traps":
	case "open":
		player.SendMessage("Opening this chest triggers its trap. The " +
			"damage is not implemented. Search for traps instead.")
		return
	default:
		return
	}
	if !eligible(player) {
		return
	}
	if player.Skills().CurrentLevel(game.SkillThieving) < 72 {
		player.SendMessage("You need a Thieving level of at least 72 to do this.")
		return
	}
	ardougneChestMu.Lock()
	if ardougneChestBusy[event.Location] {
		ardougneChestMu.Unlock()
		return
	}
	if next, ok := ardougneChestNextAt[event.Location]; ok &&
		time.Now().Before(next) {
		ardougneChestMu.Unlock()
		player.SendMessage("There's nothing left in the chest.")
		return
	}
	ardougneChestBusy[event.Location] = true
	ardougneChestMu.Unlock()
	defer func() {
		ardougneChestMu.Lock()
		delete(ardougneChestBusy, event.Location)
		ardougneChestMu.Unlock()
	}()

	loot := []game.Item{
		game.NewItem(ardougneCoinsID, 1000),
		game.NewItem(rawSharkID, 1),
		game.NewItem(ardougneAdamantiteOreID, 1),
		game.NewItem(ardougneUncutSapphireID, 1),
	}
	if !ardougneChestHasRoom(player, loot) {
		player.SendMessage("Not enough space in your inventory.")
		return
	}
	inv := player.Inventory()
	for _, item := range loot {
		inv.Add(item, false)
	}
	inv.RefreshItems()
	ardougneChestMu.Lock()
	ardougneChestNextAt[event.Location] = time.Now().Add(ardougneChestCooldown)
	ardougneChestMu.Unlock()
	player.Skills().AddExperiences(game.SkillThieving, 5000)
	s.emit("thieving:success", map[string]any{
		"player": player, "skill": game.SkillThieving,
		"method": "chest", "target": "Ardougne Castle chest",
	})
	s.completeDiaryTask(player, ardougneDiary,
		"steal-from-a-chest-in-ardougne-castle")
	player.SetLocation(game.Location{X: 2697, Y: 3283, Z: 0})
}

// --- Yanille Agility Dungeon door ---

var (
	ardougnePicklockMu      sync.Mutex
	ardougnePicklockOpeners = map[playerKey]bool{}
)

func ardougneAtYanilleDoor(object plugins.GameObject, at game.Location) bool {
	return object != nil && object.ID() == ardougneYanilleDoorID &&
		at == (game.Location{X: 2601, Y: 9482, Z: 0})
}

func ardougnePicklockChance(level int) float64 {
	capped := level
	if capped > 99 {
		capped = 99
	}
	roll := 1 + int(math.Floor(4*float64(99-capped)/98+
		40*float64(capped-1)/98+0.5))
	if roll < 0 {
		roll = 0
	}
	if roll > 256 {
		roll = 256
	}
	return float64(roll) / 256
}

func (s *state) ardougneYanillePickLock(
	event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		!ardougneAtYanilleDoor(event.Object, event.Location) ||
		event.Object.Face() != 3 {
		return false
	}
	player := event.Player
	if !eligible(player) {
		return true
	}
	if player.Location().Y >= 9482 {
		player.SendMessage("The door is unlocked from this side.")
		return true
	}
	if player.Inventory() == nil ||
		!player.Inventory().Contains(ardougneLockpickID) {
		player.SendMessage("You need a lockpick to pick this lock.")
		return true
	}
	level := player.Skills().CurrentLevel(game.SkillThieving)
	if level < 82 {
		player.SendMessage("You need a Thieving level of 82 to pick this lock.")
		return true
	}
	if rand.Float64() >= ardougnePicklockChance(level) {
		player.SendMessage("You fail to pick the lock.")
		return true
	}
	state := &doors.DoorStateEvent{Objects: []plugins.GameObject{event.Object}}
	s.emit("door:state", state)
	closed := false
	for _, object := range state.Objects {
		if object != nil && object.ID() == ardougneYanilleDoorID &&
			object.Face() == 3 &&
			object.Location() == (game.Location{X: 2601, Y: 9482, Z: 0}) {
			closed = true
			break
		}
	}
	if !closed {
		return true
	}
	request := &doors.DoorOpenEvent{
		Player: player, Object: event.Object, Definition: event.Definition,
	}
	ardougnePicklockMu.Lock()
	ardougnePicklockOpeners[player] = true
	ardougnePicklockMu.Unlock()
	s.emit("door:open", request)
	ardougnePicklockMu.Lock()
	delete(ardougnePicklockOpeners, player)
	ardougnePicklockMu.Unlock()
	if request.Handled {
		player.Skills().AddExperiences(game.SkillThieving, 500)
		s.completeDiaryTask(player, ardougneDiary,
			"picklock-the-door-to-the-basement-of-yanille-agi")
	}
	return true
}

// ardougneDoorToggle covers the Yanille door's free-open block
// and the Magic Guild door's Magic-66 block, both on
// door:toggle.
func (s *state) ardougneDoorToggle(payload any) {
	player := payloadPlayer(payload)
	objectID, _ := payloadInt(payload, "ObjectID")
	at, atOK := payloadLocation(payload, "Location")
	clickType, _ := payloadInt(payload, "ClickType")
	handled, _ := payloadBool(payload, "Handled")
	if player == nil || handled || !atOK {
		return
	}
	// Definition name / option, when the payload carries them.
	definition, _ := payloadField(payload, "Definition")
	defName, _ := payloadString(definition, "Name")
	if named, ok := definition.(interface{ Name() string }); ok {
		defName = named.Name()
	}
	option := ""
	if definition != nil {
		if interfaced, ok := definition.(interface {
			Interactions() []string
		}); ok && clickType >= 1 &&
			clickType <= len(interfaced.Interactions()) {
			option = strings.ToLower(interfaced.Interactions()[clickType-1])
		}
	}
	if opt, ok := payloadString(payload, "Option"); ok && opt != "" {
		option = strings.ToLower(opt)
	}

	// Yanille dungeon door: Open from outside is locked, except
	// for the picklock opener's own door:open.
	if objectID == ardougneYanilleDoorID &&
		at == (game.Location{X: 2601, Y: 9482, Z: 0}) &&
		option == "open" &&
		player.Location().Y < 9482 {
		ardougnePicklockMu.Lock()
		opener := ardougnePicklockOpeners[player]
		ardougnePicklockMu.Unlock()
		if !opener {
			player.SendMessage("The door is locked.")
			setPayloadField(payload, "Handled", true)
		}
		return
	}

	// Magic Guild doors: Open from outside needs Magic 66.
	if (objectID == ardougneMagicGuildDoorID ||
		objectID == ardougneMagicGuildDoor2ID) &&
		defName == "Magic guild door" && at.Z == 0 &&
		(at.Y == 3087 || at.Y == 3088) {
		playerAt := player.Location()
		if playerAt.Z != 0 || playerAt.Y < 3086 || playerAt.Y > 3089 {
			return
		}
		outside := (at.X == 2584 && playerAt.X <= at.X) ||
			(at.X == 2597 && playerAt.X >= at.X)
		if outside && (option == "open" || option == "") &&
			player.Skills().CurrentLevel(game.SkillMagic) < 66 {
			setPayloadField(payload, "Handled", true)
		}
	}
}

// --- Combat Training Camp + Magic Guild entry areas ---
//
// Both modules watch per-tick movement inside a small area and
// credit only a genuine walked crossing (gate line / door
// line), never a teleport landing: previous tile + this
// cycle's step directions must reconstruct the move. Go has no
// teleport serial, so a teleport that lands within two tiles
// of the previous tile inside the area could in principle
// reconstruct — the direction/step checks still have to pass.

type ardougneSnapshot struct {
	at            game.Location
	inPrivateArea bool
}

// ardougneCycleHook is the unit-test cycle seam (nil in
// production: the hub core cycle, as Desert's humidify reads).
var ardougneCycleHook func() int64

var (
	ardougneCampMu       sync.Mutex
	ardougneCampPrevious = map[playerKey]ardougneSnapshot{}
	ardougneGuildMu      sync.Mutex
	ardougneGuildPrev    = map[playerKey]ardougneSnapshot{}
)

func ardougneRemember(
	store map[playerKey]ardougneSnapshot, mu *sync.Mutex,
	player *game.Player) {
	mu.Lock()
	store[player] = ardougneSnapshot{
		at: player.Location(), inPrivateArea: player.PrivateArea() != nil,
	}
	mu.Unlock()
}

func ardougneForget(
	store map[playerKey]ardougneSnapshot, mu *sync.Mutex,
	player *game.Player) {
	if player == nil {
		return
	}
	mu.Lock()
	delete(store, player)
	mu.Unlock()
}

// ardougneStepDirections is directionsFor: this cycle's walk
// step plus the run step when running, or nil.
func (s *state) ardougneStepDirections(
	player *game.Player) []game.Direction {
	queue := player.MovementQueue()
	cycle := s.cycle()
	if ardougneCycleHook != nil {
		cycle = ardougneCycleHook()
	}
	if queue == nil || !queue.SteppedThisWorldCycle(cycle) {
		return nil
	}
	directions := []game.Direction{}
	if player.WalkingDirection >= 0 {
		directions = append(directions, player.WalkingDirection)
	}
	if queue.DidRunThisCycle() && player.RunningDirection >= 0 {
		directions = append(directions, player.RunningDirection)
	}
	if len(directions) < 1 || len(directions) > 2 {
		return nil
	}
	return directions
}

// ardougneCrossed is the shared entered* reconstruction: it
// reports whether the recorded previous tile plus this
// cycle's steps lands exactly on the current tile and the
// crossing predicate holds for some step. The snapshot always
// advances, as upstream.
func (s *state) ardougneCrossed(
	store map[playerKey]ardougneSnapshot, mu *sync.Mutex,
	player *game.Player,
	crosses func(x, y, nextX, nextY int) bool) bool {
	if player == nil {
		return false
	}
	mu.Lock()
	before, hadBefore := store[player]
	store[player] = ardougneSnapshot{
		at: player.Location(), inPrivateArea: player.PrivateArea() != nil,
	}
	mu.Unlock()
	after := player.Location()
	if !hadBefore || before.at.Z != 0 || after.Z != 0 ||
		before.inPrivateArea || player.PrivateArea() != nil ||
		hitpoints(player) <= 0 || player.IsDying() {
		return false
	}
	dx, dy := after.X-before.at.X, after.Y-before.at.Y
	if dx > 2 || dx < -2 || dy > 2 || dy < -2 {
		return false
	}
	directions := s.ardougneStepDirections(player)
	if directions == nil {
		return false
	}
	x, y := before.at.X, before.at.Y
	crossed := false
	for _, direction := range directions {
		stepX, stepY := direction.Dx(), direction.Dy()
		if stepX > 1 || stepX < -1 || stepY > 1 || stepY < -1 ||
			(stepX == 0 && stepY == 0) {
			return false
		}
		if crosses(x, y, x+stepX, y+stepY) {
			crossed = true
		}
		x += stepX
		y += stepY
	}
	return crossed && x == after.X && y == after.Y
}

func (s *state) ardougneEnteredCamp(player *game.Player) {
	crossed := s.ardougneCrossed(ardougneCampPrevious, &ardougneCampMu,
		player, func(x, y, nextX, nextY int) bool {
			return x == nextX && y == 3356 && nextY == 3357 &&
				(x == 2517 || x == 2518)
		})
	if crossed && s.ardougneQuest(player, "biohazard", false) {
		s.completeDiaryTask(player, ardougneDiary,
			"enter-the-combat-training-camp-north-of-w-ardoug")
	}
}

func (s *state) ardougneEnteredGuild(player *game.Player) {
	crossed := s.ardougneCrossed(ardougneGuildPrev, &ardougneGuildMu,
		player, func(x, y, nextX, nextY int) bool {
			if y != 3087 && y != 3088 && nextY != 3087 && nextY != 3088 {
				return false
			}
			return (x <= 2584 && nextX > 2584) ||
				(x >= 2597 && nextX < 2597)
		})
	// Upstream blocks the doorway below Magic 66 with a
	// movement guard Go cannot install; the credit checks the
	// requirement itself instead.
	if crossed &&
		player.Skills().CurrentLevel(game.SkillMagic) >= 66 {
		s.completeDiaryTask(player, ardougneDiary, "enter-the-magic-guild")
	}
}

func (s *state) ardougneCampArea() *game.Area {
	area := game.NewArea("ArdougneCombatTrainingCampDiary",
		[]game.Boundary{game.NewBoundary(2515, 2520, 3354, 3359, 0)})
	area.PostEnterHook = func(actor game.AreaActor) {
		if actor.IsPlayer() {
			ardougneRemember(ardougneCampPrevious, &ardougneCampMu,
				actor.AsPlayer())
		}
	}
	area.ProcessHook = func(actor game.AreaActor) {
		if actor.IsPlayer() {
			s.ardougneEnteredCamp(actor.AsPlayer())
		}
	}
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor.IsPlayer() {
			ardougneForget(ardougneCampPrevious, &ardougneCampMu,
				actor.AsPlayer())
		}
	}
	return area
}

func (s *state) ardougneGuildArea() *game.Area {
	area := game.NewArea("ArdougneMagicGuildDiary",
		[]game.Boundary{game.NewBoundary(2580, 2601, 3083, 3092, 0)})
	area.PostEnterHook = func(actor game.AreaActor) {
		if actor.IsPlayer() {
			ardougneRemember(ardougneGuildPrev, &ardougneGuildMu,
				actor.AsPlayer())
		}
	}
	area.ProcessHook = func(actor game.AreaActor) {
		if actor.IsPlayer() {
			s.ardougneEnteredGuild(actor.AsPlayer())
		}
	}
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor.IsPlayer() {
			ardougneForget(ardougneGuildPrev, &ardougneGuildMu,
				actor.AsPlayer())
		}
	}
	return area
}

func (s *state) ardougneClearCampDeath(event *plugins.PlayerDeathEvent) {
	if event != nil {
		ardougneForget(ardougneCampPrevious, &ardougneCampMu, event.Player)
		ardougneForget(ardougneGuildPrev, &ardougneGuildMu, event.Player)
	}
}

func (s *state) ardougneClearLogout(event *plugins.PlayerLogoutEvent) {
	if event != nil {
		ardougneForget(ardougneCampPrevious, &ardougneCampMu, event.Player)
		ardougneForget(ardougneGuildPrev, &ardougneGuildMu, event.Player)
		ardougneForgetStage(event.Player)
	}
}

func (s *state) ardougneClearDisconnect(
	event *plugins.PlayerDisconnectEvent) {
	if event != nil {
		ardougneForget(ardougneCampPrevious, &ardougneCampMu, event.Player)
		ardougneForget(ardougneGuildPrev, &ardougneGuildMu, event.Player)
		ardougneForgetStage(event.Player)
	}
}

// registerArdougne wires the 29 Ardougne module listeners.
func (s *state) registerArdougne(api *plugins.Api) {
	api.PersistAttribute(ardougneBertIntroAttribute, false)
	api.PersistAttribute(ardougneBertDeliveryAttribute)
	// Event-shaped task listeners.
	api.OnCustomEvent("shop:opened", s.ardougneShopOpened)
	api.OnCustomEvent("balloon-transport:passenger-arrival",
		s.ardougneBalloonArrived)
	api.OnCustomEvent("runecrafting:success", s.ardougneRunecrafted)
	api.OnCustomEvent("fishing:success", s.ardougneFished)
	api.OnCustomEvent("thieving:done", s.ardougneThieved)
	api.OnCustomEvent("ground-items:taken", s.ardougneGroundTaken)
	api.OnCustomEvent("farming:check-health", s.ardougneHealthChecked)
	api.OnCustomEvent("farming:harvested", s.ardougneHarvested)
	api.OnCustomEvent("hunter:success", s.ardougneHunted)
	api.OnCustomEvent("spell:teleport-arrival", s.ardougneTeleportArrival)
	api.OnCustomEvent("teleport:landed", s.ardougneTeleportLanded)
	api.OnCustomEvent("agility:yanille-grapple", s.ardougneYanilleGrapple)
	api.OnCustomEvent("smithing:success", s.ardougneSmithed)
	api.OnCustomEvent("fletching:made", s.ardougneFletchingMade)
	api.OnCustomEvent("crafting:spun", s.ardougneSpun)
	api.OnCustomEvent("cooking:success", s.ardougneMantaCooked)
	api.OnCustomEvent("fishing-trawler:catch-awarded", s.ardougneMantaCaught)
	api.OnCustomEvent("nightmare-zone:imbued", s.ardougneSalveImbued)
	api.OnCustomEvent("equipment:changed", s.ardougneEquipmentChanged)
	api.OnCustomEvent("sand-pit:filled", s.ardougneSandPitFilled)
	api.OnCustomEvent("door:toggle", s.ardougneDoorToggle)
	// Elite stage progress.
	api.OnCustomEvent("ardougne-elite:task-stage", s.ardougneStageEvent)
	api.OnCustomEvent("ardougne-elite:task-stage-query", s.ardougneStageQuery)
	api.OnCustomEvent("ardougne-elite:task-stage-clear", s.ardougneStageClear)
	api.OnCustomEvent("diary:task-completed", s.ardougneTaskCompleted)
	api.OnCustomEvent("diary:task-progressed", s.ardougneTaskProgressed)
	// Bert + Iban dialogue.
	api.OnNpcDialogueVariant(s.ardougneBertVariant)
	api.OnNpcDialogueVariant(s.ardougneIbanVariant)
	api.OnNpcDialogueCondition(s.ardougneBertCondition)
	api.OnNpcDialogueCondition(s.ardougneIbanCondition)
	api.OnCustomEvent("npc-dialogue:condition", s.ardougneBertConditionEvent)
	api.OnCustomEvent("npc-dialogue:action", s.ardougneBertDialogueAction)
	api.OnCustomEvent("npc-dialogue:action", s.ardougneIbanUpgrade)
	api.OnNpcInteraction("Bert", map[string]plugins.NpcInteractionHandler{
		"Sand": s.ardougneBertSandOption,
	})
	// Object content.
	api.OnBeforeObjectInteraction(s.ardougneCastleChest)
	api.OnObjectInteractionNamed("Door",
		map[string]plugins.ObjectInteractionHandler{
			"Pick-lock": s.ardougneYanillePickLock,
		})
	// Entry areas + lifecycle clears.
	api.RegisterArea(s.ardougneCampArea())
	api.RegisterArea(s.ardougneGuildArea())
	api.OnPlayerDeath(s.ardougneClearCampDeath)
	api.OnPlayerLogout(s.ardougneClearLogout)
	api.OnPlayerDisconnect(s.ardougneClearDisconnect)
	api.OnCombatHitResolved(s.ardougneHitResolved)
}

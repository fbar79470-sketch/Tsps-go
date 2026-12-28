package achievementdiaries

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Karamja task wiring (KaramjaDiary.AchievementDiaries.js +
// KaramjaDiaryFinish.AchievementDiaries.js). Fail-closed as in
// TS: the banana-tree, ferries:departed (Barnaby), Fight
// Pits/Cave, Tai Bwo Wannai favour, Shilo cart and Lady of the
// Waves listeners are wired but nothing produces their events
// yet; the Brimhaven stairs listener reads loc-teleports:arrived,
// whose only Go producer is the H.A.M. trapdoor; the charter
// listener reads the from-port slug, which Go's charter payload
// carries only inside an unexported struct (unreadable, so the
// task stays fail-closed until that payload exports it); palm
// leaves read ground-items:taken, but no Go palm picking or
// ground spawn produces them; Ket-Zek has no Go spawn. The
// Agility Arena ticket and gem-for-machete tasks have no TS
// listener here and stay unwired.
const (
	karamjaDiary = "karamja"

	karamjaBananaAttribute  = "karamja-diary:bananas-picked"
	karamjaSeaweedAttribute = "karamja-diary:seaweed-collected"
	karamjaPalmAttribute    = "karamja-diary:palm-leaves-collected"

	seaweedItemID       = 401
	goldOreItemID       = 444
	uncutRedTopazID     = 1629
	rawKarambwanID      = 3142
	cookedKarambwanID   = 3144
	mahoganyLogsID      = 6332
	natureRuneID        = 561
	cookedOomlieWrapID  = 2343
	fireCapeID          = 6570
	infernalCapeID      = 21295
	hornedGraahkNPCID   = 2909
	shiloSlayerMasterID = 5
	palmLeafItemID      = 2339
	brimhavenFruitPatch = 7964
	calquatPatchX       = 2795
	calquatPatchY       = 3100
)

var (
	antivenomIDs     = map[int]bool{12905: true, 12907: true, 12909: true, 12911: true}
	cookedSpiderIDs  = map[int]bool{6293: true, 6295: true, 6297: true, 6299: true, 6303: true}
	metalDragonNames = map[string]bool{
		"Bronze dragon": true, "Iron dragon": true, "Steel dragon": true,
	}
	brimhavenStairIDs = map[int]bool{21725: true, 21726: true}
)

// Karamja bounds (KaramjaDiary.AchievementDiaries.js), plane 0.
var (
	bananaPlantation   = area{2880, 2950, 3140, 3178, 0}
	bananaFishingSpots = area{2900, 2950, 3170, 3195, 0}
	northBrimhavenMine = area{2690, 2770, 3180, 3260, 0}
	brimhavenDock      = area{2760, 2785, 3215, 3240, 0}
	potholeDungeon     = area{2800, 2870, 9470, 9570, 0}
	shamanCaves        = area{2780, 2830, 9280, 9320, 0}
	brimhavenDungeon   = area{2600, 2700, 9400, 9500, 0}
	fightCaveBox       = area{2368, 2431, 5056, 5119, 0}
	morUlRekBox        = area{2368, 2559, 5056, 5183, 0}
	karamjaSquares     = [][4]int{{42, 44, 46, 47}, {42, 48, 45, 49}, {46, 49, 46, 49}, {42, 50, 44, 50}, {44, 51, 44, 51}}
)

func onKaramja(at game.Location) bool {
	x, y := at.X>>6, at.Y>>6
	for _, square := range karamjaSquares {
		if x >= square[0] && y >= square[1] && x <= square[2] && y <= square[3] {
			return true
		}
	}
	return false
}

// karamjaCount is Karamja's counter: capped at target (unlike
// Desert's reset), progress notified below it.
func (s *state) karamjaCount(player *game.Player, attribute, task string, target int) {
	total := attributeInt(player, attribute) + 1
	if total > target {
		player.SetAttribute(attribute, target)
	} else {
		player.SetAttribute(attribute, total)
	}
	if total >= target {
		s.completeDiaryTask(player, karamjaDiary, task)
	} else {
		s.notifyTaskProgress(player, karamjaDiary, task)
	}
}

// objectLocationOf reads a payload object's tile (the banana
// tree): a Location field, or the object's own Location().
func objectLocationOf(payload any) (game.Location, bool) {
	value, ok := payloadField(payload, "Object")
	if !ok || value == nil {
		return game.Location{}, false
	}
	if located, ok := value.(interface{ Location() game.Location }); ok {
		return located.Location(), true
	}
	return payloadLocation(value, "Location")
}

func (s *state) karamjaBananaPicked(payload any) {
	player := payloadPlayer(payload)
	at, ok := objectLocationOf(payload)
	if player == nil || player.PrivateArea() != nil || !ok ||
		!inside(at, bananaPlantation) {
		return
	}
	s.karamjaCount(player, karamjaBananaAttribute,
		"pick-5-bananas-from-the-plantation-located-east", 5)
}

func (s *state) karamjaSeaweedTaken(payload any) {
	player := payloadPlayer(payload)
	source, _ := payloadString(payload, "Source")
	itemID, _ := payloadInt(payload, "ItemID")
	amount, _ := payloadInt(payload, "Amount")
	at, ok := groundItemPosition(payload)
	if player == nil || player.PrivateArea() != nil ||
		(source != "pickup" && source != "telegrab") ||
		itemID != seaweedItemID || amount <= 0 || !ok || !onKaramja(at) {
		return
	}
	s.karamjaCount(player, karamjaSeaweedAttribute,
		"collect-5-seaweed-from-anywhere-on-karamja", 5)
}

func (s *state) karamjaMined(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player == nil {
		return
	}
	if itemID == goldOreItemID && inside(player.Location(), northBrimhavenMine) {
		s.completeDiaryTask(player, karamjaDiary, "mine-some-gold-from-the-rocks-on-the-north-west")
	}
	if itemID == uncutRedTopazID {
		s.completeDiaryTask(player, karamjaDiary, "mine-a-red-topaz-from-a-gem-rock")
	}
}

func (s *state) karamjaCaught(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player == nil {
		return
	}
	if itemID == rawKarambwanID {
		s.completeDiaryTask(player, karamjaDiary, "catch-a-karambwan")
	}
	if inside(player.Location(), bananaFishingSpots) {
		s.completeDiaryTask(player, karamjaDiary, "use-the-fishing-spots-north-of-the-banana-planta")
	}
}

func (s *state) karamjaCooked(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player == nil {
		return
	}
	if cookedSpiderIDs[itemID] {
		s.completeDiaryTask(player, karamjaDiary, "cook-a-spider-on-a-stick")
	}
	if itemID == cookedKarambwanID {
		s.completeDiaryTask(player, karamjaDiary, "cook-a-karambwan-thoroughly")
	}
}

func (s *state) karamjaChopped(payload any) {
	player := payloadPlayer(payload)
	logID, _ := payloadInt(payload, "LogID")
	if player == nil {
		return
	}
	if logID == teakLogsID {
		s.completeDiaryTask(player, karamjaDiary, "cut-a-log-from-a-teak-tree")
	}
	if logID == mahoganyLogsID {
		s.completeDiaryTask(player, karamjaDiary, "cut-a-log-from-a-mahogany-tree")
	}
}

func (s *state) karamjaRunecrafted(payload any) {
	player := payloadPlayer(payload)
	runeID, _ := payloadInt(payload, "RuneID")
	if player == nil || runeID != natureRuneID {
		return
	}
	s.completeDiaryTask(player, karamjaDiary, "craft-some-nature-runes-from-essence")
	rolls, _ := payloadInt(payload, "Rolls")
	amountPerEssence, _ := payloadInt(payload, "AmountPerEssence")
	bonusRunes, _ := payloadInt(payload, "BonusRunes")
	if rolls*amountPerEssence+bonusRunes >= 56 {
		s.completeDiaryTask(player, karamjaDiary, "craft-56-nature-runes-simultaneously-from-essenc")
	}
}

func (s *state) karamjaMixed(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && antivenomIDs[itemID] &&
		inside(player.Location(), northBrimhavenMine) {
		s.completeDiaryTask(player, karamjaDiary, "create-an-antivenom-potion-whilst-standing-in-th")
	}
}

func (s *state) karamjaEaten(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && itemID == cookedOomlieWrapID {
		s.completeDiaryTask(player, karamjaDiary, "eat-an-oomlie-wrap")
	}
}

func (s *state) karamjaEquipmentChanged(payload any) {
	player := payloadPlayer(payload)
	if player == nil {
		return
	}
	cape := player.Equipment().Get(game.CapeSlot).ID()
	if (cape == fireCapeID || cape == infernalCapeID) &&
		inside(player.Location(), morUlRekBox) {
		s.completeDiaryTask(player, karamjaDiary, "equip-a-fire-cape-or-infernal-cape-in-mor-ul-rek")
	}
}

func (s *state) karamjaTrapped(payload any) {
	player := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "NpcId")
	if player != nil && npcID == hornedGraahkNPCID {
		s.completeDiaryTask(player, karamjaDiary, "trap-a-horned-graahk")
	}
}

func (s *state) karamjaSlayerAssigned(payload any) {
	player := payloadPlayer(payload)
	master, ok := payloadInt(payload, "Master")
	if player != nil && ok && master == shiloSlayerMasterID {
		s.completeDiaryTask(player, karamjaDiary, "be-assigned-a-slayer-task-by-the-slayer-master-i")
	}
}

func (s *state) karamjaNpcDeath(event *plugins.NpcDeathEvent) {
	killer, npc := event.Killer, event.NPC
	if killer == nil || npc == nil {
		return
	}
	at := npc.Location()
	name := npcDefinitionName(npc)
	switch {
	case name == "Jogre" && inside(at, potholeDungeon):
		s.completeDiaryTask(killer, karamjaDiary, "kill-a-jogre-in-the-pothole-dungeon")
	case name == "Death wing" && inside(at, shamanCaves):
		s.completeDiaryTask(killer, karamjaDiary, "kill-a-deathwing-in-the-dungeon-under-the-kharaz")
	case metalDragonNames[name] && inside(at, brimhavenDungeon):
		s.completeDiaryTask(killer, karamjaDiary, "kill-a-metal-dragon-in-brimhaven-dungeon")
	case name == "Ket-Zek" && inside(at, fightCaveBox):
		s.completeDiaryTask(killer, karamjaDiary, "successfully-kill-a-ket-zek-in-the-fight-caves")
	}
}

func (s *state) karamjaObstacle(payload any) {
	player := payloadPlayer(payload)
	shortcut, _ := payloadString(payload, "Shortcut")
	method, _ := payloadString(payload, "Method")
	if player == nil {
		return
	}
	switch {
	case shortcut == "Rock slide (Cairn Isle, heading east)" ||
		shortcut == "Rock slide (Cairn Isle, heading west)":
		s.completeDiaryTask(player, karamjaDiary, "explore-cairn-island-to-the-west-of-karamja")
	case shortcut == "Ropeswing (Moss Giant Island, to the island)":
		s.completeDiaryTask(player, karamjaDiary, "use-the-rope-swing-to-travel-to-the-small-island")
	case shortcut == "Strong Tree (Karamja)" && method == "grapple":
		s.completeDiaryTask(player, karamjaDiary, "use-the-crossbow-shortcut-south-of-the-volcano")
	case shortcut == "Stepping stones (Western Brimhaven Dungeon)":
		s.completeDiaryTask(player, karamjaDiary, "cross-the-lava-using-the-stepping-stones-within")
	}
}

func (s *state) karamjaFerriedDeparted(payload any) {
	player := payloadPlayer(payload)
	route, _ := payloadString(payload, "Route")
	from, ok := payloadLocation(payload, "From")
	if player != nil && route == "barnaby-ardougne" && ok &&
		inside(from, brimhavenDock) {
		s.completeDiaryTask(player, karamjaDiary, "travel-to-ardougne-via-the-port-near-brimhaven")
	}
}

func (s *state) karamjaGlided(payload any) {
	player := payloadPlayer(payload)
	// Go's ArrivedEvent carries the destination index directly
	// (TS destination.index); 1 is Gandius, Karamja.
	destination, ok := payloadInt(payload, "Destination")
	if player != nil && ok && destination == 1 {
		s.completeDiaryTask(player, karamjaDiary, "use-the-gnome-glider-to-travel-to-karamja")
	}
}

func (s *state) karamjaChartered(payload any) {
	player := payloadPlayer(payload)
	from, _ := payloadField(payload, "From")
	slug, _ := payloadString(from, "Slug")
	if slug == "" {
		slug, _ = payloadString(payload, "From")
	}
	if player != nil && slug == "shipyard" {
		s.completeDiaryTask(player, karamjaDiary, "charter-a-ship-from-the-shipyard-in-the-far-east")
	}
}

func (s *state) karamjaFightEntered(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.completeDiaryTask(player, karamjaDiary, "attempt-the-tzhaar-fight-pits-or-fight-cave")
	}
}

func (s *state) karamjaFightChampion(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.completeDiaryTask(player, karamjaDiary, "become-the-champion-of-the-fight-pits")
	}
}

func (s *state) karamjaTaiBwoFavour(payload any) {
	player := payloadPlayer(payload)
	percentage, _ := payloadInt(payload, "Percentage")
	if player != nil && percentage >= 100 {
		s.completeDiaryTask(player, karamjaDiary, "earn-100-favour-in-the-village-of-tai-bwo-wannai")
	}
}

// KaramjaDiaryFinish.

func (s *state) karamjaFerriedArrived(payload any) {
	player := payloadPlayer(payload)
	route, _ := payloadString(payload, "Route")
	if player != nil && (route == "musa-point-port-sarim" || route == "pandemonium-port-sarim") {
		s.completeDiaryTask(player, karamjaDiary, "travel-to-port-sarim-via-the-dock-east-of-musa-p")
	}
}

func (s *state) karamjaWallDiscovered(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.completeDiaryTask(player, karamjaDiary, "discover-hidden-wall-in-the-dungeon-below-the-vo")
	}
}

func (s *state) karamjaCrandorVisited(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.completeDiaryTask(player, karamjaDiary, "visit-the-isle-of-crandor-via-the-dungeon-below")
	}
}

func (s *state) karamjaCartArrived(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.completeDiaryTask(player, karamjaDiary, "use-vigroy-and-hajedy-s-cart-service")
	}
}

func (s *state) karamjaLadySailed(payload any) {
	player := payloadPlayer(payload)
	destination, _ := payloadString(payload, "Destination")
	if player != nil && destination == "port-khazard" {
		s.completeDiaryTask(player, karamjaDiary, "charter-the-lady-of-the-waves-from-cairn-isle-to")
	}
}

func (s *state) karamjaPalmTaken(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && itemID == palmLeafItemID {
		s.karamjaCount(player, karamjaPalmAttribute, "collect-5-palm-leaves", 5)
	}
}

func (s *state) karamjaVinesCut(payload any) {
	player := payloadPlayer(payload)
	vine, _ := payloadString(payload, "Vine")
	inward, _ := payloadBool(payload, "Inward")
	if player != nil && inward && vine == "karam_dungeon_vineblocking1" {
		s.completeDiaryTask(player, karamjaDiary, "chop-the-vines-to-gain-deeper-access-to-brimhave")
	}
}

func (s *state) karamjaStairsArrived(payload any) {
	player := payloadPlayer(payload)
	objectID, _ := payloadInt(payload, "ObjectID")
	if player != nil && brimhavenStairIDs[objectID] {
		s.completeDiaryTask(player, karamjaDiary, "climb-the-stairs-within-brimhaven-dungeon")
	}
}

func (s *state) karamjaHealthChecked(payload any) {
	player := payloadPlayer(payload)
	crop, _ := payloadString(payload, "Crop")
	kind, _ := payloadString(payload, "Type")
	patch, ok := payloadField(payload, "Patch")
	if player == nil || !ok || patch == nil {
		return
	}
	patchID, _ := payloadInt(patch, "ID")
	x, _ := payloadInt(patch, "X")
	y, _ := payloadInt(patch, "Y")
	if patchID == brimhavenFruitPatch {
		if kind == "FRUIT_TREE" {
			s.completeDiaryTask(player, karamjaDiary, "grow-a-healthy-fruit-tree-in-the-patch-near-brim")
		}
		if crop == "PALM" {
			s.completeDiaryTask(player, karamjaDiary, "check-the-health-of-a-palm-tree-in-brimhaven")
		}
	}
	if kind == "CALQUAT" && x == calquatPatchX && y == calquatPatchY {
		s.completeDiaryTask(player, karamjaDiary, "check-the-health-of-your-calquat-tree-patch")
	}
}

// registerKaramja wires the Karamja + Finish listeners.
func (s *state) registerKaramja(api *plugins.Api) {
	api.PersistAttribute(karamjaBananaAttribute, 0)
	api.PersistAttribute(karamjaSeaweedAttribute, 0)
	api.PersistAttribute(karamjaPalmAttribute, 0)
	api.OnCustomEvent("banana-tree:picked", s.karamjaBananaPicked)
	api.OnCustomEvent("ground-items:taken", s.karamjaSeaweedTaken)
	api.OnCustomEvent("ground-items:taken", s.karamjaPalmTaken)
	api.OnCustomEvent("mining:success", s.karamjaMined)
	api.OnCustomEvent("fishing:success", s.karamjaCaught)
	api.OnCustomEvent("cooking:success", s.karamjaCooked)
	api.OnCustomEvent("woodcutting:success", s.karamjaChopped)
	api.OnCustomEvent("runecrafting:success", s.karamjaRunecrafted)
	api.OnCustomEvent("herblore:made", s.karamjaMixed)
	api.OnCustomEvent("food:eaten", s.karamjaEaten)
	api.OnCustomEvent("equipment:changed", s.karamjaEquipmentChanged)
	api.OnCustomEvent("hunter:success", s.karamjaTrapped)
	api.OnCustomEvent("slayer:task-assigned", s.karamjaSlayerAssigned)
	api.OnCustomEvent("agility:obstacle", s.karamjaObstacle)
	api.OnCustomEvent("ferries:departed", s.karamjaFerriedDeparted)
	api.OnCustomEvent("ferries:arrived", s.karamjaFerriedArrived)
	api.OnCustomEvent("gnome-gliders:arrived", s.karamjaGlided)
	api.OnCustomEvent("charter-ships:arrived", s.karamjaChartered)
	api.OnCustomEvent("fight-pits:entered", s.karamjaFightEntered)
	api.OnCustomEvent("fight-caves:entered", s.karamjaFightEntered)
	api.OnCustomEvent("fight-pits:champion", s.karamjaFightChampion)
	api.OnCustomEvent("tai-bwo-wannai-cleanup:favour-gained", s.karamjaTaiBwoFavour)
	api.OnCustomEvent("dragon-slayer:crandor-wall", s.karamjaWallDiscovered)
	api.OnCustomEvent("dragon-slayer:crandor-visited", s.karamjaCrandorVisited)
	api.OnCustomEvent("shilo-cart:arrived", s.karamjaCartArrived)
	api.OnCustomEvent("lady-of-the-waves:sailed", s.karamjaLadySailed)
	api.OnCustomEvent("brimhaven-dungeon:vines-cut", s.karamjaVinesCut)
	api.OnCustomEvent("loc-teleports:arrived", s.karamjaStairsArrived)
	api.OnCustomEvent("farming:check-health", s.karamjaHealthChecked)
	api.OnNpcDeath(s.karamjaNpcDeath)
}

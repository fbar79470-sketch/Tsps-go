package achievementdiaries

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Morytania task wiring (Morytania.AchievementDiaries.js +
// MorytaniaActivities.AchievementDiaries.js). Fail-closed as
// in TS: the Trouble Brewing and shade-cremation listeners are
// wired but nothing produces their events yet. Already
// credited elsewhere in Go: Canifis lap (Agility). No TS
// listener here and no Go producer: Dragontooth Isle travel,
// Temple Trek hard companion.
const (
	morytaniaDiary = "morytania"

	morytaniaMahoganyAttribute = "morytania-diary:mahogany-chopped"

	mazchnaMasterID       = 2
	portPhasmatysRangeID  = 16641
	portPhasmatysFurnaceX = 3688
	portPhasmatysFurnaceY = 3478
	canifisMushroomPatch  = 8337
	morytaniaFlowerPatch  = 7850
	morytaniaHerbPatch    = 8153
	harmonyAllotmentPatch = 21950
	thinSnailMeatID       = 3369
	swampLizardNPCID      = 2906
	barkItemID            = 3239
	steelCannonballID     = 2
	mithrilOreID          = 447
	blackDhideBodyID      = 2503
	wolfbaneID            = 2952
	wolfbane2ID           = 16502
	rawSharkID            = 383
)

var (
	guthixBalanceIDs = map[int]bool{7660: true, 7662: true, 7664: true, 7666: true}
	barrowsSetNames  = []string{"Ahrim's", "Dharok's", "Guthan's", "Karil's", "Torag's", "Verac's"}
	humanWerewolves  = map[string]bool{
		"Boris": true, "Imre": true, "Yuri": true, "Joseph": true,
		"Nikolai": true, "Eduard": true, "Lev": true, "Georgy": true,
		"Svetlana": true, "Irina": true, "Alexis": true, "Milla": true,
		"Galina": true, "Sofiya": true, "Ksenia": true, "Yadviga": true,
		"Nikita": true, "Vera": true, "Zoja": true, "Liliya": true,
	}
)

// Morytania bounds (Morytania.AchievementDiaries.js +
// MorytaniaActivities.AchievementDiaries.js).
var (
	mortMyreSwamp   = area{3380, 3590, 3310, 3457, 0}
	canifisBank     = area{3504, 3515, 3474, 3490, -1}
	slayerTowerLow  = area{3400, 3450, 3530, 3580, -1}
	slayerTowerHigh = area{3400, 3450, 9930, 9980, -1}
	braindeathBox   = area{2100, 2200, 5050, 5150, -1}
	mosLeHarmless   = area{3650, 3800, 2930, 3070, -1}
	abandonedMine   = area{3020, 3060, 9700, 9750, -1}
	burghDeRottBox  = area{3460, 3550, 3150, 3225, 0}
	morytaniaBoxes  = []area{
		{3350, 3760, 3150, 3620, 0},
		{3650, 3820, 2930, 3080, 0},
		{3780, 3840, 2820, 2910, 0},
		{2100, 2250, 5050, 5150, 0},
	}
)

func inSlayerTower(at game.Location) bool {
	return insideAnyPlane(at, slayerTowerLow) || insideAnyPlane(at, slayerTowerHigh)
}

func inMorytania(at game.Location, anyFloor bool) bool {
	for _, box := range morytaniaBoxes {
		if anyFloor {
			box.z = -1
		}
		if insideAnyPlane(at, box) {
			return true
		}
	}
	return false
}

func (s *state) morytaniaCooked(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	objectID, _ := payloadInt(payload, "ObjectID")
	if player != nil && itemID == thinSnailMeatID && objectID == portPhasmatysRangeID {
		s.completeDiaryTask(player, morytaniaDiary, "cook-a-thin-snail-on-the-port-phasmatys-range")
	}
}

func (s *state) morytaniaAssigned(payload any) {
	player := payloadPlayer(payload)
	master, ok := payloadInt(payload, "Master")
	if player != nil && ok && master == mazchnaMasterID {
		s.completeDiaryTask(player, morytaniaDiary, "get-a-slayer-task-from-the-slayer-master-in-cani")
	}
}

func (s *state) morytaniaTanned(payload any) {
	player := payloadPlayer(payload)
	tanner, _ := payloadString(payload, "Tanner")
	if player != nil && tanner == "Sbott" {
		s.completeDiaryTask(player, morytaniaDiary, "have-sbott-in-canifis-tan-something-for-you")
	}
}

func (s *state) morytaniaWorshipped(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.completeDiaryTask(player, morytaniaDiary, "offer-some-bonemeal-at-the-ectofuntus")
	}
}

func (s *state) morytaniaSwampEntered(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.completeDiaryTask(player, morytaniaDiary, "enter-mort-myre-swamp")
	}
}

func (s *state) morytaniaMapSquare(event *plugins.PlayerMapSquareChangeEvent) {
	if event != nil && event.Player != nil && inside(event.Location, mortMyreSwamp) {
		s.completeDiaryTask(event.Player, morytaniaDiary, "enter-mort-myre-swamp")
	}
}

func (s *state) morytaniaLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil &&
		inside(event.Player.Location(), mortMyreSwamp) {
		s.completeDiaryTask(event.Player, morytaniaDiary, "enter-mort-myre-swamp")
	}
}

func patchIDOf(payload any) (int, bool) {
	patch, ok := payloadField(payload, "Patch")
	if !ok || patch == nil {
		return 0, false
	}
	id, ok := payloadInt(patch, "ID")
	return id, ok
}

func (s *state) morytaniaScarecrow(payload any) {
	player := payloadPlayer(payload)
	patchID, ok := patchIDOf(payload)
	if player != nil && ok && patchID == morytaniaFlowerPatch {
		s.completeDiaryTask(player, morytaniaDiary, "place-a-scarecrow-in-the-morytania-flower-patch")
	}
}

func (s *state) morytaniaNatureAltar(payload any) {
	player := payloadPlayer(payload)
	if player == nil {
		return
	}
	s.completeDiaryTask(player, morytaniaDiary, "restore-your-prayer-points-at-the-nature-altar")
	if game.PrayerActive(&player.Mobile, game.PrayerPiety) {
		s.completeDiaryTask(player, morytaniaDiary, "pray-at-the-altar-of-nature-with-piety-activated")
	}
}

func (s *state) morytaniaHunted(payload any) {
	player := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "NpcId")
	method, _ := payloadString(payload, "Method")
	if player != nil && method == "swamp" && npcID == swampLizardNPCID {
		s.completeDiaryTask(player, morytaniaDiary, "catch-a-swamp-lizard")
	}
}

func (s *state) morytaniaChopped(payload any) {
	player := payloadPlayer(payload)
	logID, _ := payloadInt(payload, "LogID")
	logAmount, _ := payloadInt(payload, "LogAmount")
	if player == nil || logAmount == 0 {
		return
	}
	if logID == barkItemID {
		s.completeDiaryTask(player, morytaniaDiary, "obtain-some-bark-from-a-hollow-tree")
	}
	if logID == mahoganyLogsID && insideAnyPlane(player.Location(), mosLeHarmless) &&
		!attributeBool(player, morytaniaMahoganyAttribute) {
		player.SetAttribute(morytaniaMahoganyAttribute, true)
		s.notifyTaskProgress(player, morytaniaDiary, "chop-and-burn-some-mahogany-logs-on-mos-le-harml")
	}
}

func (s *state) morytaniaBurned(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player == nil || itemID != mahoganyLogsID ||
		!insideAnyPlane(player.Location(), mosLeHarmless) ||
		!attributeBool(player, morytaniaMahoganyAttribute) {
		return
	}
	player.SetAttribute(morytaniaMahoganyAttribute, false)
	s.completeDiaryTask(player, morytaniaDiary, "chop-and-burn-some-mahogany-logs-on-mos-le-harml")
}

func (s *state) morytaniaSmithed(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && itemID == steelCannonballID &&
		nearTile(player.Location(), portPhasmatysFurnaceX, portPhasmatysFurnaceY, 4) {
		s.completeDiaryTask(player, morytaniaDiary, "make-a-batch-of-steel-cannonballs-at-the-port-ph")
	}
}

func (s *state) morytaniaEctophial(payload any) {
	player := payloadPlayer(payload)
	if player == nil {
		return
	}
	at := player.Location()
	if at.Z == 0 && at.Y == 3522 && at.X >= 3658 && at.X <= 3661 {
		s.completeDiaryTask(player, morytaniaDiary, "use-an-ectophial-to-return-to-port-phasmatys")
	}
}

func (s *state) morytaniaHousePortal(payload any) {
	player := payloadPlayer(payload)
	destination, _ := payloadString(payload, "Destination")
	if player != nil && (destination == "kharyrll teleport" || destination == "kharyrll") {
		s.completeDiaryTask(player, morytaniaDiary, "enter-the-kharyrll-portal-in-your-poh")
	}
}

func (s *state) morytaniaObstacle(payload any) {
	player := payloadPlayer(payload)
	shortcut, _ := payloadString(payload, "Shortcut")
	at, ok := payloadLocation(payload, "Location")
	if player == nil {
		return
	}
	if shortcut == "Spikey chain (Slayer Tower)" && ok && at.X == 3447 && at.Y == 3576 {
		s.completeDiaryTask(player, morytaniaDiary, "climb-the-advanced-spike-chain-within-slayer-tow")
	}
	if shortcut == "Rocks (Mort Myre, down)" {
		s.completeDiaryTask(player, morytaniaDiary, "use-the-shortcut-to-get-to-the-bridge-over-the-s")
	}
}

func (s *state) morytaniaHarvested(payload any) {
	player := payloadPlayer(payload)
	crop, _ := payloadString(payload, "Crop")
	patchID, ok := patchIDOf(payload)
	if player == nil || !ok {
		return
	}
	if crop == "WATERMELON" && patchID == harmonyAllotmentPatch {
		s.completeDiaryTask(player, morytaniaDiary, "harvest-some-watermelon-from-the-allotment-patch")
	}
	if crop == "MUSHROOM" && patchID == canifisMushroomPatch {
		s.completeDiaryTask(player, morytaniaDiary, "harvest-some-bittercap-mushrooms-from-the-patch")
	}
}

func (s *state) morytaniaFertilized(payload any) {
	player := payloadPlayer(payload)
	spell, _ := payloadString(payload, "Spell")
	patchID, ok := patchIDOf(payload)
	if player != nil && spell == "fertile soil" && ok && patchID == morytaniaHerbPatch {
		s.completeDiaryTask(player, morytaniaDiary, "fertilize-the-morytania-herb-patch-using-lunar-m")
	}
}

func (s *state) morytaniaMined(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && itemID == mithrilOreID &&
		insideAnyPlane(player.Location(), abandonedMine) {
		s.completeDiaryTask(player, morytaniaDiary, "mine-some-mithril-ore-in-the-abandoned-mine")
	}
}

func (s *state) morytaniaCremated(payload any) {
	player := payloadPlayer(payload)
	wood, _ := payloadString(payload, "Wood")
	if player != nil && (wood == "magic" || wood == "redwood") {
		s.completeDiaryTask(player, morytaniaDiary, "cremate-any-shade-remains-on-a-magic-or-redwood")
	}
}

func (s *state) morytaniaCrafted(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && itemID == blackDhideBodyID &&
		insideAnyPlane(player.Location(), canifisBank) {
		s.completeDiaryTask(player, morytaniaDiary, "craft-a-black-dragonhide-body-in-canifis-bank")
	}
}

func fullBarrowsSet(player *game.Player) bool {
	names := []string{}
	for slot := 0; slot < game.EquipmentCapacity; slot++ {
		id := player.Equipment().Get(slot).ID()
		if id > 0 {
			names = append(names, player.ItemName(id))
		}
	}
	for _, set := range barrowsSetNames {
		count := 0
		for _, name := range names {
			if strings.HasPrefix(name, set) {
				count++
			}
		}
		if count >= 4 {
			return true
		}
	}
	return false
}

func (s *state) morytaniaBarrowsChest(payload any) {
	player := payloadPlayer(payload)
	if player != nil && fullBarrowsSet(player) {
		s.completeDiaryTask(player, morytaniaDiary, "loot-the-barrows-chest-while-wearing-any-complet")
	}
}

func (s *state) morytaniaNpcDeath(event *plugins.NpcDeathEvent) {
	killer, npc := event.Killer, event.NPC
	if killer == nil || npc == nil {
		return
	}
	at := npc.Location()
	switch name := npcDefinitionName(npc); {
	case name == "Banshee" && inSlayerTower(at):
		s.completeDiaryTask(killer, morytaniaDiary, "kill-a-banshee-in-the-slayer-tower")
	case name == "Ghoul":
		s.completeDiaryTask(killer, morytaniaDiary, "kill-a-ghoul")
	case name == "Terror dog":
		s.completeDiaryTask(killer, morytaniaDiary, "kill-a-terror-dog")
	case name == "Fever spider" && insideAnyPlane(at, braindeathBox):
		s.completeDiaryTask(killer, morytaniaDiary, "kill-a-fever-spider-on-braindeath-island")
	case name == "Cave horror":
		s.completeDiaryTask(killer, morytaniaDiary, "kill-a-cave-horror")
	case name == "Abyssal demon" && inSlayerTower(at):
		s.completeDiaryTask(killer, morytaniaDiary, "kill-an-abyssal-demon-in-the-slayer-tower")
	default:
		if humanWerewolves[name] {
			weapon := killer.Equipment().Get(game.WeaponSlot).ID()
			if weapon == wolfbaneID || weapon == wolfbane2ID {
				s.completeDiaryTask(killer, morytaniaDiary, "kill-a-werewolf-in-its-human-form-using-the-wolf")
			}
		}
	}
}

// MorytaniaActivities.

func (s *state) morytaniaProduced(payload any) {
	player := payloadPlayer(payload)
	skill, _ := payloadInt(payload, "Skill")
	kind, _ := payloadString(payload, "Kind")
	if player == nil || skill != game.SkillCrafting || kind != "snelms" {
		return
	}
	at := player.Location()
	if inMorytania(at, false) && !inside(at, mortMyreSwamp) {
		s.completeDiaryTask(player, morytaniaDiary, "craft-any-snelm-from-scratch-in-morytania")
	}
}

func (s *state) morytaniaTroubleBrewing(payload any) {
	if player := payloadPlayer(payload); player != nil {
		s.completeDiaryTask(player, morytaniaDiary, "complete-a-game-of-trouble-brewing")
	}
}

func (s *state) morytaniaSwampBoaty(payload any) {
	player := payloadPlayer(payload)
	from, _ := payloadString(payload, "From")
	if player != nil && from == "hollows" {
		s.completeDiaryTask(player, morytaniaDiary, "board-the-swampy-boat-at-the-hollows")
	}
}

func (s *state) morytaniaMixed(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if player != nil && guthixBalanceIDs[itemID] &&
		inMorytania(player.Location(), true) {
		s.completeDiaryTask(player, morytaniaDiary, "mix-a-guthix-balance-potion-while-in-morytania")
	}
}

func (s *state) morytaniaFished(payload any) {
	player := payloadPlayer(payload)
	skill, _ := payloadInt(payload, "Skill")
	itemID, _ := payloadInt(payload, "ItemID")
	barehand, _ := payloadBool(payload, "Barehand")
	if player != nil && skill == game.SkillFishing && itemID == rawSharkID &&
		barehand && inside(player.Location(), burghDeRottBox) {
		s.completeDiaryTask(player, morytaniaDiary, "catch-a-shark-in-burgh-de-rott-with-your-bare-ha")
	}
}

// registerMorytania wires the Morytania + Activities listeners.
func (s *state) registerMorytania(api *plugins.Api) {
	api.PersistAttribute(morytaniaMahoganyAttribute, false)
	api.OnCustomEvent("cooking:success", s.morytaniaCooked)
	api.OnCustomEvent("slayer:task-assigned", s.morytaniaAssigned)
	api.OnCustomEvent("tanning:done", s.morytaniaTanned)
	api.OnCustomEvent("ectofuntus:worshipped", s.morytaniaWorshipped)
	api.OnCustomEvent("mort-myre:entered", s.morytaniaSwampEntered)
	api.OnCustomEvent("farming:scarecrow", s.morytaniaScarecrow)
	api.OnCustomEvent("farming:spell-fertilized", s.morytaniaFertilized)
	api.OnCustomEvent("farming:harvested", s.morytaniaHarvested)
	api.OnCustomEvent("hunter:success", s.morytaniaHunted)
	api.OnCustomEvent("woodcutting:success", s.morytaniaChopped)
	api.OnCustomEvent("firemaking:success", s.morytaniaBurned)
	api.OnCustomEvent("smithing:success", s.morytaniaSmithed)
	api.OnCustomEvent("ectophial:arrived", s.morytaniaEctophial)
	api.OnCustomEvent("construction:portal", s.morytaniaHousePortal)
	api.OnCustomEvent("agility:obstacle", s.morytaniaObstacle)
	api.OnCustomEvent("mining:success", s.morytaniaMined)
	api.OnCustomEvent("shades-of-mortton:cremated", s.morytaniaCremated)
	api.OnCustomEvent("crafting:made", s.morytaniaCrafted)
	api.OnCustomEvent("barrows:chest-looted", s.morytaniaBarrowsChest)
	api.OnCustomEvent("altar:nature", s.morytaniaNatureAltar)
	api.OnCustomEvent("skills:produced", s.morytaniaProduced)
	api.OnCustomEvent("trouble-brewing:completed", s.morytaniaTroubleBrewing)
	api.OnCustomEvent("transport:swamp-boaty", s.morytaniaSwampBoaty)
	api.OnCustomEvent("herblore:made", s.morytaniaMixed)
	api.OnCustomEvent("fishing:success", s.morytaniaFished)
	api.OnPlayerMapSquareChange(s.morytaniaMapSquare)
	api.OnPlayerLogin(s.morytaniaLogin)
	api.OnNpcDeath(s.morytaniaNpcDeath)
}

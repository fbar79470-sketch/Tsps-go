package achievementdiaries

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Western Provinces task wiring
// (WesternProvincesDiary.AchievementDiaries.js). Fail-closed
// as in TS: the eagle-transport, chompy-hat, gnome-restaurant
// and crystal-saw listeners are wired but nothing produces
// their events yet, and no Go Zulrah kill emits
// combat-achievements:kill. Already credited elsewhere in Go:
// Gnome Stronghold + Ape Atoll laps (Agility), oak shortbow +
// magic longbow (Fletching diaries). No TS listener here and
// no Go producer: Gnomeball goal.
//
// Go seams: mining reads mining:success's Location (the rock's
// tile, as TS reads the staged attempt's object) instead of
// staging mining:attempt; the glider reads Go's destination
// index (5 = Lemantolly Undri, Feldip Hills; TS reads
// destination.area, also accepted); the chop-then-burn reset
// reads diary:task-completed (Go's newly-completed emit) where
// TS reads diary:task's `completed` answer.
const (
	westernDiary = "western"

	westernMonkfishAttribute    = "achievement-diaries:western-monkfish-caught"
	westernTeakAttribute        = "achievement-diaries:western-teak-chopped"
	westernMahoganyAttribute    = "achievement-diaries:western-mahogany-chopped"
	westernCopperLongtailNPCID  = 5552
	westernSpinedLarupiaNPCID   = 2908
	westernDashingKebbitNPCID   = 5533
	westernAdamantiteOreID      = 449
	westernRawBassID            = 363
	westernRawMonkfishID        = 7944
	westernMonkfishID           = 7946
	westernChocolateBombID      = 2185
	westernSwampToadID          = 2150
	westernLemantollyUndriDest  = 5
	westernLletyaPalmPatchX     = 2346
	westernLletyaPalmPatchY     = 3161
	westernPrissyTreePatchX     = 2435
	westernPrissyTreePatchY     = 3414
	westernGrandTreeRangeX      = 2482
	westernGrandTreeRangeY      = 3479
	westernGrandTreeRangeZ      = 1
	westernGrandTreeRangeRadius = 6
)

// Western bounds (WesternProvincesDiary.AchievementDiaries.js),
// plane 0.
var (
	westernPiscatorisHunterBox = area{2295, 2350, 3575, 3610, 0}
	westernFeldipHunterBox     = area{2535, 2580, 2875, 2915, 0}
	westernPiscatorisFalconry  = area{2360, 2400, 3570, 3595, 0}
	westernTerrorbirdEnclosure = area{2365, 2390, 3425, 3450, 0}
	westernApeAtollBox         = area{2650, 2800, 2650, 2800, 0}
	westernPiscatorisColony    = area{2290, 2370, 3680, 3720, 0}
	westernSwampToadPen        = area{2400, 2435, 3500, 3525, 0}
	westernPiscatorisMine      = area{2332, 2345, 3634, 3646, 0}
	westernGrandTreeMine       = area{2482, 2497, 9902, 9916, 0}
	westernIsafdarMine         = area{2272, 2286, 3152, 3166, 0}
	westernThermonuclearRoom   = area{2351, 2378, 9438, 9461, 0}
	westernApeAtollTeleportBox = area{2790, 2802, 2792, 2804, 0}
	westernFeldipEagleLanding  = game.Location{X: 2520, Y: 9325, Z: 0}
	westernVoidHelmPrefixes    = []string{"void melee helm", "void ranger helm", "void mage helm"}
	westernVoidTopPrefixes     = []string{"void top", "void knight top", "elite void top", "elite void knight top"}
	westernVoidRobePrefixes    = []string{"void robe", "void knight robe", "elite void robe", "elite void knight robe"}
	westernVoidGlovesPrefix    = "void knight gloves"
)

// westernActive is TS active(): registered, alive, not dying
// (no private-area check, as in TS).
func westernActive(player *game.Player) bool {
	return player != nil && player.IsRegistered() &&
		hitpoints(player) > 0 && !player.IsDying()
}

func (s *state) westernHunted(payload any) {
	player := payloadPlayer(payload)
	if !westernActive(player) {
		return
	}
	npcID, _ := payloadInt(payload, "NpcId")
	at := player.Location()
	switch {
	case npcID == westernCopperLongtailNPCID && inside(at, westernPiscatorisHunterBox):
		s.completeDiaryTask(player, westernDiary, "catch-a-copper-longtail")
	case npcID == westernSpinedLarupiaNPCID && inside(at, westernFeldipHunterBox):
		s.completeDiaryTask(player, westernDiary, "trap-a-spined-larupia")
	case npcID == westernDashingKebbitNPCID && inside(at, westernPiscatorisFalconry):
		s.completeDiaryTask(player, westernDiary, "catch-a-dashing-kebbit")
	}
}

func (s *state) westernPestControlWon(payload any) {
	player := payloadPlayer(payload)
	if !westernActive(player) {
		return
	}
	boat, _ := payloadString(payload, "Boat")
	switch boat {
	case "novice":
		s.completeDiaryTask(player, westernDiary, "complete-a-novice-game-of-pest-control")
	case "intermediate":
		s.completeDiaryTask(player, westernDiary, "complete-an-intermediate-game-of-pest-control")
	case "veteran":
		s.completeDiaryTask(player, westernDiary, "complete-a-veteran-game-of-pest-control")
	}
}

func (s *state) westernMinigameTeleported(payload any) {
	player := payloadPlayer(payload)
	minigame, _ := payloadString(payload, "Minigame")
	if westernActive(player) && minigame == "Pest Control" {
		s.completeDiaryTask(player, westernDiary,
			"teleport-to-pest-control-using-the-minigame-tele")
	}
}

func (s *state) westernSpiritTree(payload any) {
	player := payloadPlayer(payload)
	tree, _ := payloadString(payload, "Tree")
	if westernActive(player) && tree == "Gnome Stronghold" {
		s.completeDiaryTask(player, westernDiary,
			"travel-to-the-gnome-stronghold-by-spirit-tree")
	}
}

func (s *state) westernGliderArrived(payload any) {
	player := payloadPlayer(payload)
	if !westernActive(player) {
		return
	}
	// Go's ArrivedEvent carries the destination index directly
	// (TS destination.area); 5 is Lemantolly Undri, Feldip Hills.
	if destination, ok := payloadInt(payload, "Destination"); ok &&
		destination == westernLemantollyUndriDest {
		s.completeDiaryTask(player, westernDiary,
			"travel-to-the-feldip-hills-by-gnome-glider")
		return
	}
	if destination, ok := payloadField(payload, "Destination"); ok {
		if areaName, _ := payloadString(destination, "Area"); areaName == "Feldip Hills" {
			s.completeDiaryTask(player, westernDiary,
				"travel-to-the-feldip-hills-by-gnome-glider")
		}
	}
}

// westernEagleLanding reads the eagle payload's `to`: a
// Location, an {x,y,z} map, or TS's [x, y, z] array.
func westernEagleLanding(payload any) (game.Location, bool) {
	if at, ok := payloadLocation(payload, "To"); ok {
		return at, true
	}
	value, ok := payloadField(payload, "To")
	if !ok {
		return game.Location{}, false
	}
	switch to := value.(type) {
	case []int:
		if len(to) >= 2 {
			z := 0
			if len(to) >= 3 {
				z = to[2]
			}
			return game.Location{X: to[0], Y: to[1], Z: z}, true
		}
	case []any:
		if len(to) >= 2 {
			x, xOK := payloadInt(map[string]any{"v": to[0]}, "v")
			y, yOK := payloadInt(map[string]any{"v": to[1]}, "v")
			z := 0
			if len(to) >= 3 {
				z, _ = payloadInt(map[string]any{"v": to[2]}, "v")
			}
			if xOK && yOK {
				return game.Location{X: x, Y: y, Z: z}, true
			}
		}
	}
	return game.Location{}, false
}

func (s *state) westernEagleArrived(payload any) {
	player := payloadPlayer(payload)
	at, ok := westernEagleLanding(payload)
	if westernActive(player) && ok && at == westernFeldipEagleLanding {
		s.completeDiaryTask(player, westernDiary,
			"travel-from-eagles-peak-to-the-feldip-hills-by-e")
	}
}

// westernPatchAt reads a farming payload's patch tile (Go's
// *farming.Patch X/Y/Z, or a map's x/y/z).
func westernPatchAt(payload any, x, y int) bool {
	patch, ok := payloadField(payload, "Patch")
	if !ok || patch == nil {
		return false
	}
	patchX, xOK := payloadInt(patch, "X")
	patchY, yOK := payloadInt(patch, "Y")
	patchZ, _ := payloadInt(patch, "Z")
	return xOK && yOK && patchX == x && patchY == y && patchZ == 0
}

func (s *state) westernFarmingChecked(payload any) {
	player := payloadPlayer(payload)
	kind, _ := payloadString(payload, "Type")
	crop, _ := payloadString(payload, "Crop")
	if westernActive(player) && kind == "FRUIT_TREE" && crop == "PALM" &&
		westernPatchAt(payload, westernLletyaPalmPatchX, westernLletyaPalmPatchY) {
		s.completeDiaryTask(player, westernDiary,
			"check-the-health-of-your-palm-tree-in-lletya")
	}
}

func (s *state) westernFarmingProtected(payload any) {
	player := payloadPlayer(payload)
	crop, _ := payloadString(payload, "Crop")
	if !westernActive(player) || crop != "MAGIC" {
		return
	}
	name := npcDefinitionName(npcField(payload, "NPC"))
	if name == "" {
		if npc, ok := payloadField(payload, "NPC"); ok {
			name, _ = payloadString(npc, "Name")
		}
	}
	if name == "Prissy Scilla" &&
		westernPatchAt(payload, westernPrissyTreePatchX, westernPrissyTreePatchY) {
		s.completeDiaryTask(player, westernDiary,
			"have-prissy-scilla-protect-your-magic-tree")
	}
}

func (s *state) westernTeleported(payload any) {
	player := payloadPlayer(payload)
	at, ok := payloadLocation(payload, "To")
	if westernActive(player) && ok && inside(at, westernApeAtollTeleportBox) {
		s.completeDiaryTask(player, westernDiary, "teleport-to-ape-atoll")
	}
}

func (s *state) westernThieved(payload any) {
	player := payloadPlayer(payload)
	method, _ := payloadString(payload, "Method")
	target, _ := payloadString(payload, "Target")
	if !westernActive(player) || method != "pickpocket" {
		return
	}
	switch target {
	case "gnome":
		s.completeDiaryTask(player, westernDiary, "pickpocket-a-gnome")
	case "elf":
		s.completeDiaryTask(player, westernDiary, "pickpocket-an-elf")
	}
}

func westernHasAnyPrefix(text string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

func (s *state) westernEquipmentChanged(payload any) {
	player := payloadPlayer(payload)
	if !westernActive(player) {
		return
	}
	if westernHasAnyPrefix(wornItemName(player, game.HeadSlot), westernVoidHelmPrefixes) &&
		westernHasAnyPrefix(wornItemName(player, game.BodySlot), westernVoidTopPrefixes) &&
		westernHasAnyPrefix(wornItemName(player, game.LegSlot), westernVoidRobePrefixes) &&
		strings.HasPrefix(wornItemName(player, game.HandsSlot), westernVoidGlovesPrefix) {
		s.completeDiaryTask(player, westernDiary, "equip-any-complete-void-set")
	}
}

func (s *state) westernNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil {
		return
	}
	killer, npc := event.Killer, event.NPC
	if !westernActive(killer) || npc == nil {
		return
	}
	at := npc.Location()
	switch name := npcDefinitionName(npc); {
	case name == "Thermonuclear smoke devil" && inside(at, westernThermonuclearRoom):
		s.completeDiaryTask(killer, westernDiary,
			"kill-the-thermonuclear-smoke-devil-col-800000-do")
	case name == "Terrorbird" && inside(at, westernTerrorbirdEnclosure):
		s.completeDiaryTask(killer, westernDiary,
			"kill-a-terrorbird-in-the-terrorbird-enclosure")
	case name == "Elf Warrior" || name == "Elf Archer":
		weapon := wornItemName(killer, game.WeaponSlot)
		if strings.Contains(weapon, "crystal bow") ||
			strings.Contains(weapon, "bow of faerdhinen") {
			s.completeDiaryTask(killer, westernDiary, "kill-an-elf-with-a-crystal-bow")
		}
	}
}

func (s *state) westernMined(payload any) {
	player := payloadPlayer(payload)
	if !westernActive(player) {
		return
	}
	itemID, _ := payloadInt(payload, "ItemID")
	// Go's mining:success Location is the rock's tile (TS's
	// staged attempt object); a missing tile fails closed.
	at, ok := payloadLocation(payload, "Location")
	if !ok {
		return
	}
	switch {
	case itemID == ironOreID && inside(at, westernPiscatorisMine):
		s.completeDiaryTask(player, westernDiary, "mine-some-iron-ore-near-piscatoris")
	case itemID == goldOreItemID && inside(at, westernGrandTreeMine):
		s.completeDiaryTask(player, westernDiary, "mine-some-gold-ore-underneath-the-grand-tree")
	case itemID == westernAdamantiteOreID && inside(at, westernIsafdarMine):
		s.completeDiaryTask(player, westernDiary, "mine-some-adamantite-ore-in-tirannwn")
	}
}

func (s *state) westernFished(payload any) {
	player := payloadPlayer(payload)
	if !westernActive(player) {
		return
	}
	itemID, _ := payloadInt(payload, "ItemID")
	at := player.Location()
	switch {
	case itemID == westernRawBassID && inside(at, westernApeAtollBox):
		s.completeDiaryTask(player, westernDiary, "fish-some-bass-on-ape-atoll")
	case itemID == westernRawMonkfishID && inside(at, westernPiscatorisColony) &&
		!attributeBool(player, westernMonkfishAttribute):
		player.SetAttribute(westernMonkfishAttribute, true)
		s.notifyTaskProgress(player, westernDiary, "catch-and-cook-a-monkfish-in-piscatoris")
	}
}

func (s *state) westernCooked(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if !westernActive(player) || itemID != westernMonkfishID ||
		!attributeBool(player, westernMonkfishAttribute) ||
		!inside(player.Location(), westernPiscatorisColony) {
		return
	}
	player.SetAttribute(westernMonkfishAttribute, false)
	s.completeDiaryTask(player, westernDiary, "catch-and-cook-a-monkfish-in-piscatoris")
}

func (s *state) westernProduced(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if !westernActive(player) || itemID != westernChocolateBombID {
		return
	}
	at := player.Location()
	if at.Z == westernGrandTreeRangeZ &&
		westernAbsInt(at.X-westernGrandTreeRangeX) <= westernGrandTreeRangeRadius &&
		westernAbsInt(at.Y-westernGrandTreeRangeY) <= westernGrandTreeRangeRadius {
		s.completeDiaryTask(player, westernDiary, "make-a-chocolate-bomb-at-the-grand-tree")
	}
}

func westernAbsInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func (s *state) westernChopped(payload any) {
	player := payloadPlayer(payload)
	if !westernActive(player) || !inside(player.Location(), westernApeAtollBox) {
		return
	}
	logID, _ := payloadInt(payload, "LogID")
	switch {
	case logID == teakLogsID && !attributeBool(player, westernTeakAttribute):
		player.SetAttribute(westernTeakAttribute, true)
		s.notifyTaskProgress(player, westernDiary, "chop-and-burn-some-teak-logs-on-ape-atoll")
	case logID == mahoganyLogsID && !attributeBool(player, westernMahoganyAttribute):
		player.SetAttribute(westernMahoganyAttribute, true)
		s.notifyTaskProgress(player, westernDiary, "chop-and-burn-some-mahogany-logs-on-ape-atoll")
	}
}

// westernTaskCompleted resets the ordered chop-then-burn pair
// on any newly completed diary task (TS diaryProgress: repeats
// and rejected events do not).
func (s *state) westernTaskCompleted(payload any) {
	if player := payloadPlayer(payload); player != nil {
		player.SetAttribute(westernTeakAttribute, false)
		player.SetAttribute(westernMahoganyAttribute, false)
	}
}

func (s *state) westernBurned(payload any) {
	player := payloadPlayer(payload)
	if !westernActive(player) || !inside(player.Location(), westernApeAtollBox) {
		return
	}
	itemID, _ := payloadInt(payload, "ItemID")
	switch {
	case itemID == teakLogsID && attributeBool(player, westernTeakAttribute):
		player.SetAttribute(westernTeakAttribute, false)
		s.completeDiaryTask(player, westernDiary, "chop-and-burn-some-teak-logs-on-ape-atoll")
	case itemID == mahoganyLogsID && attributeBool(player, westernMahoganyAttribute):
		player.SetAttribute(westernMahoganyAttribute, false)
		s.completeDiaryTask(player, westernDiary, "chop-and-burn-some-mahogany-logs-on-ape-atoll")
	}
}

func (s *state) westernGroundItemTaken(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	at, ok := groundItemPosition(payload)
	if westernActive(player) && itemID == westernSwampToadID && ok &&
		inside(at, westernSwampToadPen) {
		s.completeDiaryTask(player, westernDiary,
			"collect-a-swamp-toad-at-the-gnome-stronghold")
	}
}

func (s *state) westernChompyHatClaimed(payload any) {
	player := payloadPlayer(payload)
	if !westernActive(player) {
		return
	}
	kills, _ := payloadInt(payload, "Kills")
	s.completeDiaryTask(player, westernDiary, "claim-any-chompy-bird-hat-from-rantz")
	if kills >= 125 {
		s.completeDiaryTask(player, westernDiary,
			"claim-a-chompy-bird-hat-from-rantz-after-registe")
	}
	if kills >= 300 {
		s.completeDiaryTask(player, westernDiary,
			"claim-a-chompy-bird-hat-from-rantz-after-registe-2")
	}
	if kills >= 1000 {
		s.completeDiaryTask(player, westernDiary,
			"claim-a-chompy-bird-hat-from-rantz-after-registe-3")
	}
}

func (s *state) westernObstacle(payload any) {
	player := payloadPlayer(payload)
	if !westernActive(player) {
		return
	}
	shortcut, _ := payloadString(payload, "Shortcut")
	switch shortcut {
	case "Rocks (Tree Gnome Stronghold, down)":
		s.completeDiaryTask(player, westernDiary,
			"take-the-agility-shortcut-from-the-grand-tree-to")
	case "Rocks (Tirannwn advanced)":
		s.completeDiaryTask(player, westernDiary,
			"use-the-elven-overpass-advanced-cliffside-shortc")
	}
}

func (s *state) westernFurnitureBuilt(payload any) {
	player := payloadPlayer(payload)
	if !westernActive(player) {
		return
	}
	buildable, ok := payloadField(payload, "Buildable")
	if !ok || buildable == nil {
		return
	}
	if key, _ := payloadString(buildable, "Key"); key == "ISAFDAR_LANDSCAPE" {
		s.completeDiaryTask(player, westernDiary,
			"build-an-isafdar-painting-in-your-poh-quest-hall")
	}
}

func (s *state) westernGnomeRestaurantDelivered(payload any) {
	if player := payloadPlayer(payload); westernActive(player) {
		s.completeDiaryTask(player, westernDiary,
			"complete-a-delivery-for-the-gnome-restaurant")
	}
}

func (s *state) westernCrystalSawMade(payload any) {
	if player := payloadPlayer(payload); westernActive(player) {
		s.completeDiaryTask(player, westernDiary,
			"turn-your-small-crystal-seed-into-a-crystal-saw")
	}
}

func (s *state) westernBrimstailTeleported(payload any) {
	if player := payloadPlayer(payload); westernActive(player) {
		s.completeDiaryTask(player, westernDiary,
			"have-brimstail-teleport-you-to-the-essence-mine")
	}
}

func (s *state) westernBossKilled(payload any) {
	player := payloadPlayer(payload)
	monster, _ := payloadString(payload, "Monster")
	if westernActive(player) && monster == "Zulrah" {
		s.completeDiaryTask(player, westernDiary, "kill-zulrah")
	}
}

// registerWestern wires the Western Provinces listeners.
func (s *state) registerWestern(api *plugins.Api) {
	api.PersistAttribute(westernMonkfishAttribute, false)
	api.PersistAttribute(westernTeakAttribute, false)
	api.PersistAttribute(westernMahoganyAttribute, false)
	api.OnCustomEvent("hunter:success", s.westernHunted)
	api.OnCustomEvent("pest-control:won", s.westernPestControlWon)
	api.OnCustomEvent("minigame-teleport:arrived", s.westernMinigameTeleported)
	api.OnCustomEvent("spirit-trees:travelled", s.westernSpiritTree)
	api.OnCustomEvent("gnome-gliders:arrived", s.westernGliderArrived)
	api.OnCustomEvent("eagle-transport:arrived", s.westernEagleArrived)
	api.OnCustomEvent("farming:check-health", s.westernFarmingChecked)
	api.OnCustomEvent("farming:protected", s.westernFarmingProtected)
	api.OnCustomEvent("teleport:landed", s.westernTeleported)
	api.OnCustomEvent("thieving:success", s.westernThieved)
	api.OnCustomEvent("equipment:changed", s.westernEquipmentChanged)
	api.OnCustomEvent("mining:success", s.westernMined)
	api.OnCustomEvent("fishing:success", s.westernFished)
	api.OnCustomEvent("cooking:success", s.westernCooked)
	api.OnCustomEvent("skills:produced", s.westernProduced)
	api.OnCustomEvent("diary:task-completed", s.westernTaskCompleted)
	api.OnCustomEvent("woodcutting:success", s.westernChopped)
	api.OnCustomEvent("firemaking:success", s.westernBurned)
	api.OnCustomEvent("ground-items:taken", s.westernGroundItemTaken)
	api.OnCustomEvent("big-chompy-bird-hunting:hat-claimed", s.westernChompyHatClaimed)
	api.OnCustomEvent("agility:obstacle", s.westernObstacle)
	api.OnCustomEvent("construction:furniture-built", s.westernFurnitureBuilt)
	api.OnCustomEvent("gnome-restaurant:delivered", s.westernGnomeRestaurantDelivered)
	api.OnCustomEvent("crystal-saw:made", s.westernCrystalSawMade)
	api.OnCustomEvent("runecrafting:brimstail-essence", s.westernBrimstailTeleported)
	api.OnCustomEvent("combat-achievements:kill", s.westernBossKilled)
	api.OnNpcDeath(s.westernNpcDeath)
}

package achievementdiaries

import (
	"regexp"
	"strings"

	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

// Lumbridge & Draynor task wiring
// (LumbridgeDraynorDiary.AchievementDiaries.js) plus the
// Actions subset (Actions.AchievementDiaries.js: Ardougne cake,
// Varrock tea, Lumbridge pickpocket/zombie/cave bug/H.A.M.
// arrival). Fail-closed as in TS: the fairy-ring listener is
// wired but nothing produces fairy-rings:travelled yet; the
// lava check copies TS's dead FIRE_ALTAR object id verbatim
// (4091; the real altar is 34764, so the task cannot complete
// — parity, named in the phase report). Ava, train, pylon,
// canoe and Tears have no TS listener here and stay unwired.
const (
	lumbridgeDiary = "lumbridge"

	oakChoppedAttribute  = "achievement-diaries:lumbridge-oak-chopped"
	amuletStageAttribute = "achievement-diaries:lumbridge-power-amulet-stage"

	martinID          = 5832
	chaeldarMasterID  = 4
	belladonnaPatchID = 7572
	hamTrapdoorID     = 5492
)

type area struct{ minX, maxX, minY, maxY, z int }

var lumbridgeAreas = map[string]area{
	"lumbridge":          {3200, 3263, 3200, 3263, 0},
	"alKharidFishing":    {3250, 3288, 3128, 3160, 0},
	"alKharidMine":       {3284, 3312, 3275, 3330, 0},
	"fireAltar":          {3295, 3320, 3240, 3268, 0},
	"alKharidPalace":     {3275, 3312, 3158, 3195, 0},
	"lumbridgeKitchen":   {3204, 3222, 3208, 3225, 0},
	"cowPen":             {3234, 3272, 3244, 3285, 0},
	"mageTrainingArena":  {3352, 3391, 3296, 3335, 0},
	"lumbridgeBasement":  {3185, 3225, 9588, 9625, 0},
	"wiseOldManHouse":    {3083, 3094, 3249, 3263, 0},
	"emirAltar":          {3326, 3383, 3197, 3295, 0},
	"lumbridgeSwampCave": {3140, 3235, 9535, 9595, 0},
}

func inside(at game.Location, a area) bool {
	return at.Z == a.z && at.X >= a.minX && at.X <= a.maxX && at.Y >= a.minY && at.Y <= a.maxY
}

func inSquare(at game.Location, squareX, squareY int) bool {
	return at.Z == 0 && (at.X>>6) == squareX && (at.Y>>6) == squareY
}

// inSquareAnyPlane is Actions' inSquare (no plane check: the
// pickpocket task counts upstairs in Lumbridge castle).
func inSquareAnyPlane(at game.Location, squareX, squareY int) bool {
	return (at.X>>6) == squareX && (at.Y>>6) == squareY
}

func hitpoints(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().CurrentLevel(game.SkillHitpoints)
}

func eligible(player *game.Player) bool {
	return player != nil && player.IsRegistered() && hitpoints(player) > 0 &&
		!player.IsDying() && player.PrivateArea() == nil
}

// completeLumbridge is the module's complete(): eligible, then
// the diary:task emit (answered by this package).
func (s *state) completeLumbridge(player *game.Player, task string) {
	if !eligible(player) {
		return
	}
	s.emit("diary:task", map[string]any{"player": player, "diary": lumbridgeDiary, "task": task})
}

func (s *state) completeDiaryTask(player *game.Player, diary, task string) {
	s.emit("diary:task", map[string]any{"player": player, "diary": diary, "task": task})
}

func (s *state) lumbridgeRunecrafted(payload any) {
	player := payloadPlayer(payload)
	runeID, _ := payloadInt(payload, "RuneID")
	rolls, rollsOK := payloadInt(payload, "Rolls")
	if !eligible(player) || !rollsOK || rolls <= 0 {
		return
	}
	essenceValue, _ := payloadField(payload, "EssenceIDs")
	essenceIDs, _ := essenceValue.([]int)
	if len(essenceIDs) == 0 {
		return
	}
	for _, id := range essenceIDs {
		if id != 1436 && id != 7936 && id != 24704 {
			return
		}
	}
	amountPerEssence, _ := payloadInt(payload, "AmountPerEssence")
	amount := rolls * amountPerEssence
	if runeAmount, ok := payloadInt(payload, "RuneAmount"); ok && runeAmount >= 0 {
		amount = runeAmount
	}
	if runeID == 555 { // water rune
		s.completeLumbridge(player, "craft-some-water-runes-from-essence")
		if amount >= 140 {
			s.completeLumbridge(player, "craft-140-or-more-water-runes-simultaneously-fro")
		}
	}
	objectID, _ := payloadInt(payload, "ObjectID")
	// FIRE_ALTAR 4091 is TS's dead check, copied verbatim.
	if runeID == 4699 && objectID == 4091 && inside(player.Location(), lumbridgeAreas["fireAltar"]) {
		s.completeLumbridge(player, "craft-some-lava-runes-at-the-fire-altar-in-al-kh")
	}
	if runeID == 564 && amount >= 56 { // cosmic rune
		s.completeLumbridge(player, "craft-56-cosmic-runes-simultaneously-from-essenc")
	}
}

func (s *state) lumbridgeWoodcut(payload any) {
	player := payloadPlayer(payload)
	if !eligible(player) {
		return
	}
	logID, _ := payloadInt(payload, "LogID")
	at, ok := payloadLocation(payload, "Location")
	if !ok {
		at = player.Location()
	}
	if logID == 1521 && inSquare(at, 50, 50) { // oak logs
		if !attributeBool(player, oakChoppedAttribute) {
			player.SetAttribute(oakChoppedAttribute, true)
			if t := s.tablesOrNil(); t != nil {
				s.notifyTaskProgress(player, lumbridgeDiary, "chop-and-burn-some-oak-logs-in-lumbridge")
			}
		}
	}
	if logID == 1519 && inSquare(at, 48, 50) { // willow logs
		s.completeLumbridge(player, "chop-some-willow-logs-in-draynor-village")
	}
	if logID == 1513 && inside(at, lumbridgeAreas["mageTrainingArena"]) { // magic logs
		s.completeLumbridge(player, "chop-some-magic-logs-at-the-mage-training-arena")
	}
}

func (s *state) lumbridgeFiremade(payload any) {
	player := payloadPlayer(payload)
	if !eligible(player) {
		return
	}
	itemID, _ := payloadInt(payload, "ItemID")
	activity, _ := payloadString(payload, "Activity")
	at := player.Location()
	if activity == "mining-helmet" && itemID == 5014 &&
		inside(at, lumbridgeAreas["lumbridgeBasement"]) {
		s.completeLumbridge(player, "light-your-mining-helmet-in-the-lumbridge-castle")
	}
	if itemID == 1521 && inSquare(at, 50, 50) && attributeBool(player, oakChoppedAttribute) {
		player.SetAttribute(oakChoppedAttribute, false)
		s.completeLumbridge(player, "chop-and-burn-some-oak-logs-in-lumbridge")
	}
}

func (s *state) lumbridgeFished(payload any) {
	player := payloadPlayer(payload)
	if !eligible(player) {
		return
	}
	itemID, _ := payloadInt(payload, "ItemID")
	at := player.Location()
	if itemID == 321 && inside(at, lumbridgeAreas["alKharidFishing"]) { // raw anchovies
		s.completeLumbridge(player, "catch-some-anchovies-in-al-kharid")
	}
	if itemID == 331 && inSquare(at, 50, 50) { // raw salmon
		s.completeLumbridge(player, "catch-some-salmon-in-lumbridge")
	}
}

func (s *state) lumbridgeCooked(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	objectID, _ := payloadInt(payload, "ObjectID")
	objectLocation, ok := payloadLocation(payload, "ObjectLocation")
	if player != nil && itemID == 2309 && objectID == 114 && ok &&
		inside(objectLocation, lumbridgeAreas["lumbridgeKitchen"]) {
		s.completeLumbridge(player, "bake-some-bread-on-the-lumbridge-kitchen-range")
	}
}

func (s *state) lumbridgeMined(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if itemID == 440 && eligible(player) && inside(player.Location(), lumbridgeAreas["alKharidMine"]) {
		s.completeLumbridge(player, "mine-some-iron-ore-at-the-al-kharid-mine")
	}
}

func (s *state) lumbridgeSmithed(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if itemID == 1123 && eligible(player) && inSquare(player.Location(), 48, 151) {
		s.completeLumbridge(player, "smith-an-adamant-platebody-down-draynor-sewer")
	}
}

func attributeInt(player *game.Player, key string) int {
	switch value := player.GetAttribute(key).(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	}
	return 0
}

func attributeBool(player *game.Player, key string) bool {
	value, _ := player.GetAttribute(key).(bool)
	return value
}

func (s *state) lumbridgeProduced(payload any) {
	player := payloadPlayer(payload)
	if !eligible(player) {
		return
	}
	itemID, _ := payloadInt(payload, "ItemID")
	skill, _ := payloadInt(payload, "Skill")
	kind, _ := payloadString(payload, "Kind")
	at := player.Location()
	if itemID == 1169 && inside(at, lumbridgeAreas["cowPen"]) { // coif
		s.completeLumbridge(player, "craft-a-coif-in-the-lumbridge-cow-pen")
	}
	if inside(at, lumbridgeAreas["lumbridge"]) && skill == game.SkillCrafting {
		stage := attributeInt(player, amuletStageAttribute)
		if itemID == 1681 && stage != 1 { // diamond amulet (u)
			player.SetAttribute(amuletStageAttribute, 1)
			s.notifyTaskProgress(player, lumbridgeDiary, "craft-string-and-enchant-an-amulet-of-power-in-l")
		} else if itemID == 1700 && kind == "string" && stage >= 1 { // diamond amulet
			if stage != 2 {
				player.SetAttribute(amuletStageAttribute, 2)
				s.notifyTaskProgress(player, lumbridgeDiary, "craft-string-and-enchant-an-amulet-of-power-in-l")
			}
		}
	}
}

func (s *state) lumbridgeEnchanted(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	productID, _ := payloadInt(payload, "ProductID")
	spellName, _ := payloadString(payload, "SpellName")
	if !eligible(player) || itemID != 1700 || productID != 1731 ||
		strings.ToLower(spellName) != "lvl-4 enchant" ||
		!inside(player.Location(), lumbridgeAreas["lumbridge"]) ||
		attributeInt(player, amuletStageAttribute) < 2 {
		return
	}
	player.SetAttribute(amuletStageAttribute, 0)
	s.completeLumbridge(player, "craft-string-and-enchant-an-amulet-of-power-in-l")
}

// npcField reads an *game.NPC payload field.
func npcField(payload any, name string) *game.NPC {
	value, ok := payloadField(payload, name)
	if !ok {
		return nil
	}
	npc, _ := value.(*game.NPC)
	return npc
}

func npcDefinitionName(npc *game.NPC) string {
	if npc == nil {
		return ""
	}
	if named, ok := npc.Definition().(interface{ Name() string }); ok {
		return named.Name()
	}
	return ""
}

func (s *state) lumbridgeThieved(payload any) {
	player := payloadPlayer(payload)
	kind, _ := payloadString(payload, "Kind")
	succeeded, _ := payloadBool(payload, "Succeeded")
	npc := npcField(payload, "NPC")
	// Actions: pickpocket a Man/Woman in the Lumbridge square.
	if succeeded && player != nil && player.PrivateArea() == nil &&
		kind == "pickpocket" && npc != nil {
		if name := npcDefinitionName(npc); name == "Man" || name == "Woman" {
			if inSquareAnyPlane(npc.Location(), 50, 50) {
				s.completeDiaryTask(player, lumbridgeDiary, "pickpocket-a-man-or-woman-in-lumbridge")
			}
		}
	}
	// Martin the Master Gardener.
	if !eligible(player) || kind != "pickpocket" || !succeeded || npc == nil ||
		npc.ContentID() != martinID || !npc.IsRegistered() ||
		npcHitpoints(npc) <= 0 || npc.PrivateArea() != nil ||
		!inSquare(npc.Location(), 48, 50) {
		return
	}
	s.completeLumbridge(player, "pickpocket-martin-the-master-gardener")
}

func npcHitpoints(npc *game.NPC) int {
	if npc == nil {
		return 0
	}
	return npc.CurrentHitpoints()
}

// actionsThievingSuccess covers the Actions stall tasks. TS
// reads the tea stall off thieving:done's object; Go's done
// event carries no object, so both stall tasks read
// thieving:success (method/stall/item/location), which fires
// for the same thefts.
func (s *state) actionsThievingSuccess(payload any) {
	player := payloadPlayer(payload)
	method, _ := payloadString(payload, "Method")
	stall, _ := payloadString(payload, "Stall")
	itemID, _ := payloadInt(payload, "ItemID")
	at, ok := payloadLocation(payload, "Location")
	if player == nil || player.PrivateArea() != nil || !ok {
		return
	}
	if method == "stall" && stall == "Tea stall" && at.Z == 0 && inSquareAnyPlane(at, 51, 53) {
		s.completeDiaryTask(player, "varrock", "steal-from-the-tea-stall-in-varrock")
	}
	if method == "stall" && stall == "Baker's stall" && itemID == 1891 &&
		at.Z == 0 && inSquareAnyPlane(at, 41, 51) {
		s.completeDiaryTask(player, "ardougne", "steal-a-cake-from-the-ardougne-market-stalls")
	}
}

func (s *state) lumbridgeSlayerAssigned(payload any) {
	player := payloadPlayer(payload)
	master, ok := payloadInt(payload, "Master")
	if ok && master == chaeldarMasterID {
		s.completeLumbridge(player, "get-a-slayer-task-from-chaeldar")
	}
}

func (s *state) lumbridgeImpling(payload any) {
	player := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "NpcID")
	puro, _ := payloadBool(payload, "Puro")
	if puro && (npcID == 1639 || npcID == 1640 || npcID == 1649 || npcID == 1650) {
		s.completeLumbridge(player, "catch-an-essence-or-eclectic-impling-in-puro-pur")
	}
}

func (s *state) lumbridgeFairyRing(payload any) {
	player := payloadPlayer(payload)
	code, _ := payloadString(payload, "Code")
	destination, ok := payloadLocation(payload, "Destination")
	if ok && strings.ToUpper(code) == "DIS" &&
		inside(destination, area{3100, 3120, 3140, 3180, 0}) {
		s.completeLumbridge(player, "travel-to-the-wizards-tower-by-fairy-ring")
	}
}

func (s *state) lumbridgeTeleport(payload any) {
	player := payloadPlayer(payload)
	name, _ := payloadString(payload, "Name")
	if player != nil && strings.ToLower(strings.TrimSpace(name)) == "lumbridge teleport" &&
		inSquare(player.Location(), 50, 50) {
		s.completeLumbridge(player, "cast-the-teleport-to-lumbridge-spell")
	}
}

func (s *state) lumbridgeHarvested(payload any) {
	player := payloadPlayer(payload)
	crop, _ := payloadString(payload, "Crop")
	patchValue, ok := payloadField(payload, "Patch")
	if player == nil || !ok || crop != "BELLADONNA" {
		return
	}
	patchType, _ := payloadString(patchValue, "Type")
	patchID, _ := payloadInt(patchValue, "ID")
	x, _ := payloadInt(patchValue, "X")
	y, _ := payloadInt(patchValue, "Y")
	z, _ := payloadInt(patchValue, "Z")
	if patchType == "BELLADONNA" && patchID == belladonnaPatchID && x == 3086 && y == 3354 && z == 0 {
		s.completeLumbridge(player, "pick-some-belladonna-from-the-farming-patch-at-d")
	}
}

var juttingWallShortcut = regexp.MustCompile(`(?i)^Jutting wall \(Zanaris, (medium|advanced)\)$`)

func (s *state) lumbridgeAgility(payload any) {
	player := payloadPlayer(payload)
	objectID, _ := payloadInt(payload, "ObjectID")
	at, ok := payloadLocation(payload, "Location")
	shortcut, _ := payloadString(payload, "Shortcut")
	method, _ := payloadString(payload, "Method")
	if player == nil || !ok {
		return
	}
	if shortcut == "Broken Raft" && objectID == 17068 && at.X == 3252 && at.Y == 3179 && method == "grapple" {
		s.completeLumbridge(player, "grapple-across-the-river-lum")
	}
	if objectID == 17002 && ((at.X == 2400 && at.Y == 4403) || (at.X == 2409 && at.Y == 4401)) &&
		juttingWallShortcut.MatchString(shortcut) {
		s.completeLumbridge(player, "squeeze-past-the-jutting-wall-on-your-way-to-the")
	}
}

var culinaromancerChest = regexp.MustCompile(`(?i)^Culinaromancer.s Chest`)

func (s *state) lumbridgePurchased(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	shopName, _ := payloadString(payload, "ShopName")
	if player != nil && itemID == 7462 && culinaromancerChest.MatchString(shopName) &&
		inside(player.Location(), lumbridgeAreas["lumbridgeBasement"]) {
		s.completeLumbridge(player, "purchase-some-barrows-gloves-from-the-lumbridge")
	}
}

func (s *state) lumbridgePrayer(payload any) {
	player := payloadPlayer(payload)
	at, ok := payloadLocation(payload, "Location")
	after, _ := payloadInt(payload, "PrayerAfter")
	before, _ := payloadInt(payload, "PrayerBefore")
	if eligible(player) && ok && after > before && inside(at, lumbridgeAreas["emirAltar"]) &&
		game.PrayerActive(&player.Mobile, game.PrayerSmite) {
		s.completeLumbridge(player, "recharge-your-prayer-at-the-emir-s-arena-with-sm")
	}
}

func (s *state) lumbridgeEmote(payload any) {
	player := payloadPlayer(payload)
	sequence, _ := payloadInt(payload, "Sequence")
	if player == nil || sequence != 4945 {
		return
	}
	cape := player.Equipment().Get(game.CapeSlot)
	if (cape.ID() == 9813 || cape.ID() == 13068) &&
		inside(player.Location(), lumbridgeAreas["wiseOldManHouse"]) {
		s.completeLumbridge(player, "perform-the-quest-cape-emote-in-the-wise-old-man")
	}
}

func (s *state) lumbridgeSpellEffect(payload any) {
	player := payloadPlayer(payload)
	spellName, _ := payloadString(payload, "SpellName")
	if player != nil && strings.ToLower(strings.TrimSpace(spellName)) == "bones to peaches" &&
		inside(player.Location(), lumbridgeAreas["alKharidPalace"]) {
		s.completeLumbridge(player, "cast-bones-to-peaches-in-al-kharid-palace")
	}
}

// actionsKilled is Actions.killed (zombie / cave bug).
func (s *state) actionsKilled(event *plugins.NpcDeathEvent) {
	killer := event.Killer
	npc := event.NPC
	if killer == nil || npc == nil || npc.PrivateArea() != nil {
		return
	}
	at := npc.Location()
	if npcDefinitionName(npc) == "Zombie" && at.Z == 0 &&
		(inSquareAnyPlane(at, 48, 151) || inSquareAnyPlane(at, 48, 150)) {
		s.completeDiaryTask(killer, lumbridgeDiary, "kill-a-zombie-in-draynor-sewers")
		return
	}
	if (event.NpcID == 481 || event.NpcID == 483) && inside(at, lumbridgeAreas["lumbridgeSwampCave"]) {
		s.completeDiaryTask(killer, lumbridgeDiary, "slay-a-cave-bug-beneath-lumbridge-swamp")
	}
}

// actionsArrived is Actions.arrived (H.A.M. hideout entry).
func (s *state) actionsArrived(payload any) {
	player := payloadPlayer(payload)
	objectID, _ := payloadInt(payload, "ObjectID")
	at, ok := payloadLocation(payload, "Location")
	if player == nil || !ok || objectID != hamTrapdoorID ||
		at.X != 3166 || at.Y != 3252 || at.Z != 0 {
		return
	}
	playerAt := player.Location()
	if player.PrivateArea() != nil || playerAt.X != 3149 || playerAt.Y != 9652 || playerAt.Z != 0 {
		return
	}
	s.completeDiaryTask(player, lumbridgeDiary, "enter-the-h-a-m-hideout")
}

// registerLumbridge wires the Lumbridge + Actions listeners.
func (s *state) registerLumbridge(api *plugins.Api) {
	api.PersistAttribute(oakChoppedAttribute, false)
	api.PersistAttribute(amuletStageAttribute, 0)
	api.OnCustomEvent("runecrafting:success", s.lumbridgeRunecrafted)
	api.OnCustomEvent("woodcutting:success", s.lumbridgeWoodcut)
	api.OnCustomEvent("firemaking:success", s.lumbridgeFiremade)
	api.OnCustomEvent("fishing:success", s.lumbridgeFished)
	api.OnCustomEvent("cooking:success", s.lumbridgeCooked)
	api.OnCustomEvent("mining:success", s.lumbridgeMined)
	api.OnCustomEvent("smithing:success", s.lumbridgeSmithed)
	api.OnCustomEvent("skills:produced", s.lumbridgeProduced)
	api.OnCustomEvent("magic:enchanted", s.lumbridgeEnchanted)
	api.OnCustomEvent("thieving:done", s.lumbridgeThieved)
	api.OnCustomEvent("thieving:success", s.actionsThievingSuccess)
	api.OnCustomEvent("slayer:task-assigned", s.lumbridgeSlayerAssigned)
	api.OnCustomEvent("hunter:impling-caught", s.lumbridgeImpling)
	api.OnCustomEvent("fairy-rings:travelled", s.lumbridgeFairyRing)
	api.OnCustomEvent("spell:teleport-arrival", s.lumbridgeTeleport)
	api.OnCustomEvent("farming:harvested", s.lumbridgeHarvested)
	api.OnCustomEvent("agility:obstacle", s.lumbridgeAgility)
	api.OnCustomEvent("shop:purchase", s.lumbridgePurchased)
	api.OnCustomEvent("prayer:restored-at-altar", s.lumbridgePrayer)
	api.OnCustomEvent("player:emote", s.lumbridgeEmote)
	api.OnCustomEvent("magic:spell-effect-succeeded", s.lumbridgeSpellEffect)
	api.OnCustomEvent("loc-teleports:arrived", s.actionsArrived)
	api.OnNpcDeath(s.actionsKilled)
}

package achievementdiaries

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Fremennik task wiring (FremennikDiary.AchievementDiaries.js
// + FremennikLighthouseDiary.AchievementDiaries.js; the
// NotedDrops.FremennikDiary.js half is in noteddrops.go).
// 33 of the diary's 34 tasks have a listener here; the
// Rellekka agility lap is already credited by Agility
// (courses.go DiaryTask). Fail-closed as in TS: the eagle
// (eagle-transport:arrived), Miscellania approval
// (miscellania:approval-changed / miscellania:get-approval),
// Neitiznot shield (fremennik-isles:shield-made) and
// lighthouse ladder (loc-teleports:arrived from loc 10194)
// listeners are wired but nothing produces their events yet,
// and the fairy-ring listener reads teleport:landed's
// source/code, which Go's TeleportLandedPayload does not
// carry. The pet-rock task needs the player's own house and
// menagerie room, which construction exposes no query for:
// it asks construction:in-menagerie, which nothing answers
// yet. Several quest gates name quests not ported yet
// (giant_dwarf, eadgars_ruse, eagles_peak,
// fairytale_ii_cure_a_queen, the_fremennik_isles,
// lunar_diplomacy); quest:is-complete/is-started leave them
// unanswered, so those tasks stay closed until the quests
// land. The tiara/kings reset reads diary:task-completed
// (newly completed) where TS reads every diary:task emit —
// same intent without depending on listener order (the
// Wilderness precedent).
const (
	fremennikDiary = "fremennik"

	fremennikRockCrabsAttribute  = "fremennik-diary:rock-crabs"
	fremennikSnapeGrassAttribute = "fremennik-diary:snape-grass"
	fremennikAdamantiteAttribute = "fremennik-diary:adamantite"
	fremennikTiaraStageAttribute = "fremennik-diary:tiara-stage"
	fremennikOakChoppedAttribute = "fremennik-diary:oak-chopped"
	fremennikKingsAttribute      = "fremennik-diary:dagannoth-kings"
	fremennikGeneralsAttribute   = "fremennik-diary:gwd-generals"

	questFremennikTrials   = "fremennik_trials"
	questGiantDwarf        = "giant_dwarf"
	questEadgarsRuse       = "eadgars_ruse"
	questEaglesPeak        = "eagles_peak"
	questFairytaleII       = "fairytale_ii_cure_a_queen"
	questFremennikIsles    = "the_fremennik_isles"
	questLunarDiplomacy    = "lunar_diplomacy"
	questHorrorFromTheDeep = "horror_from_the_deep"

	yrsaShopID       = 1387
	stonemasonShopID = 1193

	ceruleanTwitchNPCID   = 5550
	snowyKnightNPCID      = 5554
	sabreToothedKyattID   = 2907
	blastFurnaceForemanID = 2923

	snapeGrassItemID     = 231
	silverOreItemID      = 442
	coalItemID           = 453
	adamantiteOreItemID  = 449
	oakLogsItemID        = 1521
	superDefence3ItemID  = 163
	dragonstoneAmuletUID = 1683
	bucketItemID         = 1925
	silverBarItemID      = 2355
	superDefence4ItemID  = 2442
	tiaraItemID          = 5525
	astralRuneItemID     = 9075

	// Wiki Managing Miscellania: approval is 0-127, 127
	// being 100%.
	miscellaniaApprovalMax = 127

	// Lighthouse exit ladder (FremennikLighthouseDiary).
	lighthouseExitLadderID = 10194
)

var (
	rockCrabIDs           = map[int]bool{100: true, 102: true} // Giant Rock Crab (2261) does not count
	petRockIDs            = map[int]bool{3695: true, 16746: true}
	dagannothKingTaskByID = map[int]string{
		2265: "supreme", 2266: "prime", 2267: "rex",
	}
	generalByFaction = map[string]int{
		"armadyl": 3162, "bandos": 2215, "saradomin": 2205, "zamorak": 3129,
	}
	keldagrimCraftingStalls = map[string]bool{"Crafting stall": true}
	keldagrimBakerStalls    = map[string]bool{
		"Bakery stall": true, "Baker's stall": true, "Baker's Stall": true,
	}
	keldagrimGemStalls = map[string]bool{"Gem stall": true, "Gem Stall": true}
)

// Fremennik bounds (FremennikDiary.AchievementDiaries.js),
// plane 0 unless noted.
var (
	rellekkaBox           = area{2600, 2720, 3640, 3740, 0}
	rellekkaFurnaceBox    = area{2615, 2620, 3665, 3670, 0}
	rellekkaWellBox       = area{2666, 2671, 3658, 3663, 0}
	fremennikProvinceBox  = area{2550, 2800, 3550, 3850, 0}
	waterbirthBox         = area{2450, 2600, 3680, 3800, 0}
	keldagrimBox          = area{2800, 2950, 10150, 10260, 0}
	jatizsoMineBox        = area{2370, 2430, 10180, 10235, 0}
	arzinianMineBox       = area{2300, 2431, 4920, 5010, 0}
	neitiznotClayForge    = area{2343, 2345, 3810, 3812, 0}
	trollStrongholdTop    = area{2800, 2920, 10040, 10120, 2}
	trollStrongholdCaves  = area{2860, 2950, 9990, 10060, 0}
	trollStrongholdPrison = area{2800, 2860, 10040, 10120, 0}
	// God Wars dungeon proper (Common.inDungeon: the
	// godwars data box, planes 0-2).
	godWarsDungeonBox = area{2816, 2943, 5248, 5375, 0}
	// Lighthouse dungeon landing (FremennikLighthouseDiary).
	lighthouseDungeonBox = area{2500, 2515, 10010, 10030, 0}
	lighthouseExitTile   = game.Location{X: 1975, Y: 4408, Z: 3}
)

// inGodWarsDungeon is Common.inDungeon: the dungeon box on
// planes 0-2.
func inGodWarsDungeon(at game.Location) bool {
	return at.Z >= 0 && at.Z <= 2 &&
		at.X >= godWarsDungeonBox.minX && at.X <= godWarsDungeonBox.maxX &&
		at.Y >= godWarsDungeonBox.minY && at.Y <= godWarsDungeonBox.maxY
}

// fremennikActive is TS active(): registered, alive, not
// dying, and in the named private area (nil for the main
// world).
func fremennikActive(player *game.Player, privateArea *game.PrivateArea) bool {
	return player != nil && player.IsRegistered() && hitpoints(player) > 0 &&
		!player.IsDying() && player.PrivateArea() == privateArea
}

func (s *state) fremennikComplete(player *game.Player, task string) {
	s.completeDiaryTask(player, fremennikDiary, task)
}

// questComplete / questStarted ask the quest runtime; an
// unregistered quest leaves the answer unset and reads
// false (fail-closed). A completed quest has also been
// started, and the two events answer only their own state.
func (s *state) questComplete(player *game.Player, key string) bool {
	request := map[string]any{"player": player, "key": key, "complete": nil}
	s.emit("quest:is-complete", request)
	complete, _ := request["complete"].(bool)
	return complete
}

func (s *state) questStarted(player *game.Player, key string) bool {
	request := map[string]any{"player": player, "key": key, "started": nil}
	s.emit("quest:is-started", request)
	if started, _ := request["started"].(bool); started {
		return true
	}
	return s.questComplete(player, key)
}

// fremennikCount is TS increment(): capped at the target,
// progress notified below it, completed at it (no reset).
func (s *state) fremennikCount(player *game.Player, attribute, task string, target int) {
	total := attributeInt(player, attribute) + 1
	if total > target {
		player.SetAttribute(attribute, target)
	} else {
		player.SetAttribute(attribute, total)
	}
	if total >= target {
		s.fremennikComplete(player, task)
	} else {
		s.notifyTaskProgress(player, fremennikDiary, task)
	}
}

// attributeStringSlice reads a persisted []string attribute
// (a save round-trip yields []any).
func attributeStringSlice(player *game.Player, key string) []string {
	switch value := player.GetAttribute(key).(type) {
	case []string:
		return append([]string(nil), value...)
	case []any:
		seen := make([]string, 0, len(value))
		for _, entry := range value {
			if text, ok := entry.(string); ok {
				seen = append(seen, text)
			}
		}
		return seen
	}
	return nil
}

// fremennikRecordSet adds entry to a persisted set attribute;
// at full size it completes the task (clearing the set when
// clearOnComplete, the kings' TS behaviour; the generals
// keep theirs), otherwise a new entry notifies progress.
func (s *state) fremennikRecordSet(player *game.Player, attribute, entry, task string, size int, clearOnComplete bool) {
	seen := attributeStringSlice(player, attribute)
	for _, existing := range seen {
		if existing == entry {
			return
		}
	}
	seen = append(seen, entry)
	if len(seen) >= size {
		if clearOnComplete {
			player.SetAttribute(attribute, []string{})
		} else {
			player.SetAttribute(attribute, seen)
		}
		s.fremennikComplete(player, task)
		return
	}
	player.SetAttribute(attribute, seen)
	s.notifyTaskProgress(player, fremennikDiary, task)
}

func (s *state) fremennikShopOpened(payload any) {
	player := payloadPlayer(payload)
	shopID, _ := payloadInt(payload, "ShopID")
	if !fremennikActive(player, nil) {
		return
	}
	switch shopID {
	case yrsaShopID:
		if s.questComplete(player, questFremennikTrials) {
			s.fremennikComplete(player, "change-your-boots-at-yrsa-s-shoe-store")
		}
	case stonemasonShopID:
		if s.questStarted(player, questGiantDwarf) {
			s.fremennikComplete(player, "browse-the-stonemasons-shop")
		}
	}
}

func (s *state) fremennikHunter(payload any) {
	player := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "NpcId")
	if !fremennikActive(player, nil) {
		return
	}
	switch npcID {
	case ceruleanTwitchNPCID:
		s.fremennikComplete(player, "catch-a-cerulean-twitch")
	case snowyKnightNPCID:
		s.fremennikComplete(player, "catch-a-snowy-knight")
	case sabreToothedKyattID:
		s.fremennikComplete(player, "catch-a-sabre-toothed-kyatt")
	}
}

func (s *state) fremennikNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil {
		return
	}
	player, npc := event.Killer, event.NPC
	if player == nil || npc == nil || !fremennikActive(player, nil) {
		return
	}
	id := event.NpcID
	if id == 0 {
		id = npc.ContentID()
	}
	if rockCrabIDs[id] {
		s.fremennikCount(player, fremennikRockCrabsAttribute, "kill-5-rock-crabs", 5)
		return
	}
	name := npcDefinitionName(npc)
	switch {
	case name == "Brine rat":
		s.fremennikComplete(player, "slay-a-brine-rat")
	case dagannothKingTaskByID[id] != "":
		s.fremennikRecordSet(player, fremennikKingsAttribute,
			dagannothKingTaskByID[id], "kill-each-of-the-dagannoth-kings",
			len(dagannothKingTaskByID), true)
	case strings.EqualFold(name, "spiritual mage") && inGodWarsDungeon(npc.Location()):
		s.fremennikComplete(player, "slay-a-spiritual-mage-within-the-godwars-dungeon")
	}
}

func (s *state) fremennikGroundItemTaken(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	amount, _ := payloadInt(payload, "Amount")
	if petRockIDs[itemID] {
		s.fremennikPetRockTaken(payload)
		return
	}
	if !fremennikActive(player, nil) || itemID != snapeGrassItemID {
		return
	}
	at, ok := groundItemPosition(payload)
	if !ok || !inside(at, waterbirthBox) {
		return
	}
	previous := attributeInt(player, fremennikSnapeGrassAttribute)
	total := previous + amount
	if total > 5 {
		player.SetAttribute(fremennikSnapeGrassAttribute, 5)
	} else {
		player.SetAttribute(fremennikSnapeGrassAttribute, total)
	}
	if total >= 5 {
		s.fremennikComplete(player, "collect-5-snape-grass-on-waterbirth-island")
	} else if total > previous {
		s.notifyTaskProgress(player, fremennikDiary,
			"collect-5-snape-grass-on-waterbirth-island")
	}
}

// fremennikPetRockTaken: TS checks the ground item is in the
// player's own house, not building mode, and the player
// stands in a menagerie room. Construction exposes no such
// query in Go, so the room half asks
// construction:in-menagerie and stays fail-closed until an
// answerer lands.
func (s *state) fremennikPetRockTaken(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	amount, _ := payloadInt(payload, "Amount")
	source, _ := payloadString(payload, "Source")
	if player == nil || player.PrivateArea() == nil ||
		!fremennikActive(player, player.PrivateArea()) ||
		source != "pickup" || amount < 1 || !petRockIDs[itemID] {
		return
	}
	request := map[string]any{"player": player, "inMenagerie": nil}
	s.emit("construction:in-menagerie", request)
	if inMenagerie, _ := request["inMenagerie"].(bool); !inMenagerie {
		return
	}
	if s.questStarted(player, questFremennikTrials) {
		s.fremennikComplete(player, "pick-up-your-pet-rock-from-your-poh-menagerie")
	}
}

func (s *state) fremennikMined(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if !fremennikActive(player, nil) {
		return
	}
	at := player.Location()
	switch {
	case itemID == silverOreItemID && inside(at, rellekkaBox) &&
		s.questComplete(player, questFremennikTrials):
		if attributeInt(player, fremennikTiaraStageAttribute) != 1 {
			player.SetAttribute(fremennikTiaraStageAttribute, 1)
			s.notifyTaskProgress(player, fremennikDiary,
				"craft-a-tiara-from-scratch-in-rellekka")
		}
	case itemID == coalItemID && inside(at, rellekkaBox) &&
		s.questComplete(player, questFremennikTrials):
		s.fremennikComplete(player, "mine-some-coal-in-rellekka")
	case itemID == goldOreItemID && inside(at, arzinianMineBox):
		s.fremennikComplete(player, "mine-some-gold-at-the-arzinian-mine")
	case itemID == adamantiteOreItemID && inside(at, jatizsoMineBox) &&
		s.questStarted(player, questFremennikIsles):
		s.fremennikCount(player, fremennikAdamantiteAttribute,
			"mine-5-adamantite-ores-on-jatizso", 5)
	}
}

func (s *state) fremennikSmelted(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if !fremennikActive(player, nil) || itemID != silverBarItemID {
		return
	}
	if attributeInt(player, fremennikTiaraStageAttribute) == 1 &&
		inside(player.Location(), rellekkaFurnaceBox) {
		player.SetAttribute(fremennikTiaraStageAttribute, 2)
		s.notifyTaskProgress(player, fremennikDiary,
			"craft-a-tiara-from-scratch-in-rellekka")
	}
}

func (s *state) fremennikCrafted(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if !fremennikActive(player, nil) {
		return
	}
	switch {
	case itemID == tiaraItemID &&
		attributeInt(player, fremennikTiaraStageAttribute) == 2 &&
		inside(player.Location(), rellekkaBox):
		player.SetAttribute(fremennikTiaraStageAttribute, 0)
		s.fremennikComplete(player, "craft-a-tiara-from-scratch-in-rellekka")
	case itemID == dragonstoneAmuletUID &&
		inside(player.Location(), neitiznotClayForge) &&
		s.questStarted(player, questFremennikIsles):
		s.fremennikComplete(player, "create-a-dragonstone-amulet-in-the-neitiznot-fur")
	}
}

func (s *state) fremennikChopped(payload any) {
	player := payloadPlayer(payload)
	logID, _ := payloadInt(payload, "LogID")
	if !fremennikActive(player, nil) || logID != oakLogsItemID {
		return
	}
	if inside(player.Location(), fremennikProvinceBox) &&
		!attributeBool(player, fremennikOakChoppedAttribute) {
		player.SetAttribute(fremennikOakChoppedAttribute, true)
		s.notifyTaskProgress(player, fremennikDiary,
			"chop-and-burn-some-oak-logs-in-the-fremennik-pro")
	}
}

func (s *state) fremennikBurned(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if !fremennikActive(player, nil) || itemID != oakLogsItemID {
		return
	}
	if attributeBool(player, fremennikOakChoppedAttribute) &&
		inside(player.Location(), fremennikProvinceBox) {
		player.SetAttribute(fremennikOakChoppedAttribute, false)
		s.fremennikComplete(player, "chop-and-burn-some-oak-logs-in-the-fremennik-pro")
	}
}

func (s *state) fremennikMixed(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	if !fremennikActive(player, nil) ||
		(itemID != superDefence3ItemID && itemID != superDefence4ItemID) {
		return
	}
	if inside(player.Location(), rellekkaBox) {
		s.fremennikComplete(player, "mix-a-super-defence-potion-in-the-fremennik-prov")
	}
}

func (s *state) fremennikThieved(payload any) {
	player := payloadPlayer(payload)
	method, _ := payloadString(payload, "Method")
	stall, _ := payloadString(payload, "Stall")
	if !fremennikActive(player, nil) || method != "stall" {
		return
	}
	at, ok := payloadLocation(payload, "Location")
	if !ok {
		at = player.Location()
	}
	switch {
	case stall == "Fish stall":
		if s.questComplete(player, questFremennikTrials) && inside(at, rellekkaBox) {
			s.fremennikComplete(player, "steal-from-the-rellekka-fish-stalls")
		}
	case keldagrimCraftingStalls[stall] || keldagrimBakerStalls[stall]:
		if s.questStarted(player, questGiantDwarf) && inside(at, keldagrimBox) {
			s.fremennikComplete(player, "steal-from-the-keldagrim-crafting-or-baker-s-sta")
		}
	case keldagrimGemStalls[stall]:
		if s.questStarted(player, questGiantDwarf) && inside(at, keldagrimBox) {
			s.fremennikComplete(player, "steal-from-the-keldagrim-gem-stall")
		}
	}
}

func (s *state) fremennikTrollStrongholdEntered(event *plugins.ZoneEvent) {
	if event != nil && fremennikActive(event.Player, nil) {
		s.fremennikComplete(event.Player, "enter-the-troll-stronghold")
	}
}

func (s *state) fremennikEagleArrived(payload any) {
	player := payloadPlayer(payload)
	eyrie, _ := payloadString(payload, "Eyrie")
	if fremennikActive(player, nil) && eyrie == "polar" &&
		s.questComplete(player, questEaglesPeak) {
		s.fremennikComplete(player, "travel-to-the-snowy-hunter-area-via-eagle")
	}
}

func (s *state) fremennikFairyRingLanded(payload any) {
	player := payloadPlayer(payload)
	source, _ := payloadString(payload, "Source")
	code, _ := payloadString(payload, "Code")
	if !fremennikActive(player, nil) || source != "fairy-ring" ||
		!strings.EqualFold(code, "CIP") {
		return
	}
	if s.questComplete(player, questFremennikTrials) &&
		s.questStarted(player, questFairytaleII) {
		s.fremennikComplete(player, "travel-to-miscellania-by-fairy-ring")
	}
}

func (s *state) fremennikSpellArrival(payload any) {
	player := payloadPlayer(payload)
	name, _ := payloadString(payload, "Name")
	if !fremennikActive(player, nil) {
		return
	}
	switch strings.TrimSpace(strings.ToLower(name)) {
	case "trollheim teleport":
		if s.questComplete(player, questEadgarsRuse) {
			s.fremennikComplete(player, "teleport-to-trollheim")
		}
	case "waterbirth teleport":
		if s.questComplete(player, questLunarDiplomacy) {
			s.fremennikComplete(player, "teleport-to-waterbirth-island")
		}
	}
}

func (s *state) fremennikWaterFilled(payload any) {
	player := payloadPlayer(payload)
	itemID, _ := payloadInt(payload, "ItemID")
	name, _ := payloadString(payload, "Name")
	at, ok := payloadLocation(payload, "Location")
	if !fremennikActive(player, nil) || itemID != bucketItemID || !ok {
		return
	}
	if strings.EqualFold(name, "well") && inside(at, rellekkaWellBox) {
		s.fremennikComplete(player, "fill-a-bucket-with-water-at-the-rellekka-well")
	}
}

func (s *state) fremennikApprovalChanged(payload any) {
	player := payloadPlayer(payload)
	value, valueOK := payloadInt(payload, "Value")
	max, maxOK := payloadInt(payload, "Max")
	if player == nil || !valueOK || !maxOK {
		return
	}
	if value >= max {
		s.fremennikComplete(player, "obtain-100-support-from-your-kingdom-subjects")
	}
}

// fremennikLoginApproval is the login backfill: a player
// already at full approval is credited at login.
func (s *state) fremennikLoginApproval(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	request := map[string]any{"player": player, "value": nil}
	s.emit("miscellania:get-approval", request)
	if value, ok := request["value"].(int); ok && value >= miscellaniaApprovalMax {
		s.fremennikComplete(player, "obtain-100-support-from-your-kingdom-subjects")
	}
}

func (s *state) fremennikDialogueLine(payload any) {
	player := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "NpcId")
	text, _ := payloadString(payload, "Text")
	if player == nil || npcID != blastFurnaceForemanID ||
		text != "A human has level 60 smithing? How extraordinary!" {
		return
	}
	if !s.questStarted(player, questGiantDwarf) {
		return
	}
	if player.Skills() == nil ||
		player.Skills().MaxLevel(game.SkillSmithing) < 60 {
		return
	}
	s.fremennikComplete(player, "obtain-the-blast-furnace-foreman-s-permission-to")
}

func (s *state) fremennikShieldMade(payload any) {
	if player := payloadPlayer(payload); fremennikActive(player, nil) {
		s.fremennikComplete(player, "craft-a-neitiznot-shield-on-neitiznot")
	}
}

func (s *state) fremennikRunecrafted(payload any) {
	player := payloadPlayer(payload)
	runeID, _ := payloadInt(payload, "RuneID")
	if !fremennikActive(player, nil) || runeID != astralRuneItemID {
		return
	}
	rolls, _ := payloadInt(payload, "Rolls")
	amountPerEssence, _ := payloadInt(payload, "AmountPerEssence")
	bonusRunes, _ := payloadInt(payload, "BonusRunes")
	// Astral multiplies at 82; Ourania's single-rune rolls
	// are excluded by the multiplier.
	if rolls*amountPerEssence+bonusRunes >= 56 && amountPerEssence >= 2 &&
		s.questComplete(player, questLunarDiplomacy) {
		s.fremennikComplete(player, "craft-56-astral-runes-simultaneously-from-essenc")
	}
}

// fremennikGodWarsKill: TS also rejects a private area that
// is not the player's God Wars chamber; Go's godwars:kill
// producer already gates on inGodWars (dungeon tile or
// chamber member), and no chamber-membership query reaches
// this package, so a private area is accepted here.
func (s *state) fremennikGodWarsKill(payload any) {
	player := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "NpcId")
	faction, _ := payloadString(payload, "Faction")
	if player == nil || !fremennikActive(player, player.PrivateArea()) ||
		generalByFaction[faction] != npcID || npcID == 0 {
		return
	}
	s.fremennikRecordSet(player, fremennikGeneralsAttribute, faction,
		"kill-the-generals-of-armadyl-bandos-saradomin-an",
		len(generalByFaction), false)
}

// fremennikTaskCompleted resets the tiara sequence and the
// kings set when another task newly completes (the Wiki's
// notes; TS onDiaryTask).
func (s *state) fremennikTaskCompleted(payload any) {
	player := payloadPlayer(payload)
	diary, _ := payloadString(payload, "Diary")
	task, _ := payloadString(payload, "Task")
	if player == nil {
		return
	}
	if !(diary == fremennikDiary && task == "craft-a-tiara-from-scratch-in-rellekka") {
		player.SetAttribute(fremennikTiaraStageAttribute, 0)
	}
	if !(diary == fremennikDiary && task == "kill-each-of-the-dagannoth-kings") {
		player.SetAttribute(fremennikKingsAttribute, []string{})
	}
}

// --- FremennikLighthouseDiary -------------------------------------------

// fremennikLighthouseGate refuses the Waterbirth exit ladder
// before Horror from the Deep is complete (the Wiki gates
// the ladder itself, not just the task).
func (s *state) fremennikLighthouseGate(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Handled || event.ObjectID != lighthouseExitLadderID ||
		event.Location != lighthouseExitTile {
		return
	}
	player := event.Player
	if !fremennikActive(player, nil) ||
		s.questComplete(player, questHorrorFromTheDeep) {
		return
	}
	event.Handled = true
	player.SendMessage("You must complete Horror from the Deep before you can use this ladder.")
}

// fremennikLighthouseArrived credits the task only from the
// fifth-sublevel exit landing in the Lighthouse dungeon.
func (s *state) fremennikLighthouseArrived(payload any) {
	player := payloadPlayer(payload)
	objectID, _ := payloadInt(payload, "ObjectID")
	at, ok := payloadLocation(payload, "Location")
	if objectID != lighthouseExitLadderID || !fremennikActive(player, nil) ||
		!ok || at != lighthouseExitTile {
		return
	}
	if !inside(player.Location(), lighthouseDungeonBox) {
		return
	}
	if !s.questComplete(player, questHorrorFromTheDeep) {
		return
	}
	s.fremennikComplete(player, "visit-the-lighthouse-from-waterbirth-island")
}

// registerFremennik wires the Fremennik + Lighthouse
// listeners (NotedDrops.FremennikDiary rides registerNotedDrops).
func (s *state) registerFremennik(api *plugins.Api) {
	api.PersistAttribute(fremennikRockCrabsAttribute, 0)
	api.PersistAttribute(fremennikSnapeGrassAttribute, 0)
	api.PersistAttribute(fremennikAdamantiteAttribute, 0)
	api.PersistAttribute(fremennikTiaraStageAttribute, 0)
	api.PersistAttribute(fremennikOakChoppedAttribute, false)
	api.PersistAttribute(fremennikKingsAttribute, []string{})
	api.PersistAttribute(fremennikGeneralsAttribute, []string{})
	api.OnCustomEvent("shop:opened", s.fremennikShopOpened)
	api.OnCustomEvent("hunter:success", s.fremennikHunter)
	api.OnNpcDeath(s.fremennikNpcDeath)
	api.OnCustomEvent("ground-items:taken", s.fremennikGroundItemTaken)
	api.OnCustomEvent("mining:success", s.fremennikMined)
	api.OnCustomEvent("smelting:success", s.fremennikSmelted)
	api.OnCustomEvent("crafting:made", s.fremennikCrafted)
	api.OnCustomEvent("woodcutting:success", s.fremennikChopped)
	api.OnCustomEvent("firemaking:success", s.fremennikBurned)
	api.OnCustomEvent("herblore:made", s.fremennikMixed)
	api.OnCustomEvent("thieving:success", s.fremennikThieved)
	api.OnZoneEnter(zoneOf(trollStrongholdTop), s.fremennikTrollStrongholdEntered)
	api.OnZoneEnter(zoneOf(trollStrongholdCaves), s.fremennikTrollStrongholdEntered)
	api.OnZoneEnter(zoneOf(trollStrongholdPrison), s.fremennikTrollStrongholdEntered)
	api.OnCustomEvent("eagle-transport:arrived", s.fremennikEagleArrived)
	api.OnCustomEvent("teleport:landed", s.fremennikFairyRingLanded)
	api.OnCustomEvent("spell:teleport-arrival", s.fremennikSpellArrival)
	api.OnCustomEvent("water-source:filled", s.fremennikWaterFilled)
	api.OnCustomEvent("miscellania:approval-changed", s.fremennikApprovalChanged)
	api.OnPlayerLogin(s.fremennikLoginApproval)
	api.OnCustomEvent("npc-dialogue:line", s.fremennikDialogueLine)
	api.OnCustomEvent("fremennik-isles:shield-made", s.fremennikShieldMade)
	api.OnCustomEvent("runecrafting:success", s.fremennikRunecrafted)
	api.OnCustomEvent("godwars:kill", s.fremennikGodWarsKill)
	api.OnCustomEvent("diary:task-completed", s.fremennikTaskCompleted)
	api.OnBeforeObjectInteraction(s.fremennikLighthouseGate)
	api.OnCustomEvent("loc-teleports:arrived", s.fremennikLighthouseArrived)
}

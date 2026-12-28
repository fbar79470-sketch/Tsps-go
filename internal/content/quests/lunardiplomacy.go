package quests

import (
	"math"
	"strings"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lunar Diplomacy (members), ported from
// LunarDiplomacy.Quest.js (2,733 lines).
//
// Stage varbit 2448 (varp 823): 10 started, 20 seal, 30
// sailed to Pirates' Cove, 40 circled, 45 Jack hint, 50
// navigator blamed, 60 jinx, 70 Shultz lesson, 80 feast,
// 90 suspect mate, 100 suspect cabin boy, 110 symbols,
// 112-120 symbols rubbed out (by two), 125 Lunar Isle,
// 130 potion task, 140 potion given, 150 staff given,
// 155 kindling, 160 dream, 165 fight, 170 defeated, 175
// awake, 190 complete. Sibling varbits 2405-2447 mirror
// the persisted attributes below (symbols and pending
// symbol as comma-joined object keys; the Oneiromancer
// hand-ins and the six dream challenges as bitmasks).
//
// Requirements: The Fremennik Trials, Lost City, Rune
// Mysteries, Shilo Village; 5 Herblore, 61 Crafting, 40
// Defence, 49 Firemaking, 65 Magic, 60 Mining, 55
// Woodcutting. Rewards: 2 Quest Points; 5,000 Magic and
// 5,000 Runecraft XP; 50 astral runes; Seal of Passage;
// Lunar Isle, equipment and spellbook access.
//
// Gaps / approximations (fail closed, named):
//   - Dream minigames are dialogue-driven (started, then
//     talk again to complete; race via its action, emote
//     via its condition), exactly as upstream. Dream NPCs
//     are owner-only spawns on the z2 dream map; Jack is
//     an owner-only spawn (no world navigator exists).
//   - Stalagmites mine directly (no XP/level roll); the
//     lunar helm is smithed directly on an anvil; lunar
//     ore smelting defers to Smithing's furnace recipe
//     from stage 150 (the furnace is matched by object
//     definition name when a resolver is installed).
//   - Axe/pickaxe checks use known item-id sets instead
//     of upstream's definition-name match. Suqah leather
//     crafting does not consume thread. Jinx symbols: one
//     per listed ship object inside either ship box; the
//     exact five tiles are not enforced.
//   - No seal teleport-off rule, boat or town-entry
//     cutscenes; the lantern oil step is skipped; Baba
//     Yaga's trade menu opens no shop. Ship stairs land
//     on the first listed step without a blocked-tile
//     read (no RegionManager accessor in Go).
//   - The brazier-lit attribute is this quest's own
//     (Dream Mentor keeps quest.dream_mentor.brazier-lit);
//     both send varbit 2430.

const (
	lunarPage      = "Lunar Diplomacy"
	lunarStartHook = "quest:lunar-diplomacy:start"

	lunarVarp        = 823
	lunarVBStage     = 2448
	lunarVBEmote     = 2405
	lunarVBNum       = 2406
	lunarVBTree      = 2407
	lunarVBFloor     = 2408
	lunarVBSkill     = 2409
	lunarVBDice      = 2410
	lunarVBNumIntro  = 2416
	lunarVBTreeIntro = 2418
	lunarVBSkillIntr = 2424
	lunarVBSpoken    = 2429
	lunarVBBrazier   = 2430
	lunarVBSymbol    = 2431
	lunarVBGiven     = 2436
	lunarVBMonkCape  = 2444
	lunarVBMonkRing  = 2445
	lunarVBMonkAmul  = 2446
	lunarVBMonkTan   = 2447

	lunarStageStarted    = 10
	lunarStageSeal       = 20
	lunarStageSailed     = 30
	lunarStageCircled    = 40
	lunarStageJackHint   = 45
	lunarStageNavigator  = 50
	lunarStageJinx       = 60
	lunarStageShultz     = 70
	lunarStageFeast      = 80
	lunarStageSuspectM   = 90
	lunarStageSuspectB   = 100
	lunarStageSymbols    = 110
	lunarStageSymbolsDn  = 120
	lunarStageIsle       = 125
	lunarStagePotion     = 130
	lunarStagePotionGiv  = 140
	lunarStageStaffGiv   = 150
	lunarStageKindling   = 155
	lunarStageDream      = 160
	lunarStageFight      = 165
	lunarStageDefeated   = 170
	lunarStageAwake      = 175
	lunarStageComplete   = 190
	lunarJackShip        = 3861
	lunarCabinBoy        = 3856
	lunarBabaYaga        = 3837
	lunarPauline         = 3838
	lunarMeteora         = 3839
	lunarSelene          = 3841
	lunarRimae           = 3842
	lunarBeing           = 777
	lunarNumerator       = 779
	lunarExpert          = 780
	lunarPerceptive      = 781
	lunarGuide           = 782
	lunarFluke           = 783
	lunarMimic           = 784
	lunarMe              = 785
	lunarItemSeal        = 9083
	lunarItemLens        = 9066
	lunarItemLantern     = 9064
	lunarItemLanternLit  = 9065
	lunarItemFrame       = 4546
	lunarItemVialEmpty   = 9085
	lunarItemVialWater   = 9086
	lunarItemWakingVial  = 9087
	lunarItemGuamVial    = 9088
	lunarItemMarrVial    = 9089
	lunarItemGuamMarr    = 9090
	lunarItemTooth       = 9079
	lunarItemHide        = 9080
	lunarItemLeather     = 9081
	lunarItemGroundTooth = 9082
	lunarItemKindling    = 9094
	lunarItemSoaked      = 9095
	lunarItemStaffPt1    = 9091
	lunarItemStaffPt2    = 9092
	lunarItemStaffPt3    = 9093
	lunarItemStaff       = 9084
	lunarItemOre         = 9076
	lunarItemBar         = 9077
	lunarItemTiara       = 9103
	lunarItemHelm        = 9096
	lunarItemTorso       = 9097
	lunarItemLegs        = 9098
	lunarItemGloves      = 9099
	lunarItemBoots       = 9100
	lunarItemCape        = 9101
	lunarItemAmulet      = 9102
	lunarItemRing        = 9104
	lunarItemDramen      = 772
	lunarItemGuam        = 249
	lunarItemMarrentill  = 251
	lunarItemPestle      = 233
	lunarItemNeedle      = 1733
	lunarItemThread      = 1734
	lunarItemTinderbox   = 590
	lunarItemHammer      = 2347
	lunarItemSpade       = 952
	lunarItemCoins       = 995
	lunarItemBronzeAxe   = 1351
	lunarItemAstralRune  = 9075

	lunarObjAstralAltar = 34771
	lunarObjAirAltar    = 34760
	lunarObjWaterAltar  = 34762
	lunarObjEarthAltar  = 34763
	lunarObjFireAltar   = 34764
	lunarObjMyLife      = 16599
	lunarObjFlowers     = 1196
	lunarObjWaterSource = 14998
	lunarObjStairsBot   = 16945
	lunarObjStairsTop   = 16947
	lunarBrazierLitID   = 16811

	lunarAttrSymbols   = "quest.lunar_diplomacy.symbols"
	lunarAttrPending   = "quest.lunar_diplomacy.pending-symbol"
	lunarAttrGiven     = "quest.lunar_diplomacy.oneiro-given"
	lunarAttrBaba      = "quest.lunar_diplomacy.baba-intro"
	lunarAttrSelene    = "quest.lunar_diplomacy.selene-intro"
	lunarAttrMeteora   = "quest.lunar_diplomacy.meteora-intro"
	lunarAttrRimae     = "quest.lunar_diplomacy.rimae-intro"
	lunarAttrPauline   = "quest.lunar_diplomacy.pauline-intro"
	lunarAttrBrazier   = "quest.lunar_diplomacy.brazier-lit"
	lunarAttrBeing     = "quest.lunar_diplomacy.being-intro"
	lunarAttrChallenge = "quest.lunar_diplomacy.challenges"
	lunarTiaraDropKey  = "quest_lunardiplomacy"
)

var (
	lunarLokarIDs   = map[int]bool{3855: true, 6648: true, 9306: true, 3854: true}
	lunarBrundtIDs  = map[int]bool{8048: true, 8145: true, 8153: true, 8161: true, 8169: true, 9263: true, 9265: true, 9266: true, 9267: true, 9268: true, 9278: true, 9279: true, 3926: true, 7318: true, 9269: true}
	lunarBentleyIDs = map[int]bool{6649: true, 6650: true, 3857: true}
	lunarCabinIDs   = map[int]bool{lunarCabinBoy: true, 6162: true}
	lunarCrewSlugs  = map[int]string{
		3856: "cabin-boy", 3858: "beefy-burns", 3859: "eagle-eye-shultz",
		3860: "first-mate-davey-boy", 3861: "birds-eye-jack", 3862: "picarron-pete",
		3864: "bedread-the-bold", 3866: "tommy-2-times", 3867: "murky-pat",
		3868: "jack-sails", 3870: "betty-b-boppin", 3871: "beedy-eye-jones",
		3872: "jenny-blade", 3873: "lecherous-lee", 3874: "sticky-sanders",
	}
	lunarOneiroIDs   = map[int]bool{3835: true, 8049: true, 8158: true, 8166: true, 8174: true}
	lunarBeingIDs    = map[int]bool{lunarBeing: true, 778: true}
	lunarMeIDs       = map[int]bool{lunarMe: true, 786: true}
	lunarSuqahIDs    = map[int]bool{787: true, 788: true, 789: true, 790: true, 791: true, 792: true, 793: true}
	lunarLanternIDs  = map[int]bool{4544: true, 4545: true, 4546: true, 4547: true, 4548: true, 4549: true, 4550: true}
	lunarStalagmites = map[int]bool{15250: true, 15251: true}
	lunarBraziers    = map[int]bool{17025: true, 16810: true, 16811: true, 16808: true, 16809: true}
	lunarSinks       = map[int]bool{16704: true, 16705: true}
	lunarSymbolObjs  = map[int]bool{16938: true, 16939: true, 16941: true, 16975: true, 16891: true, 16862: true, 16863: true, 16865: true}
	lunarPlatforms   = map[int]bool{16632: true, 16633: true, 16634: true, 16635: true, 16636: true, 16637: true}
	lunarAnvilIDs    = map[int]bool{2031: true, 2672: true, 2097: true}
	lunarAxeIDs      = map[int]bool{1351: true, 1353: true, 1355: true, 1357: true, 1359: true, 1361: true, 6739: true, 13241: true, 23675: true}
	lunarPickaxeIDs  = map[int]bool{1265: true, 1267: true, 1269: true, 1271: true, 1273: true, 1275: true, 11920: true, 13243: true, 23677: true}

	lunarRellekkaDock  = game.Location{X: 2620, Y: 3693, Z: 0}
	lunarCoveDocks     = game.Location{X: 2213, Y: 3795, Z: 0}
	lunarIsleDocks     = game.Location{X: 2118, Y: 3894, Z: 0}
	lunarDreamEntry    = game.Location{X: 1761, Y: 5090, Z: 2}
	lunarDreamExit     = game.Location{X: 2149, Y: 3869, Z: 0}
	lunarRingTile      = game.Location{X: 2090, Y: 3877, Z: 0}
	lunarJackCoveTile  = game.Location{X: 2224, Y: 3790, Z: 0}
	lunarJackLunarTile = game.Location{X: 2140, Y: 3899, Z: 0}
	lunarDreamCentre   = game.Location{X: 1760, Y: 5088, Z: 2}
	lunarMeTile        = game.Location{X: 1764, Y: 5092, Z: 2}
	lunarShipBoxes     = [][4]int{{2130, 3884, 2150, 3920}, {2205, 3780, 2235, 3820}}
	lunarDreamSpawns   = []struct {
		id, x, y int
	}{
		{lunarBeing, 1762, 5089}, {lunarNumerator, 1786, 5066}, {lunarExpert, 1787, 5079},
		{lunarPerceptive, 1765, 5112}, {lunarGuide, 1734, 5111}, {lunarFluke, 1737, 5068},
		{lunarMimic, 1770, 5070},
	}
	lunarPlatformLinks = []struct{ x, y, tx, ty int }{
		{1751, 5080, 1737, 5066}, {1751, 5095, 1734, 5109}, {1764, 5098, 1765, 5110},
		{1765, 5079, 1770, 5068}, {1768, 5080, 1786, 5064}, {1770, 5088, 1787, 5077},
		{1773, 5070, 1786, 5064},
	}
	// Hand-in order: helm, cape, amulet, torso, gloves,
	// boots, trousers, ring (varbits 2436-2443 in order).
	lunarGivenItems = []int{
		lunarItemHelm, lunarItemCape, lunarItemAmulet, lunarItemTorso,
		lunarItemGloves, lunarItemBoots, lunarItemLegs, lunarItemRing,
	}
	lunarGivenSteps = map[string]int{
		"Xkld-c": 0, "v49byn": 1, "fyzpa5": 2, "I_YEkw": 3,
		"I9GEFm": 4, "dThWTV": 5, "QKXEla": 6, "0JK6TX": 7,
	}
	lunarLostSteps = map[string]int{
		"8CB0D5": 0, "bD32x8": 3, "7aZ9A5": 6, "NO8fFX": 4,
		"Ytfm_P": 5, "g23gZP": 1, "OexXBx": 2, "BzXgp-": 7,
	}
	lunarReplacementSteps = map[string]int{
		"rSaPSD": 0, "2vyh9u": 3, "Hu6CJp": 6, "W84mby": 4,
		"0pCQAg": 5, "wRY0WN": 1, "lrDU0g": 2, "xQ1LfM": 7,
	}
	lunarSymbolSteps    = map[string]int{"bV84hf": 0, "teW44a": 1, "yDfJDc": 2, "KyZD5w": 3, "sJO6ZZ": 4}
	lunarChallengeSteps = map[string]int{"BQo8YI": 0, "tkYqSR": 1, "zLllWz": 2, "U-czsD": 3, "t1XUsL": 4, "kJyxCu": 5}
	lunarChallengeAfter = []string{
		"visiting-the-dream-world-talking-to-the-ethereal-being-after-completing-the-woodcutting-trial",
		"visiting-the-dream-world-talking-to-the-ethereal-being-after-winning-the-race",
		"visiting-the-dream-world-talking-to-ethereal-being-after-finishing-the-number-puzzle",
		"visiting-the-dream-world-talking-to-the-ethereal-being-after-finishing-the-emote-challenge",
		"visiting-the-dream-world-talking-to-the-ethereal-being-after-finishing-the-dice-puzzle",
		"visiting-the-dream-world-talking-to-the-ethereal-being-after-finishing-the-memory-puzzle",
	}
	lunarChallengeVarbits = []int{lunarVBTree, lunarVBSkill, lunarVBNum, lunarVBEmote, lunarVBDice, lunarVBFloor}
	lunarNoSpaceSteps     = map[string]bool{
		"pbv8wa": true, "HMhfrf": true, "p58bPl": true, "fALgrL": true, "3Y38H6": true,
		"dcxk0k": true, "uaEdIa": true, "fDDv2-": true, "S3JBPg": true, "Bo8uYb": true,
		"u2Z4yT": true, "Y6Ms41": true, "XEKJgl": true, "t0DKof": true, "ACTec0": true,
		"TGBE_k": true, "6_kZ4Q": true,
	}
	lunarFalseSteps = map[string]bool{
		"7a7rqR": true, "ePtAns": true, "qauKyj": true, "gOFPnU": true,
		"_ivUya": true, "cIIQOf": true, "1eOdjH": true, "QVabbc": true,
		"dAdHHT": true, "hJaZXC": true, "wVQR7j": true, "bnzkn0": true,
		"EGce4M": true, "8KkPgr": true,
	}
	lunarEmoteSteps = map[string]bool{
		"jWfih2": true, "675j-9": true, "oumczS": true, "AeddfT": true, "eqgwkv": true,
	}
	lunarCeremonialSlots = []struct{ slot, item int }{
		{game.HeadSlot, lunarItemHelm}, {game.CapeSlot, lunarItemCape},
		{game.AmuletSlot, lunarItemAmulet}, {game.WeaponSlot, lunarItemStaff},
		{game.BodySlot, lunarItemTorso}, {game.LegSlot, lunarItemLegs},
		{game.HandsSlot, lunarItemGloves}, {game.FeetSlot, lunarItemBoots},
		{game.RingSlot, lunarItemRing},
	}
)

// Challenge bit layout in lunarAttrChallenge: done bits
// 0-5, reported bits 6-11, started bits 12-17, in the
// order tree, race, number, emote, dice, memory.
const (
	lunarChTree = iota
	lunarChRace
	lunarChNumber
	lunarChEmote
	lunarChDice
	lunarChMemory
)

type lunarDiplomacy struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	dream map[*game.Player][]*game.NPC
	boss  map[*game.Player]*game.NPC
	jack  map[*game.Player]*game.NPC
}

func (q *lunarDiplomacy) stageOf(p *game.Player) int { return q.quest.GetStage(p) }

func (q *lunarDiplomacy) setStage(p *game.Player, value int) {
	if q.stageOf(p) != value {
		q.quest.SetStage(p, value)
	}
}

func (q *lunarDiplomacy) between(p *game.Player, min, max int) bool {
	stage := q.stageOf(p)
	return stage >= min && stage < max
}

func lunarHeld(p *game.Player, itemID int) bool { return p81Has(p, itemID, 1) }

func lunarNear(loc, tile game.Location, radius int) bool {
	return math.Abs(float64(loc.X-tile.X)) <= float64(radius) &&
		math.Abs(float64(loc.Y-tile.Y)) <= float64(radius)
}

func lunarInShipBox(loc game.Location) bool {
	for _, box := range lunarShipBoxes {
		if loc.X >= box[0] && loc.Y >= box[1] && loc.X <= box[2] && loc.Y <= box[3] {
			return true
		}
	}
	return false
}

func (q *lunarDiplomacy) inDream(p *game.Player) bool {
	loc := p.Location()
	return loc.Z == 2 && loc.X >= 1690 && loc.X <= 1860 && loc.Y >= 5030 && loc.Y <= 5180
}

func lunarPageGuard(pages []game.TranscriptPageRef) bool {
	if len(pages) == 0 {
		return true
	}
	for _, page := range pages {
		if page.Page == lunarPage {
			return true
		}
	}
	return false
}

func (q *lunarDiplomacy) symbolList(p *game.Player) []string {
	raw, _ := p.GetAttribute(lunarAttrSymbols).(string)
	if raw == "" {
		return nil
	}
	return strings.Split(raw, ",")
}

func (q *lunarDiplomacy) symbolCount(p *game.Player) int {
	if count := len(q.symbolList(p)); count < 5 {
		return count
	}
	return 5
}

func (q *lunarDiplomacy) givenMask(p *game.Player) int { return p81Attr(p, lunarAttrGiven) }

func (q *lunarDiplomacy) givenCount(p *game.Player) int {
	count := 0
	for bit := 0; bit < 8; bit++ {
		if q.givenMask(p)&(1<<bit) != 0 {
			count++
		}
	}
	return count
}

func (q *lunarDiplomacy) challengeMask(p *game.Player) int {
	return p81Attr(p, lunarAttrChallenge)
}

func (q *lunarDiplomacy) challengeDone(p *game.Player, index int) bool {
	return q.challengeMask(p)&(1<<index) != 0
}

func (q *lunarDiplomacy) challengeStarted(p *game.Player, index int) bool {
	return q.challengeMask(p)&(1<<(12+index)) != 0
}

func (q *lunarDiplomacy) setChallengeBit(p *game.Player, bit int) {
	p.SetAttribute(lunarAttrChallenge, q.challengeMask(p)|(1<<bit))
}

func (q *lunarDiplomacy) markChallenge(p *game.Player, index int) {
	q.setChallengeBit(p, index)
	q.syncVarbits(p)
}

func (q *lunarDiplomacy) allChallengesDone(p *game.Player) bool {
	return q.challengeMask(p)&0x3f == 0x3f
}

func (q *lunarDiplomacy) allChallengesReported(p *game.Player) bool {
	return q.challengeMask(p)&(0x3f<<6) == 0x3f<<6
}

func (q *lunarDiplomacy) brazierLit(p *game.Player) bool {
	return p81Flag(p, lunarAttrBrazier)
}

func (q *lunarDiplomacy) wearingCeremonial(p *game.Player) bool {
	for _, entry := range lunarCeremonialSlots {
		if p.Equipment().ItemAt(entry.slot).ID() != entry.item {
			return false
		}
	}
	return true
}

func lunarHasLunarVial(p *game.Player) bool {
	for _, id := range []int{lunarItemVialEmpty, lunarItemVialWater, lunarItemGuamVial, lunarItemMarrVial, lunarItemGuamMarr} {
		if lunarHeld(p, id) {
			return true
		}
	}
	return false
}

func lunarHasAnyOf(p *game.Player, ids map[int]bool) bool {
	for id := range ids {
		if lunarHeld(p, id) {
			return true
		}
	}
	return false
}

func (q *lunarDiplomacy) meetsRequirements(p *game.Player) bool {
	return k132aQuestComplete(q.rt, p, "fremennik_trials") &&
		k132aQuestComplete(q.rt, p, "lost_city") &&
		k132aQuestComplete(q.rt, p, "rune_mysteries") &&
		k132aQuestComplete(q.rt, p, "shilo_village") &&
		p.Skills().MaxLevel(game.SkillHerblore) >= 5 &&
		p.Skills().MaxLevel(game.SkillCrafting) >= 61 &&
		p.Skills().MaxLevel(game.SkillDefence) >= 40 &&
		p.Skills().MaxLevel(game.SkillFiremaking) >= 49 &&
		p.Skills().MaxLevel(game.SkillMagic) >= 65 &&
		p.Skills().MaxLevel(game.SkillMining) >= 60 &&
		p.Skills().MaxLevel(game.SkillWoodcutting) >= 55
}

func (q *lunarDiplomacy) syncVarbits(p *game.Player) {
	count := q.symbolCount(p)
	for i := 0; i < 5; i++ {
		value := 0
		if i < count {
			value = 2
		}
		pogSendVarbit(p, lunarVBSymbol+i, value)
	}
	for index, varbit := range lunarChallengeVarbits {
		value := 0
		if q.challengeDone(p, index) {
			switch index {
			case lunarChNumber:
				value = 6
			case lunarChEmote, lunarChDice:
				value = 5
			default:
				value = 1
			}
		}
		pogSendVarbit(p, varbit, value)
	}
	pogSendVarbit(p, lunarVBTreeIntro, boolInt(q.challengeDone(p, lunarChTree)))
	pogSendVarbit(p, lunarVBSkillIntr, boolInt(q.challengeDone(p, lunarChRace)))
	pogSendVarbit(p, lunarVBNumIntro, boolInt(q.challengeDone(p, lunarChNumber)))
	pogSendVarbit(p, lunarVBSpoken, boolInt(p81Flag(p, lunarAttrBeing)))
	for bit := 0; bit < 8; bit++ {
		pogSendVarbit(p, lunarVBGiven+bit, boolInt(q.givenMask(p)&(1<<bit) != 0))
	}
	pogSendVarbit(p, lunarVBMonkCape, boolInt(p81Flag(p, lunarAttrPauline)))
	pogSendVarbit(p, lunarVBMonkRing, boolInt(p81Flag(p, lunarAttrSelene)))
	pogSendVarbit(p, lunarVBMonkAmul, boolInt(p81Flag(p, lunarAttrMeteora)))
	pogSendVarbit(p, lunarVBMonkTan, boolInt(p81Flag(p, lunarAttrRimae)))
	if q.stageOf(p) >= lunarStageStaffGiv {
		pogSendVarbit(p, lunarVBBrazier, boolInt(q.brazierLit(p)))
	}
}

func (q *lunarDiplomacy) ferry(p *game.Player, route string, fallback game.Location) {
	request := &FerriesTravelEvent{Player: p, Route: route}
	q.api.EmitCustomEvent("ferries:travel", request)
	if !request.Handled {
		p81Move(p, fallback)
	}
}

func (q *lunarDiplomacy) play(p *game.Player, npcID int, variant string) bool {
	return q.rt.startTranscript(p, npcID, lunarPage, variant, nil)
}

// ---- variant selection ----

func (q *lunarDiplomacy) selectLokar(p *game.Player, npc *game.NPC) string {
	stage := q.stageOf(p)
	loc := p.Location()
	if npc != nil {
		loc = npc.Location()
	}
	hasSeal := lunarHeld(p, lunarItemSeal)
	switch {
	case stage >= lunarStageSailed:
		if lunarNear(loc, lunarRellekkaDock, 12) {
			if hasSeal {
				return "pirates-cove-talking-to-lokar-searunner-in-rellekka-after-visiting-pirates-cove-with-a-seal-of-passage"
			}
			return "pirates-cove-talking-to-lokar-searunner-in-rellekka-after-visiting-pirates-cove-without-a-seal-of-passage"
		}
		return "pirates-cove-talking-to-lokar-searunner-at-pirates-cove"
	case stage >= lunarStageSeal:
		if hasSeal {
			return "getting-started-returning-to-lokar-searunner-holding-the-seal-of-passage"
		}
		return "getting-started-returning-to-lokar-searunner-after-losing-the-seal-of-passage"
	case stage >= lunarStageStarted:
		return "getting-started-talking-to-lokar-searunner-before-getting-the-seal-of-passage"
	}
	return "getting-started-talking-to-lokar-searunner"
}

func (q *lunarDiplomacy) selectBrundt(p *game.Player) string {
	stage := q.stageOf(p)
	switch {
	case stage >= lunarStageComplete:
		if !lunarHeld(p, lunarItemSeal) {
			return "getting-started-talking-to-brundt-the-chieftain-after-losing-the-seal-of-passage"
		}
		return "post-quest-talking-to-brundt-the-chieftain-after-the-quest"
	case stage >= lunarStageSeal:
		if lunarHeld(p, lunarItemSeal) {
			return "getting-started-talking-to-brundt-the-chieftain-holding-the-seal-of-passage"
		}
		return "getting-started-talking-to-brundt-the-chieftain-after-losing-the-seal-of-passage"
	case stage >= lunarStageStarted:
		return "getting-started-talking-to-brundt-the-chieftain-before-getting-the-seal-of-passage"
	}
	return ""
}

func (q *lunarDiplomacy) talkToBrundt(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ClickType != 1 ||
		!lunarBrundtIDs[event.NpcID] {
		return false
	}
	variant := q.selectBrundt(event.Player)
	if variant == "" {
		return false
	}
	return q.rt.startTranscript(event.Player, event.NpcID, lunarPage, variant, event.NPC)
}

func (q *lunarDiplomacy) selectBentley(p *game.Player, npc *game.NPC) string {
	stage := q.stageOf(p)
	switch {
	case stage >= lunarStageIsle:
		loc := p.Location()
		if npc != nil {
			loc = npc.Location()
		}
		if lunarInShipBox(loc) && lunarNear(loc, lunarCoveDocks, 40) {
			return "lunar-isle-talking-to-captain-bentley-on-pirates-cove-after-visiting-lunar-isle"
		}
		return "lunar-isle-talking-to-captain-bentley-on-lunar-isle"
	case stage >= lunarStageSymbolsDn:
		return "pirates-cove-talking-to-captain-bentley-after-removing-the-jinx"
	case stage >= lunarStageSymbols:
		return "pirates-cove-talking-to-the-crew-after-learning-about-the-symbols-captain-bentley"
	case stage >= lunarStageSuspectB:
		return "pirates-cove-talking-to-the-crew-after-suspecting-the-cabin-boy-captain-bentley"
	case stage >= lunarStageSuspectM:
		return "pirates-cove-talking-to-the-crew-after-suspecting-the-first-mate-captain-bentley"
	case stage >= lunarStageFeast:
		return "pirates-cove-talking-to-the-crew-about-the-feast-captain-bentley"
	case stage >= lunarStageShultz:
		return "pirates-cove-talking-to-the-crew-while-in-search-of-the-jinx-captain-bentley"
	case stage >= lunarStageJinx:
		return "pirates-cove-talking-to-the-crew-after-learning-about-the-jinx-captain-bentley"
	case stage >= lunarStageNavigator:
		return "pirates-cove-talking-to-the-crew-after-suggesting-it-s-the-navigator-s-fault-captain-bentley"
	case stage >= lunarStageJackHint:
		return "pirates-cove-talking-to-captain-bentley-after-speaking-with-birds-eye-jack"
	case stage >= lunarStageCircled:
		return "pirates-cove-talking-to-captain-bentley-after-sailing-in-a-circle"
	}
	return "pirates-cove-talking-to-captain-bentley-before-setting-sail"
}

func (q *lunarDiplomacy) selectJack(p *game.Player) string {
	stage := q.stageOf(p)
	q.ensureJack(p)
	switch {
	case stage >= lunarStageIsle:
		return "pirates-cove-talking-to-the-crew-after-sailing-to-lunar-isle-bird-s-eye-jack"
	case stage >= lunarStageSymbolsDn:
		return "pirates-cove-talking-to-the-crew-after-removing-the-jinx-bird-s-eye-jack"
	case stage >= lunarStageSymbols:
		return "pirates-cove-talking-to-the-crew-after-learning-about-the-symbols-bird-s-eye-jack"
	case stage >= lunarStageSuspectB:
		return "pirates-cove-talking-to-the-crew-after-suspecting-the-cabin-boy-bird-s-eye-jack"
	case stage >= lunarStageSuspectM:
		return "pirates-cove-talking-to-the-crew-after-suspecting-the-first-mate-birds-eye-jack"
	case stage >= lunarStageFeast:
		return "pirates-cove-talking-to-the-crew-about-the-feast-birds-eye-jack"
	case stage >= lunarStageShultz:
		return "pirates-cove-talking-to-the-crew-while-in-search-of-the-jinx-birds-eye-jack"
	case stage >= lunarStageJinx:
		return "pirates-cove-talking-to-the-crew-after-learning-about-the-jinx-birds-eye-jack"
	case stage >= lunarStageNavigator:
		q.setStage(p, lunarStageJinx)
		return "pirates-cove-talking-to-birds-eye-jack-after-suggesting-it-s-the-navigator-s-fault"
	case stage >= lunarStageJackHint:
		return "pirates-cove-talking-to-birds-eye-jack-at-the-captain-s-suggestion-talking-to-birds-eye-jack-again"
	case stage >= lunarStageCircled:
		q.setStage(p, lunarStageJackHint)
		return "pirates-cove-talking-to-birds-eye-jack-at-the-captain-s-suggestion"
	}
	return "pirates-cove-talking-to-the-crew-before-setting-sail-birds-eye-jack"
}

func lunarCrewVariant(family, slug string) string {
	return "pirates-cove-talking-to-the-crew-" + family + "-" + slug
}

func (q *lunarDiplomacy) selectCrew(p *game.Player, npcID int) string {
	slug, ok := lunarCrewSlugs[npcID]
	if !ok {
		return ""
	}
	stage := q.stageOf(p)
	switch {
	case stage >= lunarStageIsle:
		if slug == "birds-eye-jack" {
			slug = "bird-s-eye-jack"
		}
		return lunarCrewVariant("after-sailing-to-lunar-isle", slug)
	case stage >= lunarStageSymbolsDn:
		if slug == "birds-eye-jack" {
			return lunarCrewVariant("after-removing-the-jinx", "bird-s-eye-jack")
		}
		switch slug {
		case "lecherous-lee", "cabin-boy", "sticky-sanders", "jack-sails", "murky-pat",
			"jenny-blade", "tommy-2-times", "bedread-the-bold", "beedy-eye-jones", "betty-b-boppin":
			return lunarCrewVariant("after-removing-the-jinx", slug)
		}
		return lunarCrewVariant("after-removing-the-jinx", "other-crewmembers")
	case stage >= lunarStageSymbols:
		switch slug {
		case "lecherous-lee", "sticky-sanders":
			slug = "lecherous-lee-or-sticky-sanders"
		case "eagle-eye-shultz", "beefy-burns":
			slug = "eagle-eye-shultz-or-beefy-burns"
		case "first-mate-davey-boy", "picarron-pete":
			slug = "first-mate-davey-boy-or-picarron-pete"
		case "birds-eye-jack":
			slug = "bird-s-eye-jack"
		}
		return lunarCrewVariant("after-learning-about-the-symbols", slug)
	case stage >= lunarStageSuspectB:
		switch slug {
		case "cabin-boy":
			return "pirates-cove-talking-to-the-cabin-boy-after-suspecting-him"
		case "birds-eye-jack":
			return lunarCrewVariant("after-suspecting-the-cabin-boy", "bird-s-eye-jack")
		case "captain-bentley", "bedread-the-bold", "beefy-burns":
			return lunarCrewVariant("after-suspecting-the-cabin-boy", slug)
		}
		return lunarCrewVariant("after-suspecting-the-cabin-boy", "other-crewmembers")
	case stage >= lunarStageSuspectM:
		if slug == "first-mate-davey-boy" {
			q.setStage(p, lunarStageSuspectB)
			return "pirates-cove-talking-to-first-mate-davey-boy-after-suspecting-him"
		}
		return lunarCrewVariant("after-suspecting-the-first-mate", slug)
	case stage >= lunarStageFeast:
		if slug == "lecherous-lee" {
			q.setStage(p, lunarStageSuspectM)
			return "pirates-cove-talking-to-lecherous-lee-about-the-feast"
		}
		return lunarCrewVariant("about-the-feast", slug)
	case stage >= lunarStageShultz:
		if slug == "beefy-burns" {
			q.setStage(p, lunarStageFeast)
			return "pirates-cove-talking-to-beefy-burns-while-in-search-of-the-jinx"
		}
		return lunarCrewVariant("while-in-search-of-the-jinx", slug)
	case stage >= lunarStageJinx:
		if slug == "eagle-eye-shultz" {
			q.setStage(p, lunarStageShultz)
			return "pirates-cove-talking-to-eagle-eye-shultz-after-learning-about-the-jinx"
		}
		return lunarCrewVariant("after-learning-about-the-jinx", slug)
	case stage >= lunarStageNavigator:
		return lunarCrewVariant("after-suggesting-it-s-the-navigator-s-fault", slug)
	case stage >= lunarStageCircled:
		return lunarCrewVariant("after-sailing-in-a-circle", slug)
	}
	switch slug {
	case "cabin-boy", "eagle-eye-shultz", "first-mate-davey-boy", "birds-eye-jack", "beefy-burns":
		return lunarCrewVariant("before-setting-sail", slug)
	}
	return lunarCrewVariant("after-sailing-in-a-circle", slug)
}

func (q *lunarDiplomacy) missingCeremonial(p *game.Player) bool {
	if !lunarHeld(p, lunarItemKindling) && !lunarHeld(p, lunarItemSoaked) {
		return true
	}
	if !lunarHeld(p, lunarItemWakingVial) || !lunarHeld(p, lunarItemStaff) {
		return true
	}
	for _, id := range lunarGivenItems {
		if !lunarHeld(p, id) {
			return true
		}
	}
	return false
}

func (q *lunarDiplomacy) selectOneiromancer(p *game.Player) string {
	stage := q.stageOf(p)
	switch {
	case stage >= lunarStageComplete:
		return "post-quest-talking-to-the-oneiromancer-after-the-quest"
	case stage >= lunarStageDefeated:
		return "finishing-up-talking-to-the-oneiromancer-after-defeating-me"
	case stage >= lunarStageDream:
		if q.allChallengesDone(p) {
			return "visiting-the-dream-world-talking-to-the-oneiromancer-after-completing-the-6-challenges"
		}
		return "visiting-the-dream-world-talking-to-the-oneiromancer-after-entering-the-dream-world"
	case stage >= lunarStageKindling:
		if q.missingCeremonial(p) {
			return "obtaining-the-lunar-clothing-talking-to-the-oneironmancer-after-losing-some-items"
		}
		return "obtaining-the-lunar-clothing-talking-to-the-oneiromancer-after-getting-the-kindling"
	case stage >= lunarStageStaffGiv:
		return "obtaining-the-lunar-clothing-talking-to-oneiromancer-after-obtaining-some-lunar-clothing"
	case stage >= lunarStagePotionGiv:
		if lunarHeld(p, lunarItemStaff) {
			return "obtaining-the-lunar-clothing-talking-to-the-oneiromancer-while-holding-the-lunar-staff"
		}
		return "obtaining-the-lunar-staff-talking-to-the-oneiromancer-again"
	case stage >= lunarStagePotion:
		if lunarHeld(p, lunarItemWakingVial) {
			return "obtaining-the-lunar-staff-talking-to-the-oneiromancer-with-a-waking-sleep-vial"
		}
		if lunarHasLunarVial(p) {
			return "obtaining-the-waking-sleep-potion-talking-to-the-oneiromancer-again"
		}
		return "obtaining-the-waking-sleep-potion-talking-to-the-oneiromancer-without-a-waking-sleep-vial"
	case stage >= lunarStageIsle:
		if !lunarHeld(p, lunarItemSeal) {
			p.SendMessage("You need your Seal of Passage before the Oneiromancer will begin the ceremony.")
			return "obtaining-the-waking-sleep-potion-talking-to-the-oneiromancer"
		}
		q.setStage(p, lunarStagePotion)
		return "obtaining-the-waking-sleep-potion-talking-to-the-oneiromancer"
	}
	return ""
}

func (q *lunarDiplomacy) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	if len(ctx.Pages) > 0 {
		found := false
		for _, page := range ctx.Pages {
			if page.Page == lunarPage {
				found = true
			}
		}
		if !found {
			return nil
		}
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := q.stageOf(p)
	variant := ""
	switch {
	case lunarLokarIDs[npcID]:
		variant = q.selectLokar(p, ctx.NPC)
	case lunarBrundtIDs[npcID]:
		variant = q.selectBrundt(p)
	case lunarBentleyIDs[npcID]:
		variant = q.selectBentley(p, ctx.NPC)
	case npcID == lunarJackShip:
		variant = q.selectJack(p)
	case lunarCrewSlugs[npcID] != "":
		variant = q.selectCrew(p, npcID)
	case lunarOneiroIDs[npcID]:
		variant = q.selectOneiromancer(p)
	case npcID == lunarBabaYaga:
		if stage >= lunarStageIsle {
			if stage < lunarStagePotionGiv {
				if p81Flag(p, lunarAttrBaba) {
					variant = "obtaining-the-waking-sleep-potion-talking-to-baba-yaga-again"
				} else {
					variant = "obtaining-the-waking-sleep-potion-talking-to-baba-yaga"
				}
			} else {
				variant = "lunar-isle-talking-to-baba-yaga-after-after-arriving-to-lunar-isle"
			}
		}
	case npcID == lunarPauline:
		if stage >= lunarStageIsle {
			p.SetAttribute(lunarAttrPauline, true)
			if stage >= lunarStageStaffGiv && !lunarHeld(p, lunarItemCape) {
				variant = "obtaining-the-lunar-clothing-talking-to-pauline-polaris-to-get-the-lunar-cape"
			} else {
				variant = "obtaining-the-lunar-clothing-talking-to-pauline-polaris-after-guessing-her-alias-name-correctly"
			}
		}
	case npcID == lunarMeteora:
		if stage >= lunarStageIsle {
			switch {
			case stage < lunarStageStaffGiv || lunarHeld(p, lunarItemAmulet):
				variant = "lunar-isle-talking-to-meteora"
			case lunarHeld(p, lunarItemTiara):
				variant = "obtaining-the-lunar-clothing-talking-to-meteora-while-holding-the-tiara"
			case !p81Flag(p, lunarAttrMeteora):
				p.SetAttribute(lunarAttrMeteora, true)
				variant = "obtaining-the-lunar-clothing-talking-to-meteora-about-the-amulet"
			default:
				variant = "obtaining-the-lunar-clothing-talking-to-meteora-before-getting-the-tiara"
			}
		}
	case npcID == lunarSelene:
		if stage >= lunarStageIsle {
			if stage >= lunarStageStaffGiv && !lunarHeld(p, lunarItemRing) &&
				p81Flag(p, lunarAttrSelene) {
				variant = "obtaining-the-lunar-clothing-talking-to-selene-after-getting-the-clue-for-the-ring"
			} else {
				variant = "obtaining-the-lunar-clothing-talking-to-selene-to-get-the-ring"
			}
		}
	case npcID == lunarRimae:
		if stage >= lunarStageIsle {
			if stage >= lunarStageStaffGiv {
				p.SetAttribute(lunarAttrRimae, true)
				if lunarHeld(p, lunarItemHide) {
					variant = "obtaining-the-lunar-clothing-talking-to-rimae-sirsalis-while-holding-suqah-hides"
				} else {
					variant = "obtaining-the-lunar-clothing-talking-to-rimae-sirsalis-before-getting-suqah-hides"
				}
			} else {
				p.SetAttribute(lunarAttrRimae, true)
				variant = "obtaining-the-lunar-clothing-talking-to-rimae-sirsalis-about-the-ceremonial-clothes"
			}
		}
	case stage >= lunarStageDream && lunarBeingIDs[npcID]:
		switch {
		case stage >= lunarStageDefeated:
			variant = "visiting-the-dream-world-talking-to-the-ethereal-being-after-defeating-me"
		case stage >= lunarStageFight:
			variant = "visiting-the-dream-world-talking-to-the-ethereal-being-after-learning-about-the-final-challenge"
		default:
			pending := -1
			for index := 0; index < 6; index++ {
				if q.challengeDone(p, index) && q.challengeMask(p)&(1<<(6+index)) == 0 {
					pending = index
					break
				}
			}
			switch {
			case pending >= 0:
				q.setChallengeBit(p, 6+pending)
				variant = lunarChallengeAfter[pending]
			case q.allChallengesReported(p):
				variant = "visiting-the-dream-world-continued-conversation-with-the-ethereal-being-after-finishing-all-the-challenges"
			case !p81Flag(p, lunarAttrBeing):
				p.SetAttribute(lunarAttrBeing, true)
				variant = "visiting-the-dream-world-talking-to-the-ethereal-being-in-the-dream-world"
			default:
				variant = "visiting-the-dream-world-talking-to-the-ethereal-being-again"
			}
		}
	case stage >= lunarStageDream && npcID == lunarPerceptive:
		switch {
		case q.challengeDone(p, lunarChTree):
			variant = "visiting-the-dream-world-talking-to-the-ethereal-perceptive-again"
		case q.challengeStarted(p, lunarChTree):
			q.markChallenge(p, lunarChTree)
			variant = "visiting-the-dream-world-winning-the-competition"
		default:
			variant = "visiting-the-dream-world-talking-to-the-ethereal-perceptive"
		}
	case stage >= lunarStageDream && npcID == lunarExpert:
		if q.challengeStarted(p, lunarChRace) && !q.challengeDone(p, lunarChRace) {
			q.markChallenge(p, lunarChRace)
			variant = "visiting-the-dream-world-winning-the-race"
		} else {
			variant = "visiting-the-dream-world-talking-to-the-ethereal-expert"
		}
	case stage >= lunarStageDream && npcID == lunarNumerator:
		switch {
		case q.challengeDone(p, lunarChNumber):
			variant = "visiting-the-dream-world-talking-to-ethereal-numerator-after-receiving-a-sequence"
		case q.challengeStarted(p, lunarChNumber):
			q.markChallenge(p, lunarChNumber)
			variant = "visiting-the-dream-world-finishing-the-last-sequence"
		default:
			q.setChallengeBit(p, 12+lunarChNumber)
			variant = "visiting-the-dream-world-talking-to-the-ethereal-numerator"
		}
	case stage >= lunarStageDream && npcID == lunarFluke:
		switch {
		case q.challengeDone(p, lunarChDice):
			variant = "visiting-the-dream-world-talking-to-the-ethereal-fluke-again"
		case q.challengeStarted(p, lunarChDice):
			q.markChallenge(p, lunarChDice)
			variant = "visiting-the-dream-world-finishing-the-dice-puzzle"
		default:
			q.setChallengeBit(p, 12+lunarChDice)
			variant = "visiting-the-dream-world-talking-to-the-ethereal-fluke"
		}
	case stage >= lunarStageDream && npcID == lunarGuide:
		switch {
		case q.challengeDone(p, lunarChMemory):
			variant = "visiting-the-dream-world-talking-to-the-ethereal-guide"
		case q.challengeStarted(p, lunarChMemory):
			q.markChallenge(p, lunarChMemory)
			variant = "visiting-the-dream-world-reaching-the-end-of-the-path"
		default:
			q.setChallengeBit(p, 12+lunarChMemory)
			variant = "visiting-the-dream-world-talking-to-the-ethereal-guide"
		}
	case stage >= lunarStageDream && npcID == lunarMimic:
		if q.challengeStarted(p, lunarChEmote) && !q.challengeDone(p, lunarChEmote) {
			variant = "visiting-the-dream-world-using-the-correct-emote"
		} else {
			variant = "visiting-the-dream-world-talking-to-the-ethereal-mimic"
		}
	default:
		return nil
	}
	if variant == "" {
		return nil
	}
	return p81Variant(lunarPage, variant)
}

// ---- conditions ----

func (q *lunarDiplomacy) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	stepID := event.StepID
	if lunarNoSpaceSteps[stepID] {
		return p81Answer(p81FreeSlots(p) == 0)
	}
	if lunarFalseSteps[stepID] {
		return p81Answer(false)
	}
	if bit, ok := lunarGivenSteps[stepID]; ok {
		return p81Answer(q.stageOf(p) == lunarStageStaffGiv &&
			q.givenMask(p)&(1<<bit) == 0 && lunarHeld(p, lunarGivenItems[bit]))
	}
	if bit, ok := lunarLostSteps[stepID]; ok {
		return p81Answer(q.between(p, lunarStageKindling, lunarStageComplete) &&
			q.givenCount(p) == 8 && !k132aOwns(p, lunarGivenItems[bit]))
	}
	if count, ok := lunarSymbolSteps[stepID]; ok {
		return p81Answer(q.symbolCount(p) == count)
	}
	if index, ok := lunarChallengeSteps[stepID]; ok {
		return p81Answer(q.challengeDone(p, index))
	}
	if lunarEmoteSteps[stepID] {
		return p81Answer(stepID == "eqgwkv" && q.challengeStarted(p, lunarChEmote))
	}
	switch stepID {
	case "KxhOJ0", "TVf6v-", "dzXdii":
		return p81Answer(!lunarHeld(p, lunarItemSeal))
	case "LzKm31":
		return p81Answer(lunarHeld(p, lunarItemSeal))
	case "Vgk7Rd":
		return p81Answer(lunarHeld(p, lunarItemLens) &&
			(lunarHeld(p, lunarItemFrame) || lunarHeld(p, lunarItemLantern)))
	case "t_H1vo":
		return p81Answer(lunarHeld(p, lunarItemLantern) || lunarHeld(p, lunarItemLanternLit))
	case "_IbvpA":
		return p81Answer(!lunarHeld(p, lunarItemLens))
	case "RXAabR", "Y-2VRV", "G7EcK0":
		return p81Answer(p81FreeSlots(p) > 0)
	case "FmtD0s":
		return p81Answer(lunarHeld(p, lunarItemFrame) || lunarHeld(p, lunarItemLantern))
	case "6rhuqK", "Y3lkJM":
		return p81Answer(!lunarHeld(p, lunarItemFrame) && !lunarHeld(p, lunarItemLantern))
	case "uRl4W4":
		return p81Answer(lunarHeld(p, lunarItemLens))
	case "whemhk":
		hides := p.Inventory().GetAmount(lunarItemHide)
		return p81Answer(p.Inventory().GetAmount(lunarItemCoins) < hides*100)
	case "WOLXB-":
		return p81Answer(q.givenCount(p) < 8)
	case "5Nc7Zr":
		return p81Answer(q.givenCount(p) == 8)
	case "DlGcHU":
		return p81Answer(p81FreeSlots(p) < 11)
	case "DP04RI":
		return p81Answer(q.between(p, lunarStageKindling, lunarStageComplete) &&
			!lunarHeld(p, lunarItemStaff))
	case "Jivpuw":
		return p81Answer(q.between(p, lunarStageKindling, lunarStageComplete) &&
			!lunarHeld(p, lunarItemKindling) && !lunarHeld(p, lunarItemSoaked))
	case "2V5QKg":
		return p81Answer(q.between(p, lunarStageKindling, lunarStageComplete) &&
			!lunarHeld(p, lunarItemWakingVial))
	case "ecGB7P":
		return p81Answer(!q.brazierLit(p))
	case "3o6J8_":
		return p81Answer(!q.wearingCeremonial(p))
	case "6Ps_KA":
		return p81Answer(!lunarHasAnyOf(p, lunarAxeIDs))
	}
	return nil
}

// Condition-chosen side effects.
func (q *lunarDiplomacy) handleCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if _, ok := lunarSymbolSteps[event.StepID]; ok {
		q.revealPendingSymbol(p)
		return
	}
	if bit, ok := lunarGivenSteps[event.StepID]; ok {
		if q.stageOf(p) != lunarStageStaffGiv || q.givenMask(p)&(1<<bit) != 0 ||
			!lunarHeld(p, lunarGivenItems[bit]) {
			return
		}
		p81Delete(p, lunarGivenItems[bit], 1)
		p.SetAttribute(lunarAttrGiven, q.givenMask(p)|(1<<bit))
		pogSendVarbit(p, lunarVBGiven+bit, 1)
		return
	}
	switch event.StepID {
	case "DP04RI":
		if q.between(p, lunarStageKindling, lunarStageComplete) && !lunarHeld(p, lunarItemStaff) {
			if p81FreeSlots(p) < 1 {
				p.SendMessage("You need a free inventory space for the lunar staff.")
				return
			}
			p81Give(p, lunarItemStaff, 1)
		}
	case "Jivpuw":
		if q.between(p, lunarStageKindling, lunarStageComplete) &&
			!lunarHeld(p, lunarItemKindling) && !lunarHeld(p, lunarItemSoaked) {
			if p81FreeSlots(p) < 1 {
				p.SendMessage("You need a free inventory space for the kindling.")
				return
			}
			p81Give(p, lunarItemKindling, 1)
		}
	case "2V5QKg":
		if q.between(p, lunarStageKindling, lunarStageComplete) && !lunarHeld(p, lunarItemWakingVial) {
			if p81FreeSlots(p) < 1 {
				p.SendMessage("You need a free inventory space for the waking sleep vial.")
				return
			}
			p81Give(p, lunarItemWakingVial, 1)
		}
	case "eqgwkv":
		if q.inDream(p) && q.stageOf(p) >= lunarStageDream {
			q.markChallenge(p, lunarChEmote)
		}
	}
}

func (q *lunarDiplomacy) revealPendingSymbol(p *game.Player) {
	if !q.between(p, lunarStageSymbols, lunarStageIsle) {
		return
	}
	key, _ := p.GetAttribute(lunarAttrPending).(string)
	p.SetAttribute(lunarAttrPending, "")
	if key == "" {
		return
	}
	list := q.symbolList(p)
	for _, existing := range list {
		if existing == key {
			return
		}
	}
	list = append(list, key)
	p.SetAttribute(lunarAttrSymbols, strings.Join(list, ","))
	count := q.symbolCount(p)
	pogSendVarbit(p, lunarVBSymbol+count-1, 2)
	q.setStage(p, lunarStageSymbols+2*count)
}

// ---- choices ----

func (q *lunarDiplomacy) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || !lunarPageGuard(event.Pages) {
		return
	}
	p, npcID := event.Player, event.NPCID
	npcLoc := p.Location()
	if event.NPC != nil {
		npcLoc = event.NPC.Location()
	}
	switch event.Option {
	case "That's fine, I'm just going to Pirates' Cove.":
		if lunarLokarIDs[npcID] && q.stageOf(p) >= lunarStageSailed &&
			lunarNear(npcLoc, lunarRellekkaDock, 12) {
			p81Move(p, lunarCoveDocks)
		}
	case "Can you take me back to Rellekka?":
		if lunarLokarIDs[npcID] && q.stageOf(p) >= lunarStageSailed &&
			lunarInShipBox(npcLoc) && lunarNear(npcLoc, lunarCoveDocks, 40) {
			p81Move(p, lunarRellekkaDock)
		}
	case "Arrr! Yar! Let's be on our way, yar!":
		if !lunarLokarIDs[npcID] || q.stageOf(p) != lunarStageSeal {
			return
		}
		if !lunarHeld(p, lunarItemSeal) {
			p.SendMessage("Lokar will not sail without a Seal of Passage. Ask Brundt for a replacement.")
			return
		}
		q.sailToPiratesCove(p)
	case "Go now.":
		if lunarLokarIDs[npcID] && q.stageOf(p) >= lunarStageSeal && lunarHeld(p, lunarItemSeal) {
			p81Move(p, lunarCoveDocks)
		}
	case "Perhaps it's the Navigator's fault?":
		if lunarBentleyIDs[npcID] && q.stageOf(p) == lunarStageJackHint {
			q.setStage(p, lunarStageNavigator)
		}
	case "Ok, let's go!":
		if npcID == lunarPerceptive && q.inDream(p) && q.stageOf(p) >= lunarStageDream &&
			!q.challengeDone(p, lunarChTree) {
			q.setChallengeBit(p, 12+lunarChTree)
		}
	case "Suppose I may as well have a go.":
		if npcID == lunarMimic && q.inDream(p) && q.stageOf(p) >= lunarStageDream &&
			!q.challengeDone(p, lunarChEmote) {
			q.setChallengeBit(p, 12+lunarChEmote)
		}
	case "Of course. I'm ready.":
		if lunarBeingIDs[npcID] && q.inDream(p) &&
			q.between(p, lunarStageDream, lunarStageFight) && q.allChallengesDone(p) {
			q.startFinalFight(p)
		}
	case "That seems like a fair deal.":
		if npcID == lunarRimae && q.between(p, lunarStageStaffGiv, lunarStageKindling) {
			q.tanHides(p)
		}
	case "Jane Blud-Hagic-Maid":
		if npcID == lunarPauline && q.between(p, lunarStageStaffGiv, lunarStageKindling) {
			q.giveCape(p)
		}
	case "I'm looking for a ring.":
		if npcID == lunarSelene && q.between(p, lunarStageStaffGiv, lunarStageKindling) {
			p.SetAttribute(lunarAttrSelene, true)
			pogSendVarbit(p, lunarVBMonkRing, 1)
		}
	}
}

func (q *lunarDiplomacy) tanHides(p *game.Player) {
	hides := p.Inventory().GetAmount(lunarItemHide)
	if hides == 0 {
		p.SendMessage("You have no Suqah hides for Rimae to tan.")
		return
	}
	cost := hides * 100
	if p.Inventory().GetAmount(lunarItemCoins) < cost {
		p.SendMessage("Rimae needs " + itoa(cost) + " coins to tan " + itoa(hides) + " hides.")
		return
	}
	p81Delete(p, lunarItemCoins, cost)
	p81Delete(p, lunarItemHide, hides)
	p81Give(p, lunarItemLeather, hides)
	p.SendMessage("Rimae tans your Suqah hides.")
}

func (q *lunarDiplomacy) giveCape(p *game.Player) {
	if lunarHeld(p, lunarItemCape) {
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You do not have enough space for the cape.")
		return
	}
	p81Give(p, lunarItemCape, 1)
	p.SetAttribute(lunarAttrPauline, true)
	pogSendVarbit(p, lunarVBMonkCape, 1)
}

// ---- actions and lines ----

func (q *lunarDiplomacy) giveSeal(p *game.Player) {
	if lunarHeld(p, lunarItemSeal) {
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need a free inventory space for the Seal of Passage.")
		return
	}
	p81Give(p, lunarItemSeal, 1)
}

func (q *lunarDiplomacy) giveLens(p *game.Player) {
	if lunarHeld(p, lunarItemLens) || lunarHeld(p, lunarItemLantern) || lunarHeld(p, lunarItemLanternLit) {
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need a free inventory space for the emerald lens.")
		return
	}
	p81Give(p, lunarItemLens, 1)
}

func (q *lunarDiplomacy) giveLanternFrame(p *game.Player) {
	if lunarHeld(p, lunarItemFrame) || lunarHeld(p, lunarItemLantern) || lunarHeld(p, lunarItemLanternLit) {
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need a free inventory space for the lantern frame.")
		return
	}
	p81Give(p, lunarItemFrame, 1)
}

func (q *lunarDiplomacy) giveLunarVial(p *game.Player) {
	if lunarHasLunarVial(p) || lunarHeld(p, lunarItemWakingVial) {
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need a free inventory space for the special vial.")
		return
	}
	p81Give(p, lunarItemVialEmpty, 1)
}

func (q *lunarDiplomacy) finishClothesHandIn(p *game.Player) {
	if q.stageOf(p) != lunarStageStaffGiv {
		return
	}
	if q.givenCount(p) != 8 {
		p.SendMessage("You still need to hand over all eight pieces of lunar clothing.")
		return
	}
	if p81FreeSlots(p) < 11 {
		p.SendMessage("You need more inventory space to carry everything back.")
		return
	}
	p.SetAttribute(lunarAttrGiven, 0xff)
	for _, id := range lunarGivenItems {
		p81Give(p, id, 1)
	}
	p81Give(p, lunarItemStaff, 1)
	p81Give(p, lunarItemWakingVial, 1)
	if !lunarHeld(p, lunarItemKindling) && !lunarHeld(p, lunarItemSoaked) {
		p81Give(p, lunarItemKindling, 1)
	}
	q.setStage(p, lunarStageKindling)
	q.syncVarbits(p)
}

func (q *lunarDiplomacy) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || !lunarPageGuard(event.Pages) {
		return
	}
	if event.Kind == "message" {
		return
	}
	p, npcID := event.Player, event.NPCID
	npcLoc := p.Location()
	if event.NPC != nil {
		npcLoc = event.NPC.Location()
	}
	if bit, ok := lunarReplacementSteps[event.StepID]; ok {
		event.Handled = true
		if !q.between(p, lunarStageKindling, lunarStageComplete) ||
			q.givenMask(p)&(1<<bit) == 0 || k132aOwns(p, lunarGivenItems[bit]) {
			return
		}
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You need a free inventory space for the replacement.")
			return
		}
		p81Give(p, lunarGivenItems[bit], 1)
		return
	}
	switch event.StepID {
	case "Zy03Vt", "1iO5AM":
		if lunarLokarIDs[npcID] && q.stageOf(p) >= lunarStageSailed &&
			lunarNear(npcLoc, lunarRellekkaDock, 12) {
			event.Handled = true
			q.ferry(p, "pirates-cove", lunarCoveDocks)
		}
	case "XRE4z2":
		if lunarLokarIDs[npcID] && q.stageOf(p) >= lunarStageSailed &&
			lunarInShipBox(npcLoc) && lunarNear(npcLoc, lunarCoveDocks, 40) {
			event.Handled = true
			q.ferry(p, "rellekka-lokar", lunarRellekkaDock)
		}
	case "szE3tO":
		if !lunarBentleyIDs[npcID] || q.stageOf(p) < lunarStageIsle {
			return
		}
		if !lunarHeld(p, lunarItemSeal) {
			p.SendMessage("Captain Bentley will not sail without a Seal of Passage.")
			return
		}
		if lunarInShipBox(npcLoc) && lunarNear(npcLoc, lunarCoveDocks, 40) {
			event.Handled = true
			q.ferry(p, "lunar-isle", lunarIsleDocks)
			q.ensureJack(p)
		}
	case "QIGQSG":
		if lunarBentleyIDs[npcID] && q.stageOf(p) >= lunarStageIsle &&
			lunarNear(npcLoc, lunarIsleDocks, 32) {
			event.Handled = true
			q.ferry(p, "pirates-cove-bentley", lunarCoveDocks)
		}
	case "jJ33Bh":
		if q.stageOf(p) != lunarStageStarted {
			return
		}
		event.Handled = true
		q.giveSeal(p)
		if lunarHeld(p, lunarItemSeal) {
			q.setStage(p, lunarStageSeal)
		}
	case "-i30_x":
		if q.stageOf(p) != lunarStageSuspectB {
			return
		}
		missing := 0
		if !lunarHeld(p, lunarItemLens) {
			missing++
		}
		if !lunarHeld(p, lunarItemFrame) {
			missing++
		}
		if missing > 0 && p81FreeSlots(p) < missing {
			p.SendMessage("You need two free inventory spaces for the emerald lens and lantern frame.")
			return
		}
		event.Handled = true
		q.giveLens(p)
		q.giveLanternFrame(p)
		hasLens := lunarHeld(p, lunarItemLens) || lunarHeld(p, lunarItemLantern) || lunarHeld(p, lunarItemLanternLit)
		hasFrame := lunarHeld(p, lunarItemFrame) || lunarHeld(p, lunarItemLantern) || lunarHeld(p, lunarItemLanternLit)
		if hasLens && hasFrame {
			q.setStage(p, lunarStageSymbols)
		}
	case "YeWGnS":
		if q.between(p, lunarStageSuspectB, lunarStageIsle) {
			event.Handled = true
			q.giveLens(p)
		}
	case "7DnFjZ":
		if q.between(p, lunarStageSuspectB, lunarStageIsle) {
			event.Handled = true
			q.giveLanternFrame(p)
		}
	case "LjKMYd":
		if q.stageOf(p) == lunarStageSailed {
			event.Handled = true
			q.setStage(p, lunarStageCircled)
		}
	case "2BWxI9", "2cuAAO", "5X1hUh", "7CiwxU", "N5TggJ", "MVfi59", "5yDZWh", "ryda55", "EZWPaK", "h8X6ps":
		event.Handled = true
	case "ML3CY4":
		if q.stageOf(p) != lunarStageSymbolsDn {
			return
		}
		if !lunarHeld(p, lunarItemSeal) {
			p.SendMessage("You need your Seal of Passage before you can land on Lunar Isle.")
			return
		}
		event.Handled = true
		q.setStage(p, lunarStageIsle)
		q.ferry(p, "lunar-isle", lunarIsleDocks)
		q.ensureJack(p)
	case "coPu8b":
		event.Handled = true
		q.completeBrazierCeremony(p)
	case "EJZ-fm":
		if q.stageOf(p) >= lunarStageDefeated {
			event.Handled = true
			q.leaveDream(p)
		}
	case "YcUAR4":
		if !q.inDream(p) || q.stageOf(p) < lunarStageDream {
			return
		}
		event.Handled = true
		q.markChallenge(p, lunarChRace)
		if record := q.rt.transcriptRecord(lunarPage); record != nil {
			event.Steps = record.Variants["visiting-the-dream-world-winning-the-race"]
		}
	}
}

func (q *lunarDiplomacy) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !lunarPageGuard(event.Pages) {
		return
	}
	p, npcID, text, stage := event.Player, event.NPCID, event.Text, q.stageOf(event.Player)
	switch {
	case lunarBrundtIDs[npcID]:
		if stage >= lunarStageStarted &&
			(strings.HasPrefix(text, "Then you had better take a replacement") ||
				strings.HasPrefix(text, "Ok, here you go.")) {
			q.giveSeal(p)
		}
	case npcID == lunarBabaYaga:
		if stage >= lunarStagePotion &&
			(strings.HasPrefix(text, "You'll also need a special vial") ||
				strings.HasPrefix(text, "You'll need 1 guam leaf")) {
			p.SetAttribute(lunarAttrBaba, true)
			q.giveLunarVial(p)
		}
	case lunarOneiroIDs[npcID]:
		switch {
		case strings.HasPrefix(text, "Well done, I'll take that for safe keeping.") &&
			stage == lunarStagePotion && lunarHeld(p, lunarItemWakingVial):
			p81Delete(p, lunarItemWakingVial, 1)
			q.setStage(p, lunarStagePotionGiv)
		case strings.HasPrefix(text, "Well done, pass it here.") &&
			stage == lunarStagePotionGiv && lunarHeld(p, lunarItemStaff):
			p81Delete(p, lunarItemStaff, 1)
			q.setStage(p, lunarStageStaffGiv)
		case strings.HasPrefix(text, "Now, I'm going to give you some magic kindling") &&
			stage == lunarStageStaffGiv:
			q.finishClothesHandIn(p)
		case strings.HasPrefix(text, "Well done! You must be rewarded for this great deed.") &&
			stage >= lunarStageAwake:
			if !lunarHeld(p, lunarItemSeal) {
				p.SendMessage("You need your Seal of Passage before the Oneiromancer can complete the ceremony.")
				return
			}
			if !q.quest.IsComplete(p) {
				q.quest.Complete(p, CompleteOptions{})
			}
		}
	case npcID == lunarMeteora && strings.HasPrefix(text, "Sure, yeah, gimmie it yo."):
		if q.between(p, lunarStageStaffGiv, lunarStageKindling) &&
			lunarHeld(p, lunarItemTiara) && !lunarHeld(p, lunarItemAmulet) {
			p81Delete(p, lunarItemTiara, 1)
			p81Give(p, lunarItemAmulet, 1)
		}
	case npcID == lunarPerceptive && strings.HasPrefix(text, "We ow you gonna chop dem troys?"):
		if !q.inDream(p) || stage < lunarStageDream ||
			lunarHeld(p, lunarItemBronzeAxe) || lunarHasAnyOf(p, lunarAxeIDs) {
			return
		}
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You need a free inventory space for the axe.")
			return
		}
		p81Give(p, lunarItemBronzeAxe, 1)
	}
}

func (q *lunarDiplomacy) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != lunarStartHook || !lunarLokarIDs[event.NPCID] ||
		q.stageOf(event.Player) != 0 {
		return
	}
	if !q.meetsRequirements(event.Player) {
		event.Player.SendMessage("You must have completed The Fremennik Trials, Lost City, Rune Mysteries and Shilo Village, and meet the quest's skill requirements, to help Lokar.")
		return
	}
	q.setStage(event.Player, lunarStageStarted)
}

// ---- items ----

func (q *lunarDiplomacy) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	lanternTask := q.between(p, lunarStageSuspectB, lunarStageIsle)
	potionTask := q.stageOf(p) >= lunarStagePotion
	clothesTask := q.between(p, lunarStageStaffGiv, lunarStageKindling)
	ceremony := q.between(p, lunarStageKindling, lunarStageComplete)
	swap := func(from []int, to int, message string) {
		event.Handled = true
		for _, id := range from {
			if !lunarHeld(p, id) {
				return
			}
		}
		for _, id := range from {
			p81Delete(p, id, 1)
		}
		p81Give(p, to, 1)
		p.SendMessage(message)
	}
	switch {
	case lanternTask && pair[lunarItemLens] && lunarPairHasLantern(pair):
		event.Handled = true
		if !lunarHeld(p, lunarItemLens) {
			return
		}
		lantern := 0
		for id := range pair {
			if lunarLanternIDs[id] || id == lunarItemLantern {
				lantern = id
			}
		}
		if lantern == 0 {
			return
		}
		if lunarHeld(p, lunarItemLantern) || lunarHeld(p, lunarItemLanternLit) {
			p.SendMessage("You already have an emerald lantern.")
			return
		}
		p81Delete(p, lunarItemLens, 1)
		p81Delete(p, lantern, 1)
		p81Give(p, lunarItemLantern, 1)
		p.SendMessage("You fit the emerald lens to the lantern.")
	case lanternTask && pair[lunarItemTinderbox] && (pair[lunarItemLantern] || pair[lunarItemLanternLit]):
		event.Handled = true
		if !lunarHeld(p, lunarItemLantern) {
			p.SendMessage("The emerald lantern is already lit.")
			return
		}
		p81Delete(p, lunarItemLantern, 1)
		p81Give(p, lunarItemLanternLit, 1)
		p.SendMessage("You light the emerald lantern.")
	case potionTask && pair[lunarItemGuam] && pair[lunarItemVialWater]:
		swap([]int{lunarItemGuam, lunarItemVialWater}, lunarItemGuamVial, "You add the guam leaf to the vial.")
	case potionTask && pair[lunarItemMarrentill] && pair[lunarItemGuamVial]:
		swap([]int{lunarItemMarrentill, lunarItemGuamVial}, lunarItemGuamMarr, "You add the marrentill to the vial.")
	case potionTask && pair[lunarItemPestle] && pair[lunarItemTooth]:
		event.Handled = true
		if lunarHeld(p, lunarItemTooth) {
			p81Delete(p, lunarItemTooth, 1)
			p81Give(p, lunarItemGroundTooth, 1)
			p.SendMessage("You grind the suqah tooth to dust.")
		}
	case potionTask && pair[lunarItemGroundTooth] && pair[lunarItemGuamMarr]:
		swap([]int{lunarItemGroundTooth, lunarItemGuamMarr}, lunarItemWakingVial,
			"You add the ground tooth to the vial. The waking sleep potion is ready.")
	case ceremony && pair[lunarItemWakingVial] && pair[lunarItemKindling]:
		swap([]int{lunarItemWakingVial, lunarItemKindling}, lunarItemSoaked, "You soak the kindling with the potion.")
	case clothesTask && pair[lunarItemNeedle] && pair[lunarItemLeather]:
		event.Handled = true
		q.openLeatherMenu(p)
	}
}

func lunarPairHasLantern(pair map[int]bool) bool {
	for id := range pair {
		if lunarLanternIDs[id] || id == lunarItemLantern {
			return true
		}
	}
	return false
}

func (q *lunarDiplomacy) openLeatherMenu(p *game.Player) {
	if !q.between(p, lunarStageStaffGiv, lunarStageKindling) {
		p.SendMessage("You are not ready to make lunar clothing yet.")
		return
	}
	if !lunarHeld(p, lunarItemNeedle) || !lunarHeld(p, lunarItemThread) {
		p.SendMessage("You need a needle and thread to craft lunar clothing.")
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need a free inventory space to craft lunar clothing.")
		return
	}
	makeItem := func(itemID int, name string) func() {
		return func() {
			if !lunarHeld(p, lunarItemLeather) {
				p.SendMessage("You need more suqah leather.")
				return
			}
			p81Delete(p, lunarItemLeather, 1)
			p81Give(p, itemID, 1)
			p.SendMessage("You craft a " + name + ".")
		}
	}
	q.api.SendMultiChatboxPrompt(p, "What would you like to make?",
		"Lunar torso", makeItem(lunarItemTorso, "Lunar torso"),
		"Lunar legs", makeItem(lunarItemLegs, "Lunar legs"),
		"Lunar gloves", makeItem(lunarItemGloves, "Lunar gloves"),
		"Lunar boots", makeItem(lunarItemBoots, "Lunar boots"))
}

func (q *lunarDiplomacy) lightCeremonialBrazier(p *game.Player, objectID int) bool {
	if q.stageOf(p) < lunarStageKindling {
		p.SendMessage("You are not ready to take part in the Moon Clan ceremony yet.")
		return false
	}
	if q.brazierLit(p) || objectID == lunarBrazierLitID {
		p.SendMessage("The brazier is already lit.")
		return false
	}
	if !lunarHeld(p, lunarItemTinderbox) {
		p.SendMessage("You need a tinderbox to light the brazier.")
		return false
	}
	p.SetAttribute(lunarAttrBrazier, true)
	pogSendVarbit(p, lunarVBBrazier, 1)
	p.SendMessage("You light the ceremonial brazier.")
	return true
}

func (q *lunarDiplomacy) completeBrazierCeremony(p *game.Player) bool {
	if !q.between(p, lunarStageKindling, lunarStageComplete) {
		return false
	}
	if !q.brazierLit(p) {
		p.SendMessage("You need to light the brazier first.")
		return false
	}
	if !q.wearingCeremonial(p) {
		p.SendMessage("You need to wear all of the lunar ceremonial equipment and hold the lunar staff.")
		return false
	}
	if !lunarHeld(p, lunarItemSoaked) {
		p.SendMessage("You need the soaked kindling.")
		return false
	}
	p81Delete(p, lunarItemSoaked, 1)
	q.enterDream(p)
	return true
}

func (q *lunarDiplomacy) digUpRing(p *game.Player) bool {
	if !q.between(p, lunarStageStaffGiv, lunarStageKindling) {
		p.SendMessage("You have no reason to dig up the Moon Clan's flowers.")
		return false
	}
	if lunarHeld(p, lunarItemRing) || q.givenMask(p)&(1<<7) != 0 {
		p.SendMessage("You already have the lunar ring.")
		return false
	}
	hasSpace := p81FreeSlots(p) > 0
	q.rt.startTranscriptSelect(p, lunarSelene, lunarPage,
		"obtaining-the-lunar-clothing-digging-up-the-lunar-ring", nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			for _, step := range steps {
				if step.Type == "condition" &&
					strings.Contains(strings.ToLower(step.Text), "has no inventory space") == !hasSpace {
					return step.Steps
				}
			}
			return steps
		})
	if hasSpace {
		p81Give(p, lunarItemRing, 1)
	}
	return true
}

func (q *lunarDiplomacy) digForRing(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != lunarItemSpade {
		return false
	}
	if !strings.EqualFold(event.Option, "dig") {
		return false
	}
	if !lunarNear(event.Player.Location(), lunarRingTile, 2) {
		return false
	}
	return q.digUpRing(event.Player)
}

func (q *lunarDiplomacy) objectName(p *game.Player, objectID int) string {
	if manager := q.api.GetObjectManager(); manager != nil {
		if definition := manager.Definition(objectID, p); definition != nil {
			return definition.Name()
		}
	}
	return ""
}

func (q *lunarDiplomacy) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, itemID, objectID := event.Player, event.ItemID, event.ObjectID
	switch {
	case itemID == lunarItemSpade && objectID == lunarObjFlowers &&
		lunarNear(event.Location, lunarRingTile, 2):
		event.Handled = true
		q.digUpRing(p)
	case itemID == lunarItemVialEmpty && (objectID == lunarObjWaterSource || lunarSinks[objectID]):
		event.Handled = true
		if q.stageOf(p) < lunarStagePotion {
			p.SendMessage("You have no reason to fill that vial yet.")
			return
		}
		if lunarHeld(p, lunarItemVialEmpty) {
			p81Delete(p, lunarItemVialEmpty, 1)
			p81Give(p, lunarItemVialWater, 1)
			p.SendMessage("You fill the vial with water.")
		}
	case itemID == lunarItemOre && q.objectName(p, objectID) == "Furnace":
		if q.stageOf(p) < lunarStageStaffGiv {
			event.Handled = true
			p.SendMessage("You are not ready to work lunar ore yet.")
		}
	case itemID == lunarItemBar && q.between(p, lunarStageStaffGiv, lunarStageKindling) &&
		(lunarAnvilIDs[objectID] || q.objectName(p, objectID) == "Anvil"):
		event.Handled = true
		if !lunarHeld(p, lunarItemBar) {
			return
		}
		if !lunarHeld(p, lunarItemHammer) {
			p.SendMessage("You need a hammer to work the lunar bar.")
			return
		}
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You need a free inventory space for the helm.")
			return
		}
		p81Delete(p, lunarItemBar, 1)
		p81Give(p, lunarItemHelm, 1)
		p.SendMessage("You hammer the lunar bar into a helm.")
	case itemID == lunarItemDramen || itemID == lunarItemStaffPt1 ||
		itemID == lunarItemStaffPt2 || itemID == lunarItemStaffPt3:
		if !q.between(p, lunarStagePotionGiv, lunarStageKindling) {
			return
		}
		next := 0
		switch {
		case objectID == lunarObjAirAltar && itemID == lunarItemDramen:
			next = lunarItemStaffPt1
		case objectID == lunarObjFireAltar && itemID == lunarItemStaffPt1:
			next = lunarItemStaffPt2
		case objectID == lunarObjWaterAltar && itemID == lunarItemStaffPt2:
			next = lunarItemStaffPt3
		case objectID == lunarObjEarthAltar && itemID == lunarItemStaffPt3:
			next = lunarItemStaff
		}
		if next == 0 {
			return
		}
		event.Handled = true
		p81Delete(p, itemID, 1)
		p81Give(p, next, 1)
	case lunarBraziers[objectID] && itemID == lunarItemTinderbox:
		event.Handled = true
		q.lightCeremonialBrazier(p, objectID)
	case lunarBraziers[objectID] && itemID == lunarItemSoaked:
		event.Handled = true
		if !q.between(p, lunarStageKindling, lunarStageComplete) {
			p.SendMessage("You are not ready to take part in the Moon Clan ceremony yet.")
			return
		}
		q.play(p, lunarBeing, "visiting-the-dream-world-using-soaked-kindling-on-the-brazier")
	case itemID == lunarItemLanternLit && lunarSymbolObjs[objectID] && lunarInShipBox(event.Location):
		if !q.between(p, lunarStageSymbols, lunarStageIsle) {
			return
		}
		key := itoa(objectID) + "@" + itoa(event.Location.X) + "," + itoa(event.Location.Y)
		for _, existing := range q.symbolList(p) {
			if existing == key {
				return
			}
		}
		event.Handled = true
		p.SetAttribute(lunarAttrPending, key)
		q.play(p, lunarCabinBoy, "pirates-cove-using-the-emerald-lantern-on-the-ship-s-scenery-if-the-scenery-has-a-symbol")
	}
}

// ---- objects ----

func (q *lunarDiplomacy) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, objectID := event.Player, event.ObjectID
	if event.Definition != nil {
		objectID = event.Definition.ID()
	}
	option := strings.ToLower(event.Option)
	switch {
	case lunarStalagmites[objectID] || lunarStalagmites[event.ObjectID]:
		if q.stageOf(p) < lunarStageStaffGiv {
			return
		}
		event.Handled = true
		if !lunarHasAnyOf(p, lunarPickaxeIDs) {
			p.SendMessage("You need a pickaxe to mine the stalagmite.")
			return
		}
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You need a free inventory space for the lunar ore.")
			return
		}
		p81Give(p, lunarItemOre, 1)
		p.SendMessage("You mine some lunar ore.")
	case objectID == lunarObjMyLife:
		if q.inDream(p) && q.stageOf(p) >= lunarStageDefeated {
			event.Handled = true
			q.play(p, lunarBeing, "visiting-the-dream-world-reading-my-life")
		}
	case lunarPlatforms[objectID] || lunarPlatforms[event.ObjectID]:
		if !q.inDream(p) {
			return
		}
		event.Handled = true
		loc := event.Location
		best := lunarPlatformLinks[0]
		bestDist := math.MaxFloat64
		for _, link := range lunarPlatformLinks {
			if link.x == loc.X && link.y == loc.Y {
				best = link
				break
			}
			if dist := math.Hypot(float64(link.x-loc.X), float64(link.y-loc.Y)); dist < bestDist {
				best, bestDist = link, dist
			}
		}
		here := p.Location()
		atCentre := math.Hypot(float64(here.X-lunarDreamCentre.X), float64(here.Y-lunarDreamCentre.Y)) <=
			math.Hypot(float64(here.X-best.tx), float64(here.Y-best.ty))
		if atCentre {
			p81Move(p, game.Location{X: best.tx, Y: best.ty, Z: 2})
		} else {
			p81Move(p, lunarDreamCentre)
		}
	case objectID == lunarObjAstralAltar:
		q.handleAstralAltar(event, option)
	case lunarBraziers[objectID] || lunarBraziers[event.ObjectID]:
		switch option {
		case "light":
			event.Handled = true
			q.lightCeremonialBrazier(p, objectID)
		case "add-kindling", "use-kindling", "use":
			event.Handled = true
			q.play(p, lunarBeing, "visiting-the-dream-world-using-soaked-kindling-on-the-brazier")
		}
	}
}

func (q *lunarDiplomacy) handleAstralAltar(event *plugins.ObjectInteractionEvent, option string) {
	p := event.Player
	if !q.quest.IsComplete(p) {
		if option != "craft-rune" && option != "pray" && option != "pray-at" {
			return
		}
		event.Handled = true
		variant := "lunar-isle-trying-to-pray-at-the-astral-altar"
		if option == "craft-rune" {
			variant = "lunar-isle-trying-to-craft-a-rune-at-the-astral-altar"
		}
		q.play(p, 3835, variant)
		return
	}
	if option != "pray" && option != "pray-at" {
		return
	}
	event.Handled = true
	wasLunar := p.Spellbook() == game.SpellbookLunar
	target := game.SpellbookLunar
	if wasLunar {
		target = game.SpellbookNormal
	}
	p.PerformAnimation(645, 0)
	empty := ""
	game.ChangeSpellbook(p, target, false, &empty)
	if p.Spellbook() != target {
		return
	}
	if wasLunar {
		p.SendMessage("Lunar spells deactivated!")
	} else {
		p.SendMessage("Lunar spells activated!")
	}
}

func (q *lunarDiplomacy) climbShipStairs(payload any) {
	event, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	loc := game.Location{}
	if event.Object != nil {
		loc = event.Object.Location()
	}
	if !lunarInShipBox(loc) {
		return
	}
	targetZ := -1
	switch {
	case event.ObjectID == lunarObjStairsBot && loc.Z == 2:
		targetZ = 3
	case event.ObjectID == lunarObjStairsTop && loc.Z == 3:
		targetZ = 2
	}
	if targetZ < 0 {
		return
	}
	// No blocked-tile read in Go; land south first, as
	// upstream's step order prefers.
	event.Handled = true
	p81Move(event.Player, game.Location{X: loc.X, Y: loc.Y - 1, Z: targetZ})
}

func (q *lunarDiplomacy) routeShipStairs(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil || event.Object == nil {
		return
	}
	if event.ObjectID != lunarObjStairsBot && event.ObjectID != lunarObjStairsTop {
		return
	}
	loc := event.Object.Location()
	if !lunarInShipBox(loc) {
		return
	}
	here := event.Player.Location()
	if event.ObjectID == lunarObjStairsBot {
		if loc.Z != 2 || here.Z != 2 ||
			math.Abs(float64(here.X-loc.X)) > 1 || math.Abs(float64(here.Y-loc.Y)) > 1 {
			return
		}
	} else if loc.Z != 3 {
		return
	}
	destination := here
	event.Destination = &destination
}

// ---- deaths and drops ----

func (q *lunarDiplomacy) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || lunarSuqahIDs[event.NpcID] ||
		!lunarMeIDs[event.NpcID] {
		return
	}
	p := event.Killer
	if tracked := q.boss[p]; tracked != nil && event.NPC != nil && tracked != event.NPC {
		return
	}
	delete(q.boss, p)
	if q.stageOf(p) == lunarStageFight {
		q.setStage(p, lunarStageDefeated)
	}
}

func (q *lunarDiplomacy) answerTiaraDrop(payload any) {
	event, ok := payload.(*npcdrops.QuestItemEvent)
	if !ok || event == nil || event.Player == nil || event.ItemID != lunarItemTiara ||
		event.QuestKey != lunarTiaraDropKey {
		return
	}
	p := event.Player
	allowed := q.quest.IsStarted(p) && !q.quest.IsComplete(p) &&
		q.between(p, lunarStageStaffGiv, lunarStageKindling) &&
		p81Flag(p, lunarAttrMeteora) && !lunarHeld(p, lunarItemTiara) &&
		!lunarHeld(p, lunarItemAmulet) && q.givenMask(p)&(1<<2) == 0
	event.Allowed = &allowed
}

// ---- dream / Jack spawns ----

func (q *lunarDiplomacy) sailToPiratesCove(p *game.Player) {
	if q.stageOf(p) != lunarStageSeal || !lunarHeld(p, lunarItemSeal) {
		return
	}
	q.setStage(p, lunarStageSailed)
	p81Move(p, lunarCoveDocks)
	q.ensureJack(p)
}

func (q *lunarDiplomacy) enterDream(p *game.Player) {
	if !q.between(p, lunarStageKindling, lunarStageComplete) {
		return
	}
	q.setStage(p, lunarStageDream)
	p81Move(p, lunarDreamEntry)
	q.spawnDreamNpcs(p)
}

func (q *lunarDiplomacy) leaveDream(p *game.Player) {
	if q.stageOf(p) < lunarStageDefeated {
		return
	}
	p81Move(p, lunarDreamExit)
	if q.stageOf(p) == lunarStageDefeated {
		q.setStage(p, lunarStageAwake)
	}
	q.removeDreamNpcs(p)
}

func (q *lunarDiplomacy) spawnDreamNpcs(p *game.Player) {
	q.removeDreamNpcs(p)
	var npcs []*game.NPC
	for _, spawn := range lunarDreamSpawns {
		if npc := p81SpawnOwner(q.api, spawn.id,
			game.Location{X: spawn.x, Y: spawn.y, Z: 2}, p); npc != nil {
			npcs = append(npcs, npc)
		}
	}
	q.dream[p] = npcs
}

func (q *lunarDiplomacy) removeDreamNpcs(p *game.Player) {
	for _, npc := range q.dream[p] {
		if npc != nil && npc.IsRegistered() {
			q.api.RemoveNpc(npc)
		}
	}
	delete(q.dream, p)
	if boss := q.boss[p]; boss != nil {
		if boss.IsRegistered() {
			q.api.RemoveNpc(boss)
		}
		delete(q.boss, p)
	}
}

func (q *lunarDiplomacy) startFinalFight(p *game.Player) {
	stage := q.stageOf(p)
	if !q.inDream(p) || stage < lunarStageDream || stage > lunarStageFight {
		return
	}
	if stage < lunarStageFight {
		if !q.allChallengesDone(p) {
			return
		}
		q.setStage(p, lunarStageFight)
	}
	if boss := q.boss[p]; boss != nil && boss.IsRegistered() {
		q.api.RemoveNpc(boss)
	}
	q.boss[p] = p81SpawnOwner(q.api, lunarMe, lunarMeTile, p)
}

func (q *lunarDiplomacy) reconcileDreamNpcs(p *game.Player) {
	q.removeDreamNpcs(p)
	if !q.inDream(p) || q.stageOf(p) < lunarStageDream {
		return
	}
	q.spawnDreamNpcs(p)
	if q.stageOf(p) == lunarStageFight {
		q.startFinalFight(p)
	}
}

func (q *lunarDiplomacy) ensureJack(p *game.Player) {
	if q.quest.IsComplete(p) || q.stageOf(p) < lunarStageSailed {
		if jack := q.jack[p]; jack != nil {
			if jack.IsRegistered() {
				q.api.RemoveNpc(jack)
			}
			delete(q.jack, p)
		}
		return
	}
	want := lunarJackCoveTile
	if q.stageOf(p) >= lunarStageIsle {
		want = lunarJackLunarTile
	}
	if jack := q.jack[p]; jack != nil && jack.IsRegistered() {
		if jack.Location() == want {
			return
		}
		q.api.RemoveNpc(jack)
	}
	q.jack[p] = p81SpawnOwner(q.api, lunarJackShip, want, p)
}

// ---- journal / rewards / login ----

func (q *lunarDiplomacy) buildJournal(_ *game.Player, _ *Quest, stage int, _ *Row) []string {
	switch {
	case stage >= lunarStageComplete:
		return []string{
			"<str>I travelled to Lunar Isle with Lokar's pirate crew and earned the</str>",
			"<str>trust of the Moon Clan by completing the ritual of the waking sleep.</str>",
			"<str>The Oneiromancer will now speak of peace with the Fremennik.</str>", "",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= lunarStageAwake:
		return []string{
			"<str>I completed the trials of the Dream World and defeated Me.</str>", "",
			"I should speak to the <col=800000>Oneiromancer</col> about what I learned.",
		}
	case stage >= lunarStageDefeated:
		return []string{
			"<str>I defeated Me in the Dream World.</str>", "",
			"I should read the <col=800000>My life</col> lectern to wake up.",
		}
	case stage >= lunarStageFight:
		return []string{
			"<str>All six lessons have been learned and the Ethereal Being set my</str>",
			"<str>final challenge: to face myself.</str>", "",
			"I must defeat <col=800000>Me</col> in the Dream World.",
		}
	case stage >= lunarStageDream:
		return []string{
			"<str>I lit the brazier with the soaked kindling and entered the Dream</str>",
			"<str>World to complete the six challenges.</str>", "",
			"Learn the lessons at the <col=800000>Ethereal Being's</col> challenge islands.",
		}
	case stage >= lunarStageKindling:
		return []string{
			"<str>I handed the Oneiromancer the Lunar staff and all eight pieces of</str>",
			"<str>ceremonial clothing, and she gave me the magic kindling.</str>", "",
			"Soak the <col=800000>kindling</col> with the waking sleep vial, wear all the",
			"lunar clothes and the staff, light the brazier in the centre of town",
			"and use the kindling on it.",
		}
	case stage >= lunarStageStaffGiv:
		return []string{
			"<str>The Oneiromancer asked for the full set of lunar clothing.</str>", "",
			"Get the <col=800000>helm</col> from lunar ore, the <col=800000>cape</col> from Pauline,",
			"the <col=800000>amulet</col> from Meteora, the <col=800000>ring</col> from Selene's",
			"buried flowers and the rest from tanned Suqah hides, then hand them in.",
		}
	case stage >= lunarStagePotionGiv:
		return []string{
			"<str>The Oneiromancer took the waking sleep potion and told me to imbue a</str>",
			"<str>Dramen staff at the air, fire, water and earth altars.</str>", "",
			"Bring her the finished <col=800000>Lunar staff</col>.",
		}
	case stage >= lunarStagePotion:
		return []string{
			"<str>The Oneiromancer asked me to make a potion of waking sleep.</str>", "",
			"Baba Yaga's vial needs a <col=800000>guam leaf</col>, <col=800000>marrentill</col> and a",
			"ground <col=800000>suqah tooth</col> in water. Suqah drops the ingredients.",
		}
	case stage >= lunarStageIsle:
		return []string{
			"<str>Captain Bentley sailed the Lady Zay to Lunar Isle.</str>", "",
			"The <col=800000>Oneiromancer</col> lives south-east of the town.",
		}
	case stage >= lunarStageSymbolsDn:
		return []string{
			"<str>I rubbed out all five of the cabin boy's jinx symbols.</str>", "",
			"Tell <col=800000>Captain Bentley</col> the jinx is lifted.",
		}
	case stage >= lunarStageSymbols:
		return []string{
			"<str>The cabin boy confessed and gave me an emerald lens and a lantern</str>",
			"<str>frame. I lit the emerald lantern and can see the symbols now.</str>", "",
			"Use the lit <col=800000>emerald lantern</col> on the ship's cannon, wallchart,",
			"chest, support and crate to rub the five symbols out.",
		}
	case stage >= lunarStageSuspectB:
		return []string{
			"<str>Davey-boy revealed the cabin boy was missing from the feast.</str>", "",
			"Confront the <col=800000>cabin boy</col>.",
		}
	case stage >= lunarStageSuspectM:
		return []string{
			"<str>Lecherous Lee saw the First Mate slip away from the feast.</str>", "",
			"Ask <col=800000>First mate 'Davey-boy'</col> what he was doing.",
		}
	case stage >= lunarStageFeast:
		return []string{
			"<str>Beefy Burns was the only crewman to stay aboard; the rest went to</str>",
			"<str>the Moon Clan feast, where the jinx must have been picked up.</str>", "",
			"Ask the crew about the <col=800000>feast</col>.",
		}
	case stage >= lunarStageShultz:
		return []string{
			"<str>'Eagle-eye' Shultz explained that someone must have offended the</str>",
			"<str>Moon Clan at the feast and brought a jinx on the ship.</str>", "",
			"Ask the crew what they remember of the <col=800000>feast</col>.",
		}
	case stage >= lunarStageJinx:
		return []string{
			"<str>'Birds-Eye' Jack revealed that the ship has been jinxed.</str>", "",
			"Find out who or what carries the <col=800000>jinx</col> from the crew.",
		}
	case stage >= lunarStageNavigator:
		return []string{
			"<str>Captain Bentley suggested I speak to the navigator again.</str>", "",
			"Confront <col=800000>'Birds-Eye' Jack</col> below deck.",
		}
	case stage >= lunarStageJackHint:
		return []string{
			"<str>Captain Bentley blamed the navigator for our failure to sail.</str>", "",
			"Tell him <col=800000>'Birds-Eye' Jack</col> is at fault, or ask to try again.",
		}
	case stage >= lunarStageCircled:
		return []string{
			"<str>The Lady Zay sailed in a huge circle and came right back.</str>", "",
			"Speak to <col=800000>Captain Bentley</col>, then the navigator he names.",
		}
	case stage >= lunarStageSailed:
		return []string{
			"<str>Lokar took me aboard the Lady Zay at Pirates' Cove.</str>", "",
			"Talk to <col=800000>Captain Bentley</col> about sailing to Lunar Isle.",
		}
	case stage >= lunarStageSeal:
		return []string{
			"<str>Brundt the Chieftain gave me a Seal of Passage for the Moon Clan.</str>", "",
			"Return to <col=800000>Lokar Searunner</col> at the Rellekka docks.",
		}
	case stage >= lunarStageStarted:
		return []string{
			"<str>Lokar Searunner wants passage to Lunar Isle and told me to ask</str>",
			"<str>Brundt the Chieftain for a Seal of Passage.</str>", "",
			"Talk to <col=800000>Brundt the Chieftain</col> in the Rellekka longhall.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Lokar Searunner</col> on the",
		"westernmost dock of <col=800000>Rellekka</col>.", "",
		"I must have completed <col=800000>The Fremennik Trials</col>, <col=800000>Lost City</col>,",
		"<col=800000>Rune Mysteries</col> and <col=800000>Shilo Village</col>, and have 5 Herblore,",
		"61 Crafting, 40 Defence, 49 Firemaking, 65 Magic, 60 Mining and",
		"55 Woodcutting.",
	}
}

func (q *lunarDiplomacy) grantReward(p *game.Player, _ *Quest, opts CompleteOptions) {
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillMagic, 5000)
		p.Skills().AddExperiences(game.SkillRunecrafting, 5000)
	}
	giveReward(p, lunarItemAstralRune, 50)
}

func (q *lunarDiplomacy) resetQuestState(p *game.Player) {
	p.SetAttribute(lunarAttrSymbols, "")
	p.SetAttribute(lunarAttrPending, "")
	p.SetAttribute(lunarAttrGiven, 0)
	p.SetAttribute(lunarAttrChallenge, 0)
	for _, attr := range []string{
		lunarAttrBaba, lunarAttrSelene, lunarAttrMeteora, lunarAttrRimae,
		lunarAttrPauline, lunarAttrBrazier, lunarAttrBeing,
	} {
		p.SetAttribute(attr, false)
	}
	q.removeDreamNpcs(p)
	q.ensureJack(p)
	if q.inDream(p) {
		p81Move(p, lunarDreamExit)
	}
	q.syncVarbits(p)
}

func registerLunarDiplomacy(rt *runtime, api *plugins.Api) *lunarDiplomacy {
	q := &lunarDiplomacy{
		rt: rt, api: api,
		dream: map[*game.Player][]*game.NPC{},
		boss:  map[*game.Player]*game.NPC{},
		jack:  map[*game.Player]*game.NPC{},
	}
	for _, attr := range []string{
		lunarAttrSymbols, lunarAttrPending, lunarAttrGiven, lunarAttrBaba,
		lunarAttrSelene, lunarAttrMeteora, lunarAttrRimae, lunarAttrPauline,
		lunarAttrBrazier, lunarAttrBeing, lunarAttrChallenge,
	} {
		api.PersistAttribute(attr)
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key: "lunar_diplomacy", Name: lunarPage,
		VarpID: lunarVarp, HasVarp: true,
		VarbitID: lunarVBStage, HasVarbit: true,
		StartedValue:    intPtr(lunarStageStarted),
		CompletionValue: intPtr(lunarStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillMagic, Amount: 5000, Label: "Magic"},
			{SkillID: game.SkillRunecrafting, Amount: 5000, Label: "Runecraft"},
		},
		ScrollItemID: intPtr(lunarItemAstralRune),
		OtherRewards: []string{
			"A Seal of Passage",
			"Access to Lunar Isle and the Lunar equipment",
			"Access to the Lunar spellbook and 50 astral runes",
		},
		BuildJournal: q.buildJournal,
		OnReward:     q.grantReward,
	})
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnNpcInteraction("Brundt the Chieftain", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkToBrundt,
	})
	api.OnCustomEvent("npc-dialogue:condition", q.handleCondition)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnCustomEvent("npc-dialogue:hook", q.handleHook)
	api.OnCustomEvent("ladders:climb", q.climbShipStairs)
	api.OnObjectRoute(q.routeShipStairs)
	noted := false
	api.OnItemOnItem(q.handleItemOnItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObject(q.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemActionNamed("Spade", map[string]plugins.ItemActionHandler{
		"Dig": q.digForRing,
	}, nil)
	api.OnObjectInteractionNamed("Stalagmite", map[string]plugins.ObjectInteractionHandler{
		"Mine": q.handleObjectNamed,
	})
	api.OnObjectInteractionNamed("Stalagmites", map[string]plugins.ObjectInteractionHandler{
		"Mine": q.handleObjectNamed,
	})
	api.OnObjectInteractionNamed("My life", map[string]plugins.ObjectInteractionHandler{
		"Read": q.handleObjectNamed,
	})
	api.OnObjectInteractionNamed("Platform", map[string]plugins.ObjectInteractionHandler{
		"Step-on": q.handleObjectNamed,
	})
	api.OnObjectInteractionNamed("Altar", map[string]plugins.ObjectInteractionHandler{
		"Craft-rune": q.handleObjectNamed, "Pray": q.handleObjectNamed, "Pray-at": q.handleObjectNamed,
	})
	api.OnObjectInteractionNamed("Ceremonial Brazier", map[string]plugins.ObjectInteractionHandler{
		"Light": q.handleObjectNamed,
	})
	api.OnObjectInteraction(q.handleObject)
	api.OnBeforeObjectInteraction(q.handleObject)
	api.OnCustomEvent("npc-drops:quest-item", q.answerTiaraDrop)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event == nil || event.Player == nil {
			return
		}
		q.syncVarbits(event.Player)
		q.reconcileDreamNpcs(event.Player)
		q.ensureJack(event.Player)
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event == nil || event.Player == nil {
			return
		}
		q.removeDreamNpcs(event.Player)
		if jack := q.jack[event.Player]; jack != nil {
			if jack.IsRegistered() {
				api.RemoveNpc(jack)
			}
			delete(q.jack, event.Player)
		}
	})
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			q.syncVarbits(p)
		}
	})
	api.OnCustomEvent("quest:stage-changed", func(payload any) {
		event, ok := payload.(*game.QuestStageChangedEvent)
		if !ok || event == nil || event.Player == nil || event.Key != "lunar_diplomacy" {
			return
		}
		if event.Stage == 0 {
			q.resetQuestState(event.Player)
			return
		}
		q.syncVarbits(event.Player)
		q.ensureJack(event.Player)
	})
	return q
}

func (q *lunarDiplomacy) handleObjectNamed(event *plugins.ObjectInteractionEvent) bool {
	q.handleObject(event)
	return event != nil && event.Handled
}

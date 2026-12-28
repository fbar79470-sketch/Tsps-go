package quests

import (
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Temple of the Eye (members), ported from
// TempleOfTheEye.Quest.js (3,645 lines).
//
// Stage varbit 13738 ("tote", varp 3405 bits 0-8): 5
// accepted, 10 amulet appraised, 15 tea in hand, 20 tea
// drunk / Abyss teleport offered, 25 in the Abyss, 30 Dark
// Mage working, 35 energy order, 40 order solved, 45
// incantation in hand, 50 Persten copied it, 55 amulet
// returned, 60 to Sedridor, 65 Sedridor has it, 70
// Traiborn, 75 riddles seen, 80 answer told, 85 riddle
// solved, 90 incantation begun, 95 portal open, 100
// explore the temple, 105 apprentices spoken to, 110
// vision over, 115 Guardians of the Rift tutorial, 120
// rift sealed, 125 debrief, 130 complete. The tutorial
// keeps its own progress attribute (varbit 13759) while
// the quest stage stays 115.
//
// Requirements: Enter the Abyss complete, 10 Runecraft
// (unboosted). Rewards: 1 Quest Point, 5,000 Runecraft XP
// (plus 4,210 during the quest, step by step), Guardians
// of the Rift access, a medium pouch if not already owned.
//
// Gaps / approximations (fail closed, named):
//   - No per-player instance copies: upstream builds them
//     from a captured template-squares JSON, which is a
//     verbatim data import and not ported. The player
//     stands on the real (unreachable) template squares
//     with owner-only NPC spawns, as upstream's own header
//     describes; two players on the same step can see each
//     other, never each other's NPCs. Tutorial locs are
//     per-player SendObject swaps over the map's own.
//   - Cutscenes are dialogue-driven: no camera tracks,
//     arrival walk-ins, locator/vision staging or screen
//     shake; the scene actions move the player and advance
//     the stage exactly where upstream's do. The incantation
//     cast and portal loc are owner-only spawns/swaps.
//   - The tutorial fight is staged without pathfinding:
//     one abyssal leech at a time stands at the barrier and
//     the player's rift guardians strike it down in four
//     swings (upstream's numbers are uncaptured anyway).
//   - Mining fragments and the workbench run as repeating
//     1-tick actions while the player stands still; the
//     pickaxe check uses known item-id sets instead of the
//     mining plugin's best-pickaxe emit (no Go payload type
//     is exported for it), and the swing interval is fixed.
//   - Altar trips are plain teleports (no colour-fade
//     overlay); guardian-essence crafting pays one rune per
//     essence (no runecrafting:altar-rune multiplier read).
//   - Hint arrows point at tiles, not entities. The floor
//     chisel/pickaxe ground items are not spawned; the
//     weak-cells table's Take-chisel and the chisel loc
//     hand the chisel over directly, and a bronze pickaxe
//     is given on tutorial entry if none is carried.
//   - Legacy 1-26 stage saves are migrated on login, as
//     upstream; the stage-schema marker is this quest's.

const (
	totePage = "Temple of the Eye"
	toteKey  = "temple_of_the_eye"

	toteVarp       = 3405
	toteVBStage    = 13738
	toteVBTutorial = 13759

	toteStageStarted    = 5
	toteStageAppraised  = 10
	toteStageTeaGiven   = 15
	toteStageTeaDrunk   = 20
	toteStageInAbyss    = 25
	toteStageDarkMage   = 30
	toteStageEnergy     = 35
	toteStageEnergyDone = 40
	toteStageIncant     = 45
	toteStageCopied     = 50
	toteStageAmuletBack = 55
	toteStageTower      = 60
	toteStageSedridor   = 65
	toteStageTraiborn   = 70
	toteStageRiddle     = 75
	toteStageRiddleTold = 80
	toteStageRiddleDone = 85
	toteStageIncantRdy  = 90
	toteStagePortalOpen = 95
	toteStageTemple     = 100
	toteStageApprentice = 105
	toteStageVision     = 110
	toteStageGuardian   = 115
	toteStageClosed     = 120
	toteStageFinal      = 125
	toteStageComplete   = 130

	// Tutorial progress (varbit 13759), in 5s.
	toteTutStart       = 0
	toteTutFelix       = 5
	toteTutTamara      = 10
	toteTutCell        = 15
	toteTutPileOne     = 20
	toteTutPiles       = 25
	toteTutEssence     = 30
	toteTutMindStones  = 35
	toteTutRepowered   = 40
	toteTutPoweredOne  = 45
	toteTutWaterStones = 50
	toteTutPoweredTwo  = 55
	toteTutMediumGuard = 60
	toteTutWaterTwo    = 65
	toteTutMediumCell  = 70
	toteTutClosed      = 115

	// NPC ids.
	totePerstenAlkharid = 11436
	totePerstenTower    = 11437
	totePerstenCutscene = 11438
	totePerstenTemple   = 11439
	toteDarkMage        = 2583
	toteTeaSeller       = 8687
	toteTraiborn        = 5081
	toteTraibornCut     = 11449
	toteCordeliaTower   = 11443
	toteCordeliaCut     = 11444
	toteCordeliaTemple  = 11445
	toteFelixTower      = 11446
	toteFelixCut        = 11447
	toteFelixTemple     = 11448
	toteTamaraTower     = 11440
	toteTamaraCut       = 11441
	toteTamaraTemple    = 11442
	toteGreatGuardian   = 11456
	toteGuardianScene   = 11455
	toteZachariah       = 11451
	toteAliya           = 11452
	toteSceneGuardian   = 11453
	toteSceneWalker     = 11454
	toteAbyssalLeech    = 11407
	toteWeakBarrierNPC  = 11419
	toteWeakElemGuard   = 11414
	toteWeakCatGuard    = 11408
	toteMediumElemGuard = 11415

	// Item ids.
	toteItemAmulet       = 26903
	toteItemTea          = 26904
	toteItemIncantation  = 26905
	toteItemBucketWater  = 1929
	toteItemFragments    = 26878
	toteItemEssence      = 26879
	toteItemCatStone     = 26880
	toteItemElemStone    = 26881
	toteItemUncharged    = 26882
	toteItemWeakCell     = 26883
	toteItemMediumCell   = 26884
	toteItemTalisman     = 26888
	toteItemChisel       = 1755
	toteItemBronzePick   = 1265
	toteItemMediumPouch  = 5510
	toteItemMediumPouch2 = 5511
	toteItemMindRune     = 558
	toteItemWaterRune    = 555

	// Object ids.
	toteObjAltarMind       = 34761
	toteObjAltarWater      = 34762
	toteObjExitMind        = 34749
	toteObjExitWater       = 34750
	toteObjTempleExit      = 43692
	toteObjBluePortal      = 43767
	toteObjBasementPortal  = 43765
	toteObjBasementParent  = 43841
	toteObjMindOpen        = 43822
	toteObjMindClosed      = 43813
	toteObjWaterOpen       = 43821
	toteObjWaterClosed     = 43810
	toteObjWeakCellTile    = 43740
	toteObjMediumCellTile  = 43741
	toteObjWeakBarrier     = 43745
	toteObjMediumBarrier   = 43747
	toteObjPileElem        = 43722
	toteObjPileCat         = 43723
	toteObjUnchargedCells  = 43731
	toteObjUnchargedCells2 = 43732
	toteObjWeakCells       = 43733
	toteObjInactiveTile    = 43738
	toteObjInactiveTile2   = 43739
	toteObjWorkbench       = 43754
	toteObjFloorChisel     = 47501

	totePuzzleGroup      = 291
	totePuzzleCloseUID   = (totePuzzleGroup << 16) | 3
	toteThingummywut     = 11
	toteFragmentsRound   = 5
	toteMiningXP         = 5
	totePileCraftingXP   = 80
	toteCreatureSwings   = 4
	toteFightInterval    = 4
	toteRunecraftReq     = 10
	toteSchemaVersion    = 2
	toteAbyssTeleportBit = 1
	toteTowerTeleportBit = 2
	toteCordeliaBit      = 1
	toteFelixBit         = 2
	toteTamaraBit        = 4

	// Persisted attributes (upstream's keys).
	toteAttrAskedWho    = "quest.temple_of_the_eye.asked-who"
	toteAttrDeclined    = "temple-of-the-eye:declined"
	toteAttrAmuletGiven = "quest.temple_of_the_eye.amulet-given"
	toteAttrIncantGiven = "quest.temple_of_the_eye.incantation-given"
	toteAttrPortalOpen  = "temple-of-the-eye:basement-portal-open"
	toteAttrTea         = "quest.temple_of_the_eye.tea"
	toteAttrTeleports   = "quest.temple_of_the_eye.teleports"
	toteAttrDarkMage    = "quest.temple_of_the_eye.dark-mage"
	toteAttrEnergyOrder = "quest.temple_of_the_eye.energy-order"
	toteAttrEnergyProg  = "quest.temple_of_the_eye.energy-progress"
	toteAttrTowerSeen   = "quest.temple_of_the_eye.tower-apprentices"
	toteAttrTempleSeen  = "quest.temple_of_the_eye.temple-apprentices"
	toteAttrMindBriefed = "quest.temple_of_the_eye.mind-briefed"
	toteAttrMagePost    = "quest.temple_of_the_eye.mage-postquest"
	toteAttrFelixPost   = "quest.temple_of_the_eye.felix-post-cutscene"
	toteAttrFelixCells  = "temple-of-the-eye:felix-cells"
	toteAttrFelixBench  = "temple-of-the-eye:felix-bench"
	toteAttrTutorial    = "temple-of-the-eye:tutorial"
	toteAttrSchema      = "temple-of-the-eye:stage-schema"
)

var (
	toteMageIDs = map[int]bool{
		2580: true, 2581: true, 2582: true, 4936: true,
		4937: true, 4938: true, 3228: true, 3229: true,
	}
	toteSedridorIDs = map[int]bool{11432: true, 11433: true, 11450: true}
	totePerstenIDs  = map[int]bool{
		totePerstenAlkharid: true, totePerstenTower: true,
		totePerstenCutscene: true, totePerstenTemple: true,
	}
	toteGuardianParts = map[int]bool{
		43715: true, 43716: true, 43717: true,
		43718: true, 43719: true, 43720: true,
	}
	totePickaxeIDs = map[int]bool{
		1265: true, 1267: true, 1269: true, 1271: true, 1273: true,
		1275: true, 11920: true, 13243: true, 23677: true, 23680: true,
	}
	toteTutorialItems = []int{
		toteItemFragments, toteItemEssence, toteItemCatStone,
		toteItemElemStone, toteItemUncharged, toteItemWeakCell,
		toteItemMediumCell, toteItemTalisman,
	}
	toteMessageSteps = map[string]bool{
		"MMRv1P": true, "pNBge3": true, "wIL3wh": true, "FJLAsS": true,
		"QDRpz2": true, "L04HOi": true, "4t9kd_": true, "BOdA6N": true,
		"5f9QJZ": true, "PRt-AR": true, "qOBPPr": true, "9mZfyI": true,
		"SzAddC": true, "MZvnSC": true, "VVjWKh": true, "dFEOfF": true,
		"7fimNu": true, "anGHDo": true, "LUkI-K": true,
	}

	totePerstenTile      = game.Location{X: 3284, Y: 3231, Z: 0}
	toteBasementPersten  = game.Location{X: 3105, Y: 9570, Z: 0}
	toteBasementPortal   = game.Location{X: 3104, Y: 9574, Z: 0}
	toteBasementLanding  = game.Location{X: 3104, Y: 9573, Z: 0}
	toteTowerEntrance    = game.Location{X: 3104, Y: 3163, Z: 0}
	toteCordeliaTowerAt  = game.Location{X: 3110, Y: 3161, Z: 1}
	toteFelixTowerAt     = game.Location{X: 3111, Y: 3163, Z: 1}
	toteTamaraTowerAt    = game.Location{X: 3113, Y: 3163, Z: 1}
	toteAbyssCentre      = game.Location{X: 3040, Y: 4839, Z: 0}
	toteMindAltarTile    = game.Location{X: 2793, Y: 4828, Z: 0}
	toteWaterAltarTile   = game.Location{X: 2726, Y: 4832, Z: 0}
	toteMinigameLobby    = game.Location{X: 3615, Y: 9470, Z: 0}
	toteTempleArrival    = game.Location{X: 2399, Y: 5651, Z: 0}
	toteTempleExplore    = game.Location{X: 2399, Y: 5639, Z: 0}
	totePerstenTempleAt  = game.Location{X: 2400, Y: 5667, Z: 0}
	toteFelixTempleAt    = game.Location{X: 2401, Y: 5644, Z: 0}
	toteTamaraTempleAt   = game.Location{X: 2384, Y: 5657, Z: 0}
	toteCordeliaTempleAt = game.Location{X: 2398, Y: 5676, Z: 0}
	toteVisionTile       = game.Location{X: 2400, Y: 5738, Z: 0}
	toteVisionReturn     = game.Location{X: 2400, Y: 5670, Z: 0}
	toteRiftSceneTile    = game.Location{X: 2398, Y: 5669, Z: 0}
	toteSceneGuardianAt  = game.Location{X: 2397, Y: 5661, Z: 0}
	toteTutorialArrival  = game.Location{X: 2463, Y: 5733, Z: 0}
	toteGreatGuardianAt  = game.Location{X: 2461, Y: 5725, Z: 0}
	toteFelixTutorialAt  = game.Location{X: 2464, Y: 5712, Z: 0}
	toteTamaraTutorialAt = game.Location{X: 2462, Y: 5734, Z: 0}
	toteCordeliaTutAt    = game.Location{X: 2466, Y: 5733, Z: 0}
	toteCellTile         = game.Location{X: 2463, Y: 5734, Z: 0}
	toteBarrierTile      = game.Location{X: 2462, Y: 5735, Z: 0}
	toteCreatureSpawn    = game.Location{X: 2463, Y: 5746, Z: 0}
	toteCreatureAttack   = game.Location{X: 2463, Y: 5738, Z: 0}
	toteGuardianPost     = game.Location{X: 2465, Y: 5738, Z: 0}
	toteWeakCellsTile    = game.Location{X: 2466, Y: 5710, Z: 0}
	toteUnchargedTile    = game.Location{X: 2466, Y: 5712, Z: 0}
	toteWorkbenchTile    = game.Location{X: 2459, Y: 5710, Z: 0}
	toteRemainsTile      = game.Location{X: 2449, Y: 5714, Z: 0}
	totePileElemTile     = game.Location{X: 2466, Y: 5714, Z: 0}
	totePileCatTile      = game.Location{X: 2459, Y: 5714, Z: 0}
	toteMindGuardianLoc  = game.Location{X: 2460, Y: 5718, Z: 0}
	toteWaterGuardianLoc = game.Location{X: 2471, Y: 5724, Z: 0}
	toteMindReturn       = game.Location{X: 2461, Y: 5720, Z: 0}
	toteWaterReturn      = game.Location{X: 2470, Y: 5725, Z: 0}
)

type toteEnergySpot struct {
	name   string
	id     int
	varbit int
	x, y   int
}

var toteEnergySpots = []toteEnergySpot{
	{"earth", 43842, 13747, 3040, 4834},
	{"cosmic", 43843, 13748, 3041, 4832},
	{"death", 43844, 13749, 3037, 4832},
	{"nature", 43845, 13750, 3038, 4830},
	{"law", 43846, 13751, 3038, 4834},
	{"fire", 43847, 13752, 3040, 4830},
}

type toteApprentice struct {
	key    string
	bit    int
	varbit int // tower riddle / temple seen varbit
}

var (
	toteTowerApprentices = map[int]toteApprentice{
		toteCordeliaTower: {"cordelia", toteCordeliaBit, 13744},
		toteFelixTower:    {"felix", toteFelixBit, 13743},
		toteTamaraTower:   {"tamara", toteTamaraBit, 13742},
	}
	toteTempleApprentices = map[int]toteApprentice{
		toteCordeliaTemple: {"cordelia", toteCordeliaBit, 13756},
		toteFelixTemple:    {"felix", toteFelixBit, 13755},
		toteTamaraTemple:   {"tamara", toteTamaraBit, 13754},
	}
	toteTempleRepeats = map[string]string{
		"cordelia": "enter-the-gate-talking-to-apprentice-cordelia-talking-to-apprentice-cordelia-again",
		"felix":    "enter-the-gate-talking-to-apprentice-felix-talking-to-apprentice-felix-again",
		"tamara":   "enter-the-gate-talking-to-apprentice-tamara-talking-to-apprentice-tamara-again",
	}
	totePuzzleLines = map[string][]string{
		"felix":    {"", "", "", "Water is six and Mind is eight.", "", "A thingummywut is less than two Body and more than", "two Earth.", "", "What is a thingummywut?", "", "", ""},
		"tamara":   {"", "", "", "Earth is five and Air is three.", "", "A thingummywut is less than three Fire and more than", "one Mind.", "", "What is a thingummywut?", "", "", ""},
		"cordelia": {"", "", "", "Fire is four and Body is seven.", "", "A thingummywut is less than three Water and more", "than three Air.", "", "What is a thingummywut?", "", "", ""},
	}
	totePuzzleIntros = map[int]string{
		toteFelixTower:    "Okay, I'll show you the puzzle.",
		toteTamaraTower:   "Sure! Just please don't tell the others you helped me.",
		toteCordeliaTower: "Here it is.",
	}
	toteSceneSpeakers = map[string]int{
		"Zachariah": toteZachariah, "First Mysterious Voice": toteZachariah,
		"Aliya": toteAliya, "Second Mysterious Voice": toteAliya,
		"The Great Guardian": toteGuardianScene, "Great Guardian": toteGreatGuardian,
		"Wizard Persten": totePerstenCutscene, "Apprentice Tamara": toteTamaraCut,
		"Apprentice Cordelia": toteCordeliaCut, "Apprentice Felix": toteFelixCut,
	}
	// Legacy 1-26 stage -> {stage, tutorial progress or -1}.
	toteLegacyStages = map[int][2]int{
		1: {5, -1}, 2: {10, -1}, 3: {20, -1}, 4: {45, -1}, 5: {60, -1},
		6: {65, -1}, 7: {75, -1}, 8: {85, -1}, 9: {95, -1}, 10: {100, -1},
		11: {115, 0}, 12: {115, 5}, 13: {115, 10}, 14: {115, 15},
		15: {115, 20}, 16: {115, 25}, 17: {115, 30}, 18: {115, 35},
		19: {115, 40}, 20: {115, 45}, 21: {115, 50}, 22: {115, 55},
		23: {115, 60}, 24: {115, 65}, 25: {115, 70}, 26: {130, -1},
	}
)

type templeOfTheEye struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	spawns      map[*game.Player]map[string]*game.NPC
	phase       map[*game.Player]string // vision / vision-ended / rift / rift-open / rift-cleared
	incanting   map[*game.Player]bool
	assembling  map[*game.Player]bool
	fightSwings map[*game.Player]int
	locSwaps    map[*game.Player]map[string]toteLocSwap
	actionStop  map[*game.Player]*bool
}

type toteLocSwap struct {
	id   int
	loc  game.Location
	typ  int
	face int
}

func (q *templeOfTheEye) stageOf(p *game.Player) int { return q.quest.GetStage(p) }

func (q *templeOfTheEye) between(p *game.Player, min, max int) bool {
	stage := q.stageOf(p)
	return stage >= min && stage < max
}

func (q *templeOfTheEye) setStage(p *game.Player, value int) {
	if q.stageOf(p) != value {
		q.quest.SetStage(p, value)
	}
	p.SetAttribute(toteAttrSchema, toteSchemaVersion)
	q.syncSpawns(p)
}

func toteHeld(p *game.Player, itemID int) bool { return p81Has(p, itemID, 1) }

func toteFlag(p *game.Player, key string) bool { return p81Attr(p, key) == 1 }

func toteSetFlag(p *game.Player, key string, on bool) {
	if on {
		p.SetAttribute(key, 1)
	} else {
		p.SetAttribute(key, 0)
	}
}

func toteBit(p *game.Player, key string, bit int) bool {
	return p81Attr(p, key)&bit != 0
}

func toteSetBit(p *game.Player, key string, bit int) {
	p.SetAttribute(key, p81Attr(p, key)|bit)
}

func (q *templeOfTheEye) tutorial(p *game.Player) int { return p81Attr(p, toteAttrTutorial) }

func (q *templeOfTheEye) inTutorial(p *game.Player) bool {
	return q.stageOf(p) == toteStageGuardian
}

func (q *templeOfTheEye) setTutorial(p *game.Player, value int) {
	p.SetAttribute(toteAttrTutorial, value)
	pogSendVarbit(p, toteVBTutorial, value)
	if q.inTutorial(p) {
		q.syncTutorialScene(p)
		q.tutorialHint(p)
	}
}

func (q *templeOfTheEye) hasAbyssAccess(p *game.Player) bool {
	return k132aQuestComplete(q.rt, p, "enter_the_abyss")
}

func (q *templeOfTheEye) meetsStart(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillRunecrafting) >= toteRunecraftReq &&
		q.hasAbyssAccess(p)
}

func toteTakeAll(p *game.Player, itemID int) {
	if amount := p.Inventory().GetAmount(itemID); amount > 0 {
		p81Delete(p, itemID, amount)
	}
}

func (q *templeOfTheEye) clearConsumed(p *game.Player) {
	if q.stageOf(p) >= toteStageAmuletBack || q.quest.IsComplete(p) {
		toteTakeAll(p, toteItemAmulet)
	}
	if q.stageOf(p) >= toteStageSedridor || q.quest.IsComplete(p) {
		toteTakeAll(p, toteItemIncantation)
	}
}

// giveQuestItem adds one if missing; a full pack refuses
// with upstream's message.
func toteGiveQuestItem(p *game.Player, itemID int) bool {
	if toteHeld(p, itemID) {
		return false
	}
	if p81FreeSlots(p) == 0 {
		p.SendMessage("You need a free inventory space for that.")
		return false
	}
	p81Give(p, itemID, 1)
	return true
}

func (q *templeOfTheEye) recoverQuestItems(p *game.Player) {
	if q.between(p, toteStageStarted, toteStageIncant) && toteFlag(p, toteAttrAmuletGiven) {
		toteGiveQuestItem(p, toteItemAmulet)
	}
	if q.between(p, toteStageIncant, toteStageSedridor) && toteFlag(p, toteAttrIncantGiven) {
		toteGiveQuestItem(p, toteItemIncantation)
	}
}

func (q *templeOfTheEye) play(p *game.Player, npcID int, variant string) bool {
	return q.rt.startTranscript(p, npcID, totePage, variant, nil)
}

func totePageGuard(pages []game.TranscriptPageRef) bool {
	if len(pages) == 0 {
		return true
	}
	for _, page := range pages {
		if page.Page == totePage {
			return true
		}
	}
	return false
}

func (q *templeOfTheEye) migrateLegacy(p *game.Player) {
	stage := q.stageOf(p)
	if stage == 0 || p81Attr(p, toteAttrSchema) >= toteSchemaVersion {
		return
	}
	target, ok := toteLegacyStages[stage]
	if !ok {
		return
	}
	q.quest.SetStage(p, target[0])
	if target[1] >= 0 {
		q.setTutorial(p, target[1])
	}
	p.SetAttribute(toteAttrSchema, toteSchemaVersion)
	q.syncSpawns(p)
}

// ---- owner-only spawns ----

func (q *templeOfTheEye) setSpawn(p *game.Player, key string, id int, loc game.Location, active bool) {
	owned := q.spawns[p]
	if owned == nil {
		owned = map[string]*game.NPC{}
		q.spawns[p] = owned
	}
	if !active {
		if npc := owned[key]; npc != nil {
			if npc.IsRegistered() {
				q.api.RemoveNpc(npc)
			}
			delete(owned, key)
		}
		return
	}
	if npc := owned[key]; npc != nil && npc.IsRegistered() {
		return
	}
	delete(owned, key)
	if npc := p81SpawnOwner(q.api, id, loc, p); npc != nil {
		owned[key] = npc
	}
}

func (q *templeOfTheEye) clearSpawns(p *game.Player) {
	for key := range q.spawns[p] {
		q.setSpawn(p, key, 0, game.Location{}, false)
	}
	delete(q.spawns, p)
}

// syncSpawns keeps the owner-only quest NPCs in step with
// the stage (syncSpawns). Temple/tutorial apprentices stand
// on the real template squares (see the header gap).
func (q *templeOfTheEye) syncSpawns(p *game.Player) {
	stage := q.stageOf(p)
	q.setSpawn(p, "persten-alkharid", totePerstenAlkharid, totePerstenTile,
		stage < toteStageRiddleDone)
	q.setSpawn(p, "persten-tower", totePerstenTower, toteBasementPersten,
		stage >= toteStageRiddleDone && !toteFlag(p, toteAttrPortalOpen) &&
			!q.incanting[p] && stage <= toteStageIncantRdy)
	incant := []struct {
		key string
		id  int
		loc game.Location
	}{
		{"incantation-tamara", toteTamaraCut, game.Location{X: 3103, Y: 9572, Z: 0}},
		{"incantation-felix", toteFelixCut, game.Location{X: 3104, Y: 9572, Z: 0}},
		{"incantation-cordelia", toteCordeliaCut, game.Location{X: 3105, Y: 9572, Z: 0}},
		{"incantation-traiborn", toteTraibornCut, game.Location{X: 3106, Y: 9570, Z: 0}},
		{"incantation-sedridor", 11450, game.Location{X: 3104, Y: 9570, Z: 0}},
		{"incantation-persten", totePerstenCutscene, game.Location{X: 3106, Y: 9573, Z: 0}},
	}
	for _, actor := range incant {
		q.setSpawn(p, actor.key, actor.id, actor.loc,
			stage == toteStageIncantRdy && q.incanting[p])
	}
	q.syncBasementPortal(p)
	tower := stage >= toteStageTraiborn && stage <= toteStageIncantRdy
	q.setSpawn(p, "cordelia-tower", toteCordeliaTower, toteCordeliaTowerAt, tower)
	q.setSpawn(p, "felix-tower", toteFelixTower, toteFelixTowerAt, tower)
	q.setSpawn(p, "tamara-tower", toteTamaraTower, toteTamaraTowerAt, tower)

	exploring := stage == toteStageTemple || stage == toteStageApprentice
	afterVision := stage == toteStageVision && q.phase[p] == "vision-ended"
	q.setSpawn(p, "persten-temple", totePerstenTemple, totePerstenTempleAt,
		exploring || afterVision)
	inTemple := exploring || stage == toteStageGuardian
	place := "tutorial"
	felixAt, tamaraAt, cordeliaAt := toteFelixTutorialAt, toteTamaraTutorialAt, toteCordeliaTutAt
	if exploring {
		place = "explore"
		felixAt, tamaraAt, cordeliaAt = toteFelixTempleAt, toteTamaraTempleAt, toteCordeliaTempleAt
	}
	for _, other := range []string{"explore", "tutorial"} {
		if other == place {
			continue
		}
		for _, name := range []string{"cordelia", "felix", "tamara"} {
			q.setSpawn(p, name+"-"+other, 0, game.Location{}, false)
		}
	}
	q.setSpawn(p, "cordelia-"+place, toteCordeliaTemple, cordeliaAt, inTemple)
	q.setSpawn(p, "felix-"+place, toteFelixTemple, felixAt, inTemple)
	q.setSpawn(p, "tamara-"+place, toteTamaraTemple, tamaraAt, inTemple)
	q.setSpawn(p, "great-guardian", toteGreatGuardian, toteGreatGuardianAt,
		stage == toteStageGuardian)

	rift := stage == toteStageVision &&
		(q.phase[p] == "rift" || q.phase[p] == "rift-open" || q.phase[p] == "rift-cleared")
	q.setSpawn(p, "rift-cordelia", toteCordeliaCut, game.Location{X: 2397, Y: 5670, Z: 0}, rift)
	q.setSpawn(p, "rift-tamara", toteTamaraCut, game.Location{X: 2400, Y: 5669, Z: 0}, rift)
	q.setSpawn(p, "rift-felix", toteFelixCut, game.Location{X: 2401, Y: 5670, Z: 0}, rift)
	q.setSpawn(p, "rift-persten", totePerstenCutscene, game.Location{X: 2399, Y: 5672, Z: 0},
		rift && q.phase[p] == "rift")
	open := stage == toteStageVision && q.phase[p] == "rift-open"
	q.setSpawn(p, "rift-walker", toteSceneWalker, game.Location{X: 2398, Y: 5682, Z: 0}, open)
	q.setSpawn(p, "rift-guardian-1", toteSceneGuardian, game.Location{X: 2401, Y: 5682, Z: 0}, open)
	q.setSpawn(p, "rift-guardian-2", toteSceneGuardian, game.Location{X: 2395, Y: 5682, Z: 0}, open)

	closing := stage == toteStageClosed
	q.setSpawn(p, "closing-guardian", toteGuardianScene, toteSceneGuardianAt, closing)
	q.setSpawn(p, "closing-cordelia", toteCordeliaCut, game.Location{X: 2397, Y: 5670, Z: 0}, closing)
	q.setSpawn(p, "closing-tamara", toteTamaraCut, game.Location{X: 2400, Y: 5669, Z: 0}, closing)
	q.setSpawn(p, "closing-felix", toteFelixCut, game.Location{X: 2404, Y: 5670, Z: 0}, closing)

	q.syncTutorialScene(p)
}

// The chant's blue portal is a per-player loc swap over
// the basement stool (43767 has no ops of its own).
func (q *templeOfTheEye) syncBasementPortal(p *game.Player) {
	should := toteFlag(p, toteAttrPortalOpen) && q.stageOf(p) == toteStageIncantRdy
	if !should {
		q.setLocSwap(p, "basement-portal", nil)
		if toteFlag(p, toteAttrPortalOpen) {
			toteSetFlag(p, toteAttrPortalOpen, false)
		}
		return
	}
	q.setLocSwap(p, "basement-portal", &toteLocSwap{
		id: toteObjBluePortal, loc: toteBasementPortal, typ: 10, face: 2,
	})
}

type toteObjectSender interface {
	SendObject(id, x, y, z, typ, face int)
	SendObjectRemoval(id, x, y, z, typ, face int)
}

func toteSenderOf(p *game.Player) toteObjectSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(toteObjectSender)
	return sender
}

// setLocSwap shows (or restores) one per-player loc over
// the map's own; restoreID, when set, is re-sent on clear.
func (q *templeOfTheEye) setLocSwap(p *game.Player, key string, swap *toteLocSwap) {
	locs := q.locSwaps[p]
	if locs == nil {
		locs = map[string]toteLocSwap{}
		q.locSwaps[p] = locs
	}
	existing, had := locs[key]
	if swap != nil && had && existing.id == swap.id {
		return
	}
	sender := toteSenderOf(p)
	if had {
		delete(locs, key)
		if sender != nil {
			sender.SendObjectRemoval(existing.id, existing.loc.X, existing.loc.Y,
				existing.loc.Z, existing.typ, existing.face)
		}
	}
	if swap == nil {
		return
	}
	locs[key] = *swap
	if sender != nil {
		sender.SendObject(swap.id, swap.loc.X, swap.loc.Y, swap.loc.Z, swap.typ, swap.face)
	}
}

func (q *templeOfTheEye) clearLocSwaps(p *game.Player) {
	for key := range q.locSwaps[p] {
		q.setLocSwap(p, key, nil)
	}
	delete(q.locSwaps, p)
}

// ---- Abyss energy puzzle ----

func (q *templeOfTheEye) energyOrder(p *game.Player) []int {
	raw, _ := p.GetAttribute(toteAttrEnergyOrder).(string)
	if len(raw) == 6 {
		order := make([]int, 6)
		seen := [6]bool{}
		ok := true
		for i := 0; i < 6; i++ {
			if raw[i] < '0' || raw[i] > '5' || seen[raw[i]-'0'] {
				ok = false
				break
			}
			seen[raw[i]-'0'] = true
			order[i] = int(raw[i] - '0')
		}
		if ok {
			return order
		}
	}
	order := []int{0, 1, 2, 3, 4, 5}
	for i := len(order) - 1; i > 0; i-- {
		j := p81RandInt(i + 1)
		order[i], order[j] = order[j], order[i]
	}
	chars := make([]byte, 6)
	for i, v := range order {
		chars[i] = byte('0' + v)
	}
	p.SetAttribute(toteAttrEnergyOrder, string(chars))
	p.SetAttribute(toteAttrEnergyProg, 0)
	return order
}

func (q *templeOfTheEye) setEnergyVarbits(p *game.Player, values [6]int) {
	for i, spot := range toteEnergySpots {
		pogSendVarbit(p, spot.varbit, values[i])
	}
}

func (q *templeOfTheEye) syncEnergy(p *game.Player) {
	if q.stageOf(p) != toteStageEnergy || p81Attr(p, toteAttrDarkMage) != 1 {
		q.setEnergyVarbits(p, [6]int{})
		return
	}
	order := q.energyOrder(p)
	progress := p81Attr(p, toteAttrEnergyProg)
	values := [6]int{1, 1, 1, 1, 1, 1}
	for i := 0; i < progress && i < 6; i++ {
		values[order[i]] = 2
	}
	q.setEnergyVarbits(p, values)
}

func (q *templeOfTheEye) touchEnergy(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if q.stageOf(p) != toteStageEnergy || p81Attr(p, toteAttrDarkMage) != 1 {
		return false
	}
	index := -1
	for i, spot := range toteEnergySpots {
		if spot.id == event.ObjectID && spot.x == event.Location.X && spot.y == event.Location.Y {
			index = i
		}
	}
	if index < 0 {
		return false
	}
	spot := toteEnergySpots[index]
	order := q.energyOrder(p)
	progress := p81Attr(p, toteAttrEnergyProg)
	q.setEnergyVarbits(p, [6]int{1, 1, 1, 1, 1, 1})
	if progress < 6 && order[progress] == index {
		next := progress + 1
		p.SetAttribute(toteAttrEnergyProg, next)
		values := [6]int{1, 1, 1, 1, 1, 1}
		for i := 0; i < next; i++ {
			values[order[i]] = 2
		}
		q.setEnergyVarbits(p, values)
		p.SendMessage("The " + spot.name + " energy reacts strangely to your touch.")
		if next >= len(toteEnergySpots) {
			p.SetAttribute(toteAttrDarkMage, 2)
			q.setEnergyVarbits(p, [6]int{})
			q.setStage(p, toteStageEnergyDone)
		}
	} else {
		p.SetAttribute(toteAttrEnergyProg, 0)
		p.SendMessage("The " + spot.name + " energy does not respond to your touch.")
	}
	event.Handled = true
	return true
}

// ---- variant selection ----

func (q *templeOfTheEye) allSeen(p *game.Player, key string) bool {
	seen := p81Attr(p, key)
	return seen&(toteCordeliaBit|toteFelixBit|toteTamaraBit) ==
		toteCordeliaBit|toteFelixBit|toteTamaraBit
}

func (q *templeOfTheEye) selectPersten(p *game.Player, npcID int) string {
	stage := q.stageOf(p)
	switch npcID {
	case totePerstenAlkharid:
		switch {
		case stage == 0:
			pogSendVarbit(p, 13745, 1)
			if toteFlag(p, toteAttrDeclined) {
				return "an-eye-for-a-favour-talking-to-wizard-persten-after-declining-to-start-the-quest"
			}
			return "an-eye-for-a-favour-talking-to-wizard-persten"
		case stage < toteStageIncant:
			if toteFlag(p, toteAttrAmuletGiven) {
				return "an-eye-for-a-favour-talking-to-wizard-persten-again"
			}
			return "an-eye-for-a-favour-talking-to-wizard-persten-again-before-getting-the-amulet"
		case stage == toteStageIncant:
			return "help-from-some-wizards-talking-to-wizard-persten"
		case stage > toteStageIncant && stage < toteStageRiddleDone:
			if toteBit(p, toteAttrTeleports, toteTowerTeleportBit) {
				return "help-from-some-wizards-talking-to-wizard-persten-after-using-the-one-time-teleport"
			}
			return "help-from-some-wizards-talking-to-wizard-persten-again-before-using-the-one-time-teleport"
		}
	case totePerstenTower:
		if stage == toteStageRiddleDone {
			return "enter-the-gate-talking-to-sedridor-or-persten"
		}
		if stage == toteStageIncantRdy {
			return "enter-the-gate-after-declining-to-start-the-incantation-talking-to-wizard-persten"
		}
	case totePerstenTemple:
		if stage < toteStageTemple || stage >= toteStageGuardian {
			return ""
		}
		if q.allSeen(p, toteAttrTempleSeen) {
			return "enter-the-gate-talking-to-wizard-persten-after-speaking-with-the-apprentices"
		}
		return "enter-the-gate-talking-to-persten-upon-arrival"
	}
	return ""
}

func (q *templeOfTheEye) selectMage(p *game.Player) string {
	stage := q.stageOf(p)
	switch {
	case stage == toteStageComplete:
		toteSetFlag(p, toteAttrMagePost, true)
		return "post-quest-dialogue-mage-of-zamorak"
	case stage >= toteStageIncant && stage < toteStageTower:
		return "herbert-and-the-dark-mage-talking-to-the-mage-of-zamorak-after-getting-the-incantation"
	case stage >= toteStageTeaDrunk && stage < toteStageInAbyss:
		if toteBit(p, toteAttrTeleports, toteAbyssTeleportBit) {
			return "herbert-and-the-dark-mage-talking-to-the-mage-of-zamorak-again-after-he-drinks-the-tea-talking-to-the-mage-of-zamorak-again-after-using-the-one-time-teleport"
		}
		return "herbert-and-the-dark-mage-talking-to-the-mage-of-zamorak-again-after-he-drinks-the-tea"
	case stage >= toteStageTeaGiven && stage < toteStageTeaDrunk:
		if toteHeld(p, toteItemBucketWater) && toteHeld(p, toteItemTea) {
			return "herbert-and-the-dark-mage-talking-to-the-mage-of-zamorak-after-getting-the-tea"
		}
		return "herbert-and-the-dark-mage-talking-to-the-mage-of-zamorak-talking-to-the-mage-of-zamorak-again"
	case stage >= toteStageStarted && stage < toteStageTeaGiven:
		return "herbert-and-the-dark-mage-talking-to-the-mage-of-zamorak"
	}
	return ""
}

func (q *templeOfTheEye) selectTeaSeller(p *game.Player) string {
	stage := q.stageOf(p)
	if stage < toteStageAppraised || stage >= toteStageTeaDrunk {
		return ""
	}
	if p81Attr(p, toteAttrTea) == 0 {
		return "herbert-and-the-dark-mage-talking-to-the-tea-seller"
	}
	return "herbert-and-the-dark-mage-talking-to-the-tea-seller-talking-to-the-tea-seller-again"
}

func (q *templeOfTheEye) selectDarkMage(p *game.Player) string {
	stage := q.stageOf(p)
	if stage < toteStageInAbyss || stage >= toteStageIncant {
		return ""
	}
	switch p81Attr(p, toteAttrDarkMage) {
	case 2:
		if toteFlag(p, toteAttrIncantGiven) && !toteHeld(p, toteItemIncantation) {
			return "herbert-and-the-dark-mage-obtaining-the-incantation-reclaiming-the-incantation"
		}
		return "herbert-and-the-dark-mage-obtaining-the-incantation"
	case 1:
		return "herbert-and-the-dark-mage-talking-to-the-dark-mage-after-the-energy-spawns"
	}
	if stage >= toteStageDarkMage {
		return "herbert-and-the-dark-mage-talking-to-the-dark-mage-after-using-the-bucket-of-water"
	}
	return "herbert-and-the-dark-mage-talking-to-the-dark-mage"
}

func (q *templeOfTheEye) selectSedridor(p *game.Player) string {
	stage := q.stageOf(p)
	switch {
	case stage == toteStageComplete:
		return "post-quest-dialogue-archmage-sedridor"
	case stage >= toteStageTower && stage < toteStageSedridor:
		return "help-from-some-wizards-talking-to-archmage-sedridor"
	case stage >= toteStageSedridor && stage < toteStageRiddleDone:
		return "help-from-some-wizards-talking-to-archmage-sedridor-talking-to-sedridor-again"
	case stage == toteStageRiddleDone:
		return "enter-the-gate-talking-to-sedridor-or-persten"
	case stage == toteStageIncantRdy:
		return "enter-the-gate-after-declining-to-start-the-incantation-talking-to-archmage-sedridor"
	case stage == toteStagePortalOpen:
		return "enter-the-gate-talking-to-sedridor-after-the-portal-is-open"
	case stage >= toteStageTemple && stage < toteStageClosed:
		return "enter-the-gate-talking-to-archmage-sedridor-after-entering-the-portal"
	case stage == toteStageClosed || stage == toteStageFinal:
		return "guardians-of-the-rift-talking-to-sedridor-after-leaving-the-temple-or-using-the-portal"
	}
	return ""
}

func (q *templeOfTheEye) selectTraiborn(p *game.Player) string {
	stage := q.stageOf(p)
	switch {
	case stage >= toteStageSedridor && stage < toteStageRiddle:
		return "help-from-some-wizards-talking-to-wizard-traiborn"
	case stage >= toteStageRiddle && stage < toteStageRiddleDone:
		if q.allSeen(p, toteAttrTowerSeen) {
			return "help-from-some-wizards-talking-to-traiborn-after-seeing-all-three-riddles"
		}
		return "help-from-some-wizards-talking-to-wizard-traiborn-talking-to-traiborn-again"
	case stage >= toteStageRiddleDone && stage < toteStageComplete:
		return "help-from-some-wizards-after-solving-the-riddle-talking-to-traiborn"
	}
	return ""
}

func (q *templeOfTheEye) selectTowerApprentice(p *game.Player, apprentice toteApprentice) string {
	stage := q.stageOf(p)
	if stage < toteStageSedridor || stage >= toteStageRiddleDone {
		return ""
	}
	if stage < toteStageRiddle {
		return "help-from-some-wizards-talking-to-the-apprentices-before-speaking-to-traiborn-" + apprentice.key
	}
	if toteBit(p, toteAttrTowerSeen, apprentice.bit) {
		return "help-from-some-wizards-talking-to-the-apprentices-after-speaking-to-traiborn-" +
			apprentice.key + "-talking-to-" + apprentice.key + "-again"
	}
	toteSetBit(p, toteAttrTowerSeen, apprentice.bit)
	pogSendVarbit(p, apprentice.varbit, 1)
	if q.allSeen(p, toteAttrTowerSeen) {
		q.setStage(p, toteStageRiddleTold)
	}
	return "help-from-some-wizards-talking-to-the-apprentices-after-speaking-to-traiborn-" + apprentice.key
}

func (q *templeOfTheEye) selectFelixTemple(p *game.Player) string {
	progress := q.tutorial(p)
	switch {
	case progress == toteTutStart:
		q.setTutorial(p, toteTutFelix)
		toteSetFlag(p, toteAttrFelixCells, true)
		return "guardians-of-the-rift-talking-to-felix"
	case progress == toteTutFelix:
		if !toteFlag(p, toteAttrFelixCells) {
			toteSetFlag(p, toteAttrFelixCells, true)
			return "guardians-of-the-rift-talking-to-felix"
		}
		return "guardians-of-the-rift-talking-to-felix-talking-to-apprentice-felix-again"
	case progress <= toteTutTamara:
		return "guardians-of-the-rift-talking-to-felix-talking-to-apprentice-felix-again"
	case progress <= toteTutPileOne:
		toteSetFlag(p, toteAttrFelixPost, true)
		return "guardians-of-the-rift-talking-to-felix-after-placing-the-weak-cell"
	case progress == toteTutPiles:
		if p.Inventory().GetAmount(toteItemFragments) >= toteFragmentsRound {
			toteSetFlag(p, toteAttrFelixBench, true)
			return "guardians-of-the-rift-talking-to-felix-after-getting-guardian-fragments"
		}
		return "guardians-of-the-rift-after-assembling-the-second-essence-pile-talking-to-felix-again"
	case progress == toteTutEssence:
		if toteFlag(p, toteAttrMindBriefed) {
			return "guardians-of-the-rift-talking-to-felix-after-tamara-asks-to-go-to-the-mind-altar"
		}
		return "guardians-of-the-rift-talking-to-felix-after-making-guardian-essence"
	case progress <= toteTutPoweredOne:
		return "guardians-of-the-rift-talking-to-felix-before-powering-the-guardian"
	case progress == toteTutWaterStones:
		return "guardians-of-the-rift-talking-to-felix-after-returning-from-the-water-altar"
	case progress <= toteTutMediumGuard:
		return "guardians-of-the-rift-talking-to-felix-before-making-another-guardian"
	}
	return "guardians-of-the-rift-talking-to-felix-after-returning-from-the-water-altar"
}

func (q *templeOfTheEye) selectTamaraTemple(p *game.Player) string {
	progress := q.tutorial(p)
	q.replaceLostAltarItems(p, progress)
	switch {
	case progress == toteTutStart:
		return "enter-the-gate-talking-to-apprentice-tamara-again"
	case progress == toteTutFelix:
		if !toteHeld(p, toteItemWeakCell) {
			return "guardians-of-the-rift-talking-to-tamara-talking-to-tamara-again"
		}
		q.setTutorial(p, toteTutTamara)
		return "guardians-of-the-rift-talking-to-tamara"
	case progress == toteTutTamara:
		return "guardians-of-the-rift-talking-to-tamara-talking-to-tamara-again"
	case progress <= toteTutPileOne:
		return "guardians-of-the-rift-after-placing-the-weak-cell-in-the-inactive-cell-tile-talking-to-tamara-again"
	case progress == toteTutPiles:
		return "guardians-of-the-rift-talking-to-tamara-after-assembling-both-essence-piles"
	case progress == toteTutEssence:
		toteSetFlag(p, toteAttrMindBriefed, true)
		q.syncTutorialScene(p)
		return "guardians-of-the-rift-talking-to-tamara-after-making-guardian-essence"
	case progress == toteTutMindStones:
		return "guardians-of-the-rift-talking-to-tamara-after-returning-from-the-mind-altar"
	case progress == toteTutRepowered:
		return "guardians-of-the-rift-talking-to-tamara-after-replacing-the-weak-cell"
	case progress == toteTutPoweredOne:
		return "guardians-of-the-rift-talking-to-tamara-again-after-getting-essence"
	case progress == toteTutWaterStones:
		return "guardians-of-the-rift-talking-to-tamara-after-returning-from-the-water-altar"
	case progress == toteTutPoweredTwo:
		return "guardians-of-the-rift-talking-to-tamara-after-powering-the-great-guardian"
	case progress == toteTutMediumGuard:
		return "guardians-of-the-rift-talking-to-tamara-after-constructing-the-medium-elemental-guardian"
	case progress == toteTutWaterTwo:
		return "guardians-of-the-rift-talking-to-tamara-again-after-returning-from-the-water-altar"
	}
	return "guardians-of-the-rift-placing-the-medium-cell-talking-to-tamara-again"
}

func (q *templeOfTheEye) selectTempleApprentice(p *game.Player, apprentice toteApprentice) string {
	stage := q.stageOf(p)
	if stage < toteStageTemple {
		return ""
	}
	if stage == toteStageGuardian {
		switch apprentice.bit {
		case toteFelixBit:
			return q.selectFelixTemple(p)
		case toteTamaraBit:
			return q.selectTamaraTemple(p)
		}
		return "enter-the-gate-talking-to-apprentice-" + apprentice.key + "-again"
	}
	if stage == toteStageTemple {
		if toteBit(p, toteAttrTempleSeen, apprentice.bit) {
			return toteTempleRepeats[apprentice.key]
		}
		toteSetBit(p, toteAttrTempleSeen, apprentice.bit)
		pogSendVarbit(p, apprentice.varbit, 1)
		if q.allSeen(p, toteAttrTempleSeen) {
			q.setStage(p, toteStageApprentice)
		}
		return "enter-the-gate-talking-to-apprentice-" + apprentice.key
	}
	if stage < toteStageGuardian {
		return toteTempleRepeats[apprentice.key]
	}
	return "enter-the-gate-talking-to-apprentice-" + apprentice.key + "-again"
}

func (q *templeOfTheEye) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	variant := ""
	switch {
	case npcID == totePerstenAlkharid || npcID == totePerstenTower || npcID == totePerstenTemple:
		variant = q.selectPersten(p, npcID)
	case toteMageIDs[npcID]:
		if !q.hasAbyssAccess(p) {
			return nil
		}
		variant = q.selectMage(p)
	case npcID == toteTeaSeller:
		variant = q.selectTeaSeller(p)
	case npcID == toteDarkMage:
		variant = q.selectDarkMage(p)
	case toteSedridorIDs[npcID]:
		variant = q.selectSedridor(p)
	case npcID == toteTraiborn:
		variant = q.selectTraiborn(p)
	default:
		if apprentice, ok := toteTowerApprentices[npcID]; ok {
			variant = q.selectTowerApprentice(p, apprentice)
		} else if apprentice, ok := toteTempleApprentices[npcID]; ok {
			if q.stageOf(p) < toteStageTemple {
				return nil
			}
			variant = q.selectTempleApprentice(p, apprentice)
		} else {
			return nil
		}
	}
	if variant == "" {
		return nil
	}
	return p81Variant(totePage, variant)
}

// ---- prose conditions ----

func (q *templeOfTheEye) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	free := p81FreeSlots(p)
	answer := func(v bool) *bool { return p81Answer(v) }
	switch event.StepID {
	case "5x2EJz":
		return answer(toteFlag(p, toteAttrAskedWho))
	case "xjLZgp":
		return answer(!toteFlag(p, toteAttrAskedWho))
	case "ueNF9b":
		return answer(p.Skills().MaxLevel(game.SkillRunecrafting) < toteRunecraftReq)
	case "4LUYlb":
		return answer(!q.hasAbyssAccess(p))
	case "UvvJeQ":
		return answer(k132aQuestComplete(q.rt, p, "one_small_favour"))
	case "6mjtMT":
		return answer(!k132aQuestComplete(q.rt, p, "one_small_favour"))
	case "CD4sRJ", "qNbqaf", "9oHLO8", "BLoucl", "MdjtWV":
		return answer(free > 0)
	case "m_fZw2", "fx5WtI", "RRx8bv", "RsGuTD", "zFi4GX":
		return answer(free == 0)
	case "dPPZU6":
		return answer(q.between(p, toteStageStarted, toteStageIncant) &&
			toteFlag(p, toteAttrAmuletGiven) && !toteHeld(p, toteItemAmulet))
	case "UXEy6w", "mSDZJX", "HMdE8-":
		return answer(toteHeld(p, toteItemAmulet))
	case "M6TKOZ", "ajMHRn", "AkpGjf", "KouyCA", "ehWaVe", "azV7CN":
		return answer(!toteHeld(p, toteItemAmulet))
	case "I3wzfP":
		return answer(p81Attr(p, toteAttrTea) == 1 && !toteHeld(p, toteItemTea))
	case "bz7N1C":
		return answer(toteHeld(p, toteItemTea))
	case "inA5S6":
		return answer(!(toteHeld(p, toteItemBucketWater) && toteHeld(p, toteItemTea)))
	case "flsu2v", "xfooas":
		return answer(!toteHeld(p, toteItemBucketWater))
	case "XQqM3d":
		return answer(toteHeld(p, toteItemAmulet) && toteHeld(p, toteItemBucketWater))
	case "c_EtH5", "9WBjIy", "IZ4en0":
		return answer(toteFlag(p, toteAttrIncantGiven) && !toteHeld(p, toteItemIncantation))
	case "GBgxX8", "d1t8nh", "zcMwNf":
		return answer(toteHeld(p, toteItemIncantation))
	case "7OKcvR":
		return answer(!toteHeld(p, toteItemIncantation))
	case "ERLp2D", "n7mdk3":
		// The riddle answer is typed; askThingummywut plays
		// these two branches directly.
		return answer(false)
	case "pwel1s":
		return answer(toteHeld(p, toteItemFragments))
	case "gOiPkU":
		return answer(!toteHeld(p, toteItemFragments))
	case "ISndPO":
		return answer(!toteFlag(p, toteAttrMagePost))
	case "ZaSvlD":
		return answer(toteFlag(p, toteAttrMagePost))
	}
	return nil
}

// ---- choices, conditions chosen, lines ----

func (q *templeOfTheEye) teleportToTower(p *game.Player) {
	toteSetBit(p, toteAttrTeleports, toteTowerTeleportBit)
	pogSendVarbit(p, 13753, 1)
	p81Move(p, toteTowerEntrance)
}

func (q *templeOfTheEye) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || !totePageGuard(event.Pages) {
		return
	}
	p, npcID := event.Player, event.NPCID
	if npcID == totePerstenAlkharid {
		switch {
		case event.Option == "Who are you?":
			toteSetFlag(p, toteAttrAskedWho, true)
		case event.Option == "No." && q.stageOf(p) == 0:
			toteSetFlag(p, toteAttrDeclined, true)
		case event.Option == "Yes." && q.stageOf(p) == 0:
			if !q.meetsStart(p) {
				p.SendMessage("You need a Runecrafting level of 10 and must have completed Enter the Abyss to start this quest.")
				return
			}
			toteSetFlag(p, toteAttrAmuletGiven, false)
			toteSetFlag(p, toteAttrDeclined, false)
			q.setStage(p, toteStageStarted)
		case event.Option == "Yes." && q.stageOf(p) == toteStageTower &&
			toteHeld(p, toteItemIncantation):
			q.rt.p81Later(p, 1, func() {
				if p.IsRegistered() {
					q.teleportToTower(p)
				}
			})
		}
		return
	}
	if npcID == toteTraiborn {
		return
	}
	if (toteSedridorIDs[npcID] || npcID == totePerstenTower) && event.Option == "Not yet." {
		if q.stageOf(p) == toteStageRiddleDone {
			q.setStage(p, toteStageIncantRdy)
		}
	}
}

func (q *templeOfTheEye) handleCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.StepID == "azV7CN" && event.NPCID == totePerstenAlkharid &&
		q.stageOf(p) == toteStageIncant && !toteHeld(p, toteItemAmulet) {
		// Persten "finds" the lost amulet and keeps it.
		q.setStage(p, toteStageCopied)
	}
}

func (q *templeOfTheEye) openPuzzle(p *game.Player, key string) {
	lines := totePuzzleLines[key]
	if lines == nil {
		return
	}
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendInterface(totePuzzleGroup)
	for i, line := range lines {
		sender.SendString(line, (totePuzzleGroup<<16)|(5+i))
	}
}

func (q *templeOfTheEye) openPuzzleLater(p *game.Player, key string) {
	q.rt.p81Later(p, 1, func() {
		if p.IsRegistered() {
			q.openPuzzle(p, key)
		}
	})
}

func (q *templeOfTheEye) closePuzzle(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if sender := p81SenderOf(event.Player); sender != nil {
		sender.SendInterfaceRemoval()
	}
	return true
}

// askThingummywut: Traiborn's "Do tell." is answered in a
// count dialog, "What is a thingummywut?"
func (q *templeOfTheEye) askThingummywut(p *game.Player) {
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		AcceptsZero: true,
		Execute: func(count int) {
			if count < 0 {
				count = 0
			}
			q.answerThingummywut(p, count)
		},
	})
	if sender := p81SenderOf(p); sender != nil {
		sender.SendClientScript(108, game.ClientScriptString("What is a thingummywut?"))
	}
}

func toteStepByID(steps []definition.DialogueStep, id string) *definition.DialogueStep {
	for i := range steps {
		if steps[i].ID == id {
			return &steps[i]
		}
		if inner := toteStepByID(steps[i].Steps, id); inner != nil {
			return inner
		}
		for j := range steps[i].Options {
			if inner := toteStepByID(steps[i].Options[j].Steps, id); inner != nil {
				return inner
			}
		}
	}
	return nil
}

func (q *templeOfTheEye) answerThingummywut(p *game.Player, answer int) {
	if q.stageOf(p) != toteStageRiddleTold {
		return
	}
	stepID := "n7mdk3"
	if answer == toteThingummywut {
		stepID = "ERLp2D"
	}
	q.rt.startTranscriptSelect(p, toteTraiborn, totePage,
		"help-from-some-wizards-talking-to-traiborn-after-seeing-all-three-riddles", nil,
		func(raw []definition.DialogueStep) []definition.DialogueStep {
			step := toteStepByID(raw, stepID)
			if step == nil {
				return nil
			}
			out := make([]definition.DialogueStep, len(step.Steps))
			copy(out, step.Steps)
			for i := range out {
				if out[i].Text == "[number]!" {
					out[i].Text = itoa(answer) + "!"
				}
			}
			return out
		})
}

func (q *templeOfTheEye) myNPC(npcID int) bool {
	if totePerstenIDs[npcID] || toteMageIDs[npcID] || toteSedridorIDs[npcID] {
		return true
	}
	switch npcID {
	case toteDarkMage, toteTeaSeller, toteTraiborn, toteTraibornCut,
		toteCordeliaTower, toteCordeliaCut, toteCordeliaTemple,
		toteFelixTower, toteFelixCut, toteFelixTemple,
		toteTamaraTower, toteTamaraCut, toteTamaraTemple,
		toteGreatGuardian, toteGuardianScene:
		return true
	}
	return false
}

func (q *templeOfTheEye) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !q.myNPC(event.NPCID) {
		return
	}
	p, npcID, text := event.Player, event.NPCID, event.Text
	if intro, ok := totePuzzleIntros[npcID]; ok && intro == text {
		if apprentice, ok := toteTowerApprentices[npcID]; ok {
			q.openPuzzleLater(p, apprentice.key)
		}
		return
	}
	if speakerID, ok := toteSceneSpeakers[event.Step.Speaker]; ok && npcID != speakerID {
		id := speakerID
		event.SpeakerID = &id
	}
	if npcID == toteTraiborn && text == "Oh? Do tell." &&
		q.stageOf(p) == toteStageRiddleTold && q.allSeen(p, toteAttrTowerSeen) {
		event.After = func() { q.askThingummywut(p) }
		return
	}
	switch text {
	case "Try making another rune guardian using that cell. In the meantime, I'll see if I can work out what this talisman does.":
		toteTakeAll(p, toteItemTalisman)
	case "However, Traiborn has three new apprentices who could help. This might be a good learning opportunity for them. Speak to him while I inspect this incantation.":
		if q.stageOf(p) == toteStageSedridor {
			q.setStage(p, toteStageTraiborn)
		}
	case "Right... I'll speak to the apprentices. Perhaps together we can figure this out.":
		if q.stageOf(p) == toteStageTraiborn {
			q.setStage(p, toteStageRiddle)
		}
	case "[player name]?":
		if q.stageOf(p) == toteStageVision && q.phase[p] == "vision" {
			// Persten calls the player back from the vision.
			q.phase[p] = "vision-ended"
			p81Move(p, toteVisionReturn)
			q.syncSpawns(p)
		}
	case "Huh... now that is a problem.":
		if q.stageOf(p) == toteStageVision {
			q.phase[p] = "rift"
			q.syncSpawns(p)
		}
	case "You don't belong in this temple, accursed filth!":
		q.rt.p81Later(p, 4, func() {
			if p.IsRegistered() && q.stageOf(p) == toteStageVision {
				q.phase[p] = "rift-cleared"
				q.syncSpawns(p)
			}
		})
	case "And so the rift to the Scar is open once more. Humans, fight with us. Let us hold back the Abyss!":
		q.setSpawn(p, "scene-guardian", toteGuardianScene, toteSceneGuardianAt, true)
		if npc := q.spawns[p]["scene-guardian"]; npc != nil {
			npc.PerformAnimation(9376, 0)
		}
	}
}

// ---- dialogue actions and message steps ----

func (q *templeOfTheEye) variantSteps(variant string) []definition.DialogueStep {
	if record := q.rt.transcriptRecord(totePage); record != nil {
		return record.Variants[variant]
	}
	return nil
}

func (q *templeOfTheEye) startArrival(p *game.Player) {
	delete(q.phase, p)
	p81Move(p, toteTempleArrival)
	q.setStage(p, toteStagePortalOpen)
	q.play(p, totePerstenCutscene, "enter-the-gate-temple-of-the-eye-cutscene")
}

func (q *templeOfTheEye) startTutorial(p *game.Player) {
	delete(q.phase, p)
	q.setSpawn(p, "scene-guardian", 0, game.Location{}, false)
	p81Move(p, toteTutorialArrival)
	toteSetFlag(p, toteAttrFelixPost, false)
	toteSetFlag(p, toteAttrFelixCells, false)
	toteSetFlag(p, toteAttrFelixBench, false)
	// The floor pickaxe lies by the tables upstream; with no
	// ground-item spawn here, hand one over if none carried.
	if !q.hasPickaxe(p) {
		toteGiveQuestItem(p, toteItemBronzePick)
	}
	q.setTutorial(p, toteTutStart)
	q.setStage(p, toteStageGuardian)
	q.tutorialHint(p)
}

func (q *templeOfTheEye) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" ||
		!q.myNPC(event.NPCID) || !totePageGuard(event.Pages) {
		return
	}
	p, stepID := event.Player, event.StepID
	if event.Kind == "message" || toteMessageSteps[stepID] {
		q.handleMessageStep(p, stepID)
		return
	}
	switch stepID {
	case "Dj2PaV": // "A blue portal opens" after the chant
		if q.stageOf(p) != toteStageIncantRdy {
			return
		}
		toteSetFlag(p, toteAttrPortalOpen, true)
		q.syncBasementPortal(p)
		event.Handled = true
	case "5SxUiq", "YdNgEz": // the Mage's one-time Abyss teleport
		if q.stageOf(p) != toteStageTeaDrunk {
			return
		}
		if !toteHeld(p, toteItemAmulet) || !toteHeld(p, toteItemBucketWater) {
			return
		}
		toteSetBit(p, toteAttrTeleports, toteAbyssTeleportBit)
		pogSendVarbit(p, 13740, 1)
		p81Move(p, toteAbyssCentre)
		q.setStage(p, toteStageInAbyss)
		event.Handled = true
	case "5mu1Ni", "ZOWKkY": // Persten teleports to the tower
		if q.stageOf(p) != toteStageTower || !toteHeld(p, toteItemIncantation) {
			return
		}
		q.teleportToTower(p)
		event.Handled = true
	case "DLPFdT", "XJ8F74", "itFyK-": // incantation cutscene begins
		if q.stageOf(p) != toteStageRiddleDone && q.stageOf(p) != toteStageIncantRdy {
			return
		}
		q.incanting[p] = true
		q.setStage(p, toteStageIncantRdy)
		q.syncSpawns(p)
		event.Handled = true
		npcID := event.NPCID
		q.rt.p81Later(p, 1, func() {
			if p.IsRegistered() && q.stageOf(p) == toteStageIncantRdy && q.incanting[p] {
				q.play(p, npcID, "enter-the-gate-incantation-cutscene")
			}
		})
	case "I_aoEy": // temple cutscene continues
		if q.stageOf(p) != toteStageIncantRdy {
			return
		}
		event.Handled = true
		delete(q.incanting, p)
		q.startArrival(p)
	case "42nlhf", "YPA4SV": // arrival camera / locator beats
		if q.stageOf(p) != toteStagePortalOpen {
			return
		}
		event.Handled = true
	case "MKvLzs": // the arrival cutscene ends
		if q.stageOf(p) != toteStagePortalOpen {
			return
		}
		event.Handled = true
		p81Move(p, toteTempleExplore)
		q.setStage(p, toteStageTemple)
	case "Wc3Ys0": // the vision begins
		if q.stageOf(p) != toteStageApprentice {
			return
		}
		event.Handled = true
		q.phase[p] = "vision"
		p81Move(p, toteVisionTile)
		q.setStage(p, toteStageVision)
		npcID := event.NPCID
		q.rt.p81Later(p, 24, func() {
			if p.IsRegistered() && q.stageOf(p) == toteStageVision && q.phase[p] == "vision" {
				q.rt.startTranscriptSelect(p, npcID, totePage,
					"enter-the-gate-talking-to-wizard-persten-after-speaking-with-the-apprentices", nil,
					func(raw []definition.DialogueStep) []definition.DialogueStep {
						for i := range raw {
							if raw[i].ID == "Wc3Ys0" {
								return raw[i+1:]
							}
						}
						return raw
					})
			}
		})
	case "9R5c1w", "9kzaP8": // abyssal rift cutscene continues
		if q.stageOf(p) != toteStageVision {
			return
		}
		event.Handled = true
		p81Move(p, toteRiftSceneTile)
		q.phase[p] = "rift"
		q.syncSpawns(p)
		event.Steps = q.variantSteps("enter-the-gate-abyssal-rift-cutscene")
	case "9rf0HU": // Persten is dragged into the rift
		if q.stageOf(p) != toteStageVision || q.phase[p] != "rift" {
			return
		}
		event.Handled = true
		if npc := q.spawns[p]["rift-persten"]; npc != nil {
			into := game.Location{X: 2398, Y: 5670, Z: 0}
			npc.SetPositionToFace(&into)
			p81MoveNPC(npc, into)
		}
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(1098, 1, 0)
		}
	case "U01fby": // creatures come out of the rift
		if q.stageOf(p) != toteStageVision {
			return
		}
		event.Handled = true
		q.phase[p] = "rift-open"
		q.syncSpawns(p)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(5406, 1, 0)
		}
	case "dUuNRU": // the temple rumbles
		if q.stageOf(p) != toteStageVision {
			return
		}
		event.Handled = true
	case "2OgBfc": // Great Guardian cutscene continues
		if q.stageOf(p) != toteStageVision {
			return
		}
		event.Handled = true
		q.startTutorial(p)
		event.Steps = q.variantSteps("enter-the-gate-great-guardian-cutscene")
	case "PUnmxV": // Traiborn's fireworks
		if q.stageOf(p) != toteStageRiddleTold {
			return
		}
		event.Handled = true
		q.setStage(p, toteStageRiddleDone)
	case "Gs6Qdo":
		if q.stageOf(p) == toteStageRiddle {
			event.Handled = true
			q.openPuzzleLater(p, "cordelia")
		}
	case "t_zXOj":
		if q.stageOf(p) == toteStageRiddle {
			event.Handled = true
			q.openPuzzleLater(p, "felix")
		}
	case "HDrYiF":
		if q.stageOf(p) == toteStageRiddle {
			event.Handled = true
			q.openPuzzleLater(p, "tamara")
		}
	case "9lBe0i": // the Guardian's beam seals the rift
		if q.stageOf(p) != toteStageClosed {
			return
		}
		event.Handled = true
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(5406, 1, 0)
		}
		q.rt.p81Later(p, 5, func() {
			if p.IsRegistered() {
				if sender := p81SenderOf(p); sender != nil {
					sender.SendSound(5474, 1, 0)
				}
			}
		})
	case "wd6dSZ": // back to the Wizards' Tower
		if q.stageOf(p) != toteStageClosed {
			return
		}
		event.Handled = true
		p81Move(p, toteBasementLanding)
		q.setStage(p, toteStageFinal)
	case "_nVw7q", "m2nPIk": // Sedridor cutscene continues
		if q.stageOf(p) != toteStageClosed && q.stageOf(p) != toteStageFinal {
			return
		}
		event.Handled = true
		if q.stageOf(p) == toteStageClosed {
			q.setStage(p, toteStageFinal)
		}
		event.Steps = q.variantSteps("guardians-of-the-rift-sedridor-cutscene")
	case "9-Wilv": // "Congratulations! Quest complete!"
		if q.stageOf(p) != toteStageFinal {
			return
		}
		q.quest.Complete(p, CompleteOptions{})
		q.syncSpawns(p)
		event.Handled = true
		event.End = true
	}
}

func (q *templeOfTheEye) handleMessageStep(p *game.Player, stepID string) {
	switch stepID {
	case "MMRv1P", "pNBge3", "wIL3wh": // Persten hands you the amulet
		if !q.between(p, toteStageStarted, toteStageIncant) {
			return
		}
		if p81FreeSlots(p) == 0 && !toteHeld(p, toteItemAmulet) {
			return
		}
		toteGiveQuestItem(p, toteItemAmulet)
		toteSetFlag(p, toteAttrAmuletGiven, true)
		toteSetFlag(p, toteAttrDeclined, false)
		if q.stageOf(p) < toteStageAppraised {
			q.setStage(p, toteStageAppraised)
		}
	case "FJLAsS": // the Mage appraises the amulet, asks for tea
		if q.stageOf(p) != toteStageAppraised || !toteHeld(p, toteItemAmulet) {
			return
		}
		pogSendVarbit(p, 13739, 1)
		q.setStage(p, toteStageTeaGiven)
	case "QDRpz2", "L04HOi": // the Tea Seller hands you strong tea
		if !q.between(p, toteStageAppraised, toteStageTeaDrunk) {
			return
		}
		if p81FreeSlots(p) == 0 && !toteHeld(p, toteItemTea) {
			return
		}
		toteGiveQuestItem(p, toteItemTea)
		p.SetAttribute(toteAttrTea, 1)
		pogSendVarbit(p, 13741, 1)
	case "4t9kd_": // the Mage takes and drinks the tea
		if q.stageOf(p) != toteStageTeaGiven {
			return
		}
		if !toteHeld(p, toteItemTea) || !toteHeld(p, toteItemBucketWater) {
			return
		}
		toteTakeAll(p, toteItemTea)
		p.SetAttribute(toteAttrTea, 2)
		q.setStage(p, toteStageTeaDrunk)
	case "BOdA6N": // bucket of water over the Dark Mage
		if q.stageOf(p) != toteStageInAbyss {
			return
		}
		if !toteHeld(p, toteItemBucketWater) || !toteHeld(p, toteItemAmulet) {
			return
		}
		toteTakeAll(p, toteItemBucketWater)
		q.setStage(p, toteStageDarkMage)
	case "5f9QJZ", "PRt-AR": // the Dark Mage casts on the amulet
		if q.stageOf(p) != toteStageDarkMage || p81Attr(p, toteAttrDarkMage) != 0 {
			return
		}
		if !toteHeld(p, toteItemAmulet) {
			return
		}
		p.SetAttribute(toteAttrDarkMage, 1)
		q.energyOrder(p)
		q.setStage(p, toteStageEnergy)
		q.syncEnergy(p)
	case "qOBPPr": // Persten copies the incantation
		if q.stageOf(p) != toteStageIncant || !toteHeld(p, toteItemIncantation) {
			return
		}
		toteSetFlag(p, toteAttrIncantGiven, true)
		q.setStage(p, toteStageCopied)
	case "9mZfyI", "SzAddC": // the Dark Mage hands you an incantation
		if q.stageOf(p) != toteStageEnergyDone {
			return
		}
		if p81FreeSlots(p) == 0 && !toteHeld(p, toteItemIncantation) {
			return
		}
		toteGiveQuestItem(p, toteItemIncantation)
		toteSetFlag(p, toteAttrIncantGiven, true)
		pogSendVarbit(p, 13746, 1)
		q.setStage(p, toteStageIncant)
	case "MZvnSC": // you give the amulet back to Persten
		if q.stageOf(p) != toteStageCopied || !toteHeld(p, toteItemAmulet) {
			return
		}
		toteTakeAll(p, toteItemAmulet)
		q.setStage(p, toteStageAmuletBack)
	case "VVjWKh", "dFEOfF": // Persten hands you a copy
		if !q.between(p, toteStageCopied, toteStageSedridor) {
			return
		}
		if p81FreeSlots(p) == 0 && !toteHeld(p, toteItemIncantation) {
			return
		}
		toteGiveQuestItem(p, toteItemIncantation)
		toteSetFlag(p, toteAttrIncantGiven, true)
	case "7fimNu": // Persten finishes inspecting the amulet
		if !q.between(p, toteStageCopied, toteStageTower) {
			return
		}
		q.setStage(p, toteStageTower)
	case "anGHDo": // you give the incantation to Sedridor
		if q.stageOf(p) != toteStageTower || !toteHeld(p, toteItemIncantation) {
			return
		}
		toteTakeAll(p, toteItemIncantation)
		q.setStage(p, toteStageSedridor)
	case "LUkI-K": // Tamara hands you the talisman
		if !q.inTutorial(p) || q.tutorial(p) != toteTutMediumGuard {
			return
		}
		if p81FreeSlots(p) == 0 && !toteHeld(p, toteItemTalisman) {
			return
		}
		toteGiveQuestItem(p, toteItemTalisman)
	}
}

// ---- tutorial scene ----

func (q *templeOfTheEye) mindGuardianOpen(p *game.Player) bool {
	progress := q.tutorial(p)
	return (progress == toteTutEssence && toteFlag(p, toteAttrMindBriefed)) ||
		progress == toteTutMindStones || progress == toteTutRepowered
}

func (q *templeOfTheEye) waterGuardianOpen(p *game.Player) bool {
	progress := q.tutorial(p)
	return progress >= toteTutPoweredOne && progress < toteTutMediumGuard
}

// syncTutorialScene: the cell tile, barrier, opened
// Guardians and rift guardians for the tutorial progress,
// as per-player loc swaps and owner-only spawns.
func (q *templeOfTheEye) syncTutorialScene(p *game.Player) {
	if !q.inTutorial(p) {
		for _, key := range []string{"tile", "barrier", "mind", "water"} {
			q.setLocSwap(p, key, nil)
		}
		for _, key := range []string{
			"barrier-npc", "creature", "guardian-elemental",
			"guardian-catalytic", "guardian-medium", "scene-guardian",
		} {
			q.setSpawn(p, key, 0, game.Location{}, false)
		}
		delete(q.fightSwings, p)
		return
	}
	progress := q.tutorial(p)
	placed := progress >= toteTutCell
	strong := progress >= toteTutMediumCell
	tileID := toteObjInactiveTile2
	if strong {
		tileID = toteObjMediumCellTile
	} else if placed {
		tileID = toteObjWeakCellTile
	}
	if progress >= toteTutTamara {
		q.setLocSwap(p, "tile", &toteLocSwap{id: tileID, loc: toteCellTile, typ: 22})
	} else {
		q.setLocSwap(p, "tile", nil)
	}
	if placed {
		barrierID := toteObjWeakBarrier
		if strong {
			barrierID = toteObjMediumBarrier
		}
		q.setLocSwap(p, "barrier", &toteLocSwap{id: barrierID, loc: toteBarrierTile, typ: 10})
	} else {
		q.setLocSwap(p, "barrier", nil)
	}
	if q.mindGuardianOpen(p) {
		q.setLocSwap(p, "mind", &toteLocSwap{id: toteObjMindOpen, loc: toteMindGuardianLoc, typ: 10, face: 2})
	} else {
		q.setLocSwap(p, "mind", nil)
	}
	if q.waterGuardianOpen(p) {
		q.setLocSwap(p, "water", &toteLocSwap{id: toteObjWaterOpen, loc: toteWaterGuardianLoc, typ: 10, face: 1})
	} else {
		q.setLocSwap(p, "water", nil)
	}
	q.setSpawn(p, "barrier-npc", toteWeakBarrierNPC, toteBarrierTile, placed)
	owned := q.spawns[p]
	risen := func(key string) bool {
		return progress >= toteTutPiles || (progress >= toteTutPileOne && owned[key] != nil)
	}
	q.setSpawn(p, "guardian-elemental", toteWeakElemGuard, toteGuardianPost, risen("guardian-elemental"))
	catPost := toteGuardianPost
	catPost.X -= 4
	q.setSpawn(p, "guardian-catalytic", toteWeakCatGuard, catPost, risen("guardian-catalytic"))
	medPost := toteGuardianPost
	medPost.X += 2
	q.setSpawn(p, "guardian-medium", toteMediumElemGuard, medPost, progress >= toteTutMediumGuard)
	if placed {
		q.startTutorialFight(p)
	}
}

// startTutorialFight: one creature at a time at the
// barrier; the rift guardians strike it down in four
// swings, then the next comes (staged, no pathfinding).
func (q *templeOfTheEye) startTutorialFight(p *game.Player) {
	if _, running := q.fightSwings[p]; running {
		return
	}
	q.fightSwings[p] = 0
	var tick func()
	tick = func() {
		if _, running := q.fightSwings[p]; !running || !p.IsRegistered() || !q.inTutorial(p) {
			delete(q.fightSwings, p)
			return
		}
		q.stepTutorialFight(p)
		q.rt.p81Later(p, toteFightInterval, tick)
	}
	q.rt.p81Later(p, toteFightInterval, tick)
}

func (q *templeOfTheEye) stepTutorialFight(p *game.Player) {
	owned := q.spawns[p]
	if owned["creature"] == nil {
		q.setSpawn(p, "creature", toteAbyssalLeech, toteCreatureAttack, true)
		q.fightSwings[p] = 0
	}
	creature := q.spawns[p]["creature"]
	if creature == nil {
		return
	}
	creature.PerformAnimation(9387, 0)
	striking := false
	for _, key := range []string{"guardian-elemental", "guardian-catalytic", "guardian-medium"} {
		guardian := q.spawns[p][key]
		if guardian == nil {
			continue
		}
		anim := 9383
		if guardian.ID == toteWeakCatGuard {
			anim = 9382
		}
		guardian.PerformAnimation(anim, 0)
		striking = true
	}
	if striking {
		q.fightSwings[p]++
		if q.fightSwings[p] >= toteCreatureSwings {
			q.setSpawn(p, "creature", 0, game.Location{}, false)
			q.fightSwings[p] = 0
		}
	}
}

// tutorialHint points the hint arrow at the tutorial's
// next step (tile arrows only; see the header gap).
func (q *templeOfTheEye) tutorialHint(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendPacket(protocol.EncodeHintArrow(0, 0, 0, 0, 0))
	if !q.inTutorial(p) {
		return
	}
	point := func(loc game.Location) {
		sender.SendPacket(protocol.EncodeHintArrow(2, loc.X, loc.Y, 128, loc.Z))
	}
	progress := q.tutorial(p)
	fragments := p.Inventory().GetAmount(toteItemFragments)
	essence := p.Inventory().GetAmount(toteItemEssence)
	weak := toteHeld(p, toteItemWeakCell)
	uncharged := toteHeld(p, toteItemUncharged)
	medium := toteHeld(p, toteItemMediumCell)
	lost := len(q.lostAltarItems(p, progress)) > 0
	switch progress {
	case toteTutStart:
		point(toteFelixTutorialAt)
	case toteTutFelix:
		if weak {
			point(toteTamaraTutorialAt)
		} else {
			point(toteWeakCellsTile)
		}
	case toteTutTamara:
		point(toteCellTile)
	case toteTutCell:
		if !toteFlag(p, toteAttrFelixPost) {
			point(toteFelixTutorialAt)
		} else if weak {
			point(totePileElemTile)
		} else {
			point(toteWeakCellsTile)
		}
	case toteTutPileOne:
		if weak {
			if q.spawns[p]["guardian-elemental"] != nil {
				point(totePileCatTile)
			} else {
				point(totePileElemTile)
			}
		} else {
			point(toteWeakCellsTile)
		}
	case toteTutPiles:
		if fragments >= toteFragmentsRound {
			if toteFlag(p, toteAttrFelixBench) {
				point(toteWorkbenchTile)
			} else {
				point(toteFelixTutorialAt)
			}
		} else {
			point(toteRemainsTile)
		}
	case toteTutEssence:
		switch {
		case essence == 0 && fragments < toteFragmentsRound:
			point(toteRemainsTile)
		case fragments > 0:
			point(toteWorkbenchTile)
		case !toteFlag(p, toteAttrMindBriefed):
			point(toteTamaraTutorialAt)
		case uncharged:
			point(toteMindGuardianLoc)
		default:
			point(toteUnchargedTile)
		}
	case toteTutMindStones:
		if weak {
			point(toteCellTile)
		} else {
			point(toteTamaraTutorialAt)
		}
	case toteTutRepowered:
		if lost {
			point(toteTamaraTutorialAt)
		} else {
			point(toteGreatGuardianAt)
		}
	case toteTutPoweredOne:
		switch {
		case fragments > 0 && fragments < toteFragmentsRound:
			point(toteRemainsTile)
		case fragments >= toteFragmentsRound:
			point(toteWorkbenchTile)
		case essence == 0:
			point(toteRemainsTile)
		case uncharged:
			point(toteWaterGuardianLoc)
		default:
			point(toteUnchargedTile)
		}
	case toteTutWaterStones:
		if lost {
			point(toteTamaraTutorialAt)
		} else {
			point(toteGreatGuardianAt)
		}
	case toteTutPoweredTwo:
		if medium {
			point(totePileElemTile)
		} else {
			point(toteTamaraTutorialAt)
		}
	case toteTutMediumGuard:
		switch {
		case !toteHeld(p, toteItemTalisman):
			point(toteTamaraTutorialAt)
		case fragments > 0 && fragments < toteFragmentsRound:
			point(toteRemainsTile)
		case fragments >= toteFragmentsRound:
			point(toteWorkbenchTile)
		case essence == 0:
			point(toteRemainsTile)
		case uncharged:
			point(toteWaterGuardianLoc)
		default:
			point(toteUnchargedTile)
		}
	case toteTutWaterTwo:
		if lost {
			point(toteTamaraTutorialAt)
		} else {
			point(toteCellTile)
		}
	case toteTutMediumCell:
		if lost {
			point(toteTamaraTutorialAt)
		} else {
			point(toteGreatGuardianAt)
		}
	}
}

// ---- tutorial actions ----

func (q *templeOfTheEye) stopTutorialAction(p *game.Player) {
	if stop := q.actionStop[p]; stop != nil {
		*stop = true
		delete(q.actionStop, p)
		p.PerformAnimation(-1, 0)
	}
}

// startTutorialAction repeats step every tick while the
// player stands still; step returning false ends it.
func (q *templeOfTheEye) startTutorialAction(p *game.Player, step func(ticks int) bool) {
	q.stopTutorialAction(p)
	origin := p.Location()
	stopped := false
	q.actionStop[p] = &stopped
	ticks := 0
	var tick func()
	tick = func() {
		if stopped || !p.IsRegistered() {
			return
		}
		ticks++
		if p.Location() != origin || !step(ticks) {
			q.stopTutorialAction(p)
			return
		}
		q.rt.p81Later(p, 1, tick)
	}
	q.rt.p81Later(p, 1, tick)
}

func (q *templeOfTheEye) hasPickaxe(p *game.Player) bool {
	for id := range totePickaxeIDs {
		if toteHeld(p, id) {
			return true
		}
	}
	return false
}

func (q *templeOfTheEye) takeFloorChisel(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if !q.inTutorial(p) || q.tutorial(p) < toteTutCell {
		return false
	}
	if p81FreeSlots(p) == 0 || toteHeld(p, toteItemChisel) {
		return false
	}
	p81Give(p, toteItemChisel, 1)
	event.Handled = true
	return true
}

func (q *templeOfTheEye) takeFromTable(p *game.Player, itemID int) {
	if p81FreeSlots(p) == 0 {
		p.SendMessage("You need a free inventory space for that.")
		return
	}
	p.PerformAnimation(9401, 0)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(2581, 1, 0)
	}
	p81Give(p, itemID, 1)
	q.tutorialHint(p)
}

func (q *templeOfTheEye) takeWeakCell(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if !q.inTutorial(p) || q.tutorial(p) < toteTutFelix {
		return false
	}
	event.Handled = true
	if !toteHeld(p, toteItemWeakCell) {
		q.takeFromTable(p, toteItemWeakCell)
	}
	return true
}

func (q *templeOfTheEye) takeUnchargedCell(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if !q.inTutorial(p) || q.tutorial(p) < toteTutEssence {
		return false
	}
	event.Handled = true
	if !toteHeld(p, toteItemUncharged) {
		q.takeFromTable(p, toteItemUncharged)
	}
	return true
}

func (q *templeOfTheEye) cellPlaced(p *game.Player, itemID, sound, xp int, message string) {
	p81Delete(p, itemID, 1)
	p.PerformAnimation(827, 0)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(sound, 1, 0)
	}
	p.Skills().AddExperiences(game.SkillRunecrafting, xp)
	if message != "" {
		p.SendMessage(message)
	}
}

func (q *templeOfTheEye) placeCell(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if !q.inTutorial(p) {
		return false
	}
	switch progress := q.tutorial(p); {
	case progress == toteTutTamara && toteHeld(p, toteItemWeakCell):
		q.cellPlaced(p, toteItemWeakCell, 5455, 30, "")
		q.setTutorial(p, toteTutCell)
		q.play(p, toteTamaraTemple, "guardians-of-the-rift-after-placing-the-weak-cell-in-the-inactive-cell-tile")
		event.Handled = true
		return true
	case progress == toteTutMindStones && toteHeld(p, toteItemWeakCell):
		q.cellPlaced(p, toteItemWeakCell, 5428, 30,
			"The weak cell is consumed as it <col=ff0000>recharges</col> the barrier.")
		q.setTutorial(p, toteTutRepowered)
		event.Handled = true
		return true
	case progress == toteTutWaterTwo && toteHeld(p, toteItemMediumCell):
		q.cellPlaced(p, toteItemMediumCell, 5441, 110,
			"The medium cell is consumed as it <col=ff0000>strengthens</col> the barrier.")
		q.setTutorial(p, toteTutMediumCell)
		q.play(p, toteTamaraTemple, "guardians-of-the-rift-placing-the-medium-cell")
		event.Handled = true
		return true
	}
	return q.pointToTamara(event)
}

func (q *templeOfTheEye) assembleGuardian(p *game.Player, objectID, cellID int, cellName string, xp int, npcKey string, npcID int, done func()) {
	if q.assembling[p] {
		return
	}
	q.assembling[p] = true
	progress := q.tutorial(p)
	pile := totePileElemTile
	if objectID == toteObjPileCat {
		pile = totePileCatTile
	}
	p.SendMessage("You scrape together what usable components you can find.")
	p.PerformAnimation(827, 0)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(942, 2, 0)
	}
	q.rt.p81Later(p, 2, func() {
		if !p.IsRegistered() {
			return
		}
		p.SendMessage("You carve out a place for the cell and carefully place it inside the guardian.")
		p.PerformAnimation(9462, 0)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(2586, 2, 0)
		}
	})
	q.rt.p81Later(p, 5, func() {
		delete(q.assembling, p)
		if !p.IsRegistered() || !q.inTutorial(p) || q.tutorial(p) != progress {
			return
		}
		if q.spawns[p][npcKey] != nil || !toteHeld(p, cellID) {
			return
		}
		p81Delete(p, cellID, 1)
		p.SendMessage("The powers of the " + cellName + " cell extend into the essence. A Guardian comes to life.")
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(956, 1, 0)
		}
		p.Skills().AddExperiences(game.SkillCrafting, totePileCraftingXP)
		p.Skills().AddExperiences(game.SkillRunecrafting, xp)
		at := pile
		at.Y += 2
		q.setSpawn(p, npcKey, npcID, at, true)
		if npc := q.spawns[p][npcKey]; npc != nil {
			npc.PerformAnimation(9380, 0)
		}
		done()
	})
}

func (q *templeOfTheEye) assemblePile(event *plugins.ObjectInteractionEvent, objectID int) bool {
	p := event.Player
	if !q.inTutorial(p) {
		return false
	}
	if !toteHeld(p, toteItemChisel) {
		p.SendMessage("You need a chisel to carve the essence into a guardian.")
		event.Handled = true
		return true
	}
	progress := q.tutorial(p)
	key, npcID := "guardian-elemental", toteWeakElemGuard
	if objectID == toteObjPileCat {
		key, npcID = "guardian-catalytic", toteWeakCatGuard
	}
	if (progress == toteTutCell || progress == toteTutPileOne) && toteHeld(p, toteItemWeakCell) {
		if q.spawns[p][key] != nil {
			return false
		}
		first := progress == toteTutCell
		event.Handled = true
		q.assembleGuardian(p, objectID, toteItemWeakCell, "weak", 30, key, npcID, func() {
			if first {
				q.setTutorial(p, toteTutPileOne)
				q.play(p, toteFelixTemple, "guardians-of-the-rift-after-assembling-the-first-essence-pile")
			} else {
				q.setTutorial(p, toteTutPiles)
				q.play(p, toteFelixTemple, "guardians-of-the-rift-after-assembling-the-second-essence-pile")
			}
		})
		return true
	}
	if progress == toteTutPoweredTwo && toteHeld(p, toteItemMediumCell) {
		event.Handled = true
		q.assembleGuardian(p, objectID, toteItemMediumCell, "medium", 100,
			"guardian-medium", toteMediumElemGuard, func() {
				q.setTutorial(p, toteTutMediumGuard)
				q.play(p, toteFelixTemple, "guardians-of-the-rift-constructing-the-medium-elemental-guardian")
			})
		return true
	}
	return q.pointToTamara(event)
}

func (q *templeOfTheEye) miningOpen(p *game.Player, progress int) bool {
	if progress == toteTutEssence {
		return !toteHeld(p, toteItemEssence)
	}
	return progress == toteTutPiles || progress == toteTutPoweredOne ||
		progress == toteTutMediumGuard
}

func (q *templeOfTheEye) workAtBench(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	progress := q.tutorial(p)
	if !q.inTutorial(p) || !(q.miningOpen(p, progress) ||
		(progress == toteTutEssence && toteHeld(p, toteItemFragments))) {
		return false
	}
	event.Handled = true
	if !toteHeld(p, toteItemFragments) {
		p.SendMessage("You'll need at least one guardian fragment to craft guardian essence.")
		return true
	}
	q.startTutorialAction(p, func(int) bool {
		if !toteHeld(p, toteItemFragments) {
			p.SendMessage("You have no more guardian fragments to combine.")
			if q.tutorial(p) == toteTutPiles {
				q.setTutorial(p, toteTutEssence)
			} else {
				q.tutorialHint(p)
			}
			return false
		}
		p81Delete(p, toteItemFragments, 1)
		p81Give(p, toteItemEssence, 1)
		p.PerformAnimation(9365, 0)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(2586, 1, 0)
		}
		level := p.Skills().MaxLevel(game.SkillCrafting)
		xp := level / 10
		if xp < 1 {
			xp = 1
		}
		if xp > 5 {
			xp = 5
		}
		p.Skills().AddExperiences(game.SkillCrafting, xp)
		return true
	})
	return true
}

func (q *templeOfTheEye) mineFragments(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if !q.inTutorial(p) {
		return false
	}
	progress := q.tutorial(p)
	if !q.miningOpen(p, progress) {
		return false
	}
	event.Handled = true
	if !q.hasPickaxe(p) {
		p.SendMessage("You need a pickaxe to mine this rock. You do not have a pickaxe which you have the Mining level to use.")
		return true
	}
	if p.Inventory().GetAmount(toteItemFragments) >= toteFragmentsRound {
		q.enoughFragments(p, progress)
		return true
	}
	p.SendMessage("You swing your pick at the rock.")
	p.PerformAnimation(625, 0) // bronze pickaxe swing; fixed interval (header gap)
	next := 3
	q.startTutorialAction(p, func(ticks int) bool {
		if ticks < next {
			return true
		}
		next = ticks + 3
		if p81FreeSlots(p) == 0 && !toteHeld(p, toteItemFragments) {
			return false
		}
		p81Give(p, toteItemFragments, 1)
		p.PerformAnimation(625, 0)
		p.SendMessage("You manage to mine some guardian fragments.")
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSound(3600, 1, 0)
		}
		p.Skills().AddExperiences(game.SkillMining, toteMiningXP)
		if p.Inventory().GetAmount(toteItemFragments) < toteFragmentsRound {
			return true
		}
		q.enoughFragments(p, progress)
		return false
	})
	return true
}

func (q *templeOfTheEye) enoughFragments(p *game.Player, progress int) {
	q.tutorialHint(p)
	if progress == toteTutPiles {
		q.play(p, toteFelixTemple, "guardians-of-the-rift-after-mining-5-fragments")
		return
	}
	p.SendMessage("I think I have enough fragments for now.")
}

// altarTrip is a plain teleport (no colour fade; header).
func (q *templeOfTheEye) altarTrip(p *game.Player, tile game.Location, message string) {
	q.stopTutorialAction(p)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(1098, 1, 0)
	}
	p81Move(p, tile)
	p.SendMessage(message)
	q.syncSpawns(p)
	q.tutorialHint(p)
}

func (q *templeOfTheEye) lostAltarItems(p *game.Player, progress int) []int {
	var needed []int
	switch progress {
	case toteTutMindStones:
		needed = []int{toteItemCatStone, toteItemWeakCell}
	case toteTutRepowered:
		needed = []int{toteItemCatStone}
	case toteTutWaterStones:
		needed = []int{toteItemElemStone}
	case toteTutPoweredTwo:
		needed = []int{toteItemMediumCell}
	case toteTutWaterTwo:
		needed = []int{toteItemElemStone, toteItemMediumCell}
	case toteTutMediumCell:
		needed = []int{toteItemElemStone}
	}
	var lost []int
	for _, id := range needed {
		if !toteHeld(p, id) {
			lost = append(lost, id)
		}
	}
	return lost
}

func (q *templeOfTheEye) replaceLostAltarItems(p *game.Player, progress int) {
	replaced := false
	for _, id := range q.lostAltarItems(p, progress) {
		if toteGiveQuestItem(p, id) {
			replaced = true
		}
	}
	if replaced {
		p.SendMessage("Tamara hands you a replacement for what you've lost.")
		q.tutorialHint(p)
	}
}

func (q *templeOfTheEye) pointToTamara(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if len(q.lostAltarItems(p, q.tutorial(p))) == 0 {
		return false
	}
	p.SendMessage("You've lost something you made at the altar. Apprentice Tamara can replace it.")
	q.tutorialHint(p)
	event.Handled = true
	return true
}

func (q *templeOfTheEye) craftGuardianEssence(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	kind := ""
	if event.ObjectID == toteObjAltarMind {
		kind = "mind"
	} else if event.ObjectID == toteObjAltarWater {
		kind = "water"
	}
	if kind == "" || !q.inTutorial(p) || !toteHeld(p, toteItemEssence) {
		return false
	}
	progress := q.tutorial(p)
	allowed := (kind == "mind" && progress == toteTutEssence) ||
		(kind == "water" && (progress == toteTutPoweredOne || progress == toteTutMediumGuard))
	if !allowed {
		return false
	}
	essence := p.Inventory().GetAmount(toteItemEssence)
	toteTakeAll(p, toteItemEssence)
	if kind == "mind" {
		p81Give(p, toteItemMindRune, essence)
		p81Give(p, toteItemCatStone, essence)
	} else {
		p81Give(p, toteItemWaterRune, essence)
		p81Give(p, toteItemElemStone, essence)
	}
	if toteHeld(p, toteItemUncharged) {
		p81Delete(p, toteItemUncharged, 1)
		if kind == "mind" {
			p81Give(p, toteItemWeakCell, 1)
			p.SendMessage("Your cell absorbs a small amount of excess energy.")
		} else {
			p81Give(p, toteItemMediumCell, 1)
			p.SendMessage("Your cell absorbs a moderate amount of excess energy.")
		}
	}
	if kind == "water" && progress == toteTutPoweredOne {
		p81Give(p, toteItemTalisman, 1)
		p.SendMessage("You discover a strange talisman during the runecrafting process!")
	}
	p.PerformAnimation(791, 0)
	p.PerformGraphic(186, 92, 0)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(2710, 1, 0)
	}
	if kind == "mind" {
		p.Skills().AddExperiences(game.SkillRunecrafting, 230)
		q.setTutorial(p, toteTutMindStones)
	} else {
		p.Skills().AddExperiences(game.SkillRunecrafting, 250)
		if progress == toteTutPoweredOne {
			q.setTutorial(p, toteTutWaterStones)
		} else {
			q.setTutorial(p, toteTutWaterTwo)
		}
	}
	event.Handled = true
	return true
}

func (q *templeOfTheEye) powerUp(p *game.Player, stoneID, xp int, then func()) {
	p.PerformAnimation(9361, 0)
	p.PerformGraphic(186, 92, 0)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(5369, 1, 0)
	}
	q.rt.p81Later(p, 1, func() {
		if !p.IsRegistered() || !toteHeld(p, stoneID) {
			return
		}
		toteTakeAll(p, stoneID)
		p.Skills().AddExperiences(game.SkillRunecrafting, xp)
		then()
	})
}

func (q *templeOfTheEye) powerUpGreatGuardian(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != toteGreatGuardian || !q.inTutorial(p) {
		return false
	}
	progress := q.tutorial(p)
	switch {
	case progress == toteTutRepowered && toteHeld(p, toteItemCatStone):
		event.Handled = true
		q.powerUp(p, toteItemCatStone, 750, func() {
			q.setTutorial(p, toteTutPoweredOne)
			q.play(p, toteGreatGuardian, "guardians-of-the-rift-powering-up-the-great-guardian")
		})
		return true
	case progress == toteTutWaterStones && toteHeld(p, toteItemElemStone):
		event.Handled = true
		q.powerUp(p, toteItemElemStone, 750, func() {
			q.setTutorial(p, toteTutPoweredTwo)
			q.play(p, toteGreatGuardian, "guardians-of-the-rift-powering-the-guardian-the-second-time")
		})
		return true
	case progress == toteTutMediumCell && toteHeld(p, toteItemElemStone):
		event.Handled = true
		q.powerUp(p, toteItemElemStone, 1650, func() { q.startClosingScene(p) })
		return true
	}
	// pointToTamara's object form, for the NPC click.
	if len(q.lostAltarItems(p, progress)) > 0 {
		p.SendMessage("You've lost something you made at the altar. Apprentice Tamara can replace it.")
		q.tutorialHint(p)
		event.Handled = true
		return true
	}
	return false
}

func (q *templeOfTheEye) startClosingScene(p *game.Player) {
	q.setTutorial(p, toteTutClosed)
	p81Move(p, toteRiftSceneTile)
	q.setStage(p, toteStageClosed)
	q.tutorialHint(p)
	q.play(p, toteGuardianScene, "guardians-of-the-rift-closing-the-rift")
}

// ---- object interactions ----

func (q *templeOfTheEye) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p, objectID, click := event.Player, event.ObjectID, event.ClickType
	switch {
	case objectID == toteObjFloorChisel:
		if click == 1 {
			q.takeFloorChisel(event)
		}
	case objectID == toteObjWeakCells:
		if click == 1 {
			q.takeWeakCell(event)
		} else if click == 2 {
			q.takeFloorChisel(event)
		}
	case objectID == toteObjUnchargedCells || objectID == toteObjUnchargedCells2:
		if click == 1 || click == 2 {
			q.takeUnchargedCell(event)
		}
	case objectID == toteObjInactiveTile || objectID == toteObjInactiveTile2 ||
		objectID == toteObjWeakCellTile || objectID == toteObjMediumCellTile:
		if click == 1 {
			q.placeCell(event)
		}
	case objectID == toteObjPileElem || objectID == toteObjPileCat:
		if click == 1 {
			q.assemblePile(event, objectID)
		}
	case objectID == toteObjWorkbench:
		if click == 1 {
			q.workAtBench(event)
		}
	case toteGuardianParts[objectID]:
		if click == 1 {
			q.mineFragments(event)
		}
	case objectID == toteObjMindOpen:
		if click == 1 && q.inTutorial(p) && q.mindGuardianOpen(p) {
			q.altarTrip(p, toteMindAltarTile, "You step through the rift and find yourself at the Mind Altar.")
			event.Handled = true
		}
	case objectID == toteObjWaterOpen:
		if click == 1 && q.inTutorial(p) && q.waterGuardianOpen(p) {
			q.altarTrip(p, toteWaterAltarTile, "You step through the rift and find yourself at the Water Altar.")
			event.Handled = true
		}
	case objectID == toteObjTempleExit:
		if click == 1 && (q.stageOf(p) >= toteStagePortalOpen || q.quest.IsComplete(p)) {
			p81Move(p, toteBasementLanding)
			event.Handled = true
		}
	case objectID == toteObjBasementPortal || objectID == toteObjBasementParent:
		if click == 1 {
			q.enterBasementPortal(event)
		}
	case objectID == toteObjAltarMind || objectID == toteObjAltarWater:
		if click == 1 {
			q.craftGuardianEssence(event)
		}
	case objectID == toteObjExitMind:
		if click == 1 && q.inTutorial(p) {
			q.altarTrip(p, toteMindReturn, "You step through the portal and find yourself back in the temple.")
			event.Handled = true
		}
	case objectID == toteObjExitWater:
		if click == 1 && q.inTutorial(p) {
			q.altarTrip(p, toteWaterReturn, "You step through the portal and find yourself back in the temple.")
			event.Handled = true
		}
	default:
		for _, spot := range toteEnergySpots {
			if spot.id == objectID && click == 1 {
				q.touchEnergy(event)
			}
		}
	}
}

func (q *templeOfTheEye) enterBasementPortal(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	stage := q.stageOf(p)
	event.Handled = true
	switch {
	case q.quest.IsComplete(p):
		p81Move(p, toteMinigameLobby)
	case stage == toteStagePortalOpen:
		q.startArrival(p)
	case stage == toteStageTemple || stage == toteStageApprentice:
		p81Move(p, toteTempleExplore)
		q.syncSpawns(p)
	case stage == toteStageVision:
		q.startTutorial(p)
	case stage == toteStageGuardian:
		p81Move(p, toteTutorialArrival)
		q.syncSpawns(p)
		q.tutorialHint(p)
	default:
		p.SendMessage("You should speak to Archmage Sedridor first.")
	}
}

func (q *templeOfTheEye) handleNamedObject(event *plugins.ObjectInteractionEvent) bool {
	q.handleObject(event)
	return event != nil && event.Handled
}

// The chaos altar and Abyssal rift ids are definition-name
// resolved upstream; the named hooks carry them here.
func (q *templeOfTheEye) handleChapelPray(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if !q.between(p, toteStageStarted, toteStageTeaDrunk) {
		return false
	}
	if q.between(p, toteStageStarted, toteStageAppraised) {
		p.SendMessage("The chapel reeks of sulphur. The Mage of Zamorak is here.")
	} else {
		p.SendMessage("The chapel reeks of sulphur. The Mage of Zamorak is waiting for his tea.")
	}
	event.Handled = true
	return true
}

func (q *templeOfTheEye) handleAbyssalRift(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	loc := event.Location
	if loc.X >= 3000 && loc.X <= 3100 && loc.Y >= 4800 && loc.Y <= 4900 {
		if q.stageOf(p) != toteStageEnergy {
			return false
		}
		p.SendMessage("The rift is the source of the abyssal energy.")
		event.Handled = true
		return true
	}
	if q.stageOf(p) < toteStageTemple {
		return false
	}
	if q.stageOf(p) == toteStageGuardian {
		p.SendMessage("The barrier holds the rift shut.")
	} else {
		p.SendMessage("A cold abyssal wind spills from the rift.")
	}
	event.Handled = true
	return true
}

// ---- item on NPC / object, item actions ----

func toteOptionSteps(steps []definition.DialogueStep, needle string) []definition.DialogueStep {
	for i := range steps {
		for j := range steps[i].Options {
			if strings.Contains(strings.ToLower(steps[i].Options[j].Text), needle) {
				return steps[i].Options[j].Steps
			}
			if nested := toteOptionSteps(steps[i].Options[j].Steps, needle); nested != nil {
				return nested
			}
		}
		if inner := toteOptionSteps(steps[i].Steps, needle); inner != nil {
			return inner
		}
	}
	return nil
}

func (q *templeOfTheEye) playOption(p *game.Player, npcID int, variant, needle string) {
	q.rt.startTranscriptSelect(p, npcID, totePage, variant, nil,
		func(raw []definition.DialogueStep) []definition.DialogueStep {
			if steps := toteOptionSteps(raw, needle); steps != nil {
				return steps
			}
			return raw
		})
}

func (q *templeOfTheEye) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, npcID, itemID := event.Player, event.NpcID, event.ItemID
	switch {
	case itemID == toteItemAmulet && toteMageIDs[npcID]:
		if !q.hasAbyssAccess(p) {
			return
		}
		if q.stageOf(p) < toteStageStarted || q.stageOf(p) >= toteStageTeaDrunk {
			return
		}
		variant := q.selectMage(p)
		if variant == "" {
			return
		}
		event.Handled = true
		q.playOption(p, npcID, variant, "amulet")
	case itemID == toteItemAmulet && npcID == toteDarkMage:
		if q.stageOf(p) < toteStageInAbyss || q.stageOf(p) >= toteStageDarkMage ||
			p81Attr(p, toteAttrDarkMage) != 0 {
			return
		}
		event.Handled = true
		q.playOption(p, npcID, "herbert-and-the-dark-mage-talking-to-the-dark-mage", "amulet")
	case itemID == toteItemIncantation && toteSedridorIDs[npcID]:
		if q.stageOf(p) < toteStageTower || q.stageOf(p) >= toteStageSedridor {
			return
		}
		event.Handled = true
		q.playOption(p, npcID, "help-from-some-wizards-talking-to-archmage-sedridor", "incantation")
	case (itemID == toteItemIncantation || itemID == toteItemAmulet) && npcID == totePerstenAlkharid:
		if !q.between(p, toteStageIncant, toteStageTower) {
			return
		}
		variant := q.selectPersten(p, npcID)
		if variant == "" {
			return
		}
		event.Handled = true
		q.play(p, npcID, variant)
	}
}

func (q *templeOfTheEye) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	// Tamara's talisman opens the closed Guardian of Water.
	if (event.ObjectID == toteObjWaterClosed || event.ObjectID == toteObjWaterOpen) &&
		event.ItemID == toteItemTalisman && q.inTutorial(p) &&
		q.tutorial(p) == toteTutMediumGuard && toteHeld(p, toteItemTalisman) {
		toteTakeAll(p, toteItemTalisman)
		q.altarTrip(p, toteWaterAltarTile, "You step through the rift and find yourself at the Water Altar.")
		event.Handled = true
	}
}

func (q *templeOfTheEye) useAmuletOnChapel(event *plugins.ItemOnObjectEvent) bool {
	p := event.Player
	if event.ItemID != toteItemAmulet || !q.between(p, toteStageStarted, toteStageTeaDrunk) {
		return false
	}
	p.SendMessage("The eye carved into the amulet stares back at the chaos altar.")
	event.Handled = true
	return true
}

func (q *templeOfTheEye) inspectAmulet(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if event.ItemID != toteItemAmulet || q.stageOf(p) < toteStageStarted ||
		q.stageOf(p) >= toteStageComplete {
		return false
	}
	p.SendMessage("The amulet is cold to the touch. A slit of abyssal energy shifts behind the eye.")
	if q.stageOf(p) >= toteStageAppraised {
		p.SendMessage("The Mage of Zamorak said its origin could be traced in the Abyss.")
	}
	event.Handled = true
	return true
}

func (q *templeOfTheEye) readIncantation(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if event.ItemID != toteItemIncantation || q.stageOf(p) < toteStageIncant ||
		q.stageOf(p) >= toteStageSedridor {
		return false
	}
	p.SendMessage("The incantation is written on thin flesh in a cramped Zamorakian hand.")
	if q.stageOf(p) < toteStageTower {
		p.SendMessage("Wizard Persten will want to see this.")
	} else {
		p.SendMessage("Archmage Sedridor will want to see this.")
	}
	event.Handled = true
	return true
}

// ---- named NPC talks ----

func (q *templeOfTheEye) beginTalk(event *plugins.NpcInteractionEvent, variant string) bool {
	if variant == "" || event.Player == nil {
		return false
	}
	if !q.play(event.Player, event.NpcID, variant) {
		return false
	}
	event.Handled = true
	return true
}

func (q *templeOfTheEye) talkPersten(event *plugins.NpcInteractionEvent) bool {
	if !totePerstenIDs[event.NpcID] {
		return false
	}
	q.recoverQuestItems(event.Player)
	return q.beginTalk(event, q.selectPersten(event.Player, event.NpcID))
}

func (q *templeOfTheEye) talkMage(event *plugins.NpcInteractionEvent) bool {
	if !toteMageIDs[event.NpcID] || !q.hasAbyssAccess(event.Player) {
		return false
	}
	q.recoverQuestItems(event.Player)
	return q.beginTalk(event, q.selectMage(event.Player))
}

func (q *templeOfTheEye) talkTeaSeller(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != toteTeaSeller {
		return false
	}
	return q.beginTalk(event, q.selectTeaSeller(event.Player))
}

func (q *templeOfTheEye) talkDarkMage(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != toteDarkMage {
		return false
	}
	q.recoverQuestItems(event.Player)
	return q.beginTalk(event, q.selectDarkMage(event.Player))
}

func (q *templeOfTheEye) talkSedridor(event *plugins.NpcInteractionEvent) bool {
	if !toteSedridorIDs[event.NpcID] {
		return false
	}
	q.recoverQuestItems(event.Player)
	return q.beginTalk(event, q.selectSedridor(event.Player))
}

func (q *templeOfTheEye) talkTraiborn(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != toteTraiborn && event.NpcID != toteTraibornCut {
		return false
	}
	return q.beginTalk(event, q.selectTraiborn(event.Player))
}

func (q *templeOfTheEye) talkApprentice(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	stage := q.stageOf(p)
	if stage < toteStageSedridor || stage >= toteStageComplete {
		return false
	}
	variant := ""
	if apprentice, ok := toteTowerApprentices[event.NpcID]; ok {
		variant = q.selectTowerApprentice(p, apprentice)
	} else if apprentice, ok := toteTempleApprentices[event.NpcID]; ok {
		variant = q.selectTempleApprentice(p, apprentice)
	} else {
		return false
	}
	return q.beginTalk(event, variant)
}

// ---- journal and reward ----

var toteObjectives = []struct {
	at   int
	text string
}{
	{toteStageAppraised, "Investigate the eye amulet with Wizard Persten."},
	{toteStageTeaDrunk, "Bring Herbert, the Mage of Zamorak, a bucket of water and a strong cup of tea."},
	{toteStageEnergyDone, "Solve the Dark Mage's rune-order puzzle in the Abyss."},
	{toteStagePortalOpen, "Open the Wizards' Tower portal."},
	{toteStageGuardian, "Explore the Temple of the Eye."},
	{toteStageComplete, "Complete the Guardians of the Rift tutorial to close the rift."},
}

func (q *templeOfTheEye) buildJournal(p *game.Player, _ *Quest, stage int, _ *Row) []string {
	if stage == 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Wizard Persten</col> north of <col=800000>Al Kharid</col>.",
			"",
			"I will need:",
			"- <col=800000>A Runecrafting level of 10</col>",
			"- Completion of <col=800000>Enter the Abyss</col>",
		}
	}
	if stage >= toteStageComplete {
		return []string{"<col=ff0000>QUEST COMPLETE!</col>"}
	}
	var lines []string
	for i, objective := range toteObjectives {
		text := "Objective " + itoa(i+1) + ": " + objective.text
		if stage >= objective.at {
			text = "<str>" + text + "</str>"
		}
		lines = append(lines, text)
	}
	lines = append(lines, "", "Wizard Persten wants me to trace the origin of an ancient eye amulet.")
	if stage < toteStageAppraised {
		return append(lines, "", "I should show the <col=800000>eye amulet</col> to the <col=800000>Mage of Zamorak</col> in south-east Varrock.")
	}
	lines = append(lines, "<str>I showed the amulet to the Mage of Zamorak.</str>")
	if stage < toteStageTeaDrunk {
		return append(lines, "",
			"He wants a <col=800000>bucket of water</col> and a <col=800000>strong cup of tea</col>.",
			"The <col=800000>Tea Seller</col> at the eastern Varrock entrance sells the tea.")
	}
	lines = append(lines, "<str>The Mage of Zamorak drank the tea and offered a one-time teleport to the Abyss.</str>")
	if stage < toteStageInAbyss {
		return append(lines, "", "I should take his one-time teleport to the <col=800000>Abyss</col>.")
	}
	if stage < toteStageEnergy {
		return append(lines, "", "The <col=800000>Dark Mage</col> can trace the amulet's abyssal energy.")
	}
	if stage < toteStageEnergyDone {
		return append(lines, "", "I need to work out the order of the <col=800000>abyssal energy</col>.")
	}
	if stage < toteStageIncant {
		return append(lines, "", "I should ask the <col=800000>Dark Mage</col> for the incantation now the energy is in order.")
	}
	lines = append(lines, "<str>The Dark Mage gave me an abyssal incantation.</str>")
	if stage < toteStageTower {
		return append(lines, "", "I should take the <col=800000>abyssal incantation</col> back to <col=800000>Persten</col> in Al Kharid.")
	}
	lines = append(lines, "<str>Persten copied the incantation, kept the amulet and sent me to Sedridor.</str>")
	if stage < toteStageSedridor {
		return append(lines, "", "I should give the incantation to <col=800000>Archmage Sedridor</col> in the Wizards' Tower basement.")
	}
	lines = append(lines, "<str>I gave the incantation to Sedridor.</str>")
	if stage < toteStageRiddle {
		return append(lines, "", "I should speak to <col=800000>Wizard Traiborn</col> about his apprentices helping with it.")
	}
	lines = append(lines, "<str>Traiborn agreed to help if his apprentices solve his thingummywut puzzle.</str>")
	if stage < toteStageRiddleDone {
		return append(lines, "",
			"I should ask the three <col=800000>apprentices</col> about the puzzle,",
			"then tell <col=800000>Traiborn</col> the answer is 11.")
	}
	lines = append(lines, "<str>We solved the riddle of the thingummywut.</str>")
	if stage < toteStagePortalOpen {
		return append(lines, "", "I should speak to <col=800000>Sedridor</col> so the incantation can be performed.")
	}
	lines = append(lines, "<str>The incantation opened a portal in the tower basement.</str>")
	if stage < toteStageTemple {
		return append(lines, "", "I should enter the <col=800000>portal</col> in the Wizards' Tower basement.")
	}
	lines = append(lines, "<str>We reached the Temple of the Eye beneath the sea.</str>")
	if stage < toteStageApprentice {
		return append(lines, "", "I should talk to the <col=800000>apprentices</col> and then to <col=800000>Persten</col>.")
	}
	if stage < toteStageGuardian {
		return append(lines, "", "I should look at the markings with <col=800000>Persten</col>.")
	}
	lines = append(lines, "<str>Persten was dragged into an abyssal rift; the Great Guardian appeared.</str>")
	progress := q.tutorial(p)
	switch {
	case progress <= toteTutTamara:
		return append(lines, "", "I should speak to <col=800000>Felix</col> and <col=800000>Tamara</col> about the cells.")
	case progress <= toteTutCell:
		return append(lines, "", "I should place the <col=800000>weak cell</col> in the inactive cell tile.")
	case progress <= toteTutPiles:
		return append(lines, "", "I should assemble <col=800000>rune guardians</col> from the essence piles.")
	case progress == toteTutEssence:
		return append(lines, "", "I should make <col=800000>guardian essence</col> at the workbench.")
	case progress <= toteTutMindStones:
		return append(lines, "", "I should take the essence and an <col=800000>uncharged cell</col> to the <col=800000>Mind Altar</col>.")
	case progress == toteTutRepowered:
		return append(lines, "", "I should replace the barrier's cell and power up the <col=800000>Great Guardian</col>.")
	case progress <= toteTutWaterStones:
		return append(lines, "", "I need more guardian essence for the <col=800000>Water Altar</col>, then power the guardian again.")
	case progress == toteTutPoweredTwo:
		return append(lines, "", "I should make another rune guardian with the <col=800000>medium cell</col>.")
	case progress == toteTutMediumGuard:
		return append(lines, "", "The portal to the Water Altar has closed; Tamara's <col=800000>talisman</col> can return me there.")
	case progress == toteTutWaterTwo:
		return append(lines, "", "I should place the <col=800000>medium cell</col> in the inactive cell tile.")
	}
	lines = append(lines, "<str>The medium cell strengthened the barrier.</str>")
	return append(lines, "", "I should charge the <col=800000>Great Guardian</col> and close the rift!")
}

func (q *templeOfTheEye) grantReward(p *game.Player, _ *Quest, opts CompleteOptions) {
	q.clearConsumed(p)
	for _, itemID := range toteTutorialItems {
		toteTakeAll(p, itemID)
	}
	pogSendVarbit(p, 13757, 1)
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillRunecrafting, 5000)
	}
	if !toteHeld(p, toteItemMediumPouch) && !toteHeld(p, toteItemMediumPouch2) {
		if p81FreeSlots(p) == 0 {
			p81Drop(p, toteItemMediumPouch, 1, p.Location())
		} else {
			p81Give(p, toteItemMediumPouch, 1)
		}
	}
}

// ---- login / logout ----

func (q *templeOfTheEye) recoverScene(p *game.Player) {
	loc := p.Location()
	stage := q.stageOf(p)
	inLiveTemple := loc.X >= 3584 && loc.X <= 3647 && loc.Y >= 9472 && loc.Y <= 9535
	switch {
	case stage == toteStagePortalOpen:
		q.setStage(p, toteStageTemple)
		p81Move(p, toteTempleExplore)
	case stage == toteStageVision:
		q.setTutorial(p, toteTutStart)
		q.setStage(p, toteStageGuardian)
		p81Move(p, toteTutorialArrival)
	case stage == toteStageClosed:
		q.setStage(p, toteStageFinal)
		p81Move(p, toteBasementLanding)
	case stage >= toteStageTemple && stage <= toteStageGuardian && inLiveTemple:
		if stage == toteStageGuardian {
			p81Move(p, toteTutorialArrival)
		} else {
			p81Move(p, toteTempleExplore)
		}
	}
}

func (q *templeOfTheEye) handleLogin(p *game.Player) {
	q.migrateLegacy(p)
	q.clearConsumed(p)
	q.recoverScene(p)
	q.syncSpawns(p)
	q.tutorialHint(p)
	for _, apprentice := range toteTowerApprentices {
		pogSendVarbit(p, apprentice.varbit, boolInt(toteBit(p, toteAttrTowerSeen, apprentice.bit)))
	}
	q.syncEnergy(p)
	pogSendVarbit(p, toteVBTutorial, q.tutorial(p))
	pogSendVarbit(p, 13740, boolInt(toteBit(p, toteAttrTeleports, toteAbyssTeleportBit)))
	pogSendVarbit(p, 13753, boolInt(toteBit(p, toteAttrTeleports, toteTowerTeleportBit)))
	pogSendVarbit(p, 13746, boolInt(toteFlag(p, toteAttrIncantGiven)))
	pogSendVarbit(p, 13757, boolInt(q.quest.IsComplete(p)))
}

func (q *templeOfTheEye) handleLogout(p *game.Player) {
	q.stopTutorialAction(p)
	delete(q.assembling, p)
	delete(q.fightSwings, p)
	delete(q.phase, p)
	delete(q.incanting, p)
	q.clearLocSwaps(p)
	q.clearSpawns(p)
}

// ---- registration ----

func registerTempleOfTheEye(rt *runtime, api *plugins.Api) *templeOfTheEye {
	q := &templeOfTheEye{
		rt: rt, api: api,
		spawns:      map[*game.Player]map[string]*game.NPC{},
		phase:       map[*game.Player]string{},
		incanting:   map[*game.Player]bool{},
		assembling:  map[*game.Player]bool{},
		fightSwings: map[*game.Player]int{},
		locSwaps:    map[*game.Player]map[string]toteLocSwap{},
		actionStop:  map[*game.Player]*bool{},
	}
	for _, attr := range []string{
		toteAttrAskedWho, toteAttrDeclined, toteAttrTutorial, toteAttrSchema,
		toteAttrAmuletGiven, toteAttrIncantGiven, toteAttrPortalOpen,
		toteAttrTea, toteAttrTeleports, toteAttrDarkMage, toteAttrEnergyOrder,
		toteAttrEnergyProg, toteAttrTowerSeen, toteAttrTempleSeen,
		toteAttrMindBriefed, toteAttrMagePost, toteAttrFelixPost,
		toteAttrFelixCells, toteAttrFelixBench,
	} {
		api.PersistAttribute(attr)
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key: toteKey, Name: totePage,
		VarpID: toteVarp, HasVarp: true,
		VarbitID: toteVBStage, HasVarbit: true,
		StartedValue:    intPtr(toteStageStarted),
		CompletionValue: intPtr(toteStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillRunecrafting, Amount: 5000, Label: "Runecraft"},
		},
		ScrollItemID: intPtr(toteItemMediumPouch),
		OtherRewards: []string{
			"Access to the Guardians of the Rift minigame",
			"A medium pouch, if you do not already own one",
		},
		BuildJournal: q.buildJournal,
		OnReward:     q.grantReward,
	})
	api.OnNpcInteraction("Wizard Persten", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkPersten,
	})
	api.OnNpcInteraction("Mage of Zamorak", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkMage,
	})
	api.OnNpcInteraction("Tea Seller", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkTeaSeller,
	})
	api.OnNpcInteraction("Dark Mage", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkDarkMage,
	})
	api.OnNpcInteraction("Archmage Sedridor", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkSedridor,
	})
	api.OnNpcInteraction("Wizard Traiborn", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkTraiborn,
	})
	api.OnNpcInteraction("Apprentice Cordelia", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkApprentice,
	})
	api.OnNpcInteraction("Apprentice Felix", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkApprentice,
	})
	api.OnNpcInteraction("Apprentice Tamara", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkApprentice,
	})
	api.OnNpcInteraction("The Great Guardian", map[string]plugins.NpcInteractionHandler{
		"Power-up": q.powerUpGreatGuardian,
	})
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:condition", q.handleCondition)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnItemActionNamed("Eye amulet", map[string]plugins.ItemActionHandler{
		"Inspect": q.inspectAmulet,
	}, nil)
	api.OnItemActionNamed("Abyssal incantation", map[string]plugins.ItemActionHandler{
		"Read": q.readIncantation,
	}, nil)
	noted := false
	api.OnItemOnNpc(q.handleItemOnNpc, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObjectNamed("Portal talisman (water)", "Guardian of Water",
		func(event *plugins.ItemOnObjectEvent) bool {
			q.handleItemOnObject(event)
			return event.Handled
		}, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObjectNamed("Eye amulet", "Chaos altar", q.useAmuletOnChapel,
		&plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObject(q.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectInteractionNamed("Chaos altar", map[string]plugins.ObjectInteractionHandler{
		"Pray-at": q.handleChapelPray,
	})
	api.OnObjectInteractionNamed("Abyssal Rift", map[string]plugins.ObjectInteractionHandler{
		"Enter": q.handleAbyssalRift, "Pass-through": q.handleAbyssalRift,
	})
	api.OnObjectInteractionNamed("Portal", map[string]plugins.ObjectInteractionHandler{
		"Enter": q.handleNamedObject, "Pass-through": q.handleNamedObject,
		"Use": q.handleNamedObject,
	})
	api.OnObjectInteractionNamed("Weak cells", map[string]plugins.ObjectInteractionHandler{
		"Take": q.handleNamedObject, "Take-chisel": q.handleNamedObject,
	})
	api.OnObjectInteractionNamed("Uncharged cells", map[string]plugins.ObjectInteractionHandler{
		"Take": q.handleNamedObject,
	})
	for _, name := range []string{"Inactive cell tile", "Weak cell tile", "Medium cell tile"} {
		api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
			"Place-cell": q.handleNamedObject,
		})
	}
	api.OnObjectInteractionNamed("Essence pile (elemental)", map[string]plugins.ObjectInteractionHandler{
		"Assemble": q.handleNamedObject,
	})
	api.OnObjectInteractionNamed("Essence pile (catalytic)", map[string]plugins.ObjectInteractionHandler{
		"Assemble": q.handleNamedObject,
	})
	api.OnObjectInteractionNamed("Workbench", map[string]plugins.ObjectInteractionHandler{
		"Work-at": q.handleNamedObject,
	})
	for _, name := range []string{
		"Guardian parts", "Guardian remains", "Large guardian remains",
		"Huge guardian remains", "Fallen guardian",
	} {
		api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
			"Mine": q.handleNamedObject,
		})
	}
	api.OnObjectInteractionNamed("Guardian of Mind", map[string]plugins.ObjectInteractionHandler{
		"Enter": q.handleNamedObject,
	})
	api.OnObjectInteractionNamed("Guardian of Water", map[string]plugins.ObjectInteractionHandler{
		"Enter": q.handleNamedObject,
	})
	api.OnObjectInteractionNamed("Altar", map[string]plugins.ObjectInteractionHandler{
		"Craft-rune": q.handleNamedObject,
	})
	api.OnObjectInteractionNamed("Chisel", map[string]plugins.ObjectInteractionHandler{
		"Take": q.handleNamedObject,
	})
	api.OnObjectInteraction(q.handleObject)
	api.OnInterfaceActionButton([]int{totePuzzleCloseUID}, q.closePuzzle)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			q.handleLogin(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			q.handleLogout(event.Player)
		}
	})
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			q.handleLogin(p)
		}
	})
	api.OnCustomEvent("quest:stage-changed", func(payload any) {
		event, ok := payload.(*game.QuestStageChangedEvent)
		if !ok || event == nil || event.Player == nil || event.Key != toteKey {
			return
		}
		if event.Stage == 0 {
			// Admin reset: clear the quest's own state.
			p := event.Player
			for _, attr := range []string{
				toteAttrAskedWho, toteAttrDeclined, toteAttrAmuletGiven,
				toteAttrIncantGiven, toteAttrPortalOpen, toteAttrTea,
				toteAttrTeleports, toteAttrDarkMage, toteAttrEnergyProg,
				toteAttrTowerSeen, toteAttrTempleSeen, toteAttrMindBriefed,
				toteAttrMagePost, toteAttrFelixPost, toteAttrFelixCells,
				toteAttrFelixBench, toteAttrTutorial,
			} {
				p.SetAttribute(attr, 0)
			}
			p.SetAttribute(toteAttrEnergyOrder, "")
			delete(q.phase, p)
			delete(q.incanting, p)
			q.clearLocSwaps(p)
			q.syncEnergy(p)
		}
		q.syncSpawns(event.Player)
	})
	return q
}

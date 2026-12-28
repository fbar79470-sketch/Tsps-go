package quests

// The Final Dawn (members), Phase 169 worker B.
//
// Port of upstream TheFinalDawn.Quest.js (3,081 lines). The
// words come from the "The Final Dawn" transcript page; this
// file supplies the Talk-to handlers, prose-condition
// answers, the temple infiltration (robe check, sermon,
// passphrase, bed/drawer key + canvas, painting passage,
// chest + Enforcer fight), the Janus safe-house trap (dog,
// sack, blackjack), the Teumo basement drink puzzle, the
// Neypotzli keystone hunt and twins fight, the Crypt of
// Tonali assault (cultists + Ennius), the sun/moon chambers
// and the Mokhaiotl archive that completes the quest.
//
// Stage varbit 16663 "vmq4" (varp 4737, bits 0-6). Stages:
// 1 started, 3 Queen briefing, 4 temple sermon, 5 passphrase,
// 6 basement cutscene (bed/key/canvas), 7 canvas placed,
// 8 Enforcer confiscates the scroll, 9 Enforcer dead,
// 10 scroll read, 11 Queen sends you to the safe house,
// 14 Vibia outside, 15 window forced, 16 inside, 17 dog
// calmed, 18 door opened, 19 upstairs, 20 purse opened,
// 21 purse filled, 22 blackjack ready, 23 Janus captured,
// 24 basement key, 25 Queen reveals Cam Torum, 26 travel
// offer, 27 travelling, 28 Katlo cutscene, 29 Attala market,
// 30 Teumo's house, 31 Galna drunk, 32 drinks solved,
// 34 lever pulled, 35 eavesdropping ends, 36 report,
// 37 Neypotzli, 38 Eyatlalli, 39 fragment, 40 locate,
// 41 symbol, 43 twins, 44 twins dead, 45 Attala leaves,
// 46 crypt attacked, 47 waves, 50 waves clear, 51 Ennius,
// 52 Ennius dead, 53 descend, 55 cavern, 60 both puzzles
// done, 61 doors, 62 Metzli, 63 Metzli dead, 64 archive,
// 65 explore, 66 explore done, 67 finale, 68 complete.
//
// Requirements: 66 Thieving, 52 Runecrafting, 52 Fletching,
// The Heart of Darkness, Perilous Moons, Twilight's Promise
// and Children of the Sun complete. Rewards: 3 Quest points,
// Arkan blade, 55,000 Thieving / 25,000 Runecraft / 25,000
// Fletching XP, an antique lamp (when a slot is free), access
// to the Crypt of Tonali and the Doom of Mokhaiotl.
//
// Named gaps / fail-closed seams (upstream approximations
// carried over, plus Go-side ones):
//   - Cutscene cameras/fades are the captured key beats via
//     QuestScenes; arc moves, some shakes and full instancing
//     are approximated. Multi-speaker lines share the
//     transcript NPC chathead except the trap dog line.
//   - The temple chest lockpicking interface (811, four pins)
//     has no Go seam yet: at stage 7 the chest unlocks on
//     click with the solved message/varbit, then plays the
//     captured search transcript (fail-open deviation, the
//     fallenfromgrace precedent). The patrol can still kick
//     the player out before the click.
//   - Boss special attacks are ordinary spawned bosses; the
//     Enforcer patrol/detection is simulated from capture;
//     the Tonali agility shortcuts are not ported; the
//     descent (stage 53) moves straight to the cavern.
//   - Neypotzli entrances: upstream claims them through the
//     "perilous-moons:transport" event, which Go's Perilous
//     Moons does not emit (it moves the player itself). This
//     quest claims the same four objects in its object
//     handler; because plain object hooks all run, this
//     quest's later move wins at its stages. The transport
//     handler is still registered so the leg is live if the
//     event appears.
//   - Safe-house door scene: the closed door is hidden for
//     the owner and the open door placed as a scene loc, as
//     upstream; private collision removal has no Go seam, so
//     the doorway may still block walking (the quest moves
//     the player through it).
//   - Post-quest Itzla blade repurchase checks the inventory
//     (not the bank) and sells the blade back for 250,000
//     coins, as upstream.

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
)

const (
	tfdPage      = "The Final Dawn"
	tfdStartHook = "quest:the-final-dawn:start"

	tfdVarpID      = 4737
	tfdStageVarbit = 16663

	tfdStageStarted       = 1
	tfdStageTasked        = 3
	tfdStageSermon        = 4
	tfdStageBasement      = 5
	tfdStageBackroom      = 6
	tfdStageScroll        = 7
	tfdStageFight         = 8
	tfdStageEnforcer      = 9
	tfdStageReported      = 10
	tfdStageSafehouse     = 11
	tfdStageVibia         = 14
	tfdStageWindow        = 15
	tfdStageHome          = 16
	tfdStageDog           = 17
	tfdStageHouseOpen     = 18
	tfdStageUpstairs      = 19
	tfdStagePurseOpen     = 20
	tfdStagePurseSand     = 21
	tfdStageTrap          = 22
	tfdStageJanus         = 23
	tfdStageBasementKey   = 24
	tfdStageQueenCam      = 25
	tfdStageTravel        = 26
	tfdStageArrived       = 27
	tfdStageCamTorum      = 28
	tfdStageMarket        = 29
	tfdStageTeumo         = 30
	tfdStageTeumoBasement = 31
	tfdStagePuzzle        = 32
	tfdStageLever         = 34
	tfdStageEavesdrop     = 35
	tfdStageReport2       = 36
	tfdStageNeyEntry      = 37
	tfdStageEyat          = 38
	tfdStageNeypotzli     = 39
	tfdStageLocate        = 40
	tfdStageSymbol        = 41
	tfdStageTwinsFight    = 43
	tfdStageTwins         = 44
	tfdStageAttalaDone    = 45
	tfdStageCrypt         = 46
	tfdStageWaves         = 47
	tfdStageWavesEnd      = 50
	tfdStageEnnius        = 51
	tfdStageEnniusDead    = 52
	tfdStageDescend       = 53
	tfdStageCavern        = 55
	tfdStagePuzzlesDone   = 60
	tfdStageDoors         = 61
	tfdStageMetzli        = 62
	tfdStageMetzliDead    = 63
	tfdStageArchive       = 64
	tfdStageExplore       = 65
	tfdStageExploreDone   = 66
	tfdStageFinale        = 67
	tfdStageComplete      = 68

	// NPC ids (captured / gameval).
	tfdServiusBasementID = 14311
	tfdServiusCryptID    = 14309
	tfdQueenTalkID       = 14293
	tfdQueenInterrogate  = 14290
	tfdItzlaQuestID      = 14279
	tfdSunItzlaID        = 14282
	tfdMoonItzlaID       = 14281
	tfdAttalaTalkID      = 13415
	tfdAttalaBasementID  = 14338
	tfdGalnaID           = 14342
	tfdVibiaOutsideID    = 14302
	tfdVibiaInsideID     = 14303
	tfdEyatlalliTalkID   = 14354
	tfdKatloTalkID       = 14347
	tfdJanusTalkID       = 14241
	tfdJanusUnconscious  = 14243
	tfdJanusBasementID   = 14245
	tfdFuriaTalkID       = 14330
	tfdEmissaryTempleID  = 13706
	tfdGuardDogID        = 14236
	tfdEnforcerID        = 14268
	tfdTemplePatrolID    = 14266
	tfdChimalliID        = 14362
	tfdLuciusID          = 14363
	tfdEnniusBossID      = 14331
	tfdMetzliBossID      = 14313
	tfdCultistMeleeID    = 14401
	tfdCultistRangedID   = 14407

	// Item ids.
	tfdScrollItem       = 30949
	tfdCanvasItem       = 30950
	tfdDrawerKeyItem    = 30951
	tfdEssenceItem      = 30962
	tfdKnifeBladeItem   = 30965
	tfdAncientRootsItem = 30963
	tfdKindlingItem     = 30964
	tfdFragmentItem     = 30961
	tfdArkanBladeItem   = 30955
	tfdAntiqueLampItem  = 30960
	tfdSandyPurseItem   = 30943
	tfdCoinPurseItem    = 30941
	tfdEmptyPurseItem   = 30942
	tfdBlackjackItem    = 30944
	tfdBranchItem       = 30945
	tfdAlansBonesItem   = 30973
	tfdBonesItem        = 526
	tfdCookedMeatItem   = 2142
	tfdRawBeefItem      = 2132
	tfdRawChickenItem   = 2138
	tfdKnifeItem        = 946
	tfdEmptySackItem    = 5418
	tfdPotatoSackItem   = 5424 // sack_potato_3
	tfdPotatoItem       = 1942
	tfdBeerItem         = 1917
	tfdStoutItem        = 1913
	tfdSteamforgeItem   = 29412
	tfdMindBombItem     = 1907
	tfdBeerGlassItem    = 1919
	tfdCoinsItem        = 995
	tfdStoneTabletItem  = 30952
	tfdRobeTopItem      = 29870 // emissary robe top
	tfdRobeBottomItem   = 29872 // emissary robe bottom
	tfdBladePrice       = 250000

	// Object ids.
	tfdBedObject        = 56534
	tfdChestObject      = 56537
	tfdChestVarbit      = 16693
	tfdWindowObject     = 56498
	tfdDoorObject       = 56513
	tfdDoorOpenObject   = 56514
	tfdPlantObject      = 56470
	tfdSandPotObject    = 56472
	tfdSafeStairsObject = 52630
	tfdTempleStairsObj  = 54518
	tfdTeumoStairsObj   = 56476
	tfdFireplaceObject  = 56496
	tfdFireLitObject    = 56497
	tfdSunStatueObject  = 56679
	tfdSunUrnObject     = 56682
	tfdSunAltarObject   = 56687
	tfdMoonStatueObject = 56690
	tfdMoonRootsObject  = 56693
	tfdMoonToolsObject  = 56697
	tfdSymbolObject     = 56620
	tfdNeyEntryObject   = 51375
	tfdStreamboundObj   = 51376
	tfdAncientPrisonObj = 51377
	tfdEarthboundObj    = 51378
	tfdCryptEntryObject = 56636
	tfdSkeletonObject   = 56595
	tfdRalosObject      = 56600
	tfdLiftObject       = 56647
	tfdLiftVarbit       = 16694
	tfdCryptExitObject  = 56637

	// Sibling varbits mirrored from real progress only.
	tfdBeerGivenVarbit    = 16670
	tfdDrawUnlockedVarbit = 16667
	tfdSunProgressVarbit  = 16675
	tfdSunItzlaVarbit     = 16712
	tfdMoonProgressVarbit = 16677
	tfdFinalRalosVarbit   = 16695
	tfdFinalRanulVarbit   = 16696
	tfdFinalTabletVarbit  = 16697
	tfdFinalDoorVarbit    = 16717
	tfdCheckpointVarbit   = 16671
	tfdSunOrderVarbit     = 16676
	tfdMoonOrderVarbit    = 16692
	tfdLoginVarbit        = 16668

	tfdAtmosphericVarbit = 16110

	// Attributes (upstream names kept so saves carry over).
	tfdBitsAttr       = "quest.the_final_dawn.bits"
	tfdSunAttr        = "quest.the_final_dawn.sun"
	tfdMoonAttr       = "quest.the_final_dawn.moon"
	tfdFragmentAttr   = "quest.the_final_dawn.fragment" // legacy, read-only
	tfdCheckpointAttr = "the-final-dawn:neypotzli-checkpoint"
	tfdBarrelsAttr    = "quest.the_final_dawn.barrels"
	tfdSunItzlaAttr   = "the-final-dawn:sun-itzla"
	tfdSunOrderAttr   = "the-final-dawn:sun-order"
	tfdMoonOrderAttr  = "the-final-dawn:moon-order"
	tfdChestSolved    = "the-final-dawn:chest-lockpick-solved"
	tfdWaveAttr       = "the-final-dawn:wave"
	tfdLiftAttr       = "the-final-dawn:lift-activated"
	tfdSafehouseAttr  = "quest.the_final_dawn.safehouse-talked"
	tfdTeumoIntroAttr = "quest.the_final_dawn.teumo-intro"
	tfdPostTalkAttr   = "quest.the_final_dawn.post-talk"

	tfdBitDogCalmed    = 1 << 0
	tfdBitSackGiven    = 1 << 1
	tfdBitJanusCapture = 1 << 2
	tfdBitLever        = 1 << 3
	tfdBitTabletOne    = 1 << 4
	tfdBitTabletTwo    = 1 << 5
	tfdBitRalos        = 1 << 6
	tfdBitRanul        = 1 << 7
	tfdBitBladePending = 1 << 8
	tfdBitHoleSeen     = 1 << 9
	tfdBitDoor         = 1 << 10
	tfdExploreBits     = tfdBitTabletOne | tfdBitTabletTwo |
		tfdBitRalos | tfdBitRanul | tfdBitDoor
)

var (
	tfdServiusIDs = map[int]bool{
		12652: true, 12899: true, 12900: true, 12901: true,
		13694: true, 14307: true, 14374: true, 14377: true,
		14054: true, 14249: true, 14308: true, 14309: true,
		14310: true, 14311: true, 14376: true,
	}
	tfdQueenIDs = map[int]bool{
		11012: true, 13695: true, 14287: true, 14288: true,
		14289: true, 14290: true, 14291: true, 14292: true,
		14294: true, 14296: true, 14297: true, 14373: true,
		14389: true, 14396: true, 14469: true, 14251: true,
		14293: true,
	}
	tfdItzlaIDs = map[int]bool{
		12650: true, 12651: true, 12896: true, 12897: true,
		12898: true, 13690: true, 13691: true, 13692: true,
		13693: true, 14277: true, 14279: true, 14280: true,
		14281: true, 14282: true, 14283: true, 14284: true,
		14286: true,
	}
	tfdSunItzlaIDs  = map[int]bool{14282: true, 14283: true, 14284: true}
	tfdAttalaIDs    = map[int]bool{12861: true, 13099: true, 14336: true, 14339: true, 13415: true, 14337: true, 14338: true, 14340: true, 16669: true}
	tfdVibiaIDs     = map[int]bool{14298: true, 14299: true, 14301: true, 14302: true, 14303: true}
	tfdEyatlalliIDs = map[int]bool{12869: true, 12870: true, 14355: true, 14354: true}
	tfdKatloIDs     = map[int]bool{14346: true, 14347: true, 14348: true}
	tfdEmissaryIDs  = map[int]bool{
		13706: true, 13707: true, 13708: true, 13709: true,
		13710: true, 13711: true, 13712: true, 13713: true,
		13720: true, 13721: true, 13744: true,
	}
	tfdDogIDs        = map[int]bool{14236: true, 14237: true}
	tfdDrawers       = map[int]bool{56530: true, 56531: true, 56532: true, 56533: true}
	tfdPaintings     = map[int]bool{56522: true, 56526: true}
	tfdTempleEntry   = map[int]bool{56528: true, 56539: true, 56540: true}
	tfdShelfObjects  = map[int]bool{56487: true, 56489: true}
	tfdBarrelObjects = map[int]bool{56490: true, 56491: true, 56492: true, 56493: true, 56494: true}
	tfdHoleObjects   = map[int]bool{56478: true, 56479: true, 56480: true, 56483: true}
	tfdMoonPlatforms = map[int]bool{56700: true, 56703: true}
	tfdCryptDoors    = map[int]bool{56642: true, 56643: true, 56644: true}
	tfdRanulObjects  = map[int]bool{56602: true, 56603: true, 56604: true}
	tfdRuinsDoors    = map[int]bool{56613: true, 56614: true, 56615: true}
	tfdPhraseWords   = map[string]bool{
		"Suffering.": true, "Dark.": true, "Light.": true,
		"Final.": true, "Rise.": true, "Dawn.": true,
		"Sacrifice.": true, "Eclipse.": true,
	}
	tfdDirectionIndex = map[string]int{
		"North-east.": 0, "East.": 1, "South-east.": 2,
		"South.": 3, "South-west.": 4, "West.": 5,
		"North-west.": 6, "North.": 7,
	}
)

// Tiles.
var (
	tfdPatrolTile       = game.Location{X: 1684, Y: 9706, Z: 0}
	tfdPatrolKickTile   = game.Location{X: 1679, Y: 9698, Z: 0}
	tfdBasementEntry    = game.Location{X: 1672, Y: 9687, Z: 0}
	tfdCorridorTile     = game.Location{X: 1711, Y: 9704, Z: 0}
	tfdHiddenRoomTile   = game.Location{X: 1723, Y: 9708, Z: 0}
	tfdEnforcerTile     = game.Location{X: 1723, Y: 9707, Z: 0}
	tfdPalaceTile       = game.Location{X: 1680, Y: 3176, Z: 0}
	tfdCamTorumTile     = game.Location{X: 1440, Y: 9560, Z: 1}
	tfdMarketTile       = game.Location{X: 1441, Y: 9550, Z: 1}
	tfdTeumoHouseTile   = game.Location{X: 1466, Y: 9571, Z: 1}
	tfdTeumoBasement    = game.Location{X: 1468, Y: 9572, Z: 0}
	tfdNeypotzliTile    = game.Location{X: 1439, Y: 9600, Z: 1}
	tfdNeyInteriorTile  = game.Location{X: 1440, Y: 9616, Z: 1}
	tfdStreamboundTile  = game.Location{X: 1481, Y: 9669, Z: 0}
	tfdEarthboundTile   = game.Location{X: 1390, Y: 9676, Z: 0}
	tfdAncientPrison    = game.Location{X: 1347, Y: 9590, Z: 0}
	tfdTwinsArenaTile   = game.Location{X: 1362, Y: 9520, Z: 0}
	tfdTwinsLanding     = game.Location{X: 1363, Y: 9518, Z: 0}
	tfdCavernTile       = game.Location{X: 1330, Y: 9450, Z: 1}
	tfdMetzliChamber    = game.Location{X: 1311, Y: 9497, Z: 1}
	tfdSunItzlaTile     = game.Location{X: 1327, Y: 9446, Z: 1}
	tfdMoonItzlaTile    = game.Location{X: 1298, Y: 9446, Z: 1}
	tfdInterrogationAt  = game.Location{X: 1650, Y: 9493, Z: 0}
	tfdSafehouseInside  = game.Location{X: 1651, Y: 3094, Z: 0}
	tfdSafehouseZone    = plugins.Zone{MinX: 1643, MaxX: 1655, MinY: 3087, MaxY: 3099, Levels: []int{0, 1, 2}}
	tfdTeumoBasementZon = plugins.Zone{MinX: 1460, MaxX: 1474, MinY: 9563, MaxY: 9576, Levels: []int{0}}
)

// Sun puzzle: altar tiles clockwise from north-east, the two
// captured orders ([Itzla altar, player altar] per step) and
// Itzla's recorded stand tiles (east / north-west / north;
// other directions fall back to the altar tile).
var (
	tfdSunAltarTiles = [][2]int{
		{1337, 9453}, {1339, 9446}, {1337, 9439}, {1330, 9436},
		{1323, 9439}, {1320, 9446}, {1323, 9453}, {1330, 9456},
	}
	tfdSunAltarNames = []string{
		"north-east", "east", "south-east", "south",
		"south-west", "west", "north-west", "north",
	}
	tfdSunWords = map[int]string{
		2: "Oma", 4: "Naui", 5: "Kuli", 6: "Chaki",
		7: "Koma", 8: "Ueai",
	}
	tfdSunOrderSteps = map[int][][2]int{
		1: {{1, 5}, {7, 3}, {6, 4}},
		2: {{7, 3}, {1, 5}, {6, 4}},
	}
	tfdSunStandTiles = map[int][2]int{
		1: {1338, 9446}, 6: {1324, 9452}, 7: {1330, 9454},
	}
	tfdMoonNeeds = []int{2, 6, 6}
)

var tfdDrinkByBarrel = map[int]int{
	56490: tfdBeerGlassItem, 56491: tfdBeerItem,
	56492: tfdSteamforgeItem, 56493: tfdStoutItem,
	56494: tfdMindBombItem,
}

var tfdBarrelInspect = map[int]string{
	56490: "The barrel seems to be empty.",
	56491: "The barrel smells like a standard Gielinorian pub.",
	56492: "A very small amount of steam seems to be coming out of the barrel.",
	56493: "Parts of the barrel have been stained by some sort of black liquid.",
	56494: "It sounds like whatever is in the barrel is bubbling a fair bit.",
}

var tfdPlacedDrink = map[int]string{
	tfdBeerItem:       "You place a glass of beer on the barrel and hear a clicking sound as you do so.",
	tfdStoutItem:      "You place a glass of dwarven stout on the barrel and hear a clicking sound as you do so.",
	tfdSteamforgeItem: "You place a glass of steamforge brew on the barrel and hear a clicking sound as you do so.",
	tfdMindBombItem:   "You place a glass of wizard's mind bomb on the barrel and hear a clicking sound as you do so.",
	tfdBeerGlassItem:  "You place the empty beer glass on the barrel and hear a clicking sound as you do so.",
}

var tfdBarrelLocs = []struct{ id, x, y, face int }{
	{56490, 1469, 9571, 3}, {56491, 1466, 9573, 1},
	{56492, 1464, 9568, 2}, {56493, 1466, 9568, 3},
	{56494, 1471, 9567, 2},
}

var tfdInterrogationCast = []struct{ id, x, y, faceX, faceY int }{
	{14307, 1651, 9491, 1652, 9492},
	{tfdJanusBasementID, 1655, 9492, 1652, 9492},
	{tfdQueenInterrogate, 1652, 9492, 1655, 9492},
	{14368, 1651, 9495, 1652, 9492},
	{14367, 1649, 9490, 1652, 9492},
	{14371, 1648, 9495, 1652, 9492},
	{14299, 1652, 9490, 1652, 9492},
}

var tfdCryptSceneLocs = []struct{ id, x, y, face int }{
	{56638, 1308, 9358, 3}, {56638, 1307, 9357, 2},
	{56638, 1304, 9354, 1}, {56638, 1310, 9358, 1},
	{56638, 1313, 9359, 0}, {56638, 1316, 9357, 0},
	{56808, 1309, 9359, 1}, {56808, 1306, 9355, 1},
	{56810, 1305, 9356, 0}, {56808, 1318, 9357, 2},
	{56808, 1315, 9358, 2}, {56808, 1308, 9351, 3},
}

var tfdWaveComposition = [][2]int{
	{4, 0}, {3, 0}, {2, 1}, {2, 2}, {3, 2}, {2, 2},
}

// Strange Tile links: sun/moon chamber links (stages 55-61)
// and the crypt lower-floor pairs (stage 53+).
var tfdStrangeLinks = map[string][3]int{
	"1299,9455,1": {1304, 9446, 2}, "1304,9446,2": {1299, 9455, 1},
	"1323,9443,1": {1316, 9446, 2}, "1316,9446,2": {1323, 9443, 1},
}

var tfdCryptStrangePairs = [][2][3]int{
	{{1332, 9382, 0}, {1328, 9379, 1}},
	{{1315, 9387, 0}, {1319, 9384, 1}},
	{{1303, 9389, 0}, {1298, 9383, 1}},
	{{1290, 9396, 0}, {1293, 9394, 1}},
	{{1296, 9402, 0}, {1292, 9409, 1}},
	{{1320, 9396, 0}, {1325, 9397, 1}},
	{{1315, 9409, 0}, {1322, 9407, 1}},
}

var tfdSunStrangeTiles = map[string]bool{
	"1316,9446,2": true, "1323,9443,1": true,
	"1332,9382,0": true, "1328,9379,1": true,
	"1303,9389,0": true, "1298,9383,1": true,
	"1296,9402,0": true, "1292,9409,1": true,
	"1320,9396,0": true, "1325,9397,1": true,
}

type tfdSender interface {
	p81Sender
	SendCameraReset()
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	GetVarbit(id int) int
	SendObjectRemoval(id, x, y, z, typ, face int)
}

func tfdSenderOf(p *game.Player) tfdSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(tfdSender)
	return sender
}

type tfdPatrolState struct {
	npc       *game.NPC
	x         int
	direction int
	key       *tfdPatrolState
}

type theFinalDawn struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes

	phraseWords  map[*game.Player][]string
	tracked      map[*game.Player]map[string]*game.NPC
	patrols      map[*game.Player]*tfdPatrolState
	ownedLocs    map[*game.Player]map[string]*game.GameObject
	cameraTokens map[*game.Player]int
	moonPrompt   map[*game.Player]*game.EnteredAmountAction
	strangeLand  map[*game.Player]string
	cultists     map[*game.Player][]*game.NPC
}

func (q *theFinalDawn) stage(p *game.Player) int { return q.quest.GetStage(p) }

func (q *theFinalDawn) setStage(p *game.Player, stage int) {
	q.quest.SetStage(p, stage)
	if stage == tfdStageCavern {
		q.sunItzla(p)
	}
	q.ensureQuestNpcs(p)
	q.syncVarbits(p)
}

func (q *theFinalDawn) bits(p *game.Player) int { return p81Attr(p, tfdBitsAttr) }

func (q *theFinalDawn) hasBit(p *game.Player, bit int) bool {
	return q.bits(p)&bit != 0
}

func (q *theFinalDawn) setBit(p *game.Player, bit int, on bool) {
	if on {
		p.SetAttribute(tfdBitsAttr, q.bits(p)|bit)
	} else {
		p.SetAttribute(tfdBitsAttr, q.bits(p)&^bit)
	}
}

func tfdHeld(p *game.Player, itemID int) bool { return p81Has(p, itemID, 1) }

// tfdGive is upstream give(): one item if a slot is free,
// else the full message.
func tfdGive(p *game.Player, itemID int, fullMessage string) bool {
	if p81FreeSlots(p) <= 0 {
		if fullMessage != "" {
			p.SendMessage(fullMessage)
		}
		return false
	}
	p81Give(p, itemID, 1)
	return true
}

func (q *theFinalDawn) questActive(p *game.Player) bool {
	return q.stage(p) >= tfdStageStarted && !q.quest.IsComplete(p)
}

func (q *theFinalDawn) meetsRequirements(p *game.Player) bool {
	skills := p.Skills()
	return skills.MaxLevel(game.SkillThieving) >= 66 &&
		skills.MaxLevel(game.SkillRunecrafting) >= 52 &&
		skills.MaxLevel(game.SkillFletching) >= 52 &&
		k132aQuestComplete(q.rt, p, "the_heart_of_darkness") &&
		k132aQuestComplete(q.rt, p, "perilous_moons") &&
		k132aQuestComplete(q.rt, p, "twilights_promise") &&
		k132aQuestComplete(q.rt, p, "children_of_the_sun")
}

func tfdWearingRobes(p *game.Player) bool {
	equipment := p.Equipment()
	if equipment == nil {
		return false
	}
	items := equipment.Items()
	body, legs := 0, 0
	if game.BodySlot < len(items) {
		body = items[game.BodySlot].ID()
	}
	if game.LegSlot < len(items) {
		legs = items[game.LegSlot].ID()
	}
	return body == tfdRobeTopItem && legs == tfdRobeBottomItem
}

func (q *theFinalDawn) play(p *game.Player, npcID int, variant string, npc *game.NPC) bool {
	return q.rt.startTranscript(p, npcID, tfdPage, variant, npc)
}

func (q *theFinalDawn) correctPassphrase(p *game.Player) bool {
	words := q.phraseWords[p]
	return len(words) == 2 && words[0] == "Final." && words[1] == "Dawn."
}

// cameraBeat plays a captured camera move and resets it
// unless a newer beat replaced it.
func (q *theFinalDawn) cameraBeat(p *game.Player, move, look CameraTile, resetTicks int) {
	q.cameraTokens[p]++
	token := q.cameraTokens[p]
	q.scenes.Camera(p, move, look, DefaultCameraRates)
	q.scenes.Later(p, resetTicks, func() {
		if !p.IsRegistered() || q.cameraTokens[p] != token {
			return
		}
		if sender := tfdSenderOf(p); sender != nil {
			sender.SendCameraReset()
		}
	})
}

func (q *theFinalDawn) fadePulse(p *game.Player) {
	q.scenes.Fade(p, true)
	q.scenes.Later(p, 2, func() {
		q.scenes.Fade(p, false)
		q.scenes.Later(p, 2, func() { q.scenes.CloseFade(p) })
	})
}

func (q *theFinalDawn) fadedStep(p *game.Player, action func(), holdTicks int) {
	q.scenes.Controls(p, true, true)
	q.scenes.Fade(p, true)
	q.scenes.Later(p, holdTicks, func() {
		action()
		q.scenes.Fade(p, false)
		q.scenes.Later(p, 2, func() {
			q.scenes.CloseFade(p)
			q.scenes.Controls(p, false, false)
		})
	})
}

// whenIdle runs action once the chatbox is clear, so a
// closing transcript cannot wipe it.
func (q *theFinalDawn) whenIdle(p *game.Player, action func()) {
	q.rt.p81Later(p, 2, func() {
		if !p.IsRegistered() {
			return
		}
		if q.scenes.ChatOpen(p) {
			q.whenIdle(p, action)
			return
		}
		action()
	})
}

func tfdCameraShake(p *game.Player, axis, random int) {
	sender := tfdSenderOf(p)
	if sender == nil {
		return
	}
	if random == 0 || sender.GetVarbit(tfdAtmosphericVarbit) != 1 {
		sender.SendCameraShake(axis, random, 0, 0)
	}
}

func tfdLocKey(loc game.Location) string {
	return itoa(loc.X) + "," + itoa(loc.Y) + "," + itoa(loc.Z)
}

// ---- tracked owner-only NPCs ----

func (q *theFinalDawn) trackedNPC(p *game.Player, key string) *game.NPC {
	if byKey := q.tracked[p]; byKey != nil {
		return byKey[key]
	}
	return nil
}

// syncTracked spawns/moves/removes one owner-only quest NPC
// (upstream syncTracked). A nil definition removes it.
func (q *theFinalDawn) syncTracked(p *game.Player, key string, id int, tile *game.Location) *game.NPC {
	byKey := q.tracked[p]
	if byKey == nil {
		byKey = map[string]*game.NPC{}
		q.tracked[p] = byKey
	}
	existing := byKey[key]
	if tile == nil {
		if existing != nil && existing.IsRegistered() {
			q.api.RemoveNpc(existing)
		}
		delete(byKey, key)
		return nil
	}
	if existing != nil && existing.IsRegistered() && existing.ID == id {
		if existing.Location() != *tile {
			p81MoveNPC(existing, *tile)
		}
		return existing
	}
	if existing != nil && existing.IsRegistered() {
		q.api.RemoveNpc(existing)
	}
	npc := p81SpawnOwner(q.api, id, *tile, p)
	if npc != nil {
		byKey[key] = npc
	}
	return npc
}

func tfdTilePtr(x, y, z int) *game.Location {
	return &game.Location{X: x, Y: y, Z: z}
}

func (q *theFinalDawn) heldPotatoSack(p *game.Player) bool {
	// sack_potato_1..10: only the captured Potatoes(3) id is
	// known without a cache lookup seam; the empty sack is
	// checked by the caller too.
	return tfdHeld(p, tfdPotatoSackItem)
}

func (q *theFinalDawn) ensureSafehouseLoot(p *game.Player) {
	stage := q.stage(p)
	if stage < tfdStageHome || stage > tfdStageJanus {
		return
	}
	manager := q.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	type loot struct {
		itemID int
		tile   game.Location
		skip   bool
	}
	entries := []loot{
		{tfdPotatoSackItem, game.Location{X: 1645, Y: 3091, Z: 0},
			q.heldPotatoSack(p) || tfdHeld(p, tfdEmptySackItem)},
		{tfdKnifeItem, game.Location{X: 1646, Y: 3095, Z: 0},
			tfdHeld(p, tfdKnifeItem)},
	}
	if stage >= tfdStageUpstairs && stage <= tfdStagePurseSand {
		entries = append(entries, loot{tfdCoinPurseItem,
			game.Location{X: 1649, Y: 3096, Z: 1},
			tfdHeld(p, tfdCoinPurseItem) || tfdHeld(p, tfdEmptyPurseItem) ||
				tfdHeld(p, tfdSandyPurseItem)})
	}
	for _, entry := range entries {
		if entry.skip {
			continue
		}
		if manager.GetGroundItem(p.Username, entry.itemID, entry.tile) != nil {
			continue
		}
		manager.Register(game.NewItemOnGround(
			game.GroundItemSeenByPlayer, p.Username, entry.tile,
			entry.itemID, 1, nil, false, -1, false, nil))
	}
}

// ---- temple patrol ----

func (q *theFinalDawn) startPatrol(p *game.Player, npc *game.NPC) {
	if q.patrols[p] != nil || npc == nil {
		return
	}
	state := &tfdPatrolState{npc: npc, x: tfdPatrolTile.X, direction: 1}
	state.key = state
	q.patrols[p] = state
	q.rt.p81Every(state.key, func() bool {
		if q.patrols[p] != state || !npc.IsRegistered() {
			return false
		}
		state.x += state.direction
		if state.x > 1703 || state.x < tfdPatrolTile.X {
			state.direction *= -1
			state.x += state.direction * 2
		}
		p81MoveNPC(npc, game.Location{X: state.x, Y: tfdPatrolTile.Y, Z: tfdPatrolTile.Z})
		loc, guard := p.Location(), npc.Location()
		if loc.Z == tfdPatrolTile.Z &&
			absInt(loc.X-guard.X) <= 2 && absInt(loc.Y-guard.Y) <= 1 {
			if sender := tfdSenderOf(p); sender != nil {
				sender.SendInterfaceRemoval()
			}
			npc.ForceChat("This area is off limits to you!")
			p.SendMessage("A guard spots you in a restricted area and kicks you out.")
			p81Move(p, tfdPatrolKickTile)
		}
		return true
	})
}

func (q *theFinalDawn) stopPatrol(p *game.Player) {
	state := q.patrols[p]
	if state == nil {
		return
	}
	q.rt.p81Cancel(state.key)
	delete(q.patrols, p)
}

// ---- stage-driven NPC sync ----

func (q *theFinalDawn) ensureQuestNpcs(p *game.Player) {
	if p == nil {
		return
	}
	stage := q.stage(p)
	if q.quest.IsComplete(p) {
		return
	}
	templePhase := stage >= tfdStageTasked && stage < tfdStageReported
	if templePhase {
		q.syncTracked(p, "emissary-temple", tfdEmissaryTempleID, tfdTilePtr(1676, 3244, 0))
	} else {
		q.syncTracked(p, "emissary-temple", 0, nil)
	}
	patrolActive := stage >= tfdStageSermon && stage < tfdStageFight
	var patrol *game.NPC
	if patrolActive {
		patrol = q.syncTracked(p, "temple-patrol", tfdTemplePatrolID, &tfdPatrolTile)
	} else {
		q.syncTracked(p, "temple-patrol", 0, nil)
	}
	if patrolActive && patrol != nil {
		q.startPatrol(p, patrol)
	} else {
		q.stopPatrol(p)
	}
	homeInvasion := stage >= tfdStageReported && stage <= tfdStageJanus
	if homeInvasion {
		if stage >= tfdStageHouseOpen {
			q.syncTracked(p, "vibia-house", tfdVibiaInsideID, tfdTilePtr(1651, 3093, 0))
		} else {
			q.syncTracked(p, "vibia-house", tfdVibiaOutsideID, tfdTilePtr(1653, 3087, 0))
		}
		dogX := 1651
		if stage == tfdStageJanus {
			dogX = 1650
		}
		q.syncTracked(p, "guard-dog", tfdGuardDogID, tfdTilePtr(dogX, 3094, 0))
	} else {
		q.syncTracked(p, "vibia-house", 0, nil)
		q.syncTracked(p, "guard-dog", 0, nil)
	}
	if stage == tfdStageJanus && q.hasBit(p, tfdBitJanusCapture) {
		q.syncTracked(p, "janus-captured", tfdJanusUnconscious, tfdTilePtr(1647, 3093, 0))
	} else {
		q.syncTracked(p, "janus-captured", 0, nil)
	}
	if stage >= tfdStageMarket && stage < tfdStageNeypotzli {
		q.syncTracked(p, "galna", tfdGalnaID, &tfdTeumoHouseTile)
	} else {
		q.syncTracked(p, "galna", 0, nil)
	}
	inBasement := stage >= tfdStageTeumoBasement && stage < tfdStageNeypotzli
	if inBasement {
		q.syncTracked(p, "attala-basement", tfdAttalaBasementID, tfdTilePtr(1466, 9571, 0))
		q.syncTracked(p, "servius-basement", tfdServiusBasementID, tfdTilePtr(1467, 9570, 0))
	} else {
		q.syncTracked(p, "attala-basement", 0, nil)
		q.syncTracked(p, "servius-basement", 0, nil)
	}
	if stage >= tfdStageNeyEntry && stage < tfdStageLocate {
		q.syncTracked(p, "eyatlalli", tfdEyatlalliTalkID, tfdTilePtr(1439, 9627, 1))
	} else {
		q.syncTracked(p, "eyatlalli", 0, nil)
	}
	if stage == tfdStageTwinsFight {
		q.spawnTwins(p)
	} else {
		q.syncTracked(p, "chimalli", 0, nil)
		q.syncTracked(p, "lucius", 0, nil)
	}
	if stage == tfdStageMetzli {
		q.spawnMetzli(p)
	}
	if stage == tfdStageTwins || stage == tfdStageAttalaDone || stage == tfdStageCrypt {
		q.syncTracked(p, "servius-teklan", tfdServiusCryptID, tfdTilePtr(1236, 3105, 0))
	} else {
		q.syncTracked(p, "servius-teklan", 0, nil)
	}
	sunPuzzle := stage == tfdStageCavern
	if tile := tfdItzlaTileForStage(stage); tile != nil && !sunPuzzle {
		q.syncTracked(p, "itzla", tfdItzlaQuestID, tile)
	} else {
		q.syncTracked(p, "itzla", 0, nil)
	}
	if sunPuzzle {
		stand := q.sunItzlaStandTile(p)
		q.syncTracked(p, "itzla-sun", tfdSunItzlaID, tfdTilePtr(stand[0], stand[1], 1))
		q.syncTracked(p, "itzla-moon", tfdMoonItzlaID, &tfdMoonItzlaTile)
	} else {
		q.syncTracked(p, "itzla-sun", 0, nil)
		q.syncTracked(p, "itzla-moon", 0, nil)
	}
	q.ensureTeumoBarrels(p)
	q.ensureSafehouseLoot(p)
}

func tfdItzlaTileForStage(stage int) *game.Location {
	switch {
	case stage >= tfdStageEnnius && stage <= tfdStageDescend:
		return tfdTilePtr(1312, 9493, 1)
	case stage == tfdStageCavern:
		return &tfdSunItzlaTile
	case stage >= tfdStagePuzzlesDone && stage <= tfdStageDoors:
		return tfdTilePtr(1311, 9464, 1)
	case stage >= tfdStageMetzli && stage <= tfdStageArchive:
		return &tfdMetzliChamber
	case stage >= tfdStageExplore:
		return tfdTilePtr(1311, 9533, 1)
	}
	return nil
}

// syncVarbits mirrors only the progress the quest actually
// holds into the sibling varbits.
func (q *theFinalDawn) syncVarbits(p *game.Player) {
	sender := tfdSenderOf(p)
	if sender == nil {
		return
	}
	stage := q.stage(p)
	flags := q.bits(p)
	sun := clampInt(p81Attr(p, tfdSunAttr), 0, 3)
	moon := clampInt(p81Attr(p, tfdMoonAttr), 0, 3)
	sender.SendVarbit(tfdBeerGivenVarbit, boolInt(stage >= tfdStageTeumoBasement))
	sender.SendVarbit(tfdDrawUnlockedVarbit, boolInt(
		stage >= tfdStageBackroom && (tfdHeld(p, tfdCanvasItem) || stage >= tfdStageScroll)))
	sender.SendVarbit(tfdSunProgressVarbit, sun)
	sender.SendVarbit(tfdSunItzlaVarbit, boolInt(sun < 3 && q.sunItzla(p) != -1))
	sender.SendVarbit(tfdMoonProgressVarbit, moon)
	sender.SendVarbit(tfdFinalRalosVarbit, boolInt(flags&tfdBitRalos != 0))
	sender.SendVarbit(tfdFinalRanulVarbit, boolInt(flags&tfdBitRanul != 0))
	sender.SendVarbit(tfdFinalTabletVarbit, boolInt(flags&tfdBitTabletOne != 0))
	sender.SendVarbit(tfdFinalDoorVarbit, boolInt(flags&tfdBitDoor != 0))
	sender.SendVarbit(tfdLiftVarbit, boolInt(q.liftActivated(p)))
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (q *theFinalDawn) liftActivated(p *game.Player) bool {
	return p81Attr(p, tfdLiftAttr) == 1
}

func (q *theFinalDawn) activateLift(p *game.Player) {
	q.scenes.Later(p, 1, func() {
		p.PerformAnimation(827, 0)
		if sender := tfdSenderOf(p); sender != nil {
			sender.SendSound(9740, 1, 20)
		}
	})
	q.scenes.Later(p, 2, func() {
		if !p.IsRegistered() || q.liftActivated(p) {
			return
		}
		p.SetAttribute(tfdLiftAttr, 1)
		if sender := tfdSenderOf(p); sender != nil {
			sender.SendVarbit(tfdLiftVarbit, 1)
		}
		game.SendStatementDialogue(p,
			"You touch the platform and it seems to activate. It appears to be a lift to the surface.", false)
	})
}

// ---- owned scenery ----

func (q *theFinalDawn) showOwnedLoc(p *game.Player, key string, id int, loc game.Location, face int) {
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	locs := q.ownedLocs[p]
	if locs == nil {
		locs = map[string]*game.GameObject{}
		q.ownedLocs[p] = locs
	}
	if previous := locs[key]; previous != nil {
		manager.Deregister(previous, true)
	}
	object := game.NewGameObject(id, loc, 10, face, nil).SetOwner(p)
	manager.Register(object, true)
	locs[key] = object
}

func (q *theFinalDawn) clearOwnedLocs(p *game.Player, keys ...string) {
	manager := q.api.GetObjectManager()
	locs := q.ownedLocs[p]
	if len(keys) == 0 {
		for key, object := range locs {
			if manager != nil {
				manager.Deregister(object, true)
			}
			delete(locs, key)
		}
		return
	}
	for _, key := range keys {
		if object := locs[key]; object != nil {
			if manager != nil {
				manager.Deregister(object, true)
			}
			delete(locs, key)
		}
	}
}

func tfdInTeumoBasement(p *game.Player) bool {
	loc := p.Location()
	return loc.Z == 0 && loc.X >= 1460 && loc.X <= 1474 &&
		loc.Y >= 9563 && loc.Y <= 9576
}

func (q *theFinalDawn) ensureTeumoBarrels(p *game.Player) {
	stage := q.stage(p)
	if stage < tfdStageTeumoBasement || stage > tfdStagePuzzle || !tfdInTeumoBasement(p) {
		q.clearOwnedLocs(p, "barrel-56490", "barrel-56491", "barrel-56492",
			"barrel-56493", "barrel-56494", "teumo-fire")
		return
	}
	for _, entry := range tfdBarrelLocs {
		key := "barrel-" + itoa(entry.id)
		if q.ownedLocs[p][key] == nil {
			q.showOwnedLoc(p, key, entry.id,
				game.Location{X: entry.x, Y: entry.y, Z: 0}, entry.face)
		}
	}
	fireID := tfdFireLitObject
	if stage >= tfdStagePuzzle {
		fireID = tfdFireplaceObject
	}
	if current := q.ownedLocs[p]["teumo-fire"]; current == nil || current.ID() != fireID {
		q.showOwnedLoc(p, "teumo-fire", fireID,
			game.Location{X: 1463, Y: 9571, Z: 0}, 3)
	}
}

func tfdInSafehouse(p *game.Player) bool {
	loc := p.Location()
	return loc.Z >= 0 && loc.Z <= 2 && loc.X >= 1643 && loc.X <= 1655 &&
		loc.Y >= 3087 && loc.Y <= 3099
}

func (q *theFinalDawn) ensureSafehouseTopObjects(p *game.Player) {
	stage := q.stage(p)
	if stage < tfdStagePurseOpen || stage > tfdStageJanus || !tfdInSafehouse(p) {
		q.clearOwnedLocs(p, "safe-plant", "safe-pot")
		return
	}
	if q.ownedLocs[p]["safe-plant"] == nil {
		q.showOwnedLoc(p, "safe-plant", tfdPlantObject,
			game.Location{X: 1650, Y: 3095, Z: 2}, 1)
		q.showOwnedLoc(p, "safe-pot", tfdSandPotObject,
			game.Location{X: 1645, Y: 3098, Z: 2}, 0)
	}
}

// ensureSafehouseDoorState opens the owner-only door scene:
// the shared closed door is hidden for this owner and the
// open door placed at the captured west tile.
func (q *theFinalDawn) ensureSafehouseDoorState(p *game.Player) {
	stage := q.stage(p)
	doorOpen := stage >= tfdStageHouseOpen && (stage < tfdStageTrap || stage == tfdStageJanus)
	if !doorOpen || !tfdInSafehouse(p) {
		return
	}
	if current := q.scenes.Get(p); current != nil && current.Name == "safehouse-door" {
		return
	}
	scene := q.scenes.Open(p, "safehouse-door", []SceneBounds{
		{MinX: 1643, MaxX: 1655, MinY: 3087, MaxY: 3099, Z: 0},
		{MinX: 1643, MaxX: 1655, MinY: 3087, MaxY: 3099, Z: 1},
		{MinX: 1643, MaxX: 1655, MinY: 3087, MaxY: 3099, Z: 2},
	}, SceneRules{BeforeEnd: func(owner *game.Player, ending *Scene) {
		q.clearOwnedLocs(owner, "safe-plant", "safe-pot")
	}}, OpenOptions{})
	if sender := tfdSenderOf(p); sender != nil {
		sender.SendObjectRemoval(tfdDoorObject, 1649, 3093, 0, 0, 0)
	}
	q.scenes.LocShape(scene, SceneLoc{
		ID: tfdDoorOpenObject, Tile: SourceTile{X: 1648, Y: 3093, Z: 0},
		Type: 0, Face: 3,
	}, nil)
}

// ---- strange tiles ----

func (q *theFinalDawn) strangeDestination(key string, stage int) ([3]int, bool) {
	for _, pair := range tfdCryptStrangePairs {
		a := itoa(pair[0][0]) + "," + itoa(pair[0][1]) + "," + itoa(pair[0][2])
		b := itoa(pair[1][0]) + "," + itoa(pair[1][1]) + "," + itoa(pair[1][2])
		if key == a || key == b {
			if stage < tfdStageDescend {
				return [3]int{}, false
			}
			if key == a {
				return pair[1], true
			}
			return pair[0], true
		}
	}
	if stage < tfdStageCavern || stage > tfdStageDoors {
		return [3]int{}, false
	}
	dest, ok := tfdStrangeLinks[key]
	return dest, ok
}

func (q *theFinalDawn) handleStrangeTile(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	key := tfdLocKey(p.Location())
	if q.strangeLand[p] == key {
		delete(q.strangeLand, p)
		return
	}
	dest, ok := q.strangeDestination(key, q.stage(p))
	if !ok {
		return
	}
	q.scenes.Later(p, 2, func() {
		if !p.IsRegistered() || tfdLocKey(p.Location()) != key {
			return
		}
		landing := game.Location{X: dest[0], Y: dest[1], Z: dest[2]}
		q.strangeLand[p] = tfdLocKey(landing)
		if queue := p.MovementQueue(); queue != nil {
			queue.Reset(true)
		}
		p81Move(p, landing)
		spotanim := 3344
		if tfdSunStrangeTiles[key] {
			spotanim = 3342
		}
		p.PerformGraphic(spotanim, 0, 0)
		if sender := tfdSenderOf(p); sender != nil {
			sender.SendSound(4425, 1, 0)
		}
	})
}

// ---- trap + interrogation scenes ----

func (q *theFinalDawn) openSafehouseScene(p *game.Player) {
	if current := q.scenes.Get(p); current != nil && current.Name == "safehouse-trap" {
		return
	}
	q.clearOwnedLocs(p, "safe-plant", "safe-pot")
	if q.scenes.Get(p) != nil {
		q.scenes.End(p, false)
	}
	scene := q.scenes.Open(p, "safehouse-trap",
		[]SceneBounds{{MinX: 1643, MaxX: 1652, MinY: 3091, MaxY: 3106, Z: 0}},
		SceneRules{}, OpenOptions{})
	q.scenes.Controls(p, true, true)
	q.scenes.Fade(p, true)
	q.scenes.Later(scene, 2, func() {
		face := SourceTile{X: 1648, Y: 3093, Z: 0}
		q.scenes.Actor(scene, tfdJanusTalkID, SourceTile{X: 1648, Y: 3104, Z: 0}, &face)
		q.scenes.Camera(p, CameraTile{X: 1648, Y: 3104, Height: 500},
			CameraTile{X: 1648, Y: 3103, Height: 499}, DefaultCameraRates)
		q.scenes.Fade(p, false)
	})
}

// selectTrapSteps resolves the stage-22 conversation's sack /
// branch / blackjack checks in order (the dump stores them as
// sibling conditions, which the shared flattener would treat
// as alternatives).
func (q *theFinalDawn) selectTrapSteps(p *game.Player, npcID int) func([]definition.DialogueStep) []definition.DialogueStep {
	return func(steps []definition.DialogueStep) []definition.DialogueStep {
		var out []definition.DialogueStep
		sackReady := q.hasBit(p, tfdBitSackGiven) || tfdHeld(p, tfdEmptySackItem)
		for i := 0; i < len(steps); i++ {
			step := steps[i]
			if step.Type != "condition" {
				out = append(out, step)
				continue
			}
			run := []definition.DialogueStep{step}
			for i+1 < len(steps) && steps[i+1].Type == "condition" {
				i++
				run = append(run, steps[i])
			}
			trapRun := true
			for _, condition := range run {
				if condition.ID != "nT7qU3" && condition.ID != "Sd5Thx" &&
					condition.ID != "Evghag" {
					trapRun = false
				}
			}
			if !trapRun {
				out = append(out, run...)
				continue
			}
			for _, condition := range run {
				answer := q.answerCondition(&plugins.NpcDialogueConditionEvent{
					NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: npcID},
					StepID:             condition.ID,
				})
				if answer != nil && *answer {
					out = append(out, condition.Steps...)
				}
			}
			if !sackReady && tfdHeld(p, tfdBlackjackItem) {
				out = append(out, q.trapRecoverySteps()...)
			}
		}
		return out
	}
}

func (q *theFinalDawn) trapRecoverySteps() []definition.DialogueStep {
	record := q.rt.transcriptRecord(tfdPage)
	if record == nil {
		return nil
	}
	steps := record.Variants["home-invasion-in-janus-safehouse-talking-to-vibia-again"]
	if len(steps) > 0 && steps[0].Type == "line" {
		return steps[:1]
	}
	return nil
}

func tfdInInterrogation(p *game.Player) bool {
	loc := p.Location()
	return loc.Z == 0 && loc.X >= 1644 && loc.X <= 1660 &&
		loc.Y >= 9486 && loc.Y <= 9500
}

func (q *theFinalDawn) openInterrogationScene(p *game.Player, movePlayer bool) *Scene {
	if current := q.scenes.Get(p); current != nil && current.Name == "janus-interrogation" {
		return current
	}
	q.scenes.End(p, false)
	scene := q.scenes.Open(p, "janus-interrogation",
		[]SceneBounds{{MinX: 1644, MaxX: 1660, MinY: 9486, MaxY: 9500, Z: 0}},
		SceneRules{}, OpenOptions{})
	q.scenes.Controls(p, true, true)
	q.scenes.Fade(p, true)
	if movePlayer {
		p81Move(p, tfdInterrogationAt)
	}
	q.scenes.Later(scene, 2, func() {
		for _, cast := range tfdInterrogationCast {
			face := SourceTile{X: cast.faceX, Y: cast.faceY, Z: 0}
			q.scenes.Actor(scene, cast.id, SourceTile{X: cast.x, Y: cast.y, Z: 0}, &face)
		}
		q.scenes.Camera(p, CameraTile{X: 1650, Y: 9485, Height: 590},
			CameraTile{X: 1652, Y: 9492, Height: 130}, DefaultCameraRates)
		q.scenes.Fade(p, false)
	})
	return scene
}

func (q *theFinalDawn) interrogationContinuation() []definition.DialogueStep {
	record := q.rt.transcriptRecord(tfdPage)
	if record == nil {
		return nil
	}
	steps := record.Variants["home-invasion-interrogating-janus"]
	for i, step := range steps {
		if step.ID == "ZWqy3O" {
			return steps[i+1:]
		}
	}
	return nil
}

func (q *theFinalDawn) restoreInterrogationControls(p *game.Player) {
	if q.stage(p) != tfdStageQueenCam {
		return
	}
	if current := q.scenes.Get(p); current == nil || current.Name != "janus-interrogation" {
		return
	}
	q.scenes.Controls(p, false, false)
}

func (q *theFinalDawn) resumeInterrogation(p *game.Player) {
	q.openInterrogationScene(p, false)
	if continuation := q.interrogationContinuation(); len(continuation) > 0 {
		q.rt.startTranscriptSelect(p, tfdJanusUnconscious, tfdPage,
			"home-invasion-interrogating-janus", nil,
			func([]definition.DialogueStep) []definition.DialogueStep {
				return continuation
			})
	}
	q.whenIdle(p, func() { q.restoreInterrogationControls(p) })
}

// ---- Talk-to handlers ----

func (q *theFinalDawn) talkServius(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !tfdServiusIDs[event.NpcID] {
		return false
	}
	p := event.Player
	// Yield only during Twilight's crypt conversation.
	if event.NpcID == 12899 {
		if stage := k132aQuestStage(q.rt, p, "twilights_promise"); stage >= 8 && stage <= 12 {
			return false
		}
	}
	if q.quest.IsComplete(p) {
		q.play(p, event.NpcID, "post-quest-dialogue-talking-to-servius", event.NPC)
		return true
	}
	if !q.questActive(p) {
		// The Heart of Darkness owns Servius for its hand-in;
		// only offer the start once that quest is complete.
		if !k132aQuestComplete(q.rt, p, "the_heart_of_darkness") {
			return false
		}
		q.play(p, event.NpcID, "infiltration-ii-talking-to-servius", event.NPC)
		return true
	}
	stage := q.stage(p)
	switch {
	case stage == tfdStageStarted:
		q.play(p, event.NpcID, "infiltration-ii-talking-to-servius-talking-to-servius-again-before-going-to-meet-with-queen-zyanyi", event.NPC)
	case stage < tfdStageReported:
		q.play(p, event.NpcID, "infiltration-ii-talking-to-servius-talking-to-servius-again-after-meeting-with-queen-zyanyi", event.NPC)
	case stage >= tfdStageReported && stage <= tfdStageJanus:
		q.play(p, event.NpcID, "home-invasion-interrogating-janus-talking-to-servius-before-leaving-for-cam-torum", event.NPC)
	case stage == tfdStageMarket:
		q.play(p, event.NpcID, "dwarven-traitor-talking-to-servius-or-attala", event.NPC)
	case stage == tfdStageTeumoBasement || stage == tfdStagePuzzle:
		q.play(p, event.NpcID, "dwarven-traitor-talking-to-servius-in-the-basement", event.NPC)
	case stage >= tfdStageLever && stage <= tfdStageEavesdrop:
		q.play(p, event.NpcID, "dwarven-traitor-talking-to-servius-or-attala-2", event.NPC)
	case stage == tfdStageTwins || stage == tfdStageAttalaDone:
		q.play(p, event.NpcID, "crypt-assault-talking-to-servius", event.NPC)
		q.setStage(p, tfdStageCrypt)
	case stage == tfdStageCrypt:
		q.play(p, event.NpcID, "crypt-assault-talking-to-servius-talking-to-servius-again", event.NPC)
	default:
		return false
	}
	return true
}

func (q *theFinalDawn) talkQueen(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !tfdQueenIDs[event.NpcID] {
		return false
	}
	p := event.Player
	if q.quest.IsComplete(p) {
		q.play(p, event.NpcID, "post-quest-dialogue-talking-to-queen-zyanyi", event.NPC)
		return true
	}
	stage := q.stage(p)
	switch {
	case stage >= tfdStageStarted && stage < tfdStageReported:
		q.play(p, event.NpcID, "infiltration-ii-talking-to-servius-talking-to-queen-zyanyi-again", event.NPC)
	case stage == tfdStageReported:
		q.play(p, event.NpcID, "home-invasion-talking-to-queen-zyanyi-or-servius", event.NPC)
		q.setStage(p, tfdStageSafehouse)
	case stage >= tfdStageSafehouse && stage < tfdStageQueenCam:
		q.play(p, event.NpcID, "home-invasion-talking-to-queen-zyanyi-or-servius-talking-to-queen-zyanyi-again", event.NPC)
	case stage >= tfdStageQueenCam && stage < tfdStageCamTorum:
		q.play(p, event.NpcID, "home-invasion-interrogating-janus-talking-to-the-queen-again-after-refusing-her-offer-to-travel-to-cam-torum", event.NPC)
	default:
		return false
	}
	return true
}

func (q *theFinalDawn) talkItzla(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !tfdItzlaIDs[event.NpcID] {
		return false
	}
	p := event.Player
	if q.quest.IsComplete(p) {
		q.play(p, event.NpcID, "post-quest-dialogue-talking-to-prince-itzla", event.NPC)
		return true
	}
	stage := q.stage(p)
	switch {
	case stage == tfdStageCavern && tfdInSunRoom(p):
		q.play(p, event.NpcID, "crypt-assault-sun-chamber-talking-to-prince-itzla", event.NPC)
	case stage >= tfdStageEnnius && stage <= tfdStageDescend:
		q.play(p, event.NpcID, "crypt-assault-upon-entering-the-southern-area-of-the-tonali-cavern-after-the-cutscene", event.NPC)
	case stage == tfdStageCavern || stage == tfdStagePuzzlesDone:
		q.play(p, event.NpcID, "crypt-assault-talking-to-prince-itzla-arkan-in-the-area-between-the-sun-and-moon-chambers", event.NPC)
	case stage == tfdStageMetzliDead:
		q.play(p, event.NpcID, "crypt-assault-upon-defeating-metzli-talking-to-itzla-again", event.NPC)
	case stage == tfdStageArchive:
		q.cameraBeat(p, CameraTile{X: 1311, Y: 9563, Height: 540},
			CameraTile{X: 1311, Y: 9576, Height: 539}, 30)
		q.scenes.Later(p, 10, func() {
			q.cameraBeat(p, CameraTile{X: 1318, Y: 9570, Height: 450},
				CameraTile{X: 1302, Y: 9572, Height: 449}, 30)
		})
		q.play(p, event.NpcID, "crypt-assault-entering-the-archive", event.NPC)
	case stage >= tfdStageExploreDone && q.hasBit(p, tfdBitBladePending):
		q.play(p, event.NpcID, "crypt-assault-upon-fully-exploring-the-area-talking-again-if-inventory-was-full", event.NPC)
	case stage == tfdStageExploreDone || stage == tfdStageFinale:
		q.play(p, event.NpcID, "crypt-assault-upon-fully-exploring-the-area", event.NPC)
	default:
		return false
	}
	return true
}

func (q *theFinalDawn) talkAttala(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !tfdAttalaIDs[event.NpcID] {
		return false
	}
	p := event.Player
	if q.quest.IsComplete(p) {
		variant := "post-quest-dialogue-talking-to-attala-initial-post-quest"
		if p81Flag(p, tfdPostTalkAttr) {
			variant = "post-quest-dialogue-talking-to-attala-subsequent-post-quest"
		}
		q.play(p, event.NpcID, variant, event.NPC)
		p81SetFlag(p, tfdPostTalkAttr, true)
		return true
	}
	stage := q.stage(p)
	switch {
	case stage == tfdStageCamTorum || stage == tfdStageMarket:
		q.play(p, event.NpcID, "dwarven-traitor-talking-to-servius-or-attala", event.NPC)
	case stage == tfdStageTeumo:
		q.play(p, event.NpcID, "dwarven-traitor-talking-to-attala-or-galna", event.NPC)
	case stage == tfdStageTeumoBasement:
		q.play(p, event.NpcID, "dwarven-traitor-talking-to-attala-in-the-basement", event.NPC)
	case stage >= tfdStageLever && stage <= tfdStageEavesdrop:
		q.play(p, event.NpcID, "dwarven-traitor-talking-to-servius-or-attala-2", event.NPC)
	default:
		return false
	}
	return true
}

func (q *theFinalDawn) talkGalna(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != tfdGalnaID {
		return false
	}
	p := event.Player
	if q.stage(p) == tfdStageMarket {
		q.play(p, tfdGalnaID, "dwarven-traitor-entering-teumo-s-home", event.NPC)
		q.setStage(p, tfdStageTeumo)
		p81SetFlag(p, tfdTeumoIntroAttr, true)
		if !tfdHeld(p, tfdBeerItem) {
			p81Give(p, tfdBeerItem, 1)
		}
		return true
	}
	if q.stage(p) != tfdStageTeumo {
		return false
	}
	if p81Flag(p, tfdTeumoIntroAttr) {
		q.play(p, tfdGalnaID, "dwarven-traitor-talking-to-attala-or-galna", event.NPC)
		return true
	}
	q.play(p, tfdGalnaID, "dwarven-traitor-entering-teumo-s-home", event.NPC)
	p81SetFlag(p, tfdTeumoIntroAttr, true)
	if !tfdHeld(p, tfdBeerItem) {
		p81Give(p, tfdBeerItem, 1)
	}
	return true
}

func (q *theFinalDawn) talkVibia(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !tfdVibiaIDs[event.NpcID] {
		return false
	}
	p := event.Player
	stage := q.stage(p)
	switch {
	case stage == tfdStageSafehouse:
		q.play(p, event.NpcID, "home-invasion-talking-to-captain-vibia", event.NPC)
		q.setStage(p, tfdStageVibia)
	case stage >= tfdStageVibia && stage < tfdStageHouseOpen:
		q.play(p, event.NpcID, "home-invasion-giving-the-dog-bones-talking-to-captain-vibia-after-giving-the-dog-bones", event.NPC)
	case stage == tfdStageHouseOpen:
		q.play(p, event.NpcID, "home-invasion-in-janus-safehouse", event.NPC)
	case stage >= tfdStageTrap && stage < tfdStageJanus:
		q.openSafehouseScene(p)
		q.rt.startTranscriptSelect(p, event.NpcID, tfdPage,
			"home-invasion-talking-to-captain-vibia-2",
			q.trackedNPC(p, "vibia-house"), q.selectTrapSteps(p, event.NpcID))
	case stage >= tfdStageJanus && stage < tfdStageCamTorum:
		q.play(p, event.NpcID, "home-invasion-interrogating-janus-talking-to-captain-vibia-before-leaving-for-cam-torum", event.NPC)
	default:
		return false
	}
	return true
}

func (q *theFinalDawn) talkEyatlalli(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !tfdEyatlalliIDs[event.NpcID] {
		return false
	}
	p := event.Player
	if q.quest.IsComplete(p) {
		variant := "post-quest-dialogue-talking-to-eyatlalli-initial-post-quest"
		if p81Flag(p, tfdPostTalkAttr) {
			variant = "post-quest-dialogue-talking-to-eyatlalli-subsequent-post-quest"
		}
		q.play(p, event.NpcID, variant, event.NPC)
		p81SetFlag(p, tfdPostTalkAttr, true)
		return true
	}
	stage := q.stage(p)
	switch {
	case stage == tfdStageNeyEntry:
		q.play(p, tfdEyatlalliTalkID, "interlopers-in-neypotzli-upon-entering-neypotzli", event.NPC)
		q.setStage(p, tfdStageEyat)
	case (stage == tfdStageEyat || stage == tfdStageLocate) && !tfdHeld(p, tfdFragmentItem):
		q.play(p, tfdEyatlalliTalkID, "interlopers-in-neypotzli-upon-entering-neypotzli", event.NPC)
	case stage == tfdStageNeypotzli && !tfdHeld(p, tfdFragmentItem):
		q.play(p, tfdEyatlalliTalkID, "interlopers-in-neypotzli-upon-entering-neypotzli", event.NPC)
	case stage == tfdStageNeypotzli:
		q.play(p, tfdEyatlalliTalkID, "interlopers-in-neypotzli-upon-entering-neypotzli-talking-to-eyatlalli-again", event.NPC)
	default:
		return false
	}
	return true
}

func (q *theFinalDawn) talkKatlo(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !tfdKatloIDs[event.NpcID] {
		return false
	}
	stage := q.stage(event.Player)
	if stage < tfdStageCamTorum || stage >= tfdStageReport2 {
		return false
	}
	q.play(event.Player, tfdKatloTalkID,
		"dwarven-traitor-talking-to-highlord-katlo-in-his-chamber", event.NPC)
	return true
}

func (q *theFinalDawn) talkJanus(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != tfdJanusTalkID {
		return false
	}
	if q.stage(event.Player) != tfdStageJanus {
		return false
	}
	q.play(event.Player, event.NpcID,
		"home-invasion-interrogating-janus-talking-to-servius-before-leaving-for-cam-torum", event.NPC)
	return true
}

func (q *theFinalDawn) searchJanus(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != tfdJanusUnconscious {
		return false
	}
	p := event.Player
	if q.stage(p) != tfdStageJanus || !q.hasBit(p, tfdBitJanusCapture) {
		return false
	}
	q.play(p, tfdJanusUnconscious, "home-invasion-interrogating-janus", event.NPC)
	q.setStage(p, tfdStageBasementKey)
	q.whenIdle(p, func() { q.restoreInterrogationControls(p) })
	return true
}

func (q *theFinalDawn) talkFuria(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != tfdFuriaTalkID {
		return false
	}
	if !q.quest.IsComplete(event.Player) {
		return false
	}
	q.play(event.Player, event.NpcID, "post-quest-dialogue-talking-to-furia", event.NPC)
	return true
}

func (q *theFinalDawn) talkEmissary(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !tfdEmissaryIDs[event.NpcID] {
		return false
	}
	p := event.Player
	if q.quest.IsComplete(p) {
		return false
	}
	stage := q.stage(p)
	switch {
	case stage == tfdStageTasked:
		q.play(p, event.NpcID, "infiltration-ii-entering-the-twilight-temple", event.NPC)
	case stage == tfdStageSermon:
		q.play(p, event.NpcID, "infiltration-ii-attempting-to-climb-downstairs", event.NPC)
	case stage >= tfdStageBasement && stage < tfdStageReported:
		q.play(p, event.NpcID, "infiltration-ii-talking-to-an-emissary-ascended-chosen-or-acolyte", event.NPC)
	default:
		return false
	}
	return true
}

func (q *theFinalDawn) petDog(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !tfdDogIDs[event.NpcID] {
		return false
	}
	p := event.Player
	if !q.hasBit(p, tfdBitDogCalmed) {
		q.play(p, event.NpcID,
			"home-invasion-attempting-to-open-the-safe-house-door-or-using-bones-raw-or-cooked-meat-on-the-guard-dog", event.NPC)
		return true
	}
	q.play(p, event.NpcID, "home-invasion-giving-the-dog-bones-petting-the-dog", event.NPC)
	return true
}

// ---- item interactions ----

func (q *theFinalDawn) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if tfdDogIDs[event.NpcID] {
		stage := q.stage(p)
		if stage < tfdStageReported || stage > tfdStageJanus {
			return
		}
		if event.ItemID != tfdBonesItem && event.ItemID != tfdCookedMeatItem &&
			event.ItemID != tfdAlansBonesItem && event.ItemID != tfdRawBeefItem &&
			event.ItemID != tfdRawChickenItem {
			return
		}
		event.Handled = true
		if q.hasBit(p, tfdBitDogCalmed) {
			return
		}
		p81Delete(p, event.ItemID, 1)
		q.setBit(p, tfdBitDogCalmed, true)
		if stage >= tfdStageHome {
			q.setStage(p, tfdStageDog)
		}
		variant := "home-invasion-giving-the-dog-bones"
		if event.ItemID == tfdAlansBonesItem {
			variant = "home-invasion-giving-the-dog-bones-giving-the-dog-alan-s-bones"
		}
		q.play(p, tfdGuardDogID, variant, event.Target)
		return
	}
	if event.NpcID == tfdGalnaID && event.ItemID == tfdBeerItem &&
		q.stage(p) == tfdStageTeumo {
		event.Handled = true
		p81Delete(p, tfdBeerItem, 1)
		q.play(p, tfdGalnaID, "dwarven-traitor-using-beer-on-galna", event.Target)
	}
}

func (q *theFinalDawn) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ObjectID == tfdSandPotObject && event.ItemID == tfdEmptyPurseItem {
		event.Handled = true
		stage := q.stage(p)
		if stage < tfdStagePurseOpen || stage > tfdStageTrap ||
			tfdHeld(p, tfdBlackjackItem) || !tfdHeld(p, tfdEmptyPurseItem) {
			return
		}
		p81Delete(p, tfdEmptyPurseItem, 1)
		p81Give(p, tfdSandyPurseItem, 1)
		if stage == tfdStagePurseOpen {
			q.setStage(p, tfdStagePurseSand)
		}
		p.SendMessage("You fill the coin purse with sand from the plant pot.")
		return
	}
	if event.ObjectID == tfdPlantObject && event.ItemID == tfdKnifeItem {
		event.Handled = true
		if q.stage(p) != tfdStagePurseSand || tfdHeld(p, tfdBranchItem) {
			return
		}
		p81Give(p, tfdBranchItem, 1)
		q.setStage(p, tfdStageTrap)
		p.SendMessage("You cut a dead branch from the plant.")
		return
	}
	if event.ItemID == tfdCanvasItem && tfdPaintings[event.ObjectID] {
		event.Handled = true
		if q.stage(p) != tfdStageBackroom {
			return
		}
		p81Delete(p, tfdCanvasItem, 1)
		q.setStage(p, tfdStageScroll)
		q.play(p, tfdEmissaryTempleID,
			"infiltration-ii-entering-the-backroom-using-the-canvas-piece-on-the-drawing", nil)
		return
	}
	wanted, ok := tfdDrinkByBarrel[event.ObjectID]
	if !ok {
		return
	}
	stage := q.stage(p)
	if stage < tfdStageTeumoBasement || stage > tfdStagePuzzle {
		return
	}
	event.Handled = true
	if wanted != event.ItemID || !tfdHeld(p, event.ItemID) {
		return
	}
	placed := p81Attr(p, tfdBarrelsAttr)
	if placed >= 5 {
		return
	}
	p81Delete(p, event.ItemID, 1)
	p.SendMessage(tfdPlacedDrink[event.ItemID])
	p.SetAttribute(tfdBarrelsAttr, placed+1)
	if placed+1 == 5 {
		q.setStage(p, tfdStagePuzzle)
		q.cameraBeat(p, CameraTile{X: 1469, Y: 9569, Height: 690},
			CameraTile{X: 1463, Y: 9571, Height: 65}, 30)
		p.SendMessage("With the last drink in place, the fireplace extinguishes, revealing a hidden lever.")
	}
}

func (q *theFinalDawn) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if pair[tfdBranchItem] && pair[tfdSandyPurseItem] {
		event.Handled = true
		p81Delete(p, tfdBranchItem, 1)
		p81Delete(p, tfdSandyPurseItem, 1)
		p81Give(p, tfdBlackjackItem, 1)
		p.SendMessage("You bind the sand-filled purse to the end of the springy branch, creating a makeshift blackjack.")
		return
	}
	if pair[tfdKnifeBladeItem] && pair[tfdAncientRootsItem] {
		event.Handled = true
		q.fletchAncientRoots(p)
	}
}

func (q *theFinalDawn) fletchAncientRoots(p *game.Player) bool {
	if !tfdHeld(p, tfdKnifeBladeItem) {
		p.SendMessage("You need a knife blade to fletch the ancient roots.")
		return false
	}
	p81Delete(p, tfdAncientRootsItem, 1)
	p81Give(p, tfdKindlingItem, 4)
	p.SendMessage("You fletch the ancient roots into root kindling.")
	return true
}

// handleItemAction covers the named item ops upstream
// registers per item name; the plain hook filters by id and
// option so no name lookup is needed.
func (q *theFinalDawn) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	option := strings.ToLower(event.Option)
	switch event.ItemID {
	case tfdFragmentItem:
		if option == "locate" || option == "touch" {
			event.Handled = true
			q.locateKeystone(p)
		}
	case tfdAncientRootsItem:
		if option == "fletch" {
			event.Handled = true
			q.fletchAncientRoots(p)
		}
	case tfdPotatoSackItem:
		if option != "empty" {
			return
		}
		stage := q.stage(p)
		if stage < tfdStageHome || stage > tfdStageJanus {
			return // farming's Empty answers outside the quest
		}
		event.Handled = true
		if p81FreeSlots(p) < 3 {
			p.SendMessage("You don't have enough inventory space.")
			return
		}
		p81Delete(p, tfdPotatoSackItem, 1)
		p81Give(p, tfdEmptySackItem, 1)
		p81Give(p, tfdPotatoItem, 3)
		p.SendMessage("You empty the sack of potatoes.")
	case tfdSandyPurseItem, tfdCoinPurseItem:
		if option != "empty" && option != "open" {
			return
		}
		event.Handled = true
		p81Delete(p, event.ItemID, 1)
		p81Give(p, tfdEmptyPurseItem, 1)
		if event.ItemID == tfdCoinPurseItem {
			p.SendMessage("You open the coin purse and find a few coins inside.")
		} else {
			p.SendMessage("You empty the sand from the coin purse.")
		}
		if q.stage(p) == tfdStageUpstairs {
			q.setStage(p, tfdStagePurseOpen)
			q.ensureSafehouseTopObjects(p)
		}
	case tfdScrollItem:
		if option != "" && option != "read" {
			return
		}
		if !tfdHeld(p, tfdScrollItem) {
			return
		}
		event.Handled = true
		if q.stage(p) != tfdStageEnforcer {
			return
		}
		q.setStage(p, tfdStageReported)
		p.SendMessage("You read the emissary scroll.")
	}
}

// ---- object interactions ----

func (q *theFinalDawn) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	stage := q.stage(p)
	objectID := event.ObjectID

	switch {
	case objectID == tfdWindowObject:
		if stage != tfdStageVibia && stage != tfdStageWindow {
			return
		}
		event.Handled = true
		if stage == tfdStageVibia {
			q.setStage(p, tfdStageWindow)
			p.SendMessage("You manage to force open the window cover. Inside the room you see a dog roaming around.")
		} else {
			q.setStage(p, tfdStageHome)
			p81Move(p, tfdSafehouseInside)
		}
	case objectID == tfdDoorObject:
		if stage != tfdStageDog || !q.hasBit(p, tfdBitDogCalmed) {
			return
		}
		event.Handled = true
		q.setStage(p, tfdStageHouseOpen)
		q.ensureSafehouseDoorState(p)
		p81Move(p, tfdSafehouseInside)
		p.SendMessage("You unlock the door and call in Captain Vibia to join you.")
	case objectID == tfdSafeStairsObject && stage == tfdStageHouseOpen:
		q.setStage(p, tfdStageUpstairs)
	case objectID == tfdBedObject:
		event.Handled = true
		if stage < tfdStageBackroom {
			return
		}
		if tfdHeld(p, tfdDrawerKeyItem) {
			p.SendMessage("You have already taken the key.")
			return
		}
		if !tfdGive(p, tfdDrawerKeyItem,
			"You search the bed and find a key under one of the pillows, but you don't have enough room to take it.") {
			return
		}
		p.SendMessage("You search the bed and find a key under one of the pillows.")
		q.setStage(p, tfdStageBackroom)
	case tfdDrawers[objectID]:
		event.Handled = true
		if stage < tfdStageBackroom || !tfdHeld(p, tfdDrawerKeyItem) {
			p.SendMessage("The drawers are locked.")
			return
		}
		if tfdHeld(p, tfdCanvasItem) || stage >= tfdStageScroll {
			p.SendMessage("The drawers are empty.")
			return
		}
		if !tfdGive(p, tfdCanvasItem,
			"You search the drawers and find a piece of canvas, but you don't have enough room to take it.") {
			return
		}
		p.SendMessage("You search the drawers and find a piece of canvas.")
		q.setStage(p, tfdStageBackroom)
		q.syncVarbits(p)
	case objectID == tfdChestObject:
		event.Handled = true
		q.handleTempleChest(p, stage)
	case tfdPaintings[objectID]:
		if stage < tfdStageScroll || stage >= tfdStageEnforcer {
			return
		}
		event.Handled = true
		p81Move(p, tfdHiddenRoomTile)
	case tfdTempleEntry[objectID]:
		if stage != tfdStageBasement {
			return
		}
		event.Handled = true
		q.play(p, tfdEmissaryTempleID, "infiltration-ii-entering-the-backroom", nil)
		p81Move(p, game.Location{X: 1712, Y: 9703, Z: 0})
	case objectID == tfdNeyEntryObject || objectID == tfdStreamboundObj ||
		objectID == tfdEarthboundObj || objectID == tfdAncientPrisonObj:
		// Perilous Moons also claims these and moves the player
		// to Neypotzli; plain hooks all run, so this later move
		// is the one that stands at Final Dawn stages.
		event.Handled = true
		switch {
		case objectID == tfdNeyEntryObject && stage == tfdStageNeyEntry:
			p81Move(p, tfdNeyInteriorTile)
		case objectID == tfdStreamboundObj &&
			(stage == tfdStageNeypotzli || stage == tfdStageLocate):
			q.setStage(p, tfdStageLocate)
			p81Move(p, tfdStreamboundTile)
		case objectID == tfdEarthboundObj && stage == tfdStageLocate &&
			q.neypotzliCheckpoint(p) >= 1:
			p81Move(p, tfdEarthboundTile)
		case objectID == tfdAncientPrisonObj && stage == tfdStageLocate &&
			q.neypotzliCheckpoint(p) >= 2:
			p81Move(p, tfdAncientPrison)
		}
	case objectID == tfdTeumoStairsObj:
		if stage < tfdStageTeumoBasement || stage >= tfdStageNeypotzli {
			return
		}
		event.Handled = true
		p81Move(p, tfdTeumoBasement)
		q.ensureTeumoBarrels(p)
	case tfdShelfObjects[objectID]:
		event.Handled = true
		if stage < tfdStageTeumoBasement || stage > tfdStagePuzzle {
			return
		}
		for _, itemID := range []int{tfdBeerItem, tfdStoutItem,
			tfdSteamforgeItem, tfdMindBombItem, tfdBeerGlassItem} {
			if !tfdHeld(p, itemID) {
				p81Give(p, itemID, 1)
			}
		}
		p.SendMessage("You take a selection of drinks from the cabinet.")
	case tfdBarrelObjects[objectID]:
		event.Handled = true
		p.SendMessage(tfdBarrelInspect[objectID])
	case objectID == tfdFireplaceObject:
		event.Handled = true
		if stage < tfdStageTeumoBasement || stage > tfdStagePuzzle {
			return
		}
		if p81Attr(p, tfdBarrelsAttr) < 5 {
			p.SendMessage("The fireplace is still lit. You need to extinguish it first.")
			return
		}
		q.play(p, tfdAttalaTalkID, "dwarven-traitor-inspecting-the-fireplace", nil)
	case tfdHoleObjects[objectID]:
		event.Handled = true
		if stage < tfdStageLever || stage > tfdStageEavesdrop ||
			!q.hasBit(p, tfdBitLever) || q.hasBit(p, tfdBitHoleSeen) {
			return
		}
		q.play(p, tfdAttalaTalkID, "dwarven-traitor-hidden-entrance", nil)
	case objectID == tfdSunUrnObject:
		event.Handled = true
		if stage < tfdStageCavern {
			return
		}
		if tfdHeld(p, tfdEssenceItem) {
			p.SendMessage("The urn appears to be empty.")
			return
		}
		p81Give(p, tfdEssenceItem, 1)
		p.SendMessage("You find some strange essence inside the urn.")
	case objectID == tfdSunStatueObject:
		event.Handled = true
		if stage < tfdStageCavern {
			return
		}
		progress := p81Attr(p, tfdSunAttr)
		playerAltar, itzlaAltar := q.sunPair(p, progress)
		p.SendMessage("Light reflects off the statue, revealing some words engraved upon it: [Old Ones text]")
		word := func(altar int) string {
			if w, ok := tfdSunWords[altar+1]; ok {
				return w
			}
			return tfdSunAltarNames[altar]
		}
		p.SendMessage("The engraving reads: " + word(playerAltar) + " " + word(itzlaAltar) + ".")
		p.SendMessage("The engraving points to the " + tfdSunAltarNames[playerAltar] +
			" and " + tfdSunAltarNames[itzlaAltar] + " altars.")
		if p81Attr(p, tfdSunItzlaAttr) != itzlaAltar {
			p.SendMessage("Itzla needs to stand at the " + tfdSunAltarNames[itzlaAltar] + " altar.")
		}
		q.play(p, tfdItzlaQuestID, "crypt-assault-sun-chamber-inspecting-the-sun-statue", nil)
	case objectID == tfdSunAltarObject:
		event.Handled = true
		q.imbueSunAltar(p, event.Location)
	case objectID == tfdMoonStatueObject:
		event.Handled = true
		if stage < tfdStageCavern || stage > tfdStageDoors {
			return
		}
		q.openMoonKindling(p)
	case objectID == tfdMoonRootsObject:
		event.Handled = true
		if stage < tfdStageCavern {
			return
		}
		if p81FreeSlots(p) <= 0 {
			p.SendMessage("You need some space in your inventory to do that.")
			return
		}
		p81Give(p, tfdAncientRootsItem, 1)
		p.SendMessage("You pull up some roots.")
	case objectID == tfdMoonToolsObject:
		event.Handled = true
		if stage < tfdStageCavern || tfdHeld(p, tfdKnifeBladeItem) {
			return
		}
		if p81FreeSlots(p) <= 0 {
			p.SendMessage("You search the tools and find an old knife blade, but you don't have enough room to take it.")
			return
		}
		p81Give(p, tfdKnifeBladeItem, 1)
		p.SendMessage("You search the tools and find an old knife blade.")
	case tfdMoonPlatforms[objectID]:
		event.Handled = true
		if stage < tfdStageCavern {
			return
		}
		q.play(p, tfdItzlaQuestID, "crypt-assault-moon-chamber-moving-prince-itzla", nil)
	case objectID == tfdSkeletonObject:
		event.Handled = true
		if stage != tfdStageExplore {
			return
		}
		if !tfdGive(p, tfdStoneTabletItem,
			"You search the skeleton and find a tablet, but you don't have enough room to take it.") {
			return
		}
		p.SendMessage("You search the skeleton and find a tablet.")
		q.setBit(p, tfdBitTabletOne, true)
		q.setBit(p, tfdBitTabletTwo, true)
		q.syncVarbits(p)
		tfdCameraShake(p, 0, 4)
		tfdCameraShake(p, 1, 4)
		tfdCameraShake(p, 2, 2)
		q.scenes.Later(p, 2, func() {
			if sender := tfdSenderOf(p); sender != nil {
				sender.SendCameraReset()
			}
		})
		q.checkRuinsExplored(p)
	case tfdRuinsDoors[objectID]:
		event.Handled = true
		if stage != tfdStageExplore {
			return
		}
		q.setBit(p, tfdBitDoor, true)
		q.syncVarbits(p)
		p.SendMessage("You go to return to the chamber where you found Metzli, but hear a horrifying screeching sound coming from within. You decide it's probably best to remain here.")
		q.checkRuinsExplored(p)
	case objectID == tfdRalosObject:
		event.Handled = true
		if stage != tfdStageExplore {
			return
		}
		p.SendMessage("The statue appears to be some sort of memorial. It has a single word engraved upon it: 'Ralos'")
		q.setBit(p, tfdBitRalos, true)
		q.syncVarbits(p)
		q.checkRuinsExplored(p)
	case tfdRanulObjects[objectID]:
		event.Handled = true
		if stage != tfdStageExplore {
			return
		}
		p.SendMessage("The statue appears to be some sort of memorial. It has a single word engraved upon it: 'Ranul'")
		q.setBit(p, tfdBitRanul, true)
		q.syncVarbits(p)
		q.checkRuinsExplored(p)
	case objectID == tfdLiftObject && !q.liftActivated(p):
		event.Handled = true
		if stage >= tfdStageDescend {
			q.activateLift(p)
		}
	case objectID == tfdCryptExitObject && stage >= tfdStageCrypt && stage < tfdStageDescend:
		event.Handled = true
	case objectID == tfdCryptEntryObject:
		if stage >= tfdStageDescend {
			return
		}
		event.Handled = true
		if stage == tfdStageCrypt {
			q.cameraBeat(p, CameraTile{X: 1307, Y: 9358, Height: 470},
				CameraTile{X: 1313, Y: 9354, Height: 469}, 90)
			q.fadePulse(p)
			p81Move(p, game.Location{X: 1331, Y: 9353, Z: 2})
			q.openCryptScene(p)
			q.play(p, tfdQueenTalkID, "crypt-assault-entering-the-temple", nil)
			p.SetAttribute(tfdWaveAttr, 1)
			q.setStage(p, tfdStageWaves)
			q.spawnCultistWave(p)
			return
		}
		if stage == tfdStageWaves {
			q.openCryptScene(p)
			q.spawnCultistWave(p)
		}
	case objectID == tfdSymbolObject:
		q.handleGlowingSymbol(event)
	}
}

// handleTempleChest: upstream opens the four-pin lockpicking
// interface; Go has no lockpicking seam, so the chest
// unlocks on click (documented fail-open deviation).
func (q *theFinalDawn) handleTempleChest(p *game.Player, stage int) {
	if stage == tfdStageEnforcer && !tfdHeld(p, tfdScrollItem) {
		if tfdGive(p, tfdScrollItem, "You have no room for the emissary scroll.") {
			p.SendMessage("You recover the emissary scroll from the floor.")
		}
		return
	}
	if stage >= tfdStageFight || tfdHeld(p, tfdScrollItem) {
		q.play(p, tfdEnforcerID,
			"infiltration-ii-entering-the-backroom-searching-the-chest-again", nil)
		return
	}
	if stage != tfdStageScroll {
		return
	}
	if !p81Flag(p, tfdChestSolved) {
		p81SetFlag(p, tfdChestSolved, true)
		if sender := tfdSenderOf(p); sender != nil {
			sender.SendVarbit(tfdChestVarbit, 1)
		}
		p.SendMessage("You picklock the chest and find a scroll inside.")
		q.stopPatrol(p)
		q.syncTracked(p, "temple-patrol", 0, nil)
	}
	q.searchTempleChest(p)
}

func (q *theFinalDawn) searchTempleChest(p *game.Player) {
	q.cameraBeat(p, CameraTile{X: 1719, Y: 9710, Height: 530},
		CameraTile{X: 1712, Y: 9707, Height: 529}, 30)
	q.play(p, tfdEnforcerID,
		"infiltration-ii-entering-the-backroom-searching-the-chest", nil)
}

func (q *theFinalDawn) handleGlowingSymbol(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if event.Location.X != 1375 || event.Location.Y != 9537 {
		return
	}
	event.Handled = true
	switch q.stage(p) {
	case tfdStageSymbol:
		q.play(p, tfdEnniusBossID, "interlopers-in-neypotzli-confronting-the-twins", nil)
	case tfdStageTwinsFight:
		q.fadedStep(p, func() { q.enterTwinsArena(p) }, 2)
	}
}

// claimDoorToggle: the crypt final doors open once both
// chambers are done; temple entry doors replay the backroom
// transcript at stage 5.
func (q *theFinalDawn) claimDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	if tfdTempleEntry[event.ObjectID] {
		if q.stage(p) == tfdStageBasement {
			q.play(p, tfdEmissaryTempleID, "infiltration-ii-entering-the-backroom", nil)
		}
		return
	}
	if !tfdCryptDoors[event.ObjectID] {
		return
	}
	if p81Attr(p, tfdSunAttr) < 3 || p81Attr(p, tfdMoonAttr) < 3 {
		return
	}
	event.Handled = true
	q.play(p, tfdItzlaQuestID, "crypt-assault-opening-the-final-doors", nil)
}

// handlePerilousTransport claims the captured Dawn realm
// landings if Perilous Moons ever emits its transport event
// (Go's port does not yet; the object handler covers it).
func (q *theFinalDawn) handlePerilousTransport(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil {
		return
	}
	objectID, _ := request["objectId"].(int)
	source, _ := request["source"].(game.Location)
	stage := q.stage(p)
	switch {
	case objectID == tfdStreamboundObj && stage == tfdStageNeypotzli &&
		source == (game.Location{X: 1458, Y: 9650, Z: 1}):
		q.setStage(p, tfdStageLocate)
	case objectID == tfdEarthboundObj && stage == tfdStageLocate &&
		q.neypotzliCheckpoint(p) >= 1 &&
		source == (game.Location{X: 1521, Y: 9720, Z: 0}):
		request["destination"] = tfdEarthboundTile
	case objectID == tfdAncientPrisonObj && stage == tfdStageLocate &&
		q.neypotzliCheckpoint(p) >= 2 &&
		source == (game.Location{X: 1373, Y: 9664, Z: 0}):
		request["destination"] = tfdAncientPrison
	}
}

// ladders:climb claims: safehouse stairs advance (the climb
// itself still happens), temple stairs are the passphrase.
func (q *theFinalDawn) handleClimb(payload any) {
	event, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	if event.ObjectID == tfdSafeStairsObject &&
		q.stage(p) == tfdStageHouseOpen && event.Object != nil &&
		event.Object.Location() == (game.Location{X: 1647, Y: 3091, Z: 0}) {
		// Let the real climb happen; only advance the leg.
		q.setStage(p, tfdStageUpstairs)
		return
	}
	if event.ObjectID == tfdTempleStairsObj && q.stage(p) == tfdStageSermon {
		event.Handled = true
		delete(q.phraseWords, p)
		q.play(p, tfdEmissaryTempleID, "infiltration-ii-attempting-to-climb-downstairs", nil)
	}
}

func (q *theFinalDawn) checkRuinsExplored(p *game.Player) {
	if q.bits(p)&tfdExploreBits == tfdExploreBits && q.stage(p) == tfdStageExplore {
		q.finishExploration(p)
	}
}

func (q *theFinalDawn) finishExploration(p *game.Player) {
	if q.stage(p) != tfdStageExplore {
		return
	}
	q.setStage(p, tfdStageExploreDone)
	q.scenes.Camera(p, CameraTile{X: 1318, Y: 9524, Height: 455},
		CameraTile{X: 1302, Y: 9526, Height: 454}, DefaultCameraRates)
	q.play(p, tfdItzlaQuestID, "crypt-assault-upon-fully-exploring-the-area", nil)
}

// ---- sun puzzle ----

func (q *theFinalDawn) sunOrder(p *game.Player) int {
	stored := p81Attr(p, tfdSunOrderAttr)
	order := 1
	if stored == 2 {
		order = 2
	}
	if stored != order {
		p.SetAttribute(tfdSunOrderAttr, order)
		if sender := tfdSenderOf(p); sender != nil {
			sender.SendVarbit(tfdSunOrderVarbit, order)
		}
	}
	return order
}

// sunPair returns [player altar, Itzla altar] for a step.
func (q *theFinalDawn) sunPair(p *game.Player, step int) (int, int) {
	steps := tfdSunOrderSteps[q.sunOrder(p)]
	if step < 0 || step >= len(steps) {
		step = 0
	}
	pair := steps[step]
	return pair[1], pair[0]
}

func tfdSunAltarIndex(loc game.Location) int {
	best, distance := -1, 5
	for i, tile := range tfdSunAltarTiles {
		d := absInt(loc.X-tile[0]) + absInt(loc.Y-tile[1])
		if d < distance {
			distance, best = d, i
		}
	}
	return best
}

func tfdInSunRoom(p *game.Player) bool {
	loc := p.Location()
	return loc.Z == 1 && loc.X >= 1318 && loc.X <= 1345 &&
		loc.Y >= 9433 && loc.Y <= 9458
}

// sunItzla is Itzla's chosen altar index, -1 when unset.
func (q *theFinalDawn) sunItzla(p *game.Player) int {
	if p.GetAttribute(tfdSunItzlaAttr) == nil {
		return -1
	}
	return p81Attr(p, tfdSunItzlaAttr)
}

func (q *theFinalDawn) sunItzlaStandTile(p *game.Player) [2]int {
	index := q.sunItzla(p)
	if index >= 0 && index < 8 {
		if stand, ok := tfdSunStandTiles[index]; ok {
			return stand
		}
		return tfdSunAltarTiles[index]
	}
	return [2]int{tfdSunItzlaTile.X, tfdSunItzlaTile.Y}
}

func (q *theFinalDawn) moveSunItzla(p *game.Player, index int) {
	itzla := q.trackedNPC(p, "itzla-sun")
	if itzla == nil {
		return
	}
	stand := q.sunItzlaStandTile(p)
	_ = index
	p81MoveNPC(itzla, game.Location{X: stand[0], Y: stand[1], Z: 1})
}

func (q *theFinalDawn) imbueSunAltar(p *game.Player, loc game.Location) {
	if q.stage(p) < tfdStageCavern {
		return
	}
	progress := p81Attr(p, tfdSunAttr)
	if progress >= 3 {
		p.SendMessage("The altar has already been imbued.")
		return
	}
	if !tfdHeld(p, tfdEssenceItem) {
		p.SendMessage("You have nothing to imbue the altar with.")
		return
	}
	playerAltar, itzlaAltar := q.sunPair(p, progress)
	if tfdSunAltarIndex(loc) != playerAltar || q.sunItzla(p) != itzlaAltar {
		p.SendMessage("You imbue the altar, but it doesn't seem to work.")
		return
	}
	p81Delete(p, tfdEssenceItem, 1)
	next := progress + 1
	p.SetAttribute(tfdSunAttr, next)
	if next >= 3 {
		q.syncVarbits(p)
		p.SendMessage("You imbue the altar and the central statue lights up with energy.")
		if p81Attr(p, tfdMoonAttr) >= 3 {
			q.setStage(p, tfdStagePuzzlesDone)
		}
		return
	}
	p.SetAttribute(tfdSunItzlaAttr, -1)
	q.syncVarbits(p)
	p.SendMessage("You imbue the altar, and hear a grinding sound coming from the central statue.")
	if progress == 0 {
		p.SendMessage("That seemed to do the trick! Keep it up.")
	}
}

// ---- moon puzzle ----

func (q *theFinalDawn) moonNeed(p *game.Player, progress int) int {
	if sender := tfdSenderOf(p); sender != nil {
		sender.SendVarbit(tfdMoonOrderVarbit, 2)
	}
	if progress >= 0 && progress < len(tfdMoonNeeds) {
		return tfdMoonNeeds[progress]
	}
	return tfdMoonNeeds[0]
}

func (q *theFinalDawn) cancelMoonPrompt(p *game.Player) {
	if action := q.moonPrompt[p]; action != nil &&
		p.GetEnteredAmountAction() == action {
		p.SetEnteredAmountAction(nil)
	}
	delete(q.moonPrompt, p)
}

func (q *theFinalDawn) openMoonKindling(p *game.Player) {
	q.cancelMoonPrompt(p)
	progress := p81Attr(p, tfdMoonAttr)
	held := p81Count(p, tfdKindlingItem)
	if progress >= 3 || held <= 0 {
		p.SendMessage("There looks to be a small amount of burnt kindling around the statue.")
		return
	}
	q.moonNeed(p, progress)
	if progress == 0 {
		p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewStatementDialogue(0,
				"There looks to be a small amount of burnt kindling around the statue.")).
			Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
				q.startMoonPrompt(p, held)
			}))))
		return
	}
	q.startMoonPrompt(p, held)
}

func (q *theFinalDawn) startMoonPrompt(p *game.Player, held int) {
	p.GetDialogueManager().Reset()
	var action *game.EnteredAmountAction
	action = &game.EnteredAmountAction{Execute: func(amount int) {
		q.handleMoonAmount(p, action, amount)
	}}
	q.moonPrompt[p] = action
	p.SetEnteredAmountAction(action)
	if sender := tfdSenderOf(p); sender != nil {
		sender.SendClientScript(108, game.ClientScriptString(
			"How much kindling do you want to place on the statue? (1 - "+itoa(held)+")"))
	}
}

func (q *theFinalDawn) handleMoonAmount(p *game.Player, action *game.EnteredAmountAction, amount int) {
	if q.moonPrompt[p] != action || p.GetEnteredAmountAction() != action {
		return
	}
	q.cancelMoonPrompt(p)
	stage := q.stage(p)
	if stage < tfdStageCavern || stage > tfdStageDoors {
		return
	}
	progress := p81Attr(p, tfdMoonAttr)
	if progress >= 3 || amount <= 0 {
		return
	}
	if p81Count(p, tfdKindlingItem) < amount {
		p.SendMessage("You do not have that much kindling.")
		return
	}
	need := q.moonNeed(p, progress)
	p81Delete(p, tfdKindlingItem, amount)
	if amount != need {
		p.SendMessage("<col=ff3045>The statue rejects the kindling and incinerates it.")
		return
	}
	next := progress + 1
	p.SetAttribute(tfdMoonAttr, next)
	q.syncVarbits(p)
	if next >= 3 {
		p.SendMessage("<col=a53fff>The statue lights up with energy as it accepts your offering of kindling.")
		if p81Attr(p, tfdSunAttr) >= 3 {
			q.setStage(p, tfdStagePuzzlesDone)
			p.SendMessage("<col=229628>The ruins shake as you activate the final statue.")
		}
		return
	}
	p.SendMessage("<col=a53fff>The statue seems to glow as it accepts your offering of kindling.")
	if progress == 0 {
		p.SendMessage("Whatever you're doing seems to be working. Keep at it!")
	}
}

// ---- keystone fragment ----

func (q *theFinalDawn) neypotzliCheckpoint(p *game.Player) int {
	stage := q.stage(p)
	if stage != tfdStageLocate && stage != tfdStageSymbol {
		return 0
	}
	value := p81Attr(p, tfdCheckpointAttr)
	if legacy := p81Attr(p, tfdFragmentAttr); legacy > value {
		value = legacy
	}
	if sender := tfdSenderOf(p); sender != nil {
		if saved := sender.GetVarbit(tfdCheckpointVarbit); saved > value {
			value = saved
		}
	}
	return clampInt(value, 0, 2)
}

func (q *theFinalDawn) setCheckpoint(p *game.Player, value int) {
	checkpoint := clampInt(value, 0, 2)
	p.SetAttribute(tfdCheckpointAttr, checkpoint)
	if sender := tfdSenderOf(p); sender != nil {
		sender.SendVarbit(tfdCheckpointVarbit, checkpoint)
	}
}

func (q *theFinalDawn) locateKeystone(p *game.Player) {
	if q.stage(p) != tfdStageLocate || !tfdHeld(p, tfdFragmentItem) {
		return
	}
	loc := p.Location()
	at := func(x, y int) bool { return loc.X == x && loc.Y == y && loc.Z == 0 }
	switch checkpoint := q.neypotzliCheckpoint(p); {
	case checkpoint == 0 && at(1511, 9702):
		q.setCheckpoint(p, 1)
		p.SendMessage("The fragment shakes and rises out of your hand, it then falls back into your palm, now pointing north east.")
		q.play(p, tfdEyatlalliTalkID, "interlopers-in-neypotzli-the-first-fragment-checkpoint", nil)
	case checkpoint == 1 && at(1375, 9684):
		q.setCheckpoint(p, 2)
		p.SendMessage("The fragment shakes and rises out of your hand, it then falls back into your palm, now pointing south.")
		q.play(p, tfdEyatlalliTalkID, "interlopers-in-neypotzli-the-second-fragment-checkpoint", nil)
	case checkpoint == 2 && at(1373, 9539):
		p.SendMessage("The fragment crumbles in your hand and the dust blows towards a nearby wall, causing a symbol to appear.")
		for axis := 0; axis < 3; axis++ {
			tfdCameraShake(p, axis, 5)
		}
		q.scenes.Later(p, 2, func() {
			if sender := tfdSenderOf(p); sender != nil {
				sender.SendCameraReset()
			}
		})
		p81Delete(p, tfdFragmentItem, 1)
		q.setStage(p, tfdStageSymbol)
	default:
		p.SendMessage("The fragment doesn't react here.")
	}
}

// ---- combat progression ----

func (q *theFinalDawn) openCryptScene(p *game.Player) {
	if q.scenes.Get(p) != nil {
		return
	}
	scene := q.scenes.Open(p, "crypt-assault",
		[]SceneBounds{{MinX: 1300, MaxX: 1343, MinY: 9340, MaxY: 9385, Z: 2}},
		SceneRules{}, OpenOptions{})
	for _, loc := range tfdCryptSceneLocs {
		q.scenes.Loc(scene, SceneLoc{
			ID: loc.id, Tile: SourceTile{X: loc.x, Y: loc.y, Z: 2}, Face: loc.face,
		}, nil)
	}
}

func (q *theFinalDawn) cultistsAlive(p *game.Player) bool {
	for _, npc := range q.cultists[p] {
		if npc != nil && npc.IsRegistered() && npc.CurrentHitpoints() > 0 {
			return true
		}
	}
	return false
}

func (q *theFinalDawn) spawnCultistWave(p *game.Player) {
	if q.cultistsAlive(p) {
		return
	}
	wave := clampInt(p81Attr(p, tfdWaveAttr), 1, 6)
	if p81Attr(p, tfdWaveAttr) == 0 {
		wave = 1
	}
	composition := tfdWaveComposition[wave-1]
	tile := p.Location()
	var spawned []*game.NPC
	for i := 0; i < composition[0]; i++ {
		loc := game.Location{X: tile.X + 1 + i%2, Y: tile.Y + i/2, Z: tile.Z}
		if npc := p81SpawnOwner(q.api, tfdCultistMeleeID, loc, p); npc != nil {
			spawned = append(spawned, npc)
		}
	}
	for i := 0; i < composition[1]; i++ {
		loc := game.Location{X: tile.X - 1 - i%2, Y: tile.Y + i/2, Z: tile.Z}
		if npc := p81SpawnOwner(q.api, tfdCultistRangedID, loc, p); npc != nil {
			spawned = append(spawned, npc)
		}
	}
	q.cultists[p] = spawned
}

func (q *theFinalDawn) spawnTwins(p *game.Player) {
	q.syncTracked(p, "chimalli", tfdChimalliID,
		tfdTilePtr(tfdTwinsArenaTile.X-1, tfdTwinsArenaTile.Y, 0))
	q.syncTracked(p, "lucius", tfdLuciusID,
		tfdTilePtr(tfdTwinsArenaTile.X+1, tfdTwinsArenaTile.Y, 0))
}

func (q *theFinalDawn) enterTwinsArena(p *game.Player) {
	if sender := tfdSenderOf(p); sender != nil {
		sender.SendCameraReset()
	}
	p81Move(p, tfdTwinsLanding)
	q.spawnTwins(p)
	q.scenes.Controls(p, false, false)
}

func (q *theFinalDawn) spawnEnforcer(p *game.Player) {
	if q.trackedNPC(p, "enforcer") != nil {
		return
	}
	q.syncTracked(p, "enforcer", tfdEnforcerID, &tfdEnforcerTile)
}

func (q *theFinalDawn) spawnEnnius(p *game.Player) {
	if q.trackedNPC(p, "ennius-boss") != nil {
		return
	}
	q.cameraBeat(p, CameraTile{X: 1327, Y: 9349, Height: 420},
		CameraTile{X: 1336, Y: 9359, Height: 419}, 80)
	tile := p.Location()
	q.syncTracked(p, "ennius-boss", tfdEnniusBossID,
		tfdTilePtr(tile.X, tile.Y+2, tile.Z))
	q.setStage(p, tfdStageEnnius)
}

func (q *theFinalDawn) spawnMetzli(p *game.Player) {
	if q.trackedNPC(p, "metzli-boss") != nil {
		return
	}
	q.syncTracked(p, "metzli-boss", tfdMetzliBossID,
		tfdTilePtr(tfdMetzliChamber.X+1, tfdMetzliChamber.Y+3, tfdMetzliChamber.Z))
}

func (q *theFinalDawn) twinsAlive(p *game.Player) bool {
	for _, key := range []string{"chimalli", "lucius"} {
		if npc := q.trackedNPC(p, key); npc != nil &&
			npc.IsRegistered() && npc.CurrentHitpoints() > 0 {
			return true
		}
	}
	return false
}

func (q *theFinalDawn) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	p := event.Killer
	if p == nil {
		p = event.NPC.Owner()
	}
	if p == nil {
		return
	}
	stage := q.stage(p)
	switch event.NPC.ID {
	case tfdEnforcerID:
		if stage != tfdStageFight {
			return
		}
		q.syncTracked(p, "enforcer", 0, nil)
		q.setStage(p, tfdStageEnforcer)
		tfdGive(p, tfdScrollItem, "You pick up the emissary scroll.")
		p.SendMessage("You pick up the emissary scroll.")
		p81Move(p, tfdCorridorTile)
	case tfdCultistMeleeID, tfdCultistRangedID:
		if stage != tfdStageWaves || q.cultistsAlive(p) {
			return
		}
		wave := p81Attr(p, tfdWaveAttr)
		if wave == 0 {
			wave = 1
		}
		if wave < 6 {
			p.SetAttribute(tfdWaveAttr, wave+1)
			q.spawnCultistWave(p)
			p.SendMessage("Another wave of cultists charges in!")
			return
		}
		q.setStage(p, tfdStageWavesEnd)
		q.play(p, tfdQueenTalkID, "crypt-assault-upon-clearing-the-waves-of-cultists", nil)
	case tfdEnniusBossID:
		if stage != tfdStageEnnius {
			return
		}
		q.syncTracked(p, "ennius-boss", 0, nil)
		q.setStage(p, tfdStageEnniusDead)
		q.play(p, tfdQueenTalkID, "crypt-assault-upon-killing-ennius", nil)
	case tfdMetzliBossID:
		if stage != tfdStageMetzli {
			return
		}
		q.syncTracked(p, "metzli-boss", 0, nil)
		q.setStage(p, tfdStageMetzliDead)
		q.play(p, tfdItzlaQuestID, "crypt-assault-upon-defeating-metzli", nil)
	case tfdChimalliID, tfdLuciusID:
		if stage != tfdStageTwinsFight || q.twinsAlive(p) {
			return
		}
		q.play(p, tfdAttalaTalkID,
			"interlopers-in-neypotzli-upon-defeating-lucius-and-chimalli", nil)
	}
}

// ---- transcript events ----

func (q *theFinalDawn) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if q.stage(p) == tfdStageTrap && tfdVibiaIDs[event.NPCID] &&
		event.Step.Speaker == "Guard Dog" {
		if current := q.scenes.Get(p); current != nil &&
			current.Name == "safehouse-trap" {
			if dog := q.trackedNPC(p, "guard-dog"); dog != nil {
				event.Actors = []game.DialogueActor{dog}
			}
		}
	}
	if !tfdItzlaIDs[event.NPCID] {
		return
	}
	line := strings.ToLower(event.Text)
	if strings.Contains(line, "let's get after her") && q.stage(p) == tfdStageMetzliDead {
		q.setStage(p, tfdStageArchive)
	}
	if strings.Contains(line, "i want to take a look around first") &&
		q.stage(p) == tfdStageArchive {
		q.setStage(p, tfdStageExplore)
	}
}

func (q *theFinalDawn) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != tfdStartHook {
		return
	}
	p := event.Player
	if q.stage(p) != 0 {
		return
	}
	if !q.meetsRequirements(p) {
		p.SendMessage("You do not meet all of the requirements to start The Final Dawn.")
		return
	}
	q.setStage(p, tfdStageStarted)
	p.SendMessage("You've started a new quest: <col=081190>The Final Dawn</col>")
}

func (q *theFinalDawn) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, option := event.Player, event.NPCID, event.Option
	if tfdEmissaryIDs[npcID] {
		if tfdPhraseWords[option] {
			words := append(append([]string{}, q.phraseWords[p]...), option)
			if len(words) > 2 {
				words = words[len(words)-2:]
			}
			q.phraseWords[p] = words
			if q.correctPassphrase(p) {
				q.setStage(p, tfdStageBasement)
				p81Move(p, tfdBasementEntry)
			}
		}
		if option == "Enter the passage." {
			p81Move(p, tfdHiddenRoomTile)
		}
		return
	}
	if direction, ok := tfdDirectionIndex[option]; ok &&
		tfdSunItzlaIDs[npcID] && q.stage(p) == tfdStageCavern && tfdInSunRoom(p) {
		p.SetAttribute(tfdSunItzlaAttr, direction)
		q.moveSunItzla(p, direction)
		q.syncVarbits(p)
	}
	if tfdVibiaIDs[npcID] && option == "I'll get searching." {
		if q.stage(p) == tfdStageHouseOpen {
			q.ensureSafehouseLoot(p)
		}
		return
	}
	if tfdItzlaIDs[npcID] && q.quest.IsComplete(p) && option == "Yes." {
		if tfdHeld(p, tfdArkanBladeItem) {
			return
		}
		if p81Count(p, tfdCoinsItem) < tfdBladePrice {
			return
		}
		if p81FreeSlots(p) < 1 && p81Count(p, tfdCoinsItem) > tfdBladePrice {
			p.SendMessage("You don't have enough inventory space.")
			event.End = true
			return
		}
		p81Delete(p, tfdCoinsItem, tfdBladePrice)
		p81Give(p, tfdArkanBladeItem, 1)
		p.SendMessage("You give Itzla 250,000 coins and he gives you the Arkan Blade in return.")
	}
}

func (q *theFinalDawn) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p, npcID, stepID := event.Player, event.NpcID, event.StepID
	if tfdServiusIDs[npcID] && q.stage(p) == 0 {
		switch stepID {
		case "8Zj1PE":
			return p81Answer(!q.meetsRequirements(p))
		case "K8OGHQ":
			return p81Answer(q.meetsRequirements(p))
		}
	}
	if tfdEmissaryIDs[npcID] {
		switch stepID {
		case "wxJxRs":
			return p81Answer(!tfdWearingRobes(p))
		case "wULtBo":
			return p81Answer(tfdWearingRobes(p))
		case "IeESHx":
			return p81Answer(!q.correctPassphrase(p))
		case "frNcbs":
			return p81Answer(q.correctPassphrase(p))
		}
	}
	if tfdAttalaIDs[npcID] {
		switch stepID {
		case "QMfGQr", "LrZDqN":
			return p81Answer(!q.hasBit(p, tfdBitLever))
		case "y941EW":
			return p81Answer(q.hasBit(p, tfdBitLever))
		}
	}
	if npcID == tfdServiusBasementID {
		switch stepID {
		case "07bk2p":
			return p81Answer(!q.hasBit(p, tfdBitLever))
		case "_kun3N":
			return p81Answer(q.hasBit(p, tfdBitLever))
		}
	}
	if tfdVibiaIDs[npcID] {
		switch stepID {
		case "5hwIng":
			return p81Answer(p81FreeSlots(p) <= 0)
		case "GZ5Gg7":
			return p81Answer(p81FreeSlots(p) > 0)
		case "9nEa5R":
			return p81Answer(q.hasBit(p, tfdBitSackGiven))
		case "CBvjdi":
			return p81Answer(!q.hasBit(p, tfdBitSackGiven))
		case "nT7qU3":
			return p81Answer(!q.hasBit(p, tfdBitSackGiven) && tfdHeld(p, tfdEmptySackItem))
		case "Sd5Thx":
			return p81Answer(tfdHeld(p, tfdBranchItem) && !tfdHeld(p, tfdBlackjackItem))
		case "Evghag":
			return p81Answer(tfdHeld(p, tfdBlackjackItem) &&
				(q.hasBit(p, tfdBitSackGiven) || tfdHeld(p, tfdEmptySackItem)))
		}
	}
	if tfdItzlaIDs[npcID] {
		sun := p81Attr(p, tfdSunAttr)
		moon := p81Attr(p, tfdMoonAttr)
		switch stepID {
		case "52ox-c":
			return p81Answer(sun == 0)
		case "QX5yBI":
			return p81Answer(sun > 0)
		case "SHgONb":
			return p81Answer(!tfdHeld(p, tfdEssenceItem))
		case "7s3Ci4":
			return p81Answer(tfdHeld(p, tfdEssenceItem))
		case "fdj1r5", "C-MNGR":
			return p81Answer(true)
		case "aBwKM-":
			return p81Answer(sun == 1)
		case "6LdoIs":
			return p81Answer(sun >= 3)
		case "XtiIjZ", "FVFktT", "gx8OJj":
			return p81Answer(false)
		case "PZsbxy":
			return p81Answer(sun >= 3 && moon < 3)
		case "2UJ3XG":
			return p81Answer(sun >= 3 && moon >= 3)
		case "B8vwDI":
			return p81Answer(p81FreeSlots(p) <= 0)
		case "TIcAVX":
			return p81Answer(p81FreeSlots(p) > 0)
		case "W691bV":
			return p81Answer(!tfdHeld(p, tfdArkanBladeItem))
		case "eUjzBe":
			return p81Answer(p81Count(p, tfdCoinsItem) < tfdBladePrice)
		case "bH7R4B":
			return p81Answer(p81Count(p, tfdCoinsItem) >= tfdBladePrice)
		}
	}
	if tfdQueenIDs[npcID] {
		switch stepID {
		case "VHoYmf":
			return p81Answer(!k132aQuestComplete(q.rt, p, "a_kingdom_divided"))
		case "pNnvX8":
			return p81Answer(k132aQuestComplete(q.rt, p, "a_kingdom_divided"))
		}
	}
	return nil
}

// handleConditionChosen runs the side effects of a chosen
// condition branch.
func (q *theFinalDawn) handleConditionChosen(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if tfdEmissaryIDs[event.NPCID] && event.StepID == "frNcbs" {
		q.setStage(event.Player, tfdStageBasement)
		p81Move(event.Player, tfdCorridorTile)
	}
}

func (q *theFinalDawn) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID := event.Player, event.NPCID
	switch event.StepID {
	case "8udrXG": // meeting opens
		if !tfdServiusIDs[npcID] {
			return
		}
		q.cameraBeat(p, CameraTile{X: 1681, Y: 3161, Height: 560},
			CameraTile{X: 1670, Y: 3157, Height: 559}, 60)
	case "EPLBr8": // meeting ends
		if !tfdServiusIDs[npcID] {
			return
		}
		q.setStage(p, tfdStageTasked)
		p81Move(p, tfdPalaceTile)
	case "QNa_aF": // sermon opens
		if !tfdEmissaryIDs[npcID] || q.stage(p) != tfdStageTasked {
			return
		}
		q.cameraBeat(p, CameraTile{X: 1693, Y: 3245, Height: 520},
			CameraTile{X: 1686, Y: 3247, Height: 519}, 50)
		q.setStage(p, tfdStageSermon)
	case "eBkDUz", "6XJh_e": // chest cutscene / fight
		if npcID != tfdEnforcerID {
			return
		}
		q.setStage(p, tfdStageFight)
		q.spawnEnforcer(p)
	case "1cZjnd": // backroom ends
		if !tfdEmissaryIDs[npcID] || q.stage(p) != tfdStageBasement {
			return
		}
		q.cameraBeat(p, CameraTile{X: 1705, Y: 9706, Height: 1000},
			CameraTile{X: 1707, Y: 9706, Height: 680}, 40)
		q.fadePulse(p)
		q.setStage(p, tfdStageBackroom)
	case "y4Y42F": // safehouse enter
		if !tfdVibiaIDs[npcID] {
			return
		}
		q.setStage(p, tfdStageHouseOpen)
	case "pghDpt": // sack given
		if !tfdVibiaIDs[npcID] {
			return
		}
		if tfdHeld(p, tfdEmptySackItem) {
			p81Delete(p, tfdEmptySackItem, 1)
		}
		q.setBit(p, tfdBitSackGiven, true)
	case "XR0VTA": // Janus capture
		if !tfdVibiaIDs[npcID] {
			return
		}
		q.scenes.End(p, false)
		q.cameraBeat(p, CameraTile{X: 1652, Y: 3093, Height: 330},
			CameraTile{X: 1651, Y: 3093, Height: 329}, 30)
		q.setBit(p, tfdBitJanusCapture, true)
		q.setStage(p, tfdStageJanus)
		q.ensureSafehouseDoorState(p)
	case "ZWqy3O": // interrogate arrive
		if npcID != tfdJanusUnconscious {
			return
		}
		q.openInterrogationScene(p, true)
		q.setStage(p, tfdStageQueenCam)
	case "U0zok7": // travel to Cam Torum
		if npcID != tfdJanusUnconscious && !tfdQueenIDs[npcID] {
			return
		}
		q.scenes.End(p, false)
		q.setStage(p, tfdStageTravel)
		q.setStage(p, tfdStageArrived)
		p81Move(p, tfdCamTorumTile)
		q.whenIdle(p, func() { q.play(p, tfdKatloTalkID, "dwarven-traitor", nil) })
	case "_IdqnD": // Cam Torum ends
		if npcID != tfdKatloTalkID {
			return
		}
		q.setStage(p, tfdStageCamTorum)
		p81Move(p, tfdMarketTile)
	case "Suwm5i": // Attala depart
		if !tfdAttalaIDs[npcID] {
			return
		}
		q.setStage(p, tfdStageMarket)
	case "FvNbYY": // beer given
		if npcID != tfdGalnaID {
			return
		}
		q.setStage(p, tfdStageTeumoBasement)
		p81Move(p, tfdTeumoBasement)
		q.ensureTeumoBarrels(p)
	case "pRXkuK": // pull lever
		q.setBit(p, tfdBitLever, true)
		q.setStage(p, tfdStageLever)
	case "oo0Amt": // hidden ends
		if !tfdAttalaIDs[npcID] {
			return
		}
		q.cameraBeat(p, CameraTile{X: 1487, Y: 9550, Height: 650},
			CameraTile{X: 1481, Y: 9556, Height: 20}, 60)
		q.fadePulse(p)
		q.setBit(p, tfdBitHoleSeen, true)
		q.setStage(p, tfdStageEavesdrop)
		p81Move(p, tfdTeumoBasement)
	case "AxIldc": // report2 depart
		if !tfdAttalaIDs[npcID] && !tfdServiusIDs[npcID] {
			return
		}
		q.setStage(p, tfdStageReport2)
		p81Move(p, tfdNeypotzliTile)
		q.setStage(p, tfdStageNeyEntry)
	case "PEbJCo": // fragment given
		if !tfdEyatlalliIDs[npcID] {
			return
		}
		if !tfdGive(p, tfdFragmentItem,
			"Eyatlalli holds out the fragment, but you have no room for it.") {
			return
		}
		if q.stage(p) < tfdStageNeypotzli {
			q.setStage(p, tfdStageNeypotzli)
		}
	case "maos4n": // twins ends
		if npcID != tfdEnniusBossID {
			return
		}
		q.cameraBeat(p, CameraTile{X: 1371, Y: 9520, Height: 490},
			CameraTile{X: 1357, Y: 9513, Height: 390}, 50)
		q.setStage(p, tfdStageTwinsFight)
		q.fadedStep(p, func() { q.enterTwinsArena(p) }, 2)
	case "pLwSTY": // twins defeated
		if !tfdAttalaIDs[npcID] {
			return
		}
		q.setStage(p, tfdStageTwins)
	case "CyoNQR": // Attala departs
		if !tfdAttalaIDs[npcID] {
			return
		}
		q.setStage(p, tfdStageAttalaDone)
	case "QwN4C2": // waves ends
		if !tfdQueenIDs[npcID] {
			return
		}
		q.spawnEnnius(p)
	case "Lv4I-P": // descend
		if !tfdQueenIDs[npcID] {
			return
		}
		q.scenes.End(p, false)
		p81Move(p, tfdCavernTile)
		q.setStage(p, tfdStageCavern)
	case "Harl6K": // doors open
		if npcID != tfdItzlaQuestID {
			return
		}
		q.cameraBeat(p, CameraTile{X: 1318, Y: 9492, Height: 460},
			CameraTile{X: 1305, Y: 9498, Height: 459}, 80)
		q.setStage(p, tfdStageDoors)
		p81Move(p, tfdMetzliChamber)
		q.setStage(p, tfdStageMetzli)
		q.spawnMetzli(p)
		q.play(p, tfdItzlaQuestID, "crypt-assault-confronting-metzli", nil)
	case "P0uE8w": // complete
		if npcID != tfdItzlaQuestID {
			return
		}
		if sender := tfdSenderOf(p); sender != nil {
			sender.SendCameraReset()
		}
		q.completeQuest(p)
	}
}

func (q *theFinalDawn) completeQuest(p *game.Player) {
	if q.quest.IsComplete(p) {
		return
	}
	if p81FreeSlots(p) <= 0 {
		q.setBit(p, tfdBitBladePending, true)
		return
	}
	q.setBit(p, tfdBitBladePending, false)
	q.setStage(p, tfdStageFinale)
	q.quest.Complete(p, CompleteOptions{})
}

// ---- login / logout ----

func (q *theFinalDawn) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if q.stage(p) == 0 && k132aQuestComplete(q.rt, p, "the_heart_of_darkness") {
		if sender := tfdSenderOf(p); sender != nil {
			sender.SendVarbit(tfdLoginVarbit, 1)
		}
	}
	q.ensureQuestNpcs(p)
	q.ensureSafehouseDoorState(p)
	q.ensureSafehouseTopObjects(p)
	q.setCheckpoint(p, q.neypotzliCheckpoint(p))
	q.syncVarbits(p)
	if q.stage(p) == tfdStageWaves {
		q.openCryptScene(p)
		q.spawnCultistWave(p)
	}
	if q.stage(p) == tfdStageQueenCam && tfdInInterrogation(p) {
		q.resumeInterrogation(p)
	}
}

func (q *theFinalDawn) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	q.cancelMoonPrompt(p)
	q.scenes.End(p, true)
	q.stopPatrol(p)
	q.clearOwnedLocs(p)
	for _, npc := range q.tracked[p] {
		if npc != nil && npc.IsRegistered() {
			q.api.RemoveNpc(npc)
		}
	}
	delete(q.tracked, p)
	delete(q.cultists, p)
	delete(q.phraseWords, p)
}

// ---- journal ----

func (q *theFinalDawn) journal(p *game.Player, _ *Quest, stage int, _ *Row) []string {
	if stage >= tfdStageComplete {
		return []string{
			"<str>Servius asked for my help when the Twilight Emissaries</str>",
			"<str>took Prince Itzla, and Queen Zyanyi had me infiltrate</str>",
			"<str>the cult. I followed them through Civitas, Cam Torum,</str>",
			"<str>Neypotzli and the Crypt of Tonali, and Metzli fell at</str>",
			"<str>Mokhaiotl. Itzla gave me the Arkan blade.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage == 0 {
		return []string{
			"I can start this quest by talking to <col=800000>Servius, Teokan of Ralos</col>",
			"in the <col=800000>Sunrise Palace</col>.",
			"",
			"I need 66 Thieving, 52 Runecraft and 52 Fletching, and to",
			"have completed The Heart of Darkness, Twilight's Promise,",
			"Children of the Sun and Perilous Moons.",
		}
	}
	var lines []string
	switch {
	case stage < tfdStageReported:
		lines = append(lines,
			"I have agreed to infiltrate the <col=800000>Twilight Emissaries</col>",
			"for Queen Zyanyi and find out what they are doing with Itzla.")
		if stage >= tfdStageSermon {
			lines = append(lines, "I watched Metzli present Itzla at the Twilight Temple.")
		}
		if stage >= tfdStageBasement {
			lines = append(lines, "I gave the passphrase and entered the temple basement.")
		}
		if stage >= tfdStageBackroom {
			lines = append(lines, "I found a key under the pillows of the bed.")
			lines = append(lines, "I found a canvas piece in the drawers.")
		}
		if stage >= tfdStageScroll {
			lines = append(lines, "I opened the hidden chest behind the painting.")
		}
		if stage >= tfdStageEnforcer {
			lines = append(lines, "I defeated the Emissary Enforcer and have the scroll to report.")
		}
	case stage < tfdStageCamTorum:
		lines = append(lines,
			"The scroll reveals the cult is using a safe house by the western bank.",
			"Captain Vibia is waiting there to help me capture Forebearer <redacted>")
		if stage >= tfdStageHouseOpen {
			lines = append(lines, "The house is secured and Vibia is inside.")
		}
		if stage >= tfdStageTrap {
			lines = append(lines, "The trap is ready, we are waiting for Janus to return.")
		}
		if stage >= tfdStageJanus {
			lines = append(lines, "Janus is captured. Next stop: Cam Torum.")
		}
	case stage < tfdStageNeypotzli:
		lines = append(lines,
			"I am in <col=800000>Cam Torum</col> hunting the cult's dwarven contact.",
			"Attala is helping with the investigation.")
		if stage >= tfdStageMarket {
			lines = append(lines, "Attala suspects Highseer Vandra's advisor, Teumo.")
		}
		if stage >= tfdStageTeumo {
			lines = append(lines, "We are searching Teumo's house for clues.")
		}
		if stage >= tfdStageTeumoBasement {
			lines = append(lines, "I befriended Galna and can search Teumo's basement.")
		}
		if stage >= tfdStagePuzzle {
			lines = append(lines, "The basement puzzle is solved; the cult wants a Neypotzli keystone.")
		}
		if stage >= tfdStageReport2 {
			lines = append(lines, "I should go to Neypotzli and stop the Tullus twins.")
		}
	case stage < tfdStageCrypt:
		lines = append(lines, "In <col=800000>Neypotzli</col> the Tullus twins are after the keystone.")
		if stage >= tfdStageNeypotzli {
			lines = append(lines, "Eyatlalli gave me a keystone fragment to track them.")
		}
		if stage >= tfdStageTwins {
			lines = append(lines, "The twins escaped, but I defeated Lucius and Chimalli.")
		}
		lines = append(lines, "I should report to the Queen at Tal Teklan.")
	case stage < tfdStageCavern:
		lines = append(lines, "The <col=800000>Crypt of Tonali</col> is under attack by the cult.")
		if stage >= tfdStageWaves {
			lines = append(lines, "I am holding the crypt against the cultists.")
		}
		if stage >= tfdStageEnniusDead {
			lines = append(lines, "Ennius is dead; Itzla and I are descending into the caverns.")
		}
	case stage < tfdStageMetzli:
		sun, moon := "not done", "not done"
		if p81Attr(p, tfdSunAttr) >= 3 {
			sun = "done"
		}
		if p81Attr(p, tfdMoonAttr) >= 3 {
			moon = "done"
		}
		lines = append(lines,
			"Itzla and I are solving the sun and moon chambers of the Tonali cavern.",
			"Sun chamber: "+sun+".",
			"Moon chamber: "+moon+".")
	default:
		lines = append(lines, "Itzla and I are hunting Metzli through the Ruins of Mokhaiotl.")
		if stage >= tfdStageArchive {
			lines = append(lines, "The archive is empty; Furia killed Metzli. I should explore the ruins.")
		}
		if stage >= tfdStageExploreDone {
			lines = append(lines, "I have explored the ruins. I should return to the crypt.")
		}
	}
	return lines
}

// ---- registration ----

func registerTheFinalDawn(rt *runtime, api *plugins.Api) *theFinalDawn {
	q := &theFinalDawn{
		rt: rt, api: api,
		scenes:       NewQuestScenes(api, SceneOptions{}),
		phraseWords:  map[*game.Player][]string{},
		tracked:      map[*game.Player]map[string]*game.NPC{},
		patrols:      map[*game.Player]*tfdPatrolState{},
		ownedLocs:    map[*game.Player]map[string]*game.GameObject{},
		cameraTokens: map[*game.Player]int{},
		moonPrompt:   map[*game.Player]*game.EnteredAmountAction{},
		strangeLand:  map[*game.Player]string{},
		cultists:     map[*game.Player][]*game.NPC{},
	}

	api.PersistAttribute(tfdBitsAttr)
	api.PersistAttribute(tfdSunAttr)
	api.PersistAttribute(tfdMoonAttr)
	api.PersistAttribute(tfdBarrelsAttr)
	api.PersistAttribute(tfdSunItzlaAttr, -1)
	api.PersistAttribute(tfdSunOrderAttr, 0)
	api.PersistAttribute(tfdMoonOrderAttr, 2)
	api.PersistAttribute(tfdChestSolved, 0)
	api.PersistAttribute(tfdWaveAttr, 1)
	api.PersistAttribute(tfdCheckpointAttr, 0)
	api.PersistAttribute(tfdLiftAttr, 0)
	api.PersistAttribute(tfdSafehouseAttr)
	api.PersistAttribute(tfdTeumoIntroAttr)
	api.PersistAttribute(tfdPostTalkAttr)

	q.quest = rt.registerQuest(api, QuestDef{
		Key: "the_final_dawn", Name: "The Final Dawn",
		VarpID: tfdVarpID, HasVarp: true,
		VarbitID: tfdStageVarbit, HasVarbit: true,
		StartedValue: intPtr(tfdStageStarted), CompletionValue: intPtr(tfdStageComplete),
		QuestPoints: 3,
		XPRewards: []XPReward{
			{SkillID: game.SkillThieving, Amount: 55000, Label: "Thieving"},
			{SkillID: game.SkillRunecrafting, Amount: 25000, Label: "Runecraft"},
			{SkillID: game.SkillFletching, Amount: 25000, Label: "Fletching"},
		},
		RewardItemID:    intPtr(tfdArkanBladeItem),
		RewardItemLabel: "Arkan blade, antique lamp",
		OtherRewards: []string{
			"Access to the Crypt of Tonali",
			"Access to the Doom of Mokhaiotl",
		},
		BuildJournal: q.journal,
		OnReward: func(p *game.Player, _ *Quest, opts CompleteOptions) {
			if opts.experience() {
				p.Skills().AddExperiences(game.SkillThieving, 55000)
				p.Skills().AddExperiences(game.SkillRunecrafting, 25000)
				p.Skills().AddExperiences(game.SkillFletching, 25000)
			}
			if p81FreeSlots(p) > 0 {
				p81Give(p, tfdAntiqueLampItem, 1)
			}
		},
	})

	noted := false
	api.OnNpcInteraction("Servius, Teokan of Ralos", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkServius,
	})
	api.OnNpcInteraction("Queen Zyanyi Arkan", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkQueen,
	})
	api.OnNpcInteraction("Prince Itzla Arkan", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkItzla,
	})
	api.OnNpcInteraction("Attala", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkAttala,
	})
	api.OnNpcInteraction("Galna", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkGalna,
	})
	api.OnNpcInteraction("Captain Vibia", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkVibia,
	})
	api.OnNpcInteraction("Eyatlalli", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkEyatlalli,
	})
	api.OnNpcInteraction("Highlord Katlo", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkKatlo,
	})
	api.OnNpcInteraction("Forebearer <redacted>", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkJanus, "Search": q.searchJanus,
	})
	api.OnNpcInteraction("Furia Tullus", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkFuria,
	})
	api.OnNpcInteraction("Emissary Ascended", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkEmissary,
	})
	api.OnNpcInteraction("Dog", map[string]plugins.NpcInteractionHandler{
		"Pet": q.petDog,
	})
	api.OnItemOnNpc(q.handleItemOnNpc, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObject(q.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(q.handleItemOnItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemAction(q.handleItemAction)
	api.OnObjectInteraction(q.handleObject)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnPlayerLogin(q.handleLogin)
	api.OnPlayerLogout(q.handleLogout)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleHook)
	api.OnCustomEvent("npc-dialogue:condition", q.handleConditionChosen)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("door:toggle", q.claimDoorToggle)
	api.OnCustomEvent("perilous-moons:transport", q.handlePerilousTransport)
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			q.syncVarbits(p)
		}
	})
	for key := range tfdStrangeLinks {
		parts := strings.Split(key, ",")
		x, _ := strconv.Atoi(parts[0])
		y, _ := strconv.Atoi(parts[1])
		z, _ := strconv.Atoi(parts[2])
		api.OnZoneEnter(&plugins.Zone{
			MinX: x, MaxX: x, MinY: y, MaxY: y, Levels: []int{z},
		}, q.handleStrangeTile)
	}
	for _, pair := range tfdCryptStrangePairs {
		for _, tile := range pair {
			api.OnZoneEnter(&plugins.Zone{
				MinX: tile[0], MaxX: tile[0],
				MinY: tile[1], MaxY: tile[1], Levels: []int{tile[2]},
			}, q.handleStrangeTile)
		}
	}
	safehouseZone := tfdSafehouseZone
	api.OnZoneEnter(&safehouseZone, func(event *plugins.ZoneEvent) {
		if event == nil || event.Player == nil {
			return
		}
		p := event.Player
		stage := q.stage(p)
		if stage < tfdStageHouseOpen || (stage >= tfdStageTrap && stage != tfdStageJanus) {
			return
		}
		q.ensureQuestNpcs(p)
		q.ensureSafehouseDoorState(p)
		q.ensureSafehouseTopObjects(p)
	})
	teumoZone := tfdTeumoBasementZon
	api.OnZoneEnter(&teumoZone, func(event *plugins.ZoneEvent) {
		if event != nil && event.Player != nil {
			q.ensureTeumoBarrels(event.Player)
		}
	})
	api.OnZoneExit(&teumoZone, func(event *plugins.ZoneEvent) {
		if event != nil && event.Player != nil {
			q.clearOwnedLocs(event.Player, "barrel-56490", "barrel-56491",
				"barrel-56492", "barrel-56493", "barrel-56494", "teumo-fire")
		}
	})
	api.OnCustomEvent("ladders:climb", q.handleClimb)
	return q
}

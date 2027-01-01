package quests

import (
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Recipe for Disaster (members), ported from
// RecipeForDisaster.Quest.js (3,995 lines) plus the
// authored rescue journals in
// data/recipe-for-disaster-journals.js. The Cook's
// banquet, eight independent rescues and the
// Culinaromancer finale; dialogue and action ids are the
// OSRS Wiki transcripts.
//
// Stages (varbit 1850 in varp 678): 0 unstarted, 1
// started (fetch the Cook's four ingredients), 4 opening
// complete (the wire value is 2 while the feast is
// pending, 3 while rescues remain, 4 once all eight are
// freed), 5 complete. Each rescue carries its own
// state/stage attributes and native child varbit
// (dwarf 1892/60, goblins 1867/40, pirate 1895/110,
// guide 1896/5, Dave 1878/5, Skrach 1904/170, Amik
// 1910/20, Awowogei 1914/50); varbit 13987 counts the
// completed children. Opening and each rescue award one
// quest point (ten in all); the finale awards the
// quest's own point and the antique lamp.
//
// Requirements: Cook's Assistant + 10 Cooking to start;
// per rescue — Fishing Contest (dwarf), Goblin Diplomacy
// (goblins), 31 Cooking (Pirate Pete), 40 Cooking + Big
// Chompy/Biohazard/Demon Slayer/Murder Mystery/Nature
// Spirit/Witch's House (Guide), 25 Cooking + Gertrude's
// Cat/Shadow of the Storm (Dave), 41 Cooking + 20
// Firemaking + Big Chompy (Skrach), 107 quest points +
// Kharazi access (Amik), 70 Cooking + 48 Agility +
// Monkey Madness I (Awowogei); the finale needs all
// eight freed, 175 quest points, Desert Treasure I and
// Horror from the Deep. Skill checks read the current
// (boosted) level, as upstream.
//
// Gaps / approximations (fail closed, named):
//   - The feast plays through the quest-scene factory
//     with upstream's cast, camera shots and stage
//     directions; the actor entrances, the walk-in and
//     the freeze close and resume the transcript after
//     their step instead of cancelling playback in
//     place (upstream waits only for the old man and
//     Evil Bob), and the walk-in is a walk, not a
//     force-movement task. Frozen council poses have
//     no base-animation seam in Go quests, so seated
//     guests use their cache idle (the freeze
//     animations and teleport/ring spotanims play).
//   - The dining dimension and the finale room are the
//     real cache tiles with owner-only spawns and bounds
//     checks, not per-player private areas (the feast
//     itself is a scene). Static dining guests cannot be
//     vetoed: Go has no onCanSpawnNpc hook.
//   - Council/ogre-boat Talk-to/Board actions cannot be
//     injected into cache NPC definitions (Actions()
//     returns a copy); clicks route only where the cache
//     already carries the action.
//   - "pets:vermin-caught" and
//     "swamp-bubbles:gas-collected" have no Go producer
//     yet; the handlers are registered (hell-rat spice
//     drops and the bellows stage stay inert until the
//     pets/swamp systems emit), and bellows still fill
//     by using them on the bubbles.
//   - Dave's recipe/stew attributes save as a
//     "red,orange,brown,yellow" dose string (upstream
//     saves an object); a legacy object save reads as
//     unset and the recipe is re-rolled at Dave.
//   - Flambeed's weapon unequip has no Go seam: the
//     attack is refused with upstream's message and the
//     weapon stays wielded. Karamel's special-attack
//     bar send is skipped (energy still drains).
//   - KAYLEE_2 is undefined in upstream's identifiers;
//     that copy is simply not a dwarf-rescue NPC here.

const (
	rfdQuestKey     = "recipe_for_disaster"
	rfdPage         = "Recipe for Disaster/Another Cook's Quest"
	rfdFinalPage    = "Recipe for Disaster/Defeating the Culinaromancer"
	rfdStartHook    = "quest:recipe-for-disaster:start"
	rfdFeastVariant = "chef-surprise-the-lumbridge-secret-council"

	rfdVarp           = 678
	rfdMainVarbit     = 1850
	rfdVBSubquests    = 13987
	rfdVarbitOgreBoat = 1908

	rfdStageStarted  = 1
	rfdStageOpening  = 4
	rfdStageComplete = 5
	rfdAllRescues    = 255

	rfdAttrFeastPending = "recipe-for-disaster:feast-pending"
	rfdAttrFeastSeen    = "recipe-for-disaster:feast-seen"
	rfdAttrFlags        = "recipe-for-disaster:rescues"
	rfdAttrPirateState  = "recipe-for-disaster:pirate-state"
	rfdAttrPirateHides  = "recipe-for-disaster:pirate-hides-given"
	rfdAttrPirateStage  = "recipe-for-disaster:pirate-stage"
	rfdAttrPirateDive   = "recipe-for-disaster:pirate-first-dive"
	rfdAttrGoblinState  = "recipe-for-disaster:goblin-state"
	rfdAttrGoblinStage  = "recipe-for-disaster:goblin-stage"
	rfdAttrDwarfState   = "recipe-for-disaster:dwarf-state"
	rfdAttrDwarfStage   = "recipe-for-disaster:dwarf-stage"
	rfdAttrGuideState   = "recipe-for-disaster:guide-state"
	rfdAttrGuideStage   = "recipe-for-disaster:guide-stage"
	rfdAttrDaveState    = "recipe-for-disaster:evil-dave-state"
	rfdAttrDaveStage    = "recipe-for-disaster:evil-dave-stage"
	rfdAttrDaveRecipe   = "recipe-for-disaster:evil-dave-recipe"
	rfdAttrDaveStew     = "recipe-for-disaster:evil-dave-stew"
	rfdAttrSkrachState  = "recipe-for-disaster:skrach-state"
	rfdAttrSkrachStage  = "recipe-for-disaster:skrach-stage"
	rfdAttrAwoState     = "recipe-for-disaster:awowogei-state"
	rfdAttrAwoStage     = "recipe-for-disaster:awowogei-stage"
	rfdAttrAwoStuffing  = "recipe-for-disaster:awowogei-stuffing"
	rfdAttrAmikState    = "recipe-for-disaster:amik-state"
	rfdAttrAmikStage    = "recipe-for-disaster:amik-stage"
	rfdAttrAmikDragon   = "recipe-for-disaster:amik-dragon-drop"
	rfdAttrAmikChicken  = "recipe-for-disaster:amik-chicken-dead"
	rfdAttrAmikBriefed  = "recipe-for-disaster:amik-wom-briefed"
	rfdAttrCulinarWave  = "recipe-for-disaster:culinaromancer-wave"
	rfdAttrCulinarDone  = "recipe-for-disaster:culinaromancer-defeated"
	rfdAttrMotherMsg    = "recipe-for-disaster:mother-style-message"

	rfdGoblinSlopReceived = 4
	rfdStuffingBanana     = 1
	rfdStuffingPaste      = 2
	rfdTchikiSwung        = 256
	rfdTchikiCave         = 512
	rfdSkrachTreePushed   = 128
	rfdSkrachArrowFired   = 256
	rfdSkrachFreeRide     = 512
	rfdAwoSnakeFound      = 128
	rfdAwoRedTree         = 2048
	rfdAwoMonkeysBriefed  = 4096
	rfdAwoDungeon         = 1024
)

// Item ids (ItemIdentifiers).
const (
	rfdItemCoins          = 995
	rfdItemEyeOfNewt      = 221
	rfdItemGreenmansAle   = 1909
	rfdItemRottenTomato   = 2518
	rfdItemDirtyBlast     = 7497
	rfdItemFruitBlast     = 2084
	rfdItemAshes          = 592
	rfdItemKnife          = 946
	rfdItemPineapple      = 2114
	rfdItemPineappleChunk = 2116
	rfdItemLemon          = 2102
	rfdItemLemonSlices    = 2106
	rfdItemOrange         = 2108
	rfdItemOrangeSlices   = 2112
	rfdItemShaker         = 2025
	rfdItemAntiqueLamp    = 7498
	rfdItemIceGloves      = 1580
	rfdItemAntiDragon     = 1540
	rfdItemRingOfCharos   = 6465

	rfdItemRockCake     = 7509
	rfdItemRockCakeCool = 7510
	rfdItemAsgarnianAle = 1905
	rfdItemAsgoldianAle = 7508
	rfdItemBowlOfWater  = 1921
	rfdItemEgg          = 1944
	rfdItemPotOfFlour   = 1933
	rfdItemBucketOfMilk = 1927
	rfdItemChocolateBar = 1973
	rfdItemPlainPizza   = 2289

	rfdItemSlop         = 7511
	rfdItemCharcoal     = 973
	rfdItemDyedOrange   = 7514
	rfdItemSoggyBread   = 7512
	rfdItemSpicyMaggots = 7513
	rfdItemBlueDye      = 1767
	rfdItemBlackDye     = 4622
	rfdItemGreenDye     = 1771
	rfdItemPurpleDye    = 1773
	rfdItemSpice        = 2007
	rfdItemGnomeSpice   = 2169
	rfdItemFishingBait  = 313
	rfdItemBread        = 2309
	rfdItemBucketWater  = 1929
	rfdItemBucket       = 1925

	rfdItemCookedFishcake = 7530
	rfdItemBurntFishcake  = 7531
	rfdItemRawFishcake    = 7529
	rfdItemRawCod         = 341
	rfdItemGroundCod      = 7528
	rfdItemCrabMeat       = 7518
	rfdItemGroundCrab     = 7527
	rfdItemKelp           = 7516
	rfdItemGroundKelp     = 7517
	rfdItemBreadcrumbs    = 7515
	rfdItemPestle         = 233
	rfdItemFishbowl       = 6667
	rfdItemDivingApp      = 7535
	rfdItemFishbowlHelm   = 7534
	rfdItemMudskipperHide = 7532
	rfdItemNeedle         = 1733
	rfdItemBronzeWire     = 1794
	rfdItemRock7          = 7533

	rfdItemCakeOfGuidance = 7542
	rfdItemRawGuideCake   = 7543
	rfdItemEnchantedEgg   = 7544
	rfdItemEnchantedMilk  = 7545
	rfdItemEnchantedFlour = 7546
	rfdItemCakeTin        = 1887

	rfdItemSpicyStew  = 7479
	rfdItemSpicyStew2 = 17364

	rfdItemCookedJubbly = 7568
	rfdItemBurntJubbly  = 7570
	rfdItemRawJubbly    = 7566
	rfdItemBalloonToad  = 7564
	rfdItemBloatedToad  = 2875
	rfdItemRock         = 968
	rfdItemBallOfWool   = 1759
	rfdItemBellows      = 2871
	rfdItemBellows1     = 2874
	rfdItemBellows2     = 2873
	rfdItemBellows3     = 2872
	rfdItemRawChompy    = 2876
	rfdItemIronSpit     = 7225
	rfdItemSkewered     = 7230
	rfdItemBurntChompy  = 7226
	rfdItemCookedChompy = 2878
	rfdItemOgreBow      = 2883
	rfdItemCompOgreBow  = 4827
	rfdItemOgreArrow    = 2866

	rfdItemBruleeSupreme = 7476
	rfdItemBrulee        = 7473
	rfdItemBrulee2       = 7474
	rfdItemBrulee3       = 7475
	rfdItemMilkyMixture  = 7471
	rfdItemCornflourMix  = 7470
	rfdItemPotCornflour  = 7468
	rfdItemPotOfCream    = 2130
	rfdItemVanillaPod    = 7465
	rfdItemChickenEgg    = 7477
	rfdItemCinnamon      = 7472
	rfdItemDramenBranch  = 771
	rfdItemDragonToken   = 7478
	rfdItemRawChicken    = 2138

	rfdItemStuffedSnake    = 7579
	rfdItemOddSnake        = 7578
	rfdItemRawStuffedSnake = 7577
	rfdItemSnakeCorpse     = 7576
	rfdItemRedBanana       = 7572
	rfdItemSlicedBanana    = 7574
	rfdItemTchikiNuts      = 7573
	rfdItemTchikiPaste     = 7575
	rfdItemRope            = 954
	rfdItemBanana          = 1963
	rfdItemBanana2         = 1964
	rfdItemMonkeyNuts      = 4012
	rfdItemMonkeyNuts2     = 4013
)

// NPC ids (NpcIdentifiers).
const (
	rfdNpcCook        = 225
	rfdNpcAris        = 11868
	rfdNpcAris2       = 11890
	rfdNpcAris3       = 11891
	rfdNpcDukeHoracio = 815
	rfdNpcOsman4      = 3388
	rfdNpcSelim2      = 11561
	rfdNpcMysterious  = 6742
	rfdNpcEvilBob     = 390
	rfdNpcCulinar     = 3400
	rfdNpcCulinar2    = 4849
	rfdNpcCulinar9    = 4878

	rfdNpcMountainDwarf = 3390
	rfdNpcWartface5     = 3391
	rfdNpcBentnoze5     = 3392
	rfdNpcPiratePete3   = 3389
	rfdNpcGuide         = 306
	rfdNpcGuide4        = 3393
	rfdNpcEvilDave      = 901
	rfdNpcEvilDave2     = 902
	rfdNpcEvilDave3     = 3394
	rfdNpcEvilDave4     = 4806
	rfdNpcEvilDave5     = 4807
	rfdNpcSkrach        = 3398
	rfdNpcAmik3         = 3395
	rfdNpcAmik4         = 4771
	rfdNpcAwowogei      = 3396
	rfdNpcAwowogei2     = 3397
	rfdNpcKingAwowogei  = 2972

	rfdNpcMurphy     = 5607
	rfdNpcNung       = 4818
	rfdNpcMogreGuard = 4817
	rfdNpcGoblinCook = 4850
	rfdNpcOldDwarf   = 8500
	rfdNpcRohak      = 4811
	rfdNpcRohak2     = 4812
	rfdNpcEmily      = 1315
	rfdNpcKaylee     = 1316
	rfdNpcTina       = 1317
	rfdNpcTina2      = 10668
	rfdNpcTraiborn   = 5081
	rfdNpcTraiborn2  = 11449
	rfdNpcDoris      = 4808
	rfdNpcKklik      = 1873
	rfdNpcBigSnake   = 2978
	rfdNpcSwampToad  = 1473
	rfdNpcJubbly     = 4863
	rfdNpcOgreBoat   = 4858
	rfdNpcOgreBoat2  = 4859

	rfdNpcAgrithNaNa = 4880
	rfdNpcFlambeed   = 4881
	rfdNpcKaramel    = 4882
	rfdNpcDessourt   = 4883
	rfdNpcMother     = 4884
)

// Object ids (ObjectIdentifiers).
const (
	rfdObjLargeDoor41 = 12349
	rfdObjLargeDoor42 = 12350
	rfdObjDoor302     = 12348
	rfdObjLargeDoor15 = 1521
	rfdObjLargeDoor17 = 1524
	rfdObjDoor30      = 1543
	rfdObjBarrier3    = 12351
	rfdObjBarrier4    = 12352
	rfdObjBarrier5    = 12353
	rfdObjChestCellar = 12308
	rfdObjPortal      = 4150
)

type rfdZone struct{ minX, maxX, minY, maxY, z int }

var (
	rfdDining       = rfdZone{1855, 1870, 5338, 5358, 0}
	rfdUnderwater   = rfdZone{2938, 3002, 9470, 9540, 1}
	rfdMudskipper   = rfdZone{2943, 2957, 9518, 9535, 1}
	rfdCrabPen      = rfdZone{2970, 2988, 9513, 9526, 1}
	rfdChickenLair  = rfdZone{2430, 2492, 4355, 4407, 0}
	rfdSnakeHole    = rfdZone{3019, 3028, 5484, 5492, 0}
	rfdHotCoalRoom  = rfdZone{3054, 3069, 5478, 5491, 0}
	rfdFinalBounds  = rfdZone{1889, 1910, 5345, 5366, 2}
	rfdTchikiCaveZn = rfdZone{3018, 3027, 5454, 5460, 0}
)

var (
	rfdFeastHead       = game.Location{X: 1863, Y: 5341, Z: 0}
	rfdDiningEntry     = game.Location{X: 1867, Y: 5348, Z: 0}
	rfdCouncilEntry    = game.Location{X: 1866, Y: 5347, Z: 0}
	rfdCouncilKitchen  = game.Location{X: 1861, Y: 5341, Z: 0}
	rfdDiningExit      = game.Location{X: 3214, Y: 3221, Z: 0}
	rfdKitchenExit     = game.Location{X: 3207, Y: 3217, Z: 0}
	rfdEntryPortalTile = game.Location{X: 3209, Y: 3218, Z: 0}
	rfdFinalRoom       = game.Location{X: 1900, Y: 5355, Z: 2}
	rfdChickenEntry    = game.Location{X: 2455, Y: 4398, Z: 0}
	rfdChickenBoss     = game.Location{X: 2455, Y: 4399, Z: 0}
	rfdChestSide       = game.Location{X: 3218, Y: 9623, Z: 0}
)

type rfdRescue struct {
	name    string
	page    string
	ids     []int
	item    int
	flag    int
	variant string
	finish  string
}

var rfdRescues = []rfdRescue{
	{"the Mountain Dwarf", "Recipe for Disaster/Freeing the Mountain Dwarf",
		[]int{rfdNpcMountainDwarf}, rfdItemRockCakeCool, 1,
		"starting-out-inspecting-the-dwarf", "finishing-up-freeing-the-dwarf"},
	{"the goblin generals", "Recipe for Disaster/Freeing the Goblin generals",
		[]int{rfdNpcWartface5, rfdNpcBentnoze5}, rfdItemSlop, 2,
		"starting-out-inspecting-the-goblin-generals", "finishing-up-freeing-the-goblin-generals"},
	{"Pirate Pete", "Recipe for Disaster/Freeing Pirate Pete",
		[]int{rfdNpcPiratePete3}, rfdItemCookedFishcake, 4,
		"starting-out-inspecting-pirate-pete", "finishing-up-using-the-fishcake-on-pirate-pete"},
	{"the Lumbridge Guide", "Recipe for Disaster/Freeing the Lumbridge Guide",
		[]int{rfdNpcGuide, rfdNpcGuide4}, rfdItemCakeOfGuidance, 8,
		"starting-out-inspecting-the-lumbridge-guide", "finishing-up-freeing-the-lumbridge-guide"},
	{"Evil Dave", "Recipe for Disaster/Freeing Evil Dave",
		[]int{rfdNpcEvilDave3}, rfdItemSpicyStew, 16,
		"starting-out-inspecting-evil-dave", "saving-dave-giving-dave-the-right-stew"},
	{"Skrach Uglogwee", "Recipe for Disaster/Freeing Skrach Uglogwee",
		[]int{rfdNpcSkrach}, rfdItemCookedJubbly, 32,
		"starting-off-inspecting-skrach-uglogwee", "jubbly-hunt-freeing-skrach-uglogwee"},
	{"Sir Amik Varze", "Recipe for Disaster/Freeing Sir Amik Varze",
		[]int{rfdNpcAmik3, rfdNpcAmik4}, rfdItemBruleeSupreme, 64,
		"starting-out-inspecting-sir-amik-varze", "finishing-up-using-the-brulee-supreme-on-sir-amik-varze"},
	{"King Awowogei", "Recipe for Disaster/Freeing King Awowogei",
		[]int{rfdNpcAwowogei}, rfdItemStuffedSnake, 128,
		"starting-out-inspecting-king-awowogei", "finishing-up-feeding-king-awowogei"},
}

// rfdRescueVarbits maps a rescue flag to its native
// child varbit and completed value.
var rfdRescueVarbits = map[int][2]int{
	1: {1892, 60}, 2: {1867, 40}, 4: {1895, 110}, 8: {1896, 5},
	16: {1878, 5}, 32: {1904, 170}, 64: {1910, 20}, 128: {1914, 50},
}

var rfdCookIDs = map[int]bool{
	225: true, 2895: true, 2896: true, 4140: true,
	4141: true, 4142: true, 4626: true, 7329: true,
}

var rfdBanquetArisIDs = map[int]bool{rfdNpcAris2: true, rfdNpcAris3: true}

var rfdCouncilSpawns = []struct {
	id, x, y int
}{
	{rfdNpcMountainDwarf, 1862, 5345},
	{rfdNpcWartface5, 1862, 5351},
	{rfdNpcBentnoze5, 1862, 5349},
	{rfdNpcPiratePete3, 1862, 5347},
	{rfdNpcGuide4, 1865, 5349},
	{rfdNpcEvilDave3, 1865, 5347},
	{rfdNpcSkrach, 1863, 5352},
	{rfdNpcAmik3, 1865, 5345},
	{rfdNpcAwowogei, 1865, 5343},
	{rfdNpcAris3, 1866, 5351},
}

// rfdFeastPoses maps a council NPC to its cache rig
// prefix (100_<prefix>_froze / _freeze).
var rfdFeastPoses = map[int]string{
	rfdNpcMountainDwarf: "dwarf", rfdNpcPiratePete3: "pirate",
	rfdNpcWartface5: "gobtwo", rfdNpcBentnoze5: "gob",
	rfdNpcGuide4: "guide", rfdNpcEvilDave3: "dave",
	rfdNpcAmik3: "sir", rfdNpcAwowogei: "monkey",
	rfdNpcSkrach: "ogre", rfdNpcCulinar: "cul",
}

var (
	rfdMurphyIDs     = map[int]bool{5607: true, 5608: true, 5609: true, 5610: true}
	rfdNungIDs       = map[int]bool{rfdNpcNung: true}
	rfdGoblinCookIDs = map[int]bool{4850: true, 4851: true, 4852: true}
	rfdRantzIDs      = map[int]bool{
		1470: true, 14793: true, 4855: true, 4856: true, 4857: true, 14794: true,
	}
	rfdOgreBoatIDs = map[int]bool{4858: true, 4859: true, 6260: true, 6261: true}
	rfdChickenIDs  = map[int]bool{1870: true, 6367: true, 6739: true, 6306: true}
	rfdDragonIDs   = map[int]bool{
		252: true, 253: true, 254: true, 255: true, 256: true, 257: true,
		258: true, 259: true, 7861: true, 7862: true, 7863: true, 8084: true,
		8085: true, 14146: true, 15610: true,
	}
	rfdOldDwarfIDs = map[int]bool{rfdNpcOldDwarf: true, 4810: true, 6254: true, 6255: true}
	rfdDwarfNPCs   = map[int]bool{
		rfdNpcOldDwarf: true, 4810: true, 6254: true, 6255: true,
		rfdNpcRohak: true, rfdNpcRohak2: true, rfdNpcEmily: true,
		rfdNpcKaylee: true, rfdNpcTina: true, rfdNpcTina2: true,
	}
	rfdTraibornIDs = map[int]bool{rfdNpcTraiborn: true, rfdNpcTraiborn2: true}
	rfdDorisIDs    = map[int]bool{rfdNpcDoris: true}
	rfdWiseOldMan  = map[int]bool{
		2108: true, 2109: true, 2110: true, 2111: true, 2112: true,
		2113: true, 2713: true, 4306: true, 4307: true, 8052: true,
		8154: true, 8162: true, 8170: true, 8407: true, 8409: true,
		16349: true,
	}
	rfdWiseMonkeys = map[int]int{2975: 1, 2976: 2, 2977: 4}
	rfdEvilDaveIDs = map[int]bool{
		rfdNpcEvilDave: true, rfdNpcEvilDave2: true, rfdNpcEvilDave3: true,
		rfdNpcEvilDave4: true, rfdNpcEvilDave5: true,
	}
)

var (
	rfdGorillaGreegrees = []int{4026, 4027, 4028, 17931, 17932, 17933}
	rfdNinjaGreegrees   = []int{4024, 4025, 17929, 17930}
	rfdZombieGreegrees  = []int{4029, 4030, 17934, 17935}
	rfdMspeakAmulets    = []int{4021, 4022, 17926, 17927}
)

// rfdDaveSpices: colour -> item ids for 4/3/2/1 doses.
var rfdDaveSpices = []struct {
	color string
	ids   [4]int
}{
	{"red", [4]int{7480, 7481, 7482, 7483}},
	{"orange", [4]int{7484, 7485, 7486, 7487}},
	{"brown", [4]int{7488, 7489, 7490, 7491}},
	{"yellow", [4]int{7492, 7493, 7494, 7495}},
}

type rfdFeast struct {
	scene         *Scene
	cast          map[string]*game.NPC
	spy           string
	started       bool
	finishing     bool
	finished      bool
	transitioning bool
	holdDialogue  game.Dialogue
}

type rfdFinale struct {
	npc  *game.NPC
	wave int
}

type rfdMother struct {
	npc        *game.NPC
	colour     int
	nextColour int
	lastNotice string
}

type rfdLamp struct {
	item game.Item
	slot int
}

type recipeForDisaster struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes

	feasts       map[*game.Player]*rfdFeast
	council      map[*game.Player][]*game.NPC
	frozen       map[*game.Player][]plugins.GameObject
	finales      map[*game.Player]*rfdFinale
	mother       map[*game.Player]*rfdMother
	jubbly       map[*game.Player]*game.NPC
	evilChicken  map[*game.Player]*game.NPC
	fairyDragon  map[*game.Player]*game.NPC
	lampPending  map[*game.Player]rfdLamp
	womActive    map[*game.Player]bool
	womPending   map[*game.Player]bool
	rockPilesSet bool
}

// ---- small helpers ----

func (q *recipeForDisaster) stage(p *game.Player) int { return q.quest.GetStage(p) }

func rfdHas(p *game.Player, itemID, amount int) bool { return p81Has(p, itemID, amount) }

func rfdHasSpace(p *game.Player) bool { return p81FreeSlots(p) >= 1 }

func rfdAddItem(p *game.Player, itemID int) {
	if rfdHasSpace(p) {
		p81Give(p, itemID, 1)
	} else {
		p.SendMessage("You need some inventory space first.")
	}
}

func rfdEquippedID(p *game.Player, slot int) int {
	if p == nil || p.Equipment() == nil {
		return -1
	}
	item := p.Equipment().ItemAt(slot)
	if !item.IsValid() {
		return -1
	}
	return item.ID()
}

func rfdHasOrEquipped(p *game.Player, itemID, slot int) bool {
	return rfdHas(p, itemID, 1) || rfdEquippedID(p, slot) == itemID
}

// rfdOwns is carried or banked (bank tabs only).
func rfdOwns(p *game.Player, itemID int) bool {
	if rfdHas(p, itemID, 1) {
		return true
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(itemID) > 0 {
			return true
		}
	}
	return false
}

func rfdLevel(p *game.Player, skill int) int {
	return p.Skills().CurrentLevel(skill)
}

func rfdInZone(p *game.Player, zone rfdZone) bool {
	if p == nil {
		return false
	}
	loc := p.Location()
	return loc.Z == zone.z && loc.X >= zone.minX && loc.X <= zone.maxX &&
		loc.Y >= zone.minY && loc.Y <= zone.maxY
}

func rfdDistance(a, b game.Location) int {
	dx := a.X - b.X
	if dx < 0 {
		dx = -dx
	}
	dy := a.Y - b.Y
	if dy < 0 {
		dy = -dy
	}
	if dx > dy {
		return dx
	}
	return dy
}

func (q *recipeForDisaster) flags(p *game.Player) int {
	return p81Attr(p, rfdAttrFlags)
}

func (q *recipeForDisaster) hasFlag(p *game.Player, flag int) bool {
	return q.flags(p)&flag != 0
}

func (q *recipeForDisaster) setFlag(p *game.Player, flag int) {
	p.SetAttribute(rfdAttrFlags, q.flags(p)|flag)
}

func (q *recipeForDisaster) questComplete(p *game.Player, key string) bool {
	return k132aQuestComplete(q.rt, p, key)
}

func (q *recipeForDisaster) play(p *game.Player, npcID int, page, variant string) bool {
	return q.rt.startTranscript(p, npcID, page, variant, nil)
}

func rfdVarbit(p *game.Player, id, value int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(id, value)
	}
}

func rfdContains(ids []int, id int) bool {
	for _, candidate := range ids {
		if candidate == id {
			return true
		}
	}
	return false
}

func rfdIsPair(event *plugins.PluginItemOnItemEvent, first, second int) bool {
	return (event.UsedItemID == first && event.UsedWithItemID == second) ||
		(event.UsedItemID == second && event.UsedWithItemID == first)
}

func rfdOption(event *plugins.ObjectInteractionEvent) string {
	return strings.ToLower(p81OptionOf(event))
}

func rfdNpcOption(event *plugins.NpcInteractionEvent) string {
	return p81NpcOptionOf(event)
}

// rfdFollower is the player's following pet NPC, if any.
func rfdFollower(p *game.Player) *game.NPC {
	npc, _ := p.GetAttribute("pets:current").(*game.NPC)
	if npc != nil && npc.IsRegistered() {
		return npc
	}
	return nil
}

var rfdCatName = regexp.MustCompile(`(?i)(?:kitten|cat|hellcat|wily cat)`)

func (q *recipeForDisaster) followerIsCat(p *game.Player) bool {
	npc := rfdFollower(p)
	if npc == nil {
		return false
	}
	return rfdCatName.MatchString(q.rt.npcDefinitionName(npc.ID, p))
}

var rfdCarriedCat = regexp.MustCompile(
	`(?i)^(?:pet |wily |lazy |overgrown )?(?:kitten|cat|hellcat|hell cat|hell-kitten)`)

func rfdHasPetCarried(p *game.Player) bool {
	if p == nil || p.Inventory() == nil {
		return false
	}
	for slot := 0; slot < 28; slot++ {
		item := p.Inventory().ItemAt(slot)
		if item.IsValid() && rfdCarriedCat.MatchString(p.ItemName(item.ID())) {
			return true
		}
	}
	return false
}

// ---- subquest stage readers and varbit syncs ----

func (q *recipeForDisaster) pirateState(p *game.Player) int {
	return p81Attr(p, rfdAttrPirateState)
}

func (q *recipeForDisaster) setPirateState(p *game.Player, value int) {
	p.SetAttribute(rfdAttrPirateState, value)
}

func (q *recipeForDisaster) pirateQuestStage(p *game.Player) int {
	if q.quest.IsComplete(p) || q.hasFlag(p, 4) {
		return 110
	}
	state := q.pirateState(p)
	legacy := 0
	switch {
	case state&8 != 0:
		legacy = 70
	case state&4 != 0:
		legacy = 40
	case state&2 != 0:
		legacy = 30
	case state&1 != 0:
		legacy = 10
	}
	if saved := p81Attr(p, rfdAttrPirateStage); saved > legacy {
		return saved
	}
	return legacy
}

func (q *recipeForDisaster) syncPirateVarbits(p *game.Player) {
	rfdVarbit(p, 1895, q.pirateQuestStage(p))
	rocks := p.Inventory().GetAmount(rfdItemRock7)
	if rocks > 5 {
		rocks = 5
	}
	rfdVarbit(p, 1869, rocks)
	rfdVarbit(p, 1871, boolInt(rfdInZone(p, rfdUnderwater)))
	rfdVarbit(p, 1872, boolInt(p81Flag(p, rfdAttrPirateDive)))
	hides := p81Attr(p, rfdAttrPirateHides)
	if hides > 5 {
		hides = 5
	}
	rfdVarbit(p, 1875, hides)
}

func (q *recipeForDisaster) setPirateStage(p *game.Player, value int) {
	if next := p81Attr(p, rfdAttrPirateStage); value > next {
		p.SetAttribute(rfdAttrPirateStage, value)
	}
	q.syncPirateVarbits(p)
}

func (q *recipeForDisaster) goblinState(p *game.Player) int {
	return p81Attr(p, rfdAttrGoblinState)
}

func (q *recipeForDisaster) goblinQuestStage(p *game.Player) int {
	if q.quest.IsComplete(p) || q.hasFlag(p, 2) {
		return 40
	}
	state := q.goblinState(p)
	legacy := 0
	switch {
	case state&rfdGoblinSlopReceived != 0:
		legacy = 35
	case state&2 != 0:
		legacy = 15
	}
	if saved := p81Attr(p, rfdAttrGoblinStage); saved > legacy {
		return saved
	}
	return legacy
}

func (q *recipeForDisaster) syncGoblinVarbits(p *game.Player) {
	rfdVarbit(p, 1867, q.goblinQuestStage(p))
	rfdVarbit(p, 1868, boolInt(q.goblinState(p)&2 != 0))
}

func (q *recipeForDisaster) setGoblinStage(p *game.Player, value int) {
	if next := p81Attr(p, rfdAttrGoblinStage); value > next {
		p.SetAttribute(rfdAttrGoblinStage, value)
	}
	q.syncGoblinVarbits(p)
}

func (q *recipeForDisaster) dwarfState(p *game.Player) int {
	return p81Attr(p, rfdAttrDwarfState)
}

func (q *recipeForDisaster) dwarfQuestStage(p *game.Player) int {
	if q.quest.IsComplete(p) || q.hasFlag(p, 1) {
		return 60
	}
	state := q.dwarfState(p)
	legacy := 0
	switch {
	case state&0x800 != 0:
		legacy = 50
	case state&0x400 != 0:
		legacy = 40
	case state&0x200 != 0:
		legacy = 30
	case state&7 > 0:
		legacy = 20
	case state != 0:
		legacy = 10
	}
	if saved := p81Attr(p, rfdAttrDwarfStage); saved > legacy {
		return saved
	}
	return legacy
}

func (q *recipeForDisaster) syncDwarfVarbits(p *game.Player) {
	stage := q.dwarfQuestStage(p)
	rfdVarbit(p, 1892, stage)
	rfdVarbit(p, 1891, boolInt(stage >= 20))
	rfdVarbit(p, 1893, q.dwarfState(p)&7)
}

func (q *recipeForDisaster) setDwarfStage(p *game.Player, value int) {
	if next := p81Attr(p, rfdAttrDwarfStage); value > next {
		p.SetAttribute(rfdAttrDwarfStage, value)
	}
	q.syncDwarfVarbits(p)
}

func (q *recipeForDisaster) guideQuestStage(p *game.Player) int {
	if q.quest.IsComplete(p) || q.hasFlag(p, 8) {
		return 5
	}
	state := p81Attr(p, rfdAttrGuideState)
	legacy := 0
	switch {
	case state&7 == 7:
		legacy = 3
	case state != 0:
		legacy = 2
	}
	if saved := p81Attr(p, rfdAttrGuideStage); saved > legacy {
		return saved
	}
	return legacy
}

func (q *recipeForDisaster) syncGuideVarbits(p *game.Player) {
	state := p81Attr(p, rfdAttrGuideState)
	rfdVarbit(p, 1896, q.guideQuestStage(p))
	rfdVarbit(p, 1894, boolInt(state&1 != 0))
	rfdVarbit(p, 1897, boolInt(state&4 != 0))
	rfdVarbit(p, 1898, boolInt(state&2 != 0))
}

func (q *recipeForDisaster) setGuideStage(p *game.Player, value int) {
	if next := p81Attr(p, rfdAttrGuideStage); value > next {
		p.SetAttribute(rfdAttrGuideStage, value)
	}
	q.syncGuideVarbits(p)
}

// rfdDoses parses a "red,orange,brown,yellow" dose
// attribute (Dave's recipe/stew save form).
func rfdDoses(p *game.Player, key string) [4]int {
	var doses [4]int
	text, _ := p.GetAttribute(key).(string)
	for i, part := range strings.Split(text, ",") {
		if i >= 4 {
			break
		}
		doses[i], _ = strconv.Atoi(strings.TrimSpace(part))
	}
	return doses
}

func rfdSetDoses(p *game.Player, key string, doses [4]int) {
	parts := make([]string, 4)
	for i, dose := range doses {
		parts[i] = strconv.Itoa(dose)
	}
	p.SetAttribute(key, strings.Join(parts, ","))
}

func (q *recipeForDisaster) daveQuestStage(p *game.Player) int {
	if q.quest.IsComplete(p) || q.hasFlag(p, 16) {
		return 5
	}
	state := p81Attr(p, rfdAttrDaveState)
	legacy := 0
	switch {
	case state&4 != 0:
		legacy = 4
	case state&2 != 0:
		legacy = 2
	case state&1 != 0:
		legacy = 1
	}
	if saved := p81Attr(p, rfdAttrDaveStage); saved > legacy {
		return saved
	}
	return legacy
}

func (q *recipeForDisaster) syncDaveVarbits(p *game.Player) {
	recipe := rfdDoses(p, rfdAttrDaveRecipe)
	stew := rfdDoses(p, rfdAttrDaveStew)
	rfdVarbit(p, 1878, q.daveQuestStage(p))
	// red, yellow, brown, orange current/target pairs.
	for _, row := range []struct{ index, current, target int }{
		{0, 1879, 1883}, {3, 1880, 1884}, {2, 1881, 1885}, {1, 1882, 1886},
	} {
		rfdVarbit(p, row.current, stew[row.index])
		rfdVarbit(p, row.target, recipe[row.index])
	}
}

func (q *recipeForDisaster) setDaveStage(p *game.Player, value int) {
	if next := p81Attr(p, rfdAttrDaveStage); value > next {
		p.SetAttribute(rfdAttrDaveStage, value)
	}
	q.syncDaveVarbits(p)
}

func (q *recipeForDisaster) skrachState(p *game.Player) int {
	return p81Attr(p, rfdAttrSkrachState)
}

func (q *recipeForDisaster) skrachQuestStage(p *game.Player) int {
	if q.quest.IsComplete(p) || q.hasFlag(p, 32) {
		return 170
	}
	state := q.skrachState(p)
	legacy := 0
	switch {
	case state&16 != 0:
		legacy = 80
	case state&8 != 0:
		legacy = 90
	case state&4 != 0:
		legacy = 60
	case state&2 != 0:
		legacy = 50
	case state&1 != 0:
		legacy = 20
	}
	if saved := p81Attr(p, rfdAttrSkrachStage); saved > legacy {
		return saved
	}
	return legacy
}

func (q *recipeForDisaster) syncSkrachVarbits(p *game.Player) {
	state := q.skrachState(p)
	progress := q.skrachQuestStage(p)
	rfdVarbit(p, 1904, progress)
	rfdVarbit(p, 1905, boolInt(progress >= 10 && progress < 170))
	rfdVarbit(p, 1906, boolInt(state&rfdSkrachTreePushed != 0))
	rfdVarbit(p, 1907, boolInt(state&rfdSkrachArrowFired != 0))
	rfdVarbit(p, rfdVarbitOgreBoat, boolInt(state&1 != 0 || q.hasFlag(p, 32)))
	rfdVarbit(p, 1909, boolInt(state&rfdSkrachFreeRide != 0))
}

func (q *recipeForDisaster) setSkrachStage(p *game.Player, value int) {
	if next := p81Attr(p, rfdAttrSkrachStage); value > next {
		p.SetAttribute(rfdAttrSkrachStage, value)
	}
	q.syncSkrachVarbits(p)
}

func (q *recipeForDisaster) setSkrachBit(p *game.Player, bit int) {
	p.SetAttribute(rfdAttrSkrachState, q.skrachState(p)|bit)
	q.syncSkrachVarbits(p)
}

func (q *recipeForDisaster) amikQuestStage(p *game.Player) int {
	if q.quest.IsComplete(p) || q.hasFlag(p, 64) {
		return 20
	}
	return p81Attr(p, rfdAttrAmikStage)
}

func (q *recipeForDisaster) syncAmikVarbits(p *game.Player) {
	rfdVarbit(p, 1910, q.amikQuestStage(p))
	rfdVarbit(p, 1912, boolInt(p81Flag(p, rfdAttrAmikDragon)))
	rfdVarbit(p, 1913, boolInt(p81Flag(p, rfdAttrAmikChicken)))
}

func (q *recipeForDisaster) setAmikStage(p *game.Player, value int) {
	if next := p81Attr(p, rfdAttrAmikStage); value > next {
		p.SetAttribute(rfdAttrAmikStage, value)
	}
	q.syncAmikVarbits(p)
}

func (q *recipeForDisaster) awoState(p *game.Player) int {
	return p81Attr(p, rfdAttrAwoState)
}

func (q *recipeForDisaster) awoQuestStage(p *game.Player) int {
	if q.quest.IsComplete(p) || q.hasFlag(p, 128) {
		return 50
	}
	legacy := 0
	if q.awoState(p)&48 != 0 {
		legacy = 15
	}
	if saved := p81Attr(p, rfdAttrAwoStage); saved > legacy {
		return saved
	}
	return legacy
}

func (q *recipeForDisaster) syncAwoVarbits(p *game.Player) {
	state := q.awoState(p)
	rfdVarbit(p, 1914, q.awoQuestStage(p))
	rfdVarbit(p, 1915, map[bool]int{true: 10}[state&16 != 0])
	rfdVarbit(p, 1916, map[bool]int{true: 10}[state&32 != 0])
	rfdVarbit(p, 1917, map[bool]int{true: 10}[state&rfdAwoSnakeFound != 0])
	rfdVarbit(p, 1918, map[bool]int{true: 10}[state&rfdAwoRedTree != 0])
}

func (q *recipeForDisaster) setAwoStage(p *game.Player, value int) {
	if next := p81Attr(p, rfdAttrAwoStage); value > next {
		p.SetAttribute(rfdAttrAwoStage, value)
	}
	q.syncAwoVarbits(p)
}

// rfdMainQuestValue maps the saved stage to the wire
// value (mainQuestValue).
func (q *recipeForDisaster) mainQuestValue(stage int, p *game.Player) int {
	if stage != rfdStageOpening {
		return stage
	}
	if p != nil && p81Flag(p, rfdAttrFeastPending) {
		return 2
	}
	if p != nil && q.flags(p) == rfdAllRescues {
		return 4
	}
	return 3
}

func (q *recipeForDisaster) rescueStage(p *game.Player, flag int) int {
	switch flag {
	case 1:
		return q.dwarfQuestStage(p)
	case 2:
		return q.goblinQuestStage(p)
	case 4:
		return q.pirateQuestStage(p)
	case 8:
		return q.guideQuestStage(p)
	case 16:
		return q.daveQuestStage(p)
	case 32:
		return q.skrachQuestStage(p)
	case 64:
		return q.amikQuestStage(p)
	case 128:
		return q.awoQuestStage(p)
	}
	return 0
}

func (q *recipeForDisaster) syncRescueVarbits(p *game.Player) {
	rfdVarbit(p, rfdMainVarbit, q.mainQuestValue(q.stage(p), p))
	q.syncDwarfVarbits(p)
	q.syncGoblinVarbits(p)
	q.syncDaveVarbits(p)
	q.syncGuideVarbits(p)
	q.syncPirateVarbits(p)
	q.syncSkrachVarbits(p)
	q.syncAmikVarbits(p)
	q.syncAwoVarbits(p)
	completedRescues := 0
	for flag, row := range rfdRescueVarbits {
		if q.rescueStage(p, flag) >= row[1] {
			completedRescues++
		}
	}
	main := q.mainQuestValue(q.stage(p), p)
	count := completedRescues
	if main >= 2 {
		count++
	}
	if main >= rfdStageComplete {
		count++
	}
	rfdVarbit(p, rfdVBSubquests, count)
}

// ---- requirements ----

func (q *recipeForDisaster) hasKharaziAccess(p *game.Player) bool {
	for _, key := range []string{
		"family_crest", "heroes_quest", "lost_city", "merlins_crystal",
		"shield_of_arrav", "dragon_slayer_i", "shilo_village",
		"jungle_potion", "druidic_ritual", "underground_pass",
		"biohazard", "plague_city", "waterfall_quest",
	} {
		if !q.questComplete(p, key) {
			return false
		}
	}
	return k132aQuestStage(q.rt, p, "legends_quest") >= 5
}

func (q *recipeForDisaster) rescueRequirement(p *game.Player, flag int) bool {
	all := func(keys ...string) bool {
		for _, key := range keys {
			if !q.questComplete(p, key) {
				return false
			}
		}
		return true
	}
	switch flag {
	case 1:
		return q.questComplete(p, "fishing_contest")
	case 2:
		return q.questComplete(p, "goblin_diplomacy")
	case 4:
		return rfdLevel(p, game.SkillCooking) >= 31
	case 8:
		return rfdLevel(p, game.SkillCooking) >= 40 && all(
			"big_chompy_bird_hunting", "biohazard", "demon_slayer",
			"murder_mystery", "nature_spirit", "witchs_house")
	case 16:
		return rfdLevel(p, game.SkillCooking) >= 25 &&
			all("gertrudes_cat", "shadow_of_the_storm")
	case 32:
		return rfdLevel(p, game.SkillCooking) >= 41 &&
			rfdLevel(p, game.SkillFiremaking) >= 20 &&
			q.questComplete(p, "big_chompy_bird_hunting")
	case 64:
		return p81Attr(p, questPointsAttribute) >= 107 && q.hasKharaziAccess(p)
	case 128:
		return rfdLevel(p, game.SkillCooking) >= 70 &&
			rfdLevel(p, game.SkillAgility) >= 48 &&
			q.questComplete(p, "monkey_madness_i")
	}
	return true
}

func rfdRescueRequirementText(flag int) string {
	switch flag {
	case 1:
		return "You need to complete Fishing Contest before helping the Mountain Dwarf."
	case 2:
		return "You need to complete Goblin Diplomacy before helping the goblin generals."
	case 4:
		return "You need level 31 Cooking before helping Pirate Pete."
	case 8:
		return "You need level 40 Cooking, Big Chompy Bird Hunting, Biohazard, Demon Slayer, Murder Mystery, Nature Spirit and Witch's House before helping the Lumbridge Guide."
	case 16:
		return "You need level 25 Cooking, Gertrude's Cat and Shadow of the Storm before helping Evil Dave."
	case 32:
		return "You need level 41 Cooking, level 20 Firemaking and completion of Big Chompy Bird Hunting before helping Skrach."
	case 64:
		return "You need 107 quest points, the Legends' Quest prerequisites and access to the Kharazi Jungle before helping Sir Amik."
	case 128:
		return "You need level 70 Cooking, level 48 Agility and Monkey Madness I before helping King Awowogei."
	}
	return ""
}

func (q *recipeForDisaster) meetsOpeningRequirements(p *game.Player) bool {
	return q.questComplete(p, "cooks_assistant") &&
		rfdLevel(p, game.SkillCooking) >= 10
}

func (q *recipeForDisaster) canBeginFinale(p *game.Player) bool {
	return q.stage(p) >= rfdStageOpening && q.flags(p) == rfdAllRescues &&
		p81Attr(p, questPointsAttribute) >= 175 &&
		q.questComplete(p, "desert_treasure_i") &&
		q.questComplete(p, "horror_from_the_deep") &&
		!q.quest.IsComplete(p)
}

// recoverOpeningFeast restores the feast for opening-only
// saves that never recorded it.
func (q *recipeForDisaster) recoverOpeningFeast(p *game.Player) bool {
	if q.stage(p) != rfdStageOpening || q.quest.IsComplete(p) ||
		p81Flag(p, rfdAttrFeastSeen) || p81Flag(p, rfdAttrFeastPending) ||
		q.flags(p) != 0 {
		return false
	}
	for _, flag := range []int{1, 2, 4, 8, 16, 32, 64, 128} {
		if q.rescueStage(p, flag) > 0 {
			return false
		}
	}
	for _, key := range []string{
		rfdAttrPirateState, rfdAttrGoblinState, rfdAttrDwarfState,
		rfdAttrGuideState, rfdAttrDaveState, rfdAttrSkrachState,
		rfdAttrAmikState, rfdAttrAwoState, rfdAttrPirateHides,
		rfdAttrDaveRecipe, rfdAttrDaveStew, rfdAttrAmikBriefed,
		rfdAttrCulinarWave,
	} {
		if value := p.GetAttribute(key); value != nil && value != false &&
			value != 0 && value != "" {
			return false
		}
	}
	for _, key := range []string{
		rfdAttrPirateDive, rfdAttrAmikDragon, rfdAttrAmikChicken,
		rfdAttrCulinarDone,
	} {
		if p81Flag(p, key) {
			return false
		}
	}
	p.SetAttribute(rfdAttrFeastPending, true)
	return true
}

// ---- points, completion, council ----

func (q *recipeForDisaster) awardPoint(p *game.Player) {
	points := p81Attr(p, questPointsAttribute) + 1
	p.SetAttribute(questPointsAttribute, points)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarp(questPointsVarp, points)
	}
	q.rt.refreshQuestList(p, false)
}

func (q *recipeForDisaster) completed(p *game.Player, flag int) bool {
	if q.hasFlag(p, flag) {
		return false
	}
	q.setFlag(p, flag)
	q.syncRescueVarbits(p)
	q.awardPoint(p)
	q.spawnCouncil(p)
	return true
}

// rfdObjectSender is the per-player loc surface for the
// frozen room, in the real session's shapes.
type rfdObjectSender interface {
	SendObject(id, x, y, z, typ, face int)
	SendObjectRemoval(x, y, z, typ, face int)
}

var rfdFrozenLocNames = []string{
	"100_bubble3", "100_bubbleb3", "hundred_portal_door1",
	"hundred_portal_door2", "hundred_portal_door3", "100_rings_froze",
}

// showFrozenRoom registers the cache's frozen-room locs
// (source copy y5316-5331) 24 tiles north, owner-only.
func (q *recipeForDisaster) showFrozenRoom(p *game.Player) {
	if _, ok := q.frozen[p]; ok {
		return
	}
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	ids := map[int]bool{}
	for _, name := range rfdFrozenLocNames {
		if id, ok := q.rt.gamevalID("loc", name); ok {
			ids[id] = true
		}
	}
	if len(ids) == 0 {
		return
	}
	var placed []plugins.GameObject
	for x := 1860; x <= 1867; x++ {
		for y := 5316; y <= 5331; y++ {
			for _, object := range manager.MapObjectsAt(game.Location{X: x, Y: y, Z: 0}) {
				if object == nil || !ids[object.ID()] {
					continue
				}
				loc := game.Location{X: x, Y: y + 24, Z: 0}
				copy := game.NewGameObject(object.ID(), loc,
					object.Type(), object.Face(), nil).SetOwner(p)
				manager.Register(copy, true)
				placed = append(placed, copy)
			}
		}
	}
	q.frozen[p] = placed
}

func (q *recipeForDisaster) hideFrozenRoom(p *game.Player) {
	placed, ok := q.frozen[p]
	if !ok {
		return
	}
	delete(q.frozen, p)
	if manager := q.api.GetObjectManager(); manager != nil {
		for _, object := range placed {
			manager.Deregister(object, true)
		}
	}
}

func (q *recipeForDisaster) spawnCouncil(p *game.Player) {
	if q.stage(p) < rfdStageOpening || q.quest.IsComplete(p) ||
		p81Flag(p, rfdAttrFeastPending) || q.feasts[p] != nil {
		q.hideFrozenRoom(p)
		return
	}
	if rfdInZone(p, rfdDining) {
		q.showFrozenRoom(p)
	} else {
		q.hideFrozenRoom(p)
	}
	type spawn struct{ id, x, y int }
	var spawns []spawn
	for _, entry := range rfdCouncilSpawns {
		spawns = append(spawns, spawn{entry.id, entry.x, entry.y})
	}
	spawns = append(spawns, spawn{rfdNpcCulinar2, rfdFeastHead.X, rfdFeastHead.Y})
	var wanted []spawn
	for _, entry := range spawns {
		rescue := q.rescueByNPC(entry.id)
		if rescue == nil || !q.hasFlag(p, rescue.flag) {
			wanted = append(wanted, entry)
		}
	}
	existing := q.council[p]
	if len(existing) == len(wanted) {
		alive := true
		for _, npc := range existing {
			if npc == nil || !npc.IsRegistered() {
				alive = false
			}
		}
		if alive {
			return
		}
	}
	for _, npc := range existing {
		if npc != nil {
			q.api.RemoveNpc(npc)
		}
	}
	var placed []*game.NPC
	for _, entry := range wanted {
		npc := p81SpawnOwner(q.api, entry.id,
			game.Location{X: entry.x, Y: entry.y, Z: 0}, p)
		if npc != nil {
			placed = append(placed, npc)
		}
	}
	q.council[p] = placed
}

func (q *recipeForDisaster) clearCouncil(p *game.Player) {
	for _, npc := range q.council[p] {
		if npc != nil {
			q.api.RemoveNpc(npc)
		}
	}
	delete(q.council, p)
}

func (q *recipeForDisaster) rescueByNPC(npcID int) *rfdRescue {
	for i := range rfdRescues {
		if rfdContains(rfdRescues[i].ids, npcID) {
			return &rfdRescues[i]
		}
	}
	return nil
}

func (q *recipeForDisaster) rescueByFlag(flag int) *rfdRescue {
	for i := range rfdRescues {
		if rfdRescues[i].flag == flag {
			return &rfdRescues[i]
		}
	}
	return nil
}

// ---- dialogue variant / condition ----

func rfdPagePresent(pages []plugins.NpcDialoguePage, page string) bool {
	for _, entry := range pages {
		if entry.Page == page {
			return true
		}
	}
	return false
}

func (q *recipeForDisaster) atShadowUzerDave(p *game.Player) bool {
	loc := p.Location()
	return (loc.Z == 0 || loc.Z == 2) &&
		loc.X >= 2700 && loc.X <= 2745 && loc.Y >= 4875 && loc.Y <= 4925
}

func (q *recipeForDisaster) goblinCookVariant(p *game.Player) string {
	if q.goblinState(p)&2 != 0 {
		if q.goblinState(p)&rfdGoblinSlopReceived != 0 {
			return "finishing-up-talking-to-the-burnt-goblin-cook-after-receiving-the-slop-of-compromise"
		}
		if q.goblinQuestStage(p) < 30 {
			return "discovering-the-recipe-talking-to-the-burnt-goblin-cook"
		}
		if rfdHas(p, rfdItemDyedOrange, 1) && rfdHas(p, rfdItemSoggyBread, 1) &&
			rfdHas(p, rfdItemSpicyMaggots, 1) {
			return "finishing-up-talking-to-the-burnt-goblin-cook-with-all-three-ingredients-in-inventory"
		}
		return "discovering-the-recipe-talking-to-the-burnt-goblin-cook-again"
	}
	if rfdHas(p, rfdItemCharcoal, 1) {
		return "asking-around-goblin-village-talking-to-the-goblin-cook-again-with-charcoal-in-inventory"
	}
	return "asking-around-goblin-village-talking-to-the-goblin-cook"
}

func (q *recipeForDisaster) dwarfNpcVariant(p *game.Player, npcID int) string {
	state := q.dwarfState(p)
	if rfdOldDwarfIDs[npcID] && state == 0 && !rfdHas(p, rfdItemAsgoldianAle, 1) {
		return "below-white-wolf-mountain-talking-to-an-old-dwarf"
	}
	if name, ok := map[int]string{
		rfdNpcEmily: "emily", rfdNpcKaylee: "kaylee",
		rfdNpcTina: "tina", rfdNpcTina2: "tina",
	}[npcID]; ok {
		variant := "the-golden-nectar-talking-to-" + name
		if state&16 != 0 {
			variant += "-again"
		}
		return variant
	}
	ales := state & 7
	switch {
	case state&0x800 != 0:
		return "getting-the-recipe-talking-to-rohak-after-he-has-made-the-rock-cake"
	case state&0x400 != 0:
		return "getting-the-recipe-talking-to-rohak-again"
	case state&0x200 != 0:
		return "getting-the-recipe-talking-to-a-sober-rohak"
	case ales >= 4:
		return "getting-the-recipe-talking-to-rohak-again-once-he-is-sufficiently-drunk"
	case rfdHas(p, rfdItemAsgoldianAle, 1):
		switch ales {
		case 0:
			return "getting-the-recipe-talking-to-rohak-with-asgoldian-ale-in-inventory"
		case 1:
			return "getting-the-recipe-talking-to-rohak-with-a-second-asgoldian-ale-in-inventory"
		case 2:
			return "getting-the-recipe-talking-to-rohak-with-a-third-asgoldian-ale-in-inventory"
		case 3:
			return "getting-the-recipe-talking-to-rohak-with-a-fourth-asgoldian-ale-in-inventory"
		}
	}
	return "below-white-wolf-mountain-talking-to-rohak-again"
}

func (q *recipeForDisaster) selectVariant(
	ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || len(ctx.Pages) == 0 {
		return nil
	}
	p, npcID, pages := ctx.Player, ctx.NpcID, ctx.Pages
	amik := q.rescueByFlag(64)
	if rfdWiseOldMan[npcID] && q.stage(p) >= rfdStageOpening &&
		!q.hasFlag(p, 64) && p81Attr(p, rfdAttrAmikState) == 1 &&
		p81Attr(p, rfdAttrAmikBriefed) != 1 && rfdPagePresent(pages, amik.page) {
		return p81Variant(amik.page, "finding-the-lair-talking-to-the-wise-old-man")
	}
	if rfdCookIDs[npcID] && rfdPagePresent(pages, rfdPage) {
		if q.recoverOpeningFeast(p) {
			q.syncRescueVarbits(p)
		}
		if q.pirateState(p)&16 != 0 && rfdPagePresent(pages, rfdRescues[2].page) {
			return p81Variant(rfdRescues[2].page, "finishing-up-talking-to-the-cook")
		}
		if q.stage(p) == 0 && q.questComplete(p, "cooks_assistant") {
			return p81Variant(rfdPage, "starting-out")
		}
		if q.stage(p) == rfdStageStarted {
			all := rfdHas(p, rfdItemEyeOfNewt, 1) &&
				rfdHas(p, rfdItemGreenmansAle, 1) &&
				rfdHas(p, rfdItemRottenTomato, 1) &&
				rfdHas(p, rfdItemDirtyBlast, 1)
			if all {
				return p81Variant(rfdPage,
					"d-j-vu-talking-to-the-cook-with-all-of-the-ingredients")
			}
			return p81Variant(rfdPage,
				"d-j-vu-talking-to-the-cook-without-all-of-the-ingredients")
		}
		if q.stage(p) >= rfdStageOpening && !q.quest.IsComplete(p) {
			if p81Flag(p, rfdAttrFeastPending) {
				return p81Variant(rfdPage, "d-j-vu-talking-to-the-cook-again")
			}
			return p81Variant(rfdPage, "recipe-for-success")
		}
	}
	if rfdBanquetArisIDs[npcID] {
		if q.canBeginFinale(p) && rfdPagePresent(pages, rfdFinalPage) {
			if p81Attr(p, rfdAttrCulinarWave) == -1 {
				return p81Variant(rfdFinalPage, "starting-off-talking-to-aris-again")
			}
			return p81Variant(rfdFinalPage, "starting-off")
		}
		if q.stage(p) >= rfdStageOpening {
			for i := range rfdRescues {
				rescue := &rfdRescues[i]
				if !q.hasFlag(p, rescue.flag) && rfdPagePresent(pages, rescue.page) {
					return p81Variant(rescue.page, rescue.variant)
				}
			}
		}
		if rfdPagePresent(pages, rfdPage) && q.stage(p) < rfdStageOpening {
			return p81Variant(rfdPage, "chef-surprise-talking-to-aris")
		}
	}
	if rfdDwarfNPCs[npcID] && q.stage(p) >= rfdStageOpening &&
		!q.hasFlag(p, 1) && rfdPagePresent(pages, rfdRescues[0].page) {
		return p81Variant(rfdRescues[0].page, q.dwarfNpcVariant(p, npcID))
	}
	if rfdDorisIDs[npcID] && rfdPagePresent(pages, rfdRescues[4].page) {
		if p81Attr(p, rfdAttrDaveState)&2 != 0 {
			return p81Variant(rfdRescues[4].page,
				"getting-the-recipe-from-doris-talking-to-doris-again")
		}
		return p81Variant(rfdRescues[4].page, "talking-to-doris")
	}
	if rfdEvilDaveIDs[npcID] && !q.atShadowUzerDave(p) &&
		rfdPagePresent(pages, rfdRescues[4].page) {
		if p81Attr(p, rfdAttrDaveState)&1 != 0 {
			return p81Variant(rfdRescues[4].page,
				"talking-to-evil-dave-talking-to-evil-dave-again-after-getting-him-to-tell-you-what-he-ate")
		}
		return p81Variant(rfdRescues[4].page, "talking-to-evil-dave")
	}
	if npcID == rfdNpcMurphy && rfdPagePresent(pages, rfdRescues[2].page) {
		state := q.pirateState(p)
		variant := "asking-about-giant-crabs-talking-to-murphy"
		if state&2 != 0 {
			variant = "asking-about-giant-crabs-talking-to-murphy-again-again"
		} else if state&1 != 0 {
			variant = "asking-about-giant-crabs-talking-to-murphy-again"
		}
		return p81Variant(rfdRescues[2].page, variant)
	}
	if rfdGoblinCookIDs[npcID] && rfdPagePresent(pages, rfdRescues[1].page) {
		return p81Variant(rfdRescues[1].page, q.goblinCookVariant(p))
	}
	if rfdNungIDs[npcID] && rfdPagePresent(pages, rfdRescues[2].page) {
		hides := p81Attr(p, rfdAttrPirateHides)
		switch {
		case hides >= 5 && rfdHas(p, rfdItemNeedle, 1) &&
			rfdHas(p, rfdItemBronzeWire, 3):
			return p81Variant(rfdRescues[2].page,
				"underwater-talking-to-nung-with-the-wire-and-needle")
		case rfdHas(p, rfdItemMudskipperHide, 1):
			return p81Variant(rfdRescues[2].page,
				"underwater-bringing-nung-the-mudskipper-hides")
		case hides >= 5:
			return p81Variant(rfdRescues[2].page, "underwater-talking-to-nung-again-2")
		default:
			return p81Variant(rfdRescues[2].page, "underwater-talking-to-nung")
		}
	}
	if rescue := q.rescueByNPC(npcID); rescue != nil &&
		rfdInZone(p, rfdDining) && q.stage(p) >= rfdStageOpening &&
		rfdPagePresent(pages, rescue.page) {
		if !q.hasFlag(p, rescue.flag) {
			if rescue.flag == 8 && rfdHas(p, rfdItemCakeOfGuidance, 1) {
				return p81Variant(rescue.page,
					"finishing-up-inspecting-the-lumbridge-guide-after-baking-the-cake")
			}
			return p81Variant(rescue.page, rescue.variant)
		}
		return p81Variant(rescue.page, "starting-out-talking-to-the-cook")
	}
	if rfdFinalNPCIDs[npcID] && q.stage(p) >= rfdStageOpening &&
		rfdPagePresent(pages, rfdFinalPage) {
		return p81Variant(rfdFinalPage,
			"facing-the-culinaromancer-fighting-agrith-na-na")
	}
	return nil
}

var rfdFinalWaves = []int{
	rfdNpcAgrithNaNa, rfdNpcFlambeed, rfdNpcKaramel,
	rfdNpcDessourt, rfdNpcMother, rfdNpcCulinar9,
}

var rfdMotherColours = []struct {
	id     int
	colour string
	style  string
}{
	{4884, "white", "air"}, {4885, "blue", "water"},
	{4886, "orange", "melee"}, {4887, "brown", "earth"},
	{4888, "red", "fire"}, {4889, "green", "ranged"},
}

var rfdFinalNPCIDs = func() map[int]bool {
	ids := map[int]bool{}
	for _, id := range rfdFinalWaves {
		ids[id] = true
	}
	for _, colour := range rfdMotherColours {
		ids[colour.id] = true
	}
	return ids
}()

// rfdMotherSpells: elemental spell ids per style, as
// upstream's CombatSpells spellId() values (collisions
// included).
var rfdMotherSpells = map[string]map[int]bool{
	"air":   {1152: true, 1161: true, 1172: true, 1185: true, 21876: true},
	"water": {1156: true, 1163: true, 1175: true, 1185: true, 21877: true},
	"earth": {1156: true, 1166: true, 1177: true, 1188: true, 21878: true},
	"fire":  {1158: true, 1169: true, 1181: true, 1189: true, 21879: true},
}

func (q *recipeForDisaster) answerCondition(
	event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p, npcID, stepID := event.Player, event.NpcID, event.StepID
	value := strings.ToLower(event.Text)
	ownPage := false
	cookPage := false
	for _, entry := range event.Pages {
		if strings.HasPrefix(entry.Page, "Recipe for Disaster") {
			ownPage = true
		}
		if entry.Page == "Cook (Lumbridge)" {
			cookPage = true
		}
	}
	// The castle Cook's shared menu is the only non-RFD
	// page RFD answers.
	ownCondition := ownPage || (rfdCookIDs[npcID] && cookPage)
	if rfdOgreBoatIDs[npcID] {
		chompies := []int{2876, 2877, 2878, 2879, 7228, 7229, 17955, 18914}
		herbs := []int{1526, 15229, 1534, 15233}
		chompyCount, herbCount := 0, 0
		for _, id := range chompies {
			chompyCount += p.Inventory().GetAmount(id)
		}
		for _, id := range herbs {
			herbCount += p.Inventory().GetAmount(id)
		}
		switch {
		case stepID == "n8xiFU" || strings.Contains(value, "does not have two chompies"):
			return p81Answer(chompyCount < 2)
		case stepID == "OFh9AH" || strings.Contains(value, "carrying any karamjan rum"):
			for _, id := range []int{431, 3164, 3165, 16654, 17264, 17265} {
				if rfdHas(p, id, 1) {
					return p81Answer(true)
				}
			}
			return p81Answer(false)
		case stepID == "jx9b44" || strings.Contains(value, "does not have two snake weed"):
			return p81Answer(herbCount < 2)
		case stepID == "7ke2SD" || stepID == "SN91cd" ||
			strings.Contains(value, "has sufficient payment"):
			if npcID == 6261 || npcID == 4858 {
				return p81Answer(herbCount >= 2)
			}
			return p81Answer(chompyCount >= 2)
		}
	}
	if npcID == rfdNpcKklik && strings.Contains(value, "holding the brulee") {
		return p81Answer(rfdHas(p, rfdItemBrulee3, 1))
	}
	if npcID == rfdNpcKklik && strings.Contains(value, "not wearing ice gloves") {
		return p81Answer(rfdEquippedID(p, game.HandsSlot) != rfdItemIceGloves)
	}
	if npcID == rfdNpcKklik &&
		strings.Contains(value, "wearing an anti-dragon shield") {
		return p81Answer(rfdEquippedID(p, game.ShieldSlot) == rfdItemAntiDragon)
	}
	if ownCondition && strings.Contains(value, "free-to-play world") {
		return p81Answer(false)
	}
	if ownCondition && strings.Contains(value, "members' world") {
		return p81Answer(true)
	}
	if ownPage && stepID == "2hoQn_" {
		return p81Answer(!q.questComplete(p, "beneath_cursed_sands"))
	}
	if ownPage && stepID == "thzrOu" {
		return p81Answer(q.questComplete(p, "beneath_cursed_sands"))
	}
	if ownCondition && (strings.Contains(value, "does not meet the requirements") ||
		strings.Contains(value, "doesn't meet the requirements")) {
		return p81Answer(!q.meetsOpeningRequirements(p))
	}
	if ownPage && strings.Contains(value, "still has all the ingredients") {
		return p81Answer(rfdHas(p, rfdItemEnchantedEgg, 1) &&
			rfdHas(p, rfdItemEnchantedMilk, 1) &&
			rfdHas(p, rfdItemEnchantedFlour, 1))
	}
	if ownPage && strings.Contains(value, "lost the enchanted egg") {
		return p81Answer(p81Attr(p, rfdAttrGuideState)&1 != 0 &&
			!rfdHas(p, rfdItemEnchantedEgg, 1))
	}
	if ownPage && strings.Contains(value, "lost the enchanted flour") {
		return p81Answer(p81Attr(p, rfdAttrGuideState)&4 != 0 &&
			!rfdHas(p, rfdItemEnchantedFlour, 1))
	}
	if ownPage && strings.Contains(value, "lost the enchanted milk") {
		return p81Answer(p81Attr(p, rfdAttrGuideState)&2 != 0 &&
			!rfdHas(p, rfdItemEnchantedMilk, 1))
	}
	if ownPage && strings.Contains(value, "still has the slop of compromise") {
		return p81Answer(rfdHas(p, rfdItemSlop, 1))
	}
	if ownPage && strings.Contains(value, "lost the slop of compromise") {
		return p81Answer(!rfdHas(p, rfdItemSlop, 1))
	}
	if (ownCondition && strings.Contains(value, "meets the requirements")) ||
		(rfdCookIDs[npcID] &&
			strings.Contains(value, "has completed cook's assistant")) {
		return p81Answer(q.meetsOpeningRequirements(p))
	}
	ingredients := []int{
		rfdItemEyeOfNewt, rfdItemGreenmansAle,
		rfdItemRottenTomato, rfdItemDirtyBlast,
	}
	count := 0
	for _, id := range ingredients {
		if rfdHas(p, id, 1) {
			count++
		}
	}
	onlyMissing := func(missing int) bool {
		if rfdHas(p, missing, 1) {
			return false
		}
		for _, id := range ingredients {
			if id != missing && !rfdHas(p, id, 1) {
				return false
			}
		}
		return true
	}
	switch stepID {
	case "v58oc_":
		return p81Answer(count == 0)
	case "UHRblb":
		return p81Answer(count > 0 && count < 4)
	case "1obKVD":
		return p81Answer(count == 1)
	case "XWxiAx":
		return p81Answer(count == 2)
	case "V02anF":
		return p81Answer(onlyMissing(rfdItemEyeOfNewt))
	case "ciFlfn":
		return p81Answer(onlyMissing(rfdItemRottenTomato))
	case "mejHA0":
		return p81Answer(onlyMissing(rfdItemGreenmansAle))
	case "5Ks1A9":
		return p81Answer(onlyMissing(rfdItemDirtyBlast))
	}
	if stepID == "2hAlI1" || stepID == "0EUWB6" ||
		(ownPage && strings.Contains(value, "has a full inventory")) {
		return p81Answer(!rfdHasSpace(p))
	}
	if ownPage && strings.Contains(value, "doesn't have a fishbowl") {
		return p81Answer(!rfdHas(p, rfdItemFishbowl, 1))
	}
	if ownPage && strings.Contains(value, "has a fishbowl") {
		return p81Answer(rfdHas(p, rfdItemFishbowl, 1))
	}
	if ownPage && strings.Contains(value, "lost their diving helmet") {
		return p81Answer(!rfdHasOrEquipped(p, rfdItemFishbowlHelm, game.HeadSlot))
	}
	if ownPage && strings.Contains(value, "lost their diving apparatus") {
		return p81Answer(!rfdHasOrEquipped(p, rfdItemDivingApp, game.CapeSlot))
	}
	if ownPage && strings.Contains(value, "all their equipment") {
		return p81Answer(
			rfdHasOrEquipped(p, rfdItemFishbowlHelm, game.HeadSlot) &&
				rfdHasOrEquipped(p, rfdItemDivingApp, game.CapeSlot))
	}
	if ownPage && strings.Contains(value, "doesn't have the diving equipment on") {
		return p81Answer(
			rfdEquippedID(p, game.HeadSlot) != rfdItemFishbowlHelm ||
				rfdEquippedID(p, game.CapeSlot) != rfdItemDivingApp)
	}
	switch stepID {
	case "bPnGSr":
		return p81Answer(rfdFollower(p) != nil && !q.followerIsCat(p))
	case "V2XqCw":
		return p81Answer(rfdFollower(p) != nil && q.followerIsCat(p))
	case "gnpYPb":
		return p81Answer(rfdHasPetCarried(p))
	}
	if ownPage && strings.Contains(value, "weighs more than 27kg") {
		return p81Answer(p.CarriedWeightGrams() >= 28000)
	}
	if ownPage && strings.Contains(value, "properly equipped") {
		return p81Answer(
			rfdEquippedID(p, game.HeadSlot) == rfdItemFishbowlHelm &&
				rfdEquippedID(p, game.CapeSlot) == rfdItemDivingApp &&
				p.CarriedWeightGrams() < 28000)
	}
	if rfdDwarfNPCs[npcID] {
		items := []int{
			rfdItemBowlOfWater, rfdItemEgg, rfdItemPotOfFlour, rfdItemBucketOfMilk,
		}
		held := 0
		for _, id := range items {
			if rfdHas(p, id, 1) {
				held++
			}
		}
		switch {
		case strings.Contains(value, "has none of the items"):
			return p81Answer(held == 0)
		case strings.Contains(value, "only has some of the items"):
			return p81Answer(held > 0 && held < len(items))
		case strings.Contains(value, "has all the items"):
			return p81Answer(held == len(items))
		case strings.Contains(value, "doesn't have enough money"):
			return p81Answer(!rfdHas(p, rfdItemCoins, 100))
		case strings.Contains(value, "has enough money"):
			return p81Answer(rfdHas(p, rfdItemCoins, 100))
		}
	}
	switch stepID {
	case "WmehZl", "WVCcz4":
		return p81Answer(p.Inventory().GetAmount(rfdItemRock7) < 5)
	case "-Rkyte", "DiCCHX":
		return p81Answer(p.Inventory().GetAmount(rfdItemRock7) >= 5)
	case "C6CK1v":
		return p81Answer(p81Attr(p, rfdAttrPirateHides) < 5)
	case "UGb69y":
		return p81Answer(p81Attr(p, rfdAttrPirateHides) >= 5)
	case "EqX7Md":
		return p81Answer(q.pirateState(p)&8 == 0 ||
			p.Inventory().GetAmount(rfdItemRock7) < 5)
	}
	if rfdDwarfNPCs[npcID] {
		ring := rfdEquippedID(p, game.RingSlot) == rfdItemRingOfCharos
		switch {
		case strings.Contains(value,
			"does not have a chocolate bar or a plain pizza"):
			return p81Answer(!rfdHas(p, rfdItemChocolateBar, 1) &&
				!rfdHas(p, rfdItemPlainPizza, 1))
		case strings.Contains(value, "has a chocolate bar"):
			return p81Answer(rfdHas(p, rfdItemChocolateBar, 1))
		case strings.Contains(value, "has a plain pizza"):
			return p81Answer(rfdHas(p, rfdItemPlainPizza, 1))
		case stepID == "Q7t6lW":
			return p81Answer(!rfdHas(p, rfdItemCoins, 50))
		case stepID == "w7YUwx":
			return p81Answer(rfdHas(p, rfdItemCoins, 50))
		case stepID == "1bnxLR":
			return p81Answer(!rfdHas(p, rfdItemCoins, 100))
		case stepID == "tkGHyl":
			return p81Answer(rfdHas(p, rfdItemCoins, 100))
		case stepID == "3_RhO9":
			return p81Answer(!rfdHas(p, rfdItemCoins, 200))
		case stepID == "YI4hrK":
			return p81Answer(rfdHas(p, rfdItemCoins, 200) && !ring)
		case stepID == "_2PKzo":
			return p81Answer(rfdHas(p, rfdItemCoins, 150) && ring)
		case strings.Contains(value, "does not have enough money"):
			return p81Answer(!rfdHas(p, rfdItemCoins, 200))
		case strings.Contains(value,
			"has enough money and does not have the ring of charos"):
			return p81Answer(rfdHas(p, rfdItemCoins, 200) && !ring)
		case strings.Contains(value, "has enough money and the ring of charos"):
			return p81Answer(rfdHas(p, rfdItemCoins, 150) && ring)
		case strings.Contains(value, "has enough money"):
			return p81Answer(rfdHas(p, rfdItemCoins, 200))
		}
	}
	return nil
}

// ---- hook / choices / milestone lines ----

func (q *recipeForDisaster) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !rfdCookIDs[event.NPCID] || event.Hook != rfdStartHook ||
		q.stage(event.Player) != 0 {
		return
	}
	q.quest.SetStage(event.Player, rfdStageStarted)
	p81Give(event.Player, rfdItemCoins, 100)
}

func (q *recipeForDisaster) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	// Pirate Pete: Murphy's quest topic.
	if rfdMurphyIDs[event.NPCID] &&
		event.Option == "Talk about Recipe for Disaster." {
		q.setPirateState(p, q.pirateState(p)|1)
		q.setPirateStage(p, 10)
	}
	// Skrach: Aris, Rantz and the ogre boat.
	if q.stage(p) >= rfdStageOpening && !q.hasFlag(p, 32) {
		switch {
		case rfdBanquetArisIDs[event.NPCID] &&
			event.Option == "Oh Ok then, I guess I'll talk to Rantz.":
			q.setSkrachStage(p, 10)
		case rfdRantzIDs[event.NPCID] && event.Option == "Ok, I'll do it.":
			q.setSkrachBit(p, 1)
			q.setSkrachStage(p, 20)
			rfdVarbit(p, rfdVarbitOgreBoat, 1)
		case rfdOgreBoatIDs[event.NPCID] &&
			event.Option == "Yes please, I'll get a lift back with you.":
			q.setSkrachBit(p, rfdSkrachFreeRide)
			q.setSkrachStage(p, 90)
		}
	}
	// Dwarf: the bartenders' ale shop.
	if (event.NPCID == rfdNpcEmily || event.NPCID == rfdNpcKaylee ||
		event.NPCID == rfdNpcTina || event.NPCID == rfdNpcTina2) &&
		event.Option == "What ales are you serving?" {
		event.End = true
		if core := q.api.Core(); core != nil && core.ShopManager() != nil {
			core.ShopManager().Open(p, 1301, true)
		}
	}
	// Amik: the Wise Old Man briefing.
	if q.womActive[p] && rfdWiseOldMan[event.NPCID] {
		if event.Option == "Is there anything I can do for you?" {
			q.womPending[p] = true
		} else {
			delete(q.womPending, p)
		}
	}
}

func rfdLinePagesHave(event *game.NpcDialogueLineEvent, page, variant string) bool {
	for _, entry := range event.Pages {
		if entry.Page != page {
			continue
		}
		if variant == "" {
			return true
		}
		for _, candidate := range entry.Variants {
			if candidate == variant {
				return true
			}
		}
	}
	return false
}

// handleLine carries every milestone-line handler plus
// the flambe, Murphy gear, WOM briefing and feast lines.
func (q *recipeForDisaster) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, text := event.Player, event.NPCID, event.Text
	q.feastLine(event)
	// Flambeed brulee: K'klik agrees while ice gloves worn.
	if npcID == rfdNpcKklik && text == "Sure, that's easy." &&
		rfdEquippedID(p, game.HandsSlot) == rfdItemIceGloves {
		event.After = func() {
			if q.stage(p) >= rfdStageOpening &&
				rfdHas(p, rfdItemDragonToken, 1) && rfdHas(p, rfdItemBrulee3, 1) {
				q.finishFlambe(p)
			}
		}
	}
	if q.stage(p) < rfdStageOpening {
		return
	}
	// Pirate milestones.
	if rfdMurphyIDs[npcID] && !q.hasFlag(p, 4) &&
		strings.Contains(text,
			"In the meantime I'll wait, and if you want me to take you diving I'll be ready.") {
		q.setPirateStage(p, 20)
	}
	if rfdNungIDs[npcID] && !q.hasFlag(p, 4) &&
		strings.Contains(text,
			"You's gotta go up to da topsies, and your gotta get a needly-thing and some wirey stuff.") {
		q.setPirateStage(p, 70)
	}
	// Murphy replacement diving gear.
	if npcID == rfdNpcMurphy && rfdLinePagesHave(event, rfdRescues[2].page, "") {
		helmet := text ==
			"Sure, here you go. Try not to lose this one, I'm not a very good glassblower."
		apparatus := text == "Here, have this one. Only dropped once!"
		if helmet || apparatus {
			item, slot := rfdItemDivingApp, game.CapeSlot
			kind := "apparatus"
			if helmet {
				item, slot, kind = rfdItemFishbowlHelm, game.HeadSlot, "helmet"
			}
			if !rfdHasOrEquipped(p, item, slot) {
				if !rfdHasSpace(p) {
					p.SendMessage("Murphy needs you to have a spare inventory slot for the diving " + kind + ".")
					event.Skip = true
				} else {
					p81Give(p, item, 1)
				}
			}
		}
	}
	// Dwarf milestones.
	if !q.hasFlag(p, 1) {
		switch {
		case rfdBanquetArisIDs[npcID] && strings.Contains(text,
			"His fondness for rock cakes could prove key in"):
			q.setDwarfStage(p, 10)
		case (npcID == rfdNpcEmily || npcID == rfdNpcKaylee ||
			npcID == rfdNpcTina || npcID == rfdNpcTina2) &&
			strings.HasPrefix(text, "Mmmmm... the secret is in the gold."):
			p.SetAttribute(rfdAttrDwarfState, q.dwarfState(p)|16)
			q.setDwarfStage(p, 20)
		case rfdDwarfNPCs[npcID] &&
			text == "Fer you! Anyfin'! Fer a price of course!":
			p.SetAttribute(rfdAttrDwarfState, q.dwarfState(p)|0x200)
			q.setDwarfStage(p, 30)
		case rfdDwarfNPCs[npcID] && strings.HasPrefix(text,
			"Also... you'll need to get the ingredients too."):
			p.SetAttribute(rfdAttrDwarfState, q.dwarfState(p)|0x400)
			q.setDwarfStage(p, 40)
		}
	}
	// Goblin milestones.
	if !q.hasFlag(p, 2) {
		switch {
		case rfdBanquetArisIDs[npcID] && strings.Contains(text,
			"Well you could try asking some of the other goblins"):
			q.setGoblinStage(p, 5)
		case rfdGoblinCookIDs[npcID] &&
			strings.Contains(text, "Ok, I'll see what I can do."):
			q.setGoblinStage(p, 10)
		case rfdGoblinCookIDs[npcID] && strings.Contains(text,
			"Bring 'em all to me and Mudknuckles will make suitable dish."):
			q.setGoblinStage(p, 30)
		}
	}
	// Dave milestones.
	if !q.hasFlag(p, 16) {
		switch {
		case rfdBanquetArisIDs[npcID] && strings.Contains(text,
			"In her basement. I make no judgement about that."):
			q.setDaveStage(p, 1)
		case rfdEvilDaveIDs[npcID] && strings.Contains(text,
			"Well it tasted like the stews my mum makes. She puts these spices in them."):
			p.SetAttribute(rfdAttrDaveState,
				p81Attr(p, rfdAttrDaveState)|1)
			q.ensureDaveRecipe(p)
			q.setDaveStage(p, 2)
		case rfdDorisIDs[npcID] && strings.Contains(text,
			"I'd better go and kill some hell-rats then."):
			p.SetAttribute(rfdAttrDaveState,
				p81Attr(p, rfdAttrDaveState)|2)
			q.setDaveStage(p, 3)
		}
	}
	// Guide milestones.
	if !q.hasFlag(p, 8) {
		if rfdBanquetArisIDs[npcID] &&
			text == "Okay, thanks, I'll get right on it!" &&
			rfdLinePagesHave(event, rfdRescues[3].page,
				"starting-out-inspecting-the-lumbridge-guide") {
			q.setGuideStage(p, 1)
		} else if rfdTraibornIDs[npcID] &&
			strings.Contains(text, "Bring me the basic ingredients") {
			q.setGuideStage(p, 2)
		}
	}
	// Amik milestones + WOM briefing.
	if !q.hasFlag(p, 64) {
		if rfdBanquetArisIDs[npcID] && strings.Contains(text,
			"To protect this noble knight from the magic of the culinaromancer") {
			q.setAmikStage(p, 5)
		} else if rfdCookIDs[npcID] && strings.Contains(text,
			"Ah yes! Why, I was so impressed with that recipe you created") {
			q.setAmikStage(p, 10)
		}
		if q.womPending[p] && rfdWiseOldMan[npcID] &&
			p81Attr(p, rfdAttrAmikState) == 1 &&
			strings.Join(strings.Fields(text), " ") ==
				"I'm sure I can think of a few little jobs. This won't be a quest, mind you, just a little favour..." &&
			rfdLinePagesHave(event, rfdRescues[6].page,
				"finding-the-lair-talking-to-the-wise-old-man") {
			delete(q.womPending, p)
			delete(q.womActive, p)
			p.SetAttribute(rfdAttrAmikBriefed, 1)
		}
	}
	// Awowogei milestones.
	if !q.hasFlag(p, 128) {
		if npcID == rfdNpcAwowogei && text == "What? No. Definitely not." {
			q.setAwoStage(p, 5)
		} else if _, ok := rfdWiseMonkeys[npcID]; ok &&
			(text == "What? eh? Did you say something?" ||
				text == "Who's there? Hello?") {
			q.setAwoStage(p, 10)
		}
	}
	// Skrach milestones.
	if !q.hasFlag(p, 32) && rfdRantzIDs[npcID] {
		switch {
		case strings.Contains(text,
			"You's creatures says what Rantz need for da going over da big water"):
			q.setSkrachStage(p, 30)
		case strings.HasPrefix(text,
			"Is what me's says...you's creature no helpsies"):
			q.setSkrachStage(p, 40)
		case strings.HasPrefix(text,
			"Ok, the boat's ready, now tell me how to get a Jubbly?"):
			q.setSkrachStage(p, 70)
		case strings.HasPrefix(text, "Ok, now tell me how to get Jubbly!"):
			q.setSkrachStage(p, 100)
		}
	}
}

func (q *recipeForDisaster) ensureDaveRecipe(p *game.Player) {
	if text, _ := p.GetAttribute(rfdAttrDaveRecipe).(string); text != "" {
		return
	}
	var recipe [4]int
	for i := range recipe {
		recipe[i] = 1 + p81RandInt(3)
	}
	rfdSetDoses(p, rfdAttrDaveRecipe, recipe)
}

// ---- dialogue actions ----

func (q *recipeForDisaster) finishFlambe(p *game.Player) {
	p81Delete(p, rfdItemDragonToken, 1)
	p81Delete(p, rfdItemBrulee3, 1)
	rfdAddItem(p, rfdItemBruleeSupreme)
	delete(q.fairyDragon, p)
}

func (q *recipeForDisaster) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if q.feastAction(event) {
		return
	}
	if event.Handled || q.stage(p) == 0 {
		return
	}
	stepID := event.StepID
	if rfdRantzIDs[event.NPCID] && stepID == "AKuMx3" &&
		q.stage(p) >= rfdStageOpening && !q.hasFlag(p, 32) {
		q.setSkrachBit(p, rfdSkrachTreePushed)
		return
	}
	if rfdRantzIDs[event.NPCID] && stepID == "rPhLu8" &&
		q.stage(p) >= rfdStageOpening && !q.hasFlag(p, 32) {
		q.setSkrachBit(p, rfdSkrachArrowFired)
		return
	}
	if (stepID == "tOD_lg" || stepID == "oKXrmY") &&
		q.skrachState(p)&16 != 0 && !q.hasFlag(p, 32) {
		q.setSkrachBit(p, 8)
		p81Move(p, game.Location{X: 2655, Y: 2964, Z: 0})
		event.Handled = true
		return
	}
	if rfdOgreBoatIDs[event.NPCID] && (stepID == "f2OXgM" || stepID == "Lt1Y5S") {
		items := []int{1526, 15229, 1534, 15233}
		if stepID == "f2OXgM" {
			items = []int{2876, 2877, 2878, 2879, 7228, 7229, 17955, 18914}
		}
		remaining := 2
		for _, id := range items {
			amount := p.Inventory().GetAmount(id)
			if amount > remaining {
				amount = remaining
			}
			if amount > 0 {
				p81Delete(p, id, amount)
			}
			remaining -= amount
			if remaining == 0 {
				break
			}
		}
		if stepID == "f2OXgM" {
			p81Move(p, game.Location{X: 2790, Y: 3077, Z: 0})
		} else {
			p81Move(p, game.Location{X: 2655, Y: 2964, Z: 0})
		}
		event.Handled = true
		return
	}
	if stepID == "AprD5B" && event.NPCID == rfdNpcKklik &&
		rfdHas(p, rfdItemDragonToken, 1) && rfdHas(p, rfdItemBrulee3, 1) {
		q.finishFlambe(p)
		return
	}
	if stepID == "kMq9sJ" && event.Action == "receive" {
		if !rfdHas(p, rfdItemFruitBlast, 1) || !rfdHas(p, rfdItemAshes, 1) ||
			!rfdHasSpace(p) {
			return
		}
		p81Delete(p, rfdItemFruitBlast, 1)
		p81Delete(p, rfdItemAshes, 1)
		p81Give(p, rfdItemDirtyBlast, 1)
		event.Handled = true
		return
	}
	if rfdGoblinCookIDs[event.NPCID] && stepID == "aDep1a" {
		if !rfdHas(p, rfdItemCharcoal, 1) {
			return
		}
		p81Delete(p, rfdItemCharcoal, 1)
		p.SetAttribute(rfdAttrGoblinState, q.goblinState(p)|2)
		q.setGoblinStage(p, 15)
		return
	}
	if rfdGoblinCookIDs[event.NPCID] && stepID == "n9iLpk" {
		parts := []int{rfdItemDyedOrange, rfdItemSoggyBread, rfdItemSpicyMaggots}
		for _, id := range parts {
			if !rfdHas(p, id, 1) {
				return
			}
		}
		if !rfdHasSpace(p) {
			return
		}
		for _, id := range parts {
			p81Delete(p, id, 1)
		}
		p81Give(p, rfdItemSlop, 1)
		p.SetAttribute(rfdAttrGoblinState, q.goblinState(p)|rfdGoblinSlopReceived)
		q.setGoblinStage(p, 35)
		event.Handled = true
		return
	}
	if rfdGoblinCookIDs[event.NPCID] && stepID == "jKFpD-" {
		if rfdHas(p, rfdItemSlop, 1) || !rfdHasSpace(p) {
			return
		}
		p81Give(p, rfdItemSlop, 1)
		p.SetAttribute(rfdAttrGoblinState, q.goblinState(p)|rfdGoblinSlopReceived)
		q.setGoblinStage(p, 35)
		event.Handled = true
		return
	}
	if rfdDwarfNPCs[event.NPCID] && (stepID == "v6k1zE" || stepID == "ALTCu0") {
		for _, id := range []int{
			rfdItemBowlOfWater, rfdItemEgg, rfdItemPotOfFlour, rfdItemBucketOfMilk,
		} {
			p81Delete(p, id, 1)
		}
		return
	}
	if rfdDwarfNPCs[event.NPCID] && stepID == "wpCexm" {
		if rfdHasSpace(p) {
			p81Give(p, rfdItemRockCake, 1)
			p.SetAttribute(rfdAttrDwarfState, q.dwarfState(p)|0x800)
			q.setDwarfStage(p, 50)
		} else {
			p.SendMessage("You need an empty inventory slot to take the hot rock cake.")
		}
		return
	}
	if rfdDwarfNPCs[event.NPCID] && stepID == "dqFo5Y" {
		if q.dwarfState(p)&7 == 0 && rfdHas(p, rfdItemAsgoldianAle, 1) {
			p81Delete(p, rfdItemAsgoldianAle, 1)
			p.SetAttribute(rfdAttrDwarfState, (q.dwarfState(p)&^7)|1)
			q.syncDwarfVarbits(p)
		}
		return
	}
	if rfdDwarfNPCs[event.NPCID] && stepID == "f9I7o9" {
		p81Delete(p, rfdItemCoins, 100)
		return
	}
	if rfdDwarfNPCs[event.NPCID] {
		if cost, ok := map[string]int{
			"9KHClW": 50, "VIoVIB": 100, "QrDkgJ": 200, "nEtD3S": 150,
		}[stepID]; ok {
			p81Delete(p, rfdItemCoins, cost)
			if stepID == "9KHClW" {
				p81Delete(p, rfdItemChocolateBar, 1)
			}
			if stepID == "VIoVIB" {
				p81Delete(p, rfdItemPlainPizza, 1)
			}
			p.SetAttribute(rfdAttrDwarfState, q.dwarfState(p)|16)
			q.syncDwarfVarbits(p)
			return
		}
	}
	if event.NPCID == rfdNpcMurphy && stepID == "FY6rCP" &&
		rfdActionPagesHave(event, rfdRescues[2].page) {
		if !rfdHas(p, rfdItemFishbowl, 1) || !rfdHasSpace(p) {
			p.SendMessage("Make room and bring Murphy a fishbowl before he prepares your diving gear.")
			event.Handled = true
			event.End = true
			return
		}
		p81Delete(p, rfdItemFishbowl, 1)
		p81Give(p, rfdItemDivingApp, 1)
		p81Give(p, rfdItemFishbowlHelm, 1)
		q.setPirateState(p, q.pirateState(p)|2)
		q.setPirateStage(p, 30)
		return
	}
	if stepID == "azBBMr" {
		if rfdEquippedID(p, game.HeadSlot) != rfdItemFishbowlHelm ||
			rfdEquippedID(p, game.CapeSlot) != rfdItemDivingApp ||
			p.CarriedWeightGrams() >= 28000 || p81FreeSlots(p) < 7 ||
			rfdFollower(p) != nil || rfdHasPetCarried(p) {
			p.SendMessage("To dive, wear the fishbowl helmet and diving apparatus, weigh less than 28 kg, leave seven inventory slots free, and put away any pet.")
			event.Handled = true
			event.End = true
			return
		}
		q.setPirateState(p, q.pirateState(p)|4)
		p.SetAttribute(rfdAttrPirateDive, true)
		p81Move(p, game.Location{X: 2960, Y: 9512, Z: 1})
		q.setPirateStage(p, 40)
		return
	}
	if stepID == "5j7eiW" && q.stage(p) == rfdStageStarted {
		ingredients := []int{
			rfdItemEyeOfNewt, rfdItemGreenmansAle,
			rfdItemRottenTomato, rfdItemDirtyBlast,
		}
		for _, id := range ingredients {
			if !rfdHas(p, id, 1) {
				return
			}
		}
		for _, id := range ingredients {
			p81Delete(p, id, 1)
		}
		p.SetAttribute(rfdAttrFeastSeen, false)
		p.SetAttribute(rfdAttrFeastPending, true)
		q.quest.SetStage(p, rfdStageOpening)
		q.awardPoint(p)
		q.spawnCouncil(p)
		return
	}
	if stepID == "D4lnhQ" && q.canBeginFinale(p) {
		p.SetAttribute(rfdAttrCulinarWave, -1)
		return
	}
	if stepID == "LCDDwN" && q.canBeginFinale(p) {
		p.SetAttribute(rfdAttrCulinarWave, -1)
		q.ensureEntryPortal()
		return
	}
	if stepID == "ILo79M" && q.canBeginFinale(p) &&
		p81Flag(p, rfdAttrCulinarDone) {
		q.quest.Complete(p, CompleteOptions{})
		q.leaveFinalRoom(p)
	}
}

func rfdActionPagesHave(event *game.NpcDialogueActionEvent, page string) bool {
	for _, entry := range event.Pages {
		if entry.Page == page {
			return true
		}
	}
	return false
}

// ---- NPC talk handlers ----

func (q *recipeForDisaster) talkMurphy(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	// Only the Port Khazard Murphy talks about the quest.
	if event.NpcID != rfdNpcMurphy || q.stage(p) < rfdStageOpening ||
		q.hasFlag(p, 4) || rfdNpcOption(event) != "Talk-to" {
		return false
	}
	event.Handled = true
	state := q.pirateState(p)
	variant := "asking-about-giant-crabs-talking-to-murphy"
	if state&2 != 0 {
		variant = "asking-about-giant-crabs-talking-to-murphy-again-again"
	} else if state&1 != 0 {
		variant = "asking-about-giant-crabs-talking-to-murphy-again"
	}
	q.play(p, event.NpcID, rfdRescues[2].page, variant)
	return true
}

func (q *recipeForDisaster) talkDave(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !rfdEvilDaveIDs[event.NpcID] || q.stage(p) < rfdStageOpening ||
		q.hasFlag(p, 16) || q.atShadowUzerDave(p) ||
		rfdNpcOption(event) != "Talk-to" {
		return false
	}
	event.Handled = true
	state := p81Attr(p, rfdAttrDaveState)
	if state&1 == 0 {
		q.ensureDaveRecipe(p)
		q.syncDaveVarbits(p)
	}
	variant := "talking-to-evil-dave"
	if state&1 != 0 {
		variant = "talking-to-evil-dave-talking-to-evil-dave-again-after-getting-him-to-tell-you-what-he-ate"
	}
	q.play(p, event.NpcID, rfdRescues[4].page, variant)
	return true
}

func (q *recipeForDisaster) talkDoris(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !rfdDorisIDs[event.NpcID] || q.stage(p) < rfdStageOpening ||
		q.hasFlag(p, 16) || rfdNpcOption(event) != "Talk-to" {
		return false
	}
	event.Handled = true
	state := p81Attr(p, rfdAttrDaveState)
	variant := "talking-to-doris"
	if state&2 != 0 {
		variant = "getting-the-recipe-from-doris-talking-to-doris-again"
	} else if state&1 != 0 {
		variant = "getting-the-recipe-from-doris"
	}
	q.play(p, event.NpcID, rfdRescues[4].page, variant)
	return true
}

func (q *recipeForDisaster) talkGoblinCook(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !rfdGoblinCookIDs[event.NpcID] || q.stage(p) < rfdStageOpening ||
		q.hasFlag(p, 2) || rfdNpcOption(event) != "Talk-to" {
		return false
	}
	event.Handled = true
	q.play(p, event.NpcID, rfdRescues[1].page, q.goblinCookVariant(p))
	return true
}

// rfdFillBartenderJump splices Emily's ale branch into
// Kaylee/Tina's jump, renaming the speaker.
func (q *recipeForDisaster) fillBartenderJump(
	steps []definition.DialogueStep, variant, speaker string) []definition.DialogueStep {
	sourceVariant := "the-golden-nectar-talking-to-emily"
	if strings.HasSuffix(variant, "-again") {
		sourceVariant += "-again"
	}
	record := q.rt.transcriptRecord(rfdRescues[0].page)
	if record == nil {
		return steps
	}
	source := record.Variants[sourceVariant]
	var sourceSteps []definition.DialogueStep
	for _, step := range source {
		if step.Type != "choice" {
			continue
		}
		for _, option := range step.Options {
			if option.Text == "What can you tell me about dwarves and ale?" {
				sourceSteps = option.Steps
			}
		}
	}
	if sourceSteps == nil {
		return steps
	}
	var rename func(list []definition.DialogueStep) []definition.DialogueStep
	rename = func(list []definition.DialogueStep) []definition.DialogueStep {
		out := make([]definition.DialogueStep, len(list))
		for i, step := range list {
			out[i] = step
			if step.Speaker == "Emily" {
				out[i].Speaker = speaker
			}
			if step.Steps != nil {
				out[i].Steps = rename(step.Steps)
			}
			if step.Options != nil {
				options := make([]definition.DialogueOptionStep, len(step.Options))
				for j, option := range step.Options {
					options[j] = option
					options[j].Steps = rename(option.Steps)
				}
				out[i].Options = options
			}
		}
		return out
	}
	replacement := rename(sourceSteps)
	var fill func(list []definition.DialogueStep) []definition.DialogueStep
	fill = func(list []definition.DialogueStep) []definition.DialogueStep {
		out := make([]definition.DialogueStep, len(list))
		for i, step := range list {
			out[i] = step
			if step.Type == "choice" {
				options := make([]definition.DialogueOptionStep, len(step.Options))
				for j, option := range step.Options {
					options[j] = option
					jumps := false
					for _, entry := range option.Steps {
						if entry.Type == "jump" {
							jumps = true
						}
					}
					if option.Text == "What can you tell me about dwarves and ale?" && jumps {
						options[j].Steps = replacement
					} else {
						options[j].Steps = fill(option.Steps)
					}
				}
				out[i].Options = options
			} else if step.Steps != nil {
				out[i].Steps = fill(step.Steps)
			}
		}
		return out
	}
	return fill(steps)
}

func (q *recipeForDisaster) talkDwarfNpc(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !rfdDwarfNPCs[event.NpcID] || q.stage(p) < rfdStageOpening ||
		q.hasFlag(p, 1) || rfdNpcOption(event) != "Talk-to" {
		return false
	}
	event.Handled = true
	variant := q.dwarfNpcVariant(p, event.NpcID)
	if event.NpcID == rfdNpcKaylee || event.NpcID == rfdNpcTina ||
		event.NpcID == rfdNpcTina2 {
		speaker := event.DefinitionName
		if speaker == "" {
			speaker = q.rt.npcDefinitionName(event.NpcID, p)
		}
		q.rt.startTranscriptSelect(p, event.NpcID, rfdRescues[0].page,
			variant, event.NPC, func(steps []definition.DialogueStep) []definition.DialogueStep {
				return q.fillBartenderJump(steps, variant, speaker)
			})
	} else {
		q.play(p, event.NpcID, rfdRescues[0].page, variant)
	}
	if rfdOldDwarfIDs[event.NpcID] || event.NpcID == rfdNpcRohak ||
		event.NpcID == rfdNpcRohak2 {
		count := q.dwarfState(p) & 7
		switch {
		case count == 0 && strings.Contains(variant, "asgoldian-ale-in-inventory"):
			p81Delete(p, rfdItemAsgoldianAle, 1)
			p.SetAttribute(rfdAttrDwarfState, (q.dwarfState(p)&^7)|1)
		case count > 0 && count < 4 &&
			(strings.Contains(variant, "second-asgoldian-ale") ||
				strings.Contains(variant, "third-asgoldian-ale") ||
				strings.Contains(variant, "fourth-asgoldian-ale")):
			p81Delete(p, rfdItemAsgoldianAle, 1)
			p.SetAttribute(rfdAttrDwarfState, (q.dwarfState(p)&^7)|(count+1))
		}
	}
	q.syncDwarfVarbits(p)
	return true
}

func (q *recipeForDisaster) talkRantz(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	// Big Chompy owns Rantz until its prerequisite is
	// complete; One Small Favour owns him during its
	// mandatory Rantz stages.
	if !rfdRantzIDs[event.NpcID] || q.stage(p) < rfdStageOpening ||
		q.hasFlag(p, 32) || !q.questComplete(p, "big_chompy_bird_hunting") {
		return false
	}
	switch k132aQuestStage(q.rt, p, "one_small_favour") {
	case 17, 18, 20, 21:
		return false
	}
	if rfdNpcOption(event) != "Talk-to" {
		return false
	}
	event.Handled = true
	state := q.skrachState(p)
	variant := "ranting-with-rantz-talking-to-rantz"
	switch {
	case state&8 != 0:
		variant = "ranting-with-rantz-talking-to-rantz-after-arriving-on-the-ogre-boat"
	case state&4 != 0:
		variant = "ranting-with-rantz-talking-to-rantz-after-hollowing-out-the-boat"
	case state&2 != 0:
		variant = "ranting-with-rantz-talking-to-rantz-after-trimming-the-log-s-roots"
	case state&1 != 0:
		loc := p.Location()
		if loc.X >= 2640 && loc.X <= 2660 && loc.Y >= 2950 && loc.Y <= 2975 {
			variant = "ranting-with-rantz-talking-to-rantz-near-the-large-tree"
		} else {
			variant = "ranting-with-rantz-talking-to-rantz-near-his-cave-after-agreeing-to-help-him"
		}
	}
	q.play(p, event.NpcID, rfdRescues[5].page, variant)
	return true
}

func (q *recipeForDisaster) talkOgreBoat(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !rfdOgreBoatIDs[event.NpcID] || q.stage(p) < rfdStageOpening ||
		q.hasFlag(p, 32) || q.skrachState(p)&1 == 0 ||
		rfdNpcOption(event) != "Board" {
		return false
	}
	event.Handled = true
	loc := p.Location()
	atKaramja := event.NpcID == 6261 || event.NpcID == 4858 ||
		(loc.X > 2700 && loc.Y < 3300)
	if atKaramja && q.skrachState(p)&16 != 0 {
		q.play(p, rfdNpcOgreBoat, rfdRescues[5].page,
			"ranting-with-rantz-boarding-the-ogre-boat")
		return true
	}
	if atKaramja {
		q.play(p, rfdNpcOgreBoat, "Ogre boat", "at-karamja")
	} else {
		q.play(p, rfdNpcOgreBoat2, "Ogre boat", "at-the-feldip-hills")
	}
	return true
}

func (q *recipeForDisaster) routeOgreBoat(event *plugins.NpcRouteEvent) {
	if event == nil || event.Player == nil || !rfdOgreBoatIDs[event.NpcID] ||
		q.stage(event.Player) < rfdStageOpening ||
		q.hasFlag(event.Player, 32) || q.skrachState(event.Player)&1 == 0 {
		return
	}
	// Board is the boat's first action where the cache
	// carries it.
	if event.ClickType == 1 {
		event.Range = 5
	}
}

func (q *recipeForDisaster) talkWiseOldMan(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	delete(q.womActive, p)
	delete(q.womPending, p)
	if !rfdWiseOldMan[event.NpcID] || q.stage(p) < rfdStageOpening ||
		q.hasFlag(p, 64) || p81Attr(p, rfdAttrAmikState) != 1 ||
		rfdNpcOption(event) != "Talk-to" ||
		p81Attr(p, rfdAttrAmikBriefed) == 1 {
		return false
	}
	event.Handled = true
	if q.play(p, event.NpcID, rfdRescues[6].page,
		"finding-the-lair-talking-to-the-wise-old-man") {
		q.womActive[p] = true
	}
	return true
}

func (q *recipeForDisaster) hasMonkeySpeech(p *game.Player) bool {
	for _, id := range rfdMspeakAmulets {
		if rfdHasOrEquipped(p, id, game.AmuletSlot) {
			return true
		}
	}
	return false
}

func (q *recipeForDisaster) talkWiseMonkey(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	bit, ok := rfdWiseMonkeys[event.NpcID]
	if !ok || q.stage(p) < rfdStageOpening || q.hasFlag(p, 128) ||
		rfdNpcOption(event) != "Talk-to" {
		return false
	}
	event.Handled = true
	p.SetAttribute(rfdAttrAwoState, q.awoState(p)|bit)
	page := rfdRescues[7].page
	if !q.hasMonkeySpeech(p) {
		q.play(p, event.NpcID, page,
			"ape-atoll-talking-to-the-wise-monkeys-without-an-amulet")
		return true
	}
	state := q.awoState(p)
	var variant string
	switch {
	case rfdHas(p, rfdItemStuffedSnake, 1):
		variant = "finishing-up-talking-to-wise-monkeys-with-cooked-snake"
	case rfdHas(p, rfdItemRawStuffedSnake, 1):
		variant = "ape-atoll-talking-to-the-monkeys-with-a-stuffed-snake"
	case rfdHas(p, rfdItemSnakeCorpse, 1):
		variant = "ape-atoll-talking-to-the-wise-monkeys-with-a-snake"
	case state&rfdAwoMonkeysBriefed == 0:
		variant = "ape-atoll-talking-to-the-three-wise-monkeys"
	case state&48 != 0:
		variant = "ape-atoll-showing-the-wise-monkeys-the-wrong-ingredients-talking-to-them-again"
	default:
		variant = "ape-atoll-talking-to-the-monkeys-again-without-bananas-or-nuts"
	}
	if variant == "ape-atoll-talking-to-the-three-wise-monkeys" {
		p.SetAttribute(rfdAttrAwoState, q.awoState(p)|rfdAwoMonkeysBriefed)
	}
	q.play(p, event.NpcID, page, variant)
	return true
}

func (q *recipeForDisaster) talkAris(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !rfdBanquetArisIDs[event.NpcID] || q.stage(p) < rfdStageOpening ||
		q.canBeginFinale(p) || rfdNpcOption(event) != "Talk-to" {
		return false
	}
	var pending, available []*rfdRescue
	for i := range rfdRescues {
		rescue := &rfdRescues[i]
		if q.hasFlag(p, rescue.flag) {
			continue
		}
		pending = append(pending, rescue)
		if q.rescueRequirement(p, rescue.flag) {
			available = append(available, rescue)
		}
	}
	if len(available) == 0 {
		if len(pending) == 0 {
			return false
		}
		event.Handled = true
		p.SendMessage(rfdRescueRequirementText(pending[0].flag))
		return true
	}
	event.Handled = true
	startRescue := func(rescue *rfdRescue) {
		if rescue.flag == 4 {
			q.setPirateState(p, q.pirateState(p)|16)
		}
		if rescue.flag == 64 {
			p.SetAttribute(rfdAttrAmikState, 1)
		}
		q.play(p, event.NpcID, rescue.page, rescue.variant)
	}
	if len(available) == 1 {
		startRescue(available[0])
		return true
	}
	var showChoices func(offset int)
	showChoices = func(offset int) {
		end := offset + 4
		if end > len(available) {
			end = len(available)
		}
		var pairs []any
		for _, rescue := range available[offset:end] {
			rescue := rescue
			pairs = append(pairs, "Free "+rescue.name,
				plugins.PromptCallback(func(*game.Player, int, string) {
					startRescue(rescue)
				}))
		}
		if end < len(available) {
			pairs = append(pairs, "More rescues…",
				plugins.PromptCallback(func(*game.Player, int, string) {
					showChoices(end)
				}))
		}
		q.api.SendMultiChatboxPrompt(p,
			"Which council member would you like to help?", pairs...)
	}
	showChoices(0)
	return true
}

func (q *recipeForDisaster) talkCouncil(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !rfdInZone(p, rfdDining) || q.stage(p) < rfdStageOpening {
		return false
	}
	option := rfdNpcOption(event)
	if option != "Talk-to" && option != "Inspect" {
		return false
	}
	rescue := q.rescueByNPC(event.NpcID)
	if rescue == nil {
		return false
	}
	event.Handled = true
	if !q.rescueRequirement(p, rescue.flag) {
		p.SendMessage(rfdRescueRequirementText(rescue.flag))
		return true
	}
	if q.hasFlag(p, rescue.flag) {
		return true
	}
	if rfdHas(p, rescue.item, 1) {
		p.SendMessage("Use the prepared item on " + rescue.name + " to free them.")
		return true
	}
	p.SendMessage("Speak to Aris about freeing " + rescue.name +
		" to learn the next step.")
	return true
}

// rescueByItem frees a council member with their dish.
func (q *recipeForDisaster) rescueByItem(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	if p == nil || q.stage(p) < rfdStageOpening {
		return
	}
	rescue := q.rescueByNPC(event.NpcID)
	if rescue == nil || event.ItemID != rescue.item ||
		q.hasFlag(p, rescue.flag) {
		return
	}
	event.Handled = true
	if !q.rescueRequirement(p, rescue.flag) {
		p.SendMessage(rfdRescueRequirementText(rescue.flag))
		return
	}
	if rescue.flag == 128 && !q.hasMonkeySpeech(p) {
		p.SendMessage("You need an M'speak amulet to give King Awowogei the stuffed snake.")
		return
	}
	if rescue.flag == 16 {
		recipe := rfdDoses(p, rfdAttrDaveRecipe)
		stew := rfdDoses(p, rfdAttrDaveStew)
		state := p81Attr(p, rfdAttrDaveState)
		right := recipe != [4]int{} && recipe == stew
		if state&4 == 0 || !right {
			p.SendMessage("First find the right recipe with Evil Dave in Edgeville, then bring that same stew back to the banquet.")
			return
		}
	}
	if q.flags(p) != rfdAllRescues &&
		q.flags(p)|rescue.flag == rfdAllRescues && !rfdHasSpace(p) {
		p.SendMessage("You need an empty inventory slot before freeing the last council member.")
		return
	}
	p81Delete(p, rescue.item, 1)
	q.completed(p, rescue.flag)
	if rescue.flag == 4 {
		for _, skill := range []int{
			game.SkillCooking, game.SkillCrafting,
			game.SkillFishing, game.SkillSmithing,
		} {
			p.Skills().AddExperiences(skill, 1000)
		}
	} else {
		rewards := map[int][][2]int{
			1:   {{game.SkillCooking, 1000}, {game.SkillSlayer, 1000}},
			2:   {{game.SkillCooking, 1000}, {game.SkillCrafting, 1000}, {game.SkillFarming, 1000}},
			8:   {{game.SkillCooking, 2500}, {game.SkillMagic, 2500}},
			16:  {{game.SkillCooking, 7000}},
			32:  {{game.SkillWoodcutting, 1500}, {game.SkillCooking, 1500}, {game.SkillCrafting, 1500}, {game.SkillRanged, 1500}},
			64:  {{game.SkillCooking, 4000}, {game.SkillHitpoints, 4000}},
			128: {{game.SkillCooking, 10000}, {game.SkillAgility, 10000}},
		}[rescue.flag]
		for _, reward := range rewards {
			p.Skills().AddExperiences(reward[0], reward[1])
		}
	}
	q.play(p, event.NpcID, rescue.page, rescue.finish)
	p.SendMessage("You have freed " + rescue.name + ".")
}

func (q *recipeForDisaster) rubLamp(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if event.ItemID != rfdItemAntiqueLamp || !q.quest.IsComplete(p) {
		return false
	}
	item := p.Inventory().ItemAt(event.Slot)
	slot := event.Slot
	q.lampPending[p] = rfdLamp{item: item, slot: slot}
	q.api.EmitCustomEvent("xpreward:open", &xpreward.OpenRequest{
		Player:   p,
		Title:    "Choose the stat you wish to be advanced!",
		MinLevel: 50,
		OnConfirm: func(skill int, name string) *string {
			pending, ok := q.lampPending[p]
			current := p.Inventory().ItemAt(slot)
			if !ok || pending.item.ID() != item.ID() ||
				current.ID() != item.ID() || current.Amount() < 1 {
				return nil
			}
			delete(q.lampPending, p)
			if p.Skills().MaxLevel(skill) < 50 {
				message := "You need level 50 " + name + " to use this lamp."
				return &message
			}
			before := p.Skills().Experience(skill)
			p.Skills().AddExperienceWithMultipliers(skill, 20000, true)
			if p.Skills().Experience(skill) == before {
				return nil
			}
			p.Inventory().DeleteAtSlot(slot, 1, true)
			message := "You have been awarded 20,000 " + name + " XP!"
			return &message
		},
	})
	return true
}

// ---- Lumbridge Guide: Traiborn's quiz ----

type rfdGuideQuiz struct {
	kind   string
	input  int
	output int
	bit    int
	// questions: prompt, answer, wrong options, memory
	// display (flour only).
	questions [][4]any
}

var rfdGuideQuizzes = []rfdGuideQuiz{
	{"egg", rfdItemEgg, rfdItemEnchantedEgg, 1, [][4]any{
		{"A vision shows a ghostly woman in white. Who is she?", "Velorina", []string{"Gertrude", "Hetty"}, ""},
		{"A vision shows an elf with long blond hair. Who is he?", "Islwyn", []string{"Unferth", "Reldo"}, ""},
		{"A vision shows a man wearing a crown in East Ardougne. Who is he?", "King Lathas", []string{"King Roald", "Sir Amik Varze"}, ""},
		{"A vision shows a man in a blue shirt with a book. Who is he?", "Reldo", []string{"Ali Morrisane", "Unferth"}, ""},
		{"A vision shows a woman in a pink top. Who is she?", "Gertrude", []string{"Velorina", "Hetty"}, ""},
		{"A vision shows a witch in a pointed hat. Who is she?", "Hetty", []string{"Gertrude", "Velorina"}, ""},
		{"A vision shows a pirate in a bandana. Who is he?", "Pirate Pete", []string{"Ali Morrisane", "Islwyn"}, ""},
		{"A vision shows a man in ordinary clothes from a nearby farm. Who is he?", "Unferth", []string{"Reldo", "King Lathas"}, ""},
		{"A vision shows a desert merchant with a white beard. Who is he?", "Ali Morrisane", []string{"Reldo", "Unferth"}, ""},
		{"A vision shows a man in a brown vest. Who is he?", "Professor Gronigen", []string{"King Lathas", "Sir Amik Varze"}, ""},
	}},
	{"milk", rfdItemBucketOfMilk, rfdItemEnchantedMilk, 2, [][4]any{
		{"What is the combat level of the goblins near Lumbridge?", "2", []string{"1", "5"}, ""},
		{"What defence level is required to wear a Mystic hat?", "20", []string{"10", "30"}, ""},
		{"What ingredients are used in a cake?", "Flour, egg and milk", []string{"Flour, potatoes and water", "Egg, chocolate and milk"}, ""},
		{"How many coins does the Al Kharid gate guard charge?", "10", []string{"5", "20"}, ""},
		{"Which castle does not lie between Morytania and Asgarnia?", "Keep Le Faye", []string{"Lumbridge Castle", "Canafis Castle"}, ""},
		{"A gold ring is to 5 as a holy symbol is to...", "16", []string{"20", "32"}, ""},
		{"A glass vial is to 33 as a glass orb is to...", "46", []string{"42", "49"}, ""},
		{"Which guild is closest to the Fishing Platform?", "Legends' Guild", []string{"Fishing Guild", "Cooks' Guild"}, ""},
		{"What is the bar west of Pollnivneach called?", "Bandit Camp", []string{"Bedabin Camp", "Nardah"}, ""},
		{"Which direction does the River Salve run?", "North to south", []string{"South to north", "East to west"}, ""},
		{"Where can you hear howling one way and buzzing the other?", "Catherby", []string{"Seers' Village", "Ardougne"}, ""},
		{"What do you need to make glass?", "Sand, a bucket, soda ash and a glassblowing pipe", []string{"Clay, a jug, ashes and a chisel", "Sand, a pot, seaweed and a knife"}, ""},
		{"Which tower is closest to the Crafting Guild?", "Dark Wizards' Tower", []string{"Wizards' Tower", "Watchtower"}, ""},
	}},
	{"flour", rfdItemPotOfFlour, rfdItemEnchantedFlour, 4, [][4]any{
		{"Which item began with the letter 'M'?", "Mind talisman", []string{"Chaos rune", "Oak shield"}, "Coins, Mind talisman, Black shield, Fire rune, Steel platebody, Leather boots, Hammer, Sardine, Water rune, Bronze dagger."},
		{"Which of the following items was NOT shown to you?", "Trout", []string{"Sardine", "Hammer"}, "Air rune, Bronze pickaxe, Black longsword, Gold ring, Mind rune, Leather gloves, Lobster, Tinderbox, Oak shortbow, Bucket."},
		{"How many weapons were you shown?", "Three", []string{"Two", "Four"}, "Maple longbow, Magic shortbow, Black longsword, Fire rune, Chaos rune, Mind talisman, Trout, Cup of tea, Hammer, Gold ring."},
		{"Which items were among those you were shown?", "Guthix prayer book, magic logs and pike", []string{"A trout, a tinderbox and a bucket", "A dragon scimitar, a shark and a coal"}, "Guthix prayer book, Magic logs, Pike, Air rune, Gold ring, Mithril platebody, Lobster, Steel dagger, Jug of water, Tinderbox."},
		{"How many types of runes were there?", "Two", []string{"One", "Three"}, "Mind rune, Fire rune, Bronze axe, Leather gloves, Gold necklace, Swordfish, Steel platelegs, Bucket, Maple shortbow, Hammer."},
	}},
}

func rfdShuffledStrings(values []string) []string {
	out := append([]string(nil), values...)
	for i := len(out) - 1; i > 0; i-- {
		j := p81RandInt(i + 1)
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func (q *recipeForDisaster) guideQuiz(p *game.Player, npcID int, quiz rfdGuideQuiz) {
	questions := append([][4]any(nil), quiz.questions...)
	for i := len(questions) - 1; i > 0; i-- {
		j := p81RandInt(i + 1)
		questions[i], questions[j] = questions[j], questions[i]
	}
	questions = questions[:3]
	var ask func(index int)
	ask = func(index int) {
		builder := game.NewDialogueChainBuilder()
		next := 0
		say := func(text string) {
			builder.Add(game.NewNpcDialogue(next, npcID, text))
			next++
		}
		if index == 0 {
			say("Let's enchant your " + quiz.kind +
				". Answer three questions correctly without a mistake.")
		}
		question := questions[index]
		if memory, _ := question[3].(string); memory != "" {
			say("Memorise these items: " + memory)
		}
		say(question[0].(string))
		answer := question[1].(string)
		options := rfdShuffledStrings(
			append([]string{answer}, question[2].([]string)...))
		builder.Add(game.NewOptionDialogue(next,
			p85OptionAction(func(option game.DialogueOption) {
				choice := int(option)
				if choice >= 1 && choice <= len(options) {
					choice--
				}
				if choice < 0 || choice >= len(options) {
					return
				}
				if options[choice] != answer {
					chain := game.NewDialogueChainBuilder().Add(
						game.NewNpcDialogue(0, npcID,
							"That answer is not right. The quiz begins again."))
					p.GetDialogueManager().StartDialogues(chain)
					q.rt.p81Later(p, 1, func() { ask(0) })
					return
				}
				if index == len(questions)-1 {
					chain := game.NewDialogueChainBuilder().Add(
						game.NewNpcDialogue(0, npcID,
							"Correct. The enchantment takes hold."))
					p.GetDialogueManager().StartDialogues(chain)
					if !rfdHas(p, quiz.input, 1) {
						p.SendMessage("Bring the ingredient back and try the enchantment again.")
						return
					}
					p81Delete(p, quiz.input, 1)
					p81Give(p, quiz.output, 1)
					p.SetAttribute(rfdAttrGuideState,
						p81Attr(p, rfdAttrGuideState)|quiz.bit)
					q.syncGuideVarbits(p)
					if p81Attr(p, rfdAttrGuideState)&7 == 7 {
						q.setGuideStage(p, 3)
					}
					p.SendMessage("Traiborn enchants the " + quiz.kind +
						" with your knowledge.")
					return
				}
				chain := game.NewDialogueChainBuilder().Add(
					game.NewNpcDialogue(0, npcID, "Correct. One more question."))
				p.GetDialogueManager().StartDialogues(chain)
				q.rt.p81Later(p, 1, func() { ask(index + 1) })
			}), options...))
		p.GetDialogueManager().StartDialogues(builder)
	}
	ask(0)
}

func (q *recipeForDisaster) talkTraiborn(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !rfdTraibornIDs[event.NpcID] || q.stage(p) < rfdStageOpening ||
		q.hasFlag(p, 8) || rfdNpcOption(event) != "Talk-to" {
		return false
	}
	event.Handled = true
	enchanted := []int{
		rfdItemEnchantedEgg, rfdItemEnchantedMilk, rfdItemEnchantedFlour,
	}
	all := true
	for _, id := range enchanted {
		if !rfdHas(p, id, 1) {
			all = false
		}
	}
	if all {
		p.SendMessage("Bake the enchanted egg, enchanted milk and enchanted flour together in a cake tin.")
		return true
	}
	state := p81Attr(p, rfdAttrGuideState)
	lost := false
	for _, row := range []struct{ bit, id int }{
		{1, rfdItemEnchantedEgg}, {2, rfdItemEnchantedMilk},
		{4, rfdItemEnchantedFlour},
	} {
		if state&row.bit != 0 && !rfdHas(p, row.id, 1) {
			lost = true
		}
	}
	if lost {
		q.play(p, event.NpcID, rfdRescues[3].page,
			"finishing-up-talking-to-wizard-traiborn-again")
		return true
	}
	for _, quiz := range rfdGuideQuizzes {
		if rfdHas(p, quiz.input, 1) && !rfdHas(p, quiz.output, 1) {
			q.guideQuiz(p, event.NpcID, quiz)
			return true
		}
	}
	variant := "the-quiz-talking-to-wizard-traiborn-again"
	if state == 0 {
		variant = "the-quiz-talking-to-wizard-traiborn"
	}
	q.play(p, event.NpcID, rfdRescues[3].page, variant)
	return true
}

// guideConditionGrant replaces a lost enchanted
// ingredient on the transcript's condition branch.
func (q *recipeForDisaster) guideConditionGrant(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if q.stage(p) < rfdStageOpening || q.hasFlag(p, 8) {
		return
	}
	itemID, known := map[string]int{
		"IBOxgj": rfdItemEnchantedEgg,
		"FJEB5g": rfdItemEnchantedFlour,
		"OjKquk": rfdItemEnchantedMilk,
	}[event.StepID]
	if !known || rfdHas(p, itemID, 1) {
		return
	}
	if !rfdHasSpace(p) {
		p.SendMessage("You need an empty inventory slot for the replacement ingredient.")
		return
	}
	p81Give(p, itemID, 1)
}

func (q *recipeForDisaster) guideCakeItems(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	if p == nil || q.stage(p) < rfdStageOpening || q.hasFlag(p, 8) {
		return
	}
	ingredients := []int{
		rfdItemEnchantedEgg, rfdItemEnchantedMilk, rfdItemEnchantedFlour,
	}
	pool := append(append([]int(nil), ingredients...), rfdItemCakeTin)
	if !rfdContains(pool, event.UsedItemID) ||
		!rfdContains(pool, event.UsedWithItemID) {
		return
	}
	event.Handled = true
	for _, id := range pool {
		if !rfdHas(p, id, 1) {
			p.SendMessage("A Cake of Guidance needs an enchanted egg, enchanted milk, enchanted flour and a cake tin.")
			return
		}
	}
	for _, id := range pool {
		p81Delete(p, id, 1)
	}
	rfdAddItem(p, rfdItemRawGuideCake)
	if p81Attr(p, rfdAttrGuideState)&7 == 7 {
		q.setGuideStage(p, 3)
	}
	p.SendMessage("You combine the enchanted ingredients in the cake tin to make a raw Cake of Guidance.")
}

var rfdRangeIDs = map[int]bool{
	114: true, 2859: true, 4172: true, 7183: true, 7184: true,
}

func (q *recipeForDisaster) guideRange(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if p == nil || event.ItemID != rfdItemRawGuideCake ||
		q.stage(p) < rfdStageOpening || q.hasFlag(p, 8) ||
		!rfdRangeIDs[event.ObjectID] {
		return
	}
	event.Handled = true
	p81Delete(p, rfdItemRawGuideCake, 1)
	rfdAddItem(p, rfdItemCakeOfGuidance)
	q.setGuideStage(p, 4)
	p.SendMessage("You bake the Cake of Guidance.")
}

// ---- Evil Dave: spices and stew ----

type rfdVerminCaught struct {
	Player     *game.Player
	VerminName string
	Location   game.Location
}

func (q *recipeForDisaster) dropDaveSpice(payload any) {
	var p *game.Player
	var vermin string
	var loc game.Location
	switch event := payload.(type) {
	case *rfdVerminCaught:
		p, vermin, loc = event.Player, event.VerminName, event.Location
	case map[string]any:
		p, _ = event["player"].(*game.Player)
		vermin, _ = event["verminName"].(string)
		if at, ok := event["location"].(game.Location); ok {
			loc = at
		}
	}
	if p == nil || vermin != "Hell-Rat" || q.stage(p) < rfdStageOpening ||
		q.hasFlag(p, 16) || p81Attr(p, rfdAttrDaveState)&2 == 0 {
		return
	}
	spice := rfdDaveSpices[p81RandInt(len(rfdDaveSpices))]
	dose := 1 + p81RandInt(4)
	p81Drop(p, spice.ids[4-dose], 1, loc)
	p.SendMessage("Your cat catches a hell-rat and finds " + spice.color +
		" spice (" + strconv.Itoa(dose) + ").")
}

func rfdSpiceForItem(itemID int) (index, doses int, ok bool) {
	for i, spice := range rfdDaveSpices {
		for j, id := range spice.ids {
			if id == itemID {
				return i, 4 - j, true
			}
		}
	}
	return 0, 0, false
}

func (q *recipeForDisaster) daveStewMix(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	if p == nil || q.stage(p) < rfdStageOpening || q.hasFlag(p, 16) ||
		p81Attr(p, rfdAttrDaveState)&2 == 0 {
		return
	}
	stewID, spicyID := 0, 0
	for _, id := range []int{2003, 2004, 19194} {
		if event.UsedItemID == id || event.UsedWithItemID == id {
			stewID = id
		}
	}
	for _, id := range []int{rfdItemSpicyStew, rfdItemSpicyStew2} {
		if event.UsedItemID == id || event.UsedWithItemID == id {
			spicyID = id
		}
	}
	index, doses, isSpice := rfdSpiceForItem(event.UsedItemID)
	spiceItem := event.UsedItemID
	if !isSpice {
		index, doses, isSpice = rfdSpiceForItem(event.UsedWithItemID)
		spiceItem = event.UsedWithItemID
	}
	if !isSpice || (stewID == 0 && spicyID == 0) {
		return
	}
	event.Handled = true
	var current [4]int
	if stewID == 0 {
		current = rfdDoses(p, rfdAttrDaveStew)
	}
	current[index] += doses
	if current[index] > 4 {
		p.SendMessage("That stew already has too much of that spice.")
		return
	}
	base := stewID
	if base == 0 {
		base = spicyID
	}
	p81Delete(p, base, 1)
	p81Delete(p, spiceItem, 1)
	p81Give(p, rfdItemSpicyStew, 1)
	rfdSetDoses(p, rfdAttrDaveStew, current)
	q.syncDaveVarbits(p)
	plural := "s"
	if doses == 1 {
		plural = ""
	}
	p.SendMessage("You add " + strconv.Itoa(doses) + " dose" + plural +
		" of " + rfdDaveSpices[index].color + " spice to the stew.")
}

func (q *recipeForDisaster) daveStewTaste(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	if p == nil || !rfdEvilDaveIDs[event.NpcID] ||
		!rfdContains([]int{rfdItemSpicyStew, 2003, 2004, 19194}, event.ItemID) ||
		q.stage(p) < rfdStageOpening || q.hasFlag(p, 16) {
		return
	}
	event.Handled = true
	recipe := rfdDoses(p, rfdAttrDaveRecipe)
	stew := rfdDoses(p, rfdAttrDaveStew)
	plain := event.ItemID != rfdItemSpicyStew
	matching := 0
	if !plain && recipe != [4]int{} {
		for i := range recipe {
			if recipe[i] == stew[i] {
				matching++
			}
		}
	}
	variant := "getting-the-recipe-from-doris-stew-tasting-with-evil-dave-completely-wrong-spicy-stew"
	switch {
	case plain:
		variant = "getting-the-recipe-from-doris-stew-tasting-with-evil-dave-plain-stew"
	case matching == 4:
		variant = "getting-the-recipe-from-doris-stew-tasting-with-evil-dave-correct-spicy-stew"
	case matching == 3:
		variant = "getting-the-recipe-from-doris-stew-tasting-with-evil-dave-three-spices-correct"
	case matching == 2:
		variant = "getting-the-recipe-from-doris-stew-tasting-with-evil-dave-two-spices-correct"
	case matching == 1:
		variant = "getting-the-recipe-from-doris-stew-tasting-with-evil-dave-one-spice-correct"
	}
	p81Delete(p, event.ItemID, 1)
	if matching == 4 {
		p.SetAttribute(rfdAttrDaveState, p81Attr(p, rfdAttrDaveState)|4)
		q.setDaveStage(p, 4)
	} else {
		q.syncDaveVarbits(p)
	}
	q.play(p, event.NpcID, rfdRescues[4].page, variant)
}

// ---- Pirate Pete ----

func (q *recipeForDisaster) installPirateRockPiles() {
	if q.rockPilesSet {
		return
	}
	q.rockPilesSet = true
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	// The underwater entrance is in cache, but its quest
	// rock piles are absent from the loaded region data.
	ids := []int{12564, 12565, 12566, 12567}
	tiles := []game.Location{
		{X: 2946, Y: 9515, Z: 1}, {X: 2947, Y: 9515, Z: 1},
		{X: 2946, Y: 9517, Z: 1}, {X: 2947, Y: 9517, Z: 1},
	}
	for i, tile := range tiles {
		manager.Register(game.NewGameObject(ids[i], tile, 10, 0, nil), true)
	}
}

func (q *recipeForDisaster) pirateObjects(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if p == nil || !rfdInZone(p, rfdUnderwater) {
		return
	}
	option := rfdOption(event)
	switch {
	case (event.ObjectID == 12477 || event.ObjectID == 12478) &&
		(option == "pick" || option == "pick kelp" || option == "take"):
		event.Handled = true
		rfdAddItem(p, rfdItemKelp)
	case rfdContains([]int{12564, 12565, 12566, 12567}, event.ObjectID) &&
		(option == "take" || option == "search" || option == "pick-up" ||
			option == "mine"):
		event.Handled = true
		if p.Inventory().GetAmount(rfdItemRock7) >= 5 {
			p.SendMessage("You have enough rocks to cross the current safely.")
			return
		}
		before := p.Inventory().GetAmount(rfdItemRock7)
		rfdAddItem(p, rfdItemRock7)
		if p.Inventory().GetAmount(rfdItemRock7) <= before {
			return
		}
		q.syncPirateVarbits(p)
		q.setPirateStage(p, 50)
	case rfdContains([]int{12460, 12461, 12462, 12463}, event.ObjectID) &&
		option == "exit" && rfdInZone(p, rfdMudskipper):
		event.Handled = true
		p81Move(p, game.Location{X: 2948, Y: 9512, Z: 1})
	case rfdContains([]int{12460, 12461, 12462, 12463}, event.ObjectID) &&
		(option == "enter" || option == "climb-down" || option == "open"):
		event.Handled = true
		if p.Inventory().GetAmount(rfdItemRock7) < 5 {
			q.play(p, rfdNpcMogreGuard, rfdRescues[2].page,
				"underwater-entering-the-underwater-cavern-entrance")
			return
		}
		p81Move(p, game.Location{X: 2948, Y: 9524, Z: 1})
		p.SetAttribute(rfdAttrPirateDive, true)
		q.syncPirateVarbits(p)
		q.setPirateStage(p, 40)
	case (event.ObjectID == 12467 || event.ObjectID == 12468) &&
		(option == "open" || option == "enter" || option == "pass-through"):
		event.Handled = true
		if q.pirateState(p)&8 == 0 {
			q.play(p, rfdNpcMogreGuard, rfdRescues[2].page,
				"underwater-trying-to-open-the-pen-door-early")
			return
		}
		if p.Inventory().GetAmount(rfdItemRock7) < 5 {
			p.SendMessage("The current is too strong; you need five rocks to stand on the sea bed.")
			return
		}
		if rfdInZone(p, rfdCrabPen) {
			p81Move(p, game.Location{X: 2975, Y: 9512, Z: 1})
		} else {
			p81Move(p, game.Location{X: 2975, Y: 9518, Z: 1})
		}
	case rfdContains([]int{12474, 12475, 12476, 12530}, event.ObjectID) &&
		(option == "climb" || option == "climb-up" || option == "use"):
		event.Handled = true
		if p.Inventory().GetAmount(rfdItemRock7) > 0 {
			p.SendMessage("You have to drop all your rocks before you can surface.")
			return
		}
		if hides := p.Inventory().GetAmount(rfdItemMudskipperHide); hides > 0 {
			p81Delete(p, rfdItemMudskipperHide, hides)
			p.SendMessage("The mudskipper hides slip away in the water. Nung wanted them before you surfaced.")
		}
		q.setPirateState(p, q.pirateState(p)&^4)
		p81Move(p, game.Location{X: 2668, Y: 3162, Z: 0})
		q.syncPirateVarbits(p)
	}
}

func (q *recipeForDisaster) nungItem(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	if p == nil || !rfdNungIDs[event.NpcID] || !rfdInZone(p, rfdUnderwater) {
		return
	}
	if event.ItemID == rfdItemMudskipperHide && !q.hasFlag(p, 4) {
		event.Handled = true
		p81Delete(p, event.ItemID, 1)
		given := p81Attr(p, rfdAttrPirateHides) + 1
		p.SetAttribute(rfdAttrPirateHides, given)
		q.syncPirateVarbits(p)
		if given >= 5 {
			q.setPirateStage(p, 60)
		} else {
			q.setPirateStage(p, 50)
		}
		q.play(p, event.NpcID, rfdRescues[2].page,
			"underwater-bringing-nung-the-mudskipper-hides")
		return
	}
	if event.ItemID == rfdItemNeedle &&
		p81Attr(p, rfdAttrPirateHides) >= 5 && rfdHas(p, rfdItemBronzeWire, 3) {
		event.Handled = true
		p81Delete(p, rfdItemNeedle, 1)
		p81Delete(p, rfdItemBronzeWire, 3)
		q.setPirateState(p, q.pirateState(p)|8)
		q.setPirateStage(p, 80)
		q.play(p, event.NpcID, rfdRescues[2].page,
			"underwater-talking-to-nung-with-the-wire-and-needle")
	}
}

type rfdBreadcrumbs struct {
	Player    *game.Player
	Available bool
}

func (q *recipeForDisaster) breadcrumbsQuery(payload any) {
	switch request := payload.(type) {
	case *rfdBreadcrumbs:
		if request.Player != nil && q.stage(request.Player) >= rfdStageOpening &&
			!q.hasFlag(request.Player, 4) {
			request.Available = true
		}
	case map[string]any:
		if p, _ := request["player"].(*game.Player); p != nil &&
			q.stage(p) >= rfdStageOpening && !q.hasFlag(p, 4) {
			request["available"] = true
		}
	}
}

func (q *recipeForDisaster) pirateFoodItems(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	if p == nil || q.stage(p) < rfdStageOpening || q.hasFlag(p, 4) {
		return
	}
	recipes := []struct {
		ingredient, tool, output int
		variant                  string
	}{
		{rfdItemRawCod, rfdItemPestle, rfdItemGroundCod,
			"finishing-up-using-raw-cod-on-a-pestle-and-mortar"},
		{rfdItemCrabMeat, rfdItemPestle, rfdItemGroundCrab,
			"finishing-up-using-crab-meat-on-a-pestle-and-mortar"},
		{rfdItemKelp, rfdItemPestle, rfdItemGroundKelp,
			"finishing-up-using-kelp-on-a-pestle-and-mortar"},
		{rfdItemBread, rfdItemKnife, rfdItemBreadcrumbs,
			"finishing-up-using-a-knife-on-bread"},
	}
	for _, recipe := range recipes {
		if !rfdIsPair(event, recipe.ingredient, recipe.tool) {
			continue
		}
		event.Handled = true
		p81Delete(p, recipe.ingredient, 1)
		p81Give(p, recipe.output, 1)
		q.play(p, rfdNpcCook, rfdRescues[2].page, recipe.variant)
		return
	}
	pieces := []int{
		rfdItemGroundCod, rfdItemGroundKelp,
		rfdItemGroundCrab, rfdItemBreadcrumbs,
	}
	if rfdContains(pieces, event.UsedItemID) &&
		rfdContains(pieces, event.UsedWithItemID) {
		event.Handled = true
		for _, id := range pieces {
			if !rfdHas(p, id, 1) {
				p.SendMessage("The recipe calls for ground cod, ground kelp, ground giant crab meat and breadcrumbs.")
				return
			}
		}
		for _, id := range pieces {
			p81Delete(p, id, 1)
		}
		p81Give(p, rfdItemRawFishcake, 1)
		q.setPirateStage(p, 90)
		q.play(p, rfdNpcCook, rfdRescues[2].page,
			"finishing-up-combining-the-ingredients")
	}
}

func (q *recipeForDisaster) pirateRange(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if p == nil || event.ItemID != rfdItemRawFishcake ||
		!rfdRangeIDs[event.ObjectID] || q.pirateState(p)&16 == 0 {
		return
	}
	event.Handled = true
	p81Delete(p, rfdItemRawFishcake, 1)
	burnChance := float64(31-rfdLevel(p, game.SkillCooking)) * 0.015
	if burnChance < 0 {
		burnChance = 0
	}
	if burnChance > 0.75 {
		burnChance = 0.75
	}
	result := rfdItemCookedFishcake
	if float64(p81RandInt(10000))/10000 < burnChance {
		result = rfdItemBurntFishcake
	}
	rfdAddItem(p, result)
	if result == rfdItemCookedFishcake {
		q.setPirateStage(p, 100)
	} else {
		q.setPirateStage(p, 90)
	}
	q.play(p, rfdNpcCook, rfdRescues[2].page, "finishing-up-cooking-a-fishcake")
}

// ---- opening: fruit blast ----

func (q *recipeForDisaster) fruitBlast(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	if p == nil || q.stage(p) != rfdStageStarted {
		return
	}
	if rfdIsPair(event, rfdItemFruitBlast, rfdItemAshes) {
		event.Handled = true
		q.play(p, rfdNpcCook, rfdPage, "d-j-vu-using-ashes-on-a-fruit-blast")
		return
	}
	cuts := map[int]int{
		rfdItemPineapple: rfdItemPineappleChunk,
		rfdItemLemon:     rfdItemLemonSlices,
		rfdItemOrange:    rfdItemOrangeSlices,
	}
	fruit := 0
	if event.UsedItemID == rfdItemKnife {
		fruit = event.UsedWithItemID
	} else if event.UsedWithItemID == rfdItemKnife {
		fruit = event.UsedItemID
	}
	if output, ok := cuts[fruit]; ok {
		event.Handled = true
		if !rfdHasSpace(p) {
			p.SendMessage("You need an empty inventory slot to cut that fruit.")
			return
		}
		p81Delete(p, fruit, 1)
		p81Give(p, output, 1)
		return
	}
	if event.UsedItemID != rfdItemShaker && event.UsedWithItemID != rfdItemShaker {
		return
	}
	ingredients := []int{
		rfdItemPineappleChunk, rfdItemLemonSlices, rfdItemOrangeSlices,
	}
	for _, id := range ingredients {
		if !rfdHas(p, id, 1) {
			p.SendMessage("You need a cocktail shaker, pineapple, lemon and orange slices to make a fruit blast.")
			return
		}
	}
	if !rfdHasSpace(p) {
		p.SendMessage("You need a cocktail shaker, pineapple, lemon and orange slices to make a fruit blast.")
		return
	}
	event.Handled = true
	for _, id := range ingredients {
		p81Delete(p, id, 1)
	}
	p81Give(p, rfdItemFruitBlast, 1)
	p.SendMessage("You shake the ingredients together to make a fruit blast.")
}

// ---- Goblin generals ----

func (q *recipeForDisaster) goblinLadder(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if p == nil || q.stage(p) < rfdStageOpening {
		return false
	}
	option := rfdOption(event)
	// The village entrance and its cellar are unrelated
	// map squares; link the mapped ends explicitly.
	if event.ObjectID == 12389 && option == "climb-down" &&
		event.Location.X == 2960 && event.Location.Y == 3507 {
		dest := game.Location{X: 2980, Y: 9871, Z: 0}
		q.api.EmitCustomEvent("ladders:climbDown",
			&ladders.ClimbEvent{Player: p, Destination: &dest})
		event.Handled = true
		return true
	}
	if event.ObjectID == 12391 && option == "climb-up" &&
		event.Location.X == 2981 && event.Location.Y == 9876 {
		dest := game.Location{X: 2960, Y: 3506, Z: 0}
		q.api.EmitCustomEvent("ladders:climbUp",
			&ladders.ClimbEvent{Player: p, Destination: &dest})
		event.Handled = true
		return true
	}
	return false
}

func (q *recipeForDisaster) goblinIngredientsItem(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	if p == nil || q.stage(p) < rfdStageOpening || q.hasFlag(p, 2) {
		return
	}
	dyes := []int{rfdItemBlueDye, rfdItemBlackDye, rfdItemGreenDye, rfdItemPurpleDye}
	if (event.UsedItemID == rfdItemOrangeSlices ||
		event.UsedWithItemID == rfdItemOrangeSlices) &&
		(rfdContains(dyes, event.UsedItemID) ||
			rfdContains(dyes, event.UsedWithItemID)) {
		dye := event.UsedItemID
		if !rfdContains(dyes, dye) {
			dye = event.UsedWithItemID
		}
		event.Handled = true
		p81Delete(p, rfdItemOrangeSlices, 1)
		p81Delete(p, dye, 1)
		rfdAddItem(p, rfdItemDyedOrange)
		return
	}
	spices := []int{rfdItemSpice, rfdItemGnomeSpice}
	if (event.UsedItemID == rfdItemFishingBait ||
		event.UsedWithItemID == rfdItemFishingBait) &&
		(rfdContains(spices, event.UsedItemID) ||
			rfdContains(spices, event.UsedWithItemID)) {
		spice := event.UsedItemID
		if !rfdContains(spices, spice) {
			spice = event.UsedWithItemID
		}
		event.Handled = true
		p81Delete(p, rfdItemFishingBait, 1)
		p81Delete(p, spice, 1)
		rfdAddItem(p, rfdItemSpicyMaggots)
		return
	}
	if rfdIsPair(event, rfdItemKnife, rfdItemOrange) {
		event.Handled = true
		if !rfdHasSpace(p) {
			p.SendMessage("You need an empty inventory slot to slice the orange.")
			return
		}
		p81Delete(p, rfdItemOrange, 1)
		rfdAddItem(p, rfdItemOrangeSlices)
		return
	}
	if rfdIsPair(event, rfdItemBread, rfdItemBucketWater) {
		event.Handled = true
		p81Delete(p, rfdItemBread, 1)
		p81Delete(p, rfdItemBucketWater, 1)
		rfdAddItem(p, rfdItemSoggyBread)
		rfdAddItem(p, rfdItemBucket)
	}
}

func (q *recipeForDisaster) goblinIngredientsObject(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if p == nil || q.stage(p) < rfdStageOpening || q.hasFlag(p, 2) {
		return
	}
	if event.ItemID == rfdItemCharcoal &&
		(event.ObjectID == 692 || event.ObjectID == 2024) {
		event.Handled = true
		p81Delete(p, rfdItemCharcoal, 1)
		p.SetAttribute(rfdAttrGoblinState, q.goblinState(p)|2)
		q.setGoblinStage(p, 15)
	}
}

// ---- Mountain Dwarf ----

func (q *recipeForDisaster) dwarfItems(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	if p == nil || q.stage(p) < rfdStageOpening || q.hasFlag(p, 1) {
		return
	}
	if rfdIsPair(event, rfdItemCoins, rfdItemAsgarnianAle) {
		event.Handled = true
		p81Delete(p, rfdItemCoins, 1)
		p81Delete(p, rfdItemAsgarnianAle, 1)
		rfdAddItem(p, rfdItemAsgoldianAle)
	}
}

func (q *recipeForDisaster) refuseHotCake(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	if p == nil || event.NpcID != rfdNpcMountainDwarf ||
		event.ItemID != rfdItemRockCake || q.stage(p) < rfdStageOpening {
		return
	}
	event.Handled = true
	if rfdEquippedID(p, game.HandsSlot) == rfdItemIceGloves {
		p81Delete(p, rfdItemRockCake, 1)
		rfdAddItem(p, rfdItemRockCakeCool)
		q.play(p, event.NpcID, rfdRescues[0].page,
			"getting-the-recipe-cooling-the-rock-cake-by-wearing-ice-gloves")
	} else {
		q.play(p, event.NpcID, rfdRescues[0].page,
			"getting-the-recipe-attempting-to-free-the-dwarf-with-a-hot-rock-cake")
	}
}

func (q *recipeForDisaster) coolCakeIcefiend(event *plugins.NpcDeathEvent) {
	p := event.Killer
	if p == nil || !rfdContains([]int{3140, 4813, 7586}, event.NpcID) ||
		!rfdHas(p, rfdItemRockCake, 1) {
		return
	}
	p81Delete(p, rfdItemRockCake, 1)
	rfdAddItem(p, rfdItemRockCakeCool)
	q.play(p, event.NpcID, rfdRescues[0].page,
		"getting-the-recipe-cooling-the-rock-cake-by-killing-an-icefiend")
}

// ---- Skrach Uglogwee ----

func (q *recipeForDisaster) skrachReady(p *game.Player) bool {
	return q.stage(p) >= rfdStageOpening && !q.hasFlag(p, 32) &&
		q.skrachState(p)&1 != 0
}

var rfdBellows = []int{rfdItemBellows, rfdItemBellows3, rfdItemBellows2, rfdItemBellows1}
var rfdBellowsCharged = []int{rfdItemBellows3, rfdItemBellows2, rfdItemBellows1}

func (q *recipeForDisaster) skrachItems(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	if p == nil || !q.skrachReady(p) {
		return
	}
	if (rfdContains(rfdBellows, event.UsedItemID) &&
		event.UsedWithItemID == rfdItemBloatedToad) ||
		(rfdContains(rfdBellows, event.UsedWithItemID) &&
			event.UsedItemID == rfdItemBloatedToad) {
		event.Handled = true
		filled := event.UsedItemID
		if !rfdContains(rfdBellows, filled) {
			filled = event.UsedWithItemID
		}
		if !rfdContains(rfdBellowsCharged, filled) {
			p.SendMessage("The ogre bellows need to be filled with swamp bubbles first.")
			return
		}
		if !rfdHas(p, rfdItemRock, 1) || !rfdHas(p, rfdItemBallOfWool, 1) {
			p.SendMessage("A rock and a ball of wool will hold the balloon toad together.")
			return
		}
		p81Delete(p, filled, 1)
		p81Delete(p, rfdItemBloatedToad, 1)
		p81Delete(p, rfdItemRock, 1)
		p81Delete(p, rfdItemBallOfWool, 1)
		p81Give(p, rfdItemBalloonToad, 1)
		q.setSkrachStage(p, 140)
		return
	}
	if rfdIsPair(event, rfdItemRawChompy, rfdItemIronSpit) {
		event.Handled = true
		if !rfdHasSpace(p) {
			return
		}
		p81Delete(p, rfdItemRawChompy, 1)
		p81Give(p, rfdItemSkewered, 1)
	}
}

func (q *recipeForDisaster) skrachObjects(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if p == nil || !q.skrachReady(p) {
		return
	}
	option := rfdOption(event)
	rocks := []int{3265, 11385, 12564, 12565, 12566, 12567}
	if rfdContains(rocks, event.ObjectID) &&
		(option == "mine" || option == "take" || option == "search") {
		event.Handled = true
		if !rfdHasSpace(p) {
			p.SendMessage("You need an empty inventory slot to carry a rock.")
			return
		}
		p81Give(p, rfdItemRock, 1)
		q.setSkrachStage(p, 130)
		return
	}
	if rfdContains([]int{12554, 2515, 2516}, event.ObjectID) &&
		(option == "board" || option == "travel" || option == "cross") {
		event.Handled = true
		if q.skrachState(p)&4 == 0 || !rfdHas(p, rfdItemCookedChompy, 1) {
			p.SendMessage("Rantz needs a cooked chompy before his boat will take you to the Feldip Hills.")
			return
		}
		p81Delete(p, rfdItemCookedChompy, 1)
		p81Move(p, game.Location{X: 2630, Y: 2981, Z: 0})
		q.setSkrachBit(p, 8)
		q.setSkrachStage(p, 90)
		q.play(p, 14793, rfdRescues[5].page,
			"ranting-with-rantz-talking-to-rantz-after-arriving-on-the-ogre-boat")
	}
}

type rfdGasCollected struct {
	Player *game.Player
}

func (q *recipeForDisaster) skrachGasCollected(payload any) {
	var p *game.Player
	switch event := payload.(type) {
	case *rfdGasCollected:
		p = event.Player
	case map[string]any:
		p, _ = event["player"].(*game.Player)
	}
	if p == nil || !q.skrachReady(p) {
		return
	}
	q.setSkrachStage(p, 110)
}

func rfdNearFeldip(p *game.Player) bool {
	loc := p.Location()
	return loc.X >= 2510 && loc.X <= 2670 && loc.Y >= 2890 && loc.Y <= 3050
}

func (q *recipeForDisaster) skrachItemOnObject(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if p == nil || !q.skrachReady(p) {
		return
	}
	axes := []int{1351, 1349, 1353, 1361, 1355, 1357, 1359, 6739}
	rantzTree := event.ObjectID == 10819 &&
		event.Location.X == 2652 && event.Location.Y == 2960
	if (rantzTree || rfdContains([]int{1296, 1297, 9663, 30837}, event.ObjectID)) &&
		rfdContains(axes, event.ItemID) && rfdNearFeldip(p) {
		event.Handled = true
		state := q.skrachState(p)
		if state&2 == 0 {
			q.setSkrachBit(p, 2)
			q.setSkrachStage(p, 50)
			q.play(p, 14793, rfdRescues[5].page,
				"ranting-with-rantz-trimming-the-log-s-roots")
		} else if state&4 == 0 {
			q.setSkrachBit(p, 4)
			q.setSkrachStage(p, 60)
			q.play(p, 14793, rfdRescues[5].page,
				"ranting-with-rantz-hollowing-out-the-boat")
		}
		return
	}
	if rfdContains([]int{684, 735, 30667, 33640}, event.ObjectID) &&
		rfdContains(rfdBellows, event.ItemID) {
		event.Handled = true
		current := 0
		for _, id := range []int{
			rfdItemBellows, rfdItemBellows1, rfdItemBellows2, rfdItemBellows3,
		} {
			if p.Inventory().GetAmount(id) > 0 {
				current = id
				break
			}
		}
		if current == rfdItemBellows {
			p81Delete(p, current, 1)
			p81Give(p, rfdItemBellows3, 1)
			q.setSkrachStage(p, 110)
		} else {
			p.SendMessage("Your ogre bellows are already full of swamp bubbles.")
		}
		return
	}
	spitRoasts := []int{3372, 3373, 3374, 3375, 3382, 3383, 12561, 12562, 12563}
	if id, ok := q.rt.gamevalID("loc",
		"multi_chompybird_spitroast_entity"); ok {
		spitRoasts = append(spitRoasts, id)
	}
	burn := func() bool {
		chance := float64(41-rfdLevel(p, game.SkillCooking)) * 0.02
		if chance < 0 {
			chance = 0
		}
		return float64(p81RandInt(10000))/10000 < chance
	}
	if rfdContains(spitRoasts, event.ObjectID) &&
		event.ItemID == rfdItemSkewered {
		event.Handled = true
		p81Delete(p, rfdItemSkewered, 1)
		if burn() {
			p81Give(p, rfdItemBurntChompy, 1)
		} else {
			p81Give(p, rfdItemCookedChompy, 1)
		}
		return
	}
	if rfdContains(spitRoasts, event.ObjectID) &&
		event.ItemID == rfdItemRawJubbly {
		event.Handled = true
		p81Delete(p, rfdItemRawJubbly, 1)
		if burn() {
			p81Give(p, rfdItemBurntJubbly, 1)
			q.setSkrachStage(p, 150)
		} else {
			p81Give(p, rfdItemCookedJubbly, 1)
			q.setSkrachStage(p, 160)
		}
		return
	}
	if rfdContains([]int{3769, 3775, 4265, 4266, 5249, 5499, 5981},
		event.ObjectID) && event.ItemID == rfdItemSkewered {
		event.Handled = true
		p81Delete(p, rfdItemSkewered, 1)
		cooked := rfdItemCookedChompy
		if burn() {
			cooked = rfdItemBurntChompy
		}
		p81Give(p, cooked, 1)
		loc := p.Location()
		if cooked == rfdItemCookedChompy && loc.X >= 2700 && loc.Y < 3300 {
			q.setSkrachBit(p, 16)
			q.setSkrachStage(p, 80)
			q.play(p, rfdNpcOgreBoat, rfdRescues[5].page,
				"ranting-with-rantz-after-cooking-the-chompy-on-the-beach")
		}
	}
}

func (q *recipeForDisaster) skrachToad(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	if p == nil || event.NpcID != rfdNpcSwampToad ||
		!rfdContains(rfdBellows, event.ItemID) || !q.skrachReady(p) {
		return
	}
	event.Handled = true
	if !rfdContains(rfdBellowsCharged, event.ItemID) {
		p.SendMessage("Fill the ogre bellows with swamp bubbles first.")
		return
	}
	if !rfdHasSpace(p) {
		p.SendMessage("You need an empty inventory slot for the bloated toad.")
		return
	}
	next := rfdItemBellows
	switch event.ItemID {
	case rfdItemBellows3:
		next = rfdItemBellows2
	case rfdItemBellows2:
		next = rfdItemBellows1
	}
	p81Delete(p, event.ItemID, 1)
	p81Give(p, next, 1)
	p81Give(p, rfdItemBloatedToad, 1)
	q.setSkrachStage(p, 120)
}

func (q *recipeForDisaster) skrachDrop(p *game.Player) {
	if q.stage(p) < rfdStageOpening {
		p.SendMessage("You should speak to Rantz before hunting a jubbly.")
		return
	}
	if q.hasFlag(p, 32) {
		p.SendMessage("Skrach has already been rescued.")
		return
	}
	if q.skrachState(p)&1 == 0 {
		p.SendMessage("Talk to Rantz about the balloon toad before setting it out.")
		return
	}
	loc := p.Location()
	if loc.X < 2510 || loc.X > 2670 || loc.Y < 2890 || loc.Y > 3050 {
		p.SendMessage("Rantz said to place the balloon toad near his cave or the Feldip Hills chompy grounds.")
		return
	}
	p81Delete(p, rfdItemBalloonToad, 1)
	q.setSkrachStage(p, 150)
	npc := p81SpawnOwner(q.api, rfdNpcJubbly,
		game.Location{X: loc.X + 1, Y: loc.Y, Z: loc.Z}, p)
	if npc != nil {
		q.jubbly[p] = npc
	}
	p.SendMessage("You place the balloon toad on the ground. A Jubbly bird swoops down!")
}

func (q *recipeForDisaster) skrachDropAction(
	event *plugins.PluginItemActionEvent) bool {
	if event.Player == nil || event.ItemID != rfdItemBalloonToad {
		return false
	}
	event.Handled = true
	q.skrachDrop(event.Player)
	return true
}

func (q *recipeForDisaster) skrachDropPolicy(event *plugins.ItemDropEvent) {
	if event == nil || event.Player == nil ||
		event.ItemID != rfdItemBalloonToad {
		return
	}
	event.Handled = true
	q.skrachDrop(event.Player)
}

func (q *recipeForDisaster) jubblyDeath(event *plugins.NpcDeathEvent) {
	p := event.Killer
	if p == nil || q.jubbly[p] != event.NPC ||
		!rfdContains([]int{4863, 4864, 15114}, event.NpcID) ||
		q.hasFlag(p, 32) || q.skrachState(p)&1 == 0 {
		return
	}
	delete(q.jubbly, p)
	if rfdHasSpace(p) {
		p81Give(p, rfdItemRawJubbly, 1)
	} else {
		p81Drop(p, rfdItemRawJubbly, 1, p.Location())
	}
	p.SendMessage("You pluck the raw jubbly from the bird.")
}

func (q *recipeForDisaster) ogreHuntingGear(event *plugins.CanAttackEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	p := event.Attacker.AsPlayer()
	if p == nil || q.jubbly[p] == nil ||
		event.Target.AsNPC() != q.jubbly[p] {
		return
	}
	weapon := rfdEquippedID(p, game.WeaponSlot)
	arrows := rfdEquippedID(p, game.AmmunitionSlot)
	if (weapon != rfdItemOgreBow && weapon != rfdItemCompOgreBow) ||
		arrows != rfdItemOgreArrow {
		allow := false
		event.Allow = &allow
		p.SendMessage("Jubblies can only be hunted with an ogre bow and ogre arrows.")
	}
}

// ---- Sir Amik Varze ----

func (q *recipeForDisaster) amikItems(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	if p == nil || q.stage(p) < rfdStageOpening || q.hasFlag(p, 64) {
		return
	}
	recipes := [][3]int{
		{rfdItemBucketOfMilk, rfdItemPotOfCream, rfdItemMilkyMixture},
		{rfdItemPotCornflour, rfdItemMilkyMixture, rfdItemCornflourMix},
		{rfdItemVanillaPod, rfdItemCornflourMix, rfdItemBrulee},
		{rfdItemChickenEgg, rfdItemBrulee, rfdItemBrulee2},
		{rfdItemCinnamon, rfdItemBrulee2, rfdItemBrulee3},
	}
	for _, recipe := range recipes {
		if !rfdIsPair(event, recipe[0], recipe[1]) {
			continue
		}
		event.Handled = true
		if !rfdHasSpace(p) {
			p.SendMessage("You need an empty inventory slot to combine the ingredients.")
			return
		}
		p81Delete(p, recipe[0], 1)
		p81Delete(p, recipe[1], 1)
		p81Give(p, recipe[2], 1)
		return
	}
	if rfdIsPair(event, rfdItemDramenBranch, rfdItemPestle) {
		event.Handled = true
		if !rfdHasSpace(p) {
			p.SendMessage("You need an empty inventory slot to grind the dramen branch.")
			return
		}
		p81Delete(p, rfdItemDramenBranch, 1)
		p81Give(p, rfdItemCinnamon, 1)
	}
}

func (q *recipeForDisaster) amikObjects(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if p == nil || q.stage(p) < rfdStageOpening || q.hasFlag(p, 64) {
		return
	}
	option := rfdOption(event)
	if event.ObjectID == 12239 && (option == "pick" || option == "search") {
		event.Handled = true
		if !rfdHasSpace(p) {
			p.SendMessage("You need an empty inventory slot to pick the vanilla pod.")
			return
		}
		p81Give(p, rfdItemVanillaPod, 1)
	}
}

func (q *recipeForDisaster) evilChickenShrine(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if p == nil || event.ObjectID != 12093 ||
		event.ItemID != rfdItemRawChicken || q.stage(p) < rfdStageOpening {
		return
	}
	// The lair stays open after Amik is freed; the egg is
	// no longer needed then.
	if q.hasFlag(p, 64) {
		event.Handled = true
		p81Delete(p, rfdItemRawChicken, 1)
		p81Move(p, rfdChickenEntry)
		return
	}
	if p81Attr(p, rfdAttrAmikState) != 1 {
		return
	}
	event.Handled = true
	npc := q.evilChicken[p]
	if npc != nil && !npc.IsRegistered() {
		delete(q.evilChicken, p)
		npc = nil
	}
	if npc == nil {
		npc = p81SpawnOwner(q.api, 1870, rfdChickenBoss, p)
	}
	if npc == nil {
		p.SendMessage("The shrine's magic falters. Your raw chicken is unharmed; try again shortly.")
		return
	}
	p81Delete(p, rfdItemRawChicken, 1)
	q.evilChicken[p] = npc
	p81Move(p, rfdChickenEntry)
}

func (q *recipeForDisaster) dragonToken(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if p == nil || event.Option != "Rub" ||
		event.ItemID != rfdItemDragonToken ||
		q.stage(p) < rfdStageOpening || q.hasFlag(p, 64) {
		return false
	}
	event.Handled = true
	loc := p.Location()
	lumbridge := loc.X >= 3200 && loc.X <= 3260 && loc.Y >= 3170 && loc.Y <= 3260
	zanaris := loc.X >= 2350 && loc.X <= 2470 && loc.Y >= 4300 && loc.Y <= 4500
	if !lumbridge && !zanaris {
		q.play(p, rfdNpcAmik3, rfdRescues[6].page,
			"finding-the-lair-rubbing-dragon-token-while-not-in-zanaris-or-lumbridge")
		return true
	}
	npc := p81SpawnOwner(q.api, rfdNpcKklik,
		game.Location{X: loc.X + 1, Y: loc.Y, Z: loc.Z}, p)
	if npc != nil {
		q.fairyDragon[p] = npc
	}
	q.play(p, rfdNpcKklik, rfdRescues[6].page,
		"finding-the-lair-rubbing-dragon-token-while-in-zanaris-or-lumbridge")
	return true
}

func (q *recipeForDisaster) amikCombatDrop(event *plugins.NpcDeathEvent) {
	p := event.Killer
	if p == nil || q.stage(p) < rfdStageOpening || q.hasFlag(p, 64) {
		return
	}
	if q.evilChicken[p] == event.NPC && rfdChickenIDs[event.NpcID] {
		delete(q.evilChicken, p)
		p.SetAttribute(rfdAttrAmikChicken, true)
		q.syncAmikVarbits(p)
		if rfdHasSpace(p) {
			p81Give(p, rfdItemChickenEgg, 1)
		} else {
			p81Drop(p, rfdItemChickenEgg, 1, p.Location())
		}
	} else if rfdDragonIDs[event.NpcID] &&
		p81Attr(p, rfdAttrAmikState) == 1 &&
		rfdInZone(p, rfdChickenLair) && !rfdOwns(p, rfdItemDragonToken) {
		p.SetAttribute(rfdAttrAmikDragon, true)
		q.syncAmikVarbits(p)
		if rfdHasSpace(p) {
			p81Give(p, rfdItemDragonToken, 1)
		} else {
			p81Drop(p, rfdItemDragonToken, 1, p.Location())
		}
	}
}

// amikQuestItemDrop: this quest is the dragon token's
// only source, so the shared drop table never rolls it.
func (q *recipeForDisaster) amikQuestItemDrop(payload any) {
	event, ok := payload.(*npcdrops.QuestItemEvent)
	if !ok || event == nil || event.ItemID != rfdItemDragonToken {
		return
	}
	allowed := false
	event.Allowed = &allowed
}

// ---- King Awowogei ----

func (q *recipeForDisaster) awoOffer(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	if p == nil || rfdWiseMonkeys[event.NpcID] == 0 ||
		q.stage(p) < rfdStageOpening || q.hasFlag(p, 128) ||
		(event.ItemID != rfdItemRedBanana && event.ItemID != rfdItemTchikiNuts) {
		return
	}
	event.Handled = true
	page := rfdRescues[7].page
	if !q.hasMonkeySpeech(p) {
		q.play(p, event.NpcID, page,
			"ape-atoll-talking-to-the-wise-monkeys-without-an-amulet")
		return
	}
	if event.ItemID == rfdItemRedBanana {
		if q.awoState(p)&16 == 0 {
			p81Delete(p, rfdItemRedBanana, 1)
			p.SetAttribute(rfdAttrAwoState, q.awoState(p)|16)
			q.syncAwoVarbits(p)
			if q.awoState(p)&48 == 48 {
				if rfdHas(p, rfdItemSnakeCorpse, 1) {
					q.setAwoStage(p, 20)
				} else {
					q.setAwoStage(p, 15)
				}
			}
			q.play(p, event.NpcID, page,
				"ape-atoll-showing-the-wise-monkeys-the-wrong-ingredients-banana")
			return
		}
		q.play(p, event.NpcID, page,
			"ape-atoll-showing-the-wise-monkeys-the-wrong-ingredients-talking-to-them-again")
		return
	}
	if q.awoState(p)&32 == 0 {
		p81Delete(p, rfdItemTchikiNuts, 1)
		p.SetAttribute(rfdAttrAwoState, q.awoState(p)|32)
		q.syncAwoVarbits(p)
		if q.awoState(p)&48 == 48 {
			if rfdHas(p, rfdItemSnakeCorpse, 1) {
				q.setAwoStage(p, 20)
			} else {
				q.setAwoStage(p, 15)
			}
		}
		q.play(p, event.NpcID, page,
			"ape-atoll-showing-the-wise-monkeys-the-wrong-ingredients-nuts")
		return
	}
	q.play(p, event.NpcID, page,
		"ape-atoll-showing-the-wise-monkeys-the-wrong-ingredients-talking-to-them-again")
}

func (q *recipeForDisaster) awoItems(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	if p == nil || q.stage(p) < rfdStageOpening || q.hasFlag(p, 128) {
		return
	}
	if rfdIsPair(event, rfdItemKnife, rfdItemRedBanana) {
		event.Handled = true
		if !rfdHasSpace(p) {
			p.SendMessage("You need an empty inventory slot to slice the red banana.")
			return
		}
		p81Delete(p, rfdItemRedBanana, 1)
		p81Give(p, rfdItemSlicedBanana, 1)
		return
	}
	if rfdIsPair(event, rfdItemPestle, rfdItemTchikiNuts) {
		event.Handled = true
		if !rfdHasSpace(p) {
			p.SendMessage("You need an empty inventory slot to grind the tchiki monkey nuts.")
			return
		}
		p81Delete(p, rfdItemTchikiNuts, 1)
		p81Give(p, rfdItemTchikiPaste, 1)
		return
	}
	slice := event.UsedItemID == rfdItemSlicedBanana ||
		event.UsedWithItemID == rfdItemSlicedBanana
	paste := event.UsedItemID == rfdItemTchikiPaste ||
		event.UsedWithItemID == rfdItemTchikiPaste
	corpse := event.UsedItemID == rfdItemSnakeCorpse ||
		event.UsedWithItemID == rfdItemSnakeCorpse
	if !(slice || paste) || !corpse {
		return
	}
	event.Handled = true
	stuffing := p81Attr(p, rfdAttrAwoStuffing)
	if slice && stuffing&1 == 0 {
		p81Delete(p, rfdItemSlicedBanana, 1)
		stuffing |= 1
		p.SetAttribute(rfdAttrAwoStuffing, stuffing)
		p.SendMessage("You stuff the sliced red banana into the snake corpse.")
	}
	if paste && stuffing&2 == 0 {
		p81Delete(p, rfdItemTchikiPaste, 1)
		stuffing |= 2
		p.SetAttribute(rfdAttrAwoStuffing, stuffing)
		p.SendMessage("You stuff the tchiki monkey nut paste into the snake corpse.")
	}
	if stuffing&3 == 3 && rfdHas(p, rfdItemSnakeCorpse, 1) {
		p81Delete(p, rfdItemSnakeCorpse, 1)
		p81Give(p, rfdItemRawStuffedSnake, 1)
		p.SetAttribute(rfdAttrAwoStuffing, 0)
		p.SendMessage("The snake is now stuffed with red banana and tchiki paste.")
	}
}

var rfdTchikiBushes = []int{15573, 16059}

var rfdHotRocks = map[int]bool{
	16077: true, 16078: true, 16079: true, 16080: true, 26175: true,
}

func (q *recipeForDisaster) awoItemOnObject(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if p == nil || q.stage(p) < rfdStageOpening || q.hasFlag(p, 128) {
		return
	}
	if event.ItemID == rfdItemRope &&
		rfdContains([]int{15578, 15579, 15580}, event.ObjectID) {
		event.Handled = true
		if !rfdContains(rfdGorillaGreegrees, rfdEquippedID(p, game.WeaponSlot)) {
			p.SendMessage("You need a gorilla greegree to climb the red banana tree.")
			return
		}
		if p81Attr(p, rfdAttrAwoState)&63 != 63 {
			p.SendMessage("The wise monkeys have not told you why a red banana is needed.")
			return
		}
		if !rfdHasSpace(p) {
			p.SendMessage("You need an empty inventory slot for the red banana.")
			return
		}
		p81Give(p, rfdItemRedBanana, 1)
		p.SetAttribute(rfdAttrAwoState, q.awoState(p)|rfdAwoRedTree)
		q.syncAwoVarbits(p)
		return
	}
	if event.ItemID == rfdItemRawStuffedSnake && rfdHotRocks[event.ObjectID] {
		event.Handled = true
		if rfdLevel(p, game.SkillCooking) < 70 {
			p.SendMessage("You need level 70 Cooking to cook the stuffed snake.")
			return
		}
		if !rfdContains(rfdZombieGreegrees, rfdEquippedID(p, game.WeaponSlot)) {
			p.SendMessage("You need a zombie monkey greegree to use the hot rocks.")
			return
		}
		loc := p.Location()
		if loc.X < 3050 || loc.X > 3062 || loc.Y < 5478 || loc.Y > 5492 {
			p.SendMessage("These rocks are not part of the hot coal cavern.")
			return
		}
		p81Delete(p, rfdItemRawStuffedSnake, 1)
		burnChance := float64(70-rfdLevel(p, game.SkillCooking)) * 0.025
		if burnChance < 0 {
			burnChance = 0
		}
		if float64(p81RandInt(10000))/10000 < burnChance {
			p81Give(p, rfdItemOddSnake, 1)
			q.setAwoStage(p, 30)
		} else {
			p81Give(p, rfdItemStuffedSnake, 1)
			q.setAwoStage(p, 40)
		}
	}
}

func (q *recipeForDisaster) awoObjectRoute(event *plugins.ObjectRouteEvent) {
	p := event.Player
	if p == nil || q.stage(p) < rfdStageOpening || q.hasFlag(p, 128) {
		return
	}
	if rfdContains([]int{15578, 15579, 15580}, event.ObjectID) ||
		rfdHotRocks[event.ObjectID] {
		// The rope and snake are used from beside the
		// object; no exact destination tile is needed.
		loc := p.Location()
		if rfdDistance(loc, event.SourceLocation) <= 2 {
			event.Destination = &loc
		}
		return
	}
	if event.ObjectID == 16100 && event.SourceLocation.X == 3069 &&
		event.SourceLocation.Y == 5485 {
		loc := p.Location()
		if loc.X <= 3062 {
			dest := game.Location{X: 3062, Y: 5485, Z: 0}
			event.Destination = &dest
		}
	}
}

func (q *recipeForDisaster) awoObjects(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if p == nil || q.stage(p) < rfdStageOpening || q.hasFlag(p, 128) {
		return
	}
	option := rfdOption(event)
	switch {
	case event.ObjectID == 15491 && option == "enter":
		event.Handled = true
		// Only the recipe and the swung rope gate the hole.
		if q.awoState(p)&rfdTchikiSwung == 0 {
			p.SendMessage("Swing across the pit on the rope before entering the hole.")
			return
		}
		if q.awoState(p)&63 != 63 {
			p.SendMessage("The wise monkeys have not told you why tchiki nuts are needed.")
			return
		}
		p81Move(p, game.Location{X: 3020, Y: 5457, Z: 0})
		p.SetAttribute(rfdAttrAwoState, q.awoState(p)|rfdTchikiCave)
	case event.ObjectID == 16060 && option == "climb-up" &&
		rfdInZone(p, rfdTchikiCaveZn):
		event.Handled = true
		p81Move(p, game.Location{X: 2757, Y: 2734, Z: 0})
	case rfdContains(rfdTchikiBushes, event.ObjectID) &&
		(option == "pick" || option == "search"):
		event.Handled = true
		q.tchikiNuts(p)
	case rfdContains([]int{4771, 12327, 12347}, event.ObjectID) &&
		(option == "talk-to" || option == "inspect"):
		event.Handled = true
		q.talkKing(p)
	case event.ObjectID == 16061 && option == "enter":
		event.Handled = true
		if !rfdContains(rfdZombieGreegrees, rfdEquippedID(p, game.WeaponSlot)) {
			p.SendMessage("You need a zombie monkey greegree to enter the dungeon.")
			return
		}
		p.SetAttribute(rfdAttrAwoState, q.awoState(p)|rfdAwoDungeon)
		p81Move(p, game.Location{X: 3055, Y: 5484, Z: 0})
	case event.ObjectID == 16100 && option == "exit" &&
		rfdInZone(p, rfdHotCoalRoom):
		event.Handled = true
		if !rfdContains(rfdZombieGreegrees, rfdEquippedID(p, game.WeaponSlot)) {
			p.SendMessage("You need a zombie monkey greegree to use this exit.")
			return
		}
		p81Move(p, game.Location{X: 2808, Y: 9200, Z: 0})
	case event.ObjectID == 15572 && option == "enter":
		event.Handled = true
		p81Move(p, game.Location{X: 3019, Y: 5485, Z: 0})
	case event.ObjectID == 15571 && (option == "climb" || option == "climb-up") &&
		rfdInZone(p, rfdSnakeHole):
		event.Handled = true
		dest := game.Location{X: 2922, Y: 2722, Z: 0}
		q.api.EmitCustomEvent("ladders:climbUp", &ladders.ClimbEvent{
			Player: p, Destination: &dest,
			OnArrival: func() {
				p.SendMessage("You climb out of the snake pit.")
			},
		})
	}
}

func (q *recipeForDisaster) tchikiNuts(p *game.Player) {
	page := rfdRescues[7].page
	if !rfdInZone(p, rfdTchikiCaveZn) || q.awoState(p)&rfdTchikiCave == 0 {
		p.SendMessage("The tchiki nut bush can only be reached through the pit entrance.")
		return
	}
	if q.awoState(p)&63 != 63 {
		q.play(p, rfdNpcKingAwowogei, page,
			"ape-atoll-taking-tchiki-nuts-before-talking-to-the-wise-monkeys")
		return
	}
	if !rfdContains(rfdNinjaGreegrees, rfdEquippedID(p, game.WeaponSlot)) {
		q.play(p, rfdNpcKingAwowogei, page,
			"ape-atoll-taking-tchiki-nuts-without-ninja-monkey-greegree")
		return
	}
	if rfdHasPetCarried(p) {
		p.SendMessage("Leave your pet behind before taking the tchiki monkey nuts.")
		return
	}
	if rfdHas(p, rfdItemTchikiNuts, 1) {
		q.play(p, rfdNpcKingAwowogei, page,
			"ape-atoll-taking-tchiki-nuts-while-having-tchiki-nuts")
		return
	}
	if !rfdHasSpace(p) {
		q.play(p, rfdNpcKingAwowogei, page,
			"ape-atoll-taking-tchiki-nuts-with-a-full-inventory")
		return
	}
	p81Give(p, rfdItemTchikiNuts, 1)
	q.syncAwoVarbits(p)
	q.play(p, rfdNpcKingAwowogei, page, "ape-atoll-taking-tchiki-nuts")
}

func (q *recipeForDisaster) talkKing(p *game.Player) {
	page := rfdRescues[7].page
	if !q.hasMonkeySpeech(p) {
		q.play(p, rfdNpcKingAwowogei, page,
			"ape-atoll-talking-to-king-awowogei-without-an-amulet")
		return
	}
	variant := "ape-atoll-talking-to-king-awowogei"
	if q.awoState(p)&64 != 0 {
		variant = "ape-atoll-talking-to-king-awowogei-again"
	}
	q.play(p, rfdNpcKingAwowogei, page, variant)
	p.SetAttribute(rfdAttrAwoState, q.awoState(p)|8|64)
	q.syncAwoVarbits(p)
}

func (q *recipeForDisaster) tchikiCourse(payload any) {
	event, ok := payload.(*agility.ObstacleEvent)
	if !ok || event == nil || event.Player == nil ||
		event.ObjectID != 15487 || q.stage(event.Player) < rfdStageOpening ||
		q.hasFlag(event.Player, 128) {
		return
	}
	event.Player.SetAttribute(rfdAttrAwoState,
		q.awoState(event.Player)|rfdTchikiSwung)
}

func (q *recipeForDisaster) tchikiClimbClaim(payload any) {
	event, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || event == nil || event.ObjectID != 15571 ||
		!rfdInZone(event.Player, rfdSnakeHole) {
		return
	}
	event.Handled = true
}

func (q *recipeForDisaster) bigSnakeDeath(event *plugins.NpcDeathEvent) {
	p := event.Killer
	if p == nil || event.NpcID != rfdNpcBigSnake ||
		q.stage(p) < rfdStageOpening || q.hasFlag(p, 128) {
		return
	}
	if !rfdOwns(p, rfdItemSnakeCorpse) {
		p.SetAttribute(rfdAttrAwoStuffing, 0)
	}
	p.SetAttribute(rfdAttrAwoState, q.awoState(p)|rfdAwoSnakeFound)
	q.syncAwoVarbits(p)
	if rfdHasSpace(p) {
		p81Give(p, rfdItemSnakeCorpse, 1)
	} else {
		p81Drop(p, rfdItemSnakeCorpse, 1, p.Location())
	}
	if p81Attr(p, rfdAttrAwoStage) >= 15 {
		q.setAwoStage(p, 20)
	}
}

// ---- custom events, interface, logout ----

type rfdRescueStatus struct {
	Player   *game.Player
	Complete map[string]bool
}

var rfdRescueStatusKeys = map[string]int{
	"mountain-dwarf": 1, "goblins": 2, "pirate-pete": 4,
	"lumbridge-guide": 8, "evil-dave": 16, "skrach-uglogwee": 32,
	"sir-amik": 64, "king-awowogei": 128,
}

func (q *recipeForDisaster) rescueStatusQuery(payload any) {
	switch request := payload.(type) {
	case *rfdRescueStatus:
		if request.Player == nil {
			return
		}
		if request.Complete == nil {
			request.Complete = map[string]bool{}
		}
		for name, flag := range rfdRescueStatusKeys {
			request.Complete[name] = q.hasFlag(request.Player, flag) ||
				q.quest.IsComplete(request.Player)
		}
	case map[string]any:
		p, _ := request["player"].(*game.Player)
		if p == nil {
			return
		}
		complete, _ := request["complete"].(map[string]bool)
		if complete == nil {
			complete = map[string]bool{}
			request["complete"] = complete
		}
		for name, flag := range rfdRescueStatusKeys {
			complete[name] = q.hasFlag(p, flag) || q.quest.IsComplete(p)
		}
	}
}

type rfdCompleteRescue struct {
	Player    *game.Player
	Name      string
	Known     bool
	Completed bool
}

func (q *recipeForDisaster) completeRescueEvent(payload any) {
	var p *game.Player
	var name string
	var setKnown, setCompleted func()
	switch request := payload.(type) {
	case *rfdCompleteRescue:
		p, name = request.Player, request.Name
		setKnown = func() { request.Known = true }
		setCompleted = func() { request.Completed = true }
	case map[string]any:
		p, _ = request["player"].(*game.Player)
		name, _ = request["name"].(string)
		setKnown = func() { request["known"] = true }
		setCompleted = func() { request["completed"] = true }
	default:
		return
	}
	if p == nil {
		return
	}
	rescue := q.rescueByFlag(map[string]int{
		"Freeing the Mountain Dwarf":  1,
		"Freeing the Goblin generals": 2,
		"Freeing Pirate Pete":         4,
		"Freeing the Lumbridge Guide": 8,
		"Freeing Evil Dave":           16,
		"Freeing Skrach Uglogwee":     32,
		"Freeing Sir Amik Varze":      64,
		"Freeing King Awowogei":       128,
		"Freeing Awowogei":            128,
	}[name])
	if rescue == nil {
		return
	}
	setKnown()
	if q.stage(p) < rfdStageOpening || q.hasFlag(p, rescue.flag) {
		return
	}
	q.completed(p, rescue.flag)
	setCompleted()
}

func (q *recipeForDisaster) interfaceClosed(payload any) {
	event, ok := payload.(*game.InterfaceClosedEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	delete(q.womActive, event.Player)
	delete(q.womPending, event.Player)
}

func (q *recipeForDisaster) stageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil ||
		event.Key != rfdQuestKey {
		return
	}
	q.syncRescueVarbits(event.Player)
}

func (q *recipeForDisaster) logoutCleanup(p *game.Player) {
	if feast := q.feasts[p]; feast != nil && !feast.finished {
		q.feastEnded(p, feast, true)
	}
	delete(q.feasts, p)
	q.hideFrozenRoom(p)
	q.clearCouncil(p)
	q.clearFinale(p)
	delete(q.jubbly, p)
	delete(q.evilChicken, p)
	delete(q.fairyDragon, p)
	delete(q.lampPending, p)
	delete(q.womActive, p)
	delete(q.womPending, p)
}

func (q *recipeForDisaster) clearFinale(p *game.Player) {
	if finale := q.finales[p]; finale != nil && finale.npc != nil {
		q.api.RemoveNpc(finale.npc)
	}
	delete(q.finales, p)
}

// ---- finale: the Culinaromancer ----

func (q *recipeForDisaster) finaleWave(p *game.Player) int {
	return p81Attr(p, rfdAttrCulinarWave)
}

func (q *recipeForDisaster) setFinaleWave(p *game.Player, wave int) {
	p.SetAttribute(rfdAttrCulinarWave, wave)
}

func (q *recipeForDisaster) ensureEntryPortal() {
	manager := q.api.GetObjectManager()
	if manager == nil {
		return
	}
	loc := game.Location{X: 3209, Y: 3218, Z: 0}
	for _, object := range manager.ObjectsAt(loc) {
		if object != nil && object.ID() == 4150 {
			return
		}
	}
	for _, object := range manager.MapObjectsAt(loc) {
		if object != nil && object.ID() == 4150 {
			return
		}
	}
	manager.Register(game.NewGameObject(4150, loc, 10, 0, nil), true)
}

func (q *recipeForDisaster) spawnFinalWave(p *game.Player, wave int) {
	q.setFinaleWave(p, wave)
	q.clearFinale(p)
	npc := p81SpawnOwner(q.api, rfdFinalWaves[wave-1], rfdFinalRoom, p)
	q.finales[p] = &rfdFinale{npc: npc, wave: wave}
	p.SendMessage("The Culinaromancer summons dessert minion " +
		strconv.Itoa(wave) + " of 6.")
	if wave == 5 {
		q.mother[p] = &rfdMother{
			npc: npc, nextColour: 30,
		}
	} else {
		delete(q.mother, p)
	}
	if npc != nil {
		if combat := npc.GetCombat(); combat != nil {
			combat.Attack(&p.Mobile)
		}
	}
}

func (q *recipeForDisaster) leaveFinalRoom(p *game.Player) {
	q.clearFinale(p)
	delete(q.mother, p)
	p81Move(p, rfdEntryPortalTile)
}

func (q *recipeForDisaster) finalePortal(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if p == nil || event.ObjectID != 4150 {
		return false
	}
	option := rfdOption(event)
	if option != "enter" && option != "enter portal" &&
		option != "use" && option != "pass-through" &&
		option != "walk-through" {
		return false
	}
	if rfdInZone(p, rfdFinalBounds) {
		event.Handled = true
		q.leaveFinalRoom(p)
		return true
	}
	loc := p.Location()
	if loc.X != 3209 || loc.Y != 3218 {
		return false
	}
	if q.flags(p) == rfdAllRescues && !q.canBeginFinale(p) {
		event.Handled = true
		p.SendMessage("You need at least 175 quest points, Desert Treasure I and Horror from the Deep before facing the Culinaromancer.")
		return true
	}
	if !q.canBeginFinale(p) {
		return false
	}
	wave := q.finaleWave(p)
	if wave != -1 && (wave < 1 || wave > 6) {
		return false
	}
	event.Handled = true
	game.DeactivatePrayers(&p.Mobile)
	p81Move(p, rfdFinalRoom)
	if wave == -1 {
		q.setFinaleWave(p, 0)
		p.SetAttribute(rfdAttrCulinarDone, false)
		q.play(p, rfdNpcAris, rfdFinalPage,
			"facing-the-culinaromancer-entering-the-portal-for-the-first-time")
		wave = 1
	}
	q.spawnFinalWave(p, wave)
	return true
}

func (q *recipeForDisaster) finaleDeath(event *plugins.NpcDeathEvent) {
	p := event.Killer
	if p == nil || !rfdFinalNPCIDs[event.NpcID] ||
		!rfdInZone(p, rfdFinalBounds) {
		return
	}
	finale := q.finales[p]
	wave := q.finaleWave(p)
	// The Mother dies under a colour variant id; only
	// the Culinaromancer wave must match exactly.
	if finale == nil || finale.npc != event.NPC || wave < 1 || wave > 6 ||
		(wave == 6 && rfdFinalWaves[wave-1] != event.NpcID) {
		return
	}
	delete(q.finales, p)
	delete(q.mother, p)
	if wave == 6 {
		q.setFinaleWave(p, 0)
		p.SetAttribute(rfdAttrCulinarDone, true)
		q.play(p, rfdNpcAris, rfdFinalPage,
			"facing-the-culinaromancer-fighting-the-culinaromancer")
		return
	}
	next := wave + 1
	variants := map[int]string{
		2: "facing-the-culinaromancer-fighting-flambeed",
		3: "facing-the-culinaromancer-fighting-karamel",
		4: "facing-the-culinaromancer-fighting-dessourt",
		5: "facing-the-culinaromancer-fighting-the-gelatinnoth-mother",
		6: "facing-the-culinaromancer-fighting-the-culinaromancer",
	}
	q.play(p, rfdNpcCulinar, rfdFinalPage, variants[next])
	q.spawnFinalWave(p, next)
}

func (q *recipeForDisaster) playerDeath(event *plugins.PlayerDeathEvent) {
	if event == nil {
		return
	}
	p := event.Player
	if p == nil || q.finaleWave(p) <= 0 {
		return
	}
	q.setFinaleWave(p, -1)
	q.clearFinale(p)
	delete(q.mother, p)
}

func (q *recipeForDisaster) prayerDisabled(event *plugins.PrayerDisabledEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if q.finaleWave(event.Player) > 0 && rfdInZone(event.Player, rfdFinalBounds) {
		disabled := true
		event.Disabled = &disabled
		if event.Message == "" {
			event.Message = "You cannot use Prayer in the Culinaromancer's dimension."
		}
	}
}

func (q *recipeForDisaster) flambeedGate(event *plugins.CanAttackEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	p := event.Attacker.AsPlayer()
	if p == nil {
		return
	}
	finale := q.finales[p]
	if finale == nil || finale.wave != 2 ||
		event.Target.AsNPC() != finale.npc ||
		rfdEquippedID(p, game.WeaponSlot) == 0 ||
		rfdEquippedID(p, game.HandsSlot) == rfdItemIceGloves {
		return
	}
	allow := false
	event.Allow = &allow
	p.SendMessage("Flambeed's heat burns your hand; you need ice gloves to wield a weapon against him.")
}

func (q *recipeForDisaster) motherTick(p *game.Player) {
	mother := q.mother[p]
	if mother == nil || mother.npc == nil || !mother.npc.IsRegistered() {
		return
	}
	mother.nextColour--
	if mother.nextColour > 0 {
		return
	}
	mother.colour = (mother.colour + 1) % len(rfdMotherColours)
	mother.nextColour = 30
	mother.npc.SetNpcTransformationID(rfdMotherColours[mother.colour].id)
	p.SendMessage("The Gelatinnoth Mother turns " +
		rfdMotherColours[mother.colour].colour + ".")
}

func (q *recipeForDisaster) motherWeakness(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	p := event.Attacker.AsPlayer()
	if p == nil {
		return
	}
	mother := q.mother[p]
	if mother == nil || event.Target.AsNPC() != mother.npc {
		return
	}
	weakness := rfdMotherColours[mother.colour]
	style := ""
	switch event.CombatType {
	case plugins.CombatTypeMagic:
		style = "magic"
		if hit, ok := event.Hit.(*game.PendingHit); ok && hit.Spell() != nil {
			spellID := hit.Spell().SpellID()
			for _, element := range []string{"air", "water", "earth", "fire"} {
				if rfdMotherSpells[element][spellID] {
					style = element
					break
				}
			}
		}
	case plugins.CombatTypeRanged:
		style = "ranged"
	case plugins.CombatTypeMelee:
		style = "melee"
	}
	allowed := style == weakness.style ||
		(weakness.style != "melee" && weakness.style != "ranged" &&
			style == "magic" && rfdMotherSpellKnown(style))
	// Generic magic hits (no spell known) keep upstream's
	// element-less fallthrough only for magic weakness.
	if style == "magic" && weakness.style != "magic" {
		allowed = false
	}
	if allowed {
		return
	}
	if damage, ok := event.Damage.(*game.HitDamage); ok && damage != nil {
		damage.SetDamage(0)
	}
	text := "The " + weakness.colour +
		" Gelatinnoth Mother can only be hurt by " +
		weakness.style + " attacks."
	if mother.lastNotice != text {
		mother.lastNotice = text
		p.SendMessage(text)
	}
}

func rfdMotherSpellKnown(style string) bool {
	return style == "air" || style == "water" ||
		style == "earth" || style == "fire"
}

func (q *recipeForDisaster) karamelHit(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	npc := event.Attacker.AsNPC()
	p := event.Target.AsPlayer()
	if npc == nil || p == nil {
		return
	}
	finale := q.finales[p]
	if finale == nil || finale.wave != 3 || finale.npc != npc {
		return
	}
	hit, ok := event.Hit.(*game.PendingHit)
	if !ok || hit == nil || hit.CombatType() != game.CombatTypeMagic ||
		!hit.IsAccurate() || hit.TotalDamage() <= 0 {
		return
	}
	for _, skill := range []int{
		game.SkillAttack, game.SkillStrength, game.SkillDefence,
		game.SkillRanged, game.SkillMagic,
	} {
		current := p.Skills().CurrentLevel(skill)
		current -= 1 + p81RandInt(3)
		if current < 0 {
			current = 0
		}
		p.Skills().SetCurrentLevelCombat(skill, current)
	}
	p.SetRunEnergy(0)
	if combat := p.GetCombat(); combat != nil {
		combat.SetSpecialPercentage(0)
	}
	p.SendMessage("You have been stunned!")
	game.StunTicks(&p.Mobile, 2, true, false)
}

// ---- opening feast cutscene ----

type rfdFeastShot struct {
	move, look [3]int
	pan        bool
}

var (
	rfdFeastOpeningShot = rfdFeastShot{[3]int{1863, 5353, 800}, [3]int{1863, 5341, 150}, false}
	rfdFeastHoracioShot = rfdFeastShot{[3]int{1863, 5346, 560}, [3]int{1863, 5341, 180}, false}
	rfdFeastSpyShot     = rfdFeastShot{[3]int{1861, 5349, 500}, [3]int{1865, 5351, 180}, false}
	rfdFeastWideShot    = rfdFeastShot{[3]int{1863, 5354, 900}, [3]int{1863, 5346, 100}, false}
)

func rfdPanShot(shot rfdFeastShot) rfdFeastShot { shot.pan = true; return shot }

// rfdFeastShots is upstream's FEAST_SHOTS, keyed by
// transcript step id; pan shots glide at rate 10/20,
// the rest cut at DefaultCameraRates.
var rfdFeastShots = map[string]rfdFeastShot{
	"XaiZ99": rfdPanShot(rfdFeastHoracioShot),
	"3Yulm_": rfdFeastSpyShot,
	"9XHwuQ": rfdFeastSpyShot,
	"8J08ap": {[3]int{1866, 5344, 450}, [3]int{1862, 5345, 110}, true},
	"6oXtXi": {[3]int{1866, 5346, 480}, [3]int{1862, 5347, 170}, true},
	"C8WkoA": {[3]int{1866, 5349, 470}, [3]int{1862, 5350, 110}, false},
	"QkbX04": {[3]int{1864, 5347, 600}, [3]int{1864, 5353, 260}, false},
	"uD2WTl": {[3]int{1861, 5348, 480}, [3]int{1865, 5349, 170}, false},
	"yFRs14": {[3]int{1861, 5346, 480}, [3]int{1865, 5347, 170}, true},
	"-ph0H8": {[3]int{1861, 5344, 480}, [3]int{1865, 5345, 180}, true},
	"SPJBD9": {[3]int{1861, 5343, 450}, [3]int{1865, 5343, 80}, false},
	"2dDdeS": rfdFeastHoracioShot,
	"lDT9yg": {[3]int{1863, 5346, 560}, [3]int{1862, 5341, 180}, false},
	"j-YkVf": {[3]int{1861, 5349, 500}, [3]int{1866, 5351, 150}, false},
	"smgzvU": {[3]int{1863, 5345, 600}, [3]int{1868, 5348, 180}, false},
	"YKM4VY": {[3]int{1863, 5347, 600}, [3]int{1863, 5341, 200}, false},
	"8R1_CN": rfdPanShot(rfdFeastWideShot),
	"44MzE_": {[3]int{1862, 5345, 600}, [3]int{1867, 5349, 180}, false},
	"keglCJ": {[3]int{1862, 5344, 650}, [3]int{1865, 5349, 150}, true},
	"UOCpz9": rfdFeastWideShot,
}

// rfdCouncilNames keys feast cast members by their
// transcript speaker name (upstream reads the cache
// definition name, which is the same string).
var rfdCouncilNames = map[int]string{
	rfdNpcMountainDwarf: "Mountain Dwarf",
	rfdNpcWartface5:     "General Wartface",
	rfdNpcBentnoze5:     "General Bentnoze",
	rfdNpcPiratePete3:   "Pirate Pete",
	rfdNpcGuide4:        "Lumbridge Guide",
	rfdNpcEvilDave3:     "Evil Dave",
	rfdNpcSkrach:        "Skrach Uglogwee",
	rfdNpcAmik3:         "Sir Amik Varze",
	rfdNpcAwowogei:      "Awowogei",
	rfdNpcAris3:         "Aris",
}

func (q *recipeForDisaster) feastActor(p *game.Player, feast *rfdFeast,
	id int, tile game.Location, face *game.Location) *game.NPC {
	if feast.scene == nil {
		return p81SpawnOwner(q.api, id, tile, p)
	}
	var srcFace *SourceTile
	if face != nil {
		srcFace = &SourceTile{X: face.X, Y: face.Y, Z: face.Z}
	}
	return q.scenes.Actor(feast.scene, id,
		SourceTile{X: tile.X, Y: tile.Y, Z: tile.Z}, srcFace)
}

func (q *recipeForDisaster) startFeast(p *game.Player) {
	q.clearCouncil(p)
	q.hideFrozenRoom(p)
	feast := &rfdFeast{cast: map[string]*game.NPC{}}
	q.feasts[p] = feast
	exit := rfdDiningExit
	feast.scene = q.scenes.Open(p, "recipe-for-disaster-feast",
		[]SceneBounds{{MinX: 1855, MaxX: 1870, MinY: 5338, MaxY: 5358, Z: 0}},
		SceneRules{
			CanTeleport: func() bool { return false },
			Process: func(actor game.AreaActor) {
				if actorPlayer := actor.AsPlayer(); actorPlayer != nil &&
					actorPlayer == p {
					q.feastProcess(p)
				}
			},
		},
		OpenOptions{Exit: &exit})
	head := game.Location{X: 1863, Y: 5341, Z: 0}
	for _, spawn := range rfdCouncilSpawns {
		if spawn.id == rfdNpcAris3 || spawn.id == rfdNpcAwowogei {
			continue
		}
		face := head
		npc := q.feastActor(p, feast, spawn.id,
			game.Location{X: spawn.x, Y: spawn.y, Z: 0}, &face)
		if npc != nil {
			feast.cast[rfdCouncilNames[spawn.id]] = npc
		}
	}
	dukeFace := game.Location{X: 1863, Y: 5348, Z: 0}
	feast.cast["Duke Horacio"] = q.feastActor(p, feast, rfdNpcDukeHoracio, head, &dukeFace)
	feast.spy = "Osman"
	spyID := rfdNpcOsman4
	if q.questComplete(p, "beneath_cursed_sands") {
		feast.spy = "Selim"
		spyID = rfdNpcSelim2
	}
	feast.cast[feast.spy] = q.feastActor(p, feast, spyID,
		game.Location{X: 1865, Y: 5351, Z: 0}, &head)
	feast.cast["Awowogei"] = q.feastActor(p, feast, rfdNpcAwowogei2,
		game.Location{X: 1866, Y: 5343, Z: 0}, &head)
	q.scenes.Controls(p, true, true)
	q.scenes.Fade(p, true)
	q.scenes.Hold(p)
	p81Move(p, game.Location{X: 1869, Y: 5348, Z: 0})
	q.rt.p81Later(p, 2, func() {
		if q.feasts[p] != feast || feast.finished {
			return
		}
		feast.camera(p, q, rfdFeastOpeningShot)
		q.scenes.Fade(p, false)
		feast.started = true
		if !q.play(p, rfdNpcDukeHoracio, rfdPage, rfdFeastVariant) {
			feast.started = false
			q.feastEnded(p, feast, false)
		}
	})
}

func (f *rfdFeast) shot(p *game.Player, q *recipeForDisaster, stepID string) {
	if shot, ok := rfdFeastShots[stepID]; ok {
		f.camera(p, q, shot)
	}
}

func (f *rfdFeast) camera(p *game.Player, q *recipeForDisaster, shot rfdFeastShot) {
	rates := DefaultCameraRates
	if shot.pan {
		rates = CameraRates{Rate: 10, Rate2: 20}
	}
	q.scenes.Camera(p,
		CameraTile{X: shot.move[0], Y: shot.move[1], Height: shot.move[2]},
		CameraTile{X: shot.look[0], Y: shot.look[1], Height: shot.look[2]},
		rates)
}

func (q *recipeForDisaster) feastCanContinue(p *game.Player, feast *rfdFeast) bool {
	return p.IsRegistered() && p.Skills().CurrentLevel(game.SkillHitpoints) > 0 &&
		!p.IsDying() && q.stage(p) == rfdStageOpening &&
		p81Flag(p, rfdAttrFeastPending) && rfdInZone(p, rfdDining)
}

func (q *recipeForDisaster) feastProcess(p *game.Player) {
	feast := q.feasts[p]
	if feast == nil || feast.finished || !feast.started ||
		feast.finishing || feast.transitioning {
		return
	}
	if manager := p.GetDialogueManager(); manager != nil && !manager.IsActive() {
		q.feastEnded(p, feast, false)
	}
}

func (q *recipeForDisaster) feastEnded(p *game.Player, feast *rfdFeast,
	logout bool) {
	if feast.finished {
		return
	}
	feast.finished = true
	q.scenes.CloseFade(p)
	if !feast.finishing {
		q.scenes.Cancel(p)
		if manager := p.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		if rfdInZone(p, rfdDining) {
			p81Move(p, rfdDiningExit)
		}
	}
	delete(q.feasts, p)
}

func (q *recipeForDisaster) finishFeast(p *game.Player, feast *rfdFeast) {
	if feast.finishing || feast.finished {
		return
	}
	feast.finishing = true
	q.scenes.Hold(p)
	q.scenes.Fade(p, true)
	q.rt.p81Later(p, 2, func() {
		if feast.finished {
			return
		}
		feast.finished = true
		p.SetAttribute(rfdAttrFeastSeen, true)
		p.SetAttribute(rfdAttrFeastPending, false)
		q.scenes.End(p, false)
		delete(q.feasts, p)
		p81Move(p, rfdCouncilEntry)
		q.syncRescueVarbits(p)
		q.spawnCouncil(p)
	})
}

func (q *recipeForDisaster) feastWait(p *game.Player, feast *rfdFeast,
	event *game.NpcDialogueActionEvent, resume func()) {
	event.End = true
	feast.transitioning = true
	q.scenes.Hold(p)
	q.rt.p81Later(p, 2, func() {
		feast.transitioning = false
		if feast.finished || !q.feastCanContinue(p, feast) {
			q.feastEnded(p, feast, false)
			return
		}
		resume()
	})
}

// resumeFeast reopens the transcript at the steps after
// the action step that paused it.
func (q *recipeForDisaster) resumeFeast(p *game.Player, feast *rfdFeast,
	steps []definition.DialogueStep, index int) {
	if index+1 >= len(steps) {
		return
	}
	rest := append([]definition.DialogueStep(nil), steps[index+1:]...)
	q.rt.startTranscriptSelect(p, rfdNpcDukeHoracio, rfdPage, rfdFeastVariant,
		nil, func([]definition.DialogueStep) []definition.DialogueStep {
			return rest
		})
}

func rfdFeastStepIndex(steps []definition.DialogueStep, id string) int {
	for i, step := range steps {
		if step.ID == id {
			return i
		}
	}
	return -1
}

func (q *recipeForDisaster) feastLine(event *game.NpcDialogueLineEvent) {
	p := event.Player
	feast := q.feasts[p]
	if feast == nil {
		return
	}
	if id := event.Step.ID; id != "" {
		feast.shot(p, q, id)
	}
	name := event.Step.Speaker
	if name == "" && event.SpeakerName != nil {
		name = *event.SpeakerName
	}
	if name == "Osman/Selim" {
		name = feast.spy
	}
	npc := feast.cast[name]
	if npc == nil {
		return
	}
	id := npc.Index
	event.SpeakerID = &id
	event.SpeakerName = &name
	// The cast member whose name is being spoken by the
	// overhead line is the actor.
	if event.Step.Presentation == "overhead" {
		event.Actors = append(event.Actors, npc)
	}
}

func (q *recipeForDisaster) seqID(name string) int {
	id, _ := q.rt.gamevalID("seq", name)
	return id
}

func (q *recipeForDisaster) feastAnimate(npc *game.NPC, seq string) {
	if npc == nil {
		return
	}
	if id := q.seqID(seq); id > 0 {
		npc.PerformAnimation(id, 0)
	}
}

func (q *recipeForDisaster) feastGraphic(npc *game.NPC, name string) {
	if npc == nil {
		return
	}
	if id, ok := q.rt.gamevalID("spotanim", name); ok && id > 0 {
		npc.PerformGraphic(id, 0, 0)
	}
}

func (q *recipeForDisaster) teleportOut(p *game.Player, feast *rfdFeast,
	npc *game.NPC, graphicOnly bool) {
	if npc == nil {
		return
	}
	if !graphicOnly {
		q.feastAnimate(npc, "human_castteleport")
	}
	q.feastGraphic(npc, "teleport_casting")
	q.rt.p81Later(p, 3, func() {
		if feast.scene != nil {
			q.scenes.RemoveActor(feast.scene, npc)
		} else {
			q.api.RemoveNpc(npc)
		}
	})
}

func (q *recipeForDisaster) feastAction(event *game.NpcDialogueActionEvent) bool {
	p := event.Player
	feast := q.feasts[p]
	if feast == nil || event.StepID == "" {
		return false
	}
	if _, ok := rfdFeastShots[event.StepID]; ok {
		feast.shot(p, q, event.StepID)
	}
	var steps []definition.DialogueStep
	if record := q.rt.transcriptRecord(rfdPage); record != nil {
		steps = record.Variants[rfdFeastVariant]
	}
	index := rfdFeastStepIndex(steps, event.StepID)
	resume := func() { q.resumeFeast(p, feast, steps, index) }
	cast := func(name string) *game.NPC { return feast.cast[name] }
	head := game.Location{X: 1863, Y: 5341, Z: 0}
	switch event.StepID {
	case "51KbmY":
		if npc := cast("Awowogei"); npc != nil {
			q.scenes.Walk(npc, SourceTile{X: 1864, Y: 5342, Z: 0})
		}
	case "uAnh15":
		q.feastAnimate(cast("Duke Horacio"), "human_unarmedkick")
		if npc := cast("Awowogei"); npc != nil {
			p81MoveNPC(npc, q.scenes.TileForMobile(npc, SourceTile{X: 1866, Y: 5343, Z: 0}))
		}
	case "wkskGX":
		if npc := cast("Awowogei"); npc != nil {
			p81MoveNPC(npc, q.scenes.TileForMobile(npc, SourceTile{X: 1865, Y: 5343, Z: 0}))
			npc.SetNpcTransformationID(rfdNpcAwowogei)
			q.scenes.Face(npc, SourceTile{X: 1863, Y: 5343, Z: 0})
		}
	case "lDT9yg":
		oldMan := q.feastActor(p, feast, rfdNpcMysterious,
			game.Location{X: 1862, Y: 5341, Z: 0}, &head)
		feast.cast["Mysterious Old Man"] = oldMan
		q.feastGraphic(oldMan, "teleport_casting")
		q.feastAnimate(oldMan, "emote_bow")
		q.feastWait(p, feast, event, resume)
	case "lFBUM6":
		q.teleportOut(p, feast, cast("Mysterious Old Man"), false)
	case "V4KsQO":
		q.teleportOut(p, feast, cast("Duke Horacio"), false)
	case "j-YkVf":
		bobFace := game.Location{X: 1865, Y: 5351, Z: 0}
		bob := q.feastActor(p, feast, rfdNpcEvilBob,
			game.Location{X: 1866, Y: 5351, Z: 0}, &bobFace)
		feast.cast["Evil Bob"] = bob
		q.feastWait(p, feast, event, resume)
	case "jRldYp":
		q.teleportOut(p, feast, cast(feast.spy), false)
		q.teleportOut(p, feast, cast("Evil Bob"), true)
	case "smgzvU":
		if manager := q.api.GetObjectManager(); manager != nil {
			if door := manager.Get(rfdObjLargeDoor15, game.Location{X: 1868, Y: 5347, Z: 0}); door != nil {
				q.api.EmitCustomEvent("door:open",
					&doors.DoorOpenEvent{Player: p, Object: door, Handled: true})
			}
		}
		q.scenes.Walk(p, SourceTile{X: 1867, Y: 5348, Z: 0})
		q.feastWait(p, feast, event, resume)
	case "YKM4VY":
		culinarFace := game.Location{X: 1863, Y: 5348, Z: 0}
		culinar := q.feastActor(p, feast, rfdNpcCulinar, head, &culinarFace)
		feast.cast["Culinaromancer"] = culinar
		q.feastGraphic(culinar, "teleport_casting")
		q.feastWait(p, feast, event, resume)
	case "8R1_CN":
		q.feastAnimate(cast("Culinaromancer"), "human_casting")
		for name, npc := range feast.cast {
			if npc != nil && name != "Culinaromancer" &&
				rfdFeastPoses[npc.ContentID()] != "" {
				q.feastGraphic(npc, "100_rings_spot")
			}
		}
	case "44MzE_":
		if manager := q.api.GetObjectManager(); manager != nil {
			if door := manager.Get(rfdObjLargeDoor15, game.Location{X: 1868, Y: 5347, Z: 0}); door != nil {
				q.api.EmitCustomEvent("door:open",
					&doors.DoorOpenEvent{Player: p, Object: door, Handled: true})
			}
		}
		aris := q.feastActor(p, feast, rfdNpcAris3,
			game.Location{X: 1868, Y: 5348, Z: 0}, &head)
		feast.cast["Aris"] = aris
		if aris != nil {
			q.scenes.Walk(aris, SourceTile{X: 1866, Y: 5351, Z: 0})
		}
		q.feastWait(p, feast, event, resume)
	case "j3mNp4":
		q.feastAnimate(cast("Aris"), "emote_panic")
	case "keglCJ":
		if npc := cast("Culinaromancer"); npc != nil {
			q.scenes.Face(npc, SourceTile{X: 1866, Y: 5351, Z: 0})
			q.feastAnimate(npc, "human_casting")
		}
		q.feastGraphic(cast("Aris"), "100_rings_spot")
	case "U-DQ9S":
		q.feastAnimate(cast("Aris"), "100_gypsy_freeze")
	case "UOCpz9":
		for _, npc := range feast.cast {
			if npc == nil {
				continue
			}
			if prefix := rfdFeastPoses[npc.ContentID()]; prefix != "" {
				q.feastAnimate(npc, "100_"+prefix+"_freeze")
			}
		}
		if sender := p81SenderOf(p); sender != nil {
			sender.SendSubInterface((161<<16)|1, 174, 1)
			sender.SendClientScript(948, game.ClientScriptInt(16777215))
		}
		q.feastWait(p, feast, event, func() {
			if sender := p81SenderOf(p); sender != nil {
				sender.CloseSubInterface((161 << 16) | 1)
			}
			resume()
		})
	case "Fx3emi":
		event.End = true
		q.finishFeast(p, feast)
	default:
		return false
	}
	return true
}

// ---- dining room doors, barrier, chest ----

func (q *recipeForDisaster) diningDoor(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if feast := q.feasts[p]; feast != nil && !feast.finished {
		return
	}
	kitchenDoor := event.ObjectID == 12348 || event.ObjectID == 1543
	inside := rfdContains([]int{1521, 1524, 1543}, event.ObjectID) &&
		rfdInZone(p, rfdDining)
	fromKitchen := kitchenDoor && p.Location().Y <= 3217
	lumbridgeDoor := event.ObjectID == 12349 || event.ObjectID == 12350 ||
		(kitchenDoor && fromKitchen && !q.quest.IsComplete(p))
	if !inside && !(lumbridgeDoor && q.stage(p) >= rfdStageOpening) {
		return
	}
	q.recoverOpeningFeast(p)
	event.Handled = true
	if inside {
		q.hideFrozenRoom(p)
		if kitchenDoor {
			p81Move(p, rfdKitchenExit)
		} else {
			p81Move(p, rfdDiningExit)
		}
		return
	}
	if p81Flag(p, rfdAttrFeastPending) {
		q.startFeast(p)
		return
	}
	if kitchenDoor {
		p81Move(p, rfdCouncilKitchen)
	} else {
		p81Move(p, rfdCouncilEntry)
	}
	q.spawnCouncil(p)
}

func (q *recipeForDisaster) diningBarrier(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if p == nil || !rfdInZone(p, rfdDining) ||
		!rfdContains([]int{12351, 12352, 12353}, event.ObjectID) ||
		rfdOption(event) != "pass-through" {
		return false
	}
	event.Handled = true
	q.hideFrozenRoom(p)
	if event.ObjectID == 12351 {
		p81Move(p, rfdKitchenExit)
	} else {
		p81Move(p, rfdDiningExit)
	}
	return true
}

func (q *recipeForDisaster) chestRoute(event *plugins.ObjectRouteEvent) {
	if event.ObjectID == 12308 {
		dest := game.Location{X: 3218, Y: 9623, Z: 0}
		event.Destination = &dest
	}
}

var rfdChestShops = map[string]bool{}

func init() {
	for _, prefix := range []string{
		"Full", "Elite Diary",
		"0 Subquests", "1 Subquest", "2 Subquests", "3 Subquests",
		"4 Subquests", "5 Subquests", "6 Subquests", "7 Subquests",
		"8 Subquests", "9 Subquests",
	} {
		rfdChestShops["Culinaromancer's Chest ("+prefix+")"] = true
		rfdChestShops["Culinaromancer's Chest ("+prefix+" - Food)"] = true
	}
}

type rfdDiaryClaimed struct {
	Player  *game.Player
	Diary   string
	Tier    string
	Claimed bool
}

func (q *recipeForDisaster) chestShop(p *game.Player, food bool) {
	rescued := 0
	for i := range rfdRescues {
		if q.hasFlag(p, rfdRescues[i].flag) {
			rescued++
		}
	}
	var prefix string
	if q.quest.IsComplete(p) {
		diary := &rfdDiaryClaimed{Player: p, Diary: "lumbridge", Tier: "elite"}
		q.api.EmitCustomEvent("diary:is-reward-claimed", diary)
		if diary.Claimed {
			prefix = "Elite Diary"
		} else {
			prefix = "Full"
		}
	} else if rescued == 1 {
		prefix = "1 Subquest"
	} else {
		prefix = strconv.Itoa(rescued) + " Subquests"
	}
	name := "Culinaromancer's Chest (" + prefix + ")"
	if food {
		name = "Culinaromancer's Chest (" + prefix + " - Food)"
	}
	shops := q.api.Core().ShopDefinition()
	if shops == nil {
		p.SendMessage("The Culinaromancer's Chest is not available right now.")
		return
	}
	for _, shop := range shops.All() {
		if shop.Name() == name {
			if q.api.Core().ShopManager().Open(p, shop.ID(), true) {
				return
			}
			break
		}
	}
	p.SendMessage("The Culinaromancer's Chest is not available right now.")
}

func (q *recipeForDisaster) chestObject(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if p == nil || event.ObjectID != 12308 {
		return
	}
	option := rfdOption(event)
	if option == "bank" {
		event.Handled = true
		game.BankOpen(p)
		return
	}
	if option != "buy-food" && option != "buy-items" {
		return
	}
	event.Handled = true
	if q.stage(p) < rfdStageOpening {
		p.SendMessage("You must progress further into Recipe for Disaster before using the Culinaromancer's Chest.")
		return
	}
	q.chestShop(p, option == "buy-food")
}

func (q *recipeForDisaster) chestDiscount(p *game.Player) bool {
	diary := &rfdDiaryClaimed{Player: p, Diary: "lumbridge", Tier: "elite"}
	q.api.EmitCustomEvent("diary:is-reward-claimed", diary)
	return diary.Claimed
}

func (q *recipeForDisaster) chestBasePrice(shopName string, itemID int) int {
	shops := q.api.Core().ShopDefinition()
	if shops == nil {
		return 0
	}
	for _, shop := range shops.All() {
		if shop.Name() != shopName {
			continue
		}
		for _, entry := range shop.OriginalStock() {
			if entry.ID == itemID && entry.Price != nil {
				return *entry.Price
			}
		}
	}
	return 0
}

func (q *recipeForDisaster) chestBuyPrice(payload any) {
	event, ok := payload.(*game.ShopBuyPriceEvent)
	if !ok || event == nil || !rfdChestShops[event.ShopName] ||
		event.Currency != "COINS" {
		return
	}
	base := q.chestBasePrice(event.ShopName, event.ItemID)
	if base == 0 || event.Price != base {
		return
	}
	if q.chestDiscount(event.Player) {
		event.Price = base * 104 / 100
	} else {
		event.Price = base * 130 / 100
	}
}

func (q *recipeForDisaster) chestSellPrice(payload any) {
	event, ok := payload.(*game.ShopSellPriceEvent)
	if !ok || event == nil || !rfdChestShops[event.ShopName] ||
		event.Currency != "COINS" {
		return
	}
	base := q.chestBasePrice(event.ShopName, event.ItemID)
	if base == 0 {
		return
	}
	buyPrice := base * 130 / 100
	if q.chestDiscount(event.Player) {
		buyPrice = base * 104 / 100
	}
	event.Price = buyPrice * 40 / 100
}

// ---- journal ----

func rfdWrap(text string) []string {
	// Wrap at 58 visible characters, preserving tags.
	visible := 0
	line := ""
	var lines []string
	tag := ""
	for _, word := range strings.Fields(text) {
		bare := word
		if strings.HasPrefix(word, "<") {
			if end := strings.Index(word, ">"); end >= 0 {
				tag = word[:end+1]
				bare = word[end+1:]
			}
		}
		if visible > 0 && visible+1+len(bare) > 58 {
			lines = append(lines, line)
			line = tag + word[len(word)-len(bare):]
			visible = len(bare)
			continue
		}
		if visible > 0 {
			line += " "
			visible++
		}
		line += word
		visible += len(bare)
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

func rfdJournalLine(lines []string, text string) []string {
	return append(lines, rfdWrap(text)...)
}

func (q *recipeForDisaster) rescueJournal(p *game.Player, flag int) []string {
	stage := q.rescueStage(p, flag)
	lines := []string{}
	add := func(text string) { lines = rfdJournalLine(lines, text) }
	switch flag {
	case 1:
		if stage == 0 {
			add("I have not started freeing the Mountain Dwarf yet.")
		}
		if stage >= 10 {
			add("I met a dwarf frozen in time at the secret council. I can free him by preparing a <col=0000ff>rock cake</col> and using it on him.")
		}
		if stage >= 20 {
			add("The dwarf will give me a recipe if I get him drunk enough. I need to give him <col=0000ff>Asgoldian ale</col>, which the bartenders around Keldagrim can help me make.")
		}
		if stage >= 30 {
			add("The dwarf has given me his rock cake recipe. I need <col=0000ff>4 Asgarnian ales</col>, a <col=0000ff>bucket of milk</col>, a <col=0000ff>pot of flour</col> and an <col=0000ff>egg</col> to make it.")
		}
		if stage >= 40 {
			add("I have collected all the ingredients for the rock cake. I need to use them with a <col=0000ff>cake tin</col> and bake the cake on the <col=0000ff>dwarven mine cart track</col> behind Keldagrim.")
		}
		if stage >= 50 {
			add("I have baked a hot rock cake. I must <col=0000ff>cool it down</col> before giving it to the dwarf, perhaps with <col=0000ff>ice gloves</col> or by killing an <col=0000ff>icefiend</col>.")
		}
		if stage >= 60 {
			add("I freed the Mountain Dwarf with a rock cake. QUEST COMPLETE!")
		}
	case 2:
		if stage == 0 {
			add("I have not started freeing the Goblin generals yet.")
		}
		if stage >= 5 {
			add("I met Wartface and Bentnoze frozen in time at the secret council. I can free them by preparing <col=0000ff>slop of compromise</col> and using it on them.")
		}
		if stage >= 10 {
			add("The Goblin Cook can tell me the recipe. He is in the <col=0000ff>Goblin Village</col>, through the trapdoor near the generals.")
		}
		if stage >= 15 {
			add("The Goblin Cook has given me the recipe. I need <col=0000ff>charcoal</col>, a <col=0000ff>dyed orange</col>, <col=0000ff>spicy maggots</col> and <col=0000ff>soggy bread</col>.")
		}
		if stage >= 30 {
			add("I have collected all the ingredients for the slop of compromise. I need to use them with a <col=0000ff>cauldron</col> to make it.")
		}
		if stage >= 35 {
			add("I have made the slop of compromise. I should take it back to Wartface and Bentnoze.")
		}
		if stage >= 40 {
			add("I freed the Goblin generals with slop of compromise. QUEST COMPLETE!")
		}
	case 4:
		if stage == 0 {
			add("I have not started freeing Pirate Pete yet.")
		}
		if stage >= 10 {
			add("I met Pirate Pete frozen in time at the secret council. I can free him by preparing a <col=0000ff>fishcake</col> and using it on him.")
		}
		if stage >= 20 {
			add("Pirate Pete will give me the recipe if I help him catch some <col=0000ff>giant crabs</col>.")
		}
		if stage >= 30 {
			add("Pirate Pete has sent me to see his friend <col=0000ff>Murphy</col> at <col=0000ff>Port Khazard</col>, who knows about giant crabs.")
		}
		if stage >= 40 {
			add("Murphy has given me <col=0000ff>diving apparatus</col> and a <col=0000ff>fishbowl helmet</col>. I should dive with him and gather <col=0000ff>five rocks</col> to walk on the seabed.")
		}
		if stage >= 50 {
			add("I have gathered rocks to walk on the seabed. The mogres underwater want <col=0000ff>five mudskipper hides</col> before they will let me into the crab pen.")
		}
		if stage >= 60 {
			add("I have given Nung five mudskipper hides. He also needs a <col=0000ff>needle</col> and <col=0000ff>three bronze wires</col> to make the fishbowl helmet airtight.")
		}
		if stage >= 70 {
			add("Nung has made my fishbowl helmet airtight. I can now enter the <col=0000ff>giant crab pen</col> and catch a crab for Pirate Pete.")
		}
		if stage >= 80 {
			add("I have caught a giant crab. I should show it to Pirate Pete to learn his fishcake recipe.")
		}
		if stage >= 90 {
			add("Pirate Pete has given me his fishcake recipe. I need to grind <col=0000ff>raw cod</col>, <col=0000ff>kelp</col> and <col=0000ff>giant crab meat</col> with a <col=0000ff>pestle and mortar</col>, then mix them with <col=0000ff>breadcrumbs</col>.")
		}
		if stage >= 100 {
			add("I have combined the fishcake ingredients. I need to cook the raw fishcake on a <col=0000ff>range</col>.")
		}
		if stage >= 110 {
			add("I freed Pirate Pete with a fishcake. QUEST COMPLETE!")
		}
	case 8:
		if stage == 0 {
			add("I have not started freeing the Lumbridge Guide yet.")
		}
		if stage >= 1 {
			add("I met the Lumbridge Guide frozen in time at the secret council. I can free him by preparing a <col=0000ff>Cake of Guidance</col> and using it on him.")
		}
		if stage >= 2 {
			add("The Guide will give me a recipe if I can enchant an <col=0000ff>egg</col>, a <col=0000ff>bucket of milk</col> and a <col=0000ff>pot of flour</col>. Wizard Traiborn in the Wizards' Tower can enchant them if I answer his questions.")
		}
		if stage >= 3 {
			add("I have enchanted the egg, milk and flour. I need to mix them in a <col=0000ff>cake tin</col> and bake the Cake of Guidance on a <col=0000ff>range</col>.")
		}
		if stage >= 4 {
			add("I have baked the Cake of Guidance. I should take it back to the Lumbridge Guide.")
		}
		if stage >= 5 {
			add("I freed the Lumbridge Guide with a Cake of Guidance. QUEST COMPLETE!")
		}
	case 16:
		if stage == 0 {
			add("I have not started freeing Evil Dave yet.")
		}
		if stage >= 1 {
			add("I met Evil Dave frozen in time at the secret council. I can free him by preparing a <col=0000ff>spicy stew</col> with exactly the right spices and using it on him.")
		}
		if stage >= 2 {
			add("Evil Dave ate a stew his mother made, but he cannot remember the recipe. His mother Doris in Edgeville may know more.")
		}
		if stage >= 3 {
			add("Doris has told me to use my cat to catch <col=0000ff>hell-rats</col> for spices. I need to mix the right amounts of <col=0000ff>red, orange, brown and yellow spice</col> into a stew and have Evil Dave taste it.")
		}
		if stage >= 4 {
			add("I have found the right spicy stew recipe. I should make another stew with exactly the same spices and take it to Evil Dave at the banquet.")
		}
		if stage >= 5 {
			add("I freed Evil Dave with the right spicy stew. QUEST COMPLETE!")
		}
	case 32:
		if stage == 0 {
			add("I have not started freeing Skrach Uglogwee yet.")
		}
		if stage >= 10 {
			add("I met Skrach Uglogwee frozen in time at the secret council. I can free him by preparing a <col=0000ff>cooked jubbly</col> and using it on him.")
		}
		if stage >= 20 {
			add("Skrach will give me a recipe if I help his friend <col=0000ff>Rantz</col> in the <col=0000ff>Feldip Hills</col>.")
		}
		if stage >= 30 {
			add("Rantz needs a <col=0000ff>chompy bird</col> cooked on Karamja. I need to make a boat from a <col=0000ff>fallen tree</col> near his cave.")
		}
		if stage >= 40 {
			add("Rantz has told me to trim the roots of a fallen tree with an <col=0000ff>axe</col> to make a boat.")
		}
		if stage >= 50 {
			add("I have trimmed the log's roots. I need to hollow it out with an <col=0000ff>axe</col> to finish the boat.")
		}
		if stage >= 60 {
			add("I have hollowed out the boat. I need to catch and cook a <col=0000ff>chompy bird</col>, then sail to Karamja.")
		}
		if stage >= 70 {
			add("I have a cooked chompy. I should board Rantz's boat and sail to Karamja.")
		}
		if stage >= 80 {
			add("I have cooked a chompy on Karamja. I should show it to Rantz.")
		}
		if stage >= 90 {
			add("Rantz has told me how to catch a jubbly. I need to fill <col=0000ff>ogre bellows</col> with <col=0000ff>swamp bubbles</col>.")
		}
		if stage >= 110 {
			add("I have filled the ogre bellows with swamp bubbles. I need to use them on a <col=0000ff>swamp toad</col> to make a bloated toad.")
		}
		if stage >= 120 {
			add("I have a bloated toad. I need a <col=0000ff>rock</col> and a <col=0000ff>ball of wool</col> to make a balloon toad.")
		}
		if stage >= 130 {
			add("I have gathered the materials for a balloon toad. I need to combine the <col=0000ff>bloated toad</col>, <col=0000ff>rock</col> and <col=0000ff>ball of wool</col>.")
		}
		if stage >= 140 {
			add("I have made a balloon toad. I should drop it near Rantz's cave or the Feldip Hills chompy grounds to attract a jubbly.")
		}
		if stage >= 150 {
			if rfdHas(p, rfdItemRawJubbly, 1) {
				add("I have a raw jubbly. I need to cook it on a <col=0000ff>spit roast</col>.")
			} else {
				add("A jubbly has appeared. I need to shoot it with an <col=0000ff>ogre bow</col> and <col=0000ff>ogre arrows</col>.")
			}
		}
		if stage >= 160 {
			add("I have cooked the jubbly. I should take it back to Skrach Uglogwee.")
		}
		if stage >= 170 {
			add("I freed Skrach Uglogwee with a cooked jubbly. QUEST COMPLETE!")
		}
	case 64:
		if stage == 0 {
			add("I have not started freeing Sir Amik Varze yet.")
		}
		if stage >= 5 {
			add("I met Sir Amik Varze frozen in time at the secret council. I can free him by preparing a <col=0000ff>crème brûlée supreme</col> and using it on him.")
		}
		if stage >= 10 {
			add("Sir Amik will give me a recipe if I help him find the <col=0000ff>Evil Chicken's lair</col>. The Wise Old Man in Draynor may know more.")
		}
		if stage >= 20 {
			add("I freed Sir Amik Varze with a crème brûlée supreme. QUEST COMPLETE!")
		}
		if stage >= 10 && !q.hasFlag(p, 64) {
			if p81Attr(p, rfdAttrAmikState) == 1 &&
				p81Attr(p, rfdAttrAmikBriefed) == 0 {
				add("I should talk to the <col=0000ff>Wise Old Man</col> in Draynor about the Evil Chicken's lair.")
			}
			if !rfdOwns(p, rfdItemDragonToken) &&
				!p81Flag(p, rfdAttrAmikDragon) {
				add("I need a <col=0000ff>dragon token</col> from a <col=0000ff>black dragon</col> in the Evil Chicken's lair.")
			}
			if !p81Flag(p, rfdAttrAmikChicken) {
				add("I need an <col=0000ff>Evil Chicken egg</col>. I can enter its lair by using a <col=0000ff>raw chicken</col> on the <col=0000ff>chicken shrine</col> in the Lumbridge cellar.")
			}
			if rfdOwns(p, rfdItemDragonToken) {
				add("Rubbing the dragon token in <col=0000ff>Lumbridge</col> or <col=0000ff>Zanaris</col> will summon K'klik the fairy dragon.")
			}
			add("The crème brûlée needs <col=0000ff>milk</col>, <col=0000ff>cream</col>, <col=0000ff>cornflour</col>, a <col=0000ff>vanilla pod</col>, an <col=0000ff>Evil Chicken egg</col> and <col=0000ff>cinnamon</col> from a ground <col=0000ff>dramen branch</col>.")
		}
	case 128:
		if stage == 0 {
			add("I have not started freeing King Awowogei yet.")
		}
		if stage >= 1 {
			add("I met King Awowogei frozen in time at the secret council. I can free him by preparing a <col=0000ff>stuffed snake</col> and using it on him.")
		}
		if stage >= 5 {
			add("King Awowogei will give me a recipe if I talk to the <col=0000ff>three wise monkeys</col> on Ape Atoll.")
		}
		if stage >= 10 {
			add("The wise monkeys want me to show them a <col=0000ff>red banana</col> and <col=0000ff>tchiki monkey nuts</col>.")
		}
		if stage >= 15 {
			add("The wise monkeys have told me the recipe. I need to kill a <col=0000ff>big snake</col> in the snake pit for its corpse.")
		}
		if stage >= 20 {
			add("I have a snake corpse. I need to stuff it with <col=0000ff>sliced red banana</col> and <col=0000ff>tchiki monkey nut paste</col>.")
		}
		if stage >= 30 {
			add("I have stuffed the snake. I need to cook it on the <col=0000ff>hot rocks</col> in the dungeon under Ape Atoll, wearing a <col=0000ff>zombie monkey greegree</col>.")
		}
		if stage >= 40 {
			add("I have cooked the stuffed snake. I should take it back to King Awowogei.")
		}
		if stage >= 50 {
			add("I freed King Awowogei with a stuffed snake. QUEST COMPLETE!")
		}
	}
	return lines
}

func (q *recipeForDisaster) buildJournal(p *game.Player, _ *Quest, stage int,
	row *Row) []string {
	lines := []string{}
	add := func(text string) { lines = rfdJournalLine(lines, text) }
	if stage == 0 {
		add("I can start this quest by talking to the <col=0000ff>Cook</col> in <col=0000ff>Lumbridge Castle</col>.")
		add("Requirements:")
		add("<col=0000ff>10 Cooking</col>")
		add("Completion of <col=0000ff>Cook's Assistant</col>")
		return lines
	}
	if stage == rfdStageStarted {
		add("The Cook needs help with another banquet. He wants a <col=0000ff>fruit blast</col> made with <col=0000ff>pineapple, lemon and orange slices</col> in a <col=0000ff>cocktail shaker</col>, and then a pinch of <col=0000ff>ashes</col> added.")
		return lines
	}
	if stage >= rfdStageOpening {
		add("I helped the Cook prepare the banquet and discovered the secret council frozen in time by the Culinaromancer.")
		if p81Flag(p, rfdAttrFeastPending) {
			add("I need to enter the <col=0000ff>Lumbridge dining room</col> to witness what happened at the feast.")
		}
		if q.flags(p) == rfdAllRescues {
			if q.canBeginFinale(p) {
				add("I have freed all eight council members. I should enter the <col=0000ff>portal</col> in Lumbridge Castle and defeat the Culinaromancer.")
			} else {
				add("I have freed all eight council members. To face the Culinaromancer I need <col=0000ff>175 quest points</col> and completion of <col=0000ff>Desert Treasure I</col> and <col=0000ff>Horror from the Deep</col>.")
			}
		} else {
			add("I can free the council members by preparing their favourite dishes. Gypsy Aris can tell me where to start.")
		}
		if stage >= rfdStageComplete {
			add("I defeated the Culinaromancer and freed the secret council. QUEST COMPLETE!")
		}
		for _, name := range []string{
			"Mountain Dwarf", "Wartface & Bentnoze", "Pirate Pete",
			"Lumbridge Guide", "Evil Dave", "Skrach Uglogwee",
			"Sir Amik Varze", "King Awowogei",
		} {
			lines = append(lines, "", "Recipe for Disaster - "+name)
			for i := range rfdRescues {
				if rfdRescues[i].name == name ||
					(name == "Wartface & Bentnoze" && rfdRescues[i].flag == 2) {
					lines = append(lines, q.rescueJournal(p, rfdRescues[i].flag)...)
				}
			}
		}
		return lines
	}
	return lines
}

// ---- sync and registration ----

func (q *recipeForDisaster) syncQuestState(p *game.Player) {
	q.recoverOpeningFeast(p)
	if p81Flag(p, rfdAttrFeastPending) && rfdInZone(p, rfdDining) &&
		q.feasts[p] == nil {
		p81Move(p, rfdDiningExit)
	}
	q.syncRescueVarbits(p)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(rfdVarbitOgreBoat,
			boolInt(q.skrachState(p)&512 != 0))
	}
	if rfdInZone(p, rfdDining) && q.feasts[p] == nil {
		q.spawnCouncil(p)
	}
	if q.canBeginFinale(p) {
		q.ensureEntryPortal()
	}
	wave := q.finaleWave(p)
	if wave > 0 && wave <= 6 && rfdInZone(p, rfdFinalBounds) &&
		q.canBeginFinale(p) && q.finales[p] == nil {
		q.spawnFinalWave(p, wave)
	}
	q.installPirateRockPiles()
}

func registerRecipeForDisaster(rt *runtime, api *plugins.Api) *recipeForDisaster {
	q := &recipeForDisaster{
		rt: rt, api: api,
		council:     map[*game.Player][]*game.NPC{},
		feasts:      map[*game.Player]*rfdFeast{},
		frozen:      map[*game.Player][]plugins.GameObject{},
		finales:     map[*game.Player]*rfdFinale{},
		mother:      map[*game.Player]*rfdMother{},
		jubbly:      map[*game.Player]*game.NPC{},
		evilChicken: map[*game.Player]*game.NPC{},
		fairyDragon: map[*game.Player]*game.NPC{},
		lampPending: map[*game.Player]rfdLamp{},
		womActive:   map[*game.Player]bool{},
		womPending:  map[*game.Player]bool{},
	}
	q.scenes = NewQuestScenes(api, SceneOptions{
		OnEnd: func(player *game.Player, scene *Scene, logout bool) {
			if feast := q.feasts[player]; feast != nil {
				q.feastEnded(player, feast, logout)
			}
		},
		RecoveryAttribute: "recipe-for-disaster:feast-recovery",
	})
	for key, def := range map[string]any{
		rfdAttrFeastPending: false,
		rfdAttrFeastSeen:    false,
		rfdAttrPirateStage:  0,
		rfdAttrPirateDive:   false,
		rfdAttrGoblinStage:  0,
		rfdAttrDwarfStage:   0,
		rfdAttrGuideStage:   0,
		rfdAttrDaveStage:    0,
		rfdAttrSkrachStage:  0,
		rfdAttrAwoStage:     0,
		rfdAttrAwoStuffing:  0,
		rfdAttrAmikStage:    0,
		rfdAttrAmikDragon:   false,
		rfdAttrAmikChicken:  false,
		rfdAttrAmikBriefed:  0,
	} {
		api.PersistAttribute(key, def)
	}
	for _, key := range []string{
		rfdAttrFlags, rfdAttrPirateState, rfdAttrPirateHides,
		rfdAttrGoblinState, rfdAttrDwarfState, rfdAttrGuideState,
		rfdAttrDaveState, rfdAttrDaveRecipe, rfdAttrDaveStew,
		rfdAttrSkrachState, rfdAttrAwoState, rfdAttrAmikState,
		rfdAttrCulinarWave, rfdAttrCulinarDone,
	} {
		api.PersistAttribute(key)
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             rfdQuestKey,
		Name:            "Recipe for Disaster",
		VarpID:          rfdVarp,
		HasVarp:         true,
		VarbitID:        rfdMainVarbit,
		HasVarbit:       true,
		VarbitValue:     q.mainQuestValue,
		StartedValue:    intPtr(rfdStageStarted),
		CompletionValue: intPtr(rfdStageComplete),
		QuestPoints:     1,
		RewardItemID:    intPtr(rfdItemAntiqueLamp),
		RewardItemLabel: "Antique lamp (20,000 XP in a skill of level 50 or higher)",
		OtherRewards:    []string{"Access to the Culinaromancer's Chest", "Ability to buy Barrows gloves"},
		BuildJournal:    q.buildJournal,
	})

	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleHook)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", q.guideConditionGrant)
	api.OnCustomEvent("recipe-for-disaster:rescue-status", q.rescueStatusQuery)
	api.OnCustomEvent("recipe-for-disaster:breadcrumbs", q.breadcrumbsQuery)
	api.OnCustomEvent("recipe-for-disaster:complete-rescue", q.completeRescueEvent)
	api.OnCustomEvent("npc-drops:quest-item", q.amikQuestItemDrop)
	api.OnCustomEvent("interface:closed", q.interfaceClosed)
	api.OnCustomEvent("pets:vermin-caught", q.dropDaveSpice)
	api.OnCustomEvent("swamp-bubbles:gas-collected", q.skrachGasCollected)
	api.OnCustomEvent("agility:obstacle", q.tchikiCourse)
	api.OnCustomEvent("ladders:climb", q.tchikiClimbClaim)
	api.OnCustomEvent("door:toggle", q.diningDoor)
	api.OnCustomEvent("shop:buy-price", q.chestBuyPrice)
	api.OnCustomEvent("shop:sell-price", q.chestSellPrice)
	api.OnCustomEvent("quest:stage-changed", q.stageChanged)
	api.OnPlayerDeath(q.playerDeath)

	noted := false
	api.OnItemOnItem(q.fruitBlast, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(q.goblinIngredientsItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(q.dwarfItems, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(q.pirateFoodItems, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(q.guideCakeItems, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(q.daveStewMix, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(q.skrachItems, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(q.amikItems, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(q.awoItems, &plugins.ItemUseFilter{Noted: &noted})

	api.OnItemOnNpc(q.rescueByItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(q.nungItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(q.daveStewTaste, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(q.refuseHotCake, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(q.skrachToad, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(q.awoOffer, &plugins.ItemUseFilter{Noted: &noted})

	api.OnItemOnObject(q.goblinIngredientsObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObject(q.pirateRange, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObject(q.guideRange, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObject(q.skrachItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObject(q.evilChickenShrine, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObject(q.awoItemOnObject, &plugins.ItemUseFilter{Noted: &noted})

	api.OnItemActionNamed("Antique lamp", map[string]plugins.ItemActionHandler{
		"Rub": q.rubLamp,
	}, nil)
	api.OnItemActionNamed("Dragon token", map[string]plugins.ItemActionHandler{
		"Rub": q.dragonToken,
	}, nil)
	api.OnItemActionNamed("Balloon toad", map[string]plugins.ItemActionHandler{
		"Drop":    q.skrachDropAction,
		"Release": q.skrachDropAction,
	}, nil)
	api.OnItemDropPolicy(q.skrachDropPolicy)

	api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
		q.finaleDeath(event)
		q.jubblyDeath(event)
		q.amikCombatDrop(event)
		q.bigSnakeDeath(event)
		q.coolCakeIcefiend(event)
	})
	api.OnCanAttack(q.ogreHuntingGear)
	api.OnCanAttack(q.flambeedGate)
	api.OnCombatHitDamage(q.motherWeakness)
	api.OnCombatHitResolved(q.karamelHit)
	api.OnPrayerDisabled(q.prayerDisabled)

	named := func(name string, handler func(*plugins.NpcInteractionEvent) bool) {
		api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
			"Talk-to": handler,
		})
	}
	named("Murphy", q.talkMurphy)
	named("Goblin Cook", q.talkGoblinCook)
	named("Wizard Traiborn", q.talkTraiborn)
	named("Doris", q.talkDoris)
	named("Wise Old Man", q.talkWiseOldMan)
	named("Mizaru", q.talkWiseMonkey)
	named("Kikazaru", q.talkWiseMonkey)
	named("Iwazaru", q.talkWiseMonkey)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
			return q.talkAris(event) || q.talkCouncil(event) ||
				q.talkDwarfNpc(event) || q.talkDave(event) ||
				q.talkRantz(event)
		},
		"Inspect": q.talkCouncil,
		"Board":   q.talkOgreBoat,
	})
	api.OnNpcRoute(q.routeOgreBoat)

	api.OnObjectInteraction(func(event *plugins.ObjectInteractionEvent) {
		if q.finalePortal(event) || q.diningBarrier(event) ||
			q.goblinLadder(event) {
			return
		}
		q.pirateObjects(event)
		q.skrachObjects(event)
		q.amikObjects(event)
		q.awoObjects(event)
		q.chestObject(event)
	})
	api.OnObjectRoute(q.chestRoute)
	api.OnObjectRoute(q.awoObjectRoute)

	area := game.NewArea("recipe-for-disaster-finale",
		[]game.Boundary{game.NewBoundary(1889, 1910, 5345, 5366, 2)})
	area.ProcessHook = func(actor game.AreaActor) {
		if p := actor.AsPlayer(); p != nil {
			q.motherTick(p)
		}
	}
	api.RegisterArea(area)

	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			q.syncQuestState(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			q.logoutCleanup(event.Player)
		}
	})
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			q.syncQuestState(p)
		}
	})
	return q
}

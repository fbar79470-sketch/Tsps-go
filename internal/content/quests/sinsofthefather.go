package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/content/crafting"
	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Sins of the Father (members, Myreque #5), ported from
// SinsOfTheFather.Quest.js (4,027 lines) plus
// Fires.SinsOfTheFather.js (212 lines, Damien's magical
// fires, folded in below).
//
// Stages (varbit 7255 "myq5" in varp 2712): 0 unstarted,
// 2 Veliaf briefed, 6 Hameln told, 12 following Carl, 14
// Carl reaches the crypt, 16 Kroy fight, 18 Kroy dead, 20
// lab tables destroyed, 22 reported to Veliaf, 24
// Paterdomus briefed, 34 meeting watched, 36 escorting
// Ivan, 38 Ivan delivered, 40 boathouse briefed, 44
// Icyene Graveyard, 48 Vanescula (mausoleum), 50 lock
// ready, 52 puzzle solved, 54 convincing, 56 all
// convinced, 58 laboratory plan, 62 bloodveld fight, 64
// Safalaan after, 66 book found, 68 book given, 72
// disguise briefing, 76 disguise given to Polmafi, 78
// disguise made, 80 Damien confrontation, 82 Damien ready,
// 84 Damien attacks, 86 Damien dead, 88 Darkmeyer plan, 90
// Desmodus task, 92 Mordan found, 94 prison, 98 slaves
// handled, 100 Arboretum open, 112 eight logs, 114 logs
// delivered, 116 seven logs to Vertida, 118 crafting, 120
// flail made, 122 Safalaan returns, 126 ready, 130 Castle
// Drakan, 132 Vanstrom dead, 138 complete. Sub-bits live
// in "quest.sins_of_the_father.bits"; convinced/table/
// Sven/puzzle bits mirror to cache varbits 10347-10365.
//
// Requirements: Vampyre Slayer + A Taste of Hope complete;
// 62 Woodcutting, 60 Fletching, 56 Crafting, 52 Agility,
// 50 Attack, 50 Slayer, 49 Magic (unboosted). Rewards: 2
// Quest Points, Tome of Experience (6 chapters of 15,000
// XP over level 60), Darkmeyer access, blisterwood flail,
// boat travel, medallion Darkmeyer destination.
//
// Gaps / approximations (fail closed, named):
//   - Cutscenes are dialogue-driven: no captured camera
//     tracks, fades, instance copy of the graveyard, or
//     scene walk-ins. The mausoleum talk plays at the real
//     door with owner-only scene actors; stage advances
//     and teleports land where upstream's do.
//   - Carl's follow keeps the captured route, look-backs
//     and distance fails, but sight is the view cone only
//     (no blocked-tile line-of-sight ray in Go quests).
//   - Personal quest objects are per-player SendObject
//     swaps over the map's own (no private-area object
//     manager); clicks still route by object id + tile.
//   - The Ivan escort, Vanstrom specials and Damien fires
//     keep upstream's numbers; the blood orb is a loc swap
//     shown to the fighting player only.
//   - Darkmeyer's bank/shop/attack gating and the Daeyalt
//     mine / Hallowed Sepulchre entrances are not wired
//     (upstream gap, carried).
//   - The medallion destination answers on the same
//     custom events upstream uses
//     ("drakan-medallion:destinations" / ":catalogue"),
//     but no Go producer emits them yet: upstream's
//     DrakansMedallion item plugin (inventory Teleport
//     prompt, worn destination options, Slepey tablet
//     unlock, Wilderness-20 cap) has no Go port, so the
//     Darkmeyer teleport is unreachable until that item
//     plugin lands outside this file. Verified by grep
//     2027-01-01: this file holds the only Go listeners.
//   - combatNpcIds has no Go QuestDef field, so Kroy,
//     Damien, Vanstrom, the bloodvelds, nail beasts,
//     juvinates and the escort zombie are ordinary
//     owner-only spawns (as A Soul's Bane).
//   - Legacy 10..300 stage saves migrate on login, as
//     upstream; the schema marker is this quest's.

const (
	sotfPage      = "Sins of the Father"
	sotfKey       = "sins_of_the_father"
	sotfStartHook = "quest:sins-of-the-father:start"

	sotfVarp       = 2712
	sotfVBStage    = 7255
	sotfAttrBits   = "quest.sins_of_the_father.bits"
	sotfAttrTome   = "quest.sins_of_the_father.tome-chapters"
	sotfAttrBridge = "sins-of-the-father:bridge-repairs"
	sotfAttrVine   = "sins-of-the-father:vine-attached"
	sotfAttrName   = "quest.sins_of_the_father.vampyre-name"
	sotfAttrSchema = "sins-of-the-father:schema"
	sotfAttrCarl   = "sins-of-the-father:carl-progress"
	sotfSchemaVer  = 2
	sotfTomeMax    = 6

	sotfStageUnstarted    = 0
	sotfStageStarted      = 2
	sotfStageHameln       = 6
	sotfStageFollowing    = 12
	sotfStageCarlDone     = 14
	sotfStageKroyFight    = 16
	sotfStageKroyDead     = 18
	sotfStageLabDestroyed = 20
	sotfStageVeliafReport = 22
	sotfStagePaterdomus   = 24
	sotfStageMeeting      = 34
	sotfStageEscort       = 36
	sotfStageEscortDone   = 38
	sotfStageBoathouse    = 40
	sotfStageGraveyard    = 44
	sotfStageMuseumTalk   = 48
	sotfStagePuzzleReady  = 50
	sotfStagePuzzleDone   = 52
	sotfStageConvincing   = 54
	sotfStageConvinced    = 56
	sotfStageLabPlan      = 58
	sotfStageBloodveld    = 62
	sotfStageBloodveldTk  = 64
	sotfStageLabBook      = 66
	sotfStageLabDone      = 68
	sotfStageDisguiseBrf  = 72
	sotfStageDisguiseGiv  = 76
	sotfStageDisguiseMade = 78
	sotfStageDisguiseRdy  = 80
	sotfStageDamienReady  = 82
	sotfStageDamienFight  = 84
	sotfStageDamienDone   = 86
	sotfStageDarkmeyerPln = 88
	sotfStageDarkmeyer    = 90
	sotfStageMordan       = 92
	sotfStagePrison       = 94
	sotfStageSlavesDone   = 98
	sotfStageArboretum    = 100
	sotfStageLogs         = 112
	sotfStageLogsGiven    = 114
	sotfStageVertidaLogs  = 116
	sotfStageCrafting     = 118
	sotfStageFlail        = 120
	sotfStageSafalaanWalk = 122
	sotfStageReady        = 126
	sotfStageCastle       = 130
	sotfStageVanstromDead = 132
	sotfStageComplete     = 138

	sotfVBKael      = 10347
	sotfVBVertida   = 10348
	sotfVBIvan      = 10349
	sotfVBPolmafi   = 10350
	sotfVBRadigad   = 10351
	sotfVBKroyTbl1  = 10353
	sotfVBKroyTbl2  = 10354
	sotfVBSven      = 10359
	sotfVBPuzzle    = 10365
	sotfVBTomeXP    = 10346
	sotfVBTomeBonus = 14611

	sotfBitKael       = 1 << 0
	sotfBitVertida    = 1 << 1
	sotfBitIvan       = 1 << 2
	sotfBitPolmafi    = 1 << 3
	sotfBitRadigad    = 1 << 4
	sotfBitVeliafAsk  = 1 << 5
	sotfBitCarlAsk    = 1 << 6
	sotfBitTable1     = 1 << 7
	sotfBitTable2     = 1 << 8
	sotfBitTrail      = 1 << 9
	sotfBitDamien     = 1 << 10
	sotfBitVanstrom   = 1 << 11
	sotfBitPuzzleSeen = 1 << 12
	sotfBitTrek       = 1 << 13
	sotfBitSven       = 1 << 14
	sotfBitBridge     = 1 << 15
	sotfConvincedMask = sotfBitKael | sotfBitVertida | sotfBitIvan |
		sotfBitPolmafi | sotfBitRadigad
	sotfNailShift    = 16
	sotfJuviShift    = 18
	sotfValveNShift  = 20
	sotfValveSShift  = 23
	sotfGallonsShift = 26

	// NPC ids (cache).
	sotfVeliafID       = 5048
	sotfSafalaanID     = 8216
	sotfVanesculaID    = 9574
	sotfVertidaID      = 8220
	sotfKaelID         = 8230
	sotfRadigadID      = 5051
	sotfPolmafiID      = 5052
	sotfIvanID         = 4440
	sotfIvanEscortID   = 9536
	sotfDrezelID       = 9636
	sotfHamelnID       = 9505
	sotfCarlID         = 9767
	sotfMariaID        = 9594
	sotfKroyID         = 9560
	sotfDamienID       = 9564
	sotfVanstromID     = 9569
	sotfVanstromEnrage = 9571
	sotfVanstromScene  = 9568
	sotfSafalaanScene  = 9539
	sotfVanesculaScene = 9575
	sotfAcidBloodveld  = 9573
	sotfBloodveldID    = 9611
	sotfZombieID       = 5647
	sotfCarlFollowID   = 9558
	sotfTraderSvenID   = 3779
	sotfDesmodusID     = 9588
	sotfMordanID       = 9589

	// Item ids.
	sotfItemIvandisFlail = 22398
	sotfItemMedallion    = 22400
	sotfItemKnife        = 946
	sotfItemCosmic       = 564
	sotfItemFireRune     = 554
	sotfItemEnchantTab   = 8018
	sotfItemSilverSickle = 2963
	sotfItemHaemalchemy  = 24672
	sotfItemOldNote      = 24682
	sotfItemLogs         = 24691
	sotfItemRubySickle   = 24693
	sotfItemEnchRuby     = 24695
	sotfItemBlisterSick  = 24697
	sotfItemBlisterFlail = 24699
	sotfItemEnchEmerald  = 22435
	sotfItemTome         = 24690
	sotfItemLongVine     = 7777
	sotfItemShortVine    = 7778
	sotfItemBronzeAxe    = 1351
	sotfItemPlainLogs    = 1511
	sotfItemCoins        = 995

	// Object ids.
	sotfObjBarrel        = 37980
	sotfObjLabTable      = 37983
	sotfObjBrokenTable   = 37984
	sotfObjMausDoorBase  = 39519
	sotfObjMausDoorUnlk  = 38070
	sotfObjMausDoorOpen  = 38071
	sotfObjMausDoorDone  = 38072
	sotfObjCryptStairs   = 32637
	sotfObjLabShelf      = 38017
	sotfObjBlisterTree   = 37989
	sotfObjArbShelves    = 37999
	sotfObjValveNorth    = 37997
	sotfObjValveSouth    = 37998
	sotfObjCrackedWall   = 39170
	sotfObjBoat          = 38089
	sotfObjSwampBranch   = 38004
	sotfObjSwampTree     = 38005
	sotfObjSwampVines    = 13847
	sotfObjRucksack      = 13872
	sotfObjDeadTree      = 1365
	sotfObjHideoutCrate  = 32575
	sotfObjChestClosed   = 37986
	sotfObjChestOpen     = 37987
	sotfObjLabGate       = 37992
	sotfObjSlepeRowboat  = 32602
	sotfObjBloodOrb      = 38015
	sotfObjMagicalFire   = 37996 // myq5_damien_fire_small
	sotfValveMenu        = 187
	sotfValveMenuChoices = 3
	sotfValveMenuSlots   = 127
	sotfValveMainModal   = (161 << 16) | 16
	sotfValveScriptOpen  = 2524
	sotfValveScriptMenu  = 217
	sotfValveScriptRestr = 2158
	sotfValveMenuUID     = (sotfValveMenu << 16) | sotfValveMenuChoices

	sotfPuzzleGroup   = 665
	sotfPuzzleOverlay = (161 << 16) | 16
	sotfPuzzleButtons = (sotfPuzzleGroup << 16) | 32
	sotfVarpMarked    = 2715
	sotfVarpFlagged   = 2716
)

var (
	sotfVeliafIDs    = map[int]bool{989: true, 5048: true, 15879: true, 15885: true}
	sotfSafalaanIDs  = map[int]bool{3775: true, 8216: true, 8219: true, 15893: true, 15894: true}
	sotfVanesculaIDs = map[int]bool{3740: true, 9574: true}
	sotfVertidaIDs   = map[int]bool{8220: true, 8222: true}
	sotfKaelIDs      = map[int]bool{8230: true, 8231: true}
	sotfRadigadIDs   = map[int]bool{5051: true}
	sotfPolmafiIDs   = map[int]bool{5052: true}
	sotfIvanIDs      = map[int]bool{4440: true, 4441: true, 5053: true, 9531: true, 9536: true}
	sotfDrezelIDs    = map[int]bool{9636: true}
	sotfHamelnIDs    = map[int]bool{9505: true}
	sotfCarlIDs      = map[int]bool{9767: true}
	sotfMariaIDs     = map[int]bool{9594: true}
	sotfDesmodusIDs  = map[int]bool{9588: true}
	sotfMordanIDs    = map[int]bool{9589: true}

	sotfVyrewatchIDs   = []int{9634, 9636, 9638}
	sotfNobleUnscented = []int{24673, 24674, 24675}
	sotfNobleScented   = []int{24676, 24678, 24680}
	sotfNailBeastIDs   = []int{9612, 9613}
	sotfJuviIDs        = []int{9614, 9615}
	sotfBridgeIDs      = []int{13834, 13835, 13836, 13837}
	sotfArbDoorIDs     = map[int]bool{39251: true, 39253: true}

	sotfVampyreFirst = []string{
		"Anaric", "Balnar", "Carnivar", "Dracona", "Epsenti", "Haemar", "Kaerin", "Leardin",
		"Molark", "Morytan", "Noctil", "Remian", "Rumelo", "Sanguinak", "Vanpyrus", "Varniprus",
	}
	sotfVampyreLast = []string{
		"Caermoran", "Caernivus", "Constantine", "Diaemus", "Draskarin", "Helsing", "Jargarin",
		"Kardava", "Lasarin", "Lugosi", "Mortabel", "Nightshade", "Rasputin", "Sanguine",
		"von Pitt", "von Tyn",
	}
)

// Tiles.
var (
	sotfVeliafSlepe    = game.Location{X: 3729, Y: 3318, Z: 0}
	sotfHamelnChurch   = game.Location{X: 3736, Y: 3316, Z: 0}
	sotfCarlPub        = game.Location{X: 3749, Y: 3298, Z: 0}
	sotfBarrelTile     = game.Location{X: 3749, Y: 3291, Z: 0}
	sotfKroyArrival    = game.Location{X: 3728, Y: 9742, Z: 1}
	sotfKroyLab        = game.Location{X: 3727, Y: 9759, Z: 1}
	sotfKroyTables     = []game.Location{{X: 3729, Y: 9760, Z: 1}, {X: 3725, Y: 9759, Z: 1}}
	sotfKroyTableFaces = []int{0, 3}
	sotfDrezelTemple   = game.Location{X: 3439, Y: 9896, Z: 0}
	sotfVeliafPater    = game.Location{X: 3440, Y: 9897, Z: 0}
	sotfIvanMeeting    = game.Location{X: 3548, Y: 3516, Z: 0}
	sotfVeliafWoods    = game.Location{X: 3549, Y: 3517, Z: 0}
	sotfIvanTrek       = game.Location{X: 3444, Y: 3485, Z: 0}
	sotfTrekStart      = game.Location{X: 3445, Y: 3412, Z: 0}
	sotfTrekTree       = game.Location{X: 3442, Y: 3408, Z: 0}
	sotfTrekCrossed    = game.Location{X: 3437, Y: 3402, Z: 0}
	sotfTrekRucksack   = game.Location{X: 3446, Y: 3411, Z: 0}
	sotfBridgeTile     = game.Location{X: 3439, Y: 3400, Z: 0}
	sotfDeadTreeTile   = game.Location{X: 3441, Y: 3403, Z: 0}
	sotfZombieTile     = game.Location{X: 3442, Y: 3398, Z: 0}
	sotfTrekNailTiles  = []game.Location{{X: 3436, Y: 3401, Z: 0}, {X: 3432, Y: 3403, Z: 0}}
	sotfTrekJuviTiles  = []game.Location{{X: 3426, Y: 3390, Z: 0}, {X: 3424, Y: 3388, Z: 0}}
	sotfBurghDocks     = game.Location{X: 3523, Y: 3169, Z: 0}
	sotfBurghLanding   = game.Location{X: 3529, Y: 3169, Z: 0}
	sotfIvanBoathouse  = game.Location{X: 3530, Y: 3169, Z: 0}
	sotfVeliafBoat     = game.Location{X: 3529, Y: 3168, Z: 0}
	sotfIcyeneDock     = game.Location{X: 3696, Y: 3198, Z: 0}
	sotfIcyeneLanding  = game.Location{X: 3696, Y: 3199, Z: 0}
	sotfGraveVeliaf    = game.Location{X: 3689, Y: 3182, Z: 0}
	sotfGraveSafalaan  = game.Location{X: 3707, Y: 3186, Z: 0}
	sotfGraveVanescula = game.Location{X: 3705, Y: 3189, Z: 0}
	sotfGraveVertida   = game.Location{X: 3697, Y: 3186, Z: 0}
	sotfGraveKael      = game.Location{X: 3686, Y: 3186, Z: 0}
	sotfGraveRadigad   = game.Location{X: 3690, Y: 3189, Z: 0}
	sotfGravePolmafi   = game.Location{X: 3705, Y: 3182, Z: 0}
	sotfGraveIvan      = game.Location{X: 3696, Y: 3181, Z: 0}
	sotfMausDoorTile   = game.Location{X: 3704, Y: 3190, Z: 0}
	sotfMausInside     = game.Location{X: 3704, Y: 3191, Z: 0}
	sotfMausExit       = game.Location{X: 3704, Y: 3188, Z: 0}
	sotfSafalaanWalk   = game.Location{X: 3696, Y: 3204, Z: 0}
	sotfHideVertida    = game.Location{X: 3599, Y: 9611, Z: 0}
	sotfHideIvan       = game.Location{X: 3598, Y: 9613, Z: 0}
	sotfHidePolmafi    = game.Location{X: 3601, Y: 9612, Z: 0}
	sotfChestTile      = game.Location{X: 3600, Y: 9617, Z: 0}
	sotfLabSafalaan    = game.Location{X: 3611, Y: 9737, Z: 0}
	sotfLabBloodveld   = game.Location{X: 3600, Y: 9740, Z: 0}
	sotfDamienManor    = game.Location{X: 3718, Y: 3358, Z: 1}
	sotfPrisonMaria    = game.Location{X: 3618, Y: 3377, Z: 0}
	sotfDarkmeyerArr   = game.Location{X: 3627, Y: 3332, Z: 0}
	sotfCrackMeiyer    = game.Location{X: 3627, Y: 3328, Z: 0}
	sotfCastleArena    = game.Location{X: 3565, Y: 3362, Z: 0}
	sotfBurghHideout   = game.Location{X: 3494, Y: 9628, Z: 0}
	sotfMedallionTile  = game.Location{X: 3592, Y: 3337, Z: 0}
	sotfSlepeDock      = game.Location{X: 3666, Y: 3279, Z: 0}
)

type sotfCarlStep struct {
	x, y     int
	lookBack bool
}

// Captured Carl route (capture 1637 ticks 1164-1504),
// transcribed from upstream.
var sotfCarlRoute = []sotfCarlStep{
	{3748, 3310, false}, {3748, 3311, false}, {3748, 3312, false}, {3748, 3313, false}, {3748, 3314, false}, {3748, 3315, false},
	{3748, 3316, false}, {3748, 3317, false}, {3748, 3318, true}, {3748, 3319, false}, {3747, 3320, false}, {3747, 3321, false},
	{3747, 3322, false}, {3746, 3323, false}, {3746, 3324, false}, {3745, 3325, false}, {3744, 3326, false}, {3743, 3327, false},
	{3742, 3328, false}, {3741, 3328, false}, {3740, 3328, false}, {3739, 3328, false}, {3738, 3328, false}, {3737, 3328, false},
	{3736, 3328, false}, {3735, 3328, false}, {3734, 3328, true}, {3733, 3328, false}, {3732, 3327, false}, {3731, 3326, false},
	{3730, 3326, false}, {3729, 3325, false}, {3728, 3325, false}, {3727, 3324, false}, {3726, 3324, false}, {3725, 3324, false},
	{3724, 3324, false}, {3723, 3324, false}, {3722, 3324, false}, {3721, 3325, false}, {3720, 3326, false}, {3719, 3327, false},
	{3718, 3327, false}, {3717, 3328, false}, {3716, 3328, false}, {3715, 3328, false}, {3714, 3328, true}, {3713, 3328, false},
	{3712, 3328, false}, {3711, 3328, false}, {3710, 3327, false}, {3709, 3326, false}, {3708, 3325, false}, {3707, 3324, false},
	{3706, 3324, false}, {3705, 3324, false}, {3704, 3324, false}, {3703, 3323, false}, {3702, 3322, false}, {3702, 3321, false},
	{3702, 3320, false}, {3702, 3319, true}, {3702, 3318, false}, {3703, 3317, false}, {3703, 3316, false}, {3703, 3315, false},
	{3703, 3314, false}, {3703, 3313, false}, {3703, 3312, false}, {3704, 3311, false}, {3705, 3311, false}, {3706, 3311, false},
	{3707, 3311, false}, {3708, 3311, false}, {3709, 3311, false}, {3710, 3312, false}, {3711, 3313, false}, {3712, 3313, false},
	{3713, 3313, false}, {3714, 3313, false}, {3715, 3314, false}, {3716, 3315, false}, {3717, 3316, false}, {3718, 3317, false},
	{3719, 3317, false}, {3720, 3317, false}, {3721, 3317, false}, {3722, 3317, true}, {3723, 3317, false}, {3724, 3317, false},
	{3725, 3317, false}, {3726, 3317, false}, {3727, 3317, false}, {3728, 3317, false}, {3729, 3317, false}, {3730, 3317, false},
	{3731, 3316, false}, {3732, 3315, false}, {3732, 3314, false}, {3732, 3313, false}, {3733, 3312, false}, {3733, 3311, false},
	{3733, 3310, false}, {3733, 3309, false}, {3732, 3308, false}, {3731, 3308, false}, {3730, 3308, false}, {3729, 3308, false},
	{3728, 3307, false}, {3728, 3306, false}, {3728, 3305, false}, {3728, 3304, false},
}

const (
	sotfCarlFailDist  = 14
	sotfCarlViewRange = 10
	sotfCarlLookTicks = 15
	sotfFlailSaleVar  = "a-bloody-show-vanstrom-during-the-fight-talking-to-veliaf-after-leaving-the-fight"
	sotfFlailLeft     = "You need your blisterwood flail with you."
)

type sotfPuzzle struct {
	marked, flagged int
	rowSums         [5]int
	colSums         [5]int
}

type sotfLocSwap struct {
	id   int
	loc  game.Location
	typ  int
	face int
}

type sotfCarlSession struct {
	npc           *game.NPC
	index         int
	stuck         int
	grace         int
	lookBackTicks int
	facingX       int
	facingY       int
	lastX, lastY  int
}

type sotfVanstromFight struct {
	npc        *game.NPC
	phase      int
	ticks      int
	bloodvelds []*game.NPC
	orbs       []game.Location
}

type sotfFireFight struct {
	npc   *game.NPC
	ticks int
	fires map[game.Location]bool
	casts []sotfPendingCast
	warn  bool
}

type sotfPendingCast struct {
	tile game.Location
	at   int
}

type sinsOfTheFather struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	spawns      map[*game.Player]map[string]*game.NPC
	locSwaps    map[*game.Player]map[string]sotfLocSwap
	puzzles     map[*game.Player]*sotfPuzzle
	valveMenus  map[*game.Player]int // player -> shift
	vanstrom    map[*game.Player]*sotfVanstromFight
	fires       map[*game.Player]*sotfFireFight
	carl        map[*game.Player]*sotfCarlSession
	carlFail    map[*game.Player][]*game.NPC
	flailBought map[*game.Player]bool
	mausScene   map[*game.Player]bool
}

func (q *sinsOfTheFather) stage(p *game.Player) int { return q.quest.GetStage(p) }

func sotfHeld(p *game.Player, itemID, amount int) bool { return p81Has(p, itemID, amount) }

func sotfGive(p *game.Player, itemID, amount int) bool {
	if amount <= 0 {
		return true
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You don't have enough inventory space.")
		return false
	}
	p81Give(p, itemID, amount)
	return true
}

func (q *sinsOfTheFather) bits(p *game.Player) int { return p81Attr(p, sotfAttrBits) }

func (q *sinsOfTheFather) hasBit(p *game.Player, bit int) bool {
	return q.bits(p)&bit != 0
}

func (q *sinsOfTheFather) setBit(p *game.Player, bit int) {
	if !q.hasBit(p, bit) {
		p.SetAttribute(sotfAttrBits, q.bits(p)|bit)
	}
}

func (q *sinsOfTheFather) field(p *game.Player, shift, width int) int {
	return (q.bits(p) >> shift) & ((1 << width) - 1)
}

func (q *sinsOfTheFather) setField(p *game.Player, shift, width, value int) {
	mask := ((1 << width) - 1) << shift
	p.SetAttribute(sotfAttrBits, (q.bits(p)&^mask)|((value&((1<<width)-1))<<shift))
}

func (q *sinsOfTheFather) allConvinced(p *game.Player) bool {
	return q.bits(p)&sotfConvincedMask == sotfConvincedMask
}

func (q *sinsOfTheFather) setConvinced(p *game.Player, bit int) {
	q.setBit(p, bit)
	q.syncVisuals(p)
}

func sotfNear(p *game.Player, spot game.Location, radius int) bool {
	loc := p.Location()
	dx, dy := loc.X-spot.X, loc.Y-spot.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx < dy {
		dx = dy
	}
	return dx <= radius
}

func (q *sinsOfTheFather) later(p *game.Player, ticks int, fn func()) {
	if q.rt.taskManager() == nil {
		fn()
		return
	}
	q.rt.p81Later(p, ticks, func() {
		if p.IsRegistered() {
			fn()
		}
	})
}

func sotfWithoutLeadingJumps(steps []definition.DialogueStep) []definition.DialogueStep {
	start := 0
	for start < len(steps) && steps[start].Type == "jump" {
		start++
	}
	if start > 0 {
		return steps[start:]
	}
	return steps
}

func (q *sinsOfTheFather) play(p *game.Player, npcID int, variant string) bool {
	return q.playNPC(p, npcID, variant, nil)
}

func (q *sinsOfTheFather) playNPC(p *game.Player, npcID int, variant string, npc *game.NPC) bool {
	return q.rt.startTranscriptSelect(p, npcID, sotfPage, variant, npc,
		sotfWithoutLeadingJumps)
}

func sotfSay(p *game.Player, npcID int, text string) bool {
	if p == nil || p.GetDialogueManager() == nil {
		return false
	}
	p.GetDialogueManager().StartDialogues(
		game.NewDialogueChainBuilder().Add(game.NewNpcDialogue(0, npcID, text)))
	return true
}

func (q *sinsOfTheFather) vampyreName(p *game.Player) string {
	if stored, ok := p.GetAttribute(sotfAttrName).(string); ok && stored != "" {
		return stored
	}
	name := sotfVampyreFirst[p81RandInt(len(sotfVampyreFirst))] + " " +
		sotfVampyreLast[p81RandInt(len(sotfVampyreLast))]
	p.SetAttribute(sotfAttrName, name)
	return name
}

func (q *sinsOfTheFather) fillTranscriptText(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	text := event.Text
	if strings.Contains(strings.ToLower(text), "[vampyre name]") {
		text = regexp.MustCompile(`(?i)\[vampyre name\]`).
			ReplaceAllString(text, q.vampyreName(event.Player))
	}
	male := event.Player.Appearance() == nil || event.Player.Appearance().IsMale()
	if strings.Contains(text, "[does he/does she/do they]") {
		repl := "does she"
		if male {
			repl = "does he"
		}
		text = regexp.MustCompile(`(?i)\[does he/does she/do they\]`).
			ReplaceAllString(text, repl)
	}
	if strings.Contains(text, "[He/She/They]") {
		repl := "She"
		if male {
			repl = "He"
		}
		text = strings.ReplaceAll(text, "[He/She/They]", repl)
	}
	event.Text = text
}

func (q *sinsOfTheFather) handleNpcLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID != sotfTraderSvenID || q.stage(p) < sotfStageDisguiseBrf ||
		q.hasBit(p, sotfBitSven) {
		return
	}
	q.setBit(p, sotfBitSven)
	q.syncVisuals(p)
}

// ---- requirements ----

var sotfRequiredSkills = []struct {
	skill int
	level int
	label string
}{
	{game.SkillWoodcutting, 62, "Woodcutting"},
	{game.SkillFletching, 60, "Fletching"},
	{game.SkillCrafting, 56, "Crafting"},
	{game.SkillAgility, 52, "Agility"},
	{game.SkillAttack, 50, "Attack"},
	{game.SkillSlayer, 50, "Slayer"},
	{game.SkillMagic, 49, "Magic"},
}

func (q *sinsOfTheFather) questComplete(p *game.Player, key string) bool {
	return k132aQuestComplete(q.rt, p, key)
}

func (q *sinsOfTheFather) questStarted(p *game.Player, key string) bool {
	if quest := q.rt.questByKey(key); quest != nil {
		return quest.IsStarted(p)
	}
	return k132aQuestStage(q.rt, p, key) > 0
}

func (q *sinsOfTheFather) tasteFlailReclaimDue(p *game.Player, npc *game.NPC) bool {
	request := map[string]any{"player": p, "needed": false}
	q.api.EmitCustomEvent("taste-of-hope:flail-reclaim", request)
	needed, _ := request["needed"].(bool)
	if !needed || q.stage(p) < sotfStageSafalaanWalk {
		return false
	}
	spot := p.Location()
	if npc != nil {
		spot = npc.Location()
	}
	dx, dy := spot.X-sotfHideVertida.X, spot.Y-sotfHideVertida.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx < dy {
		dx = dy
	}
	return dx <= 3
}

func (q *sinsOfTheFather) meetsRequirements(p *game.Player) bool {
	if !q.questComplete(p, "vampyre_slayer") || !q.questComplete(p, "taste_of_hope") {
		return false
	}
	for _, req := range sotfRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			return false
		}
	}
	return true
}

func (q *sinsOfTheFather) requirementsMessage(p *game.Player) {
	if !q.questComplete(p, "vampyre_slayer") {
		p.SendMessage("You must have completed Vampyre Slayer to start this quest.")
	}
	if !q.questComplete(p, "taste_of_hope") {
		p.SendMessage("You must have completed A Taste of Hope to start this quest.")
	}
	for _, req := range sotfRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			p.SendMessage("You need " + itoa(req.level) + " " + req.label +
				" to start this quest.")
		}
	}
}

func sotfCombatLevel(p *game.Player) int {
	level := func(skill int) float64 { return float64(p.Skills().MaxLevel(skill)) }
	base := 0.25 * (level(game.SkillDefence) + level(game.SkillHitpoints) +
		float64(int(level(game.SkillPrayer))/2))
	melee := 0.325 * (level(game.SkillAttack) + level(game.SkillStrength))
	ranged := 0.325 * float64(int(level(game.SkillRanged)*1.5))
	magic := 0.325 * float64(int(level(game.SkillMagic)*1.5))
	best := melee
	if ranged > best {
		best = ranged
	}
	if magic > best {
		best = magic
	}
	return int(base + best)
}

// ---- inventory helpers ----

func sotfAllHeld(p *game.Player, ids []int) bool {
	for _, id := range ids {
		if !sotfHeld(p, id, 1) {
			return false
		}
	}
	return true
}

func sotfHasVyreNoble(p *game.Player) bool {
	return sotfAllHeld(p, sotfNobleUnscented) || sotfAllHeld(p, sotfNobleScented)
}

func sotfHasVyrewatch(p *game.Player) bool { return sotfAllHeld(p, sotfVyrewatchIDs) }

func sotfEquipped(p *game.Player, itemID int) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	for slot := 0; slot < 14; slot++ {
		if p.Equipment().ItemAt(slot).ID() == itemID {
			return true
		}
	}
	return false
}

func sotfHasBlisterFlail(p *game.Player) bool {
	return sotfHeld(p, sotfItemBlisterFlail, 1) || sotfEquipped(p, sotfItemBlisterFlail)
}

func sotfBanked(p *game.Player, itemID int) bool {
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(itemID) > 0 {
			return true
		}
	}
	return false
}

func sotfOwnsBlisterFlail(p *game.Player) bool {
	return sotfHasBlisterFlail(p) || sotfBanked(p, sotfItemBlisterFlail)
}

func (q *sinsOfTheFather) flailLost(p *game.Player, stage int) bool {
	return stage >= sotfStageFlail && stage < sotfStageVanstromDead &&
		!sotfOwnsBlisterFlail(p)
}

func sotfLogCount(p *game.Player) int {
	if p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetAmount(sotfItemLogs)
}

var sotfAxeName = regexp.MustCompile(`(?i)(^| )axe$`)

func sotfIsAxe(p *game.Player, itemID int) bool {
	return sotfAxeName.MatchString(p.ItemName(itemID))
}

func sotfHasAxe(p *game.Player) bool {
	if p.Inventory() != nil {
		for slot := 0; slot < 28; slot++ {
			if item := p.Inventory().ItemAt(slot); item.ID() > 0 &&
				sotfIsAxe(p, item.ID()) {
				return true
			}
		}
	}
	if p.Equipment() != nil {
		weapon := p.Equipment().ItemAt(game.WeaponSlot).ID()
		return weapon > 0 && sotfIsAxe(p, weapon)
	}
	return false
}

func sotfHasKnife(p *game.Player) bool {
	return sotfHeld(p, sotfItemKnife, 1) ||
		(p.Equipment() != nil &&
			p.Equipment().ItemAt(game.WeaponSlot).ID() == sotfItemKnife)
}

func sotfSwapOutfit(p *game.Player, fromIDs, toIDs []int) {
	for _, id := range fromIDs {
		for p.Inventory().GetAmount(id) > 0 {
			p81Delete(p, id, 1)
		}
	}
	for _, id := range toIDs {
		sotfGive(p, id, 1)
	}
}

func sotfBridgeRepairs(p *game.Player) int {
	v := p81Attr(p, sotfAttrBridge)
	if v < 0 {
		return 0
	}
	if v > 3 {
		return 3
	}
	return v
}

func (q *sinsOfTheFather) requiredGallons(p *game.Player) int {
	if stored := q.field(p, sotfGallonsShift, 6); stored > 0 {
		return stored
	}
	gallons := 7*p81RandInt(6) + 4*p81RandInt(6)
	if gallons == 0 {
		gallons = 4
	}
	q.setField(p, sotfGallonsShift, 6, gallons)
	return gallons
}

func (q *sinsOfTheFather) waterTotal(p *game.Player) int {
	return 7*q.field(p, sotfValveNShift, 3) + 4*q.field(p, sotfValveSShift, 3)
}

// ---- owner-only spawns ----

func (q *sinsOfTheFather) spawnKey(p *game.Player, key string, npcID int, tile game.Location) *game.NPC {
	if p == nil {
		return nil
	}
	byKey := q.spawns[p]
	if byKey == nil {
		byKey = map[string]*game.NPC{}
		q.spawns[p] = byKey
	}
	if existing := byKey[key]; existing != nil {
		if existing.ID == npcID && existing.Location() == tile && existing.IsRegistered() {
			return existing
		}
		q.api.RemoveNpc(existing)
		delete(byKey, key)
	}
	if npc := p81SpawnOwner(q.api, npcID, tile, p); npc != nil {
		byKey[key] = npc
		return npc
	}
	return nil
}

func (q *sinsOfTheFather) despawnKey(p *game.Player, key string) {
	if npc := q.spawns[p][key]; npc != nil {
		q.api.RemoveNpc(npc)
		delete(q.spawns[p], key)
	}
}

func (q *sinsOfTheFather) despawnAll(p *game.Player) {
	for key := range q.spawns[p] {
		q.despawnKey(p, key)
	}
	delete(q.spawns, p)
}

func (q *sinsOfTheFather) spawnAt(p *game.Player, key string, npcID int, tile game.Location, from, to int) {
	stage := q.stage(p)
	if stage >= from && stage < to {
		q.spawnKey(p, key, npcID, tile)
	} else {
		q.despawnKey(p, key)
	}
}

// Carl follow (area-scoped tick; see header gap on sight).
func (q *sinsOfTheFather) removeCarlFollow(p *game.Player) {
	if session := q.carl[p]; session != nil {
		delete(q.carl, p)
		if session.npc != nil {
			q.api.RemoveNpc(session.npc)
		}
	}
}

func (q *sinsOfTheFather) carlProgress(p *game.Player) int {
	if v := p81Attr(p, sotfAttrCarl); v > 0 {
		return v
	}
	return 0
}

func (q *sinsOfTheFather) startCarlFollow(p *game.Player) {
	q.removeCarlFollow(p)
	index := q.carlProgress(p)
	if index > len(sotfCarlRoute)-1 {
		index = len(sotfCarlRoute) - 1
	}
	start := sotfCarlRoute[index]
	npc := p81SpawnOwner(q.api, sotfCarlFollowID,
		game.Location{X: start.x, Y: start.y, Z: 0}, p)
	if npc == nil {
		return
	}
	q.carl[p] = &sotfCarlSession{
		npc: npc, index: index, grace: 2, facingX: 1,
		lastX: start.x, lastY: start.y,
	}
}

func (q *sinsOfTheFather) failCarlFollow(p *game.Player, caught bool) {
	session := q.carl[p]
	if session == nil {
		return
	}
	delete(q.carl, p)
	q.carlFail[p] = append(q.carlFail[p], session.npc)
	p.SetAttribute(sotfAttrCarl, 0)
	q.quest.SetStage(p, sotfStageHameln)
	q.applyStageSpawns(p)
	q.syncQuestObjects(p)
	variant := "plague-s-end-if-the-player-falls-too-far-behind-carl"
	if caught {
		variant = "plague-s-end-if-caught-by-carl"
	}
	q.playNPC(p, sotfCarlID, variant, session.npc)
	npc := session.npc
	q.later(p, 3, func() {
		kept := q.carlFail[p][:0]
		for _, actor := range q.carlFail[p] {
			if actor != npc {
				kept = append(kept, actor)
			}
		}
		q.carlFail[p] = kept
		q.api.RemoveNpc(npc)
	})
}

func sotfCarlSees(p *game.Player, guard game.Location, facingX, facingY int) bool {
	loc := p.Location()
	dx, dy := loc.X-guard.X, loc.Y-guard.Y
	dist := dx
	if dy > dist {
		dist = dy
	}
	if -dx > dist {
		dist = -dx
	}
	if -dy > dist {
		dist = -dy
	}
	if dist > sotfCarlViewRange {
		return false
	}
	return facingX*dx+facingY*dy > 0
}

func (q *sinsOfTheFather) tickCarlFollow(p *game.Player) {
	session := q.carl[p]
	if session == nil {
		return
	}
	if session.npc == nil || q.stage(p) != sotfStageFollowing || q.hasBit(p, sotfBitTrail) {
		q.removeCarlFollow(p)
		return
	}
	guard := session.npc.Location()
	loc := p.Location()
	dx, dy := loc.X-guard.X, loc.Y-guard.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	distance := dx
	if dy > distance {
		distance = dy
	}
	if session.grace > 0 {
		session.grace--
	} else if distance <= 1 {
		q.failCarlFollow(p, true)
		return
	} else if distance > sotfCarlFailDist {
		q.failCarlFollow(p, false)
		return
	}
	if session.lookBackTicks > 0 {
		if session.grace == 0 && sotfCarlSees(p, guard, session.facingX, session.facingY) {
			q.failCarlFollow(p, true)
			return
		}
		session.lookBackTicks--
		return
	}
	if session.index >= len(sotfCarlRoute) {
		q.setBit(p, sotfBitTrail)
		p.SetAttribute(sotfAttrCarl, 0)
		q.removeCarlFollow(p)
		p.SendMessage("You follow Carl to the crypt. You can now go down the stairs.")
		return
	}
	target := sotfCarlRoute[session.index]
	if guard.X == target.x && guard.Y == target.y {
		previous := target
		if session.index > 0 {
			previous = sotfCarlRoute[session.index-1]
		}
		session.index++
		p.SetAttribute(sotfAttrCarl, session.index)
		session.stuck = 0
		if target.lookBack && session.grace == 0 {
			fx, fy := signInt(previous.x-target.x), signInt(previous.y-target.y)
			if fx == 0 && fy == 0 {
				fx = 1
			}
			session.facingX, session.facingY = fx, fy
			session.lookBackTicks = sotfCarlLookTicks
			face := game.Location{X: target.x + fx, Y: target.y + fy, Z: 0}
			session.npc.SetPositionToFace(&face)
			return
		}
		if session.index < len(sotfCarlRoute) {
			next := sotfCarlRoute[session.index]
			if queue := session.npc.MovementQueue(); queue != nil {
				queue.AddSteps(game.Location{X: next.x, Y: next.y, Z: 0})
			}
		}
		return
	}
	if guard.X == session.lastX && guard.Y == session.lastY {
		session.stuck++
	} else {
		session.stuck = 0
		session.lastX, session.lastY = guard.X, guard.Y
	}
	if queue := session.npc.MovementQueue(); queue != nil && queue.Size() > 0 {
		if session.stuck > 8 {
			queue.Reset(true)
		} else {
			return
		}
	}
	if session.stuck > 8 {
		p81MoveNPC(session.npc, game.Location{X: target.x, Y: target.y, Z: 0})
	} else if queue := session.npc.MovementQueue(); queue != nil {
		queue.AddSteps(game.Location{X: target.x, Y: target.y, Z: 0})
	}
}

func (q *sinsOfTheFather) applyStageSpawns(p *game.Player) {
	if p == nil {
		return
	}
	stage := q.stage(p)
	q.spawnAt(p, "veliaf_slepe_start", sotfVeliafID, sotfVeliafSlepe, sotfStageUnstarted, sotfStageVeliafReport)
	q.spawnAt(p, "veliaf_pater", sotfVeliafID, sotfVeliafPater, sotfStageVeliafReport, sotfStagePaterdomus)
	q.spawnAt(p, "veliaf_woods", sotfVeliafID, sotfVeliafWoods, sotfStagePaterdomus, sotfStageMeeting)
	q.spawnAt(p, "veliaf_boat", sotfVeliafID, sotfVeliafBoat, sotfStageEscortDone, sotfStageGraveyard)
	q.spawnAt(p, "veliaf_grave_main", sotfVeliafID, sotfGraveVeliaf, sotfStageGraveyard, sotfStageDisguiseRdy)
	q.spawnAt(p, "veliaf_slepe_damien", sotfVeliafID, sotfVeliafSlepe, sotfStageDisguiseRdy, sotfStageDarkmeyerPln)
	q.spawnAt(p, "veliaf_grave_late", sotfVeliafID, sotfGraveVeliaf, sotfStageDarkmeyerPln, sotfStageVanstromDead)
	q.spawnAt(p, "drezel", sotfDrezelID, sotfDrezelTemple, sotfStageVeliafReport, sotfStageMeeting)
	q.spawnAt(p, "ivan_meet", sotfIvanID, sotfIvanMeeting, sotfStagePaterdomus, sotfStageMeeting)
	q.spawnAt(p, "ivan_start", sotfIvanEscortID, sotfIvanTrek, sotfStageMeeting, sotfStageEscort)
	q.spawnAt(p, "ivan_boat", sotfIvanID, sotfIvanBoathouse, sotfStageEscortDone, sotfStageGraveyard)
	q.spawnAt(p, "ivan_grave", sotfIvanID, sotfGraveIvan, sotfStageGraveyard, sotfStageVanstromDead)
	q.spawnAt(p, "ivan_escape", sotfIvanID, sotfBurghHideout, sotfStageVanstromDead, sotfStageComplete)
	if q.quest.IsComplete(p) {
		q.spawnKey(p, "ivan_post", sotfIvanID, sotfHideIvan)
	} else {
		q.despawnKey(p, "ivan_post")
	}
	q.spawnAt(p, "hameln", sotfHamelnID, sotfHamelnChurch, sotfStageStarted, sotfStageFollowing)
	q.spawnAt(p, "carl", sotfCarlID, sotfCarlPub, sotfStageHameln, sotfStageFollowing)
	if stage == sotfStageFollowing && !q.hasBit(p, sotfBitTrail) && p.Location().Z == 0 {
		if q.carl[p] == nil {
			q.startCarlFollow(p)
		}
	} else {
		q.removeCarlFollow(p)
	}
	q.spawnAt(p, "vanescula", sotfVanesculaID, sotfGraveVanescula, sotfStageGraveyard, sotfStageCastle)
	q.spawnAt(p, "vertida_grave", sotfVertidaID, sotfGraveVertida, sotfStageGraveyard, sotfStageLogsGiven)
	q.spawnAt(p, "vertida_hideout", sotfVertidaID, sotfHideVertida, sotfStageLogsGiven, sotfStageVanstromDead)
	q.spawnAt(p, "kael", sotfKaelID, sotfGraveKael, sotfStageGraveyard, sotfStageCastle)
	q.spawnAt(p, "radigad", sotfRadigadID, sotfGraveRadigad, sotfStageGraveyard, sotfStageCastle)
	q.spawnAt(p, "polmafi_grave1", sotfPolmafiID, sotfGravePolmafi, sotfStageGraveyard, sotfStageDisguiseBrf)
	q.spawnAt(p, "polmafi_hideout1", sotfPolmafiID, sotfHidePolmafi, sotfStageDisguiseBrf, sotfStageDamienDone)
	q.spawnAt(p, "polmafi_grave2", sotfPolmafiID, sotfGravePolmafi, sotfStageDamienDone, sotfStageLogsGiven)
	q.spawnAt(p, "polmafi_hideout2", sotfPolmafiID, sotfHidePolmafi, sotfStageLogsGiven, sotfStageVanstromDead)
	q.spawnAt(p, "maria", sotfMariaID, sotfPrisonMaria, sotfStagePrison, sotfStageArboretum)
	q.spawnAt(p, "safalaan_grave1", sotfSafalaanID, sotfGraveSafalaan, sotfStageGraveyard, sotfStageLabPlan)
	q.spawnAt(p, "safalaan_lab", sotfSafalaanID, sotfLabSafalaan, sotfStageLabPlan, sotfStageLabDone)
	q.spawnAt(p, "safalaan_grave2", sotfSafalaanID, sotfGraveSafalaan, sotfStageLabDone, sotfStageSafalaanWalk)
	q.spawnAt(p, "safalaan_walk", sotfSafalaanID, sotfSafalaanWalk, sotfStageSafalaanWalk, sotfStageCastle)
	if stage >= sotfStageCarlDone && stage < sotfStageKroyDead && q.hasBit(p, sotfBitTrail) {
		q.spawnKey(p, "kroy_fight", sotfKroyID, sotfKroyLab)
	} else {
		q.despawnKey(p, "kroy_fight")
	}
	if stage == sotfStageBloodveld {
		q.spawnKey(p, "bloodveld", sotfBloodveldID, sotfLabBloodveld)
	} else {
		q.despawnKey(p, "bloodveld")
	}
	if stage >= sotfStageDisguiseRdy && stage < sotfStageDamienDone && q.hasBit(p, sotfBitDamien) {
		if damien := q.spawnKey(p, "damien_fight", sotfDamienID, sotfDamienManor); damien != nil {
			q.firesStart(p, damien)
		}
	} else {
		q.despawnKey(p, "damien_fight")
		q.firesStop(p)
	}
	if stage >= sotfStageEscort && stage < sotfStageEscortDone {
		q.spawnKey(p, "ivan_trek", sotfIvanEscortID, sotfTrekStart)
		nails := q.field(p, sotfNailShift, 2)
		juvis := q.field(p, sotfJuviShift, 2)
		if q.hasBit(p, sotfBitTrek) && nails < 2 {
			q.spawnKey(p, "nail1", sotfNailBeastIDs[0], sotfTrekNailTiles[0])
			q.spawnKey(p, "nail2", sotfNailBeastIDs[1], sotfTrekNailTiles[1])
		} else {
			q.despawnKey(p, "nail1")
			q.despawnKey(p, "nail2")
		}
		if nails >= 2 && !q.hasBit(p, sotfBitBridge) {
			q.spawnKey(p, "zombie", sotfZombieID, sotfZombieTile)
		} else {
			q.despawnKey(p, "zombie")
		}
		if nails >= 2 && q.hasBit(p, sotfBitBridge) && juvis < 2 {
			q.spawnKey(p, "juvi1", sotfJuviIDs[0], sotfTrekJuviTiles[0])
			q.spawnKey(p, "juvi2", sotfJuviIDs[1], sotfTrekJuviTiles[1])
		} else {
			q.despawnKey(p, "juvi1")
			q.despawnKey(p, "juvi2")
		}
	} else {
		for _, key := range []string{"ivan_trek", "nail1", "nail2", "zombie", "juvi1", "juvi2"} {
			q.despawnKey(p, key)
		}
	}
	if stage >= sotfStageCastle && stage < sotfStageVanstromDead && q.hasBit(p, sotfBitVanstrom) {
		if vanstrom := q.spawnKey(p, "vanstrom_fight", sotfVanstromID, sotfCastleArena); vanstrom != nil &&
			q.vanstrom[p] == nil {
			q.vanstrom[p] = &sotfVanstromFight{npc: vanstrom, phase: 1}
		}
	} else {
		q.despawnKey(p, "vanstrom_fight")
	}
}

// ---- personal object swaps ----

// sotfObjectSender is the session surface this quest
// sends through, in the real session's shapes:
// SendObjectRemoval takes no id, and upstream's
// sendConfig is the varp send.
type sotfObjectSender interface {
	SendObject(id, x, y, z, typ, face int)
	SendObjectRemoval(x, y, z, typ, face int)
	SendVarp(id, value int)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendString(text string, uid int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg)
	SendSound(soundID, volume, delay int)
}

func sotfSenderOf(p *game.Player) sotfObjectSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(sotfObjectSender)
	return sender
}

func (q *sinsOfTheFather) setLocSwap(p *game.Player, key string, swap *sotfLocSwap) {
	locs := q.locSwaps[p]
	if locs == nil {
		locs = map[string]sotfLocSwap{}
		q.locSwaps[p] = locs
	}
	existing, had := locs[key]
	if swap != nil && had && existing == *swap {
		return
	}
	sender := sotfSenderOf(p)
	if had {
		delete(locs, key)
		if sender != nil {
			sender.SendObjectRemoval(existing.loc.X, existing.loc.Y,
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

func sotfLocKey(tile game.Location) string {
	return itoa(tile.X) + "," + itoa(tile.Y) + "," + itoa(tile.Z)
}

func (q *sinsOfTheFather) syncPersonal(p *game.Player, tile game.Location, objectID, typ, face int) {
	if objectID == 0 {
		q.setLocSwap(p, sotfLocKey(tile), nil)
		return
	}
	q.setLocSwap(p, sotfLocKey(tile), &sotfLocSwap{id: objectID, loc: tile, typ: typ, face: face})
}

func (q *sinsOfTheFather) clearPersonal(p *game.Player, tile game.Location) {
	q.setLocSwap(p, sotfLocKey(tile), nil)
}

func (q *sinsOfTheFather) clearAllPersonal(p *game.Player) {
	for key := range q.locSwaps[p] {
		q.setLocSwap(p, key, nil)
	}
	delete(q.locSwaps, p)
}

func (q *sinsOfTheFather) syncQuestObjects(p *game.Player) {
	stage := q.stage(p)
	if stage >= sotfStageHameln && stage < sotfStageFollowing {
		q.syncPersonal(p, sotfBarrelTile, sotfObjBarrel, 10, 0)
	} else {
		q.clearPersonal(p, sotfBarrelTile)
	}
	if stage >= sotfStageEscortDone && stage < sotfStageComplete {
		q.syncPersonal(p, sotfBurghDocks, sotfObjBoat, 10, 0)
		q.syncPersonal(p, sotfIcyeneDock, sotfObjBoat, 10, 0)
	} else {
		q.clearPersonal(p, sotfBurghDocks)
		q.clearPersonal(p, sotfIcyeneDock)
	}
	if stage >= sotfStageKroyFight && stage < sotfStageLabDestroyed {
		for i, tile := range sotfKroyTables {
			bit := sotfBitTable1
			if i == 1 {
				bit = sotfBitTable2
			}
			id := sotfObjLabTable
			if q.hasBit(p, bit) {
				id = sotfObjBrokenTable
			}
			q.syncPersonal(p, tile, id, 10, sotfKroyTableFaces[i])
		}
	}
	if stage >= sotfStageEscort && stage < sotfStageEscortDone {
		if !q.hasBit(p, sotfBitTrek) {
			treeObject := sotfObjSwampVines
			if sotfHeld(p, sotfItemLongVine, 1) {
				treeObject = sotfObjSwampBranch
			} else if p81Flag(p, sotfAttrVine) {
				treeObject = sotfObjSwampTree
			}
			q.syncPersonal(p, sotfTrekTree, treeObject, 10, 0)
			q.syncPersonal(p, sotfTrekRucksack, sotfObjRucksack, 10, 0)
		} else {
			q.syncPersonal(p, sotfTrekTree, sotfObjSwampTree, 10, 0)
		}
		repairs := sotfBridgeRepairs(p)
		q.syncPersonal(p, sotfBridgeTile, sotfBridgeIDs[repairs], 22, 1)
		if q.field(p, sotfNailShift, 2) >= 2 && repairs < 3 {
			q.syncPersonal(p, sotfDeadTreeTile, sotfObjDeadTree, 10, 0)
		} else {
			q.clearPersonal(p, sotfDeadTreeTile)
		}
	} else {
		for _, tile := range []game.Location{sotfTrekTree, sotfTrekRucksack, sotfBridgeTile, sotfDeadTreeTile} {
			q.clearPersonal(p, tile)
		}
	}
	doorID := sotfObjMausDoorUnlk
	if stage >= sotfStagePuzzleDone {
		doorID = sotfObjMausDoorOpen
	}
	q.syncPersonal(p, sotfMausDoorTile, doorID, 0, 3)
}

func (q *sinsOfTheFather) syncVisuals(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarbit(sotfVBKael, boolInt(q.hasBit(p, sotfBitKael)))
	sender.SendVarbit(sotfVBVertida, boolInt(q.hasBit(p, sotfBitVertida)))
	sender.SendVarbit(sotfVBIvan, boolInt(q.hasBit(p, sotfBitIvan)))
	sender.SendVarbit(sotfVBPolmafi, boolInt(q.hasBit(p, sotfBitPolmafi)))
	sender.SendVarbit(sotfVBRadigad, boolInt(q.hasBit(p, sotfBitRadigad)))
	stage := q.stage(p)
	tableState := func(bit int) int {
		if q.hasBit(p, bit) {
			return 2
		}
		if stage >= sotfStageKroyDead {
			return 1
		}
		return 0
	}
	sender.SendVarbit(sotfVBKroyTbl1, tableState(sotfBitTable1))
	sender.SendVarbit(sotfVBKroyTbl2, tableState(sotfBitTable2))
	sender.SendVarbit(sotfVBSven, boolInt(q.hasBit(p, sotfBitSven)))
	sender.SendVarbit(sotfVBPuzzle, boolInt(stage >= sotfStagePuzzleDone))
	q.sendTomeVarbits(p)
}

func (q *sinsOfTheFather) sendTomeVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	used := p81Attr(p, sotfAttrTome)
	if used < 0 {
		used = 0
	}
	if used > sotfTomeMax {
		used = sotfTomeMax
	}
	first := used
	if first > 3 {
		first = 3
	}
	sender.SendVarbit(sotfVBTomeXP, first)
	bonus := used - 3
	if bonus < 0 {
		bonus = 0
	}
	sender.SendVarbit(sotfVBTomeBonus, bonus)
}

// Journal lines transcribed from upstream buildJournal.
var sotfJournal = []struct {
	at    int
	lines []string
}{
	{sotfStageComplete, []string{"<str>I found the source of the Sleeper Plague in Slepe: vampyres had</str>", "<str>dosed the Bloody Bracers, and I put a stop to Kroy's work.</str>", "<str>Vanescula Drakan offered the Myreque a chance to kill her brother,</str>", "<str>and Safalaan learned the truth of his icyene heritage.</str>", "<str>I infiltrated Darkmeyer, cut blisterwood from the Arboretum and</str>", "<str>helped forge weapons for the final battle at Castle Drakan.</str>", "", "<col=ff0000>QUEST COMPLETE!</col>"}},
	{sotfStageVanstromDead, []string{"Vanstrom Klause has fallen. Ivan teleported us out of Castle Drakan,", "but Safalaan was left behind.", "", "I should speak to <col=800000>Ivan</col> at the hideout."}},
	{sotfStageCastle, []string{"Vanescula has taken us to Castle Drakan as her prisoners.", "", "I must face <col=800000>Vanstrom Klause</col>."}},
	{sotfStageSafalaanWalk, []string{"Safalaan has gone for a walk north of the Icyene Graveyard.", "", "I should find him, then tell <col=800000>Vanescula</col> we are ready."}},
	{sotfStageFlail, []string{"I have a <col=800000>blisterwood flail</col>.", "", "I should return to the <col=800000>Icyene Graveyard</col>."}},
	{sotfStageVertidaLogs, []string{"Vertida told me how to make the new weapons: embed a ruby in a", "blessed silver sickle, enchant it, add a blisterwood log, then attach", "the blisterwood sickle to my Ivandis flail."}},
	{sotfStageLogsGiven, []string{"Vanescula took the blisterwood logs and sent me to", "<col=800000>Vertida</col> in the Meiyerditch hideout."}},
	{sotfStageLogs, []string{"I have cut eight <col=800000>blisterwood logs</col>.", "", "I should return to <col=800000>Vanescula</col> at the Icyene Graveyard."}},
	{sotfStageArboretum, []string{"Desmodus has let me into the Arboretum.", "", "I should search the shelves, read the old note, set the valves to the", "required flow and chop eight logs from the Blisterwood tree."}},
	{sotfStageSlavesDone, []string{"The Gadderanks slaves will be returned to Desmodus.", "", "I should tell <col=800000>Desmodus Lasiurus</col> so he lets me into the", "Arboretum."}},
	{sotfStagePrison, []string{"I found the Gadderanks in Lord Jovkai's prison. Vanstrom nearly", "recognised me, but Sarius Guile intervened.", "", "I should return to <col=800000>Desmodus</col> at the Arboretum."}},
	{sotfStageMordan, []string{"Mordan Nikazsi sold Desmodus' slaves to Lord Alexei Jovkai.", "", "I should find them in <col=800000>Lord Jovkai's prison</col> north of the", "Arboretum."}},
	{sotfStageDarkmeyer, []string{"I entered <col=800000>Darkmeyer</col> through the cracked wall.", "", "I need to get into the Arboretum. Its guard, Desmodus Lasiurus,", "wants a juvinate called Mordan Nikazsi found first."}},
	{sotfStageDarkmeyerPln, []string{"Vanescula says the only Blisterwood tree is in Efaritay's Arboretum,", "in the middle of Darkmeyer.", "", "I can enter the city through a <col=800000>crack in the southern wall</col> of", "Meiyerditch, north of the daeyalt mine."}},
	{sotfStageDamienDone, []string{"Damien Leucurte is dead and I scented my disguise with his blood.", "", "I should return to <col=800000>Vanescula</col> at the Icyene Graveyard."}},
	{sotfStageDisguiseRdy, []string{"Vanescula wants Damien Leucurte dead so I can use his noble blood to", "scent the disguise.", "", "I should meet <col=800000>Veliaf</col> outside the church in Slepe."}},
	{sotfStageDisguiseBrf, []string{"I need a <col=800000>vyre noble disguise</col>: buy a vyrewatch outfit from", "Trader Sven in Meiyerditch, have Polmafi adapt it at the hideout,", "then return to Vanescula."}},
	{sotfStageLabDone, []string{"Safalaan has Haemalchemy volume 2.", "", "I should return to the <col=800000>Icyene Graveyard</col>."}},
	{sotfStageLabBook, []string{"I found <col=800000>Haemalchemy volume 2</col> in the laboratory.", "", "I should give it to <col=800000>Safalaan</col>."}},
	{sotfStageBloodveldTk, []string{"Safalaan killed one mutated bloodveld with his powers and I killed", "another. He is still weak.", "", "I should search the laboratory for more haemalchemy research."}},
	{sotfStageBloodveld, []string{"A <col=800000>mutated bloodveld</col> attacked us in the laboratory.", "", "I must kill it."}},
	{sotfStageLabPlan, []string{"Vanescula believes the Meiyerditch laboratory holds the secret to", "upgrading the Ivandis flail.", "", "Safalaan is meeting me at the laboratory in sector six of Meiyerditch."}},
	{sotfStageConvinced, []string{"The Myreque have agreed to Vanescula's plan.", "", "I should speak to <col=800000>Vanescula</col> at the Icyene Graveyard."}},
	{sotfStagePuzzleDone, []string{"Safalaan is the half-icyene son of Queen Efaritay and King Ascertes", "Hallow, and Vanstrom Klause is his father.", "", "He has agreed to work with Vanescula. I should convince the Myreque."}},
	{sotfStageMuseumTalk, []string{"Vanescula wants to speak with Safalaan at the large mausoleum.", "", "I should open the <col=800000>Mausoleum door</col> and solve its lock."}},
	{sotfStageGraveyard, []string{"We have arrived at the <col=800000>Icyene Graveyard</col>.", "", "I should speak to <col=800000>Veliaf</col>."}},
	{sotfStageBoathouse, []string{"Everything is ready. I should board the boat at the Burgh de Rott", "boathouse and sail to the <col=800000>Icyene Graveyard</col>."}},
	{sotfStageEscortDone, []string{"I escorted Ivan through Mort Myre to <col=800000>Burgh de Rott</col>.", "", "I should meet him and Veliaf at the boathouse on the southern coast."}},
	{sotfStageEscort, []string{"I am escorting Ivan Strom through the swamp to Burgh de Rott.", "", "We must deal with the bog crossing, nail beasts and vampyre", "juvinates along the way."}},
	{sotfStageMeeting, []string{"Vanescula Drakan ambushed us at the Haunted Woods meeting.", "", "She wants the whole Myreque at the <col=800000>Icyene Graveyard</col>.", "I should escort <col=800000>Ivan</col> down to Burgh de Rott first."}},
	{sotfStagePaterdomus, []string{"Drezel told us Ivan is the last descendant of Ivandis Seergaze, and", "that he has gone to spy on a meeting in the Haunted Woods.", "", "I should meet Veliaf and Ivan south of Fenkenstrain's Castle."}},
	{sotfStageVeliafReport, []string{"Veliaf wants to check in with Drezel and Ivan at", "<col=800000>Paterdomus</col> before investigating the werewolves."}},
	{sotfStageLabDestroyed, []string{"Kroy is dead and his laboratory is destroyed.", "", "I should report back to <col=800000>Veliaf</col> in Slepe."}},
	{sotfStageKroyDead, []string{"Kroy is dead.", "", "I should destroy both of his <col=800000>lab tables</col>."}},
	{sotfStageKroyFight, []string{"Kroy is behind the Sleeper Plague.", "", "I must kill <col=800000>Kroy</col>."}},
	{sotfStageFollowing, []string{"Carl is out of Bloody Bracers and has gone to his supplier.", "", "I followed him into the dungeon beneath Slepe and overheard", "vampyres discussing the Sleeper Plague."}},
	{sotfStageHameln, []string{"Hameln says Hanchen fell ill after drinking Bloody Bracers at", "the <col=800000>Rat & Bat</col>.", "", "I should question <col=800000>Carl</col> the barkeep."}},
	{sotfStageStarted, []string{"Veliaf asked me to find the source of the Sleeper Plague while he", "investigates the vampyres at Crombwick Manor.", "", "The victims are in the <col=800000>church</col> in Slepe."}},
	{0, []string{"I can start this quest by talking to <col=800000>Veliaf Hurtz</col> outside", "the church in <col=800000>Slepe</col>.", "", "I need to have completed <col=800000>A Taste of Hope</col>."}},
}

func (q *sinsOfTheFather) buildJournal(p *game.Player, _ *Quest, stage int, _ *Row) []string {
	if stage >= sotfStageConvincing && stage < sotfStageConvinced {
		var convinced []string
		if q.hasBit(p, sotfBitVertida) {
			convinced = append(convinced, "Vertida")
		}
		if q.hasBit(p, sotfBitKael) {
			convinced = append(convinced, "Kael")
		}
		if q.hasBit(p, sotfBitRadigad) {
			convinced = append(convinced, "Radigad")
		}
		if q.hasBit(p, sotfBitPolmafi) {
			convinced = append(convinced, "Polmafi")
		}
		if q.hasBit(p, sotfBitIvan) {
			convinced = append(convinced, "Ivan")
		}
		agreed := "No one has agreed yet."
		if len(convinced) > 0 {
			agreed = "Agreed: " + strings.Join(convinced, ", ") + "."
		}
		return []string{
			"Safalaan wants to work with Vanescula to kill her brother.",
			"",
			"I must convince the Myreque. So far:",
			agreed,
			"Then I should speak to <col=800000>Veliaf</col>.",
		}
	}
	for _, entry := range sotfJournal {
		if stage >= entry.at {
			return append([]string(nil), entry.lines...)
		}
	}
	return nil
}

func (q *sinsOfTheFather) grantReward(p *game.Player, _ *Quest, _ CompleteOptions) {
	q.markSchema(p)
	p.SetAttribute(sotfAttrTome, 0)
	q.applyStageSpawns(p)
	q.syncVisuals(p)
}

// ---- prose conditions ----

func (q *sinsOfTheFather) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "7D8z_N":
		return p81Answer(!q.meetsRequirements(p))
	case "S4umqc":
		return p81Answer(q.meetsRequirements(p))
	case "SGj1He":
		return p81Answer(sotfCombatLevel(p) < 95)
	case "Y7Eh4F":
		return p81Answer(sotfHasVyreNoble(p))
	case "CIrOJv":
		return p81Answer(!sotfHasVyreNoble(p))
	case "kqP6AE":
		return p81Answer(sotfHasBlisterFlail(p))
	case "pl5f2L":
		if !sotfHasBlisterFlail(p) && sotfOwnsBlisterFlail(p) {
			p.SendMessage(sotfFlailLeft)
		}
		return p81Answer(!sotfOwnsBlisterFlail(p))
	case "svlKBi":
		return p81Answer(!sotfHeld(p, sotfItemCoins, 40000))
	case "z2xhAs":
		return p81Answer(sotfHeld(p, sotfItemCoins, 40000))
	}
	return nil
}

// ---- dialogue actions / choices / hook ----

func (q *sinsOfTheFather) returnToCastle(p *game.Player) {
	p81Move(p, sotfCastleArena)
	q.setBit(p, sotfBitVanstrom)
	q.applyStageSpawns(p)
}

func (q *sinsOfTheFather) beginCastleFight(p *game.Player) {
	if q.stage(p) < sotfStageCastle {
		q.advance(p, sotfStageCastle)
	}
	p81Move(p, sotfCastleArena)
	q.later(p, 1, func() {
		q.play(p, sotfVanstromID, "a-bloody-show-face-to-face-with-the-lord-of-vampyrium")
	})
}

func (q *sinsOfTheFather) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	switch event.StepID {
	case "bsrbMj": // begins following Carl
		p.SetAttribute(sotfAttrCarl, 0)
		p81Move(p, game.Location{X: 3754, Y: 3307, Z: 0})
		if q.stage(p) < sotfStageFollowing {
			q.advance(p, sotfStageFollowing)
		}
	case "5Nx48P": // Kroy attacks
		q.setBit(p, sotfBitTrail)
		if q.stage(p) < sotfStageKroyFight {
			q.advance(p, sotfStageKroyFight)
		} else {
			q.applyStageSpawns(p)
		}
	case "uRyt8i": // Ivan and Veliaf depart
		if q.stage(p) < sotfStageMeeting {
			q.advance(p, sotfStageMeeting)
		} else {
			q.applyStageSpawns(p)
		}
	case "_popnC": // escort Ivan
		if q.stage(p) < sotfStageEscort {
			q.advance(p, sotfStageEscort)
		} else {
			q.applyStageSpawns(p)
		}
		p81Move(p, sotfTrekStart)
	case "uD7Qcw": // Ivan departs to boathouse
		p81Move(p, sotfBurghLanding)
		if q.stage(p) < sotfStageEscortDone {
			q.advance(p, sotfStageEscortDone)
		} else {
			q.applyStageSpawns(p)
		}
	case "2Ond7l", "_TdnV6": // enter laboratory
		p81Move(p, sotfLabBloodveld)
	case "WV-HwC", "Gdz7wW": // bloodveld attacks
		if q.stage(p) < sotfStageBloodveld {
			q.advance(p, sotfStageBloodveld)
		} else {
			q.applyStageSpawns(p)
		}
	case "A5NXtS": // give book to Safalaan
		p81Delete(p, sotfItemHaemalchemy, 1)
	case "DW1fI1": // give Polmafi vyrewatch disguise
		if sotfHasVyrewatch(p) {
			sotfSwapOutfit(p, sotfVyrewatchIDs, sotfNobleUnscented)
		}
		if q.stage(p) < sotfStageDisguiseGiv {
			q.advance(p, sotfStageDisguiseGiv)
		}
	case "YuGfYA": // Polmafi hands back disguise
		if !sotfHasVyreNoble(p) {
			sotfSwapOutfit(p, sotfVyrewatchIDs, sotfNobleUnscented)
		}
		if q.stage(p) < sotfStageDisguiseMade {
			q.advance(p, sotfStageDisguiseMade)
		}
	case "OieoC2": // confront Damien
		if q.stage(p) < sotfStageDamienReady {
			q.advance(p, sotfStageDamienReady)
		}
		p81Move(p, game.Location{X: 3717, Y: 3358, Z: 1})
		q.later(p, 1, func() {
			q.play(p, sotfDamienID, "a-vyre-ry-noble-disguise-going-back-to-slepe-confronting-damien")
		})
	case "oKCkn5": // Damien attacks
		q.setBit(p, sotfBitDamien)
		if q.stage(p) < sotfStageDamienFight {
			q.advance(p, sotfStageDamienFight)
		} else {
			q.applyStageSpawns(p)
		}
	case "3dLkuB": // scent disguise
		sotfSwapOutfit(p, sotfNobleUnscented, sotfNobleScented)
		if q.stage(p) < sotfStageDamienDone {
			q.advance(p, sotfStageDamienDone)
		}
	case "sM_w-r": // seven logs to Vertida
		p81Delete(p, sotfItemLogs, 7)
		if q.stage(p) < sotfStageVertidaLogs {
			q.advance(p, sotfStageVertidaLogs)
		}
	case "JaZXc6": // return to graveyard
		if q.stage(p) < sotfStageReady {
			q.advance(p, sotfStageReady)
		}
	case "HgxSdS": // go to Castle Drakan
		q.beginCastleFight(p)
	case "2PLAE9": // Vanstrom attacks
		q.setBit(p, sotfBitVanstrom)
		q.applyStageSpawns(p)
	case "32fCzz": // return to castle
		q.returnToCastle(p)
	case "VkGiX9": // Veliaf gives blisterwood flail (40k)
		if sotfHasBlisterFlail(p) {
			event.End = true
			return
		}
		if p81FreeSlots(p) < 1 && p.Inventory().GetAmount(sotfItemCoins) > 40000 {
			p.SendMessage("You don't have enough inventory space.")
			event.End = true
			return
		}
		p81Delete(p, sotfItemCoins, 40000)
		sotfGive(p, sotfItemBlisterFlail, 1)
		q.flailBought[p] = true
		if q.stage(p) < sotfStageCastle {
			p.SendMessage("Veliaf gives you a Blisterwood Flail.")
			event.End = true
		}
	case "I_cLuQ": // Safalaan powers kill Vanstrom
		q.cleanupVanstrom(p)
		q.despawnKey(p, "vanstrom_fight")
		q.spawnKey(p, "scene-vanstrom", sotfVanstromScene, game.Location{X: 3569, Y: 3358, Z: 0})
		safalaan := q.spawnKey(p, "scene-safalaan", sotfSafalaanScene, game.Location{X: 3574, Y: 3358, Z: 0})
		if safalaan != nil {
			q.later(p, 1, func() {
				p81MoveNPC(safalaan, game.Location{X: 3570, Y: 3358, Z: 0})
			})
		}
		if q.stage(p) < sotfStageVanstromDead {
			q.advance(p, sotfStageVanstromDead)
		}
	case "y7Pa27": // Ivan teleports everyone out
		event.Handled = true
		event.End = true
		q.cleanupVanstrom(p)
		q.despawnKey(p, "vanstrom_fight")
		q.despawnKey(p, "scene-vanstrom")
		q.despawnKey(p, "scene-safalaan")
		q.later(p, 2, func() {
			p81Move(p, sotfBurghHideout)
			q.play(p, sotfIvanID, "shattered-after-escaping-from-castle-drakan")
		})
	case "epguG1": // quest complete
		event.Handled = true
		event.End = true
		if !q.quest.IsComplete(p) {
			q.quest.Complete(p, CompleteOptions{})
		}
	case "UPl9kU": // recover lost tome
		if !sotfHeld(p, sotfItemTome, 1) && !q.quest.ExperienceWithheld(p) {
			sotfGive(p, sotfItemTome, 1)
		}
	case "ZoWCuH", "R8U1L0": // medallion reclaim
		if !sotfIvanIDs[event.NPCID] || !q.quest.IsComplete(p) {
			return
		}
		if sotfHeld(p, sotfItemMedallion, 1) {
			p.SendMessage("You already have a Drakan's medallion.")
			return
		}
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You need an empty inventory slot to reclaim a Drakan's medallion.")
			return
		}
		sotfGive(p, sotfItemMedallion, 1)
	}
}

func (q *sinsOfTheFather) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, option := event.Player, event.NPCID, event.Option
	if option == "I'm ready." && sotfVanesculaIDs[npcID] && q.stage(p) >= sotfStageReady {
		event.End = true
		if sotfHasBlisterFlail(p) {
			q.beginCastleFight(p)
		} else {
			p.SendMessage(sotfFlailLeft)
		}
		return
	}
	if sotfVeliafIDs[npcID] && q.flailBought[p] && option == "Let's go." {
		delete(q.flailBought, p)
		event.End = true
		q.returnToCastle(p)
		return
	}
	if option == "Where do you get your Bloody Bracers from?" && sotfCarlIDs[npcID] {
		q.setBit(p, sotfBitCarlAsk)
	}
	if option == "Yes." && sotfVeliafIDs[npcID] && q.stage(p) == sotfStageUnstarted &&
		sotfNear(p, sotfVeliafSlepe, 12) && q.meetsRequirements(p) {
		q.advance(p, sotfStageStarted)
	}
}

func (q *sinsOfTheFather) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != sotfStartHook || !sotfVeliafIDs[event.NPCID] {
		return
	}
	p := event.Player
	if q.stage(p) != sotfStageUnstarted {
		return
	}
	if !q.meetsRequirements(p) {
		q.requirementsMessage(p)
		return
	}
	q.advance(p, sotfStageStarted)
}

func (q *sinsOfTheFather) advance(p *game.Player, stage int) {
	q.markSchema(p)
	if q.stage(p) >= stage {
		return
	}
	q.quest.SetStage(p, stage)
	q.applyStageSpawns(p)
	q.syncVisuals(p)
	q.syncQuestObjects(p)
}

func (q *sinsOfTheFather) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil || event.Key != sotfKey {
		return
	}
	p := event.Player
	q.markSchema(p)
	if event.Stage == 0 {
		p.SetAttribute(sotfAttrBits, 0)
		p.SetAttribute(sotfAttrBridge, 0)
		p.SetAttribute(sotfAttrVine, false)
		p.SetAttribute(sotfAttrCarl, 0)
		q.cleanupVanstrom(p)
		q.firesStop(p)
	}
	q.applyStageSpawns(p)
	q.syncVisuals(p)
	q.syncQuestObjects(p)
}

// ---- talks ----

func (q *sinsOfTheFather) talkVariant(event *plugins.NpcInteractionEvent, variant string) bool {
	if variant == "" {
		return false
	}
	q.playNPC(event.Player, event.NpcID, variant, event.NPC)
	event.Handled = true
	return true
}

func (q *sinsOfTheFather) talkSay(event *plugins.NpcInteractionEvent, text string) bool {
	sotfSay(event.Player, event.NpcID, text)
	event.Handled = true
	return true
}

func (q *sinsOfTheFather) talkVeliaf(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if !sotfVeliafIDs[event.NpcID] {
		return false
	}
	switch {
	case stage == sotfStageUnstarted:
		if !sotfNear(p, sotfVeliafSlepe, 12) {
			return false
		}
		return q.talkVariant(event, "slepe-s-sleeper-plague-talking-to-veliaf")
	case stage >= sotfStageComplete:
		return false
	case stage < sotfStageHameln:
		return q.talkVariant(event, "slepe-s-sleeper-plague-talking-to-veliaf-talking-to-veliaf-again")
	case stage < sotfStageFollowing:
		return q.talkVariant(event, "slepe-s-sleeper-plague-talking-to-hameln-report-back-to-veliaf")
	case stage < sotfStageLabDestroyed:
		return q.talkSay(event, "You should follow Carl and see where he goes.")
	case stage < sotfStageVeliafReport:
		q.talkVariant(event, "an-unwelcome-surprise-reporting-back-to-veliaf")
		q.advance(p, sotfStageVeliafReport)
		return true
	case stage < sotfStagePaterdomus:
		q.talkVariant(event, "an-unwelcome-surprise-checking-in-at-paterdomus")
		q.advance(p, sotfStagePaterdomus)
		return true
	case stage < sotfStageMeeting:
		return q.talkVariant(event, "an-unwelcome-surprise-checking-in-at-paterdomus-talking-to-veliaf-again")
	case stage < sotfStageEscort:
		return q.talkVariant(event, "an-unwelcome-surprise-meeting-at-the-haunted-woods")
	case stage < sotfStageEscortDone:
		return false
	case stage < sotfStageBoathouse:
		q.talkVariant(event, "an-unwelcome-surprise-talking-to-veliaf-at-burgh-de-rott")
		q.advance(p, sotfStageBoathouse)
		return true
	case stage < sotfStageGraveyard:
		return q.talkVariant(event, "an-unwelcome-surprise-talking-to-veliaf-at-burgh-de-rott-talking-to-veliaf-again")
	case stage < sotfStageMuseumTalk:
		q.talkVariant(event, "a-nice-and-simple-plan-meeting-at-the-icyene-graveyard")
		q.advance(p, sotfStageMuseumTalk)
		return true
	case stage < sotfStagePuzzleDone:
		return q.talkVariant(event, "a-nice-and-simple-plan-the-secret-of-safalaan-hallow-part-1-speaking-to-the-myreque-before-unlocking-the-door-talking-to-veliaf")
	case stage < sotfStageConvinced:
		if q.allConvinced(p) {
			q.talkVariant(event, "a-nice-and-simple-plan-convincing-the-myreque-talking-to-veliaf-talking-to-veliaf-again-after-convincing-everyone-else")
			q.advance(p, sotfStageConvinced)
			return true
		}
		if q.hasBit(p, sotfBitVeliafAsk) {
			return q.talkVariant(event, "a-nice-and-simple-plan-convincing-the-myreque-talking-to-veliaf-talking-to-veliaf-again-before-convincing-everyone-else")
		}
		q.setBit(p, sotfBitVeliafAsk)
		return q.talkVariant(event, "a-nice-and-simple-plan-convincing-the-myreque-talking-to-veliaf")
	case stage < sotfStageLabPlan:
		return q.talkVariant(event, "a-nice-and-simple-plan-weapons-upgrade-talking-to-veliaf")
	case stage < sotfStageDisguiseBrf:
		return q.talkVariant(event, "a-vyre-ry-noble-disguise-talking-to-veliaf-safalaan-or-vanescula-talking-to-veliaf-again")
	case stage < sotfStageDisguiseRdy:
		return false
	case stage < sotfStageDamienDone:
		return q.talkVariant(event, "a-vyre-ry-noble-disguise-going-back-to-slepe-talking-to-veliaf")
	case stage < sotfStageDarkmeyerPln:
		q.talkVariant(event, "a-vyre-ry-noble-disguise-going-back-to-slepe-talking-to-veliaf-2")
		q.advance(p, sotfStageDarkmeyerPln)
		return true
	case stage < sotfStageLogsGiven:
		return q.talkSay(event, "Darkmeyer awaits, friend. Be careful in there.")
	case stage < sotfStageFlail:
		return q.talkVariant(event, "the-final-preparations-calm-before-the-storm-talking-to-veliaf-without-a-blisterwood-flail")
	case q.flailLost(p, stage):
		return q.talkVariant(event, sotfFlailSaleVar)
	case stage < sotfStageSafalaanWalk:
		q.talkVariant(event, "the-final-preparations-calm-before-the-storm-talking-to-veliaf-with-a-blisterwood-flail")
		q.advance(p, sotfStageSafalaanWalk)
		return true
	case stage < sotfStageCastle:
		return q.talkVariant(event, "the-final-preparations-calm-before-the-storm-talking-to-veliaf-with-a-blisterwood-flail-talking-to-veliaf-again")
	case stage < sotfStageVanstromDead:
		return q.talkVariant(event, sotfFlailSaleVar)
	}
	return false
}

func (q *sinsOfTheFather) talkHameln(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if !sotfHamelnIDs[event.NpcID] || stage < sotfStageStarted || stage >= sotfStageFollowing {
		return false
	}
	if stage < sotfStageHameln {
		q.talkVariant(event, "slepe-s-sleeper-plague-talking-to-hameln")
		q.advance(p, sotfStageHameln)
		return true
	}
	return q.talkVariant(event, "slepe-s-sleeper-plague-talking-to-hameln-talking-to-hameln-again")
}

func (q *sinsOfTheFather) talkCarl(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if !sotfCarlIDs[event.NpcID] || stage < sotfStageHameln || stage >= sotfStageLabDestroyed {
		return false
	}
	if q.hasBit(p, sotfBitCarlAsk) {
		return q.talkVariant(event, "plague-s-end-talking-to-carl-talking-to-carl-again")
	}
	return q.talkVariant(event, "plague-s-end-talking-to-carl")
}

func (q *sinsOfTheFather) talkDrezel(event *plugins.NpcInteractionEvent) bool {
	stage := q.stage(event.Player)
	if !sotfDrezelIDs[event.NpcID] || stage < sotfStageVeliafReport || stage >= sotfStageEscort {
		return false
	}
	if stage < sotfStageMeeting {
		return q.talkVariant(event, "an-unwelcome-surprise-checking-in-at-paterdomus-talking-to-drezel-again")
	}
	return q.talkVariant(event, "an-unwelcome-surprise-talking-to-drezel-after-attending-the-meeting")
}

func (q *sinsOfTheFather) talkSafalaan(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if !sotfSafalaanIDs[event.NpcID] || stage < sotfStageGraveyard || stage >= sotfStageVanstromDead {
		return false
	}
	switch {
	case stage < sotfStageMuseumTalk:
		return q.talkSay(event, "Talk to Veliaf first.")
	case stage < sotfStagePuzzleDone:
		return q.talkVariant(event, "a-nice-and-simple-plan-the-secret-of-safalaan-hallow-part-1-speaking-to-the-myreque-before-unlocking-the-door-talking-to-safalaan")
	case stage < sotfStageConvinced:
		return q.talkSay(event, "Please, speak to the others. I need some time alone.")
	case stage < sotfStageLabPlan:
		return q.talkVariant(event, "a-nice-and-simple-plan-weapons-upgrade-talking-to-safalaan")
	case stage < sotfStageBloodveld:
		return q.talkVariant(event, "a-nice-and-simple-plan-the-meiyerditch-laboratories")
	case stage < sotfStageBloodveldTk:
		q.talkVariant(event, "a-nice-and-simple-plan-after-defeating-the-mutated-bloodveld")
		q.advance(p, sotfStageBloodveldTk)
		return true
	case stage < sotfStageLabBook:
		return q.talkVariant(event, "a-nice-and-simple-plan-after-defeating-the-mutated-bloodveld-talking-to-safalaan-again")
	case stage < sotfStageLabDone && sotfHeld(p, sotfItemHaemalchemy, 1):
		q.talkVariant(event, "a-nice-and-simple-plan-talking-to-safalaan-after-getting-the-book")
		q.advance(p, sotfStageLabDone)
		return true
	case stage < sotfStageLabDone:
		return q.talkSay(event, "You need to try and find some more haemalchemy research. There must be something of note around here.")
	case stage < sotfStageSafalaanWalk:
		return q.talkVariant(event, "a-vyre-ry-noble-disguise-talking-to-veliaf-safalaan-or-vanescula-talking-to-safalaan-again")
	case stage < sotfStageCastle:
		return q.talkVariant(event, "the-final-preparations-calm-before-the-storm-talking-to-safalaan")
	}
	return false
}

func (q *sinsOfTheFather) talkVanescula(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if !sotfVanesculaIDs[event.NpcID] || stage < sotfStageGraveyard || stage >= sotfStageCastle {
		return false
	}
	switch {
	case stage < sotfStageMuseumTalk:
		return q.talkSay(event, "Talk to Veliaf first.")
	case stage < sotfStagePuzzleDone:
		if !q.hasBit(p, sotfBitPuzzleSeen) {
			q.setBit(p, sotfBitPuzzleSeen)
			q.talkVariant(event, "a-nice-and-simple-plan-the-secret-of-safalaan-hallow-part-1")
			q.advance(p, sotfStagePuzzleReady)
			return true
		}
		return q.talkVariant(event, "a-nice-and-simple-plan-the-secret-of-safalaan-hallow-part-1-speaking-to-the-myreque-before-unlocking-the-door-talking-to-vanescula")
	case stage < sotfStageConvinced:
		return q.talkVariant(event, "a-nice-and-simple-plan-convincing-the-myreque-talking-to-vanescula")
	case stage < sotfStageLabPlan:
		q.talkVariant(event, "a-nice-and-simple-plan-weapons-upgrade")
		q.advance(p, sotfStageLabPlan)
		return true
	case stage < sotfStageLabDone:
		return q.talkVariant(event, "a-nice-and-simple-plan-weapons-upgrade-talking-to-vanescula")
	case stage < sotfStageDisguiseBrf:
		q.talkVariant(event, "a-vyre-ry-noble-disguise-talking-to-veliaf-safalaan-or-vanescula")
		q.advance(p, sotfStageDisguiseBrf)
		return true
	case stage < sotfStageDisguiseRdy:
		if sotfHasVyreNoble(p) {
			q.talkVariant(event, "a-vyre-ry-noble-disguise-kill-two-birds-with-one-stone-talking-to-vanescula-after-getting-a-vyre-noble-disguise")
			q.advance(p, sotfStageDisguiseRdy)
			return true
		}
		return q.talkVariant(event, "a-vyre-ry-noble-disguise-kill-two-birds-with-one-stone-talking-to-vanescula-before-getting-a-vyre-noble-disguise")
	case stage < sotfStageDamienDone:
		return q.talkVariant(event, "a-vyre-ry-noble-disguise-kill-two-birds-with-one-stone-talking-to-vanescula-again")
	case stage < sotfStageDarkmeyer:
		q.talkVariant(event, "the-branches-of-darkmeyer-talking-to-vanescula-with-the-scented-disguise")
		q.advance(p, sotfStageDarkmeyer)
		return true
	case stage < sotfStageLogs:
		return q.talkVariant(event, "the-branches-of-darkmeyer-talking-to-vanescula-with-the-scented-disguise-talking-to-vanescula-again")
	case stage < sotfStageVertidaLogs:
		if sotfLogCount(p) >= 8 {
			q.talkVariant(event, "the-final-preparations-talking-to-vanescula-with-eight-blisterwood-logs")
			q.advance(p, sotfStageLogsGiven)
			return true
		}
		return q.talkVariant(event, "the-final-preparations-talking-to-vanescula-without-eight-blisterwood-logs")
	case stage < sotfStageFlail:
		return q.talkVariant(event, "the-final-preparations-talking-to-vanescula-with-eight-blisterwood-logs-talking-to-vanescula-again")
	case stage < sotfStageReady:
		return q.talkVariant(event, "the-final-preparations-calm-before-the-storm-talking-to-veliaf-with-a-blisterwood-flail-talking-to-vanescula-again")
	case stage < sotfStageCastle:
		return q.talkVariant(event, "the-final-preparations-calm-before-the-storm-talking-to-vanescula-after-safalaan-returns")
	}
	return false
}

func (q *sinsOfTheFather) talkVertida(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if !sotfVertidaIDs[event.NpcID] || q.tasteFlailReclaimDue(p, event.NPC) {
		return false
	}
	if stage < sotfStageGraveyard || stage >= sotfStageVanstromDead {
		return false
	}
	switch {
	case stage < sotfStageConvincing:
		return q.talkVariant(event, "a-nice-and-simple-plan-speaking-to-the-myreque-talking-to-vertida")
	case stage < sotfStageConvinced:
		if q.hasBit(p, sotfBitVertida) {
			return q.talkVariant(event, "a-nice-and-simple-plan-convincing-the-myreque-talking-to-vertida-talking-to-vertida-again")
		}
		q.setConvinced(p, sotfBitVertida)
		return q.talkVariant(event, "a-nice-and-simple-plan-convincing-the-myreque-talking-to-vertida")
	case stage < sotfStageLogsGiven:
		return q.talkVariant(event, "the-final-preparations-talking-to-vertida-without-eight-blisterwood-logs")
	case stage < sotfStageVertidaLogs:
		if sotfLogCount(p) >= 8 {
			return q.talkVariant(event, "the-final-preparations-talking-to-vertida-with-eight-blisterwood-logs")
		}
		return q.talkVariant(event, "the-final-preparations-talking-to-vertida-without-eight-blisterwood-logs")
	case stage < sotfStageFlail:
		return q.talkVariant(event, "the-final-preparations-talking-to-vertida-with-eight-blisterwood-logs-talking-to-vertida-again")
	case stage < sotfStageSafalaanWalk:
		q.talkVariant(event, "the-final-preparations-talking-to-vertida-with-eight-blisterwood-logs-talking-to-vertida-with-a-blisterwood-flail")
		q.advance(p, sotfStageSafalaanWalk)
		return true
	}
	return q.talkSay(event, "Myreque prevail, friend.")
}

func (q *sinsOfTheFather) talkKael(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if !sotfKaelIDs[event.NpcID] || stage < sotfStageGraveyard || stage >= sotfStageCastle {
		return false
	}
	switch {
	case stage < sotfStageConvincing:
		return q.talkVariant(event, "a-nice-and-simple-plan-speaking-to-the-myreque-talking-to-kael")
	case stage < sotfStageConvinced:
		if q.hasBit(p, sotfBitKael) {
			return q.talkVariant(event, "a-nice-and-simple-plan-convincing-the-myreque-talking-to-kael-talking-to-kael-again-after-convincing-him")
		}
		q.setConvinced(p, sotfBitKael)
		return q.talkVariant(event, "a-nice-and-simple-plan-convincing-the-myreque-talking-to-kael")
	case stage < sotfStageLogsGiven:
		return q.talkVariant(event, "a-nice-and-simple-plan-weapons-upgrade-talking-to-kael")
	}
	return q.talkSay(event, "Good to see you, friend.")
}

func (q *sinsOfTheFather) talkRadigad(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if !sotfRadigadIDs[event.NpcID] || stage < sotfStageGraveyard || stage >= sotfStageCastle {
		return false
	}
	switch {
	case stage < sotfStageConvincing:
		return q.talkVariant(event, "a-nice-and-simple-plan-speaking-to-the-myreque-talking-to-radigad")
	case stage < sotfStageConvinced:
		if q.hasBit(p, sotfBitRadigad) {
			return q.talkVariant(event, "a-nice-and-simple-plan-convincing-the-myreque-talking-to-radigad-talking-to-radigad-again-after-convincing-him")
		}
		q.setConvinced(p, sotfBitRadigad)
		return q.talkVariant(event, "a-nice-and-simple-plan-convincing-the-myreque-talking-to-radigad")
	case stage < sotfStageLogsGiven:
		return q.talkVariant(event, "a-nice-and-simple-plan-weapons-upgrade-talking-to-radigad")
	}
	return q.talkSay(event, "Well met, friend.")
}

func (q *sinsOfTheFather) talkPolmafi(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if !sotfPolmafiIDs[event.NpcID] || stage < sotfStageGraveyard || stage >= sotfStageVanstromDead {
		return false
	}
	switch {
	case stage < sotfStageConvincing:
		return q.talkVariant(event, "a-nice-and-simple-plan-speaking-to-the-myreque-talking-to-polmafi")
	case stage < sotfStageConvinced:
		switch {
		case q.hasBit(p, sotfBitPolmafi):
			return q.talkVariant(event, "a-nice-and-simple-plan-convincing-the-myreque-talking-to-polmafi-talking-to-polmafi-again-after-convincing-him")
		case q.hasBit(p, sotfBitRadigad):
			q.setConvinced(p, sotfBitPolmafi)
			return q.talkVariant(event, "a-nice-and-simple-plan-convincing-the-myreque-talking-to-polmafi-talking-to-polmafi-again-after-talking-to-radigad")
		case q.hasBit(p, sotfBitVertida) || q.hasBit(p, sotfBitKael) || q.hasBit(p, sotfBitIvan):
			return q.talkVariant(event, "a-nice-and-simple-plan-convincing-the-myreque-talking-to-polmafi-talking-to-polmafi-again-before-talking-to-radigad")
		default:
			return q.talkVariant(event, "a-nice-and-simple-plan-convincing-the-myreque-talking-to-polmafi")
		}
	case stage < sotfStageDisguiseBrf:
		return q.talkVariant(event, "a-nice-and-simple-plan-weapons-upgrade-talking-to-polmafi")
	case stage < sotfStageDisguiseRdy:
		if sotfHasVyrewatch(p) || sotfHasVyreNoble(p) {
			return q.talkVariant(event, "a-vyre-ry-noble-disguise-meiyerditch-hideout-talking-to-polmafi-if-the-player-already-have-a-vyrewatch-outfit")
		}
		return q.talkVariant(event, "a-vyre-ry-noble-disguise-meiyerditch-hideout-talking-to-polmafi-if-the-player-does-not-already-have-a-vyrewatch-outfit")
	case stage < sotfStageLogsGiven:
		return q.talkVariant(event, "a-vyre-ry-noble-disguise-meiyerditch-hideout-talking-to-polmafi-if-the-player-does-not-already-have-a-vyrewatch-outfit-talking-to-polmafi-again-without-getting-a-vyrewatch-outfit")
	}
	return q.talkSay(event, "Be careful out there, friend.")
}

func (q *sinsOfTheFather) talkIvan(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if !sotfIvanIDs[event.NpcID] {
		return false
	}
	if q.quest.IsComplete(p) {
		if !sotfHeld(p, sotfItemTome, 1) && event.NpcID != sotfIvanEscortID {
			return q.talkVariant(event, "shattered-after-escaping-from-castle-drakan-recovering-a-lost-tome-of-experience-from-ivan")
		}
		return false
	}
	if stage >= sotfStageVanstromDead {
		return q.talkVariant(event, "shattered-after-escaping-from-castle-drakan")
	}
	if stage < sotfStagePaterdomus {
		return false
	}
	switch {
	case stage < sotfStageMeeting:
		return q.talkVariant(event, "an-unwelcome-surprise-meeting-at-the-haunted-woods")
	case stage < sotfStageEscort:
		return q.talkVariant(event, "an-unwelcome-surprise-escorting-ivan-again")
	case stage < sotfStageEscortDone:
		if q.field(p, sotfNailShift, 2) >= 2 && q.field(p, sotfJuviShift, 2) >= 2 {
			return q.talkVariant(event, "an-unwelcome-surprise-escorting-ivan-again-finishing-temple-trekking")
		}
		return q.talkVariant(event, "an-unwelcome-surprise-escorting-ivan-again-talking-to-ivan-during-temple-trekking")
	case stage < sotfStageGraveyard:
		return q.talkVariant(event, "an-unwelcome-surprise-talking-to-veliaf-at-burgh-de-rott-talking-to-ivan-again")
	case stage < sotfStageConvincing:
		return q.talkVariant(event, "a-nice-and-simple-plan-speaking-to-the-myreque-talking-to-ivan")
	case stage < sotfStageConvinced:
		if q.hasBit(p, sotfBitIvan) {
			return q.talkVariant(event, "a-nice-and-simple-plan-convincing-the-myreque-talking-to-ivan-talking-to-ivan-again-after-convincing-him")
		}
		q.setConvinced(p, sotfBitIvan)
		return q.talkVariant(event, "a-nice-and-simple-plan-convincing-the-myreque-talking-to-ivan")
	case stage < sotfStageSafalaanWalk:
		if event.NpcID == sotfIvanEscortID {
			return false
		}
		return q.talkVariant(event, "the-final-preparations-calm-before-the-storm-talking-to-ivan")
	}
	return false
}

func (q *sinsOfTheFather) talkMaria(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if !sotfMariaIDs[event.NpcID] || stage < sotfStageMordan || stage >= sotfStageArboretum {
		return false
	}
	if stage < sotfStageSlavesDone {
		q.talkVariant(event, "the-branches-of-darkmeyer-infiltrating-darkmeyer-lord-jovkai-s-prison-talking-to-maria-gadderanks")
		q.advance(p, sotfStageSlavesDone)
		return true
	}
	return q.talkVariant(event, "the-branches-of-darkmeyer-infiltrating-darkmeyer-lord-jovkai-s-prison-talking-to-maria-afterwards")
}

func (q *sinsOfTheFather) talkMordan(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if !sotfMordanIDs[event.NpcID] || stage < sotfStageDarkmeyer || stage >= sotfStageArboretum {
		return false
	}
	switch {
	case stage < sotfStagePrison:
		q.talkVariant(event, "the-branches-of-darkmeyer-infiltrating-darkmeyer-talking-to-mordan")
		q.advance(p, sotfStagePrison)
		return true
	case stage < sotfStageSlavesDone:
		return q.talkVariant(event, "the-branches-of-darkmeyer-infiltrating-darkmeyer-talking-to-mordan-talking-to-mordan-again-before-finding-desmodus-slaves")
	default:
		return q.talkVariant(event, "the-branches-of-darkmeyer-infiltrating-darkmeyer-talking-to-mordan-talking-to-mordan-again-after-finding-desmodus-slaves")
	}
}

func (q *sinsOfTheFather) talkDesmodus(event *plugins.NpcInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if !sotfDesmodusIDs[event.NpcID] || stage < sotfStageDarkmeyer || stage >= sotfStageLogs {
		return false
	}
	switch {
	case stage < sotfStageMordan:
		q.talkVariant(event, "the-branches-of-darkmeyer-infiltrating-darkmeyer-talking-to-desmodus-lasiurus-before-attempting-to-enter-the-arboretum")
		q.advance(p, sotfStageMordan)
		return true
	case stage < sotfStagePrison:
		return q.talkVariant(event, "the-branches-of-darkmeyer-infiltrating-darkmeyer-attempting-to-enter-the-arboretum-talking-to-desmodus-again-before-finding-mordan")
	case stage < sotfStageSlavesDone:
		return q.talkVariant(event, "the-branches-of-darkmeyer-infiltrating-darkmeyer-attempting-to-enter-the-arboretum-talking-to-desmodus-after-finding-mordan-but-before-getting-the-slaves-back")
	case stage < sotfStageArboretum:
		q.talkVariant(event, "the-branches-of-darkmeyer-infiltrating-darkmeyer-talking-to-desmodus-after-retrieving-the-slaves")
		q.advance(p, sotfStageArboretum)
		return true
	default:
		return q.talkVariant(event, "the-branches-of-darkmeyer-infiltrating-darkmeyer-talking-to-desmodus-after-retrieving-the-slaves-talking-to-desmodus-again")
	}
}

// ---- generic variant selector ----

func (q *sinsOfTheFather) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.NpcID == 0 {
		return nil
	}
	p, npcID, stage := ctx.Player, ctx.NpcID, q.stage(ctx.Player)
	answer := func(variant string) *plugins.NpcDialogueVariantChoice {
		if variant == "" {
			return nil
		}
		return p81Variant(sotfPage, variant)
	}
	if stage == sotfStageUnstarted {
		if sotfVeliafIDs[npcID] && q.meetsRequirements(p) && sotfNear(p, sotfVeliafSlepe, 12) {
			return answer("slepe-s-sleeper-plague-talking-to-veliaf")
		}
		return nil
	}
	if q.quest.IsComplete(p) {
		bloodMoonOwned := q.questStarted(p, "the_blood_moon_rises") ||
			q.questComplete(p, "the_blood_moon_rises")
		if npcID == sotfIvanID && !bloodMoonOwned {
			return answer("standard-dialogue-after-completing-sins-of-the-father")
		}
		return nil
	}
	switch {
	case sotfVeliafIDs[npcID]:
		switch {
		case stage < sotfStageHameln:
			return answer("slepe-s-sleeper-plague-talking-to-veliaf-talking-to-veliaf-again")
		case stage < sotfStageFollowing:
			return answer("slepe-s-sleeper-plague-talking-to-hameln-report-back-to-veliaf")
		case stage < sotfStageLabDestroyed:
			return nil
		case stage < sotfStageVeliafReport:
			return answer("an-unwelcome-surprise-reporting-back-to-veliaf")
		case stage < sotfStagePaterdomus:
			return answer("an-unwelcome-surprise-checking-in-at-paterdomus")
		case stage < sotfStageMeeting:
			return answer("an-unwelcome-surprise-checking-in-at-paterdomus-talking-to-veliaf-again")
		case stage < sotfStageEscort:
			return answer("an-unwelcome-surprise-meeting-at-the-haunted-woods")
		case stage < sotfStageBoathouse:
			return answer("an-unwelcome-surprise-talking-to-veliaf-at-burgh-de-rott")
		case stage < sotfStageGraveyard:
			return answer("an-unwelcome-surprise-talking-to-veliaf-at-burgh-de-rott-talking-to-veliaf-again")
		case stage < sotfStageMuseumTalk:
			return answer("a-nice-and-simple-plan-meeting-at-the-icyene-graveyard")
		case stage < sotfStagePuzzleDone:
			return answer("a-nice-and-simple-plan-the-secret-of-safalaan-hallow-part-1-speaking-to-the-myreque-before-unlocking-the-door-talking-to-veliaf")
		case stage < sotfStageConvinced:
			if q.allConvinced(p) {
				return answer("a-nice-and-simple-plan-convincing-the-myreque-talking-to-veliaf-talking-to-veliaf-again-after-convincing-everyone-else")
			}
			if q.hasBit(p, sotfBitVeliafAsk) {
				return answer("a-nice-and-simple-plan-convincing-the-myreque-talking-to-veliaf-talking-to-veliaf-again-before-convincing-everyone-else")
			}
			return answer("a-nice-and-simple-plan-convincing-the-myreque-talking-to-veliaf")
		case stage < sotfStageLabPlan:
			return answer("a-nice-and-simple-plan-weapons-upgrade-talking-to-veliaf")
		case stage < sotfStageDisguiseRdy:
			return answer("a-vyre-ry-noble-disguise-talking-to-veliaf-safalaan-or-vanescula-talking-to-veliaf-again")
		case stage < sotfStageDamienDone:
			return answer("a-vyre-ry-noble-disguise-going-back-to-slepe-talking-to-veliaf")
		case stage < sotfStageDarkmeyerPln:
			return answer("a-vyre-ry-noble-disguise-going-back-to-slepe-talking-to-veliaf-2")
		case stage < sotfStageFlail:
			return answer("the-final-preparations-calm-before-the-storm-talking-to-veliaf-without-a-blisterwood-flail")
		case q.flailLost(p, stage):
			return answer(sotfFlailSaleVar)
		case stage < sotfStageSafalaanWalk:
			return answer("the-final-preparations-calm-before-the-storm-talking-to-veliaf-with-a-blisterwood-flail")
		case stage < sotfStageCastle:
			return answer("the-final-preparations-calm-before-the-storm-talking-to-veliaf-with-a-blisterwood-flail-talking-to-veliaf-again")
		case stage < sotfStageVanstromDead:
			return answer(sotfFlailSaleVar)
		}
	case sotfSafalaanIDs[npcID]:
		switch {
		case stage < sotfStageGraveyard:
			return nil
		case stage < sotfStageConvinced:
			return answer("a-nice-and-simple-plan-the-secret-of-safalaan-hallow-part-1-speaking-to-the-myreque-before-unlocking-the-door-talking-to-safalaan")
		case stage < sotfStageBloodveld:
			return answer("a-nice-and-simple-plan-the-meiyerditch-laboratories")
		case stage < sotfStageBloodveldTk:
			return answer("a-nice-and-simple-plan-after-defeating-the-mutated-bloodveld")
		case stage < sotfStageLabBook:
			return answer("a-nice-and-simple-plan-after-defeating-the-mutated-bloodveld-talking-to-safalaan-again")
		case stage < sotfStageLabDone:
			return answer("a-nice-and-simple-plan-talking-to-safalaan-after-getting-the-book")
		case stage < sotfStageSafalaanWalk:
			return answer("a-vyre-ry-noble-disguise-talking-to-veliaf-safalaan-or-vanescula-talking-to-safalaan-again")
		case stage < sotfStageCastle:
			return answer("the-final-preparations-calm-before-the-storm-talking-to-safalaan")
		}
	case sotfHamelnIDs[npcID]:
		if stage < sotfStageStarted || stage >= sotfStageFollowing {
			return nil
		}
		if stage < sotfStageHameln {
			return answer("slepe-s-sleeper-plague-talking-to-hameln")
		}
		return answer("slepe-s-sleeper-plague-talking-to-hameln-talking-to-hameln-again")
	case sotfCarlIDs[npcID]:
		if stage < sotfStageHameln || stage >= sotfStageLabDestroyed {
			return nil
		}
		if q.hasBit(p, sotfBitCarlAsk) {
			return answer("plague-s-end-talking-to-carl-talking-to-carl-again")
		}
		return answer("plague-s-end-talking-to-carl")
	case sotfDrezelIDs[npcID]:
		if stage < sotfStageVeliafReport || stage >= sotfStageEscort {
			return nil
		}
		if stage < sotfStageMeeting {
			return answer("an-unwelcome-surprise-checking-in-at-paterdomus-talking-to-drezel-again")
		}
		return answer("an-unwelcome-surprise-talking-to-drezel-after-attending-the-meeting")
	case sotfIvanIDs[npcID]:
		switch {
		case stage < sotfStagePaterdomus:
			return nil
		case stage < sotfStageMeeting:
			return answer("an-unwelcome-surprise-meeting-at-the-haunted-woods")
		case stage < sotfStageEscort:
			return answer("an-unwelcome-surprise-escorting-ivan-again")
		case stage < sotfStageEscortDone:
			return answer("an-unwelcome-surprise-escorting-ivan-again-talking-to-ivan-during-temple-trekking")
		case stage < sotfStageGraveyard:
			return answer("an-unwelcome-surprise-talking-to-veliaf-at-burgh-de-rott-talking-to-ivan-again")
		case stage < sotfStageConvincing:
			return answer("a-nice-and-simple-plan-speaking-to-the-myreque-talking-to-ivan")
		case stage < sotfStageConvinced:
			if q.hasBit(p, sotfBitIvan) {
				return answer("a-nice-and-simple-plan-convincing-the-myreque-talking-to-ivan-talking-to-ivan-again-after-convincing-him")
			}
			return answer("a-nice-and-simple-plan-convincing-the-myreque-talking-to-ivan")
		case stage < sotfStageSafalaanWalk:
			return answer("the-final-preparations-calm-before-the-storm-talking-to-ivan")
		case stage >= sotfStageVanstromDead:
			return answer("shattered-after-escaping-from-castle-drakan")
		}
	case sotfVertidaIDs[npcID]:
		if q.tasteFlailReclaimDue(p, ctx.NPC) {
			return nil
		}
		switch {
		case stage < sotfStageConvincing:
			return answer("a-nice-and-simple-plan-speaking-to-the-myreque-talking-to-vertida")
		case stage < sotfStageConvinced:
			if q.hasBit(p, sotfBitVertida) {
				return answer("a-nice-and-simple-plan-convincing-the-myreque-talking-to-vertida-talking-to-vertida-again")
			}
			return answer("a-nice-and-simple-plan-convincing-the-myreque-talking-to-vertida")
		case stage < sotfStageLogsGiven:
			return answer("the-final-preparations-talking-to-vertida-without-eight-blisterwood-logs")
		case stage < sotfStageVertidaLogs:
			return answer("the-final-preparations-talking-to-vertida-with-eight-blisterwood-logs")
		case stage < sotfStageFlail:
			return answer("the-final-preparations-talking-to-vertida-with-eight-blisterwood-logs-talking-to-vertida-again")
		default:
			return answer("the-final-preparations-talking-to-vertida-with-eight-blisterwood-logs-talking-to-vertida-with-a-blisterwood-flail")
		}
	case sotfKaelIDs[npcID]:
		switch {
		case stage < sotfStageConvincing:
			return answer("a-nice-and-simple-plan-speaking-to-the-myreque-talking-to-kael")
		case stage < sotfStageConvinced:
			if q.hasBit(p, sotfBitKael) {
				return answer("a-nice-and-simple-plan-convincing-the-myreque-talking-to-kael-talking-to-kael-again-after-convincing-him")
			}
			return answer("a-nice-and-simple-plan-convincing-the-myreque-talking-to-kael")
		default:
			return answer("a-nice-and-simple-plan-weapons-upgrade-talking-to-kael")
		}
	case sotfRadigadIDs[npcID]:
		switch {
		case stage < sotfStageConvincing:
			return answer("a-nice-and-simple-plan-speaking-to-the-myreque-talking-to-radigad")
		case stage < sotfStageConvinced:
			if q.hasBit(p, sotfBitRadigad) {
				return answer("a-nice-and-simple-plan-convincing-the-myreque-talking-to-radigad-talking-to-radigad-again-after-convincing-him")
			}
			return answer("a-nice-and-simple-plan-convincing-the-myreque-talking-to-radigad")
		default:
			return answer("a-nice-and-simple-plan-weapons-upgrade-talking-to-radigad")
		}
	case sotfPolmafiIDs[npcID]:
		switch {
		case stage < sotfStageConvincing:
			return answer("a-nice-and-simple-plan-speaking-to-the-myreque-talking-to-polmafi")
		case stage < sotfStageConvinced:
			switch {
			case q.hasBit(p, sotfBitPolmafi):
				return answer("a-nice-and-simple-plan-convincing-the-myreque-talking-to-polmafi-talking-to-polmafi-again-after-convincing-him")
			case q.hasBit(p, sotfBitRadigad):
				return answer("a-nice-and-simple-plan-convincing-the-myreque-talking-to-polmafi-talking-to-polmafi-again-after-talking-to-radigad")
			case q.hasBit(p, sotfBitVertida) || q.hasBit(p, sotfBitKael) || q.hasBit(p, sotfBitIvan):
				return answer("a-nice-and-simple-plan-convincing-the-myreque-talking-to-polmafi-talking-to-polmafi-again-before-talking-to-radigad")
			default:
				return answer("a-nice-and-simple-plan-convincing-the-myreque-talking-to-polmafi")
			}
		default:
			return answer("a-nice-and-simple-plan-weapons-upgrade-talking-to-polmafi")
		}
	case sotfVanesculaIDs[npcID]:
		switch {
		case stage < sotfStageMuseumTalk || stage >= sotfStageCastle:
			return nil
		case stage < sotfStagePuzzleDone:
			return answer("a-nice-and-simple-plan-the-secret-of-safalaan-hallow-part-1-speaking-to-the-myreque-before-unlocking-the-door-talking-to-vanescula")
		case stage < sotfStageConvinced:
			return answer("a-nice-and-simple-plan-convincing-the-myreque-talking-to-vanescula")
		case stage < sotfStageLabPlan:
			return answer("a-nice-and-simple-plan-weapons-upgrade")
		case stage < sotfStageLabDone:
			return answer("a-nice-and-simple-plan-weapons-upgrade-talking-to-vanescula")
		case stage < sotfStageDisguiseBrf:
			return answer("a-vyre-ry-noble-disguise-talking-to-veliaf-safalaan-or-vanescula")
		case stage < sotfStageDisguiseRdy:
			if sotfHasVyreNoble(p) {
				return answer("a-vyre-ry-noble-disguise-kill-two-birds-with-one-stone-talking-to-vanescula-after-getting-a-vyre-noble-disguise")
			}
			return answer("a-vyre-ry-noble-disguise-kill-two-birds-with-one-stone-talking-to-vanescula-before-getting-a-vyre-noble-disguise")
		case stage < sotfStageDamienDone:
			return answer("a-vyre-ry-noble-disguise-kill-two-birds-with-one-stone-talking-to-vanescula-again")
		case stage < sotfStageDarkmeyer:
			return answer("the-branches-of-darkmeyer-talking-to-vanescula-with-the-scented-disguise")
		case stage < sotfStageLogs:
			return answer("the-branches-of-darkmeyer-talking-to-vanescula-with-the-scented-disguise-talking-to-vanescula-again")
		case stage < sotfStageLogsGiven:
			if sotfLogCount(p) >= 8 {
				return answer("the-final-preparations-talking-to-vanescula-with-eight-blisterwood-logs")
			}
			return answer("the-final-preparations-talking-to-vanescula-without-eight-blisterwood-logs")
		case stage < sotfStageFlail:
			return answer("the-final-preparations-talking-to-vanescula-with-eight-blisterwood-logs-talking-to-vanescula-again")
		case stage < sotfStageReady:
			return answer("the-final-preparations-calm-before-the-storm-talking-to-veliaf-with-a-blisterwood-flail-talking-to-vanescula-again")
		default:
			return answer("the-final-preparations-calm-before-the-storm-talking-to-vanescula-after-safalaan-returns")
		}
	case sotfMariaIDs[npcID]:
		if stage < sotfStageMordan || stage >= sotfStageArboretum {
			return nil
		}
		if stage < sotfStageSlavesDone {
			return answer("the-branches-of-darkmeyer-infiltrating-darkmeyer-lord-jovkai-s-prison-talking-to-maria-gadderanks")
		}
		return answer("the-branches-of-darkmeyer-infiltrating-darkmeyer-lord-jovkai-s-prison-talking-to-maria-afterwards")
	case sotfMordanIDs[npcID]:
		if stage < sotfStageDarkmeyer || stage >= sotfStageArboretum {
			return nil
		}
		if stage < sotfStagePrison {
			return answer("the-branches-of-darkmeyer-infiltrating-darkmeyer-talking-to-mordan")
		}
		if stage < sotfStageSlavesDone {
			return answer("the-branches-of-darkmeyer-infiltrating-darkmeyer-talking-to-mordan-talking-to-mordan-again-before-finding-desmodus-slaves")
		}
		return answer("the-branches-of-darkmeyer-infiltrating-darkmeyer-talking-to-mordan-talking-to-mordan-again-after-finding-desmodus-slaves")
	case sotfDesmodusIDs[npcID]:
		switch {
		case stage < sotfStageDarkmeyer || stage >= sotfStageLogs:
			return nil
		case stage < sotfStageMordan:
			return answer("the-branches-of-darkmeyer-infiltrating-darkmeyer-talking-to-desmodus-lasiurus-before-attempting-to-enter-the-arboretum")
		case stage < sotfStagePrison:
			return answer("the-branches-of-darkmeyer-infiltrating-darkmeyer-attempting-to-enter-the-arboretum-talking-to-desmodus-again-before-finding-mordan")
		case stage < sotfStageSlavesDone:
			return answer("the-branches-of-darkmeyer-infiltrating-darkmeyer-attempting-to-enter-the-arboretum-talking-to-desmodus-after-finding-mordan-but-before-getting-the-slaves-back")
		case stage < sotfStageArboretum:
			return answer("the-branches-of-darkmeyer-infiltrating-darkmeyer-talking-to-desmodus-after-retrieving-the-slaves")
		default:
			return answer("the-branches-of-darkmeyer-infiltrating-darkmeyer-talking-to-desmodus-after-retrieving-the-slaves-talking-to-desmodus-again")
		}
	}
	return nil
}

// ---- Vanstrom specials ----

func sotfHitPlayer(p *game.Player, amount int) {
	if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
		combat.HitQueue().AddPendingDamage(
			[]*game.HitDamage{game.NewHitDamage(amount, game.HitMaskRed)})
	}
}

func (q *sinsOfTheFather) vanstromState(p *game.Player) *sotfVanstromFight {
	state := q.vanstrom[p]
	if state == nil {
		return nil
	}
	if state.npc == nil || !state.npc.IsRegistered() || q.stage(p) >= sotfStageVanstromDead {
		q.cleanupVanstrom(p)
		return nil
	}
	return state
}

func (q *sinsOfTheFather) cleanupVanstrom(p *game.Player) {
	state := q.vanstrom[p]
	if state == nil {
		return
	}
	for _, npc := range state.bloodvelds {
		q.api.RemoveNpc(npc)
	}
	for _, orb := range state.orbs {
		q.setLocSwap(p, "blood-orb:"+sotfLocKey(orb), nil)
	}
	delete(q.vanstrom, p)
}

func sotfNearTile(p *game.Player, tile game.Location, radius int) bool {
	loc := p.Location()
	dx, dy := loc.X-tile.X, loc.Y-tile.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx < dy {
		dx = dy
	}
	return dx <= radius
}

func (q *sinsOfTheFather) tickVanstrom(p *game.Player) {
	state := q.vanstromState(p)
	if state == nil {
		return
	}
	state.ticks++
	if state.phase == 2 {
		if state.ticks%5 == 0 {
			at := p.Location()
			p.SendMessage("<col=e00a19>Lightning crackles around Vanstrom!</col>")
			q.later(p, 1, func() {
				if sotfNearTile(p, at, 1) {
					sotfHitPlayer(p, 20)
					p.SendMessage("<col=e00a19>You are struck by lightning!</col>")
				} else {
					p.SendMessage("You avoid the lightning.")
				}
			})
		}
		return
	}
	if state.ticks%18 != 0 {
		return
	}
	switch (state.ticks / 18) % 3 {
	case 1: // summon bloodveld
		state.npc.ForceChat("My pets will feast on your corpse!")
		p.SendMessage("<col=e00a19>Vanstrom summons a bloodveld!</col>")
		at := p.Location()
		if npc := p81SpawnOwner(q.api, sotfAcidBloodveld,
			game.Location{X: at.X + 2, Y: at.Y, Z: at.Z}, p); npc != nil {
			state.bloodvelds = append(state.bloodvelds, npc)
		}
	case 2: // darkness
		state.npc.ForceChat("Stare into darkness!")
		p.SendMessage("<col=e00a19>Darkness emanates from Vanstrom!</col>")
		at := p.Location()
		q.later(p, 2, func() {
			if sotfNearTile(p, at, 1) {
				sotfHitPlayer(p, 15)
				p.SendMessage("<col=e00a19>You are consumed by the darkness!</col>")
			} else {
				p.SendMessage("<col=06600c>You manage to avoid the darkness.</col>")
			}
		})
	default: // blood orb
		p.SendMessage("<col=e00a19>Vanstrom summons a magical blood orb!</col>")
		at := p.Location()
		key := "blood-orb:" + sotfLocKey(at)
		q.setLocSwap(p, key, &sotfLocSwap{id: sotfObjBloodOrb, loc: at, typ: 10, face: 0})
		state.orbs = append(state.orbs, at)
		q.later(p, 3, func() {
			q.setLocSwap(p, key, nil)
			if sotfNearTile(p, at, 1) {
				sotfHitPlayer(p, 20)
				p.SendMessage("<col=e00a19>You're badly hurt by the exploding blood orb!</col>")
				p.SendMessage("The blood orb increases the damage of Vanstrom's magic attacks.")
			} else {
				p.SendMessage("You avoid the exploding blood orb.")
			}
		})
	}
}

func (q *sinsOfTheFather) handleVanstromBeforeDeath(event *plugins.NpcBeforeDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	for p, state := range q.vanstrom {
		if state.npc != event.NPC || state.phase != 1 {
			continue
		}
		event.PreventDeath = true
		state.phase = 2
		state.ticks = 0
		event.NPC.SetNpcTransformationID(sotfVanstromEnrage)
		event.NPC.SetHitpoints(200)
		if combat := event.NPC.GetCombat(); combat != nil {
			combat.Reset()
		}
		event.NPC.ForceChat("No! I will not be defeated!")
		p.SendMessage("<col=e00a19>Vanstrom draws on the power of the storm!</col>")
		p.SendMessage("Vanstrom has healed to 200 hitpoints. Move off the lightning!")
		return
	}
}

// ---- Damien's magical fires (Fires.SinsOfTheFather.js) ----

const (
	sotfFireCastAnim   = 728
	sotfFireStampAnim  = 794
	sotfFireSound      = 2596
	sotfFireStampSound = 1446
	sotfFireFirstCast  = 28
	sotfFireInterval   = 30
	sotfFireDelay      = 2
	sotfFireRange      = 15
)

var sotfFireArea = struct{ minX, maxX, minY, maxY, z int }{3717, 3722, 3355, 3360, 1}

func (q *sinsOfTheFather) firesStart(p *game.Player, npc *game.NPC) {
	if existing := q.fires[p]; existing != nil && existing.npc == npc {
		return
	}
	q.firesStop(p)
	q.fires[p] = &sotfFireFight{npc: npc, fires: map[game.Location]bool{}}
	// 1-tick task keyed to the fight, as upstream.
	if q.rt.taskManager() != nil {
		fight := q.fires[p]
		q.rt.p81Every(fight, func() bool { return q.firesTick(p) })
	}
}

func (q *sinsOfTheFather) firesClear(p *game.Player, fight *sotfFireFight) {
	for tile := range fight.fires {
		q.setLocSwap(p, "damien-fire:"+sotfLocKey(tile), nil)
	}
	fight.fires = map[game.Location]bool{}
	fight.casts = nil
}

func (q *sinsOfTheFather) firesStop(p *game.Player) {
	fight := q.fires[p]
	if fight == nil {
		return
	}
	delete(q.fires, p)
	q.firesClear(p, fight)
	q.rt.p81Cancel(fight)
}

func (q *sinsOfTheFather) firesTick(p *game.Player) bool {
	fight := q.fires[p]
	if fight == nil {
		return false
	}
	if !p.IsRegistered() || fight.npc == nil || !fight.npc.IsRegistered() {
		q.firesStop(p)
		return false
	}
	loc, damien := p.Location(), fight.npc.Location()
	dx, dy := loc.X-damien.X, loc.Y-damien.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx < dy {
		dx = dy
	}
	if loc.Z != damien.Z || dx > sotfFireRange {
		q.firesClear(p, fight)
		fight.ticks = 0
		return true
	}
	fight.ticks++
	kept := fight.casts[:0]
	for _, pending := range fight.casts {
		if pending.at > fight.ticks {
			kept = append(kept, pending)
			continue
		}
		if !fight.fires[pending.tile] {
			fight.fires[pending.tile] = true
			q.setLocSwap(p, "damien-fire:"+sotfLocKey(pending.tile),
				&sotfLocSwap{id: sotfObjMagicalFire, loc: pending.tile, typ: 10, face: p81RandInt(4)})
			fight.warn = true
			if sender := sotfSenderOf(p); sender != nil {
				sender.SendSound(sotfFireSound, 255, 0)
			}
		}
	}
	fight.casts = kept
	if fight.ticks >= sotfFireFirstCast &&
		(fight.ticks-sotfFireFirstCast)%sotfFireInterval == 0 {
		var tiles []game.Location
		for x := sotfFireArea.minX; x <= sotfFireArea.maxX; x++ {
			for y := sotfFireArea.minY; y <= sotfFireArea.maxY; y++ {
				tile := game.Location{X: x, Y: y, Z: sotfFireArea.z}
				if fight.fires[tile] || p.Location() == tile || fight.npc.Location() == tile {
					continue
				}
				tiles = append(tiles, tile)
			}
		}
		if len(tiles) > 0 {
			tile := tiles[p81RandInt(len(tiles))]
			face := tile
			fight.npc.SetPositionToFace(&face)
			fight.npc.PerformAnimation(sotfFireCastAnim, 0)
			fight.casts = append(fight.casts,
				sotfPendingCast{tile: tile, at: fight.ticks + sotfFireDelay})
		}
	}
	return true
}

func (q *sinsOfTheFather) stampOutFire(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	fight := q.fires[p]
	if fight == nil || !fight.fires[event.Location] {
		return false
	}
	event.Handled = true
	face := event.Location
	p.SetPositionToFace(&face)
	p.PerformAnimation(sotfFireStampAnim, 0)
	tile := event.Location
	q.later(p, 1, func() {
		current := q.fires[p]
		if current == nil || !current.fires[tile] {
			return
		}
		delete(current.fires, tile)
		q.setLocSwap(p, "damien-fire:"+sotfLocKey(tile), nil)
		if sender := sotfSenderOf(p); sender != nil {
			sender.SendSound(sotfFireStampSound, 255, 0)
		}
	})
	return true
}

func (q *sinsOfTheFather) reduceFireDamage(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	p, npc := event.Attacker.AsPlayer(), event.Target.AsNPC()
	damage, ok := event.Damage.(*game.HitDamage)
	if p == nil || npc == nil || !ok || damage == nil || damage.Damage() == 0 {
		return
	}
	fight := q.fires[p]
	if fight == nil || fight.npc != npc || len(fight.fires) == 0 {
		return
	}
	remaining := 5 - len(fight.fires)
	if remaining < 0 {
		remaining = 0
	}
	damage.SetDamage(damage.Damage() * remaining / 5)
	if fight.warn {
		fight.warn = false
		p.SendMessage("Your attacks seem to have reduced effect on Damien.")
	}
}

// ---- NPC deaths ----

func (q *sinsOfTheFather) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p, stage := event.Killer, q.stage(event.Killer)
	switch {
	case event.NpcID == sotfKroyID && stage >= sotfStageKroyFight && stage < sotfStageKroyDead:
		q.despawnKey(p, "kroy_fight")
		q.advance(p, sotfStageKroyDead)
		q.play(p, sotfKroyID, "plague-s-end-after-killing-kroy")
		p.SendMessage("You should destroy the two lab tables.")
	case event.NpcID == sotfBloodveldID && stage == sotfStageBloodveld:
		q.despawnKey(p, "bloodveld")
		p.SendMessage("Safalaan: Well done... now help me up.")
	case event.NpcID == sotfDamienID && stage >= sotfStageDisguiseRdy && stage < sotfStageDamienDone:
		q.despawnKey(p, "damien_fight")
		q.firesStop(p)
		q.play(p, sotfDamienID, "a-vyre-ry-noble-disguise-going-back-to-slepe-death-of-damien")
	case stage == sotfStageEscort && event.NpcID == sotfZombieID:
		q.api.RemoveNpc(event.NPC)
		if !sotfHasAxe(p) {
			sotfGive(p, sotfItemBronzeAxe, 1)
		}
		p.SendMessage("The zombie drops an axe.")
		q.applyStageSpawns(p)
		q.syncQuestObjects(p)
	case stage == sotfStageEscort &&
		(event.NpcID == sotfNailBeastIDs[0] || event.NpcID == sotfNailBeastIDs[1]):
		q.api.RemoveNpc(event.NPC)
		kills := q.field(p, sotfNailShift, 2) + 1
		q.setField(p, sotfNailShift, 2, kills)
		if kills >= 2 {
			p.SendMessage("Ivan: The bridge is out. We'll need logs and an axe.")
		}
		q.applyStageSpawns(p)
		q.syncQuestObjects(p)
	case stage == sotfStageEscort &&
		(event.NpcID == sotfJuviIDs[0] || event.NpcID == sotfJuviIDs[1]):
		q.api.RemoveNpc(event.NPC)
		kills := q.field(p, sotfJuviShift, 2) + 1
		q.setField(p, sotfJuviShift, 2, kills)
		if kills >= 2 {
			q.later(p, 1, func() {
				q.play(p, sotfIvanEscortID, "an-unwelcome-surprise-escorting-ivan-again-finishing-temple-trekking")
			})
		} else {
			q.applyStageSpawns(p)
		}
	case (event.NpcID == sotfVanstromID || event.NpcID == sotfVanstromEnrage) &&
		stage >= sotfStageCastle && stage < sotfStageVanstromDead:
		q.cleanupVanstrom(p)
		q.despawnKey(p, "vanstrom_fight")
		q.play(p, sotfVanstromID, "shattered-after-defeating-vanstrom")
	}
}

// ---- objects ----

func (q *sinsOfTheFather) handleBarrel(event *plugins.ObjectInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if stage < sotfStageHameln || stage >= sotfStageKroyFight {
		return false
	}
	event.Handled = true
	q.play(p, sotfCarlID, "plague-s-end-barrel-investigation")
	return true
}

func (q *sinsOfTheFather) handleCrackedWall(event *plugins.ObjectInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if !sotfNear(p, game.Location{X: 3627, Y: 3330, Z: 0}, 4) {
		return false
	}
	event.Handled = true
	if p.Location().Y >= 3331 {
		p81Move(p, sotfCrackMeiyer)
		return true
	}
	if stage < sotfStageDarkmeyer {
		sotfSay(p, sotfCarlID, "The crack is too narrow to squeeze through.")
		return true
	}
	p81Move(p, sotfDarkmeyerArr)
	p.SendMessage("You squeeze through the crack into Darkmeyer.")
	return true
}

func (q *sinsOfTheFather) handleBoat(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID == sotfObjSlepeRowboat &&
		event.Location != (game.Location{X: sotfSlepeDock.X - 4, Y: sotfSlepeDock.Y, Z: sotfSlepeDock.Z}) {
		return false
	}
	if event.ObjectID != sotfObjBoat && event.ObjectID != sotfObjSlepeRowboat {
		return false
	}
	if q.quest.IsComplete(p) {
		return false
	}
	event.Handled = true
	stage := q.stage(p)
	if sotfNear(p, sotfBurghLanding, 8) && stage >= sotfStageEscortDone {
		p81Move(p, sotfIcyeneLanding)
		if stage < sotfStageGraveyard {
			q.advance(p, sotfStageGraveyard)
		}
		return true
	}
	if sotfNear(p, sotfIcyeneDock, 4) && stage >= sotfStageGraveyard {
		p81Move(p, sotfBurghLanding)
	}
	return true
}

func (q *sinsOfTheFather) cutTrekVines(p *game.Player) bool {
	if q.stage(p) != sotfStageEscort || q.hasBit(p, sotfBitTrek) {
		return false
	}
	if !sotfHasKnife(p) {
		p.SendMessage("You need a knife to cut the vines.")
		return true
	}
	if p.Inventory().GetAmount(sotfItemShortVine) >= 3 {
		p.SendMessage("You have enough short vines.")
		return true
	}
	sotfGive(p, sotfItemShortVine, 1)
	p.SendMessage("You slice a vine from the tree.")
	return true
}

func (q *sinsOfTheFather) searchRucksack(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if q.stage(p) != sotfStageEscort || q.hasBit(p, sotfBitTrek) {
		return false
	}
	event.Handled = true
	if !sotfHasKnife(p) {
		sotfGive(p, sotfItemKnife, 1)
		p.SendMessage("You find a knife in the rucksack.")
	} else {
		p.SendMessage("You search the rucksack but find nothing else useful.")
	}
	return true
}

func (q *sinsOfTheFather) chopBridgeTree(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if q.stage(p) != sotfStageEscort || q.field(p, sotfNailShift, 2) < 2 {
		return false
	}
	event.Handled = true
	if !sotfHasAxe(p) {
		p.SendMessage("You need an axe to chop the dead tree.")
		return true
	}
	sotfGive(p, sotfItemPlainLogs, 1)
	p.SendMessage("You swing your axe at the tree.")
	p.SendMessage("You get some logs.")
	return true
}

func (q *sinsOfTheFather) useBridge(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if q.stage(p) != sotfStageEscort {
		return false
	}
	repairs := sotfBridgeRepairs(p)
	index := -1
	for i, id := range sotfBridgeIDs {
		if id == event.ObjectID {
			index = i
		}
	}
	if index == -1 || index != repairs {
		return false
	}
	event.Handled = true
	if repairs >= 3 {
		q.setBit(p, sotfBitBridge)
		p.SendMessage("You walk across the fixed bridge.")
		p81Move(p, sotfTrekJuviTiles[0])
		q.applyStageSpawns(p)
		return true
	}
	if !sotfHasAxe(p) {
		p.SendMessage("You'll need an axe equipped or in your inventory to fix the bridge.")
		return true
	}
	if !sotfHeld(p, sotfItemPlainLogs, 1) {
		p.SendMessage("You need some logs to repair the bridge.")
		return true
	}
	p81Delete(p, sotfItemPlainLogs, 1)
	p.SetAttribute(sotfAttrBridge, repairs+1)
	p.SendMessage("You place a log down over the shaky wooden support struts.")
	p.SendMessage("You carefully use your axe to tap the log into place.")
	q.syncQuestObjects(p)
	return true
}

func sotfOwnsNoblePiece(p *game.Player, itemID int) bool {
	return sotfHeld(p, itemID, 1) || sotfEquipped(p, itemID) || sotfBanked(p, itemID)
}

func (q *sinsOfTheFather) chestEvent(event *plugins.ObjectInteractionEvent, objectID int) bool {
	return event.ObjectID == objectID && event.Location == sotfChestTile
}

func (q *sinsOfTheFather) hasOpenChest(p *game.Player) bool {
	swap, ok := q.locSwaps[p][sotfLocKey(sotfChestTile)]
	return ok && swap.id == sotfObjChestOpen
}

func (q *sinsOfTheFather) openChest(event *plugins.ObjectInteractionEvent) bool {
	if q.stage(event.Player) < sotfStageDisguiseMade || !q.chestEvent(event, sotfObjChestClosed) {
		return false
	}
	event.Handled = true
	q.syncPersonal(event.Player, sotfChestTile, sotfObjChestOpen, 10, 2)
	return true
}

func (q *sinsOfTheFather) searchChest(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if q.stage(p) < sotfStageDisguiseMade || !q.chestEvent(event, sotfObjChestOpen) ||
		!q.hasOpenChest(p) {
		return false
	}
	event.Handled = true
	pieces := sotfNobleUnscented
	if q.stage(p) >= sotfStageDamienDone {
		pieces = sotfNobleScented
	}
	for _, itemID := range pieces {
		if sotfOwnsNoblePiece(p, itemID) {
			continue
		}
		if !sotfGive(p, itemID, 1) {
			break
		}
	}
	return true
}

func (q *sinsOfTheFather) shutChest(event *plugins.ObjectInteractionEvent) bool {
	if q.stage(event.Player) < sotfStageDisguiseMade || !q.chestEvent(event, sotfObjChestOpen) ||
		!q.hasOpenChest(event.Player) {
		return false
	}
	event.Handled = true
	q.clearPersonal(event.Player, sotfChestTile)
	return true
}

func (q *sinsOfTheFather) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	switch event.ObjectID {
	case sotfObjSwampVines:
		if q.cutTrekVines(p) {
			event.Handled = true
		}
	case sotfObjRucksack:
		q.searchRucksack(event)
	case sotfObjDeadTree:
		q.chopBridgeTree(event)
	case sotfObjBarrel:
		q.handleBarrel(event)
	case sotfObjCrackedWall:
		q.handleCrackedWall(event)
	case sotfObjBoat, sotfObjSlepeRowboat:
		q.handleBoat(event)
	case sotfObjHideoutCrate:
		if q.stage(p) < sotfStageLogsGiven {
			return
		}
		event.Handled = true
		if !sotfHeld(p, sotfItemSilverSickle, 1) {
			sotfGive(p, sotfItemSilverSickle, 1)
			p.SendMessage("You find a silver sickle (b).")
		}
	case sotfObjSwampTree:
		if q.stage(p) != sotfStageEscort {
			return
		}
		event.Handled = true
		if !q.hasBit(p, sotfBitTrek) {
			if !p81Flag(p, sotfAttrVine) {
				q.play(p, sotfIvanEscortID, "an-unwelcome-surprise-escorting-ivan-again-vine-puzzle")
				return
			}
			q.play(p, sotfIvanEscortID, "an-unwelcome-surprise-escorting-ivan-again-after-crossing")
			q.setBit(p, sotfBitTrek)
			p81Move(p, sotfTrekCrossed)
			q.applyStageSpawns(p)
			q.syncQuestObjects(p)
		} else {
			p81Move(p, sotfTrekCrossed)
		}
	case sotfObjLabGate:
		if q.stage(p) < sotfStageKroyDead {
			return
		}
		event.Handled = true
		p81Move(p, game.Location{X: 3726, Y: 3356, Z: 0})
	default:
		for _, id := range sotfBridgeIDs {
			if event.ObjectID == id {
				q.useBridge(event)
				return
			}
		}
	}
}

func (q *sinsOfTheFather) handleClimb(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil || request.Handled ||
		request.ClickType != 1 || request.ObjectID != sotfObjCryptStairs {
		return
	}
	p := request.Player
	if request.Object == nil || request.Object.Location().Z != 0 {
		return
	}
	stage := q.stage(p)
	if stage < sotfStageFollowing || stage >= sotfStageLabDestroyed {
		return
	}
	if !q.hasBit(p, sotfBitTrail) {
		request.Handled = true
		p.SendMessage("You should follow Carl first.")
		return
	}
	request.Handled = true
	if stage >= sotfStageCarlDone {
		q.beginKroyScene(p)
		return
	}
	// "Continue the Sins of the Father quest." / "Not yet."
	if p.GetDialogueManager() == nil {
		return
	}
	menu := game.NewOptionDialogue(0, p85OptionAction(func(option game.DialogueOption) {
		// Resume carries a one-based child index; direct
		// Execute the zero-based option (barcrawl precedent).
		choice := int(option)
		if choice >= 1 && choice <= 2 {
			choice--
		}
		if choice == 0 {
			q.beginKroyScene(p)
		}
	}), "Continue the Sins of the Father quest.", "Not yet.")
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(menu))
}

func (q *sinsOfTheFather) beginKroyScene(p *game.Player) {
	if q.stage(p) < sotfStageCarlDone {
		q.advance(p, sotfStageCarlDone)
	}
	q.later(p, 3, func() {
		p81Move(p, sotfKroyArrival)
		q.play(p, sotfCarlID, "plague-s-end-eavesdropping-on-carl")
	})
}

func (q *sinsOfTheFather) handleDoorToggle(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Player == nil || request.Handled ||
		!sotfArbDoorIDs[request.ObjectID] {
		return
	}
	stage := q.stage(request.Player)
	if stage >= sotfStageArboretum || stage < sotfStageDarkmeyer {
		return
	}
	request.Handled = true
	q.play(request.Player, sotfDesmodusID,
		"the-branches-of-darkmeyer-infiltrating-darkmeyer-attempting-to-enter-the-arboretum")
}

func (q *sinsOfTheFather) destroyLabTable(event *plugins.ObjectInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if stage < sotfStageKroyDead || stage >= sotfStageLabDestroyed {
		return false
	}
	index := -1
	for i, tile := range sotfKroyTables {
		if event.Location == tile {
			index = i
		}
	}
	if index == -1 {
		return false
	}
	event.Handled = true
	bit := sotfBitTable1
	if index == 1 {
		bit = sotfBitTable2
	}
	if !q.hasBit(p, bit) {
		q.setBit(p, bit)
		q.syncQuestObjects(p)
		q.syncVisuals(p)
		p.SendMessage("You smash the lab table.")
	}
	if q.hasBit(p, sotfBitTable1) && q.hasBit(p, sotfBitTable2) {
		q.advance(p, sotfStageLabDestroyed)
		q.play(p, sotfCarlID, "plague-s-end-after-destroying-the-lab-tables")
	}
	return true
}

// ---- mausoleum puzzle + scene ----

func (q *sinsOfTheFather) unlockMausoleum(event *plugins.ObjectInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if !sotfNear(p, sotfMausDoorTile, 6) || stage < sotfStageMuseumTalk ||
		stage >= sotfStagePuzzleDone {
		return false
	}
	event.Handled = true
	if !q.hasBit(p, sotfBitPuzzleSeen) {
		q.setBit(p, sotfBitPuzzleSeen)
		q.play(p, sotfVanesculaID, "a-nice-and-simple-plan-the-secret-of-safalaan-hallow-part-1")
		q.advance(p, sotfStagePuzzleReady)
		return true
	}
	q.openTombPuzzle(p)
	return true
}

func (q *sinsOfTheFather) tombPuzzleFor(p *game.Player) *sotfPuzzle {
	if puzzle := q.puzzles[p]; puzzle != nil {
		return puzzle
	}
	cells := 0
	for cells == 0 {
		cells = 0
		for i := 0; i < 25; i++ {
			if p81RandInt(100) < 45 {
				cells |= 1 << i
			}
		}
	}
	puzzle := &sotfPuzzle{}
	for row := 0; row < 5; row++ {
		for col := 0; col < 5; col++ {
			if cells&(1<<(row*5+col)) != 0 {
				puzzle.rowSums[row] += col + 1
				puzzle.colSums[col] += row + 1
			}
		}
	}
	q.puzzles[p] = puzzle
	return puzzle
}

func (q *sinsOfTheFather) openTombPuzzle(p *game.Player) {
	puzzle := q.tombPuzzleFor(p)
	sender := sotfSenderOf(p)
	if sender == nil {
		return
	}
	sender.SendSubInterface(sotfPuzzleOverlay, sotfPuzzleGroup, 0)
	sender.SendInterfaceFlagsRange(sotfPuzzleButtons, 0, 24, 1<<1)
	for i, component := range []int{19, 20, 21, 22, 23} {
		sender.SendString(itoa(puzzle.colSums[i]), (sotfPuzzleGroup<<16)|component)
	}
	for i, component := range []int{26, 27, 28, 29, 30} {
		sender.SendString(itoa(puzzle.rowSums[i]), (sotfPuzzleGroup<<16)|component)
	}
	q.sendPuzzleTiles(p, puzzle)
}

func (q *sinsOfTheFather) sendPuzzleTiles(p *game.Player, puzzle *sotfPuzzle) {
	if sender := sotfSenderOf(p); sender != nil {
		sender.SendVarp(sotfVarpMarked, puzzle.marked)
		sender.SendVarp(sotfVarpFlagged, puzzle.flagged)
	}
}

func sotfPuzzleSolved(puzzle *sotfPuzzle) bool {
	for row := 0; row < 5; row++ {
		sum := 0
		for col := 0; col < 5; col++ {
			if puzzle.marked&(1<<(row*5+col)) != 0 {
				sum += col + 1
			}
		}
		if sum != puzzle.rowSums[row] {
			return false
		}
	}
	for col := 0; col < 5; col++ {
		sum := 0
		for row := 0; row < 5; row++ {
			if puzzle.marked&(1<<(row*5+col)) != 0 {
				sum += row + 1
			}
		}
		if sum != puzzle.colSums[col] {
			return false
		}
	}
	return true
}

func (q *sinsOfTheFather) handlePuzzleButton(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	puzzle := q.puzzles[p]
	if puzzle == nil {
		return false
	}
	slot := event.Slot
	if slot < 0 || slot >= 25 {
		return false
	}
	event.Handled = true
	bit := 1 << slot
	switch {
	case puzzle.marked&bit != 0:
		puzzle.marked &^= bit
		puzzle.flagged |= bit
	case puzzle.flagged&bit != 0:
		puzzle.flagged &^= bit
	default:
		puzzle.marked |= bit
	}
	q.sendPuzzleTiles(p, puzzle)
	if !sotfPuzzleSolved(puzzle) {
		return true
	}
	delete(q.puzzles, p)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(sotfVBPuzzle, 1)
	}
	if sender := sotfSenderOf(p); sender != nil {
		sender.CloseSubInterface(sotfPuzzleOverlay)
	}
	q.advance(p, sotfStagePuzzleDone)
	q.syncQuestObjects(p)
	q.playMausoleumScene(p)
	return true
}

func (q *sinsOfTheFather) playMausoleumScene(p *game.Player) {
	q.mausScene[p] = true
	q.spawnKey(p, "maus-safalaan", sotfSafalaanScene, game.Location{X: 3703, Y: 3188, Z: 0})
	q.spawnKey(p, "maus-vanescula", sotfVanesculaScene, game.Location{X: 3705, Y: 3188, Z: 0})
	if sender := sotfSenderOf(p); sender != nil {
		sender.SendSound(2419, 255, 0)
	}
	q.play(p, sotfSafalaanID, "a-nice-and-simple-plan-the-secret-of-safalaan-hallow-part-2")
}

func (q *sinsOfTheFather) mausoleumLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !q.mausScene[event.Player] {
		return
	}
	p := event.Player
	switch event.Step.Speaker {
	case "Safalaan Hallow":
		id := sotfSafalaanScene
		event.SpeakerID = &id
	case "Vanescula Drakan":
		id := sotfVanesculaScene
		event.SpeakerID = &id
	}
	if !strings.Contains(strings.ToLower(event.Text), "both of you leave") {
		return
	}
	event.Before = func() {
		if q.stage(p) == sotfStagePuzzleDone {
			q.advance(p, sotfStageConvincing)
		}
	}
	event.After = func() {
		delete(q.mausScene, p)
		q.despawnKey(p, "maus-safalaan")
		q.despawnKey(p, "maus-vanescula")
		p81Move(p, sotfMausExit)
	}
}

func (q *sinsOfTheFather) openMausoleum(event *plugins.ObjectInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if !sotfNear(p, sotfMausDoorTile, 6) || stage < sotfStagePuzzleDone {
		return false
	}
	event.Handled = true
	if stage == sotfStagePuzzleDone {
		q.playMausoleumScene(p)
	} else {
		p81Move(p, sotfMausInside)
	}
	return true
}

func (q *sinsOfTheFather) searchArbShelves(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != sotfObjArbShelves || q.stage(p) < sotfStageArboretum {
		return false
	}
	event.Handled = true
	if !sotfHeld(p, sotfItemOldNote, 1) {
		sotfGive(p, sotfItemOldNote, 1)
		p.SendMessage("You find an old note among the fallen shelves.")
	} else {
		p.SendMessage("You search the shelves but find nothing else of interest.")
	}
	return true
}

// ---- valves / blisterwood / bookshelf ----

func (q *sinsOfTheFather) closeValveMenu(p *game.Player) {
	if _, ok := q.valveMenus[p]; !ok {
		return
	}
	delete(q.valveMenus, p)
	if sender := sotfSenderOf(p); sender != nil {
		sender.CloseSubInterface(sotfValveMainModal)
		sender.SendInterfaceScriptWithArgs(sotfValveScriptRestr)
	}
	p.SetInterfaceId(-1)
}

func (q *sinsOfTheFather) valveMenuClosed(payload any) {
	event, ok := payload.(*game.InterfaceClosedEvent)
	if !ok || event == nil || event.Player == nil || event.InterfaceID != sotfValveMenu {
		return
	}
	if _, ok := q.valveMenus[event.Player]; !ok {
		return
	}
	delete(q.valveMenus, event.Player)
	if sender := sotfSenderOf(event.Player); sender != nil {
		sender.SendInterfaceScriptWithArgs(sotfValveScriptRestr)
	}
	event.Player.SetInterfaceId(-1)
}

func (q *sinsOfTheFather) turnValve(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.ObjectID != sotfObjValveNorth && event.ObjectID != sotfObjValveSouth {
		return false
	}
	if q.stage(p) < sotfStageArboretum {
		return false
	}
	event.Handled = true
	shift := sotfValveSShift
	if event.ObjectID == sotfObjValveNorth {
		shift = sotfValveNShift
	}
	current := q.field(p, shift, 3)
	var options []string
	for value := 0; value <= 5; value++ {
		if value == current {
			options = append(options, itoa(value)+" (current)")
		} else {
			options = append(options, itoa(value))
		}
	}
	options = append(options, "(Cancel)")
	q.valveMenus[p] = shift
	sender := sotfSenderOf(p)
	if sender == nil {
		return true
	}
	sender.SendInterfaceScriptWithArgs(sotfValveScriptOpen,
		game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	p.SetInterfaceId(sotfValveMenu)
	sender.SendSubInterface(sotfValveMainModal, sotfValveMenu, 0)
	sender.SendClientScript(sotfValveScriptMenu,
		game.ClientScriptString("What would you like to set the valve to?"),
		game.ClientScriptString(strings.Join(options, "|")),
		game.ClientScriptInt(0))
	sender.SendInterfaceFlagsRange(sotfValveMenuUID, 0, sotfValveMenuSlots, 1)
	return true
}

func (q *sinsOfTheFather) chooseValve(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if event.GroupID != sotfValveMenu || event.ChildID != sotfValveMenuChoices {
		return false
	}
	shift, ok := q.valveMenus[p]
	if !ok {
		return false
	}
	choice := event.Action
	if choice < 0 || choice > 6 {
		return false
	}
	event.Handled = true
	q.closeValveMenu(p)
	if choice == 6 {
		return true
	}
	q.setField(p, shift, 3, choice)
	p.SendMessage("You set the valve to " + itoa(choice) + ".")
	if q.waterTotal(p) == q.requiredGallons(p) {
		p.SendMessage("Water begins to flow through the arboretum's irrigation.")
	}
	return true
}

func (q *sinsOfTheFather) chopBlisterwood(event *plugins.ObjectInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if stage < sotfStageArboretum || stage >= sotfStageLogs {
		return false
	}
	event.Handled = true
	if q.waterTotal(p) != q.requiredGallons(p) {
		p.SendMessage("The tree is too dry to cut. You should set the valves by the entrance.")
		return true
	}
	if !sotfHasAxe(p) {
		p.SendMessage("You need an axe to chop the Blisterwood tree.")
		return true
	}
	if sotfLogCount(p) >= 8 {
		return true
	}
	sotfGive(p, sotfItemLogs, 1)
	if sotfLogCount(p) >= 8 {
		q.advance(p, sotfStageLogs)
		p.SendMessage("You have eight blisterwood logs.")
	}
	return true
}

func (q *sinsOfTheFather) searchLabShelf(event *plugins.ObjectInteractionEvent) bool {
	p, stage := event.Player, q.stage(event.Player)
	if event.ObjectID != sotfObjLabShelf || stage < sotfStageBloodveldTk ||
		stage >= sotfStageLabDone {
		return false
	}
	event.Handled = true
	if !sotfHeld(p, sotfItemHaemalchemy, 1) {
		sotfGive(p, sotfItemHaemalchemy, 1)
		p.SendMessage("You find a book of haemalchemy research on the bookshelf.")
		if stage < sotfStageLabBook {
			q.advance(p, sotfStageLabBook)
		}
	} else {
		p.SendMessage("You search the bookshelf but find nothing else of interest.")
	}
	return true
}

// ---- items ----

func (q *sinsOfTheFather) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.ObjectID == sotfObjSwampVines && event.ItemID == sotfItemKnife:
		if q.cutTrekVines(p) {
			event.Handled = true
		}
	case event.ObjectID == sotfObjSwampBranch && event.ItemID == sotfItemLongVine:
		if q.stage(p) != sotfStageEscort || q.hasBit(p, sotfBitTrek) {
			return
		}
		event.Handled = true
		p81Delete(p, sotfItemLongVine, 1)
		p.SetAttribute(sotfAttrVine, true)
		p.SendMessage("You throw the vine up and wrap it around the branch.")
		q.syncQuestObjects(p)
	case event.ObjectID == sotfObjSwampBranch && event.ItemID == sotfItemShortVine:
		event.Handled = true
		p.SendMessage("You don't think the short vine will reach, but something similar might.")
	}
}

func (q *sinsOfTheFather) allowRubySickle(payload any) {
	request, ok := payload.(*crafting.GemSickleAllowedRequest)
	if !ok || request == nil || request.Player == nil {
		return
	}
	if request.Product != sotfItemRubySickle {
		return
	}
	if stage := q.stage(request.Player); stage >= sotfStageLogsGiven && stage < sotfStageFlail {
		request.Allowed = true
	}
}

func (q *sinsOfTheFather) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, q.stage(event.Player)
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	craftingStage := stage >= sotfStageLogsGiven && stage < sotfStageFlail
	switch {
	case event.UsedItemID == sotfItemShortVine && event.UsedWithItemID == sotfItemShortVine:
		if stage != sotfStageEscort || q.hasBit(p, sotfBitTrek) {
			return
		}
		event.Handled = true
		if p.Inventory().GetAmount(sotfItemShortVine) < 3 {
			p.SendMessage("You need at least three short vines in order to make a long vine.")
			return
		}
		p81Delete(p, sotfItemShortVine, 3)
		sotfGive(p, sotfItemLongVine, 1)
		p.SendMessage("You twist the vines together to make a long vine.")
		q.syncQuestObjects(p)
	case pair[sotfItemCosmic] && pair[sotfItemRubySickle]:
		if !craftingStage {
			return
		}
		event.Handled = true
		if !sotfHeld(p, sotfItemFireRune, 5) {
			p.SendMessage("You need 5 fire runes and a cosmic rune for Lvl-3 Enchant.")
			return
		}
		p81Delete(p, sotfItemCosmic, 1)
		p81Delete(p, sotfItemFireRune, 5)
		p81Delete(p, sotfItemRubySickle, 1)
		sotfGive(p, sotfItemEnchRuby, 1)
		p.SendMessage("You enchant the ruby sickle.")
	case pair[sotfItemEnchantTab] && pair[sotfItemRubySickle]:
		if !craftingStage {
			return
		}
		event.Handled = true
		p81Delete(p, sotfItemEnchantTab, 1)
		p81Delete(p, sotfItemRubySickle, 1)
		sotfGive(p, sotfItemEnchRuby, 1)
		p.SendMessage("You enchant the ruby sickle.")
	case pair[sotfItemLogs] && pair[sotfItemEnchRuby]:
		if !craftingStage {
			return
		}
		event.Handled = true
		if !sotfHeld(p, sotfItemKnife, 1) {
			p.SendMessage("You need a knife to carve the blisterwood.")
			return
		}
		p81Delete(p, sotfItemLogs, 1)
		p81Delete(p, sotfItemEnchRuby, 1)
		sotfGive(p, sotfItemBlisterSick, 1)
		p.SendMessage("You carve a blisterwood sickle.")
	case pair[sotfItemBlisterSick] && pair[sotfItemIvandisFlail]:
		if !craftingStage {
			return
		}
		event.Handled = true
		p81Delete(p, sotfItemBlisterSick, 1)
		p81Delete(p, sotfItemIvandisFlail, 1)
		sotfGive(p, sotfItemBlisterFlail, 1)
		sotfGive(p, sotfItemEnchEmerald, 1)
		q.advance(p, sotfStageFlail)
		p.SendMessage("You attach the blisterwood sickle to the Ivandis flail.")
	}
}

func (q *sinsOfTheFather) readTome(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != sotfItemTome {
		return false
	}
	p, slot := event.Player, event.Slot
	if !q.quest.IsComplete(p) {
		return false
	}
	if p.Inventory().ItemAt(slot).ID() != sotfItemTome {
		return false
	}
	if p81Attr(p, sotfAttrTome) >= sotfTomeMax {
		return true
	}
	q.api.EmitCustomEvent("xpreward:open", &xpreward.OpenRequest{
		Player:   p,
		MinLevel: 60,
		Title:    "Choose the stat you wish to be advanced!",
		OnConfirm: func(skill int, name string) *string {
			if p.Inventory().ItemAt(slot).ID() != sotfItemTome {
				return nil
			}
			before := p.Skills().Experience(skill)
			p.Skills().AddExperienceWithMultipliers(skill, 15000, true)
			if p.Skills().Experience(skill) == before {
				return nil
			}
			used := p81Attr(p, sotfAttrTome) + 1
			p.SetAttribute(sotfAttrTome, used)
			if used >= sotfTomeMax {
				p.Inventory().DeleteAtSlot(slot, 1, true)
			}
			q.sendTomeVarbits(p)
			if name == "" {
				name = game.SkillName(skill)
			}
			award := "You have been awarded 15,000 " + name + " experience!"
			crumbles := ""
			if used >= sotfTomeMax {
				crumbles = "<br>The book crumbles into a dust cloud of knowledge."
			}
			p.SendMessage(award + crumbles)
			box := "You read a fascinating chapter and earn some experience!<br>" +
				award + crumbles
			return &box
		},
	})
	return true
}

func (q *sinsOfTheFather) readOldNote(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != sotfItemOldNote {
		return false
	}
	p := event.Player
	if q.stage(p) < sotfStageArboretum {
		return false
	}
	p.SendMessage("The old note says the tree needs " +
		itoa(q.requiredGallons(p)) + " gallons of water.")
	return true
}

// Medallion destination answers (upstream custom events;
// payload is the shared map form).
func (q *sinsOfTheFather) medallionCatalogue(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	destinations, _ := request["destinations"].([]any)
	request["destinations"] = append(destinations, map[string]any{
		"label": "Darkmeyer",
		"tile":  sotfMedallionTile,
	})
}

func (q *sinsOfTheFather) medallionDestination(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil || !q.quest.IsComplete(p) {
		return
	}
	destinations, _ := request["destinations"].([]any)
	request["destinations"] = append(destinations, map[string]any{
		"label": "Darkmeyer",
		"tile":  sotfMedallionTile,
	})
}

// ---- login / migration ----

var sotfLegacyStages = map[int]int{
	10: 2, 20: 6, 30: 12, 40: 16, 50: 18, 60: 20, 70: 22, 80: 24, 90: 34,
	100: 36, 110: 38, 115: 40, 120: 44, 125: 48, 127: 52, 130: 54, 140: 56,
	145: 58, 150: 62, 152: 64, 155: 66, 160: 68, 165: 72, 170: 80, 180: 86,
	185: 88, 190: 90, 195: 92, 200: 94, 205: 98, 210: 100, 220: 112, 230: 114,
	240: 116, 245: 118, 250: 120, 260: 122, 265: 126, 270: 130, 280: 132, 300: 138,
}

func (q *sinsOfTheFather) markSchema(p *game.Player) {
	if p81Attr(p, sotfAttrSchema) != sotfSchemaVer {
		p.SetAttribute(sotfAttrSchema, sotfSchemaVer)
	}
}

func (q *sinsOfTheFather) migrateLegacy(p *game.Player) {
	if p81Attr(p, sotfAttrSchema) == sotfSchemaVer {
		return
	}
	if native, ok := sotfLegacyStages[q.stage(p)]; ok {
		q.quest.SetStage(p, native)
	}
	q.markSchema(p)
}

func (q *sinsOfTheFather) handleLogin(p *game.Player) {
	q.migrateLegacy(p)
	q.applyStageSpawns(p)
	q.syncVisuals(p)
	q.syncQuestObjects(p)
	q.rt.refreshQuestList(p, false)
}

func (q *sinsOfTheFather) handleLogout(p *game.Player) {
	delete(q.valveMenus, p)
	delete(q.puzzles, p)
	delete(q.mausScene, p)
	delete(q.flailBought, p)
	q.cleanupVanstrom(p)
	q.firesStop(p)
	q.clearAllPersonal(p)
	q.removeCarlFollow(p)
	for _, npc := range q.carlFail[p] {
		q.api.RemoveNpc(npc)
	}
	delete(q.carlFail, p)
	q.despawnAll(p)
}

// ---- registration ----

func registerSinsOfTheFather(rt *runtime, api *plugins.Api) *sinsOfTheFather {
	q := &sinsOfTheFather{
		rt: rt, api: api,
		spawns:      map[*game.Player]map[string]*game.NPC{},
		locSwaps:    map[*game.Player]map[string]sotfLocSwap{},
		puzzles:     map[*game.Player]*sotfPuzzle{},
		valveMenus:  map[*game.Player]int{},
		vanstrom:    map[*game.Player]*sotfVanstromFight{},
		fires:       map[*game.Player]*sotfFireFight{},
		carl:        map[*game.Player]*sotfCarlSession{},
		carlFail:    map[*game.Player][]*game.NPC{},
		flailBought: map[*game.Player]bool{},
		mausScene:   map[*game.Player]bool{},
	}
	api.PersistAttribute(sotfAttrBits)
	api.PersistAttribute(sotfAttrTome)
	api.PersistAttribute(sotfAttrName)
	api.PersistAttribute(sotfAttrBridge, 0)
	api.PersistAttribute(sotfAttrVine, false)
	api.PersistAttribute(sotfAttrSchema, 0)
	api.PersistAttribute(sotfAttrCarl, 0)
	q.quest = rt.registerQuest(api, QuestDef{
		Key: sotfKey, Name: sotfPage,
		VarpID: sotfVarp, HasVarp: true,
		VarbitID: sotfVBStage, HasVarbit: true,
		StartedValue:    intPtr(sotfStageStarted),
		CompletionValue: intPtr(sotfStageComplete),
		QuestPoints:     2,
		RewardItemID:    intPtr(sotfItemTome),
		RewardItemLabel: "Tome of Experience",
		ScrollItemID:    intPtr(sotfItemBlisterFlail),
		OtherRewards: []string{
			"Access to Darkmeyer",
			"The Blisterwood flail",
			"Boat travel to Slepe and the Icyene Graveyard",
			"Darkmeyer teleport via Drakan's medallion",
		},
		BuildJournal: q.buildJournal,
		OnReward:     q.grantReward,
	})
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", q.fillTranscriptText)
	api.OnCustomEvent("npc-dialogue:line", q.handleNpcLine)
	api.OnCustomEvent("npc-dialogue:line", q.mausoleumLine)
	api.OnCustomEvent("quest:stage-changed", q.handleStageChanged)
	api.OnCustomEvent("ladders:climb", q.handleClimb)
	api.OnCustomEvent("door:toggle", q.handleDoorToggle)
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	for name, handler := range map[string]plugins.NpcInteractionHandler{
		"Veliaf Hurtz":      q.talkVeliaf,
		"Safalaan Hallow":   q.talkSafalaan,
		"Vanescula Drakan":  q.talkVanescula,
		"Vertida Sefalatis": q.talkVertida,
		"Kael Forshaw":      q.talkKael,
		"Radigad Ponfit":    q.talkRadigad,
		"Polmafi Ferdygris": q.talkPolmafi,
		"Ivan Strom":        q.talkIvan,
		"Drezel":            q.talkDrezel,
		"Hameln the Jester": q.talkHameln,
		"Carl":              q.talkCarl,
		"Maria Gadderanks":  q.talkMaria,
		"Mordan Nikazsi":    q.talkMordan,
		"Desmodus Lasiurus": q.talkDesmodus,
	} {
		api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
			"Talk-to": handler,
		})
	}
	api.OnObjectInteractionNamed("Barrel", map[string]plugins.ObjectInteractionHandler{
		"Inspect": q.handleBarrel,
	})
	api.OnObjectInteractionNamed("Closed Chest", map[string]plugins.ObjectInteractionHandler{
		"Open": q.openChest,
	})
	api.OnObjectInteractionNamed("Open Chest", map[string]plugins.ObjectInteractionHandler{
		"Search": q.searchChest, "Shut": q.shutChest,
	})
	api.OnObjectInteractionNamed("Cracked wall", map[string]plugins.ObjectInteractionHandler{
		"Enter": q.handleCrackedWall,
	})
	api.OnObjectInteractionNamed("Blisterwood tree", map[string]plugins.ObjectInteractionHandler{
		"Chop": q.chopBlisterwood,
	})
	api.OnObjectInteractionNamed("Bookshelf", map[string]plugins.ObjectInteractionHandler{
		"Search": q.searchLabShelf,
	})
	api.OnObjectInteractionNamed("Shelves", map[string]plugins.ObjectInteractionHandler{
		"Search": q.searchArbShelves,
	})
	api.OnObjectInteractionNamed("Valve", map[string]plugins.ObjectInteractionHandler{
		"Turn": q.turnValve,
	})
	api.OnObjectInteractionNamed("Lab table", map[string]plugins.ObjectInteractionHandler{
		"Destroy": q.destroyLabTable,
	})
	api.OnObjectInteractionNamed("Magical Fire", map[string]plugins.ObjectInteractionHandler{
		"Stamp-out": q.stampOutFire,
	})
	api.OnCombatHitDamage(q.reduceFireDamage)
	api.OnObjectInteractionNamed("Mausoleum door", map[string]plugins.ObjectInteractionHandler{
		"Unlock": q.unlockMausoleum, "Open": q.openMausoleum,
	})
	for _, id := range []int{sotfObjMausDoorBase, sotfObjMausDoorUnlk,
		sotfObjMausDoorOpen, sotfObjMausDoorDone} {
		api.OnObjectFirstClick([]int{id}, func(event *plugins.ObjectInteractionEvent) bool {
			if q.unlockMausoleum(event) {
				return true
			}
			return q.openMausoleum(event)
		})
	}
	api.OnInterfaceActionButton([]int{sotfPuzzleButtons}, q.handlePuzzleButton)
	api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
		q.chooseValve(event)
	})
	api.OnCustomEvent("interface:closed", q.valveMenuClosed)
	api.OnObjectInteraction(q.handleObject)
	noted := false
	api.OnItemOnObject(q.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(q.handleItemOnItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnCustomEvent("crafting:gem-sickle-allowed", q.allowRubySickle)
	api.OnItemActionNamed("Tome of Experience", map[string]plugins.ItemActionHandler{
		"Read": q.readTome,
	}, nil)
	api.OnItemActionNamed("Old note", map[string]plugins.ItemActionHandler{
		"Read": q.readOldNote,
	}, nil)
	api.OnCustomEvent("drakan-medallion:destinations", q.medallionDestination)
	api.OnCustomEvent("drakan-medallion:catalogue", q.medallionCatalogue)
	api.OnNpcDeath(q.handleNpcDeath)
	api.OnNpcBeforeDeath(q.handleVanstromBeforeDeath)
	carlArea := game.NewArea("SinsCarlFollow", []game.Boundary{
		game.NewBoundary(3690, 3760, 3280, 3340, 0),
	})
	carlArea.ProcessHook = func(actor game.AreaActor) {
		if actor != nil {
			if p := actor.AsPlayer(); p != nil {
				q.tickCarlFollow(p)
			}
		}
	}
	api.RegisterArea(carlArea)
	vanstromArea := game.NewArea("SinsVanstromArena", []game.Boundary{
		game.NewBoundary(3560, 3584, 3348, 3371, 0),
	})
	vanstromArea.ProcessHook = func(actor game.AreaActor) {
		if actor != nil {
			if p := actor.AsPlayer(); p != nil {
				q.tickVanstrom(p)
			}
		}
	}
	api.RegisterArea(vanstromArea)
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
	api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
		if event != nil && event.Player != nil {
			q.handleLogout(event.Player)
		}
	})
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			q.handleLogin(p)
		}
	})
	return q
}

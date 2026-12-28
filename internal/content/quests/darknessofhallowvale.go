package quests

import (
	"fmt"
	"strings"
	"sync"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Darkness of Hallowvale (members, 2 QP), ported from
// DarknessOfHallowvale.Quest.js and its hallowvale/ units
// (Boat, Ghetto, Errands, Hassle, Sketches, Lab, State,
// Common; ~6,200 lines).
//
// The stage is varbit 2573 with live's values (10 started
// .. 320 complete). The rest of the quest's state is live's
// own quest varbits (2574-2601), saved per player and
// replayed at login; the cache multilocs/multinpcs read
// them, so a repaired boat or kicked floorboard is per
// player. Dialogue plays the "Darkness of Hallowvale"
// transcript page variants upstream picks.
//
// Simplifications vs upstream (documented gaps):
//   - Cutscenes (boat push/ride map, werewolf ambush,
//     Vertida's lead, west/south sketch scenes, Vanstrom
//     fight) play their transcript in place and teleport;
//     no instance copy, camera, fade or force movement.
//   - The Meiyerditch rooftop route obstacles (jumps,
//     crawls, shelves, push walls, washing line, tunnel,
//     rubble) are not modelled: their route table is
//     upstream data and is not imported. The progression
//     objects (floorboards, table trapdoor, pots, locked
//     door, ladder wall/floor, hideout wall/symbol/rug,
//     ladders/stairs) are handled; push-wall/table/door/
//     ladder varbits are implied by stage at the latch.
//   - Vyrewatch hassle AI (notice rolls, approach, ignore
//     counting, mine punishment loop) is reduced to the
//     Talk-to variants and the tithe/mines choice steps;
//     no roaming stops. The mine cart/guard steps answer.
//   - Citizen conversation menu reshaping (whisper/insist
//     menu redraw) is not modelled; the stage variants
//     play as-is and line/choice hooks advance the stage.
//   - "in-aid-of-the-myreque:continuing" and
//     "taste-of-hope:needs-veliaf-rod" are emitted as
//     upstream does; with no answerer they fail closed
//     (coming-back greeting; Veliaf talks are ours).
//   - Tome of Experience reading uses a skill menu in
//     place of the xpreward interface event; banking
//     refusal is not hooked (no Go bank-refusal seam used).

const dohPage = "Darkness of Hallowvale"

// Stages (varbit 2573, live's values).
const (
	dohStageNotStarted        = 0
	dohStageStarted           = 10
	dohStageBoatFixed         = 20
	dohStageChuteFixed        = 30
	dohStageBoatRide          = 40
	dohStageArrived           = 50
	dohStageWhispered         = 52
	dohStageInsisted          = 54
	dohStageRalIntroduced     = 60
	dohStageRouteKnown        = 65
	dohStageLatchUnhooked     = 70
	dohStageInHideout         = 80
	dohStageVertidaMessage    = 90
	dohStageMessageDelivered  = 100
	dohStageSentToDrezel      = 110
	dohStageDrezelTalked      = 120
	dohStageWerewolvesSeen    = 130
	dohStageRunesGiven        = 140
	dohStageRoaldRefused      = 150
	dohStageRoaldTeleport     = 160
	dohStageBackAtPaterdomus  = 170
	dohStageSentBack          = 180
	dohStageSafalaanDescribed = 190
	dohStageSafalaanMet       = 195
	dohStageSketching         = 200
	dohStageNorthSketched     = 210
	dohStageWestSketched      = 220
	dohStageVanstromAttacks   = 230
	dohStageSariusSaved       = 240
	dohStageSariusTalked      = 250
	dohStageFireplaceOpened   = 260
	dohStageMessageShown      = 270
	dohStageTapestrySlashed   = 280
	dohStageStatueKeyed       = 290
	dohStageLabOpened         = 300
	dohStageSealedMessage     = 310
	dohStageComplete          = 320
)

// Quest varbits (varps 869/870).
const (
	dohVarbitQuest            = 2573
	dohVarbitMinePunished     = 2574
	dohVarbitSketchesGiven    = 2575
	dohVarbitSariusMsgGiven   = 2576
	dohVarbitElectricShock    = 2577
	dohVarbitGhettoDoor       = 2578
	dohVarbitTomeXP           = 2579
	dohVarbitVampHassle       = 2580 // transient
	dohVarbitVampConvStep     = 2581 // transient
	dohVarbitChatValue        = 2582 // transient
	dohVarbitIgnoreCount      = 2583
	dohVarbitRunecaseSearched = 2584
	dohVarbitBoatBroken       = 2585 // 0 broken, 1 fixed, 2 pushed
	dohVarbitChuteBroken      = 2586
	dohVarbitSeaBoatVisible   = 2587
	dohVarbitMineCart         = 2588
	dohVarbitWallFloorboards  = 2589
	dohVarbitHideoutTrapdoor  = 2590 // transient: 1 symbol, 2 open
	dohVarbitBush             = 2591
	dohVarbitSafalaanVisible  = 2592
	dohVarbitSariusVisible    = 2593
	dohVarbitTapestry         = 2594
	dohVarbitPortrait         = 2595
	dohVarbitStatue           = 2596
	dohVarbitTableTrapdoor    = 2597
	dohVarbitLaddertopWall    = 2598
	dohVarbitPushwall4        = 2599
	dohVarbitPushwall6        = 2600
	dohVarbitPushwall24       = 2601
	dohVarbitRambleVisible    = 3412
)

var dohSavedVarbits = []int{
	dohVarbitMinePunished, dohVarbitSketchesGiven, dohVarbitSariusMsgGiven,
	dohVarbitElectricShock, dohVarbitGhettoDoor, dohVarbitTomeXP,
	dohVarbitIgnoreCount, dohVarbitRunecaseSearched, dohVarbitBoatBroken,
	dohVarbitChuteBroken, dohVarbitSeaBoatVisible, dohVarbitMineCart,
	dohVarbitWallFloorboards, dohVarbitBush, dohVarbitSafalaanVisible,
	dohVarbitSariusVisible, dohVarbitTapestry, dohVarbitPortrait,
	dohVarbitStatue, dohVarbitTableTrapdoor, dohVarbitLaddertopWall,
	dohVarbitPushwall4, dohVarbitPushwall6, dohVarbitPushwall24,
}

var dohTransientVarbits = map[int]bool{
	dohVarbitVampHassle: true, dohVarbitVampConvStep: true,
	dohVarbitChatValue: true, dohVarbitHideoutTrapdoor: true,
}

const (
	dohAttrSaveVersion   = "darkness-of-hallowvale:save-version"
	dohAttrLegacyBits    = "quest.darkness_of_hallowvale.bits"
	dohAttrTomeChapters  = "darkness-of-hallowvale:tome-chapters"
	dohAttrRocksSearched = "darkness-of-hallowvale:rocks-searched"
)

func dohVarbitAttr(varbit int) string {
	return fmt.Sprintf("darkness-of-hallowvale:varbit:%d", varbit)
}

// NPC ids.
var (
	dohVeliafNPCs = map[int]bool{
		989: true, 5048: true, 15879: true, 15885: true, 9489: true,
		9521: true, 9522: true, 9523: true, 9524: true, 9525: true,
		9526: true, 9527: true, 9528: true, 9529: true, 9621: true,
		8277: true,
	}
	dohSafalaanNPCs = map[int]bool{
		3775: true, 6159: true, 6160: true,
		8216: true, 8217: true, 8218: true, 8219: true,
	}
	dohRoaldNPCs = map[int]bool{
		1399: true, 5215: true, 8042: true, 11019: true, 12621: true,
	}
)

const (
	dohVertidaNPC   = 8220
	dohVertidaWorld = 3773
	dohDrezelNPC    = 9636
	dohAeonisigNPC  = 3774
	dohRalNPC       = 15774
	dohRalWorld     = 3772
	dohCitizenNPC   = 3780
	dohSariusNPC    = 3776
)

// Items.
const (
	dohItemHammer        = 2347
	dohItemPlank         = 960
	dohItemKnife         = 946
	dohItemSickle        = 2961
	dohItemSickleB       = 2963
	dohItemMessage       = 9633 // Vertida's message
	dohItemPapyrus       = 970
	dohItemCharcoal      = 973
	dohItemSketch1       = 9646
	dohItemSketch2       = 9647
	dohItemSketch3       = 9648
	dohItemSariusMessage = 9649
	dohItemOrnateKey     = 9651
	dohItemHaemalchemy   = 9652
	dohItemSealedMessage = 9653
	dohItemDoorKey       = 9654
	dohItemLadderTop     = 9655
	dohItemLawRune       = 563
	dohItemAirRune       = 556
	dohItemFireRune      = 554
	dohItemWaterRune     = 555
	dohItemMindRune      = 558
)

var dohTomes = []int{9656, 9657, 9658} // Tome of Experience (3)/(2)/(1)
var dohSketches = []int{dohItemSketch1, dohItemSketch2, dohItemSketch3}

// Bronze, iron, steel, black, mithril, adamantite, rune nails.
var dohNails = []int{4819, 4820, 1539, 4821, 4822, 4823, 4824}

const dohNailsPerRepair = 4

// Objects.
const (
	dohObjBoatMulti       = 12944
	dohObjBoatBroken      = 17953
	dohObjBoatFixed       = 17954
	dohObjSeaBoatMulti    = 12945
	dohObjSeaBoat         = 17955
	dohObjChuteMulti      = 12947
	dohObjChuteBroken     = 17956
	dohObjJumpRock        = 17958
	dohObjClimbUpRock     = 17959
	dohObjClimbDownRock   = 17960
	dohObjFloorboards     = 18122
	dohObjUnderboards     = 18124
	dohObjLadderUp        = 17974
	dohObjLadderDown      = 17975
	dohObjStairsUp        = 17976
	dohObjStairsDown      = 17978
	dohObjBrokenStairsUp  = 17977
	dohObjBrokenStairsDn  = 17979
	dohObjTable           = 18083
	dohObjTable2          = 18084
	dohObjPots            = 18065
	dohObjLockedDoor      = 18091
	dohObjLadderWall      = 18115
	dohObjLadderFloor     = 18116
	dohObjHideoutWall     = 17980
	dohObjSymbol          = 18146
	dohObjRug             = 18120
	dohObjHideoutLadder   = 17986
	dohObjShortcutDoor    = 17973
	dohObjPapyrusCrates   = 17987
	dohObjBush            = 18121
	dohObjBushSearch      = 17989
	dohObjRockySurface    = 18056
	dohObjBarricade       = 18054
	dohObjWallLadderDown  = 17999
	dohObjWallLadderUp    = 18000
	dohObjWallLadderDown2 = 18001
	dohObjWallLadderUp2   = 18002
	dohObjWallUp          = 39173
	dohObjWallDown        = 39172
	dohObjFireplace       = 18039
	dohObjPortrait        = 18126
	dohObjTapestry        = 18125
	dohObjStatue          = 18127
	dohObjLabDoor         = 18047
	dohObjLabStairsDown   = 18049
	dohObjLabStairsUp     = 18050
	dohObjRuneCase        = 18052
)

var (
	dohDockTile        = game.Location{X: 3605, Y: 3161, Z: 1}
	dohDockRockTile    = game.Location{X: 3605, Y: 3163, Z: 1}
	dohWallTopTile     = game.Location{X: 3601, Y: 3163, Z: 1}
	dohUnderBoardsTile = game.Location{X: 3588, Y: 3173, Z: 0}
	dohOnBoardsTile    = game.Location{X: 3590, Y: 3173, Z: 1}
	dohFixedLadderTile = game.Location{X: 3630, Y: 3240, Z: 0}
	dohHideoutTile     = game.Location{X: 3626, Y: 9618, Z: 0}
	dohHideoutSurface  = game.Location{X: 3638, Y: 3249, Z: 0}
	dohTeleportLanding = game.Location{X: 3421, Y: 9888, Z: 0}
	dohLeadLanding     = game.Location{X: 3596, Y: 3203, Z: 1}
	dohDrakanWallTop   = game.Location{X: 3595, Y: 3312, Z: 0}
	dohDrakanWallFoot  = game.Location{X: 3595, Y: 3310, Z: 1}
	dohTapestryTile    = game.Location{X: 3638, Y: 3304, Z: 0}
	dohTapestryInside  = game.Location{X: 3638, Y: 3305, Z: 0}
	dohLabDoorOutside  = game.Location{X: 3641, Y: 3307, Z: 0}
	dohLabDoorInside   = game.Location{X: 3642, Y: 3307, Z: 0}
	dohLabLanding      = game.Location{X: 3637, Y: 9695, Z: 0}
	dohLabSurface      = game.Location{X: 3643, Y: 3306, Z: 0}
	dohNorthSpot       = game.Location{X: 3556, Y: 3379, Z: 0}
	dohWestSpot        = game.Location{X: 3522, Y: 3357, Z: 0}
	dohSouthSpot       = game.Location{X: 3572, Y: 3331, Z: 0}
	dohGhettoZone      = k132aZone{minX: 3580, maxX: 3650, minY: 3150, maxY: 3325, levels: []int{0, 1, 2}}
)

type darknessOfHallowvale struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu        sync.Mutex
	transient map[*game.Player]map[int]int
	sketching map[*game.Player]int // papyrus slot
}

func (d *darknessOfHallowvale) stage(p *game.Player) int { return d.quest.GetStage(p) }

func (d *darknessOfHallowvale) within(p *game.Player, min, max int) bool {
	s := d.stage(p)
	return s >= min && s <= max
}

func (d *darknessOfHallowvale) get(p *game.Player, varbit int) int {
	if varbit == dohVarbitQuest {
		return d.stage(p)
	}
	if dohTransientVarbits[varbit] {
		d.mu.Lock()
		defer d.mu.Unlock()
		return d.transient[p][varbit]
	}
	return p81Attr(p, dohVarbitAttr(varbit))
}

func (d *darknessOfHallowvale) set(p *game.Player, varbit, value int) {
	if dohTransientVarbits[varbit] {
		d.mu.Lock()
		if d.transient[p] == nil {
			d.transient[p] = map[int]int{}
		}
		d.transient[p][varbit] = value
		d.mu.Unlock()
	} else {
		p.SetAttribute(dohVarbitAttr(varbit), value)
		p.SetAttribute(dohAttrSaveVersion, 1)
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(varbit, value)
	}
}

// advance moves the stage forward only.
func (d *darknessOfHallowvale) advance(p *game.Player, value int) bool {
	if d.stage(p) >= value {
		return false
	}
	p.SetAttribute(dohAttrSaveVersion, 1)
	d.quest.SetStage(p, value)
	return true
}

func (d *darknessOfHallowvale) replay(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	for _, varbit := range dohSavedVarbits {
		if value := d.get(p, varbit); value != 0 {
			sender.SendVarbit(varbit, value)
		}
	}
	if d.stage(p) >= dohStageComplete {
		sender.SendVarbit(dohVarbitRambleVisible, 1)
	}
}

// impliedVarbits is what live had set by a stage (State unit).
func dohImpliedVarbits(stage int) map[int]int {
	vars := map[int]int{}
	at := func(value, varbit, set int) {
		if stage >= value {
			vars[varbit] = set
		}
	}
	at(dohStageBoatFixed, dohVarbitBoatBroken, 1)
	at(dohStageChuteFixed, dohVarbitChuteBroken, 1)
	at(dohStageBoatRide, dohVarbitBoatBroken, 2)
	at(dohStageBoatRide, dohVarbitSeaBoatVisible, 1)
	at(dohStageWhispered, dohVarbitWallFloorboards, 1)
	at(dohStageLatchUnhooked, dohVarbitPushwall4, 2)
	at(dohStageLatchUnhooked, dohVarbitPushwall6, 2)
	at(dohStageLatchUnhooked, dohVarbitPushwall24, 2)
	at(dohStageLatchUnhooked, dohVarbitTableTrapdoor, 2)
	at(dohStageLatchUnhooked, dohVarbitGhettoDoor, 1)
	at(dohStageLatchUnhooked, dohVarbitLaddertopWall, 2)
	at(dohStageDrezelTalked, dohVarbitBush, 1)
	at(dohStageWerewolvesSeen, dohVarbitBush, 0)
	at(dohStageSafalaanDescribed, dohVarbitSafalaanVisible, 1)
	at(dohStageNorthSketched, dohVarbitSafalaanVisible, 2)
	at(dohStageSariusSaved, dohVarbitSariusVisible, 1)
	at(dohStageSariusTalked, dohVarbitSariusVisible, 0)
	at(dohStageFireplaceOpened, dohVarbitPortrait, 2)
	at(dohStageMessageShown, dohVarbitSketchesGiven, 1)
	at(dohStageMessageShown, dohVarbitSariusMsgGiven, 1)
	at(dohStageTapestrySlashed, dohVarbitTapestry, 1)
	at(dohStageStatueKeyed, dohVarbitStatue, 1)
	for varbit, value := range vars {
		if value == 0 {
			delete(vars, varbit)
		}
	}
	return vars
}

// migrate maps a pre-capture save (old stage numbers and a
// bit field) onto live's stages/varbits, once.
func (d *darknessOfHallowvale) migrate(p *game.Player) {
	if p81Attr(p, dohAttrSaveVersion) >= 1 {
		return
	}
	p.SetAttribute(dohAttrSaveVersion, 1)
	old := d.stage(p)
	bits := p81Attr(p, dohAttrLegacyBits)
	p.SetAttribute(dohAttrLegacyBits, 0)
	if old <= 0 {
		return
	}
	table := [][2]int{
		{10, dohStageStarted}, {20, dohStageBoatFixed}, {30, dohStageChuteFixed},
		{50, dohStageArrived}, {60, dohStageRalIntroduced}, {65, dohStageRouteKnown},
		{70, dohStageLatchUnhooked}, {80, dohStageInHideout}, {90, dohStageVertidaMessage},
		{100, dohStageSentToDrezel}, {110, dohStageDrezelTalked}, {120, dohStageWerewolvesSeen},
		{130, dohStageRunesGiven}, {140, dohStageRoaldRefused}, {160, dohStageBackAtPaterdomus},
		{170, dohStageSentBack}, {190, dohStageSketching}, {200, dohStageSketching},
		{210, dohStageNorthSketched}, {220, dohStageWestSketched}, {240, dohStageSariusTalked},
		{260, dohStageMessageShown}, {280, dohStageStatueKeyed}, {290, dohStageLabOpened},
		{300, dohStageSealedMessage}, {310, dohStageComplete},
	}
	mapped := 0
	for _, pair := range table {
		if old >= pair[0] {
			mapped = pair[1]
		}
	}
	vars := dohImpliedVarbits(mapped)
	legacy := map[int]int{}
	if bits&(1<<0) != 0 {
		legacy[dohVarbitBoatBroken] = 1
	}
	if bits&(1<<1) != 0 {
		legacy[dohVarbitChuteBroken] = 1
	}
	if bits&(1<<2) != 0 {
		legacy[dohVarbitBoatBroken] = 2
		legacy[dohVarbitSeaBoatVisible] = 1
	}
	if bits&(1<<3) != 0 {
		legacy[dohVarbitWallFloorboards] = 1
	}
	if bits&(1<<26) != 0 {
		legacy[dohVarbitPushwall4] = 2
	}
	if bits&(1<<27) != 0 {
		legacy[dohVarbitPushwall6] = 2
	}
	if bits&(1<<28) != 0 {
		legacy[dohVarbitPushwall24] = 2
	}
	if bits&(1<<9) != 0 {
		legacy[dohVarbitGhettoDoor] = 1
	}
	if bits&(1<<13) != 0 {
		legacy[dohVarbitLaddertopWall] = 2
	} else if bits&(1<<12) != 0 {
		legacy[dohVarbitLaddertopWall] = 1
	}
	if bits&(1<<5) != 0 {
		legacy[dohVarbitRunecaseSearched] = 1
	}
	if mapped < dohStageComplete {
		if bits&(1<<4) != 0 {
			legacy[dohVarbitTapestry] = 1
		}
		if bits&(1<<10) != 0 {
			legacy[dohVarbitStatue] = 1
		}
		if portrait := (bits >> 16) & 0b11; portrait != 0 {
			legacy[dohVarbitPortrait] = portrait
		}
	}
	for varbit, value := range legacy {
		vars[varbit] = value
	}
	for varbit, value := range vars {
		if d.get(p, varbit) == 0 {
			p.SetAttribute(dohVarbitAttr(varbit), value)
		}
	}
	if mapped != old {
		d.quest.SetStage(p, mapped)
	}
}

// --- requirements ---

type dohSkillReq struct {
	skill     int
	level     int
	label     string
	boostable bool
}

var dohRequiredSkills = []dohSkillReq{
	{game.SkillConstruction, 5, "Construction", true},
	{game.SkillMining, 20, "Mining", false},
	{game.SkillThieving, 22, "Thieving", true},
	{game.SkillAgility, 26, "Agility", true},
	{game.SkillCrafting, 32, "Crafting", false},
	{game.SkillMagic, 33, "Magic", true},
	{game.SkillStrength, 40, "Strength", false},
}

func (d *darknessOfHallowvale) inAidComplete(p *game.Player) bool {
	return k132aQuestComplete(d.rt, p, "in_aid_of_the_myreque")
}

func (d *darknessOfHallowvale) continuingFromInAid(p *game.Player) bool {
	request := map[string]any{"player": p, "continuing": false}
	d.rt.emitEvent("in-aid-of-the-myreque:continuing", request)
	continuing, _ := request["continuing"].(bool)
	return continuing
}

func (d *darknessOfHallowvale) tasteNeedsVeliafRod(p *game.Player) bool {
	request := map[string]any{"player": p, "needsRod": false}
	d.rt.emitEvent("taste-of-hope:needs-veliaf-rod", request)
	needs, _ := request["needsRod"].(bool)
	return needs
}

func dohSkillLevel(p *game.Player, req dohSkillReq) int {
	if req.boostable {
		return p.Skills().CurrentLevel(req.skill)
	}
	return p.Skills().MaxLevel(req.skill)
}

func (d *darknessOfHallowvale) meetsRequirements(p *game.Player) bool {
	if !d.inAidComplete(p) {
		return false
	}
	for _, req := range dohRequiredSkills {
		if dohSkillLevel(p, req) < req.level {
			return false
		}
	}
	return true
}

func (d *darknessOfHallowvale) requirementsMessage(p *game.Player) {
	if !d.inAidComplete(p) {
		p.SendMessage("You must have completed In Aid of the Myreque to start this quest.")
	}
	for _, req := range dohRequiredSkills {
		if dohSkillLevel(p, req) < req.level {
			p.SendMessage(fmt.Sprintf("You need %d %s to start this quest.", req.level, req.label))
		}
	}
}

// --- small dialogue/box helpers (Common unit) ---

func (d *darknessOfHallowvale) play(p *game.Player, npcID int, variant string) bool {
	return d.rt.startTranscript(p, npcID, dohPage, variant, nil)
}

func dohMesbox(p *game.Player, text string, then func(*game.Player)) {
	builder := game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text))
	if then != nil {
		builder.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() { then(p) })))
	}
	p.GetDialogueManager().StartDialogues(builder)
}

func dohItemBox(p *game.Player, itemID int, text string, then func(*game.Player)) {
	builder := game.NewDialogueChainBuilder().Add(game.NewItemStatementDialogue(0, itemID, text))
	if then != nil {
		builder.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() { then(p) })))
	}
	p.GetDialogueManager().StartDialogues(builder)
}

func dohDoubleBox(p *game.Player, first, second int, text string, then func(*game.Player)) {
	builder := game.NewDialogueChainBuilder().Add(game.NewDoubleItemStatementDialogue(0, first, second, text))
	if then != nil {
		builder.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() { then(p) })))
	}
	p.GetDialogueManager().StartDialogues(builder)
}

func (d *darknessOfHallowvale) confirm(p *game.Player, title string, onYes func(*game.Player)) {
	d.api.SendMultiChatboxPrompt(p, title,
		"Yes.", plugins.PromptCallback(func(player *game.Player, _ int, _ string) { onYes(player) }),
		"No.", plugins.PromptCallback(func(player *game.Player, _ int, _ string) {
			if sender := p81SenderOf(p); sender != nil {
				sender.SendInterfaceRemoval()
			}
		}))
}

func (d *darknessOfHallowvale) later(p *game.Player, ticks int, fn func(*game.Player)) {
	if ticks <= 0 {
		fn(p)
		return
	}
	d.rt.p81Later(p, ticks, func() { fn(p) })
}

func dohSound(p *game.Player, id, delay int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(id, 255, delay)
	}
}

// replaceInSlot swaps an item in its own slot.
func dohReplaceInSlot(p *game.Player, fromID, toID int) bool {
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	for slot := 0; slot < 28; slot++ {
		item := inv.ItemAt(slot)
		if item.ID() == fromID {
			amount := item.Amount()
			if amount < 1 {
				amount = 1
			}
			inv.SetItem(slot, game.NewItem(toID, amount))
			inv.RefreshItems()
			return true
		}
	}
	return false
}

func dohDeleteAll(p *game.Player, itemID int) {
	if p.Inventory() != nil {
		if amount := p.Inventory().GetAmount(itemID); amount > 0 {
			p.Inventory().DeleteNumber(itemID, amount)
		}
	}
}

// --- variant selection ---

func dohName(ctx *plugins.NpcDialogueContext) string {
	if ctx == nil || ctx.Definition == nil {
		return ""
	}
	return ctx.Definition.Name()
}

func (d *darknessOfHallowvale) veliafVariant(p *game.Player) (string, bool) {
	if d.tasteNeedsVeliafRod(p) {
		return "", false
	}
	stage := d.stage(p)
	switch {
	case stage == dohStageNotStarted:
		if !d.inAidComplete(p) {
			return "", false
		}
		return "starting-the-quest-talking-to-veliaf-hurtz", true
	case stage < dohStageArrived:
		return "starting-the-quest-talking-to-veliaf-after-starting-the-quest", true
	case stage < dohStageVertidaMessage:
		return "contact-with-the-sanguinesti-region-talking-to-veliaf-after-meeting-a-vyrewatch", true
	case stage < dohStageSentBack:
		if stage < dohStageMessageDelivered {
			if p81Has(p, dohItemMessage, 1) {
				return "sanguinesti-diplomacy-talking-to-veliaf-hurtz-with-the-message-from-vertida-sefalatis", true
			}
			return "sanguinesti-diplomacy-talking-to-veliaf-hurtz-without-the-message-from-vertida-sefalatis", true
		}
		if stage < dohStageWerewolvesSeen {
			return "misthalin-diplomacy-talking-to-veliaf-hurtz-after-handing-in-the-message", true
		}
		if stage < dohStageBackAtPaterdomus {
			return "misthalin-diplomacy-talking-to-veliaf-hurtz-after-encountering-the-werewolves", true
		}
		return "misthalin-diplomacy-talking-to-veliaf-hurtz-after-talking-to-king-roald", true
	case stage < dohStageSealedMessage:
		if stage >= dohStageSketching {
			return "close-encounters-with-vyre-kind-talking-to-veliaf-hurtz-after-talking-to-safalaan-hallow", true
		}
		return "misthalin-diplomacy-talking-to-veliaf-again-after-being-sent-to-inform-the-sanguinesti-myreque", true
	case stage < dohStageComplete:
		if p81Has(p, dohItemSealedMessage, 1) {
			return "in-search-of-statuesque-evil-talking-to-veliaf-hurtz-with-the-message-from-safalaan-hallow", true
		}
		return "in-search-of-statuesque-evil-talking-to-veliaf-hurtz-without-the-message-from-safalaan-hallow", true
	default:
		return "post-quest-talking-to-veliaf-hurtz-after-finishing-the-quest", true
	}
}

func (d *darknessOfHallowvale) vertidaVariant(p *game.Player) (string, bool) {
	stage := d.stage(p)
	switch {
	case stage >= dohStageInHideout && stage < dohStageSentBack:
		switch {
		case stage < dohStageVertidaMessage:
			return "sanguinesti-diplomacy-talking-to-vertida-sefalatis", true
		case stage < dohStageMessageDelivered:
			if p81Has(p, dohItemMessage, 1) {
				return "sanguinesti-diplomacy-talking-to-vertida-sefalatis-again", true
			}
			return "sanguinesti-diplomacy-talking-to-vertida-again-after-losing-the-message", true
		case stage < dohStageBackAtPaterdomus:
			return "misthalin-diplomacy-talking-to-vertida-sefalatis-after-receiving-new-tasks-from-veliaf-hurtz", true
		default:
			return "misthalin-diplomacy-talking-to-vertida-sefalatis-after-talking-to-king-roald", true
		}
	case stage >= dohStageSentBack && stage < dohStageComplete:
		switch {
		case stage < dohStageSafalaanDescribed:
			return "close-encounters-with-vyre-kind-talking-to-vertida-sefalatis-after-being-sent-to-inform-the-sanguinesti-myreque", true
		case stage < dohStageSketching:
			return "close-encounters-with-vyre-kind-talking-to-vertida-sefalatis-again-after-being-sent-to-meet-safalaan", true
		default:
			return "close-encounters-with-vyre-kind-talking-to-vertida-sefalatis-after-talking-to-safalaan-hallow", true
		}
	}
	return "", false
}

func (d *darknessOfHallowvale) drezelVariant(p *game.Player) (string, bool) {
	stage := d.stage(p)
	if stage < dohStageSentToDrezel || stage >= dohStageComplete {
		return "", false
	}
	switch {
	case stage < dohStageDrezelTalked:
		return "misthalin-diplomacy-talking-to-drezel", true
	case stage < dohStageWerewolvesSeen:
		return "misthalin-diplomacy-talking-to-drezel-again", true
	case stage < dohStageRunesGiven:
		return "misthalin-diplomacy-talking-to-drezel-after-encountering-the-werewolves", true
	case stage < dohStageBackAtPaterdomus:
		return "misthalin-diplomacy-talking-to-drezel-after-encountering-the-werewolves-talking-to-drezel-again", true
	case stage < dohStageSentBack:
		return "misthalin-diplomacy-talking-to-drezel-after-talking-to-king-roald", true
	default:
		return "misthalin-diplomacy-talking-to-drezel-after-being-sent-to-inform-the-sanguinesti-myreque", true
	}
}

func (d *darknessOfHallowvale) roaldVariant(p *game.Player) (string, bool) {
	stage := d.stage(p)
	if stage < dohStageSentToDrezel || stage >= dohStageBackAtPaterdomus {
		return "", false
	}
	switch {
	case stage < dohStageRunesGiven:
		return "misthalin-diplomacy-talking-to-king-roald", true
	case stage < dohStageRoaldRefused:
		return "misthalin-diplomacy-talking-to-king-roald-after-encountering-the-werewolves", true
	default:
		return "misthalin-diplomacy-talking-to-king-roald-again", true
	}
}

func (d *darknessOfHallowvale) safalaanVariant(p *game.Player) (string, bool) {
	stage := d.stage(p)
	switch {
	case stage >= dohStageSafalaanDescribed && stage < dohStageSariusTalked:
		switch {
		case stage < dohStageSketching:
			return "close-encounters-with-vyre-kind-talking-to-safalaan-hallow", true
		case stage < dohStageNorthSketched:
			return "close-encounters-with-vyre-kind-talking-to-safalaan-hallow-again", true
		case stage < dohStageSariusSaved:
			return "close-encounters-with-vyre-kind-talking-to-safalaan-hallow-after-completing-at-least-one-sketch", true
		default:
			return "close-encounters-with-vyre-kind-talking-to-safalaan-hallow-after-being-saved-by-sarius-guile", true
		}
	case stage >= dohStageSariusTalked && stage < dohStageComplete:
		switch {
		case stage >= dohStageSealedMessage:
			if p81Has(p, dohItemSealedMessage, 1) {
				return "in-search-of-statuesque-evil-talking-to-safalaan-hallow-after-receiving-the-sealed-message", true
			}
			return "in-search-of-statuesque-evil-talking-to-safalaan-hallow-after-losing-the-sealed-message", true
		case stage >= dohStageLabOpened:
			if p81Has(p, dohItemHaemalchemy, 1) {
				return "in-search-of-statuesque-evil-talking-to-safalaan-hallow-with-the-haemalchemy-book", true
			}
			return "in-search-of-statuesque-evil-talking-to-safalaan-hallow-after-finding-the-laboratory", true
		case stage >= dohStageMessageShown:
			return "in-search-of-statuesque-evil-talking-to-safalaan-hallow-again-after-showing-him-the-message", true
		case d.get(p, dohVarbitSketchesGiven) == 1:
			if p81Has(p, dohItemSariusMessage, 1) {
				return "in-search-of-statuesque-evil-talking-to-safalaan-hallow-with-the-message", true
			}
			return "in-search-of-statuesque-evil-talking-to-safalaan-hallow-after-handing-in-the-sketches", true
		case d.holdsAllSketches(p):
			return "close-encounters-with-vyre-kind-talking-to-safalaan-hallow-with-all-three-sketches", true
		default:
			return "close-encounters-with-vyre-kind-talking-to-safalaan-hallow-after-completing-at-least-one-sketch", true
		}
	}
	return "", false
}

func (d *darknessOfHallowvale) holdsAllSketches(p *game.Player) bool {
	for _, id := range dohSketches {
		if !p81Has(p, id, 1) {
			return false
		}
	}
	return true
}

func (d *darknessOfHallowvale) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	stage := d.stage(p)
	name := dohName(ctx)
	switch {
	case dohVeliafNPCs[ctx.NpcID]:
		if variant, ok := d.veliafVariant(p); ok {
			return p81Variant(dohPage, variant)
		}
	case ctx.NpcID == dohVertidaNPC || ctx.NpcID == dohVertidaWorld:
		if variant, ok := d.vertidaVariant(p); ok {
			return p81Variant(dohPage, variant)
		}
	case ctx.NpcID == dohDrezelNPC:
		if variant, ok := d.drezelVariant(p); ok {
			return p81Variant(dohPage, variant)
		}
	case dohRoaldNPCs[ctx.NpcID]:
		if variant, ok := d.roaldVariant(p); ok {
			return p81Variant(dohPage, variant)
		}
	case ctx.NpcID == dohAeonisigNPC:
		if d.within(p, dohStageRoaldRefused, dohStageBackAtPaterdomus-1) {
			return p81Variant(dohPage, "misthalin-diplomacy-talking-to-king-roald-again")
		}
	case dohSafalaanNPCs[ctx.NpcID]:
		if variant, ok := d.safalaanVariant(p); ok {
			return p81Variant(dohPage, variant)
		}
	case ctx.NpcID == dohRalNPC || ctx.NpcID == dohRalWorld:
		if stage < dohStageArrived || stage >= dohStageComplete {
			return nil
		}
		switch {
		case stage < dohStageRouteKnown:
			return p81Variant(dohPage, "contact-with-the-sanguinesti-region-talking-to-old-man-ral")
		case stage >= dohStageSketching && d.get(p, dohVarbitSketchesGiven) == 0:
			return p81Variant(dohPage, "close-encounters-with-vyre-kind-talking-to-old-man-ral-after-talking-to-safalaan-hallow")
		default:
			return p81Variant("Old Man Ral", "standard-dialogue-after-darkness-of-hallowvale")
		}
	case ctx.NpcID == dohCitizenNPC || name == "Meiyerditch citizen":
		if stage < dohStageArrived || stage >= dohStageComplete || !dohGhettoZone.contains(p.Location()) {
			return nil
		}
		if stage >= dohStageRalIntroduced {
			return p81Variant("Meiyerditch citizen", "standard-dialogue-after-darkness-of-hallowvale-meiyerditch")
		}
		return p81Variant(dohPage, "contact-with-the-sanguinesti-region-talking-to-a-meiyerditch-citizen")
	case name == "Child" && dohGhettoZone.contains(p.Location()):
		if stage >= dohStageArrived && stage < dohStageComplete {
			return p81Variant(dohPage, "contact-with-the-sanguinesti-region-talking-to-a-child")
		}
	case name == "Vyrewatch" && dohGhettoZone.contains(p.Location()):
		return d.vyrewatchVariant(p)
	case (ctx.NpcID == 3690 || ctx.NpcID == 3691) && dohMineZone.contains(p.Location()):
		return p81Variant("Vampyre Juvinate (Meiyerditch mine)", "standard-dialogue")
	}
	return nil
}

func (d *darknessOfHallowvale) vyrewatchVariant(p *game.Player) *plugins.NpcDialogueVariantChoice {
	stage := d.stage(p)
	if stage < dohStageArrived {
		return nil
	}
	if d.get(p, dohVarbitVampHassle) != 0 {
		return nil
	}
	if stage < dohStageInHideout {
		return p81Variant(dohPage, "contact-with-the-sanguinesti-region-talking-to-a-vyrewatch")
	}
	if stage < dohStageComplete {
		return p81Variant("Vyrewatch", "standard-dialogue-after-darkness-of-hallowvale-in-meiyerditch-when-spoken-to")
	}
	return nil
}

// --- conditions ---

func (d *darknessOfHallowvale) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "5iTY3c": // continuing from In Aid of the Myreque
		if !d.inAidComplete(p) {
			return p81Answer(false)
		}
		return p81Answer(d.continuingFromInAid(p))
	case "Ao7Gq6": // coming back to Veliaf
		if !d.inAidComplete(p) {
			return p81Answer(false)
		}
		return p81Answer(!d.continuingFromInAid(p))
	case "4QWhCs": // Vertida: still has the message
		return p81Answer(p81Has(p, dohItemMessage, 1))
	case "SfVPkx": // Vertida: lost the message
		return p81Answer(!p81Has(p, dohItemMessage, 1))
	case "CuTiaH": // Ral: a citizen sent the player
		return p81Answer(d.stage(p) >= dohStageRalIntroduced)
	case "1VQDP4": // Veliaf: tome lost
		return p81Answer(d.tomeLost(p))
	case "5Ts7kd": // Ral papyrus: short
		return p81Answer(d.papyrusAndSketches(p) < 3)
	case "zcyKoD": // Ral papyrus: enough
		return p81Answer(d.papyrusAndSketches(p) >= 3)
	}
	return nil
}

func (d *darknessOfHallowvale) papyrusAndSketches(p *game.Player) int {
	count := 0
	if p.Inventory() != nil {
		count = p.Inventory().GetAmount(dohItemPapyrus)
	}
	for _, id := range dohSketches {
		if p81Has(p, id, 1) {
			count++
		}
	}
	return count
}

// --- start hook ---

func (d *darknessOfHallowvale) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event.Player == nil || event.Hook != "quest:darkness-of-hallowvale:start" {
		return
	}
	p := event.Player
	if d.stage(p) != dohStageNotStarted || d.meetsRequirements(p) {
		return
	}
	event.End = true
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
	d.requirementsMessage(p)
}

// --- lines ---

func (d *darknessOfHallowvale) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	text := event.Text
	stage := d.stage(p)
	switch {
	case dohVeliafNPCs[event.NPCID] &&
		strings.HasPrefix(text, "Once you're in, try and establish contact with the Myreque there."):
		if stage == dohStageNotStarted && d.inAidComplete(p) {
			previous := event.After
			event.After = func() {
				if previous != nil {
					previous()
				}
				if d.advance(p, dohStageStarted) {
					p.SendMessage("You have started the Darkness of Hallowvale quest.")
				}
			}
		}
	case strings.HasPrefix(text, "What do you want me to do?") ||
		strings.HasPrefix(text, "Hey there. What should I do now?"):
		if stage == dohStageMessageDelivered {
			event.After = func() { d.advance(p, dohStageSentToDrezel) }
		}
	case strings.HasPrefix(text, "What should we do now? There must be someone else"):
		if stage == dohStageBackAtPaterdomus {
			event.After = func() { d.advance(p, dohStageSentBack) }
		}
	case strings.HasPrefix(text, "Ivan mentioned that he heard some strange noises"):
		if stage == dohStageSentToDrezel {
			event.Before = func() {
				d.advance(p, dohStageDrezelTalked)
				d.set(p, dohVarbitBush, 1)
			}
		}
	case strings.HasPrefix(text, "I am sorry, but Aeonisig is my advisor"):
		if stage == dohStageRunesGiven {
			event.After = func() { d.advance(p, dohStageRoaldRefused) }
		}
	case strings.HasPrefix(text, "Well then, I must try to do something to satisfy you"):
		if stage == dohStageRoaldRefused {
			event.After = func() { d.advance(p, dohStageRoaldTeleport) }
		}
	case text == "Yes... but I really can't talk about them.":
		if stage == dohStageArrived {
			event.After = func() { d.advance(p, dohStageWhispered) }
		}
	case strings.HasPrefix(text, "I understand, but you may not like what you find."):
		if stage == dohStageWhispered {
			event.Before = func() { d.advance(p, dohStageInsisted) }
		}
	case strings.HasPrefix(text, "Hmph. Myreque, eh?"):
		if stage >= dohStageRalIntroduced && stage < dohStageRouteKnown {
			event.Before = func() { d.advance(p, dohStageRouteKnown) }
		}
	case strings.HasPrefix(text, "He's very distinctive."):
		if stage == dohStageSentBack {
			event.Before = func() {
				if d.advance(p, dohStageSafalaanDescribed) {
					d.set(p, dohVarbitSafalaanVisible, 1)
				}
			}
		}
	case strings.HasPrefix(text, "Ah, Veliaf! Myreque prevail!"):
		if stage == dohStageSafalaanDescribed {
			event.Before = func() { d.advance(p, dohStageSafalaanMet) }
		}
	case strings.HasPrefix(text, "Good luck, my friend."):
		if stage == dohStageSafalaanMet {
			event.Before = func() {
				if d.advance(p, dohStageSketching) {
					p81Grant(p, dohItemCharcoal)
					for i := 0; i < 3; i++ {
						p81Give(p, dohItemPapyrus, 1)
					}
				}
			}
		}
	case strings.HasPrefix(text, "Ha! So we meet again"):
		if stage == dohStageWestSketched {
			event.Before = func() { d.advance(p, dohStageVanstromAttacks) }
		}
	case strings.HasPrefix(text, "I take no orders from food sacks"):
		if stage == dohStageVanstromAttacks {
			event.Before = func() {
				if d.advance(p, dohStageSariusSaved) {
					d.set(p, dohVarbitSariusVisible, 1)
				}
			}
		}
	case strings.HasPrefix(text, "And now be away"):
		if stage == dohStageSariusSaved {
			event.Before = func() {
				d.advance(p, dohStageSariusTalked)
				d.set(p, dohVarbitSariusVisible, 0)
			}
		}
	}
}

// --- choices ---

func (d *darknessOfHallowvale) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	if d.stage(p) == dohStageInsisted &&
		(event.Option == "Can you introduce me to Old Man Ral?" ||
			event.Option == "How can Old Man Ral help me?") {
		d.advance(p, dohStageRalIntroduced)
	}
}

// --- menus: hide Roald's teleport offer before it is made ---

func (d *darknessOfHallowvale) handleMenu(payload any) {
	event, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	if d.stage(p) >= dohStageRoaldTeleport || !d.within(p, dohStageRoaldRefused, dohStageRoaldTeleport) {
		return
	}
	kept := event.Options[:0]
	for _, option := range event.Options {
		if option.Text != "Does your offer of a teleport still stand?" {
			kept = append(kept, option)
		}
	}
	event.Options = kept
}

// --- dialogue action/message steps ---

func (d *darknessOfHallowvale) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	stage := d.stage(p)
	switch event.StepID {
	// Errands: Vertida's message.
	case "V3ECPh", "5sp21e", "QVrbhO", "JmwM4H":
		if !d.within(p, dohStageInHideout, dohStageVertidaMessage) {
			return
		}
		p81Grant(p, dohItemMessage)
		d.advance(p, dohStageVertidaMessage)
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Items: []int{dohItemMessage}}
	case "2nbZ9m", "ZsS1Zs": // receive actions
		event.Handled = true
	case "ctOdo7": // hand message to Veliaf
		if stage != dohStageVertidaMessage {
			return
		}
		event.Handled = true
		if !p81Has(p, dohItemMessage, 1) {
			event.End = true
			return
		}
		dohDeleteAll(p, dohItemMessage)
		d.advance(p, dohStageMessageDelivered)
		event.Box = &game.NpcDialogueBox{Items: []int{dohItemMessage}}
	case "CvqNxO": // Drezel's runes
		if stage != dohStageWerewolvesSeen {
			return
		}
		event.Handled = true
		runes := [][2]int{{dohItemLawRune, 1}, {dohItemAirRune, 3}, {dohItemFireRune, 1}}
		slots := 0
		for _, rune := range runes {
			if !p81Has(p, rune[0], 1) {
				slots++
			}
		}
		if p81FreeSlots(p) < slots {
			p.SendMessage("You don't have enough inventory space.")
			event.End = true
			return
		}
		for _, rune := range runes {
			p81Give(p, rune[0], rune[1])
		}
		d.advance(p, dohStageRunesGiven)
		event.Box = &game.NpcDialogueBox{Items: []int{dohItemLawRune, dohItemAirRune}}
	case "oTtrXk", "x6Upep", "T1AXPq": // bush scene steps (simplified)
		event.Handled = true
		if event.StepID == "T1AXPq" && stage == dohStageDrezelTalked {
			d.set(p, dohVarbitBush, 0)
			d.advance(p, dohStageWerewolvesSeen)
		}
	case "K65B9f": // Roald teleport offer message
		if stage != dohStageRoaldTeleport {
			return
		}
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Statement: true}
		d.teleother(p)
	case "BuUg-I": // Aeonisig cast
		if stage != dohStageRoaldTeleport {
			return
		}
		event.Handled = true
		d.teleother(p)
	case "JESHYF":
		event.Handled = true
	case "hc5XiM":
		event.Box = &game.NpcDialogueBox{Statement: true}
	// Sketches.
	case "mn0688": // Vertida leads you through the ghetto
		if !d.within(p, dohStageSentBack, dohStageSketching-1) {
			return
		}
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Statement: true}
		d.later(p, 2, func(p *game.Player) { p81Move(p, dohLeadLanding) })
	case "lTNaN8":
		event.Handled = true
	case "_bUtsy": // rocks moved
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Statement: true}
		p.SetAttribute(dohAttrRocksSearched, 1)
	case "UUhUYv": // Ral gives papyrus
		event.Handled = true
		short := 3 - d.papyrusAndSketches(p)
		for i := 0; i < short; i++ {
			p81Give(p, dohItemPapyrus, 1)
		}
	case "stfs9v": // north sketch received
		event.Handled = true
		if d.makeSketch(p, dohItemSketch1) && d.advance(p, dohStageNorthSketched) {
			d.set(p, dohVarbitSafalaanVisible, 2)
		}
	case "9HmeKD": // west sketch received
		event.Handled = true
		if d.makeSketch(p, dohItemSketch2) {
			d.advance(p, dohStageWestSketched)
		}
	case "IxTC2L": // south sketch received (after Sarius)
		event.Handled = true
		d.makeSketch(p, dohItemSketch3)
	// Lab hand-ins.
	case "1Dbdsx": // give sketches to Safalaan
		if !d.within(p, dohStageSariusTalked, dohStageFireplaceOpened) ||
			!d.holdsAllSketches(p) || d.get(p, dohVarbitSketchesGiven) == 1 {
			event.End = true
			return
		}
		for _, id := range dohSketches {
			dohDeleteAll(p, id)
		}
		d.set(p, dohVarbitSketchesGiven, 1)
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Items: []int{dohItemSketch1, dohItemSketch2}}
	case "fKY8Zv": // show Sarius' message
		if !p81Has(p, dohItemSariusMessage, 1) ||
			!d.within(p, dohStageFireplaceOpened, dohStageMessageShown) {
			event.End = true
			return
		}
		d.set(p, dohVarbitSariusMsgGiven, 1)
		d.advance(p, dohStageMessageShown)
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Items: []int{dohItemSariusMessage}}
	case "wL973V":
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Items: []int{dohItemSariusMessage}}
	case "Rqdnge": // show haemalchemy book
		if !p81Has(p, dohItemHaemalchemy, 1) || stage != dohStageLabOpened {
			event.End = true
			return
		}
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Items: []int{dohItemHaemalchemy}}
	case "MTZPyb": // sealed message replaces the book
		if stage != dohStageLabOpened || !dohReplaceInSlot(p, dohItemHaemalchemy, dohItemSealedMessage) {
			event.End = true
			return
		}
		d.advance(p, dohStageSealedMessage)
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Items: []int{dohItemSealedMessage}}
	case "nvMPrA": // reissue a lost sealed message
		if stage != dohStageSealedMessage {
			return
		}
		p81Grant(p, dohItemSealedMessage)
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Items: []int{dohItemSealedMessage}}
	case "Yop1nq": // show sealed message to Veliaf
		if !p81Has(p, dohItemSealedMessage, 1) || stage >= dohStageComplete {
			event.End = true
			return
		}
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Items: []int{dohItemSealedMessage}}
	case "xIJysR": // completion continue
		event.Handled = true
		event.End = true
		if stage != dohStageSealedMessage || !dohReplaceInSlot(p, dohItemSealedMessage, dohTomes[0]) {
			return
		}
		dohDeleteAll(p, dohItemSealedMessage)
		d.quest.Complete(p, CompleteOptions{})
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(dohVarbitRambleVisible, 1)
		}
	case "DnjVLC": // Veliaf replaces a lost tome
		event.Handled = true
		if stage >= dohStageComplete && d.tomeLost(p) {
			p81Give(p, dohTomes[d.tomeChaptersRead(p)], 1)
		}
	case "3RdQ7u", "3QAxxe", "lzpy1g":
		event.Handled = true
	// Hassle outcomes (simplified: no roaming encounter).
	case "2J_8qM", "3Cyzux", "PYNX6n": // blood tithe
		event.Handled = true
		d.bloodTithe(p)
	case "Ya3STt", "Dr5U5z": // sent to the mines
		event.Handled = true
		d.sendToMines(p)
	case "alkZUD": // tithe option marker
		event.Handled = true
	}
}

func (d *darknessOfHallowvale) teleother(p *game.Player) {
	d.later(p, 3, func(p *game.Player) {
		p81Move(p, dohTeleportLanding)
		d.advance(p, dohStageBackAtPaterdomus)
	})
}

func (d *darknessOfHallowvale) bloodTithe(p *game.Player) {
	// Wiki: the vyrewatch damages you for 6 Hitpoints.
	if p.Skills() != nil {
		current := p.Skills().CurrentLevel(game.SkillHitpoints)
		if current > 6 {
			p.Skills().SetCurrentLevel(game.SkillHitpoints, current-6, true)
		}
	}
	d.set(p, dohVarbitVampHassle, 0)
}

func (d *darknessOfHallowvale) sendToMines(p *game.Player) {
	d.set(p, dohVarbitMinePunished, 1)
	d.set(p, dohVarbitMineCart, 0)
	d.set(p, dohVarbitVampHassle, 0)
	p81Move(p, game.Location{X: 2391, Y: 4620, Z: 2}) // mine arrival
}

var dohMineZone = k132aZone{minX: 2368, maxX: 2407, minY: 4600, maxY: 4655, levels: []int{2}}

const (
	dohItemDaeyaltOre    = 9632
	dohItemBronzePickaxe = 1265
	dohObjMineCart       = 18119
	dohCartCapacity      = 15
)

var dohMineCartForms = map[int]bool{18119: true, 17966: true, 17967: true, 17968: true, 17969: true}

// --- boat ---

func (d *darknessOfHallowvale) nailsHeld(p *game.Player) int {
	total := 0
	if p.Inventory() != nil {
		for _, id := range dohNails {
			total += p.Inventory().GetAmount(id)
		}
	}
	return total
}

func (d *darknessOfHallowvale) hasRepairTools(p *game.Player) bool {
	return p81Has(p, dohItemHammer, 1) && p81Has(p, dohItemPlank, 1) &&
		d.nailsHeld(p) >= dohNailsPerRepair
}

func (d *darknessOfHallowvale) takeNails(p *game.Player) int {
	remaining := dohNailsPerRepair
	first := dohNails[0]
	for _, id := range dohNails {
		if remaining <= 0 {
			break
		}
		have := 0
		if p.Inventory() != nil {
			have = p.Inventory().GetAmount(id)
		}
		take := have
		if take > remaining {
			take = remaining
		}
		if take <= 0 {
			continue
		}
		p81Delete(p, id, take)
		remaining -= take
		if remaining == dohNailsPerRepair-take {
			first = id
		}
	}
	return first
}

type dohRepair struct {
	varbit  int
	from    int
	stage   int
	variant string
	prompt  string
}

var (
	dohBoatRepair = dohRepair{
		varbit: dohVarbitBoatBroken, from: dohStageStarted, stage: dohStageBoatFixed,
		variant: "boat-repairs-inspecting-the-boat-after-starting-the-quest", prompt: "Fix the boat?",
	}
	dohChuteRepair = dohRepair{
		varbit: dohVarbitChuteBroken, from: dohStageBoatFixed, stage: dohStageChuteFixed,
		variant: "boat-repairs-inspecting-the-boat-chute-after-fixing-the-boat", prompt: "Fix the boat chute?",
	}
)

// inspectForRepair plays the inspect variant; its choice
// steps are answered by the repair confirm below. The
// transcript's own yes/no is replaced by a prompt so the
// repair can run (upstream: mesbox + confirm).
func (d *darknessOfHallowvale) inspectForRepair(p *game.Player, job dohRepair) {
	d.play(p, dohVeliafNPCsFirst(), job.variant)
	d.confirm(p, job.prompt, func(p *game.Player) { d.repair(p, job) })
}

func dohVeliafNPCsFirst() int { return 9489 }

func (d *darknessOfHallowvale) repair(p *game.Player, job dohRepair) {
	if d.stage(p) < job.from || d.get(p, job.varbit) != 0 {
		return
	}
	if !d.hasRepairTools(p) {
		d.play(p, dohVeliafNPCsFirst(), job.variant)
		return
	}
	p.PerformAnimation(827, 0)
	d.later(p, 4, func(p *game.Player) {
		if d.get(p, job.varbit) != 0 || !d.hasRepairTools(p) {
			return
		}
		d.set(p, job.varbit, 1)
		d.advance(p, job.stage)
		p81Delete(p, dohItemPlank, 1)
		nails := d.takeNails(p)
		dohDoubleBox(p, dohItemPlank, nails, "You repair the boat.", nil)
	})
}

func (d *darknessOfHallowvale) clickBoat(p *game.Player) bool {
	boat := d.get(p, dohVarbitBoatBroken)
	if boat >= 2 {
		return false
	}
	if boat == 0 {
		if d.stage(p) < dohStageStarted {
			d.play(p, dohVeliafNPCsFirst(), "boat-repairs-inspecting-the-boat-before-starting-the-quest")
		} else {
			d.inspectForRepair(p, dohBoatRepair)
		}
		return true
	}
	if d.get(p, dohVarbitChuteBroken) != 1 {
		d.play(p, dohVeliafNPCsFirst(), "boat-repairs-pushing-the-fixed-boat-before-fixing-the-chute")
		return true
	}
	// Push (cutscene simplified): boat into the water.
	d.set(p, dohVarbitSeaBoatVisible, 1)
	d.set(p, dohVarbitBoatBroken, 2)
	return true
}

func (d *darknessOfHallowvale) clickChute(p *game.Player) bool {
	if d.get(p, dohVarbitChuteBroken) == 1 {
		return false
	}
	if d.get(p, dohVarbitBoatBroken) == 0 {
		d.play(p, dohVeliafNPCsFirst(), "boat-repairs-inspecting-the-boat-chute")
	} else {
		d.inspectForRepair(p, dohChuteRepair)
	}
	return true
}

func (d *darknessOfHallowvale) boardBoat(p *game.Player) bool {
	if d.get(p, dohVarbitSeaBoatVisible) != 1 {
		return false
	}
	stage := d.stage(p)
	if stage >= dohStageComplete {
		// Sins of the Father ferries own the dock once done;
		// unported, so the trip stays available (upstream).
		p81Move(p, dohDockTile)
		return true
	}
	if stage < dohStageArrived {
		d.advance(p, dohStageBoatRide)
		d.play(p, dohVeliafNPCsFirst(), "contact-with-the-sanguinesti-region-boarding-the-boat")
	}
	p81Move(p, dohDockTile)
	return true
}

// --- object interactions ---

func (d *darknessOfHallowvale) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	stage := d.stage(p)
	claim := func() { event.Handled = true }
	switch event.ObjectID {
	case dohObjBoatMulti, dohObjBoatBroken, dohObjBoatFixed:
		if d.clickBoat(p) {
			claim()
		}
	case dohObjChuteMulti, dohObjChuteBroken:
		if d.clickChute(p) {
			claim()
		}
	case dohObjSeaBoatMulti, dohObjSeaBoat:
		if d.boardBoat(p) {
			claim()
		}
	case dohObjJumpRock:
		if stage < dohStageComplete && p.Location() == dohDockTile {
			claim()
			p.PerformAnimation(769, 0)
			dohSound(p, 2461, 10)
			p81Move(p, dohDockRockTile)
			d.later(p, 2, func(p *game.Player) {
				if d.stage(p) == dohStageBoatRide {
					d.advance(p, dohStageArrived)
				}
			})
		}
	case dohObjClimbUpRock:
		if p.Location() == dohDockRockTile {
			claim()
			p81Move(p, dohWallTopTile)
		}
	case dohObjClimbDownRock:
		if p.Location() == dohWallTopTile {
			claim()
			p81Move(p, dohDockRockTile)
		}
	case dohObjFloorboards:
		if d.get(p, dohVarbitWallFloorboards) == 0 {
			claim()
			d.play(p, dohCitizenNPC, "contact-with-the-sanguinesti-region-entering-the-wall")
			d.confirm(p, "Kick the floorboards?", func(p *game.Player) {
				p.PerformAnimation(4750, 0)
				dohSound(p, 1716, 0)
				d.later(p, 2, func(p *game.Player) {
					d.set(p, dohVarbitWallFloorboards, 1)
					p.SendMessage("You kick the floorboards; they crack and eventually fall down.")
				})
			})
		} else {
			claim()
			p.PerformAnimation(827, 0)
			d.later(p, 1, func(p *game.Player) { p81Move(p, dohUnderBoardsTile) })
		}
	case dohObjUnderboards:
		if d.get(p, dohVarbitWallFloorboards) == 1 {
			claim()
			p.PerformAnimation(828, 0)
			d.later(p, 1, func(p *game.Player) { p81Move(p, dohOnBoardsTile) })
		}
	case dohObjBrokenStairsUp, dohObjBrokenStairsDn:
		claim()
		d.play(p, dohRalNPC, "keys-to-the-myreque-attempting-to-climb-the-broken-stairs-in-old-man-ral-s-house")
	case dohObjTable, dohObjTable2:
		if !d.mayUseRoute(p, false) {
			claim()
			return
		}
		switch d.get(p, dohVarbitTableTrapdoor) {
		case 0:
			claim()
			p.PerformAnimation(832, 0)
			d.later(p, 2, func(p *game.Player) {
				d.set(p, dohVarbitTableTrapdoor, 1)
				d.play(p, dohCitizenNPC, "keys-to-the-myreque-opening-the-tunnel-north-west-of-old-man-ral-s-house-searching-the-table")
			})
		case 1:
			claim()
			p.PerformAnimation(827, 0)
			d.later(p, 2, func(p *game.Player) {
				d.set(p, dohVarbitTableTrapdoor, 2)
				dohSound(p, 91, 0)
				d.play(p, dohCitizenNPC, "keys-to-the-myreque-opening-the-tunnel-north-west-of-old-man-ral-s-house-opening-the-trapdoor-table")
			})
		}
	case dohObjPots:
		if stage < dohStageRouteKnown {
			return
		}
		claim()
		p.PerformAnimation(827, 0)
		dohSound(p, 1720, 0)
		d.play(p, dohCitizenNPC, "keys-to-the-myreque-opening-the-locked-door-in-the-house-north-of-old-man-ral-searching-the-pots")
		if d.get(p, dohVarbitGhettoDoor) == 0 && !p81Has(p, dohItemDoorKey, 1) && p81FreeSlots(p) > 0 {
			d.later(p, 2, func(p *game.Player) {
				if d.get(p, dohVarbitGhettoDoor) == 0 && !p81Has(p, dohItemDoorKey, 1) && p81FreeSlots(p) > 0 {
					p81Give(p, dohItemDoorKey, 1)
				}
			})
		}
	case dohObjLockedDoor:
		claim()
		d.lockedDoor(p)
	case dohObjLadderWall:
		if stage < dohStageRouteKnown {
			return
		}
		claim()
		d.play(p, dohCitizenNPC, "keys-to-the-myreque-repairing-the-ladder-in-the-house-north-west-of-ver-sinhaza-searching-the-wall-with-a-ladder-on-it-upstairs")
		if d.get(p, dohVarbitLaddertopWall) == 0 && p81FreeSlots(p) > 0 {
			d.set(p, dohVarbitLaddertopWall, 1)
			p.PerformAnimation(832, 0)
			p81Give(p, dohItemLadderTop, 1)
		}
	case dohObjLadderFloor:
		if stage < dohStageRouteKnown {
			return
		}
		claim()
		if d.get(p, dohVarbitLaddertopWall) == 2 {
			p.SendMessage("You climb down the ladder.")
			p81Move(p, dohFixedLadderTile)
			return
		}
		if !p81Has(p, dohItemLadderTop, 1) {
			d.play(p, dohCitizenNPC, "keys-to-the-myreque-repairing-the-ladder-in-the-house-north-west-of-ver-sinhaza-searching-the-broken-ladder")
			return
		}
		p.PerformAnimation(827, 0)
		dohSound(p, 2107, 0)
		d.later(p, 1, func(p *game.Player) {
			if !p81Has(p, dohItemLadderTop, 1) {
				return
			}
			p81Delete(p, dohItemLadderTop, 1)
			d.set(p, dohVarbitLaddertopWall, 2)
			d.play(p, dohCitizenNPC, "keys-to-the-myreque-repairing-the-ladder-in-the-house-north-west-of-ver-sinhaza-searching-the-broken-ladder-while-holding-a-ladder-top")
		})
	case dohObjHideoutWall:
		claim()
		if stage < dohStageLatchUnhooked {
			d.play(p, dohCitizenNPC, "keys-to-the-myreque-gaining-access-to-the-sanguinesti-myreque-hideout-attempting-to-push-the-wall-guarding-the-hideout")
			return
		}
		p.SendMessage("You push the door to one side.")
		dohSound(p, 62, 0)
		// Step through to the other side.
		loc := p.Location()
		if loc.Y >= 3253 {
			p81Move(p, game.Location{X: 3640, Y: 3252, Z: 0})
		} else {
			p81Move(p, game.Location{X: 3640, Y: 3253, Z: 0})
		}
	case dohObjSymbol:
		if stage < dohStageLatchUnhooked {
			return
		}
		claim()
		p.PerformAnimation(832, 0)
		dohSound(p, 1714, 0)
		d.later(p, 1, func(p *game.Player) {
			p.SendMessage("You push the symbol in... You hear a click.")
			d.set(p, dohVarbitHideoutTrapdoor, 1)
		})
	case dohObjRug:
		switch d.get(p, dohVarbitHideoutTrapdoor) {
		case 1:
			claim()
			d.later(p, 1, func(p *game.Player) {
				if d.get(p, dohVarbitHideoutTrapdoor) != 1 {
					return
				}
				p.SendMessage("You open the secret trapdoor.")
				d.set(p, dohVarbitHideoutTrapdoor, 2)
				dohSound(p, 91, 0)
			})
		case 2:
			claim()
			if strings.Contains(strings.ToLower(event.Option), "close") {
				d.set(p, dohVarbitHideoutTrapdoor, 1)
				return
			}
			p.SendMessage("You climb down through the trapdoor.")
			p.PerformAnimation(827, 0)
			d.later(p, 3, func(p *game.Player) {
				d.advance(p, dohStageInHideout)
				d.set(p, dohVarbitHideoutTrapdoor, 1)
				p81Move(p, dohHideoutTile)
				dohSound(p, 1952, 0)
			})
			d.later(p, 13, func(p *game.Player) { d.set(p, dohVarbitHideoutTrapdoor, 0) })
		}
	case dohObjHideoutLadder:
		claim()
		d.set(p, dohVarbitHideoutTrapdoor, 2)
		p.PerformAnimation(828, 0)
		d.later(p, 4, func(p *game.Player) {
			p81Move(p, dohHideoutSurface)
			p.SendMessage("You climb up the ladder.")
			dohSound(p, 1956, 0)
		})
		d.later(p, 17, func(p *game.Player) { d.set(p, dohVarbitHideoutTrapdoor, 0) })
	case dohObjShortcutDoor:
		if stage < dohStageComplete {
			claim()
			d.play(p, dohCitizenNPC, "keys-to-the-myreque-attempting-to-open-the-door-with-a-shortcut-key-symbol-on-it")
			dohSound(p, 2402, 0)
		}
	case dohObjPapyrusCrates:
		claim()
		if p81FreeSlots(p) <= 0 {
			p.SendMessage("You don't have enough inventory space.")
			return
		}
		p.PerformAnimation(832, 0)
		p81Give(p, dohItemPapyrus, 1)
		p.SendMessage("You find some papyrus.")
	case dohObjBush, dohObjBushSearch:
		if stage == dohStageDrezelTalked && d.get(p, dohVarbitBush) == 1 {
			claim()
			d.play(p, dohDrezelNPC, "misthalin-diplomacy-searching-the-bush-outside-paterdomus-temple")
			// Scene simplified: the depart step also lands here
			// if the transcript's action steps do not fire.
			d.later(p, 10, func(p *game.Player) {
				if d.stage(p) == dohStageDrezelTalked {
					d.set(p, dohVarbitBush, 0)
					d.advance(p, dohStageWerewolvesSeen)
				}
			})
		}
	case dohObjRockySurface:
		if stage >= dohStageSentBack {
			claim()
			d.later(p, 1, func(p *game.Player) {
				d.play(p, 3775, "close-encounters-with-vyre-kind-starting-the-route-to-the-walls-of-castle-drakan-searching-the-rocky-surface-with-vertida-s-advise")
			})
		}
	case dohObjBarricade:
		if stage < dohStageSentBack {
			return
		}
		claim()
		northSide := p.Location().Y >= 3215
		if !northSide && p81Attr(p, dohAttrRocksSearched) == 0 {
			d.play(p, 3775, "close-encounters-with-vyre-kind-starting-the-route-to-the-walls-of-castle-drakan-attempting-to-open-the-barricade-with-vertida-s-advise")
			return
		}
		dohSound(p, 62, 0)
		if northSide {
			p81Move(p, game.Location{X: 3589, Y: 3214, Z: 0})
		} else {
			p81Move(p, game.Location{X: 3589, Y: 3215, Z: 0})
		}
	case dohObjWallUp:
		claim()
		p.PerformAnimation(828, 0)
		d.later(p, 1, func(p *game.Player) { p81Move(p, dohDrakanWallTop) })
	case dohObjWallDown:
		claim()
		p.PerformAnimation(827, 0)
		d.later(p, 1, func(p *game.Player) { p81Move(p, dohDrakanWallFoot) })
	case dohObjFireplace:
		if stage >= dohStageSariusTalked {
			claim()
			opened := stage >= dohStageFireplaceOpened || p81Has(p, dohItemSariusMessage, 1)
			variant := "in-search-of-statuesque-evil-obtaining-the-message-left-by-sarius-guile-looking-at-the-fireplace-across-from-the-portrait"
			if opened {
				variant = "in-search-of-statuesque-evil-obtaining-the-message-left-by-sarius-guile-looking-at-the-fireplace-while-having-the-message"
			}
			d.play(p, 3775, variant)
		}
	case dohObjPortrait:
		claim()
		d.inspectPortrait(p)
	case dohObjTapestry:
		if d.get(p, dohVarbitTapestry) == 1 {
			claim()
			if p.Location().Y >= dohTapestryInside.Y {
				p81Move(p, dohTapestryTile)
			} else {
				p81Move(p, dohTapestryInside)
			}
		}
	case dohObjStatue:
		claim()
		if d.get(p, dohVarbitStatue) == 1 {
			d.play(p, 3775, "in-search-of-statuesque-evil-gaining-access-to-the-meiyerditch-laboratories-inspecting-the-vampyre-statue-after-placing-the-key")
		} else {
			d.play(p, 3775, "in-search-of-statuesque-evil-gaining-access-to-the-meiyerditch-laboratories-inspecting-the-vampyre-statue")
		}
	case dohObjLabDoor:
		claim()
		d.openLabDoor(p)
	case dohObjLabStairsDown:
		claim()
		p.PerformAnimation(827, 0)
		dohSound(p, 1952, 10)
		d.later(p, 4, func(p *game.Player) { p81Move(p, dohLabLanding) })
	case dohObjLabStairsUp:
		claim()
		p.PerformAnimation(828, 0)
		dohSound(p, 1956, 10)
		d.later(p, 4, func(p *game.Player) { p81Move(p, dohLabSurface) })
	case dohObjRuneCase:
		claim()
		d.searchRuneCase(p)
	default:
		if dohMineCartForms[event.ObjectID] && dohMineZone.contains(p.Location()) {
			claim()
			d.useCart(p)
		}
	}
}

// mayUseRoute gates route obstacles: Ral's directions first,
// then the unboostable 25 Agility.
func (d *darknessOfHallowvale) mayUseRoute(p *game.Player, agility bool) bool {
	if d.stage(p) < dohStageRouteKnown {
		d.play(p, dohCitizenNPC, "contact-with-the-sanguinesti-region-attempting-to-start-the-route-to-the-sanguinesti-myreque-hideout")
		return false
	}
	if agility && p.Skills().MaxLevel(game.SkillAgility) < 25 {
		p.SendMessage("You need an Agility level of at least 25 to attempt this.")
		return false
	}
	return true
}

func (d *darknessOfHallowvale) lockedDoor(p *game.Player) {
	if d.get(p, dohVarbitGhettoDoor) == 1 {
		d.swingDoor(p)
		return
	}
	p.SendMessage("The door seems to be locked.")
	if !p81Has(p, dohItemDoorKey, 1) {
		return
	}
	d.set(p, dohVarbitGhettoDoor, 1)
	p81Delete(p, dohItemDoorKey, 1)
	dohSound(p, 2402, 0)
	dohSound(p, 2419, 0)
	d.play(p, dohCitizenNPC, "keys-to-the-myreque-opening-the-locked-door-in-the-house-north-of-old-man-ral-unlocking-the-door")
	d.swingDoor(p)
}

func (d *darknessOfHallowvale) swingDoor(p *game.Player) {
	p.SendMessage("You swing the door open.")
	dohSound(p, 62, 0)
	loc := p.Location()
	if loc.X <= 3608 {
		p81Move(p, game.Location{X: 3609, Y: 3221, Z: 0})
	} else {
		p81Move(p, game.Location{X: 3608, Y: 3221, Z: 0})
	}
}

func (d *darknessOfHallowvale) inspectPortrait(p *game.Player) {
	painting := d.get(p, dohVarbitPortrait)
	if painting == 0 {
		d.play(p, 3775, "in-search-of-statuesque-evil-obtaining-the-key-left-by-mauritys-guile-inspecting-the-portrait")
		return
	}
	if !p81Has(p, dohItemOrnateKey, 1) && d.get(p, dohVarbitStatue) == 0 && d.stage(p) < dohStageComplete {
		d.set(p, dohVarbitPortrait, 2)
		p81Give(p, dohItemOrnateKey, 1)
		d.play(p, 3775, "in-search-of-statuesque-evil-obtaining-the-key-left-by-mauritys-guile-inspecting-the-slashed-portrait-without-having-the-key")
		return
	}
	d.play(p, 3775, "in-search-of-statuesque-evil-obtaining-the-key-left-by-mauritys-guile-inspecting-the-slashed-portrait-while-having-the-key")
}

func (d *darknessOfHallowvale) openLabDoor(p *game.Player) {
	if d.get(p, dohVarbitStatue) != 1 {
		d.play(p, 3775, "in-search-of-statuesque-evil-gaining-access-to-the-meiyerditch-laboratories-attempting-to-open-the-inner-door")
		return
	}
	inside := p.Location().X >= dohLabDoorInside.X
	d.later(p, 1, func(p *game.Player) {
		if inside {
			p81Move(p, dohLabDoorOutside)
		} else {
			d.advance(p, dohStageLabOpened)
			p81Move(p, dohLabDoorInside)
		}
		dohSound(p, 71, 0)
	})
}

func (d *darknessOfHallowvale) searchRuneCase(p *game.Player) {
	if d.get(p, dohVarbitRunecaseSearched) == 1 {
		d.play(p, 3775, "in-search-of-statuesque-evil-searching-the-broken-rune-case-again")
		return
	}
	runes := [][2]int{
		{dohItemLawRune, 1}, {dohItemFireRune, 3}, {dohItemAirRune, 3},
		{dohItemWaterRune, 1}, {dohItemMindRune, 1},
	}
	slots := 0
	for _, rune := range runes {
		if !p81Has(p, rune[0], 1) {
			slots++
		}
	}
	if p81FreeSlots(p) < slots {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	d.set(p, dohVarbitRunecaseSearched, 1)
	for _, rune := range runes {
		p81Give(p, rune[0], rune[1])
	}
	d.play(p, 3775, "in-search-of-statuesque-evil-searching-the-broken-rune-case")
}

func (d *darknessOfHallowvale) useCart(p *game.Player) {
	have := 0
	if p.Inventory() != nil {
		have = p.Inventory().GetAmount(dohItemDaeyaltOre)
	}
	room := dohCartCapacity - d.get(p, dohVarbitMineCart)
	if room <= 0 {
		p.SendMessage("The cart is full.")
		return
	}
	if have <= 0 {
		p.SendMessage(fmt.Sprintf("The cart has room for %d more ore.", room))
		return
	}
	deposit := have
	if deposit > room {
		deposit = room
	}
	p81Delete(p, dohItemDaeyaltOre, deposit)
	d.set(p, dohVarbitMineCart, d.get(p, dohVarbitMineCart)+deposit)
	dohSound(p, 2999, 0)
	p.SendMessage(fmt.Sprintf("You deposit %d ore into the cart.", deposit))
}

// claimClimb handles the ghetto ladders/stairs, wall ladders
// and lab stairs the generic Ladders plugin asks about.
func (d *darknessOfHallowvale) claimClimb(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Handled || request.Player == nil || request.Object == nil {
		return
	}
	p := request.Player
	loc := request.Object.Location()
	face := request.Object.Face() & 3
	back := [][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}}[face]
	switch request.ObjectID {
	case dohObjLadderUp, dohObjWallLadderUp, dohObjWallLadderUp2:
		if !dohGhettoZone.contains(loc) && request.ObjectID == dohObjLadderUp {
			return
		}
		request.Handled = true
		p81Move(p, game.Location{X: loc.X + back[0], Y: loc.Y + back[1], Z: loc.Z + 1})
	case dohObjLadderDown, dohObjWallLadderDown, dohObjWallLadderDown2:
		if !dohGhettoZone.contains(loc) && request.ObjectID == dohObjLadderDown {
			return
		}
		request.Handled = true
		p81Move(p, game.Location{X: loc.X - back[0], Y: loc.Y - back[1], Z: loc.Z - 1})
	case dohObjStairsUp:
		request.Handled = true
		p81Move(p, game.Location{X: loc.X, Y: loc.Y, Z: loc.Z + 1})
	case dohObjStairsDown:
		request.Handled = true
		p81Move(p, game.Location{X: loc.X, Y: loc.Y, Z: loc.Z - 1})
	case dohObjBrokenStairsUp, dohObjBrokenStairsDn:
		request.Handled = true
		d.play(p, dohRalNPC, "keys-to-the-myreque-attempting-to-climb-the-broken-stairs-in-old-man-ral-s-house")
	case dohObjHideoutLadder:
		request.Handled = true
		d.set(p, dohVarbitHideoutTrapdoor, 2)
		p81Move(p, dohHideoutSurface)
		p.SendMessage("You climb up the ladder.")
	case dohObjLabStairsDown:
		request.Handled = true
		p81Move(p, dohLabLanding)
	case dohObjLabStairsUp:
		request.Handled = true
		p81Move(p, dohLabSurface)
	case dohObjRug:
		if d.get(p, dohVarbitHideoutTrapdoor) == 2 {
			request.Handled = true
			d.advance(p, dohStageInHideout)
			p81Move(p, dohHideoutTile)
		}
	}
}

// --- item on object ---

func (d *darknessOfHallowvale) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	stage := d.stage(p)
	switch {
	case event.ItemID == dohItemPlank &&
		(event.ObjectID == dohObjBoatMulti || event.ObjectID == dohObjBoatBroken):
		if stage >= dohStageStarted && d.get(p, dohVarbitBoatBroken) == 0 {
			event.Handled = true
			d.inspectForRepair(p, dohBoatRepair)
		}
	case event.ItemID == dohItemPlank &&
		(event.ObjectID == dohObjChuteMulti || event.ObjectID == dohObjChuteBroken):
		if d.get(p, dohVarbitBoatBroken) != 0 && d.get(p, dohVarbitChuteBroken) == 0 {
			event.Handled = true
			d.inspectForRepair(p, dohChuteRepair)
		}
	case event.ObjectID == dohObjHideoutWall &&
		(event.ItemID == dohItemKnife || event.ItemID == dohItemSickle || event.ItemID == dohItemSickleB):
		if !d.within(p, dohStageRouteKnown, dohStageLatchUnhooked-1) {
			return
		}
		event.Handled = true
		if p.Skills().MaxLevel(game.SkillThieving) < 22 {
			p.SendMessage("You need a Thieving level of 22 to unhook the latch.")
			return
		}
		variant := "keys-to-the-myreque-gaining-access-to-the-sanguinesti-myreque-hideout-using-a-knife-on-the-wall"
		if event.ItemID == dohItemSickle {
			variant = "keys-to-the-myreque-gaining-access-to-the-sanguinesti-myreque-hideout-using-a-silver-sickle-on-the-wall"
		} else if event.ItemID == dohItemSickleB {
			variant = "keys-to-the-myreque-gaining-access-to-the-sanguinesti-myreque-hideout-using-a-silver-sickle-b-on-the-wall"
		}
		d.play(p, dohCitizenNPC, variant)
		d.later(p, 1, func(p *game.Player) {
			p.PerformAnimation(832, 0)
			dohSound(p, 2549, 0)
		})
		d.later(p, 3, func(p *game.Player) {
			d.advance(p, dohStageLatchUnhooked)
			// The route varbits live had set by the latch.
			for varbit, value := range dohImpliedVarbits(dohStageLatchUnhooked) {
				if d.get(p, varbit) == 0 {
					d.set(p, varbit, value)
				}
			}
			dohSound(p, 52, 0)
		})
	case event.ObjectID == dohObjFireplace && event.ItemID == dohItemKnife:
		if !d.within(p, dohStageSariusTalked, dohStageLabOpened) {
			return
		}
		event.Handled = true
		if p81Has(p, dohItemSariusMessage, 1) {
			d.play(p, 3775, "in-search-of-statuesque-evil-obtaining-the-message-left-by-sarius-guile-using-a-knife-on-the-fireplace-while-having-the-message")
			return
		}
		p.PerformAnimation(827, 0)
		dohSound(p, 2581, 0)
		d.advance(p, dohStageFireplaceOpened)
		p81Give(p, dohItemSariusMessage, 1)
		d.play(p, 3775, "in-search-of-statuesque-evil-obtaining-the-message-left-by-sarius-guile-using-a-knife-on-the-fireplace")
	case event.ObjectID == dohObjFireplace &&
		(event.ItemID == dohItemSickle || event.ItemID == dohItemSickleB):
		if stage < dohStageSariusTalked || stage >= dohStageComplete {
			return
		}
		event.Handled = true
		variant := "in-search-of-statuesque-evil-obtaining-the-message-left-by-sarius-guile-using-a-silver-sickle-or-silver-sickle-b-on-the-fireplace"
		if stage >= dohStageFireplaceOpened {
			variant += "-while-having-the-message"
		}
		d.play(p, 3775, variant)
	case event.ObjectID == dohObjPortrait && event.ItemID == dohItemKnife:
		if stage < dohStageSariusTalked {
			return
		}
		event.Handled = true
		if d.get(p, dohVarbitPortrait) != 0 {
			d.play(p, 3775, "in-search-of-statuesque-evil-obtaining-the-key-left-by-mauritys-guile-using-a-knife-or-sickle-on-the-portrait-after-slashing-it")
			return
		}
		p.PerformAnimation(3747, 0)
		dohSound(p, 1721, 0)
		d.later(p, 1, func(p *game.Player) {
			if d.get(p, dohVarbitPortrait) != 0 {
				return
			}
			d.set(p, dohVarbitPortrait, 1)
			d.set(p, dohVarbitPortrait, 2)
			p81Give(p, dohItemOrnateKey, 1)
			d.play(p, 3775, "in-search-of-statuesque-evil-obtaining-the-key-left-by-mauritys-guile-using-a-knife-on-the-portrait")
		})
	case event.ObjectID == dohObjPortrait &&
		(event.ItemID == dohItemSickle || event.ItemID == dohItemSickleB):
		if stage < dohStageSariusTalked {
			return
		}
		event.Handled = true
		if d.get(p, dohVarbitPortrait) != 0 {
			d.play(p, 3775, "in-search-of-statuesque-evil-obtaining-the-key-left-by-mauritys-guile-using-a-knife-or-sickle-on-the-portrait-after-slashing-it")
		} else {
			d.play(p, 3775, "in-search-of-statuesque-evil-obtaining-the-key-left-by-mauritys-guile-using-a-silver-sickle-or-silver-sickle-b-on-the-portrait")
		}
	case event.ObjectID == dohObjTapestry && event.ItemID == dohItemKnife:
		if stage >= dohStageComplete || d.get(p, dohVarbitTapestry) == 1 {
			return
		}
		event.Handled = true
		if stage < dohStageMessageShown {
			d.play(p, 3775, "keys-to-the-myreque-attempting-to-slash-the-tapestry-guarding-the-entrance-to-the-laboratory")
			return
		}
		d.later(p, 1, func(p *game.Player) {
			p.PerformAnimation(3747, 0)
			dohSound(p, 1721, 0)
		})
		d.later(p, 2, func(p *game.Player) {
			if d.get(p, dohVarbitTapestry) == 1 {
				return
			}
			d.advance(p, dohStageTapestrySlashed)
			d.set(p, dohVarbitTapestry, 1)
			d.play(p, 3775, "in-search-of-statuesque-evil-gaining-access-to-the-meiyerditch-laboratories-slashing-the-tapestry")
		})
	case event.ObjectID == dohObjStatue && event.ItemID == dohItemOrnateKey:
		if d.get(p, dohVarbitTapestry) != 1 {
			return
		}
		event.Handled = true
		if d.get(p, dohVarbitStatue) == 1 {
			d.play(p, 3775, "in-search-of-statuesque-evil-gaining-access-to-the-meiyerditch-laboratories-inspecting-the-vampyre-statue-after-placing-the-key")
			return
		}
		p.PerformAnimation(832, 0)
		dohSound(p, 1717, 0)
		d.later(p, 2, func(p *game.Player) {
			if d.get(p, dohVarbitStatue) == 1 || !p81Has(p, dohItemOrnateKey, 1) {
				return
			}
			dohDeleteAll(p, dohItemOrnateKey)
			d.advance(p, dohStageStatueKeyed)
			d.set(p, dohVarbitStatue, 1)
			d.play(p, 3775, "in-search-of-statuesque-evil-gaining-access-to-the-meiyerditch-laboratories-using-the-large-ornate-key-on-the-vampyre-statue")
		})
	case event.ObjectID == dohObjLabDoor && event.ItemID == dohItemOrnateKey:
		event.Handled = true
		d.play(p, 3775, "in-search-of-statuesque-evil-gaining-access-to-the-meiyerditch-laboratories-using-the-large-ornate-key-on-the-inner-door")
	case event.ItemID == dohItemDaeyaltOre && dohMineCartForms[event.ObjectID]:
		if dohMineZone.contains(p.Location()) {
			event.Handled = true
			d.useCart(p)
		}
	}
}

// --- sketching ---

func (d *darknessOfHallowvale) makeSketch(p *game.Player, sketchID int) bool {
	d.mu.Lock()
	slot, ok := d.sketching[p]
	delete(d.sketching, p)
	d.mu.Unlock()
	if p81Has(p, sketchID, 1) {
		return false
	}
	inv := p.Inventory()
	if ok && inv != nil && inv.ItemAt(slot).ID() == dohItemPapyrus {
		inv.SetItem(slot, game.NewItem(sketchID, 1))
		inv.RefreshItems()
		return true
	}
	return dohReplaceInSlot(p, dohItemPapyrus, sketchID)
}

func (d *darknessOfHallowvale) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	ids := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if !ids[dohItemCharcoal] || !ids[dohItemPapyrus] {
		return
	}
	stage := d.stage(p)
	if stage < dohStageSketching || stage >= dohStageComplete || d.get(p, dohVarbitSketchesGiven) == 1 {
		return
	}
	loc := p.Location()
	var spot string
	switch loc {
	case dohNorthSpot:
		spot = "north"
	case dohWestSpot:
		spot = "west"
	case dohSouthSpot:
		spot = "south"
	default:
		return
	}
	event.Handled = true
	slot := event.UsedWithItemSlot
	if event.UsedItemID == dohItemPapyrus {
		slot = event.UsedItemSlot
	}
	d.mu.Lock()
	if _, busy := d.sketching[p]; busy {
		d.mu.Unlock()
		return
	}
	d.sketching[p] = slot
	d.mu.Unlock()
	clear := func() {
		d.mu.Lock()
		delete(d.sketching, p)
		d.mu.Unlock()
	}
	start := func(variant string) {
		d.later(p, 1, func(p *game.Player) {
			d.play(p, 3775, variant)
			p.PerformAnimation(909, 0)
			dohSound(p, 1723, 0)
		})
	}
	switch spot {
	case "north":
		if p81Has(p, dohItemSketch1, 1) {
			clear()
			d.play(p, 3775, "close-encounters-with-vyre-kind-attempting-to-sketch-the-north-side-again")
			return
		}
		start("close-encounters-with-vyre-kind-sketching-the-north-side")
		d.later(p, 3, func(p *game.Player) {
			if d.makeSketch(p, dohItemSketch1) && d.advance(p, dohStageNorthSketched) {
				d.set(p, dohVarbitSafalaanVisible, 2)
			}
		})
	case "west":
		if p81Has(p, dohItemSketch2, 1) {
			clear()
			d.play(p, 3775, "close-encounters-with-vyre-kind-attempting-to-sketch-the-west-side-again")
			return
		}
		if stage < dohStageNorthSketched {
			clear()
			d.play(p, 3775, "close-encounters-with-vyre-kind-attempting-to-sketch-the-west-side-first")
			return
		}
		start("close-encounters-with-vyre-kind-sketching-the-west-side")
		d.later(p, 3, func(p *game.Player) {
			if d.makeSketch(p, dohItemSketch2) {
				d.advance(p, dohStageWestSketched)
			}
		})
	case "south":
		if p81Has(p, dohItemSketch3, 1) {
			clear()
			d.play(p, 3775, "close-encounters-with-vyre-kind-attempting-to-sketch-the-south-side-again")
			return
		}
		if stage < dohStageNorthSketched {
			clear()
			d.play(p, 3775, "close-encounters-with-vyre-kind-attempting-to-sketch-the-south-side-first")
			return
		}
		if stage < dohStageWestSketched {
			clear()
			d.play(p, 3775, "close-encounters-with-vyre-kind-attempting-to-sketch-the-south-side-second")
			return
		}
		if stage >= dohStageSariusTalked {
			start("close-encounters-with-vyre-kind-sketching-the-south-side-after-being-saved-by-sarius-guile")
			d.later(p, 3, func(p *game.Player) { d.makeSketch(p, dohItemSketch3) })
			return
		}
		// Vanstrom ambush, simplified: the south variant's
		// lines advance 230 -> 240 -> 250 via handleLine,
		// and the sketch is made as Sarius departs.
		start("close-encounters-with-vyre-kind-sketching-the-south-side")
		d.later(p, 5, func(p *game.Player) {
			d.makeSketch(p, dohItemSketch3)
			if d.stage(p) < dohStageSariusSaved {
				d.advance(p, dohStageVanstromAttacks)
				d.advance(p, dohStageSariusSaved)
				d.set(p, dohVarbitSariusVisible, 1)
			}
		})
	}
}

// --- item on NPC ---

func (d *darknessOfHallowvale) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	if (event.ItemID == dohItemSketch1 || event.ItemID == dohItemSketch2) &&
		dohSafalaanNPCs[event.NpcID] &&
		d.within(p, dohStageSafalaanDescribed, dohStageSariusTalked-1) {
		event.Handled = true
		d.play(p, event.NpcID, "close-encounters-with-vyre-kind-using-the-castle-sketch-1-or-2-on-safalaan-before-sketching-the-third")
		return
	}
	if event.ItemID == dohItemSariusMessage && dohSafalaanNPCs[event.NpcID] &&
		d.within(p, dohStageSariusTalked, dohStageLabOpened) {
		event.Handled = true
		if d.stage(p) >= dohStageMessageShown {
			d.play(p, event.NpcID, "in-search-of-statuesque-evil-using-the-message-on-safalaan-hallow-after-showing-him-the-message")
			return
		}
		if variant, ok := d.safalaanVariant(p); ok {
			d.play(p, event.NpcID, variant)
		}
	}
}

// --- item actions: reads, sketch look-at, tome ---

var dohSketchInterfaces = map[int]int{
	dohItemSketch1: 455, dohItemSketch2: 457, dohItemSketch3: 456,
}

const dohSariusLetter = "To the hopeful reader:\n\n" +
	"I am compelled to commit my experience to paper, perhaps to ease my conscience at the crimes I have committed against my fellow man. Perhaps I also hope that in some way these details may help in the struggle against the vyres.\n\n" +
	"My unbearable duty, upon the value of my family's lives, was to assist in an underground laboratory. Each day I aided the stinking vyres with their diabolical experiments. They claim that the research will aid us, but I am aware of the true and darker purpose.\n\n" +
	"Against our will, we tinkered and toiled with compounds. We experimented, researched and recorded. But to what aim? It became clear to me that it was not to our aid, but to our efficiency in producing more blood! The tithes do not come fast enough for them and they're always hungry for more. Ever more mouths to feed as countless more vyres are created means the need for more human blood is never-ending.\n\n" +
	"As the farmer feeds livestock to fatten our food so too the vyres seek to fatten our blood. However, this was not to be the end of the laboratory and its purpose. There was a second part for the place to play and whatever it was, it did not go well. Just today, the whole laboratory was closed down. All outward manner of its appearance has been disguised to hide its former purpose, and all my fellows associated with it have now disappeared.\n\n" +
	"With such haste and secrecy did this come about that I dare to think some rare and dangerous thing has been discovered there. Something that may put fear into the hearts of the vyres, if indeed a heart should beat for them at all.\n\n" +
	"I know they search for me, so I have hidden away. They will not rest until I am caught though. What they don't know is that I have the means to access that place again, hidden in depictions of statuesque evil. If I get chance I shall return, and learn what I can to pass on to my brothers in arms.\n\n" +
	"However, if my eyes are not the last to read this message, then I beg you, dear reader, to do what you can to discover the secrets of that laboratory. If you can, use them to incite the destruction of the vyres.\n\n" +
	"The laboratory lies in the northeast of Meiyerditch. You'll find it south of the mines, north of Trakerel's Fish Shop and east of the Skull in a Chest Inn. Myreque prevail!\n\n" +
	"-Mauritys Guile"

func (d *darknessOfHallowvale) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	switch event.ItemID {
	case dohItemMessage:
		event.Handled = true
		dohItemBox(p, dohItemMessage,
			"It's a short message from Vertida to Veliaf. It confirms that the Sanguinesti order of the Myreque is operational, but in need of support.", nil)
	case dohItemSariusMessage:
		event.Handled = true
		dohMesbox(p, dohSariusLetter, nil)
	case dohItemHaemalchemy:
		event.Handled = true
		d.play(p, 3775, "in-search-of-statuesque-evil-attempting-to-read-haemalchemy-volume-1")
	case dohItemSealedMessage:
		event.Handled = true
		d.play(p, 3775, "in-search-of-statuesque-evil-attempting-to-read-the-sealed-message")
	case dohItemSketch1, dohItemSketch2, dohItemSketch3:
		event.Handled = true
		if sender := p81SenderOf(p); sender != nil {
			sender.SendInterface(dohSketchInterfaces[event.ItemID])
		}
	default:
		for _, tome := range dohTomes {
			if event.ItemID == tome {
				event.Handled = true
				d.readTome(p, event.Slot)
				return
			}
		}
	}
}

func (d *darknessOfHallowvale) tomeChaptersRead(p *game.Player) int {
	chapters := p81Attr(p, dohAttrTomeChapters)
	if chapters < 0 {
		return 0
	}
	if chapters > len(dohTomes) {
		return len(dohTomes)
	}
	return chapters
}

func (d *darknessOfHallowvale) tomeLost(p *game.Player) bool {
	if d.tomeChaptersRead(p) >= len(dohTomes) {
		return false
	}
	for _, tome := range dohTomes {
		if p81Has(p, tome, 1) {
			return false
		}
	}
	return true
}

var dohTomeSkills = []struct {
	skill int
	name  string
}{
	{game.SkillAttack, "Attack"}, {game.SkillDefence, "Defence"},
	{game.SkillStrength, "Strength"}, {game.SkillHitpoints, "Hitpoints"},
	{game.SkillRanged, "Ranged"}, {game.SkillPrayer, "Prayer"},
	{game.SkillMagic, "Magic"}, {game.SkillCooking, "Cooking"},
	{game.SkillWoodcutting, "Woodcutting"}, {game.SkillFletching, "Fletching"},
	{game.SkillFishing, "Fishing"}, {game.SkillFiremaking, "Firemaking"},
	{game.SkillCrafting, "Crafting"}, {game.SkillSmithing, "Smithing"},
	{game.SkillMining, "Mining"}, {game.SkillHerblore, "Herblore"},
	{game.SkillAgility, "Agility"}, {game.SkillThieving, "Thieving"},
	{game.SkillSlayer, "Slayer"}, {game.SkillFarming, "Farming"},
	{game.SkillRunecrafting, "Runecrafting"}, {game.SkillConstruction, "Construction"},
	{game.SkillHunter, "Hunter"},
}

// readTome: three chapters of 2,000 XP in a skill of level
// 30 or more; the (3) becomes the (2), the (2) the (1), the
// (1) crumbles. Chapters are the account's, not each copy's.
func (d *darknessOfHallowvale) readTome(p *game.Player, slot int) {
	if d.tomeChaptersRead(p) >= len(dohTomes) {
		d.crumbleTome(p, slot)
		return
	}
	var options []string
	var skills []int
	for _, entry := range dohTomeSkills {
		if p.Skills().MaxLevel(entry.skill) >= 30 {
			options = append(options, entry.name+".")
			skills = append(skills, entry.skill)
		}
	}
	if len(options) == 0 {
		p.SendMessage("You need a skill of level 30 or more to read this tome.")
		return
	}
	// Page the menu five at a time through the prompt.
	d.tomePage(p, slot, options, skills, 0)
}

func (d *darknessOfHallowvale) tomePage(p *game.Player, slot int, options []string, skills []int, page int) {
	start := page * 4
	end := start + 4
	if end > len(options) {
		end = len(options)
	}
	var pairs []any
	for i := start; i < end; i++ {
		skill, name := skills[i], strings.TrimSuffix(options[i], ".")
		pairs = append(pairs, options[i], plugins.PromptCallback(
			func(player *game.Player, _ int, _ string) {
				d.readChapter(player, slot, skill, name)
			}))
	}
	if end < len(options) {
		pairs = append(pairs, "More options...", plugins.PromptCallback(
			func(player *game.Player, _ int, _ string) {
				d.tomePage(player, slot, options, skills, page+1)
			}))
	}
	d.api.SendMultiChatboxPrompt(p, "Choose the stat you wish to be advanced!", pairs...)
}

func (d *darknessOfHallowvale) crumbleTome(p *game.Player, slot int) {
	inv := p.Inventory()
	if inv == nil {
		return
	}
	for _, tome := range dohTomes {
		if inv.ItemAt(slot).ID() == tome {
			inv.DeleteAtSlot(slot, 1, true)
			p.SendMessage("The book crumbles into a dust cloud of knowledge.")
			return
		}
	}
}

func (d *darknessOfHallowvale) readChapter(p *game.Player, slot, skill int, name string) {
	inv := p.Inventory()
	if inv == nil {
		return
	}
	held := false
	for _, tome := range dohTomes {
		if inv.ItemAt(slot).ID() == tome {
			held = true
		}
	}
	if !held {
		return
	}
	read := d.tomeChaptersRead(p)
	if read >= len(dohTomes) {
		d.crumbleTome(p, slot)
		return
	}
	before := p.Skills().Experience(skill)
	p.Skills().AddExperience(skill, 2000)
	if p.Skills().Experience(skill) == before {
		return
	}
	p.SetAttribute(dohAttrTomeChapters, read+1)
	d.set(p, dohVarbitTomeXP, read+1)
	if read+1 >= len(dohTomes) {
		d.crumbleTome(p, slot)
	} else {
		inv.SetItem(slot, game.NewItem(dohTomes[read+1], 1))
		inv.RefreshItems()
	}
	dohMesbox(p, fmt.Sprintf(
		"You read a fascinating chapter and earn experience! You have been awarded 2,000 %s experience!", name), nil)
}

// --- journal ---

func (d *darknessOfHallowvale) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= dohStageComplete {
		return []string{
			"<str>Veliaf asked me to make contact with the Sanguinesti Myreque.</str>",
			"<str>I reached the hideout in Meiyerditch and carried their messages.</str>",
			"<str>I sketched Castle Drakan and found the laboratory.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	journal := []struct {
		from  int
		lines []string
	}{
		{dohStageSealedMessage, []string{
			"Safalaan gave me a <col=800000>sealed message</col> for Veliaf.",
			"",
			"I should take it to <col=800000>Veliaf Hurtz</col> in the basement of the",
			"pub in <col=800000>Burgh de Rott</col> to finish the quest.",
		}},
		{dohStageLabOpened, []string{
			"I found the laboratory beneath the statue.",
			"",
			"I should search it, then take what I find to <col=800000>Safalaan</col>.",
		}},
		{dohStageMessageShown, []string{
			"Safalaan read Sarius' message: the laboratory is behind the",
			"<col=800000>tapestry</col> and the <col=800000>vampyre statue</col> near the hideout.",
		}},
		{dohStageFireplaceOpened, []string{
			"I found a <col=800000>message</col> behind the fireplace tiles.",
			"",
			"I should show it to <col=800000>Safalaan</col> in the hideout.",
		}},
		{dohStageSariusTalked, []string{
			"Sarius Guile saved me from Vanstrom. Her message is hidden 'behind",
			"tiles where smoke is carried away from the depiction of statuesque evil'.",
			"",
			"I should finish the sketches and take them to <col=800000>Safalaan</col>.",
		}},
		{dohStageVanstromAttacks, []string{
			"Vanstrom Klause attacked me while I was sketching the southern approach.",
		}},
		{dohStageWestSketched, []string{
			"I have sketched the northern and western approaches to Castle Drakan.",
			"",
			"I should sketch the <col=800000>southern approach</col>.",
		}},
		{dohStageNorthSketched, []string{
			"I have sketched the northern approach to Castle Drakan.",
			"",
			"I should sketch the <col=800000>western approach</col>.",
		}},
		{dohStageSketching, []string{
			"Safalaan asked me to sketch Castle Drakan from the north, then",
			"the west, then the south.",
		}},
		{dohStageSafalaanDescribed, []string{
			"Vertida told me to find <col=800000>Safalaan</col>, who is scouting",
			"<col=800000>Castle Drakan</col> from the walls.",
		}},
		{dohStageSentBack, []string{
			"Veliaf wants me to take the news to the Sanguinesti Myreque.",
			"",
			"I should find <col=800000>Vertida</col> in the Meiyerditch hideout.",
		}},
		{dohStageBackAtPaterdomus, []string{
			"King Roald would not help. I should report back to",
			"<col=800000>Veliaf Hurtz</col> in Burgh de Rott.",
		}},
		{dohStageRoaldRefused, []string{
			"King Roald refused to send troops because of the Guthixian edicts.",
		}},
		{dohStageRunesGiven, []string{
			"Drezel gave me runes for a Varrock teleport.",
			"",
			"I should speak to <col=800000>King Roald</col> in Varrock Castle.",
		}},
		{dohStageWerewolvesSeen, []string{
			"I was knocked out while searching the bush outside Paterdomus.",
			"",
			"I should tell <col=800000>Drezel</col> what I saw.",
		}},
		{dohStageDrezelTalked, []string{
			"Drezel says strange noises have been heard outside Paterdomus.",
			"",
			"I should search the <col=800000>bush</col> outside the temple.",
		}},
		{dohStageSentToDrezel, []string{
			"Veliaf wants me to find out what <col=800000>Drezel</col> has seen at Paterdomus.",
		}},
		{dohStageVertidaMessage, []string{
			"Vertida gave me a <col=800000>message</col> for Veliaf.",
			"",
			"I should take it to <col=800000>Veliaf Hurtz</col> in Burgh de Rott.",
		}},
		{dohStageInHideout, []string{
			"I made it into the Sanguinesti Myreque hideout.",
			"",
			"I should speak to <col=800000>Vertida</col>.",
		}},
		{dohStageRouteKnown, []string{
			"Old Man Ral told me to follow the <col=800000>sickle symbols</col> across the",
			"rooftops to reach the Myreque hideout in sector three.",
		}},
		{dohStageRalIntroduced, []string{
			"A citizen told me to speak to <col=800000>Old Man Ral</col>, the 'sage of",
			"Sanguinesti', in the centre of sector one.",
		}},
		{dohStageArrived, []string{
			"I reached Meiyerditch. I should ask a <col=800000>citizen</col>, quietly,",
			"about the Myreque.",
		}},
		{dohStageChuteFixed, []string{
			"The boat and its chute are repaired.",
			"",
			"I should push the boat into the water and row it across.",
		}},
		{dohStageBoatFixed, []string{
			"The boat is repaired. I should repair the <col=800000>boat chute</col>.",
		}},
		{dohStageStarted, []string{
			"Veliaf wants me to find a way into the Sanguinesti region and",
			"make contact with the Myreque there.",
			"",
			"I should repair the <col=800000>boat</col> at the Burgh de Rott docks.",
		}},
	}
	for _, entry := range journal {
		if stage >= entry.from {
			return entry.lines
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Veliaf Hurtz</col> in the",
		"basement of the pub in <col=800000>Burgh de Rott</col>.",
		"",
		"I need to have completed <col=800000>In Aid of the Myreque</col>.",
	}
}

// --- registration ---

func registerDarknessOfHallowvale(rt *runtime, api *plugins.Api) *darknessOfHallowvale {
	d := &darknessOfHallowvale{
		rt: rt, api: api,
		transient: map[*game.Player]map[int]int{},
		sketching: map[*game.Player]int{},
	}
	jingle := 154
	scroll := 9661
	d.quest = rt.registerQuest(api, QuestDef{
		Key:                "darkness_of_hallowvale",
		Name:               "Darkness of Hallowvale",
		VarpID:             869,
		HasVarp:            true,
		VarbitID:           dohVarbitQuest,
		HasVarbit:          true,
		StartedValue:       intPtr(dohStageStarted),
		CompletionValue:    intPtr(dohStageComplete),
		QuestPoints:        2,
		CompletionJingleID: &jingle,
		XPRewards: []XPReward{
			{SkillID: game.SkillAgility, Amount: 7000, Label: "Agility"},
			{SkillID: game.SkillThieving, Amount: 6000, Label: "Thieving"},
			{SkillID: game.SkillConstruction, Amount: 2000, Label: "Construction"},
		},
		OtherRewards: []string{"A Tome of Experience"},
		ScrollItemID: &scroll,
		BuildJournal: d.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillAgility, 7000)
			p.Skills().AddExperiences(game.SkillThieving, 6000)
			p.Skills().AddExperiences(game.SkillConstruction, 2000)
		},
	})
	for _, varbit := range dohSavedVarbits {
		api.PersistAttribute(dohVarbitAttr(varbit), 0)
	}
	api.PersistAttribute(dohAttrSaveVersion, 0)
	api.PersistAttribute(dohAttrLegacyBits, 0)
	api.PersistAttribute(dohAttrTomeChapters, 0)
	api.PersistAttribute(dohAttrRocksSearched, 0)

	api.OnNpcDialogueVariant(d.selectVariant)
	api.OnNpcDialogueCondition(d.answerCondition)
	api.OnCustomEvent("npc-dialogue:line", d.handleLine)
	api.OnCustomEvent("npc-dialogue:action", d.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", d.handleChoice)
	api.OnCustomEvent("npc-dialogue:hook", d.handleHook)
	api.OnCustomEvent("npc-dialogue:menu", d.handleMenu)
	api.OnCustomEvent("ladders:climb", d.claimClimb)
	api.OnCustomEvent("darkness-of-hallowvale:send-to-mines", func(payload any) {
		request, ok := payload.(map[string]any)
		if !ok {
			return
		}
		if handled, _ := request["handled"].(bool); handled {
			return
		}
		if p, ok := request["player"].(*game.Player); ok && p != nil {
			request["handled"] = true
			d.sendToMines(p)
		}
	})
	noted := false
	api.OnObjectInteraction(d.handleObjectInteraction)
	api.OnItemOnObject(d.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(d.handleItemOnItem, nil)
	api.OnItemOnNpc(d.handleItemOnNpc, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemAction(d.handleItemAction)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event == nil || event.Player == nil {
			return
		}
		d.migrate(event.Player)
		d.replay(event.Player)
		rt.refreshQuestList(event.Player, false)
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event == nil || event.Player == nil {
			return
		}
		d.mu.Lock()
		delete(d.transient, event.Player)
		delete(d.sketching, event.Player)
		d.mu.Unlock()
	})
	return d
}

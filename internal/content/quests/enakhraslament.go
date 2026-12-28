package quests

import (
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Enakhra's Lament (members), ported from
// EnakhrasLament.Quest.js (1,928 lines).
//
// Stages (varbit 1560, varp 641): 0 not started, 1
// accepted, 2 base block, 3 base made, 4 base placed, 5
// body block, 6 body made, 7 body placed, 8 statue
// chiselled, 9 head made, 10 in temple, 11 briefed, 12
// limbs taken, 13 outer doors, 14 inner door, 15 pedestal,
// 16 elements, 17 first boneguard, 18 wall agreed, 19
// wall built, 20 complete. The wire varbit carries the
// native milestones (10/20/30/40/50/60/70).
//
// Rewards: 2 QP, 7,000 Crafting/Mining/Firemaking/Magic
// XP and the Camulet.
//
// Gaps: Go has no spell-on-NPC hook, so the three spell
// puzzles answer a magic combat hit on the target NPC
// (spell identity/rune consumption are the engine's);
// temple scenery that upstream registered as shared
// objects is left to the cache multilocs + aux varbits;
// the boneguard's bone drop and Lazim following the
// player are not simulated (upstream gaps too).

const (
	enakhPage = "Enakhra's Lament"

	enakhVarp   = 641
	enakhVarbit = 1560

	enakhStageStarted   = 1
	enakhStageBaseBlock = 2
	enakhStageBaseMade  = 3
	enakhStageBasePlace = 4
	enakhStageBodyBlock = 5
	enakhStageBodyMade  = 6
	enakhStageBodyPlace = 7
	enakhStageChiselled = 8
	enakhStageHeadMade  = 9
	enakhStageInTemple  = 10
	enakhStageBriefed   = 11
	enakhStageLimbs     = 12
	enakhStageDoors     = 13
	enakhStageInner     = 14
	enakhStagePedestal  = 15
	enakhStageElements  = 16
	enakhStageBoneguard = 17
	enakhStageWallAgree = 18
	enakhStageWallBuilt = 19
	enakhStageComplete  = 20

	enakhLazimNPC      = 3580
	enakhPentynNPC     = 3568
	enakhBoneguardNPC  = 3570
	enakhBoneguard2NPC = 3577
	enakhEnakhraNPC    = 3575
	enakhAkthanakosNPC = 3578
	enakhCrustNPC      = 3573
	enakhGrateNPC      = 3574

	enakhChiselItem     = 1755
	enakhSand1Item      = 6971
	enakhSand2Item      = 6973
	enakhSand5Item      = 6975
	enakhSand10Item     = 6977
	enakhSand20Item     = 6985
	enakhSand32Item     = 6986
	enakhBodyItem       = 6987
	enakhBaseItem       = 6988
	enakhHeadLazimItem  = 6989
	enakhHeadZamItem    = 6990
	enakhHeadIcthItem   = 6991
	enakhHeadCamelItem  = 6992
	enakhSigilZItem     = 6993
	enakhSigilMItem     = 6994
	enakhSigilRItem     = 6995
	enakhSigilKItem     = 6996
	enakhLeftArmItem    = 6997
	enakhRightArmItem   = 6998
	enakhLeftLegItem    = 6999
	enakhRightLegItem   = 7000
	enakhMouldItem      = 7001
	enakhHeadCavityItem = 7002
	enakhMaskItem       = 7003
	enakhGraniteItem    = 6983
	enakhSoftClayItem   = 1761
	enakhCoalItem       = 453
	enakhCandleItem     = 33
	enakhLogsItem       = 1511
	enakhOakItem        = 1521
	enakhWillowItem     = 1519
	enakhMapleItem      = 1517
	enakhCamuletItem    = 6707
	enakhCoinsItem      = 995

	enakhAttrBits     = "quest.enakhras_lament.bits"
	enakhAttrBaseKg   = "quest.enakhras_lament.base-kg"
	enakhAttrBodyKg   = "quest.enakhras_lament.body-kg"
	enakhAttrHeadPick = "quest.enakhras_lament.head-choice"
	enakhAttrHeadMade = "quest.enakhras_lament.head-made"
	enakhAttrWall     = "quest.enakhras_lament.wall-taken"
	enakhAttrPost     = "quest.enakhras_lament.post-quest"
	enakhAttrUnlim    = "quest.enakhras_lament.camulet-unlimited"
	enakhAttrEntrance = "quest.enakhras_lament.entrances"

	enakhBitLeftArm   = 1 << 0
	enakhBitRightArm  = 1 << 1
	enakhBitLeftLeg   = 1 << 2
	enakhBitRightLeg  = 1 << 3
	enakhBitHeadTold  = 1 << 4
	enakhBitDeclined  = 1 << 5
	enakhBitTriedHead = 1 << 6
	enakhBitMould     = 1 << 7
	enakhBitDoorRLeg  = 1 << 8
	enakhBitDoorLArm  = 1 << 9
	enakhBitDoorLLeg  = 1 << 10
	enakhBitDoorRArm  = 1 << 11
	enakhBitHeadPlace = 1 << 12
	enakhBitSmoke     = 1 << 13
	enakhBitShadow    = 1 << 14
	enakhBitBlood     = 1 << 15
	enakhBitIce       = 1 << 16
	enakhBitWallPlace = 1 << 17
	enakhBitBoneMet   = 1 << 18
	enakhBitBrazMaple = 1 << 19
	enakhBitBrazCand  = 1 << 20
	enakhBitBrazCoal  = 1 << 21
	enakhBitBrazLogs  = 1 << 22
	enakhBitBrazOak   = 1 << 23
	enakhBitBrazWill  = 1 << 24
	enakhBitZDoor     = 1 << 25
	enakhBitMDoor     = 1 << 26
	enakhBitRDoor     = 1 << 27
	enakhBitKDoor     = 1 << 28

	enakhAllLimbs   = enakhBitLeftArm | enakhBitRightArm | enakhBitLeftLeg | enakhBitRightLeg
	enakhLimbDoors  = enakhBitDoorRLeg | enakhBitDoorLArm | enakhBitDoorLLeg | enakhBitDoorRArm
	enakhBraziers   = enakhBitBrazMaple | enakhBitBrazCand | enakhBitBrazCoal | enakhBitBrazLogs | enakhBitBrazOak | enakhBitBrazWill
	enakhGlobes     = enakhBitSmoke | enakhBitShadow | enakhBitBlood | enakhBitIce
	enakhInnerDoors = enakhBitZDoor | enakhBitMDoor | enakhBitRDoor | enakhBitKDoor
)

var (
	enakhSandKg = map[int]int{enakhSand1Item: 1, enakhSand2Item: 2, enakhSand5Item: 5, enakhSand10Item: 10}
	enakhHeads  = map[int]int{1: enakhHeadLazimItem, 2: enakhHeadZamItem, 3: enakhHeadIcthItem, 4: enakhHeadCamelItem}
	// limb door object -> {item, bit, variant}
	enakhLimbDoorMap = map[int]struct {
		item, bit int
		variant   string
	}{
		11066: {enakhRightArmItem, enakhBitDoorRArm, "bottom-floor-of-enakhra-s-temple-open-door-to-the-north"},
		11068: {enakhLeftLegItem, enakhBitDoorLLeg, "bottom-floor-of-enakhra-s-temple-open-door-to-the-north-west"},
		11064: {enakhLeftArmItem, enakhBitDoorLArm, "bottom-floor-of-enakhra-s-temple-open-door-to-the-south-west"},
		11070: {enakhRightLegItem, enakhBitDoorRLeg, "bottom-floor-of-enakhra-s-temple-open-door-to-the-south-east"},
	}
	enakhInnerDoorMap = map[int]struct{ sigil, bit int }{
		11051: {enakhSigilZItem, enakhBitZDoor}, 11053: {enakhSigilMItem, enakhBitMDoor},
		11055: {enakhSigilRItem, enakhBitRDoor}, 11057: {enakhSigilKItem, enakhBitKDoor},
	}
	enakhSigilPedestals = map[int]int{11060: enakhSigilZItem, 11061: enakhSigilMItem, 11062: enakhSigilRItem, 11063: enakhSigilKItem}
	enakhBrazierTiles   = map[[2]int]struct{ fuel, bit int }{
		{3114, 9309}: {enakhMapleItem, enakhBitBrazMaple}, {3116, 9309}: {enakhCandleItem, enakhBitBrazCand},
		{3118, 9309}: {enakhCoalItem, enakhBitBrazCoal}, {3114, 9306}: {enakhLogsItem, enakhBitBrazLogs},
		{3116, 9306}: {enakhOakItem, enakhBitBrazOak}, {3118, 9306}: {enakhWillowItem, enakhBitBrazWill},
	}
	enakhStatueObjs = map[int]bool{10952: true, 10954: true, 10955: true, 10956: true, 10957: true, 10953: true}
	enakhWallObjs   = map[int]bool{11026: true, 11027: true, 11028: true, 11029: true, 11030: true, 11031: true, 11032: true, 11033: true, 11034: true, 11035: true, 11036: true, 11037: true, 11038: true, 11039: true}
	enakhFallenObjs = map[int]bool{10970: true, 10971: true, 10972: true, 10973: true, 10974: true, 10975: true, 10976: true, 10977: true, 10978: true, 10979: true, 10980: true, 10981: true, 10982: true, 10983: true, 10984: true, 10985: true, 10986: true}
	enakhEntrances  = map[int]struct {
		bit    int
		inside game.Location
	}{
		11045: {1, game.Location{X: 3087, Y: 9333, Z: 0}}, 11046: {2, game.Location{X: 3124, Y: 9329, Z: 0}},
		11047: {4, game.Location{X: 3120, Y: 9289, Z: 0}}, 11048: {8, game.Location{X: 3081, Y: 9306, Z: 0}},
		11050: {0, game.Location{X: 3130, Y: 9327, Z: 0}},
	}
	enakhTempleArrival = game.Location{X: 3130, Y: 9327, Z: 0}
)

type enakhrasLament struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	npcs  map[*game.Player][]*game.NPC
	food  map[*game.Player]string
}

func (e *enakhrasLament) stage(p *game.Player) int { return e.quest.GetStage(p) }
func (e *enakhrasLament) advance(p *game.Player, stage int) {
	if e.stage(p) < stage {
		e.quest.SetStage(p, stage)
	}
	e.sendAux(p)
}
func (e *enakhrasLament) bits(p *game.Player) int { return p81Attr(p, enakhAttrBits) }
func (e *enakhrasLament) hasBit(p *game.Player, b int) bool {
	return e.bits(p)&b != 0
}
func (e *enakhrasLament) setBit(p *game.Player, b int) {
	p.SetAttribute(enakhAttrBits, e.bits(p)|b)
	e.sendAux(p)
}
func enakhGive(p *game.Player, item int) bool {
	if p81FreeSlots(p) <= 0 {
		p.SendMessage("You don't have enough inventory space.")
		return false
	}
	p81Give(p, item, 1)
	return true
}
func (e *enakhrasLament) hasAnySandstone(p *game.Player) bool {
	for item := range enakhSandKg {
		if p81Has(p, item, 1) {
			return true
		}
	}
	return false
}
func (e *enakhrasLament) hasOriginalHead(p *game.Player) bool {
	for _, item := range enakhHeads {
		if p81Has(p, item, 1) {
			return true
		}
	}
	return false
}
func (e *enakhrasLament) missingSkills(p *game.Player) []string {
	reqs := []struct {
		skill, level int
		label        string
	}{{game.SkillCrafting, 50, "Crafting"}, {game.SkillFiremaking, 45, "Firemaking"},
		{game.SkillPrayer, 43, "Prayer"}, {game.SkillMagic, 39, "Magic"}}
	var missing []string
	for _, r := range reqs {
		if p.Skills().MaxLevel(r.skill) < r.level {
			missing = append(missing, r.label+" level of at least "+itoa(r.level))
		}
	}
	return missing
}

// sendAux mirrors stage/bits onto the native aux varbits.
func (e *enakhrasLament) sendAux(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil || p == nil {
		return
	}
	stage, bits := e.stage(p), e.bits(p)
	statue := 0
	switch {
	case e.hasBit(p, enakhBitHeadPlace) || stage >= enakhStageInTemple:
		statue = 28
	case stage >= enakhStageChiselled:
		statue = 3
	case stage >= enakhStageBodyPlace:
		statue = 2
	case stage >= enakhStageBasePlace:
		statue = 1
	}
	bit := func(b int) int {
		if bits&b != 0 {
			return 1
		}
		return 0
	}
	values := [][2]int{
		{1593, statue}, {1562, boolInt(stage >= enakhStageBodyBlock)}, {1563, boolInt(stage >= enakhStageChiselled)},
		{1566, boolInt(stage >= enakhStageBriefed)}, {1576, bit(enakhBitBlood)}, {1577, bit(enakhBitIce)},
		{1578, bit(enakhBitSmoke)}, {1579, bit(enakhBitShadow)},
		{1581, bit(enakhBitBrazLogs)}, {1582, bit(enakhBitBrazOak)}, {1583, bit(enakhBitBrazWill)},
		{1584, bit(enakhBitBrazMaple)}, {1585, bit(enakhBitBrazCand)}, {1586, bit(enakhBitBrazCoal)},
		{1587, 3 | ((bits & enakhAllLimbs) << 2)},
		{1589, bit(enakhBitLeftArm)}, {1590, bit(enakhBitRightArm)}, {1591, bit(enakhBitLeftLeg)}, {1592, bit(enakhBitRightLeg)},
		{1607, bit(enakhBitDoorLArm)}, {1608, bit(enakhBitDoorRArm)}, {1609, bit(enakhBitDoorLLeg)}, {1610, bit(enakhBitDoorRLeg)},
		{1611, bit(enakhBitZDoor)}, {1612, bit(enakhBitMDoor)}, {1613, bit(enakhBitRDoor)}, {1614, bit(enakhBitKDoor)},
		{1618, boolInt(stage >= enakhStagePedestal)},
	}
	wall := p81Attr(p, enakhAttrWall)
	if wall >= 3 {
		wall = 4
	}
	values = append(values, [2]int{1602, wall}, [2]int{1620, boolInt(e.hasBit(p, enakhBitWallPlace))})
	entrances := p81Attr(p, enakhAttrEntrance)
	for i, b := range []int{1, 2, 4, 8} {
		values = append(values, [2]int{1598 + i, boolInt(entrances&b != 0)})
	}
	for _, v := range values {
		sender.SendVarbit(v[0], v[1])
	}
}

func (e *enakhrasLament) lazimVariant(p *game.Player) string {
	stage := e.stage(p)
	switch {
	case stage >= enakhStageComplete:
		if p81Attr(p, enakhAttrPost) > 0 {
			return "post-quest-talking-to-lazim-again-after-the-quest"
		}
		return "post-quest-talking-to-lazim-after-the-quest"
	case stage >= enakhStageWallAgree:
		return "middle-floor-of-enakhra-s-temple-talking-to-lazim-after-before-building-the-wall"
	case stage >= enakhStageElements:
		return "middle-floor-of-enakhra-s-temple-talking-to-lazim-after-unlocking-the-gate"
	case stage >= enakhStagePedestal:
		return "middle-floor-of-enakhra-s-temple-talking-to-lazim-on-the-middle-floor"
	case stage >= enakhStageInner:
		if e.hasBit(p, enakhBitTriedHead) {
			return "middle-floor-of-enakhra-s-temple-talking-to-lazim-after-trying-to-use-the-statue-s-head-on-the-pedestal"
		}
		return "middle-floor-of-enakhra-s-temple-talking-to-lazim-after-going-upstairs"
	case stage >= enakhStageDoors:
		return "bottom-floor-of-enakhra-s-temple-talking-to-lazim-after-losing-the-stone-limbs"
	case stage >= enakhStageBriefed:
		for item, b := range map[int]int{enakhLeftArmItem: enakhBitLeftArm, enakhRightArmItem: enakhBitRightArm, enakhLeftLegItem: enakhBitLeftLeg, enakhRightLegItem: enakhBitRightLeg} {
			if p81Has(p, item, 1) {
				return "bottom-floor-of-enakhra-s-temple-talking-to-lazim-while-holding-the-stone-limbs"
			}
			_ = b
		}
		return "bottom-floor-of-enakhra-s-temple-talking-to-lazim-after-getting-the-stone-head-once"
	case stage >= enakhStageInTemple:
		return "bottom-floor-of-enakhra-s-temple-talking-to-lazim-inside-the-temple"
	case p81Has(p, enakhSand32Item, 1):
		return "starting-out-talking-to-lazim-after-getting-the-sandstone-32kg"
	case p81Has(p, enakhBaseItem, 1):
		return "starting-out-talking-to-lazim-with-the-sandstone-base"
	case p81Has(p, enakhBodyItem, 1):
		return "starting-out-talking-to-lazim-while-holding-the-sandstone-body"
	case p81Has(p, enakhSand20Item, 1):
		return "starting-out-talking-to-lazim-while-holding-the-sandstone-20kg"
	case stage >= enakhStageChiselled:
		if e.hasOriginalHead(p) || p81Has(p, enakhHeadCavityItem, 1) {
			return "starting-out-talking-to-lazim-after-creating-a-head"
		}
		return "starting-out-talking-to-lazim-after-chiseling-the-statue"
	case stage >= enakhStageBodyPlace:
		return "starting-out-talking-to-lazim-after-using-the-body-on-the-statue"
	case stage >= enakhStageBasePlace:
		if e.hasAnySandstone(p) {
			return "starting-out-talking-to-lazim-while-holding-sandstone-for-the-body"
		}
		return "starting-out-talking-to-lazim-after-placing-the-sandstone-base"
	case stage == enakhStageStarted:
		if e.hasAnySandstone(p) {
			return "starting-out-talking-to-lazim-while-holding-sandstone-for-the-base"
		}
		return "starting-out-talking-to-lazim-again-before-accepting-the-quest"
	case e.hasBit(p, enakhBitDeclined):
		return "starting-out-talking-to-lazim-again-before-accepting-the-quest"
	}
	return "starting-out-talking-to-lazim"
}

func (e *enakhrasLament) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, stage := ctx.Player, e.stage(ctx.Player)
	variant := ""
	switch ctx.NpcID {
	case enakhLazimNPC:
		variant = e.lazimVariant(p)
	case enakhPentynNPC:
		if stage >= enakhStageComplete {
			variant = "standard-dialogue-after-completion-of-the-quest"
		} else {
			variant = "middle-floor-of-enakhra-s-temple-talking-to-pentyn"
		}
	case enakhBoneguardNPC:
		if stage < enakhStageComplete {
			variant = "middle-floor-of-enakhra-s-temple-talking-to-the-first-boneguard"
		}
	case enakhBoneguard2NPC:
		if stage >= enakhStageWallBuilt {
			variant = "middle-floor-of-enakhra-s-temple-talking-to-the-boneguard-after-finishing-the-wall"
		} else if stage < enakhStageComplete {
			variant = "middle-floor-of-enakhra-s-temple-talk-to-the-second-boneguard"
		}
	case enakhAkthanakosNPC:
		if stage < enakhStageComplete {
			variant = "middle-floor-of-enakhra-s-temple-talking-to-akthanakos-before-finishing-the-cutscene"
		}
	case enakhEnakhraNPC:
		if stage >= enakhStageWallAgree && stage < enakhStageComplete {
			variant = "middle-floor-of-enakhra-s-temple-talking-to-enakhra-after-the-second-boneguard"
		} else if stage < enakhStageComplete {
			variant = "middle-floor-of-enakhra-s-temple-talking-to-enakhra-before-the-second-boneguard"
		}
	default:
		return nil
	}
	if variant == "" {
		return nil
	}
	return plugins.DialogueVariantOnPage(enakhPage, variant)
}

func (e *enakhrasLament) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	owned := map[int]bool{enakhLazimNPC: true, enakhPentynNPC: true, enakhBoneguardNPC: true,
		enakhBoneguard2NPC: true, enakhEnakhraNPC: true, enakhAkthanakosNPC: true,
		enakhCrustNPC: true, enakhGrateNPC: true}
	if !owned[event.NpcID] {
		return nil
	}
	base, body := p81Attr(p, enakhAttrBaseKg), p81Attr(p, enakhAttrBodyKg)
	choice := p81Attr(p, enakhAttrHeadPick)
	food := e.food[p]
	switch event.StepID {
	case "yaY72t", "tP9pxd", "KtrrxI":
		return p81Answer(p81FreeSlots(p) <= 0)
	case "aOgB3U":
		return p81Answer(p81FreeSlots(p) > 0)
	case "u5ihBN", "teyOME":
		return p81Answer(p81Has(p, enakhSand10Item, 1))
	case "0uv69v", "kAy4qp":
		return p81Answer(p81Has(p, enakhSand5Item, 1))
	case "D9Ee_i", "0K-Gyp":
		return p81Answer(p81Has(p, enakhSand2Item, 1))
	case "6LjurH", "pQQspU":
		return p81Answer(p81Has(p, enakhSand1Item, 1))
	case "N_f_YA":
		return p81Answer(base == 0)
	case "P9kkT7":
		return p81Answer(base > 0)
	case "JCbk8g":
		return p81Answer(base < 32)
	case "r7_kHr":
		return p81Answer(base >= 32)
	case "CJoyax":
		return p81Answer(body == 0)
	case "Fg_7n6":
		return p81Answer(body > 0)
	case "OuWhWe":
		return p81Answer(body < 20)
	case "PkYWDq":
		return p81Answer(body >= 20)
	case "M6XzRN":
		return p81Answer(!p81Has(p, enakhLeftArmItem, 1) && !e.hasBit(p, enakhBitLeftArm))
	case "arsdof":
		return p81Answer(!p81Has(p, enakhRightArmItem, 1) && !e.hasBit(p, enakhBitRightArm))
	case "61YBoM":
		return p81Answer(!p81Has(p, enakhLeftLegItem, 1) && !e.hasBit(p, enakhBitLeftLeg))
	case "osLsmW":
		return p81Answer(!p81Has(p, enakhRightLegItem, 1) && !e.hasBit(p, enakhBitRightLeg))
	case "6IDCcx":
		return p81Answer(k132aQuestComplete(e.rt, p, "the_giant_dwarf"))
	case "KYhF8k", "jkM8AT":
		return p81Answer(choice == 1)
	case "pggC4K", "_TJLa8":
		return p81Answer(choice != 1)
	case "LzHrQ-", "GT2oyz":
		return p81Answer(choice == 2)
	case "-HBeT_", "WCddst":
		return p81Answer(choice != 2)
	case "-td9Ge", "-FLSdZ":
		return p81Answer(choice == 3)
	case "29YIki", "TrsTIB":
		return p81Answer(choice != 3)
	case "FG2oTI", "WhFQwT":
		return p81Answer(choice == 4)
	case "uY2sZo", "JhuK2G":
		return p81Answer(choice != 4)
	case "GO2zrU", "Nt6C09":
		return p81Answer(e.hasOriginalHead(p))
	case "JtVWqW":
		return p81Answer(e.recoverLimb(p, enakhRightArmItem, enakhBitRightArm))
	case "Ucblpq":
		return p81Answer(e.recoverLimb(p, enakhLeftArmItem, enakhBitLeftArm))
	case "RF36nt":
		return p81Answer(e.recoverLimb(p, enakhLeftLegItem, enakhBitLeftLeg))
	case "5cAG8a":
		return p81Answer(e.recoverLimb(p, enakhRightLegItem, enakhBitRightLeg))
	case "Y-IaPG":
		return p81Answer(!p81Has(p, enakhCamuletItem, 1) && !k132aBanked(p, enakhCamuletItem))
	case "VvEJ5Q":
		return p81Answer(!p81Has(p, enakhCamuletItem, 1) && k132aBanked(p, enakhCamuletItem))
	case "DSFW44":
		return p81Answer(p81Has(p, enakhCamuletItem, 1))
	case "X4KEXi":
		return p81Answer(p81Attr(p, enakhAttrUnlim) > 0)
	case "YxdsZN":
		return p81Answer(!p81Has(p, enakhCoinsItem, 1000000))
	case "aGRJAj":
		return p81Answer(food == "bread" || food == "pie")
	case "52e0HN":
		return p81Answer(food == "pizza")
	case "qZ7QjF":
		return p81Answer(food == "cake")
	case "NdPCmi":
		return p81Answer(food == "potato")
	case "P9T1j0":
		return p81Answer(food == "potato-topping")
	case "M80poM":
		return p81Answer(food == "cabbage")
	case "FgG8o6":
		return p81Answer(food == "vegetable")
	case "a66xwN":
		return p81Answer(food == "meat")
	case "xDeJht":
		return p81Answer(food == "half-eaten")
	case "NuanCj":
		return p81Answer(food == "gnome")
	case "xED9Ci":
		return p81Answer(food == "other")
	case "3nXpnK":
		return p81Answer(food == "inedible")
	case "5KtWbx":
		return p81Answer(food != "" && !enakhFoodAccepted(food))
	case "_9qyGz":
		return p81Answer(enakhFoodAccepted(food))
	case "GtbjJ2", "EgNB8X":
		protect := game.PrayerActive(&p.Mobile, game.PrayerProtectFromMelee)
		if event.StepID == "GtbjJ2" {
			return p81Answer(!protect)
		}
		return p81Answer(protect)
	}
	return nil
}

func enakhFoodAccepted(key string) bool {
	switch key {
	case "bread", "pie", "pizza", "cake", "potato-topping":
		return true
	}
	return false
}
func (e *enakhrasLament) recoverLimb(p *game.Player, item, bit int) bool {
	// Lost-limb re-grant: only when taken before and not held.
	if e.hasBit(p, bit) && !p81Has(p, item, 1) && e.stage(p) >= enakhStageBriefed {
		return enakhGive(p, item)
	}
	return false
}

func (e *enakhrasLament) handInSandstone(p *game.Player, base bool) {
	attr, target, block, stage := enakhAttrBodyKg, 20, enakhSand20Item, enakhStageBodyBlock
	if base {
		attr, target, block, stage = enakhAttrBaseKg, 32, enakhSand32Item, enakhStageBaseBlock
	}
	total := p81Attr(p, attr)
	for item, kg := range enakhSandKg {
		for total < target && p81Has(p, item, 1) {
			p81Delete(p, item, 1)
			total += kg
		}
	}
	if total > target {
		total = target
	}
	p.SetAttribute(attr, total)
	if total >= target && !p81Has(p, block, 1) && enakhGive(p, block) {
		e.advance(p, stage)
	}
	e.sendAux(p)
}

func (e *enakhrasLament) takeLimb(p *game.Player, item, bit int) bool {
	if e.stage(p) < enakhStageBriefed || e.hasBit(p, bit) || p81Has(p, item, 1) {
		return false
	}
	if !enakhGive(p, item) {
		return false
	}
	e.setBit(p, bit)
	if e.bits(p)&enakhAllLimbs == enakhAllLimbs {
		e.advance(p, enakhStageLimbs)
	}
	return true
}

func (e *enakhrasLament) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID == enakhBoneguard2NPC {
		if (event.Option == "Okay, I'll start building." || event.Option == "Of course, I'll help you out.") &&
			e.stage(p) >= enakhStageBoneguard {
			e.advance(p, enakhStageWallAgree)
		}
		return
	}
	if event.NPCID != enakhLazimNPC {
		return
	}
	switch event.StepID {
	case "u5ihBN", "0uv69v", "D9Ee_i", "6LjurH":
		e.handInSandstone(p, true)
		return
	case "teyOME", "kAy4qp", "0K-Gyp", "pQQspU":
		e.handInSandstone(p, false)
		return
	case "M6XzRN":
		e.takeLimb(p, enakhLeftArmItem, enakhBitLeftArm)
		return
	case "arsdof":
		e.takeLimb(p, enakhRightArmItem, enakhBitRightArm)
		return
	case "61YBoM":
		e.takeLimb(p, enakhLeftLegItem, enakhBitLeftLeg)
		return
	case "osLsmW":
		e.takeLimb(p, enakhRightLegItem, enakhBitRightLeg)
		return
	}
	switch event.Option {
	case "Of course!", "Okay, I'll get on with it.":
		if e.stage(p) == 0 {
			if missing := e.missingSkills(p); len(missing) > 0 {
				for _, m := range missing {
					p.SendMessage("You need a " + m + " to start this quest.")
				}
				return
			}
			e.quest.SetStage(p, enakhStageStarted)
			e.sendAux(p)
		}
	case "I don't know, that sounds like a lot of work.":
		e.setBit(p, enakhBitDeclined)
	case "I think it should have your head.", "The head of Lazim, the sculptor":
		e.pickHead(p, 1)
	case "I'll use Zamorak's head for the statue.", "The head of the god Zamorak":
		e.pickHead(p, 2)
	case "I'll use Icthlarin's head for the statue.", "The head of the god Icthlarin":
		e.pickHead(p, 3)
	case "I'll use a camel's head for the statue.", "The head of a camel":
		e.pickHead(p, 4)
	case "Do you know where the statue's head is?":
		if e.stage(p) >= enakhStageBriefed {
			e.setBit(p, enakhBitHeadTold)
		}
	case "Okay, here's one million coins.":
		if p81Has(p, enakhCoinsItem, 1000000) {
			p81Delete(p, enakhCoinsItem, 1000000)
			p.SetAttribute(enakhAttrUnlim, 1)
		}
	}
}
func (e *enakhrasLament) pickHead(p *game.Player, choice int) {
	p.SetAttribute(enakhAttrHeadPick, choice)
	e.setBit(p, enakhBitHeadTold)
	if item := enakhHeads[choice]; p81Has(p, item, 1) {
		p.SetAttribute(enakhAttrHeadMade, choice)
		e.advance(p, enakhStageHeadMade)
	}
}

func (e *enakhrasLament) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "ARRUvf":
		event.Handled = true
		e.setBit(p, enakhBitHeadPlace)
		e.advance(p, enakhStageInTemple)
		e.ensureTempleNPCs(p)
		p81Move(p, enakhTempleArrival)
	case "AdRB_B":
		if event.NPCID == enakhBoneguardNPC {
			if !e.hasBit(p, enakhBitBoneMet) {
				e.setBit(p, enakhBitBoneMet)
			} else {
				p.SendMessage("You need to cast Crumble Undead on the boneguard.")
			}
		}
	case "tAjTwX":
		e.ensureTempleNPCs(p)
	case "qFz3o_":
		event.Handled, event.End = true, true
		if e.stage(p) >= enakhStageWallBuilt && !e.quest.IsComplete(p) {
			e.quest.Complete(p, CompleteOptions{})
			e.removeNPC(p, enakhAkthanakosNPC)
			e.removeNPC(p, enakhEnakhraNPC)
		}
	case "BNC2HB":
		if !p81Has(p, enakhCamuletItem, 1) && p81FreeSlots(p) > 0 {
			p81Give(p, enakhCamuletItem, 1)
		}
	}
}

func (e *enakhrasLament) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event.Player == nil || event.NPCID != enakhLazimNPC {
		return
	}
	p := event.Player
	if e.stage(p) == enakhStageInTemple &&
		strings.Contains(event.Text, "statue's limbs and not yours") {
		event.After = func() {
			if e.stage(p) == enakhStageInTemple {
				e.quest.SetStage(p, enakhStageBriefed)
				e.sendAux(p)
			}
		}
	}
	if e.stage(p) >= enakhStageComplete && p81Attr(p, enakhAttrPost) == 0 &&
		strings.Contains(event.Text, "Zamorak") {
		event.After = func() { p.SetAttribute(enakhAttrPost, 1) }
	}
	if strings.Contains(event.Text, "[1-32]") {
		base := p81Attr(p, enakhAttrBaseKg)
		n := base
		if strings.Contains(strings.ToLower(event.Text), "more") {
			n = 32 - base
			if n < 0 {
				n = 0
			}
		}
		event.Text = strings.ReplaceAll(event.Text, "[1-32]", itoa(n))
	}
	if strings.Contains(event.Text, "[1-20]") {
		body := p81Attr(p, enakhAttrBodyKg)
		n := body
		if strings.Contains(strings.ToLower(event.Text), "more") {
			n = 20 - body
			if n < 0 {
				n = 0
			}
		}
		event.Text = strings.ReplaceAll(event.Text, "[1-20]", itoa(n))
	}
}

func (e *enakhrasLament) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	other := -1
	if event.UsedItemID == enakhChiselItem {
		other = event.UsedWithItemID
	} else if event.UsedWithItemID == enakhChiselItem {
		other = event.UsedItemID
	}
	if other < 0 {
		return
	}
	switch other {
	case enakhSand32Item:
		event.Handled = true
		if p81Has(p, other, 1) {
			p81Delete(p, other, 1)
			if enakhGive(p, enakhBaseItem) {
				e.advance(p, enakhStageBaseMade)
				e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "starting-out-using-chisel-on-the-sandstone-32kg", nil)
			}
		}
	case enakhSand20Item:
		event.Handled = true
		if p81Has(p, other, 1) {
			p81Delete(p, other, 1)
			if enakhGive(p, enakhBodyItem) {
				e.advance(p, enakhStageBodyMade)
				e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "starting-out-using-chisel-on-the-sandstone-20kg", nil)
			}
		}
	case enakhSand10Item, enakhSand5Item, enakhSand2Item:
		event.Handled = true
		splits := map[int][][2]int{enakhSand10Item: {{enakhSand5Item, 2}},
			enakhSand5Item: {{enakhSand2Item, 2}, {enakhSand1Item, 1}}, enakhSand2Item: {{enakhSand1Item, 2}}}
		if !p81Has(p, other, 1) {
			return
		}
		slots := -1
		for _, s := range splits[other] {
			slots += s[1]
		}
		if p81FreeSlots(p) < slots {
			p.SendMessage("You don't have enough inventory space.")
			return
		}
		p81Delete(p, other, 1)
		for _, s := range splits[other] {
			p81Give(p, s[0], s[1])
		}
	case enakhGraniteItem:
		event.Handled = true
		if !p81Has(p, other, 1) {
			return
		}
		if p81Has(p, enakhMouldItem, 1) {
			p81Delete(p, other, 1)
			p81Delete(p, enakhMouldItem, 1)
			if enakhGive(p, enakhHeadCavityItem) {
				e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "middle-floor-of-enakhra-s-temple-using-chisel-on-granite-5kg-while-holding-the-mould", nil)
			}
			return
		}
		if e.stage(p) < enakhStageChiselled {
			return
		}
		// Carving the chosen head: silent swap (transcript
		// marks these results missing upstream).
		choice := p81Attr(p, enakhAttrHeadPick)
		if choice == 0 {
			choice = 1
		}
		p81Delete(p, other, 1)
		if enakhGive(p, enakhHeads[choice]) {
			p.SetAttribute(enakhAttrHeadMade, choice)
			e.advance(p, enakhStageHeadMade)
		}
	}
}

func (e *enakhrasLament) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, obj, item := event.Player, event.ObjectID, event.ItemID
	switch {
	case enakhStatueObjs[obj] && item == enakhBaseItem:
		event.Handled = true
		if e.stage(p) >= enakhStageBaseMade && p81Has(p, item, 1) {
			p81Delete(p, item, 1)
			e.advance(p, enakhStageBasePlace)
		}
	case enakhStatueObjs[obj] && item == enakhBodyItem:
		event.Handled = true
		if e.stage(p) >= enakhStageBodyMade && p81Has(p, item, 1) {
			p81Delete(p, item, 1)
			e.advance(p, enakhStageBodyPlace)
		}
	case enakhStatueObjs[obj] && item == enakhChiselItem:
		event.Handled = true
		if e.stage(p) == enakhStageBodyPlace {
			e.advance(p, enakhStageChiselled)
		}
	case enakhStatueObjs[obj] && e.hasOriginalHead(p) && enakhHeads[p81Attr(p, enakhAttrHeadMade)] == item:
		event.Handled = true
		if e.stage(p) < enakhStageHeadMade || !p81Has(p, item, 1) {
			return
		}
		if p81Attr(p, enakhAttrHeadMade) != p81Attr(p, enakhAttrHeadPick) || !e.hasBit(p, enakhBitHeadTold) {
			e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "starting-out-using-the-head-on-the-statue-before-talking-to-lazim", nil)
			return
		}
		p81Delete(p, item, 1)
		e.setBit(p, enakhBitHeadPlace)
		e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "starting-out-using-the-head-on-the-statue-after-confirming-it-with-lazim", nil)
	case enakhFallenObjs[obj] && item == enakhChiselItem:
		event.Handled = true
		if e.stage(p) >= enakhStageBriefed {
			e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "bottom-floor-of-enakhra-s-temple-using-chisel-on-the-fallen-statue", nil)
		}
	case obj == 10988 || obj == 10989: // pedestal
		event.Handled = true
		e.pedestalItem(p, item)
	case enakhWallObjs[obj]:
		event.Handled = true
		e.wallItem(p, item)
	default:
		if brazier, ok := enakhBrazierTiles[[2]int{event.Location.X, event.Location.Y}]; ok && obj == 11017 {
			event.Handled = true
			if brazier.fuel == item && p81Has(p, item, 1) {
				p81Delete(p, item, 1)
				e.setBit(p, brazier.bit)
				e.checkGlobes(p)
				e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "middle-floor-of-enakhra-s-temple-using-items-on-braziers", nil)
			}
		}
	}
}

func (e *enakhrasLament) pedestalItem(p *game.Player, item int) {
	switch item {
	case enakhSoftClayItem:
		if p81Has(p, item, 1) {
			p81Delete(p, item, 1)
			e.setBit(p, enakhBitMould)
			enakhGive(p, enakhMouldItem)
			e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "middle-floor-of-enakhra-s-temple-using-soft-clay-on-the-pedestal", nil)
		}
	case enakhHeadCavityItem:
		if p81Has(p, item, 1) {
			p81Delete(p, item, 1)
			enakhGive(p, enakhMaskItem)
			e.advance(p, enakhStagePedestal)
			e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "middle-floor-of-enakhra-s-temple-using-the-stone-head-cavity-on-the-pedestal", nil)
		}
	case enakhHeadCamelItem:
		e.setBit(p, enakhBitTriedHead)
	}
}

func (e *enakhrasLament) wallItem(p *game.Player, item int) {
	if e.stage(p) < enakhStageWallAgree {
		return
	}
	if _, isSand := enakhSandKg[item]; isSand || item == enakhSand20Item || item == enakhSand32Item {
		if p81Has(p, item, 1) {
			p81Delete(p, item, 1)
			taken := p81Attr(p, enakhAttrWall) + 1
			p.SetAttribute(enakhAttrWall, taken)
			if taken >= 3 {
				e.setBit(p, enakhBitWallPlace)
			}
			e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "middle-floor-of-enakhra-s-temple-using-sandstone-on-the-wall", nil)
			e.sendAux(p)
		}
		return
	}
	if item == enakhChiselItem && e.hasBit(p, enakhBitWallPlace) {
		e.advance(p, enakhStageWallBuilt)
		e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "middle-floor-of-enakhra-s-temple-finishing-the-wall", nil)
	}
}

func (e *enakhrasLament) checkGlobes(p *game.Player) {
	// Smoke lights once all six braziers burn; shadow/blood/
	// ice come from their own puzzles.
	if e.bits(p)&enakhBraziers == enakhBraziers {
		e.setBit(p, enakhBitShadow)
	}
	if e.bits(p)&enakhGlobes == enakhGlobes {
		e.advance(p, enakhStageElements)
	}
}

func enakhFoodCategory(item int) string {
	switch {
	case item == 2309:
		return "bread"
	case item == 2289 || item == 2293 || item == 2297 || item == 2301:
		return "pizza"
	case item == 1891 || item == 1897:
		return "cake"
	case item == 6701:
		return "potato"
	case item >= 6703 && item <= 7060 && (item == 6703 || item == 6705 || item == 7054 || item == 7056 || item == 7058 || item == 7060):
		return "potato-topping"
	case item == 1965:
		return "cabbage"
	}
	return "other"
}

func (e *enakhrasLament) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.NpcID != enakhPentynNPC {
		return
	}
	p := event.Player
	key := enakhFoodCategory(event.ItemID)
	e.food[p] = key
	event.Handled = true
	if enakhFoodAccepted(key) && p81Has(p, event.ItemID, 1) {
		p81Delete(p, event.ItemID, 1)
		e.setBit(p, enakhBitBlood)
		e.checkGlobes(p)
	}
	e.rt.startTranscript(p, enakhPentynNPC, enakhPage, "middle-floor-of-enakhra-s-temple-using-food-on-pentyn", nil)
}

// handleMagicHit stands in for onSpellOnNpc (no Go hook):
// a magic hit on the puzzle NPC resolves its puzzle.
func (e *enakhrasLament) handleMagicHit(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.CombatType != plugins.CombatTypeMagic || !event.Accurate {
		return
	}
	p, npc := event.Attacker.AsPlayer(), event.Target.AsNPC()
	if p == nil || npc == nil || e.stage(p) < enakhStageInner {
		return
	}
	switch npc.ID {
	case enakhBoneguardNPC:
		if e.hasBit(p, enakhBitBoneMet) && e.stage(p) < enakhStageBoneguard {
			e.removeNPC(p, enakhBoneguardNPC)
			e.advance(p, enakhStageBoneguard)
			e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "middle-floor-of-enakhra-s-temple-casting-crumble-undead-on-the-boneguard", nil)
		}
	case enakhGrateNPC:
		if !e.hasBit(p, enakhBitSmoke) {
			e.setBit(p, enakhBitSmoke)
			e.checkGlobes(p)
			e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "middle-floor-of-enakhra-s-temple-casting-wind-bolt-blast-wave-or-surge-on-furnace-grate", nil)
		}
	case enakhCrustNPC:
		if !e.hasBit(p, enakhBitIce) {
			e.setBit(p, enakhBitIce)
			e.removeNPC(p, enakhCrustNPC)
			e.checkGlobes(p)
			e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "middle-floor-of-enakhra-s-temple-cast-fire-bolt-blast-wave-or-surge-on-crust-of-ice", nil)
		}
	}
}

func (e *enakhrasLament) handleObjectInteraction(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, obj := event.Player, event.ObjectID
	option := strings.ToLower(event.Option)
	if sigil, ok := enakhSigilPedestals[obj]; ok {
		if e.stage(p) >= enakhStageDoors && !p81Has(p, sigil, 1) && enakhGive(p, sigil) {
			e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "bottom-floor-of-enakhra-s-temple-take-sigil-from-pedestal", nil)
		}
		return true
	}
	switch obj {
	case 34663: // rubble: take a wall rock (sandstone)
		if e.stage(p) >= enakhStageWallAgree {
			enakhGive(p, enakhSand5Item)
		}
		return true
	case 11017: // brazier investigate
		e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "middle-floor-of-enakhra-s-temple-investigating-braziers", nil)
		return true
	case 11005: // magic barrier
		if e.stage(p) >= enakhStageElements || e.bits(p)&enakhGlobes == enakhGlobes {
			e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "middle-floor-of-enakhra-s-temple-pass-through-magic-barrier", nil)
			p81Move(p, game.Location{X: 3104, Y: 9307, Z: 2})
		} else {
			p.SendMessage("A magical barrier blocks your way.")
		}
		return true
	case 10950: // sand pile climb out
		if strings.Contains(option, "climb") {
			p81Move(p, game.Location{X: 3191, Y: 2926, Z: 0})
			return true
		}
	}
	if entrance, ok := enakhEntrances[obj]; ok {
		if e.stage(p) < enakhStageInTemple {
			p.SendMessage("You can't enter there yet.")
			return true
		}
		if entrance.bit != 0 {
			p.SetAttribute(enakhAttrEntrance, p81Attr(p, enakhAttrEntrance)|entrance.bit)
		}
		e.ensureTempleNPCs(p)
		p81Move(p, entrance.inside)
		e.sendAux(p)
		return true
	}
	return false
}

func (e *enakhrasLament) handleDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	if door, ok := enakhLimbDoorMap[event.ObjectID]; ok {
		event.Handled = true
		if e.hasBit(p, door.bit) {
			return
		}
		if e.stage(p) < enakhStageBriefed || !p81Has(p, door.item, 1) {
			p.SendMessage("The door won't budge.")
			return
		}
		p81Delete(p, door.item, 1)
		e.setBit(p, door.bit)
		if e.bits(p)&enakhLimbDoors == enakhLimbDoors {
			e.advance(p, enakhStageDoors)
		}
		e.rt.startTranscript(p, enakhLazimNPC, enakhPage, door.variant, nil)
		return
	}
	if door, ok := enakhInnerDoorMap[event.ObjectID]; ok {
		event.Handled = true
		if e.hasBit(p, door.bit) {
			return
		}
		if !p81Has(p, door.sigil, 1) {
			p.SendMessage("You need the right sigil for this door.")
			return
		}
		p81Delete(p, door.sigil, 1)
		e.setBit(p, door.bit)
		if e.bits(p)&enakhInnerDoors == enakhInnerDoors {
			e.advance(p, enakhStageInner)
		}
		e.rt.startTranscript(p, enakhLazimNPC, enakhPage, "bottom-floor-of-enakhra-s-temple-placing-sigil-in-the-door", nil)
	}
}

func (e *enakhrasLament) ensureTempleNPCs(p *game.Player) {
	if e.stage(p) < enakhStageInTemple || len(e.npcs[p]) > 0 {
		return
	}
	spawns := []struct {
		id  int
		loc game.Location
	}{
		{enakhLazimNPC, game.Location{X: 3131, Y: 9320, Z: 0}},
		{enakhBoneguardNPC, game.Location{X: 3104, Y: 9307, Z: 2}},
		{enakhBoneguard2NPC, game.Location{X: 3105, Y: 9297, Z: 1}},
		{enakhEnakhraNPC, game.Location{X: 3104, Y: 9286, Z: 1}},
		{enakhAkthanakosNPC, game.Location{X: 3105, Y: 9297, Z: 1}},
		{enakhCrustNPC, game.Location{X: 3092, Y: 9308, Z: 1}},
		{enakhGrateNPC, game.Location{X: 3116, Y: 9323, Z: 1}},
	}
	for _, s := range spawns {
		if npc := k132aSpawnOwner(e.api, s.id, s.loc, p); npc != nil {
			e.npcs[p] = append(e.npcs[p], npc)
		}
	}
}
func (e *enakhrasLament) removeNPC(p *game.Player, id int) {
	kept := e.npcs[p][:0]
	for _, npc := range e.npcs[p] {
		if npc.ID == id {
			e.api.RemoveNpc(npc)
		} else {
			kept = append(kept, npc)
		}
	}
	e.npcs[p] = kept
}
func (e *enakhrasLament) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	e.sendAux(event.Player)
	e.ensureTempleNPCs(event.Player)
}
func (e *enakhrasLament) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	for _, npc := range e.npcs[event.Player] {
		e.api.RemoveNpc(npc)
	}
	delete(e.npcs, event.Player)
	delete(e.food, event.Player)
}

func (e *enakhrasLament) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= enakhStageComplete:
		return []string{"<str>I built Lazim's statue and fell into Enakhra's temple.</str>",
			"<str>I freed the boneguards and finished the wall.</str>", "", "<col=ff0000>QUEST COMPLETE!</col>"}
	case stage >= enakhStageWallBuilt:
		return []string{"<str>The wall is finished.</str>", "", "I should speak to the <col=800000>boneguard</col>."}
	case stage >= enakhStageWallAgree:
		return []string{"I agreed to build the wall. I need <col=800000>sandstone</col>",
			"from the <col=800000>rubble</col>, then trim it with a <col=800000>chisel</col>."}
	case stage >= enakhStageBoneguard:
		return []string{"<str>I freed the first boneguard.</str>", "", "I should talk to the other <col=800000>boneguard</col>."}
	case stage >= enakhStageElements:
		return []string{"The four globes are lit. I can pass the <col=800000>magic barrier</col>",
			"and cast <col=800000>Crumble Undead</col> on the boneguard."}
	case stage >= enakhStagePedestal:
		return []string{"I should solve the four element puzzles around the temple."}
	case stage >= enakhStageInner:
		return []string{"I should use <col=800000>soft clay</col> on the <col=800000>pedestal</col>."}
	case stage >= enakhStageDoors:
		return []string{"I should take the four <col=800000>sigils</col> and open the inner doors."}
	case stage >= enakhStageBriefed:
		return []string{"Lazim wants the statue's <col=800000>limbs</col> from the fallen statue,",
			"each used on its matching door."}
	case stage >= enakhStageInTemple:
		return []string{"I fell into the temple. I should talk to <col=800000>Lazim</col>."}
	case stage >= enakhStageHeadMade:
		return []string{"I should show the head to <col=800000>Lazim</col>, then place it on the statue."}
	case stage >= enakhStageChiselled:
		return []string{"Lazim wants a head carved from <col=800000>granite</col> with a chisel."}
	case stage >= enakhStageBodyPlace:
		return []string{"I should chisel the statue."}
	case stage >= enakhStageBasePlace:
		return []string{"Lazim needs 20kg of <col=800000>sandstone</col> for the body.",
			"Handed in: " + itoa(p81Attr(p, enakhAttrBodyKg)) + "/20kg."}
	case stage >= enakhStageStarted:
		return []string{"Lazim needs 32kg of <col=800000>sandstone</col> for the base.",
			"Handed in: " + itoa(p81Attr(p, enakhAttrBaseKg)) + "/32kg."}
	}
	return []string{"I can start this quest by talking to <col=800000>Lazim</col>",
		"in the desert south-east of <col=800000>Pollnivneach</col>.", "",
		"I need 50 Crafting, 45 Firemaking, 43 Prayer and 39 Magic."}
}

func registerEnakhrasLament(rt *runtime, api *plugins.Api) *enakhrasLament {
	e := &enakhrasLament{rt: rt, api: api, npcs: map[*game.Player][]*game.NPC{}, food: map[*game.Player]string{}}
	e.quest = rt.registerQuest(api, QuestDef{
		Key: "enakhras_lament", Name: enakhPage, VarpID: enakhVarp, HasVarp: true,
		VarbitID: enakhVarbit, HasVarbit: true,
		StartedValue: intPtr(enakhStageStarted), CompletionValue: intPtr(enakhStageComplete),
		VarbitValue: func(stage int, p *game.Player) int {
			switch {
			case stage >= enakhStageComplete:
				return 70
			case stage >= enakhStageWallAgree:
				return 60
			case stage >= enakhStageBoneguard:
				return 50
			case stage >= enakhStageElements:
				return 40
			case stage >= enakhStagePedestal:
				return 30
			case stage >= enakhStageInTemple:
				return 20
			case stage >= enakhStageStarted:
				return 10
			}
			return 0
		},
		QuestPoints: 2,
		XPRewards: []XPReward{
			{SkillID: game.SkillCrafting, Amount: 7000, Label: "Crafting"},
			{SkillID: game.SkillMining, Amount: 7000, Label: "Mining"},
			{SkillID: game.SkillFiremaking, Amount: 7000, Label: "Firemaking"},
			{SkillID: game.SkillMagic, Amount: 7000, Label: "Magic"},
		},
		RewardItemID: intPtr(enakhCamuletItem), RewardItemLabel: "1 Camulet",
		OtherRewards: []string{"A camel mask can be made at the temple pedestal"},
		BuildJournal: e.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillCrafting, 7000)
			p.Skills().AddExperiences(game.SkillMining, 7000)
			p.Skills().AddExperiences(game.SkillFiremaking, 7000)
			p.Skills().AddExperiences(game.SkillMagic, 7000)
		},
	})
	for _, attr := range []string{enakhAttrBits, enakhAttrBaseKg, enakhAttrBodyKg, enakhAttrHeadPick,
		enakhAttrHeadMade, enakhAttrWall, enakhAttrUnlim} {
		api.PersistAttribute(attr)
	}
	api.PersistAttribute(enakhAttrPost, 0)
	api.PersistAttribute(enakhAttrEntrance, 0)
	api.OnPlayerLogin(e.handleLogin)
	api.OnPlayerLogout(e.handleLogout)
	api.OnNpcDialogueVariant(e.selectVariant)
	api.OnNpcDialogueCondition(e.answerCondition)
	api.OnCustomEvent("npc-dialogue:line", e.handleLine)
	api.OnCustomEvent("npc-dialogue:choice", e.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", e.handleAction)
	api.OnCustomEvent("door:toggle", e.handleDoorToggle)
	api.OnItemOnItem(e.handleItemOnItem, nil)
	noted := false
	api.OnItemOnObject(e.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(e.handleItemOnNpc, nil)
	api.OnCombatHitDamage(e.handleMagicHit)
	api.OnObjectInteraction(func(event *plugins.ObjectInteractionEvent) {
		if e.handleObjectInteraction(event) {
			event.Handled = true
		}
	})
	return e
}

package quests

import (
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Cold War (members), ported from ColdWar.Quest.js
// (1,933 lines).
//
// Stages (varbit 3293, varp 968): 1 started, 2 materials,
// 3 hide built, 4 hide covered, 5 observed, 6 planned, 7
// suit, 8 second iceberg, 9 zoo test, 10 zoo report, 11
// Lumbridge, 12 sheep greeted, 13 phrase hint, 14 phrase,
// 15 sheep task, 16 Fred done, 17 outpost known, 18
// entry, 19 ask ID, 20 trading, 21 ID, 22 entered, 23
// debriefed, 24 course, 25 army, 26 bards, 27 instruments,
// 28 bards done, 29 caught, 130 escaped, 135 complete.
//
// Rewards: 1 QP, 5,000 Agility, 2,000 Crafting, 1,500
// Construction XP, penguin suits + agility course.
//
// Gaps (upstream's): no player transmog ("in suit" is a
// persisted flag mirrored to varbit 3306); the emote
// interface is chained chatbox prompts; the suit can be
// assembled by using the clockwork book on its parts; the
// agility course hops along its objects and never fails.

const (
	coldPage      = "Cold War"
	coldVarp      = 968
	coldVarbit    = 3293
	coldLarryZoo  = 827
	coldLarryRel  = 828
	coldLarryIce  = 829
	coldLarryFarm = 1980

	coldStageStarted    = 1
	coldStageMaterials  = 2
	coldStageHideBuilt  = 3
	coldStageHideCover  = 4
	coldStageObserved   = 5
	coldStagePlanned    = 6
	coldStageSuit       = 7
	coldStageSecondIce  = 8
	coldStageZooTest    = 9
	coldStageZooReport  = 10
	coldStageLumbridge  = 11
	coldStageSheepGreet = 12
	coldStagePhraseHint = 13
	coldStagePhrase     = 14
	coldStageSheepTask  = 15
	coldStageFredDone   = 16
	coldStageOutpost    = 17
	coldStageEntry      = 18
	coldStageAskID      = 19
	coldStageTrading    = 20
	coldStageID         = 21
	coldStageEntered    = 22
	coldStageDebriefed  = 23
	coldStageCourse     = 24
	coldStageArmy       = 25
	coldStageBards      = 26
	coldStageInstrum    = 27
	coldStageBardsDone  = 28
	coldStageCaught     = 29
	coldStageEscaped    = 130
	coldStageComplete   = 135

	coldOakPlankItem   = 8778
	coldNailsItem      = 1539
	coldHammerItem     = 2347
	coldSpadeItem      = 952
	coldPlankItem      = 960
	coldSilkItem       = 950
	coldClockworkItem  = 8792
	coldSteelBarItem   = 2353
	coldRawCodItem     = 341
	coldSwampTarItem   = 1939
	coldFeatherItem    = 314
	coldMahoganyItem   = 8782
	coldLeatherItem    = 1741
	coldBongosItem     = 10592
	coldCowbellsItem   = 10593
	coldBookItem       = 10594
	coldSuitItem       = 10595
	coldSuitWoundItem  = 10596
	coldReportArdItem  = 10597
	coldReportLumItem  = 10598
	coldReportFakeItem = 10599
	coldKgpIDItem      = 10600

	coldAttrHide      = "quest.cold_war.hide"
	coldAttrFarmer    = "quest.cold_war.farmer"
	coldAttrGreeting  = "quest.cold_war.greeting"
	coldAttrGreetProg = "quest.cold_war.greeting-progress"
	coldAttrSuit      = "quest.cold_war.in-suit"
	coldAttrSuitEver  = "quest.cold_war.suit-worn"
	coldAttrObserved  = "quest.cold_war.observed-talked"
	coldAttrPhraseTry = "quest.cold_war.phrase-attempted"
	coldAttrZooGreet  = "quest.cold_war.zoo-greeted"
	coldAttrSheepGr   = "quest.cold_war.sheep-greeted"
	coldAttrKgpGreet  = "quest.cold_war.kgp-greeted"
	coldAttrNoodle    = "quest.cold_war.noodle-asked"
	coldAttrKgp       = "quest.cold_war.kgp"
	coldAttrDwarfFly  = "quest.cold_war.dwarf-fly"
	coldAttrBalloon   = "quest.cold_war.balloon-fly"
	coldAttrKills     = "quest.cold_war.icelord-kills"
	coldAttrHops      = "quest.cold_war.course-hops"
)

var (
	coldLarryNPCs   = map[int]bool{coldLarryZoo: true, coldLarryRel: true, coldLarryIce: true, coldLarryFarm: true}
	coldPenguinNPCs = map[int]bool{830: true, 831: true, 832: true, 845: true, 849: true, 850: true, 851: true}
	coldIcelordNPCs = map[int]bool{852: true, 853: true, 854: true, 855: true}
	coldEmotes      = []string{"Shiver", "Cheer", "Spin", "Wave", "Clap", "Preen", "Bow", "Flap"}
	coldCourseObjs  = map[int]bool{21095: true, 21120: true, 21121: true, 21122: true, 21123: true,
		21124: true, 21126: true, 21127: true, 21128: true, 21129: true, 21130: true, 21131: true,
		21132: true, 21133: true, 21134: true, 21142: true, 21143: true, 21148: true, 21149: true,
		21150: true, 21151: true, 21152: true, 21153: true, 21154: true, 21155: true, 21156: true}

	coldIcebergLanding = game.Location{X: 2660, Y: 3989, Z: 1}
	coldRellekkaPier   = game.Location{X: 2707, Y: 3735, Z: 0}
	coldZooLanding     = game.Location{X: 2595, Y: 3265, Z: 0}
	coldOutpostEntry   = game.Location{X: 2656, Y: 10384, Z: 0}
	coldOutpostExit    = game.Location{X: 2666, Y: 3989, Z: 1}
	coldIcelordCage    = game.Location{X: 2647, Y: 10427, Z: 0}
	coldCourseStart    = game.Location{X: 2634, Y: 4054, Z: 0}
)

type coldWar struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	random func(int) int
}

func (c *coldWar) stage(p *game.Player) int { return c.quest.GetStage(p) }
func (c *coldWar) setStage(p *game.Player, stage int) {
	if c.stage(p) != stage {
		c.quest.SetStage(p, stage)
	}
	c.syncVarbits(p)
}
func (c *coldWar) advance(p *game.Player, stage int) {
	if c.stage(p) < stage {
		c.setStage(p, stage)
	}
}
func (c *coldWar) inSuit(p *game.Player) bool { return p81Flag(p, coldAttrSuit) }
func (c *coldWar) setInSuit(p *game.Player, on bool) {
	p81SetFlag(p, coldAttrSuit, on)
	c.syncVarbits(p)
}
func (c *coldWar) hideState(p *game.Player) int { return p81Attr(p, coldAttrHide) }
func (c *coldWar) setHideState(p *game.Player, v int) {
	p.SetAttribute(coldAttrHide, v)
	c.syncVarbits(p)
}
func (c *coldWar) meetsRequirements(p *game.Player) bool {
	s := p.Skills()
	return s.MaxLevel(game.SkillHunter) >= 10 && s.MaxLevel(game.SkillAgility) >= 30 &&
		s.MaxLevel(game.SkillCrafting) >= 30 && s.MaxLevel(game.SkillConstruction) >= 34 &&
		s.MaxLevel(game.SkillThieving) >= 15
}
func (c *coldWar) hasSuitItem(p *game.Player) bool {
	return p81Has(p, coldSuitItem, 1) || p81Has(p, coldSuitWoundItem, 1)
}
func coldAdd(p *game.Player, item int) {
	if !p81Has(p, item, 1) {
		p81Give(p, item, 1)
	}
}
func (c *coldWar) syncVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil || p == nil {
		return
	}
	greeting := c.greetingSequence(p)
	values := [][2]int{
		{3294, c.hideState(p)}, {3295, p81Attr(p, coldAttrFarmer)},
		{3296, boolInt(p81Flag(p, coldAttrDwarfFly))}, {3297, boolInt(p81Flag(p, coldAttrBalloon))},
		{3298, boolInt(c.stage(p) >= coldStageLumbridge && c.stage(p) < coldStageFredDone)},
		{3299, p81Attr(p, coldAttrKgp)},
		{3300, greeting[0]}, {3301, greeting[1]}, {3302, greeting[2]},
		{3306, boolInt(c.inSuit(p))},
	}
	for _, v := range values {
		sender.SendVarbit(v[0], v[1])
	}
}

// greetingSequence packs three emote indices base-8; -1 unset.
func (c *coldWar) greetingSequence(p *game.Player) [3]int {
	v := p81Attr(p, coldAttrGreeting)
	if v <= 0 {
		return [3]int{0, 0, 0}
	}
	v--
	return [3]int{v % 8, (v / 8) % 8, (v / 64) % 8}
}
func (c *coldWar) ensureGreeting(p *game.Player) [3]int {
	if p81Attr(p, coldAttrGreeting) <= 0 {
		seq := [3]int{c.random(8), c.random(8), c.random(8)}
		p.SetAttribute(coldAttrGreeting, 1+seq[0]+8*seq[1]+64*seq[2])
		return seq
	}
	return c.greetingSequence(p)
}

func (c *coldWar) beginGreeting(p *game.Player, context string) {
	seq := c.ensureGreeting(p)
	progress := 0
	p.SetAttribute(coldAttrGreetProg, 0)
	var prompt func()
	prompt = func() {
		pairs := make([]any, 0, 16)
		for i, name := range coldEmotes {
			idx := i
			pairs = append(pairs, name, plugins.PromptCallback(func(p *game.Player, _ int, _ string) {
				if idx != seq[progress] {
					p.SendMessage("That isn't the right greeting.")
					p.SetAttribute(coldAttrGreetProg, 0)
					return
				}
				progress++
				p.SetAttribute(coldAttrGreetProg, progress)
				if progress >= 3 {
					c.greetingSucceeded(p, context)
					return
				}
				prompt()
			}))
		}
		c.api.SendMultiChatboxPrompt(p, "Perform the penguin greeting:", pairs...)
	}
	prompt()
}

func (c *coldWar) greetingSucceeded(p *game.Player, context string) {
	switch context {
	case "zoo":
		p81SetFlag(p, coldAttrZooGreet, true)
		c.advance(p, coldStageZooReport)
		c.rt.startTranscript(p, 845, coldPage, "testing-the-suit-at-the-zoo-entering-the-cage-as-a-penguin", nil)
	case "sheep":
		p81SetFlag(p, coldAttrSheepGr, true)
		c.advance(p, coldStageSheepGreet)
		c.rt.startTranscript(p, 731, coldPage, "finding-the-outpost-greeting-the-sheep", nil)
	case "kgp":
		p81SetFlag(p, coldAttrKgpGreet, true)
		c.advance(p, coldStageAskID)
		c.rt.startTranscript(p, 841, coldPage, "entering-the-outpost-in-front-of-the-entrance", nil)
	}
}

func (c *coldWar) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || !coldLarryNPCs[ctx.NpcID] {
		return nil
	}
	p, stage := ctx.Player, c.stage(ctx.Player)
	atFarm := ctx.NpcID == coldLarryFarm
	atIceberg := ctx.NpcID == coldLarryIce ||
		(ctx.NPC != nil && ctx.NPC.Location().Z == 1 && ctx.NPC.Location().Y < 10000 && ctx.NPC.Location().Y > 3900)
	variant := ""
	switch {
	case stage >= coldStageComplete:
		switch {
		case atIceberg:
			variant = "standard-dialogue-at-the-iceberg-after-cold-war"
		case ctx.NpcID == coldLarryRel:
			variant = "standard-dialogue-at-rellekka-boat-after-cold-war"
		default:
			variant = "standard-dialogue-at-the-ardougne-zoo-after-cold-war"
		}
	case stage == 0:
		if ctx.NpcID == coldLarryRel {
			variant = "standard-dialogue-at-rellekka-boat-before-cold-war"
		} else {
			variant = "standard-dialogue-at-ardougne-zoo-before-cold-war"
		}
	case c.inSuit(p) && stage >= coldStageZooTest && stage <= coldStageZooReport:
		variant = "testing-the-suit-at-the-zoo-speaking-to-larry-at-ardougne-zoo-speaking-to-larry-while-in-the-suit"
	case atFarm || (stage >= coldStageLumbridge && stage <= coldStagePhraseHint):
		switch {
		case stage >= coldStageFredDone:
			variant = "finding-the-outpost-after-finding-the-outpost-s-location"
		case stage == coldStagePhrase:
			c.setStage(p, coldStageSheepTask)
			variant = "finding-the-outpost-after-obtaining-the-phrase"
		case stage == coldStageSheepGreet:
			c.setStage(p, coldStagePhraseHint)
			variant = "finding-the-outpost-returning-to-larry-about-a-secret-phrase"
		case stage == coldStagePhraseHint && p81Flag(p, coldAttrPhraseTry):
			variant = "finding-the-outpost-not-getting-the-phrase-from-the-zoo-penguin"
		case stage == coldStagePhraseHint:
			variant = "finding-the-outpost-returning-to-larry-about-a-secret-phrase"
		default:
			variant = "finding-the-outpost-searching-for-the-penguins-at-lumbridge"
		}
	case atIceberg:
		switch {
		case stage >= coldStageCaught:
			variant = "finishing-up-after-escaping-the-ice-lords"
		case stage >= coldStageBards && stage < coldStageBardsDone:
			if stage == coldStageBards {
				c.setStage(p, coldStageInstrum)
			}
			variant = "searching-for-the-secret-room-asking-penguins-in-a-room-nearby-about-the-door-asking-larry-about-the-cowbell-and-bongos"
		case stage >= coldStageArmy:
			variant = "searching-for-the-secret-room-speaking-to-larry-again-before-looking-for-the-war-room"
		case stage == coldStageCourse:
			c.setStage(p, coldStageArmy)
			variant = "inside-the-outpost-reporting-to-larry-after-finding-about-penguin-training"
		case stage >= coldStageAskID && stage <= coldStageDebriefed:
			variant = "entering-the-outpost-asking-larry-about-an-id"
		case stage == coldStageEntry || stage == coldStageOutpost:
			variant = "entering-the-outpost-speaking-to-larry"
		case stage == coldStagePlanned || stage == coldStageSuit:
			variant = "planning-the-infiltration-making-the-penguin-suit"
		case stage == coldStageSecondIce:
			variant = "planning-the-infiltration-second-iceberg-visit"
		case stage == coldStageZooTest || stage == coldStageZooReport:
			variant = "planning-the-infiltration-second-iceberg-visit-speaking-to-larry-again-without-leaving"
		case stage == coldStageHideCover:
			variant = "first-trip-to-the-iceberg-with-a-fully-built-hideout"
		case stage == coldStageHideBuilt:
			variant = "first-trip-to-the-iceberg-with-hideout-partially-built"
		case stage == coldStageObserved && p81Flag(p, coldAttrObserved):
			variant = "first-trip-to-the-iceberg-after-observing-the-penguins-speaking-to-larry-again-without-leaving"
		case stage == coldStageObserved:
			variant = "first-trip-to-the-iceberg-after-observing-the-penguins"
		default:
			variant = "first-trip-to-the-iceberg-before-building-the-hideout"
		}
	default:
		switch {
		case stage <= coldStageHideCover:
			variant = "getting-started-getting-materials-to-build-the-hideout"
		case stage == coldStageObserved || stage == coldStagePlanned:
			variant = "planning-the-infiltration-speaking-to-larry-at-the-zoo-or-relekka"
		case stage == coldStageSuit || stage == coldStageSecondIce:
			variant = "planning-the-infiltration-making-the-penguin-suit"
		case stage == coldStageZooReport:
			c.setStage(p, coldStageLumbridge)
			variant = "testing-the-suit-at-the-zoo-after-speaking-with-ardougne-zoo-s-penguins"
		case stage == coldStageZooTest:
			variant = "testing-the-suit-at-the-zoo-speaking-to-larry-at-ardougne-zoo"
		default:
			variant = "entering-the-outpost-speaking-to-larry"
		}
	}
	return plugins.DialogueVariantOnPage(coldPage, variant)
}

func (c *coldWar) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	owned := coldLarryNPCs[event.NpcID] || coldPenguinNPCs[event.NpcID] ||
		map[int]bool{731: true, 732: true, 841: true, 842: true, 844: true, 839: true, 840: true,
			847: true, 848: true, 834: true, 5842: true}[event.NpcID]
	if !owned {
		return nil
	}
	toolsFree := p.Equipment().ItemAt(game.WeaponSlot).ID() < 0 &&
		p.Equipment().ItemAt(game.ShieldSlot).ID() < 0
	capeFree := p.Equipment().ItemAt(game.CapeSlot).ID() < 0
	switch event.StepID {
	case "ckTrSI":
		return p81Answer(!c.meetsRequirements(p))
	case "RHMS4E":
		return p81Answer(!p81Has(p, coldOakPlankItem, 10))
	case "7OC0wq":
		return p81Answer(!p81Has(p, coldNailsItem, 10))
	case "moBm_9":
		return p81Answer(!p81Has(p, coldHammerItem, 1))
	case "75_MO0":
		return p81Answer(!c.hasSuitItem(p))
	case "jeoYJO":
		return p81Answer(p81Has(p, coldBookItem, 1))
	case "1ot_FT":
		return p81Answer(!toolsFree)
	case "WcD3jc":
		return p81Answer(!capeFree)
	case "-AeTOp", "h9KcXB":
		return p81Answer(k132aQuestComplete(c.rt, p, "between_a_rock"))
	case "zi6PiL", "8PxEDS":
		return p81Answer(k132aQuestComplete(c.rt, p, "enlightened_journey"))
	case "1aFyOj":
		return p81Answer(gardenWearing(p, gardenRingItem) || gardenWearing(p, gardenRingAItem))
	case "MO9fws":
		return p81Answer(p81Has(p, coldRawCodItem, 1))
	case "ylnoAH":
		return p81Answer(p81Attr(p, coldAttrFarmer) == 2)
	case "0rzTQg":
		return p81Answer(p81Attr(p, coldAttrFarmer) == 1)
	case "V7Cvsk":
		return p81Answer(!p81Has(p, coldKgpIDItem, 1))
	case "jdpWO4":
		return p81Answer(p81Has(p, coldKgpIDItem, 1))
	case "7YurS-":
		return p81Answer(p81Has(p, coldReportFakeItem, 1))
	case "uxzR9J":
		return p81Answer(!p81Has(p, coldSwampTarItem, 1) || !p81Has(p, coldFeatherItem, 5))
	case "auvLmd":
		return p81Answer(p81Has(p, coldSwampTarItem, 1) && !p81Has(p, coldFeatherItem, 5))
	case "FXHaid":
		return p81Answer(!p81Has(p, coldSwampTarItem, 1) && p81Has(p, coldFeatherItem, 5))
	case "csSSzj":
		return p81Answer(!p81Has(p, coldCowbellsItem, 1) && !p81Has(p, coldBongosItem, 1))
	case "Y-u_aN":
		return p81Answer(p81Has(p, coldCowbellsItem, 1) && !p81Has(p, coldBongosItem, 1))
	case "SvxKW_":
		return p81Answer(!p81Has(p, coldCowbellsItem, 1) && p81Has(p, coldBongosItem, 1))
	case "B-J5lc", "0BlU-b", "iWM-mB", "UiL_cZ", "ghtZ3I", "kVRwUH", "hyttwc", "zRlJMG",
		"wUChoz", "EXCxjt", "onaD4-", "AqgE_s", "QDQ2lw", "zFthiI", "A3AsaQ", "SJBE02",
		"aZzyQz", "ocmiwc", "CMMy1v", "yOzRyk":
		return p81Answer(false)
	}
	return nil
}

func (c *coldWar) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "919VsK":
		if c.meetsRequirements(p) {
			c.setStage(p, coldStageStarted)
		}
	case "_0WHki":
		c.setStage(p, coldStageMaterials)
		c.setHideState(p, 0)
		p81Move(p, coldIcebergLanding)
	case "TMchju":
		c.setHideState(p, 1)
		c.setStage(p, coldStageHideBuilt)
	case "WH_ZIo":
		c.setHideState(p, 2)
		c.setStage(p, coldStageHideCover)
	case "7rg9i8":
		c.ensureGreeting(p)
	case "bq2--X":
		seq := c.ensureGreeting(p)
		names := []string{coldEmotes[seq[0]], coldEmotes[seq[1]], coldEmotes[seq[2]]}
		p.SendMessage("The two penguins greet each other: " + strings.Join(names, ", ") + ".")
	case "oFxpz9":
		c.setStage(p, coldStageObserved)
	case "_0I9uW":
		c.setStage(p, coldStagePlanned)
		coldAdd(p, coldBookItem)
	case "2YQiy3":
		coldAdd(p, coldBookItem)
	case "rbWlqr":
		c.setHideState(p, 3)
		p.SetAttribute(coldAttrKgp, 0)
		c.setStage(p, coldStageSecondIce)
		p81Move(p, coldIcebergLanding)
	case "_5Rfk9":
		c.setStage(p, coldStageZooTest)
		p81Move(p, coldZooLanding)
	case "PCdoMg":
		p81Delete(p, coldSuitItem, 1)
		p81Delete(p, coldSuitWoundItem, 1)
		c.setInSuit(p, true)
		p81SetFlag(p, coldAttrSuitEver, true)
	case "eFxEgK":
		c.setInSuit(p, false)
		if !c.hasSuitItem(p) && p81Flag(p, coldAttrSuitEver) {
			p81Give(p, coldSuitWoundItem, 1)
		}
	case "gf-bpU", "aLnwgb", "yhoAH1":
		event.Handled, event.End = true, true
		context := map[string]string{"gf-bpU": "zoo", "aLnwgb": "sheep", "yhoAH1": "kgp"}[event.StepID]
		c.beginGreeting(p, context)
	case "QokytE":
		coldAdd(p, coldReportArdItem)
		p81SetFlag(p, coldAttrDwarfFly, k132aQuestComplete(c.rt, p, "between_a_rock"))
		p81SetFlag(p, coldAttrBalloon, k132aQuestComplete(c.rt, p, "enlightened_journey"))
		c.setStage(p, coldStageZooReport)
	case "nLiz6A":
		if p81Has(p, coldRawCodItem, 1) {
			p81Delete(p, coldRawCodItem, 1)
			c.setStage(p, coldStagePhrase)
		}
	case "xyEjEU":
		coldAdd(p, coldReportLumItem)
		c.setStage(p, coldStageOutpost)
	case "Ws0sJV":
		p.SetAttribute(coldAttrKgp, 1)
		c.setStage(p, coldStageEntry)
		p81Move(p, coldIcebergLanding)
	case "s3yToC":
		if !p81Has(p, coldSwampTarItem, 1) || !p81Has(p, coldFeatherItem, 5) {
			event.Handled, event.End = true, true
			p.SendMessage("You need swamp tar and five feathers.")
			return
		}
		p81Delete(p, coldSwampTarItem, 1)
		p81Delete(p, coldFeatherItem, 5)
	case "60XoJz":
		coldAdd(p, coldKgpIDItem)
		coldAdd(p, coldReportFakeItem)
		c.setStage(p, coldStageID)
	case "Wz1t4b":
		coldAdd(p, coldKgpIDItem)
	case "PxWEzj":
		coldAdd(p, coldReportFakeItem)
	case "qMwHHN":
		c.setStage(p, coldStageEntered)
		p81Move(p, coldOutpostEntry)
	case "HeyQcq":
		if !p81Has(p, coldReportArdItem, 1) || !p81Has(p, coldReportLumItem, 1) || !p81Has(p, coldReportFakeItem, 1) {
			event.Handled, event.End = true, true
			p.SendMessage("You need all three mission reports.")
			return
		}
		p81Delete(p, coldReportArdItem, 1)
		p81Delete(p, coldReportLumItem, 1)
		p81Delete(p, coldReportFakeItem, 1)
		c.setStage(p, coldStageDebriefed)
	case "sPTOfL":
		if !p81Has(p, coldCowbellsItem, 1) || !p81Has(p, coldBongosItem, 1) {
			event.Handled, event.End = true, true
			return
		}
		p81Delete(p, coldCowbellsItem, 1)
		p81Delete(p, coldBongosItem, 1)
	case "imIvkM":
		p.SetAttribute(coldAttrKgp, 2)
		c.setStage(p, coldStageBardsDone)
	case "8BUDMn":
		c.setInSuit(p, false)
	case "1Swytg":
		p81Delete(p, coldSuitItem, 1)
		p81Delete(p, coldSuitWoundItem, 1)
		p81SetFlag(p, coldAttrSuitEver, false)
	case "rTDnPW":
		p.SetAttribute(coldAttrKills, 0)
		c.setStage(p, coldStageCaught)
		p81Move(p, coldIcelordCage)
	case "hqkqI9":
		if c.stage(p) >= coldStageEscaped && !c.quest.IsComplete(p) {
			c.quest.Complete(p, CompleteOptions{})
		}
	case "LP6eq3":
		p81Move(p, coldOutpostExit)
	case "W_ULie", "VGPMLP":
		coldAdd(p, coldCowbellsItem)
	case "zZl9eZ":
		coldAdd(p, coldBongosItem)
	}
}

func (c *coldWar) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	switch event.Option {
	case "Okay, why not!":
		if coldLarryNPCs[event.NPCID] && c.stage(p) == 0 && c.meetsRequirements(p) {
			c.setStage(p, coldStageStarted)
		}
	case "Bully Fred":
		p.SetAttribute(coldAttrFarmer, 1)
		c.advance(p, coldStageFredDone)
	case "Warn Fred":
		p.SetAttribute(coldAttrFarmer, 2)
		c.advance(p, coldStageFredDone)
	case "I've lost the clockwork book, could I have another?":
		coldAdd(p, coldBookItem)
	}
}

func (c *coldWar) buildHide(p *game.Player) {
	if c.stage(p) < coldStageStarted || c.hideState(p) != 0 {
		return
	}
	if !p81Has(p, coldOakPlankItem, 10) || !p81Has(p, coldNailsItem, 10) || !p81Has(p, coldHammerItem, 1) {
		p.SendMessage("You need 10 oak planks, 10 steel nails and a hammer.")
		return
	}
	p81Delete(p, coldOakPlankItem, 10)
	p81Delete(p, coldNailsItem, 10)
	c.setHideState(p, 1)
	c.advance(p, coldStageHideBuilt)
	c.rt.startTranscript(p, coldLarryZoo, coldPage, "first-trip-to-the-iceberg-before-building-the-hideout-building-the-hideout", nil)
}
func (c *coldWar) coverHide(p *game.Player) {
	if c.hideState(p) != 1 || !p81Has(p, coldSpadeItem, 1) {
		return
	}
	c.setHideState(p, 2)
	c.advance(p, coldStageHideCover)
	c.rt.startTranscript(p, coldLarryZoo, coldPage, "first-trip-to-the-iceberg-with-hideout-partially-built-covering-the-structure-in-snow", nil)
}
func (c *coldWar) craftSuit(p *game.Player) {
	if c.stage(p) < coldStagePlanned || c.hasSuitItem(p) {
		return
	}
	if !p81Has(p, coldPlankItem, 1) || !p81Has(p, coldSilkItem, 1) ||
		(!p81Has(p, coldClockworkItem, 1) && !p81Has(p, coldSteelBarItem, 1)) {
		p.SendMessage("You need a plank, silk and a clockwork mechanism.")
		return
	}
	p81Delete(p, coldPlankItem, 1)
	p81Delete(p, coldSilkItem, 1)
	if p81Has(p, coldClockworkItem, 1) {
		p81Delete(p, coldClockworkItem, 1)
	} else {
		p81Delete(p, coldSteelBarItem, 1)
	}
	p81Give(p, coldSuitItem, 1)
	c.advance(p, coldStageSuit)
}

func (c *coldWar) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.ObjectID == 21179: // firm snow patch
		event.Handled = true
		c.buildHide(p)
	case event.ObjectID == 21180: // bird hide structure
		event.Handled = true
		c.coverHide(p)
	case event.ObjectID >= 6796 && event.ObjectID <= 6799: // clockmaker bench
		if event.ItemID == coldBookItem || event.ItemID == coldPlankItem ||
			event.ItemID == coldClockworkItem || event.ItemID == coldSilkItem {
			event.Handled = true
			c.craftSuit(p)
		}
	}
}
func (c *coldWar) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	a, b := event.UsedItemID, event.UsedWithItemID
	pair := func(x, y int) bool { return (a == x && b == y) || (a == y && b == x) }
	if pair(coldMahoganyItem, coldLeatherItem) {
		event.Handled = true
		if !p81Has(p, coldBongosItem, 1) && p81Has(p, coldMahoganyItem, 1) && p81Has(p, coldLeatherItem, 1) {
			p81Delete(p, coldMahoganyItem, 1)
			p81Delete(p, coldLeatherItem, 1)
			p81Give(p, coldBongosItem, 1)
			c.rt.startTranscript(p, coldLarryZoo, coldPage, "extras-making-the-bongos", nil)
		}
		return
	}
	if a == coldBookItem || b == coldBookItem {
		other := a
		if other == coldBookItem {
			other = b
		}
		if other == coldPlankItem || other == coldSilkItem || other == coldClockworkItem || other == coldSteelBarItem {
			event.Handled = true
			c.craftSuit(p)
		}
	}
}
func (c *coldWar) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	option := strings.ToLower(event.Option)
	switch {
	case event.ItemID == coldSuitItem && option == "wind":
		event.Handled = true
		if p81Has(p, coldSuitItem, 1) {
			p81Delete(p, coldSuitItem, 1)
			p81Give(p, coldSuitWoundItem, 1)
			c.setInSuit(p, true)
			p81SetFlag(p, coldAttrSuitEver, true)
		}
	case event.ItemID == coldSuitWoundItem && option == "release":
		event.Handled = true
		c.setInSuit(p, false)
		c.rt.startTranscript(p, coldLarryZoo, coldPage, "extras-trying-to-manually-unequip-the-penguin-suit", nil)
	case event.ItemID == coldSpadeItem && option == "dig" && c.hideState(p) == 1:
		event.Handled = true
		c.coverHide(p)
	}
}

func (c *coldWar) handleObjectInteraction(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, stage := event.Player, c.stage(event.Player)
	switch {
	case event.ObjectID == 21179:
		c.buildHide(p)
		return true
	case event.ObjectID == 21180:
		c.coverHide(p)
		return true
	case event.ObjectID == 21181:
		c.rt.startTranscript(p, coldLarryZoo, coldPage, "first-trip-to-the-iceberg-with-a-fully-built-hideout-interacting-with-the-hideout-again", nil)
		if stage >= coldStageHideCover && stage < coldStageObserved {
			c.ensureGreeting(p)
			c.advance(p, coldStageObserved)
		}
		return true
	case event.ObjectID == 21182:
		c.rt.startTranscript(p, coldLarryZoo, coldPage, "extras-interacting-with-the-destroyed-hideout", nil)
		return true
	case event.ObjectID == 21158 || event.ObjectID == 21159: // avalanche
		if stage < coldStageEntry {
			return false
		}
		c.enterOutpost(p)
		return true
	case event.ObjectID == 21175: // iceberg boat
		p81Move(p, coldRellekkaPier)
		return true
	case event.ObjectID == 21177: // coast boat
		p81Move(p, coldIcebergLanding)
		return true
	case event.ObjectID == 21055: // control panel
		if p81Attr(p, coldAttrKgp) >= 2 {
			p.SendMessage("You operate the control panel. The control room doors slide open.")
		}
		return true
	case event.ObjectID == 21035: // chasm
		if stage >= coldStageCaught {
			c.advance(p, coldStageEscaped)
			p81Move(p, coldOutpostExit)
		}
		return true
	case event.ObjectID == 21157 || event.ObjectID == 21245: // crack
		if stage >= coldStageEscaped {
			p81Move(p, coldIcelordCage)
		}
		return true
	case event.ObjectID == 21169: // course entry door
		p81Move(p, coldCourseStart)
		return true
	case event.ObjectID == 21160: // war room door
		if stage >= coldStageBardsDone && c.inSuit(p) {
			c.rt.startTranscript(p, 834, coldPage, "searching-for-the-secret-room-entering-the-secret-room", nil)
			c.advance(p, coldStageCaught)
		}
		return true
	case event.ObjectID == 21167: // pen door
		if p81Attr(p, coldAttrKills) >= 3 || stage >= coldStageEscaped {
			c.advance(p, coldStageEscaped)
			p81Move(p, game.Location{X: 2637, Y: 10424, Z: 0})
		} else {
			c.rt.startTranscript(p, 852, coldPage, "extras-trying-to-leave-the-ice-lord-cage-before-defeating-them", nil)
		}
		return true
	case event.ObjectID == 12982 && c.inSuit(p): // stile
		c.rt.startTranscript(p, coldLarryZoo, coldPage, "extras-trying-to-use-the-shortcut-near-fred-as-a-penguin", nil)
		return true
	case coldCourseObjs[event.ObjectID]:
		hops := p81Attr(p, coldAttrHops) + 1
		p.SetAttribute(coldAttrHops, hops)
		if hops >= 10 {
			p.SetAttribute(coldAttrHops, 0)
			c.advance(p, coldStageCourse)
			p.SendMessage("You finish the penguin agility course.")
		}
		return true
	}
	return false
}

func (c *coldWar) enterOutpost(p *game.Player) {
	if !c.inSuit(p) {
		c.rt.startTranscript(p, 841, coldPage, "extras-when-caught-as-a-human-at-the-iceberg", nil)
		return
	}
	switch {
	case c.stage(p) >= coldStageID:
		c.rt.startTranscript(p, 841, coldPage, "entering-the-outpost-obtaining-entry-permission-upon-entering", nil)
		c.advance(p, coldStageEntered)
		p81Move(p, coldOutpostEntry)
	case c.stage(p) >= coldStageAskID:
		c.rt.startTranscript(p, 841, coldPage, "entering-the-outpost-obtaining-entry-permission", nil)
	default:
		c.rt.startTranscript(p, 841, coldPage, "entering-the-outpost-in-front-of-the-entrance", nil)
	}
}

func (c *coldWar) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, stage := event.Player, c.stage(event.Player)
	option := strings.ToLower(p81NpcOptionOf(event))
	start := func(npc int, variant string) bool {
		c.rt.startTranscript(p, npc, coldPage, variant, event.NPC)
		return true
	}
	switch {
	case coldLarryNPCs[event.NpcID] && strings.Contains(option, "tuxedo"):
		if stage < coldStageZooTest {
			return false
		}
		if c.inSuit(p) {
			return start(event.NpcID, "testing-the-suit-at-the-zoo-speaking-to-larry-at-ardougne-zoo-using-larry-s-tuxedo-time-while-in-the-suit")
		}
		return start(event.NpcID, "testing-the-suit-at-the-zoo-speaking-to-larry-at-ardougne-zoo")
	case coldLarryNPCs[event.NpcID] && strings.Contains(option, "travel"):
		if stage >= coldStageStarted {
			p81Move(p, coldIcebergLanding)
			return true
		}
		return false
	case coldPenguinNPCs[event.NpcID]:
		if !c.inSuit(p) {
			return start(event.NpcID, "extras-attempting-to-speak-to-sheep-as-a-human")
		}
		if stage >= coldStageZooTest && stage < coldStageZooReport {
			return start(event.NpcID, "testing-the-suit-at-the-zoo-entering-the-cage-as-a-penguin")
		}
		if stage >= coldStagePhraseHint && stage < coldStagePhrase {
			p81SetFlag(p, coldAttrPhraseTry, true)
			return start(event.NpcID, "finding-the-outpost-asking-the-zoo-penguin-the-phrase")
		}
		return start(event.NpcID, "finding-the-outpost-asking-the-penguin-again")
	case event.NpcID == 731: // sheep
		if !c.inSuit(p) {
			return start(event.NpcID, "extras-attempting-to-speak-to-sheep-as-a-human")
		}
		switch {
		case stage >= coldStageFredDone:
			return start(event.NpcID, "finding-the-outpost-reporting-back-to-the-sheep")
		case stage >= coldStageSheepTask:
			return start(event.NpcID, "finding-the-outpost-returning-to-the-sheep-with-the-phrase")
		default:
			return start(event.NpcID, "finding-the-outpost-greeting-the-sheep")
		}
	case event.NpcID == 732: // Fred
		return start(event.NpcID, "finding-the-outpost-speaking-with-fred")
	case event.NpcID == 841 || event.NpcID == 842: // KGP agent
		if !c.inSuit(p) {
			return start(event.NpcID, "extras-when-caught-as-a-human-at-the-iceberg")
		}
		if stage >= coldStageID {
			return start(event.NpcID, "entering-the-outpost-obtaining-entry-permission")
		}
		if stage < coldStageAskID {
			c.advance(p, coldStageAskID)
		}
		return start(event.NpcID, "entering-the-outpost-in-front-of-the-entrance")
	case event.NpcID == 844: // Noodle
		if stage >= coldStageAskID && stage < coldStageID {
			c.advance(p, coldStageTrading)
			p81SetFlag(p, coldAttrNoodle, true)
			return start(event.NpcID, "entering-the-outpost-obtaining-an-id-from-the-black-market")
		}
		return start(event.NpcID, "entering-the-outpost-trading-noodle")
	case event.NpcID == 839 || event.NpcID == 840: // Ping/Pong bards
		if stage >= coldStageBardsDone {
			return start(event.NpcID, "searching-for-the-secret-room-asking-penguins-in-a-room-nearby-about-the-door-the-iceberg-s-history-song")
		}
		if stage >= coldStageArmy {
			c.advance(p, coldStageBards)
		}
		return start(event.NpcID, "searching-for-the-secret-room-asking-penguins-in-a-room-nearby-about-the-door")
	case event.NpcID == 847: // agility instructor
		if stage >= coldStageComplete {
			c.rt.startTranscript(p, event.NpcID, "Agility Instructor", "after-cold-war", event.NPC)
			return true
		}
		if stage >= coldStageDebriefed {
			c.advance(p, coldStageCourse)
		}
		return start(event.NpcID, "inside-the-outpost-finishing-the-agility-course")
	case event.NpcID == 848: // army commander
		return start(event.NpcID, "inside-the-outpost-finishing-the-agility-course-speaking-with-the-army-commander-outside-the-course")
	case event.NpcID == 5842: // Zanaris cow
		return start(event.NpcID, "extras-stealing-a-cowbell-from-a-dairy-cow-in-zanaris")
	}
	return false
}

func (c *coldWar) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil || !coldIcelordNPCs[event.NPC.ID] {
		return
	}
	p := event.Killer
	if p == nil {
		return
	}
	p.Skills().AddExperiences(game.SkillAttack, 40)
	p.SetAttribute(coldAttrKills, p81Attr(p, coldAttrKills)+1)
	if p81Attr(p, coldAttrKills) >= 3 {
		c.advance(p, coldStageEscaped)
	}
}

func (c *coldWar) handleLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		c.syncVarbits(event.Player)
	}
}

func (c *coldWar) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= coldStageComplete:
		return []string{"<str>I infiltrated the penguin outpost and escaped the Icelords.</str>", "",
			"<col=ff0000>QUEST COMPLETE!</col>"}
	case stage >= coldStageEscaped:
		return []string{"I escaped! I should report back to <col=800000>Larry</col>."}
	case stage >= coldStageCaught:
		return []string{"The Icelords have me caged. I must defeat them and escape."}
	case stage >= coldStageBardsDone:
		return []string{"The guard has moved. I should enter the <col=800000>war room</col> in my suit."}
	case stage >= coldStageArmy:
		return []string{"Ping and Pong want instruments: <col=800000>cowbells</col> and",
			"<col=800000>penguin bongos</col>. Larry may know more."}
	case stage >= coldStageCourse:
		return []string{"I should report to <col=800000>Larry</col> about penguin training."}
	case stage >= coldStageEntered:
		return []string{"Inside the outpost: debrief, then pass the <col=800000>agility course</col>."}
	case stage >= coldStageID:
		return []string{"I have a KGP ID. I can enter the outpost in my suit."}
	case stage >= coldStageAskID:
		return []string{"The KGP wants ID. <col=800000>Noodle</col> trades on the black market."}
	case stage >= coldStageEntry:
		return []string{"I should enter the outpost in my penguin suit."}
	case stage >= coldStageOutpost:
		return []string{"Larry knows the outpost location. I should talk to him."}
	case stage >= coldStageFredDone:
		return []string{"I should report back to the <col=800000>sheep</col> and Larry."}
	case stage >= coldStagePhrase:
		return []string{"I know the phrase. The sheep want me to deal with <col=800000>Fred</col>."}
	case stage >= coldStageLumbridge:
		return []string{"Penguins are plotting at <col=800000>Lumbridge</col> farm.",
			"I should greet the sheep in my suit."}
	case stage >= coldStageZooTest:
		return []string{"Test the suit on the <col=800000>Ardougne Zoo</col> penguins."}
	case stage >= coldStagePlanned:
		return []string{"Make a penguin suit: plank, silk and clockwork,",
			"using the <col=800000>clockwork book</col>."}
	case stage >= coldStageObserved:
		return []string{"I observed the penguins. I should talk to <col=800000>Larry</col>."}
	case stage >= coldStageHideCover:
		return []string{"Hide in the bird hide and watch the penguins."}
	case stage >= coldStageMaterials:
		return []string{"Build the hide with 10 oak planks, 10 steel nails and a hammer,",
			"then cover it with snow using a spade."}
	case stage >= coldStageStarted:
		return []string{"Larry wants materials for a bird hide on the iceberg."}
	}
	return []string{"I can start this quest by talking to <col=800000>Larry</col>",
		"at <col=800000>Ardougne Zoo</col>.", "",
		"I need 10 Hunter, 30 Agility, 30 Crafting, 34 Construction, 15 Thieving."}
}

func registerColdWar(rt *runtime, api *plugins.Api) *coldWar {
	c := &coldWar{rt: rt, api: api, random: func(n int) int { return rand.IntN(n) }}
	c.quest = rt.registerQuest(api, QuestDef{
		Key: "cold_war", Name: coldPage, VarpID: coldVarp, HasVarp: true,
		VarbitID: coldVarbit, HasVarbit: true,
		StartedValue: intPtr(coldStageStarted), CompletionValue: intPtr(coldStageComplete),
		QuestPoints: 1,
		XPRewards: []XPReward{
			{SkillID: game.SkillAgility, Amount: 5000, Label: "Agility"},
			{SkillID: game.SkillCrafting, Amount: 2000, Label: "Crafting"},
			{SkillID: game.SkillConstruction, Amount: 1500, Label: "Construction"},
		},
		OtherRewards: []string{"The ability to make penguin suits", "The ability to use the penguin agility course"},
		BuildJournal: c.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillAgility, 5000)
			p.Skills().AddExperiences(game.SkillCrafting, 2000)
			p.Skills().AddExperiences(game.SkillConstruction, 1500)
		},
	})
	for _, attr := range []string{coldAttrHide, coldAttrFarmer, coldAttrGreeting, coldAttrGreetProg,
		coldAttrSuit, coldAttrSuitEver, coldAttrObserved, coldAttrPhraseTry, coldAttrZooGreet,
		coldAttrSheepGr, coldAttrKgpGreet, coldAttrNoodle, coldAttrKgp, coldAttrDwarfFly,
		coldAttrBalloon, coldAttrKills, coldAttrHops} {
		api.PersistAttribute(attr)
	}
	api.OnNpcDialogueVariant(c.selectVariant)
	api.OnNpcDialogueCondition(c.answerCondition)
	api.OnCustomEvent("npc-dialogue:action", c.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", c.handleChoice)
	noted := false
	api.OnItemOnObject(c.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(c.handleItemOnItem, nil)
	api.OnItemAction(c.handleItemAction)
	api.OnObjectInteraction(func(event *plugins.ObjectInteractionEvent) {
		if c.handleObjectInteraction(event) {
			event.Handled = true
		}
	})
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": c.handleNpcInteraction, "Tuxedo-time": c.handleNpcInteraction, "Travel": c.handleNpcInteraction,
	})
	api.OnNpcDeath(c.handleNpcDeath)
	api.OnPlayerLogin(c.handleLogin)
	return c
}

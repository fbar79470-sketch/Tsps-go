package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Eadgar's Ruse (EadgarsRuse.Quest.js, 1,022 lines,
// members). The words come from the "Eadgar's Ruse"
// transcript page; this file supplies the variant
// selector for Eadgar, Burntmeat, Sanfew, Tegid, Parroty
// Pete and the storeroom guards, the start hook, the
// prose-condition answers (Druidic Ritual, Troll
// Stronghold and 31 Herblore gating) and the gameplay:
// parrot catching at the Ardougne Zoo aviary, hiding the
// parrot under the Troll prison rack, the scarecrow
// supplies, the troll truth potion, the fake-man swap
// with Burntmeat and the goutweed storeroom.
//
// Stages (varp 335): 10 started, 15 goutweed advice
// heard, 20/25 the cook wants a human, 30 parrot wanted,
// 50 plan explained, 60 parrot hidden, 70 supplies, 80
// truth potion, 85 parrot wanted back, 86 parrot
// retrieved, 87 fake man held, 90 burnt meat, 100
// storeroom unlocked, 110 complete. Rewards: 1 QP,
// 11,000 Herblore XP, the Trollheim Teleport spell and
// goutweed exchange with Sanfew.
//
// Eadgar (4118) is shared with Troll Stronghold: the
// selector returns nil before this quest starts so that
// quest's Eadgar branch keeps running, and every Eadgar
// hook is gated on this quest's stages.
//
// Gaps (upstream's, kept): the patrolling-guard and
// goutweed-guard knockouts are not simulated; the
// stage-85 "Did you get that parrot back?" line and the
// generic Eadgar stew exchange are absent from the
// transcript dump; Trollheim Teleport is reward text only
// (no spell-unlock API); Troll thistle NPC movement is
// not simulated.

const (
	erPage             = "Eadgar's Ruse"
	erSanfewVariant    = "after-eadgar-s-ruse"
	erGoutweedOption   = "I have some more goutweed for you."
	erStartHook        = "quest:eadgar-s-ruse:start"
	erCompleteActionID = "ppjJ7y"
	erReceiveParrotID  = "RIBvA7"
	erGivePineappleID  = "z2iD16"
	erGiveParrotID     = "7FUg-e"
	erReceiveFakeManID = "a4owKo"
	erGiveFakeManID    = "3_aBrf"
	erReceiveBurntID   = "fQ3BHD"
	erLostFakeManCond  = "1b0ym-"

	erEadgarID      = 4118
	erBurntmeatID   = 4157
	erSanfewID      = 5044
	erTegidID       = 4766
	erParrotyPeteID = 4769
	erThistleID     = 4767
	erParrotID      = 1827 // rack transcript chathead

	erVarpID             = 335
	erStageStarted       = 10
	erStageToldAboutCook = 15
	erStageCookFirst     = 20
	erStageCookSecond    = 25
	erStageNeedsParrot   = 30
	erStagePlanExplained = 50
	erStageParrotHidden  = 60
	erStageNeedsItems    = 70
	erStageNeedsPotion   = 80
	erStageNeedsParrotBk = 85
	erStageGotParrotBack = 86
	erStageGotFakeMan    = 87
	erStageGotBurntMeat  = 90
	erStageStoreroomOpen = 100
	erStageComplete      = 110

	erDruidicComplete = 4
	erTrollComplete   = 50
	erHerbloreLevel   = 31
	erTruthPotionXP   = 11000
	erMaxChickens     = 5
	erMaxGrain        = 10
	erSuppliesAttr    = "quest.eadgars_ruse.supplies"
	erPeteAttr        = "quest.eadgars_ruse.pete"
	erPeteWhenBit     = 1
	erPeteFeedBit     = 2
	erSuppliesLogs    = 1
	erSuppliesClothes = 2
	erChickensShift   = 2
	erGrainShift      = 5

	erGoutweedID       = 3261
	erTrollThistleID   = 3262
	erDriedThistleID   = 3263
	erGroundThistleID  = 3264
	erTrollPotionID    = 3265
	erDrunkParrotID    = 3266
	erDirtyRobeID      = 3267
	erFakeManID        = 3268
	erStoreroomKeyID   = 3269
	erAlcoChunksID     = 3270
	erPineappleChunkID = 2116
	erRanarrUnfID      = 99
	erPestleMortarID   = 233
	erRawChickenID     = 2138
	erGrainID          = 1947
	erBurntMeatID      = 2146

	erRackID           = 3821
	erStoreroomDoorID  = 3810
	erGoutweedCrateID  = 3822
	erLaundryBasketID  = 4039
	erTrollStewID      = 3824 // Eadgar's fire
	erAviaryHatchID    = 4043
	erKitchenDrawersID = 3816
	erKitchenDrawer2ID = 3817
)

var erGuardIDs = map[int]bool{
	4148: true, 4149: true, 4150: true, 4151: true, 4152: true,
	4153: true, 4154: true, 4155: true, 4156: true,
}

// NPCs whose transcripts this quest owns; dialogue
// conditions from anyone else are not ours.
var erDialogueNPCIDs = map[int]bool{
	erEadgarID: true, erBurntmeatID: true, erSanfewID: true,
	erTegidID: true, erParrotyPeteID: true,
	4148: true, 4149: true, 4150: true, 4151: true, 4152: true,
	4153: true, 4154: true, 4155: true, 4156: true,
}

var erLiquorIDs = map[int]bool{2015: true, 2019: true, 2021: true, 2017: true}
var erLogIDs = []int{1511, 2862, 1521, 1519, 1517, 1515, 1513}
var erKitchenDrawersIDs = map[int]bool{
	erKitchenDrawersID: true, erKitchenDrawer2ID: true,
}

type eadgarsRuse struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func erHeld(p *game.Player, itemID int) bool { return p81Has(p, itemID, 1) }

func erCount(p *game.Player, itemID int) int {
	if p == nil || p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetAmount(itemID)
}

// goutweedHerb rolls Sanfew's exchange herb off the
// standard herb drop table (the shared `herb` table,
// rolled by NpcDrops).
func (e *eadgarsRuse) goutweedHerb(p *game.Player) (int, bool) {
	request := &npcdrops.RollTableEvent{
		Player: p,
		Table: &npcdrops.Table{
			Entries: []npcdrops.Entry{{Always: true, SharedTable: "herb"}},
		},
	}
	if e.api != nil {
		e.api.EmitCustomEvent("npc-drops:roll-table", request)
	}
	for _, drop := range request.Drops {
		if drop.ItemID > 0 && drop.Amount > 0 {
			return drop.ItemID, true
		}
	}
	return 0, false
}

func (e *eadgarsRuse) questStage(p *game.Player, key string) int {
	return k132aQuestStage(e.rt, p, key)
}

func (e *eadgarsRuse) hasBaseRequirements(p *game.Player) bool {
	return e.questStage(p, "druidic_ritual") >= erDruidicComplete &&
		e.questStage(p, "troll_stronghold") >= erTrollComplete
}

func erHasHerblore(p *game.Player) bool {
	return p.Skills().CurrentLevel(game.SkillHerblore) >= erHerbloreLevel
}

func erBaseHerblore(p *game.Player) int {
	return p.Skills().MaxLevel(game.SkillHerblore)
}

// ---- scarecrow supplies (packed attribute) ----

type erSupplies struct {
	logs     bool
	clothes  bool
	chickens int
	grain    int
}

func (e *eadgarsRuse) supplies(p *game.Player) erSupplies {
	value := p81Attr(p, erSuppliesAttr)
	return erSupplies{
		logs:     value&erSuppliesLogs != 0,
		clothes:  value&erSuppliesClothes != 0,
		chickens: (value >> erChickensShift) & 0x7,
		grain:    (value >> erGrainShift) & 0xf,
	}
}

func (e *eadgarsRuse) writeSupplies(p *game.Player, s erSupplies) {
	value := ((s.chickens & 0x7) << erChickensShift) |
		((s.grain & 0xf) << erGrainShift)
	if s.logs {
		value |= erSuppliesLogs
	}
	if s.clothes {
		value |= erSuppliesClothes
	}
	p.SetAttribute(erSuppliesAttr, value)
}

func erLogAmount(p *game.Player) int {
	amount := 0
	for _, itemID := range erLogIDs {
		amount += erCount(p, itemID)
	}
	return amount
}

func erChickenWord(count int) string {
	switch {
	case count <= 0:
		return "no chickens"
	case count == 1:
		return "one chicken"
	default:
		return itoaSmall(count) + " chickens"
	}
}

func erGrainWord(count int) string {
	switch {
	case count <= 0:
		return "no grain"
	case count == 1:
		return "one bundle of grain"
	default:
		return itoaSmall(count) + " bundles of grain"
	}
}

func itoaSmall(v int) string {
	if v < 10 {
		return string(rune('0' + v))
	}
	return itoaSmall(v/10) + string(rune('0'+v%10))
}

func erMin(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func erMax(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// describeHeldSupplies is the "I have ..." line, computed
// before the items are consumed.
func (e *eadgarsRuse) describeHeldSupplies(p *game.Player) string {
	s := e.supplies(p)
	logs := "no logs"
	if !s.logs && erLogAmount(p) > 0 {
		logs = "the logs"
	}
	chickens := erChickenWord(erMin(erCount(p, erRawChickenID), erMaxChickens-s.chickens))
	grain := erGrainWord(erMin(erCount(p, erGrainID), erMaxGrain-s.grain))
	clothes := "no dirty clothes"
	if !s.clothes && erHeld(p, erDirtyRobeID) {
		clothes = "the dirty clothes"
	}
	return "I have " + logs + ", " + chickens + ", " + grain + " and " + clothes + "."
}

// describeNeededSupplies is Eadgar's "You now need ..."
// line, computed after the items are consumed.
func (e *eadgarsRuse) describeNeededSupplies(p *game.Player) string {
	s := e.supplies(p)
	logs := "the logs"
	if s.logs {
		logs = "no logs"
	}
	chickens := erChickenWord(erMax(0, erMaxChickens-s.chickens))
	grain := erGrainWord(erMax(0, erMaxGrain-s.grain))
	clothes := "the dirty clothes"
	if s.clothes {
		clothes = "no dirty clothes"
	}
	return "You now need " + logs + ", " + chickens + ", " + grain + " and " + clothes + "."
}

func (e *eadgarsRuse) suppliesReady(p *game.Player) bool {
	s := e.supplies(p)
	return (s.logs || erLogAmount(p) > 0) &&
		(s.clothes || erHeld(p, erDirtyRobeID)) &&
		s.chickens+erCount(p, erRawChickenID) >= erMaxChickens &&
		s.grain+erCount(p, erGrainID) >= erMaxGrain
}

func (e *eadgarsRuse) consumeSupplies(p *game.Player) {
	s := e.supplies(p)
	if !s.logs {
		for _, logID := range erLogIDs {
			if erHeld(p, logID) {
				p81Delete(p, logID, 1)
				s.logs = true
				break
			}
		}
	}
	chickens := erMin(erCount(p, erRawChickenID), erMax(0, erMaxChickens-s.chickens))
	if chickens > 0 {
		p81Delete(p, erRawChickenID, chickens)
		s.chickens += chickens
	}
	grain := erMin(erCount(p, erGrainID), erMax(0, erMaxGrain-s.grain))
	if grain > 0 {
		p81Delete(p, erGrainID, grain)
		s.grain += grain
	}
	if !s.clothes && erHeld(p, erDirtyRobeID) {
		p81Delete(p, erDirtyRobeID, 1)
		s.clothes = true
	}
	e.writeSupplies(p, s)
}

// ---- Parroty Pete bits ----

func (e *eadgarsRuse) peteBits(p *game.Player) int {
	return p81Attr(p, erPeteAttr)
}

func (e *eadgarsRuse) setPeteBit(p *game.Player, bit int) {
	p.SetAttribute(erPeteAttr, e.peteBits(p)|bit)
}

// ---- journal ----

func (e *eadgarsRuse) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage < erStageStarted {
		return []string{
			"I can start this quest by speaking to <col=800000>Sanfew</col>",
			"after completing the <col=800000>Druidic Ritual</col> quest in",
			"<col=800000>Taverley</col>.",
			"",
			"To complete this quest I need <col=800000>Level 31 Herblore</col>.",
			"I also need to have rescued <col=800000>Mad Eadgar</col> from the",
			"<col=800000>Troll Stronghold</col>.",
		}
	}
	lines := []string{"<str>Sanfew asked me to find him some Goutweed.</str>", ""}
	if stage >= erStageCookFirst {
		lines = append(lines,
			"<str>The Troll Cook will tell me how to find goutweed if I bring him</str>",
			"<str>a tasty human.</str>")
	}
	if stage >= erStageNeedsParrot {
		lines = append(lines, "<str>Mad Eadgar has a plan.</str>")
	}
	if stage >= erStagePlanExplained {
		lines = append(lines, "<str>I got the parrot Eadgar wanted.</str>")
	}
	if stage >= erStageParrotHidden {
		lines = append(lines, "<str>I hid the parrot under the rack in the Troll prison.</str>")
	}
	if stage >= erStageNeedsPotion {
		lines = append(lines,
			"<str>Eadgar wants to make a fake human to give the Troll Cook. I</str>",
			"<str>gave Eadgar everything he needed.</str>")
	}
	if stage >= erStageNeedsParrotBk {
		lines = append(lines, "<str>I made the Troll potion and gave it to Mad Eadgar.</str>")
	}
	if stage >= erStageGotParrotBack {
		lines = append(lines, "<str>I fetched the parrot back from the Troll prison rack.</str>")
	}
	if stage >= erStageGotFakeMan {
		lines = append(lines, "<str>I gave it to Eadgar and got his fake man.</str>")
	}
	if stage >= erStageGotBurntMeat {
		lines = append(lines, "<str>I gave the fake man to the Troll Cook.</str>")
	}
	if stage >= erStageStoreroomOpen {
		lines = append(lines, "<str>I've unlocked the storeroom!</str>")
	}
	if stage >= erStageComplete {
		return append(lines,
			"<str>I snuck into the storeroom and got some goutweed. I gave it to</str>",
			"<str>Sanfew and he taught me the Trollheim Teleport spell.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>")
	}
	lines = append(lines, "")
	switch {
	case stage == erStageStarted:
		lines = append(lines, "I need to find out where to get <col=800000>Goutweed</col> - <col=800000>Mad Eadgar</col> may be able to help.")
	case stage == erStageToldAboutCook:
		lines = append(lines, "I should ask the <col=800000>Troll Cook</col>.")
	case stage == erStageCookFirst || stage == erStageCookSecond:
		lines = append(lines, "I need to get <col=800000>a tasty human</col> for the <col=800000>Troll Cook</col>. Mad Eadgar may be able to help.")
	case stage == erStageNeedsParrot:
		lines = append(lines, "I need to bring Eadgar a <col=800000>parrot</col> from the <col=800000>Zoo</col>.")
	case stage == erStagePlanExplained:
		lines = append(lines, "I need to <col=800000>hide the parrot</col> somewhere it can hear what Trolls expect humans to sound like.")
	case stage == erStageParrotHidden:
		lines = append(lines, "I should go and find out the rest of <col=800000>Mad Eadgar's</col> plan.")
	case stage == erStageNeedsItems:
		s := e.supplies(p)
		lines = append(lines,
			"Eadgar wants to make a <col=800000>fake human</col> to give the <col=800000>Troll Cook</col>.",
			"I still need to bring him:")
		if !s.logs {
			lines = append(lines, "<col=800000>Logs</col>")
		}
		if s.chickens < erMaxChickens {
			need := erMaxChickens - s.chickens
			plural := "s"
			if need == 1 {
				plural = ""
			}
			lines = append(lines, "<col=800000>"+itoaSmall(need)+" raw chicken"+plural+"</col>")
		}
		if s.grain < erMaxGrain {
			need := erMaxGrain - s.grain
			plural := "ves"
			if need == 1 {
				plural = "f"
			}
			lines = append(lines, "<col=800000>"+itoaSmall(need)+" sheaf"+plural+" of grain</col>")
		}
		if !s.clothes {
			lines = append(lines, "<col=800000>Some dirty clothes</col>")
		}
	case stage == erStageNeedsPotion:
		if erHeld(p, erTrollPotionID) {
			lines = append(lines, "I made the Troll potion. I should go give it to <col=800000>Mad Eadgar</col>")
		} else {
			lines = append(lines, "I need to make a troll truth potion by putting <col=800000>dried, ground troll thistle</col> in a <col=800000>potion of ranarr weed</col>.")
		}
	case stage == erStageNeedsParrotBk:
		lines = append(lines, "I need to fetch the parrot back from the <col=800000>prison rack</col>.")
	case stage == erStageGotParrotBack:
		lines = append(lines, "I should go tell Eadgar.")
	case stage == erStageGotFakeMan:
		lines = append(lines, "I should give the fake man to the <col=800000>Troll Cook</col>.")
	case stage == erStageGotBurntMeat:
		lines = append(lines, "I should get the <col=800000>key to the storeroom</col> from the kitchen drawers and unlock it.")
	case stage >= erStageStoreroomOpen:
		if erHeld(p, erGoutweedID) {
			lines = append(lines, "I snuck into the storeroom and got some goutweed. I should bring this to <col=800000>Sanfew</col> and collect my reward.")
		} else {
			lines = append(lines, "I should sneak in and get some <col=800000>goutweed</col>.")
		}
	}
	return lines
}

func erReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillHerblore, erTruthPotionXP)
}

// ---- dialogue selection and conditions ----

func (e *eadgarsRuse) selectEadgarVariant(p *game.Player, stage int) string {
	switch {
	case stage < erStageStarted:
		return "" // Troll Stronghold's Eadgar branch owns this
	case stage >= erStageComplete:
		return "post-quest-talking-to-eadgar-after-finishing-the-quest"
	case stage >= erStageGotBurntMeat:
		return "getting-the-goutweed-talking-to-eadgar-after-getting-access-to-the-storeroom"
	case stage >= erStageGotFakeMan:
		return "returning-to-eadgar-with-supplies-talking-to-eadgar-after-getting-the-fake-man"
	case stage >= erStageGotParrotBack:
		return "returning-to-eadgar-with-supplies-talking-to-eadgar-after-taking-the-parrot-out-from-the-rack"
	case stage >= erStageNeedsParrotBk:
		return "" // gap: line not in transcript dump
	case stage >= erStageNeedsPotion:
		if erHeld(p, erTrollPotionID) {
			return "returning-to-eadgar-with-supplies-talking-to-eadgar-with-the-troll-potion"
		}
		return "returning-to-eadgar-with-supplies-talking-to-eadgar-after-learning-to-make-troll-potion"
	case stage >= erStageNeedsItems:
		return "returning-to-eadgar-with-supplies-talking-to-eadgar-with-the-supplies"
	case stage >= erStageParrotHidden:
		return "preparing-the-fake-man-talking-to-eadgar-after-putting-the-parrot-under-the-rack"
	case stage >= erStagePlanExplained:
		return "preparing-the-fake-man-talking-to-eadgar-before-preparing-the-fake-man"
	case stage >= erStageNeedsParrot:
		if erHeld(p, erDrunkParrotID) {
			return "preparing-the-fake-man-talking-to-eadgar-while-holding-the-parrot"
		}
		return "finding-eadgar-taking-to-eadgar-again-before-getting-a-parrot"
	case stage >= erStageCookFirst:
		return "finding-eadgar-taking-to-eadgar-after-talking-to-burntmeat"
	default:
		return "finding-eadgar-taking-to-eadgar-before-talking-to-burntmeat"
	}
}

func (e *eadgarsRuse) selectBurntmeatVariant(p *game.Player, stage int) string {
	// Troll Stronghold's freed-Eadgar state and the later
	// Burntmeat quests own him outside this quest's
	// progress.
	switch {
	case stage < erStageStarted || stage >= erStageComplete:
		return ""
	case stage >= erStageGotBurntMeat:
		return "returning-to-eadgar-with-supplies-talking-to-burntmeat-after-giving-him-the-fake-man"
	case stage >= erStageGotFakeMan && erHeld(p, erFakeManID):
		return "returning-to-eadgar-with-supplies-talking-to-burntmeat-while-holding-the-fake-man"
	case stage > erStageToldAboutCook:
		return "finding-eadgar-talking-to-burntmeat-again"
	default:
		return "finding-eadgar-talking-to-burntmeat"
	}
}

// oneSmallFavourNeedsSanfew: One Small Favour owns Sanfew
// while it asks him (10-11) and reports back (30).
func (e *eadgarsRuse) oneSmallFavourNeedsSanfew(p *game.Player) bool {
	quest := e.rt.questByKey("one_small_favour")
	if quest == nil || !quest.IsStarted(p) || quest.IsComplete(p) {
		return false
	}
	stage := quest.GetStage(p)
	return stage == 10 || stage == 11 || stage == 30
}

func (e *eadgarsRuse) selectSanfewVariant(p *game.Player, stage int) string {
	if e.oneSmallFavourNeedsSanfew(p) &&
		(stage < erStageStarted || stage >= erStageComplete) {
		return ""
	}
	// Druidic Ritual is a prerequisite and owns Sanfew
	// until it is finished.
	if stage < erStageStarted &&
		e.questStage(p, "druidic_ritual") < erDruidicComplete {
		return ""
	}
	switch {
	case stage >= erStageComplete:
		return "post-quest-talking-to-sanfew-after-finishing-the-quest"
	case stage >= erStageStoreroomOpen && erHeld(p, erGoutweedID):
		return "getting-the-goutweed-talking-to-sanfew-after-getting-goutweed"
	case stage >= erStageNeedsItems && !e.supplies(p).clothes && !erHeld(p, erDirtyRobeID):
		return "obtaining-the-robes-talking-to-sanfew-about-the-robes"
	case stage >= erStageStarted:
		return "getting-started-talking-to-sanfew-after-starting-the-quest"
	default:
		return "getting-started-talking-to-sanfew"
	}
}

func (e *eadgarsRuse) selectTegidVariant(p *game.Player, stage int) string {
	// Mourning's End Part I also talks to Tegid; claim him
	// only while Eadgar still needs the dirty robe.
	if stage >= erStageNeedsItems && stage < erStageComplete {
		if !e.supplies(p).clothes && !erHeld(p, erDirtyRobeID) {
			return "obtaining-the-robes-talking-to-tegid-about-the-robes"
		}
	}
	return ""
}

func (e *eadgarsRuse) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	player := ctx.Player
	stage := e.quest.GetStage(player)
	var variant string
	switch {
	case ctx.NpcID == erEadgarID:
		variant = e.selectEadgarVariant(player, stage)
	case ctx.NpcID == erBurntmeatID:
		variant = e.selectBurntmeatVariant(player, stage)
	case ctx.NpcID == erSanfewID:
		variant = e.selectSanfewVariant(player, stage)
	case ctx.NpcID == erTegidID:
		variant = e.selectTegidVariant(player, stage)
	case ctx.NpcID == erParrotyPeteID:
		variant = "visiting-ardougne-talking-to-parroty-pete"
	case erGuardIDs[ctx.NpcID]:
		variant = "getting-the-goutweed-being-caught-by-a-goutweed-guard-troll"
	default:
		return nil
	}
	return plugins.DialogueVariant(variant)
}

func (e *eadgarsRuse) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	// Conditions on other pages that happen to share
	// wording are not ours.
	if len(event.Pages) > 0 {
		ours := false
		for _, page := range event.Pages {
			if page.Page == erPage {
				ours = true
			}
		}
		if !ours {
			return nil
		}
	}
	if !erDialogueNPCIDs[event.NpcID] {
		return nil
	}
	player := event.Player
	value := strings.ToLower(event.Text)
	base := e.hasBaseRequirements(player)
	if strings.Contains(value, "requirements") && strings.Contains(value, "eadgar") {
		switch {
		case strings.Contains(value, "doesn't have") ||
			strings.Contains(value, "does not have"):
			return p81Answer(!base)
		case strings.Contains(value, "except herblore"):
			return p81Answer(base && !erHasHerblore(player))
		case strings.Contains(value, "has the requirements"):
			return p81Answer(base && erHasHerblore(player))
		}
	}
	if strings.Contains(value, "boosted herblore") {
		return p81Answer(erHasHerblore(player) && erBaseHerblore(player) < erHerbloreLevel)
	}
	stage := e.quest.GetStage(player)
	switch {
	case strings.Contains(value, "talked to eadgar before talking to burntmeat") &&
		!strings.Contains(value, "did not"):
		return p81Answer(stage == erStageCookSecond)
	case strings.Contains(value, "did not talk to eadgar before talking to burntmeat"):
		return p81Answer(stage == erStageCookFirst)
	case strings.Contains(value, "not spoken to eadgar with the drunk parrot"):
		return p81Answer(stage < erStagePlanExplained)
	case strings.Contains(value, "spoken to eadgar with the drunk parrot"):
		return p81Answer(stage >= erStagePlanExplained)
	case strings.Contains(value, "not yet given all the supplies"):
		return p81Answer(!e.suppliesReady(player))
	case strings.Contains(value, "lost the parrot"):
		return p81Answer(!erHeld(player, erDrunkParrotID))
	case strings.Contains(value, "still has the parrot"):
		return p81Answer(erHeld(player, erDrunkParrotID))
	case strings.Contains(value, "still has the fake man"):
		return p81Answer(erHeld(player, erFakeManID))
	case strings.Contains(value, "lost the fake man"):
		return p81Answer(!erHeld(player, erFakeManID))
	case strings.Contains(value, "already has the key"):
		return p81Answer(erHeld(player, erStoreroomKeyID))
	case strings.Contains(value, "no inventory space"):
		return p81Answer(p81FreeSlots(player) <= 0)
	case strings.Contains(value, "without goutweed in your inventory"):
		return p81Answer(!erHeld(player, erGoutweedID))
	case strings.Contains(value, "with goutweed in your inventory"):
		return p81Answer(erHeld(player, erGoutweedID))
	}
	return nil
}

// sanfewGoutweedOptions: Transcript:Sanfew guards the
// post-quest goutweed options; the quest page's copy of
// that menu lists the trade with no guard, so it showed
// without goutweed and gave nothing. Swap in Sanfew's own
// pair of guarded options.
func (e *eadgarsRuse) sanfewGoutweedOptions() []definition.DialogueOptionStep {
	record := e.rt.transcriptRecord("Sanfew")
	if record == nil {
		return nil
	}
	var found []definition.DialogueOptionStep
	guarded := regexp.MustCompile(`(?i)goutweed in your inventory`)
	var walk func(steps []definition.DialogueStep)
	walk = func(steps []definition.DialogueStep) {
		for _, step := range steps {
			for _, option := range step.Options {
				if guarded.MatchString(option.Condition) {
					found = append(found, option)
				}
				walk(option.Steps)
			}
			walk(step.Steps)
		}
	}
	walk(record.Variants[erSanfewVariant])
	return found
}

func (e *eadgarsRuse) guardGoutweedOption(payload any) {
	notice, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || notice == nil || notice.Player == nil ||
		notice.NPCID != erSanfewID || notice.Options == nil {
		return
	}
	at := -1
	for index, option := range notice.Options {
		if option.Condition == "" && option.Text == erGoutweedOption {
			at = index
			break
		}
	}
	if at < 0 || !e.quest.IsComplete(notice.Player) {
		return
	}
	guarded := e.sanfewGoutweedOptions()
	if len(guarded) == 0 {
		return
	}
	options := append([]definition.DialogueOptionStep{}, notice.Options[:at]...)
	options = append(options, guarded...)
	options = append(options, notice.Options[at+1:]...)
	notice.Options = options
}

// ---- dialogue events ----

func erMeetsSkillRequirements(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillHerblore) >= erHerbloreLevel
}

func (e *eadgarsRuse) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != erSanfewID || event.Hook != erStartHook {
		return
	}
	if e.quest.GetStage(event.Player) < erStageStarted {
		if !erMeetsSkillRequirements(event.Player) {
			event.Player.SendMessage(
				"You need a Herblore level of at least 31 to start this quest.")
			return
		}
		e.quest.SetStage(event.Player, erStageStarted)
	}
}

var erTemplatePattern = regexp.MustCompile(`\{\{[^}]*\}\}`)

func (e *eadgarsRuse) handleEadgarLine(event *game.NpcDialogueLineEvent) {
	player := event.Player
	text := event.Text
	if strings.Contains(text, "{{") {
		text = erTemplatePattern.ReplaceAllString(text, "")
		event.Text = text
	}
	switch {
	case strings.HasPrefix(text, "I have [no/the] logs"):
		event.Text = e.describeHeldSupplies(player)
		e.consumeSupplies(player)
	case strings.HasPrefix(text, "You now need [no/the] logs"):
		event.Text = e.describeNeededSupplies(player)
	case strings.HasPrefix(text, "Goutweed is used as an ingredient in troll cooking"):
		if e.quest.GetStage(player) == erStageStarted {
			e.quest.SetStage(player, erStageToldAboutCook)
		}
	case strings.HasPrefix(text, "At the zoo, where else?"):
		if e.quest.GetStage(player) < erStageNeedsParrot {
			e.quest.SetStage(player, erStageNeedsParrot)
		}
	case strings.HasPrefix(text, "That's the plan."):
		if e.quest.GetStage(player) < erStagePlanExplained {
			e.quest.SetStage(player, erStagePlanExplained)
		}
	case strings.HasPrefix(text, "I hid the parrot under the rack in the troll prison."):
		if e.quest.GetStage(player) < erStageNeedsItems {
			e.quest.SetStage(player, erStageNeedsItems)
		}
	case strings.HasPrefix(text, "Okay, I'll be back with that soon."):
		stage := e.quest.GetStage(player)
		if stage >= erStageNeedsItems && stage < erStageNeedsPotion &&
			e.suppliesReady(player) {
			e.quest.SetStage(player, erStageNeedsPotion)
		}
	case strings.HasPrefix(text, "I've got the troll truth potion."):
		if erHeld(player, erTrollPotionID) {
			p81Delete(player, erTrollPotionID, 1)
		}
		if e.quest.GetStage(player) < erStageNeedsParrotBk {
			e.quest.SetStage(player, erStageNeedsParrotBk)
		}
	}
}

func (e *eadgarsRuse) handleBurntmeatLine(event *game.NpcDialogueLineEvent) {
	if !strings.HasPrefix(event.Text,
		"Right. I'll just...go fetch that for you then. Bye!") {
		return
	}
	stage := e.quest.GetStage(event.Player)
	if stage >= erStageCookFirst {
		return
	}
	if stage >= erStageToldAboutCook {
		e.quest.SetStage(event.Player, erStageCookSecond)
	} else {
		e.quest.SetStage(event.Player, erStageCookFirst)
	}
}

func (e *eadgarsRuse) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	switch event.NPCID {
	case erEadgarID:
		e.handleEadgarLine(event)
	case erBurntmeatID:
		e.handleBurntmeatLine(event)
	}
}

func (e *eadgarsRuse) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player := event.Player
	switch event.StepID {
	case erCompleteActionID:
		if event.NPCID != erSanfewID {
			return
		}
		if e.quest.IsComplete(player) || !erHeld(player, erGoutweedID) {
			return
		}
		p81Delete(player, erGoutweedID, 1)
		e.quest.Complete(player, CompleteOptions{})
		event.Handled = true
		event.End = true
	case erReceiveParrotID:
		if !erHeld(player, erDrunkParrotID) {
			p81Give(player, erDrunkParrotID, 1)
		}
		event.Handled = true
	case erGivePineappleID:
		p81Delete(player, erPineappleChunkID, 1)
		event.Handled = true
	case erGiveParrotID:
		p81Delete(player, erDrunkParrotID, 1)
		event.Handled = true
	case erReceiveFakeManID:
		p81Delete(player, erDrunkParrotID, 1)
		if !erHeld(player, erFakeManID) {
			p81Give(player, erFakeManID, 1)
		}
		if e.quest.GetStage(player) < erStageGotFakeMan {
			e.quest.SetStage(player, erStageGotFakeMan)
		}
		event.Handled = true
	case erGiveFakeManID:
		p81Delete(player, erFakeManID, 1)
		event.Handled = true
	case erReceiveBurntID:
		if !erHeld(player, erBurntMeatID) {
			p81Give(player, erBurntMeatID, 1)
		}
		if e.quest.GetStage(player) < erStageGotBurntMeat {
			e.quest.SetStage(player, erStageGotBurntMeat)
		}
		event.Handled = true
	}
}

func (e *eadgarsRuse) handleConditionChosen(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != erEadgarID || event.StepID != erLostFakeManCond {
		return
	}
	if !erHeld(event.Player, erFakeManID) {
		p81Give(event.Player, erFakeManID, 1)
	}
}

func (e *eadgarsRuse) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player := event.Player
	value := strings.ToLower(event.Option)
	switch event.NPCID {
	case erTegidID:
		if e.quest.GetStage(player) != erStageNeedsItems {
			return
		}
		if strings.Contains(value, "sanfew won't be happy") ||
			strings.Contains(value, "give me those robes") {
			if !e.supplies(player).clothes && !erHeld(player, erDirtyRobeID) {
				p81Give(player, erDirtyRobeID, 1)
			}
		}
	case erParrotyPeteID:
		if strings.Contains(value, "when did you add it") {
			e.setPeteBit(player, erPeteWhenBit)
		}
		if strings.Contains(value, "what do you feed them") {
			e.setPeteBit(player, erPeteFeedBit)
		}
	case erSanfewID:
		if strings.Contains(value, "more goutweed") && erHeld(player, erGoutweedID) {
			// Roll first so a missing herb never costs the
			// goutweed; the goutweed's slot then takes the
			// herb, so a full inventory still has room.
			herbID, ok := e.goutweedHerb(player)
			if !ok {
				return
			}
			p81Delete(player, erGoutweedID, 1)
			p81Give(player, herbID, 1)
		}
	}
}

// ---- gameplay interactions ----

func (e *eadgarsRuse) playVariant(p *game.Player, npcID int, variant string) bool {
	return e.rt.startTranscript(p, npcID, erPage, variant, nil)
}

func (e *eadgarsRuse) isFireObject(p *game.Player, objectID int) bool {
	manager := e.api.GetObjectManager()
	if manager == nil {
		return false
	}
	definition := manager.Definition(objectID, p)
	return definition != nil && definition.Name() == "Fire"
}

func (e *eadgarsRuse) makeAlcoChunks(p *game.Player, liquorID int) {
	if e.quest.IsComplete(p) {
		p.SendMessage("You don't need to make any more.")
		return
	}
	bits := e.peteBits(p)
	if bits&erPeteWhenBit == 0 || bits&erPeteFeedBit == 0 {
		p.SendMessage("Why would you want to do that?")
		return
	}
	if erHeld(p, erDrunkParrotID) {
		p.SendMessage("You don't need to make any more.")
		return
	}
	p81Delete(p, erPineappleChunkID, 1)
	p81Delete(p, liquorID, 1)
	p81Give(p, erAlcoChunksID, 1)
}

func (e *eadgarsRuse) useOnAviaryHatch(p *game.Player, itemID int) {
	switch {
	case itemID == erAlcoChunksID:
		if erHeld(p, erDrunkParrotID) {
			p.SendMessage("You've already caught one.")
			return
		}
		p81Delete(p, erAlcoChunksID, 1)
		played := e.playVariant(p, erParrotyPeteID,
			"visiting-ardougne-using-alco-chunks-on-the-hatch")
		if !played && !erHeld(p, erDrunkParrotID) {
			p81Give(p, erDrunkParrotID, 1)
		}
	case itemID == erPineappleChunkID:
		// The transcript's own "give pineapple chunks"
		// action consumes it.
		e.playVariant(p, erParrotyPeteID,
			"visiting-ardougne-using-pineapple-chunks-on-the-aviary-hatch")
	case erLiquorIDs[itemID]:
		e.playVariant(p, erParrotyPeteID,
			"visiting-ardougne-using-vodka-on-the-aviary-hatch")
	}
}

func (e *eadgarsRuse) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	switch {
	case event.ObjectID == erTrollStewID:
		event.Handled = true
		player.SendMessage("You decide to leave Eadgar's stew alone.")
	case event.ObjectID == erAviaryHatchID:
		event.Handled = true
		e.useOnAviaryHatch(player, event.ItemID)
	case event.ObjectID == erRackID:
		if event.ItemID != erDrunkParrotID {
			return
		}
		event.Handled = true
		if e.quest.GetStage(player) == erStagePlanExplained {
			p81Delete(player, erDrunkParrotID, 1)
			e.quest.SetStage(player, erStageParrotHidden)
			player.SendMessage("You hide the parrot under the torture rack.")
		} else {
			player.SendMessage("Why would you want to do that?")
		}
	case event.ItemID == erTrollThistleID && e.isFireObject(player, event.ObjectID):
		event.Handled = true
		p81Delete(player, erTrollThistleID, 1)
		p81Give(player, erDriedThistleID, 1)
		player.SendMessage("You dry the troll thistle over the fire.")
	}
}

func (e *eadgarsRuse) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	pair := func(x, y int) bool {
		return (event.UsedItemID == x && event.UsedWithItemID == y) ||
			(event.UsedItemID == y && event.UsedWithItemID == x)
	}
	pineOnLiquor := (event.UsedItemID == erPineappleChunkID && erLiquorIDs[event.UsedWithItemID]) ||
		(event.UsedWithItemID == erPineappleChunkID && erLiquorIDs[event.UsedItemID])
	switch {
	case pineOnLiquor:
		event.Handled = true
		liquorID := event.UsedWithItemID
		if erLiquorIDs[event.UsedItemID] {
			liquorID = event.UsedItemID
		}
		e.makeAlcoChunks(player, liquorID)
	case pair(erTrollThistleID, erRanarrUnfID):
		event.Handled = true
		player.SendMessage("I need to dry it over a fire first.")
	case pair(erDriedThistleID, erRanarrUnfID):
		event.Handled = true
		player.SendMessage("It's too big to fit in the vial.")
	case pair(erDriedThistleID, erPestleMortarID):
		event.Handled = true
		p81Delete(player, erDriedThistleID, 1)
		p81Give(player, erGroundThistleID, 1)
		player.SendMessage("You grind the Troll Thistle.")
	case pair(erGroundThistleID, erRanarrUnfID):
		event.Handled = true
		switch stage := e.quest.GetStage(player); {
		case stage < erStageNeedsPotion:
			player.SendMessage("Hmmm...perhaps I shouldn't try and mix these together. It might have unpredictable results...")
		case stage > erStageNeedsPotion:
			player.SendMessage("You don't need to make any more.")
		default:
			p81Delete(player, erGroundThistleID, 1)
			p81Delete(player, erRanarrUnfID, 1)
			p81Give(player, erTrollPotionID, 1)
			player.SendMessage("You add the ground Troll Thistle to the potion.")
		}
	}
}

func (e *eadgarsRuse) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil ||
		event.ItemID != erFakeManID || event.NpcID != erBurntmeatID {
		return
	}
	event.Handled = true
	if e.quest.GetStage(event.Player) != erStageGotFakeMan {
		return
	}
	e.playVariant(event.Player, erBurntmeatID,
		"returning-to-eadgar-with-supplies-talking-to-burntmeat-while-holding-the-fake-man")
}

func (e *eadgarsRuse) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != erThistleID {
		return false
	}
	event.Handled = true
	p81Give(event.Player, erTrollThistleID, 1)
	event.Player.SendMessage("You pick the Troll Thistle.")
	return true
}

func (e *eadgarsRuse) searchRack(p *game.Player) {
	stage := e.quest.GetStage(p)
	switch {
	case stage >= erStageParrotHidden && stage <= erStageNeedsPotion:
		e.playVariant(p, erParrotID,
			"preparing-the-fake-man-search-rack-after-putting-parrot-under-it")
	case stage == erStageNeedsParrotBk:
		p81Give(p, erDrunkParrotID, 1)
		e.quest.SetStage(p, erStageGotParrotBack)
		played := e.playVariant(p, erParrotID,
			"returning-to-eadgar-with-supplies-taking-the-parrot-from-under-the-rack")
		if !played {
			p.SendMessage("You look under the rack and find the drunk parrot.")
		}
	default:
		p.SendMessage("You look under the rack but find nothing.")
	}
}

func (e *eadgarsRuse) searchDrawers(p *game.Player) {
	p.SendMessage("You search the drawers...")
	if e.quest.GetStage(p) < erStageGotBurntMeat || erHeld(p, erStoreroomKeyID) {
		p.SendMessage("You don't find anything.")
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You open the fake bottom of the drawer and see a key, but don't have space to take it.")
		return
	}
	p81Give(p, erStoreroomKeyID, 1)
	p.SendMessage("You open the fake bottom of the drawer and find the storeroom key.")
}

func (e *eadgarsRuse) useStoreroomDoor(p *game.Player) {
	stage := e.quest.GetStage(p)
	switch {
	case stage >= erStageStoreroomOpen:
		p.SendMessage("The storeroom door is already unlocked.")
	case stage >= erStageGotBurntMeat && erHeld(p, erStoreroomKeyID):
		p81Delete(p, erStoreroomKeyID, 1)
		e.quest.SetStage(p, erStageStoreroomOpen)
		p.SendMessage("You unlock the door.")
	default:
		p.SendMessage("You need to find the right key to open this door.")
	}
}

func (e *eadgarsRuse) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	switch {
	case event.ObjectID == erRackID:
		event.Handled = true
		e.searchRack(player)
	case erKitchenDrawersIDs[event.ObjectID]:
		event.Handled = true
		e.searchDrawers(player)
	case event.ObjectID == erStoreroomDoorID:
		// Once unlocked, let the shared Doors plugin toggle
		// the actual cache loc into its open variant; the
		// quest handler only owns the lock check.
		if e.quest.GetStage(player) >= erStageStoreroomOpen {
			return
		}
		event.Handled = true
		e.useStoreroomDoor(player)
	case event.ObjectID == erGoutweedCrateID:
		event.Handled = true
		p81Give(player, erGoutweedID, 1)
		player.SendMessage("You've found some goutweed!")
	case event.ObjectID == erLaundryBasketID:
		// Shared with Mourning's End Part I (the soap in the
		// same basket); only claim it while this quest still
		// needs the dirty robes.
		stage := e.quest.GetStage(player)
		if stage < erStageNeedsItems || stage >= erStageComplete ||
			e.supplies(player).clothes || erHeld(player, erDirtyRobeID) {
			return
		}
		event.Handled = true
		player.SendMessage("You search the laundry basket... It's full of dirty robes.")
	}
}

func (e *eadgarsRuse) releaseDrunkParrot(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != erDrunkParrotID {
		return false
	}
	p81Delete(event.Player, erDrunkParrotID, 1)
	event.Player.SendMessage("You release the parrot, and it flies away.")
	return true
}

func (e *eadgarsRuse) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	e.rt.refreshQuestList(event.Player, false)
}

func registerEadgarsRuse(rt *runtime, api *plugins.Api) *eadgarsRuse {
	e := &eadgarsRuse{rt: rt, api: api}
	api.PersistAttribute(erSuppliesAttr)
	api.PersistAttribute(erPeteAttr)
	e.quest = rt.registerQuest(api, QuestDef{
		Key:             "eadgars_ruse",
		Name:            erPage,
		VarpID:          erVarpID,
		HasVarp:         true,
		StartedValue:    intPtr(erStageStarted),
		CompletionValue: intPtr(erStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillHerblore, Amount: erTruthPotionXP, Label: "Herblore"},
		},
		ScrollItemID:    intPtr(erGoutweedID),
		RewardItemLabel: "The ability to use the Trollheim Teleport spell",
		OtherRewards:    []string{"Goutweed can be exchanged with Sanfew for herbs"},
		BuildJournal:    e.journal,
		OnReward:        erReward,
	})
	api.OnNpcDialogueVariant(e.selectVariant)
	api.OnNpcDialogueCondition(e.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", e.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", e.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", e.handleConditionChosen)
	api.OnCustomEvent("npc-dialogue:line", e.handleLine)
	api.OnCustomEvent("npc-dialogue:choice", e.handleChoice)
	api.OnCustomEvent("npc-dialogue:menu", e.guardGoutweedOption)
	// Thistle is picked with its first option (upstream's
	// plain onNpcInteraction claim).
	api.OnNpcClick([]int{erThistleID}, 1, e.handleNpcInteraction)
	api.OnItemOnNpc(e.handleItemOnNpc, nil)
	api.OnItemOnItem(e.handleItemOnItem, nil)
	noted := false
	api.OnItemOnObject(e.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectInteraction(e.handleObject)
	api.OnItemActionNamed("Drunk parrot", map[string]plugins.ItemActionHandler{
		"Release": e.releaseDrunkParrot,
	}, nil)
	api.OnPlayerLogin(e.handleLogin)
	return e
}

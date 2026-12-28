package quests

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Devious Minds (DeviousMinds.Quest.js, 722 lines,
// members). The words come from the "Devious Minds"
// transcript page and the "Monk (Devious Minds)"
// requirements page; this plugin supplies the variant
// selectors for the Paterdomus monk, the Entrana High
// Priest and Sir Tiffy Cashien, the prose-condition
// answers, the mithril-2h -> slender-blade -> bow-sword
// crafting chain, the orb/pouch smuggling, the Entrana
// cutscene and the completion hand-in.
//
// Durable stages (player attribute
// `quest.devious_minds.stage`): 0 not started, 1
// started, 2 slender blade ground, 3 bow-sword strung,
// 4 orb received, 5 orb in pouch, 6 pouch placed
// (cutscene), 7 High Priest heard the surprise, 8 dead
// monk searched, 9 High Priest told to report to Sir
// Tiffy, 10 complete.
//
// The client wire is varbit 1465 "devious_main" (varp
// 622 "devious_base" bits 0-7). Its values are not 1:1
// with the durable stages: Quest Helper's loadSteps
// keys are 0/10/20/30/40/50/60/70 and cache quest DB
// row 28 (table 0, column 19) completes at 80.
// stageWire() maps the durable stage onto those values,
// keeping existing save values untouched.
//
// The same varp carries "devious_altar" varbit 1466
// (Entrana altar multi-loc 10638 -> 409 normal / 10639
// pouch / 10640 scorched) and "devious_monk" varbit
// 1467 (Paterdomus spawn 6222 -> 4563 alive; the
// dead-monk spawn 6223 -> 4564).
//
// Requirements per the OSRS Wiki: Enter the Abyss,
// Wanted!, Troll Stronghold and Doric's Quest, plus 50
// Runecraft and 50 Fletching to start. 65 Smithing
// (boostable) may be missing when starting - the
// transcript only warns - and 50 Fletching (boostable)
// is needed to string the blade.
//
// Source: OSRS Wiki "Devious Minds", "Devious
// Minds/Quick guide", "Monk (Devious Minds)" and
// "Colossal pouch (Devious Minds)". Rewards: 1 Quest
// point, 5,000 Fletching, 5,000 Runecraft and 6,500
// Smithing experience.
//
// Gaps (upstream's, kept): the colossal-pouch insertion
// is a transcript gap, so the large-pouch wording is
// reused and the wiki's "The colossal pouch was so
// strong..." survival line is sent after the cutscene;
// the cutscene plays as its transcript lines in the
// chatbox (no camera pan) and the altar's orb state
// (varbit 1466) becomes the cache's scorched transform
// (2) as the last cutscene line ends; Sir Tiffy's
// "Something else." choice falls through to the
// transcript's unavailable marker; a degraded large
// pouch (5513) does not hold the orb but has no
// transcript line; the missing-level messages used when
// the player lacks 65 Smithing at the whetstone or 50
// Fletching at the stringing are standard server
// wording, as the transcript has no branch for them;
// the dead monk keeps its single search variant after
// the quest. Go-side: the monk/altar sibling varbits
// are also replayed at bootstrap-complete, so the login
// bootstrap cannot clobber them (the runtime already
// replays the main varbit there).

const (
	dvmPage     = "Devious Minds"
	dvmMonkPage = "Monk (Devious Minds)" // requirements gate page (flat steps)

	// NPC ids (NpcIdentifiers in the cache dump).
	dvmMonkNPCID       = 4563 // MONK_14, resolved spawn 6222
	dvmHighPriestNPCID = 4062 // HIGH_PRIEST
	dvmHighPriest3ID   = 4565 // HIGH_PRIEST_3
	dvmDeadMonkNPCID   = 4564 // COL_00FFFF_DEAD_MONK_COL, resolved spawn 6223

	dvmWhetstoneID = 10641 // ObjectIdentifiers.DORICS_WHETSTONE
	// Entrana's altar is a multi-loc with no cache name
	// (varbit 1466 picks 409/10639/10640), so it has no
	// generated identifier.
	dvmEntranaAltarID = 10638

	dvmVarp         = 622  // devious_base
	dvmMainVarbit   = 1465 // devious_main, varp 622 bits 0-7
	dvmAltarVarbit  = 1466 // devious_altar, varp 622 bits 22-23
	dvmMonkVarbit   = 1467 // devious_monk, varp 622 bits 27-28
	dvmAltarPouch   = 1
	dvmAltarScorch  = 2
	dvmSmithingReq  = 65
	dvmRunecraftReq = 50
	dvmFletchingReq = 50

	// Item ids (ItemIdentifiers in the cache dump).
	dvmSlenderBladeID     = 6817  // SLENDER_BLADE
	dvmBowSwordID         = 6818  // BOW_SWORD
	dvmOrbID              = 6821  // ORB
	dvmLargePouchID       = 5512  // LARGE_POUCH (5513 is degraded)
	dvmOrbPouchID         = 6819  // LARGE_POUCH_3, orb-filled large pouch
	dvmColossalOrbPouchID = 26906 // COLOSSAL_POUCH_5
	dvmColossalPouchID    = 26784 // COLOSSAL_POUCH
	dvmSmallPouchID       = 5509  // SMALL_POUCH

	dvmStageStarted     = 1
	dvmStageSlender     = 2
	dvmStageBowSword    = 3
	dvmStageOrbGiven    = 4
	dvmStageOrbInPouch  = 5
	dvmStageAltar       = 6
	dvmStagePriestTold  = 7
	dvmStageDeadMonk    = 8
	dvmStageReturned    = 9
	dvmStageComplete    = 10
	dvmWireStarted      = 10
	dvmWireBowSword     = 20
	dvmWireOrbGiven     = 30
	dvmWireCutscene     = 40
	dvmWirePriestTold   = 50
	dvmWireDeadMonk     = 60
	dvmWireReturned     = 70
	dvmWireComplete     = 80
	dvmStartHook        = "quest:devious-minds:start"
	dvmMetMonkAttr      = "devious-minds:met-monk"
	dvmBowSwordAttr     = "devious-minds:bow-sword-given"
	dvmColossalBaseAttr = "devious-minds:colossal-orb-base-pouch"

	// Variants on the "Devious Minds" page.
	dvmVStart        = "starting-off-talking-to-the-monk"
	dvmVMonkAgain    = "starting-off-talking-the-monk-again"
	dvmVGrind        = "starting-off-using-the-whetstone"
	dvmVString       = "starting-off-stringing-the-slender-blade"
	dvmVBringSword   = "starting-off-bringing-the-monk-the-bow-sword"
	dvmVAfterOrb     = "starting-off-talking-the-monk-after-receiving-the-orb"
	dvmVOrbSmall     = "starting-off-putting-the-orb-in-a-pouch-small-pouch"
	dvmVOrbMedium    = "starting-off-putting-the-orb-in-a-pouch-medium-pouch"
	dvmVOrbLarge     = "starting-off-putting-the-orb-in-a-pouch-large-pouch"
	dvmVOrbGiant     = "starting-off-putting-the-orb-in-a-pouch-giant-pouch"
	dvmVOrbCheck     = "starting-off-putting-the-orb-in-a-pouch-checking-the-orb-filled-large-pouch"
	dvmVOrbEmpty     = "starting-off-putting-the-orb-in-a-pouch-emptying-the-orb-filled-large-pouch"
	dvmVOrbOnAltar   = "going-to-entrana-trying-to-place-the-orb-on-the-altar"
	dvmVPlacePouch   = "going-to-entrana-placing-the-pouch-on-the-altar"
	dvmVSurprise     = "going-to-entrana-the-surprise"
	dvmVPriestAgain  = "going-to-entrana-talking-to-the-high-priest-again"
	dvmVFindDeadMonk = "investigating-the-surprise-finding-the-dead-monk"
	dvmVReturnPriest = "investigating-the-surprise-returning-to-the-high-priest-in-entrana"
	dvmVTiffyReport  = "wrapping-up-reporting-to-sir-tiffy"

	// Condition step ids (answers in answerCondition).
	dvmCondNotSpoken   = "5p0Y1-" // has not spoken to the monk
	dvmCondSpoken      = "a9tUp0" // has previously spoken to the monk
	dvmCondMissingReq  = "GK16o9" // lacks a quest skill requirement
	dvmCondHasOrb      = "6ambXW" // still has the orb
	dvmCondLostOrb     = "rtLNjv" // lost the orb
	dvmCondMeetsReq    = "qA2Npa" // may start Devious Minds
	dvmCondMissingGate = "gtGd_w" // may not start Devious Minds

	// Action/message step ids (effects in handleAction).
	dvmActGrindDone   = "wcQlqp"
	dvmActStringDone  = "Yfo5KF"
	dvmActGiveSword   = "5ln-VH"
	dvmActReceiveOrb  = "Iv_XNp"
	dvmActReceiveOrb2 = "Kb5na-"
	dvmActFindDead    = "En9UIu"
	dvmActComplete    = "WqZYOq"
	dvmActCutsceneEnd = "169WUP" // last line: the cutscene ends
)

var (
	dvmHighPriestIDs = map[int]bool{dvmHighPriestNPCID: true, dvmHighPriest3ID: true}
	dvmSirTiffyIDs   = map[int]bool{
		4687:  true, // SIR_TIFFY_CASHIEN
		8045:  true, // SIR_TIFFY_CASHIEN_2
		8157:  true, // SIR_TIFFY_CASHIEN_3
		8165:  true, // SIR_TIFFY_CASHIEN_4
		8173:  true, // SIR_TIFFY_CASHIEN_5
		11021: true, // SIR_TIFFY_CASHIEN_6
	}
	dvmMithril2hIDs = []int{1315, 1316, 14749} // MITHRIL_2H_SWORD{,_2,_3}
	// The bow string spool stores bow strings; using a
	// spool itself on the blade is not the transcript's
	// "normal bow string" step, so it is left alone.
	dvmBowStringIDs    = []int{1777, 1778}   // BOW_STRING{,_2}
	dvmMediumPouchIDs  = []int{5510, 5511}   // MEDIUM_POUCH{,_2}
	dvmGiantPouchIDs   = []int{5514, 5515}   // GIANT_POUCH{,_2}
	dvmColossalIDs     = []int{26784, 26786} // COLOSSAL_POUCH{,_3}
	dvmCutsceneActions = map[string]bool{
		"gQKdJg": true, "tmHDxu": true, "hArNnO": true,
		"g4Sc4m": true, "GQqLKi": true, dvmActCutsceneEnd: true,
	}
)

type deviousMinds struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func dvmHeldAny(p *game.Player, ids []int) bool {
	for _, id := range ids {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func dvmFindHeld(p *game.Player, ids []int) (int, bool) {
	for _, id := range ids {
		if p81Has(p, id, 1) {
			return id, true
		}
	}
	return 0, false
}

func dvmContains(ids []int, id int) bool {
	for _, held := range ids {
		if held == id {
			return true
		}
	}
	return false
}

func (d *deviousMinds) questActive(p *game.Player) bool {
	return d.quest.GetStage(p) >= dvmStageStarted && !d.quest.IsComplete(p)
}

// stageWire maps a durable stage to its varbit 1465
// value; existing 1..10 saves are preserved.
func (d *deviousMinds) stageWire(stage int, p *game.Player) int {
	switch {
	case stage >= dvmStageComplete:
		return dvmWireComplete
	case stage >= dvmStageReturned:
		return dvmWireReturned
	case stage >= dvmStageDeadMonk:
		return dvmWireDeadMonk
	case stage >= dvmStagePriestTold:
		return dvmWirePriestTold
	case stage >= dvmStageAltar:
		return dvmWireCutscene
	case stage >= dvmStageOrbGiven:
		return dvmWireOrbGiven
	case stage == dvmStageBowSword && p81Attr(p, dvmBowSwordAttr) > 0:
		return dvmWireBowSword
	case stage >= dvmStageStarted:
		return dvmWireStarted
	}
	return 0
}

// isQuestComplete queries another quest through the
// quest:is-complete contract; unregistered reads false.
func (d *deviousMinds) isQuestComplete(p *game.Player, key string) bool {
	request := &game.QuestStateRequest{Player: p, Key: key}
	d.api.EmitCustomEvent("quest:is-complete", request)
	return request.Answered && request.Complete
}

func dvmMeetsSkills(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillRunecrafting) >= dvmRunecraftReq &&
		p.Skills().CurrentLevel(game.SkillFletching) >= dvmFletchingReq
}

// meetsStartRequirements is the Monk (Devious Minds)
// page's "meets the requirements to start" check.
func (d *deviousMinds) meetsStartRequirements(p *game.Player) bool {
	return dvmMeetsSkills(p) &&
		d.isQuestComplete(p, "enter_the_abyss") &&
		d.isQuestComplete(p, "wanted") &&
		d.isQuestComplete(p, "troll_stronghold") &&
		d.isQuestComplete(p, "dorics_quest")
}

// missingSkillRequirements is the start variant's
// warning condition: any of the three quest skills
// missing.
func dvmMissingSkills(p *game.Player) bool {
	return p.Skills().CurrentLevel(game.SkillSmithing) < dvmSmithingReq ||
		p.Skills().MaxLevel(game.SkillRunecrafting) < dvmRunecraftReq ||
		p.Skills().CurrentLevel(game.SkillFletching) < dvmFletchingReq
}

func dvmHasOrb(p *game.Player) bool {
	return p81Has(p, dvmOrbID, 1) || p81Has(p, dvmOrbPouchID, 1) ||
		p81Has(p, dvmColossalOrbPouchID, 1)
}

func dvmMetMonk(p *game.Player) bool { return p81Attr(p, dvmMetMonkAttr) > 0 }

func dvmGiveOrb(p *game.Player) bool {
	if p81Has(p, dvmOrbID, 1) {
		return true
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need a free inventory slot to take the orb.")
		return false
	}
	p81Give(p, dvmOrbID, 1)
	return true
}

func (d *deviousMinds) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= dvmStageComplete:
		return []string{
			"<str>I helped a monk outside the Paterdomus Temple by turning a</str>",
			"<str>mithril 2h sword into a bow-sword for him.</str>",
			"",
			"<str>I smuggled his orb onto Entrana in a pouch, but it was a</str>",
			"<str>teleport beacon for an assassin who stole the temple's relic.</str>",
			"",
			"<str>I reported the theft to Sir Tiffy Cashien in Falador Park.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= dvmStageReturned:
		return []string{
			"<str>I placed the orb on the altar in Entrana's church and saw an</str>",
			"<str>assassin steal the temple's relic.</str>",
			"",
			"I should report the theft to <col=800000>Sir Tiffy Cashien</col>",
			"in <col=800000>Falador Park</col>.",
		}
	case stage >= dvmStageDeadMonk:
		return []string{
			"<str>I placed the orb on the altar in Entrana's church and saw an</str>",
			"<str>assassin steal the temple's relic.</str>",
			"",
			"I found the monk dead at <col=800000>Paterdomus</col>.",
			"I should tell the <col=800000>High Priest</col> on Entrana.",
		}
	case stage >= dvmStagePriestTold:
		return []string{
			"<str>I placed the orb on the altar in Entrana's church and saw an</str>",
			"<str>assassin steal the temple's relic.</str>",
			"",
			"The <col=800000>High Priest</col> wants me to return to",
			"<col=800000>Paterdomus</col> and look for the 'monk'.",
		}
	case stage >= dvmStageAltar:
		return []string{
			"<str>I smuggled the monk's orb onto Entrana and placed it on the</str>",
			"<str>altar in the church.</str>",
			"",
			"I should speak to the <col=800000>High Priest</col>.",
		}
	case stage >= dvmStageOrbInPouch:
		return []string{
			"<str>The monk gave me a delicate orb to smuggle onto Entrana.</str>",
			"",
			"I have hidden the orb in my pouch. I should place it on the",
			"altar in <col=800000>Entrana's church</col>.",
		}
	case stage >= dvmStageOrbGiven:
		return []string{
			"<str>I made the bow-sword and gave it to the monk outside the</str>",
			"<str>Paterdomus Temple.</str>",
			"",
			"He gave me a delicate <col=800000>orb</col> to smuggle onto",
			"<col=800000>Entrana</col>. I should hide the orb in a large",
			"<col=800000>pouch</col> before placing it on the altar.",
		}
	case stage >= dvmStageStarted:
		lines := []string{
			"<str>I spoke to a monk outside the Paterdomus Temple and agreed to</str>",
			"<str>help him build a strange weapon.</str>",
			"",
		}
		switch {
		case p81Has(p, dvmBowSwordID, 1):
			lines = append(lines, "I have made the <col=800000>bow-sword</col>. I should take", "it to the monk.")
		case p81Has(p, dvmSlenderBladeID, 1):
			lines = append(lines, "I need to use a <col=800000>bow string</col> on the slender", "blade.")
		case dvmHeldAny(p, dvmMithril2hIDs):
			lines = append(lines,
				"I need to grind the <col=800000>mithril 2h sword</col> on",
				"Doric's <col=800000>whetstone</col>.")
		default:
			lines = append(lines,
				"I need a <col=800000>mithril 2h sword</col> and a",
				"<col=800000>bow string</col>, and to use Doric's whetstone.")
		}
		return lines
	}
	return []string{
		"I can start this quest by talking to a <col=800000>monk</col> outside",
		"the <col=800000>Paterdomus Temple</col>, east of Varrock.",
		"",
		"I need 50 <col=800000>Runecraft</col> and 50 <col=800000>Fletching</col>",
		"and to have completed <col=800000>Enter the Abyss</col>,",
		"<col=800000>Wanted!</col>,",
		"<col=800000>Troll Stronghold</col> and <col=800000>Doric's Quest</col>.",
	}
}

func dvmReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillFletching, 5000)
	p.Skills().AddExperiences(game.SkillRunecrafting, 5000)
	p.Skills().AddExperiences(game.SkillSmithing, 6500)
}

// selectVariant picks which transcript variant each
// quest NPC plays, by stage.
func (d *deviousMinds) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	stage := d.quest.GetStage(p)
	switch {
	case ctx.NpcID == dvmMonkNPCID:
		if stage == 0 {
			// The requirements gate lives in the Monk
			// page's own conditions.
			if d.meetsStartRequirements(p) {
				return plugins.DialogueVariant(dvmVStart)
			}
			return p81Variant(dvmMonkPage, "")
		}
		if stage < dvmStageOrbGiven {
			if p81Has(p, dvmBowSwordID, 1) || p81Attr(p, dvmBowSwordAttr) > 0 {
				return plugins.DialogueVariant(dvmVBringSword)
			}
			return plugins.DialogueVariant(dvmVMonkAgain)
		}
		return plugins.DialogueVariant(dvmVAfterOrb)
	case dvmHighPriestIDs[ctx.NpcID]:
		switch stage {
		case dvmStageAltar:
			d.quest.SetStage(p, dvmStagePriestTold)
			return plugins.DialogueVariant(dvmVSurprise)
		case dvmStagePriestTold:
			return plugins.DialogueVariant(dvmVPriestAgain)
		case dvmStageDeadMonk:
			d.quest.SetStage(p, dvmStageReturned)
			return plugins.DialogueVariant(dvmVReturnPriest)
		}
	case dvmSirTiffyIDs[ctx.NpcID] && stage == dvmStageReturned:
		return plugins.DialogueVariant(dvmVTiffyReport)
	}
	return nil
}

// answerCondition answers the page's prose conditions;
// it also records that the monk was met.
func (d *deviousMinds) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != dvmMonkNPCID {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case dvmCondNotSpoken:
		met := dvmMetMonk(p)
		p.SetAttribute(dvmMetMonkAttr, 1)
		return p81Answer(!met)
	case dvmCondSpoken:
		met := dvmMetMonk(p)
		p.SetAttribute(dvmMetMonkAttr, 1)
		return p81Answer(met)
	case dvmCondMissingReq:
		return p81Answer(dvmMissingSkills(p))
	case dvmCondHasOrb:
		return p81Answer(dvmHasOrb(p))
	case dvmCondLostOrb:
		return p81Answer(!dvmHasOrb(p))
	case dvmCondMeetsReq:
		return p81Answer(d.meetsStartRequirements(p))
	case dvmCondMissingGate:
		p.SetAttribute(dvmMetMonkAttr, 1)
		return p81Answer(!d.meetsStartRequirements(p))
	}
	return nil
}

func (d *deviousMinds) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != dvmStartHook || event.NPCID != dvmMonkNPCID {
		return
	}
	p := event.Player
	if d.quest.GetStage(p) != 0 || !d.meetsStartRequirements(p) {
		return
	}
	p.SetAttribute(dvmMetMonkAttr, 1)
	d.quest.SetStage(p, dvmStageStarted)
}

// handleAction applies the transcript's item hand-outs
// and stage directions, keyed by step id.
func (d *deviousMinds) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case dvmActGrindDone:
		if !d.questActive(p) {
			return
		}
		mithrilID, held := dvmFindHeld(p, dvmMithril2hIDs)
		if !held {
			return
		}
		p81Delete(p, mithrilID, 1)
		p81Give(p, dvmSlenderBladeID, 1)
		if d.quest.GetStage(p) < dvmStageSlender {
			d.quest.SetStage(p, dvmStageSlender)
		}
	case dvmActStringDone:
		if !d.questActive(p) {
			return
		}
		stringID, held := dvmFindHeld(p, dvmBowStringIDs)
		if !held || !p81Has(p, dvmSlenderBladeID, 1) {
			return
		}
		p81Delete(p, stringID, 1)
		p81Delete(p, dvmSlenderBladeID, 1)
		p81Give(p, dvmBowSwordID, 1)
		if d.quest.GetStage(p) < dvmStageBowSword {
			d.quest.SetStage(p, dvmStageBowSword)
		}
	case dvmActGiveSword:
		if !d.questActive(p) || !p81Has(p, dvmBowSwordID, 1) {
			return
		}
		p81Delete(p, dvmBowSwordID, 1)
		p.SetAttribute(dvmBowSwordAttr, 1)
		// Quest Helper key 20: the hand-in step, before
		// the orb is received.
		if sender := questSenderOf(p); sender != nil {
			sender.SendVarbit(dvmMainVarbit, dvmWireBowSword)
		}
	case dvmActReceiveOrb:
		if !d.questActive(p) || d.quest.GetStage(p) >= dvmStageOrbGiven {
			return
		}
		if dvmGiveOrb(p) {
			d.quest.SetStage(p, dvmStageOrbGiven)
		}
	case dvmActReceiveOrb2:
		if !d.questActive(p) || !dvmGiveOrb(p) {
			return
		}
		// A lost pouch reopens the orb-in-pouch leg;
		// without this reset the item-on-item handler
		// refuses the replacement orb and the quest locks.
		if d.quest.GetStage(p) == dvmStageOrbInPouch {
			d.quest.SetStage(p, dvmStageOrbGiven)
		}
	case dvmActFindDead:
		if stage := d.quest.GetStage(p); stage >= dvmStageAltar && stage < dvmStageDeadMonk {
			d.quest.SetStage(p, dvmStageDeadMonk)
		}
	case dvmActComplete:
		event.Handled = true
		event.End = true
		if d.questActive(p) && d.quest.GetStage(p) >= dvmStageReturned {
			d.quest.Complete(p, CompleteOptions{})
		}
	default:
		if !dvmCutsceneActions[event.StepID] {
			return
		}
		event.Handled = true
		if event.Text != "" {
			p.SendMessage(event.Text)
		}
		if event.StepID == dvmActCutsceneEnd {
			if sender := questSenderOf(p); sender != nil {
				sender.SendVarbit(dvmAltarVarbit, dvmAltarScorch)
			}
		}
	}
}

// handleItemOnObject: mithril 2h onto Doric's
// whetstone; the orb and pouches onto the altar.
func (d *deviousMinds) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.ObjectID == dvmWhetstoneID {
		if !dvmContains(dvmMithril2hIDs, event.ItemID) {
			return
		}
		if stage := d.quest.GetStage(p); stage < dvmStageStarted || stage >= dvmStageOrbGiven {
			return
		}
		event.Handled = true
		if p.Skills().CurrentLevel(game.SkillSmithing) < dvmSmithingReq {
			p.SendMessage("You need a Smithing level of 65 to grind this blade.")
			return
		}
		d.rt.startTranscript(p, dvmMonkNPCID, dvmPage, dvmVGrind, nil)
		return
	}
	if event.ObjectID != dvmEntranaAltarID {
		return
	}
	if event.ItemID == dvmOrbID {
		if !d.questActive(p) {
			return
		}
		event.Handled = true
		d.rt.startTranscript(p, dvmHighPriestNPCID, dvmPage, dvmVOrbOnAltar, nil)
		return
	}
	if event.ItemID == dvmOrbPouchID || event.ItemID == dvmColossalOrbPouchID {
		if d.quest.GetStage(p) != dvmStageOrbInPouch {
			return
		}
		event.Handled = true
		colossal := event.ItemID == dvmColossalOrbPouchID
		// The large pouch is destroyed with the orb; the
		// colossal pouch survives.
		if !colossal {
			p81Delete(p, dvmOrbPouchID, 1)
		}
		if sender := questSenderOf(p); sender != nil {
			sender.SendVarbit(dvmMonkVarbit, 1) // the monk is replaced by his corpse
			sender.SendVarbit(dvmAltarVarbit, dvmAltarPouch)
		}
		d.quest.SetStage(p, dvmStageAltar)
		d.rt.startTranscript(p, dvmHighPriestNPCID, dvmPage, dvmVPlacePouch, nil)
		if colossal {
			p.SendMessage("The colossal pouch was so strong that it survived the blast from the glowing orb.")
		}
	}
}

// handleItemOnItem: slender blade + bow string, and the
// orb into a pouch.
func (d *deviousMinds) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	pairHas := func(id int) bool {
		return event.UsedItemID == id || event.UsedWithItemID == id
	}
	stringID, hasString := 0, false
	for _, id := range dvmBowStringIDs {
		if pairHas(id) {
			stringID, hasString = id, true
		}
	}
	if pairHas(dvmSlenderBladeID) && hasString {
		if !d.questActive(p) {
			return
		}
		event.Handled = true
		if p.Skills().CurrentLevel(game.SkillFletching) < dvmFletchingReq {
			p.SendMessage("You need a Fletching level of 50 to string this blade.")
			return
		}
		p81Delete(p, stringID, 1)
		p81Delete(p, dvmSlenderBladeID, 1)
		p81Give(p, dvmBowSwordID, 1)
		if d.quest.GetStage(p) < dvmStageBowSword {
			d.quest.SetStage(p, dvmStageBowSword)
		}
		d.rt.startTranscript(p, dvmMonkNPCID, dvmPage, dvmVString, nil)
		return
	}
	if !pairHas(dvmOrbID) {
		return
	}
	pouchID := event.UsedWithItemID
	if event.UsedWithItemID == dvmOrbID {
		pouchID = event.UsedItemID
	}
	if d.quest.GetStage(p) != dvmStageOrbGiven {
		return
	}
	event.Handled = true
	switch {
	case pouchID == dvmSmallPouchID:
		d.rt.startTranscript(p, dvmMonkNPCID, dvmPage, dvmVOrbSmall, nil)
	case dvmContains(dvmMediumPouchIDs, pouchID):
		d.rt.startTranscript(p, dvmMonkNPCID, dvmPage, dvmVOrbMedium, nil)
	case dvmContains(dvmGiantPouchIDs, pouchID):
		d.rt.startTranscript(p, dvmMonkNPCID, dvmPage, dvmVOrbGiant, nil)
	case pouchID == dvmLargePouchID:
		p81Delete(p, dvmOrbID, 1)
		p81Delete(p, dvmLargePouchID, 1)
		p81Give(p, dvmOrbPouchID, 1)
		d.quest.SetStage(p, dvmStageOrbInPouch)
		d.rt.startTranscript(p, dvmMonkNPCID, dvmPage, dvmVOrbLarge, nil)
	case dvmContains(dvmColossalIDs, pouchID):
		p81Delete(p, dvmOrbID, 1)
		p81Delete(p, pouchID, 1)
		p81Give(p, dvmColossalOrbPouchID, 1)
		p.SetAttribute(dvmColossalBaseAttr, pouchID)
		d.quest.SetStage(p, dvmStageOrbInPouch)
		// The colossal-pouch variant is a transcript
		// gap; the large-pouch words fit.
		p.SendMessage("You hide the orb in the pouch.")
	default:
		event.Handled = false
	}
}

// handlePouchCheck is Check on the orb-filled pouch.
func (d *deviousMinds) handlePouchCheck(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ItemID != dvmOrbPouchID && event.ItemID != dvmColossalOrbPouchID {
		return false
	}
	d.rt.startTranscript(event.Player, dvmMonkNPCID, dvmPage, dvmVOrbCheck, nil)
	return true
}

// handlePouchEmpty is Empty on the orb-filled pouch.
func (d *deviousMinds) handlePouchEmpty(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ItemID != dvmOrbPouchID && event.ItemID != dvmColossalOrbPouchID {
		return false
	}
	p := event.Player
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You need one free inventory slot to empty the pouch.")
		return true
	}
	isColossal := event.ItemID == dvmColossalOrbPouchID
	returnedPouchID := dvmLargePouchID
	if isColossal {
		returnedPouchID = dvmColossalPouchID
		if saved := p81Attr(p, dvmColossalBaseAttr); dvmContains(dvmColossalIDs, saved) {
			returnedPouchID = saved
		}
	}
	p81Delete(p, event.ItemID, 1)
	p81Give(p, dvmOrbID, 1)
	p81Give(p, returnedPouchID, 1)
	if isColossal {
		p.SetAttribute(dvmColossalBaseAttr, 0)
	}
	if d.quest.GetStage(p) == dvmStageOrbInPouch {
		d.quest.SetStage(p, dvmStageOrbGiven)
	}
	d.rt.startTranscript(p, dvmMonkNPCID, dvmPage, dvmVOrbEmpty, nil)
	return true
}

// handleDeadMonkSearch searches the dead monk at
// Paterdomus (upstream's plain onNpcInteraction, on the
// any-NPC named-action form).
func (d *deviousMinds) handleDeadMonkSearch(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != dvmDeadMonkNPCID {
		return false
	}
	if d.quest.GetStage(event.Player) < dvmStageAltar {
		return false
	}
	d.rt.startTranscript(event.Player, dvmDeadMonkNPCID, dvmPage, dvmVFindDeadMonk, event.NPC)
	return true
}

// sendQuestVarbits mirrors the dead-monk varbit from
// the stage (login and ::quest jumps).
func (d *deviousMinds) sendQuestVarbits(p *game.Player) {
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	value := 0
	if d.quest.GetStage(p) >= dvmStageAltar {
		value = 1
	}
	sender.SendVarbit(dvmMonkVarbit, value)
}

func (d *deviousMinds) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil || event.Key != "devious_minds" {
		return
	}
	d.sendQuestVarbits(event.Player)
}

// syncLoginVarbits replays the sibling varbits: the
// dead-monk transform, and the altar, which stays
// scorched once the cutscene has played (stage 6 is
// the cutscene placement, so the durable post-cutscene
// transform is re-sent).
func (d *deviousMinds) syncLoginVarbits(p *game.Player) {
	d.sendQuestVarbits(p)
	if sender := questSenderOf(p); sender != nil {
		value := 0
		if d.quest.GetStage(p) >= dvmStageAltar {
			value = dvmAltarScorch
		}
		sender.SendVarbit(dvmAltarVarbit, value)
	}
}

func (d *deviousMinds) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	d.syncLoginVarbits(event.Player)
	d.rt.refreshQuestList(event.Player, false)
}

func (d *deviousMinds) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		d.syncLoginVarbits(p)
	}
}

func registerDeviousMinds(rt *runtime, api *plugins.Api) *deviousMinds {
	d := &deviousMinds{rt: rt, api: api}
	api.PersistAttribute(dvmMetMonkAttr)
	api.PersistAttribute(dvmBowSwordAttr, 0)
	api.PersistAttribute(dvmColossalBaseAttr, 0)
	d.quest = rt.registerQuest(api, QuestDef{
		Key:             "devious_minds",
		Name:            dvmPage,
		VarpID:          dvmVarp,
		HasVarp:         true,
		VarbitID:        dvmMainVarbit,
		HasVarbit:       true,
		VarpValue:       d.stageWire,
		StartedValue:    intPtr(dvmStageStarted),
		CompletionValue: intPtr(dvmStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillFletching, Amount: 5000, Label: "Fletching"},
			{SkillID: game.SkillRunecrafting, Amount: 5000, Label: "Runecraft"},
			{SkillID: game.SkillSmithing, Amount: 6500, Label: "Smithing"},
		},
		BuildJournal: d.journal,
		OnReward:     dvmReward,
	})
	api.OnNpcDialogueVariant(d.selectVariant)
	api.OnNpcDialogueCondition(d.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", d.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", d.handleAction)
	api.OnCustomEvent("quest:stage-changed", d.handleStageChanged)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Search": d.handleDeadMonkSearch,
	})
	noted := false
	api.OnItemOnObject(d.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(d.handleItemOnItem, nil)
	api.OnItemActionNamed("Large pouch", map[string]plugins.ItemActionHandler{
		"Check": d.handlePouchCheck, "Empty": d.handlePouchEmpty,
	}, nil)
	api.OnItemActionNamed("Colossal pouch", map[string]plugins.ItemActionHandler{
		"Check": d.handlePouchCheck, "Empty": d.handlePouchEmpty,
	}, nil)
	api.OnPlayerLogin(d.handleLogin)
	api.OnCustomEvent("player:bootstrap-complete", d.handleBootstrap)
	return d
}

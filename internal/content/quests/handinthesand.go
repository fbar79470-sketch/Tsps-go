package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Hand in the Sand (HandInTheSand.Quest.js, 1,100
// lines, members). Words from "The Hand in the Sand"
// transcript page; variant selectors for Bert, the Guard
// Captain, Zavistic Rarve, Sandy, Betty and Mazion,
// prose-condition answers, start hook, item hand-ins and
// item-on-object/NPC actions.
//
// Stages (varbit 1527 in varp 635 bits 0-8): 10
// investigate hand, 20 ask wizards, 30 Bert's hours, 40
// visit Sandy, 50 confront Bert, 60 deliver scroll, 70
// make serum, 80 distract Sandy, 90 drugged coffee, 100
// activate orb, 110 interrogate Sandy, 120 return orb,
// 130 gather runes, 140 search Entrana, 150 return head,
// 160 complete. Zogre Flesh Eaters (unported) shares the
// Wizards' Guild bell and Zavistic; this quest claims
// the bell only on its bell stages and yields while
// Zogre still needs it (read from Zogre's attributes).
//
// Gaps (upstream's, kept): no sandpit cutscene/camera,
// no Bert daily sand delivery or guild shop unlock;
// requirement check only closes the transcript branch;
// pickpocket/distraction always succeed; lens on counter
// without doorway/light check.

const (
	hsPage             = "The Hand in the Sand"
	hsVarbit           = 1527
	hsVarbitTele       = 1531
	hsVarbitSerum      = 1532
	hsVarbitCounter    = 1537
	hsStageInvestigate = 10
	hsStageWizards     = 20
	hsStageBertHours   = 30
	hsStageVisitSandy  = 40
	hsStageConfront    = 50
	hsStageScroll      = 60
	hsStageSerum       = 70
	hsStageDistract    = 80
	hsStageDrug        = 90
	hsStageActivate    = 100
	hsStageInterrogate = 110
	hsStageReturnOrb   = 120
	hsStageRunes       = 130
	hsStageEntrana     = 140
	hsStageReturnHead  = 150
	hsStageComplete    = 160

	hsZavisticID = 881
	hsCaptainID  = 5383
	hsSandyID    = 5384
	hsSandy2ID   = 5385
	hsMazionID   = 5386
	hsBertID     = 5815
	hsBert2ID    = 5819
	hsBettyID    = 5905

	hsSandyHandID     = 6945
	hsBeerHandID      = 6946
	hsBertsRotaID     = 6947
	hsSandysRotaID    = 6948
	hsScrollID        = 6949
	hsOrbID           = 6950
	hsOrbActiveID     = 6951
	hsSerumID         = 6952
	hsBottledWaterID  = 6953
	hsRedberryJuiceID = 6954
	hsPinkDyeID       = 6955
	hsLensID          = 6956
	hsHeadID          = 6957
	hsSandID          = 6958
	hsBeerID          = 1917
	hsVialID          = 229
	hsRedberriesID    = 1951
	hsWhiteBerriesID  = 239
	hsLanternLensID   = 4542
	hsEarthRuneID     = 557
	hsBucketSandID    = 1783

	hsDeskID    = 10805
	hsMugID     = 10807
	hsCounterID = 10813
	hsBellID    = 6847

	hsSerumUnstarted = 0
	hsSerumBottle    = 1
	hsSerumJuice     = 2
	hsSerumDye       = 3
	hsSerumLens      = 4
	hsSerumMade      = 5
	hsSerumFinished  = 6

	hsStartHook       = "quest:hand-in-the-sand:start"
	hsSerumAttr       = "quest.hand_in_the_sand.serum"
	hsCounterAttr     = "quest.hand_in_the_sand.counter"
	hsTeleportedAttr  = "hand-in-the-sand:teleported-to-betty"
	hsZogreStageAttr  = "quest.zogre_flesh_eaters.stage"
	hsZogreSearchAttr = "quest.zogre_flesh_eaters.search"
)

var hsQuestionAttrs = []string{
	"quest.hand_in_the_sand.question1",
	"quest.hand_in_the_sand.question2",
	"quest.hand_in_the_sand.question3",
}

var hsQuestionOptions = map[string]int{
	"Why is Bert's rota different from the original?":    0,
	"Why doesn't Bert remember the change in his hours?": 1,
	"What happened to the wizard?":                       2,
}

var hsBellStages = map[int]bool{
	hsStageWizards: true, hsStageScroll: true, hsStageSerum: true,
	hsStageReturnOrb: true, hsStageRunes: true, hsStageReturnHead: true,
}

type handInTheSand struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func (h *handInTheSand) serumLevel(p *game.Player) int { return p81Attr(p, hsSerumAttr) }

func (h *handInTheSand) setSerum(p *game.Player, value int) {
	p.SetAttribute(hsSerumAttr, value)
	tgSetVarbit(p, hsVarbitSerum, value)
}

func (h *handInTheSand) syncCounter(p *game.Player) {
	stage := k132aQuestStage(h.rt, p, "while_guthix_sleeps")
	if stage >= 250 && stage < 280 {
		return
	}
	value := 0
	if p81Flag(p, hsCounterAttr) {
		value = 1
	}
	tgSetVarbit(p, hsVarbitCounter, value)
}

func (h *handInTheSand) setCounter(p *game.Player, placed bool) {
	p81SetFlag(p, hsCounterAttr, placed)
	h.syncCounter(p)
}

func (h *handInTheSand) syncAuxiliaries(p *game.Player) {
	tgSetVarbit(p, hsVarbitSerum, h.serumLevel(p))
	teleported := 0
	if p81Attr(p, hsTeleportedAttr) == 1 {
		teleported = 1
	}
	tgSetVarbit(p, hsVarbitTele, teleported)
	h.syncCounter(p)
}

func (h *handInTheSand) allQuestionsAsked(p *game.Player) bool {
	for _, attr := range hsQuestionAttrs {
		if p.GetAttribute(attr) != false {
			return false
		}
	}
	return true
}

func (h *handInTheSand) zogreState(p *game.Player) (started bool, progress int) {
	stage := p81Attr(p, hsZogreStageAttr)
	return stage >= 2 && stage < 4, p81Attr(p, hsZogreSearchAttr)
}

func (h *handInTheSand) zogreNeedsBell(p *game.Player) bool {
	started, progress := h.zogreState(p)
	return started && progress < 4
}

func (h *handInTheSand) zogreNeedsZavistic(p *game.Player) bool {
	started, progress := h.zogreState(p)
	return started && progress >= 4
}

func (h *handInTheSand) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= hsStageComplete {
		return []string{
			"<str>Bert the sandpit worker in Yanille asked me to</str>",
			"<str>investigate the hand he found in the sand.</str>",
			"<str>I tracked down Clarence's murderer, the sand</str>",
			"<str>merchant Sandy, and had the sandpit refilled.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage <= 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Bert</col> in",
			"<col=800000>Yanille</col>, in the house near the <col=800000>Sandpit</col>.",
			"",
			"Before I begin I will need to:",
			"Have level 17 <col=800000>Thieving</col>.",
			"Have level 49 <col=800000>Crafting</col>.",
		}
	}
	lines := []string{
		"<str>Bert the sandpit worker in Yanille asked me to</str>",
		"<str>investigate the hand he found in the sand.</str>",
	}
	add := func(cond bool, ls ...string) {
		if cond {
			lines = append(lines, ls...)
		}
	}
	add(stage >= hsStageInvestigate && stage < hsStageWizards,
		"I should show the hand to the <col=800000>Guard Captain</col>",
		"in the <col=800000>Dragon Inn</col> south of the sandpit, with a beer.")
	add(stage >= hsStageWizards, "<str>I have spoken to the Guard Captain.</str>")
	add(stage >= hsStageWizards && stage < hsStageBertHours,
		"I need to see if the <col=800000>Wizards</col> in the guild in",
		"<col=800000>Yanille</col> know anything about the hand.")
	add(stage >= hsStageBertHours, "<str>I have shown the hand to the Wizards in Yanille.</str>")
	add(stage >= hsStageBertHours && stage < hsStageVisitSandy,
		"Find out why <col=800000>Bert's</col> hours have changed.")
	add(stage >= hsStageVisitSandy, "<str>I have Bert's copy of the rota.</str>")
	add(stage >= hsStageVisitSandy && stage < hsStageConfront,
		"I should ask <col=800000>Sandy</col> at the Sand Corp offices",
		"in <col=800000>Brimhaven</col> about Bert's rota.")
	add(stage >= hsStageConfront, "<str>I have Sandy's copy of the rota.</str>")
	add(stage >= hsStageConfront && stage < hsStageScroll,
		"Show <col=800000>Bert</col> the changes in his hours.")
	add(stage >= hsStageScroll && stage < hsStageSerum,
		"Ring the bell at the <col=800000>Wizard Guild</col> in Yanille and",
		"give the scroll to <col=800000>Zavistic Rarve</col>.")
	add(stage >= hsStageSerum, "<str>I have taken the scroll to Zavistic Rarve.</str>")
	if stage >= hsStageSerum && stage < hsStageDistract {
		serum := h.serumLevel(p)
		lines = append(lines,
			"<col=800000>Betty</col> in <col=800000>Port Sarim</col> is helping me make a",
			"<col=800000>Truth Serum</col> to use on Sandy:")
		if serum >= hsSerumDye {
			lines = append(lines, "<str>I have made the pink dye.</str>")
		} else {
			lines = append(lines, "I need to make some redberry juice and pink dye.")
		}
		if serum >= hsSerumLens {
			lines = append(lines, "<str>I have made the rose tinted lens.</str>")
		} else {
			lines = append(lines, "I need to make a rose tinted lens.")
		}
		if serum >= hsSerumMade {
			lines = append(lines, "<str>I have the truth serum.</str>")
		} else {
			lines = append(lines, "I need to focus the lens on Betty's counter.")
		}
		if serum >= hsSerumFinished {
			lines = append(lines, "<str>I have added the sand to the serum.</str>")
		} else {
			lines = append(lines, "I need something personal from Sandy to finish it.")
		}
	}
	add(stage >= hsStageDistract && stage < hsStageDrug,
		"Find a way to make <col=800000>Sandy</col> drink the <col=800000>Truth Serum</col>.")
	add(stage >= hsStageDrug, "<str>I have distracted Sandy successfully.</str>")
	add(stage >= hsStageDrug && stage < hsStageActivate,
		"I should pour the serum into <col=800000>Sandy's coffee</col>.")
	add(stage >= hsStageActivate, "<str>I have drugged Sandy's coffee.</str>")
	add(stage >= hsStageActivate && stage < hsStageInterrogate,
		"I must activate the <col=800000>magical scrying orb</col> and then",
		"question Sandy about the hand.")
	add(stage >= hsStageInterrogate, "<str>I have activated the magical scrying orb.</str>")
	add(stage >= hsStageInterrogate && stage < hsStageReturnOrb,
		"Ask <col=800000>Sandy</col> about the <col=800000>Hand in the Sand</col>.")
	add(stage >= hsStageReturnOrb, "<str>I have interrogated Sandy.</str>")
	add(stage >= hsStageReturnOrb && stage < hsStageRunes,
		"Return the information to <col=800000>Zavistic Rarve</col> in the",
		"<col=800000>Yanille</col> wizard guild.")
	add(stage >= hsStageRunes, "<str>I have returned the information from the orb.</str>")
	add(stage >= hsStageRunes && stage < hsStageEntrana,
		"Bring <col=800000>Zavistic</col> 5 <col=800000>earth runes</col> and a",
		"<col=800000>bucket of sand</col>.")
	add(stage >= hsStageEntrana, "<str>The sandpit has been enchanted.</str>")
	add(stage >= hsStageEntrana && stage < hsStageReturnHead,
		"Visit the <col=800000>Entrana sandpit</col> and return any other",
		"wizard parts.")
	add(stage >= hsStageReturnHead, "<str>I have retrieved the head of a wizard.</str>")
	add(stage >= hsStageReturnHead && stage < hsStageComplete,
		"Return the <col=800000>wizard's head</col> to <col=800000>Zavistic Rarve</col>.")
	return lines
}

// ---- variants ----

func (h *handInTheSand) bertVariant(p *game.Player) string {
	stage := h.quest.GetStage(p)
	switch {
	case stage >= hsStageComplete:
		return ""
	case stage >= hsStageScroll:
		return "returning-to-bert-with-his-original-rota-talking-afterwards"
	case stage >= hsStageConfront:
		return "returning-to-bert-with-his-original-rota"
	case stage >= hsStageVisitSandy:
		return "getting-bert-s-rota-talking-to-bert-afterwards"
	case stage >= hsStageBertHours:
		return "getting-bert-s-rota"
	case stage >= hsStageWizards:
		return "talking-to-guard-captain-talking-to-bert-afterwards"
	case stage >= hsStageInvestigate:
		if p81Has(p, hsSandyHandID, 1) {
			return "talking-to-bert-talking-to-bert-again"
		}
		return "talking-to-guard-captain-talking-to-bert-afterwards"
	default:
		return "talking-to-bert"
	}
}

func (h *handInTheSand) captainVariant(p *game.Player) string {
	stage := h.quest.GetStage(p)
	switch {
	case stage >= hsStageComplete:
		return ""
	case stage >= hsStageBertHours:
		return "talking-to-zavistic-rarve-talking-to-guard-captain-afterwards"
	case stage >= hsStageWizards:
		if p81Has(p, hsBeerHandID, 1) {
			return "talking-to-zavistic-rarve-talking-to-guard-captain-afterwards"
		}
		return "talking-to-guard-captain-reclaiming-the-beer-soaked-hand-from-the-captain"
	case stage >= hsStageInvestigate:
		if p81Has(p, hsBeerID, 1) && p81Has(p, hsSandyHandID, 1) {
			return "talking-to-guard-captain-talking-again-with-a-beer"
		}
		return "talking-to-guard-captain"
	}
	return ""
}

func (h *handInTheSand) sandyVariant(p *game.Player) string {
	stage := h.quest.GetStage(p)
	switch {
	case stage >= hsStageComplete:
		return ""
	case stage == hsStageVisitSandy:
		if p81Has(p, hsSandysRotaID, 1) {
			return "getting-sandy-s-rota-talking-to-sandy-with-sandy-s-rota-in-the-inventory"
		}
		return "getting-sandy-s-rota-talking-to-sandy"
	case stage == hsStageConfront:
		if p81Has(p, hsSandysRotaID, 1) {
			return "getting-sandy-s-rota-talking-to-sandy-with-sandy-s-rota-in-the-inventory"
		}
		return ""
	case stage == hsStageDistract:
		return "the-truth-serum-distracting-sandy"
	case stage >= hsStageInterrogate && stage < hsStageReturnOrb:
		return "the-truth-serum-talking-to-sandy-afterwards"
	case stage >= hsStageSerum:
		return "the-truth-serum-talking-to-sandy-again"
	}
	return ""
}

func (h *handInTheSand) zavisticVariant(p *game.Player) string {
	stage := h.quest.GetStage(p)
	switch {
	case stage >= hsStageComplete:
		return ""
	case stage >= hsStageReturnHead:
		if p81Has(p, hsHeadID, 1) {
			return "checking-the-entrana-sandpit-if-the-player-has-checked-the-entrana-sandpit"
		}
		return "checking-the-entrana-sandpit-if-the-player-has-not-checked-the-entrana-sandpit"
	case stage >= hsStageEntrana:
		return "checking-the-entrana-sandpit-if-the-player-has-not-checked-the-entrana-sandpit"
	case stage >= hsStageRunes:
		return "returning-back-to-zavistic-with-the-magical-orb-talking-to-zavistic-rarve-again"
	case stage >= hsStageReturnOrb:
		return "returning-back-to-zavistic-with-the-magical-orb"
	case stage >= hsStageInterrogate:
		return "returning-back-to-zavistic-talking-to-zavistic-again"
	case stage >= hsStageDistract:
		return "talking-to-betty-talking-to-zavistic-rarve-again"
	case stage >= hsStageSerum:
		return "returning-back-to-zavistic-talking-to-zavistic-again"
	case stage >= hsStageScroll:
		return "returning-back-to-zavistic"
	case stage >= hsStageBertHours:
		return "talking-to-zavistic-rarve-talking-to-zavistic-afterwards"
	case stage >= hsStageWizards:
		return "talking-to-zavistic-rarve"
	}
	return ""
}

func (h *handInTheSand) bettyVariant(p *game.Player) string {
	stage := h.quest.GetStage(p)
	switch {
	case stage >= hsStageComplete:
		return ""
	case stage >= hsStageActivate:
		return "the-truth-serum-returning-to-betty"
	case stage >= hsStageDistract:
		return "talking-to-betty-talking-to-betty-again"
	case stage >= hsStageSerum:
		serum := h.serumLevel(p)
		switch {
		case serum >= hsSerumFinished:
			return "talking-to-betty-talking-to-betty-again"
		case serum >= hsSerumMade:
			return "talking-to-betty-talking-to-betty-afterwards"
		case serum >= hsSerumLens:
			if p81Has(p, hsLensID, 1) {
				return "talking-to-betty-talking-to-betty-with-the-lens"
			}
			return "talking-to-betty-talking-to-betty-without-the-rose-tinted-lens"
		case serum >= hsSerumBottle:
			return "talking-to-betty-talking-to-betty-without-the-rose-tinted-lens"
		default:
			return "talking-to-betty"
		}
	}
	return ""
}

func (h *handInTheSand) mazionVariant(p *game.Player) string {
	switch h.quest.GetStage(p) {
	case hsStageReturnHead:
		if p81Has(p, hsHeadID, 1) {
			return "checking-the-entrana-sandpit-talking-to-mazion-talking-to-mazion-with-the-head"
		}
		return "checking-the-entrana-sandpit-talking-to-mazion-reclaiming-the-wizard-s-head"
	case hsStageEntrana:
		return "checking-the-entrana-sandpit-talking-to-mazion"
	}
	return ""
}

func (h *handInTheSand) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	var variant string
	switch ctx.NpcID {
	case hsBertID, hsBert2ID:
		variant = h.bertVariant(p)
	case hsCaptainID:
		variant = h.captainVariant(p)
	case hsSandyID, hsSandy2ID:
		variant = h.sandyVariant(p)
	case hsZavisticID:
		if !h.zogreNeedsZavistic(p) {
			variant = h.zavisticVariant(p)
		}
	case hsBettyID:
		variant = h.bettyVariant(p)
	case hsMazionID:
		variant = h.mazionVariant(p)
	}
	if variant == "" {
		return nil
	}
	return p81Variant(hsPage, variant)
}

func (h *handInTheSand) answerBettyPage(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	if p, _ := request["player"].(*game.Player); p != nil {
		if variant := h.bettyVariant(p); variant != "" {
			request["variant"] = variant
		} else {
			request["variant"] = nil
		}
	}
}

func (h *handInTheSand) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	switch event.NpcID {
	case hsBertID, hsBert2ID, hsCaptainID, hsSandyID, hsSandy2ID,
		hsZavisticID, hsBettyID, hsMazionID:
	default:
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	value = strings.NewReplacer("‘", "'", "’", "'").Replace(value)
	has := func(id int) bool { return p81Has(p, id, 1) }
	contains := func(text string) bool { return strings.Contains(value, text) }
	switch {
	case contains("inventory space"):
		return p81Answer(p81FreeSlots(p) < 1)
	case contains("speaking to zavistic rarve via the bell"):
		return p81Answer(false)
	case contains("completed zogre flesh eaters"):
		return p81Answer(false)
	case contains("speaking to zavistic rarve inside the guild"):
		return p81Answer(true)
	case contains("does not have the beer soaked hand"):
		return p81Answer(!has(hsBeerHandID))
	case contains("has the beer soaked hand"):
		return p81Answer(has(hsBeerHandID))
	case contains("lost the sandy hand"):
		return p81Answer(!has(hsBeerHandID))
	case contains("lost the rota"):
		return p81Answer(!has(hsBertsRotaID))
	case contains("does not have sandy's rota"):
		return p81Answer(!has(hsSandysRotaID))
	case contains("already has sandy's rota"):
		return p81Answer(has(hsSandysRotaID))
	case contains("pickpocket attempt fails"):
		return p81Answer(false)
	case contains("pickpocket attempt succeeds"):
		return p81Answer(true)
	case contains("has lost the magical orb"):
		return p81Answer(!has(hsOrbID) && !has(hsOrbActiveID))
	case contains("does not have a vial with them"):
		return p81Answer(!has(hsVialID))
	case contains("has a vial with them"):
		return p81Answer(has(hsVialID))
	case contains("doesn't have an empty vial"):
		return p81Answer(!has(hsVialID))
	case contains("doesn't have the sand"):
		return p81Answer(!has(hsSandID))
	case contains("lost the truth serum"):
		return p81Answer(!has(hsSerumID))
	case contains("truth serum isn't complete"):
		return p81Answer(h.serumLevel(p) < hsSerumFinished)
	case contains("sandy has not been distracted"):
		return p81Answer(h.quest.GetStage(p) < hsStageDrug)
	case contains("sandy has been distracted"):
		return p81Answer(h.quest.GetStage(p) >= hsStageDrug)
	case contains("distracting sandy succeeds"):
		return p81Answer(true)
	case contains("distracting sandy fails"):
		return p81Answer(false)
	case contains("magical orb is not activated"):
		return p81Answer(!has(hsOrbActiveID))
	case contains("magical orb is activated"):
		return p81Answer(has(hsOrbActiveID))
	case contains("all the available questions have not been asked"):
		return p81Answer(!h.allQuestionsAsked(p))
	case contains("not all questions have been asked"):
		return p81Answer(!h.allQuestionsAsked(p))
	case contains("all questions have been asked"):
		return p81Answer(h.allQuestionsAsked(p))
	case contains("orb is lost or isn't in the player's inventory"):
		return p81Answer(!has(hsOrbActiveID))
	case contains("with the orb in hand"):
		return p81Answer(has(hsOrbActiveID))
	case contains("doesn't have the required items"):
		return p81Answer(p.Inventory().GetAmount(hsEarthRuneID) < 5 || !has(hsBucketSandID))
	}
	return nil
}

func (h *handInTheSand) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != hsBertID && event.NPCID != hsBert2ID {
		return
	}
	if event.Hook != hsStartHook {
		return
	}
	if h.quest.GetStage(event.Player) < hsStageInvestigate {
		h.quest.SetStage(event.Player, hsStageInvestigate)
	}
}

func (h *handInTheSand) meetsRequirements(p *game.Player) bool {
	return p.Skills().CurrentLevel(game.SkillThieving) >= 17 &&
		p.Skills().CurrentLevel(game.SkillCrafting) >= 49
}

func (h *handInTheSand) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	held := func(id int) bool { return p81Has(p, id, 1) }
	giveIfMissing := func(id int) {
		if !held(id) {
			p81Give(p, id, 1)
		}
	}
	stage := func() int { return h.quest.GetStage(p) }
	advance := func(to int) {
		if stage() < to {
			h.quest.SetStage(p, to)
		}
	}

	if event.Kind == "message" {
		switch event.StepID {
		case "qRJX_b": // hand given
			if stage() < hsStageInvestigate {
				h.quest.SetStage(p, hsStageInvestigate)
				for _, attr := range hsQuestionAttrs {
					p81SetFlag(p, attr, true)
				}
			}
			if !held(hsSandyHandID) && !held(hsBeerHandID) {
				p81Give(p, hsSandyHandID, 1)
			}
		case "cuuImx": // beer given
			if held(hsBeerID) {
				p81Delete(p, hsBeerID, 1)
			}
		case "xmk0Dj": // hand delivered
			if stage() < hsStageWizards {
				if held(hsSandyHandID) {
					p81Delete(p, hsSandyHandID, 1)
				}
				giveIfMissing(hsBeerHandID)
				h.quest.SetStage(p, hsStageWizards)
			}
		case "6h4uAt": // hand handed over
			if stage() < hsStageBertHours {
				if held(hsBeerHandID) {
					p81Delete(p, hsBeerHandID, 1)
				}
				h.quest.SetStage(p, hsStageBertHours)
			}
		case "som7PD": // pickpocket sand
			if stage() >= hsStageInvestigate {
				giveIfMissing(hsSandID)
			}
		case "BqwMgQ": // desk rota
			giveIfMissing(hsSandysRotaID)
			advance(hsStageConfront)
		case "FaLLxx": // scroll exchange
			if !held(hsScrollID) {
				event.Handled = true
				return
			}
			p81Delete(p, hsScrollID, 1)
			giveIfMissing(hsOrbID)
			advance(hsStageSerum)
		case "sB80ti": // Betty vial
			h.setCounter(p, true)
		case "qbH1_c": // lens on counter
			if held(hsLensID) && h.serumLevel(p) == hsSerumLens {
				p81Delete(p, hsLensID, 1)
				giveIfMissing(hsSerumID)
				h.setSerum(p, hsSerumMade)
				h.setCounter(p, false)
			}
		case "UUCsu7": // serum sand
			if held(hsSandID) {
				p81Delete(p, hsSandID, 1)
			}
			h.setSerum(p, hsSerumFinished)
			advance(hsStageDistract)
		case "zSmspN": // new serum
			giveIfMissing(hsSerumID)
		case "WGVaaL": // pour serum
			if held(hsSerumID) {
				p81Delete(p, hsSerumID, 1)
			}
			advance(hsStageActivate)
		case "s5YSQy": // orb activated
			if held(hsOrbID) {
				p81Delete(p, hsOrbID, 1)
			}
			giveIfMissing(hsOrbActiveID)
			advance(hsStageInterrogate)
		case "OU4xhJ": // orb full
			advance(hsStageReturnOrb)
		case "qH5Grc": // orb handed
			if held(hsOrbActiveID) {
				p81Delete(p, hsOrbActiveID, 1)
			}
			advance(hsStageRunes)
		case "cP49nl", "znrG1s": // Mazion head
			giveIfMissing(hsHeadID)
			advance(hsStageReturnHead)
		case "98WmUL": // show head
			if held(hsHeadID) {
				p81Delete(p, hsHeadID, 1)
			}
		}
		return
	}

	if event.StepID == "Jw8a7L" { // intro requirements marker
		if h.meetsRequirements(p) {
			event.Handled = true
			return
		}
		p.SendMessage("You do not meet all of the requirements to start The Hand in the Sand quest.")
		return
	}

	if event.Action == "receive" {
		switch event.StepID {
		case "VVhA4L": // Bert lost hand
			if stage() >= hsStageWizards {
				giveIfMissing(hsBeerHandID)
			} else {
				giveIfMissing(hsSandyHandID)
			}
			return
		case "ZSl2q4": // captain reclaim
			giveIfMissing(hsBeerHandID)
			return
		case "PCAoQQ": // Bert rota
			giveIfMissing(hsBertsRotaID)
			advance(hsStageVisitSandy)
			return
		case "de44Zn": // scroll
			if held(hsBertsRotaID) {
				p81Delete(p, hsBertsRotaID, 1)
			}
			if held(hsSandysRotaID) {
				p81Delete(p, hsSandysRotaID, 1)
			}
			giveIfMissing(hsScrollID)
			advance(hsStageScroll)
			return
		}
	}

	if event.Action == "teleport" && event.StepID == "AkVFLg" {
		if held(hsVialID) {
			p81Delete(p, hsVialID, 1)
		}
		p81Move(p, game.Location{X: 3014, Y: 3259, Z: 0})
		p.SetAttribute(hsTeleportedAttr, 1)
		tgSetVarbit(p, hsVarbitTele, 1)
		event.Handled = true
		return
	}

	if event.StepID == "Fpv9k6" { // cutscene end
		p81Delete(p, hsEarthRuneID, 5)
		p81Delete(p, hsBucketSandID, 1)
		advance(hsStageEntrana)
		event.Handled = true
		return
	}

	if event.StepID == "q_UjQ0" { // complete
		if !h.quest.IsComplete(p) {
			h.quest.Complete(p, CompleteOptions{})
		}
		event.Handled = true
		event.End = true
	}
}

func (h *handInTheSand) handleCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p := event.Player
	switch event.StepID {
	case "SAfkA5": // lost rota
		if h.quest.GetStage(p) == hsStageVisitSandy &&
			!p81Has(p, hsBertsRotaID, 1) && p81FreeSlots(p) > 0 {
			p81Give(p, hsBertsRotaID, 1)
		}
	case "4j2GjS": // lost orb return
		if h.quest.GetStage(p) == hsStageReturnOrb {
			h.quest.SetStage(p, hsStageRunes)
		}
	case "PnEgz7", "6Km3cy", "mPtYUe": // distraction success
		if h.quest.GetStage(p) == hsStageDistract {
			h.quest.SetStage(p, hsStageDrug)
		}
	}
}

func (h *handInTheSand) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || event.Option == "" {
		return
	}
	p := event.Player
	if event.NPCID == hsZavisticID && event.Option == "I've lost my magical scrying orb!" {
		if p81FreeSlots(p) < 1 {
			return
		}
		orb := hsOrbID
		if h.quest.GetStage(p) >= hsStageInterrogate {
			orb = hsOrbActiveID
		}
		if !p81Has(p, orb, 1) {
			p81Give(p, orb, 1)
		}
		return
	}
	if (event.NPCID == hsSandyID || event.NPCID == hsSandy2ID) &&
		h.quest.GetStage(p) == hsStageInterrogate {
		if index, ok := hsQuestionOptions[event.Option]; ok {
			p81SetFlag(p, hsQuestionAttrs[index], false)
		}
	}
}

func (h *handInTheSand) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID == hsBettyID && event.Text == "I have one here!" {
		if h.quest.GetStage(p) == hsStageSerum && h.serumLevel(p) == hsSerumUnstarted {
			if p81Has(p, hsVialID, 1) {
				p81Delete(p, hsVialID, 1)
			}
			h.setSerum(p, hsSerumBottle)
			if !p81Has(p, hsBottledWaterID, 1) {
				p81Give(p, hsBottledWaterID, 1)
			}
		}
		return
	}
	if (event.NPCID == hsBertID || event.NPCID == hsBert2ID) &&
		strings.HasPrefix(event.Text, "I be hopin' tha search") {
		if h.quest.GetStage(p) != hsStageScroll {
			return
		}
		if p81Has(p, hsScrollID, 1) || p81Has(p, hsOrbID, 1) || p81Has(p, hsOrbActiveID, 1) {
			return
		}
		if p81FreeSlots(p) > 0 {
			p81Give(p, hsScrollID, 1)
		}
	}
}

// ---- world ----

func (h *handInTheSand) searchDesk(p *game.Player) {
	stage := h.quest.GetStage(p)
	if stage != hsStageVisitSandy && stage != hsStageConfront {
		p.SendMessage("You find nothing of interest.")
		return
	}
	h.rt.startTranscript(p, hsSandyID, hsPage,
		"getting-sandy-s-rota-searching-sandy-s-desk", nil)
}

func (h *handInTheSand) pickpocketSandy(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if h.quest.GetStage(p) < hsStageInvestigate {
		p.SendMessage("Nothing interesting happens.")
		return true
	}
	h.rt.startTranscript(p, event.NpcID, hsPage,
		"getting-sandy-s-rota-pickpocketing-sandy", event.NPC)
	return true
}

func (h *handInTheSand) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NpcID == hsCaptainID && event.ItemID == hsBeerID {
		if h.quest.GetStage(p) == hsStageInvestigate && p81Has(p, hsSandyHandID, 1) {
			event.Handled = true
			h.rt.startTranscript(p, hsCaptainID, hsPage,
				"talking-to-guard-captain-talking-again-with-a-beer", event.Target)
		}
		return
	}
	if event.NpcID == hsZavisticID &&
		(event.ItemID == hsBeerHandID || event.ItemID == hsSandyHandID) &&
		h.quest.GetStage(p) == hsStageWizards {
		event.Handled = true
		h.rt.startTranscript(p, hsZavisticID, hsPage, "talking-to-zavistic-rarve", event.Target)
	}
}

func (h *handInTheSand) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	pair := func(a, b int) bool {
		return (event.UsedItemID == a && event.UsedWithItemID == b) ||
			(event.UsedItemID == b && event.UsedWithItemID == a)
	}
	switch {
	case pair(hsBottledWaterID, hsRedberriesID):
		event.Handled = true
		p81Delete(p, hsBottledWaterID, 1)
		p81Delete(p, hsRedberriesID, 1)
		p81Give(p, hsRedberryJuiceID, 1)
		h.setSerum(p, hsSerumJuice)
		p.SendMessage("Now you just need to add the white berries to make the pink dye.")
	case pair(hsRedberryJuiceID, hsWhiteBerriesID):
		event.Handled = true
		p81Delete(p, hsRedberryJuiceID, 1)
		p81Delete(p, hsWhiteBerriesID, 1)
		p81Give(p, hsPinkDyeID, 1)
		h.setSerum(p, hsSerumDye)
	case pair(hsPinkDyeID, hsLanternLensID):
		event.Handled = true
		if h.quest.GetStage(p) < hsStageSerum {
			p.SendMessage("Nothing interesting happens.")
			return
		}
		p81Delete(p, hsPinkDyeID, 1)
		p81Delete(p, hsLanternLensID, 1)
		p81Give(p, hsLensID, 1)
		h.setSerum(p, hsSerumLens)
		p.SendMessage("You have successfully made the rose tinted lens!")
	case pair(hsSandID, hsSerumID):
		event.Handled = true
		p.SendMessage("Perhaps you should let Betty do that, it looks tricky.")
	}
}

func (h *handInTheSand) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	objectID := event.ObjectID
	// Multi-loc parents 10806 (mug) / 10812 (counter)
	// resolve to the child ids upstream reads.
	switch objectID {
	case 10806:
		objectID = hsMugID
	case 10812:
		objectID = hsCounterID
	}
	switch {
	case objectID == hsDeskID:
		event.Handled = true
		h.searchDesk(p)
	case objectID == hsMugID && event.ItemID == hsSerumID:
		event.Handled = true
		h.rt.startTranscript(p, hsSandyID, hsPage,
			"the-truth-serum-attempting-to-pour-the-truth-serum-inside-sandy-s-coffee-mug", nil)
	case objectID == hsCounterID && event.ItemID == hsLensID:
		event.Handled = true
		if h.quest.GetStage(p) != hsStageSerum || h.serumLevel(p) != hsSerumLens ||
			!p81Has(p, hsLensID, 1) || !p81Flag(p, hsCounterAttr) {
			return
		}
		h.rt.startTranscript(p, hsBettyID, hsPage,
			"talking-to-betty-using-the-lens-on-the-counter", nil)
	}
}

func (h *handInTheSand) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.ItemID != hsOrbID {
		return
	}
	if strings.ToLower(event.Option) != "activate" {
		return
	}
	if h.quest.GetStage(event.Player) != hsStageActivate {
		return
	}
	event.Handled = true
	h.rt.startTranscript(event.Player, hsZavisticID, hsPage,
		"the-truth-serum-activating-the-magical-orb", nil)
}

func (h *handInTheSand) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	if event.ObjectID == hsBellID {
		option := p81OptionOf(event)
		if option != "" && option != "ring" {
			return
		}
		if !hsBellStages[h.quest.GetStage(p)] {
			return
		}
		if h.zogreNeedsBell(p) {
			return
		}
		variant := h.zavisticVariant(p)
		if variant == "" {
			return
		}
		event.Handled = true
		h.rt.startTranscript(p, hsZavisticID, hsPage, variant, nil)
		return
	}
	if event.ObjectID != hsDeskID {
		return
	}
	event.Handled = true
	h.searchDesk(p)
}

func registerHandInTheSand(rt *runtime, api *plugins.Api) *handInTheSand {
	h := &handInTheSand{rt: rt, api: api}
	api.PersistAttribute(hsSerumAttr)
	api.PersistAttribute(hsCounterAttr)
	api.PersistAttribute(hsTeleportedAttr, 0)
	for _, attr := range hsQuestionAttrs {
		api.PersistAttribute(attr)
	}
	h.quest = rt.registerQuest(api, QuestDef{
		Key:             "hand_in_the_sand",
		Name:            hsPage,
		VarbitID:        hsVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(hsStageInvestigate),
		CompletionValue: intPtr(hsStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillCrafting, Amount: 9000, Label: "Crafting"},
			{SkillID: game.SkillThieving, Amount: 1000, Label: "Thieving"},
		},
		ScrollItemID: intPtr(hsSandyHandID),
		OtherRewards: []string{
			"Access to the Wizards' Guild Rune Store",
			"A secret reward from Bert",
		},
		BuildJournal: h.journal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillCrafting, 9000)
			p.Skills().AddExperiences(game.SkillThieving, 1000)
		},
	})
	api.OnNpcDialogueVariant(h.selectVariant)
	api.OnCustomEvent("hand-in-the-sand:betty-page", h.answerBettyPage)
	api.OnNpcDialogueCondition(h.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", h.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", h.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", h.handleCondition)
	api.OnCustomEvent("npc-dialogue:choice", h.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", h.handleLine)
	api.OnNpcInteraction("Sandy", map[string]plugins.NpcInteractionHandler{
		"Pickpocket": h.pickpocketSandy,
	})
	api.OnItemOnNpc(h.handleItemOnNpc, nil)
	api.OnItemOnItem(h.handleItemOnItem, nil)
	api.OnItemOnObject(h.handleItemOnObject, nil)
	api.OnObjectInteraction(h.handleObject)
	api.OnItemAction(h.handleItemAction)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			h.syncAuxiliaries(event.Player)
			h.rt.refreshQuestList(event.Player, false)
		}
	})
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if player := bootstrapPlayer(payload); player != nil {
			h.syncAuxiliaries(player)
		}
	})
	return h
}

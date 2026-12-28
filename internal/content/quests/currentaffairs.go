package quests

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Current Affairs (members), ported from
// CurrentAffairs.Quest.js (1,082 lines).
//
// The words come from the "Current Affairs" transcript
// page. NPCs: Arhein (3200), Harry (3213) and Councillor
// Catherine (14952, owner-spawned at her desk 2825,3454
// on login as she is missing from the spawns). The
// current duck itself (release, route, stop, Collect) is
// sea charting's; the quest speaks its lines over the
// Catherby current through charting:duck-released,
// charting:complete and charting:duck-collected.
//
// Stages (varbit 18282 "current_affairs", varp 4956 bits
// 0-6): 5 started, 10 form cr-4p given/filled, 15 form
// handed in and Arhein told about the mayor, 20 mayor
// caught, 25 mayor chained and audit started, 30 form
// 7r4-5h (audit passed), 35 signed form handed in
// (by-law changed), 40 duck given, 45 complete.
// Collecting the duck leaves the stage at 40; Arhein
// selects "after charting the current" from the charted
// flag. The eight form answers ride in varbits
// 18290-18297 and the dialogue flags in 18284-18289; the
// persisted "current-affairs:*" attributes are the
// save/relog source of truth.
//
// Rewards: 1 Quest point, 1,400 Sailing XP, 1,000
// Fishing XP, 25 sawmill coupon (oak plank); the player
// keeps the current duck and the Mayor of Catherby and
// unlocks sea charting currents.
//
// Gaps/seams:
// - Pandemonium is unported, so the start requirement
//   reads through the registry and fails closed (not
//   complete), as upstream with that plugin absent.
// - Form cr-4p is filled through the transcript's chatbox
//   questions and the answers replayed from the persisted
//   attribute; Catherine's audit is run by this plugin
//   with the page's own question texts (the transcript
//   flatten resolves conditions before menus, so it
//   cannot), and the intro/passed/failed branches are
//   replayed through startTranscript with a step select.
//   On a wrong answer only the missed questions are
//   re-asked.
// - Arhein has no post-quest variant on the page: with
//   the duck he keeps the post-quest page, without it the
//   recorded without-duck branch is reused so he can
//   replace the reward.
// - The charcoal is required to use Form cr-4p's
//   "Fill-in" but is not consumed.

const (
	cuaPage = "Current Affairs"

	cuaArheinNPC    = 3200
	cuaHarryNPC     = 3213
	cuaCatherineNPC = 14952
	cuaMayorNPC     = 15050 // chathead for Consult

	cuaCharcoalItem    = 973
	cuaCoinsItem       = 995
	cuaTinyNetItem     = 6674
	cuaFormCr4pItem    = 31327
	cuaForm7r4Item     = 31328
	cuaForm7r4Signed   = 31329
	cuaFishbowlItem    = 31330
	cuaMayorItem       = 31331
	cuaCurrentDuckItem = 31805
	cuaFishFoodItem    = 272
	cuaSawmillCoupon   = 32085

	cuaCabinetObject  = 58193
	cuaAquariumObject = 10091

	cuaVarp            = 4956 // current_affairs_main
	cuaVarbitStage     = 18282
	cuaVarbitFormDlg   = 18284
	cuaVarbitFormGiven = 18285
	cuaVarbitHarryChat = 18286
	cuaVarbitKitBought = 18287
	cuaVarbitAudit     = 18288
	cuaVarbitForm2     = 18289
	cuaVarbitFormQ1    = 18290 // q1..q8, two bits each through 18297
	cuaVarbitFormQ1OK  = 18298

	cuaStageStarted      = 5
	cuaStageFormGiven    = 10
	cuaStageFormHandedIn = 15
	cuaStageMayorCaught  = 20
	cuaStageMayorChained = 25
	cuaStageForm2Given   = 30
	cuaStageSignedHanded = 35
	cuaStageDuckGiven    = 40
	cuaStageComplete     = 45

	cuaStartHook       = "quest:current-affairs:start"
	cuaAuditRetry      = "current-affairs:audit-retry"
	cuaKitPrice        = 50
	cuaSailingLevel    = 22
	cuaFishingLevel    = 10
	cuaQuestionCount   = 8
	cuaMayorsBefore    = 27 // replacements start after 27 mayors
	cuaCatherbyCurrent = "current_duck_catherby_bay"

	cuaFormAnswersAttr  = "current-affairs:form-answers"
	cuaKitBoughtAttr    = "current-affairs:kit-bought"
	cuaMayorChainedAttr = "current-affairs:mayor-chained"
	cuaMayorsAskedAttr  = "current-affairs:mayors-asked"
	cuaChartedAttr      = "current-affairs:currents-charted"
	cuaStageVersionAttr = "current-affairs:stage-v2"
)

var cuaCatherineSpawn = game.Location{X: 2825, Y: 3454, Z: 0}

type cuaFillState struct {
	index   int
	answers []int
}

type cuaAudit struct {
	answers   []int
	asked     []int
	remaining []int
}

type cuaQuestion struct {
	line    string
	title   string
	options []string
}

type cuaAuditData struct {
	intro     []definition.DialogueStep
	questions []cuaQuestion
	passed    []definition.DialogueStep
	failed    []definition.DialogueStep
}

type currentAffairs struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	fillStates map[*game.Player]*cuaFillState
	audits     map[*game.Player]*cuaAudit
	catherine  map[*game.Player]*game.NPC
	auditCache *cuaAuditData
	auditTried bool
}

// ---- state ----

func (c *currentAffairs) formAnswers(p *game.Player) []int {
	raw, _ := p.GetAttribute(cuaFormAnswersAttr).(string)
	if len(raw) != cuaQuestionCount {
		return nil
	}
	answers := make([]int, cuaQuestionCount)
	for i, ch := range raw {
		value, err := strconv.Atoi(string(ch))
		if err != nil {
			return nil
		}
		answers[i] = value
	}
	return answers
}

// sendFormAnswerVarbits mirrors the saved answers into
// the cache's form varbits (18290-18297, two bits each;
// 0 = unanswered).
func (c *currentAffairs) sendFormAnswerVarbits(p *game.Player, answers []int) {
	for i := 0; i < cuaQuestionCount; i++ {
		value := 0
		if answers != nil {
			value = answers[i] + 1
		}
		fmpSendVarbit(p, cuaVarbitFormQ1+i, value)
	}
}

func (c *currentAffairs) mayorChained(p *game.Player) bool {
	return p81Flag(p, cuaMayorChainedAttr)
}

func (c *currentAffairs) mayorsAsked(p *game.Player) int {
	return p81Attr(p, cuaMayorsAskedAttr)
}

func (c *currentAffairs) currentsCharted(p *game.Player) bool {
	return p81Flag(p, cuaChartedAttr)
}

func (c *currentAffairs) meetsRequirements(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillSailing) >= cuaSailingLevel &&
		p.Skills().MaxLevel(game.SkillFishing) >= cuaFishingLevel &&
		k132aQuestComplete(c.rt, p, "pandemonium") &&
		p81FreeSlots(p) >= 2 // the form and the election kit need two slots
}

// otherQuestOwnsArhein: Merlin's Crystal's stage-3 crate
// ride, or One Small Favour's hand-ins.
func (c *currentAffairs) otherQuestOwnsArhein(p *game.Player) bool {
	if mc := c.rt.questByKey("merlins_crystal"); mc != nil &&
		mc.IsStarted(p) && !mc.IsComplete(p) {
		if stage := mc.GetStage(p); stage >= 3 && stage < 4 {
			return true
		}
	}
	osf := c.rt.questByKey("one_small_favour")
	if osf == nil || !osf.IsStarted(p) || osf.IsComplete(p) {
		return false
	}
	switch osf.GetStage(p) {
	case 12, 13, 28, 29:
		return true
	}
	return false
}

// ---- variant selection ----

func (c *currentAffairs) arheinVariant(p *game.Player) string {
	if c.otherQuestOwnsArhein(p) {
		return ""
	}
	stage := c.quest.GetStage(p)
	switch {
	case c.quest.IsComplete(p):
		if p81Has(p, cuaCurrentDuckItem, 1) {
			return "starting-off-talking-to-arhein-again"
		}
		return "going-with-the-flow-talking-to-arhein-without-the-duck"
	case stage == 0:
		return "starting-off-talking-to-arhein"
	case stage < cuaStageFormHandedIn:
		return "starting-off-talking-to-arhein-again"
	case stage == cuaStageFormHandedIn:
		return "long-live-the-mayor-talking-to-arhein"
	case stage < cuaStageMayorChained:
		if p81Has(p, cuaMayorItem, 1) {
			return "long-live-the-mayor-talking-to-arhein-with-the-mayor"
		}
		return "long-live-the-mayor-talking-to-arhein-again"
	case stage <= cuaStageForm2Given:
		if p81Has(p, cuaMayorItem, 1) {
			return "long-live-the-mayor-talking-to-arhein-with-the-mayor-again"
		}
		return "long-live-the-mayor-talking-to-arhein-again"
	case stage == cuaStageSignedHanded:
		return "going-with-the-flow-talking-to-arhein"
	case stage == cuaStageDuckGiven:
		switch {
		case c.currentsCharted(p):
			return "going-with-the-flow-talking-to-arhein-after-charting-the-current"
		case p81Has(p, cuaCurrentDuckItem, 1):
			return "going-with-the-flow-talking-to-arhein-again"
		default:
			return "going-with-the-flow-talking-to-arhein-without-the-duck"
		}
	}
	return "going-with-the-flow-talking-to-arhein-after-charting-the-current"
}

func (c *currentAffairs) harryVariant(p *game.Player) string {
	stage := c.quest.GetStage(p)
	if c.quest.IsComplete(p) || stage < cuaStageMayorCaught {
		return "" // Harry's own page
	}
	switch {
	case p81Has(p, cuaMayorItem, 1):
		return "long-live-the-mayor-catching-the-mayor-talking-to-harry-after-catching-the-mayor"
	case p81Has(p, cuaFishbowlItem, 1):
		return "long-live-the-mayor-talking-to-harry-after-buying-the-mayoral-election-kit"
	case p81Flag(p, cuaKitBoughtAttr):
		return "long-live-the-mayor-talking-to-harry-after-buying-the-mayoral-election-kit-talking-to-harry-after-buying-and-losing-the-kit"
	}
	return "long-live-the-mayor-talking-to-harry"
}

func (c *currentAffairs) catherineVariant(p *game.Player) string {
	stage := c.quest.GetStage(p)
	switch {
	case stage == 0:
		return "" // standard Councillor Catherine dialogue
	case stage == cuaStageStarted:
		return "red-tape-talking-to-councillor-catherine"
	case stage <= cuaStageFormGiven:
		if p81Has(p, cuaFormCr4pItem, 1) {
			return "red-tape-talking-to-councillor-catherine-again"
		}
		return "red-tape-talking-to-councillor-catherine"
	case stage == cuaStageFormHandedIn:
		return "red-tape-talking-to-councillor-catherine-after-handing-in-form-cr-4p"
	case stage < cuaStageForm2Given:
		if !p81Has(p, cuaMayorItem, 1) {
			return "long-live-the-mayor-talking-to-councillor-catherine-without-the-mayor"
		}
		return "long-live-the-mayor-talking-to-councillor-catherine-with-the-mayor"
	case stage == cuaStageForm2Given:
		switch {
		case p81Has(p, cuaForm7r4Signed, 1):
			return "long-live-the-mayor-handing-in-the-signed-form-to-councillor-catherine"
		case p81Has(p, cuaForm7r4Item, 1):
			return "long-live-the-mayor-talking-to-councillor-catherine-after-giving-all-correct-answers"
		default:
			return "long-live-the-mayor-reclaiming-the-form-after-losing-it"
		}
	}
	return "long-live-the-mayor-talking-to-councillor-catherine-after-handing-in-the-signed-form"
}

func (c *currentAffairs) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	var variant string
	switch ctx.NpcID {
	case cuaArheinNPC:
		variant = c.arheinVariant(ctx.Player)
	case cuaHarryNPC:
		variant = c.harryVariant(ctx.Player)
	case cuaCatherineNPC:
		variant = c.catherineVariant(ctx.Player)
	default:
		return nil
	}
	if variant == "" {
		return nil
	}
	return p81Variant(cuaPage, variant)
}

// ---- condition answers ----

func (c *currentAffairs) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event.NpcID != cuaArheinNPC && event.NpcID != cuaHarryNPC &&
		event.NpcID != cuaCatherineNPC {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "mNhEI-":
		return p81Answer(!c.meetsRequirements(p))
	case "fnk3vl":
		return p81Answer(c.formAnswers(p) == nil)
	case "w0Q-_a":
		return p81Answer(c.formAnswers(p) != nil)
	case "6wAio2":
		return p81Answer(p81FreeSlots(p) < 2)
	case "5XSREm":
		return p81Answer(p81FreeSlots(p) >= 2)
	case "tovbj-":
		return p81Answer(!p81Has(p, cuaCoinsItem, cuaKitPrice))
	case "k7BCZl":
		return p81Answer(p81FreeSlots(p) < 2)
	case "_P702u":
		return p81Answer(p81FreeSlots(p) >= 1)
	case "pxUbOn", "Em-SDp", "eLtkRx", "gZtDl3":
		return p81Answer(p81FreeSlots(p) < 1)
	case "4xe6Ud":
		return p81Answer(!c.mayorChained(p))
	case "sDvqog":
		return p81Answer(c.mayorChained(p))
	case "8L9msJ":
		// The audit verdict is decided by this plugin
		// after the questions; if the transcript reaches
		// these, take the "incorrect" path rather than
		// pass.
		return p81Answer(false)
	case "LacIZH":
		return p81Answer(true)
	case "S7lLc6":
		return p81Answer(!p81Has(p, cuaMayorItem, 1))
	}
	return nil
}

// ---- the quiz: form cr-4p and Catherine's audit ----

func (c *currentAffairs) formQuestions() []cuaQuestion {
	record := c.rt.transcriptRecord(cuaPage)
	if record == nil {
		return nil
	}
	var questions []cuaQuestion
	for _, step := range record.Variants["red-tape-filling-out-form-cr-4p"] {
		if step.Type != "choice" || len(step.Options) == 0 {
			continue
		}
		question := cuaQuestion{title: step.Prompt}
		if question.title == "" {
			question.title = "Select an Option"
		}
		for _, option := range step.Options {
			question.options = append(question.options, option.Text)
		}
		questions = append(questions, question)
	}
	return questions
}

const cuaAuditVariant = "long-live-the-mayor-talking-to-councillor-catherine-with-the-mayor"

func (c *currentAffairs) auditData() *cuaAuditData {
	if c.auditTried {
		return c.auditCache
	}
	c.auditTried = true
	record := c.rt.transcriptRecord(cuaPage)
	if record == nil {
		return nil
	}
	variant := record.Variants[cuaAuditVariant]
	chainedAt := -1
	var chained *definition.DialogueStep
	for i := range variant {
		if variant[i].Type == "condition" && variant[i].ID == "sDvqog" {
			chainedAt, chained = i, &variant[i]
			break
		}
	}
	if chained == nil {
		return nil
	}
	steps := chained.Steps
	firstChoice := -1
	for i := range steps {
		if steps[i].Type == "choice" && len(steps[i].Options) > 0 {
			firstChoice = i
			break
		}
	}
	if firstChoice < 0 {
		return nil
	}
	data := &cuaAuditData{}
	// The line before the first menu is the first
	// question; askQuestion plays it.
	data.intro = append(data.intro, variant[:chainedAt]...)
	if firstChoice >= 1 {
		data.intro = append(data.intro, steps[:firstChoice-1]...)
	}
	for i := firstChoice; i < len(steps); i++ {
		step := steps[i]
		if step.Type != "choice" || len(step.Options) == 0 {
			continue
		}
		question := cuaQuestion{title: step.Prompt}
		if question.title == "" {
			question.title = "Select an Option"
		}
		if i > 0 && steps[i-1].Type == "line" {
			question.line = steps[i-1].Text
		}
		for _, option := range step.Options {
			question.options = append(question.options, option.Text)
		}
		data.questions = append(data.questions, question)
	}
	for i := range steps {
		if steps[i].Type != "condition" {
			continue
		}
		switch steps[i].ID {
		case "8L9msJ":
			data.passed = steps[i].Steps
		case "LacIZH":
			data.failed = steps[i].Steps
		}
	}
	c.auditCache = data
	return data
}

// playAuditSteps replays raw transcript steps (the audit
// intro/outcome) through the dialogue runtime.
func (c *currentAffairs) playAuditSteps(p *game.Player, steps []definition.DialogueStep) {
	c.rt.startTranscriptSelect(p, cuaCatherineNPC, cuaPage, cuaAuditVariant, nil,
		func([]definition.DialogueStep) []definition.DialogueStep { return steps })
}

func (c *currentAffairs) askQuestion(p *game.Player, question cuaQuestion,
	onAnswer func(index int)) {
	pairs := make([]any, 0, len(question.options)*2)
	for i, text := range question.options {
		index := i
		pairs = append(pairs, text, plugins.PromptCallback(
			func(_ *game.Player, _ int, _ string) { onAnswer(index) }))
	}
	open := func() {
		c.api.SendMultiChatboxPrompt(p, question.title, pairs...)
	}
	if question.line == "" {
		open()
		return
	}
	p85Play(p, []p85Step{
		p85NPC(cuaCatherineNPC, question.line),
		p85Act(func(*game.Player) { open() }),
	})
}

func (c *currentAffairs) askNextQuestion(p *game.Player) {
	audit := c.audits[p]
	if audit == nil {
		return
	}
	if len(audit.remaining) == 0 {
		c.finishAudit(p)
		return
	}
	questionIndex := audit.remaining[0]
	data := c.auditData()
	if data == nil || questionIndex >= len(data.questions) {
		audit.remaining = audit.remaining[1:]
		c.askNextQuestion(p)
		return
	}
	c.askQuestion(p, data.questions[questionIndex], func(optionIndex int) {
		audit.answers[questionIndex] = optionIndex
		audit.asked = append(audit.asked, questionIndex)
		audit.remaining = audit.remaining[1:]
		c.askNextQuestion(p)
	})
}

func (c *currentAffairs) startAudit(p *game.Player) {
	data := c.auditData()
	if data == nil {
		return
	}
	delete(c.fillStates, p)
	fmpSendVarbit(p, cuaVarbitAudit, 1)
	remaining := make([]int, len(data.questions))
	for i := range remaining {
		remaining[i] = i
	}
	c.audits[p] = &cuaAudit{
		answers:   make([]int, len(data.questions)),
		remaining: remaining,
	}
	steps := append(append([]definition.DialogueStep{}, data.intro...),
		definition.DialogueStep{
			Type: "action", Action: "current-affairs:audit-begin",
			ID: "current-affairs:audit-begin",
		})
	c.playAuditSteps(p, steps)
}

func (c *currentAffairs) finishAudit(p *game.Player) {
	audit := c.audits[p]
	if audit == nil {
		return
	}
	delete(c.audits, p)
	expected := c.formAnswers(p)
	askedSeen := map[int]bool{}
	var asked []int
	for _, index := range audit.asked {
		if !askedSeen[index] {
			askedSeen[index] = true
			asked = append(asked, index)
		}
	}
	// A stage-jumped player (no stored answers) is passed
	// rather than looped.
	var wrong []int
	if expected != nil {
		for _, index := range asked {
			if index < len(expected) && audit.answers[index] != expected[index] {
				wrong = append(wrong, index)
			}
		}
	}
	wrongSet := map[int]bool{}
	for _, index := range wrong {
		wrongSet[index] = true
	}
	for _, index := range asked {
		value := 1
		if wrongSet[index] {
			value = 0
		}
		fmpSendVarbit(p, cuaVarbitFormQ1OK+index, value)
	}
	if len(wrong) == 0 {
		if c.quest.GetStage(p) < cuaStageForm2Given {
			c.quest.SetStage(p, cuaStageForm2Given)
		}
		// The completed form's answers and correctness
		// bits stay in place after the audit.
		for i := 0; i < cuaQuestionCount; i++ {
			fmpSendVarbit(p, cuaVarbitFormQ1OK+i, 1)
		}
		c.sendFormAnswerVarbits(p, expected)
		c.playAuditSteps(p, c.auditData().passed)
		return
	}
	c.audits[p] = &cuaAudit{
		answers:   make([]int, cuaQuestionCount),
		remaining: wrong,
	}
	steps := append(append([]definition.DialogueStep{}, c.auditData().failed...),
		definition.DialogueStep{Type: "action", Action: cuaAuditRetry, ID: cuaAuditRetry})
	c.playAuditSteps(p, steps)
}

// ---- dialogue side effects ----

func (c *currentAffairs) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != cuaArheinNPC || event.Hook != cuaStartHook {
		return
	}
	if c.quest.GetStage(event.Player) == 0 {
		c.quest.SetStage(event.Player, cuaStageStarted)
	}
}

func (c *currentAffairs) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	state := c.fillStates[event.Player]
	if state == nil || event.NPCID != cuaCatherineNPC {
		return
	}
	questions := c.formQuestions()
	if state.index >= len(questions) {
		return
	}
	for i, text := range questions[state.index].options {
		if text == event.Option {
			for len(state.answers) <= state.index {
				state.answers = append(state.answers, -1)
			}
			state.answers[state.index] = i
			state.index++
			return
		}
	}
}

// handleDialogueLine fills the "[X]" in Arhein's mayor
// line and moves the stage at his explanation's end.
func (c *currentAffairs) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != cuaArheinNPC {
		return
	}
	p := event.Player
	if event.Text == "I'll help you replace the fish." &&
		c.quest.GetStage(p) == cuaStageFormHandedIn {
		c.quest.SetStage(p, cuaStageMayorCaught)
	}
	if strings.Contains(event.Text, "[X]") {
		event.Text = strings.Replace(event.Text, "[X]",
			strconv.Itoa(cuaMayorsBefore+c.mayorsAsked(p)), 1)
	}
}

func (c *currentAffairs) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.Action == cuaAuditRetry {
		if event.NPCID != cuaCatherineNPC || c.audits[p] == nil {
			return
		}
		event.Handled = true
		// Starting the retry synchronously would be wiped
		// by the runtime's own close chain; close now and
		// reopen next tick.
		event.End = true
		c.rt.p81Later(p, 1, func() { c.askNextQuestion(p) })
		return
	}
	if event.Action == "current-affairs:audit-begin" {
		if event.NPCID != cuaCatherineNPC || c.audits[p] == nil {
			return
		}
		event.Handled = true
		event.End = true
		c.rt.p81Later(p, 1, func() { c.askNextQuestion(p) })
		return
	}
	if event.NPCID != cuaArheinNPC && event.NPCID != cuaHarryNPC &&
		event.NPCID != cuaCatherineNPC {
		return
	}
	switch event.StepID {
	case "Xu9bQv": // form cr-4p given
		if p81Has(p, cuaFormCr4pItem, 1) {
			return
		}
		p81Give(p, cuaFormCr4pItem, 1)
		p.SetAttribute(cuaFormAnswersAttr, "")
		c.sendFormAnswerVarbits(p, nil)
		fmpSendVarbit(p, cuaVarbitFormGiven, 1)
		if c.quest.GetStage(p) <= cuaStageFormGiven {
			c.quest.SetStage(p, cuaStageFormGiven)
		}
	case "0c6vLl": // form finished: save the answers
		state := c.fillStates[p]
		delete(c.fillStates, p)
		if state == nil || !p81Has(p, cuaFormCr4pItem, 1) {
			return
		}
		if c.quest.GetStage(p) >= cuaStageFormHandedIn {
			return
		}
		complete := 0
		for _, value := range state.answers {
			if value >= 0 {
				complete++
			}
		}
		if complete < cuaQuestionCount {
			return
		}
		var saved strings.Builder
		for _, value := range state.answers {
			saved.WriteString(strconv.Itoa(value))
		}
		p.SetAttribute(cuaFormAnswersAttr, saved.String())
		c.sendFormAnswerVarbits(p, state.answers)
		// Filling is a sub-step of stage 10; the stage
		// does not move here.
	case "-1ABR0": // Catherine takes the completed form
		if !p81Has(p, cuaFormCr4pItem, 1) {
			return
		}
		p81Delete(p, cuaFormCr4pItem, 1)
		if c.quest.GetStage(p) < cuaStageFormHandedIn {
			c.quest.SetStage(p, cuaStageFormHandedIn)
		}
	case "z2S7Yd": // buy the mayoral election kit
		if p81Flag(p, cuaKitBoughtAttr) || p81Has(p, cuaFishbowlItem, 1) ||
			!p81Has(p, cuaCoinsItem, cuaKitPrice) {
			return
		}
		p81Delete(p, cuaCoinsItem, cuaKitPrice)
		p81Give(p, cuaFishbowlItem, 1)
		p81Give(p, cuaTinyNetItem, 1)
		p.SetAttribute(cuaKitBoughtAttr, true)
		fmpSendVarbit(p, cuaVarbitKitBought, 1)
	case "YXGrto": // lost kit replaced
		if !p81Has(p, cuaFishbowlItem, 1) {
			p81Give(p, cuaFishbowlItem, 1)
		}
		if !p81Has(p, cuaTinyNetItem, 1) {
			p81Give(p, cuaTinyNetItem, 1)
		}
	case "N4WcCZ": // Arhein chains the mayor
		p.SetAttribute(cuaMayorChainedAttr, true)
		if c.quest.GetStage(p) < cuaStageMayorChained {
			c.quest.SetStage(p, cuaStageMayorChained)
		}
	case "gAbCv_", "xPCZtP": // form 7r4-5h given/reclaimed
		if p81FreeSlots(p) >= 1 && !p81Has(p, cuaForm7r4Item, 1) &&
			!p81Has(p, cuaForm7r4Signed, 1) {
			p81Give(p, cuaForm7r4Item, 1)
		}
		if event.StepID == "gAbCv_" {
			fmpSendVarbit(p, cuaVarbitForm2, 1)
			if c.quest.GetStage(p) < cuaStageForm2Given {
				c.quest.SetStage(p, cuaStageForm2Given)
			}
		}
	case "Z8S0Nw": // signed form taken and stamped
		if !p81Has(p, cuaForm7r4Signed, 1) {
			return
		}
		p81Delete(p, cuaForm7r4Signed, 1)
		if c.quest.GetStage(p) < cuaStageSignedHanded {
			c.quest.SetStage(p, cuaStageSignedHanded)
		}
	case "P6m_pN", "VTzqPC": // Arhein hands over the duck
		if !p81Has(p, cuaCurrentDuckItem, 1) {
			p81Give(p, cuaCurrentDuckItem, 1)
		}
		if c.quest.GetStage(p) < cuaStageDuckGiven {
			c.quest.SetStage(p, cuaStageDuckGiven)
		}
	case "gfnjCi": // Arhein gives a new mayor
		if p81Has(p, cuaMayorItem, 1) {
			return
		}
		p81Give(p, cuaMayorItem, 1)
		p.SetAttribute(cuaMayorsAskedAttr, c.mayorsAsked(p)+1)
	case "Qgq1vn": // completion action
		event.Handled = true
		event.End = true
		if !c.quest.IsComplete(p) && c.quest.GetStage(p) >= cuaStageDuckGiven &&
			c.currentsCharted(p) {
			c.quest.Complete(p, CompleteOptions{})
		}
	}
}

// ---- item interactions ----

func (c *currentAffairs) fillForm(p *game.Player) {
	stage := c.quest.GetStage(p)
	if stage < cuaStageFormGiven || c.quest.IsComplete(p) {
		return
	}
	if c.formAnswers(p) != nil {
		return
	}
	if !p81Has(p, cuaCharcoalItem, 1) {
		p.SendMessage("You need some charcoal to fill in the form.")
		return
	}
	c.fillStates[p] = &cuaFillState{}
	c.rt.startTranscript(p, cuaCatherineNPC, cuaPage,
		"red-tape-filling-out-form-cr-4p", nil)
}

// handleItemDropPolicy: destroying the mayor or the
// fishbowl routes through the drop policy; the shared
// DestroyItem confirmation re-runs it on Yes.
func (c *currentAffairs) handleItemDropPolicy(event *plugins.ItemDropEvent) {
	p := event.Player
	if event.ItemID != cuaMayorItem && event.ItemID != cuaFishbowlItem {
		return
	}
	event.Handled = true
	event.DropToGround = false
	p.Inventory().DeleteAtSlot(event.Slot, event.Item.Amount(), true)
	if event.ItemID == cuaMayorItem {
		c.rt.startTranscript(p, cuaArheinNPC, cuaPage,
			"long-live-the-mayor-catching-the-mayor-dropping-the-mayor-of-catherby", nil)
	} else {
		c.rt.startTranscript(p, cuaHarryNPC, cuaPage,
			"long-live-the-mayor-talking-to-harry-after-buying-the-mayoral-election-kit-dropping-the-mayoral-fishbowl", nil)
	}
}

func (c *currentAffairs) handleItemAction(event *plugins.PluginItemActionEvent) {
	p := event.Player
	option := strings.ToLower(event.Option)
	switch {
	case event.ItemID == cuaFormCr4pItem && option == "fill-in":
		event.Handled = true
		c.fillForm(p)
	case event.ItemID == cuaMayorItem && option == "consult":
		event.Handled = true
		c.rt.startTranscript(p, cuaMayorNPC, "Mayor of Catherby",
			"consulting-the-mayor", nil)
	case event.ItemID == cuaMayorItem && option == "feed":
		event.Handled = true
		if !p81Has(p, cuaFishFoodItem, 1) {
			return
		}
		p81Delete(p, cuaFishFoodItem, 1)
		c.rt.startTranscript(p, cuaMayorNPC, "Mayor of Catherby",
			"using-fish-food-on-the-mayor", nil)
	}
}

// handleSignForm: mayor on form 7r4-5h signs it; fish
// food on the mayor feeds him.
func (c *currentAffairs) handleSignForm(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	var other int
	switch {
	case event.UsedItemID == cuaMayorItem:
		other = event.UsedWithItemID
	case event.UsedWithItemID == cuaMayorItem:
		other = event.UsedItemID
	default:
		return
	}
	if !p81Has(p, cuaMayorItem, 1) {
		return
	}
	switch other {
	case cuaForm7r4Item:
		if !p81Has(p, cuaForm7r4Item, 1) {
			return
		}
		event.Handled = true
		p81Delete(p, cuaForm7r4Item, 1)
		p81Give(p, cuaForm7r4Signed, 1)
		p.SendMessage("The mayor eagerly signs the form for you. You should return it to Councillor Catherine.")
	case cuaFishFoodItem:
		if !p81Has(p, cuaFishFoodItem, 1) {
			return
		}
		event.Handled = true
		p81Delete(p, cuaFishFoodItem, 1)
		c.rt.startTranscript(p, cuaMayorNPC, "Mayor of Catherby",
			"using-fish-food-on-the-mayor", nil)
	}
}

// ---- object interactions ----

func (c *currentAffairs) searchCabinet(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	event.Handled = true
	if c.quest.GetStage(p) < cuaStageFormGiven || c.quest.IsComplete(p) {
		return
	}
	if p81Has(p, cuaCharcoalItem, 1) {
		return
	}
	p81Give(p, cuaCharcoalItem, 1)
	c.rt.startTranscript(p, cuaCatherineNPC, cuaPage,
		"red-tape-searching-the-cabinet", nil)
}

func (c *currentAffairs) catchMayor(p *game.Player) bool {
	stage := c.quest.GetStage(p)
	if stage < cuaStageFormHandedIn || c.quest.IsComplete(p) {
		return false
	}
	if !p81Has(p, cuaTinyNetItem, 1) || !p81Has(p, cuaFishbowlItem, 1) ||
		p81Has(p, cuaMayorItem, 1) {
		return false
	}
	p81Delete(p, cuaFishbowlItem, 1)
	p81Give(p, cuaMayorItem, 1)
	if stage < cuaStageMayorCaught {
		c.quest.SetStage(p, cuaStageMayorCaught)
	}
	c.rt.startTranscript(p, cuaHarryNPC, cuaPage,
		"long-live-the-mayor-catching-the-mayor", nil)
	return true
}

func (c *currentAffairs) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	switch {
	case event.ObjectID == cuaCabinetObject:
		c.searchCabinet(event)
	case event.ObjectID == cuaAquariumObject && event.ClickType == 1:
		if c.catchMayor(event.Player) {
			event.Handled = true
		}
	}
}

// routeAquariumClick routes a Fish-in click from beside a
// tank to the player's own tile so the handler runs (the
// walk-to-object reach check sometimes failed there).
func (c *currentAffairs) routeAquariumClick(event *plugins.ObjectRouteEvent) {
	if event.ObjectID != cuaAquariumObject || event.ClickType != 1 ||
		event.Object == nil || event.Player == nil {
		return
	}
	playerLoc := event.Player.Location()
	objectLoc := event.Object.Location()
	distance := max(absInt(playerLoc.X-objectLoc.X), absInt(playerLoc.Y-objectLoc.Y))
	if distance > 2 {
		return
	}
	destination := playerLoc
	event.Destination = &destination
}

func (c *currentAffairs) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event.ItemID != cuaTinyNetItem || event.ObjectID != cuaAquariumObject {
		return
	}
	if c.catchMayor(event.Player) {
		event.Handled = true
	}
}

// ---- the current duck (sea charting seams) ----

func (c *currentAffairs) inDuckStep(p *game.Player) bool {
	return !c.quest.IsComplete(p) && c.quest.GetStage(p) >= cuaStageDuckGiven
}

func (c *currentAffairs) duckReleased(payload any) {
	p, spot, _ := fmpPayloadFields(payload)
	if p == nil || spot != cuaCatherbyCurrent || !c.inDuckStep(p) {
		return
	}
	c.rt.startTranscript(p, cuaArheinNPC, cuaPage,
		"going-with-the-flow-deploying-the-current-duck", nil)
}

func (c *currentAffairs) currentCharted(payload any) {
	p, spot, _ := fmpPayloadFields(payload)
	if p == nil || spot != cuaCatherbyCurrent {
		return
	}
	p.SetAttribute(cuaChartedAttr, true)
}

// duckCollected: the duck back aboard during the quest
// plays the quest's retrieval lines instead of the plain
// box.
func (c *currentAffairs) duckCollected(payload any) {
	p, spot, setHandled := fmpPayloadFields(payload)
	if p == nil || spot != cuaCatherbyCurrent || !c.inDuckStep(p) {
		return
	}
	if setHandled != nil {
		setHandled()
	}
	c.rt.startTranscript(p, cuaArheinNPC, cuaPage,
		"going-with-the-flow-retrieving-the-current-duck", nil)
}

// catherineTalkTo takes Talk-to over once the mayor is
// chained, for the audit.
func (c *currentAffairs) catherineTalkTo(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != cuaCatherineNPC || c.quest.IsComplete(p) {
		return false
	}
	if c.quest.GetStage(p) != cuaStageMayorChained ||
		!c.mayorChained(p) || !p81Has(p, cuaMayorItem, 1) {
		return false
	}
	if c.auditData() == nil {
		return false
	}
	c.startAudit(p)
	return true
}

// ---- spawns / session lifecycle ----

func (c *currentAffairs) ensureCatherine(p *game.Player) {
	if existing := c.catherine[p]; existing != nil && existing.IsRegistered() {
		return
	}
	if npc := p81SpawnOwner(c.api, cuaCatherineNPC, cuaCatherineSpawn, p); npc != nil {
		c.catherine[p] = npc
	}
}

// migrateStage moves the old 1-11 ladder to the captured
// 5-45 ladder, once.
func (c *currentAffairs) migrateStage(p *game.Player) {
	if p81Flag(p, cuaStageVersionAttr) {
		return
	}
	p.SetAttribute(cuaStageVersionAttr, true)
	legacy := c.quest.GetStage(p)
	if legacy == 0 {
		return
	}
	mapped, ok := map[int]int{
		1: 5, 2: 10, 3: 10, 4: 15, 5: 20, 6: 25,
		7: 30, 8: 35, 9: 40, 10: 40, 11: 45,
	}[legacy]
	if !ok {
		return // already a captured stage
	}
	if legacy >= 10 {
		p.SetAttribute(cuaChartedAttr, true)
	}
	// SetStage only: no second reward on legacy
	// completion.
	c.quest.SetStage(p, mapped)
}

func (c *currentAffairs) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	c.migrateStage(p)
	c.rt.refreshQuestList(p, false)
	c.sendFormAnswerVarbits(p, c.formAnswers(p))
	stage := c.quest.GetStage(p)
	flag := func(condition bool) int {
		if condition {
			return 1
		}
		return 0
	}
	fmpSendVarbit(p, cuaVarbitFormDlg, flag(stage >= cuaStageFormGiven))
	fmpSendVarbit(p, cuaVarbitFormGiven, flag(stage >= cuaStageFormGiven))
	fmpSendVarbit(p, cuaVarbitHarryChat, flag(stage >= cuaStageSignedHanded))
	fmpSendVarbit(p, cuaVarbitKitBought, flag(p81Flag(p, cuaKitBoughtAttr)))
	fmpSendVarbit(p, cuaVarbitAudit, flag(stage >= cuaStageMayorChained))
	fmpSendVarbit(p, cuaVarbitForm2, flag(stage >= cuaStageForm2Given))
	for i := 0; i < cuaQuestionCount; i++ {
		fmpSendVarbit(p, cuaVarbitFormQ1OK+i, flag(stage >= cuaStageForm2Given))
	}
	// Charted before sea charting kept the charts: the
	// task counts as charted there too.
	if c.currentsCharted(p) {
		c.rt.emitEvent("charting:mark",
			map[string]any{"player": p, "spot": cuaCatherbyCurrent})
	}
	c.ensureCatherine(p)
}

func (c *currentAffairs) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if npc := c.catherine[p]; npc != nil {
		c.api.RemoveNpc(npc)
	}
	delete(c.catherine, p)
	delete(c.fillStates, p)
	delete(c.audits, p)
}

// ---- journal + rewards ----

func (c *currentAffairs) buildJournal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	switch {
	case stage >= cuaStageComplete:
		return []string{
			"<str>Arhein explained that the Mayor of Catherby is, and</str>",
			"<str>always has been, a fish.</str>",
			"<str>I replaced the mayor before Councillor Catherine noticed</str>",
			"<str>and she finally changed the non-human workers by-law.</str>",
			"<str>I charted the Catherby currents with the duck and kept</str>",
			"<str>both the duck and the mayor.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= cuaStageDuckGiven && c.currentsCharted(p):
		return []string{
			"<str>Arhein asked me to test whether his duck can track</str>",
			"<str>the Catherby currents.</str>",
			"",
			"I should return to <col=800000>Arhein</col> and tell him I've charted the currents.",
		}
	case stage >= cuaStageDuckGiven:
		return []string{
			"<str>Arhein gave me his duck and asked me to test it.</str>",
			"",
			"I should release the <col=800000>current duck</col> by the island east of",
			"<col=800000>Catherby</col> and collect it once it stops south-west of Entrana.",
		}
	case stage >= cuaStageSignedHanded:
		return []string{
			"<str>The by-law has been changed!</str>",
			"",
			"I should tell <col=800000>Arhein</col> the good news.",
		}
	case stage >= cuaStageForm2Given:
		return []string{
			"<str>Councillor Catherine reviewed my form.</str>",
			"",
			"I should get <col=800000>form 7r4-5h</col> signed by the <col=800000>mayor</col>",
			"and return it to Councillor Catherine.",
		}
	case stage >= cuaStageMayorChained:
		return []string{
			"<str>Arhein put a mayoral chain on the new mayor.</str>",
			"",
			"I should show the <col=800000>mayor</col> to <col=800000>Councillor Catherine</col>.",
		}
	case stage >= cuaStageMayorCaught:
		return []string{
			"<str>I caught a fish to be the new Mayor of Catherby.</str>",
			"",
			"I should show it to <col=800000>Arhein</col>.",
		}
	case stage >= cuaStageFormHandedIn:
		return []string{
			"<str>I gave Councillor Catherine my completed form.</str>",
			"<str>Only the Mayor of Catherby can approve a by-law change.</str>",
			"",
			"I should speak to <col=800000>Arhein</col> about finding the mayor.",
		}
	case stage >= cuaStageFormGiven:
		if c.formAnswers(p) != nil {
			return []string{
				"<str>I filled in form cr-4p.</str>",
				"",
				"I should return the completed <col=800000>form</col> to Councillor Catherine.",
			}
		}
		return []string{
			"<str>Councillor Catherine gave me form cr-4p to register as a sailor.</str>",
			"",
			"I should fill it in with <col=800000>charcoal</col> from the cabinet",
			"and return it to her.",
		}
	case stage >= cuaStageStarted:
		return []string{
			"<str>Arhein wants to test whether a duck can track sea currents, but</str>",
			"<str>the Catherby Council by-law forbids non-human workers.</str>",
			"",
			"I should talk to <col=800000>Councillor Catherine</col> at the council",
			"office north-east of the docks.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Arhein</col> on the",
		"<col=800000>Catherby</col> docks.",
		"",
		"I need level 22 Sailing, level 10 Fishing and to have completed",
		"<col=800000>Pandemonium</col>.",
	}
}

func (c *currentAffairs) grantReward(p *game.Player, quest *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillSailing, 1400)
	p.Skills().AddExperiences(game.SkillFishing, 1000)
	// The runtime adds the first coupon; the other 24 go
	// through forceAdd overflow.
	giveReward(p, cuaSawmillCoupon, 24)
}

func registerCurrentAffairs(rt *runtime, api *plugins.Api) *currentAffairs {
	c := &currentAffairs{
		rt: rt, api: api,
		fillStates: map[*game.Player]*cuaFillState{},
		audits:     map[*game.Player]*cuaAudit{},
		catherine:  map[*game.Player]*game.NPC{},
	}
	api.PersistAttribute(cuaFormAnswersAttr)
	api.PersistAttribute(cuaKitBoughtAttr)
	api.PersistAttribute(cuaMayorChainedAttr)
	api.PersistAttribute(cuaMayorsAskedAttr)
	api.PersistAttribute(cuaChartedAttr, false)
	api.PersistAttribute(cuaStageVersionAttr, false)

	c.quest = rt.registerQuest(api, QuestDef{
		Key:             "current_affairs",
		Name:            cuaPage,
		VarpID:          cuaVarp,
		HasVarp:         true,
		VarbitID:        cuaVarbitStage,
		HasVarbit:       true,
		StartedValue:    intPtr(cuaStageStarted),
		CompletionValue: intPtr(cuaStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillSailing, Amount: 1400, Label: "Sailing"},
			{SkillID: game.SkillFishing, Amount: 1000, Label: "Fishing"},
		},
		RewardItemID:    intPtr(cuaSawmillCoupon),
		RewardItemLabel: "25 Sawmill coupons (oak)",
		OtherRewards: []string{
			"Access to sea charting currents", "The current duck", "The Mayor of Catherby",
		},
		BuildJournal: c.buildJournal,
		OnReward:     c.grantReward,
	})

	api.OnNpcDialogueVariant(c.selectVariant)
	api.OnNpcDialogueCondition(c.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", c.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", c.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", c.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", c.handleDialogueLine)
	api.OnItemAction(c.handleItemAction)
	api.OnItemDropPolicy(c.handleItemDropPolicy)
	api.OnItemOnItem(c.handleSignForm, nil)
	noted := false
	api.OnItemOnObject(c.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectInteraction(c.handleObjectInteraction)
	api.OnObjectRoute(c.routeAquariumClick)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": c.catherineTalkTo,
	})
	api.OnCustomEvent("charting:duck-released", c.duckReleased)
	api.OnCustomEvent("charting:complete", c.currentCharted)
	api.OnCustomEvent("charting:duck-collected", c.duckCollected)
	api.OnPlayerLogin(c.handleLogin)
	api.OnPlayerLogout(c.handleLogout)
	return c
}

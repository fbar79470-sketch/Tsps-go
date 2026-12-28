package quests

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Family Pest (members miniquest, no quest points),
// ported from FamilyPest.Quest.js (330 lines).
//
// The words come from the "Family Pest" transcript page
// and the Dimintheis/Avan/Caleb/Johnathon NPC pages; this
// supplies the Talk-to takeover while the miniquest is
// under way (Dimintheis offers "Family Pest"/"Other", his
// sons "Family Pest"/"Gauntlets", the second entry filled
// from Family Crest's after-quest talk), the prose
// condition answers, the son-asked flags, the start/ask
// line hooks, the 500,000-coin hand-over and the
// post-miniquest gauntlet quantity menu.
//
// Stages (varbit 5347 "family_quest_progress" of varp
// 1418): 1 started (continuing Dimintheis's "Okay okay.
// Fine then..." line), 2 all three sons asked (continuing
// "Slow down. I haven't told you what it is yet!"), 3
// complete ("Yes" on the payment prompt; no message,
// jingle or scroll, only the miniquest count). Varbits
// 5348-5350 mark Caleb/Avan/Johnathon asked, sent as each
// son's first/second/last-brother condition is chosen.
//
// Registration order: upstream registers before Family
// Crest (dialogue variant hooks run in registration
// order); the coordinator must keep that order so the
// post-miniquest variant wins over Family Crest's.
//
// Gaps/seams:
// - The Go dialogue data does not yet carry the "Family
//   Pest" page (upstream's npc-dialogues.json is one page
//   ahead); startTranscript then fails closed and the
//   Talk-to falls through to the NPC's own page until the
//   data refresh lands (a verbatim import, Tyler's call).
// - Defender of Varrock is unported: its stage/completion
//   read through the registry and fail closed (not
//   started, not complete), as upstream with the quest
//   absent.
// - The gauntlet quantity input has no wait/resume in the
//   Go action event, so the conversation ends at the
//   input step and the creation menu's pick gives the
//   pairs and plays the hand-over box; upstream resumes
//   the talk after the pick.
// - The coin hand-over box shows plain coins (995); the
//   cache's coins_10000 object id has no gameval kind in
//   the quest resolver seam.

const (
	fmpPage          = "Family Pest"
	fmpStageVarbit   = 5347
	fmpStageStarted  = 1
	fmpStageAllAsked = 2
	fmpStageComplete = 3

	fmpPayment          = 500000
	fmpCoinsItem        = 995
	fmpTalkedAttribute  = "family-pest:talked"
	fmpCrestVariant     = "standard-dialogue-after-completing-family-crest"
	fmpPostVariant      = "standard-dialogue-after-completing-family-pest"
	fmpPaymentPrompt    = "Hand Dimintheis 500,000 coins?"
	fmpQuantityPrompt   = "How many would you like to take?"
	fmpQuantityMenuMode = 23

	// Defender of Varrock's "speak to Dimintheis" stage.
	fmpDefenderDimintheisStage = 48
)

var (
	fmpStartLine = regexp.MustCompile(`^Okay okay\. Fine then\. Whilst I don't have anything for you`)
	fmpAskLine   = regexp.MustCompile(`^I need 500,000 coins\. Can you help me out with that\?`)
	fmpBrotherRe = regexp.MustCompile(`(?i)^if \w+ is the (first|second|last) brother the player talks to:$`)
	fmpHandsRe   = regexp.MustCompile(`hands you some .* gauntlets\.$`)
)

// fmpBrothers are the sons in upstream's order; the flag
// varbits are Caleb 5348, Avan 5349, Johnathon 5350.
var fmpBrothers = []string{"avan", "caleb", "johnathon"}

var fmpFlagVarbits = map[string]int{"caleb": 5348, "avan": 5349, "johnathon": 5350}

var fmpPages = map[string]string{
	"dimintheis": "Dimintheis", "avan": "Avan",
	"caleb": "Caleb", "johnathon": "Johnathon",
}

var fmpGauntlets = map[string]int{
	"avan":       familyGoldsmithGauntlets,
	"caleb":      familyCookingGauntletsID,
	"johnathon":  familyChaosGauntletsID,
	"dimintheis": familySteelGauntletsID,
}

var fmpGauntletKinds = map[string]string{
	"avan": "goldsmith", "caleb": "cooking",
	"johnathon": "chaos", "dimintheis": "steel",
}

type familyPest struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

// ---- shared phase-153 worker-A helpers ----

// fmpSendVarbit sends one varbit when a sender exists.
func fmpSendVarbit(p *game.Player, id, value int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(id, value)
	}
}

// fmpOwns is upstream's owns: backpack, equipment or bank.
func fmpOwns(p *game.Player, itemID int) bool {
	if p == nil {
		return false
	}
	if p81Has(p, itemID, 1) {
		return true
	}
	if p.Equipment() != nil && p.Equipment().GetAmount(itemID) > 0 {
		return true
	}
	return k132aBanked(p, itemID)
}

// fmpJSONAttr decodes a stored attribute into dst through
// a JSON round trip (in-memory and save-loaded forms
// decode the same way).
func fmpJSONAttr(p *game.Player, key string, dst any) bool {
	if p == nil {
		return false
	}
	raw := p.GetAttribute(key)
	if raw == nil {
		return false
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return false
	}
	return json.Unmarshal(data, dst) == nil
}

// fmpJSONValue converts a typed value to its stored
// (JSON-shaped) attribute form.
func fmpJSONValue(value any) any {
	data, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var out any
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	return out
}

// fmpPayloadFields reads Player/Spot (and optionally sets
// Handled) from a cross-package custom-event payload:
// a map, or an unexported struct read by reflection (the
// sailing charting events' shape).
func fmpPayloadFields(payload any) (player *game.Player, spot string, setHandled func()) {
	if req, ok := payload.(map[string]any); ok {
		player, _ = req["player"].(*game.Player)
		spot, _ = req["spot"].(string)
		return player, spot, func() { req["handled"] = true }
	}
	if payload == nil {
		return nil, "", nil
	}
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil, "", nil
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return nil, "", nil
	}
	if field := value.FieldByName("Player"); field.IsValid() {
		player, _ = field.Interface().(*game.Player)
	}
	if field := value.FieldByName("Spot"); field.IsValid() {
		spot, _ = field.Interface().(string)
	}
	if field := value.FieldByName("Handled"); field.IsValid() && field.CanSet() {
		setHandled = func() { field.SetBool(true) }
	}
	return player, spot, setHandled
}

// ---- identity and state ----

// fmpWhoIs names the Fitzharmon an NPC id belongs to:
// Family Crest's id sets, the sons' multi-NPC parents
// (Avan 4983, Caleb 4986, Johnathon 4988) and the cache
// gameval names upstream resolves.
func (f *familyPest) whoIs(npcID int) string {
	switch {
	case familyDimintheisIDs[npcID]:
		return "dimintheis"
	case familyAvanIDs[npcID] || npcID == 4983:
		return "avan"
	case familyCalebIDs[npcID] || npcID == 4986:
		return "caleb"
	case familyJohnathonIDs[npcID] || npcID == 4988:
		return "johnathon"
	}
	for key, name := range map[string]string{
		"avan": "avan", "caleb": "caleb_fitzharmon",
		"johnathon": "johnathon_fitzharmon",
	} {
		if id, ok := f.rt.gamevalID("npc", name); ok && id == npcID {
			return key
		}
	}
	return ""
}

func (f *familyPest) talked(p *game.Player) map[string]bool {
	talked := map[string]bool{}
	fmpJSONAttr(p, fmpTalkedAttribute, &talked)
	return talked
}

func (f *familyPest) talkedCount(p *game.Player) int {
	talked := f.talked(p)
	count := 0
	for _, name := range fmpBrothers {
		if talked[name] {
			count++
		}
	}
	return count
}

func (f *familyPest) allTalked(p *game.Player) bool {
	return f.talkedCount(p) == len(fmpBrothers)
}

func (f *familyPest) sendFlags(p *game.Player) {
	talked := f.talked(p)
	for name, varbit := range fmpFlagVarbits {
		value := 0
		if talked[name] {
			value = 1
		}
		fmpSendVarbit(p, varbit, value)
	}
}

func (f *familyPest) markTalked(p *game.Player, name string) {
	talked := f.talked(p)
	if talked[name] {
		return
	}
	talked[name] = true
	p.SetAttribute(fmpTalkedAttribute, fmpJSONValue(talked))
	f.sendFlags(p)
}

func (f *familyPest) crestComplete(p *game.Player) bool {
	return k132aQuestComplete(f.rt, p, "family_crest")
}

func (f *familyPest) defenderNeedsDimintheis(p *game.Player) bool {
	defender := f.rt.questByKey("defender_of_varrock")
	if defender == nil {
		return false
	}
	return defender.GetStage(p) >= fmpDefenderDimintheisStage && !defender.IsComplete(p)
}

// ---- conversations ----

func (f *familyPest) variantSteps(page, variant string) []definition.DialogueStep {
	record := f.rt.transcriptRecord(page)
	if record == nil {
		return nil
	}
	return record.Variants[variant]
}

// fmpOptionSteps is the branch of the first choice step
// carrying an option with the given text.
func fmpOptionSteps(steps []definition.DialogueStep, text string) []definition.DialogueStep {
	for _, step := range steps {
		if step.Type != "choice" {
			continue
		}
		for _, option := range step.Options {
			if option.Text == text {
				return option.Steps
			}
		}
	}
	return nil
}

// otherSteps is Family Crest's after-quest talk the
// "Other" (Dimintheis) or "Gauntlets" (his sons) entry
// leads to. Plain steel gauntlets get the free first
// imbue, any other pair the paid change.
func (f *familyPest) otherSteps(key string, p *game.Player) []definition.DialogueStep {
	if key == "dimintheis" {
		return fmpOptionSteps(f.variantSteps("Dimintheis", fmpCrestVariant), "Other")
	}
	name := fmpPages[key]
	if p81Has(p, familySteelGauntletsID, 1) {
		return f.variantSteps("Family Crest",
			"post-quest-dialogue-talking-to-"+strings.ToLower(name)+"-after-the-quest")
	}
	return fmpOptionSteps(f.variantSteps(name, fmpCrestVariant), "Gauntlets")
}

// withOther fills the page's second menu entry ("Other" /
// "Gauntlets") with Family Crest's talk; fill transforms
// the first entry's steps.
func (f *familyPest) withOther(key string, p *game.Player,
	fill func([]definition.DialogueStep) []definition.DialogueStep,
) func([]definition.DialogueStep) []definition.DialogueStep {
	return func(raw []definition.DialogueStep) []definition.DialogueStep {
		out := append([]definition.DialogueStep(nil), raw...)
		for i, step := range out {
			if i != 0 || step.Type != "choice" {
				continue
			}
			options := append([]definition.DialogueOptionStep(nil), step.Options...)
			for n := range options {
				if n == 0 {
					if fill != nil {
						options[n].Steps = fill(options[n].Steps)
					}
				} else {
					options[n].Steps = f.otherSteps(key, p)
				}
			}
			out[i].Options = options
		}
		return out
	}
}

// paymentAnswers: the second ask plays as the first —
// "Yes"/"Refuse" do what they did then, and the coins
// check before the menu is the first ask's.
func (f *familyPest) paymentAnswers(steps []definition.DialogueStep) []definition.DialogueStep {
	first := f.variantSteps(fmpPage, "returning-to-dimintheis-talking-to-dimintheis")
	var firstBranch []definition.DialogueStep
	if len(first) > 0 && len(first[0].Options) > 0 {
		firstBranch = first[0].Options[0].Steps
	}
	var answers []definition.DialogueOptionStep
	var check *definition.DialogueStep
	for i := range firstBranch {
		step := &firstBranch[i]
		if step.Type == "choice" && step.Prompt == fmpPaymentPrompt {
			answers = step.Options
		}
		if check == nil && step.HasSteps {
			for _, nested := range step.Steps {
				if nested.Type == "condition" {
					check = step
					break
				}
			}
		}
	}
	out := append([]definition.DialogueStep(nil), steps...)
	for i := range out {
		step := &out[i]
		if step.Type == "choice" && step.Prompt == fmpPaymentPrompt {
			options := append([]definition.DialogueOptionStep(nil), step.Options...)
			for n := range options {
				for _, answer := range answers {
					if answer.Text == options[n].Text {
						options[n].Steps = answer.Steps
					}
				}
			}
			step.Options = options
			continue
		}
		if check != nil && !step.HasSteps && step.Text == check.Text {
			step.Steps = check.Steps
			step.HasSteps = true
		}
	}
	return out
}

func (f *familyPest) questVariant(key string, p *game.Player) string {
	if key == "dimintheis" {
		if f.quest.GetStage(p) >= fmpStageAllAsked {
			return "returning-to-dimintheis-talking-to-dimintheis-again-before-handing-out-the-money"
		}
		if f.allTalked(p) {
			return "returning-to-dimintheis-talking-to-dimintheis"
		}
		return "starting-out-talking-to-dimintheis-again"
	}
	if f.talked(p)[key] {
		return key + "-talking-to-" + key + "-again"
	}
	return key + "-talking-to-" + key
}

// talkTo takes over Talk-to while the miniquest is under
// way. Defender of Varrock's own Dimintheis conversations
// come first: they end that quest.
func (f *familyPest) talkTo(event *plugins.NpcInteractionEvent) {
	p := event.Player
	key := f.whoIs(event.NpcID)
	if key == "" || p == nil || f.quest.IsComplete(p) ||
		f.quest.GetStage(p) < fmpStageStarted {
		return
	}
	if p81NpcOptionOf(event) != "Talk-to" {
		return
	}
	if key == "dimintheis" && f.defenderNeedsDimintheis(p) {
		return
	}
	variant := f.questVariant(key, p)
	var fill func([]definition.DialogueStep) []definition.DialogueStep
	if strings.HasSuffix(variant, "before-handing-out-the-money") {
		fill = f.paymentAnswers
	}
	if f.rt.startTranscriptSelect(p, event.NpcID, fmpPage, variant, event.NPC,
		f.withOther(key, p, fill)) {
		event.Handled = true
	}
}

// selectVariant: once the miniquest is done, the NPC's
// own post-miniquest conversation.
func (f *familyPest) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	key := f.whoIs(ctx.NpcID)
	if key == "" || !f.quest.IsComplete(ctx.Player) {
		return nil
	}
	return p81Variant(fmpPages[key], fmpPostVariant)
}

// ---- dialogue hooks ----

// answerCondition answers the prose conditions: the coins
// check, the Defender check, which brother this is, and
// the post-miniquest first-time/already-talked pair
// (read as owning a pair of his gauntlets or not — the
// cache keeps no talked-after flag).
func (f *familyPest) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	key := f.whoIs(event.NpcID)
	if key == "" {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	if key == "dimintheis" {
		switch value {
		case "if the player does not have enough coins:":
			return p81Answer(p.Inventory().GetAmount(fmpCoinsItem) < fmpPayment)
		case "if the player has completed defender of varrock:":
			return p81Answer(k132aQuestComplete(f.rt, p, "defender_of_varrock"))
		}
		return nil
	}
	if match := fmpBrotherRe.FindStringSubmatch(value); match != nil {
		others := 0
		talked := f.talked(p)
		for _, name := range fmpBrothers {
			if name != key && talked[name] {
				others++
			}
		}
		ordinals := []string{"first", "second", "last"}
		for i, ordinal := range ordinals {
			if ordinal == match[1] {
				return p81Answer(i == others)
			}
		}
		return nil
	}
	if strings.HasPrefix(value, "if this is the first time the player has talked to") {
		return p81Answer(!fmpOwns(p, fmpGauntlets[key]))
	}
	if strings.HasPrefix(value, "if the player has already talked to") &&
		strings.Contains(value, "after completing family pest") {
		return p81Answer(fmpOwns(p, fmpGauntlets[key]))
	}
	return nil
}

// handleCondition marks a son asked as his
// first/second/last-brother answer is chosen (the flag
// varbit with it).
func (f *familyPest) handleCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	key := f.whoIs(event.NPCID)
	if key == "" || key == "dimintheis" ||
		f.quest.GetStage(event.Player) != fmpStageStarted {
		return
	}
	if !fmpBrotherRe.MatchString(event.Text) {
		return
	}
	f.markTalked(event.Player, key)
}

// handleLine runs the stage moves as the lines are
// continued: the start line (Family Crest complete) and
// the ask line (all sons talked to).
func (f *familyPest) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if f.whoIs(event.NPCID) != "dimintheis" || event.Step.HasPlayer {
		return
	}
	previous := event.Before
	switch {
	case fmpStartLine.MatchString(event.Text) && f.quest.GetStage(p) == 0:
		event.Before = func() {
			if previous != nil {
				previous()
			}
			if f.quest.GetStage(p) == 0 && f.crestComplete(p) {
				f.quest.SetStage(p, fmpStageStarted)
			}
		}
	case fmpAskLine.MatchString(event.Text) && f.quest.GetStage(p) == fmpStageStarted:
		event.Before = func() {
			if previous != nil {
				previous()
			}
			if f.quest.GetStage(p) == fmpStageStarted && f.allTalked(p) {
				f.quest.SetStage(p, fmpStageAllAsked)
			}
		}
	}
}

// handleChoice: "Yes" on the payment prompt hands the
// coins over on the pick and completes the miniquest.
// The Go choice event carries no prompt, so the pick is
// scoped to Dimintheis, the Family Pest page and the
// all-asked stage (the page's only "Yes").
func (f *familyPest) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if f.whoIs(event.NPCID) != "dimintheis" || event.Option != "Yes" {
		return
	}
	onPage := false
	for _, ref := range event.Pages {
		if ref.Page == fmpPage {
			onPage = true
		}
	}
	if !onPage || f.quest.GetStage(p) != fmpStageAllAsked {
		return
	}
	// The coins gone while the menu stood open: nothing
	// is handed over.
	if p.Inventory().GetAmount(fmpCoinsItem) < fmpPayment {
		event.End = true
		return
	}
	p81Delete(p, fmpCoinsItem, fmpPayment)
	scroll, announce := false, false
	f.quest.Complete(p, CompleteOptions{Scroll: &scroll, Announce: &announce})
	f.rt.refreshQuestList(p, false)
}

// askQuantity is "How many would you like to take?": the
// skillmulti menu (mode 23, as many as the backpack has
// room for, 1 preselected). The pairs come with the
// pick, then the hand-over box.
func (f *familyPest) askQuantity(event *game.NpcDialogueActionEvent, key string) {
	p := event.Player
	itemID := fmpGauntlets[key]
	event.Handled = true
	event.End = true
	free := p81FreeSlots(p)
	if free <= 0 {
		return
	}
	maxAmount, lastAmount := free, 1
	menu := game.NewCreationMenu(fmpQuantityPrompt, []int{itemID},
		func(_ int, amount int) {
			if !f.quest.IsComplete(p) {
				return
			}
			count := min(p81FreeSlots(p), max(0, amount))
			if count == 0 {
				return
			}
			giveReward(p, itemID, count)
			p85Play(p, []p85Step{p85ItemStatement(itemID,
				fmpPages[key]+" hands you some "+fmpGauntletKinds[key]+" gauntlets.")})
		}, game.CreationMenuOptions{
			Mode: fmpQuantityMenuMode, MaxAmount: &maxAmount, LastAmount: &lastAmount,
		})
	if sender, ok := p.Session.(game.CreationMenuSender); ok {
		lastItem, hasLast := p.CreationMenuLastItem()
		sender.SendCreationMenu(menu, p.ItemName, lastItem, hasLast)
	}
}

func (f *familyPest) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	key := f.whoIs(event.NPCID)
	if key == "" {
		return
	}
	if event.Step.Type == "input" && event.Text == fmpQuantityPrompt &&
		f.quest.IsComplete(event.Player) {
		f.askQuantity(event, key)
		return
	}
	if event.Kind != "message" {
		return
	}
	switch {
	case fmpHandsRe.MatchString(event.Text):
		event.Box = &game.NpcDialogueBox{Items: []int{fmpGauntlets[key]}}
		event.Handled = true
	case strings.HasPrefix(event.Text, "You hand over 500,000 coins"):
		event.Box = &game.NpcDialogueBox{Items: []int{fmpCoinsItem}}
	default:
		for _, ref := range event.Pages {
			if ref.Page == fmpPage {
				event.Box = &game.NpcDialogueBox{Statement: true}
			}
		}
	}
}

// ---- journal ----

func (f *familyPest) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= fmpStageComplete:
		return []string{
			"<str>Dimintheis's sons had nothing for me, so he asked for 500,000 coins.</str>",
			"<str>I paid him.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= fmpStageAllAsked || (stage >= fmpStageStarted && f.allTalked(p)):
		return []string{
			"<str>I spoke to Avan, Caleb and Johnathon, and none of them need anything.</str>",
			"",
			"I should tell <col=800000>Dimintheis</col>.",
		}
	case stage >= fmpStageStarted:
		talked := f.talked(p)
		var left []string
		for _, name := range fmpBrothers {
			if !talked[name] {
				left = append(left, "<col=800000>"+
					strings.ToUpper(name[:1])+name[1:]+"</col>")
			}
		}
		return []string{
			"Dimintheis suggested I ask his sons if they need help.",
			"",
			"I still need to speak to " + strings.Join(left, ", ") + ".",
		}
	}
	return []string{
		"I can start this quest by speaking to <col=800000>Dimintheis</col> in south-east",
		"<col=800000>Varrock</col>.",
		"",
		"I need to have completed <col=800000>Family Crest</col>.",
	}
}

func (f *familyPest) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	f.rt.refreshQuestList(event.Player, false)
	// After the list: it resends the stage, which must
	// not undo the flags.
	f.sendFlags(event.Player)
}

func registerFamilyPest(rt *runtime, api *plugins.Api) *familyPest {
	f := &familyPest{rt: rt, api: api}
	f.quest = rt.registerQuest(api, QuestDef{
		Key:             "family_pest",
		Name:            fmpPage,
		VarbitID:        fmpStageVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(fmpStageStarted),
		CompletionValue: intPtr(fmpStageComplete),
		QuestPoints:     0,
		OtherRewards: []string{
			"Unlimited steel, goldsmith, cooking and chaos gauntlets from Dimintheis and his sons",
		},
		BuildJournal: f.buildJournal,
	})
	api.PersistAttribute(fmpTalkedAttribute, map[string]any{})

	api.OnBeforeNpcInteraction(f.talkTo)
	api.OnNpcDialogueVariant(f.selectVariant)
	api.OnNpcDialogueCondition(f.answerCondition)
	api.OnCustomEvent("npc-dialogue:condition", f.handleCondition)
	api.OnCustomEvent("npc-dialogue:line", f.handleLine)
	api.OnCustomEvent("npc-dialogue:choice", f.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", f.handleAction)
	api.OnPlayerLogin(f.handleLogin)
	return f
}

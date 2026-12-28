package quests

// Phase 153 worker A tests: Family Pest, The Frozen
// Door, Prying Times and Current Affairs registered
// directly with prerequisite stubs and synthetic
// transcript records where the dialogue data is read.

import (
	"io"
	"log"
	"strconv"
	"strings"
	"testing"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p153aEnv struct {
	rt       *runtime
	hub      *plugins.Hub
	tasks    *game.TaskManager
	prompts  *game.MultiChatboxPrompt
	family   *familyPest
	frozen   *frozenDoor
	prying   *pryingTimes
	current  *currentAffairs
	starts   []*game.StartNamedRequest
	charting []map[string]any
}

func p153aChoice(prompt string, options ...string) definition.DialogueStep {
	step := definition.DialogueStep{Type: "choice", Prompt: prompt}
	for _, option := range options {
		step.Options = append(step.Options,
			definition.DialogueOptionStep{Text: option})
	}
	return step
}

func p153aRecords() map[string]*definition.TranscriptRecord {
	// Current Affairs: eight form questions and an audit
	// variant in the real page's shape (intro, chained
	// condition, eight menus, passed/failed branches).
	fill := make([]definition.DialogueStep, 0, cuaQuestionCount)
	for i := 0; i < cuaQuestionCount; i++ {
		fill = append(fill, p153aChoice("Q"+strconv.Itoa(i), "a", "b", "c"))
	}
	auditSteps := []definition.DialogueStep{
		{Type: "line", Text: "Let us begin.", HasText: true},
		{HasPlayer: true, PlayerText: "Here we go..."},
	}
	auditSteps = append(auditSteps, fill...)
	auditSteps = append(auditSteps,
		definition.DialogueStep{
			Type: "condition", ID: "8L9msJ", HasSteps: true,
			Steps: []definition.DialogueStep{
				{Type: "message", ID: "gAbCv_", Text: "Councillor Catherine hands you a form.", HasText: true},
			},
		},
		definition.DialogueStep{
			Type: "condition", ID: "LacIZH", HasSteps: true,
			Steps: []definition.DialogueStep{
				{Type: "line", Text: "That did not match.", HasText: true},
			},
		})
	current := &definition.TranscriptRecord{
		Name: cuaPage, HasVariants: true,
		Variants: map[string][]definition.DialogueStep{
			"red-tape-filling-out-form-cr-4p": fill,
			cuaAuditVariant: {
				{Type: "line", Text: "Welcome.", HasText: true},
				{Type: "condition", ID: "sDvqog", HasSteps: true, Steps: auditSteps},
			},
		},
	}

	// Family Pest: the returning variant's payment branch
	// and the again variant's empty second ask.
	payment := func(yesSteps []definition.DialogueStep) definition.DialogueStep {
		return definition.DialogueStep{
			Type: "choice", Prompt: fmpPaymentPrompt,
			Options: []definition.DialogueOptionStep{
				{Text: "Yes", Steps: yesSteps},
				{Text: "Refuse"},
			},
		}
	}
	check := definition.DialogueStep{
		Type: "line", Text: "check", HasText: true, HasSteps: true,
		Steps: []definition.DialogueStep{{Type: "condition", ID: "ekpb2Q"}},
	}
	branch := func(steps ...definition.DialogueStep) []definition.DialogueStep {
		return []definition.DialogueStep{{
			Type: "choice",
			Options: []definition.DialogueOptionStep{
				{Text: "Family Pest", Steps: steps},
				{Text: "Other"},
			},
		}}
	}
	family := &definition.TranscriptRecord{
		Name: fmpPage, HasVariants: true,
		Variants: map[string][]definition.DialogueStep{
			"returning-to-dimintheis-talking-to-dimintheis": branch(
				check, payment([]definition.DialogueStep{
					{Type: "message", ID: "zSiAsd", Text: "You hand over 500,000 coins to Dimintheis.", HasText: true},
				})),
			"returning-to-dimintheis-talking-to-dimintheis-again-before-handing-out-the-money": branch(
				definition.DialogueStep{Type: "line", Text: "check", HasText: true},
				payment(nil)),
		},
	}
	return map[string]*definition.TranscriptRecord{
		cuaPage: current, fmpPage: family,
	}
}

func newP153aEnv(t *testing.T) *p153aEnv {
	t.Helper()
	env := &p153aEnv{rt: newRuntime(), tasks: game.NewTaskManager()}
	env.rt.tasks = env.tasks
	records := p153aRecords()
	env.rt.transcripts = func(page string) *definition.TranscriptRecord {
		return records[page]
	}
	plugin := plugins.Plugin{
		Name: "Phase153WorkerAQuests",
		Register: func(api *plugins.Api) {
			env.rt.api = api
			env.rt.emit = api.EmitCustomEvent
			env.rt.registerWidgets(api)
			for _, key := range []string{
				"family_crest", "desert_treasure_i", "pandemonium",
				"the_knights_sword", "defender_of_varrock",
			} {
				env.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(10),
				})
			}
			env.family = registerFamilyPest(env.rt, api)
			env.frozen = registerFrozenDoor(env.rt, api)
			env.prying = registerPryingTimes(env.rt, api)
			env.current = registerCurrentAffairs(env.rt, api)
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					env.starts = append(env.starts, req)
					req.Handled = true
				}
			})
			api.OnCustomEvent("sailing:has-port-task-slot", func(payload any) {
				if req, ok := payload.(map[string]any); ok {
					req["available"] = true
				}
			})
			for _, name := range []string{"charting:chart", "charting:mark"} {
				api.OnCustomEvent(name, func(payload any) {
					if req, ok := payload.(map[string]any); ok {
						env.charting = append(env.charting, req)
					}
				})
			}
		},
	}
	env.hub = plugins.NewHub([]plugins.Plugin{plugin},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	env.hub.SetTaskManager(env.tasks)
	env.prompts = game.NewMultiChatboxPrompt(nil)
	env.hub.SetMultiChatboxPrompt(env.prompts)
	env.hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		npc.SetOwner(owner)
		return npc
	})
	env.hub.SetNpcRemover(func(npc *game.NPC) bool {
		npc.SetRegistered(false)
		return true
	})
	env.hub.SetItemOnGroundManager(game.NewGroundItemManager(game.GroundItemManagerConfig{}))
	env.hub.Load()
	return env
}

func (env *p153aEnv) processTicks(cycles int) {
	for cycle := int64(1); cycle <= int64(cycles); cycle++ {
		env.tasks.Process(cycle)
	}
}

func (env *p153aEnv) completeStub(p *game.Player, key string) {
	env.rt.questByKey(key).SetStage(p, 10)
}

func p153aSetSkill(p *game.Player, skill, level int) {
	p.Skills().SetMaxLevel(skill, level)
	p.Skills().SetCurrentLevel(skill, level, true)
}

func TestPhase153AQuestsRegistered(t *testing.T) {
	env := newP153aEnv(t)
	for key, points := range map[string]int{
		"family_pest": 0, "the_frozen_door": 0,
		"prying_times": 1, "current_affairs": 1,
	} {
		quest := env.rt.questByKey(key)
		if quest == nil {
			t.Fatalf("quest %s not registered", key)
		}
		if quest.Def().QuestPoints != points {
			t.Fatalf("%s quest points = %d, want %d", key, quest.Def().QuestPoints, points)
		}
		p, _ := newTestPlayer("p153a" + key)
		if lines := quest.Def().BuildJournal(p, quest, 0, nil); len(lines) == 0 {
			t.Fatalf("%s stage 0 journal empty", key)
		}
		found := false
		for _, line := range quest.Def().BuildJournal(p, quest, quest.Def().completionValue(), nil) {
			if strings.Contains(line, "QUEST COMPLETE") {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s complete journal lacks banner", key)
		}
	}
	if got := env.rt.questByKey("family_pest").Def().VarbitID; got != 5347 {
		t.Fatalf("family_pest varbit = %d, want 5347", got)
	}
	if got := env.rt.questByKey("the_frozen_door").Def().VarbitID; got != 13175 {
		t.Fatalf("the_frozen_door varbit = %d, want 13175", got)
	}
	if got := env.rt.questByKey("prying_times").Def().VarbitID; got != 18317 {
		t.Fatalf("prying_times varbit = %d, want 18317", got)
	}
	if got := env.rt.questByKey("current_affairs").Def().VarbitID; got != 18282 {
		t.Fatalf("current_affairs varbit = %d, want 18282", got)
	}
}

func TestPhase153AFamilyPestFlow(t *testing.T) {
	env := newP153aEnv(t)
	p, session := newTestPlayer("p153afamily")
	// The start line does nothing before Family Crest.
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: 4984,
		Text: "Okay okay. Fine then. Whilst I don't have anything for you, how about you try my sons?",
	}
	env.family.handleLine(line)
	if line.Before != nil {
		line.Before()
	}
	if env.family.quest.GetStage(p) != 0 {
		t.Fatalf("stage before crest = %d, want 0", env.family.quest.GetStage(p))
	}
	env.completeStub(p, "family_crest")
	line.Before = nil
	env.family.handleLine(line)
	line.Before()
	if env.family.quest.GetStage(p) != fmpStageStarted {
		t.Fatalf("stage after start line = %d, want 1", env.family.quest.GetStage(p))
	}
	// Ordinal conditions and the asked flags, in order.
	sons := []struct {
		key   string
		npcID int
	}{
		{"johnathon", 5443}, {"avan", 386}, {"caleb", 4317},
	}
	ordinals := []string{"first", "second", "last"}
	for i, son := range sons {
		text := "If " + son.key + " is the " + ordinals[i] + " brother the player talks to:"
		answer := env.family.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: son.npcID},
			Text:               text,
		})
		if answer == nil || !*answer {
			t.Fatalf("%s ordinal answer = %v, want true", son.key, answer)
		}
		env.family.handleCondition(&game.NpcDialogueConditionEvent{
			Player: p, NPCID: son.npcID, Text: text,
		})
		if session.varbitStat[fmpFlagVarbits[son.key]] != 1 {
			t.Fatalf("%s flag varbit not sent", son.key)
		}
	}
	if !env.family.allTalked(p) {
		t.Fatal("allTalked false after three sons")
	}
	// The ask line moves to stage 2; "Yes" pays and
	// completes with no jingle.
	ask := &game.NpcDialogueLineEvent{
		Player: p, NPCID: 4984,
		Text: "I need 500,000 coins. Can you help me out with that?",
	}
	env.family.handleLine(ask)
	ask.Before()
	if env.family.quest.GetStage(p) != fmpStageAllAsked {
		t.Fatalf("stage after ask = %d, want 2", env.family.quest.GetStage(p))
	}
	p81Give(p, fmpCoinsItem, fmpPayment)
	env.family.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: 4984, Option: "Yes",
		Pages: []game.TranscriptPageRef{{Page: fmpPage}},
	})
	if !env.family.quest.IsComplete(p) {
		t.Fatalf("family pest not complete, stage=%d", env.family.quest.GetStage(p))
	}
	if p.Inventory().GetAmount(fmpCoinsItem) != 0 {
		t.Fatal("coins not handed over")
	}
	if len(session.jingles) != 0 {
		t.Fatalf("jingles = %v, want none", session.jingles)
	}
	// Post-miniquest variant selection.
	choice := env.family.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: 386})
	if choice == nil || choice.Page != "Avan" || choice.Variant != fmpPostVariant {
		t.Fatalf("post variant = %+v", choice)
	}
	// The second ask replays the first ask's answers.
	again := env.family.variantSteps(fmpPage,
		"returning-to-dimintheis-talking-to-dimintheis-again-before-handing-out-the-money")
	filled := env.family.paymentAnswers(again[0].Options[0].Steps)
	if !filled[0].HasSteps {
		t.Fatal("paymentAnswers did not restore the coins check")
	}
	yes := filled[1].Options[0]
	if len(yes.Steps) != 1 || yes.Steps[0].ID != "zSiAsd" {
		t.Fatalf("paymentAnswers Yes steps = %+v", yes.Steps)
	}
}

func TestPhase153AFrozenDoorFlow(t *testing.T) {
	env := newP153aEnv(t)
	p, session := newTestPlayer("p153afrozen")
	// No messenger before Desert Treasure I.
	env.frozen.deliver(p)
	if len(env.starts) != 0 {
		t.Fatal("messenger delivered before Desert Treasure I")
	}
	env.completeStub(p, "desert_treasure_i")
	env.frozen.deliver(p)
	if env.frozen.messengers[p] == nil || len(env.starts) != 1 {
		t.Fatalf("messenger not delivered: starts=%d", len(env.starts))
	}
	if env.starts[0].Variant != fzdMessengerVariants[0] {
		t.Fatalf("delivery variant = %s", env.starts[0].Variant)
	}
	// The hand-over gives the letter; reading and closing
	// it starts the miniquest.
	env.frozen.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: fzdMessengerNPC, Action: "receive",
		Text: "You receive an Important letter.",
	})
	if !p81Has(p, fzdLetterItem, 1) || !env.frozen.holdsLetter(p) {
		t.Fatal("letter not received")
	}
	env.processTicks(3)
	if env.frozen.messengers[p] != nil {
		t.Fatal("messenger did not leave after hand-over")
	}
	env.frozen.readLetter(p)
	if env.rt.bookOf(p) == nil {
		t.Fatal("letter book not open")
	}
	env.rt.closeBook(p)
	if env.frozen.quest.GetStage(p) != fzdStageLetterRead {
		t.Fatalf("stage after reading = %d, want 1", env.frozen.quest.GetStage(p))
	}
	if !session.hasMessage(fzdStartMessage) {
		t.Fatalf("start message missing: %v", session.messages)
	}
	// Key pieces drop only during the miniquest.
	drop := &npcdrops.QuestItemEvent{Player: p, ItemID: fzdPieceItems["armadyl"]}
	env.frozen.questItem(drop)
	if drop.Allowed == nil || !*drop.Allowed {
		t.Fatal("key piece not allowed during miniquest")
	}
	// Nex seams: assembled, unsealed, prison door blocked.
	env.frozen.keyAssembled(map[string]any{"player": p})
	if env.frozen.quest.GetStage(p) != fzdStageKey {
		t.Fatalf("stage after key = %d, want 2", env.frozen.quest.GetStage(p))
	}
	env.frozen.doorUnsealed(map[string]any{"player": p})
	if env.frozen.quest.GetStage(p) != fzdStageUnsealed {
		t.Fatalf("stage after unseal = %d, want 3", env.frozen.quest.GetStage(p))
	}
	door := map[string]any{"player": p}
	env.frozen.prisonDoor(door)
	if door["blocked"] != true {
		t.Fatal("prison door not blocked before Ashuelot departs")
	}
	// Ashuelot's first conversation completes the quest.
	event := &plugins.NpcInteractionEvent{
		Player: p, NpcID: fzdAshuelotNPC, ClickType: 1, Action: "Talk-to",
	}
	env.frozen.talkToAshuelot(event)
	if !event.Handled {
		t.Fatal("Ashuelot Talk-to not claimed")
	}
	for i := 0; i < 40; i++ {
		p.GetDialogueManager().Advance()
	}
	env.processTicks(2)
	if !env.frozen.quest.IsComplete(p) {
		t.Fatalf("frozen door not complete, stage=%d", env.frozen.quest.GetStage(p))
	}
	if env.frozen.story(p) != fzdStoryDeparted {
		t.Fatalf("story = %d, want departed", env.frozen.story(p))
	}
	door = map[string]any{"player": p}
	env.frozen.prisonDoor(door)
	if door["blocked"] == true {
		t.Fatal("prison door still blocked after departure")
	}
	// Destroying an unread letter counts and reschedules.
	p2, _ := newTestPlayer("p153afrozen2")
	env.completeStub(p2, "desert_treasure_i")
	p2.SetAttribute(fzdLetterAttribute, true)
	env.frozen.itemDestroyed(map[string]any{
		"player": p2, "itemId": fzdLetterItem, "amount": 1,
	})
	if env.frozen.count(p2, fzdDestroyedAttribute) != 1 || env.frozen.holdsLetter(p2) {
		t.Fatal("destroyed letter not counted")
	}
	if !env.frozen.pending[p2] {
		t.Fatal("redelivery not scheduled")
	}
}

func TestPhase153APryingTimesFlow(t *testing.T) {
	env := newP153aEnv(t)
	p, _ := newTestPlayer("p153aprying")
	// Steve yields until Pandemonium is complete.
	if choice := env.prying.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: prySteveNPC,
	}); choice != nil {
		t.Fatalf("Steve variant before Pandemonium = %+v, want nil", choice)
	}
	env.completeStub(p, "pandemonium")
	env.completeStub(p, "the_knights_sword")
	p153aSetSkill(p, game.SkillSmithing, prySmithingLevel)
	p153aSetSkill(p, game.SkillSailing, prySailingLevel)
	if !env.prying.meetsStartRequirements(p) {
		t.Fatal("start requirements not met with stubs and levels")
	}
	choice := env.prying.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: prySteveNPC,
	})
	if choice == nil || choice.Variant != "starting-off" {
		t.Fatalf("Steve start variant = %+v", choice)
	}
	// Accept and write the log: task 600 lands in a slot.
	env.prying.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: prySteveNPC, Option: "Yes.",
	})
	env.prying.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: prySteveNPC, StepID: "nbTB-L",
	})
	if env.prying.quest.GetStage(p) != pryStageAccepted ||
		env.prying.deliverySlot(p) < 0 || !env.prying.steveLogWritten(p) {
		t.Fatalf("after log: stage=%d slot=%d", env.prying.quest.GetStage(p),
			env.prying.deliverySlot(p))
	}
	// Deposit: slot cleared, completed counter risen.
	slots := env.prying.portSlots(p)
	slots[env.prying.deliverySlot(p)] = nil
	env.prying.setPortSlots(p, slots)
	p.SetAttribute(pryPortCompletedAttr, map[string]any{"total": 1})
	if !env.prying.deliveryDone(p) {
		t.Fatal("deliveryDone false after deposit")
	}
	choice = env.prying.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: prySteveNPC,
	})
	if env.prying.quest.GetStage(p) != pryStageDelivered {
		t.Fatalf("stage after delivery variant = %d, want 10", env.prying.quest.GetStage(p))
	}
	env.prying.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: prySteveNPC, Option: "I delivered that cargo for you.",
	})
	if env.prying.quest.GetStage(p) != pryStageToldSteve {
		t.Fatalf("stage = %d, want 15", env.prying.quest.GetStage(p))
	}
	// Thurgo makes the crowbar from bar and pie.
	p81Give(p, pryHammerItem, 1)
	p81Give(p, prySteelBarItem, 1)
	p81Give(p, pryRedberryPie, 1)
	env.prying.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: pryThurgoNPC, StepID: "e2Ow6O",
	})
	if env.prying.quest.GetStage(p) != pryStageHasCrowbar ||
		!p81Has(p, pryCrowbarItem, 1) || p81Has(p, prySteelBarItem, 1) {
		t.Fatalf("crowbar: stage=%d held=%v", env.prying.quest.GetStage(p),
			p81Has(p, pryCrowbarItem, 1))
	}
	env.prying.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: prySteveNPC, Option: "I made that 'special key' you needed.",
	})
	// Grog: take, drink, chart, troll.
	env.prying.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: pryDrinkTroll, StepID: "Gyue8X",
	})
	if !p81Has(p, pryStoutItem, 1) {
		t.Fatal("stout not taken")
	}
	env.prying.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: pryDrinkTroll, StepID: "jR3WLF",
	})
	env.prying.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: pryDrinkTroll, StepID: "0OeEX0",
	})
	env.prying.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: pryDrinkTroll, StepID: "IygfmJ",
	})
	if !env.prying.drankStout(p) || env.prying.trollByPlayer[p] == nil {
		t.Fatal("drink/troll state missing")
	}
	charted := false
	for _, req := range env.charting {
		if req["spot"] == pryChartedDrink {
			charted = true
		}
	}
	if !charted {
		t.Fatal("charting:chart not emitted for the drink")
	}
	env.prying.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: prySteveNPC, Option: "About that crate...",
	})
	if env.prying.quest.GetStage(p) != pryStageOpenCrate {
		t.Fatalf("stage = %d, want 30", env.prying.quest.GetStage(p))
	}
	// Final crate: crowbar message then completion.
	smithingBefore := p.Skills().Experience(game.SkillSmithing)
	env.prying.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: prySteveNPC, StepID: "rP9tMj",
	})
	if !env.prying.quest.IsComplete(p) {
		t.Fatalf("prying not complete, stage=%d", env.prying.quest.GetStage(p))
	}
	if got := p.Inventory().GetAmount(prySawmillCoupon); got != prySawmillCoupons {
		t.Fatalf("coupons = %d, want %d", got, prySawmillCoupons)
	}
	if p.Skills().Experience(game.SkillSmithing) <= smithingBefore {
		t.Fatal("smithing XP not granted")
	}
}

func TestPhase153ACurrentAffairsFlow(t *testing.T) {
	env := newP153aEnv(t)
	p, _ := newTestPlayer("p153acurrent")
	env.completeStub(p, "pandemonium")
	p153aSetSkill(p, game.SkillSailing, cuaSailingLevel)
	p153aSetSkill(p, game.SkillFishing, cuaFishingLevel)
	if !env.current.meetsRequirements(p) {
		t.Fatal("start requirements not met")
	}
	env.current.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: cuaArheinNPC, Hook: cuaStartHook,
	})
	if env.current.quest.GetStage(p) != cuaStageStarted {
		t.Fatalf("stage = %d, want 5", env.current.quest.GetStage(p))
	}
	// Form given, filled with answers 0..7 mod 3, finished.
	env.current.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: cuaCatherineNPC, StepID: "Xu9bQv",
	})
	if !p81Has(p, cuaFormCr4pItem, 1) || env.current.quest.GetStage(p) != cuaStageFormGiven {
		t.Fatal("form not given")
	}
	p81Give(p, cuaCharcoalItem, 1)
	env.current.fillForm(p)
	if env.current.fillStates[p] == nil {
		t.Fatal("fill state not started")
	}
	options := []string{"a", "b", "c"}
	for i := 0; i < cuaQuestionCount; i++ {
		env.current.handleChoice(&game.NpcDialogueChoiceEvent{
			Player: p, NPCID: cuaCatherineNPC, Option: options[i%3],
		})
	}
	env.current.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: cuaCatherineNPC, StepID: "0c6vLl",
	})
	if got := env.current.formAnswers(p); len(got) != cuaQuestionCount || got[1] != 1 {
		t.Fatalf("form answers = %v", got)
	}
	env.current.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: cuaCatherineNPC, StepID: "-1ABR0",
	})
	if env.current.quest.GetStage(p) != cuaStageFormHandedIn {
		t.Fatalf("stage = %d, want 15", env.current.quest.GetStage(p))
	}
	// Arhein's explanation ends at mayor-caught; Harry
	// sells the kit; the aquarium yields the mayor.
	env.current.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: cuaArheinNPC, Text: "I'll help you replace the fish.",
	})
	p81Give(p, cuaCoinsItem, cuaKitPrice)
	env.current.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: cuaHarryNPC, StepID: "z2S7Yd",
	})
	if !p81Has(p, cuaFishbowlItem, 1) || !p81Has(p, cuaTinyNetItem, 1) {
		t.Fatal("election kit not bought")
	}
	if !env.current.catchMayor(p) || !p81Has(p, cuaMayorItem, 1) {
		t.Fatal("mayor not caught")
	}
	env.current.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: cuaArheinNPC, StepID: "N4WcCZ",
	})
	if env.current.quest.GetStage(p) != cuaStageMayorChained || !env.current.mayorChained(p) {
		t.Fatal("mayor not chained")
	}
	// Audit: one wrong answer, retry asks only the miss,
	// then the pass hands over form 7r4-5h.
	env.current.startAudit(p)
	if env.current.audits[p] == nil {
		t.Fatal("audit not started")
	}
	answer := func(index int) {
		t.Helper()
		if _, _, ok := env.prompts.GetPending(p); !ok {
			// The question line plays first in real data;
			// synthetic questions open the prompt at once.
			env.current.askNextQuestion(p)
		}
		if !env.prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, index+1, 219) {
			t.Fatalf("prompt answer %d not consumed", index)
		}
	}
	env.current.askNextQuestion(p)
	for i := 0; i < cuaQuestionCount; i++ {
		want := i % 3
		if i == 0 {
			want = 1 // wrong: form says 0
		}
		answer(want)
	}
	audit := env.current.audits[p]
	if audit == nil || len(audit.remaining) != 1 || audit.remaining[0] != 0 {
		t.Fatalf("audit retry = %+v, want only question 0", audit)
	}
	env.current.askNextQuestion(p)
	answer(0)
	if env.current.quest.GetStage(p) != cuaStageForm2Given {
		t.Fatalf("stage after audit = %d, want 30", env.current.quest.GetStage(p))
	}
	// The passed branch's hand-over (not played by the
	// fake start handler) gives the form; the mayor
	// signs it; Catherine stamps it.
	env.current.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: cuaCatherineNPC, StepID: "gAbCv_",
	})
	if !p81Has(p, cuaForm7r4Item, 1) {
		t.Fatal("form 7r4-5h not given")
	}
	env.current.handleSignForm(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: cuaMayorItem, UsedWithItemID: cuaForm7r4Item,
	})
	if !p81Has(p, cuaForm7r4Signed, 1) {
		t.Fatal("form not signed")
	}
	env.current.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: cuaCatherineNPC, StepID: "Z8S0Nw",
	})
	if env.current.quest.GetStage(p) != cuaStageSignedHanded {
		t.Fatalf("stage = %d, want 35", env.current.quest.GetStage(p))
	}
	// Duck given, current charted, completion.
	env.current.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: cuaArheinNPC, StepID: "P6m_pN",
	})
	if !p81Has(p, cuaCurrentDuckItem, 1) ||
		env.current.quest.GetStage(p) != cuaStageDuckGiven {
		t.Fatal("duck not given")
	}
	// Free slots so the 25 coupons fit under the fake
	// item definitions (not stackable there).
	p81Delete(p, cuaCharcoalItem, 1)
	p81Delete(p, cuaTinyNetItem, 1)
	env.current.currentCharted(map[string]any{
		"player": p, "spot": cuaCatherbyCurrent,
	})
	if !env.current.currentsCharted(p) {
		t.Fatal("current not charted")
	}
	env.current.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: cuaArheinNPC, StepID: "Qgq1vn",
	})
	if !env.current.quest.IsComplete(p) {
		t.Fatalf("current affairs not complete, stage=%d", env.current.quest.GetStage(p))
	}
	if got := p.Inventory().GetAmount(cuaSawmillCoupon); got != 25 {
		t.Fatalf("coupons = %d, want 25", got)
	}
	// Catherine spawns on login.
	env.current.handleLogin(&plugins.PlayerLoginEvent{Player: p})
	if env.current.catherine[p] == nil {
		t.Fatal("Catherine not spawned on login")
	}
}

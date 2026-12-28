package quests

// Phase 161 worker A tests: Twilight's Promise, Death to
// the Dorgeshuun, Royal Trouble and Icthlarin's Little
// Helper registered directly with prerequisite stubs
// (registration is wired by the coordinator). The shared
// environment lives here; the other three test files use
// it.

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p161aEnv struct {
	rt       *runtime
	hub      *plugins.Hub
	tasks    *game.TaskManager
	twilight *twilightsPromise
	dorgesh  *deathToTheDorgeshuun
	royal    *royalTrouble
	ilh      *icthlarinsLittleHelper
	starts   []*game.StartNamedRequest
	spawned  []*game.NPC
	removed  []*game.NPC
	objects  []plugins.GameObject
	events   []string
	cycle    int64
}

// p161aSession adds SendObject to the fake session so the
// Twilight sender surface resolves.
type p161aSession struct {
	*fakeSession
	objectsSent [][6]int
}

func (s *p161aSession) SendObject(id, x, y, z, typ, face int) {
	s.objectsSent = append(s.objectsSent, [6]int{id, x, y, z, typ, face})
}

func newP161aEnv(t *testing.T) *p161aEnv {
	t.Helper()
	env := &p161aEnv{rt: newRuntime(), tasks: game.NewTaskManager()}
	env.rt.tasks = env.tasks
	records := map[string]*definition.TranscriptRecord{
		twpPage: {
			Name: twpPage, HasVariants: true,
			Variants: map[string][]definition.DialogueStep{
				twpVAazaliRests: {{
					Type: "random",
					Options: []definition.DialogueOptionStep{
						{Steps: []definition.DialogueStep{{Text: "Hold on...", HasText: true}}},
					},
				}},
			},
		},
	}
	env.rt.transcripts = func(page string) *definition.TranscriptRecord {
		return records[page]
	}
	plugin := plugins.Plugin{
		Name: "Phase161WorkerAQuests",
		Register: func(api *plugins.Api) {
			env.rt.api = api
			env.rt.emit = api.EmitCustomEvent
			env.rt.registerWidgets(api)
			for _, key := range []string{
				"children_of_the_sun", "the_garden_of_death",
				"the_heart_of_darkness", "gertrudes_cat",
				"throne_of_miscellania", "the_lost_tribe",
				"tears_of_guthix",
			} {
				env.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(10),
				})
			}
			env.twilight = registerTwilightsPromise(env.rt, api)
			env.dorgesh = registerDeathToTheDorgeshuun(env.rt, api)
			env.royal = registerRoyalTrouble(env.rt, api)
			env.ilh = registerIcthlarinsLittleHelper(env.rt, api)
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					env.starts = append(env.starts, req)
					req.Handled = true
				}
			})
			for _, name := range []string{
				"quetzal:first-trip-welcomed", "quetzal:introduce",
				"quetzal:unlock", "quetzal:open",
			} {
				api.OnCustomEvent(name, func(payload any) {
					env.events = append(env.events, name)
				})
			}
		},
	}
	env.hub = plugins.NewHub([]plugins.Plugin{plugin},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	env.hub.SetTaskManager(env.tasks)
	env.hub.SetMultiChatboxPrompt(game.NewMultiChatboxPrompt(nil))
	env.hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		npc.SetOwner(owner)
		env.spawned = append(env.spawned, npc)
		return npc
	})
	env.hub.SetNpcRemover(func(npc *game.NPC) bool {
		npc.SetRegistered(false)
		env.removed = append(env.removed, npc)
		return true
	})
	env.hub.SetItemOnGroundManager(game.NewGroundItemManager(game.GroundItemManagerConfig{}))
	env.hub.Load()
	return env
}

func (env *p161aEnv) processTicks(cycles int) {
	for i := 0; i < cycles; i++ {
		env.cycle++
		env.tasks.Process(env.cycle)
	}
}

func (env *p161aEnv) completeStub(p *game.Player, key string) {
	env.rt.questByKey(key).SetStage(p, 10)
}

func p161aPlayer(name string) (*game.Player, *p161aSession) {
	p, fake := newTestPlayer(name)
	session := &p161aSession{fakeSession: fake}
	p.Session = session
	return p, session
}

func p161aSetSkill(p *game.Player, skill, level int) {
	p.Skills().SetMaxLevel(skill, level)
	p.Skills().SetCurrentLevel(skill, level, true)
}

func TestTwilightsPromiseRegistered(t *testing.T) {
	env := newP161aEnv(t)
	quest := env.rt.questByKey("twilights_promise")
	if quest == nil {
		t.Fatal("twilights_promise not registered")
	}
	if quest.Def().QuestPoints != 1 || *quest.Def().CompletionValue != 50 {
		t.Fatalf("points/completion = %d/%d, want 1/50",
			quest.Def().QuestPoints, *quest.Def().CompletionValue)
	}
	p, _ := p161aPlayer("twp-journal")
	if lines := quest.Def().BuildJournal(p, quest, 0, nil); len(lines) == 0 {
		t.Fatal("stage 0 journal empty")
	}
	lines := quest.Def().BuildJournal(p, quest, twpStageRecruit, nil)
	if len(lines) != 5 {
		t.Fatalf("recruit journal = %v, want 5 lines", lines)
	}
}

func TestTwilightsPromiseStartGate(t *testing.T) {
	env := newP161aEnv(t)
	q := env.twilight
	p, session := p161aPlayer("twp-start")
	hook := &game.NpcDialogueHookEvent{
		Player: p, NPCID: twpFuriaNPC, Hook: twpStartHook,
	}
	q.handleStartHook(hook)
	if q.stage(p) != 0 {
		t.Fatalf("stage = %d without Children of the Sun, want 0", q.stage(p))
	}
	if !session.hasMessage("You must have completed Children of the Sun to start this quest.") {
		t.Fatalf("messages = %v, want prerequisite refusal", session.messages)
	}
	env.completeStub(p, "children_of_the_sun")
	q.handleStartHook(hook)
	if q.stage(p) != twpStageStarted {
		t.Fatalf("stage = %d, want %d", q.stage(p), twpStageStarted)
	}
	found := false
	for _, name := range env.events {
		if name == "quetzal:first-trip-welcomed" {
			found = true
		}
	}
	if !found {
		t.Fatalf("events = %v, want quetzal:first-trip-welcomed", env.events)
	}
}

func TestTwilightsPromiseLineProgression(t *testing.T) {
	env := newP161aEnv(t)
	q := env.twilight
	p, _ := p161aPlayer("twp-lines")
	env.completeStub(p, "children_of_the_sun")
	q.quest.SetStage(p, twpStageStarted)
	line := func(text string, npcID int) {
		event := &game.NpcDialogueLineEvent{
			Player: p, NPCID: npcID,
			Step:  definition.DialogueStep{Text: text, HasText: true},
			Pages: []game.TranscriptPageRef{{Page: twpPage}},
		}
		q.handleLine(event)
		if event.Before != nil {
			event.Before()
		}
		if event.After != nil {
			event.After()
		}
	}
	line(twpLineTemple, twpFuriaNPC)
	if q.stage(p) != twpStageTemple {
		t.Fatalf("stage = %d, want temple", q.stage(p))
	}
	line(twpLineMetzliMet, twpMetzliNPC)
	line(twpLineCrypt, twpMetzliNPC)
	line(twpLineMetPrince, twpItzlaNPC)
	line(twpLineTwins, twpItzlaNPC)
	if q.stage(p) != twpStageTwins {
		t.Fatalf("stage = %d, want twins", q.stage(p))
	}
	// Crest action grants the crest and opens recruiting.
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: "Ev2lHZ", Kind: "message",
		Pages: []game.TranscriptPageRef{{Page: twpPage}},
	})
	if q.stage(p) != twpStageRecruit || !p81Has(p, twpCrestItem, 1) {
		t.Fatalf("stage/crest = %d/%v, want recruit with crest",
			q.stage(p), p81Has(p, twpCrestItem, 1))
	}
}

func TestTwilightsPromiseRecruitsAndLetter(t *testing.T) {
	env := newP161aEnv(t)
	q := env.twilight
	p, session := p161aPlayer("twp-recruits")
	q.quest.SetStage(p, twpStageRecruit)
	for group := 0; group < 4; group++ {
		q.setRecruit(p, group, 3)
	}
	if q.stage(p) != twpStageJudgement {
		t.Fatalf("stage = %d, want judgement", q.stage(p))
	}
	if session.varbitStat[twpVarbitBazaar] != 3 {
		t.Fatalf("bazaar varbit = %d, want 3", session.varbitStat[twpVarbitBazaar])
	}
	// Wrong chest plays the wrong variant; Velam's chest
	// at HQ plays the letter variant and swaps the loc.
	q.quest.SetStage(p, twpStageHQ)
	wrong := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 50863, Option: "Open", HasOption: true,
		Object: game.NewGameObject(50863, game.Location{X: 1640, Y: 3142}, 10, 0, nil),
	}
	if !q.openChest(wrong) {
		t.Fatal("wrong chest not handled")
	}
	right := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: twpLetterChest, Option: "Open", HasOption: true,
		Object: game.NewGameObject(twpLetterChest, game.Location{X: 1648, Y: 3142}, 10, 0, nil),
	}
	if !q.openChest(right) {
		t.Fatal("letter chest not handled")
	}
	if len(env.starts) != 2 ||
		env.starts[0].Variant != twpVChestWrong ||
		env.starts[1].Variant != twpVChest {
		t.Fatalf("starts = %+v, want wrong then letter chest", env.starts)
	}
	if len(session.objectsSent) != 1 || session.objectsSent[0][0] != twpOpenChestObject {
		t.Fatalf("objects sent = %v, want open chest swap", session.objectsSent)
	}
	// Letter action + read advance to letter-read.
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: twpStepLetter,
		Pages: []game.TranscriptPageRef{{Page: twpPage}},
	})
	if q.stage(p) != twpStageLetter || !p81Has(p, twpLetterItem, 1) {
		t.Fatalf("stage/letter = %d/%v", q.stage(p), p81Has(p, twpLetterItem, 1))
	}
	if !q.readLetter(&plugins.PluginItemActionEvent{
		Player: p, ItemID: twpLetterItem, Option: "Read",
	}) {
		t.Fatal("letter read not handled")
	}
	if q.stage(p) != twpStageLetterRead {
		t.Fatalf("stage = %d, want letter read", q.stage(p))
	}
	if text, ok := session.stringAt((291 << 16) | 6); !ok || text != "Velam," {
		t.Fatalf("letter line 6 = %q/%v", text, ok)
	}
}

func TestTwilightsPromiseMezanPrayer(t *testing.T) {
	env := newP161aEnv(t)
	q := env.twilight
	p, _ := p161aPlayer("twp-mezan")
	q.quest.SetStage(p, twpStageRecruit)
	q.setRecruit(p, twpColosseum, 1)
	q.beginMezanFight(p)
	env.processTicks(3)
	scene := q.scenes[p]
	if scene == nil || scene.mezan == nil {
		t.Fatal("mezan scene not started")
	}
	p.GetCombat()
	scene.mezan.GetCombat()
	hit := func() *game.HitDamage {
		damage := game.NewHitDamage(5, game.HitMaskRed)
		q.handleHitDamage(&plugins.CombatHitDamageEvent{
			Attacker: &p.Mobile, Target: &scene.mezan.Mobile,
			CombatType: plugins.CombatTypeMelee, Damage: damage,
		})
		return damage
	}
	for i := 0; i < 4; i++ {
		if hit().Damage() != 5 {
			t.Fatalf("hit %d nullified before prayer", i)
		}
	}
	env.processTicks(2)
	if q.protecting[p] != "melee" {
		t.Fatalf("protecting = %q, want melee", q.protecting[p])
	}
	if hit().Damage() != 0 {
		t.Fatal("matching hit not nullified by prayer")
	}
	// Defeat: before-death is prevented and recruit moves.
	event := &plugins.NpcBeforeDeathEvent{NPC: scene.mezan}
	q.handleBeforeDeath(event)
	if !event.PreventDeath || !scene.defeated {
		t.Fatal("mezan death not prevented")
	}
	env.processTicks(3)
	if q.recruit(p, twpColosseum) != 2 {
		t.Fatalf("colosseum recruit = %d, want 2", q.recruit(p, twpColosseum))
	}
}

func TestTwilightsPromiseBattleAndCompletion(t *testing.T) {
	env := newP161aEnv(t)
	q := env.twilight
	p, _ := p161aPlayer("twp-battle")
	q.quest.SetStage(p, twpStageBattle)
	q.beginBattle(p)
	env.processTicks(3)
	scene := q.scenes[p]
	if scene == nil || len(scene.cultists) != 8 {
		t.Fatalf("battle scene cultists = %v", scene)
	}
	// Allies cannot die; cultists count.
	ally := &plugins.NpcBeforeDeathEvent{NPC: scene.allies[0]}
	q.handleBeforeDeath(ally)
	if !ally.PreventDeath {
		t.Fatal("ally death not prevented")
	}
	for _, cultist := range scene.cultists {
		q.handleBeforeDeath(&plugins.NpcBeforeDeathEvent{NPC: cultist})
	}
	if scene.kills != 8 {
		t.Fatalf("kills = %d, want 8", scene.kills)
	}
	env.processTicks(6)
	if q.stage(p) != twpStageAftermath {
		t.Fatalf("stage = %d, want aftermath", q.stage(p))
	}
	// Guard leaves cue, then the unmet ending completes.
	q.verdictOrAftermathCue(p, twpStepGuardLeaves)
	if q.stage(p) != twpStageGuardLeft {
		t.Fatalf("stage = %d, want guard left", q.stage(p))
	}
	event := &game.NpcDialogueLineEvent{
		Player: p, NPCID: twpItzlaNPC,
		Step:  definition.DialogueStep{Text: twpLineCompleteUnmet, HasText: true},
		Pages: []game.TranscriptPageRef{{Page: twpPage}},
	}
	q.handleLine(event)
	if event.After != nil {
		event.After()
	}
	if !q.quest.IsComplete(p) {
		t.Fatalf("stage = %d, want complete", q.stage(p))
	}
}

func TestTwilightsPromiseMigration(t *testing.T) {
	env := newP161aEnv(t)
	q := env.twilight
	p, _ := p161aPlayer("twp-migrate")
	q.quest.SetStage(p, 26)
	p.SetAttribute(twpFlagsAttr, twpOldFlagRead)
	q.migrate(p)
	if q.stage(p) != twpStageLetterRead {
		t.Fatalf("migrated stage = %d, want letter read", q.stage(p))
	}
	// Second migrate is a no-op.
	q.quest.SetStage(p, 4)
	q.migrate(p)
	if q.stage(p) != 4 {
		t.Fatalf("stage = %d after second migrate, want 4", q.stage(p))
	}
}

func TestTwilightsPromiseConditionsFailClosed(t *testing.T) {
	env := newP161aEnv(t)
	q := env.twilight
	p, _ := p161aPlayer("twp-conditions")
	answer := func(stepID string) *bool {
		return q.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{
				Player: p,
				Pages:  []plugins.NpcDialoguePage{{Page: twpPage}},
			},
			StepID: stepID, HasStepID: true,
		})
	}
	// No Heart of Darkness answerer: met=false branch.
	if got := answer("Qrc8Tz"); got == nil || *got {
		t.Fatalf("heart met = %v, want false", got)
	}
	if got := answer("Yuos3g"); got == nil || !*got {
		t.Fatalf("heart unmet = %v, want true", got)
	}
	if got := answer("unknown-step"); got != nil {
		t.Fatalf("unknown condition = %v, want nil", *got)
	}
}

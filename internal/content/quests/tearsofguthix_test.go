package quests

// Phase 132 worker B tests: Tears of Guthix, Sheep
// Herder and The Garden of Death. The three quests are
// registered directly (parent wires quests.go), with a
// recording playback/mining stand-in.

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p132bEnv struct {
	rt      *runtime
	hub     *plugins.Hub
	tasks   *game.TaskManager
	tears   *tearsOfGuthix
	sheep   *sheepHerder
	garden  *gardenOfDeath
	spawned []*game.NPC
	removed []*game.NPC
	objects []plugins.GameObject
	starts  []*game.StartNamedRequest
	prompts *game.MultiChatboxPrompt
	ground  *game.GroundItemManager
}

func newP132bEnv(t *testing.T) *p132bEnv {
	t.Helper()
	env := &p132bEnv{rt: newRuntime(), tasks: game.NewTaskManager()}
	env.rt.tasks = env.tasks
	env.rt.npcName = func(id int, p *game.Player) string {
		if id == togJunaNPCID {
			return "Juna"
		}
		if id == godKasondeNPCID {
			return "Kasonde"
		}
		return ""
	}
	env.rt.transcripts = func(page string) *definition.TranscriptRecord {
		if page == togPage {
			return &definition.TranscriptRecord{
				Name: page,
				Variants: map[string][]definition.DialogueStep{
					togRandomStories: {{Type: "line", Text: "A story."}},
				},
			}
		}
		return nil
	}
	plugin := plugins.Plugin{
		Name: "Phase132BQuests",
		Register: func(api *plugins.Api) {
			env.rt.api = api
			env.rt.emit = api.EmitCustomEvent
			env.tears = registerTearsOfGuthix(env.rt, api)
			env.sheep = registerSheepHerder(env.rt, api)
			env.garden = registerGardenOfDeath(env.rt, api)
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					env.starts = append(env.starts, req)
					req.Handled = true
				}
			})
			api.OnCustomEvent("mining:best-pickaxe", func(payload any) {
				if req, ok := payload.(*mining.BestPickaxeRequest); ok &&
					p81Has(req.Player, 1265, 1) { // bronze pickaxe
					req.Pickaxe = &mining.Pickaxe{ID: 1265, Animation: 625}
				}
			})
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
		env.spawned = append(env.spawned, npc)
		return npc
	})
	env.hub.SetNpcRemover(func(npc *game.NPC) bool {
		env.removed = append(env.removed, npc)
		npc.SetRegistered(false)
		return true
	})
	env.hub.SetObjectManager(p132bObjectManager{env: env})
	env.ground = game.NewGroundItemManager(game.GroundItemManagerConfig{})
	env.hub.SetItemOnGroundManager(env.ground)
	env.hub.Load()
	return env
}

type p132bObjectManager struct{ env *p132bEnv }

func (m p132bObjectManager) Register(obj plugins.GameObject, playerUpdate bool) {
	m.env.objects = append(m.env.objects, obj)
}
func (m p132bObjectManager) Deregister(obj plugins.GameObject, playerUpdate bool) {
	for i, existing := range m.env.objects {
		if existing == obj {
			m.env.objects = append(m.env.objects[:i], m.env.objects[i+1:]...)
			return
		}
	}
}
func (m p132bObjectManager) ReplaceInPlace(outgoing, incoming plugins.GameObject) {}
func (m p132bObjectManager) ObjectsAt(loc game.Location) []plugins.GameObject     { return nil }
func (m p132bObjectManager) MapObjectsAt(loc game.Location) []plugins.GameObject  { return nil }
func (m p132bObjectManager) ObjectsInRegion(regionX, regionY int) []plugins.GameObject {
	return nil
}
func (m p132bObjectManager) Exists(id int, loc game.Location) bool { return false }
func (m p132bObjectManager) Get(id int, loc game.Location) plugins.GameObject {
	return nil
}
func (m p132bObjectManager) Find(player *game.Player, id int, loc game.Location) plugins.GameObject {
	return nil
}
func (m p132bObjectManager) StillStands(player *game.Player, id int, loc game.Location, obj plugins.GameObject) bool {
	return false
}
func (m p132bObjectManager) ExistsObject(obj plugins.GameObject) bool { return false }
func (m p132bObjectManager) Definition(id int, player *game.Player) plugins.ObjectDefinition {
	return nil
}
func (m p132bObjectManager) RemovePluginObjects() int             { return 0 }
func (m p132bObjectManager) RemovedObjects() []plugins.GameObject { return nil }

func (env *p132bEnv) processTicks(cycles int) {
	for cycle := int64(1); cycle <= int64(cycles); cycle++ {
		env.tasks.Process(cycle)
	}
}

func p132bVariant(choice *plugins.NpcDialogueVariantChoice) string {
	if choice == nil {
		return ""
	}
	return choice.Page + "/" + choice.Variant
}

func p132bCondition(answer func(*plugins.NpcDialogueConditionEvent) *bool,
	p *game.Player, npcID int, text, stepID string) (bool, bool) {
	got := answer(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: npcID},
		Text:               text,
		StepID:             stepID,
	})
	if got == nil {
		return false, false
	}
	return *got, true
}

func p132bJournalHas(lines []string, want string) bool {
	for _, line := range lines {
		if strings.Contains(line, want) {
			return true
		}
	}
	return false
}

func TestPhase132BRegistered(t *testing.T) {
	env := newP132bEnv(t)
	for key, points := range map[string]int{
		"tears_of_guthix": 1, "sheep_herder": 4, "the_garden_of_death": 1,
	} {
		quest := env.rt.questByKey(key)
		if quest == nil {
			t.Fatalf("quest %s not registered", key)
		}
		if quest.Def().QuestPoints != points {
			t.Fatalf("%s quest points = %d, want %d", key, quest.Def().QuestPoints, points)
		}
	}
}

func TestTearsOfGuthixFlow(t *testing.T) {
	env := newP132bEnv(t)
	quest := env.tears
	p, session := newTestPlayer("tearsFlow")

	// Journal and variant before the start.
	if !p132bJournalHas(quest.journal(p, quest.quest, 0, nil), "43 Quest Points") {
		t.Fatal("stage 0 journal lacks the quest-points requirement")
	}
	if got := p132bVariant(quest.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: togJunaNPCID})); got != togPage+"/starting-off" {
		t.Fatalf("Juna variant = %q, want starting-off", got)
	}
	// Talk-to refuses under 43 QP.
	event := &plugins.ObjectInteractionEvent{Player: p, ObjectID: 28928}
	if !quest.talkToJuna(event) || !session.hasMessage(
		"You need at least 43 Quest Points to start this quest.") {
		t.Fatal("Juna talk-to did not refuse under 43 QP")
	}
	if len(env.starts) != 0 {
		t.Fatal("refused talk-to still started a transcript")
	}
	// Start hook also refuses, then names missing skills.
	p.SetAttribute(questPointsAttribute, 43)
	hook := &game.NpcDialogueHookEvent{Player: p, NPCID: togJunaNPCID, Hook: togStartHook}
	quest.handleStartHook(hook)
	if quest.quest.GetStage(p) != 0 {
		t.Fatal("start hook started the quest without the skill requirements")
	}
	if !session.hasMessage("You need a Firemaking level of at least 49 to start this quest.") {
		t.Fatal("missing-skill message not sent")
	}
	for _, skill := range []int{game.SkillFiremaking, game.SkillMining, game.SkillCrafting} {
		p.Skills().SetMaxLevels(skill, 50, false)
		p.Skills().SetCurrentLevels(skill, 50)
	}
	if !quest.talkToJuna(&plugins.ObjectInteractionEvent{Player: p}) || len(env.starts) != 1 {
		t.Fatal("talk-to at 43 QP did not start Juna's transcript")
	}
	quest.handleStartHook(hook)
	if quest.quest.GetStage(p) != togStageBowl {
		t.Fatalf("stage = %d, want %d", quest.quest.GetStage(p), togStageBowl)
	}
	if got := session.GetVarbit(togJunaBowlBit); got != togStageBowl {
		t.Fatalf("juna bowl varbit = %d, want %d", got, togStageBowl)
	}
	// Story conditions: unported quests read incomplete,
	// Lucien always false, prose match by quest name.
	if got, ok := p132bCondition(quest.answerCondition, p, togJunaNPCID,
		"If the player has not finished Dragon Slayer II:", ""); !ok || !got {
		t.Fatalf("DS2 condition = %v,%v, want true,true", got, ok)
	}
	if got, ok := p132bCondition(quest.answerCondition, p, togJunaNPCID,
		"If the player killed Lucien:", ""); !ok || got {
		t.Fatalf("Lucien condition = %v,%v, want false,true", got, ok)
	}
	if got, ok := p132bCondition(quest.answerCondition, p, togJunaNPCID,
		"If Tears of Guthix is completed:", ""); !ok || got {
		t.Fatalf("story condition = %v,%v, want false,true", got, ok)
	}
	// Random-story action plays the variant steps; the
	// tell-stories box is a message.
	action := &game.NpcDialogueActionEvent{Player: p, NPCID: togJunaNPCID, StepID: "s6cYli"}
	quest.handleAction(action)
	if !action.Handled || len(action.Steps) != 1 {
		t.Fatal("random story action did not supply steps")
	}
	quest.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: togJunaNPCID, StepID: togTellStoriesStepID})
	if !session.hasMessage(togTellStoriesMessage) {
		t.Fatal("tell-stories message not sent")
	}
	// Mining: no pickaxe, then stone, then already-have.
	rock := &plugins.ObjectInteractionEvent{Player: p, ObjectID: 6669}
	if !quest.mineMagicStone(rock) || !session.hasMessage(
		"You don't have a pickaxe which you can use.") {
		t.Fatal("mining without a pickaxe not refused")
	}
	p81Give(p, 1265, 1)
	quest.mineMagicStone(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 6670})
	if !p81Has(p, togMagicStoneID, 1) {
		t.Fatal("magic stone not mined")
	}
	quest.mineMagicStone(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 6671})
	if !session.hasMessage("You already have a piece of magic stone.") {
		t.Fatal("second magic stone not refused")
	}
	// Chisel the bowl (either item order).
	p81Give(p, togChiselID, 1)
	quest.handleChiselOnStone(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: togMagicStoneID, UsedWithItemID: togChiselID})
	if !p81Has(p, togStoneBowlID, 1) || p81Has(p, togMagicStoneID, 1) {
		t.Fatal("stone bowl not made")
	}
	if got := p132bVariant(quest.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: togJunaNPCID})); got != togPage+"/returning-with-a-stone-bowl" {
		t.Fatalf("Juna variant with bowl = %q", got)
	}
	if !p132bJournalHas(quest.journal(p, quest.quest, togStageBowl, nil),
		"I should take the bowl to Juna.") {
		t.Fatal("bowl journal line missing")
	}
	// Lantern crossing and route widening.
	creature := game.NewNPC(togLightCreatureNPCID, game.Location{X: 3225, Y: 9517, Z: 2})
	route := &plugins.NpcRouteEvent{Player: p, NPC: creature, NpcID: togLightCreatureNPCID,
		ItemID: togLitSapphireLanternID, Location: creature.Location(), Range: 1}
	quest.routeLanternToLightCreature(route)
	if route.Range != togLightCreatureUseRange || !route.IgnoreProjectileClip {
		t.Fatal("lantern route not widened")
	}
	quest.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, Target: creature, NpcID: togLightCreatureNPCID,
		ItemID: togLitSapphireLanternID})
	if p.Location() != togRockSideLanding {
		t.Fatalf("lantern landing = %v, want %v", p.Location(), togRockSideLanding)
	}
	// South-shelf rocks climb back.
	quest.climbTogRocks(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: togRockClimbObjectID, Option: "climb", HasOption: true})
	if p.Location() != togJunaSideLanding {
		t.Fatalf("rock climb landing = %v, want %v", p.Location(), togJunaSideLanding)
	}
	// Completion: bowl taken, QP + Crafting XP paid.
	xpBefore := p.Skills().Experience(game.SkillCrafting)
	complete := &game.NpcDialogueActionEvent{
		Player: p, NPCID: togJunaNPCID, StepID: togCompleteActionID}
	quest.handleAction(complete)
	if !complete.Handled || !complete.End || !quest.quest.IsComplete(p) {
		t.Fatal("completion action did not complete the quest")
	}
	if p81Has(p, togStoneBowlID, 1) {
		t.Fatal("stone bowl not taken on completion")
	}
	if got := p.Skills().Experience(game.SkillCrafting) - xpBefore; got != 1000 {
		t.Fatalf("crafting XP paid = %d, want 1000", got)
	}
	if got := p81Attr(p, questPointsAttribute); got != 44 {
		t.Fatalf("quest points = %d, want 44", got)
	}
	if got := p132bVariant(quest.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: togJunaNPCID})); got != "" {
		t.Fatalf("post-quest Juna variant = %q, want none", got)
	}
	if !p132bJournalHas(quest.journal(p, quest.quest, togStageDone, nil), "QUEST COMPLETE!") {
		t.Fatal("complete journal missing")
	}
	// Mining after completion refuses.
	quest.mineMagicStone(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 6669})
	if !session.hasMessage("You no longer have any need for this stone.") {
		t.Fatal("post-quest mining not refused")
	}
}

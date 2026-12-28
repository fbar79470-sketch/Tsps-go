package quests

// Phase 133 tests: Bear Your Soul, Skippy and the
// Mogres, Rag and Bone Man II and Vale Totems,
// registered directly (the parent wires quests.go),
// with recording playback and stubs for the unported
// neighbours (Children of the Sun, Plague City's
// stage, the bottomless milk bucket, the Arceuus
// Library shelf claim and the Vale Totems minigame's
// icon refresh).

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p133qEnv struct {
	rt     *runtime
	hub    *plugins.Hub
	tasks  *game.TaskManager
	rag1   *ragAndBoneManI
	bear   *bearYourSoul
	skippy *skippyAndTheMogres
	rag2   *ragAndBoneManII
	vale   *valeTotems

	starts  []*game.StartNamedRequest
	prompts *game.MultiChatboxPrompt
	spawned []*game.NPC
	removed []*game.NPC
	objects []plugins.GameObject
	ground  *game.GroundItemManager

	childrenComplete bool
	plagueStage      int
	bottomless       bool
	bottomlessSpent  int
	shelfClaim       bool
	iconRefreshes    int
}

var p133qSiteFields = []string{
	"base", "base_carved", "base_multiloc", "low", "mid", "top",
	"decorations", "decay", "points",
	"animal_1", "animal_2", "animal_3",
	"multianimal_a_1", "multianimal_b_1", "multianimal_c_1",
	"multianimal_d_1", "multianimal_e_1",
}

func p133qSiteVarbit(field string) int {
	for i, name := range p133qSiteFields {
		if name == field {
			return 20000 + i
		}
	}
	return -1
}

func newP133qEnv(t *testing.T) *p133qEnv {
	t.Helper()
	env := &p133qEnv{rt: newRuntime(), tasks: game.NewTaskManager()}
	env.rt.tasks = env.tasks
	env.rt.npcName = func(id int, p *game.Player) string {
		switch id {
		case bysArethaNPCID:
			return "Aretha"
		case bysKeyMasterNPCID:
			return "Key Master"
		case skpNPCID:
			return "Skippy"
		case rb2OddOldManNPCID:
			return "Odd Old Man"
		case vtRanulphHead:
			return "Ranulph"
		case vtIsadoraHead:
			return "Isadora"
		}
		return ""
	}
	env.rt.gamevals = func(kind, name string) (int, bool) {
		if kind != "varbit" && kind != "varp" {
			return 0, false
		}
		if strings.HasPrefix(name, "ent_totems_site_1_") {
			if id := p133qSiteVarbit(strings.TrimPrefix(name, "ent_totems_site_1_")); id >= 0 {
				return id, true
			}
		}
		switch name {
		case "fov_clamp":
			return 21000, true
		case "draw_distance_max_override":
			return 21001, true
		case "option_hide_rooftops_override":
			return 21002, true
		case "option_areasounds_override":
			return 21003, true
		case "areasounds_override":
			return 21004, true
		}
		return 0, false
	}
	plugin := plugins.Plugin{
		Name: "Phase133Quests",
		Register: func(api *plugins.Api) {
			env.rt.api = api
			env.rt.emit = api.EmitCustomEvent
			env.rt.registerWidgets(api)
			env.rag1 = registerRagAndBoneManI(env.rt, api)
			env.bear = registerBearYourSoul(env.rt, api)
			env.skippy = registerSkippyAndTheMogres(env.rt, api)
			env.rag2 = registerRagAndBoneManII(env.rt, api)
			env.vale = registerValeTotems(env.rt, api)
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					env.starts = append(env.starts, req)
					req.Handled = true
				}
			})
			api.OnCustomEvent("quest:is-complete", func(payload any) {
				if req, ok := payload.(*game.QuestStateRequest); ok &&
					req.Key == vtChildrenOfTheSun && !req.Answered {
					req.Answered = true
					req.Complete = env.childrenComplete
				}
			})
			api.OnCustomEvent("quest:get-stage", func(payload any) {
				if req, ok := payload.(*game.QuestStageRequest); ok &&
					req.Key == skpPlagueCityKey && !req.Answered {
					req.Answered = true
					req.Stage = env.plagueStage
				}
			})
			api.OnCustomEvent("bottomless-milk:holds", func(payload any) {
				if req, ok := payload.(map[string]any); ok && env.bottomless {
					req["holds"] = true
				}
			})
			api.OnCustomEvent("bottomless-milk:spend", func(payload any) {
				env.bottomlessSpent++
			})
			api.OnCustomEvent("arceuus-library:shelf-claim", func(payload any) {
				if req, ok := payload.(map[string]any); ok && env.shelfClaim {
					req["handled"] = true
				}
			})
			api.OnCustomEvent("vale-totems:refresh-icons", func(payload any) {
				env.iconRefreshes++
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
	env.hub.SetObjectManager(p133qObjectManager{env: env})
	env.ground = game.NewGroundItemManager(game.GroundItemManagerConfig{})
	env.hub.SetItemOnGroundManager(env.ground)
	env.hub.Load()
	return env
}

type p133qObjectManager struct{ env *p133qEnv }

func (m p133qObjectManager) Register(obj plugins.GameObject, playerUpdate bool) {
	m.env.objects = append(m.env.objects, obj)
}
func (m p133qObjectManager) Deregister(obj plugins.GameObject, playerUpdate bool) {
	for i, existing := range m.env.objects {
		if existing == obj {
			m.env.objects = append(m.env.objects[:i], m.env.objects[i+1:]...)
			return
		}
	}
}
func (m p133qObjectManager) ReplaceInPlace(outgoing, incoming plugins.GameObject) {}
func (m p133qObjectManager) ObjectsAt(loc game.Location) []plugins.GameObject     { return nil }
func (m p133qObjectManager) MapObjectsAt(loc game.Location) []plugins.GameObject  { return nil }
func (m p133qObjectManager) ObjectsInRegion(regionX, regionY int) []plugins.GameObject {
	return nil
}
func (m p133qObjectManager) Exists(id int, loc game.Location) bool { return false }
func (m p133qObjectManager) Get(id int, loc game.Location) plugins.GameObject {
	return nil
}
func (m p133qObjectManager) Find(player *game.Player, id int, loc game.Location) plugins.GameObject {
	return nil
}
func (m p133qObjectManager) StillStands(player *game.Player, id int, loc game.Location, obj plugins.GameObject) bool {
	return false
}
func (m p133qObjectManager) ExistsObject(obj plugins.GameObject) bool { return false }
func (m p133qObjectManager) Definition(id int, player *game.Player) plugins.ObjectDefinition {
	return nil
}
func (m p133qObjectManager) RemovePluginObjects() int             { return 0 }
func (m p133qObjectManager) RemovedObjects() []plugins.GameObject { return nil }

func (env *p133qEnv) processTicks(cycles int) {
	for cycle := int64(1); cycle <= int64(cycles); cycle++ {
		env.tasks.Process(cycle)
	}
}

// drainDialogue continues the player's chain to its
// end, choosing option (1-based) at any menu.
func p133qDrainDialogue(t *testing.T, p *game.Player, option int) {
	t.Helper()
	manager := p.GetDialogueManager()
	for i := 0; i < 200 && manager.IsActive(); i++ {
		if _, isOption := manager.GetCurrent().(*game.OptionDialogue); isOption {
			if !manager.HandleResume(game.OptionsWidgetID, option) {
				t.Fatal("option resume refused")
			}
			continue
		}
		manager.Advance()
	}
	if manager.IsActive() {
		t.Fatal("dialogue chain did not drain")
	}
}

func p133qJournalHas(lines []string, want string) bool {
	for _, line := range lines {
		if strings.Contains(line, want) {
			return true
		}
	}
	return false
}

func TestPhase133QuestsRegistered(t *testing.T) {
	env := newP133qEnv(t)
	for key, points := range map[string]int{
		"bear_your_soul": 0, "skippy_and_the_mogres": 0,
		"rag_and_bone_man_ii": 1, "vale_totems": 0,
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

func TestBearYourSoulFlow(t *testing.T) {
	env := newP133qEnv(t)
	quest := env.bear
	p, session := newTestPlayer("bearFlow")
	p.SetLocation(game.Location{X: 1633, Y: 3808, Z: 0})

	if !p133qJournalHas(quest.journal(p, quest.quest, 0, nil), "Arceuus Library") {
		t.Fatal("stage 0 journal lacks the library")
	}
	// Shelf outside the library falls through.
	outside := &plugins.ObjectInteractionEvent{
		Player: p, Location: game.Location{X: 3200, Y: 3200, Z: 0}}
	if quest.searchBookshelf(outside) {
		t.Fatal("shelf outside the library claimed")
	}
	// The library activity's claim yields.
	env.shelfClaim = true
	shelf := &plugins.ObjectInteractionEvent{
		Player: p, Location: game.Location{X: 1633, Y: 3808, Z: 1}}
	if quest.searchBookshelf(shelf) {
		t.Fatal("shelf claimed despite the library activity")
	}
	env.shelfClaim = false
	// Search finds the book a tick later.
	if !quest.searchBookshelf(shelf) || !shelf.Handled {
		t.Fatal("library shelf not claimed")
	}
	env.processTicks(2)
	if !p81Has(p, bysSoulJourneyID, 1) {
		t.Fatal("book not given after the search tick")
	}
	// Owning the book, the shelf falls through again.
	if quest.searchBookshelf(shelf) {
		t.Fatal("shelf claimed while the book is owned")
	}
	// Reading opens the book; closing moves the stage.
	read := &plugins.PluginItemActionEvent{
		Player: p, ItemID: bysSoulJourneyID, Option: "Read"}
	if !quest.readBook(read) || !read.Handled {
		t.Fatal("read not claimed")
	}
	if env.rt.bookOf(p) == nil {
		t.Fatal("book not open")
	}
	if quest.quest.GetStage(p) != 0 {
		t.Fatal("stage moved before the book closed")
	}
	env.rt.closeBook(p)
	if quest.quest.GetStage(p) != bysStageBookRead {
		t.Fatalf("stage = %d, want book read", quest.quest.GetStage(p))
	}
	if session.varbitStat[bysVarbit] != bysStageBookRead {
		t.Fatalf("varbit = %d, want %d", session.varbitStat[bysVarbit], bysStageBookRead)
	}
	if !p133qJournalHas(quest.journal(p, quest.quest, 1, nil), "Aretha") {
		t.Fatal("stage 1 journal lacks Aretha")
	}
	// Aretha's conditions at stage 1.
	cond := func(text string) (bool, bool) {
		got := quest.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: bysArethaNPCID},
			Text:               text,
		})
		if got == nil {
			return false, false
		}
		return *got, true
	}
	if got, ok := cond("If the player has not yet found the soul bearer:"); !ok || !got {
		t.Fatalf("not-found condition = %v,%v, want true,true", got, ok)
	}
	if got, ok := cond("If the player has started/completed the Bear Your Soul miniquest:"); !ok || got {
		t.Fatalf("started condition = %v,%v, want false,true", got, ok)
	}
	// The directions line moves 1 -> 2 on its continue.
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: bysArethaNPCID,
		Text: "Now, we buried the artefact in the crypt."}
	quest.handleDialogueLine(line)
	if line.Before == nil {
		t.Fatal("directions line has no before action")
	}
	line.Before()
	if quest.quest.GetStage(p) != bysStageStarted {
		t.Fatalf("stage = %d, want started", quest.quest.GetStage(p))
	}
	// Digging outside the crypt falls through; inside
	// it finds the damaged bearer.
	dig := &plugins.PluginItemActionEvent{Player: p, ItemID: bysSpadeID, Option: "Dig"}
	if quest.digForBearer(dig) {
		t.Fatal("dig in the library claimed")
	}
	p.SetLocation(game.Location{X: 1699, Y: 3794, Z: 0})
	if !quest.digForBearer(dig) || !p81Has(p, bysDamagedBearer, 1) {
		t.Fatal("crypt dig did not find the damaged bearer")
	}
	if !quest.digForBearer(dig) || !session.hasMessage(bysBearerAlready) {
		t.Fatal("second dig did not report already found")
	}
	if !p133qJournalHas(quest.journal(p, quest.quest, 2, nil), "Key Master") {
		t.Fatal("damaged-bearer journal lacks the Key Master")
	}
	if got, ok := cond("If the player has started/completed the Bear Your Soul miniquest:"); !ok || !got {
		t.Fatalf("started condition with bearer = %v,%v, want true,true", got, ok)
	}
	// The post-recovery branch lines are patched.
	repaired := &game.NpcDialogueLineEvent{
		Player: p, NPCID: bysArethaNPCID, Text: bysRepairedLine}
	quest.handleDialogueLine(repaired)
	if !strings.Contains(repaired.Text, "I've dug it up, but it's damaged") {
		t.Fatalf("repaired line = %q", repaired.Text)
	}
	reminder := &game.NpcDialogueLineEvent{
		Player: p, NPCID: bysArethaNPCID, Text: bysReminderLine}
	quest.handleDialogueLine(reminder)
	if reminder.After == nil || !strings.Contains(reminder.Text, "no surprise") {
		t.Fatal("reminder line not patched")
	}
	reminder.After()
	p133qDrainDialogue(t, p, 1)
	// The Key Master talk plays the repair variant.
	talk := &plugins.NpcInteractionEvent{Player: p, NpcID: bysKeyMasterNPCID}
	if !quest.talkToKeyMaster(talk) {
		t.Fatal("Key Master talk not claimed")
	}
	if len(env.starts) != 1 || env.starts[0].Variant != bysRepairVariant ||
		env.starts[0].VariantPage != bysKeyMasterPage {
		t.Fatalf("starts = %+v, want the repair variant", env.starts)
	}
	// The repair action swaps the bearer and completes
	// silently.
	action := &game.NpcDialogueActionEvent{
		Player: p, NPCID: bysKeyMasterNPCID, StepID: bysRepairActionID}
	quest.handleDialogueAction(action)
	if !quest.quest.IsComplete(p) || p81Has(p, bysDamagedBearer, 1) ||
		!p81Has(p, bysSoulBearerID, 1) {
		t.Fatal("repair did not complete with the soul bearer")
	}
	if action.Box == nil || len(action.Box.Items) != 1 ||
		action.Box.Items[0] != bysSoulBearerID {
		t.Fatalf("repair box = %+v", action.Box)
	}
	if len(session.jingles) != 0 {
		t.Fatalf("jingles = %v, want none for the miniquest", session.jingles)
	}
	for _, message := range session.messages {
		if strings.Contains(message, "Congratulations") {
			t.Fatal("completion announced, want silent")
		}
	}
	if session.varbitStat[bysVarbit] != bysStageComplete {
		t.Fatalf("varbit = %d, want complete", session.varbitStat[bysVarbit])
	}
	if !p133qJournalHas(quest.journal(p, quest.quest, 3, nil), "MINIQUEST COMPLETE!") {
		t.Fatal("complete journal lacks the banner")
	}
	// Login replay: the runtime re-sends the varbit.
	session.varbitStat[bysVarbit] = 0
	env.rt.sendQuestVarps(p)
	if session.varbitStat[bysVarbit] != bysStageComplete {
		t.Fatal("login varp replay did not restore the stage varbit")
	}
}

func TestBearYourSoulGates(t *testing.T) {
	env := newP133qEnv(t)
	quest := env.bear
	p, _ := newTestPlayer("bearGates")
	p.SetLocation(game.Location{X: 1699, Y: 3794, Z: 0})
	// Digging before Aretha's directions falls through.
	dig := &plugins.PluginItemActionEvent{Player: p, ItemID: bysSpadeID, Option: "Dig"}
	quest.quest.SetStage(p, bysStageBookRead)
	if quest.digForBearer(dig) {
		t.Fatal("dig claimed before the directions")
	}
	// The Key Master ignores a player without the
	// damaged bearer.
	quest.quest.SetStage(p, bysStageStarted)
	if quest.talkToKeyMaster(&plugins.NpcInteractionEvent{Player: p}) {
		t.Fatal("Key Master claimed without the damaged bearer")
	}
	// The repair action without the bearer ends the
	// conversation and does not complete.
	action := &game.NpcDialogueActionEvent{
		Player: p, NPCID: bysKeyMasterNPCID, StepID: bysRepairActionID}
	quest.handleDialogueAction(action)
	if !action.Handled || !action.End || quest.quest.IsComplete(p) {
		t.Fatal("repair without the bearer not refused")
	}
	// A full inventory refuses the shelf search.
	full, _ := newTestPlayer("bearFull")
	full.SetLocation(game.Location{X: 1633, Y: 3808, Z: 0})
	for i := 0; i < 28; i++ {
		p81Give(full, 1000+i, 1)
	}
	shelf := &plugins.ObjectInteractionEvent{
		Player: full, Location: game.Location{X: 1633, Y: 3808, Z: 0}}
	if !quest.searchBookshelf(shelf) {
		t.Fatal("full-inventory shelf search not claimed")
	}
	env.processTicks(2)
	if p81Has(full, bysSoulJourneyID, 1) {
		t.Fatal("book given into a full inventory")
	}
}

package quests

// Phase 137 worker A tests: A Ruff Situation, Elemental
// Workshop II and Spirits of the Elid registered directly
// with prerequisite stubs.

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p137aEnv struct {
	rt      *runtime
	hub     *plugins.Hub
	tasks   *game.TaskManager
	ruff    *aRuffSituation
	ew2     *elementalWorkshopII
	spirits *spiritsOfTheElid
}

func newP137aEnv(t *testing.T) *p137aEnv {
	t.Helper()
	env := &p137aEnv{rt: newRuntime(), tasks: game.NewTaskManager()}
	env.rt.tasks = env.tasks
	plugin := plugins.Plugin{
		Name: "Phase137WorkerAQuests",
		Register: func(api *plugins.Api) {
			env.rt.api = api
			env.rt.emit = api.EmitCustomEvent
			env.rt.registerWidgets(api)
			for _, key := range []string{
				"gertrudes_cat", "elemental_workshop_i", "a_tail_of_two_cats",
			} {
				env.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(10),
				})
			}
			env.ruff = registerARuffSituation(env.rt, api)
			env.ew2 = registerElementalWorkshopII(env.rt, api)
			env.spirits = registerSpiritsOfTheElid(env.rt, api)
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					req.Handled = true
				}
			})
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

func (env *p137aEnv) processTicks(cycles int) {
	for cycle := int64(1); cycle <= int64(cycles); cycle++ {
		env.tasks.Process(cycle)
	}
}

func p137aSetSkill(p *game.Player, skill, level int) {
	p.Skills().SetMaxLevel(skill, level)
	p.Skills().SetCurrentLevel(skill, level, true)
}

func TestPhase137WorkerAQuestsRegistered(t *testing.T) {
	env := newP137aEnv(t)
	for key, points := range map[string]int{
		"a_ruff_situation": 1, "elemental_workshop_ii": 1, "spirits_of_the_elid": 2,
	} {
		quest := env.rt.questByKey(key)
		if quest == nil {
			t.Fatalf("quest %s not registered", key)
		}
		if quest.Def().QuestPoints != points {
			t.Fatalf("%s quest points = %d, want %d", key, quest.Def().QuestPoints, points)
		}
		p, _ := newTestPlayer("p137a" + key)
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
	if len(arsDialogueMetadata) != 233 {
		t.Fatalf("ars dialogue metadata = %d entries, want 233", len(arsDialogueMetadata))
	}
	for name, want := range map[string]int{"den": 13, "cook": 44, "third": 43} {
		if len(arsRoutes[name]) != want {
			t.Fatalf("ars route %s = %d tiles, want %d", name, len(arsRoutes[name]), want)
		}
	}
}

func TestPhase137EW2StartAndMindHelm(t *testing.T) {
	env := newP137aEnv(t)
	p, _ := newTestPlayer("p137aew2")
	if ew2WireStage(ew2StageMindBar) != 10 || ew2WireStage(ew2StageComplete) != 11 {
		t.Fatalf("wire stage mapping wrong: 11->%d 12->%d",
			ew2WireStage(ew2StageMindBar), ew2WireStage(ew2StageComplete))
	}
	env.ew2.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: ew2TranscriptNPC, Hook: ew2StartHook,
	})
	if env.ew2.stage(p) != ew2StageStarted || !p81Has(p, ew2BeatenBook, 1) || !p81Has(p, ew2Scroll, 1) {
		t.Fatalf("after start hook stage=%d book=%v scroll=%v",
			env.ew2.stage(p), p81Has(p, ew2BeatenBook, 1), p81Has(p, ew2Scroll, 1))
	}
	env.ew2.readBeatenBook(p)
	env.ew2.readScroll(p)
	if env.ew2.stage(p) != ew2StageScrollRead {
		t.Fatalf("stage after scroll = %d, want %d", env.ew2.stage(p), ew2StageScrollRead)
	}
	// Crate map: four distinct crate indices, stable once packed.
	crates := env.ew2.crateMap(p)
	seen := map[int]bool{}
	for _, idx := range crates {
		if seen[idx] {
			t.Fatalf("crate map has duplicate index %d: %v", idx, crates)
		}
		seen[idx] = true
	}
	if env.ew2.crateMap(p) != crates {
		t.Fatalf("crate map not stable: %v then %v", crates, env.ew2.crateMap(p))
	}
	// Extractor drains 20 Magic and yields the mind bar.
	p137aSetSkill(p, game.SkillMagic, 33)
	env.ew2.setMindState(p, 1)
	env.ew2.operateExtractor(p)
	if got := p.Skills().CurrentLevel(game.SkillMagic); got != 13 {
		t.Fatalf("magic after extractor = %d, want 13", got)
	}
	env.ew2.takeMindBar(p)
	if env.ew2.stage(p) < ew2StageMindBar || !p81Has(p, ew2PrimedMindBar, 1) {
		t.Fatalf("after mind bar stage=%d bar=%v", env.ew2.stage(p), p81Has(p, ew2PrimedMindBar, 1))
	}
	p137aSetSkill(p, game.SkillSmithing, ew2MindSmithLevel)
	p81Give(p, ew2Hammer, 1)
	env.ew2.makeMindHelm(p)
	if !env.ew2.quest.IsComplete(p) || !p81Has(p, ew2MindHelmet, 1) {
		t.Fatalf("mind helm: complete=%v helm=%v stage=%d",
			env.ew2.quest.IsComplete(p), p81Has(p, ew2MindHelmet, 1), env.ew2.stage(p))
	}
}

func TestPhase137SpiritsStartTradeComplete(t *testing.T) {
	env := newP137aEnv(t)
	p, session := newTestPlayer("p137asote")
	hook := &game.NpcDialogueHookEvent{Player: p, NPCID: soteAwusahNPC, Hook: soteStartHook}
	env.spirits.handleStartHook(hook)
	if env.spirits.quest.GetStage(p) != 0 {
		t.Fatalf("stage without skills = %d, want 0", env.spirits.quest.GetStage(p))
	}
	if !session.hasMessage("You need a Thieving level of at least 37 to start this quest.") {
		t.Fatalf("missing skill message, got %v", session.messages)
	}
	p137aSetSkill(p, game.SkillThieving, 37)
	p137aSetSkill(p, game.SkillMining, 37)
	p137aSetSkill(p, game.SkillRanged, 37)
	p137aSetSkill(p, game.SkillMagic, 33)
	env.spirits.handleStartHook(hook)
	if env.spirits.quest.GetStage(p) != soteStageStarted {
		t.Fatalf("stage after start = %d, want %d", env.spirits.quest.GetStage(p), soteStageStarted)
	}
	choice := env.spirits.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: soteAwusahNPC})
	if choice == nil || choice.Variant == "" {
		t.Fatalf("Awusah variant = %+v, want a variant", choice)
	}
	// Sole trade at the deal stage, then completion.
	env.spirits.quest.SetStage(p, soteStageGenieDeal)
	p81Give(p, soteSoleItem, 1)
	env.spirits.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: soteGenieNPC, StepID: "CqbO1I",
	})
	if env.spirits.quest.GetStage(p) != soteStageStatuette ||
		!p81Has(p, soteStatuetteItem, 1) || p81Has(p, soteSoleItem, 1) {
		t.Fatalf("after trade stage=%d statuette=%v sole=%v",
			env.spirits.quest.GetStage(p), p81Has(p, soteStatuetteItem, 1), p81Has(p, soteSoleItem, 1))
	}
	env.spirits.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: soteAwusahNPC, StepID: "G39MGw",
	})
	if !env.spirits.quest.IsComplete(p) {
		t.Fatalf("spirits not complete, stage=%d", env.spirits.quest.GetStage(p))
	}
	if choice := env.spirits.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: soteAwusahNPC,
	}); choice != nil {
		t.Fatalf("complete Awusah variant = %+v, want nil", choice)
	}
}

func TestPhase137SpiritsGolemDoorAndChannel(t *testing.T) {
	env := newP137aEnv(t)
	p, _ := newTestPlayer("p137asotegolem")
	p137aSetSkill(p, game.SkillThieving, 37)
	env.spirits.quest.SetStage(p, soteStageDungeon)
	room := soteRoomByDoor(10420) // white / thieving
	if room == nil {
		t.Fatal("white room not found")
	}
	before := p.Location()
	env.spirits.openGolemDoor(p, room)
	if p.Location() != before {
		t.Fatalf("golem door moved player before golem defeated: %v -> %v", before, p.Location())
	}
	if env.spirits.trackedGolems[soteGolemKeyFor(p, room)] == nil {
		t.Fatal("golem not spawned/tracked")
	}
	env.spirits.clearChannel(p, room)
	if env.spirits.hasBit(p, room.channelBit) {
		t.Fatal("channel cleared before golem defeated")
	}
	env.spirits.setBit(p, room.golemBit)
	p81Move(p, room.approach)
	env.spirits.openGolemDoor(p, room)
	if p.Location() != room.inside {
		t.Fatalf("after golem bit location = %v, want inside %v", p.Location(), room.inside)
	}
	env.spirits.clearChannel(p, room)
	if !env.spirits.hasBit(p, room.channelBit) {
		t.Fatal("channel bit not set after clear")
	}
}

func TestPhase137RuffStartConditionsCraft(t *testing.T) {
	env := newP137aEnv(t)
	p, _ := newTestPlayer("p137aars")
	hook := &game.NpcDialogueHookEvent{Player: p, NPCID: arsTaliaNPC, Hook: arsStartHook}
	env.ruff.handleStartHook(hook)
	if env.ruff.quest.GetStage(p) != 0 {
		t.Fatalf("stage without crafting = %d, want 0", env.ruff.quest.GetStage(p))
	}
	pages := []plugins.NpcDialoguePage{{Page: arsPage}}
	cond := func(step string) *bool {
		return env.ruff.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, Pages: pages},
			StepID:             step,
		})
	}
	if got := cond("L94gv4"); got == nil || !*got {
		t.Fatalf("requirements-not-met condition = %v, want true", got)
	}
	p137aSetSkill(p, game.SkillCrafting, arsCraftingRequirement)
	if got := cond("HETyUu"); got == nil || !*got {
		t.Fatalf("requirements-met condition = %v, want true", got)
	}
	if got := env.ruff.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p},
		StepID:             "HETyUu",
	}); got != nil {
		t.Fatalf("off-page condition = %v, want nil", *got)
	}
	env.ruff.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: arsTaliaNPC, Option: "No.",
	})
	if !p81Flag(p, arsTaliaOfferedAttr) {
		t.Fatal("talia-offered not set by No. choice")
	}
	env.ruff.handleStartHook(hook)
	if env.ruff.quest.GetStage(p) != arsStageAccepted {
		t.Fatalf("stage after start = %d, want %d", env.ruff.quest.GetStage(p), arsStageAccepted)
	}
	// Stuffed dog craft at stage 60.
	env.ruff.quest.SetStage(p, arsStageStuffedDog)
	for _, id := range []int{arsGrainItem, arsFurItem, arsNeedleItem, arsThreadItem} {
		p81Give(p, id, 1)
	}
	event := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: arsGrainItem, UsedWithItemID: arsFurItem,
	}
	env.ruff.handleItemOnItem(event)
	if !event.Handled {
		t.Fatal("grain+fur not handled")
	}
	env.ruff.craftStuffedDog(p, arsFurItem)
	if !p81Has(p, arsStuffedDogItem, 1) || env.ruff.quest.GetStage(p) != arsStageCrafted {
		t.Fatalf("craft: dog=%v stage=%d", p81Has(p, arsStuffedDogItem, 1), env.ruff.quest.GetStage(p))
	}
	if !p81Has(p, arsNeedleItem, 1) || !p81Has(p, arsThreadItem, 1) {
		t.Fatal("needle/thread should be kept after craft")
	}
}

func TestPhase137RuffDenInspectAndOutlaws(t *testing.T) {
	env := newP137aEnv(t)
	p, _ := newTestPlayer("p137aarsden")
	env.ruff.quest.SetStage(p, arsStageDog)
	event := &plugins.ObjectInteractionEvent{Player: p}
	if !env.ruff.inspectDenObject(event, arsBitNewspaper) || !event.Handled {
		t.Fatal("newspaper inspect not claimed")
	}
	env.processTicks(6)
	if arsInspectedMask(p)&arsBitNewspaper == 0 {
		t.Fatalf("inspected mask = %d, newspaper bit missing", arsInspectedMask(p))
	}
	// Outlaw deaths: both kills open the rescue scene.
	env.ruff.quest.SetStage(p, arsStageOutlaws)
	env.ruff.syncNpcs(p)
	for _, key := range []string{"outlaw-23", "outlaw-22"} {
		npc := env.ruff.trackedMap(p)[key]
		if npc == nil {
			t.Fatalf("%s not spawned", key)
		}
		env.ruff.handleNpcDeath(&plugins.NpcDeathEvent{NPC: npc, NpcID: npc.ID})
	}
	if arsOutlawsKilledMask(p) != arsAllOutlaws {
		t.Fatalf("outlaws mask = %d, want %d", arsOutlawsKilledMask(p), arsAllOutlaws)
	}
	if env.ruff.quest.GetStage(p) != arsStageRescue || env.ruff.scenes[p] == nil {
		t.Fatalf("after outlaws stage=%d scene=%v",
			env.ruff.quest.GetStage(p), env.ruff.scenes[p] != nil)
	}
	env.ruff.cleanupScene(p, true)
	env.processTicks(2)
}

package quests

// Recipe for Disaster tests: registered directly with
// prerequisite stubs (production registration is wired
// in quests.go), following the Desert Treasure II
// pattern.

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

var rfdPrereqKeys = []string{
	"cooks_assistant", "fishing_contest", "goblin_diplomacy",
	"big_chompy_bird_hunting", "biohazard", "demon_slayer",
	"murder_mystery", "nature_spirit", "witchs_house",
	"gertrudes_cat", "shadow_of_the_storm", "monkey_madness_i",
	"desert_treasure_i", "horror_from_the_deep",
	"beneath_cursed_sands", "legends_quest",
	// Kharazi access (Sir Amik).
	"family_crest", "heroes_quest", "lost_city", "merlins_crystal",
	"shield_of_arrav", "dragon_slayer_i", "shilo_village",
	"jungle_potion", "druidic_ritual", "underground_pass",
	"plague_city", "waterfall_quest",
}

type rfdEnv struct {
	rt      *runtime
	hub     *plugins.Hub
	tasks   *game.TaskManager
	quest   *recipeForDisaster
	starts  []*game.StartNamedRequest
	spawned []*game.NPC
	lampReq *xpreward.OpenRequest
	cycle   int64
}

func newRFDEnv(t *testing.T) *rfdEnv {
	t.Helper()
	env := &rfdEnv{rt: newRuntime(), tasks: game.NewTaskManager()}
	env.rt.tasks = env.tasks
	plugin := plugins.Plugin{
		Name: "RecipeForDisasterTest",
		Register: func(api *plugins.Api) {
			env.rt.api = api
			env.rt.emit = api.EmitCustomEvent
			env.rt.registerWidgets(api)
			for _, key := range rfdPrereqKeys {
				env.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(10),
				})
			}
			env.quest = registerRecipeForDisaster(env.rt, api)
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					env.starts = append(env.starts, req)
					req.Handled = true
				}
			})
			api.OnCustomEvent("xpreward:open", func(payload any) {
				if req, ok := payload.(*xpreward.OpenRequest); ok {
					env.lampReq = req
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
		env.spawned = append(env.spawned, npc)
		return npc
	})
	env.hub.SetNpcRemover(func(npc *game.NPC) bool {
		npc.SetRegistered(false)
		return true
	})
	env.hub.SetObjectManager(harnessObjectManager{h: &harness{}})
	env.hub.Load()
	return env
}

func (env *rfdEnv) tick(n int) {
	for i := 0; i < n; i++ {
		env.cycle++
		env.tasks.Process(env.cycle)
	}
}

func (env *rfdEnv) complete(p *game.Player, keys ...string) {
	for _, key := range keys {
		env.rt.questByKey(key).SetStage(p, 10)
	}
}

func (env *rfdEnv) completeAllPrereqs(p *game.Player) {
	env.complete(p, rfdPrereqKeys...)
	// Legends' Quest only needs stage 5 for Kharazi access.
	env.rt.questByKey("legends_quest").SetStage(p, 5)
}

func rfdPages(pages ...string) []plugins.NpcDialoguePage {
	out := make([]plugins.NpcDialoguePage, len(pages))
	for i, page := range pages {
		out[i] = plugins.NpcDialoguePage{Page: page}
	}
	return out
}

func TestRecipeForDisasterRegistration(t *testing.T) {
	env := newRFDEnv(t)
	def := env.quest.quest.Def()
	if def.Key != "recipe_for_disaster" || def.Name != "Recipe for Disaster" ||
		def.VarpID != 678 || !def.HasVarp || def.VarbitID != 1850 ||
		!def.HasVarbit || def.QuestPoints != 1 {
		t.Fatalf("def = %+v", def)
	}
	if *def.StartedValue != 1 || *def.CompletionValue != 5 ||
		*def.RewardItemID != rfdItemAntiqueLamp {
		t.Fatalf("started/completion/reward = %d/%d/%d",
			*def.StartedValue, *def.CompletionValue, *def.RewardItemID)
	}
	p, _ := newTestPlayer("rfdreg")
	for stage, want := range map[int]int{0: 0, 1: 1, 5: 5} {
		if got := def.VarbitValue(stage, p); got != want {
			t.Fatalf("varbit stage %d = %d, want %d", stage, got, want)
		}
	}
	// Opening wire values: 2 feast pending, 3 rescues
	// remain, 4 all freed.
	p.SetAttribute(rfdAttrFeastPending, true)
	if got := def.VarbitValue(rfdStageOpening, p); got != 2 {
		t.Fatalf("feast-pending varbit = %d, want 2", got)
	}
	p.SetAttribute(rfdAttrFeastPending, false)
	if got := def.VarbitValue(rfdStageOpening, p); got != 3 {
		t.Fatalf("rescues-remain varbit = %d, want 3", got)
	}
	p.SetAttribute(rfdAttrFlags, rfdAllRescues)
	if got := def.VarbitValue(rfdStageOpening, p); got != 4 {
		t.Fatalf("all-freed varbit = %d, want 4", got)
	}
	journal := def.BuildJournal(p, env.quest.quest, 0, nil)
	joined := strings.Join(journal, "\n")
	if !strings.Contains(joined, "Cook") ||
		!strings.Contains(joined, "10 Cooking") ||
		!strings.Contains(joined, "Cook's Assistant") {
		t.Fatalf("stage-0 journal = %v", journal)
	}
	// Feast cast ids are upstream's identifiers.
	if rfdNpcDukeHoracio != 815 || rfdNpcAwowogei2 != 3397 ||
		rfdNpcOsman4 != 3388 || rfdNpcSelim2 != 11561 ||
		rfdNpcMysterious != 6742 || rfdNpcEvilBob != 390 ||
		rfdNpcCulinar != 3400 || rfdNpcAris3 != 11891 {
		t.Fatal("feast NPC ids drifted from upstream")
	}
}

func TestRecipeForDisasterStartGating(t *testing.T) {
	env := newRFDEnv(t)
	q := env.quest
	p, _ := newTestPlayer("rfdgate")
	cook := &plugins.NpcDialogueContext{
		Player: p, NpcID: rfdNpcCook, Pages: rfdPages(rfdPage),
	}
	// No Cook's Assistant: no starting variant, and the
	// requirements condition answers false.
	if choice := q.selectVariant(cook); choice != nil {
		t.Fatalf("variant without Cook's Assistant = %+v", choice)
	}
	cond := func() *bool {
		return q.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{
				Player: p, NpcID: rfdNpcCook, Pages: rfdPages(rfdPage),
			},
			Text: "Player meets the requirements",
		})
	}
	if answer := cond(); answer == nil || *answer {
		t.Fatalf("requirements answer = %v, want false", answer)
	}
	env.complete(p, "cooks_assistant")
	if choice := q.selectVariant(cook); choice == nil ||
		choice.Page != rfdPage || choice.Variant != "starting-out" {
		t.Fatalf("starting variant = %+v", choice)
	}
	// Still gated on 10 Cooking.
	if answer := cond(); answer == nil || *answer {
		t.Fatalf("requirements answer at 1 Cooking = %v, want false", answer)
	}
	p.Skills().SetLevel(game.SkillCooking, 10)
	if answer := cond(); answer == nil || !*answer {
		t.Fatalf("requirements answer at 10 Cooking = %v, want true", answer)
	}
	// The start hook only fires for the Cook's hook.
	q.handleHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: rfdNpcAris, Hook: rfdStartHook,
	})
	q.handleHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: rfdNpcCook, Hook: "quest:other:start",
	})
	if q.stage(p) != 0 {
		t.Fatalf("stage after wrong hooks = %d", q.stage(p))
	}
	q.handleHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: rfdNpcCook, Hook: rfdStartHook,
	})
	if q.stage(p) != rfdStageStarted ||
		p.Inventory().GetAmount(rfdItemCoins) != 100 {
		t.Fatalf("start: stage %d coins %d", q.stage(p),
			p.Inventory().GetAmount(rfdItemCoins))
	}
	q.handleHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: rfdNpcCook, Hook: rfdStartHook,
	})
	if p.Inventory().GetAmount(rfdItemCoins) != 100 {
		t.Fatal("start hook paid out twice")
	}
}

func TestRecipeForDisasterOpeningAndFeast(t *testing.T) {
	env := newRFDEnv(t)
	q := env.quest
	p, session := newTestPlayer("rfdopen")
	env.complete(p, "cooks_assistant")
	p.Skills().SetLevel(game.SkillCooking, 10)
	q.handleHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: rfdNpcCook, Hook: rfdStartHook,
	})
	cook := &plugins.NpcDialogueContext{
		Player: p, NpcID: rfdNpcCook, Pages: rfdPages(rfdPage),
	}
	if choice := q.selectVariant(cook); choice == nil ||
		choice.Variant != "d-j-vu-talking-to-the-cook-without-all-of-the-ingredients" {
		t.Fatalf("without-ingredients variant = %+v", choice)
	}
	ingredients := []int{
		rfdItemEyeOfNewt, rfdItemGreenmansAle,
		rfdItemRottenTomato, rfdItemDirtyBlast,
	}
	// Hand-in refuses while an ingredient is missing.
	for _, id := range ingredients[:3] {
		p.Inventory().Adds(id, 1)
	}
	q.handleAction(p81Action(p, rfdNpcCook, "5j7eiW"))
	if q.stage(p) != rfdStageStarted {
		t.Fatalf("stage after partial hand-in = %d", q.stage(p))
	}
	p.Inventory().Adds(rfdItemDirtyBlast, 1)
	if choice := q.selectVariant(cook); choice == nil ||
		choice.Variant != "d-j-vu-talking-to-the-cook-with-all-of-the-ingredients" {
		t.Fatalf("with-ingredients variant = %+v", choice)
	}
	points := p81Attr(p, questPointsAttribute)
	q.handleAction(p81Action(p, rfdNpcCook, "5j7eiW"))
	if q.stage(p) != rfdStageOpening ||
		!p81Flag(p, rfdAttrFeastPending) {
		t.Fatalf("opening: stage %d feastPending %v",
			q.stage(p), p81Flag(p, rfdAttrFeastPending))
	}
	for _, id := range ingredients {
		if p81Has(p, id, 1) {
			t.Fatalf("ingredient %d not consumed", id)
		}
	}
	if got := p81Attr(p, questPointsAttribute); got != points+1 {
		t.Fatalf("quest points = %d, want %d", got, points+1)
	}
	if session.varbitStat[rfdMainVarbit] != 2 {
		t.Fatalf("main varbit = %d, want 2", session.varbitStat[rfdMainVarbit])
	}

	// Entering the dining room starts the feast with
	// upstream's cast (Duke Horacio 815, not 741).
	p.SetLocation(game.Location{X: 3214, Y: 3221, Z: 0})
	q.diningDoor(&doors.DoorToggleEvent{Player: p, ObjectID: rfdObjLargeDoor41})
	feast := q.feasts[p]
	if feast == nil {
		t.Fatal("feast did not start")
	}
	if duke := feast.cast["Duke Horacio"]; duke == nil ||
		duke.ID != rfdNpcDukeHoracio {
		t.Fatalf("feast Duke = %v", duke)
	}
	if awo := feast.cast["Awowogei"]; awo == nil || awo.ID != rfdNpcAwowogei2 {
		t.Fatalf("feast Awowogei = %v", awo)
	}
	if spy := feast.cast["Osman"]; spy == nil || spy.ID != rfdNpcOsman4 {
		t.Fatalf("feast Osman = %v", spy)
	}
	env.tick(2)
	if len(env.starts) == 0 {
		t.Fatal("feast transcript never started")
	}
	start := env.starts[len(env.starts)-1]
	if start.NPCID != rfdNpcDukeHoracio || start.VariantPage != rfdPage ||
		start.Variant != rfdFeastVariant {
		t.Fatalf("feast start = npc %d page %q variant %q",
			start.NPCID, start.VariantPage, start.Variant)
	}
	// The Osman/Selim speaker resolves to the spy cast.
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: rfdNpcDukeHoracio,
		Step: definition.DialogueStep{Speaker: "Osman/Selim"},
	}
	q.feastLine(line)
	if line.SpeakerName == nil || *line.SpeakerName != "Osman" ||
		line.SpeakerID == nil ||
		*line.SpeakerID != feast.cast["Osman"].Index {
		t.Fatalf("spy line speaker = %v/%v", line.SpeakerName, line.SpeakerID)
	}
	// The final feast step finishes into the council room.
	action := p81Action(p, rfdNpcDukeHoracio, "Fx3emi")
	if !q.feastAction(action) {
		t.Fatal("feast finish step not handled")
	}
	env.tick(2)
	if p81Flag(p, rfdAttrFeastPending) ||
		!p81Flag(p, rfdAttrFeastSeen) || q.feasts[p] != nil {
		t.Fatal("feast did not finish cleanly")
	}
	if p.Location() != rfdCouncilEntry {
		t.Fatalf("after feast at %v, want %v", p.Location(), rfdCouncilEntry)
	}
	if len(q.council[p]) == 0 {
		t.Fatal("council not spawned after feast")
	}
	if session.varbitStat[rfdMainVarbit] != 3 {
		t.Fatalf("main varbit after feast = %d, want 3",
			session.varbitStat[rfdMainVarbit])
	}
}

func TestRecipeForDisasterRescueProgress(t *testing.T) {
	env := newRFDEnv(t)
	q := env.quest
	p, session := newTestPlayer("rfdrescue")
	q.quest.SetStage(p, rfdStageOpening)
	p.SetAttribute(rfdAttrFeastSeen, true)
	p.SetLocation(rfdCouncilEntry)

	// Every rescue is gated before its requirements.
	for _, rescue := range rfdRescues {
		if q.rescueRequirement(p, rescue.flag) {
			t.Fatalf("%s ungated", rescue.name)
		}
		if rfdRescueRequirementText(rescue.flag) == "" {
			t.Fatalf("%s has no requirement text", rescue.name)
		}
	}
	talk := &plugins.NpcInteractionEvent{
		Player: p, NpcID: rfdNpcMountainDwarf, Action: "Talk-to",
	}
	if !q.talkCouncil(talk) ||
		!session.hasMessage("You need to complete Fishing Contest before helping the Mountain Dwarf.") {
		t.Fatalf("dwarf gate messages = %v", session.messages)
	}
	// Dish in hand but requirement unmet: still refused.
	p.Inventory().Adds(rfdItemRockCakeCool, 1)
	q.rescueByItem(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: rfdNpcMountainDwarf, ItemID: rfdItemRockCakeCool,
	})
	if q.hasFlag(p, 1) {
		t.Fatal("dwarf freed without Fishing Contest")
	}
	env.completeAllPrereqs(p)
	p.Skills().SetLevel(game.SkillCooking, 70)
	p.Skills().SetLevel(game.SkillAgility, 48)
	p.Skills().SetLevel(game.SkillFiremaking, 20)
	p.SetAttribute(questPointsAttribute, 107)
	for _, rescue := range rfdRescues {
		if !q.rescueRequirement(p, rescue.flag) {
			t.Fatalf("%s still gated with requirements met", rescue.name)
		}
	}
	if !q.talkCouncil(talk) ||
		!session.hasMessage("Use the prepared item on the Mountain Dwarf to free them.") {
		t.Fatalf("dwarf dish hint messages = %v", session.messages)
	}
	cookingXP := p.Skills().Experience(game.SkillCooking)
	slayerXP := p.Skills().Experience(game.SkillSlayer)
	points := p81Attr(p, questPointsAttribute)
	q.rescueByItem(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: rfdNpcMountainDwarf, ItemID: rfdItemRockCakeCool,
	})
	if !q.hasFlag(p, 1) || p81Has(p, rfdItemRockCakeCool, 1) {
		t.Fatal("dwarf not freed / dish not consumed")
	}
	if got := p81Attr(p, questPointsAttribute); got != points+1 {
		t.Fatalf("quest points = %d, want %d", got, points+1)
	}
	if got := p.Skills().Experience(game.SkillCooking) - cookingXP; got != 1000 {
		t.Fatalf("cooking XP = %v, want 1000", got)
	}
	if got := p.Skills().Experience(game.SkillSlayer) - slayerXP; got != 1000 {
		t.Fatalf("slayer XP = %v, want 1000", got)
	}
	if session.varbitStat[1892] != 60 {
		t.Fatalf("dwarf varbit = %d, want 60", session.varbitStat[1892])
	}
	if !session.hasMessage("You have freed the Mountain Dwarf.") {
		t.Fatalf("freed messages = %v", session.messages)
	}
	// A second dish does not double-award.
	p.Inventory().Adds(rfdItemRockCakeCool, 1)
	q.rescueByItem(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: rfdNpcMountainDwarf, ItemID: rfdItemRockCakeCool,
	})
	if got := p81Attr(p, questPointsAttribute); got != points+1 {
		t.Fatal("dwarf rescue awarded twice")
	}
}

func TestRecipeForDisasterCompletionAndRewards(t *testing.T) {
	env := newRFDEnv(t)
	q := env.quest
	p, session := newTestPlayer("rfdfinale")
	env.completeAllPrereqs(p)
	q.quest.SetStage(p, rfdStageOpening)
	p.SetAttribute(rfdAttrFeastSeen, true)
	p.SetLocation(rfdCouncilEntry)
	p.Skills().SetLevel(game.SkillCooking, 70)
	p.Skills().SetLevel(game.SkillAgility, 48)
	p.Skills().SetLevel(game.SkillFiremaking, 20)
	p.SetAttribute(questPointsAttribute, 166)
	// Dave needs his recipe found and the matching stew;
	// Awowogei needs monkey speech.
	rfdSetDoses(p, rfdAttrDaveRecipe, [4]int{1, 2, 3, 1})
	rfdSetDoses(p, rfdAttrDaveStew, [4]int{1, 2, 3, 1})
	p.SetAttribute(rfdAttrDaveState, 4)
	p.Inventory().Adds(rfdMspeakAmulets[0], 1)
	for _, rescue := range rfdRescues {
		p.Inventory().Adds(rescue.item, 1)
		q.rescueByItem(&plugins.PluginItemOnNpcEvent{
			Player: p, NpcID: rescue.ids[0], ItemID: rescue.item,
		})
		if !q.hasFlag(p, rescue.flag) {
			t.Fatalf("%s not freed (messages %v)", rescue.name, session.messages)
		}
	}
	if q.flags(p) != rfdAllRescues {
		t.Fatalf("flags = %d, want %d", q.flags(p), rfdAllRescues)
	}
	if got := q.mainQuestValue(q.stage(p), p); got != 4 {
		t.Fatalf("main value all freed = %d, want 4", got)
	}
	// Finale still needs 175 quest points.
	if q.canBeginFinale(p) {
		t.Fatal("finale open below 175 quest points")
	}
	p.SetAttribute(questPointsAttribute, 175)
	if !q.canBeginFinale(p) {
		t.Fatal("finale closed with requirements met")
	}
	choice := q.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: rfdNpcAris2,
		Pages: rfdPages(rfdFinalPage),
	})
	if choice == nil || choice.Variant != "starting-off" {
		t.Fatalf("Aris finale variant = %+v", choice)
	}
	q.handleAction(p81Action(p, rfdNpcAris2, "D4lnhQ"))
	if q.finaleWave(p) != -1 {
		t.Fatalf("finale checkpoint = %d, want -1", q.finaleWave(p))
	}
	// Portal entry spawns wave 1 at once.
	p.SetLocation(rfdEntryPortalTile)
	portal := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: rfdObjPortal,
		HasOption: true, Option: "Enter",
		Location: rfdEntryPortalTile,
	}
	if !q.finalePortal(portal) || p.Location() != rfdFinalRoom {
		t.Fatalf("portal entry: at %v", p.Location())
	}
	if q.finaleWave(p) != 1 || q.finales[p] == nil ||
		q.finales[p].npc == nil || q.finales[p].npc.ID != rfdNpcAgrithNaNa {
		t.Fatalf("wave 1 finale = %+v", q.finales[p])
	}
	// Six waves; the Mother (wave 5) dies under a colour id.
	for wave := 1; wave <= 6; wave++ {
		finale := q.finales[p]
		if finale == nil || finale.wave != wave {
			t.Fatalf("wave = %+v, want %d", finale, wave)
		}
		deathID := rfdFinalWaves[wave-1]
		if wave == 5 {
			deathID = rfdMotherColours[2].id
		}
		q.finaleDeath(&plugins.NpcDeathEvent{
			NPC: finale.npc, NpcID: deathID, Killer: p,
		})
	}
	if !p81Flag(p, rfdAttrCulinarDone) || q.finaleWave(p) != 0 {
		t.Fatal("Culinaromancer not marked defeated")
	}
	start := env.starts[len(env.starts)-1]
	if start.Variant != "facing-the-culinaromancer-fighting-the-culinaromancer" {
		t.Fatalf("final variant = %q", start.Variant)
	}
	points := p81Attr(p, questPointsAttribute)
	q.handleAction(p81Action(p, rfdNpcAris, "ILo79M"))
	if !q.quest.IsComplete(p) || q.stage(p) != rfdStageComplete {
		t.Fatalf("stage after finale = %d", q.stage(p))
	}
	if got := p81Attr(p, questPointsAttribute); got != points+1 {
		t.Fatalf("quest points = %d, want %d", got, points+1)
	}
	if !p81Has(p, rfdItemAntiqueLamp, 1) {
		t.Fatal("antique lamp reward missing")
	}
	if p.Location() != rfdEntryPortalTile {
		t.Fatalf("after completion at %v", p.Location())
	}
	// The lamp opens the XP reward at level 50+.
	slot := -1
	for i := 0; i < 28; i++ {
		if p.Inventory().ItemAt(i).ID() == rfdItemAntiqueLamp {
			slot = i
		}
	}
	if slot < 0 || !q.rubLamp(&plugins.PluginItemActionEvent{
		Player: p, ItemID: rfdItemAntiqueLamp, Slot: slot, Option: "Rub",
	}) {
		t.Fatal("lamp rub refused")
	}
	if env.lampReq == nil || env.lampReq.MinLevel != 50 {
		t.Fatalf("lamp request = %+v", env.lampReq)
	}
	p.Skills().SetLevel(game.SkillCooking, 50)
	before := p.Skills().Experience(game.SkillCooking)
	message := env.lampReq.OnConfirm(game.SkillCooking, "Cooking")
	if message == nil || !strings.Contains(*message, "20,000") {
		t.Fatalf("lamp confirm message = %v", message)
	}
	if got := p.Skills().Experience(game.SkillCooking) - before; got != 20000 {
		t.Fatalf("lamp XP = %v, want 20000", got)
	}
	if p81Has(p, rfdItemAntiqueLamp, 1) {
		t.Fatal("lamp not consumed")
	}
}

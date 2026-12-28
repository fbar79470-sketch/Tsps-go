// Phase 165 worker-C tests: The Path of Glouphrie, Death
// on the Isle and The Giant Dwarf, registered directly on
// a fresh runtime (quests.go wiring is the coordinator's).
package quests

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p165cHarness struct {
	rt     *runtime
	pog    *pathOfGlouphrie
	doti   *deathOnTheIsle
	gdwarf *giantDwarf
	starts []*game.StartNamedRequest
}

func newP165cHarness(t *testing.T) *p165cHarness {
	t.Helper()
	h := &p165cHarness{rt: newRuntime()}
	questsPlugin := plugins.Plugin{
		Name: "P165cQuests",
		Register: func(api *plugins.Api) {
			h.rt.api = api
			h.rt.emit = api.EmitCustomEvent
			for _, key := range []string{
				"the_eyes_of_glouphrie", "waterfall_quest",
				"tree_gnome_village", "children_of_the_sun",
				"between_a_rock", "the_knights_sword",
				"the_fremennik_isles",
			} {
				h.rt.registerQuest(api, QuestDef{Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(100)})
			}
			h.pog = registerPathOfGlouphrie(h.rt, api)
			h.doti = registerDeathOnTheIsle(h.rt, api)
			h.gdwarf = registerGiantDwarf(h.rt, api)
		},
	}
	playback := plugins.Plugin{
		Name: "P165cPlayback",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					h.starts = append(h.starts, req)
					req.Handled = true
				}
			})
		},
	}
	hub := plugins.NewHub([]plugins.Plugin{questsPlugin, playback},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	hub.SetTaskManager(game.NewTaskManager())
	hub.Load()
	return h
}

func p165cLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

func p165cComplete(h *p165cHarness, p *game.Player, keys ...string) {
	for _, key := range keys {
		h.rt.questByKey(key).SetStage(p, 100)
	}
}

func TestPhase165cRegistration(t *testing.T) {
	h := newP165cHarness(t)
	for key, want := range map[string]struct{ started, complete, points int }{
		"the_path_of_glouphrie": {2, 50, 2},
		"death_on_the_isle":     {2, 50, 2},
		"giant_dwarf":           {5, 50, 2},
	} {
		quest := h.rt.questByKey(key)
		if quest == nil {
			t.Fatalf("%s not registered", key)
		}
		if quest.Def().StartedValue == nil || *quest.Def().StartedValue != want.started ||
			quest.Def().CompletionValue == nil || *quest.Def().CompletionValue != want.complete ||
			quest.Def().QuestPoints != want.points {
			t.Fatalf("%s def = %+v", key, quest.Def())
		}
	}
	// Giant Dwarf key/stage attribute match forgettabletale.go.
	if stageAttribute("giant_dwarf") != ftaleGiantStage {
		t.Fatalf("giant dwarf stage attr = %q, want %q",
			stageAttribute("giant_dwarf"), ftaleGiantStage)
	}
	if gdwarfCompanyAttr != ftaleCompanyAttr {
		t.Fatalf("company attr = %q, want %q", gdwarfCompanyAttr, ftaleCompanyAttr)
	}
}

func TestPhase165cPathOfGlouphrieFlow(t *testing.T) {
	h := newP165cHarness(t)
	p, _ := newTestPlayer("pogflow")
	q := h.pog

	// Start gate fails closed without prerequisites/skills.
	q.handleHook(&game.NpcDialogueHookEvent{Player: p, NPCID: pogBolren, Hook: pogStartHook})
	if q.stageOf(p) != 0 {
		t.Fatalf("started without requirements: stage=%d", q.stageOf(p))
	}
	if got := q.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: pogBolren}); got != nil {
		t.Fatalf("bolren variant without requirements = %v", got)
	}
	p165cComplete(h, p, "the_eyes_of_glouphrie", "waterfall_quest", "tree_gnome_village")
	p165cLevel(p, game.SkillStrength, 60)
	p165cLevel(p, game.SkillSlayer, 56)
	p165cLevel(p, game.SkillThieving, 56)
	p165cLevel(p, game.SkillRanged, 47)
	p165cLevel(p, game.SkillAgility, 45)
	q.handleHook(&game.NpcDialogueHookEvent{Player: p, NPCID: pogBolren, Hook: pogStartHook})
	if q.stageOf(p) != pogStageStarted {
		t.Fatalf("start stage = %d", q.stageOf(p))
	}
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: pogBolren,
		Text: "Did you have a look down in the caves?"})
	if q.stageOf(p) != pogStageGolrie {
		t.Fatalf("golrie stage = %d", q.stageOf(p))
	}
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: pogGolrie,
		Option: "I need your help with a device"})
	if q.stageOf(p) != pogStageStoreroom {
		t.Fatalf("storeroom stage = %d", q.stageOf(p))
	}
	// Chest gate: monolith pushes required first.
	chest := &plugins.ObjectInteractionEvent{Player: p, ObjectID: pogWoodChest,
		Location: game.Location{X: 2791, Y: 4249, Z: 0}}
	if !q.handleChest(chest) || p81Has(p, 9597, 1) {
		t.Fatal("chest should refuse before monolith pushes")
	}
	for i := 0; i < 6; i++ {
		q.handleMonolith(&plugins.NpcInteractionEvent{Player: p, NpcID: pogBigMono})
	}
	if q.stageOf(p) != pogStageMonoDone || q.monolithPushes(p) != 6 {
		t.Fatalf("monolith stage=%d pushes=%d", q.stageOf(p), q.monolithPushes(p))
	}
	q.handleChest(chest)
	if !p81Has(p, 9597, 1) {
		t.Fatal("first chest loot missing")
	}
	// Diary chapters in order, then chime -> machine ready.
	for chapter := 0; chapter < 3; chapter++ {
		q.readDiaryChapter(p, chapter)
	}
	if q.stageOf(p) != pogStageDiary {
		t.Fatalf("diary stage = %d", q.stageOf(p))
	}
	p.Inventory().Adds(pogChimeSeed, 1)
	q.makeChime(p)
	if q.stageOf(p) != pogStageChime || !p81Has(p, pogChime, 1) {
		t.Fatalf("chime stage=%d has=%v", q.stageOf(p), p81Has(p, pogChime, 1))
	}
	// Machine: solve with discs matching the rolled targets.
	st := q.machineState(p)
	need := []int{st.target1}
	for a := 1; a < st.target2; a++ {
		if pogDiscByValue(a) != 0 && pogDiscByValue(st.target2-a) != 0 {
			need = append(need, a, st.target2-a)
			break
		}
	}
	if len(need) != 3 {
		t.Fatalf("unsolvable machine targets %d/%d", st.target1, st.target2)
	}
	for _, value := range need {
		id := pogDiscByValue(value)
		p.Inventory().Adds(id, 1)
		q.insertDisc(p, id)
	}
	q.submitMachine(p)
	if q.stageOf(p) != pogStageMachine {
		t.Fatalf("machine stage = %d", q.stageOf(p))
	}
	// Evil creature death, Longramble, tree, birds, final.
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: pogEvil})
	if q.stageOf(p) != pogStageKilled {
		t.Fatalf("killed stage = %d", q.stageOf(p))
	}
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: pogBolren,
		Text: "Thank you for dealing with that creature."})
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: pogGianne,
		Option: "I need your help finding a certain gnome"})
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: pogLongramble,
		Text: "Mr Longramble, I presume?"})
	if q.stageOf(p) != pogStageLongMet {
		t.Fatalf("longramble stage = %d", q.stageOf(p))
	}
	p.Inventory().Adds(pogToadsLegs, 1)
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "fVX5us"})
	if q.stageOf(p) != pogStageTraded || p81Has(p, pogToadsLegs, 1) {
		t.Fatalf("trade stage=%d", q.stageOf(p))
	}
	for i := 0; i < 3; i++ {
		q.handleTreeTalk(&plugins.ObjectInteractionEvent{Player: p, ObjectID: pogDyingTree})
	}
	if q.stageOf(p) != pogStageTreeReady {
		t.Fatalf("tree stage = %d", q.stageOf(p))
	}
	q.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p,
		ObjectID: pogDyingTree, ItemID: pogChime})
	if q.stageOf(p) != pogStageTreeChime {
		t.Fatalf("healed stage = %d", q.stageOf(p))
	}
	q.handleTreeTalk(&plugins.ObjectInteractionEvent{Player: p, ObjectID: pogHealthyTree})
	q.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: pogSewerEntry})
	if q.stageOf(p) != pogStageSewer {
		t.Fatalf("sewer stage = %d", q.stageOf(p))
	}
	q.enterWarpedDepths(p)
	for _, id := range pogBirdIDs {
		q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: id})
	}
	if q.stageOf(p) != pogStageBirds {
		t.Fatalf("birds stage = %d", q.stageOf(p))
	}
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "05g2kM"})
	if q.stageOf(p) != pogStageFinal || p.Location() != pogHazelmereTile {
		t.Fatalf("final stage=%d loc=%v", q.stageOf(p), p.Location())
	}
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "Lv5xyo"})
	if !q.quest.IsComplete(p) {
		t.Fatal("quest should be complete")
	}
	for _, id := range pogLampIDs {
		if !p81Has(p, id, 1) {
			t.Fatalf("lamp %d missing", id)
		}
	}
	// Lamp XP.
	before := p.Skills().Experience(game.SkillStrength)
	if !q.handleLamp(&plugins.PluginItemActionEvent{Player: p, ItemID: pogLampIDs[0]}) {
		t.Fatal("lamp action not handled")
	}
	if p.Skills().Experience(game.SkillStrength) <= before || p81Has(p, pogLampIDs[0], 1) {
		t.Fatal("lamp should grant XP and be consumed")
	}
	if journal := q.buildJournal(p, q.quest, q.stageOf(p), nil); !strings.Contains(
		strings.Join(journal, "\n"), "QUEST COMPLETE") {
		t.Fatalf("journal = %v", journal)
	}
}

func TestPhase165cDeathOnTheIsleFlow(t *testing.T) {
	h := newP165cHarness(t)
	p, _ := newTestPlayer("dotiflow")
	q := h.doti

	q.handleHook(&game.NpcDialogueHookEvent{Player: p, NPCID: dotiPatzi, Hook: dotiStartHook})
	if q.stageOf(p) != 0 {
		t.Fatal("started without requirements")
	}
	p165cComplete(h, p, "children_of_the_sun")
	p165cLevel(p, game.SkillThieving, 34)
	p165cLevel(p, game.SkillAgility, 32)
	q.handleHook(&game.NpcDialogueHookEvent{Player: p, NPCID: dotiPatzi, Hook: dotiStartHook})
	if q.stageOf(p) != dotiStageStarted {
		t.Fatalf("start stage = %d", q.stageOf(p))
	}
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: dotiPatzi,
		Text: "Right... I guess I'm off to find a uniform then."})
	if q.stageOf(p) != 4 {
		t.Fatalf("uniform hunt stage = %d", q.stageOf(p))
	}
	// Wardrobe uniform, Adala inside, ready, enter (gear swap).
	q.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dotiObjWardrobe})
	if !p81Has(p, dotiUniformTop, 1) || !p81Has(p, dotiUniformBottom, 1) {
		t.Fatal("uniform not stolen")
	}
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "VOULZt"})
	if q.stageOf(p) != dotiStageAdalaIn {
		t.Fatalf("adala stage = %d", q.stageOf(p))
	}
	q.quest.SetStage(p, dotiStageWorn)
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: dotiButler,
		Text: "Right, I think that covers everything. Are you ready to enter?"})
	if q.stageOf(p) != dotiStageReady {
		t.Fatalf("ready stage = %d", q.stageOf(p))
	}
	p.Inventory().Adds(995, 100)
	q.enterVilla(p)
	if q.stageOf(p) != dotiStageEntered || !q.wearingUniform(p) || p81Has(p, 995, 1) {
		t.Fatalf("enter: stage=%d uniform=%v coins=%v",
			q.stageOf(p), q.wearingUniform(p), p81Has(p, 995, 1))
	}
	q.leaveVilla(p)
	if !p81Has(p, 995, 100) || q.wearingUniform(p) {
		t.Fatal("leave should restore own gear")
	}
	q.enterVilla(p)
	// Meet guests, wine, cellar, body, arrest, interrogate.
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: dotiPatzi,
		Text: "No, no. I think you're doing more than enough right now, thank you."})
	for _, id := range []int{dotiConst, dotiCozyac, dotiXocotla, dotiPavo} {
		q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: id, Text: "Hello."})
	}
	if !q.allMet(p) {
		t.Fatal("guests should be met")
	}
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: dotiPatzi,
		Text: "Alright, one glass of wine coming right up."})
	if q.stageOf(p) != dotiStageWineReq {
		t.Fatalf("wine request stage = %d", q.stageOf(p))
	}
	q.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dotiObjCellar})
	if q.stageOf(p) != dotiStageWine {
		t.Fatalf("cellar stage = %d", q.stageOf(p))
	}
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "wNdlW9"})
	if q.stageOf(p) != dotiStageBody {
		t.Fatalf("body stage = %d", q.stageOf(p))
	}
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "GTGWOB"})
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: dotiHutza, Text: "Stradius..."})
	if q.stageOf(p) != dotiStageInterrog {
		t.Fatalf("interrogated stage = %d", q.stageOf(p))
	}
	for _, id := range []int{dotiObjJug, dotiObjPottery, dotiObjStorage, dotiObjBox, dotiObjStool} {
		q.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: id})
	}
	q.handleNpc(&plugins.NpcInteractionEvent{Player: p, NpcID: dotiLivius,
		Action: "Inspect", Actions: []string{"Inspect"}})
	if q.stageOf(p) != dotiStageCellar || !q.allClues(p) {
		t.Fatalf("clues stage=%d all=%v", q.stageOf(p), q.allClues(p))
	}
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: dotiHutza,
		Text: "What if they hired someone to do it for them?"})
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: dotiStradius, Text: "Hutza!"})
	if q.stageOf(p) != dotiStagePickpock {
		t.Fatalf("pickpocket stage = %d", q.stageOf(p))
	}
	// Evidence: pickpocket actions + inspect, hand in.
	for _, step := range []string{"5z2Lhi", "SsD2Fw", "Adb65_", "XXxTM6"} {
		q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: step})
	}
	for _, id := range dotiEvidence {
		q.handleItemAction(&plugins.PluginItemActionEvent{
			Player: p, ItemID: id, Option: "Inspect"})
	}
	if !q.allEvidence(p) || !q.holdsEvidence(p) {
		t.Fatal("evidence incomplete")
	}
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "JwtSTS"})
	if q.holdsEvidence(p) || !q.flag(p, "given") {
		t.Fatal("evidence should be handed in")
	}
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: dotiHutza,
		Text: "Alright, player, just let us know when you want everyone gathered"})
	if q.stageOf(p) != dotiStageEvidence {
		t.Fatalf("evidence stage = %d", q.stageOf(p))
	}
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "saoG_F"})
	if q.stageOf(p) != dotiStageAccuse {
		t.Fatalf("accusation stage = %d", q.stageOf(p))
	}
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: dotiAdala,
		Text: "Murder! What a ridiculous assertion! I may be a thief, but I'd never kill someone!"})
	q.startAdalaFight(p)
	q.finishFight(p, dotiFightWon)
	if q.stageOf(p) != 32 {
		t.Fatalf("fight stage = %d", q.stageOf(p))
	}
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "k5CJTB"})
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "QJgNYI"})
	if q.stageOf(p) != dotiStageAccDone {
		t.Fatalf("accusation done stage = %d", q.stageOf(p))
	}
	// Theatre/backstage.
	q.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: dotiObjRocks1})
	if q.stageOf(p) != dotiStageTheatre {
		t.Fatalf("theatre stage = %d", q.stageOf(p))
	}
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: dotiHutza, Text: "Go ahead."})
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: dotiHutza, Text: "Okay, I'll get to it."})
	for _, step := range []string{"BpumsX", "SAM47H", "nSxoFv"} {
		q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: step})
	}
	for _, text := range []string{
		"I don't think so. I suppose I do get quite engrossed in my work sometimes, so it's not impossible. But I'm sure I'd have spotted someone going up the stairs...",
		"Ah, that was a gift from Constantinius. We were having a bit of a rat problem, so he gave us the poison to deal with them.",
		"Interesting...",
		"This is an old villa. Apparently it once played a role in some smuggling operations a long time ago. I could see them having a few secrets to help them with that.",
	} {
		q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: dotiCostumer, Text: text})
	}
	if q.stageOf(p) != dotiStageBackstage {
		t.Fatalf("backstage stage = %d", q.stageOf(p))
	}
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: dotiHutza,
		Text: "Well then we'll have to just speed things along a bit. I'm going out there!"})
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "lPk2UZ"})
	if q.stageOf(p) != dotiStageOnStage || !p81Has(p, dotiPropSword, 1) {
		t.Fatalf("on stage = %d sword=%v", q.stageOf(p), p81Has(p, dotiPropSword, 1))
	}
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: dotiNaiatli,
		Text: "Argh! You're stronger than I thought... I need to regroup!"})
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "wdaiPu"})
	if q.stageOf(p) != dotiStageClosed {
		t.Fatalf("closed stage = %d", q.stageOf(p))
	}
	thievingBefore := p.Skills().Experience(game.SkillThieving)
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: dotiPatzi,
		Text: "You win some and you lose some I guess. All the best, player!"})
	if !q.quest.IsComplete(p) {
		t.Fatal("quest should be complete")
	}
	if p.Skills().Experience(game.SkillThieving) <= thievingBefore {
		t.Fatal("reward XP not granted")
	}
}

func TestPhase165cGiantDwarfFlow(t *testing.T) {
	h := newP165cHarness(t)
	p, session := newTestPlayer("gdwarfflow")
	q := h.gdwarf

	// Start gate: skills + standard spellbook.
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: gdwarfBoatmanMines, Option: "Yes."})
	if q.stageOf(p) != 0 || !session.hasMessage(
		"You need 12 Crafting, 16 Firemaking, 33 Magic, 14 Thieving to start The Giant Dwarf.") {
		t.Fatalf("start gate stage=%d messages=%v", q.stageOf(p), session.messages)
	}
	p165cLevel(p, game.SkillCrafting, 12)
	p165cLevel(p, game.SkillFiremaking, 16)
	p165cLevel(p, game.SkillMagic, 33)
	p165cLevel(p, game.SkillThieving, 14)
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: gdwarfBoatmanMines, Option: "Yes."})
	if q.stageOf(p) != gdwarfStageStarted {
		t.Fatalf("started stage = %d", q.stageOf(p))
	}
	// Forgettable Tale prerequisite reads this stage.
	if !h.rt.questByKey("giant_dwarf").IsStarted(p) ||
		h.rt.questByKey("giant_dwarf").IsComplete(p) {
		t.Fatal("giant_dwarf started/complete thresholds wrong")
	}
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: gdwarfVeldaban,
		Option: "Yes, I will do this."})
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: gdwarfBlasidar,
		Option: "Yes, I will do this."})
	if q.stageOf(p) != gdwarfStageItems {
		t.Fatalf("items stage = %d", q.stageOf(p))
	}
	// Clothes chain: book -> machine -> pay.
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: gdwarfVermundi,
		Option: "Yes, I'm looking for some special clothes."})
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "3nitJs"})
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "pJyVnt"})
	p.Inventory().Adds(gdwarfCoal, 1)
	p.Inventory().Adds(gdwarfLogs, 1)
	p.Inventory().Adds(gdwarfTinderbox, 1)
	q.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p,
		ObjectID: gdwarfMachineObj, ItemID: gdwarfCoal})
	if p81Attr(p, gdwarfMachineAttr) != gdwarfMachineLoad {
		t.Fatal("machine not loaded")
	}
	q.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p,
		ObjectID: gdwarfMachineObj, ItemID: gdwarfTinderbox})
	if p81Attr(p, gdwarfMachineAttr) != gdwarfMachineLit {
		t.Fatal("machine not lit")
	}
	p.Inventory().Adds(gdwarfCoins, 200)
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "xcf363"})
	if !p81Has(p, gdwarfClothes, 1) {
		t.Fatal("clothes not received")
	}
	// Boots: Saro, both boots, pair.
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: gdwarfSaro,
		Option: "Yes, I'm looking for a pair of special boots."})
	p.Inventory().Adds(gdwarfLeftBoot, 1)
	p.Inventory().Adds(gdwarfRightBoot, 1)
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "TtgU-I"})
	if !p81Has(p, gdwarfBoots, 1) {
		t.Fatal("exquisite boots not received")
	}
	// Axe: Santiri line, sapphires, Thurgo repair with iron bar.
	q.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: gdwarfSantiri,
		Text: "I will entrust you with King Alvis' battleaxe."})
	if !p81Has(p, gdwarfAxe, 1) {
		t.Fatal("axe not received")
	}
	p.Inventory().Adds(gdwarfSapphire, 3)
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p,
		UsedItemID: gdwarfSapphire, UsedWithItemID: gdwarfAxe})
	if !p81Has(p, gdwarfAxeSapph, 1) {
		t.Fatal("sapphires not set")
	}
	p.Inventory().Adds(gdwarfIronBar, 1)
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "zNGGt4"})
	if !p81Has(p, gdwarfAxeRestored, 1) {
		t.Fatal("axe not restored")
	}
	// Riki hand-ins -> consortium stage via Blasidar action.
	if got := q.rikiItemVariant(p); !strings.Contains(got, "with-all-items") {
		t.Fatalf("riki variant = %q", got)
	}
	for _, step := range []string{"n9xSMg", "LnIhkv", "JeBfp-"} {
		q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: step})
	}
	if q.modelState(p) != gdwarfModelAll {
		t.Fatalf("model state = %d", q.modelState(p))
	}
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "hd3pA-"})
	if q.stageOf(p) != gdwarfStageConsortium {
		t.Fatalf("consortium stage = %d", q.stageOf(p))
	}
	// Consortium: ore tasks to 100 points, join, promise.
	secretary := gdwarfCompanies[0].secretary
	for q.points(p, secretary) < 100 {
		q.ensurePendingTask(p, "ore")
		task := q.pendingTask(p)
		if task == nil {
			t.Fatal("no pending task")
		}
		q.promoteTask(p, secretary)
		p.Inventory().Adds(task.itemID, task.amount)
		q.completeTask(p, "ore")
	}
	if q.companyID(p) != 1 {
		t.Fatalf("company = %d", q.companyID(p))
	}
	q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p,
		NPCID:  gdwarfCompanies[0].director,
		Option: "I'd like to officially join your company."})
	if !q.flag(p, gdwarfJoinedAttr) {
		t.Fatal("not joined")
	}
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "hp1hc7"})
	if q.stageOf(p) != gdwarfStageVeldaban {
		t.Fatalf("veldaban stage = %d", q.stageOf(p))
	}
	miningBefore := p.Skills().Experience(game.SkillMining)
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "IZ752f"})
	if !q.quest.IsComplete(p) || !p81Has(p, gdwarfMeetingNotes, 1) {
		t.Fatal("quest should complete with meeting notes")
	}
	if p.Skills().Experience(game.SkillMining) <= miningBefore {
		t.Fatal("reward XP not granted")
	}
	// Now Forgettable Tale's prerequisite gate passes.
	if !k132aQuestComplete(h.rt, p, "giant_dwarf") {
		t.Fatal("giant_dwarf should read complete for Forgettable Tale")
	}
}

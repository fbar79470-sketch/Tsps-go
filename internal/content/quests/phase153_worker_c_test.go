package quests

// Phase 153 worker C tests: Animal Magnetism, The
// Writing's on the Wall and Shades of Mort'ton registered
// directly with prerequisite stubs.

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p153cEnv struct {
	rt       *runtime
	hub      *plugins.Hub
	tasks    *game.TaskManager
	anma     *animalMagnetism
	wotw     *writingsOnTheWall
	som      *shadesOfMortton
	requests []*game.StartNamedRequest
}

func newP153cEnv(t *testing.T) *p153cEnv {
	t.Helper()
	env := &p153cEnv{rt: newRuntime(), tasks: game.NewTaskManager()}
	env.rt.tasks = env.tasks
	env.rt.npcName = func(id int, p *game.Player) string { return "" }
	plugin := plugins.Plugin{
		Name: "Phase153WorkerCQuests",
		Register: func(api *plugins.Api) {
			env.rt.api = api
			env.rt.emit = api.EmitCustomEvent
			env.rt.registerWidgets(api)
			for _, key := range []string{
				"the_restless_ghost", "ernest_the_chicken",
				"priest_in_peril", "ghosts_ahoy", "dragon_slayer_ii",
			} {
				env.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(10),
				})
			}
			env.anma = registerAnimalMagnetism(env.rt, api)
			env.wotw = registerWritingsOnTheWall(env.rt, api)
			env.som = registerShadesOfMortton(env.rt, api)
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					req.Handled = true
					env.requests = append(env.requests, req)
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

func (env *p153cEnv) completeStub(p *game.Player, key string) {
	env.rt.questByKey(key).SetStage(p, 10)
}

func TestPhase153CRegistered(t *testing.T) {
	env := newP153cEnv(t)
	for key, points := range map[string]int{
		"animal_magnetism":     1,
		"writings_on_the_wall": 1,
		"shades_of_mortton":    3,
	} {
		quest := env.rt.questByKey(key)
		if quest == nil {
			t.Fatalf("quest %s not registered", key)
		}
		if quest.Def().QuestPoints != points {
			t.Fatalf("%s quest points = %d, want %d", key, quest.Def().QuestPoints, points)
		}
	}
	if def := env.anma.quest.Def(); !def.HasVarp || def.VarpID != 939 ||
		!def.HasVarbit || def.VarbitID != 3185 {
		t.Fatalf("animal magnetism varp/varbit = %+v", def)
	}
	if def := env.wotw.quest.Def(); !def.HasVarbit || def.VarbitID != 16800 {
		t.Fatalf("writings varbit = %+v", def)
	}
	if def := env.som.quest.Def(); !def.HasVarp || def.VarpID != 339 {
		t.Fatalf("shades varp = %+v", def)
	}
}

func TestPhase153CJournals(t *testing.T) {
	env := newP153cEnv(t)
	p, _ := newTestPlayer("p153cjournal")
	for _, key := range []string{
		"animal_magnetism", "writings_on_the_wall", "shades_of_mortton",
	} {
		quest := env.rt.questByKey(key)
		if lines := quest.Def().BuildJournal(p, quest, 0, nil); len(lines) == 0 {
			t.Fatalf("%s stage 0 journal empty", key)
		}
		done := quest.Def().completionValue()
		found := false
		for _, line := range quest.Def().BuildJournal(p, quest, done, nil) {
			if strings.Contains(line, "QUEST COMPLETE") {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s complete journal lacks banner", key)
		}
	}
}

func TestAnimalMagnetismFlow(t *testing.T) {
	env := newP153cEnv(t)
	p, _ := newTestPlayer("p153canma")
	a := env.anma

	if got := a.avaVariant(p, 0); got != "starting-out-talking-to-ava" {
		t.Fatalf("ava stage 0 variant = %q", got)
	}
	// Requirements gate the start choice.
	a.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: anmaAvaNPC,
		Option: "I would be happy to make your home a better place.",
	})
	if stage := a.quest.GetStage(p); stage != 0 {
		t.Fatalf("stage after unmet start = %d, want 0", stage)
	}
	for _, key := range []string{
		"the_restless_ghost", "ernest_the_chicken", "priest_in_peril",
	} {
		env.completeStub(p, key)
	}
	p.Skills().SetMaxLevel(game.SkillSlayer, 18)
	p.Skills().SetMaxLevel(game.SkillCrafting, 19)
	p.Skills().SetMaxLevel(game.SkillRanged, 30)
	p.Skills().SetMaxLevel(game.SkillWoodcutting, 35)
	a.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: anmaAvaNPC,
		Option: "I would be happy to make your home a better place.",
	})
	if stage := a.quest.GetStage(p); stage != anmaStageStarted {
		t.Fatalf("stage after start = %d, want %d", stage, anmaStageStarted)
	}

	// Malcolm chicken purchase: 10 ecto-tokens each.
	a.quest.SetStage(p, anmaStageChickens)
	p81Give(p, anmaEctoTokenItem, 25)
	a.buyUndeadChickens(p, 2)
	if got := p81Count(p, anmaUndeadChickenItem); got != 2 {
		t.Fatalf("undead chickens = %d, want 2", got)
	}
	if got := p81Count(p, anmaEctoTokenItem); got != 5 {
		t.Fatalf("ecto-tokens left = %d, want 5", got)
	}

	// Turael axe blessing consumes axe + symbol.
	a.quest.SetStage(p, anmaStageTuraelAxe)
	p81Give(p, anmaMithrilAxeItem, 1)
	p81Give(p, anmaHolySymbolItem, 1)
	a.handleConditionChosen(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: anmaTuraelNPC, StepID: anmaCondAxeSymbol,
	})
	if !p81Has(p, anmaBlessedAxeItem, 1) {
		t.Fatal("blessed axe not given")
	}
	if stage := a.quest.GetStage(p); stage != anmaStageTwigs {
		t.Fatalf("stage after blessing = %d, want %d", stage, anmaStageTwigs)
	}

	// Devices: attractor costs 999 coins.
	a.quest.SetStage(p, anmaStageComplete)
	p81Give(p, anmaCoinsItem, 999)
	a.openDevices(p)
	p.SetInterfaceId(anmaDevicesInterface)
	a.buyDevices(p, anmaDeviceRows[0], 1)
	if !p81Has(p, anmaAttractorItem, 1) {
		t.Fatal("attractor not bought")
	}
	if got := p81Count(p, anmaCoinsItem); got != 0 {
		t.Fatalf("coins left = %d, want 0", got)
	}
}

func TestWritingsOnTheWallFlow(t *testing.T) {
	env := newP153cEnv(t)
	p, session := newTestPlayer("p153cwotw")
	w := env.wotw

	if w.meetsRequirements(p) {
		t.Fatal("requirements met with no levels")
	}
	p.Skills().SetMaxLevel(game.SkillAgility, 22)
	p.Skills().SetMaxLevel(game.SkillThieving, 20)
	if !w.meetsRequirements(p) {
		t.Fatal("requirements not met at 22/20")
	}
	// startQuest's stage set rides the dialogue action
	// step; drive the stage directly here.
	w.setStage(p, wotwStageStarted)
	w.setStage(p, wotwStagePermitted)
	// Land's End evidence advances to report at 8.
	for _, flag := range wotwLandsEndEvidence {
		w.setFlag(p, flag, 2)
	}
	if stage := w.quest.GetStage(p); stage != wotwStageReport {
		t.Fatalf("stage after evidence = %d, want %d", stage, wotwStageReport)
	}
	if session.varbitStat[16801] != 2 {
		t.Fatalf("letter varbit = %d, want 2", session.varbitStat[16801])
	}
	// Hosidius clues advance 16 -> 20.
	w.setStage(p, wotwStageBasement)
	for _, flag := range wotwHosidiusClues {
		w.setFlag(p, flag, 2)
	}
	if stage := w.quest.GetStage(p); stage != wotwStageClues {
		t.Fatalf("stage after hosidius clues = %d, want %d", stage, wotwStageClues)
	}
	// Jensen clues advance 26 -> 30; Shayzien 36 -> 40.
	w.setStage(p, wotwStageEscaped)
	for _, flag := range wotwJensenClues {
		w.setFlag(p, flag)
	}
	if stage := w.quest.GetStage(p); stage != wotwStageJensenDone {
		t.Fatalf("stage after jensen clues = %d", stage)
	}
	w.setStage(p, wotwStageShayzien)
	for _, flag := range wotwShayzienClues {
		w.setFlag(p, flag)
	}
	if stage := w.quest.GetStage(p); stage != wotwStageShayzienDone {
		t.Fatalf("stage after shayzien clues = %d", stage)
	}
	// Head inspect gives Bernard's letter once.
	w.setStage(p, wotwStageBasement)
	p.SetAttribute(wotwFlagsAttribute, map[string]any{"hosidiusHead": 1})
	p81Give(p, wotwHumanHeadItem, 1)
	if !w.inspectHead(&plugins.PluginItemActionEvent{
		Player: p, ItemID: wotwHumanHeadItem,
	}) {
		t.Fatal("inspect head not handled")
	}
	if !p81Has(p, wotwBernardsLetter, 1) {
		t.Fatal("Bernard's letter not given")
	}
	// Amulet purchase post-quest.
	w.setStage(p, wotwStageComplete)
	p81Give(p, wotwCoinsItem, 1500)
	w.payAmulet(p)
	if !p81Has(p, wotwAmuletOfSightItem, 1) {
		t.Fatal("amulet of sight not bought")
	}
}

func TestShadesOfMorttonFlow(t *testing.T) {
	env := newP153cEnv(t)
	p, session := newTestPlayer("p153csom")
	s := env.som

	// Start requirements: skills + Priest in Peril.
	s.startHook(p)
	if stage := s.quest.GetStage(p); stage != 0 {
		t.Fatalf("stage after unmet start = %d", stage)
	}
	env.completeStub(p, "priest_in_peril")
	p.Skills().SetMaxLevel(game.SkillCrafting, 20)
	p.Skills().SetMaxLevel(game.SkillHerblore, 15)
	p.Skills().SetMaxLevel(game.SkillFiremaking, 5)
	s.startHook(p)
	if stage := s.quest.GetStage(p); stage != somStageReadDiary {
		t.Fatalf("stage after start = %d", stage)
	}

	// Serum 207 making advances to 10.
	p.Skills().SetCurrentLevel(game.SkillHerblore, 15, false)
	p81Give(p, somAshesItem, 1)
	p81Give(p, somTarrominUnfItem, 1)
	ashesSlot := p.Inventory().GetSlotForItemID(somAshesItem)
	vialSlot := p.Inventory().GetSlotForItemID(somTarrominUnfItem)
	if !s.makeSerumOnce(p, ashesSlot, vialSlot) {
		t.Fatal("serum not made")
	}
	if !p81Has(p, 3410, 1) {
		t.Fatal("serum 207 (3) not in inventory")
	}
	if stage := s.quest.GetStage(p); stage != somStageMadeSerum {
		t.Fatalf("stage after serum = %d", stage)
	}

	// Five shade kills advance 15 -> 40.
	s.quest.SetStage(p, somStageKillShades)
	for i := 0; i < 5; i++ {
		s.onNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: 1277})
	}
	if stage := s.quest.GetStage(p); stage != somStageKilled5 {
		t.Fatalf("stage after kills = %d, want %d", stage, somStageKilled5)
	}

	// Remains hand-ins via dialogue actions.
	for i := 0; i < 5; i++ {
		p81Give(p, somRemainsItems[0], 1)
	}
	s.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "yUgA1J"})
	if stage := s.quest.GetStage(p); stage != somStageToRazmire {
		t.Fatalf("stage after Razmire remains = %d", stage)
	}
	s.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "tSotiE"})
	if stage := s.quest.GetStage(p); stage != somStageToUlsquire {
		t.Fatalf("stage after Ulsquire remains = %d", stage)
	}

	// Temple: resources top-up, repair, sanctify, pyre logs.
	s.quest.SetStage(p, somStageTemple)
	p.Skills().SetCurrentLevel(game.SkillCrafting, 99, false)
	p81Give(p, somHammer, 1)
	p81Give(p, somLimestoneBrick, 2)
	p81Give(p, somPlank, 2)
	p81Give(p, somSwampPaste, 10)
	s.topUpResources(p)
	if got := s.resourcesOf(p); got != 10 {
		t.Fatalf("resources = %d, want 10", got)
	}
	s.setTempleRepaired(99)
	s.setSanctity(p, 500)
	s.quest.SetStage(p, somStageRebuild)
	if !s.repairAttempt(p, somAltarTile) {
		t.Fatal("repair attempt stopped")
	}
	s.checkAltarUnlock(p)
	if s.templeRepaired == 100 && s.quest.GetStage(p) != somStageCanLight {
		t.Fatalf("altar not unlocked at stage %d", s.quest.GetStage(p))
	}
	if session.varpState[somRepairedVarp] != s.templeRepaired {
		t.Fatalf("repaired varp = %d, want %d",
			session.varpState[somRepairedVarp], s.templeRepaired)
	}

	// Sanctify oil + serum, then pyre logs.
	s.quest.SetStage(p, somStageCanLight)
	s.altarRestored, s.altarLit = true, true
	s.setSanctity(p, 1000)
	p81Give(p, 3422, 1) // olive oil (4)
	p81Give(p, 3408, 1) // serum 207 (4)
	if got := s.sanctifyOilOnce(p); got != 1 {
		t.Fatalf("sanctify oil = %d", got)
	}
	if !p81Has(p, 3430, 1) {
		t.Fatal("sacred oil (4) not given")
	}
	if stage := s.quest.GetStage(p); stage != somStageSacredOil {
		t.Fatalf("stage after sacred oil = %d", stage)
	}
	if got := s.sanctifySerumOnce(p); got != 1 {
		t.Fatalf("sanctify serum = %d", got)
	}
	if !p81Has(p, 3416, 1) {
		t.Fatal("serum 208 (4) not given")
	}
	p81Give(p, 1511, 1) // logs
	s.pyreLogsItemOnItem(&plugins.PluginItemOnItemEvent{
		Player:     p,
		UsedItemID: 3430, UsedItemSlot: p.Inventory().GetSlotForItemID(3430),
		UsedWithItemID: 1511, UsedWithItemSlot: p.Inventory().GetSlotForItemID(1511),
	})
	if !p81Has(p, 3438, 1) {
		t.Fatal("pyre logs not made")
	}
	if stage := s.quest.GetStage(p); stage != somStagePyreLogs {
		t.Fatalf("stage after pyre logs = %d", stage)
	}

	// Pyre seam: events advance 70 -> 75 -> 80, completion
	// via the Ulsquire dialogue action.
	s.onPyreLogs(map[string]any{"player": p})
	if stage := s.quest.GetStage(p); stage != somStageLogsOnPyre {
		t.Fatalf("stage after pyre-logs event = %d", stage)
	}
	s.onCremated(map[string]any{"player": p})
	if stage := s.quest.GetStage(p); stage != somStageLitPyre {
		t.Fatalf("stage after cremated event = %d", stage)
	}
	s.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "LyXCwi"})
	if stage := s.quest.GetStage(p); stage != somStageComplete {
		t.Fatalf("stage after completion = %d", stage)
	}
}

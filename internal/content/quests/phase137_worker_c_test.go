package quests

// Phase 137 worker C tests: Ethically Acquired
// Antiquities, Making Friends with My Arm and Making
// History registered directly with prerequisite stubs.

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p137cEnv struct {
	rt       *runtime
	hub      *plugins.Hub
	tasks    *game.TaskManager
	eaa      *ethicallyAcquiredAntiquities
	mfwma    *makingFriendsWithMyArm
	mh       *makingHistory
	requests []*game.StartNamedRequest
}

func newP137cEnv(t *testing.T) *p137cEnv {
	t.Helper()
	env := &p137cEnv{rt: newRuntime(), tasks: game.NewTaskManager()}
	env.rt.tasks = env.tasks
	env.rt.npcName = func(id int, p *game.Player) string {
		switch id {
		case 7001:
			return "Trader Crewmember"
		case 7002:
			return "Citizen"
		case eaaHerminiusNPC:
			return "Curator Herminius"
		case eaaHaigNPC:
			return "Curator Haig Halen"
		}
		return ""
	}
	plugin := plugins.Plugin{
		Name: "Phase137WorkerCQuests",
		Register: func(api *plugins.Api) {
			env.rt.api = api
			env.rt.emit = api.EmitCustomEvent
			env.rt.registerWidgets(api)
			for _, key := range []string{
				"children_of_the_sun", "shield_of_arrav", "one_small_favour",
				"my_arms_big_adventure", "swan_song", "cold_war",
				"romeo_and_juliet", "priest_in_peril", "the_restless_ghost",
				"the_slug_menace",
			} {
				env.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(10),
				})
			}
			env.eaa = registerEthicallyAcquiredAntiquities(env.rt, api)
			env.mfwma = registerMakingFriendsWithMyArm(env.rt, api)
			env.mh = registerMakingHistory(env.rt, api)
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

func (env *p137cEnv) completeStub(p *game.Player, key string) {
	env.rt.questByKey(key).SetStage(p, 10)
}

func TestPhase137WorkerCRegistered(t *testing.T) {
	env := newP137cEnv(t)
	for key, points := range map[string]int{
		"ethically_acquired_antiquities": 1,
		"making_friends_with_my_arm":     2,
		"making_history":                 3,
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

func TestPhase137WorkerCJournals(t *testing.T) {
	env := newP137cEnv(t)
	p, _ := newTestPlayer("p137cjournal")
	for _, key := range []string{
		"ethically_acquired_antiquities",
		"making_friends_with_my_arm",
		"making_history",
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

func TestEthicallyAcquiredAntiquitiesFlow(t *testing.T) {
	env := newP137cEnv(t)
	p, _ := newTestPlayer("p137ceaa")
	e := env.eaa

	// Requirements: 25 Thieving + Children of the Sun +
	// Shield of Arrav.
	if answer := e.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: eaaHerminiusNPC},
		StepID:             "CAzpP4",
	}); answer == nil || !*answer {
		t.Fatal("CAzpP4 should answer true before requirements")
	}
	p.Skills().SetCurrentLevel(game.SkillThieving, 25, true)
	env.completeStub(p, "children_of_the_sun")
	env.completeStub(p, "shield_of_arrav")
	if !e.meetsRequirements(p) {
		t.Fatal("requirements should be met")
	}

	// Start hook, then Herminius intro variant.
	e.handleStartHook(&game.NpcDialogueHookEvent{Player: p, Hook: eaaStartHook})
	if stage := e.quest.GetStage(p); stage != eaaStageStarted {
		t.Fatalf("stage after start = %d, want %d", stage, eaaStageStarted)
	}
	choice := e.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: eaaHerminiusNPC})
	if choice == nil || choice.Variant != eaaVHerminiusIntro {
		t.Fatalf("Herminius variant = %+v", choice)
	}

	// Crew hands over tattered sails at stage 10.
	e.quest.SetStage(p, eaaStageCrew)
	e.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 7001, StepID: "1wx5TB",
	})
	if !p81Has(p, eaaTatteredSailsItem, 1) || e.quest.GetStage(p) != eaaStageRepair {
		t.Fatalf("sails hand-over: held=%v stage=%d",
			p81Has(p, eaaTatteredSailsItem, 1), e.quest.GetStage(p))
	}
	// Artima repairs them.
	e.repairSails(p)
	if !p81Has(p, eaaSailsItem, 1) || !e.hasFlag(p, eaaBitFixedSails) {
		t.Fatal("sails not repaired")
	}

	// Betty's notes: given at 18, read to 22.
	e.quest.SetStage(p, eaaStageBetty)
	e.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: eaaBettyNPC, StepID: "zLd3nC",
	})
	if e.quest.GetStage(p) != eaaStageReadNotes || !p81Has(p, eaaBettysNotesItem, 1) {
		t.Fatal("notes not given")
	}
	if !e.readBettyNotes(&plugins.PluginItemActionEvent{Player: p, ItemID: eaaBettysNotesItem}) {
		t.Fatal("notes read not handled")
	}
	if e.quest.GetStage(p) != eaaStageHaig {
		t.Fatalf("stage after notes = %d, want %d", e.quest.GetStage(p), eaaStageHaig)
	}

	// Pickpocket + crate search reach the confrontation.
	e.quest.SetStage(p, eaaStageStoreroom)
	if !e.pickCuratorPocket(&plugins.NpcInteractionEvent{Player: p, NpcID: eaaHaigNPC}) {
		t.Fatal("pickpocket not handled")
	}
	if !p81Has(p, eaaStoreroomKeyItem, 1) {
		t.Fatal("storeroom key not given")
	}
	e.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: eaaHaigNPC, StepID: eaaCrateSearchStep,
	})
	if e.quest.GetStage(p) != eaaStageConfront {
		t.Fatalf("stage after crate = %d, want %d", e.quest.GetStage(p), eaaStageConfront)
	}

	// Shame clamps; completion pays 5,000 coins + XP and
	// takes Betty's notes back.
	e.setShame(p, 250)
	if e.shame(p) != eaaShameMax {
		t.Fatalf("shame = %d, want clamp %d", e.shame(p), eaaShameMax)
	}
	e.quest.SetStage(p, eaaStageReturn)
	xpBefore := p.Skills().Experience(game.SkillThieving)
	e.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: eaaHerminiusNPC, StepID: eaaCompleteStep,
	})
	if !e.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := p.Inventory().GetAmount(eaaCoinsItem); got != eaaCoinsReward {
		t.Fatalf("coins = %d, want %d", got, eaaCoinsReward)
	}
	if got := p.Skills().Experience(game.SkillThieving) - xpBefore; got != 6000 {
		t.Fatalf("thieving xp = %d, want 6000", got)
	}
	if p81Has(p, eaaBettysNotesItem, 1) {
		t.Fatal("Betty's notes should be taken on completion")
	}
}

func TestMakingFriendsWithMyArmFlow(t *testing.T) {
	env := newP137cEnv(t)
	p, _ := newTestPlayer("p137cmfwma")
	m := env.mfwma

	// Skill gate messages, then requirements met.
	m.startQuest(p)
	if m.quest.GetStage(p) != 0 {
		t.Fatal("quest started without requirements")
	}
	for _, requirement := range mfwmaSkillRequirements {
		p.Skills().SetMaxLevel(requirement.skill, requirement.level)
		p.Skills().SetCurrentLevel(requirement.skill, requirement.level, true)
	}
	for _, key := range []string{
		"my_arms_big_adventure", "swan_song", "cold_war", "romeo_and_juliet",
	} {
		env.completeStub(p, key)
	}
	m.startQuest(p)
	if m.quest.GetStage(p) != mfwmaStageStarted {
		t.Fatalf("stage = %d, want %d", m.quest.GetStage(p), mfwmaStageStarted)
	}

	// Mother's four offers advance to the plan.
	m.quest.SetStage(p, mfwmaStageMother)
	for i := 0; i < 4; i++ {
		m.handleTranscriptChoice(&game.NpcDialogueChoiceEvent{
			Player: p, NPCID: 8425, Option: "offer",
		})
		// Distinct options count once each upstream (a Set).
		m.offers[p]["offer"+itoa(i)] = true
	}
	if answer := m.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: 8425},
		StepID:             "jwPI3l",
	}); answer == nil || !*answer || m.quest.GetStage(p) != mfwmaStagePlan {
		t.Fatalf("mother offers: answer=%v stage=%d", answer, m.quest.GetStage(p))
	}

	// Coffin build consumes materials and pays Construction XP.
	m.quest.SetStage(p, mfwmaStageWOMTasks)
	p81Give(p, mfwmaHammerItem, 1)
	p81Give(p, mfwmaSawItem, 1)
	p81Give(p, mfwmaMahoganyPlank, mfwmaCoffinPlanks)
	p81Give(p, mfwmaBoltOfClothItem, 1)
	xpBefore := p.Skills().Experience(game.SkillConstruction)
	m.tryBuildCoffin(p)
	if !m.coffinBuilt(p) || m.quest.GetStage(p) != mfwmaStageCoffinBuilt {
		t.Fatalf("coffin: built=%v stage=%d", m.coffinBuilt(p), m.quest.GetStage(p))
	}
	if got := p.Skills().Experience(game.SkillConstruction) - xpBefore; got != mfwmaCoffinConstrXP {
		t.Fatalf("construction xp = %d, want %d", got, mfwmaCoffinConstrXP)
	}

	// Prison cast spawns at 145 and clears at Mother's death.
	m.advanceTo(p, mfwmaStagePrison)
	if len(m.tracked[p]) == 0 {
		t.Fatal("prison cast not spawned")
	}
	m.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: mfwmaMotherBattleNPC})
	if m.quest.GetStage(p) != mfwmaStageMotherDead {
		t.Fatalf("stage after Mother = %d", m.quest.GetStage(p))
	}
	if len(m.tracked[p]) != 0 {
		t.Fatalf("tracked NPCs remain: %v", m.tracked[p])
	}

	// Completion rewards.
	m.quest.SetStage(p, mfwmaStageNotesRead)
	miningBefore := p.Skills().Experience(game.SkillMining)
	m.handleTranscriptAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: mfwmaActionQuestComplete,
	})
	if !m.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := p.Skills().Experience(game.SkillMining) - miningBefore; got != 50000 {
		t.Fatalf("mining xp = %d, want 50000", got)
	}
}

func TestMakingHistoryFlow(t *testing.T) {
	env := newP137cEnv(t)
	p, _ := newTestPlayer("p137cmh")
	m := env.mh

	// Requirements: Restless Ghost started + Priest in
	// Peril complete.
	if m.meetsRequirements(p) {
		t.Fatal("requirements met too early")
	}
	env.rt.questByKey("the_restless_ghost").SetStage(p, 1)
	env.completeStub(p, "priest_in_peril")
	if !m.meetsRequirements(p) {
		t.Fatal("requirements should be met")
	}

	// Start hook resets progress and starts.
	m.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: mhJorralNPC, Hook: mhStartHook,
	})
	if m.quest.GetStage(p) != mhStageStarted || m.canonicalProgressValue(p) != mhWireStarted {
		t.Fatalf("stage=%d wire=%d", m.quest.GetStage(p), m.canonicalProgressValue(p))
	}

	// Erin lends the key; digging at the spot plays the
	// dig detail; the message-box continue hands the chest.
	m.lendKey(p)
	if !mhHeld(p, mhEnchantedKeyItem) || m.trader(p) != mhTraderKey {
		t.Fatal("key not lent")
	}
	p.SetLocation(game.Location{X: mhDigX, Y: mhDigY, Z: 0})
	if !m.handleDig(&plugins.PluginItemActionEvent{Player: p, ItemID: 952}) {
		t.Fatal("dig not handled at the spot")
	}
	action := &game.NpcDialogueActionEvent{
		Player: p, StepID: mhDigMessageStep, Kind: "message",
	}
	m.handleAction(action)
	if action.Box == nil || action.After == nil {
		t.Fatal("dig message box not set")
	}
	action.After()
	if !mhHeld(p, mhChestItem) || m.trader(p) != mhTraderChest {
		t.Fatal("chest not handed over")
	}

	// Key on chest opens it for the journal.
	m.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: mhEnchantedKeyItem, UsedWithItemID: mhChestItem,
	})
	open := &game.NpcDialogueActionEvent{
		Player: p, StepID: mhChestOpenedStep, Kind: "message",
	}
	m.handleAction(open)
	open.After()
	if !mhHeld(p, mhJournalItem) || mhHeld(p, mhChestItem) {
		t.Fatal("journal not swapped for chest")
	}
	if m.traderWire(p) != 2 {
		t.Fatalf("trader wire = %d, want 2 (3 is never sent)", m.traderWire(p))
	}

	// Key Feel tiers.
	if answer := mhAnswerKeyCondition(&mhKeyMode{kind: "absolute", distance: 0}, "wPalrl"); answer == nil || !*answer {
		t.Fatal("absolute tier 0 should answer wPalrl")
	}
	if answer := mhAnswerKeyCondition(&mhKeyMode{kind: "relative", distance: 60, last: 40}, "gG5vHe"); answer == nil || !*answer {
		t.Fatal("relative further tier should answer gG5vHe")
	}

	// Letters move the canonical wire; completion pays out.
	m.setBit(p, mhBitFullStory)
	m.giveJorralLetter(p)
	if m.canonicalProgressValue(p) != mhWireJorralLetter {
		t.Fatalf("wire = %d, want %d", m.canonicalProgressValue(p), mhWireJorralLetter)
	}
	m.handleAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: mhReceiveKingLetterStep,
	})
	if !mhHeld(p, mhKingLetterItem) || m.canonicalProgressValue(p) != mhWireKingLetter {
		t.Fatalf("king letter: held=%v wire=%d", mhHeld(p, mhKingLetterItem), m.canonicalProgressValue(p))
	}
	coinsBefore := p.Inventory().GetAmount(mhCoinsItem)
	m.handleAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: mhCompleteStep,
	})
	if !m.quest.IsComplete(p) || m.canonicalProgressValue(p) != mhWireComplete {
		t.Fatal("quest not complete / wire not 4")
	}
	if got := p.Inventory().GetAmount(mhCoinsItem) - coinsBefore; got != 750 {
		t.Fatalf("coins = %d, want 750", got)
	}
	// Already owns Erin's key, so no second key.
	if got := p.Inventory().GetAmount(mhEnchantedKeyItem); got != 1 {
		t.Fatalf("enchanted keys = %d, want 1", got)
	}
}

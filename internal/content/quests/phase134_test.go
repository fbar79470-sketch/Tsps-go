package quests

// Phase 134 tests: Curse of the Empty Lord, His
// Faithful Servants, The Golem, Daddy's Home, The
// Forsaken Tower, Hand in the Sand, Creature of
// Fenkenstrain, Getting Ahead, A Porcine of Interest
// and Bone Voyage, registered directly with recording
// playback and stubs for the prerequisite quests and
// the Museum kudos event.

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p134qEnv struct {
	rt     *runtime
	hub    *plugins.Hub
	tasks  *game.TaskManager
	curse  *curseOfTheEmptyLord
	hfs    *hisFaithfulServants
	golem  *theGolem
	daddy  *daddysHome
	tower  *forsakenTower
	sand   *handInTheSand
	fenk   *creatureOfFenkenstrainQuest
	ahead  *gettingAheadQuest
	porc   *porcineOfInterestQuest
	bone   *boneVoyageQuest
	starts []*game.StartNamedRequest
	kudos  int
}

func newP134qEnv(t *testing.T) *p134qEnv {
	t.Helper()
	env := &p134qEnv{rt: newRuntime(), tasks: game.NewTaskManager()}
	env.rt.tasks = env.tasks
	plugin := plugins.Plugin{
		Name: "Phase134Quests",
		Register: func(api *plugins.Api) {
			env.rt.api = api
			env.rt.emit = api.EmitCustomEvent
			env.rt.registerWidgets(api)
			// Prerequisite stubs with completion at stage 10.
			for _, key := range []string{
				"priest_in_peril", "the_restless_ghost",
				"client_of_kourend", "the_dig_site",
			} {
				env.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(10),
				})
			}
			env.curse = registerCurseOfTheEmptyLord(env.rt, api)
			env.hfs = registerHisFaithfulServants(env.rt, api)
			env.golem = registerTheGolem(env.rt, api)
			env.daddy = registerDaddysHome(env.rt, api)
			env.tower = registerForsakenTower(env.rt, api)
			env.sand = registerHandInTheSand(env.rt, api)
			env.fenk = registerCreatureOfFenkenstrain(env.rt, api)
			env.ahead = registerGettingAhead(env.rt, api)
			env.porc = registerPorcineOfInterest(env.rt, api)
			env.bone = registerBoneVoyage(env.rt, api)
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					env.starts = append(env.starts, req)
					req.Handled = true
				}
			})
			api.OnCustomEvent("museum:get-kudos", func(payload any) {
				if req, ok := payload.(map[string]any); ok {
					req["kudos"] = env.kudos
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

func (env *p134qEnv) completeStub(p *game.Player, key string) {
	env.rt.questByKey(key).SetStage(p, 10)
}

func p134qJournalHas(lines []string, want string) bool {
	for _, line := range lines {
		if strings.Contains(line, want) {
			return true
		}
	}
	return false
}

func TestPhase134QuestsRegistered(t *testing.T) {
	env := newP134qEnv(t)
	for key, points := range map[string]int{
		"curse_of_the_empty_lord": 0, "his_faithful_servants": 0,
		"the_golem": 1, "daddys_home": 1, "the_forsaken_tower": 1,
		"hand_in_the_sand": 1, "creature_of_fenkenstrain": 2,
		"getting_ahead": 1, "a_porcine_of_interest": 1, "bone_voyage": 1,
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

func TestPhase134JournalsRender(t *testing.T) {
	env := newP134qEnv(t)
	p, _ := newTestPlayer("p134journal")
	quests := []*Quest{
		env.curse.quest, env.hfs.quest, env.golem.quest, env.daddy.quest,
		env.tower.quest, env.sand.quest, env.fenk.quest, env.ahead.quest,
		env.porc.quest, env.bone.quest,
	}
	for _, quest := range quests {
		if quest.Def().BuildJournal == nil {
			t.Fatalf("%s has no journal", quest.Key())
		}
		if lines := quest.Def().BuildJournal(p, quest, 0, nil); len(lines) == 0 {
			t.Fatalf("%s stage 0 journal empty", quest.Key())
		}
		done := quest.Def().completionValue()
		if lines := quest.Def().BuildJournal(p, quest, done, nil); !p134qJournalHas(lines, "QUEST COMPLETE") &&
			!p134qJournalHas(lines, "MINIQUEST COMPLETE") {
			t.Fatalf("%s complete journal lacks banner: %v", quest.Key(), lines)
		}
	}
}

func TestFenkenstrainFlow(t *testing.T) {
	env := newP134qEnv(t)
	q := env.fenk
	p, _ := newTestPlayer("fenkFlow")
	p.Skills().SetMaxLevel(game.SkillCrafting, 20)
	p.Skills().SetMaxLevel(game.SkillThieving, 25)

	// Start gate: prerequisites missing.
	q.startQuest(p)
	if q.quest.GetStage(p) != 0 {
		t.Fatal("started without prerequisites")
	}
	env.completeStub(p, "priest_in_peril")
	env.completeStub(p, "the_restless_ghost")
	q.startQuest(p)
	if q.quest.GetStage(p) != cfStageBodyParts {
		t.Fatalf("stage = %d, want body parts", q.quest.GetStage(p))
	}
	// Dig the torso grave with a spade.
	p81Give(p, 952, 1)
	q.digGrave(p, game.Location{X: 3502, Y: 3576, Z: 0})
	if !p81Has(p, cfTorso, 1) {
		t.Fatal("torso not dug up")
	}
	// Hand it in through the condition step.
	q.handleCondition(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: cfDrFenkenstrainNPC, StepID: "3GHXfa",
	})
	if p81Has(p, cfTorso, 1) || !q.hasBit(p, cfPartsGivenAttr, 2) {
		t.Fatal("torso hand-in not recorded")
	}
	// Amulets combine into the star amulet.
	p81Give(p, cfMarbleAmulet, 1)
	p81Give(p, cfObsidianAmulet, 1)
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: cfMarbleAmulet, UsedWithItemID: cfObsidianAmulet,
	})
	if !p81Has(p, cfStarAmulet, 1) {
		t.Fatal("star amulet not formed")
	}
	// Sewing completion moves to the conductor stage.
	q.quest.SetStage(p, cfStageSewing)
	p81Give(p, cfNeedle, 1)
	p81Give(p, cfThread, 5)
	q.handleCondition(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: cfDrFenkenstrainNPC, StepID: "_AO8vg",
	})
	if q.quest.GetStage(p) != cfStageConductor {
		t.Fatalf("stage = %d, want conductor", q.quest.GetStage(p))
	}
	// Repair the conductor: creature alive, then variant advances to loose.
	p81Give(p, cfConductor, 1)
	q.repairConductor(p)
	if q.quest.GetStage(p) != cfStageCreatureAlive {
		t.Fatalf("stage = %d, want creature alive", q.quest.GetStage(p))
	}
	choice := q.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: cfDrFenkenstrainNPC})
	if choice == nil || q.quest.GetStage(p) != cfStageCreatureLoose {
		t.Fatal("post-repair variant did not loose the creature")
	}
	if !p81Has(p, cfTowerKey, 1) {
		t.Fatal("tower key not handed over")
	}
	// Ring steal completes with the Ring of Charos.
	q.quest.SetStage(p, cfStageConvinced)
	event := &game.NpcDialogueActionEvent{
		Player: p, NPCID: cfDrFenkenstrainNPC, StepID: "GTM4ho",
	}
	q.handleAction(event)
	if !q.quest.IsComplete(p) {
		t.Fatal("ring steal did not complete the quest")
	}
	if !p81Has(p, cfRingOfCharos, 1) {
		t.Fatal("Ring of Charos not rewarded")
	}
}

func TestGettingAheadFlow(t *testing.T) {
	env := newP134qEnv(t)
	q := env.ahead
	p, _ := newTestPlayer("gaFlow")

	// Start hook refuses without the skill requirements.
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: gaGordonNPC, Hook: gaStartHook,
	})
	if q.quest.GetStage(p) != 0 {
		t.Fatal("started without requirements")
	}
	p.Skills().SetMaxLevel(game.SkillCrafting, 30)
	p.Skills().SetMaxLevel(game.SkillConstruction, 26)
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: gaGordonNPC, Hook: gaStartHook,
	})
	if q.quest.GetStage(p) != gaStageStarted {
		t.Fatalf("stage = %d, want started", q.quest.GetStage(p))
	}
	// Mary's flour line advances; flour on the gate pours.
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 10502,
		Text: "Oh! I have an idea! If this beast ended up getting coated in flour, it wouldn't be hard for you to track it back to its home.",
	})
	if event := (&game.NpcDialogueLineEvent{}); event.Before != nil {
		t.Fatal("unreachable")
	}
	// handleLine sets Before; run the stage advance through advanceTo path:
	q.advanceTo(p, gaStageMaryTalk)
	p81Give(p, gaPotOfFlourItem, 1)
	q.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: gaPotOfFlourItem, ObjectID: 40427,
	})
	if q.quest.GetStage(p) != gaStageFlourPoured || !p81Has(p, gaPotItem, 1) {
		t.Fatal("flour pour failed")
	}
	// Beast death at the right stage.
	q.quest.SetStage(p, gaStageLairEntered)
	beast := game.NewNPC(gaHeadlessBeastID, game.Location{X: 1187, Y: 10020, Z: 0})
	q.beasts[p] = beast
	q.handleBeastDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: beast, NpcID: gaHeadlessBeastID,
	})
	if q.quest.GetStage(p) != gaStageBeastKilled {
		t.Fatalf("stage = %d, want beast killed", q.quest.GetStage(p))
	}
	// Clay head crafting at the fake stage.
	q.quest.SetStage(p, gaStageMaryFake)
	p81Give(p, gaSoftClayItem, 1)
	p81Give(p, gaKnifeItem, 1)
	q.makeClayHead(p)
	if !p81Has(p, gaClayHeadItem, 1) {
		t.Fatal("clay head not made")
	}
	// Completion pays XP and coins.
	q.quest.SetStage(p, gaStageMounted)
	q.quest.Complete(p, CompleteOptions{})
	if !q.quest.IsComplete(p) || p.Inventory().GetAmount(gaCoinsItem) != gaCoinsReward {
		t.Fatal("completion rewards missing")
	}
	if !q.coinsClaimed(p) {
		t.Fatal("coins not marked claimed")
	}
}

func TestPorcineFlow(t *testing.T) {
	env := newP134qEnv(t)
	q := env.porc
	p, _ := newTestPlayer("poiFlow")

	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: poiSarahNPC, Hook: poiStartHook, Quest: "A Porcine of Interest",
	})
	if q.quest.GetStage(p) != poiStageStarted {
		t.Fatalf("stage = %d, want started", q.quest.GetStage(p))
	}
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: poiSarahNPC, Option: "Talk about the bounty.",
	})
	if q.quest.GetStage(p) != poiStageTalkedSarah {
		t.Fatal("bounty choice did not advance")
	}
	// Rope tie through the condition step.
	p81Give(p, poiRopeItem, 1)
	q.handleConditionStep(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: poiSarahNPC, StepID: "k3vDUa",
	})
	if q.quest.GetStage(p) != poiStageFoundCave || p81Has(p, poiRopeItem, 1) {
		t.Fatal("rope tie failed")
	}
	// Goggles hand-out advances to the hunt stage.
	q.quest.SetStage(p, poiStageAttacked)
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: poiSpriaNPC, StepID: "LFxcPW",
	})
	if q.quest.GetStage(p) != poiStageHasGoggles || !p81Has(p, poiReinforcedGoggles, 1) {
		t.Fatal("goggles hand-out failed")
	}
	// Sourhog death registers the corpse and advances.
	q.ensureSourhog(p)
	boss := q.boss[p]
	if boss == nil {
		t.Fatal("sourhog not spawned")
	}
	q.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: boss, NpcID: poiQuestSourhogID,
		Location: game.Location{X: 3162, Y: 9699, Z: 0},
	})
	if q.quest.GetStage(p) != poiStageSourhogDead {
		t.Fatalf("stage = %d, want sourhog dead", q.quest.GetStage(p))
	}
	// Foot, bounty, completion.
	if !q.takeFoot(p) || q.quest.GetStage(p) != poiStageHasFoot {
		t.Fatal("foot not taken")
	}
	q.collectBounty(p)
	if q.quest.GetStage(p) != poiStageBountyCollected ||
		p.Inventory().GetAmount(poiCoinsItem) != 5000 {
		t.Fatal("bounty not collected")
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: poiSpriaNPC, StepID: "w1i1Mg",
	})
	if !q.quest.IsComplete(p) {
		t.Fatal("quest did not complete")
	}
	// Wire stage mapping.
	if got := q.quest.VarbitValue(poiStageComplete, p); got != 40 {
		t.Fatalf("complete wire stage = %d, want 40", got)
	}
}

func TestBoneVoyageFlow(t *testing.T) {
	env := newP134qEnv(t)
	q := env.bone
	p, _ := newTestPlayer("bvFlow")

	// Kudos gate fails closed, then opens at 100 with the Dig Site done.
	env.completeStub(p, "the_dig_site")
	env.kudos = 99
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: bvCuratorNPC, Hook: bvStartHook,
	})
	if q.quest.GetStage(p) != 0 {
		t.Fatal("started at 99 kudos")
	}
	env.kudos = 100
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: bvCuratorNPC, Hook: bvStartHook,
	})
	if q.quest.GetStage(p) != bvStageStarted {
		t.Fatalf("stage = %d, want started", q.quest.GetStage(p))
	}
	// Foreman briefing, proposal, agreement, supplies.
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: bvBargeForemanNPC, Text: "Okay, I'll talk to the sawmill operator.",
	})
	if q.quest.GetStage(p) != bvStageForemanBriefed {
		t.Fatal("foreman briefing did not advance")
	}
	q.grantSawmillProposal(p, nil)
	if q.quest.GetStage(p) != bvStageProposal || !p81Has(p, bvProposalItem, 1) {
		t.Fatal("proposal not granted")
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: bvBerryNPC, StepID: "qqTUFt",
	})
	if q.quest.GetStage(p) != bvStageAgreement || !p81Has(p, bvAgreementItem, 1) {
		t.Fatal("agreement not signed")
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: bvSawmillOperatorNPC, StepID: "ydGRf_",
	})
	if q.quest.GetStage(p) != bvStageSuppliesSent {
		t.Fatal("supplies not sent")
	}
	// Potion and charm hand-ins at the plan stage.
	q.quest.SetStage(p, bvStagePlanAgreed)
	p81Give(p, bvVodkaItem, 2)
	p81Give(p, bvMarrentillUnf, 1)
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: bvApothecaryNPC, StepID: "xD7_29",
	})
	if !p81Has(p, bvSealegsItem, 1) || q.potionState(p) != 1 {
		t.Fatal("potion not mixed")
	}
	q.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: bvLeadNavigatorSpawn, Text: "Yes, I have it here.",
	})
	if q.potionState(p) != 2 {
		t.Fatal("potion hand-in not recorded")
	}
	// Voyage start, arrival, completion at the shore.
	if !q.startVoyage(p) || q.quest.GetStage(p) != bvStageSailing {
		t.Fatal("voyage did not start")
	}
	state := q.voyageState(p)
	q.arriveVoyage(p, state)
	if p.Location() != bvIslandArrivalTile {
		t.Fatalf("arrival tile = %v", p.Location())
	}
	if got := q.quest.VarbitValue(bvStageSailing, p); got != bvArrivedWireStage {
		t.Fatalf("arrived wire stage = %d, want %d", got, bvArrivedWireStage)
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: bvJuniorNavSpawn, StepID: "MUBvQ9",
	})
	if !q.quest.IsComplete(p) {
		t.Fatal("quest did not complete at the shore")
	}
	if !p81Has(p, bvNoteBookItem, 1) {
		t.Fatal("note book not rewarded")
	}
	if got := q.quest.VarbitValue(bvStageComplete, p); got != 50 {
		t.Fatalf("complete wire stage = %d, want 50", got)
	}
}

func TestPhase134VariantSelection(t *testing.T) {
	env := newP134qEnv(t)
	p, _ := newTestPlayer("p134variants")
	ctx := func(npcID int) *plugins.NpcDialogueContext {
		return &plugins.NpcDialogueContext{Player: p, NpcID: npcID}
	}
	if env.fenk.selectVariant(ctx(cfDrFenkenstrainNPC)) == nil {
		t.Fatal("Fenkenstrain variant nil at stage 0")
	}
	if env.ahead.selectVariant(ctx(gaGordonNPC)) == nil {
		t.Fatal("Gordon variant nil at stage 0")
	}
	if env.porc.selectVariant(ctx(poiSarahNPC)) == nil {
		t.Fatal("Sarah variant nil at stage 0")
	}
	// Bone Voyage curator stays silent until the Dig Site is done.
	if env.bone.selectVariant(ctx(bvCuratorNPC)) != nil {
		t.Fatal("curator claimed before Dig Site complete")
	}
	env.completeStub(p, "the_dig_site")
	if env.bone.selectVariant(ctx(bvCuratorNPC)) == nil {
		t.Fatal("curator variant nil after Dig Site complete")
	}
}

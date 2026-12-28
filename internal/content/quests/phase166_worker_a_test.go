// Phase 166 worker-A tests: Crab Quest, Land of the
// Goblins, Perilous Moons, Legends' Quest, registered
// directly on a fresh runtime (quests.go wiring is the
// coordinator's).
package quests

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p166Harness struct {
	rt      *runtime
	hub     *plugins.Hub
	crab    *crabQuest
	lotg    *landOfTheGoblins
	peril   *perilousMoons
	legends *legendsQuest
}

var p166Stubs = []string{
	"pandemonium", "another_slice_of_ham", "fishing_contest",
	"twilights_promise", "waterfall_quest", "family_crest",
	"heroes_quest", "shilo_village", "underground_pass",
}

func newP166Harness(t *testing.T, withStubs bool) *p166Harness {
	t.Helper()
	h := &p166Harness{rt: newRuntime()}
	plugin := plugins.Plugin{
		Name: "P166Quests",
		Register: func(api *plugins.Api) {
			h.rt.api = api
			h.rt.emit = api.EmitCustomEvent
			if withStubs {
				for _, key := range p166Stubs {
					h.rt.registerQuest(api, QuestDef{Key: key, Name: key,
						StartedValue: intPtr(1), CompletionValue: intPtr(100)})
				}
			}
			h.crab = registerCrabQuest(h.rt, api)
			h.lotg = registerLandOfTheGoblins(h.rt, api)
			h.peril = registerPerilousMoons(h.rt, api)
			h.legends = registerLegendsQuest(h.rt, api)
		},
	}
	h.hub = plugins.NewHub([]plugins.Plugin{plugin},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	h.hub.SetTaskManager(game.NewTaskManager())
	h.hub.Load()
	return h
}

func p166Level(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

func p166CompleteStubs(h *p166Harness, p *game.Player) {
	for _, key := range p166Stubs {
		if q := h.rt.questByKey(key); q != nil {
			q.SetStage(p, 100)
		}
	}
}

func TestPhase166WorkerARegistration(t *testing.T) {
	h := newP166Harness(t, false)
	p, _ := newTestPlayer("p166reg")
	for _, tc := range []struct {
		key string
		q   *Quest
		qp  int
	}{
		{"crab_quest", h.crab.quest, 1},
		{"land_of_the_goblins", h.lotg.quest, 2},
		{"perilous_moons", h.peril.quest, 2},
		{"legends_quest", h.legends.quest, 4},
	} {
		if tc.q == nil || h.rt.questByKey(tc.key) != tc.q {
			t.Fatalf("%s not registered", tc.key)
		}
		if tc.q.def.QuestPoints != tc.qp {
			t.Fatalf("%s QP=%d want %d", tc.key, tc.q.def.QuestPoints, tc.qp)
		}
		if tc.q.GetStage(p) != 0 {
			t.Fatalf("%s initial stage=%d", tc.key, tc.q.GetStage(p))
		}
	}
	if got := h.legends.quest.VarpValue(70, p); got != 75 {
		t.Fatalf("legends complete varp=%d want 75", got)
	}
}

func TestPhase166WorkerACrabQuest(t *testing.T) {
	// No Pandemonium registered: start fails closed.
	h := newP166Harness(t, false)
	p, _ := newTestPlayer("crabgate")
	p166Level(p, game.SkillSailing, 40)
	p166Level(p, game.SkillFishing, 30)
	h.crab.handleStartHook(&game.NpcDialogueHookEvent{Player: p, Hook: crabStartHook})
	if h.crab.stage(p) != 0 {
		t.Fatalf("crab started without Pandemonium, stage=%d", h.crab.stage(p))
	}

	h = newP166Harness(t, true)
	p, _ = newTestPlayer("crabok")
	p166CompleteStubs(h, p)
	p166Level(p, game.SkillSailing, 40)
	p166Level(p, game.SkillFishing, 30)
	h.crab.handleStartHook(&game.NpcDialogueHookEvent{Player: p, Hook: crabStartHook})
	if h.crab.stage(p) != crabStageStart {
		t.Fatalf("crab stage=%d want %d", h.crab.stage(p), crabStageStart)
	}
	// Hand in all seven good shells (bad shell kept).
	for _, id := range crabShellItems {
		p81Give(p, id, 1)
	}
	p81Give(p, crabBadShellItems[0], 1)
	if handed := h.crab.handInShells(p); handed != 7 {
		t.Fatalf("handed=%d want 7", handed)
	}
	if h.crab.stage(p) != crabStageInstrument || !p81Has(p, crabBadShellItems[0], 1) {
		t.Fatalf("after shells stage=%d badKept=%v", h.crab.stage(p), p81Has(p, crabBadShellItems[0], 1))
	}
	h.crab.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: crabMainNPC, Option: "I'll see what I can do."})
	if h.crab.stage(p) != crabStageMaterials {
		t.Fatalf("crab stage=%d want materials", h.crab.stage(p))
	}
	// Net the three materials, make and hand in instrument.
	p81Give(p, crabBigNetItem, 1)
	for i := 0; i < 3; i++ {
		h.crab.netFloatsam(p)
	}
	if !h.crab.hasAllMaterials(p) {
		t.Fatal("materials not gathered")
	}
	if !h.crab.makeInstrument(p) || h.crab.stage(p) != crabStageMade {
		t.Fatalf("instrument stage=%d", h.crab.stage(p))
	}
	h.crab.talkToMainCrab(p)
	if h.crab.stage(p) != crabStageRecruiting {
		t.Fatalf("crab stage=%d want recruiting", h.crab.stage(p))
	}
	h.crab.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: crabMainNPC, Option: "A bass."})
	if h.crab.instrumentName(p) != "bass" {
		t.Fatalf("instrument name=%q", h.crab.instrumentName(p))
	}
	h.crab.setStage(p, crabStageTuning)
	for i := 0; i < crabLeaderCount; i++ {
		h.crab.recruit(p, 1<<i)
	}
	if h.crab.stage(p) != crabStageAllLeaders || h.crab.leaderCount(p) != 11 {
		t.Fatalf("leaders stage=%d count=%d", h.crab.stage(p), h.crab.leaderCount(p))
	}
	before := p.Skills().Experience(game.SkillSailing)
	h.crab.setStage(p, crabStageCeremony)
	h.crab.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "Wk9imR"})
	if !h.crab.quest.IsComplete(p) {
		t.Fatal("crab quest not complete")
	}
	if got := p.Skills().Experience(game.SkillSailing) - before; got < 10000 {
		t.Fatalf("Sailing XP gained %v want >=10000", got)
	}
	if !p81Has(p, crabCollectionItem, 1) {
		t.Fatal("shell collection not granted")
	}
}

func TestPhase166WorkerALandOfTheGoblins(t *testing.T) {
	h := newP166Harness(t, false)
	p, _ := newTestPlayer("lotggate")
	h.lotg.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: lotgGrubfootNPC, Hook: lotgStartHook})
	if h.lotg.stage(p) != 0 {
		t.Fatalf("lotg started without prereqs, stage=%d", h.lotg.stage(p))
	}

	h = newP166Harness(t, true)
	p, _ = newTestPlayer("lotgok")
	p166CompleteStubs(h, p)
	p166Level(p, game.SkillAgility, 38)
	p166Level(p, game.SkillFishing, 40)
	p166Level(p, game.SkillThieving, 45)
	p166Level(p, game.SkillHerblore, 48)
	h.lotg.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: lotgGrubfootNPC, Hook: lotgStartHook})
	if h.lotg.stage(p) != lotgStageStarted {
		t.Fatalf("lotg stage=%d want started", h.lotg.stage(p))
	}
	// Goblin potion crafting and drinking.
	h.lotg.setStage(p, lotgStagePotion)
	p81Give(p, lotgBerriesItem, 1)
	p81Give(p, lotgToadflaxUnfItem, 1)
	h.lotg.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: lotgBerriesItem, UsedWithItemID: lotgToadflaxUnfItem})
	if !p81Has(p, lotgGoblinPotion4, 1) {
		t.Fatal("goblin potion not made")
	}
	h.lotg.drinkGoblinPotion(p)
	if !h.lotg.goblinForm(p) || h.lotg.stage(p) != lotgStageGoblin {
		t.Fatalf("goblin form=%v stage=%d", h.lotg.goblinForm(p), h.lotg.stage(p))
	}
	// Tribe keys by pickpocket, crypt gate, machine.
	h.lotg.setStage(p, lotgStageTest)
	for tribe := range lotgTribeKeys {
		h.lotg.pickpocketPriest(p, tribe)
	}
	if !h.lotg.allKeysHeld(p) || h.lotg.stage(p) != lotgStageKeys {
		t.Fatalf("keys stage=%d all=%v", h.lotg.stage(p), h.lotg.allKeysHeld(p))
	}
	h.lotg.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: lotgCryptGateObj})
	if h.lotg.stage(p) != lotgStageCrypt {
		t.Fatalf("crypt stage=%d", h.lotg.stage(p))
	}
	h.lotg.setStage(p, lotgStageMachine)
	for relay, target := range lotgMachineTarget {
		for i := 0; i < target; i++ {
			h.lotg.adjustMachine(p, relay, 1)
		}
	}
	if !h.lotg.confirmMachine(p) || h.lotg.stage(p) != lotgStageYubiusk {
		t.Fatalf("machine stage=%d", h.lotg.stage(p))
	}
	h.lotg.handleObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: lotgStrangeBoxObj})
	if h.lotg.stage(p) != lotgStageBox {
		t.Fatalf("box stage=%d", h.lotg.stage(p))
	}
	before := p.Skills().Experience(game.SkillAgility)
	h.lotg.handleNpcInteraction(&plugins.NpcInteractionEvent{Player: p, NpcID: lotgOldakLabNPC})
	if !h.lotg.quest.IsComplete(p) {
		t.Fatal("lotg not complete")
	}
	if got := p.Skills().Experience(game.SkillAgility) - before; got < 8000 {
		t.Fatalf("Agility XP gained %v want >=8000", got)
	}
	if h.lotg.goblinForm(p) {
		t.Fatal("goblin form not cleared on completion")
	}
}

func TestPhase166WorkerAPerilousMoons(t *testing.T) {
	h := newP166Harness(t, false)
	p, _ := newTestPlayer("perilgate")
	h.peril.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: perilAttalaNPC, Hook: perilStartHook})
	if h.peril.stage(p) != 0 {
		t.Fatalf("peril started without prereqs, stage=%d", h.peril.stage(p))
	}

	h = newP166Harness(t, true)
	p, _ = newTestPlayer("perilok")
	p166CompleteStubs(h, p)
	p166Level(p, game.SkillSlayer, 48)
	p166Level(p, game.SkillHunter, 20)
	p166Level(p, game.SkillFishing, 20)
	p166Level(p, game.SkillRunecrafting, 20)
	p166Level(p, game.SkillConstruction, 10)
	h.peril.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: perilAttalaNPC, Hook: perilStartHook})
	if h.peril.stage(p) != perilStageStarted {
		t.Fatalf("peril stage=%d want started", h.peril.stage(p))
	}
	h.peril.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: perilNaguaNPC})
	if h.peril.stage(p) != perilStageNagua {
		t.Fatalf("nagua stage=%d", h.peril.stage(p))
	}
	// Camps.
	h.peril.setStage(p, perilStageCamps)
	sites := []game.Location{{X: 1349, Y: 9580}, {X: 1374, Y: 9710}, {X: 1510, Y: 9693}}
	for _, site := range sites {
		p81Give(p, perilSuppliesItem, 1)
		h.peril.buildCamp(p, site)
	}
	if h.peril.campsBuilt(p) != 3 || h.peril.stage(p) != perilStageCampsDone {
		t.Fatalf("camps=%d stage=%d", h.peril.campsBuilt(p), h.peril.stage(p))
	}
	// Talismans: enchant then infuse.
	h.peril.setStage(p, perilStageTalismans)
	p81Give(p, perilEarthTalisman, 1)
	p81Give(p, perilWaterTalisman, 1)
	h.peril.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: perilNahtaNPC, ItemID: perilWaterTalisman})
	if h.peril.stage(p) != perilStageEnchanted {
		t.Fatalf("enchanted stage=%d", h.peril.stage(p))
	}
	h.peril.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: perilBlacksmithNPC, ItemID: perilEnchWater})
	if h.peril.stage(p) != perilStageInfused {
		t.Fatalf("infused stage=%d", h.peril.stage(p))
	}
	// Ritual and Moons.
	h.peril.setStage(p, perilStageGather)
	p81Give(p, perilBreamScalesItem, 1)
	p81Give(p, perilLizardTailItem, 1)
	p81Give(p, perilGrubPasteItem, 1)
	h.peril.startRitual(p)
	if h.peril.stage(p) != perilStageMoons {
		t.Fatalf("ritual stage=%d", h.peril.stage(p))
	}
	for _, bit := range []int{perilMoonBloodBit, perilMoonBlueBit, perilMoonEclipseBit} {
		h.peril.moonKilled(p, bit)
	}
	if h.peril.stage(p) != perilStageMoonsDone {
		t.Fatalf("moons stage=%d", h.peril.stage(p))
	}
	before := p.Skills().Experience(game.SkillSlayer)
	h.peril.quest.Complete(p, CompleteOptions{})
	if !h.peril.quest.IsComplete(p) {
		t.Fatal("peril not complete")
	}
	if got := p.Skills().Experience(game.SkillSlayer) - before; got < 40000 {
		t.Fatalf("Slayer XP gained %v want >=40000", got)
	}
}

func TestPhase166WorkerALegendsQuest(t *testing.T) {
	h := newP166Harness(t, false)
	p, _ := newTestPlayer("legendsgate")
	h.legends.handleStartHook(&game.NpcDialogueHookEvent{Player: p, Hook: legendsStartHook})
	if h.legends.stage(p) != 0 {
		t.Fatalf("legends started without prereqs, stage=%d", h.legends.stage(p))
	}

	h = newP166Harness(t, true)
	p, _ = newTestPlayer("legendsok")
	p166CompleteStubs(h, p)
	for _, req := range legendsRequiredSkills {
		p166Level(p, req.skill, req.level)
	}
	p.SetAttribute(questPointsAttribute, 107)
	h.legends.handleStartHook(&game.NpcDialogueHookEvent{Player: p, Hook: legendsStartHook})
	if h.legends.stage(p) != legendsStageStarted || !p81Has(p, legendsNotesItem, 1) {
		t.Fatalf("legends stage=%d notes=%v", h.legends.stage(p), p81Has(p, legendsNotesItem, 1))
	}
	// Marked wall rune order grants the Binding Book.
	for _, runeID := range legendsRuneOrder {
		p81Give(p, runeID, 1)
		h.legends.handleItemOnObject(&plugins.ItemOnObjectEvent{
			Player: p, ObjectID: 2927, ItemID: runeID})
	}
	if !p81Has(p, legendsBindingBookItem, 1) {
		t.Fatal("binding book not granted")
	}
	// Nezikchened ladder.
	h.legends.setStage(p, legendsStageSummoned)
	h.legends.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: legendsNezikchenedNPC})
	if h.legends.stage(p) != legendsStageFireBeaten {
		t.Fatalf("fire stage=%d", h.legends.stage(p))
	}
	h.legends.setStage(p, legendsStageFinalSpawn)
	h.legends.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: legendsNezikchenedNPC})
	if h.legends.stage(p) != legendsStageFinalBeaten {
		t.Fatalf("final stage=%d", h.legends.stage(p))
	}
	// Guild training: four claims complete the quest.
	h.legends.setStage(p, legendsStageReturned)
	before := p.Skills().Experience(game.SkillAttack)
	for i := 0; i < 4; i++ {
		if !h.legends.claimGuildTraining(p, "Attack") {
			t.Fatalf("training claim %d refused", i)
		}
	}
	if !h.legends.quest.IsComplete(p) {
		t.Fatalf("legends not complete, stage=%d", h.legends.stage(p))
	}
	if got := p.Skills().Experience(game.SkillAttack) - before; got < 120000 {
		t.Fatalf("Attack XP gained %v want >=120000", got)
	}
	if got := p81Attr(p, questPointsAttribute); got != 111 {
		t.Fatalf("quest points=%d want 111", got)
	}
}

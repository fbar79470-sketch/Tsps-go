package quests

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Shared harness for the Curse of Arrav / Contact! / Dream
// Mentor tests: a fresh runtime with dummy prerequisite
// quests, a recording transcript playback and NPC spawner.
type questTestHarness struct {
	rt       *runtime
	hub      *plugins.Hub
	spawned  []*game.NPC
	starts   []*game.StartNamedRequest
	xpReward *xpreward.OpenRequest
}

func newQuestTestHarness(t *testing.T, dummyKeys []string,
	register func(rt *runtime, api *plugins.Api)) *questTestHarness {
	t.Helper()
	h := &questTestHarness{rt: newRuntime()}
	h.rt.tasks = game.NewTaskManager()
	questsPlugin := plugins.Plugin{
		Name: "QuestTestQuests",
		Register: func(api *plugins.Api) {
			h.rt.api = api
			h.rt.emit = api.EmitCustomEvent
			for _, key := range dummyKeys {
				h.rt.registerQuest(api, QuestDef{Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(100)})
			}
			register(h.rt, api)
		},
	}
	playback := plugins.Plugin{
		Name: "QuestTestPlayback",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					h.starts = append(h.starts, req)
					req.Handled = true
				}
			})
			api.OnCustomEvent("xpreward:open", func(payload any) {
				if req, ok := payload.(*xpreward.OpenRequest); ok {
					h.xpReward = req
					req.Opened = true
				}
			})
		},
	}
	h.hub = plugins.NewHub([]plugins.Plugin{questsPlugin, playback},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	h.hub.SetTaskManager(h.rt.tasks)
	h.hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		if owner != nil {
			npc.SetOwner(owner)
		}
		h.spawned = append(h.spawned, npc)
		return npc
	})
	h.hub.SetNpcRemover(func(npc *game.NPC) bool {
		npc.SetRegistered(false)
		return true
	})
	h.hub.Load()
	return h
}

func (h *questTestHarness) completeDummy(t *testing.T, p *game.Player, key string) {
	t.Helper()
	q := h.rt.questByKey(key)
	if q == nil {
		t.Fatalf("dummy quest %s not registered", key)
	}
	q.SetStage(p, 100)
}
func questTestSetLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}
func questTestVariant(choice *plugins.NpcDialogueVariantChoice) string {
	if choice == nil {
		return ""
	}
	return choice.Variant
}

func TestCurseOfArravFullRun(t *testing.T) {
	var c *curseOfArrav
	h := newQuestTestHarness(t,
		[]string{"defender_of_varrock", "troll_romance"},
		func(rt *runtime, api *plugins.Api) { c = registerCurseOfArrav(rt, api) })
	p, _ := newTestPlayer("coatest")

	if got := questTestVariant(c.selectVariant(
		&plugins.NpcDialogueContext{Player: p, NpcID: coaEliasNPC})); got != "starting-the-quest" {
		t.Fatalf("start variant = %q", got)
	}
	hook := &game.NpcDialogueHookEvent{Player: p, NPCID: coaEliasNPC, Hook: coaStartHook}
	c.handleHook(hook)
	if c.stage(p) != 0 || !hook.End {
		t.Fatal("started without skills")
	}
	for _, req := range coaRequiredSkills {
		questTestSetLevel(p, req.skill, req.level)
	}
	hook.End = false
	c.handleHook(hook)
	if c.stage(p) != 0 {
		t.Fatal("started without prerequisite quests")
	}
	h.completeDummy(t, p, "defender_of_varrock")
	h.completeDummy(t, p, "troll_romance")
	c.handleHook(hook)
	if c.stage(p) != coaStageStarted {
		t.Fatalf("stage = %d", c.stage(p))
	}

	// Mastaba: enter, keys, levers, doors.
	c.handleMastabaEnter(&plugins.ZoneEvent{Player: p})
	if c.stage(p) != coaStageEntered {
		t.Fatal("mastaba entry stage")
	}
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 50350, Location: game.Location{X: 3890, Y: 4550, Z: 0}})
	if !p81Has(p, coaMastabaKeyItem, 1) {
		t.Fatal("north key not looted")
	}
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: coaLeverObj, Location: game.Location{X: 3894, Y: 4598, Z: 0}})
	ans := c.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: coaGolemNPC},
		StepID:             "_xW2b5"})
	if ans == nil || !*ans {
		t.Fatal("right-key condition")
	}
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: coaGolemNPC, StepID: "dXNfnD"})
	if c.stage(p) != coaStageOneLever || p81Has(p, coaMastabaKeyItem, 1) {
		t.Fatal("first lever pull")
	}
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 50353, Location: game.Location{X: 3890, Y: 4560, Z: 0}})
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: coaLeverObj, Location: game.Location{X: 3894, Y: 4553, Z: 0}})
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: coaGolemNPC, StepID: "TfZ1WT"})
	if c.stage(p) != coaStageDoorsOpen || c.pulledLevers(p) != 2 {
		t.Fatal("second lever pull")
	}
	p81Move(p, game.Location{X: 3865, Y: 4580, Z: 0})
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: coaImposingDoorsObj, Location: game.Location{X: 3865, Y: 4581, Z: 0}})
	if p.Location().Y == 4580 {
		t.Fatal("imposing doors did not step across")
	}

	// Golem, lower tomb, jar chain.
	c.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: coaGolemNPC,
		NPC: game.NewNPC(coaGolemNPC, coaGolemTile)})
	c.handleLowerEnter(&plugins.ZoneEvent{Player: p})
	if c.stage(p) != coaStageLower {
		t.Fatal("lower tomb stage")
	}
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: coaShelvesObj, Location: game.Location{X: 3800, Y: 4700, Z: 0}})
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: coaGolemNPC, StepID: "rMlrad"})
	if c.stage(p) != coaStageJarTaken || !p81Has(p, coaJarOilItem, 1) {
		t.Fatal("jar not taken")
	}
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 55790, Location: game.Location{X: 3800, Y: 4700, Z: 0}})
	if !c.hasBit(p, coaBitRecipe) {
		t.Fatal("recipe not learned")
	}
	p.Inventory().Adds(coaDwellberriesItem, 3)
	c.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: coaDwellberriesItem, UsedWithItemID: coaJarOilItem})
	if !p81Has(p, coaJarBerriesItem, 1) {
		t.Fatal("berries jar not made")
	}
	p.Inventory().Adds(coaRingOfLifeItem, 1)
	c.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: coaRingOfLifeItem, UsedWithItemID: coaJarBerriesItem})
	if c.stage(p) != coaStageJarFilled || !p81Has(p, coaJarFullItem, 1) {
		t.Fatal("jar not filled")
	}
	if got := questTestVariant(c.selectVariant(
		&plugins.NpcDialogueContext{Player: p, NpcID: coaEliasNPC})); got != "fort-invasion-talking-to-elias" {
		t.Fatalf("jar variant = %q", got)
	}
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: coaEliasNPC, StepID: "uv7vDM"})
	if c.stage(p) != coaStageJarShown {
		t.Fatal("jar shown stage")
	}

	// Tunnels, fort, Arrav, tapestry.
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: coaTunnelCaveObj, Location: game.Location{X: 2808, Y: 3860, Z: 0}})
	if c.stage(p) != coaStageTunnels || p.Location() != coaCellarLanding {
		t.Fatal("tunnel cave")
	}
	c.handleClimb(&ladders.ClimbClaimEvent{Player: p, ObjectID: coaFortStairsObj})
	if c.stage(p) != coaStageFort {
		t.Fatal("fort stairs stage")
	}
	if !c.talkToArrav(&plugins.NpcInteractionEvent{Player: p, NpcID: coaArravNPC, Action: "Talk-to"}) ||
		c.stage(p) != coaStageArravMet {
		t.Fatal("Arrav talk")
	}
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: coaTapestryObj, Location: game.Location{X: 2850, Y: 3871, Z: 0}})
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: coaGolemNPC, StepID: "wLnYFS"})
	if c.stage(p) != coaStageTapestry || !p81Has(p, coaBasePlansItem, 1) ||
		!p81Has(p, coaBaseKeyItem, 1) {
		t.Fatal("tapestry loot")
	}
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: coaEliasNPC, StepID: "oRUl9x"})
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: coaEliasNPC, StepID: "Umb_at"})
	if c.stage(p) != coaStageDeparts || c.baseElias[p] == nil {
		t.Fatal("Elias departs / base spawn")
	}
	p81Move(p, coaBaseEliasTile)
	c.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: coaEliasNPC, Option: "Ready when you are."})
	if c.stage(p) != coaStageMetAtBase {
		t.Fatal("met at base stage")
	}

	// Base infiltration to the heart.
	p81Move(p, game.Location{X: 3340, Y: 3516, Z: 0})
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: coaBaseGateObj, Location: game.Location{X: 3341, Y: 3516, Z: 0}})
	if p81Has(p, coaBaseKeyItem, 1) || !c.hasBit(p, coaBitBaseKeyUsed) {
		t.Fatal("base key not consumed")
	}
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: coaKitchenPipeObj, Location: game.Location{X: 3560, Y: 4552, Z: 0}})
	if p.Location() != coaStorageLanding {
		t.Fatal("kitchen pipe landing")
	}
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 50533, Location: coaStorageLanding})
	if !p81Has(p, coaDecoderItem, 1) {
		t.Fatal("decoder strips")
	}
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: coaStorageChestObj, Location: coaStorageLanding})
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: coaGolemNPC, StepID: "g3M02d"})
	if c.stage(p) != coaStageCodeKey || !p81Has(p, coaCodeKeyItem, 1) {
		t.Fatal("code key")
	}
	p81Move(p, game.Location{X: 3620, Y: 4570, Z: 0})
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 50517, Location: game.Location{X: 3621, Y: 4570, Z: 0}})
	if c.stage(p) != coaStageMetalDoors {
		t.Fatal("metal doors stage")
	}
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 50542, Location: game.Location{X: 3622, Y: 4582, Z: 0}})
	if c.stage(p) != coaStageGrappled || p.Location().X != coaGrappleLandingX {
		t.Fatal("grapple pipe")
	}
	miningBefore := p.Skills().Experience(game.SkillMining)
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: coaHeartPedestalObj, Location: game.Location{X: 3627, Y: 4582, Z: 0}})
	if c.stage(p) != coaStageHeart {
		t.Fatal("heart stage")
	}
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: coaZemouregalNPC, StepID: "zKzGTb"})
	if !c.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if p.Skills().Experience(game.SkillMining) <= miningBefore {
		t.Fatal("mining reward XP")
	}
	if got := c.quest.VarbitValue(coaStageComplete, p); got != 60 {
		t.Fatalf("native varbit = %d", got)
	}
	if lines := c.buildJournal(p, c.quest, coaStageComplete, nil); len(lines) == 0 ||
		!strings.Contains(lines[len(lines)-1], "QUEST COMPLETE") {
		t.Fatal("complete journal")
	}
	if len(h.starts) == 0 {
		t.Fatal("no transcripts played")
	}
}

func TestCurseOfArravSpearTraps(t *testing.T) {
	var c *curseOfArrav
	newQuestTestHarness(t, nil,
		func(rt *runtime, api *plugins.Api) { c = registerCurseOfArrav(rt, api) })
	p, _ := newTestPlayer("coatrap")
	if got := coaDisableChance(61); got != 0 {
		t.Fatalf("chance below 62 = %v", got)
	}
	if got := coaDisableChance(62); got < 0.7 || got > 0.8 {
		t.Fatalf("chance at 62 = %v", got)
	}
	if got := coaDisableChance(99); got != 1 {
		t.Fatalf("chance at 99 = %v", got)
	}
	if coaRollHit(0) != 1 || coaRollHit(0.999) != 19 {
		t.Fatal("hit roll bounds")
	}
	questTestSetLevel(p, game.SkillThieving, 62)
	p81Move(p, game.Location{X: 3890, Y: 4552, Z: 0})
	c.random = func() float64 { return 0.99 }
	if !c.searchMarkings(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 50200, Location: game.Location{X: 3891, Y: 4553, Z: 0}}) {
		t.Fatal("search not claimed")
	}
	if _, ok := c.crossing(p); ok {
		t.Fatal("failed search set crossing")
	}
	c.random = func() float64 { return 0 }
	c.searchMarkings(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 50200, Location: game.Location{X: 3891, Y: 4553, Z: 0}})
	if name, ok := c.crossing(p); !ok || name != "south" {
		t.Fatal("disabled search crossing")
	}
	p81Move(p, game.Location{X: 3891, Y: 4552, Z: 0})
	c.enterCorridor(&plugins.ZoneEvent{Player: p})
	if name, ok := c.crossing(p); !ok || name != "south" {
		t.Fatal("crossing lost on corridor")
	}
	c.leaveCorridor(&plugins.ZoneEvent{Player: p})
	if _, ok := c.crossing(p); ok {
		t.Fatal("crossing not cleared on leave")
	}
}

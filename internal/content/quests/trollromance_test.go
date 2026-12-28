package quests

// Phase 133 batch 2 tests: Troll Romance, Devious
// Minds and In Search of Knowledge, registered directly
// (quests.go wiring is the parent's), with stub
// prerequisite quests, a recording dialogue playback,
// spawner and object manager.

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p133Env struct {
	rt           *runtime
	hub          *plugins.Hub
	tasks        *game.TaskManager
	cycle        int64
	troll        *trollRomance
	devious      *deviousMinds
	isk          *inSearchOfKnowledge
	spawned      []*game.NPC
	removed      []*game.NPC
	starts       []*game.StartNamedRequest
	lampOpens    []*xpreward.OpenRequest
	startHandled bool
}

type p133ObjectManager struct{}

func (p133ObjectManager) Register(obj plugins.GameObject, playerUpdate bool)   {}
func (p133ObjectManager) Deregister(obj plugins.GameObject, playerUpdate bool) {}
func (p133ObjectManager) ReplaceInPlace(outgoing, incoming plugins.GameObject) {}
func (p133ObjectManager) ObjectsAt(loc game.Location) []plugins.GameObject     { return nil }
func (p133ObjectManager) MapObjectsAt(loc game.Location) []plugins.GameObject  { return nil }
func (p133ObjectManager) ObjectsInRegion(regionX, regionY int) []plugins.GameObject {
	return nil
}
func (p133ObjectManager) Exists(id int, loc game.Location) bool { return false }
func (p133ObjectManager) Get(id int, loc game.Location) plugins.GameObject {
	return nil
}
func (p133ObjectManager) Find(player *game.Player, id int, loc game.Location) plugins.GameObject {
	return nil
}
func (p133ObjectManager) StillStands(player *game.Player, id int, loc game.Location, obj plugins.GameObject) bool {
	return false
}
func (p133ObjectManager) ExistsObject(obj plugins.GameObject) bool { return false }
func (p133ObjectManager) Definition(id int, player *game.Player) plugins.ObjectDefinition {
	return nil
}
func (p133ObjectManager) RemovePluginObjects() int             { return 0 }
func (p133ObjectManager) RemovedObjects() []plugins.GameObject { return nil }

// p133ItemDefs names the Aimeri test foods and gives
// them an Eat action; everything else is the shared
// fake (coins stackable).
type p133ItemDefs struct{ fakeItemDefs }

var p133FoodNames = map[int]string{
	9001: "Cooked manta ray",
	9002: "Cake",
	9003: "Cooked meat",
	9004: "Stew",
}

func (p133ItemDefs) ItemName(id int) string { return p133FoodNames[id] }

func (p133ItemDefs) InventoryActions(id int) []string {
	if _, ok := p133FoodNames[id]; ok {
		return []string{"Eat", "", "", "", "Drop"}
	}
	return game.DefaultInventoryActions()
}
func (p133ItemDefs) GroundActions(id int) []string { return game.DefaultGroundActions() }
func (p133ItemDefs) ShiftClickIndex(id int) int    { return -1 }

func newP133Env(t *testing.T) *p133Env {
	t.Helper()
	env := &p133Env{rt: newRuntime(), tasks: game.NewTaskManager(), startHandled: true}
	env.rt.tasks = env.tasks
	plugin := plugins.Plugin{
		Name: "Phase133Quests",
		Register: func(api *plugins.Api) {
			env.rt.api = api
			env.rt.emit = api.EmitCustomEvent
			api.OnCustomEvent("quest:is-complete", env.rt.answerIsComplete)
			// Stub prerequisites (completion value 2).
			for _, stub := range []struct{ key, name string }{
				{"troll_stronghold", "Troll Stronghold"},
				{"enter_the_abyss", "Enter the Abyss"},
				{"wanted", "Wanted!"},
				{"dorics_quest", "Doric's Quest"},
			} {
				env.rt.registerQuest(api, QuestDef{Key: stub.key, Name: stub.name})
			}
			env.troll = registerTrollRomance(env.rt, api)
			env.devious = registerDeviousMinds(env.rt, api)
			env.isk = registerInSearchOfKnowledge(env.rt, api)
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					env.starts = append(env.starts, req)
					if env.startHandled {
						req.Handled = true
					}
				}
			})
			api.OnCustomEvent("xpreward:open", func(payload any) {
				if req, ok := payload.(*xpreward.OpenRequest); ok {
					env.lampOpens = append(env.lampOpens, req)
				}
			})
		},
	}
	env.hub = plugins.NewHub([]plugins.Plugin{plugin},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	env.hub.SetTaskManager(env.tasks)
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
	env.hub.SetObjectManager(p133ObjectManager{})
	env.hub.Load()
	return env
}

func (env *p133Env) processTicks(cycles int) {
	for i := 0; i < cycles; i++ {
		env.cycle++
		env.tasks.Process(env.cycle)
	}
}

func (env *p133Env) lastStart(t *testing.T) *game.StartNamedRequest {
	t.Helper()
	if len(env.starts) == 0 {
		t.Fatal("no transcript started")
	}
	return env.starts[len(env.starts)-1]
}

func (env *p133Env) completePrereq(p *game.Player, key string) {
	env.rt.questByKey(key).SetStage(p, 2)
}

func p133Player(name string) (*game.Player, *fakeSession) {
	p, session := newTestPlayer(name)
	p.SetItemDefinitions(p133ItemDefs{})
	return p, session
}

func p133SetSkill(p *game.Player, skill, level int) {
	p.Skills().SetMaxLevels(skill, level, false)
	p.Skills().SetCurrentLevels(skill, level)
}

func p133Variant(choice *plugins.NpcDialogueVariantChoice) string {
	if choice == nil {
		return ""
	}
	if choice.HasPage {
		return choice.Page + "/" + choice.Variant
	}
	return choice.Variant
}

func p133JournalHas(lines []string, want string) bool {
	for _, line := range lines {
		if strings.Contains(line, want) {
			return true
		}
	}
	return false
}

func TestPhase133Registered(t *testing.T) {
	env := newP133Env(t)
	for key, points := range map[string]int{
		"troll_romance": 2, "devious_minds": 1, "in_search_of_knowledge": 0,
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

func TestTrollRomanceStartGateAndVariants(t *testing.T) {
	env := newP133Env(t)
	q := env.troll
	p, session := p133Player("trmstart")

	variant := func(npcID int) string {
		return p133Variant(q.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID}))
	}
	if got := variant(trmUgNPCID); got != "getting-started-talking-to-ug" {
		t.Fatalf("Ug stage 0 = %q", got)
	}
	for _, npcID := range []int{trmAgaNPCID, trmArrgNPCID, trmTenzingNPCID, trmDunstanNPCID} {
		if got := variant(npcID); got != "" {
			t.Fatalf("npc %d stage 0 = %q, want none", npcID, got)
		}
	}
	if !p133JournalHas(q.journal(p, q.quest, 0, nil), "28 Agility") {
		t.Fatal("stage 0 journal lacks requirements")
	}

	// Refused start: Troll Stronghold incomplete, and
	// Ug's acceptance lines are dropped.
	hook := &game.NpcDialogueHookEvent{Player: p, NPCID: trmUgNPCID, Hook: trmStartHook}
	q.handleStartHook(hook)
	if q.quest.GetStage(p) != 0 ||
		!session.hasMessage("You must complete Troll Stronghold before you can help Ug.") {
		t.Fatal("start not refused without Troll Stronghold")
	}
	for _, line := range trmAcceptanceLines {
		event := &game.NpcDialogueLineEvent{Player: p, NPCID: trmUgNPCID, Text: line}
		q.handleLine(event)
		if !event.Skip {
			t.Fatalf("acceptance line %q not skipped", line)
		}
	}
	if q.refusingStart[p] {
		t.Fatal("refusal flag not cleared after last acceptance line")
	}

	// Agility gate at the start hook.
	env.completePrereq(p, "troll_stronghold")
	q.handleStartHook(hook)
	if q.quest.GetStage(p) != 0 ||
		!session.hasMessage("You need an Agility level of at least 28 to start this quest.") {
		t.Fatal("start not refused under 28 Agility")
	}
	p133SetSkill(p, game.SkillAgility, 28)
	q.handleStartHook(hook)
	if q.quest.GetStage(p) != trmStageStarted || session.varpState[trmVarp] != trmStageStarted {
		t.Fatalf("stage/varp = %d/%d, want 5/5", q.quest.GetStage(p), session.varpState[trmVarp])
	}
	if got := variant(trmUg2NPCID); got != "getting-started-talking-to-ug-again" {
		t.Fatalf("Ug stage 5 = %q", got)
	}
	if got := variant(trmAgaNPCID); got != "getting-started-talking-to-aga" {
		t.Fatalf("Aga stage 5 = %q", got)
	}
	if got := variant(trmTenzingNPCID); got != "Tenzing/after-death-plateau" {
		t.Fatalf("Tenzing stage 5 = %q", got)
	}
	if got := variant(trmDunstanNPCID); got != "Dunstan/standard-dialogue" {
		t.Fatalf("Dunstan stage 5 = %q", got)
	}
	if got := variant(trmArrgNPCID); got != "getting-started-talking-to-arrg" {
		t.Fatalf("Arrg stage 5 = %q", got)
	}

	choice := func(npcID int, option string) {
		q.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: npcID, Option: option})
	}
	choice(trmAgaNPCID, "So... how's your... um... love life?")
	if q.quest.GetStage(p) != trmStageAgaTold {
		t.Fatalf("stage after Aga choice = %d, want 10", q.quest.GetStage(p))
	}
	if got := variant(trmAgaNPCID); got != "getting-started-talking-to-aga-again" {
		t.Fatalf("Aga stage 10 = %q", got)
	}
	if got := variant(trmUgNPCID); got != "getting-started-returning-to-ug" {
		t.Fatalf("Ug stage 10 = %q", got)
	}
	if got := variant(trmTenzingNPCID); got != "finding-the-flowers-talking-to-tenzing" {
		t.Fatalf("Tenzing stage 10 = %q", got)
	}
	choice(trmTenzingNPCID, "What would I need to make such a sled?")
	if q.quest.GetStage(p) != trmStageTenzingTold {
		t.Fatalf("stage after Tenzing choice = %d, want 15", q.quest.GetStage(p))
	}
	if got := variant(trmDunstanNPCID); got != trmDunstanIntroVariant {
		t.Fatalf("Dunstan stage 15 = %q", got)
	}
	if got := variant(trmUgNPCID); got != "finding-the-flowers-talking-to-ug" {
		t.Fatalf("Ug stage 15 = %q", got)
	}
	choice(trmDunstanNPCID, "I need a sled!!")
	if q.quest.GetStage(p) != trmStageDunstanAgreed {
		t.Fatalf("stage after Dunstan choice = %d, want 20", q.quest.GetStage(p))
	}
	if got := variant(trmDunstanNPCID); got != "finding-the-flowers-talking-to-dunstan-again-without-materials" {
		t.Fatalf("Dunstan stage 20 no materials = %q", got)
	}
}

func TestTrollRomanceDunstanAgreementReplay(t *testing.T) {
	env := newP133Env(t)
	q := env.troll
	p, _ := p133Player("trmdunstan")
	q.quest.SetStage(p, trmStageDunstanAgreed)

	fixture := []definition.DialogueStep{
		{Type: "choice", Options: []definition.DialogueOptionStep{
			{Text: "I need a sled!!", Steps: []definition.DialogueStep{
				{Type: "choice", Options: []definition.DialogueOptionStep{
					{Text: "Yes.", Steps: []definition.DialogueStep{
						{NPCText: "A sled? What for?", HasNPC: true},
						{Type: "jump", Reference: "below"},
					}},
					{Text: "No.", Steps: []definition.DialogueStep{
						{PlayerText: "I need the sled to get to a certain location in the mountains.", HasPlayer: true},
						{NPCText: "Bring me logs, iron and rope.", HasNPC: true},
					}},
				}},
			}},
		}},
	}
	steps := trmDunstanAgreementSteps(fixture)
	if len(steps) != 2 || steps[0].NPCText != "A sled? What for?" ||
		steps[1].NPCText != "Bring me logs, iron and rope." {
		t.Fatalf("agreement steps = %+v", steps)
	}
	if got := trmDunstanAgreementSteps(nil); got != nil {
		t.Fatalf("agreement steps of nil = %v, want nil", got)
	}

	q.fixDunstanSledAnswer(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: trmDunstanNPCID, Option: "Yes."})
	env.processTicks(2)
	start := env.lastStart(t)
	if start.Variant != trmDunstanIntroVariant || start.VariantPage != trmPage || start.Select == nil {
		t.Fatalf("replay start = %+v", start)
	}
	if got := start.Select(fixture); len(got) != 2 {
		t.Fatalf("replay select = %d steps, want 2", len(got))
	}
}

func TestTrollRomancePlaythrough(t *testing.T) {
	env := newP133Env(t)
	q := env.troll
	p, session := p133Player("trmplay")
	p133SetSkill(p, game.SkillAgility, 28)
	q.quest.SetStage(p, trmStageDunstanAgreed)

	// Dunstan makes the sled from the materials.
	p81Give(p, trmMapleLogsID, 1)
	p81Give(p, trmIronBarID, 1)
	p81Give(p, trmRopeID, 1)
	if got := p133Variant(q.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: trmDunstanNPCID})); got != "finding-the-flowers-talking-to-dunstan-with-materials" {
		t.Fatalf("Dunstan with materials = %q", got)
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: trmDunstanNPCID, StepID: trmSledHandedOverID, Kind: "message"})
	if q.quest.GetStage(p) != trmStageSled || !p81Has(p, trmSledID, 1) ||
		p81Has(p, trmMapleLogsID, 1) || p81Has(p, trmIronBarID, 1) || p81Has(p, trmRopeID, 1) {
		t.Fatal("sled hand-over did not swap materials for the sled")
	}

	// Wax: cake tin required, then wax the sled.
	p81Give(p, trmSwampTarID, 1)
	p81Give(p, trmBucketOfWaxID, 1)
	use := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: trmSwampTarID, UsedWithItemID: trmBucketOfWaxID}
	q.handleItemOnItem(use)
	if !use.Handled || !session.hasMessage("You need a cake tin to store the wax in.") ||
		!p81Has(p, trmSwampTarID, 1) {
		t.Fatal("wax mix without cake tin not refused")
	}
	p81Give(p, trmCakeTinID, 1)
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: trmBucketOfWaxID, UsedWithItemID: trmSwampTarID})
	if !p81Has(p, trmWaxID, 1) || p81Has(p, trmSwampTarID, 1) || p81Has(p, trmBucketOfWaxID, 1) {
		t.Fatal("sled wax not made")
	}
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: trmWaxID, UsedWithItemID: trmSledID})
	if q.quest.GetStage(p) != trmStageSledWaxed || !p81Has(p, trmWaxedSledID, 1) {
		t.Fatal("sled not waxed / stage not 25")
	}
	if !p133JournalHas(q.journal(p, q.quest, trmStageSledWaxed, nil), "My sled is waxed.") {
		t.Fatal("waxed journal line missing")
	}

	// Slope: wrong tile is a no-op, the summit tile rides.
	p.SetLocation(game.Location{X: 2773, Y: 3837, Z: 0})
	q.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: trmSlopeID, Location: game.Location{X: 2773, Y: 3837, Z: 0}})
	env.processTicks(12)
	if p.Location().X != 2773 || p.Location().Y != 3837 {
		t.Fatalf("wrong-tile slope moved player to %v", p.Location())
	}
	q.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: trmSlopeID, Location: game.Location{X: 2773, Y: 3835, Z: 0}})
	env.processTicks(12)
	if p.Location() != trmSledLanding {
		t.Fatalf("sled landing = %v, want %v", p.Location(), trmSledLanding)
	}

	// Cave ends teleport.
	q.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: trmCaveEntrance})
	if p.Location() != trmCaveInterior {
		t.Fatalf("cave interior = %v", p.Location())
	}
	q.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: trmCrevasseID})
	if p.Location() != trmSummitExit {
		t.Fatalf("summit exit = %v", p.Location())
	}

	// Pick the Trollweiss; giving it to Aga is refused,
	// Ug takes it in the variant selector.
	q.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: trmRareFlowersID})
	if q.quest.GetStage(p) != trmStageFlower || !p81Has(p, trmTrollweissID, 1) {
		t.Fatal("flower not picked / stage not 30")
	}
	aga := game.NewNPC(trmAgaNPCID, p.Location())
	useNpc := &plugins.PluginItemOnNpcEvent{
		Player: p, Target: aga, NpcID: trmAgaNPCID, ItemID: trmTrollweissID}
	q.handleItemOnNpc(useNpc)
	if !useNpc.Handled || !session.hasMessage("That's probably not a good idea...") ||
		!p81Has(p, trmTrollweissID, 1) {
		t.Fatal("Trollweiss on Aga not refused")
	}
	if got := p133Variant(q.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: trmUgNPCID})); got != "returning-to-ug-talking-to-ug" {
		t.Fatalf("Ug with flower = %q", got)
	}
	if q.quest.GetStage(p) != trmStageFlowerGiven || p81Has(p, trmTrollweissID, 1) {
		t.Fatal("flower not given / stage not 35")
	}
	if got := p133Variant(q.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: trmArrgNPCID})); got != "returning-to-ug-challenging-argg" {
		t.Fatalf("Arrg stage 35 = %q", got)
	}

	// Arena: teleport action spawns one owner-only Arrg.
	teleport := &game.NpcDialogueActionEvent{
		Player: p, NPCID: trmArrgNPCID, Action: "teleport"}
	q.handleAction(teleport)
	if !teleport.Handled || p.Location() != trmArenaTeleport || len(env.spawned) != 1 {
		t.Fatalf("arena entry handled=%v loc=%v spawned=%d", teleport.Handled, p.Location(), len(env.spawned))
	}
	arrg := env.spawned[0]
	if arrg.ID != trmArrg2NPCID || arrg.Location() != trmArenaSpawn {
		t.Fatalf("arena Arrg = %d at %v", arrg.ID, arrg.Location())
	}
	q.handleAction(teleport)
	if len(env.spawned) != 1 {
		t.Fatal("second arena entry spawned a second Arrg")
	}
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: arrg, NpcID: trmArrg2NPCID})
	if q.quest.GetStage(p) != trmStageArrgDefeated {
		t.Fatalf("stage after Arrg death = %d, want 40", q.quest.GetStage(p))
	}
	if got := p133Variant(q.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: trmUgNPCID})); got != "returning-to-ug-talking-to-ug-after-defeating-arrg" {
		t.Fatalf("Ug stage 40 = %q", got)
	}

	// Completion: 2 QP, XP, gems and a sled.
	agilityXP := p.Skills().Experience(game.SkillAgility)
	strengthXP := p.Skills().Experience(game.SkillStrength)
	complete := &game.NpcDialogueActionEvent{
		Player: p, NPCID: trmUgNPCID, StepID: trmCompleteActionID}
	q.handleAction(complete)
	if !complete.Handled || !complete.End || !q.quest.IsComplete(p) {
		t.Fatal("completion action did not complete the quest")
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != 2 {
		t.Fatalf("quest points = %d, want 2", got)
	}
	if got := p.Skills().Experience(game.SkillAgility) - agilityXP; got != 8000 {
		t.Fatalf("agility XP = %d, want 8000", got)
	}
	if got := p.Skills().Experience(game.SkillStrength) - strengthXP; got != 4000 {
		t.Fatalf("strength XP = %d, want 4000", got)
	}
	if p.Inventory().GetAmount(trmUncutDiamondID) != 1 ||
		p.Inventory().GetAmount(trmUncutRubyID) != 2 ||
		p.Inventory().GetAmount(trmUncutEmeraldID) != 4 ||
		p.Inventory().GetAmount(trmSledID) != 1 {
		t.Fatal("gem/sled rewards missing")
	}
	if session.varpState[trmVarp] != trmStageComplete {
		t.Fatalf("varp = %d, want 45", session.varpState[trmVarp])
	}
	if got := p133Variant(q.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: trmUgNPCID})); got != "Ug/after-troll-romance" {
		t.Fatalf("Ug complete = %q", got)
	}
	if !p133JournalHas(q.journal(p, q.quest, trmStageComplete, nil), "QUEST COMPLETE!") {
		t.Fatal("complete journal missing")
	}
	// Login replay refreshes the list without error.
	q.handleLogin(&plugins.PlayerLoginEvent{Player: p})
	// Logout with no arena Arrg is a no-op.
	q.handleLogout(&plugins.PlayerLogoutEvent{Player: p})
	if len(env.removed) != 0 {
		t.Fatal("logout removed an NPC that was already dead")
	}
}

func TestTrollRomanceSlopeGates(t *testing.T) {
	env := newP133Env(t)
	q := env.troll
	p, session := p133Player("trmslope")
	slope := func() {
		q.handleObjectInteraction(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: trmSlopeID, Location: game.Location{X: 2772, Y: 3835, Z: 0}})
	}
	// Before the sled is waxed the slope does nothing.
	q.quest.SetStage(p, trmStageSled)
	p81Give(p, trmWaxedSledID, 1)
	p133SetSkill(p, game.SkillAgility, 28)
	slope()
	env.processTicks(12)
	if p.Location() == trmSledLanding {
		t.Fatal("slope rode before stage 25")
	}
	// Waxed stage but no sled carried.
	q.quest.SetStage(p, trmStageSledWaxed)
	p81Delete(p, trmWaxedSledID, 1)
	slope()
	if !session.hasMessage("You need a waxed sled to slide down here.") {
		t.Fatal("slope without sled not refused")
	}
	// Sled carried but Agility drained below 28.
	p81Give(p, trmWaxedSledID, 1)
	p.Skills().SetCurrentLevels(game.SkillAgility, 20)
	slope()
	if !session.hasMessage("You need an Agility level of 28 to slide down the slope.") {
		t.Fatal("slope under 28 current Agility not refused")
	}
	// Full pack flower refusal.
	k132aFillPack(p)
	q.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: trmRareFlowersID})
	if !session.hasMessage("I know it's only a flower, but I haven't got enough space...") {
		t.Fatal("full-pack flower not refused")
	}
}

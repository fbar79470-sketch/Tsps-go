package quests

// Phase 132 worker C tests: Hazeel Cult, Observatory
// Quest and Big Chompy Bird Hunting. Each quest registers
// alone on a fresh runtime (the parent wires quests.go),
// so the fixture mirrors newHarness with one register
// func.

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p132Fixture struct {
	rt      *runtime
	hub     *plugins.Hub
	tasks   *game.TaskManager
	prompts *game.MultiChatboxPrompt
	spawned []*game.NPC
	removed []*game.NPC
	objects []plugins.GameObject
	emitted []emittedEvent
	// startRequests records npc-dialogue:start payloads;
	// startHandled answers them when set.
	startRequests []*game.StartNamedRequest
}

func newP132Fixture(t *testing.T, register func(rt *runtime, api *plugins.Api)) *p132Fixture {
	t.Helper()
	f := &p132Fixture{rt: newRuntime(), tasks: game.NewTaskManager()}
	f.rt.tasks = f.tasks
	plugin := plugins.Plugin{
		Name: "Phase132WorkerC",
		Register: func(api *plugins.Api) {
			f.rt.api = api
			f.rt.emit = api.EmitCustomEvent
			register(f.rt, api)
		},
	}
	playback := plugins.Plugin{
		Name: "FakePlayback132",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					f.startRequests = append(f.startRequests, req)
					req.Handled = true
				}
			})
		},
	}
	f.hub = plugins.NewHub(
		[]plugins.Plugin{plugin, playback},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true},
	)
	f.hub.SetTaskManager(f.tasks)
	f.prompts = game.NewMultiChatboxPrompt(nil)
	f.hub.SetMultiChatboxPrompt(f.prompts)
	f.hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		npc.Visible = true
		if owner != nil {
			npc.SetOwner(owner)
		}
		f.spawned = append(f.spawned, npc)
		return npc
	})
	f.hub.SetNpcRemover(func(npc *game.NPC) bool {
		f.removed = append(f.removed, npc)
		npc.SetRegistered(false)
		return true
	})
	f.hub.SetObjectManager(p132ObjectManager{f: f})
	f.hub.Load()
	orig := f.rt.emit
	f.rt.emit = func(name string, payload any) {
		f.emitted = append(f.emitted, emittedEvent{name: name, payload: payload})
		if orig != nil {
			orig(name, payload)
		}
	}
	return f
}

type p132ObjectManager struct{ f *p132Fixture }

func (m p132ObjectManager) Register(obj plugins.GameObject, playerUpdate bool) {
	m.f.objects = append(m.f.objects, obj)
}
func (m p132ObjectManager) Deregister(obj plugins.GameObject, playerUpdate bool) {}
func (m p132ObjectManager) ReplaceInPlace(outgoing, incoming plugins.GameObject) {}
func (m p132ObjectManager) ObjectsAt(loc game.Location) []plugins.GameObject     { return nil }
func (m p132ObjectManager) MapObjectsAt(loc game.Location) []plugins.GameObject  { return nil }
func (m p132ObjectManager) ObjectsInRegion(regionX, regionY int) []plugins.GameObject {
	return nil
}
func (m p132ObjectManager) Exists(id int, loc game.Location) bool { return false }
func (m p132ObjectManager) Get(id int, loc game.Location) plugins.GameObject {
	return nil
}
func (m p132ObjectManager) Find(player *game.Player, id int, loc game.Location) plugins.GameObject {
	return nil
}
func (m p132ObjectManager) StillStands(player *game.Player, id int, loc game.Location, obj plugins.GameObject) bool {
	return false
}
func (m p132ObjectManager) ExistsObject(obj plugins.GameObject) bool { return false }
func (m p132ObjectManager) Definition(id int, player *game.Player) plugins.ObjectDefinition {
	return nil
}
func (m p132ObjectManager) RemovePluginObjects() int             { return 0 }
func (m p132ObjectManager) RemovedObjects() []plugins.GameObject { return nil }

func (f *p132Fixture) processTicks(cycles int) {
	for cycle := int64(1); cycle <= int64(cycles); cycle++ {
		f.tasks.Process(cycle)
	}
}

func p132Variant(selectFn func(*plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice, p *game.Player, npcID int) string {
	return p86Variant(selectFn(&plugins.NpcDialogueContext{Player: p, NpcID: npcID}))
}

func p132Condition(answer func(*plugins.NpcDialogueConditionEvent) *bool, p *game.Player, npcID int, text, stepID string) (bool, bool) {
	got := answer(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: npcID},
		Text:               text, StepID: stepID, HasStepID: stepID != ""})
	if got == nil {
		return false, false
	}
	return *got, true
}

func p132JournalHas(lines []string, want string) bool {
	for _, line := range lines {
		if strings.Contains(line, want) {
			return true
		}
	}
	return false
}

// ---- Hazeel Cult ----

func TestHazeelCultCarnilleanFlow(t *testing.T) {
	var h *hazeelCult
	f := newP132Fixture(t, func(rt *runtime, api *plugins.Api) {
		h = registerHazeelCult(rt, api)
	})
	if h.quest == nil || h.quest.Key() != "hazeel_cult" {
		t.Fatal("hazeel_cult not registered")
	}
	if h.quest.Def().QuestPoints != 1 || h.quest.Def().VarpID != 223 {
		t.Fatalf("def = %+v, want 1 QP varp 223", h.quest.Def())
	}
	p, session := newTestPlayer("hazeelCarnillean")

	if !p132JournalHas(h.journal(p, h.quest, 0, nil), "Ceril Carnillean") {
		t.Fatal("stage 0 journal lacks Ceril")
	}
	if got := p132Variant(h.selectVariant, p, hcCerilNPCID); got != "starting-off" {
		t.Fatalf("ceril variant = %q, want starting-off", got)
	}
	// Clivet has nothing before the start.
	if got := p132Variant(h.selectVariant, p, hcClivetNPCID); got != "" {
		t.Fatalf("clivet pre-start variant = %q, want none", got)
	}

	// Start hook sets stage 2 and the Carnillean default.
	h.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: hcCerilNPCID, Hook: hcStart})
	p86Stage(t, h.quest, p, hcStageStarted, "start hook")
	if h.side(p) != hcSideCarnillean {
		t.Fatalf("side = %d, want Carnillean", h.side(p))
	}

	// First Clivet talk advances to 3; refusing the cult
	// chooses Carnillean at 4.
	if got := p132Variant(h.selectVariant, p, hcClivetNPCID); got != "confronting-the-hazeel-cult" {
		t.Fatalf("clivet variant = %q", got)
	}
	p86Stage(t, h.quest, p, hcStageSpokenToClivet, "clivet talk")
	h.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: hcClivetNPCID, Option: "I won't help you, cultist."})
	p86Stage(t, h.quest, p, hcStageChosenSide, "side choice")
	if h.side(p) != hcSideCarnillean {
		t.Fatal("refusal did not keep Carnillean side")
	}

	// Poison on the range is refused on this side.
	p81Give(p, hcPoisonID, 1)
	rangeEvent := &plugins.ItemOnObjectEvent{Player: p, ObjectID: hcPoisonRangeID, ItemID: hcPoisonID}
	h.handlePoisonRange(rangeEvent)
	if !rangeEvent.Handled || !session.hasMessage("You decide not to put poison in the food.") {
		t.Fatal("poison range did not refuse the Carnillean side")
	}
	p81Delete(p, hcPoisonID, 1)

	// Alomone's hostile line transforms him; his death
	// (tracked actor only) advances to 6.
	h.ensureQuestNpcs(p)
	entry := h.actors[p]
	if entry == nil || entry.alomone == nil || entry.ceril == nil {
		t.Fatal("quest actors not spawned")
	}
	h.handleAlomoneLine(&game.NpcDialogueLineEvent{
		Player: p, NPC: entry.alomone, NPCID: hcAlomoneNPCID,
		Text: "You won't live long enough to see it!"})
	if !p81Flag(p, hcAlomoneHostil) {
		t.Fatal("alomone hostile flag not set")
	}
	// An untracked Alomone death does not advance.
	stranger := game.NewNPC(hcAlomone2NPCID, hcAlomoneTile)
	h.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: stranger, NpcID: hcAlomone2NPCID})
	p86Stage(t, h.quest, p, hcStageChosenSide, "untracked death")
	h.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: entry.alomone, NpcID: hcAlomone2NPCID})
	p86Stage(t, h.quest, p, hcStageFinishedSideTask, "alomone death")

	// Hideout chest gives the armour once.
	chest := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: hcHideoutChestID, Option: "search", HasOption: true}
	h.handleHideoutChest(chest)
	if !p81Has(p, hcArmourID, 1) {
		t.Fatal("hideout chest did not give the armour")
	}

	// Returning it: 5 coins, stage 7, partial scroll.
	coinsBefore := p.Inventory().GetAmount(coinsItemID)
	if got := p132Variant(h.selectVariant, p, hcCerilNPCID); got != "joining-the-carnillean-side-returning-the-armour" {
		t.Fatalf("ceril return variant = %q", got)
	}
	p86Stage(t, h.quest, p, hcStageReturnedArmour, "armour returned")
	if got := p.Inventory().GetAmount(coinsItemID) - coinsBefore; got != 5 {
		t.Fatalf("partial reward = %d coins, want 5", got)
	}
	if p81Has(p, hcArmourID, 1) {
		t.Fatal("armour not taken on return")
	}
	h.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: hcCerilNPCID, StepID: hcPartialScrollMessageID, Kind: "message"})
	f.processTicks(2)
	if text, ok := session.stringAt((hcCompletedGroup << 16) | hcCompletedNameChild); !ok ||
		!strings.Contains(text, "kind of") {
		t.Fatalf("partial scroll title = %q,%v", text, ok)
	}

	// Evidence cupboard starts the accusation transcript.
	h.handleEvidenceCupboard(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 2850, Option: "search", HasOption: true})
	if len(f.startRequests) == 0 ||
		f.startRequests[len(f.startRequests)-1].Variant != "joining-the-carnillean-side-accusing-the-butler" {
		t.Fatal("evidence cupboard did not start the accusation")
	}

	// Completion action: 1 QP, 2000 coins, Thieving XP.
	xpBefore := p.Skills().Experience(game.SkillThieving)
	coinsBefore = p.Inventory().GetAmount(coinsItemID)
	h.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: hcCerilNPCID, StepID: hcCarnilleanCompleteAction})
	p86Stage(t, h.quest, p, hcStageComplete, "completion")
	if got := p.Inventory().GetAmount(coinsItemID) - coinsBefore; got != 2000 {
		t.Fatalf("reward coins = %d, want 2000", got)
	}
	if got := p.Skills().Experience(game.SkillThieving) - xpBefore; got <= 0 {
		t.Fatalf("thieving xp gained = %d, want > 0", got)
	}
	if !p132JournalHas(h.journal(p, h.quest, hcStageComplete, nil), "exposed Butler Jones") {
		t.Fatal("complete journal lacks the Carnillean ending")
	}
	// Jones does not return after a Carnillean completion.
	h.ensureQuestNpcs(p)
	if h.actors[p].jones != nil {
		t.Fatal("jones respawned after Carnillean completion")
	}
}

func TestHazeelCultHazeelFlow(t *testing.T) {
	var h *hazeelCult
	f := newP132Fixture(t, func(rt *runtime, api *plugins.Api) {
		h = registerHazeelCult(rt, api)
	})
	p, session := newTestPlayer("hazeelCultist")
	h.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: hcCerilNPCID, Hook: hcStart})
	p132Variant(h.selectVariant, p, hcClivetNPCID)
	h.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: hcClivetNPCID, Option: "I'll help you."})
	p86Stage(t, h.quest, p, hcStageChosenSide, "hazeel choice")
	if h.side(p) != hcSideHazeel {
		t.Fatal("side is not Hazeel")
	}

	// Clivet hands over poison and the mark by message id.
	for _, step := range []string{"dWE8Mb", "6FjnaM"} {
		h.handleAction(&game.NpcDialogueActionEvent{
			Player: p, NPCID: hcClivetNPCID, StepID: step, Kind: "message"})
	}
	if !p81Has(p, hcPoisonID, 1) || !p81Has(p, hcMarkID, 1) {
		t.Fatal("message items not handed over")
	}
	if !p81Flag(p, hcMarkGivenKey) {
		t.Fatal("mark-given flag not set")
	}

	// Poison the range, then Alomone advances to 6.
	h.handlePoisonRange(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: hcPoisonRangeID, ItemID: hcPoisonID})
	p86Stage(t, h.quest, p, hcStagePoisonedFood, "poisoned")
	if p81Has(p, hcPoisonID, 1) {
		t.Fatal("poison not consumed")
	}
	if got := p132Variant(h.selectVariant, p, hcAlomoneNPCID); got != "the-scroll-talking-to-alomone" {
		t.Fatalf("alomone variant = %q", got)
	}
	p86Stage(t, h.quest, p, hcStageFinishedSideTask, "alomone scroll talk")

	// Crate key, secret wall transcript, scroll chest.
	h.handleCrate(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: hcCrateID, Option: "search", HasOption: true})
	if !p81Has(p, hcChestKeyID, 1) {
		t.Fatal("crate did not give the chest key")
	}
	p.SetLocation(game.Location{X: 2570, Y: 3271, Z: 1})
	h.handleSecretWall(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: hcSecretWallID, Option: "knock-at", HasOption: true,
		Location: hcHiddenLadderTile})
	if len(f.startRequests) == 0 ||
		f.startRequests[len(f.startRequests)-1].Variant != "the-scroll-using-the-knock-at-wall" {
		t.Fatal("secret wall did not start its transcript")
	}
	// The knock action step moves the player inside.
	h.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: hcCerilNPCID, StepID: hcHiddenRoomActionID})
	if p.Location() != hcHiddenRoomTile {
		t.Fatalf("hidden room tile = %v, want %v", p.Location(), hcHiddenRoomTile)
	}
	h.handleScrollChestObject(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: hcScrollChestID, Option: "search", HasOption: true})
	if !p81Has(p, hcScrollID, 1) {
		t.Fatal("scroll chest did not give the scroll")
	}
	p86Stage(t, h.quest, p, hcStageReturnedArmour, "scroll found")

	// Hand the scroll to Alomone: complete, scroll taken.
	h.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: hcAlomoneNPCID, StepID: hcHazeelCompleteAction})
	p86Stage(t, h.quest, p, hcStageComplete, "hazeel completion")
	if p81Has(p, hcScrollID, 1) {
		t.Fatal("scroll not taken on completion")
	}
	if !session.hasMessage("You unlock the chest and find a scroll inside.") {
		t.Fatal("scroll chest message missing")
	}
	if !p132JournalHas(h.journal(p, h.quest, hcStageComplete, nil), "resurrect Lord Hazeel") {
		t.Fatal("complete journal lacks the Hazeel ending")
	}
}

func TestHazeelCultValvesAndRaft(t *testing.T) {
	var h *hazeelCult
	f := newP132Fixture(t, func(rt *runtime, api *plugins.Api) {
		h = registerHazeelCult(rt, api)
	})
	p, _ := newTestPlayer("hazeelValves")
	p.SetAttribute(hcValvesKey, hcValveInitial)
	if got := hcCorrectValves(hcValveInitial); got != 0 {
		t.Fatalf("initial correct valves = %d, want 0", got)
	}
	if got := hcCorrectValves(hcValveTarget); got != 5 {
		t.Fatalf("target correct valves = %d, want 5", got)
	}

	// Turning valve 1 right through the prompt.
	h.handleValve(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: hcValveIDs[0], Option: "turn", HasOption: true})
	title, options, pending := f.prompts.GetPending(p)
	if !pending || !strings.Contains(title, "turned to the left") || len(options) != 2 {
		t.Fatalf("valve prompt = %q %v %v", title, options, pending)
	}
	if !f.prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 1, 219) {
		t.Fatal("valve prompt choice not handled")
	}
	if got := p81Attr(p, hcValvesKey); got != hcValveInitial|1 {
		t.Fatalf("valves = %b, want %b", got, hcValveInitial|1)
	}

	// Raft before choosing a side starts Clivet's refusal.
	h.handleRaft(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: hcRaftID, Location: hcCaveRaftTile})
	if len(f.startRequests) == 0 ||
		f.startRequests[len(f.startRequests)-1].Variant != "starting-off-trying-to-use-the-raft" {
		t.Fatal("raft pre-choice did not start the refusal")
	}

	// One correct valve lands on the first island after
	// the fade ticks.
	h.quest.SetStage(p, hcStageChosenSide)
	p.SetLocation(hcCaveRaftTile)
	h.handleRaft(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: hcRaftID, Location: hcCaveRaftTile})
	f.processTicks(hcRaftCloseTicks + 1)
	if want := hcRaftStops[1].tile; p.Location() != want {
		t.Fatalf("raft landing = %v, want %v", p.Location(), want)
	}

	// All five correct reaches the hideout; a non-cave
	// raft returns to the cave.
	p.SetAttribute(hcValvesKey, hcValveTarget)
	p.SetLocation(hcCaveRaftTile)
	h.handleRaft(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: hcRaftID, Location: hcCaveRaftTile})
	f.processTicks(hcRaftCloseTicks + 1)
	if p.Location() != hcHideoutTile {
		t.Fatalf("hideout landing = %v, want %v", p.Location(), hcHideoutTile)
	}
	h.handleRaft(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: hcRaftID, Location: hcHideoutTile})
	f.processTicks(hcRaftCloseTicks + 1)
	if p.Location() != hcRaftReturnTile {
		t.Fatalf("raft return = %v, want %v", p.Location(), hcRaftReturnTile)
	}
}

func TestHazeelCultTravelAndConditions(t *testing.T) {
	var h *hazeelCult
	newP132Fixture(t, func(rt *runtime, api *plugins.Api) {
		h = registerHazeelCult(rt, api)
	})
	p, _ := newTestPlayer("hazeelTravel")

	travel := func(objectID int, option string, at game.Location) *plugins.ObjectInteractionEvent {
		event := &plugins.ObjectInteractionEvent{
			Player: p, ObjectID: objectID, Option: option, HasOption: true, Location: at}
		h.handleTravel(event)
		return event
	}
	if event := travel(hcCaveEntranceID, "enter", game.Location{}); !event.Handled ||
		p.Location() != hcSewerLanding {
		t.Fatalf("cave entrance = handled %v at %v", event.Handled, p.Location())
	}
	travel(hcSewerStairsID, "climb-up", game.Location{})
	if p.Location() != hcSewerStairsSurface {
		t.Fatalf("sewer stairs = %v", p.Location())
	}
	travel(hcMansionStairsUpID, "climb-up", game.Location{})
	if p.Location() != hcStairsUpTo {
		t.Fatalf("mansion stairs up = %v", p.Location())
	}

	// Conditions: scroll/mark/poison/combat answers.
	if got, ok := p132Condition(h.answerCondition, p, hcCerilNPCID,
		"if the player does not have the scroll", ""); !ok || !got {
		t.Fatalf("no-scroll condition = %v,%v", got, ok)
	}
	p81Give(p, hcScrollID, 1)
	if got, ok := p132Condition(h.answerCondition, p, hcCerilNPCID,
		"if the player has the scroll", ""); !ok || !got {
		t.Fatalf("has-scroll condition = %v,%v", got, ok)
	}
	if got, ok := p132Condition(h.answerCondition, p, hcGuardIDsFirst(),
		"the player is below level 10 combat", ""); !ok || !got {
		t.Fatalf("below-10 condition = %v,%v", got, ok)
	}
	// An unrelated NPC gets no answer.
	if _, ok := p132Condition(h.answerCondition, p, 9999,
		"if the player has the scroll", ""); ok {
		t.Fatal("condition answered for an unrelated NPC")
	}
}

func hcGuardIDsFirst() int { return 12045 }

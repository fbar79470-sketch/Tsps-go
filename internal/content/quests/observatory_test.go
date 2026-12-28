package quests

// Phase 132 worker C: Observatory Quest tests — hand-in
// chain, dungeon chests/guard/gate/stove, lens, warning
// box, telescope, constellation completion, wine, and
// the cutscene start/exit legs.

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func obsFixture(t *testing.T) (*p132Fixture, *observatoryQuest) {
	t.Helper()
	var o *observatoryQuest
	f := newP132Fixture(t, func(rt *runtime, api *plugins.Api) {
		o = registerObservatoryQuest(rt, api)
	})
	return f, o
}

func obsAction(p *game.Player, npcID int, stepID, kind string) *game.NpcDialogueActionEvent {
	return &game.NpcDialogueActionEvent{Player: p, NPCID: npcID, StepID: stepID, Kind: kind}
}

func TestObservatoryHandInChain(t *testing.T) {
	f, o := obsFixture(t)
	if o.quest.Key() != "observatory_quest" || o.quest.Def().QuestPoints != 2 {
		t.Fatalf("def = %+v, want observatory_quest 2 QP", o.quest.Def())
	}
	p, _ := newTestPlayer("observatoryChain")

	if got := p132Variant(o.selectVariant, p, obsProfessorNPCID); got != obsPage+"/starting-off" {
		t.Fatalf("professor variant = %q", got)
	}
	if got := p132Variant(o.selectVariant, p, obsAssistantNPCID); got != "Observatory assistant/before-observatory-quest" {
		t.Fatalf("assistant variant = %q", got)
	}

	// Start rolls a sign and sets stage 1.
	o.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: obsProfessorNPCID, Hook: obsStartHook})
	p86Stage(t, o.quest, p, obsStagePlanks, "start")
	if o.signOf(p) == nil {
		t.Fatal("no constellation rolled at start")
	}

	// Planks: variant by count, hand-in consumes three.
	p81Give(p, obsPlankID, 2)
	if got := p132Variant(o.selectVariant, p, obsProfessorNPCID); !strings.HasSuffix(got, "without-enough-planks") {
		t.Fatalf("two-plank variant = %q", got)
	}
	p81Give(p, obsPlankID, 1)
	o.handleAction(obsAction(p, obsProfessorNPCID, obsPlankHandInAction, ""))
	p86Stage(t, o.quest, p, obsStageBronze, "planks handed in")
	if p81Has(p, obsPlankID, 1) {
		t.Fatal("planks not consumed")
	}

	// Bronze, then glass (rolls the chest choice).
	p81Give(p, obsBronzeBarID, 1)
	o.handleAction(obsAction(p, obsProfessorNPCID, obsBronzeHandInAction, ""))
	p86Stage(t, o.quest, p, obsStageGlass, "bronze handed in")
	p81Give(p, obsMoltenGlassID, 1)
	o.handleAction(obsAction(p, obsProfessorNPCID, obsGlassHandInAction, ""))
	p86Stage(t, o.quest, p, obsStageMould, "glass handed in")
	if choice := o.chestChoice(p); choice < 0 || choice > 2 {
		t.Fatalf("chest choice = %d, want 0-2", choice)
	}

	// Mould return gives the glass back and stage 5.
	p81Give(p, obsLensMouldID, 1)
	o.handleAction(obsAction(p, obsProfessorNPCID, obsGlassReturnAction, ""))
	p86Stage(t, o.quest, p, obsStageLens, "mould returned")
	if !p81Has(p, obsMoltenGlassID, 1) {
		t.Fatal("molten glass not returned")
	}

	// Lens cast: mould + glass, two ticks.
	o.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: obsLensMouldID, UsedWithItemID: obsMoltenGlassID})
	f.processTicks(3)
	if !p81Has(p, obsLensID, 1) || p81Has(p, obsMoltenGlassID, 1) {
		t.Fatal("lens not cast from mould and glass")
	}

	// Gone-ahead message takes lens and mould, stage 6.
	o.handleAction(obsAction(p, obsProfessorNPCID, obsGoneAheadMessage, "message"))
	p86Stage(t, o.quest, p, obsStageTelescope, "lens handed over")
	if p81Has(p, obsLensID, 1) || p81Has(p, obsLensMouldID, 1) {
		t.Fatal("lens/mould not taken at gone-ahead")
	}
	f.processTicks(6) // fade around settles

	// Telescope view marks viewed; professor then offers
	// the completion branch.
	if !o.viewTelescope(p) {
		t.Fatal("telescope view refused at stage 6")
	}
	f.processTicks(3)
	if got := p132Variant(o.selectVariant, p, obsProfessorNPCID); got != obsPage+"/after-viewing-the-telescope" {
		t.Fatalf("post-view variant = %q", got)
	}

	// Constellation completion: pin Taurus for a known
	// reward (super strength (1)).
	p.SetAttribute(obsConstellationKey, "Taurus")
	xpBefore := p.Skills().Experience(game.SkillCrafting)
	o.handleAction(obsAction(p, obsProfessorNPCID, "b-a96m", ""))
	p86Stage(t, o.quest, p, obsStageComplete, "constellation completion")
	if !p81Has(p, obsUncutSapphireID, 1) {
		t.Fatal("uncut sapphire reward missing")
	}
	if !p81Has(p, 161, 1) {
		t.Fatal("Taurus reward (super strength) missing")
	}
	if got := p.Skills().Experience(game.SkillCrafting) - xpBefore; got <= 0 {
		t.Fatalf("crafting xp gained = %d, want > 0", got)
	}
	// Varp caps at 7 even at stage 8.
	if got := o.quest.VarpValue(obsStageClaimedWine, p); got != obsStageComplete {
		t.Fatalf("varp at stage 8 = %d, want 7", got)
	}

	// Assistant wine advances to 8, once.
	o.handleAction(obsAction(p, obsAssistantNPCID, obsWineMessage, "message"))
	p86Stage(t, o.quest, p, obsStageClaimedWine, "wine claimed")
	if !p81Has(p, obsJugOfWineID, 1) {
		t.Fatal("jug of wine not given")
	}
	if !p132JournalHas(o.journal(p, o.quest, obsStageComplete, nil), "QUEST COMPLETE") {
		t.Fatal("complete journal missing")
	}
}

func TestObservatoryDungeon(t *testing.T) {
	f, o := obsFixture(t)
	p, session := newTestPlayer("observatoryDungeon")
	o.quest.SetStage(p, obsStageMould)
	p.SetAttribute(obsChestChoiceKey, 1)

	// Open the key chest (choice 1): loc swaps a tick
	// later; search finds the key through the item box.
	chest := obsDungeonChests[1]
	object := game.NewGameObject(chest.closed, game.Location{X: 2360, Y: 9366, Z: 0}, 10, 0, nil)
	event := &plugins.ObjectInteractionEvent{
		Player: p, Object: object, ObjectID: chest.closed,
		Option: "open", HasOption: true, Location: object.Location()}
	o.handleObjectInteraction(event)
	if !event.Handled || !session.hasMessage(obsMsgOpenChest) {
		t.Fatal("chest open not handled")
	}
	f.processTicks(2)
	if len(f.objects) == 0 || f.objects[len(f.objects)-1].ID() != chest.open {
		t.Fatal("chest loc did not swap to its open form")
	}
	openObject := game.NewGameObject(chest.open, object.Location(), 10, 0, nil)
	o.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, Object: openObject, ObjectID: chest.open,
		Option: "search", HasOption: true, Location: object.Location()})
	f.processTicks(3)
	// The key arrives on the box continue: advance the
	// dialogue chain.
	if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() {
		manager.Advance()
	}
	if !p81Has(p, obsKitchenKeyID, 1) {
		t.Fatal("kitchen key not found in the marked chest")
	}

	// A wrong chest is empty.
	other := obsDungeonChests[0]
	o.searchChest(p, &other)
	f.processTicks(3)
	if !session.hasMessage(obsMsgEmptyChest) {
		t.Fatal("wrong chest was not empty")
	}

	// Gate: asleep guard refuses; prod wakes him; while
	// awake and free the gate still refuses; trapped
	// north of the gate it unlocks with the key.
	p.SetLocation(game.Location{X: 2327, Y: 9394, Z: 0})
	gate := &doors.DoorToggleEvent{Player: p, ObjectID: obsKitchenGateID}
	o.handleKitchenGate(gate)
	if !gate.Handled || !session.hasMessage(obsMsgGuardAsleep) {
		t.Fatal("gate did not refuse while the guard slept")
	}

	sleeper := game.NewNPC(obsSleepingGuardNPCID, game.Location{X: 2327, Y: 9398, Z: 0})
	sleeper.SetRegistered(true)
	sleeper.Visible = true
	if !o.prodSleepingGuard(&plugins.NpcInteractionEvent{
		Player: p, NPC: sleeper, NpcID: obsSleepingGuardNPCID, Action: "Prod"}) {
		t.Fatal("prod not handled")
	}
	f.processTicks(3)
	if sleeper.Visible {
		t.Fatal("sleeper still visible after the wake")
	}
	if o.awake == nil || o.awake.guard == nil {
		t.Fatal("goblin guard did not spawn")
	}
	gate = &doors.DoorToggleEvent{Player: p, ObjectID: obsKitchenGateID}
	o.handleKitchenGate(gate)
	if !gate.Handled || !session.hasMessage(obsMsgGuardAwake) {
		t.Fatal("gate did not refuse while the guard was awake")
	}

	// Trap him on the tile north of the gate.
	o.awake.guard.SetLocation(game.Location{X: obsGuardTrapX, Y: obsGuardTrapY, Z: 0})
	gate = &doors.DoorToggleEvent{Player: p, ObjectID: obsKitchenGateID}
	o.handleKitchenGate(gate)
	if gate.Handled {
		t.Fatal("gate still handled after the guard was trapped")
	}
	if p81Has(p, obsKitchenKeyID, 1) || !p81Flag(p, obsGateUnlockedKey) {
		t.Fatal("key not consumed / gate not unlocked")
	}
	if len(f.startRequests) == 0 ||
		f.startRequests[len(f.startRequests)-1].Variant != "unlocking-the-kitchen-gate" {
		t.Fatal("gate unlock transcript not started")
	}

	// Leaving the kitchen is never stopped.
	p.SetLocation(game.Location{X: 2327, Y: 9390, Z: 0})
	gate = &doors.DoorToggleEvent{Player: p, ObjectID: obsKitchenGateID}
	o.handleKitchenGate(gate)
	if gate.Handled {
		t.Fatal("leaving the kitchen was stopped")
	}

	// Stove gives the mould through its two boxes.
	o.inspectStove(p)
	for i := 0; i < 4; i++ {
		if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() {
			manager.Advance()
		}
		f.processTicks(3)
	}
	if !p81Has(p, obsLensMouldID, 1) {
		t.Fatal("stove did not give the lens mould")
	}
	// Second inspect: plain stove.
	o.inspectStove(p)
}

func TestObservatoryStairsWarningAndCutscene(t *testing.T) {
	f, o := obsFixture(t)
	// Transcript seam: the cutscene reads its lines by
	// position from entering-the-observatory.
	steps := make([]definition.DialogueStep, 17)
	for i := range steps {
		steps[i] = definition.DialogueStep{Text: "line", HasText: true}
	}
	steps[0] = definition.DialogueStep{Text: "~The Observatory~ professor at work", HasText: true}
	steps[3] = definition.DialogueStep{PlayerText: "Hi [player name]", HasPlayer: true}
	f.rt.transcripts = func(page string) *definition.TranscriptRecord {
		if page != obsPage {
			return nil
		}
		return &definition.TranscriptRecord{
			Name:     obsPage,
			Variants: map[string][]definition.DialogueStep{obsCutsceneVariant: steps},
		}
	}

	p, session := newTestPlayer("observatoryStairs")
	o.quest.SetStage(p, obsStageMould)

	// Surface stairs warn; proceed descends two ticks on.
	surface := game.NewGameObject(obsSurfaceStairsID, game.Location{X: 2458, Y: 3186, Z: 0}, 10, 0, nil)
	claim := &ladders.ClimbClaimEvent{Player: p, Object: surface, ObjectID: obsSurfaceStairsID}
	o.claimObservatoryClimb(claim)
	if !claim.Handled {
		t.Fatal("surface stairs not claimed")
	}
	click := &plugins.InterfaceActionClickEvent{
		Player: p, GroupID: obsDungeonWarning, HasGroupID: true,
		ChildID: obsWarningProceed, HasChildID: true}
	o.dungeonWarningClick(click)
	if !click.Handled {
		t.Fatal("warning proceed not handled")
	}
	f.processTicks(3)
	if p.Location() != obsDungeonNorthLanding {
		t.Fatalf("descent landing = %v, want %v", p.Location(), obsDungeonNorthLanding)
	}
	if got := p81Attr(p, obsWarningsKey); got != 1 {
		t.Fatalf("warning count = %d, want 1", got)
	}

	// North dungeon stairs lead back out.
	north := game.NewGameObject(obsDungeonStairsID, obsDungeonStairsNorth, 10, 0, nil)
	o.claimObservatoryClimb(&ladders.ClimbClaimEvent{
		Player: p, Object: north, ObjectID: obsDungeonStairsID})
	if p.Location() != obsSurfaceStairsLand {
		t.Fatalf("north stairs landing = %v", p.Location())
	}

	// First south climb at stage 6 plays the cutscene:
	// fade, rebuild into the copy, title box.
	o.quest.SetStage(p, obsStageTelescope)
	south := game.NewGameObject(obsDungeonStairsID, obsDungeonStairsSouth, 10, 0, nil)
	o.claimObservatoryClimb(&ladders.ClimbClaimEvent{
		Player: p, Object: south, ObjectID: obsDungeonStairsID})
	if !o.cutscene.active(p) {
		t.Fatal("cutscene did not start on the first climb")
	}
	f.processTicks(10)
	if o.cutscene.scenes.Get(p) == nil {
		t.Fatal("cutscene scene not open after the rebuild ticks")
	}
	// Title continue starts the camera tour segment;
	// drive the dialogue advances until the scene ends
	// or the tick budget runs out.
	for i := 0; i < 400 && o.cutscene.active(p); i++ {
		if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() {
			manager.Advance()
		}
		f.processTicks(1)
	}
	if o.cutscene.active(p) {
		t.Fatal("cutscene did not finish")
	}
	if !p81Flag(p, obsCutsceneSeenKey) {
		t.Fatal("cutscene-seen flag not set at the end")
	}
	if p.Location() != obsSceneExit {
		t.Fatalf("cutscene exit = %v, want %v", p.Location(), obsSceneExit)
	}
	_ = session

	// A later climb goes straight to the landing.
	o.claimObservatoryClimb(&ladders.ClimbClaimEvent{
		Player: p, Object: south, ObjectID: obsDungeonStairsID})
	if o.cutscene.active(p) || p.Location() != obsObservatoryLanding {
		t.Fatalf("repeat climb = active %v at %v", o.cutscene.active(p), p.Location())
	}
}

func TestObservatoryConditionsAndSigns(t *testing.T) {
	_, o := obsFixture(t)
	p, _ := newTestPlayer("observatorySigns")
	// Every sign's action resolves and models are unique.
	seen := map[int]bool{}
	for _, sign := range obsSigns {
		if obsSignByAction(sign.action) == nil {
			t.Fatalf("sign %s action unresolved", sign.name)
		}
		if seen[sign.model] {
			t.Fatalf("duplicate telescope model %d", sign.model)
		}
		seen[sign.model] = true
	}
	p.SetAttribute(obsConstellationKey, "Leo")
	if got, ok := p132Condition(o.answerCondition, p, obsProfessorNPCID,
		"if the player did see leo", ""); !ok || !got {
		t.Fatalf("did-see-leo = %v,%v", got, ok)
	}
	if got, ok := p132Condition(o.answerCondition, p, obsProfessorNPCID,
		"if the player did see aries", ""); !ok || got {
		t.Fatalf("did-see-aries = %v,%v", got, ok)
	}
	if got, ok := p132Condition(o.answerCondition, p, obsAssistantNPCID,
		"the player has asked the observatory assistant about his real name", ""); !ok || got {
		t.Fatalf("professor-name condition = %v,%v", got, ok)
	}
	o.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: obsAssistantNPCID, Text: "his name is Mambo-duna, actually"})
	// The flag lands in Before, which playback runs.
	// (handleDialogueLine only wraps it; simulate:)
	event := &game.NpcDialogueLineEvent{
		Player: p, NPCID: obsAssistantNPCID, Text: "his name is Mambo-duna"}
	o.handleDialogueLine(event)
	if event.Before != nil {
		event.Before()
	}
	if !p81Flag(p, obsProfessorNameKey) {
		t.Fatal("professor name flag not recorded")
	}
}

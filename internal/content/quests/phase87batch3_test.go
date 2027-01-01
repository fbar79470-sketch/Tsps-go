package quests

// Phase 87 batch 3 tests: Witch's House, Holy Grail, Sea
// Slug and Rag and Bone Man I — start gates, progression,
// completion/rewards/journals, and bespoke legs (boxes,
// mouse, experiment, Nora; Titan, sacks, feather, whistle;
// paste, crossings, Kent's grab, torch, panel, crane, boat
// repair; bones, boiler, wish-list, drop verdicts).

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func p87b3Variant(selectFn func(*plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice, p *game.Player, npcID int) string {
	return p86Variant(selectFn(&plugins.NpcDialogueContext{Player: p, NpcID: npcID}))
}

func p87b3Action(p *game.Player, npcID int, stepID string) *game.NpcDialogueActionEvent {
	return &game.NpcDialogueActionEvent{Player: p, NPCID: npcID, StepID: stepID}
}

func p87b3Message(p *game.Player, npcID int, stepID string) *game.NpcDialogueActionEvent {
	return &game.NpcDialogueActionEvent{Player: p, NPCID: npcID, StepID: stepID, Kind: "message"}
}

func p87b3Fill(p *game.Player) {
	for i := 0; p81FreeSlots(p) > 0; i++ {
		p81Give(p, 20000+i, 1)
	}
}

func p87b3Clear(p *game.Player) {
	for i := 0; i < 200; i++ {
		p81Delete(p, 20000+i, 1)
	}
}

// p87b3Record subscribes to custom events the quests
// emit through their api (the harness emit wrapper only
// sees the runtime's own emits).
func p87b3Record(h *harness, names ...string) map[string][]any {
	seen := map[string][]any{}
	for _, name := range names {
		name := name
		h.hub.SubscribeCustomEvent(name, func(payload any) {
			seen[name] = append(seen[name], payload)
		})
	}
	return seen
}

func p87b3Condition(answer func(*plugins.NpcDialogueConditionEvent) *bool, p *game.Player, npcID int, text string) (bool, bool) {
	got := answer(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: npcID},
		Text:               text})
	if got == nil {
		return false, false
	}
	return *got, true
}

func TestPhase87Batch3Registered(t *testing.T) {
	h := newHarness(t)
	registered := h.rt.registeredQuests()
	if len(registered) != 198 {
		t.Fatalf("registered quests = %d, want 198", len(registered))
	}
	points := 0
	for _, key := range []string{"witchs_house", "holy_grail", "sea_slug", "rag_and_bone_man_i"} {
		quest := h.rt.questByKey(key)
		if quest == nil {
			t.Fatalf("quest %s not registered", key)
		}
		points += quest.Def().QuestPoints
	}
	if points != 8 {
		t.Fatalf("batch 3 quest points = %d, want 8", points)
	}
	if last := registered[len(registered)-1]; last.Key() != "shield_of_arrav" {
		t.Fatalf("last registered = %s, want shield_of_arrav", last.Key())
	}
	if h.rt.witchsHouse == nil || h.rt.holyGrail == nil ||
		h.rt.seaSlug == nil || h.rt.ragAndBoneManI == nil {
		t.Fatal("runtime handles not set")
	}
}

// ---- Witch's House ----

func TestWitchsHouseFlow(t *testing.T) {
	h := newHarness(t)
	w := h.rt.witchsHouse
	if w == nil || w.quest == nil {
		t.Fatal("witch's house not registered")
	}
	p, session := newTestPlayer("witchsHouseFlow")
	clock := &p87Clock{}
	variant := func() string { return p87b3Variant(w.selectVariant, p, whBoyNPCID) }

	// Journal and variants before the start.
	if !p85JournalHas(w.journal(p, w.quest, 0, nil), "level 53 enemy") {
		t.Fatal("stage 0 journal lacks the level 53 warning")
	}
	if got := variant(); got != whPage+"/getting-started" {
		t.Fatalf("boy variant = %q, want getting-started", got)
	}
	// Combat condition: a fresh player is below 10.
	if got, ok := p87b3Condition(w.answerCondition, p, whBoyNPCID,
		"the player is below level 10 combat"); !ok || !got {
		t.Fatalf("below-10 condition = %v,%v, want true,true", got, ok)
	}
	// Front door refuses the unstarted.
	p.SetLocation(game.Location{X: 2899, Y: 3468, Z: 0})
	door := &doors.DoorToggleEvent{Player: p, ObjectID: whFrontDoorObjectID}
	w.handleDoorToggle(door)
	if !door.Handled || !session.hasMessage("It would be rude to break into this house.") {
		t.Fatal("front door did not refuse the unstarted player")
	}

	// Start.
	w.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: whBoyNPCID, Hook: whStartHook})
	p86Stage(t, w.quest, p, whStageStarted, "start hook")
	if got := variant(); got != whPage+"/getting-started-talking-to-him-again" {
		t.Fatalf("boy variant = %q, want talking-to-him-again", got)
	}
	// Locked front door without the key, open with it.
	door = &doors.DoorToggleEvent{Player: p, ObjectID: whFrontDoorObjectID}
	w.handleDoorToggle(door)
	if !door.Handled || !session.hasMessage("This door is locked.") {
		t.Fatal("front door did not refuse without the key")
	}
	w.searchPottedPlant(p)
	if !w.held(p, whDoorKeyItemID) {
		t.Fatal("potted plant did not give the door key")
	}
	door = &doors.DoorToggleEvent{Player: p, ObjectID: whFrontDoorObjectID}
	w.handleDoorToggle(door)
	if door.Handled {
		t.Fatal("front door refused with the key held")
	}
	// Searching again goes to the transcript.
	var started []string
	h.startHandled = func(req *game.StartNamedRequest) {
		started = append(started, req.VariantPage+"/"+req.Variant)
		req.Handled = true
	}
	w.searchPottedPlant(p)
	if len(started) != 1 || !strings.Contains(started[0], "with-a-key-already") {
		t.Fatalf("plant re-search started %v", started)
	}
	h.startHandled = nil

	// Basement ladder claims land on the live tiles.
	seen := p87b3Record(h, "ladders:climbDown")
	claim := &ladders.ClimbClaimEvent{Player: p, ObjectID: whLadderDownObjectID}
	w.claimBasementLadder(claim)
	if !claim.Handled {
		t.Fatal("basement ladder not claimed")
	}
	emitted := seen["ladders:climbDown"]
	if len(emitted) != 1 {
		t.Fatalf("climbDown emitted %d times, want 1", len(emitted))
	}
	if climb, ok := emitted[0].(*ladders.ClimbEvent); !ok ||
		climb.Destination == nil || *climb.Destination != whBasementTile {
		t.Fatalf("climbDown destination = %+v", emitted[0])
	}

	// Boxes: wrong room is a no-op, full bag finds
	// nothing, rolls are deterministic.
	boxLoc := whBasementBoxes[0]                         // west room
	p.SetLocation(game.Location{X: 2906, Y: 9872, Z: 0}) // east room
	event := p87Object(p, whBoxesObjectID, boxLoc, "Search")
	w.handleObjectInteraction(event)
	if event.Handled {
		t.Fatal("boxes searched from the wrong room")
	}
	p.SetLocation(game.Location{X: 2900, Y: 9873, Z: 0}) // west room
	p87b3Fill(p)
	event = p87Object(p, whBoxesObjectID, boxLoc, "Search")
	w.handleObjectInteraction(event)
	if !event.Handled || !session.hasMessage(whBoxesNothingMsg) {
		t.Fatal("full-bag boxes search did not find nothing")
	}
	p87b3Clear(p)
	w.random = func() float64 { return 0 } // nothing row
	event = p87Object(p, whBoxesObjectID, boxLoc, "Search")
	w.handleObjectInteraction(event)
	if w.held(p, whGlovesItemID) {
		t.Fatal("nothing roll gave gloves")
	}
	w.random = func() float64 { return 0.999 } // gloves row
	event = p87Object(p, whBoxesObjectID, boxLoc, "Search")
	w.handleObjectInteraction(event)
	if !w.held(p, whGlovesItemID) ||
		!session.hasMessage("You find a pair of leather gloves in the bottom of one of the boxes!") {
		t.Fatal("gloves roll did not give gloves")
	}

	// Gate shock bare-handed; gloves let the player pass.
	hitpoints := p.Skills().CurrentLevel(game.SkillHitpoints)
	gate := &doors.DoorToggleEvent{Player: p, ObjectID: whGateObjectID}
	w.handleDoorToggle(gate)
	if !gate.Handled || !session.hasMessage("As your hands touch the gate you feel a shock.") {
		t.Fatal("gate did not shock bare hands")
	}
	clock.ticks(h, 2)
	p.GetCombat().HitQueue().Process(1000)
	if got := p.Skills().CurrentLevel(game.SkillHitpoints); got >= hitpoints {
		t.Fatalf("hitpoints after shock = %d, want below %d", got, hitpoints)
	}
	p.Equipment().SetItem(game.HandsSlot, game.NewItem(whGlovesItemID, 1))
	gate = &doors.DoorToggleEvent{Player: p, ObjectID: whGateObjectID}
	w.handleDoorToggle(gate)
	if gate.Handled {
		t.Fatal("gate refused gloved hands")
	}

	// Cupboard: the magnet a tick later, stage 2. A full
	// bag does not advance.
	p2, session2 := newTestPlayer("witchsHouseFull")
	w.quest.SetStage(p2, whStageStarted)
	p87b3Fill(p2)
	cupboard := p87Object(p2, whCupboardShutObjectID,
		game.Location{X: 2900, Y: 9876, Z: 0}, "Open")
	w.handleObjectInteraction(cupboard)
	clock.ticks(h, 2)
	if w.held(p2, whMagnetItemID) || w.quest.GetStage(p2) != whStageStarted ||
		!session2.hasMessage(whFullInventoryMsg) {
		t.Fatal("full-bag cupboard advanced or gave the magnet")
	}
	cupboard = p87Object(p, whCupboardShutObjectID,
		game.Location{X: 2900, Y: 9876, Z: 0}, "Open")
	w.handleObjectInteraction(cupboard)
	clock.ticks(h, 2)
	if !w.held(p, whMagnetItemID) {
		t.Fatal("cupboard did not give the magnet")
	}
	p86Stage(t, w.quest, p, whStageFoundMagnet, "magnet")
	if !p85JournalHas(w.journal(p, w.quest, whStageFoundMagnet, nil), "magnet") {
		t.Fatal("stage 2 journal lacks the magnet")
	}

	// Back door locked until the mouse carries the magnet.
	p.SetLocation(game.Location{X: 2903, Y: 3467, Z: 0})
	back := &doors.DoorToggleEvent{Player: p, ObjectID: whBackDoorObjectID}
	w.handleDoorToggle(back)
	if !back.Handled || !session.hasMessage("The door is locked.") {
		t.Fatal("back door did not refuse before the mouse")
	}
	// Cheese on the hole: the mouse runs out a tick later.
	p81Give(p, whCheeseItemID, 1)
	use := p87ItemOnObject(p, whCheeseItemID, whMouseHoleObjectID,
		game.Location{X: 2903, Y: 3466, Z: 0})
	w.handleItemOnObject(use)
	if !use.Handled || w.held(p, whCheeseItemID) {
		t.Fatal("cheese not consumed by the hole")
	}
	clock.ticks(h, 2)
	mouse := w.mouseBy[p]
	if mouse == nil || mouse.ContentID() != whMouseNPCID {
		t.Fatal("mouse did not run out")
	}
	// Magnet on the mouse unlocks the back door.
	onNpc := &plugins.PluginItemOnNpcEvent{
		Player: p, ItemID: whMagnetItemID, Target: mouse}
	w.handleItemOnNpc(onNpc)
	if !onNpc.Handled || w.held(p, whMagnetItemID) || w.mouseBy[p] != nil {
		t.Fatal("magnet on mouse did not consume both")
	}
	p86Stage(t, w.quest, p, whStageUnlockedBack, "mouse")
	back = &doors.DoorToggleEvent{Player: p, ObjectID: whBackDoorObjectID}
	w.handleDoorToggle(back)
	if back.Handled {
		t.Fatal("back door refused after the mouse")
	}

	// Diary read: stage 5 and the book opens.
	p81Give(p, whDiaryItemID, 1)
	read := &plugins.PluginItemActionEvent{
		Player: p, ItemID: whDiaryItemID, Option: "Read"}
	w.handleItemAction(read)
	if !read.Handled {
		t.Fatal("diary read not handled")
	}
	p86Stage(t, w.quest, p, whStageReadDiary, "diary")
	if h.rt.bookOf(p) == nil {
		t.Fatal("diary book did not open")
	}

	// Fountain shed key, once only.
	w.searchFountain(p)
	if !w.held(p, whShedKeyItemID) {
		t.Fatal("fountain did not give the shed key")
	}
	w.searchFountain(p)
	if p.Inventory().GetAmount(whShedKeyItemID) != 1 {
		t.Fatal("fountain gave a second shed key")
	}

	// Shed door wants the key; entering spawns the
	// experiment.
	p3, session3 := newTestPlayer("witchsHouseShed")
	w.quest.SetStage(p3, whStageReadDiary)
	p3.SetLocation(game.Location{X: 2932, Y: 3462, Z: 0})
	shed := &doors.DoorToggleEvent{Player: p3, ObjectID: whShedDoorObjectID}
	w.handleDoorToggle(shed)
	if !shed.Handled || !session3.hasMessage("The shed door is locked.") {
		t.Fatal("shed door did not refuse without the key")
	}
	p.SetLocation(game.Location{X: 2932, Y: 3462, Z: 0})
	shed = &doors.DoorToggleEvent{Player: p, ObjectID: whShedDoorObjectID}
	w.handleDoorToggle(shed)
	if shed.Handled {
		t.Fatal("shed door refused with the key")
	}
	experiment := w.experimentBy[p]
	if experiment == nil || experiment.ContentID() != whExperimentNPCIDs[0] {
		t.Fatal("experiment did not spawn on shed entry")
	}

	// Ball pickup before the defeat: handled, weakened.
	p.Skills().SetCurrentLevel(game.SkillAttack, 50, true)
	pickup := &plugins.GroundItemPickupEvent{
		Player: p, GroundItemID: whBallItemID, Location: whBallSpawnTile}
	w.handleBallPickup(pickup)
	if !pickup.Handled ||
		!session.hasMessage("The shapeshifter glares at you. You feel slightly weakened.") {
		t.Fatal("ball pickup not refused with the glare")
	}
	if got := p.Skills().CurrentLevel(game.SkillAttack); got != 46 {
		t.Fatalf("attack after glare = %d, want 46", got)
	}

	// The four forms die into each other; the last stays
	// dead at stage 6.
	for form := 0; form < len(whExperimentNPCIDs); form++ {
		current := w.experimentBy[p]
		if current == nil || current.ContentID() != whExperimentNPCIDs[form] {
			t.Fatalf("form %d not tracked", form)
		}
		death := &plugins.NpcBeforeDeathEvent{NPC: current}
		w.handleExperimentBeforeDeath(death)
		if form < len(whExperimentNPCIDs)-1 && !death.PreventDeath {
			t.Fatalf("form %d death not prevented", form)
		}
		if !session.hasMessage(whFormMessages[form][0]) {
			t.Fatalf("form %d message missing", form)
		}
	}
	p86Stage(t, w.quest, p, whStageDefeated, "experiment")
	if w.experimentBy[p] != nil {
		t.Fatal("experiment still tracked after the last form")
	}
	// Ball pickup is free now.
	pickup = &plugins.GroundItemPickupEvent{
		Player: p, GroundItemID: whBallItemID, Location: whBallSpawnTile}
	w.handleBallPickup(pickup)
	if pickup.Handled {
		t.Fatal("ball pickup refused after the defeat")
	}

	// Nora: sight, hedge clipping, and the catch.
	nora := game.NewNPC(whNoraNPCID, game.Location{X: 2910, Y: whNoraRow, Z: 0})
	p.SetLocation(game.Location{X: 2912, Y: whNoraRow, Z: 0})
	if !w.noraSees(nora, p) {
		t.Fatal("Nora does not see a player two tiles away")
	}
	p.SetLocation(game.Location{X: 2915, Y: whNoraRow, Z: 0})
	if w.noraSees(nora, p) {
		t.Fatal("Nora sees beyond three tiles")
	}
	p.SetLocation(game.Location{X: 2912, Y: whNoraRow, Z: 0})
	h.rt.clipping = func(x, y, z int) int32 {
		if x == 2911 && y == whNoraRow {
			return game.ProjectileTileBlocked
		}
		return 0
	}
	if w.noraSees(nora, p) {
		t.Fatal("Nora sees through a tall hedge")
	}
	h.rt.clipping = nil
	p81Give(p, whBallItemID, 1)
	w.catchPlayer(nora, p)
	clock.ticks(h, whCaughtTeleportTicks+1)
	if p.Location() != whCaughtTile {
		t.Fatalf("caught player at %v, want %v", p.Location(), whCaughtTile)
	}
	if w.held(p, whBallItemID) || w.held(p, whShedKeyItemID) {
		t.Fatal("catch did not take the ball and shed key")
	}
	p86Stage(t, w.quest, p, whStageDefeated, "catch keeps stage")

	// Completion: the ball only, 4 QP, Hitpoints XP.
	p81Give(p, whBallItemID, 1)
	if got := variant(); got != whPage+"/finishing-up" {
		t.Fatalf("boy variant with ball = %q, want finishing-up", got)
	}
	before := p.Skills().Experience(game.SkillHitpoints)
	w.handleAction(p87b3Action(p, whBoyNPCID, whCompleteActionID))
	p86Stage(t, w.quest, p, whStageComplete, "complete")
	if w.held(p, whBallItemID) {
		t.Fatal("ball not taken on completion")
	}
	if got := session.GetVarp(questPointsVarp); got != 4 {
		t.Fatalf("quest points = %d, want 4", got)
	}
	if got := p.Skills().Experience(game.SkillHitpoints) - before; got != whRewardHitpointsXP {
		t.Fatalf("hitpoints XP = %d, want %d", got, whRewardHitpointsXP)
	}
	if !p85JournalHas(w.journal(p, w.quest, whStageComplete, nil), "QUEST COMPLETE") {
		t.Fatal("complete journal lacks QUEST COMPLETE")
	}
	if got := variant(); got != "Boy/after-witch-s-house" {
		t.Fatalf("boy variant after = %q", got)
	}
}

// ---- Holy Grail ----

func TestHolyGrailFlow(t *testing.T) {
	h := newHarness(t)
	g := h.rt.holyGrail
	if g == nil || g.quest == nil {
		t.Fatal("holy grail not registered")
	}
	p, session := newTestPlayer("holyGrailFlow")
	arthur := 3531
	variant := func(npcID int) string { return p87b3Variant(g.selectVariant, p, npcID) }
	choose := func(npcID int, option string) {
		g.handleChoice(&game.NpcDialogueChoiceEvent{
			Player: p, NPCID: npcID, Option: option})
	}

	// Arthur and Merlin defer to Merlin's Crystal.
	if got := variant(arthur); got != "" {
		t.Fatalf("arthur variant before prereq = %q, want deferral", got)
	}
	if got := variant(3529); got != "" {
		t.Fatalf("merlin variant before prereq = %q, want deferral", got)
	}
	choose(arthur, "Yes.")
	p86Stage(t, g.quest, p, 0, "start before prereq")
	p86Complete(t, h, p, "merlins_crystal")
	if got := variant(arthur); got != hgPage+"/starting-off" {
		t.Fatalf("arthur variant = %q, want starting-off", got)
	}
	// Attack gate.
	choose(arthur, "Yes.")
	p86Stage(t, g.quest, p, 0, "attack gate")
	if !session.hasMessage("You need an Attack level of at least 20 to start this quest.") {
		t.Fatal("attack gate message missing")
	}
	p.Skills().SetMaxLevel(game.SkillAttack, 20)
	choose(arthur, "Yes.")
	p86Stage(t, g.quest, p, hgStageStarted, "start")
	if !p85JournalHas(g.journal(p, g.quest, hgStageStarted, nil), "Merlin") {
		t.Fatal("stage 2 journal lacks Merlin")
	}
	// Knights only during the quest.
	if got := variant(3519); got != hgPage+"/asking-the-other-knights-talking-to-sir-lancelot" {
		t.Fatalf("lancelot variant = %q", got)
	}
	// Merlin advances 2 -> 3, the High Priest 3 -> 4.
	if got := variant(3529); got != hgPage+"/talking-to-merlin" {
		t.Fatalf("merlin variant = %q", got)
	}
	p86Stage(t, g.quest, p, hgStageSpokenMerlin, "merlin")
	if got := variant(4062); got != hgPage+"/talking-to-the-high-priest-of-entrana" {
		t.Fatalf("high priest variant = %q", got)
	}
	p86Stage(t, g.quest, p, hgStageSpokenCrone, "high priest")

	// Conditions.
	cond := func(text string) (bool, bool) {
		return p87b3Condition(g.answerCondition, p, hgGalahadNPCID, text)
	}
	if got, ok := cond("the player's combat level is less than 50"); !ok || !got {
		t.Fatalf("combat condition = %v,%v", got, ok)
	}
	if got, ok := cond("the player does not have the whistle"); !ok || !got {
		t.Fatalf("whistle condition = %v,%v", got, ok)
	}
	if got, ok := cond("the player loses the feather"); !ok || !got {
		t.Fatalf("feather condition = %v,%v", got, ok)
	}
	if got, ok := cond("the player rings the grail bell but is not by the bricks"); !ok || !got {
		t.Fatalf("bell condition = %v,%v", got, ok)
	}
	if _, ok := p87b3Condition(g.answerCondition, p, 9999,
		"the player does not have the whistle"); ok {
		t.Fatal("condition answered for a foreign NPC")
	}

	// Napkin, feather and tea receives; the tea diary task.
	g.handleAction(p87b3Action(p, hgGalahadNPCID, hgNapkinActionID))
	g.handleAction(p87b3Action(p, hgGalahadNPCID, hgNapkinActionID))
	if p.Inventory().GetAmount(hgNapkinItemID) != 1 {
		t.Fatal("napkin not given exactly once")
	}
	g.handleAction(p87b3Action(p, hgGalahadNPCID, hgFeatherActionID))
	if !g.hasItem(p, hgFeatherItemID) {
		t.Fatal("feather not given")
	}
	seen := p87b3Record(h, "diary:task")
	tea := p87b3Message(p, hgGalahadNPCID, "UM_Nt9")
	g.handleAction(tea)
	if !g.hasItem(p, hgCupOfTeaItemID) {
		t.Fatal("tea not given")
	}
	if tea.Box == nil || !tea.Box.Statement {
		t.Fatal("tea message not boxed as a statement")
	}
	tasks := seen["diary:task"]
	if len(tasks) != 1 {
		t.Fatalf("diary:task emitted %d times, want 1", len(tasks))
	}
	if payload, ok := tasks[0].(map[string]any); !ok ||
		payload["diary"] != "kandarin" ||
		payload["task"] != "have-galahad-make-you-a-cup-of-tea" {
		t.Fatalf("diary:task payload = %v", tasks[0])
	}

	// Feather directions.
	blow := func() bool {
		event := &plugins.PluginItemActionEvent{Player: p, ItemID: hgFeatherItemID}
		return g.blowFeather(event)
	}
	p.SetLocation(hgSacksTile)
	if !blow() || !session.hasMessage("The feather points at the sacks.") {
		t.Fatal("feather in the house did not point at the sacks")
	}
	p.SetLocation(game.Location{X: 2957, Y: 3506, Z: 0})
	blow()
	if !session.hasMessage("The feather points to somewhere nearby.") {
		t.Fatal("feather nearby message missing")
	}
	p.SetLocation(game.Location{X: 2856, Y: 3400, Z: 0})
	blow()
	if !session.hasMessage("The feather points to the northeast.") {
		t.Fatalf("feather compass message missing in %v", session.messages)
	}
	p.SetLocation(game.Location{X: 2900, Y: 3400, Z: 1})
	blow()
	if !session.hasMessage("The feather doesn't seem to work here...") {
		t.Fatal("feather plane refusal missing")
	}

	// Whistle outside its area: the statement, no move.
	p.SetLocation(game.Location{X: 2900, Y: 3400, Z: 0})
	whistle := &plugins.PluginItemActionEvent{Player: p, ItemID: hgWhistleItemID}
	if !g.blowWhistle(whistle) || p.Location().X != 2900 {
		t.Fatal("whistle moved the player outside its area")
	}

	// Bell leaving: no ground manager in the harness, but
	// the choice leg must not panic and the bricks
	// condition flips at the bricks.
	choose(hgFishermanNPCID, hgFishermanBellOption)
	p.SetLocation(hgBrickTiles[0])
	if got, ok := cond("the player is at least four tiles by the dismantled bricks"); !ok || !got {
		t.Fatalf("bricks condition = %v,%v", got, ok)
	}

	// The Titan: last hitter without Excalibur regenerates;
	// with it, stage 7 and the bridge crossing.
	titan := game.NewNPC(hgTitanNPCID, hgTitanTile)
	titan.SetRegistered(true)
	_ = titan.GetCombat() // bind combat identity for AsNPC/AsPlayer
	_ = p.GetCombat()
	p.SetLocation(game.Location{X: 2793, Y: 4722, Z: 0}) // east bank
	g.trackTitanHit(&plugins.CombatHitDamageEvent{
		Attacker: &p.Mobile, Target: &titan.Mobile, Damage: 5})
	death := &plugins.NpcBeforeDeathEvent{NPC: titan}
	g.handleTitanDeath(death)
	if !death.PreventDeath {
		t.Fatal("titan died without Excalibur")
	}
	if !session.hasMessage("Maybe you need something more to beat the titan?") {
		t.Fatal("titan regenerate message missing")
	}
	p86Stage(t, g.quest, p, hgStageSpokenCrone, "titan regenerate")
	p.Equipment().SetItem(game.WeaponSlot, game.NewItem(excaliburItemID, 1))
	g.trackTitanHit(&plugins.CombatHitDamageEvent{
		Attacker: &p.Mobile, Target: &titan.Mobile, Damage: 5})
	death = &plugins.NpcBeforeDeathEvent{NPC: titan}
	g.handleTitanDeath(death)
	if death.PreventDeath {
		t.Fatal("titan survived Excalibur")
	}
	p86Stage(t, g.quest, p, hgStageDefeated, "titan defeated")
	if p.Location() != hgBridgeWestTile {
		t.Fatalf("bridge crossing landed at %v, want %v", p.Location(), hgBridgeWestTile)
	}
	if !session.hasMessage("Well done! You have defeated the Black Knight Titan!") {
		t.Fatal("titan defeated message missing")
	}

	// Fisher King son choice: 7 -> 8.
	choose(hgFisherKingNPCID, hgFisherKingSonOption)
	p86Stage(t, g.quest, p, hgStageFinding, "fisher king son")

	// Sacks: prod, then open with the feather at stage 8.
	prod := p87Object(p, 0, hgSacksTile, "Prod")
	if !g.prodSacks(prod) || !prod.Handled {
		t.Fatal("sacks prod not handled")
	}
	open := p87Object(p, 0, hgSacksTile, "Open")
	if !g.openSacks(open) || !open.Handled {
		t.Fatal("sacks open not handled")
	}
	percival := g.percivalBy[p]
	if percival == nil || percival.ContentID() != hgSirPercivalNPCID {
		t.Fatal("percival did not spawn from the sacks")
	}
	if !g.percivalRevealed(p) {
		t.Fatal("percival revealed attribute not set")
	}
	if got, ok := cond("the player attempts to open the sack"); !ok || !got {
		t.Fatalf("opening-sack condition = %v,%v", got, ok)
	}
	g.handleAction(p87b3Message(p, hgSirPercivalNPCID, hgSackOpenedMsgID))
	if got, ok := cond("the player attempts to open the sack"); !ok || got {
		t.Fatalf("opening-sack condition after = %v,%v", got, ok)
	}

	// Whistle hand-in message: whistle gone, stage 9.
	p81Give(p, hgWhistleItemID, 1)
	g.handleAction(p87b3Message(p, hgSirPercivalNPCID, "xUC5cW"))
	if g.hasItem(p, hgWhistleItemID) {
		t.Fatal("whistle not taken on hand-in")
	}
	p86Stage(t, g.quest, p, hgStageGivenWhistle, "whistle hand-in")

	// Grail pickup: duplicate refused.
	p81Give(p, hgGrailItemID, 1)
	pickup := &plugins.GroundItemPickupEvent{Player: p, GroundItemID: hgGrailItemID}
	g.pickUpGrail(pickup)
	if !pickup.Handled {
		t.Fatal("duplicate grail pickup not refused")
	}
	p2, _ := newTestPlayer("holyGrailEarly")
	g.quest.SetStage(p2, hgStageFinding)
	pickup = &plugins.GroundItemPickupEvent{Player: p2, GroundItemID: hgGrailItemID}
	g.pickUpGrail(pickup)
	if !pickup.Handled {
		t.Fatal("early grail pickup not refused")
	}

	// Fairy ring BJR: rewritten before stage 9 only.
	dest := game.Location{X: 2666, Y: 4714, Z: 0}
	ring := &FairyRingDestinationEvent{Player: p2, Code: "BJR", Destination: &dest}
	g.resolveFairyRingDestination(ring)
	if ring.Destination.X != 2666+hgRealmOffsetX {
		t.Fatalf("BJR destination = %v, want withered realm", ring.Destination)
	}
	dest = game.Location{X: 2666, Y: 4714, Z: 0}
	ring = &FairyRingDestinationEvent{Player: p, Code: "BJR", Destination: &dest}
	g.resolveFairyRingDestination(ring)
	if ring.Destination.X != 2666 {
		t.Fatalf("BJR destination after stage 9 = %v, want restored", ring.Destination)
	}

	// Completion: stage 9 + Grail, 2 QP, Prayer/Defence XP.
	beforePrayer := p.Skills().Experience(game.SkillPrayer)
	beforeDefence := p.Skills().Experience(game.SkillDefence)
	g.handleAction(p87b3Action(p, arthur, hgCompleteActionID))
	p86Stage(t, g.quest, p, hgStageComplete, "complete")
	if got := session.GetVarp(questPointsVarp); got != 2 {
		t.Fatalf("quest points = %d, want 2", got)
	}
	if got := p.Skills().Experience(game.SkillPrayer) - beforePrayer; got != hgRewardPrayerXP {
		t.Fatalf("prayer XP = %d, want %d", got, hgRewardPrayerXP)
	}
	if got := p.Skills().Experience(game.SkillDefence) - beforeDefence; got != hgRewardDefenceXP {
		t.Fatalf("defence XP = %d, want %d", got, hgRewardDefenceXP)
	}
	if !p85JournalHas(g.journal(p, g.quest, hgStageComplete, nil), "QUEST COMPLETE") {
		t.Fatal("complete journal lacks QUEST COMPLETE")
	}
	if got := variant(arthur); got != "King Arthur/standard-dialogue-after-completing-holy-grail" {
		t.Fatalf("arthur variant after = %q", got)
	}
}

// ---- Sea Slug ----

func p87b3SeaSlugFixture() *definition.TranscriptRecord {
	line := func(id, text string) definition.DialogueStep {
		return definition.DialogueStep{Type: "line", ID: id, Text: text, HasText: true}
	}
	message := func(id, text string) definition.DialogueStep {
		return definition.DialogueStep{Type: "message", ID: id, Text: text, HasText: true}
	}
	return &definition.TranscriptRecord{Variants: map[string][]definition.DialogueStep{
		ssKentFirstVariant: {
			line("", "Kent notices a sea slug in your torso."),
			line("", "Hey, wait!"),
			message(ssKentSlooopStep, "Slooop!"),
			message(ssKentPullsStep, "Kent pulls the slug off."),
			line("", "There you go."),
		},
		"freeing-kennith": {
			message(ssPanelSteps[0], "You kick the panel."),
			message(ssPanelSteps[1], "The panel rattles."),
			message(ssPanelSteps[2], "The panel falls out."),
		},
		ssCraneFarVariant: {
			message(ssCraneScrambleStep, "You scramble into the crane."),
			message(ssCraneBelowStep, "Kennith is below."),
		},
		"talking-to-holgart": {
			{Type: "action", ID: "u-qtrY", Steps: []definition.DialogueStep{
				{Type: "line", Presentation: "overhead", Text: "Nearly there.", HasText: true},
				{Type: "line", Presentation: "overhead", Text: "Done!", HasText: true},
			}},
		},
	}}
}

func TestSeaSlugFlow(t *testing.T) {
	h := newHarness(t)
	s := h.rt.seaSlug
	if s == nil || s.quest == nil {
		t.Fatal("sea slug not registered")
	}
	fixture := p87b3SeaSlugFixture()
	h.rt.transcripts = func(page string) *definition.TranscriptRecord {
		if page == ssPage {
			return fixture
		}
		return nil
	}
	var started []string
	h.startHandled = func(req *game.StartNamedRequest) {
		started = append(started, req.VariantPage+"/"+req.Variant)
		req.Handled = true
	}
	seen := p87b3Record(h, "ferries:travel", "sea-slug:holgart-boat", "ladders:climbUp")
	p, session := newTestPlayer("seaSlugFlow")
	clock := &p87Clock{}
	variant := func(npcID int) string { return p87b3Variant(s.selectVariant, p, npcID) }
	holgart := 5068

	if !p85JournalHas(s.journal(p, s.quest, 0, nil), "Firemaking") {
		t.Fatal("stage 0 journal lacks the Firemaking requirement")
	}
	if got := variant(ssCarolineNPCID); got != ssPage+"/starting-off" {
		t.Fatalf("caroline variant = %q", got)
	}
	if got := variant(holgart); got != "" {
		t.Fatalf("holgart variant before start = %q, want nil", got)
	}
	s.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: ssCarolineNPCID, Hook: ssStartHook})
	p86Stage(t, s.quest, p, ssStageStarted, "start")
	// Holgart without paste: stage 2.
	if got := variant(holgart); got != ssPage+"/talking-to-holgart" {
		t.Fatalf("holgart variant = %q", got)
	}
	p86Stage(t, s.quest, p, ssStageNeedsSwampPaste, "holgart no paste")
	if !p85JournalHas(s.journal(p, s.quest, ssStageNeedsSwampPaste, nil), "swamp paste") {
		t.Fatal("stage 2 journal lacks swamp paste")
	}
	if got := variant(holgart); got != ssPage+"/talking-to-holgart-talking-to-holgart-again" {
		t.Fatalf("holgart again variant = %q", got)
	}
	p81Give(p, ssSwampPasteItemID, 1)
	if got := variant(holgart); got != ssPage+"/talking-to-holgart" {
		t.Fatalf("holgart with paste variant = %q", got)
	}
	s.handleAction(p87b3Action(p, holgart, ssSwampPasteGivenStep))
	p86Stage(t, s.quest, p, ssStageBoatRepaired, "paste hand-in")
	if s.held(p, ssSwampPasteItemID) {
		t.Fatal("swamp paste not consumed")
	}

	// Boat repair cutscene.
	p.SetLocation(game.Location{X: 2720, Y: 3305, Z: 0})
	s.handleAction(p87b3Action(p, holgart, ssBoatRepairActionID))
	clock.ticks(h, ssRepairOpen+1)
	if s.scenes.scenes.Get(p) == nil {
		t.Fatal("boat repair scene did not open")
	}
	clock.ticks(h, ssRepairEnd)
	if s.scenes.scenes.Get(p) != nil {
		t.Fatal("boat repair scene did not end")
	}
	if p.Location() != ssRepairExit {
		t.Fatalf("repair exit at %v, want %v", p.Location(), ssRepairExit)
	}
	foundHolgart := false
	for _, npc := range h.spawned {
		if npc.ContentID() == ssRepairHolgartInWater || npc.ContentID() == ssRepairHolgartAfloat {
			foundHolgart = true
		}
	}
	if !foundHolgart {
		t.Fatal("repair Holgart actor not spawned")
	}

	// Travel from the shore: ferries unclaimed, plain move.
	travel := &plugins.NpcInteractionEvent{Player: p, NpcID: holgart, Action: "Travel"}
	if !s.handleHolgartTravel(travel) {
		t.Fatal("holgart travel refused at the shore")
	}
	if p.Location() != ssPlatformTile {
		t.Fatalf("travel landed at %v, want platform", p.Location())
	}
	if len(seen["ferries:travel"]) != 1 || len(seen["sea-slug:holgart-boat"]) != 1 {
		t.Fatalf("crossing emits = %v", seen)
	}
	// Kennith: stage 3 -> 4 on variant selection.
	if got := variant(5062); got != ssPage+"/at-the-fishing-platform-talking-to-kennith" {
		t.Fatalf("kennith variant = %q", got)
	}
	p86Stage(t, s.quest, p, ssStageSpokenToKennith, "kennith")
	// Travel at the platform stage 4 sails to Kent.
	travel = &plugins.NpcInteractionEvent{Player: p, NpcID: holgart, Action: "Travel"}
	if !s.handleHolgartTravel(travel) || p.Location() != ssIslandTile {
		t.Fatalf("island travel landed at %v", p.Location())
	}
	p86Stage(t, s.quest, p, ssStageSailedToKent, "sail to kent")
	if got := variant(ssKentNPCID); got != ssPage+"/"+ssKentFirstVariant {
		t.Fatalf("kent variant = %q", got)
	}

	// Kent's grab: hold, wait line, squash, messages, last
	// line, release.
	builder := game.NewDialogueChainBuilder()
	builder.Add(game.NewStatementDialogue(0, "Kent notices a sea slug in your torso."))
	p.GetDialogueManager().StartDialogues(builder)
	kent := game.NewNPC(ssKentNPCID, game.Location{X: 2795, Y: 3320, Z: 0})
	kent.SetRegistered(true)
	action := p87b3Action(p, ssKentNPCID, ssKentActionID)
	action.NPC = kent
	s.handleAction(action)
	p86Stage(t, s.quest, p, ssStageSpokenToKent, "kent")
	if !action.Handled || !action.End {
		t.Fatal("kent action not handled/ended")
	}
	if !s.scenes.isHeld(p) {
		t.Fatal("player not held for the grab")
	}
	clock.ticks(h, ssKentWait+1)
	if len(started) == 0 || started[len(started)-1] != ssPage+"/"+ssKentFirstVariant {
		t.Fatalf("kent wait line not played: %v", started)
	}
	s.handleAction(p87b3Action(p, ssKentNPCID, ssMarkKentGrab))
	clock.ticks(h, ssKentSlooopAt+1)
	if !session.hasMessage("Slooop!") {
		t.Fatal("slooop message missing")
	}
	clock.ticks(h, ssKentPullsAt-ssKentSlooopAt+1)
	if !session.hasMessage("Kent pulls the slug off.") {
		t.Fatal("pulls message missing")
	}
	clock.ticks(h, ssKentLastAt-ssKentPullsAt+1)
	s.handleAction(p87b3Action(p, ssKentNPCID, ssMarkKentDone))
	if s.scenes.isHeld(p) {
		t.Fatal("hold not released after the grab")
	}
	p87AdvanceDialogue(p)

	// Bailey's torch: box, receive once, conditions.
	if got := variant(ssBaileyNPCID); got != ssPage+"/rescuing-kennith-talking-to-bailey" {
		t.Fatalf("bailey variant = %q", got)
	}
	box := p87b3Message(p, ssBaileyNPCID, "05RBJj")
	s.handleAction(box)
	if box.Box == nil || len(box.Box.Items) != 1 || box.Box.Items[0] != ssUnlitTorchItemID {
		t.Fatalf("torch box = %+v", box.Box)
	}
	s.handleAction(p87b3Action(p, ssBaileyNPCID, "G6lOss"))
	s.handleAction(p87b3Action(p, ssBaileyNPCID, "o9pnQL"))
	if p.Inventory().GetAmount(ssUnlitTorchItemID) != 1 {
		t.Fatal("unlit torch not given exactly once")
	}
	cond := func(text string) (bool, bool) {
		return p87b3Condition(s.answerCondition, p, ssBaileyNPCID, text)
	}
	if got, ok := cond("the player's firemaking level is less than 30"); !ok || !got {
		t.Fatalf("firemaking condition = %v,%v", got, ok)
	}
	if got, ok := cond("the player has an unlit torch"); !ok || !got {
		t.Fatalf("unlit condition = %v,%v", got, ok)
	}
	if got, ok := cond("no sea slugs or fishermen nearby"); !ok || !got {
		t.Fatalf("nearby condition = %v,%v", got, ok)
	}
	if got, ok := cond("sea slugs or fishermen nearby"); !ok || got {
		t.Fatalf("nearby condition = %v,%v", got, ok)
	}

	// Ladder without a lit torch: refused with the
	// transcript.
	p.SetLocation(game.Location{X: 2784, Y: 3276, Z: 0})
	claim := &ladders.ClimbClaimEvent{
		Player: p, ObjectID: ssPlatformLadderID,
		Object: game.NewGameObject(ssPlatformLadderID, p.Location(), 10, 0, nil)}
	s.climbPlatformLadder(claim)
	if !claim.Handled || len(seen["ladders:climbUp"]) != 0 {
		t.Fatal("unlit ladder climb not refused")
	}
	if started[len(started)-1] != ssPage+"/"+ssUnlitLadderVariant {
		t.Fatalf("unlit ladder variant not played: %v", started)
	}

	// Dry the sticks, rub them: level, fail, success.
	p81Give(p, ssDampSticksItemID, 1)
	glass := &plugins.PluginItemOnItemEvent{Player: p}
	if !s.handleGlassOnSticks(glass) || !s.held(p, ssDrySticksItemID) ||
		s.held(p, ssDampSticksItemID) {
		t.Fatal("glass on sticks did not dry them")
	}
	rub := func() bool {
		event := &plugins.PluginItemActionEvent{Player: p, ItemID: ssDrySticksItemID}
		return s.handleRubSticks(event)
	}
	if !rub() || !session.hasMessage("You need a Firemaking level of 30 or above.") {
		t.Fatal("rub below 30 not refused")
	}
	p.Skills().SetCurrentLevel(game.SkillFiremaking, 30, true)
	s.random = func() float64 { return 0.99 }
	rub()
	if !session.hasMessage("You rub together the dry sticks and the sticks smoke momentarily then die out.") {
		t.Fatal("rub fail message missing")
	}
	s.random = func() float64 { return 0 }
	rub()
	if !s.held(p, ssLitTorchItemID) || s.held(p, ssUnlitTorchItemID) {
		t.Fatal("torch not lit")
	}
	p86Stage(t, s.quest, p, ssStageLitTorch, "lit torch")

	// Ladder with the lit torch climbs.
	claim = &ladders.ClimbClaimEvent{
		Player: p, ObjectID: ssPlatformLadderID,
		Object: game.NewGameObject(ssPlatformLadderID, p.Location(), 10, 0, nil)}
	s.climbPlatformLadder(claim)
	if !claim.Handled || len(seen["ladders:climbUp"]) != 1 {
		t.Fatal("lit ladder climb not emitted")
	}
	if climb, ok := seen["ladders:climbUp"][0].(*ladders.ClimbEvent); ok &&
		climb.OnArrival != nil {
		climb.OnArrival()
		if !session.hasMessage(ssTorchLadderMsg) {
			t.Fatal("torch ladder arrival message missing")
		}
	} else {
		t.Fatalf("climbUp payload = %v", seen["ladders:climbUp"][0])
	}

	// Kennith 7 -> 8, panel kick to 9.
	if got := variant(5062); got != ssPage+"/rescuing-kennith-talking-to-kennith" {
		t.Fatalf("kennith rescue variant = %q", got)
	}
	p86Stage(t, s.quest, p, ssStageKennithNeedsEscape, "kennith escape")
	panel := p87Object(p, ssLoosePanelObjectID, game.Location{X: 2768, Y: 3289, Z: 1}, "Kick")
	s.handleObjectInteraction(panel)
	if !panel.Handled || !session.hasMessage("You kick the panel.") {
		t.Fatal("panel kick did not start")
	}
	clock.ticks(h, 7)
	if !session.hasMessage("The panel falls out.") {
		t.Fatal("panel last message missing")
	}
	p86Stage(t, s.quest, p, ssStagePanelOpened, "panel")
	// Kennith 9 -> 10.
	variant(5062)
	p86Stage(t, s.quest, p, ssStageNeedsCrane, "needs crane")

	// Crane from afar plays the far variant; at the
	// controls the cutscene runs to stage 11.
	p.SetLocation(game.Location{X: 2760, Y: 3291, Z: 1})
	crane := p87Object(p, ssCraneObjectID2, game.Location{X: 2770, Y: 3287, Z: 1}, "Rotate")
	s.handleObjectInteraction(crane)
	if !crane.Handled || started[len(started)-1] != ssPage+"/"+ssCraneFarVariant {
		t.Fatalf("crane far variant not played: %v", started)
	}
	p.SetLocation(ssCraneStandTile)
	crane = p87Object(p, ssCraneObjectID2, game.Location{X: 2770, Y: 3287, Z: 1}, "Rotate")
	s.handleObjectInteraction(crane)
	clock.ticks(h, 30)
	p86Stage(t, s.quest, p, ssStageSavedKennith, "crane")
	if s.scenes.scenes.Get(p) != nil {
		t.Fatal("crane scene did not end")
	}
	if p.Location() != ssCraneStandTile {
		t.Fatalf("crane exit at %v, want %v", p.Location(), ssCraneStandTile)
	}

	// Completion at Caroline: 1 QP, Fishing XP, pearls.
	if got := variant(ssCarolineNPCID); got != ssPage+"/freeing-kennith-talking-to-caroline" {
		t.Fatalf("caroline finishing variant = %q", got)
	}
	before := p.Skills().Experience(game.SkillFishing)
	s.handleAction(p87b3Action(p, ssCarolineNPCID, ssCompleteActionID))
	p86Stage(t, s.quest, p, ssStageComplete, "complete")
	if got := session.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if got := p.Skills().Experience(game.SkillFishing) - before; got != ssRewardFishingXP {
		t.Fatalf("fishing XP = %d, want %d", got, ssRewardFishingXP)
	}
	if !s.held(p, ssOysterPearlsItemID) {
		t.Fatal("oyster pearls reward missing")
	}
	if !p85JournalHas(s.journal(p, s.quest, ssStageComplete, nil), "QUEST COMPLETE") {
		t.Fatal("complete journal lacks QUEST COMPLETE")
	}
	if got := variant(ssCarolineNPCID); got != "Caroline/after-sea-slug" {
		t.Fatalf("caroline after variant = %q", got)
	}
	if got := variant(holgart); got != "" {
		t.Fatalf("holgart after variant = %q, want nil", got)
	}
}

// ---- Rag and Bone Man I ----

type p87b3ItemDefs struct{ fakeItemDefs }

func (p87b3ItemDefs) ItemName(id int) string {
	switch id {
	case 1511:
		return "Logs"
	case 3438:
		return "Pyre logs"
	}
	return ""
}

func TestRagAndBoneManIFlow(t *testing.T) {
	h := newHarness(t)
	r := h.rt.ragAndBoneManI
	if r == nil || r.quest == nil {
		t.Fatal("rag and bone man i not registered")
	}
	p, session := newTestPlayer("ragAndBoneFlow")
	p.SetItemDefinitions(p87b3ItemDefs{})
	clock := &p87Clock{}
	variant := func(npcID int) string { return p87b3Variant(r.selectVariant, p, npcID) }

	// Wire values 0/1/4 on the shared varp.
	if got := r.quest.VarpValue(0, p); got != 0 {
		t.Fatalf("wire stage 0 = %d, want 0", got)
	}
	if got := r.quest.VarpValue(rbStageStarted, p); got != rbWireStarted {
		t.Fatalf("wire stage 1 = %d, want %d", got, rbWireStarted)
	}
	if got := r.quest.VarpValue(rbStageComplete, p); got != rbWireComplete {
		t.Fatalf("wire stage 2 = %d, want %d", got, rbWireComplete)
	}
	if !p85JournalHas(r.journal(p, r.quest, 0, nil), "Odd Old Man") {
		t.Fatal("stage 0 journal lacks the Odd Old Man")
	}
	if got := variant(rbOddOldManNPCID); got != rbPage+"/starting-off" {
		t.Fatalf("odd old man variant = %q", got)
	}
	if got := variant(rbFortunatoNPCID); got != "" {
		t.Fatalf("fortunato variant before start = %q, want nil", got)
	}
	// Declining, then starting clears it.
	r.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: rbOddOldManNPCID, Option: "No"})
	if got := variant(rbOddOldManNPCID); got != rbPage+"/starting-off-after-initally-declining-the-quest" {
		t.Fatalf("declined variant = %q", got)
	}
	r.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: rbOddOldManNPCID, Hook: rbStartHook})
	p86Stage(t, r.quest, p, rbStageStarted, "start")
	if p81Attr(p, rbDeclinedAttr) != 0 || r.handed(p) != 0 {
		t.Fatal("start did not clear side state")
	}
	if got := variant(rbOddOldManNPCID); got != rbPage+"/before-having-any-bones" {
		t.Fatalf("started variant = %q", got)
	}
	journal := r.journal(p, r.quest, rbStageStarted, nil)
	for _, bone := range rbBones {
		if !p85JournalHas(journal, bone.label+" bone") {
			t.Fatalf("journal lacks %s bone", bone.label)
		}
	}
	// Fortunato: first ask, then need-more.
	if got := variant(rbFortunatoNPCID); got != rbPage+"/getting-the-vinegar" {
		t.Fatalf("fortunato variant = %q", got)
	}
	if got := variant(rbFortunatoNPCID); got != rbPage+"/getting-the-vinegar-need-more-vinegar" {
		t.Fatalf("fortunato again variant = %q", got)
	}
	// Wine shop action: handled/ended, opens a tick later
	// (no shop manager in the harness; must not panic).
	shop := p87b3Action(p, rbFortunatoNPCID, "gW205J")
	r.handleAction(shop)
	if !shop.Handled || !shop.End {
		t.Fatal("wine shop action not handled/ended")
	}
	clock.ticks(h, 2)

	// Jug + pot, raw + pot of vinegar.
	p81Give(p, rbJugOfVinegarID, 1)
	p81Give(p, rbPotItemID, 1)
	mix := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: rbJugOfVinegarID, UsedWithItemID: rbPotItemID}
	r.handleItemOnItem(mix)
	if !mix.Handled || !r.held(p, rbPotOfVinegarID) ||
		r.held(p, rbJugOfVinegarID) || r.held(p, rbPotItemID) {
		t.Fatal("jug into pot did not make a pot of vinegar")
	}
	goblin := rbBones[0]
	p81Give(p, goblin.raw, 1)
	if got := variant(rbOddOldManNPCID); got != rbPage+"/trying-to-hand-in-unclean-bones" {
		t.Fatalf("raw variant = %q", got)
	}
	soak := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: rbPotOfVinegarID, UsedWithItemID: goblin.raw}
	r.handleItemOnItem(soak)
	if !soak.Handled || !r.held(p, goblin.vinegar) || r.held(p, goblin.raw) {
		t.Fatal("raw bone did not soak")
	}
	if got := variant(rbOddOldManNPCID); got != rbPage+"/trying-to-hand-in-a-bone-while-its-in-a-pot-of-vinegar" {
		t.Fatalf("vinegar variant = %q", got)
	}

	// Boiler: wrong states first.
	boilerLoc := game.Location{X: 3360, Y: 3505, Z: 0}
	onBoiler := func(itemID int) *plugins.ItemOnObjectEvent {
		event := p87ItemOnObject(p, itemID, rbPotBoilerObjectID, boilerLoc)
		r.handleItemOnBoiler(event)
		return event
	}
	if event := onBoiler(goblin.vinegar); !event.Handled ||
		!session.hasMessage("You need to add some logs to the pot-boiler first.") {
		t.Fatal("vinegar bone into empty boiler not refused")
	}
	if event := onBoiler(rbTinderboxID); !event.Handled ||
		!session.hasMessage("You need to put a bone in the pot-boiler first.") {
		t.Fatal("tinderbox on empty boiler not refused")
	}
	p81Give(p, 3438, 1) // pyre logs: not burnable here
	if event := onBoiler(3438); event.Handled {
		t.Fatal("pyre logs accepted by the boiler")
	}
	p81Give(p, 1511, 1) // logs
	if event := onBoiler(1511); !event.Handled || r.held(p, 1511) {
		t.Fatal("logs not loaded")
	}
	if got := session.GetVarbit(rbBoilerVarbit); got != rbBoilerLogs {
		t.Fatalf("boiler varbit = %d, want logs", got)
	}
	p81Give(p, 1511, 1)
	onBoiler(1511)
	if !session.hasMessage("There are already logs in the pot-boiler.") {
		t.Fatal("second logs not refused")
	}
	p81Delete(p, 1511, 1)
	if event := onBoiler(goblin.vinegar); !event.Handled || r.held(p, goblin.vinegar) {
		t.Fatal("vinegar bone not loaded")
	}
	if got := p81Attr(p, rbBoilerAttr); got != goblin.vinegar {
		t.Fatalf("persisted boiler = %d, want %d", got, goblin.vinegar)
	}
	// Remove-Pot hands the vinegar bone back.
	remove := p87Object(p, rbPotBoilerObjectID, boilerLoc, "Remove-Pot")
	if !r.removePot(remove) || !r.held(p, goblin.vinegar) {
		t.Fatal("remove-pot did not refund the vinegar bone")
	}
	// Reload and boil the full cycle.
	p81Give(p, 1511, 1)
	onBoiler(1511)
	onBoiler(goblin.vinegar)
	p81Give(p, rbTinderboxID, 1)
	if event := onBoiler(rbTinderboxID); !event.Handled {
		t.Fatal("tinderbox not handled")
	}
	if got := session.GetVarbit(rbBoilerVarbit); got != rbBoilerLit {
		t.Fatalf("boiler varbit = %d, want lit", got)
	}
	clock.ticks(h, rbBoilTicks+1)
	if got := session.GetVarbit(rbBoilerVarbit); got != rbBoilerReady {
		t.Fatalf("boiler varbit = %d, want ready", got)
	}
	remove = p87Object(p, rbPotBoilerObjectID, boilerLoc, "Remove-Bone")
	if !r.removeBone(remove) || !r.held(p, goblin.cleaned) {
		t.Fatal("remove-bone did not give the cleaned bone")
	}
	if got := variant(rbOddOldManNPCID); got != rbPage+"/handing-in-some-bones" {
		t.Fatalf("cleaned variant = %q", got)
	}

	// Hand-in line consumes the cleaned bone.
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: rbOddOldManNPCID,
		Text: "Wonderful! I'll put this with the rest."}
	r.handleLine(line)
	if r.held(p, goblin.cleaned) || r.handed(p)&goblin.bit == 0 {
		t.Fatal("hand-in did not consume and record the bone")
	}
	// Wish-list run-down skips the handed bone's lines.
	skip := &game.NpcDialogueLineEvent{
		Player: p, NPCID: rbOddOldManNPCID, Text: goblin.runDown}
	r.handleLine(skip)
	if !skip.Skip {
		t.Fatal("handed bone run-down line not skipped")
	}
	skip = &game.NpcDialogueLineEvent{
		Player: p, NPCID: rbOddOldManNPCID, Text: goblin.runDown2 + " near Lumbridge."}
	r.handleLine(skip)
	if !skip.Skip {
		t.Fatal("handed bone run-down second line not skipped")
	}
	mumble := &game.NpcDialogueLineEvent{
		Player: p, NPCID: rbOddOldManNPCID, Text: "Mumblemumble..."}
	r.handleLine(mumble)
	if !mumble.Skip {
		t.Fatal("mumble after skipped bone not skipped")
	}
	bear := rbBones[1]
	keep := &game.NpcDialogueLineEvent{
		Player: p, NPCID: rbOddOldManNPCID, Text: bear.runDown}
	r.handleLine(keep)
	if keep.Skip {
		t.Fatal("missing bone run-down line skipped")
	}

	// Drop verdicts: wanted bones only.
	verdict := func(itemID int) (bool, bool) {
		request := &npcdrops.QuestItemEvent{Player: p, ItemID: itemID}
		r.answerDrop(request)
		if request.Allowed == nil {
			return false, false
		}
		return *request.Allowed, true
	}
	if got, ok := verdict(bear.raw); !ok || !got {
		t.Fatalf("bear drop verdict = %v,%v, want allowed", got, ok)
	}
	if got, ok := verdict(goblin.raw); !ok || got {
		t.Fatalf("goblin drop verdict = %v,%v, want refused", got, ok)
	}
	if _, ok := verdict(1511); ok {
		t.Fatal("non-bone drop answered")
	}

	// Wish-list read.
	read := p87Object(p, 14010, boilerLoc, "Read")
	if !r.readWishList(read) {
		t.Fatal("wish-list read not handled")
	}
	p87AdvanceDialogue(p)

	// Login refunds a pending vinegar bone.
	p.SetAttribute(rbBoilerAttr, bear.vinegar)
	r.handleLogin(&plugins.PlayerLoginEvent{Player: p})
	if !r.held(p, bear.vinegar) || p81Attr(p, rbBoilerAttr) != 0 {
		t.Fatal("login did not refund the pending bone")
	}
	p81Delete(p, bear.vinegar, 1)

	// Hand in the rest; the last talk is finishing-up.
	for _, bone := range rbBones[1:] {
		p81Give(p, bone.cleaned, 1)
	}
	if got := variant(rbOddOldManNPCID); got != rbPage+"/finishing-up" {
		t.Fatalf("finishing variant = %q", got)
	}
	line = &game.NpcDialogueLineEvent{
		Player: p, NPCID: rbOddOldManNPCID, Text: "That's the last of them!"}
	r.handleLine(line)
	if r.handed(p) != rbAllHanded {
		t.Fatalf("handed = %d, want all", r.handed(p))
	}
	beforeCooking := p.Skills().Experience(game.SkillCooking)
	beforePrayer := p.Skills().Experience(game.SkillPrayer)
	complete := p87b3Action(p, rbOddOldManNPCID, rbCompleteActionID)
	r.handleAction(complete)
	if !complete.Handled || !complete.End {
		t.Fatal("complete action not handled/ended")
	}
	p86Stage(t, r.quest, p, rbStageComplete, "complete")
	if got := session.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if got := p.Skills().Experience(game.SkillCooking) - beforeCooking; got != 500 {
		t.Fatalf("cooking XP = %d, want 500", got)
	}
	if got := p.Skills().Experience(game.SkillPrayer) - beforePrayer; got != 500 {
		t.Fatalf("prayer XP = %d, want 500", got)
	}
	if !p85JournalHas(r.journal(p, r.quest, rbStageComplete, nil), "QUEST COMPLETE") {
		t.Fatal("complete journal lacks QUEST COMPLETE")
	}
	if got := variant(rbOddOldManNPCID); got != rbPage+"/after-rag-and-bone-man-i" {
		t.Fatalf("after variant = %q", got)
	}
	if got := variant(rbFortunatoNPCID); got != rbPage+"/standard-dialogue-after-rag-and-bone-man-i" {
		t.Fatalf("fortunato after variant = %q", got)
	}
	// No more bone drops once complete.
	if got, ok := verdict(bear.raw); !ok || got {
		t.Fatalf("post-quest drop verdict = %v,%v, want refused", got, ok)
	}
}

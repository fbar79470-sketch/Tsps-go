package quests

import (
	"testing"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func bimVariantOf(b *belowIceMountain, p *game.Player, npcID int) string {
	choice := b.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
	if choice == nil {
		return ""
	}
	return choice.Page + "/" + choice.Variant
}

func bimLine(b *belowIceMountain, p *game.Player, npcID int, text string) *game.NpcDialogueLineEvent {
	event := &game.NpcDialogueLineEvent{Player: p, NPCID: npcID, Text: text}
	b.handleLine(event)
	return event
}

func bimAction(b *belowIceMountain, p *game.Player, npcID int, stepID string) *game.NpcDialogueActionEvent {
	event := &game.NpcDialogueActionEvent{Player: p, NPCID: npcID, StepID: stepID}
	b.handleAction(event)
	return event
}

func bimCond(b *belowIceMountain, p *game.Player, npcID int, stepID string) (bool, bool) {
	answer := b.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: npcID},
		StepID:             stepID,
	})
	if answer == nil {
		return false, false
	}
	return *answer, true
}

func bimChoice(b *belowIceMountain, p *game.Player, npcID int, option string) {
	b.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: npcID, Option: option})
}

// TestBelowIceMountainStartProgress: the 16-QP gate,
// the Willow start, and the three recruitments'
// state/varbit progress.
func TestBelowIceMountainStartProgress(t *testing.T) {
	h := newHarness(t)
	b := h.rt.belowIceMountain
	if b == nil {
		t.Fatal("Below Ice Mountain not registered")
	}
	registered := h.rt.quests
	if len(registered) != 198 {
		t.Fatalf("registered quests = %d, want 198", len(registered))
	}
	if registered[len(registered)-1].def.Key != "shield_of_arrav" {
		t.Fatalf("last registered = %s, want shield_of_arrav",
			registered[len(registered)-1].def.Key)
	}
	if registered[len(registered)-175].def.Key != "below_ice_mountain" {
		t.Fatalf("hundred-seventy-fifth-last registered = %s, want below_ice_mountain",
			registered[len(registered)-175].def.Key)
	}
	p, sess := newTestPlayer("bimstart")

	// Under 16 quest points Willow refuses with the line.
	event := &plugins.NpcInteractionEvent{Player: p, NpcID: willowNPCID, ClickType: 1}
	if !b.handleWillowTalk(event) || !event.Handled {
		t.Fatal("Willow talk under 16 QP not claimed")
	}
	if !sess.hasMessage("You need 16 Quest points to start Below Ice Mountain.") {
		t.Fatal("16 QP refusal message not sent")
	}
	bimChoice(b, p, willowNPCID, "Yes")
	if b.quest.GetStage(p) != 0 {
		t.Fatalf("stage = %d after refused start, want 0", b.quest.GetStage(p))
	}

	p.SetAttribute(questPointsAttribute, 16)
	if got := bimVariantOf(b, p, willowNPCID); got !=
		"Below Ice Mountain/willow-the-archaeologist-talking-to-willow" {
		t.Fatalf("Willow variant = %s", got)
	}
	bimChoice(b, p, willowNPCID, "Yes.")
	if b.quest.GetStage(p) != bimStageStarted {
		t.Fatalf("stage = %d, want %d", b.quest.GetStage(p), bimStageStarted)
	}
	if !sess.hasMessage("You've started a new quest: <col=081190>Below Ice Mountain</col>") {
		t.Fatal("start message not sent")
	}
	if got := b.mainProgress(bimStageStarted, p); got != 5 {
		t.Fatalf("main progress = %d, want 5", got)
	}
	b.syncVariables(p)
	if got := sess.GetVarbit(bimMainVarbit); got != 5 {
		t.Fatalf("main varbit = %d, want 5", got)
	}
	// Willow's progress lines move the main varbit.
	bimLine(b, p, willowNPCID, "What happened?").After()
	if got := b.mainProgress(bimStageStarted, p); got != 7 {
		t.Fatalf("main progress after What happened = %d, want 7", got)
	}
	bimLine(b, p, willowNPCID, "I have no idea where he is these days, sorry.").After()
	if got := bimVariantOf(b, p, willowNPCID); got !=
		"Below Ice Mountain/willow-the-archaeologist-talking-to-willow-again" {
		t.Fatalf("Willow again variant = %s", got)
	}

	// Recruit variants open up; conditions answer.
	if got := bimVariantOf(b, p, checkalNPCID); got !=
		"Below Ice Mountain/checkal-the-strongman-talking-to-checkal" {
		t.Fatalf("Checkal variant = %s", got)
	}
	if got := bimVariantOf(b, p, marleyNPCID); got !=
		"Below Ice Mountain/marley-the-thief-talking-to-marley" {
		t.Fatalf("Marley variant = %s", got)
	}
	if got := bimVariantOf(b, p, burntofNPCID); got !=
		"Below Ice Mountain/burntof-master-of-explosives-talking-to-burntof" {
		t.Fatalf("Burntof variant = %s", got)
	}
	if ok, answered := bimCond(b, p, checkalNPCID, bimCondNotLastRecruit); !answered || !ok {
		t.Fatal("not-last-recruit condition not answered true")
	}
	if ok, answered := bimCond(b, p, checkalNPCID, bimCondStrengthNot99); !answered || !ok {
		t.Fatal("strength-not-99 condition not answered true")
	}
	p.Skills().SetCurrentLevel(game.SkillStrength, 99, true)
	if ok, answered := bimCond(b, p, checkalNPCID, bimCondStrength99); !answered || !ok {
		t.Fatal("strength-99 condition not answered true")
	}

	// Journal mid-recruitment.
	lines := b.journal(p, b.quest, bimStageStarted, nil)
	if len(lines) != 6 || lines[3] != "I still need to convince <col=800000>Burntof</col>." {
		t.Fatalf("started journal = %v", lines)
	}
}

// TestBelowIceMountainRecruitments: Checkal's training
// montage + flex, Marley's sandwich, Burntof's drink
// and rock-paper-scissors, ending recruited.
func TestBelowIceMountainRecruitments(t *testing.T) {
	h := newHarness(t)
	b := h.rt.belowIceMountain
	p, sess := newTestPlayer("bimrecruit")
	p.SetAttribute(questPointsAttribute, 16)
	bimChoice(b, p, willowNPCID, "Yes")

	// Checkal sends the player to Atlas.
	bimLine(b, p, checkalNPCID, "If you can survive his rigorous training, I will join you.").After()
	if got := b.memberState(p, bimCheckalAttr); got != 5 {
		t.Fatalf("checkal state = %d, want 5", got)
	}
	if got := bimVariantOf(b, p, atlasNPCID); got !=
		"Below Ice Mountain/checkal-the-strongman-talking-to-atlas" {
		t.Fatalf("Atlas variant = %s", got)
	}
	bimChoice(b, p, atlasNPCID, "No")
	if bimAttr(p, bimAtlasDeclinedAttr) != 1 {
		t.Fatal("Atlas decline not recorded")
	}
	if got := bimVariantOf(b, p, atlasNPCID); got !=
		"Below Ice Mountain/checkal-the-strongman-talking-to-atlas-again-if-the-player-said-no-to-training-session" {
		t.Fatalf("Atlas declined variant = %s", got)
	}

	// The training montage instance plays out.
	bimAction(b, p, atlasNPCID, bimActionTrainStart)
	if b.training[p] == nil {
		t.Fatal("training scene not started")
	}
	if bimAttr(p, bimTrainingAttr) != 1 {
		t.Fatal("training attribute not set")
	}
	h.processTicks(210)
	if got := b.memberState(p, bimCheckalAttr); got != 15 {
		t.Fatalf("checkal state after montage = %d, want 15", got)
	}
	if bimAttr(p, bimFlexUnlockedAttr) != 1 || bimAttr(p, bimAtlasSessionsAttr) != 1 {
		t.Fatal("flex/sessions not recorded after montage")
	}
	if got := sess.GetVarbit(bimFlexVarbit); got != 1 {
		t.Fatalf("flex varbit = %d, want 1", got)
	}
	bimLine(b, p, atlasNPCID, "My work is done. Return to Checkal and show him your new-found muscles.").After()
	if b.training[p] != nil {
		t.Fatal("training scene not stopped")
	}
	if p.Location() != (game.Location{X: 3075, Y: 3440, Z: 0}) {
		t.Fatalf("player at %v after training, want the hall", p.Location())
	}

	// Flex in front of Checkal recruits him.
	if got := bimVariantOf(b, p, checkalNPCID); got !=
		"Below Ice Mountain/checkal-the-strongman-talking-to-checkal-after-completing-atlas-training" {
		t.Fatalf("Checkal post-training variant = %s", got)
	}
	action := bimAction(b, p, checkalNPCID, bimActionCheckalFlex)
	if !action.Handled || !action.End {
		t.Fatal("flex action not handled/ended")
	}
	if got := b.memberState(p, bimCheckalAttr); got != 20 {
		t.Fatalf("checkal state = %d, want 20", got)
	}
	p.SetLocation(bimCheckalTile)
	b.handleFlex(map[string]any{"player": p, "sequence": bimFlexAnimationID})
	if bimAttr(p, bimCheckalPromptAttr) != 0 {
		t.Fatal("flex prompt not consumed")
	}
	h.processTicks(4)
	bimLine(b, p, checkalNPCID, "Thank you my friend, I will meet you there.").After()
	if got := b.memberState(p, bimCheckalAttr); got != 40 {
		t.Fatalf("checkal state = %d, want 40", got)
	}
	h.processTicks(6)

	// Marley: Cook recipe, sandwich making, hand-over.
	bimLine(b, p, marleyNPCID, "Don't be like that! Help a fellow out.").After()
	if got := bimVariantOf(b, p, cook2NPCID); got !=
		"Below Ice Mountain/marley-the-thief-making-the-steak-sandwich-talking-to-the-cook" {
		t.Fatalf("Cook variant = %s", got)
	}
	bimLine(b, p, cook2NPCID, "To start, you need a knife, bread and cooked meat.").After()
	if got := b.memberState(p, bimMarleyAttr); got != 10 {
		t.Fatalf("marley state = %d, want 10", got)
	}
	p.Inventory().Adds(bimKnifeItemID, 1)
	p.Inventory().Adds(bimBreadItemID, 2)
	p.Inventory().Adds(bimCookedMeatItemID, 1)
	// Knife on bread opens the CreationMenu (no session
	// sender in the harness; the claim still lands).
	if !b.handleKnifeSandwich(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: bimKnifeItemID, UsedWithItemID: bimBreadItemID,
	}) {
		t.Fatal("knife-on-bread not claimed")
	}
	// Bread on knife is the breadcrumbs action.
	if !b.handleKnifeSandwich(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: bimBreadItemID, UsedWithItemID: bimKnifeItemID,
	}) {
		t.Fatal("bread-on-knife not claimed")
	}
	if p.Inventory().GetAmount(bimBreadcrumbsItemID) != 1 {
		t.Fatal("breadcrumbs not made")
	}
	// Knife on cooked meat makes the sandwich.
	if !b.handleKnifeSandwich(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: bimKnifeItemID, UsedWithItemID: bimCookedMeatItemID,
	}) {
		t.Fatal("knife-on-meat not claimed")
	}
	if p.Inventory().GetAmount(bimSteakSandwichItemID) != 1 {
		t.Fatal("steak sandwich not made")
	}
	if !sess.hasMessage("You combine the cooked meat and bread to make a Steak sandwich!") {
		t.Fatal("sandwich message not sent")
	}
	if got := bimVariantOf(b, p, marleyNPCID); got !=
		"Below Ice Mountain/marley-the-thief-returning-to-marley" {
		t.Fatalf("Marley returning variant = %s", got)
	}
	bimAction(b, p, marleyNPCID, bimActionMarleyHandover)
	if got := b.memberState(p, bimMarleyAttr); got != 35 {
		t.Fatalf("marley state = %d, want 35", got)
	}
	if p.Inventory().GetAmount(bimSteakSandwichItemID) != 0 {
		t.Fatal("sandwich not handed over")
	}
	bimLine(b, p, marleyNPCID, "Excellent! I'll be on my way then.").After()
	if got := b.memberState(p, bimMarleyAttr); got != 40 {
		t.Fatalf("marley state = %d, want 40", got)
	}
	h.processTicks(6)
	if b.quest.GetStage(p) != bimStageStarted {
		t.Fatalf("stage = %d before Burntof, want started", b.quest.GetStage(p))
	}
	if got := b.mainProgress(bimStageStarted, p); got != 15 {
		t.Fatalf("main progress with recruits = %d, want 15", got)
	}

	// Burntof: drink, then rock-paper-scissors.
	bimLine(b, p, burntofNPCID, "Are you Burntof?").After()
	if got := b.memberState(p, bimBurntofAttr); got != 5 {
		t.Fatalf("burntof state = %d, want 5", got)
	}
	if ok, answered := bimCond(b, p, burntofNPCID, bimCondBurntofNoDrink); !answered || !ok {
		t.Fatal("no-drink condition not answered true")
	}
	p.Inventory().Adds(bimDwarvenStoutItemID, 1)
	if ok, answered := bimCond(b, p, burntofNPCID, bimCondBurntofStout); !answered || !ok {
		t.Fatal("stout condition not answered true")
	}
	b.handleItemOnCrew(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: burntofNPCID, ItemID: bimDwarvenStoutItemID,
	})
	if got := b.memberState(p, bimBurntofAttr); got != 10 {
		t.Fatalf("burntof state = %d, want 10", got)
	}
	if p.Inventory().GetAmount(bimDwarvenStoutItemID) != 0 {
		t.Fatal("stout not taken")
	}
	bimLine(b, p, burntofNPCID, "Hmmm... *hic*").After()
	if got := b.memberState(p, bimBurntofAttr); got != 15 {
		t.Fatalf("burntof state = %d, want 15", got)
	}
	if got := bimVariantOf(b, p, burntofNPCID); got !=
		"Below Ice Mountain/burntof-master-of-explosives-rock-paper-scissors" {
		t.Fatalf("Burntof RPS variant = %s", got)
	}
	// The RPS scene instance and sign filling.
	bimAction(b, p, burntofNPCID, bimActionRPSStart)
	if b.storyScenes[p] == nil {
		t.Fatal("RPS scene not started")
	}
	h.processTicks(6)
	bimChoice(b, p, burntofNPCID, "Rock")
	if got := b.fillRpsSigns(p, "I pick [winning sign], you pick [chosen sign]"); got !=
		"I pick paper, you pick rock" {
		t.Fatalf("filled signs = %q", got)
	}
	bimAction(b, p, burntofNPCID, bimActionRPSEnd)
	h.processTicks(9)
	if b.storyScenes[p] != nil {
		t.Fatal("RPS scene not ended")
	}
	if p.Location() != (game.Location{X: 2956, Y: 3368, Z: 0}) {
		t.Fatalf("player at %v after RPS, want the inn", p.Location())
	}
	bimLine(b, p, burntofNPCID, "Are you okay Burntof? I clearly beat you. Check my hand again.").After()
	if got := b.memberState(p, bimBurntofAttr); got != 40 {
		t.Fatalf("burntof state = %d, want 40", got)
	}
	if b.quest.GetStage(p) != bimStageRecruited {
		t.Fatalf("stage = %d, want recruited", b.quest.GetStage(p))
	}
	if got := bimVariantOf(b, p, willowNPCID); got !=
		"Below Ice Mountain/"+bimEntranceVariant {
		t.Fatalf("Willow entrance variant = %s", got)
	}
}

// TestBelowIceMountainGuardianAndComplete: the entrance
// cutscene into the arena, the guardian fight (pillar
// mining leg), Willow's bag, Ramarno, and the reward.
func TestBelowIceMountainGuardianAndComplete(t *testing.T) {
	h := newHarness(t)
	b := h.rt.belowIceMountain
	p, sess := newTestPlayer("bimguardian")
	p.SetAttribute(questPointsAttribute, 16)
	bimChoice(b, p, willowNPCID, "Yes")
	for _, attr := range []string{bimCheckalAttr, bimMarleyAttr, bimBurntofAttr} {
		p.SetAttribute(attr, 40)
	}
	b.checkAllRecruited(p)
	if b.quest.GetStage(p) != bimStageRecruited {
		t.Fatalf("stage = %d, want recruited", b.quest.GetStage(p))
	}

	// The entrance is blocked before recruitment and
	// starts the cutscene dialogue once recruited.
	blocked, _ := newTestPlayer("bimblocked")
	event := &plugins.ObjectInteractionEvent{
		Player: blocked, ObjectID: ruinsEntranceObjectID, ClickType: 1,
	}
	b.handleObjectInteraction(event)
	if !event.Handled {
		t.Fatal("entrance not claimed before recruitment")
	}

	// Entrance cutscene instance.
	bimAction(b, p, willowNPCID, bimActionCutsceneBegin)
	scene := b.storyScenes[p]
	if scene == nil || len(scene.crew) != 4 {
		t.Fatal("entrance scene/crew not started")
	}
	h.processTicks(7)
	bimAction(b, p, willowNPCID, "tVCp4g")
	h.processTicks(9)
	bimAction(b, p, willowNPCID, "JSFicf")
	h.processTicks(6)
	if len(scene.tripwires) != 2 {
		t.Fatal("tripwires not placed")
	}
	line := bimLine(b, p, marleyNPCID, "That got it!")
	line.Before()
	line.After()
	if b.quest.GetStage(p) != bimStageGuardian {
		t.Fatalf("stage = %d, want guardian", b.quest.GetStage(p))
	}
	if got := sess.GetVarbit(bimMainVarbit); got != 30 {
		t.Fatalf("main varbit = %d, want 30", got)
	}

	// Inside: the arena instance with crew and pillars.
	bimAction(b, p, willowNPCID, bimActionCutsceneInside)
	arena := b.arenas[p]
	if arena == nil || len(arena.crew) != 4 {
		t.Fatal("arena/crew not entered")
	}
	pillars := 0
	for _, object := range arena.tia.PrivateArea.GetObjects() {
		if object.ID() == structuralPillarObjectID {
			pillars++
		}
	}
	if pillars != 4 {
		t.Fatalf("pillars = %d, want 4", pillars)
	}
	h.processTicks(8)
	bimAction(b, p, willowNPCID, bimActionGuardianWakes)
	if arena.awakening == nil {
		t.Fatal("awakening guardian not spawned")
	}
	if got := b.mainProgress(bimStageGuardian, p); got != 35 {
		t.Fatalf("main progress = %d, want 35", got)
	}
	h.processTicks(6)
	bimLine(b, p, willowNPCID,
		"I can't believe they ran so quickly. I suppose I should take care of this thing.").After()
	h.processTicks(6)
	guardian := b.guardians[p]
	if guardian == nil || guardian.ID != ancientGuardianNPCID {
		t.Fatal("guardian not spawned for the fight")
	}

	// Pillar mining leg: pickaxe answerer stand-in.
	prevEmit := h.rt.emit
	h.rt.emit = func(name string, payload any) {
		if prevEmit != nil {
			prevEmit(name, payload)
		}
		if name == "mining:best-pickaxe" {
			if req, ok := payload.(*mining.BestPickaxeRequest); ok {
				req.Pickaxe = &mining.Pickaxe{ID: 1265, Animation: 625}
			}
		}
	}
	p.Skills().SetCurrentLevel(game.SkillMining, 10, true)
	guardian.SetHitpoints(25)
	pillarTile := arena.tile(bimPillarTiles[0].x, bimPillarTiles[0].y)
	p.SetLocation(pillarTile)
	miningBefore := p.Skills().Experience(game.SkillMining)
	b.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: structuralPillarObjectID, ClickType: 1, Location: pillarTile,
	})
	h.processTicks(9)
	if !arena.mined[0] {
		t.Fatal("pillar not mined")
	}
	if guardian.CurrentHitpoints() != 15 {
		t.Fatalf("guardian hp = %d, want 15 after pillar", guardian.CurrentHitpoints())
	}
	if got := p.Skills().Experience(game.SkillMining) - miningBefore; got < 10 {
		t.Fatalf("pillar mining xp = %d, want >= 10", got)
	}
	broken := false
	for _, object := range arena.tia.PrivateArea.GetObjects() {
		if object.ID() == brokenPillarObjectID {
			broken = true
		}
	}
	if !broken {
		t.Fatal("broken pillar not placed")
	}

	// Combat leg: the guardian death advances the quest.
	b.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: guardian, NpcID: ancientGuardianNPCID,
	})
	if b.quest.GetStage(p) != bimStageGuardianDead {
		t.Fatalf("stage = %d, want guardian-dead", b.quest.GetStage(p))
	}
	h.processTicks(10)

	// Willow's bag, doors, Ramarno, completion + reward.
	bagEvent := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: willowsBagObjectID, ClickType: 1,
	}
	if !b.handleWillowsBag(bagEvent) || !bagEvent.Handled {
		t.Fatal("Willow's bag not claimed")
	}
	bimAction(b, p, ramarnoNPCID, bimActionBagRummage)
	if bimAttr(p, bimRewardPendingAttr) != 1 {
		t.Fatal("reward-pending not set at the bag")
	}
	bimAction(b, p, ramarnoNPCID, bimActionDoorsOpen)
	h.processTicks(4)
	coinsBefore := p.Inventory().GetAmount(coinsItemID)
	miningXPBefore := p.Skills().Experience(game.SkillMining)
	pointsBefore := bimAttr(p, questPointsAttribute)
	bimLine(b, p, ramarnoNPCID, "Bless my beard...").After()
	h.processTicks(9)
	if !b.quest.IsComplete(p) {
		t.Fatalf("stage = %d, want complete", b.quest.GetStage(p))
	}
	if got := p.Inventory().GetAmount(coinsItemID) - coinsBefore; got != 2000 {
		t.Fatalf("coin reward = %d, want 2000", got)
	}
	if got := p.Skills().Experience(game.SkillMining) - miningXPBefore; got < 1200 {
		t.Fatalf("mining xp reward = %d, want >= 1200", got)
	}
	if got := bimAttr(p, questPointsAttribute) - pointsBefore; got != 1 {
		t.Fatalf("quest points = %d, want +1", got)
	}
	if got := sess.GetVarbit(bimMainVarbit); got != 120 {
		t.Fatalf("main varbit = %d, want 120", got)
	}
	if got := sess.GetVarbit(bimRewardVarbit); got != 1 {
		t.Fatalf("reward varbit = %d, want 1", got)
	}
	if p.Location() != (game.Location{X: 2950, Y: 5769, Z: 0}) {
		t.Fatalf("player at %v after completion, want Camdozaal", p.Location())
	}

	// Camdozaal access flip: the entrance now teleports
	// in, and Ramarno's post-quest dialogue is offered
	// until met.
	b.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ruinsEntranceObjectID, ClickType: 1,
	})
	if p.Location() != (game.Location{X: 2952, Y: 5762, Z: 0}) {
		t.Fatalf("player at %v after entrance, want inside Camdozaal", p.Location())
	}
	if got := bimVariantOf(b, p, ramarnoWorldNPCID); got !=
		"Below Ice Mountain/post-quest-dialogue-ramarno" {
		t.Fatalf("Ramarno variant = %s", got)
	}
	// The scroll-close route plays it once.
	b.handleRewardClosed(game.InterfaceClosedEvent{Player: p, InterfaceID: 153})
	if bimAttr(p, bimRewardPendingAttr) != 0 {
		t.Fatal("reward-pending not consumed by scroll close")
	}
	bimAction(b, p, ramarnoNPCID, bimActionRamarnoDeparts)
	h.processTicks(4)
	if bimAttr(p, bimMetRamarnoAttr) != 1 {
		t.Fatal("met-ramarno not set after departs")
	}
	if got := bimVariantOf(b, p, ramarnoWorldNPCID); got != "" {
		t.Fatalf("Ramarno variant after meeting = %s, want fallthrough", got)
	}
	lines := b.journal(p, b.quest, bimStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal = %v", lines)
	}
	// Post-quest Atlas workouts and sandwich knowledge.
	if got := bimVariantOf(b, p, atlasNPCID); got != "" {
		t.Fatalf("Atlas variant with no sessions = %s, want fallthrough", got)
	}
	p.SetAttribute(bimAtlasSessionsAttr, 1)
	if got := bimVariantOf(b, p, atlasNPCID); got !=
		"Below Ice Mountain/after-the-completion-of-below-ice-mountain-first-workout" {
		t.Fatalf("Atlas post-quest variant = %s", got)
	}
	if !b.knowsSandwich(p) {
		t.Fatal("sandwich recipe not known after completion")
	}
}

// TestBelowIceMountainLoginRecovery: scene/training
// recovery attributes and the guardian-stage arena
// re-entry at login.
func TestBelowIceMountainLoginRecovery(t *testing.T) {
	h := newHarness(t)
	b := h.rt.belowIceMountain
	p, sess := newTestPlayer("bimlogin")
	p.SetAttribute(questPointsAttribute, 16)
	bimChoice(b, p, willowNPCID, "Yes")

	p.SetAttribute(bimStorySceneAttr, 1)
	b.handleLogin(&plugins.PlayerLoginEvent{Player: p, Username: "bimlogin"})
	if p.Location() != (game.Location{X: 2956, Y: 3368, Z: 0}) {
		t.Fatalf("player at %v after RPS recovery", p.Location())
	}
	if bimAttr(p, bimStorySceneAttr) != 0 {
		t.Fatal("story scene attribute not cleared")
	}
	p.SetAttribute(bimTrainingAttr, 1)
	b.handleLogin(&plugins.PlayerLoginEvent{Player: p, Username: "bimlogin"})
	if p.Location() != (game.Location{X: 3075, Y: 3440, Z: 0}) {
		t.Fatalf("player at %v after training recovery", p.Location())
	}

	p.SetAttribute(bimMainProgressAttr, 30)
	b.quest.SetStage(p, bimStageGuardian)
	b.handleLogin(&plugins.PlayerLoginEvent{Player: p, Username: "bimlogin"})
	if b.arenas[p] == nil || b.guardians[p] == nil {
		t.Fatal("guardian arena/guardian not restored at login")
	}
	if got := sess.GetVarbit(bimCheckalVarbit); got != 45 {
		t.Fatalf("crew varbit at guardian = %d, want 45", got)
	}
	b.handlePlayerLogout(&plugins.PlayerLogoutEvent{Player: p, Username: "bimlogin"})
	if b.arenas[p] != nil || b.guardians[p] != nil {
		t.Fatal("arena/guardian not cleared at logout")
	}
}

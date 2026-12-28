package quests

import (
	"testing"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func ttVariant(q *touristTrap, p *game.Player, npcID int) string {
	return p81VariantOf(q.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: npcID,
	}))
}

func ttObject(p *game.Player, id int, loc game.Location) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: id, Location: loc,
		Object: game.NewGameObject(id, loc, 10, 0, nil),
	}
}

// TestTouristTrapQuest: start, captain key, camp entry,
// slave trade, guard, Shabim plans/dart/pineapple, Ana
// barrel route, driver bribe, escape, completion and
// the two-of-four XP choice.
func TestTouristTrapQuest(t *testing.T) {
	h := newHarness(t)
	q := h.rt.touristTrap
	if q == nil {
		t.Fatal("The Tourist Trap not registered")
	}
	q.roll = func() float64 { return 0 } // always succeed
	p, sess := newTestPlayer("tourist")
	_ = p.GetCombat()

	if got := ttVariant(q, p, 4640); got != "/starting-off" {
		t.Fatalf("Irena start variant = %s", got)
	}
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 4640, Hook: ttStartHook,
	})
	if q.stage(p) != ttStageStarted {
		t.Fatalf("stage = %d, want started", q.stage(p))
	}
	// Ana gives the wrought iron key once.
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 4640, StepID: ttGiveKeyStep,
	})
	if !p83Held(p, ttWroughtKeyItem, 1) {
		t.Fatal("wrought iron key not given")
	}

	// Captain death advances; drop context owns the key.
	ctx := &npcdrops.KillContextEvent{
		Player: p, NpcID: ttCaptainNPC,
		Context: &npcdrops.KillContext{},
	}
	q.handleDropContext(ctx)
	if !p83Held(p, ttMetalKeyItem, 1) ||
		!ctx.Context.HandledItemIDs[ttMetalKeyItem] ||
		!sess.hasMessage(ttCaptainKeyLine) {
		t.Fatal("captain key drop context failed")
	}
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: ttCaptainNPC})
	if q.stage(p) != ttStageMetalKey {
		t.Fatalf("stage = %d, want metal key", q.stage(p))
	}

	// Camp gate: no desert clothes refused, then entry.
	p.SetLocation(game.Location{X: 3270, Y: 3029, Z: 0})
	if !q.openCampGate(ttObject(p, 2673, ttCampGateTile)) ||
		!sess.hasMessage("The guards will not let you in without desert clothes.") {
		t.Fatal("camp gate clothes refusal failed")
	}
	for _, id := range []int{ttDesertShirtItem, ttDesertRobeItem, ttDesertBootsItem} {
		p.Inventory().Adds(id, 1)
	}
	if got := ttVariant(q, p, 4632); got !=
		"/inside-the-camp-talking-to-the-male-slave-after-he-offers-to-trade" {
		t.Fatalf("male slave variant = %s", got)
	}
	q.openCampGate(ttObject(p, 2673, ttCampGateTile))
	if q.stage(p) != ttStageEnteredCamp || p.Location() != ttCampGateTile {
		t.Fatalf("camp entry: stage %d at %v", q.stage(p), p.Location())
	}

	// Trade desert for slave clothes; escaping varbit on.
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: 4632, Option: "Yes, I'll trade.",
	})
	if q.stage(p) != ttStageSlaveClothes || !q.hasSlaveClothes(p) ||
		p83Held(p, ttDesertShirtItem, 1) {
		t.Fatal("slave trade failed")
	}
	if sess.varbitStat[ttVarbitMineSlave] != 1 {
		t.Fatal("escaping slave varbit not set")
	}
	// Escaping slave caught: varbit back off.
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: ttEscapingSlaveNPC, StepID: ttEscapingBackStep,
	})
	if sess.varbitStat[ttVarbitMineSlave] != 0 {
		t.Fatal("escaping slave varbit not cleared")
	}

	// Mine door needs worn slave clothes.
	q.openMineDoor(ttObject(p, 2675, game.Location{X: 3301, Y: 3036, Z: 0}))
	if !sess.hasMessage("Only slaves may go down there.") {
		t.Fatal("mine door refusal failed")
	}
	p.Equipment().SetItem(game.BodySlot, game.NewItem(ttSlaveShirtItem, 1))
	p.Equipment().SetItem(game.LegSlot, game.NewItem(ttSlaveRobeItem, 1))
	p.Equipment().SetItem(game.FeetSlot, game.NewItem(ttSlaveBootsItem, 1))
	p.Inventory().DeleteNumber(ttSlaveShirtItem, 1)
	p.Inventory().DeleteNumber(ttSlaveRobeItem, 1)
	p.Inventory().DeleteNumber(ttSlaveBootsItem, 1)
	q.openMineDoor(ttObject(p, 2675, game.Location{X: 3301, Y: 3036, Z: 0}))
	if p.Location() != ttMine1Tile {
		t.Fatalf("mine entry at %v", p.Location())
	}

	// Guard talked, leave camp, Shabim task + Bedabin key.
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 4660, StepID: ttGuardTalkedStep,
	})
	if q.stage(p) != ttStageGuardTalked {
		t.Fatalf("stage = %d, want guard talked", q.stage(p))
	}
	p.SetLocation(game.Location{X: 3280, Y: 3029, Z: 0})
	q.openCampGate(ttObject(p, 2673, ttCampGateTile))
	if q.stage(p) != ttStageLeftCamp || p.Location() != ttCampExitTile {
		t.Fatal("leaving camp failed")
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: ttShabimNPC, StepID: ttShabimKeyStep,
	})
	if q.stage(p) != ttStageShabimTask || !p83Held(p, ttBedabinKeyItem, 1) {
		t.Fatal("Shabim task/key failed")
	}

	// Chest: bookcase + distraction gates, then plans.
	chest := ttObject(p, ttChestObject, game.Location{})
	q.openChest(chest)
	if !sess.hasMessage("The captain spots you before you manage to open the chest...") {
		t.Fatal("chest distraction gate failed")
	}
	q.searchBookcase(ttObject(p, ttBookcaseObject, game.Location{}))
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: ttSiadNPC, StepID: ttSiadDistractedStep,
	})
	if q.stage(p) != ttStageSearchedBook {
		t.Fatalf("stage = %d, want searched bookcase", q.stage(p))
	}
	q.openChest(chest)
	if q.stage(p) != ttStageHasPlans || !p83Held(p, ttPlansItem, 1) {
		t.Fatal("plans not granted")
	}

	// Anvil: level gate, failure roll, success.
	anvil := ttObject(p, ttAnvilObject, game.Location{})
	p.Inventory().Adds(ttHammerItem, 1)
	p.Inventory().Adds(ttBronzeBarItem, 1)
	q.useAnvil(anvil)
	if !sess.hasMessage("You need a Smithing level of 20 to make the prototype dart tip.") {
		t.Fatal("anvil level gate failed")
	}
	lcSetLevel(p, game.SkillSmithing, 20)
	q.roll = func() float64 { return 0.999 }
	q.useAnvil(anvil)
	if !sess.hasMessage("You fail to forge the prototype dart tip.") ||
		!p83Held(p, ttBronzeBarItem, 1) {
		t.Fatal("anvil failure should keep the bar")
	}
	q.roll = func() float64 { return 0 }
	q.useAnvil(anvil)
	if q.stage(p) != ttStageDartTip || !p83Held(p, ttDartTipItem, 1) ||
		p83Held(p, ttBronzeBarItem, 1) {
		t.Fatal("dart tip smithing failed")
	}

	// Feathers: short, level gate, failure spends, success.
	featherUse := func() *plugins.PluginItemOnItemEvent {
		return &plugins.PluginItemOnItemEvent{
			Player: p, UsedItemID: ttFeatherItem, UsedWithItemID: ttDartTipItem,
		}
	}
	q.handleItemOnItem(featherUse())
	if !sess.hasMessage("You need 10 feathers to fletch the prototype dart.") {
		t.Fatal("feather count gate failed")
	}
	p.Inventory().Adds(ttFeatherItem, 20)
	q.handleItemOnItem(featherUse())
	if !sess.hasMessage("You need a Fletching level of 10 to attach the feathers.") {
		t.Fatal("fletching level gate failed")
	}
	lcSetLevel(p, game.SkillFletching, 10)
	q.roll = func() float64 { return 0.999 }
	q.handleItemOnItem(featherUse())
	if p.Inventory().GetAmount(ttFeatherItem) != 10 ||
		!sess.hasMessage("You fail to attach the feathers to the dart tip.") {
		t.Fatal("feather failure should spend ten")
	}
	q.roll = func() float64 { return 0 }
	fletchBefore := p.Skills().Experience(game.SkillFletching)
	q.handleItemOnItem(featherUse())
	if q.stage(p) != ttStagePrototypeDart || !p83Held(p, ttDartItem, 1) ||
		p.Skills().Experience(game.SkillFletching)-fletchBefore != ttDartFletchingXP {
		t.Fatal("prototype dart fletching failed")
	}

	// Shabim pineapple swap keeps the plans.
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: ttShabimNPC, StepID: ttShabimPineapple,
	})
	if q.stage(p) != ttStageHasPineapple || !p83Held(p, ttPineappleItem, 1) ||
		p83Held(p, ttDartItem, 1) || !p83Held(p, ttPlansItem, 1) {
		t.Fatal("pineapple swap failed")
	}
	// Lost pineapple replacement choice.
	p.Inventory().DeleteNumber(ttPineappleItem, 1)
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: ttShabimNPC, Option: "I am looking for a pineapple.",
	})
	if !p83Held(p, ttPineappleItem, 1) {
		t.Fatal("pineapple replacement failed")
	}

	// Pineapple on guard (item-on-NPC transcript), then
	// the handover action distracts him.
	reqs := tsCapture(h)
	q.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: 4660, ItemID: ttPineappleItem,
	})
	if got := tsLastVariant(*reqs); got != ttPage+"/"+ttPineappleVar {
		t.Fatalf("pineapple transcript = %s", got)
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 4660, StepID: ttPineappleStep,
	})
	if q.stage(p) != ttStageGuardDistracted || p83Held(p, ttPineappleItem, 1) {
		t.Fatal("guard distraction failed")
	}

	// Deep mine, barrel, cart east, Ana in barrel.
	q.enterDeepMine(ttObject(p, 2698, game.Location{}))
	if q.stage(p) != ttStageInDeepMine || p.Location() != ttDeepMineTile {
		t.Fatal("deep mine entry failed")
	}
	q.searchBarrel(ttObject(p, 2680, game.Location{X: 3285, Y: 9414, Z: 0}))
	if q.stage(p) != ttStageHasBarrel || !p83Held(p, ttBarrelItem, 1) {
		t.Fatal("barrel take failed")
	}
	q.searchMineCart(ttObject(p, ttMineCartObject, game.Location{}))
	if q.stage(p) != ttStageEastMine || p.Location() != ttEastMineTile {
		t.Fatal("mine cart east failed")
	}
	q.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: ttAnaNPC, ItemID: ttBarrelItem,
	})
	if q.stage(p) != ttStageAnaInBarrel || !p83Held(p, ttAnaBarrelItem, 1) ||
		sess.varbitStat[ttVarbitAnaState] != 1 {
		t.Fatal("Ana in barrel failed")
	}

	// Ana into mine cart, ride back, retrieve, winch.
	q.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: ttMineCartObject, ItemID: ttAnaBarrelItem,
	})
	if q.stage(p) != ttStageAnaOnCart || p.Location() != ttWestMineCartTile ||
		p83Held(p, ttAnaBarrelItem, 1) {
		t.Fatal("Ana on mine cart failed")
	}
	q.searchMineCart(ttObject(p, ttMineCartObject, game.Location{}))
	if q.stage(p) != ttStageAnaSentUp {
		t.Fatalf("stage = %d, want Ana sent up", q.stage(p))
	}
	q.searchBarrel(ttObject(p, ttCartAnaBarrelObject, ttCartAnaBarrelLoc))
	if got := tsLastVariant(*reqs); got != ttPage+"/"+ttCartAnaSearch {
		t.Fatalf("cart Ana search transcript = %s", got)
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: ttAnaNPC, StepID: ttCartAnaPickupStep,
	})
	if !p83Held(p, ttAnaBarrelItem, 1) {
		t.Fatal("cart Ana pickup failed")
	}
	q.useWinchBucket(ttObject(p, ttWinchBucketObject, game.Location{}))
	if p83Held(p, ttAnaBarrelItem, 1) {
		t.Fatal("winch bucket should take Ana")
	}
	q.operateWinch(ttObject(p, ttWinchObject, game.Location{}))
	if q.stage(p) != ttStageAnaSurface || p.Location() != ttCampWinchTile ||
		sess.varbitStat[ttVarbitAnaWinch] != 1 {
		t.Fatal("winch surface failed")
	}
	q.searchBarrel(ttObject(p, 18963, game.Location{X: 3278, Y: 3018, Z: 0}))
	if !p83Held(p, ttAnaBarrelItem, 1) ||
		sess.varbitStat[ttVarbitAnaWinch] != 0 {
		t.Fatal("winch barrel search failed")
	}

	// Ana onto camp cart, driver bribe, escape.
	q.searchWoodenCart(ttObject(p, 2682, game.Location{}))
	if q.stage(p) != ttStageAnaOnCampCart ||
		sess.varbitStat[ttVarbitCartAna] != 1 {
		t.Fatal("Ana on camp cart failed")
	}
	p.Inventory().Adds(ttCoinsItem, 150)
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: ttDriverNPC,
		Text: "Okay, get in the back of the cart then!",
	}
	q.handleDriverLine(line)
	if line.After == nil {
		t.Fatal("driver bribe line not hooked")
	}
	line.After()
	if q.stage(p) != ttStageEscaped ||
		p.Inventory().GetAmount(ttCoinsItem) != 50 {
		t.Fatal("driver bribe failed")
	}
	q.searchWoodenCart(ttObject(p, 2682, game.Location{}))
	if q.stage(p) != ttStageReturned || p.Location() != ttShantayPassTile ||
		!p83Held(p, ttAnaBarrelItem, 1) ||
		sess.varbitStat[ttVarbitIrenaState] != 1 ||
		sess.varbitStat[ttVarbitCartAna] != 2 {
		t.Fatal("escape to Shantay Pass failed")
	}

	// Completion: 2 QP, Ana handed over.
	pointsBefore := attrInt(p.GetAttribute(questPointsAttribute))
	complete := &game.NpcDialogueActionEvent{
		Player: p, NPCID: 4640, StepID: ttCompleteStep,
	}
	q.handleAction(complete)
	if !q.quest.IsComplete(p) || !complete.Handled ||
		attrInt(p.GetAttribute(questPointsAttribute))-pointsBefore != 2 ||
		p83Held(p, ttAnaBarrelItem, 1) {
		t.Fatal("completion failed")
	}
	if got := ttVariant(q, p, 4640); got != "/standard-dialogue-after-tourist-trap" {
		t.Fatalf("post-quest Irena variant = %s", got)
	}

	// Two-of-four 4,650 XP choice, third refused.
	agilityBefore := p.Skills().Experience(game.SkillAgility)
	smithingBefore := p.Skills().Experience(game.SkillSmithing)
	thievingBefore := p.Skills().Experience(game.SkillThieving)
	for _, option := range []string{"Agility.", "Smithing.", "Thieving."} {
		q.handleChoice(&game.NpcDialogueChoiceEvent{
			Player: p, NPCID: 4640, Option: option,
		})
	}
	if p.Skills().Experience(game.SkillAgility)-agilityBefore != ttQuestXP ||
		p.Skills().Experience(game.SkillSmithing)-smithingBefore != ttQuestXP ||
		p.Skills().Experience(game.SkillThieving) != thievingBefore ||
		!sess.hasMessage("You gain 4,650 Agility experience.") {
		t.Fatal("XP choice failed")
	}
}

// TestTouristTrapDriverRiotAndConditions: the riot line
// needs no coins; prose conditions answer.
func TestTouristTrapDriverRiotAndConditions(t *testing.T) {
	h := newHarness(t)
	q := h.rt.touristTrap
	p, _ := newTestPlayer("riot")
	q.quest.SetStage(p, ttStageAnaOnCampCart)
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: ttDriverNPC,
		Text: "Oh, right... Okay, you'd better jump in the cart then! Quickly!",
	}
	q.handleDriverLine(line)
	if line.After == nil {
		t.Fatal("riot line not hooked")
	}
	line.After()
	if q.stage(p) != ttStageEscaped {
		t.Fatal("riot escape failed")
	}

	cond := func(npcID int, text, stepID string) *bool {
		return q.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: npcID},
			Text:               text, StepID: stepID, HasStepID: stepID != "",
		})
	}
	if got := cond(ttDriverNPC, "coins", ttDriverCoinsCond); got == nil || !*got {
		t.Fatal("driver insufficient-coins condition failed")
	}
	p.Inventory().Adds(ttCoinsItem, 100)
	if got := cond(ttDriverNPC, "coins", ttDriverCoinsCond); got == nil || *got {
		t.Fatal("driver sufficient-coins condition failed")
	}
	if got := cond(4640, "If the player does not have the metal key:", ""); got == nil || !*got {
		t.Fatal("metal key condition failed")
	}
	if got := cond(9999, "does not have the metal key", ""); got != nil {
		t.Fatal("unknown NPC condition should not answer")
	}
	// Legacy stage migration on login values.
	p2, _ := newTestPlayer("legacy")
	q.quest.SetStage(p2, 20)
	q.migrateLegacyStage(p2)
	if q.stage(p2) != ttStageShabimTask {
		t.Fatalf("legacy stage = %d", q.stage(p2))
	}
}

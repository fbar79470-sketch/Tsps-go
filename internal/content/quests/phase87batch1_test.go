package quests

// Phase 87 batch 1 tests: In Aid of the Myreque and
// Recruitment Drive — start gates, progression,
// completion/rewards/journals, and bespoke legs (crate,
// escort, rod; the seven rooms, course pass/fail/quit).

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/enchantjewellery"
	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type p87Clock struct{ cycle int64 }

func (c *p87Clock) ticks(h *harness, n int) {
	for i := 0; i < n; i++ {
		c.cycle++
		h.tasks.Process(c.cycle)
	}
}

func p87AdvanceDialogue(p *game.Player) {
	manager := p.GetDialogueManager()
	for i := 0; i < 60 && manager != nil && manager.IsActive(); i++ {
		manager.Advance()
	}
}

func p87PromptChoose(t *testing.T, h *harness, p *game.Player, label string) {
	t.Helper()
	_, options, pending := h.prompts.GetPending(p)
	if !pending {
		t.Fatalf("no prompt pending, want %q", label)
	}
	for index, option := range options {
		if option == label {
			if !h.prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, index+1, 219) {
				t.Fatalf("prompt %q not handled", label)
			}
			return
		}
	}
	t.Fatalf("prompt options %v lack %q", options, label)
}

func p87Object(p *game.Player, objectID int, loc game.Location, option string) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player: p, Object: game.NewGameObject(objectID, loc, 10, 0, nil),
		Definition: bkfObjectDef{id: objectID, interactions: []string{option}},
		ObjectID:   objectID, ClickType: 1, Option: option, HasOption: true,
		Location: loc,
	}
}

func p87ItemOnObject(p *game.Player, itemID, objectID int, loc game.Location) *plugins.ItemOnObjectEvent {
	return &plugins.ItemOnObjectEvent{
		Player: p, ObjectID: objectID, ItemID: itemID, Location: loc,
	}
}

// ---- In Aid of the Myreque ----

func TestInAidOfTheMyrequeFlow(t *testing.T) {
	h := newHarness(t)
	q := h.rt.inAid
	if q == nil || q.quest == nil {
		t.Fatal("in aid of the myreque not registered")
	}
	p, session := newTestPlayer("inAidFlow")
	hook := func() {
		q.handleStartHook(&game.NpcDialogueHookEvent{
			Player: p, NPCID: 5048, Hook: iaStartHook,
		})
	}
	// Start gate: prereq quests and skills both refuse.
	hook()
	p86Stage(t, q.quest, p, 0, "start refused")
	if !session.hasMessage("You must have completed In Search of the Myreque to start this quest.") ||
		!session.hasMessage("You need 25 Crafting to start this quest.") {
		t.Fatalf("requirement messages missing: %v", session.messages)
	}
	if !p85JournalHas(q.journal(p, q.quest, 0, nil), "Veliaf Hurtz") {
		t.Fatal("journal at stage 0")
	}
	for _, key := range []string{
		"in_search_of_the_myreque", "nature_spirit",
		"priest_in_peril", "the_restless_ghost",
	} {
		p86Complete(t, h, p, key)
	}
	p.Skills().SetMaxLevel(game.SkillCrafting, 25)
	p.Skills().SetMaxLevel(game.SkillMining, 15)
	p.Skills().SetMaxLevel(game.SkillMagic, 7)
	p.Skills().SetMaxLevel(game.SkillAgility, 25)
	hook()
	p86Stage(t, q.quest, p, iaStageStarted, "start hook")
	if !p85JournalHas(q.journal(p, q.quest, iaStageStarted, nil), "Burgh de Rott") {
		t.Fatal("journal at start")
	}

	// Food on the gate chest, then a citizen's directions.
	p81Give(p, 329, 1)
	q.handleItemOnObject(p87ItemOnObject(p, 329, iaOpenChestID, game.Location{}))
	p86Stage(t, q.quest, p, iaStageFoodPlaced, "food placed")
	q.handleDialogueChoice(&game.NpcDialogueChoiceEvent{
		Player: p, Option: "Are there any 'out of the way' places here?",
	})
	p86Stage(t, q.quest, p, iaStageToldInn, "told of the inn")

	// Entrance rubble needs a pickaxe (mining seam stubbed).
	q.handleObjectInteraction(p87Object(p, iaRubbleEntranceID, iaEntranceTrapTile, "Mine"))
	p86Stage(t, q.quest, p, iaStageToldInn, "rubble without pickaxe")
	origEmit := h.rt.emit
	h.rt.emit = func(name string, payload any) {
		if req, ok := payload.(*mining.BestPickaxeRequest); ok {
			req.Pickaxe = &mining.Pickaxe{ID: 1265}
			return
		}
		origEmit(name, payload)
	}
	q.handleObjectInteraction(p87Object(p, iaRubbleEntranceID, iaEntranceTrapTile, "Mine"))
	p86Stage(t, q.quest, p, iaStageEntranceMined, "entrance mined")
	q.handleObjectInteraction(p87Object(p, iaTrapdoorClosedID, iaEntranceTrapTile, "Open"))
	p86Stage(t, q.quest, p, iaStageTrapdoorOpen, "trapdoor open")
	for index, id := range iaBasementRubbleIDs {
		q.handleObjectInteraction(p87Object(p, id, iaBasementRubbleTiles[index], "Mine"))
	}
	h.rt.emit = origEmit
	p81Give(p, iaSpadeItemID, 1)
	p81Give(p, iaBucketItemID, 1)
	q.handleItemOnObject(p87ItemOnObject(p, iaSpadeItemID, iaPileOfRubbleID, iaBasementPileTile))
	p86Stage(t, q.quest, p, iaStageCellarCleared, "cellar cleared")
	if !p81Has(p, iaBucketRubbleItemID, 1) {
		t.Fatal("bucket of rubble not given")
	}

	// Store agreed; roof and wall repairs consume the kit.
	q.handleDialogueChoice(&game.NpcDialogueChoiceEvent{
		Player: p, Option: "I'd like to help fix up the town.",
	})
	p86Stage(t, q.quest, p, iaStageStoreAgreed, "store agreed")
	repairKit := func() {
		p81Give(p, 2347, 1) // hammer
		p81Give(p, plankItemID, 3)
		p81Give(p, 1539, 12)
	}
	repairKit()
	q.handleChosenCondition(&game.NpcDialogueConditionEvent{
		Player: p, StepID: "QvHBD5",
	})
	p86Stage(t, q.quest, p, iaStageRoofFixed, "roof fixed")
	if p81Has(p, plankItemID, 1) {
		t.Fatal("roof repair did not consume planks")
	}
	repairKit()
	q.handleChosenCondition(&game.NpcDialogueConditionEvent{
		Player: p, StepID: "JHVR_s",
	})
	p86Stage(t, q.quest, p, iaStageWallFixed, "wall fixed")

	// Crate given, filled (fish type pinned to mackerel),
	// handed in.
	q.handleChosenCondition(&game.NpcDialogueConditionEvent{
		Player: p, StepID: "A1yJWY",
	})
	p86Stage(t, q.quest, p, iaStageCrateGiven, "crate given")
	if !p81Has(p, iaCrateEmptyItemID, 1) {
		t.Fatal("empty crate not given")
	}
	p.SetAttribute(iaCrateFishTypeAt, 0)
	p81Give(p, iaBronzeAxeItemID, iaCrateAxesNeeded)
	p81Give(p, iaRawMackerelItemID, iaCrateFishNeeded)
	p81Give(p, tinderboxItemID, iaCrateTinderNeeded)
	for _, itemID := range []int{iaBronzeAxeItemID, iaRawMackerelItemID, tinderboxItemID} {
		q.handleItemOnItem(&plugins.PluginItemOnItemEvent{
			Player: p, UsedItemID: itemID, UsedWithItemID: iaCrateEmptyItemID,
		})
	}
	if !q.crateComplete(p) || !p81Has(p, iaCrateFullItemID, 1) {
		t.Fatal("crate not packed")
	}
	if !p85JournalHas(q.journal(p, q.quest, iaStageCrateGiven, nil), "Bronze axes: 10/10") {
		t.Fatal("crate journal lines")
	}
	q.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: "UsJ9P-",
	})
	p86Stage(t, q.quest, p, iaStageCrateHanded, "crate handed")

	// Booth, bank wall, Cornelius recruited.
	p.Inventory().ResetItems()
	repairKit()
	p81Give(p, plankItemID, 2)
	p81Give(p, 1539, 8)
	p81Give(p, iaSwampPasteItemID, 1)
	q.handleChosenCondition(&game.NpcDialogueConditionEvent{
		Player: p, StepID: "EEIDrs",
	})
	p86Stage(t, q.quest, p, iaStageBoothFixed, "booth fixed")
	repairKit()
	q.handleChosenCondition(&game.NpcDialogueConditionEvent{
		Player: p, StepID: "5z92aE",
	})
	p86Stage(t, q.quest, p, iaStageBankWallFixed, "bank wall fixed")
	q.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: "rqRnfa",
	})
	p86Stage(t, q.quest, p, iaStageBanker, "banker")

	// Furnace: hole, fuel, light (cutscene lands on
	// Gadderanks' arrival).
	p81Give(p, iaSteelBarItemID, 2)
	q.handleChosenCondition(&game.NpcDialogueConditionEvent{
		Player: p, StepID: "h2dEwU",
	})
	p86Stage(t, q.quest, p, iaStageFurnaceFixed, "furnace fixed")
	p81Give(p, iaCoalItemID, 1)
	q.handleChosenCondition(&game.NpcDialogueConditionEvent{
		Player: p, StepID: "6cW9G2",
	})
	p86Stage(t, q.quest, p, iaStageFurnaceFuelled, "furnace fuelled")
	p81Give(p, tinderboxItemID, 1)
	q.handleChosenCondition(&game.NpcDialogueConditionEvent{
		Player: p, StepID: "hnlXcN",
	})
	p86Stage(t, q.quest, p, iaStageGadderanks, "gadderanks arrives")

	// The fight: two juvinates down ends it wounded.
	q.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: "p2YbVD",
	})
	p86Stage(t, q.quest, p, iaStageFight, "fight")
	for i := 0; i < 2; i++ {
		q.handleNpcDeath(&plugins.NpcDeathEvent{
			Killer: p, NpcID: iaJuviFight1ID,
		})
	}
	p86Stage(t, q.quest, p, iaStageWounded, "wounded")
	q.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: "G9lEti",
	})
	p86Stage(t, q.quest, p, iaStageGadderDead, "gadderhammer")
	if !p81Has(p, iaGadderhammerItemID, 1) {
		t.Fatal("gadderhammer not given")
	}
	// Lost hammer buyback.
	p81Delete(p, iaGadderhammerItemID, 1)
	p81Give(p, coinsItemID, 3000)
	q.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: "6qLnJV",
	})
	if !p81Has(p, iaGadderhammerItemID, 1) || p81Has(p, coinsItemID, 1) {
		t.Fatal("hammer buyback failed")
	}

	// Veliaf to the store, hideout talk, Ivan's supplies.
	q.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: "OCv2XT",
	})
	p86Stage(t, q.quest, p, iaStageVeliafStore, "veliaf store")
	q.handleChosenCondition(&game.NpcDialogueConditionEvent{
		Player: p, StepID: "RRQbon",
	})
	p86Stage(t, q.quest, p, iaStageHideoutTalk, "hideout talk")
	for _, itemID := range []int{
		iaSteelHelmItemID, iaSteelChainItemID, iaSteelLegsItemID,
		iaSilverSickleItemID,
	} {
		p81Give(p, itemID, 1)
		q.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
			Player: p, NpcID: iaIvanSpawnID, ItemID: itemID,
		})
	}
	if !q.ivanHasSteel(p) || !q.hasBit(p, iaBitIvanSickle) {
		t.Fatal("ivan supplies not recorded")
	}
	p81Give(p, 329, 20)
	q.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: iaIvanSpawnID, ItemID: 329,
	})
	if got := p81Attr(p, iaIvanFoodAttr); got != iaIvanFoodMax {
		t.Fatalf("ivan food = %d, want %d", got, iaIvanFoodMax)
	}

	// Escort: two juvinate deaths reach Drezel.
	q.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: "l-COOf",
	})
	p86Stage(t, q.quest, p, iaStageEscort, "escort")
	for i := 0; i < 2; i++ {
		q.handleNpcDeath(&plugins.NpcDeathEvent{
			Killer: p, NpcID: iaJuviFight2ID,
		})
	}
	p86Stage(t, q.quest, p, iaStageDrezel, "drezel")

	// Library key, keyhole, book, boards, mould.
	q.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: "fTKBGC",
	})
	p86Stage(t, q.quest, p, iaStageLibraryKey, "library key")
	q.handleItemOnObject(p87ItemOnObject(p, iaLibraryKeyItemID, iaKeyholeID, game.Location{}))
	p86Stage(t, q.quest, p, iaStageLibraryOpen, "library open")
	q.handleObjectInteraction(p87Object(p, iaBookcaseSevenID, game.Location{}, "Search"))
	if !p81Has(p, iaSleepingSevenItemID, 1) {
		t.Fatal("sleeping seven not found")
	}
	q.handleItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: iaSleepingSevenItemID, Option: "Read",
	})
	p86Stage(t, q.quest, p, iaStageBookRead, "book read")
	q.handleItemOnObject(p87ItemOnObject(p, 2347, iaWoodenBoardsID, iaBoardsTile))
	p86Stage(t, q.quest, p, iaStageBoardsRemoved, "boards removed")
	p81Give(p, iaSoftClayItemID, 1)
	q.handleItemOnObject(p87ItemOnObject(p, iaSoftClayItemID, iaCoffinID, game.Location{}))
	p86Stage(t, q.quest, p, iaStageMould, "mould")
	if !p81Has(p, iaRodMouldItemID, 1) {
		t.Fatal("rod mould not given")
	}

	// Craft, enchant (recipe + cast seams), bless, hand in.
	p81Give(p, iaSilverBarItemID, 1)
	p81Give(p, iaMithrilBarItemID, 1)
	p81Give(p, iaSapphireItemID, 1)
	q.handleItemOnObject(p87ItemOnObject(p, iaSilverBarItemID, iaWorkingFurnaceID, iaFurnaceTile))
	if !p81Has(p, iaSilvthrillRodItemID, 1) {
		t.Fatal("silvthrill rod not crafted")
	}
	recipe := &enchantjewellery.EnchantRecipeRequest{
		Player: p, SpellName: "Lvl-1 Enchant", ItemID: iaSilvthrillRodItemID,
	}
	q.provideRodEnchantRecipe(recipe)
	if recipe.ResultID != iaEnchantedRodItemID {
		t.Fatalf("enchant recipe result = %d", recipe.ResultID)
	}
	p81Delete(p, iaSilvthrillRodItemID, 1)
	p81Give(p, iaEnchantedRodItemID, 1)
	q.finishRodEnchant(recipe)
	p86Stage(t, q.quest, p, iaStageRodEnchanted, "rod enchanted")
	// Blessing needs the rope.
	q.handleItemOnObject(p87ItemOnObject(p, iaEnchantedRodItemID, iaPaterdomusWellID, game.Location{}))
	p86Stage(t, q.quest, p, iaStageRodEnchanted, "bless without rope")
	p81Give(p, iaRopeItemID, 1)
	q.handleItemOnObject(p87ItemOnObject(p, iaEnchantedRodItemID, iaPaterdomusWellID, game.Location{}))
	p86Stage(t, q.quest, p, iaStageRodBlessed, "rod blessed")
	if !p81Has(p, iaRodOfIvandisItemID, 1) {
		t.Fatal("rod of ivandis not given")
	}

	attackXP := p.Skills().Experience(game.SkillAttack)
	q.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: "ruxiLW",
	})
	p86Stage(t, q.quest, p, iaStageComplete, "complete")
	if !q.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := p.Skills().Experience(game.SkillAttack) - attackXP; got != iaRewardXP {
		t.Fatalf("attack xp reward = %d, want %d", got, iaRewardXP)
	}
	if session.varbitStat[iaVarbit] != iaStageCompleteWire {
		t.Fatalf("completion varbit = %d, want %d",
			session.varbitStat[iaVarbit], iaStageCompleteWire)
	}
	if !p85JournalHas(q.journal(p, q.quest, iaStageComplete, nil), "QUEST COMPLETE") {
		t.Fatal("complete journal")
	}
	// Library-key recovery after completion.
	p81Delete(p, iaLibraryKeyItemID, 1)
	q.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, StepID: "7Z6IoI",
	})
	if !p81Has(p, iaLibraryKeyItemID, 1) {
		t.Fatal("library key recovery failed")
	}
}

// ---- Recruitment Drive ----

func p87Line(text string) definition.DialogueStep {
	return definition.DialogueStep{Type: "line", Text: text, HasText: true}
}

func p87Condition(id string, steps ...definition.DialogueStep) definition.DialogueStep {
	return definition.DialogueStep{Type: "condition", ID: id, Steps: steps, HasSteps: true}
}

func p87RecruitmentFixture() *definition.TranscriptRecord {
	pass := func(id string, lines ...string) definition.DialogueStep {
		var steps []definition.DialogueStep
		for _, line := range lines {
			steps = append(steps, p87Line(line))
		}
		return p87Condition(id, steps...)
	}
	clue := func(id, text string) definition.DialogueStep {
		return p87Condition(id, p87Line(text))
	}
	riddle := func(id string, choice bool) definition.DialogueStep {
		steps := []definition.DialogueStep{p87Line("Riddle " + id)}
		if choice {
			steps = append(steps, definition.DialogueStep{
				Type: "choice", Prompt: "Select an option",
				Options: []definition.DialogueOptionStep{
					{Text: "The wolves."}, {Text: "The sheep."},
					{Text: "The number of false statements here is three."},
					{Text: "Bucket A (32 degrees)"},
				},
			})
		}
		return p87Condition(id, steps...)
	}
	variants := map[string][]definition.DialogueStep{
		rdVariantAmikStart:  {p87Line("Amik start")},
		rdVariantAmikAgain:  {p87Line("Amik again")},
		rdVariantTiffyRetry: {p87Line("Tiffy retry")},
		rdVariantTiffyFail:  {p87Line("Tiffy fail")},
		rdVariantTiffyStart: {
			p87Condition(rdTiffyReadyID,
				p87Line("Jolly good show!"),
				p87Line("Here we go!"), p87Line("Oops."),
				p87Line("Here we are!")),
		},
		rdVariantTiffyFinish: {
			p87Line("Welcome to the Temple Knights."),
			{Type: "message", ID: rdRespawnMessageID,
				Text: "Your respawn point has moved.", HasText: true},
		},
		rdKuamDefeatVariant: {
			pass(rdPassConditionIDs[0], "Well done."),
			pass(rdPassConditionIDs[1], "One more to go."),
			pass(rdPassConditionIDs[2], "All five!"),
		},
		rdTableTouchVariant: {
			p87Condition(rdTableFailID, p87Line("No... I am very sorry.")),
		},
		"the-tests-sir-spishyus-entering-the-room": {p87Line("Spishyus intro")},
		"the-tests-sir-spishyus-talking-to-sir-spishyus-once": {
			p87Line("Spishyus once"),
		},
		"the-tests-sir-spishyus-talking-to-sir-spishyus-a-second-time": {
			p87Line("Spishyus twice"),
		},
		"the-tests-sir-spishyus-attempting-to-cross-the-precarious-bridge-with-too-much-weight": {
			{PlayerText: "Too heavy.", HasPlayer: true},
		},
		"the-tests-lady-table-entering-the-room": {
			p87Line("Table one"), p87Line("Table two"),
		},
		"the-tests-lady-table-after-waiting-10-seconds": {
			p87Line("Dimming."), p87Line("Which statue moved?"),
		},
		"the-tests-lady-table-talking-to-lady-table-after-the-statues-have-shuffled": {
			p87Line("Table talk"),
		},
		"the-tests-sir-kuam-ferentse-entering-the-room": {
			p87Line("Kuam intro"),
			{Type: "line", Speaker: "Sir Leye", HasSpeaker: true,
				Text: "Leye line", HasText: true},
		},
		"the-tests-sir-kuam-ferentse-talking-to-sir-leye": {
			p87Line("Leye mocks you."),
		},
		"the-tests-sir-tinley-entering-the-room":     {p87Line("Tinley intro")},
		"the-tests-sir-tinley-talking-to-sir-tinley": {p87Line("Wait...")},
		"the-tests-sir-ren-itchood-entering-the-room": {
			p87Line("Ren intro"),
			clue(rdRenFirstClues[0], "First clue BITE"),
			clue(rdRenSecondClues[0], "Second clue BITE"),
		},
		"the-tests-sir-ren-itchood-talking-to-sir-ren-itchood-after-getting-the-second-clue": {
			clue(rdRenFinalClues[0], "Final clue BITE"),
		},
		"the-tests-sir-ren-itchood-entering-the-combination-lock-door": {
			p87Condition("qNmbLN", p87Line("That is right.")),
			p87Condition("lA3dy2", p87Line("That is wrong.")),
		},
		"the-tests-miss-cheevers-entering-the-room": {p87Line("Cheevers intro")},
		"the-tests-miss-cheevers-talking-to-miss-cheevers-once": {
			p87Line("Cheevers once"),
		},
		"the-tests-miss-cheevers-talking-to-miss-cheevers-a-second-time": {
			p87Line("Cheevers twice"),
		},
		"the-tests-ms-hynn-terprett-entering-the-room": {
			p87Line("Hynn greeting"),
			riddle("I6CCMw", false), riddle("JkOLon", false),
			riddle("PesVic", true), riddle("HUY9QS", true),
			riddle("MrB8X8", true),
		},
	}
	return &definition.TranscriptRecord{Name: rdPage, Variants: variants}
}

func p87RecruitmentHarness(t *testing.T) (*harness, *recruitmentDrive) {
	t.Helper()
	h := newHarness(t)
	record := p87RecruitmentFixture()
	h.rt.transcripts = func(page string) *definition.TranscriptRecord {
		if page == rdPage {
			return record
		}
		return nil
	}
	h.hub.SetItemOnGroundManager(game.NewGroundItemManager(
		game.GroundItemManagerConfig{}))
	q := h.rt.recruitment
	if q == nil || q.quest == nil {
		t.Fatal("recruitment drive not registered")
	}
	return h, q
}

// p87EnterRoom puts the player straight into a room of
// a fresh run (order: the room first, then fillers).
func p87EnterRoom(q *recruitmentDrive, p *game.Player, room int) {
	order := []int{room}
	for _, other := range []int{1, 2, 3, 4, 5, 6, 7} {
		if other != room && len(order) < rdRoomsPerRun {
			order = append(order, other)
		}
	}
	q.runs[p] = &rdRun{order: order, done: map[int]bool{}, phase: "room"}
	q.sequence(p)
	if unit := q.units[room]; unit != nil && unit.enter != nil {
		unit.enter(p)
	}
	p87AdvanceDialogue(p)
}

func TestRecruitmentDriveQuestFlow(t *testing.T) {
	h, q := p87RecruitmentHarness(t)
	clock := &p87Clock{}
	p, session := newTestPlayer("recruitFlow")

	// Amik gate: both prereqs required.
	answer := q.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: rdAmikNPCID},
		StepID:             rdAmikRequirementsID,
	})
	if answer == nil || !*answer {
		t.Fatal("amik requirements should read unmet")
	}
	if got := p86Variant(q.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: rdAmikNPCID,
	})); !strings.HasSuffix(got, rdVariantAmikStart) {
		t.Fatalf("amik variant = %s", got)
	}
	if !p85JournalHas(q.journal(p, q.quest, 0, nil), "Sir Amik Varze") {
		t.Fatal("journal at stage 0")
	}
	p86Complete(t, h, p, rdBlackKnightsKey)
	p86Complete(t, h, p, rdDruidicRitualKey)
	answer = q.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: rdAmikNPCID},
		StepID:             rdAmikRequirementsID,
	})
	if answer == nil || *answer {
		t.Fatal("amik requirements should read met")
	}
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: rdAmikNPCID, Hook: rdStartHook,
	})
	p86Stage(t, q.quest, p, rdStageStarted, "start hook")
	if session.varbitStat[rdVarbit] != 1 {
		t.Fatalf("rd_main = %d, want 1", session.varbitStat[rdVarbit])
	}

	// Tiffy readiness: carried items block the trip.
	p81Give(p, coinsItemID, 5)
	ready := q.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: rdTiffyNPCID},
		StepID:             rdTiffyReadyID,
	})
	if ready == nil || *ready {
		t.Fatal("inventory should read not ready")
	}
	p81Delete(p, coinsItemID, 5)
	ready = q.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: rdTiffyNPCID},
		StepID:             rdTiffyReadyID,
	})
	if ready == nil || !*ready {
		t.Fatal("inventory should read ready")
	}

	// The trip: condition + first line start travel; the
	// later lines are skipped by the transcript.
	q.random = func() float64 { return 0 }
	p81Move(p, game.Location{X: 2997, Y: 3373, Z: 0})
	q.handleCondition(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: rdTiffyNPCID, StepID: rdTiffyReadyID,
	})
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: rdTiffyNPCID,
		Step: definition.DialogueStep{Type: "line", Text: "Jolly good show!"},
	}
	q.handleLine(line)
	if line.Before == nil || line.After == nil {
		t.Fatal("trip line hooks not set")
	}
	line.Before()
	p86Stage(t, q.quest, p, rdStageTesting, "testing")
	if session.varbitStat[rdSpokeToTiffyVar] != 1 {
		t.Fatal("spoke-to-tiffy varbit not set")
	}
	skip := &game.NpcDialogueLineEvent{
		Player: p, NPCID: rdTiffyNPCID,
		Step: definition.DialogueStep{Type: "line", Text: "Here we go!"},
	}
	q.handleLine(skip)
	if !skip.Skip {
		t.Fatal("trip line not skipped")
	}
	line.After()
	if q.run(p) == nil {
		t.Fatal("run not started")
	}
	clock.ticks(h, 14)
	p87AdvanceDialogue(p)
	if !q.inRoom(p, q.currentRoom(p).number) {
		t.Fatal("not in first room after travel")
	}
	if !rdInGrounds(p.Location()) {
		t.Fatalf("player at %v, want grounds", p.Location())
	}
	// Kuam is always one of the five.
	foundKuam := false
	for _, number := range q.run(p).order {
		if number == rdKuamRoom {
			foundKuam = true
		}
	}
	if !foundKuam || len(q.run(p).order) != rdRoomsPerRun {
		t.Fatalf("run order = %v", q.run(p).order)
	}
	q.abandon(p)

	// Login on the grounds puts the recruit by Tiffy.
	p81Move(p, game.Location{X: 2460, Y: 4960, Z: 0})
	p81Give(p, rdCheeversKey, 1)
	q.handleLogin(p)
	if p.Location() != rdFaladorReturn || p81Has(p, rdCheeversKey, 1) {
		t.Fatalf("login reset failed: at %v", p.Location())
	}

	// Completion action: respawn message, rewards, journal.
	q.quest.SetStage(p, rdStageReturn)
	prayerXP := p.Skills().Experience(game.SkillPrayer)
	action := &game.NpcDialogueActionEvent{
		Player: p, NPCID: rdTiffyNPCID, StepID: rdQuestCompleteID,
	}
	q.handleAction(action)
	if !action.Handled || !action.End {
		t.Fatal("complete action not handled")
	}
	p86Stage(t, q.quest, p, rdStageComplete, "complete")
	if !session.hasMessage("Your respawn point has moved.") {
		t.Fatal("respawn message missing")
	}
	if got := p.Skills().Experience(game.SkillPrayer) - prayerXP; got != rdRewardXP {
		t.Fatalf("prayer xp = %d, want %d", got, rdRewardXP)
	}
	if !p81Has(p, coinsItemID, rdRewardCoins) {
		t.Fatal("coin reward missing")
	}
	if session.varbitStat[rdVarbit] != 2 {
		t.Fatalf("rd_main complete = %d, want 2", session.varbitStat[rdVarbit])
	}
	if !p85JournalHas(q.journal(p, q.quest, rdStageComplete, nil), "QUEST COMPLETE") {
		t.Fatal("complete journal")
	}
}

func TestRecruitmentDriveEquipmentGate(t *testing.T) {
	h, _ := p87RecruitmentHarness(t)
	p, _ := newTestPlayer("recruitGate")
	for _, itemID := range []int{5574, 5575, 5576} {
		request := &CanEquipRequest{Player: p, ItemID: itemID, Allow: true}
		h.rt.checkEquipment(request)
		if request.Allow {
			t.Fatalf("initiate item %d allowed before quest", itemID)
		}
	}
	p86Complete(t, h, p, "recruitment_drive")
	request := &CanEquipRequest{Player: p, ItemID: 5574, Allow: true}
	h.rt.checkEquipment(request)
	if !request.Allow {
		t.Fatal("initiate sallet refused after quest")
	}
}

func TestRecruitmentSpishyusRoom(t *testing.T) {
	h, q := p87RecruitmentHarness(t)
	clock := &p87Clock{}
	p, session := newTestPlayer("spishyus")
	q.quest.SetStage(p, rdStageTesting)
	p87EnterRoom(q, p, rdSpishyusRoom)
	if session.varbitStat[rdSpishyusIntroVar] != 1 {
		t.Fatal("intro varbit not set")
	}
	p81Move(p, game.Location{X: rdSpishyusLeftX, Y: rdSpishyusBridgeY, Z: 0})
	pickUp := func(objectID int) {
		if !q.spishyusPickUp(p87Object(p, objectID, game.Location{}, "Pick-up")) {
			t.Fatalf("pick-up %d not claimed", objectID)
		}
	}
	putDown := func(itemID int) {
		event := &plugins.CanUnequipEvent{Player: p, Item: game.NewItem(itemID, 1)}
		q.spishyusPutDown(event)
		if event.Allow == nil || *event.Allow {
			t.Fatalf("unequip %d not prevented", itemID)
		}
	}
	// Ferry chicken, back, grain+fox... classic order:
	// chicken over, back empty, fox over, chicken back,
	// grain over, back empty, chicken over.
	cross := func() {
		if !q.spishyusCross(p87Object(p, 7286, game.Location{}, "Cross")) {
			t.Fatal("cross not claimed")
		}
		clock.ticks(h, rdSpishyusCheckAfter+2)
		p87AdvanceDialogue(p)
	}
	pickUp(7279) // chicken, left pile
	cross()
	p81Move(p, game.Location{X: rdSpishyusRightX, Y: rdSpishyusBridgeY, Z: 0})
	putDown(5609)
	cross()
	p81Move(p, game.Location{X: rdSpishyusLeftX, Y: rdSpishyusBridgeY, Z: 0})
	pickUp(7275) // fox
	cross()
	p81Move(p, game.Location{X: rdSpishyusRightX, Y: rdSpishyusBridgeY, Z: 0})
	putDown(5608)
	pickUp(7280) // chicken back
	cross()
	p81Move(p, game.Location{X: rdSpishyusLeftX, Y: rdSpishyusBridgeY, Z: 0})
	putDown(5609)
	pickUp(7282) // grain
	cross()
	p81Move(p, game.Location{X: rdSpishyusRightX, Y: rdSpishyusBridgeY, Z: 0})
	putDown(5607)
	cross()
	p81Move(p, game.Location{X: rdSpishyusLeftX, Y: rdSpishyusBridgeY, Z: 0})
	pickUp(7279)
	cross()
	p81Move(p, game.Location{X: rdSpishyusRightX, Y: rdSpishyusBridgeY, Z: 0})
	putDown(5609)
	if !q.isPassed(p, rdSpishyusRoom) {
		t.Fatal("spishyus room not passed")
	}
	if !session.hasMessage(rdSpishyusSolved) {
		t.Fatal("solved message missing")
	}
	// Exit door moves to the next room.
	door := rdRoomByNumber(rdSpishyusRoom).doorID
	if !q.handleDoor(p, door) {
		t.Fatal("exit door not claimed")
	}
	clock.ticks(h, 6)
	p87AdvanceDialogue(p)
	if q.run(p) == nil || q.run(p).index != 1 {
		t.Fatalf("run index after door = %+v", q.run(p))
	}

	// Leaving fox+chicken behind fails the room.
	p2, _ := newTestPlayer("spishyusFail")
	q.quest.SetStage(p2, rdStageTesting)
	p87EnterRoom(q, p2, rdSpishyusRoom)
	p81Move(p2, game.Location{X: rdSpishyusLeftX, Y: rdSpishyusBridgeY, Z: 0})
	if !q.spishyusPickUp(p87Object(p2, 7282, game.Location{}, "Pick-up")) {
		t.Fatal("grain pick-up not claimed")
	}
	if !q.spishyusCross(p87Object(p2, 7286, game.Location{}, "Cross")) {
		t.Fatal("cross not claimed")
	}
	clock.ticks(h, rdSpishyusCheckAfter+1)
	p87AdvanceDialogue(p2)
	clock.ticks(h, 2)
	p87AdvanceDialogue(p2)
	clock.ticks(h, 12)
	if q.run(p2) != nil {
		t.Fatal("failed run not ended")
	}
	if p2.Location() != rdFaladorReturn {
		t.Fatalf("failed player at %v", p2.Location())
	}
}

func TestRecruitmentTableRoom(t *testing.T) {
	h, q := p87RecruitmentHarness(t)
	clock := &p87Clock{}
	q.random = func() float64 { return 0 }
	p, session := newTestPlayer("tableRoom")
	q.quest.SetStage(p, rdStageTesting)
	p87EnterRoom(q, p, rdTableRoom)
	if session.varbitStat[rdTableLayoutVar] != 1 ||
		session.varbitStat[rdTableLayoutCopy] != 1 {
		t.Fatal("layout varbits not set")
	}
	// Harness definitions are nil, so pin the answer.
	q.table[p].answer = 7305
	clock.ticks(h, 40)
	p87AdvanceDialogue(p)
	clock.ticks(h, 6)
	p87AdvanceDialogue(p)
	clock.ticks(h, 4)
	if !q.table[p].revealed {
		t.Fatal("statues not revealed")
	}
	if session.varbitStat[rdTableLayoutVar] != 0 {
		t.Fatal("layout not cleared at reveal")
	}
	wrong := p87Object(p, rdTableFirstStatue, game.Location{}, "Touch")
	wrong.Definition = bkfObjectDef{id: 7299}
	if !q.tableTouch(wrong) {
		t.Fatal("touch not claimed")
	}
	if q.run(p) == nil || q.run(p).phase != "failing" {
		t.Fatal("wrong statue did not fail")
	}
	p87AdvanceDialogue(p)
	clock.ticks(h, 10)
	if q.run(p) != nil || p.Location() != rdFaladorReturn {
		t.Fatal("fail return failed")
	}

	p2, _ := newTestPlayer("tablePass")
	q.quest.SetStage(p2, rdStageTesting)
	p87EnterRoom(q, p2, rdTableRoom)
	q.table[p2].answer = 7305
	q.table[p2].revealed = true
	right := p87Object(p2, rdTableFirstStatue+3, game.Location{}, "Touch")
	right.Definition = bkfObjectDef{id: 7305}
	if !q.tableTouch(right) {
		t.Fatal("touch not claimed")
	}
	p87AdvanceDialogue(p2)
	if !q.isPassed(p2, rdTableRoom) {
		t.Fatal("table room not passed")
	}
}

func TestRecruitmentKuamRoom(t *testing.T) {
	h, q := p87RecruitmentHarness(t)
	clock := &p87Clock{}
	q.random = func() float64 { return 0 }
	p, session := newTestPlayer("kuamRoom")
	q.quest.SetStage(p, rdStageTesting)
	p87EnterRoom(q, p, rdKuamRoom)
	fight := q.kuam[p]
	if fight == nil || fight.leye == nil {
		t.Fatal("leye not spawned")
	}
	if len(fight.weapons) != len(rdKuamWeapons) {
		t.Fatalf("weapons laid = %d", len(fight.weapons))
	}
	// Bladed kill is prevented and fails the room.
	p.Equipment().Set(game.WeaponSlot, game.NewItem(1281, 1))
	before := &plugins.NpcBeforeDeathEvent{NPC: fight.leye}
	q.kuamBeforeDeath(before)
	if !before.PreventDeath {
		t.Fatal("bladed death not prevented")
	}
	if !session.hasMessage(rdKuamFailed) {
		t.Fatal("kuam fail message missing")
	}
	p87AdvanceDialogue(p)
	clock.ticks(h, 10)
	if q.run(p) != nil {
		t.Fatal("kuam fail run not ended")
	}

	// Warhammer kill passes.
	p2, _ := newTestPlayer("kuamPass")
	q.quest.SetStage(p2, rdStageTesting)
	p87EnterRoom(q, p2, rdKuamRoom)
	leye := q.kuam[p2].leye
	p2.Equipment().Set(game.WeaponSlot, game.NewItem(rdSteelWarhammer, 1))
	before = &plugins.NpcBeforeDeathEvent{NPC: leye}
	q.kuamBeforeDeath(before)
	if before.PreventDeath {
		t.Fatal("warhammer death prevented")
	}
	q.kuamDeath(&plugins.NpcDeathEvent{NPC: leye})
	p87AdvanceDialogue(p2)
	if !q.isPassed(p2, rdKuamRoom) {
		t.Fatal("kuam room not passed")
	}
}

func TestRecruitmentTinleyRoom(t *testing.T) {
	h, q := p87RecruitmentHarness(t)
	clock := &p87Clock{}
	p, session := newTestPlayer("tinleyRoom")
	q.quest.SetStage(p, rdStageTesting)
	p87EnterRoom(q, p, 4)
	if !q.tinleyTalk(&plugins.NpcInteractionEvent{Player: p, NpcID: rdTinleyNPC}) {
		t.Fatal("tinley talk not claimed")
	}
	p87AdvanceDialogue(p)
	clock.ticks(h, rdTinleyPassAt+2)
	p87AdvanceDialogue(p)
	if !q.isPassed(p, 4) {
		t.Fatal("tinley room not passed")
	}
	if session.varbitStat[rdTinleyCountVar] != rdTinleyPassAt {
		t.Fatalf("count varbit = %d", session.varbitStat[rdTinleyCountVar])
	}

	// Interrupting the count fails on the next tick.
	p2, _ := newTestPlayer("tinleyFail")
	q.quest.SetStage(p2, rdStageTesting)
	p87EnterRoom(q, p2, 4)
	q.tinleyTalk(&plugins.NpcInteractionEvent{Player: p2, NpcID: rdTinleyNPC})
	p87AdvanceDialogue(p2)
	clock.ticks(h, 3)
	if !q.tinleyInterrupted(p2) {
		t.Fatal("interrupt not registered")
	}
	clock.ticks(h, 2)
	p87AdvanceDialogue(p2)
	clock.ticks(h, 10)
	if q.run(p2) != nil {
		t.Fatal("tinley fail run not ended")
	}
}

func TestRecruitmentRenRoom(t *testing.T) {
	h, q := p87RecruitmentHarness(t)
	clock := &p87Clock{}
	q.random = func() float64 { return 0 } // BITE
	p, session := newTestPlayer("renRoom")
	q.quest.SetStage(p, rdStageTesting)
	p87EnterRoom(q, p, rdRenRoom)
	if session.varbitStat[rdRenAnswerVar] != rdRenVarbitByWord[0] {
		t.Fatal("answer varbit not set")
	}
	// Clue menu from entering.
	p87PromptChoose(t, h, p, "Can I have the clue for the door?")
	p87AdvanceDialogue(p)
	// Locked door opens the lock interface.
	door := rdRoomByNumber(rdRenRoom).doorID
	if !q.handleDoor(p, door) {
		t.Fatal("locked door not claimed")
	}
	if len(session.interfaces) == 0 ||
		session.interfaces[len(session.interfaces)-1] != rdRenLock {
		t.Fatalf("lock interface not sent: %v", session.interfaces)
	}
	// Dial B-I-T-E: right turns 1/8/19/4.
	turn := func(child, times int) {
		for i := 0; i < times; i++ {
			q.renTurn(&plugins.InterfaceActionClickEvent{
				Player: p, ButtonID: (rdRenLock << 16) | child,
			})
		}
	}
	turn(rdRenRight[0], 1)
	turn(rdRenRight[1], 8)
	turn(rdRenRight[2], 19)
	turn(rdRenRight[3], 4)
	q.renEnterCode(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (rdRenLock << 16) | rdRenEnter,
	})
	p87AdvanceDialogue(p)
	if !q.isPassed(p, rdRenRoom) {
		t.Fatal("ren room not passed")
	}

	// Wrong code fails.
	p2, session2 := newTestPlayer("renFail")
	q.quest.SetStage(p2, rdStageTesting)
	p87EnterRoom(q, p2, rdRenRoom)
	p87PromptChoose(t, h, p2, "Can I have a different clue?")
	p87AdvanceDialogue(p2)
	if session2.varbitStat[rdRenCluesVar] != 1 {
		t.Fatal("clues varbit not advanced")
	}
	q.handleDoor(p2, door)
	q.renEnterCode(&plugins.InterfaceActionClickEvent{
		Player: p2, ButtonID: (rdRenLock << 16) | rdRenEnter,
	})
	if !session2.hasMessage("You have failed to solve the riddle.") {
		t.Fatal("wrong-code message missing")
	}
	clock.ticks(h, 8)
	clock.ticks(h, 6)
	if q.run(p2) != nil {
		t.Fatal("ren fail run not ended")
	}
}

func TestRecruitmentCheeversRoom(t *testing.T) {
	h, q := p87RecruitmentHarness(t)
	clock := &p87Clock{}
	p, session := newTestPlayer("cheeversRoom")
	q.quest.SetStage(p, rdStageTesting)
	p87EnterRoom(q, p, rdCheeversRoom)
	state := q.cheevers[p]
	if state == nil || state.spade == nil {
		t.Fatal("spade not laid")
	}
	search := func(objectID int) {
		if !q.cheeversSearch(p87Object(p, objectID, game.Location{}, "Search")) {
			t.Fatalf("search %d not claimed", objectID)
		}
		clock.ticks(h, 3)
	}
	search(7328) // notes
	search(7327) // magnet
	search(7347) // tin
	search(7349) // wire
	for _, itemID := range []int{rdAlchemicalNote, rdMagnet, rdTin, rdWire} {
		if !p81Has(p, itemID, 1) {
			t.Fatalf("find %d missing", itemID)
		}
	}
	// Notes open the book.
	if !q.cheeversReadNotes(&plugins.PluginItemActionEvent{
		Player: p, ItemID: rdAlchemicalNote, Option: "Read",
	}) {
		t.Fatal("notes read not claimed")
	}
	// Shelves: cupric, water, gypsum, powders.
	shelf := func(objectID int, take string) {
		if !q.cheeversShelf(p87Object(p, objectID, game.Location{}, "Search")) {
			t.Fatalf("shelf %d not claimed", objectID)
		}
		p87AdvanceDialogue(p)
		p87PromptChoose(t, h, p, take)
	}
	shelf(7334, "YES")
	shelf(7340, "YES")
	shelf(7335, "YES")
	shelf(7338, "YES")
	shelf(7339, "YES")
	for _, itemID := range []int{
		rdCupricSulphate, rdWaterVial, rdGypsum, rdTinPowder, rdCopperPowder,
	} {
		if !p81Has(p, itemID, 1) {
			t.Fatalf("vial %d missing", itemID)
		}
	}
	// Spade: take, burn handle, wedge, react, pull.
	q.cheeversSpadeTaken(&plugins.GroundItemPickupEvent{
		Player: p, GroundItem: state.spade,
	})
	p81Give(p, rdSpade, 1)
	slot := p.Inventory().GetSlotForItemID(rdSpade)
	q.cheeversItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: rdBurnerLoc, ItemID: rdSpade, ItemSlot: slot,
	})
	clock.ticks(h, 2)
	if !p81Has(p, rdSpadeNoHandle, 1) || !p81Has(p, rdAshes, 1) {
		t.Fatal("spade handle not burnt")
	}
	slot = p.Inventory().GetSlotForItemID(rdSpadeNoHandle)
	q.cheeversItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: rdStoneDoorLoc, ItemID: rdSpadeNoHandle, ItemSlot: slot,
	})
	if session.varbitStat[rdStoneDoorVar] != 1 {
		t.Fatal("spade head not wedged")
	}
	slot = p.Inventory().GetSlotForItemID(rdCupricSulphate)
	q.cheeversItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: rdStoneDoorLoc, ItemID: rdCupricSulphate, ItemSlot: slot,
	})
	slot = p.Inventory().GetSlotForItemID(rdWaterVial)
	q.cheeversItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: rdStoneDoorLoc, ItemID: rdWaterVial, ItemSlot: slot,
	})
	if session.varbitStat[rdStoneDoorVar] != 2 {
		t.Fatal("stone door not lifted")
	}
	if !q.cheeversPullSpade(p87Object(p, rdStoneDoorLoc, game.Location{}, "Pull-spade")) {
		t.Fatal("pull-spade not claimed")
	}
	clock.ticks(h, 2)
	if session.varbitStat[rdStoneDoorVar] != 3 {
		t.Fatal("stone door not open")
	}
	// Tin paste, impression, mould, heat, prise.
	p81Give(p, rdWaterVial, 1)
	itemOnItem := func(used, on int) {
		q.cheeversItemOnItem(&plugins.PluginItemOnItemEvent{
			Player: p, UsedItemID: used, UsedWithItemID: on,
			UsedItemSlot:     p.Inventory().GetSlotForItemID(used),
			UsedWithItemSlot: p.Inventory().GetSlotForItemID(on),
		})
	}
	itemOnItem(rdWaterVial, rdTin)
	itemOnItem(rdGypsum, rdTin)
	if !p81Has(p, rdTinFull, 1) {
		t.Fatal("tin not filled")
	}
	slot = p.Inventory().GetSlotForItemID(rdTinFull)
	q.cheeversItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: rdChainedKeyLoc, ItemID: rdTinFull, ItemSlot: slot,
	})
	if !p81Has(p, rdKeyMould, 1) {
		t.Fatal("key mould not made")
	}
	itemOnItem(rdCopperPowder, rdKeyMould)
	itemOnItem(rdTinPowder, rdMouldCopper)
	if !p81Has(p, rdMouldUnheated, 1) {
		t.Fatal("mould not filled")
	}
	slot = p.Inventory().GetSlotForItemID(rdMouldUnheated)
	q.cheeversItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: rdBurnerLoc, ItemID: rdMouldUnheated, ItemSlot: slot,
	})
	if !p81Has(p, rdMouldComplete, 1) {
		t.Fatal("mould not heated")
	}
	itemOnItem(rdWire, rdMouldComplete)
	if !p81Has(p, rdCheeversKey, 1) || !q.isPassed(p, rdCheeversRoom) {
		t.Fatal("duplicate key not prised / room not passed")
	}
	// Door needs the key and says so.
	door := rdRoomByNumber(rdCheeversRoom).doorID
	if !q.handleDoor(p, door) {
		t.Fatal("cheevers door not claimed")
	}
	if !session.hasMessage("You use the duplicate key you made to unlock the door.") {
		t.Fatal("unlock message missing")
	}
	clock.ticks(h, 6)
	p87AdvanceDialogue(p)
}

func TestRecruitmentHynnRoom(t *testing.T) {
	h, q := p87RecruitmentHarness(t)
	clock := &p87Clock{}
	// Amount riddle (index 1: answer 10).
	q.random = func() float64 { return 0.25 }
	p, session := newTestPlayer("hynnRoom")
	q.quest.SetStage(p, rdStageTesting)
	p87EnterRoom(q, p, rdHynnRoom)
	if session.varbitStat[rdHynnRiddleVar] != 1 {
		t.Fatalf("riddle varbit = %d", session.varbitStat[rdHynnRiddleVar])
	}
	action := p.GetEnteredAmountAction()
	if action == nil {
		t.Fatal("amount prompt not set")
	}
	action.Execute(10)
	p87AdvanceDialogue(p)
	if !q.isPassed(p, rdHynnRoom) {
		t.Fatal("hynn amount room not passed")
	}

	// Choice riddle (index 3: the wolves), wrong answer fails.
	q.random = func() float64 { return 0.65 }
	p2, _ := newTestPlayer("hynnFail")
	q.quest.SetStage(p2, rdStageTesting)
	p87EnterRoom(q, p2, rdHynnRoom)
	p87PromptChoose(t, h, p2, "The sheep.")
	p87AdvanceDialogue(p2)
	clock.ticks(h, 10)
	if q.run(p2) != nil {
		t.Fatal("hynn fail run not ended")
	}
}

func TestRecruitmentCourseQuitAndFinish(t *testing.T) {
	h, q := p87RecruitmentHarness(t)
	clock := &p87Clock{}
	p, _ := newTestPlayer("courseQuit")
	q.quest.SetStage(p, rdStageTesting)
	p87EnterRoom(q, p, rdSpishyusRoom)
	portal := rdRoomByNumber(rdSpishyusRoom).portal
	if !q.handlePortal(p, portal) {
		t.Fatal("portal not claimed")
	}
	p87PromptChoose(t, h, p, "YES")
	clock.ticks(h, 8)
	if q.run(p) != nil || p.Location() != rdFaladorReturn {
		t.Fatal("quit did not return to Tiffy")
	}

	// Five passes finish at stage return.
	p2, _ := newTestPlayer("courseFinish")
	q.quest.SetStage(p2, rdStageTesting)
	p87EnterRoom(q, p2, rdSpishyusRoom)
	for _, room := range q.run(p2).order {
		q.passRoom(p2, room)
	}
	q.finish(p2)
	p86Stage(t, q.quest, p2, rdStageReturn, "finish stage")
	clock.ticks(h, 8)
	if q.run(p2) != nil || p2.Location() != rdFaladorReturn {
		t.Fatal("finish did not return to Tiffy")
	}
	if !p85JournalHas(q.journal(p2, q.quest, rdStageReturn, nil), "Sir Tiffy Cashien") {
		t.Fatal("return journal")
	}
}

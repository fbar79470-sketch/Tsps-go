package quests

// Phase 85 batch 1 tests: Jungle Potion, Monk's Friend,
// Elemental Workshop I, Gertrude's Cat, Fishing Contest —
// start gates, stage progression, completion and rewards,
// journals, and each quest's bespoke leg.

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func p85Give(p *game.Player, itemID, amount int) {
	p.Inventory().Add(game.NewItem(itemID, amount), true)
}

func p85JournalHas(lines []string, want string) bool {
	for _, line := range lines {
		if strings.Contains(line, want) {
			return true
		}
	}
	return false
}

// ---- Jungle Potion ----

func TestJunglePotionFlow(t *testing.T) {
	h := newHarness(t)
	j := &junglePotion{rt: h.rt, quest: h.rt.questByKey("jungle_potion")}
	p, session := newTestPlayer("jungleflow")

	// Start gate: Druidic Ritual incomplete refuses.
	hook := &game.NpcDialogueHookEvent{Player: p, NPCID: trufitusNPCID, Hook: junglePotionStartHook}
	j.handleStartHook(hook)
	if j.quest.GetStage(p) != 0 || !hook.End {
		t.Fatalf("start without druidic = stage %d end %v", j.quest.GetStage(p), hook.End)
	}
	if !session.hasMessage("You must complete Druidic Ritual to start this quest.") {
		t.Fatalf("refusal message missing: %v", session.messages)
	}
	h.rt.questByKey("druidic_ritual").SetStage(p, druidicStageComplete)
	hook.End = false
	j.handleStartHook(hook)
	if got := j.quest.GetStage(p); got != 1 {
		t.Fatalf("stage = %d, want 1", got)
	}

	// Searching the vine before its stage finds nothing;
	// at stage it hands over the grimy herb and advances.
	ardrigalSearch := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: jungleHerbs[1].locID, Option: "Search", HasOption: true,
	}
	j.handleObjectInteraction(ardrigalSearch)
	if p.Inventory().GetAmount(jungleHerbs[1].grimy) != 0 {
		t.Fatal("ardrigal found before its stage")
	}
	for _, herb := range jungleHerbs {
		search := &plugins.ObjectInteractionEvent{
			Player: p, ObjectID: herb.locID, Option: "Search", HasOption: true,
		}
		j.handleObjectInteraction(search)
		if !search.Handled || p.Inventory().GetAmount(herb.grimy) != 1 {
			t.Fatalf("%s search: handled %v grimy %d", herb.name, search.Handled,
				p.Inventory().GetAmount(herb.grimy))
		}
		if got := j.quest.GetStage(p); got != herb.foundStage {
			t.Fatalf("%s stage = %d, want %d", herb.name, got, herb.foundStage)
		}
		// Clean it (level 3 Herblore) and hand it in.
		p.Skills().SetCurrentLevel(game.SkillHerblore, 3, true)
		slot := p.Inventory().GetSlotForItemID(herb.grimy)
		clean := &plugins.PluginItemActionEvent{
			Player: p, ItemID: herb.grimy, Slot: slot, Option: "Clean",
		}
		j.handleItemAction(clean)
		if !clean.Handled || p.Inventory().GetAmount(herb.clean) != 1 {
			t.Fatalf("%s clean: handled %v clean %d", herb.name, clean.Handled,
				p.Inventory().GetAmount(herb.clean))
		}
		cond := j.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: trufitusNPCID},
			Text:               "If the player has " + herb.name + ":",
		})
		if cond == nil || !*cond {
			t.Fatalf("%s has-condition = %v", herb.name, cond)
		}
		j.handleCondition(&game.NpcDialogueConditionEvent{
			Player: p, NPCID: trufitusNPCID, StepID: herb.handInStepID,
		})
		if got := j.quest.GetStage(p); got != herb.nextStage {
			t.Fatalf("%s hand-in stage = %d, want %d", herb.name, got, herb.nextStage)
		}
		if p.Inventory().GetAmount(herb.clean) != 0 {
			t.Fatalf("%s clean herb not consumed", herb.name)
		}
	}

	// Stage 11 completion action finishes; 1 QP, 775 XP.
	j.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: trufitusNPCID, StepID: junglePotionCompleteStep,
	})
	if !j.quest.IsComplete(p) {
		t.Fatal("jungle potion not complete")
	}
	if got := session.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if got := p.Skills().Experience(game.SkillHerblore); got < 775 {
		t.Fatalf("herblore XP = %d, want >= 775", got)
	}
	journal := junglePotionJournal(p, j.quest, j.quest.GetStage(p), nil)
	if !p85JournalHas(journal, "QUEST COMPLETE!") {
		t.Fatalf("complete journal = %v", journal)
	}
}

func TestJunglePotionVariantsAndPothole(t *testing.T) {
	h := newHarness(t)
	j := &junglePotion{rt: h.rt, quest: h.rt.questByKey("jungle_potion")}
	p, _ := newTestPlayer("junglevariant")
	ctx := &plugins.NpcDialogueContext{Player: p, NpcID: trufitusNPCID}
	if got := j.selectVariant(ctx); got == nil || got.Variant != "starting-off" {
		t.Fatalf("stage 0 variant = %+v", got)
	}
	j.quest.SetStage(p, 5)
	if got := j.selectVariant(ctx); got == nil || got.Variant != "sito-foil-talking-to-trufitus" {
		t.Fatalf("stage 5 variant = %+v", got)
	}
	j.quest.SetStage(p, 11)
	// The stage-11 replay condition answers the hand-in
	// branch true without the herb.
	cond := j.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: trufitusNPCID},
		Text:               "If the player has Rogue's purse:",
	})
	if cond == nil || !*cond {
		t.Fatalf("stage 11 rogue's purse condition = %v", cond)
	}
	// Pothole entry message and hand-holds exit.
	j.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: trufitusNPCID, StepID: junglePotionEnterCaveMsg,
	})
	if p.Location() != junglePotholeInterior {
		t.Fatalf("pothole interior = %v", p.Location())
	}
	exit := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: junglePotholeExitLoc, Option: "Climb-up", HasOption: true,
	}
	j.handleObjectInteraction(exit)
	if !exit.Handled || p.Location() != junglePotholeExterior {
		t.Fatalf("pothole exit handled %v at %v", exit.Handled, p.Location())
	}
	// Cleaning below level 3 refuses.
	p.Skills().SetCurrentLevel(game.SkillHerblore, 1, true)
	p85Give(p, jungleHerbs[0].grimy, 1)
	slot := p.Inventory().GetSlotForItemID(jungleHerbs[0].grimy)
	j.handleItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: jungleHerbs[0].grimy, Slot: slot, Option: "Clean",
	})
	if p.Inventory().GetAmount(jungleHerbs[0].clean) != 0 {
		t.Fatal("cleaned below level 3")
	}
}

// ---- Monk's Friend ----

func TestMonksFriendFlow(t *testing.T) {
	h := newHarness(t)
	m := &monksFriend{rt: h.rt, quest: h.rt.questByKey("monks_friend")}
	p, session := newTestPlayer("monksflow")

	m.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: brotherOmadNPCID, Hook: monksStartHook,
	})
	if got := m.quest.GetStage(p); got != monksStageStarted {
		t.Fatalf("stage = %d, want 10", got)
	}
	// Blanket hand-over.
	p85Give(p, childsBlanketItemID, 1)
	m.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: brotherOmadNPCID, StepID: monksBlanketMessageID,
	})
	if got := m.quest.GetStage(p); got != monksStageReturnedBlanket {
		t.Fatalf("stage = %d, want 20", got)
	}
	if p.Inventory().GetAmount(childsBlanketItemID) != 0 {
		t.Fatal("blanket not consumed")
	}
	// Choice advances to looking for Cedric; talking to
	// Cedric advances to finding water.
	m.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: brotherOmadNPCID, Option: "Where should I look?",
	})
	if got := m.quest.GetStage(p); got != monksStageLookingForCedric {
		t.Fatalf("stage = %d, want 30", got)
	}
	choice := m.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: brotherCedricNPCID})
	if choice == nil || !strings.HasSuffix(choice.Variant, "talking-to-brother-cedric") {
		t.Fatalf("cedric variant = %+v", choice)
	}
	if got := m.quest.GetStage(p); got != monksStageFindingWater {
		t.Fatalf("stage = %d, want 40", got)
	}
	// Water hand-over, cart choice, wood hand-over (logs
	// win over plank; plank condition false while logs held).
	p85Give(p, jugOfWaterItemID, 1)
	m.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: brotherCedricNPCID, StepID: monksWaterMessageID,
	})
	if got := m.quest.GetStage(p); got != monksStageGivenWater {
		t.Fatalf("stage = %d, want 50", got)
	}
	m.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: brotherCedricNPCID, Option: "Yes, I'd be happy to help.",
	})
	if got := m.quest.GetStage(p); got != monksStageFixingCart {
		t.Fatalf("stage = %d, want 60", got)
	}
	p85Give(p, logsItemID, 1)
	p85Give(p, plankItemID, 1)
	plankCond := m.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: brotherCedricNPCID},
		Text:               "If the player has a plank:",
	})
	if plankCond == nil || *plankCond {
		t.Fatalf("plank condition with logs held = %v, want false", plankCond)
	}
	m.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: brotherCedricNPCID, StepID: monksLogsMessageID,
	})
	if got := m.quest.GetStage(p); got != monksStageFixedCart {
		t.Fatalf("stage = %d, want 70", got)
	}
	// A second wood hand-over takes nothing.
	m.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: brotherCedricNPCID, StepID: monksPlankMessageID,
	})
	if p.Inventory().GetAmount(plankItemID) != 1 {
		t.Fatal("plank taken after cart fixed")
	}
	// Rune box pays 8 law runes once; completion settles
	// without double-paying, 1 QP + 2,000 Woodcutting XP.
	box := &game.NpcDialogueActionEvent{
		Player: p, NPCID: brotherOmadNPCID, StepID: monksRuneBoxMessageID,
	}
	m.handleAction(box)
	if box.Box == nil || len(box.Box.Items) != 1 || box.Box.Items[0] != lawRuneItemID {
		t.Fatalf("rune box = %+v", box.Box)
	}
	if got := p.Inventory().GetAmount(lawRuneItemID); got != 8 {
		t.Fatalf("law runes = %d, want 8", got)
	}
	m.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: brotherOmadNPCID, StepID: monksCompleteActionID,
	})
	if !m.quest.IsComplete(p) {
		t.Fatal("monk's friend not complete")
	}
	if got := p.Inventory().GetAmount(lawRuneItemID); got != 8 {
		t.Fatalf("law runes after complete = %d, want 8 (no double pay)", got)
	}
	if got := session.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if got := p.Skills().Experience(game.SkillWoodcutting); got < 2000 {
		t.Fatalf("woodcutting XP = %d, want >= 2000", got)
	}
	if !m.partyActive(p) {
		t.Fatal("party window not active after completion")
	}
	journal := monksFriendJournal(p, m.quest, m.quest.GetStage(p), nil)
	if !p85JournalHas(journal, "QUEST COMPLETE!") {
		t.Fatalf("complete journal = %v", journal)
	}
}

func TestMonksFriendLadderAndFullBagRunes(t *testing.T) {
	h := newHarness(t)
	m := &monksFriend{rt: h.rt, quest: h.rt.questByKey("monks_friend")}
	p, session := newTestPlayer("monksladder")

	// Stone-circle entry spawns the ladder + message; the
	// ladder click is scoped to its tile.
	m.area = game.NewArea("test", []game.Boundary{monksStoneCircle})
	m.stoneCircleEnter(p)
	if m.hiddenLadder == nil {
		t.Fatal("hidden ladder not spawned")
	}
	if !session.hasMessage("A ladder mysteriously appears.") {
		t.Fatalf("ladder message missing: %v", session.messages)
	}
	down := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: monksHiddenLadderLoc, Location: monksHiddenLadderTile,
	}
	m.handleLadderInteraction(down)
	if !down.Handled || p.Location() != monksCaveDestination {
		t.Fatalf("ladder down handled %v at %v", down.Handled, p.Location())
	}
	up := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: monksCaveLadderLoc, Location: monksCaveLadderTile,
	}
	m.handleLadderInteraction(up)
	if !up.Handled || p.Location() != monksCaveReturn {
		t.Fatalf("ladder up handled %v at %v", up.Handled, p.Location())
	}
	// The same ladder id elsewhere is not claimed.
	elsewhere := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: monksHiddenLadderLoc, Location: game.Location{X: 3000, Y: 3000},
	}
	m.handleLadderInteraction(elsewhere)
	if elsewhere.Handled {
		t.Fatal("foreign ladder claimed")
	}

	// Full bag: the box defers, completion settles (drop
	// overflow stands in for forceAdd; the paid flag lands).
	m.quest.SetStage(p, monksStageFixedCart)
	for p.Inventory().GetFreeSlots() > 0 {
		p85Give(p, plankItemID, 1)
	}
	m.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: brotherOmadNPCID, StepID: monksRuneBoxMessageID,
	})
	if !m.runeRewardPending(p) || m.runeRewardPaid(p) {
		t.Fatal("full-bag rune reward not pending")
	}
	m.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: brotherOmadNPCID, StepID: monksCompleteActionID,
	})
	if !m.quest.IsComplete(p) || !m.runeRewardPaid(p) || m.runeRewardPending(p) {
		t.Fatal("deferred rune reward not settled at completion")
	}
}

// ---- Elemental Workshop I ----

func TestElementalWorkshopFlow(t *testing.T) {
	h := newHarness(t)
	e := &elementalWorkshopI{
		rt: h.rt, quest: h.rt.questByKey("elemental_workshop_i"),
		elementalByPlayer: make(map[*game.Player]*game.NPC),
		ownerByElemental:  make(map[*game.NPC]*game.Player),
	}
	p, session := newTestPlayer("ewflow")
	for _, skill := range []int{game.SkillMining, game.SkillSmithing, game.SkillCrafting} {
		p.Skills().SetCurrentLevel(skill, 20, true)
	}

	// Bookcase gives the battered book; reading starts.
	search := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ewBookcaseLoc, Option: "Search", HasOption: true,
	}
	e.handleObjectInteraction(search)
	if p.Inventory().GetAmount(ewBatteredBookItem) != 1 {
		t.Fatal("battered book not given")
	}
	// Cutting before reading refuses.
	p85Give(p, ewKnifeItem, 1)
	e.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: ewKnifeItem, UsedWithItemID: ewBatteredBookItem,
	})
	if p.Inventory().GetAmount(ewBatteredKeyItem) != 0 {
		t.Fatal("key cut before reading")
	}
	e.handleItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: ewBatteredBookItem, Option: "Read",
	})
	if !e.hasBit(p, ewBitReadBook) || !e.quest.IsStarted(p) {
		t.Fatalf("read book stage = %b", e.raw(p))
	}
	if got := session.GetVarbit(ewStatusVarbit); got != 1 {
		t.Fatalf("status varbit = %d, want 1", got)
	}
	// Cut the book for the key.
	e.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: ewKnifeItem, UsedWithItemID: ewBatteredBookItem,
	})
	if !e.hasBit(p, ewBitSlashedBook) || p.Inventory().GetAmount(ewBatteredKeyItem) != 1 {
		t.Fatal("slashed book/key missing")
	}
	// Odd wall opens with the held key; stairs set entered.
	e.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ewOddWallLoc, Option: "Open", HasOption: true,
	})
	if !e.hasBit(p, ewBitEnteredWall) || p.Location() != (game.Location{X: 2710, Y: 3496}) {
		t.Fatalf("odd wall: bits %b at %v", e.raw(p), p.Location())
	}
	e.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ewSurfaceStairsLoc, Option: "Climb-down", HasOption: true,
	})
	if !e.hasBit(p, ewBitEnteredShop) {
		t.Fatal("entered-workshop bit not set")
	}
	// Machine varp mirrors bits; needle bit 15 is not wall
	// progress (entered-wall already maps there).
	if got := session.GetVarp(ewMachineVarp); got&(1<<15) == 0 {
		t.Fatalf("machine varp %b missing entered-wall bit", got)
	}

	// Water: both controls then the lever.
	e.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ewWaterControlEast, Option: "Turn", HasOption: true,
		Location: game.Location{X: 2726, Y: 9908},
	})
	e.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ewWaterControlWest, Option: "Turn", HasOption: true,
		Location: game.Location{X: 2713, Y: 9908},
	})
	e.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ewWaterLeverLoc, Option: "Pull", HasOption: true,
	})
	if !e.hasBit(p, ewBitWaterFlowing) {
		t.Fatal("water not flowing")
	}
	// Bellows: crates then fix, then air lever.
	for _, crate := range []int{ewNeedleCrateLoc, ewLeatherCrateLoc, ewBowlCrateLoc} {
		e.handleObjectInteraction(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: crate, Option: "Search", HasOption: true,
		})
	}
	p85Give(p, ewThreadItem, 1)
	e.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ewBellowsLoc, Option: "Fix", HasOption: true,
	})
	if !e.hasBit(p, ewBitBellowsFixed) {
		t.Fatal("bellows not fixed")
	}
	e.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ewAirLeverLoc, Option: "Pull", HasOption: true,
	})
	if !e.hasBit(p, ewBitAirBlowing) {
		t.Fatal("air not blowing")
	}
	// Lava bowl lights the furnace; smelt ore + 4 coal.
	e.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: ewLavaTroughLocs[0], ItemID: ewStoneBowlItem,
	})
	e.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: ewFurnaceLoc, ItemID: ewStoneBowlLavaItem,
	})
	if !e.hasBit(p, ewBitFurnaceLit) {
		t.Fatal("furnace not lit")
	}
	p85Give(p, ewElementalOreItem, 1)
	p85Give(p, ewCoalItem, 4)
	e.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: ewFurnaceLoc, ItemID: ewElementalOreItem,
	})
	if p.Inventory().GetAmount(ewElementalMetal) != 1 {
		t.Fatal("elemental metal not smelted")
	}
	// Workbench completes: shield + 5k/5k XP + 1 QP, and
	// the bitfield survives with the complete bit set.
	p85Give(p, ewHammerItem, 1)
	before := e.raw(p)
	e.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: ewWorkbenchLoc, ItemID: ewElementalMetal,
	})
	if !e.quest.IsComplete(p) || e.raw(p) != before|ewBitComplete {
		t.Fatalf("complete bits = %b, want %b", e.raw(p), before|ewBitComplete)
	}
	if p.Inventory().GetAmount(ewElementalShield) != 1 {
		t.Fatal("elemental shield not awarded")
	}
	if got := session.GetVarbit(ewStatusVarbit); got != 2 {
		t.Fatalf("status varbit = %d, want 2", got)
	}
	if got := session.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if p.Skills().Experience(game.SkillCrafting) < 5000 ||
		p.Skills().Experience(game.SkillSmithing) < 5000 {
		t.Fatal("crafting/smithing XP missing")
	}
	// Post-quest shield making still works.
	p85Give(p, ewElementalMetal, 1)
	e.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: ewWorkbenchLoc, ItemID: ewElementalMetal,
	})
	if p.Inventory().GetAmount(ewElementalShield) != 2 {
		t.Fatal("post-quest shield not made")
	}
	journal := elementalWorkshopJournal(p, e.quest, e.raw(p), nil)
	if !p85JournalHas(journal, "QUEST COMPLETE!") {
		t.Fatalf("complete journal = %v", journal)
	}
}

func TestElementalWorkshopKeyAndRock(t *testing.T) {
	h := newHarness(t)
	e := &elementalWorkshopI{
		rt: h.rt, quest: h.rt.questByKey("elemental_workshop_i"),
		elementalByPlayer: make(map[*game.Player]*game.NPC),
		ownerByElemental:  make(map[*game.NPC]*game.Player),
	}
	p, session := newTestPlayer("ewkey")
	// No key: the wall refuses.
	e.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ewOddWallLoc, Option: "Open", HasOption: true,
	})
	if e.hasBit(p, ewBitEnteredWall) ||
		!session.hasMessage("You see a keyhole, but have no key that fits.") {
		t.Fatalf("keyless wall: bits %b messages %v", e.raw(p), session.messages)
	}
	// A banked key answers (held-or-banked; stored-key gap).
	if p.BankCount() > 0 && p.Bank(0) != nil {
		p.Bank(0).Add(game.NewItem(ewBatteredKeyItem, 1), true)
		if !ewHasKey(p) {
			t.Fatal("banked key not answered")
		}
	}
	// Rock mining gates: level, then pickaxe.
	rock := &plugins.NpcInteractionEvent{
		Player: p, NpcID: ewElementalRockNPC,
		Location: game.Location{X: 2716, Y: 9888},
	}
	if !e.handleRockMine(rock) ||
		!session.hasMessage("You need level 20 Mining to mine elemental ore.") {
		t.Fatalf("rock level gate: %v", session.messages)
	}
	p.Skills().SetCurrentLevel(game.SkillMining, 20, true)
	if !e.handleRockMine(rock) ||
		!session.hasMessage("You need a pickaxe to mine this rock.") {
		t.Fatalf("rock pickaxe gate: %v", session.messages)
	}
	// Journal before starting names the requirements.
	journal := elementalWorkshopJournal(p, e.quest, 0, nil)
	if !p85JournalHas(journal, "20 Mining, Smithing and Crafting") {
		t.Fatalf("start journal = %v", journal)
	}
}

// ---- Gertrude's Cat ----

func TestGertrudesCatFlow(t *testing.T) {
	h := newHarness(t)
	g := &gertrudesCat{
		rt: h.rt, quest: h.rt.questByKey("gertrudes_cat"),
		returnedKittens: make(map[*game.Player]*game.NPC),
		returningFluffs: make(map[*game.Player]*game.NPC),
		chosenKittens:   make(map[*game.Player]int),
		scrollKittens:   make(map[*game.Player]int),
		initialMenus:    make(map[*game.Player]any),
		mewCountdowns:   make(map[*game.NPC]int),
	}
	p, session := newTestPlayer("gertrudeflow")

	g.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: gertrudeNPCID, Hook: gertrudeStartHook,
	})
	if got := g.quest.GetStage(p); got != gertrudeStageStarted {
		t.Fatalf("stage = %d, want 1", got)
	}
	// Coins hand-in needs 100.
	g.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: shilopNPCID, StepID: gertrudeCoinsActionID,
	})
	if got := g.quest.GetStage(p); got != gertrudeStageStarted {
		t.Fatalf("stage after broke hand-in = %d", got)
	}
	p85Give(p, coinsItemID, 150)
	cond := g.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: shilopNPCID},
		Text:               "If the player has at least 100 coins:",
	})
	if cond == nil || !*cond {
		t.Fatalf("coins condition = %v", cond)
	}
	g.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: shilopNPCID, StepID: gertrudeCoinsActionID,
	})
	if got := g.quest.GetStage(p); got != gertrudeStagePaidBoy {
		t.Fatalf("stage = %d, want 2", got)
	}
	if p.Inventory().GetAmount(coinsItemID) != 50 {
		t.Fatal("100 coins not consumed")
	}
	// Milk, then seasoned sardine (recipe first).
	p85Give(p, bucketOfMilkItemID, 1)
	g.handleItemOnCat(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: fluffsNPCID, ItemID: bucketOfMilkItemID,
	})
	if got := g.quest.GetStage(p); got != gertrudeStageGaveMilk {
		t.Fatalf("stage = %d, want 3", got)
	}
	if p.Inventory().GetAmount(bucketItemID) != 1 {
		t.Fatal("empty bucket not returned")
	}
	p85Give(p, rawSardineItemID, 1)
	p85Give(p, doogleLeavesItemID, 1)
	g.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: doogleLeavesItemID, UsedWithItemID: rawSardineItemID,
	})
	if p.Inventory().GetAmount(seasonedSardineItemID) != 1 {
		t.Fatal("seasoned sardine not made")
	}
	g.handleItemOnCat(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: fluffsNPCID, ItemID: seasonedSardineItemID,
	})
	if got := g.quest.GetStage(p); got != gertrudeStageGaveSardine {
		t.Fatalf("stage = %d, want 4", got)
	}
	// Only the fixed crate holds the kitten.
	tile := g.kittenCrate(p)
	var wrong, right game.Location
	for _, known := range gertrudeCrateTiles {
		var x, y int
		if _, err := scanTile(known, &x, &y); err != nil {
			t.Fatal(err)
		}
		if known == tile {
			right = game.Location{X: x, Y: y}
		} else if wrong == (game.Location{}) {
			wrong = game.Location{X: x, Y: y}
		}
	}
	crate := func(at game.Location) *plugins.NpcInteractionEvent {
		return &plugins.NpcInteractionEvent{
			Player: p, NpcID: lumberyardCrateNPCID, Location: at, Action: "Search",
		}
	}
	if !g.handleCrateSearch(crate(wrong)) || p.Inventory().GetAmount(fluffsKittenItemID) != 0 {
		t.Fatal("wrong crate gave the kitten")
	}
	if !g.handleCrateSearch(crate(right)) || p.Inventory().GetAmount(fluffsKittenItemID) != 1 {
		t.Fatal("right crate did not give the kitten")
	}
	// Returning the kitten rescues; completion pays out.
	fluffs := game.NewNPC(fluffsNPCID, game.Location{X: 3300, Y: 3500})
	g.handleItemOnCat(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: fluffsNPCID, ItemID: fluffsKittenItemID, Target: fluffs,
	})
	if got := g.quest.GetStage(p); got != gertrudeStageRescued {
		t.Fatalf("stage = %d, want 5", got)
	}
	g.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: gertrudeNPCID, StepID: gertrudeCompleteActionID,
	})
	if !g.quest.IsComplete(p) {
		t.Fatal("gertrude's cat not complete")
	}
	if got := session.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if p.Skills().Experience(game.SkillCooking) < 1525 {
		t.Fatal("cooking XP missing")
	}
	kittens := 0
	for _, id := range gertrudeKittenItems {
		kittens += p.Inventory().GetAmount(id)
	}
	if kittens != 1 || p.Inventory().GetAmount(chocolateCakeItemID) != 1 ||
		p.Inventory().GetAmount(stewItemID) != 1 {
		t.Fatalf("rewards: kittens %d cake %d stew %d", kittens,
			p.Inventory().GetAmount(chocolateCakeItemID), p.Inventory().GetAmount(stewItemID))
	}
	journal := gertrudesCatJournal(p, g.quest, g.quest.GetStage(p), nil)
	if !p85JournalHas(journal, "QUEST COMPLETE!") {
		t.Fatalf("complete journal = %v", journal)
	}
	// Replacement kitten costs 100 coins post-quest.
	p85Give(p, coinsItemID, 100)
	g.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: gertrudeNPCID, StepID: gertrudeReplaceActionID,
	})
	kittens = 0
	for _, id := range gertrudeKittenItems {
		kittens += p.Inventory().GetAmount(id)
	}
	if kittens != 2 {
		t.Fatalf("kittens after replacement = %d, want 2", kittens)
	}
}

func scanTile(tile string, x, y *int) (int, error) {
	parts := strings.Split(tile, ",")
	*x = atoi(parts[0])
	*y = atoi(parts[1])
	return 2, nil
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

func TestGertrudesCatVariantsAndHints(t *testing.T) {
	h := newHarness(t)
	g := &gertrudesCat{
		rt: h.rt, quest: h.rt.questByKey("gertrudes_cat"),
		returnedKittens: make(map[*game.Player]*game.NPC),
		returningFluffs: make(map[*game.Player]*game.NPC),
		chosenKittens:   make(map[*game.Player]int),
		scrollKittens:   make(map[*game.Player]int),
		initialMenus:    make(map[*game.Player]any),
		mewCountdowns:   make(map[*game.NPC]int),
	}
	p, _ := newTestPlayer("gertrudevariant")
	ctx := &plugins.NpcDialogueContext{Player: p, NpcID: gertrudeNPCID}
	if got := g.selectVariant(ctx); got == nil || got.Variant != "starting-off" {
		t.Fatalf("stage 0 variant = %+v", got)
	}
	g.quest.SetStage(p, gertrudeStagePaidBoy)
	boy := g.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: wiloughNPCID})
	if boy == nil || boy.Variant != "talking-to-shilop-and-wilough-talking-to-them-again" {
		t.Fatalf("wilough variant = %+v", boy)
	}
	// Fluffs hint action becomes a statement step.
	hint := &game.NpcDialogueActionEvent{
		Player: p, NPCID: fluffsNPCID, StepID: "0lp0da", Text: "Perhaps the cat wants something?",
	}
	g.handleAction(hint)
	if !hint.Handled || len(hint.Steps) != 1 || hint.Steps[0].Type != "message" {
		t.Fatalf("hint = handled %v steps %+v", hint.Handled, hint.Steps)
	}
	box := &game.NpcDialogueActionEvent{
		Player: p, NPCID: fluffsNPCID, Kind: "message",
		StepID: gertrudeHintBoxPrefix + "0lp0da",
	}
	g.handleAction(box)
	if box.Box == nil || !box.Box.Statement {
		t.Fatalf("hint box = %+v", box.Box)
	}
	// Stage reset clears the crate target.
	p.SetAttribute(gertrudeKittenCrateAttr, gertrudeCrateTiles[0])
	g.resetKittenCrate(&game.QuestStageChangedEvent{
		Player: p, Key: "gertrudes_cat", Stage: 0,
	})
	if p.GetAttribute(gertrudeKittenCrateAttr) != nil {
		t.Fatal("crate target not cleared on reset")
	}
}

// ---- Fishing Contest ----

func TestFishingContestFlow(t *testing.T) {
	h := newHarness(t)
	f := &fishingContest{rt: h.rt, quest: h.rt.questByKey("fishing_contest")}
	p, session := newTestPlayer("fishingflow")
	p.Skills().SetCurrentLevel(game.SkillFishing, 10, true)

	// Start hook + pass message.
	f.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: vestriNPCID, Hook: fishingStartHook,
	})
	f.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: vestriNPCID, StepID: fishingPassMessageID,
	})
	if f.quest.GetStage(p) != fishingStageStarted || p.Inventory().GetAmount(fishingPassItemID) != 1 {
		t.Fatal("quest not started with pass")
	}
	// Entry fee via Bonzo choice.
	p85Give(p, coinsItemID, 5)
	f.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: bonzoNPCID, Option: "I'll enter the competition please.",
	})
	if f.quest.GetStage(p) != fishingStageCompeting || p.Inventory().GetAmount(coinsItemID) != 0 {
		t.Fatal("entry fee not charged")
	}
	// Garlic in the pipe moves the stranger.
	p85Give(p, garlicItemID, 1)
	pipe := &plugins.ItemOnObjectEvent{
		Player: p, ObjectID: wallPipeObjectID, ItemID: garlicItemID,
		Location: game.Location{X: 2636, Y: 3446},
	}
	f.useItemOnWallPipe(pipe)
	if !pipe.Handled || f.quest.GetStage(p) != fishingStageGarlic {
		t.Fatal("garlic did not advance to stage 3")
	}
	// Three pipe casts land carps and finish the round:
	// trophy granted, stage won.
	p85Give(p, fishingRodItemID, 1)
	p85Give(p, redVineWormItemID, 3)
	spot := game.NewNPC(pipeSpotNPCID, game.Location{X: 2638, Y: 3446})
	p.SetLocation(game.Location{X: 2638, Y: 3445})
	for cast := 0; cast < 3; cast++ {
		if !f.baitHemenster(&plugins.NpcInteractionEvent{
			Player: p, NpcID: pipeSpotNPCID, NPC: spot, Action: "Bait",
		}) {
			t.Fatal("bait not claimed")
		}
		h.processTicks(3)
	}
	if f.quest.GetStage(p) != fishingStageWon {
		t.Fatalf("stage = %d, want won (round %+v)", f.quest.GetStage(p), f.round(p))
	}
	if p.Inventory().GetAmount(fishingTrophyItemID) != 1 ||
		p.Inventory().GetAmount(rawGiantCarpItemID) != 0 ||
		p.Inventory().GetAmount(redVineWormItemID) != 0 {
		t.Fatal("round transaction wrong")
	}
	// Dwarf completion: trophy taken, 1 QP, fishing XP.
	f.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: austriNPCID, StepID: fishingCompleteActionID,
	})
	if !f.quest.IsComplete(p) || p.Inventory().GetAmount(fishingTrophyItemID) != 0 {
		t.Fatal("fishing contest not complete / trophy kept")
	}
	if got := session.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if got := p.Skills().Experience(game.SkillFishing); got < 2437 {
		t.Fatalf("fishing XP = %d, want >= 2437", got)
	}
	journal := fishingContestJournal(p, f.quest, f.quest.GetStage(p), nil)
	if !p85JournalHas(journal, "QUEST COMPLETE!") {
		t.Fatalf("complete journal = %v", journal)
	}
}

func TestFishingContestGates(t *testing.T) {
	h := newHarness(t)
	f := &fishingContest{rt: h.rt, quest: h.rt.questByKey("fishing_contest")}
	p, session := newTestPlayer("fishinggates")

	// Requirement condition answers below level 10.
	cond := f.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: vestriNPCID},
		Text:               "If the player does not meet the requirements to begin Fishing Contest:",
	})
	if cond == nil || !*cond {
		t.Fatalf("requirement condition = %v", cond)
	}
	// Gate toggle blocks without starting; tunnel stairs
	// block until complete.
	p.SetLocation(game.Location{X: 2645, Y: 3442})
	gate := &doors.DoorToggleEvent{
		Player: p, ObjectID: hemensterGateObject,
		Location: game.Location{X: 2642, Y: 3442},
	}
	f.handleHemensterGateToggle(gate)
	if !gate.Handled ||
		!session.hasMessage("You need to start the Fishing Contest quest before entering the competition.") {
		t.Fatalf("gate toggle = handled %v messages %v", gate.Handled, session.messages)
	}
	stairs := game.NewGameObject(17385, game.Location{X: 2820, Y: 3484}, 10, 0, nil)
	climb := &ladders.ClimbClaimEvent{Player: p, Object: stairs, ObjectID: 17385}
	f.blockTunnelClimb(climb)
	if !climb.Handled {
		t.Fatal("tunnel climb not blocked before completion")
	}
	f.quest.SetStage(p, fishingStageComplete)
	climb.Handled = false
	f.blockTunnelClimb(climb)
	if climb.Handled {
		t.Fatal("tunnel climb blocked after completion")
	}
	// Wall pipe route override lands on the approach tile.
	pipe := game.NewGameObject(wallPipeObjectID, game.Location{X: 2636, Y: 3446}, 0, 0, nil)
	route := &plugins.ObjectRouteEvent{Player: p, Object: pipe, ObjectID: wallPipeObjectID}
	f.routeWallPipe(route)
	if route.Destination == nil || route.Destination.X != fishingPipeApproachX ||
		route.Destination.Y != fishingPipeApproachY {
		t.Fatalf("pipe route = %+v", route.Destination)
	}
	// Vine digging needs a spade, then yields a worm.
	f.quest.SetStage(p, fishingStageStarted)
	vine := &plugins.ObjectInteractionEvent{
		Player: p, Location: game.Location{X: 2630, Y: 3495},
	}
	if !f.checkVine(vine) || p.Inventory().GetAmount(redVineWormItemID) != 0 {
		t.Fatal("vine dug without spade")
	}
	p85Give(p, spadeItemID, 1)
	if !f.checkVine(vine) || p.Inventory().GetAmount(redVineWormItemID) != 1 {
		t.Fatal("vine did not yield a worm")
	}
	// Round packing round-trips.
	state := fishingRound{generation: 7, catches: 3, sardines: 2, carps: 1, closed: true}
	if got := fishingUnpackRound(state.pack()); got != state {
		t.Fatalf("round pack = %+v, want %+v", got, state)
	}
}

package quests

// Phase 86 batch 2 tests: The Fremennik Trials — the
// start gate and journal, all seven trials in council
// order (Reveller distraction, Bard lyre/soup, Merchant
// trading chain, Navigator maze, Seer house puzzle,
// Warrior Koschei spawn, Hunter Draugen), the seven
// votes and Brundt completion with rewards, the
// equipment gate, and the bespoke legs (stall/longhall
// refusals, Peer bank spell and leave prompt, riddle,
// ask-about-becoming replay, lyre teleport gap).

import (
	"strings"
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func fremennikOf(t *testing.T, h *harness) *fremennikTrials {
	t.Helper()
	f := &fremennikTrials{rt: h.rt, api: h.rt.api, quest: h.rt.questByKey("fremennik_trials")}
	if f.quest == nil {
		t.Fatal("fremennik_trials not registered")
	}
	return f
}

func ftVariant(f *fremennikTrials, p *game.Player, npcID int) string {
	return p86Variant(f.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID}))
}

func ftYes(f *fremennikTrials, p *game.Player, npcID int) {
	f.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: npcID, Option: "Yes"})
}

func ftAction(f *fremennikTrials, p *game.Player, npcID int, stepID string) {
	f.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: npcID, StepID: stepID})
}

func ftItemOnObject(f *fremennikTrials, p *game.Player, itemID, objectID int,
	handler func(*plugins.ItemOnObjectEvent) bool) {
	handler(&plugins.ItemOnObjectEvent{Player: p, ItemID: itemID, ObjectID: objectID})
}

func ftSlotOf(p *game.Player, itemID int) int {
	for slot := 0; slot < p.Inventory().Capacity(); slot++ {
		if p.Inventory().ForSlot(slot).ID() == itemID {
			return slot
		}
	}
	return -1
}

func TestFremennikTrialsFlow(t *testing.T) {
	h := newHarness(t)
	f := fremennikOf(t, h)
	p, session := newTestPlayer("fremennikflow")

	// Start gate: Brundt's start variant; the lyre skill
	// recommendation is a prose condition, not a hard
	// gate (the hook starts the quest regardless).
	if got := ftVariant(f, p, 8048); got != fremennikPage+"/"+vBrundtStart {
		t.Fatalf("Brundt start variant = %s", got)
	}
	cond := func(npcID int, text string) *bool {
		return f.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: npcID},
			Text:               text,
		})
	}
	if got := cond(8048, "If the player is missing at least one requirement:"); got == nil || !*got {
		t.Fatal("missing-requirement condition should be true at level 1")
	}
	for skill, level := range map[int]int{
		game.SkillWoodcutting: 40, game.SkillCrafting: 40, game.SkillFletching: 25,
	} {
		p.Skills().SetMaxLevel(skill, level)
		p.Skills().SetCurrentLevel(skill, level, true)
	}
	if got := cond(8048, "If the player is missing at least one requirement:"); got == nil || *got {
		t.Fatal("missing-requirement condition should be false with the levels")
	}
	if got := cond(12345, "If the player is missing at least one requirement:"); got != nil {
		t.Fatal("condition answered for a foreign NPC")
	}
	if !p85JournalHas(f.journal(p, f.quest, 0, nil), "Brundt the Chieftain") {
		t.Fatal("not-started journal")
	}
	f.handleHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 8048, Hook: fremennikStartHook,
	})
	p86Stage(t, f.quest, p, fremennikStageStarted, "start hook")
	if !p85JournalHas(f.journal(p, f.quest, 1, nil), "0 of the 7 council votes") {
		t.Fatal("journal votes at start")
	}

	// --- Reveller: tankard + keg, low-alcohol switch
	// behind the firecracker distraction, then the win.
	if got := ftVariant(f, p, 3920); !strings.HasSuffix(got, vRevellerOffer) {
		t.Fatalf("Manni offer variant = %s", got)
	}
	f.handleConditionStep(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: 3920, StepID: "KniVWy",
	})
	if f.trialState(p, trialReveller) != 1 ||
		!p81Has(p, beerTankardItemID, 1) || !p81Has(p, kegOfBeerItemID, 1) {
		t.Fatal("reveller kit not given")
	}
	p85Give(p, coinsItemID, 5250)
	ftAction(f, p, poisonSalesmanNPCID, "PkDa1o")
	if !p81Has(p, lowAlcoholKegItemID, 1) || p.Inventory().GetAmount(coinsItemID) != 5000 {
		t.Fatal("low alcohol keg not bought for 250 gp")
	}
	// Switching before the distraction is refused.
	f.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: lowAlcoholKegItemID, UsedWithItemID: kegOfBeerItemID,
	})
	if !session.hasMessage("You need a distraction before you can switch the drinks.") {
		t.Fatal("early keg switch not refused")
	}
	ftAction(f, p, councilWorkmanNPCID, "Y--9Gn")
	f.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: tinderboxItemID, UsedWithItemID: strangeObjectItemID,
	})
	if !p81Has(p, litStrangeObjectID, 1) {
		t.Fatal("strange object not lit")
	}
	game.MovePlayerTo(p, game.Location{X: 2660, Y: 3680, Z: 0}) // Rellekka
	ftItemOnObject(f, p, litStrangeObjectID, 0, f.placeFirecracker)
	if !f.flag(p, flagFirecracker) {
		t.Fatal("firecracker flag not set")
	}
	f.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: lowAlcoholKegItemID, UsedWithItemID: kegOfBeerItemID,
	})
	if !f.flag(p, flagLowAlcohol) || p81Has(p, lowAlcoholKegItemID, 1) {
		t.Fatal("kegs not switched")
	}
	if got := ftVariant(f, p, 3920); !strings.HasSuffix(got, vRevellerWin) {
		t.Fatalf("Manni win variant = %s", got)
	}
	ftAction(f, p, 3920, "KrSm12")
	if f.trialState(p, trialReveller) != 2 || f.votesFor(p) != 1 {
		t.Fatal("reveller trial not complete")
	}
	p86Stage(t, f.quest, p, 2, "stage after first vote")

	// --- Bard: pet rock soup, golden fleece, lyre.
	ftYes(f, p, 802)
	if f.trialState(p, trialBard) != 1 {
		t.Fatal("bard trial not started")
	}
	ftAction(f, p, 8402, "rXjJ1K")
	if !p81Has(p, petRockItemID, 1) {
		t.Fatal("pet rock not given")
	}
	game.MovePlayerTo(p, game.Location{X: 2770, Y: 3620, Z: 0}) // troll cave
	p85Give(p, cabbageItemID, 1)
	p85Give(p, potatoItemID, 1)
	p85Give(p, onionItemID, 1)
	for _, itemID := range []int{petRockItemID, cabbageItemID, potatoItemID, onionItemID} {
		ftItemOnObject(f, p, itemID, 0, f.addToCauldron)
	}
	if !f.soupDone(p) {
		t.Fatal("rock soup not done")
	}
	if got := ftVariant(f, p, 803); !strings.HasSuffix(got, vLalliSoup) {
		t.Fatalf("Lalli soup variant = %s", got)
	}
	ftAction(f, p, 803, "-ZyXnW")
	if !p81Has(p, goldenFleeceItemID, 1) {
		t.Fatal("golden fleece not given")
	}
	// Rellekka's wheel refuses outerlanders.
	f.spinGoldenFleece(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: goldenFleeceItemID, ItemSlot: ftSlotOf(p, goldenFleeceItemID),
	})
	game.MovePlayerTo(p, game.Location{X: 2800, Y: 3400, Z: 0}) // outside Rellekka
	f.spinGoldenFleece(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: goldenFleeceItemID, ItemSlot: ftSlotOf(p, goldenFleeceItemID),
	})
	if !p81Has(p, goldenWoolItemID, 1) {
		t.Fatal("golden fleece not spun")
	}
	// Swaying tree branch, knife, string.
	tree := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: swayingTreeObjectID, ClickType: 1,
		Location: game.Location{X: 2800, Y: 3401, Z: 0},
	}
	f.handleObjectInteraction(tree)
	if !tree.Handled || !p81Has(p, branchItemID, 1) {
		t.Fatal("branch not cut")
	}
	p85Give(p, knifeItemID, 1)
	f.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: knifeItemID, UsedWithItemID: branchItemID,
	})
	f.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: goldenWoolItemID, UsedWithItemID: unstrungLyreItemID,
	})
	if !p81Has(p, lyreItemID, 1) {
		t.Fatal("lyre not made")
	}
	// Fossegrimen wants a worthy fish.
	ftItemOnObject(f, p, lyreItemID, 0, f.offerLyre)
	if !session.hasMessage("Fossegrimen requires a greater offering to enchant your lyre.") {
		t.Fatal("lyre offering without fish not refused")
	}
	p85Give(p, rawSharkItemID, 1)
	ftItemOnObject(f, p, lyreItemID, 0, f.offerLyre)
	if !p81Has(p, enchantedLyreItemID, 1) || p81Has(p, rawSharkItemID, 1) {
		t.Fatal("lyre not enchanted")
	}
	// Backstage door lets the enchanted lyre through.
	game.MovePlayerTo(p, game.Location{X: 2667, Y: 3683, Z: 0})
	door := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: longhallDoorObjectID, ClickType: 1,
		Location: game.Location{X: 2667, Y: 3683, Z: 0},
	}
	f.handleLonghallDoor(door)
	if !door.Handled || p.Location().X != 2666 {
		t.Fatalf("longhall door crossing = %v at %v", door.Handled, p.Location())
	}
	game.MovePlayerTo(p, game.Location{X: 2658, Y: 3684, Z: 0}) // stage
	perform := &plugins.PluginItemActionEvent{
		Player: p, ItemID: enchantedLyreItemID, Option: "Play",
	}
	f.handleItemAction(perform)
	if !perform.Handled || f.trialState(p, trialBard) != 2 {
		t.Fatal("bard trial not complete after performing")
	}
	if !p81Has(p, lyreItemID, 1) || p81Has(p, enchantedLyreItemID, 1) {
		t.Fatal("enchanted lyre not returned unenchanted")
	}
	p86Stage(t, f.quest, p, 3, "stage after second vote")

	// --- Merchant: the trading chain.
	ftYes(f, p, 3894)
	if f.merchantStep(p) != merchantStarted {
		t.Fatal("merchant chain not started")
	}
	// Variant picks walk the favour chain forward.
	for _, step := range []struct {
		npcID int
		want  int
	}{
		{3680, merchantSailor}, {802, merchantOlaf}, {3933, merchantYrsa},
		{8048, merchantChief}, {3924, merchantSigli}, {3935, merchantSkulgrimen},
		{3934, merchantFisherman}, {3925, merchantSwensen}, {3895, merchantSeer},
		{3896, merchantThorvald}, {3920, merchantManni}, {3932, merchantThora},
	} {
		ftVariant(f, p, step.npcID)
		if got := f.merchantStep(p); got != step.want {
			t.Fatalf("merchant step after npc %d = %d, want %d", step.npcID, got, step.want)
		}
	}
	ftAction(f, p, 8402, "atRour") // 5,000 gp promissory note
	if !p81Has(p, promissoryNoteID, 1) || p.Inventory().GetAmount(coinsItemID) != 0 {
		t.Fatal("promissory note not bought")
	}
	trade := func(itemID, npcID int) {
		f.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
			Player: p, ItemID: itemID, NpcID: npcID,
		})
	}
	trade(promissoryNoteID, 3932)
	trade(legendaryCocktailID, 3920)
	trade(championsTokenID, 3896)
	trade(warriorsContractID, 3895)
	trade(weatherForecastID, 3925)
	trade(seaFishingMapItemID, 3934)
	trade(unusualFishItemID, 3935)
	trade(customBowStringID, 3924)
	if !p81Has(p, trackingMapItemID, 1) {
		t.Fatal("tracking map not reached in chain")
	}
	if got := ftVariant(f, p, 8048); !strings.HasSuffix(got, vBrundtMap) {
		t.Fatalf("Brundt map variant = %s", got)
	}
	trade(trackingMapItemID, 8048)
	trade(fiscalStatementID, 3933)
	trade(sturdyBootsItemID, 802)
	trade(fremennikBalladItemID, 3680)
	if !p81Has(p, exoticFlowerItemID, 1) {
		t.Fatal("exotic flower not reached in chain")
	}
	f.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 3894,
		Text: "Incredible! Your merchanting skills are amazing!",
	})
	if f.trialState(p, trialMerchant) != 2 || p81Has(p, exoticFlowerItemID, 1) {
		t.Fatal("merchant trial not complete")
	}
	p86Stage(t, f.quest, p, 4, "stage after third vote")

	// --- Navigator: Swensen's maze.
	ftYes(f, p, 3925)
	if f.trialState(p, trialNavigator) != 1 {
		t.Fatal("navigator trial not started")
	}
	ladder := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: mazeEntranceLadderID, ClickType: 1,
		Location: game.Location{X: 2644, Y: 3658, Z: 0},
	}
	f.handleObjectInteraction(ladder)
	if p.Location() != (game.Location{X: 2631, Y: 10006, Z: 0}) {
		t.Fatalf("maze entrance = %v", p.Location())
	}
	portal := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 4150, ClickType: 1,
		Location: game.Location{X: 2642, Y: 10016, Z: 0},
	}
	f.handleObjectInteraction(portal)
	if p.Location() != (game.Location{X: 2642, Y: 10016, Z: 0}) {
		t.Fatalf("maze portal = %v", p.Location())
	}
	finish := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: mazeFinishLadderID, ClickType: 1,
		Location: game.Location{X: 2644, Y: 10040, Z: 0},
	}
	f.handleObjectInteraction(finish)
	if !f.flag(p, flagNavigator) || p.Location() != (game.Location{X: 2644, Y: 3658, Z: 0}) {
		t.Fatal("maze finish not recorded")
	}
	if f.handleNpcInteraction(&plugins.NpcInteractionEvent{
		Player: p, NpcID: 3925, ClickType: 1, Action: "Talk-to",
	}) {
		t.Fatal("Swensen completion should not claim the click")
	}
	if f.trialState(p, trialNavigator) != 2 {
		t.Fatal("navigator trial not complete")
	}
	p86Stage(t, f.quest, p, 5, "stage after fourth vote")

	// --- Seer: bank spell, riddle, house puzzle.
	ftYes(f, p, 3895)
	if f.trialState(p, trialSeer) != 1 {
		t.Fatal("seer trial not started")
	}
	// Peer's bank spell deposits inventory and equipment.
	p85Give(p, 995, 123)
	ftAction(f, p, 3895, "-sJh9n")
	if fremennikCarryingAnything(p) {
		t.Fatal("bank spell left items carried")
	}
	// The riddle door refuses carriers, then asks.
	p85Give(p, knifeItemID, 1)
	game.MovePlayerTo(p, game.Location{X: 2631, Y: 3668, Z: 0})
	peerDoor := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: peerLeaveDoorID, ClickType: 1,
		Location: game.Location{X: 2631, Y: 3667, Z: 0},
	}
	f.handlePeerDoor(peerDoor)
	if !session.hasMessage("You must bank all your items and equipment before entering Peer's house.") {
		t.Fatal("peer door did not refuse a carrier")
	}
	p81Delete(p, knifeItemID, 1)
	f.handlePeerDoor(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: peerLeaveDoorID, ClickType: 1,
		Location: game.Location{X: 2631, Y: 3667, Z: 0},
	})
	riddle := p.GetEnteredSyntaxAction()
	if riddle == nil {
		t.Fatal("riddle prompt not armed")
	}
	riddle.Execute("death")
	if !session.hasMessage("You have failed to solve the riddle.") {
		t.Fatal("wrong riddle answer not refused")
	}
	f.handlePeerDoor(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: peerLeaveDoorID, ClickType: 1,
		Location: game.Location{X: 2631, Y: 3667, Z: 0},
	})
	p.GetEnteredSyntaxAction().Execute("life")
	if !f.flag(p, flagSeerRiddle) || p.Location() != (game.Location{X: 2631, Y: 3666, Z: 0}) {
		t.Fatal("riddle not solved into the house")
	}
	// Ladder up to the puzzle floor, trapdoor back down.
	f.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 4163, ClickType: 1,
		Location: game.Location{X: 2631, Y: 3666, Z: 0},
	})
	if p.Location().Z != peerPuzzleFloor {
		t.Fatalf("peer ladder = %v", p.Location())
	}
	closed := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: peerClosedTrapdoorID, ClickType: 1,
		Object:   game.NewGameObject(peerClosedTrapdoorID, p.Location(), 10, 0, nil),
		Location: p.Location(),
	}
	f.handleObjectInteraction(closed)
	if len(h.objects) == 0 || h.objects[len(h.objects)-1].ID() != peerOpenTrapdoorID {
		t.Fatal("closed trapdoor not swapped open")
	}
	f.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: peerOpenTrapdoorID, ClickType: 1,
		Location: p.Location(),
	})
	if p.Location().Z != 0 {
		t.Fatalf("peer trapdoor down = %v", p.Location())
	}
	// Searches: jug, bucket, herring, magnet/thread, ship/pick.
	search := func(handler func(*plugins.ObjectInteractionEvent) bool, objectID int) {
		if !handler(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: objectID, ClickType: 1, Location: p.Location(),
		}) {
			t.Fatal("seer search not claimed")
		}
	}
	search(f.searchSeerChest, 4171)
	search(f.searchSeerCupboard, 0)
	search(f.searchSeerBookcase, 0)
	search(f.searchSeerBoxes, 0)
	search(f.searchSeerBoxes, 0)
	search(f.searchSeerCrate, 0)
	search(f.searchSeerCrate, 0)
	for _, itemID := range []int{
		emptyJugItemID, emptyBucketItemID, redHerringItemID,
		magnetItemID, blueThreadItemID, toyShipItemID, smallPickItemID,
	} {
		if !p81Has(p, itemID, 1) {
			t.Fatalf("seer search item %d missing", itemID)
		}
	}
	// Water puzzle to a 4/5 bucket for the scale chest.
	ftItemOnObject(f, p, emptyBucketItemID, 0, f.fillAtTap) // bucket 5
	f.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: fullBucketItemID, UsedWithItemID: emptyJugItemID,
	}) // bucket 2, jug 3
	ftItemOnObject(f, p, fullJugItemID, 0, f.drainSeerVessel)
	f.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: 3725, UsedWithItemID: emptyJugItemID,
	}) // bucket 0, jug 2
	ftItemOnObject(f, p, emptyBucketItemID, 0, f.fillAtTap) // bucket 5
	f.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: fullBucketItemID, UsedWithItemID: 3730,
	}) // bucket 4, jug 3
	if !p81Has(p, fourFifthsBucketID, 1) {
		t.Fatal("4/5 bucket not reached")
	}
	ftItemOnObject(f, p, fourFifthsBucketID, seerScaleChestID, f.openScaleChest)
	if !p81Has(p, vaseItemID, 1) {
		t.Fatal("vase not taken from scale chest")
	}
	// Herring goop, disks, mural lid.
	ftItemOnObject(f, p, redHerringItemID, 0, f.meltOnRange)
	if !p81Has(p, stickyRedGoopID, 1) || !p81Has(p, herringItemID, 1) {
		t.Fatal("red herring not melted")
	}
	search(f.studySeerHead, unicornsHeadObjectID)
	search(f.studySeerHead, 906) // bull's head
	f.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: stickyRedGoopID, UsedWithItemID: woodenDiskItemID,
	})
	ftItemOnObject(f, p, oldRedDiskItemID, 0, f.addSeerDisk)
	ftItemOnObject(f, p, redDiskItemID, 0, f.addSeerDisk)
	if !p81Has(p, vaseLidItemID, 1) {
		t.Fatal("vase lid not revealed by mural")
	}
	// Vase of water, sealed, frozen, melted to the key.
	ftItemOnObject(f, p, vaseItemID, 0, f.fillAtTap)
	f.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: vaseLidItemID, UsedWithItemID: vaseOfWaterItemID,
	})
	if !p81Has(p, sealedVaseWaterID, 1) {
		t.Fatal("sealed vase of water not made")
	}
	ftItemOnObject(f, p, sealedVaseWaterID, 0, f.freezeOnTable)
	if !p81Has(p, frozenKeyItemID, 1) {
		t.Fatal("frozen key not made")
	}
	ftItemOnObject(f, p, frozenKeyItemID, 0, f.meltOnRange)
	if !p81Has(p, seersKeyItemID, 1) {
		t.Fatal("seer's key not melted free")
	}
	ftItemOnObject(f, p, seersKeyItemID, peerLockedDoorID, f.unlockSeerDoor)
	if f.trialState(p, trialSeer) != 2 || p.Location() != (game.Location{X: 2636, Y: 3668, Z: 0}) {
		t.Fatal("seer trial not complete through the locked door")
	}
	p86Stage(t, f.quest, p, 6, "stage after fifth vote")

	// --- Warrior: Thorvald spawns Koschei (one plain
	// owner-only form upstream); killing him completes.
	ftYes(f, p, 3896)
	if f.trialState(p, trialWarrior) != 1 {
		t.Fatal("warrior trial not started")
	}
	if len(h.spawned) == 0 {
		t.Fatal("Koschei not spawned")
	}
	koschei := h.spawned[len(h.spawned)-1]
	if koschei.ID != koscheiSpawnNPCID || !koschei.IsOwnerOnly() {
		t.Fatalf("spawned Koschei = id %d ownerOnly %v", koschei.ID, koschei.IsOwnerOnly())
	}
	f.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: koscheiSpawnNPCID})
	if f.trialState(p, trialWarrior) != 2 {
		t.Fatal("warrior trial not complete")
	}
	p86Stage(t, f.quest, p, 7, "stage after sixth vote")

	// --- Hunter: talisman, Draugen, charged hand-in.
	f.handleConditionStep(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: 3924, StepID: "LZ_wQa",
	})
	if f.trialState(p, trialHunter) != 1 || !p81Has(p, huntersTalisman2ID, 1) {
		t.Fatal("hunter trial/talisman not started")
	}
	locate := &plugins.PluginItemActionEvent{
		Player: p, ItemID: huntersTalisman2ID, Option: "Locate",
	}
	f.handleItemAction(locate)
	if !locate.Handled || len(h.spawned) == 0 ||
		h.spawned[len(h.spawned)-1].ID != draugenNPCID {
		t.Fatal("Draugen not spawned by locate")
	}
	f.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: draugenNPCID})
	if !f.flag(p, flagDraugen) || !p81Has(p, huntersTalismanID, 1) {
		t.Fatal("Draugen essence not captured")
	}
	f.handleNpcInteraction(&plugins.NpcInteractionEvent{
		Player: p, NpcID: 3924, ClickType: 1, Action: "Talk-to",
	})
	if f.trialState(p, trialHunter) != 2 || f.votesFor(p) != fremennikVotesRequired {
		t.Fatal("hunter trial / seven votes not complete")
	}
	// Stage stays 7 awaiting Brundt; the wire varp is 8.
	p86Stage(t, f.quest, p, 7, "stage awaiting Brundt")
	if session.varpState[fremennikVarp] != 8 {
		t.Fatalf("varp 347 awaiting Brundt = %d, want 8", session.varpState[fremennikVarp])
	}
	if !p85JournalHas(f.journal(p, f.quest, 7, nil), "7 of the 7 council votes") {
		t.Fatal("journal seven votes")
	}
	if got := cond(8048, "If the player has gotten all 7 votes:"); got == nil || !*got {
		t.Fatal("all-7-votes condition")
	}

	// Equipment gate refuses the blade before completion.
	equip := &CanEquipRequest{Player: p, ItemID: fremennikBladeItemID, Allow: true}
	h.rt.checkEquipment(equip)
	if equip.Allow {
		t.Fatal("Fremennik blade allowed before completion")
	}

	// --- Completion through Brundt's replayed branch.
	if !f.handleNpcInteraction(&plugins.NpcInteractionEvent{
		Player: p, NpcID: 8048, ClickType: 1, Action: "Talk-to",
	}) {
		t.Fatal("Brundt seven-votes click not claimed")
	}
	qpBefore := attrInt(p.GetAttribute(questPointsAttribute))
	hpBefore := p.Skills().Experience(game.SkillHitpoints)
	complete := &game.NpcDialogueActionEvent{Player: p, NPCID: 8048, StepID: "3gWp4j"}
	f.handleAction(complete)
	if !complete.Handled || !complete.End {
		t.Fatal("completion action not handled/ended")
	}
	p86Stage(t, f.quest, p, fremennikStageComplete, "completion")
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != qpBefore+3 {
		t.Fatalf("quest points = %d, want %d", got, qpBefore+3)
	}
	if session.varpState[fremennikVarp] != 10 {
		t.Fatalf("varp 347 complete = %d, want 10", session.varpState[fremennikVarp])
	}
	for _, skill := range []int{
		game.SkillAgility, game.SkillAttack, game.SkillDefence,
		game.SkillFishing, game.SkillFletching,
		game.SkillStrength, game.SkillThieving, game.SkillWoodcutting,
	} {
		if got := p.Skills().Experience(skill); got != fremennikRewardXP {
			t.Fatalf("skill %d XP = %d, want %d", skill, got, fremennikRewardXP)
		}
	}
	if got := p.Skills().Experience(game.SkillHitpoints); got != hpBefore+fremennikRewardXP {
		t.Fatalf("Hitpoints XP = %d, want %d", got, hpBefore+fremennikRewardXP)
	}
	// Crafting also took the golden wool's 2 XP.
	if got := p.Skills().Experience(game.SkillCrafting); got != fremennikRewardXP+goldenWoolXP {
		t.Fatalf("Crafting XP = %d, want %d", got, fremennikRewardXP+goldenWoolXP)
	}
	if !p81Has(p, fremennikBladeItemID, 1) {
		t.Fatal("Fremennik blade reward missing")
	}
	equip = &CanEquipRequest{Player: p, ItemID: 3751, Allow: true} // berserker helm
	h.rt.checkEquipment(equip)
	if !equip.Allow {
		t.Fatal("berserker helm refused after completion")
	}
	if !p85JournalHas(f.journal(p, f.quest, fremennikStageComplete, nil), "QUEST COMPLETE!") {
		t.Fatal("journal complete")
	}
	if got := ftVariant(f, p, 8048); !strings.HasSuffix(got, vBrundtPost) {
		t.Fatalf("Brundt post-quest variant = %s", got)
	}
}

func TestFremennikTrialsBespokeLegs(t *testing.T) {
	h := newHarness(t)
	f := fremennikOf(t, h)
	p, session := newTestPlayer("fremenniklegs")

	// Council variants defer before the quest starts.
	for _, npcID := range []int{802, 3920, 3924, 3925, 3895, 3896, 4227} {
		if got := ftVariant(f, p, npcID); got != "" {
			t.Fatalf("pre-start variant for %d = %s", npcID, got)
		}
	}
	// Maze and stalls refuse before their gates.
	ladder := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: mazeEntranceLadderID, ClickType: 1,
		Location: game.Location{X: 2644, Y: 3658, Z: 0},
	}
	f.handleObjectInteraction(ladder)
	if !ladder.Handled ||
		!session.hasMessage("You must accept Swensen's challenge before entering his maze.") {
		t.Fatal("maze entrance not refused pre-trial")
	}
	stall := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 4277, ClickType: 1,
		Location: game.Location{X: 2660, Y: 3680, Z: 0},
	}
	f.handleObjectInteraction(stall)
	if !stall.Handled || !session.hasMessage(
		"The fishmonger is staring at you suspiciously. You cannot steal from his stall while he distrusts you.") {
		t.Fatal("stall not refused pre-completion")
	}
	// Longhall backstage refuses without the enchanted lyre.
	game.MovePlayerTo(p, game.Location{X: 2667, Y: 3683, Z: 0})
	door := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: longhallDoorObjectID, ClickType: 1,
		Location: game.Location{X: 2667, Y: 3683, Z: 0},
	}
	f.handleLonghallDoor(door)
	if !door.Handled || p.Location().X != 2667 ||
		!session.hasMessage("The bouncer won't let you backstage without an enchanted lyre.") {
		t.Fatal("longhall door did not refuse")
	}
	// Enchanted lyre teleport is the named gap: unclaimed.
	teleport := &plugins.PluginItemActionEvent{
		Player: p, ItemID: enchantedLyreItemID, Option: "Teleport",
	}
	f.handleItemAction(teleport)
	if teleport.Handled {
		t.Fatal("lyre teleport claimed despite absent teleport content")
	}

	f.quest.SetStage(p, fremennikStageStarted)
	// Workman beer hand-in replays his variant.
	p85Give(p, beerItemID, 1)
	beer := &plugins.PluginItemOnNpcEvent{
		Player: p, ItemID: beerItemID, NpcID: councilWorkmanNPCID,
	}
	f.handleItemOnNpc(beer)
	if !beer.Handled || p81Has(p, beerItemID, 1) {
		t.Fatal("workman beer not taken")
	}
	// Koschei form prose answers false (plain spawn gap).
	cond := f.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: 3896},
		Text:               "If the player manages to defeat Koschei's 4th form:",
	})
	if cond == nil || *cond {
		t.Fatal("Koschei 4th-form condition should answer false")
	}

	// "Ask about becoming a Fremennik" replays the trial
	// offer a tick later.
	var replayed *game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		replayed = req
		req.Handled = true
	}
	f.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: 802, Option: "Ask about becoming a Fremennik.",
	})
	h.processTicks(2)
	if replayed == nil || replayed.Variant != vOlafOffer ||
		replayed.VariantPage != fremennikPage {
		t.Fatalf("ask-about replay = %+v", replayed)
	}

	// Peer's bank-offer line replays just the bank menu.
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: 3895,
		Text: "Shall I perform this small spell upon you?",
	}
	f.handleDialogueLine(line)
	if line.After == nil {
		t.Fatal("peer bank replay not armed")
	}
	menu := peerBankMenu([]definition.DialogueStep{
		{ID: "a"},
		{ID: "menu", Options: []definition.DialogueOptionStep{
			{Text: "Yes", Steps: []definition.DialogueStep{{ID: "-sJh9n"}}},
			{Text: "No"},
		}},
	})
	if len(menu) != 1 || menu[0].ID != "menu" {
		t.Fatalf("peerBankMenu = %+v", menu)
	}

	// Leaving Peer's house through the west door prompts,
	// strips puzzle items and resets the mural/riddle.
	f.setTrialState(p, trialSeer, 1)
	f.setFlag(p, flagSeerRiddle, true)
	f.setFlag(p, flagMuralOldDisk, true)
	p85Give(p, seersKeyItemID, 1)
	p85Give(p, emptyBucketItemID, 1)
	game.MovePlayerTo(p, game.Location{X: 2631, Y: 3666, Z: 0})
	f.handlePeerDoor(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: peerLeaveDoorID, ClickType: 1,
		Location: game.Location{X: 2631, Y: 3667, Z: 0},
	})
	title, options, pending := h.prompts.GetPending(p)
	if !pending || title != "Leaving this way fails the trial. Leave?" ||
		len(options) != 2 || options[0] != "Leave" {
		t.Fatalf("leave prompt = %q %v %v", title, options, pending)
	}
	if !h.prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 1, 219) {
		t.Fatal("leave prompt not handled")
	}
	if p81Has(p, seersKeyItemID, 1) || p81Has(p, emptyBucketItemID, 1) ||
		f.flag(p, flagSeerRiddle) || f.flag(p, flagMuralOldDisk) ||
		p.Location() != (game.Location{X: 2631, Y: 3668, Z: 0}) {
		t.Fatal("leaveSeerHouse did not strip/reset")
	}
}

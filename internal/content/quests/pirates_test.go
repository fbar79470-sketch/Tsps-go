// Pirate's Treasure tests: variants and conditions,
// employment and rum buying, the banana-crate smuggling
// loop and stock room, rum hand-in, chest and message,
// seamen/customs travel with the ship-at-sea voyage and
// fares, and the dig, gardener, completion and casket.
package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestPiratesVariantsConditionsAndStart(t *testing.T) {
	h := newHarness(t)
	tq := h.rt.pirates
	p, _ := newTestPlayer("piratesstart")
	variant := func(npcID int) string {
		got := tq.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
		if got == nil {
			return ""
		}
		return got.Page + "/" + got.Variant
	}
	if got := variant(redbeardFrankNPCID); got != piratesPage+"/getting-started-talking-to-redbeard-frank" {
		t.Fatalf("frank 0 = %q", got)
	}
	if got := variant(wydinNPCID); got != "" {
		t.Fatalf("wydin 0 = %q, want nil", got)
	}
	if got := variant(customsOfficerNPCID); got != "Customs officer/standard-dialogue-before-completing-pirate-s-treasure" {
		t.Fatalf("customs 0 = %q", got)
	}
	tq.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: redbeardFrankNPCID, Hook: piratesStartHook})
	if tq.quest.GetStage(p) != 1 {
		t.Fatal("quest not started")
	}
	if got := variant(redbeardFrankNPCID); got != piratesPage+"/getting-started-talking-to-redbeard-frank-again" {
		t.Fatalf("frank 1 = %q", got)
	}
	p.Inventory().Adds(karamjanRumItemID, 1)
	if got := variant(redbeardFrankNPCID); got != piratesPage+"/delivering-the-rum-talking-to-redbeard-frank" {
		t.Fatalf("frank 1+rum = %q", got)
	}
	ask := func(npcID int, text, stepID string) *bool {
		return tq.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: npcID},
			Text:               text, StepID: stepID, HasStepID: stepID != "",
		})
	}
	if got := ask(customsOfficerNPCID, "If the player has karamjan rum:", ""); got == nil || !*got {
		t.Fatalf("customs rum = %v", got)
	}
	if got := ask(wydinNPCID, "If the player does not have a white apron:", ""); got == nil || !*got {
		t.Fatalf("wydin apron = %v", got)
	}
	p.Inventory().Adds(coinsItemID, 20)
	if got := ask(bartenderNPCID, "", bartenderRumStep); got == nil || *got {
		t.Fatalf("bartender 20 coins = %v, want false", got)
	}
	p.Inventory().Adds(coinsItemID, 10)
	if got := ask(bartenderNPCID, "", bartenderRumStep); got == nil || !*got {
		t.Fatalf("bartender 30 coins = %v, want true", got)
	}
	// Fare condition: 30 coins is enough without gloves.
	if got := ask(0, "", "4EHa7z"); got == nil || *got {
		t.Fatalf("fare condition = %v, want false", got)
	}
	// Employment + hire.
	tq.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: luthasNPCID, Option: employmentChoice})
	if !tq.employed(p, 1) {
		t.Fatal("not employed by Luthas")
	}
	tq.handleConditionMet(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: wydinNPCID, StepID: wydinHireStepID})
	if !tq.employed(p, 2) {
		t.Fatal("not hired by Wydin")
	}
	// Buy rum at the bartender (already holding one: the
	// give is a no-op but the coins still go, as upstream).
	tq.handleConditionMet(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: bartenderNPCID, StepID: bartenderRumStep})
	if got := p.Inventory().GetAmount(coinsItemID); got != 3 {
		t.Fatalf("coins after rum = %d, want 3", got)
	}
	if lines := tq.journal(p, tq.quest, 4, nil); len(lines) != 3 {
		t.Fatalf("complete journal = %v", lines)
	}
}

func TestPiratesCrateSmugglingLoop(t *testing.T) {
	h := newHarness(t)
	tq := h.rt.pirates
	p, session := newTestPlayer("piratescrate")
	tq.quest.SetStage(p, 1)
	p.SetAttribute(piratesEmploymentAttr, 3)
	p.Inventory().Adds(karamjanRumItemID, 1)
	for i := 0; i < 10; i++ {
		p.Inventory().Adds(bananaItemID, 1)
	}

	// Stash rum, fill crate, search.
	stash := &plugins.ItemOnObjectEvent{Player: p,
		ObjectID: plantationCrateID, ItemID: karamjanRumItemID}
	tq.handleItemOnObject(stash)
	if !stash.Handled || attrInt(p.GetAttribute(piratesRumAttr)) != 1 ||
		piratesHeld(p, karamjanRumItemID) {
		t.Fatal("rum not stashed")
	}
	fill := bkfObjectEvent(p, plantationCrateID,
		game.Location{X: 2927, Y: 3152, Z: 0}, 0, "Fill")
	tq.handleObjectInteraction(fill)
	if attrInt(p.GetAttribute(piratesBananaAttr)) != 10 {
		t.Fatalf("bananas = %d, want 10", attrInt(p.GetAttribute(piratesBananaAttr)))
	}
	search := bkfObjectEvent(p, plantationCrateID,
		game.Location{X: 2927, Y: 3152, Z: 0}, 0, "Search")
	tq.handleObjectInteraction(search)
	if !session.hasMessage("The crate is full of bananas.") ||
		!session.hasMessage("There is also some rum stashed in here too.") {
		t.Fatalf("crate search = %v", session.messages)
	}
	// Wages ship the rum (rum attr 1 -> 2).
	pay := &game.NpcDialogueActionEvent{Player: p, NPCID: luthasNPCID, StepID: "76-Dox"}
	tq.handleAction(pay)
	if !pay.Handled || p.Inventory().GetAmount(coinsItemID) != bananaWage ||
		attrInt(p.GetAttribute(piratesRumAttr)) != 2 ||
		attrInt(p.GetAttribute(piratesBananaAttr)) != 0 {
		t.Fatal("banana wages / rum shipping wrong")
	}
	// Stock room: apron gate, then retrieve the rum.
	store := bkfObjectEvent(p, storeCrateID,
		game.Location{X: storeCrateTile[0], Y: storeCrateTile[1], Z: 0}, 0, "Search")
	tq.handleObjectInteraction(store)
	if !session.hasMessage("You need to put your white apron on first.") {
		t.Fatal("apron gate missing")
	}
	p.Equipment().SetItem(game.BodySlot, game.NewItem(whiteApronItemID, 1))
	store = bkfObjectEvent(p, storeCrateID,
		game.Location{X: storeCrateTile[0], Y: storeCrateTile[1], Z: 0}, 0, "Search")
	tq.handleObjectInteraction(store)
	if !piratesHeld(p, karamjanRumItemID) ||
		attrInt(p.GetAttribute(piratesRumAttr)) != 0 ||
		!session.hasMessage("You find your bottle of rum in amongst the bananas.") {
		t.Fatal("rum not retrieved")
	}
	// Stock-room door from the shop side crosses west.
	game.MovePlayerTo(p, game.Location{X: 3013, Y: 3204, Z: 0})
	tq.handleObjectRoute(&plugins.ObjectRouteEvent{Player: p,
		ObjectID: stockRoomDoorID, SourceLocation: game.Location{X: 3013, Y: 3204, Z: 0}})
	door := bkfObjectEvent(p, stockRoomDoorID,
		game.Location{X: stockRoomDoorTile[0], Y: stockRoomDoorTile[1], Z: 0}, 0, "Open")
	tq.handleObjectInteraction(door)
	if at := p.Location(); at.X != stockRoomDoorTile[0]-1 {
		t.Fatalf("stock door cross = %v", at)
	}
}

func TestPiratesRumHandInChestAndMessage(t *testing.T) {
	h := newHarness(t)
	tq := h.rt.pirates
	p, session := newTestPlayer("pirateschest")
	tq.quest.SetStage(p, 1)
	p.Inventory().Adds(karamjanRumItemID, 1)

	handin := &game.NpcDialogueActionEvent{Player: p,
		NPCID: redbeardFrankNPCID, StepID: rumHandinStepID}
	tq.handleAction(handin)
	if tq.quest.GetStage(p) != piratesStageKey ||
		!piratesHeld(p, chestKeyItemID) || piratesHeld(p, karamjanRumItemID) {
		t.Fatal("rum hand-in wrong")
	}
	if handin.Box == nil || len(handin.Box.Items) != 2 {
		t.Fatalf("hand-in box = %+v", handin.Box)
	}
	// Chest open without key use refuses; key unlocks.
	open := bkfObjectEvent(p, pirateChestID, pirateChestTile, 0, "Open")
	tq.handleObjectInteraction(open)
	if !session.hasMessage("The chest is locked.") {
		t.Fatal("chest open not refused")
	}
	unlock := &plugins.ItemOnObjectEvent{Player: p,
		ObjectID: pirateChestID, ItemID: chestKeyItemID}
	tq.handleItemOnObject(unlock)
	if !unlock.Handled || !session.hasMessage("You unlock the chest.") {
		t.Fatal("chest not unlocked")
	}
	h.processTicks(4)
	if !piratesHeld(p, pirateMessageItemID) || piratesHeld(p, chestKeyItemID) {
		t.Fatal("message not taken / key not spent")
	}
	// Reading the message advances to the note stage.
	read := &plugins.PluginItemActionEvent{Player: p,
		ItemID: pirateMessageItemID, Option: "Read"}
	tq.handleItemAction(read)
	if !read.Handled || tq.quest.GetStage(p) != piratesStageNote {
		t.Fatal("message read wrong")
	}
	found := false
	for _, send := range session.strings {
		if send.text == "Saradomin points to the X which marks the spot." {
			found = true
		}
	}
	if !found {
		t.Fatal("note text not sent")
	}
}

func TestPiratesTravelVoyageAndCustoms(t *testing.T) {
	h := newHarness(t)
	tq := h.rt.pirates
	p, session := newTestPlayer("piratestravel")
	tq.quest.SetStage(p, 1)
	p.Inventory().Adds(coinsItemID, 100)

	// Seaman Travel: fare, voyage instance, arrival.
	if !tq.travelToKaramja(&plugins.NpcInteractionEvent{Player: p}) {
		t.Fatal("travel not handled")
	}
	if got := p.Inventory().GetAmount(coinsItemID); got != 70 {
		t.Fatalf("coins = %d, want 70", got)
	}
	if !tq.sailing[p] || len(session.interfaces) == 0 ||
		session.interfaces[len(session.interfaces)-1] != shipJourneyInterface {
		t.Fatal("voyage not started")
	}
	h.processTicks(shipJourneyTicks)
	if tq.sailing[p] || p.Location() != musaPointLanding {
		t.Fatalf("arrival = %v sailing %v", p.Location(), tq.sailing[p])
	}
	if len(session.tabInterfaces) == 0 {
		t.Fatal("tabs not restored")
	}
	// Customs search with rum: transcript, no sailing.
	p.Inventory().Adds(karamjanRumItemID, 1)
	var started []*game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		req.Handled = true
		started = append(started, req)
	}
	tq.travelToPortSarim(&plugins.NpcInteractionEvent{
		Player: p, NpcID: customsOfficerNPCID})
	if len(started) != 1 || tq.sailing[p] {
		t.Fatalf("customs search = started %d sailing %v", len(started), tq.sailing[p])
	}
	// Confiscation takes the rum.
	confiscate := &game.NpcDialogueActionEvent{Player: p,
		NPCID: customsOfficerNPCID, StepID: "JN4f2Q",
		Text: "The customs officer confiscates your rum."}
	tq.handleAction(confiscate)
	if piratesHeld(p, karamjanRumItemID) {
		t.Fatal("rum not confiscated")
	}
	// Gloves half fare back.
	p.Equipment().SetItem(game.HandsSlot, game.NewItem(11136, 1))
	tq.travelToPortSarim(&plugins.NpcInteractionEvent{
		Player: p, NpcID: customsOfficerNPCID})
	if got := p.Inventory().GetAmount(coinsItemID); got != 55 {
		t.Fatalf("coins after gloves fare = %d, want 55", got)
	}
	h.processTicks(shipJourneyTicks)
	if p.Location() != portSarimLanding {
		t.Fatalf("return landing = %v", p.Location())
	}
	// Not enough coins refuses.
	p2, session2 := newTestPlayer("piratespoor")
	tq.sailToKaramja(p2)
	if tq.sailing[p2] ||
		!session2.hasMessage("You don't have enough coins to pay for passage.") {
		t.Fatal("poor sailor not refused")
	}
}

func TestPiratesDigGardenerCompleteAndCasket(t *testing.T) {
	h := newHarness(t)
	tq := h.rt.pirates
	p, session := newTestPlayer("piratesdig")
	tq.quest.SetStage(p, piratesStageNote)
	p.Inventory().Adds(spadeItemID, 1)
	game.MovePlayerTo(p, treasureTile)

	dig := &plugins.CanUseItemEvent{Player: p, ItemID: spadeItemID, Option: "Dig"}
	tq.handleCanUseItem(dig)
	if dig.Allow == nil || *dig.Allow {
		t.Fatal("dig not claimed by can-use gate")
	}
	if attrInt(p.GetAttribute(piratesDugAttr)) != 1 || tq.gardener[p] == nil {
		t.Fatal("gardener not spawned on first dig")
	}
	if text, _, ok := tq.gardener[p].LastForceChat(); !ok || text != gardenerShout {
		t.Fatalf("gardener shout = %q", text)
	}
	// Second dig blocked while the gardener threatens.
	dig2 := &plugins.CanUseItemEvent{Player: p, ItemID: spadeItemID, Option: "Dig"}
	tq.handleCanUseItem(dig2)
	if !session.hasMessage("I can't dig up anything with him attacking me!") {
		t.Fatal("dig not blocked by gardener")
	}
	// Gardener gone: dig completes the quest.
	tq.api.RemoveNpc(tq.gardener[p])
	dig3 := &plugins.CanUseItemEvent{Player: p, ItemID: spadeItemID, Option: "Dig"}
	tq.handleCanUseItem(dig3)
	h.processTicks(4)
	if !tq.quest.IsComplete(p) {
		t.Fatal("quest not completed by dig")
	}
	if !piratesHeld(p, casketItemID) {
		t.Fatal("casket not rewarded")
	}
	if got := p.Skills().Experience(game.SkillCooking); got < piratesCookingXP {
		t.Fatalf("cooking xp = %d, want >= %d", got, piratesCookingXP)
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != 2 {
		t.Fatalf("quest points = %d, want 2", got)
	}
	// Open the casket.
	open := &plugins.PluginItemActionEvent{Player: p, ItemID: casketItemID, Option: "Open"}
	tq.handleItemAction(open)
	if !open.Handled || piratesHeld(p, casketItemID) ||
		p.Inventory().GetAmount(coinsItemID) != 450 ||
		!piratesHeld(p, goldRingItemID) || !piratesHeld(p, emeraldItemID) {
		t.Fatal("casket contents wrong")
	}
}

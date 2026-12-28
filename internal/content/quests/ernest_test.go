// Ernest the Chicken tests: variant matrix including
// the returning-parts combinations, start/stage lines,
// the lever/door puzzle (states, varp sync, crossing,
// inspect, ladder claim), manor/closet/bookcase/secret
// crossings, compost and fountain, and the hand-in,
// transformation scene and completion reward.
package quests

import (
	"testing"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/questrewardlamps"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestErnestVariantsStartAndStage(t *testing.T) {
	h := newHarness(t)
	e := h.rt.ernest
	p, session := newTestPlayer("erneststart")
	variant := func(npcID int) string {
		got := e.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
		if got == nil {
			return ""
		}
		return got.Page + "/" + got.Variant
	}
	if got := variant(veronicaNPCID); got != veronicaPage+"/"+veronicaPreVariant {
		t.Fatalf("veronica 0 = %q", got)
	}
	if got := variant(oddensteinNPCID); got != oddensteinPage+"/"+oddensteinStandardVar {
		t.Fatalf("oddenstein 0 = %q", got)
	}
	e.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: veronicaNPCID, Hook: ernestStartHook})
	if e.quest.GetStage(p) != 1 ||
		!session.hasMessage("You've started a new quest: <col=081190>Ernest the Chicken</col>") {
		t.Fatal("quest not started")
	}
	if got := variant(oddensteinNPCID); got != ernestPage+"/"+oddensteinStartVariant {
		t.Fatalf("oddenstein 1 = %q", got)
	}
	line := &game.NpcDialogueLineEvent{Player: p, NPCID: oddensteinNPCID,
		Text: "I'm missing the pressure gauge, a rubber tube and an oil can."}
	e.handleLine(line)
	if line.Before == nil {
		t.Fatal("stage line no Before")
	}
	line.Before()
	if e.quest.GetStage(p) != ernestStageOddenstein {
		t.Fatalf("stage = %d, want 2", e.quest.GetStage(p))
	}
	if got := variant(veronicaNPCID); got != ernestPage+"/"+veronicaFindingVariant {
		t.Fatalf("veronica 2 = %q", got)
	}
	// Returning-parts matrix.
	if got := variant(oddensteinNPCID); got != ernestPage+"/"+oddensteinBeforeVariant {
		t.Fatalf("no parts = %q", got)
	}
	p.Inventory().Adds(pressureGaugeItemID, 1)
	if got := variant(oddensteinNPCID); got != ernestPage+"/"+oddensteinGaugeVariant {
		t.Fatalf("gauge = %q", got)
	}
	p.Inventory().Adds(rubberTubeItemID, 1)
	if got := variant(oddensteinNPCID); got != ernestPage+"/"+oddensteinTubeGaugeVar {
		t.Fatalf("tube+gauge = %q", got)
	}
	p.Inventory().Adds(oilCanItemID, 1)
	if got := variant(oddensteinNPCID); got != ernestPage+"/"+ernestFinishingVariant {
		t.Fatalf("all parts = %q", got)
	}
	// Thank-you line fill-in.
	thanks := &game.NpcDialogueLineEvent{Player: p, NPCID: ernestNPCID,
		Text: "[Thank you sir/Thank you m'lady/Thank you] for helping."}
	e.handleLine(thanks)
	if thanks.Text != "Thank you, sir for helping." &&
		thanks.Text != "Thank you, m'lady for helping." {
		t.Fatalf("thanks line = %q", thanks.Text)
	}
	if lines := e.journal(p, e.quest, 3, nil); lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!" {
		t.Fatalf("complete journal = %v", lines)
	}
}

func TestErnestLeverDoorPuzzle(t *testing.T) {
	h := newHarness(t)
	e := h.rt.ernest
	p, session := newTestPlayer("ernestpuzzle")
	game.MovePlayerTo(p, game.Location{X: 3105, Y: 9766, Z: 0})

	// All levers up: every door shut.
	if states := ernestDoorStates(0); states != [9]bool{} {
		t.Fatalf("door states 0 = %v", states)
	}
	door := bkfObjectEvent(p, puzzleDoorIDs[0],
		game.Location{X: 3105, Y: 9765, Z: 0}, 0, "Open")
	e.handleObjectInteraction(door)
	if !door.Handled || !session.hasMessage("The door is locked firmly in place.") {
		t.Fatal("locked door not refused")
	}
	// Pull D, E, F down: door 1 opens.
	for _, index := range []int{3, 4, 5} {
		e.useLever(p, index)
	}
	if got := attrInt(p.GetAttribute(ernestLeversAttr)); got != 0b111000 {
		t.Fatalf("lever bits = %b", got)
	}
	if got := session.varpState[ernestLeversVarp]; got != 0b111000<<1 {
		t.Fatalf("varp 33 = %b", got)
	}
	states := ernestDoorStates(0b111000)
	if !states[0] {
		t.Fatalf("door 1 should be open: %v", states)
	}
	doorBits := 0
	for i, open := range states {
		if open {
			doorBits |= 1 << i
		}
	}
	if got := session.varpState[ernestDoorsVarp]; got != doorBits {
		t.Fatalf("varp 668 = %b, want %b", got, doorBits)
	}
	if !session.hasMessage("You pull lever F down.") ||
		!session.hasMessage("You hear a clunk.") {
		t.Fatalf("lever messages = %v", session.messages)
	}
	// Inspect (click 2) never pulls.
	inspect := bkfObjectEvent(p, puzzleLeverIDs[5][2],
		game.Location{X: 3096, Y: 9765, Z: 0}, 0, "Inspect")
	inspect.ClickType = 2
	inspect.Definition = bkfObjectDef{id: puzzleLeverIDs[5][2],
		interactions: []string{"Pull", "Inspect"}}
	e.handleObjectInteraction(inspect)
	if !session.hasMessage("The lever is down.") ||
		attrInt(p.GetAttribute(ernestLeversAttr)) != 0b111000 {
		t.Fatal("inspect pulled the lever")
	}
	// Cross the open door through its west wall edge.
	door = bkfObjectEvent(p, puzzleDoorIDs[0],
		game.Location{X: 3105, Y: 9765, Z: 0}, 0, "Open")
	e.handleObjectInteraction(door)
	if at := p.Location(); at.X != 3104 || at.Y != 9765 {
		t.Fatalf("crossed to %v, want 3104,9765", at)
	}
	// Route picks the nearer side.
	route := &plugins.ObjectRouteEvent{Player: p, ObjectID: puzzleDoorIDs[0],
		Object: game.NewGameObject(puzzleDoorIDs[0],
			game.Location{X: 3105, Y: 9765, Z: 0}, 10, 0, nil)}
	e.routePuzzleDoor(route)
	if route.Destination == nil || route.Destination.X != 3104 {
		t.Fatalf("door route = %v", route.Destination)
	}
	// Ladder claim resets the puzzle and claims the click.
	claim := &ladders.ClimbClaimEvent{Player: p, ObjectID: ladderUpID}
	e.claimPuzzleLadder(claim)
	if !claim.Handled || attrInt(p.GetAttribute(ernestLeversAttr)) != 0 {
		t.Fatal("ladder not claimed / puzzle not reset")
	}
	// Login restores varps from the attribute.
	p.SetAttribute(ernestLeversAttr, 0b000101)
	e.handleLogin(&plugins.PlayerLoginEvent{Player: p})
	if got := session.varpState[ernestLeversVarp]; got != 0b000101<<1 {
		t.Fatalf("login varp 33 = %b", got)
	}
}

func TestErnestManorCrossings(t *testing.T) {
	h := newHarness(t)
	e := h.rt.ernest
	p, session := newTestPlayer("ernestmanor")

	// Entrance from the south crosses north and slams.
	game.MovePlayerTo(p, game.Location{X: 3109, Y: 3352, Z: 0})
	ev := bkfObjectEvent(p, manorEntranceDoor5,
		game.Location{X: 3109, Y: 3353, Z: 0}, 0, "Open")
	e.handleObjectInteraction(ev)
	if !ev.Handled || p.Location().Y != 3354 ||
		!session.hasMessage("The doors slam shut behind you.") {
		t.Fatalf("entrance cross = %v handled %v", p.Location(), ev.Handled)
	}
	// From inside the entrance refuses.
	ev = bkfObjectEvent(p, manorEntranceDoor5,
		game.Location{X: 3109, Y: 3353, Z: 0}, 0, "Open")
	e.handleObjectInteraction(ev)
	if !session.hasMessage("The doors won't open. You need to find another way out.") {
		t.Fatal("entrance exit not refused")
	}
	// Closet door locked without the key, crosses with it.
	game.MovePlayerTo(p, game.Location{X: 3116, Y: 3355, Z: 0})
	closet := bkfObjectEvent(p, closetDoorID,
		game.Location{X: 3117, Y: 3355, Z: 0}, 0, "Open")
	e.handleObjectInteraction(closet)
	if !session.hasMessage("The door is locked.") {
		t.Fatal("closet not locked")
	}
	p.Inventory().Adds(ernestKeyItemID, 1)
	closet = bkfObjectEvent(p, closetDoorID,
		game.Location{X: 3117, Y: 3355, Z: 0}, 0, "Open")
	e.handleObjectInteraction(closet)
	if at := p.Location(); at.X != 3118 {
		// Crossed east into the closet alcove.
		t.Fatalf("closet cross = %v", at)
	}
	// Bookcase swings the player through.
	game.MovePlayerTo(p, game.Location{X: 3097, Y: 3355, Z: 0})
	book := bkfObjectEvent(p, bookcaseID,
		game.Location{X: 3098, Y: 3355, Z: 0}, 0, "Search")
	e.handleObjectInteraction(book)
	if !book.Handled || p.Location().X != 3099 {
		t.Fatalf("bookcase cross = %v", p.Location())
	}
	// Secret-room lever shoves out east; no-op outside.
	game.MovePlayerTo(p, game.Location{X: 3095, Y: 3355, Z: 0})
	lever := bkfObjectEvent(p, secretRoomLeverID,
		game.Location{X: 3094, Y: 3355, Z: 0}, 0, "Pull")
	e.handleObjectInteraction(lever)
	if p.Location().X != secretRoomExitX ||
		!session.hasMessage("The lever opens the secret door!") {
		t.Fatalf("secret exit = %v", p.Location())
	}
}

func TestErnestCompostAndFountain(t *testing.T) {
	h := newHarness(t)
	e := h.rt.ernest
	p, session := newTestPlayer("ernestfountain")

	// Compost without a spade, then the dig.
	compost := bkfObjectEvent(p, compostHeapID,
		game.Location{X: 3086, Y: 3360, Z: 0}, 0, "Search")
	e.handleObjectInteraction(compost)
	if !session.hasMessage("You find nothing but rotting vegetables. Perhaps a spade would help.") {
		t.Fatal("compost search message missing")
	}
	p.Inventory().Adds(spadeItemID, 1)
	compost = bkfObjectEvent(p, compostHeapID,
		game.Location{X: 3086, Y: 3360, Z: 0}, 0, "Search")
	e.handleObjectInteraction(compost)
	h.processTicks(3)
	if p.Inventory().GetAmount(ernestKeyItemID) != 1 ||
		!session.hasMessage("... and find a small key.") {
		t.Fatal("key not dug up")
	}

	// Poison the fish food, feed the fountain, take gauge.
	p.Inventory().Adds(fishFoodItemID, 1)
	p.Inventory().Adds(poisonItemID, 1)
	use := &plugins.PluginItemOnItemEvent{Player: p,
		UsedItemID: poisonItemID, UsedWithItemID: fishFoodItemID}
	e.handleItemOnItem(use)
	if !use.Handled || p.Inventory().GetAmount(poisonedFishFoodItemID) != 1 {
		t.Fatal("fish food not poisoned")
	}
	feed := &plugins.ItemOnObjectEvent{Player: p, ObjectID: fountainID,
		ItemID: poisonedFishFoodItemID}
	e.handleItemOnObject(feed)
	if !feed.Handled || attrInt(p.GetAttribute(ernestFountainAttr)) != 1 {
		t.Fatal("fountain not poisoned")
	}
	h.processTicks(5)
	if !session.hasMessage("... then die and float to the surface.") {
		t.Fatalf("piranha messages = %v", session.messages)
	}
	fountain := bkfObjectEvent(p, fountainID,
		game.Location{X: 3089, Y: 3362, Z: 0}, 0, "Search")
	e.handleObjectInteraction(fountain)
	h.processTicks(1)
	// The dialogue action takes the gauge.
	if manager := p.GetDialogueManager(); manager != nil {
		manager.Advance()
	}
	if p.Inventory().GetAmount(pressureGaugeItemID) != 1 {
		t.Fatal("gauge not taken from fountain")
	}
}

func TestErnestHandInTransformAndComplete(t *testing.T) {
	h := newHarness(t)
	e := h.rt.ernest
	p, session := newTestPlayer("ernestscene")
	e.quest.SetStage(p, ernestStageOddenstein)
	for _, id := range []int{pressureGaugeItemID, rubberTubeItemID, oilCanItemID} {
		p.Inventory().Adds(id, 1)
	}
	game.MovePlayerTo(p, game.Location{X: 3110, Y: 3366, Z: 2})
	var started []*game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		req.Handled = true
		started = append(started, req)
	}

	handin := &game.NpcDialogueActionEvent{Player: p, NPCID: oddensteinNPCID, StepID: "Y6CLr9"}
	e.handleAction(handin)
	if !handin.Handled || ernestHasAllParts(p) ||
		attrInt(p.GetAttribute(ernestHandinAttr)) != 1 {
		t.Fatal("parts not handed in")
	}
	machine := &game.NpcDialogueActionEvent{Player: p, NPCID: oddensteinNPCID, StepID: "ig6Dot"}
	e.handleAction(machine)
	if !machine.Handled || e.scenes[p] == nil {
		t.Fatal("transformation scene not started")
	}
	h.processTicks(9)
	if attrInt(p.GetAttribute(ernestTransformedAttr)) != 1 {
		t.Fatal("ernest not transformed")
	}
	if got := session.varpState[ernestVarp]; got != ernestStageComplete {
		t.Fatalf("varp 32 = %d, want 3", got)
	}
	if len(started) == 0 || started[len(started)-1].Variant != ernestFinishingVariant {
		t.Fatalf("finishing transcript = %+v", started)
	}
	// Varp value mirrors 3 while stage is still 2.
	if got := e.quest.VarpValue(ernestStageOddenstein, p); got != 3 {
		t.Fatalf("varpValue = %d, want 3", got)
	}

	done := &game.NpcDialogueActionEvent{Player: p, NPCID: ernestNPCID, StepID: ernestCompleteStepID}
	e.handleAction(done)
	if !done.Handled || !e.quest.IsComplete(p) {
		t.Fatal("quest not completed")
	}
	if got := p.Inventory().GetAmount(coinsItemID); got != ernestRewardCoins {
		t.Fatalf("coins = %d, want 300", got)
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != 4 {
		t.Fatalf("quest points = %d, want 4", got)
	}
	lamps := h.findEmitted(questrewardlamps.GiveEventName)
	if len(lamps) != 1 {
		t.Fatalf("lamp grants = %d", len(lamps))
	}
	req, ok := lamps[0].(*questrewardlamps.GiveRequest)
	if !ok || req.Lamp != "ERNEST_THE_CHICKEN" || req.Count != 1 {
		t.Fatalf("lamp request = %+v", lamps[0])
	}
	if e.scenes[p] != nil {
		t.Fatal("scene not left on completion")
	}
}

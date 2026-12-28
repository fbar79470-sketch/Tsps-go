// The Queen of Thieves tests: requirements/start, the
// variant matrix, locals/stew/Devan/Conrad/queen stage
// flow, the Hughes chest, letter hand-in and rewards,
// manhole/tent-door objects, and the lost memoir page.
package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func qotReadyPlayer(h *k132aHarness, name string) (*game.Player, *fakeSession) {
	p, sess := newTestPlayer(name)
	h.cok.quest.SetStage(p, cokStageComplete)
	p.Skills().SetMaxLevel(game.SkillThieving, qotThievingReq)
	p.Skills().SetCurrentLevel(game.SkillThieving, qotThievingReq, true)
	return p, sess
}

func TestQueenOfThievesRequirementsAndVariants(t *testing.T) {
	h := newK132aHarness(t)
	p, _ := newTestPlayer("qotreq")

	// No Client, no Thieving: start hook refuses.
	h.qot.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: qotTomasNPCID, Hook: qotStartHook})
	if got := h.qot.quest.GetStage(p); got != 0 {
		t.Fatalf("unqualified start stage = %d", got)
	}
	ask := func(stepID string) *bool {
		return h.qot.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: qotTomasNPCID},
			StepID:             stepID,
		})
	}
	if got := ask("3yrKMF"); got == nil || !*got {
		t.Fatalf("no-requirements = %v, want true", got)
	}

	h.cok.quest.SetStage(p, cokStageComplete)
	p.Skills().SetMaxLevel(game.SkillThieving, qotThievingReq)
	if got := ask("iIjtNv"); got == nil || !*got {
		t.Fatalf("has-requirements = %v, want true", got)
	}
	if got := k132aVariant(h.qot.selectVariant, p, qotTomasNPCID); got != "a-bit-of-tomas-and-lawry-talking-to-tomas" {
		t.Fatalf("tomas stage 0 = %q", got)
	}
	h.qot.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: qotTomasNPCID, Hook: qotStartHook})
	if got := h.qot.quest.GetStage(p); got != qotStageStarted {
		t.Fatalf("stage after start = %d", got)
	}
	if got := k132aVariant(h.qot.selectVariant, p, qotRobertNPCID); got != "i-ll-stew-over-it-talking-to-robert" {
		t.Fatalf("robert early = %q", got)
	}
	h.qot.quest.SetStage(p, qotStageComplete)
	if got := k132aVariant(h.qot.selectVariant, p, qotRobertNPCID); got != "" {
		t.Fatalf("robert complete = %q, want post-quest page", got)
	}
	if got := k132aVariant(h.qot.selectVariant, p, qotDevanNPCID); got != "" {
		t.Fatalf("devan complete = %q, want post-quest page", got)
	}
	// Wire mapping spot checks.
	for stage, want := range map[int]int{
		0: 0, 4: 4, 5: 6, 6: 7, 7: 8, 8: 10, 9: 11, 10: 12, 11: 13,
	} {
		if got := qotWireValue(stage, p); got != want {
			t.Fatalf("wire(%d) = %d, want %d", stage, got, want)
		}
	}
}

func TestQueenOfThievesPlaythrough(t *testing.T) {
	h := newK132aHarness(t)
	p, sess := qotReadyPlayer(h, "qotplay")
	h.qot.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: qotTomasNPCID, Hook: qotStartHook})

	// Poor-looking local names Robert.
	if !h.qot.talkPoorLooking(&plugins.NpcInteractionEvent{
		Player: p, NpcID: 6982, ClickType: 1}) {
		t.Fatal("poor-looking talk not claimed")
	}
	if got := h.qot.quest.GetStage(p); got != qotStageAskedLocals {
		t.Fatalf("stage after locals = %d", got)
	}
	if got := h.lastStart(t).Variant; got != "questioning-the-locals-talking-to-the-poor-looking-man-woman" {
		t.Fatalf("locals variant = %q", got)
	}

	// Robert's no-stew branch asks for stew.
	h.qot.handleConditionStep(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: qotRobertNPCID, StepID: "T-CKQt"})
	if got := h.qot.quest.GetStage(p); got != qotStageToldStew {
		t.Fatalf("stage after no-stew = %d", got)
	}
	// Stew hand-in consumes and advances.
	p.Inventory().Adds(qotStew2ItemID, 1)
	h.qot.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: qotRobertNPCID, StepID: qotStewGivenMsg, Kind: "message"})
	if k132aHeld(p, qotStew2ItemID) {
		t.Fatal("stew not consumed")
	}
	if got := h.qot.quest.GetStage(p); got != qotStageStewGiven {
		t.Fatalf("stage after stew = %d", got)
	}

	// Devan's directions set the Conrad task.
	h.qot.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: qotDevanNPCID,
		Text: "You'll find Conrad King south of the Piscarilius Foodhall."})
	if got := h.qot.quest.GetStage(p); got != qotStageConradTask {
		t.Fatalf("stage after devan = %d", got)
	}
	// Murder starts the kill transcript; the message kills.
	if !h.qot.murderConrad(&plugins.NpcInteractionEvent{Player: p, NpcID: qotConradNPCID}) {
		t.Fatal("murder not claimed")
	}
	if got := h.lastStart(t).Variant; got != "revelation-of-a-redhead-killing-conrad-king" {
		t.Fatalf("murder variant = %q", got)
	}
	h.qot.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: qotConradNPCID, StepID: "29NrrK", Kind: "message"})
	if got := h.qot.quest.GetStage(p); got != qotStageConradKilled {
		t.Fatalf("stage after kill = %d", got)
	}
	// Second murder refuses with the dealt-with line.
	h.qot.murderConrad(&plugins.NpcInteractionEvent{Player: p, NpcID: qotConradNPCID})
	if !sess.hasMessage("You have already dealt with Conrad King.") {
		t.Fatalf("murder refusal missing: %v", sess.messages)
	}

	// Queen impressed, then the reveal.
	h.qot.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: qotDevanNPCID, Text: "The queen is impressed."})
	if got := h.qot.quest.GetStage(p); got != qotStageQueenVis {
		t.Fatalf("stage after impressed = %d", got)
	}
	if got := k132aVariant(h.qot.selectVariant, p, qotQueenNPCID); got != "revelation-of-a-redhead-talking-to-the-queen-of-thieves" {
		t.Fatalf("queen reveal variant = %q", got)
	}
	h.qot.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: qotQueenNPCID, Text: "Now get lost."})
	if got := h.qot.quest.GetStage(p); got != qotStageQueenRevealed {
		t.Fatalf("stage after reveal = %d", got)
	}
	h.qot.syncAppearance(p)
	if sess.varbitStat[qotQueenVisibleBit] != 1 {
		t.Fatal("queen visibility varbit not set")
	}

	// Chest: picklock dress, search finds the letter.
	h.qot.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: qotChestPicklock, Location: qotChestTile})
	if got := h.qot.chestState(p); got != qotChestPicked {
		t.Fatalf("chest state = %d, want picklocked", got)
	}
	if !sess.hasMessage("You pick the lock on the chest.") {
		t.Fatal("picklock message missing")
	}
	h.qot.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: qotChestSearch, Location: qotChestTile})
	if !k132aHeld(p, qotLetterItemID) {
		t.Fatal("letter not found")
	}
	if got := h.qot.quest.GetStage(p); got != qotStageLetterFound {
		t.Fatalf("stage after letter = %d", got)
	}
	// Searching again with the letter held: empty.
	h.qot.searchChest(p)
	if !sess.hasMessage("The chest is empty.") {
		t.Fatal("empty chest message missing")
	}

	// Letter to Tomas, then Lady Shauna completes.
	if got := k132aVariant(h.qot.selectVariant, p, qotTomasNPCID); got != "bringing-down-the-law-ry-returning-to-tomas" {
		t.Fatalf("tomas letter variant = %q", got)
	}
	h.qot.handleDialogueAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: qotTomasNPCID, StepID: qotLetterTakenMsg, Kind: "message"})
	if k132aHeld(p, qotLetterItemID) {
		t.Fatal("letter not taken")
	}
	if got := h.qot.quest.GetStage(p); got != qotStageLetterGiven {
		t.Fatalf("stage after letter given = %d", got)
	}
	before := p.Skills().Experience(game.SkillThieving)
	complete := &game.NpcDialogueActionEvent{
		Player: p, NPCID: qotShaunaNPCID, StepID: qotCompleteAction}
	h.qot.handleDialogueAction(complete)
	if !complete.Handled || !h.qot.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := p.Skills().Experience(game.SkillThieving) - before; got != qotThievingXP {
		t.Fatalf("thieving xp = %d, want 2000", got)
	}
	if got := p.Inventory().GetAmount(coinsItemID); got != qotCoinsReward {
		t.Fatalf("coins = %d, want 2000", got)
	}
	if !k132aHeld(p, qotFishersFlute) {
		t.Fatal("Fisher's Flute not rewarded")
	}
	if sess.varbitStat[qotRewardVarbit] != 1 {
		t.Fatal("reward varbit not set")
	}
	if sess.varbitStat[qotStageVarbit] != 13 {
		t.Fatalf("stage varbit = %d, want 13", sess.varbitStat[qotStageVarbit])
	}
	lines := h.qot.journal(p, h.qot.quest, qotStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal tail = %v", lines)
	}
}

func TestQueenOfThievesObjectsAndLostPage(t *testing.T) {
	h := newK132aHarness(t)
	p, sess := qotReadyPlayer(h, "qotobjects")

	// Manhole open replaces with the open loc; Close swaps back.
	closed := game.NewGameObject(qotManholeClosed, qotManholeTile, 10, 0, nil)
	open := &plugins.ObjectInteractionEvent{
		Player: p, Object: closed, ObjectID: qotManholeClosed,
		Location: qotManholeTile, ClickType: 1}
	h.qot.handleObjectInteraction(open)
	if !open.Handled || len(h.objects) != 1 || h.objects[0].ID() != qotManholeOpen {
		t.Fatalf("manhole open = handled %v objects %v", open.Handled, h.objects)
	}
	openObj := game.NewGameObject(qotManholeOpen, qotManholeTile, 10, 0, nil)
	climb := &plugins.ObjectInteractionEvent{
		Player: p, Object: openObj, ObjectID: qotManholeOpen,
		Location: qotManholeTile, ClickType: 1, Option: "climb-down"}
	h.qot.handleObjectInteraction(climb)
	if climb.Handled {
		t.Fatal("climb-down claimed; Ladders owns it")
	}
	closeEv := &plugins.ObjectInteractionEvent{
		Player: p, Object: openObj, ObjectID: qotManholeOpen,
		Location: qotManholeTile, ClickType: 2, Option: "close"}
	h.qot.handleObjectInteraction(closeEv)
	if !closeEv.Handled || h.objects[len(h.objects)-1].ID() != qotManholeClosed {
		t.Fatal("manhole close did not swap back")
	}

	// Tent doorway drops the player on the far side.
	p.SetLocation(game.Location{X: 1765, Y: 10148, Z: 0})
	h.qot.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: qotTentDoorID,
		Location: game.Location{X: 1765, Y: 10149, Z: 0}})
	if got := p.Location().Y; got != 10151 {
		t.Fatalf("tent door landing y = %d, want 10151", got)
	}

	// Lost memoir page: variant + line reclaim.
	h.qot.quest.SetStage(p, qotStageComplete)
	choice := h.qot.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: qotShaunaNPCID})
	if choice == nil || choice.Page != "Lady Shauna Piscarilius" ||
		choice.Variant != "if-the-player-lost-the-memoir-page-before-using-it-on-the-memoir" {
		t.Fatalf("lost page variant = %+v", choice)
	}
	line := &game.NpcDialogueLineEvent{Player: p, NPCID: qotShaunaNPCID, Text: qotMemoirLine}
	h.qot.handleDialogueLine(line)
	if line.After == nil {
		t.Fatal("memoir line has no After")
	}
	line.After()
	if !k132aHeld(p, qotFishersFlute) {
		t.Fatal("memoir page not reclaimed")
	}
	// Page added to the memoir: no longer lost.
	p.Inventory().DeleteNumber(qotFishersFlute, 1)
	sess.SendVarbit(qotMemoirPageAdded, 1)
	if h.qot.lostMemoirPage(p) {
		t.Fatal("page still lost after memoir add")
	}
	if got := k132aVariant(h.qot.selectVariant, p, qotShaunaNPCID); got != "" {
		t.Fatalf("shauna standard = %q, want none", got)
	}
}

// X Marks the Spot tests: the Veos variant matrix and
// condition answers, transcript blank filling, the
// no-space retake, the four digs through hand-in and
// completion with rewards, the orb read, the lamp rub,
// clue-box settle/recovery, and login/logout state.
package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func xMarksVariant(x *xMarks, p *game.Player) *plugins.NpcDialogueVariantChoice {
	return x.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: veosNPCID})
}

func TestXMarksVariantMatrixAndConditions(t *testing.T) {
	h := newHarness(t)
	x := h.rt.xMarks
	p, sess := newTestPlayer("xmarksvariant")

	if got := xMarksVariant(x, p); got == nil || got.Variant != xMarksVariantNotVisited {
		t.Fatalf("stage 0 = %+v", got)
	}
	sess.SendVarbit(xMarksZeahVisitedVarbit, 1)
	if got := xMarksVariant(x, p); got == nil || got.Variant != xMarksVariantVisited {
		t.Fatalf("stage 0 visited = %+v", got)
	}
	// A full-pack turn-away remembers the retake.
	x.handleCondition(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: veosNPCID, StepID: "eWfCON"})
	if got := xMarksVariant(x, p); got == nil || got.Variant != xMarksVariantRetake {
		t.Fatalf("awaiting = %+v", got)
	}
	p.SetAttribute(xMarksAwaitingScrollAttr, 0)

	x.quest.SetStage(p, xMarksStageFirst)
	if got := xMarksVariant(x, p); got == nil || got.Variant != xMarksVariantLostItem {
		t.Fatalf("stage 1 no scroll = %+v", got)
	}
	p.Inventory().Adds(treasureScroll1ID, 1)
	if got := xMarksVariant(x, p); got == nil ||
		got.Variant != xMarksClueVariantByStage[xMarksStageFirst] {
		t.Fatalf("stage 1 = %+v", got)
	}
	x.quest.SetStage(p, xMarksStageCasket)
	if got := xMarksVariant(x, p); got == nil ||
		got.Variant != xMarksClueVariantByStage[xMarksStageFourth] {
		t.Fatalf("casket lost = %+v", got)
	}
	p.Inventory().Adds(ancientCasketID, 1)
	if got := xMarksVariant(x, p); got == nil || got.Page != xMarksPage ||
		got.Variant != xMarksVariantFinishing {
		t.Fatalf("casket held = %+v", got)
	}
	x.quest.SetStage(p, xMarksStageComplete)
	if got := xMarksVariant(x, p); got == nil || got.Variant != xMarksVariantPostQuest {
		t.Fatalf("complete = %+v", got)
	}
	if got := x.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: 999}); got != nil {
		t.Fatalf("stranger = %+v, want nil", got)
	}

	ask := func(text string, npc *game.NPC) *bool {
		return x.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NPC: npc, NpcID: veosNPCID},
			Text:               text,
		})
	}
	if got := ask("If the player has a free inventory space:", nil); got == nil || !*got {
		t.Fatalf("free space = %v", got)
	}
	if got := ask("If the player does not have any free inventory space:", nil); got == nil || *got {
		t.Fatalf("no free space = %v, want false", got)
	}
	lumbridgeVeos := game.NewNPC(veosNPCID, game.Location{X: 3222, Y: 3218})
	sarimVeos := game.NewNPC(veosNPCID, game.Location{X: 3054, Y: 3245})
	if got := ask("If the player talks to Veos in Lumbridge:", lumbridgeVeos); got == nil || !*got {
		t.Fatalf("lumbridge = %v", got)
	}
	if got := ask("If the player talks to Veos in Port Sarim:", lumbridgeVeos); got == nil || *got {
		t.Fatalf("sarim at lumbridge = %v, want false", got)
	}
	if got := ask("If the player talks to Veos in Port Sarim:", sarimVeos); got == nil || !*got {
		t.Fatalf("sarim = %v", got)
	}
	if got := ask("If the player talks to Veos in Lumbridge:", nil); got != nil {
		t.Fatalf("lumbridge no npc = %v, want nil", *got)
	}
	// The harness world is members.
	if got := ask("On a free-to-play world:", nil); got == nil || *got {
		t.Fatalf("f2p = %v, want false", got)
	}
	if got := ask("On a members' world:", nil); got == nil || !*got {
		t.Fatalf("members = %v", got)
	}
	if got := ask("unrelated prose", nil); got != nil {
		t.Fatalf("unrelated = %v, want nil", *got)
	}

	lines := x.journal(p, x.quest, xMarksStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal tail = %v", lines)
	}
	if got := x.wireStage(xMarksStageComplete, p); got != 8 {
		t.Fatalf("wire complete = %d, want 8", got)
	}
}

func TestXMarksLineBlanksAndStart(t *testing.T) {
	h := newHarness(t)
	x := h.rt.xMarks
	p, sess := newTestPlayer("xmarksline")

	accepted := &game.NpcDialogueLineEvent{
		Player: p, NPCID: veosNPCID, Text: "Sounds good, what should I do?"}
	x.handleLine(accepted)
	if accepted.Before == nil {
		t.Fatal("accepted line has no Before")
	}
	accepted.Before()
	if attrInt(p.GetAttribute(xMarksAcceptedAttr)) != 1 {
		t.Fatal("accepted attribute not set")
	}
	if got := sess.varbitStat[xMarksVarbitID]; got != 1 {
		t.Fatalf("varbit 8063 = %d, want 1", got)
	}
	if !sess.hasMessage("You've started a new quest: <col=081190>X Marks the Spot</col>") {
		t.Fatalf("start message missing: %v", sess.messages)
	}
	if got := x.wireStage(0, p); got != 1 {
		t.Fatalf("wire accepted = %d, want 1", got)
	}

	take := &game.NpcDialogueLineEvent{
		Player: p, NPCID: veosNPCID, Text: "Take this scroll. [player name]"}
	x.handleLine(take)
	if take.Before == nil {
		t.Fatal("take line has no Before")
	}
	take.Before()
	if got := x.quest.GetStage(p); got != xMarksStageFirst {
		t.Fatalf("stage = %d, want 1", got)
	}
	if !xMarksHeld(p, treasureScroll1ID) {
		t.Fatal("scroll not given")
	}
	if !strings.Contains(take.Text, p.GetDisplayName()) {
		t.Fatalf("player name blank not filled: %q", take.Text)
	}
	if got := sess.varbitStat[xMarksVarbitID]; got != 2 {
		t.Fatalf("varbit 8063 = %d, want 2", got)
	}
	if got := sess.varbitStat[xMarksLumbridgeVisibility]; got != 2 {
		t.Fatalf("lumbridge visibility = %d, want 2", got)
	}
	if got := sess.varbitStat[xMarksSarimVisibility]; got != 3 {
		t.Fatalf("sarim visibility = %d, want 3", got)
	}

	// [scroll/orb] reads orb only on the orb stage.
	x.quest.SetStage(p, xMarksStageThird)
	blank := &game.NpcDialogueLineEvent{
		Player: p, NPCID: veosNPCID, Text: "You lost the [scroll/orb]?"}
	x.handleLine(blank)
	if blank.Text != "You lost the orb?" {
		t.Fatalf("orb blank = %q", blank.Text)
	}
	spade := &game.NpcDialogueLineEvent{
		Player: p, NPCID: veosNPCID, Text: "You'll probably want a spade"}
	x.handleLine(spade)
	if !strings.Contains(spade.Text, "Check the general store") {
		t.Fatalf("spade line = %q", spade.Text)
	}
}

func TestXMarksDigChainCompleteAndRewards(t *testing.T) {
	h := newHarness(t)
	x := h.rt.xMarks
	p, sess := newTestPlayer("xmarksdig")
	var started []*game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		started = append(started, req)
		req.Handled = true
	}

	x.giveStartScroll(p)
	p.Inventory().Adds(spadeItemID, 1)
	dig := func() *plugins.CanUseItemEvent {
		event := &plugins.CanUseItemEvent{Player: p, ItemID: spadeItemID, Option: "Dig"}
		x.claimDig(event)
		return event
	}
	// Off the spot the dig falls through.
	p.SetLocation(game.Location{X: 3200, Y: 3200})
	if event := dig(); event.Allow != nil {
		t.Fatal("off-spot dig claimed")
	}
	for stage := xMarksStageFirst; stage <= xMarksStageFourth; stage++ {
		spot := xMarksDigSpots[stage]
		p.SetLocation(spot)
		event := dig()
		if event.Allow == nil || *event.Allow {
			t.Fatalf("stage %d dig not claimed", stage)
		}
		if stage < xMarksStageFourth {
			if got := x.quest.GetStage(p); got != stage+1 {
				t.Fatalf("stage after dig %d = %d", stage, got)
			}
			if !xMarksHeld(p, xMarksClueItemByStage[stage+1]) {
				t.Fatalf("next clue item missing after stage %d", stage)
			}
		}
	}
	if got := x.quest.GetStage(p); got != xMarksStageCasket {
		t.Fatalf("stage = %d, want casket", got)
	}
	if !xMarksHeld(p, ancientCasketID) {
		t.Fatal("casket not dug up")
	}
	if len(started) != 1 || started[0].Variant != xMarksVariantLastDig {
		t.Fatalf("last-dig transcript = %+v", started)
	}
	if got := sess.varbitStat[xMarksLumbridgeVisibility]; got != 0 {
		t.Fatalf("lumbridge visibility = %d, want 0", got)
	}

	// Opening the casket is refused with Veos's line.
	if !x.handleOpenCasket(&plugins.PluginItemActionEvent{Player: p, ItemID: ancientCasketID}) {
		t.Fatal("casket open not claimed")
	}
	if len(started) != 2 || started[1].Variant != xMarksVariantCasketRefus {
		t.Fatalf("casket refusal = %+v", started)
	}

	// Hand in, then complete.
	handIn := &game.NpcDialogueActionEvent{
		Player: p, NPCID: veosNPCID, StepID: xMarksHandInCasketMessageID}
	x.handleAction(handIn)
	if xMarksHeld(p, ancientCasketID) || attrInt(p.GetAttribute(xMarksHandedCasketAttr)) != 1 {
		t.Fatal("casket hand-in failed")
	}
	if got := x.wireStage(xMarksStageCasket, p); got != 7 {
		t.Fatalf("wire handed = %d, want 7", got)
	}
	// A resume talk claims and slices the finishing tail.
	if !x.handleVeosTalk(&plugins.NpcInteractionEvent{
		Player: p, NpcID: veosNPCID, ClickType: 1,
		Location: game.Location{X: 3054, Y: 3245}}) {
		t.Fatal("resume talk not claimed")
	}
	if len(started) != 3 || started[2].Variant != xMarksVariantFinishing ||
		started[2].VariantPage != xMarksPage {
		t.Fatalf("resume transcript = %+v", started)
	}

	complete := &game.NpcDialogueActionEvent{
		Player: p, NPCID: veosNPCID, StepID: xMarksCompleteActionID}
	x.handleAction(complete)
	if !complete.Handled || !complete.End {
		t.Fatal("complete action not handled/ended")
	}
	if got := x.quest.GetStage(p); got != xMarksStageComplete {
		t.Fatalf("stage = %d, want complete", got)
	}
	if got := p.Inventory().GetAmount(coinsItemID); got != xMarksCoinReward {
		t.Fatalf("coins = %d, want 200", got)
	}
	if !xMarksHeld(p, xMarksLampID) {
		t.Fatal("lamp not rewarded")
	}
	if !xMarksHeld(p, beginnerScrollBoxID) {
		t.Fatal("clue box not rewarded")
	}
	if got := x.clueBoxState(p); got != xMarksClueBoxClaimed {
		t.Fatalf("clue box state = %d, want claimed", got)
	}
	if sess.varbitStat[xMarksCoinRewardVarbit] != 1 ||
		sess.varbitStat[xMarksClueRewardVarbit] != 1 {
		t.Fatalf("reward varbits = %v", sess.varbitStat)
	}
	if got := sess.varbitStat[xMarksSarimVisibility]; got != 1 {
		t.Fatalf("sarim visibility = %d, want 1", got)
	}

	// The scroll close plays the finishing tail once.
	x.completedScrollClosed(&game.InterfaceClosedEvent{Player: p, InterfaceID: 153})
	if len(started) != 4 || started[3].NPCID != veosPostQuestNPCID {
		t.Fatalf("scroll tail = %+v", started)
	}
	x.completedScrollClosed(&game.InterfaceClosedEvent{Player: p, InterfaceID: 153})
	if len(started) != 4 {
		t.Fatal("scroll tail replayed")
	}
}

func TestXMarksScrollsOrbAndLamp(t *testing.T) {
	h := newHarness(t)
	x := h.rt.xMarks
	p, sess := newTestPlayer("xmarksorb")
	p.Inventory().Adds(treasureScroll1ID, 1)
	p.Inventory().Adds(treasureScroll2ID, 1)
	p.Inventory().Adds(treasureScroll3ID, 1)
	p.Inventory().Adds(mysteriousOrbID, 1)

	if !x.handleReadScroll(&plugins.PluginItemActionEvent{Player: p, ItemID: treasureScroll1ID}) {
		t.Fatal("scroll 1 read not claimed")
	}
	if text, ok := sess.stringAt((xMarksClueTextInterface << 16) | 2); !ok || text != xMarksFirstClueText {
		t.Fatalf("clue text = %q", text)
	}
	if !x.handleReadScroll(&plugins.PluginItemActionEvent{Player: p, ItemID: treasureScroll2ID}) {
		t.Fatal("scroll 2 read not claimed")
	}
	foundMap := false
	for _, id := range sess.interfaces {
		if id == xMarksMapInterface {
			foundMap = true
		}
	}
	if !foundMap {
		t.Fatalf("map interface not sent: %v", sess.interfaces)
	}
	x.closeMap(&plugins.InterfaceActionClickEvent{Player: p})
	if sess.removals != 1 {
		t.Fatalf("removals = %d, want 1", sess.removals)
	}
	if !x.handleReadScroll(&plugins.PluginItemActionEvent{Player: p, ItemID: treasureScroll3ID}) {
		t.Fatal("scroll 3 read not claimed")
	}
	last := ""
	for _, send := range sess.strings {
		if send.uid == (xMarksClueTextInterface<<16)|2 {
			last = send.text
		}
	}
	if !strings.Contains(last, xMarksCipherText) {
		t.Fatalf("cipher text = %q", last)
	}

	// Orb: first feel has no comparison; moving closer warms.
	target := xMarksDigSpots[xMarksStageThird]
	p.SetLocation(game.Location{X: target.X + 100, Y: target.Y})
	if !x.feelOrb(&plugins.PluginItemActionEvent{Player: p, ItemID: mysteriousOrbID}) {
		t.Fatal("orb feel not claimed")
	}
	if !sess.hasMessage("The orb is cold.") {
		t.Fatalf("orb message = %v", sess.messages)
	}
	p.SetLocation(game.Location{X: target.X + 10, Y: target.Y})
	x.feelOrb(&plugins.PluginItemActionEvent{Player: p, ItemID: mysteriousOrbID})
	if !sess.hasMessage("The orb is very hot, and warmer than last time.") {
		t.Fatalf("orb message 2 = %v", sess.messages)
	}
	if len(sess.clientScripts) != 2 || sess.clientScripts[1].id != xMarksHotColdScript {
		t.Fatalf("hot/cold scripts = %+v", sess.clientScripts)
	}
	if got := sess.varbitStat[xMarksPrevDistanceVarbit]; got != 10 {
		t.Fatalf("prev distance varbit = %d, want 10", got)
	}

	// Lamp rub through xpreward:open, captured off the hub.
	p.Inventory().Adds(xMarksLampID, 1)
	slot := p.Inventory().GetSlotForItemID(xMarksLampID)
	if !x.handleLampRub(&plugins.PluginItemActionEvent{
		Player: p, ItemID: xMarksLampID, Slot: slot}) {
		t.Fatal("lamp rub not claimed")
	}
	opens := h.findEmitted("xpreward:open")
	if len(opens) != 1 {
		t.Fatalf("xpreward opens = %d, want 1", len(opens))
	}
	open, _ := opens[0].(*xpreward.OpenRequest)
	if open == nil || open.Title != "Choose the stat you wish to be advanced!" {
		t.Fatalf("xpreward open = %+v", open)
	}
	before := p.Skills().Experience(game.SkillAttack)
	text := open.OnConfirm(game.SkillAttack, "Attack")
	if text == nil || !strings.Contains(*text, "awarded 300 Attack experience") {
		t.Fatalf("lamp grant text = %v", text)
	}
	if got := p.Skills().Experience(game.SkillAttack); got != before+xMarksLampXP {
		t.Fatalf("attack xp = %d, want %d", got, before+xMarksLampXP)
	}
	if xMarksHeld(p, xMarksLampID) {
		t.Fatal("lamp not consumed")
	}
	if attrInt(p.GetAttribute(xMarksLampUsedAttr)) != 1 ||
		sess.varbitStat[xMarksLampRewardVarbit] != 1 {
		t.Fatal("lamp used state not set")
	}
	// A used lamp never rubs again.
	p.Inventory().Adds(xMarksLampID, 1)
	if x.handleLampRub(&plugins.PluginItemActionEvent{
		Player: p, ItemID: xMarksLampID,
		Slot: p.Inventory().GetSlotForItemID(xMarksLampID)}) {
		t.Fatal("used lamp rubbed again")
	}
}

func TestXMarksClueBoxPendingAndLoginRecovery(t *testing.T) {
	h := newHarness(t)
	x := h.rt.xMarks
	p, sess := newTestPlayer("xmarksbox")
	x.quest.SetStage(p, xMarksStageCasket)
	p.SetAttribute(xMarksHandedCasketAttr, 1)

	// Full pack at completion: the box pends, the lamp
	// and coins force-add around it.
	for p.Inventory().GetFreeSlots() > 0 {
		p.Inventory().Adds(treasureScroll1ID, 1)
	}
	x.quest.Complete(p, CompleteOptions{})
	if got := x.clueBoxState(p); got != xMarksClueBoxPending {
		t.Fatalf("clue box state = %d, want pending", got)
	}
	if xMarksHeld(p, beginnerScrollBoxID) {
		t.Fatal("box granted into a full pack")
	}

	// Login restores the reward flags.
	sess.varbitStat = map[int]int{}
	x.handleLogin(&plugins.PlayerLoginEvent{Player: p})
	if sess.varbitStat[xMarksCoinRewardVarbit] != 1 {
		t.Fatalf("coin varbit after login = %v", sess.varbitStat)
	}
	if got := sess.varbitStat[xMarksClueRewardVarbit]; got != 0 {
		t.Fatalf("clue varbit pending = %d, want 0", got)
	}
	if got := sess.varbitStat[xMarksSarimVisibility]; got != 1 {
		t.Fatalf("sarim visibility = %d, want 1", got)
	}

	// Free a slot; the Port Sarim talk settles the box
	// without claiming the dialogue.
	p.Inventory().DeleteNumber(treasureScroll1ID, 28)
	if x.handleVeosTalk(&plugins.NpcInteractionEvent{
		Player: p, NpcID: veosPostQuestNPCID, ClickType: 1,
		Location: game.Location{X: 3054, Y: 3245}}) {
		t.Fatal("recovery talk claimed the dialogue")
	}
	if !xMarksHeld(p, beginnerScrollBoxID) {
		t.Fatal("pending box not settled")
	}
	if got := x.clueBoxState(p); got != xMarksClueBoxClaimed {
		t.Fatalf("clue box state = %d, want claimed", got)
	}

	// A stateless completed save reads claimed at login.
	p2, sess2 := newTestPlayer("xmarkslegacy")
	x.quest.SetStage(p2, xMarksStageComplete)
	x.handleLogin(&plugins.PlayerLoginEvent{Player: p2})
	if got := x.clueBoxState(p2); got != xMarksClueBoxClaimed {
		t.Fatalf("legacy clue box state = %d, want claimed", got)
	}
	if sess2.varbitStat[xMarksClueRewardVarbit] != 1 {
		t.Fatalf("legacy clue varbit = %v", sess2.varbitStat)
	}

	// Logout clears the transient maps.
	x.endings[p] = true
	x.lampPending[p] = &xMarksLampRequest{}
	x.handleLogout(&plugins.PlayerLogoutEvent{Player: p})
	if x.endings[p] || x.lampPending[p] != nil {
		t.Fatal("logout did not clear transient state")
	}
}

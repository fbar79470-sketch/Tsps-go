// The Restless Ghost tests: the variant matrix and
// Urhney conditions, start and amulet hand-out, the
// coffin open/search/close and private ghost, the skull
// altar and skeleton, the drop-destroy policy prompt,
// putting the skull in with the release scene end to
// end, and login/logout recovery.
package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func restlessVariant(g *restlessGhost, p *game.Player, npcID int) *plugins.NpcDialogueVariantChoice {
	return g.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
}

func TestRestlessVariantMatrixAndConditions(t *testing.T) {
	h := newHarness(t)
	g := h.rt.restlessGhost
	p, _ := newTestPlayer("restlessvariant")

	if got := restlessVariant(g, p, fatherAereckNPCID); got == nil ||
		got.Variant != "starting-out" {
		t.Fatalf("aereck 0 = %+v", got)
	}
	if got := restlessVariant(g, p, fatherUrhneyNPCID); got == nil ||
		got.Page != "Father Urhney" || got.Variant != "before-the-restless-ghost" {
		t.Fatalf("urhney 0 = %+v", got)
	}
	if got := restlessVariant(g, p, restlessGhostNPCID); got == nil ||
		got.Page != "Restless ghost" {
		t.Fatalf("ghost 0 = %+v", got)
	}
	g.quest.SetStage(p, restlessStageStarted)
	if got := restlessVariant(g, p, fatherUrhneyNPCID); got == nil ||
		got.Variant != "talking-to-father-urhney" {
		t.Fatalf("urhney 1 = %+v", got)
	}
	if got := restlessVariant(g, p, restlessGhostNPCID); got == nil ||
		got.Variant != "talking-to-the-restless-ghost-without-wearing-the-amulet-of-ghostspeak" {
		t.Fatalf("ghost no amulet = %+v", got)
	}
	g.quest.SetStage(p, restlessStageSpokenUrhney)
	p.Equipment().Set(game.AmuletSlot, game.NewItem(ghostspeakAmuletID, 1))
	if got := restlessVariant(g, p, restlessGhostNPCID); got == nil ||
		got.Variant != "talking-to-the-restless-ghost-while-wearing-the-amulet-of-ghostspeak" {
		t.Fatalf("ghost amulet = %+v", got)
	}
	g.quest.SetStage(p, restlessStageSpokenGhost)
	if got := restlessVariant(g, p, fatherAereckNPCID); got == nil ||
		got.Variant != "talking-to-the-restless-ghost-talking-to-father-aereck" {
		t.Fatalf("aereck 3 = %+v", got)
	}
	g.quest.SetStage(p, restlessStageComplete)
	if got := restlessVariant(g, p, fatherAereckNPCID); got == nil ||
		got.Page != "Father Aereck" {
		t.Fatalf("aereck complete = %+v", got)
	}
	if got := restlessVariant(g, p, fatherUrhneyNPCID); got == nil ||
		got.Variant != "after-the-restless-ghost" {
		t.Fatalf("urhney complete = %+v", got)
	}

	ask := func(text string) *bool {
		return g.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: fatherUrhneyNPCID},
			Text:               text,
		})
	}
	if got := ask("If the player currently has it in their inventory:"); got == nil || !*got {
		t.Fatalf("owns amulet = %v", got)
	}
	if got := ask("If it is stored in a bank:"); got == nil || *got {
		t.Fatalf("banked = %v, want false", got)
	}
	if got := ask("If the player has inventory space:"); got == nil || !*got {
		t.Fatalf("space = %v", got)
	}
	if got := ask("unrelated"); got != nil {
		t.Fatalf("unrelated = %v, want nil", *got)
	}

	lines := g.journal(p, g.quest, restlessStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal tail = %v", lines)
	}
}

func TestRestlessStartAmuletAndGhostTalk(t *testing.T) {
	h := newHarness(t)
	g := h.rt.restlessGhost
	p, sess := newTestPlayer("restlessstart")

	menu := &game.NpcDialogueMenuEvent{
		Player: p, NPCID: fatherAereckNPCID,
		Prompt: "Start The Restless Ghost quest?"}
	g.warnBeforeStart(menu)
	if !strings.Contains(menu.Warning, "recommended level of 10") {
		t.Fatalf("menu warning = %q", menu.Warning)
	}
	g.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: fatherAereckNPCID, Hook: restlessStartHook})
	if got := g.quest.GetStage(p); got != restlessStageStarted {
		t.Fatalf("stage = %d, want 1", got)
	}

	// Urhney hands the amulet and advances the stage.
	event := &game.NpcDialogueActionEvent{
		Player: p, NPCID: fatherUrhneyNPCID, StepID: urhneyGiveAmuletMessageID}
	g.handleAction(event)
	if !event.Handled || event.Box == nil ||
		len(event.Box.Items) != 1 || event.Box.Items[0] != ghostspeakAmuletID {
		t.Fatalf("amulet action = %+v", event)
	}
	if got := g.quest.GetStage(p); got != restlessStageSpokenUrhney {
		t.Fatalf("stage = %d, want 2", got)
	}
	if p.Inventory().GetAmount(ghostspeakAmuletID) != 1 {
		t.Fatal("amulet not given")
	}
	// A second hand-out is refused while owned.
	event2 := &game.NpcDialogueActionEvent{
		Player: p, NPCID: fatherUrhneyNPCID, StepID: "TkNeQZ"}
	g.handleAction(event2)
	if event2.Box != nil || p.Inventory().GetAmount(ghostspeakAmuletID) != 1 {
		t.Fatal("second amulet given")
	}
	_ = sess

	// The ghost's relief line advances to spoken-ghost.
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: restlessGhostNPCID,
		Text: "Ooh, thank you. That would be such a great relief!"}
	g.handleDialogueLine(line)
	if line.After == nil {
		t.Fatal("ghost line has no After")
	}
	line.After()
	if got := g.quest.GetStage(p); got != restlessStageSpokenGhost {
		t.Fatalf("stage = %d, want 3", got)
	}
}

func restlessCoffinObject(id int) *game.GameObject {
	return game.NewGameObject(id, game.Location{X: 3249, Y: 3192, Z: 0}, 10, 1, nil)
}

func TestRestlessCoffinAndAltar(t *testing.T) {
	h := newHarness(t)
	g := h.rt.restlessGhost
	p, sess := newTestPlayer("restlesscoffin")
	g.quest.SetStage(p, restlessStageSpokenGhost)

	// Open: message, block, loc swap at tick 2, ghost at 4.
	if !g.openCoffin(&plugins.ObjectInteractionEvent{
		Player: p, Object: restlessCoffinObject(coffinClosedObjectID),
		ObjectID: coffinClosedObjectID, Option: "Open"}) {
		t.Fatal("coffin open not claimed")
	}
	if !sess.hasMessage("You open the coffin.") {
		t.Fatalf("open message missing: %v", sess.messages)
	}
	h.processTicks(2)
	foundOpen := false
	for _, object := range h.objects {
		if object.ID() == coffinOpenObjectID {
			foundOpen = true
		}
	}
	if !foundOpen {
		t.Fatalf("open coffin not registered: %v", h.objects)
	}
	h.processTicks(2)
	if g.ghostByPlayer[p] == nil {
		t.Fatal("ghost did not rise")
	}
	if len(h.spawned) != 1 || h.spawned[0].ID != restlessGhostNPCID {
		t.Fatalf("spawned = %v", h.spawned)
	}
	// Search keeps the same ghost; close swaps back.
	if !g.searchOpenCoffin(&plugins.ObjectInteractionEvent{
		Player: p, Object: restlessCoffinObject(coffinOpenObjectID),
		ObjectID: coffinOpenObjectID, Option: "Search"}) {
		t.Fatal("coffin search not claimed")
	}
	if len(h.spawned) != 1 {
		t.Fatal("second ghost spawned")
	}
	if !g.closeCoffin(&plugins.ObjectInteractionEvent{
		Player: p, Object: restlessCoffinObject(coffinOpenObjectID),
		ObjectID: coffinOpenObjectID, Option: "Close"}) {
		t.Fatal("coffin close not claimed")
	}

	// Altar: skull, stage, varbits, skeleton wakes.
	if !g.takeSkullFromAltar(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: skullAltarObjectID, Option: "Search"}) {
		t.Fatal("altar not claimed")
	}
	if p.Inventory().GetAmount(ghostsSkullID) != 1 {
		t.Fatal("skull not taken")
	}
	if got := g.quest.GetStage(p); got != restlessStageObtainedSkull {
		t.Fatalf("stage = %d, want 4", got)
	}
	if sess.varbitStat[restlessSkullTakenVarbit] != 1 ||
		sess.varbitStat[restlessSkeletonHiddenVarbit] != 1 {
		t.Fatalf("altar varbits = %v", sess.varbitStat)
	}
	if g.skeleton == nil || g.skeleton.ID != skeletonNPCID {
		t.Fatalf("skeleton = %v", g.skeleton)
	}
	if !sess.hasMessage("The skeleton in the corner suddenly comes to life!") {
		t.Fatalf("skeleton message missing: %v", sess.messages)
	}
	// Inspect claims; giving to the ghost refuses.
	if !g.inspectSkull(&plugins.PluginItemActionEvent{Player: p, ItemID: ghostsSkullID}) {
		t.Fatal("inspect not claimed")
	}
	give := &plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: restlessGhostNPCID, ItemID: ghostsSkullID}
	g.giveSkullToGhost(give)
	if !give.Handled ||
		!sess.hasMessage("I can't give it to him. It goes right through him.") {
		t.Fatal("give-to-ghost not refused")
	}

	// Logout drops the ghost.
	g.handleLogout(&plugins.PlayerLogoutEvent{Player: p})
	if g.ghostByPlayer[p] != nil {
		t.Fatal("ghost kept after logout")
	}
}

func TestRestlessDropPolicyPrompt(t *testing.T) {
	h := newHarness(t)
	g := h.rt.restlessGhost
	p, sess := newTestPlayer("restlessdrop")
	g.quest.SetStage(p, restlessStageObtainedSkull)
	p.Inventory().Adds(ghostsSkullID, 1)

	event := &plugins.ItemDropEvent{Player: p, ItemID: ghostsSkullID, Slot: 0}
	g.dropSkull(event)
	if !event.Handled {
		t.Fatal("drop not claimed by policy")
	}
	// Advance past the statement into the prompt action.
	manager := p.GetDialogueManager()
	manager.Advance()
	title, options, pending := h.prompts.GetPending(p)
	if !pending || title != "Are you sure you want to drop the skull?" ||
		len(options) != 2 || options[0] != "Yes." {
		t.Fatalf("prompt = %q %v %v", title, options, pending)
	}
	// Yes destroys the skull and clears the varbit.
	if !h.prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 1, 219) {
		t.Fatal("prompt Yes not handled")
	}
	if p.Inventory().GetAmount(ghostsSkullID) != 0 {
		t.Fatal("skull not destroyed")
	}
	if got, ok := sess.varbitStat[restlessSkullTakenVarbit]; !ok || got != 0 {
		t.Fatalf("skull varbit = %d, want 0", got)
	}
}

func TestRestlessReleaseSceneAndComplete(t *testing.T) {
	h := newHarness(t)
	g := h.rt.restlessGhost
	p, sess := newTestPlayer("restlessrelease")
	g.quest.SetStage(p, restlessStageObtainedSkull)
	p.Inventory().Adds(ghostsSkullID, 1)
	p.SetLocation(game.Location{X: 3248, Y: 3193, Z: 0})
	g.ensureGhost(p)

	// Closed coffin refuses first.
	closed := &plugins.ItemOnObjectEvent{
		Player: p, Object: restlessCoffinObject(coffinClosedObjectID),
		ObjectID: coffinClosedObjectID, ItemID: ghostsSkullID}
	g.putSkullInCoffin(closed)
	if !closed.Handled || p.Inventory().GetAmount(ghostsSkullID) != 1 {
		t.Fatal("closed coffin took the skull")
	}

	event := &plugins.ItemOnObjectEvent{
		Player: p, Object: restlessCoffinObject(coffinOpenObjectID),
		ObjectID: coffinOpenObjectID, ItemID: ghostsSkullID}
	g.putSkullInCoffin(event)
	if !event.Handled || p.Inventory().GetAmount(ghostsSkullID) != 0 {
		t.Fatal("skull not put in")
	}
	if attrInt(p.GetAttribute(restlessFinishAttr)) != 1 {
		t.Fatal("finish attribute not set")
	}
	if sess.varpState[restlessGhostVarp] != restlessStageComplete {
		t.Fatalf("varp = %d, want 5", sess.varpState[restlessGhostVarp])
	}
	if g.ghostByPlayer[p] != nil {
		t.Fatal("coffin ghost not removed")
	}

	// Scene opens a tick later inside the instance copy.
	h.processTicks(1)
	scene := g.scenes[p]
	if scene == nil {
		t.Fatal("release scene not open")
	}
	if !scene.tia.Contains(p.Location()) {
		t.Fatalf("player not in instance: %v", p.Location())
	}
	if sess.varbitStat[restlessMinimapVarbit] != 2 ||
		sess.varbitStat[restlessCutsceneVarbit] != 1 {
		t.Fatalf("scene varbits = %v", sess.varbitStat)
	}
	if len(sess.cameraShakes) != 5 {
		t.Fatalf("camera shakes = %d, want 5", len(sess.cameraShakes))
	}

	// Tick 2: ghost actor, chathead, camera.
	h.processTicks(2)
	if scene.ghost == nil {
		t.Fatal("scene ghost not spawned")
	}
	if len(sess.chatboxIfaces) == 0 || sess.chatboxIfaces[len(sess.chatboxIfaces)-1] != 231 {
		t.Fatalf("chatbox = %v", sess.chatboxIfaces)
	}
	if len(sess.npcHeads) != 1 || sess.npcHeads[0].npcID != restlessGhostNPCID {
		t.Fatalf("npc heads = %v", sess.npcHeads)
	}
	if text, ok := sess.stringAt((231 << 16) | 6); !ok ||
		text != "Release! Thank you stranger.." {
		t.Fatalf("ghost line = %q", text)
	}

	// Flights at 10/12/14, leave at 19, complete at +3.
	h.processTicks(12) // scene ticks 3..14
	if len(sess.projectiles) != 3 {
		t.Fatalf("projectiles = %d, want 3", len(sess.projectiles))
	}
	for _, flight := range sess.projectiles {
		if flight.projectileID != 668 {
			t.Fatalf("projectile id = %d", flight.projectileID)
		}
	}
	h.processTicks(5) // scene tick 19
	if g.scenes[p] != nil {
		t.Fatal("scene not left")
	}
	if got := p.Location(); got != (game.Location{X: 3247, Y: 3193, Z: 0}) {
		t.Fatalf("exit tile = %v", got)
	}
	if sess.varbitStat[restlessMinimapVarbit] != 0 ||
		sess.varbitStat[restlessCutsceneVarbit] != 0 {
		t.Fatalf("post-leave varbits = %v", sess.varbitStat)
	}
	prayerBefore := p.Skills().Experience(game.SkillPrayer)
	h.processTicks(3)
	if got := g.quest.GetStage(p); got != restlessStageComplete {
		t.Fatalf("stage = %d, want 5", got)
	}
	if got := p.Skills().Experience(game.SkillPrayer); got != prayerBefore+restlessPrayerXP {
		t.Fatalf("prayer xp = %d", got)
	}
	if attrInt(p.GetAttribute(restlessFinishAttr)) != 0 {
		t.Fatal("finish attribute not cleared")
	}
}

func TestRestlessLoginRecovery(t *testing.T) {
	h := newHarness(t)
	g := h.rt.restlessGhost
	p, sess := newTestPlayer("restlesslogin")
	g.quest.SetStage(p, restlessStageObtainedSkull)
	p.SetAttribute(restlessFinishAttr, 1)

	g.restoreState(&plugins.PlayerLoginEvent{Player: p})
	if sess.varbitStat[restlessCoffinSkullVarbit] != 1 {
		t.Fatalf("coffin varbit = %v", sess.varbitStat)
	}
	if got := g.quest.GetStage(p); got != restlessStageComplete {
		t.Fatalf("stage after login = %d, want 5", got)
	}
	// Completed login re-sends both reward varbits.
	sess.varbitStat = map[int]int{}
	g.restoreState(&plugins.PlayerLoginEvent{Player: p})
	if sess.varbitStat[restlessSkullTakenVarbit] != 1 ||
		sess.varbitStat[restlessCoffinSkullVarbit] != 1 ||
		sess.varbitStat[restlessSkeletonHiddenVarbit] != 0 {
		t.Fatalf("login varbits = %v", sess.varbitStat)
	}
}

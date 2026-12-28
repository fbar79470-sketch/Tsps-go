// Imp Catcher tests: the Mizgog/Grayzag variant
// matrix, bead conditions, start, hand-in and
// spare-amulet actions, the bead ritual scene end to
// end, and login/logout recovery.
package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func impGiveBeads(p *game.Player) {
	for _, requirement := range impRequiredItems {
		p.Inventory().Add(game.NewItem(requirement.itemID, 1), true)
	}
}

func TestImpVariantMatrixAndConditions(t *testing.T) {
	h := newHarness(t)
	i := h.rt.imp
	p, _ := newTestPlayer("impvariant")
	mizgog := func() *plugins.NpcDialogueVariantChoice {
		return i.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: wizardMizgogNPCID})
	}
	if got := mizgog(); got == nil || got.Variant != impVariantStart {
		t.Fatalf("stage 0 = %+v", got)
	}
	if got := i.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: wizardGrayzagNPCID}); got != nil {
		t.Fatalf("grayzag stage 0 = %+v, want nil", got)
	}
	i.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: mizgogTransformedID, Hook: impStartHook})
	if got := i.quest.GetStage(p); got != impStageStarted {
		t.Fatalf("stage = %d, want 1", got)
	}
	if got := mizgog(); got == nil || got.Variant != impVariantNoBeads {
		t.Fatalf("stage 1 no beads = %+v", got)
	}
	if got := i.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: wizardGrayzagNPCID}); got == nil || got.Variant != impVariantGrayzag {
		t.Fatalf("grayzag stage 1 = %+v", got)
	}
	p.Inventory().Add(game.NewItem(redBeadItemID, 1), true)
	if got := mizgog(); got == nil || got.Variant != impVariantSomeBeads {
		t.Fatalf("stage 1 some beads = %+v", got)
	}
	impGiveBeads(p) // a second red bead rides along
	if got := mizgog(); got == nil || got.Variant != impVariantHandIn {
		t.Fatalf("stage 1 all beads = %+v", got)
	}
	ask := func(text string) *bool {
		return i.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: wizardMizgog2NPCID},
			Text:               text,
		})
	}
	if got := ask("If the player has all four beads:"); got == nil || !*got {
		t.Fatalf("has all = %v", got)
	}
	if got := ask("If the player does not have all four beads:"); got == nil || *got {
		t.Fatalf("does not have all = %v, want false", got)
	}
	if got := ask("If the player already has all four beads:"); got == nil || !*got {
		t.Fatalf("already has all = %v", got)
	}
	if got := ask("unrelated prose"); got != nil {
		t.Fatalf("unrelated = %v, want nil", *got)
	}
	i.quest.SetStage(p, impStageComplete)
	if got := mizgog(); got == nil || got.Page != impPageMizgog || got.Variant != impVariantAfter {
		t.Fatalf("complete = %+v", got)
	}
	lines := i.journal(p, i.quest, impStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal tail = %v", lines)
	}
}

func TestImpHandInAndSpareAmulet(t *testing.T) {
	h := newHarness(t)
	i := h.rt.imp
	p, _ := newTestPlayer("imphandin")
	i.quest.SetStage(p, impStageStarted)
	impGiveBeads(p)

	var started *game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		started = req
		req.Handled = true
	}
	event := &game.NpcDialogueActionEvent{Player: p, NPCID: wizardMizgogNPCID, StepID: "k5b4d5"}
	i.handleAction(event)
	if !event.Handled || started == nil || started.Variant != impVariantQuestDone {
		t.Fatalf("hand-in handled=%v started=%+v", event.Handled, started)
	}

	// Swallowed steps consume with no effect.
	swallowed := &game.NpcDialogueActionEvent{Player: p, NPCID: wizardMizgogNPCID, StepID: "DUX9vV"}
	i.handleAction(swallowed)
	if !swallowed.Handled {
		t.Fatal("swallowed step not handled")
	}

	// Post-quest spare amulet: beads swap, step not
	// consumed.
	i.quest.SetStage(p, impStageComplete)
	spare := &game.NpcDialogueActionEvent{Player: p, NPCID: wizardMizgogNPCID, StepID: impSpareAmuletStepID}
	i.handleAction(spare)
	if spare.Handled {
		t.Fatal("spare-amulet step consumed")
	}
	if impHasAnyBead(p) {
		t.Fatal("beads left after spare swap")
	}
	if got := p.Inventory().GetAmount(amuletOfAccuracyID); got != 1 {
		t.Fatalf("amulet = %d, want 1", got)
	}
}

func TestImpRitualSceneEndToEnd(t *testing.T) {
	h := newHarness(t)
	i := h.rt.imp
	p, session := newTestPlayer("impritual")
	p.SetLocation(game.Location{X: 3103, Y: 3162, Z: 2})
	i.quest.SetStage(p, impStageStarted)
	impGiveBeads(p)

	event := &game.NpcDialogueActionEvent{Player: p, NPCID: mizgogTransformedID, StepID: impRitualStepID}
	i.handleAction(event)
	if !event.Handled {
		t.Fatal("ritual step not handled")
	}
	if !p.MovementQueue().IsMovementBlocked() {
		t.Fatal("movement not blocked at ritual start")
	}
	if got := session.GetVarbit(impRitualVarbit); got != 1 {
		t.Fatalf("ritual varbit = %d, want 1", got)
	}
	if len(session.mounts) != 1 {
		t.Fatalf("fade mounts = %d, want 1 (fade out)", len(session.mounts))
	}

	// Tick 1: scene opens with the Mizgog actor, jingle
	// and camera.
	h.processTicks(1)
	scene := i.scenes.Get(p)
	if scene == nil {
		t.Fatal("ritual scene not open at tick 1")
	}
	if len(h.spawned) != 1 || h.spawned[0].ID != mizgogTransformedID {
		t.Fatalf("spawned = %v, want the Mizgog actor", h.spawned)
	}
	if h.spawned[0].Location() != (game.Location{X: 3103, Y: 3163, Z: 2}) {
		t.Fatalf("actor at %v", h.spawned[0].Location())
	}
	if len(session.jingles) != 1 || session.jingles[0] != impRitualJingle {
		t.Fatalf("jingles = %v, want [133]", session.jingles)
	}
	if len(session.cameraLooks) != 1 || len(session.cameraMoves) != 1 {
		t.Fatalf("camera looks/moves = %d/%d", len(session.cameraLooks), len(session.cameraMoves))
	}

	// Ticks 2-7: fade in, face, place, beads go +
	// pending + varp complete.
	h.processTicks(6)
	if impHasAnyBead(p) {
		t.Fatal("beads left after tick 7")
	}
	if !impAttrSet(p, impPendingAttribute) {
		t.Fatal("pending attribute not set at tick 7")
	}
	if got := session.GetVarp(impVarp); got != impStageComplete {
		t.Fatalf("varp 160 = %d, want 2 while pending", got)
	}
	if got := i.quest.VarpValue(impStageStarted, p); got != impStageComplete {
		t.Fatalf("varpValue while pending = %d, want 2", got)
	}

	// Tick 8: the graphic.
	h.processTicks(1)
	if len(session.graphics) != 1 || session.graphics[0].id != impGraphicID {
		t.Fatalf("graphics = %+v, want 714", session.graphics)
	}

	// Ticks 9-17: fade out, reward.
	h.processTicks(9)
	if got := p.Inventory().GetAmount(amuletOfAccuracyID); got != 1 {
		t.Fatalf("amulet at tick 17 = %d, want 1", got)
	}
	if !session.hasMessage("The wizard hands you an amulet.") {
		t.Fatalf("amulet message missing: %v", session.messages)
	}
	if got := p.Skills().Experience(game.SkillMagic); got < impMagicXP {
		t.Fatalf("magic XP = %d, want >= 875", got)
	}
	if i.quest.IsComplete(p) {
		t.Fatal("quest complete before tick 19")
	}

	// Ticks 18-19: completion + unlock.
	h.processTicks(2)
	if !i.quest.IsComplete(p) {
		t.Fatal("quest not complete at tick 19")
	}
	if got := session.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if i.scenes.Get(p) != nil {
		t.Fatal("scene still open after ritual")
	}
	if p.MovementQueue().IsMovementBlocked() {
		t.Fatal("movement still blocked after ritual")
	}
	if got := session.GetVarbit(impRitualVarbit); got != 0 {
		t.Fatalf("ritual varbit after = %d, want 0", got)
	}
	if len(h.removed) != 1 {
		t.Fatalf("removed actors = %d, want 1", len(h.removed))
	}
	// The reward landed once: complete()'s OnReward did
	// not double-grant.
	if got := p.Inventory().GetAmount(amuletOfAccuracyID); got != 1 {
		t.Fatalf("amulet after completion = %d, want 1", got)
	}
}

func TestImpRitualLogoutAndLoginRecovery(t *testing.T) {
	h := newHarness(t)
	i := h.rt.imp
	p, session := newTestPlayer("imprecovery")
	p.SetLocation(game.Location{X: 3103, Y: 3162, Z: 2})
	i.quest.SetStage(p, impStageStarted)
	impGiveBeads(p)
	i.beginRitual(p)
	h.processTicks(7) // beads gone, pending set
	if !impAttrSet(p, impPendingAttribute) {
		t.Fatal("pending not set before logout")
	}
	// Logout inside the ritual unlocks it; the pending
	// attribute survives for the login completion.
	i.handleLogout(&plugins.PlayerLogoutEvent{Player: p, Username: p.Username})
	if i.scenes.Get(p) != nil {
		t.Fatal("scene still open after logout")
	}
	if p.MovementQueue().IsMovementBlocked() {
		t.Fatal("movement blocked after logout unlock")
	}
	if !impAttrSet(p, impPendingAttribute) {
		t.Fatal("pending cleared by logout")
	}
	// The ritual's remaining tasks were cancelled: no
	// reward lands from the dead ritual.
	h.processTicks(15)
	if got := p.Inventory().GetAmount(amuletOfAccuracyID); got != 0 {
		t.Fatalf("amulet from cancelled ritual = %d, want 0", got)
	}
	// Login completes it, reward included.
	i.restoreRitual(&plugins.PlayerLoginEvent{Player: p, Username: p.Username})
	if !i.quest.IsComplete(p) {
		t.Fatal("login did not complete the pending ritual")
	}
	if got := p.Inventory().GetAmount(amuletOfAccuracyID); got != 1 {
		t.Fatalf("amulet after login completion = %d, want 1", got)
	}
	if got := session.GetVarp(impVarp); got != impStageComplete {
		t.Fatalf("varp 160 = %d, want 2", got)
	}
}

func TestImpRitualBeadsLostMidRitual(t *testing.T) {
	h := newHarness(t)
	i := h.rt.imp
	p, _ := newTestPlayer("impbeadslost")
	p.SetLocation(game.Location{X: 3103, Y: 3162, Z: 2})
	i.quest.SetStage(p, impStageStarted)
	impGiveBeads(p)
	i.beginRitual(p)
	h.processTicks(3)
	p.Inventory().DeleteNumber(redBeadItemID, 1)
	h.processTicks(4) // tick 7 unlocks instead
	if i.scenes.Get(p) != nil {
		t.Fatal("scene still open after beads lost")
	}
	if impAttrSet(p, impPendingAttribute) {
		t.Fatal("pending set without all beads")
	}
	if i.quest.IsComplete(p) {
		t.Fatal("quest completed without all beads")
	}
	if p.MovementQueue().IsMovementBlocked() {
		t.Fatal("movement blocked after bead-loss unlock")
	}
}

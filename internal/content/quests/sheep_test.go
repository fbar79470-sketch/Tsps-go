// Sheep Shearer tests: the variant/condition matrix,
// start + shears hand-out, partial and final wool
// hand-ins, shearing (normal/Zanaris/The Thing), and
// completion rewards.
package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func sheepOf(h *harness) *sheepShearer {
	return &sheepShearer{
		rt: h.rt, quest: h.rt.questByKey("sheep_shearer"),
		pendingStart:    make(map[*game.Player]bool),
		shearsHandedOut: make(map[*game.Player]bool),
		shornSheep:      make(map[*game.NPC]bool),
		randFloat:       func() float64 { return 0.99 },
	}
}

func TestSheepVariantMatrix(t *testing.T) {
	h := newHarness(t)
	s := sheepOf(h)
	p, _ := newTestPlayer("sheepvariant")
	ctx := func() *plugins.NpcDialogueContext {
		return &plugins.NpcDialogueContext{Player: p, NpcID: fredNPCID}
	}
	if got := s.selectVariant(ctx()); got == nil || got.Variant != sheepVariantStarting {
		t.Fatalf("stage 0 variant = %+v", got)
	}
	s.quest.SetStage(p, sheepStageStarted)
	if got := s.selectVariant(ctx()); got == nil || got.Variant != sheepVariantBeforeDel {
		t.Fatalf("started empty variant = %+v", got)
	}
	p.Inventory().Add(game.NewItem(woolItemID, 1), true)
	if got := s.selectVariant(ctx()); got == nil || got.Variant != sheepVariantWithWool {
		t.Fatalf("with wool variant = %+v", got)
	}
	p.Inventory().Add(game.NewItem(ballOfWoolItemID, 3), true)
	if got := s.selectVariant(ctx()); got == nil || got.Variant != sheepVariantHandingIn {
		t.Fatalf("with balls variant = %+v", got)
	}
	p.SetAttribute(sheepSawThingAttribute, true)
	if got := s.selectVariant(ctx()); got == nil || got.Variant != sheepVariantAfterThing {
		t.Fatalf("saw thing variant = %+v", got)
	}
	p.Inventory().Add(game.NewItem(ballOfWoolItemID, 17), true)
	if got := s.selectVariant(ctx()); got == nil || got.Variant != sheepVariantFinishing {
		t.Fatalf("enough balls variant = %+v", got)
	}
	s.quest.SetStage(p, sheepStageComplete)
	if got := s.selectVariant(ctx()); got == nil || got.Page != sheepPageFred || got.Variant != sheepVariantAfter {
		t.Fatalf("complete variant = %+v", got)
	}
	if s.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: 1}) != nil {
		t.Fatal("non-Fred variant answered")
	}
}

func TestSheepConditionsAndStart(t *testing.T) {
	h := newHarness(t)
	s := sheepOf(h)
	p, session := newTestPlayer("sheepstart")
	ask := func(text, stepID string) *bool {
		return s.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: fredNPCID},
			Text:               text, StepID: stepID, HasStepID: stepID != "",
		})
	}
	if got := ask("If the player doesn't have shears:", ""); got == nil || !*got {
		t.Fatalf("no shears = %v", got)
	}
	if got := ask("", sheepSpeedrunningStepID); got == nil || *got {
		t.Fatalf("speedrunning = %v, want false", got)
	}
	if got := ask("already has 20 balls of wool", ""); got == nil || *got {
		t.Fatalf("20 balls = %v, want false", got)
	}

	// Start hook + line commits stage 1 and varp 179.
	s.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: fredNPCID, Hook: sheepStartHook})
	line := &game.NpcDialogueLineEvent{Player: p, NPCID: fredNPCID, Text: "Yes, okay. I can do that."}
	s.handleLine(line)
	if line.After == nil {
		t.Fatal("start line set no After")
	}
	line.After()
	if got := s.quest.GetStage(p); got != sheepStageStarted {
		t.Fatalf("stage = %d, want 1", got)
	}
	if got := session.GetVarp(sheepVarp); got != sheepStageStarted {
		t.Fatalf("varp 179 = %d, want 1", got)
	}
	if !session.hasMessage(sheepStartMessage) {
		t.Fatalf("start message missing: %v", session.messages)
	}

	// Shears hand-out: given once, and the has-shears
	// condition right after it still reads false.
	action := &game.NpcDialogueActionEvent{Player: p, NPCID: fredNPCID, StepID: sheepGiveShearsStepID}
	s.handleAction(action)
	if got := p.Inventory().GetAmount(shearsItemID); got != 1 {
		t.Fatalf("shears = %d, want 1", got)
	}
	if action.Box == nil || len(action.Box.Items) != 1 || action.Box.Items[0] != shearsItemID {
		t.Fatalf("shears box = %+v", action.Box)
	}
	if got := ask("", sheepHasShearsStepID); got == nil || *got {
		t.Fatalf("has-shears after hand-out = %v, want false", got)
	}
	if got := ask("", sheepHasShearsStepID2); got == nil || !*got {
		t.Fatalf("has-shears 2 = %v, want true", got)
	}
	// Remaining-wool placeholders fill from the stage.
	rem := &game.NpcDialogueLineEvent{Player: p, NPCID: fredNPCID, Text: "I need 20 more balls of wool ([1-19]/[#])."}
	s.handleLine(rem)
	if rem.Text != "I need 20 more balls of wool (20/20)." {
		t.Fatalf("remaining line = %q", rem.Text)
	}
}

func TestSheepHandInsAndCompletion(t *testing.T) {
	h := newHarness(t)
	s := sheepOf(h)
	p, session := newTestPlayer("sheephandin")
	s.quest.SetStage(p, sheepStageStarted)

	// Partial hand-in advances the stage by balls given.
	p.Inventory().Add(game.NewItem(ballOfWoolItemID, 5), true)
	partial := &game.NpcDialogueActionEvent{Player: p, NPCID: fredNPCID, StepID: sheepHandingInStepID}
	s.handleAction(partial)
	if got := s.quest.GetStage(p); got != 6 {
		t.Fatalf("stage after 5 balls = %d, want 6", got)
	}
	if partial.Text != "You give Fred 5 balls of wool." || partial.Box == nil || !partial.Box.Statement {
		t.Fatalf("partial = %q %+v", partial.Text, partial.Box)
	}
	if got := p.Inventory().GetAmount(ballOfWoolItemID); got != 0 {
		t.Fatalf("balls left = %d, want 0", got)
	}

	// Final delivery: the handover box is skipped after
	// earlier deliveries; completion takes the wool on
	// the finishing-up step and pays out.
	p.Inventory().Add(game.NewItem(ballOfWoolItemID, 15), true)
	handover := &game.NpcDialogueActionEvent{Player: p, NPCID: fredNPCID, StepID: sheepFinishHandoverStep}
	s.handleAction(handover)
	if !handover.Handled || !sheepFinalDelivery(p) {
		t.Fatalf("handover handled=%v final=%v", handover.Handled, sheepFinalDelivery(p))
	}
	if got := p.Inventory().GetAmount(ballOfWoolItemID); got != 15 {
		t.Fatalf("balls taken early = %d left, want 15", got)
	}
	finish := &game.NpcDialogueActionEvent{Player: p, NPCID: fredNPCID, StepID: sheepFinishingUpStepID}
	s.handleAction(finish)
	if !s.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := session.GetVarp(sheepVarp); got != sheepStageComplete {
		t.Fatalf("varp 179 = %d, want 21", got)
	}
	if got := session.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if got := p.Inventory().GetAmount(ballOfWoolItemID); got != 0 {
		t.Fatalf("balls left = %d, want 0", got)
	}
	if got := p.Inventory().GetAmount(coinsItemID); got != sheepCoins {
		t.Fatalf("coins = %d, want 60", got)
	}
	if got := p.Skills().Experience(game.SkillCrafting); got < sheepCraftingXP {
		t.Fatalf("crafting XP = %d, want >= 150", got)
	}
	lines := sheepJournal(p, s.quest, sheepStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal = %v", lines)
	}
}

func TestSheepShearingAndThing(t *testing.T) {
	h := newHarness(t)
	s := sheepOf(h)
	p, session := newTestPlayer("sheepshear")
	s.quest.SetStage(p, sheepStageStarted)
	p.Inventory().Add(game.NewItem(shearsItemID, 1), true)

	// Shear option on a normal sheep: wool + transform
	// two ticks later, regrow after 50.
	sheep := game.NewNPC(2693, game.Location{X: 2952, Y: 3452, Z: 0})
	sheep.SetRegistered(true)
	if !s.handleShearOption(&plugins.NpcInteractionEvent{
		Player: p, NPC: sheep, NpcID: 2693, ClickType: 1, Action: "Shear",
	}) {
		t.Fatal("shear option not claimed")
	}
	h.tasks.Process(1)
	h.tasks.Process(2)
	if got := p.Inventory().GetAmount(woolItemID); got != 1 {
		t.Fatalf("wool = %d, want 1", got)
	}
	if got := sheep.ContentID(); got != 1178 {
		t.Fatalf("sheared transform = %d, want 1178", got)
	}
	if !session.hasMessage("You get some wool.") {
		t.Fatalf("wool message missing: %v", session.messages)
	}
	// Shears on the shorn sheep: already shorn.
	ev := &plugins.PluginItemOnNpcEvent{Player: p, Target: sheep, NpcID: 2693, ItemID: shearsItemID}
	s.handleItemOnNpc(ev)
	if !ev.Handled || !session.hasMessage("This sheep has already been shorn.") {
		t.Fatalf("already shorn handled=%v messages=%v", ev.Handled, session.messages)
	}
	for cycle := int64(3); cycle <= 60; cycle++ {
		h.tasks.Process(cycle)
	}
	if got := sheep.ContentID(); got != 2693 {
		t.Fatalf("regrown transform = %d, want 2693", got)
	}

	// Zanaris escape roll.
	s.randFloat = func() float64 { return 0.1 }
	zanaris := game.NewNPC(5843, game.Location{X: 2952, Y: 3453, Z: 0})
	zanaris.SetRegistered(true)
	zev := &plugins.PluginItemOnNpcEvent{Player: p, Target: zanaris, NpcID: 5843, ItemID: shearsItemID}
	s.handleItemOnNpc(zev)
	h.tasks.Process(61)
	h.tasks.Process(62)
	if !session.hasMessage("The sheep manages to get away from you!") {
		t.Fatalf("zanaris escape missing: %v", session.messages)
	}

	// The Thing escapes and flags saw-thing in progress.
	thing := game.NewNPC(strangeSheepNPCID, game.Location{X: 2952, Y: 3454, Z: 0})
	thing.SetRegistered(true)
	if !s.handleShearOption(&plugins.NpcInteractionEvent{
		Player: p, NPC: thing, NpcID: strangeSheepNPCID, ClickType: 1, Action: "Shear",
	}) {
		t.Fatal("thing shear not claimed")
	}
	for cycle := int64(63); cycle <= 70; cycle++ {
		h.tasks.Process(cycle)
	}
	if !sheepSawThing(p) {
		t.Fatal("saw-thing not flagged")
	}
	if !session.hasMessage("The... whatever it is... manages to get away from you!") {
		t.Fatalf("thing escape missing: %v", session.messages)
	}

	// No shears: refusal messages, no claim loss.
	p2, session2 := newTestPlayer("sheepnoshears")
	s.shearSheep(p2, sheep, false)
	if !session2.hasMessage("You need a set of shears to do this.") {
		t.Fatalf("no-shears message missing: %v", session2.messages)
	}
	s.shearStrangeSheep(p2, thing)
	if !session2.hasMessage("You need a pair of shears to shear the sheep.") {
		t.Fatalf("thing no-shears message missing: %v", session2.messages)
	}
}

package quests

// Skippy and the Mogres tests (phase 133): the
// bucket/tea/cure hand-ins, Sober-Up, the transcript
// variants, the Plague City recipe branch and the
// bottomless milk bucket.

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestSkippyAndTheMogresFlow(t *testing.T) {
	env := newP133qEnv(t)
	quest := env.skippy
	p, session := newTestPlayer("skippyFlow")
	npc := game.NewNPC(skpNPCID, p.Location())
	npc.SetRegistered(true)

	if !p133qJournalHas(quest.journal(p, quest.quest, 0, nil), "Rimmington") {
		t.Fatal("stage 0 journal lacks Rimmington")
	}
	// Talk-to before the quest plays the drunk variant.
	if !quest.talkToSkippy(&plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: skpNPCID}) {
		t.Fatal("talk-to not claimed")
	}
	if len(env.starts) != 1 || env.starts[0].Variant != skpVariantBefore {
		t.Fatalf("starts = %+v, want the before variant", env.starts)
	}
	// Sober-Up without a bucket plays its variant.
	if !quest.handleSoberUp(&plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: skpNPCID}) {
		t.Fatal("sober-up not claimed")
	}
	if len(env.starts) != 2 || env.starts[1].Variant != skpVariantNoBucket {
		t.Fatalf("starts = %+v, want the without-bucket variant", env.starts)
	}
	// Sober-Up with a bucket: choose to throw it.
	p81Give(p, skpBucketOfWaterID, 1)
	if !quest.handleSoberUp(&plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: skpNPCID}) {
		t.Fatal("sober-up with bucket not claimed")
	}
	p133qDrainDialogue(t, p, 1)
	if quest.quest.GetStage(p) != skpStageStarted {
		t.Fatalf("stage = %d, want started", quest.quest.GetStage(p))
	}
	if p81Has(p, skpBucketOfWaterID, 1) || !p81Has(p, skpBucketID, 1) {
		t.Fatal("bucket of water not swapped for the empty bucket")
	}
	if !session.hasMessage(skpStartMessage) {
		t.Fatal("start message not sent")
	}
	if session.varbitStat[skpVarbit] != skpStageStarted {
		t.Fatalf("varbit = %d, want started", session.varbitStat[skpVarbit])
	}
	if !p133qJournalHas(quest.journal(p, quest.quest, 1, nil), "nettle tea") {
		t.Fatal("stage 1 journal lacks the nettle tea")
	}
	// Sober-Up while damp is swallowed (no wiki line).
	starts := len(env.starts)
	if !quest.handleSoberUp(&plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: 2588}) {
		t.Fatal("damp sober-up not swallowed")
	}
	if len(env.starts) != starts || p.GetDialogueManager().IsActive() {
		t.Fatal("damp sober-up played something")
	}
	// Talk-to while damp plays the hand-written lines.
	if !quest.talkToSkippy(&plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: 2588}) {
		t.Fatal("damp talk-to not claimed")
	}
	p133qDrainDialogue(t, p, 1)
	// Nettle tea hand-in (recipe unknown: Plague City
	// not at the cure stage).
	p81Give(p, skpNettleTeaID, 1)
	tea := &plugins.PluginItemOnNpcEvent{
		Player: p, Target: npc, NpcID: 2588, ItemID: skpNettleTeaID}
	quest.handleItemOnSkippy(tea)
	if !tea.Handled {
		t.Fatal("tea hand-in not claimed")
	}
	p133qDrainDialogue(t, p, 1)
	if quest.quest.GetStage(p) != skpStageHangover || p81Has(p, skpNettleTeaID, 1) {
		t.Fatal("tea not consumed into the hangover stage")
	}
	if !p133qJournalHas(quest.journal(p, quest.quest, 2, nil), "hangover cure") {
		t.Fatal("stage 2 journal lacks the hangover cure")
	}
	// Talk-to while hungover, asking the recipe.
	if !quest.talkToSkippy(&plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: 2589}) {
		t.Fatal("hungover talk-to not claimed")
	}
	p133qDrainDialogue(t, p, 1)
	// The hangover cure completes the miniquest.
	p81Give(p, skpHangoverCureID, 1)
	cure := &plugins.PluginItemOnNpcEvent{
		Player: p, Target: npc, NpcID: 2589, ItemID: skpHangoverCureID}
	quest.handleItemOnSkippy(cure)
	if !cure.Handled {
		t.Fatal("cure hand-in not claimed")
	}
	p133qDrainDialogue(t, p, 1)
	if !quest.quest.IsComplete(p) || p81Has(p, skpHangoverCureID, 1) {
		t.Fatal("cure did not complete the miniquest")
	}
	if session.varbitStat[skpVarbit] != skpStageComplete {
		t.Fatalf("varbit = %d, want complete", session.varbitStat[skpVarbit])
	}
	if !p133qJournalHas(quest.journal(p, quest.quest, 3, nil), "MINIQUEST COMPLETE!") {
		t.Fatal("complete journal lacks the banner")
	}
	// Post-quest talk and Sober-Up variants.
	if !quest.talkToSkippy(&plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: 2590}) {
		t.Fatal("post-quest talk-to not claimed")
	}
	if env.starts[len(env.starts)-1].Variant != skpVariantAfter {
		t.Fatal("post-quest variant not played")
	}
	if !quest.handleSoberUp(&plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: 2590}) {
		t.Fatal("post-quest sober-up not claimed")
	}
	if env.starts[len(env.starts)-1].Variant != skpVariantAfterSober {
		t.Fatal("post-quest sober-up variant not played")
	}
	// Login replay restores the varbit.
	session.varbitStat[skpVarbit] = 0
	env.rt.sendQuestVarps(p)
	if session.varbitStat[skpVarbit] != skpStageComplete {
		t.Fatal("login replay did not restore the stage varbit")
	}
}

func TestSkippyAndTheMogresGates(t *testing.T) {
	env := newP133qEnv(t)
	quest := env.skippy
	p, session := newTestPlayer("skippyGates")
	npc := game.NewNPC(skpNPCID, p.Location())
	npc.SetRegistered(true)

	// Items at the wrong stage fall through.
	tea := &plugins.PluginItemOnNpcEvent{
		Player: p, Target: npc, NpcID: skpNPCID, ItemID: skpNettleTeaID}
	quest.handleItemOnSkippy(tea)
	if tea.Handled {
		t.Fatal("tea claimed while drunk")
	}
	// Bucket of water on Skippy starts it directly.
	p81Give(p, skpBucketOfWaterID, 1)
	water := &plugins.PluginItemOnNpcEvent{
		Player: p, Target: npc, NpcID: skpNPCID, ItemID: skpBucketOfWaterID}
	quest.handleItemOnSkippy(water)
	if !water.Handled {
		t.Fatal("water hand-in not claimed")
	}
	p133qDrainDialogue(t, p, 1)
	if quest.quest.GetStage(p) != skpStageStarted {
		t.Fatal("water on Skippy did not start the miniquest")
	}
	// The Plague City recipe branch once Bravek has
	// asked for a cure.
	env.plagueStage = skpPlagueCureStage
	if !quest.knowsHangoverCureRecipe(p) {
		t.Fatal("plague cure stage not recognised")
	}
	steps := quest.teaRecipeSteps(p)
	if len(steps) != 3 || steps[0].text != skpTeaRecipeKnownLine {
		t.Fatalf("known-recipe steps = %+v", steps)
	}
	env.plagueStage = skpPlagueCureStage - 1
	if quest.knowsHangoverCureRecipe(p) {
		t.Fatal("recipe known before the plague cure stage")
	}
	// The bottomless milk bucket serves the cure.
	quest.quest.SetStage(p, skpStageHangover)
	env.bottomless = true
	p81Give(p, skpBottomlessBucket, 1)
	cure := &plugins.PluginItemOnNpcEvent{
		Player: p, Target: npc, NpcID: 2589, ItemID: skpBottomlessBucket}
	quest.handleItemOnSkippy(cure)
	if !cure.Handled {
		t.Fatal("bottomless cure not claimed")
	}
	p133qDrainDialogue(t, p, 1)
	if !quest.quest.IsComplete(p) {
		t.Fatal("bottomless cure did not complete")
	}
	if env.bottomlessSpent != 1 {
		t.Fatalf("bottomless spends = %d, want 1", env.bottomlessSpent)
	}
	if !p81Has(p, skpBottomlessBucket, 1) {
		t.Fatal("bottomless bucket consumed")
	}
	_ = session
}

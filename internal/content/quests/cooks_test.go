// Cook's Assistant tests: the variant/condition
// matrix, the start hook, the ingredient hand-overs,
// the still-needed statement, and completion.
package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func cooksOf(h *harness) *cooks {
	return &cooks{rt: h.rt, quest: h.rt.questByKey("cooks_assistant"), pendingStart: make(map[*game.Player]bool)}
}

func giveCookIngredients(p *game.Player) {
	p.Inventory().Add(game.NewItem(bucketOfMilkItemID, 1), true)
	p.Inventory().Add(game.NewItem(eggItemID, 1), true)
	p.Inventory().Add(game.NewItem(potOfFlourItemID, 1), true)
}

func TestCooksVariantMatrix(t *testing.T) {
	h := newHarness(t)
	c := cooksOf(h)
	p, _ := newTestPlayer("cookvariant")
	ctx := func() *plugins.NpcDialogueContext {
		return &plugins.NpcDialogueContext{Player: p, NpcID: cookNPCID}
	}
	choice := c.selectVariant(ctx())
	if choice == nil || choice.Page != "Cook's Assistant" || choice.Variant != "starting-off" {
		t.Fatalf("stage 0 variant = %+v", choice)
	}
	c.quest.SetStage(p, cooksStageStarted)
	choice = c.selectVariant(ctx())
	if choice == nil || choice.Variant != "talking-to-the-cook-again" {
		t.Fatalf("started variant = %+v", choice)
	}
	c.quest.SetStage(p, cooksStageComplete)
	choice = c.selectVariant(ctx())
	if choice == nil || choice.Page != "Cook (Lumbridge)" || choice.Variant != "standard-dialogue-after-cook-s-assistant" {
		t.Fatalf("complete variant = %+v", choice)
	}
	other := &plugins.NpcDialogueContext{Player: p, NpcID: 1}
	if c.selectVariant(other) != nil {
		t.Fatal("non-Cook variant answered")
	}
}

func TestCooksConditions(t *testing.T) {
	h := newHarness(t)
	c := cooksOf(h)
	p, _ := newTestPlayer("cookconditions")
	ask := func(text string) *bool {
		return c.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: cookNPCID},
			Text:               text,
		})
	}
	if got := ask("If the player does not have an empty pot with them:"); got == nil || !*got {
		t.Fatalf("no pot = %v, want true", got)
	}
	p.Inventory().Add(game.NewItem(potItemID, 1), true)
	if got := ask("If the player has an empty pot with them:"); got == nil || !*got {
		t.Fatalf("has pot = %v, want true", got)
	}
	if got := ask("If the player does not have an empty bucket with them:"); got == nil || !*got {
		t.Fatalf("no bucket = %v, want true", got)
	}
	if got := ask("If the player already has the necessary items:"); got == nil || *got {
		t.Fatalf("necessary (none) = %v, want false", got)
	}
	if got := ask("If the player doesn't have the necessary items:"); got == nil || !*got {
		t.Fatalf("not necessary = %v, want true", got)
	}
	if got := ask("If the player has not obtained anything yet:"); got == nil || !*got {
		t.Fatalf("obtained nothing = %v, want true", got)
	}
	if got := ask("If the player has the ingredients:"); got == nil || *got {
		t.Fatalf("has ingredients (none) = %v, want false", got)
	}
	p.Inventory().Add(game.NewItem(eggItemID, 1), true)
	if got := ask("If the player has not obtained anything yet:"); got == nil || *got {
		t.Fatalf("obtained (egg) = %v, want false", got)
	}
	if got := ask("If the player has the ingredients:"); got == nil || !*got {
		t.Fatalf("has ingredients (egg) = %v, want true", got)
	}
	if got := ask("If the player has brought all the ingredients:"); got == nil || *got {
		t.Fatalf("brought all (egg) = %v, want false", got)
	}
	if got := ask("If the player has not brought all the ingredients:"); got == nil || !*got {
		t.Fatalf("not brought all = %v, want true", got)
	}
	if got := ask("If the player hasn't handed in at least one item. Items are removed from the list when handed in:"); got == nil || !*got {
		t.Fatalf("handed-in = %v, want true", got)
	}
	p.SetAttribute(cooksDeliveredAttribute, cooksAllDelivered)
	if got := ask("If the player hasn't handed in at least one item:"); got == nil || *got {
		t.Fatalf("handed-in (all) = %v, want false", got)
	}
	if got := ask("If the player has brought all the ingredients:"); got == nil || !*got {
		t.Fatalf("brought all (delivered) = %v, want true", got)
	}
	if got := ask("If the player is on a members' world:"); got == nil || !*got {
		t.Fatalf("members world = %v, want true", got)
	}
	if got := ask("If the player is on a free-to-play world:"); got == nil || *got {
		t.Fatalf("f2p world = %v, want false", got)
	}
	if got := ask("If the player is happy:"); got != nil {
		t.Fatalf("unknown condition = %v, want nil", got)
	}
}

func TestCooksStartAndHandovers(t *testing.T) {
	h := newHarness(t)
	c := cooksOf(h)
	p, session := newTestPlayer("cookstart")

	// The start line alone does nothing without the hook.
	line := &game.NpcDialogueLineEvent{Player: p, NPCID: cookNPCID, Text: "Yes, I'll help you."}
	c.handleLine(line)
	if line.After != nil {
		t.Fatal("start line armed without the start hook")
	}
	c.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: cookNPCID, Hook: cooksStartHook})
	c.handleLine(line)
	if line.After == nil {
		t.Fatal("start line set no After hook")
	}
	line.After()
	if got := c.quest.GetStage(p); got != cooksStageStarted {
		t.Fatalf("stage = %d, want 1", got)
	}
	if got := session.GetVarp(cooksVarp); got != cooksStageStarted {
		t.Fatalf("varp 29 = %d, want 1", got)
	}
	if !session.hasMessage(cooksStartMessage) {
		t.Fatalf("start message missing: %v", session.messages)
	}

	// Hand-over lines: carried egg delivers, uncarried
	// milk skips.
	p.Inventory().Add(game.NewItem(eggItemID, 1), true)
	eggLine := &game.NpcDialogueLineEvent{Player: p, NPCID: cookNPCID, Text: "Here's a fresh egg."}
	c.handleLine(eggLine)
	if eggLine.Skip || eggLine.After == nil {
		t.Fatalf("egg line = skip %v after %v", eggLine.Skip, eggLine.After != nil)
	}
	eggLine.After()
	if got := p.Inventory().GetAmount(eggItemID); got != 0 {
		t.Fatalf("eggs after handover = %d, want 0", got)
	}
	if got := cooksDelivered(p); got != 1<<1 {
		t.Fatalf("delivered = %b, want egg bit", got)
	}
	milkLine := &game.NpcDialogueLineEvent{Player: p, NPCID: cookNPCID, Text: "Here's a bucket of milk."}
	c.handleLine(milkLine)
	if !milkLine.Skip {
		t.Fatal("milk line not skipped without milk")
	}

	// The still-needed statement lists the undelivered
	// in transcript order.
	missing := &game.NpcDialogueActionEvent{Player: p, NPCID: cookNPCID, StepID: cooksMissingMessageID}
	c.handleHandIn(missing)
	if missing.Text != "You still need to get:<br>A bucket of milk<br>A pot of flour" {
		t.Fatalf("missing text = %q", missing.Text)
	}
	if missing.Box == nil || !missing.Box.Statement {
		t.Fatal("missing step set no statement box")
	}

	// The all-at-once hand-over delivers the rest and
	// the Cook's last line completes the quest.
	p.Inventory().Add(game.NewItem(bucketOfMilkItemID, 1), true)
	p.Inventory().Add(game.NewItem(potOfFlourItemID, 1), true)
	handover := &game.NpcDialogueActionEvent{Player: p, NPCID: cookNPCID, StepID: cooksHandoverMessageID}
	c.handleHandIn(handover)
	if handover.Box == nil || len(handover.Box.Items) != 2 || handover.After == nil {
		t.Fatalf("handover = %+v", handover.Box)
	}
	handover.After()
	if got := cooksDelivered(p); got != cooksAllDelivered {
		t.Fatalf("delivered = %b, want all", got)
	}
	last := &game.NpcDialogueLineEvent{Player: p, NPCID: cookNPCID, Text: "Maybe, but I won't be holding my breath."}
	c.handleLine(last)
	if last.After == nil {
		t.Fatal("last line set no After hook")
	}
	last.After()
	if !c.quest.IsComplete(p) {
		t.Fatal("quest not complete after the last line")
	}
	if got := session.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if got := p.Skills().Experience(game.SkillCooking); got < cooksCookingXP {
		t.Fatalf("cooking XP = %d, want >= %d", got, cooksCookingXP)
	}
	found := false
	for _, jingle := range session.jingles {
		if jingle == cooksJingle {
			found = true
		}
	}
	if !found {
		t.Fatalf("jingle 152 not sent: %v", session.jingles)
	}
}

func TestCooksBottomlessMilkHooks(t *testing.T) {
	h := newHarness(t)
	c := cooksOf(h)
	p, _ := newTestPlayer("cookmilk")
	c.quest.SetStage(p, cooksStageStarted)
	if c.carries(p, bucketOfMilkItemID) {
		t.Fatal("carries milk with an empty inventory")
	}
	seen := map[string]bool{}
	for _, event := range h.emitted {
		seen[event.name] = true
	}
	if !seen["bottomless-milk:holds"] {
		t.Fatalf("bottomless-milk:holds not emitted: %v", h.emitted)
	}
	if c.takeOne(p, bucketOfMilkItemID) {
		t.Fatal("takeOne spent milk with an empty inventory")
	}
	seen = map[string]bool{}
	for _, event := range h.emitted {
		seen[event.name] = true
	}
	if !seen["bottomless-milk:spend"] {
		t.Fatalf("bottomless-milk:spend not emitted: %v", h.emitted)
	}
	// Inventory milk short-circuits the hooks.
	p.Inventory().Add(game.NewItem(bucketOfMilkItemID, 1), true)
	if !c.carries(p, bucketOfMilkItemID) || !c.takeOne(p, bucketOfMilkItemID) {
		t.Fatal("inventory milk not carried/spent")
	}
}

func TestCooksJournal(t *testing.T) {
	h := newHarness(t)
	c := cooksOf(h)
	p, _ := newTestPlayer("cookjournal")
	lines := cooksJournal(p, c.quest, cooksStageStarted, nil)
	if len(lines) != 6 || lines[3] != "a bucket of milk" {
		t.Fatalf("started journal = %v", lines)
	}
	p.SetAttribute(cooksDeliveredAttribute, 1<<0)
	lines = cooksJournal(p, c.quest, cooksStageStarted, nil)
	if lines[3] != "<str>a bucket of milk</str>" {
		t.Fatalf("delivered journal line = %q", lines[3])
	}
}

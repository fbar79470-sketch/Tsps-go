// Witch's Potion tests: the variant/condition matrix,
// the start hook, the hand-in, the cauldron drink and
// completion, and the rat's-tail drop.
package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func witchsOf(h *harness) *witchs {
	return &witchs{rt: h.rt, quest: h.rt.questByKey("witchs_potion"), accepted: make(map[*game.Player]bool)}
}

func giveWitchIngredients(p *game.Player) {
	p.Inventory().Add(game.NewItem(eyeOfNewtItemID, 1), true)
	p.Inventory().Add(game.NewItem(ratsTailItemID, 1), true)
	p.Inventory().Add(game.NewItem(onionItemID, 1), true)
	p.Inventory().Add(game.NewItem(burntMeatItemID, 1), true)
}

func TestWitchsVariantMatrix(t *testing.T) {
	h := newHarness(t)
	w := witchsOf(h)
	p, _ := newTestPlayer("witchvariant")
	ctx := func() *plugins.NpcDialogueContext {
		return &plugins.NpcDialogueContext{Player: p, NpcID: hettyNPCID}
	}
	choice := w.selectVariant(ctx())
	if choice == nil || choice.Variant != "starting-off-talking-to-hetty" {
		t.Fatalf("stage 0 variant = %+v", choice)
	}
	w.quest.SetStage(p, witchsStageStarted)
	choice = w.selectVariant(ctx())
	if choice == nil || choice.Variant != "acquiring-the-items-talking-to-hetty-with-none-of-the-items" {
		t.Fatalf("none variant = %+v", choice)
	}
	p.Inventory().Add(game.NewItem(onionItemID, 1), true)
	choice = w.selectVariant(ctx())
	if choice == nil || choice.Variant != "acquiring-the-items-talking-to-hetty-with-some-of-the-items" {
		t.Fatalf("some variant = %+v", choice)
	}
	giveWitchIngredients(p)
	choice = w.selectVariant(ctx())
	if choice == nil || choice.Variant != "acquiring-the-items-talking-to-hetty-with-all-the-items" {
		t.Fatalf("all variant = %+v", choice)
	}
	w.quest.SetStage(p, witchsStageGiven)
	choice = w.selectVariant(ctx())
	if choice == nil || choice.Variant != "acquiring-the-items-talking-to-hetty-again-before-drinking-from-the-cauldron" {
		t.Fatalf("given variant = %+v", choice)
	}
	w.quest.SetStage(p, witchsStageComplete)
	choice = w.selectVariant(ctx())
	if choice == nil || choice.Page != "Hetty" || choice.Variant != "standard-dialogue-after-completing-witch-s-potion" {
		t.Fatalf("complete variant = %+v", choice)
	}
}

func TestWitchsConditions(t *testing.T) {
	h := newHarness(t)
	w := witchsOf(h)
	p, _ := newTestPlayer("witchconditions")
	ask := func(text string) *bool {
		return w.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: hettyNPCID},
			Text:               text,
		})
	}
	if got := ask("If the player only has the onion:"); got == nil || *got {
		t.Fatalf("only onion (none) = %v, want false", got)
	}
	p.Inventory().Add(game.NewItem(onionItemID, 1), true)
	if got := ask("If the player only has the onion:"); got == nil || !*got {
		t.Fatalf("only onion = %v, want true", got)
	}
	if got := ask("If the player only has the rat's tail and onion:"); got == nil || *got {
		t.Fatalf("tail+onion = %v, want false", got)
	}
	p.Inventory().Add(game.NewItem(ratsTailItemID, 1), true)
	if got := ask("If the player only has the rat's tail and onion:"); got == nil || !*got {
		t.Fatalf("tail+onion (held) = %v, want true", got)
	}
	if got := ask("If the player only has the onion:"); got == nil || *got {
		t.Fatalf("only onion (two held) = %v, want false", got)
	}
	if got := ask("If the player is happy:"); got != nil {
		t.Fatalf("unknown condition = %v, want nil", got)
	}
}

func TestWitchsStartHandInAndDrink(t *testing.T) {
	h := newHarness(t)
	w := witchsOf(h)
	p, session := newTestPlayer("witchflow")

	w.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: hettyNPCID, Hook: witchsStartHook})
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: hettyNPCID,
		Text: "You need an eye of newt, a rat's tail, an onion... Oh and a piece of burnt meat.",
	}
	w.handleLine(line)
	if line.Before == nil {
		t.Fatal("ingredient line set no Before hook")
	}
	line.Before()
	if got := w.quest.GetStage(p); got != witchsStageStarted {
		t.Fatalf("stage = %d, want 1", got)
	}
	if !session.hasMessage(witchsStartMessage) {
		t.Fatalf("start message missing: %v", session.messages)
	}

	// The hand-in refuses without all four ingredients.
	handIn := &game.NpcDialogueActionEvent{Player: p, NPCID: hettyNPCID, StepID: witchsHandInStep}
	w.handleHandIn(handIn)
	if !handIn.Handled || !handIn.End {
		t.Fatal("hand-in without ingredients not refused")
	}
	giveWitchIngredients(p)
	handIn = &game.NpcDialogueActionEvent{Player: p, NPCID: hettyNPCID, StepID: witchsHandInStep}
	w.handleHandIn(handIn)
	if handIn.Box == nil || !handIn.Box.Statement {
		t.Fatal("hand-in set no statement box")
	}

	// "Ok, now drink from the cauldron." consumes the
	// ingredients and advances the stage.
	drink := &game.NpcDialogueLineEvent{Player: p, NPCID: hettyNPCID, Text: "Ok, now drink from the cauldron."}
	w.handleLine(drink)
	if drink.Before == nil {
		t.Fatal("drink line set no Before hook")
	}
	drink.Before()
	if got := w.quest.GetStage(p); got != witchsStageGiven {
		t.Fatalf("stage = %d, want 2", got)
	}
	for _, req := range witchsRequirements {
		if got := p.Inventory().GetAmount(req.itemID); got != 0 {
			t.Fatalf("item %d after hand-in = %d, want 0", req.itemID, got)
		}
	}

	// The cauldron click starts the drink transcript;
	// its completion action completes the quest.
	var started *game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		started = req
		req.Handled = true
	}
	if !w.handleCauldronClick(&plugins.ObjectInteractionEvent{Player: p, ObjectID: hettyCauldronObjectID}) {
		t.Fatal("cauldron click not claimed")
	}
	if started == nil || started.Variant != "acquiring-the-items-drinking-from-the-cauldron" {
		t.Fatalf("drink transcript = %+v", started)
	}
	drinkBox := &game.NpcDialogueActionEvent{Player: p, NPCID: hettyNPCID, StepID: witchsDrinkMessageStep}
	w.handleCauldronAction(drinkBox)
	if drinkBox.Box == nil || !drinkBox.Box.Statement {
		t.Fatal("drink message set no statement box")
	}
	complete := &game.NpcDialogueActionEvent{Player: p, NPCID: hettyNPCID, StepID: witchsCompleteStep}
	w.handleCauldronAction(complete)
	if !w.quest.IsComplete(p) {
		t.Fatal("quest not complete after the drink")
	}
	if !complete.Handled || !complete.End {
		t.Fatal("completion action not handled/ended")
	}
	if got := session.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if got := p.Skills().Experience(game.SkillMagic); got < witchsMagicXP {
		t.Fatalf("magic XP = %d, want >= %d", got, witchsMagicXP)
	}
}

func TestWitchsCauldronMissLine(t *testing.T) {
	h := newHarness(t)
	w := witchsOf(h)
	p, _ := newTestPlayer("witchmiss")
	started := false
	h.startHandled = func(req *game.StartNamedRequest) { started = true }
	if !w.handleCauldronClick(&plugins.ObjectInteractionEvent{Player: p, ObjectID: hettyCauldronObjectID}) {
		t.Fatal("cauldron click not claimed")
	}
	if started {
		t.Fatal("drink transcript started before the hand-in")
	}
	if dm := p.GetDialogueManager(); dm == nil || !dm.IsActive() {
		t.Fatal("miss line dialogue not active")
	}
}

func TestWitchsRatTailDrop(t *testing.T) {
	h := newHarness(t)
	w := witchsOf(h)
	p, _ := newTestPlayer("witchrat")
	var dropped []game.Item
	var dropLoc game.Location
	orig := game.Hooks.DropGroundItem
	game.Hooks.DropGroundItem = func(item game.Item, loc game.Location, owner *game.Player) {
		dropped = append(dropped, item)
		dropLoc = loc
	}
	defer func() { game.Hooks.DropGroundItem = orig }()

	rat := game.NewNPC(1020, game.Location{X: 3000, Y: 3200, Z: 0})
	death := &plugins.NpcDeathEvent{Killer: p, NPC: rat, NpcID: 1020, Location: rat.Location()}

	// Not started: no drop.
	w.handleRatDeath(death)
	if len(dropped) != 0 {
		t.Fatal("tail dropped before the quest started")
	}
	w.quest.SetStage(p, witchsStageStarted)
	w.handleRatDeath(death)
	if len(dropped) != 1 || dropped[0].ID() != ratsTailItemID {
		t.Fatalf("dropped = %v, want one rat's tail", dropped)
	}
	if dropLoc.X != 3000 || dropLoc.Y != 3200 {
		t.Fatalf("drop location = %v", dropLoc)
	}
	// A tail already carried: no second drop.
	p.Inventory().Add(game.NewItem(ratsTailItemID, 1), true)
	w.handleRatDeath(death)
	if len(dropped) != 1 {
		t.Fatal("tail dropped while one is carried")
	}
	// A non-rat: no drop.
	p.Inventory().DeleteNumber(ratsTailItemID, 1)
	w.handleRatDeath(&plugins.NpcDeathEvent{Killer: p, NPC: rat, NpcID: 9999, Location: rat.Location()})
	if len(dropped) != 1 {
		t.Fatal("tail dropped from a non-rat")
	}
}

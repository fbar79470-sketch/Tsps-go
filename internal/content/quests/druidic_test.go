// Druidic Ritual tests: the variant/condition matrix
// for both druids, the start hook, the gathering
// advance, the meat hand-in, the cauldron dipping, and
// completion.
package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func druidicOf(h *harness) *druidic {
	return &druidic{rt: h.rt, quest: h.rt.questByKey("druidic_ritual")}
}

func giveEnchantedMeats(p *game.Player) {
	for _, itemID := range druidicEnchantedMeats {
		p.Inventory().Add(game.NewItem(itemID, 1), true)
	}
}

func TestDruidicVariantMatrix(t *testing.T) {
	h := newHarness(t)
	d := druidicOf(h)
	p, _ := newTestPlayer("druidicvariant")
	kaq := func() *plugins.NpcDialogueContext {
		return &plugins.NpcDialogueContext{Player: p, NpcID: kaqemeexNPCID}
	}
	san := func() *plugins.NpcDialogueContext {
		return &plugins.NpcDialogueContext{Player: p, NpcID: sanfewNPCID}
	}
	choice := d.selectVariant(kaq())
	if choice == nil || choice.Page != "Druidic Ritual" || choice.Variant != "starting-the-quest" {
		t.Fatalf("kaqemeex stage 0 = %+v", choice)
	}
	if got := d.selectVariant(san()); got != nil {
		t.Fatalf("sanfew stage 0 = %+v, want nil", got)
	}
	d.quest.SetStage(p, druidicStageStarted)
	choice = d.selectVariant(kaq())
	if choice == nil || choice.Variant != "starting-the-quest-talking-to-kaqemeex-again" {
		t.Fatalf("kaqemeex started = %+v", choice)
	}
	choice = d.selectVariant(san())
	if choice == nil || choice.Variant != "talking-to-sanfew" {
		t.Fatalf("sanfew started = %+v", choice)
	}
	d.quest.SetStage(p, druidicStageGathering)
	choice = d.selectVariant(san())
	if choice == nil || choice.Variant != "gathering-the-ingredients" {
		t.Fatalf("sanfew gathering = %+v", choice)
	}
	d.quest.SetStage(p, druidicStageReturn)
	choice = d.selectVariant(kaq())
	if choice == nil || choice.Variant != "finishing-up" {
		t.Fatalf("kaqemeex return = %+v", choice)
	}
	choice = d.selectVariant(san())
	if choice == nil || choice.Page != "Sanfew" || choice.Variant != "after-druidic-ritual" {
		t.Fatalf("sanfew return = %+v", choice)
	}
	d.quest.SetStage(p, druidicStageComplete)
	choice = d.selectVariant(kaq())
	if choice == nil || choice.Page != "Kaqemeex" || choice.Variant != "after-druidic-ritual" {
		t.Fatalf("kaqemeex complete = %+v", choice)
	}
	if got := d.selectVariant(san()); got != nil {
		t.Fatalf("sanfew complete = %+v, want nil", got)
	}
}

func TestDruidicConditions(t *testing.T) {
	h := newHarness(t)
	d := druidicOf(h)
	p, _ := newTestPlayer("druidicconditions")
	ask := func(text string) *bool {
		return d.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: sanfewNPCID},
			Text:               text,
		})
	}
	if got := ask("If the player doesn't have all four meats:"); got == nil || !*got {
		t.Fatalf("not all meats = %v, want true", got)
	}
	if got := ask("If the player does have all four meats:"); got == nil || *got {
		t.Fatalf("all meats = %v, want false", got)
	}
	if got := ask("Raw chicken:"); got == nil || *got {
		t.Fatalf("raw chicken = %v, want false", got)
	}
	p.Inventory().Add(game.NewItem(rawChickenItemID, 1), true)
	if got := ask("Raw chicken:"); got == nil || !*got {
		t.Fatalf("raw chicken (held) = %v, want true", got)
	}
	giveEnchantedMeats(p)
	if got := ask("If the player does have all four meats:"); got == nil || !*got {
		t.Fatalf("all meats (held) = %v, want true", got)
	}
	// Kaqemeex's conditions are not answered here.
	other := d.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: kaqemeexNPCID},
		Text:               "If the player's combat level is lower than 10:",
	})
	if other != nil {
		t.Fatalf("kaqemeex condition = %v, want nil", other)
	}
}

func TestDruidicFlow(t *testing.T) {
	h := newHarness(t)
	d := druidicOf(h)
	p, session := newTestPlayer("druidicflow")

	// The start hook commits the stage at once.
	d.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: kaqemeexNPCID, Hook: druidicStartHook})
	if got := d.quest.GetStage(p); got != druidicStageStarted {
		t.Fatalf("stage = %d, want 1", got)
	}
	if got := session.GetVarp(druidicVarp); got != druidicStageStarted {
		t.Fatalf("varp 80 = %d, want 1", got)
	}

	// Sanfew's acceptance line needs the Druidic Ritual
	// page in the conversation.
	line := &game.NpcDialogueLineEvent{Player: p, NPCID: sanfewNPCID, Text: "Ok, I'll do that then."}
	d.handleLine(line)
	if got := d.quest.GetStage(p); got != druidicStageStarted {
		t.Fatalf("stage after page-less line = %d, want 1", got)
	}
	line.Pages = []game.TranscriptPageRef{{Page: druidicPage}}
	d.handleLine(line)
	if got := d.quest.GetStage(p); got != druidicStageGathering {
		t.Fatalf("stage = %d, want 2", got)
	}

	// Dipping before gathering refuses; during gathering
	// it enchants.
	p.Inventory().Add(game.NewItem(rawBeefItemID, 1), true)
	dip := &plugins.ItemOnObjectEvent{Player: p, ObjectID: cauldronOfThunderObjectID, ItemID: rawBeefItemID}
	d.handleItemOnCauldron(dip)
	if !dip.Handled || p.Inventory().GetAmount(enchantedBeefItemID) != 1 {
		t.Fatal("raw beef not enchanted")
	}
	if !session.hasMessage("You dip the raw meat into the Cauldron of Thunder.") {
		t.Fatalf("dip message missing: %v", session.messages)
	}
	other := &plugins.ItemOnObjectEvent{Player: p, ObjectID: cauldronOfThunderObjectID, ItemID: eggItemID}
	d.handleItemOnCauldron(other)
	if other.Handled {
		t.Fatal("non-meat dip claimed")
	}

	// The hand-in condition consumes the meats (the
	// dipped beef is already in hand).
	handIn := &game.NpcDialogueConditionEvent{
		Player: p, NPCID: sanfewNPCID, StepID: druidicHandInStep,
		Text: "If the player does have all four meats:",
	}
	d.handleCondition(handIn)
	if got := d.quest.GetStage(p); got != druidicStageGathering {
		t.Fatalf("stage after partial hand-in = %d, want 2", got)
	}
	for _, itemID := range []int{enchantedRatItemID, enchantedBearItemID, enchantedChickenID} {
		p.Inventory().Add(game.NewItem(itemID, 1), true)
	}
	d.handleCondition(handIn)
	if got := d.quest.GetStage(p); got != druidicStageReturn {
		t.Fatalf("stage = %d, want 3", got)
	}
	for _, itemID := range druidicEnchantedMeats {
		if got := p.Inventory().GetAmount(itemID); got != 0 {
			t.Fatalf("meat %d after hand-in = %d, want 0", itemID, got)
		}
	}

	// Kaqemeex's finishing action completes the quest.
	complete := &game.NpcDialogueActionEvent{Player: p, NPCID: kaqemeexNPCID, StepID: druidicCompleteStep}
	d.handleAction(complete)
	if !d.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := session.GetVarp(questPointsVarp); got != druidicQuestPoints {
		t.Fatalf("quest points = %d, want 4", got)
	}
	if got := p.Skills().Experience(game.SkillHerblore); got < druidicHerbloreXP {
		t.Fatalf("herblore XP = %d, want >= %d", got, druidicHerbloreXP)
	}
}

func TestDruidicDipRefusalAndJournal(t *testing.T) {
	h := newHarness(t)
	d := druidicOf(h)
	p, session := newTestPlayer("druidicdip")
	p.Inventory().Add(game.NewItem(rawRatMeatItemID, 1), true)
	dip := &plugins.ItemOnObjectEvent{Player: p, ObjectID: cauldronOfThunderObjectID, ItemID: rawRatMeatItemID}
	d.handleItemOnCauldron(dip)
	if !dip.Handled || !session.hasMessage("You have no reason to dip that in the cauldron.") {
		t.Fatalf("dip before gathering = handled %v messages %v", dip.Handled, session.messages)
	}
	lines := druidicJournal(p, d.quest, druidicStageGathering, nil)
	if len(lines) != 7 || lines[3] != "Enchanted beef" {
		t.Fatalf("gathering journal = %v", lines)
	}
	p.Inventory().Add(game.NewItem(enchantedRatItemID, 1), true)
	lines = druidicJournal(p, d.quest, druidicStageGathering, nil)
	if lines[4] != "<str>Enchanted rat meat</str>" {
		t.Fatalf("journal rat line = %q", lines[4])
	}
}

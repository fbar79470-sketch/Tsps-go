package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestPhase163RovingElvesFullRun(t *testing.T) {
	h := newP163Harness(t)
	p, _ := newTestPlayer("rovingtest")
	r := h.roving

	// Start hook needs Regicide, then Waterfall Quest.
	hook := &game.NpcDialogueHookEvent{Player: p, NPCID: rovingIslwynNPC, Hook: rovingStartHook}
	r.handleHook(hook)
	if r.stage(p) != 0 {
		t.Fatal("started without Regicide")
	}
	h.completeStub(p, "regicide")
	r.handleHook(hook)
	if r.stage(p) != 0 {
		t.Fatal("started without Waterfall Quest")
	}
	h.completeStub(p, "waterfall_quest")
	r.handleHook(hook)
	if r.stage(p) != rovingStageStarted {
		t.Fatalf("stage after start = %d", r.stage(p))
	}

	// Eluned talk advances to 2 via variant selection.
	if got := p163Variant(r.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: rovingElunedNPC,
	})); !strings.Contains(got, "eluned") {
		t.Fatalf("Eluned variant = %q", got)
	}
	if r.stage(p) != rovingStageEluned {
		t.Fatalf("stage after Eluned = %d", r.stage(p))
	}

	// Pebble on tombstone enters; seed pickup advances.
	r.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: rovingPebbleItem, ObjectID: rovingTombstoneObj,
	})
	if p.Location() != rovingTombEntry {
		t.Fatalf("tomb entry loc = %v", p.Location())
	}
	r.handleSeedPickup(&plugins.GroundItemPickupEvent{Player: p, GroundItemID: rovingOldSeedItem})
	if r.stage(p) != rovingStageSeed {
		t.Fatalf("stage after seed = %d", r.stage(p))
	}
	p.Inventory().Adds(rovingOldSeedItem, 1)
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: rovingElunedNPC, StepID: rovingHandSeedStep})
	if p81Has(p, rovingOldSeedItem, 1) {
		t.Fatal("old seed not handed over")
	}
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: rovingElunedNPC, StepID: rovingReceiveStep})
	if r.stage(p) != rovingStageEnchanted || !p81Has(p, rovingEnchantedSeedItem, 1) {
		t.Fatal("enchanted seed not received")
	}

	// Plant: needs spade, then the chalice cavern.
	plant := &plugins.PluginItemActionEvent{Player: p, ItemID: rovingEnchantedSeedItem, Option: "Plant"}
	r.handleItemAction(plant)
	if r.stage(p) != rovingStageEnchanted {
		t.Fatal("planted without spade")
	}
	p.Inventory().Adds(rovingSpadeItem, 1)
	r.handleItemAction(plant)
	if r.stage(p) != rovingStageEnchanted {
		t.Fatal("planted outside chalice cavern")
	}
	p.SetLocation(game.Location{X: 2603, Y: 9908, Z: 0})
	r.handleItemAction(plant)
	if r.stage(p) != rovingStagePlanted || p81Has(p, rovingEnchantedSeedItem, 1) {
		t.Fatal("seed not planted")
	}

	// Choose shield, complete.
	r.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: rovingIslwynNPC, Option: "I'll take the crystal shield.",
	})
	if r.chosenReward(p) != rovingCrystalShieldItem {
		t.Fatal("shield reward not chosen")
	}
	strengthBefore := p.Skills().Experience(game.SkillStrength)
	r.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: rovingIslwynNPC, StepID: rovingCompleteStep})
	if r.stage(p) != rovingStageComplete {
		t.Fatalf("stage after complete = %d", r.stage(p))
	}
	if got := p.Skills().Experience(game.SkillStrength) - strengthBefore; got != rovingStrengthXP {
		t.Fatalf("Strength XP = %d, want %d", got, rovingStrengthXP)
	}
	if lines := r.buildJournal(p, r.quest, r.stage(p), nil); len(lines) == 0 ||
		!strings.Contains(lines[len(lines)-1], "QUEST COMPLETE") {
		t.Fatalf("complete journal = %v", lines)
	}

	// Mourning's End condition fails closed (Part I unported).
	cond := &plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: rovingIslwynNPC},
		Text:               "If the player is without the requirements for Mourning's End:",
	}
	if answer := r.answerCondition(cond); answer == nil || !*answer {
		t.Fatal("mourning condition should fail closed")
	}
}

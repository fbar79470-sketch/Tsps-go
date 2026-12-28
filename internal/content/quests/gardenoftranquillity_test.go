package quests

import (
	"testing"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestPhase161BGardenStartTestAndGarden(t *testing.T) {
	h := newP161bHarness(t)
	p, _ := newTestPlayer("gardentest")
	g := h.garden
	now := time.Unix(1700000000, 0)
	g.now = func() time.Time { return now }

	// Requirements: 25 Farming + Creature of Fenkenstrain.
	g.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: gardenEllamariaNPC, Hook: gardenStartHook})
	if g.stage(p) != 0 {
		t.Fatal("started without requirements")
	}
	p161bSetLevel(p, game.SkillFarming, 25)
	h.rt.questByKey("creature_of_fenkenstrain").SetStage(p, 100)
	g.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: gardenEllamariaNPC, Hook: gardenStartHook})
	if g.stage(p) != gardenStageSent {
		t.Fatalf("stage = %d", g.stage(p))
	}
	g.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: gardenEllamariaNPC, StepID: "m-VVpe"})
	if !p81Has(p, gardenListItem, 1) {
		t.Fatal("list not given")
	}
	// WOM: ring wanted, test fails first, retake passes.
	g.handleConditionEvent(&game.NpcDialogueConditionEvent{Player: p, NPCID: 2108, StepID: "IvLJx8"})
	if g.stage(p) != gardenStageRing {
		t.Fatal("ring stage not reached")
	}
	p.Inventory().Adds(gardenRingItem, 1)
	g.handleConditionEvent(&game.NpcDialogueConditionEvent{Player: p, NPCID: 2108, StepID: "uBaVsz"})
	if g.stage(p) != gardenStageFailed {
		t.Fatal("first test should fail")
	}
	g.handleConditionEvent(&game.NpcDialogueConditionEvent{Player: p, NPCID: 2108, StepID: "p6_fVN"})
	if g.stage(p) != gardenStageBuilding || !p81Has(p, gardenRingAItem, 1) {
		t.Fatal("retake/ring activation failed")
	}
	if got := p161bVariant(g.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: gardenEllamariaNPC})); got == "" {
		t.Fatal("empty Ellamaria variant")
	}

	// Gardener seed hand-outs.
	g.handleNpcInteraction(&plugins.NpcInteractionEvent{Player: p, NpcID: gardenElstanNPC, Action: "Talk-to"})
	p.Inventory().Adds(gardenMarigoldsItem, 1)
	g.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: gardenElstanNPC, StepID: "StZldH"})
	if !p81Has(p, gardenDelphiniumSeed, 4) || g.vget(p, gvElstan) != 4 {
		t.Fatal("Elstan hand-out failed")
	}
	g.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: gardenLyraNPC, StepID: "_FjB0S"})
	g.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: gardenKragenNPC, StepID: "b3RCCp"})
	g.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: gardenDantaeraNPC, StepID: "qr_hUI"})
	if !p81Has(p, gardenOrchidPinkSeed, 3) || !p81Has(p, gardenSnowdropSeed, 4) || !p81Has(p, gardenShootItem, 1) {
		t.Fatal("gardener seeds missing")
	}
	// Rose seeds from bushes.
	for _, obj := range []int{9260, 9261, 9262} {
		g.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: obj, Option: "pick"})
	}
	g.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: gardenAlthricNPC, StepID: "eMqaFw"})
	g.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: gardenAlthricNPC, StepID: "3mb09S"})
	g.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: gardenAlthricNPC, StepID: "eYOoGS"})
	// Trim spare seeds so the cure chain fits the pack.
	for _, seed := range []int{gardenDelphiniumSeed, gardenSnowdropSeed, gardenRoseRedSeed,
		gardenRoseWhiteSeed, gardenRosePinkSeed} {
		p.Inventory().DeleteNumber(seed, 3)
	}
	p.Inventory().DeleteNumber(gardenOrchidPinkSeed, 2)
	p.Inventory().DeleteNumber(gardenOrchidYellSeed, 2)
	// Vine seeds via strong cure chain.
	p.Inventory().Adds(gardenEssenceItem, 1)
	p.Inventory().Adds(gardenPestleItem, 1)
	p.Inventory().Adds(gardenHammerItem, 1)
	p.Inventory().Adds(gardenPlantCureItem, 2)
	g.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: gardenPestleItem, UsedWithItemID: gardenEssenceItem})
	g.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: gardenHammerItem, UsedWithItemID: gardenShardsItem})
	g.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: gardenDustItem, UsedWithItemID: gardenPlantCureItem})
	if !p81Has(p, gardenStrongCureItem, 1) {
		t.Fatal("strong cure not crafted")
	}
	g.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: 9254, ItemID: gardenPlantCureItem})
	g.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: 9254, ItemID: gardenStrongCureItem})
	g.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: gardenBernaldNPC, StepID: "i06M8V"})
	if !p81Has(p, gardenVineSeed, 4) {
		t.Fatal("vine seeds missing")
	}
	// Sapling.
	p.Inventory().Adds(gardenFilledPotItem, 1)
	g.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: gardenShootItem, UsedWithItemID: gardenFilledPotItem})
	p.Inventory().Adds(5333, 1) // watering can
	g.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: gardenShootPottedItem, UsedWithItemID: 5333})
	if !p81Has(p, gardenSaplingItem, 1) {
		t.Fatal("sapling not grown")
	}

	// Plant every patch, advance time, refresh.
	for _, patch := range gardenPatches {
		if !p81Has(p, patch.seed, 1) {
			p.Inventory().Adds(patch.seed, 1)
		}
		g.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: patch.object, ItemID: patch.seed})
		if g.vget(p, patch.varbit) < patch.planted {
			t.Fatalf("patch %d not planted", patch.varbit)
		}
	}
	now = now.Add(16 * time.Minute)
	g.refreshGrowth(p)
	if g.unfinished(p) != 0 {
		t.Fatalf("unfinished = %d", g.unfinished(p))
	}

	// Statues via trolley.
	p.Inventory().Adds(gardenTrolleyItem, 1)
	g.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: 9250, ItemID: gardenTrolleyItem})
	g.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: 9253, ItemID: gardenTrolleyItem})
	g.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: 9251, ItemID: gardenTrolleyItem})
	g.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p, ObjectID: 9252, ItemID: gardenTrolleyItem})
	if !g.statuesPlaced(p) {
		t.Fatal("statues not placed")
	}
	g.checkGarden(p)
	if g.stage(p) != gardenStageFetch {
		t.Fatalf("fetch stage = %d", g.stage(p))
	}
	// Roald + completion.
	if got := p161bVariant(g.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: 1399})); got != "talking-to-king-roald" {
		t.Fatalf("Roald variant = %q", got)
	}
	g.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: gardenEllamariaNPC, StepID: "SqRZd7"})
	if !g.quest.IsComplete(p) || !p81Has(p, gardenAcornItem, 1) || !p81Has(p, gardenGuamSeedItem, 5) {
		t.Fatal("garden not complete / rewards missing")
	}
	if lines := g.buildJournal(p, g.quest, gardenStageComplete, nil); len(lines) == 0 {
		t.Fatal("empty journal")
	}
	// Ring in well round-trip on a second player.
	p2, _ := newTestPlayer("gardenwell")
	g.quest.SetStage(p2, gardenStageBuilding)
	p2.Inventory().Adds(gardenRingAItem, 1)
	g.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p2, ObjectID: 884, ItemID: gardenRingAItem})
	if g.vget(p2, gvRingWell) != 1 {
		t.Fatal("ring not in well")
	}
	p2.Inventory().Adds(gardenFishingRodItem, 1)
	g.handleItemOnObject(&plugins.ItemOnObjectEvent{Player: p2, ObjectID: 884, ItemID: gardenFishingRodItem})
	if !p81Has(p2, gardenRingAItem, 1) {
		t.Fatal("ring not retrieved")
	}
}

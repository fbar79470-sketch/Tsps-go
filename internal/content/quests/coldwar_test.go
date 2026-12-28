package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestPhase161BColdWarFullRun(t *testing.T) {
	h := newP161bHarness(t)
	p, _ := newTestPlayer("coldtest")
	c := h.cold
	c.random = func(n int) int { return 1 } // greeting = Cheer x3

	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: coldLarryZoo, StepID: "919VsK"})
	if c.stage(p) != 0 {
		t.Fatal("started without requirements")
	}
	p161bSetLevel(p, game.SkillHunter, 10)
	p161bSetLevel(p, game.SkillAgility, 30)
	p161bSetLevel(p, game.SkillCrafting, 30)
	p161bSetLevel(p, game.SkillConstruction, 34)
	p161bSetLevel(p, game.SkillThieving, 15)
	c.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: coldLarryZoo, Option: "Okay, why not!"})
	if c.stage(p) != coldStageStarted {
		t.Fatalf("stage = %d", c.stage(p))
	}
	if got := p161bVariant(c.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: coldLarryZoo})); !strings.Contains(got, "materials") {
		t.Fatalf("Larry variant = %q", got)
	}

	// Iceberg hide.
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: coldLarryZoo, StepID: "_0WHki"})
	p.Inventory().Adds(coldOakPlankItem, 10)
	p.Inventory().Adds(coldNailsItem, 10)
	p.Inventory().Adds(coldHammerItem, 1)
	p.Inventory().Adds(coldSpadeItem, 1)
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 21179, Option: "build"})
	if c.stage(p) != coldStageHideBuilt {
		t.Fatal("hide not built")
	}
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 21180, Option: "cover"})
	if c.stage(p) != coldStageHideCover {
		t.Fatal("hide not covered")
	}
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 21181, Option: "observe"})
	if c.stage(p) != coldStageObserved {
		t.Fatal("penguins not observed")
	}
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: coldLarryIce, StepID: "_0I9uW"})
	if c.stage(p) != coldStagePlanned || !p81Has(p, coldBookItem, 1) {
		t.Fatal("plan/book failed")
	}

	// Suit craft + wind.
	p.Inventory().Adds(coldPlankItem, 1)
	p.Inventory().Adds(coldSilkItem, 1)
	p.Inventory().Adds(coldClockworkItem, 1)
	c.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: coldBookItem, UsedWithItemID: coldPlankItem})
	if c.stage(p) != coldStageSuit || !p81Has(p, coldSuitItem, 1) {
		t.Fatal("suit not crafted")
	}
	c.handleItemAction(&plugins.PluginItemActionEvent{Player: p, ItemID: coldSuitItem, Option: "Wind"})
	if !c.inSuit(p) {
		t.Fatal("not in suit")
	}

	// Zoo greeting via prompt callback path (direct success).
	c.quest.SetStage(p, coldStageZooTest)
	c.greetingSucceeded(p, "zoo")
	if c.stage(p) != coldStageZooReport {
		t.Fatal("zoo greeting failed")
	}
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: 845, StepID: "QokytE"})
	if !p81Has(p, coldReportArdItem, 1) {
		t.Fatal("ardougne report missing")
	}
	c.quest.SetStage(p, coldStageLumbridge)
	c.greetingSucceeded(p, "sheep")
	if c.stage(p) != coldStageSheepGreet {
		t.Fatal("sheep greeting failed")
	}
	p.Inventory().Adds(coldRawCodItem, 1)
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: 845, StepID: "nLiz6A"})
	if c.stage(p) != coldStagePhrase {
		t.Fatal("phrase not learned")
	}
	c.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: 732, Option: "Warn Fred"})
	if c.stage(p) != coldStageFredDone || p81Attr(p, coldAttrFarmer) != 2 {
		t.Fatal("Fred step failed")
	}
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: 731, StepID: "xyEjEU"})
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: coldLarryFarm, StepID: "Ws0sJV"})
	if c.stage(p) != coldStageEntry {
		t.Fatal("entry stage failed")
	}

	// KGP ID via Noodle trade items.
	c.greetingSucceeded(p, "kgp")
	if c.stage(p) != coldStageAskID {
		t.Fatal("kgp greeting failed")
	}
	c.handleNpcInteraction(&plugins.NpcInteractionEvent{Player: p, NpcID: 844, Action: "Talk-to"})
	if c.stage(p) != coldStageTrading {
		t.Fatal("trading stage failed")
	}
	p.Inventory().Adds(coldSwampTarItem, 1)
	p.Inventory().Adds(coldFeatherItem, 5)
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: 844, StepID: "s3yToC"})
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: 844, StepID: "60XoJz"})
	if c.stage(p) != coldStageID || !p81Has(p, coldKgpIDItem, 1) {
		t.Fatal("ID not obtained")
	}
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: 841, StepID: "qMwHHN"})
	if c.stage(p) != coldStageEntered {
		t.Fatal("not entered")
	}
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: 841, StepID: "HeyQcq"})
	if c.stage(p) != coldStageDebriefed {
		t.Fatal("debrief failed")
	}

	// Course hops + army + bards.
	for i := 0; i < 10; i++ {
		c.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 21095, Option: "climb"})
	}
	if c.stage(p) != coldStageCourse {
		t.Fatalf("course stage = %d", c.stage(p))
	}
	c.quest.SetStage(p, coldStageArmy)
	c.handleNpcInteraction(&plugins.NpcInteractionEvent{Player: p, NpcID: 839, Action: "Talk-to"})
	if c.stage(p) != coldStageBards {
		t.Fatal("bards stage failed")
	}
	p.Inventory().Adds(coldMahoganyItem, 1)
	p.Inventory().Adds(coldLeatherItem, 1)
	c.handleItemOnItem(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: coldMahoganyItem, UsedWithItemID: coldLeatherItem})
	p.Inventory().Adds(coldCowbellsItem, 1)
	if !p81Has(p, coldBongosItem, 1) {
		t.Fatal("bongos not made")
	}
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: 839, StepID: "sPTOfL"})
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: 839, StepID: "imIvkM"})
	if c.stage(p) != coldStageBardsDone {
		t.Fatal("bards not done")
	}

	// War room, icelords, escape, complete.
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 21160, Option: "open",
		Location: game.Location{X: 2671, Y: 10418, Z: 0}})
	if c.stage(p) != coldStageCaught {
		t.Fatalf("caught stage = %d", c.stage(p))
	}
	for i := 0; i < 3; i++ {
		npc := game.NewNPC(852+i, coldIcelordCage)
		c.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: npc, NpcID: npc.ID})
	}
	if c.stage(p) != coldStageEscaped {
		t.Fatal("not escaped")
	}
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: coldLarryIce, StepID: "hqkqI9"})
	if !c.quest.IsComplete(p) {
		t.Fatal("cold war not complete")
	}
	if lines := c.buildJournal(p, c.quest, coldStageComplete, nil); len(lines) == 0 {
		t.Fatal("empty journal")
	}
	ans := c.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: coldLarryZoo}, StepID: "ckTrSI"})
	if ans == nil || *ans {
		t.Fatal("requirements condition wrong")
	}
}

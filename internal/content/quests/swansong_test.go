package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestPhase164SwanSongFullRun(t *testing.T) {
	h := newP164aHarness(t)
	p, _ := newTestPlayer("swantest")
	p.SetItemDefinitions(p164aItemDefs{})
	swan := h.swan

	// Requirements: 100 QP, two quests, six skills.
	startLine := &game.NpcDialogueLineEvent{
		Player: p, NPCID: swanHermanNPC,
		Text: "Yes, that's right. And do watch out for the sea trolls!",
	}
	swan.handleLine(startLine)
	if swan.stage(p) != 0 {
		t.Fatal("started without requirements")
	}
	p.SetAttribute(questPointsAttribute, swanRequiredQP)
	h.completeStub(p, "one_small_favour")
	h.completeStub(p, "garden_of_tranquillity")
	for _, req := range swanRequiredSkills {
		p164aSetLevel(p, req.skill, req.level)
	}
	swan.handleLine(startLine)
	if swan.stage(p) != swanStageStarted {
		t.Fatalf("stage after start = %d", swan.stage(p))
	}

	// Wise Old Man wants runes; hand them over.
	swan.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 2108,
		Text: "Right, 5 Blood runes, 10 Lava runes and 10 Mist runes.",
	})
	if swan.stage(p) != swanStageRunes {
		t.Fatalf("stage after runes request = %d", swan.stage(p))
	}
	p.Inventory().Adds(swanBloodRuneItem, 5)
	p.Inventory().Adds(swanLavaRuneItem, 10)
	p.Inventory().Adds(swanMistRuneItem, 10)
	swan.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 2108, StepID: "wRvY4K",
	})
	if swan.stage(p) != swanStageColony || swanHasRunes(p) {
		t.Fatal("runes not consumed / stage wrong")
	}

	// Colony battle: eight trolls, then enter.
	swan.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 2112,
		Text: "Excellent. I think this little tunnel will lead us there...",
	})
	if swan.stage(p) != swanStageBattle || len(swan.battle[p]) != 8 {
		t.Fatalf("battle stage/spawns = %d/%d", swan.stage(p), len(swan.battle[p]))
	}
	for len(swan.battle[p]) > 0 {
		npc := swan.battle[p][0]
		swan.handleNpcDeath(&plugins.NpcDeathEvent{
			Killer: p, NPC: npc, NpcID: swanTrollNPC,
		})
	}
	if swan.flag(p, swanTrollsLeftAttr) != 0 {
		t.Fatal("trolls left not zero")
	}
	swan.handleZoneEnter(&plugins.ZoneEvent{Player: p})
	if swan.stage(p) != swanStageInside {
		t.Fatalf("stage inside = %d", swan.stage(p))
	}
	swan.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: swanHermanNPC, Text: "Yes, yes... now please excuse us.",
	})
	if swan.stage(p) != swanStageJobs {
		t.Fatalf("stage jobs = %d", swan.stage(p))
	}

	// Franklin: logs, light, five sheets, five walls.
	swan.setFlag(p, swanFranklinMetAttr, 1)
	p.Inventory().Adds(swanLogsItem, 1)
	p.Inventory().Adds(swanTinderboxItem, 1)
	swan.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: swanLogsItem, ObjectID: swanFireboxObj,
	})
	swan.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: swanTinderboxItem, ObjectID: swanFireboxObj,
	})
	if swan.flag(p, swanFireboxLitAttr) == 0 {
		t.Fatal("firebox not lit")
	}
	p.Inventory().Adds(swanIronBarItem, 5)
	for i := 0; i < 5; i++ {
		swan.handleItemOnObject(&plugins.ItemOnObjectEvent{
			Player: p, ItemID: swanIronBarItem, ObjectID: swanPressObject,
		})
	}
	if swanSheetCount(p) != 5 {
		t.Fatalf("sheets = %d, want 5", swanSheetCount(p))
	}
	for _, tile := range swanWallTiles {
		swan.handleItemOnObject(&plugins.ItemOnObjectEvent{
			Player: p, ItemID: swanIronSheetItem,
			ObjectID: swanWallObject, Location: tile,
		})
	}
	if !swan.franklinDone(p) {
		t.Fatal("Franklin job not done")
	}

	// Arnold: catch, cook and hand in five monkfish.
	swan.setFlag(p, swanArnoldMetAttr, 1)
	p.Inventory().Adds(swanNetItem, 1)
	for i := 0; i < 5; i++ {
		if !swan.handleFishingSpot(&plugins.NpcInteractionEvent{
			Player: p, NpcID: swanFishingSpot, Action: "Net",
		}) {
			t.Fatal("fishing spot not claimed")
		}
		swan.handleItemOnObject(&plugins.ItemOnObjectEvent{
			Player: p, ItemID: swanFreshFishItem, ObjectID: swanRangeObject,
		})
	}
	if swanCookedCount(p) != 5 {
		t.Fatalf("cooked = %d, want 5", swanCookedCount(p))
	}
	swan.handleConditionChosen(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: swanArnoldNPC, StepID: "QvhCb6",
	})
	if !swan.arnoldDone(p) || swan.stage(p) != swanStageJobsDone {
		t.Fatalf("jobs stage = %d", swan.stage(p))
	}

	// Herman -> Frumscone -> Malignius bones -> crafter.
	swan.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: swanHermanNPC, Text: "Yes, please hurry!",
	})
	if swan.stage(p) != swanStageArmy {
		t.Fatalf("stage army = %d", swan.stage(p))
	}
	swan.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: swanFrumsconeNPC,
		Option: "I'll see what the necromancer needs me to do.",
	})
	if swan.stage(p) != swanStageMalign {
		t.Fatalf("stage malignius = %d", swan.stage(p))
	}
	p.Inventory().Adds(swanBonesItem, 7)
	swan.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: swanMaligniusNPC, StepID: "MpGLgS",
	})
	if swan.flag(p, swanBonesGivenAttr) != 7 || p81Has(p, swanBonesItem, 1) {
		t.Fatal("bones not handed in")
	}
	swan.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: swanCrafterNPC,
		Text: "Yeah, yeah. You need to chill out more, dude.",
	})
	if swan.stage(p) != swanStageCrafter {
		t.Fatalf("stage crafter = %d", swan.stage(p))
	}

	// Pot + lid for bone seeds, teleport, queen, complete.
	p.Inventory().Adds(swanPotItem, 1)
	p.Inventory().Adds(swanPotLidItem, 1)
	swan.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: swanMaligniusNPC, StepID: "v_BJCt",
	})
	if swan.stage(p) != swanStageSeeds || !p81Has(p, swanBoneSeedsItem, 1) {
		t.Fatal("bone seeds not received")
	}
	swan.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: swanMaligniusNPC, StepID: "wy4re3",
	})
	if p.Location() != swanLandingTile {
		t.Fatalf("landing = %v", p.Location())
	}
	swan.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: swanHermanNPC, StepID: "3yw1h6",
	})
	if swan.stage(p) != swanStageQueen || swan.queens[p] == nil {
		t.Fatal("queen fight not started")
	}
	swan.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: swan.queens[p], NpcID: swanQueenNPC,
	})
	if swan.stage(p) != swanStageQueenOK {
		t.Fatalf("stage after queen = %d", swan.stage(p))
	}
	fishingBefore := p.Skills().Experience(game.SkillFishing)
	swan.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: swanHermanNPC, StepID: "RV_XI6",
	})
	if swan.stage(p) != swanStageComplete {
		t.Fatalf("stage complete = %d", swan.stage(p))
	}
	if got := p.Inventory().GetAmount(swanCoinsItem); got != 25000 {
		t.Fatalf("coins = %d, want 25000", got)
	}
	if got := p.Skills().Experience(game.SkillFishing) - fishingBefore; got != 50000 {
		t.Fatalf("Fishing XP = %d, want 50000", got)
	}
	if got := swan.quest.VarbitValue(swan.stage(p), p); got != 200 {
		t.Fatalf("complete wire value = %d, want 200", got)
	}
	if lines := swan.buildJournal(p, swan.quest, swan.stage(p), nil); len(lines) == 0 ||
		!strings.Contains(lines[len(lines)-1], "QUEST COMPLETE") {
		t.Fatalf("complete journal = %v", lines)
	}
}

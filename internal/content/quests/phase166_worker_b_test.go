package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 166 worker B: Beneath Cursed Sands, Monkey
// Madness II and Secrets of the North, driven directly
// through their handlers on fresh runtimes (registration
// wiring is the coordinator's).

func p166bStage(t *testing.T, q *Quest, p *game.Player, want int, what string) {
	t.Helper()
	if got := q.GetStage(p); got != want {
		t.Fatalf("%s: stage = %d, want %d", what, got, want)
	}
}

func p166bHas(t *testing.T, p *game.Player, itemID int, what string) {
	t.Helper()
	if got := p.Inventory().GetAmount(itemID); got < 1 {
		t.Fatalf("%s: item %d amount = %d, want >= 1", what, itemID, got)
	}
}

func p166bPoints(p *game.Player) int {
	return attrInt(p.GetAttribute(questPointsAttribute))
}

func p166bAdvanceTasks(h *questTestHarness, cycles int64) {
	for cycle := int64(1); cycle <= cycles; cycle++ {
		h.rt.tasks.Process(cycle)
	}
}

// ---- Beneath Cursed Sands ----

func TestBeneathCursedSandsPhase166(t *testing.T) {
	var bcs *beneathCursedSands
	h := newQuestTestHarness(t, []string{"contact", "ictlharins_little_helper"},
		func(rt *runtime, api *plugins.Api) { bcs = registerBeneathCursedSands(rt, api) })
	p, _ := newTestPlayer("bcs166")

	def := bcs.quest.Def()
	if bcs.quest.Key() != "beneath_cursed_sands" || def.VarpID != 3421 ||
		def.VarbitID != 13841 || def.QuestPoints != 2 ||
		*def.StartedValue != 2 || *def.CompletionValue != 108 ||
		len(def.XPRewards) != 1 || def.XPRewards[0].Amount != 50000 {
		t.Fatalf("def = %+v", def)
	}
	if bcs.meetsRequirements(p) {
		t.Fatal("requirements met with no prereqs/skills")
	}
	h.completeDummy(t, p, "contact")
	h.completeDummy(t, p, "ictlharins_little_helper")
	questTestSetLevel(p, game.SkillAgility, 62)
	questTestSetLevel(p, game.SkillCrafting, 55)
	questTestSetLevel(p, game.SkillFiremaking, 55)
	if !bcs.meetsRequirements(p) {
		t.Fatal("requirements unmet when qualified")
	}
	bcs.handleHook(&game.NpcDialogueHookEvent{Player: p, Hook: bcsStartHook})
	p166bStage(t, bcs.quest, p, bcsStageStarted, "started")

	// Urn riddle: scarab/human/baboon/croc north to south.
	for slot, emblem := range map[int]int{1: 4, 2: 2, 3: 1, 4: 3} {
		bcs.setUrnEmblem(p, slot, emblem)
	}
	if !bcs.urnPuzzleComplete(p) {
		t.Fatal("urn puzzle not complete with expected emblems")
	}
	bcs.setUrnEmblem(p, 4, 4)
	if bcs.urnPuzzleComplete(p) {
		t.Fatal("urn puzzle complete with wrong emblem")
	}

	// Chemistry: 26x4 (L12), 25x13 (M39), 27x11 (R45).
	bcs.quest.SetStage(p, bcsStageEquipment)
	bcs.useChemistryTable(p)
	press := func(child, times int) {
		for i := 0; i < times; i++ {
			if !bcs.handleChemistryButton(&plugins.InterfaceActionClickEvent{
				Player: p, ButtonID: (751 << 16) | child}) {
				t.Fatalf("chemistry button %d rejected", child)
			}
		}
	}
	press(26, 4)
	press(25, 13)
	press(27, 10)
	p166bStage(t, bcs.quest, p, bcsStageEquipment, "chemistry unfinished")
	press(27, 1)
	p166bStage(t, bcs.quest, p, bcsStageChemistryDone, "chemistry solved")

	// Completion rewards.
	before := p.Skills().Experience(game.SkillAgility)
	bcs.quest.SetStage(p, bcsStageSophanem)
	bcs.quest.Complete(p, CompleteOptions{})
	p166bStage(t, bcs.quest, p, bcsStageComplete, "complete")
	if p166bPoints(p) != 2 {
		t.Fatalf("quest points = %d, want 2", p166bPoints(p))
	}
	if got := p.Skills().Experience(game.SkillAgility) - before; got != 50000 {
		t.Fatalf("agility xp gained = %d, want 50000", got)
	}
}

// ---- Monkey Madness II ----

func TestMonkeyMadnessIIPhase166(t *testing.T) {
	var mm2 *monkeyMadnessII
	h := newQuestTestHarness(t, []string{
		"monkey_madness_i", "enlightened_journey", "the_eyes_of_glouphrie",
		"troll_stronghold", "watchtower",
	}, func(rt *runtime, api *plugins.Api) {
		api.OnCustomEvent("recipe-for-disaster:rescue-status", func(payload any) {
			if request, ok := payload.(map[string]any); ok &&
				request["rescue"] == "king-awowogei" {
				request["complete"] = true
			}
		})
		mm2 = registerMonkeyMadnessII(rt, api)
	})
	p, _ := newTestPlayer("mm2166")

	def := mm2.quest.Def()
	if mm2.quest.Key() != "monkey_madness_ii" || def.VarpID != 1339 ||
		def.VarbitID != 5027 || def.QuestPoints != 4 ||
		*def.StartedValue != 5 || *def.CompletionValue != 195 ||
		len(def.XPRewards) != 4 {
		t.Fatalf("def = %+v", def)
	}
	if mm2.canStart(p) {
		t.Fatal("canStart with no prereqs/skills")
	}
	for _, key := range []string{
		"monkey_madness_i", "enlightened_journey", "the_eyes_of_glouphrie",
		"troll_stronghold", "watchtower",
	} {
		h.completeDummy(t, p, key)
	}
	for skill, level := range map[int]int{
		game.SkillSlayer: 69, game.SkillCrafting: 70, game.SkillHunter: 60,
		game.SkillAgility: 55, game.SkillThieving: 55, game.SkillFiremaking: 60,
	} {
		questTestSetLevel(p, skill, level)
	}
	if !mm2.canStart(p) {
		t.Fatal("canStart false when qualified")
	}

	// Kruk death drops the paw and advances.
	mm2.quest.SetStage(p, mm2StageArcherAsked)
	mm2.spawnKruk(p)
	kruk := mm2.state(p).kruk
	if kruk == nil {
		t.Fatal("kruk not spawned")
	}
	mm2.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: kruk, NpcID: mm2KrukCombatNPC})
	p166bStage(t, mm2.quest, p, mm2StageKrukKilled, "kruk killed")
	p166bHas(t, p, mm2KruksPawItem, "kruk paw")

	// Completion rewards: 4 QP and the seed pod.
	mm2.quest.SetStage(p, mm2StageZooknockSaved)
	mm2.quest.Complete(p, CompleteOptions{})
	p166bStage(t, mm2.quest, p, mm2StageComplete, "complete")
	if p166bPoints(p) != 4 {
		t.Fatalf("quest points = %d, want 4", p166bPoints(p))
	}
	p166bHas(t, p, mm2SeedPodItem, "royal seed pod")
}

// ---- Secrets of the North ----

func TestSecretsOfTheNorthPhase166(t *testing.T) {
	var sotn *secretsOfTheNorth
	h := newQuestTestHarness(t, []string{
		"making_friends_with_my_arm", "devious_minds", "hazeel_cult",
	}, func(rt *runtime, api *plugins.Api) { sotn = registerSecretsOfTheNorth(rt, api) })
	p, _ := newTestPlayer("sotn166")

	def := sotn.quest.Def()
	if sotn.quest.Key() != "secrets_of_the_north" || def.VarpID != 3742 ||
		def.VarbitID != 14722 || def.QuestPoints != 2 ||
		*def.StartedValue != 1 || *def.CompletionValue != 34 ||
		len(def.XPRewards) != 3 {
		t.Fatalf("def = %+v", def)
	}
	// Wire mapping, including puzzle collapse and hand-in.
	if got := sotn.wireStage(sotnStageStarted, p); got != 2 {
		t.Fatalf("wire started = %d, want 2", got)
	}
	if got := sotn.wireStage(sotnStagePillar, p); got != 74 {
		t.Fatalf("wire puzzle = %d, want 74", got)
	}
	if got := sotn.wireStage(sotnStageComplete, p); got != 90 {
		t.Fatalf("wire complete = %d, want 90", got)
	}

	// Start gate.
	sotn.handleHook(&game.NpcDialogueHookEvent{Player: p, Hook: sotnStartHook})
	p166bStage(t, sotn.quest, p, 0, "unqualified start")
	for _, key := range []string{"making_friends_with_my_arm", "devious_minds", "hazeel_cult"} {
		h.completeDummy(t, p, key)
	}
	questTestSetLevel(p, game.SkillAgility, 69)
	questTestSetLevel(p, game.SkillThieving, 64)
	questTestSetLevel(p, game.SkillHunter, 56)
	sotn.handleHook(&game.NpcDialogueHookEvent{Player: p, Hook: sotnStartHook})
	p166bStage(t, sotn.quest, p, sotnStageStarted, "started")

	// Evidence + guard told.
	sotn.quest.SetStage(p, sotnStageMurder)
	for _, step := range []string{"kSSea9", "dEf_k3", "HJ2S0x", "iHp8Db"} {
		sotn.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: step})
	}
	if sotnEvidence(p) != sotnEvidenceAll {
		t.Fatalf("evidence = %d, want %d", sotnEvidence(p), sotnEvidenceAll)
	}
	sotn.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "w415Kw"})
	p166bStage(t, sotn.quest, p, sotnStageGuardTold, "guard told")

	// Bribe: insufficient coins do nothing; 100 coins advance.
	sotn.handleChosenCondition(&game.NpcDialogueConditionEvent{Player: p, StepID: "8h0Upv"})
	p166bStage(t, sotn.quest, p, sotnStageGuardTold, "bribe unpaid")
	p81Give(p, sotnCoinsItem, 100)
	sotn.handleChosenCondition(&game.NpcDialogueConditionEvent{Player: p, StepID: "8h0Upv"})
	p166bStage(t, sotn.quest, p, sotnStageBribed, "bribed")
	if got := p.Inventory().GetAmount(sotnCoinsItem); got != 0 {
		t.Fatalf("coins left = %d, want 0", got)
	}

	// Trail: all six spots advance to the rowboat stage.
	trail := []struct {
		objectID int
		x, y     int
	}{
		{sotnTrailBarrelsObj, 2568, 3152}, {sotnTrailBoulderWestObj, 2573, 3181},
		{sotnTrailBushObj, 2567, 3202}, {sotnTrailStumpObj, 2584, 3197},
		{sotnTrailBoulderEastObj, 2605, 3188}, {sotnTrailBushObj, 2621, 3193},
	}
	for _, spot := range trail {
		sotn.handleObject(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: spot.objectID,
			Location: game.Location{X: spot.x, Y: spot.y, Z: 0}})
	}
	p166bStage(t, sotn.quest, p, sotnStageTrail, "trail complete")

	// Scroll read + hand-in wire value 52.
	sotn.quest.SetStage(p, sotnStageScroll)
	p81Give(p, sotnDustyScrollItem, 1)
	sotn.readDustyScroll(p)
	p166bStage(t, sotn.quest, p, sotnStageScrollRead, "scroll read")
	if got := sotn.wireStage(sotnStageScrollRead, p); got != 50 {
		t.Fatalf("wire scroll read = %d, want 50", got)
	}
	sotn.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "tdT_B_"})
	p166bStage(t, sotn.quest, p, sotnStageScrollRead, "scroll handed in")
	if got := sotn.wireStage(sotnStageScrollRead, p); got != 52 {
		t.Fatalf("wire handed in = %d, want 52", got)
	}
	if p.Inventory().GetAmount(sotnDustyScrollItem) != 0 {
		t.Fatal("scroll not taken on hand-in")
	}

	// Puzzle locks: packed amounts and solved callbacks.
	if got := sotnDirectionalAmount([]int{3, 0, 3, 2}); got != 1794 {
		t.Fatalf("directional amount = %d, want 1794", got)
	}
	if got := sotnCombinationAmount([]int{3, 5, 9, 4, 7}); got != 359470 {
		t.Fatalf("blood amount = %d, want 359470", got)
	}
	if got := sotnCombinationAmount([]int{7, 4, 0, 2}); got != 740200 {
		t.Fatalf("icy chest amount = %d, want 740200", got)
	}
	sotn.quest.SetStage(p, sotnStageDungeon)
	sotn.handleDungeonGate(p, sotnGateDirectionObj)
	action := p.GetEnteredAmountAction()
	if action == nil {
		t.Fatal("direction lock did not arm entered-amount")
	}
	action.Execute(1111)
	p166bStage(t, sotn.quest, p, sotnStageDungeon, "wrong direction")
	sotn.handleDungeonGate(p, sotnGateDirectionObj)
	p.GetEnteredAmountAction().Execute(1794)
	p166bStage(t, sotn.quest, p, sotnStageDirectionGate, "direction gate solved")

	// Braziers: wrong order resets, NW/SE/NE/SW solves.
	sotn.quest.SetStage(p, sotnStageBloodGate)
	p81Give(p, sotnTinderboxItem, 1)
	light := func(index int) {
		tile := sotnBrazierTiles[index]
		sotn.handleItemOnObject(&plugins.ItemOnObjectEvent{
			Player: p, ItemID: sotnTinderboxItem, ObjectID: sotnDungeonBrazierObj,
			Location: game.Location{X: tile[0], Y: tile[1], Z: 0}})
	}
	light(1) // SE first: out of order
	if sotnBraziers(p) != 0 {
		t.Fatalf("braziers = %d after wrong order, want 0", sotnBraziers(p))
	}
	light(0)
	light(1)
	light(2)
	p166bStage(t, sotn.quest, p, sotnStageBloodGate, "three braziers")
	light(3)
	p166bStage(t, sotn.quest, p, sotnStageBraziers, "braziers lit")

	// West chest, jewel combine, icy chest/key/gate.
	sotn.handleObject(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: sotnDungeonChestWestObj,
		Location: game.Location{X: 2916, Y: 10327, Z: 0}})
	p166bStage(t, sotn.quest, p, sotnStageWestChest, "west chest")
	p81Give(p, sotnJewelShardPillar, 1)
	sotn.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: sotnJewelShardPillar, UsedWithItemID: sotnJewelShardChest})
	p166bStage(t, sotn.quest, p, sotnStageJewel, "jewel combined")
	sotn.handleObject(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: sotnDungeonChestNorthObj,
		Location: game.Location{X: 2919, Y: 10331, Z: 0}})
	p.GetEnteredAmountAction().Execute(740200)
	p166bStage(t, sotn.quest, p, sotnStageIcyChest, "icy chest")
	p166bHas(t, p, sotnIcyChestItem, "icy chest item")
	sotn.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: sotnAncientJewelItem, UsedWithItemID: sotnIcyChestItem})
	p166bStage(t, sotn.quest, p, sotnStageIcyKey, "icy key")
	sotn.handleDungeonGate(p, sotnGateIcyObj)
	p166bStage(t, sotn.quest, p, sotnStageIcyGate, "icy gate")

	// Finale teleport and completion rewards.
	sotn.quest.SetStage(p, sotnStageFinale)
	sotn.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "kQnPVV"})
	p166bStage(t, sotn.quest, p, sotnStageTeleported, "teleported")
	before := map[int]int{}
	for _, skill := range []int{game.SkillAgility, game.SkillThieving, game.SkillHunter} {
		before[skill] = p.Skills().Experience(skill)
	}
	sotn.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: "uUYIAn"})
	p166bStage(t, sotn.quest, p, sotnStageComplete, "complete")
	if p166bPoints(p) != 2 {
		t.Fatalf("quest points = %d, want 2", p166bPoints(p))
	}
	for skill, want := range map[int]int{
		game.SkillAgility: 60000, game.SkillThieving: 50000, game.SkillHunter: 40000,
	} {
		if got := p.Skills().Experience(skill) - before[skill]; got != want {
			t.Fatalf("skill %d xp gained = %d, want %v", skill, got, want)
		}
	}
	_ = h
	p166bAdvanceTasks(h, 2)
}

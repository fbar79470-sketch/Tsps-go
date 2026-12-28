package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type dmTestFoodDefs struct{ fakeItemDefs }

func (dmTestFoodDefs) InventoryActions(id int) []string {
	if id == 379 || id == 385 {
		return []string{"Eat"}
	}
	return nil
}
func (dmTestFoodDefs) GroundActions(id int) []string { return nil }
func (dmTestFoodDefs) ShiftClickIndex(id int) int    { return -1 }

func TestDreamMentorFullRun(t *testing.T) {
	var d *dreamMentor
	h := newQuestTestHarness(t,
		[]string{"lunar_diplomacy", "eadgars_ruse"},
		func(rt *runtime, api *plugins.Api) { d = registerDreamMentor(rt, api) })
	p, _ := newTestPlayer("dmtest")
	p.SetItemDefinitions(dmTestFoodDefs{})

	hook := &game.NpcDialogueHookEvent{Player: p, NPCID: dmFallenManNPC, Hook: dmStartHook}
	d.handleStartHook(hook)
	if d.stage(p) != 0 {
		t.Fatal("started without requirements")
	}
	h.completeDummy(t, p, "lunar_diplomacy")
	h.completeDummy(t, p, "eadgars_ruse")
	for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence,
		game.SkillHitpoints, game.SkillRanged, game.SkillMagic, game.SkillPrayer} {
		questTestSetLevel(p, skill, 80)
	}
	if p.Skills().CombatLevel() < 85 {
		t.Fatalf("combat level = %d", p.Skills().CombatLevel())
	}
	// Melee style: attack/strength highest.
	questTestSetLevel(p, game.SkillAttack, 99)
	d.handleStartHook(hook)
	if d.stage(p) != dmStageStarted {
		t.Fatal("start stage")
	}
	if got := d.quest.VarbitValue(dmStageStarted, p); got != 4 {
		t.Fatalf("native started varbit = %d", got)
	}

	// Recovery: alternate foods to full health, talk spirit up.
	foods := []int{379, 385}
	for i := 0; i < 20; i++ {
		food := foods[i%2]
		p.Inventory().Adds(food, 1)
		d.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
			Player: p, NpcID: dmFallenManNPC, ItemID: food})
	}
	if d.health(p) != 100 || !p81Flag(p, dmWokenAttr) {
		t.Fatalf("health = %d woken = %v", d.health(p), p81Flag(p, dmWokenAttr))
	}
	// Repeat food is refused.
	p.Inventory().Adds(385, 1)
	d.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: dmFallenManNPC, ItemID: 385})
	if !p81Has(p, 385, 1) {
		t.Fatal("repeat food consumed")
	}
	for i := 0; i < 8; i++ {
		p81SetFlag(p, dmConvoAttr, true)
		d.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, Option: "Nice weather."})
	}
	if d.spirit(p) != 80 {
		t.Fatalf("spirit = %d", d.spirit(p))
	}
	d.recoveryChat(p, dmFallenManNPC, nil)
	if d.stage(p) != dmStageNamed {
		t.Fatal("named stage")
	}
	for i := 0; i < 2; i++ {
		p81SetFlag(p, dmConvoAttr, true)
		d.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, Option: "Nice weather."})
	}
	d.recoveryChat(p, dmFallenManNPC, nil) // checkpoint 2
	d.recoveryChat(p, dmFallenManNPC, nil) // both full -> armour
	if d.stage(p) != dmStageArmour || d.jacks[p] == nil {
		t.Fatal("armour stage / Jack spawn")
	}

	// Chest + melee armour set.
	d.talkJack(&plugins.NpcInteractionEvent{Player: p, NpcID: dmJackNPC, Action: "Talk-to"})
	d.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: dmJackNPC, Text: "I suppose you had better take this chest."})
	if !p81Has(p, dmChestItem, 1) {
		t.Fatal("chest not given")
	}
	for _, item := range dmArmourSets["melee"] {
		p.Inventory().Adds(item, 1)
		d.handleItemOnItem(&plugins.PluginItemOnItemEvent{
			Player: p, UsedItemID: dmChestItem, UsedWithItemID: item})
	}
	if !d.gearCorrect(p) {
		t.Fatal("gear not correct")
	}
	ans := d.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: dmFallenManNPC},
		StepID:             "yaQkbS"})
	if ans == nil || !*ans {
		t.Fatal("gear condition")
	}
	d.handleConditionChosen(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: dmFallenManNPC, StepID: "yaQkbS"})
	if d.stage(p) != dmStageDressed || d.armament(p) != 100 {
		t.Fatal("dressed stage")
	}
	d.talkCaveNpc(&plugins.NpcInteractionEvent{Player: p, NpcID: dmFallenManNPC, Action: "Talk-to"})
	d.talkCaveNpc(&plugins.NpcInteractionEvent{Player: p, NpcID: dmFallenManNPC, Action: "Talk-to"})
	d.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: dmFallenManNPC, Text: "Excellent! Please, you go on ahead."})
	if d.stage(p) != dmStageFear {
		t.Fatal("fear stage")
	}

	// Oneiromancer + potion chain.
	d.talkOneiromancer(&plugins.NpcInteractionEvent{
		Player: p, NpcID: dmOneiromancerNPC, Action: "Talk-to"})
	d.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: dmOneiromancerNPC, Option: "Cyrisus."})
	if d.stage(p) != dmStageVial {
		t.Fatal("vial stage")
	}
	d.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: dmOneiromancerNPC, Text: "Simple. I shall give you a vial."})
	if !p81Has(p, dmVialEmptyItem, 1) {
		t.Fatal("dream vial not given")
	}
	d.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: dmVialEmptyItem, ObjectID: 16704})
	if !p81Has(p, dmVialWaterItem, 1) {
		t.Fatal("vial not filled")
	}
	p.Inventory().Adds(dmGoutweedItem, 1)
	d.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: dmGoutweedItem, UsedWithItemID: dmVialWaterItem})
	p.Inventory().Adds(dmHammerItem, 1)
	p.Inventory().Adds(dmAstralRuneItem, 1)
	d.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: dmHammerItem, UsedWithItemID: dmAstralRuneItem})
	p.Inventory().Adds(dmPestleItem, 1)
	d.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: dmPestleItem, UsedWithItemID: dmAstralShards})
	if !p81Has(p, dmGroundAstral, 1) {
		t.Fatal("ground astral not made")
	}
	d.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: dmGroundAstral, UsedWithItemID: dmVialHerbItem})
	if d.stage(p) != dmStagePotion || !p81Has(p, dmPotionItem, 1) {
		t.Fatal("potion stage")
	}
	p.Inventory().Adds(dmTinderboxItem, 1)
	d.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: dmTinderboxItem, ObjectID: dmBrazierUnlitObj})
	if !d.brazierLit(p) {
		t.Fatal("brazier not lit")
	}

	// Enter the dream, kill the four fears in order.
	cyrisus := game.NewNPC(dmCyrisusMeleeNPC, dmBrazierTile)
	d.talkCyrisus(&plugins.NpcInteractionEvent{
		Player: p, NpcID: dmCyrisusMeleeNPC, NPC: cyrisus, Action: "Talk-to"})
	d.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, Option: "Yes, let's go!"})
	if d.stage(p) != dmStageDream || d.bosses[p] == nil || p.Location() != dmDreamEntry {
		t.Fatal("dream entry")
	}
	if p81Has(p, dmPotionItem, 1) {
		t.Fatal("potion not consumed")
	}
	for i, bossID := range dmBossOrder {
		boss := d.bosses[p]
		if boss == nil || boss.ID != bossID {
			t.Fatalf("boss %d = %v", i, boss)
		}
		d.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: boss, NpcID: bossID})
	}
	if d.stage(p) != dmStageDefeated {
		t.Fatal("defeated stage")
	}
	d.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: dmCyrisusMeleeNPC, Text: "See you there!"})
	if p.Location() != dmDreamExit {
		t.Fatal("dream exit")
	}
	hpBefore := p.Skills().Experience(game.SkillHitpoints)
	d.talkOneiromancer(&plugins.NpcInteractionEvent{
		Player: p, NpcID: dmOneiromancerNPC, Action: "Talk-to"})
	d.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: dmOneiromancerNPC, StepID: "ySo6Z3"})
	if !d.quest.IsComplete(p) || !p81Has(p, dmDreamyLampItem, 1) {
		t.Fatal("completion / lamp reward")
	}
	if p.Skills().Experience(game.SkillHitpoints) <= hpBefore {
		t.Fatal("hitpoints reward XP")
	}
	if got := d.quest.VarbitValue(dmStageComplete, p); got != 28 {
		t.Fatalf("native complete varbit = %d", got)
	}
	if lines := d.buildJournal(p, d.quest, dmStageComplete, nil); len(lines) == 0 ||
		!strings.Contains(lines[len(lines)-1], "QUEST COMPLETE") {
		t.Fatal("complete journal")
	}

	// Dreamy lamp wish through xpreward.
	lampSlot := -1
	for i := 0; i < 28; i++ {
		if p.Inventory().Get(i).ID() == dmDreamyLampItem {
			lampSlot = i
		}
	}
	d.handleItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: dmDreamyLampItem, Slot: lampSlot, Option: "Rub"})
	if h.xpReward == nil || h.xpReward.OnConfirm == nil {
		t.Fatal("xpreward request not captured")
	}
	strBefore := p.Skills().Experience(game.SkillStrength)
	if text := h.xpReward.OnConfirm(game.SkillStrength, "Strength"); text == nil {
		t.Fatal("lamp wish refused")
	}
	if p.Skills().Experience(game.SkillStrength) <= strBefore ||
		p81Has(p, dmDreamyLampItem, 1) {
		t.Fatal("lamp wish XP / consumption")
	}
}

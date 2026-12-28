package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestContactFullRun(t *testing.T) {
	var c *contactQuest
	h := newQuestTestHarness(t,
		[]string{"prince_ali_rescue", "ictlharins_little_helper"},
		func(rt *runtime, api *plugins.Api) { c = registerContact(rt, api) })
	p, _ := newTestPlayer("contacttest")
	h.completeDummy(t, p, "prince_ali_rescue")
	h.completeDummy(t, p, "ictlharins_little_helper")
	if !c.meetsRequirements(p) {
		t.Fatal("requirements")
	}
	if got := questTestVariant(c.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: 4206})); got != "starting-out-talking-to-the-high-priest" {
		t.Fatalf("high priest variant = %q", got)
	}
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: 4206, StepID: "DFAYNr"})
	if c.stage(p) != contactStageStarted {
		t.Fatal("cut scene 1 start stage")
	}
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: contactCoenusNPC, StepID: "tEWAER"})
	if c.stage(p) != contactStageCutscene1 {
		t.Fatal("cut scene 1 end stage")
	}
	c.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: 4206, Option: "Is there any way into Menaphos from below?"})
	if c.stage(p) != contactStageAsked {
		t.Fatal("asked stage")
	}
	if got := questTestVariant(c.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: contactJexNPC})); got != "the-route-into-menaphos-talking-to-jex" {
		t.Fatalf("jex variant = %q", got)
	}
	c.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: contactJexNPC, Option: "I'd better get down there."})
	if c.stage(p) != contactStageJexTold {
		t.Fatal("jex told stage")
	}

	// Cellar route + Kaleef's body.
	c.handleLadderClaim(&ladders.ClimbClaimEvent{Player: p, ObjectID: contactTempleLadderObj})
	if p.Location() != contactCellarLanding {
		t.Fatal("temple ladder landing")
	}
	c.handleLadderClaim(&ladders.ClimbClaimEvent{Player: p, ObjectID: contactTrapdoorObj})
	if p.Location() != contactMazeEntry {
		t.Fatal("trapdoor landing")
	}
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: contactBodyObj, Location: game.Location{X: 2260, Y: 4317, Z: 0}})
	if c.stage(p) != contactStageBody || !p81Has(p, contactParchmentItem, 1) {
		t.Fatal("body search")
	}
	c.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: contactBodyObj, Location: game.Location{X: 2260, Y: 4317, Z: 0}})
	slot := -1
	for i := 0; i < 28; i++ {
		if p.Inventory().Get(i).ID() == contactParchmentItem {
			slot = i
		}
	}
	c.handleItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: contactParchmentItem, Slot: slot, Option: "Read"})

	// Maisa's quiz.
	maisa := game.NewNPC(contactMaisaNPC, game.Location{X: 2258, Y: 4317, Z: 0})
	if got := questTestVariant(c.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: contactMaisaNPC, NPC: maisa})); got != "kaleef-s-corpse-talking-to-maisa" {
		t.Fatalf("maisa variant = %q", got)
	}
	c.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: contactMaisaNPC, Option: "Draynor Village"})
	c.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: contactMaisaNPC, Option: "Leela"})
	ans := c.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: contactMaisaNPC},
		StepID:             "qEP0VV"})
	if ans == nil || !*ans {
		t.Fatal("quiz condition")
	}
	c.handleConditionChosen(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: contactMaisaNPC, StepID: "qEP0VV"})
	if c.stage(p) != contactStageMaisa {
		t.Fatal("maisa convinced stage")
	}

	// Osman persuasion + cut scene 2.
	osmanAK := game.NewNPC(contactOsmanNPC, game.Location{X: 3286, Y: 3180, Z: 0})
	if got := questTestVariant(c.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: contactOsmanNPC, NPC: osmanAK})); !strings.Contains(got, "al-kharid") {
		t.Fatalf("osman variant = %q", got)
	}
	c.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: contactOsmanNPC, Option: "It must be boring here."})
	if !c.osmanWrong[p] {
		t.Fatal("osman wrong flag")
	}
	c.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: contactOsmanNPC,
		Option: "It could drive a wedge between the Menaphite cities."})
	if c.stage(p) != contactStageOsman {
		t.Fatal("osman agreed stage")
	}
	osmanSoph := game.NewNPC(contactOsmanNPC, game.Location{X: 3289, Y: 2818, Z: 0})
	if got := questTestVariant(c.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: contactOsmanNPC, NPC: osmanSoph})); !strings.Contains(got, "outside-sophanem") {
		t.Fatalf("sophanem osman variant = %q", got)
	}
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: contactOsmanNPC, StepID: "CtRXdK"})
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: contactOsmanNPC, StepID: "1qe3Gi"})
	if c.stage(p) != contactStageCaves {
		t.Fatal("caves stage")
	}

	// Boss ladder, scarab, Osman account, completion.
	c.handleLadderClaim(&ladders.ClimbClaimEvent{Player: p, ObjectID: contactBossLadderObj})
	if p.Location() != contactBossLanding {
		t.Fatal("boss ladder landing")
	}
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: contactOsmanNPC, StepID: "_dkntA"})
	if c.stage(p) != contactStageBoss || c.tracked[p]["boss"] == nil {
		t.Fatal("scarab spawn")
	}
	boss := c.tracked[p]["boss"]
	c.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: boss, NpcID: contactScarabNPC})
	if c.stage(p) != contactStageBossDead || c.tracked[p]["osman"] == nil {
		t.Fatal("scarab death / dungeon Osman")
	}
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: contactOsmanNPC, StepID: "1Ipn6a"})
	if c.stage(p) != contactStageOsmanTalk {
		t.Fatal("osman talked stage")
	}
	if got := questTestVariant(c.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: 4206})); got != "contact-established" {
		t.Fatalf("established variant = %q", got)
	}
	thievingBefore := p.Skills().Experience(game.SkillThieving)
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: 4206, StepID: "5AdqF8"})
	if !c.quest.IsComplete(p) || !p81Has(p, contactLampItem, 1) {
		t.Fatal("completion / lamp reward")
	}
	if p.Skills().Experience(game.SkillThieving) <= thievingBefore {
		t.Fatal("thieving reward XP")
	}
	if lines := c.buildJournal(p, c.quest, contactStageComplete, nil); len(lines) == 0 {
		t.Fatal("complete journal")
	}

	// Guard purchases + Keris replacement.
	p.Inventory().Adds(contactCoinsItem, contactKerisPrice+contactTinderboxPrice)
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: 3881, StepID: "vATumM"})
	if !p81Has(p, contactTinderboxItem, 1) {
		t.Fatal("tinderbox purchase")
	}
	c.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: contactOsmanNPC, StepID: "wxq343"})
	if !p81Has(p, contactKerisItem, 1) || !c.hasBit(p, contactBitKeris) {
		t.Fatal("keris replacement")
	}

	// Combat lamp: two wishes, then it dissipates.
	lampSlot := -1
	for i := 0; i < 28; i++ {
		if p.Inventory().Get(i).ID() == contactLampItem {
			lampSlot = i
		}
	}
	if lampSlot < 0 {
		t.Fatal("lamp slot")
	}
	attackBefore := p.Skills().Experience(game.SkillAttack)
	c.handleItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: contactLampItem, Slot: lampSlot, Option: "Rub"})
	c.chooseLamp(p, 0)
	if c.lampWishes(p) != 1 || p.Skills().Experience(game.SkillAttack) <= attackBefore {
		t.Fatal("first lamp wish")
	}
	c.handleItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: contactLampItem, Slot: lampSlot, Option: "Rub"})
	c.chooseLamp(p, 5)
	if c.lampWishes(p) != 2 || p81Has(p, contactLampItem, 1) {
		t.Fatal("second lamp wish / dissipation")
	}
}

func TestContactTraps(t *testing.T) {
	var c *contactQuest
	newQuestTestHarness(t, nil,
		func(rt *runtime, api *plugins.Api) { c = registerContact(rt, api) })
	p, _ := newTestPlayer("contacttrap")
	if contactTrapDamage(99) != 19 || contactTrapDamage(55) != 15 {
		t.Fatal("trap damage formula")
	}
	spike := contactTrapOf(true, game.Location{X: 2138, Y: 4408, Z: 2})
	if spike == nil {
		t.Fatal("spike trap lookup")
	}
	if got := contactFarSide(spike, game.Location{X: 2137, Y: 4408, Z: 2},
		game.Location{X: 2138, Y: 4408, Z: 2}); got.X != 2140 {
		t.Fatalf("far side = %+v", got)
	}
	questTestSetLevel(p, game.SkillAgility, 84)
	questTestSetLevel(p, game.SkillThieving, 84)
	p81Move(p, game.Location{X: 2137, Y: 4408, Z: 2})
	if !c.clickTrap(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: contactSpikeTrapObj, Option: "evade", HasOption: true,
		Location: game.Location{X: 2138, Y: 4408, Z: 2}}) {
		t.Fatal("evade click")
	}
	if _, ok := c.crossing(p); !ok {
		t.Fatal("evade crossing")
	}
	c.leaveTrap(&plugins.ZoneEvent{Player: p})
	p81Move(p, game.Location{X: 2120, Y: 4400, Z: 2})
	if !c.clickTrap(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: contactSpearTrapObj, Option: "disable", HasOption: true,
		Location: game.Location{X: 2119, Y: 4401, Z: 2}}) {
		t.Fatal("disable click")
	}
	// Stepping on a trap floor queues the set-off.
	c.leaveTrap(&plugins.ZoneEvent{Player: p})
	p81Move(p, game.Location{X: 2148, Y: 4403, Z: 2})
	c.enterTrap(&plugins.ZoneEvent{Player: p})
	if _, ok := c.pendingSetOff[p]; !ok {
		t.Fatal("trap set-off not queued")
	}
}

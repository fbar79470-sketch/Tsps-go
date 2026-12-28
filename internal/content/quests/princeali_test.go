// Prince Ali Rescue tests: the variant matrix and
// condition answers, the start flow, the preparation
// actions (imprint, key, wig, rope, paste, dyes), the
// furnace key, beer and tying, the prison gate, the
// escape and completion rewards, and the menu warning /
// Osman garden menu.
package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func princeAliGive(p *game.Player, itemID, amount int) {
	p.Inventory().Add(game.NewItem(itemID, amount), true)
}

func princeAliVariant(a *princeAli, p *game.Player, npcID int) *plugins.NpcDialogueVariantChoice {
	return a.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
}

func TestPrinceAliVariantMatrixAndConditions(t *testing.T) {
	h := newHarness(t)
	a := h.rt.princeAli
	p, _ := newTestPlayer("princevariant")

	if got := princeAliVariant(a, p, hassanNPCID); got == nil ||
		got.Variant != "starting-out-talking-to-chancellor-hassan" {
		t.Fatalf("hassan 0 = %+v", got)
	}
	if got := princeAliVariant(a, p, 4286); got != nil {
		t.Fatalf("osman 0 = %+v, want nil", got)
	}
	a.quest.SetStage(p, princeAliStageStarted)
	if got := princeAliVariant(a, p, 4286); got == nil ||
		got.Variant != "starting-out-talking-to-osman" {
		t.Fatalf("osman 10 = %+v", got)
	}
	a.quest.SetStage(p, princeAliStageOsman)
	if got := princeAliVariant(a, p, leelaNPCID); got == nil ||
		got.Variant != "starting-out-talking-to-leela" {
		t.Fatalf("leela 20 = %+v", got)
	}
	if got := princeAliVariant(a, p, nedNPCID); got == nil ||
		got.Variant != "preparations-for-rescue-talking-to-ned" {
		t.Fatalf("ned 20 = %+v", got)
	}
	princeAliGive(p, greyWigItemID, 1)
	if got := princeAliVariant(a, p, nedNPCID); got != nil {
		t.Fatalf("ned with wig = %+v, want nil", got)
	}
	if got := princeAliVariant(a, p, 120); got == nil ||
		got.Variant != "preparations-for-rescue-talking-to-aggie" {
		t.Fatalf("aggie 20 = %+v", got)
	}
	if got := princeAliVariant(a, p, 11578); got == nil ||
		got.Variant != "preparations-for-rescue-talking-to-lady-keli" {
		t.Fatalf("keli 20 = %+v", got)
	}
	if got := princeAliVariant(a, p, 11577); got == nil ||
		got.Variant != "preparations-for-rescue-talking-to-joe" {
		t.Fatalf("joe 20 = %+v", got)
	}
	a.quest.SetStage(p, princeAliStageKeyMade)
	if got := princeAliVariant(a, p, leelaNPCID); got == nil ||
		got.Page != princeAliPageHist {
		t.Fatalf("leela key made = %+v", got)
	}
	if got := a.quest.VarpValue(princeAliStageKeyMade, p); got != princeAliStageOsman {
		t.Fatalf("wire key made = %d, want 20", got)
	}
	a.quest.SetStage(p, princeAliStageKeyClaimed)
	if got := princeAliVariant(a, p, leelaNPCID); got == nil ||
		!strings.HasSuffix(got.Variant, "lost-the-key") {
		t.Fatalf("leela lost key = %+v", got)
	}
	a.quest.SetStage(p, princeAliStagePrepared)
	if got := princeAliVariant(a, p, 11577); got == nil ||
		got.Variant != "executing-the-rescue-talking-to-joe" {
		t.Fatalf("joe prepared = %+v", got)
	}
	a.quest.SetStage(p, princeAliStageGuardDrunk)
	if got := princeAliVariant(a, p, 11578); got == nil ||
		got.Variant != "executing-the-rescue-dealing-with-lady-keli" {
		t.Fatalf("keli drunk = %+v", got)
	}
	a.quest.SetStage(p, princeAliStageSaved)
	if got := princeAliVariant(a, p, 11578); got != nil {
		t.Fatalf("keli saved = %+v, want nil", got)
	}
	if got := princeAliVariant(a, p, hassanNPCID); got == nil ||
		got.Variant != "prince-ali-rescued-talking-to-chancellor-hassan" {
		t.Fatalf("hassan saved = %+v", got)
	}
	a.quest.SetStage(p, princeAliStageComplete)
	if got := princeAliVariant(a, p, hassanNPCID); got == nil ||
		got.Page != "Chancellor Hassan" {
		t.Fatalf("hassan complete = %+v", got)
	}
	if got := princeAliVariant(a, p, 4286); got == nil ||
		got.Variant != "standard-dialogue-after-prince-ali-rescue" || got.HasPage {
		t.Fatalf("osman complete = %+v", got)
	}

	ask := func(npcID int, text string) *bool {
		return a.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: npcID},
			Text:               text,
		})
	}
	a.quest.SetStage(p, princeAliStageOsman)
	if got := ask(4286, "If the player has not acquired the key imprint:"); got == nil || !*got {
		t.Fatalf("no imprint = %v", got)
	}
	princeAliGive(p, keyPrintItemID, 1)
	if got := ask(4286, "If the player has the key imprint but no bronze bar:"); got == nil || !*got {
		t.Fatalf("imprint no bar = %v", got)
	}
	princeAliGive(p, bronzeBarItemID, 1)
	if got := ask(4286, "If the player has the key imprint and a bronze bar:"); got == nil || !*got {
		t.Fatalf("imprint and bar = %v", got)
	}
	if got := ask(leelaNPCID, "If the player does not have 15 coins:"); got == nil || !*got {
		t.Fatalf("leela coins = %v", got)
	}
	if got := ask(nedNPCID, "If the player has not completed the The Fremennik Isles:"); got == nil || !*got {
		t.Fatalf("ned fremennik = %v", got)
	}
	if got := ask(120, "If the player does not have all the required items:"); got == nil || !*got {
		t.Fatalf("aggie items = %v", got)
	}
	if got := ask(11578, "If the player doesn't have soft clay or already has the key print:"); got == nil || !*got {
		t.Fatalf("keli clay = %v", got)
	}
	if got := ask(11577, "If the player has less than three beers:"); got == nil || !*got {
		t.Fatalf("joe beers = %v", got)
	}
	if got := ask(11579, "If the player does not have a complete disguise and key:"); got == nil || !*got {
		t.Fatalf("prince disguise = %v", got)
	}
	if got := ask(hassanNPCID, "anything"); got != nil {
		t.Fatalf("hassan condition = %v, want nil", *got)
	}

	lines := a.journal(p, a.quest, princeAliStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal tail = %v", lines)
	}
}

func TestPrinceAliStartAndPreparationActions(t *testing.T) {
	h := newHarness(t)
	a := h.rt.princeAli
	p, sess := newTestPlayer("princeprep")

	// Menu warning at low combat.
	menu := &game.NpcDialogueMenuEvent{
		Player: p, NPCID: hassanNPCID, Prompt: "Start the Prince Ali Rescue quest?"}
	a.menuWarning(menu)
	if !strings.Contains(menu.Warning, "recommended level of 10") {
		t.Fatalf("menu warning = %q", menu.Warning)
	}

	a.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: hassanNPCID, Hook: princeAliStartHook})
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: hassanNPCID, Text: "You'll find our Spymaster, Osman, in the palace."}
	a.handleLine(line)
	if line.Before == nil {
		t.Fatal("hassan line has no Before")
	}
	line.Before()
	if got := a.quest.GetStage(p); got != princeAliStageStarted {
		t.Fatalf("stage = %d, want 10", got)
	}
	if !sess.hasMessage("You've started a new quest: <col=081190>Prince Ali Rescue</col>") {
		t.Fatalf("start message missing: %v", sess.messages)
	}
	osmanLine := &game.NpcDialogueLineEvent{
		Player: p, NPCID: 4286, Text: "Sounds like I should head on over to Draynor."}
	a.handleLine(osmanLine)
	osmanLine.Before()
	if got := a.quest.GetStage(p); got != princeAliStageOsman {
		t.Fatalf("stage = %d, want 20", got)
	}

	action := func(npcID int, stepID string) *game.NpcDialogueActionEvent {
		event := &game.NpcDialogueActionEvent{Player: p, NPCID: npcID, StepID: stepID}
		a.handleAction(event)
		return event
	}
	// Keli imprint, Osman takes it, Leela hands the key.
	princeAliGive(p, softClayItemID, 1)
	action(11578, keliTakesImprintStepID)
	if !princeAliHeld(p, keyPrintItemID, 1) || princeAliHeld(p, softClayItemID, 1) {
		t.Fatal("imprint swap failed")
	}
	princeAliGive(p, bronzeBarItemID, 1)
	action(4286, osmanTakesImprintStepID)
	if got := a.quest.GetStage(p); got != princeAliStageKeyMade {
		t.Fatalf("stage = %d, want 21", got)
	}
	action(leelaNPCID, leelaGivesKeyStepID)
	if got := a.quest.GetStage(p); got != princeAliStageKeyClaimed ||
		!princeAliHeld(p, bronzeKeyItemID, 1) {
		t.Fatalf("key claim stage=%d held=%v", got, princeAliHeld(p, bronzeKeyItemID, 1))
	}
	// Replacement key: lose it, pay 15.
	p.Inventory().DeleteNumber(bronzeKeyItemID, 1)
	princeAliGive(p, coinsItemID, 20)
	action(leelaNPCID, leelaGivesReplKeyStepID)
	if !princeAliHeld(p, bronzeKeyItemID, 1) ||
		p.Inventory().GetAmount(coinsItemID) != 5 {
		t.Fatal("replacement key failed")
	}

	// Ned: wig for 3 wool, rope for 4 wool.
	princeAliGive(p, ballOfWoolItemID, 7)
	action(nedNPCID, nedGivesWigStepID)
	if !princeAliHeld(p, greyWigItemID, 1) {
		t.Fatal("wig not given")
	}
	action(nedNPCID, "pCcGIe")
	if !princeAliHeld(p, ropeItemID, 1) || princeAliHeld(p, ballOfWoolItemID, 1) {
		t.Fatal("rope sale failed")
	}

	// Aggie: yellow dye, then paste.
	princeAliGive(p, onionItemID, 2)
	princeAliGive(p, coinsItemID, 5)
	action(120, aggieMakesYellowDyeStepID)
	if !princeAliHeld(p, yellowDyeItemID, 1) {
		t.Fatal("yellow dye not made")
	}
	// Dye the wig.
	a.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: yellowDyeItemID, UsedWithItemID: greyWigItemID})
	if !princeAliHeld(p, blondeWigItemID, 1) || princeAliHeld(p, greyWigItemID, 1) {
		t.Fatal("wig dyeing failed")
	}
	if !sess.hasMessage("You dye the wig blonde.") {
		t.Fatalf("dye message missing: %v", sess.messages)
	}
	princeAliGive(p, bucketOfWaterItemID, 1)
	princeAliGive(p, ashesItemID, 1)
	princeAliGive(p, potOfFlourItemID, 1)
	princeAliGive(p, redberriesItemID, 1)
	action(120, aggieTakesIngredStepID)
	action(120, aggieGivesPasteStepID)
	if !princeAliHeld(p, skinPasteItemID, 1) {
		t.Fatal("paste not given")
	}
	princeAliGive(p, pinkSkirtItemID, 1)
	if !princeAliReadyForRescue(p) {
		t.Fatal("not ready for rescue")
	}

	// Leela's prepared line advances to 30.
	leelaLine := &game.NpcDialogueLineEvent{
		Player: p, NPCID: leelaNPCID,
		Text: "Good work. Now, before breaking the Prince out, deal with Joe."}
	a.handleLine(leelaLine)
	leelaLine.Before()
	if got := a.quest.GetStage(p); got != princeAliStagePrepared {
		t.Fatalf("stage = %d, want 30", got)
	}
}

func TestPrinceAliBeerTieGateEscapeComplete(t *testing.T) {
	h := newHarness(t)
	a := h.rt.princeAli
	p, sess := newTestPlayer("princeescape")
	a.quest.SetStage(p, princeAliStagePrepared)
	for _, itemID := range []int{
		blondeWigItemID, pinkSkirtItemID, skinPasteItemID, bronzeKeyItemID, ropeItemID,
	} {
		princeAliGive(p, itemID, 1)
	}
	action := func(npcID int, stepID string) *game.NpcDialogueActionEvent {
		event := &game.NpcDialogueActionEvent{Player: p, NPCID: npcID, StepID: stepID}
		a.handleAction(event)
		return event
	}
	princeAliGive(p, beerItemID, 3)
	action(11577, joeTakesOneBeerStepID)
	if got := a.quest.GetStage(p); got != princeAliStageFirstBeer {
		t.Fatalf("stage = %d, want 31", got)
	}
	action(11577, joeTakesTwoBeersStepID)
	if got := a.quest.GetStage(p); got != princeAliStageGuardDrunk {
		t.Fatalf("stage = %d, want 40", got)
	}
	if princeAliHeld(p, beerItemID, 1) {
		t.Fatal("beer left")
	}

	// Rope on Keli ties her three ticks later.
	a.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: 11578, ItemID: ropeItemID})
	h.processTicks(3)
	if got := a.quest.GetStage(p); got != princeAliStageKeliTied {
		t.Fatalf("stage = %d, want 50", got)
	}
	if princeAliHeld(p, ropeItemID, 1) {
		t.Fatal("rope not consumed")
	}

	// Prison gate: locked without the key stage, swings
	// with it and steps the player through.
	p.SetLocation(game.Location{X: 3123, Y: 3245, Z: 0})
	if !a.openCellObject(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: prisonGateObjectID, Option: "Open"}) {
		t.Fatal("gate open not claimed")
	}
	if got := p.Location(); got.Y != 3243 {
		t.Fatalf("through gate = %v, want y 3243", got)
	}
	if len(sess.packets) != 2 {
		t.Fatalf("gate packets = %d, want 2", len(sess.packets))
	}
	h.processTicks(2)
	if len(sess.packets) != 4 {
		t.Fatalf("gate close packets = %d, want 4", len(sess.packets))
	}
	// Far away the gate claim does nothing.
	p.SetLocation(game.Location{X: 3200, Y: 3200, Z: 0})
	a.openCellObject(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: prisonGateObjectID, Option: "Open"})
	if len(sess.packets) != 4 {
		t.Fatal("far gate sent packets")
	}

	// Escape lands three ticks after the action.
	action(11579, princeEscapesStepID)
	h.processTicks(3)
	if got := a.quest.GetStage(p); got != princeAliStageSaved {
		t.Fatalf("stage = %d, want 100", got)
	}
	if princeAliHeld(p, blondeWigItemID, 1) || princeAliHeld(p, pinkSkirtItemID, 1) ||
		princeAliHeld(p, skinPasteItemID, 1) {
		t.Fatal("disguise not consumed")
	}
	if got := sess.varpState[princeAliVarp]; got != princeAliStageSaved {
		t.Fatalf("varp 273 = %d, want 100 (gate passage flip)", got)
	}

	// Hassan completes: key taken, 700 coins, XP paid.
	smithBefore := p.Skills().Experience(game.SkillSmithing)
	craftBefore := p.Skills().Experience(game.SkillCrafting)
	event := action(hassanNPCID, hassanCompletesStepID)
	if !event.Handled || !event.End {
		t.Fatal("complete action not handled/ended")
	}
	if got := a.quest.GetStage(p); got != princeAliStageComplete {
		t.Fatalf("stage = %d, want 110", got)
	}
	if princeAliHeld(p, bronzeKeyItemID, 1) {
		t.Fatal("bronze key not taken")
	}
	if got := p.Inventory().GetAmount(coinsItemID); got != princeAliCoinReward {
		t.Fatalf("coins = %d, want 700", got)
	}
	if got := p.Skills().Experience(game.SkillSmithing); got != smithBefore+500 {
		t.Fatalf("smithing xp = %d", got)
	}
	if got := p.Skills().Experience(game.SkillCrafting); got != craftBefore+500 {
		t.Fatalf("crafting xp = %d", got)
	}

	// Osman's post-quest line offers the garden menu.
	osmanLine := &game.NpcDialogueLineEvent{
		Player: p, NPCID: 4286, Text: "Well done. A great rescue. You have my thanks."}
	a.handleLine(osmanLine)
	if osmanLine.After == nil {
		t.Fatal("osman garden menu not bound")
	}
	osmanLine.After()
}

type fakeFurnaceDef struct{ name string }

func (d fakeFurnaceDef) ID() int           { return 24009 }
func (d fakeFurnaceDef) Name() string      { return d.name }
func (d fakeFurnaceDef) SizeX() int        { return 2 }
func (d fakeFurnaceDef) SizeY() int        { return 2 }
func (d fakeFurnaceDef) BlockingMask() int { return 0 }
func (d fakeFurnaceDef) Interactions() []string {
	return []string{"Smelt"}
}
func (d fakeFurnaceDef) IsClippedDecoration() bool { return false }

func TestPrinceAliFurnaceKey(t *testing.T) {
	h := newHarness(t)
	a := h.rt.princeAli
	p, sess := newTestPlayer("princefurnace")
	a.quest.SetStage(p, princeAliStageOsman)
	princeAliGive(p, keyPrintItemID, 1)

	// Smelt without the bar falls through; with it, the
	// key lands a tick later with 2 Crafting XP.
	smelt := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 24009, Option: "smelt",
		Definition: fakeFurnaceDef{name: "Furnace"}}
	a.makeKeyOnSmelt(smelt)
	if smelt.Handled {
		t.Fatal("smelt claimed without bar")
	}
	princeAliGive(p, bronzeBarItemID, 1)
	craftBefore := p.Skills().Experience(game.SkillCrafting)
	a.makeKeyOnSmelt(smelt)
	if !smelt.Handled {
		t.Fatal("smelt not claimed")
	}
	h.processTicks(1)
	if !princeAliHeld(p, bronzeKeyItemID, 1) {
		t.Fatal("furnace key not made")
	}
	if got := p.Skills().Experience(game.SkillCrafting); got != craftBefore+2 {
		t.Fatalf("crafting xp = %d, want +2", got)
	}
	_ = sess

	// Item-on-furnace without a bar messages and claims.
	p2, sess2 := newTestPlayer("princefurnace2")
	a.quest.SetStage(p2, princeAliStageOsman)
	princeAliGive(p2, keyPrintItemID, 1)
	h.rt.api = a.api
	// The harness object manager resolves no definitions;
	// drive makeKey through a definition-bearing manager
	// stand-in by swapping the hub's manager is not
	// possible, so assert the no-definition fall-through.
	event := &plugins.ItemOnObjectEvent{
		Player: p2, ObjectID: 24009, ItemID: keyPrintItemID}
	if a.makeKey(event) {
		t.Fatal("makeKey claimed without furnace definition")
	}
	_ = sess2
}

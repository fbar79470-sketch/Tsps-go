// Romeo & Juliet tests: the variant matrix and
// conditions, start and the message relay, the berries
// and potion hand-over with the mixing and drinking
// beats, the Juliet and crypt scenes through completion
// and the antique lamp, and the sermon, potion actions
// and login restore.
package quests

import (
	"testing"

	"osrs-go-server/internal/content/questrewardlamps"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func romeoVariant(r *romeoJuliet, p *game.Player, npcID int) *plugins.NpcDialogueVariantChoice {
	return r.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
}

func TestRomeoVariantMatrixAndConditions(t *testing.T) {
	h := newHarness(t)
	r := h.rt.romeoJuliet
	p, _ := newTestPlayer("romeovariant")

	if got := romeoVariant(r, p, romeoNPCID); got == nil ||
		got.Page != romeoJulietPage || got.Variant != "starting-out-talking-to-romeo" {
		t.Fatalf("romeo 0 = %+v", got)
	}
	if got := romeoVariant(r, p, julietNPCID); got == nil ||
		got.Page != "Juliet" || got.Variant != "standard-dialogue-before-romeo-juliet" {
		t.Fatalf("juliet 0 = %+v", got)
	}
	if got := romeoVariant(r, p, fatherLawrenceNPCID); got == nil ||
		got.Page != "Father Lawrence" || got.Variant != "standard-dialogue" {
		t.Fatalf("father 0 = %+v", got)
	}
	if got := romeoVariant(r, p, apothecaryNPCID); got != nil {
		t.Fatalf("apothecary 0 = %+v, want nil", got)
	}
	r.quest.SetStage(p, romeoStageSpokenLawrence)
	if got := romeoVariant(r, p, apothecaryNPCID); got == nil ||
		got.Variant != romeoPotionFirstVariant {
		t.Fatalf("apothecary 40 = %+v", got)
	}
	r.quest.SetStage(p, romeoStageSpokenApothecary)
	if got := romeoVariant(r, p, apothecaryNPCID); got == nil ||
		got.Variant != romeoPotionAgainVariant {
		t.Fatalf("apothecary 50 = %+v", got)
	}
	p.Inventory().Adds(cadavaPotionItemID, 1)
	if got := romeoVariant(r, p, apothecaryNPCID); got != nil {
		t.Fatalf("apothecary 50+potion = %+v, want nil", got)
	}
	r.quest.SetStage(p, romeoStageJulietInCrypt)
	if got := romeoVariant(r, p, julietAltNPCID); got == nil ||
		got.Page != "Juliet" || got.Variant != "standard-dialogue-after-romeo-juliet" {
		t.Fatalf("juliet 60 = %+v", got)
	}
	r.quest.SetStage(p, romeoStageComplete)
	if got := romeoVariant(r, p, romeoNPCID); got == nil ||
		got.Page != "Romeo" || got.Variant != "" {
		t.Fatalf("romeo complete = %+v", got)
	}
	if got := romeoVariant(r, p, phillipaNPCID); got == nil ||
		got.Variant != "rescuing-juliet-talking-to-phillipa" {
		t.Fatalf("phillipa complete = %+v", got)
	}
	if got := romeoVariant(r, p, draulNPCID); got == nil ||
		got.Variant != "rescuing-juliet-talking-to-draul-leptoc" {
		t.Fatalf("draul complete = %+v", got)
	}

	ask := func(npcID int, text string) *bool {
		return r.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: npcID},
			Text:               text,
		})
	}
	if got := ask(apothecaryNPCID, "If the player has cadava berries:"); got == nil || *got {
		t.Fatalf("berries = %v, want false", got)
	}
	p.SetAttribute(romeoBerriesAttribute, 1)
	if got := ask(apothecaryNPCID, "If the player has cadava berries:"); got == nil || !*got {
		t.Fatalf("handed-over berries = %v, want true", got)
	}
	if got := ask(romeoNPCID, "If the player is carrying a cadava potion:"); got == nil || !*got {
		t.Fatalf("potion carried = %v, want true", got)
	}
	if got := ask(fatherLawrenceNPCID, "If the player has given a cadava potion to Juliet:"); got == nil || !*got {
		t.Fatalf("given potion = %v, want true", got)
	}
	if got := ask(apothecaryNPCID, "unrelated"); got != nil {
		t.Fatalf("unrelated = %v, want nil", *got)
	}

	lines := r.journal(p, r.quest, romeoStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal tail = %v", lines)
	}
}

func TestRomeoStartMessageRelayAndStageLines(t *testing.T) {
	h := newHarness(t)
	r := h.rt.romeoJuliet
	p, _ := newTestPlayer("romeorelay")

	r.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: romeoNPCID, Hook: romeoStartHook})
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: romeoNPCID,
		Text: "Oh great! And tell her that I want to kiss her a give."}
	r.handleDialogueLine(line)
	if line.After == nil {
		t.Fatal("start line has no After")
	}
	line.After()
	if got := r.quest.GetStage(p); got != romeoStageSpokenRomeo {
		t.Fatalf("stage = %d, want 10", got)
	}

	give := &game.NpcDialogueActionEvent{
		Player: p, NPCID: julietNPCID, StepID: julietGivesMessageStepID}
	r.handleDialogueAction(give)
	if !give.Handled || give.Box == nil ||
		p.Inventory().GetAmount(julietsMessageID) != 1 {
		t.Fatalf("message give = %+v held %d", give,
			p.Inventory().GetAmount(julietsMessageID))
	}
	if got := r.quest.GetStage(p); got != romeoStageSpokenJuliet {
		t.Fatalf("stage = %d, want 20", got)
	}

	take := &game.NpcDialogueActionEvent{
		Player: p, NPCID: romeoNPCID, StepID: romeoTakesMessageStepID}
	r.handleDialogueAction(take)
	if !take.Handled || p.Inventory().GetAmount(julietsMessageID) != 0 ||
		attrInt(p.GetAttribute(romeoMessageAttribute)) != 1 {
		t.Fatal("message not taken")
	}

	for _, step := range []struct {
		npcID int
		text  string
		want  int
	}{
		{romeoNPCID, "Father Lawrence?", romeoStagePassedMessage},
		{fatherLawrenceNPCID, "Then Romeo can collect her from the crypt! We shall...", romeoStageSpokenLawrence},
		{apothecaryNPCID, "I have all that, but I need some Cadava berries.", romeoStageSpokenApothecary},
	} {
		stageLine := &game.NpcDialogueLineEvent{
			Player: p, NPCID: step.npcID, Text: step.text}
		r.handleDialogueLine(stageLine)
		if stageLine.Before == nil {
			t.Fatalf("line %q has no Before", step.text)
		}
		stageLine.Before()
		if got := r.quest.GetStage(p); got != step.want {
			t.Fatalf("after %q stage = %d, want %d", step.text, got, step.want)
		}
	}
}

func TestRomeoBerriesPotionMixAndDrink(t *testing.T) {
	h := newHarness(t)
	r := h.rt.romeoJuliet
	p, _ := newTestPlayer("romeopotion")
	r.quest.SetStage(p, romeoStageSpokenApothecary)
	p.Inventory().Adds(cadavaBerriesItemID, 1)

	take := &game.NpcDialogueActionEvent{
		Player: p, NPCID: apothecaryNPCID, StepID: apothecaryTakesBerriesAgainID}
	r.handleDialogueAction(take)
	if !take.Handled || p.Inventory().GetAmount(cadavaBerriesItemID) != 0 ||
		!r.handedOverBerries(p) {
		t.Fatal("berries not handed over")
	}

	// Mixing beat: line Before, resume after 3 ticks.
	mix := &game.NpcDialogueLineEvent{
		Player: p, NPCID: apothecaryNPCID, Text: "Phew! Here is what you need."}
	r.handleDialogueLine(mix)
	if mix.Before == nil {
		t.Fatal("mix line has no Before")
	}
	mix.Before()
	h.processTicks(3)

	give := &game.NpcDialogueActionEvent{
		Player: p, NPCID: apothecaryNPCID, StepID: apothecaryGivesPotionAgainID}
	r.handleDialogueAction(give)
	if !give.Handled || p.Inventory().GetAmount(cadavaPotionItemID) != 1 ||
		r.handedOverBerries(p) {
		t.Fatal("potion not given / berries not cleared")
	}

	// Interrupted hand-over with a full pack keeps the
	// saved berries.
	p2, _ := newTestPlayer("romeofull")
	r.quest.SetStage(p2, romeoStageSpokenApothecary)
	p2.SetAttribute(romeoBerriesAttribute, 1)
	r.berryHandover[p2] = true
	for i := 0; p2.Inventory().GetFreeSlots() > 0; i++ {
		p2.Inventory().Adds(2000+i, 1)
	}
	full := &game.NpcDialogueActionEvent{
		Player: p2, NPCID: apothecaryNPCID, StepID: apothecaryGivesPotionAgainID}
	r.handleDialogueAction(full)
	if !full.Handled || !full.End || !r.handedOverBerries(p2) ||
		p2.Inventory().GetAmount(cadavaPotionItemID) != 0 {
		t.Fatal("full-pack potion give mishandled")
	}

	// Drinking at the shop: potion -> vial, sequence ends.
	drink := &game.NpcDialogueActionEvent{
		Player: p, NPCID: apothecaryNPCID, StepID: romeoDrinkPotionStepID}
	r.handleDialogueAction(drink)
	if !drink.Handled {
		t.Fatal("drink not handled")
	}
	h.processTicks(20)
	if p.Inventory().GetAmount(cadavaPotionItemID) != 0 ||
		p.Inventory().GetAmount(vialItemID) != 1 {
		t.Fatal("drink did not swap potion for vial")
	}
	if r.timed[p] != nil {
		t.Fatal("timed sequence not cleared")
	}
}

func TestRomeoScenesCompletionAndLamp(t *testing.T) {
	h := newHarness(t)
	r := h.rt.romeoJuliet
	p, sess := newTestPlayer("romeoscene")
	r.quest.SetStage(p, romeoStageSpokenApothecary)
	p.Inventory().Adds(cadavaPotionItemID, 1)

	// Juliet's house scene.
	scene := &game.NpcDialogueActionEvent{
		Player: p, NPCID: julietNPCID, StepID: romeoJulietSceneStepID}
	r.handleDialogueAction(scene)
	if !scene.Handled || r.scenes[p] == nil {
		t.Fatal("juliet scene not started")
	}
	h.processTicks(3)
	if len(h.spawned) != 2 {
		t.Fatalf("spawned %d actors, want Juliet+Phillipa", len(h.spawned))
	}

	// The potion line ends the scene at stage 60.
	end := &game.NpcDialogueLineEvent{
		Player: p, NPCID: julietNPCID,
		Text: "Poor Juliet...make preparations for her body to be placed in the Crypt..."}
	r.handleDialogueLine(end)
	if end.After == nil {
		t.Fatal("potion line has no After")
	}
	end.After()
	if got := r.quest.GetStage(p); got != romeoStageJulietInCrypt {
		t.Fatalf("stage = %d, want 60", got)
	}
	if p.Inventory().GetAmount(cadavaPotionItemID) != 0 {
		t.Fatal("potion not consumed")
	}
	h.processTicks(3)
	if r.scenes[p] != nil {
		t.Fatal("scene not left")
	}
	if sess.varbitStat[julietCryptVarbit] != 1 {
		t.Fatalf("juliet varbit = %d, want 1", sess.varbitStat[julietCryptVarbit])
	}

	// Crypt scene through completion.
	crypt := &game.NpcDialogueActionEvent{
		Player: p, NPCID: romeoNPCID, StepID: romeoCryptSceneStepID}
	r.handleDialogueAction(crypt)
	if r.scenes[p] == nil || r.scenes[p].kind != "crypt" {
		t.Fatal("crypt scene not started")
	}
	h.processTicks(3)
	complete := &game.NpcDialogueActionEvent{
		Player: p, NPCID: romeoNPCID, StepID: romeoQuestCompleteStepID}
	r.handleDialogueAction(complete)
	if !complete.Handled {
		t.Fatal("complete not handled")
	}
	h.processTicks(5)
	if !r.quest.IsComplete(p) {
		t.Fatalf("stage = %d, want complete", r.quest.GetStage(p))
	}
	if sess.varbitStat[julietCryptVarbit] != 2 {
		t.Fatalf("juliet varbit = %d, want 2", sess.varbitStat[julietCryptVarbit])
	}
	lamps := h.findEmitted("quest-lamps:give")
	if len(lamps) != 1 {
		t.Fatalf("lamp grants = %d, want 1", len(lamps))
	}
	req, ok := lamps[0].(*questrewardlamps.GiveRequest)
	if !ok || req.Lamp != "ROMEO_AND_JULIET" || req.Count != 1 || req.Player != p {
		t.Fatalf("lamp request = %+v", lamps[0])
	}
}

func TestRomeoSermonPotionActionsAndLogin(t *testing.T) {
	h := newHarness(t)
	r := h.rt.romeoJuliet
	p, sess := newTestPlayer("romeosermon")
	r.quest.SetStage(p, romeoStagePassedMessage)

	sermon := &game.NpcDialogueActionEvent{
		Player: p, NPCID: fatherLawrenceNPCID, StepID: romeoSermonStepID}
	r.handleDialogueAction(sermon)
	if !sermon.Handled || r.timed[p] == nil {
		t.Fatal("sermon not started")
	}
	if len(sess.npcHeads) != 1 || sess.npcHeads[0].npcID != congregationNPCID {
		t.Fatalf("congregation head = %+v", sess.npcHeads)
	}
	h.processTicks(14)
	if r.timed[p] != nil {
		t.Fatal("sermon not finished")
	}

	// Potion look-at / drink transcripts by place.
	p.Inventory().Adds(cadavaPotionItemID, 1)
	var starts []*game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		starts = append(starts, req)
	}
	look := &plugins.PluginItemActionEvent{
		Player: p, ItemID: cadavaPotionItemID, Option: "Look-at"}
	if !r.handlePotionAction(look) {
		t.Fatal("look-at not claimed")
	}
	drinkOut := &plugins.PluginItemActionEvent{
		Player: p, ItemID: cadavaPotionItemID, Option: "Drink"}
	if !r.handlePotionAction(drinkOut) {
		t.Fatal("drink outside not claimed")
	}
	game.MovePlayerTo(p, game.Location{X: 3193, Y: 3403, Z: 0})
	drinkIn := &plugins.PluginItemActionEvent{
		Player: p, ItemID: cadavaPotionItemID, Option: "Drink"}
	if !r.handlePotionAction(drinkIn) {
		t.Fatal("drink in shop not claimed")
	}
	want := []string{romeoLookVariant, romeoOutsideVariant, romeoDrinkVariant}
	if len(starts) != len(want) {
		t.Fatalf("transcript starts = %d, want %d", len(starts), len(want))
	}
	for i, variant := range want {
		if starts[i].Variant != variant {
			t.Fatalf("start %d variant = %q, want %q", i, starts[i].Variant, variant)
		}
	}

	// Login restore of the Juliet crypt varbit.
	r.quest.SetStage(p, romeoStageJulietInCrypt)
	r.restoreJuliet(&plugins.PlayerLoginEvent{Player: p})
	if sess.varbitStat[julietCryptVarbit] != 1 {
		t.Fatalf("login varbit = %d, want 1", sess.varbitStat[julietCryptVarbit])
	}
	r.quest.SetStage(p, romeoStageComplete)
	r.restoreJuliet(&plugins.PlayerLoginEvent{Player: p})
	if sess.varbitStat[julietCryptVarbit] != 2 {
		t.Fatalf("login varbit = %d, want 2", sess.varbitStat[julietCryptVarbit])
	}
}

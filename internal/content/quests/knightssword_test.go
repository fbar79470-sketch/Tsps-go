// The Knight's Sword tests: the Squire/Thurgo/Reldo
// variant matrix, start + warnings, Reldo/pie/portrait
// progression, the cupboard watch check, smithing the
// sword, and completion.
package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func knightsOf(h *harness) *knightsSword {
	return &knightsSword{rt: h.rt, quest: h.rt.questByKey("the_knights_sword")}
}

func TestKnightsVariantMatrix(t *testing.T) {
	h := newHarness(t)
	k := knightsOf(h)
	p, _ := newTestPlayer("knightvariant")
	variant := func(npcID int) string {
		choice := k.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
		if choice == nil {
			return ""
		}
		return choice.Variant
	}
	if got := variant(squireNPCID); got != knightsVariantSquireStart {
		t.Fatalf("squire stage 0 = %q", got)
	}
	if got := variant(thurgoNPCID); got != "" {
		t.Fatalf("thurgo stage 0 = %q, want none", got)
	}
	k.quest.SetStage(p, knightsStageFindReldo)
	if got := variant(4242); got != knightsVariantReldo {
		t.Fatalf("reldo stage 1 = %q", got)
	}
	if got := variant(thurgoNPCID); got != knightsVariantThurgoEarly {
		t.Fatalf("thurgo stage 1 = %q", got)
	}
	k.quest.SetStage(p, knightsStageFindDwarf)
	if got := variant(thurgoNPCID); got != knightsVariantThurgoNoPie {
		t.Fatalf("thurgo no pie = %q", got)
	}
	p.Inventory().Add(game.NewItem(redberryPieItemID, 1), true)
	if got := variant(thurgoNPCID); got != knightsVariantThurgoPie {
		t.Fatalf("thurgo pie = %q", got)
	}
	k.quest.SetStage(p, knightsStageFindPortrait)
	if got := variant(squireNPCID); got != knightsVariantSquireNoPort {
		t.Fatalf("squire no portrait = %q", got)
	}
	p.Inventory().Add(game.NewItem(portraitItemID, 1), true)
	if got := variant(squireNPCID); got != knightsVariantSquireWithPort {
		t.Fatalf("squire portrait = %q", got)
	}
	if got := variant(thurgoNPCID); got != knightsVariantThurgoPortrait {
		t.Fatalf("thurgo portrait = %q", got)
	}
	k.quest.SetStage(p, knightsStageFindMaterial)
	if got := variant(thurgoNPCID); got != knightsVariantSwordNone {
		t.Fatalf("thurgo no materials = %q", got)
	}
	p.Inventory().Add(game.NewItem(ironBarItemID, 2), true)
	if got := variant(thurgoNPCID); got != knightsVariantSwordBarsOnly {
		t.Fatalf("thurgo bars = %q", got)
	}
	p.Inventory().Add(game.NewItem(bluriteOreItemID, 1), true)
	if got := variant(thurgoNPCID); got != knightsVariantSwordBoth {
		t.Fatalf("thurgo both = %q", got)
	}
	p.Inventory().Add(game.NewItem(bluriteSwordItemID, 1), true)
	if got := variant(thurgoNPCID); got != knightsVariantSwordMade {
		t.Fatalf("thurgo sword made = %q", got)
	}
	if got := variant(squireNPCID); got != knightsVariantSquireSword {
		t.Fatalf("squire sword = %q", got)
	}
	k.quest.SetStage(p, knightsStageComplete)
	if got := variant(squireNPCID); got != knightsVariantAfterQuest {
		t.Fatalf("squire complete = %q", got)
	}
}

func TestKnightsStartAndProgression(t *testing.T) {
	h := newHarness(t)
	k := knightsOf(h)
	p, session := newTestPlayer("knightstart")

	// Mining + combat warning.
	menu := &game.NpcDialogueMenuEvent{Player: p, NPCID: squireNPCID, Prompt: "Start The Knight's Sword quest?"}
	k.warnBeforeStart(menu)
	if menu.Warning == "" {
		t.Fatal("no start warning")
	}

	k.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: squireNPCID, Hook: knightsStartHook})
	if got := k.quest.GetStage(p); got != knightsStageFindReldo {
		t.Fatalf("stage = %d, want 1", got)
	}
	if got := session.GetVarp(knightsVarp); got != knightsStageFindReldo {
		t.Fatalf("varp 122 = %d, want 1", got)
	}
	if !session.hasMessage(knightsStartMessage) {
		t.Fatalf("start message missing: %v", session.messages)
	}

	// Reldo line -> find dwarf.
	line := &game.NpcDialogueLineEvent{Player: p, NPCID: 4242, Text: "Well, not totally random. I do know of one..."}
	k.handleLine(line)
	if line.Before == nil {
		t.Fatal("reldo line set no Before")
	}
	line.Before()
	if got := k.quest.GetStage(p); got != knightsStageFindDwarf {
		t.Fatalf("stage = %d, want 2", got)
	}

	// Pie hand-over: consumed, stage 3, box sequence.
	p.Inventory().Add(game.NewItem(redberryPieItemID, 1), true)
	pie := &game.NpcDialogueActionEvent{Player: p, NPCID: thurgoNPCID, StepID: knightsPieHandoverStepID}
	k.handleAction(pie)
	if !pie.Handled || p.Inventory().GetAmount(redberryPieItemID) != 0 {
		t.Fatalf("pie handled=%v left=%d", pie.Handled, p.Inventory().GetAmount(redberryPieItemID))
	}
	if got := k.quest.GetStage(p); got != knightsStageGavePie {
		t.Fatalf("stage = %d, want 3", got)
	}
	for cycle := int64(1); cycle <= 12; cycle++ {
		h.tasks.Process(cycle)
	}

	// Picture request -> ask squire; squire line -> find portrait.
	picture := &game.NpcDialogueLineEvent{Player: p, NPCID: thurgoNPCID, Text: "Could you bring me a picture of it?"}
	k.handleLine(picture)
	if picture.Before == nil {
		t.Fatal("picture line set no Before")
	}
	picture.Before()
	if got := k.quest.GetStage(p); got != knightsStageAskPortrait {
		t.Fatalf("stage = %d, want 4", got)
	}
	ok := &game.NpcDialogueLineEvent{Player: p, NPCID: squireNPCID, Text: "Ok, I'll try and get that then."}
	k.handleLine(ok)
	if ok.Before == nil {
		t.Fatal("squire line set no Before")
	}
	ok.Before()
	if got := k.quest.GetStage(p); got != knightsStageFindPortrait {
		t.Fatalf("stage = %d, want 5", got)
	}
}

func TestKnightsCupboardAndCompletion(t *testing.T) {
	h := newHarness(t)
	k := knightsOf(h)
	p, session := newTestPlayer("knightcupboard")
	p.SetLocation(game.Location{X: 2986, Y: 3335, Z: 2})
	k.quest.SetStage(p, knightsStageFindPortrait)

	// Sir Vyvin watching (facing the player): refused.
	vyvin := game.NewNPC(sirVyvinNPCID, game.Location{X: 2985, Y: 3335, Z: 2})
	vyvin.SetFace(game.DirEast)
	h.rt.npcsFunc = func() []*game.NPC { return []*game.NPC{vyvin} }
	k.searchCupboard(p)
	if !session.hasMessage("You can't search the cupboard while Sir Vyvin is watching you.") {
		t.Fatalf("watch refusal missing: %v", session.messages)
	}
	if p.Inventory().GetAmount(portraitItemID) != 0 {
		t.Fatal("portrait taken while watched")
	}

	// Vyvin facing away: portrait via the statement chain.
	vyvin.SetFace(game.DirWest)
	k.searchCupboard(p)
	manager := p.GetDialogueManager()
	if manager == nil || !manager.IsActive() {
		t.Fatal("portrait statement chain not active")
	}
	manager.Advance()
	if got := p.Inventory().GetAmount(portraitItemID); got != 1 {
		t.Fatalf("portrait = %d, want 1", got)
	}

	// Portrait hand-over -> materials stage.
	give := &game.NpcDialogueActionEvent{Player: p, NPCID: thurgoNPCID, StepID: knightsPortraitGiveStepID}
	k.handleAction(give)
	if got := k.quest.GetStage(p); got != knightsStageFindMaterial {
		t.Fatalf("stage = %d, want 6", got)
	}
	if p.Inventory().GetAmount(portraitItemID) != 0 {
		t.Fatal("portrait not consumed")
	}

	// Smithing: ore + 2 bars -> blurite sword.
	p.Inventory().Add(game.NewItem(bluriteOreItemID, 1), true)
	p.Inventory().Add(game.NewItem(ironBarItemID, 2), true)
	smith := &game.NpcDialogueActionEvent{Player: p, NPCID: thurgoNPCID, StepID: knightsSwordSmithStepID}
	k.handleAction(smith)
	if smith.Box == nil || len(smith.Box.Items) != 1 || smith.Box.Items[0] != bluriteSwordItemID {
		t.Fatalf("smith box = %+v", smith.Box)
	}
	if p.Inventory().GetAmount(bluriteSwordItemID) != 1 ||
		p.Inventory().GetAmount(bluriteOreItemID) != 0 ||
		p.Inventory().GetAmount(ironBarItemID) != 0 {
		t.Fatal("smithing materials/sword wrong")
	}

	// Hand-in completes: QP, Smithing XP, varp.
	handin := &game.NpcDialogueActionEvent{Player: p, NPCID: squireNPCID, StepID: knightsSwordHandinStepID}
	k.handleAction(handin)
	if !k.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := session.GetVarp(knightsVarp); got != knightsStageComplete {
		t.Fatalf("varp 122 = %d, want 7", got)
	}
	if got := session.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if p.Inventory().GetAmount(bluriteSwordItemID) != 0 {
		t.Fatal("sword not consumed")
	}
	if got := p.Skills().Experience(game.SkillSmithing); got < knightsSmithingXP {
		t.Fatalf("smithing XP = %d, want >= 12725", got)
	}
	lines := knightsJournal(p, k.quest, knightsStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal tail = %v", lines)
	}
}

func TestKnightsMetThurgoSkipsReldo(t *testing.T) {
	h := newHarness(t)
	k := knightsOf(h)
	p, _ := newTestPlayer("knightmet")
	p.SetAttribute(knightsGiantDwarfPieAttribute, true)
	k.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: squireNPCID, Hook: knightsStartHook})
	if got := k.quest.GetStage(p); got != knightsStageFindDwarf {
		t.Fatalf("stage = %d, want 2 (Reldo skipped)", got)
	}
	ask := func(npcID int, text string) *bool {
		return k.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: npcID},
			Text:               text,
		})
	}
	if got := ask(squireNPCID, "already met thurgo"); got == nil || !*got {
		t.Fatalf("met thurgo = %v", got)
	}
	if got := ask(thurgoNPCID, "hasn't already met thurgo"); got == nil || *got {
		t.Fatalf("hasn't met = %v, want false", got)
	}
	if got := ask(squireNPCID, "without 10 mining"); got == nil || !*got {
		t.Fatalf("without mining = %v", got)
	}
}

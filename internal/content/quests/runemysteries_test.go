// Rune Mysteries tests: the variant/condition matrix
// across the three NPCs, the start hook, the item
// hand-ins and recoveries, the conversation resumes,
// the doubted flag, and completion (including the
// withheld-XP reward).
package quests

import (
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func runeOf(h *harness) *runeMysteries {
	return &runeMysteries{rt: h.rt, quest: h.rt.questByKey("rune_mysteries"), pendingStart: make(map[*game.Player]bool)}
}

func TestRuneVariantMatrix(t *testing.T) {
	h := newHarness(t)
	r := runeOf(h)
	p, _ := newTestPlayer("runevariant")
	ctx := func(npcID int) *plugins.NpcDialogueContext {
		return &plugins.NpcDialogueContext{Player: p, NpcID: npcID}
	}
	want := func(npcID int, page, variant string) {
		t.Helper()
		choice := r.selectVariant(ctx(npcID))
		if choice == nil || choice.Page != page || choice.Variant != variant {
			t.Fatalf("npc %d variant = %+v, want %s/%s", npcID, choice, page, variant)
		}
	}
	want(dukeHoracioNPCID, "Rune Mysteries", "starting-off-talking-to-duke-horacio")
	want(11432, "Archmage Sedridor", "standard-dialogue-before-rune-mysteries")
	want(2886, "Aubury", runeVariantAuburyDefault)

	r.quest.SetStage(p, runeStageStarted)
	want(dukeHoracioNPCID, "Rune Mysteries", "starting-off-talking-to-duke-horacio-talking-to-duke-horacio-again")
	want(5034, "Rune Mysteries", "delivering-the-talisman-talking-to-archmage-sedridor-talking-to-sedridor-again-after-not-having-the-talisman-when-first-going-through-the-dialogue")
	p.Inventory().Add(game.NewItem(airTalismanItemID, 1), true)
	want(11433, "Rune Mysteries", runeVariantTalismanDeliver)

	r.quest.SetStage(p, runeStageGivenTalisman)
	if got := r.selectVariant(ctx(dukeHoracioNPCID)); got != nil {
		t.Fatalf("duke at stage 2 = %+v, want nil", got)
	}
	want(11432, "Rune Mysteries", "delivering-the-talisman-talking-to-archmage-sedridor-talking-to-sedridor-after-giving-him-the-talisman-but-before-agreeing-to-go-see-aubury")

	r.quest.SetStage(p, runeStageReceivedPackage)
	want(11432, "Rune Mysteries", "delivering-the-talisman-talking-to-archmage-sedridor-talking-to-sedridor-after-agreeing-to-go-see-aubury-but-before-receiving-the-package")
	want(11434, "Rune Mysteries", runeVariantPackageDeliver)
	p.Inventory().Add(game.NewItem(researchPackageItemID, 1), true)
	want(11432, "Rune Mysteries", "delivering-the-talisman-talking-to-archmage-sedridor-talking-to-sedridor-again")

	r.quest.SetStage(p, runeStageGivenPackage)
	want(2886, "Rune Mysteries", "delivering-the-research-package-talking-to-aubury-talking-to-aubury-after-giving-him-the-package-but-before-he-goes-through-it")

	r.quest.SetStage(p, runeStageReceivedNotes)
	want(11432, "Rune Mysteries", "delivering-the-research-notes-talking-to-sedridor")
	want(2886, "Rune Mysteries", "delivering-the-research-package-talking-to-aubury-talking-to-aubury-after-he-looked-through-the-package-but-before-he-hands-you-the-research-notes")
	p.Inventory().Add(game.NewItem(researchNotesItemID, 1), true)
	want(2886, "Rune Mysteries", "delivering-the-research-package-talking-to-aubury-talking-to-aubury-again")

	r.quest.SetStage(p, runeStageComplete)
	if got := r.selectVariant(ctx(dukeHoracioNPCID)); got != nil {
		t.Fatalf("duke complete = %+v, want nil", got)
	}
	want(11432, "Archmage Sedridor", "standard-dialogue-after-rune-mysteries")
	want(2886, "Aubury", runeVariantAuburyDefault)
}

func TestRuneConditions(t *testing.T) {
	h := newHarness(t)
	r := runeOf(h)
	p, _ := newTestPlayer("runeconditions")
	ask := func(text string) *bool {
		return r.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: 11432},
			Text:               text,
		})
	}
	r.quest.SetStage(p, runeStageStarted)
	if got := ask("If the player does not have the talisman:"); got == nil || !*got {
		t.Fatalf("no talisman = %v, want true", got)
	}
	if got := ask("If the player lost the talisman:"); got == nil || !*got {
		t.Fatalf("lost talisman = %v, want true", got)
	}
	p.Inventory().Add(game.NewItem(airTalismanItemID, 1), true)
	if got := ask("If the player has the talisman:"); got == nil || !*got {
		t.Fatalf("has talisman = %v, want true", got)
	}
	if got := ask("If the player gave the talisman to him without doubting his identity:"); got == nil || !*got {
		t.Fatalf("without doubting = %v, want true", got)
	}
	p.SetAttribute(runeDoubtedAttribute, 1)
	if got := ask("If the player gave the talisman to him while doubting his identity:"); got == nil || !*got {
		t.Fatalf("while doubting = %v, want true", got)
	}
	r.quest.SetStage(p, runeStageReceivedPackage)
	if got := ask("If the player lost the package:"); got == nil || !*got {
		t.Fatalf("lost package = %v, want true", got)
	}
	r.quest.SetStage(p, runeStageReceivedNotes)
	if got := ask("If the player does not have the notes:"); got == nil || !*got {
		t.Fatalf("no notes = %v, want true", got)
	}
	p.SetAttribute(runeDeliveredAttribute, 1)
	if got := ask("If the player has the notes:"); got == nil || !*got {
		t.Fatalf("has notes (delivered) = %v, want true", got)
	}
	if got := ask("If the player is happy:"); got != nil {
		t.Fatalf("unknown condition = %v, want nil", got)
	}
}

func TestRuneFlow(t *testing.T) {
	h := newHarness(t)
	r := runeOf(h)
	p, session := newTestPlayer("runeflow")
	action := func(npcID int, stepID string) *game.NpcDialogueActionEvent {
		event := &game.NpcDialogueActionEvent{Player: p, NPCID: npcID, StepID: stepID}
		r.handleAction(event)
		return event
	}

	// Start: the hook arms, the line commits (no start
	// message for this quest).
	r.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: dukeHoracioNPCID, Hook: runeStartHook})
	line := &game.NpcDialogueLineEvent{Player: p, NPCID: dukeHoracioNPCID, Text: "Sure, no problem."}
	r.handleLine(line)
	if line.After == nil {
		t.Fatal("start line set no After hook")
	}
	line.After()
	if got := r.quest.GetStage(p); got != runeStageStarted {
		t.Fatalf("stage = %d, want 1", got)
	}
	if len(session.messages) != 0 {
		t.Fatalf("start sent messages: %v", session.messages)
	}

	// The Duke hands the talisman over; the varbit sends.
	give := action(dukeHoracioNPCID, "G8M8tV")
	if p.Inventory().GetAmount(airTalismanItemID) != 1 {
		t.Fatal("talisman not given")
	}
	if give.Box == nil || len(give.Box.Items) != 1 {
		t.Fatal("talisman give set no box")
	}
	if got := session.GetVarbit(runeTalismanVarbit); got != 1 {
		t.Fatalf("talisman varbit = %d, want 1", got)
	}

	// Doubting Sedridor records the attribute.
	r.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: 11432, Option: "No, I'll only give it to Sedridor."})
	if got := attrInt(p.GetAttribute(runeDoubtedAttribute)); got != 1 {
		t.Fatalf("doubted = %d, want 1", got)
	}

	// Handing the talisman over advances to stage 2;
	// agreeing advances to stage 3.
	action(11432, "DvfTKd")
	if got := r.quest.GetStage(p); got != runeStageGivenTalisman {
		t.Fatalf("stage = %d, want 2", got)
	}
	agree := &game.NpcDialogueLineEvent{Player: p, NPCID: 11432, Text: "Yes, certainly."}
	r.handleLine(agree)
	agree.After()
	if got := r.quest.GetStage(p); got != runeStageReceivedPackage {
		t.Fatalf("stage = %d, want 3", got)
	}
	action(11432, "-N0E2K")
	if p.Inventory().GetAmount(researchPackageItemID) != 1 {
		t.Fatal("package not given")
	}

	// Aubury takes the package, then hands over the
	// notes (the notes line advances to stage 5).
	action(2886, "44bs50")
	if got := r.quest.GetStage(p); got != runeStageGivenPackage {
		t.Fatalf("stage = %d, want 4", got)
	}
	notesLine := &game.NpcDialogueLineEvent{
		Player: p, NPCID: 2886,
		Text: "Here, take these notes back to Sedridor. They should hopefully give him everything he needs.",
	}
	r.handleLine(notesLine)
	notesLine.Before()
	if got := r.quest.GetStage(p); got != runeStageReceivedNotes {
		t.Fatalf("stage = %d, want 5", got)
	}
	action(2886, "INsogy")
	if p.Inventory().GetAmount(researchNotesItemID) != 1 {
		t.Fatal("notes not given")
	}

	// Sedridor takes the notes; the completion action
	// finishes the quest and pays out.
	action(11432, "XMgO9a")
	if attrInt(p.GetAttribute(runeDeliveredAttribute)) != 1 {
		t.Fatal("notes not marked delivered")
	}
	complete := action(11432, "3-8qg3")
	if !r.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if !complete.Handled || complete.End {
		t.Fatal("completion action should be handled without ending")
	}
	if got := session.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if got := p.Inventory().GetAmount(airTalismanItemID); got != 1 {
		t.Fatalf("reward talisman = %d, want 1", got)
	}
	if got := p.Skills().Experience(game.SkillRunecrafting); got < runeRunecraftXP {
		t.Fatalf("runecraft XP = %d, want >= %d", got, runeRunecraftXP)
	}
	if got := session.GetVarp(runeMysteriesVarp); got != runeStageComplete {
		t.Fatalf("varp 63 = %d, want 6", got)
	}
}

func TestRuneWithheldReward(t *testing.T) {
	h := newHarness(t)
	r := runeOf(h)
	p, _ := newTestPlayer("runewithheld")
	r.quest.SetStage(p, runeStageReceivedNotes)
	p.SetAttribute(runeDeliveredAttribute, 1)
	no := false
	if !r.quest.Complete(p, CompleteOptions{Experience: &no}) {
		t.Fatal("complete failed")
	}
	if got := p.Skills().Experience(game.SkillRunecrafting); got != 0 {
		t.Fatalf("withheld runecraft XP = %d, want 0", got)
	}
	if !r.quest.ExperienceWithheld(p) {
		t.Fatal("withheld completion not recorded")
	}
}

func TestRuneRecoveryAndFullInventory(t *testing.T) {
	h := newHarness(t)
	r := runeOf(h)
	p, session := newTestPlayer("runerecovery")
	r.quest.SetStage(p, runeStageStarted)
	// The Duke replaces a lost talisman.
	replace := &game.NpcDialogueActionEvent{Player: p, NPCID: dukeHoracioNPCID, StepID: "iRfiOS"}
	r.handleAction(replace)
	if p.Inventory().GetAmount(airTalismanItemID) != 1 {
		t.Fatal("talisman not replaced")
	}
	// A full inventory refuses the package with the TS
	// message, without advancing.
	r.quest.SetStage(p, runeStageGivenTalisman)
	for i := 0; i < 28; i++ {
		p.Inventory().Add(game.NewItem(eggItemID, 1), true)
	}
	give := &game.NpcDialogueActionEvent{Player: p, NPCID: 11432, StepID: "UDdwCx"}
	r.handleAction(give)
	if !session.hasMessage("Make some room in your inventory and speak to me again for the package.") {
		t.Fatalf("full-inventory message missing: %v", session.messages)
	}
	if got := r.quest.GetStage(p); got != runeStageGivenTalisman {
		t.Fatalf("stage = %d, want 2 (refused)", got)
	}
}

func TestRuneTailAfterAndResume(t *testing.T) {
	steps := []definition.DialogueStep{
		{Type: "line", Text: "before"},
		{Type: "condition", Steps: []definition.DialogueStep{
			{ID: "anchor", Type: "message", Steps: []definition.DialogueStep{{Type: "line", Text: "nested"}}},
			{Type: "line", Text: "after"},
		}},
		{Type: "end"},
	}
	tail := runeTailAfter(steps, "anchor")
	if len(tail) != 2 || tail[0].Text != "nested" || tail[1].Text != "after" {
		t.Fatalf("tail = %+v", tail)
	}
	if got := runeTailAfter(steps, "missing"); got != nil {
		t.Fatalf("missing anchor = %+v, want nil", got)
	}

	h := newHarness(t)
	r := runeOf(h)
	p, _ := newTestPlayer("runeresume")
	var started *game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		started = req
		req.Handled = true
	}
	event := &game.NpcDialogueActionEvent{Player: p, NPCID: 11432, StepID: "EpfUcz"}
	r.handleAction(event)
	if !event.Handled {
		t.Fatal("resume step not handled")
	}
	if started == nil || started.Variant != runeVariantTalismanDeliver || started.Select == nil {
		t.Fatalf("resume request = %+v", started)
	}
	if got := started.Select(steps); got != nil {
		t.Fatalf("resume select on anchorless steps = %+v, want nil", got)
	}
	notes := &game.NpcDialogueActionEvent{Player: p, NPCID: 2886, StepID: "5g64gx"}
	r.handleAction(notes)
	if started == nil || started.Variant != runeVariantPackageDeliver {
		t.Fatalf("notes resume request = %+v", started)
	}
	got := started.Select(steps)
	if len(got) != 1 || got[0].ID != "INsogy" || got[0].Text != "Aubury hands you some research notes." {
		t.Fatalf("notes resume steps = %+v", got)
	}
}

func TestRuneTalismanFlagRestore(t *testing.T) {
	h := newHarness(t)
	r := runeOf(h)
	p, session := newTestPlayer("runeflag")
	r.restoreTalismanFlag(p)
	if got := session.GetVarbit(runeTalismanVarbit); got != 0 {
		t.Fatalf("varbit before start = %d, want 0", got)
	}
	r.quest.SetStage(p, runeStageStarted)
	r.restoreTalismanFlag(p)
	if got := session.GetVarbit(runeTalismanVarbit); got != 1 {
		t.Fatalf("varbit after start = %d, want 1", got)
	}
}

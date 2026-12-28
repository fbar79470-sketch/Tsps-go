// Doric's Quest tests: the variant/condition matrix,
// the start hook, the hand-in, the menu warning, the
// smithy gate, and the journal lines.
package quests

import (
	"testing"

	"osrs-go-server/internal/content/smithing"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func giveMaterials(p *game.Player) {
	p.Inventory().Add(game.NewItem(clayItemID, 6), true)
	p.Inventory().Add(game.NewItem(copperOreItemID, 4), true)
	p.Inventory().Add(game.NewItem(ironOreItemID, 2), true)
}

func doricsOf(h *harness) *dorics {
	return &dorics{rt: h.rt, quest: h.rt.questByKey("dorics_quest")}
}

func TestDoricsVariantMatrix(t *testing.T) {
	h := newHarness(t)
	d := doricsOf(h)
	p, _ := newTestPlayer("variant")
	ctx := func() *plugins.NpcDialogueContext {
		return &plugins.NpcDialogueContext{Player: p, NpcID: doricNPCID}
	}
	choice := d.selectVariant(ctx())
	if choice == nil || choice.Page != "Doric's Quest" || choice.Variant != "starting-off" {
		t.Fatalf("stage 0 variant = %+v", choice)
	}
	d.quest.SetStage(p, doricsStageStarted)
	choice = d.selectVariant(ctx())
	if choice == nil || choice.Variant != "starting-off-talking-to-doric-without-all-of-the-materials" {
		t.Fatalf("started variant = %+v", choice)
	}
	giveMaterials(p)
	choice = d.selectVariant(ctx())
	if choice == nil || choice.Variant != "starting-off-returning-with-all-the-materials" {
		t.Fatalf("returning variant = %+v", choice)
	}
	d.quest.SetStage(p, doricsStageDone)
	choice = d.selectVariant(ctx())
	if choice == nil || choice.Page != "Doric" || choice.Variant != "after-doric-s-quest" {
		t.Fatalf("complete variant = %+v", choice)
	}
	other := &plugins.NpcDialogueContext{Player: p, NpcID: 1}
	if d.selectVariant(other) != nil {
		t.Fatal("non-Doric variant answered")
	}
}

func TestDoricsConditions(t *testing.T) {
	h := newHarness(t)
	d := doricsOf(h)
	p, _ := newTestPlayer("conditions")
	ask := func(text string) *bool {
		return d.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: doricNPCID},
			Text:               text,
		})
	}
	if got := ask("If the player already has all of the materials:"); got == nil || *got {
		t.Fatalf("has-all (none carried) = %v, want false", got)
	}
	if got := ask("If the player does not already have all of the materials:"); got == nil || !*got {
		t.Fatalf("not-has-all = %v, want true", got)
	}
	giveMaterials(p)
	p.Inventory().Add(game.NewItem(clayItemID, 1), true) // 7 clay: not exact
	if got := ask("If the player already has all of the materials:"); got == nil || !*got {
		t.Fatalf("has-all = %v, want true", got)
	}
	if got := ask("If the player has the exact amounts:"); got == nil || *got {
		t.Fatalf("exact (7 clay) = %v, want false", got)
	}
	if got := ask("If the player does not have 15 Mining:"); got == nil || !*got {
		t.Fatalf("mining<15 = %v, want true", got)
	}
	p.Skills().SetCurrentLevel(game.SkillMining, 15, true)
	if got := ask("If the player does not have 15 Mining:"); got == nil || *got {
		t.Fatalf("mining>=15 = %v, want false", got)
	}
	if got := ask("If the player is happy:"); got != nil {
		t.Fatalf("unknown condition = %v, want nil", got)
	}
}

func TestDoricsStartLine(t *testing.T) {
	h := newHarness(t)
	d := doricsOf(h)
	p, session := newTestPlayer("startline")
	event := &game.NpcDialogueLineEvent{
		Player: p, NPCID: doricNPCID,
		Text: "Clay is what I use more than anything, to make casts. Could you get me 6 clay?",
	}
	d.handleLine(event)
	if event.Before == nil {
		t.Fatal("start line set no Before hook")
	}
	event.Before()
	if got := d.quest.GetStage(p); got != doricsStageStarted {
		t.Fatalf("stage = %d, want 10", got)
	}
	if got := session.GetVarp(doricsVarp); got != doricsStageStarted {
		t.Fatalf("varp 31 = %d, want 10", got)
	}
	if !session.hasMessage(doricsStartMessage) {
		t.Fatalf("start message missing: %v", session.messages)
	}
	if got := p.Inventory().GetAmount(bronzePickaxeItemID); got != 1 {
		t.Fatalf("pickaxes = %d, want 1", got)
	}
	// A second pass does not re-commit.
	event.Before()
	if got := p.Inventory().GetAmount(bronzePickaxeItemID); got != 1 {
		t.Fatalf("pickaxes after re-run = %d, want 1", got)
	}
}

func TestDoricsStartLineFullInventory(t *testing.T) {
	h := newHarness(t)
	d := doricsOf(h)
	p, session := newTestPlayer("fullinv")
	for i := 0; i < game.InventoryCapacity; i++ {
		p.Inventory().Add(game.NewItem(bronzePickaxeItemID, 1), true)
	}
	event := &game.NpcDialogueLineEvent{
		Player: p, NPCID: doricNPCID,
		Text: "Clay is what I use more than anything, to make casts.",
	}
	d.handleLine(event)
	event.Before()
	if got := d.quest.GetStage(p); got != 0 {
		t.Fatalf("stage = %d, want 0 (no commit)", got)
	}
	if !session.hasMessage("Not enough space in your inventory.") {
		t.Fatalf("full message missing: %v", session.messages)
	}
	if session.hasMessage(doricsStartMessage) {
		t.Fatal("start message sent on refused start")
	}
}

func TestDoricsHandInMessage(t *testing.T) {
	h := newHarness(t)
	d := doricsOf(h)
	p, _ := newTestPlayer("handinmsg")
	d.quest.SetStage(p, doricsStageStarted)
	// Without materials: the message ends the dialogue.
	event := &game.NpcDialogueActionEvent{Player: p, NPCID: doricNPCID, StepID: "NpBbL9"}
	d.handleMessage(event)
	if !event.End || event.Box != nil {
		t.Fatalf("lacking-materials message = %+v", event)
	}
	// With materials: item box + animations.
	giveMaterials(p)
	doric := game.NewNPC(doricNPCID, game.Location{X: 2952, Y: 3451, Z: 0})
	event = &game.NpcDialogueActionEvent{Player: p, NPCID: doricNPCID, StepID: "n6fQmN", NPC: doric}
	d.handleMessage(event)
	if event.Box == nil || len(event.Box.Items) != 1 || event.Box.Items[0] != copperOreItemID {
		t.Fatalf("hand-in box = %+v", event.Box)
	}
	if event.End {
		t.Fatal("hand-in message ended the dialogue")
	}
	// The statement step.
	event = &game.NpcDialogueActionEvent{Player: p, NPCID: doricNPCID, StepID: doricsStatementStep}
	d.handleMessage(event)
	if event.Box == nil || !event.Box.Statement {
		t.Fatalf("statement box = %+v", event.Box)
	}
}

func TestDoricsHandIn(t *testing.T) {
	h := newHarness(t)
	d := doricsOf(h)
	p, session := newTestPlayer("handin")
	d.quest.SetStage(p, doricsStageStarted)
	giveMaterials(p)
	p.Inventory().Add(game.NewItem(clayItemID, 2), true) // spares stay
	event := &game.NpcDialogueActionEvent{Player: p, NPCID: doricNPCID, StepID: "wEuzw0"}
	d.handleHandIn(event)
	if !event.Handled || !event.End {
		t.Fatalf("hand-in event = %+v", event)
	}
	if !d.quest.IsComplete(p) {
		t.Fatal("quest not complete after hand-in")
	}
	if got := p.Inventory().GetAmount(clayItemID); got != 2 {
		t.Fatalf("clay left = %d, want 2 spares", got)
	}
	if got := p.Inventory().GetAmount(copperOreItemID); got != 0 {
		t.Fatalf("copper left = %d, want 0", got)
	}
	if got := p.Inventory().GetAmount(coinsItemID); got != doricsCoinsReward {
		t.Fatalf("coins = %d, want 180", got)
	}
	if got := session.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("varp 101 = %d, want 1", got)
	}
	// Guards: not started / lacking materials do not complete.
	p2, _ := newTestPlayer("handinguard")
	event2 := &game.NpcDialogueActionEvent{Player: p2, NPCID: doricNPCID, StepID: "M4gVPX"}
	d.handleHandIn(event2)
	if d.quest.IsComplete(p2) {
		t.Fatal("hand-in completed an unstarted quest")
	}
	d.quest.SetStage(p2, doricsStageStarted)
	d.handleHandIn(event2)
	if d.quest.IsComplete(p2) {
		t.Fatal("hand-in completed without materials")
	}
}

func TestDoricsMenuWarning(t *testing.T) {
	h := newHarness(t)
	d := doricsOf(h)
	p, _ := newTestPlayer("warning")
	event := &game.NpcDialogueMenuEvent{Player: p, NPCID: doricNPCID, Prompt: "Start Doric's Quest?"}
	d.warnBeforeStart(event)
	if event.Warning != doricsWarnMessage {
		t.Fatalf("warning = %q", event.Warning)
	}
	p.Skills().SetCurrentLevel(game.SkillMining, 15, true)
	event.Warning = ""
	d.warnBeforeStart(event)
	if event.Warning != "" {
		t.Fatalf("warning at 15 Mining = %q, want none", event.Warning)
	}
}

type fakeObject struct{ id int }

func (o fakeObject) ID() int                 { return o.id }
func (o fakeObject) Location() game.Location { return game.Location{} }
func (o fakeObject) Type() int               { return 10 }
func (o fakeObject) Face() int               { return 0 }

func TestDoricsSmithyGate(t *testing.T) {
	h := newHarness(t)
	d := doricsOf(h)
	p, _ := newTestPlayer("smithy")
	var started *game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		started = req
		req.Handled = true
	}
	// Pre-completion: the anvil click is claimed and the
	// refusal transcript starts.
	event := &plugins.ObjectInteractionEvent{Player: p, ObjectID: doricsAnvilID}
	if !d.handleSmithyObject(event) {
		t.Fatal("anvil click not claimed pre-completion")
	}
	if started == nil || started.Variant != "starting-off-attempting-to-use-his-anvils-before-the-quest" ||
		started.VariantPage != "Doric's Quest" || started.NPCID != doricNPCID || started.DefinitionName != "Doric" {
		t.Fatalf("transcript request = %+v", started)
	}
	// The whetstone plays its own variant.
	started = nil
	event = &plugins.ObjectInteractionEvent{Player: p, ObjectID: doricsWhetstoneID}
	if !d.handleSmithyObject(event) {
		t.Fatal("whetstone click not claimed")
	}
	if started == nil || started.Variant != "starting-off-attempting-to-use-his-whetstone-before-the-quest" {
		t.Fatalf("whetstone variant = %+v", started)
	}
	// Another anvil falls through.
	if d.handleSmithyObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 2097}) {
		t.Fatal("foreign anvil claimed")
	}
	// The anvil-access form denies + handles.
	req := &smithing.AnvilAccessRequest{Player: p, Object: fakeObject{doricsAnvilID}}
	d.handleSmithyAccess(req)
	if !req.Denied || !req.Handled {
		t.Fatalf("anvil access = %+v, want denied+handled", req)
	}
	// Post-completion everything falls through.
	d.quest.SetStage(p, doricsStageDone)
	if d.handleSmithyObject(&plugins.ObjectInteractionEvent{Player: p, ObjectID: doricsAnvilID}) {
		t.Fatal("anvil claimed post-completion")
	}
	req = &smithing.AnvilAccessRequest{Player: p, Object: fakeObject{doricsAnvilID}}
	d.handleSmithyAccess(req)
	if req.Denied || req.Handled {
		t.Fatalf("anvil access post-completion = %+v", req)
	}
}

func TestDoricsJournal(t *testing.T) {
	h := newHarness(t)
	d := doricsOf(h)
	p, _ := newTestPlayer("journal")
	lines := doricsJournal(p, d.quest, 0, nil)
	if len(lines) != 5 || lines[0] != "I can start this quest by speaking to" {
		t.Fatalf("not-started journal = %v", lines)
	}
	lines = doricsJournal(p, d.quest, doricsStageStarted, nil)
	if len(lines) != 6 || lines[3] != "6 Clay" {
		t.Fatalf("started journal = %v", lines)
	}
	giveMaterials(p)
	lines = doricsJournal(p, d.quest, doricsStageStarted, nil)
	if lines[3] != "<str>6 Clay</str>" || lines[5] != "<str>2 Iron ore</str>" {
		t.Fatalf("carried journal = %v", lines)
	}
	lines = doricsJournal(p, d.quest, doricsStageDone, nil)
	if len(lines) != 5 || lines[4] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal = %v", lines)
	}
}

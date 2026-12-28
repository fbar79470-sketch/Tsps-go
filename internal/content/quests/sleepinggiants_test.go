package quests

// Sleeping Giants tests: the Smithing gate and intro
// cutscene, the three tool repairs and the commission
// fade, then the crate, the giants-foundry step chain,
// tool-check lines and completion rewards. The foundry
// minigame is not ported yet, so its events are recorded
// and driven directly.

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type sgCapture struct {
	events []emittedEvent
}

func (c *sgCapture) find(name string) []any {
	var out []any
	for _, event := range c.events {
		if event.name == name {
			out = append(out, event.payload)
		}
	}
	return out
}

func sgFixture(t *testing.T) (*p132Fixture, *sleepingGiants, *sgCapture) {
	t.Helper()
	var s *sleepingGiants
	capture := &sgCapture{}
	f := newP132Fixture(t, func(rt *runtime, api *plugins.Api) {
		s = registerSleepingGiants(rt, api)
		for _, name := range []string{
			"giants-foundry:process", "giants-foundry:leave",
			"giants-foundry:start-commission",
			"giants-foundry:discard-preform",
		} {
			name := name
			api.OnCustomEvent(name, func(payload any) {
				capture.events = append(capture.events,
					emittedEvent{name: name, payload: payload})
			})
		}
	})
	return f, s, capture
}

func sgLine(s *sleepingGiants, p *game.Player, npcID int, text string) *game.NpcDialogueLineEvent {
	event := &game.NpcDialogueLineEvent{Player: p, NPCID: npcID, Text: text}
	s.handleLine(event)
	return event
}

func sgObject(s *sleepingGiants, p *game.Player, objectID, x, y, click int) *plugins.ObjectInteractionEvent {
	event := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: objectID, ClickType: click,
		Location: game.Location{X: x, Y: y, Z: 0},
	}
	s.handleObject(event)
	return event
}

func TestSleepingGiantsGateAndIntro(t *testing.T) {
	f, s, _ := sgFixture(t)
	if s.quest.Key() != "sleeping_giants" || s.quest.Def().VarbitID != sgStageVarbit {
		t.Fatalf("def = %+v", s.quest.Def())
	}
	p, sess := newTestPlayer("sgIntro")

	// Login at stage 0 spawns the surface Hill Giant.
	s.handleLogin(&plugins.PlayerLoginEvent{Player: p})
	if s.surfaceKovacs[p] == nil || s.surfaceKovacs[p].ID != sgHillGiantID {
		t.Fatalf("surface kovac = %v", s.surfaceKovacs[p])
	}
	// Cave before starting plays the cave transcript.
	sgObject(s, p, sgCaveID, 3366, 3148, 1)
	if got := f.startRequests[len(f.startRequests)-1].Variant; got != "starting-out-entering-the-cave-before-starting-the-quest" {
		t.Fatalf("cave variant = %q", got)
	}
	// Strike under 15 Smithing refuses.
	strike := &plugins.NpcInteractionEvent{
		Player: p, NPC: s.surfaceKovacs[p], NpcID: sgHillGiantID, ClickType: 1}
	if !s.handleNpcInteraction(strike) || !strike.Handled {
		t.Fatal("strike not claimed")
	}
	if !sess.hasMessage("You need a Smithing level of 15 to help Kovac.") {
		t.Fatalf("smithing refusal missing: %v", sess.messages)
	}
	p.Skills().SetMaxLevels(game.SkillSmithing, 15, false)
	s.handleNpcInteraction(strike)
	if got := f.startRequests[len(f.startRequests)-1].Variant; got != "starting-out-talking-to-kovac" {
		t.Fatalf("strike variant = %q", got)
	}

	// Start hook, then the cutscene action.
	s.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: sgHillGiantID, Hook: sgStartHook})
	p86Stage(t, s.quest, p, sgStageStarted, "start")
	if got := p81Attr(p, sgIntroAttr); got != 5 {
		t.Fatalf("intro attr = %d, want 5", got)
	}
	if sess.varbitStat[sgStageVarbit] != 5 {
		t.Fatalf("live stage varbit = %d, want 5", sess.varbitStat[sgStageVarbit])
	}
	cutscene := &game.NpcDialogueActionEvent{
		Player: p, NPCID: sgHillGiantID, StepID: "Y4oYGg"}
	s.handleAction(cutscene)
	if !cutscene.Handled {
		t.Fatal("cutscene action unhandled")
	}
	workshop := s.workshops[p]
	if workshop == nil || !workshop.scene {
		t.Fatal("workshop scene not running")
	}
	if p.Location() != sgFoundryLanding {
		t.Fatalf("foundry landing = %v", p.Location())
	}
	if workshop.kovac == nil || workshop.kovac.ContentID() != sgKovac2ID {
		t.Fatalf("kovac transform = %v", workshop.kovac)
	}
	if s.surfaceKovacs[p] != nil {
		t.Fatal("surface kovac survived the cutscene")
	}
	if sess.varbitStat[6719] != 2 || sess.varbitStat[12393] != 1 {
		t.Fatal("scene controls varbits not set")
	}
	if sess.varbitStat[sgStageVarbit] != 10 {
		t.Fatalf("live stage varbit = %d, want 10", sess.varbitStat[sgStageVarbit])
	}
	// Scene input is blocked; inventory clicks are not.
	blocked := &plugins.WorldInputEvent{Player: p, PacketType: "npc_option"}
	s.blockSceneInput(blocked)
	if !blocked.Handled {
		t.Fatal("npc_option not blocked during scene")
	}
	open := &plugins.WorldInputEvent{Player: p, PacketType: "inventory_action"}
	s.blockSceneInput(open)
	if open.Handled {
		t.Fatal("inventory_action blocked during scene")
	}
	keyboard := map[string]any{"player": p, "packet": map[string]any{"active": true}}
	s.blockSceneKeyboard(keyboard)
	if keyboard["packet"].(map[string]any)["active"] != false {
		t.Fatal("keyboard movement not blocked during scene")
	}

	f.processTicks(35)
	if len(sess.cameraMoves) == 0 {
		t.Fatal("no camera moves during intro")
	}
	if got := f.startRequests[len(f.startRequests)-1].Variant; got != "starting-out-talking-to-kovac" {
		t.Fatalf("intro dialogue variant = %q", got)
	}
	woah := sgLine(s, p, sgKovacID, "Woah... What is this place?")
	if woah.After == nil {
		t.Fatal("woah line has no After")
	}
	woah.After()
	f.processTicks(3)
	fix := sgLine(s, p, sgKovacID, "We fix tools...")
	if fix.After == nil {
		t.Fatal("we-fix-tools line has no After")
	}
	fix.After()
	if workshop.scene {
		t.Fatal("scene still running after intro")
	}
	if got := p81Attr(p, sgIntroAttr); got != 15 {
		t.Fatalf("intro attr = %d, want 15", got)
	}
	if sess.varbitStat[6719] != 0 || sess.cameraResets == 0 {
		t.Fatal("controls/camera not released after intro")
	}
	if workshop.kovac.ContentID() != sgKovacID {
		t.Fatal("kovac not transformed back")
	}
	if got := p132Variant(s.selectVariant, p, sgKovacID); got != "what-is-this-a-workshop-for-giants-talking-to-kovac" {
		t.Fatalf("stage 1 kovac variant = %q", got)
	}
	if !p132JournalHas(s.journal(p, s.quest, 0, nil), "Smithing level of 15") {
		t.Fatal("stage 0 journal lacks the Smithing requirement")
	}
}

func TestSleepingGiantsRepairsAndCommission(t *testing.T) {
	f, s, capture := sgFixture(t)
	p, sess := newTestPlayer("sgRepairs")
	s.quest.SetStage(p, sgStageStarted)
	p.SetAttribute(sgIntroAttr, 15)

	// Cave entry builds the workshop with broken tools.
	sgObject(s, p, sgCaveID, 3366, 3148, 1)
	if p.Location() != sgFoundryLanding {
		t.Fatalf("cave landing = %v", p.Location())
	}
	workshop := s.workshops[p]
	if workshop == nil || workshop.kovac == nil {
		t.Fatal("workshop/kovac not built on cave entry")
	}
	if len(f.objects) != 3 {
		t.Fatalf("placed tools = %d, want 3", len(f.objects))
	}
	// Inspecting the lava pool before the commission.
	sgObject(s, p, sgLavaPoolID, 3364, 11488, 1)
	if got := f.startRequests[len(f.startRequests)-1].Variant; got != "what-is-this-a-workshop-for-giants-inspecting-objects-lava-pool" {
		t.Fatalf("lava variant = %q", got)
	}

	repair := func(parentID int, ticks int) {
		t.Helper()
		sgObject(s, p, parentID, 3363, 11496, 1)
		if _, ok := s.repairTool[p]; !ok {
			t.Fatalf("repair menu for %d not armed", parentID)
		}
		s.handleChoice(&game.NpcDialogueChoiceEvent{
			Player: p, NPCID: sgKovacID, Option: "Yes."})
		if _, ok := s.pendingRepair[p]; !ok {
			t.Fatalf("repair for %d not pending (materials?)", parentID)
		}
		line := sgLine(s, p, sgKovacID,
			"That looks like it'll do the trick. What do you think?")
		if line.Before == nil {
			t.Fatal("repair line has no Before")
		}
		line.Before()
		f.processTicks(ticks)
	}

	// Trip hammer without materials: the condition branch
	// answers and nothing is pending.
	sgObject(s, p, 44773, 3363, 11496, 1)
	s.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: sgKovacID, Option: "Yes."})
	if _, ok := s.pendingRepair[p]; ok {
		t.Fatal("repair pending without materials")
	}
	if got, ok := p132Condition(s.answerCondition, p, sgKovacID, "", "FNsqM2"); !ok || !got {
		t.Fatalf("no-materials condition = %v,%v, want true,true", got, ok)
	}

	p81Give(p, sgOakLogsID, 3)
	p81Give(p, 1539, 10) // steel nails
	p81Give(p, sgHammerID, 1)
	p81Give(p, sgChiselID, 1)
	p81Give(p, sgWoolID, 1)

	repair(44773, 6) // trip hammer, 5 ticks
	if !s.hasBit(p, sgBitTripRepaired) || sess.varbitStat[13904] != sgRepairedValue {
		t.Fatal("trip hammer not repaired")
	}
	if p81Has(p, sgOakLogsID, 3) || sgNails(p) != 5 {
		t.Fatal("trip hammer materials not consumed")
	}
	repair(44774, 13) // grindstone, 12 ticks, chisel kept
	if !s.hasBit(p, sgBitGrindRepaired) || !p81Has(p, sgChiselID, 1) {
		t.Fatal("grindstone not repaired / chisel lost")
	}
	repair(44775, 9) // polishing wheel, 8 ticks
	if !s.allRepaired(p) {
		t.Fatal("not all tools repaired")
	}
	p86Stage(t, s.quest, p, sgStageToolsRepaired, "tools repaired")
	if p81Has(p, sgOakLogsID, 1) || sgNails(p) != 0 || p81Has(p, sgWoolID, 1) {
		t.Fatal("polishing materials not consumed")
	}
	if got := p132Variant(s.selectVariant, p, sgKovacID); got != "what-is-this-a-workshop-for-giants-talking-to-kovac-after-all-the-tools-are-repaired" {
		t.Fatalf("stage 2 variant = %q", got)
	}
	if !p132JournalHas(s.journal(p, s.quest, sgStageToolsRepaired, nil), "speak to") {
		t.Fatal("journal lacks the speak-to-Kovac line")
	}

	// Briefing line, then the commission fade out of the
	// workshop.
	agree := sgLine(s, p, sgKovacID, "Kovac agree. Ready to make sword?")
	agree.Before()
	if !s.hasBit(p, sgBitBriefed) {
		t.Fatal("briefed bit not set")
	}
	if sess.varbitStat[sgStageVarbit] != 20 {
		t.Fatalf("live stage = %d, want 20 once briefed", sess.varbitStat[sgStageVarbit])
	}
	start := sgLine(s, p, sgKovacID, "then we can start.")
	start.After()
	p86Stage(t, s.quest, p, sgStageCommission, "commission")
	if sess.varbitStat[sgStageVarbit] != 25 {
		t.Fatalf("live stage = %d, want 25", sess.varbitStat[sgStageVarbit])
	}
	f.processTicks(6)
	if s.workshops[p] != nil {
		t.Fatal("workshop not left after commission fade")
	}
	if p.Location() != (game.Location{X: 3366, Y: 11495, Z: 0}) {
		t.Fatalf("fade landing = %v", p.Location())
	}
	if len(sess.closedSubs) == 0 {
		t.Fatal("fade sub-interface not closed")
	}
	if len(capture.find("giants-foundry:leave")) == 0 {
		t.Fatal("foundry leave event not emitted")
	}
}

func TestSleepingGiantsCrateFoundryAndComplete(t *testing.T) {
	f, s, capture := sgFixture(t)
	p, sess := newTestPlayer("sgSword")
	s.quest.SetStage(p, sgStageToolsRepaired)
	s.enterWorkshop(p)

	// Commission line starts the tutorial sword.
	need := sgLine(s, p, sgKovacID, "Kovac need a Flat Broad sword.")
	need.Before()
	p86Stage(t, s.quest, p, sgStageCommission, "tutorial commission")
	if got := s.tutorial(p); got != 5 {
		t.Fatalf("tutorial = %d, want 5", got)
	}
	commissions := capture.find("giants-foundry:start-commission")
	if len(commissions) != 1 {
		t.Fatalf("start-commission emits = %d", len(commissions))
	}
	commission := commissions[0].(*GiantsFoundryStartCommissionEvent)
	if !commission.Tutorial || len(commission.Words) != 2 ||
		commission.Words[0] != 3 || commission.Words[1] != 4 {
		t.Fatalf("commission = %+v, want Flat Broad [3 4] tutorial", commission)
	}
	if s.workshops[p].kovac.ContentID() != sgKovac3ID {
		t.Fatal("kovac not transformed for the commission")
	}
	// Access answers: foundry open, mould gated until briefed.
	access := &GiantsFoundryAccessEvent{Player: p}
	s.answerAccess(access)
	if !access.Allowed {
		t.Fatal("foundry access refused at commission")
	}
	mould := &GiantsFoundryAccessEvent{Player: p, Allowed: true}
	s.answerMouldAccess(mould)
	if mould.Allowed {
		t.Fatal("mould access allowed before briefing")
	}
	load := sgLine(s, p, sgKovacID, "Load metals into crucible until it looks full.")
	load.Before()
	if got := s.tutorial(p); got != sgTutorialCommission {
		t.Fatalf("tutorial = %d, want %d", got, sgTutorialCommission)
	}

	// Crate: search transcript, then the take message.
	sgObject(s, p, sgSupplyBoxID, 3365, 11482, 1)
	if got := f.startRequests[len(f.startRequests)-1].Variant; got != "make-a-sword-searching-crate" {
		t.Fatalf("crate variant = %q", got)
	}
	take := &game.NpcDialogueActionEvent{
		Player: p, NPCID: sgKovacID, StepID: "BkbGGN", Kind: "message"}
	s.handleAction(take)
	if take.Box == nil || !take.Box.Statement {
		t.Fatal("crate message not boxed as statement")
	}
	p86Stage(t, s.quest, p, sgStageCrateLooted, "crate looted")
	if got := p.Inventory().GetAmount(2349); got != 8 {
		t.Fatalf("bronze bars = %d, want 8", got)
	}
	if got := p81FreeSlots(p); got != 28-sgCrateSlotsRequired {
		t.Fatalf("free slots = %d, want %d", got, 28-sgCrateSlotsRequired)
	}
	sgObject(s, p, sgSupplyBoxID, 3365, 11482, 1)
	if !sess.hasMessage("The crate is empty.") {
		t.Fatal("empty crate message missing")
	}
	// Bucket pile and waterfall fill.
	sgObject(s, p, sgBucketPileID, sgBucketPileTile.X, sgBucketPileTile.Y, 1)
	if !p81Has(p, sgBucketID, 1) {
		t.Fatal("bucket not taken from pile")
	}
	fill := &plugins.ItemOnObjectEvent{
		Player: p, ObjectID: sgWaterfallID, ItemID: sgBucketID}
	s.handleItemOnObject(fill)
	if !fill.Handled || !p81Has(p, sgBucketWaterID, 1) {
		t.Fatal("bucket not filled at waterfall")
	}

	// Foundry steps drive the stage chain.
	step := func(name string) {
		s.handleFoundryStep(&GiantsFoundryStepEvent{Player: p, Step: name})
	}
	step("metal-added")
	if got := s.tutorial(p); got != sgTutorialFirstMetal {
		t.Fatalf("tutorial = %d, want %d", got, sgTutorialFirstMetal)
	}
	step("crucible-full")
	p86Stage(t, s.quest, p, sgStageCrucibleFull, "crucible full")
	if got := p132Variant(s.selectVariant, p, sgKovacID); got != "make-a-sword-talking-to-kovac-after-filling-the-crucible" {
		t.Fatalf("crucible variant = %q", got)
	}
	forte := sgLine(s, p, sgKovacID, "a forte, a blade and a tip.")
	forte.Before()
	if !s.hasBit(p, sgBitMouldBriefed) || s.tutorial(p) != sgTutorialMouldBriefed {
		t.Fatal("mould briefing not recorded")
	}
	mould.Allowed = true
	s.answerMouldAccess(mould)
	if !mould.Allowed {
		t.Fatal("mould access refused after briefing")
	}
	step("mould-set")
	p86Stage(t, s.quest, p, sgStageMouldSet, "mould set")
	ready := sgLine(s, p, sgKovacID, "Well done little one. We are ready.")
	ready.Before()
	if !s.hasBit(p, sgBitMouldChecked) {
		t.Fatal("mould-checked bit not set")
	}
	step("poured")
	p86Stage(t, s.quest, p, sgStagePoured, "poured")
	sess.varbitStat[sgMouldStateVarbit] = sgMouldCooled
	if got := p132Variant(s.selectVariant, p, sgKovacID); got != "make-a-sword-talk-to-kovac-after-using-a-bucket-of-water" {
		t.Fatalf("cooled variant = %q", got)
	}
	step("preform-taken")
	p86Stage(t, s.quest, p, sgStagePreformTaken, "preform taken")

	// Tool-check interruptions.
	wrongTool := &GiantsFoundryToolCheckEvent{
		Player: p, RightTool: false, RightTemperature: true, RequiredTool: 0}
	s.answerToolCheck(wrongTool)
	if !wrongTool.Stop {
		t.Fatal("wrong-tool check did not stop")
	}
	if got := f.startRequests[len(f.startRequests)-1].Variant; got != "make-a-sword-using-a-preform-that-has-not-been-completely-hammered-on-the-grindstone-or-polishing-wheel" {
		t.Fatalf("wrong-tool variant = %q", got)
	}
	cold := &GiantsFoundryToolCheckEvent{
		Player: p, RightTool: true, RightTemperature: false,
		Tool: 1, Temperature: 100, Minimum: 500}
	s.answerToolCheck(cold)
	if got := f.startRequests[len(f.startRequests)-1].Variant; got != "make-a-sword-using-a-preform-that-is-too-cold-on-the-grindstone" {
		t.Fatalf("cold variant = %q", got)
	}
	fine := &GiantsFoundryToolCheckEvent{
		Player: p, RightTool: true, RightTemperature: true}
	s.answerToolCheck(fine)
	if fine.Stop {
		t.Fatal("correct tool/temperature stopped")
	}

	step("hammered")
	p86Stage(t, s.quest, p, sgStageHammered, "hammered")
	step("ground")
	p86Stage(t, s.quest, p, sgStageGround, "ground")
	step("finished")
	p86Stage(t, s.quest, p, sgStagePolished, "polished")
	if got := p132Variant(s.selectVariant, p, sgKovacID); got != "make-a-sword-handing-in-the-sword" {
		t.Fatalf("hand-in variant = %q", got)
	}
	// Hand-in conditions: quality and Obor count.
	if got, ok := p132Condition(s.answerCondition, p, sgKovacID, "", "qSPkVz"); !ok || !got {
		t.Fatalf("zero-quality condition = %v,%v", got, ok)
	}
	sess.varbitStat[sgQualityVarbit] = 50
	if got, ok := p132Condition(s.answerCondition, p, sgKovacID, "", "z6vfKd"); !ok || !got {
		t.Fatalf("quality condition = %v,%v", got, ok)
	}
	if got, ok := p132Condition(s.answerCondition, p, sgKovacID, "", "udi3Mo"); !ok || !got {
		t.Fatalf("obor-zero condition = %v,%v", got, ok)
	}

	// Completion: discard, tutorial 65, XP, QP, live 30.
	xpBefore := p.Skills().Experience(game.SkillSmithing)
	complete := &game.NpcDialogueActionEvent{
		Player: p, NPCID: sgKovacID, StepID: "Y7bMs-"}
	s.handleAction(complete)
	if !complete.Handled || !complete.End || !s.quest.IsComplete(p) {
		t.Fatal("quest not completed")
	}
	if got := s.tutorial(p); got != sgTutorialHandedIn {
		t.Fatalf("tutorial = %d, want %d", got, sgTutorialHandedIn)
	}
	if len(capture.find("giants-foundry:discard-preform")) == 0 {
		t.Fatal("discard-preform not emitted on completion")
	}
	if got := p.Skills().Experience(game.SkillSmithing) - xpBefore; got != 6000 {
		t.Fatalf("smithing xp = %d, want 6000", got)
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if sess.varbitStat[sgStageVarbit] != 30 {
		t.Fatalf("live stage = %d, want 30", sess.varbitStat[sgStageVarbit])
	}
	if s.workshops[p] != nil {
		t.Fatal("workshop not left on completion")
	}

	// Login replay of tutorial/repair varbits, and the
	// foundry re-entry for a mid-quest login.
	p2, sess2 := newTestPlayer("sgLogin")
	s.quest.SetStage(p2, sgStageStarted)
	s.setBit(p2, sgBitTripRepaired)
	s.setTutorial(p2, sgTutorialCrateLooted)
	p2.SetLocation(game.Location{X: 3366, Y: 11483, Z: 0})
	s.handleLogin(&plugins.PlayerLoginEvent{Player: p2})
	if sess2.varbitStat[sgTutorialVarbit] != sgTutorialCrateLooted ||
		sess2.varbitStat[13904] != sgRepairedValue || sess2.varbitStat[13905] != 0 {
		t.Fatalf("login varbits = %v", sess2.varbitStat)
	}
	if s.workshops[p2] == nil {
		t.Fatal("mid-quest foundry login did not rebuild workshop")
	}
	if s.surfaceKovacs[p2] != nil {
		t.Fatal("surface kovac spawned for started quest")
	}
	// Death leaves the foundry only.
	s.handlePlayerDeath(&plugins.PlayerDeathEvent{Player: p2})
	if s.workshops[p2] != nil {
		t.Fatal("death did not leave workshop")
	}
	// Full pack refuses the crate.
	p3, sess3 := newTestPlayer("sgFullCrate")
	s.quest.SetStage(p3, sgStageCommission)
	k132aFillPack(p3)
	s.handleAction(&game.NpcDialogueActionEvent{
		Player: p3, NPCID: sgKovacID, StepID: "BkbGGN", Kind: "message"})
	if s.hasBit(p3, sgBitCrateLooted) {
		t.Fatal("crate looted into a full pack")
	}
	if !sess3.hasMessage("You don't have enough inventory space.") {
		t.Fatalf("full-crate message missing: %v", sess3.messages)
	}
}

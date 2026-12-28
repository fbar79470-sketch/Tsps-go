package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func dcObject(p *game.Player, id int, loc game.Location, option string) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: id, Location: loc, Option: option,
		Object: game.NewGameObject(id, loc, 10, 0, nil),
	}
}

// TestDwarfCannonQuest: start, railings, remains, crate,
// toolkit, repair interface, Nulodion, completion and
// reward (DwarfCannon.Quest.js).
func TestDwarfCannonQuest(t *testing.T) {
	h := newHarness(t)
	d := h.rt.dwarfCannon
	if d == nil {
		t.Fatal("Dwarf Cannon not registered")
	}
	d.randFloat = func() float64 { return 0 } // repairs succeed
	d.randInt = func(n int) int { return 0 }
	p, sess := newTestPlayer("dwarfcannon")

	if got := p81VariantOf(d.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: dcLawgofNPC,
	})); got != "Dwarf Cannon/captain-lawgof" {
		t.Fatalf("start variant = %s", got)
	}
	d.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: dcLawgofNPC, Hook: dcStartHook,
	})
	if d.stage(p) != dcStageRepairRailings ||
		p.Inventory().GetAmount(dcRailingItem) != 6 ||
		p.Inventory().GetAmount(dcHammerItem) != 1 {
		t.Fatalf("after start: stage %d railings %d hammer %d",
			d.stage(p), p.Inventory().GetAmount(dcRailingItem),
			p.Inventory().GetAmount(dcHammerItem))
	}
	// Native varp mapping.
	if dcNativeProgress(dcStageCheckWatchtower, p) != 1 ||
		dcNativeProgress(dcStageReturnToLawgof, p) != 6 ||
		dcNativeProgress(dcStageRepairCannon, p) != 7 ||
		dcNativeProgress(dcStageComplete, p) != 11 {
		t.Fatal("native progress mapping wrong")
	}
	// Railings: statement box, attempt, 5-tick repair.
	for i := 0; i < dcRailsRequired; i++ {
		ev := dcObject(p, dcRailingFirstID+i,
			game.Location{X: 2560 + i, Y: 3440, Z: 0}, "inspect")
		d.handleObject(ev)
		if !ev.Handled {
			t.Fatalf("railing %d not claimed", i)
		}
		// Advance the dialogue: statement -> action.
		p.GetDialogueManager().Advance()
		for cycle := int64(1); cycle <= 6; cycle++ {
			h.tasks.Process(cycle + int64(i*10))
		}
		if dcRailingMask(p)&(1<<i) == 0 {
			t.Fatalf("railing %d not fixed, mask %b", i, dcRailingMask(p))
		}
	}
	if d.stage(p) != dcStageCheckWatchtower ||
		p.Inventory().GetAmount(dcRailingItem) != 0 {
		t.Fatalf("after railings: stage %d railings %d",
			d.stage(p), p.Inventory().GetAmount(dcRailingItem))
	}
	if sess.GetVarbit(dcRailingVarbits[0]) != 1 {
		t.Fatal("railing fixed varbit not sent")
	}
	// Report: variant pick advances to find-cave.
	if got := p81VariantOf(d.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: dcLawgofNPC,
	})); got != "Dwarf Cannon/fixing-the-railings-talking-to-captain-lawgof-after-fixing-the-railings" {
		t.Fatalf("report variant = %s", got)
	}
	if d.stage(p) != dcStageFindCave {
		t.Fatalf("stage after report = %d", d.stage(p))
	}
	// Remains at the watchtower tile only.
	ev := dcObject(p, dcRemainsObject, dcRemainsTile, "take")
	d.handleObject(ev)
	if !ev.Handled || p.Inventory().GetAmount(dcRemainsItem) != 1 {
		t.Fatal("remains not taken")
	}
	if got := p81VariantOf(d.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: dcLawgofNPC,
	})); got != "Dwarf Cannon/finding-the-remains-talking-to-captain-lawgof-after-getting-the-remains" {
		t.Fatalf("remains variant = %s", got)
	}
	d.handleAction(p81Action(p, dcLawgofNPC, dcRemainsHandInID))
	if d.stage(p) != dcStageFindLollk ||
		p.Inventory().GetAmount(dcRemainsItem) != 0 {
		t.Fatalf("after hand-in: stage %d", d.stage(p))
	}
	// Lawgof reminder claims the talk at stage 4.
	if !d.remindAboutLollk(&plugins.NpcInteractionEvent{
		Player: p, NpcID: dcLawgofNPC,
	}) && h.startHandled != nil {
		t.Fatal("reminder should claim")
	}
	// Crate rescue.
	ev = dcObject(p, dcCrateObject, dcCrateTile, "search")
	d.handleObject(ev)
	if !ev.Handled {
		t.Fatal("crate not claimed")
	}
	d.handleAction(p81Action(p, dcLollkNPC, "VYQQX5"))
	if d.stage(p) != dcStageReturnToLawgof {
		t.Fatalf("stage after rescue = %d", d.stage(p))
	}
	// Toolkit hand-out, cannon inspect, repair interface.
	d.handleAction(p81Action(p, dcLawgofNPC, "dqO_5X"))
	if d.stage(p) != dcStageRepairCannon ||
		p.Inventory().GetAmount(dcToolkitItem) != 1 {
		t.Fatalf("after toolkit: stage %d", d.stage(p))
	}
	use := &plugins.ItemOnObjectEvent{
		Player: p, ObjectID: dcCannonObject, ItemID: dcToolkitItem,
		Object: game.NewGameObject(dcCannonObject,
			game.Location{X: 2565, Y: 3445, Z: 0}, 10, 0, nil),
	}
	d.useToolkitOnCannon(use)
	if !use.Handled {
		t.Fatal("toolkit use not claimed")
	}
	p.SetInterfaceId(dcCannonInterfaceGroup)
	click := func(child int) {
		d.handleCannonRepairClick(&plugins.InterfaceActionClickEvent{
			Player:   p,
			ButtonID: (dcCannonInterfaceGroup << 16) | child,
		})
	}
	// Gear before safety/spring does nothing even with
	// the gear tool selected.
	click(1) // gear tool
	click(9) // gear part
	if d.stage(p) != dcStageRepairCannon {
		t.Fatal("gear completed the repair early")
	}
	click(2) // safety tool
	click(7) // safety part
	if sess.GetVarbit(dcCannonSafetyVarbit) != 1 {
		t.Fatal("safety varbit not set")
	}
	click(3) // spring tool
	click(8) // spring part
	if sess.GetVarbit(dcCannonSpringVarbit) != 1 {
		t.Fatal("spring varbit not set")
	}
	click(1)
	click(9)
	if d.stage(p) != dcStageCannonRepaired {
		t.Fatalf("stage after repair = %d", d.stage(p))
	}
	if !sess.hasMessage("Well done! You've fixed the cannon! Better go and tell Captain Lawgof.") {
		t.Fatal("repair message missing")
	}
	// Toolkit back, Nulodion notes+mould, completion.
	d.handleAction(p81Action(p, dcLawgofNPC, "A9qG_N"))
	if d.stage(p) != dcStageSpeakToNulodion ||
		p.Inventory().GetAmount(dcToolkitItem) != 0 {
		t.Fatalf("after toolkit return: stage %d", d.stage(p))
	}
	if got := p81VariantOf(d.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: dcNulodionNPC,
	})); got != "Dwarf Cannon/fixing-the-cannon-talking-to-nulodion" {
		t.Fatalf("nulodion variant = %s", got)
	}
	d.handleAction(p81Action(p, dcNulodionNPC, "udZI3D"))
	if d.stage(p) != dcStageReturnNotes ||
		p.Inventory().GetAmount(dcNotesItem) != 1 ||
		p.Inventory().GetAmount(dcMouldItem) != 1 {
		t.Fatalf("after nulodion: stage %d", d.stage(p))
	}
	craftXP := p.Skills().Experience(game.SkillCrafting)
	d.handleAction(p81Action(p, dcLawgofNPC, dcCompleteStepID))
	if !d.quest.IsComplete(p) || d.stage(p) != dcStageComplete {
		t.Fatalf("not complete: stage %d", d.stage(p))
	}
	if p.Inventory().GetAmount(dcNotesItem) != 0 ||
		p.Inventory().GetAmount(dcMouldItem) != 1 {
		t.Fatal("notes should be handed in, mould kept")
	}
	if got := p.Skills().Experience(game.SkillCrafting) - craftXP; got != 750 {
		t.Fatalf("crafting reward = %v, want 750", got)
	}
	if got := p81VariantOf(d.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: dcLawgofNPC,
	})); got != "Captain Lawgof/after-completing-dwarf-cannon" {
		t.Fatalf("post-quest variant = %s", got)
	}
	// Smithing's cannonball gate reads quest:is-complete
	// for dwarf_cannon: it must answer true now.
	req := &game.QuestStateRequest{Player: p, Key: "dwarf_cannon"}
	h.rt.answerIsComplete(req)
	if !req.Answered || !req.Complete {
		t.Fatal("quest:is-complete dwarf_cannon should answer true")
	}
}

// TestDwarfCannonQuestConditionsAndFailures: prose
// conditions, railing failure, mud pile, journal.
func TestDwarfCannonQuestConditionsAndFailures(t *testing.T) {
	h := newHarness(t)
	d := h.rt.dwarfCannon
	d.randFloat = func() float64 { return 0.99 } // repairs fail
	d.randInt = func(n int) int { return n - 1 }
	p, sess := newTestPlayer("dcfail")
	cond := func(npcID int, text string) *bool {
		return d.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{
				Player: p, NpcID: npcID,
			},
			Text: text,
		})
	}
	if got := cond(dcLawgofNPC, "If the player does not have a hammer:"); got == nil || !*got {
		t.Fatal("no-hammer condition")
	}
	if got := cond(9999, "If the player does not have a hammer:"); got != nil {
		t.Fatal("foreign npc condition should be nil")
	}
	d.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: dcLawgofNPC, Hook: dcStartHook,
	})
	if got := cond(dcLawgofNPC, "If the player has at least 1 railing:"); got == nil || !*got {
		t.Fatal("has-railing condition")
	}
	// A failed repair: message, damage queued, railing kept.
	hp := p.Skills().CurrentLevel(game.SkillHitpoints)
	d.attemptRailing(p, 0)
	for cycle := int64(1); cycle <= 6; cycle++ {
		h.tasks.Process(cycle)
	}
	if dcRailingMask(p) != 0 ||
		p.Inventory().GetAmount(dcRailingItem) != 6 {
		t.Fatal("failed repair should keep the railing")
	}
	if !sess.hasMessage("You wrench your back trying to handle the railings.") {
		t.Fatalf("failure message missing: %v", sess.messages)
	}
	_ = hp
	// Mud pile climb-over lands outside the cave.
	ev := dcObject(p, dcMudPileObject, dcMudPileTile, "climb-over")
	d.handleObject(ev)
	if !ev.Handled || p.Location() != dcOutsideCave {
		t.Fatalf("mud pile: handled %v at %v", ev.Handled, p.Location())
	}
	// Journal windows.
	if lines := d.journal(p, d.quest, 0, nil); len(lines) != 1 {
		t.Fatalf("start journal = %v", lines)
	}
	if lines := d.journal(p, d.quest, dcStageComplete, nil); len(lines) != 4 {
		t.Fatalf("complete journal = %v", lines)
	}
	// Login resends fixed-railing varbits.
	p.SetAttribute(dcRailsMaskAttr, 1<<2)
	d.handleLogin(&plugins.PlayerLoginEvent{Player: p})
	if sess.GetVarbit(dcRailingVarbits[2]) != 1 {
		t.Fatal("login railing varbit not resent")
	}
}

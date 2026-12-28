package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func digVariant(q *digSite, p *game.Player, npcID int) string {
	return p81VariantOf(q.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: npcID,
	}))
}

// TestDigSiteQuest: skill gate, letter loop, exams,
// Terry compound/talisman, completion and reward.
func TestDigSiteQuest(t *testing.T) {
	h := newHarness(t)
	q := h.rt.digSite
	if q == nil {
		t.Fatal("The Dig Site not registered")
	}
	p, sess := newTestPlayer("digsite")

	if got := digVariant(q, p, 3635); got != "/starting-the-quest" {
		t.Fatalf("examiner start variant = %s", got)
	}
	// Skill gate refuses with all three messages.
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 3635, Hook: digStartHook,
	})
	if q.stage(p) != 0 {
		t.Fatal("started without skills")
	}
	for _, want := range []string{
		"You need a Thieving level of at least 25 to start this quest.",
		"You need a Herblore level of at least 10 to start this quest.",
		"You need a Agility level of at least 10 to start this quest.",
	} {
		if !sess.hasMessage(want) {
			t.Fatalf("missing gate message %q", want)
		}
	}
	lcSetLevel(p, game.SkillThieving, 25)
	lcSetLevel(p, game.SkillHerblore, 10)
	lcSetLevel(p, game.SkillAgility, 10)
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 3635, Hook: digStartHook,
	})
	if q.stage(p) != digStageStarted ||
		p.Inventory().GetAmount(digUnstampedItem) != 1 {
		t.Fatalf("start: stage %d letters %d",
			q.stage(p), p.Inventory().GetAmount(digUnstampedItem))
	}
	// Student will not sign before the letter is delivered.
	_ = digVariant(q, p, digStudentGreenNPC)
	if q.stage(p) != digStageStarted ||
		p.Inventory().GetAmount(digCert1Item) != 0 {
		t.Fatal("certificate signed before letter delivery")
	}
	// Curator stamps, examiner takes it.
	if got := digVariant(q, p, digCuratorNPC); got !=
		"/starting-the-quest-getting-the-curator-s-approval" {
		t.Fatalf("curator variant = %s", got)
	}
	if p.Inventory().GetAmount(digStampedItem) != 1 ||
		p.Inventory().GetAmount(digUnstampedItem) != 0 {
		t.Fatal("letter not stamped")
	}
	if got := digVariant(q, p, 3635); got !=
		"/the-first-exam-taking-the-exam" {
		t.Fatalf("examiner delivery variant = %s", got)
	}
	if !q.delivered(p) || p.Inventory().GetAmount(digStampedItem) != 0 {
		t.Fatal("letter not delivered")
	}
	// Three exams via the students.
	students := []int{digStudentGreenNPC, digStudentPurpleNPC, digStudentOrangeNPC}
	certs := []int{digCert1Item, digCert2Item, digCert3Item}
	for i, student := range students {
		_ = digVariant(q, p, student)
		if q.stage(p) != digStageStarted+i+1 ||
			p.Inventory().GetAmount(certs[i]) != 1 {
			t.Fatalf("exam %d: stage %d cert %d", i+1, q.stage(p),
				p.Inventory().GetAmount(certs[i]))
		}
	}
	if q.stage(p) != digStageExams {
		t.Fatalf("stage after exams = %d", q.stage(p))
	}
	// Terry: certificates -> compound -> talisman.
	if got := digVariant(q, p, digTerryNPC); got !=
		"/making-a-discovery-talking-to-terry-again" {
		t.Fatalf("Terry compound variant = %s", got)
	}
	if q.stage(p) != digStageCompound ||
		p.Inventory().GetAmount(digCompoundItem) != 1 ||
		p.Inventory().GetAmount(digCert1Item) != 0 {
		t.Fatal("compound exchange failed")
	}
	_ = digVariant(q, p, digTerryNPC)
	if q.stage(p) != digStageTalisman ||
		p.Inventory().GetAmount(digTalismanItem) != 1 ||
		p.Inventory().GetAmount(digCompoundItem) != 0 {
		t.Fatal("talisman exchange failed")
	}
	if got := digVariant(q, p, digTerryNPC); got !=
		"/making-a-discovery-turning-in-the-stone-table" {
		t.Fatalf("Terry turn-in variant = %s", got)
	}
	miningXP := p.Skills().Experience(game.SkillMining)
	herbloreXP := p.Skills().Experience(game.SkillHerblore)
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: digTerryNPC, StepID: digCompleteAction,
	})
	if !q.quest.IsComplete(p) {
		t.Fatalf("not complete, stage %d", q.stage(p))
	}
	if got := p.Skills().Experience(game.SkillMining); got != miningXP+digMiningXP {
		t.Fatalf("mining XP = %d", got)
	}
	if got := p.Skills().Experience(game.SkillHerblore); got != herbloreXP+digHerbloreXP {
		t.Fatalf("herblore XP = %d", got)
	}
	// Reward talisman on top of the quest one.
	if p.Inventory().GetAmount(digTalismanItem) != 2 {
		t.Fatalf("talismans = %d", p.Inventory().GetAmount(digTalismanItem))
	}
}

// TestDigSiteLegs: teddy bush, panning tea/tray/mud,
// letter item-on-NPC, conditions.
func TestDigSiteLegs(t *testing.T) {
	h := newHarness(t)
	q := h.rt.digSite
	p, sess := newTestPlayer("diglegs")
	q.quest.SetStage(p, digStageStarted)
	p.SetAttribute(digDeliveredAttr, true)

	// Teddy bush once.
	ev := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: digBushObject, Option: "search",
		HasOption: true,
		Location:  game.Location{X: 3360, Y: 3410, Z: 0},
		Object:    game.NewGameObject(digBushObject, game.Location{X: 3360, Y: 3410, Z: 0}, 10, 0, nil),
	}
	q.handleObject(ev)
	if !ev.Handled || p.Inventory().GetAmount(digTeddyItem) != 1 {
		t.Fatal("teddy not found")
	}
	ev.Handled = false
	q.handleObject(ev)
	if !sess.hasMessage("You find nothing of interest.") {
		t.Fatal("second bush search should find nothing")
	}
	// Panning without permission plays the guide.
	panEv := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 9999, Option: "pan", HasOption: true,
		Location: game.Location{X: 3360, Y: 3400, Z: 0},
	}
	q.handleObject(panEv)
	if !panEv.Handled || q.canPan(p) {
		t.Fatal("pan without tea should not grant permission")
	}
	// Tea on the guide grants permission.
	p.Inventory().Adds(digTeaItem, 1)
	slot := p.Inventory().GetSlotForItemID(digTeaItem)
	q.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: digPanningGuideNPC,
		ItemID: digTeaItem, Slot: slot,
	})
	if !q.canPan(p) || p.Inventory().GetAmount(digTeaItem) != 0 {
		t.Fatal("tea did not grant panning")
	}
	// Pan with a tray: 4 ticks to mud + XP.
	p.Inventory().Adds(digEmptyTrayItem, 1)
	miningXP := p.Skills().Experience(game.SkillMining)
	panEv.Handled = false
	q.handleObject(panEv)
	h.processTicks(5)
	if p.Inventory().GetAmount(digMudTrayItem) != 1 {
		t.Fatal("mud tray not lifted")
	}
	if got := p.Skills().Experience(game.SkillMining); got != miningXP+2 {
		t.Fatalf("panning mining XP = %d", got)
	}
	// Search mud: pinned roll finds the special cup.
	q.randRoll = func() int { return 19 }
	mudSlot := p.Inventory().GetSlotForItemID(digMudTrayItem)
	if !q.searchTray(&plugins.PluginItemActionEvent{
		Player: p, ItemID: digMudTrayItem, Slot: mudSlot,
	}) {
		t.Fatal("tray search refused")
	}
	if p.Inventory().GetAmount(digSpecialCupItem) != 1 ||
		p.Inventory().GetAmount(digEmptyTrayItem) != 1 {
		t.Fatal("special cup / empty tray wrong")
	}
	// Plain mud roll.
	p.Inventory().SetItem(p.Inventory().GetSlotForItemID(digEmptyTrayItem),
		game.NewItem(digMudTrayItem, 1))
	q.randRoll = func() int { return 39 }
	mudSlot = p.Inventory().GetSlotForItemID(digMudTrayItem)
	q.searchTray(&plugins.PluginItemActionEvent{
		Player: p, ItemID: digMudTrayItem, Slot: mudSlot,
	})
	if p.Inventory().GetAmount(digEmptyTrayItem) != 1 {
		t.Fatal("plain mud did not empty tray")
	}
	// Letter on examiner (unstamped) plays its variant.
	started := ""
	h.startHandled = func(req *game.StartNamedRequest) {
		started = req.VariantPage + "/" + req.Variant
		req.Handled = true
	}
	p.Inventory().Adds(digUnstampedItem, 1)
	q.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, NpcID: 3635, ItemID: digUnstampedItem,
		Slot: p.Inventory().GetSlotForItemID(digUnstampedItem),
	})
	if started != digPage+"/starting-the-quest-using-an-unstamped-letter-on-the-examiner" {
		t.Fatalf("letter-on-examiner started %q", started)
	}
	// Conditions: trowel + shield.
	answer := q.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: 3635},
		Text:               "If the player does not have a trowel:",
	})
	if answer == nil || !*answer {
		t.Fatal("trowel condition should be true")
	}
	answer = q.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: digCuratorNPC},
		Text:               "If Shield of Arrav hasn't been completed:",
	})
	if answer == nil || !*answer {
		t.Fatal("shield condition should be true")
	}
}

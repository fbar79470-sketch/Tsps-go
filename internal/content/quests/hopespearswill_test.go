package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestPhase163HopespearsWillFullRun(t *testing.T) {
	h := newP163Harness(t)
	p, _ := newTestPlayer("hopetest")
	hope := h.hope

	if got := p163Variant(hope.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: hopespearNPC,
	})); got != "hopespear-s-will-talking-to-hopespear" {
		t.Fatalf("start variant = %q", got)
	}
	// Ghostspeak condition: no amulet worn.
	cond := &plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: hopespearNPC},
		StepID:             hopespearGhostCond,
	}
	if answer := hope.answerCondition(cond); answer == nil || *answer {
		t.Fatal("ghostspeak condition should be false bare")
	}
	p.Equipment().SetItem(game.AmuletSlot, game.NewItem(552, 1))
	if answer := hope.answerCondition(cond); answer == nil || !*answer {
		t.Fatal("ghostspeak condition should be true with amulet")
	}

	hope.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: hopespearNPC, Text: hopespearStartLine,
	})
	if hope.stage(p) != hopespearStageStart {
		t.Fatalf("stage after start line = %d", hope.stage(p))
	}

	// Grave needs Land of the Goblins.
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: hopespearGraveObjs[0]}
	hope.handleObjectInteraction(ev)
	if ev.Handled {
		t.Fatal("grave handled before Land of the Goblins")
	}
	h.completeStub(p, "land_of_the_goblins")
	hope.handleObjectInteraction(ev)
	if !ev.Handled {
		t.Fatal("grave not handled after Land of the Goblins")
	}

	// Drop withholding: plain bones always, priest bone only
	// when unarmed and owed.
	ctx := &npcdrops.KillContextEvent{
		Player: p, NpcID: hopespearPriestNPCs[0],
		Context: &npcdrops.KillContext{},
	}
	hope.withholdBone(ctx)
	if !ctx.Context.HandledItemIDs[hopespearBonesItem] {
		t.Fatal("plain bones not withheld")
	}
	if ctx.Context.HandledItemIDs[hopespearBoneItems[0]] {
		t.Fatal("priest bone withheld while unarmed/owed")
	}
	p.Equipment().SetItem(game.WeaponSlot, game.NewItem(1277, 1))
	ctx2 := &npcdrops.KillContextEvent{
		Player: p, NpcID: hopespearPriestNPCs[0],
		Context: &npcdrops.KillContext{},
	}
	hope.withholdBone(ctx2)
	if !ctx2.Context.HandledItemIDs[hopespearBoneItems[0]] {
		t.Fatal("priest bone not withheld while armed")
	}
	p.Equipment().SetItem(game.WeaponSlot, game.NewItem(-1, 0))

	// Bury all five in Yu'biusk.
	p.SetLocation(game.Location{X: 3550, Y: 4380, Z: 0})
	prayerBefore := p.Skills().Experience(game.SkillPrayer)
	for i, bone := range hopespearBoneItems {
		p.Inventory().Adds(bone, 1)
		hope.handleItemAction(&plugins.PluginItemActionEvent{
			Player: p, ItemID: bone, Option: "Bury",
		})
		h.tick(2)
		if (hope.buried(p)>>i)&1 == 0 {
			t.Fatalf("bone %d not buried (mask %b)", i, hope.buried(p))
		}
	}
	if hope.stage(p) != hopespearStageDone {
		t.Fatalf("stage after fifth burial = %d", hope.stage(p))
	}
	if got := p.Skills().Experience(game.SkillPrayer) - prayerBefore; got != 38750 {
		t.Fatalf("Prayer XP gained = %d, want 38750", got)
	}
	if lines := hope.buildJournal(p, hope.quest, hope.stage(p), nil); len(lines) == 0 ||
		!strings.Contains(lines[len(lines)-1], "MINIQUEST COMPLETE") {
		t.Fatalf("complete journal = %v", lines)
	}
	if got := p163Variant(hope.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: hopespearNPC,
	})); got != "hopespear-s-will-returning-to-hopespear" {
		t.Fatalf("returning variant = %q", got)
	}
}

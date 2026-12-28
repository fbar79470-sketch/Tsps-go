package quests

import (
	"testing"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func lcSetLevel(p *game.Player, skill, level int) {
	p.Skills().SetExperiences(skill, game.ExperienceForLevel(level), false)
	p.Skills().SetMaxLevels(skill, level, false)
	p.Skills().SetCurrentLevels(skill, level)
}

func lcObject(p *game.Player, id int, loc game.Location) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: id, Location: loc,
		Object: game.NewGameObject(id, loc, 10, 0, nil),
	}
}

// TestLostCityQuest: start, Shamus, spirit, branch,
// staff, shed door completion and reward.
func TestLostCityQuest(t *testing.T) {
	h := newHarness(t)
	l := h.rt.lostCity
	if l == nil {
		t.Fatal("Lost City not registered")
	}
	game.SetTeleportTaskSubmit(h.tasks.Schedule)
	t.Cleanup(func() { game.SetTeleportTaskSubmit(nil) })

	p, sess := newTestPlayer("lostcity")
	// Variant windows + low-skill condition.
	if got := p81VariantOf(l.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: lcWarriorNPC,
	})); got != "/starting-out-adventurer-camp-warrior" {
		t.Fatalf("warrior start variant = %s", got)
	}
	answer := l.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: lcWarriorNPC},
		Text:               "If the player is lower than 45 combat and lacks the levels:",
	})
	if answer == nil || !*answer {
		t.Fatal("low-skill warning condition should answer true")
	}
	l.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: lcWarriorNPC, Hook: lcStartHook,
	})
	if l.stage(p) != lcStageStarted {
		t.Fatalf("stage after start = %d", l.stage(p))
	}
	// Leprechaun tree needs an axe, then spawns Shamus.
	ev := lcObject(p, lcLeprechaunTree, game.Location{X: 3140, Y: 3210, Z: 0})
	l.handleObject(ev)
	if !ev.Handled || !sess.hasMessage("You need an axe to chop this tree.") {
		t.Fatal("axe refusal missing")
	}
	p.Inventory().Adds(1351, 1) // bronze axe
	ev = lcObject(p, lcLeprechaunTree, game.Location{X: 3140, Y: 3210, Z: 0})
	l.handleObject(ev)
	if !ev.Handled || l.shamus[p] == nil {
		t.Fatal("Shamus not spawned")
	}
	l.handleDialogueAction(p81Action(p, lcShamusNPC, "qdoJ9W"))
	if l.stage(p) != lcStageSpokenShamus || l.shamus[p] != nil {
		t.Fatalf("after Shamus: stage %d shamus %v", l.stage(p), l.shamus[p])
	}
	// Dramen tree: spirit first (36 Woodcutting gate),
	// then branch via woodcutting success.
	ev = lcObject(p, lcDramenTree, game.Location{X: 2860, Y: 9736, Z: 0})
	l.handleObject(ev)
	if !sess.hasMessage("You need level 36 Woodcutting to chop this tree.") {
		t.Fatal("woodcutting gate missing")
	}
	lcSetLevel(p, game.SkillWoodcutting, 36)
	ev = lcObject(p, lcDramenTree, game.Location{X: 2860, Y: 9736, Z: 0})
	l.handleObject(ev)
	spirit := l.spirit[p]
	if spirit == nil {
		t.Fatal("tree spirit not spawned")
	}
	l.handleSpiritDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: spirit, NpcID: lcSpiritNPC,
	})
	if l.stage(p) != lcStageSpiritDefeated {
		t.Fatalf("stage after spirit = %d", l.stage(p))
	}
	ev = lcObject(p, lcDramenTree, game.Location{X: 2860, Y: 9736, Z: 0})
	l.handleObject(ev)
	if !ev.Handled {
		t.Fatal("branch chop not claimed")
	}
	p.Inventory().Adds(lcBranchItem, 1)
	l.woodcuttingSuccess(&woodcutting.WoodcuttingSuccessEvent{
		Player: p, LogID: lcBranchItem,
	})
	if l.stage(p) != lcStageTreeChopped {
		t.Fatalf("stage after branch = %d", l.stage(p))
	}
	// Staff craft: 31 Crafting gate, then carve.
	p.Inventory().Adds(lcKnifeItem, 1)
	craft := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: lcKnifeItem, UsedWithItemID: lcBranchItem,
	}
	l.handleStaffCraft(craft)
	if !sess.hasMessage("You need level 31 Crafting to carve a Dramen staff.") {
		t.Fatal("crafting gate missing")
	}
	lcSetLevel(p, game.SkillCrafting, 31)
	wcXP := p.Skills().Experience(game.SkillWoodcutting)
	craftXP := p.Skills().Experience(game.SkillCrafting)
	craft = &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: lcBranchItem, UsedWithItemID: lcKnifeItem,
	}
	l.handleStaffCraft(craft)
	if l.stage(p) != lcStageStaffMade || p.Inventory().GetAmount(lcStaffItem) != 1 ||
		p.Inventory().GetAmount(lcBranchItem) != 0 {
		t.Fatalf("after craft: stage %d staff %d branch %d",
			l.stage(p), p.Inventory().GetAmount(lcStaffItem),
			p.Inventory().GetAmount(lcBranchItem))
	}
	// Shed door: unwielded falls through, wielded enters.
	p.SetLocation(game.Location{X: 3202, Y: 3168, Z: 0})
	ev = lcObject(p, lcZanarisDoor, game.Location{X: 3202, Y: 3169, Z: 0})
	l.handleObject(ev)
	if ev.Handled {
		t.Fatal("unwielded door should fall through")
	}
	p.Equipment().SetItem(game.WeaponSlot, game.NewItem(lcStaffItem, 1))
	ev = lcObject(p, lcZanarisDoor, game.Location{X: 3202, Y: 3169, Z: 0})
	l.handleObject(ev)
	if !ev.Handled || p.Location() != lcShedEntryTile {
		t.Fatalf("shed entry: handled %v at %v", ev.Handled, p.Location())
	}
	for cycle := int64(1); cycle <= 8; cycle++ {
		h.tasks.Process(cycle)
	}
	if p.Location() != lcZanarisTile {
		t.Fatalf("after teleport at %v, want Zanaris", p.Location())
	}
	if !l.quest.IsComplete(p) || l.stage(p) != lcStageComplete {
		t.Fatalf("quest not complete: stage %d", l.stage(p))
	}
	if got := p.Skills().Experience(game.SkillWoodcutting); got != wcXP+1500 {
		t.Fatalf("woodcutting XP = %d, want %d", got, wcXP+1500)
	}
	if got := p.Skills().Experience(game.SkillCrafting); got != craftXP+1500 {
		t.Fatalf("crafting XP = %d, want %d", got, craftXP+1500)
	}
	// Post-quest warrior variant.
	if got := p81VariantOf(l.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: lcWarriorNPC,
	})); got != "Warrior (Lost City)/standard-dialogue-after-lost-city" {
		t.Fatalf("post-quest variant = %s", got)
	}
}

// TestLostCityAccessLegs: cave monk descent, ladder
// claim, dramen tree before Shamus, equip gate rows.
func TestLostCityAccessLegs(t *testing.T) {
	h := newHarness(t)
	l := h.rt.lostCity
	p, sess := newTestPlayer("lostaccess")

	ev := lcObject(p, lcDramenTree, game.Location{X: 2860, Y: 9736, Z: 0})
	l.handleObject(ev)
	if !sess.hasMessage("The tree has an ominous aura. You cannot bring yourself to chop it.") {
		t.Fatal("pre-Shamus dramen refusal missing")
	}
	// Cave monk descent action.
	l.handleDialogueAction(p81Action(p, lcCaveMonkNPC, lcCaveDescentStep))
	if p.Location() != lcDungeonTile {
		t.Fatalf("cave descent at %v", p.Location())
	}
	// Ladder claim starts the cave monk transcript.
	started := ""
	h.startHandled = func(req *game.StartNamedRequest) {
		started = req.VariantPage + "/" + req.Variant
		req.Handled = true
	}
	claim := &ladders.ClimbClaimEvent{
		Player: p, ObjectID: lcEntranaLadder,
		Object: game.NewGameObject(lcEntranaLadder, lcLadderTile, 10, 0, nil),
	}
	l.claimEntranaLadder(claim)
	if !claim.Handled || started != "Cave monk/when-trying-to-go-down-the-ladder" {
		t.Fatalf("ladder claim: handled %v started %q", claim.Handled, started)
	}
	// Dragon dagger/longsword equip gate.
	for _, id := range []int{1305, 1215, 1231, 5680, 5698} {
		req := &CanEquipRequest{Player: p, ItemID: id, Allow: true}
		h.rt.checkEquipment(req)
		if req.Allow {
			t.Fatalf("item %d equip allowed before Lost City", id)
		}
	}
	l.quest.SetStage(p, lcStageComplete)
	req := &CanEquipRequest{Player: p, ItemID: 1215, Allow: true}
	h.rt.checkEquipment(req)
	if !req.Allow {
		t.Fatal("dragon dagger still gated after completion")
	}
}

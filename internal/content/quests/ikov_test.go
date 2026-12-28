package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func ikovVariant(q *templeOfIkov, p *game.Player, npcID int) string {
	return p81VariantOf(q.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: npcID,
	}))
}

func ikovObject(p *game.Player, id int, loc game.Location) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: id, Location: loc,
		Object: game.NewGameObject(id, loc, 10, 0, nil),
	}
}

// TestTempleOfIkovQuest: skill gate, start + pendant,
// Winelda roots, Fire Warrior, staff, Lucien ending and
// reward.
func TestTempleOfIkovQuest(t *testing.T) {
	h := newHarness(t)
	q := h.rt.templeOfIkov
	if q == nil {
		t.Fatal("Temple of Ikov not registered")
	}
	p, sess := newTestPlayer("ikov")

	if got := ikovVariant(q, p, ikovInnLucienNPC); got !=
		"/starting-out-talking-to-lucien" {
		t.Fatalf("inn Lucien start variant = %s", got)
	}
	if got := ikovVariant(q, p, ikovWineldaNPC); got !=
		"/inside-the-dungeon-talking-to-winelda" {
		t.Fatalf("Winelda pre-start variant = %s", got)
	}
	// Login spawns the inn Lucien only.
	q.ensureLucien(p)
	if len(h.spawned) != 1 || h.spawned[0].ID != ikovInnLucienNPC ||
		!h.spawned[0].IsOwnerOnly() {
		t.Fatalf("login spawns = %v", h.spawned)
	}
	// Skill gate refuses with both messages.
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: ikovInnLucienNPC, Hook: ikovStartHook,
	})
	if q.stage(p) != 0 {
		t.Fatal("started without skills")
	}
	for _, want := range []string{
		"You need a Thieving level of at least 42 to start this quest.",
		"You need a Ranged level of at least 40 to start this quest.",
	} {
		if !sess.hasMessage(want) {
			t.Fatalf("missing gate message %q", want)
		}
	}
	lcSetLevel(p, game.SkillThieving, 42)
	lcSetLevel(p, game.SkillRanged, 40)
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: ikovInnLucienNPC, Hook: ikovStartHook,
	})
	if q.stage(p) != ikovStageStarted ||
		p.Inventory().GetAmount(ikovLucienPendantItem) != 1 {
		t.Fatalf("start: stage %d pendants %d",
			q.stage(p), p.Inventory().GetAmount(ikovLucienPendantItem))
	}
	// Starting spawns the house Lucien too.
	if len(h.spawned) != 2 || h.spawned[1].ID != ikovHouseLucienNPC {
		t.Fatalf("start spawns = %v", h.spawned)
	}
	if got := ikovVariant(q, p, ikovWineldaNPC); got !=
		"/inside-the-dungeon-talking-to-winelda-again" {
		t.Fatalf("Winelda started variant = %s", got)
	}
	// 19 roots do not cross; 20 do.
	p.Inventory().Adds(ikovLimpwurtItem, 19)
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: ikovWineldaNPC, StepID: ikovWineldaRootStep,
	})
	if q.stage(p) != ikovStageStarted {
		t.Fatal("crossed with 19 roots")
	}
	p.Inventory().Adds(ikovLimpwurtItem, 1)
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: ikovWineldaNPC, StepID: ikovWineldaRootStep,
	})
	if q.stage(p) != ikovStageCrossed ||
		p.Inventory().GetAmount(ikovLimpwurtItem) != 0 ||
		p.Location() != ikovLandingTile {
		t.Fatalf("cross: stage %d roots %d at %v",
			q.stage(p), p.Inventory().GetAmount(ikovLimpwurtItem),
			p.Location())
	}
	if got := ikovVariant(q, p, ikovWineldaNPC); got !=
		"/inside-the-dungeon-talking-to-winelda-after-giving-the-limpwurts" {
		t.Fatalf("Winelda crossed variant = %s", got)
	}
	// Repeat teleport is free.
	p83MoveTo(p, game.Location{X: 2600, Y: 9900, Z: 0})
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: ikovWineldaNPC, StepID: ikovWineldaRepeatStep,
	})
	if p.Location() != ikovLandingTile {
		t.Fatal("repeat teleport did not land west of the lava")
	}
	// Fire Warrior death advances; a second death is inert.
	q.handleFireWarriorDeath(&plugins.NpcDeathEvent{
		Killer: p, NpcID: ikovFireWarriorNPC,
	})
	if q.stage(p) != ikovStageWarrior {
		t.Fatalf("warrior stage = %d", q.stage(p))
	}
	// Guardian loyalty + staff.
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 3445, StepID: "Z00rUz",
	})
	if q.sideOf(p) != ikovSideLucien {
		t.Fatal("loyalty step did not set Lucien's side")
	}
	if got := ikovVariant(q, p, 3445); got !=
		"/inside-the-dungeon-taking-the-staff-of-armadyl-while-helping-lucien" {
		t.Fatalf("guardian Lucien-side variant = %s", got)
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 3445, StepID: ikovTakeStaffStep,
	})
	if q.stage(p) != ikovStageStaff ||
		p.Inventory().GetAmount(ikovStaffItem) != 1 {
		t.Fatal("staff not taken")
	}
	if got := ikovVariant(q, p, ikovHouseLucienNPC); got !=
		"/finishing-up-talking-to-lucien-near-varrock" {
		t.Fatalf("house Lucien staff variant = %s", got)
	}
	rangedXP := p.Skills().Experience(game.SkillRanged)
	fletchingXP := p.Skills().Experience(game.SkillFletching)
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: ikovHouseLucienNPC, StepID: "f8loKo",
	})
	if !q.quest.IsComplete(p) {
		t.Fatalf("not complete, stage %d", q.stage(p))
	}
	if p.Inventory().GetAmount(ikovStaffItem) != 0 ||
		p.Inventory().GetAmount(ikovBootsItem) != 1 {
		t.Fatal("staff hand-in / boots reward wrong")
	}
	if got := p.Skills().Experience(game.SkillRanged); got != rangedXP+ikovRangedXP {
		t.Fatalf("ranged XP = %d", got)
	}
	if got := p.Skills().Experience(game.SkillFletching); got != fletchingXP+ikovFletchingXP {
		t.Fatalf("fletching XP = %d", got)
	}
	if points := attrInt(p.GetAttribute(questPointsAttribute)); points != 1 {
		t.Fatalf("quest points = %d", points)
	}
	// Completion reaps both Luciens.
	if len(h.removed) != 2 {
		t.Fatalf("removed spawns = %v", h.removed)
	}
	journal := q.journal(p, q.quest, q.stage(p), nil)
	if len(journal) != 4 || journal[3] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal = %v", journal)
	}
}

// TestTempleOfIkovLegs: guardians ending, can-attack
// gates, door/chest/push-wall, conditions, logout reap.
func TestTempleOfIkovLegs(t *testing.T) {
	h := newHarness(t)
	q := h.rt.templeOfIkov
	p, sess := newTestPlayer("ikovlegs")
	q.quest.SetStage(p, ikovStageCrossed)

	// Ice chest: 5 arrows once, then nothing.
	ev := ikovObject(p, ikovIceChestObj, ikovIceChestTile)
	q.handleObject(ev)
	if !ev.Handled || p.Inventory().GetAmount(ikovIceArrowsItem) == 0 ||
		!sess.hasMessage("You found some ice arrows!") {
		t.Fatal("ice chest did not give arrows")
	}
	ev.Handled = false
	q.handleObject(ev)
	if !sess.hasMessage("You search the chest, but find nothing.") {
		t.Fatal("second chest search should find nothing")
	}
	// Push-wall crosses both ways.
	p83MoveTo(p, game.Location{X: 2643, Y: 9892, Z: 0})
	ev = ikovObject(p, ikovPushWallObj, ikovPushWallTile)
	q.handleObject(ev)
	if p.Location().Y != 9893 {
		t.Fatalf("push-wall north landing y = %d", p.Location().Y)
	}
	ev.Handled = false
	q.handleObject(ev)
	if p.Location().Y != 9891 {
		t.Fatalf("push-wall south landing y = %d", p.Location().Y)
	}
	// Fire Warrior door spawns him and plays his variant.
	started := ""
	h.startHandled = func(req *game.StartNamedRequest) {
		started = req.VariantPage + "/" + req.Variant
		req.Handled = true
	}
	ev = ikovObject(p, ikovFireWarriorDoorObj, ikovDoorTile)
	q.handleObject(ev)
	if !ev.Handled || q.fireWarrior[p] == nil {
		t.Fatal("door did not spawn the Fire Warrior")
	}
	if started != ikovPage+"/inside-the-dungeon-opening-door-in-the-fire-warrior-room" {
		t.Fatalf("door started %q", started)
	}
	// Knockback action.
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: ikovFireWarriorNPC, StepID: ikovKnockbackStep,
	})
	if p.Location() != ikovKnockbackTile {
		t.Fatal("knockback did not move the player")
	}
	// Can-attack: melee refused, ranged without ice
	// arrows refused, ranged with ice arrows + a bow
	// that takes them allowed.
	warrior := q.fireWarrior[p]
	// Bind combatant identities (typed GetCombat) so the
	// event Mobiles resolve AsPlayer/AsNPC.
	p.GetCombat()
	warrior.GetCombat()
	attack := func(method game.CombatMethod) *plugins.CanAttackEvent {
		event := &plugins.CanAttackEvent{
			Attacker: &p.Mobile, Target: &warrior.Mobile, Method: method,
		}
		q.handleCanAttack(event)
		return event
	}
	if event := attack(game.MeleeMethod); event.Allow == nil || *event.Allow {
		t.Fatal("melee on Fire Warrior allowed")
	}
	p.Equipment().SetItem(game.AmmunitionSlot, game.NewItem(882, 10))
	p.GetCombat().SetRangedWeapon(&game.RangedWeaponData{
		AmmoIDs: []int{ikovIceArrowsItem},
	})
	if event := attack(game.RangedMethod); event.Allow == nil || *event.Allow {
		t.Fatal("bronze arrows on Fire Warrior allowed")
	}
	p.Equipment().SetItem(game.AmmunitionSlot,
		game.NewItem(ikovIceArrowsItem, 5))
	if event := attack(game.RangedMethod); event.Allow != nil {
		t.Fatal("ice arrows on Fire Warrior refused")
	}
	// A bow that does not take ice arrows is refused.
	p.GetCombat().SetRangedWeapon(&game.RangedWeaponData{
		AmmoIDs: []int{882},
	})
	if event := attack(game.RangedMethod); event.Allow == nil || *event.Allow {
		t.Fatal("ice arrows from wrong bow allowed")
	}
	// Guardians: pendant line sets side + grants pendant.
	q.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 3446, Text: ikovArmadylPendantLn,
	})
	if q.sideOf(p) != ikovSideGuardians ||
		p.Inventory().GetAmount(ikovArmadylPendantItem) != 1 {
		t.Fatal("guardian pendant not granted")
	}
	if got := ikovVariant(q, p, 3446); got !=
		"/inside-the-dungeon-talking-to-the-guardian-of-armadyl-after-agreeing-to-kill-lucien" {
		t.Fatalf("guardian agreed variant = %s", got)
	}
	// Lucien can-attack: refused without the pendant
	// worn (transcript explains), allowed wearing it.
	q.ensureLucien(p)
	house := q.lucien[p].house
	if house == nil {
		t.Fatal("house Lucien not spawned")
	}
	house.GetCombat()
	lucienAttack := func() *plugins.CanAttackEvent {
		event := &plugins.CanAttackEvent{
			Attacker: &p.Mobile, Target: &house.Mobile,
			Method: game.MeleeMethod,
		}
		q.handleCanAttack(event)
		return event
	}
	started = ""
	if event := lucienAttack(); event.Allow == nil || *event.Allow {
		t.Fatal("Lucien attack without pendant allowed")
	}
	if started != ikovPage+"/finishing-up-attacking-lucien-without-wearing-the-armadyl-pendant" {
		t.Fatalf("Lucien refusal started %q", started)
	}
	p.Equipment().SetItem(game.AmuletSlot,
		game.NewItem(ikovArmadylPendantItem, 1))
	if event := lucienAttack(); event.Allow != nil {
		t.Fatal("Lucien attack wearing pendant refused")
	}
	// Killing Lucien wearing it plays the good ending.
	started = ""
	q.handleLucienDeath(&plugins.NpcDeathEvent{
		Killer: p, NpcID: ikovHouseLucienNPC,
	})
	if started != ikovPage+"/finishing-up-defeating-lucien" {
		t.Fatalf("Lucien death started %q", started)
	}
	if q.lucien[p].house != nil {
		t.Fatal("dead house Lucien not reaped")
	}
	// Conditions: limpwurt bands + pendant.
	answer := q.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{
			Player: p, NpcID: ikovWineldaNPC,
		},
		Text: "If the player has no limpwurt roots:",
	})
	if answer == nil || !*answer {
		t.Fatal("no-limpwurt condition should be true")
	}
	answer = q.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{
			Player: p, NpcID: ikovInnLucienNPC,
		},
		Text: "If the player lost the pendant:",
	})
	if answer == nil || !*answer {
		t.Fatal("lost-pendant condition should be true")
	}
	// Logout reaps the rest.
	q.removeSpawns(p)
	if q.lucien[p] != nil || q.fireWarrior[p] != nil {
		t.Fatal("logout did not reap private spawns")
	}
	// Talk-to replay claims only talk-to.
	p2, _ := newTestPlayer("ikovtalk")
	click := &plugins.NpcInteractionEvent{
		Player: p2, NpcID: ikovInnLucienNPC, ClickType: 1,
		Action: "Talk-to",
	}
	if !q.handleNpcInteraction(click) || !click.Handled {
		t.Fatal("inn Talk-to not claimed")
	}
	click = &plugins.NpcInteractionEvent{
		Player: p2, NpcID: ikovHouseLucienNPC, ClickType: 2,
		Action: "Attack",
	}
	if q.handleNpcInteraction(click) {
		t.Fatal("house Attack claimed as Talk-to")
	}
}

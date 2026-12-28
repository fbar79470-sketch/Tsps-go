package quests

import (
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func ppObject(p *game.Player, id int, loc game.Location, option string) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: id, Location: loc, Option: option,
		HasOption: option != "",
		Object:    game.NewGameObject(id, loc, 10, 0, nil),
	}
}

func ppVariant(q *priestInPeril, p *game.Player, npcID int, npc *game.NPC) string {
	return p81VariantOf(q.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: npcID, NPC: npc,
	}))
}

// TestPriestInPerilQuest: start, dog, King, Drezel,
// keys, blessing, coffin, essence, completion, barrier.
func TestPriestInPerilQuest(t *testing.T) {
	h := newHarness(t)
	q := h.rt.priestInPeril
	if q == nil {
		t.Fatal("Priest in Peril not registered")
	}
	p, sess := newTestPlayer("priest")
	cellDrezel := game.NewNPC(ppDrezelNPC, game.Location{X: 3415, Y: 3489, Z: 2})
	mausDrezel := game.NewNPC(ppDrezelNPC, game.Location{X: 3405, Y: 9900, Z: 0})

	if got := ppVariant(q, p, 1399, nil); got != "/starting-the-quest" {
		t.Fatalf("Roald start variant = %s", got)
	}
	// Barrier refuses before completion.
	ev := ppObject(p, ppHolyBarrierObject, game.Location{X: 3423, Y: 3484, Z: 0}, "Pass-through")
	q.handleObject(ev)
	if !ev.Handled || !sess.hasMessage(
		"You need to complete Priest in Peril before passing through this barrier.") {
		t.Fatal("barrier refusal missing")
	}
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 1399, Hook: priestStartHook,
	})
	if q.stage(p) != ppStageStarted || q.wireValue(q.stage(p), p) != 1 {
		t.Fatalf("after start: stage %d wire %d", q.stage(p), q.wireValue(q.stage(p), p))
	}
	// Door knock variant, then agree to kill the dog.
	started := ""
	h.startHandled = func(req *game.StartNamedRequest) {
		started = req.VariantPage + "/" + req.Variant
		req.Handled = true
	}
	door := &doors.DoorToggleEvent{
		Player: p, ObjectID: 3489,
		Location: game.Location{X: 3414, Y: 3489, Z: 0},
	}
	q.handleLargeDoor(door)
	if !door.Handled || started != priestPage+"/at-the-temple" {
		t.Fatalf("door knock: handled %v started %q", door.Handled, started)
	}
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: ppVoiceNPC, Text: ppDogRequestLine,
	}
	q.agreeToKillDog(line)
	if line.After == nil {
		t.Fatal("agree line has no after")
	}
	line.After()
	if !q.agreedToKillDog(p) || q.wireValue(q.stage(p), p) != 2 {
		t.Fatal("dog agreement not recorded")
	}
	// Guardian death advances and plays the voice page.
	q.handleGuardianDeath(&plugins.NpcDeathEvent{
		Killer: p, NpcID: ppGuardianWorldNPC,
	})
	if q.stage(p) != ppStageGuardian {
		t.Fatalf("stage after guardian = %d", q.stage(p))
	}
	// King Roald report advances to told-king.
	if got := ppVariant(q, p, 1399, nil); got !=
		"/you-killed-a-dog-talking-to-king-roald-about-the-now-dead-dog" {
		t.Fatalf("Roald report variant = %s", got)
	}
	if q.stage(p) != ppStageToldKing {
		t.Fatalf("stage after Roald = %d", q.stage(p))
	}
	// Hooded monk drops the golden key.
	dropped := 0
	game.Hooks.DropGroundItem = func(item game.Item, loc game.Location, owner *game.Player) {
		if item.ID() == ppGoldenKeyItem {
			dropped++
		}
	}
	t.Cleanup(func() { game.Hooks.DropGroundItem = nil })
	q.handleHoodedMonkDeath(&plugins.NpcDeathEvent{
		Killer: p, NpcID: 3486, Location: p.Location(),
	})
	if dropped != 1 || !sess.hasMessage("<col=ef1020>Untradeable drop: Golden key</col>") {
		t.Fatal("golden key drop missing")
	}
	p.Inventory().Adds(ppGoldenKeyItem, 1)
	// Mausoleum gate: golden key unlocks once.
	gate := &doors.DoorToggleEvent{
		Player: p, ObjectID: ppMausoleumGateObj, Location: ppMausoleumGateTile,
	}
	p.SetLocation(game.Location{X: 3405, Y: 9896, Z: 0})
	q.handleMausoleumGate(gate)
	if gate.Handled || !p83AttrBool(p, ppGateUnlockedAttr) {
		t.Fatal("mausoleum gate did not unlock with golden key")
	}
	// Meet Drezel in the cell.
	if got := ppVariant(q, p, ppDrezelNPC, cellDrezel); got !=
		"/saving-drezel-and-the-world-meeting-drezel" {
		t.Fatalf("meet Drezel variant = %s", got)
	}
	if q.stage(p) != ppStageMetDrezel {
		t.Fatalf("stage after meeting = %d", q.stage(p))
	}
	// Monument key swap: golden -> iron.
	monument := ppMonumentFor(3497)
	if !q.useItemOnMonument(p, monument, ppGoldenKeyItem) {
		t.Fatal("monument key swap refused")
	}
	if p.Inventory().GetAmount(ppIronKeyItem) != 1 ||
		p.Inventory().GetAmount(ppGoldenKeyItem) != 0 {
		t.Fatal("key swap items wrong")
	}
	// Well: bucket -> murky water.
	p.Inventory().Adds(ppBucketItem, 1)
	q.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: ppWellObject, Location: ppWellTile,
		ItemID: ppBucketItem,
	})
	if p.Inventory().GetAmount(ppMurkyWaterItem) != 1 {
		t.Fatal("murky water not drawn")
	}
	// Cell gate unlock consumes the iron key.
	ev = ppObject(p, ppCellGateObject, ppCellGateTile, "Open")
	q.handleObject(ev)
	if q.stage(p) != ppStageCellOpen ||
		p.Inventory().GetAmount(ppIronKeyItem) != 0 {
		t.Fatalf("cell unlock: stage %d iron keys %d",
			q.stage(p), p.Inventory().GetAmount(ppIronKeyItem))
	}
	// Blessing message turns murky into blessed.
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: ppDrezelNPC, NPC: cellDrezel,
		StepID: ppBlessingMessage, Kind: "message",
	})
	if p.Inventory().GetAmount(ppBlessedItem) != 1 ||
		p.Inventory().GetAmount(ppMurkyWaterItem) != 0 {
		t.Fatal("water not blessed")
	}
	// Coffin pour seals the vampyre, bucket back.
	q.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: ppCoffinObject, Location: ppCoffinTile,
		ItemID: ppBlessedItem,
	})
	if q.stage(p) != ppStageSealed ||
		p.Inventory().GetAmount(ppBucketItem) != 1 {
		t.Fatalf("coffin seal: stage %d buckets %d",
			q.stage(p), p.Inventory().GetAmount(ppBucketItem))
	}
	// Cell Drezel sends us to the mausoleum.
	_ = ppVariant(q, p, ppDrezelNPC, cellDrezel)
	if q.stage(p) != ppStageMeet {
		t.Fatalf("stage after sealed talk = %d", q.stage(p))
	}
	// Mausoleum Drezel starts the repair.
	if got := ppVariant(q, p, ppDrezelNPC, mausDrezel); got !=
		"/repairing-the-barrier" {
		t.Fatalf("repair variant = %s", got)
	}
	// Essence hand-ins bank across trips; overpay capped.
	p.Inventory().Adds(ppRuneEssenceItem, 20)
	if got := ppVariant(q, p, ppDrezelNPC, mausDrezel); got !=
		"/repairing-the-barrier-bringing-drezel-essence" {
		t.Fatalf("partial essence variant = %s", got)
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: ppDrezelNPC, NPC: mausDrezel,
		StepID: "ViQ2ji", Kind: "message",
	})
	if q.essenceHandedIn(p) != 20 || q.wireValue(q.stage(p), p) != 30 {
		t.Fatalf("essence handed %d wire %d", q.essenceHandedIn(p),
			q.wireValue(q.stage(p), p))
	}
	p.Inventory().Adds(ppPureEssenceItem, 25)
	// 20 handed + 25 carried is not yet the last batch;
	// five more carried makes it final, overpay capped.
	if got := ppVariant(q, p, ppDrezelNPC, mausDrezel); got !=
		"/repairing-the-barrier-bringing-drezel-essence" {
		t.Fatalf("second essence variant = %s", got)
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: ppDrezelNPC, NPC: mausDrezel,
		StepID: "ViQ2ji", Kind: "message",
	})
	if q.essenceHandedIn(p) != 45 {
		t.Fatalf("essence handed after second trip = %d", q.essenceHandedIn(p))
	}
	p.Inventory().Adds(ppPureEssenceItem, 8)
	if got := ppVariant(q, p, ppDrezelNPC, mausDrezel); got !=
		"/"+ppFinalVariant {
		t.Fatalf("final essence variant = %s", got)
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: ppDrezelNPC, NPC: mausDrezel,
		StepID: ppFinalMessage, Kind: "message",
	})
	if q.essenceHandedIn(p) != 50 ||
		p.Inventory().GetAmount(ppPureEssenceItem) != 3 {
		t.Fatalf("essence capped: handed %d left %d",
			q.essenceHandedIn(p), p.Inventory().GetAmount(ppPureEssenceItem))
	}
	prayerXP := p.Skills().Experience(game.SkillPrayer)
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: ppDrezelNPC, NPC: mausDrezel,
		StepID: ppCompleteAction,
	})
	if !q.quest.IsComplete(p) || !q.awaitingBlessing(p) ||
		q.wireValue(q.stage(p), p) != 60 {
		t.Fatal("completion/awaiting blessing wrong")
	}
	if got := p.Skills().Experience(game.SkillPrayer); got != prayerXP+1406 {
		t.Fatalf("prayer XP = %d, want %d", got, prayerXP+1406)
	}
	if p.Inventory().GetAmount(ppWolfbaneItem) != 1 {
		t.Fatal("wolfbane reward missing")
	}
	// Blessing opens Morytania: wire 61, barrier passes.
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: ppDrezelNPC, NPC: mausDrezel,
		StepID: "R9VGgf", Kind: "message",
	})
	if q.awaitingBlessing(p) || q.wireValue(q.stage(p), p) != 61 {
		t.Fatal("player blessing did not land")
	}
	ev = ppObject(p, ppHolyBarrierObject, game.Location{X: 3423, Y: 3484, Z: 0}, "Pass-through")
	q.handleObject(ev)
	if !ev.Handled || p.Location() != ppBarrierLanding {
		t.Fatalf("barrier pass: handled %v at %v", ev.Handled, p.Location())
	}
	// Post-quest variants.
	if got := ppVariant(q, p, 1399, nil); got !=
		"King Roald/standard-dialogue-after-priest-in-peril" {
		t.Fatalf("post-quest Roald = %s", got)
	}
	if got := ppVariant(q, p, ppDrezelNPC, mausDrezel); got !=
		priestDrezelPg+"/"+ppPostQuestVariant {
		t.Fatalf("post-quest Drezel = %s", got)
	}
}

// TestPriestInPerilLegs: monuments, guardian area,
// conditions, essence line fill, monk spell drain.
func TestPriestInPerilLegs(t *testing.T) {
	h := newHarness(t)
	q := h.rt.priestInPeril
	p, sess := newTestPlayer("priestlegs")
	q.quest.SetStage(p, ppStageMetDrezel)

	// Souvenir swap once per monument.
	pot := ppMonumentFor(3493)
	p.Inventory().Adds(1931, 2)
	if !q.useItemOnMonument(p, pot, 1931) ||
		p.Inventory().GetAmount(2948) != 1 {
		t.Fatal("golden pot swap failed")
	}
	if !q.useItemOnMonument(p, pot, 1931) ||
		p.Inventory().GetAmount(2948) != 1 {
		t.Fatal("second golden pot swap not refused")
	}
	// Take-from damages and refuses.
	ev := ppObject(p, 3493, game.Location{X: 3420, Y: 9890, Z: 0}, "Take-from")
	q.handleObject(ev)
	if !ev.Handled || !sess.hasMessage(
		"You try to take the pot from the monument but a holy power stops you!") {
		t.Fatal("take-from refusal missing")
	}
	// Study window sends interface 272.
	ev = ppObject(p, 3493, game.Location{X: 3420, Y: 9890, Z: 0}, "Study")
	q.handleObject(ev)
	found := false
	for _, id := range sess.interfaces {
		if id == ppMonumentWindowGroup {
			found = true
		}
	}
	if !found {
		t.Fatal("monument study window not sent")
	}
	// Guardian area: unstarted refused, spell refused.
	guardian := game.NewNPC(ppGuardianNPC, game.Location{X: 3405, Y: 9900, Z: 0})
	p2, _ := newTestPlayer("priestguard")
	if got := q.guardianCanAttack(p2, guardian, nil); got == nil || *got {
		t.Fatal("unstarted guardian attack not refused")
	}
	if got := q.guardianCanAttack(p, guardian, nil); got != nil {
		t.Fatal("started melee guardian attack should have no opinion")
	}
	// Conditions.
	answer := q.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: ppDrezelNPC},
		Text:               "If the player has murky water:",
	})
	if answer == nil || *answer {
		t.Fatal("murky condition should be false without murky water")
	}
	// Essence line fill.
	q.quest.SetStage(p, ppStageRepairing)
	p.SetAttribute(ppEssenceHandedAttr, 31)
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: ppDrezelNPC,
		Text: "I need [1-50] more essence.",
	}
	q.fillEssenceLine(line)
	if line.Text != "I need 19 more essence." {
		t.Fatalf("essence line = %q", line.Text)
	}
	// Journal owed count.
	lines := q.journal(p, q.quest, ppStageRepairing, nil)
	if len(lines) < 2 || lines[1] !=
		"Drezel needs <col=800000>19 more rune or pure essence</col>" {
		t.Fatalf("journal = %v", lines)
	}
	game.InstallStandardSpells()
	// Monk weaken drain: 63 -> 59 (5% + 1).
	lcSetLevel(p, game.SkillStrength, 63)
	spell := ppMonkSpellFor("weaken")
	if spell == nil {
		t.Fatal("weaken spell unresolved")
	}
	spell.FinishCast(&game.NewNPC(3484, p.Location()).Mobile,
		&p.Mobile, true, 0)
	if got := p.Skills().CurrentLevel(game.SkillStrength); got != 59 {
		t.Fatalf("strength after weaken = %d, want 59", got)
	}
	if !sess.hasMessage("You feel weakened.") {
		t.Fatal("weakened message missing")
	}
	// Fire bolt max hit capped at 5.
	if got := ppMonkSpellFor("firebolt").MaximumHit(); got != 5 {
		t.Fatalf("fire bolt max hit = %d", got)
	}
}

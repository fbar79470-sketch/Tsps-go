package quests

// Sheep Herder tests (phase 132 worker B): start/feed,
// the suit purchase, variant/condition selection, the
// prod/pen/feed/incinerate loop and completion.

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestSheepHerderFlow(t *testing.T) {
	env := newP132bEnv(t)
	quest := env.sheep
	p, session := newTestPlayer("sheepHerderFlow")
	p.SetLocation(game.Location{X: 2593, Y: 3361, Z: 0})

	if !p132bJournalHas(quest.journal(p, quest.quest, 0, nil), "Councillor Halgrive") {
		t.Fatal("stage 0 journal lacks Halgrive")
	}
	if got := p132bVariant(quest.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: 8765})); got != shPage+"/starting-out-talking-to-councillor-halgrive" {
		t.Fatalf("Halgrive variant = %q", got)
	}
	if got := p132bVariant(quest.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: shOrbonNPCID})); got != shOrbonPage+"/standard-dialogue-before-song-of-the-elves" {
		t.Fatalf("Orbon variant = %q", got)
	}
	// Start hook + feed hand-out (once).
	quest.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 4578, Hook: shStartHook})
	if quest.quest.GetStage(p) != shStageStarted {
		t.Fatalf("stage = %d, want %d", quest.quest.GetStage(p), shStageStarted)
	}
	quest.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 8765, StepID: "4mmYvE"})
	quest.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: 8765, StepID: shLostFeedStepID})
	if got := p.Inventory().GetAmount(shFeedItemID); got != 1 {
		t.Fatalf("sheep feed = %d, want 1", got)
	}
	// Conditions: coins and gear.
	if got, ok := p132bCondition(quest.answerCondition, p, shOrbonNPCID,
		"If the player doesn't have 100 coins:", ""); !ok || !got {
		t.Fatalf("coins condition = %v,%v, want true,true", got, ok)
	}
	p81Give(p, coinsItemID, 100)
	if got, ok := p132bCondition(quest.answerCondition, p, shOrbonNPCID,
		"If the player has 100 coins and 2 free inventory spaces:", ""); !ok || !got {
		t.Fatalf("buy condition = %v,%v, want true,true", got, ok)
	}
	// Doctor purchase: coins taken, suit given, stage 2.
	quest.handleDoctorPurchase(&game.NpcDialogueConditionEvent{
		Player: p, NPCID: shOrbonNPCID, StepID: shDoctorBuyStepID})
	if quest.quest.GetStage(p) != shStageDisposing || !shHasSuit(p) ||
		p.Inventory().GetAmount(coinsItemID) != 0 {
		t.Fatal("suit purchase did not advance to disposing with the suit")
	}
	// Zone entry spawns the four owner-only sheep.
	quest.handleZoneEnter(&plugins.ZoneEvent{Player: p, Zone: &shFarmZone})
	if len(env.spawned) != 4 {
		t.Fatalf("spawned sheep = %d, want 4", len(env.spawned))
	}
	red := quest.trackedFor(p, 0)
	if red == nil || red.Location() != shSheepList[0].start {
		t.Fatal("red sheep not tracked at its start tile")
	}
	// Gate refuses entry without the suit worn.
	gate := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 166, Location: game.Location{X: 2594, Y: 3361, Z: 0}}
	quest.handleObject(gate)
	if !gate.Handled || !session.hasMessage("You cannot enter without protective clothing.") {
		t.Fatal("gate did not refuse without the suit")
	}
	// Prod refusals: no suit, then no cattleprod.
	prod := func(npc *game.NPC, npcID int) bool {
		return quest.handleProd(&plugins.NpcInteractionEvent{
			Player: p, NPC: npc, NpcID: npcID, Action: "Prod",
			Location: npc.Location()})
	}
	if !prod(red, 3986) || !session.hasMessage("You need to wear the full protective plague suit.") {
		t.Fatal("prod without suit not refused")
	}
	p.Equipment().SetItem(game.BodySlot, game.NewItem(shJacketItemID, 1))
	p.Equipment().SetItem(game.LegSlot, game.NewItem(shTrousersItemID, 1))
	if !prod(red, 3986) || !session.hasMessage("You need to equip the cattleprod first.") {
		t.Fatal("prod without cattleprod not refused")
	}
	p.Equipment().SetItem(game.WeaponSlot, game.NewItem(shProdItemID, 1))
	// Feed outside the pen refuses.
	quest.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, Target: red, NpcID: 3986, ItemID: shFeedItemID})
	if !session.hasMessage("The sheep must be safely inside the enclosure first.") {
		t.Fatal("feeding a loose sheep not refused")
	}
	// Gate entry with the suit worn.
	p.SetLocation(game.Location{X: 2593, Y: 3361, Z: 0})
	quest.handleObject(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 166, Location: game.Location{X: 2594, Y: 3361, Z: 0}})
	if p.Location().X != 2595 {
		t.Fatalf("gate entry x = %d, want 2595", p.Location().X)
	}
	// Prod the red sheep east through the gate tile.
	red.SetLocation(game.Location{X: 2594, Y: 3361, Z: 0})
	p.Facing = game.DirEast
	if !prod(red, 3986) {
		t.Fatal("gate prod not claimed")
	}
	if quest.progress(p, 0) != 1 {
		t.Fatalf("red progress = %d, want 1 (penned)", quest.progress(p, 0))
	}
	penned := quest.trackedFor(p, 0)
	if penned == nil || penned == red || !shInPen(penned.Location()) {
		t.Fatal("penned red sheep not respawned in the pen")
	}
	if !session.hasMessage("The sheep obligingly jumps over the gate and into the enclosure!") {
		t.Fatal("penning message not sent")
	}
	// Feed the penned sheep: bones drop owner-only.
	quest.handleItemOnNpc(&plugins.PluginItemOnNpcEvent{
		Player: p, Target: penned, NpcID: 3986, ItemID: shFeedItemID})
	if quest.progress(p, 0) != 2 {
		t.Fatalf("red progress = %d, want 2 (bones)", quest.progress(p, 0))
	}
	bones := env.ground.GetGroundItem(p.Username, shSheepList[0].bones, penned.Location())
	if bones == nil || bones.EffectiveDespawnDelay() != shBonesDespawnTicks {
		t.Fatal("red bones not dropped with the long despawn")
	}
	env.processTicks(3)
	if penned.IsRegistered() {
		t.Fatal("collapsed sheep not removed after its death ticks")
	}
	// Burn the bones.
	p81Give(p, shSheepList[0].bones, 1)
	quest.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: shIncineratorID, ItemID: shSheepList[0].bones})
	if quest.progress(p, 0) != 6 || p81Has(p, shSheepList[0].bones, 1) {
		t.Fatal("red bones not incinerated")
	}
	if !p132bJournalHas(quest.journal(p, quest.quest, shStageDisposing, nil),
		"Red Sheep's remains have been incinerated.") {
		t.Fatal("journal lacks the incinerated line")
	}
	// Dispose of the rest directly, then hand in.
	for index := 1; index < 4; index++ {
		quest.setProgress(p, index, 6)
	}
	if got := p132bVariant(quest.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: 8765})); got != shPage+"/finishing-up-talking-to-councillor-halgrive-after-burning-all-bones" {
		t.Fatalf("finishing variant = %q", got)
	}
	xpBefore := p.Skills().Experience(game.SkillHunter)
	complete := &game.NpcDialogueActionEvent{
		Player: p, NPCID: 8765, StepID: shCompleteActionID}
	quest.handleAction(complete)
	if !complete.Handled || !quest.quest.IsComplete(p) {
		t.Fatal("completion action did not complete the quest")
	}
	if p81Has(p, shFeedItemID, 1) {
		t.Fatal("leftover sheep feed not taken")
	}
	if got := p.Inventory().GetAmount(coinsItemID); got != 3100 {
		t.Fatalf("coin reward = %d, want 3100", got)
	}
	if got := p.Skills().Experience(game.SkillHunter) - xpBefore; got != shHunterXP {
		t.Fatalf("hunter XP = %d, want %d", got, shHunterXP)
	}
	if got := p81Attr(p, questPointsAttribute); got != 4 {
		t.Fatalf("quest points = %d, want 4", got)
	}
	if got := p132bVariant(quest.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: 8765})); got != shHalgrivePage+"/standard-dialogue-after-sheep-herder" {
		t.Fatalf("post-quest Halgrive variant = %q", got)
	}
}

func TestSheepHerderProdStep(t *testing.T) {
	env := newP132bEnv(t)
	quest := env.sheep
	p, _ := newTestPlayer("sheepProdStep")
	quest.quest.SetStage(p, shStageDisposing)
	quest.ensureSheep(p)
	green := quest.trackedFor(p, 1)
	if green == nil {
		t.Fatal("green sheep not spawned")
	}
	// Facing west prods one tile west (no clipping in
	// the harness, so the step is open).
	p.Facing = game.DirWest
	step := quest.prodStep(p, green, shSheepList[1])
	if step == nil || step.dx != -1 || step.dy != 0 || step.entering {
		t.Fatalf("west prod step = %+v", step)
	}
	// A sheep beside the fence cannot be penned through
	// it: east from (2594,3360) is not a gate tile.
	green.SetLocation(game.Location{X: 2594, Y: 3360, Z: 0})
	p.Facing = game.DirEast
	step = quest.prodStep(p, green, shSheepList[1])
	if step != nil && step.entering {
		t.Fatal("fence-side prod counted as entering the pen")
	}
	// East through the gate tile enters.
	green.SetLocation(game.Location{X: 2594, Y: 3362, Z: 0})
	step = quest.prodStep(p, green, shSheepList[1])
	if step == nil || !step.entering {
		t.Fatalf("gate prod step = %+v, want entering", step)
	}
	// Logout clears tracked sheep.
	quest.handleLogout(&plugins.PlayerLogoutEvent{Player: p})
	if quest.trackedFor(p, 1) != nil {
		t.Fatal("logout did not clear tracked sheep")
	}
}

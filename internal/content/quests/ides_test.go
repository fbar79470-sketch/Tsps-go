// The Ides of Milk tests: variant/condition matrix,
// start/Groats/book/samples progression, drinking both
// samples, the bull gate and arena fight (spawn, Brutus
// method caps/specials, death, stage), completion and
// post-quest Gillie rewards, the magic lamp, cowbell
// amulet ring/charge/check/uncharge, and login migration.
package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func idesVariantOf(q *idesOfMilk, p *game.Player, npcID int) string {
	got := q.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
	if got == nil {
		return ""
	}
	return got.Variant
}

func idesAction(q *idesOfMilk, p *game.Player, npcID int, stepID string) *game.NpcDialogueActionEvent {
	event := &game.NpcDialogueActionEvent{Player: p, NPCID: npcID, StepID: stepID}
	q.handleAction(event)
	return event
}

func TestIdesProgressionToBullTask(t *testing.T) {
	h := newHarness(t)
	q := h.rt.ides
	p, session := newTestPlayer("idesstart")

	if got := idesVariantOf(q, p, cassiusNPCID); got != "" {
		t.Fatalf("cassius 0 = %q", got)
	}
	menu := &game.NpcDialogueMenuEvent{Player: p, Prompt: "Start The Ides of Milk quest?"}
	q.warnBeforeStart(menu)
	if menu.Warning == "" {
		t.Fatal("menu warning missing")
	}
	q.handleStartHook(&game.NpcDialogueHookEvent{Player: p, NPCID: cassiusNPCID, Hook: idesStartHook})
	if q.quest.GetStage(p) != idesStageAccepted {
		t.Fatalf("stage %d", q.quest.GetStage(p))
	}
	line := func(npcID int, text string) {
		event := &game.NpcDialogueLineEvent{Player: p, NPCID: npcID, Text: text}
		q.handleDialogueLine(event)
		if event.Before != nil {
			event.Before()
		}
	}
	line(cassiusNPCID, "Of milk.")
	if q.quest.GetStage(p) != idesStageEmpire {
		t.Fatalf("empire stage %d", q.quest.GetStage(p))
	}
	line(cassiusNPCID, "Not to mention, my associate Brutus will handle the herd.")
	if q.quest.GetStage(p) != idesStageStarted {
		t.Fatalf("started stage %d", q.quest.GetStage(p))
	}
	if got := idesVariantOf(q, p, gillieGroatsNPCID); got != "starting-off-talking-to-gillie" {
		t.Fatalf("gillie variant = %q", got)
	}
	if got := idesVariantOf(q, p, sethGroatsNPCID); got != "starting-off-talking-to-seth" {
		t.Fatalf("seth variant = %q", got)
	}
	// Conditions.
	ask := func(stepID string) *bool {
		return q.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: gillieGroatsNPCID},
			StepID:             stepID,
		})
	}
	if got := ask("UGwoXz"); got == nil || !*got {
		t.Fatalf("seth not talked = %v", got)
	}
	if got := ask("iRWhJf"); got == nil || *got {
		t.Fatalf("ironman = %v", got)
	}
	if got := ask("unknown"); got != nil {
		t.Fatalf("unknown condition = %v", got)
	}
	// Gillie + Seth visits advance to Groats.
	q.handleConditionStep(&game.NpcDialogueConditionEvent{Player: p, StepID: "UGwoXz"})
	if !idesGillieTalked(p) || session.varbitStat[gillieInformationVarbit] != 1 {
		t.Fatal("gillie talked not recorded")
	}
	line(sethGroatsNPCID, "Anyway, feel free to grab me book off the shelves.")
	if q.quest.GetStage(p) != idesStageGroats || session.varbitStat[sethInformationVarbit] != 1 {
		t.Fatalf("groats stage %d", q.quest.GetStage(p))
	}
	// Shelves -> book -> Cassius -> first sample.
	shelves := &plugins.ObjectInteractionEvent{Player: p, ObjectID: idesShelvesObjectID, Option: "Search", HasOption: true}
	q.handleObjectInteraction(shelves)
	if !shelves.Handled {
		t.Fatal("shelves not handled")
	}
	event := idesAction(q, p, sethGroatsNPCID, "y7Vpgm")
	if !idesHeld(p, groatsBookItemID) || event.Box == nil {
		t.Fatal("book not granted")
	}
	read := &plugins.PluginItemActionEvent{Player: p, ItemID: groatsBookItemID, Option: "Read"}
	q.handleItemAction(read)
	if !read.Handled {
		t.Fatal("book read not handled")
	}
	idesAction(q, p, cassiusNPCID, "CPf4Gm")
	if q.quest.GetStage(p) != 5 || idesHeld(p, groatsBookItemID) {
		t.Fatalf("book handin stage %d", q.quest.GetStage(p))
	}
	idesAction(q, p, cassiusNPCID, "Z5eNNH")
	if q.quest.GetStage(p) != idesStageSample || !idesHeld(p, firstSampleItemID) {
		t.Fatalf("sample stage %d", q.quest.GetStage(p))
	}
	// Drink: cough damage after 3 ticks, never below 1.
	drink := &plugins.PluginItemActionEvent{Player: p, ItemID: firstSampleItemID, Option: "Drink"}
	q.handleItemAction(drink)
	if !drink.Handled || q.quest.GetStage(p) != idesStageSampled || idesHeld(p, firstSampleItemID) {
		t.Fatalf("drink handled %v stage %d", drink.Handled, q.quest.GetStage(p))
	}
	h.processTicks(6)
	// Second sample -> permit -> Duke -> Gillie sample.
	idesAction(q, p, cassiusNPCID, "gAirRb")
	if q.quest.GetStage(p) != idesStagePermit || !idesHeld(p, secondSampleItemID) {
		t.Fatalf("permit stage %d", q.quest.GetStage(p))
	}
	if got := idesVariantOf(q, p, dukeHoracioNPCID); got != "talking-to-the-duke" {
		t.Fatalf("duke variant = %q", got)
	}
	line(dukeHoracioNPCID, "Why not speak to Gillie Groats? She knows the herd.")
	if q.quest.GetStage(p) != idesStageDuke {
		t.Fatalf("duke stage %d", q.quest.GetStage(p))
	}
	line(gillieGroatsNPCID, "It definitely won't hurt your chances.")
	if q.quest.GetStage(p) != idesStageGillieSample {
		t.Fatalf("gillie sample stage %d", q.quest.GetStage(p))
	}
	// Drink away from Gillie: refused variant, sample kept.
	p.SetLocation(game.Location{X: 3200, Y: 3200, Z: 0})
	drink = &plugins.PluginItemActionEvent{Player: p, ItemID: secondSampleItemID, Option: "Drink"}
	q.handleItemAction(drink)
	if q.quest.GetStage(p) != idesStageGillieSample || !idesHeld(p, secondSampleItemID) {
		t.Fatal("second sample drunk away from Gillie")
	}
	p.SetLocation(idesGillieTile)
	q.handleItemAction(drink)
	if q.quest.GetStage(p) != idesStageSecondDrunk || idesHeld(p, secondSampleItemID) {
		t.Fatalf("second drunk stage %d", q.quest.GetStage(p))
	}
	line(gillieGroatsNPCID, "Perhaps you'd be interested in dealing with him?")
	if q.quest.GetStage(p) != idesStageBullTask {
		t.Fatalf("bull task stage %d", q.quest.GetStage(p))
	}
	lines := q.journal(p, q.quest, idesStageBullTask, nil)
	if !strings.Contains(strings.Join(lines, " "), "gate") {
		t.Fatalf("journal = %v", lines)
	}
}

func TestIdesBullFightAndCompletion(t *testing.T) {
	h := newHarness(t)
	q := h.rt.ides
	p, session := newTestPlayer("idesfight")
	q.quest.SetStage(p, idesStageBullTask)
	p.SetLocation(game.Location{X: 3262, Y: 3293, Z: 0})

	// Gate claim spawns the fight through the transcript action.
	toggle := &doors.DoorToggleEvent{Player: p, ObjectID: 60760}
	q.claimBullGate(toggle)
	if !toggle.Handled {
		t.Fatal("bull gate not claimed")
	}
	event := idesAction(q, p, bullNPCID, "kaznTu")
	if !event.Handled || shieldAttr(p, idesDontAskAttr) != 1 ||
		session.varbitStat[idesDontAskVarbit] != 1 {
		t.Fatal("dont-ask not recorded")
	}
	arena := q.fights[p]
	if arena == nil {
		t.Fatal("arena not created")
	}
	h.processTicks(6)
	if arena.bull == nil || arena.bull.ContentID() != questBrutusNPCID {
		t.Fatalf("bull = %v", arena.bull)
	}
	if p.PrivateArea() != arena.area || arena.bull.PrivateArea() != arena.area {
		t.Fatal("player/bull not in arena")
	}
	// Brutus method: melee cap and special selection.
	method := &brutusMethod{q: q}
	arena.special = ""
	arena.meleeRemaining = 3
	hits := method.Hits(&arena.bull.Mobile, &p.Mobile)
	if len(hits) != 1 || hits[0].TotalDamage() > 3 {
		t.Fatalf("melee hits = %v", hits)
	}
	if got := method.nextAttack(arena.bull, arena, p); got != "" && got != "charge" && got != "stomp" {
		t.Fatalf("next attack = %q", got)
	}
	// Stomp tiles geometry.
	tiles := stompTiles(game.Location{X: 3261, Y: 3287, Z: 0}, game.Location{X: 3262, Y: 3294, Z: 0})
	if len(tiles) != 3 {
		t.Fatalf("stomp tiles = %v", tiles)
	}
	// Death: stage, message, arena left.
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: arena.bull, NpcID: questBrutusNPCID})
	if q.quest.GetStage(p) != idesStageBrutusDead || q.fights[p] != nil {
		t.Fatalf("brutus dead stage %d fights %v", q.quest.GetStage(p), q.fights[p])
	}
	if !session.hasMessage("You notice a strange tag float to the ground as the bull falls. It reads 'Brutus'.") {
		t.Fatalf("tag message missing: %v", session.messages)
	}
	// Gillie told -> Cassius completes.
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: gillieGroatsNPCID,
		Text: "Why don't you go and talk to him about it?",
	}
	q.handleDialogueLine(line)
	if line.Before == nil {
		t.Fatal("gillie told line no Before")
	}
	line.Before()
	if q.quest.GetStage(p) != idesStageGillieTold {
		t.Fatalf("gillie told stage %d", q.quest.GetStage(p))
	}
	event = idesAction(q, p, cassiusNPCID, "O4owU9")
	if !event.Handled || !q.quest.IsComplete(p) {
		t.Fatalf("complete handled %v stage %d", event.Handled, q.quest.GetStage(p))
	}
	// Post-quest Gillie: amulet + lamp, then lamp rub.
	if got := idesVariantOf(q, p, gillieGroatsNPCID); got != "post-quest-talking-to-gillie" {
		t.Fatalf("post gillie = %q", got)
	}
	idesAction(q, p, gillieGroatsNPCID, "K6Gvs6")
	if !idesHeld(p, cowbellAmuletItemID) || shieldAttr(p, idesRewardAttr) != 1 {
		t.Fatal("amulet reward not granted")
	}
	idesAction(q, p, gillieGroatsNPCID, "YGE9x4")
	if !idesHeld(p, idesMagicLampItemID) {
		t.Fatal("lamp not granted")
	}
	slot := p.Inventory().GetSlotForItemID(idesMagicLampItemID)
	rub := &plugins.PluginItemActionEvent{Player: p, ItemID: idesMagicLampItemID, Option: "Rub", Slot: slot}
	q.handleItemAction(rub)
	if !rub.Handled {
		t.Fatal("lamp rub not handled")
	}
	opens := h.findEmitted("xpreward:open")
	if len(opens) != 1 {
		t.Fatalf("xpreward opens = %v", opens)
	}
	request, ok := opens[0].(*xpreward.OpenRequest)
	if !ok || len(request.Skills) != len(idesCombatSkills) {
		t.Fatalf("lamp request = %#v", opens[0])
	}
	before := p.Skills().Experience(game.SkillAttack)
	text := request.OnConfirm(game.SkillAttack, "Attack")
	if text == nil || !strings.Contains(*text, "1,000 Attack experience") ||
		p.Skills().Experience(game.SkillAttack) != before+idesLampXP ||
		idesHeld(p, idesMagicLampItemID) || shieldAttr(p, idesLampUsedAttr) != 1 {
		t.Fatalf("lamp confirm text %v xp %d", text, p.Skills().Experience(game.SkillAttack))
	}
	// Non-combat skill refused.
	if got := q.confirmLamp(p, &idesLampRequest{}, game.SkillCooking, "Cooking"); got != nil {
		t.Fatalf("cooking lamp = %v", *got)
	}
}

func TestIdesCowbellAmuletAndLogin(t *testing.T) {
	h := newHarness(t)
	q := h.rt.ides
	p, session := newTestPlayer("idescowbell")
	p.Inventory().Adds(cowbellAmuletItemID, 1)
	p.Inventory().Adds(airRuneItemID, 20)
	slot := p.Inventory().GetSlotForItemID(cowbellAmuletItemID)
	event := func(option string) *plugins.PluginItemActionEvent {
		return &plugins.PluginItemActionEvent{
			Player: p, ItemID: cowbellAmuletItemID, Option: option, Slot: slot,
		}
	}
	if !q.cowbellRing(event("Ring")) {
		t.Fatal("ring not handled")
	}
	if !q.cowbellCheck(event("Check")) || session.varbitStat[cowbellChargesVarbit] != 0 {
		t.Fatal("check failed")
	}
	// Charge through the entered-amount action.
	if !q.cowbellCharge(event("Charge")) {
		t.Fatal("charge not handled")
	}
	action := p.GetEnteredAmountAction()
	if action == nil || action.Execute == nil {
		t.Fatal("entered amount action missing")
	}
	action.Execute(15)
	ref, ok := cowbellFind(p, event("Check"))
	if !ok || cowbellCharges(ref.item) != 15 || ref.item.ID() != chargedCowbellItemID ||
		p.Inventory().GetAmount(airRuneItemID) != 5 ||
		session.varbitStat[cowbellChargesVarbit] != 15 {
		t.Fatalf("charged ref %+v runes %d", ref, p.Inventory().GetAmount(airRuneItemID))
	}
	// Uncharge pays the runes back.
	if !q.cowbellUncharge(event("Uncharge")) {
		t.Fatal("uncharge not handled")
	}
	ref, _ = cowbellFind(p, event("Check"))
	if cowbellCharges(ref.item) != 0 || ref.item.ID() != cowbellAmuletItemID ||
		p.Inventory().GetAmount(airRuneItemID) != 20 {
		t.Fatalf("uncharged ref %+v runes %d", ref, p.Inventory().GetAmount(airRuneItemID))
	}
	// Login migration: legacy stage 6 -> 10, varbits sent.
	p2, session2 := newTestPlayer("ideslegacy")
	q.quest.SetStage(p2, 6)
	p2.SetAttribute(idesSethTalkedAttr, 1)
	q.handleLogin(&plugins.PlayerLoginEvent{Player: p2})
	if q.quest.GetStage(p2) != idesLegacyStages[6] ||
		shieldAttr(p2, idesStageSchemaAttr) != 1 ||
		session2.varbitStat[sethInformationVarbit] != 1 {
		t.Fatalf("legacy stage %d schema %d", q.quest.GetStage(p2), shieldAttr(p2, idesStageSchemaAttr))
	}
	// Second login does not re-migrate.
	q.quest.SetStage(p2, 6)
	q.handleLogin(&plugins.PlayerLoginEvent{Player: p2})
	if q.quest.GetStage(p2) != 6 {
		t.Fatalf("re-migrated stage %d", q.quest.GetStage(p2))
	}
	_ = definition.DialogueStep{}
}

// Phase 203 gap fix: combat-achievements:reset-best had
// no listener; Brutus' stored best now resets.
func TestIdesResetBrutusBest203(t *testing.T) {
	h := newHarness(t)
	q := h.rt.ides
	p, _ := newTestPlayer("idesreset")
	p.SetAttribute(idesBestAttr, 123)

	other := map[string]any{"player": p, "monster": "Zulrah", "handled": false}
	q.resetBrutusBest(other)
	if other["handled"] != false || attrInt(p.GetAttribute(idesBestAttr)) != 123 {
		t.Fatal("reset answered for another monster")
	}
	req := map[string]any{"player": p, "monster": brutusMonster, "handled": false}
	q.resetBrutusBest(req)
	if req["handled"] != true {
		t.Fatal("reset not handled for Brutus")
	}
	if attrInt(p.GetAttribute(idesBestAttr)) != 0 {
		t.Fatal("Brutus best not cleared")
	}
	// And the personal-best answerer now reports none.
	best := map[string]any{"player": p, "monster": brutusMonster}
	q.answerBrutusBest(best)
	if _, ok := best["best"]; ok {
		t.Fatal("best still answered after reset")
	}
}

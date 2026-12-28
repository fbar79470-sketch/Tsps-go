package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func hodVariant(h *heartOfDarkness, p *game.Player, npcID int) string {
	choice := h.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
	if choice == nil {
		return ""
	}
	return choice.Variant
}

func hodLine(h *heartOfDarkness, p *game.Player, npcID int, text string) {
	event := &game.NpcDialogueLineEvent{Player: p, NPCID: npcID, Text: text,
		Pages: []game.TranscriptPageRef{{Page: hodPage}}}
	h.handleLine(event)
	if event.Before != nil {
		event.Before()
	}
	if event.After != nil {
		event.After()
	}
}

func hodAction(h *heartOfDarkness, p *game.Player, stepID string) *game.NpcDialogueActionEvent {
	event := &game.NpcDialogueActionEvent{Player: p, StepID: stepID,
		Pages: []game.TranscriptPageRef{{Page: hodPage}}}
	h.handleAction(event)
	return event
}

func hodSkills(p *game.Player) {
	p163cSetLevel(p, game.SkillMining, 55)
	p163cSetLevel(p, game.SkillThieving, 48)
	p163cSetLevel(p, game.SkillSlayer, 48)
	p163cSetLevel(p, game.SkillAgility, 46)
}

func TestHeartOfDarknessMainFlow(t *testing.T) {
	h := newP163cHarness(t)
	p, _ := newTestPlayer("hodtest")
	hod := h.hod

	// Requirements: skills alone answer Twilight's
	// Promise; the start also needs it complete.
	request := map[string]any{"player": p, "met": nil}
	hod.answerRequirements(request)
	if met, _ := request["met"].(bool); met {
		t.Fatal("requirements met without skills")
	}
	hodSkills(p)
	hod.answerRequirements(request)
	if met, _ := request["met"].(bool); !met {
		t.Fatal("skill requirements not met")
	}
	hod.handleStartHook(&game.NpcDialogueHookEvent{Player: p, Hook: hodStartHook})
	if hod.stage(p) != 0 {
		t.Fatal("started without Twilight's Promise")
	}
	p163cCompleteStub(h, p, "twilights_promise")
	if got := hodVariant(hod, p, hodItzlaTeomatNPC); got != hodVStart {
		t.Fatalf("start variant = %q", got)
	}
	hod.handleStartHook(&game.NpcDialogueHookEvent{Player: p, Hook: hodStartHook})
	if hod.stage(p) != hodStageStarted {
		t.Fatal("not started")
	}

	// Plan, queen scene begins/ends, gorge, basement, pay.
	hodLine(hod, p, hodItzlaTeomatNPC, hodLinePlan)
	if hod.stage(p) != hodStagePlan {
		t.Fatal("plan stage not set")
	}
	hodLine(hod, p, hodItzlaTeomatNPC, hodLineQueenArrive)
	h.ticks(3)
	if scene := hod.scenes.Get(p); scene == nil || scene.Name != "queen" {
		t.Fatal("queen scene not opened")
	}
	hodAction(hod, p, hodStepQueenEnds)
	h.ticks(4)
	if hod.stage(p) != hodStageQueenLeft {
		t.Fatalf("queen-left stage = %d", hod.stage(p))
	}
	hodLine(hod, p, hodItzlaTeomatNPC, hodLineToGorge)
	hodLine(hod, p, hodBartenderNPC, hodLineBasement)
	if hod.stage(p) != hodStageBasement {
		t.Fatal("basement stage not set")
	}
	cond := &plugins.NpcDialogueConditionEvent{}
	cond.Player, cond.StepID, cond.HasStepID = p, "mIUNoa", true
	cond.Pages = []plugins.NpcDialoguePage{{Page: hodPage}}
	if got := hod.answerCondition(cond); got == nil || !*got {
		t.Fatal("rent-asked condition false")
	}
	// Pay refuses without coins, then takes 30.
	hodAction(hod, p, hodStepPay)
	if hod.stage(p) != hodStageBasement {
		t.Fatal("paid without coins")
	}
	p.Inventory().Adds(hodCoinsItem, 50)
	event := hodAction(hod, p, hodStepPay)
	if hod.stage(p) != hodStagePaid || event.Box == nil ||
		p.Inventory().GetAmount(hodCoinsItem) != 20 {
		t.Fatal("rent not paid")
	}

	// Sleep, reasons, shop, departs, recruits, called.
	hodAction(hod, p, hodStepSleep)
	h.ticks(10)
	if hod.stage(p) != hodStageWoke {
		t.Fatalf("woke stage = %d", hod.stage(p))
	}
	hodLine(hod, p, hodItzlaNPC, hodLineReasons)
	hodLine(hod, p, hodItzlaNPC, hodLineToShop)
	if hod.stage(p) != hodStageToShop {
		t.Fatal("to-shop stage not set")
	}
	if got := hodVariant(hod, p, hodShopkeeperNPC); got != hodVShop {
		t.Fatalf("shop variant = %q", got)
	}
	hodLine(hod, p, hodShopkeeperNPC, hodLineShopAgreed)
	hodAction(hod, p, hodStepDeparts)
	h.ticks(8)
	if hod.stage(p) != hodStageItzlaLeft {
		t.Fatalf("departed stage = %d", hod.stage(p))
	}
	hodLine(hod, p, hodItzlaNPC, hodLineTower)
	for i, line := range hodLineRecruits {
		hodLine(hod, p, hodRecruitNPCs[i], line)
	}
	if hod.stage(p) != hodStageMingled || hod.recruitBits(p) != 0b1111 {
		t.Fatalf("mingled stage=%d bits=%b", hod.stage(p), hod.recruitBits(p))
	}
	hodLine(hod, p, hodJanusNPC, hodLineCalled)
	if hod.stage(p) != hodStageCalled || hod.follower(p) == nil {
		t.Fatal("called stage/follower missing")
	}
	hodLine(hod, p, hodJanusNPC, hodLineTrials)
	if hod.stage(p) != hodStageTrials {
		t.Fatal("trials stage not set")
	}

	// Robes after the trials (stage jumped), initiation
	// gates, thoughts, below.
	hod.quest.SetStage(p, hodStageYielded)
	hodLine(hod, p, hodJanusNPC, hodLineRobes)
	if hod.stage(p) != hodStageRobes {
		t.Fatal("robes stage not set")
	}
	if !hod.openRobesChest(&plugins.ObjectInteractionEvent{Player: p, ObjectID: hodRobesChestLoc}) {
		t.Fatal("robes chest not claimed")
	}
	h.ticks(2)
	hodAction(hod, p, hodStepRobes)
	h.ticks(6)
	if hod.stage(p) != hodStageRobed {
		t.Fatalf("robed stage = %d", hod.stage(p))
	}
	for _, id := range hodRobeItems {
		if !p81Has(p, id, 1) {
			t.Fatalf("robe %d not given", id)
		}
	}
	// Fides refuses without the robes worn.
	if !hod.talkToFides(&plugins.NpcInteractionEvent{Player: p, NpcID: hodFidesNPC}) ||
		h.lastVariant() != hodVNoRobes {
		t.Fatalf("no-robes variant = %q", h.lastVariant())
	}
	hod.quest.SetStage(p, hodStageInitiated)
	hodLine(hod, p, hodItzlaNPC, hodLineThoughts)
	hodLine(hod, p, hodFidesNPC, hodLineBelow)
	if hod.stage(p) != hodStageBelow {
		t.Fatal("below stage not set")
	}

	// Servius completes at banished; rewards land.
	hod.quest.SetStage(p, hodStageBanished)
	if got := hodVariant(hod, p, hodServiusNPC); got != hodVServius {
		t.Fatalf("Servius variant = %q", got)
	}
	hodLine(hod, p, hodServiusNPC, hodLineComplete)
	if !hod.quest.IsComplete(p) || hod.stage(p) != hodStageComplete {
		t.Fatal("not complete")
	}
	if points := attrInt(p.GetAttribute(questPointsAttribute)); points != 2 {
		t.Fatalf("quest points = %d", points)
	}
	for _, skill := range []int{game.SkillMining, game.SkillThieving, game.SkillSlayer, game.SkillAgility} {
		if xp := p.Skills().Experience(skill); xp < 8000 {
			t.Fatalf("skill %d XP = %d", skill, xp)
		}
	}
	journal := strings.Join(hod.buildJournal(p, hod.quest, hod.stage(p), nil), "\n")
	if !strings.Contains(journal, "QUEST COMPLETE!") {
		t.Fatalf("journal = %q", journal)
	}
}

func TestHeartOfDarknessTower(t *testing.T) {
	h := newP163cHarness(t)
	p, _ := newTestPlayer("hodtower")
	hod := h.hod
	hodSkills(p)
	p163cCompleteStub(h, p, "twilights_promise")
	hod.quest.SetStage(p, hodStageTrials)

	// Climb into trial 1.
	if !hod.climbTower(&plugins.ObjectInteractionEvent{Player: p, ObjectID: hodTowerStairs}) {
		t.Fatal("tower stairs not claimed")
	}
	h.ticks(6)
	if hod.stage(p) != hodStageTrial1 || hod.tower.active(p) == nil {
		t.Fatalf("trial1 stage=%d active=%v", hod.stage(p), hod.tower.active(p) != nil)
	}
	if got := hod.tower.selectVariant(p, hodTowerJanusNPC); got != hodTVFirst {
		t.Fatalf("Janus variant = %q", got)
	}

	// Pickpocket the key, unlock the gate, loot chests.
	if !hod.tower.pickpocket(&plugins.NpcInteractionEvent{Player: p, NpcID: hodTowerAscended[0]}) {
		t.Fatal("pickpocket not claimed")
	}
	h.ticks(2)
	if !p81Has(p, hodTowerKeyItem, 1) {
		t.Fatal("key not pickpocketed")
	}
	hod.tower.unlockGate(&plugins.ItemOnObjectEvent{Player: p,
		ItemID: hodTowerKeyItem, ObjectID: hodTowerGateLoc})
	if hod.tower.state(p).gate != 1 || p81Has(p, hodTowerKeyItem, 1) {
		t.Fatal("gate not unlocked")
	}
	if !hod.tower.chest(&plugins.ObjectInteractionEvent{Player: p, ObjectID: hodTowerBookChestLoc}) {
		t.Fatal("book chest not claimed")
	}
	if !p81Has(p, hodTowerBookItem, 1) || !p81Has(p, hodTowerScraps[0], 1) {
		t.Fatal("book/scrap not given")
	}
	// Directions chest lock: wrong code, then right code.
	data := hod.tower.state(p)
	code := 0
	for i, dir := range data.directions {
		code += dir * hodPow4(i)
	}
	hod.tower.chest(&plugins.ObjectInteractionEvent{Player: p, ObjectID: hodTowerDirChestLoc})
	entered := p.GetEnteredAmountAction()
	if entered == nil {
		t.Fatal("no entered-amount action for direction lock")
	}
	entered.Execute(0)
	if hod.tower.state(p).directionsOpen != 0 {
		t.Fatal("direction lock opened on wrong code")
	}
	hod.tower.chest(&plugins.ObjectInteractionEvent{Player: p, ObjectID: hodTowerDirChestLoc})
	p.GetEnteredAmountAction().Execute(code*10 + 4)
	if hod.tower.state(p).directionsOpen != 1 || !p81Has(p, hodTowerScraps[2], 1) {
		t.Fatal("direction lock did not open")
	}
	// Letters chest: pre-open to reach the poem (the
	// wheel code seam is a documented gap).
	hod.tower.change(p, func(s *hodTowerState) { s.lettersOpen = 1 })
	hod.tower.chest(&plugins.ObjectInteractionEvent{Player: p, ObjectID: hodTowerLetterChestLoc})
	if !p81Has(p, hodTowerPoemItem, 1) || !p81Has(p, hodTowerScraps[1], 1) {
		t.Fatal("poem/scrap not given")
	}
	// Read the poem, combine scraps into the note.
	if !hod.tower.read(&plugins.PluginItemActionEvent{Player: p, ItemID: hodTowerPoemItem, Option: "Read"}) {
		t.Fatal("poem read not claimed")
	}
	if hod.tower.state(p).readPoem != 1 {
		t.Fatal("readPoem not set")
	}
	if got := hod.tower.selectVariant(p, hodTowerItzlaNPC); got != hodTVTranslate {
		t.Fatalf("Itzla translate variant = %q", got)
	}
	if !hod.tower.read(&plugins.PluginItemActionEvent{Player: p, ItemID: hodTowerScraps[0], Option: "Read"}) {
		t.Fatal("scrap read not claimed")
	}
	if !p81Has(p, hodTowerNoteItem, 1) {
		t.Fatal("note not combined")
	}

	// Phrase: wrong attempt counted, right one advances.
	data = hod.tower.state(p)
	event := &game.NpcDialogueActionEvent{Player: p, StepID: "hod-phrase",
		Text:  "Chua Chaki Iknil",
		Pages: []game.TranscriptPageRef{{Page: hodPage}}}
	// Ensure the wrong guess really is wrong.
	if data.phrase == [3]int{0, 0, 0} {
		event.Text = "Moki Koma Kemo"
	}
	hod.handleAction(event)
	if hod.tower.state(p).attempts != 1 || hod.stage(p) != hodStageTrial1 {
		t.Fatal("wrong phrase not counted")
	}
	words := []string{hodTowerWords[0][data.phrase[0]], hodTowerWords[1][data.phrase[1]],
		hodTowerWords[2][data.phrase[2]]}
	event.Text = strings.Join(words, " ")
	hod.handleAction(event)
	if hod.stage(p) != hodStagePassphrase {
		t.Fatal("passphrase not accepted")
	}

	// Trial 2: transition, waves via before-death.
	hodLine(hod, p, hodTowerJanusNPC, "Welcome to your next trial. Here, there is one simple goal...")
	h.ticks(6)
	if hod.stage(p) != hodStageTrial2 || hod.tower.active(p) == nil {
		t.Fatalf("trial2 stage=%d", hod.stage(p))
	}
	if p81Has(p, hodTowerNoteItem, 1) || p81Has(p, hodTowerBookItem, 1) {
		t.Fatal("trial items not removed")
	}
	hodLine(hod, p, hodTowerJanusNPC, "Then let the trial commence.")
	h.ticks(8)
	cast := hod.tower.active(p)
	if cast == nil || cast.wave != 0 || len(cast.fighters) == 0 {
		t.Fatal("wave 0 not started")
	}
	// Kill every fighter through before-death until the
	// trial is survived (reinforcements included).
	for guard := 0; guard < 40 && hod.stage(p) == hodStageTrial2; guard++ {
		cast = hod.tower.active(p)
		if cast == nil {
			break
		}
		if len(cast.fighters) == 0 {
			h.ticks(8)
			continue
		}
		for npc := range cast.fighters {
			hod.tower.beforeDeath(&plugins.NpcBeforeDeathEvent{NPC: npc})
			break
		}
	}
	if hod.stage(p) != hodStageSurvived {
		t.Fatalf("survived stage = %d", hod.stage(p))
	}

	// Trial 3: traitor conditions, choose, execution.
	hodLine(hod, p, hodTowerJanusNPC, "Welcome to your third trial. One of you is a traitor.")
	h.ticks(6)
	if hod.stage(p) != hodStageTrial3 {
		t.Fatalf("trial3 stage = %d", hod.stage(p))
	}
	data = hod.tower.state(p)
	for stepID, condition := range hodTraitorConditions {
		index, yes := condition[0].(int), condition[1].(bool)
		got := hod.tower.answerCondition(p, stepID)
		if got == nil || *got != ((data.traitor == index) == yes) {
			t.Fatalf("traitor condition %s wrong", stepID)
		}
	}
	if !hod.tower.choose(&plugins.NpcInteractionEvent{Player: p,
		NpcID: hodTowerAcolytes[data.traitor]}) {
		t.Fatal("choose not claimed")
	}
	if hod.tower.state(p).accused != data.traitor {
		t.Fatal("accused not recorded")
	}
	hodAction(hod, p, "7ZcbBM")
	if hod.stage(p) != hodStageTraitor {
		t.Fatal("execution did not advance")
	}

	// Trial 4: duel, yield, leave.
	hodLine(hod, p, hodTowerJanusNPC, "Ready yourselves! May the best warrior win!")
	cast = hod.tower.active(p)
	if hod.stage(p) != hodStageTrial4 || cast == nil || cast.duel == nil {
		t.Fatal("duel not started")
	}
	hod.tower.beforeDeath(&plugins.NpcBeforeDeathEvent{NPC: cast.duel})
	if hod.stage(p) != hodStageYielded {
		t.Fatal("yield did not advance")
	}
	hodLine(hod, p, hodTowerJanusNPC, "You and your companion will fit in nicely here. Welcome.")
	if hod.tower.active(p) != nil || p.Location() != hodTowerLobby {
		t.Fatalf("leave failed, at %v", p.Location())
	}
}

func TestHeartOfDarknessRuins(t *testing.T) {
	h := newP163cHarness(t)
	p, session := newTestPlayer("hodruins")
	hod := h.hod
	hodSkills(p)
	p163cCompleteStub(h, p, "twilights_promise")
	hod.quest.SetStage(p, hodStageBelow)
	hod.startFollowing(p, nil)

	// Descend: enter advances to ruins.
	if !hod.descendRuins(&plugins.ObjectInteractionEvent{Player: p, ObjectID: hodRuinsStairs}) {
		t.Fatal("ruins stairs not claimed")
	}
	if hod.stage(p) != hodStageRuins || p.Location() != (game.Location{X: 1693, Y: 9633, Z: 2}) {
		t.Fatalf("enter stage=%d at %v", hod.stage(p), p.Location())
	}
	// Barrel pickaxe, then mine the rocks (no mining
	// plugin here, so answer best-pickaxe by hand).
	if !hod.ruins.barrel(&plugins.ObjectInteractionEvent{Player: p, ObjectID: hodRuinsBarrelLoc}) {
		t.Fatal("barrel not claimed")
	}
	if !p81Has(p, hodRuinsPickaxeItem, 1) {
		t.Fatal("pickaxe not taken")
	}
	// The mining answerer is absent in this harness; the
	// rocks refuse without it (fail closed).
	if !hod.ruins.rocks(&plugins.ObjectInteractionEvent{Player: p, ObjectID: hodRuinsRocksLoc}) {
		t.Fatal("rocks not claimed")
	}
	found := false
	for _, message := range session.messages {
		if strings.Contains(message, "need a pickaxe") {
			found = true
		}
	}
	if !found {
		t.Fatal("rocks did not refuse without mining answerer")
	}
	// Jump the stage as the nagua scene would.
	hod.quest.SetStage(p, hodStageChasm)
	hod.ruins.openRuins(p)

	// Levers: all four advance.
	for _, lever := range hodRuinsLevers {
		if !hod.ruins.lever(&plugins.ObjectInteractionEvent{Player: p, ObjectID: lever}) {
			t.Fatal("lever not claimed")
		}
	}
	if hod.stage(p) != hodStageLevers {
		t.Fatal("levers did not advance")
	}
	// Mural reads the order.
	if !hod.ruins.mural(&plugins.ObjectInteractionEvent{Player: p, ObjectID: hodRuinsMurals[0]}) {
		t.Fatal("mural not claimed")
	}

	// Urns give icons (skip the intact/trap urn), statues
	// take them, touches in order open the door.
	data := hod.ruins.state(p)
	for i, urn := range hodRuinsUrns {
		if i == data.intact {
			continue
		}
		hod.ruins.urn(&plugins.ObjectInteractionEvent{Player: p, ObjectID: urn})
		if !p81Has(p, hodRuinsIcons[i], 1) {
			t.Fatalf("icon %d not found", i)
		}
		hod.ruins.itemOnStatue(&plugins.ItemOnObjectEvent{Player: p,
			ItemID: hodRuinsIcons[i], ObjectID: hodRuinsStatues[i]})
	}
	if !hod.ruins.allRepaired(p) {
		t.Fatal("statues not all repaired")
	}
	// Wrong order first: damage + reset, no advance.
	wrong := append([]int{}, data.order[:]...)
	wrong[0], wrong[1] = wrong[1], wrong[0]
	for _, index := range wrong {
		hod.ruins.statue(&plugins.ObjectInteractionEvent{Player: p, ObjectID: hodRuinsStatues[index]})
	}
	if hod.stage(p) != hodStageLevers || len(hod.ruins.state(p).touches) != 0 {
		t.Fatal("wrong order advanced or kept touches")
	}
	for _, index := range data.order {
		hod.ruins.statue(&plugins.ObjectInteractionEvent{Player: p, ObjectID: hodRuinsStatues[index]})
	}
	if hod.stage(p) != hodStageDoorOpen {
		t.Fatalf("door-open stage = %d", hod.stage(p))
	}

	// Frozen door: intro scene, then the fight fails
	// closed without an Amoxliatl answerer.
	if !hod.ruins.frozenDoor(&plugins.ObjectInteractionEvent{Player: p, ObjectID: hodRuinsDoorLoc}) {
		t.Fatal("frozen door not claimed")
	}
	h.ticks(4)
	if hod.stage(p) != hodStageAmoxliatl {
		t.Fatalf("amoxliatl stage = %d", hod.stage(p))
	}
	hodLine(hod, p, hodAmoxliatlActorNPC, "After them? No. You will not be going anywhere...")
	if hod.stage(p) != hodStageFight {
		t.Fatal("fight stage not set")
	}
	if p.Location() != (game.Location{X: 1602, Y: 9631, Z: 0}) {
		t.Fatalf("fail-closed landing = %v", p.Location())
	}
	// Won/defeated events finish the quest leg.
	hod.ruins.won(map[string]any{"player": p})
	if hod.stage(p) != hodStageBanished {
		t.Fatal("won did not advance")
	}
	hod.ruins.defeated(map[string]any{"player": p})
	if p.Location() != (game.Location{X: 1615, Y: 3211, Z: 0}) {
		t.Fatalf("banish landing = %v", p.Location())
	}
}

func TestHeartOfDarknessMigrationAndGates(t *testing.T) {
	h := newP163cHarness(t)
	p, _ := newTestPlayer("hodmig")
	hod := h.hod

	// Old-save stage migration.
	hod.quest.SetStage(p, 32)
	hod.migrate(p)
	if hod.stage(p) != hodStageSurvived {
		t.Fatalf("migrated stage = %d", hod.stage(p))
	}
	hod.migrate(p) // idempotent
	if hod.stage(p) != hodStageSurvived {
		t.Fatal("migration not idempotent")
	}

	// Perilous Moons conditions fail closed (unported).
	cond := &plugins.NpcDialogueConditionEvent{}
	cond.Player, cond.StepID, cond.HasStepID = p, "KHOHrE", true
	cond.Pages = []plugins.NpcDialoguePage{{Page: hodPage}}
	if got := hod.answerCondition(cond); got == nil || !*got {
		t.Fatal("perilous-not-complete condition should be true")
	}
	cond.StepID = "MlylVV"
	if got := hod.answerCondition(cond); got == nil || *got {
		t.Fatal("perilous-complete condition should be false")
	}
	// Off-page conditions are not answered.
	cond.Pages = []plugins.NpcDialoguePage{{Page: "Other"}}
	if hod.answerCondition(cond) != nil {
		t.Fatal("off-page condition answered")
	}
	// Tower stairs refuse early with Janus's variant.
	p2, _ := newTestPlayer("hodgate")
	hod.quest.SetStage(p2, hodStageCalled)
	if !hod.climbTower(&plugins.ObjectInteractionEvent{Player: p2, ObjectID: hodTowerStairs}) ||
		h.lastVariant() != hodVJanusStairs {
		t.Fatalf("early stairs variant = %q", h.lastVariant())
	}
	// Journal before starting names the requirements.
	journal := strings.Join(hod.buildJournal(p2, hod.quest, 0, nil), "\n")
	if !strings.Contains(journal, "Twilight's Promise") {
		t.Fatalf("start journal = %q", journal)
	}
	// Phrase menu builds 64 leaves.
	menu := hod.tower.phraseMenu(0, nil)
	leaves := 0
	var walk func(step definition.DialogueStep)
	walk = func(step definition.DialogueStep) {
		if step.ID == "hod-phrase" {
			leaves++
		}
		for _, option := range step.Options {
			for _, sub := range option.Steps {
				walk(sub)
			}
		}
	}
	walk(menu)
	if leaves != 64 {
		t.Fatalf("phrase leaves = %d", leaves)
	}
}

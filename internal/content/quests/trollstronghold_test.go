package quests

import (
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func tsVariant(q *trollStronghold, p *game.Player, npcID int) string {
	return p81VariantOf(q.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: npcID,
	}))
}

func tsNPC(id, x, y int) *game.NPC {
	npc := game.NewNPC(id, game.Location{X: x, Y: y, Z: 0})
	npc.SetRegistered(true)
	npc.Visible = true
	_ = npc.GetCombat() // bind combatant identity
	return npc
}

func tsCapture(h *harness) *[]*game.StartNamedRequest {
	var reqs []*game.StartNamedRequest
	h.startHandled = func(req *game.StartNamedRequest) {
		reqs = append(reqs, req)
		req.Handled = true
	}
	return &reqs
}

func tsLastVariant(reqs []*game.StartNamedRequest) string {
	if len(reqs) == 0 {
		return ""
	}
	last := reqs[len(reqs)-1]
	return last.VariantPage + "/" + last.Variant
}

// TestTrollStrongholdQuest: gates, Dad's surrender, the
// prison key, both cell keys, freeing the prisoners and
// the Dunstan completion.
func TestTrollStrongholdQuest(t *testing.T) {
	h := newHarness(t)
	q := h.rt.trollStronghold
	if q == nil {
		t.Fatal("Troll Stronghold not registered")
	}
	reqs := tsCapture(h)
	p, sess := newTestPlayer("stronghold")
	_ = p.GetCombat()

	// Gates: 15 Agility first, then Death Plateau.
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 4083, Hook: tsStartHook,
	})
	if q.stage(p) != 0 ||
		!sess.hasMessage("You need an Agility level of at least 15 to start this quest.") {
		t.Fatal("agility gate failed")
	}
	lcSetLevel(p, game.SkillAgility, 15)
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 4083, Hook: tsStartHook,
	})
	if q.stage(p) != 0 ||
		!sess.hasMessage("You must complete Death Plateau to start this quest.") {
		t.Fatal("Death Plateau gate failed")
	}
	if got := tsVariant(q, p, 4083); got !=
		tsPage+"/getting-started-talking-to-denulth" {
		t.Fatalf("Denulth start variant = %s", got)
	}
	h.rt.byKey["death_plateau"].SetStage(p, 80)
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 4083, Hook: tsStartHook,
	})
	if q.stage(p) != tsStageStarted {
		t.Fatalf("stage = %d, want started", q.stage(p))
	}
	if got := tsVariant(q, p, tsTenzingNPC); got !=
		"/getting-started-talking-to-tenzig" {
		t.Fatalf("Tenzing variant = %s", got)
	}
	if got := tsVariant(q, p, tsDunstanNPC); got !=
		"/getting-started-talking-to-dunstan" {
		t.Fatalf("Dunstan variant = %s", got)
	}

	// Dad's challenge, with the missing option patched.
	dad := tsNPC(tsDadNPC, 2905, 3610)
	spectator := tsNPC(4123, 2900, 3620)
	h.rt.npcsFunc = func() []*game.NPC { return []*game.NPC{dad, spectator} }
	p.SetLocation(game.Location{X: 2900, Y: 3610, Z: 0})
	if !q.talkToDad(&plugins.NpcInteractionEvent{
		Player: p, NPC: dad, NpcID: tsDadNPC,
	}) {
		t.Fatal("Dad talk-to not claimed")
	}
	if got := tsLastVariant(*reqs); got != tsPage+"/"+tsDadArenaVariant {
		t.Fatalf("Dad challenge = %s", got)
	}
	patched := (*reqs)[len(*reqs)-1].Select([]definition.DialogueStep{{
		Type: "options",
		Options: []definition.DialogueOptionStep{
			{Text: ""}, {Text: "I accept your challenge!"},
		},
	}})
	if patched[0].Options[0].Text != tsDadMissingOption {
		t.Fatalf("patched option = %q", patched[0].Options[0].Text)
	}
	// Accepting sets Dad on the player a tick later.
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: tsDadNPC, StepID: tsDadAcceptStep,
	})
	h.processTicks(1)
	if dad.GetCombat().Target() != &p.Mobile {
		t.Fatal("Dad did not attack after acceptance")
	}

	// The killing blow is refused: Dad surrenders.
	dad.GetCombat().AddDamage(&p.Mobile, 50)
	dad.SetHitpoints(1)
	beforeDeath := &plugins.NpcBeforeDeathEvent{NPC: dad}
	q.spareDad(beforeDeath)
	if !beforeDeath.PreventDeath || q.stage(p) != tsStageDadKilled {
		t.Fatalf("surrender: prevent=%v stage=%d",
			beforeDeath.PreventDeath, q.stage(p))
	}
	if dad.CurrentHitpoints() != dad.Definition().Hitpoints() {
		t.Fatal("Dad's hitpoints not restored")
	}
	if got := tsLastVariant(*reqs); got != tsPage+"/"+tsDadDefeatedVar {
		t.Fatalf("defeated variant = %s", got)
	}
	// No refight by any route.
	attack := &plugins.NpcAttackOptionEvent{
		Player: p, NPC: dad, NpcID: tsDadNPC,
	}
	q.attackDad(attack)
	if !attack.Handled || !sess.hasMessage(tsDadRefightMsg) {
		t.Fatal("refight attack not refused")
	}
	if !q.talkToDad(&plugins.NpcInteractionEvent{
		Player: p, NPC: dad, NpcID: tsDadNPC,
	}) || !sess.hasMessage(tsDadWontTalkMsg) {
		t.Fatal("post-surrender talk not refused")
	}

	// A Troll general drops the prison key context and
	// advances the stage.
	ctx := &npcdrops.KillContext{}
	q.withholdPrisonKey(&npcdrops.KillContextEvent{
		Player: p, NpcID: 4120, Context: ctx,
	})
	if ctx.HandledItemIDs[tsPrisonKeyItem] {
		t.Fatal("prison key withheld from owed player")
	}
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: 4120})
	if q.stage(p) != tsStagePrisonKey {
		t.Fatalf("stage = %d, want prison key", q.stage(p))
	}
	p.Inventory().Adds(tsPrisonKeyItem, 1)
	ctx = &npcdrops.KillContext{}
	q.withholdPrisonKey(&npcdrops.KillContextEvent{
		Player: p, NpcID: 4121, Context: ctx,
	})
	if !ctx.HandledItemIDs[tsPrisonKeyItem] {
		t.Fatal("second prison key not withheld")
	}

	// Pickpocket Twig (pinned success), kill Berry.
	lcSetLevel(p, game.SkillThieving, 30)
	q.roll256 = func() float64 { return 0 }
	twig := tsNPC(tsTwigAsleepNPC, 2830, 10080)
	if !q.pickpocketTwig(&plugins.NpcInteractionEvent{
		Player: p, NPC: twig, NpcID: tsTwigAsleepNPC,
	}) {
		t.Fatal("pickpocket not claimed")
	}
	attempt := q.guardAttempts[p]
	if attempt == nil || !attempt.success {
		t.Fatal("guard attempt not recorded as success")
	}
	selected := (*reqs)[len(*reqs)-1].Select([]definition.DialogueStep{
		{Type: "condition", ID: tsTwigOutcomes.success, Steps: []definition.DialogueStep{
			{Type: "message", ID: tsGiveTwigKeyStep},
		}},
		{Type: "condition", ID: tsTwigOutcomes.failure, Steps: []definition.DialogueStep{
			{Type: "line", ID: "wake", Text: "Hey!", Presentation: "overhead"},
		}},
	})
	if len(selected) != 1 || selected[0].ID != tsGiveTwigKeyStep {
		t.Fatalf("selected outcome = %+v", selected)
	}
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPC: twig, NPCID: tsTwigAsleepNPC,
		StepID: tsGiveTwigKeyStep,
	})
	if !p83Held(p, tsCellKey1Item, 1) || q.guardAttempts[p] != nil {
		t.Fatal("cell key 1 not granted")
	}
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: tsBerryAsleepNPC})
	if !p83Held(p, tsCellKey2Item, 1) || q.stage(p) != tsStageCellKeys {
		t.Fatalf("cell keys: stage=%d", q.stage(p))
	}

	// Free both prisoners; the doors swing and relock.
	objectsBefore := len(h.objects)
	godricDoor := game.NewGameObject(tsCellDoorGodricObj,
		game.Location{X: 2832, Y: 10085, Z: 0}, 0, 1, nil)
	if !q.unlockCellDoor(&plugins.ObjectInteractionEvent{
		Player: p, Object: godricDoor, ObjectID: tsCellDoorGodricObj,
	}) {
		t.Fatal("Godric cell door not claimed")
	}
	if p83Held(p, tsCellKey1Item, 1) || !q.godricFreed(p) ||
		!sess.hasMessage("You unlock the cell and free Godric.") {
		t.Fatal("Godric not freed")
	}
	if len(h.objects) != objectsBefore+1 || h.objects[objectsBefore].ID() != 3768 ||
		h.objects[objectsBefore].Location().X != 2831 {
		t.Fatalf("open leaf = %+v", h.objects)
	}
	h.processTicks(2)
	if len(h.objects) != objectsBefore+2 || h.objects[objectsBefore+1].ID() != tsCellDoorGodricObj {
		t.Fatalf("relocked leaf = %+v", h.objects)
	}
	eadgarDoor := game.NewGameObject(tsCellDoorEadgarObj,
		game.Location{X: 2832, Y: 10080, Z: 0}, 0, 1, nil)
	if !q.unlockCellDoor(&plugins.ObjectInteractionEvent{
		Player: p, Object: eadgarDoor, ObjectID: tsCellDoorEadgarObj,
	}) {
		t.Fatal("Eadgar cell door not claimed")
	}
	if q.stage(p) != tsStageFreed {
		t.Fatalf("stage = %d, want freed", q.stage(p))
	}
	if got := q.quest.def.VarpValue(tsStageFreed, p); got != tsStageCellKeys {
		t.Fatalf("freed wire varp = %d, want 40", got)
	}
	foundVarbit := false
	for _, send := range sess.varbits {
		if send.id == 0 && send.value == 1 {
			foundVarbit = true
		}
	}
	if !foundVarbit {
		t.Fatal("Eadgar-freed varbit not sent")
	}
	if got := tsVariant(q, p, tsDunstanNPC); got !=
		"/after-freeing-the-prisoners-talking-to-dunstan" {
		t.Fatalf("Dunstan freed variant = %s", got)
	}

	// Completion at Dunstan: QP, Agility XP, law talisman.
	agilityBefore := p.Skills().Experience(game.SkillAgility)
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: tsDunstanNPC, StepID: tsCompleteStep,
	})
	if q.stage(p) != tsStageComplete || !q.quest.IsComplete(p) {
		t.Fatalf("stage = %d, want complete", q.stage(p))
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	if got := p.Skills().Experience(game.SkillAgility) - agilityBefore; got != tsAgilityXP {
		t.Fatalf("agility XP = %d, want %d", got, tsAgilityXP)
	}
	if !p83Held(p, tsLawTalismanItem, 1) {
		t.Fatal("law talisman reward missing")
	}
	journal := q.journal(p, q.quest, q.stage(p), nil)
	if journal[len(journal)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("journal = %v", journal)
	}
	if got := tsVariant(q, p, 4083); got !=
		"Denulth/standard-dialogue-after-completing-troll-stronghold" {
		t.Fatalf("Denulth complete variant = %s", got)
	}
	if got := tsVariant(q, p, tsDunstanNPC); got != "" {
		t.Fatalf("Dunstan complete variant = %s, want own page", got)
	}

	// Post-quest law talisman reclaim for 1,000 coins.
	p.Inventory().Adds(tsCoinsItem, tsLawTalismanPrc)
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: tsDunstanNPC, StepID: tsBuyTalismanStep,
	})
	if p.Inventory().GetAmount(tsLawTalismanItem) != 2 ||
		p.Inventory().GetAmount(tsCoinsItem) != 0 {
		t.Fatal("talisman reclaim failed")
	}
}

// TestTrollStrongholdPickpocket: failure wake, find-
// nothing legs and the Thieving gate.
func TestTrollStrongholdPickpocket(t *testing.T) {
	h := newHarness(t)
	q := h.rt.trollStronghold
	reqs := tsCapture(h)
	p, sess := newTestPlayer("pickpocket")
	_ = p.GetCombat()
	q.quest.SetStage(p, tsStagePrisonKey)
	twig := tsNPC(tsTwigAsleepNPC, 2830, 10080)

	// Under 30 Thieving: refused with the message.
	lcSetLevel(p, game.SkillThieving, 29)
	q.pickpocketTwig(&plugins.NpcInteractionEvent{
		Player: p, NPC: twig, NpcID: tsTwigAsleepNPC,
	})
	if !sess.hasMessage("You need a Thieving level of at least 30 to do this.") {
		t.Fatal("thieving gate message missing")
	}

	// Failure: the wake line transforms Twig and he
	// attacks.
	lcSetLevel(p, game.SkillThieving, 30)
	q.roll256 = func() float64 { return 0.99 }
	q.pickpocketTwig(&plugins.NpcInteractionEvent{
		Player: p, NPC: twig, NpcID: tsTwigAsleepNPC,
	})
	attempt := q.guardAttempts[p]
	if attempt == nil || attempt.success {
		t.Fatal("guard attempt not recorded as failure")
	}
	selected := (*reqs)[len(*reqs)-1].Select([]definition.DialogueStep{
		{Type: "condition", ID: tsTwigOutcomes.success, Steps: []definition.DialogueStep{
			{Type: "message", ID: tsGiveTwigKeyStep},
		}},
		{Type: "condition", ID: tsTwigOutcomes.failure, Steps: []definition.DialogueStep{
			{Type: "line", ID: "wake", Text: "Hey!", Presentation: "overhead"},
		}},
	})
	if len(selected) != 1 || selected[0].ID != "wake" ||
		attempt.failureStep == nil {
		t.Fatalf("selected failure = %+v", selected)
	}
	// The key message cannot pay out on a failure.
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPC: twig, NPCID: tsTwigAsleepNPC,
		StepID: tsGiveTwigKeyStep,
	})
	if p83Held(p, tsCellKey1Item, 1) {
		t.Fatal("key granted on failed pickpocket")
	}
	line := &game.NpcDialogueLineEvent{
		Player: p, NPC: twig, NPCID: tsTwigAsleepNPC,
		Step: *attempt.failureStep,
	}
	q.wakePickpocketGuard(line)
	if line.Before == nil {
		t.Fatal("wake hook not installed")
	}
	line.Before()
	if twig.ContentID() != tsTwigAwakeNPC {
		t.Fatalf("Twig content id = %d, want awake", twig.ContentID())
	}
	if twig.GetCombat().Target() != &p.Mobile {
		t.Fatal("woken Twig did not attack")
	}
	if q.guardAttempts[p] != nil {
		t.Fatal("attempt not cleared after wake")
	}

	// Holding the key (or quest done): find nothing.
	p.Inventory().Adds(tsCellKey1Item, 1)
	q.pickpocketTwig(&plugins.NpcInteractionEvent{
		Player: p, NPC: twig, NpcID: tsTwigAsleepNPC,
	})
	if !sess.hasMessage("You attempt to pick the guard's pocket.") {
		t.Fatal("find-nothing attempt message missing")
	}
	h.processTicks(1)
	if !sess.hasMessage("You pick the guard's pocket but find nothing.") {
		t.Fatal("find-nothing message missing")
	}
	if q.guardAttempts[p] != nil {
		t.Fatal("attempt recorded for find-nothing")
	}

	// Success table endpoints.
	if len(tsGuardSuccessOutOf256) != 52 ||
		tsGuardSuccessOutOf256[0] != 132 ||
		tsGuardSuccessOutOf256[51] != 256 {
		t.Fatal("pickpocket table shape wrong")
	}
}

// TestTrollStrongholdLegs: arena gates, execution,
// entrances, prison doors, prisoners and conditions.
func TestTrollStrongholdLegs(t *testing.T) {
	h := newHarness(t)
	q := h.rt.trollStronghold
	reqs := tsCapture(h)
	p, sess := newTestPlayer("legs")
	_ = p.GetCombat()
	dad := tsNPC(tsDadNPC, 2905, 3610)
	spectator := tsNPC(4124, 2900, 3620)
	h.rt.npcsFunc = func() []*game.NPC { return []*game.NPC{dad, spectator} }

	// Arena entrance schedules the challenge; the north
	// exit is blocked until Dad is defeated.
	q.quest.SetStage(p, tsStageStarted)
	p.SetLocation(game.Location{X: 2896, Y: 3610, Z: 0})
	q.guardArenaGate(&doors.DoorToggleEvent{
		Player: p, ObjectID: 3782,
	})
	p.SetLocation(game.Location{X: 2898, Y: 3610, Z: 0})
	h.processTicks(2)
	if got := tsLastVariant(*reqs); got != tsPage+"/"+tsDadArenaVariant {
		t.Fatalf("arena challenge = %s", got)
	}
	exit := &doors.DoorToggleEvent{Player: p, ObjectID: 3785}
	q.guardArenaGate(exit)
	if !exit.Handled || dad.GetCombat().Target() != &p.Mobile {
		t.Fatal("arena exit not blocked by Dad")
	}

	// "Prepare to die!" kills Dad and turns spectators.
	q.quest.SetStage(p, tsStageDadKilled)
	q.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: tsDadNPC, StepID: tsDadFatalStep,
	})
	if dad.CurrentHitpoints() != 0 ||
		spectator.GetCombat().Target() != &p.Mobile {
		t.Fatal("execution did not kill Dad / rouse spectators")
	}
	beforeDeath := &plugins.NpcBeforeDeathEvent{NPC: dad}
	q.spareDad(beforeDeath)
	if beforeDeath.PreventDeath {
		t.Fatal("execution death was prevented")
	}

	// Entrances and exits teleport to the cache tiles.
	caveSouth := game.NewGameObject(tsCaveEntranceObj,
		game.Location{X: 2905, Y: 3644, Z: 0}, 10, 0, nil)
	q.enterCave(&plugins.ObjectInteractionEvent{
		Player: p, Object: caveSouth, ObjectID: tsCaveEntranceObj,
	})
	if p.Location() != tsCaveSouthInterior {
		t.Fatalf("cave south = %v", p.Location())
	}
	caveExit := game.NewGameObject(tsCaveExitObj,
		game.Location{X: 2907, Y: 10020, Z: 0}, 10, 0, nil)
	q.exitCave(&plugins.ObjectInteractionEvent{
		Player: p, Object: caveExit, ObjectID: tsCaveExitObj,
	})
	if p.Location() != tsCaveNorthSurface {
		t.Fatalf("cave north exit = %v", p.Location())
	}
	q.enterStronghold(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: tsStrongholdObj,
	})
	if p.Location() != tsStrongholdInterior {
		t.Fatalf("stronghold interior = %v", p.Location())
	}
	q.exitStronghold(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 3773,
	})
	if p.Location() != tsStrongholdSurface {
		t.Fatalf("stronghold surface = %v", p.Location())
	}

	// Prison door needs the key once; secret door opens
	// after freeing.
	prisonDoor := game.NewGameObject(tsPrisonDoorObj,
		game.Location{X: 2830, Y: 10070, Z: 0}, 0, 1, nil)
	q.unlockPrisonDoor(&plugins.ObjectInteractionEvent{
		Player: p, Object: prisonDoor, ObjectID: tsPrisonDoorObj,
	})
	if !sess.hasMessage("You need a key to unlock this door.") ||
		q.prisonDoorUnlocked(p) {
		t.Fatal("prison door opened without key")
	}
	p.Inventory().Adds(tsPrisonKeyItem, 1)
	q.unlockPrisonDoor(&plugins.ObjectInteractionEvent{
		Player: p, Object: prisonDoor, ObjectID: tsPrisonDoorObj,
	})
	if !q.prisonDoorUnlocked(p) ||
		!sess.hasMessage("You unlock the door.") ||
		!p83Held(p, tsPrisonKeyItem, 1) {
		t.Fatal("prison door unlock failed (key must be kept)")
	}
	q.enterSecretDoor(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: tsSecretDoorObj,
	})
	if !sess.hasMessage("The door won't open.") {
		t.Fatal("secret door opened before freeing")
	}
	q.quest.SetStage(p, tsStageFreed)
	q.enterSecretDoor(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: tsSecretDoorObj,
	})
	if p.Location() != tsPrisonExitInterior {
		t.Fatalf("secret door interior = %v", p.Location())
	}
	q.leavePrison(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: tsPrisonExitObj,
	})
	if p.Location() != tsSecretDoorSurface {
		t.Fatalf("prison exit surface = %v", p.Location())
	}

	// Wrong cell key and no-key messages; freed cell.
	q.quest.SetStage(p, tsStageCellKeys)
	p.Inventory().Adds(tsCellKey2Item, 1)
	godricDoor := game.NewGameObject(tsCellDoorGodricObj,
		game.Location{X: 2832, Y: 10085, Z: 0}, 0, 1, nil)
	q.unlockCellDoor(&plugins.ObjectInteractionEvent{
		Player: p, Object: godricDoor, ObjectID: tsCellDoorGodricObj,
	})
	if !sess.hasMessage("This key doesn't open this door.") {
		t.Fatal("wrong-key message missing")
	}
	p2, sess2 := newTestPlayer("nokey")
	q.unlockCellDoor(&plugins.ObjectInteractionEvent{
		Player: p2, Object: godricDoor, ObjectID: tsCellDoorGodricObj,
	})
	if !sess2.hasMessage("You need a key to unlock this door.") {
		t.Fatal("no-key message missing")
	}
	p.SetAttribute(tsGodricFreedAttr, true)
	q.unlockCellDoor(&plugins.ObjectInteractionEvent{
		Player: p, Object: godricDoor, ObjectID: tsCellDoorGodricObj,
	})
	if !sess.hasMessage("You have no need to do this.") {
		t.Fatal("already-freed message missing")
	}

	// Prisoners talk from inside their cells only.
	godric := tsNPC(tsGodricNPC, 2830, 10085)
	if !q.talkToPrisoner(&plugins.NpcInteractionEvent{
		Player: p, NPC: godric, NpcID: tsGodricNPC,
	}) {
		t.Fatal("prisoner talk not claimed in cells")
	}
	godric.SetLocation(game.Location{X: 2820, Y: 10050, Z: 0})
	if q.talkToPrisoner(&plugins.NpcInteractionEvent{
		Player: p, NPC: godric, NpcID: tsGodricNPC,
	}) {
		t.Fatal("prisoner talk claimed outside cells")
	}

	// Prose conditions.
	cond := func(npcID int, text string) *bool {
		return q.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{
				Player: p, NpcID: npcID,
			},
			Text: text,
		})
	}
	lcSetLevel(p, game.SkillAgility, 14)
	if got := cond(4083, "Player does not have level 15 Agility"); got == nil || !*got {
		t.Fatal("agility condition wrong")
	}
	if got := cond(4083, "Player slips whilst climbing up the rocks"); got == nil || !*got {
		t.Fatal("slip condition wrong")
	}
	lcSetLevel(p, game.SkillAgility, 15)
	if got := cond(4083, "Player succeeds in climbing up the rocks"); got == nil || !*got {
		t.Fatal("climb condition wrong")
	}
	if got := cond(4083, "Player does not have the climbing boots equipped"); got == nil || !*got {
		t.Fatal("boots condition wrong")
	}
	p.Inventory().Adds(tsCoinsItem, 12)
	if got := cond(tsTenzingNPC, "Player has 12 gp"); got == nil || !*got {
		t.Fatal("12 gp condition wrong")
	}
	if got := cond(tsDunstanNPC, "Player does not have enough coins"); got == nil || !*got {
		t.Fatal("dunstan coins condition wrong")
	}
	if got := cond(tsGodricNPC, "Player opens Godric's cell with cell key 1"); got == nil || !*got {
		t.Fatal("godric cell condition wrong")
	}
	if got := cond(4083, "Player attempts to talk to Dad"); got == nil || !*got {
		t.Fatal("talk to Dad condition wrong")
	}
	if got := cond(4083, "unrelated prose"); got != nil {
		t.Fatal("unrelated condition answered")
	}

	// Shared-speaker arbitration: Death Plateau yields
	// while Troll Stronghold is in progress.
	dp := h.rt.deathPlateau
	if got := dpVariant(dp, p, 4083); got != "" {
		t.Fatalf("Denulth DP variant during Troll = %s, want yield", got)
	}
	if got := dpVariant(dp, p, dpTenzingNPC); got != "" {
		t.Fatalf("Tenzing DP variant during Troll = %s, want yield", got)
	}
}

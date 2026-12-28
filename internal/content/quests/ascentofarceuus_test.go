package quests

// The Ascent of Arceuus tests: requirements gate, variant
// selection, the full playthrough (Andrews, tower souls,
// Tasakaal, tracking trail, device, completion rewards),
// tower doors, memoir page / lost-page reclaim and login
// varbit replay. Client of Kourend registers alongside
// (the parent wires quests.go).

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func aoaFixture(t *testing.T) (*p132Fixture, *ascentOfArceuus) {
	t.Helper()
	var a *ascentOfArceuus
	f := newP132Fixture(t, func(rt *runtime, api *plugins.Api) {
		registerClientOfKourend(rt, api)
		a = registerAscentOfArceuus(rt, api)
	})
	return f, a
}

func aoaLine(a *ascentOfArceuus, p *game.Player, npcID int, text string) {
	a.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: npcID, Text: text})
}

func aoaObject(a *ascentOfArceuus, p *game.Player, objectID, x, y int) *plugins.ObjectInteractionEvent {
	event := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: objectID, ClickType: 1,
		Location: game.Location{X: x, Y: y, Z: 0},
	}
	a.handleObject(event)
	return event
}

func TestAscentOfArceuusGateAndVariants(t *testing.T) {
	f, a := aoaFixture(t)
	if a.quest.Key() != "the_ascent_of_arceuus" || a.quest.Def().QuestPoints != 1 ||
		a.quest.Def().VarbitID != aoaStageVarbit {
		t.Fatalf("def = %+v", a.quest.Def())
	}
	p, _ := newTestPlayer("aoaGate")

	// Neither requirement: Mori's no-requirements branch,
	// start hook refuses.
	if got, ok := p132Condition(a.answerCondition, p, aoaMoriID, "", aoaNoReqConditionID); !ok || !got {
		t.Fatalf("no-req condition = %v,%v, want true,true", got, ok)
	}
	a.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: aoaMoriID, Hook: aoaStartHook})
	p86Stage(t, a.quest, p, 0, "unqualified start")

	// Hunter alone is not enough; Client of Kourend alone
	// is not enough (12 Hunter, not boostable).
	p.Skills().SetMaxLevels(game.SkillHunter, 12, false)
	if a.meetsRequirements(p) {
		t.Fatal("met requirements without Client of Kourend")
	}
	f.rt.questByKey(aoaCoKKey).SetStage(p, cokStageComplete)
	p.Skills().SetMaxLevels(game.SkillHunter, 11, false)
	p.Skills().SetCurrentLevels(game.SkillHunter, 20) // boosted current does not count
	if a.meetsRequirements(p) {
		t.Fatal("met requirements at 11 base Hunter")
	}
	p.Skills().SetMaxLevels(game.SkillHunter, 12, false)
	if got, ok := p132Condition(a.answerCondition, p, aoaMoriID, "", aoaHasReqConditionID); !ok || !got {
		t.Fatalf("has-req condition = %v,%v, want true,true", got, ok)
	}
	if got := p132Variant(a.selectVariant, p, aoaMoriID); got != "a-death-talking-to-mori" {
		t.Fatalf("mori stage 0 = %q", got)
	}
	a.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: aoaMoriID, Hook: aoaStartHook})
	p86Stage(t, a.quest, p, aoaStageStarted, "qualified start")

	variants := []struct {
		stage int
		npcID int
		want  string
	}{
		{aoaStageStarted, aoaMoriID, "a-death-talking-to-mori-talking-to-mori-again"},
		{aoaStageStarted, 11152, "a-death-talking-to-councillor-andrews"},
		{aoaStageAndrews, aoaMoriID, "a-death-returning-to-mori"},
		{aoaStageAndrews, 10926, "a-death-talking-to-councillor-andrews-talking-to-councillor-andrews-again"},
		{aoaStageMoriReturned, aoaTowerMageID, aoaEnterTowerVariant},
		{aoaStageTower, 8507, "a-death-entering-the-tower-of-magic-ghost-busting"},
		{aoaStageSoulsCleared, aoaTowerMageID, "a-death-entering-the-tower-of-magic-post-ghost-bust"},
		{aoaStageSoulsCleared, 10889, "a-death-talking-to-asteros-arceuus"},
		{aoaStageAsteros, 8602, "the-tasakaal-first-encounter"},
		{aoaStageGrave, 8603, "the-tasakaal-first-encounter-talking-to-the-tasakaal-again"},
		{aoaStageSoulFreed, 8604, "the-tasakaal-returning-to-the-tasakaal-after-freeing-the-trapped-soul"},
		{aoaStageDevice, 8602, "the-tasakaal-returning-to-the-tasakaal-after-freeing-the-trapped-soul-talking-to-the-tasakaal-again"},
		{aoaStageDeviceDestroyed, 10889, "finishing-up-talking-to-asteros"},
		{aoaStageDeviceDestroyed, aoaTrobinID, "finishing-up-talking-to-lord-arceuus"},
		{aoaStageComplete, aoaMoriPostID, "standard-dialogue-after-the-ascent-of-arceuus"},
		{aoaStageComplete, aoaKaalXilDarID, "after-the-ascent-of-arceuus"},
		{0, 11152, ""},
		{0, aoaTowerMageID, ""},
		{aoaStageComplete, 11152, ""},
	}
	for _, tc := range variants {
		a.quest.SetStage(p, tc.stage)
		if got := p132Variant(a.selectVariant, p, tc.npcID); got != tc.want {
			t.Fatalf("stage %d npc %d variant = %q, want %q", tc.stage, tc.npcID, got, tc.want)
		}
	}

	// A Kingdom Divided's window owns the Tasakaal at
	// stage >= 12.
	a.quest.SetStage(p, aoaStageDevice)
	p.SetAttribute(stageAttribute(aoaAKDKey), 130)
	if got := p132Variant(a.selectVariant, p, 8602); got != "" {
		t.Fatalf("tasakaal during AKD window = %q, want none", got)
	}
	p.SetAttribute(stageAttribute(aoaAKDKey), aoaAKDStageAccord)
	if got := p132Variant(a.selectVariant, p, 8602); got == "" {
		t.Fatal("tasakaal after AKD accord declined")
	}
	if !p132JournalHas(a.journal(p, a.quest, 0, nil), "Client of Kourend") {
		t.Fatal("stage 0 journal lacks the requirement")
	}
}

func TestAscentOfArceuusPlaythrough(t *testing.T) {
	f, a := aoaFixture(t)
	p, sess := newTestPlayer("aoaPlay")
	f.rt.questByKey(aoaCoKKey).SetStage(p, cokStageComplete)
	p.Skills().SetMaxLevels(game.SkillHunter, 12, false)
	a.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: aoaMoriID, Hook: aoaStartHook})
	p86Stage(t, a.quest, p, aoaStageStarted, "start")

	// Andrews choice, then Mori's line sends us to the tower.
	a.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: 11152, Option: "There's been a death in Arceuus."})
	p86Stage(t, a.quest, p, aoaStageAndrews, "andrews told")
	aoaLine(a, p, aoaMoriID, "He'll be in the Tower of Magic, north west of here.")
	p86Stage(t, a.quest, p, aoaStageMoriReturned, "mori returned")

	// Tower door at stage 3 starts the mage prompt; the
	// enter action moves us in and spawns five souls.
	p.SetLocation(game.Location{X: 1595, Y: 3819, Z: 0})
	aoaObject(a, p, 33570, 1596, 3819)
	if len(f.startRequests) != 1 ||
		f.startRequests[0].Variant != aoaEnterTowerVariant ||
		f.startRequests[0].NPCID != aoaTowerMageID {
		t.Fatalf("door prompt = %+v", f.startRequests)
	}
	enter := &game.NpcDialogueActionEvent{
		Player: p, NPCID: aoaTowerMageID, StepID: aoaEnterTowerActionID}
	a.handleAction(enter)
	if !enter.Handled {
		t.Fatal("enter tower action unhandled")
	}
	p86Stage(t, a.quest, p, aoaStageTower, "entered tower")
	if p.Location() != aoaTowerInterior {
		t.Fatalf("tower landing = %v", p.Location())
	}
	if got := len(a.tracked[p]); got != aoaSoulCount {
		t.Fatalf("tracked souls = %d, want 5", got)
	}
	if sess.varbitStat[aoaStageVarbit] != aoaStageTower {
		t.Fatalf("stage varbit = %d", sess.varbitStat[aoaStageVarbit])
	}

	// Kill the souls; the fifth clears the stage.
	souls := make([]*game.NPC, 0, aoaSoulCount)
	for _, npc := range a.tracked[p] {
		souls = append(souls, npc)
	}
	for i, npc := range souls {
		a.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: npc, NpcID: npc.ID})
		if got := a.soulsKilled(p); got != i+1 {
			t.Fatalf("souls killed = %d, want %d", got, i+1)
		}
	}
	p86Stage(t, a.quest, p, aoaStageSoulsCleared, "souls cleared")
	if len(a.tracked[p]) != 0 {
		t.Fatalf("souls still tracked: %v", a.tracked[p])
	}

	// Asteros sends us to the Tasakaal; their lines give
	// the grave task.
	aoaLine(a, p, 10889,
		"Thank you friend. You'll find Mount Karuulm on the other side of Lovakengj. Please hurry.")
	p86Stage(t, a.quest, p, aoaStageAsteros, "asteros")
	aoaLine(a, p, 8602, "Human.")
	p86Stage(t, a.quest, p, aoaStageTasakaal, "tasakaal talking")
	aoaLine(a, p, 8603, "Free this soul. In return, we will provide our help.")
	p86Stage(t, a.quest, p, aoaStageGrave, "grave task")

	// Grave, then the six trail stops in order (an
	// out-of-order stop does nothing).
	aoaObject(a, p, aoaGraveMultilocID, 1347, 3736)
	p86Stage(t, a.quest, p, aoaStageTracking, "tracking")
	if sess.varbitStat[aoaTrailVarbits[0]] != 1 {
		t.Fatal("first footprint varbit not revealed")
	}
	aoaObject(a, p, aoaTrailStops[2].id, aoaTrailStops[2].x, aoaTrailStops[2].y)
	if got := a.trailProgress(p); got != 0 {
		t.Fatalf("out-of-order trail progress = %d", got)
	}
	for _, stop := range aoaTrailStops {
		aoaObject(a, p, stop.id, stop.x, stop.y)
	}
	p86Stage(t, a.quest, p, aoaStageSoulFound, "soul found")
	if !sess.hasMessage("A trapped soul that was lurking in the plants jumps out and attacks you!") {
		t.Fatalf("soul jump message missing: %v", sess.messages)
	}
	trapped := a.tracked[p]["trapped"]
	if trapped == nil || trapped.ID != aoaTrappedSoulID {
		t.Fatalf("trapped soul not spawned: %v", a.tracked[p])
	}
	a.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: trapped, NpcID: aoaTrappedSoulID})
	p86Stage(t, a.quest, p, aoaStageSoulFreed, "soul freed")

	// The Tasakaal reveal the device at a random rock.
	aoaLine(a, p, 8604, "Find it. Destroy it.")
	p86Stage(t, a.quest, p, aoaStageDevice, "device revealed")
	device := a.deviceLocation(p)
	if sess.varbitStat[aoaDeviceVarbit] != device {
		t.Fatalf("device varbit = %d, want %d", sess.varbitStat[aoaDeviceVarbit], device)
	}
	wrong := aoaDeviceRockTiles[(device+1)%len(aoaDeviceRockTiles)]
	aoaObject(a, p, 34626, wrong.X, wrong.Y)
	if !sess.hasMessage("You inspect the rocks but find nothing unusual.") {
		t.Fatal("wrong rock message missing")
	}
	target := aoaDeviceRockTiles[device]
	aoaObject(a, p, 34627, target.X, target.Y)
	last := f.startRequests[len(f.startRequests)-1]
	if last.Variant != "the-tasakaal-smashing-the-device" || last.NPCID != aoaKaalXilDarID {
		t.Fatalf("smash transcript = %+v", last)
	}
	smash := &game.NpcDialogueActionEvent{
		Player: p, NPCID: aoaKaalXilDarID, StepID: aoaDeviceSmashMsgID, Kind: "message"}
	a.handleAction(smash)
	if smash.Handled {
		t.Fatal("smash message must stay unhandled so it plays")
	}
	p86Stage(t, a.quest, p, aoaStageDeviceDestroyed, "device smashed")
	if a.tracked[p]["trobin"] == nil {
		t.Fatal("Lord Trobin not spawned at stage 13")
	}

	// Completion: page, coins, XP, QP, trail varbits clear.
	hunterBefore := p.Skills().Experience(game.SkillHunter)
	rcBefore := p.Skills().Experience(game.SkillRunecrafting)
	complete := &game.NpcDialogueActionEvent{
		Player: p, NPCID: aoaTrobinID, StepID: aoaCompleteActionID}
	a.handleAction(complete)
	if !complete.Handled || !a.quest.IsComplete(p) {
		t.Fatal("quest not completed by Trobin action")
	}
	if !p81Has(p, aoaDarkDispositID, 1) {
		t.Fatal("A Dark Disposition not rewarded")
	}
	if got := p.Inventory().GetAmount(aoaCoinsID); got != 2000 {
		t.Fatalf("coins = %d, want 2000", got)
	}
	if got := p.Skills().Experience(game.SkillHunter) - hunterBefore; got != 1500 {
		t.Fatalf("hunter xp = %d, want 1500", got)
	}
	if got := p.Skills().Experience(game.SkillRunecrafting) - rcBefore; got != 500 {
		t.Fatalf("runecraft xp = %d, want 500", got)
	}
	if got := attrInt(p.GetAttribute(questPointsAttribute)); got != 1 {
		t.Fatalf("quest points = %d, want 1", got)
	}
	for _, varbit := range aoaTrailVarbits {
		if sess.varbitStat[varbit] != 0 {
			t.Fatalf("trail varbit %d not cleared at completion", varbit)
		}
	}
	lines := a.journal(p, a.quest, aoaStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal tail = %v", lines)
	}
}

func TestAscentOfArceuusDoorsMemoirAndLogin(t *testing.T) {
	_, a := aoaFixture(t)
	p, sess := newTestPlayer("aoaDoors")

	// Doors refuse before stage 3 and pass through from
	// stage 4.
	p.SetLocation(game.Location{X: 1595, Y: 3819, Z: 0})
	aoaObject(a, p, 33572, 1596, 3819)
	if !sess.hasMessage("The Tower of Magic is off limits.") {
		t.Fatal("early door refusal missing")
	}
	a.quest.SetStage(p, aoaStageTower)
	aoaObject(a, p, 33570, 1596, 3819)
	if p.Location().X != 1597 || p.Location().Y != 3819 {
		t.Fatalf("step-through landing = %v", p.Location())
	}

	// Login replay: trail footprints and device rock.
	a.quest.SetStage(p, aoaStageTracking)
	p.SetAttribute(aoaTrailAttr, 2)
	a.handleLogin(&plugins.PlayerLoginEvent{Player: p})
	for index, varbit := range aoaTrailVarbits {
		want := 0
		if index < 3 {
			want = 1
		}
		if sess.varbitStat[varbit] != want {
			t.Fatalf("login trail varbit %d = %d, want %d", varbit, sess.varbitStat[varbit], want)
		}
	}
	a.quest.SetStage(p, aoaStageDevice)
	p.SetAttribute(aoaDeviceAttr, 3)
	a.handleBootstrap(p)
	if sess.varbitStat[aoaDeviceVarbit] != 3 {
		t.Fatalf("bootstrap device varbit = %d, want 3", sess.varbitStat[aoaDeviceVarbit])
	}
	// Zone enter re-syncs the tower souls mid-fight.
	a.quest.SetStage(p, aoaStageTower)
	p.SetAttribute(aoaSoulsAttr, 2)
	a.handleZoneEnter(&plugins.ZoneEvent{Player: p})
	if got := len(a.tracked[p]); got != 3 {
		t.Fatalf("resumed souls = %d, want 3 (2 already killed)", got)
	}
	a.handleLogout(&plugins.PlayerLogoutEvent{Player: p})
	if len(a.tracked[p]) != 0 {
		t.Fatal("logout did not clear tracked NPCs")
	}

	// Memoir page: use on memoirs records varbit 7917 and
	// is a one-off.
	a.quest.SetStage(p, aoaStageComplete)
	p81Give(p, aoaDarkDispositID, 1)
	p81Give(p, aoaMemoirsID, 1)
	use := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: aoaDarkDispositID, UsedWithItemID: aoaMemoirsID}
	a.handleItemOnItem(use)
	if !use.Handled || p81Has(p, aoaDarkDispositID, 1) ||
		sess.varbitStat[aoaMemoirArcVarbit] != 1 {
		t.Fatal("page not added to memoirs")
	}
	if !sess.hasMessage("You add an entry to Kharedst's Memoirs.") {
		t.Fatal("memoir message missing")
	}
	// Once added, Trobin offers no replacement.
	if got := p132Variant(a.selectVariant, p, aoaTrobinID); got != "" {
		t.Fatalf("trobin after memoir page = %q, want none", got)
	}

	// Lost page before adding: Trobin replaces it.
	p2, _ := newTestPlayer("aoaLostPage")
	a.quest.SetStage(p2, aoaStageComplete)
	p81Give(p2, aoaMemoirsID, 1)
	if got := p132Variant(a.selectVariant, p2, aoaTrobinID); got != aoaLostPageVariant {
		t.Fatalf("lost-page variant = %q", got)
	}
	aoaLine(a, p2, aoaTrobinID, aoaLostPageGiftLine)
	if !p81Has(p2, aoaDarkDispositID, 1) {
		t.Fatal("lost page not replaced")
	}
	// A page in the bank is not lost.
	p3, _ := newTestPlayer("aoaBankedPage")
	a.quest.SetStage(p3, aoaStageComplete)
	p81Give(p3, aoaMemoirsID, 1)
	p3.Bank(0).Adds(aoaDarkDispositID, 1)
	if got := p132Variant(a.selectVariant, p3, aoaTrobinID); got != "" {
		t.Fatalf("banked-page trobin variant = %q, want none", got)
	}
	// Non-quest Trobin action ends the chat.
	end := &game.NpcDialogueActionEvent{
		Player: p3, NPCID: aoaTrobinID, StepID: aoaNonQuestActionID}
	a.handleAction(end)
	if !end.Handled || !end.End {
		t.Fatal("non-quest action did not end dialogue")
	}
}

package quests

// Sins of the Father tests: registered directly with
// prerequisite stubs (registration is wired by the
// coordinator in quests.go).

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type sotfEnv struct {
	rt      *runtime
	hub     *plugins.Hub
	quest   *sinsOfTheFather
	starts  []*game.StartNamedRequest
	xpOpens []*xpreward.OpenRequest
}

func newSotfEnv(t *testing.T) *sotfEnv {
	t.Helper()
	env := &sotfEnv{rt: newRuntime()}
	plugin := plugins.Plugin{
		Name: "SinsOfTheFatherTest",
		Register: func(api *plugins.Api) {
			env.rt.api = api
			env.rt.emit = api.EmitCustomEvent
			env.rt.registerWidgets(api)
			for _, key := range []string{"vampyre_slayer", "taste_of_hope"} {
				env.rt.registerQuest(api, QuestDef{
					Key: key, Name: key,
					StartedValue: intPtr(1), CompletionValue: intPtr(10),
				})
			}
			env.quest = registerSinsOfTheFather(env.rt, api)
			api.OnCustomEvent("xpreward:open", func(payload any) {
				if req, ok := payload.(*xpreward.OpenRequest); ok {
					env.xpOpens = append(env.xpOpens, req)
				}
			})
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					env.starts = append(env.starts, req)
					req.Handled = true
				}
			})
		},
	}
	env.hub = plugins.NewHub([]plugins.Plugin{plugin},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	env.hub.SetTaskManager(game.NewTaskManager())
	env.hub.SetMultiChatboxPrompt(game.NewMultiChatboxPrompt(nil))
	env.hub.Load()
	return env
}

// sotfReadyPlayer meets every requirement at exactly the
// required levels (unboosted maxima).
func sotfReadyPlayer(env *sotfEnv, name string) (*game.Player, *fakeSession) {
	p, session := newTestPlayer(name)
	for _, key := range []string{"vampyre_slayer", "taste_of_hope"} {
		env.rt.questByKey(key).SetStage(p, 10)
	}
	for _, req := range sotfRequiredSkills {
		p.Skills().SetLevel(req.skill, req.level)
	}
	p.SetLocation(sotfVeliafSlepe)
	// Axe detection matches on the item name.
	p.SetItemDefinitions(p85NamedDefs{names: map[int]string{
		sotfItemBronzeAxe: "Bronze axe",
	}})
	return p, session
}

func sotfAction(q *sinsOfTheFather, p *game.Player, stepID string) {
	q.handleAction(&game.NpcDialogueActionEvent{Player: p, StepID: stepID})
}

func sotfTalk(handler func(*plugins.NpcInteractionEvent) bool, p *game.Player, npcID int) bool {
	return handler(&plugins.NpcInteractionEvent{Player: p, NpcID: npcID})
}

func TestSinsOfTheFatherRegistration(t *testing.T) {
	env := newSotfEnv(t)
	def := env.quest.quest.Def()
	if def.Key != "sins_of_the_father" || def.Name != "Sins of the Father" ||
		def.VarpID != 2712 || def.VarbitID != 7255 || def.QuestPoints != 2 {
		t.Fatalf("def = %+v", def)
	}
	if *def.StartedValue != sotfStageStarted || *def.CompletionValue != sotfStageComplete {
		t.Fatalf("started/completion = %d/%d", *def.StartedValue, *def.CompletionValue)
	}
	if *def.RewardItemID != sotfItemTome || *def.ScrollItemID != sotfItemBlisterFlail {
		t.Fatalf("reward/scroll = %d/%d", *def.RewardItemID, *def.ScrollItemID)
	}
	if !strings.Contains(strings.Join(def.OtherRewards, " "), "Darkmeyer teleport via Drakan's medallion") {
		t.Fatalf("otherRewards = %v", def.OtherRewards)
	}
	p, _ := newTestPlayer("sotfreg")
	journal := def.BuildJournal(p, env.quest.quest, 0, nil)
	if len(journal) == 0 || !strings.Contains(strings.Join(journal, " "), "Veliaf Hurtz") {
		t.Fatalf("journal = %v", journal)
	}
	journal = def.BuildJournal(p, env.quest.quest, sotfStageComplete, nil)
	if !strings.Contains(strings.Join(journal, " "), "QUEST COMPLETE") {
		t.Fatalf("complete journal = %v", journal)
	}
	// Convincing journal names who has agreed so far.
	env.quest.setBit(p, sotfBitKael)
	journal = def.BuildJournal(p, env.quest.quest, sotfStageConvincing, nil)
	if !strings.Contains(strings.Join(journal, " "), "Agreed: Kael.") {
		t.Fatalf("convincing journal = %v", journal)
	}
}

func TestSinsOfTheFatherStartGating(t *testing.T) {
	env := newSotfEnv(t)
	q := env.quest

	// Nothing met: the start hook refuses and names the gaps.
	p, session := newTestPlayer("sotfgate")
	p.SetLocation(sotfVeliafSlepe)
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: sotfVeliafID, Hook: sotfStartHook})
	if q.stage(p) != sotfStageUnstarted {
		t.Fatalf("stage = %d, want unstarted", q.stage(p))
	}
	for _, want := range []string{
		"You must have completed Vampyre Slayer to start this quest.",
		"You must have completed A Taste of Hope to start this quest.",
		"You need 62 Woodcutting to start this quest.",
		"You need 49 Magic to start this quest.",
	} {
		if !session.hasMessage(want) {
			t.Fatalf("missing %q in %v", want, session.messages)
		}
	}
	// The prose conditions agree.
	if got := q.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p}, StepID: "7D8z_N"}); got == nil || !*got {
		t.Fatal("requirements-missing condition not true")
	}

	// One level short still refuses.
	p2, session2 := sotfReadyPlayer(env, "sotfgate2")
	p2.Skills().SetLevel(game.SkillWoodcutting, 61)
	if q.meetsRequirements(p2) {
		t.Fatal("61 Woodcutting met requirements")
	}
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p2, NPCID: sotfVeliafID, Hook: sotfStartHook})
	if q.stage(p2) != sotfStageUnstarted ||
		!session2.hasMessage("You need 62 Woodcutting to start this quest.") {
		t.Fatalf("stage = %d messages = %v", q.stage(p2), session2.messages)
	}

	// Exact requirements start via the hook; a second hook
	// does not regress or re-start.
	p3, _ := sotfReadyPlayer(env, "sotfgate3")
	if !q.meetsRequirements(p3) {
		t.Fatal("exact requirements not met")
	}
	if got := q.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p3}, StepID: "S4umqc"}); got == nil || !*got {
		t.Fatal("requirements-met condition not true")
	}
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p3, NPCID: sotfVeliafID, Hook: sotfStartHook})
	if q.stage(p3) != sotfStageStarted || !q.quest.IsStarted(p3) {
		t.Fatalf("stage = %d, want started", q.stage(p3))
	}
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p3, NPCID: sotfVeliafID, Hook: sotfStartHook})
	if q.stage(p3) != sotfStageStarted {
		t.Fatalf("stage regressed to %d", q.stage(p3))
	}

	// The transcript "Yes." choice is the other start seam,
	// gated on standing near Veliaf in Slepe.
	p4, _ := sotfReadyPlayer(env, "sotfgate4")
	p4.SetLocation(game.Location{X: 2952, Y: 3451, Z: 0})
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p4, NPCID: sotfVeliafID, Option: "Yes."})
	if q.stage(p4) != sotfStageUnstarted {
		t.Fatalf("far choice started quest, stage = %d", q.stage(p4))
	}
	if sotfTalk(q.talkVeliaf, p4, sotfVeliafID) {
		t.Fatal("far Veliaf talk handled")
	}
	p4.SetLocation(sotfVeliafSlepe)
	if !sotfTalk(q.talkVeliaf, p4, sotfVeliafID) {
		t.Fatal("near Veliaf talk not handled")
	}
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p4, NPCID: sotfVeliafID, Option: "Yes."})
	if q.stage(p4) != sotfStageStarted {
		t.Fatalf("choice stage = %d, want started", q.stage(p4))
	}
}

func TestSinsOfTheFatherProgressionAndCompletion(t *testing.T) {
	env := newSotfEnv(t)
	q := env.quest
	p, session := sotfReadyPlayer(env, "sotfplay")
	wantStage := func(want int, step string) {
		t.Helper()
		if q.stage(p) != want {
			t.Fatalf("after %s stage = %d, want %d", step, q.stage(p), want)
		}
	}

	// Slepe investigation: start, Hameln, follow Carl, Kroy.
	q.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: sotfVeliafID, Hook: sotfStartHook})
	wantStage(sotfStageStarted, "start hook")
	sotfTalk(q.talkHameln, p, sotfHamelnID)
	wantStage(sotfStageHameln, "Hameln")
	sotfAction(q, p, "bsrbMj")
	wantStage(sotfStageFollowing, "follow Carl")
	sotfAction(q, p, "5Nx48P")
	wantStage(sotfStageKroyFight, "Kroy attacks")
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: sotfKroyID})
	wantStage(sotfStageKroyDead, "Kroy death")
	if !session.hasMessage("You should destroy the two lab tables.") {
		t.Fatalf("messages = %v", session.messages)
	}
	for _, tile := range sotfKroyTables {
		if !q.destroyLabTable(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: sotfObjLabTable, Location: tile}) {
			t.Fatal("lab table not handled")
		}
	}
	wantStage(sotfStageLabDestroyed, "lab tables")

	// Paterdomus, meeting, Ivan escort, boathouse, graveyard.
	sotfTalk(q.talkVeliaf, p, sotfVeliafID)
	wantStage(sotfStageVeliafReport, "report to Veliaf")
	sotfTalk(q.talkVeliaf, p, sotfVeliafID)
	wantStage(sotfStagePaterdomus, "Paterdomus")
	sotfAction(q, p, "uRyt8i")
	wantStage(sotfStageMeeting, "meeting watched")
	sotfAction(q, p, "_popnC")
	wantStage(sotfStageEscort, "escort Ivan")
	sotfAction(q, p, "uD7Qcw")
	wantStage(sotfStageEscortDone, "Ivan delivered")
	sotfTalk(q.talkVeliaf, p, sotfVeliafID)
	wantStage(sotfStageBoathouse, "boathouse")
	p.SetLocation(sotfBurghLanding)
	if !q.handleBoat(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: sotfObjBoat, Location: sotfBurghDocks}) {
		t.Fatal("boat not handled")
	}
	wantStage(sotfStageGraveyard, "boat to graveyard")
	sotfTalk(q.talkVeliaf, p, sotfVeliafID)
	wantStage(sotfStageMuseumTalk, "graveyard meeting")

	// Mausoleum lock: briefing, then solve the puzzle grid.
	sotfTalk(q.talkVanescula, p, sotfVanesculaID)
	wantStage(sotfStagePuzzleReady, "mausoleum briefing")
	p.SetLocation(sotfMausDoorTile)
	if !q.unlockMausoleum(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: sotfObjMausDoorUnlk, Location: sotfMausDoorTile}) {
		t.Fatal("mausoleum unlock not handled")
	}
	puzzle := q.tombPuzzleFor(p)
	puzzle.rowSums = [5]int{1, 0, 0, 0, 0}
	puzzle.colSums = [5]int{1, 0, 0, 0, 0}
	puzzle.marked, puzzle.flagged = 0, 0
	if !q.handlePuzzleButton(&plugins.InterfaceActionClickEvent{Player: p, Slot: 0}) {
		t.Fatal("puzzle button not handled")
	}
	wantStage(sotfStagePuzzleDone, "puzzle solved")
	// The scene line advances to convincing.
	line := &game.NpcDialogueLineEvent{
		Player: p, NPCID: sotfSafalaanID,
		Step: definition.DialogueStep{Speaker: "Safalaan Hallow"},
		Text: "Both of you leave.",
	}
	q.mausoleumLine(line)
	if line.Before == nil {
		t.Fatal("mausoleum line set no Before hook")
	}
	line.Before()
	wantStage(sotfStageConvincing, "mausoleum scene")

	// Convince the Myreque (Polmafi needs Radigad first).
	sotfTalk(q.talkPolmafi, p, sotfPolmafiID)
	if q.hasBit(p, sotfBitPolmafi) {
		t.Fatal("Polmafi convinced before Radigad")
	}
	sotfTalk(q.talkVertida, p, sotfVertidaID)
	sotfTalk(q.talkKael, p, sotfKaelID)
	sotfTalk(q.talkRadigad, p, sotfRadigadID)
	sotfTalk(q.talkPolmafi, p, sotfPolmafiID)
	sotfTalk(q.talkIvan, p, sotfIvanID)
	if !q.allConvinced(p) {
		t.Fatalf("bits = %b, want all convinced", q.bits(p))
	}
	sotfTalk(q.talkVeliaf, p, sotfVeliafID)
	wantStage(sotfStageConvinced, "all convinced")

	// Laboratory: bloodveld, Haemalchemy volume 2.
	sotfTalk(q.talkVanescula, p, sotfVanesculaID)
	wantStage(sotfStageLabPlan, "lab plan")
	sotfAction(q, p, "WV-HwC")
	wantStage(sotfStageBloodveld, "bloodveld attacks")
	sotfTalk(q.talkSafalaan, p, sotfSafalaanID)
	wantStage(sotfStageBloodveldTk, "Safalaan after bloodveld")
	if !q.searchLabShelf(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: sotfObjLabShelf}) {
		t.Fatal("lab shelf not handled")
	}
	wantStage(sotfStageLabBook, "book found")
	if !sotfHeld(p, sotfItemHaemalchemy, 1) {
		t.Fatal("haemalchemy book not given")
	}
	sotfTalk(q.talkSafalaan, p, sotfSafalaanID)
	wantStage(sotfStageLabDone, "book given")

	// Disguise chain and Damien.
	sotfTalk(q.talkVanescula, p, sotfVanesculaID)
	wantStage(sotfStageDisguiseBrf, "disguise briefing")
	for _, id := range sotfVyrewatchIDs {
		p81Give(p, id, 1)
	}
	sotfAction(q, p, "DW1fI1")
	wantStage(sotfStageDisguiseGiv, "disguise to Polmafi")
	if !sotfHasVyreNoble(p) {
		t.Fatal("noble disguise not received")
	}
	sotfAction(q, p, "YuGfYA")
	wantStage(sotfStageDisguiseMade, "disguise made")
	sotfTalk(q.talkVanescula, p, sotfVanesculaID)
	wantStage(sotfStageDisguiseRdy, "disguise ready")
	sotfAction(q, p, "OieoC2")
	wantStage(sotfStageDamienReady, "confront Damien")
	sotfAction(q, p, "oKCkn5")
	wantStage(sotfStageDamienFight, "Damien attacks")
	q.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NpcID: sotfDamienID})
	sotfAction(q, p, "3dLkuB")
	wantStage(sotfStageDamienDone, "disguise scented")
	if !sotfAllHeld(p, sotfNobleScented) {
		t.Fatal("scented disguise not held")
	}

	// Darkmeyer: Desmodus, Mordan, prison, Arboretum.
	sotfTalk(q.talkVeliaf, p, sotfVeliafID)
	wantStage(sotfStageDarkmeyerPln, "Darkmeyer plan")
	sotfTalk(q.talkVanescula, p, sotfVanesculaID)
	wantStage(sotfStageDarkmeyer, "enter Darkmeyer")
	sotfTalk(q.talkDesmodus, p, sotfDesmodusID)
	wantStage(sotfStageMordan, "Desmodus task")
	sotfTalk(q.talkMordan, p, sotfMordanID)
	wantStage(sotfStagePrison, "prison")
	sotfTalk(q.talkMaria, p, sotfMariaID)
	wantStage(sotfStageSlavesDone, "slaves handled")
	sotfTalk(q.talkDesmodus, p, sotfDesmodusID)
	wantStage(sotfStageArboretum, "Arboretum open")

	// Valves set to the required flow, chop eight logs.
	q.setField(p, sotfGallonsShift, 6, 18)
	q.setField(p, sotfValveNShift, 3, 2)
	q.setField(p, sotfValveSShift, 3, 1)
	if q.waterTotal(p) != q.requiredGallons(p) {
		t.Fatalf("water = %d, required = %d", q.waterTotal(p), q.requiredGallons(p))
	}
	p81Give(p, sotfItemBronzeAxe, 1)
	for i := 0; i < 8; i++ {
		if !q.chopBlisterwood(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: sotfObjBlisterTree}) {
			t.Fatal("blisterwood chop not handled")
		}
	}
	wantStage(sotfStageLogs, "eight logs")
	if sotfLogCount(p) != 8 {
		t.Fatalf("logs = %d, want 8", sotfLogCount(p))
	}
	sotfTalk(q.talkVanescula, p, sotfVanesculaID)
	wantStage(sotfStageLogsGiven, "logs delivered")
	sotfAction(q, p, "sM_w-r")
	wantStage(sotfStageVertidaLogs, "seven logs to Vertida")
	if sotfLogCount(p) != 1 {
		t.Fatalf("logs = %d, want 1", sotfLogCount(p))
	}

	// Craft the blisterwood flail.
	p81Give(p, sotfItemRubySickle, 1)
	p81Give(p, sotfItemCosmic, 1)
	p81Give(p, sotfItemFireRune, 5)
	p81Give(p, sotfItemKnife, 1)
	p81Give(p, sotfItemIvandisFlail, 1)
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: sotfItemCosmic, UsedWithItemID: sotfItemRubySickle})
	if !sotfHeld(p, sotfItemEnchRuby, 1) {
		t.Fatal("ruby sickle not enchanted")
	}
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: sotfItemLogs, UsedWithItemID: sotfItemEnchRuby})
	if !sotfHeld(p, sotfItemBlisterSick, 1) {
		t.Fatal("blisterwood sickle not carved")
	}
	q.handleItemOnItem(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: sotfItemBlisterSick, UsedWithItemID: sotfItemIvandisFlail})
	wantStage(sotfStageFlail, "flail made")
	if !sotfHasBlisterFlail(p) || !sotfHeld(p, sotfItemEnchEmerald, 1) {
		t.Fatal("blisterwood flail / enchanted emerald sickle not held")
	}

	// Finale: Safalaan returns, Castle Drakan, Vanstrom, done.
	sotfTalk(q.talkVeliaf, p, sotfVeliafID)
	wantStage(sotfStageSafalaanWalk, "Safalaan returns")
	sotfAction(q, p, "JaZXc6")
	wantStage(sotfStageReady, "ready")
	q.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: sotfVanesculaID, Option: "I'm ready."})
	wantStage(sotfStageCastle, "Castle Drakan")
	sotfAction(q, p, "I_cLuQ")
	wantStage(sotfStageVanstromDead, "Vanstrom dead")
	sotfAction(q, p, "epguG1")
	wantStage(sotfStageComplete, "quest complete")
	if !q.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := p81Attr(p, questPointsAttribute); got != 2 {
		t.Fatalf("quest points = %d, want 2", got)
	}
	if !sotfHeld(p, sotfItemTome, 1) {
		t.Fatal("Tome of Experience not awarded")
	}
	if got := p81Attr(p, sotfAttrTome); got != 0 {
		t.Fatalf("tome chapters used = %d, want 0", got)
	}
	// Completing again pays nothing twice.
	sotfAction(q, p, "epguG1")
	if got := p81Attr(p, questPointsAttribute); got != 2 {
		t.Fatalf("quest points after repeat = %d, want 2", got)
	}
}

func TestSinsOfTheFatherTomeAndMedallion(t *testing.T) {
	env := newSotfEnv(t)
	q := env.quest
	p, session := sotfReadyPlayer(env, "sotftome")

	// Medallion destination is fail-closed before completion;
	// the catalogue always describes the landing.
	request := map[string]any{"player": p, "destinations": []any{}}
	q.medallionDestination(request)
	if len(request["destinations"].([]any)) != 0 {
		t.Fatalf("destinations before completion = %v", request["destinations"])
	}
	catalogue := map[string]any{"destinations": []any{}}
	q.medallionCatalogue(catalogue)
	if len(catalogue["destinations"].([]any)) != 1 {
		t.Fatalf("catalogue = %v", catalogue["destinations"])
	}

	// Tome does nothing before completion.
	p81Give(p, sotfItemTome, 1)
	slot := sotfItemSlot(p, sotfItemTome)
	if q.readTome(&plugins.PluginItemActionEvent{
		Player: p, ItemID: sotfItemTome, Slot: slot, Option: "Read"}) {
		t.Fatal("tome read handled before completion")
	}
	p.Inventory().DeleteNumber(sotfItemTome, 1)

	q.quest.SetStage(p, sotfStageVanstromDead)
	sotfAction(q, p, "epguG1")
	if !q.quest.IsComplete(p) || !sotfHeld(p, sotfItemTome, 1) {
		t.Fatal("completion did not award the tome")
	}

	// After completion Darkmeyer joins the destinations.
	request = map[string]any{"player": p, "destinations": []any{}}
	q.medallionDestination(request)
	destinations := request["destinations"].([]any)
	if len(destinations) != 1 {
		t.Fatalf("destinations after completion = %v", destinations)
	}
	entry := destinations[0].(map[string]any)
	if entry["label"] != "Darkmeyer" || entry["tile"] != sotfMedallionTile {
		t.Fatalf("destination = %v", entry)
	}

	// Six chapters of 15,000 XP over level 60, then it crumbles.
	before := p.Skills().Experience(game.SkillWoodcutting)
	for chapter := 1; chapter <= sotfTomeMax; chapter++ {
		slot = sotfItemSlot(p, sotfItemTome)
		if slot < 0 {
			t.Fatalf("tome gone before chapter %d", chapter)
		}
		if !q.readTome(&plugins.PluginItemActionEvent{
			Player: p, ItemID: sotfItemTome, Slot: slot, Option: "Read"}) {
			t.Fatalf("tome read %d not handled", chapter)
		}
		if len(env.xpOpens) != chapter {
			t.Fatalf("xp opens = %d, want %d", len(env.xpOpens), chapter)
		}
		open := env.xpOpens[chapter-1]
		if open.MinLevel != 60 {
			t.Fatalf("tome min level = %d, want 60", open.MinLevel)
		}
		if box := open.OnConfirm(game.SkillWoodcutting, "Woodcutting"); box == nil {
			t.Fatalf("chapter %d confirm returned no box", chapter)
		}
		if got := p81Attr(p, sotfAttrTome); got != chapter {
			t.Fatalf("chapters used = %d, want %d", got, chapter)
		}
	}
	if gained := p.Skills().Experience(game.SkillWoodcutting) - before; gained != 6*15000 {
		t.Fatalf("tome XP gained = %d, want %d", gained, 6*15000)
	}
	if sotfHeld(p, sotfItemTome, 1) {
		t.Fatal("tome did not crumble after the sixth chapter")
	}
	if !session.hasMessage("You have been awarded 15,000 Woodcutting experience!<br>The book crumbles into a dust cloud of knowledge.") {
		t.Fatalf("messages = %v", session.messages)
	}

	// Ivan reclaims a lost medallion once, post-quest only.
	reclaim := &game.NpcDialogueActionEvent{Player: p, NPCID: sotfIvanID, StepID: "ZoWCuH"}
	q.handleAction(reclaim)
	if !sotfHeld(p, sotfItemMedallion, 1) {
		t.Fatal("medallion not reclaimed")
	}
	q.handleAction(reclaim)
	if p.Inventory().GetAmount(sotfItemMedallion) != 1 ||
		!session.hasMessage("You already have a Drakan's medallion.") {
		t.Fatalf("medallions = %d messages = %v",
			p.Inventory().GetAmount(sotfItemMedallion), session.messages)
	}
}

func sotfItemSlot(p *game.Player, itemID int) int {
	for i := 0; i < 28; i++ {
		if p.Inventory().Get(i).ID() == itemID {
			return i
		}
	}
	return -1
}

func TestSinsOfTheFatherLegacyStageMigration(t *testing.T) {
	env := newSotfEnv(t)
	q := env.quest

	p, _ := newTestPlayer("sotflegacy")
	// A legacy save loads the stage attribute directly;
	// SetStage would mark the schema via stage-changed.
	p.SetAttribute(stageAttribute(sotfKey), 300)
	q.handleLogin(p)
	if q.stage(p) != sotfStageComplete {
		t.Fatalf("legacy 300 migrated to %d, want complete", q.stage(p))
	}
	if got := p81Attr(p, sotfAttrSchema); got != sotfSchemaVer {
		t.Fatalf("schema = %d, want %d", got, sotfSchemaVer)
	}

	p2, _ := newTestPlayer("sotflegacy2")
	p2.SetAttribute(stageAttribute(sotfKey), 90)
	q.handleLogin(p2)
	if q.stage(p2) != sotfStageMeeting {
		t.Fatalf("legacy 90 migrated to %d, want meeting", q.stage(p2))
	}

	// Once the schema marker is written, native stages that
	// overlap the legacy ladder are left alone.
	p3, _ := newTestPlayer("sotflegacy3")
	p3.SetAttribute(sotfAttrSchema, sotfSchemaVer)
	q.quest.SetStage(p3, sotfStageDarkmeyer)
	q.handleLogin(p3)
	if q.stage(p3) != sotfStageDarkmeyer {
		t.Fatalf("native stage remapped to %d", q.stage(p3))
	}
}

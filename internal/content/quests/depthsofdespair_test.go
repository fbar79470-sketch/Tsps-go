// The Depths of Despair tests: requirements/start, the
// Olivia/Galana book-bay flow, reading the Envoy, cave
// traversal wire values, Artur/Sand Snake/chest, the
// Accord hand-in and rewards, and the memoir page.
package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func dodReadyPlayer(h *k132aHarness, name string) (*game.Player, *fakeSession) {
	p, sess := newTestPlayer(name)
	h.cok.quest.SetStage(p, cokStageComplete)
	p.Skills().SetMaxLevel(game.SkillAgility, dodAgilityReq)
	p.Skills().SetCurrentLevel(game.SkillAgility, dodAgilityReq, true)
	return p, sess
}

func TestDepthsOfDespairRequirementsAndVariants(t *testing.T) {
	h := newK132aHarness(t)
	p, _ := newTestPlayer("dodreq")

	h.dod.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 11033, Hook: dodStartHook})
	if got := h.dod.quest.GetStage(p); got != 0 {
		t.Fatalf("unqualified start stage = %d", got)
	}
	ask := func(stepID string) *bool {
		return h.dod.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: 11033},
			StepID:             stepID,
		})
	}
	if got := ask("Kac5Aj"); got == nil || !*got {
		t.Fatalf("no-requirements = %v, want true", got)
	}
	if got := ask("XoOOyn"); got == nil || !*got {
		t.Fatalf("cannot-cross = %v, want true", got)
	}
	if got := k132aVariant(h.dod.selectVariant, p, 11033); got != "starting-off" {
		t.Fatalf("lord stage 0 = %q", got)
	}
	// A Kingdom Divided owns the Lord in its windows.
	p.SetAttribute(stageAttribute(dodAKDKey), 115)
	if got := k132aVariant(h.dod.selectVariant, p, 11033); got != "" {
		t.Fatalf("lord during AKD = %q, want none", got)
	}
	p.SetAttribute(stageAttribute(dodAKDKey), 0)

	h.cok.quest.SetStage(p, cokStageComplete)
	p.Skills().SetMaxLevel(game.SkillAgility, dodAgilityReq)
	if got := ask("TrbpPj"); got == nil || !*got {
		t.Fatalf("has-requirements = %v, want true", got)
	}
	if got := ask("EUo3pD"); got == nil || !*got {
		t.Fatalf("can-cross = %v, want true", got)
	}
	h.dod.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 11033, Hook: dodStartHook})
	if got := h.dod.quest.GetStage(p); got != dodStageStarted {
		t.Fatalf("stage after start = %d", got)
	}
	if got := k132aVariant(h.dod.selectVariant, p, dodGalanaNPCID); got != "before-the-depths-of-despair" {
		t.Fatalf("galana early = %q", got)
	}
}

func TestDepthsOfDespairPlaythrough(t *testing.T) {
	h := newK132aHarness(t)
	p, sess := dodReadyPlayer(h, "dodplay")
	// Deterministic book bay: floor 0, north, east.
	rolls := []float64{0.0, 0.1, 0.1}
	h.dod.random = func() float64 {
		if len(rolls) == 0 {
			return 0
		}
		roll := rolls[0]
		rolls = rolls[1:]
		return roll
	}
	h.dod.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: 11033, Hook: dodStartHook})

	// Olivia points at the library.
	h.dod.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: dodOliviaNPCID,
		Text: "He's been spending a lot of time in the Arceuus Library recently."})
	if got := h.dod.quest.GetStage(p); got != dodStageOlivia {
		t.Fatalf("stage after olivia = %d", got)
	}
	// Galana assigns the bay; the hint line fills blanks.
	h.dod.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: dodGalanaNPCID,
		Text: "It details how the original Accord was lost."})
	if got := h.dod.quest.GetStage(p); got != dodStageGalana {
		t.Fatalf("stage after galana = %d", got)
	}
	hint := &game.NpcDialogueLineEvent{
		Player: p, NPCID: dodGalanaNPCID,
		Text: "Try the [top/middle/bottom] floor, [north/south] side, [eastern/western] shelves."}
	h.dod.handleDialogueLine(hint)
	if !strings.Contains(hint.Text, "bottom floor, north side, eastern shelves") {
		t.Fatalf("hint line = %q", hint.Text)
	}

	// Wrong shelf, then the right one.
	wrong := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 9999,
		Location: game.Location{X: 1610, Y: 3790, Z: 0}}
	if !h.dod.searchBookshelf(wrong) {
		t.Fatal("wrong shelf not claimed")
	}
	if !sess.hasMessage("You search the books.") {
		t.Fatalf("wrong shelf messages = %v", sess.messages)
	}
	right := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 9999,
		Location: game.Location{X: 1650, Y: 3820, Z: 0}}
	if !h.dod.searchBookshelf(right) {
		t.Fatal("right shelf not claimed")
	}
	if got := h.lastStart(t).Variant; got != "the-envoy-to-varlamore-searching-the-appropriate-bookshelf" {
		t.Fatalf("shelf variant = %q", got)
	}
	h.dod.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: dodGalanaNPCID, StepID: "r7iI2i", Kind: "message"})
	if !k132aHeld(p, dodEnvoyItemID) {
		t.Fatal("envoy not taken")
	}
	// Reading opens the caves (stage 4).
	read := &plugins.PluginItemActionEvent{
		Player: p, ItemID: dodEnvoyItemID, Option: "Read"}
	h.dod.handleItemAction(read)
	if !read.Handled {
		t.Fatal("read not claimed")
	}
	if got := h.dod.quest.GetStage(p); got != dodStageReadBook {
		t.Fatalf("stage after read = %d", got)
	}

	// Cave entrance transcript; its message step moves.
	p.SetLocation(game.Location{X: 1644, Y: 3449, Z: 0})
	h.dod.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: dodCaveEntranceID})
	if got := h.lastStart(t).Variant; got != "the-envoy-to-varlamore-entering-the-cave" {
		t.Fatalf("cave entry variant = %q", got)
	}
	h.dod.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: dodCaveSonNPCID, StepID: "GL3IJy", Kind: "message"})
	if p.Location() != dodCaveEntry {
		t.Fatalf("cave entry landing = %v", p.Location())
	}
	if sess.varbitStat[dodStageVarbit] != dodWireLowerCaves {
		t.Fatalf("wire in caves = %d, want 6", sess.varbitStat[dodStageVarbit])
	}
	// Chamber wire reads 7 at stage 4.
	p.SetLocation(dodCaveArtur)
	if got := dodWireValue(dodStageReadBook, p); got != dodWireArtur {
		t.Fatalf("chamber wire = %d, want 7", got)
	}

	// Artur in the caves, snake spawn and kill.
	h.dod.ensureCaveNpcs(p)
	tracked := h.dod.caveEncounters[p]
	if tracked == nil || tracked.son == nil || tracked.snake == nil {
		t.Fatalf("cave spawns = %+v", tracked)
	}
	artur := game.NewNPC(dodCaveSonNPCID, dodCaveArtur)
	h.dod.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPC: artur, NPCID: dodCaveSonNPCID,
		Text: "Typical. Fine, I'll kill the snake for you."})
	if got := h.dod.quest.GetStage(p); got != dodStageMetArtur {
		t.Fatalf("stage after artur = %d", got)
	}
	h.dod.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: tracked.snake, NpcID: dodSandSnakeID})
	if got := h.dod.quest.GetStage(p); got != dodStageSnakeKilled {
		t.Fatalf("stage after snake = %d", got)
	}

	// Chest transcript, Accord looted, Artur goes home.
	h.dod.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: dodChestObjectID})
	if got := h.lastStart(t).Variant; got != "the-envoy-to-varlamore-looting-the-chest" {
		t.Fatalf("chest variant = %q", got)
	}
	h.dod.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: dodCaveSonNPCID, StepID: "b_bfNd", Kind: "message"})
	if !k132aHeld(p, dodAccordItemID) {
		t.Fatal("accord not looted")
	}
	if got := h.dod.quest.GetStage(p); got != dodStageAccordLooted {
		t.Fatalf("stage after accord = %d", got)
	}
	h.dod.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPC: artur, NPCID: dodCaveSonNPCID,
		Text: "Eugh. Fine, I'll go home."})
	if got := h.dod.quest.GetStage(p); got != dodStageArturHome {
		t.Fatalf("stage after artur home = %d", got)
	}
	if sess.varbitStat[dodArturHomeVarbit] != 1 {
		t.Fatal("artur home varbit not set")
	}

	// Hand in the Accord: rewards land.
	before := p.Skills().Experience(game.SkillAgility)
	complete := &game.NpcDialogueActionEvent{
		Player: p, NPCID: 11033, StepID: "2AuI1C"}
	h.dod.handleAction(complete)
	if !complete.Handled || !h.dod.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if k132aHeld(p, dodAccordItemID) {
		t.Fatal("accord not handed in")
	}
	if got := p.Skills().Experience(game.SkillAgility) - before; got != dodAgilityXP {
		t.Fatalf("agility xp = %d, want 1500", got)
	}
	if got := p.Inventory().GetAmount(coinsItemID); got != dodCoinsReward {
		t.Fatalf("coins = %d, want 4000", got)
	}
	if !k132aHeld(p, dodLunchPageID) {
		t.Fatal("Lunch by the Lancalliums not rewarded")
	}
	if sess.varbitStat[dodRewardVarbit] != 1 {
		t.Fatal("reward varbit not set")
	}
	if sess.varbitStat[dodStageVarbit] != 11 {
		t.Fatalf("stage varbit = %d, want 11", sess.varbitStat[dodStageVarbit])
	}
	lines := h.dod.journal(p, h.dod.quest, dodStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal tail = %v", lines)
	}
}

func TestDepthsOfDespairMemoirPageAndRoute(t *testing.T) {
	h := newK132aHarness(t)
	p, sess := dodReadyPlayer(h, "dodpage")
	h.dod.quest.SetStage(p, dodStageComplete)
	p.Inventory().Adds(dodMemoirsItemID, 1)

	// Lost page: Lord offers the reclaim variant.
	if got := k132aVariant(h.dod.selectVariant, p, 11033); got != "if-the-player-lost-the-memoir-page-before-using-it-on-the-memoir" {
		t.Fatalf("lord lost page = %q", got)
	}
	h.dod.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 11033,
		Text: "I assume you're after that reward I promised you."})
	if !k132aHeld(p, dodLunchPageID) {
		t.Fatal("lunch page not reclaimed")
	}
	// Using it on the memoirs records the entry.
	use := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: dodLunchPageID, UsedWithItemID: dodMemoirsItemID}
	h.dod.useLunchPageOnMemoirs(use)
	if !use.Handled || k132aHeld(p, dodLunchPageID) {
		t.Fatal("lunch page not consumed")
	}
	if sess.varbitStat[dodPageAddedVarbit] != 1 {
		t.Fatal("page-added varbit not set")
	}
	if !sess.hasMessage("You add an entry to Kharedst's Memoirs.") {
		t.Fatal("memoir entry message missing")
	}
	if h.dod.lostLunchPage(p) {
		t.Fatal("page still lost after memoir add")
	}
	if got := k132aVariant(h.dod.selectVariant, p, 11033); got != "standard-dialogue" {
		t.Fatalf("lord standard = %q", got)
	}

	// Stepping-stone route pins the bank tile.
	stone := game.NewGameObject(dodSteppingStone, game.Location{X: 1704, Y: 9800, Z: 0}, 10, 0, nil)
	route := &plugins.ObjectRouteEvent{
		Player: p, Object: stone, ObjectID: dodSteppingStone, ClickType: 1,
		SourceLocation: game.Location{X: 1701, Y: 9800, Z: 0}}
	h.dod.routeSteppingStone(route)
	if route.Destination == nil || *route.Destination != dodStonesWest {
		t.Fatalf("stone route destination = %v", route.Destination)
	}

	// Cave entry refused before reading the book.
	p2, sess2 := dodReadyPlayer(h, "dodrefused")
	h.dod.enterCave(p2)
	if !sess2.hasMessage("You have no reason to go in there.") {
		t.Fatalf("cave refusal missing: %v", sess2.messages)
	}
}

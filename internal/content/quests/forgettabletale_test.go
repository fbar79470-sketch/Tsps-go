// Phase 164 worker-D tests: Forgettable Tale...,
// registered directly on a fresh runtime (quests.go wiring
// is the coordinator's).
package quests

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type ftaleHarness struct {
	rt     *runtime
	hub    *plugins.Hub
	ftale  *forgettableTale
	starts []*game.StartNamedRequest
}

// newFtaleHarness registers the quest; withPrereqs also
// registers stub giant_dwarf/fishing_contest quests (the
// real Giant Dwarf is not ported yet, so without the stub
// the start gate must fail closed).
func newFtaleHarness(t *testing.T, withPrereqs bool) *ftaleHarness {
	t.Helper()
	h := &ftaleHarness{rt: newRuntime()}
	questsPlugin := plugins.Plugin{
		Name: "FtaleQuests",
		Register: func(api *plugins.Api) {
			h.rt.api = api
			h.rt.emit = api.EmitCustomEvent
			if withPrereqs {
				for _, key := range []string{"giant_dwarf", "fishing_contest"} {
					h.rt.registerQuest(api, QuestDef{Key: key, Name: key,
						StartedValue: intPtr(1), CompletionValue: intPtr(100)})
				}
			}
			h.ftale = registerForgettableTale(h.rt, api)
		},
	}
	playback := plugins.Plugin{
		Name: "FtalePlayback",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok {
					h.starts = append(h.starts, req)
					req.Handled = true
				}
			})
		},
	}
	h.hub = plugins.NewHub([]plugins.Plugin{questsPlugin, playback},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	h.hub.SetTaskManager(game.NewTaskManager())
	h.hub.Load()
	return h
}

func ftaleSetLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

func ftaleVariant(choice *plugins.NpcDialogueVariantChoice) string {
	if choice == nil {
		return ""
	}
	return choice.Variant
}

func ftaleAction(f *forgettableTale, p *game.Player, npcID int, stepID string) {
	f.handleAction(&game.NpcDialogueActionEvent{Player: p, NPCID: npcID, StepID: stepID})
}

func TestForgettableTaleStartGatesFailClosed(t *testing.T) {
	// No prerequisite quests registered at all: skills pass,
	// Giant Dwarf gate refuses (fail-closed seam).
	h := newFtaleHarness(t, false)
	p, session := newTestPlayer("ftalegate")
	f := h.ftale
	ftaleAction(f, p, ftaleVeldaban2, "KmAed5")
	if f.stageOf(p) != 0 || !session.hasMessage(
		"You need a Cooking level of at least 22 to start this quest.") {
		t.Fatalf("skill gate: stage=%d messages=%v", f.stageOf(p), session.messages)
	}
	ftaleSetLevel(p, game.SkillCooking, 22)
	ftaleSetLevel(p, game.SkillFarming, 17)
	ftaleAction(f, p, ftaleVeldaban2, "KmAed5")
	if f.stageOf(p) != 0 || !session.hasMessage(
		"You must complete The Giant Dwarf to start this quest.") {
		t.Fatalf("giant gate: stage=%d messages=%v", f.stageOf(p), session.messages)
	}
	// Veldaban variant without Fishing Contest, and the
	// Giant Dwarf in-progress yield.
	if got := ftaleVariant(f.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: ftaleVeldaban2})); got != "starting-out-without-fishing-contest-completed" {
		t.Fatalf("veldaban variant = %q", got)
	}
	p.SetAttribute(ftaleGiantStage, 10)
	if got := f.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: ftaleVeldaban2}); got != nil {
		t.Fatalf("giant dwarf should own Veldaban, got %v", got)
	}
}

func TestForgettableTaleFullFlow(t *testing.T) {
	h := newFtaleHarness(t, true)
	p, session := newTestPlayer("ftaleflow")
	f := h.ftale
	now := int64(1_700_000_000_000)
	f.now = func() int64 { return now }
	ftaleSetLevel(p, game.SkillCooking, 22)
	ftaleSetLevel(p, game.SkillFarming, 17)
	h.rt.questByKey("giant_dwarf").SetStage(p, 100)
	h.rt.questByKey("fishing_contest").SetStage(p, 100)

	// Start: teleports to the drunken dwarf's house.
	ftaleAction(f, p, ftaleVeldaban2, "KmAed5")
	if f.stageOf(p) != ftaleStageStarted || p.Location() != ftaleDwarfHouse {
		t.Fatalf("start: stage=%d loc=%v", f.stageOf(p), p.Location())
	}
	f.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: ftaleDrunkDwarfKel,
		Option: "I need to know about the Red Axe..."})
	if f.stageOf(p) != ftaleStageTold {
		t.Fatalf("told stage = %d", f.stageOf(p))
	}
	// Beer + first seed.
	p.Inventory().Adds(ftaleBeer, 1)
	if ans := f.answerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: ftaleDrunkDwarfKel},
		StepID:             "hJML4Q"}); ans == nil || !*ans {
		t.Fatal("has-beer condition should answer true")
	}
	ftaleAction(f, p, ftaleDrunkDwarfKel, "7E9t4X")
	ftaleAction(f, p, ftaleDrunkDwarfKel, "l3edsC")
	if f.stageOf(p) != ftaleStageBeerGiven || !p81Has(p, ftaleKeldaSeed, 1) ||
		p81Has(p, ftaleBeer, 1) {
		t.Fatalf("beer/seed: stage=%d seeds=%d", f.stageOf(p),
			p.Inventory().GetAmount(ftaleKeldaSeed))
	}
	// Rowdy dwarf's random request, Gauss, Khorvak.
	if got := ftaleVariant(f.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: ftaleRowdy})); got != "getting-the-seeds-talking-to-the-rowdy-dwarf" {
		t.Fatalf("rowdy variant = %q", got)
	}
	requestID, ok := f.ensureRequestedItem(p)
	if !ok {
		t.Fatal("no requested item rolled")
	}
	p.Inventory().Adds(requestID, 1)
	ftaleAction(f, p, ftaleRowdy, "CNN_hK")
	ftaleAction(f, p, ftaleRowdy, "LG4J0x")
	ftaleAction(f, p, ftaleGauss, "EtDfVN")
	p.Inventory().Adds(ftaleDwarfStout, 1)
	ftaleAction(f, p, ftaleKhorvak, "1Ss_fy")
	ftaleAction(f, p, ftaleKhorvak, "81z3Dh")
	if f.stageOf(p) != ftaleStageSeeds || !p81Has(p, ftaleKeldaSeed, 4) {
		t.Fatalf("seeds: stage=%d held=%d", f.stageOf(p),
			p.Inventory().GetAmount(ftaleKeldaSeed))
	}
	// Rind: asking advances the stage; letter side-quest.
	if got := ftaleVariant(f.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: ftaleRind})); got != "brewing-talking-to-rind" ||
		f.stageOf(p) != ftaleStageRind {
		t.Fatalf("rind variant=%q stage=%d", got, f.stageOf(p))
	}
	f.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: ftaleRind,
		Option: "Alright, I'll deliver that letter for you."})
	line := &game.NpcDialogueLineEvent{Player: p, NPCID: ftaleRind,
		Text: "That's a little clumsy of me..."}
	f.handleLine(line)
	if !p81Has(p, ftaleLetter, 1) {
		t.Fatal("letter not handed over")
	}
	ftaleAction(f, p, ftaleElstan, "rn9wc4")
	ftaleAction(f, p, ftaleRind, "QDUHsY")
	if !p81Has(p, ftaleMarrentill, 2) || f.letterState(p) != ftaleLetterRewarded {
		t.Fatal("letter reward missing")
	}
	// Patch: rake x3, plant, grow via advance-time, harvest.
	p.Inventory().Adds(ftaleRake, 1)
	p.Inventory().Adds(ftaleSeedDibber, 1)
	for i := 0; i < 3; i++ {
		f.handleObjectInteraction(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: ftalePatchMulti, Option: "Rake", HasOption: true})
	}
	if f.farming(p) != 3 {
		t.Fatalf("farming after rake = %d", f.farming(p))
	}
	f.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: ftalePatchMulti, ItemID: ftaleKeldaSeed})
	if f.stageOf(p) != ftaleStagePlanted || f.farming(p) != 4 ||
		p81Has(p, ftaleKeldaSeed, 1) {
		t.Fatalf("planted: stage=%d farming=%d", f.stageOf(p), f.farming(p))
	}
	f.handleAdvanceTime(map[string]any{"player": p, "ms": int64(ftaleGrowMS)})
	if f.farming(p) != 8 {
		t.Fatalf("farming after growth = %d", f.farming(p))
	}
	f.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ftalePatchMulti, Option: "Harvest", HasOption: true})
	if f.stageOf(p) != ftaleStageHarvested || !p81Has(p, ftaleKeldaHops, 1) {
		t.Fatalf("harvest: stage=%d hops=%v", f.stageOf(p), p81Has(p, ftaleKeldaHops, 1))
	}
	// Brewing: water x2, malt x2, hops, yeast, ferment.
	p.Inventory().Adds(ftaleBucketWater, 2)
	p.Inventory().Adds(ftaleBarleyMalt, 2)
	p.Inventory().Adds(ftaleAleYeast, 1)
	for _, itemID := range []int{ftaleBucketWater, ftaleBucketWater,
		ftaleBarleyMalt, ftaleBarleyMalt, ftaleKeldaHops, ftaleAleYeast} {
		f.handleItemOnObject(&plugins.ItemOnObjectEvent{
			Player: p, ObjectID: ftaleVatBase, ItemID: itemID})
	}
	if f.vat(p) != ftaleVatYeast {
		t.Fatalf("vat = %d", f.vat(p))
	}
	now += ftaleBrewMS
	f.settleBrew(p)
	if f.vat(p) != ftaleVatBrewed {
		t.Fatalf("vat after ferment = %d", f.vat(p))
	}
	f.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ftaleVatValve, Option: "Turn", HasOption: true})
	if f.stageOf(p) != ftaleStageBrewed || f.barrel(p) != ftaleBarrelStout {
		t.Fatalf("valve: stage=%d barrel=%d", f.stageOf(p), f.barrel(p))
	}
	p.Inventory().Adds(ftaleBeerGlass, 1)
	f.handleItemOnObject(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: ftaleBarrelBase, ItemID: ftaleBeerGlass})
	if f.stageOf(p) != ftaleStageCollected || !p81Has(p, ftaleKeldaStout, 1) {
		t.Fatalf("collect: stage=%d stout=%v", f.stageOf(p), p81Has(p, ftaleKeldaStout, 1))
	}
	// Drinking the stout is refused by transcript.
	drink := &plugins.PluginItemActionEvent{Player: p, ItemID: ftaleKeldaStout, Option: "Drink"}
	f.handleItemAction(drink)
	if !drink.Handled {
		t.Fatal("kelda stout drink not claimed")
	}
	// Story, briefing, conductor, director.
	ftaleAction(f, p, ftaleDrunkDwarfKel, "2auRCe")
	if f.stageOf(p) != ftaleStageStory || p81Has(p, ftaleKeldaStout, 1) {
		t.Fatalf("story stage = %d", f.stageOf(p))
	}
	f.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: ftaleVeldaban2,
		Text: "Happy to hear that..."})
	if f.stageOf(p) != ftaleStageBriefed {
		t.Fatalf("briefed stage = %d", f.stageOf(p))
	}
	if got := f.nativeProgress(f.stageOf(p), p); got != 70 {
		t.Fatalf("native briefed = %d", got)
	}
	f.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: 2385,
		Option: "Ask about closed off tunnel."})
	if got := f.nativeProgress(f.stageOf(p), p); got != 80 {
		t.Fatalf("native conductor-spoken = %d", got)
	}
	f.handleChoice(&game.NpcDialogueChoiceEvent{Player: p, NPCID: 5998,
		Option: "Can you help me with a boarded up tunnel?"})
	if f.stageOf(p) != ftaleStageOpened || !f.boardingRemoved(p) {
		t.Fatalf("opened stage = %d", f.stageOf(p))
	}
	// Conductor sends the player into the tunnel.
	f.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: 2385,
		Text: "You must have influential friends..."})
	if f.stageOf(p) != ftaleStageEntered || p.Location() != ftaleRoom1Tile {
		t.Fatalf("entered: stage=%d loc=%v", f.stageOf(p), p.Location())
	}
	// Room 1: box, machinery, cart (hands must be free).
	f.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ftaleRoomBox, Option: "Search", HasOption: true})
	if !p81Has(p, ftaleStoneGreen, 1) || !p81Has(p, ftaleStoneYell, 1) {
		t.Fatal("room 1 stones missing")
	}
	f.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ftaleMachinery, Option: "Control", HasOption: true})
	if f.puzzle(p) != ftalePuzzleRoom1Set || p81Has(p, ftaleStoneGreen, 1) {
		t.Fatalf("machinery puzzle = %d", f.puzzle(p))
	}
	p.Equipment().SetItem(game.WeaponSlot, game.NewItem(1275, 1))
	f.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ftaleTunnelCart, Option: "Ride", HasOption: true})
	if !session.hasMessage("You need both hands free to ride the cart.") ||
		f.stageOf(p) != ftaleStageEntered {
		t.Fatal("cart should refuse with weapon equipped")
	}
	p.Equipment().SetItem(game.WeaponSlot, game.NewItem(-1, 0))
	f.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ftaleTunnelCart, Option: "Ride", HasOption: true})
	if f.stageOf(p) != ftaleStageEaves || p.Location() != ftaleListeningTile {
		t.Fatalf("eavesdrop: stage=%d loc=%v", f.stageOf(p), p.Location())
	}
	// Listening hole into the archive; search everything.
	f.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ftaleStoryNext, Option: "Enter", HasOption: true,
		Location: game.Location{X: 1889, Y: 4982, Z: 2}})
	if p.Location() != ftaleLibraryTile {
		t.Fatalf("library loc = %v", p.Location())
	}
	for _, objectID := range []int{ftaleBookcase, ftaleCrateAdmin,
		ftaleCrateLetter, ftaleCrateReport} {
		f.handleObjectInteraction(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: objectID, Option: "Search", HasOption: true})
	}
	if f.stageOf(p) != ftaleStageLibrary || f.library(p) != ftaleLibAll {
		t.Fatalf("library: stage=%d bits=%d", f.stageOf(p), f.library(p))
	}
	// Deeper: final chasm solve.
	f.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ftaleStoryNext, Option: "Enter", HasOption: true,
		Location: game.Location{X: 1914, Y: 4965, Z: 2}})
	if f.puzzle(p) != ftalePuzzleFinalSearch || p.Location() != ftaleRoom1Tile {
		t.Fatalf("final search puzzle = %d loc=%v", f.puzzle(p), p.Location())
	}
	f.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ftaleRoomBox, Option: "Search", HasOption: true})
	f.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ftaleMachinery, Option: "Control", HasOption: true})
	f.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ftaleTunnelCart, Option: "Ride", HasOption: true})
	if f.puzzle(p) != ftalePuzzleDone {
		t.Fatalf("puzzle = %d", f.puzzle(p))
	}
	// Memory wipe, report, pub meal, completion.
	ftaleAction(f, p, ftaleRedAxeDirector, "YiJ1SP")
	if f.stageOf(p) != ftaleStageWitnessed || p.Location() != ftaleReturnTile {
		t.Fatalf("witnessed stage = %d", f.stageOf(p))
	}
	f.handleLine(&game.NpcDialogueLineEvent{Player: p, NPCID: ftaleVeldaban2,
		Text: "Poor fellow, he's been bewitched..."})
	if f.stageOf(p) != ftaleStageReported {
		t.Fatalf("reported stage = %d", f.stageOf(p))
	}
	journal := f.buildJournal(p, f.quest, f.stageOf(p), nil)
	if !strings.Contains(strings.Join(journal, " "), "Laughing Miner") {
		t.Fatalf("reported journal = %v", journal)
	}
	game.MovePlayerTo(p, game.Location{X: 2915, Y: 10190, Z: 0})
	p.Inventory().Adds(ftaleKebab, 1)
	meal := &plugins.CanUseItemEvent{Player: p, ItemID: ftaleKebab,
		Action: "action", Option: "Eat"}
	f.interceptPubMeal(meal)
	if meal.Allow == nil || *meal.Allow || p81Has(p, ftaleKebab, 1) {
		t.Fatal("pub meal not intercepted/consumed")
	}
	foundCutscene := false
	for _, start := range h.starts {
		if start.Variant == "finishing-up-final-cutscene" {
			foundCutscene = true
		}
	}
	if !foundCutscene {
		t.Fatal("final cutscene transcript not started")
	}
	cookingBefore := p.Skills().Experience(game.SkillCooking)
	farmingBefore := p.Skills().Experience(game.SkillFarming)
	ftaleAction(f, p, ftaleDrunkDwarf4, "Y-itLl")
	if !f.quest.IsComplete(p) || f.stageOf(p) != ftaleStageComplete {
		t.Fatalf("complete stage = %d", f.stageOf(p))
	}
	if got := p.Inventory().GetAmount(ftaleStoutM); got != 2 {
		t.Fatalf("dwarven stout(m) = %d, want 2", got)
	}
	if p.Skills().Experience(game.SkillCooking)-cookingBefore < 5000 ||
		p.Skills().Experience(game.SkillFarming)-farmingBefore < 5000 {
		t.Fatal("XP rewards missing")
	}
	if got := f.nativeProgress(f.stageOf(p), p); got != 140 {
		t.Fatalf("native complete = %d", got)
	}
	if got := ftaleVariant(f.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: ftaleVeldaban2})); got != "post-quest-talking-to-veldaban" {
		t.Fatalf("post-quest variant = %q", got)
	}
}

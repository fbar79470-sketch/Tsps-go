// Tale of the Righteous tests: requirements/start, the
// prison-to-crevice stage flow, rope entry and the
// Corrupt Lizardman, altar/Duffy/Gnosi/Lord lines, the
// trashed house, completion rewards, Phileas spawn and
// the Archeio teleport.
package quests

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func totrReadyPlayer(h *k132aHarness, name string) (*game.Player, *fakeSession) {
	p, sess := newTestPlayer(name)
	h.cok.quest.SetStage(p, cokStageComplete)
	p.Skills().SetMaxLevel(game.SkillStrength, totrStrengthReq)
	p.Skills().SetMaxLevel(game.SkillMining, totrMiningReq)
	return p, sess
}

func TestTaleOfTheRighteousRequirementsAndVariants(t *testing.T) {
	h := newK132aHarness(t)
	p, _ := newTestPlayer("totrreq")

	h.totr.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: totrPhileasSpawn, Hook: totrStartHook})
	if got := h.totr.quest.GetStage(p); got != 0 {
		t.Fatalf("unqualified start stage = %d", got)
	}
	ask := func(stepID string) *bool {
		return h.totr.answerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: totrPhileasSpawn},
			StepID:             stepID,
		})
	}
	if got := ask(totrNoReqCondition); got == nil || !*got {
		t.Fatalf("no-requirements = %v, want true", got)
	}
	if got := k132aVariant(h.totr.selectVariant, p, totrPhileasSpawn); got != "getting-started-talking-to-phileas" {
		t.Fatalf("phileas stage 0 = %q", got)
	}
	if got := k132aVariant(h.totr.selectVariant, p, 11038); got != "standard-dialogue-prior-to-starting-tale-of-the-righteous" {
		t.Fatalf("lord stage 0 = %q", got)
	}

	h.cok.quest.SetStage(p, cokStageComplete)
	p.Skills().SetMaxLevel(game.SkillStrength, totrStrengthReq)
	p.Skills().SetMaxLevel(game.SkillMining, totrMiningReq)
	if got := ask(totrHasReqCondition); got == nil || !*got {
		t.Fatalf("has-requirements = %v, want true", got)
	}
	h.totr.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: totrPhileasSpawn, Hook: totrStartHook})
	if got := h.totr.quest.GetStage(p); got != totrStageStarted {
		t.Fatalf("stage after start = %d", got)
	}
	// Wire mapping for the internal labels.
	for stage, want := range map[int]int{
		1: 1, 2: 2, 3: 5, 4: 6, 5: 7, 6: 8, 7: 8, 9: 9, 12: 12, 17: 17,
	} {
		if got := totrWireValue(stage, p); got != want {
			t.Fatalf("wire(%d) = %d, want %d", stage, got, want)
		}
	}
	if got := ask(totrNotKilledCond); got == nil || !*got {
		t.Fatalf("not-killed = %v, want true", got)
	}
	if got := ask(totrAltarCondition); got == nil || *got {
		t.Fatalf("altar = %v, want false", got)
	}
}

func TestTaleOfTheRighteousPlaythrough(t *testing.T) {
	h := newK132aHarness(t)
	p, sess := totrReadyPlayer(h, "totrplay")
	h.totr.handleStartHook(&game.NpcDialogueHookEvent{
		Player: p, NPCID: totrPhileasSpawn, Hook: totrStartHook})

	// Pagida teleports into the prison.
	h.totr.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: totrPagidaNPCID, Option: "Yes please."})
	if got := h.totr.quest.GetStage(p); got != totrStagePrison {
		t.Fatalf("stage after pagida = %d", got)
	}
	if p.Location() != totrPrisonLanding {
		t.Fatalf("prison landing = %v", p.Location())
	}
	// Skeleton writing, dusty note search.
	h.totr.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: totrSkeletonSrchID})
	if !k132aHeld(p, totrDustyNoteID) {
		t.Fatal("dusty note not given")
	}
	h.totr.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: totrVoiceNPCID, StepID: totrSkeletonMsg, Kind: "message"})
	if got := h.totr.quest.GetStage(p); got != totrStageSkeletonFound {
		t.Fatalf("stage after skeleton = %d", got)
	}
	if sess.varbitStat[totrStageVarbit] != 5 {
		t.Fatalf("stage varbit = %d, want wire 5", sess.varbitStat[totrStageVarbit])
	}

	// Phileas report, Lord permission, Duffy crevice.
	h.totr.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: totrPhileasSpawn, Text: "I guess I'll be on my way then."})
	if got := h.totr.quest.GetStage(p); got != totrStagePhileasReport {
		t.Fatalf("stage after phileas = %d", got)
	}
	h.totr.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 11038, Text: "Good luck citizen."})
	if got := h.totr.quest.GetStage(p); got != totrStagePermission {
		t.Fatalf("stage after lord = %d", got)
	}
	if got := k132aVariant(h.totr.selectVariant, p, 8163); got != "another-expedition-talking-to-historian-duffy" {
		t.Fatalf("duffy permission variant = %q", got)
	}
	h.totr.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 8163, Text: "Alright, I'll start there."})
	if got := h.totr.quest.GetStage(p); got != totrStageDuffyTold {
		t.Fatalf("stage after duffy = %d", got)
	}

	// Inspect the crevice, attach the rope, enter.
	h.totr.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: totrCreviceNoRope})
	if got := h.totr.quest.GetStage(p); got != totrStageCreviceFound {
		t.Fatalf("stage after crevice = %d", got)
	}
	p.Inventory().Adds(totrRopeItemID, 1)
	use := &plugins.ItemOnObjectEvent{
		Player: p, ItemID: totrRopeItemID, ObjectID: totrCaveMouthID}
	h.totr.handleItemOnObject(use)
	if !use.Handled || k132aHeld(p, totrRopeItemID) {
		t.Fatal("rope not consumed/claimed")
	}
	if got := h.totr.quest.GetStage(p); got != totrStageRopeAttached {
		t.Fatalf("stage after rope = %d, want 9", got)
	}
	h.totr.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: totrVoiceNPCID, Option: "Yes."})
	if p.Location() != totrCaveLanding {
		t.Fatalf("cave landing = %v", p.Location())
	}
	lizard := h.totr.caveLizards[p]
	if lizard == nil || lizard.ID != totrLizardNPCID {
		t.Fatalf("lizard spawn = %v", lizard)
	}

	// Kill the lizard, inspect the altar.
	h.totr.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: lizard, NpcID: totrLizardNPCID})
	if got := h.totr.quest.GetStage(p); got != totrStageLizardKilled {
		t.Fatalf("stage after lizard = %d", got)
	}
	h.totr.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: totrAltarID})
	if got := h.lastStart(t).Variant; got != "another-expedition-inspecting-the-unstable-altar" {
		t.Fatalf("altar variant = %q", got)
	}
	h.totr.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: totrVoiceNPCID, StepID: totrAltarVoiceMsg, Kind: "message"})
	if got := h.totr.quest.GetStage(p); got != totrStageAltarInspected {
		t.Fatalf("stage after altar = %d", got)
	}

	// Duffy, cave Duffy, Gnosi, Lord.
	h.totr.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 8163, Text: "Well in that case, we'll go take a look."})
	if got := h.totr.quest.GetStage(p); got != totrStageDuffyReturned {
		t.Fatalf("stage after duffy return = %d", got)
	}
	h.totr.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 8007, Text: "I'd recommend you talk to Gnosi next."})
	if got := h.totr.quest.GetStage(p); got != totrStageDuffyCave {
		t.Fatalf("stage after cave duffy = %d", got)
	}
	h.totr.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 8006, Text: "Will do, see you later."})
	if got := h.totr.quest.GetStage(p); got != totrStageGnosiTold {
		t.Fatalf("stage after gnosi = %d", got)
	}
	h.totr.handleDialogueLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: 11038, Text: "Eugh, so much walking. Fine, I'll go see Phileas."})
	if got := h.totr.quest.GetStage(p); got != totrStageLordTold {
		t.Fatalf("stage after lord told = %d", got)
	}

	// Trashed house, then completion at the Lord.
	h.totr.handleHouseZoneEnter(&plugins.ZoneEvent{Player: p})
	if got := h.totr.quest.GetStage(p); got != totrStageHomeTrashed {
		t.Fatalf("stage after house = %d", got)
	}
	if got := h.lastStart(t).Variant; got != "finishing-up-entering-phileas-home" {
		t.Fatalf("house variant = %q", got)
	}
	before := p.Skills().Experience(game.SkillMining)
	complete := &game.NpcDialogueActionEvent{
		Player: p, NPCID: 11038, StepID: totrCompleteAction}
	h.totr.handleAction(complete)
	if !complete.Handled || !h.totr.quest.IsComplete(p) {
		t.Fatal("quest not complete")
	}
	if got := p.Skills().Experience(game.SkillMining) - before; got != totrMiningXP {
		t.Fatalf("mining xp = %d, want 1500", got)
	}
	if got := p.Inventory().GetAmount(coinsItemID); got != totrCoinsReward {
		t.Fatalf("coins = %d, want 8000", got)
	}
	if !k132aHeld(p, totrHistoryPageID) {
		t.Fatal("History and Hearsay not rewarded")
	}
	if sess.varbitStat[totrRewardVarbit] != 1 {
		t.Fatal("reward varbit not set")
	}
	lines := h.totr.journal(p, h.totr.quest, totrStageComplete, nil)
	if lines[len(lines)-1] != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("complete journal tail = %v", lines)
	}
}

func TestTaleOfTheRighteousSpawnsAndTeleports(t *testing.T) {
	h := newK132aHarness(t)
	p, _ := totrReadyPlayer(h, "totrspawns")

	// Phileas spawns at login, removed once the house is
	// trashed stage arrives.
	h.totr.handleLogin(&plugins.PlayerLoginEvent{Player: p})
	phileas := h.totr.phileasSpawns[p]
	if phileas == nil || phileas.ID != totrPhileasSpawn {
		t.Fatalf("phileas spawn = %v", phileas)
	}
	h.totr.quest.SetStage(p, totrStageLordTold)
	h.totr.ensurePhileas(p)
	if h.totr.phileasSpawns[p] != nil || len(h.removed) != 1 {
		t.Fatal("phileas not removed at lord-told stage")
	}

	// Archeio click and dialogue action both land in the
	// archive; the prison portal too.
	if !h.totr.handleArcheioTeleport(&plugins.NpcInteractionEvent{
		Player: p, NpcID: totrArcheioNPCID, ClickType: 3}) {
		t.Fatal("archeio teleport not claimed")
	}
	if p.Location() != totrArchiveLanding {
		t.Fatalf("archive landing = %v", p.Location())
	}
	p.SetLocation(totrPrisonLanding)
	h.totr.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: totrPrisonPortalID})
	if p.Location() != totrArchiveLanding {
		t.Fatalf("portal landing = %v", p.Location())
	}

	// Cave rope claim climbs out.
	h.totr.quest.SetStage(p, totrStageRopeAttached)
	p.SetLocation(totrCaveLanding)
	h.totr.ensureCaveNpcs(p)
	if h.totr.caveLizards[p] == nil {
		t.Fatal("lizard not spawned in cave")
	}
	h.totr.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: totrCaveRopeID})
	if p.Location() != totrCreviceSurface {
		t.Fatalf("rope climb landing = %v", p.Location())
	}
	if h.totr.caveLizards[p] != nil {
		t.Fatal("lizard not cleared on climb out")
	}
}

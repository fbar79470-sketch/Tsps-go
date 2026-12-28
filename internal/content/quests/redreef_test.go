package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestPhase164RedReefFullRun(t *testing.T) {
	h := newP164aHarness(t)
	p, _ := newTestPlayer("reeftest")
	reef := h.reef

	// Requirements gate, then start.
	hook := &game.NpcDialogueHookEvent{
		Player: p, NPCID: reefRaleyNPC, Hook: reefStartHook,
	}
	reef.handleStartHook(hook)
	if reef.stage(p) != 0 {
		t.Fatal("started without requirements")
	}
	p164aSetLevel(p, game.SkillSailing, reefSailingReq)
	p164aSetLevel(p, game.SkillSmithing, reefSmithingReq)
	h.completeStub(p, "troubled_tortugans")
	reef.handleStartHook(hook)
	if reef.stage(p) != reefStageStarted {
		t.Fatalf("stage after start = %d", reef.stage(p))
	}

	// Ask around town, Katt lets us in, find Floopa.
	p164aVariant(reef.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: reefGuppaNPC}))
	if reef.stage(p) != reefStageGroveKnown {
		t.Fatalf("stage after town = %d", reef.stage(p))
	}
	p164aVariant(reef.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: reefKattNPC}))
	if reef.stage(p) != reefStageGroveIn {
		t.Fatalf("stage after Katt variant = %d", reef.stage(p))
	}
	reef.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: reefKattNPC, Text: "Very well, you may head on in.",
	})
	if reef.stage(p) != reefStageFloopa {
		t.Fatalf("stage after Katt line = %d", reef.stage(p))
	}
	reef.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: reefFloopaGroveNPC, Text: "Good luck!",
	})
	if reef.stage(p) != reefStageRedRock {
		t.Fatalf("stage after Floopa = %d", reef.stage(p))
	}

	// Red Rock zone, receptionist, four display cases.
	reef.handleRedRockEnter(&plugins.ZoneEvent{Player: p})
	if reef.stage(p) != reefStageMeetReady {
		t.Fatalf("stage at Red Rock = %d", reef.stage(p))
	}
	p164aVariant(reef.selectVariant(&plugins.NpcDialogueContext{
		Player: p, NpcID: reefReceptionistNPC,
	}))
	if reef.stage(p) != reefStageMeetSet {
		t.Fatalf("stage after receptionist = %d", reef.stage(p))
	}
	for _, display := range reefDisplayCases {
		reef.handleObjectInteraction(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: display.objectID,
		})
	}
	if reef.stage(p) != reefStageDisplays || !reef.displaysDone(p) {
		t.Fatal("display cases not complete")
	}

	// Paxton tasks us; sink both pirate ships (map form of
	// sailing:ship-sunk; the struct form is reflection-read).
	p164aVariant(reef.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: reefPaxtonNPC}))
	if reef.stage(p) != reefStageTasked {
		t.Fatalf("stage after Paxton = %d", reef.stage(p))
	}
	reef.handleShipSunk(map[string]any{"player": p, "ship": reefPirateShipIDs[0]})
	if reef.stage(p) != reefStageTasked || reefPopcount(reef.sunkMask(p)) != 1 {
		t.Fatal("first sinking not recorded")
	}
	reef.handleShipSunk(map[string]any{"player": p, "ship": reefPirateShipIDs[1]})
	if reef.stage(p) != reefStageShipsSunk {
		t.Fatalf("stage after sinking = %d", reef.stage(p))
	}

	// Land at Last Light, kill the six crew, then Bethel.
	reef.handleLastLightEnter(&plugins.ZoneEvent{Player: p})
	if reef.stage(p) != reefStageKillCrew {
		t.Fatalf("stage on Last Light = %d", reef.stage(p))
	}
	state := reef.spawnState(p)
	if len(state.pirates) != 6 {
		t.Fatalf("pirates spawned = %d, want 6", len(state.pirates))
	}
	for len(state.pirates) > 0 {
		npc := state.pirates[0]
		reef.handleNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: npc, NpcID: npc.ID})
	}
	if reef.stage(p) != reefStageCrewDead {
		t.Fatalf("stage after crew = %d", reef.stage(p))
	}
	state = reef.spawnState(p)
	if state.bethel == nil {
		t.Fatal("Bethel not spawned")
	}
	// Bethel sweep: nine process ticks arm it, two more land.
	p.SetLocation(reefBethelTile)
	for i := 0; i < 9; i++ {
		reef.bethelProcess(p)
	}
	h.tick(3)
	reef.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: state.bethel, NpcID: reefBethelNPC,
	})
	if reef.stage(p) != reefStageBethelDead {
		t.Fatalf("stage after Bethel = %d", reef.stage(p))
	}

	// Paxton again, Spencer, gear, dive.
	p164aVariant(reef.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: reefPaxtonNPC}))
	if reef.stage(p) != reefStageZenith {
		t.Fatalf("stage after Paxton return = %d", reef.stage(p))
	}
	p164aVariant(reef.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: reefSpencerNPC}))
	if reef.stage(p) != reefStageAboard {
		t.Fatalf("stage aboard = %d", reef.stage(p))
	}
	reef.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: reefSpencerNPC, StepID: "Wq1UDW",
	})
	if !p81Has(p, reefHelmetItem, 1) || !p81Has(p, reefApparatusItem, 1) {
		t.Fatal("diving gear not granted")
	}
	reef.handleChoice(&game.NpcDialogueChoiceEvent{
		Player: p, NPCID: reefSpencerNPC, Option: reefDiveOption,
	})
	if reef.stage(p) != reefStageDiving || p.Location() != reefSeabedTile {
		t.Fatal("dive did not land on seabed")
	}

	// Dredger -> lobster -> repair -> report -> surface.
	reef.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: reefDredgerBaseObj,
	})
	state = reef.spawnState(p)
	if state.lobster == nil {
		t.Fatal("lobster not spawned")
	}
	reef.handleNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: state.lobster, NpcID: reefLobsterNPC,
	})
	if reef.stage(p) != reefStageDredger2 {
		t.Fatalf("stage after lobster = %d", reef.stage(p))
	}
	reef.handleObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: reefDredgerRepairObj,
	})
	reef.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: reefSpencerNPC, StepID: "A1Ua7w",
	})
	if reef.stage(p) != reefStageReportEast {
		t.Fatalf("stage after repair = %d", reef.stage(p))
	}
	reef.handleAction(&game.NpcDialogueActionEvent{
		Player: p, NPCID: reefSpencerNPC, StepID: "NpiI3y",
	})
	if reef.stage(p) != reefStageSurface || p.Location() != reefSpencerSurfTile {
		t.Fatal("surface return wrong")
	}
	reef.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: reefSpencerNPC, Text: reefSurfaceLine,
	})
	if reef.stage(p) != reefStageReturn {
		t.Fatalf("stage after plan = %d", reef.stage(p))
	}

	// Finale: gift line arms, end step completes.
	sailingBefore := p.Skills().Experience(game.SkillSailing)
	reef.handleLine(&game.NpcDialogueLineEvent{
		Player: p, NPCID: reefRaleyNPC, Text: reefGiftLine,
	})
	end := &game.NpcDialogueActionEvent{Player: p, NPCID: reefRaleyNPC}
	end.Step.Type = "end"
	reef.handleAction(end)
	if reef.stage(p) != reefStageComplete || !p81Has(p, reefSchematicItem, 1) {
		t.Fatal("quest not completed with schematic")
	}
	if got := p.Skills().Experience(game.SkillSailing) - sailingBefore; got != reefSailingXP {
		t.Fatalf("Sailing XP = %d, want %d", got, reefSailingXP)
	}
	if lines := reef.buildJournal(p, reef.quest, reef.stage(p), nil); len(lines) == 0 ||
		!strings.Contains(lines[len(lines)-1], "QUEST COMPLETE") {
		t.Fatalf("complete journal = %v", lines)
	}

	// Migration: an old-scale stage moves on login.
	p2, _ := newTestPlayer("reefold")
	p2.SetAttribute(stageAttribute("the_red_reef"), 16)
	reef.handleLogin(&plugins.PlayerLoginEvent{Player: p2})
	if reef.stage(p2) != reefStageTasked {
		t.Fatalf("migrated stage = %d, want %d", reef.stage(p2), reefStageTasked)
	}
}

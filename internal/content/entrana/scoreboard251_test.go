package entrana

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 251: boardings, returns and refusals count
// lifetime; the scoreboard reports live admissibility.
func TestEntranaScoreboard251(t *testing.T) {
	p, e := newEntranaPlayer()
	board := e.entranaScoreboard251(p)
	if board["boardings"] != 0 || board["admissible"] != true {
		t.Fatalf("fresh board = %v", board)
	}
	// Refused boarding (impling jar) counts a refusal,
	// no boarding.
	p.Inventory().Adds(3, 1)
	ev := &game.NpcDialogueActionEvent{
		Player: p, NPCID: 1165, StepID: boardAction}
	e.dialogueAction(ev)
	board = e.entranaScoreboard251(p)
	if board["refusals"] != 1 || board["boardings"] != 0 ||
		board["lastRefusalReason"] != "jar" ||
		board["admissible"] != false ||
		board["refusalReason"] != "jar" {
		t.Fatalf("after refusal board = %v", board)
	}
	// Clean boarding and return count lifetime.
	p.Inventory().DeleteNumber(3, 1)
	ev = &game.NpcDialogueActionEvent{
		Player: p, NPCID: 1165, StepID: boardAction}
	e.dialogueAction(ev)
	ret := &game.NpcDialogueActionEvent{
		Player: p, NPCID: 1168, StepID: returnAction}
	e.dialogueAction(ret)
	board = e.entranaScoreboard251(p)
	if board["boardings"] != 1 || board["returns"] != 1 ||
		board["boarded"] != true ||
		board["admissible"] != true {
		t.Fatalf("after crossing board = %v", board)
	}
	if line := e.entranaScoreboardLine251(p); line == "" {
		t.Fatal("empty scoreboard line")
	}
	if nilBoard := e.entranaScoreboard251(nil); nilBoard["boardings"] != 0 {
		t.Fatalf("nil board = %v", nilBoard)
	}
}

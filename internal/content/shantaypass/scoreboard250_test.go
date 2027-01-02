package shantaypass

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 250: Shantay Pass scoreboard.

func TestShantayScoreboard250(t *testing.T) {
	h := newHarness(game.Location{X: 3303, Y: 3117})
	board := h.s.shantayScoreboard250(h.p)
	if board["crossings"] != 0 || board["atGate"] != true ||
		board["canEnterDesert"] != false ||
		board["passPrice"] != fine || board["membersWorld"] != true {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Refused crossing (no pass) counts nothing.
	if !h.s.goThrough(&plugins.ObjectInteractionEvent{Player: h.p}) {
		t.Fatal("goThrough refused")
	}
	h.tick(2)
	if board = h.s.shantayScoreboard250(h.p); board["crossings"] != 0 {
		t.Fatalf("refused counted: %v", board)
	}
	// Buying a pass counts; crossing south takes it.
	h.give(coinsID, 20)
	h.s.dialogueAction(actionEvent(h.p, "message", purchaseMessage))
	h.p.SetAttribute(warningsAttribute, warningOff)
	if !h.s.goThrough(&plugins.ObjectInteractionEvent{Player: h.p}) {
		t.Fatal("goThrough refused")
	}
	h.tick(3)
	board = h.s.shantayScoreboard250(h.p)
	if board["crossings"] != 1 || board["desertEntries"] != 1 ||
		board["desertExits"] != 0 || board["passesBought"] != 1 ||
		board["passesTaken"] != 1 || board["passesHeld"] != 0 ||
		board["lastCrossing"] != "desert" ||
		board["warningOff"] != true {
		t.Fatalf("scoreboard = %v", board)
	}
	// Crossing back north is free and counts as an exit.
	if !h.s.goThrough(&plugins.ObjectInteractionEvent{Player: h.p}) {
		t.Fatal("return goThrough refused")
	}
	h.tick(3)
	board = h.s.shantayScoreboard250(h.p)
	if board["crossings"] != 2 || board["desertExits"] != 1 ||
		board["lastCrossing"] != "north" {
		t.Fatalf("scoreboard after return = %v", board)
	}
	// Jailing, fine and escape count lifetime.
	h.s.lockUp(h.p)
	h.s.dialogueAction(actionEvent(h.p, "message", handOverMessage))
	h.tick(3)
	board = h.s.shantayScoreboard250(h.p)
	if board["jailings"] != 1 || board["finesPaid"] != 1 ||
		board["jailed"] != true || board["inShantayCell"] != true {
		t.Fatalf("jailed scoreboard = %v", board)
	}
	h.p.SetLocation(game.Location{X: 3300, Y: 3124})
	cellArea("ShantayPassJail", shantayCell, jailedAttribute).
		PostLeaveHook(h.p, false)
	board = h.s.shantayScoreboard250(h.p)
	if board["escapes"] != 1 || board["escaped"] != true ||
		board["jailed"] != false {
		t.Fatalf("escaped scoreboard = %v", board)
	}
	line := h.s.shantayScoreboardLine250(h.p)
	if !strings.Contains(line, "2 crossing(s) lifetime") ||
		!strings.Contains(line, "1 into the desert, 1 back") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := h.s.shantayScoreboard250(nil); board["crossings"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

package eagletransport

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 249: Eagle Transport scoreboard.

func TestEagleScoreboard249(t *testing.T) {
	h := newHarness()
	p, _ := h.playerAt(peakArrive)
	board := h.s.eagleScoreboard249(p)
	if board["flights"] != 0 || board["eyriesTotal"] != 3 ||
		board["destinationsTotal"] != 4 ||
		board["currentEyrie"] != "peak" || board["atEyrie"] != true ||
		board["questComplete"] != true || board["ropeHeld"] != true {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Refused departure (no rope) counts nothing.
	noRope, _ := h.playerAt(peakArrive)
	noRope.Inventory().SetItem(0, game.NewItem(-1, 0))
	eagle := npcAt(1488, game.Location{X: 2023, Y: 4961, Z: 3})
	h.s.fly(noRope, eagle)
	if board = h.s.eagleScoreboard249(noRope); board["flights"] != 0 ||
		board["ropeHeld"] != false {
		t.Fatalf("refused counted: %v", board)
	}
	// Outbound departure counts flight and route.
	if !h.s.fly(p, eagle) {
		t.Fatal("fly not claimed")
	}
	board = h.s.eagleScoreboard249(p)
	if board["flights"] != 1 || board["outboundFlights"] != 1 ||
		board["returnFlights"] != 0 ||
		board["lastFrom"] != "peak" || board["lastTo"] != "jungle" ||
		board["travelling"] != true {
		t.Fatalf("scoreboard = %v", board)
	}
	h.flush()
	// Return departure counts the other way.
	back := npcAt(1492, game.Location{X: 2516, Y: 9322, Z: 0})
	if !h.s.fly(p, back) {
		t.Fatal("return fly not claimed")
	}
	h.flush()
	board = h.s.eagleScoreboard249(p)
	if board["flights"] != 2 || board["returnFlights"] != 1 ||
		board["lastFrom"] != "jungle" || board["lastTo"] != "peak" ||
		board["currentEyrie"] != "peak" {
		t.Fatalf("scoreboard after return = %v", board)
	}
	line := h.s.eagleScoreboardLine249(p)
	if !strings.Contains(line, "2 flight(s) lifetime") ||
		!strings.Contains(line, "1 out, 1 back") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := h.s.eagleScoreboard249(nil); board["flights"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

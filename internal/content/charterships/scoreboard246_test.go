package charterships

import (
	"strings"
	"testing"
)

// Phase 246: Charter Ships scoreboard.

func TestCharterScoreboard246(t *testing.T) {
	h := setup(t)
	h.giveCoins(5000)
	board := charterScoreboard246(h.p)
	if board["voyages"] != 0 || board["coinsSpent"] != 0 ||
		board["atPort"] != true || board["currentPort"] != "portsarim" ||
		board["destinationsTotal"] != 5 ||
		board["coinsHeld"] != 5000 {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Brimhaven open; Mos/Crandor gated, Tempestus never.
	if board["destinationsAvailable"] != 1 {
		t.Fatalf("available = %v, want 1", board["destinationsAvailable"])
	}
	// Unpaid fare counts nothing.
	rows := destinations()
	sail(h.p, rows[1], 9999, false) // fare mismatch: re-ask, no pay
	if board = charterScoreboard246(h.p); board["voyages"] != 0 {
		t.Fatalf("unpaid counted: %v", board)
	}
	// Paid fare counts the voyage and coins lifetime.
	sail(h.p, rows[1], 1600, false)
	board = charterScoreboard246(h.p)
	if board["voyages"] != 1 || board["coinsSpent"] != 1600 ||
		board["previousDestination"] != 2 ||
		board["previousDestinationName"] != "Brimhaven" ||
		board["coinsHeld"] != 3400 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := charterScoreboardLine246(h.p)
	if !strings.Contains(line, "1 voyage(s)") ||
		!strings.Contains(line, "last sailed to Brimhaven") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := charterScoreboard246(nil); board["voyages"] != 0 ||
		board["atPort"] != false {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

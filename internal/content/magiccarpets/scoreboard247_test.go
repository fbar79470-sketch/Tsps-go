package magiccarpets

import (
	"strings"
	"testing"
)

// Phase 247: Magic Carpets scoreboard.

func TestCarpetScoreboard247(t *testing.T) {
	h := newHarness()
	board := h.s.carpetScoreboard247(h.p)
	if board["flights"] != 0 || board["currentFare"] != fareCoins ||
		board["currentStation"] != "shantay-pass" ||
		board["atStation"] != true ||
		board["destinationsFromHere"] != 2 ||
		board["stationsTotal"] != 8 || board["routesTotal"] != 12 {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Refused departure (short of the fare) counts nothing.
	h.giveCoins(50)
	h.s.depart(h.p, stationByKey("shantay-pass"), "pollnivneach-north")
	if board = h.s.carpetScoreboard247(h.p); board["flights"] != 0 {
		t.Fatalf("refused counted: %v", board)
	}
	// Paid departure counts the flight, fare and route.
	h.giveCoins(500)
	h.s.depart(h.p, stationByKey("shantay-pass"), "pollnivneach-north")
	board = h.s.carpetScoreboard247(h.p)
	if board["flights"] != 1 || board["coinsSpent"] != fareCoins ||
		board["freeFlights"] != 0 ||
		board["lastFrom"] != "shantay-pass" ||
		board["lastFromName"] != "Shantay Pass" ||
		board["lastTo"] != "pollnivneach-north" ||
		board["lastToName"] != "Pollnivneach" ||
		board["riding"] != true || board["coinsHeld"] != 300 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := h.s.carpetScoreboardLine247(h.p)
	if !strings.Contains(line, "1 flight(s) lifetime") ||
		!strings.Contains(line, "200 coin(s) in fares") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := h.s.carpetScoreboard247(nil); board["flights"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
	// A free (Desert diary) flight counts as free, no fare.
	free := newHarness()
	free.diary = true
	free.s.depart(free.p, stationByKey("shantay-pass"),
		"pollnivneach-north")
	board = free.s.carpetScoreboard247(free.p)
	if board["flights"] != 1 || board["freeFlights"] != 1 ||
		board["coinsSpent"] != 0 || board["currentFare"] != 0 {
		t.Fatalf("free scoreboard = %v", board)
	}
}

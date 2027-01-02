package castlewars

import (
	"path/filepath"
	"strings"
	"testing"
)

// Phase 240: Castle Wars scoreboard command.

func TestCastleWarsScoreboard240(t *testing.T) {
	s := newTestState()
	s.sup().scoreboardFile = filepath.Join(t.TempDir(),
		"saves", "castle-wars-scoreboard.json")
	p, _ := newTestPlayer("phase240cw")

	board := s.scoreboard240(p)
	if board["games"] != 0 || board["ticketsEarned"] != 0 ||
		board["ties"] != 0 {
		t.Fatalf("empty scoreboard = %v", board)
	}

	// Tickets count lifetime; spending them (inventory
	// emptied) does not erase the record.
	noteTickets240(p, 3)
	noteTickets240(p, 2)
	noteTickets240(p, 0)
	noteTickets240(nil, 5)
	p.Inventory().Adds(itemCastleWarsTicket, 5)
	p.Inventory().DeleteNumber(itemCastleWarsTicket, 5)
	p.SetAttribute(scoreboardGamesKey, 4)
	p.SetAttribute(scoreboardWinsKey, 2)
	p.SetAttribute(scoreboardLossesKey, 1)

	board = s.scoreboard240(p)
	if board["games"] != 4 || board["wins"] != 2 ||
		board["losses"] != 1 || board["ties"] != 1 ||
		board["ticketsCarried"] != 0 ||
		board["ticketsEarned"] != 5 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := s.scoreboardLine240(p)
	if !strings.Contains(line, "4 game(s), 2 won, 1 lost, 1 tied") ||
		!strings.Contains(line, "5 earned lifetime") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := s.scoreboard240(nil); board["games"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

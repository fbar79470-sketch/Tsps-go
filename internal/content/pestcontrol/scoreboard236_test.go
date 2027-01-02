package pestcontrol

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 236: Pest Control scoreboard + wins counter.

func TestPestControlScoreboard236(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{Plugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase236pest",
		game.Location{X: 2657, Y: 2639})
	setPoints(p, 250)
	// Rewarded wins count lifetime; no counter existed
	// before.
	noteWin236(p)
	noteWin236(p)
	noteWin236(nil)

	board := scoreboard236(p)
	if board["points"] != 250 ||
		board["pointsCap"] != maxCommendations ||
		board["wins"] != 2 ||
		board["inMatch"] != false ||
		board["waitingBoat"] != "" {
		t.Fatalf("scoreboard = %v", board)
	}
	line := scoreboardLine236(p)
	if !strings.Contains(line, "250/4000 commendation") ||
		!strings.Contains(line, "2 win(s)") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// Waiting and in-match states render; spending points
	// does not erase wins.
	p.SetAttribute(waitingBoatAttr, "veteran")
	if board := scoreboard236(p); board["waitingBoat"] != "veteran" ||
		!strings.Contains(scoreboardLine236(p),
			"Waiting on the veteran boat") {
		t.Fatalf("waiting scoreboard = %v", board)
	}
	p.SetAttribute(matchAttr, &match{})
	setPoints(p, 0)
	if board := scoreboard236(p); board["inMatch"] != true ||
		board["wins"] != 2 ||
		!strings.Contains(scoreboardLine236(p), "In a match") {
		t.Fatalf("match scoreboard = %v", board)
	}
	// A float64 wins value (save round-trip) still reads.
	p.SetAttribute(winsAttr236, float64(7))
	if board := scoreboard236(p); board["wins"] != 7 {
		t.Fatalf("float wins scoreboard = %v", board)
	}
	if board := scoreboard236(nil); board["points"] != 0 ||
		board["wins"] != 0 || board["inMatch"] != false {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

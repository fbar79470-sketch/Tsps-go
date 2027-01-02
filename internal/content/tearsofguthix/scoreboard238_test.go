package tearsofguthix

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 238: Tears of Guthix scoreboard.

func TestTearsScoreboard238(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{Plugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase238tears",
		game.Location{X: 3222, Y: 3218})

	board := scoreboard238(p)
	if board["visits"] != 0 || board["tearsCollected"] != 0 ||
		board["lastVisitDay"] != int64(0) {
		t.Fatalf("empty scoreboard = %v", board)
	}

	// Drinking counts visits and tears lifetime; the
	// counters never moved before, and a zero-tear drink
	// still counts the visit.
	noteDrink238(p, 180)
	noteDrink238(p, 0)
	noteDrink238(nil, 50)
	p.SetAttribute(personalBestAttribute, 180)
	p.SetAttribute(storiesAttribute, 3)
	p.SetAttribute(lastVisitAttribute, map[string]any{
		"day": int64(20000), "questPoints": 100,
		"totalXp": 500000,
	})

	board = scoreboard238(p)
	if board["visits"] != 2 ||
		board["tearsCollected"] != 180 ||
		board["personalBest"] != 180 ||
		board["stories"] != 3 ||
		board["lastVisitDay"] != int64(20000) {
		t.Fatalf("scoreboard = %v", board)
	}
	line := scoreboardLine238(p)
	if !strings.Contains(line, "2 visit(s)") ||
		!strings.Contains(line,
			"180 tear(s) collected lifetime") ||
		!strings.Contains(line, "personal best 180") ||
		!strings.Contains(line, "3 stor(ies) told to Juna") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := scoreboard238(nil); board["visits"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

package shootingstars

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 240: Shooting Stars scoreboard.

func TestShootingStarsScoreboard240(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{Plugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase240stars",
		game.Location{X: 3222, Y: 3218})

	board := shared.scoreboard240(p)
	if board["stardustEarned"] != 0 || board["successes"] != 0 ||
		board["starsFound"] != 0 {
		t.Fatalf("empty scoreboard = %v", board)
	}

	// Successful attempts count lifetime dust; spending it
	// does not erase the record.
	noteDust240(p, 1)
	noteDust240(p, 2)
	noteDust240(p, 0)
	noteDust240(nil, 5)
	p.SetAttribute(StarsFoundAttribute, 3)
	shared.setBonusDust(p, 40)

	board = shared.scoreboard240(p)
	if board["stardustEarned"] != 3 || board["successes"] != 2 ||
		board["starsFound"] != 3 || board["bonusDust"] != 40 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := shared.scoreboardLine240(p)
	if !strings.Contains(line, "3 mined lifetime over 2 successful") ||
		!strings.Contains(line, "3 star(s) personally found") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := shared.scoreboard240(nil); board["successes"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

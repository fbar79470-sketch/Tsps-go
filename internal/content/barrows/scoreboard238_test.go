package barrows

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 238: Barrows scoreboard.

func TestBarrowsScoreboard238(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{Plugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase238barrows",
		game.Location{X: 3565, Y: 3288})

	// Asking before any run reports zeroes and starts
	// no run.
	board := scoreboard238(p)
	if board["chests"] != 0 || board["tunnel"] != -1 ||
		board["brothersTotal"] != 6 {
		t.Fatalf("empty scoreboard = %v", board)
	}
	if p.GetAttribute(attribute) != nil {
		t.Fatal("scoreboard started a run")
	}

	// Looting counts the run's points and kills lifetime;
	// the counters never moved before.
	s := testState(238)
	r := s.freshRun(41)
	r.points, r.kills = 880, 23
	r.killed = []int{0, 1, 2, 3, 4, 5}
	noteChest238(p, r)
	r2 := s.freshRun(42)
	r2.points, r2.kills = 120, 4
	noteChest238(p, r2)
	noteChest238(p, nil)
	noteChest238(nil, r2)
	s.saveRun(p, r2)

	board = scoreboard238(p)
	if board["chests"] != 42 ||
		board["pointsEarned"] != 1000 ||
		board["killsEarned"] != 27 ||
		board["points"] != 120 || board["kills"] != 4 ||
		board["brothersKilled"] != 0 ||
		board["looted"] != false {
		t.Fatalf("scoreboard = %v", board)
	}
	line := scoreboardLine238(p)
	if !strings.Contains(line, "42 chest(s) looted") ||
		!strings.Contains(line,
			"1000 reward point(s) and 27 tunnel kill(s) earned lifetime") ||
		!strings.Contains(line, "This run: 120 point(s)") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// A looted run says so; lifetime totals stand.
	r2.looted = true
	s.saveRun(p, r2)
	if line := scoreboardLine238(p); !strings.Contains(
		line, "This run's chest is looted.") {
		t.Fatalf("looted line = %q", line)
	}
	if board := scoreboard238(nil); board["chests"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

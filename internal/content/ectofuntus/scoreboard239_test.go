package ectofuntus

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 239: Ectofuntus scoreboard.

func TestEctofuntusScoreboard239(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{Plugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase239ecto",
		game.Location{X: 3660, Y: 3520})

	board := shared.scoreboard239(p)
	if board["tokens"] != 0 || board["tokensCap"] != 1000 ||
		board["tokensEarned"] != 0 || board["worships"] != 0 {
		t.Fatalf("empty scoreboard = %v", board)
	}

	// Worships count lifetime tokens; claiming zeroes the
	// unclaimed count but not the record.
	for range 4 {
		noteWorship239(p)
	}
	noteWorship239(nil)
	shared.setTokens(p, 20)
	shared.setTokens(p, 0) // claimed
	shared.setGrinder(p, GrinderBin, 526)

	board = shared.scoreboard239(p)
	if board["tokens"] != 0 || board["tokensEarned"] != 20 ||
		board["worships"] != 4 ||
		board["grinderStatus"] != GrinderBin ||
		board["grinderBone"] != 526 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := shared.scoreboardLine239(p)
	if !strings.Contains(line, "0 unclaimed ecto-token(s) of 1000") ||
		!strings.Contains(line, "20 earned lifetime over 4 worship(s)") ||
		!strings.Contains(line, "Crushed bones wait") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := shared.scoreboard239(nil); board["tokens"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

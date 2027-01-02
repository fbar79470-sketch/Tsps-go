package treasuretrails

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 239: Treasure Trails scoreboard.

func TestTreasureTrailsScoreboard239(t *testing.T) {
	hub := plugins.NewHub(
		[]plugins.Plugin{BeginnerTreasureTrailsPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase239clues",
		game.Location{X: 3200, Y: 3200})

	board := scoreboard239(p)
	if board["total"] != 0 || board["beginner"] != 0 ||
		board["master"] != 0 || board["stashBuilt"] != 0 {
		t.Fatalf("empty scoreboard = %v", board)
	}

	p.SetAttribute(completedAttr(tierByName("beginner")), 10)
	p.SetAttribute(completedAttr(tierByName("easy")), 25)
	p.SetAttribute(completedAttr(tierByName("master")), 2)
	p.SetAttribute(stashBuiltAttr, []int{101, 102, 103})

	board = scoreboard239(p)
	if board["total"] != 37 || board["beginner"] != 10 ||
		board["easy"] != 25 || board["hard"] != 0 ||
		board["master"] != 2 || board["stashBuilt"] != 3 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := scoreboardLine239(p)
	if !strings.Contains(line, "37 casket(s) completed total") ||
		!strings.Contains(line, "Beginner 10") ||
		!strings.Contains(line, "Master 2") ||
		!strings.Contains(line, "3 STASH unit(s) built") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := scoreboard239(nil); board["total"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

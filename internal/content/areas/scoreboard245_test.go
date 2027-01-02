package areas

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 245: Motherlode Mine scoreboard.

func TestMotherlodeScoreboard245(t *testing.T) {
	p, _ := mlPlayer(game.Location{X: 3750, Y: 5660, Z: 0})
	board := motherlodeScoreboard245(p)
	if board["nuggets"] != 0 || board["nuggetsCollected"] != 0 ||
		board["sackTotal"] != 0 ||
		board["sackCapacity"] != mlSackCapacity ||
		board["unlocksOwned"] != 0 ||
		board["nextUnlock"] != "upper hopper" ||
		board["nuggetsToNextUnlock"] != 50 ||
		board["inMine"] != true {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Read-only: asking creates no mine state.
	if p.GetAttribute(mlStateAttribute) != nil {
		t.Fatalf("scoreboard created mine state")
	}
	p.Inventory().Adds(mlGoldenNugget, 80)
	p.SetAttribute(mlNuggetsCollectedAttribute, 130)
	mlSave(p, mlPlayerState{
		sack:       map[string]int{"nugget": 3, "coal": 10},
		machine:    []string{"coal", "coal"},
		held:       []string{"coal"},
		upperLevel: true,
	})
	board = motherlodeScoreboard245(p)
	if board["nuggets"] != 80 || board["nuggetsCollected"] != 130 ||
		board["sackTotal"] != 13 || board["nuggetsInSack"] != 3 ||
		board["sackSpace"] != mlSackCapacity-15 ||
		board["payDirtHeld"] != 1 || board["payDirtWashing"] != 2 ||
		board["upperLevel"] != true || board["unlocksOwned"] != 1 ||
		board["nextUnlock"] != "upper hopper" ||
		board["nuggetsToNextUnlock"] != 0 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := motherlodeScoreboardLine245(p)
	if !strings.Contains(line, "80 golden nugget(s) held") ||
		!strings.Contains(line, "next unlock upper hopper") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := motherlodeScoreboard245(nil); board["nuggets"] != 0 ||
		board["inMine"] != false {
		t.Fatalf("nil scoreboard = %v", board)
	}
	// Searching the sack counts the nuggets collected
	// lifetime (3 in the sack above).
	c, _ := mlTestCtx()
	if !c.searchSack(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: mlSack,
	}) {
		t.Fatalf("searchSack not handled")
	}
	if got := mlAttrNumber(p.GetAttribute(mlNuggetsCollectedAttribute)); got != 133 {
		t.Fatalf("nuggets collected = %d, want 133", got)
	}
	if got := mlNuggets(p); got != 83 {
		t.Fatalf("nuggets held = %d, want 83", got)
	}
}

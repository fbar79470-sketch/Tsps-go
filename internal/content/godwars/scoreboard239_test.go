package godwars

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 239: God Wars Dungeon scoreboard.

func TestGodWarsScoreboard239(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{Plugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p := game.NewPlayer("phase239godwars",
		game.Location{X: 2871, Y: 5319})

	board := scoreboard239(p)
	if board["totalKills"] != 0 || board["essenceEarned"] != 0 ||
		board["doorEssenceRequired"] != 40 ||
		board["bandosKills"] != 0 {
		t.Fatalf("empty scoreboard = %v", board)
	}

	// Follower kills count lifetime essence; the entry
	// reset wipes current essence but not the record.
	for range 45 {
		noteEssence239(p)
	}
	noteEssence239(nil)
	bandos := factionByKey("bandos")
	setEssence(p, bandos, 40)
	p.SetAttribute(killsAttribute("bandos"), 12)
	p.SetAttribute(killsAttribute("zamorak"), 3)
	setEssence(p, ancientGod, 7)
	resetEssence(p)

	board = scoreboard239(p)
	if board["essenceEarned"] != 45 ||
		board["totalKills"] != 15 ||
		board["bandosKills"] != 12 ||
		board["bandosEssence"] != 0 ||
		board["zamorakKills"] != 3 ||
		board["ancientEssence"] != 0 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := scoreboardLine239(p)
	if !strings.Contains(line, "15 general kill(s) total") ||
		!strings.Contains(line, "45 essence earned lifetime") ||
		!strings.Contains(line, "Bandos 12 kill(s), 0 essence") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := scoreboard239(nil); board["totalKills"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

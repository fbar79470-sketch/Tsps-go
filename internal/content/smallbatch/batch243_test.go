package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 243: PvP scoreboard.

func TestPvpScoreboard243(t *testing.T) {
	p := game.NewPlayer("phase243pvp",
		game.Location{X: 3200, Y: 3200, Z: 0})
	board := pvpScoreboard243(p)
	if board["playerKills"] != 0 ||
		board["totalKills"] != 0 ||
		board["totalDeaths"] != 0 ||
		board["elo"] != pvpInitialElo {
		t.Fatalf("empty scoreboard = %v", board)
	}
	p.SetAttribute(pvpPlayerKillsAttr, 7)
	p.SetAttribute(pvpBotKillsAttr, 3)
	p.SetAttribute(pvpDeathsAttr, 2)
	p.SetAttribute(pvpBotDeathsAttr, 1)
	p.SetAttribute(pvpOtherDeathsAttr, 4)
	p.SetAttribute(pvpEloAttr, 1048)
	p.SetAttribute(pvpKillstreakAttr, 5)
	board = pvpScoreboard243(p)
	if board["totalKills"] != 10 ||
		board["totalDeaths"] != 7 ||
		board["kdr"] != 3.5 ||
		board["elo"] != 1048 ||
		board["killstreak"] != 5 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := pvpScoreboardLine243(p)
	if !strings.Contains(line, "7 player kill(s)") ||
		!strings.Contains(line, "KDR 3.50") ||
		!strings.Contains(line, "Elo 1048") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := pvpScoreboard243(nil); board["elo"] !=
		pvpInitialElo || board["totalKills"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

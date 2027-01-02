package dwarfcannon

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 249: Dwarf Cannon scoreboard.

func TestCannonScoreboard249(t *testing.T) {
	h := newHarness(t)
	p, _ := h.player("scoreboard249", centre)
	board := h.s.cannonScoreboard249(p)
	if board["setups"] != 0 || board["shots"] != 0 ||
		board["placed"] != false || board["capacity"] != 30 {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Refused setup (no parts) counts nothing.
	h.s.setUp(p, 6)
	if board = h.s.cannonScoreboard249(p); board["setups"] != 0 {
		t.Fatalf("refused counted: %v", board)
	}
	// Completed setup counts once and reports the load.
	c := h.setUpWhole(t, p, kinds["plain"], 10)
	board = h.s.cannonScoreboard249(p)
	if board["setups"] != 1 || board["lastKind"] != "plain" ||
		board["placed"] != true || board["kind"] != "plain" ||
		board["stage"] != 4 || board["ballsLoaded"] != 10 ||
		board["steelLoaded"] != 10 || board["graniteLoaded"] != 0 {
		t.Fatalf("scoreboard = %v", board)
	}
	// A shot counts the ball and its rolled damage.
	npc := game.NewNPC(9999, game.Location{X: 3260, Y: 3270, Z: 0})
	npc.SetHitpoints(100)
	h.s.shoot(c, npc)
	board = h.s.cannonScoreboard249(p)
	if board["shots"] != 1 || board["steelShots"] != 1 ||
		board["graniteShots"] != 0 || board["ballsLoaded"] != 9 {
		t.Fatalf("scoreboard after shot = %v", board)
	}
	if dmg, _ := board["damageDealt"].(int); dmg < 0 || dmg > maxHitSteel {
		t.Fatalf("damageDealt = %v", board["damageDealt"])
	}
	line := h.s.cannonScoreboardLine249(p)
	if !strings.Contains(line, "1 setup(s), 1 shot(s) lifetime") ||
		!strings.Contains(line, "9 ball(s) loaded of 30") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := h.s.cannonScoreboard249(nil); board["shots"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

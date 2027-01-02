package magearena

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 244: Mage Arena scoreboard.

func TestMageArenaScoreboard244(t *testing.T) {
	s := newShared()
	p := game.NewPlayer("phase244mage",
		game.Location{X: 3105, Y: 3934, Z: 0})
	board := s.scoreboard244(p)
	if board["spellsUnlocked"] != 0 || board["spellsTotal"] != 3 ||
		board["castsRequired"] != 100 ||
		board["saradominCharges"] != 0 ||
		board["capeReceived"] != false ||
		board["remainsHeld"] != 0 || board["remainsTotal"] != 3 {
		t.Fatalf("empty scoreboard = %v", board)
	}
	p.SetAttribute(gods[0].counter, 100)
	p.SetAttribute(gods[1].counter, 37)
	p.SetAttribute(gods[2].counter, 250)
	p.SetAttribute(capeReceivedAttribute, true)
	p.SetAttribute(componentsAttribute, followers[0].bit|followers[2].bit)
	board = s.scoreboard244(p)
	if board["saradominCharges"] != 100 ||
		board["saradominUnlocked"] != true ||
		board["guthixCharges"] != 37 ||
		board["guthixUnlocked"] != false ||
		board["zamorakCharges"] != 100 ||
		board["spellsUnlocked"] != 2 ||
		board["capeReceived"] != true ||
		board["remainsHeld"] != 2 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := s.scoreboardLine244(p)
	if !strings.Contains(line, "2 of 3 god spell(s) unlocked") ||
		!strings.Contains(line, "Claws of Guthix 37/100") ||
		!strings.Contains(line, "Kolodion holds 2 of 3 remains") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := s.scoreboard244(nil); board["spellsUnlocked"] != 0 ||
		board["spellsTotal"] != 3 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

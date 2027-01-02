package fairyrings

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 243: Fairy Ring scoreboard.

func TestFairyRingScoreboard243(t *testing.T) {
	s := newState()
	for _, code := range []string{"BIP", "CKP", "DLQ"} {
		dest := game.Location{X: 3200, Y: 3200, Z: 0}
		r := &ring{code: code, destination: &dest}
		s.rings[code] = r
		s.ringsOrdered = append(s.ringsOrdered, r)
	}
	// A placeholder combination with no destination is
	// not a destination code.
	s.rings["ZZZ"] = &ring{code: "ZZZ"}
	s.ringsOrdered = append(s.ringsOrdered, s.rings["ZZZ"])

	p := game.NewPlayer("phase243fairy",
		game.Location{X: 3200, Y: 3200, Z: 0})
	board := s.scoreboard243(p)
	if board["codesUsed"] != 0 || board["codesTotal"] != 3 ||
		board["codesRemaining"] != 3 ||
		board["favourites"] != 0 ||
		board["favouritesMax"] != maxFavourites ||
		board["lastCode"] != "" {
		t.Fatalf("empty scoreboard = %v", board)
	}
	p.SetAttribute(usedCodesAttr, "BIP,CKP,BIP,ZZZ")
	p.SetAttribute(favouritesAttr, "BIP,,DLQ")
	p.SetAttribute(lastCodeAttr, "CKP")
	board = s.scoreboard243(p)
	if board["codesUsed"] != 2 ||
		board["codesRemaining"] != 1 ||
		board["favourites"] != 2 ||
		board["lastCode"] != "CKP" {
		t.Fatalf("scoreboard = %v", board)
	}
	line := s.scoreboardLine243(p)
	if !strings.Contains(line, "2 of 3 destination code(s) used") ||
		!strings.Contains(line, "last destination C K P") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := s.scoreboard243(nil); board["codesUsed"] != 0 ||
		board["codesTotal"] != 3 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

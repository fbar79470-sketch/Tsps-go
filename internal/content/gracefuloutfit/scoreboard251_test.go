package gracefuloutfit

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 251: a signature change onto a positive bonus
// counts one activation; unchanged restore calls count
// nothing; the full set counts separately.
func TestGracefulScoreboard251(t *testing.T) {
	s := newOutfit(nil)
	p := newTestPlayer()
	board := s.gracefulScoreboard251(p)
	if board["piecesWorn"] != 0 || board["bonusPercent"] != 0 ||
		board["activations"] != 0 {
		t.Fatalf("fresh board = %v", board)
	}
	// No bonus: restore calls count nothing.
	s.applyGracefulRunEnergy(p, 100)
	if got := s.gracefulScoreboard251(p)["activations"]; got != 0 {
		t.Fatalf("activations without outfit = %v", got)
	}
	equip(p, game.HeadSlot, hoodID)
	s.applyGracefulRunEnergy(p, 100)
	s.applyGracefulRunEnergy(p, 100) // unchanged signature
	board = s.gracefulScoreboard251(p)
	if board["activations"] != 1 || board["piecesWorn"] != 1 ||
		board["bonusPercent"] != 3 || board["bestPieces"] != 1 ||
		board["fullSet"] != false {
		t.Fatalf("one-piece board = %v", board)
	}
	equip(p, game.BodySlot, topID)
	equip(p, game.LegSlot, legsID)
	equip(p, game.HandsSlot, glovesID)
	equip(p, game.FeetSlot, bootsID)
	equip(p, game.CapeSlot, capeID)
	s.applyGracefulRunEnergy(p, 100)
	board = s.gracefulScoreboard251(p)
	if board["activations"] != 2 ||
		board["fullSetActivations"] != 1 ||
		board["piecesWorn"] != 6 || board["fullSet"] != true ||
		board["bonusPercent"] != 30 ||
		board["weightKg"] != -25.0 || board["bestPieces"] != 6 {
		t.Fatalf("full-set board = %v", board)
	}
	if line := s.gracefulScoreboardLine251(p); line == "" {
		t.Fatal("empty scoreboard line")
	}
	if nilBoard := s.gracefulScoreboard251(nil); nilBoard["piecesWorn"] != 0 {
		t.Fatalf("nil board = %v", nilBoard)
	}
}

package jewellery

import "testing"

// Phase 253: arrived teleports, spent charges and
// recharges count lifetime; the scoreboard reports live
// pieces by charge standing. A refused recharge counts
// nothing.
func TestJewelleryScoreboard253(t *testing.T) {
	h := setup(t)
	p, _ := player()
	board := jewelleryScoreboard253(p)
	if board["teleports"] != 0 || board["piecesHeld"] != 0 {
		t.Fatalf("fresh board = %v", board)
	}
	// Games necklace rub to Burthorpe: one teleport, one
	// charge spent, seven left on the piece.
	p.Inventory().Adds(3853, 1) // games necklace(8)
	h.action(p, 3853, "Rub")
	h.pick(p, 1)
	h.tick(6)
	board = jewelleryScoreboard253(p)
	if board["teleports"] != 1 || board["chargesUsed"] != 1 ||
		board["lastPiece"] != "games" ||
		board["lastDestination"] != "Burthorpe" ||
		board["piecesHeld"] != 1 || board["chargedPieces"] != 1 ||
		board["totalCharges"] != 7 {
		t.Fatalf("after teleport board = %v", board)
	}
	// Spent + eternal pieces read by standing; a fountain
	// recharge without the quest counts nothing, with it
	// the piece counts.
	p.Inventory().Adds(1704, 1)  // spent glory
	p.Inventory().Adds(19707, 1) // eternal glory
	board = jewelleryScoreboard253(p)
	if board["piecesHeld"] != 3 || board["spentPieces"] != 1 ||
		board["eternalPieces"] != 1 || board["kindsHeld"] != 2 {
		t.Fatalf("standing board = %v", board)
	}
	h.useOnObject(p, 1704, 31880) // Heroes, no quest yet
	if board = jewelleryScoreboard253(p); board["piecesRecharged"] != 0 {
		t.Fatalf("refused recharge board = %v", board)
	}
	h.quests["heroes_quest"] = true
	h.useOnObject(p, 1704, 31880)
	board = jewelleryScoreboard253(p)
	if board["piecesRecharged"] != 1 || board["spentPieces"] != 0 ||
		board["totalCharges"] != 11 {
		t.Fatalf("after recharge board = %v", board)
	}
	if line := jewelleryScoreboardLine253(p); line == "" {
		t.Fatal("empty scoreboard line")
	}
	if nilBoard := jewelleryScoreboard253(nil); nilBoard["teleports"] != 0 {
		t.Fatalf("nil board = %v", nilBoard)
	}
}

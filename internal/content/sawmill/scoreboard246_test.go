package sawmill

import (
	"strings"
	"testing"
)

// Phase 246: Sawmill scoreboard.

func TestSawmillScoreboard246(t *testing.T) {
	setup(t)
	p, _ := player()
	board := sawmillScoreboard246(p)
	if board["planksMade"] != 0 || board["coinsSpent"] != 0 ||
		board["cheapestPlank"] != "Wood" || board["cheapestCost"] != 100 {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Refused conversion counts nothing.
	if made := instance.convert(p, 1, rowForLog(1511), 1); made != 0 {
		t.Fatalf("made = %d", made)
	}
	if board = sawmillScoreboard246(p); board["planksMade"] != 0 {
		t.Fatalf("refused counted: %v", board)
	}
	// Coupon plank + voucher-doubled paid plank.
	give(p, 6332, 2)
	give(p, 34070, 1)
	give(p, voucherID, 1)
	give(p, coinsID, 1500)
	give(p, 1511, 3)
	if made := instance.convert(p, 1, rowForLog(6332), 2); made != 3 {
		t.Fatalf("made = %d, want 3", made)
	}
	board = sawmillScoreboard246(p)
	if board["planksMade"] != 3 || board["coinsSpent"] != 1500 ||
		board["couponsRedeemed"] != 1 || board["vouchersUsed"] != 1 ||
		board["logsHeld"] != 3 || board["planksHeld"] != 3 ||
		board["coinsHeld"] != 0 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := sawmillScoreboardLine246(p)
	if !strings.Contains(line, "3 plank(s) made lifetime") ||
		!strings.Contains(line, "1,500 coin(s)") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := sawmillScoreboard246(nil); board["planksMade"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

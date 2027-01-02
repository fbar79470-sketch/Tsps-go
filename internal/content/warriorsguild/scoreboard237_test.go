package warriorsguild

import (
	"strings"
	"testing"
)

// Phase 237: Warriors' Guild scoreboard + lifetime
// tokens earned.

func TestScoreboard237(t *testing.T) {
	h := setup(t)
	// Crediting tokens counts lifetime earned, multiplier
	// included; the counter never moved before.
	h.g.credit(h.p, 10)
	h.caEasy = true
	h.g.credit(h.p, 10) // x2
	if board := scoreboard237(h.p); board["tokensLedger"] != 30 ||
		board["tokensEarned"] != 30 {
		t.Fatalf("scoreboard after credits = %v", board)
	}
	// Claiming zeroes the ledger but not the lifetime
	// total, and the claimed tokens show as carried.
	if !payOut(h.p) {
		t.Fatal("payout refused")
	}
	h.p.SetAttribute(kegLedgerAttr, 45)
	remember(h.p, 4) // mithril
	unlockBasement(h.p)

	board := scoreboard237(h.p)
	if board["tokensLedger"] != 0 ||
		board["tokensCarried"] != 30 ||
		board["tokensEarned"] != 30 ||
		board["kegTokens"] != 45 ||
		board["defenderTier"] != 4 ||
		board["defender"] != "mithril" ||
		board["nextDefender"] != "adamant" ||
		board["basementUnlocked"] != true ||
		board["entryTokensNeeded"] != 70 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := scoreboardLine237(h.p)
	if !strings.Contains(line, "0 token(s) with the staff") ||
		!strings.Contains(line, "30 carried (30 earned lifetime)") ||
		!strings.Contains(line, "45 keg token(s) unclaimed") ||
		!strings.Contains(line, "Best defender: mithril") ||
		!strings.Contains(line, "Next defender: adamant") ||
		!strings.Contains(line, "needs 70 more token(s)") {
		t.Fatalf("scoreboard line = %q", line)
	}
	// A full purse covers cyclopes entry; a dragon
	// defender has no next tier.
	h.p.Inventory().Adds(tokenItem, 70)
	remember(h.p, dragonTier)
	if board := scoreboard237(h.p); board["entryTokensNeeded"] != 0 ||
		board["defender"] != "dragon" ||
		board["nextDefender"] != "" {
		t.Fatalf("dragon scoreboard = %v", board)
	}
	if line := scoreboardLine237(h.p); !strings.Contains(
		line, "Cyclopes entry covered") {
		t.Fatalf("dragon line = %q", line)
	}
	noteTokensEarned237(nil, 10)
	if board := scoreboard237(nil); board["tokensEarned"] != 0 ||
		board["defenderTier"] != -1 ||
		board["nextDefender"] != "bronze" ||
		board["entryTokensNeeded"] != entryTokens {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

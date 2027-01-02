package boltenchanting

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 248: Bolt Enchanting scoreboard.

func TestBoltScoreboard248(t *testing.T) {
	clock := &testClock{cycle: 100}
	b := newTestBolter(clock)
	p, _ := newTestPlayer("scoreboard248")
	setLevel(p, game.SkillMagic, 7)
	board := b.boltScoreboard248(p)
	if board["boltsEnchanted"] != 0 || board["gemsTotal"] != 10 ||
		board["gemsUnlocked"] != 2 ||
		board["nextGem"] != "Jade" || board["nextGemLevel"] != 14 ||
		board["magicLevel"] != 7 {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Refused cast (no runes) counts nothing.
	give(p, fxSapphireBolts, 25)
	if b.castOnce(p, recipeForOutput(fxSapphireBoltsE)) {
		t.Fatal("castOnce with no runes = true")
	}
	if board = b.boltScoreboard248(p); board["casts"] != 0 ||
		board["enchantableHeld"] != 25 {
		t.Fatalf("refused counted: %v", board)
	}
	// Successful cast counts bolts and granted XP.
	give(p, fxWaterRune, 1)
	give(p, fxCosmicRune, 1)
	give(p, fxMindRune, 1)
	if !b.castOnce(p, recipeForOutput(fxSapphireBoltsE)) {
		t.Fatal("castOnce = false, want true")
	}
	board = b.boltScoreboard248(p)
	if board["boltsEnchanted"] != 10 || board["casts"] != 1 ||
		board["xpEarned"] != 17 ||
		board["lastGem"] != "Sapphire" ||
		board["lastInputID"] != fxSapphireBolts ||
		board["lastOutputID"] != fxSapphireBoltsE ||
		board["enchantableHeld"] != 15 ||
		board["enchantedHeld"] != 10 ||
		board["cosmicRunesHeld"] != 0 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := b.boltScoreboardLine248(p)
	if !strings.Contains(line, "10 bolt(s) enchanted lifetime") ||
		!strings.Contains(line, "2 of 10 gem(s) unlocked") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := b.boltScoreboard248(nil); board["casts"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

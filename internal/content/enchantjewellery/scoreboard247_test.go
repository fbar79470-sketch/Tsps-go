package enchantjewellery

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 247: Enchant Jewellery scoreboard.

func TestEnchantScoreboard247(t *testing.T) {
	installEnchantSpells()
	e := newTestEnchanter()
	p, _ := newTestPlayer("scoreboard247")
	setLevel(p, game.SkillMagic, 7)
	board := enchantScoreboard247(p)
	if board["piecesEnchanted"] != 0 || board["spellsTotal"] != 7 ||
		board["spellsUnlocked"] != 1 ||
		board["nextSpell"] != "Lvl-2 Enchant" ||
		board["nextSpellLevel"] != 27 || board["magicLevel"] != 7 {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Refused cast (no runes) counts nothing.
	give(p, fxSapphireRing, 2)
	castEnchant(e, p, "Lvl-1 Enchant", fxSapphireRing, 10)
	if board = enchantScoreboard247(p); board["casts"] != 0 ||
		board["enchantableHeld"] != 2 {
		t.Fatalf("refused counted: %v", board)
	}
	// Successful cast counts the piece and granted XP.
	give(p, fxCosmicRune, 1)
	give(p, fxWaterRune, 1)
	castEnchant(e, p, "Lvl-1 Enchant", fxSapphireRing, 20)
	board = enchantScoreboard247(p)
	if board["piecesEnchanted"] != 1 || board["casts"] != 1 ||
		board["xpEarned"] != 17 ||
		board["lastSpell"] != "Lvl-1 Enchant" ||
		board["lastItemID"] != fxSapphireRing ||
		board["lastProductID"] != fxRingOfRecoil ||
		board["enchantableHeld"] != 1 ||
		board["cosmicRunesHeld"] != 0 {
		t.Fatalf("scoreboard = %v", board)
	}
	line := enchantScoreboardLine247(p)
	if !strings.Contains(line, "1 piece(s) enchanted lifetime") ||
		!strings.Contains(line, "1 of 7 spell(s) unlocked") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := enchantScoreboard247(nil); board["casts"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

package craftingspells

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 249: Crafting Spells scoreboard.

func TestCraftScoreboard249(t *testing.T) {
	clock := &testClock{cycle: 100}
	c := newTestCrafter(clock)
	p, _ := newTestPlayer("scoreboard249")
	setLevel(p, game.SkillMagic, 60)
	board := c.craftScoreboard249(p)
	if board["casts"] != 0 || board["spellsTotal"] != 7 ||
		board["spellsUnlocked"] != 2 ||
		board["nextSpell"] != "Charge Fire Orb" ||
		board["nextSpellLevel"] != 63 || board["magicLevel"] != 60 {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Refused orb cast (no runes) counts nothing.
	give(p, fxUnpoweredOrb, 2)
	if c.chargeOnce(p, &orbSpells[0]) {
		t.Fatal("chargeOnce with no runes = true")
	}
	if board = c.craftScoreboard249(p); board["casts"] != 0 ||
		board["unpoweredOrbsHeld"] != 2 {
		t.Fatalf("refused counted: %v", board)
	}
	// Successful orb cast counts item and Magic XP.
	give(p, fxCosmicRune, 3)
	give(p, fxWaterRune, 30)
	if !c.chargeOnce(p, &orbSpells[0]) {
		t.Fatal("chargeOnce = false, want true")
	}
	board = c.craftScoreboard249(p)
	if board["casts"] != 1 || board["orbCasts"] != 1 ||
		board["lunarCasts"] != 0 || board["itemsMade"] != 1 ||
		board["magicXpEarned"] != 66 ||
		board["lastSpell"] != "Charge Water Orb" ||
		board["unpoweredOrbsHeld"] != 1 ||
		board["chargedOrbsHeld"] != 1 {
		t.Fatalf("scoreboard = %v", board)
	}
	// Lunar cast counts conversions and both XP kinds.
	lunarReady(p)
	give(p, fxFlax, 7)
	give(p, fxAstralRune, 1)
	give(p, fxNatureRune, 2)
	give(p, fxAirRune, 5)
	castLunarSpell(c, p, "Spin Flax")
	board = c.craftScoreboard249(p)
	if board["casts"] != 2 || board["lunarCasts"] != 1 ||
		board["itemsMade"] != 6 ||
		board["magicXpEarned"] != 141 ||
		board["craftingXpEarned"] != 75 ||
		board["lastSpell"] != "Spin Flax" ||
		board["flaxHeld"] != 2 ||
		board["spellsUnlocked"] != 7 || board["nextSpell"] != "" {
		t.Fatalf("scoreboard after lunar = %v", board)
	}
	line := c.craftScoreboardLine249(p)
	if !strings.Contains(line, "2 cast(s) lifetime") ||
		!strings.Contains(line, "7 of 7 spell(s) unlocked") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := c.craftScoreboard249(nil); board["casts"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}

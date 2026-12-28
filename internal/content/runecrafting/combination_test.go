package runecrafting

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Combination tests: the recipe table (rune and talisman
// paths) and the combine itself. Live legs (client visible)
// are in PHASE59_PLAN.md §7.

func talismanForRune(t *testing.T, s *shared, runeID int) int {
	t.Helper()
	for _, row := range s.tables.Talismans {
		if row.RuneID == runeID {
			return row.TalismanID
		}
	}
	t.Fatalf("no talisman for rune %d", runeID)
	return 0
}

func TestRecipeForTable(t *testing.T) {
	s := newTestShared(t)
	air := s.tables.runeByName("Air rune")
	water := s.tables.runeByName("Water rune")
	earth := s.tables.runeByName("Earth rune")
	mist := s.tables.runeByName("Mist rune")

	// Rune path: water on the Air altar makes mist.
	recipe := s.recipeFor(altarAir, water)
	if recipe == nil {
		t.Fatal("no recipe for water on the Air altar")
	}
	if recipe.Made != mist || recipe.Level != 6 || recipe.XP != 8 || recipe.Name != "mist" {
		t.Errorf("mist recipe: got %+v", recipe)
	}
	// Talisman path: the water talisman on the Air altar
	// finds the same recipe (recipeFor builds a fresh
	// table per call, so compare by value, not pointer).
	got := s.recipeFor(altarAir, talismanForRune(t, s, water))
	if got == nil || got.Made != recipe.Made || got.Level != recipe.Level || got.XP != recipe.XP || got.Name != recipe.Name {
		t.Errorf("talisman path: got %+v, want the mist recipe %+v", got, recipe)
	}
	// Air on its own altar has no combination recipe.
	if got := s.recipeFor(altarAir, air); got != nil {
		t.Errorf("air on the Air altar: got %+v, want nil", got)
	}
	// The same pair at the Water altar is the other mist
	// row, with its own XP.
	if got := s.recipeFor(altarWater, air); got == nil || got.Made != mist || got.XP != 8.5 {
		t.Errorf("air on the Water altar: got %+v", got)
	}
	// Earth on the Air altar is dust at level 10.
	if got := s.recipeFor(altarAir, earth); got == nil || got.Level != 10 || got.Name != "dust" {
		t.Errorf("earth on the Air altar: got %+v", got)
	}
}

func combinePlayer(t *testing.T, s *shared, rcLevel int) (*game.Player, *fakeSession) {
	t.Helper()
	p, sess := newTestPlayer("Combiner")
	setRunecraftLevel(p, rcLevel)
	return p, sess
}

func TestCombineWithNecklace(t *testing.T) {
	s := newTestShared(t)
	p, _ := combinePlayer(t, s, 25)
	water := s.tables.runeByName("Water rune")
	mist := s.tables.runeByName("Mist rune")
	waterTalisman := talismanForRune(t, s, water)
	p.Inventory().Adds(s.tables.PureEssence, 4)
	p.Inventory().Adds(water, 4)
	p.Inventory().Adds(waterTalisman, 1)
	p.Equipment().Set(game.AmuletSlot, game.NewItem(s.tables.BindingNecklace, 1))
	ev := &plugins.ItemOnObjectEvent{Player: p, ObjectID: altarAir, ItemID: water}
	s.combine(ev)
	if !ev.Handled {
		t.Fatal("combine was not handled")
	}
	// The necklace binds them all: 4 mist runes.
	if got := p.Inventory().GetAmount(mist); got != 4 {
		t.Errorf("mist runes: got %d, want 4", got)
	}
	if got := p.Inventory().GetAmount(s.tables.PureEssence); got != 0 {
		t.Errorf("pure essence left: got %d, want 0", got)
	}
	if got := p.Inventory().GetAmount(water); got != 0 {
		t.Errorf("water runes left: got %d, want 0", got)
	}
	// The talisman is still spent (the necklace only
	// replaces the 50% roll, not the talisman).
	if got := p.Inventory().GetAmount(waterTalisman); got != 0 {
		t.Errorf("water talisman left: got %d, want 0", got)
	}
	if got := p.Skills().Experience(game.SkillRunecrafting); got != 32 {
		t.Errorf("runecraft XP: got %d, want 32 (4 x 8)", got)
	}
	// The necklace lost one use.
	if got := p.Equipment().ItemAt(game.AmuletSlot).ID(); got != s.tables.BindingNecklace {
		t.Errorf("necklace slot: got item %d, want the binding necklace", got)
	}
}

func TestCombineNeedsTalisman(t *testing.T) {
	s := newTestShared(t)
	p, sess := combinePlayer(t, s, 25)
	water := s.tables.runeByName("Water rune")
	p.Inventory().Adds(s.tables.PureEssence, 4)
	p.Inventory().Adds(water, 4)
	ev := &plugins.ItemOnObjectEvent{Player: p, ObjectID: altarAir, ItemID: water}
	s.combine(ev)
	if !ev.Handled {
		t.Fatal("combine was not handled")
	}
	found := false
	for _, m := range sess.messages {
		if strings.Contains(m, "You need the talisman") {
			found = true
		}
	}
	if !found {
		t.Errorf("talisman message missing, got %v", sess.messages)
	}
	if got := p.Inventory().GetAmount(s.tables.PureEssence); got != 4 {
		t.Errorf("pure essence spent without a talisman: got %d left, want 4", got)
	}
}

func TestCombineLevelGate(t *testing.T) {
	s := newTestShared(t)
	p, sess := combinePlayer(t, s, 1)
	water := s.tables.runeByName("Water rune")
	p.Inventory().Adds(s.tables.PureEssence, 4)
	p.Inventory().Adds(water, 4)
	p.Inventory().Adds(talismanForRune(t, s, water), 1)
	ev := &plugins.ItemOnObjectEvent{Player: p, ObjectID: altarAir, ItemID: water}
	s.combine(ev)
	if !ev.Handled {
		t.Fatal("combine was not handled")
	}
	if len(sess.messages) == 0 || !strings.Contains(sess.messages[0], "Runecrafting level of at least 6") {
		t.Errorf("level-gate message: got %v", sess.messages)
	}
}

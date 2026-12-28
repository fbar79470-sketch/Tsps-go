package farming

import (
	"testing"

	"osrs-go-server/internal/game"
)

// TestHerbiboarAccessors covers the two exported wrappers the
// hunter package uses for the herbiboar harvest (decision (a)
// in the Worker D report): SplitForOpenHerbSack and
// StoreInOpenHerbSack, both thin wrappers over the Guild
// split/store.
func TestHerbiboarAccessors(t *testing.T) {
	tables, defs := loadRealTables(t)
	// The wrappers run on the farming singleton, whose tables
	// the server installer sets at load (farming.go:218);
	// install them here the same way.
	old := plugin.tables
	plugin.tables = tables
	t.Cleanup(func() { plugin.tables = old })
	// Find the open herb sack and a grimy herb in the cache
	// (first match: later ids with the same name are noted
	// or placeholder variants, e.g. guam at 15196).
	var sackID, guamID int
	for id := 0; id < defs.GetCounts().Items; id++ {
		def := defs.GetItem(id)
		if def == nil {
			continue
		}
		if def.Name == "Open herb sack" && sackID == 0 {
			sackID = id
		}
		if def.Name == "Grimy guam leaf" && guamID == 0 {
			guamID = id
		}
	}
	if sackID <= 0 || guamID <= 0 {
		t.Skip("open herb sack / grimy guam not in cache")
	}
	p := newTestPlayer("herbiboar")
	// The herb sack needs Herblore 58 to store into.
	setFarmingLevel(p, 99)
	p.Skills().SetCurrentLevel(game.SkillHerblore, 99, true)
	p.Skills().SetMaxLevel(game.SkillHerblore, 99)
	// No sack: the split returns everything as rest, and the
	// store stores nothing.
	stored, rest := SplitForOpenHerbSack(p, [][2]int{{guamID, 3}})
	if len(stored) != 0 || len(rest) != 1 || rest[0] != [2]int{guamID, 3} {
		t.Fatalf("split without sack: stored=%v rest=%v", stored, rest)
	}
	if got := StoreInOpenHerbSack(p, guamID, 3); got != 0 {
		t.Errorf("store without sack: got %d, want 0", got)
	}
	// With an open sack in the inventory, the split takes what
	// fits and the store stores it.
	p.Inventory().Adds(sackID, 1)
	stored, rest = SplitForOpenHerbSack(p, [][2]int{{guamID, 3}})
	if len(stored) != 1 || stored[0] != [2]int{guamID, 3} || len(rest) != 0 {
		t.Fatalf("split with sack: stored=%v rest=%v", stored, rest)
	}
	if got := StoreInOpenHerbSack(p, guamID, 3); got != 3 {
		t.Errorf("store with sack: got %d, want 3", got)
	}
	if p.Inventory().GetAmount(guamID) != 0 {
		t.Error("store put the herbs in the inventory instead of the sack")
	}
}

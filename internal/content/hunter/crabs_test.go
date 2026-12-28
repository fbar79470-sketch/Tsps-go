package hunter

import (
	"testing"

	"osrs-go-server/internal/plugins"
)

func TestCrabAllowed(t *testing.T) {
	p := newTestPlayer("crab")
	for level, want := range map[int]int{1: 1, 20: 2, 40: 3, 60: 4, 80: 5, 99: 5} {
		setHunterLevel(p, level)
		if got := crabAllowed(p); got != want {
			t.Errorf("crabAllowed at Hunter %d: got %d, want %d", level, got, want)
		}
	}
}

func TestCrabBaseScan(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	s.ensureCrabBases()
	if len(s.crabState.bases) == 0 {
		t.Fatal("no crab bases found")
	}
	emptyID := s.resolveLocIDD("CRAB_TRAP_EMPTY_")
	for id, def := range s.crabState.bases {
		if def == nil {
			t.Errorf("crab base %d has no def", id)
			continue
		}
		found := false
		for _, tr := range def.Transforms {
			if tr == emptyID {
				found = true
			}
		}
		if !found {
			t.Errorf("crab base %d has no CRAB_TRAP_EMPTY_ transform", id)
		}
	}
	_ = defs
}

func TestCrabSpeciesOfNil(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	if got := s.crabSpeciesOf(nil); got != nil {
		t.Error("crabSpeciesOf(nil) returned a species")
	}
}

func TestCrabBuildRejectsNonBase(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("crab2")
	setHunterLevel(p, 99)
	// Object id 0 is not a crab base: build declines.
	if got := s.crabBuild(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 0}); got {
		t.Error("crabBuild accepted a non-base object")
	}
}

func TestCrabCutRejectsUnrelated(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("crab3")
	ev := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: 1, UsedWithItemID: 2}
	if got := s.crabCut(ev); got {
		t.Error("crabCut accepted unrelated items")
	}
}

func TestCrabLoginSyncs(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("crab4")
	s.crabLogin(p) // must not panic with no state
	if s.crabState.rendered[p] == nil {
		t.Error("crabLogin did not initialise the rendered map")
	}
}

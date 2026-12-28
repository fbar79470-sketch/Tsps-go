package hunter

import (
	"testing"

	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Hunter pouch tests: fill / check / capacity / toggle /
// gather / empty-to-bank, and the destroy-only-pouch
// contents loss.

var (
	meatKind = pouchKinds[0]
	furKind  = pouchKinds[1]
)

func pouchID(t *testing.T, s *shared, name string) int {
	t.Helper()
	id := s.pouchItemIDByName(name)
	if id <= 0 {
		t.Skipf("%s does not resolve in this cache", name)
	}
	return id
}

func pouchPlayer(t *testing.T, s *shared) *game.Player {
	t.Helper()
	p := newTestPlayer("Pouch")
	setHunterLevel(p, 31)
	return p
}

func TestPouchFillAndCheck(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := pouchPlayer(t, s)
	meat := pouchID(t, s, "Raw wild kebbit")
	pouch := pouchID(t, s, "Small meat pouch")
	p.Inventory().Adds(pouch, 1)
	p.Inventory().Adds(meat, 5)
	s.pouchFill(&plugins.PluginItemActionEvent{Player: p, ItemID: pouch}, meatKind)
	if got := s.pouchTotal(p, meatKind); got != 5 {
		t.Errorf("fill: total %d, want 5", got)
	}
	if p.Inventory().Contains(meat) {
		t.Errorf("fill left the meat in the inventory")
	}
	// The pouch stays full when the wrong item is offered.
	bones := s.hunterItemID("BONES")
	p.Inventory().Adds(bones, 1)
	s.pouchFill(&plugins.PluginItemActionEvent{Player: p, ItemID: pouch}, meatKind)
	if got := s.pouchTotal(p, meatKind); got != 5 {
		t.Errorf("fill with bones: total %d, want 5", got)
	}
}

func TestPouchCapacityLargestCarried(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := pouchPlayer(t, s)
	small := pouchID(t, s, "Small meat pouch")
	large := pouchID(t, s, "Large meat pouch")
	p.Inventory().Adds(small, 1)
	if got := s.pouchCapacity(p, meatKind); got != 14 {
		t.Errorf("small pouch capacity: got %d, want 14", got)
	}
	p.Inventory().Adds(large, 1)
	if got := s.pouchCapacity(p, meatKind); got != 28 {
		t.Errorf("small + large capacity: got %d, want 28", got)
	}
}

func TestPouchToggleOpenClose(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := pouchPlayer(t, s)
	closed := pouchID(t, s, "Small meat pouch")
	open := pouchID(t, s, "Small meat pouch (open)")
	p.Inventory().Adds(closed, 1)
	s.pouchToggle(&plugins.PluginItemActionEvent{Player: p, ItemID: closed}, meatKind)
	if !p.Inventory().Contains(open) {
		t.Errorf("toggle did not swap the pouch open")
	}
	s.pouchToggle(&plugins.PluginItemActionEvent{Player: p, ItemID: open}, meatKind)
	if !p.Inventory().Contains(closed) {
		t.Errorf("toggle did not swap the pouch closed")
	}
}

func TestPouchGatherStoresCatches(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := pouchPlayer(t, s)
	meat := pouchID(t, s, "Raw wild kebbit")
	open := pouchID(t, s, "Small meat pouch (open)")
	p.Inventory().Adds(open, 1)
	req := &woodcutting.StorageGatherRequest{Player: p, ItemID: meat, Amount: 3, Skill: game.SkillHunter}
	s.pouchGather(req)
	if req.Stored != 3 {
		t.Errorf("gather into an open pouch: stored %d, want 3", req.Stored)
	}
	// A closed pouch stores nothing.
	s.pouchToggle(&plugins.PluginItemActionEvent{Player: p, ItemID: open}, meatKind)
	req = &woodcutting.StorageGatherRequest{Player: p, ItemID: meat, Amount: 3, Skill: game.SkillHunter}
	s.pouchGather(req)
	if req.Stored != 0 {
		t.Errorf("gather into a closed pouch: stored %d, want 0", req.Stored)
	}
	if got := s.pouchTotal(p, meatKind); got != 3 {
		t.Errorf("pouch total after gather: got %d, want 3", got)
	}
}

func TestPouchEmptyToBank(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := pouchPlayer(t, s)
	meat := pouchID(t, s, "Raw wild kebbit")
	pouch := pouchID(t, s, "Small meat pouch")
	p.Inventory().Adds(pouch, 1)
	p.Inventory().Adds(meat, 4)
	s.pouchFill(&plugins.PluginItemActionEvent{Player: p, ItemID: pouch}, meatKind)
	if got := s.pouchEmptyToBank(p, meatKind); got != 4 {
		t.Errorf("empty to bank: moved %d, want 4", got)
	}
	if got := s.pouchTotal(p, meatKind); got != 0 {
		t.Errorf("empty to bank: total %d, want 0", got)
	}
	if got := p.Bank(0).Contains(meat); !got {
		t.Errorf("empty to bank: the bank has no raw wild kebbit")
	}
}

func TestPouchDestroyOnlyPouchLosesContents(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := pouchPlayer(t, s)
	meat := pouchID(t, s, "Raw wild kebbit")
	pouch := pouchID(t, s, "Small meat pouch")
	p.Inventory().Adds(pouch, 1)
	p.Inventory().Adds(meat, 4)
	s.pouchFill(&plugins.PluginItemActionEvent{Player: p, ItemID: pouch}, meatKind)
	if got := s.pouchTotal(p, meatKind); got != 4 {
		t.Fatalf("fill: total %d, want 4", got)
	}
	// Destroying the only pouch loses its contents.
	p.Inventory().DeleteNumber(pouch, 1)
	if got := s.pouchTotal(p, meatKind); got != 0 {
		t.Errorf("destroy the only pouch: total %d, want 0", got)
	}
}

func TestPouchFurKinds(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := pouchPlayer(t, s)
	fur := pouchID(t, s, "Larupia fur")
	pouch := pouchID(t, s, "Small fur pouch")
	p.Inventory().Adds(pouch, 1)
	p.Inventory().Adds(fur, 2)
	s.pouchFill(&plugins.PluginItemActionEvent{Player: p, ItemID: pouch}, furKind)
	if got := s.pouchTotal(p, furKind); got != 2 {
		t.Errorf("fur fill: total %d, want 2", got)
	}
	if got := s.pouchTotal(p, meatKind); got != 0 {
		t.Errorf("fur fill leaked into the meat pouch: %d", got)
	}
	if got := s.pouchCapacity(p, furKind); got != 14 {
		t.Errorf("fur pouch capacity: got %d, want 14", got)
	}
}

func TestPouchCheckAction(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := pouchPlayer(t, s)
	pouch := pouchID(t, s, "Small meat pouch")
	p.Inventory().Adds(pouch, 1)
	s.pouchCheck(&plugins.PluginItemActionEvent{Player: p, ItemID: pouch}, meatKind)
}

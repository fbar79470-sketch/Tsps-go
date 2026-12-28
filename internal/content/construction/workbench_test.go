package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

// ---- workbench ----

func c1Bench(t *testing.T, s *shared, p *game.Player) (*House, *workbenchSession) {
	t.Helper()
	// Deterministic bench: the wooden workbench (limit 20)
	// has flatpacks above its limit, so the level-limit
	// refusal is exercisable — a map pick could land on the
	// lathe bench (limit 99) with nothing above it.
	key, limit := "WOODEN_WORKBENCH", workbenchDoc.Benches["WOODEN_WORKBENCH"]
	house := c1House(t, s, p, "WORKSHOP", map[string]string{"bench": key})
	if !s.workAtBench(c1ObjEvent(p, c1ObjectID(s, key), "Work")) {
		t.Fatalf("workAtBench should claim %s", key)
	}
	raw, ok := workbenchSessions.Load(p)
	if !ok {
		t.Fatal("workbench session should be stored")
	}
	bench := raw.(*workbenchSession)
	if bench.limit != limit {
		t.Fatalf("bench limit = %d; want %d", bench.limit, limit)
	}
	return house, bench
}

func c1FlatpackBuildable(s *shared) *Buildable {
	for _, category := range workbenchDoc.Categories {
		for _, pair := range category.Flatpacks {
			if b := s.tables.BuildableByKey[pair.Buildable]; b != nil && b.Level <= 10 {
				return b
			}
		}
	}
	return nil
}

func TestWorkbenchMakeFlatpack(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("Bench")
	c1SetSkill(p, game.SkillConstruction, 99)
	_, bench := c1Bench(t, s, p)
	b := c1FlatpackBuildable(s)
	if b == nil {
		t.Skip("no low-level flatpack buildable")
	}
	// Missing materials: refusal, no XP.
	if got := s.materialsMissing(p, b); got == "" {
		t.Fatal("materialsMissing should refuse with an empty inventory")
	}
	before := p.Skills().Experience(game.SkillConstruction)
	s.makeFlatpack(p, bench, b)
	if got := p.Skills().Experience(game.SkillConstruction) - before; got != 0 {
		t.Errorf("XP gained without materials = %d; want 0", got)
	}
	// With materials + hammer: XP on the pick, flatpack pending.
	for _, m := range b.Materials {
		if m.ItemID > 0 {
			p.Inventory().Adds(m.ItemID, m.Amount)
		}
	}
	// Nails come from the NAILS source; give a hammer and nails.
	for _, nail := range s.tables.NailIDs {
		p.Inventory().Adds(nail, 10)
	}
	if !s.hasHammer(p) {
		// The hammer is a buildable material in some rows;
		// give the first hammer id from the tables.
		for _, hammer := range s.tables.Hammers {
			p.Inventory().Adds(hammer, 1)
		}
	}
	if missing := s.materialsMissing(p, b); missing != "" {
		t.Skipf("materials still missing after stocking: %s", missing)
	}
	s.makeFlatpack(p, bench, b)
	wantXP := s.withBonusXP(p, b.Experience)
	if got := p.Skills().Experience(game.SkillConstruction) - before; got != wantXP {
		t.Errorf("Construction XP gained = %d; want %d", got, wantXP)
	}
	flatpack, ok := flatpackOf(b.Key)
	if !ok {
		t.Fatalf("flatpackOf(%s) should exist", b.Key)
	}
	s.deliverFlatpacks(p, 1)
	if !p.Inventory().Contains(flatpack) {
		t.Errorf("flatpack %d should be delivered", flatpack)
	}
}

func TestWorkbenchLevelLimit(t *testing.T) {
	s, _ := c1TestShared(t)
	p, sess := c1TestPlayer("BenchLimit")
	c1SetSkill(p, game.SkillConstruction, 99)
	_, bench := c1Bench(t, s, p)
	// Find a buildable above this bench's limit.
	var high *Buildable
	for _, category := range workbenchDoc.Categories {
		for _, pair := range category.Flatpacks {
			if b := s.tables.BuildableByKey[pair.Buildable]; b != nil && b.Level > bench.limit {
				high = b
			}
		}
	}
	if high == nil {
		t.Skip("no flatpack above this bench's limit")
	}
	s.makeFlatpack(p, bench, high)
	if !sess.hasMessage("This workbench can only make furniture up to level " + formatCoins(bench.limit) + ".") {
		t.Errorf("messages = %v; want the level-limit refusal", sess.messages)
	}
}

package hunter

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestHerbiboarExperience(t *testing.T) {
	cases := []struct {
		base int
		want float64
	}{
		{80, 1950}, {90, 2250}, {94, 2370}, {95, 2385}, {99, 2461},
	}
	for _, c := range cases {
		if got := herbiboarExperience(c.base); got != c.want {
			t.Errorf("herbiboarExperience(%d): got %v, want %v", c.base, got, c.want)
		}
	}
}

func TestHerbiboarTrailGraph(t *testing.T) {
	tables, _ := loadRealTables(t)
	if len(tables.HerbiboarStarts) != 5 {
		t.Errorf("herbiboar starts: got %d, want 5", len(tables.HerbiboarStarts))
	}
	if len(tables.HerbiboarEnds) == 0 {
		t.Error("herbiboar ends empty")
	}
	if len(tables.HerbiboarEdges) == 0 {
		t.Error("herbiboar edges empty")
	}
	seen := map[int]bool{}
	for _, e := range tables.HerbiboarEdges {
		if e.Varbit <= 0 {
			t.Errorf("herbiboar edge %+v has no varbit", e)
		}
		if seen[e.Varbit] {
			t.Errorf("herbiboar edge varbit %d duplicated", e.Varbit)
		}
		seen[e.Varbit] = true
		if e.From.Name == "" || e.To.Name == "" {
			t.Errorf("herbiboar edge %+v has an unnamed node", e)
		}
	}
	names := map[string]bool{}
	for _, n := range []string{"start0", "start1", "K", "start3", "start4"} {
		names[n] = true
	}
	for _, e := range tables.HerbiboarEdges {
		names[e.From.Name] = true
		names[e.To.Name] = true
	}
	for _, want := range []string{"start0", "start1", "K", "start3", "start4"} {
		if !names[want] {
			t.Errorf("herbiboar graph missing start node %s", want)
		}
	}
}

func TestHerbiboarHerb(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("herbi")
	p.Skills().SetCurrentLevel(game.SkillHerblore, 99, true)
	p.Skills().SetMaxLevel(game.SkillHerblore, 99)
	for i := 0; i < 20; i++ {
		id := s.herbiboarHerb(p)
		if id <= 0 {
			t.Fatal("herbiboarHerb returned an unresolvable herb")
		}
		if def := defs.GetItem(id); def == nil {
			t.Fatalf("herbiboarHerb returned unknown item %d", id)
		}
	}
}

func TestHerbiboarHarvestInto(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("herbi2")
	// No open herb sack: everything goes to the inventory.
	guam := s.resolveItemIDD("GRIMY_GUAM_LEAF")
	rewards := []itemAmount{{ID: guam, Amount: 2}}
	if !s.herbiboarHarvestInto(p, rewards) {
		t.Fatal("herbiboarHarvestInto failed with no sack")
	}
	if p.Inventory().GetAmount(guam) != 2 {
		t.Errorf("inventory holds %d guam after harvestInto, want 2", p.Inventory().GetAmount(guam))
	}
}

func TestHerbiboarInspectRejectsOutsideRegion(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("herbi3")
	ev := &plugins.ObjectInteractionEvent{
		Player:   p,
		ObjectID: s.resolveLocIDD("TUNNEL_47"),
		Location: game.Location{X: 3200, Y: 3200, Z: 0},
	}
	if got := s.herbiboarInspect(ev); got {
		t.Error("herbiboarInspect accepted an object outside the fossil region")
	}
}

func TestHerbiboarAttackRejectsNonTunnel(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("herbi4")
	ev := &plugins.ObjectInteractionEvent{
		Player:   p,
		ObjectID: 0,
		Location: game.Location{X: 3700, Y: 3800, Z: 0},
	}
	if got := s.herbiboarAttack(ev); got {
		t.Error("herbiboarAttack accepted a non-tunnel object")
	}
}

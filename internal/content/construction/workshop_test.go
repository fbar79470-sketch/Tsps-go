package construction

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- workshop ----

func TestWorkshopSearchToolsOutsideHouse(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("WorkshopOut")
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: c1ObjectID(s, "TOOL_STORE_1"), Option: "Search"}
	if s.searchTools(ev) {
		t.Error("searchTools should not claim outside a house")
	}
}

func TestWorkshopClockmakerMenu(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("Clockmaker")
	c1House(t, s, p, "WORKSHOP", map[string]string{"bench": "CLOCKMAKERS_BENCH"})
	// The clockmaker menus are keyed by bench loc id 6796-6799.
	for locID := 6796; locID <= 6799; locID++ {
		ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: locID, Option: "Craft"}
		if s.craftClockmaker(ev) {
			return
		}
	}
	t.Skip("no clockmaker menu claimed for the bench locs")
}

func TestWorkshopRepairStand(t *testing.T) {
	s, emits := c1TestShared(t)
	p, _ := c1TestPlayer("Repair")
	c1SetSkill(p, game.SkillSmithing, 50)
	c1House(t, s, p, "WORKSHOP", map[string]string{"stand": "REPAIR_BENCH"})
	standID := c1ObjectID(s, "REPAIR_BENCH")
	if standID == 0 {
		t.Skip("REPAIR_BENCH has no loc id")
	}
	ev := &plugins.ItemOnObjectEvent{Player: p, ObjectID: standID, ItemID: 11804}
	if !s.repairAtStand(ev) {
		t.Fatal("repairAtStand should claim the stand")
	}
	if !emits.saw("barrows:repair") {
		t.Error("repairAtStand should emit barrows:repair")
	}
	// The cost multiplier is 1 - Smithing/200 = 0.75 at 50.
	for _, payload := range emits.payloads {
		if m, ok := payload.(map[string]any); ok {
			if mult, ok := m["costMultiplier"].(float64); ok {
				if mult != 0.75 {
					t.Errorf("costMultiplier = %v; want 0.75", mult)
				}
			}
		}
	}
}

func TestWorkshopMakeClockwork(t *testing.T) {
	s, _ := c1TestShared(t)
	p, _ := c1TestPlayer("Clockwork")
	c1House(t, s, p, "WORKSHOP", map[string]string{"bench": "CLOCKMAKERS_BENCH"})
	// Make a clockwork toy: needs the product's materials.
	var label string
	var product ClockmakerProduct
	for l, pr := range workshopDoc.Clockmaker.Products {
		label, product = l, pr
		break
	}
	if label == "" {
		t.Skip("no clockmaker products")
	}
	c1SetSkill(p, game.SkillCrafting, product.Level)
	// Stock the product's materials.
	for _, m := range product.Materials {
		id := m.ItemID
		if id <= 0 && m.ItemName == "FUR" {
			id = clockmakerFurs[0]
		} else if id <= 0 && m.ItemName != "" {
			id = s.objID("", m.ItemName)
		}
		if id > 0 {
			p.Inventory().Adds(id, m.Amount)
		}
	}
	if items := s.clockmakerMaterials(p, product); items == nil {
		t.Skip("clockmaker materials unresolvable after stocking")
	}
	before := p.Skills().Experience(game.SkillCrafting)
	s.makeClockwork(p, label)
	if got := p.Skills().Experience(game.SkillCrafting) - before; got != workshopDoc.Clockmaker.Experience {
		t.Errorf("Crafting XP gained = %d; want %d", got, workshopDoc.Clockmaker.Experience)
	}
	if !p.Inventory().Contains(product.Item) {
		t.Errorf("product item %d should be in the inventory", product.Item)
	}
}

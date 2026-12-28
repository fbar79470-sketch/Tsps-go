package sailing

import (
	"testing"

	"osrs-go-server/internal/game"
)

// menuSession wraps fakeSession with creation-menu capture.
type menuSession struct {
	*fakeSession
	menu *game.CreationMenu
}

func (s *menuSession) SendCreationMenu(menu *game.CreationMenu, itemName func(id int) string, lastItem int, hasLastItem bool) {
	s.menu = menu
}

func (s *menuSession) CloseCreationMenu() { s.menu = nil }

func TestWorkbenchCraft(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("carpenter")
	menus := &menuSession{fakeSession: session}
	p.Session = menus
	setTestLevels(p, 1, 99)
	anchor := game.Location{X: 3070, Y: 2987, Z: 0}
	p.SetLocation(anchor)

	recipes := s.tables.Workbench.Recipes["kits"]
	if len(recipes) == 0 {
		t.Fatal("no repair-kit recipes")
	}
	recipe := recipes[0]

	// Without the tools the menu refuses.
	s.openWorkbenchMenu(p, "kits", anchor)
	if menus.menu == nil {
		t.Fatal("the kits menu did not open")
	}
	menus.menu.Execute(recipe.ProductID, 1)
	if !p.GetDialogueManager().IsActive() {
		t.Fatal("the tools refusal showed no message box")
	}
	p.GetDialogueManager().Reset()
	if workbenchCrafts[p] != nil {
		t.Fatal("crafting started without tools")
	}

	// With tools and materials it crafts.
	saws, hammers := s.shipyardTools()
	p.Inventory().Adds(saws[0], 1)
	p.Inventory().Adds(hammers[0], 1)
	for _, material := range recipe.MaterialIDs {
		p.Inventory().Adds(material.ItemID, material.Amount)
	}
	xpBefore := p.Skills().Experience(game.SkillConstruction)
	s.openWorkbenchMenu(p, "kits", anchor)
	menus.menu.Execute(recipe.ProductID, 1)
	if workbenchCrafts[p] == nil {
		t.Fatal("crafting did not start")
	}
	var cycle int64
	tickSailingTasks(s, &cycle, recipe.Ticks+2)
	if held := p.Inventory().GetAmount(recipe.ProductID); held < recipe.Amount {
		t.Fatalf("product held = %d, want %d", held, recipe.Amount)
	}
	for _, material := range recipe.MaterialIDs {
		if held := p.Inventory().GetAmount(material.ItemID); held != 0 {
			t.Fatalf("material %d held = %d, want 0", material.ItemID, held)
		}
	}
	if got := p.Skills().Experience(game.SkillConstruction); got <= xpBefore {
		t.Fatalf("construction XP = %d, want more than %d", got, xpBefore)
	}
	if workbenchCrafts[p] != nil {
		t.Fatal("crafting did not finish")
	}
}

func TestWorkbenchRefusesWithoutLevel(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("novice")
	menus := &menuSession{fakeSession: session}
	p.Session = menus
	setTestLevels(p, 1, 1)
	anchor := p.Location()

	recipes := s.tables.Workbench.Recipes["hull"]
	var recipe *WorkbenchRecipeRow
	for i := range recipes {
		if recipes[i].Level > 1 {
			recipe = &recipes[i]
			break
		}
	}
	if recipe == nil {
		t.Skip("every hull recipe is level 1")
	}
	saws, hammers := s.shipyardTools()
	p.Inventory().Adds(saws[0], 1)
	p.Inventory().Adds(hammers[0], 1)
	s.openWorkbenchMenu(p, "hull", anchor)
	menus.menu.Execute(recipe.ProductID, 1)
	if workbenchCrafts[p] != nil {
		t.Fatal("crafting started below the level")
	}
	if held := p.Inventory().GetAmount(recipe.ProductID); held != 0 {
		t.Fatal("the level-refused craft produced an item")
	}
}

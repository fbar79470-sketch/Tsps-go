package construction

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — Workshop.Construction.js (91 lines): the tool
// store, the clockmaker's bench and the armour repair stand,
// from workshop.json (workshopDoc in tables_data.go).

// toolStores maps a tool-store rack loc id to its tools, in
// menu order (Workshop.Construction.js:7-8). Tool item ids
// resolve by display name at first use.
var workshopToolStores = map[int][]string{}

func (s *shared) workshopTools(locID int) []int {
	if len(workshopToolStores) == 0 {
		for loc, tools := range workshopDoc.ToolStores {
			workshopToolStores[loc] = tools
		}
	}
	names := workshopToolStores[locID]
	if names == nil {
		return nil
	}
	out := make([]int, 0, len(names))
	for _, name := range names {
		out = append(out, s.objID("", name))
	}
	return out
}

// clockmakerFurs are the fur item ids a "FUR" material
// accepts (workshop.json clockmaker.furs: [948, 958, 6814] —
// bear fur, grey wolf fur, arctic bear fur). The Slice A
// ClockmakerData type does not carry the list, so it is
// transcribed here as a literal with its source.
var clockmakerFurs = []int{948, 958, 6814}

// searchTools lists a tool store's tools; any number can be
// taken (Workshop.Construction.js:22-34).
func (s *shared) searchTools(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil || !s.tablesOK() {
		return false
	}
	if houseFor(ev.Player) == nil {
		return false
	}
	tools := s.workshopTools(ev.ObjectID)
	if tools == nil {
		return false
	}
	p := ev.Player
	pairs := make([]any, 0, len(tools)*2)
	for _, id := range tools {
		if id <= 0 {
			continue
		}
		id := id
		pairs = append(pairs, s.itemName(id), func() {
			if p.Inventory().GetFreeSlots() == 0 {
				p.SendMessage("You don't have enough inventory space.")
				return
			}
			p.Inventory().Adds(id, 1)
			p.Inventory().RefreshItems()
		})
	}
	if len(pairs) == 0 {
		return false
	}
	s.multiPrompt(p, "Select a tool", pairs...)
	return true
}

// openClockmakerMenu opens the clockmaker's bench menu
// (Workshop.Construction.js:36-51).
func (s *shared) openClockmakerMenu(p *game.Player, menu []string) {
	pairs := make([]any, 0, len(menu)*2)
	for _, label := range menu {
		label := label
		pairs = append(pairs, label, func() {
			switch label {
			case "More...":
				s.openClockmakerMenu(p, workshopDoc.Clockmaker.More)
			case "Clockwork toy":
				s.openClockmakerMenu(p, workshopDoc.Clockmaker.Toys)
			case "Toy horsey":
				s.openClockmakerMenu(p, workshopDoc.Clockmaker.Horseys)
			default:
				s.makeClockwork(p, label)
			}
		})
	}
	s.multiPrompt(p, "Select an option", pairs...)
}

// craftClockmaker opens the bench's menu
// (Workshop.Construction.js:36-41).
func (s *shared) craftClockmaker(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil || !s.tablesOK() {
		return false
	}
	if houseFor(ev.Player) == nil {
		return false
	}
	menu := workshopDoc.Clockmaker.Menus[ev.ObjectID]
	if menu == nil {
		return false
	}
	s.openClockmakerMenu(ev.Player, menu)
	return true
}

// clockmakerMaterials resolves a product's materials to
// inventory item ids, or nil when one is missing
// (Workshop.Construction.js:53-62). "FUR" takes any fur the
// player carries enough of.
func (s *shared) clockmakerMaterials(p *game.Player, product ClockmakerProduct) [][2]int {
	inv := p.Inventory()
	var out [][2]int
	for _, m := range product.Materials {
		id := m.ItemID
		if m.ItemName == "FUR" {
			id = 0
			for _, fur := range clockmakerFurs {
				if fur > 0 && inv.GetAmount(fur) >= m.Amount {
					id = fur
					break
				}
			}
		} else if m.ItemName != "" {
			id = s.objID("", m.ItemName)
		}
		if id <= 0 || inv.GetAmount(id) < m.Amount {
			return nil
		}
		out = append(out, [2]int{id, m.Amount})
	}
	return out
}

// makeClockwork makes one clockmaker product
// (Workshop.Construction.js:64-76).
func (s *shared) makeClockwork(p *game.Player, label string) {
	product, ok := workshopDoc.Clockmaker.Products[label]
	if !ok || houseFor(p) == nil {
		return
	}
	if skillLevel(p, game.SkillCrafting) < product.Level {
		say(p, fmt.Sprintf("You need a Crafting level of %d to make that.", product.Level))
		return
	}
	items := s.clockmakerMaterials(p, product)
	if items == nil {
		say(p, product.Missing)
		return
	}
	inv := p.Inventory()
	for _, item := range items {
		inv.Delete(item[0], item[1])
	}
	inv.Adds(product.Item, 1)
	inv.RefreshItems()
	p.Skills().AddExperiences(game.SkillCrafting, workshopDoc.Clockmaker.Experience)
}

// repairAtStand forwards an item used on the armour repair
// stand to the Barrows repair event
// (Workshop.Construction.js:78-83). The cost multiplier is 1
// - Smithing/200 (Wiki).
func (s *shared) repairAtStand(ev *plugins.ItemOnObjectEvent) bool {
	if ev == nil || ev.Player == nil || !s.tablesOK() {
		return false
	}
	if houseFor(ev.Player) == nil {
		return false
	}
	// The repair stand is the only workshop furniture that
	// takes items; its buildable key is REPAIR_BENCH
	// ("Armour repair stand" in TS, which matches on the
	// object's definition name). Anything else falls through.
	_, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil || b.Key != "REPAIR_BENCH" {
		return false
	}
	smithing := skillLevel(ev.Player, game.SkillSmithing)
	s.emitEvent("barrows:repair", map[string]any{
		"player": ev.Player, "itemId": ev.ItemID,
		"costMultiplier": 1 - float64(smithing)/200,
	})
	ev.Handled = true
	return true
}

// registerWorkshop wires the tool store, the clockmaker's
// bench and the repair stand (Workshop.Construction.js
// attachWorkshop:85-89).
func (s *shared) registerWorkshop(api *plugins.Api) {
	api.OnObjectInteractionNamed("Tools", map[string]plugins.ObjectInteractionHandler{
		"Search": func(ev *plugins.ObjectInteractionEvent) bool { return s.searchTools(ev) },
	})
	api.OnObjectInteractionNamed("Clockmaker's bench", map[string]plugins.ObjectInteractionHandler{
		"Craft": func(ev *plugins.ObjectInteractionEvent) bool { return s.craftClockmaker(ev) },
	})
	api.OnItemOnObject(func(ev *plugins.ItemOnObjectEvent) {
		if s.repairAtStand(ev) {
			ev.Handled = true
		}
	}, &plugins.ItemUseFilter{Noted: boolPtr(false)})
}

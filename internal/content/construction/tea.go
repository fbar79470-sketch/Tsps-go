package construction

import (
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — Tea.Construction.js (161 lines): tea in the
// kitchen — boil the kettle on the stove, pour hot water
// onto tea leaves in a teapot, serve cups of tea.
//
// Kettle state lives per stove furniture (runtime map keyed
// by furnitureKey, {boiled bool}); cups of tea vanish on
// leaving the house (LeftWithTea, called by Slice B's exit).

// teaKettleLocs map stove buildables to their kettle loc
// gameval names (Tea.Construction.js:12-19).
var teaKettleLocs = map[string]string{
	"FIREPIT_WITH_HOOK": "poh_stove_2_kettle",
	"FIREPIT_WITH_POT":  "poh_stove_3_kettle",
	"SMALL_OVEN":        "poh_stove_4_kettle",
	"LARGE_OVEN":        "poh_stove_5_kettle",
	"STEEL_RANGE":       "poh_stove_6_kettle",
	"FANCY_RANGE":       "poh_stove_7_kettle",
}

// teaPots are the teapot sets: pot gameval prefix -> cup
// gameval prefix (Tea.Construction.js:21-24).
var teaPots = map[string]string{
	"clay":          "china",
	"porcelain":     "china",
	"giltporcelain": "giltchina",
}

// teaKettles are the kettles' boiled state, keyed by
// furnitureKey.
var teaKettles sync.Map // string -> bool

// teaKettleAt returns the stove an event clicked, when the
// player is in a house.
func (s *shared) teaKettleAt(ev *plugins.ObjectInteractionEvent) (*House, RoomPosition, string, bool) {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return nil, RoomPosition{}, "", false
	}
	house, pos, _, b, hotspot := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil {
		return nil, RoomPosition{}, "", false
	}
	if _, ok := teaKettleLocs[b.Key]; !ok {
		return nil, RoomPosition{}, "", false
	}
	return house, pos, hotspot, true
}

// teaKettleID resolves a kettle item id by gameval name.
func (s *shared) teaKettleID(name string) int {
	return s.objID(name, "")
}

// boilKettle boils the kettle (Tea.Construction.js:26-40):
// 8 ticks, sound 935, then "The kettle boils." to occupants
// within 16 tiles.
func (s *shared) boilKettle(ev *plugins.ObjectInteractionEvent) bool {
	house, pos, hotspot, ok := s.teaKettleAt(ev)
	if !ok {
		return false
	}
	p := ev.Player
	key := furnitureKey(pos, hotspot)
	if boiled, _ := teaKettles.Load(key); boiled == true {
		p.SendMessage("The kettle has already boiled.")
		return true
	}
	p.PerformAnimation(s.seqID("human_pickuptable"), 0)
	game.SendSoundEffect(p, 935, 0, 0, 0)
	s.schedule(8, func() {
		if houseFor(p) != house {
			return
		}
		teaKettles.Store(key, true)
		for _, other := range houseOccupants(house) {
			loc := other.Location()
			dx, dy := loc.X-p.Location().X, loc.Y-p.Location().Y
			if loc.Z == p.Location().Z && dx >= -16 && dx <= 16 && dy >= -16 && dy <= 16 {
				other.SendMessage("The kettle boils.")
			}
		}
	})
	return true
}

// takeKettle takes the kettle off the stove
// (Tea.Construction.js:42-52).
func (s *shared) takeKettle(ev *plugins.ObjectInteractionEvent) bool {
	_, pos, hotspot, ok := s.teaKettleAt(ev)
	if !ok {
		return false
	}
	p := ev.Player
	key := furnitureKey(pos, hotspot)
	boiled, _ := teaKettles.Load(key)
	if boiled != true {
		p.SendMessage("The kettle has not boiled yet.")
		return true
	}
	if p.Inventory().GetFreeSlots() < 1 {
		p.SendMessage("You don't have enough inventory space to take the kettle.")
		return true
	}
	teaKettles.Delete(key)
	p.Inventory().Adds(s.teaKettleID("poh_kettle_boiled"), 1)
	p.Inventory().RefreshItems()
	return true
}

// teaItemID resolves a tea item id by gameval name.
func (s *shared) teaItemID(name string) int {
	return s.objID(name, "")
}

// fillKettle fills an empty kettle with water
// (Tea.Construction.js:54-62). The water source is any
// kitchen barrel the player clicks with the kettle —
// handled by the generic item-on-object route below.
func (s *shared) fillKettle(ev *plugins.ItemOnObjectEvent) bool {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return false
	}
	if ev.ItemID != s.teaKettleID("poh_kettle_empty") {
		return false
	}
	_, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil {
		return false
	}
	if _, ok := kitchenDoc.Barrels[b.Key]; !ok {
		return false
	}
	p := ev.Player
	p.Inventory().Delete(ev.ItemID, 1)
	p.Inventory().Adds(s.teaKettleID("poh_kettle_water"), 1)
	p.Inventory().RefreshItems()
	p.SendMessage("You fill the kettle with water.")
	return true
}

// brewTea pours hot water onto tea leaves in a teapot
// (Tea.Construction.js:64-90). Cooking level 20, 52 Cooking
// XP. Both item orders are accepted.
func (s *shared) brewTea(ev *plugins.PluginItemOnItemEvent) bool {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return false
	}
	boiled := s.teaKettleID("poh_kettle_boiled")
	var pot string
	var potSlot, otherSlot int
	for prefix := range teaPots {
		withLeaves := s.teaItemID("poh_teapot_" + prefix + "_leaves")
		if ev.UsedItemID == boiled && ev.UsedWithItemID == withLeaves {
			pot, potSlot, otherSlot = prefix, ev.UsedWithItemSlot, ev.UsedItemSlot
			break
		}
		if ev.UsedItemID == withLeaves && ev.UsedWithItemID == boiled {
			pot, potSlot, otherSlot = prefix, ev.UsedItemSlot, ev.UsedWithItemSlot
			break
		}
	}
	if pot == "" {
		return false
	}
	p := ev.Player
	if skillLevel(p, game.SkillCooking) < 20 {
		p.SendMessage("You need a Cooking level of 20 to make tea.")
		return true
	}
	_ = otherSlot
	p.Inventory().Delete(boiled, 1)
	p.Inventory().Adds(s.teaKettleID("poh_kettle_empty"), 1)
	p.Inventory().SetItem(potSlot, game.NewItem(s.teaItemID("poh_teapot_"+pot+"_1"), 1))
	p.Inventory().RefreshItems()
	p.Skills().AddExperiences(game.SkillCooking, 52)
	p.SendMessage("You pour the hot water into the teapot.")
	return true
}

// addLeaves adds tea leaves to an empty teapot
// (Tea.Construction.js:92-100).
func (s *shared) addLeaves(ev *plugins.PluginItemOnItemEvent) bool {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return false
	}
	leaves := s.teaKettleID("poh_tea_leaves")
	var pot string
	var potSlot int
	for prefix := range teaPots {
		empty := s.teaItemID("poh_teapot_" + prefix + "_empty")
		if (ev.UsedItemID == leaves && ev.UsedWithItemID == empty) ||
			(ev.UsedItemID == empty && ev.UsedWithItemID == leaves) {
			pot = prefix
			if ev.UsedItemID == empty {
				potSlot = ev.UsedItemSlot
			} else {
				potSlot = ev.UsedWithItemSlot
			}
			break
		}
	}
	if pot == "" {
		return false
	}
	p := ev.Player
	p.Inventory().Delete(leaves, 1)
	p.Inventory().SetItem(potSlot, game.NewItem(s.teaItemID("poh_teapot_"+pot+"_leaves"), 1))
	p.Inventory().RefreshItems()
	p.SendMessage("You add the tea leaves to the teapot.")
	return true
}

// pourTea pours a cup of tea from a teapot
// (Tea.Construction.js:102-130).
func (s *shared) pourTea(ev *plugins.PluginItemOnItemEvent) bool {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return false
	}
	var pot, cup string
	var potSlot, cupSlot, servings int
	for prefix, cupPrefix := range teaPots {
		for n := 1; n <= 4; n++ {
			full := s.teaItemID("poh_teapot_" + prefix + "_" + string(rune('0'+n)))
			empty := s.teaItemID("poh_" + cupPrefix + "cup_empty")
			if (ev.UsedItemID == full && ev.UsedWithItemID == empty) ||
				(ev.UsedItemID == empty && ev.UsedWithItemID == full) {
				pot, cup, servings = prefix, cupPrefix, n
				if ev.UsedItemID == full {
					potSlot, cupSlot = ev.UsedItemSlot, ev.UsedWithItemSlot
				} else {
					potSlot, cupSlot = ev.UsedWithItemSlot, ev.UsedItemSlot
				}
			}
		}
	}
	if pot == "" {
		return false
	}
	p := ev.Player
	if servings > 1 {
		p.Inventory().SetItem(potSlot, game.NewItem(s.teaItemID("poh_teapot_"+pot+"_"+string(rune('0'+servings-1))), 1))
	} else {
		p.Inventory().SetItem(potSlot, game.NewItem(s.teaItemID("poh_teapot_"+pot+"_empty"), 1))
	}
	p.Inventory().SetItem(cupSlot, game.NewItem(s.teaItemID("poh_"+cup+"cup_tea"), 1))
	p.Inventory().RefreshItems()
	p.SendMessage("You pour a cup of tea.")
	return true
}

// addMilk adds milk to a cup of tea
// (Tea.Construction.js:132-145).
func (s *shared) addMilk(ev *plugins.PluginItemOnItemEvent) bool {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return false
	}
	milk := s.objID("bucket_of_milk", "Bucket of milk")
	var cup string
	var cupSlot int
	for _, cupPrefix := range teaPots {
		tea := s.teaItemID("poh_" + cupPrefix + "cup_tea")
		if (ev.UsedItemID == milk && ev.UsedWithItemID == tea) ||
			(ev.UsedItemID == tea && ev.UsedWithItemID == milk) {
			cup = cupPrefix
			if ev.UsedItemID == tea {
				cupSlot = ev.UsedItemSlot
			} else {
				cupSlot = ev.UsedWithItemSlot
			}
			break
		}
	}
	if cup == "" {
		return false
	}
	p := ev.Player
	p.Inventory().Delete(milk, 1)
	p.Inventory().Adds(s.objID("bucket", "Bucket"), 1)
	p.Inventory().SetItem(cupSlot, game.NewItem(s.teaItemID("poh_"+cup+"cup_tea_milky"), 1))
	p.Inventory().RefreshItems()
	p.SendMessage("You add milk to the tea.")
	return true
}

// LeftWithTea removes cups of tea from a player leaving the
// house (Tea.Construction.js:147-155). Exported for Slice
// B's house exit.
func (s *shared) LeftWithTea(p *game.Player) {
	if p == nil {
		return
	}
	inv := p.Inventory()
	for slot := 0; slot < inv.Capacity(); slot++ {
		item := inv.ForSlot(slot)
		if item.ID() == 0 {
			continue
		}
		name := s.itemName(item.ID())
		if name == "Cup of tea" || name == "Cup of milky tea" {
			inv.Delete(item.ID(), item.Amount())
		}
	}
	inv.RefreshItems()
}

// registerTea wires the tea kettle and teapots
// (Tea.Construction.js attachTea:157-161).
func (s *shared) registerTea(api *plugins.Api) {
	api.OnObjectInteractionNamed("Stove", map[string]plugins.ObjectInteractionHandler{
		"Boil": func(ev *plugins.ObjectInteractionEvent) bool { return s.boilKettle(ev) },
		"Take": func(ev *plugins.ObjectInteractionEvent) bool { return s.takeKettle(ev) },
	})
	api.OnItemOnObject(func(ev *plugins.ItemOnObjectEvent) {
		s.fillKettle(ev)
	}, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnItemOnItem(func(ev *plugins.PluginItemOnItemEvent) {
		if s.brewTea(ev) || s.addLeaves(ev) || s.pourTea(ev) || s.addMilk(ev) {
			ev.Handled = true
		}
	}, &plugins.ItemUseFilter{Noted: boolPtr(false)})
}

// Cargo hold state operations (Cargo.Sailing.js): what the
// hold accepts, storing and counting, shared by the cargo
// hold interface, the sidepanel and the shipwright.
package sailing

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// cargoState is slice D's per-plugin state (cargo-hold
// interface sessions).
type cargoState struct {
	open map[*game.Player]*cargoSession
}

// repairKits maps each repair kit item id to the hitpoints
// it repairs (Cargo.Sailing.js:14-22).
var repairKits = map[int]int{
	31964: 5,  // Repair kit
	31967: 10, // Oak repair kit
	31970: 20, // Teak repair kit
	31973: 30, // Mahogany repair kit
	31976: 40, // Camphor repair kit
	31979: 45, // Ironwood repair kit
	31982: 50, // Rosewood repair kit
}

const repairKitItem = 31964

// firstCargoInventory is boat slot 0's hold inventory id
// (Cargo.Sailing.js:25); otherInventory marks a hold sent as
// an "other" inventory (Cargo.Sailing.js:27-28).
const (
	firstCargoInventory = 963
	otherInventory      = 32768
)

// toolUnlockVarbits maps quest-progress varbits to the
// values that show a tool (Cargo.Sailing.js:34).
var toolUnlockVarbits = map[int]int{18314: 50, 18282: 40, 18317: 20, 1895: 40}

// inventoryIDOf is the hold's inventory id
// (Cargo.Sailing.js:77-79).
func inventoryIDOf(boat *game.OwnedBoat) int { return firstCargoInventory + boat.Slot }

// sentInventoryIDOf is the hold's sent ("other") inventory
// id (Cargo.Sailing.js:81-83).
func sentInventoryIDOf(boat *game.OwnedBoat) int {
	return inventoryIDOf(boat) + otherInventory
}

// countIn counts an item in the hold (Cargo.Sailing.js:
// 85-87).
func countIn(boat *game.OwnedBoat, itemID int) int {
	total := 0
	for _, slot := range boat.Cargo {
		if slot != nil && slot.ID == itemID {
			total += slot.Amount
		}
	}
	return total
}

// repairKitUses counts the hold's repair kits by the
// hitpoints they repair (Cargo.Sailing.js:91-93).
func repairKitUses(boat *game.OwnedBoat) int {
	total := 0
	for kit, heals := range repairKits {
		total += countIn(boat, kit) * heals
	}
	return total
}

// capacityOf is the hold's slot count for the boat's built
// cargo hold (Cargo.Sailing.js:74-76).
func (s *shared) capacityOf(boat *game.OwnedBoat) int {
	if s.tables == nil {
		return 0
	}
	return s.tables.cargoCapacityOf(boat)
}

// registerCargo wires slice D (the cargo-hold interface and
// its operations).
func (s *shared) registerCargo() {
	s.registerCargoHold()
}

// categoryOf returns the storable category of an item, or
// "" (Cargo.Sailing.js:41-54). Resolution by item name
// happened at load (Tables.CargoItemCategory).
func (s *shared) categoryOf(itemID int) string {
	if s.tables == nil {
		return ""
	}
	return s.tables.CargoItemCategory[itemID]
}

// toolFor returns the tools-compartment entry an item
// belongs to (Cargo.Sailing.js:56-58).
func (s *shared) toolFor(itemID int) *CargoToolRow {
	if s.tables == nil {
		return nil
	}
	for i := range s.tables.Cargo.Tools {
		for _, accept := range s.tables.Cargo.Tools[i].Accept {
			if accept == itemID {
				return &s.tables.Cargo.Tools[i]
			}
		}
	}
	return nil
}

// toolAt returns the tool at a compartment slot
// (Cargo.Sailing.js:60-62).
func (s *shared) toolAt(slot int) *CargoToolRow {
	if s.tables == nil {
		return nil
	}
	for i := range s.tables.Cargo.Tools {
		if s.tables.Cargo.Tools[i].Slot == slot {
			return &s.tables.Cargo.Tools[i]
		}
	}
	return nil
}

// isStorable reports whether the hold accepts an item
// (Cargo.Sailing.js:64-66).
func (s *shared) isStorable(itemID int) bool {
	return s.toolFor(itemID) != nil || s.categoryOf(itemID) != ""
}

// isStackable reports whether an item stacks
// (Cargo.Sailing.js:68-70).
func (s *shared) isStackable(itemID int) bool {
	if s.tables == nil || s.tables.defs == nil {
		return false
	}
	obj := s.tables.defs.GetItem(itemID)
	return obj != nil && obj.Stackability == cache.ObjStackabilityAlways
}

// storeCargo stores up to amount of an item in the hold and
// returns how many were stored (Cargo.Sailing.js:95-125).
func (s *shared) storeCargo(boat *game.OwnedBoat, itemID, amount int) int {
	capacity := s.capacityOf(boat)
	for len(boat.Cargo) < capacity {
		boat.Cargo = append(boat.Cargo, nil)
	}
	freeSlot := func() int {
		for slot := 0; slot < capacity && slot < len(boat.Cargo); slot++ {
			if boat.Cargo[slot] == nil {
				return slot
			}
		}
		return -1
	}
	if s.isStackable(itemID) {
		for _, slot := range boat.Cargo {
			if slot != nil && slot.ID == itemID {
				slot.Amount += amount
				return amount
			}
		}
		slot := freeSlot()
		if slot < 0 {
			return 0
		}
		boat.Cargo[slot] = &game.CargoSlot{ID: itemID, Amount: amount}
		return amount
	}
	stored := 0
	for stored < amount {
		slot := freeSlot()
		if slot < 0 {
			break
		}
		boat.Cargo[slot] = &game.CargoSlot{ID: itemID, Amount: 1}
		stored++
	}
	return stored
}

// takeCargo takes up to amount of the item in fromSlot,
// then from its other slots (Cargo.Sailing.js:131-145).
func (s *shared) takeCargo(boat *game.OwnedBoat, fromSlot, itemID, amount int) int {
	seen := map[int]bool{}
	var slots []int
	add := func(slot int) {
		if !seen[slot] {
			seen[slot] = true
			slots = append(slots, slot)
		}
	}
	add(fromSlot)
	for slot := range boat.Cargo {
		add(slot)
	}
	taken := 0
	for _, slot := range slots {
		if slot < 0 || slot >= len(boat.Cargo) {
			continue
		}
		entry := boat.Cargo[slot]
		if entry == nil || entry.ID != itemID || taken >= amount {
			continue
		}
		part := entry.Amount
		if part > amount-taken {
			part = amount - taken
		}
		entry.Amount -= part
		taken += part
		if entry.Amount <= 0 {
			boat.Cargo[slot] = nil
		}
	}
	return taken
}

// fitCargoInto makes the hold's cargo fit in capacity slots
// (Cargo.Sailing.js:151-164).
func fitCargoInto(boat *game.OwnedBoat, capacity int) bool {
	occupied := 0
	for _, slot := range boat.Cargo {
		if slot != nil {
			occupied++
		}
	}
	if occupied > capacity {
		return false
	}
	for slot := capacity; slot < len(boat.Cargo); slot++ {
		if boat.Cargo[slot] == nil {
			continue
		}
		free := 0
		for free < len(boat.Cargo) && boat.Cargo[free] != nil {
			free++
		}
		if free >= len(boat.Cargo) {
			break
		}
		boat.Cargo[free] = boat.Cargo[slot]
		boat.Cargo[slot] = nil
	}
	return true
}

// sendToolUnlocks sends the tool unlock varbits if the
// player turned them on with ::sailingtools
// (Cargo.Sailing.js:166-171).
func (s *shared) sendToolUnlocks(p *game.Player) {
	unlocked, _ := p.GetAttribute(attrToolsUnlocked).(bool)
	if !unlocked {
		return
	}
	for varbit, value := range toolUnlockVarbits {
		sendVarbit(p, varbit, value)
	}
}

// holdsLostOnRecovery reports whether the hold carries
// anything a shipwright's recovery loses
// (Cargo.Sailing.js:173-176).
func (s *shared) holdsLostOnRecovery(boat *game.OwnedBoat) bool {
	if boat == nil || s.tables == nil {
		return false
	}
	for _, slot := range boat.Cargo {
		if slot == nil {
			continue
		}
		if category, ok := s.tables.Cargo.Categories[s.categoryOf(slot.ID)]; ok && category.LostOnRecovery {
			return true
		}
	}
	return false
}

// dropLostOnRecovery drops what a shipwright's recovery
// loses (Cargo.Sailing.js:178-183).
func (s *shared) dropLostOnRecovery(boat *game.OwnedBoat) {
	if boat == nil || s.tables == nil {
		return
	}
	for i, slot := range boat.Cargo {
		if slot == nil {
			continue
		}
		if category, ok := s.tables.Cargo.Categories[s.categoryOf(slot.ID)]; ok && category.LostOnRecovery {
			boat.Cargo[i] = nil
		}
	}
}

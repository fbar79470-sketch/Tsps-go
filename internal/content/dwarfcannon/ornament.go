package dwarfcannon

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The shattered cannon ornament kit (Ornament.
// DwarfCannon.js): used on a plain part it ornaments
// it; "Dismantle" on an ornament part gives both back.

func ornamentOf(plain int) (int, bool) {
	for i, part := range kinds["plain"].parts {
		if part == plain {
			return kinds["ornament"].parts[i], true
		}
	}
	return 0, false
}

func plainOf(ornament int) (int, bool) {
	for i, part := range kinds["ornament"].parts {
		if part == ornament {
			return kinds["plain"].parts[i], true
		}
	}
	return 0, false
}

func (s *shared) applyKitAction(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return s.applyKit(event)
}

func (s *shared) applyKit(event *plugins.PluginItemOnItemEvent) bool {
	p := event.Player
	partID := event.UsedWithItemID
	if event.UsedWithItemID == ornamentKitItem {
		partID = event.UsedItemID
	} else if event.UsedItemID != ornamentKitItem {
		return false
	}
	ornament, ok := ornamentOf(partID)
	if !ok || !p.Inventory().Contains(ornamentKitItem) ||
		!p.Inventory().Contains(partID) {
		return false
	}
	p.Inventory().Delete(ornamentKitItem, 1)
	p.Inventory().Delete(partID, 1)
	p.Inventory().Adds(ornament, 1)
	return true
}

func (s *shared) dismantleAction(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return s.dismantle(event.Player, event.ItemID, event.Slot)
}

func (s *shared) dismantle(p *game.Player, itemID, slot int) bool {
	plain, ok := plainOf(itemID)
	if !ok {
		return false
	}
	if p.Inventory().GetFreeSlots() < 1 {
		p.SendMessage("You need a free inventory slot to dismantle that.")
		return true
	}
	p.Inventory().DeleteAtSlot(slot, 1, true)
	p.Inventory().Adds(plain, 1)
	p.Inventory().Adds(ornamentKitItem, 1)
	return true
}

package skillcapes

// WornVariants.SkillCapes.js (62 lines): capes that become another
// item while worn, as live OSRS swaps them (rsprox captures:
// wearing skillcape_max puts skillcape_max_worn in the cape slot,
// and removing it gives the inventory cape back). The worn ids
// carry the equipment-tab options; the Agility cape does the same,
// trimmed and untrimmed (the only skillcape rows with worn /
// trimmedWorn gamevals in data/skillcapes.json).
//
// Normalisation runs on every equipment change and at login (the
// login pass also cleans the banks, so a worn id banked by any
// route comes back as the plain cape).

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// wornUnit is the WornVariants unit's state: the item<->worn id
// pairs (WORN_BY_ITEM / ITEM_BY_WORN, WornVariants:8-22).
type wornUnit struct {
	s          *state
	wornByItem map[int]int
	itemByWorn map[int]int
}

// newWornUnit builds the pairs from the max cape and every cape row
// carrying a worn variant (buildPairs, WornVariants:11-22). A cape
// row's Worn / TrimmedWorn is -1 when the json has no such gameval
// (common.go's table), matching upstream's null checks.
func newWornUnit(s *state) *wornUnit {
	pairs := [][2]int{{maxCapeID, maxWornID}}
	for i := range capes {
		c := &capes[i]
		if c.Worn > 0 {
			pairs = append(pairs, [2]int{c.Cape, c.Worn})
		}
		if c.TrimmedWorn > 0 {
			pairs = append(pairs, [2]int{c.Trimmed, c.TrimmedWorn})
		}
	}
	return newWornUnitFromPairs(s, pairs)
}

func newWornUnitFromPairs(s *state, pairs [][2]int) *wornUnit {
	u := &wornUnit{
		s:          s,
		wornByItem: make(map[int]int, len(pairs)),
		itemByWorn: make(map[int]int, len(pairs)),
	}
	for _, pair := range pairs {
		if pair[0] <= 0 || pair[1] <= 0 {
			continue
		}
		u.wornByItem[pair[0]] = pair[1]
		u.itemByWorn[pair[1]] = pair[0]
	}
	return u
}

// wornSwapIn swaps ids in place through a container, reporting
// whether anything changed (swapIn, WornVariants:24-35). Go items
// are values, so each swap is a read-modify-write through the
// container, preserving amount and meta.
func wornSwapIn(items []game.Item, set func(slot int, item game.Item), swap map[int]int) bool {
	changed := false
	for slot, item := range items {
		if next, ok := swap[item.ID()]; ok {
			item.SetID(next)
			set(slot, item)
			changed = true
		}
	}
	return changed
}

// normalise puts the worn id in the cape slot and the plain id back
// everywhere in the inventory (normalise, WornVariants:37-47),
// refreshing each container it changed. Refreshing the equipment
// re-emits "equipment:changed" through the coordinator's
// OnEquipmentChanged wiring; the second pass finds nothing to swap
// (the worn id is not a wornByItem key), so it terminates, exactly
// as upstream's refreshItems re-entry does.
func (u *wornUnit) normalise(p *game.Player) {
	if p == nil {
		return
	}
	equipment := p.Equipment()
	cape := equipment.ItemAt(game.CapeSlot)
	if worn, ok := u.wornByItem[cape.ID()]; ok {
		cape.SetID(worn)
		equipment.SetItem(game.CapeSlot, cape)
		equipment.RefreshItems()
	}
	inventory := p.Inventory()
	if wornSwapIn(inventory.Items(), inventory.SetItem, u.itemByWorn) {
		inventory.RefreshItems()
	}
}

// normaliseOnLogin is normalise plus the banks (normaliseOnLogin,
// WornVariants:49-55). Bank swaps get no refresh, as upstream.
func (u *wornUnit) normaliseOnLogin(p *game.Player) {
	if p == nil {
		return
	}
	u.normalise(p)
	for tab := 0; tab < p.BankCount(); tab++ {
		bank := p.Bank(tab)
		if bank == nil {
			continue
		}
		wornSwapIn(bank.Items(), bank.SetItem, u.itemByWorn)
	}
}

// attachWornVariants wires the WornVariants unit
// (attachWornVariants, WornVariants:57-61).
func attachWornVariants(s *state) {
	if s == nil || s.api == nil {
		return
	}
	u := newWornUnit(s)
	s.api.OnCustomEvent("equipment:changed", func(payload any) {
		if ev, ok := payload.(*game.EquipmentChangedEvent); ok && ev != nil {
			u.normalise(ev.Player)
		}
	})
	s.api.OnPlayerLogin(func(ev *plugins.PlayerLoginEvent) {
		if ev != nil {
			u.normaliseOnLogin(ev.Player)
		}
	})
}

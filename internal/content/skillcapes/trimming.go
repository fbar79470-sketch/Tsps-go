// Trimming.SkillCapes.js (63 lines): trimming (Wiki: Cape of
// Accomplishment, "Trimmed"): a player's first skillcape is
// untrimmed; once they reach 99 in a second skill, every
// untrimmed skillcape they own — carried, worn or banked —
// becomes trimmed, and so does any they pick up later. The
// Quest point, Achievement diary and Music capes trim by
// their own option and are left alone.
package skillcapes

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// trimmedByID maps an untrimmed cape id to its trimmed form
// (TRIMMED_BY_ID), including the Agility worn pair.
var trimmedByID = map[int]int{}

func init() {
	for i := range capes {
		c := &capes[i]
		trimmedByID[c.Cape] = c.Trimmed
		if c.Worn > 0 && c.TrimmedWorn > 0 {
			trimmedByID[c.Worn] = c.TrimmedWorn
		}
	}
}

// trimIn trims every untrimmed skillcape in the container,
// rewriting slots in place (Go items are values: read-modify-
// write through SetItem, keeping amount and meta). It reports
// whether anything changed.
type trimContainer interface {
	Items() []game.Item
	SetItem(slot int, item game.Item)
}

func trimIn(container trimContainer) bool {
	if container == nil {
		return false
	}
	changed := false
	for slot, item := range container.Items() {
		if trimmed, ok := trimmedByID[item.ID()]; ok {
			item.SetID(trimmed)
			container.SetItem(slot, item)
			changed = true
		}
	}
	return changed
}

// trimOwned trims every skillcape the player owns; nothing
// until they have two 99s.
func trimOwned(p *game.Player) {
	if p == nil || count99s(p) < 2 {
		return
	}
	if trimIn(p.Inventory()) {
		p.Inventory().RefreshItems()
	}
	if trimIn(p.Equipment()) {
		p.Equipment().RefreshItems()
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		trimIn(p.Bank(tab))
	}
}

// attachTrimming wires the Trimming unit (attachTrimming):
// on reaching a second 99, on login, and on pickup.
func attachTrimming(s *state) {
	if s == nil || s.api == nil {
		return
	}
	api := s.api
	api.OnPlayerLevelUp(func(event *plugins.PlayerLevelUpEvent) {
		if event != nil && event.OldLevel < maxLevel && event.NewLevel >= maxLevel {
			trimOwned(event.Player)
		}
	})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			trimOwned(event.Player)
		}
	})
	api.OnGroundItemPickup(func(event *plugins.GroundItemPickupEvent) {
		// An untrimmed cape picked up by a player with two
		// 99s comes up trimmed.
		if event == nil || event.Player == nil || event.GroundItem == nil {
			return
		}
		trimmed, ok := trimmedByID[event.GroundItem.ItemID]
		if !ok || count99s(event.Player) < 2 {
			return
		}
		event.GroundItem.ItemID = trimmed
	})
}

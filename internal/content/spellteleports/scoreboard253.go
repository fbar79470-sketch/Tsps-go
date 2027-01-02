package spellteleports

// Phase 253 gap fix: spell teleport scoreboard.
//
// Teleport tablets broken and Wilderness warnings answered
// left no record, and tablets carried / warnings still on
// were visible only in the inventory and All Settings.
// ::tablets / spell-teleports:scoreboard now report the
// standing anywhere; a tablet actually broken, a refused
// break, and a warning shown, confirmed or declined count
// lifetime. Read-only otherwise.

import (
	"fmt"
	"sort"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime spell-teleport totals (Phase 253).
const (
	tabletsBrokenAttr253 = "spell-teleports:tablets-broken"
	tabletRefusals253    = "spell-teleports:tablet-refusals"
	warningsShown253     = "spell-teleports:warnings-shown"
	warningsConfirmed253 = "spell-teleports:warnings-confirmed"
	warningsDeclined253  = "spell-teleports:warnings-declined"
	lastTabletAttr253    = "spell-teleports:last-tablet"
)

func attr253(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	switch v := p.GetAttribute(key).(type) {
	case int:
		if v > 0 {
			return v
		}
	case float64:
		if v > 0 {
			return int(v)
		}
	}
	return 0
}

func bump253(p *game.Player, key string) {
	if p != nil {
		p.SetAttribute(key, attr253(p, key)+1)
	}
}

// spellTeleportScoreboard253 is the scoreboard snapshot:
// lifetime tablets/warnings, tablets carried by name,
// warnings still on and Magic standing. Read-only.
func (s *spellTeleports) spellTeleportScoreboard253(p *game.Player) map[string]any {
	board := map[string]any{
		"tabletsBroken": 0, "tabletRefusals": 0,
		"warningsShown": 0, "warningsConfirmed": 0,
		"warningsDeclined": 0, "lastTablet": "",
		"tabletsHeld": 0, "tabletKindsHeld": 0,
		"tabletKinds": []string{}, "houseTabletsHeld": 0,
		"tabletKindsTotal": len(teleportTabletNames),
		"warningsOn":       0, "warningsTotal": len(spellWarnings),
		"warningSpellsOn": []string{}, "magicLevel": 0,
	}
	if p == nil {
		return board
	}
	board["tabletsBroken"] = attr253(p, tabletsBrokenAttr253)
	board["tabletRefusals"] = attr253(p, tabletRefusals253)
	board["warningsShown"] = attr253(p, warningsShown253)
	board["warningsConfirmed"] = attr253(p, warningsConfirmed253)
	board["warningsDeclined"] = attr253(p, warningsDeclined253)
	if last, _ := p.GetAttribute(lastTabletAttr253).(string); last != "" {
		board["lastTablet"] = last
	}
	if skills := p.Skills(); skills != nil {
		board["magicLevel"] = skills.CurrentLevel(game.SkillMagic)
	}
	wanted := map[string]string{}
	for _, name := range teleportTabletNames {
		wanted[strings.ToLower(name)] = name
	}
	kinds := map[string]bool{}
	if inv := p.Inventory(); inv != nil {
		held, house := 0, 0
		for _, item := range inv.Items() {
			if !item.IsValid() {
				continue
			}
			name, ok := wanted[strings.ToLower(p.ItemName(item.ID()))]
			if !ok {
				continue
			}
			amount := item.Amount()
			if amount < 1 {
				amount = 1
			}
			held += amount
			kinds[name] = true
			if name == "Teleport to house" {
				house += amount
			}
		}
		board["tabletsHeld"] = held
		board["houseTabletsHeld"] = house
	}
	names := make([]string, 0, len(kinds))
	for kind := range kinds {
		names = append(names, kind)
	}
	sort.Strings(names)
	board["tabletKinds"] = names
	board["tabletKindsHeld"] = len(names)
	on := []string{}
	if s != nil {
		for name, warning := range spellWarnings {
			if s.warningOn(p, warning) {
				on = append(on, name)
			}
		}
	}
	sort.Strings(on)
	board["warningSpellsOn"] = on
	board["warningsOn"] = len(on)
	return board
}

// spellTeleportScoreboardLine253 renders the scoreboard.
func (s *spellTeleports) spellTeleportScoreboardLine253(p *game.Player) string {
	board := s.spellTeleportScoreboard253(p)
	return fmt.Sprintf(
		"Tablets: %d broken, %d refused lifetime; "+
			"%d held (%d kind(s)); Wilderness warnings "+
			"%d shown, %d confirmed, %d declined, %d still on.",
		board["tabletsBroken"], board["tabletRefusals"],
		board["tabletsHeld"], board["tabletKindsHeld"],
		board["warningsShown"], board["warningsConfirmed"],
		board["warningsDeclined"], board["warningsOn"])
}

func (s *spellTeleports) registerScoreboard253(api *plugins.Api) {
	for _, key := range []string{
		tabletsBrokenAttr253, tabletRefusals253,
		warningsShown253, warningsConfirmed253,
		warningsDeclined253,
	} {
		api.PersistAttribute(key, 0)
	}
	api.PersistAttribute(lastTabletAttr253, "")
	api.RegisterCommand("tablets",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.spellTeleportScoreboardLine253(event.Player))
			return true
		}, game.RightsNone, "Teleport tablet scoreboard")
	// spell-teleports:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("spell-teleports:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.spellTeleportScoreboard253(p) {
				req[key] = value
			}
		})
}

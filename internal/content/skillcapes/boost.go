package skillcapes

// Boost: the Go port of Boost.SkillCapes.js (83 lines).
// Putting a skillcape on, or its worn Boost option, raises
// the skill by 1 (to 100) for up to a minute, decaying as
// any other boost does. It cannot be used again until the
// skill is back to 99. The Hitpoints and Prayer capes boost
// at most once a minute (rsprox captures: "Your Skillcape
// of Hitpoints can only provide a hitpoint boost once per
// minute." on wearing it again). The max cape has no boost
// (it is not in capeByItem).
//
// GAP (named, fail closed): the worn Boost option arrives
// on the equipment tab (interface 1688), and the Go
// widget-action path has no equipment-slot item-action emit
// yet (internal/plugins/itemaction.go header), so in
// production only boost-on-wear fires until that emit
// lands. The handler below is complete for when it does.

import (
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	boostedLevel   = 100
	boostCooldown  = 100 // ticks (COOLDOWN_TICKS)
	boostOptionTxt = "Boost"
)

var boostCooldownMessages = map[string]string{
	"HITPOINTS": "Your Skillcape of Hitpoints can only provide a hitpoint boost once per minute.",
	"PRAYER":    "Your Skillcape of Prayer can only provide a prayer boost once per minute.",
}

// Each player's last Hitpoints/Prayer cape boost cycle, by
// username: kept on the Player object in TS's first form, a
// relog (a new Player) cleared it and the once-a-minute
// boost could be had again at once. Entries past the
// cooldown are dropped as boosts go (lastBoost).
var (
	boostMu       sync.Mutex
	boostLast     = map[string]map[string]int64{}
	boostWornCape = map[*game.Player]int{}
)

func boostKey(p *game.Player) string {
	if p == nil {
		return ""
	}
	return strings.ToLower(p.Username)
}

func forgetExpiredBoosts(now int64) {
	for key, boosts := range boostLast {
		expired := true
		for _, cycle := range boosts {
			if now-cycle < boostCooldown {
				expired = false
				break
			}
		}
		if expired {
			delete(boostLast, key)
		}
	}
}

// boostCape is boost(player, cape): raise the cape's skill
// by 1 towards 100 when the base level is 99 and the
// current level is not already above 99, subject to the
// Hitpoints/Prayer once-a-minute cooldown.
func (s *state) boostCape(p *game.Player, c *cape) {
	if p == nil || c == nil || p.Skills() == nil {
		return
	}
	skill, ok := skillIndex(c.SkillKey)
	if !ok {
		return
	}
	if baseLevel(p, c.SkillKey) < maxLevel {
		return
	}
	current := p.Skills().CurrentLevel(skill)
	if current > maxLevel {
		return
	}
	if cooldown, gated := boostCooldownMessages[c.SkillKey]; gated {
		now := s.cycle()
		key := boostKey(p)
		boostMu.Lock()
		last, seen := boostLast[key][c.SkillKey]
		if seen && now-last < boostCooldown {
			boostMu.Unlock()
			p.SendMessage(cooldown)
			return
		}
		forgetExpiredBoosts(now)
		if boostLast[key] == nil {
			boostLast[key] = map[string]int64{}
		}
		boostLast[key][c.SkillKey] = now
		boostMu.Unlock()
	}
	next := current + 1
	if next > boostedLevel {
		next = boostedLevel
	}
	p.Skills().SetCurrentLevel(skill, next, true)
	if next > current {
		recordBoost252(p, c.SkillKey)
	}
}

// boostOption is the worn Boost option (equipment tab only).
func (s *state) boostOption(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	c := capeByItem[event.ItemID]
	if c == nil || event.InterfaceID != game.EquipmentInventoryInterfaceID {
		return
	}
	if option, _ := itemOption(event); option != boostOptionTxt {
		return
	}
	event.Handled = true
	s.boostCape(event.Player, c)
}

// boostOnWear: a skillcape just put on boosts its skill.
// The Agility and max capes swap to their worn ids as they
// go on; only the first change counts (the previous id
// resolving to the same cape is not a new wear).
func (s *state) boostOnWear(payload any) {
	p := equipmentChangedPlayer(payload)
	if p == nil {
		return
	}
	id := capeSlotID(p)
	boostMu.Lock()
	previous, seen := boostWornCape[p]
	boostWornCape[p] = id
	boostMu.Unlock()
	if !seen || previous == id {
		return
	}
	if c := capeByItem[id]; c != nil && capeByItem[previous] != c {
		s.boostCape(p, c)
	}
}

// equipmentChangedPlayer reads the player out of an
// "equipment:changed" payload (the game event type, or a
// map payload from another content package).
func equipmentChangedPlayer(payload any) *game.Player {
	switch event := payload.(type) {
	case *game.EquipmentChangedEvent:
		if event != nil {
			return event.Player
		}
	case game.EquipmentChangedEvent:
		return event.Player
	case map[string]any:
		p, _ := event["player"].(*game.Player)
		return p
	}
	return nil
}

// rememberOnLogin seeds the worn-cape tracker so the cape
// worn at login does not boost on the first equipment
// refresh.
func (s *state) rememberOnLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	boostMu.Lock()
	boostWornCape[event.Player] = capeSlotID(event.Player)
	boostMu.Unlock()
}

func attachBoost(s *state) {
	if s == nil || s.api == nil {
		return
	}
	s.api.OnItemAction(s.boostOption)
	s.api.OnCustomEvent("equipment:changed", s.boostOnWear)
	s.api.OnPlayerLogin(s.rememberOnLogin)
}

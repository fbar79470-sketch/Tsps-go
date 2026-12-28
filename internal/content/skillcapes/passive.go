package skillcapes

// Passive.SkillCapes.js (34 lines): skillcape perks that hook another
// plugin's or the core's event (Wiki: Cape of Accomplishment).
//
//   - Mining: a worn Mining cape gives a 5% chance of an extra ore
//     from rocks up to adamantite ("mining:extra-ore", answered by
//     the mining package's ExtraOreRequest payload).
//   - Hitpoints: a worn Hitpoints cape heals a point every 30
//     seconds instead of every minute, as Rapid Heal does; the two
//     do not stack ("stats:hitpoints-regen", the game package's
//     HitpointsRegenRequest; setting Fast is idempotent, so a Rapid
//     Heal already on stays simply fast).
//
// The rest of the perks are asked for by their own plugins through
// "skillcape:has-perk" (common.go's answerer).

import (
	"math/rand/v2"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
)

const (
	// passiveExtraOreChance is EXTRA_ORE_CHANCE (Passive:15).
	passiveExtraOreChance = 0.05
	// passiveExtraOreMaxLevel is EXTRA_ORE_MAX_LEVEL (Passive:16):
	// adamantite rocks are level 70; runite (85) gets no bonus.
	passiveExtraOreMaxLevel = 70
	// passiveExtraOreMessage is EXTRA_ORE_MESSAGE (Passive:18;
	// rsprox captures 3139 and 3165, rev 232, spam after the ore
	// line).
	passiveExtraOreMessage = "Your cape allows you to mine an additional ore."
)

// passiveUnit is the Passive unit's state: the shared plugin state
// plus the injectable roll and perk check (tests). Production wires
// rand to math/rand/v2 and perk to common.go's hasPerk (worn cape
// only, as upstream: hasPerk(player, skill) with no inventory flag).
type passiveUnit struct {
	s    *state
	rand func() float64
	perk func(p *game.Player, skillKey string) bool
}

func newPassiveUnit(s *state) *passiveUnit {
	return &passiveUnit{
		s:    s,
		rand: rand.Float64,
		perk: func(p *game.Player, skillKey string) bool {
			return hasPerk(p, skillKey, false)
		},
	}
}

// extraOre answers "mining:extra-ore" (extraOre, Passive:20-25): a
// rock above adamantite, or no Mining cape perk, gets nothing;
// otherwise a 5% roll appends one bonus carrying the cape line. The
// mining package grants the ore and shows the message.
func (u *passiveUnit) extraOre(payload any) {
	req, ok := payload.(*mining.ExtraOreRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	if req.RockLevel > passiveExtraOreMaxLevel || !u.perk(req.Player, "MINING") {
		return
	}
	if u.rand() < passiveExtraOreChance {
		req.Bonuses = append(req.Bonuses, mining.ExtraOreBonus{Message: passiveExtraOreMessage})
	}
}

// hitpointsRegen answers "stats:hitpoints-regen" (hitpointsRegen,
// Passive:27-29): a worn Hitpoints cape makes the countdown fast.
func (u *passiveUnit) hitpointsRegen(payload any) {
	req, ok := payload.(*game.HitpointsRegenRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	if u.perk(req.Player, "HITPOINTS") {
		req.Fast = true
	}
}

// attachPassive wires the Passive unit (attachPassive, Passive:31-34).
func attachPassive(s *state) {
	if s == nil || s.api == nil {
		return
	}
	u := newPassiveUnit(s)
	s.api.OnCustomEvent("mining:extra-ore", u.extraOre)
	s.api.OnCustomEvent(game.HitpointsRegenEventName, u.hitpointsRegen)
}

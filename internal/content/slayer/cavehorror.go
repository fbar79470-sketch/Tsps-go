package slayer

// CaveHorror (CaveHorror.Slayer.js): cave horrors
// (docs/slayer.md, "Cave horrors"): magical melee, and a
// scream.
//
//   - Unless a witchwood icon is worn, every attack is the
//     scream: it always hits for a tenth of the player's base
//     Hitpoints level (rounded down), whatever their armour,
//     and only Protect from Melee stops it. The horror plays
//     its howl, the player the steam-head animation, on the
//     tick the hit lands, every 4 ticks.
//   - With the icon the horror picks between a kick (4 ticks)
//     and the scream (5 ticks) at random, and the scream rolls
//     as a regular attack.
//   - A regular attack is magical melee: it rolls accuracy
//     against the player's Magic defence and is blocked by
//     Protect from Melee (Wiki: Magical melee).
//
// The method embeds game.BaseCombatMethod and overrides the
// pieces TS overrides on MeleeCombatMethod. The upcoming
// map (TS's upcoming WeakMap) is keyed by the attacker's
// *game.Mobile and is tick-goroutine-only, like the rest of
// combat state. Protect from Melee stopping the scream is
// the engine's protection-prayer handling of a guaranteed
// melee hit (the scream is a melee hit that always lands);
// the method does not check the prayer itself.

import (
	"osrs-go-server/internal/game"
)

const (
	howlAnimation          = 4237
	screamPlayerAnimation  = 2835
	screamSound            = 497
	screamDamageDivisor    = 10
	iconKickAttackSpeed    = 4
	iconScreamAttackSpeed  = 5
	unprotectedAttackSpeed = 4
	screamChanceWithIcon   = 0.5
	witchwoodIconName      = "Witchwood icon"
)

// caveHorrorUpcoming is whether each horror's next attack is
// the scream, decided when its attack speed is asked for
// (icon only). Keyed by the attacker's Mobile.
var caveHorrorUpcoming = make(map[*game.Mobile]bool)

// caveHorrorMethod is the Cave Horror combat method.
type caveHorrorMethod struct {
	game.BaseCombatMethod
	scream     bool
	guaranteed bool
}

// Type is melee (the scream is a melee hit).
func (m *caveHorrorMethod) Type() game.CombatType { return game.CombatTypeMelee }

// isCaveHorrorPlayer reports whether a target is a player.
func isCaveHorrorPlayer(target *game.Mobile) bool {
	return target != nil && target.AsPlayer() != nil
}

// wearsWitchwoodIcon reports whether a player wears a
// witchwood icon in the amulet slot.
func wearsWitchwoodIcon(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	amulet := p.Equipment().ItemAt(game.AmuletSlot)
	return amulet.IsValid() && amulet.ID() > 0 && p.ItemName(amulet.ID()) == witchwoodIconName
}

// nextIsScream decides which attack comes next: without the
// icon always the scream, with it a coin toss (decided once,
// when the attack speed is asked for).
func (m *caveHorrorMethod) nextIsScream(attacker, target *game.Mobile) bool {
	player := target.AsPlayer()
	if player == nil {
		return false
	}
	if !wearsWitchwoodIcon(player) {
		return true
	}
	if _, ok := caveHorrorUpcoming[attacker]; !ok {
		caveHorrorUpcoming[attacker] = sharedFloat() < screamChanceWithIcon
	}
	return caveHorrorUpcoming[attacker]
}

// sharedFloat is the package random draw (the slayer
// package's rand seam when set, else rand/v2).
func sharedFloat() float64 {
	if plugin != nil {
		return plugin.float()
	}
	return 0.5
}

// AttackSpeed is 4 ticks unprotected; with the icon, 4 for a
// kick and 5 for a scream.
func (m *caveHorrorMethod) AttackSpeed(attacker *game.Mobile) int {
	target := attacker.GetCombat().Target()
	if !isCaveHorrorPlayer(target) || !wearsWitchwoodIcon(target.AsPlayer()) {
		return unprotectedAttackSpeed
	}
	if m.nextIsScream(attacker, target) {
		return iconScreamAttackSpeed
	}
	return iconKickAttackSpeed
}

// AccuracyDefenceType is Magic: a regular attack rolls
// accuracy against the player's Magic defence.
func (m *caveHorrorMethod) AccuracyDefenceType(combatType game.CombatType) *game.CombatType {
	magic := game.CombatTypeMagic
	return &magic
}

// Start opens the attack: a scream plays the howl, the sound
// and the player's steam-head animation; a kick starts as a
// regular melee attack.
func (m *caveHorrorMethod) Start(attacker, target *game.Mobile) {
	m.scream = m.nextIsScream(attacker, target)
	m.guaranteed = m.scream && !wearsWitchwoodIcon(target.AsPlayer())
	delete(caveHorrorUpcoming, attacker)
	if !m.scream {
		m.BaseCombatMethod.Start(attacker, target)
		return
	}
	attacker.PerformAnimation(howlAnimation, 0)
	game.SendSound(target, game.NewSound(screamSound, 1, 0, 0))
	target.PerformAnimation(screamPlayerAnimation, 0)
}

// PlaysBlockAnimation is false for a scream (its own player
// animation; a block animation would overwrite it).
func (m *caveHorrorMethod) PlaysBlockAnimation() bool { return !m.scream }

// Hits rolls the attack's hits: a guaranteed scream is a
// fixed-damage hit (a tenth of the base Hitpoints level,
// rounded down, accuracy not rolled); anything else is a
// regular melee hit.
func (m *caveHorrorMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	if !m.guaranteed {
		return []*game.PendingHit{game.NewPendingHit(attacker, target, m, 0)}
	}
	player := target.AsPlayer()
	damage := 0
	if player != nil {
		damage = maxSkillLevel(player, game.SkillHitpoints) / screamDamageDivisor
	}
	noAccuracy := false
	return []*game.PendingHit{game.NewPendingHitConfig(attacker, target, m, game.PendingHitConfig{
		Damage:       &damage,
		RollAccuracy: &noAccuracy,
	})}
}

// screamDamage is the scream's damage: a tenth of the base
// Hitpoints level, rounded down.
func screamDamage(p *game.Player) int {
	if p == nil {
		return 0
	}
	return maxSkillLevel(p, game.SkillHitpoints) / screamDamageDivisor
}

// registerCaveHorror wires CaveHorror: the method provider
// for the five cave horror NPC ids (resolved from the cache
// by name scan into Tables.CaveHorrorIDs — there is no
// CAVE_HORROR gameval in rev 242).
func (s *shared) registerCaveHorror() {
	if s.tables == nil || len(s.tables.CaveHorrorIDs) == 0 {
		return
	}
	s.api.RegisterNpcCombatMethodProvider(s.tables.CaveHorrorIDs, func(npc *game.NPC) any {
		return &caveHorrorMethod{}
	}, false)
}

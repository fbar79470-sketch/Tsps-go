package magearena

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// spells.go is Spells.MageArena.js: charging the god spells. A
// god spell may only be cast outside the Mage Arena once it has
// been cast 100 times inside the arena on a battle mage (a
// splash counts). One persisted counter per god doubles as the
// unlock flag. The gate rides onSpellDisabled, consulted before
// runes are consumed; the refusal message is throttled.

const castsRequired = 100
const denyMessageIntervalTicks = 2

// chargeOf is the player's cast count for a god, clamped.
func chargeOf(p *game.Player, g *god) int {
	if p == nil {
		return 0
	}
	n := attrInt(p.GetAttribute(g.counter))
	if n < 0 {
		return 0
	}
	if n > castsRequired {
		return castsRequired
	}
	return n
}

func spellUnlocked(p *game.Player, g *god) bool {
	return chargeOf(p, g) >= castsRequired
}

// spellOf is the spell the player just cast, wherever the
// combat state currently holds it.
func spellOf(p *game.Player) game.CombatSpell {
	if p == nil {
		return nil
	}
	combat := p.GetCombat()
	if spell := combat.SelectedSpell(); spell != nil {
		return spell
	}
	return combat.PreviousCast()
}

// awardCast counts one resolved cast on a battle mage.
func (s *shared) awardCast(p *game.Player, g *god) bool {
	current := chargeOf(p, g)
	if current >= castsRequired {
		return false
	}
	next := current + 1
	p.SetAttribute(g.counter, next)
	if next == castsRequired {
		p.SendMessage(fmt.Sprintf("You are now able to cast %s outside of the Mage Arena.", g.spellName))
	}
	return true
}

// hitResolved counts a resolved god-spell hit on a battle mage
// inside the arena (splash or not).
func (s *shared) hitResolved(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	attacker := event.Attacker.AsPlayer()
	target := event.Target.AsNPC()
	if attacker == nil || target == nil {
		return
	}
	if godByMage(target.ID) == nil || !inArena(attacker) {
		return
	}
	spell := spellOf(attacker)
	if spell == nil {
		return
	}
	if g := godBySpell(spell.SpellID()); g != nil {
		s.awardCast(attacker, g)
	}
}

func (s *shared) sendLockedMessage(p *game.Player, g *god) {
	now := s.now()
	s.mu.Lock()
	if now < s.lastDenied[p] {
		s.mu.Unlock()
		return
	}
	s.lastDenied[p] = now + denyMessageIntervalTicks
	s.mu.Unlock()
	p.SendMessage(fmt.Sprintf(
		"You need to cast %s 100 times inside the Mage Arena before you can cast it outside.",
		g.spellName))
}

// spellDisabled blocks a locked god spell outside the arena.
func (s *shared) spellDisabled(event *plugins.SpellDisabledEvent) {
	if event == nil || event.Player == nil {
		return
	}
	g := godBySpell(event.SpellID)
	if g == nil || inArena(event.Player) || spellUnlocked(event.Player, g) {
		return
	}
	// Content may lift the requirement (a league relic that
	// unlocks every spell). TS emits the spell id; the Go
	// payload carries the lower-cased spell name (the
	// established Go shape).
	unlock := &game.MagicSpellUnlockedPayload{
		Player: event.Player, Name: strings.ToLower(g.spellName),
	}
	s.emitEvent("magic:spell-unlocked", unlock)
	if unlock.Unlocked {
		return
	}
	disabled := true
	event.Disabled = &disabled
	s.sendLockedMessage(event.Player, g)
}

func (s *shared) registerSpells(api *plugins.Api) {
	for i := range gods {
		api.PersistAttribute(gods[i].counter)
	}
	api.OnSpellDisabled(s.spellDisabled)
	api.OnCombatHitResolved(s.hitResolved)
}

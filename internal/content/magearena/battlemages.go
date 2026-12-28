package magearena

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// battlemages.go is BattleMages.MageArena.js: the three battle
// mages (1610 Zamorak, 1611 Saradomin, 1612 Guthix). Each casts
// its own god spell (max hit 20) on a 4-tick cycle via a custom
// magic combat method. They are aggressive to any player not
// wearing their god's cape.
//
// Deviation: upstream patches each instance's isAggressiveTo
// and mutates the definition's aggression on startup. Go has
// neither seam, so aggression is a per-instance definition
// wrapper installed on the tick a player sees a (re)spawned
// mage (respawn clones lose it, as upstream), and the cape /
// unfinished-duel exclusions ride onCanAttack, which the
// aggression loop consults before engaging.

const battleMageAttackSpeed = 4

// wearsCape reports whether the player wears this god's cape
// (plain or imbued).
func wearsCape(p *game.Player, g *god) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	capeID := p.Equipment().ItemAt(game.CapeSlot).ID()
	for _, id := range g.capeIDs {
		if capeID == id {
			return true
		}
	}
	return false
}

// battleMageMethod is the god-spell method for one battle
// mage: cast its spell, land at the spell's own speed.
type battleMageMethod struct {
	game.CombatMethod // the shared magic method
	spellID           int
}

func (m *battleMageMethod) Start(attacker, target *game.Mobile) {
	if attacker != nil {
		attacker.GetCombat().SetCastSpell(game.GetCombatSpell(m.spellID))
	}
	m.CombatMethod.Start(attacker, target)
}

func (m *battleMageMethod) AttackSpeed(*game.Mobile) int {
	return battleMageAttackSpeed
}

func (m *battleMageMethod) Finished(attacker, _ *game.Mobile) {
	if attacker == nil {
		return
	}
	combat := attacker.GetCombat()
	combat.SetPreviousCast(game.GetCombatSpell(m.spellID))
	combat.SetCastSpell(nil)
}

// aggressiveDefinition wraps a battle mage's definition with
// aggressive: true, aggressiveTolerance: false (the monster
// dump says aggressive: false).
type aggressiveDefinition struct {
	game.NPCDefinition
}

func (aggressiveDefinition) IsAggressive() bool              { return true }
func (aggressiveDefinition) BuildsAggressionTolerance() bool { return false }

// patchBattleMage installs the aggressive definition wrapper
// on one mage instance, once.
func (s *shared) patchBattleMage(npc *game.NPC) {
	if npc == nil || godByMage(npc.ID) == nil {
		return
	}
	s.mu.Lock()
	if s.patched[npc] {
		s.mu.Unlock()
		return
	}
	s.patched[npc] = true
	s.mu.Unlock()
	npc.SetDefinition(aggressiveDefinition{npc.Definition()})
}

func (s *shared) processPlayer(event *plugins.PlayerProcessEvent) {
	if event == nil || !inArena(event.Player) {
		return
	}
	for _, npc := range event.Player.LocalNPCs() {
		s.patchBattleMage(npc)
	}
}

// keepDuelSeparate: the public arena remains PvP-enabled; an
// unfinished duel is exclusive of its battle mages, and a mage
// does not aggress a player wearing its god's cape.
func (s *shared) keepDuelSeparate(event *plugins.CanAttackEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	deny := false
	if attacker := event.Attacker.AsNPC(); attacker != nil {
		if g := godByMage(attacker.ID); g != nil {
			if target := event.Target.AsPlayer(); target != nil &&
				(s.hasUnfinishedDuel(target) || wearsCape(target, g)) {
				deny = true
			}
		}
	}
	if target := event.Target.AsNPC(); target != nil && godByMage(target.ID) != nil {
		if attacker := event.Attacker.AsPlayer(); attacker != nil && s.hasUnfinishedDuel(attacker) {
			deny = true
		}
	}
	if deny {
		allow := false
		event.Allow = &allow
	}
}

func (s *shared) registerBattleMages(api *plugins.Api) {
	api.OnPlayerProcess(s.processPlayer)
	api.OnCanAttack(s.keepDuelSeparate)
	for i := range gods {
		g := &gods[i]
		api.RegisterNpcCombatMethodProvider([]int{g.mageID},
			func(*game.NPC) any {
				return &battleMageMethod{CombatMethod: game.MagicMethod, spellID: g.spellID}
			})
	}
}

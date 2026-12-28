package slayer

// Combat (Combat.Slayer.js): the Slayer-level attack gate.
//
// Monsters with a Slayer level can't be attacked below it, on
// a task or not (Wiki: Slayer). The level is the NPC
// definition's; the message is captured. A refused attack
// resets combat, so the message is sent once per attempt.
//
// TS gates on onCanAttack, which fires on every attack
// attempt (click, auto-retaliation, re-attack), and so does
// Go: Mobile.AsNPC (game/combatant.go) resolves the target
// NPC from the CanAttackEvent's *game.Mobile, so the gate
// runs on Api.OnCanAttack exactly as TS does.
//
// Click-path trace (verified against the tree): the NPC
// attack-option click runs the onNpcAttackOption gate, then
// deps.CombatAttack (listeners/npc.go:612) -> combatAttack
// (cmd/server/combatwiring.go:162, player.getCombat().attack)
// -> Combat.Attack (game/combat.go:378) -> the per-tick
// PreMovementProcess (:512) and PostMovementProcess (:674)
// both call CanAttackPermission (:565, :692), which
// consults onCanAttack (duel branch directly, otherwise
// CanAttackByPolicy's global hook,
// game/combat_factory.go:578,676). Auto-retaliation fires
// through the same Combat.attack (scheduleRetaliation /
// checkPendingRetaliation -> c.attack,
// game/combat.go:1437,1463), and re-attacks re-check
// permission in the movement phases each cycle
// (executeAttack skips permission only because the movement
// phases already checked it, combat.go:1757). The click
// path therefore consults the gate, so no OnNpcAttackOption
// handler is kept: the CanAttack veto denies the attack and
// handleAttackDenied sends no second message for
// CanAttackCantAttackInArea (game/combat.go:1913), and the
// denial is not transient (isTransientDenial, :1878), so
// the attack cancels after one refusal and the message is
// sent once per attempt, as TS.

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const levelTooLowMessage = "You need a higher Slayer level to know how to wound this monster."

// canAttack gates onCanAttack on an NPC with a Slayer level
// above 1 (Combat.Slayer.js: canAttack): a player attacking
// below the level is refused with the captured message.
// Non-player attackers and non-NPC targets pass through
// (Allow stays nil — no opinion), exactly as TS returns
// early for them.
func (s *shared) canAttack(event *plugins.CanAttackEvent) {
	if event == nil {
		return
	}
	attacker := event.Attacker.AsPlayer()
	if attacker == nil {
		return
	}
	npc := event.Target.AsNPC()
	if npc == nil {
		return
	}
	required := s.npcSlayerLevel(npc)
	if required <= 1 {
		return
	}
	if skillLevel(attacker, game.SkillSlayer) >= required {
		return
	}
	s.message(attacker, levelTooLowMessage)
	event.Allow = plugins.BoolPtr(false)
}

// registerCombat wires Combat.
func (s *shared) registerCombat() {
	s.api.OnCanAttack(s.canAttack)
}

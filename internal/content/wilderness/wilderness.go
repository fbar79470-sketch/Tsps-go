// Package wilderness is the Go port of the Wilderness plugin's canAttack
// rule (server/plugins/areas/Wilderness.plugin.js, canAttack at lines
// 469-500, with canAttackByWildernessLevel at 170-177,
// wildernessAttackRange at 145-162, wildernessLevelOf at 130-145, and
// combatLevelOf at 120-128). It is the Wilderness PvP gate: it decides
// whether one player may attack another, by whether each is in the
// Wilderness and by the level-difference rule. It is the piece that
// unblocks player-targeted combat spells (Tele Block) and, with it,
// all player-vs-player combat in the Wilderness.
//
// This package ports ONLY the canAttack rule. The rest of the
// Wilderness plugin — the pvp_icons overlay, webs, obelisks, the
// Wilderness statistics, the canTeleport rule (the teleport handler
// already carries its own Wilderness level-20 check, and the area
// canTeleport hook would double-message), the Ferox Enclave and
// Resource Area helpers — is NOT ported. Those stay NOT STARTED.
//
// The rule is implemented as a GLOBAL onCanAttack hook, not as an
// Area.CanAttackHook: no Wilderness Area is ever registered in Go
// (the AreaManager carries the Wilderness zone, not an Area), and
// the global hook is the seam CanAttackByPolicy consults after the
// area hooks (internal/game/combat_factory.go:649). The allow-veto
// gate (internal/plugins/gates.go:83) means a deny here vetoes the
// attack outright, an allow lets the policy pass, and silence (nil)
// leaves the decision to the default (PvP denied, PvE allowed).
// No other plugin registers OnCanAttack, so this hook is the only
// voice on the global gate today.
//
// The rule, in substance (Wilderness.plugin.js:469-500):
//   - non-player pair: null (no opinion; PvE is not this rule's).
//   - warped-sceptre built-in spell in the Wilderness: false.
//     NOT ported — Go has no built-in-spell marker on the method,
//     and no sceptre content; the check is recorded as a residual.
//   - either side in a safe building: false.
//   - exactly one side in the Wilderness: false.
//   - neither side in the Wilderness: null (somebody else's rule
//     — duel arena, minigames — decides).
//   - bots sharing a clan chat: false. NOT ported — Go has no
//     clan-chat membership on the combatant; recorded as a residual.
//   - both in the Wilderness: the level-range rule. On a normal
//     world the range is min(attackerLevel, targetLevel) ||
//     max(attackerLevel, targetLevel) (a levelled tile on one side
//     keeps the other side's level); when the range is 0 the
//     attack is allowed (neither side has a levelled constraint).
//     When the combat-level difference exceeds the range, the
//     attack is denied and the attacker is told so, throttled to
//     one message per 2 ticks (DENY_MESSAGE_INTERVAL_TICKS = 2,
//     Wilderness.plugin.js:113).
//
// isInWilderness (Wilderness.plugin.js:215-217) is a tile's
// Wilderness level above 0 OR its PvP-ground membership
// (tileFacts.inWilderness = pvpArea && !safe). In Go that is
// IsInLocation: the level is only the tile level when in the
// Wilderness (see wildernessLevelOf), so the level arm adds
// nothing beyond IsInLocation, and IsInLocation is the whole
// rule.
//
// The Wilderness is resolved lazily (call-time) from the
// Api's AreaManager, never captured at Register: the hub
// loads plugins before the world is built, so the AreaManager
// is not installed yet at Register time (the hub-contract
// lesson, Phase 32/50). With no Wilderness installed the hook
// stays silent, so combat degrades to the default instead of
// panicking.
package wilderness

import (
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// denyMessageIntervalTicks is DENY_MESSAGE_INTERVAL_TICKS
// (Wilderness.plugin.js:113): the level-difference denial is
// told to the attacker at most once per 2 ticks.
const denyMessageIntervalTicks = 2

// levelDifferenceMessages is LEVEL_DIFFERENCE_MESSAGES
// (Wilderness.plugin.js:116-118), sent to the attacker when
// the combat-level difference is too great for the
// Wilderness level. Two SendMessage calls, one per line —
// the TS sends one message with a <br>, which the Go client
// does not render as a line break.
var levelDifferenceMessages = []string{
	"Your level difference is too great!",
	"You need to move deeper into the Wilderness.",
}

// wilderness is the plugin state: the Api (for the lazy
// Wilderness resolution and the cycle source) and the
// per-player deny-message throttle, keyed by the attacking
// player and holding the cycle before which no further
// denial message is sent.
type wilderness struct {
	api *plugins.Api

	mu   sync.Mutex
	wild *game.Wilderness
	// denyUntil maps an attacking player to the cycle before
	// which the level-difference denial is not repeated.
	denyUntil map[*game.Player]int64
}

// Plugin is the Wilderness canAttack plugin.
var Plugin = plugins.Plugin{
	Name:        "Wilderness",
	Description: "Wilderness PvP gate: whether one player may attack another, by Wilderness membership and the combat-level range rule.",
	Register: func(api *plugins.Api) {
		w := &wilderness{api: api, denyUntil: make(map[*game.Player]int64)}
		api.OnCanAttack(w.canAttack)
	},
}

func init() {
	plugins.Register(Plugin)
}

// resolveWilderness returns the Wilderness installed on the
// Api's AreaManager, resolving it lazily on first use and
// caching the result. A nil Api, no AreaManager, or an
// AreaManager with no Wilderness installed reads as no
// Wilderness — the hook then stays silent. The Api's
// AreaManager is *game.AreaManager in production (installed
// via Hub.SetAreaManager); a differently-typed manager reads
// as no Wilderness (the woodcutting/cluenests.go:242 pattern).
func (w *wilderness) resolveWilderness() *game.Wilderness {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.wild != nil {
		return w.wild
	}
	if w.api != nil {
		if am, ok := w.api.GetAreaManager().(*game.AreaManager); ok && am != nil {
			w.wild = am.Wilderness()
			return w.wild
		}
	}
	return nil
}

// canAttack is the onCanAttack hook (Wilderness.plugin.js:469-500).
// It sets event.Allow and returns: nil leaves the decision to
// the default; false denies the attack; true allows it.
func (w *wilderness) canAttack(event *plugins.CanAttackEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	// Non-player pair: null (Wilderness.plugin.js:474-476).
	if !event.Attacker.IsPlayer() || !event.Target.IsPlayer() {
		return
	}
	wild := w.resolveWilderness()
	if wild == nil {
		return
	}
	attackerLoc := event.Attacker.Location()
	targetLoc := event.Target.Location()
	// Either side in a safe building: false
	// (Wilderness.plugin.js:481-484).
	if wild.IsInSafeBuilding(attackerLoc) || wild.IsInSafeBuilding(targetLoc) {
		event.Allow = plugins.BoolPtr(false)
		return
	}
	attackerInWild := w.isInWilderness(wild, attackerLoc)
	targetInWild := w.isInWilderness(wild, targetLoc)
	if !attackerInWild || !targetInWild {
		// Exactly one side in the Wilderness: false; neither:
		// null (Wilderness.plugin.js:487-494).
		if attackerInWild || targetInWild {
			event.Allow = plugins.BoolPtr(false)
		}
		return
	}
	// Both in the Wilderness: the level-range rule
	// (Wilderness.plugin.js:496-498).
	if !w.canAttackByWildernessLevel(wild, event.Attacker, event.Target) {
		event.Allow = plugins.BoolPtr(false)
		return
	}
	event.Allow = plugins.BoolPtr(true)
}

// isInWilderness is isInWilderness (Wilderness.plugin.js:215-217):
// a tile's Wilderness level above 0, or its PvP-ground
// membership (tileFacts.inWilderness, pvpArea && !safe).
func (w *wilderness) isInWilderness(wild *game.Wilderness, loc game.Location) bool {
	return wild.IsInLocation(loc)
}

// canAttackByWildernessLevel is canAttackByWildernessLevel
// (Wilderness.plugin.js:170-177): the combat-level difference
// must fit the Wilderness attack range, or the attacker is
// told so (throttled to one message per 2 ticks).
func (w *wilderness) canAttackByWildernessLevel(wild *game.Wilderness, attacker, target *game.Mobile) bool {
	attackerLevel := wildernessLevelOf(wild, attacker.Location())
	targetLevel := wildernessLevelOf(wild, target.Location())
	attackRange := wildernessAttackRange(attackerLevel, targetLevel)
	if attackRange == 0 {
		return true
	}
	attackerCombat := combatLevelOf(attacker)
	targetCombat := combatLevelOf(target)
	if diff := attackerCombat - targetCombat; diff < 0 {
		if -diff > attackRange {
			w.sendLevelDifference(attacker)
			return false
		}
	} else if diff > attackRange {
		w.sendLevelDifference(attacker)
		return false
	}
	return true
}

// wildernessLevelOf is wildernessLevelOf (Wilderness.plugin.js:130-145):
// the stored Wilderness level if above 0, else the tile level
// when in the Wilderness, else 0. Go has no stored level (the
// overlay process that maintains it is not ported), so the
// rule is the tile level when in the Wilderness, else 0 —
// a safe-zone tile reads 0 even though the levelled strips
// run under it.
func wildernessLevelOf(wild *game.Wilderness, loc game.Location) int {
	if !wild.IsInLocation(loc) {
		return 0
	}
	return wild.LevelAt(loc.X, loc.Y)
}

// wildernessAttackRange is wildernessAttackRange
// (Wilderness.plugin.js:145-162) on a normal world: the
// minimum of the two Wilderness levels, or the maximum when
// the minimum is 0 (a levelled tile on one side keeps the
// other side's level). The PvP-world branch (+15 per levelled
// tile, configured range per unlevelled tile) is not ported:
// Go has no PvP world flag. A range of 0 means neither side
// has a levelled constraint, so the attack is allowed.
func wildernessAttackRange(attackerLevel, targetLevel int) int {
	if attackerLevel < targetLevel {
		if attackerLevel != 0 {
			return attackerLevel
		}
		return targetLevel
	}
	if targetLevel != 0 {
		return targetLevel
	}
	return attackerLevel
}

// combatLevelOf is combatLevelOf (Wilderness.plugin.js:120-128):
// the player's combat level, memoised for 1 tick in TS. Go
// computes it from the skills each call; the cost is the same
// small skill read, and the hook runs at most once per
// attack attempt.
func combatLevelOf(m *game.Mobile) int {
	if m == nil {
		return 0
	}
	p := m.AsPlayer()
	if p == nil || p.Skills() == nil {
		return 0
	}
	return p.Skills().CombatLevel()
}

// sendLevelDifference tells the attacker the level difference
// is too great, throttled to one message per
// denyMessageIntervalTicks (Wilderness.plugin.js:113, 171-173).
// The throttle is per attacking player, keyed on the player
// pointer, and reads the world cycle from the Api's Core.
func (w *wilderness) sendLevelDifference(attacker *game.Mobile) {
	p := attacker.AsPlayer()
	if p == nil {
		return
	}
	now := int64(0)
	if w.api != nil && w.api.Core() != nil {
		now = w.api.Core().Cycle()
	}
	w.mu.Lock()
	until, ok := w.denyUntil[p]
	if ok && now < until {
		w.mu.Unlock()
		return
	}
	w.denyUntil[p] = now + denyMessageIntervalTicks
	w.mu.Unlock()
	for _, line := range levelDifferenceMessages {
		p.SendMessage(line)
	}
}

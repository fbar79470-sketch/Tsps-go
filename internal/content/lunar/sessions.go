// Lunar sessions: the repeat loops (Bake Pie, String
// Jewellery, Plank Make), Dream, and the Spellbook Swap
// expiry, advanced by the global 1-tick task.
package lunar

import (
	"osrs-go-server/internal/game"
)

// sessionKind names what a session does.
type sessionKind int

const (
	// sessionRepeat is a repeating cast (Bake Pie, String
	// Jewellery, Plank Make): step runs every interval until
	// it returns false.
	sessionRepeat sessionKind = iota
	// sessionDream is Dream: a heal pulse every 33 ticks
	// until full Hitpoints or a poison splat wakes the caster.
	sessionDream
	// sessionSwap is a Spellbook Swap: back to Lunar at
	// expiresAt.
	sessionSwap
)

// lunarSession is one player's active Lunar loop or swap (the
// enchant enchantSession shape): the kind, the spell (for
// repeats), the world cycle of the next repeat cast, the tile
// the loop started on, the Dream tick counter and poison
// baseline, the swap expiry, and the step / onStop closures.
type lunarSession struct {
	kind          sessionKind
	spell         *lunarSpell
	nextCastAt    int64
	startLocation game.Location
	ticks         int
	poisonDamage  int
	expiresAt     int64
	step          func() bool
	onStop        func()
}

// sessionFor returns the player's active session, or nil
// (tests assert on loop state).
func (l *lunar) sessionFor(player *game.Player) *lunarSession {
	if l == nil {
		return nil
	}
	return l.sessions[player]
}

// startSession registers a session for the player, stopping
// any running one first (LunarSpells.interrupt: a new cast
// ends the caster's repeating spell or Dream), and schedules
// the global 1-tick task.
func (l *lunar) startSession(player *game.Player, sess *lunarSession) {
	if l == nil || player == nil || sess == nil {
		return
	}
	l.stopSession(player)
	l.sessions[player] = sess
	l.ensureTask()
}

// stopSession ends a player's session (LunarSpells
// stopEnchanting shape). A player with no session is a
// no-op. The onStop closure runs once, for the repeat's end
// emit or Dream's animation reset.
func (l *lunar) stopSession(player *game.Player) {
	if l == nil || player == nil {
		return
	}
	sess, ok := l.sessions[player]
	if !ok {
		return
	}
	delete(l.sessions, player)
	if sess.onStop != nil {
		sess.onStop()
	}
}

// processTick runs one tick of the global LunarTask (the
// enchant processTick shape): every session is advanced; a
// session that ends (or whose player is gone, dead, or walked
// off) is stopped. The swap check runs on the session's own
// expiry, not on movement — a swap survives walking.
func (l *lunar) processTick(cycle int64) {
	l.lastCycle.Store(cycle)
	for player, sess := range l.sessions {
		if player == nil || !player.IsRegistered() || player.Skills() == nil ||
			player.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
			l.stopSession(player)
			continue
		}
		if sess.kind == sessionSwap {
			l.tickSwap(player, sess, cycle)
			continue
		}
		// A one-step route can drain between task ticks, so
		// the queue alone misses the walk (the enchant
		// processTick comment).
		movement := player.MovementQueue()
		if (movement != nil && (movement.Size() > 0 || movement.IsMoving())) || player.ForceMovement() != nil ||
			!player.Location().Equals(sess.startLocation) {
			l.stopSession(player)
			continue
		}
		switch sess.kind {
		case sessionDream:
			l.tickDream(player, sess)
		case sessionRepeat:
			if cycle < sess.nextCastAt {
				continue
			}
			if sess.step == nil || !sess.step() {
				l.stopSession(player)
				continue
			}
			sess.nextCastAt = cycle + int64(l.repeatInterval(sess.spell))
		}
	}
}

// repeatInterval is the ticks between repeated casts of a
// repeat spell (LunarSpells.ts STRING_TICKS / BAKE_TICKS /
// PLANK_TICKS). A first repeat uses its own spacing where TS
// has one (Plank Make's 5); the session's nextCastAt already
// holds that first spacing when the session starts.
func (l *lunar) repeatInterval(spell *lunarSpell) int {
	if spell == nil {
		return bakeTicks
	}
	switch spell.name {
	case "String Jewellery":
		return stringTicks
	case "Bake Pie":
		return bakeTicks
	case "Plank Make":
		return plankTicks
	default:
		return bakeTicks
	}
}

// tickDream runs one Dream tick (LunarSpells.ts castDream):
// a poison splat wakes the caster, and 1 Hitpoint heals
// every 33 ticks until full.
func (l *lunar) tickDream(player *game.Player, sess *lunarSession) {
	if player.PoisonDamage() != sess.poisonDamage {
		l.stopSession(player)
		return
	}
	sess.ticks++
	if sess.ticks%dreamHealTicks == 0 {
		heal(player, 1)
	}
	if hitpointsOf(player) >= maxHitpointsOf(player) {
		l.stopSession(player)
	}
}

// tickSwap runs one Spellbook Swap tick
// (LunarSpells.ts expireSpellbookSwap, NetworkBuilder.ts:679):
// a swap the paid-cast path already ended (attribute gone)
// drops from the map, and a swap whose time is up clears the
// flag and restores the Lunar book.
func (l *lunar) tickSwap(player *game.Player, sess *lunarSession, cycle int64) {
	if player.GetAttribute(spellbookSwapAttribute) == nil {
		delete(l.sessions, player)
		return
	}
	if cycle < sess.expiresAt {
		return
	}
	player.SetAttribute(spellbookSwapAttribute, nil)
	delete(l.sessions, player)
	game.ChangeSpellbook(player, game.SpellbookLunar, true, nil)
}

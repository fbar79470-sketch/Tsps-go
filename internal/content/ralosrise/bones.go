// Breaking blessed bones into blessed bone shards with a
// chisel (BlessedBones.RalosRise.js): a chisel used on
// them, or their Break-down option, breaks one at once and
// then one every 4 ticks while that kind lasts, for 5
// Crafting experience each. Blessed superior dragon bones
// need 70 Prayer, as blessing them does. The hooks
// register by cache display name with an id-check inside,
// so name collisions (plain "Dagannoth bones" shares the
// blessed name) fall through.
package ralosrise

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/plugins/skillactions"
)

// breakSession is one player's active break-down loop (the
// TS keepBreaking Task, retained in the sessions WeakMap):
// the bone kind being broken, the elapsed-tick counter and
// interval (the TS ++tick % interval), the tile the loop
// started on, and the level-up pause flag. It is the
// player's current skill action (player.SetSkill): Cancel
// stops it, so a walk or another action ends the loop.
type breakSession struct {
	owner         *ralos
	itemID        int
	interval      int
	elapsed       int
	startLocation game.Location
	levelUpPaused bool
}

// SetLevelUpPaused implements skillactions.Session.
func (s *breakSession) SetLevelUpPaused(paused bool) { s.levelUpPaused = paused }

// Cancel stops the break-down for player (the TS task's
// stop, keyed to the player).
func (s *breakSession) Cancel(player *game.Player) {
	if s == nil || s.owner == nil {
		return
	}
	s.owner.stopBreaking(player)
}

// breakOne breaks one bone of itemID down (TS breakOne):
// the row, a held slot, and a chisel are re-checked; the
// bone leaves its slot, its shards arrive, the animation
// and sound play, and 5 Crafting XP lands. False when
// there is none left to break.
func (r *ralos) breakOne(player *game.Player, itemID int) bool {
	if r == nil || r.tables == nil || player == nil || player.Inventory() == nil {
		return false
	}
	row, ok := r.tables.ShardsFor(itemID)
	inventory := player.Inventory()
	slot := inventory.GetSlotForItemID(itemID)
	if !ok || slot < 0 || inventory.GetAmount(r.tables.ChiselID) <= 0 {
		return false
	}
	r.lastBreak[player] = r.currentCycle()
	inventory.DeleteAtSlot(slot, 1, true)
	inventory.Add(game.NewItem(r.tables.ShardID, row.Shards), true)
	player.PerformAnimation(r.tables.SeqBreakdown, 0)
	game.SendSound(player, game.NewSound(BreakdownSound, 1, 0, 0))
	if player.Skills() != nil {
		player.Skills().AddExperiences(game.SkillCrafting, BreakdownXP)
	}
	return true
}

// stopBreaking ends a player's break-down loop (TS
// stopBreaking). A session owning the skill slot clears it
// and resets the animation (the prayer stopBurial shape).
func (r *ralos) stopBreaking(player *game.Player) {
	if r == nil || player == nil {
		return
	}
	sess, ok := r.breakSessions[player]
	if !ok {
		return
	}
	delete(r.breakSessions, player)
	if player.GetSkill() == sess {
		player.SetSkill(nil)
		if player.IsRegistered() {
			player.PerformAnimation(game.ResetAnimationID, 0)
		}
	}
}

// keepBreaking registers the break-down loop for itemID
// (TS keepBreaking): the interval is read once through
// "skills:action-interval", the session becomes the
// player's skill action, and the global task advances it
// every interval ticks.
func (r *ralos) keepBreaking(player *game.Player, itemID int) {
	r.stopBreaking(player)
	if player.Skills() != nil {
		player.Skills().StopSkillable()
	}
	interval := skillactions.ActionInterval(r.emitEvent, player, game.SkillCrafting, "blessed-bones", BreakdownIntervalTicks, 0)
	sess := &breakSession{
		owner:         r,
		itemID:        itemID,
		interval:      interval,
		startLocation: player.Location(),
	}
	r.breakSessions[player] = sess
	player.SetSkill(sess)
	r.ensureTask()
}

// startBreaking breaks one now and keeps going (TS
// startBreaking); false when itemID is not a blessed bone
// (the name-collision fall-through). The chisel check
// precedes the level check, and one break-down lands per
// tick however often the player clicks.
func (r *ralos) startBreaking(player *game.Player, itemID int) bool {
	if r == nil || r.tables == nil || player == nil || player.Inventory() == nil {
		return false
	}
	row, ok := r.tables.ShardsFor(itemID)
	if !ok {
		return false
	}
	if player.Inventory().GetAmount(r.tables.ChiselID) <= 0 {
		player.SendMessage(text("noChisel", nil))
		return true
	}
	if row.Level > prayerLevel(player) {
		player.SendMessage(text("breakdownLevel", map[string]any{"level": row.Level}))
		return true
	}
	r.stopBreaking(player)
	r.keepBreaking(player, itemID)
	// Several uses in one tick each broke one at once: one
	// a tick.
	if last, seen := r.lastBreak[player]; seen && last == r.currentCycle() {
		return true
	}
	if !r.breakOne(player, itemID) {
		r.stopBreaking(player)
	}
	return true
}

// breakDown is the Break-down item action (TS breakDown).
func (r *ralos) breakDown(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return r.startBreaking(event.Player, event.ItemID)
}

// chiselOnBone is the chisel-on-bone use (TS chiselOnBone):
// the bone is whichever item is not the chisel.
func (r *ralos) chiselOnBone(event *plugins.PluginItemOnItemEvent) bool {
	if r == nil || r.tables == nil || event == nil || event.Player == nil {
		return false
	}
	bone := event.UsedItemID
	if bone == r.tables.ChiselID {
		bone = event.UsedWithItemID
	}
	return r.startBreaking(event.Player, bone)
}

// pauseBreaking holds the break-down loop through a
// level-up pop-up (TS pauseBreaking, via SkillActions
// pauseForLevelUp). No emitter exists in Go yet
// (residual (a)); registered anyway, exactly as TS does.
func (r *ralos) pauseBreaking(payload any) {
	event, ok := payload.(*skillactions.LevelUpPopupOpenedPayload)
	if !ok || event == nil {
		return
	}
	sessions := make(map[*game.Player]skillactions.Session, len(r.breakSessions))
	for player, sess := range r.breakSessions {
		sessions[player] = sess
	}
	skillactions.PauseForLevelUp(event, sessions, func(player *game.Player) {
		r.stopBreaking(player)
	}, nil)
}

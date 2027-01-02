// Burying bones and scattering ashes (Prayer.plugin.js
// buryBone / buryOnce / burySequence / scatterAshes /
// consumeBone / buryRequest / boneRequest, plus the
// interrupts and the level-up pause).

package prayer

import (
	"fmt"
	"math"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/plugins/skillactions"
)

// burialSession is one player's active sequential burial
// (the TS burySequence Task, Prayer.plugin.js:311-362,
// retained in the burials WeakMap): the bone being buried,
// its slot, the tile the burial started on, the world cycle
// of the next burial, and the level-up pause flag. It is the
// player's current skill action (player.setSkill(action),
// Prayer.plugin.js:360-361): Cancel stops it.
type burialSession struct {
	player        *game.Player
	owner         *prayer
	itemID        int
	slot          int
	bone          *BoneRow
	startLocation game.Location
	nextBuryAt    int64
	levelUpPaused bool
}

// SetLevelUpPaused implements skillactions.Session.
func (s *burialSession) SetLevelUpPaused(paused bool) { s.levelUpPaused = paused }

// Cancel stops the burial for player (the TS action's
// cancel: () => task.stop()).
func (s *burialSession) Cancel(player *game.Player) {
	if s == nil || s.owner == nil {
		return
	}
	s.owner.stopBurial(player)
}

// animate plays the bury animation and sound and resets the
// click delay (the TS animate(), Prayer.plugin.js:364-368).
func (s *burialSession) animate() {
	if s == nil || s.player == nil {
		return
	}
	s.player.PerformAnimation(BuryAnimation, 0)
	game.SendSound(s.player, game.SoundBuryBones)
	s.player.ResetClickDelay()
}

// ---- custom-event answerers ----

// buryRequest answers "prayer:bury" (Prayer.plugin.js:
// 126-134): a bone buried without the spade (the
// bonecrusher) or ashes scattered (a league fragment).
// Ashes takes only ashes; Crushed skips crush:false bones
// and all ashes; Scale multiplies the XP (0 means the
// default 1); Handled is set when the item is a bone or
// ashes.
func (p *prayer) buryRequest(payload any) {
	req, ok := payload.(*BuryRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	scale := req.Scale
	if scale == 0 {
		scale = 1
	}
	var xpTenths, restore int
	isAsh := false
	if req.Ashes {
		isAsh = true
		ash := p.ashFor(req.ItemID)
		if ash == nil {
			return
		}
		xpTenths = ash.XPTenths
	} else if bone := p.boneFor(req.ItemID); bone != nil {
		if req.Crushed && bone.NoCrush {
			return
		}
		xpTenths, restore = bone.XPTenths, bone.Restore
	} else if !req.Crushed {
		ash := p.ashFor(req.ItemID)
		if ash == nil {
			return
		}
		isAsh = true
		xpTenths = ash.XPTenths
	} else {
		return
	}
	p.award(req.Player, req.ItemID, xpTenths, restore, scale)
	if isAsh {
		bump253(req.Player, ashesAttr253)
	} else {
		recordBone253(req.Player, remoteBuriedAttr253, req.ItemID)
	}
	req.Handled = true
}

// boneRequest answers "prayer:bone"
// (Prayer.plugin.js:137-139): the bone's row for the item
// id, or nil for a non-bone and for ground-only rows.
func (p *prayer) boneRequest(payload any) {
	req, ok := payload.(*BoneRequest)
	if !ok || req == nil {
		return
	}
	req.Bone = p.inventoryBoneFor(req.ItemID)
}

// ---- XP and restore ----

// award grants the burying/scattering XP (times scale) and
// asks for the Prayer restore (award, Prayer.plugin.js:
// 118-121; experience, :90). TS keeps fractional experience
// in tenths (SkillManager.sanitizeExperienceValue rounds to
// tenths, and bones.json xp is a float: bones 4.5). Go stores
// integer experience (persist stores []int), so the tenths
// value is converted to whole XP here, truncating the
// fraction — the Phase 32 XP-integer-truncation precedent:
// 45 tenths grants 4 XP, not 45. AddExperiences itself takes
// whole XP (the fletching/woodcutting/cooking precedent), so
// passing tenths raw would grant 10x. The scale multiplies
// the tenths value first, then the product truncates.
func (p *prayer) award(player *game.Player, itemID, xpTenths, restore int, scale float64) {
	if player == nil || player.Skills() == nil {
		return
	}
	// The +1e-6 mirrors TS SkillManager's sanitize epsilon
	// (SkillManager.ts:145-147): a scale product that lands
	// a float hair below a whole tenth (1600 x 1.025 =
	// 1639.999...; the undershoot is magnitude-dependent)
	// must not underpay by a tenth (gap 36(m); Phase 53's
	// Firemaking precedent).
	if xp := int(math.Floor(float64(xpTenths)*scale+1e-6)) / 10; xp > 0 {
		player.Skills().AddExperiences(game.SkillPrayer, xp)
		add253(player, xpEarnedAttr253, xp)
	}
	p.restorePrayer(player, itemID, restore)
}

// wholeXP converts a tenths XP value to the whole XP the Go
// SkillManager stores (see award): 45 tenths is 4 XP.
func wholeXP(tenths int) int { return tenths / 10 }

// restorePrayer asks prayer:bone-restore subscribers for the
// burial's Prayer restore (Prayer.plugin.js:98-109). With no
// subscriber Restore stays 0 and nothing is restored — a
// plain burial does NOT restore Prayer points. A subscriber
// sets Restore once so two sources never stack.
func (p *prayer) restorePrayer(player *game.Player, itemID, restore int) {
	if restore <= 0 || player == nil || player.Skills() == nil {
		return
	}
	event := &BoneRestoreRequest{Player: player, ItemID: itemID, Points: restore, Restore: 0}
	p.emitEvent(BoneRestoreEventName, event)
	if event.Restore <= 0 {
		return
	}
	skills := player.Skills()
	max := skills.MaxLevel(game.SkillPrayer)
	if skills.CurrentLevel(game.SkillPrayer) >= max {
		return
	}
	skills.IncreaseCurrentLevel(game.SkillPrayer, event.Restore, max)
}

// ---- hand burial ----

// buryBone handles the Bury first action
// (Prayer.plugin.js:224-245): click-delay, slot, and level
// checks, then buryOnce (default) or burySequence (when the
// sequential config is on). A non-bone falls through; a
// refused click is still claimed.
func (p *prayer) buryBone(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	bone := p.inventoryBoneFor(event.ItemID)
	if bone == nil {
		return false
	}
	if !player.ClickDelayElapsed(BuryDelayMs) {
		return true
	}
	inventory := player.Inventory()
	if inventory == nil || inventory.Get(event.Slot).ID() != event.ItemID {
		return true
	}
	if bone.Level > 0 && prayerLevel(player) < bone.Level {
		player.SendMessage(fmt.Sprintf("You need a Prayer level of %d to bury these bones.", bone.Level))
		return true
	}
	if p.sequentialBurying() {
		p.burySequence(player, event.ItemID, event.Slot, bone)
	} else {
		p.buryOnce(player, event.ItemID, event.Slot, bone)
	}
	return true
}

// consumeBone takes the bone at slot with the dig message
// and its experience (Prayer.plugin.js:255-268): false when
// the bone is no longer there. It emits prayer:buried on
// every hand burial.
func (p *prayer) consumeBone(player *game.Player, itemID, slot int, bone *BoneRow) bool {
	if player == nil || bone == nil {
		return false
	}
	inventory := player.Inventory()
	if inventory == nil || inventory.Get(slot).ID() != itemID {
		return false
	}
	inventory.DeleteAtSlot(slot, 1, true)
	recordBone253(player, bonesBuriedAttr253, itemID)
	p.sendSpam(player, DigMessage)
	p.award(player, itemID, bone.XPTenths, bone.Restore, 1)
	p.emitEvent(BuriedEventName, &BuriedEvent{Player: player, ItemID: itemID})
	return true
}

// resolveBurial consumes the session's bone and sends both
// messages on the resolving tick (Prayer.plugin.js:273-277).
func (p *prayer) resolveBurial(player *game.Player, sess *burialSession) bool {
	if !p.consumeBone(player, sess.itemID, sess.slot, sess.bone) {
		return false
	}
	p.sendSpam(player, BuryMessage)
	return true
}

// buryOnce buries one bone per Bury click, as OSRS
// (Prayer.plugin.js:284-299): the animation, sound, dig
// message, bone and experience come on the click's tick;
// "You bury the bones." arrives on the NEXT tick via a
// 1-tick delayed task (CountdownTask(player, 1, ...)).
func (p *prayer) buryOnce(player *game.Player, itemID, slot int, bone *BoneRow) {
	if player == nil || player.Skills() == nil {
		return
	}
	player.Skills().StopSkillable()
	removeInterface(player)
	if !p.consumeBone(player, itemID, slot, bone) {
		return
	}
	player.PerformAnimation(BuryAnimation, 0)
	game.SendSound(player, game.SoundBuryBones)
	if tm := p.taskManager(); tm != nil {
		task := game.NewTask(1, func(cycle int64) bool {
			if player.IsRegistered() {
				p.sendSpam(player, BuryMessage)
			}
			return true
		})
		task.Name = "PrayerBuryMessage"
		tm.Schedule(task)
	}
	player.ResetClickDelay()
}

// burySequence buries the clicked bone, then every eligible
// bone left in the inventory in slot order, one every two
// ticks (Prayer.plugin.js:301-368). The first burial
// resolves two ticks after the click (Task(2)); the bury
// animation and sound play on the click's tick for the
// first bone and on each resolving tick for the next.
func (p *prayer) burySequence(player *game.Player, itemID, slot int, bone *BoneRow) {
	if player == nil || player.Skills() == nil {
		return
	}
	p.stopBurial(player)
	player.Skills().StopSkillable()
	removeInterface(player)
	sess := &burialSession{
		player:        player,
		owner:         p,
		itemID:        itemID,
		slot:          slot,
		bone:          bone,
		startLocation: player.Location(),
		nextBuryAt:    p.tick + sequentialBuryIntervalTicks,
	}
	p.sessions[player] = sess
	player.SetSkill(sess)
	sess.animate()
	p.ensureTask()
}

// stillBurying reports whether the burial may continue:
// still online, alive, and standing where the burial
// started, with an empty movement queue and no force
// movement (Prayer.plugin.js:247-252). The movement check
// also reads IsMoving: a one-step route can drain between
// task ticks, so the queue alone misses the walk (the
// smithing processSmithingTick comment).
func (p *prayer) stillBurying(player *game.Player, location game.Location) bool {
	if player == nil || !player.IsRegistered() || hitpoints(player) <= 0 {
		return false
	}
	if !player.Location().Equals(location) {
		return false
	}
	if mq := player.MovementQueue(); mq != nil && (mq.Size() > 0 || mq.IsMoving()) {
		return false
	}
	return player.ForceMovement() == nil
}

// canComplete reports whether the session is still the
// player's current skill action on the burial tile
// (Prayer.plugin.js:355-357: stillBurying &&
// player.getSkill() === action).
func (p *prayer) canComplete(player *game.Player, sess *burialSession) bool {
	if player == nil || sess == nil {
		return false
	}
	return p.stillBurying(player, sess.startLocation) && player.GetSkill() == sess
}

// nextEligibleBone returns the slot of the next bone the
// sequence may bury, in inventory slot order, or -1
// (Prayer.plugin.js:339-348: members items are skipped on
// free worlds; a bone above the player's Prayer level is
// skipped).
func (p *prayer) nextEligibleBone(player *game.Player) int {
	if player == nil || player.Inventory() == nil {
		return -1
	}
	for slot, item := range player.Inventory().Items() {
		if !item.IsValid() || item.Amount() <= 0 {
			continue
		}
		id := item.ID()
		if !p.membersWorld && p.isMembersItem != nil && p.isMembersItem(id) {
			continue
		}
		row := p.inventoryBoneFor(id)
		if row == nil {
			continue
		}
		if row.Level > 0 && prayerLevel(player) < row.Level {
			continue
		}
		return slot
	}
	return -1
}

// processTick runs one tick of the global PrayerTask (the
// smithing processSmithingTick shape): every session is
// advanced; a session that ends (or whose player is gone,
// dead, or walked off) is stopped.
func (p *prayer) processTick(cycle int64) {
	p.tick = cycle
	for player, sess := range p.sessions {
		if player == nil || sess == nil || !player.IsRegistered() || hitpoints(player) <= 0 {
			p.stopBurial(player)
			continue
		}
		if !p.stillBurying(player, sess.startLocation) {
			p.stopBurial(player)
			continue
		}
		if sess.levelUpPaused {
			continue
		}
		if cycle < sess.nextBuryAt {
			continue
		}
		if !p.resolveBurial(player, sess) {
			p.stopBurial(player)
			continue
		}
		// XP can open the level-up pop-up; retain the next
		// bone while its acknowledgement is pending (the
		// advance below still runs; only the animation is
		// skipped while paused, and the resume re-animates).
		if !p.canComplete(player, sess) {
			p.stopBurial(player)
			continue
		}
		next := p.nextEligibleBone(player)
		if next < 0 {
			p.stopBurial(player)
			continue
		}
		sess.slot = next
		sess.itemID = player.Inventory().Get(next).ID()
		sess.bone = p.boneFor(sess.itemID)
		sess.nextBuryAt = cycle + sequentialBuryIntervalTicks
		if !sess.levelUpPaused {
			sess.animate()
		}
	}
}

// ---- scattering ----

// scatterAshes handles the Scatter first action
// (Prayer.plugin.js:370-397): the same 1200 ms click
// delay, resolving on the click's tick (no next-tick
// message): animation 2295, sound 2444, the spam line, and
// the XP. No restore, no spotanim.
func (p *prayer) scatterAshes(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	ash := p.ashFor(event.ItemID)
	if ash == nil {
		return false
	}
	if !player.ClickDelayElapsed(BuryDelayMs) {
		return true
	}
	inventory := player.Inventory()
	if inventory == nil || inventory.Get(event.Slot).ID() != event.ItemID {
		return true
	}
	player.Skills().StopSkillable()
	removeInterface(player)
	inventory.DeleteAtSlot(event.Slot, 1, true)
	player.PerformAnimation(ScatterAnimation, 0)
	game.SendSound(player, game.NewSound(ScatterSoundID, 1, 0, 0))
	p.sendSpam(player, ScatterMessage)
	bump253(player, ashesAttr253)
	if player.Skills() != nil {
		player.Skills().AddExperiences(game.SkillPrayer, wholeXP(ash.XPTenths))
		add253(player, xpEarnedAttr253, wholeXP(ash.XPTenths))
	}
	player.ResetClickDelay()
	return true
}

// ---- interrupts ----

// stopBurial ends a player's sequential burial
// (Prayer.plugin.js:196-198). A session that owns the
// skill slot clears it and resets the animation when the
// player is still registered (the TS task stop(),
// Prayer.plugin.js:353-360).
func (p *prayer) stopBurial(player *game.Player) {
	if p == nil || player == nil {
		return
	}
	sess, ok := p.sessions[player]
	if !ok {
		return
	}
	delete(p.sessions, player)
	if player.GetSkill() == sess {
		player.SetSkill(nil)
		if player.IsRegistered() {
			player.PerformAnimation(game.ResetAnimationID, 0)
		}
	}
}

// stopBurialOnLogout stops the burial on logout
// (Prayer.plugin.js register: onPlayerLogout).
func (p *prayer) stopBurialOnLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil {
		return
	}
	p.stopBurial(event.Player)
}

// stopBurialOnDisconnect stops the burial on disconnect
// (Prayer.plugin.js register: onPlayerDisconnect).
func (p *prayer) stopBurialOnDisconnect(event *plugins.PlayerDisconnectEvent) {
	if event == nil {
		return
	}
	p.stopBurial(event.Player)
}

// stopBurialOnDeath stops the burial on death
// (Prayer.plugin.js register: onPlayerDeath).
func (p *prayer) stopBurialOnDeath(event *plugins.PlayerDeathEvent) {
	if event == nil {
		return
	}
	p.stopBurial(event.Player)
}

// pauseBurial holds the burial through a level-up pop-up
// (Prayer.plugin.js:200-203, via SkillActions
// pauseForLevelUp). The resume re-animates the burial
// (the TS resumeAnimation).
func (p *prayer) pauseBurial(payload any) {
	event, ok := payload.(*skillactions.LevelUpPopupOpenedPayload)
	if !ok || event == nil {
		return
	}
	sessions := make(map[*game.Player]skillactions.Session, len(p.sessions))
	for player, sess := range p.sessions {
		sessions[player] = sess
	}
	skillactions.PauseForLevelUp(event, sessions, func(player *game.Player) {
		p.stopBurial(player)
	}, func(sess skillactions.Session) {
		if bs, ok := sess.(*burialSession); ok && bs != nil {
			bs.animate()
		}
	})
}

// interruptBurialForItem stops a burial in progress on any
// item use except the "bonus" action — merely calculating
// worn-item bonuses is not a player action
// (Prayer.plugin.js:205-208; the action is
// CanUseItemEvent.Action, internal/plugins/itemaction.go).
func (p *prayer) interruptBurialForItem(event *plugins.CanUseItemEvent) {
	if event == nil {
		return
	}
	if event.Action != "bonus" {
		p.stopBurial(event.Player)
	}
}

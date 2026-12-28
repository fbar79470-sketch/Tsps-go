package firemaking

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/plugins/skillactions"
)

// Lighting: the attempt task, the roll, spawn / burnout /
// ashes, the step-away, and the tile rules
// (Logs.Firemaking.js:133-353, 613-730).

// attemptSource is the startFiremakingAttempt source
// (TS { mode, bow, bowId, location, privateArea }).
type attemptSource struct {
	mode     sessionMode
	bow      bool
	bowID    int
	location game.Location
}

// startFiremakingAttempt starts a lighting attempt (TS
// startFiremakingAttempt, :358-450): the gates (members
// coloured logs, force movement, level, tinderbox), the
// inventory-mode log drop, and the session with its first
// roll 3 ticks out. GROUND mode checks the ground stack is
// still there; the tile-block check runs at completion, not
// here (TS checks canLightFireAt at :415 only for
// INVENTORY mode, and again at completion for both).
func (f *firemaking) startFiremakingAttempt(player *game.Player, log *LogRow, source attemptSource) bool {
	if f == nil || f.tables == nil || player == nil || log == nil {
		return false
	}
	if log.Colour != "" && !f.membersWorld {
		player.SendMessage("You need to be on a members' world to light coloured logs.")
		return false
	}
	if player.ForceMovement() != nil {
		return false
	}
	bow := source.bow
	requiredLevel := lightingLevel(log, bow)
	if firemakingLevel(player) < requiredLevel {
		player.SendMessage(fmt.Sprintf("You need a Firemaking level of at least %d to light those logs.", requiredLevel))
		return false
	}
	inv := player.Inventory()
	if !bow && requiresTinderbox(player) && (inv == nil || !inv.Contains(f.tables.TinderboxID)) {
		player.SendMessage("You need a tinderbox to light fires.")
		return false
	}

	var sessionLocation game.Location
	fromInventory := source.mode == modeInventory
	if source.mode == modeGround {
		sessionLocation = source.location
		if GetGroundItem(player.Username, log.ID, sessionLocation) == nil {
			return false
		}
	} else {
		sessionLocation = player.Location()
		if inv == nil || !inv.Contains(log.ID) {
			player.SendMessage("You've run out of logs.")
			return false
		}
		if !f.canLightFireAt(player, sessionLocation) {
			return false
		}
	}

	stopSkillable(player)
	f.stopFiremaking(player, false)

	if fromInventory {
		inv.DeleteNumber(log.ID, 1)
		RegisterGroundItem(game.NewItemOnGround(
			game.GroundItemSeenByPlayer, player.Username, sessionLocation,
			log.ID, 1, nil, true, -1, false, nil))
	}

	now := f.now()
	f.sessions[player] = &fireSession{
		mode:           modeGround,
		fromInventory:  fromInventory,
		bow:            bow,
		bowID:          source.bowID,
		log:            log,
		location:       sessionLocation,
		startLocation:  player.Location(),
		nextActionTick: now + FirstLightRollTicks,
	}
	f.sendSpam(player, "You attempt to light the logs.")
	// No FIRE_LIGHT sound: animation 733 has sound 2597
	// baked into frames 8 and 10 (TS :443-446).
	player.PerformAnimation(LightFireAnimation, 0)
	f.ensureTask()
	return true
}

// processTick advances the plugin one world tick: live fires
// burn down first, then the active sessions (TS
// FiremakingTask.execute, :714-730: sessionTick++,
// processFires, processFiremakingTick).
func (f *firemaking) processTick(cycle int64) {
	if f == nil {
		return
	}
	f.tick = cycle
	f.processFires()
	f.processFiremakingTick(cycle)
}

// processFires burns live fires down one tick and burns out
// the spent ones (TS processFires, :337-353): deregister the
// object (restoring a permanent base object when the fire
// replaced one) and drop ashes on the tile.
func (f *firemaking) processFires() {
	if f == nil {
		return
	}
	objects := f.objectManager()
	for object, state := range f.fires {
		state.remainingTicks--
		if state.remainingTicks > 0 {
			continue
		}
		delete(f.fires, object)
		// Instanced (private area) objects stay in the
		// area's entity list after deregister, so
		// MapObjects.exists keeps reporting them; sessions
		// check this flag instead (TS :345-347).
		state.expired = true
		if objects != nil {
			objects.Deregister(object, true)
			if state.baseObject != nil {
				objects.Register(state.baseObject, true)
			}
		}
		f.dropAshes(state.ownerPlayer, state.location)
	}
}

// dropAshes leaves ashes on the tile when a fire burns out
// (TS dropAshes, :166-184): one stack per tile; an existing
// stack is left alone.
func (f *firemaking) dropAshes(player *game.Player, location game.Location) {
	if f == nil || player == nil || f.tables == nil {
		return
	}
	if GetGroundItem(player.Username, f.tables.AshesID, location) != nil {
		return
	}
	RegisterGroundItem(game.NewItemOnGround(
		game.GroundItemSeenByPlayer, player.Username, location,
		f.tables.AshesID, 1, nil, true, -1, false, nil))
}

// blocksFireTile reports whether one object blocks a fire
// tile (TS blocksFireTile, :240-249): a floor decoration
// (shape 22) blocks only when its definition is a clipped
// decoration; everything else blocks. A nil definition
// reads as not clipped, so it does not block (TS
// isClippedDecoration?.() === true).
func (f *firemaking) blocksFireTile(player *game.Player, object plugins.GameObject) bool {
	if object == nil {
		return false
	}
	if object.Type() == 22 {
		objects := f.objectManager()
		if objects == nil {
			return false
		}
		def := objects.Definition(object.ID(), player)
		return def != nil && def.IsClippedDecoration()
	}
	return true
}

// isFireTileBlocked reports whether a fire may not be lit on
// the tile (TS isFireTileBlocked, :259-263): a runtime object
// blocks, or a map object blocks. The two lookups are both
// consulted, exactly as TS consults ObjectManager.objectsAt
// OR hasObjectAtLocation: MapObjectsAt returns tile-map
// entries only (map originals plus live spawns registered
// with playerUpdate=true), so runtime objects registered
// with playerUpdate=false are absent from it but present
// in ObjectsAt.
func (f *firemaking) isFireTileBlocked(player *game.Player, location game.Location) bool {
	objects := f.objectManager()
	if objects == nil {
		return false
	}
	for _, object := range objects.ObjectsAt(location) {
		if f.blocksFireTile(player, object) {
			return true
		}
	}
	for _, object := range objects.MapObjectsAt(location) {
		if f.blocksFireTile(player, object) {
			return true
		}
	}
	return false
}

// findNearbyCampfire finds a live campfire within 5 tiles on
// the same plane and private area (TS findNearbyCampfire,
// :217-239), ignoring one object.
func (f *firemaking) findNearbyCampfire(location game.Location, privateArea *game.PrivateArea, ignored *game.GameObject) *fireState {
	if f == nil {
		return nil
	}
	for _, state := range f.fires {
		if !state.campfire || state.object == ignored || state.privateArea != privateArea {
			continue
		}
		other := state.location
		if other.Z != location.Z {
			continue
		}
		dx := absInt(other.X - location.X)
		dy := absInt(other.Y - location.Y)
		if max(dx, dy) <= CampfireMinSpacingTiles {
			return state
		}
	}
	return nil
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// canLightFireAt reports whether a fire may be lit on the
// tile (TS canLightFireAt, :265-298): the firemaking:can-light
// query (no Go producers; Allowed starts true), then the
// tile-block rule. A blocked tile sends "You can't light a
// fire here." (the onFiremakingBlocked custom event has no
// Go handler; the default message is sent directly). Note
// there is NO campfire-spacing check here — TS checks the
// spacing only when converting a fire to a campfire.
func (f *firemaking) canLightFireAt(player *game.Player, location game.Location) bool {
	if f == nil || player == nil {
		return false
	}
	request := &CanLightRequest{Player: player, Location: location, Allowed: true}
	f.emitEvent("firemaking:can-light", request)
	if !request.Allowed {
		if request.Message != "" {
			player.SendMessage(request.Message)
		}
		return false
	}
	if f.isFireTileBlocked(player, location) {
		player.SendMessage("You can't light a fire here.")
		return false
	}
	return true
}

// stepAwayFromFire steps the player one tile off the fire
// (TS stepAwayFromFire, :299-321): west, east, north, south
// in that order, first walkable — CanWalkTo + a 1-step
// RequestWalk (the Worker E verification: no new movement
// primitive is needed).
func stepAwayFromFire(player *game.Player) {
	queue := player.MovementQueue()
	if queue == nil {
		return
	}
	loc := player.Location()
	for _, step := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		next := loc.Add(step[0], step[1])
		if queue.CanWalkTo(next, loc) {
			queue.RequestWalk(next, nil)
			return
		}
	}
}

// spawnFire spawns a fire object and tracks it (TS spawnFire,
// :322-336): type 10, face 0, registered with
// playerUpdate=true (a playerUpdate=false registration
// never enters the tile map, so the tend still-standing
// check would miss it), random lifetime 100–198 ticks. The
// player is turned back to face the fire.
func (f *firemaking) spawnFire(player *game.Player, location game.Location, fireID int) *game.GameObject {
	fire := game.NewGameObject(fireID, location, FireObjectType, FireObjectFace, player.PrivateArea())
	if objects := f.objectManager(); objects != nil {
		objects.Register(fire, true)
	}
	state := &fireState{
		object:         fire,
		location:       location,
		privateArea:    player.PrivateArea(),
		ownerPlayer:    player,
		remainingTicks: f.rollFireLifetimeTicks(),
	}
	f.fires[fire] = state
	loc := location
	player.SetPositionToFace(&loc)
	return fire
}

// completeFire completes a lighting session whose roll hit
// (TS completeInventoryOrGroundFire, :505-531): the tile
// must still be lightable, the ground log must still be
// there (it is consumed), extra logs burn when the
// firemaking:logs-per-action query answers more than one
// (no Go producers; one log), the fire spawns, XP lands per
// log, the fire sound plays, and the catch line is sent.
func (f *firemaking) completeFire(player *game.Player, session *fireSession) bool {
	if f == nil || player == nil || session == nil || session.log == nil {
		return false
	}
	if !f.canLightFireAt(player, session.location) {
		return false
	}
	groundLog := GetGroundItem(player.Username, session.log.ID, session.location)
	if groundLog == nil {
		return false
	}
	DeregisterGroundItem(groundLog)

	logs := 1
	if session.fromInventory {
		burn := &LogsPerActionRequest{Player: player, LogID: session.log.ID, Amount: 1}
		f.emitEvent("firemaking:logs-per-action", burn)
		extra := 0
		if burn.Amount > 1 {
			if inv := player.Inventory(); inv != nil {
				extra = min(burn.Amount-1, inv.GetAmount(session.log.ID))
			}
		}
		if extra > 0 {
			player.Inventory().DeleteNumber(session.log.ID, extra)
		}
		logs += extra
	}

	f.spawnFire(player, session.location, session.log.FireID)
	for burnt := 0; burnt < logs; burnt++ {
		f.grantFiremakingLogXp(player, session.log, session.bow)
	}
	game.SendSoundEffect(player, game.SoundFireSuccessful.ID(), 1, 0, 1)
	f.sendSpam(player, "The fire catches and the logs begin to burn.")
	return true
}

// withinInteractionDistance is Location.isWithinInteractionDistance
// (Location.ts:160-166): same plane, and the target is
// within -3..+2 of the source on both axes. It is
// asymmetric: the receiver is the player's tile, the
// argument the session tile.
func withinInteractionDistance(from, target game.Location) bool {
	if from.Z != target.Z {
		return false
	}
	dx := target.X - from.X
	dy := target.Y - from.Y
	return dx <= 2 && dx >= -3 && dy <= 2 && dy >= -3
}

// processFiremakingTick advances every active session one
// tick (TS processFiremakingTick, :613-713).
func (f *firemaking) processFiremakingTick(cycle int64) {
	if f == nil {
		return
	}
	for player, session := range f.sessions {
		if player == nil || !player.IsRegistered() || hitpoints(player) <= 0 {
			delete(f.sessions, player)
			continue
		}
		if player.ForceMovement() != nil {
			f.stopFiremaking(player, true)
			continue
		}
		queue := player.MovementQueue()
		// After a hit, the queued step off the log is ours
		// and must not cancel the fire.
		if !session.hasCatchTick && queue != nil && queue.Size() > 0 {
			f.stopFiremaking(player, true)
			continue
		}
		// The queue can drain before this global task runs;
		// detect an actual step too. The successful roll
		// queues its own step, so only check before
		// catchTick.
		if session.mode == modeGround && !session.hasCatchTick &&
			!player.Location().Equals(session.startLocation) {
			f.stopFiremaking(player, true)
			continue
		}
		if session.levelUpPaused {
			continue
		}
		if !withinInteractionDistance(player.Location(), session.location) {
			f.stopFiremaking(player, true)
			continue
		}
		if firemakingLevel(player) < lightingLevel(session.log, session.bow) {
			f.stopFiremaking(player, true)
			continue
		}

		if session.mode == modeTend {
			if cycle < session.nextActionTick {
				continue
			}
			session.nextActionTick = cycle + int64(f.tendInterval(player))
			f.tendFire(player, session)
			continue
		}

		if session.bow {
			if inv := player.Inventory(); inv == nil || !inv.Contains(session.bowID) {
				player.SendMessage("You need a bow to light fires.")
				f.stopFiremaking(player, true)
				continue
			}
		} else if requiresTinderbox(player) {
			if inv := player.Inventory(); inv == nil || !inv.Contains(f.tables.TinderboxID) {
				player.SendMessage("You need a tinderbox to light fires.")
				f.stopFiremaking(player, true)
				continue
			}
		}

		if session.mode == modeGround {
			if GetGroundItem(player.Username, session.log.ID, session.location) == nil {
				f.stopFiremaking(player, true)
				continue
			}
		}

		if session.hasCatchTick {
			if cycle < session.catchTick {
				continue
			}
			f.completeFire(player, session)
			f.stopFiremaking(player, false)
			continue
		}

		if cycle < session.nextActionTick {
			continue
		}

		// Content may make the roll succeed
		// ("firemaking:light-roll", a league relic that never
		// fails to light). Coloured logs always succeed (TS
		// :694: !!session.log.colour || roll).
		light := &LightRollRequest{Player: player, Success: session.log.Colour != "" || f.rollLightingSuccess(firemakingLevel(player))}
		f.emitEvent("firemaking:light-roll", light)
		if !light.Success {
			player.PerformAnimation(LightFireAnimation, 0)
			// Content may light faster
			// ("skills:action-interval", a league relic's
			// 2-tick pace).
			session.nextActionTick = cycle + int64(f.lightInterval(player))
			continue
		}

		// A hit stops the animation and steps the player off
		// the log on the same tick; the fire catches on the
		// next tick, behind them (TS :700-706).
		player.PerformAnimation(game.ResetAnimationID, 0)
		if player.Location().Equals(session.location) {
			stepAwayFromFire(player)
		}
		session.catchTick = cycle + FireCatchDelayTicks
		session.hasCatchTick = true
	}
}

// lightInterval is the ticks to the next lighting attempt
// (TS :698: actionInterval(..., "light",
// LIGHT_ATTEMPT_INTERVAL_TICKS)).
func (f *firemaking) lightInterval(player *game.Player) int {
	return skillactions.ActionInterval(f.emit, player, game.SkillFiremaking, "light", LightAttemptIntervalTicks, 0)
}

// tendInterval is the ticks to the next log on a tended
// campfire (TS tendInterval, :451-454).
func (f *firemaking) tendInterval(player *game.Player) int {
	return skillactions.ActionInterval(f.emit, player, game.SkillFiremaking, "tend", TendIntervalTicks, 0)
}

package firemaking

import (
	"fmt"
	"math"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Campfires: tend, check, convert, extend
// (Logs.Firemaking.js:147-149, 208-215, 451-608, 925-991).

// createCampfireObject builds the campfire loc for a fire
// (TS createCampfireObject, :208-215): the mapped campfire,
// else the ordinary campfire.
func (f *firemaking) createCampfireObject(location game.Location, privateArea *game.PrivateArea, fireID int) *game.GameObject {
	return game.NewGameObject(f.tables.CampfireForFire(fireID), location, FireObjectType, FireObjectFace, privateArea)
}

// convertFireToCampfire swaps a live fire object for its
// campfire in place (TS convertFireToCampfire, :532-542).
func (f *firemaking) convertFireToCampfire(fireObject *game.GameObject, state *fireState) *fireState {
	campfire := f.createCampfireObject(state.location, state.privateArea, fireObject.ID())
	if objects := f.objectManager(); objects != nil {
		objects.Deregister(fireObject, true)
		objects.Register(campfire, true)
	}
	delete(f.fires, fireObject)
	state.object = campfire
	state.campfire = true
	f.fires[campfire] = state
	return state
}

// extendCampfire adds one log's ticks to a tended fire (TS
// extendCampfire, :544-571): a live fire converts to a
// campfire with the first log's duration; a campfire extends
// up to the 300-tick cap; a permanent (untracked) fire is
// replaced by a player-fed campfire that restores the
// original fire when it burns out.
func (f *firemaking) extendCampfire(player *game.Player, session *fireSession, log *LogRow) {
	state := session.fireState
	if state != nil {
		state.ownerPlayer = player
	}
	if state != nil && state.object == session.object {
		if !state.campfire {
			state = f.convertFireToCampfire(session.object, state)
			session.fireState = state
			session.object = state.object
			state.remainingTicks = createCampfireTicks(log)
			return
		}
		state.remainingTicks = extendCampfireTicks(state.remainingTicks, log)
		return
	}

	// A permanent fire is not tracked yet: replace it with a
	// player-fed campfire that is restored to its original
	// fire once the campfire burns out.
	baseObject := session.object
	if objects := f.objectManager(); objects != nil {
		objects.Deregister(baseObject, true)
	}
	campfire := f.createCampfireObject(baseObject.Location(), baseObject.PrivateArea(), baseObject.ID())
	if objects := f.objectManager(); objects != nil {
		objects.Register(campfire, true)
	}
	state = &fireState{
		object:      campfire,
		location:    campfire.Location(),
		privateArea: campfire.PrivateArea(),
		ownerPlayer: player,
		campfire:    true,
		baseObject:  baseObject,
	}
	state.remainingTicks = createCampfireTicks(log)
	f.fires[campfire] = state
	session.fireState = state
	session.object = campfire
}

// fireStateFor returns the tracked state for an object
// instance, or nil (the fires map is keyed by the concrete
// *game.GameObject; hub events carry the plugins.GameObject
// interface, so the lookup compares by identity).
func (f *firemaking) fireStateFor(object plugins.GameObject) *fireState {
	if f == nil || object == nil {
		return nil
	}
	for obj, state := range f.fires {
		if obj == object {
			return state
		}
	}
	return nil
}

// objectWithinInteractionDistance reports whether a player
// tile may tend a loc (TS GameObject.isWithinInteractionDistance,
// GameObject.ts:151-153: within 2 tiles of the footprint;
// fires and campfires are 1x1).
func objectWithinInteractionDistance(object *game.GameObject, from game.Location) bool {
	if object == nil {
		return false
	}
	return object.Location().IsWithinDistance(from, 2)
}

// tendFire adds one log to a tended fire (TS tendFire,
// :573-608): the still-standing, inventory, and distance
// guards stop the session; converting next to another
// campfire is refused; otherwise the log is consumed, the
// tending animation and fire sound play, the burn graphic
// goes out to everyone who can see the tile, XP lands, and
// the campfire extends. The session ends when the amount
// runs out or the logs do.
func (f *firemaking) tendFire(player *game.Player, session *fireSession) {
	log := session.log
	object := session.object
	objects := f.objectManager()
	if object == nil || (session.fireState != nil && session.fireState.expired) ||
		(objects != nil && !objects.ExistsObject(object)) {
		f.stopFiremaking(player, true)
		return
	}
	inv := player.Inventory()
	if inv == nil || !inv.Contains(log.ID) {
		f.stopFiremaking(player, true)
		return
	}
	if !objectWithinInteractionDistance(object, player.Location()) {
		f.stopFiremaking(player, true)
		return
	}

	converting := session.fireState == nil || !session.fireState.campfire
	if converting && f.findNearbyCampfire(object.Location(), object.PrivateArea(), object) != nil {
		player.SendMessage("There's a Forester's Campfire nearby, help tend to that one or move further away.")
		f.stopFiremaking(player, true)
		return
	}

	inv.DeleteNumber(log.ID, 1)
	if seq, ok := f.tables.TendingAnimations[log.ID]; ok {
		player.PerformAnimation(seq, 0)
	}
	game.SendSoundEffect(player, game.SoundFireSuccessful.ID(), 1, 0, 1)
	game.SendGlobalGraphic(CampfireBurnGraphic, 0, 0, object.Location(), player.Area())
	f.grantFiremakingLogXp(player, log, false)
	f.extendCampfire(player, session, log)
	session.remaining--
	if session.remaining <= 0 || !inv.Contains(log.ID) {
		f.stopFiremaking(player, true)
	}
}

// startTendFire starts tending a fire or campfire with a log
// (TS startTendFire, :455-497): the force-movement, level,
// inventory, and distance gates, then the TEND session with
// its first log tendInterval ticks out and the tending
// animation playing at once.
func (f *firemaking) startTendFire(player *game.Player, log *LogRow, object *game.GameObject, amount int) bool {
	if f == nil || f.tables == nil || player == nil || log == nil || object == nil {
		return false
	}
	if player.ForceMovement() != nil {
		return false
	}
	if firemakingLevel(player) < log.RequiredLevel {
		player.SendMessage(fmt.Sprintf("You need a Firemaking level of at least %d to light those logs.", log.RequiredLevel))
		return false
	}
	inv := player.Inventory()
	if inv == nil || !inv.Contains(log.ID) {
		player.SendMessage("You've run out of logs.")
		return false
	}
	if !objectWithinInteractionDistance(object, player.Location()) {
		return false
	}

	stopSkillable(player)
	f.stopFiremaking(player, false)

	f.sessions[player] = &fireSession{
		mode:           modeTend,
		remaining:      amount,
		log:            log,
		object:         object,
		fireState:      f.fires[object],
		location:       object.Location(),
		nextActionTick: f.now() + int64(f.tendInterval(player)),
	}
	if seq, ok := f.tables.TendingAnimations[log.ID]; ok {
		player.PerformAnimation(seq, 0)
	}
	f.ensureTask()
	return true
}

// findBestBurnableLog returns the highest-level log in the
// inventory the player may burn, preferring preferredLogID
// (TS findBestBurnableLog, :937-963). The table is in
// ascending level order, so the scan runs from the end.
func (f *firemaking) findBestBurnableLog(player *game.Player, preferredLogID int) *LogRow {
	if f == nil || f.tables == nil || player == nil {
		return nil
	}
	inv := player.Inventory()
	if inv == nil {
		return nil
	}
	if preferredLogID > 0 {
		if preferred := f.tables.LogByID(preferredLogID); preferred != nil &&
			inv.Contains(preferred.ID) && f.canPlayerBurnLog(player, preferred.ID) {
			return preferred
		}
	}
	for i := len(f.tables.Logs) - 1; i >= 0; i-- {
		candidate := f.tables.Logs[i]
		if f.canPlayerBurnLog(player, candidate.ID) && inv.Contains(candidate.ID) {
			return candidate
		}
	}
	return nil
}

// canPlayerBurnLog reports whether the player may burn the
// log: level gate only (TS canPlayerBurnLog, :78-85).
func (f *firemaking) canPlayerBurnLog(player *game.Player, itemID int) bool {
	log := f.logByID(itemID)
	if player == nil || log == nil {
		return false
	}
	return firemakingLevel(player) >= log.RequiredLevel
}

// selectTendingLog picks the log to tend with (TS
// selectTendingLog, :964-985): with one log type in the
// inventory, tend directly (amount unbounded, TS Infinity);
// with several, offer the CreationMenu. No logs at all sends
// "You have no logs to add."
func (f *firemaking) selectTendingLog(player *game.Player, object *game.GameObject) {
	if f == nil || f.tables == nil || player == nil || object == nil {
		return
	}
	inv := player.Inventory()
	if inv == nil {
		return
	}
	var logs []*LogRow
	for _, log := range f.tables.Logs {
		if inv.Contains(log.ID) {
			logs = append(logs, log)
		}
	}
	if len(logs) == 0 {
		player.SendMessage("You have no logs to add.")
		return
	}
	if len(logs) == 1 {
		f.startTendFire(player, logs[0], object, math.MaxInt)
		return
	}
	var itemIDs []int
	maxAmount := 1
	for _, log := range logs {
		itemIDs = append(itemIDs, log.ID)
		if n := inv.GetAmount(log.ID); n > maxAmount {
			maxAmount = n
		}
	}
	byID := make(map[int]*LogRow, len(logs))
	for _, log := range logs {
		byID[log.ID] = log
	}
	maxAmount = min(maxAmount, game.CreationMenuMaxQuantity)
	menu := game.NewCreationMenu(
		"What would you like to burn?",
		itemIDs,
		func(itemID, amount int) {
			if log := byID[itemID]; log != nil {
				f.startTendFire(player, log, object, amount)
			}
		},
		game.CreationMenuOptions{MaxAmount: &maxAmount, Mode: 27},
	)
	if player.Session == nil {
		return
	}
	sender, ok := player.Session.(game.CreationMenuSender)
	if !ok {
		return
	}
	lastItem, hasLastItem := player.CreationMenuLastItem()
	sender.SendCreationMenu(menu, player.ItemName, lastItem, hasLastItem)
}

// checkCampfireMessage returns the Check tier message for a
// tracked fire's remaining ticks (TS handleCheckCampfire via
// campfireCheckMessage, :925-936, :151-158).
func (f *firemaking) checkCampfireMessage(object plugins.GameObject) (string, bool) {
	state := f.fireStateFor(object)
	if state == nil {
		return "", false
	}
	return campfireCheckMessage(state.remainingTicks), true
}

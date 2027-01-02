package firemaking

import (
	"fmt"

	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/plugins/skillactions"
)

// Hook handlers (Logs.Firemaking.js:731-1058, 1174-1192).

// handleItemOnItem handles tinderbox / bow / firelighter /
// mining-helmet uses on logs (TS handleItemOnItem, :731-828).
// It runs for every item-on-item use until one claims it, so
// it checks the pair itself and claims nothing unrelated:
// a pair that is not a firemaking pair returns without
// setting Handled (the fletching no-claim precedent).
//
// Mirror legacy item-on-item behavior: every item-combine
// attempt clears the client's selected-item state and
// interrupts active skilling (TS :733-737). If only
// firemaking combos did this, the client could remain stuck
// in "Use item ->" mode.
func (f *firemaking) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	removeInterface(player)
	stopSkillable(player)
	if f == nil || f.tables == nil {
		return
	}

	// Firelighters: a firelighter used on plain LOGS coats
	// them into coloured logs (:738-760).
	lighterID := -1
	if event.UsedItemID == f.tables.LogsID() {
		lighterID = event.UsedWithItemID
	} else if event.UsedWithItemID == f.tables.LogsID() {
		lighterID = event.UsedItemID
	}
	if coloured := f.tables.Firelighter[lighterID]; coloured != nil {
		event.Handled = true
		if !f.membersWorld {
			player.SendMessage("You need to be on a members' world to use firelighters.")
			return
		}
		inv := player.Inventory()
		if inv == nil {
			return
		}
		inputs := []struct {
			slot int
			item game.Item
		}{
			{event.UsedItemSlot, event.UsedItem},
			{event.UsedWithItemSlot, event.UsedWithItem},
		}
		items := inv.Items()
		for _, in := range inputs {
			if !in.item.IsValid() || in.item.Amount() < 1 ||
				in.slot < 0 || in.slot >= len(items) || !items[in.slot].Equals(in.item) ||
				in.item.IsPresetItem() || in.item.IsUntradeable() || in.item.IsUnbankable() {
				return
			}
		}
		for _, in := range inputs {
			inv.DeleteAtSlot(in.slot, 1, false)
		}
		inv.Add(game.NewItem(coloured.ID, 1), true)
		// A spam (filterable) line, as live sends it (TS :759).
		f.sendSpam(player, fmt.Sprintf("You coat the logs with the %s chemicals.", coloured.Colour))
		return
	}

	// Mining helmet: a tinderbox on the unlit helmet lights
	// it at 65 Firemaking (:762-804). The Wiki's unlit mining
	// helmet is 5014 and the lit one 5013.
	helmetID := -1
	if event.UsedItemID == f.tables.TinderboxID {
		helmetID = event.UsedWithItemID
	} else if event.UsedWithItemID == f.tables.TinderboxID {
		helmetID = event.UsedItemID
	}
	if helmetID == f.tables.MiningHelmetUnlitID {
		event.Handled = true
		if firemakingLevel(player) < 65 {
			player.SendMessage("You need a Firemaking level of at least 65 to light a mining helmet.")
			return
		}
		// The helmet that was clicked: its marks (a preset
		// copy) stay with it — the inventory item is mutated
		// in place at its slot.
		slot := -1
		if event.UsedItemID == helmetID {
			slot = event.UsedItemSlot
		} else if event.UsedWithItemID == helmetID {
			slot = event.UsedWithItemSlot
		}
		if slot < 0 {
			return
		}
		inv := player.Inventory()
		if inv == nil {
			return
		}
		helmet := inv.ItemAt(slot)
		if helmet.ID() != helmetID {
			return
		}
		helmet.SetID(f.tables.MiningHelmetID)
		inv.SetItem(slot, helmet)
		inv.RefreshItems()
		player.SendMessage("You light your mining helmet.")
		f.emitEvent("firemaking:success", &FiremakingSuccessPayload{
			Player: player, Skill: game.SkillFiremaking, ItemID: helmetID,
			ResultID: f.tables.MiningHelmetID, Activity: "mining-helmet",
		})
		return
	}

	// Tinderbox or bow on a log starts an inventory lighting
	// attempt (:806-828).
	logID := -1
	bow := false
	bowID := 0
	switch {
	case event.UsedItemID == f.tables.TinderboxID:
		logID = event.UsedWithItemID
	case event.UsedWithItemID == f.tables.TinderboxID:
		logID = event.UsedItemID
	case f.isFiremakingBow(player, event.UsedItemID) && f.logByID(event.UsedWithItemID) != nil:
		logID = event.UsedWithItemID
		bow = true
		bowID = event.UsedItemID
	case f.isFiremakingBow(player, event.UsedWithItemID) && f.logByID(event.UsedItemID) != nil:
		logID = event.UsedItemID
		bow = true
		bowID = event.UsedWithItemID
	}
	if logID <= 0 {
		return
	}
	if bow && !f.membersWorld {
		player.SendMessage("You need to be on a members' world to light fires with a bow.")
		event.Handled = true
		return
	}
	// Bow firemaking is Otto's Barbarian Training lesson
	// (the attribute BarbarianTraining sets, as Smithing's
	// spear anvil and Herblore's mixes already read).
	if bow && player.GetAttribute("barbarian-training:firemaking") != true {
		player.SendMessage("You need to learn how to light fires with a bow from Otto Godblessed first.")
		event.Handled = true
		return
	}
	log := f.logByID(logID)
	if log == nil {
		return
	}
	if f.startFiremakingAttempt(player, log, attemptSource{mode: modeInventory, bow: bow, bowID: bowID}) {
		event.Handled = true
	}
}

// handleItemOnGroundItem handles a tinderbox used on a
// ground log (TS handleItemOnGroundItem, :829-874): no walk
// is done by the listener — this handler walks (the Worker E
// contract). The use is claimed only once the player arrives
// and the attempt starts; a use from further than 25 tiles
// resets the queue and claims nothing.
func (f *firemaking) handleItemOnGroundItem(event *plugins.PluginItemOnGroundItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	if f == nil || f.tables == nil {
		return
	}
	if event.InventoryItemID != f.tables.TinderboxID {
		return
	}
	log := f.logByID(event.GroundItemID)
	if log == nil {
		return
	}
	if absInt(player.Location().X-event.Location.X) > MaxActionDistance ||
		absInt(player.Location().Y-event.Location.Y) > MaxActionDistance {
		if queue := player.MovementQueue(); queue != nil {
			queue.Reset(true)
		}
		return
	}
	position := event.Location
	queue := player.MovementQueue()
	if queue == nil {
		return
	}
	groundItemID := event.GroundItemID
	queue.WalkToGroundItem(position, func() {
		if GetGroundItem(player.Username, groundItemID, position) == nil {
			return
		}
		loc := position
		player.SetPositionToFace(&loc)
		if f.startFiremakingAttempt(player, log, attemptSource{mode: modeGround, location: position}) {
			event.Handled = true
		}
	}, f.now())
}

// handleGroundItemLight handles the Light (op4) click on a
// ground log (TS handleGroundItemLight, :875-908). The
// listener has already walked the player to the log. It
// returns true when the attempt starts (claiming the
// click), false to fall through.
func (f *firemaking) handleGroundItemLight(event *plugins.GroundItemClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	if f == nil || f.tables == nil {
		return false
	}
	log := f.logByID(event.GroundItemID)
	if log == nil {
		return false
	}
	position := event.Location
	if GetGroundItem(player.Username, event.GroundItemID, position) == nil {
		return false
	}
	loc := position
	player.SetPositionToFace(&loc)
	if f.startFiremakingAttempt(player, log, attemptSource{mode: modeGround, location: position}) {
		event.Handled = true
		return true
	}
	return false
}

// handleItemOnObject handles a log used on a fire or a
// Forester's Campfire (TS handleItemOnObject, :909-924): it
// stops any active session, claims the use, and offers the
// tending-log choice. A non-log item falls through (a raw
// fish on a fire is Cooking's, not ours), and a non-fire
// object falls through untouched.
func (f *firemaking) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Object == nil {
		return
	}
	if f == nil || f.tables == nil {
		return
	}
	if !f.tables.IsFireOrCampfire(event.ObjectID) {
		return
	}
	log := f.logByID(event.ItemID)
	if log == nil {
		return
	}
	object, ok := event.Object.(*game.GameObject)
	if !ok {
		if state := f.fireStateFor(event.Object); state != nil {
			object = state.object
		} else {
			return
		}
	}
	f.stopFiremaking(event.Player, true)
	event.Handled = true
	f.selectTendingLog(event.Player, object)
}

// handleCheckCampfire handles the Check option on a
// Forester's Campfire (TS handleCheckCampfire, :925-936):
// the tier statement for the remaining ticks. It returns
// true when a tracked campfire was checked (claiming the
// click), false to fall through.
func (f *firemaking) handleCheckCampfire(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	if f == nil {
		return false
	}
	message, ok := f.checkCampfireMessage(event.Object)
	if !ok {
		return false
	}
	f.stopFiremaking(event.Player, true)
	if dm := event.Player.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, message)))
	}
	event.Handled = true
	return true
}

// handleTendToCampfire handles the Tend-to option on a
// Forester's Campfire (TS handleTendToCampfire, :986-991):
// stop any active session, then offer the tending-log
// choice. It returns true (claiming the click).
func (f *firemaking) handleTendToCampfire(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	if f == nil || f.tables == nil {
		return false
	}
	object, ok := event.Object.(*game.GameObject)
	if !ok {
		if state := f.fireStateFor(event.Object); state != nil {
			object = state.object
		} else {
			return false
		}
	}
	f.stopFiremaking(event.Player, true)
	f.selectTendingLog(event.Player, object)
	event.Handled = true
	return true
}

// answerLogXp answers the Firemaking experience for a log,
// e.g. for the infernal axe's auto-burn (TS answerLogXp,
// :1010-1016). This closes the Phase 33 loop: Woodcutting's
// infernal axe already emits it. The answer is WHOLE XP
// (XPTenths/10): TS sets request.xp = log.xpReward (whole),
// and the Go consumer halves the answer and passes it
// straight to AddExperiences, which takes whole XP.
func (f *firemaking) answerLogXp(payload any) {
	req, ok := payload.(*woodcutting.FiremakingLogXPRequest)
	if !ok || req == nil {
		return
	}
	if log := f.logByID(req.LogID); log != nil {
		req.XP = log.XPTenths / 10
		req.HasXP = true
	}
}

// answerXpMultiplier answers the "firemaking:xp-multiplier"
// query (TS answerXpMultiplier, :1018-1022): Firemaking XP
// earned outside lighting logs (Wintertodt) asks for the
// outfit multiplier.
func (f *firemaking) answerXpMultiplier(payload any) {
	req, ok := payload.(*woodcutting.FiremakingXPMultiplierRequest)
	if !ok || req == nil {
		return
	}
	req.Multiplier *= f.xpMultiplier(req.Player)
}

// addPyromancerSetText answers "equipment:effects" with the
// full Pyromancer outfit text (TS addPyromancerSetText,
// :115-122; the Graceful precedent): set text 20 in enum
// 3047, only when every piece is worn.
func (f *firemaking) addPyromancerSetText(payload any) {
	req, ok := payload.(*game.EquipmentEffectsRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	if f == nil || f.tables == nil || len(f.tables.Pyromancer) == 0 {
		return
	}
	for _, piece := range f.tables.Pyromancer {
		if !isWearing(req.Player, piece.Slot, piece.itemIDs[:]) {
			return
		}
	}
	req.SetTexts = append(req.SetTexts, PyromancerSetText)
}

// handlePlayerDisconnect stops the player's session on
// logout without resetting the animation (TS
// handlePlayerDisconnect, :1027-1029).
func (f *firemaking) handlePlayerDisconnect(event *plugins.PlayerDisconnectEvent) {
	if event == nil {
		return
	}
	f.stopFiremaking(event.Player, false)
}

// handleInteractionCleared stops the player's session when
// their interaction is cleared (TS handleInteractionCleared,
// :1023-1025).
func (f *firemaking) handleInteractionCleared(payload any) {
	req, ok := payload.(*interactionClearedEvent)
	if !ok || req == nil {
		return
	}
	f.stopFiremaking(req.Player, true)
}

// handlePlayerLevelUp pauses lighting through a level-up
// pop-up, whichever skill it is for (TS handlePlayerLevelUp,
// :1031-1033): the skillactions PauseForLevelUp helper
// holds the session (the mining/prayer precedent). With no
// pop-up holding the action, the session stops instead.
func (f *firemaking) handlePlayerLevelUp(payload any) {
	event, ok := payload.(*skillactions.LevelUpPopupOpenedPayload)
	if !ok || event == nil {
		return
	}
	if f == nil {
		return
	}
	sessions := make(map[*game.Player]skillactions.Session, len(f.sessions))
	for player, session := range f.sessions {
		sessions[player] = session
	}
	skillactions.PauseForLevelUp(event, sessions, func(player *game.Player) {
		f.stopFiremaking(player, false)
	}, nil)
}

// Getting a schematic out of its buried lockbox
// (schematics/Acquisition.Schematics.js): dig at the box's
// tile for its key, then open the box with it.
package sailing

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

const (
	soundDig          = 1470
	soundLockboxOpen1 = 2419
	soundLockboxOpen2 = 52
	soundLockboxFound = 51
	openChestDelay    = 10
	foundDelay        = 45

	lockboxUnavailable = "You've already got everything you can from this lockbox."
	lockboxSealed      = "The lockbox is firmly sealed shut. Perhaps the directions you wrote down can help you open it."
	lockboxCopyText    = "The lockbox is firmly sealed shut, but there's an engraving with directions on the side of it. You write them down..."
)

// lockboxOpen is one lockbox opening in progress.
type lockboxOpen struct {
	task   *game.Task
	stage  int
	slot   int
	origin game.Location
	drawn  bool
}

var lockboxOpens = map[*game.Player]*lockboxOpen{}

// addOneItem puts one item in the first empty slot
// (schematics/Acquisition.Schematics.js addOne). False
// when it doesn't fit (the caller shows Full).
func addOneItem(p *game.Player, itemID int) bool {
	inventory := p.Inventory()
	if inventory == nil || inventory.GetAddableAmount(game.NewItem(itemID, 1)) < 1 {
		return false
	}
	items := inventory.Items()
	for slot, item := range items {
		if item.ID() <= 0 || item.Amount() <= 0 {
			items[slot] = game.NewItem(itemID, 1)
			inventory.SetItems(items)
			inventory.RefreshItems()
			return true
		}
	}
	return false
}

// schematicAlive reports whether the player is online and
// alive (schematics/Acquisition.Schematics.js alive).
func schematicAlive(p *game.Player) bool {
	return present(p) && p.Skills() != nil && p.Skills().CurrentLevel(game.SkillHitpoints) > 0
}

// schematicUnavailable reports whether a schematic's box
// has nothing more to give: learned, or the schematic
// already held (schematics/Acquisition.Schematics.js
// unavailable).
func schematicUnavailable(p *game.Player, resolved schematicResolved) bool {
	return schematicLearned(p, resolved.row) || ownsItem(p, resolved.row.ItemID)
}

// digSchematicKey is the Spade's Dig at a box's tile: the
// box's key (schematics/Acquisition.Schematics.js dig).
func (s *shared) digSchematicKey(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	var found *schematicResolved
	for i, resolved := range s.resolveSchematics() {
		dig := resolved.row.Box.Dig
		if p.Location().X == dig[0] && p.Location().Y == dig[1] && p.Location().Z == dig[2] {
			found = &s.shipyardState.schematics[i]
			break
		}
	}
	if found == nil {
		return false
	}
	if !s.canItemRead(event, event.ItemID) || !schematicAlive(p) {
		return true
	}
	if anim := s.shipyardState.seqDig; anim >= 0 {
		p.PerformAnimation(anim, 0)
	}
	sendSoundVol(p, soundDig, 1, 0)
	if schematicOpened(p, found.row) || schematicUnavailable(p, *found) || ownsItem(p, found.keyItemID) {
		return true
	}
	if !addOneItem(p, found.keyItemID) {
		p.Inventory().Full()
		return true
	}
	schematicItemBox(p, found.keyItemID, "You dig up a small key.")
	return true
}

// openLockbox is a Lockbox's Open
// (schematics/Acquisition.Schematics.js openLockbox).
func (s *shared) openLockbox(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	var found *schematicResolved
	for i, resolved := range s.resolveSchematics() {
		if resolved.boxClosed == event.ObjectID {
			found = &s.shipyardState.schematics[i]
			break
		}
	}
	if found == nil {
		return false
	}
	if !schematicAlive(p) || playerBusy(p) || lockboxOpens[p] != nil {
		return true
	}
	if schematicUnavailable(p, *found) {
		p.SendMessage(lockboxUnavailable)
		return true
	}
	slot := keySlot(p, found.keyItemID)
	if slot < 0 && !schematicOpened(p, found.row) {
		if ownsItem(p, found.hintItemID) {
			p.SendMessage(lockboxSealed)
			return true
		}
		if !addOneItem(p, found.hintItemID) {
			p.Inventory().Full()
			return true
		}
		schematicItemBox(p, found.hintItemID, lockboxCopyText)
		return true
	}
	if slot < 0 && p.Inventory().GetAddableAmount(game.NewItem(found.row.ItemID, 1)) < 1 {
		p.Inventory().Full()
		return true
	}
	s.startLockboxOpen(p, *found, slot, event)
	return true
}

// keySlot returns the slot holding exactly one of the key
// (schematics/Acquisition.Schematics.js keySlot).
func keySlot(p *game.Player, keyItemID int) int {
	inventory := p.Inventory()
	if inventory == nil || keyItemID < 0 {
		return -1
	}
	for slot, item := range inventory.Items() {
		if item.ID() == keyItemID && item.Amount() == 1 {
			return slot
		}
	}
	return -1
}

// startLockboxOpen starts the staged opening task
// (schematics/Acquisition.Schematics.js open).
func (s *shared) startLockboxOpen(p *game.Player, resolved schematicResolved, slot int, event *plugins.ObjectInteractionEvent) {
	s.stopLockboxOpen(p)
	open := &lockboxOpen{slot: slot, origin: p.Location()}
	lockboxOpens[p] = open
	open.task = game.NewTask(1, func(cycle int64) bool {
		return s.lockboxTick(p, resolved, open, event)
	})
	open.task.OnStop = func() {
		if lockboxOpens[p] == open {
			delete(lockboxOpens, p)
		}
		if open.drawn && schematicAlive(p) {
			s.drawLockbox(p, resolved.boxClosed, event)
		}
		open.drawn = false
	}
	if manager := s.taskManager(); manager != nil {
		manager.Schedule(open.task)
	}
}

// stopLockboxOpen stops a player's lockbox opening.
func (s *shared) stopLockboxOpen(p *game.Player) {
	open := lockboxOpens[p]
	if open == nil {
		return
	}
	delete(lockboxOpens, p)
	if open.task != nil {
		open.task.Stop()
	}
}

// lockboxTick is one stage of opening a lockbox
// (schematics/Acquisition.Schematics.js the open task).
// True stops the task.
func (s *shared) lockboxTick(p *game.Player, resolved schematicResolved, open *lockboxOpen, event *plugins.ObjectInteractionEvent) bool {
	stop := func() bool {
		if lockboxOpens[p] == open {
			delete(lockboxOpens, p)
		}
		if open.drawn && schematicAlive(p) {
			s.drawLockbox(p, resolved.boxClosed, event)
		}
		open.drawn = false
		return true
	}
	if lockboxOpens[p] != open || !present(p) {
		return stop()
	}
	if p.Skills() == nil || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		return stop()
	}
	if !p.Location().Equals(open.origin) {
		return stop()
	}
	if queue := p.MovementQueue(); queue != nil && queue.Size() > 0 {
		return stop()
	}
	open.stage++
	if open.stage < 3 && playerBusy(p) {
		return stop()
	}
	switch open.stage {
	case 1:
		if schematicUnavailable(p, resolved) {
			return stop()
		}
		// The key is checked again and the box marked
		// opened before the key is consumed.
		if !schematicOpened(p, resolved.row) {
			inventory := p.Inventory()
			if inventory == nil {
				return stop()
			}
			held := inventory.ItemAt(open.slot)
			if held.ID() != resolved.keyItemID || held.Amount() != 1 {
				return stop()
			}
			s.markSchematicOpened(p, resolved)
			inventory.DeleteAtSlot(open.slot, 1, true)
		}
	case 2:
		if anim := s.shipyardState.seqOpenChest; anim >= 0 {
			p.PerformAnimation(anim, openChestDelay)
		}
		sendSoundVol(p, soundLockboxOpen1, 1, 0)
		sendSoundVol(p, soundLockboxOpen2, 1, openChestDelay)
	case 3:
		if playerBusy(p) || schematicUnavailable(p, resolved) {
			return stop()
		}
		if !addOneItem(p, resolved.row.ItemID) {
			p.Inventory().Full()
			return stop()
		}
		sendSoundVol(p, soundLockboxFound, 1, foundDelay)
		s.drawLockbox(p, resolved.boxOpen, event)
		open.drawn = true
		s.emitEvent("collection-log:obtain", &collectionLogObtainEvent{
			Player: p, ItemID: resolved.row.ItemID, Amount: 1, Ensure: true,
		})
		schematicItemBox(p, resolved.row.ItemID, "You unlock the lockbox and find a schematic inside!")
	case 5:
		return stop()
	}
	return false
}

// drawLockbox draws a lockbox loc for the player alone
// (schematics/Acquisition.Schematics.js drawBox: the
// per-player loc packet).
func (s *shared) drawLockbox(p *game.Player, locID int, event *plugins.ObjectInteractionEvent) {
	if locID < 0 || event == nil {
		return
	}
	shape, rotation := 10, 0
	if event.Object != nil {
		shape = event.Object.Type()
		rotation = event.Object.Face()
	}
	packet := protocol.EncodeLocAddChange(locID, event.Location.X, event.Location.Y, event.Location.Z, shape, rotation)
	if w, ok := p.Session.(packetSender); ok {
		w.SendPacket(packet)
	}
}

// registerSchematicAcquisition wires the lockboxes
// (schematics/Acquisition.Schematics.js register).
func (s *shared) registerSchematicAcquisition() {
	s.api.OnItemActionNamed("Spade", map[string]plugins.ItemActionHandler{
		"Dig": s.digSchematicKey,
	}, nil)
	s.api.OnObjectInteractionNamed("Lockbox", map[string]plugins.ObjectInteractionHandler{
		"Open": s.openLockbox,
	})
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			s.stopLockboxOpen(event.Player)
		}
	})
}

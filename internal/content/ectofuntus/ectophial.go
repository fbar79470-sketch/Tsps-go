// The ectophial (Ectophial.Ectofuntus.js, Ghosts Ahoy's
// reward). As captured upstream (rsprox, 14 recordings,
// rev 224-236), from the click on Empty:
//
//   - 0: ahoy_ecto_teleport with ectophial_pour_spotanim,
//     the full phial becomes the empty one and "You empty
//     the ectoplasm onto the ground around your feet..."
//   - 3: the sequence is reset and the player lands on
//     one of (3658-3661, 3522) by the Ectofuntus, "...and
//     the world changes around you."
//   - 4: facing (3659, 3520), human_pickupfloor with
//     synth 1132
//   - 5: the empty phial is full again, "You refill the
//     ectophial from the Ectofuntus.", the sequence reset
//     again.
//
// A click doesn't stop it: movement is held until the
// refill. Using an empty phial on the Ectofuntus refills
// it too. It obeys the teleport rules (level 20
// Wilderness).
//
// IMMUNITY: the Wiki's refill immunity applies at impact,
// after attackers have earned their XP. TS zeroes damage
// on two boundaries — onPlayerHitModify (total damage)
// and combat:damage-apply (direct damage, including an
// existing poison/venom pulse). Go's seam,
// RegisterIncomingDamageModifier, is the first boundary
// only: it runs inside ApplyIncomingHitDamage
// (combat_factory.go:295), which direct hits reach at
// impact. Poison/venom pulses do NOT route through it —
// processPoisonEffect queues them via
// HitQueue.AddPendingDamage, applied by
// applyDamage/DecrementHealth with no modifier pass — so
// a pulse landing in the refill window still damages
// (residual (b) in ectofuntus.go). Direct hits are
// covered.
package ectofuntus

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// landingY is the pour landing row; the column is one
	// of landingXs (LANDING_XS / LANDING_Y).
	landingY = 3522
	// teleportTick / kneelTick / refillTick are the pour
	// timeline (TELEPORT_TICK / KNEEL_TICK / REFILL_TICK).
	teleportTick = 3
	kneelTick    = 4
	refillTick   = 5
	// refillSound is the kneel synth (REFILL_SOUND).
	refillSound = 1132
	// pourSoundRadius is the pour's area-sound radius
	// (POUR_SOUND_RADIUS).
	pourSoundRadius = 5
	// refillAnimationDelay / refillSoundDelay are the
	// automatic kneel's client-side delays
	// (REFILL_ANIMATION_DELAY / REFILL_SOUND_DELAY).
	refillAnimationDelay = 10
	refillSoundDelay     = 30
	// wildernessLevelLimit is the teleport's Wilderness
	// limit (TeleportHandler.confirm's 20).
	wildernessLevelLimit = 20
)

// landingXs are the pour landing columns (LANDING_XS).
var landingXs = []int{3658, 3659, 3660, 3661}

// faceTile is what the refill kneel faces (FACE_TILE).
var faceTile = game.Location{X: 3659, Y: 3520, Z: 0}

// registerEctophial wires the ectophial hooks
// (Ectophial.Ectofuntus.js attachEctophial). TS's second
// immunity hook (combat:damage-apply) has no Go seam;
// see the file header.
func (e *ectofuntus) registerEctophial(api *plugins.Api) {
	api.OnItemActionNamed("Ectophial", map[string]plugins.ItemActionHandler{
		"Empty": e.emptyEctophial,
	}, nil)
	api.OnItemOnObjectNamed("Ectophial", "Ectofuntus", e.refillAtEctofuntus, nil)
	api.RegisterIncomingDamageModifier(e.protectRefill)
}

// protectRefill zeroes incoming damage during the refill
// window (Ectophial protectRefill, at the impact
// boundary Go's modifier seam provides). The target is
// matched by Mobile identity against the refilling set:
// Mobile.AsPlayer reads the bound combatant identity,
// which a player who has not ticked yet may not have
// bound.
func (e *ectofuntus) protectRefill(target *game.Mobile, hit *game.HitDamage, damage int) *int {
	if target == nil {
		return nil
	}
	for player := range e.refilling {
		if &player.Mobile == target {
			zero := 0
			return &zero
		}
	}
	return nil
}

// landing picks the pour destination (Ectophial landing).
func (e *ectofuntus) landing() game.Location {
	return game.Location{X: landingXs[e.randIntn(len(landingXs))], Y: landingY, Z: 0}
}

// kneel faces the Ectofuntus and kneels; the refill
// follows a tick later (Ectophial kneel). The automatic
// kneel (after a pour) carries the captured delays.
func (e *ectofuntus) kneel(player *game.Player, automatic bool) {
	player.SetPositionToFace(&game.Location{X: faceTile.X, Y: faceTile.Y, Z: faceTile.Z})
	animDelay, soundDelay := 0, 0
	if automatic {
		animDelay, soundDelay = refillAnimationDelay, refillSoundDelay
	}
	player.PerformAnimation(e.tables.SeqPickupFloor, animDelay)
	e.sound(player, refillSound, soundDelay)
}

// refill fills the empty phial in its slot (Ectophial
// refill).
func (e *ectofuntus) refill(player *game.Player) {
	if swap(player, EctophialEmptyID, EctophialID) {
		e.spam(player, "You refill the ectophial from the Ectofuntus.")
	}
	player.PerformAnimation(game.ResetAnimationID, 0)
}

// emptyEctophial is the Empty option (Ectophial empty):
// the click is always claimed; only a full phial in the
// clicked slot pours, through the teleport confirm.
func (e *ectofuntus) emptyEctophial(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || e.tables == nil {
		return false
	}
	player := event.Player
	inv := player.Inventory()
	if inv == nil || inv.Get(event.Slot).ID() != EctophialID {
		return true
	}
	destination := e.landing()
	if !game.CheckTeleportReqs(player, destination, wildernessLevelLimit, "") {
		return true
	}
	slot := event.Slot
	game.ConfirmTeleport(player, destination, func(item *game.Item) {
		e.pour(player, slot, destination)
	}, wildernessLevelLimit, game.TeleportConfirmOptions{Item: EctophialID})
	return true
}

// pour empties the phial and starts the pour timeline
// (Ectophial pour): the phial empties in its slot,
// movement blocks, the busy varbit sets, and the pour
// sequence, spotanim and area sound play.
func (e *ectofuntus) pour(player *game.Player, clickedSlot int, destination game.Location) {
	inv := player.Inventory()
	if inv == nil {
		return
	}
	// The clicked slot, else wherever the ectophial is
	// now (moved while a warning asked).
	slot := clickedSlot
	if inv.Get(slot).ID() != EctophialID {
		slot = inv.GetSlotForItemID(EctophialID)
	}
	if slot < 0 {
		return
	}
	inv.SetItem(slot, game.NewItem(EctophialEmptyID, 1))
	inv.RefreshItems()
	if queue := player.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
		queue.Reset(true)
	}
	game.SendVarbit(player, e.tables.VarbitBusy, 1)
	e.animate(player, e.tables.SeqEctoTeleport, 0)
	player.PerformGraphic(e.tables.SpotanimPour, 0, 0)
	game.PlayAreaSoundAt(player, game.SoundDrink, pourSoundRadius)
	e.spam(player, "You empty the ectoplasm onto the ground around your feet...")
	e.startSession(&session{
		player:      player,
		kind:        sessionPour,
		destination: destination,
	})
}

// stepPour advances the pour one tick (the Ectophial pour
// Task). A death during the pour stays where it happened:
// landing first would drop the items at Port Phasmatys,
// out of the killer's reach. Once landed, the kneel and
// refill ignore dying.
func (e *ectofuntus) stepPour(s *session, tick int) {
	player := s.player
	dying := tick <= teleportTick && (hitpoints(player) <= 0 || player.IsDying())
	if !player.IsRegistered() || dying {
		e.stopSession(s)
		return
	}
	switch tick {
	case teleportTick:
		e.refilling[player] = true
		player.PerformAnimation(game.ResetAnimationID, 0)
		game.MovePlayerTo(player, s.destination)
		e.emitEvent(EctophialArrivedEventName, &EctophialArrivedEvent{Player: player})
		e.spam(player, "...and the world changes around you.")
	case kneelTick:
		e.kneel(player, true)
	case refillTick:
		e.refill(player)
		e.stopSession(s)
	}
}

// stopPour ends a pour (the Task's stop): the immunity
// window closes, movement unblocks, the busy varbit
// clears.
func (e *ectofuntus) stopPour(s *session) {
	player := s.player
	delete(e.refilling, player)
	if queue := player.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
	}
	if e.tables != nil {
		game.SendVarbit(player, e.tables.VarbitBusy, 0)
	}
}

// refillAtEctofuntus handles the empty phial used on the
// Ectofuntus (Ectophial refillAtEctofuntus): kneel now,
// refill next tick. A full phial falls through.
func (e *ectofuntus) refillAtEctofuntus(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || e.tables == nil {
		return false
	}
	if event.ItemID != EctophialEmptyID {
		return false
	}
	player := event.Player
	e.kneel(player, false)
	e.startSession(&session{
		player:       player,
		kind:         sessionManualRefill,
		expectedDest: player.Location(),
	})
	return true
}

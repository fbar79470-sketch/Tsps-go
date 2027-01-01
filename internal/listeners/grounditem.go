// Ground-item listener seams: the listener-side events and hook
// struct for the onGroundItemPickup / onGroundItemClick hub
// families (internal/plugins/grounditem.go), the
// ground-items:take custom event, and the second ground-item
// option route.
//
// The listener events mirror the hub events field for field
// (see internal/plugins/grounditem.go); the cmd/server adapter
// translates them one-to-one and copies the Handled claim back,
// following the ItemActionHooks precedent (itemaction.go).
// Every seam field is optional and degrades to the no-hooks
// default when unset: a pickup proceeds, a click falls back
// to "Nothing interesting happens.", and a take credits in
// full — exactly as TS behaves with no hooks registered.

package listeners

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

// GroundItemPickupEvent is the listener-side ground-item
// pickup event: the Go form of PluginGroundItemInteractionEvent
// (PluginTypes.ts:822-829) as the pickup listener builds it.
// It mirrors the hub event field for field (see
// internal/plugins/grounditem.go). ClickType is 1 for a pickup
// (ItemOnGroundManager.pickup:236-238).
type GroundItemPickupEvent struct {
	Player       *game.Player
	GroundItem   *game.ItemOnGround
	GroundItemID int
	ClickType    int
	Location     game.Location
	Handled      bool
}

// GroundItemClickEvent is the listener-side ground-item click
// event: the same TS event shape as the pickup event (see
// GroundItemPickupEvent), so it is an alias, not a second
// struct. ClickType is the option index the click named.
type GroundItemClickEvent = GroundItemPickupEvent

// GroundItemHooks carries the ground-item hub emits as func
// fields, following the ItemActionHooks precedent
// (itemaction.go). Every field is optional: nil means no
// hooks, which degenerates to the no-hooks defaults (the
// pickup proceeds, the click falls through to the
// "Nothing interesting happens." fallback). The coordinator
// wires these to the hub in
// cmd/server/grounditemlistenerwiring.go.
type GroundItemHooks struct {
	// EmitGroundItemPickup fires the onGroundItemPickup hooks
	// (run-all) and reports whether one claimed the pickup.
	// The event's Handled flag carries the same claim; either
	// one claiming is enough.
	EmitGroundItemPickup func(*GroundItemPickupEvent) bool
	// EmitGroundItemClick fires the onGroundItemClick hooks
	// for the event's (item id, click type) and reports
	// whether one claimed the click. The event's Handled
	// flag carries the same claim; either one claiming is
	// enough.
	EmitGroundItemClick func(*GroundItemClickEvent) bool
}

// GroundItemsTakeEvent is the listener-side form of the
// "ground-items:take" custom-event payload (TS
// transferPrepared, ItemOnGroundManager.ts:325-330): the
// player, the ground item, the transfer source ("pickup" or
// "telegrab" — TS shares the transfer function, so the event
// fires for both), the stack item id, the amount the transfer
// would credit, the amount to discard from the stack, the
// allow flag (default true), and the error (nil by default).
// A handler refuses the transfer by setting Allow to false
// or Error to non-nil, or by moving Amount/Discard out of
// range; the transfer then credits 0.
type GroundItemsTakeEvent struct {
	Player     *game.Player
	GroundItem *game.ItemOnGround
	Source     string
	ItemID     int
	Amount     int
	Discard    int
	Allow      bool
	Error      error
}

// GroundItemsRewardEvent is the listener-side form of the
// "ground-items:reward" custom-event payload (TS
// rewardItem, ItemOnGroundManager.ts): the player, the
// ground item, the transfer source, the pickup item id,
// and the noted answer. A handler sets Noted to credit
// the item's bank note instead (a diary reward that notes
// a spawn, WineOfZamorak); items with no note stay as
// they are. Phase 189 gap fix: this event had no emitter.
type GroundItemsRewardEvent struct {
	Player     *game.Player
	GroundItem *game.ItemOnGround
	Source     string
	ItemID     int
	Noted      bool
}

// GroundItemsTakenEvent is the listener-side form of the
// "ground-items:taken" custom-event payload (TS
// transferToInventory, ItemOnGroundManager.ts:362): fired
// after a transfer credits the inventory — the player, the
// ground item, the transfer source ("pickup" or "telegrab"),
// the credited item id, the amount credited, and the amount
// discarded from the stack. Content reads it; it answers
// nothing.
type GroundItemsTakenEvent struct {
	Player     *game.Player
	GroundItem *game.ItemOnGround
	Source     string
	ItemID     int
	Amount     int
	Discarded  int
}

// emitGroundItemPickup runs the pickup emit through the seam,
// or reports unclaimed when no seam is wired (the no-hooks
// default: the pickup proceeds).
func emitGroundItemPickup(hooks GroundItemHooks, event *GroundItemPickupEvent) bool {
	if hooks.EmitGroundItemPickup == nil {
		return false
	}
	return hooks.EmitGroundItemPickup(event)
}

// emitGroundItemClick runs the click emit through the seam,
// or reports unclaimed when no seam is wired (the no-hooks
// default: the click falls through to the fallback message).
func emitGroundItemClick(hooks GroundItemHooks, event *GroundItemClickEvent) bool {
	if hooks.EmitGroundItemClick == nil {
		return false
	}
	return hooks.EmitGroundItemClick(event)
}

// routeSecondGroundItemOption runs the second ground-item
// option route: the Go form of
// SecondGroundItemOptionPacketListener.interact
// (SecondGroundItemOptionPacketListener.ts:6-54). index is
// the 1-based option index the click named. A nil ground-item
// store degrades to ReasonGroundItemsUnwired; a refused route
// (no operable stack, dead player, throttled pickup,
// too-far target) is ReasonNoAction. A started walk returns
// acted(); the arrival callback re-checks operability and the
// tile, emits onGroundItemClick, and sends "Nothing
// interesting happens." when no hook claimed the click.
//
// The TS gates run in TS order: hitpoints, the operable
// lookup (+ id/tile/canOperate re-checks), stopSkillable,
// the 300ms pickup throttle, busy (which degenerates to the
// hitpoints term — see drop.go), and the 25-tile distance
// check, then walkToGroundItem. The setPositionToFace on
// arrival has no Go facing system and is skipped (gap).
func routeSecondGroundItemOption(p *game.Player, msg protocol.GroundItemAction, index int, cycle int64, deps Deps, drop func(DropReason) Outcome, acted, noAction func() Outcome) Outcome {
	if deps.GroundItems == nil {
		return drop(ReasonGroundItemsUnwired)
	}
	if hitpoints(p) <= 0 {
		return noAction()
	}
	requested := game.Location{X: msg.X, Y: msg.Y, Z: p.Location().Z}
	stackID := 0
	if msg.HasStackID {
		stackID = int(msg.StackID)
	}
	groundItem := getOperableGroundItem(deps.GroundItems, p, msg.ItemID, requested, index, stackID, msg.HasStackID)
	if groundItem == nil || groundItem.ItemID != msg.ItemID || !groundItem.Position.Equals(requested) {
		return noAction()
	}
	if !canOperate(deps.GroundItems, p, groundItem, index) {
		return noAction()
	}
	p.Skills().StopSkillable()
	if p.ItemPickupThrottled(cycle) {
		return noAction()
	}
	if absInt(p.Location().X-msg.X) > 25 || absInt(p.Location().Y-msg.Y) > 25 {
		p.MovementQueue().Reset(true)
		return noAction()
	}
	position := groundItem.Position
	p.MovementQueue().WalkToGroundItem(position, func() {
		if !canOperate(deps.GroundItems, p, groundItem, index) ||
			groundItem.ItemID != msg.ItemID || !groundItem.Position.Equals(position) {
			return
		}
		ev := &GroundItemClickEvent{
			Player:       p,
			GroundItem:   groundItem,
			GroundItemID: msg.ItemID,
			ClickType:    index,
			Location:     position,
		}
		if !emitGroundItemClick(deps.GroundItemHooks, ev) && !ev.Handled {
			p.SendMessage("Nothing interesting happens.")
		}
	}, cycle)
	return acted()
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

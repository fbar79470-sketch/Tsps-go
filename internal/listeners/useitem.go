// UseItemPacketListener, item-on-object paths only: item_on_object
// (opcode 86, OPLOCU) and the loc kind of INVENTORY_USE_ON (241),
// porting itemOnObject (UseItemPacketListener.ts:39-91) and the
// inventory_use_on dispatch case (NetworkBuilder.ts:836-857).
//
// itemOnObject routes through the SAME walk-to-object dispatch as
// object clicks: the item is verified, the loc is looked up, and
// walkToObject runs the useItem arrival closure (no clickType
// argument — the route event carries clickType 0). The arrival
// closure re-checks still-stands, resets, emits item-on-object,
// and — when no plugin handles the use — sends "Nothing
// interesting happens." The captured item reference is passed
// through; unlike itemOnNpc, the inventory is NOT re-verified on
// arrival.
//
// Boundary: the other itemOn* paths stay decode-drop with
// ReasonUseItem. itemOnGroundItem routes since phase 53:
// the ground kind of INVENTORY_USE_ON emits immediately, with no
// walk (the handler walks). itemOnNpc routes since phase 54: the
// OPNPC_U packet and the npc kind of INVENTORY_USE_ON verify the
// inventory item and the NPC, fire the onNpcRoute seam, walk to the NPC with walkToEntity, and emit
// onItemOnNpc on arrival. itemOnPlayer routes since phase 61:
// the OPPLAYER_U packet and the player kind of
// INVENTORY_USE_ON verify the inventory item and the target
// player, walk to the target with walkToEntity, and emit
// onItemOnPlayer on arrival (no route event in TS here —
// UseItemPacketListener.itemOnPlayer builds no route event).
// spellOnObject (opcode
// 2) routes since phase 45: the walk-to-object arrival emits
// onSpellOnObject, which IS the action (no fallback cast).
// The spell click still sets the click-run override (it is in
// INTERACTION_CLICKS, NetworkBuilder.ts:246-260) before routing.
//
// spellOnObject has NO hitpoints/busy gate and NO slot/item
// verification — only the object lookup and the walk (TS
// UseItemPacketListener.spellOnObject looks the object up and
// walks; the spell selection itself is trusted, as the
// widget-action path is for spell casts).
//
// itemOnItem is implemented since phase 33: the inventory kind
// of INVENTORY_USE_ON (241) routes here, not through a
// walk-to. There is no separate item-on-item opcode —
// ClientProtocol.ts:912-925 decodes kind 4 as the inventory
// target, and NetworkBuilder.ts:839-844 dispatches it to
// itemOnItem (UseItemPacketListener.ts:15-37).
//
// Gates: itemOnObject has NO hitpoints/busy gate — only the slot
// bounds check, the item identity check, and the canUse gate.
// canUse (emitCanUseItem, first-answer, null when no hooks)
// degenerates to allow in Go: onCanUseItem stays table-only, so
// no hook can refuse a use.
//
// Definition: TS itemOnObject does not look the definition up;
// walkToObject's buildObjectRouteSpec resolves forPlayer ?? forId
// (MovementQueue.ts:1357-1358). Go resolves the same way —
// ObjectForPlayer first, ObjectByID as fallback — because the
// route spec needs the footprint and mask. When neither resolves
// the packet returns silently: the registry's own forPlayer
// variant rule normally fails the lookup first in that case.
// The route event always carries the resolved definition; TS
// would carry undefined when forPlayer fails, a difference with
// no observable effect on the route (the spec uses the same
// fallback).

package listeners

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

// routeItemOnObject routes one decoded item_on_object (OPLOCU)
// message. The click-run override is set before routing, even
// when routing then refuses the packet (the INTERACTION_CLICKS
// preamble + the ground-item precedent). An unwired lookup or
// definition source drops with ReasonUseItem; a refused packet
// returns noAction, the silent return TS gives.
func routeItemOnObject(p *game.Player, msg protocol.ItemOnObject, cycle int64, deps Deps, drop func(DropReason) Outcome, acted, noAction func() Outcome) Outcome {
	if p == nil {
		return drop(ReasonNoPlayer)
	}
	if q := p.MovementQueue(); q != nil {
		q.SetClickRunOverride(game.ClickRunOverride(p.IsRunning(), msg.ModifierFlags))
	}
	if deps.Objects == nil || deps.ObjectDefs == nil {
		return drop(ReasonUseItem)
	}
	if itemOnObject(p, int(msg.WidgetID), msg.ObjectID, msg.ItemID, msg.Slot, msg.X, msg.Y, cycle, deps) {
		return acted()
	}
	return noAction()
}

// routeSpellOnObject routes one decoded spell_on_object
// (OPLOC_T) message. The click-run override is set before
// routing, even when routing then refuses the packet (the
// INTERACTION_CLICKS preamble + the item-on-object
// precedent). An unwired lookup or definition source drops
// with ReasonUseItem; a refused packet returns noAction, the
// silent return TS gives.
func routeSpellOnObject(p *game.Player, msg protocol.SpellOnObject, cycle int64, deps Deps, drop func(DropReason) Outcome, acted, noAction func() Outcome) Outcome {
	if p == nil {
		return drop(ReasonNoPlayer)
	}
	if q := p.MovementQueue(); q != nil {
		q.SetClickRunOverride(game.ClickRunOverride(p.IsRunning(), msg.ModifierFlags))
	}
	if deps.Objects == nil || deps.ObjectDefs == nil {
		return drop(ReasonUseItem)
	}
	if spellOnObject(p, msg, cycle, deps) {
		return acted()
	}
	return noAction()
}

// routeItemOnPlayer routes one decoded item_on_player
// (OPPLAYER_U) message. The click-run override is set by the
// dispatch (listeners.go) before routing, even when routing
// then refuses the packet (the INTERACTION_CLICKS preamble +
// the item-on-NPC precedent). An unwired player lookup drops
// with ReasonUseItem; a refused packet returns noAction, the
// silent return TS gives.
func routeItemOnPlayer(p *game.Player, msg protocol.ItemOnPlayer, cycle int64, deps Deps, drop func(DropReason) Outcome, acted, noAction func() Outcome) Outcome {
	if p == nil {
		return drop(ReasonNoPlayer)
	}
	if deps.Players == nil {
		return drop(ReasonUseItem)
	}
	if itemOnPlayer(p, msg.TargetIndex, msg.ItemID, msg.Slot, int(msg.WidgetID), deps) {
		return acted()
	}
	return noAction()
}

// routeItemOnNpc routes one decoded item_on_npc (OPNPC_U)
// message. The click-run override is set by the dispatch
// (listeners.go) before routing, even when routing then refuses
// the packet (the INTERACTION_CLICKS preamble + the
// item-on-object precedent). An unwired NPC lookup or
// definition source drops with ReasonUseItem; a refused packet
// returns noAction, the silent return TS gives.
func routeItemOnNpc(p *game.Player, msg protocol.ItemOnNpc, cycle int64, deps Deps, drop func(DropReason) Outcome, acted, noAction func() Outcome) Outcome {
	if p == nil {
		return drop(ReasonNoPlayer)
	}
	if deps.NPCs == nil || deps.NpcDefs == nil {
		return drop(ReasonUseItem)
	}
	if itemOnNpc(p, msg.TargetIndex, msg.ItemID, msg.Slot, int(msg.WidgetID), cycle, deps) {
		return acted()
	}
	return noAction()
}

// routeInventoryUseOn routes one decoded INVENTORY_USE_ON
// message (NetworkBuilder.ts:836-857). The inventory kind
// routes to item-on-item (no walk, no click-run override —
// NetworkBuilder.ts:713-719 excludes kind == inventory from
// INTERACTION_CLICKS); the ground kind routes to
// item-on-ground-item (no walk — the handler walks; the emit
// fires immediately); the npc kind routes to item-on-NPC (the
// walk-to-entity arrival emits onItemOnNpc) with interfaceType
// 3214 (the inventory widget); the player kind routes to
// item-on-player (the walk-to-entity arrival emits
// onItemOnPlayer) with interfaceType 3214; the loc kind with a tile routes
// to item-on-object, with interfaceType 3214 (the inventory
// widget) and no modifier flags (the decoder exposes none —
// the existing protocol shape). The click-run
// override is set for every kind EXCEPT inventory
// (NetworkBuilder.ts:713-719: inventory_use_on is in
// INTERACTION_CLICKS except when kind == inventory), with
// flags 0 — the packet carries no modifier flags — even for
// kinds that then drop.
func routeInventoryUseOn(p *game.Player, msg protocol.InventoryUseOn, cycle int64, deps Deps, drop func(DropReason) Outcome, acted, noAction func() Outcome) Outcome {
	if p == nil {
		return drop(ReasonNoPlayer)
	}
	target := msg.Target
	if target.Kind != protocol.UseOnTargetInventory {
		if q := p.MovementQueue(); q != nil {
			q.SetClickRunOverride(game.ClickRunOverride(p.IsRunning(), 0))
		}
	}
	if target.Kind == protocol.UseOnTargetInventory {
		if itemOnItem(p, msg, deps) {
			return acted()
		}
		return noAction()
	}
	if target.Kind == protocol.UseOnTargetGround {
		if itemOnGroundItem(p, msg, deps) {
			return acted()
		}
		return noAction()
	}
	if target.Kind == protocol.UseOnTargetNpc {
		if deps.NPCs == nil || deps.NpcDefs == nil {
			return drop(ReasonUseItem)
		}
		if itemOnNpc(p, target.ID, msg.ItemID, msg.Slot, 3214, cycle, deps) {
			return acted()
		}
		return noAction()
	}
	if target.Kind == protocol.UseOnTargetPlayer {
		if deps.Players == nil {
			return drop(ReasonUseItem)
		}
		if itemOnPlayer(p, target.ID, msg.ItemID, msg.Slot, 3214, deps) {
			return acted()
		}
		return noAction()
	}
	if target.Kind != protocol.UseOnTargetLoc || !target.HasTile {
		return drop(ReasonUseItem)
	}
	if deps.Objects == nil || deps.ObjectDefs == nil {
		return drop(ReasonUseItem)
	}
	if itemOnObject(p, 3214, target.ID, msg.ItemID, msg.Slot, target.X, target.Y, cycle, deps) {
		return acted()
	}
	return noAction()
}

// ItemOnItemEvent is the listener-facing form of the
// item-on-item payload (PluginItemOnItemEvent,
// PluginTypes.ts:722-731): the player, the used item and the
// used-with item (the inventory stacks as they stood when
// the use was clicked — TS captures the Item references),
// their ids and slots, and the handled flag. The listener
// event carries game.Item value copies; a handler that
// mutates an item writes it back through the inventory at
// the carried slot.
type ItemOnItemEvent struct {
	Player           *game.Player
	UsedItem         game.Item
	UsedItemID       int
	UsedItemSlot     int
	UsedWithItem     game.Item
	UsedWithItemID   int
	UsedWithItemSlot int
	Handled          bool
}

// itemOnItem ports UseItemPacketListener.itemOnItem
// (UseItemPacketListener.ts:15-37). It reports whether the
// use was verified and emitted. There is no hitpoints/busy
// gate and no walk-to: the use is emitted immediately, and
// an unhandled use falls through silently — TS ignores the
// emit's return, so there is no "Nothing interesting
// happens." fallback here (unlike itemOnObject).
//
// Verification mirrors TS, with one deliberate deviation:
// both slots must be inside the inventory (lines 17-22 —
// an out-of-range slot returns undefined in TS, which
// fails the !usedItem check), and both slots must hold
// items. TS does NOT verify the packet's item ids against
// the slots (unlike itemOnObject, line 50): it reads the
// items from the slots and emits them. The canUse gate
// (line 26) degenerates to allow (see the useitem.go file
// header). With no emit installed the use still counts as
// acted: TS emits to zero hooks and returns silently.
//
// DEVIATION: an empty slot holds Item(-1, 0) in TS
// (ItemContainer.ts:55-56 fills every slot), which is
// truthy, so literal TS would emit an event with id -1 to
// plain handlers. Go refuses an empty slot instead: no
// legitimate client sends a use for an empty slot, and no
// content can claim id -1, so the refusal is
// unobservable except to a crafted packet.
func itemOnItem(p *game.Player, msg protocol.InventoryUseOn, deps Deps) bool {
	if !playerReady(p) {
		return false
	}
	inv := p.Inventory()
	if msg.Slot < 0 || msg.Slot >= inv.Capacity() ||
		msg.Target.Slot < 0 || msg.Target.Slot >= inv.Capacity() {
		return false
	}
	used := inv.ItemAt(msg.Slot)
	with := inv.ItemAt(msg.Target.Slot)
	if used.ID() < 0 || with.ID() < 0 {
		return false
	}
	ev := &ItemOnItemEvent{
		Player:           p,
		UsedItem:         used,
		UsedItemID:       used.ID(),
		UsedItemSlot:     msg.Slot,
		UsedWithItem:     with,
		UsedWithItemID:   with.ID(),
		UsedWithItemSlot: msg.Target.Slot,
	}
	if deps.ObjectHooks.EmitItemOnItem != nil {
		ev.Handled = deps.ObjectHooks.EmitItemOnItem(ev)
	}
	return true
}

// ItemOnGroundItemEvent is the listener-facing form of the
// item-on-ground-item payload (PluginItemOnGroundItemEvent,
// PluginTypes.ts:813-820): the player, the used inventory item
// (the inventory stack as it stood when the use was clicked —
// TS captures the Item reference), its id, the ground item's
// id, the ground tile (z is the player's plane), and the
// handled flag. TS carries no inventory slot on this event, so
// the listener event carries none either.
type ItemOnGroundItemEvent struct {
	Player          *game.Player
	InventoryItem   game.Item
	InventoryItemID int
	GroundItemID    int
	Location        game.Location
	Handled         bool
}

// itemOnGroundItem ports UseItemPacketListener.itemOnGroundItem
// (UseItemPacketListener.ts:94-113). It reports whether the use
// was verified and emitted. There is no hitpoints/busy gate and
// NO walk-to: the use is emitted immediately, and an unhandled
// use falls through silently — TS ignores the emit's return, so
// there is no "Nothing interesting happens." fallback here
// (unlike itemOnObject). The ground tile comes from the packet
// (NetworkBuilder.ts:848-851 dispatches the ground kind only
// when the target carries x/y, so a ground use without a tile
// refuses silently here, as noAction).
//
// Verification mirrors TS: the inventory must contain the item
// (line 95); the inventory item resolves by slot when the slot
// holds the item, else by find — the first slot holding the id
// (lines 98-101); the resolved item's id must match the
// packet's (line 102). The canUse gate (line 102) degenerates
// to allow (see the useitem.go file header). With no emit
// installed the use still counts as acted: TS emits to zero
// hooks and returns silently.
//
// DEVIATION: TS reads getItems()[slot] without a bounds check —
// an out-of-range slot reads undefined, which fails the
// !inventoryItem check and returns. Go bounds-checks the slot
// first and falls through to the find, which is the same
// refusal for a slot that holds nothing matching, and the same
// emit for a slot that does.
func itemOnGroundItem(p *game.Player, msg protocol.InventoryUseOn, deps Deps) bool {
	if !playerReady(p) {
		return false
	}
	if !msg.Target.HasTile {
		return false
	}
	inv := p.Inventory()
	if !inv.Contains(msg.ItemID) {
		return false
	}
	var item game.Item
	found := false
	if msg.Slot >= 0 && msg.Slot < inv.Capacity() {
		if candidate := inv.ItemAt(msg.Slot); candidate.ID() == msg.ItemID {
			item, found = candidate, true
		}
	}
	if !found {
		for slot := 0; slot < inv.Capacity(); slot++ {
			if candidate := inv.ItemAt(slot); candidate.ID() == msg.ItemID {
				item, found = candidate, true
				break
			}
		}
	}
	if !found {
		return false
	}
	ev := &ItemOnGroundItemEvent{
		Player:          p,
		InventoryItem:   item,
		InventoryItemID: msg.ItemID,
		GroundItemID:    msg.Target.ID,
		Location:        game.Location{X: msg.Target.X, Y: msg.Target.Y, Z: p.Location().Z},
	}
	if deps.ObjectHooks.EmitItemOnGroundItem != nil {
		ev.Handled = deps.ObjectHooks.EmitItemOnGroundItem(ev)
	}
	return true
}

// ItemOnNpcEvent is the listener-facing form of the
// item-on-NPC payload (PluginItemOnNpcEvent,
// PluginTypes.ts:744-762): the player, the target NPC, the
// definition this player sees (the transform-resolved form),
// the content NPC id, the target index, the used inventory
// item (the inventory stack as it stood when the use was
// clicked — TS captures the Item reference), its id and slot,
// the source widget id, and the handled flag. The listener
// event carries game.Item value copies; a handler that
// mutates an item writes it back through the inventory at
// the carried slot.
type ItemOnNpcEvent struct {
	Player      *game.Player
	Target      *game.NPC
	Definition  NpcDefinition
	NpcID       int
	TargetIndex int
	Item        game.Item
	ItemID      int
	Slot        int
	InterfaceID int
	Handled     bool
}

// itemOnNpc ports UseItemPacketListener.itemOnNpc
// (UseItemPacketListener.ts:148-191). It reports whether the
// walk-to started. There is no hitpoints/busy gate: the slot
// bounds check, the NPC lookup, the item identity check, and
// the canUse gate (which degenerates to allow — see the file
// header) are the only pre-walk checks.
//
// The route event (lines 157-177) carries clickType 0 (item
// use has no option click) and range 1; the onNpcRoute seam
// fires (phase 61: the hub emit runs and the clamp 1..24 is
// emitNpcRoute's, PluginManager.ts:1235-1243, applied here as
// npcAction does).
//
// The arrival closure re-checks the use (lines 180-184): the
// slot must still hold the item with amount > 0, and the NPC
// slot must still hold the same NPC (pointer identity, as TS
// compares object identity). The walk's own targetValid
// (MovementQueue.ts:1525, Go interactionEntityValid) is the
// liveness guard during the walk: an unregistered or dead
// target cancels the walk before arrival. An unhandled use
// falls through silently — TS ignores the emit's return, so
// there is no "Nothing interesting happens." fallback here
// (unlike itemOnObject).
//
// DEVIATION: TS re-checks the slot's item by REFERENCE
// identity (getItems()[slot] !== item). Go items are value
// copies, so the check is by id + amount > 0: a rearranged
// stack that left a different stack of the SAME item id in
// the slot passes where TS would refuse. No content can
// observe the difference except by moving the exact stack
// mid-walk and watching the use still fire.
func itemOnNpc(p *game.Player, targetIndex, itemID, slot, interfaceID int, cycle int64, deps Deps) bool {
	if !playerReady(p) {
		return false
	}
	if slot < 0 || slot >= p.Inventory().Capacity() {
		return false
	}
	npc := deps.NPCs.Find(targetIndex)
	item := p.Inventory().ItemAt(slot)
	if npc == nil || item.ID() != itemID {
		return false
	}

	// Route event (lines 157-177): clickType 0, range 1.
	def, _ := deps.NpcDefs.NpcForPlayer(npc.ContentID(), p)
	route := &NpcRouteRequest{
		Player:     p,
		NPC:        npc,
		Definition: def,
		NpcID:      npc.ContentID(),
		NpcIndex:   targetIndex,
		ClickType:  0,
		ItemID:     itemID,
		Location:   npc.Location(),
		Range:      1,
	}
	if deps.NpcHooks.EmitNpcRoute != nil {
		deps.NpcHooks.EmitNpcRoute(route)
	}
	if route.Range < 1 {
		route.Range = 1
	}
	if route.Range > npcVisibilityRange {
		route.Range = npcVisibilityRange
	}

	// Arrival closure: the walkToEntity runnable (lines
	// 179-190).
	arrival := func() {
		// Arrival re-checks (lines 180-184): the slot
		// still holds the item with amount > 0, and the
		// NPC slot still holds the same NPC.
		if current := p.Inventory().ItemAt(slot); current.ID() != itemID || current.Amount() <= 0 {
			return
		}
		if deps.NPCs.Find(targetIndex) != npc {
			return
		}
		// Face the target (line 185) and emit with the
		// freshly resolved definition (line 187).
		npcLoc := npc.Location()
		p.SetPositionToFace(&npcLoc)
		arrivalDef, _ := deps.NpcDefs.NpcForPlayer(npc.ContentID(), p)
		ev := &ItemOnNpcEvent{
			Player:      p,
			Target:      npc,
			Definition:  arrivalDef,
			NpcID:       npc.ContentID(),
			TargetIndex: targetIndex,
			Item:        item,
			ItemID:      itemID,
			Slot:        slot,
			InterfaceID: interfaceID,
		}
		if deps.ObjectHooks.EmitItemOnNpc != nil {
			ev.Handled = deps.ObjectHooks.EmitItemOnNpc(ev)
		}
	}

	// Walk-to: walkToEntity at the route event's range.
	// Range <= 1 is Go's WalkToEntity (the default-range
	// form); Range > 1 keeps the old WalkToTile shape with
	// the within-distance predicate (the npcAction precedent).
	if route.Range <= 1 {
		p.MovementQueue().WalkToEntity(game.NPCTarget(npc), arrival)
		return true
	}
	reached := func(dest game.Location) bool {
		return p.Location().IsWithinDistance(dest, route.Range)
	}
	p.MovementQueue().WalkToTile(npc.Location(), arrival, reached, true, cycle)
	return true
}

// ItemOnPlayerEvent is the listener-facing form of the
// item-on-player payload (PluginItemOnPlayerEvent,
// PluginTypes.ts:733-743): the player, the target player, the
// target index, the used inventory item (the inventory stack
// as it stood when the use was clicked — TS captures the Item
// reference), its id and slot, the source widget id, and the
// handled flag. The listener event carries game.Item value
// copies; a handler that mutates an item writes it back
// through the inventory at the carried slot.
type ItemOnPlayerEvent struct {
	Player      *game.Player
	Target      *game.Player
	TargetIndex int
	Item        game.Item
	ItemID      int
	Slot        int
	InterfaceID int
	Handled     bool
}

// itemOnPlayer ports UseItemPacketListener.itemOnPlayer
// (UseItemPacketListener.ts:131-155). It reports whether the
// walk-to started. There is no hitpoints/busy gate: the slot
// bounds check, the target lookup, the item identity check,
// and the canUse gate (which degenerates to allow — see the
// file header) are the only pre-walk checks.
//
// Unlike itemOnNpc, TS builds NO route event here and the
// arrival closure re-checks nothing: it faces the target and
// emits. The walk's own targetValid (MovementQueue.ts:1525, Go
// interactionEntityValid) is the liveness guard during the
// walk: an unregistered or dead target cancels the walk before
// arrival. An unhandled use falls through silently — TS
// ignores the emit's return, so there is no "Nothing
// interesting happens." fallback here (unlike itemOnObject).
func itemOnPlayer(p *game.Player, targetIndex, itemID, slot, interfaceID int, deps Deps) bool {
	if !playerReady(p) {
		return false
	}
	if slot < 0 || slot >= p.Inventory().Capacity() {
		return false
	}
	target := deps.Players.Find(targetIndex)
	item := p.Inventory().ItemAt(slot)
	if target == nil || item.ID() != itemID {
		return false
	}

	// Arrival closure: the walkToEntity runnable (lines
	// 147-154) — face the target, then emit. TS re-checks
	// nothing on arrival here (unlike itemOnNpc, lines
	// 180-184).
	arrival := func() {
		targetLoc := target.Location()
		p.SetPositionToFace(&targetLoc)
		ev := &ItemOnPlayerEvent{
			Player:      p,
			Target:      target,
			TargetIndex: targetIndex,
			Item:        item,
			ItemID:      itemID,
			Slot:        slot,
			InterfaceID: interfaceID,
		}
		if deps.ObjectHooks.EmitItemOnPlayer != nil {
			ev.Handled = deps.ObjectHooks.EmitItemOnPlayer(ev)
		}
	}

	// Walk-to: walkToEntity at the default range (TS passes no
	// range — walkToEntity's own default).
	p.MovementQueue().WalkToEntity(game.PlayerTarget(target), arrival)
	return true
}

// spellOnObject ports UseItemPacketListener.spellOnObject
// (UseItemPacketListener.ts:199-241). It reports whether the
// walk-to started. There is no hitpoints/busy gate and no
// spell/item verification: the object is looked up at the
// packet tile (a miss returns silently), the walk runs the
// arrival closure, and the arrival closure re-checks
// still-stands, resets, faces the object, then emits
// onSpellOnObject — the emit IS the action, with no fallback
// cast when no hook claims it. The spell id resolves through
// resolveSpellID (NetworkBuilder.resolveClientCombatSpellId,
// NetworkBuilder.ts:1786-1800), as the dispatch passes it in
// (NetworkBuilder.ts:825-834); -1 when the selection resolves
// to no spell. The route spec resolves the definition the
// same way itemOnObject does (forPlayer ?? forId), because
// the walk needs the footprint and mask.
func spellOnObject(p *game.Player, msg protocol.SpellOnObject, cycle int64, deps Deps) bool {
	if !playerReady(p) {
		return false
	}

	// Location (line 209): the packet x/y with the player's
	// plane. Lookup (line 210): MapObjects.getPrivateArea. A
	// miss returns silently.
	loc := game.Location{X: msg.X, Y: msg.Y, Z: p.Location().Z}
	obj := deps.Objects.Find(p, msg.ObjectID, loc)
	if obj == nil {
		return false
	}

	// Definition: forPlayer ?? forId on the object's id (see
	// the file header). Base definition for the type 10/11
	// footprint rule, falling back to the resolved definition.
	def, ok := deps.ObjectDefs.ObjectForPlayer(obj.ID(), p)
	if !ok {
		if b, ok := deps.ObjectDefs.ObjectByID(obj.ID()); ok {
			def = b
		} else {
			return false
		}
	}
	base := def
	if b, ok := deps.ObjectDefs.ObjectByID(obj.ID()); ok {
		base = b
	}

	// The walk-to-object validity check re-looks the object up
	// by its own id and tile (MovementQueue.ts:1686, 1823).
	stillStands := func() bool {
		return objectStillStands(deps.Objects, p, obj.ID(), obj.Location(), obj)
	}

	// Arrival closure: execute (lines 215-240). No clickType
	// argument: the route event carries clickType 0, as
	// itemOnObject does.
	arrival := func() {
		// Still-stands re-check (line 216), by the packet
		// id and the click tile: return if gone.
		if !objectStillStands(deps.Objects, p, msg.ObjectID, loc, obj) {
			return
		}
		// Reset + walkToReset, and face the object (line
		// 219: setPositionToFace). The player-facing seam
		// exists since phase 33; the object-click arrival
		// does not call it yet, but this route follows TS
		// here.
		objLoc := obj.Location()
		q := p.MovementQueue()
		q.Reset(true)
		q.CancelWalkTo()
		p.SetPositionToFace(&objLoc)

		// Emit (lines 220-238): the emit is the action —
		// an unclaimed cast has no fallback.
		ev := &SpellOnObjectEvent{
			Player:      p,
			Object:      obj,
			ObjectID:    obj.ID(),
			SpellWidget: int(msg.SpellWidget),
			SpellChild:  msg.SpellChild,
			SpellItemID: msg.SpellItemID,
			SpellID:     resolveSpellID(deps, int(msg.SpellWidget), msg.SpellChild, msg.SpellItemID),
			Location:    objLoc,
		}
		if deps.SpellHooks.EmitSpellOnObject != nil {
			deps.SpellHooks.EmitSpellOnObject(ev)
		}
	}

	target := game.ObjectTarget{
		ID:           obj.ID(),
		Location:     obj.Location(),
		Type:         obj.Type(),
		Face:         obj.Face(),
		SizeX:        def.SizeX(),
		SizeY:        def.SizeY(),
		BaseSizeX:    base.SizeX(),
		BaseSizeY:    base.SizeY(),
		BlockingMask: def.BlockingMask(),
		Name:         def.Name(),
		Interactions: def.Interactions(),
	}
	p.MovementQueue().WalkToObject(target, arrival, 0, cycle, game.WalkToObjectHooks{
		Route:       translateRouteHook(deps, p, obj, def, 0),
		StillStands: stillStands,
	})
	return true
}

// itemOnObject ports UseItemPacketListener.itemOnObject
// (UseItemPacketListener.ts:39-91). It reports whether the
// walk-to started. There is no hitpoints/busy gate.
func itemOnObject(p *game.Player, interfaceType, objectID, itemID, itemSlot, objectX, objectY int, cycle int64, deps Deps) bool {
	if !playerReady(p) {
		return false
	}

	// Slot bounds (line 46): the slot must be inside the
	// inventory. The item must exist and its id must match the
	// packet's (line 50). An empty slot reads id -1, which
	// never matches a decoded id. The canUse gate (line 50)
	// degenerates to allow (see the file header).
	inv := p.Inventory()
	if itemSlot < 0 || itemSlot >= inv.Capacity() {
		return false
	}
	item := inv.ItemAt(itemSlot)
	if item.ID() != itemID {
		return false
	}

	// Location (line 54): the packet x/y with the player's
	// plane. Lookup (line 55): MapObjects.getPrivateArea. A
	// miss returns silently.
	loc := game.Location{X: objectX, Y: objectY, Z: p.Location().Z}
	obj := deps.Objects.Find(p, objectID, loc)
	if obj == nil {
		return false
	}

	// Definition: forPlayer ?? forId on the object's id (see
	// the file header). Base definition for the type 10/11
	// footprint rule, falling back to the resolved definition.
	def, ok := deps.ObjectDefs.ObjectForPlayer(obj.ID(), p)
	if !ok {
		if b, ok := deps.ObjectDefs.ObjectByID(obj.ID()); ok {
			def = b
		} else {
			return false
		}
	}
	base := def
	if b, ok := deps.ObjectDefs.ObjectByID(obj.ID()); ok {
		base = b
	}

	// The walk-to-object validity check re-looks the object up
	// by its own id and tile (MovementQueue.ts:1686, 1823).
	stillStands := func() bool {
		return objectStillStands(deps.Objects, p, obj.ID(), obj.Location(), obj)
	}

	// Arrival closure: useItem (lines 60-89). No clickType
	// argument: the route event carries clickType 0.
	arrival := func() {
		// Still-stands re-check (line 61), by the packet
		// id and the click tile: return if gone.
		if !objectStillStands(deps.Objects, p, objectID, loc, obj) {
			return
		}
		// Reset + walkToReset, and the facing call (a gap
		// — no facing system).
		q := p.MovementQueue()
		q.Reset(true)
		q.CancelWalkTo()

		// Emit (lines 66-84): the captured item, the
		// object's id and tile. The inventory is NOT
		// re-verified.
		ev := &ItemOnObjectEvent{
			Player:        p,
			Object:        obj,
			ObjectID:      obj.ID(),
			Item:          item,
			ItemID:        itemID,
			ItemSlot:      itemSlot,
			InterfaceType: interfaceType,
			Location:      obj.Location(),
		}
		handled := false
		if deps.ObjectHooks.EmitItemOnObject != nil {
			handled = deps.ObjectHooks.EmitItemOnObject(ev)
		}
		if handled || ev.Handled {
			return
		}
		// Unhandled fallback (lines 86-88): the message.
		// No operated emit: item-on-object never emits
		// object:operated.
		p.SendMessage("Nothing interesting happens.")
	}

	target := game.ObjectTarget{
		ID:           obj.ID(),
		Location:     obj.Location(),
		Type:         obj.Type(),
		Face:         obj.Face(),
		SizeX:        def.SizeX(),
		SizeY:        def.SizeY(),
		BaseSizeX:    base.SizeX(),
		BaseSizeY:    base.SizeY(),
		BlockingMask: def.BlockingMask(),
		Name:         def.Name(),
		Interactions: def.Interactions(),
	}
	p.MovementQueue().WalkToObject(target, arrival, 0, cycle, game.WalkToObjectHooks{
		Route:       translateRouteHook(deps, p, obj, def, 0),
		StillStands: stillStands,
	})
	return true
}

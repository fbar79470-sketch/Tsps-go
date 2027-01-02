package game

import (
	"fmt"
)

// Teleportation: the port of game/model/teleportation/
// TeleportHandler.ts (275 lines) and TeleportType.ts's
// task half (TeleportTask, TeleportHandler.ts:19-80) at
// commit bfd81e3 — the rules every teleport passes
// (checkReqs / destinationAllowed), the ask-first flow
// (confirm), and the teleport itself (the start
// animation/graphic/sound, the tick task that lands the
// player, the arrival callback, the teleport:landed
// event).
//
// A teleport the player chooses (a spell, a tablet or
// scroll, jewellery, a charged item, a cape, a quest
// item) goes in this order, as in TS (TeleportHandler.ts
// class comment), so content can ask first and nothing
// is used up on a no:
//
//  1. CheckTeleportReqs(player, destination,
//     wildernessLevelLimit): refuse (with its message)
//     and stop.
//  2. ConfirmTeleport(player, destination, go, ...):
//     content may ask first ("teleport:confirm"); go
//     runs at once when nothing asks, else on the
//     player's yes.
//  3. Inside go: use the item up (a charge, the tablet,
//     the runes), then Teleport (or the teleport's own
//     movement).
//
// Spells run their own checks (level, runes) before
// confirm, so they never ask about a cast that can't
// happen; spells ask through "spell:teleport-confirm"
// (combat_spells_teleports.go) instead of
// "teleport:confirm".

// TeleportBusyVarbit is BUSY_VARBIT
// (TeleportHandler.ts:15): set while a teleport works.
const TeleportBusyVarbit = 12393

// DefaultWildernessLevelLimit is the default
// wildernessLevelLimit (TeleportHandler.ts: checkReqs /
// confirm, 20).
const DefaultWildernessLevelLimit = 20

// Teleport event names (TeleportHandler.ts,
// SpellTeleports.ts:33-49, SpellTeleports.plugin.js).
const (
	// TeleportCanStartEventName is "teleport:can-start"
	// (TeleportHandler.destinationAllowed): content may
	// refuse a teleport without changing the area's
	// existing override policy.
	TeleportCanStartEventName = "teleport:can-start"
	// TeleportConfirmEventName is "teleport:confirm"
	// (TeleportHandler.confirm): the boat-at-sea warning
	// and other ask-first content.
	TeleportConfirmEventName = "teleport:confirm"
	// TeleportLandedEventName is "teleport:landed"
	// (TeleportTask.execute): content that remembers
	// where a teleport began.
	TeleportLandedEventName = "teleport:landed"
	// SpellTeleportConfirmEventName is
	// "spell:teleport-confirm" (SpellTeleports.ts:41):
	// a Wilderness teleport spell about to be cast
	// (nothing used yet).
	SpellTeleportConfirmEventName = "spell:teleport-confirm"
	// SpellTeleportArrivalEventName is
	// "spell:teleport-arrival" (SpellTeleports.ts:53):
	// fired on arrival, with the spell name (and the
	// spellbook option, when one was cast).
	SpellTeleportArrivalEventName = "spell:teleport-arrival"
	// SpellLandingTileEventName is "spell:landing-tile"
	// (SpellTeleports.plugin.js landingTile): where a
	// teleport that goes where the spell `name` goes
	// lands.
	SpellLandingTileEventName = "spell:landing-tile"
)

// TeleportCanStartPayload is the "teleport:can-start"
// payload (TeleportHandler.ts destinationAllowed): the
// player, the destination, the Wilderness level limit
// and the spell name. Allow nil is "no opinion"; a
// handler sets it false to refuse, true to allow.
type TeleportCanStartPayload struct {
	Player               *Player
	Destination          Location
	WildernessLevelLimit int
	SpellName            string
	Allow                *bool
}

// TeleportConfirmRequest is the "teleport:confirm"
// payload (TeleportHandler.ts confirm): the player, the
// destination, and the three closures. Handled true
// means a handler asked first (go runs on the player's
// yes); Proceed runs go at once; Recheck re-checks the
// item and the requirements; Refused runs instead of go
// on a no or a failed check.
type TeleportConfirmRequest struct {
	Player      *Player
	Destination Location
	Handled     bool
	Proceed     func()
	Recheck     func() bool
	Refused     func()
}

// SpellTeleportConfirmRequest is the
// "spell:teleport-confirm" payload
// (SpellTeleports.ts:40): the player, the spell name,
// its destination and the spellbook option cast.
// Handled true means a handler asked first (the
// Wilderness warning); Proceed runs the cast's
// completion (re-checking, then paying and teleporting)
// and returns the TeleportTask, or nil when the
// completion refused.
type SpellTeleportConfirmRequest struct {
	Player      *Player
	Name        string
	Destination Location
	Option      string
	Handled     bool
	Proceed     func() *Task
}

// SpellTeleportArrivalPayload is the
// "spell:teleport-arrival" payload
// (SpellTeleports.ts:53): the player, the spell name,
// and the spellbook option cast ("" when the cast had
// no option, e.g. Teleport to House's "outside").
type SpellTeleportArrivalPayload struct {
	Player *Player
	Name   string
	Option string
}

// TeleportLandedPayload is the "teleport:landed"
// payload (TeleportTask.execute): the player, where the
// teleport began, whether it began in an instance, and
// where it landed.
type TeleportLandedPayload struct {
	Player       *Player
	From         Location
	FromInstance bool
	To           Location
}

// SpellLandingTileRequest is the "spell:landing-tile"
// payload (SpellTeleports.plugin.js landingTile): the
// spell name, whether the alternate's tile is wanted,
// and the tile — initially the spell's destination,
// replaced by the handler with a tile of the spell's
// landing square (or of its alternate's).
type SpellLandingTileRequest struct {
	Name      string
	Alternate bool
	Tile      Location
}

// TeleportRightsSource, when set, answers the player's
// rights id for the Wilderness-level exemption
// (TeleportHandler.checkReqs: a DEVELOPER is exempt).
// Go has no Player rights accessor (rights live on the
// save and reach the command gate through the
// CommandRegistry RightsSource seam, commands.go); the
// coordinator wires this from the same source. Nil
// reads every player as RightsNone (no exemption —
// fail closed).
var TeleportRightsSource func(*Player) int

// OnCanTeleport is the onCanTeleport first-answer gate
// (PluginManager.emitCanTeleport,
// PluginManager.ts:1379-1392; the hub family is ported in
// internal/plugins/teleport.go, phase 58). True =
// allow, false = deny, nil = no opinion. The coordinator
// wires it to Hub.EmitCanTeleport in cmd/server
// spellwiring.go (canTeleportAdapter); nil until then, and
// the gate is inert.
var OnCanTeleport func(player *Player, wildernessLevelLimit int, destination Location, spellName string) *bool

// teleportTaskSubmit, when set, schedules a TeleportTask
// on the world's TaskManager (the delayedAnimationSubmit
// precedent, mobile_animation.go): the coordinator
// installs it at boot from World.Tasks().Schedule. With
// none installed Teleport fails closed (returns nil
// without starting) so a started teleport can never be
// left holding the player with no task to land it.
var teleportTaskSubmit func(*Task)

// SetTeleportTaskSubmit installs the TeleportTask
// scheduler. Call once at boot, before ticking; a nil
// submitter restores the fail-closed default.
func SetTeleportTaskSubmit(submit func(*Task)) {
	teleportTaskSubmit = submit
}

// TeleportTaskSubmitInstalled reports whether a
// TeleportTask scheduler is installed: spell casts check
// it before paying, so a cast never spends its runes
// when no task could land it.
func TeleportTaskSubmitInstalled() bool {
	return teleportTaskSubmit != nil
}

// Teleporting reports whether p is mid-teleport
// (Mobile.isTeleportingReturn, Mobile.ts:523-525). A nil
// player reads false.
func (p *Player) Teleporting() bool {
	if p == nil {
		return false
	}
	return p.teleporting
}

// SetTeleporting sets the teleporting flag
// (Mobile.setTeleporting, Mobile.ts:527-529). A nil
// player is a no-op.
func (p *Player) SetTeleporting(teleporting bool) {
	if p == nil {
		return
	}
	p.teleporting = teleporting
}

// teleportVarbitSender is the optional SessionPort
// extension for varbit sends (the bankVarbitSender /
// autocastSender precedent): the session implements
// SendVarbit, a session-less player drops the send.
type teleportVarbitSender interface {
	SendVarbit(id, value int)
}

// sendTeleportVarbit sends one varbit through the
// player's session, or drops it when the player is nil
// or the session does not implement the extension.
func sendTeleportVarbit(p *Player, id, value int) {
	if p == nil {
		return
	}
	if sender, ok := p.Session.(teleportVarbitSender); ok {
		sender.SendVarbit(id, value)
	}
}

// PlayerBusy is Player.busy (Player.ts:831-845): an open
// interface, dead, awaiting placement, teleporting, in
// a modal status, or under a force movement. Every TS
// term has a Go seam: GetInterfaceId (interfaceId),
// Skills().CurrentLevel(SkillHitpoints) (getHitpoints),
// NeedsPlacement (isNeedsPlacement), Teleporting
// (isTeleportingReturn), Status (status != NONE — the
// field plus the trade derivation, status.go), and
// ForceMovement (forceMovement != null). The interface
// term reads >= 0 where TS reads > 0: -1 is "none open"
// on both sides and 0 is never a real open main
// interface, so the readings agree on production state.
// Content that
// must not start mid-modal (the PrayerUnlocks scroll
// Read flow) gates on this. A nil player reads busy
// (fail closed).
func PlayerBusy(p *Player) bool {
	if p == nil {
		return true
	}
	if p.GetInterfaceId() >= 0 {
		return true
	}
	if p.Skills() == nil || p.Skills().CurrentLevel(SkillHitpoints) <= 0 {
		return true
	}
	if p.NeedsPlacement {
		return true
	}
	if p.Teleporting() {
		return true
	}
	if p.Status() != PlayerStatusNone {
		return true
	}
	if p.ForceMovement() != nil {
		return true
	}
	return false
}

// wildernessLevelFor is the player's Wilderness level
// (Wilderness.levelAt, Wilderness.ts:53-66) at their
// tile. A nil player, or a player with no Wilderness
// installed, reads 0.
func wildernessLevelFor(p *Player) int {
	if p == nil {
		return 0
	}
	wilderness := p.areaManager.Wilderness()
	if wilderness == nil {
		return 0
	}
	loc := p.Location()
	return wilderness.LevelAt(loc.X, loc.Y)
}

// teleportRightsIsDeveloper reports whether p is a
// DEVELOPER for the Wilderness-level exemption
// (TeleportHandler.checkReqs). With no rights source
// installed no player is a developer.
func teleportRightsIsDeveloper(p *Player) bool {
	if TeleportRightsSource == nil {
		return false
	}
	return TeleportRightsSource(p) == RightsDeveloper
}

// CheckTeleportReqs is TeleportHandler.checkReqs
// (TeleportHandler.ts:214-243): busy → Wilderness
// level → TeleBlock → movement-blocked → destination
// allowed. False sends the refusal line (except the
// movement-blocked refusal, which TS sends nothing
// for).
//
// RESIDUAL — TeleBlock clear: when the block is active
// and the player is outside the Wilderness the block
// is stopped, but the effect-timer clear frame
// (sendEffectTimer(0, EffectTimer.TELE_BLOCK)) is NOT
// sent: Go has no SendEffectTimer seam
// (combat_spells.go TeleBlockApply comment, Phase 29
// gap). The block itself clears; only the timer frame
// is missing.
//
// The PvP-tagged-world bot exemption
// (hasGlobalWorldTag("pvp")) is live since Phase 203:
// player bots skip the Wilderness-level gate below on a
// PvP world (game.HasGlobalWorldTag).
func CheckTeleportReqs(player *Player, destination Location, wildernessLevelLimit int, spellName string) bool {
	return CheckTeleportPlayerReqs(player, wildernessLevelLimit) &&
		DestinationAllowed(player, destination, wildernessLevelLimit, spellName)
}

// CheckTeleportPlayerReqs is TeleportHandler.playerReqs
// (TeleportHandler.ts:224-247): CheckTeleportReqs' own
// player checks (busy, Wilderness level, TeleBlock,
// blocked movement) without asking content about the
// destination — for an escape content allows where
// teleports are refused (the ring of life for a Hardcore
// Group Ironman in a minigame). The residuals above apply.
func CheckTeleportPlayerReqs(player *Player, wildernessLevelLimit int) bool {
	if player == nil {
		return false
	}
	if PlayerBusy(player) {
		player.SendMessage("You cannot do that right now.")
		return false
	}

	if player.inWilderness() && wildernessLevelFor(player) > wildernessLevelLimit &&
		!teleportRightsIsDeveloper(player) &&
		!(player.IsBot && HasGlobalWorldTag("pvp")) {
		player.SendMessage(fmt.Sprintf("You must be below level %d of Wilderness to use teleportation.", wildernessLevelLimit))
		return false
	}

	if TeleBlockIsBlocked(player) {
		if player.inWilderness() {
			player.SendMessage(TeleBlockAttemptMessage(player))
			return false
		}
		TeleBlockRemove(player)
		// SendEffectTimer gap: see the function comment.
	}

	if queue := player.MovementQueue(); queue != nil && queue.IsMovementBlocked() {
		return false
	}

	return true
}

// DestinationAllowed is TeleportHandler.
// destinationAllowed (TeleportHandler.ts:252-270):
// whether content lets the player go to destination
// ("teleport:can-start", the area's canTeleport, the
// plugins' onCanTeleport), with no side effects and
// none of CheckTeleportReqs' own checks. The area's
// answer wins when it has one; otherwise the
// onCanTeleport gate's; silence is allowed.
func DestinationAllowed(player *Player, destination Location, wildernessLevelLimit int, spellName string) bool {
	if player == nil {
		return false
	}
	restriction := &TeleportCanStartPayload{
		Player:               player,
		Destination:          destination,
		WildernessLevelLimit: wildernessLevelLimit,
		SpellName:            spellName,
	}
	emitPlayerEvent(player, TeleportCanStartEventName, restriction)
	if restriction.Allow != nil && !*restriction.Allow {
		return false
	}

	if area := player.Area(); area != nil {
		if answer := area.CanTeleport(player, wildernessLevelLimit, destination); answer != nil {
			return *answer
		}
	}
	if OnCanTeleport != nil {
		if answer := OnCanTeleport(player, wildernessLevelLimit, destination, spellName); answer != nil {
			return *answer
		}
	}
	return true
}

// OnTeleporting is TeleportHandler.onTeleporting
// (TeleportHandler.ts:208-212): stop the skilling
// action, close the interfaces, reset combat. Called at
// the cast and again on the landing tick.
func OnTeleporting(player *Player) {
	if player == nil {
		return
	}
	if skills := player.Skills(); skills != nil {
		skills.StopSkillable()
	}
	if sender := player.dialogueSender(); sender != nil {
		sender.SendInterfaceRemoval()
	}
	if combat := player.GetCombat(); combat != nil {
		combat.Reset()
	}
}

// teleportTaskState is one TeleportTask
// (TeleportHandler.ts:19-80): the player, the target,
// the type, the arrival/middle callbacks, the tick
// counter, and the release guard. The from tile and
// instance flag are captured at the cast, for
// "teleport:landed".
type teleportTaskState struct {
	player       *Player
	target       Location
	typ          TeleportType
	from         Location
	fromInstance bool
	onArrival    func()
	onMiddle     func()
	tick         int
	released     bool
}

// release ends the teleport's hold on the player
// (TeleportTask.release, TeleportHandler.ts:72-80);
// also runs if the task is stopped early (OnStop).
// Idempotent.
func (s *teleportTaskState) release() {
	if s == nil || s.released {
		return
	}
	s.released = true
	if s.player == nil {
		return
	}
	if queue := s.player.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
		queue.Reset(true)
	}
	s.player.ResetClickDelay()
	if combat := s.player.GetCombat(); combat != nil {
		combat.SetUntargetable(false)
	}
	s.player.SetTeleporting(false)
}

// execute is TeleportTask.execute
// (TeleportHandler.ts:35-67): step 0 runs on the cast
// tick (the task is Immediate), step n on the cast's
// tick + n. The middle animation/graphic (and
// onMiddle) run at startTick-2; the move, the end
// animation/graphic, the release, "teleport:landed"
// and onArrival run at startTick; a repeat-end type
// sends the end animation again the tick after and
// then stops. True stops the task.
func (s *teleportTaskState) execute(cycle int64) bool {
	data := teleportTypeDataFor(s.typ)
	switch {
	case s.tick == data.startTick-2:
		playTeleportAnimation(&s.player.Mobile, data.middleAnim)
		playTeleportGraphic(&s.player.Mobile, data.middleGraphic)
		if s.onMiddle != nil {
			s.onMiddle()
		}
	case s.tick == data.startTick:
		OnTeleporting(s.player)
		playTeleportAnimation(&s.player.Mobile, data.endAnim)
		playTeleportGraphic(&s.player.Mobile, data.endGraphic)
		if data.busy {
			sendTeleportVarbit(s.player, TeleportBusyVarbit, 0)
		}
		MovePlayerTo(s.player, s.target)
		// The player is free on landing (OSRS clears
		// varbit busy that tick): walking, being attacked
		// and clicking work again at once.
		s.release()
		emitPlayerEvent(s.player, TeleportLandedEventName, &TeleportLandedPayload{
			Player:       s.player,
			From:         s.from,
			FromInstance: s.fromInstance,
			To:           s.target,
		})
		if s.onArrival != nil {
			s.onArrival()
		}
		if !data.repeatEndAnimation {
			return true
		}
	case s.tick == data.startTick+1:
		// Only reached with repeatEndAnimation: the reset
		// is sent again the tick after arrival.
		playTeleportAnimation(&s.player.Mobile, data.endAnim)
		return true
	}
	s.tick++
	return false
}

// Teleport is TeleportHandler.teleport
// (TeleportHandler.ts:160-191): the start of a teleport
// — block movement, onTeleporting, the start
// animation/graphic, untargetable + teleporting, the
// cast sound (an area sound when the type has a range),
// the busy varbit, and the TeleportTask. It returns the
// task, scheduled on the installed TaskManager (see
// SetTeleportTaskSubmit). A nil player, or no installed
// scheduler, returns nil without starting anything
// (fail closed: a started teleport with no task would
// hold the player forever).
//
// The caller owns nothing after the call: the task
// lands the player, releases the hold, and stops
// itself; a task stopped early releases through OnStop.
// Teleport runs on the tick goroutine, like every
// TaskManager.Schedule caller.
func Teleport(player *Player, target Location, typ TeleportType, onArrival, onMiddle func()) *Task {
	if player == nil || teleportTaskSubmit == nil {
		return nil
	}
	data := teleportTypeDataFor(typ)
	if queue := player.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
		queue.Reset(true)
	}
	OnTeleporting(player)
	playTeleportAnimation(&player.Mobile, data.startAnim)
	playTeleportGraphic(&player.Mobile, data.startGraphic)
	if combat := player.GetCombat(); combat != nil {
		combat.SetUntargetable(true)
	}
	player.SetTeleporting(true)
	sound := SoundTeleport
	if data.soundSet {
		sound = data.sound
	}
	if data.areaSoundRange > 0 {
		PlayAreaSoundAt(player, sound, data.areaSoundRange)
	} else {
		SendSound(player, sound)
	}
	if data.busy {
		sendTeleportVarbit(player, TeleportBusyVarbit, 1)
	}
	state := &teleportTaskState{
		player:       player,
		target:       target,
		typ:          typ,
		from:         player.Location(),
		fromInstance: player.PrivateArea() != nil,
		onArrival:    onArrival,
		onMiddle:     onMiddle,
	}
	task := NewTask(1, func(cycle int64) bool { return state.execute(cycle) })
	task.Name = "TeleportTask"
	task.Key = player
	// Immediate: step 0 runs at Schedule, on the cast
	// tick (TeleportType.ts: the task runs step 0 on the
	// click and step n on the click's tick + n).
	task.Immediate = true
	task.OnStop = state.release
	teleportTaskSubmit(task)
	player.ResetClickDelay()
	return task
}

// TeleportConfirmOptions are ConfirmTeleport's options
// (TeleportHandler.ts confirm): Refused runs instead of
// go on a no or a failed check; Item is what the
// teleport spends — an item id the player must still
// carry, or the Item itself for one with charges. Nil
// Item means the teleport spends no item (a spell's
// runes are paid by the cast, not here).
type TeleportConfirmOptions struct {
	Refused func()
	Item    any
}

// ConfirmTeleport is TeleportHandler.confirm
// (TeleportHandler.ts:192-224): a teleport the player
// chose, once CheckTeleportReqs has passed and before
// anything is used up — content may ask first
// ("teleport:confirm"). go runs at once when nothing
// asks; after a question it runs on the player's yes,
// once Recheck passes again. go receives the item the
// player carries at the yes (a copy if they wore or
// removed it meanwhile); for an id it receives nil.
func ConfirmTeleport(player *Player, destination Location, goFunc func(item *Item), wildernessLevelLimit int, opts TeleportConfirmOptions) {
	if player == nil || goFunc == nil {
		return
	}
	var current *Item
	itemID := 0
	switch v := opts.Item.(type) {
	case nil:
	case int:
		itemID = v
	case Item:
		itemID = v.ID()
		carried := v
		current = &carried
	case *Item:
		if v != nil {
			itemID = v.ID()
			current = v
		}
	}
	request := &TeleportConfirmRequest{Player: player, Destination: destination}
	request.Proceed = func() { goFunc(current) }
	request.Recheck = func() bool {
		if opts.Item != nil {
			found, ok := carriedTeleportItem(player, opts.Item, itemID)
			if !ok {
				player.SendMessage("You no longer have the item you were teleporting with.")
				return false
			}
			if found != nil {
				current = found
			}
		}
		return CheckTeleportReqs(player, destination, wildernessLevelLimit, "")
	}
	request.Refused = func() {
		if opts.Refused != nil {
			opts.Refused()
		}
	}
	emitPlayerEvent(player, TeleportConfirmEventName, request)
	if !request.Handled {
		request.Proceed()
	}
}

// carriedTeleportItem is TeleportHandler.carriedNow
// (TeleportHandler.ts:226-232): for an id, whether the
// player carries one; for an Item, that item (or one
// with its id); false if neither. Go items are values,
// so the Item form degrades to an id lookup returning
// a fresh Item with the id — charge state has no Go
// carrier yet, and no caller in this phase passes an
// Item (tablets pass ids).
func carriedTeleportItem(player *Player, item any, itemID int) (*Item, bool) {
	if player == nil || itemID <= 0 {
		return nil, false
	}
	carries := false
	if inv := player.Inventory(); inv != nil {
		for _, carried := range inv.Items() {
			if carried.ID() == itemID {
				carries = true
				break
			}
		}
	}
	if !carries {
		if equipment := player.Equipment(); equipment != nil {
			for _, carried := range equipment.Items() {
				if carried.ID() == itemID {
					carries = true
					break
				}
			}
		}
	}
	if !carries {
		return nil, false
	}
	switch item.(type) {
	case int:
		return nil, true
	default:
		found := NewItem(itemID, 1)
		return &found, true
	}
}

// DropWarningRequest is the "item:drop-warning" payload
// (DropItemPacketListener.ts:96-102): before an item lands
// on the floor, a plugin may ask first. A handler whose
// warning is not in Answered and which finds Warned false
// sets Warned and asks; on the player's yes it calls
// Proceed(name), which drops again with name answered (so
// the next warning can ask); Proceed("") confirms all.
// When no handler warns, the drop proceeds.
type DropWarningRequest struct {
	Player   *Player
	Item     Item
	ItemID   int
	Slot     int
	Answered []string
	Warned   bool
	Proceed  func(name string)
}

// ItemDropPolicyRequest is the onItemDropPolicy payload
// (PluginItemDropEvent, PluginTypes.ts:846-854): before a
// dropped item lands, the drop listener offers it to the
// policy hooks (DropItemPacketListener.ts:76-92). A hook
// that sets Handled owns the drop; a hook that clears
// DropToGround lets the drop proceed (slot cleared,
// item:discarded emitted) but keeps the item off the
// floor. The type lives here because the listeners
// package builds it and must not import plugins — the
// DropWarningRequest precedent; plugins.ItemDropEvent
// aliases it.
type ItemDropPolicyRequest struct {
	Player       *Player
	InterfaceID  int
	Item         Item
	ItemID       int
	Slot         int
	DropToGround bool
	Handled      bool
}

// ItemDiscardedEvent is the "item:discarded" payload
// (DropItemPacketListener.ts:88, 116): the player and the
// item that left their inventory by dropping (or by a
// policy hook consuming it).
type ItemDiscardedEvent struct {
	Player *Player
	Item   Item
}

// ItemDiscardedEventName is "item:discarded".
const ItemDiscardedEventName = "item:discarded"

// DropWarningEventName is "item:drop-warning"
// (DropItemPacketListener.ts:103).
const DropWarningEventName = "item:drop-warning"

package areas

import (
	"fmt"
	"math"
	"sync"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// FossilIslandUnderwater (295) + fossilislandunderwater/Tears
// (239) + Training (127), data in fossilunderwater_data.go.
// Rowboats between the camp, north shore and small island;
// the small island's boat dives to the sea floor, where an
// oxygen bar drains unless breathing gear is worn and
// drowning loses 10-20 mermaid's tears. Underwater Agility
// and Thieving tears (one owner-only open chest/clam per
// diver, hint arrow, search rolls, pufferfish puff) and
// Mairin's Training exchange are ported in full.
//
// Named gaps: upstream's own not-done items stay not done
// (air bubbles refilling oxygen, the "Your hands are full."
// swim prompt, the open animation on nearby chests/clams at
// each opening, the depuffed fish swimming off, the barge
// routes). Go's session has no SendObjectAnimation, so the
// clam-shut animation (7673) the tick before a spot closes
// is sent only through the optional sender seam and is a
// no-op in production. The drift-net cavern sits inside the
// underwater box, so divers there get oxygen/tears here, but
// entering it stays fail-closed in hunter/driftnets.go
// (driftNetEnter: no private-area anchor/shoal cloning seam);
// FossilUnderwaterDiving / ChangeFossilUnderwaterOxygen are
// exported for that wiring. Underwater obstacles/holes are
// the agility package's shortcuts, not this plugin.

const (
	fossilUWOxygenVarbit    = 5811 // fossil_underwater_oxygen
	fossilUWOverlayUID      = (161 << 16) | 1
	fossilUWUnderwaterGroup = 609 // fossil_underwater
	fossilUWWatOverlayUID   = (fossilUWUnderwaterGroup << 16) | 2
	fossilUWShallowWater    = 169 // underwater_shallow
	fossilUWBubblesGraphic  = 603 // 100_pirate_bubbles_spotanim
	fossilUWMoveTicks       = 2

	fossilUWNoDiveWarningAttr = "fossil-island:no-dive-warning"
	fossilUWSeaFoundAttr      = "fossil-island:sea-found"

	fossilUWNoGearLine    = "Hmm, it would be easier if I had some method of breathing under water."
	fossilUWNoWarningMsg  = "Speak to Mairin if you ever want to re-enable the warning."
	fossilUWSeaFoundMsg   = "Now you have discovered this area, you'll be able to row here directly from the camp!"
	fossilUWDrownMsg      = "You run out of oxygen and are dragged back to the surface."
	fossilUWFullMsg       = "You don't have enough inventory space."
	fossilUWClosedMsg     = "You'll have to wait for the next chest or clam to open."
	fossilUWNibbleMsg     = "You jerk back as something nibbles your hand."
	fossilUWNibbleBreath  = "You jerk back as something nibbles your hand and lose some breath."
	fossilUWFoundLine     = "Thanks, you should be able to get some tears from the next chest!"
	fossilUWPuffMsg       = "You depuff the pufferfish, restoring some of your puff."
	fossilUWNoneTearsMsg  = "You don't have any glistening tears to exchange."
	fossilUWChatHappy     = 568 // chathap2
	fossilUWClamShutAnim  = 7673
	fossilUWSearchSteal   = 7707
	fossilUWSearchFail    = 7708
	fossilUWSearchSuccess = 7709
	fossilUWSearchFailEnd = 7710
	fossilUWSearchSound   = 73
	fossilUWPuffAnim      = 7701
	fossilUWHintVarbit    = 14192 // current_hint_arrow
	fossilUWHintOn        = 6
	fossilUWHintWest      = 3
	fossilUWHintHeight    = 128
	fossilUWTrainingGroup = 287 // fossil_underwater_training
)

// Swim render animations: stand, turn, walk, turn around,
// turn right, turn left, run.
var fossilUWSwimAnimations = []int{3418, 3415, 3415, 3415, 3415, 3415, 3415}

// Optional session extensions, asserted per capability so a
// missing one degrades alone (batch4a precedent).
type fossilUWSubSender interface {
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
}

type fossilUWVarpSender interface{ SendVarp(id, value int) }

type fossilUWObjectSender interface {
	SendObject(id, x, y, z, typ, face int)
}

type fossilUWObjAnimSender interface {
	SendObjectAnimation(objID, x, y, z, objType, objFace, animID int)
}

type fossilUWSoundSender interface {
	SendSoundEffect(soundID, loopType, delay, volume int)
}

type fossilUWPacketSender interface{ SendPacket(data []byte) }

type fossilUWInterfaceSender interface{ SendInterface(id int) }

// fossilUWCtx is this plugin's own state (batch4a precedent:
// the shared areas state cannot grow fields from a new file).
type fossilUWCtx struct {
	*state

	mu     sync.Mutex
	divers map[*game.Player]*fossilUWDiver
	tickOn bool
	busy   func(*game.Player) bool // ObstacleRunner.isBusy
}

var fossilUWShared = &fossilUWCtx{
	divers: map[*game.Player]*fossilUWDiver{},
	busy:   agility.IsBusy,
}

func newFossilUWCtx(s *state) *fossilUWCtx {
	return &fossilUWCtx{
		state:  s,
		divers: map[*game.Player]*fossilUWDiver{},
		busy:   agility.IsBusy,
	}
}

// fossilUWDiver is one underwater player: oxygen plus the
// Tears state.
type fossilUWDiver struct {
	oxygen     int
	drainTicks int
	tears      fossilUWTearsState
}

// fossilUWTearsState is Tears' per-player state.
type fossilUWTearsState struct {
	ticks     int
	found     bool
	spent     *game.GameObject
	searching bool
	searched  bool
	spot      *fossilUWSpot
	object    *game.GameObject
	closesAt  int
	opensAt   int
	hasOpens  bool
}

// FossilUnderwaterDiving reports whether the player is
// underwater with a live oxygen bar (Tears' shared.isDiving).
func FossilUnderwaterDiving(p *game.Player) bool {
	return fossilUWShared.diver(p) != nil
}

// ChangeFossilUnderwaterOxygen adds delta to the player's
// oxygen, clamped to the bar, and resends it; a no-op for a
// player who is not diving (shared.changeOxygen).
func ChangeFossilUnderwaterOxygen(p *game.Player, delta int) {
	fossilUWShared.changeOxygen(p, delta)
}

func (c *fossilUWCtx) diver(p *game.Player) *fossilUWDiver {
	if p == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.divers[p]
}

// later runs fn ticks from now, only while still registered;
// with no task manager it runs at once rather than stranding
// the player mid-flow (batch4aLater precedent).
func (c *fossilUWCtx) later(p *game.Player, ticks int, fn func()) {
	run := func() {
		if p == nil || p.IsRegistered() {
			fn()
		}
	}
	if c.taskManager() == nil {
		run()
		return
	}
	c.after(max(1, ticks), run)
}

func fossilUWIsUnderwater(loc game.Location) bool {
	return loc.Z == fossilUWPlane &&
		loc.X >= fossilUWMinX && loc.X <= fossilUWMaxX &&
		loc.Y >= fossilUWMinY && loc.Y <= fossilUWMaxY
}

func fossilUWBreathingGear(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	equipment := p.Equipment()
	return equipment.Contains(fossilUWMedallionDeepID) ||
		(equipment.Contains(fossilUWFishbowlHelmetID) &&
			equipment.Contains(fossilUWDivingApparatusID))
}

// travel fades out, moves after MOVE_TICKS and fades back in
// (the sea floor's overlay replaces the fade).
func (c *fossilUWCtx) travel(p *game.Player, to game.Location) {
	fade(p, true, 255)
	c.later(p, fossilUWMoveTicks, func() {
		game.MovePlayerTo(p, to)
		// Upstream enters/leaves via the map-square change the
		// move fires; calling followWater here too is idempotent
		// and covers moves the world hook does not see.
		c.followWater(p)
		if fossilUWIsUnderwater(p.Location()) {
			return
		}
		fade(p, false, 255)
		c.later(p, fossilUWMoveTicks, func() {
			if c.diver(p) == nil {
				closeFade(p)
			}
		})
	})
}

func (c *fossilUWCtx) row(p *game.Player, destination string) {
	dest, ok := fossilUWDestinations[destination]
	if !ok {
		return
	}
	p.SendMessage(dest.message)
	if destination == "sea" && !attrBool(p, fossilUWSeaFoundAttr) {
		p.SetAttribute(fossilUWSeaFoundAttr, true)
		p.SendMessage(fossilUWSeaFoundMsg)
	}
	c.travel(p, dest.to)
}

func (c *fossilUWCtx) descend(p *game.Player) {
	c.travel(p, fossilUWArrival)
}

func (c *fossilUWCtx) stopWarning(p *game.Player) {
	p.SetAttribute(fossilUWNoDiveWarningAttr, true)
	p.SendMessage(fossilUWNoWarningMsg)
	c.descend(p)
}

func (c *fossilUWCtx) showPrompt(p *game.Player, title string, options []batch4aPromptOption) bool {
	if c.prompt == nil {
		return false
	}
	pairs := make([]any, 0, len(options)*2)
	for _, option := range options {
		run := option.run
		pairs = append(pairs, option.label, plugins.PromptCallback(
			func(*game.Player, int, string) { run() }))
	}
	return c.prompt(p, title, pairs...)
}

func (c *fossilUWCtx) warnBeforeDiving(p *game.Player) {
	say(p, []dialogueLine{{player: true, text: fossilUWNoGearLine}},
		func(index int) game.Dialogue {
			return game.NewActionDialogue(index, game.DialogueActionFunc(func() {
				c.showPrompt(p, "Dive without diving gear?", []batch4aPromptOption{
					{"Yes, dive anyway.", func() { c.descend(p) }},
					{"Yes, dive anyway, and don't ask this again.", func() { c.stopWarning(p) }},
					{"No.", func() {}},
				})
			}))
		})
}

func (c *fossilUWCtx) dive(p *game.Player) bool {
	if fossilUWBreathingGear(p) || attrBool(p, fossilUWNoDiveWarningAttr) {
		c.descend(p)
	} else {
		c.warnBeforeDiving(p)
	}
	return true
}

func (c *fossilUWCtx) boatMenu(event *plugins.ObjectInteractionEvent) bool {
	boat, ok := fossilUWBoatIDs[event.ObjectID]
	if !ok {
		return false
	}
	p := event.Player
	var options []batch4aPromptOption
	for _, route := range fossilUWBoats[boat] {
		// The camp boat only rows out to sea once discovered.
		if boat == "camp" && route.to == "sea" && !attrBool(p, fossilUWSeaFoundAttr) {
			continue
		}
		to := route.to
		options = append(options, batch4aPromptOption{route.label, func() {
			if to == "dive" {
				c.dive(p)
			} else {
				c.row(p, to)
			}
		}})
	}
	options = append(options, batch4aPromptOption{"Cancel.", func() {}})
	c.showPrompt(p, "Select an option", options)
	return true
}

func (c *fossilUWCtx) boatDive(event *plugins.ObjectInteractionEvent) bool {
	if fossilUWBoatIDs[event.ObjectID] != "diving" {
		return false
	}
	return c.dive(event.Player)
}

// climbRope claims the anchor rope from Ladders: bubbles,
// then up to the small island after MOVE_TICKS.
func (c *fossilUWCtx) climbRope(payload any) {
	req, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || req == nil || req.ObjectID != fossilUWAnchorRopeID || req.Player == nil {
		return
	}
	req.Handled = true
	p := req.Player
	p.PerformGraphic(fossilUWBubblesGraphic, 0, 0)
	c.later(p, fossilUWMoveTicks, func() {
		game.MovePlayerTo(p, fossilUWSurface)
		c.followWater(p)
	})
}

func (c *fossilUWCtx) sendOxygen(p *game.Player, diver *fossilUWDiver) {
	sendVarbit(p, fossilUWOxygenVarbit, diver.oxygen)
}

func (c *fossilUWCtx) changeOxygen(p *game.Player, change int) {
	diver := c.diver(p)
	if diver == nil {
		return
	}
	diver.oxygen = max(0, min(fossilUWOxygenMax, diver.oxygen+change))
	c.sendOxygen(p, diver)
}

func fossilUWSwim(p *game.Player, swimming bool) {
	if swimming {
		p.SetRenderAnimations(fossilUWSwimAnimations)
	} else {
		p.SetRenderAnimations(nil)
	}
}

func (c *fossilUWCtx) enterWater(p *game.Player) {
	fossilUWSwim(p, true)
	diver := &fossilUWDiver{oxygen: fossilUWOxygenMax}
	c.mu.Lock()
	c.divers[p] = diver
	c.mu.Unlock()
	if snd, ok := p.Session.(fossilUWSubSender); ok && p.Session != nil {
		snd.SendSubInterface(fossilUWOverlayUID, fossilUWUnderwaterGroup, 1)
		snd.SendSubInterface(fossilUWWatOverlayUID, fossilUWShallowWater, 1)
	}
	c.sendOxygen(p, diver)
	c.tearsEnter(p, diver)
}

func (c *fossilUWCtx) leaveWater(p *game.Player) {
	c.mu.Lock()
	diver, ok := c.divers[p]
	if ok {
		delete(c.divers, p)
	}
	c.mu.Unlock()
	if !ok {
		return
	}
	c.tearsLeave(p, diver)
	if !p.IsRegistered() {
		return
	}
	fossilUWSwim(p, false)
	if snd, ok := p.Session.(fossilUWSubSender); ok && p.Session != nil {
		snd.CloseSubInterface(fossilUWOverlayUID)
	}
}

// drown: no damage; 10-20 mermaid's tears carried are lost,
// and the player wakes on the small island.
func (c *fossilUWCtx) drown(p *game.Player) {
	held := p.Inventory().GetAmount(fossilUWMermaidsTearID)
	lost := min(held, c.rollRange(fossilUWDrownTearsMin, fossilUWDrownTearsMax))
	if lost > 0 {
		p.Inventory().DeleteNumber(fossilUWMermaidsTearID, lost)
		p.Inventory().RefreshItems()
	}
	p.SendMessage(fossilUWDrownMsg)
	c.leaveWater(p)
	game.MovePlayerTo(p, fossilUWSurface)
}

func (c *fossilUWCtx) breathe(p *game.Player, diver *fossilUWDiver) {
	if fossilUWBreathingGear(p) {
		if diver.oxygen != fossilUWOxygenMax {
			diver.oxygen = fossilUWOxygenMax
			c.sendOxygen(p, diver)
		}
		return
	}
	// Out of air: drown on the first tick not mid-swim through
	// an obstacle or hole, not just on the drain cadence.
	if diver.oxygen == 0 {
		if !c.busy(p) {
			c.drown(p)
		}
		return
	}
	diver.drainTicks++
	if diver.drainTicks < fossilUWOxygenEvery {
		return
	}
	diver.drainTicks = 0
	diver.oxygen = max(0, diver.oxygen-fossilUWOxygenDrain)
	c.sendOxygen(p, diver)
	if diver.oxygen == 0 && !c.busy(p) {
		c.drown(p)
	}
}

func (c *fossilUWCtx) underwaterTick() {
	c.mu.Lock()
	players := make([]*game.Player, 0, len(c.divers))
	for p := range c.divers {
		players = append(players, p)
	}
	c.mu.Unlock()
	for _, p := range players {
		diver := c.diver(p)
		if diver == nil {
			continue
		}
		if !p.IsRegistered() {
			c.mu.Lock()
			delete(c.divers, p)
			c.mu.Unlock()
			c.tearsLeave(p, diver)
			continue
		}
		if hitpointsOf(p) > 0 {
			c.breathe(p, diver)
		}
		if c.diver(p) == diver {
			c.tearsTick(p, diver)
		}
	}
}

// followWater tracks the sea floor per map square (the
// drift-net area is a private instance, so it cannot be an
// Area players stay in).
func (c *fossilUWCtx) followWater(p *game.Player) {
	if p == nil {
		return
	}
	loc := p.Location()
	inSquare := loc.X>>6 >= fossilUWMinX>>6 && loc.X>>6 <= fossilUWMaxX>>6 &&
		loc.Y>>6 >= fossilUWMinY>>6 && loc.Y>>6 <= fossilUWMaxY>>6
	below := inSquare && fossilUWIsUnderwater(loc)
	if below && c.diver(p) == nil {
		c.enterWater(p)
	} else if !below {
		c.leaveWater(p)
	}
}

func (c *fossilUWCtx) logout(p *game.Player) {
	c.mu.Lock()
	diver, ok := c.divers[p]
	if ok {
		delete(c.divers, p)
	}
	c.mu.Unlock()
	if ok {
		c.tearsLeave(p, diver)
	}
}

// --- Tears (Underwater Agility and Thieving) ---

func fossilUWSpotObject(spot *fossilUWSpot, open bool, owner *game.Player) *game.GameObject {
	openID, closedID := spot.ids()
	id := closedID
	if open {
		id = openID
	}
	object := game.NewGameObject(id, spot.location(), 10, spot.face, nil)
	if owner != nil {
		object.SetOwner(owner)
	}
	return object
}

func fossilUWSendHint(p *game.Player, spot *fossilUWSpot) {
	sendVarbit(p, fossilUWHintVarbit, 0)
	sendVarbit(p, fossilUWHintVarbit, fossilUWHintOn)
	if snd, ok := p.Session.(fossilUWPacketSender); ok && p.Session != nil {
		snd.SendPacket(protocol.EncodeHintArrow(0, 0, 0, 0, 0))
		snd.SendPacket(protocol.EncodeHintArrow(2, spot.x, spot.y,
			fossilUWHintHeight, (fossilUWHintWest<<2)|(fossilUWPlane&0x03)))
	}
}

func (c *fossilUWCtx) tearsOpen(p *game.Player, diver *fossilUWDiver) {
	tears := &diver.tears
	tears.spot = &fossilUWSpots[c.pickIndex(len(fossilUWSpots))]
	tears.object = fossilUWSpotObject(tears.spot, true, p)
	tears.searched = false
	tears.closesAt = tears.ticks + fossilUWTearsOpenTicks
	tears.hasOpens = false
	if objects := c.objectManager(); objects != nil {
		objects.Register(tears.object, true)
	}
	fossilUWSendHint(p, tears.spot)
}

// tearsClose returns the spot to the cache's closed loc: the
// owned open one goes and the closed one is sent in its place.
func (c *fossilUWCtx) tearsClose(p *game.Player, diver *fossilUWDiver, clear bool) {
	tears := &diver.tears
	if tears.object == nil {
		return
	}
	if objects := c.objectManager(); objects != nil {
		objects.Deregister(tears.object, true)
	}
	if p.IsRegistered() && p.Session != nil {
		if snd, ok := p.Session.(fossilUWObjectSender); ok {
			_, closedID := tears.spot.ids()
			loc := tears.spot.location()
			snd.SendObject(closedID, loc.X, loc.Y, loc.Z, 10, tears.spot.face)
		}
	}
	tears.object = nil
	tears.opensAt = tears.ticks + fossilUWTearsGapTicks
	tears.hasOpens = true
	if clear && p.IsRegistered() {
		sendVarbit(p, fossilUWHintVarbit, 0)
		if snd, ok := p.Session.(fossilUWPacketSender); ok && p.Session != nil {
			snd.SendPacket(protocol.EncodeHintArrow(0, 0, 0, 0, 0))
		}
	}
}

// tearsFind is the dive's first search: the found lines, no
// tears, and that opening is spent.
func (c *fossilUWCtx) tearsFind(p *game.Player, diver *fossilUWDiver) {
	tears := &diver.tears
	tears.found = true
	tears.spent = tears.object
	p.SendMessage(fmt.Sprintf(
		"You have successfully found an open %s; the mermaids will reward you from now on.",
		tears.spot.kind()))
	say(p, []dialogueLine{{
		npcID: fossilUWMairinID, text: fossilUWFoundLine, anim: fossilUWChatHappy,
	}}, nil)
}

func (c *fossilUWCtx) tearsEnter(p *game.Player, diver *fossilUWDiver) {
	diver.tears = fossilUWTearsState{opensAt: 0, hasOpens: true}
	c.tearsOpen(p, diver)
}

func (c *fossilUWCtx) tearsLeave(p *game.Player, diver *fossilUWDiver) {
	c.tearsClose(p, diver, true)
}

func (c *fossilUWCtx) tearsTick(p *game.Player, diver *fossilUWDiver) {
	tears := &diver.tears
	tears.ticks++
	switch {
	case tears.object != nil && tears.ticks >= tears.closesAt:
		c.tearsClose(p, diver, false)
	case tears.object == nil && tears.hasOpens && tears.ticks >= tears.opensAt:
		c.tearsOpen(p, diver)
	case tears.object != nil && tears.ticks%fossilUWTearsHintTicks == 0:
		fossilUWSendHint(p, tears.spot)
	}
	if tears.object != nil && tears.ticks == tears.closesAt-1 && p.Session != nil {
		if snd, ok := p.Session.(fossilUWObjAnimSender); ok {
			loc := tears.spot.location()
			snd.SendObjectAnimation(tears.object.ID(), loc.X, loc.Y, loc.Z,
				10, tears.spot.face, fossilUWClamShutAnim)
		}
	}
}

// fossilUWSearchChance is the OSRS skilling roll over levels
// 1-99 (low 30 / high 40: 12.1% at 1 rising to 16.0% at 99).
func fossilUWSearchChance(low, high, level int) float64 {
	capped := max(1, min(99, level))
	return (1 + math.Floor(float64(low*(99-capped))/98+
		float64(high*(capped-1))/98+0.5)) / 256
}

func fossilUWHasRoom(p *game.Player) bool {
	for _, id := range []int{fossilUWGlisteningTearID, fossilUWMermaidsTearID} {
		if p.Inventory().GetAddableAmount(game.NewItem(id, 1)) <= 0 {
			return false
		}
	}
	return true
}

func (c *fossilUWCtx) tearsReward(p *game.Player, diver *fossilUWDiver) {
	p.PerformAnimation(fossilUWSearchSuccess, 0)
	if snd, ok := p.Session.(fossilUWSoundSender); ok && p.Session != nil {
		snd.SendSoundEffect(fossilUWSearchSound, 1, 0, 1)
	}
	p.Inventory().Adds(fossilUWGlisteningTearID, 1)
	p.Inventory().Adds(fossilUWMermaidsTearID, 1)
	p.Inventory().RefreshItems()
	p.Skills().AddExperiences(game.SkillAgility, fossilUWTearsXPTenths)
	p.Skills().AddExperiences(game.SkillThieving, fossilUWTearsXPTenths)
	diver.tears.searched = true
}

// tearsNibble is a miss: the fail now, and a tick later its
// end with the nibble line; searching again only after.
func (c *fossilUWCtx) tearsNibble(p *game.Player, diver *fossilUWDiver) {
	p.PerformAnimation(fossilUWSearchFail, 0)
	tears := &diver.tears
	c.later(p, 1, func() {
		tears.searching = false
		p.PerformAnimation(fossilUWSearchFailEnd, 0)
		breath := c.rand() < fossilUWTearsBreathChance
		if breath {
			p.SendTypedMessage(spamChatType, fossilUWNibbleBreath, "")
			if c.diver(p) == diver {
				c.changeOxygen(p, -fossilUWTearsBreathLoss)
			}
		} else {
			p.SendTypedMessage(spamChatType, fossilUWNibbleMsg, "")
		}
	})
}

func (c *fossilUWCtx) tearsResolveSearch(p *game.Player, diver *fossilUWDiver, object *game.GameObject) {
	tears := &diver.tears
	if c.diver(p) != diver || tears.object != object {
		tears.searching = false
		return
	}
	level := p.Skills().CurrentLevel(game.SkillThieving)
	chance := fossilUWSearchChance(fossilUWTearsSearchLow, fossilUWTearsSearchHigh, level)
	if !tears.searched || c.rand() < chance {
		tears.searching = false
		c.tearsReward(p, diver)
	} else {
		c.tearsNibble(p, diver)
	}
}

func (c *fossilUWCtx) tearsSearch(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	diver := c.diver(p)
	if diver == nil {
		return false
	}
	tears := &diver.tears
	if tears.object == nil || tears.spent == tears.object ||
		tears.spot == nil || event.Location != tears.spot.location() {
		p.SendMessage(fossilUWClosedMsg)
		return true
	}
	if tears.searching {
		return true
	}
	if !fossilUWHasRoom(p) {
		p.SendMessage(fossilUWFullMsg)
		return true
	}
	if !tears.found {
		c.tearsFind(p, diver)
		return true
	}
	tears.searching = true
	p.PerformAnimation(fossilUWSearchSteal, 0)
	object := tears.object
	c.later(p, 1, func() { c.tearsResolveSearch(p, diver, object) })
	return true
}

// tearsPuff depuffs a pufferfish for 15% oxygen.
func (c *fossilUWCtx) tearsPuff(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if c.diver(p) == nil {
		return false
	}
	p.Inventory().Delete(fossilUWPufferfishID, 1)
	p.Inventory().RefreshItems()
	p.PerformAnimation(fossilUWPuffAnim, 0)
	p.SendMessage(fossilUWPuffMsg)
	c.changeOxygen(p, fossilUWTearsPuffOxygen)
	return true
}

// --- Training (Mairin's glistening-tear exchange) ---

// fossilUWPerTear is a tear's XP, cut to a tenth: level
// squared times the rate.
func fossilUWPerTear(level int, rate float64) float64 {
	return math.Floor(float64(level*level)*rate*10+1e-9) / 10
}

type fossilUWTrainingRates struct {
	agility, thieving, bothAgility, bothThieving float64
}

func fossilUWRates(p *game.Player) fossilUWTrainingRates {
	agilityLevel := p.Skills().MaxLevel(game.SkillAgility)
	thievingLevel := p.Skills().MaxLevel(game.SkillThieving)
	return fossilUWTrainingRates{
		agility:      fossilUWPerTear(agilityLevel, fossilUWTrainingAgilityRate),
		thieving:     fossilUWPerTear(thievingLevel, fossilUWTrainingThievingRate),
		bothAgility:  fossilUWPerTear(agilityLevel, fossilUWTrainingBothAgilityRate),
		bothThieving: fossilUWPerTear(thievingLevel, fossilUWTrainingBothThievingRate),
	}
}

func fossilUWSendRates(p *game.Player) {
	snd, ok := p.Session.(fossilUWVarpSender)
	if !ok || p.Session == nil {
		return
	}
	rates := fossilUWRates(p)
	snd.SendVarp(261, int(rates.agility))
	snd.SendVarp(262, int(rates.thieving))
	snd.SendVarp(263, int(rates.bothAgility))
	snd.SendVarp(264, int(rates.bothThieving))
}

func (c *fossilUWCtx) trainingOpen(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	fossilUWSendRates(p)
	if snd, ok := p.Session.(fossilUWInterfaceSender); ok && p.Session != nil {
		snd.SendInterface(fossilUWTrainingGroup)
	}
	return true
}

func fossilUWAmountText(n int) string {
	if n == 1 {
		return "one glistening tear"
	}
	return groupThousands(n) + " glistening tears"
}

func (c *fossilUWCtx) trainingExchange(p *game.Player, row string, wanted int) {
	held := p.Inventory().GetAmount(fossilUWGlisteningTearID)
	if held <= 0 {
		p.SendMessage(fossilUWNoneTearsMsg)
		return
	}
	count := min(held, wanted, fossilUWTrainingMaxTears)
	rates := fossilUWRates(p)
	p.Inventory().DeleteNumber(fossilUWGlisteningTearID, count)
	if row == "both" {
		agilityXP := int(math.Floor(float64(count)*rates.bothAgility + 1e-9))
		thievingXP := int(math.Floor(float64(count)*rates.bothThieving + 1e-9))
		p.Skills().AddExperiences(game.SkillAgility, agilityXP*10)
		p.Skills().AddExperiences(game.SkillThieving, thievingXP*10)
		p.SendMessage(fmt.Sprintf(
			"Mairin trains you in Agility and Thieving, exchanging %s for %s Agility XP and %s Thieving XP.",
			fossilUWAmountText(count), groupThousands(agilityXP), groupThousands(thievingXP)))
	} else {
		skill, name, rate := game.SkillAgility, "Agility", rates.agility
		if row == "thieving" {
			skill, name, rate = game.SkillThieving, "Thieving", rates.thieving
		}
		xp := int(math.Floor(float64(count)*rate + 1e-9))
		p.Skills().AddExperiences(skill, xp*10)
		p.SendMessage(fmt.Sprintf(
			"Mairin trains you in %s, exchanging %s for %s %s XP.",
			name, fossilUWAmountText(count), groupThousands(xp), name))
	}
	extra := 0
	if wanted >= held {
		extra = held - count
	}
	if extra > 0 {
		p.Inventory().DeleteNumber(fossilUWGlisteningTearID, extra)
		p.SendMessage(fmt.Sprintf(
			"Mairin confiscared a further %s tears; she did not approve of how many you had.",
			groupThousands(extra)))
	}
	p.Inventory().RefreshItems()
	fossilUWSendRates(p)
}

func fossilUWTrainingIsOpen(p *game.Player) bool {
	return p.GetInterfaceId() == fossilUWTrainingGroup
}

// trainingClick handles the three rows (287:3 Agility, 287:5
// Thieving, 287:7 both) and their Exchange-1/-5/-X/-All ops,
// only from Mairin's open interface.
func (c *fossilUWCtx) trainingClick(event *plugins.InterfaceActionClickEvent) bool {
	p := event.Player
	_, child := batch4aGroupChild(event)
	row := map[int]string{3: "agility", 5: "thieving", 7: "both"}[child]
	if row == "" || !fossilUWTrainingIsOpen(p) {
		return false
	}
	op := event.Action
	if event.HasOpID {
		op = event.OpID
	}
	switch op {
	case 3: // Exchange-X
		held := p.Inventory().GetAmount(fossilUWGlisteningTearID)
		p.SetEnteredAmountAction(&game.EnteredAmountAction{
			Execute: func(amount int) {
				if amount > 0 && fossilUWTrainingIsOpen(p) {
					c.trainingExchange(p, row, amount)
				}
			},
		})
		if snd := senderOf(p); snd != nil {
			snd.SendEnterAmountPrompt(fmt.Sprintf(
				"How many glistening tears do you wish to exchange? (%d)", held))
		}
	case 4: // Exchange-All
		c.trainingExchange(p, row, 1<<30)
	case 2: // Exchange-5
		c.trainingExchange(p, row, 5)
	default: // Exchange-1 (and any other op, upstream's ?? 1)
		c.trainingExchange(p, row, 1)
	}
	return true
}

var FossilIslandUnderwaterPlugin = plugins.Plugin{
	Name:        "FossilIslandUnderwater",
	Description: "Fossil Island rowboats and the sea floor dive, with an oxygen bar that drowns players lacking a fishbowl helmet and diving apparatus.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		fossilUWShared.state = shared
		c := fossilUWShared
		api.PersistAttribute(fossilUWNoDiveWarningAttr, false)
		api.PersistAttribute(fossilUWSeaFoundAttr, false)
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {
			c.mu.Lock()
			if c.tickOn {
				c.mu.Unlock()
				return
			}
			c.tickOn = true
			c.mu.Unlock()
			c.everyTick(c.underwaterTick)
		})
		api.OnObjectInteractionNamed("Rowboat", map[string]plugins.ObjectInteractionHandler{
			"Travel": c.boatMenu,
			"Dive":   c.boatDive,
		})
		api.OnCustomEvent("ladders:climb", c.climbRope)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			c.followWater(event.Player)
		})
		api.OnPlayerMapSquareChange(func(event *plugins.PlayerMapSquareChangeEvent) {
			c.followWater(event.Player)
		})
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			c.logout(event.Player)
		})
		api.OnObjectFirstClick(
			[]int{fossilUWChestOpenID, fossilUWClamOpenID}, c.tearsSearch)
		api.OnItemActionNamed("Pufferfish", map[string]plugins.ItemActionHandler{
			"Puff": c.tearsPuff,
		}, nil)
		api.OnNpcInteraction("Mairin", map[string]plugins.NpcInteractionHandler{
			"Training": c.trainingOpen,
		})
		api.OnInterfaceActionButton([]int{
			(fossilUWTrainingGroup << 16) | 3,
			(fossilUWTrainingGroup << 16) | 5,
			(fossilUWTrainingGroup << 16) | 7,
		}, c.trainingClick)
	},
}

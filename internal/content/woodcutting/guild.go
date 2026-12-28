// The Woodcutting Guild unit: the Go port of
// server/plugins/skills/woodcutting/Guild.Woodcutting.js (189
// lines, commit bfd81e3) over the transcribed guild tables in
// guilddata.go (GuildData.Woodcutting.js only loads the JSON).
// Level 60 Woodcutting to go in through the gates, and an
// invisible +7 Woodcutting boost to the cut chance anywhere
// inside the guild outline:
//
//   - a gate pass swaps both halves for invisible walls with
//     the open gates beside them (sound 62), the player steps
//     through, the east gate's guard welcomes them in, and two
//     ticks later the gates are shut;
//   - the cave goes down to the Ent dungeon a tick later; its
//     vine (828) climbs back out;
//   - the carved redwoods climb between planes 1 and 2;
//   - the dungeon's roots are stepped over (1603), to the
//     tile across.
//
// Going in completes "Enter the Woodcutting Guild", and a
// redwood log "Chop some Redwood logs" (both "diary:task"
// emits, fire-and-forget — no diary consumer exists in Go).
//
// The gate pass and the root step-over run through
// ObstacleRunner in TS. Agility's Go runner is package-private
// to internal/content/agility, so this unit carries a minimal
// local runner for the four step kinds the Guild uses (wait,
// run, walk, move), with the same tick timing as the Agility
// port's runner (the thieving steprunner precedent). The busy
// lock is the runner's own map plus the TS "agility.obstacle"
// attribute read: Go's Agility keeps its busy state in its own
// runs map and never sets that attribute, so a player mid-
// Agility-obstacle does not read busy here — the same limit
// thieving's seam carries.
//
// Line numbers in comments cite Guild.Woodcutting.js unless
// another file is named.
package woodcutting

import (
	"fmt"
	"sort"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- Guild constants (Guild.Woodcutting.js:18-19) ----

const (
	// guildLevelRequirement is GUILD_LEVEL: the Woodcutting
	// level (current, boosts count) needed to enter.
	guildLevelRequirement = 60
	// guildInvisibleBoost is INVISIBLE_BOOST: +7 Woodcutting
	// inside the guild.
	guildInvisibleBoost = 7
)

// carvedRedwoodLowerID / carvedRedwoodUpperID are
// ObjectIdentifiers CARVED_REDWOOD_2 / CARVED_REDWOOD_3
// (ObjectIdentifiers.ts:15762-15763): the carved redwood
// entrances on planes 1 and 2. CARVED_REDWOOD (29680) has no
// Enter behaviour in TS and falls through.
const (
	carvedRedwoodLowerID = 29681
	carvedRedwoodUpperID = 29682
)

// obstacleBusyAttribute is ObstacleRunner's BUSY_ATTRIBUTE
// (ObstacleRunner.Agility.js:61): set while an obstacle run
// owns the player. Go's Agility runner does not set it (its
// busy state is its runs map); the read is kept so the TS
// isBusy contract holds for any run that does set it.
const obstacleBusyAttribute = "agility.obstacle"

// guildOutline is GUILD_OUTLINE (Guild.Woodcutting.js:22-31):
// the OSRS Wiki map outline of the guild grounds, as [x, y]
// polygon points in TS order.
var guildOutline = [][2]int{
	{1565, 3499}, {1563, 3497}, {1563, 3478}, {1564, 3477}, {1582, 3477}, {1587, 3472}, {1595, 3472},
	{1596, 3473}, {1596, 3480}, {1601, 3485}, {1601, 3497}, {1607, 3497}, {1607, 3492}, {1612, 3487},
	{1617, 3487}, {1623, 3493}, {1632, 3493}, {1633, 3492}, {1633, 3490}, {1634, 3489}, {1648, 3489},
	{1656, 3497}, {1656, 3502}, {1657, 3502}, {1658, 3503}, {1658, 3507}, {1655, 3510}, {1655, 3516},
	{1654, 3517}, {1633, 3517}, {1631, 3519}, {1624, 3519}, {1621, 3516}, {1612, 3516}, {1610, 3514},
	{1608, 3514}, {1607, 3513}, {1607, 3511}, {1604, 3511}, {1604, 3506}, {1607, 3506}, {1607, 3501},
	{1601, 3501}, {1601, 3503}, {1600, 3504}, {1582, 3504}, {1577, 3499},
}

// guildInside reports whether loc lies inside the guild
// outline: PolygonalBoundary.inside (PolygonalBoundary.ts),
// the ray-casting point-in-polygon test. The height level is
// not consulted, exactly as in TS (the polygon test reads x/y
// only), so a tile above the grounds on plane 1 or 2 still
// counts — the redwood platforms are inside the guild.
func guildInside(loc game.Location) bool {
	inside := false
	x, y := loc.X, loc.Y
	for i, j := 0, len(guildOutline)-1; i < len(guildOutline); j, i = i, i+1 {
		xi, yi := guildOutline[i][0], guildOutline[i][1]
		xj, yj := guildOutline[j][0], guildOutline[j][1]
		denominator := float64(yj - yi)
		if denominator == 0 {
			denominator = 1e-9
		}
		if ((yi > y) != (yj > y)) && float64(x) < float64(xj-xi)*float64(y-yi)/denominator+float64(xi) {
			inside = !inside
		}
	}
	return inside
}

// isInGuild reports whether the player is inside the
// Woodcutting Guild (isInGuild): the guild boundary contains
// the player's location. A nil player is never in the guild.
func isInGuild(player *game.Player) bool {
	if player == nil {
		return false
	}
	return guildInside(player.Location())
}

// invisibleBoost is the guild's +7 invisible Woodcutting boost
// (invisibleBoost): 7 inside the guild, 0 outside. The core
// loop adds it to the effective level in rollLog.
func invisibleBoost(player *game.Player) int {
	if isInGuild(player) {
		return guildInvisibleBoost
	}
	return 0
}

// guildTileBlockedFunc answers whether a tile is blocked for
// walking in the given private area (nil area = the shared
// world): the Go form of RegionManager.blocked, consulted by
// the redwood landing-tile search. A nil func reads every
// tile as open (the ladders.Resolver nil semantics).
type guildTileBlockedFunc func(loc game.Location, area *game.PrivateArea) bool

// guildTileReachedFunc answers whether a size-1 entity
// standing on from has reached the object footprint: the Go
// form of PathFinder.reachedObject, consulted by the redwood
// landing-tile search. A nil func reads every candidate as
// reachable.
type guildTileReachedFunc func(from game.Location, area *game.PrivateArea, destX, destY, destWidth, destLength, locAngle, locShape, blockAccessFlags int) bool

// guildUnit is the Guild unit's per-registration state: the
// owning woodcutting instance, the gates currently opening
// (openingGates, keyed by pair x), the running step lists
// (the runner's busy lock), and the redwood landing-tile
// checks cmd/server installs.
type guildUnit struct {
	w *woodcutting
	// openingGates is openingGates: the gate columns whose
	// open swap is in flight, so only the first queued
	// player's run step replaces the shared map locs.
	openingGates map[int]bool
	// busy is the running step list per player (the runner's
	// busy lock).
	busy map[*game.Player]*guildRun
	// blocked / reached are the landing-tile checks
	// (SetGuildTileChecks); nil reads open/reachable.
	blocked guildTileBlockedFunc
	reached guildTileReachedFunc
}

// newGuildUnit builds a Guild unit over the woodcutting
// instance that owns the emit func and the lazy world seams.
func newGuildUnit(w *woodcutting) *guildUnit {
	return &guildUnit{
		w:            w,
		openingGates: make(map[int]bool),
		busy:         make(map[*game.Player]*guildRun),
	}
}

// SetGuildTileChecks installs the redwood landing-tile checks
// for the registered Plugin value: the blocked-tile and
// reached-object tests the landing search consults
// (ClimbLinks.landingTile's RegionManager.blocked /
// PathFinder.reachedObject). cmd/server installs the ladders
// RegionBlocked/RegionReached adapters after the
// RegionManager exists; nil funcs read every tile as open and
// reachable, the no-world degradation. The parameters are
// plain func types so the ladders adapters (named func types
// with the same signatures) assign directly.
func SetGuildTileChecks(blocked func(loc game.Location, area *game.PrivateArea) bool, reached func(from game.Location, area *game.PrivateArea, destX, destY, destWidth, destLength, locAngle, locShape, blockAccessFlags int) bool) {
	shared.guild.blocked = blocked
	shared.guild.reached = reached
}

// register wires the unit's hooks, attach-only (attach): the
// door:toggle gate claim, the woodcutting:success redwood
// diary listener, and the Cave / Carved redwood / Vine /
// Root object interactions.
func (g *guildUnit) register(api *plugins.Api) {
	api.OnCustomEvent("door:toggle", g.guildGate)
	api.OnCustomEvent(successEventName, g.redwoodChopped)
	api.OnObjectInteractionNamed("Cave", map[string]plugins.ObjectInteractionHandler{"Enter": g.enterCave})
	api.OnObjectInteractionNamed("Carved redwood", map[string]plugins.ObjectInteractionHandler{"Enter": g.enterRedwood})
	api.OnObjectInteractionNamed("Vine", map[string]plugins.ObjectInteractionHandler{"Climb": g.climbVine})
	api.OnObjectInteractionNamed("Root", map[string]plugins.ObjectInteractionHandler{"Step-over": g.stepOverRoot})
}

// guildGate answers the "door:toggle" request for the guild's
// gates (guildGate): a click Doors would toggle is claimed
// (Handled) and the player is passed through instead. A
// request that is not a guild gate — another door's id, or a
// gate id at a tile no pair covers — is left unhandled for
// Doors' generic swing. A busy player (mid-run) is claimed
// and left standing; entering below 60 Woodcutting refuses
// with the level line; leaving is always allowed.
func (g *guildUnit) guildGate(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	if !containsInt(Gates.IDs, request.ObjectID) {
		return
	}
	loc := request.Location
	pair := gatePairAt(loc.X, loc.Y)
	if pair == nil {
		return
	}
	request.Handled = true
	player := request.Player
	if g.isBusy(player) {
		return
	}
	entering := player.Location().X != pair.InsideX
	if entering && woodcuttingLevel(player) < guildLevelRequirement {
		player.SendMessage(fmt.Sprintf("You need a Woodcutting level of %d to enter the Woodcutting Guild.", guildLevelRequirement))
		return
	}
	at := player.Location().Y
	y := loc.Y
	for _, half := range pair.Halves {
		if half.Y == at {
			y = at
			break
		}
	}
	g.passGate(player, pair, entering, y)
}

// gatePairAt finds the gate pair covering column x with a half
// at y (the guildGate pair find), or nil.
func gatePairAt(x, y int) *GatePair {
	for i := range Gates.Pairs {
		pair := &Gates.Pairs[i]
		if pair.X != x {
			continue
		}
		for _, half := range pair.Halves {
			if half.Y == y {
				return pair
			}
		}
	}
	return nil
}

func containsInt(values []int, value int) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}

// passGate runs the gate pass (passGate): a tick's wait, the
// open swap, then the step through to the inside/outside tile
// at y. Going in completes the diary task at once (the emit
// runs as the pass starts, exactly as in TS).
func (g *guildUnit) passGate(player *game.Player, pair *GatePair, entering bool, y int) {
	targetX := pair.OutsideX
	if entering {
		targetX = pair.InsideX
	}
	g.runGuildSteps(player, []guildStep{
		{kind: guildStepWait, waitTicks: 1},
		{kind: guildStepRun, run: func() { g.openGate(player, pair, entering) }},
		{kind: guildStepWalk, walk: []game.Location{{X: targetX, Y: y, Z: 0}}},
	})
	if entering {
		g.w.emitEvent(DiaryTaskEventName, &DiaryTaskEvent{Player: player, Diary: Diary.Enter.Diary, Task: Diary.Enter.Task})
	}
}

// gateSnapshot is one closed gate leaf as the open swap
// found it, kept so the shut step can stand it back up. TS
// re-registers the fetched object instances; Go re-registers
// fresh instances from the snapshot (the doors snapshot
// precedent) — the loc the client sees is identical.
type gateSnapshot struct {
	id   int
	loc  game.Location
	typ  int
	face int
	area *game.PrivateArea
}

// openGate is the pass's run step (passGate's run): the first
// queued player replaces the shared map locs — both closed
// halves come down, an invisible wall stands on each half's
// tile with the open leaf beside it, the swing sound plays,
// the guard welcomes an entering player — and two ticks later
// the gates shut. A gate already opening, or a half the map
// lookup cannot find, leaves the locs alone (the walk step
// still runs, as in TS).
func (g *guildUnit) openGate(player *game.Player, pair *GatePair, entering bool) {
	if g.openingGates[pair.X] {
		return
	}
	objects := g.w.objectManager()
	if objects == nil {
		return
	}
	closed := make([]gateSnapshot, 0, len(pair.Halves))
	fetched := make([]plugins.GameObject, 0, len(pair.Halves))
	for _, half := range pair.Halves {
		obj := objects.Get(half.ID, game.Location{X: pair.X, Y: half.Y, Z: 0})
		if obj == nil {
			return
		}
		fetched = append(fetched, obj)
		closed = append(closed, gateSnapshot{id: obj.ID(), loc: obj.Location(), typ: obj.Type(), face: obj.Face(), area: privateAreaOf(obj)})
	}
	g.openingGates[pair.X] = true
	for _, obj := range fetched {
		objects.Deregister(obj, true)
	}
	var opened []plugins.GameObject
	for _, half := range pair.Halves {
		wall := game.NewGameObject(Gates.InvisibleWall, game.Location{X: pair.X, Y: half.Y, Z: 0}, 0, Gates.Face, nil)
		objects.Register(wall, true)
		opened = append(opened, wall)
		leaf := game.NewGameObject(Gates.Open[half.ID], game.Location{X: pair.OpenX, Y: half.Y, Z: 0}, 0, Gates.OpenFace[half.ID], nil)
		objects.Register(leaf, true)
		opened = append(opened, leaf)
	}
	game.SendSoundEffect(player, Gates.Sound, 1, 0, 1)
	if entering {
		g.welcome(player, pair)
	}
	g.w.later("GuildGateShut", Gates.ShutTicks, func() {
		objects := g.w.objectManager()
		if objects == nil {
			delete(g.openingGates, pair.X)
			return
		}
		for _, obj := range opened {
			objects.Deregister(obj, true)
		}
		for _, snap := range closed {
			objects.Register(game.NewGameObject(snap.id, snap.loc, snap.typ, snap.face, snap.area), true)
		}
		delete(g.openingGates, pair.X)
	})
}

// welcome has the gate's guard greet a player coming in
// (welcome): the east gate's guard, found among the player's
// local NPCs within three tiles of the gate, force-chats the
// welcome line. The west gate has no guard in range and
// nobody speaks.
func (g *guildUnit) welcome(player *game.Player, pair *GatePair) {
	for _, npc := range player.LocalNPCs() {
		if npc == nil || npc.ID != Gates.Guard {
			continue
		}
		loc := npc.Location()
		if absInt(loc.X-pair.X) > 3 {
			continue
		}
		for _, half := range pair.Halves {
			if absInt(loc.Y-half.Y) <= 3 {
				npc.ForceChat(Gates.Welcome)
				return
			}
		}
	}
}

// enterCave handles Enter on the cave (enterCave): a tick
// later the player drops to the Ent dungeon, if still
// registered. Any other Cave object falls through.
func (g *guildUnit) enterCave(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != Cave.ID {
		return false
	}
	player := event.Player
	g.w.later("GuildCave", 1, func() {
		if player.IsRegistered() {
			game.MovePlayerTo(player, Cave.To)
		}
	})
	return true
}

// climbVine handles Climb on the vine (climbVine): the climb
// animation plays at once, and a tick later the player is
// back on the guild grounds, if still registered. Any other
// Vine object falls through.
func (g *guildUnit) climbVine(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != Vine.ID {
		return false
	}
	player := event.Player
	player.PerformAnimation(Vine.Anim, 0)
	g.w.later("GuildVine", 1, func() {
		if player.IsRegistered() {
			game.MovePlayerTo(player, Vine.To)
		}
	})
	return true
}

// enterRedwood handles Enter on a carved redwood
// (enterRedwood): both trees have matching entrances at the
// same map coordinates on planes 1 and 2, so the exit is the
// other entrance at the clicked tile on the other plane, and
// the player lands on the walkable tile beside it nearest
// where they stand. No exit or no landing tile falls through.
//
// The exit lookup reads through ObjectManagerAPI.Get, the
// nil-private-area form of MapObjects.get: the guild
// redwoods are shared-world locs, so the lookup answers the
// same loc TS's private-area get does.
func (g *guildUnit) enterRedwood(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ObjectID != carvedRedwoodLowerID && event.ObjectID != carvedRedwoodUpperID {
		return false
	}
	objects := g.w.objectManager()
	if objects == nil {
		return false
	}
	goingUp := event.ObjectID == carvedRedwoodLowerID
	otherID := carvedRedwoodLowerID
	otherPlane := 1
	if goingUp {
		otherID = carvedRedwoodUpperID
		otherPlane = 2
	}
	loc := event.Location
	exit := objects.Get(otherID, game.Location{X: loc.X, Y: loc.Y, Z: otherPlane})
	if exit == nil {
		return false
	}
	player := event.Player
	landing := g.landingTile(player, exit, player.Location())
	if landing == nil {
		return false
	}
	game.MovePlayerTo(player, *landing)
	return true
}

// landingTile returns the walkable tile next to obj from
// which it can be used, nearest to hint (ClimbLinks.js
// landingTile): the ring of tiles one step from the object's
// footprint, skipping blocked tiles and tiles the object
// cannot be reached from, nearest by Manhattan distance to
// the hint, ties in x-then-y scan order (the TS stable sort
// over its x-outer scan). Nil when no candidate stands.
func (g *guildUnit) landingTile(player *game.Player, obj plugins.GameObject, hint game.Location) *game.Location {
	sizeX, sizeY, mask := 1, 1, 0
	if objects := g.w.objectManager(); objects != nil {
		if def := objects.Definition(obj.ID(), player); def != nil {
			sizeX, sizeY, mask = def.SizeX(), def.SizeY(), def.BlockingMask()
		}
	}
	fx, fy, width, length := guildFootprint(obj, sizeX, sizeY)
	z := obj.Location().Z
	area := player.PrivateArea()
	var candidates []game.Location
	for x := fx - 1; x <= fx+width; x++ {
		for y := fy - 1; y <= fy+length; y++ {
			if guildDistanceToRect(x, y, fx, fy, width, length) != 1 {
				continue
			}
			tile := game.Location{X: x, Y: y, Z: z}
			if g.blocked != nil && g.blocked(tile, area) {
				continue
			}
			if g.reached != nil && !g.reached(tile, area, fx, fy, sizeX, sizeY, obj.Face(), obj.Type(), mask) {
				continue
			}
			candidates = append(candidates, tile)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return absInt(candidates[i].X-hint.X)+absInt(candidates[i].Y-hint.Y) <
			absInt(candidates[j].X-hint.X)+absInt(candidates[j].Y-hint.Y)
	})
	landing := candidates[0]
	return &landing
}

// guildFootprint is the tiles an object covers: its
// definition size, turned with its rotation (ClimbLinks.js
// footprint). A size below 1 reads as 1, as in TS's
// Math.max(1, ...).
func guildFootprint(obj plugins.GameObject, sizeX, sizeY int) (x, y, width, length int) {
	loc := obj.Location()
	width, length = sizeX, sizeY
	if obj.Face()&1 == 1 {
		width, length = sizeY, sizeX
	}
	if width < 1 {
		width = 1
	}
	if length < 1 {
		length = 1
	}
	return loc.X, loc.Y, width, length
}

// guildDistanceToRect is the Chebyshev distance from (x, y)
// to the rect [fx, fx+width) × [fy, fy+length)
// (ClimbLinks.js distanceToFootprint).
func guildDistanceToRect(x, y, fx, fy, width, length int) int {
	dx := max(fx-x, x-(fx+width-1), 0)
	dy := max(fy-y, y-(fy+length-1), 0)
	return max(dx, dy)
}

// stepOverRoot handles Step-over on a dungeon root
// (stepOverRoot): over the root to the tile across from the
// player — the player's tile reflected through the root's
// tile — with the step-over sound and exact-move animation.
// A busy player claims the click and stays put; any other
// Root object falls through.
func (g *guildUnit) stepOverRoot(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !containsInt(Roots.IDs, event.ObjectID) {
		return false
	}
	player := event.Player
	if g.isBusy(player) {
		return true
	}
	at := player.Location()
	loc := event.Location
	to := game.Location{X: loc.X + (loc.X - at.X), Y: loc.Y + (loc.Y - at.Y), Z: at.Z}
	game.SendSoundEffect(player, Roots.Sound, 1, 0, 1)
	g.runGuildSteps(player, []guildStep{
		{kind: guildStepMove, moveTo: to, moveAnim: Roots.Anim, moveSpeed: Roots.Cycles},
	})
	return true
}

// redwoodChopped listens for "woodcutting:success"
// (redwoodChopped): a redwood log completes "Chop some
// Redwood logs".
func (g *guildUnit) redwoodChopped(payload any) {
	event, ok := payload.(*WoodcuttingSuccessEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.LogID == Diary.RedwoodLog {
		g.w.emitEvent(DiaryTaskEventName, &DiaryTaskEvent{Player: event.Player, Diary: Diary.Redwood.Diary, Task: Diary.Redwood.Task})
	}
}

// ---- the minimal step runner ----

// guildStepKind is one minimal runner step kind: the four
// ObstacleRunner kinds the Guild uses (wait, run, walk, move
// expanded to start/wait/land).
type guildStepKind int

const (
	guildStepWait guildStepKind = iota
	guildStepRun
	guildStepWalk
	guildStepMove
	guildStepLand
)

// guildStep is one step in a guild run (ObstacleRunner.
// Agility.js:3-38, the kinds the Guild uses).
type guildStep struct {
	kind guildStepKind
	// wait: the ticks to pause.
	waitTicks int
	// run: the one-off behaviour.
	run func()
	// walk: the forced-walk path, one tile per tick
	// ignoring clipping.
	walk []game.Location
	// move: the exact-move destination, animation, and
	// [start, end] client-cycle speed. Landing is one tick
	// after the move starts (the runner default).
	moveTo    game.Location
	moveAnim  int
	moveSpeed [2]int
}

// expandGuildSteps expands move steps into start/wait/land
// and passes every other step through (ObstacleRunner.
// Agility.js expandSteps, ticks 1 form).
func expandGuildSteps(steps []guildStep) []guildStep {
	expanded := make([]guildStep, 0, len(steps))
	for _, st := range steps {
		if st.kind != guildStepMove {
			expanded = append(expanded, st)
			continue
		}
		expanded = append(expanded, st)
		expanded = append(expanded, guildStep{kind: guildStepWait, waitTicks: 1})
		expanded = append(expanded, guildStep{kind: guildStepLand, moveTo: st.moveTo})
	}
	return expanded
}

// guildRun is one running step list (ObstacleTask).
type guildRun struct {
	guild  *guildUnit
	player *game.Player
	steps  []guildStep
	index  int
	// waitTicks is the pause remaining (set by a wait step).
	waitTicks int
	// walkPath is the forced-walk path in progress, if any.
	walkPath    []game.Location
	walkedTiles int
	// ticksRun counts executed ticks; animatedTick is the
	// tick this run last started an animation on.
	ticksRun     int
	animatedTick int
	finished     bool
	task         *game.Task
}

// maxGuildWalkTiles is MAX_WALK_TILES (ObstacleRunner.
// Agility.js:58): a forced walk that has not arrived after
// this many tiles is abandoned.
const maxGuildWalkTiles = 64

// isBusy answers whether the player is mid-run (isBusy,
// ObstacleRunner.Agility.js:91-93): a guild run owns them,
// or the obstacle busy attribute is set.
func (g *guildUnit) isBusy(player *game.Player) bool {
	if player == nil || g == nil {
		return false
	}
	if g.busy[player] != nil {
		return true
	}
	return player.GetAttribute(obstacleBusyAttribute) != nil
}

// runGuildSteps starts a step list on a player (run,
// ObstacleRunner.Agility.js:424-435): the player is locked
// (movement queue reset and blocked, the busy entry set) and
// the 1-tick task keyed by the player is submitted. With no
// TaskManager the run never starts and the player is left
// unlocked — a lock nothing can release would strand them.
func (g *guildUnit) runGuildSteps(player *game.Player, steps []guildStep) *guildRun {
	if player == nil || g == nil || g.w == nil {
		return nil
	}
	tm := g.w.taskManager()
	if tm == nil {
		return nil
	}
	run := &guildRun{guild: g, player: player, steps: expandGuildSteps(steps), animatedTick: -1}
	if g.busy == nil {
		g.busy = make(map[*game.Player]*guildRun)
	}
	g.busy[player] = run
	if q := player.MovementQueue(); q != nil {
		q.Reset(true)
		q.SetBlockMovement(true)
	}
	task := game.NewTask(1, func(cycle int64) bool {
		run.execute()
		return run.finished
	})
	task.Key = player
	task.Name = "GuildObstacleTask"
	task.OnStop = func() { run.finish(false) }
	run.task = task
	tm.Schedule(task)
	return run
}

// execute runs one tick of the list (ObstacleTask.execute,
// ObstacleRunner.Agility.js:209-238): death or logout
// finishes the run early; a walk in progress advances; a
// wait counts down; then steps apply until a walk, a wait,
// or the end.
func (r *guildRun) execute() {
	if r == nil || r.finished {
		return
	}
	r.ticksRun++
	player := r.player
	if player == nil || !player.IsRegistered() || skillLevel(player, game.SkillHitpoints) <= 0 {
		r.finish(false)
		return
	}
	if r.walkPath != nil {
		r.advanceWalk()
		if r.walkPath != nil {
			return
		}
	}
	if r.waitTicks > 0 {
		r.waitTicks--
		if r.waitTicks > 0 {
			return
		}
	}
	for r.index < len(r.steps) {
		st := r.steps[r.index]
		r.index++
		r.applyStep(st)
		if r.walkPath != nil || r.waitTicks > 0 || r.finished {
			return
		}
	}
	r.finish(true)
}

// advanceWalk advances the forced walk one tick
// (ObstacleTask.advanceWalk, ObstacleRunner.Agility.js:
// 240-259): one tile toward the path head, the tile already
// stood on skipped, the walk abandoned after 64 tiles.
func (r *guildRun) advanceWalk() {
	stepped := 0
	for len(r.walkPath) > 0 {
		if r.walkedTiles < maxGuildWalkTiles && guildStepTowards(r.player, r.walkPath[0], stepped > 0) {
			r.walkedTiles++
			stepped++
			if stepped >= 1 {
				return
			}
			continue
		}
		if stepped > 0 {
			return
		}
		r.walkPath = r.walkPath[1:]
	}
	r.walkPath = nil
}

// guildStepTowards moves the player one tile toward the
// target, bypassing the movement queue so clipping never
// stops it (ObstacleRunner.Agility.js stepTowards). It
// reports false when already on the target.
func guildStepTowards(player *game.Player, target game.Location, running bool) bool {
	if player == nil {
		return false
	}
	loc := player.Location()
	dx := guildSign(target.X - loc.X)
	dy := guildSign(target.Y - loc.Y)
	if dx == 0 && dy == 0 {
		return false
	}
	player.SetLocation(game.Location{X: loc.X + dx, Y: loc.Y + dy, Z: loc.Z})
	dir := game.DirectionFromDeltas(dx, dy)
	if running {
		player.SetRunningDirection(dir)
	} else {
		player.SetWalkingDirection(dir)
	}
	if q := player.MovementQueue(); q != nil {
		q.HandleRegionChange()
	}
	return true
}

func guildSign(n int) int {
	if n < 0 {
		return -1
	}
	if n > 0 {
		return 1
	}
	return 0
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// applyStep applies one step (ObstacleTask.applyStep,
// ObstacleRunner.Agility.js:260-324, the Guild's kinds).
func (r *guildRun) applyStep(st guildStep) {
	player := r.player
	switch st.kind {
	case guildStepWait:
		r.waitTicks = st.waitTicks
	case guildStepRun:
		if st.run != nil {
			st.run()
		}
	case guildStepWalk:
		r.walkPath = append([]game.Location(nil), st.walk...)
		r.walkedTiles = 0
	case guildStepMove:
		r.startMove(st)
	case guildStepLand:
		game.MovePlayerTo(player, st.moveTo)
	}
}

// startMove installs the ForceMovement for a move step
// (ObstacleRunner.Agility.js startMove): the glide starts on
// the current tile, the end is a relative offset, the speed
// is the step's [start, end] cycles, and the direction
// derives from the tile delta. The step animation plays and
// its tick is recorded, so a landing animation on the final
// tick is not cut off by the release reset.
func (r *guildRun) startMove(st guildStep) {
	player := r.player
	current := player.Location()
	dest := st.moveTo
	fm := &game.ForceMovement{
		Start:        current,
		Delta:        game.Location{X: dest.X - current.X, Y: dest.Y - current.Y},
		Speed:        st.moveSpeed[0],
		ReverseSpeed: st.moveSpeed[1],
		Direction:    guildForceDirection(current, dest),
		Animation:    st.moveAnim,
	}
	if q := player.MovementQueue(); q != nil {
		q.Reset(true)
	}
	player.SetForceMovement(fm)
	if st.moveAnim != 0 {
		player.PerformAnimation(st.moveAnim, 0)
		r.animatedTick = r.ticksRun
	}
}

// guildForceDirection is the ForceMovement facing for a move
// from one tile to another (ObstacleRunner.Agility.js
// directionBetween + the 0-3 cardinal scheme): the axis with
// the larger absolute delta wins, ties go to the x axis.
func guildForceDirection(from, to game.Location) int {
	dx := to.X - from.X
	dy := to.Y - from.Y
	if absInt(dx) >= absInt(dy) {
		if dx >= 0 {
			return 1 // east
		}
		return 3 // west
	}
	if dy >= 0 {
		return 0 // north
	}
	return 2 // south
}

// finish ends the run (ObstacleTask.finish): the task stops
// and the player unlocks — the busy entry clears, movement
// unblocks, ForceMovement clears, and the animation resets
// unless it started on the final tick (a landing animation
// plays out). Idempotent: the task's own finish and an
// external stop both end here.
func (r *guildRun) finish(completed bool) {
	if r == nil || r.finished {
		return
	}
	r.finished = true
	player := r.player
	if r.guild != nil {
		delete(r.guild.busy, player)
	}
	if player != nil {
		if q := player.MovementQueue(); q != nil {
			q.SetBlockMovement(false)
		}
		if player.ForceMovement() != nil {
			player.SetForceMovement(nil)
		}
		if r.animatedTick != r.ticksRun {
			player.PerformAnimation(game.ResetAnimationID, 0)
		}
	}
	if r.task != nil {
		r.task.Stop()
	}
}

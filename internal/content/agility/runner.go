package agility

import (
	"osrs-go-server/internal/game"
)

// runner.go — the ObstacleRunner port
// (ObstacleRunner.Agility.js, 474 lines). One tick = one
// execute() on a 1-interval keyed task; an obstacle is a list of
// plain steps executed one per tick (applyStep, ~:280).
//
// Conventions for builders (courses / shortcuts / builders
// workers) — the fixed step model in types.go cannot express
// every TS optional, so these fill the gaps; do NOT work around
// them differently:
//   - Plane: a step Location with Z < 0 means "the player's
//     current plane" (the TS omitted-plane form); Z >= 0 is an
//     explicit plane. Write explicit Z on rooftop steps.
//   - moveDir: 0 means "derive from directionBetween" (the TS
//     `step.dir ?? directionBetween(...)` form); 1/2/3 are
//     east/south/west, and -1 also derives. An explicit north
//     facing on a non-northward glide has no representation in
//     types.go — derive yields north when moving north, which
//     covers the TS data (explicit north dirs accompany
//     northward moves); report it if a step needs otherwise.
//   - moveSpeed {0,0} means the TS default [0,30] cycles.
//   - moveTicks -1 is the default 1 tick before landing; 0
//     leaves landing to a later tele (types.go documents both).
//   - walkTilesPerTick 0 is 1 tile/tick (types.go).
//   - msgKind unset (msgSpam, the zero value) is the spam
//     channel; msgPlain (-1, seams.go) is a plain game message.
//   - stepSay reuses the msg field for its overhead text.
//   - hitCap 0 means uncapped (TS `max ?? Infinity`).
//   - A nil renderID on a stepRender step restores the render
//     override (TS `render: null`).

const (
	// resetAnimation is the TS RESET_ANIMATION (-1): the
	// animation reset at the end of a run (unless keepAnimation
	// or an animation started on the final tick).
	resetAnimation = -1
	// maxWalkTiles is the forced-walk cap (MAX_WALK_TILES):
	// a walk that has not arrived after this many tiles is
	// abandoned.
	maxWalkTiles = 64
	// defaultMoveCycles is the exact-move default speed
	// ([0,30] cycles = 1 tick, DEFAULT_MOVE_CYCLES/TICKS).
	defaultMoveCycles = 30
	// defaultMoveTicks is the default wait before a move lands.
	defaultMoveTicks = 1
)

// attrRender records the run's current render override on the
// player (the setSkillAnimation state has no Go seam yet — see
// seams.go; this attribute is the placeholder the game seam
// can read when it lands).
const attrRender = "agility.render"

// directionVectors maps a cardinal name to its tile delta
// (DIRECTION_VECTORS: north [0,1], east [1,0], south [0,-1],
// west [-1,0]).
var directionVectors = map[string][2]int{
	"north": {0, 1},
	"east":  {1, 0},
	"south": {0, -1},
	"west":  {-1, 0},
}

// forceDirections maps a cardinal name to its ForceMovement
// direction index (FORCE_DIRECTION: north 0, east 1, south 2,
// west 3), as PlayerSession maps them onto client angles.
var forceDirections = map[string]int{
	"north": 0,
	"east":  1,
	"south": 2,
	"west":  3,
}

// directionNames indexes the cardinal names by ForceMovement
// direction (0 north, 1 east, 2 south, 3 west).
var directionNames = []string{"north", "east", "south", "west"}

// directionBetween names the dominant cardinal direction from
// one tile to another (ObstacleRunner.Agility.js
// directionBetween): the axis with the larger absolute delta
// wins; ties go to the x axis.
func directionBetween(fromX, fromY, toX, toY int) string {
	dx := toX - fromX
	dy := toY - fromY
	if absInt(dx) >= absInt(dy) {
		if dx >= 0 {
			return "east"
		}
		return "west"
	}
	if dy >= 0 {
		return "north"
	}
	return "south"
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// resolveMoveDir resolves a move step's ForceMovement direction
// index: an explicit 1/2/3 is east/south/west; 0 or out of range
// derives from directionBetween (see the file header).
func resolveMoveDir(st step, from, to game.Location) int {
	if st.moveDir >= 1 && st.moveDir <= 3 {
		return st.moveDir
	}
	return forceDirections[directionBetween(from.X, from.Y, to.X, to.Y)]
}

// withPlane fills in a step Location's plane: Z < 0 means the
// player's current plane (the TS omitted-plane form);
// otherwise the Location is used as written.
func withPlane(loc game.Location, player *game.Player) game.Location {
	if loc.Z < 0 && player != nil {
		loc.Z = player.Location().Z
	}
	return loc
}

// stepTowards moves the player one tile toward the target,
// bypassing the movement queue so clipping never stops it
// (ObstacleRunner.Agility.js stepTowards). A second tile in
// the same tick is the run step (running), as the client draws
// a two-tile move. It reports false when already on the target.
func stepTowards(player *game.Player, target game.Location, running bool) bool {
	if player == nil {
		return false
	}
	loc := player.Location()
	dx := signInt(target.X - loc.X)
	dy := signInt(target.Y - loc.Y)
	if dx == 0 && dy == 0 {
		return false
	}
	next := game.Location{X: loc.X + dx, Y: loc.Y + dy, Z: loc.Z}
	player.SetLocation(next)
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

func signInt(n int) int {
	if n < 0 {
		return -1
	}
	if n > 0 {
		return 1
	}
	return 0
}

// startMove installs the ForceMovement for a move step
// (ObstacleRunner.Agility.js startMove): the glide starts on
// the current tile, the end is a relative offset, the speed
// defaults to [0,30] cycles (1 tick), and the direction
// derives from directionBetween unless moveDir names one.
// It returns the installed movement. The animation (if any)
// is played by the caller through the run so the animated
// tick is recorded.
func startMove(player *game.Player, target game.Location, anim, animDelay int, speed [2]int, dir int) *game.ForceMovement {
	if player == nil {
		return nil
	}
	current := player.Location()
	dest := withPlane(target, player)
	startCycle, endCycle := speed[0], speed[1]
	if startCycle == 0 && endCycle == 0 {
		startCycle, endCycle = 0, defaultMoveCycles
	}
	direction := resolveMoveDir(step{moveDir: dir}, current, dest)
	fm := &game.ForceMovement{
		Start:        current,
		Delta:        game.Location{X: dest.X - current.X, Y: dest.Y - current.Y},
		Speed:        startCycle,
		ReverseSpeed: endCycle,
		Direction:    direction,
		Animation:    anim,
	}
	if q := player.MovementQueue(); q != nil {
		q.Reset(true)
	}
	player.SetForceMovement(fm)
	return fm
}

// runOptions are the run() options (ObstacleRunner.Agility.js
// run(context, steps, {render, onFinish, busyVarbit,
// keepAnimation, agility})).
type runOptions struct {
	// Render sets a walk animation for the whole run (nil =
	// none; recorded only — no Go skill-animation seam yet).
	Render *int
	// OnFinish fires exactly once, at a {complete} step or at
	// the end, with false if the player died or left mid-run.
	OnFinish func(completed bool)
	// BusyVarbit sets the client's BUSY varbit 12393 for the
	// run (course obstacles).
	BusyVarbit bool
	// KeepAnimation lets a successful delayed pose finish after
	// movement unlocks; cancellation still resets it.
	KeepAnimation bool
	// Agility marks the run as crossing an Agility obstacle,
	// which pauses run-energy recovery.
	Agility bool
}

// mergeRecord is one recorded merge step (no Go producer yet;
// see seams.go). StartCycle/EndCycle are client cycles, not
// tiles (Player.ts:1111 mergeObject(object, start, end, bounds)).
type mergeRecord struct {
	StartCycle, EndCycle   int
	MinX, MinZ, MaxX, MaxZ int
}

// expandedStep is one step after move expansion
// (ObstacleRunner.Agility.js expandSteps): a move becomes a
// start step, a wait, and a land step; ticks 0 leaves landing
// to a later tele. The land step carries its destination in
// teleTo and is a plain moveTo, not a teleport.
type expandedStep struct {
	st   step
	land bool
}

// expandSteps expands move steps into start/wait/land and
// passes every other step through (a move with ticks 0 starts
// the move and leaves landing to a later tele).
func expandSteps(steps []step) []expandedStep {
	expanded := make([]expandedStep, 0, len(steps))
	for _, st := range steps {
		if st.kind != stepMove {
			expanded = append(expanded, expandedStep{st: st})
			continue
		}
		expanded = append(expanded, expandedStep{st: st})
		if st.moveTicks == 0 {
			continue
		}
		ticks := st.moveTicks
		if ticks < 0 {
			ticks = defaultMoveTicks
		}
		expanded = append(expanded, expandedStep{st: step{kind: stepWait, waitTicks: ticks}})
		expanded = append(expanded, expandedStep{st: step{kind: stepTele, teleTo: st.moveTo}, land: true})
	}
	return expanded
}

// obstacleRun is one running step list (ObstacleTask).
type obstacleRun struct {
	shared *shared
	ctx    stepContext
	steps  []expandedStep
	index  int
	// waitTicks is the pause remaining (set by a wait step).
	waitTicks int
	// walkPath is the forced-walk path in progress, if any.
	walkPath         []game.Location
	walkedTiles      int
	walkArrives      bool
	walkTilesPerTick int
	walkOnArrive     func(*stepContext)
	finished         bool
	completed        bool
	// ticksRun counts executed ticks; animatedTick is the tick
	// this run last started an animation on.
	ticksRun      int
	animatedTick  int
	busyVarbit    bool
	agility       bool
	keepAnimation bool
	// renderID is the current render override (nil = none).
	renderID *int
	onFinish func(completed bool)
	task     *game.Task
	// lastMerge / lastObjAnim record the merge / objAnim steps
	// (no Go producer yet; see seams.go).
	lastMerge   *mergeRecord
	lastObjAnim int
	hasObjAnim  bool
}

// context returns the run's step context.
func (r *obstacleRun) context() *stepContext { return &r.ctx }

// isBusy answers whether the player is mid-run (isBusy,
// ObstacleRunner.Agility.js:91-93: the busy attribute is set;
// here the runs map entry is set).
func (s *shared) isBusy(player *game.Player) bool {
	if player == nil || s == nil {
		return false
	}
	return s.runs[player] != nil
}

// isBusy answers whether the player is mid-run, on the package
// singleton.
func isBusy(player *game.Player) bool { return plugin.isBusy(player) }

// isCrossingAgilityObstacle answers whether the player is
// part-way through an Agility obstacle at game cycle cycle:
// a busy `agility` run, or a holdAgilityCrossing window that
// has not ended. Run energy does not regenerate meanwhile.
func (s *shared) isCrossingAgilityObstacle(player *game.Player, cycle int64) bool {
	if player == nil || s == nil {
		return false
	}
	if run := s.runs[player]; run != nil && run.agility {
		return true
	}
	if until, ok := s.crossingUntil[player]; ok {
		return cycle < until
	}
	return false
}

// isCrossingAgilityObstacle answers whether the player is
// part-way through an Agility obstacle, on the package
// singleton.
func isCrossingAgilityObstacle(player *game.Player, cycle int64) bool {
	return plugin.isCrossingAgilityObstacle(player, cycle)
}

// holdAgilityCrossing marks the player as crossing an Agility
// obstacle played without this runner (the Hallowed Sepulchre
// content) until game cycle untilCycle.
func (s *shared) holdAgilityCrossing(player *game.Player, untilCycle int64) {
	if player == nil || s == nil {
		return
	}
	if s.crossingUntil == nil {
		s.crossingUntil = map[*game.Player]int64{}
	}
	s.crossingUntil[player] = untilCycle
}

// holdAgilityCrossing marks the player as crossing, on the
// package singleton.
func holdAgilityCrossing(player *game.Player, untilCycle int64) {
	plugin.holdAgilityCrossing(player, untilCycle)
}

// completeNow finishes an in-progress obstacle instantly
// (logout), landing on its end tile.
func (s *shared) completeNow(player *game.Player) {
	if player == nil || s == nil {
		return
	}
	if run := s.runs[player]; run != nil {
		run.fastForward()
	}
}

// completeNow finishes an in-progress obstacle instantly, on
// the package singleton.
func completeNow(player *game.Player) { plugin.completeNow(player) }

// run starts a step list for the player (run,
// ObstacleRunner.Agility.js:424-435): the player is locked
// (movement blocked, the busy entry set, the BUSY varbit for
// course obstacles), the render override applied, and the
// 1-interval keyed task submitted. The returned run is nil
// when the player or shared state is nil.
func (s *shared) run(ctx stepContext, steps []step, opts runOptions) *obstacleRun {
	if s == nil || ctx.Player == nil {
		return nil
	}
	run := &obstacleRun{
		shared:        s,
		ctx:           ctx,
		steps:         expandSteps(steps),
		animatedTick:  -1,
		busyVarbit:    opts.BusyVarbit,
		agility:       opts.Agility,
		keepAnimation: opts.KeepAnimation,
		onFinish:      opts.OnFinish,
	}
	s.lock(ctx.Player, run)
	if opts.Render != nil {
		run.setRender(opts.Render)
	}
	task := game.NewTask(1, func(cycle int64) bool {
		run.execute()
		return run.finished
	})
	task.Key = ctx.Player
	task.Name = "ObstacleTask"
	task.OnStop = func() { run.finish(false) }
	run.task = task
	s.schedule(task)
	return run
}

// runEntry resolves an obstacle/shortcut entry's steps and runs
// them: StepsFn(ctx) wins when set, else the literal Steps
// (PHASE58_PLAN.md §4.1). The context carries the entry.
func (s *shared) runEntry(ctx stepContext, opts runOptions) *obstacleRun {
	if s == nil {
		return nil
	}
	var steps []step
	switch {
	case ctx.Obstacle != nil && ctx.Obstacle.StepsFn != nil:
		steps = ctx.Obstacle.StepsFn(&ctx)
	case ctx.Obstacle != nil:
		steps = ctx.Obstacle.Steps
	case ctx.Shortcut != nil:
		steps = ctx.Shortcut.Steps
	}
	return s.run(ctx, steps, opts)
}

// lock owns the player for the run (ObstacleRunner.Agility.js
// lock): the busy entry is set, the movement queue is reset
// and blocked, and the BUSY varbit is set for course obstacles.
func (s *shared) lock(player *game.Player, run *obstacleRun) {
	if player == nil || s == nil || run == nil {
		return
	}
	if s.runs == nil {
		s.runs = map[*game.Player]*obstacleRun{}
	}
	s.runs[player] = run
	if q := player.MovementQueue(); q != nil {
		q.Reset(true)
		q.SetBlockMovement(true)
	}
	if run.busyVarbit {
		s.setVarbit(player, busyVarbit, 1)
	}
}

// release unlocks the player (ObstacleRunner.Agility.js
// release): the busy entry clears, movement unblocks, the
// BUSY varbit clears, ForceMovement clears, the render
// override restores, and the animation resets unless
// keepAnimation. A player with no run is a no-op, as in TS.
func (s *shared) release(player *game.Player, keepAnimation bool) {
	if player == nil || s == nil {
		return
	}
	run := s.runs[player]
	if run == nil {
		return
	}
	delete(s.runs, player)
	if q := player.MovementQueue(); q != nil {
		q.SetBlockMovement(false)
	}
	if run.busyVarbit {
		s.setVarbit(player, busyVarbit, 0)
	}
	if player.ForceMovement() != nil {
		player.SetForceMovement(nil)
	}
	run.setRender(nil)
	if !keepAnimation {
		animate(player, resetAnimation, 0)
	}
}

// setRender applies or restores the run's render override
// (ObstacleRunner.Agility.js setRender: setSkillAnimation(id
// ?? -1) + appearance flag). Go has no skill-animation state
// yet (see seams.go), so this records the override on the run
// and on the player attribute and flags appearance; the
// restore (nil) clears both.
func (r *obstacleRun) setRender(id *int) {
	if r == nil {
		return
	}
	r.renderID = id
	if p := r.ctx.Player; p != nil {
		if id == nil {
			p.SetAttribute(attrRender, nil)
		} else {
			p.SetAttribute(attrRender, *id)
		}
		p.Flags = p.Flags.Set(game.FlagAppearance)
	}
}

// execute runs one tick of the list (ObstacleTask.execute,
// ObstacleRunner.Agility.js:209-238).
func (r *obstacleRun) execute() {
	if r == nil || r.finished {
		return
	}
	r.ticksRun++
	player := r.ctx.Player
	if player == nil || !player.IsRegistered() || player.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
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
		es := r.steps[r.index]
		r.index++
		r.applyStep(es)
		if r.walkPath != nil || r.waitTicks > 0 || r.finished {
			return
		}
	}
	r.finish(true)
}

// advanceWalk advances the forced walk one tick
// (ObstacleTask.advanceWalk, ObstacleRunner.Agility.js:240-259):
// up to walkTilesPerTick tiles, the second a run step; the
// path tile already stood on is skipped; after 64 tiles the
// walk is abandoned. With walkArrives, the path ending on the
// arrival tick runs the following steps that same tick (and
// the arrival hook, when set).
func (r *obstacleRun) advanceWalk() {
	stepped := 0
	for len(r.walkPath) > 0 {
		if r.walkedTiles < maxWalkTiles && stepTowards(r.ctx.Player, r.walkPath[0], stepped > 0) {
			r.walkedTiles++
			stepped++
			if r.walkArrives && len(r.walkPath) == 1 && r.atTile(r.walkPath[0]) {
				r.walkPath = nil
				if r.walkOnArrive != nil {
					r.walkOnArrive(r.context())
				}
				return
			}
			if stepped >= r.walkTilesPerTick {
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

// atTile answers whether the player stands on the tile (x/y
// only; the walk keeps its plane).
func (r *obstacleRun) atTile(tile game.Location) bool {
	loc := r.ctx.Player.Location()
	return loc.X == tile.X && loc.Y == tile.Y
}

// animate plays an animation and records the tick it started
// on (ObstacleTask.animate: a landing animation started on
// the last tick plays out instead of being reset).
func (r *obstacleRun) animate(id, delay int) {
	animate(r.ctx.Player, id, delay)
	if id >= 0 {
		r.animatedTick = r.ticksRun
	}
}

// applyStep applies one step (ObstacleTask.applyStep,
// ObstacleRunner.Agility.js:260-324).
func (r *obstacleRun) applyStep(es expandedStep) {
	st := es.st
	player := r.ctx.Player
	if player == nil {
		return
	}
	if es.land {
		// The landing of a move: a plain moveTo, not a
		// teleport (no teleport notification).
		player.SetForceMovement(nil)
		player.SetLocation(withPlane(st.teleTo, player))
		return
	}
	switch st.kind {
	case stepWait:
		r.waitTicks = st.waitTicks
	case stepAnim:
		r.animate(st.animID, st.animDelay)
	case stepRender:
		r.setRender(st.renderID)
	case stepWalk:
		r.walkPath = append([]game.Location(nil), st.walk...)
		r.walkedTiles = 0
		r.walkArrives = st.walkOnArrive != nil
		r.walkTilesPerTick = st.walkTilesPerTick
		if r.walkTilesPerTick <= 0 {
			r.walkTilesPerTick = 1
		}
		r.walkOnArrive = st.walkOnArrive
		r.advanceWalk()
	case stepMove:
		r.startMoveStep(st)
	case stepTele:
		player.SetForceMovement(nil)
		game.MovePlayerTo(player, withPlane(st.teleTo, player))
	case stepFace:
		loc := withPlane(st.faceTo, player)
		player.SetPositionToFace(&loc)
	case stepFaceDir:
		name := "north"
		if st.faceDir >= 0 && st.faceDir < len(directionNames) {
			name = directionNames[st.faceDir]
		}
		v := directionVectors[name]
		loc := player.Location()
		target := game.Location{X: loc.X + v[0], Y: loc.Y + v[1], Z: loc.Z}
		player.SetPositionToFace(&target)
	case stepHit:
		r.applyHit(st)
	case stepMsg:
		sendMessage(player, st.msg, st.msgKind, st.msgItem)
	case stepSay:
		player.ForceChat(st.msg)
	case stepVarbit:
		r.shared.setVarbit(player, st.varbitID, st.varbitValue)
	case stepSound:
		sound(player, st.soundID, st.soundLoops, st.soundDelay)
	case stepAreaSound:
		areaSound(player, st.areaSoundID, withPlane(st.areaSoundAt, player), st.areaSoundRadius)
	case stepGfx:
		player.PerformGraphic(st.gfxID, st.gfxHeight, st.gfxDelay)
	case stepMerge:
		r.applyMerge(st)
	case stepObjAnim:
		r.applyObjAnim(st)
	case stepComplete:
		r.complete(true)
	case stepRun:
		if st.run != nil {
			st.run(r.context())
		}
	}
}

// startMoveStep starts a move step (ObstacleTask.startMove,
// ObstacleRunner.Agility.js:326-348): the ForceMovement is
// installed and the step animation, if any, plays (and its
// tick is recorded, so a landing animation on the final tick
// is not cut off by the reset).
func (r *obstacleRun) startMoveStep(st step) {
	player := r.ctx.Player
	if player == nil {
		return
	}
	startMove(player, st.moveTo, st.moveAnim, st.moveAnimDelay, st.moveSpeed, st.moveDir)
	if st.moveAnim != 0 {
		r.animate(st.moveAnim, st.moveAnimDelay)
	}
}

// applyHit damages the player (ObstacleRunner.Agility.js hit):
// a flat amount, a random [min,max], or floor(HP*percent/100)
// + plus, capped at max when set. No damage at 0 or below.
func (r *obstacleRun) applyHit(st step) {
	player := r.ctx.Player
	if player == nil {
		return
	}
	var damage int
	switch st.hitKind {
	case hitFlat:
		damage = st.hitFlat
	case hitRange:
		if st.hitMax <= st.hitMin {
			damage = st.hitMin
		} else {
			damage = st.hitMin + randIntn(st.hitMax-st.hitMin+1)
		}
	case hitPercent:
		hp := player.Skills().CurrentLevel(game.SkillHitpoints)
		damage = hp*st.hitPercent/100 + st.hitPlus
		if st.hitCap > 0 && damage > st.hitCap {
			damage = st.hitCap
		}
	default:
		return
	}
	if damage <= 0 {
		return
	}
	combat := player.GetCombat()
	if combat == nil || combat.HitQueue() == nil {
		return
	}
	combat.HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
}

// applyMerge records a merge step and sends it when the
// session implements the optional merge sender (see
// seams.go): the legacy merge packet for the obstacle object.
func (r *obstacleRun) applyMerge(st step) {
	player := r.ctx.Player
	rec := &mergeRecord{
		StartCycle: st.mergeStartCycle, EndCycle: st.mergeEndCycle,
		MinX: st.mergeMinX, MinZ: st.mergeMinZ, MaxX: st.mergeMaxX, MaxZ: st.mergeMaxZ,
	}
	r.lastMerge = rec
	if player == nil || player.Session == nil || r.ctx.Object == nil {
		return
	}
	if sender, ok := player.Session.(objectMergeSender); ok {
		obj := r.ctx.Object
		sender.SendObjectMerge(obj.ID(), rec.StartCycle, rec.EndCycle, rec.MinX, rec.MinZ, rec.MaxX, rec.MaxZ)
	}
}

// applyObjAnim records an objAnim step and sends it when the
// session implements the optional object-animation sender
// (see seams.go).
func (r *obstacleRun) applyObjAnim(st step) {
	r.lastObjAnim = st.objAnimID
	r.hasObjAnim = true
	player := r.ctx.Player
	if player == nil || player.Session == nil || r.ctx.Object == nil {
		return
	}
	if sender, ok := player.Session.(objectAnimationSender); ok {
		obj := r.ctx.Object
		loc := obj.Location()
		sender.SendObjectAnimation(obj.ID(), loc.X, loc.Y, loc.Z, obj.Type(), obj.Face(), st.objAnimID)
	}
}

// fastForward applies every remaining tile change at once, for
// logouts mid-obstacle (ObstacleTask.fastForward,
// ObstacleRunner.Agility.js:350-366): the walk jumps to its
// last tile, then each remaining land/tele/walk step lands on
// its last tile. It finishes as completed.
func (r *obstacleRun) fastForward() {
	if r == nil || r.finished {
		return
	}
	player := r.ctx.Player
	if player != nil {
		if len(r.walkPath) > 0 {
			last := r.walkPath[len(r.walkPath)-1]
			player.SetLocation(withPlane(last, player))
		}
		r.walkPath = nil
		for r.index < len(r.steps) {
			es := r.steps[r.index]
			r.index++
			var tile *game.Location
			switch {
			case es.land:
				t := es.st.teleTo
				tile = &t
			case es.st.kind == stepTele:
				t := es.st.teleTo
				tile = &t
			case es.st.kind == stepWalk && len(es.st.walk) > 0:
				t := es.st.walk[len(es.st.walk)-1]
				tile = &t
			}
			if tile != nil {
				player.SetForceMovement(nil)
				player.SetLocation(withPlane(*tile, player))
			}
		}
	}
	r.finish(true)
}

// complete fires the obstacle's outcome (XP, messages, the
// lap) once: at a {complete} step or at the end
// (ObstacleTask.complete, ObstacleRunner.Agility.js:368-373).
func (r *obstacleRun) complete(completed bool) {
	if r == nil || r.completed {
		return
	}
	r.completed = true
	if r.onFinish != nil {
		r.onFinish(completed)
	}
}

// finish ends the run (ObstacleTask.finish,
// ObstacleRunner.Agility.js:375-382): the task stops, the
// player unlocks, and onFinish fires. A landing animation
// started on the last tick plays out; resetting it would cut
// it off — so keepAnimation keeps the pose only on success,
// and otherwise the animation survives only when it started
// on the final tick.
func (r *obstacleRun) finish(completed bool) {
	if r == nil || r.finished {
		return
	}
	r.finished = true
	keep := false
	if r.keepAnimation {
		keep = completed
	} else {
		keep = r.animatedTick == r.ticksRun
	}
	if r.shared != nil {
		r.shared.release(r.ctx.Player, keep)
	}
	if r.task != nil {
		r.task.Stop()
	}
	r.complete(completed)
}

// stop cancels the run (ObstacleTask.stop,
// ObstacleRunner.Agility.js:384-391): anything that cancels
// this task (teleports, logout sweeps) must still unlock the
// player, finishing as incomplete.
func (r *obstacleRun) stop() {
	if r == nil {
		return
	}
	if !r.finished {
		r.finish(false)
		return
	}
	if r.task != nil {
		r.task.Stop()
	}
}

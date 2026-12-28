package agility

import (
	"osrs-go-server/internal/game"
)

// builders.go — the step-macro builders, ported from
// Builders.Agility.js (238 lines). ShortcutAnim is the ~35
// animation ids the courses do not use; the 14 macros build the
// step lists the shortcut templates name with {use, args}
// (ShortcutData.Agility.js MACROS :25-40). `climb` is Steps.climb
// (steps.go); `extinguishLights` is a no-op run step (no
// LightSources plugin in Go — PHASE58_PLAN.md §1.6).

// ShortcutAnim is the shortcut-animation table
// (Builders.Agility.js:4-40).
var ShortcutAnim = map[string]int{
	"CLIMB_OVER":            839,
	"SQUEEZE_WINDOW":        746,
	"SQUEEZE_WINDOW_OUT":    748,
	"SQUEEZE_RAILING":       1237,
	"CRAWL_DOWN_ROCKS":      1148,
	"CRAWL_UP_ROCKS":        737,
	"DUCK":                  2589,
	"INVISIBLE":             2590,
	"EMERGE":                2591,
	"CREVICE_IN":            2594,
	"CREVICE_OUT":           2595,
	"DARK_TUNNEL":           844,
	"JUTTING_WALL_LEFT":     3276,
	"JUTTING_WALL_RIGHT":    3277,
	"FIRE_GRAPPLE":          4455,
	"GRAPPLE_GRAPHIC":       760,
	"SPIKE_TRAP":            1111,
	"LEDGE_FINISH":          758,
	"FALL_INTO_WATER_LEFT":  2581,
	"FALL_INTO_WATER_RIGHT": 2582,
	"SWIM":                  772,
	"CLIMB_LOOP":            4435,
	"LEDGE_SIDESTEP_LEFT":   2757,
	"LEDGE_SIDESTEP_RIGHT":  7142,
	// From rsprox captures; the comments are the cache's gamevals.
	"CRUMBLED_WALL":         840,   // human_walk_crumbledwall
	"CLIMB_TRELLIS":         12091, // human_climb_trellis
	"WALK_BACKWARDS":        820,   // human_walk_b
	"LONG_CRAWL":            2796,  // human_longcrawl
	"SHORT_JUMP":            12196, // human_yama_shortjump01
	"STEPPING_STONE_JUMP":   769,   // human_steppingstonejump
	"GRAPPLE_CLIMB":         1779,  // xbows_human_fire_and_climb_grapple_fast
	"GRAPPLE_CLIMB_GRAPHIC": 3575,  // xbows_fire_and_climbed_grapple_spot_anim_fast
	"SWIM_CAVEWALL":         7702,  // human_swim_cavewall
	"SWIM_SHIPWALL":         7704,  // human_swim_shipwall
	"SWIM_HOLE_ENTER":       7705,  // human_swim_hole_enter
	"SWIM_HOLE_LEAVE":       7706,  // human_swim_hole_leave
}

const (
	// pipeSound is the crawl-through-a-pipe sound
	// (Builders.Agility.js:42).
	pipeSound = 2489
	// holeExitSound is the exit sound of the Piscatoris wall hole
	// (Builders.Agility.js:43).
	holeExitSound = 2490
	// underwallSound is the underwall tunnel sound
	// (Builders.Agility.js:44).
	underwallSound = 2452
)

// distance is the Chebyshev distance between two tiles
// (Builders.Agility.js:46-48).
func tileDistance(a, b game.Location) int {
	dx := a.X - b.X
	if dx < 0 {
		dx = -dx
	}
	dy := a.Y - b.Y
	if dy < 0 {
		dy = -dy
	}
	if dx > dy {
		return dx
	}
	return dy
}

// orderedEnds orders [from, to]: the end nearer the player first.
// When both are as many tiles away (a player off to one side),
// the straight-line distance decides, so they aren't sent round
// to the far side (Builders.Agility.js:50-61).
func orderedEnds(pos game.Location, ends [2]game.Location) [2]game.Location {
	a := tileDistance(pos, ends[0])
	b := tileDistance(pos, ends[1])
	if a != b {
		if a < b {
			return ends
		}
		return [2]game.Location{ends[1], ends[0]}
	}
	straight := func(end game.Location) int {
		dx := end.X - pos.X
		dy := end.Y - pos.Y
		return dx*dx + dy*dy
	}
	if straight(ends[0]) <= straight(ends[1]) {
		return ends
	}
	return [2]game.Location{ends[1], ends[0]}
}

// betweenStepsFn is a two-way crossing's step function: the player
// walks to the nearer end and cross(from, to, ctx) returns the
// steps to the other (Builders.Agility.js between :63-78).
func betweenStepsFn(endsFn func(*stepContext) [2]game.Location, crossFn func(from, to game.Location, ctx *stepContext) []step) func(*stepContext) []step {
	return func(ctx *stepContext) []step {
		ends := endsFn(ctx)
		ordered := orderedEnds(playerPos(ctx), ends)
		return crossFn(ordered[0], ordered[1], ctx)
	}
}

// betweenRouteFn is a two-way crossing's route: the nearer end
// (Builders.Agility.js between :63-78).
func betweenRouteFn(endsFn func(*stepContext) [2]game.Location) func(*stepContext) *game.Location {
	return func(ctx *stepContext) *game.Location {
		ends := endsFn(ctx)
		ordered := orderedEnds(playerPos(ctx), ends)
		to := ordered[0]
		return &to
	}
}

// stileStepsFn is a two-tile stile/fence across its rotated
// footprint, unless the data declares an axis
// (Builders.Agility.js stile :80-93). The axis falls back to the
// object's footprint (sizeY > sizeX means "y"); without a size
// seam the object reads 1x1 and the axis is "x". The default end
// message is "You climb over the stile."
func stileStepsFn(axis string, before, after, anim int, sizeFn func(*stepContext) (int, int)) func(*stepContext) []step {
	return func(ctx *stepContext) []step {
		_, to := stileEnds(ctx, axis, before, after, sizeFn)
		return climbOverSteps(to, anim, 1)
	}
}

// stileEnds computes a stile's two ends from the clicked loc.
// The first end is the `before` side, the second the `after` side.
func stileEnds(ctx *stepContext, axis string, before, after int, sizeFn func(*stepContext) (int, int)) (game.Location, game.Location) {
	obj := objectLoc(ctx)
	crossAxis := axis
	if crossAxis == "" {
		sx, sy := 1, 1
		if sizeFn != nil {
			sx, sy = sizeFn(ctx)
		}
		if sy > sx {
			crossAxis = "y"
		} else {
			crossAxis = "x"
		}
	}
	if crossAxis == "x" {
		return game.Location{X: obj.X + before, Y: obj.Y, Z: obj.Z},
			game.Location{X: obj.X + after, Y: obj.Y, Z: obj.Z}
	}
	return game.Location{X: obj.X, Y: obj.Y + before, Z: obj.Z},
		game.Location{X: obj.X, Y: obj.Y + after, Z: obj.Z}
}

// stileRouteFn is a stile's route: the nearer end.
func stileRouteFn(axis string, before, after int, sizeFn func(*stepContext) (int, int)) func(*stepContext) *game.Location {
	return func(ctx *stepContext) *game.Location {
		from, to := stileEnds(ctx, axis, before, after, sizeFn)
		ordered := orderedEnds(playerPos(ctx), [2]game.Location{from, to})
		first := ordered[0]
		return &first
	}
}

// climbOverSteps climbs over to a tile: one exact move
// (Builders.Agility.js climbOver :95-97).
func climbOverSteps(to game.Location, anim, ticks int) []step {
	return []step{{kind: stepMove, moveTo: to, moveAnim: anim, moveSpeed: [2]int{0, 60}, moveTicks: ticks}}
}

// jumpStep jumps to a tile (Builders.Agility.js jump :99-101).
func jumpStep(to game.Location, anim int) step {
	return step{kind: stepMove, moveTo: to, moveAnim: anim, moveSpeed: [2]int{15, 35}, moveTicks: -1}
}

// hopsSteps jumps across each tile in turn (stepping stones), a
// tick apart (Builders.Agility.js hops :103-111).
func hopsSteps(tiles ...game.Location) []step {
	steps := []step{}
	for i, tile := range tiles {
		if i > 0 {
			steps = append(steps, step{kind: stepWait, waitTicks: 1})
		}
		steps = append(steps, jumpStep(tile, Anim["JUMP"]))
	}
	return steps
}

// pipeSteps squeezes through a pipe in two crawls, via its middle
// tile, as captured (Builders.Agility.js pipe :113-133). A long
// pipe passes resume, the tile its second half starts from.
func pipeSteps(middle, to game.Location, resume *game.Location) []step {
	half := func(tile game.Location) step {
		return step{kind: stepMove, moveTo: tile, moveAnim: Anim["SQUEEZE_PIPE"], moveAnimDelay: 30, moveSpeed: [2]int{30, 126}, moveTicks: 4}
	}
	steps := []step{half(middle), {kind: stepSound, soundID: pipeSound}, {kind: stepWait, waitTicks: 1}}
	if resume != nil {
		steps = append(steps, step{kind: stepTele, teleTo: *resume}, step{kind: stepWait, waitTicks: 1})
	}
	return append(steps, half(to), step{kind: stepSound, soundID: pipeSound})
}

// tunnelSteps ducks under a wall: vanish into the tunnel and
// emerge at to (Builders.Agility.js tunnel :135-146).
func tunnelSteps(to game.Location, cycles int) []step {
	ticks := (cycles + 15) / 30 // Math.round(cycles / 30)
	return []step{
		{kind: stepMove, moveTo: to, moveAnim: ShortcutAnim["DUCK"], moveSpeed: [2]int{0, cycles}, moveTicks: 0},
		{kind: stepWait, waitTicks: 1},
		{kind: stepAnim, animID: ShortcutAnim["INVISIBLE"]},
		{kind: stepWait, waitTicks: ticks - 2},
		{kind: stepAnim, animID: ShortcutAnim["EMERGE"]},
		{kind: stepWait, waitTicks: 1},
		{kind: stepTele, teleTo: to},
	}
}

// stepTowardsLoc is one tile from `from` towards `to`
// (Builders.Agility.js stepTowards :148-151).
func stepTowardsLoc(from, to game.Location) game.Location {
	dx := 0
	if to.X > from.X {
		dx = 1
	} else if to.X < from.X {
		dx = -1
	}
	dy := 0
	if to.Y > from.Y {
		dy = 1
	} else if to.Y < from.Y {
		dy = -1
	}
	return game.Location{X: from.X + dx, Y: from.Y + dy, Z: from.Z}
}

// underwallSteps crosses an underwall tunnel in three one-tick
// legs — into the hole at enter, through the wall to exit, and
// out onto to (Builders.Agility.js underwall :153-167).
func underwallSteps(from, to game.Location, enter, exit *game.Location) []step {
	if enter == nil {
		e := stepTowardsLoc(from, to)
		enter = &e
	}
	if exit == nil {
		e := stepTowardsLoc(to, from)
		exit = &e
	}
	return []step{
		{kind: stepFace, faceTo: *enter},
		{kind: stepWait, waitTicks: 1},
		{kind: stepSound, soundID: underwallSound},
		{kind: stepMove, moveTo: *enter, moveAnim: ShortcutAnim["DUCK"], moveSpeed: [2]int{0, 30}, moveTicks: 1},
		{kind: stepMove, moveTo: *exit, moveAnim: ShortcutAnim["INVISIBLE"], moveSpeed: [2]int{0, 30}, moveTicks: 1},
		{kind: stepMove, moveTo: to, moveAnim: ShortcutAnim["EMERGE"], moveSpeed: [2]int{0, 30}, moveTicks: 1},
	}
}

// holeSteps crosses the Piscatoris Fishing Colony wall hole
// (Builders.Agility.js hole :169-179).
func holeSteps(from, to game.Location) []step {
	return []step{
		{kind: stepSound, soundID: pipeSound},
		{kind: stepMove, moveTo: stepTowardsLoc(from, to), moveAnim: ShortcutAnim["DUCK"], moveSpeed: [2]int{0, 50}, moveTicks: 2},
		{kind: stepMove, moveTo: stepTowardsLoc(to, from), moveAnim: ShortcutAnim["INVISIBLE"], moveSpeed: [2]int{0, 100}, moveTicks: 3},
		{kind: stepSound, soundID: holeExitSound},
		{kind: stepMove, moveTo: to, moveAnim: ShortcutAnim["EMERGE"], moveSpeed: [2]int{15, 33}, moveTicks: 1},
	}
}

// creviceSteps crawls into a crevice at entry, through to far,
// and out onto exit (Builders.Agility.js crevice :181-188).
func creviceSteps(entry, far, exit game.Location, crawlTicks int) []step {
	return []step{
		{kind: stepMove, moveTo: entry, moveAnim: ShortcutAnim["CREVICE_IN"], moveSpeed: [2]int{0, 30}, moveTicks: -1},
		{kind: stepMove, moveTo: far, moveAnim: ShortcutAnim["INVISIBLE"], moveSpeed: [2]int{0, crawlTicks * 30}, moveTicks: crawlTicks},
		{kind: stepMove, moveTo: exit, moveAnim: ShortcutAnim["CREVICE_OUT"], moveSpeed: [2]int{0, 60}, moveTicks: -1},
	}
}

// crawlDownSteps crawls backwards down a rock face to bottom,
// still facing face (Builders.Agility.js crawlDown :190-197).
func crawlDownSteps(face, bottom game.Location, dir int) []step {
	return []step{
		{kind: stepFace, faceTo: face},
		{kind: stepWait, waitTicks: 1},
		{kind: stepMove, moveTo: bottom, moveAnim: ShortcutAnim["CRAWL_DOWN_ROCKS"], moveSpeed: [2]int{0, 120}, moveDir: dir, moveTicks: 4},
	}
}

// crawlUpSteps climbs up a rock face along path with the climbing
// walk animation (Builders.Agility.js crawlUp :199-201).
func crawlUpSteps(path ...game.Location) []step {
	render := ShortcutAnim["CRAWL_UP_ROCKS"]
	return []step{
		{kind: stepRender, renderID: &render},
		{kind: stepWalk, walk: path},
		{kind: stepRender, renderID: nil},
	}
}

// hurdleSteps runs up to near and hurdles the fence onto far
// (Builders.Agility.js hurdle :203-212).
func hurdleSteps(near, far game.Location) []step {
	return []step{
		{kind: stepFace, faceTo: near},
		{kind: stepMove, moveTo: near, moveAnim: Anim["RUN_UP"], moveSpeed: [2]int{0, 60}, moveTicks: -1},
		{kind: stepAnim, animID: Anim["JUMP_HURDLE"]},
		{kind: stepWait, waitTicks: 1},
		{kind: stepMove, moveTo: far, moveSpeed: [2]int{0, 15}, moveTicks: -1},
	}
}

// ropeSwingSteps swings on the rope to `to`
// (Builders.Agility.js ropeSwing :214-220).
func ropeSwingSteps(to game.Location) []step {
	return []step{
		{kind: stepObjAnim, objAnimID: Anim["OBJECT_ROPE_SWING"]},
		{kind: stepMove, moveTo: to, moveAnim: Anim["ROPE_SWING"], moveSpeed: [2]int{30, 60}, moveTicks: 2},
	}
}

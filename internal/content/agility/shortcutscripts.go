package agility

import (
	"fmt"

	"osrs-go-server/internal/game"
)

// shortcutscripts.go — the region script functions, ported from
// shortcuts/Common.Agility.js, CourseEntrances.Agility.js,
// Misthalin.Agility.js, Asgarnia.Agility.js, Karamja.Agility.js,
// Desert.Agility.js, Fremennik.Agility.js, Kourend.Agility.js,
// Wilderness.Agility.js and Wyrmscraig.Agility.js. Each script
// takes its entry's `params` and returns the parts of the
// obstacle the data can't say: `route`, `precondition`, `steps`
// (and, for two scripts, a context-dependent `level` or `fail`).
// Scripts are registered by name in `shortcutScripts` for the
// compiler's script dispatch (ShortcutData.Agility.js SCRIPTS
// :13-24).
//
// Two deviations (see the final report): the Wilderness ridge
// scripts' loc swap (openRidgeDoor/openRidgeGates) has no Go
// seam — the run steps are kept and no-op, so the gate/door does
// not visually open, but the forced walk still crosses; and the
// `extinguishLights` macro is a no-op (shortcutdata.go).

// shortcutScripts is the script registry, keyed by the JSON
// `script` name.
var shortcutScripts = map[string]scriptFunc{
	"monkeyBars":             monkeyBars,
	"looseRailing":           looseRailing,
	"climbOverLoc":           climbOverLoc,
	"yanilleClimbingRocks":   yanilleClimbingRocks,
	"barbarianOutpostPipe":   barbarianOutpostPipe,
	"lumbridgeBasementHole":  lumbridgeBasementHole,
	"zanarisJuttingWall":     zanarisJuttingWall,
	"taverleyDragonRock":     taverleyDragonRock,
	"taverleySpikes":         taverleySpikes,
	"brimhavenRiver":         brimhavenRiver,
	"karamjaStrongTree":      karamjaStrongTree,
	"karamjaVines":           karamjaVines,
	"pyramidClimbingRocks":   pyramidClimbingRocks,
	"rellekkaFence":          rellekkaFence,
	"rellekkaBrokenBridge":   rellekkaBrokenBridge,
	"neitiznotRopeBridge":    neitiznotRopeBridge,
	"basaltRocks":            basaltRocks,
	"fremennikStrangeFloor":  fremennikStrangeFloor,
	"trollheimRocks":         trollheimRocks,
	"trollheimRockStep":      trollheimRockStep,
	"trollheimHandholds":     trollheimHandholds,
	"rockslide":              rockslide,
	"arceuusLibraryRailing":  arceuusLibraryRailing,
	"arceuusBoulder":         arceuusBoulder,
	"strongholdSlayerTunnel": strongholdSlayerTunnel,
	"wildernessRidgeIn":      wildernessRidgeIn,
	"wildernessRidgeOut":     wildernessRidgeOut,
	"gwdJuttingWall":         gwdJuttingWall,
	"revenantPillar":         revenantPillar,
	"wyrmscraigStones":       wyrmscraigStones,
	"wyrmscraigCliff":        wyrmscraigCliff,
}

// paramTiles converts a params tile list to []game.Location.
func paramTiles(p scriptParams, name string) ([]game.Location, error) {
	return p.Tiles(name)
}

// ---- Common.Agility.js (44 lines) ----

// monkeyBars swings monkey bars that run north-south, entered
// from the tile east of the loc (Common.Agility.js:10-19).
func monkeyBars(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	south, err := params.Int("south", 0)
	if err != nil {
		return scriptResult{}, err
	}
	north, err := params.Int("north", 0)
	if err != nil {
		return scriptResult{}, err
	}
	return scriptResult{
		Route: func(ctx *stepContext) *game.Location {
			obj := objectLoc(ctx)
			return &game.Location{X: obj.X + 1, Y: obj.Y, Z: obj.Z}
		},
		Steps: func(ctx *stepContext) []step {
			obj := objectLoc(ctx)
			farY := south
			if obj.Y == south {
				farY = north
			}
			render := Anim["MONKEY_BARS_CROSS"]
			return []step{
				{kind: stepAnim, animID: Anim["MONKEY_BARS_JUMP"]},
				{kind: stepRender, renderID: &render},
				{kind: stepWalk, walk: []game.Location{{X: obj.X + 1, Y: farY, Z: -1}}},
				{kind: stepRender, renderID: nil},
				{kind: stepAnim, animID: Anim["MONKEY_BARS_DROP"]},
			}
		},
	}, nil
}

// looseRailing squeezes through a loose railing between the
// railing tile and `other` (Common.Agility.js:22-27).
func looseRailing(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	other, err := params.Tile("other")
	if err != nil {
		return scriptResult{}, err
	}
	return scriptResult{
		Steps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			onRailing := pos.X == obj.X && pos.Y == obj.Y
			dest := other
			if !onRailing {
				dest = game.Location{X: obj.X, Y: obj.Y, Z: -1}
			}
			return []step{{kind: stepMove, moveTo: dest, moveAnim: ShortcutAnim["SQUEEZE_RAILING"], moveSpeed: [2]int{0, 60}, moveTicks: 2}}
		},
	}, nil
}

// climbOverLoc climbs over the loc to the tile beyond it, north
// or south of the player (Common.Agility.js:30-32).
func climbOverLoc(_ scriptParams, _ *shortcutEntry) (scriptResult, error) {
	return scriptResult{
		Steps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			dy := 1
			if pos.Y > obj.Y {
				dy = -1
			}
			return climbOverSteps(game.Location{X: obj.X, Y: obj.Y + dy, Z: -1}, ShortcutAnim["CLIMB_OVER"], 1)
		},
	}, nil
}

// yanilleClimbingRocks is Yanille's north wall rocks: a one-way
// climb out of town; the capture has no sequence
// (Common.Agility.js:35-43).
func yanilleClimbingRocks(_ scriptParams, _ *shortcutEntry) (scriptResult, error) {
	return scriptResult{
		Route: func(ctx *stepContext) *game.Location {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			if pos.Y > obj.Y {
				return nil
			}
			return &game.Location{X: obj.X, Y: obj.Y, Z: obj.Z}
		},
		Precondition: func(ctx *stepContext) string {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			if pos.Y > obj.Y {
				return "You can't climb up the rocks from this side."
			}
			return ""
		},
		Steps: func(ctx *stepContext) []step {
			obj := objectLoc(ctx)
			return []step{
				{kind: stepMove, moveTo: game.Location{X: obj.X, Y: obj.Y + 3, Z: obj.Z}, moveSpeed: [2]int{0, 60}, moveTicks: 1},
				{kind: stepSound, soundID: 2453},
				{kind: stepMsg, msg: "You climb over the wall.", msgKind: msgPlain},
			}
		},
	}, nil
}

// ---- CourseEntrances.Agility.js (17 lines) ----

// barbarianOutpostPipe squeezes through the pipe into or out of
// the Barbarian Outpost course, from `northOfY` or below
// (CourseEntrances.Agility.js:6-16).
func barbarianOutpostPipe(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	northOfY, err := params.Int("northOfY", 0)
	if err != nil {
		return scriptResult{}, err
	}
	north, err := params.Tile("north")
	if err != nil {
		return scriptResult{}, err
	}
	south, err := params.Tile("south")
	if err != nil {
		return scriptResult{}, err
	}
	fromNorth := func(ctx *stepContext) bool { return playerPos(ctx).Y >= northOfY }
	return scriptResult{
		Route: func(ctx *stepContext) *game.Location {
			if fromNorth(ctx) {
				return &north
			}
			return &south
		},
		Steps: func(ctx *stepContext) []step {
			northbound := fromNorth(ctx)
			dest := north
			dir := 0 // north
			if northbound {
				dest = south
				dir = 2 // south
			}
			return []step{
				{kind: stepWait, waitTicks: 1},
				// In RSProx 1060 and 1061, the squeeze starts
				// with the exact move.
				{kind: stepMove, moveTo: dest, moveAnim: Anim["SQUEEZE_PIPE"], moveAnimDelay: 30, moveSpeed: [2]int{30, 126}, moveDir: dir, moveTicks: 4},
			}
		},
	}, nil
}

// ---- Misthalin.Agility.js (35 lines) ----

// lumbridgeBasementHole crawls through the Lumbridge castle
// basement hole, away from the player's side
// (Misthalin.Agility.js:7-12).
func lumbridgeBasementHole(_ scriptParams, _ *shortcutEntry) (scriptResult, error) {
	return scriptResult{
		Steps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			destY := obj.Y - 1
			if pos.Y <= obj.Y {
				destY = obj.Y + 3
			}
			return []step{{kind: stepMove, moveTo: game.Location{X: obj.X, Y: destY, Z: -1}, moveAnim: Anim["SQUEEZE_PIPE"], moveSpeed: [2]int{0, 90}, moveTicks: 2}}
		},
	}, nil
}

// zanarisJuttingWall shimmies past the Zanaris jutting walls to
// the other side of `pivot`'s row (Misthalin.Agility.js:14-34).
func zanarisJuttingWall(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	pivot, err := params.Int("pivot", 0)
	if err != nil {
		return scriptResult{}, err
	}
	return scriptResult{
		Steps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			southward := pos.Y >= pivot
			destY := obj.Y + 1
			anim := ShortcutAnim["JUTTING_WALL_RIGHT"]
			if southward {
				destY = obj.Y - 1
				anim = ShortcutAnim["JUTTING_WALL_LEFT"]
			}
			return []step{
				{kind: stepSound, soundID: 2489},
				{kind: stepMsg, msg: "You try to squeeze past.", msgKind: msgPlain},
				{kind: stepMove, moveTo: game.Location{X: obj.X, Y: destY, Z: -1}, moveAnim: anim, moveSpeed: [2]int{28, 124}, moveTicks: 5},
				{kind: stepSound, soundID: 2490},
			}
		},
	}, nil
}

// ---- Asgarnia.Agility.js (44 lines) ----

// spikeJump is Taverley Dungeon's floor-spike jump: run up, leap
// over, and land on the far side; a failed jump springs the trap
// (Asgarnia.Agility.js:5-19).
func spikeJump(from, to game.Location, ctx *stepContext, trap bool, landing map[string]game.Location) []step {
	obj := objectLoc(ctx)
	east := to.X > from.X
	runToX := obj.X + 1
	if !east {
		runToX = obj.X - 1
	}
	steps := []step{
		{kind: stepFace, faceTo: game.Location{X: obj.X, Y: obj.Y, Z: -1}},
		{kind: stepMove, moveTo: game.Location{X: runToX, Y: obj.Y, Z: -1}, moveAnim: Anim["RUN_UP"], moveSpeed: [2]int{0, 60}, moveTicks: -1},
		{kind: stepAnim, animID: Anim["JUMP_HURDLE"]},
		{kind: stepWait, waitTicks: 1},
	}
	if trap {
		steps = append(steps,
			step{kind: stepHit, hitKind: hitRange, hitMin: 1, hitMax: 4},
			step{kind: stepMsg, msg: "You trigger the trap as you jump over it.", msgKind: msgPlain},
			step{kind: stepObjAnim, objAnimID: ShortcutAnim["SPIKE_TRAP"]},
		)
	}
	land := landing["west"]
	if east {
		land = landing["east"]
	}
	steps = append(steps, step{kind: stepMove, moveTo: land, moveSpeed: [2]int{0, 20}, moveTicks: -1})
	return steps
}

// taverleyDragonRock is the Taverley Dungeon rock up to (and down
// from) the blue dragon ledge (Asgarnia.Agility.js:24-28).
func taverleyDragonRock(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	ledge, err := params.Tile("ledge")
	if err != nil {
		return scriptResult{}, err
	}
	foot, err := params.Tile("foot")
	if err != nil {
		return scriptResult{}, err
	}
	ground, err := params.Tile("ground")
	if err != nil {
		return scriptResult{}, err
	}
	return scriptResult{
		Steps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			if pos.Z == 0 {
				steps := []step{jumpStep(game.Location{X: obj.X, Y: obj.Y, Z: -1}, Anim["JUMP"])}
				steps = append(steps,
					step{kind: stepAnim, animID: Anim["JUMP_SHORT"]},
					step{kind: stepWait, waitTicks: 1},
					step{kind: stepAnim, animID: Anim["LAND"]},
					step{kind: stepTele, teleTo: ledge},
				)
				return steps
			}
			steps := []step{
				{kind: stepAnim, animID: Anim["LEAP"]},
				{kind: stepWait, waitTicks: 1},
				{kind: stepAnim, animID: Anim["LAND"]},
				{kind: stepTele, teleTo: foot},
				{kind: stepWait, waitTicks: 1},
			}
			return append(steps, jumpStep(ground, Anim["JUMP"]))
		},
	}, nil
}

// taverleySpikes is Taverley Dungeon's floor spikes between
// `ends`; a failed jump springs the trap
// (Asgarnia.Agility.js:31-43).
func taverleySpikes(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	ends, err := paramTiles(params, "ends")
	if err != nil {
		return scriptResult{}, err
	}
	if len(ends) != 2 {
		return scriptResult{}, fmt.Errorf("taverleySpikes: ends must be two tiles")
	}
	landingParams, err := params.Map("landing")
	if err != nil {
		return scriptResult{}, err
	}
	landing := map[string]game.Location{}
	for _, side := range []string{"east", "west"} {
		t, err := landingParams.Tile(side)
		if err != nil {
			return scriptResult{}, err
		}
		landing[side] = t
	}
	endsFn := func(*stepContext) [2]game.Location { return [2]game.Location{ends[0], ends[1]} }
	cross := func(from, to game.Location, ctx *stepContext) []step {
		return spikeJump(from, to, ctx, false, landing)
	}
	return scriptResult{
		Route: betweenRouteFn(endsFn),
		Steps: betweenStepsFn(endsFn, cross),
		FailSteps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			to := ends[0]
			if pos.X < obj.X {
				to = ends[1]
			}
			return spikeJump(game.Location{X: pos.X, Y: pos.Y, Z: -1}, to, ctx, true, landing)
		},
	}, nil
}

// ---- Karamja.Agility.js (67 lines) ----

// channelLength is the tiles across a channel, from one end to
// the other (Karamja.Agility.js:5-7).
func channelLength(from, to game.Location) int {
	dx := to.X - from.X
	if dx < 0 {
		dx = -dx
	}
	dy := to.Y - from.Y
	if dy < 0 {
		dy = -dy
	}
	if dx > dy {
		return dx
	}
	return dy
}

type riverCrossing struct {
	firstRockX int
	tiles      []game.Location
}

// brimhavenRiver is Brimhaven Dungeon's two river crossings near
// the red dragons (Karamja.Agility.js:16-36).
func brimhavenRiver(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	splitY, err := params.Int("splitY", 0)
	if err != nil {
		return scriptResult{}, err
	}
	islandLevel, err := params.Int("islandLevel", 56)
	if err != nil {
		return scriptResult{}, err
	}
	awayLevel, err := params.Int("awayLevel", 1)
	if err != nil {
		return scriptResult{}, err
	}
	rivers := map[string]riverCrossing{}
	for _, side := range []string{"north", "south"} {
		m, err := params.Map(side)
		if err != nil {
			return scriptResult{}, err
		}
		firstRockX, err := m.Int("firstRockX", 0)
		if err != nil {
			return scriptResult{}, err
		}
		tiles, err := m.Tiles("tiles")
		if err != nil {
			return scriptResult{}, err
		}
		rivers[side] = riverCrossing{firstRockX: firstRockX, tiles: tiles}
	}
	crossing := func(ctx *stepContext) (river riverCrossing, isNorth bool, forward bool) {
		obj := objectLoc(ctx)
		if obj.Y > splitY {
			river, isNorth = rivers["north"], true
		} else {
			river, isNorth = rivers["south"], false
		}
		forward = obj.X == river.firstRockX
		return river, isNorth, forward
	}
	orderedTiles := func(ctx *stepContext) []game.Location {
		river, _, forward := crossing(ctx)
		tiles := river.tiles
		if !forward {
			rev := make([]game.Location, len(tiles))
			for i, t := range tiles {
				rev[len(tiles)-1-i] = t
			}
			tiles = rev
		}
		return tiles
	}
	return scriptResult{
		Level: func(ctx *stepContext) int {
			_, isNorth, forward := crossing(ctx)
			// Both stretches lead to the dragon island on the
			// north crossing's reverse route and the south
			// crossing's forward route; their return directions
			// are always available.
			toIsland := (!forward && isNorth) || (forward && !isNorth)
			if toIsland {
				return islandLevel
			}
			return awayLevel
		},
		Route: func(ctx *stepContext) *game.Location {
			tiles := orderedTiles(ctx)
			start := game.Location{X: tiles[0].X, Y: tiles[0].Y, Z: 0}
			return &start
		},
		Steps: func(ctx *stepContext) []step {
			tiles := orderedTiles(ctx)
			rocks := tiles[1 : len(tiles)-1]
			shore := tiles[len(tiles)-1]
			return hopsSteps(append(rocks, shore)...)
		},
	}, nil
}

// karamjaStrongTree is the Strong Tree's grapple across the two
// channels between Musa Point (north) and the Harpie bug swarms
// (south) (Karamja.Agility.js:45-58).
func karamjaStrongTree(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	islandY, err := params.Int("islandY", 0)
	if err != nil {
		return scriptResult{}, err
	}
	barehanded, err := params.Bool("barehanded", false)
	if err != nil {
		return scriptResult{}, err
	}
	ends := map[string][2]game.Location{}
	for _, side := range []string{"north", "south"} {
		tiles, err := paramTiles(params, side)
		if err != nil {
			return scriptResult{}, err
		}
		if len(tiles) != 2 {
			return scriptResult{}, fmt.Errorf("karamjaStrongTree: %s must be two tiles", side)
		}
		ends[side] = [2]game.Location{tiles[0], tiles[1]}
	}
	endsFn := func(ctx *stepContext) [2]game.Location {
		if playerPos(ctx).Y >= islandY {
			return ends["north"]
		}
		return ends["south"]
	}
	cross := func(from, to game.Location, ctx *stepContext) []step {
		if barehanded {
			length := channelLength(from, to)
			return []step{
				{kind: stepMove, moveTo: to, moveAnim: Anim["CLIMB_ROCKS"], moveSpeed: [2]int{0, 30 * length}, moveTicks: length},
				{kind: stepAnim, animID: -1},
			}
		}
		obj := objectLoc(ctx)
		return []step{
			{kind: stepFace, faceTo: game.Location{X: obj.X, Y: obj.Y, Z: -1}},
			{kind: stepAnim, animID: ShortcutAnim["FIRE_GRAPPLE"]},
			{kind: stepGfx, gfxID: ShortcutAnim["GRAPPLE_GRAPHIC"]},
			{kind: stepWait, waitTicks: 6},
			{kind: stepAnim, animID: -1},
			{kind: stepTele, teleTo: to},
		}
	}
	return scriptResult{
		Route: betweenRouteFn(endsFn),
		Steps: betweenStepsFn(endsFn, cross),
	}, nil
}

// karamjaVines crosses the vines between the north and south of
// the island (Karamja.Agility.js:61-66).
func karamjaVines(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	splitY, err := params.Int("splitY", 0)
	if err != nil {
		return scriptResult{}, err
	}
	north, err := params.Tile("north")
	if err != nil {
		return scriptResult{}, err
	}
	south, err := params.Tile("south")
	if err != nil {
		return scriptResult{}, err
	}
	return scriptResult{
		Steps: func(ctx *stepContext) []step {
			obj := objectLoc(ctx)
			dest := south
			if obj.Y <= splitY {
				dest = north
			}
			return []step{
				{kind: stepMove, moveTo: dest, moveAnim: Anim["CLIMB_ROCKS"], moveSpeed: [2]int{0, 180}, moveTicks: 5},
				{kind: stepAnim, animID: -1},
			}
		},
	}, nil
}

// ---- Desert.Agility.js (16 lines) ----

// pyramidClimbingRocks is the Agility Pyramid's climbing rocks
// on its west side, four tiles to the other side
// (Desert.Agility.js:6-15).
func pyramidClimbingRocks(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	simonX, err := params.Int("simonX", 3346)
	if err != nil {
		return scriptResult{}, err
	}
	return scriptResult{
		Level: func(ctx *stepContext) int {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			delta := 4
			if pos.X > obj.X {
				delta = -4
			}
			destinationX := pos.X + delta
			after := destinationX - simonX
			if after < 0 {
				after = -after
			}
			before := pos.X - simonX
			if before < 0 {
				before = -before
			}
			if after < before {
				return 1
			}
			return 30
		},
		Steps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			delta := 4
			if pos.X > obj.X {
				delta = -4
			}
			return []step{
				{kind: stepMove, moveTo: game.Location{X: pos.X + delta, Y: pos.Y, Z: -1}, moveAnim: Anim["CLIMB_ROCKS"], moveSpeed: [2]int{0, 120}, moveTicks: 3},
				{kind: stepAnim, animID: -1},
			}
		},
	}, nil
}

// ---- Fremennik.Agility.js (113 lines) ----

// rellekkaFence is Rellekka's broken fence, only climbed into
// the town, from the west of `westOfX`
// (Fremennik.Agility.js:11-13).
func rellekkaFence(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	westOfX, err := params.Int("westOfX", 0)
	if err != nil {
		return scriptResult{}, err
	}
	return scriptResult{
		Precondition: func(ctx *stepContext) string {
			if playerPos(ctx).X >= westOfX {
				return "You can't climb the fence from this side."
			}
			return ""
		},
	}, nil
}

// rellekkaBrokenBridge is the Rellekka broken bridge to the
// Fremennik Slayer Dungeon side, from `eastEnd` or the west
// (Fremennik.Agility.js:16-31).
func rellekkaBrokenBridge(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	eastEnd, err := params.Tile("eastEnd")
	if err != nil {
		return scriptResult{}, err
	}
	return scriptResult{
		Route: func(ctx *stepContext) *game.Location {
			obj := objectLoc(ctx)
			return &game.Location{X: obj.X, Y: obj.Y, Z: obj.Z}
		},
		Steps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			fromEast := pos.X == eastEnd.X && pos.Y == eastEnd.Y
			dx := 1
			if fromEast {
				dx = -1
			}
			steps := []step{}
			if !fromEast {
				steps = append(steps, step{kind: stepAnim, animID: Anim["LEDGE_TURN"], animDelay: 10})
			}
			render := Anim["LEDGE_WALK"]
			if fromEast {
				render = Anim["LEDGE_WALK_BACK"]
			}
			steps = append(steps,
				step{kind: stepWait, waitTicks: 1},
				step{kind: stepRender, renderID: &render},
				step{kind: stepWalk, walk: []game.Location{{X: pos.X + dx*2, Y: pos.Y, Z: -1}}},
				step{kind: stepRender, renderID: nil},
			)
			if fromEast {
				steps = append(steps, step{kind: stepAnim, animID: ShortcutAnim["LEDGE_FINISH"]})
			}
			steps = append(steps, step{kind: stepWalk, walk: []game.Location{{X: pos.X + dx*3, Y: pos.Y, Z: -1}}})
			return steps
		},
	}, nil
}

// neitiznotRopeBridge is a Neitiznot rope bridge, `length` tiles
// to the far side (Fremennik.Agility.js:34-36).
func neitiznotRopeBridge(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	length, err := params.Int("length", 0)
	if err != nil {
		return scriptResult{}, err
	}
	return scriptResult{
		Steps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			dy := length
			if pos.Y > obj.Y {
				dy = -length
			}
			return []step{{kind: stepWalk, walk: []game.Location{{X: pos.X, Y: pos.Y + dy, Z: -1}}}}
		},
	}, nil
}

// basaltRocks are the Lighthouse basalt rocks: each take-off tile
// jumps to its pair across the water, the pair whose landing is
// nearest the clicked rock (Fremennik.Agility.js:42-56).
func basaltRocks(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	jumpsRaw, err := params.List("jumps")
	if err != nil {
		return scriptResult{}, err
	}
	pairs := [][2]game.Location{}
	for _, j := range jumpsRaw {
		ab, err := asTiles(j, "basaltRocks jumps")
		if err != nil {
			return scriptResult{}, err
		}
		if len(ab) != 2 {
			return scriptResult{}, fmt.Errorf("basaltRocks: each jump must be two tiles")
		}
		pairs = append(pairs, [2]game.Location{ab[0], ab[1]}, [2]game.Location{ab[1], ab[0]})
	}
	beach, err := params.Map("beach")
	if err != nil {
		return scriptResult{}, err
	}
	beachObject, err := beach.Int("object", 0)
	if err != nil {
		return scriptResult{}, err
	}
	beachY, err := beach.Int("y", 0)
	if err != nil {
		return scriptResult{}, err
	}
	shore, err := params.Map("shore")
	if err != nil {
		return scriptResult{}, err
	}
	shoreObject, err := shore.Int("object", 0)
	if err != nil {
		return scriptResult{}, err
	}
	shoreY, err := shore.Int("y", 0)
	if err != nil {
		return scriptResult{}, err
	}
	jumpFor := func(ctx *stepContext) [2]game.Location {
		obj := objectLoc(ctx)
		pos := playerPos(ctx)
		score := func(p [2]game.Location) float64 {
			return float64(tileDistance(p[1], obj)) + float64(tileDistance(p[0], pos))*0.1
		}
		best := pairs[0]
		bestScore := score(best)
		for _, p := range pairs[1:] {
			if s := score(p); s < bestScore {
				best, bestScore = p, s
			}
		}
		return best
	}
	return scriptResult{
		Precondition: func(ctx *stepContext) string {
			pos := playerPos(ctx)
			if objectID(ctx) == beachObject && pos.Y <= beachY {
				return "You're already at the beach."
			}
			if objectID(ctx) == shoreObject && pos.Y >= shoreY {
				return "You're already at the shore."
			}
			return ""
		},
		Route: func(ctx *stepContext) *game.Location {
			jump := jumpFor(ctx)
			return &game.Location{X: jump[0].X, Y: jump[0].Y, Z: 0}
		},
		Steps: func(ctx *stepContext) []step {
			jump := jumpFor(ctx)
			return []step{{kind: stepMove, moveTo: jump[1], moveAnim: Anim["FAIL_JUMP"], moveSpeed: [2]int{15, 35}, moveTicks: -1}}
		},
	}, nil
}

// strangeFloorCrack is one side of the Fremennik Slayer Dungeon
// strange floor (Fremennik.Agility.js:59-78).
type strangeFloorCrack struct {
	westStart, eastStart     game.Location
	westLanding, eastLanding game.Location
}

// fremennikStrangeFloor leaps the strange floor to the
// pyrefiends, at either crack (Fremennik.Agility.js:59-78).
func fremennikStrangeFloor(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	westCrack, err := params.Tile("westCrack")
	if err != nil {
		return scriptResult{}, err
	}
	cracks := map[string]strangeFloorCrack{}
	for _, side := range []string{"west", "east"} {
		m, err := params.Map(side)
		if err != nil {
			return scriptResult{}, err
		}
		c := strangeFloorCrack{}
		if c.westStart, err = m.Tile("westStart"); err != nil {
			return scriptResult{}, err
		}
		if c.eastStart, err = m.Tile("eastStart"); err != nil {
			return scriptResult{}, err
		}
		if c.westLanding, err = m.Tile("westLanding"); err != nil {
			return scriptResult{}, err
		}
		if c.eastLanding, err = m.Tile("eastLanding"); err != nil {
			return scriptResult{}, err
		}
		cracks[side] = c
	}
	crackFor := func(ctx *stepContext) strangeFloorCrack {
		obj := objectLoc(ctx)
		if obj.X == westCrack.X && obj.Y == westCrack.Y {
			return cracks["west"]
		}
		return cracks["east"]
	}
	return scriptResult{
		Route: func(ctx *stepContext) *game.Location {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			crack := crackFor(ctx)
			if pos.X < obj.X {
				return &crack.westStart
			}
			return &crack.eastStart
		},
		Steps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			crack := crackFor(ctx)
			finish := crack.eastLanding
			if pos.X >= obj.X {
				finish = crack.westLanding
			}
			// As captured (rsprox 2952): a 2-tile run-up with
			// sound 2464, the 2-tile hurdle a tick later.
			stride := 2
			if finish.X < pos.X {
				stride = -2
			}
			return []step{
				{kind: stepSound, soundID: 2464},
				{kind: stepMove, moveTo: game.Location{X: pos.X + stride, Y: pos.Y, Z: -1}, moveAnim: Anim["RUN_UP"], moveSpeed: [2]int{8, 50}, moveTicks: 1},
				{kind: stepMove, moveTo: finish, moveAnim: Anim["JUMP_HURDLE"], moveSpeed: [2]int{8, 50}, moveTicks: 1},
			}
		},
	}, nil
}

// trollheimRocks climbs a Trollheim rock three tiles east or
// west, depending on which side the player is
// (Fremennik.Agility.js:81-86).
func trollheimRocks(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	eastOfX, err := params.Int("eastOfX", 0)
	if err != nil {
		return scriptResult{}, err
	}
	eastStep, err := params.Int("eastStep", 0)
	if err != nil {
		return scriptResult{}, err
	}
	return scriptResult{
		Steps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			stride := -eastStep
			if pos.X >= eastOfX {
				stride = eastStep
			}
			return []step{
				{kind: stepMove, moveTo: game.Location{X: pos.X + stride, Y: pos.Y, Z: -1}, moveAnim: Anim["CLIMB_ROCKS"], moveSpeed: [2]int{0, 60}, moveTicks: -1},
				{kind: stepAnim, animID: -1},
			}
		},
	}, nil
}

// trollheimRockStep steps over the low rocks on the paths to
// Trollheim, along y near `alongY`, otherwise along x
// (Fremennik.Agility.js:92-101).
func trollheimRockStep(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	alongY, err := paramTiles(params, "alongY")
	if err != nil {
		return scriptResult{}, err
	}
	var delay *int
	var speed *[2]int
	if v, ok := params["delay"]; ok && v != nil {
		d, err := asInt(v, "trollheimRockStep delay")
		if err != nil {
			return scriptResult{}, err
		}
		delay = &d
	}
	if v, ok := params["speed"]; ok && v != nil {
		sp, ok := v.([]any)
		if !ok || len(sp) != 2 {
			return scriptResult{}, fmt.Errorf("trollheimRockStep: speed must be [lo, hi]")
		}
		lo, err := asInt(sp[0], "trollheimRockStep speed")
		if err != nil {
			return scriptResult{}, err
		}
		hi, err := asInt(sp[1], "trollheimRockStep speed")
		if err != nil {
			return scriptResult{}, err
		}
		speed = &[2]int{lo, hi}
	}
	return scriptResult{
		Steps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			vertical := false
			for _, t := range alongY {
				if tileDistance(obj, t) <= 3 {
					vertical = true
					break
				}
			}
			var dest game.Location
			if vertical {
				dy := 1
				if pos.Y > obj.Y {
					dy = -1
				}
				dest = game.Location{X: obj.X, Y: obj.Y + dy, Z: -1}
			} else {
				dx := 1
				if pos.X > obj.X {
					dx = -1
				}
				dest = game.Location{X: obj.X + dx, Y: obj.Y, Z: -1}
			}
			st := climbOverSteps(dest, ShortcutAnim["CLIMB_OVER"], 1)[0]
			if speed != nil {
				st.moveSpeed = *speed
				if delay != nil {
					st.moveAnimDelay = *delay
				}
			}
			return []step{st}
		},
	}, nil
}

// trollheimHandholds climbs the Trollheim handholds: up the cliff
// from below `topY`, or two tiles across along it
// (Fremennik.Agility.js:104-107).
func trollheimHandholds(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	topY, err := params.Int("topY", 0)
	if err != nil {
		return scriptResult{}, err
	}
	top, err := params.Tile("top")
	if err != nil {
		return scriptResult{}, err
	}
	landing, err := params.Tile("landing")
	if err != nil {
		return scriptResult{}, err
	}
	return scriptResult{
		Route: func(ctx *stepContext) *game.Location {
			obj := objectLoc(ctx)
			if obj.Y >= topY {
				return &top
			}
			return &game.Location{X: obj.X, Y: obj.Y, Z: obj.Z}
		},
		Steps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			if obj.Y >= topY {
				return climbOverSteps(landing, ShortcutAnim["CLIMB_OVER"], 1)
			}
			dy := 2
			if pos.Y > obj.Y {
				dy = -2
			}
			return climbOverSteps(game.Location{X: obj.X, Y: obj.Y + dy, Z: -1}, ShortcutAnim["CLIMB_OVER"], 1)
		},
	}, nil
}

// rockslide climbs over the Mountain Camp rockslide to the row on
// the far side (Fremennik.Agility.js:110-112).
func rockslide(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	northY, err := params.Int("northY", 0)
	if err != nil {
		return scriptResult{}, err
	}
	southY, err := params.Int("southY", 0)
	if err != nil {
		return scriptResult{}, err
	}
	return scriptResult{
		Steps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			destY := southY
			if pos.Y < obj.Y {
				destY = northY
			}
			return climbOverSteps(game.Location{X: pos.X, Y: destY, Z: -1}, ShortcutAnim["CLIMB_OVER"], 1)
		},
	}, nil
}

// ---- Kourend.Agility.js (41 lines) ----

// arceuusLibraryRailing steps over the Arceuus Library railings
// to the outer side, then drops one tile inside to floor 0
// (Kourend.Agility.js:7-24).
func arceuusLibraryRailing(_ scriptParams, _ *shortcutEntry) (scriptResult, error) {
	delta := func(face int) (int, int) {
		switch face {
		case 0:
			return 0, -1
		case 1:
			return -1, 0
		case 2:
			return 0, 1
		case 3:
			return 1, 0
		}
		return 0, 0
	}
	return scriptResult{
		Route: func(ctx *stepContext) *game.Location {
			obj := objectLoc(ctx)
			dx, dy := delta(objectFace(ctx))
			return &game.Location{X: obj.X - dx, Y: obj.Y - dy, Z: obj.Z}
		},
		Steps: func(ctx *stepContext) []step {
			obj := objectLoc(ctx)
			dx, dy := delta(objectFace(ctx))
			return []step{{kind: stepMove, moveTo: game.Location{X: obj.X + dx, Y: obj.Y + dy, Z: 0}, moveTicks: -1}}
		},
	}, nil
}

// arceuusBoulder climbs the Arceuus dark-altar boulder, walked to
// and climbed from either side (Kourend.Agility.js:27-32).
func arceuusBoulder(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	south, err := params.Tile("south")
	if err != nil {
		return scriptResult{}, err
	}
	top, err := params.Tile("top")
	if err != nil {
		return scriptResult{}, err
	}
	north, err := params.Tile("north")
	if err != nil {
		return scriptResult{}, err
	}
	return scriptResult{
		Route: func(ctx *stepContext) *game.Location {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			if pos.Y > obj.Y {
				return &game.Location{X: obj.X, Y: obj.Y, Z: obj.Z}
			}
			return &game.Location{X: south.X, Y: south.Y, Z: 0}
		},
		Steps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			msg := step{kind: stepMsg, msg: "You climb over the rocks.", msgKind: msgPlain}
			if pos.Y > obj.Y {
				steps := climbOverSteps(top, ShortcutAnim["CLIMB_OVER"], 2)
				return append(append(steps, msg), step{kind: stepWalk, walk: []game.Location{south}})
			}
			steps := []step{{kind: stepWalk, walk: []game.Location{top}}}
			steps = append(steps, climbOverSteps(north, ShortcutAnim["CLIMB_OVER"], 2)...)
			return append(steps, msg)
		},
	}, nil
}

// strongholdSlayerTunnel crawls the Stronghold Slayer Cave tunnel
// beside the entrance, along the player's row
// (Kourend.Agility.js:35-40).
func strongholdSlayerTunnel(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	middleX, err := params.Int("middleX", 0)
	if err != nil {
		return scriptResult{}, err
	}
	westOfX, err := params.Int("westOfX", 0)
	if err != nil {
		return scriptResult{}, err
	}
	westExitX, err := params.Int("westExitX", 0)
	if err != nil {
		return scriptResult{}, err
	}
	eastExitX, err := params.Int("eastExitX", 0)
	if err != nil {
		return scriptResult{}, err
	}
	return scriptResult{
		Steps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			west := pos.X <= westOfX
			exitX := eastExitX
			if west {
				exitX = westExitX
			}
			return pipeSteps(
				game.Location{X: middleX, Y: pos.Y, Z: -1},
				game.Location{X: exitX, Y: pos.Y, Z: -1},
				nil,
			)
		},
	}, nil
}

// ---- Wilderness.Agility.js (146 lines) ----

// ridge is the Wilderness Agility Course balance-gate data
// (Wilderness.Agility.js RIDGE :9-27).
var ridge = struct {
	door, gateLeft, gateRight, invisWall        int
	prisonDoorOpen, gateOpenLeft, gateOpenRight int
	doorTile, doorOpenTile                      game.Location
	gateLeftTile, gateRightTile                 game.Location
	gateOpenLeftTile, gateOpenRightTile         game.Location
	start, endIn, endOut                        string
	closeTicks                                  int
}{
	door:              23555, // balancegate52a
	gateLeft:          23552, // balancegate52b_left
	gateRight:         23554, // balancegate52b_right
	invisWall:         38848,
	prisonDoorOpen:    1548, // inactiveprisondoor, the door's model
	gateOpenLeft:      1573, // inacmetalgateopenl
	gateOpenRight:     1574, // inacmetalgateopenr
	doorTile:          game.Location{X: 2998, Y: 3917, Z: 0},
	doorOpenTile:      game.Location{X: 2998, Y: 3916, Z: 0},
	gateLeftTile:      game.Location{X: 2998, Y: 3931, Z: 0},
	gateRightTile:     game.Location{X: 2997, Y: 3931, Z: 0},
	gateOpenLeftTile:  game.Location{X: 2998, Y: 3930, Z: 0},
	gateOpenRightTile: game.Location{X: 2997, Y: 3930, Z: 0},
	start:             "You go through the gate and try to edge over the ridge...",
	endIn:             "You skillfully balance across the ridge...",
	endOut:            "You skillfully balance along the ridge...",
	closeTicks:        2,
}

// openRidgeDoor swaps the closed south door for its open pair,
// then puts it back two ticks later (Wilderness.Agility.js
// openRidgeDoor :70-77).
//
// DEVIATION: there is no Go seam to swap locs from a step run
// (no ObjectManager/MapObjects access from stepContext), so this
// is a no-op that reports false. The ridge walk steps still play
// (forced walks ignore clipping), so the crossing works; the
// door simply does not visually open. Recorded for the
// integration worker: wire a loc-swap seam here if one lands.
func openRidgeDoor(ctx *stepContext) bool {
	_ = ctx
	return false
}

// openRidgeGates swaps the closed north gates for their open set,
// then puts them back two ticks later (Wilderness.Agility.js
// openRidgeGates :79-91). Same no-op deviation as openRidgeDoor.
func openRidgeGates(ctx *stepContext) bool {
	_ = ctx
	return false
}

// wildernessRidgeIn opens the south door, then edges north along
// the ridge into the course (Wilderness.Agility.js:96-103).
func wildernessRidgeIn(_ scriptParams, _ *shortcutEntry) (scriptResult, error) {
	return scriptResult{
		EndMsg: &shortcutMessage{Text: ridge.endIn, Kind: msgSpam},
		Steps: func(ctx *stepContext) []step {
			return []step{
				{kind: stepMsg, msg: ridge.start, msgKind: msgSpam},
				{kind: stepRun, run: func(ctx *stepContext) { openRidgeDoor(ctx) }},
				{kind: stepWalk, walk: []game.Location{{X: ridge.gateLeftTile.X, Y: ridge.gateLeftTile.Y, Z: -1}}},
			}
		},
	}, nil
}

// wildernessRidgeOut opens the north gates, edges south, then the
// south door behind the player (Wilderness.Agility.js:106-115).
func wildernessRidgeOut(_ scriptParams, _ *shortcutEntry) (scriptResult, error) {
	return scriptResult{
		EndMsg: &shortcutMessage{Text: ridge.endOut, Kind: msgSpam},
		Steps: func(ctx *stepContext) []step {
			return []step{
				{kind: stepMsg, msg: ridge.start, msgKind: msgSpam},
				{kind: stepRun, run: func(ctx *stepContext) { openRidgeGates(ctx) }},
				{kind: stepWalk, walk: []game.Location{{X: 2998, Y: 3918, Z: -1}}},
				{kind: stepRun, run: func(ctx *stepContext) { openRidgeDoor(ctx) }},
				{kind: stepWalk, walk: []game.Location{{X: ridge.doorOpenTile.X, Y: ridge.doorOpenTile.Y, Z: -1}}},
			}
		},
	}, nil
}

// gwdJuttingWall shimmies around the Wilderness God Wars Dungeon
// jutting wall, from `northOfY` or below it
// (Wilderness.Agility.js:118-125).
func gwdJuttingWall(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	northOfY, err := params.Int("northOfY", 0)
	if err != nil {
		return scriptResult{}, err
	}
	south, err := params.Tile("south")
	if err != nil {
		return scriptResult{}, err
	}
	north, err := params.Tile("north")
	if err != nil {
		return scriptResult{}, err
	}
	return scriptResult{
		Steps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			dest := north
			anim := ShortcutAnim["JUTTING_WALL_RIGHT"]
			if pos.Y >= northOfY {
				dest = south
				anim = ShortcutAnim["JUTTING_WALL_LEFT"]
			}
			return []step{{kind: stepMove, moveTo: dest, moveAnim: anim, moveSpeed: [2]int{0, 120}, moveTicks: 4}}
		},
	}, nil
}

// revenantPillar jumps the Revenant Caves pillars: two tiles onto
// the pillar and two beyond it. A pillar facing 0 is crossed
// north-south, otherwise east-west
// (Wilderness.Agility.js:131-143).
func revenantPillar(_ scriptParams, _ *shortcutEntry) (scriptResult, error) {
	return scriptResult{
		Route: func(ctx *stepContext) *game.Location {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			if objectFace(ctx) == 0 {
				dy := -2
				if pos.Y > obj.Y {
					dy = 2
				}
				return &game.Location{X: obj.X, Y: obj.Y + dy, Z: obj.Z}
			}
			dx := 2
			if pos.X < obj.X {
				dx = -2
			}
			return &game.Location{X: obj.X + dx, Y: obj.Y, Z: obj.Z}
		},
		Steps: func(ctx *stepContext) []step {
			pos := playerPos(ctx)
			obj := objectLoc(ctx)
			vertical := objectFace(ctx) == 0
			var dx, dy int
			if vertical {
				dy = 2
				if pos.Y > obj.Y {
					dy = -2
				}
			} else {
				// TS: pos.x <= obj.x ? 2 : -2.
				dx = -2
				if pos.X <= obj.X {
					dx = 2
				}
			}
			return hopsSteps(
				game.Location{X: pos.X + dx, Y: pos.Y + dy, Z: -1},
				game.Location{X: pos.X + dx*2, Y: pos.Y + dy*2, Z: -1},
			)
		},
	}, nil
}

// ---- Wyrmscraig.Agility.js (44 lines) ----

const (
	// wyrmJumpSound is the basalt jump sound
	// (Wyrmscraig.Agility.js:9).
	wyrmJumpSound = 2461
	// wyrmClimbSound is the Ardeaglais rock climb sound
	// (Wyrmscraig.Agility.js:10).
	wyrmClimbSound = 2454
)

// basaltJump is one basalt jump: animation and sound 15 cycles in,
// the move from cycle 30 to 45, the next 2 ticks later
// (Wyrmscraig.Agility.js:13-18).
func basaltJump(to game.Location) []step {
	return []step{
		{kind: stepSound, soundID: wyrmJumpSound, soundDelay: 15},
		{kind: stepMove, moveTo: to, moveAnim: Anim["JUMP"], moveAnimDelay: 15, moveSpeed: [2]int{30, 45}, moveTicks: 2},
	}
}

// wyrmscraigStones jumps the basalt stepping stones two tiles at
// a time, a jump every 2 ticks, from one end of `path` to the
// other, whichever stone is clicked
// (Wyrmscraig.Agility.js:22-31).
func wyrmscraigStones(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	path, err := paramTiles(params, "path")
	if err != nil {
		return scriptResult{}, err
	}
	if len(path) < 2 {
		return scriptResult{}, fmt.Errorf("wyrmscraigStones: path must have at least two tiles")
	}
	endsFn := func(*stepContext) [2]game.Location { return [2]game.Location{path[0], path[len(path)-1]} }
	cross := func(from, _ game.Location, _ *stepContext) []step {
		tiles := path[1:]
		if from.Y != path[0].Y {
			rev := make([]game.Location, len(path))
			for i, t := range path {
				rev[len(path)-1-i] = t
			}
			tiles = rev[1:]
		}
		steps := []step{}
		for _, t := range tiles {
			steps = append(steps, basaltJump(t)...)
		}
		return steps
	}
	return scriptResult{
		Route: betweenRouteFn(endsFn),
		Steps: betweenStepsFn(endsFn, cross),
	}, nil
}

// wyrmscraigCliff climbs the rocks below Ardeaglais: up with the
// climbing loop, down with the rock climb, both facing west
// (Wyrmscraig.Agility.js:34-43).
func wyrmscraigCliff(params scriptParams, _ *shortcutEntry) (scriptResult, error) {
	ends, err := paramTiles(params, "ends")
	if err != nil {
		return scriptResult{}, err
	}
	if len(ends) != 2 {
		return scriptResult{}, fmt.Errorf("wyrmscraigCliff: ends must be two tiles")
	}
	endsFn := func(*stepContext) [2]game.Location { return [2]game.Location{ends[0], ends[1]} }
	cross := func(from, to game.Location, _ *stepContext) []step {
		anim := Anim["CLIMB_ROCKS"]
		if to.X < from.X {
			anim = ShortcutAnim["CLIMB_LOOP"]
		}
		return []step{
			{kind: stepSound, soundID: wyrmClimbSound, soundLoops: 3, soundDelay: 5},
			{kind: stepMove, moveTo: to, moveAnim: anim, moveSpeed: [2]int{0, 60}, moveDir: 3, moveTicks: 2},
		}
	}
	return scriptResult{
		Route: betweenRouteFn(endsFn),
		Steps: betweenStepsFn(endsFn, cross),
	}, nil
}

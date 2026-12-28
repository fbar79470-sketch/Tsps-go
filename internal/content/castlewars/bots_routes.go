package castlewars

// Castle Wars bot routes (Phase 151 slice 3, worker B):
// the route tables and route runner from upstream
// Bots.CastleWars.js buildRoutes / runRoute and its step
// runners. Coordinates and object ids are transcribed to
// Go literals; no verbatim imports.
//
// Contract types (botState, routeStep, botRole) are worker
// A's bots.go. routeStep encoding used here:
//
//   - "walk":    to is the destination tile. The runner
//     lands within one tile (Chebyshev), unless stand == to,
//     which marks an exact-tile walk (defender posts).
//   - "climb":   stand is the stair/ladder tile clicked
//     (upstream from), to is the landing tile, objectID is
//     the climb object resolved from climbRoutes.
//   - "barrier": objectID is the energy barrier, stand is
//     the tile clicked from, to is the far tile.
//   - "door":    stand is the tile clicked from, stones
//     holds the leaf tiles and objectID the first leaf id;
//     leaf i has id objectID+i (both large doors and the
//     single-leaf side doors fit). One leaf = side door
//     ("unlock"), two leaves = large door ("open").
//   - "stones":  stones holds the stepping-stone tiles in
//     crossing order, stand/to are the two bank ends. The
//     runner picks the nearer end, then mutates the step
//     as it crosses (stand becomes the last tile crossed,
//     crossed stones are popped), so a route slice must be
//     owned by one bot: beginRoute takes ownership and the
//     accessors below build a fresh slice per call.
//
// Cadences are upstream milliseconds converted to ticks
// (600ms each): walk retry 350ms -> 1, climb/barrier click
// cooldown 1200ms -> 2, door click 2000ms -> 3, climb
// pending timeout 4000ms -> 7, stuck timeout 8000ms -> 14.
// botState has one nextClickCycle, so it serves every
// click kind; a climb issue sets it 7 ticks out (the
// pending-climb window, during which upstream also waits)
// and completion is detected by position, not by a
// pending record.
//
// Named gaps against upstream: the climb step's reach
// value (battlements 4/5) is stored but never read
// upstream, so it is dropped. runBotRoute collapses
// upstream's "done"/"stuck" into false; callers tell them
// apart by cursor (>= len(route) is done, < is stuck).
// The practice barricade-clear/defence pause upstream runs
// inside runRoute needs a world NPC list the runner does
// not have, so the runner only publishes the step goal on
// st.practice.goal for the role layer (worker C) to drive
// practiceScorerTools with.

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Route step kinds (routeStep.kind).
const (
	routeWalk    = "walk"
	routeClimb   = "climb"
	routeBarrier = "barrier"
	routeDoor    = "door"
	routeStones  = "stones"
)

// Runner cadences in ticks (see file comment).
const (
	botWalkRetryTicks   = 1  // WALK_RETRY_MS 350
	botClickTicks       = 2  // CLIMB/BARRIER_CLICK_COOLDOWN_MS 1200
	botDoorClickTicks   = 3  // DOOR_CLICK_INTERVAL_MS 2000
	botClimbRetryTicks  = 7  // CLIMB_TIMEOUT_MS 4000
	botStuckTimeoutTick = 14 // STUCK_TIMEOUT_MS 8000
)

func cwLoc(x, y, z int) game.Location { return game.Location{X: x, Y: y, Z: z} }

func cwWalk(x, y, z int) routeStep {
	return routeStep{kind: routeWalk, to: cwLoc(x, y, z)}
}

// cwWalkExact is a walk that must land on the tile itself
// (stand == to marks exact; see file comment).
func cwWalkExact(x, y, z int) routeStep {
	loc := cwLoc(x, y, z)
	return routeStep{kind: routeWalk, to: loc, stand: loc}
}

// cwClimb builds a climb step, resolving the object id
// from the castle climb table (0 when no table entry
// matches; the runner then walks to stand and climbs
// directly).
func cwClimb(fx, fy, fz, tx, ty, tz int) routeStep {
	from, to := cwLoc(fx, fy, fz), cwLoc(tx, ty, tz)
	id := 0
	for objectID, pairs := range climbRoutes {
		for _, pair := range pairs {
			if pair.from == from && pair.to == to {
				id = objectID
			}
		}
	}
	return routeStep{kind: routeClimb, stand: from, to: to, objectID: id}
}

func cwBarrier(id, sx, sy, sz, tx, ty, tz int) routeStep {
	return routeStep{kind: routeBarrier, objectID: id, stand: cwLoc(sx, sy, sz), to: cwLoc(tx, ty, tz)}
}

// cwDoor builds a door step from leaf [id, x, y, z] tuples
// (ids must be consecutive; see file comment).
func cwDoor(stand game.Location, leaves ...[4]int) routeStep {
	step := routeStep{kind: routeDoor, stand: stand, to: cwLoc(leaves[0][1], leaves[0][2], leaves[0][3])}
	step.objectID = leaves[0][0]
	for _, leaf := range leaves {
		step.stones = append(step.stones, cwLoc(leaf[1], leaf[2], leaf[3]))
	}
	return step
}

func cwJoin(parts ...[]routeStep) []routeStep {
	var out []routeStep
	for _, part := range parts {
		out = append(out, part...)
	}
	return out
}

// cwBotRouteSet is one team's transcribed buildRoutes
// table. Built fresh per accessor call so the runner may
// mutate stones steps (see file comment).
type cwBotRouteSet struct {
	flagOut          []routeStep
	flagHome         []routeStep
	guardUp          []routeStep
	carryInside      []routeStep
	descent          []routeStep
	carryHome        []routeStep
	attackerOut      []routeStep
	attackerRaid     []routeStep
	attackerEast     []routeStep
	attackerTunnel   []routeStep
	doormanUp        []routeStep
	sideDoorUp       []routeStep
	battlementUp     []routeStep
	defenderPosts    []game.Location
	defenderStairsUp [3][]routeStep // by from-floor 0..2
	defenderStairsDn [4][]routeStep // by from-floor 1..3
	defenderExit     routeStep
	enemyCirculation []routeStep

	doormanPost     game.Location
	doormanClear    []game.Location
	doormanOpen     routeStep // door step over the swung-open leaves
	sideDoorPost    game.Location
	sideDoorTile    game.Location
	sideDoorOpenID  int
	archerPosts     [2]game.Location
	magePosts       [2]game.Location
	catapultPost    game.Location
	catapultTile    game.Location
	enemyDoorAppro  game.Location
	enemyDoorLeaves routeStep // door step over the enemy leaves
}

// cwBotRouteSets caches the transcribed tables; accessors
// hand out copies (cwCopyRoute) because the runner mutates
// stones steps in place.
var cwBotRouteSets [3]*cwBotRouteSet

func init() {
	for _, t := range []team{teamSaradomin, teamZamorak} {
		cwBotRouteSets[t] = cwBuildBotRoutes(t)
	}
}

// cwRouteSet returns t's cached table (nil for teamNone).
func cwRouteSet(t team) *cwBotRouteSet {
	if t == teamSaradomin || t == teamZamorak {
		return cwBotRouteSets[t]
	}
	return nil
}

// cwCopyRoute deep-copies a route (stones slices included)
// so one bot's runner mutations stay its own.
func cwCopyRoute(route []routeStep) []routeStep {
	if route == nil {
		return nil
	}
	out := make([]routeStep, len(route))
	copy(out, route)
	for i := range out {
		if out[i].stones != nil {
			out[i].stones = append([]game.Location(nil), out[i].stones...)
		}
	}
	return out
}

// cwBuildBotRoutes transcribes buildRoutes for one team
// (nil for teamNone). The shared segments are built once
// and spread into place, as upstream does; note
// flagHome/descent cross into the other castle's chains.
func cwBuildBotRoutes(t team) *cwBotRouteSet {
	if t != teamSaradomin && t != teamZamorak {
		return nil
	}
	saraDoor := func(stand game.Location) routeStep {
		return cwDoor(stand,
			[4]int{objLargeDoor24, 2426, 3088, 0},
			[4]int{objLargeDoor25, 2427, 3088, 0})
	}
	zamDoor := func(stand game.Location) routeStep {
		return cwDoor(stand,
			[4]int{objLargeDoor28, 2373, 3119, 0},
			[4]int{objLargeDoor29, 2372, 3119, 0})
	}
	bridgeW2E := []routeStep{
		cwWalk(2384, 3104, 0), cwWalk(2386, 3103, 0),
		cwWalk(2413, 3103, 0), cwWalk(2415, 3103, 0),
	}
	bridgeE2W := []routeStep{bridgeW2E[3], bridgeW2E[2], bridgeW2E[1], bridgeW2E[0]}
	eastCrossing := routeStep{
		kind:  routeStones,
		stand: cwLoc(2420, 3122, 0),
		to:    cwLoc(2417, 3125, 0),
		stones: []game.Location{
			cwLoc(2420, 3123, 0), cwLoc(2419, 3123, 0), cwLoc(2419, 3124, 0),
			cwLoc(2419, 3125, 0), cwLoc(2418, 3125, 0),
		},
	}

	saraSpawnBarrier := cwBarrier(objBarrierSara, 2426, 3080, 1, 2426, 3081, 1)
	zamSpawnBarrier := cwBarrier(objBarrierZam, 2376, 3131, 1, 2377, 3131, 1)
	saraLeaveSpawn := []routeStep{
		saraSpawnBarrier,
		cwWalk(2419, 3080, 1),
		cwClimb(2419, 3080, 1, 2419, 3077, 0),
	}
	zamLeaveSpawn := []routeStep{
		zamSpawnBarrier,
		cwWalk(2378, 3134, 1),
		cwClimb(2378, 3134, 1, 2378, 3133, 0),
	}
	saraThroughOwnDoor := cwJoin(saraLeaveSpawn,
		[]routeStep{cwWalk(2426, 3087, 0), saraDoor(cwLoc(2426, 3087, 0))})
	zamThroughOwnDoor := cwJoin(zamLeaveSpawn,
		[]routeStep{cwWalk(2372, 3120, 0), zamDoor(cwLoc(2372, 3120, 0))})
	saraFlagRoomUp := []routeStep{
		cwClimb(2428, 3081, 1, 2430, 3080, 2),
		cwClimb(2425, 3074, 2, 2426, 3074, 3),
		cwWalk(2429, 3074, 3),
	}
	zamFlagRoomAscent := []routeStep{
		cwClimb(2369, 3126, 1, 2369, 3127, 2),
		cwClimb(2374, 3131, 2, 2373, 3133, 3),
		cwWalk(2370, 3133, 3),
	}
	zamFlagRoomUp := cwJoin(
		[]routeStep{cwClimb(2378, 3134, 0, 2378, 3133, 1)}, zamFlagRoomAscent)
	tunnelDown := []routeStep{
		cwWalk(2399, 3099, 0),
		cwClimb(2399, 3099, 0, 2399, 9500, 0),
		cwWalk(2400, 9504, 0),
	}
	tunnelUpIntoZamorak := []routeStep{
		cwWalk(2369, 9525, 0),
		cwClimb(2369, 9525, 0, 2369, 3126, 0),
	}
	tunnelUpIntoSaradomin := []routeStep{
		cwWalk(2430, 9482, 0),
		cwClimb(2430, 9482, 0, 2430, 3081, 0),
	}
	saraGuardUp := cwJoin([]routeStep{saraSpawnBarrier}, saraFlagRoomUp)
	zamGuardUp := cwJoin(
		[]routeStep{cwBarrier(objBarrierZam, 2373, 3127, 1, 2373, 3126, 1)},
		zamFlagRoomAscent)
	saraDescent := []routeStep{
		cwWalk(2425, 3074, 3),
		cwClimb(2425, 3074, 3, 2425, 3077, 2),
		cwWalk(2430, 3081, 2),
		cwClimb(2430, 3081, 2, 2427, 3081, 1),
		cwWalk(2419, 3080, 1),
	}
	zamDescent := []routeStep{
		cwWalk(2374, 3133, 3),
		cwClimb(2374, 3133, 3, 2374, 3130, 2),
		cwWalk(2369, 3126, 2),
		cwClimb(2369, 3126, 2, 2372, 3126, 1),
		cwWalk(2378, 3134, 1),
	}

	if t == teamSaradomin {
		attackerOut := cwJoin(saraThroughOwnDoor, bridgeE2W,
			[]routeStep{cwWalk(2371, 3118, 0)})
		return &cwBotRouteSet{
			flagOut: cwJoin(saraThroughOwnDoor, bridgeE2W,
				[]routeStep{
					cwWalk(2385, 3134, 0),
					cwDoor(cwLoc(2385, 3134, 0), [4]int{objSideDoorZam, 2384, 3134, 0}),
				}, zamFlagRoomUp),
			// Carrying the Zamorak flag home is not a plain
			// reverse: descend Zamorak's castle, cross the
			// island bridge and climb Saradomin's own chain.
			flagHome: cwJoin(zamDescent,
				[]routeStep{
					cwClimb(2378, 3134, 1, 2378, 3133, 0),
					cwWalk(2372, 3120, 0),
					zamDoor(cwLoc(2372, 3120, 0)),
				}, bridgeW2E,
				[]routeStep{
					cwWalk(2426, 3089, 0),
					saraDoor(cwLoc(2426, 3089, 0)),
					cwWalk(2419, 3077, 0),
					cwClimb(2419, 3078, 0, 2420, 3080, 1),
				}, saraGuardUp),
			guardUp:     saraGuardUp,
			carryInside: cwJoin([]routeStep{cwClimb(2419, 3078, 0, 2420, 3080, 1)}, saraGuardUp),
			descent:     saraDescent,
			carryHome: cwJoin([]routeStep{
				cwWalk(2426, 3089, 0),
				saraDoor(cwLoc(2426, 3089, 0)),
				cwWalk(2419, 3077, 0),
				cwClimb(2419, 3078, 0, 2420, 3080, 1),
			}, saraGuardUp),
			attackerOut:    attackerOut,
			attackerRaid:   cwJoin([]routeStep{cwWalk(2372, 3120, 0)}, zamFlagRoomUp),
			attackerEast:   cwJoin(saraThroughOwnDoor, []routeStep{cwWalk(2424, 3095, 0), cwWalk(2420, 3122, 0), eastCrossing, cwWalk(2371, 3118, 0)}),
			attackerTunnel: cwJoin(saraThroughOwnDoor, tunnelDown, tunnelUpIntoZamorak),
			doormanUp:      cwJoin(saraThroughOwnDoor, []routeStep{cwWalk(2426, 3089, 0)}),
			sideDoorUp:     cwJoin(saraLeaveSpawn, []routeStep{cwWalk(2416, 3073, 0)}),
			battlementUp: cwJoin(saraLeaveSpawn, []routeStep{
				cwWalk(2416, 3074, 0),
				cwClimb(2416, 3074, 0, 2415, 3083, 0),
			}),
			defenderPosts: []game.Location{
				cwLoc(2430, 3078, 0), cwLoc(2416, 3073, 0), cwLoc(2419, 3077, 0),
				cwLoc(2427, 3081, 1), cwLoc(2425, 3081, 1), cwLoc(2425, 3082, 1),
				cwLoc(2424, 3081, 1), cwLoc(2424, 3082, 1), cwLoc(2423, 3081, 1),
				cwLoc(2421, 3080, 1),
				cwLoc(2428, 3079, 2), cwLoc(2425, 3077, 2), cwLoc(2425, 3078, 2),
				cwLoc(2424, 3077, 2),
				cwLoc(2426, 3074, 3),
			},
			defenderStairsUp: [3][]routeStep{
				{cwClimb(2419, 3078, 0, 2420, 3080, 1)},
				{cwClimb(2428, 3081, 1, 2430, 3080, 2)},
				{cwClimb(2425, 3074, 2, 2426, 3074, 3)},
			},
			defenderStairsDn: [4][]routeStep{
				1: {cwClimb(2419, 3080, 1, 2419, 3077, 0)},
				2: {cwClimb(2430, 3081, 2, 2427, 3081, 1)},
				3: {cwClimb(2425, 3074, 3, 2425, 3077, 2)},
			},
			defenderExit: saraSpawnBarrier,
			enemyCirculation: []routeStep{
				cwWalk(2374, 3133, 3),
				cwClimb(2374, 3133, 3, 2374, 3130, 2),
				cwClimb(2374, 3131, 2, 2373, 3133, 3),
				cwWalk(2370, 3133, 3),
			},
			doormanPost:  cwLoc(2426, 3089, 0),
			doormanClear: []game.Location{cwLoc(2426, 3088, 0), cwLoc(2427, 3088, 0)},
			doormanOpen: cwDoor(cwLoc(2426, 3089, 0),
				[4]int{objLargeDoor26, 2426, 3087, 0},
				[4]int{objLargeDoor27, 2427, 3087, 0}),
			sideDoorPost:   cwLoc(2416, 3073, 0),
			sideDoorTile:   cwLoc(2415, 3073, 0),
			sideDoorOpenID: objSideDoorSaraOp,
			archerPosts:    [2]game.Location{cwLoc(2415, 3085, 0), cwLoc(2415, 3081, 0)},
			magePosts:      [2]game.Location{cwLoc(2415, 3083, 0), cwLoc(2415, 3079, 0)},
			catapultPost:   cwLoc(2415, 3087, 0),
			catapultTile:   cwLoc(2413, 3088, 0),
			enemyDoorAppro: cwLoc(2371, 3118, 0),
			enemyDoorLeaves: cwDoor(cwLoc(2371, 3118, 0),
				[4]int{objLargeDoor28, 2373, 3119, 0},
				[4]int{objLargeDoor29, 2372, 3119, 0}),
		}
	}

	attackerOut := cwJoin(zamThroughOwnDoor, bridgeW2E,
		[]routeStep{cwWalk(2428, 3089, 0)})
	return &cwBotRouteSet{
		flagOut: cwJoin(zamThroughOwnDoor, bridgeW2E,
			[]routeStep{
				cwWalk(2414, 3073, 0),
				cwDoor(cwLoc(2414, 3073, 0), [4]int{objSideDoorSara, 2415, 3073, 0}),
				cwWalk(2421, 3073, 0),
				cwClimb(2421, 3073, 0, 2421, 3074, 1),
			}, saraFlagRoomUp),
		flagHome: cwJoin(saraDescent,
			[]routeStep{
				cwClimb(2419, 3080, 1, 2419, 3077, 0),
				cwWalk(2426, 3087, 0),
				saraDoor(cwLoc(2426, 3087, 0)),
			}, bridgeE2W,
			[]routeStep{
				cwWalk(2372, 3118, 0),
				zamDoor(cwLoc(2372, 3118, 0)),
				cwWalk(2378, 3134, 0),
				cwClimb(2378, 3134, 0, 2378, 3133, 1),
			}, zamGuardUp),
		guardUp:     zamGuardUp,
		carryInside: cwJoin([]routeStep{cwClimb(2380, 3127, 0, 2379, 3127, 1)}, zamGuardUp),
		descent:     zamDescent,
		carryHome: cwJoin([]routeStep{
			cwWalk(2372, 3118, 0),
			zamDoor(cwLoc(2372, 3118, 0)),
			cwWalk(2378, 3134, 0),
			cwClimb(2378, 3134, 0, 2378, 3133, 1),
		}, zamGuardUp),
		attackerOut: attackerOut,
		attackerRaid: cwJoin([]routeStep{
			cwWalk(2419, 3077, 0),
			cwClimb(2419, 3078, 0, 2420, 3080, 1),
		}, saraFlagRoomUp),
		attackerEast: cwJoin(zamThroughOwnDoor, []routeStep{
			cwWalk(2372, 3118, 0), cwWalk(2400, 3120, 0),
			cwWalk(2417, 3125, 0), eastCrossing, cwWalk(2428, 3089, 0),
		}),
		attackerTunnel: cwJoin(zamThroughOwnDoor, tunnelDown, tunnelUpIntoSaradomin),
		doormanUp:      cwJoin(zamThroughOwnDoor, []routeStep{cwWalk(2372, 3118, 0)}),
		sideDoorUp:     cwJoin(zamLeaveSpawn, []routeStep{cwWalk(2383, 3134, 0)}),
		battlementUp: cwJoin(zamLeaveSpawn, []routeStep{
			cwClimb(2379, 3132, 0, 2384, 3124, 0),
		}),
		defenderPosts: []game.Location{
			cwLoc(2369, 3129, 0), cwLoc(2383, 3134, 0), cwLoc(2380, 3130, 0),
			cwLoc(2372, 3126, 1), cwLoc(2374, 3126, 1), cwLoc(2374, 3125, 1),
			cwLoc(2375, 3126, 1), cwLoc(2375, 3125, 1), cwLoc(2376, 3126, 1),
			cwLoc(2378, 3127, 1),
			cwLoc(2371, 3128, 2), cwLoc(2374, 3130, 2), cwLoc(2374, 3129, 2),
			cwLoc(2375, 3130, 2),
			cwLoc(2373, 3133, 3),
		},
		defenderStairsUp: [3][]routeStep{
			{cwClimb(2380, 3127, 0, 2379, 3127, 1)},
			{cwClimb(2369, 3126, 1, 2369, 3127, 2)},
			{cwClimb(2374, 3131, 2, 2373, 3133, 3)},
		},
		defenderStairsDn: [4][]routeStep{
			1: {cwClimb(2380, 3127, 1, 2380, 3130, 0)},
			2: {cwClimb(2369, 3126, 2, 2372, 3126, 1)},
			3: {cwClimb(2374, 3133, 3, 2374, 3130, 2)},
		},
		defenderExit: zamSpawnBarrier,
		enemyCirculation: []routeStep{
			cwWalk(2425, 3074, 3),
			cwClimb(2425, 3074, 3, 2425, 3077, 2),
			cwClimb(2425, 3074, 2, 2426, 3074, 3),
			cwWalk(2429, 3074, 3),
		},
		doormanPost:  cwLoc(2372, 3118, 0),
		doormanClear: []game.Location{cwLoc(2373, 3119, 0), cwLoc(2372, 3119, 0)},
		doormanOpen: cwDoor(cwLoc(2372, 3118, 0),
			[4]int{objLargeDoor30, 2373, 3120, 0},
			[4]int{objLargeDoor31, 2372, 3120, 0}),
		sideDoorPost:   cwLoc(2383, 3134, 0),
		sideDoorTile:   cwLoc(2384, 3134, 0),
		sideDoorOpenID: objSideDoorZamOp,
		archerPosts:    [2]game.Location{cwLoc(2384, 3122, 0), cwLoc(2384, 3126, 0)},
		magePosts:      [2]game.Location{cwLoc(2384, 3124, 0), cwLoc(2384, 3128, 0)},
		catapultPost:   cwLoc(2384, 3120, 0),
		catapultTile:   cwLoc(2384, 3117, 0),
		enemyDoorAppro: cwLoc(2428, 3089, 0),
		enemyDoorLeaves: cwDoor(cwLoc(2428, 3089, 0),
			[4]int{objLargeDoor24, 2426, 3088, 0},
			[4]int{objLargeDoor25, 2427, 3088, 0}),
	}
}

// --- Contract accessors ------------------------------------

// attackerRoutes returns the four attacker out variants
// (spawn to the enemy large door; the tunnel variant
// surfaces inside the enemy castle), indexed by bot
// variant. Variant order is upstream's: 0 island bridge,
// 1 stepping stones, 2 tunnels, 3 island bridge again
// (the door-only variant, whose raid is nil upstream).
// The shared raid route is cwBotAttackerRaidRoute.
func attackerRoutes(t team) [][]routeStep {
	set := cwRouteSet(t)
	if set == nil {
		return nil
	}
	return [][]routeStep{
		cwCopyRoute(set.attackerOut),
		cwCopyRoute(set.attackerEast),
		cwCopyRoute(set.attackerTunnel),
		cwCopyRoute(set.attackerOut),
	}
}

// cwBotAttackerRaidRoute pushes from the enemy large door
// up the enemy climb chain to their flag room (upstream
// attackerRaid/tunnelRaid, the same route for every
// variant; variant 3 never raids and the tunnel variant's
// raid does not wait for the door).
func cwBotAttackerRaidRoute(t team) []routeStep {
	if set := cwRouteSet(t); set != nil {
		return cwCopyRoute(set.attackerRaid)
	}
	return nil
}

// flagOutRoute is the flag runner's route from spawn to
// the enemy standard.
func flagOutRoute(t team) []routeStep {
	if set := cwRouteSet(t); set != nil {
		return cwCopyRoute(set.flagOut)
	}
	return nil
}

// flagHomeRoute carries the enemy standard from its stand
// back to the team's own stand.
func flagHomeRoute(t team) []routeStep {
	if set := cwRouteSet(t); set != nil {
		return cwCopyRoute(set.flagHome)
	}
	return nil
}

// guardPostLoc is the team's own stand tile.
func guardPostLoc(t team) game.Location {
	if t == teamSaradomin || t == teamZamorak {
		return teams[t].standLocation
	}
	return game.Location{}
}

// doormanPostLoc is the post outside the team's own large
// door.
func doormanPostLoc(t team) game.Location {
	if set := cwRouteSet(t); set != nil {
		return set.doormanPost
	}
	return game.Location{}
}

// sideDoorPostLoc is the side-door keeper's post.
func sideDoorPostLoc(t team) game.Location {
	if set := cwRouteSet(t); set != nil {
		return set.sideDoorPost
	}
	return game.Location{}
}

// battlementPostLoc is one battlements post: archer/mage
// pairs split by idx parity, the catapult post for
// roleCatapult, zero for other roles.
func battlementPostLoc(t team, role botRole, idx int) game.Location {
	set := cwRouteSet(t)
	if set == nil {
		return game.Location{}
	}
	switch role {
	case roleArcher:
		return set.archerPosts[((idx%2)+2)%2]
	case roleMage:
		return set.magePosts[((idx%2)+2)%2]
	case roleCatapult:
		return set.catapultPost
	}
	return game.Location{}
}

// catapultPostLoc is the catapult crew's battlements post.
func catapultPostLoc(t team) game.Location {
	if set := cwRouteSet(t); set != nil {
		return set.catapultPost
	}
	return game.Location{}
}

// defenderPostLocs is the practice defender chokepoint
// post list, spread by bot slot.
func defenderPostLocs(t team) []game.Location {
	if set := cwRouteSet(t); set != nil {
		return append([]game.Location(nil), set.defenderPosts...)
	}
	return nil
}

// defenderPostRoute routes from floor fromZ to a defender
// post over the castle's own one-floor stair links, ending
// in an exact walk onto the post. Upstream prepends the
// spawn barrier exit only when the bot is in the respawn
// room; the contract carries no location, so the barrier
// step is always prepended and the runner skips it outside
// the respawn bounds, which is the same behaviour.
func defenderPostRoute(t team, post game.Location, fromZ int) []routeStep {
	set := cwRouteSet(t)
	if set == nil {
		return nil
	}
	steps := []routeStep{set.defenderExit}
	z := fromZ
	for z < post.Z {
		if z >= 0 && z < len(set.defenderStairsUp) {
			steps = append(steps, cwCopyRoute(set.defenderStairsUp[z])...)
		}
		z++
	}
	for z > post.Z {
		if z >= 0 && z < len(set.defenderStairsDn) {
			steps = append(steps, cwCopyRoute(set.defenderStairsDn[z])...)
		}
		z--
	}
	return append(steps, cwWalkExact(post.X, post.Y, post.Z))
}

// --- Extra route accessors for the role layer --------------
// The contract accessors above cover attacker/flag/
// defender routes and post tiles; the remaining buildRoutes
// entries the roles walk are exposed here so worker C does
// not re-transcribe them.

func cwBotGuardRoute(t team) []routeStep {
	if set := cwRouteSet(t); set != nil {
		return cwCopyRoute(set.guardUp)
	}
	return nil
}

func cwBotDoormanRoute(t team) []routeStep {
	if set := cwRouteSet(t); set != nil {
		return cwCopyRoute(set.doormanUp)
	}
	return nil
}

func cwBotSideDoorRoute(t team) []routeStep {
	if set := cwRouteSet(t); set != nil {
		return cwCopyRoute(set.sideDoorUp)
	}
	return nil
}

func cwBotBattlementRoute(t team) []routeStep {
	if set := cwRouteSet(t); set != nil {
		return cwCopyRoute(set.battlementUp)
	}
	return nil
}

// cwBotDescentRoute walks the own-castle chain back down
// to the island exit (flag mode "back").
func cwBotDescentRoute(t team) []routeStep {
	if set := cwRouteSet(t); set != nil {
		return cwCopyRoute(set.descent)
	}
	return nil
}

// cwBotCarryHomeRoute carries a standard recovered in the
// field straight to the own door and up to the stand.
func cwBotCarryHomeRoute(t team) []routeStep {
	if set := cwRouteSet(t); set != nil {
		return cwCopyRoute(set.carryHome)
	}
	return nil
}

// cwBotCarryInsideRoute carries a standard recovered
// inside the own castle up to the stand.
func cwBotCarryInsideRoute(t team) []routeStep {
	if set := cwRouteSet(t); set != nil {
		return cwCopyRoute(set.carryInside)
	}
	return nil
}

// cwBotEnemyCirculationRoute loops a scorer one floor down
// and back up the enemy stairs to the enemy stand.
func cwBotEnemyCirculationRoute(t team) []routeStep {
	if set := cwRouteSet(t); set != nil {
		return cwCopyRoute(set.enemyCirculation)
	}
	return nil
}

// cwBotEnemyDoorApproach is the tile outside the enemy
// large door attackers hold at.
func cwBotEnemyDoorApproach(t team) game.Location {
	if set := cwRouteSet(t); set != nil {
		return set.enemyDoorAppro
	}
	return game.Location{}
}

// cwBotEnemyDoorStep is the enemy large door as a door
// step (leaf tiles in stones, first leaf id in objectID),
// for finding a standing leaf to batter.
func cwBotEnemyDoorStep(t team) routeStep {
	if set := cwRouteSet(t); set != nil {
		return cwCopyRoute([]routeStep{set.enemyDoorLeaves})[0]
	}
	return routeStep{}
}

// cwBotDoormanClearTiles are the own-door doorway tiles
// the doorman keeps clear before shutting the door.
func cwBotDoormanClearTiles(t team) []game.Location {
	if set := cwRouteSet(t); set != nil {
		return append([]game.Location(nil), set.doormanClear...)
	}
	return nil
}

// cwBotDoormanOpenStep is the own large door's swung-open
// leaves as a door step, for the doorman's close click.
func cwBotDoormanOpenStep(t team) routeStep {
	if set := cwRouteSet(t); set != nil {
		return cwCopyRoute([]routeStep{set.doormanOpen})[0]
	}
	return routeStep{}
}

// cwBotSideDoorTile is the own side door's locked tile.
func cwBotSideDoorTile(t team) game.Location {
	if set := cwRouteSet(t); set != nil {
		return set.sideDoorTile
	}
	return game.Location{}
}

// cwBotSideDoorOpenID is the own side door's open-form id.
func cwBotSideDoorOpenID(t team) int {
	if set := cwRouteSet(t); set != nil {
		return set.sideDoorOpenID
	}
	return 0
}

// cwBotCatapultTile is the catapult machine's tile.
func cwBotCatapultTile(t team) game.Location {
	if set := cwRouteSet(t); set != nil {
		return set.catapultTile
	}
	return game.Location{}
}

// --- Route runner ------------------------------------------

func cwChebyshev(a, b game.Location) int {
	dx, dy := abs(a.X-b.X), abs(a.Y-b.Y)
	if dx > dy {
		return dx
	}
	return dy
}

// cwStepFloor is the floor a step is walked (or climbed
// from) on.
func cwStepFloor(step routeStep) int {
	switch step.kind {
	case routeClimb, routeBarrier, routeDoor, routeStones:
		return step.stand.Z
	}
	return step.to.Z
}

// cwStepGoal is the tile the step is trying to reach, for
// the practice tools' forward-obstruction test.
func cwStepGoal(step routeStep) game.Location {
	switch step.kind {
	case routeClimb, routeBarrier, routeDoor:
		return step.stand
	case routeStones:
		if len(step.stones) > 0 {
			return step.stones[0]
		}
		return step.to
	}
	return step.to
}

// cwFirstStepOnFloor finds the same-floor step at or after
// from nearest loc, or -1 (upstream firstStepOnFloor).
func cwFirstStepOnFloor(route []routeStep, from, z int, loc game.Location) int {
	best, bestDist := -1, 0
	for i := from; i < len(route); i++ {
		if cwStepFloor(route[i]) != z {
			continue
		}
		dist := cwChebyshev(loc, cwStepGoal(route[i]))
		if route[i].kind == routeStones {
			if d := cwChebyshev(loc, route[i].to); d < dist {
				dist = d
			}
		}
		if best < 0 || dist < bestDist {
			best, bestDist = i, dist
		}
	}
	return best
}

func cwClearPracticeGoal(st *botState) {
	if st.practice != nil {
		st.practice.goal = nil
		st.practice.pendingClear = nil
		st.practice.clearBackoff = nil
	}
}

func cwSetPracticeGoal(st *botState, goal game.Location) {
	if st.practice != nil {
		g := goal
		st.practice.goal = &g
	}
}

// beginRoute starts route from its first step, dropping
// practice goal/clear state (upstream beginRoute). It
// takes ownership of the slice (see file comment).
func beginRoute(st *botState, route []routeStep) {
	if st == nil {
		return
	}
	st.route = route
	st.cursor = 0
	st.routeActive = false
	cwClearPracticeGoal(st)
}

// cwAdvanceRoute moves to the next step, dropping practice
// goal/clear state (upstream advanceRoute).
func cwAdvanceRoute(st *botState) {
	st.cursor++
	cwClearPracticeGoal(st)
}

// cwWalkTowards asks the pather for a route to loc at most
// every botWalkRetryTicks; a move already queued is left
// alone (upstream walkTowards via calculateWalkRoute,
// here MovementQueue.RequestWalk).
func (s *state) cwWalkTowards(p *game.Player, st *botState, loc game.Location) {
	queue := p.MovementQueue()
	if queue == nil || queue.Size() > 0 {
		return
	}
	if cycle := s.cycle(); cycle >= st.nextWalkCycle {
		queue.RequestWalk(loc, nil)
		st.nextWalkCycle = cycle + botWalkRetryTicks
	}
}

// walkBotTowards walks p toward loc, reporting true while
// still travelling (more than one tile away or another
// floor) and false once within one tile on loc's floor.
func walkBotTowards(s *state, p *game.Player, st *botState, loc game.Location) bool {
	if s == nil || p == nil || st == nil {
		return false
	}
	cwSetPracticeGoal(st, loc)
	here := p.Location()
	if here.Z == loc.Z && cwChebyshev(here, loc) <= 1 {
		return false
	}
	s.cwWalkTowards(p, st, loc)
	return true
}

// cwBotObjectTarget resolves a standing object as a
// walk-to target with its definition shape.
func (s *state) cwBotObjectTarget(p *game.Player, obj plugins.GameObject) game.ObjectTarget {
	target := game.ObjectTarget{
		ID: obj.ID(), Location: obj.Location(), Type: obj.Type(), Face: obj.Face(),
		SizeX: 1, SizeY: 1, BaseSizeX: 1, BaseSizeY: 1,
	}
	if om := s.cwObjectManager(); om != nil {
		if def := om.Definition(obj.ID(), p); def != nil {
			target.SizeX, target.SizeY = def.SizeX(), def.SizeY()
			target.BaseSizeX, target.BaseSizeY = def.SizeX(), def.SizeY()
			target.BlockingMask = def.BlockingMask()
			target.Name = def.Name()
			target.Interactions = def.Interactions()
		}
	}
	return target
}

// cwBotWalkToObject walks to obj through the normal object
// route (castle door/barrier approach redirection included)
// and runs action on arrival.
func (s *state) cwBotWalkToObject(p *game.Player, obj plugins.GameObject, action func()) {
	om := s.cwObjectManager()
	p.MovementQueue().WalkToObject(
		s.cwBotObjectTarget(p, obj), action, 1, s.cycle(),
		game.WalkToObjectHooks{
			Route: func(ev *game.ObjectRouteEvent) {
				pev := &plugins.ObjectRouteEvent{
					Player: p, Object: obj, ObjectID: obj.ID(),
					ClickType: 1, SourceLocation: ev.Source,
				}
				s.mechObjectRoute(pev)
				ev.Destination = pev.Destination
				ev.BlockAccessFlags = pev.BlockAccessFlags
			},
			StillStands: func() bool {
				return om != nil && om.Get(obj.ID(), obj.Location()) != nil
			},
		})
}

// cwBotClickObject emits an object click as a player click
// would route (upstream clickObject). False when there is
// no api to emit through; callers fall back to the direct
// mechanics seam where one exists.
func (s *state) cwBotClickObject(p *game.Player, obj plugins.GameObject, option string) bool {
	if s.api == nil || obj == nil {
		return false
	}
	clickType := 1
	if om := s.cwObjectManager(); om != nil {
		if def := om.Definition(obj.ID(), p); def != nil {
			for i, interaction := range def.Interactions() {
				if strings.EqualFold(interaction, option) {
					clickType = i + 1
					break
				}
			}
		}
	}
	src := p.Location()
	s.api.EmitObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, Object: obj, ObjectID: obj.ID(),
		ClickType: clickType, Option: option, HasOption: true,
		Location: obj.Location(), SourceLocation: &src,
	})
	return true
}

// cwRunClimbStep clicks the stair/ladder through the
// object route so it cannot be climbed through its blocked
// side; arrival runs climbTo to the landing tile. Without
// a standing object (no registry, unloaded region) it
// walks onto the stand tile and climbs directly.
func (s *state) cwRunClimbStep(p *game.Player, st *botState, step routeStep) {
	cycle := s.cycle()
	if cycle < st.nextClickCycle {
		return
	}
	var obj plugins.GameObject
	if om := s.cwObjectManager(); om != nil && step.objectID != 0 {
		obj = om.Get(step.objectID, step.stand)
	}
	if obj == nil {
		if p.Location() != step.stand {
			s.cwWalkTowards(p, st, step.stand)
			return
		}
		st.nextClickCycle = cycle + botClimbRetryTicks
		s.climbTo(p, step.to)
		return
	}
	st.nextClickCycle = cycle + botClimbRetryTicks
	dest := step.to
	s.cwBotWalkToObject(p, obj, func() { s.climbTo(p, dest) })
}

// cwRunStonesStep crosses the stepping stones: nearer end
// first, walk to each bank tile, hop each stone with a
// queued cardinal step (the stone-click handler's own
// move). Progress is recorded on the step itself (see file
// comment). True when the crossing is finished.
func (s *state) cwRunStonesStep(p *game.Player, st *botState, step *routeStep) bool {
	here := p.Location()
	// First tick on the step: pick the nearer end as the
	// start. stand/to swap and the stones reverse; the
	// chosen direction is then fixed by the mutated step
	// (stand only ever moves toward to afterwards).
	if len(step.stones) > 0 && step.stand != here &&
		cwChebyshev(here, step.to) < cwChebyshev(here, step.stand) &&
		cwChebyshev(here, step.stones[0]) > cwChebyshev(here, step.stones[len(step.stones)-1]) {
		step.stand, step.to = step.to, step.stand
		for i, j := 0, len(step.stones)-1; i < j; i, j = i+1, j-1 {
			step.stones[i], step.stones[j] = step.stones[j], step.stones[i]
		}
	}
	for len(step.stones) > 0 && here == step.stones[0] {
		step.stand = step.stones[0]
		step.stones = step.stones[1:]
	}
	if here == step.to {
		return true
	}
	if len(step.stones) == 0 {
		s.cwWalkTowards(p, st, step.to)
		return false
	}
	target := step.stones[0]
	manhattan := abs(here.X-target.X) + abs(here.Y-target.Y)
	if here.Z != target.Z || manhattan > 1 {
		// Walk to the tile before the stone (the bank end
		// or the previous stone).
		s.cwWalkTowards(p, st, step.stand)
		return false
	}
	dx, dy := sign(target.X-here.X), sign(target.Y-here.Y)
	if (dx == 0) != (dy == 0) {
		if queue := p.MovementQueue(); queue != nil {
			queue.AddSteps(here.Add(dx, dy))
		}
	} else {
		// Diagonal-adjacent: realign via the previous tile.
		s.cwWalkTowards(p, st, step.stand)
	}
	return false
}

// cwRunDoorStep clicks an own-team door open from its
// stand tile. True when no leaf stands any more (open,
// broken or gone), so the route advances.
func (s *state) cwRunDoorStep(p *game.Player, st *botState, step routeStep) bool {
	here := p.Location()
	if here.Z != step.stand.Z || cwChebyshev(here, step.stand) > 1 {
		s.cwWalkTowards(p, st, step.stand)
		return false
	}
	om := s.cwObjectManager()
	var leaf plugins.GameObject
	if om != nil {
		for i, loc := range step.stones {
			if obj := om.Get(step.objectID+i, loc); obj != nil {
				leaf = obj
				break
			}
		}
		if leaf == nil {
			return true
		}
	}
	cycle := s.cycle()
	if cycle < st.nextClickCycle {
		return false
	}
	st.nextClickCycle = cycle + botDoorClickTicks
	option := "open"
	if len(step.stones) == 1 {
		option = "unlock"
	}
	if leaf != nil {
		s.cwBotWalkToObject(p, leaf, func() { s.cwBotClickObject(p, leaf, option) })
		return false
	}
	// No object registry: click a constructed leaf through
	// the emit, or the direct side-door seam without an api.
	leaf = cwBotConstructedLeaf(step)
	if s.cwBotClickObject(p, leaf, option) {
		return false
	}
	if len(step.stones) == 1 {
		s.unlockSideDoor(&plugins.ObjectInteractionEvent{
			Player: p, Object: leaf, ObjectID: leaf.ID(), Location: leaf.Location(),
		})
	}
	return false
}

// cwBotConstructedLeaf rebuilds a door leaf snapshot for
// the no-registry fallback, with the face the mechanics
// tables/tests record for it.
func cwBotConstructedLeaf(step routeStep) plugins.GameObject {
	face := 0
	for _, t := range []team{teamSaradomin, teamZamorak} {
		for _, leaf := range largeDoors[t].leaves {
			if leaf.id == step.objectID {
				face = leaf.face
			}
		}
	}
	switch step.objectID {
	case objSideDoorSara:
		face = 2
	case objSideDoorZam:
		face = 0
	}
	return game.NewGameObject(step.objectID, step.stones[0], 0, face, nil)
}

// cwRunBarrierStep passes the own-team energy barrier from
// its stand tile. True when the bot is outside its respawn
// room (only the spawn room is walled off, so a route
// reused mid-map skips the pass).
func (s *state) cwRunBarrierStep(p *game.Player, st *botState, step routeStep) bool {
	teamID := st.team
	if teamID == teamNone {
		teamID = s.teamOf(p)
	}
	if teamID == teamNone || !teams[teamID].respawnBounds.Inside(p.Location()) {
		return true
	}
	here := p.Location()
	if here != step.stand {
		s.cwWalkTowards(p, st, step.stand)
		return false
	}
	cycle := s.cycle()
	if cycle < st.nextClickCycle {
		return false
	}
	st.nextClickCycle = cycle + botClickTicks
	var obj plugins.GameObject
	if om := s.cwObjectManager(); om != nil {
		obj = om.Get(step.objectID, step.stand)
	}
	if obj == nil {
		obj = game.NewGameObject(step.objectID, step.stand, 0, 0, nil)
	}
	if !s.cwBotClickObject(p, obj, "pass") {
		if barrier, ok := energyBarriers[step.objectID]; ok {
			s.passEnergyBarrier(p, obj, barrier)
		}
	}
	return false
}

// runBotRoute walks/climbs the current route one decision:
// true while there is somewhere to go, false when every
// step is behind the bot (cursor >= len(route)) or it
// cannot make progress (stuck: cursor < len(route), route
// left in place for the caller's fallback).
func runBotRoute(s *state, p *game.Player, st *botState) bool {
	if s == nil || p == nil || st == nil {
		return false
	}
	cycle := s.cycle()
	here := p.Location()
	if !st.routeActive {
		st.routeActive = true
		st.lastTile = here
		st.lastMovedCycle = cycle
	} else if here != st.lastTile {
		st.lastTile = here
		st.lastMovedCycle = cycle
	}
	// Bounded advance loop: each pass either returns or
	// consumes a step / resumes on this floor.
	for guard := 0; guard <= len(st.route)+2; guard++ {
		if st.cursor >= len(st.route) {
			st.routeActive = false
			cwClearPracticeGoal(st)
			return false
		}
		step := &st.route[st.cursor]
		// A climb ends on its landing tile (same-plane
		// battlement stairs included), or one floor away:
		// standing on the destination floor has landed.
		if step.kind == routeClimb &&
			(here == step.to || (step.to.Z != step.stand.Z && here.Z == step.to.Z)) {
			cwAdvanceRoute(st)
			continue
		}
		// Left behind on another floor (a respawn, a skip):
		// resume at the same-floor step nearest the bot.
		if cwStepFloor(*step) != here.Z {
			index := cwFirstStepOnFloor(st.route, st.cursor, here.Z, here)
			if index < 0 {
				st.routeActive = false
				cwClearPracticeGoal(st)
				return false
			}
			st.cursor = index
			st.lastMovedCycle = cycle
			continue
		}
		cwSetPracticeGoal(st, cwStepGoal(*step))
		queue := p.MovementQueue()
		if (queue == nil || queue.Size() == 0) && cycle-st.lastMovedCycle > botStuckTimeoutTick {
			st.routeActive = false
			cwClearPracticeGoal(st)
			return false
		}
		switch step.kind {
		case routeClimb:
			s.cwRunClimbStep(p, st, *step)
			return true
		case routeStones:
			if s.cwRunStonesStep(p, st, step) {
				cwAdvanceRoute(st)
				continue
			}
			cwSetPracticeGoal(st, cwStepGoal(*step))
			return true
		case routeDoor:
			if s.cwRunDoorStep(p, st, *step) {
				cwAdvanceRoute(st)
				continue
			}
			return true
		case routeBarrier:
			if s.cwRunBarrierStep(p, st, *step) {
				cwAdvanceRoute(st)
				continue
			}
			return true
		default: // walk
			tolerance := 1
			if step.stand == step.to {
				tolerance = 0
			}
			if cwChebyshev(here, step.to) <= tolerance {
				cwAdvanceRoute(st)
				continue
			}
			s.cwWalkTowards(p, st, step.to)
			return true
		}
	}
	st.routeActive = false
	cwClearPracticeGoal(st)
	return false
}

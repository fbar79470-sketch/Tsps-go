package castlewars

import "osrs-go-server/internal/game"

// Castle mechanics tables (slice 2, worker A): doors,
// tunnels, catapults, barricades, explosives, ropes and
// navigation. Ids are cache loc ids (the generated
// ObjectIdentifiers values upstream reads); tiles, faces and
// routes are transcribed from the upstream castlewars units
// and Data.CastleWars.js. No verbatim imports.

// Object ids (ObjectIdentifiers).
const (
	objGate26          = 1568  // GATE_26 (middle-island tunnel gate)
	objCatapultZamorak = 4381  // CATAPULT_4
	objCatapultSara    = 4382  // CATAPULT_5
	objCatapultSaraBrk = 4385  // CATAPULT_6 (broken)
	objCatapultZamBrk  = 4386  // CATAPULT_7 (broken)
	objSteppingStone   = 4411  // STEPPING_STONE
	objStaircase13     = 4415  // STAIRCASE_13
	objStaircase15     = 4417  // STAIRCASE_15
	objStaircase16     = 4418  // STAIRCASE_16
	objStaircase17     = 4419  // STAIRCASE_17
	objStaircase18     = 4420  // STAIRCASE_18
	objLargeDoor24     = 4423  // LARGE_DOOR_24
	objLargeDoor25     = 4424  // LARGE_DOOR_25
	objLargeDoor26     = 4425  // LARGE_DOOR_26 (open)
	objLargeDoor27     = 4426  // LARGE_DOOR_27 (open)
	objLargeDoor28     = 4427  // LARGE_DOOR_28
	objLargeDoor29     = 4428  // LARGE_DOOR_29
	objLargeDoor30     = 4429  // LARGE_DOOR_30 (open)
	objLargeDoor31     = 4430  // LARGE_DOOR_31 (open)
	objBrokenDoor      = 4431  // BROKEN_DOOR
	objBrokenDoor2     = 4432  // BROKEN_DOOR_2
	objBrokenDoor3     = 4433  // BROKEN_DOOR_3
	objBrokenDoor4     = 4434  // BROKEN_DOOR_4
	objRocksFull       = 4437  // ROCKS_21
	objRocksHalf       = 4438  // ROCKS_22
	objClimbingRope    = 4444  // CLIMBING_ROPE_5
	objBattlementsSara = 4446  // BATTLEMENTS
	objBattlementsZam  = 4447  // BATTLEMENTS_2
	objCaveWall        = 4448  // CAVE_WALL
	objSideDoorSara    = 4465  // DOOR_125 (locked)
	objSideDoorSaraOp  = 4466  // DOOR_126 (open)
	objSideDoorZam     = 4467  // DOOR_127 (locked)
	objSideDoorZamOp   = 4468  // DOOR_128 (open)
	objBarrierSara     = 4469  // ENERGY_BARRIER
	objBarrierZam      = 4470  // ENERGY_BARRIER_2
	objTrapdoor16      = 4471  // TRAPDOOR_16
	objTrapdoor17      = 4472  // TRAPDOOR_17
	objLadder46        = 4911  // LADDER_46
	objLadder47        = 4912  // LADDER_47
	objLadder63        = 6280  // LADDER_63
	objLadder64        = 6281  // LADDER_64
	objHollowTree      = 10830 // HOLLOW_TREE_3
	objLadder195       = 16683 // LADDER_195
	objLadder218       = 17387 // LADDER_218
)

// coordOffsets maps a loc face to its outward tile step
// (Doors/Ropes COORD_OFFSETS).
var coordOffsets = [4][2]int{{-1, 0}, {0, 1}, {1, 0}, {0, -1}}

// objectSnapshot is one castle loc as mechanics swaps it:
// id, tile, shape and face. Swaps are remembered so the
// castle is rebuilt on castlewars:reset.
type objectSnapshot struct {
	id   int
	loc  game.Location
	typ  int
	face int
}

func snap(id, x, y, z, typ, face int) objectSnapshot {
	return objectSnapshot{id: id, loc: game.Location{X: x, Y: y, Z: z}, typ: typ, face: face}
}

// largeDoorData is one castle's main door: closed leaves,
// the swung-open leaves (for the plane-change resend) and
// the broken leaves, in matching order.
type largeDoorData struct {
	leaves  [2]objectSnapshot
	open    [2]objectSnapshot
	broken  [2]objectSnapshot
	insideY func(y int) bool // player Y counts as inside
}

var largeDoors = [3]largeDoorData{
	teamSaradomin: {
		leaves:  [2]objectSnapshot{snap(objLargeDoor24, 2426, 3088, 0, 0, 3), snap(objLargeDoor25, 2427, 3088, 0, 0, 3)},
		open:    [2]objectSnapshot{snap(objLargeDoor26, 2426, 3087, 0, 0, 0), snap(objLargeDoor27, 2427, 3087, 0, 0, 0)},
		broken:  [2]objectSnapshot{snap(objBrokenDoor2, 2426, 3087, 0, 0, 0), snap(objBrokenDoor, 2427, 3087, 0, 0, 2)},
		insideY: func(y int) bool { return y < 3088 },
	},
	teamZamorak: {
		leaves:  [2]objectSnapshot{snap(objLargeDoor28, 2373, 3119, 0, 0, 1), snap(objLargeDoor29, 2372, 3119, 0, 0, 1)},
		open:    [2]objectSnapshot{snap(objLargeDoor30, 2373, 3120, 0, 0, 0), snap(objLargeDoor31, 2372, 3120, 0, 0, 0)},
		broken:  [2]objectSnapshot{snap(objBrokenDoor4, 2373, 3120, 0, 0, 2), snap(objBrokenDoor3, 2372, 3120, 0, 0, 0)},
		insideY: func(y int) bool { return y > 3119 },
	},
}

// sideDoorData is one castle's lockable side door.
type sideDoorData struct {
	lockedID int
	openID   int
	loc      game.Location
	insideX  func(x int) bool
}

var sideDoors = [3]sideDoorData{
	teamSaradomin: {lockedID: objSideDoorSara, openID: objSideDoorSaraOp,
		loc: game.Location{X: 2415, Y: 3073, Z: 0}, insideX: func(x int) bool { return x >= 2415 }},
	teamZamorak: {lockedID: objSideDoorZam, openID: objSideDoorZamOp,
		loc: game.Location{X: 2384, Y: 3134, Z: 0}, insideX: func(x int) bool { return x <= 2384 }},
}

// tunnelPatch is one tunnel mouth: the owning team, the
// overlay varbit slot it drives, the rock pile's corner
// tile and face (face 0 = north-south, 1 = east-west), and
// the cave-wall corner tiles an explosive/mining collapse
// is used on. The patch footprint is 2x2 from the corner.
type tunnelPatch struct {
	owner team
	slot  teamVarbit
	rocks game.Location
	face  int
	walls [4]game.Location
}

var tunnelPatches = [4]tunnelPatch{
	{owner: teamSaradomin, slot: tvTunnelNSClear,
		rocks: game.Location{X: 2401, Y: 9494, Z: 0}, face: 0,
		walls: [4]game.Location{{X: 2400, Y: 9493}, {X: 2403, Y: 9493}, {X: 2400, Y: 9496}, {X: 2403, Y: 9496}}},
	{owner: teamSaradomin, slot: tvTunnelEWClear,
		rocks: game.Location{X: 2409, Y: 9503, Z: 0}, face: 1,
		walls: [4]game.Location{{X: 2408, Y: 9502}, {X: 2408, Y: 9505}, {X: 2411, Y: 9502}, {X: 2411, Y: 9505}}},
	{owner: teamZamorak, slot: tvTunnelNSClear,
		rocks: game.Location{X: 2400, Y: 9512, Z: 0}, face: 0,
		walls: [4]game.Location{{X: 2399, Y: 9511}, {X: 2402, Y: 9511}, {X: 2399, Y: 9514}, {X: 2402, Y: 9514}}},
	{owner: teamZamorak, slot: tvTunnelEWClear,
		rocks: game.Location{X: 2391, Y: 9501, Z: 0}, face: 1,
		walls: [4]game.Location{{X: 2390, Y: 9500}, {X: 2393, Y: 9500}, {X: 2390, Y: 9503}, {X: 2393, Y: 9503}}},
}

// catapultData is one team's catapult: intact/broken ids,
// face, projectile origin, the machine's tile, the (0,0)
// landing tile, the interface marker start and the aim
// step direction.
type catapultData struct {
	id       int
	brokenID int
	face     int
	from     game.Location
	at       game.Location
	landing  game.Location
	markerX  int
	markerY  int
	step     int
}

var catapults = [3]catapultData{
	teamSaradomin: {id: objCatapultSara, brokenID: objCatapultSaraBrk, face: 3,
		from: game.Location{X: 2414, Y: 3089}, at: game.Location{X: 2413, Y: 3088},
		landing: game.Location{X: 2412, Y: 3091}, markerX: 167, markerY: 168, step: -1},
	teamZamorak: {id: objCatapultZamorak, brokenID: objCatapultZamBrk, face: 1,
		from: game.Location{X: 2385, Y: 3118}, at: game.Location{X: 2384, Y: 3117},
		landing: game.Location{X: 2387, Y: 3116}, markerX: 60, markerY: 59, step: 1},
}

// climbRoute is one fixed stair/ladder/gate move: clicking
// the object standing on from lands the player on to.
type climbRoute struct {
	from game.Location
	to   game.Location
}

func route(fx, fy, fz, tx, ty, tz int) climbRoute {
	return climbRoute{
		from: game.Location{X: fx, Y: fy, Z: fz},
		to:   game.Location{X: tx, Y: ty, Z: tz},
	}
}

// climbRoutes is Data CLIMB_ROUTES by object id.
var climbRoutes = map[int][]climbRoute{
	objStaircase15: {
		route(2428, 3081, 1, 2430, 3080, 2),
		route(2425, 3074, 2, 2426, 3074, 3),
		route(2419, 3078, 0, 2420, 3080, 1),
	},
	// Up onto the raised battlements (both floors read as
	// z0; the stair carries across).
	objStaircase17: {route(2416, 3074, 0, 2415, 3083, 0)},
	objStaircase18: {route(2379, 3132, 0, 2384, 3124, 0)},
	// The middle-island gate down into the tunnels.
	objGate26: {route(2399, 3099, 0, 2399, 9500, 0)},
	objStaircase13: {
		route(2419, 3080, 1, 2419, 3077, 0),
		route(2430, 3081, 2, 2427, 3081, 1),
		route(2425, 3074, 3, 2425, 3077, 2),
		route(2374, 3133, 3, 2374, 3130, 2),
		route(2369, 3126, 2, 2372, 3126, 1),
		route(2380, 3127, 1, 2380, 3130, 0),
	},
	objLadder46: {
		route(2421, 3073, 1, 2421, 3074, 0),
		route(2378, 3134, 1, 2378, 3133, 0),
	},
	objLadder195: {
		route(2421, 3073, 0, 2421, 3074, 1),
		route(2378, 3134, 0, 2378, 3133, 1),
	},
	objLadder47: {
		route(2430, 3082, 0, 2430, 9481, 0),
		route(2369, 3125, 0, 2369, 9526, 0),
	},
	objLadder218: {
		route(2369, 9525, 0, 2369, 3126, 0),
		route(2430, 9482, 0, 2430, 3081, 0),
		route(2400, 9508, 0, 2400, 3107, 0),
		route(2399, 9499, 0, 2399, 3100, 0),
	},
	objHollowTree: {
		route(2430, 9482, 0, 2430, 3081, 0),
		route(2369, 9525, 0, 2369, 3126, 0),
	},
	objStaircase16: {
		route(2380, 3127, 0, 2379, 3127, 1),
		route(2369, 3126, 1, 2369, 3127, 2),
		route(2374, 3131, 2, 2373, 3133, 3),
	},
}

// fixedMoves is Data FIXED_MOVES: inner ladders that always
// land on the same tile.
var fixedMoves = map[int]game.Location{
	objLadder64: {X: 2370, Y: 3132, Z: 2},
	objLadder63: {X: 2429, Y: 3075, Z: 2},
}

// trapdoorRoute is Data TRAPDOOR_ROUTES: the blocked team
// may not drop through into its own respawn room.
type trapdoorRoute struct {
	blocked team
	to      game.Location
}

var trapdoorRoutes = map[int]trapdoorRoute{
	objTrapdoor16: {blocked: teamZamorak, to: game.Location{X: 2429, Y: 3075, Z: 1}},
	objTrapdoor17: {blocked: teamSaradomin, to: game.Location{X: 2370, Y: 3132, Z: 1}},
}

// barrierCrossing is one energy-barrier walk-through: the
// barrier tile, the tile the crossing starts from and the
// tile it ends on (Data ENERGY_BARRIERS).
type barrierCrossing struct {
	at   game.Location
	from game.Location
	to   game.Location
}

type energyBarrier struct {
	owner     team
	crossings [4]barrierCrossing
}

func crossing(ax, ay, fx, fy, tx, ty int) barrierCrossing {
	return barrierCrossing{
		at:   game.Location{X: ax, Y: ay, Z: 1},
		from: game.Location{X: fx, Y: fy, Z: 1},
		to:   game.Location{X: tx, Y: ty, Z: 1},
	}
}

var energyBarriers = map[int]energyBarrier{
	objBarrierSara: {owner: teamSaradomin, crossings: [4]barrierCrossing{
		crossing(2426, 3080, 2426, 3080, 2426, 3081),
		crossing(2426, 3080, 2426, 3081, 2426, 3080),
		crossing(2423, 3076, 2422, 3076, 2423, 3076),
		crossing(2423, 3076, 2423, 3076, 2422, 3076),
	}},
	objBarrierZam: {owner: teamZamorak, crossings: [4]barrierCrossing{
		crossing(2373, 3127, 2373, 3126, 2373, 3127),
		crossing(2373, 3127, 2373, 3127, 2373, 3126),
		crossing(2376, 3131, 2376, 3131, 2377, 3131),
		crossing(2376, 3131, 2377, 3131, 2376, 3131),
	}},
}

// Cache-nameless inner-ladder rails removed at startup so
// they do not block the castle ladders (Navigation
// CASTLE_RAIL_IDS / CASTLE_RAIL_TILES, plane 1).
var castleRailIDs = map[int]bool{4410: true, 4908: true}

var castleRailTiles = [4]game.Location{
	{X: 2420, Y: 3074, Z: 1}, {X: 2422, Y: 3074, Z: 1},
	{X: 2379, Y: 3133, Z: 1}, {X: 2377, Y: 3133, Z: 1},
}

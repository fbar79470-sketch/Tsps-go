package agentmcp

import "container/heap"

// planner.go — ports of the two TS route planners the AgentMcp
// tools stand on:
//
//   - planTravel (TravelRoutes.AgentMcp.js): A* over tile
//     collision on every plane, joined by transport edges and
//     synthetic map-door edges. Powers travel_to.
//   - planRouteLong (bots' LongRoutePlanner): same-plane
//     4-directional A* in a widening box, doors passable at
//     cost 4, waypoints every 12 tiles. Powers plan_route.
//
// Both are pure: collision, doors, and transport usability are
// passed in, so they unit-test on fake maps.

// Collision flags (RsmodRouteFinding), as in TravelRoutes.
const (
	wallNorthWest = 0x1
	wallNorth     = 0x2
	wallNorthEast = 0x4
	wallEast      = 0x8
	wallSouthEast = 0x10
	wallSouth     = 0x20
	wallSouthWest = 0x40
	wallWest      = 0x80
	clipLoc       = 0x100
	clipFloor     = 0x200000 | 0x40000
	clipBlocked   = clipLoc | clipFloor
)

const (
	doorCost        = 4
	maxExpansions   = 600000
	defaultGoalDist = 1
)

type clipFunc func(x, y, z int) int32

// doorFunc returns the map-door transport standing on a tile
// (menu/id/object filled, From/To set by the planner), or nil.
type doorFunc func(t Tile) *Transport

type usableFunc func(tr *Transport) bool

type travelStep struct {
	Tile
	Via *Transport // transport that reached this step; nil for walks
}

type travelPlan struct {
	Steps      []travelStep
	Cost       int
	Expansions int
}

type heapItem struct {
	key int64
	f   int
}

type tileHeap []heapItem

func (h tileHeap) Len() int           { return len(h) }
func (h tileHeap) Less(i, j int) bool { return h[i].f < h[j].f }
func (h tileHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *tileHeap) Push(v any)        { *h = append(*h, v.(heapItem)) }
func (h *tileHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

func unkey(k int64) Tile {
	return Tile{
		Z: int(k / 268435456),
		X: int(k/16384) % 16384,
		Y: int(k % 16384),
	}
}

var straightMoves = []struct {
	dx, dy int
	wall   int32
}{
	{0, 1, wallSouth},
	{1, 0, wallWest},
	{0, -1, wallNorth},
	{-1, 0, wallEast},
}

var diagonalMoves = []struct {
	dx, dy       int
	corner, x, y int32
}{
	{1, 1, wallSouthWest | wallSouth | wallWest, wallWest, wallSouth},
	{-1, 1, wallSouthEast | wallSouth | wallEast, wallEast, wallSouth},
	{1, -1, wallNorthWest | wallNorth | wallWest, wallWest, wallNorth},
	{-1, -1, wallNorthEast | wallNorth | wallEast, wallEast, wallNorth},
}

// planTravel is the TravelRoutes A*: 8-directional walking
// (diagonals never cross doors), wall crossings only via a
// transport row or a synthetic map-door, transport edges from
// their exact origin tile, Chebyshev heuristic ignoring plane,
// goal test z==to.z && cheb <= goalReach. Closed tiles are
// never reopened. Returns nil when no route exists within the
// expansion cap.
func planTravel(from, to Tile, clip clipFunc, transportsAt func(Tile) []*Transport, doorAt doorFunc, usable usableFunc, goalReach int) *travelPlan {
	if usable == nil {
		usable = func(*Transport) bool { return true }
	}
	if doorAt == nil {
		doorAt = func(Tile) *Transport { return nil }
	}
	g := map[int64]int{}
	parent := map[int64]int64{}
	via := map[int64]*Transport{}
	closed := map[int64]bool{}
	open := &tileHeap{}
	heuristic := func(x, y int) int {
		return Tile{X: x, Y: y}.Chebyshev(to)
	}
	start := from.key()
	g[start] = 0
	heap.Push(open, heapItem{key: start, f: heuristic(from.X, from.Y)})

	relax := func(current, next int64, cost int, tr *Transport) {
		if closed[next] {
			return
		}
		tentative := g[current] + cost
		if known, ok := g[next]; ok && tentative >= known {
			return
		}
		g[next] = tentative
		parent[next] = current
		if tr != nil {
			via[next] = tr
		} else {
			delete(via, next)
		}
		at := unkey(next)
		heap.Push(open, heapItem{key: next, f: tentative + heuristic(at.X, at.Y)})
	}

	expansions := 0
	found := int64(-1)
	for open.Len() > 0 && expansions < maxExpansions {
		current := heap.Pop(open).(heapItem).key
		if closed[current] {
			continue
		}
		closed[current] = true
		expansions++
		at := unkey(current)
		if at.Z == to.Z && heuristic(at.X, at.Y) <= goalReach {
			found = current
			break
		}
		for _, move := range straightMoves {
			nx, ny := at.X+move.dx, at.Y+move.dy
			flag := clip(nx, ny, at.Z)
			if flag&clipBlocked != 0 {
				continue
			}
			if flag&move.wall != 0 {
				// Through a wall only by a closed door with no
				// transport row of its own.
				hasRow := false
				for _, tr := range transportsAt(at) {
					if tr.To.X == nx && tr.To.Y == ny && tr.To.Z == at.Z {
						hasRow = true
						break
					}
				}
				if hasRow {
					continue
				}
				door := doorAt(Tile{X: nx, Y: ny, Z: at.Z})
				if door == nil {
					door = doorAt(at)
				}
				if door != nil {
					edge := *door
					edge.From = at
					edge.To = Tile{X: nx, Y: ny, Z: at.Z}
					edge.MapDoor = true
					if usable(&edge) {
						relax(current, edge.To.key(), doorCost, &edge)
					}
				}
				continue
			}
			relax(current, Tile{X: nx, Y: ny, Z: at.Z}.key(), 1, nil)
		}
		for _, move := range diagonalMoves {
			nx, ny := at.X+move.dx, at.Y+move.dy
			if clip(nx, ny, at.Z)&(clipBlocked|move.corner) != 0 {
				continue
			}
			if clip(nx, at.Y, at.Z)&(clipBlocked|move.x) != 0 {
				continue
			}
			if clip(at.X, ny, at.Z)&(clipBlocked|move.y) != 0 {
				continue
			}
			relax(current, Tile{X: nx, Y: ny, Z: at.Z}.key(), 1, nil)
		}
		for _, tr := range transportsAt(at) {
			if !usable(tr) {
				continue
			}
			relax(current, tr.To.key(), tr.Cost(), tr)
		}
	}
	if found == -1 {
		return nil
	}
	var steps []travelStep
	for at := found; ; {
		step := travelStep{Tile: unkey(at), Via: via[at]}
		steps = append(steps, step)
		p, ok := parent[at]
		if !ok {
			break
		}
		at = p
	}
	for i, j := 0, len(steps)-1; i < j; i, j = i+1, j-1 {
		steps[i], steps[j] = steps[j], steps[i]
	}
	return &travelPlan{Steps: steps, Cost: g[found], Expansions: expansions}
}

// leg is one executable piece of a travel plan: a walk over
// tiles, or one transport hop.
type leg struct {
	Kind      string // "walk" | "transport"
	Tiles     []Tile // walk legs (both endpoints included)
	Transport *Transport
	Arrive    Tile // transport legs
}

// toLegs splits plan steps into walks and transports
// (TravelRoutes toLegs).
func toLegs(steps []travelStep) []leg {
	if len(steps) == 0 {
		return nil
	}
	var legs []leg
	walk := []Tile{steps[0].Tile}
	for _, step := range steps[1:] {
		if step.Via == nil {
			walk = append(walk, step.Tile)
			continue
		}
		if len(walk) > 1 {
			legs = append(legs, leg{Kind: "walk", Tiles: walk})
		}
		legs = append(legs, leg{Kind: "transport", Transport: step.Via, Arrive: step.Tile})
		walk = []Tile{step.Tile}
	}
	if len(walk) > 1 {
		legs = append(legs, leg{Kind: "walk", Tiles: walk})
	}
	return legs
}

// skipStep is one stretch of a skipWalks walk leg: hop straight
// to Tiles[Index] (Skip) or walk to it.
type skipStep struct {
	Skip  bool
	Index int
}

const (
	skipMargin = 3
	minSkip    = 5
)

// skipPlan ports TravelRoutes skipPlan: tiles around area
// changes (margin either side) and unsafe tiles are walked;
// stretches of at least minSkip unmarked tiles become hops.
// The margin is asymmetric per TS: an area change at index i
// marks i-margin .. i+margin-1.
func skipPlan(tiles []Tile, areaAt func(Tile) string, unsafe func(Tile) bool) []skipStep {
	if len(tiles) < 2 {
		return nil
	}
	if unsafe == nil {
		unsafe = func(Tile) bool { return false }
	}
	last := len(tiles) - 1
	areas := make([]string, len(tiles))
	walk := make([]bool, len(tiles))
	for i, t := range tiles {
		areas[i] = areaAt(t)
		walk[i] = unsafe(t)
	}
	for i := 1; i <= last; i++ {
		if areas[i] == areas[i-1] {
			continue
		}
		for j := max(0, i-skipMargin); j <= min(last, i+skipMargin-1); j++ {
			walk[j] = true
		}
	}
	var steps []skipStep
	for at := 0; at < last; {
		end := at + 1
		skipping := !walk[end]
		for end < last && !walk[end+1] == skipping {
			end++
		}
		kind := skipping && end-at >= minSkip
		if !kind && len(steps) > 0 && !steps[len(steps)-1].Skip {
			steps[len(steps)-1].Index = end
		} else {
			steps = append(steps, skipStep{Skip: kind, Index: end})
		}
		at = end
	}
	return steps
}

// --- plan_route: the bots' LongRoutePlanner ---

const (
	maxBoxSide        = 640
	longMaxExpansions = 120000
	nearGoalTiles     = 10
	waypointSpacing   = 12
)

type routeWaypoint struct {
	Tile
	Door bool
}

type routePlan struct {
	Waypoints []routeWaypoint
	Tiles     int
}

// planRouteLong ports LongRoutePlanner.planRoute: same-plane
// 4-directional A* in a box around start/goal, widened until a
// way through is found (shared expansion budget). Walls are
// passable at doorCost when a door/gate stands on either side.
// exactOnly suppresses the near-goal fallback (closest tile
// within nearGoalTiles).
func planRouteLong(from, to Tile, clip clipFunc, isDoor func(Tile) bool, exactOnly bool, goalReach int) *routePlan {
	span := from.Chebyshev(to)
	budget := longMaxExpansions
	var nearest *routePlan
	for margin := max(64, span/2); budget > 0; margin *= 2 {
		plan, exact, tooBig := planInBox(from, to, clip, isDoor, goalReach, margin, &budget)
		if tooBig {
			break
		}
		if exact {
			return plan
		}
		if plan != nil {
			nearest = plan
		}
		if span+2*margin >= maxBoxSide {
			break
		}
	}
	if exactOnly {
		return nil
	}
	return nearest
}

func planInBox(from, to Tile, clip clipFunc, isDoor func(Tile) bool, goalReach, margin int, budget *int) (plan *routePlan, exact bool, tooBig bool) {
	z := from.Z
	minX := min(from.X, to.X) - margin
	minY := min(from.Y, to.Y) - margin
	width := max(from.X, to.X) + margin - minX + 1
	height := max(from.Y, to.Y) + margin - minY + 1
	if width > maxBoxSide || height > maxBoxSide {
		return nil, false, true
	}
	cell := func(x, y int) int { return (y-minY)*width + (x - minX) }
	heuristic := func(x, y int) int {
		dx := x - to.X
		if dx < 0 {
			dx = -dx
		}
		dy := y - to.Y
		if dy < 0 {
			dy = -dy
		}
		return dx + dy
	}
	gScore := map[int]int{}
	parent := map[int]int{}
	closed := map[int]bool{}
	doorMemo := map[int64]bool{}
	doorAt := func(x, y int) bool {
		k := int64(x)*65536 + int64(y)
		v, ok := doorMemo[k]
		if !ok {
			v = isDoor != nil && isDoor(Tile{X: x, Y: y, Z: z})
			doorMemo[k] = v
		}
		return v
	}

	start := cell(from.X, from.Y)
	gScore[start] = 0
	parent[start] = -1
	open := &tileHeap{}
	heap.Push(open, heapItem{key: int64(start), f: heuristic(from.X, from.Y)})
	best := start
	bestDistance := from.Chebyshev(to)
	found := -1
	expansions := 0
	for open.Len() > 0 && expansions < *budget {
		current := int(heap.Pop(open).(heapItem).key)
		if closed[current] {
			continue
		}
		closed[current] = true
		expansions++
		x := minX + current%width
		y := minY + current/width
		distance := Tile{X: x, Y: y}.Chebyshev(to)
		if distance < bestDistance {
			bestDistance = distance
			best = current
		}
		if distance <= goalReach {
			found = current
			break
		}
		for _, move := range straightMoves {
			nx, ny := x+move.dx, y+move.dy
			if nx < minX || ny < minY || nx >= minX+width || ny >= minY+height {
				continue
			}
			next := cell(nx, ny)
			if closed[next] {
				continue
			}
			flag := clip(nx, ny, z)
			if flag&clipBlocked != 0 {
				continue
			}
			cost := 1
			if flag&move.wall != 0 {
				if !doorAt(nx, ny) && !doorAt(x, y) {
					continue
				}
				cost = doorCost
			}
			tentative := gScore[current] + cost
			if known, ok := gScore[next]; ok && tentative >= known {
				continue
			}
			gScore[next] = tentative
			parent[next] = current
			heap.Push(open, heapItem{key: int64(next), f: tentative + heuristic(nx, ny)})
		}
	}
	*budget -= expansions
	exact = found != -1
	if !exact && bestDistance <= nearGoalTiles && best != start {
		found = best
	}
	if found == -1 {
		return nil, false, false
	}
	var tiles []Tile
	for at := found; at != -1; at = parent[at] {
		tiles = append(tiles, Tile{X: minX + at%width, Y: minY + at/width, Z: z})
	}
	for i, j := 0, len(tiles)-1; i < j; i, j = i+1, j-1 {
		tiles[i], tiles[j] = tiles[j], tiles[i]
	}
	return &routePlan{Waypoints: toWaypoints(tiles, clip), Tiles: len(tiles)}, exact, false
}

// toWaypoints: every waypointSpacing tiles, plus both tiles of
// each door crossing (far side flagged Door), plus the end;
// adjacent duplicates merged (LongRoutePlanner toWaypoints).
func toWaypoints(tiles []Tile, clip clipFunc) []routeWaypoint {
	var waypoints []routeWaypoint
	sinceLast := 0
	for i := 1; i < len(tiles); i++ {
		prev, tile := tiles[i-1], tiles[i]
		sinceLast++
		crossesDoor := false
		for _, move := range straightMoves {
			if move.dx == tile.X-prev.X && move.dy == tile.Y-prev.Y {
				crossesDoor = clip(tile.X, tile.Y, tile.Z)&move.wall != 0
				break
			}
		}
		if crossesDoor {
			waypoints = append(waypoints, routeWaypoint{Tile: prev})
			waypoints = append(waypoints, routeWaypoint{Tile: tile, Door: true})
			sinceLast = 0
		} else if sinceLast >= waypointSpacing || i == len(tiles)-1 {
			waypoints = append(waypoints, routeWaypoint{Tile: tile})
			sinceLast = 0
		}
	}
	var unique []routeWaypoint
	for _, point := range waypoints {
		if n := len(unique); n > 0 && unique[n-1].X == point.X && unique[n-1].Y == point.Y {
			unique[n-1].Door = unique[n-1].Door || point.Door
		} else {
			unique = append(unique, point)
		}
	}
	return unique
}

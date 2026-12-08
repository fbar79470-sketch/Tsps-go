package agentmcp

// geometry.go — the pure geometry port (TS
// EditGeometry.AgentMcp.js): turns a shape description into
// the tiles it covers. No world state, no I/O. Every tile list
// is de-duplicated ("x,y", first wins) in a stable order.
// JS Math.round is floor(x+0.5).

import (
	"math"
	"sort"
)

type geoTile struct{ X, Y int }

func jsRound(f float64) int { return int(math.Floor(f + 0.5)) }

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func geoUnique(tiles []geoTile) []geoTile {
	seen := map[geoTile]bool{}
	out := []geoTile{}
	for _, t := range tiles {
		if seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

// geoLine: tiles along a straight line, both ends included.
func geoLine(x1, y1, x2, y2 int) []geoTile {
	dx, dy := x2-x1, y2-y1
	steps := max(abs(dx), abs(dy))
	if steps == 0 {
		return []geoTile{{X: x1, Y: y1}}
	}
	tiles := []geoTile{}
	for i := 0; i <= steps; i++ {
		tiles = append(tiles, geoTile{
			X: jsRound(float64(x1) + float64(dx*i)/float64(steps)),
			Y: jsRound(float64(y1) + float64(dy*i)/float64(steps)),
		})
	}
	return geoUnique(tiles)
}

// geoRing: ring of tiles at radius from a centre; thickness
// grows it outward; gapDegrees opens an arc centred on
// gapAngle (0 = east, 90 = north).
func geoRing(cx, cy, radius, thickness int, gapDegrees, gapAngle float64) []geoTile {
	thickness = max(1, thickness)
	limit := float64(radius + 2)
	outer := float64(radius) + float64(thickness-1)/2
	inner := float64(radius) - float64(thickness)/2 - 0.5
	tiles := []geoTile{}
	for x := int(math.Floor(float64(cx) - limit)); x <= int(math.Ceil(float64(cx)+limit)); x++ {
		for y := int(math.Floor(float64(cy) - limit)); y <= int(math.Ceil(float64(cy)+limit)); y++ {
			distance := math.Hypot(float64(x-cx), float64(y-cy))
			if distance > outer+0.5 || distance < inner {
				continue
			}
			if gapDegrees > 0 {
				angle := math.Atan2(float64(y-cy), float64(x-cx)) * 180 / math.Pi
				delta := math.Abs(jsMod(angle-gapAngle+540, 360) - 180)
				if delta <= gapDegrees/2 {
					continue
				}
			}
			tiles = append(tiles, geoTile{X: x, Y: y})
		}
	}
	return geoUnique(tiles)
}

// jsMod is JS % with a positive result: ((a % n) + n) % n.
func jsMod(a, n float64) float64 {
	return math.Mod(math.Mod(a, n)+n, n)
}

// geoBox: rectangle outline; doorSide ("north"/"south"/
// "east"/"west", "" = none) opens a doorway at the middle of
// that side.
func geoBox(x1, y1, x2, y2 int, doorSide string, doorWidth int) []geoTile {
	minX, maxX := min(x1, x2), max(x1, x2)
	minY, maxY := min(y1, y2), max(y1, y2)
	doorWidth = max(1, doorWidth)
	midX := jsRound(float64(minX+maxX) / 2)
	midY := jsRound(float64(minY+maxY) / 2)
	half := doorWidth / 2
	inDoorway := func(x, y int) bool {
		switch doorSide {
		case "north":
			return y == maxY && abs(x-midX) <= half
		case "south":
			return y == minY && abs(x-midX) <= half
		case "east":
			return x == maxX && abs(y-midY) <= half
		case "west":
			return x == minX && abs(y-midY) <= half
		}
		return false
	}
	tiles := []geoTile{}
	for x := minX; x <= maxX; x++ {
		for y := minY; y <= maxY; y++ {
			onEdge := x == minX || x == maxX || y == minY || y == maxY
			if !onEdge || inDoorway(x, y) {
				continue
			}
			tiles = append(tiles, geoTile{X: x, Y: y})
		}
	}
	return geoUnique(tiles)
}

// geoTower: filled rectangle from (x,y).
func geoTower(x, y, width, height int) []geoTile {
	width = max(1, width)
	height = max(1, height)
	tiles := []geoTile{}
	for dx := 0; dx < width; dx++ {
		for dy := 0; dy < height; dy++ {
			tiles = append(tiles, geoTile{X: x + dx, Y: y + dy})
		}
	}
	return geoUnique(tiles)
}

// geoRepeated: tiles spaced every spacing along a line.
func geoRepeated(x1, y1, x2, y2, spacing int) []geoTile {
	spacing = max(1, spacing)
	out := []geoTile{}
	for i, t := range geoLine(x1, y1, x2, y2) {
		if i%spacing == 0 {
			out = append(out, t)
		}
	}
	return out
}

// geoAvenue: two parallel rows offset from a centre line; the
// centre row itself is not included.
func geoAvenue(x1, y1, x2, y2, offset, spacing int) []geoTile {
	offset = max(1, offset)
	spacing = max(1, spacing)
	horizontal := abs(x2-x1) >= abs(y2-y1)
	tiles := []geoTile{}
	for _, t := range geoRepeated(x1, y1, x2, y2, spacing) {
		if horizontal {
			tiles = append(tiles, geoTile{X: t.X, Y: t.Y + offset}, geoTile{X: t.X, Y: t.Y - offset})
		} else {
			tiles = append(tiles, geoTile{X: t.X + offset, Y: t.Y}, geoTile{X: t.X - offset, Y: t.Y})
		}
	}
	return geoUnique(tiles)
}

// geoRotate rotates a tile list around the origin tile. The
// turn count is fractional in TS (degrees/90), so 45 degrees
// still turns once; the loop keeps that shape.
func geoRotate(tiles []geoTile, degrees, ox, oy int) []geoTile {
	turns := float64(((degrees%360)+360)%360) / 90
	out := append([]geoTile(nil), tiles...)
	for turn := 0; float64(turn) < turns; turn++ {
		next := make([]geoTile, len(out))
		for i, t := range out {
			next[i] = geoTile{X: ox + (t.Y - oy), Y: oy - (t.X - ox)}
		}
		out = next
	}
	return geoUnique(out)
}

// facingFor: wall facing — 1 on north/south runs, 0 on
// east/west.
func facingFor(cx, cy, x, y int) int {
	if abs(x-cx) > abs(y-cy) {
		return 1
	}
	return 0
}

// footprint: the tiles a loc covers at rotation face — its
// size for scenery (10, 11) and ground decoration (22),
// swapped on a quarter turn; one tile otherwise.
func footprint(shape, face, sizeX, sizeY int) (w, h int) {
	if shape != 10 && shape != 11 && shape != 22 {
		return 1, 1
	}
	if face%2 == 1 {
		return sizeY, sizeX
	}
	return sizeX, sizeY
}

type locAt struct{ DX, DY, Z, Type, Face int }

// rotateLoc turns a loc inside a width x height template a
// quarter turn clockwise, turns times, keeping the template's
// low corner at 0,0.
func rotateLoc(l locAt, turns, width, height, sizeX, sizeY int) locAt {
	out := l
	w, h := width, height
	n := ((turns % 4) + 4) % 4
	for i := 0; i < n; i++ {
		fw, _ := footprint(out.Type, out.Face, sizeX, sizeY)
		out.DX, out.DY = out.DY, w-out.DX-fw
		out.Face = (out.Face + 1) & 3
		w, h = h, w
	}
	return out
}

// rotateOffset turns a tile offset inside a width x height
// template like rotateLoc.
func rotateOffset(dx, dy, turns, width, height int) (int, int) {
	x, y := dx, dy
	w, h := width, height
	n := ((turns % 4) + 4) % 4
	for i := 0; i < n; i++ {
		x, y = y, w-1-x
		w, h = h, w
	}
	return x, y
}

type wallPiece struct{ X, Y, Type, Face int }

var edgeFace = map[string]int{"W": 0, "N": 1, "E": 2, "S": 3}
var cornerFace = map[string]int{"N,W": 0, "E,N": 1, "E,S": 2, "S,W": 3}

func sign(v int) int {
	if v > 0 {
		return 1
	}
	if v < 0 {
		return -1
	}
	return 0
}

// wallPath: wall pieces along a path of tile corners ((x,y) is
// the south-west corner of tile x,y). Axis steps become
// straight walls (shape 0) on the edge they run along, two
// edges of one tile an L corner (shape 2), 45-degree steps
// diagonal walls (shape 9). side picks the tile on the "left"
// or "right" of the walking direction; for a closed path,
// facing "out"/"in" picks it whichever way the corners run.
// gaps are corners whose following edge stays open; they come
// back as openings.
func wallPath(points [][2]int, closed bool, gaps [][2]int, side, facing string) (pieces, openings []wallPiece) {
	closed = closed && len(points) > 2
	if side != "right" {
		side = "left"
	}
	if closed && (facing == "in" || facing == "out") {
		// Left of a counter-clockwise loop is its inside.
		area := 0
		for i := range points {
			x1, y1 := points[i][0], points[i][1]
			x2, y2 := points[(i+1)%len(points)][0], points[(i+1)%len(points)][1]
			area += x1*y2 - x2*y1
		}
		insideIsLeft := area > 0
		if (facing == "in") == insideIsLeft {
			side = "left"
		} else {
			side = "right"
		}
	}
	gapSet := map[geoTile]bool{}
	for _, g := range gaps {
		gapSet[geoTile{X: g[0], Y: g[1]}] = true
	}
	corners := points
	if closed {
		corners = append(append([][2]int(nil), points...), points[0])
	}
	type edgeTile struct {
		tile  geoTile
		sides []string
	}
	edgeOrder := []geoTile{}
	edges := map[geoTile]*edgeTile{}
	diagOrder := []geoTile{}
	diagonals := map[geoTile]wallPiece{}
	openings = []wallPiece{}

	for i := 0; i+1 < len(corners); i++ {
		x, y := corners[i][0], corners[i][1]
		tx, ty := corners[i+1][0], corners[i+1][1]
		for x != tx || y != ty {
			sx, sy := sign(tx-x), sign(ty-y)
			open := gapSet[geoTile{X: x, Y: y}]
			if sx != 0 && sy != 0 {
				tile := geoTile{X: min(x, x+sx), Y: min(y, y+sy)}
				diagFace := 1 // NW-SE
				if sx == sy {
					diagFace = 0 // SW-NE
				}
				flip := (sx > 0) == (side == "left")
				face := diagFace
				if flip {
					face += 2
				}
				face &= 3
				if open {
					openings = append(openings, wallPiece{X: tile.X, Y: tile.Y, Type: 9, Face: face})
				} else {
					if _, seen := diagonals[tile]; !seen {
						diagOrder = append(diagOrder, tile)
					}
					diagonals[tile] = wallPiece{X: tile.X, Y: tile.Y, Type: 9, Face: face}
				}
				x += sx
				y += sy
				continue
			}
			var tile geoTile
			var edge string
			left := side == "left"
			switch {
			case sx > 0:
				if left {
					tile, edge = geoTile{X: x, Y: y}, "S"
				} else {
					tile, edge = geoTile{X: x, Y: y - 1}, "N"
				}
			case sx < 0:
				if left {
					tile, edge = geoTile{X: x - 1, Y: y - 1}, "N"
				} else {
					tile, edge = geoTile{X: x - 1, Y: y}, "S"
				}
			case sy > 0:
				if left {
					tile, edge = geoTile{X: x - 1, Y: y}, "E"
				} else {
					tile, edge = geoTile{X: x, Y: y}, "W"
				}
			default: // sy < 0
				if left {
					tile, edge = geoTile{X: x, Y: y - 1}, "W"
				} else {
					tile, edge = geoTile{X: x - 1, Y: y - 1}, "E"
				}
			}
			if open {
				openings = append(openings, wallPiece{X: tile.X, Y: tile.Y, Type: 0, Face: edgeFace[edge]})
			} else {
				et, seen := edges[tile]
				if !seen {
					et = &edgeTile{tile: tile}
					edges[tile] = et
					edgeOrder = append(edgeOrder, tile)
				}
				found := false
				for _, s := range et.sides {
					if s == edge {
						found = true
					}
				}
				if !found {
					et.sides = append(et.sides, edge)
				}
			}
			x += sx
			y += sy
		}
	}

	// Corner posts (shape 1) where a straight run turns with
	// its walls on the outside of the turn.
	posts := []wallPiece{}
	vertices := []int{}
	if closed {
		for i := range points {
			vertices = append(vertices, i)
		}
	} else {
		for i := 1; i+1 < len(points); i++ {
			vertices = append(vertices, i)
		}
	}
	for _, i := range vertices {
		vx, vy := points[i][0], points[i][1]
		px, py := points[(i-1+len(points))%len(points)][0], points[(i-1+len(points))%len(points)][1]
		nx, ny := points[(i+1)%len(points)][0], points[(i+1)%len(points)][1]
		d1x, d1y := sign(vx-px), sign(vy-py)
		d2x, d2y := sign(nx-vx), sign(ny-vy)
		// Axis-aligned runs turning by a right angle only.
		if (d1x != 0) == (d1y != 0) || (d2x != 0) == (d2y != 0) {
			continue
		}
		cross := d1x*d2y - d1y*d2x
		if cross == 0 || (cross > 0) != (side == "right") {
			continue
		}
		cx, cy := d1x-d2x, d1y-d2y
		tile := geoTile{X: vx - 1, Y: vy - 1}
		if cx > 0 {
			tile.X = vx
		}
		if cy > 0 {
			tile.Y = vy
		}
		if _, has := edges[tile]; has {
			continue
		}
		face := 0
		if cy > 0 {
			if cx > 0 {
				face = 3
			} else {
				face = 2
			}
		} else if cx > 0 {
			face = 0
		} else {
			face = 1
		}
		posts = append(posts, wallPiece{X: tile.X, Y: tile.Y, Type: 1, Face: face})
	}

	pieces = []wallPiece{}
	for _, tile := range edgeOrder {
		et := edges[tile]
		placed := false
		if len(et.sides) == 2 {
			sorted := append([]string(nil), et.sides...)
			sort.Strings(sorted)
			if face, ok := cornerFace[sorted[0]+","+sorted[1]]; ok {
				pieces = append(pieces, wallPiece{X: tile.X, Y: tile.Y, Type: 2, Face: face})
				placed = true
			}
		}
		if !placed {
			pieces = append(pieces, wallPiece{X: tile.X, Y: tile.Y, Type: 0, Face: edgeFace[et.sides[0]]})
		}
	}
	for _, tile := range diagOrder {
		pieces = append(pieces, diagonals[tile])
	}
	pieces = append(pieces, posts...)
	return pieces, openings
}

type roofPiece struct{ X, Y, Z, Type, Face int }

const (
	roofEave        = 18
	roofEaveCorner  = 19
	roofSlope       = 12
	roofSlopeCorner = 16
	roofFlat        = 17
)

// hipRoof: a hip roof over the box at (x,y) low corner: one
// ring of eaves, then one ring of slopes per plane going up
// from plane, and flat tops where the box (or the planes) run
// out.
func hipRoof(x, y, width, height, plane int) []roofPiece {
	pieces := []roofPiece{}
	x0, y0, x1, y1 := x, y, x+width-1, y+height-1
	ring := func(edge, corner, z int) {
		for tx := x0; tx <= x1; tx++ {
			for ty := y0; ty <= y1; ty++ {
				west, east := tx == x0, tx == x1
				south, north := ty == y0, ty == y1
				if !west && !east && !south && !north {
					continue
				}
				typ := edge
				var face int
				if (west || east) && (south || north) {
					typ = corner
					if south {
						if west {
							face = 1
						} else {
							face = 0
						}
					} else if west {
						face = 2
					} else {
						face = 3
					}
				} else {
					switch {
					case south:
						face = 1
					case north:
						face = 3
					case west:
						face = 2
					default:
						face = 0
					}
				}
				pieces = append(pieces, roofPiece{X: tx, Y: ty, Z: z, Type: typ, Face: face})
			}
		}
	}
	shrink := func() { x0++; y0++; x1--; y1-- }
	if x1-x0 >= 2 && y1-y0 >= 2 {
		ring(roofEave, roofEaveCorner, plane)
		shrink()
	}
	for x0 <= x1 && y0 <= y1 {
		w1, h1 := x1-x0+1, y1-y0+1
		if w1 == 1 || h1 == 1 || plane > 3 {
			z := min(plane, 3)
			for tx := x0; tx <= x1; tx++ {
				for ty := y0; ty <= y1; ty++ {
					pieces = append(pieces, roofPiece{X: tx, Y: ty, Z: z, Type: roofFlat, Face: 0})
				}
			}
			break
		}
		ring(roofSlope, roofSlopeCorner, plane)
		shrink()
		// The flat tops of a ring that leaves one tile across
		// sit on that ring's plane.
		if x0 <= x1 && y0 <= y1 && (x1-x0 == 0 || y1-y0 == 0) {
			continue
		}
		plane++
	}
	return pieces
}

type levelTile struct{ X, Y, Height int }

type levelPlanResult struct {
	Level   *int
	Tiles   []levelTile
	Spread  int
	Unknown int
	Moved   int
}

// levelPlan: heights that level a building's footprint
// (x0,y0)-(x1,y1) — plus the row beyond its north and east
// walls — and blend it into the ground over blend rings. The
// level is the median stored height; heightAt nil means the
// client makes its own (set inside, left alone in the blend);
// keep protects a neighbour's ground.
func levelPlan(heightAt func(x, y int) *int, x0, y0, x1, y1, blend int, keep func(x, y int) bool) levelPlanResult {
	blend = max(0, blend)
	cx0, cy0, cx1, cy1 := x0, y0, x1+1, y1+1
	known := []int{}
	unknown := 0
	for x := cx0; x <= cx1; x++ {
		for y := cy0; y <= cy1; y++ {
			if h := heightAt(x, y); h == nil {
				unknown++
			} else {
				known = append(known, *h)
			}
		}
	}
	if len(known) == 0 {
		return levelPlanResult{Level: nil, Tiles: []levelTile{}, Spread: 0, Unknown: unknown, Moved: 0}
	}
	sorted := append([]int(nil), known...)
	sort.Ints(sorted)
	level := sorted[len(sorted)/2]
	spread := sorted[len(sorted)-1] - sorted[0]
	tiles := []levelTile{}
	moved := 0
	for x := cx0 - blend; x <= cx1+blend; x++ {
		for y := cy0 - blend; y <= cy1+blend; y++ {
			ring := max(cx0-x, x-cx1, cy0-y, y-cy1, 0)
			height := heightAt(x, y)
			var target int
			if ring == 0 {
				target = level
			} else if height == nil {
				continue
			} else if keep != nil && keep(x, y) {
				continue
			} else {
				target = jsRound(float64(level) + float64(*height-level)*(float64(ring)/float64(blend+1)))
			}
			if height == nil || target != *height {
				moved++
			}
			tiles = append(tiles, levelTile{X: x, Y: y, Height: target})
		}
	}
	return levelPlanResult{Level: &level, Tiles: tiles, Spread: spread, Unknown: unknown, Moved: moved}
}

type furnishRoom struct {
	X0, Y0, X1, Y1 int
	Door           string
	DoorX, DoorY   int
	Ladder         *int
}

type furnishItem struct {
	ID      int
	Place   string
	Chairs  []int
	Size    [2]int
	HasSize bool
}

type furnishPlaced struct {
	ID, X, Y, Face int
	Role           string
}

type furnishSkipped struct {
	ID   int
	Role string
}

var awayFromWall = map[string]int{"south": 2, "west": 3, "north": 1, "east": 0}

// furnishPlan: where furniture goes in a room. A corridor from
// the door straight across stays free; the ladder stands at
// its far end. Then items in order: wall items along the
// walls turned away from them, corner items in free corners,
// a centre table in the middle of the larger free side with
// chairs either side. Items that do not fit are skipped.
func furnishPlan(room furnishRoom, items []furnishItem) (placed []furnishPlaced, skipped []furnishSkipped) {
	x0, y0, x1, y1 := room.X0, room.Y0, room.X1, room.Y1
	taken := map[geoTile]bool{}
	inside := func(x, y int) bool { return x >= x0 && x <= x1 && y >= y0 && y <= y1 }
	free := func(x, y int) bool { return inside(x, y) && !taken[geoTile{X: x, Y: y}] }
	vertical := room.Door == "south" || room.Door == "north"
	if vertical {
		for y := y0; y <= y1; y++ {
			taken[geoTile{X: room.DoorX, Y: y}] = true
		}
	} else {
		for x := x0; x <= x1; x++ {
			taken[geoTile{X: x, Y: room.DoorY}] = true
		}
	}
	placed = []furnishPlaced{}
	skipped = []furnishSkipped{}

	if room.Ladder != nil {
		far, known := map[string][2]int{
			"south": {room.DoorX, y1},
			"north": {room.DoorX, y0},
			"west":  {x1, room.DoorY},
			"east":  {x0, room.DoorY},
		}[room.Door]
		done := false
		if known {
			var spots [][2]int
			if vertical {
				spots = [][2]int{{far[0] - 1, far[1]}, {far[0] + 1, far[1]}}
			} else {
				spots = [][2]int{{far[0], far[1] - 1}, {far[0], far[1] + 1}}
			}
			for _, spot := range spots {
				if !free(spot[0], spot[1]) {
					continue
				}
				taken[geoTile{X: spot[0], Y: spot[1]}] = true
				face := 2
				switch {
				case spot[0] < far[0]:
					face = 1
				case spot[0] > far[0]:
					face = 3
				case spot[1] < far[1]:
					face = 0
				}
				placed = append(placed, furnishPlaced{ID: *room.Ladder, X: spot[0], Y: spot[1], Face: face, Role: "ladder"})
				done = true
				break
			}
		}
		if !done {
			skipped = append(skipped, furnishSkipped{ID: *room.Ladder, Role: "ladder"})
		}
	}

	type slot struct {
		x, y int
		side string
	}
	slots := []slot{}
	for x := x0; x <= x1; x++ {
		slots = append(slots, slot{x, y1, "north"})
	}
	for y := y1; y >= y0; y-- {
		slots = append(slots, slot{x1, y, "east"})
	}
	for x := x1; x >= x0; x-- {
		slots = append(slots, slot{x, y0, "south"})
	}
	for y := y0; y <= y1; y++ {
		slots = append(slots, slot{x0, y, "west"})
	}
	corners := [][2]int{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}}
	cornerOf := func(x, y int) bool {
		for _, c := range corners {
			if c[0] == x && c[1] == y {
				return true
			}
		}
		return false
	}

	for _, item := range items {
		w, h := 1, 1
		if item.HasSize {
			w, h = item.Size[0], item.Size[1]
		}
		switch item.Place {
		case "wall":
			done := false
			for _, s := range slots {
				face := awayFromWall[s.side]
				fw, fh := footprint(10, face, w, h)
				lowX, lowY := s.x, s.y
				if s.side == "east" {
					lowX = s.x - fw + 1
				}
				if s.side == "north" {
					lowY = s.y - fh + 1
				}
				fits := true
				for dx := 0; dx < fw && fits; dx++ {
					for dy := 0; dy < fh; dy++ {
						if !free(lowX+dx, lowY+dy) || cornerOf(lowX+dx, lowY+dy) {
							fits = false
							break
						}
					}
				}
				if !fits {
					continue
				}
				for dx := 0; dx < fw; dx++ {
					for dy := 0; dy < fh; dy++ {
						taken[geoTile{X: lowX + dx, Y: lowY + dy}] = true
					}
				}
				placed = append(placed, furnishPlaced{ID: item.ID, X: lowX, Y: lowY, Face: face, Role: "wall"})
				done = true
				break
			}
			if !done {
				skipped = append(skipped, furnishSkipped{ID: item.ID, Role: "wall"})
			}
		case "corner":
			done := false
			for _, c := range corners {
				if free(c[0], c[1]) {
					taken[geoTile{X: c[0], Y: c[1]}] = true
					placed = append(placed, furnishPlaced{ID: item.ID, X: c[0], Y: c[1], Face: 0, Role: "corner"})
					done = true
					break
				}
			}
			if !done {
				skipped = append(skipped, furnishSkipped{ID: item.ID, Role: "corner"})
			}
		case "centre":
			var sideA, sideB [2]int
			if vertical {
				sideA = [2]int{x0, room.DoorX - 1}
				sideB = [2]int{room.DoorX + 1, x1}
			} else {
				sideA = [2]int{y0, room.DoorY - 1}
				sideB = [2]int{room.DoorY + 1, y1}
			}
			lo, hi := sideA[0], sideA[1]
			if sideB[1]-sideB[0] > sideA[1]-sideA[0] {
				lo, hi = sideB[0], sideB[1]
			}
			edge := y0
			if vertical {
				edge = x0
			}
			var mid int
			if lo == edge {
				mid = int(math.Ceil(float64(lo+hi) / 2))
			} else {
				mid = int(math.Floor(float64(lo+hi) / 2))
			}
			var tx, ty int
			if vertical {
				tx, ty = mid, int(math.Floor(float64(y0+y1)/2))
			} else {
				tx, ty = int(math.Floor(float64(x0+x1)/2)), mid
			}
			if !free(tx, ty) {
				skipped = append(skipped, furnishSkipped{ID: item.ID, Role: "centre"})
				continue
			}
			taken[geoTile{X: tx, Y: ty}] = true
			placed = append(placed, furnishPlaced{ID: item.ID, X: tx, Y: ty, Face: 0, Role: "centre"})
			for _, chair := range item.Chairs {
				var seats [][3]int
				if vertical {
					seats = [][3]int{{tx, ty - 1, 1}, {tx, ty + 1, 3}}
				} else {
					seats = [][3]int{{tx - 1, ty, 0}, {tx + 1, ty, 2}}
				}
				for _, seat := range seats {
					if free(seat[0], seat[1]) {
						taken[geoTile{X: seat[0], Y: seat[1]}] = true
						placed = append(placed, furnishPlaced{ID: chair, X: seat[0], Y: seat[1], Face: seat[2], Role: "chair"})
						break
					}
				}
			}
		}
	}
	return placed, skipped
}

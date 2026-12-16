package agentmcp

// EditStyles tools: capture_style, list_styles, build_wall
// (EditStyles.AgentMcp.js). A style is the wall pieces one real
// building uses, by role; build_wall and the generators draw
// new structures in that look. Styles persist in the styles
// file (AGENT_MCP_STYLES_FILE); the six seed styles from
// editdata.go merge under the file (file wins per name), so the
// first capture persists the seeds too.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var editNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`)

var styleRoles = []string{"wall", "corner", "post", "diagonal", "door", "gate", "floor", "roof", "window"}

const maxWallPieces = 4000

// editStyle marshals in TS field order with nulls for nil
// roles. A seed style whose source entry lacks roof/window
// keys reads as nil and writes back as null; TS consumers
// treat absent and null alike.
type editStyle struct {
	About    string         `json:"about"`
	Source   styleSource    `json:"source"`
	Wall     int            `json:"wall"`
	Corner   *int           `json:"corner"`
	Post     *int           `json:"post"`
	Diagonal *int           `json:"diagonal"`
	Door     *int           `json:"door"`
	Gate     *int           `json:"gate"`
	Floor    *int           `json:"floor"`
	Roof     *int           `json:"roof"`
	Window   *int           `json:"window"`
	Variants []styleVariant `json:"variants"`
}

type styleSource struct {
	X     int `json:"x"`
	Y     int `json:"y"`
	X2    int `json:"x2"`
	Y2    int `json:"y2"`
	Plane int `json:"plane"`
}

type styleVariant struct {
	ID    int `json:"id"`
	Count int `json:"count"`
}

// readStyles returns the seed styles merged under the runtime
// styles file (file wins per name). A missing file reads as
// the seeds alone.
func readStyles() (map[string]*editStyle, error) {
	styles := seedStyles()
	data, err := os.ReadFile(stylesFile())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return styles, nil
		}
		return nil, err
	}
	var fromFile map[string]*editStyle
	if err := json.Unmarshal(data, &fromFile); err != nil {
		return nil, err
	}
	for name, style := range fromFile {
		if style == nil {
			style = &editStyle{}
		}
		if style.Variants == nil {
			style.Variants = []styleVariant{}
		}
		styles[name] = style
	}
	return styles, nil
}

// writeStyles writes the TS format: sorted keys, one compact
// style per line; the empty set writes "{}\n".
func writeStyles(styles map[string]*editStyle) error {
	names := make([]string, 0, len(styles))
	for name := range styles {
		names = append(names, name)
	}
	sort.Strings(names)
	var body string
	if len(names) == 0 {
		body = "{}\n"
	} else {
		lines := make([]string, 0, len(names))
		for _, name := range names {
			key, _ := json.Marshal(name)
			value, err := json.Marshal(styles[name])
			if err != nil {
				return err
			}
			lines = append(lines, fmt.Sprintf("  %s: %s", key, value))
		}
		body = "{\n" + strings.Join(lines, ",\n") + "\n}\n"
	}
	file := stylesFile()
	if dir := filepath.Dir(file); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(file, []byte(body), 0o644)
}

func styleNamed(name string) (*editStyle, error) {
	styles, err := readStyles()
	if err != nil {
		return nil, err
	}
	style, ok := styles[name]
	if !ok || style == nil {
		return nil, fmt.Errorf("No style %q; list_styles shows what exists", name)
	}
	return style, nil
}

// tallyMap counts ids in insertion order; mostCommon breaks
// count ties toward the earliest inserted id (JS Map order
// under a stable sort).
type tallyMap struct {
	counts map[int]int
	order  []int
}

func newTallyMap() *tallyMap { return &tallyMap{counts: map[int]int{}} }

func (t *tallyMap) add(id int) {
	if _, ok := t.counts[id]; !ok {
		t.order = append(t.order, id)
	}
	t.counts[id]++
}

func (t *tallyMap) mostCommon() *int {
	if len(t.order) == 0 {
		return nil
	}
	best := t.order[0]
	for _, id := range t.order[1:] {
		if t.counts[id] > t.counts[best] {
			best = id
		}
	}
	return &best
}

// variants returns the tallied ids except exclude, sorted by
// count descending (insertion order breaks ties), capped.
func (t *tallyMap) variants(exclude, cap int) []styleVariant {
	out := []styleVariant{}
	for _, id := range t.order {
		if id != exclude {
			out = append(out, styleVariant{ID: id, Count: t.counts[id]})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	if len(out) > cap {
		out = out[:cap]
	}
	return out
}

func roleOverride(roles map[string]int, role string, tally *tallyMap) *int {
	if v, ok := roles[role]; ok {
		return &v
	}
	return tally.mostCommon()
}

// planWall lays a wall in style along points: wallPath pieces
// keyed by tile+type (a later piece on the same key replaces
// the earlier in place), towers stamped over the run, then the
// style's gate/door hung in each type-0 opening. Shared with
// the generators.
func planWall(style *editStyle, points [][2]int, closed bool, gates [][2]int, towerEvery, towerSize, z int, side, facing string) (placements []placement, openings []wallPiece) {
	pieces, openings := wallPath(points, closed, gates, side, facing)
	type tilePiece struct {
		id, x, y, typ, face int
	}
	order := []string{}
	byTile := map[string]tilePiece{}
	set := func(p wallPiece, id int) {
		key := fmt.Sprintf("%d,%d,%d", p.X, p.Y, p.Type)
		if _, ok := byTile[key]; !ok {
			order = append(order, key)
		}
		byTile[key] = tilePiece{id: id, x: p.X, y: p.Y, typ: p.Type, face: p.Face}
	}
	del := func(key string) {
		if _, ok := byTile[key]; !ok {
			return
		}
		delete(byTile, key)
		for i, k := range order {
			if k == key {
				order = append(order[:i], order[i+1:]...)
				break
			}
		}
	}
	pieceID := func(typ int) int {
		switch typ {
		case 2:
			if style.Corner != nil {
				return *style.Corner
			}
		case 9:
			if style.Diagonal != nil {
				return *style.Diagonal
			}
		}
		return style.Wall
	}
	for _, p := range pieces {
		set(p, pieceID(p.Type))
	}
	// Towers: a square of wall round every towerEvery-th corner
	// along the path, replacing the run inside it.
	if towerEvery > 0 && len(points) > 0 {
		corners := points
		if closed && len(points) > 2 {
			corners = append(append([][2]int{}, points...), points[0])
		}
		along := [][2]int{}
		sign := func(v int) int {
			switch {
			case v > 0:
				return 1
			case v < 0:
				return -1
			}
			return 0
		}
		for i := 0; i+1 < len(corners); i++ {
			x, y := corners[i][0], corners[i][1]
			tx, ty := corners[i+1][0], corners[i+1][1]
			for x != tx || y != ty {
				along = append(along, [2]int{x, y})
				x += sign(tx - x)
				y += sign(ty - y)
			}
		}
		if !closed {
			along = append(along, corners[len(corners)-1])
		}
		half := towerSize / 2
		for i := 0; i < len(along); i += towerEvery {
			cx, cy := along[i][0], along[i][1]
			x0, y0 := cx-half, cy-half
			for _, key := range append([]string{}, order...) {
				p := byTile[key]
				if p.x >= x0 && p.x < x0+towerSize && p.y >= y0 && p.y < y0+towerSize {
					del(key)
				}
			}
			square := [][2]int{{x0, y0}, {x0 + towerSize, y0}, {x0 + towerSize, y0 + towerSize}, {x0, y0 + towerSize}}
			sqPieces, _ := wallPath(square, true, nil, side, facing)
			for _, p := range sqPieces {
				id := style.Wall
				if p.Type == 2 && style.Corner != nil {
					id = *style.Corner
				}
				set(p, id)
			}
		}
	}
	placements = []placement{}
	for _, key := range order {
		p := byTile[key]
		placements = append(placements, placement{ID: p.id, X: p.x, Y: p.y, Z: z, Type: p.typ, Face: p.face})
	}
	hang := style.Gate
	if hang == nil {
		hang = style.Door
	}
	if hang != nil {
		for _, o := range openings {
			if o.Type == 0 {
				placements = append(placements, placement{ID: *hang, X: o.X, Y: o.Y, Z: z, Type: 0, Face: o.Face})
			}
		}
	}
	return placements, openings
}

// tilePoints is a JSON array of [x, y] pairs.
type tilePoints [][2]int

func (t *tilePoints) UnmarshalJSON(raw []byte) error {
	var pairs [][]int
	if err := json.Unmarshal(raw, &pairs); err != nil {
		return err
	}
	out := make([][2]int, 0, len(pairs))
	for _, p := range pairs {
		if len(p) != 2 {
			return fmt.Errorf("each point must be [x, y]")
		}
		out = append(out, [2]int{p[0], p[1]})
	}
	*t = out
	return nil
}

func pointsSchema(desc string, min, max int) map[string]any {
	m := map[string]any{
		"type":     "array",
		"items":    map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "minItems": 2, "maxItems": 2},
		"maxItems": max,
	}
	if min > 0 {
		m["minItems"] = min
	}
	if desc != "" {
		m["description"] = desc
	}
	return m
}

// captureSizeWarnings reports the wall's measured size
// and warns about pieces that stand side by side with
// it but are much taller or shorter — usually the
// capture picked a neighbour's piece (capture_style).
func captureSizeWarnings(style *editStyle) (any, []string) {
	sizeWarnings := []string{}
	size, ok := rt.seams.LocSizes.SizeOf(style.Wall, 0)
	if !ok {
		return nil, sizeWarnings
	}
	for _, role := range []struct {
		name  string
		shape int
		id    *int
	}{
		{"corner", 2, style.Corner},
		{"post", 3, style.Post},
		{"diagonal", 9, style.Diagonal},
		{"door", 0, style.Door},
		{"gate", 0, style.Gate},
	} {
		if role.id == nil {
			continue
		}
		roleSize, ok := rt.seams.LocSizes.SizeOf(*role.id, role.shape)
		if !ok {
			continue
		}
		diff := roleSize.Height - size.Height
		if diff < 0 {
			diff = -diff
		}
		if diff > 48 {
			sizeWarnings = append(sizeWarnings, fmt.Sprintf("%s %d is %d tall, the wall %d", role.name, *role.id, roleSize.Height, size.Height))
		}
	}
	return size, sizeWarnings
}

func registerEditStyleTools(s *Server) {
	tool(s, "capture_style",
		"Read a building's wall pieces by role into a style for build_wall and the generators: wall (shape 0), corner (shape 2, falls back to wall), post (shape 3), diagonal (shape 9), door and gate (interactive shape-0 locs named Door/Gate), floor (most common overlay), roof (most common roof piece, any plane), window (most common wall decoration, shape 4: usually the window frames). Most common piece wins each role; pass roles to override a guess. Other shape-0 pieces come back as variants (windows, decorated walls) to assign by hand after a screenshot.",
		schemaObject(map[string]any{
			"name":  schemaString("Style name: lowercase letters, digits, - or _"),
			"x1":    schemaInt("Rectangle corner x", nil, nil),
			"y1":    schemaInt("Rectangle corner y", nil, nil),
			"x2":    schemaInt("Opposite corner x", nil, nil),
			"y2":    schemaInt("Opposite corner y", nil, nil),
			"plane": schemaInt("Plane (default 0)", intPtr(0), intPtr(3)),
			"roles": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "integer", "minimum": 0}, "description": "Role -> id overrides, e.g. {\"wall\": 24175}"},
			"about": schemaString("One line on what this is (max 200 characters)"),
		}, "name", "x1", "y1", "x2", "y2"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Name  string         `json:"name"`
				X1    int            `json:"x1"`
				Y1    int            `json:"y1"`
				X2    int            `json:"x2"`
				Y2    int            `json:"y2"`
				Plane *int           `json:"plane"`
				Roles map[string]int `json:"roles"`
				About *string        `json:"about"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			plane := intOr(args.Plane, 0)
			if plane < 0 || plane > 3 {
				return nil, fmt.Errorf("invalid arguments: plane must be 0-3")
			}
			if args.About != nil && len(*args.About) > 200 {
				return nil, fmt.Errorf("invalid arguments: about must be at most 200 characters")
			}
			return valueOnTick(func() (any, error) {
				if !editNameRe.MatchString(args.Name) {
					return nil, fmt.Errorf("Style name %q must be lowercase letters, digits, - or _", args.Name)
				}
				roles := args.Roles
				if roles == nil {
					roles = map[string]int{}
				}
				roleNames := make([]string, 0, len(roles))
				for role := range roles {
					roleNames = append(roleNames, role)
				}
				sort.Strings(roleNames)
				for _, role := range roleNames {
					id := roles[role]
					known := false
					for _, r := range styleRoles {
						if r == role {
							known = true
							break
						}
					}
					if !known {
						return nil, fmt.Errorf("Unknown role %q; roles: %s", role, strings.Join(styleRoles, ", "))
					}
					if id < 0 {
						return nil, fmt.Errorf("invalid arguments: role %q must be >= 0", role)
					}
				}
				minX, maxX := args.X1, args.X2
				if minX > maxX {
					minX, maxX = maxX, minX
				}
				minY, maxY := args.Y1, args.Y2
				if minY > maxY {
					minY, maxY = maxY, minY
				}
				if (maxX-minX+1)*(maxY-minY+1) > 4096 {
					return nil, fmt.Errorf("Rectangle covers more than 4096 tiles")
				}
				byShape := map[int]*tallyMap{0: newTallyMap(), 2: newTallyMap(), 3: newTallyMap(), 4: newTallyMap(), 9: newTallyMap()}
				doors := newTallyMap()
				gates := newTallyMap()
				for _, obj := range objectsIn(minX, minY, maxX, maxY, []int{plane}) {
					id, typ := obj.ID(), obj.Type()
					tally, ok := byShape[typ]
					if !ok {
						continue
					}
					interactive := objInteractive(id)
					label := strings.ToLower(objName(id))
					switch {
					case typ == 0 && interactive && strings.Contains(label, "door"):
						doors.add(id)
					case typ == 0 && interactive && strings.Contains(label, "gate"):
						gates.add(id)
					case !interactive:
						tally.add(id)
					}
				}
				// Roofs sit on the planes above the walls, so
				// look at every plane for them.
				roofs := newTallyMap()
				for _, obj := range objectsIn(minX, minY, maxX, maxY, []int{0, 1, 2, 3}) {
					if obj.Type() >= 12 && obj.Type() <= 21 {
						roofs.add(obj.ID())
					}
				}
				floors := newTallyMap()
				for x := minX; x <= maxX; x++ {
					for y := minY; y <= maxY; y++ {
						tile, err := tileAt(x, y, plane)
						if err != nil {
							return nil, err
						}
						if tile.Overlay != nil {
							floors.add(tile.Overlay.ID)
						}
					}
				}
				var wall int
				if v, ok := roles["wall"]; ok {
					wall = v
				} else if mc := byShape[0].mostCommon(); mc != nil {
					wall = *mc
				} else {
					return nil, fmt.Errorf("No straight wall pieces (shape 0) in that rectangle; pick one round a building")
				}
				corner := roleOverride(roles, "corner", byShape[2])
				if corner == nil {
					corner = &wall
				}
				about := ""
				if args.About != nil {
					about = *args.About
				}
				style := &editStyle{
					About:    about,
					Source:   styleSource{X: minX, Y: minY, X2: maxX, Y2: maxY, Plane: plane},
					Wall:     wall,
					Corner:   corner,
					Post:     roleOverride(roles, "post", byShape[3]),
					Diagonal: roleOverride(roles, "diagonal", byShape[9]),
					Door:     roleOverride(roles, "door", doors),
					Gate:     roleOverride(roles, "gate", gates),
					Floor:    roleOverride(roles, "floor", floors),
					Roof:     roleOverride(roles, "roof", roofs),
					Window:   roleOverride(roles, "window", byShape[4]),
					Variants: byShape[0].variants(wall, 8),
				}
				styles, err := readStyles()
				if err != nil {
					return nil, err
				}
				styles[args.Name] = style
				if err := writeStyles(styles); err != nil {
					return nil, err
				}
				wallSize, sizeWarnings := captureSizeWarnings(style)
				return map[string]any{
					"name":         args.Name,
					"about":        style.About,
					"source":       style.Source,
					"wall":         style.Wall,
					"corner":       style.Corner,
					"post":         style.Post,
					"diagonal":     style.Diagonal,
					"door":         style.Door,
					"gate":         style.Gate,
					"floor":        style.Floor,
					"roof":         style.Roof,
					"window":       style.Window,
					"variants":     style.Variants,
					"wallSize":     wallSize,
					"sizeWarnings": sizeWarnings,
				}, nil
			})
		})

	tool(s, "list_styles",
		"Styles captured with capture_style: the piece used for each role, and the variants seen.",
		schemaObject(map[string]any{}),
		func(raw json.RawMessage) (any, error) {
			return valueOnTick(func() (any, error) {
				styles, err := readStyles()
				if err != nil {
					return nil, err
				}
				out := map[string]any{}
				for name, style := range styles {
					out[name] = style
				}
				return map[string]any{"count": len(styles), "styles": out}, nil
			})
		})

	tool(s, "build_wall",
		"Build a wall in a captured style along a path of tile corners ([[x, y], ...]; corner x, y is the south-west corner of tile x, y). Straight runs become wall pieces on tile edges, 45-degree runs diagonal pieces, and closed:true joins the last corner to the first (an enclosure). Many walls only have a finished face on one side: facing 'out' (default) or 'in' picks it for an enclosure, side 'left'/'right' of the walking direction for an open wall; a black wall in a screenshot is the back face, so flip it. gates are corners whose next edge stays open, with the style's gate or door hung in it (gateDoors:false leaves it open). towerEvery puts a towerSize x towerSize square of wall round every n-th corner. Live and persisted like place_objects; dryRun reports without placing.",
		schemaObject(map[string]any{
			"style":      schemaString("Style name from list_styles"),
			"points":     pointsSchema("Tile corners along the wall", 2, 200),
			"closed":     schemaBool("Join the last corner to the first (default false)"),
			"gates":      pointsSchema("Corners whose next edge stays open", 0, 50),
			"gateDoors":  schemaBool("Hang the style's gate or door in each gateway (default true)"),
			"towerEvery": schemaInt("Tower every n-th corner (default 0)", intPtr(0), intPtr(200)),
			"towerSize":  schemaInt("Tower square size (default 2)", intPtr(2), intPtr(6)),
			"facing":     schemaEnum("Closed walls: finished face outward or inward (default out)", "out", "in"),
			"side":       schemaEnum("Open walls: finished face on this side of the walking direction (default left)", "left", "right"),
			"z":          schemaInt("Plane (default 0)", intPtr(0), intPtr(3)),
			"dryRun":     schemaBool("Report without placing (default false)"),
		}, "style", "points"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Style      string     `json:"style"`
				Points     tilePoints `json:"points"`
				Closed     *bool      `json:"closed"`
				Gates      tilePoints `json:"gates"`
				GateDoors  *bool      `json:"gateDoors"`
				TowerEvery *int       `json:"towerEvery"`
				TowerSize  *int       `json:"towerSize"`
				Facing     string     `json:"facing"`
				Side       string     `json:"side"`
				Z          *int       `json:"z"`
				DryRun     *bool      `json:"dryRun"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			if len(args.Points) < 2 || len(args.Points) > 200 {
				return nil, fmt.Errorf("invalid arguments: points must have 2-200 entries")
			}
			if len(args.Gates) > 50 {
				return nil, fmt.Errorf("invalid arguments: gates must have at most 50 entries")
			}
			towerEvery := intOr(args.TowerEvery, 0)
			towerSize := intOr(args.TowerSize, 2)
			z := intOr(args.Z, 0)
			if towerEvery < 0 || towerEvery > 200 {
				return nil, fmt.Errorf("invalid arguments: towerEvery must be 0-200")
			}
			if towerSize < 2 || towerSize > 6 {
				return nil, fmt.Errorf("invalid arguments: towerSize must be 2-6")
			}
			if z < 0 || z > 3 {
				return nil, fmt.Errorf("invalid arguments: z must be 0-3")
			}
			facing := args.Facing
			if facing == "" {
				facing = "out"
			}
			if facing != "out" && facing != "in" {
				return nil, fmt.Errorf("invalid arguments: facing must be \"out\" or \"in\"")
			}
			side := args.Side
			if side == "" {
				side = "left"
			}
			if side != "left" && side != "right" {
				return nil, fmt.Errorf("invalid arguments: side must be \"left\" or \"right\"")
			}
			gates := [][2]int(args.Gates)
			if gates == nil {
				gates = [][2]int{}
			}
			return valueOnTick(func() (any, error) {
				style, err := styleNamed(args.Style)
				if err != nil {
					return nil, err
				}
				planStyle := style
				if !boolOr(args.GateDoors, true) {
					cp := *style
					cp.Gate, cp.Door = nil, nil
					planStyle = &cp
				}
				placements, openings := planWall(planStyle, [][2]int(args.Points), boolOr(args.Closed, false), gates, towerEvery, towerSize, z, side, facing)
				if len(placements) > maxWallPieces {
					return nil, fmt.Errorf("%d pieces; split the wall", len(placements))
				}
				var bounds any
				if len(placements) > 0 {
					minX, minY := placements[0].X, placements[0].Y
					maxX, maxY := minX, minY
					for _, p := range placements {
						if p.X < minX {
							minX = p.X
						}
						if p.X > maxX {
							maxX = p.X
						}
						if p.Y < minY {
							minY = p.Y
						}
						if p.Y > maxY {
							maxY = p.Y
						}
					}
					bounds = map[string]any{"x1": minX, "y1": minY, "x2": maxX, "y2": maxY}
				}
				summary := map[string]any{
					"style":    args.Style,
					"pieces":   len(placements),
					"gateways": len(openings),
					"bounds":   bounds,
				}
				if boolOr(args.DryRun, false) {
					summary["dryRun"] = true
					return summary, nil
				}
				placed, err := applyPlacements(placements)
				if err != nil {
					return nil, err
				}
				for k, v := range placed {
					summary[k] = v
				}
				return summary, nil
			})
		})
}

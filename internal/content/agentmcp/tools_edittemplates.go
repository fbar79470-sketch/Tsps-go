package agentmcp

// EditTemplates tools: find_buildings, capture_template,
// list_templates, paste_template (EditTemplates.AgentMcp.js).
// A template copies a structure that already stands in the
// world into templatesDir()/<name>.json and pastes it anywhere,
// turned in quarter turns.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const keptFlags = ^3 // tile flag bits 0 (blocked) and 1 (plane link) describe the capture site, not the paste site

type templateSource struct {
	X      int   `json:"x"`
	Y      int   `json:"y"`
	Planes []int `json:"planes"`
}

type tmplObject struct {
	ID   int `json:"id"`
	DX   int `json:"dx"`
	DY   int `json:"dy"`
	Z    int `json:"z"`
	Type int `json:"type"`
	Face int `json:"face"`
}

type tmplOverlay struct {
	ID       int `json:"id"`
	Shape    int `json:"shape"`
	Rotation int `json:"rotation"`
}

type tmplTile struct {
	DX       int          `json:"dx"`
	DY       int          `json:"dy"`
	Z        int          `json:"z"`
	Overlay  *tmplOverlay `json:"overlay"`
	Underlay *int         `json:"underlay"`
	Height   *int         `json:"height"`
	Flag     *int         `json:"flag"`
}

type editTemplate struct {
	Name         string         `json:"name"`
	About        string         `json:"about"`
	Source       templateSource `json:"source"`
	Width        int            `json:"width"`
	Height       int            `json:"height"`
	OriginHeight *int           `json:"originHeight"`
	Objects      []tmplObject   `json:"objects"`
	Tiles        []tmplTile     `json:"tiles"`
}

func templateFile(name string) (string, error) {
	if !editNameRe.MatchString(name) {
		return "", fmt.Errorf("Template name %q must be lowercase letters, digits, - or _", name)
	}
	return filepath.Join(templatesDir(), name+".json"), nil
}

func parseTemplate(data []byte) (*editTemplate, error) {
	var tmpl editTemplate
	if err := json.Unmarshal(data, &tmpl); err != nil {
		return nil, err
	}
	if tmpl.Objects == nil {
		tmpl.Objects = []tmplObject{}
	}
	if tmpl.Tiles == nil {
		tmpl.Tiles = []tmplTile{}
	}
	if tmpl.Source.Planes == nil {
		tmpl.Source.Planes = []int{}
	}
	return &tmpl, nil
}

func readTemplate(name string) (*editTemplate, error) {
	file, err := templateFile(name)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("No template %q; list_templates shows what exists", name)
		}
		return nil, err
	}
	return parseTemplate(data)
}

// serializeTemplate is the TS serialize format: header fields
// inline, one object/tile entry per line, so a recapture diffs
// line by line.
func serializeTemplate(tmpl *editTemplate) (string, error) {
	marshal := func(v any) (string, error) {
		raw, err := json.Marshal(v)
		if err != nil {
			return "", err
		}
		return string(raw), nil
	}
	arrayField := func(key string, entries []string) string {
		if len(entries) == 0 {
			return fmt.Sprintf("  %q: []", key)
		}
		indented := make([]string, len(entries))
		for i, e := range entries {
			indented[i] = "    " + e
		}
		return fmt.Sprintf("  %q: [\n%s\n  ]", key, strings.Join(indented, ",\n"))
	}
	fields := []string{}
	for _, f := range []struct {
		key   string
		value any
	}{
		{"name", tmpl.Name},
		{"about", tmpl.About},
		{"source", tmpl.Source},
		{"width", tmpl.Width},
		{"height", tmpl.Height},
		{"originHeight", tmpl.OriginHeight},
	} {
		v, err := marshal(f.value)
		if err != nil {
			return "", err
		}
		fields = append(fields, fmt.Sprintf("  %q: %s", f.key, v))
	}
	objEntries := []string{}
	for _, o := range tmpl.Objects {
		v, err := marshal(o)
		if err != nil {
			return "", err
		}
		objEntries = append(objEntries, v)
	}
	fields = append(fields, arrayField("objects", objEntries))
	tileEntries := []string{}
	for _, t := range tmpl.Tiles {
		v, err := marshal(t)
		if err != nil {
			return "", err
		}
		tileEntries = append(tileEntries, v)
	}
	fields = append(fields, arrayField("tiles", tileEntries))
	return "{\n" + strings.Join(fields, ",\n") + "\n}\n", nil
}

// rectT normalizes and validates a rectangle (Slice A's
// normalizeRectEdit carries the TS rect errors).
func rectT(x1, y1, x2, y2 int) (minX, minY, maxX, maxY int, err error) {
	return normalizeRectEdit(x1, y1, x2, y2)
}

func objLabel(id int) string {
	name := objName(id)
	if name == "" {
		name = "?"
	}
	return fmt.Sprintf("%s (%d)", name, id)
}

type pastePlan struct {
	placements         []placement
	edits              []terrainEdit
	skippedInteractive []map[string]any
	bounds             map[string]any
}

// planPaste turns a template into placements and terrain edits
// at (x, y): rotation in quarter turns clockwise, interactive
// locs left out unless kept (a copied ladder or door keeps
// handlers written for the place it was captured from).
func planPaste(tmpl *editTemplate, x, y, plane, rotation int, interactive, terrainMode string, baseHeight *int) (*pastePlan, error) {
	if rotation%90 != 0 {
		return nil, fmt.Errorf("Rotation %d must be a multiple of 90", rotation)
	}
	turns := (((rotation / 90) % 4) + 4) % 4
	plan := &pastePlan{placements: []placement{}, edits: []terrainEdit{}}
	skippedOrder := []string{}
	skippedCounts := map[string]int{}
	for _, obj := range tmpl.Objects {
		if interactive == "skip" && objInteractive(obj.ID) {
			label := objLabel(obj.ID)
			if _, ok := skippedCounts[label]; !ok {
				skippedOrder = append(skippedOrder, label)
			}
			skippedCounts[label]++
			continue
		}
		sizeX, sizeY := objSizeXY(obj.ID)
		turned := rotateLoc(locAt{DX: obj.DX, DY: obj.DY, Z: obj.Z, Type: obj.Type, Face: obj.Face}, turns, tmpl.Width, tmpl.Height, sizeX, sizeY)
		level := obj.Z + plane
		if level > 3 {
			continue
		}
		plan.placements = append(plan.placements, placement{
			ID: obj.ID, X: x + turned.DX, Y: y + turned.DY, Z: level, Type: obj.Type, Face: turned.Face,
		})
	}
	if terrainMode != "none" {
		shift := 0
		if terrainMode == "all" && baseHeight != nil && tmpl.OriginHeight != nil {
			shift = *baseHeight - *tmpl.OriginHeight
		}
		for _, tile := range tmpl.Tiles {
			dx, dy := rotateOffset(tile.DX, tile.DY, turns, tmpl.Width, tmpl.Height)
			at := terrainEdit{TileX: x + dx, TileY: y + dy, Plane: tile.Z + plane}
			if at.Plane > 3 {
				continue
			}
			if tile.Overlay != nil {
				e := at
				e.Kind = "terrain"
				e.LocID = tile.Overlay.ID
				e.Shape = tile.Overlay.Shape
				e.Rotation = (tile.Overlay.Rotation + turns) & 3
				plan.edits = append(plan.edits, e)
			}
			flag := 0
			if tile.Flag != nil {
				flag = *tile.Flag
			}
			flag &= keptFlags
			if flag > 0 {
				e := at
				e.Kind = "flag"
				e.LocID = flag
				plan.edits = append(plan.edits, e)
			}
			// On an upper plane a stored height is the gap
			// above the plane below: it belongs to the
			// building, so it always comes along.
			if terrainMode != "all" && tile.Z > 0 && tile.Height != nil {
				e := at
				e.Kind = "height"
				e.LocID = *tile.Height
				plan.edits = append(plan.edits, e)
			}
			if terrainMode == "all" {
				if tile.Underlay != nil {
					e := at
					e.Kind = "underlay"
					e.LocID = *tile.Underlay
					plan.edits = append(plan.edits, e)
				}
				if tile.Height != nil {
					h := *tile.Height + shift
					if h < 0 {
						h = 0
					}
					if h > 255 {
						h = 255
					}
					e := at
					e.Kind = "height"
					e.LocID = h
					plan.edits = append(plan.edits, e)
				}
			}
		}
	}
	turnedW, turnedH := tmpl.Width, tmpl.Height
	if turns%2 == 1 {
		turnedW, turnedH = tmpl.Height, tmpl.Width
	}
	plan.bounds = map[string]any{"x1": x, "y1": y, "x2": x + turnedW - 1, "y2": y + turnedH - 1}
	plan.skippedInteractive = []map[string]any{}
	for _, label := range skippedOrder {
		plan.skippedInteractive = append(plan.skippedInteractive, map[string]any{"loc": label, "count": skippedCounts[label]})
	}
	return plan, nil
}

// regionsSummary maps an applyTerrainEdits result's regions to
// the {regionId, terrainBytes} pairs the paste/generator
// results carry.
func regionsSummary(result map[string]any) []map[string]any {
	out := []map[string]any{}
	if result == nil {
		return out
	}
	raw, ok := result["regions"]
	if !ok || raw == nil {
		return out
	}
	// Normalize through JSON so any region representation
	// (maps or structs) reads the same.
	data, err := json.Marshal(raw)
	if err != nil {
		return out
	}
	var entries []map[string]any
	if err := json.Unmarshal(data, &entries); err != nil {
		return out
	}
	for _, e := range entries {
		entry := map[string]any{}
		for k, v := range e {
			switch strings.ToLower(k) {
			case "regionid":
				entry["regionId"] = v
			case "terrainbytes":
				entry["terrainBytes"] = v
			}
		}
		out = append(out, entry)
	}
	return out
}

func registerEditTemplateTools(s *Server) {
	tool(s, "find_buildings",
		"Find roofed buildings in an area: connected tiles with roof pieces (shapes 12-21, any plane), each reported as its roof outline and that outline grown by one tile, the rectangle to pass to capture_template (walls often sit on the tile just outside the roof, and a building can share a wall with its neighbour or a city wall, which the margin then pulls in). Largest area 256x256.",
		schemaObject(map[string]any{
			"x1": schemaInt("Area corner x", nil, nil),
			"y1": schemaInt("Area corner y", nil, nil),
			"x2": schemaInt("Opposite corner x", nil, nil),
			"y2": schemaInt("Opposite corner y", nil, nil),
		}, "x1", "y1", "x2", "y2"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				X1 int `json:"x1"`
				Y1 int `json:"y1"`
				X2 int `json:"x2"`
				Y2 int `json:"y2"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				minX, maxX := args.X1, args.X2
				if minX > maxX {
					minX, maxX = maxX, minX
				}
				minY, maxY := args.Y1, args.Y2
				if minY > maxY {
					minY, maxY = maxY, minY
				}
				if _, _, _, _, err := rectT(minX, minY, minX, minY); err != nil {
					return nil, err
				}
				if _, _, _, _, err := rectT(maxX, maxY, maxX, maxY); err != nil {
					return nil, err
				}
				if maxX-minX >= 256 || maxY-minY >= 256 {
					return nil, fmt.Errorf("Area is larger than 256x256")
				}
				roofOrder := []string{}
				roofs := map[string][2]int{}
				for _, obj := range objectsIn(minX, minY, maxX, maxY, []int{0, 1, 2, 3}) {
					if obj.Type() < 12 || obj.Type() > 21 {
						continue
					}
					loc := obj.Location()
					key := fmt.Sprintf("%d,%d", loc.X, loc.Y)
					if _, ok := roofs[key]; !ok {
						roofs[key] = [2]int{loc.X, loc.Y}
						roofOrder = append(roofOrder, key)
					}
				}
				type building struct {
					entry map[string]any
					area  int
				}
				buildings := []building{}
				seen := map[string]bool{}
				for _, start := range roofOrder {
					if seen[start] {
						continue
					}
					seen[start] = true
					stack := []string{start}
					cMinX, cMinY := roofs[start][0], roofs[start][1]
					cMaxX, cMaxY := cMinX, cMinY
					tiles := 0
					for len(stack) > 0 {
						cur := stack[len(stack)-1]
						stack = stack[:len(stack)-1]
						cx, cy := roofs[cur][0], roofs[cur][1]
						tiles++
						if cx < cMinX {
							cMinX = cx
						}
						if cx > cMaxX {
							cMaxX = cx
						}
						if cy < cMinY {
							cMinY = cy
						}
						if cy > cMaxY {
							cMaxY = cy
						}
						for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
							next := fmt.Sprintf("%d,%d", cx+d[0], cy+d[1])
							if _, ok := roofs[next]; ok && !seen[next] {
								seen[next] = true
								stack = append(stack, next)
							}
						}
					}
					w, h := cMaxX-cMinX+1, cMaxY-cMinY+1
					buildings = append(buildings, building{
						area: w * h,
						entry: map[string]any{
							"roof":      map[string]any{"x1": cMinX, "y1": cMinY, "x2": cMaxX, "y2": cMaxY},
							"capture":   map[string]any{"x1": cMinX - 1, "y1": cMinY - 1, "x2": cMaxX + 1, "y2": cMaxY + 1},
							"width":     w,
							"height":    h,
							"roofTiles": tiles,
						},
					})
				}
				sort.SliceStable(buildings, func(i, j int) bool { return buildings[i].area < buildings[j].area })
				out := []map[string]any{}
				for _, b := range buildings {
					out = append(out, b.entry)
				}
				total := len(out)
				if len(out) > 50 {
					out = out[:50]
				}
				return map[string]any{"count": total, "buildings": out}, nil
			})
		})

	tool(s, "capture_template",
		"Copy a structure that stands in the world into a reusable template: every loc in the rectangle on the chosen planes (cache scenery and placed objects alike), plus its terrain (floor overlays, underlays, heights, flags) unless terrain is false. Saved as a template file; paste_template places it anywhere, rotated. Draw the rectangle tight round one building so neighbours and loose scenery stay out.",
		schemaObject(map[string]any{
			"name":      schemaString("Template name: lowercase letters, digits, - or _"),
			"x1":        schemaInt("Rectangle corner x", nil, nil),
			"y1":        schemaInt("Rectangle corner y", nil, nil),
			"x2":        schemaInt("Opposite corner x", nil, nil),
			"y2":        schemaInt("Opposite corner y", nil, nil),
			"planes":    map[string]any{"type": "array", "items": map[string]any{"type": "integer", "minimum": 0, "maximum": 3}, "minItems": 1, "maxItems": 4, "description": "Planes to copy (default [0,1,2,3])"},
			"terrain":   schemaBool("Also copy floor overlays, underlays, heights and flags (default true)"),
			"about":     schemaString("One line on what this is (max 200 characters)"),
			"overwrite": schemaBool("Replace an existing template of this name (default false)"),
		}, "name", "x1", "y1", "x2", "y2"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Name      string  `json:"name"`
				X1        int     `json:"x1"`
				Y1        int     `json:"y1"`
				X2        int     `json:"x2"`
				Y2        int     `json:"y2"`
				Planes    []int   `json:"planes"`
				Terrain   *bool   `json:"terrain"`
				About     *string `json:"about"`
				Overwrite *bool   `json:"overwrite"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			planes := args.Planes
			if planes == nil {
				planes = []int{0, 1, 2, 3}
			}
			if len(planes) < 1 || len(planes) > 4 {
				return nil, fmt.Errorf("invalid arguments: planes must have 1-4 entries")
			}
			for _, p := range planes {
				if p < 0 || p > 3 {
					return nil, fmt.Errorf("invalid arguments: planes entries must be 0-3")
				}
			}
			if args.About != nil && len(*args.About) > 200 {
				return nil, fmt.Errorf("invalid arguments: about must be at most 200 characters")
			}
			withTerrain := boolOr(args.Terrain, true)
			return valueOnTick(func() (any, error) {
				file, err := templateFile(args.Name)
				if err != nil {
					return nil, err
				}
				if _, err := os.Stat(file); err == nil && !boolOr(args.Overwrite, false) {
					return nil, fmt.Errorf("Template %q exists; pass overwrite:true to replace it", args.Name)
				}
				minX, minY, maxX, maxY, err := rectT(args.X1, args.Y1, args.X2, args.Y2)
				if err != nil {
					return nil, err
				}
				objects := []tmplObject{}
				for _, obj := range objectsIn(minX, minY, maxX, maxY, planes) {
					loc := obj.Location()
					objects = append(objects, tmplObject{
						ID: obj.ID(), DX: loc.X - minX, DY: loc.Y - minY, Z: loc.Z,
						Type: obj.Type(), Face: obj.Face(),
					})
				}
				sort.SliceStable(objects, func(i, j int) bool {
					a, b := objects[i], objects[j]
					if a.Z != b.Z {
						return a.Z < b.Z
					}
					if a.DY != b.DY {
						return a.DY < b.DY
					}
					if a.DX != b.DX {
						return a.DX < b.DX
					}
					return a.Type < b.Type
				})
				tiles := []tmplTile{}
				var originHeight *int
				if withTerrain {
					for _, plane := range planes {
						for x := minX; x <= maxX; x++ {
							for y := minY; y <= maxY; y++ {
								tile, err := tileAt(x, y, plane)
								if err != nil {
									return nil, err
								}
								if tile.Overlay == nil && tile.Underlay == nil && tile.Height == nil && tile.Flag == nil {
									continue
								}
								entry := tmplTile{
									DX: x - minX, DY: y - minY, Z: plane,
									Underlay: tile.Underlay, Height: tile.Height, Flag: tile.Flag,
								}
								if tile.Overlay != nil {
									entry.Overlay = &tmplOverlay{ID: tile.Overlay.ID, Shape: tile.Overlay.Shape, Rotation: tile.Overlay.Rotation}
								}
								tiles = append(tiles, entry)
							}
						}
					}
					origin, err := tileAt(minX, minY, 0)
					if err != nil {
						return nil, err
					}
					originHeight = origin.Height
				}
				about := ""
				if args.About != nil {
					about = *args.About
				}
				tmpl := &editTemplate{
					Name:         args.Name,
					About:        about,
					Source:       templateSource{X: minX, Y: minY, Planes: planes},
					Width:        maxX - minX + 1,
					Height:       maxY - minY + 1,
					OriginHeight: originHeight,
					Objects:      objects,
					Tiles:        tiles,
				}
				body, err := serializeTemplate(tmpl)
				if err != nil {
					return nil, err
				}
				if err := os.MkdirAll(templatesDir(), 0o755); err != nil {
					return nil, err
				}
				if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
					return nil, err
				}
				absFile, err := filepath.Abs(file)
				if err != nil {
					absFile = file
				}
				byPlane := map[string]int{}
				for _, o := range objects {
					byPlane[fmt.Sprint(o.Z)]++
				}
				interactive := []string{}
				seenLabels := map[string]bool{}
				for _, o := range objects {
					if !objInteractive(o.ID) {
						continue
					}
					label := objLabel(o.ID)
					if !seenLabels[label] {
						seenLabels[label] = true
						interactive = append(interactive, label)
					}
				}
				if len(interactive) > 20 {
					interactive = interactive[:20]
				}
				return map[string]any{
					"name":           args.Name,
					"file":           absFile,
					"width":          tmpl.Width,
					"height":         tmpl.Height,
					"objects":        len(objects),
					"objectsByPlane": byPlane,
					"tiles":          len(tiles),
					"interactive":    interactive,
				}, nil
			})
		})

	tool(s, "list_templates",
		"Templates captured with capture_template: name, about, size, and how many locs and terrain tiles each holds.",
		schemaObject(map[string]any{}),
		func(raw json.RawMessage) (any, error) {
			return valueOnTick(func() (any, error) {
				entries, err := os.ReadDir(templatesDir())
				if err != nil {
					if errors.Is(err, os.ErrNotExist) {
						return map[string]any{"count": 0, "templates": []map[string]any{}}, nil
					}
					return nil, err
				}
				names := []string{}
				for _, e := range entries {
					if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
						names = append(names, e.Name())
					}
				}
				sort.Strings(names)
				templates := []map[string]any{}
				for _, name := range names {
					data, err := os.ReadFile(filepath.Join(templatesDir(), name))
					if err != nil {
						return nil, err
					}
					tmpl, err := parseTemplate(data)
					if err != nil {
						return nil, err
					}
					templates = append(templates, map[string]any{
						"name":    tmpl.Name,
						"about":   tmpl.About,
						"width":   tmpl.Width,
						"height":  tmpl.Height,
						"objects": len(tmpl.Objects),
						"tiles":   len(tmpl.Tiles),
						"source":  tmpl.Source,
					})
				}
				return map[string]any{"count": len(templates), "templates": templates}, nil
			})
		})

	tool(s, "paste_template",
		"Place a captured template with its low corner at (x, y), turned clockwise by rotation (0/90/180/270). Locs go live and persist like place_objects; terrain 'floors' (default) copies floor overlays, roof/indoor tile flags and the upper planes' storey and roof heights, 'all' also underlays and heights (shifted so the template's corner sits at baseHeight when given), 'none' skips terrain; flatten (default on) levels the footprint first so walls stand even on uneven ground. Interactive locs (doors, ladders, stairs, banks) are skipped by default: their handlers belong to the place they were captured from. dryRun reports without placing.",
		schemaObject(map[string]any{
			"name":        schemaString("Template name from list_templates"),
			"x":           schemaInt("Low-corner tile x", nil, nil),
			"y":           schemaInt("Low-corner tile y", nil, nil),
			"plane":       schemaInt("Plane offset: 0 keeps the template's planes (default 0)", intPtr(0), intPtr(3)),
			"rotation":    schemaInt("Clockwise rotation (default 0)", intPtr(-270), intPtr(270)),
			"interactive": schemaEnum("Leave out interactive locs (default) or keep them", "skip", "keep"),
			"terrain":     schemaEnum("Terrain mode (default floors)", "floors", "all", "none"),
			"baseHeight":  schemaInt("With terrain 'all': height of the template's corner tile", intPtr(0), intPtr(255)),
			"flatten":     schemaBool("Level the footprint first and blend its edge (default true)"),
			"dryRun":      schemaBool("Report without placing (default false)"),
		}, "name", "x", "y"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Name        string `json:"name"`
				X           int    `json:"x"`
				Y           int    `json:"y"`
				Plane       *int   `json:"plane"`
				Rotation    *int   `json:"rotation"`
				Interactive string `json:"interactive"`
				Terrain     string `json:"terrain"`
				BaseHeight  *int   `json:"baseHeight"`
				Flatten     *bool  `json:"flatten"`
				DryRun      *bool  `json:"dryRun"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			plane := intOr(args.Plane, 0)
			rotation := intOr(args.Rotation, 0)
			if plane < 0 || plane > 3 {
				return nil, fmt.Errorf("invalid arguments: plane must be 0-3")
			}
			if rotation < -270 || rotation > 270 {
				return nil, fmt.Errorf("invalid arguments: rotation must be -270-270")
			}
			if args.BaseHeight != nil && (*args.BaseHeight < 0 || *args.BaseHeight > 255) {
				return nil, fmt.Errorf("invalid arguments: baseHeight must be 0-255")
			}
			interactive := args.Interactive
			if interactive == "" {
				interactive = "skip"
			}
			if interactive != "skip" && interactive != "keep" {
				return nil, fmt.Errorf("invalid arguments: interactive must be \"skip\" or \"keep\"")
			}
			terrainMode := args.Terrain
			if terrainMode == "" {
				terrainMode = "floors"
			}
			if terrainMode != "floors" && terrainMode != "all" && terrainMode != "none" {
				return nil, fmt.Errorf("invalid arguments: terrain must be \"floors\", \"all\" or \"none\"")
			}
			return valueOnTick(func() (any, error) {
				tmpl, err := readTemplate(args.Name)
				if err != nil {
					return nil, err
				}
				if _, _, _, _, err := rectT(args.X, args.Y, args.X, args.Y); err != nil {
					return nil, err
				}
				plan, err := planPaste(tmpl, args.X, args.Y, plane, rotation, interactive, terrainMode, args.BaseHeight)
				if err != nil {
					return nil, err
				}
				// Walls stand on the ground under their
				// corners: on uneven ground a pasted
				// building's walls come out at different
				// heights, so level the footprint first.
				var level map[string]any
				if boolOr(args.Flatten, true) && terrainMode != "all" {
					lev, err := levelEdits(plan.bounds["x1"].(int), plan.bounds["y1"].(int), plan.bounds["x2"].(int), plan.bounds["y2"].(int), 2)
					if err != nil {
						return nil, err
					}
					plan.edits = append(append([]terrainEdit{}, lev.Edits...), plan.edits...)
					var levelValue any
					if lev.Level != nil {
						levelValue = *lev.Level
					}
					level = map[string]any{"level": levelValue, "tilesChanged": lev.Moved, "spread": lev.Spread}
					if lev.Level == nil {
						level["note"] = "No stored heights under the footprint; left as it is"
					}
				}
				summary := map[string]any{
					"name":               args.Name,
					"rotation":           rotation,
					"bounds":             plan.bounds,
					"placements":         len(plan.placements),
					"terrainEdits":       len(plan.edits),
					"skippedInteractive": plan.skippedInteractive,
				}
				if level != nil {
					summary["flatten"] = level
				}
				if boolOr(args.DryRun, false) {
					summary["dryRun"] = true
					return summary, nil
				}
				// Terrain first: a region over the packet
				// budget fails here, before any loc stands.
				var terrainResult map[string]any
				if len(plan.edits) > 0 {
					terrainResult, err = applyTerrainEdits(plan.edits, "template "+args.Name)
					if err != nil {
						return nil, err
					}
				}
				placed, err := applyPlacements(plan.placements)
				if err != nil {
					return nil, err
				}
				for k, v := range placed {
					summary[k] = v
				}
				summary["regions"] = regionsSummary(terrainResult)
				return summary, nil
			})
		})
}

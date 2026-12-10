package agentmcp

// EditGenerators tools: build_house, build_graveyard,
// build_farm (EditGenerators.AgentMcp.js). New structures in a
// captured style, laid out by rules read off real ones;
// decoration ids come from the transcribed sets in editdata.go.

import (
	"encoding/json"
	"fmt"
	"strings"
)

var generatorSides = []string{"south", "north", "east", "west"}

func checkArea(x, y, width, height, min int) error {
	for _, nv := range []struct {
		name  string
		value int
	}{{"x", x}, {"y", y}} {
		if nv.value < 0 || nv.value+64 > 16383 {
			return fmt.Errorf("Tile %s=%d is outside the world", nv.name, nv.value)
		}
	}
	if width < min || height < min {
		return fmt.Errorf("Needs at least %dx%d tiles", min, min)
	}
	return nil
}

// enclosure returns the four corners round the inside of a box
// and the corner a gateway on side starts at (gaps name the
// corner whose next edge stays open, in path order).
func enclosure(x0, y0, x1, y1 int, side string) (points [][2]int, gate [2]int) {
	points = [][2]int{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
	midX := (x0 + x1) / 2
	midY := (y0 + y1) / 2
	switch side {
	case "east":
		gate = [2]int{x1, midY}
	case "north":
		gate = [2]int{midX + 1, y1}
	case "west":
		gate = [2]int{x0, midY + 1}
	default: // south
		gate = [2]int{midX, y0}
	}
	return points, gate
}

// levelled levels a footprint before building on it; the edits
// go first so the build sits on them. Ground more uneven than
// steepSpread across a footprint is a hillside: levelling it
// carves a terrace, which the report says rather than doing it
// quietly.
const steepSpread = 16

func levelled(x0, y0, x1, y1 int) (edits []terrainEdit, report map[string]any, err error) {
	lev, err := levelEdits(x0, y0, x1, y1, 2)
	if err != nil {
		return nil, nil, err
	}
	var levelValue any
	if lev.Level != nil {
		levelValue = *lev.Level
	}
	report = map[string]any{"level": levelValue, "tilesChanged": lev.Moved, "spread": lev.Spread}
	if lev.Unknown > 0 {
		report["unstoredHeights"] = lev.Unknown
	}
	if lev.Level == nil {
		report["note"] = "No stored heights under the footprint; left as it is"
	} else if lev.Spread > steepSpread {
		report["note"] = fmt.Sprintf("Steep ground (heights vary by %d): the footprint is cut level into it", lev.Spread)
	}
	return lev.Edits, report, nil
}

// finish applies a generator plan: terrain first, then
// placements; dryRun reports counts without placing.
func finish(placements []placement, edits []terrainEdit, summary map[string]any, dryRun bool) (any, error) {
	if dryRun {
		summary["dryRun"] = true
		summary["placements"] = len(placements)
		summary["terrainEdits"] = len(edits)
		return summary, nil
	}
	var terrainResult map[string]any
	if len(edits) > 0 {
		label, _ := summary["label"].(string)
		var err error
		terrainResult, err = applyTerrainEdits(edits, label)
		if err != nil {
			return nil, err
		}
	}
	placed, err := applyPlacements(placements)
	if err != nil {
		return nil, err
	}
	for k, v := range placed {
		summary[k] = v
	}
	summary["regions"] = regionsSummary(terrainResult)
	return summary, nil
}

func sideOr(value, def string) (string, error) {
	if value == "" {
		return def, nil
	}
	for _, s := range generatorSides {
		if s == value {
			return value, nil
		}
	}
	return "", fmt.Errorf("invalid arguments: side must be one of %s", strings.Join(generatorSides, ", "))
}

func sideSchema(desc string) map[string]any {
	return schemaEnum(desc, generatorSides...)
}

// planHouse builds the house placements/edits/summary (the
// handler applies them through finish).
func planHouse(style *editStyle, styleName string, x, y, width, height, storeys int, door string, windowEvery int, roof bool, floor *int, flatten, furnish bool) ([]placement, []terrainEdit, map[string]any, error) {
	defaults := editHouseSet
	points, gate := enclosure(x+1, y+1, x+width-1, y+height-1, door)
	placements := []placement{}
	for level := 0; level < storeys; level++ {
		// The door only on the ground floor; upstairs the
		// wall runs unbroken.
		planStyle := style
		gates := [][2]int{}
		if level == 0 {
			gates = [][2]int{gate}
		} else {
			cp := *style
			cp.Gate, cp.Door = nil, nil
			planStyle = &cp
		}
		pieces, _ := planWall(planStyle, points, true, gates, 0, 2, level, "left", "out")
		count := 0
		for _, piece := range pieces {
			placements = append(placements, piece)
			// Window frames hang on straight wall pieces, on
			// the same tile and rotation.
			if style.Window != nil && windowEvery > 0 && piece.Type == 0 && piece.ID == style.Wall {
				count++
				if count%windowEvery == 0 {
					placements = append(placements, placement{ID: *style.Window, X: piece.X, Y: piece.Y, Z: level, Type: 4, Face: piece.Face})
				}
			}
		}
	}
	// Furniture: a corridor from the door stays free, a ladder
	// at its far end climbs to the floor above, and the set's
	// pieces go along the walls, in corners and in the middle.
	furniturePlaced := 0
	furnitureSkipped := []map[string]any{}
	if furnish {
		x0, y0, x1, y1 := x+1, y+1, x+width-2, y+height-2
		midX := (x0 + x1 + 1) / 2
		midY := (y0 + y1 + 1) / 2
		var doorTile [2]int
		switch door {
		case "north":
			doorTile = [2]int{midX, y1}
		case "east":
			doorTile = [2]int{x1, midY}
		case "west":
			doorTile = [2]int{x0, midY}
		default:
			doorTile = [2]int{midX, y0}
		}
		withSizes := func(list []furnishSetItem) []furnishItem {
			out := make([]furnishItem, 0, len(list))
			for _, item := range list {
				sizeX, sizeY := objSizeXY(item.ID)
				out = append(out, furnishItem{
					ID: item.ID, Place: item.Place, Chairs: item.Chairs,
					Size: [2]int{sizeX, sizeY}, HasSize: true,
				})
			}
			return out
		}
		for level := 0; level < storeys; level++ {
			var list []furnishItem
			switch {
			case storeys == 1:
				list = append(withSizes(defaults.Ground), withSizes(defaults.Single)...)
			case level == 0:
				list = withSizes(defaults.Ground)
			default:
				list = withSizes(defaults.Upstairs)
			}
			var ladder *int
			if storeys > 1 {
				if level == 0 {
					ladder = &defaults.LadderUp
				} else {
					ladder = &defaults.LadderDown
				}
			}
			room := furnishRoom{X0: x0, Y0: y0, X1: x1, Y1: y1, Door: door, DoorX: doorTile[0], DoorY: doorTile[1], Ladder: ladder}
			placed, skipped := furnishPlan(room, list)
			for _, piece := range placed {
				placements = append(placements, placement{ID: piece.ID, X: piece.X, Y: piece.Y, Z: level, Type: 10, Face: piece.Face})
			}
			furniturePlaced += len(placed)
			for _, item := range skipped {
				furnitureSkipped = append(furnitureSkipped, map[string]any{"id": item.ID, "role": item.Role, "level": level})
			}
		}
	}
	roofID := style.Roof
	if roof && roofID != nil {
		for _, piece := range hipRoof(x, y, width, height, storeys) {
			if piece.Z <= 3 {
				placements = append(placements, placement{ID: *roofID, X: piece.X, Y: piece.Y, Z: piece.Z, Type: piece.Type, Face: piece.Face})
			}
		}
	}
	// Floors and flags as Varrock's houses have them: indoor
	// tiles carry the floor and the indoor flag on every
	// storey, the roof plane the roof flag over the footprint.
	edits := []terrainEdit{}
	var flattenReport map[string]any
	if flatten {
		levEdits, report, err := levelled(x, y, x+width-1, y+height-1)
		if err != nil {
			return nil, nil, nil, err
		}
		edits = append(edits, levEdits...)
		flattenReport = report
	}
	floorID := defaults.Floor
	if floor != nil {
		floorID = *floor
	}
	for level := 0; level < storeys; level++ {
		for tx := x + 1; tx <= x+width-2; tx++ {
			for ty := y + 1; ty <= y+height-2; ty++ {
				edits = append(edits,
					terrainEdit{Kind: "terrain", TileX: tx, TileY: ty, Plane: level, LocID: floorID, Shape: 0, Rotation: 0},
					terrainEdit{Kind: "flag", TileX: tx, TileY: ty, Plane: level, LocID: defaults.IndoorFlag},
				)
			}
		}
	}
	if roof && roofID != nil && storeys <= 3 {
		for tx := x; tx < x+width; tx++ {
			for ty := y; ty < y+height; ty++ {
				edits = append(edits, terrainEdit{Kind: "flag", TileX: tx, TileY: ty, Plane: storeys, LocID: defaults.RoofFlag})
			}
		}
	}
	// An upper plane's stored height is its gap above the plane
	// below; left unset the client uses 240. Storeys stand on
	// the walls and roof rings on each other: the gaps are the
	// wall's and roof slope's measured heights in eighths
	// (defaults 37/12 when unmeasured). Corners are heights
	// too, so the row and column beyond the footprint get them.
	wallGap := 37
	if size, ok := rt.seams.LocSizes.SizeOf(style.Wall, 0); ok {
		wallGap = (size.Height + 4) / 8
	}
	roofGap := 12
	if roofID != nil {
		if size, ok := rt.seams.LocSizes.SizeOf(*roofID, 12); ok && size.Height != 0 {
			roofGap = (size.Height + 4) / 8
		}
	}
	lastPlane := storeys
	if roof && roofID != nil {
		lastPlane = 3
	}
	for level := 1; level <= lastPlane; level++ {
		gap := roofGap
		if level <= storeys {
			gap = wallGap
		}
		for tx := x; tx <= x+width; tx++ {
			for ty := y; ty <= y+height; ty++ {
				edits = append(edits, terrainEdit{Kind: "height", TileX: tx, TileY: ty, Plane: level, LocID: gap})
			}
		}
	}
	windows := 0
	for _, p := range placements {
		if p.Type == 4 {
			windows++
		}
	}
	summary := map[string]any{
		"label":     "house " + styleName,
		"style":     styleName,
		"bounds":    map[string]any{"x1": x, "y1": y, "x2": x + width - 1, "y2": y + height - 1},
		"storeys":   storeys,
		"roof":      roof && roofID != nil,
		"windows":   windows,
		"furniture": furniturePlaced,
	}
	if len(furnitureSkipped) > 0 {
		summary["furnitureSkipped"] = furnitureSkipped
	}
	if flattenReport != nil {
		summary["flatten"] = flattenReport
	}
	return placements, edits, summary, nil
}

// pickStone is the deterministic stone choice (JS
// Math.abs(Math.imul(seed, 2654435761) >> 7) % len), so a
// rebuild with the same arguments places the same stones.
func pickStone(list []int, seed int) int {
	v := int32(int64(seed) * 2654435761)
	shifted := int64(v >> 7)
	if shifted < 0 {
		shifted = -shifted
	}
	return list[shifted%int64(len(list))]
}

func planGraveyard(style *editStyle, styleName string, x, y, width, height int, gate string, spacing int, flatten bool) ([]placement, []terrainEdit, map[string]any, error) {
	set := editGraveyardSet
	points, gateCorner := enclosure(x, y, x+width, y+height, gate)
	placements, _ := planWall(style, points, true, [][2]int{gateCorner}, 0, 2, 0, "left", "in")
	// The path runs from the gate across the yard; stones stand
	// in rows either side of it.
	alongY := gate == "south" || gate == "north"
	midX := x + width/2
	midY := y + height/2
	edits := []terrainEdit{}
	var flattenReport map[string]any
	if flatten {
		levEdits, report, err := levelled(x, y, x+width-1, y+height-1)
		if err != nil {
			return nil, nil, nil, err
		}
		edits = append(edits, levEdits...)
		flattenReport = report
	}
	for tx := x; tx < x+width; tx++ {
		for ty := y; ty < y+height; ty++ {
			onPath := tx == midX
			if !alongY {
				onPath = ty == midY
			}
			if onPath {
				if set.Path != 0 {
					edits = append(edits, terrainEdit{Kind: "terrain", TileX: tx, TileY: ty, Plane: 0, LocID: set.Path, Shape: 0, Rotation: 0})
				}
				continue
			}
			inner := tx > x && tx < x+width-1 && ty > y && ty < y+height-1
			if !inner || (tx-x)%spacing != 1 || (ty-y)%spacing != 1 {
				continue
			}
			// Stones face the path.
			face := 0
			if alongY {
				if tx < midX {
					face = 2
				}
			} else if ty < midY {
				face = 1
			} else {
				face = 3
			}
			placements = append(placements, placement{ID: pickStone(set.Stones, tx*31+ty), X: tx, Y: ty, Z: 0, Type: 10, Face: face})
		}
	}
	var far [2]int
	switch gate {
	case "north":
		far = [2]int{midX, y}
	case "east":
		far = [2]int{x, midY}
	case "west":
		far = [2]int{x + width - 1, midY}
	default:
		far = [2]int{midX, y + height - 1}
	}
	placements = append(placements, placement{ID: set.Tombstone, X: far[0], Y: far[1], Z: 0, Type: 10, Face: 0})
	if len(set.Trees) > 0 {
		placements = append(placements,
			placement{ID: set.Trees[0], X: x, Y: y + height - 1, Z: 0, Type: 10, Face: 0},
			placement{ID: set.Trees[len(set.Trees)-1], X: x + width - 1, Y: y, Z: 0, Type: 10, Face: 1},
		)
	}
	stones := 0
	for _, p := range placements {
		for _, id := range set.Stones {
			if p.ID == id {
				stones++
				break
			}
		}
	}
	summary := map[string]any{
		"label":  "graveyard " + styleName,
		"style":  styleName,
		"bounds": map[string]any{"x1": x - 1, "y1": y - 1, "x2": x + width, "y2": y + height},
		"stones": stones,
	}
	if flattenReport != nil {
		summary["flatten"] = flattenReport
	}
	return placements, edits, summary, nil
}

func planFarm(style *editStyle, styleName string, x, y, width, height int, gate string, cropID int, flatten bool) ([]placement, []terrainEdit, map[string]any, error) {
	set := editFarmSet
	points, gateCorner := enclosure(x, y, x+width, y+height, gate)
	placements, _ := planWall(style, points, true, [][2]int{gateCorner}, 0, 2, 0, "left", "in")
	alongY := gate == "south" || gate == "north"
	midX := x + width/2
	midY := y + height/2
	for tx := x; tx < x+width; tx++ {
		for ty := y; ty < y+height; ty++ {
			// Rows run away from the gate; every third one is
			// a walkway, and the middle stays clear.
			row := tx - x
			if !alongY {
				row = ty - y
			}
			if row%3 == 2 {
				continue
			}
			if alongY && tx == midX {
				continue
			}
			if !alongY && ty == midY {
				continue
			}
			placements = append(placements, placement{ID: cropID, X: tx, Y: ty, Z: 0, Type: 10, Face: 0})
		}
	}
	placements = append(placements, placement{ID: set.Scarecrow, X: midX, Y: midY, Z: 0, Type: 10, Face: 0})
	if len(set.Hay) > 0 {
		var near [2]int
		switch gate {
		case "north":
			near = [2]int{x, y + height - 1}
		case "east":
			near = [2]int{x + width - 1, y}
		default: // south, west
			near = [2]int{x, y}
		}
		placements = append(placements, placement{ID: set.Hay[0], X: near[0], Y: near[1], Z: 0, Type: 10, Face: 0})
	}
	edits := []terrainEdit{}
	var flattenReport map[string]any
	if flatten {
		levEdits, report, err := levelled(x, y, x+width-1, y+height-1)
		if err != nil {
			return nil, nil, nil, err
		}
		edits = append(edits, levEdits...)
		flattenReport = report
	}
	summary := map[string]any{
		"label":  "farm " + styleName,
		"style":  styleName,
		"crop":   cropID,
		"bounds": map[string]any{"x1": x - 1, "y1": y - 1, "x2": x + width, "y2": y + height},
	}
	if flattenReport != nil {
		summary["flatten"] = flattenReport
	}
	return placements, edits, summary, nil
}

func registerEditGeneratorTools(s *Server) {
	area := map[string]any{
		"x": schemaInt("Low-corner tile x", nil, nil),
		"y": schemaInt("Low-corner tile y", nil, nil),
	}
	houseProps := map[string]any{
		"style":       schemaString("Style name from list_styles"),
		"width":       schemaInt("Footprint width (4-20)", intPtr(4), intPtr(20)),
		"height":      schemaInt("Footprint height (4-20)", intPtr(4), intPtr(20)),
		"storeys":     schemaInt("Storeys (default 1)", intPtr(1), intPtr(2)),
		"door":        sideSchema("Door side (default south)"),
		"windowEvery": schemaInt("A window frame every n wall pieces; 0 for none (default 3)", intPtr(0), intPtr(10)),
		"roof":        schemaBool("Hip roof (default true)"),
		"floor":       schemaInt("Floor overlay id (default from edit-sets)", intPtr(1), nil),
		"flatten":     schemaBool("Level the footprint first and blend its edge (default true)"),
		"furnish":     schemaBool("Furniture from edit-sets, and a ladder between storeys (default true)"),
		"dryRun":      schemaBool("Report without placing (default false)"),
	}
	for k, v := range area {
		houseProps[k] = v
	}
	tool(s, "build_house",
		"Build a house in a captured style (capture_style; it needs wall, and uses door, window, roof): walls on the ring of tiles round the inside, a door in the middle of one side, window frames every few tiles, a wooden floor indoors on each storey, and a hip roof over the whole footprint (eaves, slopes, flat ridge, as Varrock's houses are built). (x, y) is the low corner of the footprint, walls included; width and height are 4 or more. One or two storeys, furnished (furnish, default on: a corridor from the door, a ladder between storeys that climbs, furniture along the walls); the roof hides when a player walks inside. flatten (default on) levels the footprint first and blends its edge, so walls stand even on uneven ground.",
		schemaObject(houseProps, "style", "x", "y", "width", "height"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Style       string `json:"style"`
				X           int    `json:"x"`
				Y           int    `json:"y"`
				Width       int    `json:"width"`
				Height      int    `json:"height"`
				Storeys     *int   `json:"storeys"`
				Door        string `json:"door"`
				WindowEvery *int   `json:"windowEvery"`
				Roof        *bool  `json:"roof"`
				Floor       *int   `json:"floor"`
				Flatten     *bool  `json:"flatten"`
				Furnish     *bool  `json:"furnish"`
				DryRun      *bool  `json:"dryRun"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			storeys := intOr(args.Storeys, 1)
			windowEvery := intOr(args.WindowEvery, 3)
			if storeys < 1 || storeys > 2 {
				return nil, fmt.Errorf("invalid arguments: storeys must be 1-2")
			}
			if windowEvery < 0 || windowEvery > 10 {
				return nil, fmt.Errorf("invalid arguments: windowEvery must be 0-10")
			}
			if args.Width > 20 || args.Height > 20 {
				return nil, fmt.Errorf("invalid arguments: width and height must be at most 20")
			}
			if args.Floor != nil && *args.Floor < 1 {
				return nil, fmt.Errorf("invalid arguments: floor must be >= 1")
			}
			door, err := sideOr(args.Door, "south")
			if err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				if err := checkArea(args.X, args.Y, args.Width, args.Height, 4); err != nil {
					return nil, err
				}
				style, err := styleNamed(args.Style)
				if err != nil {
					return nil, err
				}
				placements, edits, summary, err := planHouse(style, args.Style, args.X, args.Y, args.Width, args.Height, storeys, door, windowEvery, boolOr(args.Roof, true), args.Floor, boolOr(args.Flatten, true), boolOr(args.Furnish, true))
				if err != nil {
					return nil, err
				}
				return finish(placements, edits, summary, boolOr(args.DryRun, false))
			})
		})

	graveyardProps := map[string]any{
		"style":   schemaString("Style for the enclosure, e.g. lumbridge-fence"),
		"width":   schemaInt("Yard width (6-40)", intPtr(6), intPtr(40)),
		"height":  schemaInt("Yard height (6-40)", intPtr(6), intPtr(40)),
		"gate":    sideSchema("Gate side (default south)"),
		"spacing": schemaInt("Tiles between gravestones (default 2)", intPtr(2), intPtr(4)),
		"flatten": schemaBool("Level the yard first (default false)"),
		"dryRun":  schemaBool("Report without placing (default false)"),
	}
	for k, v := range area {
		graveyardProps[k] = v
	}
	tool(s, "build_graveyard",
		"Build a graveyard: an enclosure in a captured style (a fence or a wall) with a gate, a path from the gate up the middle, rows of gravestones either side of it, a tombstone at the far end and dead trees in two corners. (x, y) is the low corner inside the enclosure; width and height 6 or more. Decoration ids come from edit-sets (graveyard).",
		schemaObject(graveyardProps, "style", "x", "y", "width", "height"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Style   string `json:"style"`
				X       int    `json:"x"`
				Y       int    `json:"y"`
				Width   int    `json:"width"`
				Height  int    `json:"height"`
				Gate    string `json:"gate"`
				Spacing *int   `json:"spacing"`
				Flatten *bool  `json:"flatten"`
				DryRun  *bool  `json:"dryRun"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			spacing := intOr(args.Spacing, 2)
			if spacing < 2 || spacing > 4 {
				return nil, fmt.Errorf("invalid arguments: spacing must be 2-4")
			}
			if args.Width > 40 || args.Height > 40 {
				return nil, fmt.Errorf("invalid arguments: width and height must be at most 40")
			}
			gate, err := sideOr(args.Gate, "south")
			if err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				if err := checkArea(args.X, args.Y, args.Width, args.Height, 6); err != nil {
					return nil, err
				}
				style, err := styleNamed(args.Style)
				if err != nil {
					return nil, err
				}
				placements, edits, summary, err := planGraveyard(style, args.Style, args.X, args.Y, args.Width, args.Height, gate, spacing, boolOr(args.Flatten, false))
				if err != nil {
					return nil, err
				}
				return finish(placements, edits, summary, boolOr(args.DryRun, false))
			})
		})

	farmProps := map[string]any{
		"style":   schemaString("Style for the fence, e.g. lumbridge-fence"),
		"width":   schemaInt("Field width (5-40)", intPtr(5), intPtr(40)),
		"height":  schemaInt("Field height (5-40)", intPtr(5), intPtr(40)),
		"gate":    sideSchema("Gate side (default south)"),
		"crop":    map[string]any{"description": "Crop name (wheat, cabbage, potato) or loc id (default wheat)", "anyOf": []any{map[string]any{"type": "string"}, map[string]any{"type": "integer", "minimum": 0}}},
		"flatten": schemaBool("Level the field first (default false)"),
		"dryRun":  schemaBool("Report without placing (default false)"),
	}
	for k, v := range area {
		farmProps[k] = v
	}
	tool(s, "build_farm",
		"Build a farm field: an enclosure in a captured style (a fence) with a gate, crops planted in rows with a walkway every third row, a scarecrow in the middle and hay bales by the gate. (x, y) is the low corner inside the fence; width and height 5 or more. crop is a name from edit-sets (farm.crops: wheat, cabbage, potato) or a loc id.",
		schemaObject(farmProps, "style", "x", "y", "width", "height"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Style   string          `json:"style"`
				X       int             `json:"x"`
				Y       int             `json:"y"`
				Width   int             `json:"width"`
				Height  int             `json:"height"`
				Gate    string          `json:"gate"`
				Crop    json.RawMessage `json:"crop"`
				Flatten *bool           `json:"flatten"`
				DryRun  *bool           `json:"dryRun"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			if args.Width > 40 || args.Height > 40 {
				return nil, fmt.Errorf("invalid arguments: width and height must be at most 40")
			}
			gate, err := sideOr(args.Gate, "south")
			if err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				if err := checkArea(args.X, args.Y, args.Width, args.Height, 5); err != nil {
					return nil, err
				}
				style, err := styleNamed(args.Style)
				if err != nil {
					return nil, err
				}
				cropID, err := resolveCrop(args.Crop)
				if err != nil {
					return nil, err
				}
				placements, edits, summary, err := planFarm(style, args.Style, args.X, args.Y, args.Width, args.Height, gate, cropID, boolOr(args.Flatten, false))
				if err != nil {
					return nil, err
				}
				return finish(placements, edits, summary, boolOr(args.DryRun, false))
			})
		})
}

// resolveCrop parses the crop argument: absent reads wheat, a
// number is the loc id, a string names a set crop.
func resolveCrop(raw json.RawMessage) (int, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return editFarmSet.Crops["wheat"], nil
	}
	var name string
	if err := json.Unmarshal(raw, &name); err == nil {
		id, ok := editFarmSet.Crops[name]
		if !ok {
			return 0, fmt.Errorf("Unknown crop %q; known: %s", name, strings.Join(editFarmSet.CropNames, ", "))
		}
		return id, nil
	}
	var id int
	if err := json.Unmarshal(raw, &id); err != nil {
		return 0, fmt.Errorf("invalid arguments: crop must be a crop name or loc id")
	}
	if id < 0 {
		return 0, fmt.Errorf("invalid arguments: crop id must be >= 0")
	}
	return id, nil
}

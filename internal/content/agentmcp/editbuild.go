package agentmcp

// editbuild.go — batch placement and the preset catalog (TS
// EditBuild.AgentMcp.js + data/edit-presets.json, transcribed).
// applyPlacements validates the whole batch before registering
// anything, collapses same-slot overlaps (later wins), and
// writes the spawn file once. Preset parts are declarative:
// "$name" reads a parameter, "-$name" reads it negated.

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// ---------- preset catalog (edit-presets.json, transcribed) ----------

type materialEntry struct {
	ID    int
	About string
}

// materialOrder preserves the catalog's JSON key order for
// "known:" lists.
var materialOrder = []string{
	"castle_wall", "battlement", "gate", "arch", "stair",
	"brazier", "marble_bench", "statue_king", "oak",
}

var materials = map[string]materialEntry{
	"castle_wall":  {ID: 16519, About: "Grey crenellated stone wall; renders as proper stone (checked in-game)"},
	"battlement":   {ID: 2832, About: "Squat crenellated stone block; stacks into towers and parapets"},
	"gate":         {ID: 37, About: "Openable wooden gate"},
	"arch":         {ID: 2106, About: "Stone archway, walked through"},
	"stair":        {ID: 54, About: "Stone staircase"},
	"brazier":      {ID: 11017, About: "Standing brazier"},
	"marble_bench": {ID: 29115, About: "Marble bench"},
	"statue_king":  {ID: 563, About: "Statue of a king"},
	"oak":          {ID: 8462, About: "Oak tree"},
}

type presetEntry struct {
	About  string
	Params map[string]any
	Repeat map[string]any // nil when the preset does not repeat
	Parts  []map[string]any
}

var presetOrder = []string{"house", "tower", "gatehouse", "plaza", "tiered_city"}

var presets = map[string]presetEntry{
	"house": {
		About:  "Walled house shell with a doorway; hollow, so it can be furnished.",
		Params: map[string]any{"width": 5, "height": 5, "doorSide": "south", "wall": "castle_wall"},
		Parts: []map[string]any{
			{"shape": "box", "material": "$wall", "x": 0, "y": 0, "width": "$width", "height": "$height", "doorSide": "$doorSide"},
		},
	},
	"tower": {
		About:  "Square tower footprint with a parapet ring around it.",
		Params: map[string]any{"size": 3, "body": "battlement", "parapet": "castle_wall"},
		Parts: []map[string]any{
			{"shape": "tower", "material": "$body", "x": 0, "y": 0, "width": "$size", "height": "$size"},
			{"shape": "box", "material": "$parapet", "x": 0, "y": 0, "width": "$size", "height": "$size", "grow": 2},
		},
	},
	"gatehouse": {
		About:  "Gate flanked by battlement piers, with an archway behind it.",
		Params: map[string]any{"wall": "battlement", "gate": "gate", "arch": "arch"},
		Parts: []map[string]any{
			{"shape": "column", "material": "$wall", "dx": 0, "dy": -2},
			{"shape": "column", "material": "$wall", "dx": 0, "dy": 2},
			{"shape": "column", "material": "$gate", "dx": 0, "dy": 0, "face": 1},
			{"shape": "column", "material": "$arch", "dx": 1, "dy": 0},
		},
	},
	"plaza": {
		About:  "Open square: king statues at the corners, braziers mid-side, marble benches inside.",
		Params: map[string]any{"radius": 4, "statue": "statue_king", "brazier": "brazier", "bench": "marble_bench"},
		Parts: []map[string]any{
			{"shape": "column", "material": "$statue", "dx": "-$radius", "dy": "-$radius"},
			{"shape": "column", "material": "$statue", "dx": "$radius", "dy": "-$radius"},
			{"shape": "column", "material": "$statue", "dx": "-$radius", "dy": "$radius"},
			{"shape": "column", "material": "$statue", "dx": "$radius", "dy": "$radius"},
			{"shape": "column", "material": "$brazier", "dx": 0, "dy": "-$radius"},
			{"shape": "column", "material": "$brazier", "dx": 0, "dy": "$radius"},
			{"shape": "column", "material": "$bench", "dx": "-1", "dy": 1},
			{"shape": "column", "material": "$bench", "dx": "1", "dy": 1},
		},
	},
	"tiered_city": {
		About: "Ringed hill city: four concentric walls, each with an east gate and towers on its east and west sides. Pair with set_height terraces for the stepped look.",
		Params: map[string]any{
			"radii": []int{8, 13, 18, 23},
			"wall":  "castle_wall",
			"tower": "battlement",
			"gate":  "gate",
		},
		Repeat: map[string]any{"radius": "$radii"},
		Parts: []map[string]any{
			{"shape": "ring", "material": "$wall", "radius": "$radius", "thickness": 1, "gapDegrees": 20, "gapAngle": 0},
			{"shape": "column", "material": "$gate", "dx": "$radius", "dy": 0, "face": 1},
			{"shape": "column", "material": "$tower", "dx": "$radius", "dy": "-2"},
			{"shape": "column", "material": "$tower", "dx": "$radius", "dy": "2"},
			{"shape": "column", "material": "$tower", "dx": "-$radius", "dy": "-2"},
			{"shape": "column", "material": "$tower", "dx": "-$radius", "dy": "2"},
		},
	},
}

// ---------- parameter values ----------

// undefinedValue marks an absent part field (TS undefined),
// distinct from an explicit null.
var undefinedValue = &struct{ _ int }{}

var paramRefRe = regexp.MustCompile(`^([+-]?)\$([A-Za-z0-9_]+)$`)

// resolveValue reads a whole-value "$name" / "-$name" /
// "+$name" parameter reference; anything else passes through.
func resolveValue(value any, params map[string]any) (any, error) {
	s, ok := value.(string)
	if !ok {
		return value, nil
	}
	m := paramRefRe.FindStringSubmatch(s)
	if m == nil {
		return value, nil
	}
	sign, key := m[1], m[2]
	resolved, present := params[key]
	if !present {
		return nil, fmt.Errorf("Unknown parameter %q", key)
	}
	if sign != "-" {
		return resolved, nil
	}
	n := jsNumberOf(resolved)
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return nil, fmt.Errorf("Cannot negate the non-number parameter %q", key)
	}
	return -n, nil
}

// jsNumberOf is JS Number(value) for the value kinds params
// and parts carry.
func jsNumberOf(v any) float64 {
	switch t := v.(type) {
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case float64:
		return t
	case string:
		f, ok := jsNumber(t)
		if !ok {
			return math.NaN()
		}
		return f
	case bool:
		if t {
			return 1
		}
		return 0
	case nil:
		return 0
	case []any:
		if len(t) == 0 {
			return 0
		}
		if len(t) == 1 {
			return jsNumberOf(t[0])
		}
		return math.NaN()
	case []int:
		if len(t) == 0 {
			return 0
		}
		if len(t) == 1 {
			return float64(t[0])
		}
		return math.NaN()
	}
	return math.NaN()
}

// jsStringOf is JS String(value) for error messages.
func jsStringOf(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case int:
		return strconv.Itoa(t)
	case float64:
		return jsFormatNumber(t)
	case bool:
		if t {
			return "true"
		}
		return "false"
	case nil:
		return "null"
	case []any:
		parts := make([]string, len(t))
		for i, e := range t {
			if e != nil {
				parts[i] = jsStringOf(e)
			}
		}
		return strings.Join(parts, ",")
	case []int:
		parts := make([]string, len(t))
		for i, e := range t {
			parts[i] = strconv.Itoa(e)
		}
		return strings.Join(parts, ",")
	}
	if v == undefinedValue {
		return "undefined"
	}
	return fmt.Sprint(v)
}

// numeric resolves a part field to a rounded integer: absent
// reads the fallback; a non-finite Number() is an error.
func numeric(value any, params map[string]any, fallback int) (int, error) {
	resolved, err := resolveValue(value, params)
	if err != nil {
		return 0, err
	}
	if resolved == undefinedValue {
		return fallback, nil
	}
	n := jsNumberOf(resolved)
	if math.IsNaN(n) || math.IsInf(n, 0) {
		raw, _ := json.Marshal(resolved)
		return 0, fmt.Errorf("Expected a number, got %s", string(raw))
	}
	return jsRound(n), nil
}

// partVal reads a part field, undefinedValue when absent.
func partVal(part map[string]any, key string) any {
	if v, ok := part[key]; ok {
		return v
	}
	return undefinedValue
}

// ---------- planning ----------

// expandPart turns one preset part into the tiles it covers,
// in world coordinates.
func expandPart(part map[string]any, originX, originY int, params map[string]any, rotation int) ([]geoTile, error) {
	shape, _ := part["shape"].(string)
	ox, err := numeric(partVal(part, "x"), params, 0)
	if err != nil {
		return nil, err
	}
	oy, err := numeric(partVal(part, "y"), params, 0)
	if err != nil {
		return nil, err
	}
	num := func(key string, fallback int) (int, error) {
		return numeric(partVal(part, key), params, fallback)
	}
	var tiles []geoTile
	switch shape {
	case "box":
		width, err := num("width", 3)
		if err != nil {
			return nil, err
		}
		height, err := num("height", 3)
		if err != nil {
			return nil, err
		}
		grow, err := num("grow", 0)
		if err != nil {
			return nil, err
		}
		doorWidth, err := num("doorWidth", 1)
		if err != nil {
			return nil, err
		}
		doorSide := ""
		if raw, present := part["doorSide"]; present {
			if s, ok := raw.(string); ok && s != "" {
				resolved, err := resolveValue(s, params)
				if err != nil {
					return nil, err
				}
				if rs, ok := resolved.(string); ok {
					doorSide = rs
				}
			}
		}
		growHalf := grow / 2
		if grow < 0 && grow%2 != 0 {
			growHalf-- // Math.floor for negatives
		}
		tiles = geoBox(
			originX+ox-growHalf, originY+oy-growHalf,
			originX+ox+width-1+(grow-growHalf), originY+oy+height-1+(grow-growHalf),
			doorSide, doorWidth)
	case "ring":
		radius, err := num("radius", 10)
		if err != nil {
			return nil, err
		}
		thickness, err := num("thickness", 1)
		if err != nil {
			return nil, err
		}
		gapDegrees, err := num("gapDegrees", 0)
		if err != nil {
			return nil, err
		}
		gapAngle, err := num("gapAngle", 0)
		if err != nil {
			return nil, err
		}
		tiles = geoRing(originX+ox, originY+oy, radius, thickness, float64(gapDegrees), float64(gapAngle))
	case "tower":
		width, err := num("width", 2)
		if err != nil {
			return nil, err
		}
		height, err := num("height", width)
		if err != nil {
			return nil, err
		}
		tiles = geoTower(originX+ox, originY+oy, width, height)
	case "line", "avenue", "repeated":
		x1, err := num("x1", 0)
		if err != nil {
			return nil, err
		}
		y1, err := num("y1", 0)
		if err != nil {
			return nil, err
		}
		x2, err := num("x2", 0)
		if err != nil {
			return nil, err
		}
		y2, err := num("y2", 0)
		if err != nil {
			return nil, err
		}
		switch shape {
		case "line":
			tiles = geoLine(originX+x1, originY+y1, originX+x2, originY+y2)
		case "avenue":
			offset, err := num("offset", 3)
			if err != nil {
				return nil, err
			}
			spacing, err := num("spacing", 4)
			if err != nil {
				return nil, err
			}
			tiles = geoAvenue(originX+x1, originY+y1, originX+x2, originY+y2, offset, spacing)
		case "repeated":
			spacing, err := num("spacing", 4)
			if err != nil {
				return nil, err
			}
			tiles = geoRepeated(originX+x1, originY+y1, originX+x2, originY+y2, spacing)
		}
	case "column":
		dx, err := num("dx", 0)
		if err != nil {
			return nil, err
		}
		dy, err := num("dy", 0)
		if err != nil {
			return nil, err
		}
		tiles = []geoTile{{X: originX + dx, Y: originY + dy}}
	default:
		return nil, fmt.Errorf("Unknown shape %q", shape)
	}
	if rotation != 0 {
		tiles = geoRotate(tiles, rotation, originX, originY)
	}
	return tiles, nil
}

// materialID resolves a part's material: a catalog name, or a
// whole number read as a cache object id.
func materialID(material any, params map[string]any) (int, error) {
	key, err := resolveValue(material, params)
	if err != nil {
		return 0, err
	}
	if entry, ok := materials[jsStringOf(key)]; ok {
		return entry.ID, nil
	}
	n := jsNumberOf(key)
	if !math.IsNaN(n) && !math.IsInf(n, 0) && n == math.Trunc(n) {
		return int(n), nil
	}
	return 0, fmt.Errorf("Unknown material %q; known: %s", jsStringOf(key), strings.Join(materialOrder, ", "))
}

// planParts builds a placement list from parts without
// touching the world.
func planParts(parts []map[string]any, originX, originY int, params map[string]any, rotation int) ([]placement, error) {
	placements := []placement{}
	for _, part := range parts {
		id, err := materialID(part["material"], params)
		if err != nil {
			return nil, err
		}
		tiles, err := expandPart(part, originX, originY, params, rotation)
		if err != nil {
			return nil, err
		}
		z, err := numeric(partVal(part, "z"), params, 0)
		if err != nil {
			return nil, err
		}
		typ, err := numeric(partVal(part, "type"), params, 10)
		if err != nil {
			return nil, err
		}
		_, hasFace := part["face"]
		for _, tile := range tiles {
			face := facingFor(originX, originY, tile.X, tile.Y)
			if hasFace {
				face, err = numeric(part["face"], params, 0)
				if err != nil {
					return nil, err
				}
			}
			placements = append(placements, placement{ID: id, X: tile.X, Y: tile.Y, Z: z, Type: typ, Face: face})
		}
	}
	return placements, nil
}

// planPreset expands a preset into placements; a preset with
// repeat runs once per value of the named parameter.
func planPreset(entry presetEntry, originX, originY int, params map[string]any, rotation int) ([]placement, error) {
	merged := map[string]any{}
	for k, v := range entry.Params {
		merged[k] = v
	}
	for k, v := range params {
		merged[k] = v
	}
	if entry.Repeat != nil {
		for repeatKey, repeatRef := range entry.Repeat {
			repeatValues, err := resolveValue(repeatRef, merged)
			if err != nil {
				return nil, err
			}
			values, isArray := repeatValues.([]any)
			if ints, ok := repeatValues.([]int); ok {
				isArray = true
				values = make([]any, len(ints))
				for i, n := range ints {
					values[i] = n
				}
			}
			if !isArray {
				return planParts(entry.Parts, originX, originY, merged, rotation)
			}
			placements := []placement{}
			for _, value := range values {
				per := map[string]any{}
				for k, v := range merged {
					per[k] = v
				}
				per[repeatKey] = value
				part, err := planParts(entry.Parts, originX, originY, per, rotation)
				if err != nil {
					return nil, err
				}
				placements = append(placements, part...)
			}
			return placements, nil
		}
	}
	return planParts(entry.Parts, originX, originY, merged, rotation)
}

// collapsePlacements keeps only the later placement per
// (x,y,z,type) slot, at the later position.
func collapsePlacements(requested []placement) ([]placement, int) {
	order := []string{}
	byKey := map[string]placement{}
	for _, p := range requested {
		key := fmt.Sprintf("%d,%d,%d,%d", p.X, p.Y, p.Z, p.Type)
		if _, seen := byKey[key]; seen {
			for i, k := range order {
				if k == key {
					order = append(order[:i], order[i+1:]...)
					break
				}
			}
		}
		order = append(order, key)
		byKey[key] = p
	}
	out := make([]placement, 0, len(order))
	for _, k := range order {
		out = append(out, byKey[k])
	}
	return out, len(requested) - len(out)
}

// summarizePlacements is TS summarize(): count, bounds,
// counts by object id, and an 8-placement sample.
func summarizePlacements(placements []placement) map[string]any {
	byID := map[string]int{}
	sample := []map[string]any{}
	var bounds any
	if len(placements) > 0 {
		x1, y1 := placements[0].X, placements[0].Y
		x2, y2 := x1, y1
		for _, p := range placements {
			byID[strconv.Itoa(p.ID)]++
			x1, y1 = min(x1, p.X), min(y1, p.Y)
			x2, y2 = max(x2, p.X), max(y2, p.Y)
		}
		bounds = map[string]any{"x1": x1, "y1": y1, "x2": x2, "y2": y2}
		for i := 0; i < len(placements) && i < 8; i++ {
			p := placements[i]
			sample = append(sample, map[string]any{
				"id": p.ID, "x": p.X, "y": p.Y, "z": p.Z, "type": p.Type, "face": p.Face,
			})
		}
	}
	return map[string]any{
		"count":      len(placements),
		"bounds":     bounds,
		"byObjectId": byID,
		"sample":     sample,
	}
}

// ---------- applying ----------

const maxBatch = 4000

// validatePlacement is EditBuild's validate (no search_objects
// suffix on the unknown-id message).
func validatePlacement(p placement) error {
	if p.ID < 0 || p.ID >= objectCount() {
		return fmt.Errorf("Unknown object id %d", p.ID)
	}
	if p.X < 0 || p.X > 16383 {
		return fmt.Errorf("Tile x=%d is outside the world (0-16383)", p.X)
	}
	if p.Y < 0 || p.Y > 16383 {
		return fmt.Errorf("Tile y=%d is outside the world (0-16383)", p.Y)
	}
	if p.Z < 0 || p.Z > 3 {
		return fmt.Errorf("Plane z=%d is outside 0-3", p.Z)
	}
	if p.Type < 0 || p.Type > 22 {
		return fmt.Errorf("Type %d is outside 0-22", p.Type)
	}
	if p.Face < 0 || p.Face > 3 {
		return fmt.Errorf("Face %d is outside 0-3", p.Face)
	}
	return nil
}

type placementProblem struct {
	Index  int    `json:"index"`
	Reason string `json:"reason"`
}

// applyPlacements registers a batch live and persists it in
// one spawn-file write. Validation runs over the whole
// (collapsed) batch first: nothing is placed when any
// placement is invalid. Result keys: placed, skipped,
// persisted, overlapped, replaced.
func applyPlacements(requested []placement) (map[string]any, error) {
	if len(requested) > maxBatch {
		return nil, fmt.Errorf("Batch of %d exceeds %d; split the build", len(requested), maxBatch)
	}
	placements, overlapped := collapsePlacements(requested)
	if len(placements) == 0 {
		return map[string]any{
			"placed": 0, "skipped": []any{}, "persisted": 0,
			"overlapped": overlapped, "replaced": 0,
		}, nil
	}
	problems := []placementProblem{}
	for i, p := range placements {
		err := validatePlacement(p)
		if err == nil {
			if _, ok := objDef(p.ID); !ok {
				err = fmt.Errorf("no definition for object id %d", p.ID)
			}
		}
		if err != nil && len(problems) < 10 {
			problems = append(problems, placementProblem{Index: i, Reason: err.Error()})
		}
	}
	if len(problems) > 0 {
		raw, _ := json.Marshal(problems)
		return nil, fmt.Errorf("Nothing was placed: %d placement(s) are invalid, e.g. %s", len(problems), string(raw))
	}

	entries, err := readObjectSpawns()
	if err != nil {
		return nil, err
	}
	reg := objectRegistry()
	placed, persisted, replaced := 0, 0, 0
	skipped := []map[string]any{}
	for i, p := range placements {
		if reg == nil {
			if len(skipped) < 10 {
				skipped = append(skipped, map[string]any{
					"index": i, "x": p.X, "y": p.Y, "reason": "no object registry",
				})
			}
			continue
		}
		registerLiveObject(p.ID, p.X, p.Y, p.Z, p.Type, p.Face)
		placed++
		var dropped int
		entries, dropped = objDropReplaced(entries, p.ID, p.X, p.Y, p.Z, p.Type, p.Face)
		replaced += dropped
		if !objFind(entries, p.ID, p.X, p.Y, p.Z, p.Type, p.Face) {
			entries, _ = objDropRemoval(entries, p.ID, p.X, p.Y, p.Z, p.Type)
			entries = append(entries, newObjectEntry(p.ID, p.X, p.Y, p.Z, p.Type, p.Face, false))
			persisted++
		}
	}
	if persisted > 0 || replaced > 0 {
		if err := writeObjectSpawns(entries); err != nil {
			return nil, err
		}
	}
	return map[string]any{
		"placed": placed, "skipped": skipped, "persisted": persisted,
		"overlapped": overlapped, "replaced": replaced,
	}, nil
}

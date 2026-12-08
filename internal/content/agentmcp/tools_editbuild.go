package agentmcp

// EditBuild tools: place_objects, build_shape, build_preset,
// plan_build, list_presets (EditBuild.AgentMcp.js).

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// paramValue converts one params-record JSON value
// (number|string|int[]) to the Go value plan code reads.
func paramValue(raw json.RawMessage) (any, error) {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s, nil
	}
	var ints []int
	if err := json.Unmarshal(raw, &ints); err == nil {
		out := make([]any, len(ints))
		for i, n := range ints {
			out[i] = n
		}
		return out, nil
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return f, nil
	}
	var floats []float64
	if err := json.Unmarshal(raw, &floats); err == nil {
		out := make([]any, len(floats))
		for i, n := range floats {
			out[i] = n
		}
		return out, nil
	}
	return nil, fmt.Errorf("invalid parameter value %s", string(raw))
}

func convertParams(raw map[string]json.RawMessage) (map[string]any, error) {
	params := map[string]any{}
	for k, v := range raw {
		value, err := paramValue(v)
		if err != nil {
			return nil, err
		}
		params[k] = value
	}
	return params, nil
}

func paramsSchema() map[string]any {
	return map[string]any{
		"type":        "object",
		"description": "Preset parameters (numbers, strings, or int arrays)",
		"additionalProperties": map[string]any{
			"anyOf": []any{
				map[string]any{"type": "number"},
				map[string]any{"type": "string"},
				map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
			},
		},
	}
}

// overwriteZ sets every placement's plane (build tools place
// the whole plan on the tool's z).
func overwriteZ(placements []placement, z int) []placement {
	for i := range placements {
		placements[i].Z = z
	}
	return placements
}

func registerEditBuildTools(s *Server) {
	tool(s, "place_objects",
		"Place many objects in one call: [{id, x, y, z?, type?, face?}]. Registers them live for every player and persists them in one file write. Use this instead of repeated place_object calls for anything bigger than a handful of tiles.",
		schemaObject(map[string]any{
			"objects": map[string]any{
				"type": "array", "minItems": 1, "maxItems": maxBatch,
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"id":   schemaInt("Object id", intPtr(0), nil),
						"x":    schemaInt("World tile x", nil, nil),
						"y":    schemaInt("World tile y", nil, nil),
						"z":    schemaInt("Plane (default 0)", intPtr(0), intPtr(3)),
						"type": schemaInt("Object type (default 10)", intPtr(0), intPtr(22)),
						"face": schemaInt("Facing 0-3 (default 0)", intPtr(0), intPtr(3)),
					},
					"required": []string{"id", "x", "y"},
				},
			},
		}, "objects"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Objects []struct {
					ID   int  `json:"id"`
					X    int  `json:"x"`
					Y    int  `json:"y"`
					Z    *int `json:"z"`
					Type *int `json:"type"`
					Face *int `json:"face"`
				} `json:"objects"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			requested := make([]placement, 0, len(args.Objects))
			for _, o := range args.Objects {
				requested = append(requested, placement{
					ID: o.ID, X: o.X, Y: o.Y,
					Z: intOr(o.Z, 0), Type: intOr(o.Type, 10), Face: intOr(o.Face, 0),
				})
			}
			return valueOnTick(func() (any, error) {
				started := time.Now()
				result, err := applyPlacements(requested)
				if err != nil {
					return nil, err
				}
				result["ms"] = int(time.Since(started).Milliseconds())
				return result, nil
			})
		})

	tool(s, "build_shape",
		"Build one shape of one material in a single call, e.g. a 20-tile wall line, a ring of castle wall with a gate gap, a box with a doorway, a tower, or an avenue of lamps. Shapes: line, ring, box, tower, repeated, avenue, column. For line/avenue/repeated, (x, y) is the start tile and (x2, y2) the end tile; for ring it is the centre; for box/tower it is the low-x/low-y corner.",
		schemaObject(map[string]any{
			"shape":      schemaEnum("Shape to build", "line", "ring", "box", "tower", "repeated", "avenue", "column"),
			"id":         schemaInt("Object id, or omit and use `material`", intPtr(0), nil),
			"material":   schemaString("Material name from list_presets (alternative to id)"),
			"x":          schemaInt("Origin / centre x", nil, nil),
			"y":          schemaInt("Origin / centre y", nil, nil),
			"z":          schemaInt("Plane (default 0)", intPtr(0), intPtr(3)),
			"radius":     schemaInt("Ring radius", intPtr(1), intPtr(64)),
			"thickness":  schemaInt("Ring thickness", intPtr(1), intPtr(8)),
			"gapDegrees": map[string]any{"type": "number", "minimum": 0, "maximum": 360, "description": "Ring gap width in degrees"},
			"gapAngle":   map[string]any{"type": "number", "minimum": 0, "maximum": 360, "description": "Ring gap centre angle (0 = east)"},
			"width":      schemaInt("Box/tower width", intPtr(1), intPtr(64)),
			"height":     schemaInt("Box/tower height", intPtr(1), intPtr(64)),
			"doorSide":   schemaEnum("Box doorway side", "north", "south", "east", "west"),
			"doorWidth":  schemaInt("Box doorway width", intPtr(1), intPtr(9)),
			"x2":         schemaInt("End tile x (line/avenue/repeated)", nil, nil),
			"y2":         schemaInt("End tile y (line/avenue/repeated)", nil, nil),
			"spacing":    schemaInt("Repeated/avenue spacing", intPtr(1), intPtr(32)),
			"offset":     schemaInt("Avenue offset", intPtr(1), intPtr(32)),
			"rotation":   schemaInt("Rotation in degrees (default 0)", intPtr(-270), intPtr(270)),
		}, "shape", "x", "y"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Shape      string   `json:"shape"`
				ID         *int     `json:"id"`
				Material   *string  `json:"material"`
				X          int      `json:"x"`
				Y          int      `json:"y"`
				Z          *int     `json:"z"`
				Radius     *int     `json:"radius"`
				Thickness  *int     `json:"thickness"`
				GapDegrees *float64 `json:"gapDegrees"`
				GapAngle   *float64 `json:"gapAngle"`
				Width      *int     `json:"width"`
				Height     *int     `json:"height"`
				DoorSide   *string  `json:"doorSide"`
				DoorWidth  *int     `json:"doorWidth"`
				X2         *int     `json:"x2"`
				Y2         *int     `json:"y2"`
				Spacing    *int     `json:"spacing"`
				Offset     *int     `json:"offset"`
				Rotation   *int     `json:"rotation"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			if args.ID == nil && args.Material == nil {
				return nil, fmt.Errorf("Give either `id` (a cache object id) or `material` (a name from list_presets)")
			}
			z := intOr(args.Z, 0)
			rotation := intOr(args.Rotation, 0)
			return valueOnTick(func() (any, error) {
				var material any
				if args.Material != nil {
					material = *args.Material
				} else {
					material = *args.ID
				}
				part := map[string]any{"shape": args.Shape, "material": material, "x": 0, "y": 0}
				if args.Radius != nil {
					part["radius"] = *args.Radius
				}
				if args.Thickness != nil {
					part["thickness"] = *args.Thickness
				}
				if args.GapDegrees != nil {
					part["gapDegrees"] = *args.GapDegrees
				}
				if args.GapAngle != nil {
					part["gapAngle"] = *args.GapAngle
				}
				if args.Width != nil {
					part["width"] = *args.Width
				}
				if args.Height != nil {
					part["height"] = *args.Height
				}
				if args.DoorSide != nil {
					part["doorSide"] = *args.DoorSide
				}
				if args.DoorWidth != nil {
					part["doorWidth"] = *args.DoorWidth
				}
				if args.Spacing != nil {
					part["spacing"] = *args.Spacing
				}
				if args.Offset != nil {
					part["offset"] = *args.Offset
				}
				// Line-family shapes take absolute start/end
				// tiles; the geometry engine works in offsets
				// from the origin, so shift the end point into
				// that space.
				if args.Shape == "line" || args.Shape == "avenue" || args.Shape == "repeated" {
					part["x1"] = 0
					part["y1"] = 0
					part["x2"] = 0
					part["y2"] = 0
					if args.X2 != nil {
						part["x2"] = *args.X2 - args.X
					}
					if args.Y2 != nil {
						part["y2"] = *args.Y2 - args.Y
					}
				}
				plan, err := planParts([]map[string]any{part}, args.X, args.Y, map[string]any{}, rotation)
				if err != nil {
					return nil, err
				}
				placements, overlapped := collapsePlacements(overwriteZ(plan, z))
				result, err := applyPlacements(placements)
				if err != nil {
					return nil, err
				}
				result["overlapped"] = overlapped
				for k, v := range summarizePlacements(placements) {
					result[k] = v
				}
				return result, nil
			})
		})

	tool(s, "build_preset",
		"Build a named structure from data/edit-presets.json (house, tower, gatehouse, plaza, tiered_city) at an origin tile, with parameters and 90-degree rotation. One call builds the whole thing.",
		schemaObject(map[string]any{
			"preset":   schemaString("Preset name; list_presets shows what exists"),
			"x":        schemaInt("Origin tile x", nil, nil),
			"y":        schemaInt("Origin tile y", nil, nil),
			"z":        schemaInt("Plane (default 0)", intPtr(0), intPtr(3)),
			"rotation": schemaInt("Rotation in degrees (default 0)", intPtr(-270), intPtr(270)),
			"params":   paramsSchema(),
		}, "preset", "x", "y"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Preset   string                     `json:"preset"`
				X        int                        `json:"x"`
				Y        int                        `json:"y"`
				Z        *int                       `json:"z"`
				Rotation *int                       `json:"rotation"`
				Params   map[string]json.RawMessage `json:"params"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			params, err := convertParams(args.Params)
			if err != nil {
				return nil, err
			}
			z := intOr(args.Z, 0)
			rotation := intOr(args.Rotation, 0)
			return valueOnTick(func() (any, error) {
				entry, ok := presets[args.Preset]
				if !ok {
					return nil, fmt.Errorf("Unknown preset %q; known: %s", args.Preset, strings.Join(presetOrder, ", "))
				}
				plan, err := planPreset(entry, args.X, args.Y, params, rotation)
				if err != nil {
					return nil, err
				}
				placements, overlapped := collapsePlacements(overwriteZ(plan, z))
				result, err := applyPlacements(placements)
				if err != nil {
					return nil, err
				}
				result["preset"] = args.Preset
				result["overlapped"] = overlapped
				for k, v := range summarizePlacements(placements) {
					result[k] = v
				}
				return result, nil
			})
		})

	tool(s, "plan_build",
		"Dry run: report what a preset would place (count, tile bounds, objects by id) without changing the world. Use it to size a build before spending time on it.",
		schemaObject(map[string]any{
			"preset":   schemaString("Preset name"),
			"x":        schemaInt("Origin tile x", nil, nil),
			"y":        schemaInt("Origin tile y", nil, nil),
			"rotation": schemaInt("Rotation in degrees (default 0)", intPtr(-270), intPtr(270)),
			"params":   paramsSchema(),
		}, "preset", "x", "y"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Preset   string                     `json:"preset"`
				X        int                        `json:"x"`
				Y        int                        `json:"y"`
				Rotation *int                       `json:"rotation"`
				Params   map[string]json.RawMessage `json:"params"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			params, err := convertParams(args.Params)
			if err != nil {
				return nil, err
			}
			entry, ok := presets[args.Preset]
			if !ok {
				return nil, fmt.Errorf("Unknown preset %q", args.Preset)
			}
			plan, err := planPreset(entry, args.X, args.Y, params, intOr(args.Rotation, 0))
			if err != nil {
				return nil, err
			}
			placements, overlapped := collapsePlacements(plan)
			result := summarizePlacements(placements)
			result["preset"] = args.Preset
			result["overlapped"] = overlapped
			return result, nil
		})

	tool(s, "list_presets",
		"Named structures available to build_preset, each with its parameters, plus the material names usable as ids.",
		schemaObject(map[string]any{}),
		func(raw json.RawMessage) (any, error) {
			materialOut := map[string]any{}
			for _, name := range materialOrder {
				entry := materials[name]
				materialOut[name] = map[string]any{"id": entry.ID, "about": entry.About}
			}
			presetOut := map[string]any{}
			for _, name := range presetOrder {
				entry := presets[name]
				params := entry.Params
				if params == nil {
					params = map[string]any{}
				}
				var repeat any
				if entry.Repeat != nil {
					repeat = entry.Repeat
				}
				presetOut[name] = map[string]any{
					"about":  entry.About,
					"params": params,
					"repeat": repeat,
					"parts":  len(entry.Parts),
				}
			}
			return map[string]any{"materials": materialOut, "presets": presetOut}, nil
		})
}

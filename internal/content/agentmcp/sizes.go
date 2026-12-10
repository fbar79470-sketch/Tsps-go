package agentmcp

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// sizes.go — loc model sizes for the map-editing tools
// (EditSizes.AgentMcp.js): how wide, deep and tall each
// loc's model is, per shape, in model units (128 to a
// tile). The data is the Tyler-approved loc-sizes.json
// verbatim import (2026-12-09; generated from the cache
// by client/scripts/cache/dump-loc-sizes.ts), parsed by
// ParseLocSizes and installed through Seams.LocSizes.
// A nil index reads as TS's absent file: every lookup
// answers null.
//
// Size narrows the candidates; it says nothing about
// colour or material, so the look still needs a
// screenshot.

// LocSize is one shape's measured model size.
type LocSize struct {
	Width  int `json:"width"`
	Depth  int `json:"depth"`
	Height int `json:"height"`
	Top    int `json:"top"`
}

// LocSizes is the parsed loc-sizes.json: sizes by loc
// id, then by shape.
type LocSizes struct {
	byID map[int]map[int]LocSize
}

// ParseLocSizes parses loc-sizes.json bytes
// ({"locs": {"<id>": [[shape, width, depth, height,
// top], ...]}}).
func ParseLocSizes(raw []byte) (*LocSizes, error) {
	var file struct {
		Locs map[string][][5]int `json:"locs"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("loc-sizes.json: %w", err)
	}
	sizes := &LocSizes{byID: make(map[int]map[int]LocSize, len(file.Locs))}
	for key, shapes := range file.Locs {
		id, err := strconv.Atoi(key)
		if err != nil {
			return nil, fmt.Errorf("loc-sizes.json: loc id %q: %w", key, err)
		}
		byShape := make(map[int]LocSize, len(shapes))
		for _, shape := range shapes {
			byShape[shape[0]] = LocSize{Width: shape[1], Depth: shape[2], Height: shape[3], Top: shape[4]}
		}
		sizes.byID[id] = byShape
	}
	return sizes, nil
}

// Count returns the number of measured locs.
func (s *LocSizes) Count() int {
	if s == nil {
		return 0
	}
	return len(s.byID)
}

// sceneryShapes are the shapes a loc without per-shape
// models draws with its one model: scenery and ground
// decoration (SCENERY_SHAPES).
var sceneryShapes = map[int]bool{10: true, 11: true, 22: true}

// SizeOf returns a loc's size in one shape; a loc with
// a single scenery model answers for the scenery shapes
// (sizeOf). The bool reports a measured size.
func (s *LocSizes) SizeOf(id, shape int) (LocSize, bool) {
	if s == nil {
		return LocSize{}, false
	}
	byShape := s.byID[id]
	if byShape == nil {
		return LocSize{}, false
	}
	if size, ok := byShape[shape]; ok {
		return size, true
	}
	if sceneryShapes[shape] && len(byShape) == 1 {
		if size, ok := byShape[10]; ok {
			return size, true
		}
	}
	return LocSize{}, false
}

// SizesOf returns every shape's size for a loc, keyed
// by shape, or nil when the loc has no measured model
// (sizesOf).
func (s *LocSizes) SizesOf(id int) map[string]LocSize {
	if s == nil {
		return nil
	}
	byShape := s.byID[id]
	if byShape == nil {
		return nil
	}
	out := make(map[string]LocSize, len(byShape))
	for shape, size := range byShape {
		out[strconv.Itoa(shape)] = size
	}
	return out
}

// shapesOf returns the loc's measured shapes, ascending
// (the find_similar_locs error listing).
func (s *LocSizes) shapesOf(id int) []int {
	if s == nil {
		return nil
	}
	byShape := s.byID[id]
	if byShape == nil {
		return nil
	}
	shapes := make([]int, 0, len(byShape))
	for shape := range byShape {
		shapes = append(shapes, shape)
	}
	sort.Ints(shapes)
	return shapes
}

// locSizeDifference is the largest difference in any
// dimension, in model units (difference).
func locSizeDifference(a, b LocSize) int {
	diff := 0
	for _, pair := range [][2]int{{a.Width, b.Width}, {a.Depth, b.Depth}, {a.Height, b.Height}, {a.Top, b.Top}} {
		d := pair[0] - pair[1]
		if d < 0 {
			d = -d
		}
		if d > diff {
			diff = d
		}
	}
	return diff
}

// locNameOf resolves a loc's display name for
// find_similar_locs (nameOf): null for unnamed locs.
func locNameOf(id int) any {
	if rt.seams.Defs == nil {
		return nil
	}
	entry := rt.seams.Defs.GetObject(id)
	if entry == nil || entry.Name == "" || entry.Name == "null" {
		return nil
	}
	return entry.Name
}

// locInteractive reports whether a loc has actions
// (interactive).
func locInteractive(id int) bool {
	def, ok := objDef(id)
	return ok && def != nil && def.HasActions()
}

// registerEditSizeTools registers find_similar_locs
// (registerEditSizeTools).
func registerEditSizeTools(s *Server) {
	tool(s, "find_similar_locs",
		"Locs with a model of the same shape and about the same size as a given loc: width, depth, height and how high it reaches, each within tolerance (model units, 128 to a tile). Use it to swap a piece for another style's without changing a building's proportions, or to find a stand-in. Ranked closest first. Size only: colour and material still need a screenshot.",
		schemaObject(map[string]any{
			"id":                 schemaInt("The loc to match", intPtr(0), nil),
			"shape":              schemaInt("Shape to compare: 0 wall, 2 corner, 9 diagonal, 10 scenery, 12-21 roof, 22 ground decoration", intPtr(0), intPtr(22)),
			"tolerance":          schemaInt("Largest difference allowed in any dimension", intPtr(0), intPtr(512)),
			"name":               schemaString("Only locs whose name contains this (unnamed locs have none)"),
			"includeInteractive": map[string]any{"type": "boolean", "description": "Include locs with actions (default false)"},
			"limit":              schemaInt("Max matches (default 20)", intPtr(1), intPtr(50)),
		}, "id"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				ID                 int     `json:"id"`
				Shape              *int    `json:"shape"`
				Tolerance          *int    `json:"tolerance"`
				Name               *string `json:"name"`
				IncludeInteractive *bool   `json:"includeInteractive"`
				Limit              *int    `json:"limit"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			shape := intOr(args.Shape, 10)
			tolerance := intOr(args.Tolerance, 32)
			limit := intOr(args.Limit, 20)
			includeInteractive := args.IncludeInteractive != nil && *args.IncludeInteractive
			return valueOnTick(func() (any, error) {
				sizes := rt.seams.LocSizes
				target, ok := sizes.SizeOf(args.ID, shape)
				if !ok {
					if shapes := sizes.shapesOf(args.ID); shapes != nil {
						parts := make([]string, len(shapes))
						for i, shapeID := range shapes {
							parts[i] = strconv.Itoa(shapeID)
						}
						return nil, fmt.Errorf("No size for loc %d in shape %d; it has shapes %s", args.ID, shape, strings.Join(parts, ", "))
					}
					return nil, fmt.Errorf("No size for loc %d in shape %d; it has no measured model", args.ID, shape)
				}
				needle := ""
				if args.Name != nil {
					needle = strings.ToLower(*args.Name)
				}
				type match struct {
					id   int
					name any
					size LocSize
					diff int
				}
				var matches []match
				if sizes != nil {
					for candidate, byShape := range sizes.byID {
						if candidate == args.ID {
							continue
						}
						size, ok := byShape[shape]
						if !ok {
							continue
						}
						diff := locSizeDifference(size, target)
						if diff > tolerance {
							continue
						}
						label := locNameOf(candidate)
						if needle != "" {
							text, _ := label.(string)
							if !strings.Contains(strings.ToLower(text), needle) {
								continue
							}
						}
						if !includeInteractive && locInteractive(candidate) {
							continue
						}
						matches = append(matches, match{id: candidate, name: label, size: size, diff: diff})
					}
				}
				sort.Slice(matches, func(i, j int) bool {
					if matches[i].diff != matches[j].diff {
						return matches[i].diff < matches[j].diff
					}
					return matches[i].id < matches[j].id
				})
				out := []map[string]any{}
				for _, m := range matches {
					if len(out) >= limit {
						break
					}
					out = append(out, map[string]any{
						"id":         m.id,
						"name":       m.name,
						"width":      m.size.Width,
						"depth":      m.size.Depth,
						"height":     m.size.Height,
						"top":        m.size.Top,
						"difference": m.diff,
					})
				}
				return map[string]any{
					"id":      args.ID,
					"shape":   shape,
					"size":    target,
					"count":   len(matches),
					"matches": out,
				}, nil
			})
		})
}

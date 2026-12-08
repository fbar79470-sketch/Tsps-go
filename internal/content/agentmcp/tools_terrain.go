package agentmcp

// EditTerrain tools: describe_tile, paint_ground, set_height,
// clear_terrain, list_region_packs (EditTerrain.AgentMcp.js).

import (
	"bytes"
	"encoding/json"
	"fmt"
)

func rectSchemaProps() map[string]any {
	return map[string]any{
		"x1": schemaInt("Rectangle corner x", nil, nil),
		"y1": schemaInt("Rectangle corner y", nil, nil),
		"x2": schemaInt("Opposite corner x", nil, nil),
		"y2": schemaInt("Opposite corner y", nil, nil),
		"z":  schemaInt("Plane, 0 is ground level", intPtr(0), intPtr(3)),
	}
}

func planeOr(v *int) (int, error) {
	z := intOr(v, 0)
	if z < 0 || z > 3 {
		return 0, fmt.Errorf("Plane %d is outside 0-3", z)
	}
	return z, nil
}

func intPtrOrNil(v *int) any {
	if v == nil {
		return nil
	}
	return *v
}

func registerTerrainTools(s *Server) {
	tool(s, "describe_tile",
		"Read a ground tile's terrain: overlay (painted texture), underlay (ground texture), height (0-255) and flag, on one plane. Reports the live value, including agent or editor replacements.",
		schemaObject(map[string]any{
			"x": schemaInt("World tile x", nil, nil),
			"y": schemaInt("World tile y", nil, nil),
			"z": schemaInt("Plane, 0 is ground level", intPtr(0), intPtr(3)),
		}, "x", "y"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				X int  `json:"x"`
				Y int  `json:"y"`
				Z *int `json:"z"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				if args.X < 0 || args.X > worldMaxTile || args.Y < 0 || args.Y > worldMaxTile {
					return nil, fmt.Errorf("Tile %d,%d is outside the world (0-16383)", args.X, args.Y)
				}
				z, err := planeOr(args.Z)
				if err != nil {
					return nil, err
				}
				t, err := tileAt(args.X, args.Y, z)
				if err != nil {
					return nil, err
				}
				var overlay any
				if t.Overlay != nil {
					overlay = map[string]any{
						"id": t.Overlay.ID, "shape": t.Overlay.Shape, "rotation": t.Overlay.Rotation,
					}
				}
				return map[string]any{
					"x": args.X, "y": args.Y, "z": z,
					"overlay": overlay, "underlay": intPtrOrNil(t.Underlay),
					"height": intPtrOrNil(t.Height), "flag": intPtrOrNil(t.Flag),
				}, nil
			})
		})

	paintProps := rectSchemaProps()
	paintProps["overlay"] = schemaInt("Overlay texture id (omit to keep)", intPtr(1), nil)
	paintProps["overlayShape"] = schemaInt("", intPtr(0), nil)
	paintProps["overlayRotation"] = schemaInt("", intPtr(0), intPtr(3))
	paintProps["underlay"] = schemaInt("Underlay texture id (omit to keep)", intPtr(1), nil)
	paintProps["clear"] = schemaBool("Clear painted overlays back to base first")
	tool(s, "paint_ground",
		"Paint ground tiles with an overlay (paths, floors) and/or an underlay (grass, sand, rock), or clear tiles back to base. Overlay ids are cache-specific: overlay 1 is the dirt path the ?edit editor uses as its default (DEFAULT_PATH_OVERLAY_ID), and ids seen in the world can be read back with describe_tile before painting with them. Applies per region; players see it on scene rebuild (walk, teleport, relog; Refresh map in ?edit). Visual only: collision is unchanged.",
		schemaObject(paintProps, "x1", "y1", "x2", "y2"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				X1              int   `json:"x1"`
				Y1              int   `json:"y1"`
				X2              int   `json:"x2"`
				Y2              int   `json:"y2"`
				Z               *int  `json:"z"`
				Overlay         *int  `json:"overlay"`
				OverlayShape    *int  `json:"overlayShape"`
				OverlayRotation *int  `json:"overlayRotation"`
				Underlay        *int  `json:"underlay"`
				Clear           *bool `json:"clear"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				clear := boolOr(args.Clear, false)
				if args.Overlay == nil && args.Underlay == nil && !clear {
					return nil, fmt.Errorf("Give overlay and/or underlay, or clear:true")
				}
				z, err := planeOr(args.Z)
				if err != nil {
					return nil, err
				}
				rect, err := normalizeRectTerrain(args.X1, args.Y1, args.X2, args.Y2, z)
				if err != nil {
					return nil, err
				}
				shape := intOr(args.OverlayShape, 0)
				rotation := intOr(args.OverlayRotation, 0)
				edits := []terrainEdit{}
				for x := rect.minX; x <= rect.maxX; x++ {
					for y := rect.minY; y <= rect.maxY; y++ {
						if clear {
							edits = append(edits, terrainEdit{Kind: "clear", TileX: x, TileY: y, Plane: rect.z})
						}
						if args.Overlay != nil {
							edits = append(edits, terrainEdit{
								Kind: "terrain", TileX: x, TileY: y, Plane: rect.z,
								LocID: *args.Overlay, Shape: shape, Rotation: rotation,
							})
						}
						if args.Underlay != nil {
							edits = append(edits, terrainEdit{
								Kind: "underlay", TileX: x, TileY: y, Plane: rect.z, LocID: *args.Underlay,
							})
						}
					}
				}
				return applyTerrainEdits(edits, fmt.Sprintf("paint %d edits", len(edits)))
			})
		})

	heightProps := rectSchemaProps()
	heightProps["height"] = schemaInt("Height value", intPtr(0), intPtr(255))
	heightProps["allPlanes"] = schemaBool("Apply to planes 0-3 (flatten)")
	tool(s, "set_height",
		"Raise, lower or flatten ground height (0-255) over a rectangle on one plane; flatten_area sets every plane. Players see it on scene rebuild. Visual only: it does not move objects or change collision, so pair it with object edits.",
		schemaObject(heightProps, "x1", "y1", "x2", "y2", "height"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				X1        int   `json:"x1"`
				Y1        int   `json:"y1"`
				X2        int   `json:"x2"`
				Y2        int   `json:"y2"`
				Z         *int  `json:"z"`
				Height    int   `json:"height"`
				AllPlanes *bool `json:"allPlanes"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				if args.Height < 0 || args.Height > 255 {
					return nil, fmt.Errorf("Height %d is outside 0-255", args.Height)
				}
				z, err := planeOr(args.Z)
				if err != nil {
					return nil, err
				}
				rect, err := normalizeRectTerrain(args.X1, args.Y1, args.X2, args.Y2, z)
				if err != nil {
					return nil, err
				}
				planes := []int{rect.z}
				if boolOr(args.AllPlanes, false) {
					planes = []int{0, 1, 2, 3}
				}
				edits := []terrainEdit{}
				for _, plane := range planes {
					for x := rect.minX; x <= rect.maxX; x++ {
						for y := rect.minY; y <= rect.maxY; y++ {
							edits = append(edits, terrainEdit{
								Kind: "height", TileX: x, TileY: y, Plane: plane, LocID: args.Height,
							})
						}
					}
				}
				return applyTerrainEdits(edits, fmt.Sprintf("height %d over %d tiles", args.Height, len(edits)))
			})
		})

	tool(s, "clear_terrain",
		"Restore a rectangle to the base map on every plane: painted overlays, heights, flags and underlays all go back to the cached originals. Other tiles in the touched regions keep their edits.",
		schemaObject(map[string]any{
			"x1": schemaInt("Rectangle corner x", nil, nil),
			"y1": schemaInt("Rectangle corner y", nil, nil),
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
				rect, err := normalizeRectTerrain(args.X1, args.Y1, args.X2, args.Y2, 0)
				if err != nil {
					return nil, err
				}
				wide := wideTerrain()
				order := []int{}
				byRegion := map[int]map[tileKey]bool{}
				for x := rect.minX; x <= rect.maxX; x++ {
					for y := rect.minY; y <= rect.maxY; y++ {
						regionID := regionIDFor(x, y)
						tiles, seen := byRegion[regionID]
						if !seen {
							tiles = map[tileKey]bool{}
							byRegion[regionID] = tiles
							order = append(order, regionID)
						}
						for plane := 0; plane < planeCount; plane++ {
							tiles[tileKey{plane, x & 63, y & 63}] = true
						}
					}
				}
				regions := []map[string]any{}
				for _, regionID := range order {
					tiles := byRegion[regionID]
					current, err := baseBytes(regionID)
					if err != nil {
						return nil, err
					}
					original, _, ok := cacheBytes(regionID)
					if !ok {
						return nil, fmt.Errorf("Region %d is not in the cache", regionID)
					}
					restored, err := restoreTiles(current, original, tiles, wide)
					if err != nil {
						return nil, err
					}
					committed, err := commitRegion(regionID, restored, len(tiles)/planeCount)
					if err != nil {
						return nil, err
					}
					regions = append(regions, committed)
				}
				return map[string]any{
					"change":  fmt.Sprintf("clear %d tiles on every plane", rect.tiles),
					"regions": regions,
				}, nil
			})
		})

	tool(s, "list_region_packs",
		"Regions with active agent/editor replacements (regionId, map tile range). These persist as data/regions/<regionId>.pack - the map editor's own format - and load on startup; matchesCache marks one cleared back to the cache, which has no file and is gone after a restart.",
		schemaObject(map[string]any{}),
		func(raw json.RawMessage) (any, error) {
			return valueOnTick(func() (any, error) {
				regions := []map[string]any{}
				if rt.seams.Replacements == nil {
					return map[string]any{"count": 0, "regions": regions}, nil
				}
				ids := rt.seams.Replacements.GetRegionIDs()
				for _, regionID := range ids {
					mapX, mapY := regionID>>8, regionID&0xff
					replTerrain, replObjects, replOK := rt.seams.Replacements.GetReplacementMapData(regionID)
					cacheTerrain, cacheObjects, cacheOK := cacheBytes(regionID)
					objectsAreCache := replObjects == nil || bytes.Equal(replObjects, cacheObjects)
					matchesCache := replOK && cacheOK && objectsAreCache && bytes.Equal(replTerrain, cacheTerrain)
					regions = append(regions, map[string]any{
						"regionId": regionID, "mapX": mapX, "mapY": mapY,
						"x1": mapX * 64, "y1": mapY * 64, "x2": mapX*64 + 63, "y2": mapY*64 + 63,
						"matchesCache": matchesCache,
					})
				}
				return map[string]any{"count": len(ids), "regions": regions}, nil
			})
		})
}

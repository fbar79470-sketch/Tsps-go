package agentmcp

// Terrain byte surgery for the EditTerrain tools
// (EditTerrain.AgentMcp.js): patch, decode and restore encoded
// region terrain, commit regions through the replacement
// manager with .pack persistence, and the shared tileAt /
// applyTerrainEdits / levelEdits surface the template and
// generator slices build on.

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

const (
	mapSize      = 64
	planeCount   = 4
	maxRectTiles = 4096
	worldMaxTile = 16383
	tilesPerMap  = planeCount * mapSize * mapSize
)

// terrainEdit is one EditModeEdit-shaped terrain change: kind
// clear, terrain (overlay), height, underlay or flag, with the
// value in LocID (overlay id, height, underlay id or flag).
type terrainEdit struct {
	Kind     string
	TileX    int
	TileY    int
	Plane    int
	LocID    int
	Shape    int
	Rotation int
}

// overlayInfo is a tile's painted overlay.
type overlayInfo struct {
	ID       int
	Shape    int
	Rotation int
}

// tileInfo is one decoded tile; nil fields are unset.
type tileInfo struct {
	Overlay  *overlayInfo
	Underlay *int
	Height   *int
	Flag     *int
}

// tileKey addresses one tile inside a region.
type tileKey struct {
	plane int
	x     int
	y     int
}

func regionIDFor(x, y int) int { return ((x >> 6) << 8) | (y >> 6) }

// wideTerrain reports the 2-byte terrain value width (rev 209+).
func wideTerrain() bool { return rt.seams.Revision >= 209 }

// baseBytes returns a region's live terrain bytes: the active
// replacement's, else the cache's.
func baseBytes(regionID int) ([]byte, error) {
	if rt.seams.Replacements != nil {
		if terrain, _, ok := rt.seams.Replacements.GetReplacementMapData(regionID); ok {
			return terrain, nil
		}
	}
	terrain, _, ok := cacheBytes(regionID)
	if !ok {
		if rt.seams.Regions == nil {
			return nil, fmt.Errorf("cache region data is not available")
		}
		return nil, fmt.Errorf("Region %d is not in the cache", regionID)
	}
	return terrain, nil
}

// cacheBytes returns a region's native cache bytes; ok=false
// when the cache has no such region (or no region source).
func cacheBytes(regionID int) (terrain, objects []byte, ok bool) {
	if rt.seams.Regions == nil {
		return nil, nil, false
	}
	terrain, objects, ok = rt.seams.Regions.RegionData(regionID)
	if !ok || terrain == nil {
		return nil, nil, false
	}
	return terrain, objects, true
}

// terrainReader walks one encoded terrain stream.
type terrainReader struct {
	data []byte
	off  int
	wide bool
}

func (r *terrainReader) readValue() (int, error) {
	width := 1
	if r.wide {
		width = 2
	}
	if r.off+width > len(r.data) {
		return 0, fmt.Errorf("Truncated region terrain data")
	}
	v := int(r.data[r.off])
	if r.wide {
		v = int(r.data[r.off])<<8 | int(r.data[r.off+1])
	}
	r.off += width
	return v, nil
}

// terrainPart is one non-terminator tile entry with its raw
// bytes (overlay parts include their id value).
type terrainPart struct {
	opcode int
	value  int
	raw    []byte
}

// readTile reads one tile: its parts, its terminator bytes, and
// the tile's whole raw span.
func (r *terrainReader) readTile() (parts []terrainPart, terminator, raw []byte, err error) {
	start := r.off
	for {
		partStart := r.off
		opcode, err := r.readValue()
		if err != nil {
			return nil, nil, nil, err
		}
		if opcode == 0 {
			return parts, r.data[partStart:r.off], r.data[start:r.off], nil
		}
		if opcode == 1 {
			if r.off >= len(r.data) {
				return nil, nil, nil, fmt.Errorf("Truncated region terrain data")
			}
			r.off++
			return parts, r.data[partStart:r.off], r.data[start:r.off], nil
		}
		part := terrainPart{opcode: opcode}
		if opcode <= 49 {
			v, err := r.readValue()
			if err != nil {
				return nil, nil, nil, err
			}
			part.value = v
		}
		part.raw = r.data[partStart:r.off]
		parts = append(parts, part)
	}
}

// skipTile advances past one tile and returns its raw bytes.
func (r *terrainReader) skipTile() ([]byte, error) {
	_, _, raw, err := r.readTile()
	return raw, err
}

func writeTerrainValue(out []byte, value int, wide bool) []byte {
	if wide {
		return append(out, byte(value>>8), byte(value))
	}
	return append(out, byte(value))
}

// overlayEdit is a bucketed overlay change: a clear, or a
// terrain paint with its shape and rotation.
type overlayEdit struct {
	kind     string
	locID    int
	shape    int
	rotation int
}

// patchTerrain splices edits into encoded region terrain bytes
// (the RegionPack.ts patchTerrain port): edited tiles keep
// their untouched parts, then gain the new overlay, underlay,
// flag and terminator; unedited tiles copy verbatim.
func patchTerrain(data []byte, edits []terrainEdit, mapX, mapY int, wide bool) ([]byte, error) {
	overlays := map[tileKey]overlayEdit{}
	heights := map[tileKey]int{}
	flags := map[tileKey]int{}
	underlays := map[tileKey]int{}
	for _, edit := range edits {
		if edit.TileX>>6 != mapX || edit.TileY>>6 != mapY {
			continue
		}
		x, y := edit.TileX&0x3f, edit.TileY&0x3f
		switch edit.Kind {
		case "clear":
			for plane := 0; plane < planeCount; plane++ {
				overlays[tileKey{plane, x, y}] = overlayEdit{kind: "clear"}
			}
		case "terrain":
			overlays[tileKey{edit.Plane, x, y}] = overlayEdit{
				kind: "terrain", locID: edit.LocID, shape: edit.Shape, rotation: edit.Rotation,
			}
		case "height":
			heights[tileKey{edit.Plane, x, y}] = edit.LocID
		case "underlay":
			underlays[tileKey{edit.Plane, x, y}] = edit.LocID
		case "flag":
			flags[tileKey{edit.Plane, x, y}] = edit.LocID
		}
	}
	if len(overlays) == 0 && len(heights) == 0 && len(flags) == 0 && len(underlays) == 0 {
		return append([]byte(nil), data...), nil
	}

	r := &terrainReader{data: data, wide: wide}
	out := make([]byte, 0, len(data))
	for plane := 0; plane < planeCount; plane++ {
		for x := 0; x < mapSize; x++ {
			for y := 0; y < mapSize; y++ {
				key := tileKey{plane, x, y}
				overlay, hasOverlay := overlays[key]
				height, hasHeight := heights[key]
				underlay, hasUnderlay := underlays[key]
				flag, hasFlag := flags[key]
				parts, terminator, raw, err := r.readTile()
				if err != nil {
					return nil, err
				}
				if !hasOverlay && !hasHeight && !hasFlag && !hasUnderlay {
					out = append(out, raw...)
					continue
				}
				for _, part := range parts {
					op := part.opcode
					if hasOverlay && op >= 2 && op <= 49 {
						continue
					}
					if hasFlag && op >= 50 && op <= 81 {
						continue
					}
					if hasUnderlay && op >= 82 {
						continue
					}
					out = append(out, part.raw...)
				}
				if hasOverlay && overlay.kind == "terrain" {
					out = writeTerrainValue(out, 2+overlay.shape*4+(overlay.rotation&3), wide)
					out = writeTerrainValue(out, overlay.locID, wide)
				}
				if hasUnderlay && underlay > 0 {
					out = writeTerrainValue(out, 81+underlay, wide)
				}
				if hasFlag && flag > 0 {
					out = writeTerrainValue(out, 49+flag, wide)
				}
				if !hasHeight {
					out = append(out, terminator...)
				} else {
					out = writeTerrainValue(out, 1, wide)
					out = append(out, byte(height))
				}
			}
		}
	}
	out = append(out, data[r.off:]...)
	return out, nil
}

// decodeTile reads one tile's values out of encoded region
// terrain bytes (local coords); the last part of each type
// wins.
func decodeTile(data []byte, x, y, z int, wide bool) (tileInfo, error) {
	r := &terrainReader{data: data, wide: wide}
	var result tileInfo
	for plane := 0; plane < planeCount; plane++ {
		for tx := 0; tx < mapSize; tx++ {
			for ty := 0; ty < mapSize; ty++ {
				wanted := plane == z && tx == x && ty == y
				for {
					opcode, err := r.readValue()
					if err != nil {
						return tileInfo{}, err
					}
					if opcode == 0 {
						goto nextTile
					}
					if opcode == 1 {
						if r.off >= len(data) {
							return tileInfo{}, fmt.Errorf("Truncated region terrain data")
						}
						height := int(data[r.off])
						r.off++
						if wanted {
							result.Height = &height
						}
						goto nextTile
					}
					if opcode <= 49 {
						id, err := r.readValue()
						if err != nil {
							return tileInfo{}, err
						}
						if wanted {
							result.Overlay = &overlayInfo{
								ID: id, Shape: (opcode - 2) >> 2, Rotation: (opcode - 2) & 3,
							}
						}
					} else if opcode <= 81 {
						if wanted {
							flag := opcode - 49
							result.Flag = &flag
						}
					} else if wanted {
						underlay := opcode - 81
						result.Underlay = &underlay
					}
				}
			nextTile:
			}
		}
	}
	return result, nil
}

// tileAt reads one world tile's live terrain values.
func tileAt(x, y, z int) (tileInfo, error) {
	data, err := baseBytes(regionIDFor(x, y))
	if err != nil {
		return tileInfo{}, err
	}
	return decodeTile(data, x&63, y&63, z, wideTerrain())
}

// restoreTiles splices tiles from the original stream into the
// current one, keeping every other tile (and the current
// trailing bytes) as-is.
func restoreTiles(current, original []byte, tiles map[tileKey]bool, wide bool) ([]byte, error) {
	cur := &terrainReader{data: current, wide: wide}
	orig := &terrainReader{data: original, wide: wide}
	out := make([]byte, 0, len(current))
	for plane := 0; plane < planeCount; plane++ {
		for x := 0; x < mapSize; x++ {
			for y := 0; y < mapSize; y++ {
				curTile, err := cur.skipTile()
				if err != nil {
					return nil, err
				}
				origTile, err := orig.skipTile()
				if err != nil {
					return nil, err
				}
				if tiles[tileKey{plane, x, y}] {
					out = append(out, origTile...)
				} else {
					out = append(out, curTile...)
				}
			}
		}
	}
	out = append(out, current[cur.off:]...)
	return out, nil
}

// terrainRect is a validated world rectangle.
type terrainRect struct {
	minX, maxX, minY, maxY int
	z                      int
	tiles                  int
}

func normalizeRectTerrain(x1, y1, x2, y2, z int) (terrainRect, error) {
	minX, maxX := min(x1, x2), max(x1, x2)
	minY, maxY := min(y1, y2), max(y1, y2)
	for _, bound := range []struct {
		name  string
		value int
	}{{"x1", minX}, {"x2", maxX}, {"y1", minY}, {"y2", maxY}} {
		if bound.value < 0 || bound.value > worldMaxTile {
			return terrainRect{}, fmt.Errorf("Tile %s=%d is outside the world (0-16383)", bound.name, bound.value)
		}
	}
	tiles := (maxX - minX + 1) * (maxY - minY + 1)
	if tiles > maxRectTiles {
		return terrainRect{}, fmt.Errorf("Rectangle covers %d tiles; split it under %d", tiles, maxRectTiles)
	}
	return terrainRect{minX: minX, maxX: maxX, minY: minY, maxY: maxY, z: z, tiles: tiles}, nil
}

var tooLargeRe = regexp.MustCompile(`(?i)too large`)

func removeIfPresent(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// commitRegion streams one region's terrain through the
// replacement manager and persists it as a .pack (or a
// terrain-only .terrain.dat when no pack can be built); a
// region back to the cache's own bytes persists nothing.
func commitRegion(regionID int, terrain []byte, tiles int) (map[string]any, error) {
	if rt.seams.Replacements == nil {
		return nil, fmt.Errorf("region replacements are not available")
	}
	// An existing replacement may carry objects from an editor
	// .pack; keep those in preference to the cache's.
	var objectsCarried []byte
	if _, objects, ok := rt.seams.Replacements.GetReplacementMapData(regionID); ok && objects != nil {
		objectsCarried = objects
	} else if _, objects, ok := cacheBytes(regionID); ok {
		objectsCarried = objects
	}

	res, err := rt.seams.Replacements.ReplaceMapRegionData(regionID, terrain, objectsCarried, "agent-mcp")
	streamed := "pack"
	if err != nil {
		if objectsCarried == nil || !tooLargeRe.MatchString(err.Error()) {
			return nil, fmt.Errorf("Region %d: %s", regionID, err.Error())
		}
		streamed = "terrain"
		res, err = rt.seams.Replacements.ReplaceMapRegionData(regionID, terrain, nil, "agent-mcp")
		if err != nil {
			return nil, err
		}
	}

	dir := regionsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	packPath, err := filepath.Abs(filepath.Join(dir, fmt.Sprintf("%d.pack", regionID)))
	if err != nil {
		return nil, err
	}
	terrainPath, err := filepath.Abs(filepath.Join(dir, fmt.Sprintf("%d.terrain.dat", regionID)))
	if err != nil {
		return nil, err
	}

	out := map[string]any{
		"regionId":     regionID,
		"mapX":         regionID >> 8,
		"mapY":         regionID & 0xff,
		"tiles":        tiles,
		"source":       res.Source,
		"terrainBytes": len(terrain),
		"objectBytes":  res.ObjectBytes,
		"objectCount":  res.ObjectCount,
		"streamed":     streamed,
	}

	cacheTerrain, cacheObjects, cacheOK := cacheBytes(regionID)
	objectsAreCache := objectsCarried == nil || cacheObjects == nil || bytes.Equal(objectsCarried, cacheObjects)
	if cacheOK && objectsAreCache && bytes.Equal(terrain, cacheTerrain) {
		if err := removeIfPresent(packPath); err != nil {
			return nil, err
		}
		if err := removeIfPresent(terrainPath); err != nil {
			return nil, err
		}
		out["packFile"] = nil
		out["terrainFile"] = nil
		out["persisted"] = false
		out["matchesCache"] = true
		return out, nil
	}

	if pack, ok := rt.seams.Replacements.GetRegionPack(regionID, nil); ok {
		if err := os.WriteFile(packPath, pack, 0o644); err != nil {
			return nil, err
		}
		if err := removeIfPresent(terrainPath); err != nil {
			return nil, err
		}
		out["packFile"] = packPath
		out["terrainFile"] = nil
		out["persisted"] = true
		return out, nil
	}
	if err := os.WriteFile(terrainPath, terrain, 0o644); err != nil {
		return nil, err
	}
	if err := removeIfPresent(packPath); err != nil {
		return nil, err
	}
	out["packFile"] = nil
	out["terrainFile"] = terrainPath
	out["persisted"] = true
	return out, nil
}

// applyTerrainEdits patches and commits every touched region,
// in first-seen region order.
func applyTerrainEdits(edits []terrainEdit, label string) (map[string]any, error) {
	wide := wideTerrain()
	order := []int{}
	byRegion := map[int][]terrainEdit{}
	for _, edit := range edits {
		regionID := regionIDFor(edit.TileX, edit.TileY)
		if _, seen := byRegion[regionID]; !seen {
			order = append(order, regionID)
		}
		byRegion[regionID] = append(byRegion[regionID], edit)
	}
	regions := []map[string]any{}
	for _, regionID := range order {
		regionEdits := byRegion[regionID]
		base, err := baseBytes(regionID)
		if err != nil {
			return nil, err
		}
		patched, err := patchTerrain(base, regionEdits, regionID>>8, regionID&0xff, wide)
		if err != nil {
			return nil, err
		}
		committed, err := commitRegion(regionID, patched, len(regionEdits))
		if err != nil {
			return nil, err
		}
		regions = append(regions, committed)
	}
	return map[string]any{"change": label, "regions": regions}, nil
}

// levelResult is levelEdits' outcome: the height edits plus the
// plan's level and diagnostics.
type levelResult struct {
	Edits   []terrainEdit
	Level   *int
	Spread  int
	Moved   int
	Unknown int
}

// levelEdits plans the height edits that level a footprint and
// blend its edge, reading live plane-0 terrain and leaving
// tiles on or next to an indoor floor (flag 4) alone.
func levelEdits(x0, y0, x1, y1, blend int) (levelResult, error) {
	heightAt := func(x, y int) *int {
		t, err := tileAt(x, y, 0)
		if err != nil {
			return nil
		}
		return t.Height
	}
	indoor := func(x, y int) bool {
		t, err := tileAt(x, y, 0)
		return err == nil && t.Flag != nil && *t.Flag&4 != 0
	}
	keep := func(x, y int) bool {
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				if indoor(x+dx, y+dy) {
					return true
				}
			}
		}
		return false
	}
	plan := levelPlan(heightAt, x0, y0, x1, y1, blend, keep)
	edits := []terrainEdit{}
	for _, tile := range plan.Tiles {
		edits = append(edits, terrainEdit{
			Kind: "height", TileX: tile.X, TileY: tile.Y, Plane: 0, LocID: tile.Height,
		})
	}
	return levelResult{
		Edits: edits, Level: plan.Level,
		Spread: plan.Spread, Moved: plan.Moved, Unknown: plan.Unknown,
	}, nil
}

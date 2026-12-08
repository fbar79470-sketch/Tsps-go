package agentmcp

// Edit tools: search_objects, describe_object, place_object,
// remove_object, clear_area, restore_area,
// list_placed_objects (Edit.AgentMcp.js). Placements persist
// in object-spawns.json, so they survive restarts.

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"tsps-go/internal/game"
)

func registerEditTools(s *Server) {
	tool(s, "search_objects",
		"Find placeable objects (locs) by name: walls, doors, trees, furniture, decorations. Matches substrings case-insensitively; a numeric query matches ids by prefix. Returns up to `limit` {id, name} pairs for place_object.",
		schemaObject(map[string]any{
			"query": map[string]any{"type": "string", "minLength": 1, "description": "Name fragment (e.g. \"marble wall\") or id prefix"},
			"limit": schemaInt("Max results (default 20)", intPtr(1), intPtr(50)),
		}, "query"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Query string `json:"query"`
				Limit *int   `json:"limit"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			limit := intOr(args.Limit, 20)
			return valueOnTick(func() (any, error) {
				trimmed := strings.ToLower(strings.TrimSpace(args.Query))
				byID, numeric := jsNumber(trimmed)
				results := []map[string]any{}
				total := objectCount()
				for id := 0; id < total; id++ {
					if rt.seams.Defs == nil {
						break
					}
					entry := rt.seams.Defs.GetObject(id)
					if entry == nil {
						continue
					}
					name := entry.Name
					if name == "" || name == "null" {
						continue
					}
					if numeric && byID == math.Trunc(byID) && byID >= 0 {
						if float64(id) != byID && !strings.HasPrefix(strconv.Itoa(id), trimmed) {
							continue
						}
					} else if !strings.Contains(strings.ToLower(name), trimmed) {
						continue
					}
					results = append(results, map[string]any{"id": id, "name": name})
					if len(results) >= limit {
						break
					}
				}
				return map[string]any{"query": args.Query, "count": len(results), "results": results}, nil
			})
		})

	tool(s, "describe_object",
		"Object definition details for placing well: footprint (sizeX/sizeY), whether it blocks movement (solid) or projectiles, whether it is interactive and its options, and its model size per shape (width, depth, height, top; 128 units to a tile).",
		schemaObject(map[string]any{
			"id": schemaInt("Object id from search_objects", intPtr(0), nil),
		}, "id"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				ID int `json:"id"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				if args.ID >= objectCount() {
					return nil, fmt.Errorf("Unknown object id %d", args.ID)
				}
				def, ok := objDef(args.ID)
				if !ok || def == nil {
					return nil, fmt.Errorf("No definition for object id %d", args.ID)
				}
				options := def.Actions()
				if options == nil {
					options = []string{}
				}
				return map[string]any{
					"id":                args.ID,
					"name":              def.Name(),
					"sizeX":             def.SizeX(),
					"sizeY":             def.SizeY(),
					"solid":             def.IsSolid(),
					"blocksProjectiles": def.IsImpenetrable(),
					"interactive":       def.HasActions(),
					"options":           options,
					// loc-sizes.json is held out (Phase 71a plan §2):
					// sizes is null, as TS reports with no file.
					"sizes": nil,
				}, nil
			})
		})

	tool(s, "place_object",
		"Place one object live in the world: every online player (and the ?edit map editor after a sync) sees it at once. Persists to object-spawns.json, so it survives restarts. type 10 is a normal standing object; face 0-3 rotates it. For more than a handful of tiles use place_objects or build_shape instead.",
		schemaObject(map[string]any{
			"id":   schemaInt("Object id from search_objects", intPtr(0), nil),
			"x":    schemaInt("World tile x", nil, nil),
			"y":    schemaInt("World tile y", nil, nil),
			"z":    schemaInt("Plane, 0 is ground level (default 0)", intPtr(0), intPtr(3)),
			"type": schemaInt("Object type (default 10)", intPtr(0), intPtr(22)),
			"face": schemaInt("Facing 0-3 (default 0)", intPtr(0), intPtr(3)),
		}, "id", "x", "y"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				ID   int  `json:"id"`
				X    int  `json:"x"`
				Y    int  `json:"y"`
				Z    *int `json:"z"`
				Type *int `json:"type"`
				Face *int `json:"face"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			z, typ, face := intOr(args.Z, 0), intOr(args.Type, 10), intOr(args.Face, 0)
			return valueOnTick(func() (any, error) {
				if err := checkObjectBounds(args.ID, args.X, args.Y, z, typ, face); err != nil {
					return nil, err
				}
				def, ok := objDef(args.ID)
				if !ok || def == nil {
					return nil, fmt.Errorf("No definition for object id %d", args.ID)
				}
				registerLiveObject(args.ID, args.X, args.Y, z, typ, face)
				entries, err := readObjectSpawns()
				if err != nil {
					return nil, err
				}
				// A razed tile keeps a removal marker for this
				// object; clear it, or the marker deletes the new
				// placement on the next load.
				entries, _ = objDropRemoval(entries, args.ID, args.X, args.Y, z, typ)
				// Registering replaced whatever stood in this
				// tile's slot; drop its entry too.
				var replaced int
				entries, replaced = objDropReplaced(entries, args.ID, args.X, args.Y, z, typ, face)
				already := objFind(entries, args.ID, args.X, args.Y, z, typ, face)
				if !already {
					entries = append(entries, newObjectEntry(args.ID, args.X, args.Y, z, typ, face, false))
				}
				if err := writeObjectSpawns(entries); err != nil {
					return nil, err
				}
				return map[string]any{
					"placed": map[string]any{
						"id": args.ID, "name": def.Name(), "x": args.X, "y": args.Y,
						"z": z, "type": typ, "face": face,
					},
					"persisted": !already,
					"replaced":  replaced,
				}, nil
			})
		})

	tool(s, "remove_object",
		"Remove live object(s) on a tile and persist the removal, so they stay gone after a restart. Without `type` every object on the tile is removed.",
		schemaObject(map[string]any{
			"x":    schemaInt("World tile x", nil, nil),
			"y":    schemaInt("World tile y", nil, nil),
			"z":    schemaInt("Plane (default 0)", intPtr(0), intPtr(3)),
			"type": schemaInt("Only remove this object type", intPtr(0), intPtr(22)),
		}, "x", "y"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				X    int  `json:"x"`
				Y    int  `json:"y"`
				Z    *int `json:"z"`
				Type *int `json:"type"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			z := intOr(args.Z, 0)
			return valueOnTick(func() (any, error) {
				if args.X < 0 || args.X > 16383 || args.Y < 0 || args.Y > 16383 {
					return nil, fmt.Errorf("Tile %d,%d is outside the world (0-16383)", args.X, args.Y)
				}
				if z < 0 || z > 3 {
					return nil, fmt.Errorf("Plane z=%d is outside 0-3", z)
				}
				var present []*game.GameObject
				if reg := objectRegistry(); reg != nil {
					present = reg.ObjectsAtTile(game.Location{X: args.X, Y: args.Y, Z: z})
				}
				matches := []*game.GameObject{}
				for _, obj := range present {
					if obj != nil && (args.Type == nil || obj.Type() == *args.Type) {
						matches = append(matches, obj)
					}
				}
				if len(matches) == 0 {
					here := []map[string]any{}
					for _, obj := range present {
						if obj != nil {
							here = append(here, map[string]any{"id": obj.ID(), "type": obj.Type()})
						}
					}
					rawPresent, _ := json.Marshal(here)
					withType := ""
					if args.Type != nil {
						withType = fmt.Sprintf(" with type %d", *args.Type)
					}
					return nil, fmt.Errorf("Nothing to remove on %d,%d,%d%s; present: %s",
						args.X, args.Y, z, withType, string(rawPresent))
				}
				entries, err := readObjectSpawns()
				if err != nil {
					return nil, err
				}
				reg := objectRegistry()
				changed := false
				removed := []map[string]any{}
				for _, obj := range matches {
					if reg != nil {
						reg.Deregister(obj, true)
					}
					removed = append(removed, map[string]any{
						"id": obj.ID(), "type": obj.Type(), "x": args.X, "y": args.Y, "z": z,
					})
					// Entries this file placed for the object are
					// dropped; a cache-map object needs an explicit
					// removal marker to stay gone on the next load.
					covered := entryCovered(entries, obj.ID(), args.X, args.Y, z, obj.Type())
					var dropped bool
					entries, dropped = objDropPlacement(entries, obj.ID(), args.X, args.Y, z, obj.Type())
					if dropped {
						changed = true
					}
					if !covered {
						entries = append(entries, newObjectEntry(obj.ID(), args.X, args.Y, z, obj.Type(), obj.Face(), true))
						changed = true
					}
				}
				if changed {
					if err := writeObjectSpawns(entries); err != nil {
						return nil, err
					}
				}
				return map[string]any{"removed": removed}, nil
			})
		})

	tool(s, "clear_area",
		"Clear a rectangle on all planes. By default it removes only objects placed by object-spawns.json (agent or editor builds) and leaves the cache map's own scenery standing; includeCache:true razes everything, cache fences and ground decoration included, and persists removal markers for them (restore_area undoes those). It also drops spawn-file placements in the rectangle that no longer stand live, and removes NPCs standing in it unless includeNpcs is false. dryRun:true reports what would go without changing anything. Removals reach all players and persist; cache-map NPCs with no spawn-file entry return on restart and are reported. Collision goes with the objects.",
		schemaObject(map[string]any{
			"x1":           schemaInt("Rectangle corner x", nil, nil),
			"y1":           schemaInt("Rectangle corner y", nil, nil),
			"x2":           schemaInt("Opposite corner x", nil, nil),
			"y2":           schemaInt("Opposite corner y", nil, nil),
			"includeNpcs":  schemaBool("Also remove NPCs standing in the rectangle (default true)"),
			"includeCache": schemaBool("Also raze the cache map's own objects (persists removal markers)"),
			"dryRun":       schemaBool("Report what would be removed; change nothing"),
		}, "x1", "y1", "x2", "y2"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				X1           int   `json:"x1"`
				Y1           int   `json:"y1"`
				X2           int   `json:"x2"`
				Y2           int   `json:"y2"`
				IncludeNpcs  *bool `json:"includeNpcs"`
				IncludeCache *bool `json:"includeCache"`
				DryRun       *bool `json:"dryRun"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			includeNpcs := boolOr(args.IncludeNpcs, true)
			includeCache := boolOr(args.IncludeCache, false)
			dryRun := boolOr(args.DryRun, false)
			return valueOnTick(func() (any, error) {
				minX, minY, maxX, maxY, err := normalizeRectEdit(args.X1, args.Y1, args.X2, args.Y2)
				if err != nil {
					return nil, err
				}
				entries, err := readObjectSpawns()
				if err != nil {
					return nil, err
				}
				reg := objectRegistry()

				// Candidates: every live object in the rectangle,
				// each instance once, player-owned and
				// private-area objects left alone.
				candidates := []*game.GameObject{}
				seenPtr := map[*game.GameObject]bool{}
				if reg != nil {
					for x := minX; x <= maxX; x++ {
						for y := minY; y <= maxY; y++ {
							for z := 0; z <= 3; z++ {
								for _, obj := range reg.ObjectsAtTile(game.Location{X: x, Y: y, Z: z}) {
									if obj == nil || seenPtr[obj] {
										continue
									}
									seenPtr[obj] = true
									if obj.Owner() != nil || obj.PrivateArea() != nil {
										continue
									}
									candidates = append(candidates, obj)
								}
							}
						}
					}
				}

				type removedObj struct {
					ID, Type, X, Y, Z int
					Cache             bool
				}
				removedObjects := []removedObj{}
				keptObjects := []map[string]any{}
				// Removals are keyed by object identity on the
				// tile: a second instance of the same loc is
				// skipped entirely.
				removedKeys := map[string]bool{}
				spawnsChanged := false
				for _, obj := range candidates {
					loc := obj.Location()
					identity := fmt.Sprintf("%d:%d:%d,%d,%d", obj.ID(), obj.Type(), loc.X, loc.Y, loc.Z)
					if removedKeys[identity] {
						continue
					}
					removedKeys[identity] = true
					// Coverage first: dropPlacement clears the
					// placement entry, so asking afterwards would
					// report every object as cache-placed.
					covered := entryCovered(entries, obj.ID(), loc.X, loc.Y, loc.Z, obj.Type())
					if !covered && !includeCache {
						keptObjects = append(keptObjects, map[string]any{
							"id": obj.ID(), "type": obj.Type(), "x": loc.X, "y": loc.Y, "z": loc.Z,
						})
						continue
					}
					removedObjects = append(removedObjects, removedObj{
						ID: obj.ID(), Type: obj.Type(), X: loc.X, Y: loc.Y, Z: loc.Z, Cache: !covered,
					})
					if dryRun {
						continue
					}
					if reg != nil {
						reg.Deregister(obj, true)
					}
					var dropped bool
					entries, dropped = objDropPlacement(entries, obj.ID(), loc.X, loc.Y, loc.Z, obj.Type())
					if dropped {
						spawnsChanged = true
					}
					if !covered {
						entries = append(entries, newObjectEntry(obj.ID(), loc.X, loc.Y, loc.Z, obj.Type(), obj.Face(), true))
						spawnsChanged = true
					}
				}

				// Placements with nothing standing live would
				// come back on the next load; they go too. The
				// orphan key defaults a missing z to 0.
				standing := map[string]bool{}
				for _, r := range removedObjects {
					if !r.Cache {
						standing[fmt.Sprintf("%d:%d:%d,%d,%d", r.ID, r.Type, r.X, r.Y, r.Z)] = true
					}
				}
				orphanCount := 0
				kept := entries[:0]
				for _, e := range entries {
					orphan := false
					if !e.boolVal("remove") && entryInRect(e, minX, minY, maxX, maxY) {
						orphan = !standing[e.orphanKey()]
					}
					if orphan {
						orphanCount++
						if !dryRun {
							spawnsChanged = true
							continue
						}
					}
					kept = append(kept, e)
				}
				entries = kept
				if !dryRun && spawnsChanged {
					if err := writeObjectSpawns(entries); err != nil {
						return nil, err
					}
				}

				removedNpcCount := 0
				unpersisted := []map[string]any{}
				if includeNpcs {
					npcEntries, err := readNpcSpawns()
					if err != nil {
						return nil, err
					}
					npcsChanged := false
					if rt.seams.World != nil {
						for _, n := range rt.seams.World.NPCs().All() {
							if n == nil {
								continue
							}
							loc := n.Location()
							if loc.X < minX || loc.X > maxX || loc.Y < minY || loc.Y > maxY {
								continue
							}
							if n.PrivateArea() != nil || n.IsOwnerOnly() {
								continue
							}
							removedNpcCount++
							if dryRun {
								continue
							}
							rt.seams.World.QueueRemoveNPC(n.GetIndex())
							// The file records the spawn tile, not
							// where the NPC has wandered to.
							spawn := n.Spawn
							covered := false
							keptN := npcEntries[:0]
							for _, e := range npcEntries {
								eid, okID := e.intVal("id")
								ex, okX := e.intVal("x")
								ey, okY := e.intVal("y")
								if okID && okX && okY && eid == n.ID && ex == spawn.X && ey == spawn.Y && e.levelOr() == spawn.Z {
									npcsChanged = true
									covered = true
									continue
								}
								keptN = append(keptN, e)
							}
							npcEntries = keptN
							if !covered {
								unpersisted = append(unpersisted, map[string]any{"id": n.ID, "x": loc.X, "y": loc.Y})
							}
						}
					}
					if npcsChanged {
						if err := writeNpcSpawns(npcEntries); err != nil {
							return nil, err
						}
					}
				}

				removedSample := []map[string]any{}
				removedCache := 0
				for i, r := range removedObjects {
					if r.Cache {
						removedCache++
					}
					if i < 10 {
						removedSample = append(removedSample, map[string]any{
							"id": r.ID, "type": r.Type, "x": r.X, "y": r.Y, "z": r.Z, "cache": r.Cache,
						})
					}
				}
				keptSample := keptObjects
				if len(keptSample) > 10 {
					keptSample = keptSample[:10]
				}
				return map[string]any{
					"cleared":              map[string]any{"x1": minX, "y1": minY, "x2": maxX, "y2": maxY},
					"dryRun":               dryRun,
					"removedObjects":       len(removedObjects),
					"removedCacheObjects":  removedCache,
					"removedObjectSample":  removedSample,
					"droppedOrphanEntries": orphanCount,
					"keptObjects":          len(keptObjects),
					"keptObjectSample":     keptSample,
					"removedNpcs":          removedNpcCount,
					"unpersistedCacheNpcs": unpersisted,
				}, nil
			})
		})

	tool(s, "restore_area",
		"Undo cache-object removals in a rectangle on all planes: drops the removal markers clear_area (includeCache) or remove_object wrote to object-spawns.json and puts those cache objects back live for every player. Placements are left alone; clear_area removes those.",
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
				minX, minY, maxX, maxY, err := normalizeRectEdit(args.X1, args.Y1, args.X2, args.Y2)
				if err != nil {
					return nil, err
				}
				entries, err := readObjectSpawns()
				if err != nil {
					return nil, err
				}
				restored := []map[string]any{}
				kept := entries[:0]
				for _, e := range entries {
					if e.boolVal("remove") && entryInRect(e, minX, minY, maxX, maxY) {
						id, _ := e.intVal("id")
						x, y, z, _ := e.pos()
						typ, face := e.typeOr(), e.faceOr()
						// Registering takes the removed map
						// object's place, so scene reloads stop
						// hiding it.
						registerLiveObject(id, x, y, z, typ, face)
						restored = append(restored, map[string]any{
							"id": id, "type": typ, "x": x, "y": y, "z": z,
						})
						continue
					}
					kept = append(kept, e)
				}
				if len(restored) > 0 {
					if err := writeObjectSpawns(kept); err != nil {
						return nil, err
					}
				}
				sample := restored
				if len(sample) > 10 {
					sample = sample[:10]
				}
				return map[string]any{"restored": len(restored), "restoredSample": sample}, nil
			})
		})

	tool(s, "list_placed_objects",
		"Objects persisted in object-spawns.json (the file the ?edit editor overlays). Filter by source: agent-mcp entries are this toolset's, others are hand- or editor-made.",
		schemaObject(map[string]any{
			"source": schemaString("Only entries with this source tag"),
		}),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Source *string `json:"source"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				entries, err := readObjectSpawns()
				if err != nil {
					return nil, err
				}
				objects := []any{}
				for _, e := range entries {
					if args.Source != nil {
						src, ok := e.strVal("source")
						if !ok || src != *args.Source {
							continue
						}
					}
					objects = append(objects, e.raw())
				}
				return map[string]any{"count": len(objects), "objects": objects}, nil
			})
		})
}

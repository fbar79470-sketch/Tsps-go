package agentmcp

// EditNpcs tools: search_npcs, describe_npc, spawn_npc,
// remove_npc, list_spawned_npcs (EditNpcs.AgentMcp.js). Spawns
// persist in npc-spawns.json through the shared spawn store.

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
)

const maxWander = 32

func checkTile(x, y, z int) error {
	for _, nv := range []struct {
		name  string
		value int
	}{{"x", x}, {"y", y}} {
		if nv.value < 0 || nv.value > 16383 {
			return fmt.Errorf("Tile %s=%d is outside the world (0-16383)", nv.name, nv.value)
		}
	}
	if z < 0 || z > 3 {
		return fmt.Errorf("Plane z=%d is outside 0-3", z)
	}
	return nil
}

// npcSearchMatch is the search_npcs per-id test: a numeric
// (integer, >= 0) query matches the id or an id prefix; any
// other query matches a case-insensitive name substring.
func npcSearchMatch(id int, name, trimmed string, byID float64, numeric bool) bool {
	if numeric {
		return float64(id) == byID || strings.HasPrefix(strconv.Itoa(id), trimmed)
	}
	return strings.Contains(strings.ToLower(name), trimmed)
}

func registerEditNpcTools(s *Server) {
	tool(s, "search_npcs",
		"Find NPCs by name: guards, goblins, shopkeepers, fishing spots. Matches substrings case-insensitively; a numeric query matches ids by prefix. Returns up to `limit` {id, name} pairs for spawn_npc.",
		schemaObject(map[string]any{
			"query": schemaString("Name fragment (e.g. \"guard\") or id prefix"),
			"limit": schemaInt("Maximum results (default 20)", intPtr(1), intPtr(50)),
		}, "query"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Query string `json:"query"`
				Limit *int   `json:"limit"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			if len(args.Query) < 1 {
				return nil, fmt.Errorf("invalid arguments: query must be at least 1 character")
			}
			limit := intOr(args.Limit, 20)
			if limit < 1 {
				limit = 1
			}
			if limit > 50 {
				limit = 50
			}
			return valueOnTick(func() (any, error) {
				trimmed := strings.ToLower(strings.TrimSpace(args.Query))
				byID, isNum := jsNumber(trimmed)
				numeric := isNum && byID == math.Trunc(byID) && byID >= 0
				results := []map[string]any{}
				total := npcCount()
				for id := 0; id < total; id++ {
					if rt.seams.Defs == nil {
						break
					}
					entry := rt.seams.Defs.GetNpc(id)
					if entry == nil {
						continue
					}
					name := entry.Name
					if name == "" || name == "null" {
						continue
					}
					if !npcSearchMatch(id, name, trimmed, byID, numeric) {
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

	tool(s, "describe_npc",
		"NPC definition details for spawning well: combat level, size, whether it can be attacked, and its options.",
		schemaObject(map[string]any{
			"id": schemaInt("NPC id from search_npcs", intPtr(0), nil),
		}, "id"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				ID int `json:"id"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			return valueOnTick(func() (any, error) {
				if args.ID < 0 || args.ID >= npcCount() {
					return nil, fmt.Errorf("Unknown NPC id %d", args.ID)
				}
				if rt.seams.Store == nil {
					return nil, fmt.Errorf("Unknown NPC id %d", args.ID)
				}
				def := rt.seams.Store.NPC(args.ID)
				options := def.Actions()
				if options == nil {
					options = []string{}
				}
				return map[string]any{
					"id":          args.ID,
					"name":        def.Name(),
					"combatLevel": def.CombatLevel(),
					"size":        def.Size(),
					"attackable":  def.IsAttackable(),
					"aggressive":  def.IsAggressive(),
					"options":     options,
				}, nil
			})
		})

	tool(s, "spawn_npc",
		"Spawn an NPC live in the main world: every online player (and the ?edit map editor after Refresh) sees it at once. Persists to npc-spawns.json, so it survives restarts. wanderRadius 0 roots it to its tile.",
		schemaObject(map[string]any{
			"id":           schemaInt("NPC id from search_npcs", intPtr(0), nil),
			"x":            schemaInt("World tile x", nil, nil),
			"y":            schemaInt("World tile y", nil, nil),
			"z":            schemaInt("Plane, 0 is ground level (default 0)", intPtr(0), intPtr(3)),
			"wanderRadius": schemaInt("Wander radius (default 5)", intPtr(0), intPtr(maxWander)),
		}, "id", "x", "y"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				ID           int  `json:"id"`
				X            int  `json:"x"`
				Y            int  `json:"y"`
				Z            *int `json:"z"`
				WanderRadius *int `json:"wanderRadius"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			z := intOr(args.Z, 0)
			wander := intOr(args.WanderRadius, 5)
			if wander < 0 || wander > maxWander {
				return nil, fmt.Errorf("invalid arguments: wanderRadius must be 0-%d", maxWander)
			}
			name, err := valueOnTick(func() (string, error) {
				if err := checkTile(args.X, args.Y, z); err != nil {
					return "", err
				}
				if args.ID < 0 || args.ID >= npcCount() {
					return "", fmt.Errorf("Unknown NPC id %d; search_npcs finds valid ids", args.ID)
				}
				if rt.seams.World == nil || rt.seams.Store == nil {
					return "", fmt.Errorf("Unknown NPC id %d; search_npcs finds valid ids", args.ID)
				}
				def := rt.seams.Store.NPC(args.ID)
				npc := game.NewNPC(args.ID, game.Location{X: args.X, Y: args.Y, Z: z})
				npc.Visible = true
				hp := def.Hitpoints()
				if hp <= 0 {
					hp = 10
				}
				npc.SetHitpoints(hp)
				if mc := npc.MovementCoordinator(); mc != nil {
					mc.SetRadius(wander)
				}
				npc.SetSpawnLineage(game.NpcSpawnsLineage())
				npc.SetDefinition(def)
				// Front of the add queue: TS's spawn is visible
				// next tick; Go's eager boot backlog would
				// otherwise delay it by minutes.
				rt.seams.World.QueueAddNPCFront(npc)
				return def.Name(), nil
			})
			if err != nil {
				return nil, err
			}
			// Registration runs on the next tick; wait so
			// observe-style reads see it (TS order: the live
			// spawn precedes the file write).
			sleepTicks(rt.cycle, 1)
			return valueOnTick(func() (any, error) {
				spawns, err := readNpcSpawns()
				if err != nil {
					return nil, err
				}
				already := npcFind(spawns, args.ID, args.X, args.Y, z)
				if !already {
					spawns = append(spawns, newNpcEntry(z, name, args.X, args.Y, args.ID, wander))
					if err := writeNpcSpawns(spawns); err != nil {
						return nil, err
					}
				}
				return map[string]any{
					"spawned": map[string]any{
						"id": args.ID, "name": name, "x": args.X, "y": args.Y, "z": z, "wanderRadius": wander,
					},
					"persisted": !already,
				}, nil
			})
		})

	tool(s, "remove_npc",
		"Remove live NPC(s) standing on, or spawned on, a tile (optionally only this id) and drop their persisted spawns, so they stay gone after a restart. Give the spawn tile from list_spawned_npcs: a wandering NPC is found wherever it walked to. NPCs that come from the cache map rather than the spawn file return on restart.",
		schemaObject(map[string]any{
			"x":  schemaInt("World tile x", nil, nil),
			"y":  schemaInt("World tile y", nil, nil),
			"z":  schemaInt("Plane (default 0)", intPtr(0), intPtr(3)),
			"id": schemaInt("Only remove this NPC id", intPtr(0), nil),
		}, "x", "y"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				X  int  `json:"x"`
				Y  int  `json:"y"`
				Z  *int `json:"z"`
				ID *int `json:"id"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			z := intOr(args.Z, 0)
			return valueOnTick(func() (any, error) {
				if err := checkTile(args.X, args.Y, z); err != nil {
					return nil, err
				}
				if rt.seams.World == nil {
					return nil, fmt.Errorf("No matching NPC on %d,%d,%d; nearby: []", args.X, args.Y, z)
				}
				onTile := func(loc game.Location) bool {
					return loc.X == args.X && loc.Y == args.Y && loc.Z == z
				}
				// Chebyshev same-plane radius search (the TS
				// getNpcsNear shape): spawns wander up to
				// maxWander tiles from their spawn point, so a
				// spawn-tile match has to look that far.
				near := func(radius int) []*game.NPC {
					out := []*game.NPC{}
					for _, n := range rt.seams.World.NPCs().All() {
						if n == nil {
							continue
						}
						loc := n.Location()
						if loc.Z != z {
							continue
						}
						dx := loc.X - args.X
						if dx < 0 {
							dx = -dx
						}
						dy := loc.Y - args.Y
						if dy < 0 {
							dy = -dy
						}
						if dx <= radius && dy <= radius {
							out = append(out, n)
						}
					}
					return out
				}
				matches := []*game.NPC{}
				for _, n := range near(maxWander) {
					if args.ID != nil && n.ID != *args.ID {
						continue
					}
					if onTile(n.Location()) || onTile(n.Spawn) {
						matches = append(matches, n)
					}
				}
				if len(matches) == 0 {
					present := []map[string]any{}
					for _, n := range near(2) {
						loc := n.Location()
						present = append(present, map[string]any{"id": n.ID, "x": loc.X, "y": loc.Y})
					}
					if len(present) > 10 {
						present = present[:10]
					}
					rawPresent, _ := json.Marshal(present)
					return nil, fmt.Errorf("No matching NPC on %d,%d,%d; nearby: %s", args.X, args.Y, z, rawPresent)
				}
				spawns, err := readNpcSpawns()
				if err != nil {
					return nil, err
				}
				changed := false
				removed := []map[string]any{}
				for _, n := range matches {
					rt.seams.World.QueueRemoveNPC(n.GetIndex())
					loc := n.Location()
					removed = append(removed, map[string]any{"id": n.ID, "x": loc.X, "y": loc.Y, "z": loc.Z})
					// The file records the spawn tile, not where
					// the NPC has wandered to.
					spawn := n.Spawn
					kept := spawns[:0]
					for _, e := range spawns {
						id, okID := e.intVal("id")
						ex, okX := e.intVal("x")
						ey, okY := e.intVal("y")
						if okID && okX && okY && id == n.ID && ex == spawn.X && ey == spawn.Y && e.levelOr() == spawn.Z {
							changed = true
							continue
						}
						kept = append(kept, e)
					}
					spawns = kept
				}
				if changed {
					if err := writeNpcSpawns(spawns); err != nil {
						return nil, err
					}
				}
				result := map[string]any{"removed": removed, "persisted": changed}
				if !changed {
					result["note"] = "No spawn-file entry covered these; they are gone for this session and return on restart."
				}
				return result, nil
			})
		})

	tool(s, "list_spawned_npcs",
		"NPCs persisted in npc-spawns.json (the file the ?edit editor overlays). Filter by source: agent-mcp entries are this toolset's, others are hand- or capture-made.",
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
				entries, err := readNpcSpawns()
				if err != nil {
					return nil, err
				}
				npcs := []any{}
				for _, e := range entries {
					if args.Source != nil {
						src, ok := e.strVal("source")
						if !ok || src != *args.Source {
							continue
						}
					}
					npcs = append(npcs, e.raw())
				}
				return map[string]any{"count": len(npcs), "npcs": npcs}, nil
			})
		})
}

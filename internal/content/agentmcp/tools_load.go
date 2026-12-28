package agentmcp

// Load tools: load_spawn, load_despawn, load_status
// (Load.AgentMcp.js). Load players are real headless logins
// (not bots — bots skip the per-player paths being measured),
// never saved (the bot-skip-persistence attribute, honoured
// by the save wiring), scattered around a spot and wandering
// on the tick.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

const (
	skipPersistenceAttribute = "bot-skip-persistence"
	loadPassword             = "loadtest"
	maxLoadPlayers           = 2000
	loadLoginBatch           = 25
	loadTileProbes           = 20
)

var loadPrefixPattern = regexp.MustCompile(`^[a-z]{1,6}$`)

// loadEntry is one registered load player (TS loadPlayers
// value): the player plus its spawn spec.
type loadEntry struct {
	player       *game.Player
	x, y, z      int
	radius       int
	wanderChance float64
}

// loadPlayerCount is the registry size (TS loadPlayerCount,
// read by perf_sample).
func (r *runtime) loadPlayerCount() int {
	r.loadMu.Lock()
	defer r.loadMu.Unlock()
	return len(r.loadPlayers)
}

// loadNextIndex is the next free numeric suffix for prefix
// (TS nextIndex): max suffix among registry keys + 1.
func (r *runtime) loadNextIndex(prefix string) int {
	r.loadMu.Lock()
	defer r.loadMu.Unlock()
	index := 0
	for username := range r.loadPlayers {
		if strings.HasPrefix(username, prefix) {
			if n, err := strconv.Atoi(username[len(prefix):]); err == nil && n > index {
				index = n
			}
		}
	}
	return index + 1
}

// loadRandomTile picks an unblocked tile within radius of the
// spot (TS randomTile: 20 probes, centre fallback). Tick
// only (RegionManager reads).
func (r *runtime) loadRandomTile(x, y, z, radius int) game.Location {
	regions := r.seams.World.RegionManager()
	for probe := 0; probe < loadTileProbes; probe++ {
		tile := game.Location{
			X: x + r.loadRand.Intn(radius*2+1) - radius,
			Y: y + r.loadRand.Intn(radius*2+1) - radius,
			Z: z,
		}
		if regions == nil || !regions.Blocked(tile) {
			return tile
		}
	}
	return game.Location{X: x, Y: y, Z: z}
}

// loadOnline reports whether the entry's player is still the
// registered player of that name (TS online()). Tick only.
func (r *runtime) loadOnline(username string, entry *loadEntry) bool {
	return r.seams.World != nil && r.seams.World.PlayerByName(username) == entry.player
}

// wanderStep is the load wander loop (TS wander on a
// tick-rate interval), run at tick start: prune departed
// entries; each idle entry walks to a fresh random tile with
// its wanderChance. Tick only.
func (r *runtime) wanderStep() {
	r.loadMu.Lock()
	if len(r.loadPlayers) == 0 {
		r.loadMu.Unlock()
		return
	}
	entries := make(map[string]*loadEntry, len(r.loadPlayers))
	for name, entry := range r.loadPlayers {
		entries[name] = entry
	}
	r.loadMu.Unlock()

	for username, entry := range entries {
		if !r.loadOnline(username, entry) {
			r.loadMu.Lock()
			if r.loadPlayers[username] == entry {
				delete(r.loadPlayers, username)
			}
			r.loadMu.Unlock()
			continue
		}
		if r.loadRand.Float64() >= entry.wanderChance {
			continue
		}
		if mq := entry.player.MovementQueue(); mq != nil && mq.HasPendingWork() {
			continue
		}
		tile := r.loadRandomTile(entry.x, entry.y, entry.z, entry.radius)
		_ = r.sendPackets(entry.player, []protocol.Packet{buildMovePacket(tile.X, tile.Y, false, 0)})
	}
}

// loadLoginOne logs one load player in and registers it (TS
// loginOne): headless login, skip-persistence attribute,
// scatter to a random tile. Returns "" on success or the
// login error text. Runs on a batch worker goroutine; world
// touches marshal onto the tick.
func (r *runtime) loadLoginOne(username string, spec loadEntry) string {
	if _, err := r.headlessLogin(username, loadPassword); err != nil {
		return err.Error()
	}
	// Settle one tick so the world-add phase has registered
	// the player before findPlayer scans (the login tool's
	// ordering).
	sleepTicks(r.cycle, 1)
	err := r.onTickErr(func() error {
		p, err := r.findPlayer(username)
		if err != nil {
			return err
		}
		p.SetAttribute(skipPersistenceAttribute, true)
		p.SetLocation(r.loadRandomTile(spec.x, spec.y, spec.z, spec.radius))
		spec.player = p
		r.loadMu.Lock()
		r.loadPlayers[username] = &spec
		r.loadMu.Unlock()
		return nil
	})
	if err != nil {
		// Never leave an unregistered load player online: it
		// would be saved on logout (no skip attribute).
		if conn := r.headlessConn(username); conn != nil {
			conn.Close(1000, "load registration failed")
		}
		r.dropHeadless(username)
		return err.Error()
	}
	return ""
}

func registerLoadTools(s *Server) {
	tool(s, "load_spawn",
		"Log in `count` headless real players (named prefix1, prefix2, ...) scattered within `radius` tiles of x/y/z, optionally wandering. They run every per-player hook a real player does, are never saved, and stay until load_despawn. Call repeatedly to add load in several places.",
		schemaObject(map[string]any{
			"count":        schemaInt("Players to log in (1-500)", intPtr(1), intPtr(500)),
			"x":            schemaInt("Scatter centre x", nil, nil),
			"y":            schemaInt("Scatter centre y", nil, nil),
			"z":            schemaInt("Plane (default 0)", intPtr(0), intPtr(3)),
			"radius":       schemaInt("Scatter radius in tiles (default 10)", intPtr(0), intPtr(64)),
			"wanderChance": schemaNumber("Chance per tick that an idle player walks somewhere new; 0 stands still", floatPtr(0), floatPtr(1)),
			"prefix":       schemaString("Username prefix, 1-6 lowercase letters (default \"load\")"),
		}, "count", "x", "y"),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Count        int      `json:"count"`
				X            int      `json:"x"`
				Y            int      `json:"y"`
				Z            *int     `json:"z"`
				Radius       *int     `json:"radius"`
				WanderChance *float64 `json:"wanderChance"`
				Prefix       string   `json:"prefix"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			if args.Count < 1 || args.Count > 500 {
				return nil, fmt.Errorf("count must be between 1 and 500")
			}
			plane := 0
			if args.Z != nil {
				plane = *args.Z
			}
			if plane < 0 || plane > 3 {
				return nil, fmt.Errorf("z must be between 0 and 3")
			}
			radius := 10
			if args.Radius != nil {
				radius = *args.Radius
			}
			if radius < 0 || radius > 64 {
				return nil, fmt.Errorf("radius must be between 0 and 64")
			}
			wanderChance := 0.1
			if args.WanderChance != nil {
				wanderChance = *args.WanderChance
			}
			if wanderChance < 0 || wanderChance > 1 {
				return nil, fmt.Errorf("wanderChance must be between 0 and 1")
			}
			prefix := args.Prefix
			if prefix == "" {
				prefix = "load"
			}
			if !loadPrefixPattern.MatchString(prefix) {
				return nil, fmt.Errorf("prefix must be 1-6 lowercase letters")
			}
			if online := rt.loadPlayerCount(); online+args.Count > maxLoadPlayers {
				return nil, fmt.Errorf("At most %d load players; %d already online", maxLoadPlayers, online)
			}
			if rt.seams.WorldPort == nil || rt.seams.LoginDeps == nil {
				return nil, fmt.Errorf("headless login is not wired")
			}
			spec := loadEntry{x: args.X, y: args.Y, z: plane, radius: radius, wanderChance: wanderChance}
			first := rt.loadNextIndex(prefix)
			var errors []string
			for start := 0; start < args.Count; start += loadLoginBatch {
				end := start + loadLoginBatch
				if end > args.Count {
					end = args.Count
				}
				results := make([]string, end-start)
				var wg sync.WaitGroup
				for i := start; i < end; i++ {
					wg.Add(1)
					go func(slot int, name string) {
						defer wg.Done()
						results[slot] = rt.loadLoginOne(name, spec)
					}(i-start, fmt.Sprintf("%s%d", prefix, first+i))
				}
				wg.Wait()
				for slot, errText := range results {
					if errText != "" {
						errors = append(errors, fmt.Sprintf("%s%d: %s", prefix, first+start+slot, errText))
					}
				}
			}
			shown := errors
			if len(shown) > 5 {
				shown = shown[:5]
			}
			if shown == nil {
				shown = []string{}
			}
			playersOnline, err := valueOnTick(func() (int, error) {
				if rt.seams.World == nil {
					return 0, nil
				}
				return rt.seams.World.Players().Len(), nil
			})
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"spawned":       args.Count - len(errors),
				"failed":        len(errors),
				"errors":        shown,
				"loadPlayers":   rt.loadPlayerCount(),
				"playersOnline": playersOnline,
			}, nil
		})

	tool(s, "load_despawn",
		"Log out load players spawned by load_spawn: those with this prefix, or all of them.",
		schemaObject(map[string]any{
			"prefix": schemaString("Only despawn load players with this prefix (1-6 lowercase letters)"),
		}),
		func(raw json.RawMessage) (any, error) {
			var args struct {
				Prefix string `json:"prefix"`
			}
			if err := parseArgs(raw, &args); err != nil {
				return nil, err
			}
			if args.Prefix != "" && !loadPrefixPattern.MatchString(args.Prefix) {
				return nil, fmt.Errorf("prefix must be 1-6 lowercase letters")
			}
			removed, err := valueOnTick(func() (int, error) {
				rt.loadMu.Lock()
				entries := make(map[string]*loadEntry, len(rt.loadPlayers))
				for name, entry := range rt.loadPlayers {
					entries[name] = entry
				}
				rt.loadMu.Unlock()
				removed := 0
				for username, entry := range entries {
					if args.Prefix != "" && !strings.HasPrefix(username, args.Prefix) {
						continue
					}
					if rt.loadOnline(username, entry) {
						entry.player.RequestLogout()
					}
					rt.loadMu.Lock()
					if rt.loadPlayers[username] == entry {
						delete(rt.loadPlayers, username)
						removed++
					}
					rt.loadMu.Unlock()
					rt.dropHeadless(username)
				}
				return removed, nil
			})
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"removed":     removed,
				"loadPlayers": rt.loadPlayerCount(),
			}, nil
		})

	tool(s, "load_status",
		"How many load players are online, grouped by spawn spot.",
		schemaObject(map[string]any{}),
		func(raw json.RawMessage) (any, error) {
			return valueOnTick(func() (any, error) {
				rt.loadMu.Lock()
				entries := make(map[string]*loadEntry, len(rt.loadPlayers))
				for name, entry := range rt.loadPlayers {
					entries[name] = entry
				}
				rt.loadMu.Unlock()
				spots := map[string]int{}
				total := 0
				for username, entry := range entries {
					if !rt.loadOnline(username, entry) {
						continue
					}
					key := fmt.Sprintf("%d,%d,%d r%d wander=%s",
						entry.x, entry.y, entry.z, entry.radius, jsFormatNumber(entry.wanderChance))
					spots[key]++
					total++
				}
				playersOnline := 0
				if rt.seams.World != nil {
					playersOnline = rt.seams.World.Players().Len()
				}
				return map[string]any{
					"loadPlayers":   total,
					"playersOnline": playersOnline,
					"spots":         spots,
				}, nil
			})
		})
}

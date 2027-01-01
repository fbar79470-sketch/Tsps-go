package smallbatch

// Phase 200 tools: CacheEditorCatalog, CacheEditorAuthoring,
// EditModeApi, ProceduralRegionStream. See batch200.go header.

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// --- CacheEditorCatalog -------------------------------------------------
//
// Read-only cache resources for the editor page. Overlay
// application already happens at boot (ApplyCustomOverlays);
// the login customDefinitions send was missing.

func catalogKinds200() []map[string]any {
	counts := struct{ NPCs, Items, Objects, Seqs int }{}
	if cacheDefs != nil {
		c := cacheDefs.GetCounts()
		counts.NPCs, counts.Items, counts.Objects, counts.Seqs =
			c.NPCs, c.Items, c.Objects, c.Seqs
	}
	return []map[string]any{
		{"kind": "obj", "count": counts.Items},
		{"kind": "npc", "count": counts.NPCs},
		{"kind": "loc", "count": counts.Objects},
		{"kind": "seq", "count": counts.Seqs},
		{"kind": "spotanim", "count": 0},
		{"kind": "varbit", "count": 0},
	}
}

func catalogInspect200(kind string, id int) any {
	if cacheDefs == nil || id < 0 {
		return map[string]any{"error": "no cache definitions loaded"}
	}
	switch kind {
	case "obj", "item":
		if def := cacheDefs.GetItem(id); def != nil {
			return map[string]any{"kind": "obj", "id": id,
				"name": def.Name, "model": def.Model}
		}
	case "npc":
		if def := cacheDefs.GetNpc(id); def != nil {
			return map[string]any{"kind": "npc", "id": id,
				"name": def.Name, "size": def.Size}
		}
	case "loc", "object":
		if def := cacheDefs.GetObject(id); def != nil {
			return map[string]any{"kind": "loc", "id": id,
				"name": def.Name, "category": def.Category}
		}
	case "seq":
		if name, ok, err := cacheDefs.GetSeqName(id); err == nil && ok {
			return map[string]any{"kind": "seq", "id": id, "name": name}
		}
		return map[string]any{"kind": "seq", "id": id}
	}
	return map[string]any{"error": "unknown kind or id"}
}

func catalogSearch200(kind, text string, limit int) []map[string]any {
	hits := []map[string]any{}
	if cacheDefs == nil || text == "" {
		return hits
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	needle := strings.ToLower(text)
	search := func(k string, names map[int]string) {
		ids := make([]int, 0, len(names))
		for id := range names {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		for _, id := range ids {
			if len(hits) >= limit {
				return
			}
			if strings.Contains(strings.ToLower(names[id]), needle) {
				hits = append(hits, map[string]any{
					"kind": k, "id": id, "name": names[id],
				})
			}
		}
	}
	if kind == "" || kind == "obj" || kind == "item" {
		if names, err := cacheDefs.GetObjNames(); err == nil {
			search("obj", names)
		}
	}
	if kind == "" || kind == "npc" {
		if names, err := cacheDefs.GetNpcNames(); err == nil {
			search("npc", names)
		}
	}
	if kind == "" || kind == "loc" || kind == "object" {
		if names, err := cacheDefs.GetLocNames(); err == nil {
			search("loc", names)
		}
	}
	return hits
}

// catalogFields200 is the reference-field table core: fields
// that point at another kind, for picker generation.
func catalogFields200(kind string) []map[string]any {
	switch kind {
	case "obj", "item":
		return []map[string]any{
			{"field": "model", "kind": "model"},
			{"field": "notedId", "kind": "obj"},
			{"field": "placeholderId", "kind": "obj"},
		}
	case "npc":
		return []map[string]any{
			{"field": "models", "kind": "model"},
			{"field": "idleSeqId", "kind": "seq"},
			{"field": "walkSeqId", "kind": "seq"},
		}
	case "loc", "object":
		return []map[string]any{
			{"field": "models", "kind": "model"},
			{"field": "animId", "kind": "seq"},
		}
	}
	return []map[string]any{}
}

func sendCustomDefinitions200(p *game.Player) {
	sender := senderOf200(p)
	if sender == nil {
		return
	}
	rows := []any{}
	if cacheDefs != nil {
		for _, row := range cacheDefs.GetCustomDefinitions() {
			rows = append(rows, map[string]any{
				"kind": row.Kind, "id": row.ID,
				"baseId": row.BaseID, "fields": row.Fields,
			})
		}
	}
	sender.SendContentData("server", []protocol.ContentDataset{
		{Key: "customDefinitions", Rows: rows},
	})
}

var CacheEditorCatalogPlugin = plugins.Plugin{
	Name:        "CacheEditorCatalog",
	Description: "Serves read-only cache data to the cache editor page and applies its saved overlay rows at startup so authored changes are live on the next boot.",
	Register: func(api *plugins.Api) {
		instance.remember("CacheEditorCatalog", api)
		api.RegisterContentEndpoint("cache-editor-tools",
			func(url.Values, []string) any {
				event := map[string]any{"tools": []any{}}
				api.EmitCustomEvent("cache-editor:tools", event)
				return event
			})
		api.RegisterContentEndpoint("cache-kinds",
			func(url.Values, []string) any {
				return map[string]any{"kinds": catalogKinds200()}
			})
		api.RegisterContentEndpoint("cache-custom-models",
			func(url.Values, []string) any {
				// No custom-model pipeline in Go (named gap).
				return map[string]any{"rows": []any{}}
			})
		api.RegisterContentEndpoint("cache-inspect",
			func(query url.Values, _ []string) any {
				id, err := strconv.Atoi(query.Get("id"))
				if query.Get("kind") == "" || err != nil || id < 0 {
					return map[string]any{"error": "Missing or invalid ?kind/?id"}
				}
				return catalogInspect200(query.Get("kind"), id)
			})
		api.RegisterContentEndpoint("cache-search",
			func(query url.Values, _ []string) any {
				limit, _ := strconv.Atoi(query.Get("limit"))
				return map[string]any{"hits": catalogSearch200(
					query.Get("kind"), query.Get("text"), limit)}
			})
		api.RegisterContentEndpoint("cache-fields",
			func(query url.Values, _ []string) any {
				kind := query.Get("kind")
				return map[string]any{"kind": kind,
					"fields": catalogFields200(kind)}
			})
		api.RegisterContentEndpoint("cache-assets",
			func(query url.Values, _ []string) any {
				kind := query.Get("kind")
				// Uploaded-asset library not ported (named
				// gap); the cache index listing is empty here.
				return map[string]any{"kind": kind, "index": nil,
					"total": 0, "offset": 0, "limit": 0,
					"cache": []any{}, "mine": []any{}}
			})
		api.RegisterContentEndpoint("cache-used-by",
			func(query url.Values, _ []string) any {
				// Reverse-reference index not ported (named gap).
				return map[string]any{"hits": []any{}}
			})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil {
				sendCustomDefinitions200(event.Player)
			}
		})
	},
}

// --- CacheEditorAuthoring -----------------------------------------------
//
// Loopback-only writable service, only when explicitly
// enabled (CACHE_EDITOR_ENABLED=1, not browser-host).
// Asset upload/extract/Blender library not ported.

const authoringUploadLimit200 = 3 * 1024 * 1024

func authoringAllowedOrigin200(origin string) bool {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme != "http" {
		return false
	}
	if parsed.Hostname() != "localhost" && parsed.Hostname() != "127.0.0.1" {
		return false
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	return parsed.Port() == port
}

func authoringSnapshot200() map[string]any {
	rows := []any{}
	if cacheDefs != nil {
		for _, row := range cacheDefs.GetCustomDefinitions() {
			rows = append(rows, map[string]any{
				"kind": row.Kind, "id": row.ID,
				"baseId": row.BaseID, "fields": row.Fields,
			})
		}
	}
	return map[string]any{
		"definitions": rows,
		"customItems": customItemRows200(cacheDefs),
	}
}

// authoringSave200 validates an overlay document and writes
// it atomically, but only to CACHE_EDITOR_OVERLAY_FILE when
// set — saving never touches the cache, and without the env
// opt-in the write surface refuses (named gap vs upstream's
// canonical document path).
func authoringSave200(payload map[string]any) (map[string]any, int) {
	rows, ok := payload["definitions"].([]any)
	if !ok {
		return map[string]any{"error": "definitions must be an array"}, 400
	}
	for i, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			return map[string]any{"error": fmt.Sprintf("row %d must be an object", i)}, 400
		}
		if _, ok := row["kind"].(string); !ok {
			return map[string]any{"error": fmt.Sprintf("row %d is missing kind", i)}, 400
		}
		if _, ok := row["id"].(float64); !ok {
			return map[string]any{"error": fmt.Sprintf("row %d is missing id", i)}, 400
		}
	}
	path := os.Getenv("CACHE_EDITOR_OVERLAY_FILE")
	if path == "" {
		return map[string]any{
			"error": "overlay saving needs CACHE_EDITOR_OVERLAY_FILE set",
		}, 501
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return map[string]any{"error": err.Error()}, 400
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return map[string]any{"error": err.Error()}, 500
	}
	if err := os.Rename(tmp, path); err != nil {
		return map[string]any{"error": err.Error()}, 500
	}
	return map[string]any{"saved": len(rows), "restartRequired": true}, 200
}

func authoringHandler200() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if !authoringAllowedOrigin200(origin) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		send := func(status int, value any) {
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(value)
		}
		switch r.URL.Path {
		case "/definitions":
			if r.Method == http.MethodGet {
				send(200, authoringSnapshot200())
				return
			}
			if r.Method != http.MethodPost {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				send(405, map[string]any{"error": "Send JSON"})
				return
			}
			var payload map[string]any
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024*1024))
			if err := decoder.Decode(&payload); err != nil {
				send(400, map[string]any{"error": "Definition is too large or invalid JSON"})
				return
			}
			result, status := authoringSave200(payload)
			send(status, result)
		case "/assets", "/library", "/assets/export", "/extract",
			"/npc-animations", "/animation-bodies":
			// Asset/extract surface not ported (named gap).
			send(501, map[string]any{"error": "not ported in the Go server"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

var authoringOnce200 sync.Once

func startAuthoring200() {
	if os.Getenv("CACHE_EDITOR_ENABLED") != "1" ||
		os.Getenv("BROWSER_HOST") == "1" {
		return
	}
	authoringOnce200.Do(func() {
		wsPort, err := strconv.Atoi(os.Getenv("WEBSOCKET_PORT"))
		if err != nil || wsPort <= 0 {
			wsPort = 43594
		}
		listener, err := net.Listen("tcp",
			fmt.Sprintf("127.0.0.1:%d", wsPort+1101))
		if err != nil {
			fmt.Printf("[cache-editor] Local saving unavailable: %v\n", err)
			return
		}
		fmt.Printf("[cache-editor] Local authoring service :%d\n", wsPort+1101)
		go func() { _ = http.Serve(listener, authoringHandler200()) }()
	})
}

var CacheEditorAuthoringPlugin = plugins.Plugin{
	Name:        "CacheEditorAuthoring",
	Description: "Opens a loopback-only writable service for the cache editor that saves overlay rows and uploads, imports the Blender add-ons' exports and extracts cache models, animations and graphics, only when explicitly enabled for local development.",
	Register: func(api *plugins.Api) {
		instance.remember("CacheEditorAuthoring", api)
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {
			startAuthoring200()
		})
	},
}

// --- EditModeApi --------------------------------------------------------

var (
	editModeMu200      sync.RWMutex
	editModeWorld200   func() map[string]any
	editModeDefsDir200 = filepath.Join("data", "definitions")
)

// SetEditModeProvider installs the world-definition report
// and definitions directory (cmd/server wiring).
func SetEditModeProvider(world func() map[string]any, definitionsDir string) {
	editModeMu200.Lock()
	defer editModeMu200.Unlock()
	editModeWorld200 = world
	if definitionsDir != "" {
		editModeDefsDir200 = definitionsDir
	}
}

func editModeProduction200() bool {
	return os.Getenv("OSRS_PRODUCTION") == "1" ||
		os.Getenv("NODE_ENV") == "production"
}

func editModeResource200(_ url.Values, segments []string) any {
	editModeMu200.RLock()
	world, dir := editModeWorld200, editModeDefsDir200
	editModeMu200.RUnlock()
	if len(segments) == 0 {
		if world != nil {
			return world()
		}
		return map[string]any{}
	}
	if len(segments) != 1 {
		// Landscapes/map-plans/templates/game-warps not
		// ported (named gap).
		return nil
	}
	var file string
	switch segments[0] {
	case "map-save-base":
		return map[string]any{"latest": nil}
	case "map-warps", "ground-items-custom":
		return []any{}
	case "object-spawns":
		file = "object-spawns.json"
	case "npc-spawns":
		file = "npc-spawns.json"
	case "npc-spawns-custom":
		file = "npc-spawns-custom.json"
	default:
		return nil
	}
	data, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		if file == "npc-spawns-custom.json" {
			return []any{}
		}
		return nil
	}
	var value any
	if json.Unmarshal(data, &value) != nil {
		return nil
	}
	return value
}

var EditModeApiPlugin = plugins.Plugin{
	Name:        "EditModeApi",
	Description: "Serves the local map editor read-only world data (zones, object and NPC spawns) over the content API, in development builds only.",
	Register: func(api *plugins.Api) {
		instance.remember("EditModeApi", api)
		if editModeProduction200() {
			return
		}
		api.RegisterContentEndpoint("world", editModeResource200)
	},
}

// --- ProceduralRegionStream ---------------------------------------------
//
// Deterministic seeded generator core (town/house/street/
// terrain layout data) behind the owner commands. Streaming
// generated terrain/object packs to the client is the named
// gap: Go has no pack encoder for generated placements, so
// commands report the generated plan and emit
// procedural-region:generated instead of pretending to stream.

type procBuilding200 struct {
	X, Y, Width, Height, Floors int
	Style                       string
}

type procPlan200 struct {
	RegionX, RegionY int
	Seed             uint32
	Kind             string
	Buildings        []procBuilding200
	Streets          int
	Scenery          int
	Objects          int
}

var (
	procMu200     sync.Mutex
	procPlans200  = map[string]*procPlan200{}
	procStyles200 = []string{"varrock", "falador", "ardougne", "lumbridge"}
	procBiomes200 = []string{"forest", "plains", "desert", "snow", "swamp"}
)

func procSeed200(raw string) uint32 {
	if raw == "" {
		return uint32(rand.Int31())
	}
	if value, err := strconv.ParseUint(raw, 10, 32); err == nil {
		return uint32(value)
	}
	var hash uint32 = 2166136261
	for _, c := range []byte(raw) {
		hash = (hash ^ uint32(c)) * 16777619
	}
	return hash
}

// generateTown200 lays out streets and non-overlapping
// building footprints in a 64x64 region, deterministically
// from the seed.
func generateTown200(regionX, regionY int, seed uint32) *procPlan200 {
	rng := rand.New(rand.NewSource(int64(seed)))
	plan := &procPlan200{
		RegionX: regionX, RegionY: regionY, Seed: seed,
		Kind: "town", Streets: 2 + rng.Intn(3),
	}
	attempts := 0
	for len(plan.Buildings) < 14 && attempts < 300 {
		attempts++
		width := 5 + rng.Intn(8)
		height := 5 + rng.Intn(8)
		x := 2 + rng.Intn(60-width)
		y := 2 + rng.Intn(60-height)
		overlap := false
		for _, other := range plan.Buildings {
			if x < other.X+other.Width+2 && x+width+2 > other.X &&
				y < other.Y+other.Height+2 && y+height+2 > other.Y {
				overlap = true
				break
			}
		}
		if overlap {
			continue
		}
		plan.Buildings = append(plan.Buildings, procBuilding200{
			X: x, Y: y, Width: width, Height: height,
			Floors: 1 + rng.Intn(3),
			Style:  procStyles200[rng.Intn(len(procStyles200))],
		})
	}
	for _, building := range plan.Buildings {
		// Walls around the footprint plus a door and roof.
		plan.Objects += 2*(building.Width+building.Height)*building.Floors + 2
	}
	plan.Scenery = 20 + rng.Intn(60)
	plan.Objects += plan.Scenery
	return plan
}

func generateHouse200(style string, seed uint32) *procPlan200 {
	rng := rand.New(rand.NewSource(int64(seed)))
	width := 7 + rng.Intn(8)
	height := 7 + rng.Intn(8)
	floors := 1 + rng.Intn(3)
	return &procPlan200{
		Seed: seed, Kind: "house",
		Buildings: []procBuilding200{{
			X: 0, Y: 0, Width: width, Height: height,
			Floors: floors, Style: style,
		}},
		Objects: 2*(width+height)*floors + 2,
	}
}

func procStore200(p *game.Player, plan *procPlan200) {
	procMu200.Lock()
	defer procMu200.Unlock()
	procPlans200[strings.ToLower(p.Username)] = plan
}

func procReport200(api *plugins.Api, p *game.Player, plan *procPlan200, label string) {
	procStore200(p, plan)
	if api != nil {
		api.EmitCustomEvent("procedural-region:generated", map[string]any{
			"player": p, "kind": plan.Kind, "seed": plan.Seed,
			"regionX": plan.RegionX, "regionY": plan.RegionY,
			"buildings": len(plan.Buildings), "objects": plan.Objects,
			"streamed": false,
		})
	}
	p.SendMessage(fmt.Sprintf(
		"[proc-region] %s seed=%d buildings=%d streets=%d objects=%d (plan generated; client pack streaming not ported)",
		label, plan.Seed, len(plan.Buildings), plan.Streets, plan.Objects))
}

var ProceduralRegionStreamPlugin = plugins.Plugin{
	Name:        "ProceduralRegionStream",
	Description: "Developer ::procregion command that generates and streams a procedural town of buildings and streets into a map region for the staff member.",
	Register: func(api *plugins.Api) {
		instance.remember("ProceduralRegionStream", api)
		owner := game.RightsOwner
		api.RegisterCommand("procregion", func(event *game.CommandEvent) bool {
			p := event.Player
			if len(event.Parts) < 3 || len(event.Parts) > 4 {
				p.SendMessage("Usage: ::procregion <regionX> <regionY> [seed]")
				return true
			}
			regionX, errX := strconv.Atoi(event.Parts[1])
			regionY, errY := strconv.Atoi(event.Parts[2])
			if errX != nil || errY != nil {
				p.SendMessage("Usage: ::procregion <regionX> <regionY> [seed]")
				return true
			}
			seedRaw := ""
			if len(event.Parts) == 4 {
				seedRaw = event.Parts[3]
			}
			procReport200(api, p,
				generateTown200(regionX, regionY, procSeed200(seedRaw)),
				fmt.Sprintf("town region=%d,%d", regionX, regionY))
			return true
		}, owner, "Load generated region")
		api.RegisterCommand("procregionhere", func(event *game.CommandEvent) bool {
			p := event.Player
			loc := p.Location()
			seedRaw := ""
			if len(event.Parts) > 1 {
				seedRaw = event.Parts[1]
			}
			procReport200(api, p,
				generateTown200(loc.X/64, loc.Y/64, procSeed200(seedRaw)),
				"town here")
			return true
		}, owner, "Generate current region")
		api.RegisterCommand("cleargen", func(event *game.CommandEvent) bool {
			p := event.Player
			procMu200.Lock()
			delete(procPlans200, strings.ToLower(p.Username))
			procMu200.Unlock()
			p.SendMessage("[proc-region] cleargen requested: generated plan cleared.")
			return true
		}, owner, "Clear generated region")
		api.RegisterCommand("procregscan", func(event *game.CommandEvent) bool {
			p := event.Player
			procMu200.Lock()
			plan := procPlans200[strings.ToLower(p.Username)]
			procMu200.Unlock()
			if plan == nil {
				p.SendMessage("[proc-region] structure scan: no generated plan; run ::procregion first.")
				return true
			}
			p.SendMessage(fmt.Sprintf(
				"[proc-region] structure scan kind=%s buildings=%d objects=%d seed=%d",
				plan.Kind, len(plan.Buildings), plan.Objects, plan.Seed))
			return true
		}, owner, "Scan region")
		api.RegisterCommand("procreglearn", func(event *game.CommandEvent) bool {
			p := event.Player
			styles := map[string]bool{}
			procMu200.Lock()
			if plan := procPlans200[strings.ToLower(p.Username)]; plan != nil {
				for _, building := range plan.Buildings {
					styles[building.Style] = true
				}
			}
			procMu200.Unlock()
			p.SendMessage(fmt.Sprintf(
				"[proc-region] learned styles=%d (preset file writing not ported)",
				len(styles)))
			return true
		}, owner, "Learn region style")
		api.RegisterCommand("dumphouse", func(event *game.CommandEvent) bool {
			p := event.Player
			if len(event.Parts) < 2 {
				p.SendMessage("Usage: ::dumphouse <tag> [type]")
				return true
			}
			procMu200.Lock()
			plan := procPlans200[strings.ToLower(p.Username)]
			procMu200.Unlock()
			if plan == nil || len(plan.Buildings) == 0 {
				p.SendMessage("[proc-region] dumphouse failed: no generated house.")
				return true
			}
			house := plan.Buildings[0]
			p.SendMessage(fmt.Sprintf(
				"[proc-region] dumped house %s %dx%d floors=%d objects=%d (file writing not ported)",
				event.Parts[1], house.Width, house.Height, house.Floors, plan.Objects))
			return true
		}, owner, "Save house example")
		api.RegisterCommand("dumpterrain", func(event *game.CommandEvent) bool {
			p := event.Player
			if len(event.Parts) != 2 {
				p.SendMessage("Usage: ::dumpterrain <biome>")
				return true
			}
			biome := strings.ToLower(event.Parts[1])
			known := false
			for _, candidate := range procBiomes200 {
				known = known || candidate == biome
			}
			if !known {
				p.SendMessage("[proc-region] dumpterrain failed: unknown biome " + biome)
				return true
			}
			p.SendMessage(fmt.Sprintf(
				"[proc-region] dumpterrain biome=%s (sample file writing not ported)", biome))
			return true
		}, owner, "Save terrain data")
		api.RegisterCommand("genterrain", func(event *game.CommandEvent) bool {
			p := event.Player
			if len(event.Parts) < 2 || len(event.Parts) > 3 {
				p.SendMessage("Usage: ::genterrain <biome> [seed]")
				return true
			}
			seedRaw := ""
			if len(event.Parts) == 3 {
				seedRaw = event.Parts[2]
			}
			seed := procSeed200(seedRaw)
			rng := rand.New(rand.NewSource(int64(seed)))
			plan := &procPlan200{Seed: seed, Kind: "terrain",
				Scenery: 80 + rng.Intn(200)}
			plan.Objects = plan.Scenery
			procReport200(api, p, plan, "terrain biome="+event.Parts[1])
			return true
		}, owner, "Generate terrain")
		houseCommand := func(label string) func(*game.CommandEvent) bool {
			return func(event *game.CommandEvent) bool {
				p := event.Player
				if len(event.Parts) < 2 {
					p.SendMessage("Usage: ::" + label + " <style> [seed]")
					return true
				}
				seedRaw := ""
				if len(event.Parts) > 2 {
					seedRaw = event.Parts[len(event.Parts)-1]
				}
				procReport200(api, p,
					generateHouse200(event.Parts[1], procSeed200(seedRaw)),
					label+" style="+event.Parts[1])
				return true
			}
		}
		api.RegisterCommand("buildhouse", houseCommand("buildhouse"),
			owner, "Build saved house")
		api.RegisterCommand("genhouse", houseCommand("genhouse"),
			owner, "Generate house")
		api.RegisterCommand("genstreet", func(event *game.CommandEvent) bool {
			p := event.Player
			style := "varrock"
			if len(event.Parts) > 1 {
				style = event.Parts[1]
			}
			seedRaw := ""
			if len(event.Parts) > 2 {
				seedRaw = event.Parts[len(event.Parts)-1]
			}
			seed := procSeed200(seedRaw)
			rng := rand.New(rand.NewSource(int64(seed)))
			houses := 4 + rng.Intn(6)
			plan := &procPlan200{Seed: seed, Kind: "street", Streets: 1}
			for i := 0; i < houses; i++ {
				plan.Buildings = append(plan.Buildings, procBuilding200{
					X: i * 10, Y: 0, Width: 7 + rng.Intn(3),
					Height: 7 + rng.Intn(3), Floors: 1 + rng.Intn(2),
					Style: style,
				})
			}
			for _, building := range plan.Buildings {
				plan.Objects += 2*(building.Width+building.Height)*building.Floors + 2
			}
			procReport200(api, p, plan, "street style="+style)
			return true
		}, owner, "Generate street")
		api.RegisterCommand("checkhouse", func(event *game.CommandEvent) bool {
			p := event.Player
			procMu200.Lock()
			plan := procPlans200[strings.ToLower(p.Username)]
			procMu200.Unlock()
			if plan == nil || len(plan.Buildings) == 0 {
				p.SendMessage("[proc-region] checkhouse failed: no generated house.")
				return true
			}
			house := plan.Buildings[0]
			p.SendMessage(fmt.Sprintf(
				"[proc-region] checkhouse %dx%d bounds=(%d,%d)..(%d,%d)",
				house.Width, house.Height, house.X, house.Y,
				house.X+house.Width-1, house.Y+house.Height-1))
			return true
		}, owner, "Check house bounds")
	},
}

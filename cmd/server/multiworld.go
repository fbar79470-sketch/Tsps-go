package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/config"
	"osrs-go-server/internal/multiworld"
	"osrs-go-server/internal/savesvc"
)

// Phase 175 multiworld wiring. All of it is opt-in: without
// --worlds/--shared-saves (or env equivalents) the server is the
// single-world server it always was.

// multiworldConfig is the resolved multiworld setup for one process.
// accountLeases is the lease contract both backends satisfy:
// shared-dir files (Phase 175) or the save service (Phase 179).
type accountLeases interface {
	Acquire(account string) (release func(), ok bool, err error)
}

type multiworldConfig struct {
	worlds        *multiworld.Config // nil = single world
	self          multiworld.World   // valid when worlds != nil
	sharedDir     string             // "" = per-process saves
	leases        accountLeases
	heartbeatStop chan struct{}
	// saveClient is the Phase 179 central save service client,
	// nil when saves are local/shared-dir. Mutually exclusive
	// with sharedDir.
	saveClient *savesvc.Client
	logger     *log.Logger

	statusMu     sync.Mutex
	statusCache  []multiworld.Status
	statusCached time.Time
}

// resolveMultiworld reads flags/env: --world-id/WORLD_ID,
// --worlds/WORLDS_FILE, --shared-saves/SHARED_SAVES_DIR.
func resolveMultiworld(opts Options) (*multiworldConfig, error) {
	mw := &multiworldConfig{}
	mw.sharedDir = opts.SharedSaves
	if mw.sharedDir == "" {
		mw.sharedDir = os.Getenv("SHARED_SAVES_DIR")
	}
	worldsFile := opts.WorldsFile
	if worldsFile == "" {
		worldsFile = os.Getenv("WORLDS_FILE")
	}
	worldID := opts.WorldID
	if worldID == 0 {
		if raw := os.Getenv("WORLD_ID"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil {
				return nil, fmt.Errorf("WORLD_ID %q: %w", raw, err)
			}
			worldID = n
		}
	}
	if worldsFile != "" {
		cfg, err := multiworld.Load(worldsFile)
		if err != nil {
			return nil, err
		}
		if worldID == 0 {
			worldID = cfg.Worlds[0].ID
		}
		self, ok := cfg.Find(worldID)
		if !ok {
			return nil, fmt.Errorf("multiworld: world id %d not in %s", worldID, worldsFile)
		}
		mw.worlds = cfg
		mw.self = self
	} else if worldID != 0 {
		// A lone world id without a registry still names this
		// world for leases/heartbeats/logs.
		mw.self = multiworld.World{ID: worldID}
	}
	logger := opts.Log
	if logger == nil {
		logger = log.Default()
	}
	mw.logger = logger
	client, err := resolveSaveClient(opts.SaveServerURL, opts.SaveServerToken, logger)
	if err != nil {
		return nil, err
	}
	if client != nil && mw.sharedDir != "" {
		return nil, fmt.Errorf("multiworld: --shared-saves and --save-server-url are alternatives; pick one central-saves backend")
	}
	mw.saveClient = client
	id := mw.self.ID
	if id == 0 {
		id = 1
	}
	if mw.sharedDir != "" {
		abs, err := filepath.Abs(mw.sharedDir)
		if err == nil {
			mw.sharedDir = abs
		}
		mw.leases = multiworld.NewLeaseStore(mw.sharedDir, id)
	} else if client != nil {
		mw.leases = client.Leases(id)
	}
	return mw, nil
}

// applySharedPaths points every save/account path at the shared
// directory, so all world processes read/write one store.
func (mw *multiworldConfig) applySharedPaths(env *config.Env) {
	if mw.sharedDir == "" {
		return
	}
	env.AccountsFile = filepath.Join(mw.sharedDir, "accounts.json")
	env.LegacySaveDir = filepath.Join(mw.sharedDir, "characters")
	env.PlayerSaveDatabasePath = filepath.Join(mw.sharedDir, "players.sqlite")
}

// displayNamesPath resolves the display-names file, shared-aware.
func (mw *multiworldConfig) displayNamesPath(env config.Env) string {
	if mw.sharedDir != "" {
		return filepath.Join(mw.sharedDir, "display-names.json")
	}
	if path := os.Getenv("OSRS_DISPLAY_NAMES_FILE"); path != "" {
		return path
	}
	return filepath.Join(filepath.Dir(env.AccountsFile), "display-names.json")
}

// resolver answers jav_config/worldlist//api/worlds for the full
// world list, or ok=false in single-world mode. loginHost/loginPort
// name where the worldlist URL points (this process by default).
func (mw *multiworldConfig) resolver(revision int) func(string) (string, []byte, bool) {
	if mw.worlds == nil {
		return nil
	}
	return func(url string) (string, []byte, bool) {
		path, _, _ := strings.Cut(url, "?")
		switch path {
		case "/gateway/jav_config.ws":
			return "text/plain; charset=iso-8859-1",
				[]byte(multiworld.JavConfig(mw.self, revision, "", 0)), true
		case "/gateway/worldlist.ws":
			return "application/octet-stream",
				mw.worlds.WorldListBinary(multiworld.Populations(mw.statuses())), true
		case "/api/worlds":
			return "application/json", mw.worlds.WorldsJSONWith(mw.statuses()), true
		}
		return "", nil, false
	}
}

// statuses answers world statuses from the save service when
// configured (cached 5s; a fetch error answers offline rather
// than stalling the worldlist), else from shared-dir heartbeats.
func (mw *multiworldConfig) statuses() []multiworld.Status {
	if mw.saveClient == nil {
		return mw.worlds.Statuses(mw.sharedDir, time.Now())
	}
	mw.statusMu.Lock()
	defer mw.statusMu.Unlock()
	if mw.statusCache != nil && time.Since(mw.statusCached) < 5*time.Second {
		return mw.statusCache
	}
	heartbeats, err := mw.saveClient.Heartbeats()
	if err != nil {
		if mw.logger != nil {
			mw.logger.Printf("[save-server] heartbeats: %v", err)
		}
		return mw.worlds.StatusesWith(nil, time.Now())
	}
	records := make([]multiworld.HeartbeatRecord, 0, len(heartbeats))
	for _, hb := range heartbeats {
		records = append(records, multiworld.HeartbeatRecord{
			ID: hb.WorldID, Players: hb.Players, UpdatedAt: hb.UpdatedAt,
		})
	}
	mw.statusCache = mw.worlds.StatusesWith(records, time.Now())
	mw.statusCached = time.Now()
	return mw.statusCache
}

// startHeartbeat publishes population every 10s: to the save
// service when configured, else to the shared dir.
func (mw *multiworldConfig) startHeartbeat(players func() int, logger *log.Logger) {
	if (mw.sharedDir == "" && mw.saveClient == nil) || mw.self.ID == 0 {
		return
	}
	mw.heartbeatStop = make(chan struct{})
	stop := mw.heartbeatStop
	go func() {
		write := func() {
			var err error
			if mw.saveClient != nil {
				err = mw.saveClient.PutHeartbeat(mw.self.ID, players())
			} else {
				err = multiworld.WriteHeartbeat(mw.sharedDir, mw.self.ID, players(), time.Now())
			}
			if err != nil {
				logger.Printf("[multiworld] heartbeat: %v", err)
			}
		}
		write()
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				write()
			}
		}
	}()
}

func (mw *multiworldConfig) stopHeartbeat() {
	if mw.heartbeatStop != nil {
		close(mw.heartbeatStop)
		mw.heartbeatStop = nil
	}
}

// onlineCount is the adapter's live player count for heartbeats.
func (a *worldAdapter) onlineCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.onlineKeys)
}

// runLoginServer is --login-server mode: only jav_config,
// worldlist, /api/worlds and /healthz, from worlds.json +
// heartbeats. No game world, no cache, no saves.
func runLoginServer(worldsFile, sharedDir, saveServerURL, saveServerToken string, port, revision int, logger *log.Logger) error {
	if worldsFile == "" {
		worldsFile = os.Getenv("WORLDS_FILE")
	}
	if worldsFile == "" {
		return fmt.Errorf("--login-server needs --worlds FILE (or WORLDS_FILE)")
	}
	cfg, err := multiworld.Load(worldsFile)
	if err != nil {
		return err
	}
	if sharedDir == "" {
		sharedDir = os.Getenv("SHARED_SAVES_DIR")
	}
	if port == 0 {
		port = 43595
	}
	client, err := resolveSaveClient(saveServerURL, saveServerToken, logger)
	if err != nil {
		return err
	}
	if client != nil && sharedDir != "" {
		return fmt.Errorf("--login-server: --shared-saves and --save-server-url are alternatives; pick one")
	}
	// jav_config on the login server names the first world as the
	// default (param=12); the client picks from the worldlist.
	mw := &multiworldConfig{worlds: cfg, self: cfg.Worlds[0], sharedDir: sharedDir, saveClient: client, logger: logger}
	resolve := mw.resolver(revision)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		if r.URL.Path == "/healthz" {
			_, _ = w.Write([]byte("ok\n"))
			return
		}
		if ct, body, ok := resolve(r.URL.EscapedPath()); ok {
			w.Header().Set("Content-Type", ct)
			_, _ = w.Write(body)
			return
		}
		http.NotFound(w, r)
	})
	logger.Printf("[login-server] %d worlds, listening on :%d (shared dir %q)", len(cfg.Worlds), port, sharedDir)
	return http.ListenAndServe(fmt.Sprintf(":%d", port), handler)
}

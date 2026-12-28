package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"tsps-go/internal/config"
	"tsps-go/internal/multiworld"
)

// Phase 175 multiworld wiring. All of it is opt-in: without
// --worlds/--shared-saves (or env equivalents) the server is the
// single-world server it always was.

// multiworldConfig is the resolved multiworld setup for one process.
type multiworldConfig struct {
	worlds        *multiworld.Config // nil = single world
	self          multiworld.World   // valid when worlds != nil
	sharedDir     string             // "" = per-process saves
	leases        *multiworld.LeaseStore
	heartbeatStop chan struct{}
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
	if mw.sharedDir != "" {
		abs, err := filepath.Abs(mw.sharedDir)
		if err == nil {
			mw.sharedDir = abs
		}
		id := mw.self.ID
		if id == 0 {
			id = 1
		}
		mw.leases = multiworld.NewLeaseStore(mw.sharedDir, id)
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
	if path := os.Getenv("TSPS_DISPLAY_NAMES_FILE"); path != "" {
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
			statuses := mw.worlds.Statuses(mw.sharedDir, time.Now())
			return "application/octet-stream",
				mw.worlds.WorldListBinary(multiworld.Populations(statuses)), true
		case "/api/worlds":
			return "application/json", mw.worlds.WorldsJSON(mw.sharedDir, time.Now()), true
		}
		return "", nil, false
	}
}

// startHeartbeat publishes population to the shared dir every 10s.
func (mw *multiworldConfig) startHeartbeat(players func() int, logger *log.Logger) {
	if mw.sharedDir == "" || mw.self.ID == 0 {
		return
	}
	mw.heartbeatStop = make(chan struct{})
	stop := mw.heartbeatStop
	go func() {
		write := func() {
			if err := multiworld.WriteHeartbeat(mw.sharedDir, mw.self.ID, players(), time.Now()); err != nil {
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
func runLoginServer(worldsFile, sharedDir string, port, revision int, logger *log.Logger) error {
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
	// jav_config on the login server names the first world as the
	// default (param=12); the client picks from the worldlist.
	mw := &multiworldConfig{worlds: cfg, self: cfg.Worlds[0], sharedDir: sharedDir}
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

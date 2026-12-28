package worldadmin

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"osrs-go-server/internal/plugins"
)

// WorldAdmin is the Go port of the WorldAdmin plugin
// (server/plugins/tools/WorldAdmin.plugin.js + worldadmin/): a
// local web page on its own HTTP listener (default 49600) for
// editing world.json settings and plugin switches, managing
// players, and installing plugin packages. The panel UI is fresh
// Go-served assets written for this port (Tyler's decision: do not
// copy upstream panel assets); routes and flows match upstream.
// Deviations are named in PHASE76_PLAN.md: no GameUpdate countdown
// or auto-restart (apply writes world.local.json and reports
// restartNeeded; experienceMultiplier also live-applies), imported
// plugin JS is stored and catalogued but never executed, and there
// is no Unix-socket shutdown route.

const pluginName = "WorldAdmin"

// Plugin is the hub registration. The listener itself starts from
// Server.Start (StartIfEnabled) once seams are installed, and only
// when the hub loaded this plugin, so a world.local.json switch
// turning WorldAdmin off turns the page off.
var Plugin = plugins.Plugin{
	Name:        pluginName,
	Description: "Local web page for editing world settings and plugin switches.",
	Register:    func(api *plugins.Api) {},
}

func init() {
	plugins.Register(Plugin)
}

// LivePlayer is one online player as the page lists it.
type LivePlayer struct {
	Username string
	Bot      bool
	Rights   int
	Combat   int
	Total    int
}

// SavedPlayer is one saved character: identity, rights, max levels
// (for offline combat/total), and the gameplay save subset the page
// may see (never credentials or login tokens).
type SavedPlayer struct {
	Username  string
	Rights    int
	MaxLevels []int
	Save      map[string]any
}

// Punishment is the ban/mute list seam (persist.Punishment).
type Punishment interface {
	Banned(name string) bool
	Muted(name string) bool
	Ban(name string) error
	Unban(name string) error
	Mute(name string) error
	Unmute(name string) error
}

// Seams are the server capabilities the page needs, installed by
// cmd/server wiring. Nil funcs degrade to empty/false answers so a
// partially wired server still serves the config page.
type Seams struct {
	// DefinitionsDir holds world.json / world.local.json /
	// world-admin.token (data/definitions).
	DefinitionsDir string
	// ImportedDir holds installed plugin packages
	// (data/imported-plugins).
	ImportedDir string
	// Loaded reports whether the hub loaded WorldAdmin.
	Loaded func() bool
	// Catalog returns the compiled-in plugin catalog.
	Catalog func() []plugins.CatalogPlugin
	// LivePlayers snapshots online players (tick-marshaled by wiring).
	LivePlayers func() []LivePlayer
	// Kick requests logout for a live player; false when offline.
	Kick func(name string) bool
	// SetLiveRights changes a live player's rights and persists;
	// found=false when the player is not online.
	SetLiveRights func(name string, rights int) (found bool, err error)
	// SavedPlayers lists saved characters.
	SavedPlayers func() ([]SavedPlayer, error)
	// SaveExists reports whether a character save exists.
	SaveExists func(name string) bool
	// UpdateOfflineRights rewrites an offline save's rights;
	// found=false when no save exists.
	UpdateOfflineRights func(name string, rights int) (found bool, err error)
	Punishment          Punishment
	// JSONSaves reports the json save backend (catalog field).
	JSONSaves bool
	// ApplyLiveXP live-applies a new experienceMultiplier.
	ApplyLiveXP func(rate float64)
	// BotsStatus snapshots PlayerBots runtime state for the
	// Bots tab (JSON-ready); nil hides bot management.
	BotsStatus func() any
	// BotsAction applies one bot panel action
	// (spawn/despawn/behaviour/ai) and returns new status.
	BotsAction func(body map[string]any) (any, error)
	// ImportLostCity converts a LostCity .sav upload and stores it
	// as username's save with a fresh local password (Phase 146).
	// status is the HTTP status to use when err != nil (400 bad
	// file, 409 exists/online); nil hides the import form's route.
	ImportLostCity func(username, password string, data []byte, overwrite bool) (result any, status int, err error)
	// Monitor snapshots game-side facts for the Monitor tab
	// (tick timing, NPC/task counts, gateway sessions); nil
	// leaves those fields zero and the tab runtime-only.
	Monitor func() MonitorInfo
	// NewsList/NewsAdd/NewsDelete back the News tab (Phase 176):
	// posts live in the website news store (data/news) and appear
	// on the public homepage. Nil hides the routes (404).
	NewsList   func() (any, error)
	NewsAdd    func(title, body, author string) (any, error)
	NewsDelete func(id string) error
	// DownloadRelease fetches a plugin release; nil uses GitHub.
	DownloadRelease func(packageID, version string) (pluginRelease, error)
	Logger          *log.Logger
}

var (
	seamsMu sync.RWMutex
	seams   *Seams
)

// SetSeams installs the server seams (cmd/server wiring, once at boot).
func SetSeams(s Seams) {
	seamsMu.Lock()
	defer seamsMu.Unlock()
	seams = &s
}

func currentSeams() *Seams {
	seamsMu.RLock()
	defer seamsMu.RUnlock()
	return seams
}

// Listener is the running admin HTTP listener.
type Listener struct {
	server *http.Server
	addr   string
}

// Addr returns the bound address (host:port).
func (l *Listener) Addr() string { return l.addr }

// Close stops the listener.
func (l *Listener) Close() error {
	listenerMu.Lock()
	if currentListener == l {
		currentListener = nil
	}
	listenerMu.Unlock()
	return l.server.Close()
}

var (
	listenerMu      sync.Mutex
	currentListener *Listener
)

// StartIfEnabled starts the admin listener unless BROWSER_HOST=1,
// seams are absent, or the WorldAdmin plugin is switched off. The
// startup log prints the page URL and where the token is, never the
// token itself.
func StartIfEnabled(logger *log.Logger) (*Listener, error) {
	if os.Getenv("BROWSER_HOST") == "1" {
		return nil, nil
	}
	s := currentSeams()
	if s == nil || (s.Loaded != nil && !s.Loaded()) {
		return nil, nil
	}
	// One admin listener per process: a second Server.Start (tests
	// build several servers) reuses it instead of failing to bind.
	listenerMu.Lock()
	defer listenerMu.Unlock()
	if currentListener != nil {
		return currentListener, nil
	}
	if logger == nil {
		logger = log.Default()
	}
	tokenFile := filepath.Join(s.DefinitionsDir, "world-admin.token")
	access := ResolveAccess(os.Getenv, tokenFile)
	for _, note := range access.Notes {
		logger.Printf("[world-admin] %s", note)
	}
	handler := NewHandler(*s, access)
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	netListener, err := net.Listen("tcp", net.JoinHostPort(access.Host, fmt.Sprint(access.Port)))
	if err != nil {
		return nil, err
	}
	boundPort := netListener.Addr().(*net.TCPAddr).Port
	// Rebuild the handler with the bound port (port 0 in tests /
	// WORLD_ADMIN_PORT=0): cookie name and Host pinning use it.
	access.Port = boundPort
	server.Handler = NewHandler(*s, access)
	go func() {
		if err := server.Serve(netListener); err != nil && err != http.ErrServerClosed {
			logger.Printf("[world-admin] server error: %v", err)
		}
	}()
	logger.Printf("[world-admin] listening on %s:%d", access.Host, boundPort)
	logger.Printf("[world-admin] world config page: %s", startupLinkMessage(boundPort, access.TokenSource, tokenFile))
	currentListener = &Listener{server: server, addr: netListener.Addr().String()}
	return currentListener, nil
}

// startupLinkMessage never contains the token: logs end up in
// server.log and journald.
func startupLinkMessage(port int, tokenSource, tokenFile string) string {
	url := fmt.Sprintf("http://localhost:%d/", port)
	switch tokenSource {
	case "env":
		return url + "?token=<WORLD_ADMIN_TOKEN> (the configured WORLD_ADMIN_TOKEN)"
	case "file":
		shown := tokenFile
		if cwd, err := os.Getwd(); err == nil {
			if rel, err := filepath.Rel(cwd, tokenFile); err == nil {
				shown = filepath.ToSlash(rel)
			}
		}
		return fmt.Sprintf("%s?token=<token from %s>", url, shown)
	default:
		return url + " (the token could not be saved; set WORLD_ADMIN_TOKEN to use the page)"
	}
}

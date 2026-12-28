// Package website is the public game website (Phase 176): an
// OSRS-page-style homepage, highscores from saved characters, news
// posts, and account login/password change tied to the game
// account. It runs in the same binary as the game server, on its
// own HTTP listener alongside WorldAdmin, server-rendered with no
// JavaScript required so it works on a phone browser.
//
// Configuration (env): WEBSITE_PORT (default 8080),
// WEBSITE_BIND (default 127.0.0.1; set 0.0.0.0 to expose),
// WEBSITE=off disables. BROWSER_HOST=1 disables, like WorldAdmin.
// Phase 181: /play serves the built TS browser client from
// WEBSITE_PLAY_DIR (auto-detected otherwise) and the game cache
// from WEBSITE_CACHE_DIR (default caches).
package website

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/persist"
)

// SkillNames are the 24 skill display names in save-array
// (declaration) order, mirroring game equipmentRequirementSkillNames.
var SkillNames = [persist.SkillCount]string{
	"Attack", "Defence", "Strength", "Hitpoints", "Ranged",
	"Prayer", "Magic", "Cooking", "Woodcutting", "Fletching",
	"Fishing", "Firemaking", "Crafting", "Smithing", "Mining",
	"Herblore", "Agility", "Thieving", "Slayer", "Farming",
	"Runecrafting", "Construction", "Hunter", "Sailing",
}

// Seams are the server capabilities the site needs, installed by
// cmd/server wiring. Nil funcs degrade to empty/false answers.
type Seams struct {
	// WorldName is the homepage title (world.json name).
	WorldName string
	// NewsDir holds news posts (data/news).
	NewsDir string
	// PlayersOnline snapshots the live player count.
	PlayersOnline func() int
	// ListSaves lists saved characters for highscores.
	ListSaves func() ([]*persist.PlayerSave, error)
	// LoadSave loads one character save by username.
	LoadSave func(username string) (*persist.PlayerSave, error)
	// SaveSave persists a modified save (password change).
	SaveSave func(save *persist.PlayerSave, reason string) error
	// IsOnline reports whether the character is logged in; a
	// password change is refused while online because the carried
	// save would overwrite it on logout.
	IsOnline func(username string) bool
	Logger   *log.Logger
	// PlayDir is the built browser-client directory served at
	// /play (Phase 181). Empty = WEBSITE_PLAY_DIR env, then
	// auto-detect; no build = setup page at /play/.
	PlayDir string
	// CacheDir is the game cache directory served at
	// /play/caches. Empty = WEBSITE_CACHE_DIR env, then "caches".
	CacheDir string
	// GamePort is this world's WebSocket port, named in the
	// generated /play/servers.json. Zero = 43594.
	GamePort int
	// Worlds is the multiworld registry for world select; empty
	// = single world (WorldName + GamePort).
	Worlds []PlayWorld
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

// News returns the news store for the installed seams (WorldAdmin
// posting delegates here through wiring).
func News() *NewsStore {
	s := currentSeams()
	dir := "data/news"
	if s != nil && s.NewsDir != "" {
		dir = s.NewsDir
	}
	return &NewsStore{Dir: dir}
}

// Listener is the running website HTTP listener.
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

// StartIfEnabled starts the website listener unless WEBSITE=off,
// BROWSER_HOST=1, or seams are absent. One listener per process: a
// second Server.Start reuses it instead of failing to bind.
func StartIfEnabled(logger *log.Logger) (*Listener, error) {
	if os.Getenv("BROWSER_HOST") == "1" || strings.EqualFold(os.Getenv("WEBSITE"), "off") {
		return nil, nil
	}
	s := currentSeams()
	if s == nil {
		return nil, nil
	}
	listenerMu.Lock()
	defer listenerMu.Unlock()
	if currentListener != nil {
		return currentListener, nil
	}
	if logger == nil {
		logger = log.Default()
	}
	host := os.Getenv("WEBSITE_BIND")
	if host == "" {
		host = "127.0.0.1"
	}
	port := 8080
	if raw := os.Getenv("WEBSITE_PORT"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 && parsed <= 65535 {
			port = parsed
		} else {
			logger.Printf("[website] invalid WEBSITE_PORT %q, using %d", raw, port)
		}
	}
	server := &http.Server{
		Handler:           NewHandler(*s),
		ReadHeaderTimeout: 10 * time.Second,
	}
	netListener, err := net.Listen("tcp", net.JoinHostPort(host, fmt.Sprint(port)))
	if err != nil {
		return nil, err
	}
	go func() {
		if err := server.Serve(netListener); err != nil && err != http.ErrServerClosed {
			logger.Printf("[website] server error: %v", err)
		}
	}()
	logger.Printf("[website] listening on %s (set WEBSITE_BIND=0.0.0.0 to expose, WEBSITE=off to disable)", netListener.Addr())
	currentListener = &Listener{server: server, addr: netListener.Addr().String()}
	return currentListener, nil
}

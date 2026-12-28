package website

// Browser client at /play (Phase 181). The TS client is built with
// homepage "/play", so its assets live under /play/static/... and
// it fetches its server list from /play/servers.json and the game
// cache from /play/caches/. This file serves all three from the
// website listener:
//
//   - /play/*           built client assets from PlayDir
//   - /play/servers.json generated world list (world select + WS
//     target), overriding any baked-in file so it names the real
//     game port instead of the client's localhost:43594 default
//   - /play/caches/*    the server cache dir (caches.json + rev dir)
//
// No client or Jagex assets are copied into this repo: PlayDir and
// CacheDir are operator-supplied directories, like caches/ itself.
// With no build configured, /play/ renders setup instructions.

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// PlayWorld is one world-select entry for the browser client.
type PlayWorld struct {
	Name     string
	Host     string // bare host/IP; empty = request Host
	GamePort int
	Members  bool
	Activity string
}

// playDirCandidates are auto-detected when neither the seam nor
// WEBSITE_PLAY_DIR names a build.
var playDirCandidates = []string{
	"client/build",
	"../tsps-main/client/build",
	"play",
}

// resolvePlayDir returns the first candidate that looks like a
// client build (has index.html), or "".
func (h *handler) resolvePlayDir() string {
	if h.playDirResolved {
		return h.playDir
	}
	h.playDirResolved = true
	candidates := playDirCandidates
	if h.seams.PlayDir != "" {
		candidates = []string{h.seams.PlayDir}
	} else if env := os.Getenv("WEBSITE_PLAY_DIR"); env != "" {
		candidates = []string{env}
	}
	for _, dir := range candidates {
		if st, err := os.Stat(filepath.Join(dir, "index.html")); err == nil && !st.IsDir() {
			h.playDir = dir
			return dir
		}
	}
	return ""
}

func (h *handler) resolveCacheDir() string {
	if h.seams.CacheDir != "" {
		return h.seams.CacheDir
	}
	if env := os.Getenv("WEBSITE_CACHE_DIR"); env != "" {
		return env
	}
	return "caches"
}

// playWorlds is the world-select list: multiworld registry when
// wired, else this single world.
func (h *handler) playWorlds() []PlayWorld {
	if len(h.seams.Worlds) > 0 {
		return h.seams.Worlds
	}
	port := h.seams.GamePort
	if port <= 0 {
		port = 43594
	}
	return []PlayWorld{{Name: h.worldName(), GamePort: port}}
}

func requestSecure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func requestHost(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		return r.Host
	}
	return host
}

// serversJSON is the client's server list (config/clientEnv.ts
// ConfiguredServer shape).
func (h *handler) serversJSON(w http.ResponseWriter, r *http.Request) {
	type server struct {
		Name       string `json:"name"`
		Address    string `json:"address"`
		Secure     bool   `json:"secure"`
		MaxPlayers int    `json:"maxPlayers"`
	}
	worlds := h.playWorlds()
	out := make([]server, 0, len(worlds))
	for _, world := range worlds {
		host := world.Host
		if host == "" {
			host = requestHost(r)
		}
		name := world.Name
		if world.Activity != "" && world.Activity != name {
			name = fmt.Sprintf("%s — %s", name, world.Activity)
		}
		if world.Members {
			name += " (members)"
		}
		out = append(out, server{
			Name:       name,
			Address:    net.JoinHostPort(host, fmt.Sprint(world.GamePort)),
			Secure:     requestSecure(r),
			MaxPlayers: 2047,
		})
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-cache")
	_ = json.NewEncoder(w).Encode(out)
}

// play serves /play and everything under it.
func (h *handler) play(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/play" {
		http.Redirect(w, r, "/play/", http.StatusMovedPermanently)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/play/")
	switch {
	case rest == "servers.json":
		h.serversJSON(w, r)
	case rest == "caches" || strings.HasPrefix(rest, "caches/"):
		serveStatic(w, r, h.resolveCacheDir(), strings.TrimPrefix(rest, "caches/"), false)
	default:
		dir := h.resolvePlayDir()
		if dir == "" {
			h.playSetup(w, r)
			return
		}
		serveStatic(w, r, dir, rest, true)
	}
}

// serveStatic serves rel under dir with a traversal guard. With
// spa=true, extensionless paths fall back to index.html (client
// routing); hashed assets under static/ are immutable.
func serveStatic(w http.ResponseWriter, r *http.Request, dir, rel string, spa bool) {
	clean := path.Clean("/" + rel)
	full := filepath.Join(dir, filepath.FromSlash(clean))
	root, err := filepath.Abs(dir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	abs, err := filepath.Abs(full)
	if err != nil || (abs != root && !strings.HasPrefix(abs, root+string(filepath.Separator))) {
		http.NotFound(w, r)
		return
	}
	st, err := os.Stat(abs)
	if err != nil || st.IsDir() {
		if spa && path.Ext(clean) == "" {
			abs = filepath.Join(root, "index.html")
			st, err = os.Stat(abs)
			if err != nil {
				http.NotFound(w, r)
				return
			}
		} else {
			http.NotFound(w, r)
			return
		}
	}
	if strings.HasPrefix(clean, "/static/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeFile(w, r, abs)
}

// playSetup is /play/ when no client build is configured.
func (h *handler) playSetup(w http.ResponseWriter, r *http.Request) {
	var b strings.Builder
	b.WriteString(`<h2>Play in your browser</h2>
<p>The browser client build is not configured on this server yet. Build it from the TS checkout and point the server at it:</p>
<section><p><code>cd client &amp;&amp; yarn build</code></p>
<p>Then start the server with <code>WEBSITE_PLAY_DIR=/path/to/client/build</code> (or place the build at <code>client/build</code> next to the server). The game cache is served from <code>WEBSITE_CACHE_DIR</code> (default <code>caches</code>).</p></section>
<h3>Worlds</h3><div class="scroll"><table><thead><tr><th>World</th><th>WebSocket</th></tr></thead><tbody>`)
	scheme := "ws"
	if requestSecure(r) {
		scheme = "wss"
	}
	for _, world := range h.playWorlds() {
		host := world.Host
		if host == "" {
			host = requestHost(r)
		}
		fmt.Fprintf(&b, `<tr><td>%s</td><td><code>%s://%s</code></td></tr>`,
			template.HTMLEscapeString(world.Name), scheme,
			template.HTMLEscapeString(net.JoinHostPort(host, fmt.Sprint(world.GamePort))))
	}
	b.WriteString(`</tbody></table></div>`)
	h.page(w, r, http.StatusOK, "Play", template.HTML(b.String()))
}

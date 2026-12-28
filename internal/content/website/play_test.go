package website

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func playHandler(t *testing.T, seams Seams) http.Handler {
	t.Helper()
	if seams.WorldName == "" {
		seams.WorldName = "Test World"
	}
	if seams.NewsDir == "" {
		seams.NewsDir = t.TempDir()
	}
	return NewHandler(seams)
}

func getPlay(t *testing.T, h http.Handler, target, host string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if host != "" {
		req.Host = host
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPlayRedirectAndSetupPage(t *testing.T) {
	h := playHandler(t, Seams{PlayDir: filepath.Join(t.TempDir(), "missing"), GamePort: 43596})
	rec := getPlay(t, h, "/play", "192.168.161.129:8080")
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/play/" {
		t.Fatalf("/play = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	rec = getPlay(t, h, "/play/", "192.168.161.129:8080")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "WEBSITE_PLAY_DIR") ||
		!strings.Contains(body, "ws://192.168.161.129:43596") {
		t.Fatalf("setup page = %d\n%s", rec.Code, body)
	}
}

func TestPlayServesBuildAndSpaFallback(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "index.html"), "<html>client</html>")
	writeFile(t, filepath.Join(dir, "static/js/main.abc.js"), "js")
	writeFile(t, filepath.Join(dir, "servers.json"), `[{"name":"baked"}]`)
	h := playHandler(t, Seams{PlayDir: dir, GamePort: 43596})

	if rec := getPlay(t, h, "/play/", "example.test:8080"); !strings.Contains(rec.Body.String(), "client") {
		t.Fatalf("index = %d %s", rec.Code, rec.Body)
	}
	rec := getPlay(t, h, "/play/static/js/main.abc.js", "example.test:8080")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("asset = %d cache=%q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	// SPA route falls back to index; missing asset 404s.
	if rec := getPlay(t, h, "/play/world-1", "example.test:8080"); !strings.Contains(rec.Body.String(), "client") {
		t.Fatalf("spa = %d %s", rec.Code, rec.Body)
	}
	if rec := getPlay(t, h, "/play/static/js/missing.js", "example.test:8080"); rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset = %d", rec.Code)
	}
	// Traversal cannot escape the build dir.
	if rec := getPlay(t, h, "/play/../play.go", "example.test:8080"); strings.Contains(rec.Body.String(), "package website") {
		t.Fatal("traversal leaked source")
	}
}

func TestPlayServersJSONGenerated(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "index.html"), "<html>client</html>")
	writeFile(t, filepath.Join(dir, "servers.json"), `[{"name":"baked","address":"localhost:43594"}]`)
	h := playHandler(t, Seams{
		PlayDir: dir,
		Worlds: []PlayWorld{
			{Name: "World 1", Host: "192.168.1.11", GamePort: 43596, Activity: "Trade"},
			{Name: "World 2", GamePort: 43597, Members: true},
		},
	})
	rec := getPlay(t, h, "/play/servers.json", "play.example.test:8080")
	var servers []struct {
		Name    string `json:"name"`
		Address string `json:"address"`
		Secure  bool   `json:"secure"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &servers); err != nil {
		t.Fatalf("servers.json: %v\n%s", err, rec.Body)
	}
	if len(servers) != 2 || servers[0].Address != "192.168.1.11:43596" ||
		servers[0].Name != "World 1 — Trade" || servers[1].Address != "play.example.test:43597" ||
		servers[1].Name != "World 2 (members)" || servers[0].Secure {
		t.Fatalf("servers = %+v", servers)
	}

	// Single world + forwarded https.
	h = playHandler(t, Seams{PlayDir: dir, GamePort: 43596})
	req := httptest.NewRequest(http.MethodGet, "/play/servers.json", nil)
	req.Host = "example.test"
	req.Header.Set("X-Forwarded-Proto", "https")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), &servers); err != nil || len(servers) != 1 ||
		servers[0].Address != "example.test:43596" || !servers[0].Secure {
		t.Fatalf("single = %+v err=%v", servers, err)
	}
}

func TestPlayCachesServed(t *testing.T) {
	cacheDir := t.TempDir()
	writeFile(t, filepath.Join(cacheDir, "caches.json"), `[{"name":"osrs-242"}]`)
	h := playHandler(t, Seams{PlayDir: filepath.Join(t.TempDir(), "missing"), CacheDir: cacheDir})
	rec := getPlay(t, h, "/play/caches/caches.json", "example.test:8080")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "osrs-242") {
		t.Fatalf("caches.json = %d %s", rec.Code, rec.Body)
	}
	if rec := getPlay(t, h, "/play/caches/nope.json", "example.test:8080"); rec.Code != http.StatusNotFound {
		t.Fatalf("missing cache file = %d", rec.Code)
	}
}

func TestHomeHasPlayLink(t *testing.T) {
	h := playHandler(t, Seams{})
	body := getPlay(t, h, "/", "example.test:8080").Body.String()
	if !strings.Contains(body, `href="/play/"`) {
		t.Fatal("home missing /play/ link")
	}
}

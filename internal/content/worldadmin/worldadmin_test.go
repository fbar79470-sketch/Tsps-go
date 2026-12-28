package worldadmin

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"osrs-go-server/internal/plugins"
)

const testToken = "test-token-1234567890abcd"

type fakePunishment struct {
	banned, muted map[string]bool
}

func (f *fakePunishment) Banned(name string) bool { return f.banned[playerKey(name)] }
func (f *fakePunishment) Muted(name string) bool  { return f.muted[playerKey(name)] }
func (f *fakePunishment) Ban(name string) error   { f.banned[playerKey(name)] = true; return nil }
func (f *fakePunishment) Unban(name string) error { delete(f.banned, playerKey(name)); return nil }
func (f *fakePunishment) Mute(name string) error  { f.muted[playerKey(name)] = true; return nil }
func (f *fakePunishment) Unmute(name string) error {
	delete(f.muted, playerKey(name))
	return nil
}

type fixture struct {
	handler   http.Handler
	defsDir   string
	importDir string
	punish    *fakePunishment
	live      []LivePlayer
	kicked    []string
	liveXP    []float64
	rightsSet map[string]int
	imported  []string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	defs := t.TempDir()
	imported := filepath.Join(t.TempDir(), "imported-plugins")
	world := `{"name":"Test World","description":"","experienceMultiplier":1,"spawn":{"x":3089,"y":3524,"z":0},"zones":[]}`
	if err := os.WriteFile(filepath.Join(defs, "world.json"), []byte(world), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &fixture{
		defsDir: defs, importDir: imported,
		punish:    &fakePunishment{banned: map[string]bool{}, muted: map[string]bool{}},
		rightsSet: map[string]int{},
		live: []LivePlayer{
			{Username: "Alice", Rights: 2, Combat: 100, Total: 1500},
			{Username: "Botty", Bot: true},
		},
	}
	min := 0.0
	exclusive := true
	seams := Seams{
		DefinitionsDir: defs,
		ImportedDir:    imported,
		Loaded:         func() bool { return true },
		Catalog: func() []plugins.CatalogPlugin {
			return []plugins.CatalogPlugin{
				{Name: "WorldAdmin", ID: "WorldAdmin", DefaultEnabled: true, Loaded: true},
				{Name: "Beta", ID: "Beta", DefaultEnabled: true, Loaded: true},
				{Name: "Alpha", ID: "Alpha", DefaultEnabled: true, Loaded: true, DependsOn: []string{"Beta"},
					Config: map[string]plugins.ConfigDeclaration{
						"alpha:rate": {Type: "number", Label: "Rate", Help: "h", Default: 1, HasDefault: true, Min: &min, ExclusiveMin: &exclusive},
					}},
				{Name: "MembersThing", ID: "MembersThing", DefaultEnabled: true, Members: true},
			}
		},
		LivePlayers: func() []LivePlayer { return f.live },
		Kick: func(name string) bool {
			for _, p := range f.live {
				if playerKey(p.Username) == playerKey(name) && !p.Bot {
					f.kicked = append(f.kicked, name)
					return true
				}
			}
			return false
		},
		SetLiveRights: func(name string, rights int) (bool, error) {
			for i, p := range f.live {
				if playerKey(p.Username) == playerKey(name) && !p.Bot {
					f.live[i].Rights = rights
					f.rightsSet[playerKey(name)] = rights
					return true, nil
				}
			}
			return false, nil
		},
		SavedPlayers: func() ([]SavedPlayer, error) {
			return []SavedPlayer{
				{Username: "Alice", Rights: 2, MaxLevels: []int{99, 99, 99, 99, 99, 99, 99, 50},
					Save: map[string]any{"position": map[string]any{"x": 1, "y": 2, "z": 0}}},
				{Username: "Bob", Rights: 0, MaxLevels: []int{1, 1, 1, 10, 1, 1, 1},
					Save: map[string]any{"skills": map[string]any{}}},
			}, nil
		},
		SaveExists: func(name string) bool {
			return playerKey(name) == "alice" || playerKey(name) == "bob"
		},
		UpdateOfflineRights: func(name string, rights int) (bool, error) {
			if playerKey(name) == "bob" {
				f.rightsSet["bob"] = rights
				return true, nil
			}
			return false, nil
		},
		BotsStatus: func() any {
			return map[string]any{"aiEnabled": true, "bots": []any{}}
		},
		BotsAction: func(body map[string]any) (any, error) {
			if body["action"] == "bogus" {
				return nil, fmt.Errorf("unknown action")
			}
			return map[string]any{"ok": true, "action": body["action"]}, nil
		},
		ImportLostCity: func(username, password string, data []byte, overwrite bool) (any, int, error) {
			f.imported = append(f.imported, username)
			if playerKey(username) == "alice" && !overwrite {
				return nil, 409, fmt.Errorf("a save for %s already exists", username)
			}
			if len(data) < 2 || data[0] != 0x20 || data[1] != 0x04 {
				return nil, 400, fmt.Errorf("lostcity: invalid save file (bad magic)")
			}
			return map[string]any{"imported": true, "summary": map[string]any{"username": username}}, 201, nil
		},
		Punishment:  f.punish,
		JSONSaves:   true,
		ApplyLiveXP: func(rate float64) { f.liveXP = append(f.liveXP, rate) },
		Logger:      log.New(io.Discard, "", 0),
	}
	f.handler = NewHandler(seams, Access{Port: 49600, Host: "127.0.0.1", Loopback: true, Token: testToken, TokenSource: "env"})
	return f
}

func (f *fixture) request(t *testing.T, method, path, body, contentType string, auth bool) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, "http://localhost:49600"+path, reader)
	req.Host = "localhost:49600"
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if auth {
		req.Header.Set("Authorization", "Bearer "+testToken)
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return out
}

func TestAuthRejection(t *testing.T) {
	f := newFixture(t)
	if rec := f.request(t, "GET", "/api/catalog", "", "", false); rec.Code != 401 {
		t.Errorf("no token catalog = %d, want 401", rec.Code)
	}
	if rec := f.request(t, "GET", "/api/players", "", "", false); rec.Code != 401 {
		t.Errorf("no token players = %d, want 401", rec.Code)
	}
	req := httptest.NewRequest("GET", "http://localhost:49600/api/catalog", nil)
	req.Host = "localhost:49600"
	req.Header.Set("Authorization", "Bearer wrong-token-wrong-token")
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Errorf("wrong token = %d, want 401", rec.Code)
	}
	// Host pinning (DNS rebinding).
	req = httptest.NewRequest("GET", "http://evil.example:49600/api/catalog", nil)
	req.Host = "evil.example:49600"
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec = httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("bad host = %d, want 403", rec.Code)
	}
	// Login redirect sets the cookie; cookie then authenticates.
	rec = f.request(t, "GET", "/?token="+testToken, "", "", false)
	if rec.Code != 302 || !strings.Contains(rec.Header().Get("Set-Cookie"), "wa_token_49600=") {
		t.Errorf("login = %d cookie %q", rec.Code, rec.Header().Get("Set-Cookie"))
	}
	if rec := f.request(t, "GET", "/?token=nope", "", "", false); rec.Code != 401 {
		t.Errorf("bad login token = %d, want 401", rec.Code)
	}
	req = httptest.NewRequest("GET", "http://localhost:49600/api/catalog", nil)
	req.Host = "localhost:49600"
	req.AddCookie(&http.Cookie{Name: "wa_token_49600", Value: testToken})
	rec = httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Errorf("cookie auth = %d, want 200", rec.Code)
	}
	// Cross-origin write refused.
	req = httptest.NewRequest("POST", "http://localhost:49600/api/cancel", strings.NewReader("{}"))
	req.Host = "localhost:49600"
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://evil.example")
	rec = httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("cross-origin = %d, want 403", rec.Code)
	}
	// Login shell + static assets load unauthenticated; no data.
	if rec := f.request(t, "GET", "/", "", "", false); rec.Code != 200 || !strings.Contains(rec.Body.String(), "osrs-go-server World Admin") {
		t.Errorf("login shell = %d", rec.Code)
	}
	if rec := f.request(t, "GET", "/panel/panel.js", "", "", false); rec.Code != 200 {
		t.Errorf("panel.js = %d", rec.Code)
	}
	if rec := f.request(t, "GET", "/panel/evil.js", "", "", true); rec.Code != 404 {
		t.Errorf("unknown asset = %d, want 404", rec.Code)
	}
	// Security headers, no CORS.
	rec = f.request(t, "GET", "/api/catalog", "", "", true)
	if rec.Header().Get("Access-Control-Allow-Origin") != "" || rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Errorf("headers = %v", rec.Header())
	}
}

func TestResolveAccess(t *testing.T) {
	env := func(values map[string]string) func(string) string {
		return func(key string) string { return values[key] }
	}
	access := ResolveAccess(env(map[string]string{"WORLD_ADMIN_BIND": "0.0.0.0"}), "")
	if access.Host != "127.0.0.1" || len(access.Notes) == 0 {
		t.Errorf("bind without token = %+v", access)
	}
	access = ResolveAccess(env(map[string]string{"WORLD_ADMIN_BIND": "0.0.0.0", "WORLD_ADMIN_TOKEN": "short"}), "")
	if access.Host != "127.0.0.1" {
		t.Errorf("bind with weak token = %+v", access)
	}
	access = ResolveAccess(env(map[string]string{"WORLD_ADMIN_BIND": "0.0.0.0", "WORLD_ADMIN_TOKEN": testToken}), "")
	if access.Host != "0.0.0.0" || access.Loopback {
		t.Errorf("bind with strong token = %+v", access)
	}
	access = ResolveAccess(env(map[string]string{"WT_SLOT": "3", "WORLD_ADMIN_TOKEN": testToken}), "")
	if access.Port != 49603 {
		t.Errorf("slot port = %d", access.Port)
	}
	access = ResolveAccess(env(map[string]string{"WORLD_ADMIN_PORT": "bogus", "WORLD_ADMIN_TOKEN": testToken}), "")
	if access.Port != 49600 {
		t.Errorf("bogus port = %d", access.Port)
	}
	// Token file persists with 0600 and is reused.
	tokenFile := filepath.Join(t.TempDir(), "world-admin.token")
	first := ResolveAccess(env(nil), tokenFile)
	if first.TokenSource != "file" || !tokenPattern.MatchString(first.Token) {
		t.Fatalf("generated token = %+v", first)
	}
	info, err := os.Stat(tokenFile)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("token file mode = %v %v", info, err)
	}
	second := ResolveAccess(env(nil), tokenFile)
	if second.Token != first.Token {
		t.Errorf("token not reused")
	}
}

func TestCatalog(t *testing.T) {
	f := newFixture(t)
	rec := f.request(t, "GET", "/api/catalog", "", "", true)
	if rec.Code != 200 {
		t.Fatalf("catalog = %d %s", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	if body["mode"] != "manual" || body["playerCount"] != float64(1) || body["botCount"] != float64(1) {
		t.Errorf("catalog summary = %v", body)
	}
	countdown := body["countdown"].(map[string]any)
	if countdown["available"] != false {
		t.Errorf("countdown = %v", countdown)
	}
	catalog := body["catalog"].(map[string]any)
	plugins := catalog["plugins"].([]any)
	if len(plugins) != 4 {
		t.Fatalf("plugins = %v", plugins)
	}
	world := catalog["world"].([]any)
	if len(world) != 5 {
		t.Errorf("world options = %d", len(world))
	}
	options := catalog["options"].([]any)
	if len(options) != 1 || options[0].(map[string]any)["key"] != "alpha:rate" {
		t.Errorf("options = %v", options)
	}
	layers := body["layers"].(map[string]any)
	if layers["localExists"] != false || layers["localHash"] != "" {
		t.Errorf("layers = %v", layers)
	}
}

func (f *fixture) apply(t *testing.T, changes string, hash string) *httptest.ResponseRecorder {
	t.Helper()
	body := fmt.Sprintf(`{"changes":%s,"localHash":%q}`, changes, hash)
	return f.request(t, "POST", "/api/apply", body, "application/json", true)
}

func TestPreviewApplyPersistLiveXP(t *testing.T) {
	f := newFixture(t)
	// Preview does not write.
	rec := f.request(t, "POST", "/api/preview",
		`{"changes":{"world":{"experienceMultiplier":5}},"localHash":""}`, "application/json", true)
	if rec.Code != 200 {
		t.Fatalf("preview = %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(f.defsDir, "world.local.json")); !os.IsNotExist(err) {
		t.Errorf("preview wrote the file")
	}
	// Apply XP only: live, no restart.
	rec = f.apply(t, `{"world":{"experienceMultiplier":5}}`, "")
	if rec.Code != 200 {
		t.Fatalf("apply = %d %s", rec.Code, rec.Body.String())
	}
	body := decode(t, rec)
	if body["applied"] != "written" || body["restartNeeded"] != false {
		t.Errorf("apply body = %v", body)
	}
	if len(f.liveXP) != 1 || f.liveXP[0] != 5 {
		t.Errorf("live XP = %v", f.liveXP)
	}
	raw, err := os.ReadFile(filepath.Join(f.defsDir, "world.local.json"))
	if err != nil || !strings.Contains(string(raw), `"experienceMultiplier": 5`) {
		t.Errorf("local file = %s %v", raw, err)
	}
	// Stale hash refused.
	if rec := f.apply(t, `{"world":{"name":"New"}}`, ""); rec.Code != 409 {
		t.Errorf("stale hash = %d, want 409", rec.Code)
	}
	// Fresh hash, name change needs restart.
	l, err := readLayers(f.defsDir)
	if err != nil {
		t.Fatal(err)
	}
	rec = f.apply(t, `{"world":{"name":"New Name"}}`, l.LocalHash)
	body = decode(t, rec)
	if rec.Code != 200 || body["restartNeeded"] != true {
		t.Errorf("name apply = %d %v", rec.Code, body)
	}
	// Resetting XP to shipped removes the local key.
	l, _ = readLayers(f.defsDir)
	rec = f.apply(t, `{"world":{"experienceMultiplier":1}}`, l.LocalHash)
	if rec.Code != 200 {
		t.Fatalf("reset apply = %d %s", rec.Code, rec.Body.String())
	}
	raw, _ = os.ReadFile(filepath.Join(f.defsDir, "world.local.json"))
	if strings.Contains(string(raw), "experienceMultiplier") {
		t.Errorf("reset kept key: %s", raw)
	}
	if len(f.liveXP) != 2 || f.liveXP[1] != 1 {
		t.Errorf("live XP after reset = %v", f.liveXP)
	}
}

func TestApplyValidation(t *testing.T) {
	f := newFixture(t)
	// Invalid XP rate: plan errors, 400, nothing written.
	rec := f.apply(t, `{"world":{"experienceMultiplier":0}}`, "")
	if rec.Code != 400 {
		t.Errorf("bad xp = %d %s", rec.Code, rec.Body.String())
	}
	// Unknown world key rejected at the door.
	if rec := f.apply(t, `{"world":{"zones":[]}}`, ""); rec.Code != 400 {
		t.Errorf("zones key = %d", rec.Code)
	}
	// Forbidden key.
	if rec := f.apply(t, `{"pluginConfig":{"__proto__":1}}`, ""); rec.Code != 400 {
		t.Errorf("proto key = %d", rec.Code)
	}
	// Invalid declared pluginConfig value.
	if rec := f.apply(t, `{"pluginConfig":{"alpha:rate":-1}}`, ""); rec.Code != 400 {
		t.Errorf("bad option = %d %s", rec.Code, rec.Body.String())
	}
	// Undeclared pluginConfig key: warning, kept.
	rec = f.apply(t, `{"pluginConfig":{"mystery:key":1}}`, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "not declared") {
		t.Errorf("undeclared = %d %s", rec.Code, rec.Body.String())
	}
	// Self-off warning.
	l, _ := readLayers(f.defsDir)
	rec = f.request(t, "POST", "/api/preview",
		fmt.Sprintf(`{"changes":{"plugins":{"WorldAdmin":false}},"localHash":%q}`, l.LocalHash),
		"application/json", true)
	if !strings.Contains(rec.Body.String(), "turns off the world config page") {
		t.Errorf("self-off warning missing: %s", rec.Body.String())
	}
	// Dependency cut-off warning: turning Beta off stops Alpha.
	rec = f.request(t, "POST", "/api/preview",
		fmt.Sprintf(`{"changes":{"plugins":{"Beta":false}},"localHash":%q}`, l.LocalHash),
		"application/json", true)
	if !strings.Contains(rec.Body.String(), "also stops plugins that depend on it: Alpha") {
		t.Errorf("dependency warning missing: %s", rec.Body.String())
	}
	// Content type + body size.
	if rec := f.request(t, "POST", "/api/apply", "{}", "text/plain", true); rec.Code != 415 {
		t.Errorf("content type = %d", rec.Code)
	}
	big := `{"changes":{},"localHash":"","pad":"` + strings.Repeat("x", maxBodyBytes) + `"}`
	if rec := f.request(t, "POST", "/api/apply", big, "application/json", true); rec.Code != 413 {
		t.Errorf("oversize = %d", rec.Code)
	}
	// Cancel: no countdown.
	rec = f.request(t, "POST", "/api/cancel", "{}", "application/json", true)
	if decode(t, rec)["cancelled"] != false {
		t.Errorf("cancel = %s", rec.Body.String())
	}
}

func TestApplyLocalError(t *testing.T) {
	f := newFixture(t)
	if err := os.WriteFile(filepath.Join(f.defsDir, "world.local.json"), []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	l, _ := readLayers(f.defsDir)
	if l.LocalError == "" {
		t.Fatal("expected localError")
	}
	if rec := f.apply(t, `{"world":{"name":"X"}}`, l.LocalHash); rec.Code != 409 {
		t.Errorf("apply with broken local = %d", rec.Code)
	}
	rec := f.request(t, "GET", "/api/catalog", "", "", true)
	if !strings.Contains(rec.Body.String(), "localError") {
		t.Errorf("catalog localError missing: %s", rec.Body.String())
	}
}

func TestPlayers(t *testing.T) {
	f := newFixture(t)
	rec := f.request(t, "GET", "/api/players", "", "", true)
	body := decode(t, rec)
	players := body["players"].([]any)
	if len(players) != 2 {
		t.Fatalf("players = %v", players)
	}
	alice := players[0].(map[string]any)
	if alice["online"] != true || alice["combat"] != float64(100) || alice["rights"] != float64(2) {
		t.Errorf("alice = %v", alice)
	}
	bob := players[1].(map[string]any)
	if bob["online"] != false || bob["total"] != float64(16) {
		t.Errorf("bob = %v", bob)
	}
	// Save subset, no credentials.
	rec = f.request(t, "GET", "/api/players/save?name=Alice", "", "", true)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "password") {
		t.Errorf("save = %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.request(t, "GET", "/api/players/save?name=Nobody", "", "", true); rec.Code != 404 {
		t.Errorf("unknown save = %d", rec.Code)
	}
	if rec := f.request(t, "GET", "/api/players/save?name=bad!name", "", "", true); rec.Code != 400 {
		t.Errorf("bad name = %d", rec.Code)
	}
	action := func(name, body string) *httptest.ResponseRecorder {
		return f.request(t, "POST", "/api/players/action?name="+name, body, "application/json", true)
	}
	// Rights live + offline.
	if rec := action("Alice", `{"action":"rights","rights":3}`); rec.Code != 200 || f.rightsSet["alice"] != 3 {
		t.Errorf("live rights = %d %v", rec.Code, f.rightsSet)
	}
	if rec := action("Bob", `{"action":"rights","rights":1}`); rec.Code != 200 || f.rightsSet["bob"] != 1 {
		t.Errorf("offline rights = %d %v", rec.Code, f.rightsSet)
	}
	if rec := action("Bob", `{"action":"rights","rights":9}`); rec.Code != 400 {
		t.Errorf("bad rights = %d", rec.Code)
	}
	// Kick offline 409, online ok.
	if rec := action("Bob", `{"action":"kick"}`); rec.Code != 409 {
		t.Errorf("offline kick = %d", rec.Code)
	}
	// Ban online also kicks; mute toggles.
	if rec := action("Alice", `{"action":"ban","enabled":true}`); rec.Code != 200 || !f.punish.Banned("alice") || len(f.kicked) != 1 {
		t.Errorf("ban = %d kicked=%v", rec.Code, f.kicked)
	}
	if rec := action("Alice", `{"action":"ban","enabled":false}`); rec.Code != 200 || f.punish.Banned("alice") {
		t.Errorf("unban = %d", rec.Code)
	}
	if rec := action("Bob", `{"action":"mute","enabled":true}`); rec.Code != 200 || !f.punish.Muted("bob") {
		t.Errorf("mute = %d", rec.Code)
	}
	if rec := action("Nobody", `{"action":"kick"}`); rec.Code != 404 {
		t.Errorf("unknown action target = %d", rec.Code)
	}
	if rec := action("Bob", `{"action":"teleport"}`); rec.Code != 400 {
		t.Errorf("unknown action = %d", rec.Code)
	}
}

func makeZip(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for name, content := range entries {
		w, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func pluginZip(t *testing.T, id, name, version string) []byte {
	t.Helper()
	manifest := fmt.Sprintf(`{"format":1,"id":%q,"name":%q,"version":%q,"description":"test plugin"}`, id, name, version)
	return makeZip(t, map[string]string{
		"plugin.json":       manifest,
		name + ".plugin.js": "module.exports = { name: '" + name + "', register() {} };",
	})
}

func (f *fixture) importZip(t *testing.T, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("POST", "http://localhost:49600/api/plugins/import", bytes.NewReader(body))
	req.Host = "localhost:49600"
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/zip")
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func TestPluginZipImportDelete(t *testing.T) {
	f := newFixture(t)
	rec := f.importZip(t, pluginZip(t, "cool-plugin", "CoolPlugin", "1.2.3"))
	if rec.Code != 201 {
		t.Fatalf("import = %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(f.importDir, "cool-plugin", "CoolPlugin.plugin.js")); err != nil {
		t.Errorf("stored plugin missing: %v", err)
	}
	// Catalog shows it awaiting load with package id.
	rec = f.request(t, "GET", "/api/catalog", "", "", true)
	if !strings.Contains(rec.Body.String(), `"packageId":"cool-plugin"`) ||
		!strings.Contains(rec.Body.String(), `"awaitingLoad":true`) {
		t.Errorf("catalog imported missing: %s", rec.Body.String())
	}
	// Re-import collides.
	if rec := f.importZip(t, pluginZip(t, "cool-plugin", "CoolPlugin", "1.2.3")); rec.Code != 409 {
		t.Errorf("re-import = %d", rec.Code)
	}
	// Name collision with compiled-in plugin.
	if rec := f.importZip(t, pluginZip(t, "alpha-copy", "Alpha", "1.0.0")); rec.Code != 409 {
		t.Errorf("name collision = %d", rec.Code)
	}
	// Delete, then delete again 404.
	rec = f.request(t, "POST", "/api/plugins/delete", `{"packageId":"cool-plugin"}`, "application/json", true)
	if rec.Code != 200 {
		t.Errorf("delete = %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(f.importDir, "cool-plugin")); !os.IsNotExist(err) {
		t.Errorf("deleted dir remains")
	}
	rec = f.request(t, "POST", "/api/plugins/delete", `{"packageId":"cool-plugin"}`, "application/json", true)
	if rec.Code != 404 {
		t.Errorf("re-delete = %d", rec.Code)
	}
	rec = f.request(t, "POST", "/api/plugins/delete", `{"packageId":"../etc"}`, "application/json", true)
	if rec.Code != 400 {
		t.Errorf("traversal delete = %d", rec.Code)
	}
}

func TestPluginZipSafety(t *testing.T) {
	f := newFixture(t)
	manifest := `{"format":1,"id":"evil","name":"Evil","version":"1.0.0","description":"x"}`
	cases := map[string][]byte{
		"zip-slip":     makeZip(t, map[string]string{"plugin.json": manifest, "../Evil.plugin.js": "x"}),
		"extra entry":  makeZip(t, map[string]string{"plugin.json": manifest, "Evil.plugin.js": "x", "extra.txt": "y"}),
		"missing js":   makeZip(t, map[string]string{"plugin.json": manifest, "Other.plugin.js": "x"}),
		"bad manifest": makeZip(t, map[string]string{"plugin.json": `{"format":2}`, "Evil.plugin.js": "x"}),
		"not a zip":    []byte("hello"),
		"empty entry":  makeZip(t, map[string]string{"plugin.json": manifest, "Evil.plugin.js": ""}),
	}
	for name, body := range cases {
		if rec := f.importZip(t, body); rec.Code != 400 {
			t.Errorf("%s = %d, want 400", name, rec.Code)
		}
	}
	// Nothing escaped into the import dir's parent.
	if _, err := os.Stat(filepath.Join(filepath.Dir(f.importDir), "Evil.plugin.js")); !os.IsNotExist(err) {
		t.Errorf("zip-slip wrote outside")
	}
	// Oversize entry (>1MiB uncompressed) rejected.
	big := makeZip(t, map[string]string{
		"plugin.json":    manifest,
		"Evil.plugin.js": strings.Repeat("x", maxPluginFileBytes+1),
	})
	if rec := f.importZip(t, big); rec.Code != 400 && rec.Code != 413 {
		t.Errorf("oversize entry = %d", rec.Code)
	}
	// Wrong content type.
	req := httptest.NewRequest("POST", "http://localhost:49600/api/plugins/import", strings.NewReader("x"))
	req.Host = "localhost:49600"
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != 415 {
		t.Errorf("import content type = %d", rec.Code)
	}
	// Install validation happens before any network fetch.
	if _, err := downloadPluginRelease("../evil", "1.0.0"); err == nil {
		t.Errorf("bad package id accepted")
	}
	if _, err := downloadPluginRelease("ok-id", "v1"); err == nil {
		t.Errorf("bad version accepted")
	}
}

func TestPluginInstallViaSeam(t *testing.T) {
	f := newFixture(t)
	// Rebuild handler with a fake downloader.
	seams := Seams{
		DefinitionsDir: f.defsDir, ImportedDir: f.importDir,
		Logger: log.New(io.Discard, "", 0),
		DownloadRelease: func(packageID, version string) (pluginRelease, error) {
			return readPluginZip(pluginZip(t, packageID, "Downloaded", version))
		},
	}
	handler := NewHandler(seams, Access{Port: 49600, Host: "127.0.0.1", Loopback: true, Token: testToken})
	req := httptest.NewRequest("POST", "http://localhost:49600/api/plugins/install",
		strings.NewReader(`{"packageId":"downloaded","version":"2.0.0"}`))
	req.Host = "localhost:49600"
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 201 || !strings.Contains(rec.Body.String(), "Downloaded") {
		t.Errorf("install = %d %s", rec.Code, rec.Body.String())
	}
}

func TestBotsRoutes(t *testing.T) {
	f := newFixture(t)
	if rec := f.request(t, "GET", "/api/bots", "", "", false); rec.Code != 401 {
		t.Errorf("no token bots = %d, want 401", rec.Code)
	}
	rec := f.request(t, "GET", "/api/bots", "", "", true)
	if rec.Code != 200 || decode(t, rec)["aiEnabled"] != true {
		t.Fatalf("bots status = %d %s", rec.Code, rec.Body.String())
	}
	rec = f.request(t, "POST", "/api/bots/action", `{"action":"spawn","behaviour":"mining"}`, "application/json", true)
	if rec.Code != 200 || decode(t, rec)["action"] != "spawn" {
		t.Fatalf("bots action = %d %s", rec.Code, rec.Body.String())
	}
	rec = f.request(t, "POST", "/api/bots/action", `{"action":"bogus"}`, "application/json", true)
	if rec.Code != 400 {
		t.Fatalf("bogus bots action = %d, want 400", rec.Code)
	}
}

func TestImportLostCityRoute(t *testing.T) {
	f := newFixture(t)
	// base64 of the 0x2004 magic + padding.
	body := `{"username":"Newguy","password":"fresh","dataBase64":"IAR0ZXN0"}`
	if rec := f.request(t, "POST", "/api/players/import-lostcity", body, "application/json", false); rec.Code != 401 {
		t.Errorf("no token import = %d, want 401", rec.Code)
	}
	rec := f.request(t, "POST", "/api/players/import-lostcity", body, "application/json", true)
	if rec.Code != 201 || decode(t, rec)["imported"] != true {
		t.Fatalf("import = %d %s", rec.Code, rec.Body.String())
	}
	// Existing save without overwrite conflicts; with it, imports.
	conflict := `{"username":"Alice","password":"fresh","dataBase64":"IAR0ZXN0"}`
	if rec := f.request(t, "POST", "/api/players/import-lostcity", conflict, "application/json", true); rec.Code != 409 {
		t.Errorf("existing import = %d, want 409", rec.Code)
	}
	overwrite := `{"username":"Alice","password":"fresh","overwrite":true,"dataBase64":"IAR0ZXN0"}`
	if rec := f.request(t, "POST", "/api/players/import-lostcity", overwrite, "application/json", true); rec.Code != 201 {
		t.Errorf("overwrite import = %d, want 201", rec.Code)
	}
	// Validation: bad name, missing password, bad base64, bad magic.
	for name, bad := range map[string]string{
		"bad name":     `{"username":"../evil","password":"fresh","dataBase64":"IAR0ZXN0"}`,
		"no password":  `{"username":"Newguy","dataBase64":"IAR0ZXN0"}`,
		"bad base64":   `{"username":"Newguy","password":"fresh","dataBase64":"!!!"}`,
		"bad magic":    `{"username":"Newguy","password":"fresh","dataBase64":"aGVsbG8="}`,
		"missing file": `{"username":"Newguy","password":"fresh"}`,
	} {
		if rec := f.request(t, "POST", "/api/players/import-lostcity", bad, "application/json", true); rec.Code != 400 {
			t.Errorf("%s = %d, want 400", name, rec.Code)
		}
	}
}

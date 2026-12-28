package worldadmin

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"osrs-go-server/internal/config"
	"osrs-go-server/internal/plugins"
)

// Routing, body parsing, and input checks: port of
// Http.WorldAdmin.js plus the actions in WorldAdmin.plugin.js and
// the player routes in Players.WorldAdmin.js.

const maxBodyBytes = 1024 * 1024

const selfOffWarning = "This turns off the world config page; you'd need to edit world.local.json by hand to turn it back on."

//go:embed panel.html
var panelHTML []byte

//go:embed panel.js
var panelJS []byte

//go:embed panel.css
var panelCSS []byte

type httpError struct {
	status  int
	message string
}

func (e *httpError) Error() string { return e.message }

type handler struct {
	seams  Seams
	access Access
	logger *log.Logger
}

// NewHandler builds the admin HTTP handler for the given seams and
// resolved access.
func NewHandler(s Seams, access Access) http.Handler {
	logger := s.Logger
	if logger == nil {
		logger = log.Default()
	}
	return &handler{seams: s, access: access, logger: logger}
}

func sendJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func sendBytes(w http.ResponseWriter, status int, body []byte, contentType string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (h *handler) fail(w http.ResponseWriter, err error) {
	if he, ok := err.(*httpError); ok {
		sendJSON(w, he.status, map[string]any{"error": he.message})
		return
	}
	h.logger.Printf("[world-admin] request failed: %v", err)
	sendJSON(w, 500, map[string]any{"error": "Internal error; see the server log"})
}

var forbiddenKeys = map[string]bool{"__proto__": true, "constructor": true, "prototype": true}

func rejectForbiddenKeys(value any, where string) error {
	switch v := value.(type) {
	case []any:
		for i, item := range v {
			if err := rejectForbiddenKeys(item, fmt.Sprintf("%s[%d]", where, i)); err != nil {
				return err
			}
		}
	case map[string]any:
		for key, item := range v {
			if forbiddenKeys[key] {
				return &httpError{400, fmt.Sprintf("key %q is not allowed (%s)", key, where)}
			}
			if err := rejectForbiddenKeys(item, where+"."+key); err != nil {
				return err
			}
		}
	}
	return nil
}

func readBody(r *http.Request) ([]byte, error) {
	if r.ContentLength > maxBodyBytes {
		return nil, &httpError{413, "request body too large"}
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBodyBytes {
		return nil, &httpError{413, "request body too large"}
	}
	return body, nil
}

func readJSON(r *http.Request) (map[string]any, error) {
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
	if contentType != "application/json" {
		return nil, &httpError{415, "Content-Type must be application/json"}
	}
	body, err := readBody(r)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return map[string]any{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, &httpError{400, "body is not valid JSON"}
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return nil, &httpError{400, "body must be an object"}
	}
	if err := rejectForbiddenKeys(obj, "body"); err != nil {
		return nil, err
	}
	return obj, nil
}

// checkChanges validates the changes shape: only the three
// sections, plain objects, world keys only declared settings.
func checkChanges(changes any) (map[string]any, error) {
	obj, ok := changes.(map[string]any)
	if !ok {
		return nil, &httpError{400, "changes must be an object"}
	}
	if err := rejectForbiddenKeys(obj, "changes"); err != nil {
		return nil, err
	}
	for section, sectionValue := range obj {
		if section != "world" && section != "plugins" && section != "pluginConfig" {
			return nil, &httpError{400, fmt.Sprintf("changes.%s is not a known section", section)}
		}
		if _, ok := sectionValue.(map[string]any); !ok {
			return nil, &httpError{400, fmt.Sprintf("changes.%s must be an object", section)}
		}
	}
	for key := range plainObject(obj["world"]) {
		if _, ok := worldSettingDeclarations[key]; !ok {
			return nil, &httpError{400, fmt.Sprintf("changes.world.%s is not a world setting", key)}
		}
	}
	return obj, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !hostAllowed(r, h.access.Port, h.access.Loopback) {
		sendJSON(w, 403, map[string]any{"error": "Host not allowed"})
		return
	}
	// Login redirect: ?token= sets the cookie (upstream). The bare
	// page without a token serves the static login shell instead of
	// upstream's 401 (named deviation); it carries no data, and
	// every API/asset route below still requires the token.
	if r.Method == http.MethodGet && r.URL.Path == "/" && r.URL.Query().Has("token") {
		if !tokenMatches(r.URL.Query().Get("token"), h.access.Token) {
			sendJSON(w, 401, map[string]any{"error": "Unauthorized"})
			return
		}
		w.Header().Set("Location", "/")
		w.Header().Set("Set-Cookie", sessionCookie(h.access.Token, h.access.Port))
		sendBytes(w, http.StatusFound, nil, "text/plain; charset=utf-8")
		return
	}
	if r.Method == http.MethodGet && r.URL.Path == "/" && !hasToken(r, h.access.Token, h.access.Port) {
		sendBytes(w, 200, panelHTML, "text/html; charset=utf-8")
		return
	}
	// The fresh panel's static assets carry no data and must load
	// for the login shell; upstream required the token for assets
	// too (named deviation). Every API route still requires it.
	if r.Method == http.MethodGet && (r.URL.Path == "/panel/panel.js" || r.URL.Path == "/panel/panel.css") {
		if r.URL.Path == "/panel/panel.js" {
			sendBytes(w, 200, panelJS, "application/javascript; charset=utf-8")
		} else {
			sendBytes(w, 200, panelCSS, "text/css; charset=utf-8")
		}
		return
	}
	if !hasToken(r, h.access.Token, h.access.Port) {
		sendJSON(w, 401, map[string]any{"error": "Unauthorized"})
		return
	}
	if err := h.route(w, r); err != nil {
		h.fail(w, err)
	}
}

func methodNotAllowed() error { return &httpError{405, "Method not allowed"} }

func (h *handler) route(w http.ResponseWriter, r *http.Request) error {
	switch r.URL.Path {
	case "/":
		if r.Method != http.MethodGet {
			return methodNotAllowed()
		}
		sendBytes(w, 200, panelHTML, "text/html; charset=utf-8")
		return nil
	case "/panel/panel.js":
		if r.Method != http.MethodGet {
			return methodNotAllowed()
		}
		sendBytes(w, 200, panelJS, "application/javascript; charset=utf-8")
		return nil
	case "/panel/panel.css":
		if r.Method != http.MethodGet {
			return methodNotAllowed()
		}
		sendBytes(w, 200, panelCSS, "text/css; charset=utf-8")
		return nil
	case "/api/catalog":
		if r.Method != http.MethodGet {
			return methodNotAllowed()
		}
		return h.catalogAction(w)
	case "/api/news":
		return h.newsRoutes(w, r)
	case "/api/monitor":
		if r.Method != http.MethodGet {
			return methodNotAllowed()
		}
		return h.monitorAction(w)
	case "/api/players", "/api/players/save", "/api/players/action":
		return h.playerRoutes(w, r)
	case "/api/players/import-lostcity":
		if r.Method != http.MethodPost {
			return methodNotAllowed()
		}
		if !originAllowed(r) {
			return &httpError{403, "Cross-origin request refused"}
		}
		if h.seams.ImportLostCity == nil {
			return &httpError{404, "LostCity import is not wired"}
		}
		body, err := readJSON(r)
		if err != nil {
			return err
		}
		username, _ := body["username"].(string)
		if !usernamePattern.MatchString(username) {
			return &httpError{400, "Invalid player name."}
		}
		password, _ := body["password"].(string)
		if password == "" || len(password) > 64 {
			return &httpError{400, "Set a fresh local password (1-64 characters); the LostCity file carries none."}
		}
		encoded, _ := body["dataBase64"].(string)
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(data) == 0 {
			return &httpError{400, "Select a LostCity .sav file."}
		}
		overwrite, _ := body["overwrite"].(bool)
		result, status, err := h.seams.ImportLostCity(username, password, data, overwrite)
		if err != nil {
			if status < 400 || status > 599 {
				status = 400
			}
			return &httpError{status, err.Error()}
		}
		h.logger.Printf("[world-admin] LostCity save imported for %s (overwrite=%v)", username, overwrite)
		sendJSON(w, 201, result)
		return nil
	case "/api/bots":
		if r.Method != http.MethodGet {
			return methodNotAllowed()
		}
		if h.seams.BotsStatus == nil {
			return &httpError{404, "Bot management is not wired"}
		}
		sendJSON(w, 200, h.seams.BotsStatus())
		return nil
	case "/api/bots/action":
		if r.Method != http.MethodPost {
			return methodNotAllowed()
		}
		if !originAllowed(r) {
			return &httpError{403, "Cross-origin request refused"}
		}
		if h.seams.BotsAction == nil {
			return &httpError{404, "Bot management is not wired"}
		}
		body, err := readJSON(r)
		if err != nil {
			return err
		}
		status, err := h.seams.BotsAction(body)
		if err != nil {
			return &httpError{400, err.Error()}
		}
		sendJSON(w, 200, status)
		return nil
	case "/api/plugins/import":
		if r.Method != http.MethodPost {
			return methodNotAllowed()
		}
		if !originAllowed(r) {
			return &httpError{403, "Cross-origin request refused"}
		}
		if r.Header.Get("Content-Type") != "application/zip" {
			return &httpError{415, "Select a plugin ZIP."}
		}
		body, err := readBody(r)
		if err != nil {
			return err
		}
		release, err := readPluginZip(body)
		if err != nil {
			return err
		}
		return h.installRelease(w, release)
	case "/api/plugins/install", "/api/plugins/delete":
		if r.Method != http.MethodPost {
			return methodNotAllowed()
		}
		if !originAllowed(r) {
			return &httpError{403, "Cross-origin request refused"}
		}
		body, err := readJSON(r)
		if err != nil {
			return err
		}
		if r.URL.Path == "/api/plugins/delete" {
			packageID, _ := body["packageId"].(string)
			if err := deletePluginZip(h.seams.ImportedDir, packageID); err != nil {
				return err
			}
			sendJSON(w, 200, map[string]any{"deleted": true})
			return nil
		}
		packageID, _ := body["packageId"].(string)
		version, _ := body["version"].(string)
		download := h.seams.DownloadRelease
		if download == nil {
			download = downloadPluginRelease
		}
		release, err := download(packageID, version)
		if err != nil {
			return err
		}
		return h.installRelease(w, release)
	case "/api/preview", "/api/apply", "/api/cancel":
		if r.Method != http.MethodPost {
			return methodNotAllowed()
		}
		if !originAllowed(r) {
			return &httpError{403, "Cross-origin request refused"}
		}
		body, err := readJSON(r)
		if err != nil {
			return err
		}
		if r.URL.Path == "/api/cancel" {
			// No countdown exists to cancel (named deviation).
			sendJSON(w, 200, map[string]any{"cancelled": false})
			return nil
		}
		changes, err := checkChanges(body["changes"])
		if err != nil {
			return err
		}
		localHash, ok := body["localHash"].(string)
		if !ok {
			return &httpError{400, "localHash must be a string"}
		}
		if r.URL.Path == "/api/preview" {
			l, err := readLayers(h.seams.DefinitionsDir)
			if err != nil {
				return err
			}
			sendJSON(w, 200, h.planFor(l, changes))
			return nil
		}
		return h.applyAction(w, changes, localHash, body["seconds"])
	default:
		return &httpError{404, "Not found"}
	}
}

// catalogEntries merges compiled-in plugins with imported packages.
func (h *handler) catalogEntries() []catalogEntry {
	var entries []catalogEntry
	if h.seams.Catalog != nil {
		for _, p := range h.seams.Catalog() {
			entries = append(entries, catalogEntry{
				Name: p.Name, ID: p.ID, Description: p.Description,
				Area: "content", File: p.ID, Members: p.Members,
				DependsOn: p.DependsOn, DefaultEnabled: p.DefaultEnabled,
				Loaded: p.Loaded, Config: p.Config,
			})
		}
	}
	entries = append(entries, importedPlugins(h.seams.ImportedDir)...)
	return entries
}

// planFor is the store plan plus the self-off warning.
func (h *handler) planFor(l layers, changes map[string]any) configPlan {
	plan := planChanges(l, changes, h.catalogEntries())
	switchedTo, ok := plainObject(plan.NextLocal["plugins"])[pluginName]
	if !ok {
		switchedTo = plainObject(l.Shipped["plugins"])[pluginName]
	}
	if switchedTo == false {
		plan.Warnings = append(plan.Warnings, selfOffWarning)
	}
	return plan
}

func clientToolURL(flag string) any {
	port := 3000
	if raw := os.Getenv("PORT"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 65535 {
			return nil
		}
		port = parsed
	}
	return fmt.Sprintf("http://localhost:%d/?%s=1", port, flag)
}

func (h *handler) catalogAction(w http.ResponseWriter) error {
	l, err := readLayers(h.seams.DefinitionsDir)
	if err != nil {
		return err
	}
	entries := h.catalogEntries()
	merged, _ := config.MergeWorldLayers(l.Shipped, l.Local)
	enabled := enabledSet(entries, merged)
	// Loaded recomputed as upstream catalog does: enabled, not
	// members-gated, deps loaded (fixpoint). Compiled-in plugins
	// that actually loaded at boot keep Loaded from the hub when
	// the merged config still enables them; a switch flipped since
	// boot shows enabled!=loaded until restart, which is the truth
	// the page needs. Imported packages are never loaded.
	membersWorld := membersWorldOf(merged)
	loadedNames := map[string]bool{}
	for progress := true; progress; {
		progress = false
		for _, e := range entries {
			if loadedNames[e.Name] || e.AwaitingLoad || !enabled[e.Name] || (!membersWorld && e.Members) {
				continue
			}
			depsLoaded := true
			for _, dep := range e.DependsOn {
				if !loadedNames[dep] {
					depsLoaded = false
					break
				}
			}
			if depsLoaded {
				loadedNames[e.Name] = true
				progress = true
			}
		}
	}
	shippedSwitches := map[string]bool{}
	for name, value := range plainObject(l.Shipped["plugins"]) {
		if b, ok := value.(bool); ok {
			shippedSwitches[plugins.NormalizeName(name)] = b
		}
	}
	localPlugins := plainObject(l.Local["plugins"])
	pluginRows := make([]any, 0, len(entries))
	for _, e := range entries {
		row := map[string]any{
			"name": e.Name, "file": e.File, "area": e.Area,
			"members": e.Members, "dependsOn": nonNilStrings(e.DependsOn),
			"defaultEnabled": e.DefaultEnabled, "enabled": enabled[e.Name],
			"loaded": loadedNames[e.Name],
		}
		if e.Description != "" {
			row["description"] = e.Description
		}
		if shipped, ok := shippedSwitches[plugins.NormalizeName(e.Name)]; ok {
			row["shippedSwitch"] = shipped
		} else if shipped, ok := shippedSwitches[plugins.NormalizeName(e.ID)]; ok {
			row["shippedSwitch"] = shipped
		}
		if local, ok := localPlugins[e.Name].(bool); ok {
			row["localSwitch"] = local
		}
		if e.AwaitingLoad {
			row["awaitingLoad"] = true
		}
		if e.PackageID != "" {
			row["packageId"] = e.PackageID
		}
		pluginRows = append(pluginRows, row)
	}
	// Options with shipped/local values.
	shippedConfig := plainObject(l.Shipped["pluginConfig"])
	localConfig := plainObject(l.Local["pluginConfig"])
	loadedByName := loadedNames
	optionRows := []any{}
	declared := optionDecls(entries)
	optionKeys := make([]string, 0, len(declared))
	for key := range declared {
		optionKeys = append(optionKeys, key)
	}
	sort.Strings(optionKeys)
	for _, key := range optionKeys {
		option := declared[key]
		row := map[string]any{
			"key": key, "owner": option.owner, "decl": declJSON(option.decl),
			"ownerEnabled": loadedByName[option.owner],
		}
		if v, ok := shippedConfig[key]; ok {
			row["shipped"] = v
		}
		if v, ok := localConfig[key]; ok {
			row["local"] = v
		}
		optionRows = append(optionRows, row)
	}
	worldRows := make([]any, 0, len(worldSettingOrder))
	for _, key := range worldSettingOrder {
		row := map[string]any{
			"key": key, "owner": "world", "decl": declJSON(worldSettingDeclarations[key]),
			"ownerEnabled": true,
		}
		if v, ok := l.Shipped[key]; ok {
			row["shipped"] = v
		}
		if v, ok := l.Local[key]; ok {
			row["local"] = v
		}
		worldRows = append(worldRows, row)
	}
	layersSummary := map[string]any{"localHash": l.LocalHash, "localExists": l.LocalExists}
	if l.LocalError != "" {
		layersSummary["localError"] = l.LocalError
	}
	players, bots := 0, 0
	if h.seams.LivePlayers != nil {
		for _, p := range h.seams.LivePlayers() {
			if p.Bot {
				bots++
			} else {
				players++
			}
		}
	}
	sendJSON(w, 200, map[string]any{
		"catalog": map[string]any{
			"plugins": pluginRows, "options": optionRows,
			"world": worldRows, "membersWorld": membersWorld,
		},
		"layers":          layersSummary,
		"cacheEditorUrl":  clientToolURL("cache"),
		"mapEditorUrl":    clientToolURL("edit"),
		"mode":            "manual",
		"onlinePlayers":   players + bots,
		"playerCount":     players,
		"botCount":        bots,
		"playerProfile":   "main",
		"jsonPlayerSaves": h.seams.JSONSaves,
		"countdown": map[string]any{
			"remainingSeconds": 0, "scheduled": false, "available": false,
		},
		"pending":     nil,
		"lastFailure": nil,
	})
	return nil
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// applyAction writes world.local.json (manual mode; the countdown /
// auto-restart deviation is named in the plan). The
// experienceMultiplier live-applies; every other diff needs restart.
func (h *handler) applyAction(w http.ResponseWriter, changes map[string]any, localHash string, secondsValue any) error {
	seconds := 60
	if secondsValue != nil {
		n, ok := jsonNumberInt(secondsValue)
		if !ok {
			return &httpError{400, "seconds must be a whole number from 1 to 86400"}
		}
		seconds = n
	}
	if seconds <= 0 || seconds > 86400 {
		return &httpError{400, "seconds must be a whole number from 1 to 86400"}
	}
	l, err := readLayers(h.seams.DefinitionsDir)
	if err != nil {
		return err
	}
	if l.LocalError != "" {
		return &httpError{409, fmt.Sprintf("world.local.json does not parse (%s); fix it by hand first", l.LocalError)}
	}
	if localHash != l.LocalHash {
		return &httpError{409, "world.local.json changed since you loaded it; reload the page"}
	}
	plan := h.planFor(l, changes)
	if len(plan.Errors) > 0 {
		sendJSON(w, 400, plan)
		return nil
	}
	if err := writeLocal(h.seams.DefinitionsDir, plan.NextLocal, l.LocalHash); err != nil {
		if strings.Contains(err.Error(), "changed since loaded") || strings.Contains(err.Error(), "fix it by hand") {
			return &httpError{409, err.Error()}
		}
		return err
	}
	liveApplied := []string{}
	restartNeeded := false
	for _, diff := range plan.Diff {
		if diff.Path == "experienceMultiplier" {
			if h.seams.ApplyLiveXP != nil {
				merged, _ := config.MergeWorldLayers(l.Shipped, plan.NextLocal)
				h.seams.ApplyLiveXP(mergedExperienceMultiplier(merged))
				liveApplied = append(liveApplied, "experienceMultiplier")
			} else {
				restartNeeded = true
			}
		} else {
			restartNeeded = true
		}
	}
	h.logger.Printf("[world-admin] world.local.json written; restartNeeded=%v liveApplied=%v", restartNeeded, liveApplied)
	sendJSON(w, 200, map[string]any{
		"applied": "written", "restartNeeded": restartNeeded,
		"liveApplied": liveApplied, "plan": plan,
	})
	return nil
}

func jsonNumberInt(value any) (int, bool) {
	switch v := value.(type) {
	case json.Number:
		f, err := v.Float64()
		if err != nil || math.Trunc(f) != f {
			return 0, false
		}
		return int(f), true
	case float64:
		if math.Trunc(v) != v {
			return 0, false
		}
		return int(v), true
	}
	return 0, false
}

func (h *handler) installRelease(w http.ResponseWriter, release pluginRelease) error {
	var existing []string
	for _, e := range h.catalogEntries() {
		existing = append(existing, e.Name, e.ID)
	}
	if err := savePluginZip(h.seams.ImportedDir, release, existing); err != nil {
		return err
	}
	sendJSON(w, 201, map[string]any{"name": release.Manifest.Name, "version": release.Manifest.Version})
	return nil
}

// --- Players (Players.WorldAdmin.js) ---

var usernamePattern = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9 _-]{0,19}$`)

func playerKey(name string) string {
	return strings.ToLower(strings.ReplaceAll(name, "_", " "))
}

func offlineLevels(maxLevels []int) (combat, total int, ok bool) {
	if len(maxLevels) < 7 {
		return 0, 0, false
	}
	attack, defence, strength := maxLevels[0], maxLevels[1], maxLevels[2]
	hitpoints, ranged, prayer, magic := maxLevels[3], maxLevels[4], maxLevels[5], maxLevels[6]
	base := float64(defence+hitpoints+prayer/2) / 4
	style := math.Max(float64(attack+strength),
		math.Max(math.Floor(float64(ranged)*1.5), math.Floor(float64(magic)*1.5)))
	combat = int(math.Floor(base + 0.325*style))
	for _, level := range maxLevels {
		total += level
	}
	return combat, total, true
}

func (h *handler) playerRoutes(w http.ResponseWriter, r *http.Request) error {
	name := r.URL.Query().Get("name")
	live := map[string]LivePlayer{}
	if h.seams.LivePlayers != nil {
		for _, p := range h.seams.LivePlayers() {
			if !p.Bot {
				live[playerKey(p.Username)] = p
			}
		}
	}
	if r.URL.Path == "/api/players/action" {
		if r.Method != http.MethodPost {
			return methodNotAllowed()
		}
		if !originAllowed(r) {
			return &httpError{403, "Cross-origin request refused"}
		}
		if !usernamePattern.MatchString(name) {
			return &httpError{400, "Invalid player name."}
		}
		body, err := readJSON(r)
		if err != nil {
			return err
		}
		_, online := live[playerKey(name)]
		exists := online || (h.seams.SaveExists != nil && h.seams.SaveExists(name))
		if !exists {
			return &httpError{404, "Player not found."}
		}
		action, _ := body["action"].(string)
		switch action {
		case "rights":
			rights, ok := jsonNumberInt(body["rights"])
			if !ok || rights < 0 || rights > 4 {
				return &httpError{400, "Invalid player rights."}
			}
			if online && h.seams.SetLiveRights != nil {
				found, err := h.seams.SetLiveRights(name, rights)
				if err != nil {
					return err
				}
				if !found {
					return &httpError{404, "Player save not found."}
				}
			} else if h.seams.UpdateOfflineRights != nil {
				found, err := h.seams.UpdateOfflineRights(name, rights)
				if err != nil {
					return err
				}
				if !found {
					return &httpError{404, "Player save not found."}
				}
			} else {
				return &httpError{409, "Start the server before managing players."}
			}
		case "kick":
			if !online || h.seams.Kick == nil || !h.seams.Kick(name) {
				return &httpError{409, "The player is offline."}
			}
		case "ban", "mute":
			enabled, ok := body["enabled"].(bool)
			if !ok {
				return &httpError{400, "Unknown player action."}
			}
			if h.seams.Punishment == nil {
				return &httpError{409, "Start the server before managing players."}
			}
			var err error
			switch {
			case action == "ban" && enabled:
				err = h.seams.Punishment.Ban(name)
			case action == "ban":
				err = h.seams.Punishment.Unban(name)
			case enabled:
				err = h.seams.Punishment.Mute(name)
			default:
				err = h.seams.Punishment.Unmute(name)
			}
			if err != nil {
				return err
			}
			if action == "ban" && enabled && online && h.seams.Kick != nil {
				h.seams.Kick(name)
			}
		default:
			return &httpError{400, "Unknown player action."}
		}
		sendJSON(w, 200, map[string]any{"ok": true})
		return nil
	}

	if r.Method != http.MethodGet {
		return methodNotAllowed()
	}
	saves := map[string]SavedPlayer{}
	if h.seams.SavedPlayers != nil {
		list, err := h.seams.SavedPlayers()
		if err != nil {
			return err
		}
		for _, save := range list {
			if usernamePattern.MatchString(save.Username) {
				saves[playerKey(save.Username)] = save
			}
		}
	}
	row := func(id string) map[string]any {
		save, hasSave := saves[id]
		player, online := live[id]
		username := id
		if hasSave && save.Username != "" {
			username = save.Username
		}
		if online {
			username = player.Username
		}
		rights := 0
		if hasSave {
			rights = save.Rights
		}
		if online {
			rights = player.Rights
		}
		out := map[string]any{
			"username": username, "id": id, "online": online, "rights": rights,
			"banned": h.seams.Punishment != nil && h.seams.Punishment.Banned(id),
			"muted":  h.seams.Punishment != nil && h.seams.Punishment.Muted(id),
		}
		if online {
			out["combat"] = player.Combat
			out["total"] = player.Total
		} else if hasSave {
			if combat, total, ok := offlineLevels(save.MaxLevels); ok {
				out["combat"] = combat
				out["total"] = total
			}
		}
		return out
	}
	if r.URL.Path == "/api/players" {
		ids := map[string]bool{}
		for id := range saves {
			ids[id] = true
		}
		for id := range live {
			ids[id] = true
		}
		sorted := sortedKeys(ids)
		rows := make([]any, 0, len(sorted))
		for _, id := range sorted {
			rows = append(rows, row(id))
		}
		sendJSON(w, 200, map[string]any{"players": rows})
		return nil
	}
	// /api/players/save
	if !usernamePattern.MatchString(name) {
		return &httpError{400, "Invalid player name."}
	}
	id := playerKey(name)
	save, hasSave := saves[id]
	_, online := live[id]
	if !hasSave && !online {
		return &httpError{404, "Player not found."}
	}
	subset := save.Save
	if subset == nil {
		subset = map[string]any{}
	}
	sendJSON(w, 200, map[string]any{"player": row(id), "save": subset})
	return nil
}

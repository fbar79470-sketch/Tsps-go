package plugins

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// Custom interfaces and content endpoints (Phase 88 batch
// 2): registerCustomInterface / registerContentEndpoint
// (PluginTypes.ts:1285-1293), CustomInterfaceRegistry.ts,
// and ContentApi.ts. Definitions are JSON-shaped maps
// ({groupId, widgets, ...}); the hub serves them at
// /api/interfaces/<groupId> through ResolveContentAPI,
// which cmd/server wires into the session HTTP handler.
// Unlike the TS statics the registry is hub-owned, so test
// hubs never leak definitions into each other.

// ContentEndpointHandler answers one /api/<name> resource:
// the query and the path segments after the name (lowercased,
// as ContentApi.resolve passes them). A nil return is the
// TS undefined: 404.
type ContentEndpointHandler func(query url.Values, segments []string) any

type contentRegistry struct {
	mu          sync.RWMutex
	definitions map[int]map[string]any
	endpoints   map[string]ContentEndpointHandler
	worldName   string
	worldFlags  any
	hasWorld    bool
}

func newContentRegistry() *contentRegistry {
	return &contentRegistry{
		definitions: map[int]map[string]any{},
		endpoints:   map[string]ContentEndpointHandler{},
	}
}

func (h *Hub) contentReg() *contentRegistry {
	if h == nil {
		return nil
	}
	if h.content == nil {
		h.content = newContentRegistry()
	}
	return h.content
}

// SetWorldInfo installs the /api/world-info payload
// (ContentApi.ts: the world name and WORLD_TYPE flags).
func (h *Hub) SetWorldInfo(name string, flags any) {
	if reg := h.contentReg(); reg != nil {
		reg.mu.Lock()
		reg.worldName, reg.worldFlags, reg.hasWorld = name, flags, true
		reg.mu.Unlock()
	}
}

// RegisterCustomInterface registers a custom interface
// definition (registerCustomInterface): it must carry a
// non-zero groupId and a widgets array, as
// CustomInterfaceRegistry.register requires; a bad
// definition is logged and dropped, as the TS createApi
// wrapper catches the throw.
func (a *Api) RegisterCustomInterface(definition map[string]any) {
	if a == nil || a.hub == nil || !a.canRegister("registerCustomInterface") {
		return
	}
	groupID, ok := definitionInt(definition["groupId"])
	widgets, hasWidgets := definition["widgets"].([]any)
	if !ok || groupID == 0 || !hasWidgets || widgets == nil {
		if logger := a.hub.Logger(); logger != nil {
			logger.Printf("[plugins] %s custom interface rejected: A custom interface needs a groupId and its widgets", a.name)
		}
		return
	}
	reg := a.hub.contentReg()
	reg.mu.Lock()
	reg.definitions[groupID] = definition
	reg.mu.Unlock()
}

// RegisterBuiltinContentEndpoint registers a core /api/<name>
// resource (G6 HTTP extras) after hub load; plugin endpoints
// use Api.RegisterContentEndpoint during registration.
func (h *Hub) RegisterBuiltinContentEndpoint(name string, handler ContentEndpointHandler) {
	if handler == nil {
		return
	}
	normalized := strings.ToLower(strings.TrimSpace(name))
	if !contentNamePattern.MatchString(normalized) {
		return
	}
	reg := h.contentReg()
	if reg == nil {
		return
	}
	reg.mu.Lock()
	reg.endpoints[normalized] = handler
	reg.mu.Unlock()
}

func definitionInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

var contentNamePattern = regexp.MustCompile(`^[a-z0-9-]+$`)

// RegisterContentEndpoint registers a read-only JSON
// resource at /api/<name> (registerContentEndpoint /
// ContentApi.register): the name is trimmed, lowercased,
// and must match [a-z0-9-]+; a bad name or nil handler is
// logged and dropped (the TS wrapper catches the throw; a
// non-function handler is silently ignored there).
func (a *Api) RegisterContentEndpoint(name string, handler ContentEndpointHandler) {
	if handler == nil {
		return
	}
	if a == nil || a.hub == nil || !a.canRegister("registerContentEndpoint") {
		return
	}
	normalized := strings.ToLower(strings.TrimSpace(name))
	if !contentNamePattern.MatchString(normalized) {
		if logger := a.hub.Logger(); logger != nil {
			logger.Printf("[plugins] %s content endpoint rejected: Invalid content resource name: %s", a.name, name)
		}
		return
	}
	reg := a.hub.contentReg()
	reg.mu.Lock()
	reg.endpoints[normalized] = handler
	reg.mu.Unlock()
}

// CustomInterface returns a registered definition by group
// id (CustomInterfaceRegistry.get).
func (h *Hub) CustomInterface(groupID int) (map[string]any, bool) {
	reg := h.contentReg()
	if reg == nil {
		return nil, false
	}
	reg.mu.RLock()
	defer reg.mu.RUnlock()
	definition, ok := reg.definitions[groupID]
	return definition, ok
}

// ContentAPIResponse is one ContentApi.resolve answer.
type ContentAPIResponse struct {
	Status  int
	Body    string
	Headers map[string]string
}

// ResolveContentAPI ports ContentApi.resolve: nil when the
// URL is not under /api/ (the caller falls through), else
// the JSON response with ETag revalidation. The interfaces
// resource is registered on first use in TS; here it always
// answers from the registry. world-info answers only when
// SetWorldInfo installed it (else unknown resource, as a
// handler-less name).
func (h *Hub) ResolveContentAPI(method, rawURL, ifNoneMatch string) *ContentAPIResponse {
	if !strings.HasPrefix(rawURL, "/api/") {
		return nil
	}
	reg := h.contentReg()
	if reg == nil {
		return nil
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return contentJSON(404, map[string]any{"error": "unknown resource"})
	}
	path := strings.TrimPrefix(parsed.Path, "/api/")
	segments := []string{}
	for _, segment := range strings.Split(path, "/") {
		if segment != "" {
			segments = append(segments, segment)
		}
	}
	name := ""
	if len(segments) > 0 {
		name = strings.ToLower(segments[0])
		segments = segments[1:]
	}
	var handler ContentEndpointHandler
	switch name {
	case "interfaces":
		handler = func(_ url.Values, segs []string) any {
			if len(segs) == 0 {
				return nil
			}
			groupID, err := strconv.Atoi(segs[0])
			if err != nil {
				return nil
			}
			if definition, ok := h.CustomInterface(groupID); ok {
				return definition
			}
			return nil
		}
	case "world-info":
		reg.mu.RLock()
		hasWorld, worldName, worldFlags := reg.hasWorld, reg.worldName, reg.worldFlags
		reg.mu.RUnlock()
		if hasWorld {
			handler = func(_ url.Values, segs []string) any {
				if len(segs) > 0 {
					return nil
				}
				return map[string]any{"name": worldName, "flags": worldFlags}
			}
		}
	default:
		reg.mu.RLock()
		handler = reg.endpoints[name]
		reg.mu.RUnlock()
	}
	if handler == nil {
		return contentJSON(404, map[string]any{"error": "unknown resource"})
	}
	verb := strings.ToUpper(method)
	if verb == "" {
		verb = "GET"
	}
	if verb != "GET" && verb != "HEAD" {
		response := contentJSON(405, map[string]any{"error": "method not allowed"})
		response.Headers["Allow"] = "GET, HEAD"
		return response
	}
	lowered := make([]string, len(segments))
	for i, segment := range segments {
		lowered[i] = strings.ToLower(segment)
	}
	var payload any
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				if logger := h.Logger(); logger != nil {
					logger.Printf("[content-api] %s failed: %v", name, recovered)
				}
				payload = contentFailed{}
			}
		}()
		payload = handler(parsed.Query(), lowered)
	}()
	if _, failed := payload.(contentFailed); failed {
		return contentJSON(500, map[string]any{"error": "handler failed"})
	}
	if payload == nil {
		return contentJSON(404, map[string]any{"error": "not found"})
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return contentJSON(500, map[string]any{"error": "handler failed"})
	}
	body := string(bodyBytes)
	sum := sha1.Sum(bodyBytes)
	etag := fmt.Sprintf("%q", base64.StdEncoding.EncodeToString(sum[:]))
	if ifNoneMatch != "" && matchesETag(ifNoneMatch, etag) {
		return &ContentAPIResponse{Status: 304, Headers: map[string]string{"ETag": etag}}
	}
	return &ContentAPIResponse{
		Status:  200,
		Body:    body,
		Headers: map[string]string{"Content-Type": "application/json", "ETag": etag},
	}
}

type contentFailed struct{}

func matchesETag(ifNoneMatch, etag string) bool {
	for _, candidate := range strings.Split(ifNoneMatch, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == etag || candidate == "*" {
			return true
		}
	}
	return false
}

func contentJSON(status int, payload any) *ContentAPIResponse {
	body, _ := json.Marshal(payload)
	return &ContentAPIResponse{
		Status:  status,
		Body:    string(body),
		Headers: map[string]string{"Content-Type": "application/json"},
	}
}

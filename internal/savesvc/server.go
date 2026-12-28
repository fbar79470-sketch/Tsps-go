package savesvc

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"osrs-go-server/internal/persist"
)

// HTTP API (all JSON, bearer-token auth except /healthz):
//
//	GET    /healthz                          liveness, no auth, no data
//	GET    /v1/ping                          auth check
//	GET    /v1/documents/{name}              {version, body}; ETag/304
//	PUT    /v1/documents/{name}              {version, body} CAS; 409
//	GET    /v1/characters/{key}              stored save JSON; 404
//	HEAD   /v1/characters/{key}              existence
//	PUT    /v1/characters/{key}              {reason, save}
//	DELETE /v1/characters/{key}              history-preserving delete
//	GET    /v1/characters?profile=main       [{key, save}]
//	POST   /v1/leases/{account}/acquire      {worldId} -> lease; 409 held
//	POST   /v1/leases/{account}/heartbeat    {token} -> {expiresAt}; 409 lost
//	POST   /v1/leases/{account}/release      {token}
//	POST   /v1/heartbeats/{worldId}          {players}
//	GET    /v1/heartbeats                    [heartbeat]
//	POST   /v1/import                        ImportRequest -> ImportResult
//	POST   /v1/social/messages               publish cross-world message
//	GET    /v1/social/messages?after=N       poll cross-world messages
//	PUT    /v1/social/presence/{account}     publish presence
//	DELETE /v1/social/presence/{account}     drop presence (?world=)
//	GET    /v1/social/presence               fresh presence rows
//
// Character keys are persist storage keys ("bob", "league:bob");
// lease accounts are the login layer's account keys. Both travel
// URL-escaped in the path.

const (
	maxDocumentBytes  = 64 << 20
	maxCharacterBytes = 32 << 20
	maxImportBytes    = 128 << 20
	maxSmallBytes     = 64 << 10
)

// Server serves a Store over HTTP. A non-empty token is required
// on every /v1 route; an empty token serves unauthenticated and
// must only be used behind the explicit insecure-loopback opt-in
// (enforced by the command wiring, which owns the bind address).
type Server struct {
	store  *Store
	token  string
	logger *log.Logger
}

// NewServer builds a Server. logger may be nil.
func NewServer(store *Store, token string, logger *log.Logger) *Server {
	if logger == nil {
		logger = log.Default()
	}
	return &Server{store: store, token: token, logger: logger}
}

// Handler returns the routed, auth-wrapped handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /v1/ping", s.handlePing)
	mux.HandleFunc("GET /v1/documents/{name}", s.handleGetDocument)
	mux.HandleFunc("PUT /v1/documents/{name}", s.handlePutDocument)
	mux.HandleFunc("GET /v1/characters/{key}", s.handleGetCharacter)
	mux.HandleFunc("HEAD /v1/characters/{key}", s.handleGetCharacter)
	mux.HandleFunc("PUT /v1/characters/{key}", s.handlePutCharacter)
	mux.HandleFunc("DELETE /v1/characters/{key}", s.handleDeleteCharacter)
	mux.HandleFunc("GET /v1/characters", s.handleListCharacters)
	mux.HandleFunc("POST /v1/leases/{account}/acquire", s.handleAcquireLease)
	mux.HandleFunc("POST /v1/leases/{account}/heartbeat", s.handleHeartbeatLease)
	mux.HandleFunc("POST /v1/leases/{account}/release", s.handleReleaseLease)
	mux.HandleFunc("POST /v1/heartbeats/{worldId}", s.handlePutHeartbeat)
	mux.HandleFunc("GET /v1/heartbeats", s.handleGetHeartbeats)
	mux.HandleFunc("POST /v1/import", s.handleImport)
	mux.HandleFunc("POST /v1/social/messages", s.handlePublishSocialMessage)
	mux.HandleFunc("GET /v1/social/messages", s.handlePollSocialMessages)
	mux.HandleFunc("PUT /v1/social/presence/{account}", s.handlePutSocialPresence)
	mux.HandleFunc("DELETE /v1/social/presence/{account}", s.handleDeleteSocialPresence)
	mux.HandleFunc("GET /v1/social/presence", s.handleGetSocialPresence)
	return s.auth(mux)
}

// auth refuses unauthenticated /v1 requests. The token compare
// runs on SHA-256 digests in constant time, so neither length
// nor prefix leaks through timing.
func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || s.token == "" {
			next.ServeHTTP(w, r)
			return
		}
		presented, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || !tokenEqual(presented, s.token) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func tokenEqual(presented, expected string) bool {
	a := sha256.Sum256([]byte(presented))
	b := sha256.Sum256([]byte(expected))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// fail logs the detail server-side and answers a generic 500:
// save contents and paths never leak to clients.
func (s *Server) fail(w http.ResponseWriter, err error) {
	s.logger.Printf("[save-server] %v", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

func decodeBody(w http.ResponseWriter, r *http.Request, limit int64, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

func (s *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type documentResponse struct {
	Version int64           `json:"version"`
	Body    json.RawMessage `json:"body"`
}

func (s *Server) handleGetDocument(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !ValidDocumentName(name) {
		writeError(w, http.StatusNotFound, "unknown document")
		return
	}
	body, version, found, err := s.store.GetDocument(name)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "document not stored yet")
		return
	}
	etag := strconv.Quote(strconv.FormatInt(version, 10))
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	writeJSON(w, http.StatusOK, documentResponse{Version: version, Body: body})
}

func (s *Server) handlePutDocument(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !ValidDocumentName(name) {
		writeError(w, http.StatusNotFound, "unknown document")
		return
	}
	var req documentResponse
	if !decodeBody(w, r, maxDocumentBytes, &req) {
		return
	}
	if len(req.Body) == 0 {
		writeError(w, http.StatusBadRequest, "missing body")
		return
	}
	version, err := s.store.PutDocument(name, req.Body, req.Version)
	if errors.Is(err, persist.ErrDocumentConflict) {
		writeError(w, http.StatusConflict, "document version conflict")
		return
	}
	if err != nil {
		// Validation errors are the client's fault and safe to
		// name; they carry no save contents.
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"version": version})
}

// validCharacterKey accepts persist storage keys only: a
// normalized name, optionally profile-prefixed.
func validCharacterKey(key string) bool {
	if key == "" || len(key) > 128 {
		return false
	}
	for _, r := range key {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_', r == '-', r == ':':
		default:
			return false
		}
	}
	return true
}

func profileOfKey(key string) persist.Profile {
	for _, p := range persist.Profiles {
		if p != persist.ProfileMain && strings.HasPrefix(key, string(p)+":") {
			return p
		}
	}
	return persist.ProfileMain
}

func (s *Server) handleGetCharacter(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if !validCharacterKey(key) {
		writeError(w, http.StatusBadRequest, "invalid character key")
		return
	}
	data, found, err := s.store.chars.RawSave(key)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "no such character save")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(data)
}

type putCharacterRequest struct {
	Reason string          `json:"reason"`
	Save   json.RawMessage `json:"save"`
}

func (s *Server) handlePutCharacter(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if !validCharacterKey(key) {
		writeError(w, http.StatusBadRequest, "invalid character key")
		return
	}
	var req putCharacterRequest
	if !decodeBody(w, r, maxCharacterBytes, &req) {
		return
	}
	if len(req.Save) == 0 {
		writeError(w, http.StatusBadRequest, "missing save")
		return
	}
	// The save must belong under this key: a world bug (or a
	// confused client) must not overwrite another character.
	save, err := persist.DecodeSave(req.Save, profileOfKey(key))
	if err != nil {
		writeError(w, http.StatusBadRequest, "save does not parse")
		return
	}
	if persist.StorageKey(save.DisplayName, profileOfKey(key)) != key {
		writeError(w, http.StatusBadRequest, "save displayName does not match key")
		return
	}
	reason := req.Reason
	if reason == "" {
		reason = "save"
	}
	if err := s.store.PutCharacter(key, req.Save, reason); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteCharacter(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if !validCharacterKey(key) {
		writeError(w, http.StatusBadRequest, "invalid character key")
		return
	}
	if err := s.store.DeleteCharacter(key); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleListCharacters(w http.ResponseWriter, r *http.Request) {
	profile := persist.Profile(r.URL.Query().Get("profile"))
	if profile == "" {
		profile = persist.ProfileMain
	}
	if !profile.Valid() {
		writeError(w, http.StatusBadRequest, "unknown profile")
		return
	}
	keys, err := s.store.chars.SaveKeys()
	if err != nil {
		s.fail(w, err)
		return
	}
	out := []ImportCharacter{}
	for _, key := range keys {
		if profileOfKey(key) != profile {
			continue
		}
		data, found, err := s.store.chars.RawSave(key)
		if err != nil {
			s.fail(w, err)
			return
		}
		if found {
			out = append(out, ImportCharacter{Key: key, Save: data})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// validLeaseAccount accepts the login layer's account keys
// (lowercase, spaces possible) and refuses control characters.
func validLeaseAccount(account string) bool {
	if account == "" || len(account) > 128 {
		return false
	}
	for _, r := range account {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func (s *Server) handleAcquireLease(w http.ResponseWriter, r *http.Request) {
	account := r.PathValue("account")
	if !validLeaseAccount(account) {
		writeError(w, http.StatusBadRequest, "invalid account")
		return
	}
	var req struct {
		WorldID int `json:"worldId"`
	}
	if !decodeBody(w, r, maxSmallBytes, &req) {
		return
	}
	lease, heldBy, ok, err := s.store.AcquireLease(account, req.WorldID)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": "account already online", "heldByWorld": heldBy,
		})
		return
	}
	writeJSON(w, http.StatusOK, lease)
}

func (s *Server) leaseToken(w http.ResponseWriter, r *http.Request) (account, token string, ok bool) {
	account = r.PathValue("account")
	if !validLeaseAccount(account) {
		writeError(w, http.StatusBadRequest, "invalid account")
		return "", "", false
	}
	var req struct {
		Token string `json:"token"`
	}
	if !decodeBody(w, r, maxSmallBytes, &req) {
		return "", "", false
	}
	if req.Token == "" {
		writeError(w, http.StatusBadRequest, "missing token")
		return "", "", false
	}
	return account, req.Token, true
}

func (s *Server) handleHeartbeatLease(w http.ResponseWriter, r *http.Request) {
	account, token, ok := s.leaseToken(w, r)
	if !ok {
		return
	}
	expires, held, err := s.store.HeartbeatLease(account, token)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !held {
		writeError(w, http.StatusConflict, "lease lost")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"expiresAt": expires})
}

func (s *Server) handleReleaseLease(w http.ResponseWriter, r *http.Request) {
	account, token, ok := s.leaseToken(w, r)
	if !ok {
		return
	}
	if err := s.store.ReleaseLease(account, token); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handlePutHeartbeat(w http.ResponseWriter, r *http.Request) {
	worldID, err := strconv.Atoi(r.PathValue("worldId"))
	if err != nil || worldID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid world id")
		return
	}
	var req struct {
		Players int `json:"players"`
	}
	if !decodeBody(w, r, maxSmallBytes, &req) {
		return
	}
	if req.Players < 0 {
		writeError(w, http.StatusBadRequest, "invalid player count")
		return
	}
	if err := s.store.PutHeartbeat(worldID, req.Players); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleGetHeartbeats(w http.ResponseWriter, r *http.Request) {
	heartbeats, err := s.store.Heartbeats()
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, heartbeats)
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	var req ImportRequest
	if !decodeBody(w, r, maxImportBytes, &req) {
		return
	}
	for _, ch := range req.Characters {
		if !validCharacterKey(ch.Key) {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid character key %q", ch.Key))
			return
		}
	}
	result, err := s.store.Import(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.logger.Printf("[save-server] import: %+v", result)
	writeJSON(w, http.StatusOK, result)
}

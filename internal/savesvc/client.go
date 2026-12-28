package savesvc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/persist"
)

// Client talks to a save service. It implements
// persist.DocumentStore (registry documents), and vends a
// persist.SaveStore (characters) and a lease store with the same
// Acquire signature as multiworld.LeaseStore.
type Client struct {
	base  string
	token string
	http  *http.Client
	// Logger receives lease-heartbeat failures. Nil = log.Default.
	Logger *log.Logger
}

// DefaultClientTimeout bounds one service call. Character saves
// run synchronously on the tick goroutine, so this also bounds
// worst-case tick stall when the service hangs.
const DefaultClientTimeout = 5 * time.Second

// NewClient validates baseURL (http or https; https for a TLS
// service or reverse proxy). token may be empty only against an
// insecure-loopback service.
func NewClient(baseURL, token string) (*Client, error) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return nil, fmt.Errorf("savesvc: save server URL %q: %w", baseURL, err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("savesvc: save server URL %q must be http or https", baseURL)
	}
	if parsed.Host == "" {
		return nil, fmt.Errorf("savesvc: save server URL %q has no host", baseURL)
	}
	return &Client{
		base:  strings.TrimSuffix(parsed.String(), "/"),
		token: token,
		http:  &http.Client{Timeout: DefaultClientTimeout},
	}, nil
}

// Base returns the service base URL.
func (c *Client) Base() string { return c.base }

func (c *Client) logger() *log.Logger {
	if c.Logger != nil {
		return c.Logger
	}
	return log.Default()
}

// StatusError is a non-2xx service response.
type StatusError struct {
	Code int
	Msg  string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("savesvc: save service answered %d: %s", e.Code, e.Msg)
}

// do performs one request. body, when non-nil, is JSON-encoded.
// The response body is returned for 2xx; 304 returns status 304
// with a nil body; anything else is a *StatusError.
func (c *Client) do(method, path string, body any, headers map[string]string) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("savesvc: %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImportBytes))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if resp.StatusCode == http.StatusNotModified {
		return resp.StatusCode, nil, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(data))
		var shaped struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &shaped) == nil && shaped.Error != "" {
			msg = shaped.Error
		}
		return resp.StatusCode, data, &StatusError{Code: resp.StatusCode, Msg: msg}
	}
	return resp.StatusCode, data, nil
}

// Ping checks reachability and auth (boot fail-closed probe).
func (c *Client) Ping() error {
	_, _, err := c.do(http.MethodGet, "/v1/ping", nil, nil)
	return err
}

// LoadDocument implements persist.DocumentStore, using the
// version ETag so unchanged checks transfer no body.
func (c *Client) LoadDocument(name string, knownVersion int64) (body []byte, version int64, found, changed bool, err error) {
	headers := map[string]string{}
	if knownVersion > 0 {
		headers["If-None-Match"] = strconv.Quote(strconv.FormatInt(knownVersion, 10))
	}
	status, data, err := c.do(http.MethodGet, "/v1/documents/"+url.PathEscape(name), nil, headers)
	if status == http.StatusNotModified {
		return nil, knownVersion, true, false, nil
	}
	if err != nil {
		var statusErr *StatusError
		if errors.As(err, &statusErr) && statusErr.Code == http.StatusNotFound {
			return nil, 0, false, knownVersion != 0, nil
		}
		return nil, 0, false, false, err
	}
	var resp documentResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, 0, false, false, fmt.Errorf("savesvc: decoding document %q: %w", name, err)
	}
	return resp.Body, resp.Version, true, resp.Version != knownVersion, nil
}

// SaveDocument implements persist.DocumentStore (CAS).
func (c *Client) SaveDocument(name string, body []byte, version int64) (int64, error) {
	_, data, err := c.do(http.MethodPut, "/v1/documents/"+url.PathEscape(name),
		documentResponse{Version: version, Body: body}, nil)
	if err != nil {
		var statusErr *StatusError
		if errors.As(err, &statusErr) && statusErr.Code == http.StatusConflict {
			return 0, persist.ErrDocumentConflict
		}
		return 0, err
	}
	var resp struct {
		Version int64 `json:"version"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return 0, fmt.Errorf("savesvc: decoding document save reply: %w", err)
	}
	return resp.Version, nil
}

var _ persist.DocumentStore = (*Client)(nil)

// RemoteStore is a persist.SaveStore over the service, plus the
// List/Delete surfaces the admin/website wiring type-asserts for.
type RemoteStore struct {
	client *Client
}

// SaveStore vends the character store.
func (c *Client) SaveStore() *RemoteStore { return &RemoteStore{client: c} }

var _ persist.SaveStore = (*RemoteStore)(nil)

// Load fetches and normalizes a character save.
func (s *RemoteStore) Load(username string, profile persist.Profile) (*persist.PlayerSave, error) {
	if !profile.Valid() {
		return nil, fmt.Errorf("persist: unknown profile %q", string(profile))
	}
	key := persist.StorageKey(username, profile)
	_, data, err := s.client.do(http.MethodGet, "/v1/characters/"+url.PathEscape(key), nil, nil)
	if err != nil {
		var statusErr *StatusError
		if errors.As(err, &statusErr) && statusErr.Code == http.StatusNotFound {
			return nil, persist.ErrSaveNotFound
		}
		return nil, err
	}
	save, err := persist.DecodeSave(data, profile)
	if err != nil {
		return nil, fmt.Errorf("persist: parsing stored save for %q: %w", key, err)
	}
	return save, nil
}

// Save validates (as the local stores do) and uploads a save.
func (s *RemoteStore) Save(save *persist.PlayerSave, reason string) error {
	data, err := persist.EncodeSave(save)
	if err != nil {
		return err
	}
	key := persist.StorageKey(save.DisplayName, save.EffectiveProfile())
	_, _, err = s.client.do(http.MethodPut, "/v1/characters/"+url.PathEscape(key),
		putCharacterRequest{Reason: reason, Save: data}, nil)
	return err
}

// Exists reports whether a save is stored. A service error
// reports false, matching the local stores' error behavior; the
// login path's lease + Load still fail closed on an outage.
func (s *RemoteStore) Exists(username string, profile persist.Profile) bool {
	if !profile.Valid() {
		return false
	}
	key := persist.StorageKey(username, profile)
	_, _, err := s.client.do(http.MethodHead, "/v1/characters/"+url.PathEscape(key), nil, nil)
	return err == nil
}

// Delete removes a save (history-preserving on the service).
func (s *RemoteStore) Delete(username string, profile persist.Profile) error {
	if !profile.Valid() {
		return fmt.Errorf("persist: unknown profile %q", string(profile))
	}
	key := persist.StorageKey(username, profile)
	_, _, err := s.client.do(http.MethodDelete, "/v1/characters/"+url.PathEscape(key), nil, nil)
	return err
}

// List returns all saves in profile, sorted by storage key,
// skipping undecodable rows like the local stores.
func (s *RemoteStore) List(profile persist.Profile) ([]*persist.PlayerSave, error) {
	if !profile.Valid() {
		return nil, fmt.Errorf("persist: unknown profile %q", string(profile))
	}
	_, data, err := s.client.do(http.MethodGet,
		"/v1/characters?profile="+url.QueryEscape(string(profile)), nil, nil)
	if err != nil {
		return nil, err
	}
	var rows []ImportCharacter
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("savesvc: decoding character list: %w", err)
	}
	out := make([]*persist.PlayerSave, 0, len(rows))
	for _, row := range rows {
		save, err := persist.DecodeSave(row.Save, profile)
		if err != nil {
			continue
		}
		out = append(out, save)
	}
	return out, nil
}

// RemoteLeases grants account leases through the service, with
// the multiworld.LeaseStore contract: same-process re-acquire
// refcounts, another holder is refused (ok=false), release is
// idempotent, a heartbeat goroutine keeps the lease alive.
type RemoteLeases struct {
	client  *Client
	worldID int

	mu   sync.Mutex
	held map[string]*heldRemoteLease
}

type heldRemoteLease struct {
	token string
	refs  int
	stop  chan struct{}
}

// Leases vends the lease store for one world.
func (c *Client) Leases(worldID int) *RemoteLeases {
	return &RemoteLeases{client: c, worldID: worldID, held: map[string]*heldRemoteLease{}}
}

// Acquire takes the lease for account. ok=false means another
// world holds it (already-online). A service error is returned
// as err and must fail the login closed.
func (l *RemoteLeases) Acquire(account string) (release func(), ok bool, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if h, exists := l.held[account]; exists {
		h.refs++
		return l.releaser(account), true, nil
	}
	_, data, err := l.client.do(http.MethodPost,
		"/v1/leases/"+url.PathEscape(account)+"/acquire",
		map[string]int{"worldId": l.worldID}, nil)
	if err != nil {
		var statusErr *StatusError
		if errors.As(err, &statusErr) && statusErr.Code == http.StatusConflict {
			return nil, false, nil
		}
		return nil, false, err
	}
	var lease Lease
	if err := json.Unmarshal(data, &lease); err != nil {
		return nil, false, fmt.Errorf("savesvc: decoding lease reply: %w", err)
	}
	h := &heldRemoteLease{token: lease.Token, refs: 1, stop: make(chan struct{})}
	l.held[account] = h
	go l.heartbeat(account, h, lease.ExpiresAt)
	return l.releaser(account), true, nil
}

// heartbeat refreshes at a third of the TTL until release. A
// lost lease (expired during an outage, taken over) is logged
// loudly and stops refreshing; the player stays online here and
// the other world's login already succeeded — the same window a
// crashed-then-recovered shared-dir world has, bounded by TTL.
func (l *RemoteLeases) heartbeat(account string, h *heldRemoteLease, expiresAt int64) {
	interval := time.Until(time.UnixMilli(expiresAt)) / 3
	if interval < time.Second {
		interval = time.Second
	}
	if interval > DefaultLeaseTTL/3 {
		interval = DefaultLeaseTTL / 3
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-h.stop:
			return
		case <-ticker.C:
			_, _, err := l.client.do(http.MethodPost,
				"/v1/leases/"+url.PathEscape(account)+"/heartbeat",
				map[string]string{"token": h.token}, nil)
			if err != nil {
				var statusErr *StatusError
				if errors.As(err, &statusErr) && statusErr.Code == http.StatusConflict {
					l.client.logger().Printf("[save-server] lease for %s lost (expired and taken over?)", account)
					return
				}
				l.client.logger().Printf("[save-server] lease heartbeat %s: %v", account, err)
			}
		}
	}
}

func (l *RemoteLeases) releaser(account string) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			h, exists := l.held[account]
			if !exists {
				l.mu.Unlock()
				return
			}
			h.refs--
			if h.refs > 0 {
				l.mu.Unlock()
				return
			}
			delete(l.held, account)
			close(h.stop)
			token := h.token
			l.mu.Unlock()
			if _, _, err := l.client.do(http.MethodPost,
				"/v1/leases/"+url.PathEscape(account)+"/release",
				map[string]string{"token": token}, nil); err != nil {
				// Expiry frees it within the TTL regardless.
				l.client.logger().Printf("[save-server] lease release %s: %v", account, err)
			}
		})
	}
}

// PutHeartbeat reports this world's population to the service.
func (c *Client) PutHeartbeat(worldID, players int) error {
	_, _, err := c.do(http.MethodPost,
		"/v1/heartbeats/"+strconv.Itoa(worldID),
		map[string]int{"players": players}, nil)
	return err
}

// Heartbeats fetches every world's last population report.
func (c *Client) Heartbeats() ([]Heartbeat, error) {
	_, data, err := c.do(http.MethodGet, "/v1/heartbeats", nil, nil)
	if err != nil {
		return nil, err
	}
	var out []Heartbeat
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("savesvc: decoding heartbeats: %w", err)
	}
	return out, nil
}

// Import sends one import batch.
func (c *Client) Import(req ImportRequest) (ImportResult, error) {
	_, data, err := c.do(http.MethodPost, "/v1/import", req, nil)
	if err != nil {
		return ImportResult{}, err
	}
	var result ImportResult
	if err := json.Unmarshal(data, &result); err != nil {
		return ImportResult{}, fmt.Errorf("savesvc: decoding import result: %w", err)
	}
	return result, nil
}

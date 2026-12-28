package savesvc

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"osrs-go-server/internal/socialbus"
)

// Phase 180 cross-world social bus over the save service:
// social_messages (append-only, pruned after an hour) and
// social_presence (one row per account, stale-filtered on read)
// in the central database, behind the same bearer auth as saves.
//
//	POST   /v1/social/messages            publish one message
//	GET    /v1/social/messages?after=N    poll (after=0/absent =
//	                                      start at current end)
//	PUT    /v1/social/presence/{account}  publish presence
//	DELETE /v1/social/presence/{account}  drop presence
//	GET    /v1/social/presence            fresh presence rows

const socialSchema = `
CREATE TABLE IF NOT EXISTS social_messages (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  created_at INTEGER NOT NULL,
  body BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS social_presence (
  account TEXT PRIMARY KEY,
  world_id INTEGER NOT NULL,
  body BLOB NOT NULL,
  updated_at INTEGER NOT NULL
);
`

// socialMessageRetention bounds the message log; peers poll
// every couple of seconds, so an hour is generous backlog for a
// restarting world (which starts at the end anyway).
const socialMessageRetention = time.Hour

const maxSocialBytes = 256 << 10

// ensureSocialSchema creates the social tables. Called from
// OpenStore's schema step via centralSchema append in store.go
// is avoided so older databases gain tables on first social use
// without a migration step; CREATE IF NOT EXISTS is idempotent.
func (s *Store) ensureSocialSchema() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ensureSocialSchemaLocked()
}

func (s *Store) ensureSocialSchemaLocked() error {
	if s.socialReady {
		return nil
	}
	if _, err := s.db.Exec(socialSchema); err != nil {
		return fmt.Errorf("savesvc: creating social schema: %w", err)
	}
	s.socialReady = true
	return nil
}

// PublishSocialMessage appends one message and prunes expired
// rows. Returns the assigned id.
func (s *Store) PublishSocialMessage(msg socialbus.Message) (int64, error) {
	body, err := json.Marshal(msg)
	if err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureSocialSchemaLocked(); err != nil {
		return 0, err
	}
	nowMs := s.now().UnixMilli()
	res, err := s.db.Exec(
		"INSERT INTO social_messages (created_at, body) VALUES (?, ?)", nowMs, body)
	if err != nil {
		return 0, fmt.Errorf("savesvc: publishing social message: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if _, err := s.db.Exec(
		"DELETE FROM social_messages WHERE created_at < ?",
		nowMs-socialMessageRetention.Milliseconds()); err != nil {
		return id, fmt.Errorf("savesvc: pruning social messages: %w", err)
	}
	return id, nil
}

// PollSocialMessages returns messages after the given id plus
// the next cursor. after <= 0 starts at the current end (no
// backlog replay) and returns that end as the cursor.
func (s *Store) PollSocialMessages(after int64) ([]socialbus.Message, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureSocialSchemaLocked(); err != nil {
		return nil, after, err
	}
	if after <= 0 {
		var maxID int64
		err := s.db.QueryRow(
			"SELECT COALESCE(MAX(id), 0) FROM social_messages").Scan(&maxID)
		if err != nil {
			return nil, after, fmt.Errorf("savesvc: social message cursor: %w", err)
		}
		return nil, maxID, nil
	}
	rows, err := s.db.Query(
		"SELECT id, body FROM social_messages WHERE id > ? ORDER BY id LIMIT 500", after)
	if err != nil {
		return nil, after, fmt.Errorf("savesvc: polling social messages: %w", err)
	}
	defer rows.Close()
	var msgs []socialbus.Message
	next := after
	for rows.Next() {
		var id int64
		var body []byte
		if err := rows.Scan(&id, &body); err != nil {
			return nil, after, err
		}
		next = id
		var msg socialbus.Message
		if json.Unmarshal(body, &msg) == nil && msg.Kind != "" {
			msgs = append(msgs, msg)
		}
	}
	return msgs, next, rows.Err()
}

// PutSocialPresence upserts one presence row, stamping UpdatedAt.
func (s *Store) PutSocialPresence(p socialbus.Presence) error {
	p.UpdatedAt = s.now().UnixMilli()
	body, err := json.Marshal(p)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureSocialSchemaLocked(); err != nil {
		return err
	}
	if _, err := s.db.Exec(`
		INSERT INTO social_presence (account, world_id, body, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(account) DO UPDATE SET world_id = excluded.world_id,
		  body = excluded.body, updated_at = excluded.updated_at
	`, p.Account, p.World, body, p.UpdatedAt); err != nil {
		return fmt.Errorf("savesvc: writing presence %q: %w", p.Account, err)
	}
	// Opportunistic stale prune so the table cannot grow with
	// long-gone accounts.
	_, _ = s.db.Exec("DELETE FROM social_presence WHERE updated_at < ?",
		p.UpdatedAt-socialbus.PresenceTTLms*4)
	return nil
}

// DeleteSocialPresence drops one presence row. The world check
// keeps a lagging logout on world A from deleting the fresh row
// world B published after a hop; worldID <= 0 deletes regardless.
func (s *Store) DeleteSocialPresence(account string, worldID int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureSocialSchemaLocked(); err != nil {
		return err
	}
	var err error
	if worldID > 0 {
		_, err = s.db.Exec(
			"DELETE FROM social_presence WHERE account = ? AND world_id = ?",
			account, worldID)
	} else {
		_, err = s.db.Exec(
			"DELETE FROM social_presence WHERE account = ?", account)
	}
	if err != nil {
		return fmt.Errorf("savesvc: deleting presence %q: %w", account, err)
	}
	return nil
}

// SocialPresence returns fresh presence rows (within TTL).
func (s *Store) SocialPresence() ([]socialbus.Presence, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureSocialSchemaLocked(); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(
		"SELECT body FROM social_presence WHERE updated_at >= ? ORDER BY account",
		s.now().UnixMilli()-socialbus.PresenceTTLms)
	if err != nil {
		return nil, fmt.Errorf("savesvc: listing presence: %w", err)
	}
	defer rows.Close()
	out := []socialbus.Presence{}
	for rows.Next() {
		var body []byte
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		var p socialbus.Presence
		if json.Unmarshal(body, &p) == nil && p.Account != "" {
			out = append(out, p)
		}
	}
	return out, rows.Err()
}

// --- HTTP handlers ------------------------------------------------

func (s *Server) handlePublishSocialMessage(w http.ResponseWriter, r *http.Request) {
	var msg socialbus.Message
	if !decodeBody(w, r, maxSocialBytes, &msg) {
		return
	}
	if msg.Kind == "" || msg.FromAccount == "" {
		writeError(w, http.StatusBadRequest, "missing kind or fromAccount")
		return
	}
	id, err := s.store.PublishSocialMessage(msg)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"id": id})
}

type pollSocialResponse struct {
	Messages []socialbus.Message `json:"messages"`
	Cursor   int64               `json:"cursor"`
}

func (s *Server) handlePollSocialMessages(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	msgs, next, err := s.store.PollSocialMessages(after)
	if err != nil {
		s.fail(w, err)
		return
	}
	if msgs == nil {
		msgs = []socialbus.Message{}
	}
	writeJSON(w, http.StatusOK, pollSocialResponse{Messages: msgs, Cursor: next})
}

func (s *Server) handlePutSocialPresence(w http.ResponseWriter, r *http.Request) {
	account := r.PathValue("account")
	if !validLeaseAccount(account) {
		writeError(w, http.StatusBadRequest, "invalid account")
		return
	}
	var p socialbus.Presence
	if !decodeBody(w, r, maxSocialBytes, &p) {
		return
	}
	// The row must belong under this account (same guard as
	// character saves).
	if p.Account != account {
		writeError(w, http.StatusBadRequest, "presence account does not match path")
		return
	}
	if err := s.store.PutSocialPresence(p); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteSocialPresence(w http.ResponseWriter, r *http.Request) {
	account := r.PathValue("account")
	if !validLeaseAccount(account) {
		writeError(w, http.StatusBadRequest, "invalid account")
		return
	}
	worldID, _ := strconv.Atoi(r.URL.Query().Get("world"))
	if err := s.store.DeleteSocialPresence(account, worldID); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleGetSocialPresence(w http.ResponseWriter, r *http.Request) {
	rows, err := s.store.SocialPresence()
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

// --- client Bus ---------------------------------------------------

// SocialBus vends the cross-world social bus for one world.
func (c *Client) SocialBus(worldID int) *RemoteSocialBus {
	return &RemoteSocialBus{client: c, worldID: worldID}
}

// RemoteSocialBus implements socialbus.Bus over the save service.
type RemoteSocialBus struct {
	client  *Client
	worldID int
}

var _ socialbus.Bus = (*RemoteSocialBus)(nil)

// Publish appends one message.
func (b *RemoteSocialBus) Publish(msg socialbus.Message) error {
	_, _, err := b.client.do(http.MethodPost, "/v1/social/messages", msg, nil)
	return err
}

// Poll fetches messages after the cursor (decimal message id;
// empty starts at the current end).
func (b *RemoteSocialBus) Poll(cursor string) ([]socialbus.Message, string, error) {
	after, _ := strconv.ParseInt(strings.TrimSpace(cursor), 10, 64)
	_, data, err := b.client.do(http.MethodGet,
		"/v1/social/messages?after="+strconv.FormatInt(after, 10), nil, nil)
	if err != nil {
		return nil, cursor, err
	}
	var resp pollSocialResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, cursor, fmt.Errorf("savesvc: decoding social poll: %w", err)
	}
	return resp.Messages, strconv.FormatInt(resp.Cursor, 10), nil
}

// PutPresence publishes one presence row for this world.
func (b *RemoteSocialBus) PutPresence(p socialbus.Presence) error {
	p.World = b.worldID
	_, _, err := b.client.do(http.MethodPut,
		"/v1/social/presence/"+url.PathEscape(p.Account), p, nil)
	return err
}

// DeletePresence drops this world's presence row for account.
func (b *RemoteSocialBus) DeletePresence(account string) error {
	_, _, err := b.client.do(http.MethodDelete,
		"/v1/social/presence/"+url.PathEscape(account)+
			"?world="+strconv.Itoa(b.worldID), nil, nil)
	return err
}

// Presence fetches fresh presence rows.
func (b *RemoteSocialBus) Presence() ([]socialbus.Presence, error) {
	_, data, err := b.client.do(http.MethodGet, "/v1/social/presence", nil, nil)
	if err != nil {
		return nil, err
	}
	var rows []socialbus.Presence
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("savesvc: decoding presence: %w", err)
	}
	return rows, nil
}

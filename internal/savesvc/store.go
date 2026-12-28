// Package savesvc is the Phase 179 central save service: one
// SQLite database behind an authenticated HTTP API, so world
// processes on different machines share accounts, characters,
// display names, punishments, account leases and population
// heartbeats without a shared filesystem (Phase 175's shared
// directory remains for same-machine worlds).
//
// The character tables are the exact persist.SQLiteStore schema
// (player_saves + player_save_history), so the central database
// file is also a valid players.sqlite. Registry documents
// (accounts / display-names / punishments) are versioned whole-
// document rows with compare-and-swap writes; see
// persist.DocumentStore.
package savesvc

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"osrs-go-server/internal/persist"
)

// Document names the service stores. Anything else is refused, so
// a stray client cannot mint arbitrary documents.
const (
	DocAccounts     = "accounts"
	DocDisplayNames = "display-names"
	DocPunishments  = "punishments"
)

var documentValidators = map[string]func([]byte) error{
	DocAccounts:     persist.ValidateAccountsDocument,
	DocDisplayNames: persist.ValidateDisplayNamesDocument,
	DocPunishments:  persist.ValidatePunishmentsDocument,
}

// ValidDocumentName reports whether name is a registry document
// the service accepts.
func ValidDocumentName(name string) bool {
	_, ok := documentValidators[name]
	return ok
}

// DefaultLeaseTTL matches multiworld.LeaseTTL: a crashed world
// frees its accounts after this long without a heartbeat.
const DefaultLeaseTTL = 45 * time.Second

const centralSchema = `
CREATE TABLE IF NOT EXISTS documents (
  name TEXT PRIMARY KEY,
  body BLOB NOT NULL,
  version INTEGER NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS leases (
  account TEXT PRIMARY KEY,
  world_id INTEGER NOT NULL,
  token TEXT NOT NULL,
  expires_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS heartbeats (
  world_id INTEGER PRIMARY KEY,
  players INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
`

// Store is the service's SQLite state. Safe for concurrent use;
// writes serialize on one connection (WAL + busy_timeout, as the
// character store).
type Store struct {
	mu       sync.Mutex
	db       *sql.DB
	chars    *persist.SQLiteStore
	now      func() time.Time
	leaseTTL time.Duration
	// socialReady: Phase 180 social tables created (lazy, so
	// pre-180 databases gain them on first social use).
	socialReady bool
}

// OpenStore opens (creating as needed) the central database at
// path. The character store opens first so its schema exists;
// the document/lease/heartbeat tables share the same file.
func OpenStore(path string) (*Store, error) {
	if path == "" {
		return nil, errors.New("savesvc: database path must not be empty")
	}
	chars, err := persist.NewSQLiteStore(path)
	if err != nil {
		return nil, err
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			_ = chars.Close()
			return nil, fmt.Errorf("savesvc: creating database directory: %w", err)
		}
	}
	db, err := sql.Open("sqlite", path+"?_txlock=immediate")
	if err != nil {
		_ = chars.Close()
		return nil, fmt.Errorf("savesvc: opening database %s: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, chars: chars, now: time.Now, leaseTTL: DefaultLeaseTTL}
	for _, pragma := range []string{
		"PRAGMA journal_mode = WAL",
		"PRAGMA busy_timeout = 5000",
		"PRAGMA synchronous = NORMAL",
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = s.Close()
			return nil, fmt.Errorf("savesvc: applying %s: %w", pragma, err)
		}
	}
	if _, err := db.Exec(centralSchema); err != nil {
		_ = s.Close()
		return nil, fmt.Errorf("savesvc: creating schema: %w", err)
	}
	return s, nil
}

// Close closes both database handles.
func (s *Store) Close() error {
	var err error
	if s.db != nil {
		err = s.db.Close()
	}
	if s.chars != nil {
		if cerr := s.chars.Close(); err == nil {
			err = cerr
		}
	}
	return err
}

// Characters exposes the character save store (same database).
// Reads may use it directly; writes must go through
// PutCharacter/DeleteCharacter/Import so they serialize with
// document/lease writes on s.mu — two handles writing one WAL
// database otherwise hit SQLITE_BUSY_SNAPSHOT on transaction
// upgrade, which busy_timeout does not cover.
func (s *Store) Characters() *persist.SQLiteStore { return s.chars }

// PutCharacter upserts one character save (serialized write).
func (s *Store) PutCharacter(key string, data []byte, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.chars.PutRawSave(key, data, reason)
}

// DeleteCharacter deletes one character save (serialized write).
func (s *Store) DeleteCharacter(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.chars.DeleteRawSave(key)
}

// GetDocument returns a document body and version.
func (s *Store) GetDocument(name string) (body []byte, version int64, found bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	err = s.db.QueryRow("SELECT body, version FROM documents WHERE name = ?", name).Scan(&body, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, false, nil
	}
	if err != nil {
		return nil, 0, false, fmt.Errorf("savesvc: reading document %q: %w", name, err)
	}
	return body, version, true, nil
}

// PutDocument compare-and-swaps a document: version must equal
// the stored version (0 = absent). A mismatch returns
// persist.ErrDocumentConflict. The body must parse as that
// registry's document shape.
func (s *Store) PutDocument(name string, body []byte, version int64) (int64, error) {
	validate, ok := documentValidators[name]
	if !ok {
		return 0, fmt.Errorf("savesvc: unknown document %q", name)
	}
	if err := validate(body); err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.putDocumentLocked(name, body, version)
}

func (s *Store) putDocumentLocked(name string, body []byte, version int64) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var current int64
	err = tx.QueryRow("SELECT version FROM documents WHERE name = ?", name).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		current = 0
	} else if err != nil {
		return 0, fmt.Errorf("savesvc: reading document %q: %w", name, err)
	}
	if current != version {
		return 0, persist.ErrDocumentConflict
	}
	next := current + 1
	if _, err := tx.Exec(`
		INSERT INTO documents (name, body, version, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET body = excluded.body,
		  version = excluded.version, updated_at = excluded.updated_at
	`, name, body, next, s.now().UTC().Format(time.RFC3339)); err != nil {
		return 0, fmt.Errorf("savesvc: writing document %q: %w", name, err)
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return next, nil
}

// Lease is a granted account lease.
type Lease struct {
	Account   string `json:"account"`
	WorldID   int    `json:"worldId"`
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expiresAt"` // unix ms
}

// AcquireLease takes the account lease for worldID. ok=false
// means another holder's lease is still live (heldBy names its
// world); an expired lease is taken over. The token proves
// ownership for heartbeat/release.
func (s *Store) AcquireLease(account string, worldID int) (lease Lease, heldBy int, ok bool, err error) {
	tokenBytes := make([]byte, 16)
	if _, err := rand.Read(tokenBytes); err != nil {
		return Lease{}, 0, false, err
	}
	token := hex.EncodeToString(tokenBytes)
	nowMs := s.now().UnixMilli()
	expires := nowMs + s.leaseTTL.Milliseconds()

	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return Lease{}, 0, false, err
	}
	defer func() { _ = tx.Rollback() }()
	var curWorld int
	var curExpires int64
	err = tx.QueryRow("SELECT world_id, expires_at FROM leases WHERE account = ?", account).
		Scan(&curWorld, &curExpires)
	if err == nil && curExpires > nowMs {
		return Lease{}, curWorld, false, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Lease{}, 0, false, fmt.Errorf("savesvc: reading lease %q: %w", account, err)
	}
	if _, err := tx.Exec(`
		INSERT INTO leases (account, world_id, token, expires_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(account) DO UPDATE SET world_id = excluded.world_id,
		  token = excluded.token, expires_at = excluded.expires_at
	`, account, worldID, token, expires); err != nil {
		return Lease{}, 0, false, fmt.Errorf("savesvc: writing lease %q: %w", account, err)
	}
	if err := tx.Commit(); err != nil {
		return Lease{}, 0, false, err
	}
	return Lease{Account: account, WorldID: worldID, Token: token, ExpiresAt: expires}, 0, true, nil
}

// HeartbeatLease extends a lease the caller still owns (token
// match). ok=false means the lease is gone or another holder took
// it over after expiry.
func (s *Store) HeartbeatLease(account, token string) (expiresAt int64, ok bool, err error) {
	expires := s.now().UnixMilli() + s.leaseTTL.Milliseconds()
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(
		"UPDATE leases SET expires_at = ? WHERE account = ? AND token = ?",
		expires, account, token)
	if err != nil {
		return 0, false, fmt.Errorf("savesvc: heartbeat lease %q: %w", account, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, false, err
	}
	if n == 0 {
		return 0, false, nil
	}
	return expires, true, nil
}

// ReleaseLease drops a lease the caller owns. Releasing a lease
// already gone or taken over is a no-op.
func (s *Store) ReleaseLease(account, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.db.Exec(
		"DELETE FROM leases WHERE account = ? AND token = ?", account, token); err != nil {
		return fmt.Errorf("savesvc: releasing lease %q: %w", account, err)
	}
	return nil
}

// Heartbeat is one world's population report.
type Heartbeat struct {
	WorldID   int   `json:"worldId"`
	Players   int   `json:"players"`
	UpdatedAt int64 `json:"updatedAt"` // unix ms
}

// PutHeartbeat records a world's population now.
func (s *Store) PutHeartbeat(worldID, players int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.db.Exec(`
		INSERT INTO heartbeats (world_id, players, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(world_id) DO UPDATE SET players = excluded.players,
		  updated_at = excluded.updated_at
	`, worldID, players, s.now().UnixMilli()); err != nil {
		return fmt.Errorf("savesvc: writing heartbeat %d: %w", worldID, err)
	}
	return nil
}

// Heartbeats returns every world's last report.
func (s *Store) Heartbeats() ([]Heartbeat, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query("SELECT world_id, players, updated_at FROM heartbeats ORDER BY world_id")
	if err != nil {
		return nil, fmt.Errorf("savesvc: listing heartbeats: %w", err)
	}
	defer rows.Close()
	out := []Heartbeat{}
	for rows.Next() {
		var hb Heartbeat
		if err := rows.Scan(&hb.WorldID, &hb.Players, &hb.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, hb)
	}
	return out, rows.Err()
}

// ImportCharacter is one character save in an import batch, keyed
// by storage key, body in stored JSON form.
type ImportCharacter struct {
	Key  string          `json:"key"`
	Save json.RawMessage `json:"save"`
}

// ImportRequest is one import batch. Documents maps document name
// to body. Without Overwrite, existing documents/characters are
// skipped (idempotent re-runs import nothing).
type ImportRequest struct {
	Overwrite  bool                       `json:"overwrite"`
	Documents  map[string]json.RawMessage `json:"documents,omitempty"`
	Characters []ImportCharacter          `json:"characters,omitempty"`
}

// ImportResult counts one batch's outcome.
type ImportResult struct {
	DocumentsImported  int `json:"documentsImported"`
	DocumentsSkipped   int `json:"documentsSkipped"`
	CharactersImported int `json:"charactersImported"`
	CharactersSkipped  int `json:"charactersSkipped"`
	CharactersInvalid  int `json:"charactersInvalid"`
}

// Add folds another batch's counts in.
func (r *ImportResult) Add(other ImportResult) {
	r.DocumentsImported += other.DocumentsImported
	r.DocumentsSkipped += other.DocumentsSkipped
	r.CharactersImported += other.CharactersImported
	r.CharactersSkipped += other.CharactersSkipped
	r.CharactersInvalid += other.CharactersInvalid
}

// Import applies one batch. Document bodies are validated before
// anything is written, so a bad document rejects the whole batch.
// Character saves that do not parse count as invalid and are
// skipped; the rest still import.
func (s *Store) Import(req ImportRequest) (ImportResult, error) {
	var result ImportResult
	for name, body := range req.Documents {
		validate, ok := documentValidators[name]
		if !ok {
			return result, fmt.Errorf("savesvc: unknown document %q", name)
		}
		if err := validate(body); err != nil {
			return result, err
		}
	}
	for name, body := range req.Documents {
		_, version, found, err := s.GetDocument(name)
		if err != nil {
			return result, err
		}
		if found && !req.Overwrite {
			result.DocumentsSkipped++
			continue
		}
		s.mu.Lock()
		_, err = s.putDocumentLocked(name, body, version)
		s.mu.Unlock()
		if err != nil {
			return result, err
		}
		result.DocumentsImported++
	}
	for _, ch := range req.Characters {
		if !req.Overwrite {
			_, found, err := s.chars.RawSave(ch.Key)
			if err != nil {
				return result, err
			}
			if found {
				result.CharactersSkipped++
				continue
			}
		}
		if err := s.PutCharacter(ch.Key, ch.Save, "import"); err != nil {
			result.CharactersInvalid++
			continue
		}
		result.CharactersImported++
	}
	return result, nil
}

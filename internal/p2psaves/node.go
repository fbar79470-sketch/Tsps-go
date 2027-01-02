package p2psaves

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/persist"
)

// Config configures a Node. Dir holds identity/ledger/envelopes/logs.
type Config struct {
	Dir     string
	WorldID int
	// Peers are peer base URLs (http://host:port). Static list; lookup
	// orders them by XOR distance to the account hash (DHT-style).
	Peers []string
	// Trusted is extra signer pubkeys (hex) beyond own key.
	Trusted []string
	// SyncGossip pushes synchronously on Save (tests); default async.
	SyncGossip bool
	// FetchOnLoad queries peers for a newer envelope on Load.
	// Default true when peers are configured; set DisableFetch to opt out.
	DisableFetch bool
	// Rules for import validation. Violations reject an import.
	Rules  Rules
	Logger *log.Logger
	// OnLeaseLost, when set, is called (in its own goroutine) with
	// the account whose quorum lease this node held and lost: a
	// renewal failed to reach a majority, another holder took the
	// lease, or the lease expired. Saves for the account are refused
	// from that moment; the callback is the caller's chance to kick
	// the player so the new holder's world owns the account. See
	// SetOnLeaseLost to install it after construction.
	OnLeaseLost func(account string)
	// HTTPClient overrides the peer client (tests).
	HTTPClient *http.Client
	Now        func() time.Time
	// AccountOf resolves a character name to its owning account
	// key (the accounts registry's AccountOf). Leases are taken
	// per account at login, but saves/trades/kicks name the
	// character, and an alt character's name differs from the
	// account (primary) name: without this mapping a renamed/alt
	// character escapes lease-loss save refusal and the kick.
	// Nil = identity mapping (character name is the account).
	AccountOf func(character string) (account string, ok bool)
	// RequireLease makes EnsureLease (the pre-trade gate) refuse
	// when this node holds no lease for the account. Set when
	// the p2p quorum lease is the login lease backend; leave
	// unset when a central backend owns leases (this node then
	// never holds one and must not block trades).
	RequireLease bool
}

// Bundle is the gossip / export unit: head envelope, optional chain
// intermediates (for a peer that missed saves), and the full log.
type Bundle struct {
	Envelope *Envelope   `json:"envelope"`
	Chain    []*Envelope `json:"chain,omitempty"`
	Events   []Event     `json:"events,omitempty"`
}

// Node is one world's p2p save participant.
type Node struct {
	cfg    Config
	id     *Identity
	trust  *TrustSet
	logger *log.Logger
	client *http.Client

	// leaseRenewInterval is the quorum-lease renewal period;
	// LeaseTTL/3 in production, shrunk by tests.
	leaseRenewInterval time.Duration

	mu           sync.Mutex
	ledger       *Ledger
	heads        map[string]*Envelope // storage key -> head envelope
	logs         map[string]*Log
	leases       map[string]*leaseRecord // account -> lease granted by this node
	held         map[string]*heldLease   // normalized account -> lease held by this node
	forks        []ForkRecord
	onLeaseLost  func(account string)
	accountOf    func(character string) (string, bool)
	requireLease bool
	// applied is storage key -> the newest envelope seq known to
	// be written into the local character save. Gossip advances
	// heads without touching the character; Load compares head
	// vs applied and imports the head instead of returning the
	// stale local save (the B->A->B item-resurrection dupe).
	applied map[string]appliedRecord
}

// NewNode loads/creates identity + ledger + heads/logs under cfg.Dir.
func NewNode(cfg Config) (*Node, error) {
	if cfg.Dir == "" {
		return nil, errors.New("p2psaves: Config.Dir required")
	}
	if cfg.WorldID == 0 {
		cfg.WorldID = 1
	}
	if err := os.MkdirAll(cfg.Dir, 0o700); err != nil {
		return nil, err
	}
	id, err := LoadOrCreateIdentity(filepath.Join(cfg.Dir, "identity.key"))
	if err != nil {
		return nil, err
	}
	trust, err := NewTrustSet(id, cfg.Trusted)
	if err != nil {
		return nil, err
	}
	logger := cfg.Logger
	if logger == nil {
		logger = log.Default()
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Second}
	}
	n := &Node{
		cfg: cfg, id: id, trust: trust, logger: logger, client: client,
		leaseRenewInterval: LeaseTTL / 3,
		ledger:             &Ledger{Entries: map[string]LedgerEntry{}},
		heads:              map[string]*Envelope{}, logs: map[string]*Log{},
		leases:       map[string]*leaseRecord{},
		held:         map[string]*heldLease{},
		onLeaseLost:  cfg.OnLeaseLost,
		accountOf:    cfg.AccountOf,
		requireLease: cfg.RequireLease,
		applied:      map[string]appliedRecord{},
	}
	if data, err := os.ReadFile(filepath.Join(cfg.Dir, "ledger.json")); err == nil {
		if err := json.Unmarshal(data, n.ledger); err != nil {
			return nil, fmt.Errorf("p2psaves: parsing ledger: %w", err)
		}
		if n.ledger.Entries == nil {
			n.ledger.Entries = map[string]LedgerEntry{}
		}
	}
	if data, err := os.ReadFile(n.forksPath()); err == nil {
		if err := json.Unmarshal(data, &n.forks); err != nil {
			// Fork records are operator evidence, not chain state:
			// warn and start empty rather than brick the node.
			logger.Printf("[p2p] WARNING: fork records unreadable, starting with none: %v", err)
			n.forks = nil
		}
	}
	if data, err := os.ReadFile(filepath.Join(cfg.Dir, "applied.json")); err == nil {
		if err := json.Unmarshal(data, &n.applied); err != nil {
			// Unreadable applied state must not brick the node,
			// but it also must not be trusted: starting empty
			// makes Load re-import every head (idempotent)
			// rather than risk returning a stale save.
			logger.Printf("[p2p] WARNING: applied-seq records unreadable, re-importing heads on load: %v", err)
			n.applied = map[string]appliedRecord{}
		}
		if n.applied == nil {
			n.applied = map[string]appliedRecord{}
		}
	}
	// Reload heads from ledger entries' envelope files. The ledger
	// is the commit marker (written last, after log + envelope), so
	// a head the ledger names must have its envelope and log on
	// disk; anything missing is corruption to surface, not skip.
	for key, entry := range n.ledger.Entries {
		env, err := n.readEnvelopeFile(key, entry.Seq)
		if err != nil {
			logger.Printf("[p2p] WARNING: ledger head %s seq %d has no readable envelope file: %v", key, entry.Seq, err)
			continue
		}
		n.heads[key] = env
		n.recoverLogLocked(key, env)
	}
	return n, nil
}

// recoverLogLocked reconciles one account's on-disk log with its
// committed head at startup. A crash between writing the log and
// writing the ledger (the commit marker) leaves an uncommitted save
// tail: diff events plus a checkpoint for head.Seq+1 that the ledger
// never adopted. Truncate back to the head's LogLen so the next
// save diffs from the committed head instead of double-counting.
// A tail of trade events only is legitimate (recorded after the
// last save, bound by the next checkpoint) and is kept. Caller
// holds mu (or is NewNode, before the node is shared).
func (n *Node) recoverLogLocked(key string, head *Envelope) {
	data, err := os.ReadFile(n.logPath(key))
	if err != nil {
		if head.LogLen > 0 {
			n.logger.Printf("[p2p] WARNING: %s head seq %d binds %d log events but the log file is unreadable: %v", key, head.Seq, head.LogLen, err)
		}
		return
	}
	events, err := DecodeJSONL(data)
	if err != nil {
		n.logger.Printf("[p2p] WARNING: %s log file does not decode: %v", key, err)
		return
	}
	if uint64(len(events)) < head.LogLen {
		n.logger.Printf("[p2p] WARNING: %s log has %d events, head seq %d binds %d: log is truncated/corrupt, saves will refuse until repaired", key, len(events), head.Seq, head.LogLen)
		return
	}
	if head.LogLen > 0 && events[head.LogLen-1].Hash != head.LogHead {
		n.logger.Printf("[p2p] WARNING: %s log head at %d does not match envelope seq %d logHead: local log forked/corrupt, saves will refuse until repaired", key, head.LogLen, head.Seq)
		return
	}
	for _, ev := range events[head.LogLen:] {
		if ev.Type != EventCheckpoint {
			continue
		}
		// Uncommitted save tail from a crash before the ledger
		// commit marker landed. Roll the log back to the head.
		n.logger.Printf("[p2p] %s: truncating uncommitted log tail (%d events past head seq %d, checkpoint present) left by a crash before ledger commit", key, uint64(len(events))-head.LogLen, head.Seq)
		truncated, err := EncodeJSONL(events[:head.LogLen])
		if err == nil {
			err = writeFileAtomic(n.logPath(key), truncated, 0o600)
		}
		if err != nil {
			n.logger.Printf("[p2p] WARNING: %s truncating uncommitted log tail: %v", key, err)
		}
		return
	}
}

// Identity exposes the node's identity (public key for allowlisting).
func (n *Node) Identity() *Identity { return n.id }

// Trust exposes the trust set.
func (n *Node) Trust() *TrustSet { return n.trust }

func (n *Node) now() time.Time {
	if n.cfg.Now != nil {
		return n.cfg.Now()
	}
	return time.Now()
}

func fileKey(storageKey string) string {
	return strings.ReplaceAll(storageKey, ":", "__")
}

func (n *Node) envelopePath(key string, seq uint64) string {
	return filepath.Join(n.cfg.Dir, "envelopes", fileKey(key), strconv.FormatUint(seq, 10)+".json")
}

func (n *Node) logPath(key string) string {
	return filepath.Join(n.cfg.Dir, "logs", fileKey(key)+".jsonl")
}

// writeFileAtomic durably replaces path with data: write a temp
// file in the same directory, fsync it, rename over the target,
// then fsync the directory so the rename itself survives a crash.
// Group writes (log + envelopes + ledger) order the ledger last as
// the commit marker; see acceptBundleLocked / recordSaveLocked and
// the startup recovery in recoverLogLocked.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op once renamed
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	return syncDir(dir)
}

// syncDir fsyncs a directory so a rename inside it is durable.
func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

func (n *Node) readEnvelopeFile(key string, seq uint64) (*Envelope, error) {
	data, err := os.ReadFile(n.envelopePath(key, seq))
	if err != nil {
		return nil, err
	}
	var env Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, err
	}
	return &env, nil
}

func (n *Node) persistLedgerLocked() error {
	data, err := json.MarshalIndent(n.ledger, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(n.cfg.Dir, "ledger.json"), data, 0o600)
}

// writeEnvelopeFileLocked writes one envelope file durably without
// touching heads/ledger: callers commit in-memory state and the
// ledger (the commit marker) only after every file of the group is
// on disk. An envelope file orphaned by a crash before the ledger
// write is a valid chain extension the ledger simply has not
// adopted yet; it is never a fork, because forks are rejected
// during validation, before any file is written.
func (n *Node) writeEnvelopeFileLocked(env *Envelope) error {
	key := persist.ProfileStorageKey(env.Account, persist.Profile(env.Profile))
	data, err := json.Marshal(env)
	if err != nil {
		return err
	}
	return writeFileAtomic(n.envelopePath(key, env.Seq), data, 0o600)
}

func (n *Node) loadLogLocked(key, account, profile string) (*Log, error) {
	if l, ok := n.logs[key]; ok {
		return l, nil
	}
	l := &Log{Account: account, Profile: profile}
	if data, err := os.ReadFile(n.logPath(key)); err == nil {
		events, err := DecodeJSONL(data)
		if err != nil {
			return nil, err
		}
		l.Events = events
	}
	n.logs[key] = l
	return l, nil
}

func (n *Node) persistLogLocked(key string, events []Event) error {
	data, err := EncodeJSONL(events)
	if err != nil {
		return err
	}
	return writeFileAtomic(n.logPath(key), data, 0o600)
}

// Head returns the local head envelope for a character, if any.
func (n *Node) Head(account string, profile persist.Profile) *Envelope {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.heads[persist.StorageKey(account, profile)]
}

// appliedRecord is the newest envelope known written into the
// local character save for one storage key, persisted to
// applied.json. Seq 0 / absent means "never applied here" (or a
// pre-applied-tracking node): Load then imports the head rather
// than trusting the local save, which gossip may have left stale.
type appliedRecord struct {
	Seq  uint64 `json:"seq"`
	Hash string `json:"hash"`
}

// ErrStaleSave refuses a save whose base character predates the
// ledger head: gossip advanced the head (another world saved a
// newer character) but this node's character save was never
// updated, so saving the stale character would resurrect items
// the newer save spent/traded away. The player must reload
// (Load imports the head) before saving again.
var ErrStaleSave = errors.New("p2psaves: local character is stale vs ledger head; reload required")

// AppliedSeq returns the envelope seq last written to the local
// character save for a character (0 = never / unknown).
func (n *Node) AppliedSeq(account string, profile persist.Profile) uint64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.applied[persist.StorageKey(account, profile)].Seq
}

// markAppliedLocked records env as written into the local
// character save and persists applied.json. A persist failure is
// logged, not fatal: the in-memory record stands, and after a
// restart the stale record only causes an idempotent re-import
// of the same head on Load. Caller holds mu.
func (n *Node) markAppliedLocked(env *Envelope) {
	if env == nil {
		return
	}
	key := persist.ProfileStorageKey(env.Account, persist.Profile(env.Profile))
	hash, _ := env.Hash()
	if cur, ok := n.applied[key]; ok && cur.Seq >= env.Seq {
		return
	}
	n.applied[key] = appliedRecord{Seq: env.Seq, Hash: hash}
	data, err := json.MarshalIndent(n.applied, "", "  ")
	if err == nil {
		err = writeFileAtomic(filepath.Join(n.cfg.Dir, "applied.json"), data, 0o600)
	}
	if err != nil {
		n.logger.Printf("[p2p] WARNING: persisting applied seq %s=%d: %v", key, env.Seq, err)
	}
}

// CheckSaveFresh refuses (ErrStaleSave) when the ledger head for
// save's character is newer than the seq applied to the local
// character save. Store.Save runs it before the underlying
// write, so a stale character never lands locally either;
// recordSaveLocked re-checks under the same lock discipline.
func (n *Node) CheckSaveFresh(save *persist.PlayerSave) error {
	if save == nil {
		return errors.New("p2psaves: nil save")
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	key := persist.StorageKey(save.DisplayName, save.EffectiveProfile())
	if head := n.heads[key]; head != nil && n.applied[key].Seq < head.Seq {
		return fmt.Errorf("%w: %s head seq %d, applied seq %d",
			ErrStaleSave, key, head.Seq, n.applied[key].Seq)
	}
	return nil
}

// MarkApplied records env as written into the local character
// save (Store.Import after a successful import).
func (n *Node) MarkApplied(env *Envelope) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.markAppliedLocked(env)
}

// Export returns the player-held bundle for a character.
func (n *Node) Export(account string, profile persist.Profile) (*Bundle, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	key := persist.StorageKey(account, profile)
	head := n.heads[key]
	if head == nil {
		return nil, persist.ErrSaveNotFound
	}
	l, err := n.loadLogLocked(key, head.Account, head.Profile)
	if err != nil {
		return nil, err
	}
	// Export exactly the log the head envelope binds. Events past
	// LogLen (trades recorded after the last save) are not part of
	// this envelope yet; the next save's checkpoint binds them.
	// Sending them would break the exact logHead/logLen binding
	// receivers now enforce.
	if uint64(len(l.Events)) < head.LogLen {
		return nil, fmt.Errorf("p2psaves: local log for %s has %d events, head seq %d binds %d", key, len(l.Events), head.Seq, head.LogLen)
	}
	return &Bundle{Envelope: head, Events: append([]Event(nil), l.Events[:head.LogLen]...)}, nil
}

// recordSaveLocked diffs prev->next into the log, checkpoints, issues
// the next envelope and persists log+envelope+ledger (ledger last:
// the commit marker). In-memory log/head/ledger move only after
// every write succeeds, so a failed or crashed save never leaves
// memory ahead of the committed ledger. Caller holds mu.
func (n *Node) recordSaveLocked(save *persist.PlayerSave, reason string) (*Envelope, error) {
	account := persist.NormalizeUsername(save.DisplayName)
	profile := save.EffectiveProfile()
	key := persist.StorageKey(save.DisplayName, profile)
	if err := n.checkLeaseLocked(account); err != nil {
		return nil, err
	}
	prev := n.heads[key]
	var prevSave *persist.PlayerSave
	accountID := ""
	if prev != nil {
		decoded, err := prev.DecodeSave()
		if err != nil {
			return nil, err
		}
		prevSave = decoded
		accountID = prev.AccountID
	}
	if prev != nil && n.applied[key].Seq < prev.Seq {
		// The head advanced (gossip) without this node's
		// character save being updated: the save being recorded
		// is based on a stale character and would resurrect
		// whatever the newer head spent. Refuse; Load imports
		// the head and marks it applied. (Store.Save writes the
		// underlying store before recording, so it checks this
		// too, before that write — see Store.Save.)
		return nil, fmt.Errorf("%w: %s head seq %d, applied seq %d",
			ErrStaleSave, key, prev.Seq, n.applied[key].Seq)
	}
	l, err := n.loadLogLocked(key, account, string(profile))
	if err != nil {
		return nil, err
	}
	// The local log must be exactly the committed head's log plus
	// optional trade events past it. Anything else (log without a
	// head, head without its log, divergent head hash) means local
	// corruption or an unrecovered crash tail: refuse loudly
	// instead of compounding it into a chain peers will reject.
	genesis := prev == nil || prev.LogLen == 0
	switch {
	case genesis && len(l.Events) > 0:
		return nil, fmt.Errorf("p2psaves: %s has %d log events but no committed head envelope; refusing to save over a diverged log", key, len(l.Events))
	case !genesis && uint64(len(l.Events)) < prev.LogLen:
		return nil, fmt.Errorf("p2psaves: %s log has %d events, head seq %d binds %d; refusing to save over a truncated log", key, len(l.Events), prev.Seq, prev.LogLen)
	case !genesis && l.Events[prev.LogLen-1].Hash != prev.LogHead:
		return nil, fmt.Errorf("p2psaves: %s log diverges from head seq %d logHead; refusing to save over a forked log", key, prev.Seq)
	}
	now := n.now()
	sanitized := SanitizeSave(save)
	saveJSON, err := json.Marshal(sanitized)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(saveJSON)
	saveHash := hex.EncodeToString(sum[:])
	// Build the next log on a copy; commit it only once durable.
	work := &Log{Account: account, Profile: string(profile),
		Events: append([]Event(nil), l.Events...)}
	diffFrom := prevSave
	if genesis {
		diffFrom = nil // seed genesis from this save
	}
	if _, err := work.DiffEvents(n.id, n.cfg.WorldID, diffFrom, sanitized, DiffOptions{}, now); err != nil {
		return nil, err
	}
	nextSeq := uint64(1)
	if prev != nil {
		nextSeq = prev.Seq + 1
	}
	if _, err := work.Append(n.id, n.cfg.WorldID, EventCheckpoint, CheckpointPayload{
		EnvelopeSeq: nextSeq, SaveHash: saveHash, Reason: reason,
	}, now); err != nil {
		return nil, err
	}
	head, logLen := work.Head()
	env, err := IssueEnvelopeRaw(n.id, n.cfg.WorldID, account, profile, accountID, prev, saveJSON, head, logLen, now)
	if err != nil {
		return nil, err
	}
	if err := n.persistLogLocked(key, work.Events); err != nil {
		return nil, err
	}
	if err := n.writeEnvelopeFileLocked(env); err != nil {
		return nil, err
	}
	scratch := n.ledger.clone()
	if err := scratch.Record(env); err != nil {
		return nil, err
	}
	oldLedger := n.ledger
	n.ledger = scratch
	if err := n.persistLedgerLocked(); err != nil {
		n.ledger = oldLedger
		return nil, err
	}
	l.Events = work.Events
	n.heads[key] = env
	// Store.Save wrote the underlying character before recording,
	// so this envelope is by construction applied locally.
	n.markAppliedLocked(env)
	return env, nil
}

// RecordTrade appends a trade event to an account's log. The item
// balance effect lands via the next save-diff; this is attribution
// for pair validation.
func (n *Node) RecordTrade(account string, profile persist.Profile, p TradePayload) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	normalized := persist.NormalizeUsername(account)
	if err := n.checkLeaseLocked(normalized); err != nil {
		return err
	}
	key := persist.StorageKey(account, profile)
	l, err := n.loadLogLocked(key, normalized, string(profile))
	if err != nil {
		return err
	}
	if len(l.Events) == 0 {
		// No genesis yet: trade attribution without a log to bind to
		// would fail replay totals; the first save creates genesis
		// including post-trade balances. Skip rather than corrupt.
		return nil
	}
	work := &Log{Account: l.Account, Profile: l.Profile,
		Events: append([]Event(nil), l.Events...)}
	if _, err := work.Append(n.id, n.cfg.WorldID, EventTrade, p, n.now()); err != nil {
		return err
	}
	if err := n.persistLogLocked(key, work.Events); err != nil {
		return err
	}
	l.Events = work.Events
	return nil
}

// ErrNeedChain reports a bundle whose envelope jumps past the known
// head; HeadSeq is the seq the receiver needs intermediates after.
type ErrNeedChain struct{ HeadSeq uint64 }

func (e *ErrNeedChain) Error() string {
	return fmt.Sprintf("p2psaves: need envelope chain after seq %d", e.HeadSeq)
}

// ErrFork reports a bundle that forks from the locally known chain:
// same seq different hash, an extension of a different head, a
// different account id for a known account, or a log that diverges
// from the local log. Fork resolution is deliberately conservative
// and deterministic: the first-seen local chain wins, the remote
// fork is quarantined (never persisted as envelope/log, ledger
// untouched) and recorded in Forks() / forks.json for an operator
// to resolve by hand. There is no automatic merge or
// higher-seq-wins rule: either could silently roll back or
// duplicate a character, which is exactly what the ledger exists
// to prevent.
var ErrFork = errors.New("p2psaves: bundle forks from known chain (quarantined; see Forks)")

// ForkRecord is one quarantined fork sighting, persisted to
// forks.json so it survives restart and is operator-visible via
// Node.Forks and GET /v1/forks.
type ForkRecord struct {
	Account       string `json:"account"`
	Profile       string `json:"profile"`
	Reason        string `json:"reason"` // seq-hash | prev-hash | account-id | log
	LocalSeq      uint64 `json:"localSeq"`
	LocalHash     string `json:"localHash"`
	RemoteSeq     uint64 `json:"remoteSeq"`
	RemoteHash    string `json:"remoteHash"`
	RemoteSigner  string `json:"remoteSigner"`
	RemoteWorldID int    `json:"remoteWorldId"`
	DetectedAt    int64  `json:"detectedAt"` // epoch ms
}

// maxForkRecords bounds forks.json; identical sightings are deduped,
// so reaching the cap means many distinct forks. Oldest drop first.
const maxForkRecords = 4096

func (n *Node) forksPath() string {
	return filepath.Join(n.cfg.Dir, "forks.json")
}

// Forks returns the quarantined fork records, oldest first.
func (n *Node) Forks() []ForkRecord {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]ForkRecord(nil), n.forks...)
}

// recordForkLocked persists a fork sighting (deduped) and logs it
// loudly. This is the one piece of state a rejected bundle leaves
// behind, by design: quarantine evidence, not chain state.
func (n *Node) recordForkLocked(rec ForkRecord) {
	for _, existing := range n.forks {
		if existing.Account == rec.Account && existing.Profile == rec.Profile &&
			existing.Reason == rec.Reason && existing.LocalHash == rec.LocalHash &&
			existing.RemoteHash == rec.RemoteHash && existing.RemoteSeq == rec.RemoteSeq {
			return // already recorded; gossip retries must not grow the file
		}
	}
	rec.DetectedAt = n.now().UnixMilli()
	n.forks = append(n.forks, rec)
	if len(n.forks) > maxForkRecords {
		n.forks = append([]ForkRecord(nil), n.forks[len(n.forks)-maxForkRecords:]...)
	}
	n.logger.Printf("[p2p] FORK quarantined: %s/%s reason=%s local seq %d %s remote seq %d %s signer %s world %d (local chain kept; operator resolution required)",
		rec.Account, rec.Profile, rec.Reason, rec.LocalSeq, rec.LocalHash,
		rec.RemoteSeq, rec.RemoteHash, rec.RemoteSigner, rec.RemoteWorldID)
	data, err := json.MarshalIndent(n.forks, "", "  ")
	if err == nil {
		err = writeFileAtomic(n.forksPath(), data, 0o600)
	}
	if err != nil {
		n.logger.Printf("[p2p] WARNING: persisting fork record: %v", err)
	}
}

// bundlePlan is a fully validated bundle ready to commit: the
// envelopes that extend the chain (in seq order, head last), the
// simulated post-accept ledger, and whether the bundle log extends
// the local log and should replace it.
type bundlePlan struct {
	key       string
	toPersist []*Envelope
	scratch   *Ledger
	adoptLog  bool
	headIsNew bool
	// truncateTail: adoptLog replaces a local log whose
	// uncommitted tail (past the head) diverged from the bundle.
	truncateTail bool
}

// AcceptBundle verifies and stores a gossiped/imported bundle. It
// does not write the character save itself (see Store.Import); it
// advances ledger/head/log.
//
// The whole bundle — every chain intermediate, the head envelope,
// and the full action log with replay — is validated before any of
// it is persisted, so a rejected bundle leaves no envelope, log, or
// ledger state behind (a fork sighting record is the sole,
// deliberate exception). A log is required on every bundle: the
// envelope's logHead/logLen must match the supplied events exactly,
// and replaying them must reproduce the envelope save. The only
// logless bundle accepted is a genesis envelope (seq 1, logLen 0)
// whose save is the empty replay state.
func (n *Node) AcceptBundle(bundle *Bundle) error {
	if bundle == nil || bundle.Envelope == nil {
		return errors.New("p2psaves: empty bundle")
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	plan, err := n.validateBundleLocked(bundle)
	if err != nil {
		return err
	}
	return n.commitBundleLocked(bundle, plan)
}

// ImportBundle validates a bundle, runs writeSave (the caller's
// underlying-store write of the imported character), then commits
// the bundle, all under the node lock. Ordering matters for crash
// safety: the character save lands before the ledger commit marker,
// so a crash in between re-imports idempotently on next load
// instead of leaving the ledger ahead of the local save; and
// validation runs first, so a rejected (e.g. forked) bundle never
// overwrites the local character.
func (n *Node) ImportBundle(bundle *Bundle, writeSave func() error) error {
	if bundle == nil || bundle.Envelope == nil {
		return errors.New("p2psaves: empty bundle")
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	plan, err := n.validateBundleLocked(bundle)
	if err != nil {
		return err
	}
	if writeSave != nil {
		if err := writeSave(); err != nil {
			return err
		}
	}
	return n.commitBundleLocked(bundle, plan)
}

// validateBundleLocked checks a bundle end to end without
// persisting chain state: signatures, account consistency, chain
// continuity simulated on a scratch ledger (fork / need-chain /
// stale detection), exact log binding, replay validation, each
// intermediate's log-prefix binding, and the bundle log's prefix
// relation to the local log.
func (n *Node) validateBundleLocked(bundle *Bundle) (*bundlePlan, error) {
	env := bundle.Envelope
	if err := env.Verify(n.trust); err != nil {
		return nil, err
	}
	if env.AccountID == "" {
		// Every issued envelope carries the account id minted at
		// genesis; an empty one would erase the ledger's known id
		// and weaken username-collision detection.
		return nil, errors.New("p2psaves: envelope missing account id")
	}
	key := persist.ProfileStorageKey(env.Account, persist.Profile(env.Profile))
	chain := append([]*Envelope(nil), bundle.Chain...)
	sort.Slice(chain, func(i, j int) bool { return chain[i].Seq < chain[j].Seq })
	for _, mid := range chain {
		if mid == nil {
			return nil, errors.New("p2psaves: nil chain envelope")
		}
		if err := mid.Verify(n.trust); err != nil {
			return nil, err
		}
		if mid.Account != env.Account || mid.Profile != env.Profile {
			return nil, errors.New("p2psaves: chain envelope account mismatch")
		}
		if mid.AccountID == "" {
			return nil, errors.New("p2psaves: chain envelope missing account id")
		}
		if mid.Seq > env.Seq {
			return nil, fmt.Errorf("p2psaves: chain envelope seq %d past head seq %d", mid.Seq, env.Seq)
		}
	}

	// Simulate the chain on a scratch ledger. Nothing is persisted
	// in this loop; a fork, gap, or stale head rejects the bundle
	// with local state untouched.
	plan := &bundlePlan{key: key, scratch: n.ledger.clone()}
	entry, haveEntry := plan.scratch.Head(env.Account, persist.Profile(env.Profile))
	ordered := append(append([]*Envelope(nil), chain...), env)
	for _, e := range ordered {
		hash, err := e.Hash()
		if err != nil {
			return nil, err
		}
		if !haveEntry {
			// Fresh account (or fresh node catching up): the first
			// envelope anchors the chain. A genesis must not claim
			// a predecessor; a later seq is accepted as the anchor
			// only with its full log, validated below.
			if e.Seq == 1 && e.PrevHash != "" {
				return nil, errors.New("p2psaves: genesis envelope carries a prevHash")
			}
			if err := plan.scratch.Record(e); err != nil {
				return nil, err
			}
			entry, haveEntry = plan.scratch.Head(env.Account, persist.Profile(env.Profile))
			plan.toPersist = append(plan.toPersist, e)
			continue
		}
		if entry.AccountID != "" && e.AccountID != "" && entry.AccountID != e.AccountID {
			n.recordForkLocked(ForkRecord{
				Account: env.Account, Profile: env.Profile, Reason: "account-id",
				LocalSeq: entry.Seq, LocalHash: entry.Hash,
				RemoteSeq: e.Seq, RemoteHash: hash,
				RemoteSigner: e.Signer, RemoteWorldID: e.WorldID,
			})
			return nil, fmt.Errorf("%w: account id mismatch at seq %d", ErrFork, e.Seq)
		}
		switch {
		case e.Seq <= entry.Seq:
			// Already-known territory: identical is an idempotent
			// re-gossip, different is a fork. Compare against the
			// ledger head hash, or the stored envelope file for
			// older seqs.
			knownHash := ""
			if e.Seq == entry.Seq {
				knownHash = entry.Hash
			} else if stored, err := n.readEnvelopeFile(key, e.Seq); err == nil {
				knownHash, _ = stored.Hash()
			}
			if knownHash != "" && knownHash != hash {
				n.recordForkLocked(ForkRecord{
					Account: env.Account, Profile: env.Profile, Reason: "seq-hash",
					LocalSeq: e.Seq, LocalHash: knownHash,
					RemoteSeq: e.Seq, RemoteHash: hash,
					RemoteSigner: e.Signer, RemoteWorldID: e.WorldID,
				})
				return nil, fmt.Errorf("%w: seq %d hash differs from known envelope", ErrFork, e.Seq)
			}
			if e == env && e.Seq < entry.Seq {
				return nil, ErrStaleEnvelope // rollback to a known older head
			}
			// Identical intermediate/head already held: skip.
		case e.Seq == entry.Seq+1:
			if e.PrevHash != entry.Hash {
				n.recordForkLocked(ForkRecord{
					Account: env.Account, Profile: env.Profile, Reason: "prev-hash",
					LocalSeq: entry.Seq, LocalHash: entry.Hash,
					RemoteSeq: e.Seq, RemoteHash: hash,
					RemoteSigner: e.Signer, RemoteWorldID: e.WorldID,
				})
				return nil, fmt.Errorf("%w: seq %d extends a different head", ErrFork, e.Seq)
			}
			if err := plan.scratch.Record(e); err != nil {
				return nil, err
			}
			entry, _ = plan.scratch.Head(env.Account, persist.Profile(env.Profile))
			plan.toPersist = append(plan.toPersist, e)
		default: // e.Seq > entry.Seq+1
			return nil, &ErrNeedChain{HeadSeq: entry.Seq}
		}
	}
	if head := n.heads[key]; head == nil || head.Seq < env.Seq {
		plan.headIsNew = true
		if len(plan.toPersist) == 0 {
			// Ledger already at this head but the envelope file was
			// unreadable at startup: rewrite it from the bundle.
			plan.toPersist = []*Envelope{env}
		}
	}

	// The log is mandatory and must bind exactly to the head
	// envelope and replay to its save. This runs for every bundle,
	// including idempotent re-gossip and genesis.
	violations, err := ValidateEnvelopeAndLog(env, bundle.Events, n.trust, n.cfg.Rules)
	if err != nil {
		return nil, err
	}
	if len(violations) > 0 {
		return nil, fmt.Errorf("p2psaves: bundle failed replay validation: %v", violations)
	}
	// Each intermediate must bind to the corresponding prefix of
	// the bundle log: its logLen-th event is its checkpoint.
	for _, mid := range chain {
		if err := checkLogPrefixBinding(mid, bundle.Events); err != nil {
			return nil, err
		}
	}
	// The bundle log and the local log must agree on the
	// committed prefix (the local head's LogLen events). Bundle
	// extends local: adopt it. Local extends bundle with events
	// past the head (trades recorded after the last save, or
	// re-gossip of an older head): keep local. Divergence
	// *within* the committed prefix is a fork. Divergence only
	// in the local tail past the head is not: those events were
	// never checkpointed into an envelope and never gossiped
	// (e.g. a trade recorded, then the world crashed before the
	// save; the player logged in elsewhere and saved there).
	// The peer chain — already validated above to extend the
	// committed head — wins and the uncommitted tail is
	// truncated, instead of quarantining the good chain as a
	// false fork.
	l, err := n.loadLogLocked(key, env.Account, env.Profile)
	if err != nil {
		return nil, err
	}
	var committedLen uint64
	var committedHead *Envelope
	if head := n.heads[key]; head != nil {
		committedLen = head.LogLen
		committedHead = head
	}
	shared := min(len(l.Events), len(bundle.Events))
	divergeAt := -1
	for i := 0; i < shared; i++ {
		if l.Events[i].Hash != bundle.Events[i].Hash {
			divergeAt = i
			break
		}
	}
	if divergeAt >= 0 {
		if uint64(divergeAt) >= committedLen &&
			(committedHead == nil || env.Seq > committedHead.Seq) &&
			uint64(len(bundle.Events)) >= committedLen &&
			(committedLen == 0 || bundle.Events[committedLen-1].Hash == committedHead.LogHead) {
			headSeq := uint64(0)
			if committedHead != nil {
				headSeq = committedHead.Seq
			}
			n.logger.Printf("[p2p] %s: truncating %d uncommitted local log events past head seq %d (never checkpointed/gossiped); peer chain seq %d wins",
				key, uint64(len(l.Events))-committedLen, headSeq, env.Seq)
			plan.adoptLog = true // replace local log incl. tail, even if shorter
			plan.truncateTail = true
			return plan, nil
		}
		localHead, _ := l.Head()
		remoteHead := ""
		if len(bundle.Events) > 0 {
			remoteHead = bundle.Events[len(bundle.Events)-1].Hash
		}
		n.recordForkLocked(ForkRecord{
			Account: env.Account, Profile: env.Profile, Reason: "log",
			LocalSeq: env.Seq, LocalHash: localHead,
			RemoteSeq: env.Seq, RemoteHash: remoteHead,
			RemoteSigner: env.Signer, RemoteWorldID: env.WorldID,
		})
		return nil, fmt.Errorf("%w: bundle log diverges from local log at event %d (committed prefix %d)", ErrFork, divergeAt, committedLen)
	}
	plan.adoptLog = len(bundle.Events) > len(l.Events)
	return plan, nil
}

// checkLogPrefixBinding verifies an intermediate envelope binds to
// the bundle log prefix of its logLen: that prefix's last event is
// the checkpoint for this envelope's seq and save hash. A logless
// intermediate is only consistent at genesis (seq 1, logLen 0).
func checkLogPrefixBinding(mid *Envelope, events []Event) error {
	if mid.LogLen == 0 {
		if mid.Seq == 1 && mid.LogHead == "" {
			return nil
		}
		return fmt.Errorf("p2psaves: chain envelope seq %d carries no log binding", mid.Seq)
	}
	if mid.LogLen > uint64(len(events)) {
		return fmt.Errorf("p2psaves: chain envelope seq %d logLen %d past bundle log %d", mid.Seq, mid.LogLen, len(events))
	}
	last := events[mid.LogLen-1]
	if last.Hash != mid.LogHead {
		return fmt.Errorf("p2psaves: chain envelope seq %d logHead does not match bundle log prefix", mid.Seq)
	}
	if last.Type != EventCheckpoint {
		return fmt.Errorf("p2psaves: chain envelope seq %d log prefix does not end in a checkpoint", mid.Seq)
	}
	var p CheckpointPayload
	if err := json.Unmarshal(last.Payload, &p); err != nil {
		return fmt.Errorf("p2psaves: chain envelope seq %d checkpoint payload: %w", mid.Seq, err)
	}
	if p.EnvelopeSeq != mid.Seq || p.SaveHash != mid.SaveHash {
		return fmt.Errorf("p2psaves: chain envelope seq %d checkpoint does not bind its save", mid.Seq)
	}
	return nil
}

// commitBundleLocked persists a validated bundle as one group:
// log first, then envelope files, then the ledger as commit
// marker, each write fsynced (writeFileAtomic). In-memory
// head/log/ledger move only after the ledger write succeeds; on
// any failure they stay at the previously committed state. Files
// written before a failure are valid chain extensions the ledger
// has not adopted; startup recovery rolls back an uncommitted log
// tail, and a later re-gossip of the same bundle commits cleanly.
func (n *Node) commitBundleLocked(bundle *Bundle, plan *bundlePlan) error {
	env := bundle.Envelope
	if plan.adoptLog {
		if err := n.persistLogLocked(plan.key, bundle.Events); err != nil {
			return err
		}
	}
	for _, e := range plan.toPersist {
		if err := n.writeEnvelopeFileLocked(e); err != nil {
			return err
		}
	}
	if len(plan.toPersist) > 0 {
		oldLedger := n.ledger
		n.ledger = plan.scratch
		if err := n.persistLedgerLocked(); err != nil {
			n.ledger = oldLedger
			return err
		}
	}
	if plan.adoptLog {
		if l, err := n.loadLogLocked(plan.key, env.Account, env.Profile); err == nil {
			l.Events = append([]Event(nil), bundle.Events...)
		}
	}
	if plan.headIsNew {
		n.heads[plan.key] = env
	}
	return nil
}

// chainAfter returns local envelopes with seq in (after, before).
func (n *Node) chainAfter(key string, after, before uint64) []*Envelope {
	var out []*Envelope
	for seq := after + 1; seq < before; seq++ {
		if env, err := n.readEnvelopeFile(key, seq); err == nil {
			out = append(out, env)
		}
	}
	return out
}

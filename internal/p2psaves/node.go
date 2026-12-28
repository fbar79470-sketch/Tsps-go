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
	// HTTPClient overrides the peer client (tests).
	HTTPClient *http.Client
	Now        func() time.Time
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

	mu     sync.Mutex
	ledger *Ledger
	heads  map[string]*Envelope // storage key -> head envelope
	logs   map[string]*Log
	leases map[string]*leaseRecord // account -> lease granted by this node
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
		ledger: &Ledger{Entries: map[string]LedgerEntry{}},
		heads:  map[string]*Envelope{}, logs: map[string]*Log{},
		leases: map[string]*leaseRecord{},
	}
	if data, err := os.ReadFile(filepath.Join(cfg.Dir, "ledger.json")); err == nil {
		if err := json.Unmarshal(data, n.ledger); err != nil {
			return nil, fmt.Errorf("p2psaves: parsing ledger: %w", err)
		}
		if n.ledger.Entries == nil {
			n.ledger.Entries = map[string]LedgerEntry{}
		}
	}
	// Reload heads from ledger entries' envelope files.
	for key, entry := range n.ledger.Entries {
		env, err := n.readEnvelopeFile(key, entry.Seq)
		if err == nil {
			n.heads[key] = env
		}
	}
	return n, nil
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

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	return os.Rename(tmp, path)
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

func (n *Node) persistEnvelopeLocked(env *Envelope) error {
	key := persist.ProfileStorageKey(env.Account, persist.Profile(env.Profile))
	data, err := json.Marshal(env)
	if err != nil {
		return err
	}
	if err := writeFileAtomic(n.envelopePath(key, env.Seq), data, 0o600); err != nil {
		return err
	}
	n.heads[key] = env
	if err := n.ledger.Record(env); err != nil {
		return err
	}
	return n.persistLedgerLocked()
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

func (n *Node) persistLogLocked(key string, l *Log) error {
	data, err := EncodeJSONL(l.Events)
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
	return &Bundle{Envelope: head, Events: append([]Event(nil), l.Events...)}, nil
}

// recordSaveLocked diffs prev->next into the log, checkpoints, issues
// the next envelope and persists log+envelope+ledger. Caller holds mu.
func (n *Node) recordSaveLocked(save *persist.PlayerSave, reason string) (*Envelope, error) {
	account := persist.NormalizeUsername(save.DisplayName)
	profile := save.EffectiveProfile()
	key := persist.StorageKey(save.DisplayName, profile)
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
	l, err := n.loadLogLocked(key, account, string(profile))
	if err != nil {
		return nil, err
	}
	now := n.now()
	sanitized := SanitizeSave(save)
	saveJSON, err := json.Marshal(sanitized)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(saveJSON)
	saveHash := hex.EncodeToString(sum[:])
	if _, err := l.DiffEvents(n.id, n.cfg.WorldID, prevSave, sanitized, DiffOptions{}, now); err != nil {
		return nil, err
	}
	nextSeq := uint64(1)
	if prev != nil {
		nextSeq = prev.Seq + 1
	}
	if _, err := l.Append(n.id, n.cfg.WorldID, EventCheckpoint, CheckpointPayload{
		EnvelopeSeq: nextSeq, SaveHash: saveHash, Reason: reason,
	}, now); err != nil {
		return nil, err
	}
	head, logLen := l.Head()
	env, err := IssueEnvelopeRaw(n.id, n.cfg.WorldID, account, profile, accountID, prev, saveJSON, head, logLen, now)
	if err != nil {
		return nil, err
	}
	if err := n.persistLogLocked(key, l); err != nil {
		return nil, err
	}
	if err := n.persistEnvelopeLocked(env); err != nil {
		return nil, err
	}
	return env, nil
}

// RecordTrade appends a trade event to an account's log. The item
// balance effect lands via the next save-diff; this is attribution
// for pair validation.
func (n *Node) RecordTrade(account string, profile persist.Profile, p TradePayload) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	key := persist.StorageKey(account, profile)
	l, err := n.loadLogLocked(key, persist.NormalizeUsername(account), string(profile))
	if err != nil {
		return err
	}
	if len(l.Events) == 0 {
		// No genesis yet: trade attribution without a log to bind to
		// would fail replay totals; the first save creates genesis
		// including post-trade balances. Skip rather than corrupt.
		return nil
	}
	if _, err := l.Append(n.id, n.cfg.WorldID, EventTrade, p, n.now()); err != nil {
		return err
	}
	return n.persistLogLocked(key, l)
}

// ErrNeedChain reports a bundle whose envelope jumps past the known
// head; HeadSeq is the seq the receiver needs intermediates after.
type ErrNeedChain struct{ HeadSeq uint64 }

func (e *ErrNeedChain) Error() string {
	return fmt.Sprintf("p2psaves: need envelope chain after seq %d", e.HeadSeq)
}

// AcceptBundle verifies and stores a gossiped/imported bundle. It
// does not write the character save itself (see Store.Import); it
// advances ledger/head/log. Chain intermediates in bundle.Chain are
// verified and stored first.
func (n *Node) AcceptBundle(bundle *Bundle) error {
	if bundle == nil || bundle.Envelope == nil {
		return errors.New("p2psaves: empty bundle")
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.acceptBundleLocked(bundle)
}

func (n *Node) acceptBundleLocked(bundle *Bundle) error {
	env := bundle.Envelope
	if err := env.Verify(n.trust); err != nil {
		return err
	}
	key := persist.ProfileStorageKey(env.Account, persist.Profile(env.Profile))
	// Store intermediates that extend the chain, in seq order.
	chain := append([]*Envelope(nil), bundle.Chain...)
	sort.Slice(chain, func(i, j int) bool { return chain[i].Seq < chain[j].Seq })
	for _, mid := range chain {
		if err := mid.Verify(n.trust); err != nil {
			return err
		}
		if mid.Account != env.Account || mid.Profile != env.Profile {
			return errors.New("p2psaves: chain envelope account mismatch")
		}
		if err := n.ledger.Check(mid); err != nil {
			if entry, ok := n.ledger.Head(env.Account, persist.Profile(env.Profile)); ok && mid.Seq <= entry.Seq {
				continue // already have it
			}
			return err
		}
		if err := n.persistEnvelopeLocked(mid); err != nil {
			return err
		}
	}
	if err := n.ledger.Check(env); err != nil {
		entry, haveHead := n.ledger.Head(env.Account, persist.Profile(env.Profile))
		if errors.Is(err, ErrStaleEnvelope) && haveHead && env.Seq > entry.Seq+1 {
			return &ErrNeedChain{HeadSeq: entry.Seq}
		}
		return err
	}
	// Validate log + replay against the envelope save when a log is
	// supplied. Violations reject the bundle: a forged save must not
	// advance the ledger.
	if len(bundle.Events) > 0 {
		violations, err := ValidateEnvelopeAndLog(env, bundle.Events, n.trust, n.cfg.Rules)
		if err != nil {
			return err
		}
		if len(violations) > 0 {
			return fmt.Errorf("p2psaves: bundle failed replay validation: %v", violations)
		}
		// Log must extend (or equal) the local log prefix.
		l, err := n.loadLogLocked(key, env.Account, env.Profile)
		if err != nil {
			return err
		}
		if len(l.Events) > 0 {
			if len(bundle.Events) < len(l.Events) ||
				bundle.Events[len(l.Events)-1].Hash != l.Events[len(l.Events)-1].Hash {
				return errors.New("p2psaves: bundle log forks from local log")
			}
		}
		l.Events = append([]Event(nil), bundle.Events...)
		if err := n.persistLogLocked(key, l); err != nil {
			return err
		}
	}
	return n.persistEnvelopeLocked(env)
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

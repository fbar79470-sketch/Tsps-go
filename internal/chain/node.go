package chain

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/p2psaves"
)

// This file is Phase 3: gossip sync, fetch-by-hash and peer
// exchange for the bond chain (docs/BLOCKCHAIN.md). A Node wraps a
// Chain with an identity, a peer set, a mempool and a
// content-addressed bundle store, and speaks signed HTTP/JSON to
// other nodes. It is library + node logic only: nothing here is
// wired into cmd/server (Phase 4), and nothing runs unless a caller
// constructs a Node and serves Handler() itself.
//
// Transport auth follows the Phase 183 p2psaves peer scheme —
// signer pubkey + timestamp + Ed25519 signature over
// "METHOD RequestURI time bodyHash" — with one deliberate
// difference: chain peers are permissionless-by-stake, so any valid
// signature is accepted, not just an allowlisted signer. Stake is
// enforced where it matters (block proposer eligibility, proof
// eligibility, balances/nonces in tx validation); reading heads,
// relaying txs/blocks/bundles and exchanging peers need no stake.
// Body-size caps, per-signer rate limiting and bounded
// mempool/orphan/bundle/peer stores bound what an anonymous signer
// can make a node hold or do.
//
// There is no NAT traversal or discovery beyond peer exchange:
// peer URLs must be reachable as given (LAN, Tailscale, Yggdrasil
// or a forwarded port). Peer exchange merges URLs a peer claims;
// those URLs are dialed on later gossip/sync, so only exchange
// with peers whose lists you are willing to dial (see
// docs/BLOCKCHAIN.md honest limits).

// Signed-request headers, the chain analogue of p2psaves'
// X-P2P-* headers.
const (
	headerSigner = "X-Chain-Signer"
	headerTime   = "X-Chain-Time"
	headerSig    = "X-Chain-Signature"
)

// Default node limits. Every limit is a NodeConfig field; zero
// takes the default below.
const (
	DefaultMaxPeers              = 64
	DefaultMaxMempool            = 4096
	DefaultMaxOrphans            = 1024
	DefaultMaxBundles            = 10000
	DefaultMaxTxBody             = 64 * 1024
	DefaultMaxBlockBody          = 4 * 1024 * 1024
	DefaultMaxBundleBody         = 16 * 1024 * 1024
	DefaultMaxBlocksPerResponse  = 32
	DefaultMaxHeadersPerResponse = 512
	DefaultRateLimitPerMinute    = 3000
	DefaultMaxSyncBlocks         = 100000
	DefaultMempoolTTL            = time.Hour
	maxNonceGap                  = 1024 // mempool accepts nonces this far ahead of chain
	requestFreshnessMs           = 5 * 60 * 1000
)

// Errors callers may want to distinguish.
var (
	// ErrOrphanBlock: the block was stashed but does not (yet)
	// extend or out-fork the local chain — a parent is missing or
	// the fork is not longer. SyncFrom the sender to resolve it.
	ErrOrphanBlock = errors.New("chain: block does not extend head (orphan/fork stashed, sync to resolve)")
	// ErrFinalizedReorg: adopting the offered fork would replace a
	// block at or below the local finalized height. Refused
	// outright; finality is enforced here, not just reported.
	ErrFinalizedReorg = errors.New("chain: fork would reorg past finalized height")
	// ErrBundleNotFound: no local (or asked peer) bundle for a hash.
	ErrBundleNotFound = errors.New("chain: bundle not found")
	// ErrMempoolFull / ErrBundleStoreFull: bounded-store caps.
	ErrMempoolFull     = errors.New("chain: mempool full")
	ErrBundleStoreFull = errors.New("chain: bundle store full")
	errForkNotBetter   = errors.New("chain: fork does not beat local head")
)

// Peer is one known chain peer: a reachable base URL
// (http://host:port, no path/query) and, when known, its identity
// pubkey hex. Pubkey is a hint for relay exclusion and display;
// every request is signature-checked regardless, and chain data
// is self-validating, so a wrong pubkey cannot forge state.
type Peer struct {
	URL    string `json:"url"`
	Pubkey string `json:"pubkey,omitempty"`
}

// HeadInfo is the GET /chain/head response.
type HeadInfo struct {
	Height          uint64 `json:"height"`
	Hash            string `json:"hash"`
	GenesisHash     string `json:"genesisHash"`
	FinalizedHeight uint64 `json:"finalizedHeight"`
	Pubkey          string `json:"pubkey"`
}

// BlockHeader is one headers-first sync entry: everything needed
// to check chaining and find a common ancestor without moving txs.
type BlockHeader struct {
	Height    uint64 `json:"height"`
	Hash      string `json:"hash"`
	PrevHash  string `json:"prevHash"`
	Timestamp int64  `json:"timestamp"`
	Proposer  string `json:"proposer"`
	StateRoot string `json:"stateRoot"`
	TxCount   int    `json:"txCount"`
}

// NodeConfig configures a Node. Identity and Chain are required;
// the chain should already be at whatever height the caller loaded
// (LoadChain) — NewNode does not load or save it until the first
// mutation. Dir, when set, persists bundles under Dir/bundles/
// (loaded at construction) and the chain via SaveChain(Dir) on
// every accepted/produced/adopted block; if Dir already holds a
// genesis it must match the supplied chain's genesis.
type NodeConfig struct {
	Identity *p2psaves.Identity
	Chain    *Chain
	Peers    []Peer
	// SelfURL is this node's own reachable base URL, advertised in
	// peer exchange and excluded from gossip. It can be set later
	// with SetSelfURL (e.g. after httptest picks a port).
	SelfURL string
	Dir     string

	HTTPClient *http.Client
	Now        func() time.Time

	MaxPeers              int
	MaxMempool            int
	MempoolTTL            time.Duration
	MaxOrphans            int
	MaxBundles            int
	MaxTxBody             int64
	MaxBlockBody          int64
	MaxBundleBody         int64
	MaxBlocksPerResponse  int
	MaxHeadersPerResponse int
	RateLimitPerMinute    int
	MaxSyncBlocks         uint64
}

type mempoolEntry struct {
	tx      Tx
	hash    string
	addedAt time.Time
	seq     uint64
}

type rateWindow struct {
	start time.Time
	count int
}

// Node is one chain participant. All methods are safe for
// concurrent use; network calls are never made while holding the
// node lock, so gossip relay cycles terminate on dedupe instead of
// deadlocking.
type Node struct {
	cfg    NodeConfig
	id     *p2psaves.Identity
	client *http.Client

	mu             sync.Mutex
	chain          *Chain
	genesisHash    string
	hashesByHeight []string // index = height, [0] = genesis hash
	knownBlocks    map[string]uint64
	peers          map[string]Peer // normalized URL -> peer
	selfURL        string
	bundles        map[string]*Bundle // envelope hash -> bundle
	mempool        map[string]*mempoolEntry
	mempoolSeq     uint64
	orphans        map[string]Block // block hash -> block
	rate           map[string]*rateWindow
}

// NewNode builds a node around an existing validated chain.
func NewNode(cfg NodeConfig) (*Node, error) {
	if cfg.Identity == nil {
		return nil, fmt.Errorf("chain: NodeConfig.Identity required")
	}
	if cfg.Chain == nil {
		return nil, fmt.Errorf("chain: NodeConfig.Chain required")
	}
	applyNodeDefaults(&cfg)
	genesis := cfg.Chain.Genesis()
	genesisHash, err := genesis.Hash()
	if err != nil {
		return nil, err
	}
	n := &Node{
		cfg: cfg, id: cfg.Identity, client: cfg.HTTPClient,
		chain: cfg.Chain, genesisHash: genesisHash,
		knownBlocks: map[string]uint64{},
		peers:       map[string]Peer{},
		bundles:     map[string]*Bundle{},
		mempool:     map[string]*mempoolEntry{},
		orphans:     map[string]Block{},
		rate:        map[string]*rateWindow{},
	}
	if cfg.SelfURL != "" {
		self, err := normalizePeerURL(cfg.SelfURL)
		if err != nil {
			return nil, fmt.Errorf("chain: SelfURL: %w", err)
		}
		n.selfURL = self
	}
	n.rebuildIndexLocked()
	for _, peer := range cfg.Peers {
		if _, err := n.AddPeer(peer); err != nil {
			return nil, err
		}
	}
	if cfg.Dir != "" {
		if err := n.loadDirLocked(); err != nil {
			return nil, err
		}
	}
	return n, nil
}

func applyNodeDefaults(cfg *NodeConfig) {
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 10 * time.Second}
	}
	if cfg.MaxPeers <= 0 {
		cfg.MaxPeers = DefaultMaxPeers
	}
	if cfg.MaxMempool <= 0 {
		cfg.MaxMempool = DefaultMaxMempool
	}
	if cfg.MempoolTTL <= 0 {
		cfg.MempoolTTL = DefaultMempoolTTL
	}
	if cfg.MaxOrphans <= 0 {
		cfg.MaxOrphans = DefaultMaxOrphans
	}
	if cfg.MaxBundles <= 0 {
		cfg.MaxBundles = DefaultMaxBundles
	}
	if cfg.MaxTxBody <= 0 {
		cfg.MaxTxBody = DefaultMaxTxBody
	}
	if cfg.MaxBlockBody <= 0 {
		cfg.MaxBlockBody = DefaultMaxBlockBody
	}
	if cfg.MaxBundleBody <= 0 {
		cfg.MaxBundleBody = DefaultMaxBundleBody
	}
	if cfg.MaxBlocksPerResponse <= 0 {
		cfg.MaxBlocksPerResponse = DefaultMaxBlocksPerResponse
	}
	if cfg.MaxHeadersPerResponse <= 0 {
		cfg.MaxHeadersPerResponse = DefaultMaxHeadersPerResponse
	}
	if cfg.RateLimitPerMinute <= 0 {
		cfg.RateLimitPerMinute = DefaultRateLimitPerMinute
	}
	if cfg.MaxSyncBlocks == 0 {
		cfg.MaxSyncBlocks = DefaultMaxSyncBlocks
	}
}

// loadDirLocked prepares Dir, checks any existing genesis matches,
// and loads persisted bundles (each re-verified for hash/log
// binding; a corrupt file fails construction loudly, like
// LoadChain).
func (n *Node) loadDirLocked() error {
	if err := os.MkdirAll(filepath.Join(n.cfg.Dir, "bundles"), 0o700); err != nil {
		return fmt.Errorf("chain: creating node dir: %w", err)
	}
	if data, err := os.ReadFile(filepath.Join(n.cfg.Dir, genesisFile)); err == nil {
		var genesis Genesis
		if err := json.Unmarshal(data, &genesis); err != nil {
			return fmt.Errorf("chain: parsing existing genesis in node dir: %w", err)
		}
		hash, err := genesis.Hash()
		if err != nil {
			return err
		}
		if hash != n.genesisHash {
			return fmt.Errorf("chain: node dir genesis %s does not match chain genesis %s", hash, n.genesisHash)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	entries, err := os.ReadDir(filepath.Join(n.cfg.Dir, "bundles"))
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(n.cfg.Dir, "bundles", entry.Name()))
		if err != nil {
			return err
		}
		var wire p2psaves.Bundle
		if err := json.Unmarshal(data, &wire); err != nil {
			return fmt.Errorf("chain: parsing stored bundle %s: %w", entry.Name(), err)
		}
		bundle := wireToBundle(&wire)
		hash, err := validateBundle(bundle)
		if err != nil {
			return fmt.Errorf("chain: stored bundle %s: %w", entry.Name(), err)
		}
		if want := strings.TrimSuffix(entry.Name(), ".json"); hash != want {
			return fmt.Errorf("chain: stored bundle file %s holds envelope hash %s", entry.Name(), hash)
		}
		if len(n.bundles) >= n.cfg.MaxBundles {
			return ErrBundleStoreFull
		}
		n.bundles[hash] = bundle
	}
	return nil
}

func (n *Node) now() time.Time {
	if n.cfg.Now != nil {
		return n.cfg.Now()
	}
	return time.Now()
}

// Identity returns the node's identity (proposer/payer/verifier key).
func (n *Node) Identity() *p2psaves.Identity { return n.id }

// GenesisHash returns the chain identity peers must share to sync.
func (n *Node) GenesisHash() string { return n.genesisHash }

// Head, FinalizedHeight, Balance, Stake, Nonce, Anchor, Anchors,
// OpenAnchors, Blocks and Genesis read the local chain under lock.
func (n *Node) Head() (uint64, string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.Head()
}

func (n *Node) FinalizedHeight() uint64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.FinalizedHeight()
}

func (n *Node) Balance(pub string) uint64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.Balance(pub)
}

func (n *Node) Stake(pub string) uint64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.Stake(pub)
}

func (n *Node) Nonce(pub string) uint64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.Nonce(pub)
}

// Unbonding, TotalUnbonding and TotalStaked read Phase 5 stake
// state under lock.
func (n *Node) Unbonding(pub string) uint64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.Unbonding(pub)
}

func (n *Node) TotalUnbonding() uint64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.TotalUnbonding()
}

func (n *Node) TotalStaked() uint64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.TotalStaked()
}

// StatusInfo is the GET /chain/status admin view (Phase 5): head,
// supply accounting, anchor counts, bridge reserve, peer/mempool
// counts and this node's own balance/stake/unbonding.
type StatusInfo struct {
	Height              uint64            `json:"height"`
	HeadHash            string            `json:"headHash"`
	GenesisHash         string            `json:"genesisHash"`
	FinalizedHeight     uint64            `json:"finalizedHeight"`
	Pubkey              string            `json:"pubkey"`
	SupplyMilli         uint64            `json:"supplyMilli"`
	BurnedMilli         uint64            `json:"burnedMilli"`
	EscrowMilli         uint64            `json:"escrowMilli"`
	TotalStakedMilli    uint64            `json:"totalStakedMilli"`
	TotalUnbondingMilli uint64            `json:"totalUnbondingMilli"`
	AnchorsByStatus     map[string]uint64 `json:"anchorsByStatus"`
	BridgeOperator      string            `json:"bridgeOperator"`
	BridgeReserveMilli  uint64            `json:"bridgeReserveMilli"`
	Peers               int               `json:"peers"`
	Mempool             int               `json:"mempool"`
	OwnBalanceMilli     uint64            `json:"ownBalanceMilli"`
	OwnStakeMilli       uint64            `json:"ownStakeMilli"`
	OwnUnbondingMilli   uint64            `json:"ownUnbondingMilli"`
}

// Status builds the admin status view under lock.
func (n *Node) Status() StatusInfo {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.statusLocked()
}

func (n *Node) statusLocked() StatusInfo {
	height, hash := n.chain.Head()
	state := n.chain.state
	own := n.id.PublicHex()
	return StatusInfo{
		Height: height, HeadHash: hash, GenesisHash: n.genesisHash,
		FinalizedHeight:     n.chain.FinalizedHeight(),
		Pubkey:              own,
		SupplyMilli:         n.chain.Params().SupplyMilli,
		BurnedMilli:         state.BurnedMilli,
		EscrowMilli:         state.EscrowMilli,
		TotalStakedMilli:    state.TotalStaked(),
		TotalUnbondingMilli: state.TotalUnbonding(),
		AnchorsByStatus:     state.AnchorCounts(),
		BridgeOperator:      n.chain.BridgeOperator(),
		BridgeReserveMilli:  n.chain.BridgeReserveMilli(),
		Peers:               len(n.peers),
		Mempool:             len(n.mempool),
		OwnBalanceMilli:     n.chain.Balance(own),
		OwnStakeMilli:       n.chain.Stake(own),
		OwnUnbondingMilli:   n.chain.Unbonding(own),
	}
}

// BridgeOperator, BridgeReserveMilli, Deposit, Withdrawal and
// PendingWithdrawals read the Phase 4 bridge state under lock.
func (n *Node) BridgeOperator() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.BridgeOperator()
}

func (n *Node) BridgeReserveMilli() uint64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.BridgeReserveMilli()
}

func (n *Node) Deposit(id string) (BridgeDeposit, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.Deposit(id)
}

func (n *Node) Withdrawal(id string) (BridgeWithdrawal, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.Withdrawal(id)
}

func (n *Node) PendingWithdrawals(account string) []BridgeWithdrawal {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.PendingWithdrawals(account)
}

func (n *Node) Anchor(id string) (Anchor, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.Anchor(id)
}

func (n *Node) Anchors() []Anchor {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.Anchors()
}

func (n *Node) OpenAnchors() []Anchor {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.OpenAnchors()
}

func (n *Node) Blocks() []Block {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.Blocks()
}

func (n *Node) Genesis() Genesis {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.chain.Genesis()
}

// Snapshot returns an independent copy of the local chain (full
// replay), safe to hand to Verifier.Scan or inspect without
// holding the node lock.
func (n *Node) Snapshot() (*Chain, error) {
	n.mu.Lock()
	genesis := n.chain.Genesis()
	blocks := n.chain.Blocks()
	n.mu.Unlock()
	return ValidateChain(&genesis, blocks)
}

// NextNonce is the next usable nonce for pub: the chain nonce
// advanced past any sequential pending mempool txs from pub.
func (n *Node) NextNonce(pub string) uint64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.nextNonceLocked(pub)
}

func (n *Node) nextNonceLocked(pub string) uint64 {
	next := n.chain.Nonce(pub)
	for {
		found := false
		for _, entry := range n.mempool {
			if entry.tx.From == pub && entry.tx.Nonce == next {
				found = true
				break
			}
		}
		if !found {
			return next
		}
		next++
	}
}

// rebuildIndexLocked recomputes height->hash and hash->height from
// the current chain. Caller holds mu (or is constructing).
func (n *Node) rebuildIndexLocked() {
	blocks := n.chain.Blocks()
	n.hashesByHeight = make([]string, 0, len(blocks)+1)
	n.hashesByHeight = append(n.hashesByHeight, n.genesisHash)
	n.knownBlocks = map[string]uint64{n.genesisHash: 0}
	for _, block := range blocks {
		hash, err := block.Hash()
		if err != nil {
			continue // validated chain: cannot happen
		}
		n.hashesByHeight = append(n.hashesByHeight, hash)
		n.knownBlocks[hash] = block.Height
	}
}

// persistChainLocked saves the chain when Dir is configured. On
// failure it rolls the in-memory chain back to oldBlocks, so a
// reported error never leaves memory ahead of disk by choice
// (a crash mid-SaveChain can still leave the newer block file —
// it validates against the same genesis on LoadChain).
func (n *Node) persistChainLocked(oldBlocks []Block) error {
	if n.cfg.Dir == "" {
		return nil
	}
	if err := SaveChain(n.cfg.Dir, n.chain); err != nil {
		genesis := n.chain.Genesis()
		if rolled, rerr := ValidateChain(&genesis, oldBlocks); rerr == nil {
			n.chain = rolled
			n.rebuildIndexLocked()
		}
		return fmt.Errorf("chain: persisting chain: %w", err)
	}
	return nil
}

// --- peers ---

func normalizePeerURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("bad peer URL %q", raw)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Path != "" && u.Path != "/") {
		return "", fmt.Errorf("peer URL %q must be http(s)://host[:port] with no path/query/userinfo", raw)
	}
	return u.Scheme + "://" + u.Host, nil
}

func validatePeer(peer Peer) (Peer, error) {
	normalized, err := normalizePeerURL(peer.URL)
	if err != nil {
		return Peer{}, err
	}
	peer.URL = normalized
	if peer.Pubkey != "" {
		if _, err := canonicalPubHex(peer.Pubkey); err != nil {
			return Peer{}, fmt.Errorf("chain: peer %s pubkey: %w", peer.URL, err)
		}
	}
	return peer, nil
}

// SetSelfURL records this node's reachable base URL for peer
// exchange and gossip exclusion.
func (n *Node) SetSelfURL(raw string) error {
	normalized, err := normalizePeerURL(raw)
	if err != nil {
		return err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.selfURL = normalized
	delete(n.peers, normalized)
	return nil
}

// SelfURL returns the advertised own URL, "" if unset.
func (n *Node) SelfURL() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.selfURL
}

// AddPeer adds (or refreshes the pubkey of) one peer. Adding self
// is a no-op. The peer list is capped; beyond the cap new peers
// are refused so peer exchange cannot grow it without bound.
func (n *Node) AddPeer(peer Peer) (bool, error) {
	peer, err := validatePeer(peer)
	if err != nil {
		return false, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.addPeerLocked(peer)
}

func (n *Node) addPeerLocked(peer Peer) (bool, error) {
	if peer.URL == n.selfURL || peer.Pubkey == n.id.PublicHex() && peer.Pubkey != "" {
		return false, nil
	}
	if existing, ok := n.peers[peer.URL]; ok {
		if existing.Pubkey == "" && peer.Pubkey != "" {
			existing.Pubkey = peer.Pubkey
			n.peers[peer.URL] = existing
		}
		return false, nil
	}
	if len(n.peers) >= n.cfg.MaxPeers {
		return false, fmt.Errorf("chain: peer list full (%d)", n.cfg.MaxPeers)
	}
	n.peers[peer.URL] = peer
	return true, nil
}

// RemovePeer drops a peer by URL.
func (n *Node) RemovePeer(raw string) bool {
	normalized, err := normalizePeerURL(raw)
	if err != nil {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, ok := n.peers[normalized]; !ok {
		return false
	}
	delete(n.peers, normalized)
	return true
}

// Peers returns the known peers sorted by URL (self not included).
func (n *Node) Peers() []Peer {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.peersLocked()
}

func (n *Node) peersLocked() []Peer {
	out := make([]Peer, 0, len(n.peers))
	for _, peer := range n.peers {
		out = append(out, peer)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].URL < out[j].URL })
	return out
}

// advertisedPeersLocked is Peers plus self (when SelfURL is set):
// the list peer exchange serves.
func (n *Node) advertisedPeersLocked() []Peer {
	out := n.peersLocked()
	if n.selfURL != "" {
		out = append(out, Peer{URL: n.selfURL, Pubkey: n.id.PublicHex()})
		sort.Slice(out, func(i, j int) bool { return out[i].URL < out[j].URL })
	}
	return out
}

// MergePeers folds an exchanged peer list into the local set,
// skipping invalid entries, self and anything past the cap.
// Returns how many were newly added.
func (n *Node) MergePeers(peers []Peer) int {
	added := 0
	for _, peer := range peers {
		if ok, err := n.AddPeer(peer); err == nil && ok {
			added++
		}
	}
	return added
}

// --- mempool ---

// AddTx validates and inserts a tx into the mempool, returning
// whether it was newly added. Dedupe is by tx hash; a different tx
// reusing a pending (sender, nonce) is a conflict and rejected
// (first seen wins). Validation is signature + kind/field sanity
// + nonce-ish (not already included, not absurdly far ahead);
// balance/stake/window checks happen at block inclusion, so a tx
// that becomes valid after an earlier one lands can wait here.
func (n *Node) AddTx(tx Tx) (bool, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.pruneMempoolLocked()
	return n.addTxLocked(tx)
}

func (n *Node) addTxLocked(tx Tx) (bool, error) {
	if err := n.validateMempoolTxLocked(&tx); err != nil {
		return false, err
	}
	hash, err := tx.Hash()
	if err != nil {
		return false, err
	}
	if _, ok := n.mempool[hash]; ok {
		return false, nil
	}
	for _, entry := range n.mempool {
		if entry.tx.From == tx.From && entry.tx.Nonce == tx.Nonce {
			return false, fmt.Errorf("chain: mempool already has tx %s for %s nonce %d", entry.hash, tx.From, tx.Nonce)
		}
	}
	if len(n.mempool) >= n.cfg.MaxMempool {
		return false, ErrMempoolFull
	}
	n.mempoolSeq++
	n.mempool[hash] = &mempoolEntry{tx: tx, hash: hash, addedAt: n.now(), seq: n.mempoolSeq}
	return true, nil
}

func (n *Node) validateMempoolTxLocked(tx *Tx) error {
	switch tx.Kind {
	case TxTransfer, TxStake, TxUnstake, TxAnchor, TxProof, TxExpireAnchor,
		TxBridgeDeposit, TxBridgeWithdraw, TxBridgeRedeem, TxChallenge:
	default:
		return fmt.Errorf("chain: unknown tx kind %q", tx.Kind)
	}
	if _, err := canonicalPubHex(tx.From); err != nil {
		return fmt.Errorf("chain: tx from: %w", err)
	}
	if err := tx.VerifySignature(); err != nil {
		return err
	}
	chainNonce := n.chain.Nonce(tx.From)
	if tx.Nonce < chainNonce {
		return fmt.Errorf("chain: tx nonce %d from %s already included/expired (chain nonce %d)", tx.Nonce, tx.From, chainNonce)
	}
	if tx.Nonce > chainNonce+maxNonceGap {
		return fmt.Errorf("chain: tx nonce %d from %s too far ahead of chain nonce %d", tx.Nonce, tx.From, chainNonce)
	}
	switch tx.Kind {
	case TxTransfer:
		if _, err := canonicalPubHex(tx.To); err != nil {
			return fmt.Errorf("chain: tx to: %w", err)
		}
		if tx.AmountMilli == 0 {
			return fmt.Errorf("chain: transfer amount must be positive")
		}
	case TxStake, TxUnstake:
		if tx.AmountMilli == 0 {
			return fmt.Errorf("chain: %s amount must be positive", tx.Kind)
		}
	case TxAnchor:
		if tx.AmountMilli < n.chain.Params().MinAnchorFeeMilli {
			return fmt.Errorf("chain: anchor fee %d below minimum %d", tx.AmountMilli, n.chain.Params().MinAnchorFeeMilli)
		}
		if !validHashHex(tx.EnvelopeHash) || !validHashHex(tx.ClaimedStateRoot) ||
			(tx.LogLen > 0 && !validHashHex(tx.LogHead)) {
			return fmt.Errorf("chain: anchor tx has malformed hash fields")
		}
	case TxProof, TxExpireAnchor:
		if !validHashHex(tx.AnchorID) {
			return fmt.Errorf("chain: %s tx has malformed anchorId", tx.Kind)
		}
	case TxChallenge:
		if !validHashHex(tx.AnchorID) || !validHashHex(tx.ReproducedStateRoot) {
			return fmt.Errorf("chain: challenge tx has malformed hash fields")
		}
		if tx.AmountMilli < n.chain.Params().MinAnchorFeeMilli || tx.AmountMilli == 0 {
			return fmt.Errorf("chain: challenge bond %d below minimum %d",
				tx.AmountMilli, n.chain.Params().MinAnchorFeeMilli)
		}
	case TxBridgeDeposit, TxBridgeWithdraw:
		// Shape + countersignature are checked here so junk bridge
		// txs never occupy the mempool; reserve/balance/replay are
		// inclusion-time state checks.
		if tx.BondCount == 0 || tx.BondCount > n.chain.Params().SupplyMilli/MilliPerBond ||
			tx.AmountMilli != tx.BondCount*MilliPerBond {
			return fmt.Errorf("chain: %s tx amount %d does not match bondCount %d", tx.Kind, tx.AmountMilli, tx.BondCount)
		}
		if tx.Kind == TxBridgeDeposit && !validHashHex(tx.BridgeID) {
			return fmt.Errorf("chain: bridge-deposit tx has malformed bridgeId")
		}
		if err := tx.VerifyOperatorSignature(n.chain.BridgeOperator()); err != nil {
			return err
		}
	case TxBridgeRedeem:
		if tx.From != n.chain.BridgeOperator() || !validHashHex(tx.BridgeID) {
			return fmt.Errorf("chain: bridge-redeem tx must come from the bridge operator with a claim id")
		}
	}
	return nil
}

// Mempool returns pending txs in arrival order.
func (n *Node) Mempool() []Tx {
	n.mu.Lock()
	defer n.mu.Unlock()
	entries := n.mempoolEntriesLocked()
	out := make([]Tx, len(entries))
	for i, entry := range entries {
		out[i] = entry.tx
	}
	return out
}

// MempoolLen returns the pending tx count.
func (n *Node) MempoolLen() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.mempool)
}

func (n *Node) mempoolEntriesLocked() []*mempoolEntry {
	out := make([]*mempoolEntry, 0, len(n.mempool))
	for _, entry := range n.mempool {
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].seq < out[j].seq })
	return out
}

// PruneMempool drops included/expired txs and returns how many.
func (n *Node) PruneMempool() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.pruneMempoolLocked()
}

// pruneMempoolLocked drops txs whose nonce is already included
// (sender chain nonce moved past them) and txs older than the TTL.
func (n *Node) pruneMempoolLocked() int {
	now := n.now()
	pruned := 0
	for hash, entry := range n.mempool {
		if entry.tx.Nonce < n.chain.Nonce(entry.tx.From) ||
			now.Sub(entry.addedAt) > n.cfg.MempoolTTL {
			delete(n.mempool, hash)
			pruned++
		}
	}
	return pruned
}

// --- block production ---

// ProduceBlock builds the next block from mempool txs that
// validate in sequence, signs it with the node identity (which
// must be proposer-eligible: staked at least the minimum, or the
// genesis signer while no stake exists), applies it locally,
// prunes the mempool and gossips the block to peers best-effort.
// Timestamp is epoch ms; 0 means now (never before the previous
// block). An empty block is produced when no mempool tx validates
// — that is how anchor claim windows advance.
func (n *Node) ProduceBlock(timestamp int64) (*Block, error) {
	block, err := n.ProduceBlockLocal(timestamp)
	if err != nil {
		return nil, err
	}
	_ = n.GossipBlock(*block) // best-effort; peers also sync
	return block, nil
}

// ProduceBlockLocal is ProduceBlock without the gossip step.
func (n *Node) ProduceBlockLocal(timestamp int64) (*Block, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.pruneMempoolLocked()
	headHeight, _ := n.chain.Head()
	if timestamp == 0 {
		timestamp = n.now().UnixMilli()
		last := n.lastTimestampLocked()
		if timestamp <= last {
			timestamp = last + 1
		}
		// Drift bound (Phase 5): an idle chain's auto timestamp
		// clamps to parent+2h and catches up over later blocks
		// instead of producing an invalid block forever.
		if timestamp-last > MaxTimestampDriftMs {
			timestamp = last + MaxTimestampDriftMs
		}
	}
	// Greedy selection against a trial state, multi-pass so a tx
	// funded by an earlier tx in the same block can still land.
	// Txs that never validate stay in the mempool until pruned.
	entries := n.mempoolEntriesLocked()
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].tx.From != entries[j].tx.From {
			return entries[i].tx.From < entries[j].tx.From
		}
		if entries[i].tx.Nonce != entries[j].tx.Nonce {
			return entries[i].tx.Nonce < entries[j].tx.Nonce
		}
		return entries[i].seq < entries[j].seq
	})
	trial := n.chain.State()
	trial.releaseUnbonding(headHeight + 1)
	var selected []Tx
	remaining := entries
	for len(remaining) > 0 {
		var deferred []*mempoolEntry
		progress := false
		for _, entry := range remaining {
			tx := entry.tx
			next := trial.Clone()
			if err := next.applyTx(&tx, headHeight+1); err != nil {
				deferred = append(deferred, entry)
				continue
			}
			trial = next
			selected = append(selected, entry.tx)
			progress = true
		}
		remaining = deferred
		if !progress {
			break
		}
	}
	oldBlocks := n.chain.Blocks()
	block, err := n.chain.AppendBlock(n.id, selected, timestamp)
	if err != nil {
		return nil, err
	}
	produced := block.normalized()
	produced.Txs = append([]Tx{}, block.Txs...)
	n.rebuildIndexLocked()
	if err := n.persistChainLocked(oldBlocks); err != nil {
		return nil, err
	}
	n.pruneMempoolLocked()
	return &produced, nil
}

func (n *Node) lastTimestampLocked() int64 {
	blocks := n.chain.Blocks()
	if len(blocks) == 0 {
		return n.chain.Genesis().Timestamp
	}
	return blocks[len(blocks)-1].Timestamp
}

// --- block acceptance and fork choice ---

// AcceptBlock takes a block built elsewhere (gossip). A block
// extending the head is validated and applied; a known block is a
// no-op; anything else is stashed as an orphan/fork candidate and
// adopted only if a connected fork through it beats the local
// head under ChooseFork (longer wins, tie lower hash) without
// reorging past the finalized height — otherwise ErrOrphanBlock
// (not yet adoptable) or ErrFinalizedReorg (never adoptable) is
// returned. Newly applied or stashed blocks are relayed to peers
// best-effort; dedupe terminates relay cycles.
func (n *Node) AcceptBlock(block Block) error {
	n.mu.Lock()
	relay, err := n.acceptBlockLocked(block)
	n.mu.Unlock()
	if relay {
		_ = n.gossipBlock(block, "")
	}
	return err
}

// acceptBlockLocked returns whether the block is new to us (and so
// worth relaying) plus the acceptance outcome.
func (n *Node) acceptBlockLocked(block Block) (bool, error) {
	if block.Version != FormatVersion {
		return false, fmt.Errorf("chain: block version %d, want %d", block.Version, FormatVersion)
	}
	if _, err := canonicalPubHex(block.Proposer); err != nil {
		return false, fmt.Errorf("chain: block proposer: %w", err)
	}
	if err := block.VerifySignature(); err != nil {
		return false, err
	}
	hash, err := block.Hash()
	if err != nil {
		return false, err
	}
	if _, known := n.knownBlocks[hash]; known {
		return false, nil
	}
	if _, stashed := n.orphans[hash]; stashed {
		return false, ErrOrphanBlock
	}
	headHeight, headHash := n.chain.Head()
	if block.Height == headHeight+1 && block.PrevHash == headHash {
		oldBlocks := n.chain.Blocks()
		if err := n.chain.AddBlock(block); err != nil {
			return false, err
		}
		n.rebuildIndexLocked()
		if err := n.persistChainLocked(oldBlocks); err != nil {
			return false, err
		}
		n.pruneMempoolLocked()
		// An orphan fork may still outrun the block just applied.
		if _, err := n.tryAdoptOrphansLocked(); err != nil {
			return true, err
		}
		return true, nil
	}
	if len(n.orphans) >= n.cfg.MaxOrphans {
		return false, fmt.Errorf("chain: orphan store full (%d)", n.cfg.MaxOrphans)
	}
	n.orphans[hash] = block.normalized()
	adopted, err := n.tryAdoptOrphansLocked()
	if err != nil {
		return true, err
	}
	if adopted {
		if _, known := n.knownBlocks[hash]; known {
			return true, nil
		}
	}
	return true, ErrOrphanBlock
}

// tryAdoptOrphansLocked looks for a connected orphan fork that
// beats the local head and adopts it. Forks that would reorg past
// the finalized height are dropped and reported; invalid forks
// are dropped and reported. Caller holds mu.
func (n *Node) tryAdoptOrphansLocked() (bool, error) {
	adoptedAny := false
	for {
		n.pruneOrphansLocked()
		headHeight, headHash := n.chain.Head()
		finalized := n.chain.FinalizedHeight()
		// Tallest orphan first: if it cannot beat the head, no
		// shorter orphan fork can either.
		var tips []Block
		for _, block := range n.orphans {
			tips = append(tips, block)
		}
		sort.Slice(tips, func(i, j int) bool { return tips[i].Height > tips[j].Height })
		progress := false
		for _, tip := range tips {
			tipHash, err := tip.Hash()
			if err != nil {
				continue
			}
			if !BetterHead(tip.Height, tipHash, headHeight, headHash) {
				continue
			}
			segment, ancestor, connected := n.orphanSegmentLocked(tip)
			if !connected {
				continue
			}
			if ancestor < finalized {
				n.dropOrphansLocked(segment)
				return adoptedAny, fmt.Errorf("%w: fork diverges at height %d, finalized is %d",
					ErrFinalizedReorg, ancestor, finalized)
			}
			genesis := n.chain.Genesis()
			prefix := n.chain.Blocks()
			if uint64(len(prefix)) > ancestor {
				prefix = prefix[:ancestor]
			}
			candidate, err := ValidateChain(&genesis, append(prefix, segment...))
			if err != nil {
				n.dropOrphansLocked(segment)
				return adoptedAny, fmt.Errorf("chain: orphan fork invalid: %w", err)
			}
			if err := n.adoptCandidateLocked(candidate); err != nil {
				if errors.Is(err, errForkNotBetter) {
					continue
				}
				n.dropOrphansLocked(segment)
				return adoptedAny, err
			}
			adoptedAny = true
			progress = true
			break // head moved; rescan orphans against it
		}
		if !progress {
			return adoptedAny, nil
		}
	}
}

// orphanSegmentLocked walks prevHash links from tip through the
// orphan store to a block on the local chain (or genesis),
// returning the fork segment in height order and the common
// ancestor height. connected is false when a parent is missing.
func (n *Node) orphanSegmentLocked(tip Block) (segment []Block, ancestor uint64, connected bool) {
	cur := tip
	for steps := 0; steps <= len(n.orphans); steps++ {
		segment = append(segment, cur)
		if height, known := n.knownBlocks[cur.PrevHash]; known {
			ancestor = height
			connected = true
			break
		}
		parent, ok := n.orphans[cur.PrevHash]
		if !ok {
			return nil, 0, false
		}
		cur = parent
	}
	if !connected {
		return nil, 0, false
	}
	for i, j := 0, len(segment)-1; i < j; i, j = i+1, j-1 {
		segment[i], segment[j] = segment[j], segment[i]
	}
	return segment, ancestor, true
}

func (n *Node) dropOrphansLocked(segment []Block) {
	for _, block := range segment {
		if hash, err := block.Hash(); err == nil {
			delete(n.orphans, hash)
		}
	}
}

// pruneOrphansLocked drops orphans that are now on-chain.
// Orphans at or below the finalized height are kept (bounded by
// MaxOrphans) so a fork segment through them can still connect
// and be refused as a finalized reorg instead of looking like a
// merely-missing parent.
func (n *Node) pruneOrphansLocked() {
	for hash := range n.orphans {
		if _, known := n.knownBlocks[hash]; known {
			delete(n.orphans, hash)
		}
	}
}

// adoptCandidateLocked replaces the local chain with candidate if
// ChooseFork picks it and the reorg does not cross the finalized
// height. The common ancestor is recomputed against the current
// head, so a candidate built from a stale snapshot is still
// checked against finality as it stands now. Caller holds mu.
func (n *Node) adoptCandidateLocked(candidate *Chain) error {
	winner, err := ChooseFork(n.chain, candidate)
	if err != nil {
		return err
	}
	if winner == n.chain {
		return errForkNotBetter
	}
	candidateHashes := []string{n.genesisHash}
	for _, block := range candidate.Blocks() {
		hash, err := block.Hash()
		if err != nil {
			return err
		}
		candidateHashes = append(candidateHashes, hash)
	}
	common := uint64(0)
	for height := uint64(0); height < uint64(len(candidateHashes)) &&
		height < uint64(len(n.hashesByHeight)); height++ {
		if candidateHashes[height] != n.hashesByHeight[height] {
			break
		}
		common = height
	}
	if finalized := n.chain.FinalizedHeight(); common < finalized {
		return fmt.Errorf("%w: fork diverges at height %d, finalized is %d",
			ErrFinalizedReorg, common, finalized)
	}
	oldBlocks := n.chain.Blocks()
	n.chain = candidate
	n.rebuildIndexLocked()
	if err := n.persistChainLocked(oldBlocks); err != nil {
		return err
	}
	n.pruneMempoolLocked()
	n.pruneOrphansLocked()
	return nil
}

// OrphanLen returns the stashed orphan/fork block count.
func (n *Node) OrphanLen() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.orphans)
}

// --- bundle store ---

// validateBundle checks the structural binding a bundle store
// relies on: an envelope whose hash is its identity, and a log
// whose length and head the envelope names. It deliberately does
// not judge signatures or replay rules — that is the verifier's
// job, and a bundle that fails there must still be fetchable so
// the proof can dispute its anchor instead of expiring silently.
func validateBundle(bundle *Bundle) (string, error) {
	if bundle == nil || bundle.Envelope == nil {
		return "", fmt.Errorf("chain: bundle has no envelope")
	}
	env := bundle.Envelope
	hash, err := env.Hash()
	if err != nil {
		return "", err
	}
	if env.LogLen != uint64(len(bundle.Events)) {
		return "", fmt.Errorf("chain: envelope logLen %d, bundle has %d events", env.LogLen, len(bundle.Events))
	}
	if len(bundle.Events) > 0 {
		if env.LogHead != bundle.Events[len(bundle.Events)-1].Hash {
			return "", fmt.Errorf("chain: envelope logHead %s != log head %s",
				env.LogHead, bundle.Events[len(bundle.Events)-1].Hash)
		}
	} else if env.LogHead != "" {
		return "", fmt.Errorf("chain: envelope names logHead %s but bundle has no events", env.LogHead)
	}
	return hash, nil
}

func bundleToWire(bundle *Bundle) *p2psaves.Bundle {
	return &p2psaves.Bundle{Envelope: bundle.Envelope, Events: bundle.Events}
}

func wireToBundle(wire *p2psaves.Bundle) *Bundle {
	if wire == nil {
		return nil
	}
	return &Bundle{Envelope: wire.Envelope, Events: wire.Events}
}

// cloneBundle deep-copies via the wire JSON, so stored bundles
// cannot be mutated through a caller's pointers.
func cloneBundle(bundle *Bundle) (*Bundle, error) {
	data, err := json.Marshal(bundleToWire(bundle))
	if err != nil {
		return nil, err
	}
	var wire p2psaves.Bundle
	if err := json.Unmarshal(data, &wire); err != nil {
		return nil, err
	}
	return wireToBundle(&wire), nil
}

// StoreBundle validates and stores a bundle by envelope hash,
// persisting it under Dir/bundles/ when configured. Returns the
// hash and whether it was newly stored.
func (n *Node) StoreBundle(bundle *Bundle) (string, bool, error) {
	hash, err := validateBundle(bundle)
	if err != nil {
		return "", false, err
	}
	clone, err := cloneBundle(bundle)
	if err != nil {
		return "", false, err
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if _, ok := n.bundles[hash]; ok {
		return hash, false, nil
	}
	if len(n.bundles) >= n.cfg.MaxBundles {
		return "", false, ErrBundleStoreFull
	}
	if n.cfg.Dir != "" {
		data, err := json.Marshal(bundleToWire(clone))
		if err != nil {
			return "", false, err
		}
		path := filepath.Join(n.cfg.Dir, "bundles", hash+".json")
		if err := writeFileAtomic(path, data); err != nil {
			return "", false, fmt.Errorf("chain: persisting bundle: %w", err)
		}
	}
	n.bundles[hash] = clone
	return hash, true, nil
}

// BundleByHash returns a copy of a locally stored bundle.
func (n *Node) BundleByHash(envelopeHash string) (*Bundle, bool) {
	n.mu.Lock()
	bundle, ok := n.bundles[envelopeHash]
	n.mu.Unlock()
	if !ok {
		return nil, false
	}
	clone, err := cloneBundle(bundle)
	if err != nil {
		return nil, false
	}
	return clone, true
}

// BundleCount returns the stored bundle count.
func (n *Node) BundleCount() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.bundles)
}

// SubmitAnchor stores a bundle, builds its anchor tx at the given
// fee with the node identity as payer (AnchorForBundle: claimed
// root is the bundle's replay root), puts the tx in the mempool
// and gossips bundle then tx to peers best-effort — bundle first,
// so a verifier that sees the anchor can already fetch what it
// names. The bundle stays stored even if the tx is rejected.
func (n *Node) SubmitAnchor(bundle *Bundle, feeMilli uint64) (Tx, error) {
	if bundle == nil || bundle.Envelope == nil {
		return Tx{}, fmt.Errorf("chain: SubmitAnchor needs a bundle with an envelope")
	}
	if _, _, err := n.StoreBundle(bundle); err != nil {
		return Tx{}, err
	}
	tx, err := AnchorForBundle(bundle.Envelope, bundle.Events, feeMilli, n.id,
		n.NextNonce(n.id.PublicHex()))
	if err != nil {
		return Tx{}, err
	}
	if _, err := n.AddTx(tx); err != nil {
		return Tx{}, err
	}
	_ = n.GossipBundle(bundle) // best-effort
	_ = n.GossipTx(tx)         // best-effort
	return tx, nil
}

// --- HTTP handler ---

// Handler serves the chain peer API:
//
//	GET  /chain/head                       HeadInfo
//	GET  /chain/status                     StatusInfo (admin view)
//	GET  /chain/headers?from=&to=          headers-first sync page
//	GET  /chain/blocks?from=&to=           block page (capped)
//	POST /chain/block                      gossip one block
//	POST /chain/tx                         gossip one tx
//	GET  /chain/bundle?envelopeHash=       fetch-by-hash (local store)
//	POST /chain/bundle                     store + relay a bundle
//	GET  /chain/peers                      peer exchange list
//	POST /chain/peers                      merge an exchanged list
//
// Ranges are inclusive heights; from defaults to 1, to to the
// head, and responses are truncated to the per-response caps
// (clients page). Every request must carry a fresh valid
// signature (any signer — see the file comment). Bind it on a
// reachable-but-intended interface (LAN/Tailscale/Yggdrasil);
// there is no NAT traversal.
func (n *Node) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/chain/head", n.handleHead)
	mux.HandleFunc("/chain/status", n.handleStatus)
	mux.HandleFunc("/chain/headers", n.handleHeaders)
	mux.HandleFunc("/chain/blocks", n.handleBlocks)
	mux.HandleFunc("/chain/block", n.handleBlock)
	mux.HandleFunc("/chain/tx", n.handleTx)
	mux.HandleFunc("/chain/bundle", n.handleBundle)
	mux.HandleFunc("/chain/peers", n.handlePeers)
	return mux
}

func writeNodeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeNodeError(w http.ResponseWriter, status int, err error) {
	writeNodeJSON(w, status, map[string]string{"error": err.Error()})
}

// signRequest stamps a request the p2psaves way: signer, time and
// signature over "METHOD RequestURI time bodyHash".
func (n *Node) signRequest(req *http.Request, body []byte) {
	ts := strconv.FormatInt(n.now().UnixMilli(), 10)
	sum := sha256.Sum256(body)
	msg := req.Method + " " + req.URL.RequestURI() + " " + ts + " " + hex.EncodeToString(sum[:])
	req.Header.Set(headerSigner, n.id.PublicHex())
	req.Header.Set(headerTime, ts)
	req.Header.Set(headerSig, hex.EncodeToString(n.id.Sign([]byte(msg))))
}

// verifyRequest checks freshness and signature for any canonical
// signer pubkey (permissionless-by-stake) and returns the signer.
func (n *Node) verifyRequest(r *http.Request, body []byte) (string, bool) {
	signer := r.Header.Get(headerSigner)
	tsRaw := r.Header.Get(headerTime)
	ts, err := strconv.ParseInt(tsRaw, 10, 64)
	if err != nil {
		return "", false
	}
	if diff := n.now().UnixMilli() - ts; diff > requestFreshnessMs || diff < -requestFreshnessMs {
		return "", false
	}
	sum := sha256.Sum256(body)
	msg := r.Method + " " + r.URL.RequestURI() + " " + tsRaw + " " + hex.EncodeToString(sum[:])
	if err := verifyHex(signer, []byte(msg), r.Header.Get(headerSig)); err != nil {
		return "", false
	}
	return signer, true
}

// allowRequest is a per-signer fixed-window rate limit.
func (n *Node) allowRequest(signer string) bool {
	now := n.now()
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(n.rate) > 10000 {
		for key, window := range n.rate {
			if now.Sub(window.start) >= time.Minute {
				delete(n.rate, key)
			}
		}
	}
	window, ok := n.rate[signer]
	if !ok || now.Sub(window.start) >= time.Minute {
		n.rate[signer] = &rateWindow{start: now, count: 1}
		return true
	}
	window.count++
	return window.count <= n.cfg.RateLimitPerMinute
}

// authenticate reads a capped body and verifies the signature and
// rate limit. On failure it writes the response and returns false.
func (n *Node) authenticate(w http.ResponseWriter, r *http.Request, maxBody int64) ([]byte, string, bool) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil {
		writeNodeError(w, http.StatusBadRequest, fmt.Errorf("reading body"))
		return nil, "", false
	}
	if int64(len(body)) > maxBody {
		writeNodeError(w, http.StatusRequestEntityTooLarge,
			fmt.Errorf("body exceeds %d bytes", maxBody))
		return nil, "", false
	}
	signer, ok := n.verifyRequest(r, body)
	if !ok {
		writeNodeError(w, http.StatusUnauthorized, fmt.Errorf("bad or stale signature"))
		return nil, "", false
	}
	if !n.allowRequest(signer) {
		writeNodeError(w, http.StatusTooManyRequests, fmt.Errorf("rate limit exceeded"))
		return nil, "", false
	}
	return body, signer, true
}

func (n *Node) handleHead(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeNodeError(w, http.StatusMethodNotAllowed, fmt.Errorf("GET only"))
		return
	}
	if _, _, ok := n.authenticate(w, r, 0); !ok {
		return
	}
	n.mu.Lock()
	height, hash := n.chain.Head()
	info := HeadInfo{
		Height: height, Hash: hash, GenesisHash: n.genesisHash,
		FinalizedHeight: n.chain.FinalizedHeight(), Pubkey: n.id.PublicHex(),
	}
	n.mu.Unlock()
	writeNodeJSON(w, http.StatusOK, info)
}

// handleStatus serves the Phase 5 admin view, signed like every
// other endpoint (any valid signer; the view is chain-public data
// plus this node's own balance/stake).
func (n *Node) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeNodeError(w, http.StatusMethodNotAllowed, fmt.Errorf("GET only"))
		return
	}
	if _, _, ok := n.authenticate(w, r, 0); !ok {
		return
	}
	writeNodeJSON(w, http.StatusOK, n.Status())
}

// parseRange reads inclusive from/to heights. to=0 (absent) means
// head; the caller clamps and caps.
func parseRange(r *http.Request) (from, to uint64, err error) {
	from = 1
	if raw := r.URL.Query().Get("from"); raw != "" {
		if from, err = strconv.ParseUint(raw, 10, 64); err != nil {
			return 0, 0, fmt.Errorf("bad from")
		}
		if from < 1 {
			from = 1
		}
	}
	if raw := r.URL.Query().Get("to"); raw != "" {
		if to, err = strconv.ParseUint(raw, 10, 64); err != nil {
			return 0, 0, fmt.Errorf("bad to")
		}
	}
	if to != 0 && to < from {
		return 0, 0, fmt.Errorf("to %d before from %d", to, from)
	}
	return from, to, nil
}

// rangeLocked clamps [from,to] to the chain and the page cap.
// Caller holds mu. Empty range returns from > to.
func (n *Node) rangeLocked(from, to uint64, cap int) (uint64, uint64) {
	head, _ := n.chain.Head()
	if to == 0 || to > head {
		to = head
	}
	if from > head {
		return from, head
	}
	if to-from+1 > uint64(cap) {
		to = from + uint64(cap) - 1
	}
	return from, to
}

func (n *Node) handleHeaders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeNodeError(w, http.StatusMethodNotAllowed, fmt.Errorf("GET only"))
		return
	}
	if _, _, ok := n.authenticate(w, r, 0); !ok {
		return
	}
	from, to, err := parseRange(r)
	if err != nil {
		writeNodeError(w, http.StatusBadRequest, err)
		return
	}
	n.mu.Lock()
	from, to = n.rangeLocked(from, to, n.cfg.MaxHeadersPerResponse)
	blocks := n.chain.Blocks()
	headers := []BlockHeader{}
	for height := from; height <= to; height++ {
		block := blocks[height-1]
		headers = append(headers, BlockHeader{
			Height: block.Height, Hash: n.hashesByHeight[height],
			PrevHash: block.PrevHash, Timestamp: block.Timestamp,
			Proposer: block.Proposer, StateRoot: block.StateRoot,
			TxCount: len(block.Txs),
		})
	}
	n.mu.Unlock()
	writeNodeJSON(w, http.StatusOK, map[string]any{"headers": headers})
}

func (n *Node) handleBlocks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeNodeError(w, http.StatusMethodNotAllowed, fmt.Errorf("GET only"))
		return
	}
	if _, _, ok := n.authenticate(w, r, 0); !ok {
		return
	}
	from, to, err := parseRange(r)
	if err != nil {
		writeNodeError(w, http.StatusBadRequest, err)
		return
	}
	n.mu.Lock()
	from, to = n.rangeLocked(from, to, n.cfg.MaxBlocksPerResponse)
	blocks := n.chain.Blocks()
	page := []Block{}
	if from <= to {
		page = append(page, blocks[from-1:to]...)
	}
	n.mu.Unlock()
	writeNodeJSON(w, http.StatusOK, map[string]any{"blocks": page})
}

func decodeStrict(body []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return fmt.Errorf("trailing data")
	}
	return nil
}

func (n *Node) handleBlock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeNodeError(w, http.StatusMethodNotAllowed, fmt.Errorf("POST only"))
		return
	}
	body, signer, ok := n.authenticate(w, r, n.cfg.MaxBlockBody)
	if !ok {
		return
	}
	var block Block
	if err := decodeStrict(body, &block); err != nil {
		writeNodeError(w, http.StatusBadRequest, fmt.Errorf("bad block: %w", err))
		return
	}
	n.mu.Lock()
	relay, err := n.acceptBlockLocked(block)
	height, hash := n.chain.Head()
	n.mu.Unlock()
	if relay {
		_ = n.gossipBlock(block, signer)
	}
	switch {
	case err == nil:
		writeNodeJSON(w, http.StatusOK, map[string]any{"height": height, "hash": hash, "applied": true})
	case errors.Is(err, ErrOrphanBlock):
		writeNodeJSON(w, http.StatusAccepted, map[string]any{"height": height, "hash": hash, "applied": false, "error": err.Error()})
	case errors.Is(err, ErrFinalizedReorg):
		writeNodeError(w, http.StatusConflict, err)
	default:
		writeNodeError(w, http.StatusBadRequest, err)
	}
}

func (n *Node) handleTx(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeNodeError(w, http.StatusMethodNotAllowed, fmt.Errorf("POST only"))
		return
	}
	body, signer, ok := n.authenticate(w, r, n.cfg.MaxTxBody)
	if !ok {
		return
	}
	var tx Tx
	if err := decodeStrict(body, &tx); err != nil {
		writeNodeError(w, http.StatusBadRequest, fmt.Errorf("bad tx: %w", err))
		return
	}
	added, err := n.AddTx(tx)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, ErrMempoolFull) {
			status = http.StatusTooManyRequests
		}
		writeNodeError(w, status, err)
		return
	}
	if added {
		_ = n.gossipTx(tx, signer)
	}
	hash, _ := tx.Hash()
	writeNodeJSON(w, http.StatusOK, map[string]any{"hash": hash, "added": added})
}

func (n *Node) handleBundle(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if _, _, ok := n.authenticate(w, r, 0); !ok {
			return
		}
		hash := r.URL.Query().Get("envelopeHash")
		if !validHashHex(hash) {
			writeNodeError(w, http.StatusBadRequest, fmt.Errorf("bad envelopeHash"))
			return
		}
		bundle, found := n.BundleByHash(hash)
		if !found {
			writeNodeError(w, http.StatusNotFound, ErrBundleNotFound)
			return
		}
		writeNodeJSON(w, http.StatusOK, bundleToWire(bundle))
	case http.MethodPost:
		body, signer, ok := n.authenticate(w, r, n.cfg.MaxBundleBody)
		if !ok {
			return
		}
		var wire p2psaves.Bundle
		if err := decodeStrict(body, &wire); err != nil {
			writeNodeError(w, http.StatusBadRequest, fmt.Errorf("bad bundle: %w", err))
			return
		}
		if len(wire.Chain) > 0 {
			writeNodeError(w, http.StatusBadRequest,
				fmt.Errorf("bundle chain intermediates are not stored; send envelope + events"))
			return
		}
		bundle := wireToBundle(&wire)
		hash, added, err := n.StoreBundle(bundle)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, ErrBundleStoreFull) {
				status = http.StatusTooManyRequests
			}
			writeNodeError(w, status, err)
			return
		}
		if added {
			_ = n.gossipBundle(bundle, signer)
		}
		writeNodeJSON(w, http.StatusOK, map[string]any{"envelopeHash": hash, "added": added})
	default:
		writeNodeError(w, http.StatusMethodNotAllowed, fmt.Errorf("GET or POST only"))
	}
}

type peersWire struct {
	Peers []Peer `json:"peers"`
}

func (n *Node) handlePeers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if _, _, ok := n.authenticate(w, r, 0); !ok {
			return
		}
		n.mu.Lock()
		peers := n.advertisedPeersLocked()
		n.mu.Unlock()
		writeNodeJSON(w, http.StatusOK, peersWire{Peers: peers})
	case http.MethodPost:
		body, _, ok := n.authenticate(w, r, n.cfg.MaxTxBody)
		if !ok {
			return
		}
		var wire peersWire
		if err := decodeStrict(body, &wire); err != nil {
			writeNodeError(w, http.StatusBadRequest, fmt.Errorf("bad peers: %w", err))
			return
		}
		if len(wire.Peers) > 4*n.cfg.MaxPeers {
			writeNodeError(w, http.StatusBadRequest, fmt.Errorf("peer list too long"))
			return
		}
		n.MergePeers(wire.Peers)
		n.mu.Lock()
		peers := n.advertisedPeersLocked()
		n.mu.Unlock()
		writeNodeJSON(w, http.StatusOK, peersWire{Peers: peers})
	default:
		writeNodeError(w, http.StatusMethodNotAllowed, fmt.Errorf("GET or POST only"))
	}
}

// --- peer client: gossip, sync, fetch-by-hash, peer exchange ---

// peerDo sends one signed request and reads a capped response.
func (n *Node) peerDo(ctx context.Context, peer, method, path string, body []byte, maxResp int64) (int, []byte, error) {
	base, err := normalizePeerURL(peer)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	n.signRequest(req, body)
	resp, err := n.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResp+1))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	if int64(len(data)) > maxResp {
		return resp.StatusCode, nil, fmt.Errorf("chain: peer %s response exceeds %d bytes", base, maxResp)
	}
	return resp.StatusCode, data, nil
}

func peerStatusError(peer string, status int, data []byte) error {
	snippet := strings.TrimSpace(string(data))
	if len(snippet) > 512 {
		snippet = snippet[:512]
	}
	return fmt.Errorf("chain: peer %s returned %d: %s", peer, status, snippet)
}

// gossipToPeers POSTs body to every peer except self and the
// excluded signer (the peer we just received it from), trying all
// peers and joining failures. Best-effort by design: sync is the
// backstop for anything gossip drops.
func (n *Node) gossipToPeers(path string, body []byte, excludePubkey string) error {
	peers := n.Peers()
	self := n.SelfURL()
	var errs []error
	for _, peer := range peers {
		if peer.URL == self || (excludePubkey != "" && peer.Pubkey == excludePubkey) {
			continue
		}
		status, data, err := n.peerDo(context.Background(), peer.URL,
			http.MethodPost, path, body, n.cfg.MaxTxBody)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", peer.URL, err))
			continue
		}
		if status != http.StatusOK && status != http.StatusAccepted {
			errs = append(errs, peerStatusError(peer.URL, status, data))
		}
	}
	return errors.Join(errs...)
}

// GossipBlock, GossipTx and GossipBundle push one item to all
// peers best-effort; receivers relay newly-seen items onward, so
// one push floods the connected peer graph and dedupe stops it.
func (n *Node) GossipBlock(block Block) error { return n.gossipBlock(block, "") }

func (n *Node) gossipBlock(block Block, excludePubkey string) error {
	body, err := json.Marshal(block.normalized())
	if err != nil {
		return err
	}
	return n.gossipToPeers("/chain/block", body, excludePubkey)
}

func (n *Node) GossipTx(tx Tx) error { return n.gossipTx(tx, "") }

func (n *Node) gossipTx(tx Tx, excludePubkey string) error {
	body, err := json.Marshal(tx)
	if err != nil {
		return err
	}
	return n.gossipToPeers("/chain/tx", body, excludePubkey)
}

func (n *Node) GossipBundle(bundle *Bundle) error { return n.gossipBundle(bundle, "") }

func (n *Node) gossipBundle(bundle *Bundle, excludePubkey string) error {
	if _, err := validateBundle(bundle); err != nil {
		return err
	}
	body, err := json.Marshal(bundleToWire(bundle))
	if err != nil {
		return err
	}
	return n.gossipToPeers("/chain/bundle", body, excludePubkey)
}

// SyncFrom catches the local chain up to one peer, headers-first:
// read the peer head, page its headers to find the common
// ancestor, refuse early if the fork crosses finality, page the
// missing blocks, verify each against its header, replay-validate
// the candidate from genesis and adopt it only if ChooseFork
// picks it over the local head. A peer that is not ahead (or
// loses the tie-break) is a no-op. The peer is remembered for
// later gossip/fetch. There is no NAT traversal: peerURL must be
// reachable as given.
func (n *Node) SyncFrom(peerURL string) error {
	return n.SyncFromContext(context.Background(), peerURL)
}

// SyncFromContext is SyncFrom with a caller context.
func (n *Node) SyncFromContext(ctx context.Context, peerURL string) error {
	base, err := normalizePeerURL(peerURL)
	if err != nil {
		return err
	}
	status, data, err := n.peerDo(ctx, base, http.MethodGet, "/chain/head", nil, n.cfg.MaxTxBody)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return peerStatusError(base, status, data)
	}
	var head HeadInfo
	if err := json.Unmarshal(data, &head); err != nil {
		return fmt.Errorf("chain: peer %s head: %w", base, err)
	}
	if head.GenesisHash != n.genesisHash {
		return fmt.Errorf("chain: peer %s genesis %s, ours %s — different chain, not a fork",
			base, head.GenesisHash, n.genesisHash)
	}
	if !validHashHex(head.Hash) {
		return fmt.Errorf("chain: peer %s head hash malformed", base)
	}
	_, _ = n.AddPeer(Peer{URL: base, Pubkey: head.Pubkey})

	n.mu.Lock()
	ourHeight, ourHash := n.chain.Head()
	finalized := n.chain.FinalizedHeight()
	ourHashes := append([]string{}, n.hashesByHeight...)
	genesis := n.chain.Genesis()
	prefixBlocks := n.chain.Blocks()
	n.mu.Unlock()

	if !BetterHead(head.Height, head.Hash, ourHeight, ourHash) {
		return nil
	}
	if head.Height > ourHeight && head.Height-ourHeight > n.cfg.MaxSyncBlocks {
		return fmt.Errorf("chain: peer %s is %d blocks ahead, over sync cap %d",
			base, head.Height-ourHeight, n.cfg.MaxSyncBlocks)
	}

	// Headers first, from genesis in capped pages: chaining is
	// checked before any block body moves, and the common
	// ancestor decides finality before we fetch the fork.
	headers, err := n.fetchHeaders(ctx, base, head)
	if err != nil {
		return err
	}
	common := uint64(0)
	for height := uint64(1); height <= head.Height && height < uint64(len(ourHashes)); height++ {
		if headers[height-1].Hash != ourHashes[height] {
			break
		}
		common = height
	}
	if common < finalized {
		return fmt.Errorf("%w: peer fork diverges at height %d, finalized is %d",
			ErrFinalizedReorg, common, finalized)
	}

	blocks, err := n.fetchBlocks(ctx, base, common+1, head.Height, headers)
	if err != nil {
		return err
	}
	if uint64(len(prefixBlocks)) > common {
		prefixBlocks = prefixBlocks[:common]
	}
	candidate, err := ValidateChain(&genesis, append(prefixBlocks, blocks...))
	if err != nil {
		return fmt.Errorf("chain: peer %s chain invalid: %w", base, err)
	}
	if candHeight, candHash := candidate.Head(); candHeight != head.Height || candHash != head.Hash {
		return fmt.Errorf("chain: peer %s candidate head %d/%s, advertised %d/%s",
			base, candHeight, candHash, head.Height, head.Hash)
	}

	n.mu.Lock()
	defer n.mu.Unlock()
	if err := n.adoptCandidateLocked(candidate); err != nil {
		if errors.Is(err, errForkNotBetter) {
			return nil // local head moved past the peer meanwhile
		}
		return err
	}
	return nil
}

// fetchHeaders pages /chain/headers for heights 1..head.Height and
// verifies sequential heights, prevHash chaining from genesis and
// the advertised head hash.
func (n *Node) fetchHeaders(ctx context.Context, base string, head HeadInfo) ([]BlockHeader, error) {
	headers := make([]BlockHeader, 0, head.Height)
	prevHash := n.genesisHash
	for from := uint64(1); from <= head.Height; {
		path := fmt.Sprintf("/chain/headers?from=%d&to=%d", from, head.Height)
		status, data, err := n.peerDo(ctx, base, http.MethodGet, path, nil,
			int64(n.cfg.MaxHeadersPerResponse)*1024+64*1024)
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, peerStatusError(base, status, data)
		}
		var page struct {
			Headers []BlockHeader `json:"headers"`
		}
		if err := json.Unmarshal(data, &page); err != nil {
			return nil, fmt.Errorf("chain: peer %s headers: %w", base, err)
		}
		if len(page.Headers) == 0 {
			return nil, fmt.Errorf("chain: peer %s headers stalled at height %d of %d", base, from, head.Height)
		}
		for _, header := range page.Headers {
			if header.Height != from || header.PrevHash != prevHash || !validHashHex(header.Hash) {
				return nil, fmt.Errorf("chain: peer %s header %d does not chain (prev %s, want %s)",
					base, header.Height, header.PrevHash, prevHash)
			}
			headers = append(headers, header)
			prevHash = header.Hash
			from++
			if from > head.Height {
				break
			}
		}
	}
	if prevHash != head.Hash {
		return nil, fmt.Errorf("chain: peer %s headers end at %s, advertised head %s", base, prevHash, head.Hash)
	}
	return headers, nil
}

// fetchBlocks pages /chain/blocks for [from,to], verifying each
// block's height and hash against the headers already fetched.
func (n *Node) fetchBlocks(ctx context.Context, base string, from, to uint64, headers []BlockHeader) ([]Block, error) {
	blocks := make([]Block, 0, to-from+1)
	for next := from; next <= to; {
		path := fmt.Sprintf("/chain/blocks?from=%d&to=%d", next, to)
		status, data, err := n.peerDo(ctx, base, http.MethodGet, path, nil,
			int64(n.cfg.MaxBlocksPerResponse)*n.cfg.MaxBlockBody+64*1024)
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, peerStatusError(base, status, data)
		}
		var page struct {
			Blocks []Block `json:"blocks"`
		}
		if err := json.Unmarshal(data, &page); err != nil {
			return nil, fmt.Errorf("chain: peer %s blocks: %w", base, err)
		}
		if len(page.Blocks) == 0 {
			return nil, fmt.Errorf("chain: peer %s blocks stalled at height %d of %d", base, next, to)
		}
		for _, block := range page.Blocks {
			if block.Height != next {
				return nil, fmt.Errorf("chain: peer %s block height %d, want %d", base, block.Height, next)
			}
			hash, err := block.Hash()
			if err != nil {
				return nil, err
			}
			if want := headers[next-1].Hash; hash != want {
				return nil, fmt.Errorf("chain: peer %s block %d hash %s, header says %s", base, next, hash, want)
			}
			blocks = append(blocks, block)
			next++
			if next > to {
				break
			}
		}
	}
	return blocks, nil
}

// SyncPeers syncs from every known peer, returning how many
// succeeded. Individual failures are joined, not fatal: one
// offline peer must not block catch-up from the rest.
func (n *Node) SyncPeers(ctx context.Context) (int, error) {
	synced := 0
	var errs []error
	for _, peer := range n.Peers() {
		if err := n.SyncFromContext(ctx, peer.URL); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", peer.URL, err))
			continue
		}
		synced++
	}
	return synced, errors.Join(errs...)
}

// ExchangePeersWith does one round of peer exchange with a peer:
// merge its advertised list, then send ours (including self) and
// merge its reply. Lists are bounded by MaxPeers on both sides.
func (n *Node) ExchangePeersWith(peerURL string) error {
	base, err := normalizePeerURL(peerURL)
	if err != nil {
		return err
	}
	status, data, err := n.peerDo(context.Background(), base, http.MethodGet,
		"/chain/peers", nil, n.cfg.MaxTxBody)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return peerStatusError(base, status, data)
	}
	var theirs peersWire
	if err := json.Unmarshal(data, &theirs); err != nil {
		return fmt.Errorf("chain: peer %s peers: %w", base, err)
	}
	n.MergePeers(theirs.Peers)
	_, _ = n.AddPeer(Peer{URL: base})

	n.mu.Lock()
	ours := peersWire{Peers: n.advertisedPeersLocked()}
	n.mu.Unlock()
	body, err := json.Marshal(ours)
	if err != nil {
		return err
	}
	status, data, err = n.peerDo(context.Background(), base, http.MethodPost,
		"/chain/peers", body, n.cfg.MaxTxBody)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return peerStatusError(base, status, data)
	}
	var reply peersWire
	if err := json.Unmarshal(data, &reply); err == nil {
		n.MergePeers(reply.Peers)
	}
	return nil
}

// FetchBundleFromPeer fetches one bundle by envelope hash from a
// specific peer, verifying the returned envelope hashes to the
// requested value and binds its log before caching it locally.
func (n *Node) FetchBundleFromPeer(peerURL, envelopeHash string) (*Bundle, error) {
	base, err := normalizePeerURL(peerURL)
	if err != nil {
		return nil, err
	}
	if !validHashHex(envelopeHash) {
		return nil, fmt.Errorf("chain: bad envelopeHash %q", envelopeHash)
	}
	path := "/chain/bundle?envelopeHash=" + url.QueryEscape(envelopeHash)
	status, data, err := n.peerDo(context.Background(), base, http.MethodGet,
		path, nil, n.cfg.MaxBundleBody+64*1024)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return nil, ErrBundleNotFound
	}
	if status != http.StatusOK {
		return nil, peerStatusError(base, status, data)
	}
	var wire p2psaves.Bundle
	if err := json.Unmarshal(data, &wire); err != nil {
		return nil, fmt.Errorf("chain: peer %s bundle: %w", base, err)
	}
	if len(wire.Chain) > 0 {
		return nil, fmt.Errorf("chain: peer %s bundle carries chain intermediates", base)
	}
	bundle := wireToBundle(&wire)
	hash, err := validateBundle(bundle)
	if err != nil {
		return nil, fmt.Errorf("chain: peer %s bundle invalid: %w", base, err)
	}
	if hash != envelopeHash {
		return nil, fmt.Errorf("chain: peer %s served envelope %s, asked %s", base, hash, envelopeHash)
	}
	_, _, _ = n.StoreBundle(bundle) // cache; store-full must not fail the fetch
	return bundle, nil
}

// FetchBundle implements BundleFetcher across the local store and
// all peers, so Verifier.Scan works over the network: local hit
// first, then each peer by envelope hash, verifying the bundle is
// the one the anchor names (account/profile/seq/hash/log binding
// is rechecked by Scan itself). Unavailable everywhere is an
// error, which Scan treats as skip-and-expire.
func (n *Node) FetchBundle(account, profile string, envelopeSeq uint64, envelopeHash string) (*Bundle, error) {
	if bundle, ok := n.BundleByHash(envelopeHash); ok &&
		bundle.Envelope.Account == account && bundle.Envelope.Profile == profile &&
		bundle.Envelope.Seq == envelopeSeq {
		return bundle, nil
	}
	var errs []error
	for _, peer := range n.Peers() {
		bundle, err := n.FetchBundleFromPeer(peer.URL, envelopeHash)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", peer.URL, err))
			continue
		}
		if bundle.Envelope.Account != account || bundle.Envelope.Profile != profile ||
			bundle.Envelope.Seq != envelopeSeq {
			errs = append(errs, fmt.Errorf("%s: bundle is %s/%s seq %d, want %s/%s seq %d",
				peer.URL, bundle.Envelope.Account, bundle.Envelope.Profile,
				bundle.Envelope.Seq, account, profile, envelopeSeq))
			continue
		}
		return bundle, nil
	}
	if len(errs) == 0 {
		return nil, ErrBundleNotFound
	}
	return nil, errors.Join(errs...)
}

// --- verifier daemon helpers ---

// RunVerifierOnce is one verifier daemon pass: sync from all
// peers, scan the local chain for anchors this verifier may proof
// (fetching bundles by hash over the network when the verifier's
// Fetcher is unset — it is set to the node), and submit the proof
// txs to the mempool with gossip. Returns how many proofs are in
// the mempool afterwards; sync/gossip failures are joined into
// the error without suppressing proofs that did land.
func RunVerifierOnce(node *Node, verifier *Verifier) (int, error) {
	if node == nil || verifier == nil {
		return 0, fmt.Errorf("chain: RunVerifierOnce needs a node and a verifier")
	}
	if verifier.Fetcher == nil {
		verifier.Fetcher = node
	}
	var errs []error
	if _, err := node.SyncPeers(context.Background()); err != nil {
		errs = append(errs, err)
	}
	snapshot, err := node.Snapshot()
	if err != nil {
		return 0, errors.Join(append(errs, err)...)
	}
	proofs, err := verifier.Scan(snapshot)
	if err != nil {
		return 0, errors.Join(append(errs, err)...)
	}
	submitted := 0
	for _, proof := range proofs {
		if _, err := node.AddTx(proof); err != nil {
			errs = append(errs, err)
			continue
		}
		submitted++
		if err := node.GossipTx(proof); err != nil {
			errs = append(errs, err)
		}
	}
	return submitted, errors.Join(errs...)
}

// RunVerifier loops RunVerifierOnce on a ticker until ctx is
// cancelled. Pass errors are swallowed between ticks (a peer being
// down is routine); only cancellation returns. Interval <= 0
// means 30s. This is a helper for a future daemon, not a daemon:
// Phase 4 owns wiring it into the server lifecycle.
func RunVerifier(ctx context.Context, node *Node, verifier *Verifier, interval time.Duration) error {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	if _, err := RunVerifierOnce(node, verifier); err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			_, _ = RunVerifierOnce(node, verifier)
		}
	}
}

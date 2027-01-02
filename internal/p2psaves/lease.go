package p2psaves

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"osrs-go-server/internal/persist"
)

// LeaseTTL matches the Phase 175/179 account lease expiry.
const LeaseTTL = 45 * time.Second

// leaseRecord is a proposed/granted account lease.
type leaseRecord struct {
	Account string `json:"account"`
	Holder  string `json:"holder"` // hex pubkey of holding world
	Nonce   string `json:"nonce"`
	Expiry  int64  `json:"expiry"` // epoch ms
}

func (l *leaseRecord) canonical() []byte {
	data, _ := json.Marshal(l)
	return data
}

// leaseGrant is a node's signed grant of a lease proposal.
type leaseGrant struct {
	Lease     leaseRecord `json:"lease"`
	Granter   string      `json:"granter"`
	Signature string      `json:"signature"`
}

// ErrLeaseLost reports a save/trade refused because this node held
// the account's quorum lease and lost it (renewal quorum failure,
// another holder, or expiry). Fail closed: another world may own
// the account now, so writing would fork the character.
var ErrLeaseLost = errors.New("p2psaves: quorum lease lost for account; refusing to save")

// ErrLeaseNotHeld reports EnsureLease finding no held lease for
// an account on a node that requires one (the p2p lease is the
// login lease backend, so an online player's account must hold
// one; missing means the session never took it or it was
// released — fail closed rather than trade/save unleased).
var ErrLeaseNotHeld = errors.New("p2psaves: no quorum lease held for account")

// heldLease is a lease this node acquired and must keep renewing.
// Keyed in Node.held by normalized account so save-side checks
// (character display name) match the login-side lease account.
type heldLease struct {
	account  string // account string as passed to Acquire
	proposal leaseRecord
	expiry   int64 // epoch ms, refreshed on each successful renewal
	lost     bool
}

// SetOnLeaseLost installs the lease-loss callback after
// construction (the server wiring needs the world/adapter, which
// exist only after the node is built). The callback runs in its
// own goroutine and receives the account as passed to Acquire.
func (n *Node) SetOnLeaseLost(fn func(account string)) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.onLeaseLost = fn
}

// markLeaseLostLocked transitions a held lease to lost exactly
// once: logs loudly and fires OnLeaseLost in a goroutine so the
// caller can kick the player. Caller holds mu.
func (n *Node) markLeaseLostLocked(held *heldLease, why string) {
	if held.lost {
		return
	}
	held.lost = true
	n.logger.Printf("[p2p] lease LOST for %s: %s; refusing further saves for this account", held.account, why)
	if fn := n.onLeaseLost; fn != nil {
		go fn(held.account)
	}
}

// SetAccountResolver installs the character->account identity
// mapping after construction (server wiring has the accounts
// registry). See Config.AccountOf.
func (n *Node) SetAccountResolver(fn func(character string) (string, bool)) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.accountOf = fn
}

// SetRequireLease marks this node as the login lease backend:
// EnsureLease then refuses accounts with no held lease.
func (n *Node) SetRequireLease(require bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.requireLease = require
}

// leaseKeysLocked returns the held-lease keys a character or
// account name may be filed under: its own normalized name plus,
// when the identity resolver maps it to a different account
// (alt/renamed character), that account's normalized name.
// Leases are acquired under the account key at login; saves and
// trades name the character. Caller holds mu (resolver must not
// call back into the node; the accounts registry does not).
func (n *Node) leaseKeysLocked(name string) []string {
	keys := []string{persist.NormalizeUsername(name)}
	if n.accountOf != nil {
		if account, ok := n.accountOf(name); ok && account != "" {
			if k := persist.NormalizeUsername(account); k != keys[0] {
				keys = append(keys, k)
			}
		}
	}
	return keys
}

// heldForLocked finds the held lease for a character/account
// name through the identity mapping. Caller holds mu.
func (n *Node) heldForLocked(name string) *heldLease {
	for _, k := range n.leaseKeysLocked(name) {
		if held, ok := n.held[k]; ok {
			return held
		}
	}
	return nil
}

// checkLeaseLocked refuses work for a character/account whose
// held lease is lost or expired. No held record means this node
// never acquired the lease (another backend owns leases, or the
// account is not logged in here) and is not ours to enforce.
// Caller holds mu.
func (n *Node) checkLeaseLocked(account string) error {
	held := n.heldForLocked(account)
	if held == nil {
		return nil
	}
	if !held.lost && held.expiry <= n.now().UnixMilli() {
		n.markLeaseLostLocked(held, "lease expired without a successful renewal")
	}
	if held.lost {
		return fmt.Errorf("%w: %s", ErrLeaseLost, held.account)
	}
	return nil
}

// EnsureLease is the pre-trade (pre-commit) lease gate: the
// account's lease must be held, not lost, and fresh enough that
// the post-trade saves cannot be refused for expiry. A lease
// inside half its TTL is renewed synchronously (quorum propose)
// so a successful return means a full fresh TTL covers the
// trade commit; renewal failure marks the lease lost (kick
// fires) and returns ErrLeaseLost, so the trade is refused
// before any items move instead of one side's save being
// refused after the transfer (the trade dupe). When this node
// is not the lease backend (RequireLease unset) and holds no
// lease, it is a no-op; when RequireLease is set, no held lease
// is ErrLeaseNotHeld.
func (n *Node) EnsureLease(name string) error {
	n.mu.Lock()
	held := n.heldForLocked(name)
	require := n.requireLease
	if held == nil {
		n.mu.Unlock()
		if require {
			return fmt.Errorf("%w: %s", ErrLeaseNotHeld, name)
		}
		return nil
	}
	if err := n.checkLeaseLocked(name); err != nil {
		n.mu.Unlock()
		return err
	}
	fresh := held.expiry > n.now().Add(LeaseTTL/2).UnixMilli()
	n.mu.Unlock()
	if fresh {
		return nil
	}
	if !n.renewLease(held) {
		return fmt.Errorf("%w: %s", ErrLeaseLost, held.account)
	}
	return nil
}

// CheckLease is checkLeaseLocked for callers outside the node
// (Store.Save checks before writing the underlying store, so a
// refused save never lands locally either).
func (n *Node) CheckLease(account string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.checkLeaseLocked(account)
}

// LeaseLost reports whether this node held the account's lease and
// lost it (including expiry detected on the spot).
func (n *Node) LeaseLost(account string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.checkLeaseLocked(account) != nil
}

// majority is the quorum size over self + configured peers.
func (n *Node) majority() int {
	return (1+len(n.cfg.Peers))/2 + 1
}

// grantLocked decides a lease proposal on this node. Caller holds mu.
// Grants iff no unexpired lease for the account is held by another
// holder/nonce; re-grants the same holder (renewal).
func (n *Node) grantLocked(proposal leaseRecord) (*leaseGrant, bool) {
	now := n.now().UnixMilli()
	if proposal.Expiry <= now || proposal.Expiry > now+int64(2*time.Minute/time.Millisecond) {
		return nil, false
	}
	if !n.trust.Trusted(proposal.Holder) {
		return nil, false
	}
	if existing, ok := n.leases[proposal.Account]; ok && existing.Expiry > now {
		if existing.Holder != proposal.Holder || existing.Nonce != proposal.Nonce {
			return nil, false
		}
	}
	record := proposal
	n.leases[proposal.Account] = &record
	grant := &leaseGrant{Lease: proposal, Granter: n.id.PublicHex()}
	grant.Signature = hex.EncodeToString(n.id.Sign(proposal.canonical()))
	return grant, true
}

func (n *Node) releaseLocked(account, holder, nonce string) {
	if existing, ok := n.leases[account]; ok &&
		existing.Holder == holder && existing.Nonce == nonce {
		delete(n.leases, account)
	}
}

// Acquire takes a quorum lease for account: a majority of configured
// nodes (self + peers) must grant. With no peers it is a local lease.
// Satisfies the cmd/server accountLeases interface. The returned
// release frees the lease everywhere; a renewal goroutine keeps it
// alive until release. ok=false means another world holds it (or no
// quorum is reachable — fail closed, like the central lease).
func (n *Node) Acquire(account string) (release func(), ok bool, err error) {
	var nonceBytes [16]byte
	if _, err := rand.Read(nonceBytes[:]); err != nil {
		return nil, false, err
	}
	proposal := leaseRecord{
		Account: account, Holder: n.id.PublicHex(),
		Nonce: hex.EncodeToString(nonceBytes[:]),
	}
	grants, selfGranted, err := n.proposeLease(&proposal)
	if err != nil {
		return nil, false, err
	}
	if !selfGranted || grants < n.majority() {
		n.broadcastRelease(proposal)
		return nil, false, nil
	}
	held := &heldLease{account: account, proposal: proposal, expiry: proposal.Expiry}
	n.mu.Lock()
	n.held[persist.NormalizeUsername(account)] = held
	n.mu.Unlock()
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(n.leaseRenewInterval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if !n.renewLease(held) {
					return // lost: marked, callback fired, saves refused
				}
			}
		}
	}()
	var once sync.Once
	release = func() {
		once.Do(func() {
			close(done)
			n.mu.Lock()
			// A lost lease stays as a tombstone after release: the
			// session layer releases the lease before the disconnect
			// save runs, and that save must still be refused. The
			// tombstone clears when a fresh Acquire succeeds (or the
			// node restarts; held state is in-memory only).
			if cur, ok := n.held[persist.NormalizeUsername(account)]; ok && cur == held && !held.lost {
				delete(n.held, persist.NormalizeUsername(account))
			}
			n.mu.Unlock()
			n.broadcastRelease(proposal)
		})
	}
	return release, true, nil
}

// renewLease runs one renewal round for a held lease and reports
// whether the lease is still ours. Quorum loss is terminal and
// fail-closed: a minority partition cannot distinguish "peers down"
// from "majority granted another world", so the lease is marked
// lost, OnLeaseLost fires (kick the player), and saves for the
// account are refused from then on. A self-grant refusal is also
// terminal: it means this node already granted the account to a
// different holder/nonce after our lease lapsed locally.
func (n *Node) renewLease(held *heldLease) bool {
	renewal := held.proposal
	grants, selfGranted, err := n.proposeLease(&renewal)
	n.mu.Lock()
	defer n.mu.Unlock()
	if held.lost {
		return false
	}
	switch {
	case err != nil:
		n.markLeaseLostLocked(held, fmt.Sprintf("renewal error: %v", err))
		return false
	case !selfGranted:
		n.markLeaseLostLocked(held, "own node granted the account to another holder")
		return false
	case grants < n.majority():
		n.markLeaseLostLocked(held, fmt.Sprintf("renewal reached %d grants, majority is %d", grants, n.majority()))
		return false
	}
	held.proposal = renewal
	held.expiry = renewal.Expiry
	return true
}

// proposeLease proposes (or renews) a lease on self + peers and
// counts verified grants. selfGranted=false means this node itself
// refused — another holder/nonce is recorded locally.
func (n *Node) proposeLease(proposal *leaseRecord) (grants int, selfGranted bool, err error) {
	proposal.Expiry = n.now().Add(LeaseTTL).UnixMilli()
	n.mu.Lock()
	_, selfGranted = n.grantLocked(*proposal)
	n.mu.Unlock()
	if selfGranted {
		grants++
	}
	body, err := json.Marshal(proposal)
	if err != nil {
		return grants, selfGranted, err
	}
	for _, peer := range n.cfg.Peers {
		status, data, err := n.peerDo(peer, http.MethodPost, "/v1/lease", body)
		if err != nil {
			n.logger.Printf("[p2p] lease propose to %s: %v", peer, err)
			continue
		}
		if status != http.StatusOK {
			continue
		}
		var grant leaseGrant
		if json.Unmarshal(data, &grant) != nil {
			continue
		}
		sig, err := hex.DecodeString(grant.Signature)
		if err != nil || grant.Lease != *proposal ||
			!n.trust.Verify(grant.Granter, proposal.canonical(), sig) {
			n.logger.Printf("[p2p] lease grant from %s did not verify", peer)
			continue
		}
		grants++
	}
	return grants, selfGranted, nil
}

type leaseRelease struct {
	Account   string `json:"account"`
	Holder    string `json:"holder"`
	Nonce     string `json:"nonce"`
	Signature string `json:"signature"` // holder signs account|holder|nonce
}

func (n *Node) broadcastRelease(proposal leaseRecord) {
	n.mu.Lock()
	n.releaseLocked(proposal.Account, proposal.Holder, proposal.Nonce)
	n.mu.Unlock()
	rel := leaseRelease{Account: proposal.Account, Holder: proposal.Holder, Nonce: proposal.Nonce}
	rel.Signature = hex.EncodeToString(n.id.Sign([]byte(rel.Account + "|" + rel.Holder + "|" + rel.Nonce)))
	body, err := json.Marshal(rel)
	if err != nil {
		return
	}
	for _, peer := range n.cfg.Peers {
		if _, _, err := n.peerDo(peer, http.MethodPost, "/v1/lease/release", body); err != nil {
			n.logger.Printf("[p2p] lease release to %s: %v", peer, err)
		}
	}
}

func (n *Node) handleLease(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	body, ok := n.readVerifiedBody(w, r)
	if !ok {
		return
	}
	var proposal leaseRecord
	if err := json.Unmarshal(body, &proposal); err != nil || proposal.Account == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad lease proposal"})
		return
	}
	n.mu.Lock()
	grant, granted := n.grantLocked(proposal)
	n.mu.Unlock()
	if !granted {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "lease held or untrusted holder"})
		return
	}
	writeJSON(w, http.StatusOK, grant)
}

func (n *Node) handleLeaseRelease(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	body, ok := n.readVerifiedBody(w, r)
	if !ok {
		return
	}
	var rel leaseRelease
	if err := json.Unmarshal(body, &rel); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad release"})
		return
	}
	sig, err := hex.DecodeString(rel.Signature)
	if err != nil || !n.trust.Verify(rel.Holder, []byte(rel.Account+"|"+rel.Holder+"|"+rel.Nonce), sig) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "release not signed by holder"})
		return
	}
	n.mu.Lock()
	n.releaseLocked(rel.Account, rel.Holder, rel.Nonce)
	n.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

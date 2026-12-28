package p2psaves

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sync"
	"time"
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
	grants, err := n.proposeLease(&proposal)
	if err != nil {
		return nil, false, err
	}
	total := 1 + len(n.cfg.Peers)
	majority := total/2 + 1
	if grants < majority {
		n.broadcastRelease(proposal)
		return nil, false, nil
	}
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(LeaseTTL / 3)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				renewal := proposal
				if _, err := n.proposeLease(&renewal); err != nil {
					n.logger.Printf("[p2p] lease renew %s: %v", account, err)
				}
			}
		}
	}()
	var once sync.Once
	release = func() {
		once.Do(func() {
			close(done)
			n.broadcastRelease(proposal)
		})
	}
	return release, true, nil
}

func (n *Node) proposeLease(proposal *leaseRecord) (int, error) {
	proposal.Expiry = n.now().Add(LeaseTTL).UnixMilli()
	n.mu.Lock()
	_, selfGranted := n.grantLocked(*proposal)
	n.mu.Unlock()
	grants := 0
	if selfGranted {
		grants++
	}
	body, err := json.Marshal(proposal)
	if err != nil {
		return grants, err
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
	return grants, nil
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

package p2psaves

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"

	"osrs-go-server/internal/persist"
)

// Peer transport: signed HTTP/JSON. Every request carries
// X-P2P-Signer (hex pubkey), X-P2P-Time (epoch ms) and
// X-P2P-Signature over "METHOD path time bodyHash"; the receiver
// requires a trusted signer and a fresh timestamp. Envelope/log
// payloads are additionally self-signed, so transport auth is
// defense in depth (and keeps sanitized saves off the open internet).

const (
	headerSigner = "X-P2P-Signer"
	headerTime   = "X-P2P-Time"
	headerSig    = "X-P2P-Signature"
)

func (n *Node) signRequest(req *http.Request, body []byte) {
	ts := strconv.FormatInt(n.now().UnixMilli(), 10)
	sum := sha256.Sum256(body)
	msg := req.Method + " " + req.URL.RequestURI() + " " + ts + " " + hex.EncodeToString(sum[:])
	req.Header.Set(headerSigner, n.id.PublicHex())
	req.Header.Set(headerTime, ts)
	req.Header.Set(headerSig, hex.EncodeToString(n.id.Sign([]byte(msg))))
}

func (n *Node) verifyRequest(r *http.Request, body []byte) bool {
	signer := r.Header.Get(headerSigner)
	tsRaw := r.Header.Get(headerTime)
	sigRaw := r.Header.Get(headerSig)
	ts, err := strconv.ParseInt(tsRaw, 10, 64)
	if err != nil {
		return false
	}
	if diff := n.now().UnixMilli() - ts; diff > 5*60*1000 || diff < -5*60*1000 {
		return false
	}
	sum := sha256.Sum256(body)
	msg := r.Method + " " + r.URL.RequestURI() + " " + tsRaw + " " + hex.EncodeToString(sum[:])
	sig, err := hex.DecodeString(sigRaw)
	if err != nil {
		return false
	}
	return n.trust.Verify(signer, []byte(msg), sig)
}

func (n *Node) peerDo(peer, method, path string, body []byte) (int, []byte, error) {
	req, err := http.NewRequest(method, strings.TrimSuffix(peer, "/")+path, bytes.NewReader(body))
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
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024*1024))
	return resp.StatusCode, data, err
}

// orderedPeers sorts peers by XOR distance between peer id
// (SHA-256 of base URL) and account hash — Kademlia-style ordering
// over the static peer set, so the "closest" peers are asked first.
func (n *Node) orderedPeers(account string, profile persist.Profile) []string {
	key := persist.StorageKey(account, profile)
	target := sha256.Sum256([]byte(key))
	targetInt := new(big.Int).SetBytes(target[:])
	type peerDist struct {
		peer string
		dist *big.Int
	}
	dists := make([]peerDist, 0, len(n.cfg.Peers))
	for _, peer := range n.cfg.Peers {
		id := sha256.Sum256([]byte(peer))
		d := new(big.Int).Xor(targetInt, new(big.Int).SetBytes(id[:]))
		dists = append(dists, peerDist{peer, d})
	}
	sort.Slice(dists, func(i, j int) bool { return dists[i].dist.Cmp(dists[j].dist) < 0 })
	out := make([]string, len(dists))
	for i, d := range dists {
		out[i] = d.peer
	}
	return out
}

// gossip pushes a bundle to all peers, supplying chain intermediates
// when a peer asks (409 need-chain).
func (n *Node) gossip(bundle *Bundle) {
	for _, peer := range n.cfg.Peers {
		if err := n.pushTo(peer, bundle); err != nil {
			n.logger.Printf("[p2p] gossip to %s: %v", peer, err)
		}
	}
}

func (n *Node) pushTo(peer string, bundle *Bundle) error {
	body, err := json.Marshal(bundle)
	if err != nil {
		return err
	}
	status, data, err := n.peerDo(peer, http.MethodPost, "/v1/gossip", body)
	if err != nil {
		return err
	}
	if status == http.StatusConflict {
		var resp struct {
			HeadSeq uint64 `json:"headSeq"`
		}
		if json.Unmarshal(data, &resp) == nil {
			key := persist.ProfileStorageKey(bundle.Envelope.Account, persist.Profile(bundle.Envelope.Profile))
			n.mu.Lock()
			chain := n.chainAfter(key, resp.HeadSeq, bundle.Envelope.Seq)
			n.mu.Unlock()
			if len(chain) > 0 {
				retry := &Bundle{Envelope: bundle.Envelope, Chain: chain, Events: bundle.Events}
				body, err = json.Marshal(retry)
				if err != nil {
					return err
				}
				status, data, err = n.peerDo(peer, http.MethodPost, "/v1/gossip", body)
				if err != nil {
					return err
				}
			}
		}
	}
	if status != http.StatusOK {
		return fmt.Errorf("peer returned %d: %s", status, strings.TrimSpace(string(data)))
	}
	return nil
}

// Fetch queries peers (DHT-ordered, in parallel) for the newest head
// bundle for a character. Returns nil, nil when no peer has it.
func (n *Node) Fetch(account string, profile persist.Profile) (*Bundle, error) {
	peers := n.orderedPeers(account, profile)
	if len(peers) == 0 {
		return nil, nil
	}
	path := "/v1/head?account=" + url.QueryEscape(persist.NormalizeUsername(account)) +
		"&profile=" + url.QueryEscape(string(profile))
	type result struct {
		bundle *Bundle
		err    error
	}
	results := make(chan result, len(peers))
	var wg sync.WaitGroup
	for _, peer := range peers {
		wg.Add(1)
		go func(peer string) {
			defer wg.Done()
			status, data, err := n.peerDo(peer, http.MethodGet, path, nil)
			if err != nil {
				results <- result{nil, err}
				return
			}
			if status == http.StatusNotFound {
				results <- result{nil, nil}
				return
			}
			if status != http.StatusOK {
				results <- result{nil, fmt.Errorf("%s: %d %s", peer, status, strings.TrimSpace(string(data)))}
				return
			}
			var bundle Bundle
			if err := json.Unmarshal(data, &bundle); err != nil {
				results <- result{nil, err}
				return
			}
			results <- result{&bundle, nil}
		}(peer)
	}
	wg.Wait()
	close(results)
	var best *Bundle
	var firstErr error
	for r := range results {
		if r.err != nil && firstErr == nil {
			firstErr = r.err
		}
		if r.bundle != nil && r.bundle.Envelope != nil &&
			(best == nil || r.bundle.Envelope.Seq > best.Envelope.Seq) {
			best = r.bundle
		}
	}
	if best == nil {
		return nil, firstErr
	}
	// If the best bundle jumps past our head, fetch intermediates
	// from peers so the chain verifies end to end.
	head := n.Head(account, profile)
	var headSeq uint64
	if head != nil {
		headSeq = head.Seq
	}
	if best.Envelope.Seq > headSeq+1 && head != nil {
		for seq := headSeq + 1; seq < best.Envelope.Seq; seq++ {
			env, err := n.fetchEnvelope(account, profile, seq)
			if err != nil {
				return nil, err
			}
			if env != nil {
				best.Chain = append(best.Chain, env)
			}
		}
	}
	return best, nil
}

func (n *Node) fetchEnvelope(account string, profile persist.Profile, seq uint64) (*Envelope, error) {
	path := "/v1/envelope?account=" + url.QueryEscape(persist.NormalizeUsername(account)) +
		"&profile=" + url.QueryEscape(string(profile)) + "&seq=" + strconv.FormatUint(seq, 10)
	for _, peer := range n.orderedPeers(account, profile) {
		status, data, err := n.peerDo(peer, http.MethodGet, path, nil)
		if err != nil || status != http.StatusOK {
			continue
		}
		var env Envelope
		if json.Unmarshal(data, &env) == nil {
			return &env, nil
		}
	}
	return nil, fmt.Errorf("p2psaves: no peer has envelope seq %d for %s", seq, account)
}

// Handler serves the peer API. Bind it on a private interface /
// Tailscale; requests still require a trusted signer.
func (n *Node) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"worldId": n.cfg.WorldID, "pubkey": n.id.PublicHex(),
			"forkCount": len(n.Forks()),
		})
	})
	mux.HandleFunc("/v1/forks", n.handleForks)
	mux.HandleFunc("/v1/gossip", n.handleGossip)
	mux.HandleFunc("/v1/head", n.handleHead)
	mux.HandleFunc("/v1/envelope", n.handleEnvelope)
	mux.HandleFunc("/v1/lease", n.handleLease)
	mux.HandleFunc("/v1/lease/release", n.handleLeaseRelease)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (n *Node) readVerifiedBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 64*1024*1024))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "reading body"})
		return nil, false
	}
	if !n.verifyRequest(r, body) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "untrusted or stale signer"})
		return nil, false
	}
	return body, true
}

func (n *Node) handleGossip(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	body, ok := n.readVerifiedBody(w, r)
	if !ok {
		return
	}
	var bundle Bundle
	if err := json.Unmarshal(body, &bundle); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad bundle"})
		return
	}
	if err := n.AcceptBundle(&bundle); err != nil {
		var need *ErrNeedChain
		if errors.As(err, &need) {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "headSeq": need.HeadSeq})
			return
		}
		if errors.Is(err, ErrFork) {
			// Quarantined and recorded; the pusher's chain diverges
			// from ours and an operator has to resolve it.
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"seq": bundle.Envelope.Seq})
}

func (n *Node) handleHead(w http.ResponseWriter, r *http.Request) {
	if !n.verifyRequest(r, nil) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "untrusted or stale signer"})
		return
	}
	account := r.URL.Query().Get("account")
	profile := persist.Profile(r.URL.Query().Get("profile"))
	if !profile.Valid() {
		profile = persist.ProfileMain
	}
	bundle, err := n.Export(account, profile)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no envelope"})
		return
	}
	writeJSON(w, http.StatusOK, bundle)
}

func (n *Node) handleEnvelope(w http.ResponseWriter, r *http.Request) {
	if !n.verifyRequest(r, nil) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "untrusted or stale signer"})
		return
	}
	account := persist.NormalizeUsername(r.URL.Query().Get("account"))
	profile := persist.Profile(r.URL.Query().Get("profile"))
	if !profile.Valid() {
		profile = persist.ProfileMain
	}
	seq, err := strconv.ParseUint(r.URL.Query().Get("seq"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad seq"})
		return
	}
	key := persist.ProfileStorageKey(account, profile)
	env, err := n.readEnvelopeFile(key, seq)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no envelope"})
		return
	}
	writeJSON(w, http.StatusOK, env)
}

// handleForks serves the quarantined fork records to trusted peers
// (operator visibility; resolution is manual, see ErrFork).
func (n *Node) handleForks(w http.ResponseWriter, r *http.Request) {
	if !n.verifyRequest(r, nil) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "untrusted or stale signer"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"forks": n.Forks()})
}

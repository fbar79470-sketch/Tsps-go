package chain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"osrs-go-server/internal/p2psaves"
)

// nodeNet is three nodes (A payer, B verifier/proposer, C
// verifier/proposer) sharing one genesis and an initial funded,
// staked chain (height 2), each served over httptest. Exactly
// three verifiers are staked, so assignment k=3 assigns all.
type nodeNet struct {
	genesis   *Genesis
	faucet    *p2psaves.Identity
	payer     *p2psaves.Identity
	verifiers []*p2psaves.Identity // B, C, and one without a node
	nodes     []*Node              // A, B, C
	urls      []string
}

func setupNodeNet(t *testing.T, mesh bool) *nodeNet {
	t.Helper()
	net := &nodeNet{faucet: mustIdentity(t), payer: mustIdentity(t)}
	params := DefaultParams()
	genesis, err := NewGenesis(params,
		map[string]uint64{net.faucet.PublicHex(): params.SupplyMilli}, genesisTs, net.faucet)
	if err != nil {
		t.Fatal(err)
	}
	net.genesis = genesis
	seed, err := NewChain(genesis)
	if err != nil {
		t.Fatal(err)
	}
	var fund []Tx
	nonce := uint64(0)
	fund = append(fund, sign(t, net.faucet,
		TransferTx(net.faucet.PublicHex(), net.payer.PublicHex(), 100_000, nonce)))
	nonce++
	for i := 0; i < 3; i++ {
		v := mustIdentity(t)
		net.verifiers = append(net.verifiers, v)
		fund = append(fund, sign(t, net.faucet,
			TransferTx(net.faucet.PublicHex(), v.PublicHex(), 15_000, nonce)))
		nonce++
	}
	appendNext(t, seed, net.faucet, fund...)
	var stakes []Tx
	for _, v := range net.verifiers {
		stakes = append(stakes, sign(t, v, StakeTx(v.PublicHex(), 5_000, 0)))
	}
	appendNext(t, seed, net.faucet, stakes...)

	identities := []*p2psaves.Identity{net.payer, net.verifiers[0], net.verifiers[1]}
	for _, id := range identities {
		clone, err := ValidateChain(genesis, seed.Blocks())
		if err != nil {
			t.Fatal(err)
		}
		node, err := NewNode(NodeConfig{Identity: id, Chain: clone})
		if err != nil {
			t.Fatal(err)
		}
		server := httptest.NewServer(node.Handler())
		t.Cleanup(server.Close)
		if err := node.SetSelfURL(server.URL); err != nil {
			t.Fatal(err)
		}
		net.nodes = append(net.nodes, node)
		net.urls = append(net.urls, server.URL)
	}
	if mesh {
		for i, node := range net.nodes {
			for j, peer := range net.nodes {
				if i == j {
					continue
				}
				if _, err := node.AddPeer(Peer{URL: net.urls[j], Pubkey: peer.Identity().PublicHex()}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	return net
}

func nodeTs(node *Node) int64 {
	height, _ := node.Head()
	return genesisTs + int64(height+1)*1000
}

func produceLocal(t *testing.T, node *Node) *Block {
	t.Helper()
	block, err := node.ProduceBlockLocal(nodeTs(node))
	if err != nil {
		t.Fatalf("ProduceBlockLocal: %v", err)
	}
	return block
}

func TestNodeTransferGossipAndBlockSync(t *testing.T) {
	net := setupNodeNet(t, true)
	a, b, c := net.nodes[0], net.nodes[1], net.nodes[2]

	// Transfer gossiped from A lands in every mempool exactly once.
	tx := sign(t, net.payer, TransferTx(net.payer.PublicHex(),
		net.verifiers[2].PublicHex(), 700, a.Nonce(net.payer.PublicHex())))
	if added, err := a.AddTx(tx); err != nil || !added {
		t.Fatalf("AddTx added=%v err=%v", added, err)
	}
	if added, err := a.AddTx(tx); err != nil || added {
		t.Fatalf("duplicate AddTx added=%v err=%v, want dedupe", added, err)
	}
	if err := a.GossipTx(tx); err != nil {
		t.Fatal(err)
	}
	if err := a.GossipTx(tx); err != nil { // relay dedupe: still fine
		t.Fatal(err)
	}
	for i, node := range net.nodes {
		if node.MempoolLen() != 1 {
			t.Fatalf("node %d mempool %d, want 1", i, node.MempoolLen())
		}
	}

	// B (staked) produces; the block gossips and every head and
	// mempool converges.
	before := b.Balance(net.verifiers[2].PublicHex())
	block, err := b.ProduceBlock(nodeTs(b))
	if err != nil {
		t.Fatal(err)
	}
	if len(block.Txs) != 1 {
		t.Fatalf("produced block has %d txs, want the transfer", len(block.Txs))
	}
	for i, node := range net.nodes {
		height, hash := node.Head()
		blockHash, _ := block.Hash()
		if height != 3 || hash != blockHash {
			t.Fatalf("node %d head %d/%s, want 3/%s", i, height, hash, blockHash)
		}
		if node.MempoolLen() != 0 {
			t.Fatalf("node %d mempool %d after inclusion, want pruned", i, node.MempoolLen())
		}
		if got := node.Balance(net.verifiers[2].PublicHex()); got != before+700 {
			t.Fatalf("node %d recipient balance %d, want %d", i, got, before+700)
		}
	}
	// Sync from an up-to-date peer is a no-op; sync also remembers
	// the peer.
	if err := c.SyncFrom(net.urls[1]); err != nil {
		t.Fatal(err)
	}
	// A lagging node catches up headers-first: C produces locally
	// (no gossip), A syncs from C.
	produceLocal(t, c)
	produceLocal(t, c)
	if height, _ := a.Head(); height != 3 {
		t.Fatalf("A height %d before sync, want 3", height)
	}
	if err := a.SyncFrom(net.urls[2]); err != nil {
		t.Fatal(err)
	}
	if ah, aHash := a.Head(); ah != 5 {
		t.Fatalf("A head %d/%s after sync, want height 5", ah, aHash)
	}
	if _, cHash := c.Head(); func() bool { _, h := a.Head(); return h != cHash }() {
		t.Fatal("A and C heads differ after sync")
	}
}

func TestNodeForkAdoptionAndFinalizedRejection(t *testing.T) {
	// Longer fork adoption via AcceptBlock orphans + sync. No
	// mesh: relay gossip would otherwise feed each fork to the
	// other side and there would be no fork to resolve.
	net := setupNodeNet(t, false)
	a, b, c := net.nodes[0], net.nodes[1], net.nodes[2]
	for i := 0; i < 3; i++ { // B fork to height 5, A accepts it
		block := produceLocal(t, b)
		if err := a.AcceptBlock(*block); err != nil {
			t.Fatal(err)
		}
	}
	// C's competing fork is shorter (heights 3, 4): stashed as
	// orphans, not adopted. (Equal-height forks may adopt on the
	// lower-hash tie-break, so the orphan path is exercised
	// strictly below the head.)
	for i := 0; i < 2; i++ {
		block := produceLocal(t, c)
		if err := a.AcceptBlock(*block); !errors.Is(err, ErrOrphanBlock) {
			t.Fatalf("shorter fork block err %v, want ErrOrphanBlock", err)
		}
	}
	if height, _ := a.Head(); height != 5 {
		t.Fatalf("A height %d, shorter fork adopted", height)
	}
	// C grows past A (heights 5, 6): the longer fork is adopted.
	// Height 5 may tie-adopt on lower hash or stay orphaned;
	// height 6 must land either way.
	cBlock5 := produceLocal(t, c)
	_ = a.AcceptBlock(*cBlock5)
	cTip := produceLocal(t, c)
	if err := a.AcceptBlock(*cTip); err != nil {
		t.Fatalf("longer fork tip: %v", err)
	}
	if _, aHash := a.Head(); aHash != mustHash(t, cTip) {
		t.Fatal("A did not adopt the longer fork")
	}
	// B syncs onto the same fork.
	if err := b.SyncFrom(net.urls[2]); err != nil {
		t.Fatal(err)
	}
	if _, bHash := b.Head(); bHash != mustHash(t, cTip) {
		t.Fatal("B did not sync onto longer fork")
	}

	// Finalized reorg rejection: fresh net, main chain to height
	// 10 (finalized 4), fork diverging at height 2 grown longer.
	net2 := setupNodeNet(t, false)
	a2, b2, c2 := net2.nodes[0], net2.nodes[1], net2.nodes[2]
	for i := 0; i < 8; i++ {
		produceLocal(t, b2)
	}
	if err := a2.SyncFrom(net2.urls[1]); err != nil {
		t.Fatal(err)
	}
	if height, _ := a2.Head(); height != 10 || a2.FinalizedHeight() != 4 {
		t.Fatalf("A2 height %d finalized %d, want 10/4", height, a2.FinalizedHeight())
	}
	_, mainHash := a2.Head()
	for i := 0; i < 9; i++ { // C fork: heights 3..11, diverges at 2
		produceLocal(t, c2)
	}
	if err := a2.SyncFrom(net2.urls[2]); !errors.Is(err, ErrFinalizedReorg) {
		t.Fatalf("sync finalized fork err %v, want ErrFinalizedReorg", err)
	}
	if height, hash := a2.Head(); height != 10 || hash != mainHash {
		t.Fatalf("A2 head moved to %d/%s despite finalized rejection", height, hash)
	}
	// Same refusal through direct block gossip once the fork
	// segment connects and beats the head (at height 10 on the
	// tie-break, or height 11 outright — either way the segment
	// is refused and dropped, never adopted).
	rejected := false
	for _, block := range c2.Blocks()[2:] {
		if err := a2.AcceptBlock(block); errors.Is(err, ErrFinalizedReorg) {
			rejected = true
		}
	}
	if !rejected {
		t.Fatal("gossip finalized fork never refused with ErrFinalizedReorg")
	}
	if height, hash := a2.Head(); height != 10 || hash != mainHash {
		t.Fatal("A2 head moved via gossip despite finalized rejection")
	}
}

func mustHash(t *testing.T, block *Block) string {
	t.Helper()
	hash, err := block.Hash()
	if err != nil {
		t.Fatal(err)
	}
	return hash
}

func TestNodeBundleFetchAndVerifierProofEndToEnd(t *testing.T) {
	net := setupNodeNet(t, true)
	a, b, c := net.nodes[0], net.nodes[1], net.nodes[2]
	// Topology: A<->C only for gossip, so B never receives the
	// bundle by relay and must fetch it by hash. B still peers
	// with both for sync/fetch.
	a.RemovePeer(net.urls[1])
	c.RemovePeer(net.urls[1])

	world := mustIdentity(t)
	env, events := makeBundle(t, world, nil)
	envHash, err := env.Hash()
	if err != nil {
		t.Fatal(err)
	}
	bundle := &Bundle{Envelope: env, Events: events}

	// Anchor on A: bundle + tx gossip to C, B sees neither.
	anchorTx, err := a.SubmitAnchor(bundle, 1000)
	if err != nil {
		t.Fatal(err)
	}
	anchorID, err := AnchorID(anchorTx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.BundleByHash(envHash); !ok {
		t.Fatal("C did not receive gossiped bundle")
	}
	if _, ok := b.BundleByHash(envHash); ok {
		t.Fatal("B unexpectedly has the bundle before fetch")
	}
	if b.MempoolLen() != 0 {
		t.Fatalf("B mempool %d, want 0 (no gossip path)", b.MempoolLen())
	}

	// C produces the anchor block (gossips to A only).
	anchorBlock, err := c.ProduceBlock(nodeTs(c))
	if err != nil {
		t.Fatal(err)
	}
	if len(anchorBlock.Txs) != 1 || anchorBlock.Txs[0].Kind != TxAnchor {
		t.Fatalf("anchor block txs %+v", anchorBlock.Txs)
	}
	if height, _ := b.Head(); height != 2 {
		t.Fatalf("B height %d before verifier pass, want 2", height)
	}

	// Verifier pass on B: syncs the anchor block from peers,
	// fetches the bundle by hash, proofs, gossips the proof.
	trust, err := p2psaves.NewTrustSet(world, nil)
	if err != nil {
		t.Fatal(err)
	}
	verifier := &Verifier{Identity: net.verifiers[0], Trust: trust} // Fetcher = node
	balanceBefore := b.Balance(net.verifiers[0].PublicHex())
	proofs, err := RunVerifierOnce(b, verifier)
	if err != nil {
		t.Fatal(err)
	}
	if proofs != 1 {
		t.Fatalf("verifier submitted %d proofs, want 1", proofs)
	}
	if _, ok := b.BundleByHash(envHash); !ok {
		t.Fatal("B did not cache the fetched bundle")
	}
	anchor, ok := b.Anchor(anchorID)
	if !ok || anchor.Status != AnchorOpen || anchor.EscrowMilli != 1000 {
		t.Fatalf("anchor on B after sync %+v ok=%v", anchor, ok)
	}
	if !anchor.IsAssigned(net.verifiers[0].PublicHex()) {
		t.Fatalf("B not in assigned set %v", anchor.Assigned)
	}
	// Proof reached C's mempool by gossip.
	foundProof := false
	for _, tx := range c.Mempool() {
		if tx.Kind == TxProof && tx.AnchorID == anchorID {
			foundProof = true
		}
	}
	if !foundProof {
		t.Fatal("proof tx did not gossip to C")
	}

	// C produces the proof block; B syncs and the payout lands:
	// fee 1000, burn 100, verifier +900, escrow released.
	if _, err := c.ProduceBlock(nodeTs(c)); err != nil {
		t.Fatal(err)
	}
	if err := b.SyncFrom(net.urls[2]); err != nil {
		t.Fatal(err)
	}
	anchor, _ = b.Anchor(anchorID)
	if anchor.Status != AnchorProofed || anchor.EscrowMilli != 0 ||
		anchor.Prover != net.verifiers[0].PublicHex() {
		t.Fatalf("anchor after proof block %+v", anchor)
	}
	if got := b.Balance(net.verifiers[0].PublicHex()); got != balanceBefore+900 {
		t.Fatalf("verifier balance %d, want %d (+900)", got, balanceBefore+900)
	}
	// A converges too, and a second verifier pass finds no work.
	if err := a.SyncFrom(net.urls[2]); err != nil {
		t.Fatal(err)
	}
	if proofs, err := RunVerifierOnce(b, verifier); err != nil || proofs != 0 {
		t.Fatalf("second verifier pass proofs=%d err=%v", proofs, err)
	}
	// Direct fetch-by-hash from a named peer, and 404 for unknown.
	if _, err := b.FetchBundleFromPeer(net.urls[0], envHash); err != nil {
		t.Fatal(err)
	}
	if _, err := b.FetchBundleFromPeer(net.urls[0], hashOf('e')); !errors.Is(err, ErrBundleNotFound) {
		t.Fatalf("unknown bundle fetch err %v, want ErrBundleNotFound", err)
	}
	// RunVerifier loop exits on context cancellation.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := RunVerifier(ctx, b, verifier, time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("RunVerifier cancelled err %v", err)
	}
}

func TestNodePeerExchange(t *testing.T) {
	net := setupNodeNet(t, false)
	a, b := net.nodes[0], net.nodes[1]
	// B knows C; A knows nobody. One exchange round: A learns B
	// and C, B learns A.
	if _, err := b.AddPeer(Peer{URL: net.urls[2], Pubkey: net.verifiers[1].PublicHex()}); err != nil {
		t.Fatal(err)
	}
	if err := a.ExchangePeersWith(net.urls[1]); err != nil {
		t.Fatal(err)
	}
	aPeers := map[string]bool{}
	for _, peer := range a.Peers() {
		aPeers[peer.URL] = true
	}
	if !aPeers[net.urls[1]] || !aPeers[net.urls[2]] || len(aPeers) != 2 {
		t.Fatalf("A peers after exchange %v", a.Peers())
	}
	bPeers := map[string]bool{}
	for _, peer := range b.Peers() {
		bPeers[peer.URL] = true
	}
	if !bPeers[net.urls[0]] || !bPeers[net.urls[2]] {
		t.Fatalf("B peers after exchange %v", b.Peers())
	}
	// Self is never merged; invalid URLs are refused; the list is
	// capped.
	if added, err := a.AddPeer(Peer{URL: net.urls[0], Pubkey: net.payer.PublicHex()}); err != nil || added {
		t.Fatalf("AddPeer(self) added=%v err=%v", added, err)
	}
	if _, err := a.AddPeer(Peer{URL: "ftp://example.com"}); err == nil {
		t.Fatal("non-http peer accepted")
	}
	if _, err := a.AddPeer(Peer{URL: "http://example.com/path?x=1"}); err == nil {
		t.Fatal("peer URL with path/query accepted")
	}
	// Exchanged garbage is skipped, not fatal, and bounded.
	garbage := make([]Peer, 0, 200)
	for i := 0; i < 200; i++ {
		garbage = append(garbage, Peer{URL: "http://127.0.0.1:" + strings.Repeat("9", 1) + "000"})
		garbage[i].URL = "http://peer" + strings.TrimSpace(strings.Repeat("x", i%5)) + ".invalid:1"
	}
	a.MergePeers(garbage)
	if len(a.Peers()) > DefaultMaxPeers {
		t.Fatalf("peer list %d exceeds cap %d", len(a.Peers()), DefaultMaxPeers)
	}
}

func TestNodeBadSignatureOversizeAndRateLimit(t *testing.T) {
	net := setupNodeNet(t, false)
	a := net.nodes[0]
	url := net.urls[0]

	// Unsigned and bad-signature requests are refused.
	resp, err := http.Get(url + "/chain/head")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unsigned head status %d, want 401", resp.StatusCode)
	}
	req, _ := http.NewRequest(http.MethodGet, url+"/chain/head", nil)
	a.signRequest(req, nil)
	req.Header.Set(headerSig, strings.Repeat("00", 64))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad-signature head status %d, want 401", resp.StatusCode)
	}
	// A valid signature from a stranger (no stake, unknown peer)
	// is accepted: permissionless-by-stake transport.
	stranger := mustIdentity(t)
	chainClone, err := ValidateChain(net.genesis, nil)
	if err != nil {
		t.Fatal(err)
	}
	strangerNode, err := NewNode(NodeConfig{Identity: stranger, Chain: chainClone})
	if err != nil {
		t.Fatal(err)
	}
	req, _ = http.NewRequest(http.MethodGet, url+"/chain/head", nil)
	strangerNode.signRequest(req, nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var head HeadInfo
	if err := json.NewDecoder(resp.Body).Decode(&head); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || head.GenesisHash != a.GenesisHash() {
		t.Fatalf("stranger head status %d info %+v", resp.StatusCode, head)
	}

	// Oversize tx body (signed correctly) is 413, not processed.
	small, err := NewNode(NodeConfig{
		Identity: net.payer, Chain: mustClone(t, net),
		MaxTxBody: 128, RateLimitPerMinute: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(small.Handler())
	defer server.Close()
	tx := sign(t, net.payer, TransferTx(net.payer.PublicHex(),
		net.verifiers[0].PublicHex(), 1, small.Nonce(net.payer.PublicHex())))
	body, _ := json.Marshal(tx)
	if len(body) <= 128 {
		t.Fatalf("tx body %d bytes, test needs >128", len(body))
	}
	req, _ = http.NewRequest(http.MethodPost, server.URL+"/chain/tx", bytes.NewReader(body))
	small.signRequest(req, body)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize tx status %d, want 413", resp.StatusCode)
	}
	if small.MempoolLen() != 0 {
		t.Fatal("oversize tx entered mempool")
	}
	// Rate limit: 2/min for this signer; the oversize attempt was
	// refused before auth, so two good heads pass, third is 429.
	for i := 0; i < 3; i++ {
		req, _ = http.NewRequest(http.MethodGet, server.URL+"/chain/head", nil)
		small.signRequest(req, nil)
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		want := http.StatusOK
		if i == 2 {
			want = http.StatusTooManyRequests
		}
		if resp.StatusCode != want {
			t.Fatalf("head %d status %d, want %d", i, resp.StatusCode, want)
		}
	}
	// Genesis mismatch is a sync error, not a fork.
	otherFaucet := mustIdentity(t)
	otherGenesis, err := DefaultGenesis(otherFaucet.PublicHex(), genesisTs, otherFaucet)
	if err != nil {
		t.Fatal(err)
	}
	otherChain, err := NewChain(otherGenesis)
	if err != nil {
		t.Fatal(err)
	}
	otherNode, err := NewNode(NodeConfig{Identity: otherFaucet, Chain: otherChain})
	if err != nil {
		t.Fatal(err)
	}
	if err := otherNode.SyncFrom(url); err == nil || !strings.Contains(err.Error(), "different chain") {
		t.Fatalf("genesis mismatch sync err %v", err)
	}
}

func mustClone(t *testing.T, net *nodeNet) *Chain {
	t.Helper()
	clone, err := ValidateChain(net.genesis, net.nodes[0].Blocks())
	if err != nil {
		t.Fatal(err)
	}
	return clone
}

func TestNodeMempoolDedupeConflictAndExpiry(t *testing.T) {
	net := setupNodeNet(t, false)
	now := time.UnixMilli(genesisTs)
	node, err := NewNode(NodeConfig{
		Identity: net.verifiers[0], Chain: mustClone(t, net),
		MempoolTTL: time.Minute, Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	tx := sign(t, net.payer, TransferTx(net.payer.PublicHex(),
		net.verifiers[0].PublicHex(), 5, node.Nonce(net.payer.PublicHex())))
	if added, err := node.AddTx(tx); err != nil || !added {
		t.Fatalf("AddTx added=%v err=%v", added, err)
	}
	if added, err := node.AddTx(tx); err != nil || added {
		t.Fatalf("duplicate added=%v err=%v", added, err)
	}
	// Same sender+nonce, different tx: conflict, first wins.
	conflict := sign(t, net.payer, TransferTx(net.payer.PublicHex(),
		net.verifiers[1].PublicHex(), 6, tx.Nonce))
	if _, err := node.AddTx(conflict); err == nil {
		t.Fatal("nonce conflict accepted into mempool")
	}
	// Bad signature and already-included nonce are refused.
	bad := tx
	bad.AmountMilli = 999
	bad.Nonce = tx.Nonce + 1
	if _, err := node.AddTx(bad); err == nil {
		t.Fatal("bad-signature tx accepted")
	}
	// Expiry: advance past TTL, prune drops it; the nonce frees up.
	now = now.Add(2 * time.Minute)
	if pruned := node.PruneMempool(); pruned != 1 || node.MempoolLen() != 0 {
		t.Fatalf("pruned %d len %d, want 1/0", pruned, node.MempoolLen())
	}
	if added, err := node.AddTx(conflict); err != nil || !added {
		t.Fatalf("re-add after expiry added=%v err=%v", added, err)
	}
	// Inclusion prunes: produce (node identity is staked) and the
	// included tx leaves; re-adding it now fails as included.
	if _, err := node.ProduceBlockLocal(nodeTs(node)); err != nil {
		t.Fatal(err)
	}
	if node.MempoolLen() != 0 {
		t.Fatalf("mempool %d after inclusion", node.MempoolLen())
	}
	if _, err := node.AddTx(conflict); err == nil {
		t.Fatal("already-included tx re-accepted")
	}
	// A tx that cannot validate at inclusion (over balance) is
	// left pending while a valid one lands.
	rich := sign(t, net.payer, TransferTx(net.payer.PublicHex(),
		net.verifiers[0].PublicHex(), 10_000_000, node.Nonce(net.payer.PublicHex())))
	if _, err := node.AddTx(rich); err != nil {
		t.Fatal(err)
	}
	valid := sign(t, net.verifiers[1], TransferTx(net.verifiers[1].PublicHex(),
		net.verifiers[0].PublicHex(), 3, node.Nonce(net.verifiers[1].PublicHex())))
	if _, err := node.AddTx(valid); err != nil {
		t.Fatal(err)
	}
	block, err := node.ProduceBlockLocal(nodeTs(node))
	if err != nil {
		t.Fatal(err)
	}
	if len(block.Txs) != 1 {
		t.Fatalf("block txs %d, want only the valid one", len(block.Txs))
	}
	if node.MempoolLen() != 1 {
		t.Fatalf("mempool %d, want the unvalidatable tx still pending", node.MempoolLen())
	}
}

func TestNodeBundleStorePersistenceAndBinding(t *testing.T) {
	net := setupNodeNet(t, false)
	dir := t.TempDir()
	node, err := NewNode(NodeConfig{
		Identity: net.verifiers[0], Chain: mustClone(t, net), Dir: dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	world := mustIdentity(t)
	env, events := makeBundle(t, world, nil)
	envHash, _ := env.Hash()
	bundle := &Bundle{Envelope: env, Events: events}
	hash, added, err := node.StoreBundle(bundle)
	if err != nil || !added || hash != envHash {
		t.Fatalf("StoreBundle hash=%s added=%v err=%v", hash, added, err)
	}
	if _, added, err := node.StoreBundle(bundle); err != nil || added {
		t.Fatalf("duplicate StoreBundle added=%v err=%v", added, err)
	}
	// Log binding is enforced: truncated log and wrong head refuse.
	truncated := &Bundle{Envelope: env, Events: events[:len(events)-1]}
	if _, _, err := node.StoreBundle(truncated); err == nil {
		t.Fatal("truncated-log bundle stored")
	}
	// Producing persists the chain; a fresh node on the same dir
	// reloads bundles and LoadChain sees the produced head.
	block, err := node.ProduceBlockLocal(nodeTs(node))
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadChain(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, loadedHash := loaded.Head(); loadedHash != mustHash(t, block) {
		t.Fatal("persisted chain head does not match produced block")
	}
	reopened, err := NewNode(NodeConfig{
		Identity: net.verifiers[0], Chain: loaded, Dir: dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	got, ok := reopened.BundleByHash(envHash)
	if !ok || got.Envelope.Seq != env.Seq || len(got.Events) != len(events) {
		t.Fatalf("reloaded bundle ok=%v %+v", ok, got)
	}
	// FetchBundle (the BundleFetcher interface) serves local hits
	// and errors when nobody has it.
	fetched, err := reopened.FetchBundle(env.Account, env.Profile, env.Seq, envHash)
	if err != nil || fetched.Envelope.Seq != env.Seq {
		t.Fatalf("local FetchBundle err=%v bundle=%+v", err, fetched)
	}
	if _, err := reopened.FetchBundle(env.Account, env.Profile, env.Seq, hashOf('d')); err == nil {
		t.Fatal("FetchBundle of unknown hash succeeded with no peers")
	}
}

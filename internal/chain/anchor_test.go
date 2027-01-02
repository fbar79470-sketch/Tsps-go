package chain

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"osrs-go-server/internal/p2psaves"
)

// market is a chain with a funded payer and staked verifiers,
// ready to anchor. Block 1 funds everyone (faucet proposes,
// bootstrap), block 2 stakes the verifiers.
type market struct {
	c         *Chain
	faucet    *p2psaves.Identity
	payer     *p2psaves.Identity
	verifiers []*p2psaves.Identity
}

func setupMarket(t *testing.T, stakes ...uint64) *market {
	t.Helper()
	return setupMarketParams(t, DefaultParams(), stakes...)
}

func setupMarketParams(t *testing.T, params Params, stakes ...uint64) *market {
	t.Helper()
	m := &market{faucet: mustIdentity(t), payer: mustIdentity(t)}
	genesis, err := NewGenesis(params,
		map[string]uint64{m.faucet.PublicHex(): params.SupplyMilli}, genesisTs, m.faucet)
	if err != nil {
		t.Fatal(err)
	}
	m.c, err = NewChain(genesis)
	if err != nil {
		t.Fatal(err)
	}
	var fund []Tx
	nonce := uint64(0)
	fund = append(fund, sign(t, m.faucet,
		TransferTx(m.faucet.PublicHex(), m.payer.PublicHex(), 100_000, nonce)))
	nonce++
	for _, stake := range stakes {
		v := mustIdentity(t)
		m.verifiers = append(m.verifiers, v)
		fund = append(fund, sign(t, m.faucet,
			TransferTx(m.faucet.PublicHex(), v.PublicHex(), stake+10_000, nonce)))
		nonce++
	}
	appendNext(t, m.c, m.faucet, fund...)
	var stakeTxs []Tx
	for i, stake := range stakes {
		if stake > 0 {
			stakeTxs = append(stakeTxs, sign(t, m.verifiers[i],
				StakeTx(m.verifiers[i].PublicHex(), stake, 0)))
		}
	}
	appendNext(t, m.c, m.faucet, stakeTxs...)
	return m
}

// proposer is a staked verifier (eligible once stake exists).
func (m *market) proposer() *p2psaves.Identity { return m.verifiers[0] }

func nextTs(c *Chain) int64 {
	height, _ := c.Head()
	return genesisTs + int64(height+1)*1000
}

func appendNext(t *testing.T, c *Chain, proposer *p2psaves.Identity, txs ...Tx) *Block {
	t.Helper()
	b, err := c.AppendBlock(proposer, txs, nextTs(c))
	if err != nil {
		t.Fatalf("AppendBlock: %v", err)
	}
	return b
}

func appendErr(c *Chain, proposer *p2psaves.Identity, txs ...Tx) error {
	_, err := c.AppendBlock(proposer, txs, nextTs(c))
	return err
}

func advance(t *testing.T, m *market, blocks int) {
	t.Helper()
	for i := 0; i < blocks; i++ {
		appendNext(t, m.c, m.proposer())
	}
}

func hashOf(c byte) string { return strings.Repeat(string(c), 64) }

func anchorReq(seq, fee uint64, root string) AnchorRequest {
	return AnchorRequest{
		Account: "tyler", Profile: "main", EnvelopeSeq: seq,
		EnvelopeHash: hashOf('a'), LogHead: hashOf('b'), LogLen: 3,
		ClaimedStateRoot: root, FeeMilli: fee,
	}
}

// placeAnchor anchors seq with the given fee/root and returns the
// stored record.
func placeAnchor(t *testing.T, m *market, seq, fee uint64, root string) Anchor {
	t.Helper()
	tx := sign(t, m.payer, AnchorTx(m.payer.PublicHex(), anchorReq(seq, fee, root),
		m.c.Nonce(m.payer.PublicHex())))
	appendNext(t, m.c, m.proposer(), tx)
	id, err := AnchorID(tx)
	if err != nil {
		t.Fatal(err)
	}
	anchor, ok := m.c.Anchor(id)
	if !ok {
		t.Fatalf("anchor %s not in state", id)
	}
	return anchor
}

func (m *market) byPub(pub string) *p2psaves.Identity {
	for _, v := range m.verifiers {
		if v.PublicHex() == pub {
			return v
		}
	}
	return nil
}

// assignedAndOther splits the verifiers by the anchor snapshot.
func assignedAndOther(t *testing.T, m *market, anchor Anchor) (assigned, other *p2psaves.Identity) {
	t.Helper()
	for _, v := range m.verifiers {
		if anchor.IsAssigned(v.PublicHex()) {
			if assigned == nil {
				assigned = v
			}
		} else if other == nil {
			other = v
		}
	}
	if assigned == nil || other == nil {
		t.Fatalf("assigned=%v other=%v for anchor %+v", assigned, other, anchor)
	}
	return assigned, other
}

func proofTx(t *testing.T, m *market, prover *p2psaves.Identity, anchor Anchor, root string, violations uint64) Tx {
	t.Helper()
	return sign(t, prover, ProofTx(prover.PublicHex(), anchor.ID, root, violations,
		m.c.Nonce(prover.PublicHex())))
}

func TestAnchorEscrowAndConservation(t *testing.T) {
	m := setupMarket(t, 5000, 5000, 5000, 5000)
	payerBefore := m.c.Balance(m.payer.PublicHex())
	anchor := placeAnchor(t, m, 1, 1000, hashOf('c'))

	if got := m.c.Balance(m.payer.PublicHex()); got != payerBefore-1000 {
		t.Fatalf("payer balance %d, want %d (fee escrowed)", got, payerBefore-1000)
	}
	if got := m.c.EscrowMilli(); got != 1000 {
		t.Fatalf("escrow %d, want 1000", got)
	}
	if anchor.Status != AnchorOpen || anchor.EscrowMilli != 1000 || anchor.FeeMilli != 1000 {
		t.Fatalf("anchor record %+v", anchor)
	}
	if len(anchor.Assigned) != DefaultAssignmentK {
		t.Fatalf("assigned %v, want k=%d", anchor.Assigned, DefaultAssignmentK)
	}
	seen := map[string]bool{}
	for _, pub := range anchor.Assigned {
		if pub == m.payer.PublicHex() {
			t.Fatal("payer assigned to its own anchor")
		}
		if seen[pub] || m.byPub(pub) == nil {
			t.Fatalf("assigned %v not distinct staked verifiers", anchor.Assigned)
		}
		seen[pub] = true
	}
	if err := m.c.State().CheckSupply(); err != nil {
		t.Fatal(err)
	}

	// Duplicate (account, profile, seq) rejected even with a
	// different fee/root; fee below minimum rejected; fee beyond
	// balance rejected. None of them move state.
	dup := sign(t, m.payer, AnchorTx(m.payer.PublicHex(), anchorReq(1, 2000, hashOf('d')),
		m.c.Nonce(m.payer.PublicHex())))
	if err := appendErr(m.c, m.proposer(), dup); err == nil || !strings.Contains(err.Error(), "duplicate anchor") {
		t.Fatalf("duplicate anchor: err=%v", err)
	}
	cheap := sign(t, m.payer, AnchorTx(m.payer.PublicHex(),
		anchorReq(2, DefaultParams().MinAnchorFeeMilli-1, hashOf('c')),
		m.c.Nonce(m.payer.PublicHex())))
	if err := appendErr(m.c, m.proposer(), cheap); err == nil || !strings.Contains(err.Error(), "below minimum") {
		t.Fatalf("fee below min: err=%v", err)
	}
	rich := sign(t, m.payer, AnchorTx(m.payer.PublicHex(), anchorReq(2, 10_000_000, hashOf('c')),
		m.c.Nonce(m.payer.PublicHex())))
	if err := appendErr(m.c, m.proposer(), rich); err == nil || !strings.Contains(err.Error(), "insufficient") {
		t.Fatalf("fee beyond balance: err=%v", err)
	}
	if got := m.c.EscrowMilli(); got != 1000 {
		t.Fatalf("escrow %d after rejected anchors, want 1000", got)
	}

	// Assignment is a snapshot: a new staker joining afterwards
	// does not rewrite it, and replay reproduces it exactly.
	late := mustIdentity(t)
	appendNext(t, m.c, m.proposer(), sign(t, m.faucet,
		TransferTx(m.faucet.PublicHex(), late.PublicHex(), 50_000, m.c.Nonce(m.faucet.PublicHex()))))
	appendNext(t, m.c, m.proposer(), sign(t, late, StakeTx(late.PublicHex(), 50_000, 0)))
	after, _ := m.c.Anchor(anchor.ID)
	if !reflect.DeepEqual(after.Assigned, anchor.Assigned) {
		t.Fatalf("assigned changed after late stake: %v -> %v", anchor.Assigned, after.Assigned)
	}
	genesis := m.c.Genesis()
	replayed, err := ValidateChain(&genesis, m.c.Blocks())
	if err != nil {
		t.Fatal(err)
	}
	replayedAnchor, ok := replayed.Anchor(anchor.ID)
	if !ok || !reflect.DeepEqual(replayedAnchor, after) {
		t.Fatalf("replayed anchor %+v ok=%v, want %+v", replayedAnchor, ok, after)
	}
}

func TestAssignmentDeterminismAndWeighting(t *testing.T) {
	params := DefaultParams()
	payer := mustIdentity(t).PublicHex()
	ids := make([]string, 5)
	stakes := map[string]uint64{payer: 1_000_000}
	for i := range ids {
		ids[i] = mustIdentity(t).PublicHex()
		stakes[ids[i]] = 5000
	}
	stakes[ids[4]] = params.MinStakeMilli - 1 // below minimum: ineligible

	first := AssignedVerifiers(hashOf('e'), payer, stakes, params)
	for i := 0; i < 10; i++ {
		if got := AssignedVerifiers(hashOf('e'), payer, stakes, params); !reflect.DeepEqual(got, first) {
			t.Fatalf("assignment not deterministic: %v vs %v", got, first)
		}
	}
	if len(first) != 3 {
		t.Fatalf("assigned %v, want 3", first)
	}
	for _, pub := range first {
		if pub == payer || pub == ids[4] {
			t.Fatalf("ineligible %s assigned", pub)
		}
	}

	// Stake weighting: one dominant staker is (nearly) always in
	// the k=3 of 4; equal stakers share selection roughly evenly.
	dominant := ids[0]
	weighted := map[string]uint64{dominant: 1_000_000, ids[1]: 1000, ids[2]: 1000, ids[3]: 1000}
	equal := map[string]uint64{ids[0]: 5000, ids[1]: 5000, ids[2]: 5000, ids[3]: 5000}
	domCount := 0
	equalCounts := map[string]int{}
	for i := 0; i < 200; i++ {
		anchorID := fmt.Sprintf("%064x", i+1)
		for _, pub := range AssignedVerifiers(anchorID, payer, weighted, params) {
			if pub == dominant {
				domCount++
			}
		}
		for _, pub := range AssignedVerifiers(anchorID, payer, equal, params) {
			equalCounts[pub]++
		}
	}
	if domCount < 190 {
		t.Fatalf("dominant staker assigned %d/200, want stake-weighted ~always", domCount)
	}
	for _, id := range ids[:4] {
		if equalCounts[id] < 100 || equalCounts[id] > 200 {
			t.Fatalf("equal staker %s assigned %d/200, want ~150", id, equalCounts[id])
		}
	}

	// Fewer eligible than k: everyone eligible is assigned.
	two := map[string]uint64{ids[0]: 5000, ids[1]: 5000}
	if got := AssignedVerifiers(hashOf('e'), payer, two, params); len(got) != 2 {
		t.Fatalf("assigned %v from 2 eligible, want both", got)
	}
	if got := AssignedVerifiers(hashOf('e'), payer, map[string]uint64{}, params); len(got) != 0 {
		t.Fatalf("assigned %v from nobody", got)
	}
}

func TestProofPayoutAndBurn(t *testing.T) {
	m := setupMarket(t, 5000, 5000, 5000, 5000)
	anchor := placeAnchor(t, m, 1, 1005, hashOf('c')) // burn floor(100.5)=100, payout 905
	assigned, other := assignedAndOther(t, m, anchor)

	// Only assigned may proof inside the claim window; the payer
	// never may.
	if err := appendErr(m.c, m.proposer(), proofTx(t, m, other, anchor, hashOf('c'), 0)); err == nil ||
		!strings.Contains(err.Error(), "not assigned") {
		t.Fatalf("unassigned proof in window: err=%v", err)
	}
	if err := appendErr(m.c, m.proposer(), proofTx(t, m, m.payer, anchor, hashOf('c'), 0)); err == nil ||
		!strings.Contains(err.Error(), "own anchor") {
		t.Fatalf("payer self-proof: err=%v", err)
	}

	balanceBefore := m.c.Balance(assigned.PublicHex())
	appendNext(t, m.c, m.proposer(), proofTx(t, m, assigned, anchor, hashOf('c'), 0))
	if got := m.c.Balance(assigned.PublicHex()); got != balanceBefore+905 {
		t.Fatalf("prover balance %d, want %d (+905 payout)", got, balanceBefore+905)
	}
	if got := m.c.State().BurnedMilli; got != 100 {
		t.Fatalf("burned %d, want 100", got)
	}
	if got := m.c.EscrowMilli(); got != 0 {
		t.Fatalf("escrow %d after proof, want 0", got)
	}
	done, _ := m.c.Anchor(anchor.ID)
	if done.Status != AnchorProofed || done.Prover != assigned.PublicHex() ||
		done.ReproducedStateRoot != hashOf('c') || done.EscrowMilli != 0 {
		t.Fatalf("proofed anchor %+v", done)
	}
	if err := m.c.State().CheckSupply(); err != nil {
		t.Fatal(err)
	}
	// Terminal: no second proof, no expiry.
	if err := appendErr(m.c, m.proposer(), proofTx(t, m, assigned, anchor, hashOf('c'), 0)); err == nil {
		t.Fatal("second proof accepted")
	}
	expire := sign(t, other, ExpireAnchorTx(other.PublicHex(), anchor.ID, m.c.Nonce(other.PublicHex())))
	if err := appendErr(m.c, m.proposer(), expire); err == nil {
		t.Fatal("expiry of proofed anchor accepted")
	}
}

func TestProofMismatchAndViolationsDispute(t *testing.T) {
	m := setupMarket(t, 5000, 5000, 5000, 5000)

	// Mismatched root: disputed, escrow retained, outcome recorded.
	anchor := placeAnchor(t, m, 1, 1000, hashOf('c'))
	assigned, other := assignedAndOther(t, m, anchor)
	balanceBefore := m.c.Balance(assigned.PublicHex())
	appendNext(t, m.c, m.proposer(), proofTx(t, m, assigned, anchor, hashOf('d'), 0))
	disputed, _ := m.c.Anchor(anchor.ID)
	if disputed.Status != AnchorDisputed || disputed.EscrowMilli != 1000 ||
		disputed.Prover != assigned.PublicHex() || disputed.ReproducedStateRoot != hashOf('d') {
		t.Fatalf("disputed anchor %+v", disputed)
	}
	if got := m.c.Balance(assigned.PublicHex()); got != balanceBefore {
		t.Fatalf("disputing prover paid: balance %d, want %d", got, balanceBefore)
	}
	if got := m.c.EscrowMilli(); got != 1000 {
		t.Fatalf("escrow %d, want 1000 retained", got)
	}
	if got := m.c.State().BurnedMilli; got != 0 {
		t.Fatalf("burned %d on dispute, want 0", got)
	}
	if err := m.c.State().CheckSupply(); err != nil {
		t.Fatal(err)
	}
	if err := appendErr(m.c, m.proposer(), proofTx(t, m, assigned, anchor, hashOf('c'), 0)); err == nil {
		t.Fatal("proof of disputed anchor accepted")
	}

	// Matching root but violations: also disputed.
	anchor2 := placeAnchor(t, m, 2, 1000, hashOf('c'))
	assigned2, _ := assignedAndOther(t, m, anchor2)
	appendNext(t, m.c, m.proposer(), proofTx(t, m, assigned2, anchor2, hashOf('c'), 2))
	disputed2, _ := m.c.Anchor(anchor2.ID)
	if disputed2.Status != AnchorDisputed || disputed2.ViolationCount != 2 {
		t.Fatalf("violation anchor %+v", disputed2)
	}
	if got := m.c.EscrowMilli(); got != 2000 {
		t.Fatalf("escrow %d, want both fees retained", got)
	}

	// Phase 5: a disputed anchor cannot settle before its
	// challenge window ends, but after the window expire-anchor
	// settles it — unchallenged, the dispute stands (invalid) and
	// the payer is refunded fee-minus-burn.
	expire := sign(t, other, ExpireAnchorTx(other.PublicHex(), anchor.ID, m.c.Nonce(other.PublicHex())))
	if err := appendErr(m.c, m.proposer(), expire); err == nil || !strings.Contains(err.Error(), "challenge window") {
		t.Fatalf("early settle of disputed anchor: err=%v", err)
	}
	advance(t, m, int(DefaultAnchorExpiryBlocks)+5)
	payerBefore := m.c.Balance(m.payer.PublicHex())
	expire = sign(t, other, ExpireAnchorTx(other.PublicHex(), anchor.ID, m.c.Nonce(other.PublicHex())))
	appendNext(t, m.c, m.proposer(), expire)
	settled, _ := m.c.Anchor(anchor.ID)
	if settled.Status != AnchorInvalid || settled.SettledHeight == 0 {
		t.Fatalf("settled disputed anchor %+v, want invalid/settled", settled)
	}
	if got := m.c.Balance(m.payer.PublicHex()); got != payerBefore+900 {
		t.Fatalf("payer balance %d, want %d (fee minus burn refund)", got, payerBefore+900)
	}
}

func TestOpenClaimAfterWindow(t *testing.T) {
	m := setupMarket(t, 5000, 5000, 5000, 5000)
	anchor := placeAnchor(t, m, 1, 1000, hashOf('c'))
	_, other := assignedAndOther(t, m, anchor)

	// Last assigned-only proof height is included+20.
	advance(t, m, int(DefaultClaimWindowBlocks)-1) // head = included+19, next = +20
	if err := appendErr(m.c, m.proposer(), proofTx(t, m, other, anchor, hashOf('c'), 0)); err == nil ||
		!strings.Contains(err.Error(), "not assigned") {
		t.Fatalf("unassigned proof at window end: err=%v", err)
	}
	advance(t, m, 1) // head = included+20, next = +21: open claim
	balanceBefore := m.c.Balance(other.PublicHex())
	appendNext(t, m.c, m.proposer(), proofTx(t, m, other, anchor, hashOf('c'), 0))
	if got := m.c.Balance(other.PublicHex()); got != balanceBefore+900 {
		t.Fatalf("open-claim prover balance %d, want %d (+900)", got, balanceBefore+900)
	}
	done, _ := m.c.Anchor(anchor.ID)
	if done.Status != AnchorProofed || done.Prover != other.PublicHex() {
		t.Fatalf("open-claimed anchor %+v", done)
	}
}

func TestAnchorExpiryRefund(t *testing.T) {
	m := setupMarket(t, 5000, 5000, 5000, 5000)
	anchor := placeAnchor(t, m, 1, 105, hashOf('c')) // burn 10, refund 95
	assigned, _ := assignedAndOther(t, m, anchor)
	anyone := mustIdentity(t)

	expire := func() Tx {
		return sign(t, anyone, ExpireAnchorTx(anyone.PublicHex(), anchor.ID, m.c.Nonce(anyone.PublicHex())))
	}
	if err := appendErr(m.c, m.proposer(), expire()); err == nil || !strings.Contains(err.Error(), "expires at height") {
		t.Fatalf("early expiry: err=%v", err)
	}
	// One block before the expiry height expiry still fails;
	// at the expiry height proofs are too late and expiry works.
	advance(t, m, int(DefaultAnchorExpiryBlocks)-2) // head = included+198, next = +199
	if err := appendErr(m.c, m.proposer(), expire()); err == nil {
		t.Fatal("expiry one block early accepted")
	}
	advance(t, m, 1) // head = included+199, next = +200 = expiry height
	if err := appendErr(m.c, m.proposer(), proofTx(t, m, assigned, anchor, hashOf('c'), 0)); err == nil ||
		!strings.Contains(err.Error(), "expiry") {
		t.Fatalf("proof at expiry height: err=%v", err)
	}
	payerBefore := m.c.Balance(m.payer.PublicHex())
	appendNext(t, m.c, m.proposer(), expire()) // anyone may expire; refund to payer
	if got := m.c.Balance(m.payer.PublicHex()); got != payerBefore+95 {
		t.Fatalf("payer balance %d, want %d (+95 refund)", got, payerBefore+95)
	}
	if got := m.c.State().BurnedMilli; got != 10 {
		t.Fatalf("burned %d, want 10", got)
	}
	if got := m.c.EscrowMilli(); got != 0 {
		t.Fatalf("escrow %d after expiry", got)
	}
	done, _ := m.c.Anchor(anchor.ID)
	if done.Status != AnchorExpired || done.EscrowMilli != 0 {
		t.Fatalf("expired anchor %+v", done)
	}
	if err := m.c.State().CheckSupply(); err != nil {
		t.Fatal(err)
	}
	if err := appendErr(m.c, m.proposer(), expire()); err == nil {
		t.Fatal("second expiry accepted")
	}
	if err := appendErr(m.c, m.proposer(), proofTx(t, m, assigned, anchor, hashOf('c'), 0)); err == nil {
		t.Fatal("proof of expired anchor accepted")
	}
}

func TestAnchorFieldValidation(t *testing.T) {
	m := setupMarket(t, 5000, 5000, 5000, 5000)
	bad := []AnchorRequest{
		{Account: "Tyler", Profile: "main", EnvelopeSeq: 1, EnvelopeHash: hashOf('a'), ClaimedStateRoot: hashOf('c'), FeeMilli: 100},
		{Account: "tyler", Profile: "bogus", EnvelopeSeq: 1, EnvelopeHash: hashOf('a'), ClaimedStateRoot: hashOf('c'), FeeMilli: 100},
		{Account: "tyler", Profile: "main", EnvelopeSeq: 0, EnvelopeHash: hashOf('a'), ClaimedStateRoot: hashOf('c'), FeeMilli: 100},
		{Account: "tyler", Profile: "main", EnvelopeSeq: 1, EnvelopeHash: "zz", ClaimedStateRoot: hashOf('c'), FeeMilli: 100},
		{Account: "tyler", Profile: "main", EnvelopeSeq: 1, EnvelopeHash: hashOf('a'), ClaimedStateRoot: "zz", FeeMilli: 100},
		{Account: "tyler", Profile: "main", EnvelopeSeq: 1, EnvelopeHash: hashOf('a'), LogHead: hashOf('b'), LogLen: 0, ClaimedStateRoot: hashOf('c'), FeeMilli: 100},
		{Account: "tyler", Profile: "main", EnvelopeSeq: 1, EnvelopeHash: hashOf('a'), LogHead: "zz", LogLen: 3, ClaimedStateRoot: hashOf('c'), FeeMilli: 100},
	}
	for i, req := range bad {
		tx := sign(t, m.payer, AnchorTx(m.payer.PublicHex(), req, m.c.Nonce(m.payer.PublicHex())))
		if err := appendErr(m.c, m.proposer(), tx); err == nil {
			t.Fatalf("bad anchor %d accepted: %+v", i, req)
		}
	}
	// Proof/expire for unknown anchors, proof carrying an amount,
	// and a transfer smuggling anchor fields are all rejected.
	v := m.verifiers[0]
	unknown := sign(t, v, ProofTx(v.PublicHex(), hashOf('f'), hashOf('c'), 0, m.c.Nonce(v.PublicHex())))
	if err := appendErr(m.c, m.proposer(), unknown); err == nil || !strings.Contains(err.Error(), "unknown anchor") {
		t.Fatalf("proof of unknown anchor: err=%v", err)
	}
	unknownExpire := sign(t, v, ExpireAnchorTx(v.PublicHex(), hashOf('f'), m.c.Nonce(v.PublicHex())))
	if err := appendErr(m.c, m.proposer(), unknownExpire); err == nil {
		t.Fatal("expire of unknown anchor accepted")
	}
	anchor := placeAnchor(t, m, 1, 1000, hashOf('c'))
	assigned, _ := assignedAndOther(t, m, anchor)
	paid := proofTx(t, m, assigned, anchor, hashOf('c'), 0)
	paid.AmountMilli = 5
	paid = sign(t, assigned, paid)
	if err := appendErr(m.c, m.proposer(), paid); err == nil {
		t.Fatal("proof with amount accepted")
	}
	smuggle := TransferTx(m.payer.PublicHex(), v.PublicHex(), 1, m.c.Nonce(m.payer.PublicHex()))
	smuggle.Account = "tyler"
	smuggle = sign(t, m.payer, smuggle)
	if err := appendErr(m.c, m.proposer(), smuggle); err == nil {
		t.Fatal("transfer with anchor fields accepted")
	}
	// Unstaked prover is rejected even if assigned: unstake an
	// assigned verifier below the minimum first.
	unstake := sign(t, assigned, UnstakeTx(assigned.PublicHex(), 4500, m.c.Nonce(assigned.PublicHex())))
	appendNext(t, m.c, m.proposer(), unstake)
	if err := appendErr(m.c, m.proposer(), proofTx(t, m, assigned, anchor, hashOf('c'), 0)); err == nil ||
		!strings.Contains(err.Error(), "below minimum") {
		t.Fatalf("unstaked assigned proof: err=%v", err)
	}
}

func TestAnchorPersistenceReplay(t *testing.T) {
	m := setupMarket(t, 5000, 5000, 5000, 5000)
	proofed := placeAnchor(t, m, 1, 1000, hashOf('c'))
	assigned, _ := assignedAndOther(t, m, proofed)
	appendNext(t, m.c, m.proposer(), proofTx(t, m, assigned, proofed, hashOf('c'), 0))
	open := placeAnchor(t, m, 2, 500, hashOf('d'))

	dir := t.TempDir() + "/chain"
	if err := SaveChain(dir, m.c); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadChain(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded.Anchors(), m.c.Anchors()) {
		t.Fatalf("loaded anchors %+v, want %+v", loaded.Anchors(), m.c.Anchors())
	}
	if loaded.EscrowMilli() != 500 || loaded.State().BurnedMilli != 100 {
		t.Fatalf("loaded escrow/burned %d/%d, want 500/100",
			loaded.EscrowMilli(), loaded.State().BurnedMilli)
	}
	wantRoot, err := m.c.State().StateRoot()
	if err != nil {
		t.Fatal(err)
	}
	gotRoot, err := loaded.State().StateRoot()
	if err != nil {
		t.Fatal(err)
	}
	if gotRoot != wantRoot {
		t.Fatalf("loaded state root %s, want %s", gotRoot, wantRoot)
	}
	if openAnchors := loaded.OpenAnchors(); len(openAnchors) != 1 || openAnchors[0].ID != open.ID {
		t.Fatalf("loaded open anchors %+v", openAnchors)
	}
	if err := loaded.State().CheckSupply(); err != nil {
		t.Fatal(err)
	}
}

// Phase 1 compatibility: transfer canonical bytes unchanged, and a
// genesis without the Phase 2 params fields takes the defaults.
func TestPhase1EncodingStability(t *testing.T) {
	tx := TransferTx("abc", "def", 5, 2)
	data, err := json.Marshal(&tx)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"kind":"transfer","from":"abc","to":"def","amountMilli":5,"nonce":2,"signature":""}`
	if string(data) != want {
		t.Fatalf("transfer JSON %s, want Phase 1 form %s", data, want)
	}
	params := DefaultParams()
	params.AssignmentK, params.ClaimWindowBlocks, params.AnchorExpiryBlocks = 0, 0, 0
	data, err = json.Marshal(&params)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "assignmentK") {
		t.Fatalf("zero Phase 2 params not omitted: %s", data)
	}
	m := setupMarketParams(t, params, 5000, 5000, 5000, 5000)
	anchor := placeAnchor(t, m, 1, 1000, hashOf('c'))
	if len(anchor.Assigned) != DefaultAssignmentK {
		t.Fatalf("assigned %v under Phase 1 params, want default k", anchor.Assigned)
	}
}

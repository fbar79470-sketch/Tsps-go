package chain

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"osrs-go-server/internal/p2psaves"
)

// Phase 5 tests: challenges/slashing, unbonding, status endpoint,
// timestamp drift. Market: payer funded 100_000, four verifiers
// staked 5_000 with 10_000 balance each (setupMarket funds
// stake+10_000). Anchor fee 1000 => burn 100, net 900. Challenge
// bond 100. Slash 50% of 5_000 stake = 2_500.

func phase5Params() Params {
	params := DefaultParams()
	params.ChallengeWindowBlocks = 10
	params.UnbondingBlocks = 5
	return params
}

func phase5Market(t *testing.T) *market {
	t.Helper()
	return setupMarketParams(t, phase5Params(), 5000, 5000, 5000, 5000)
}

// proposerExcept picks a staked verifier other than exclude (and
// other than the payer) to propose test blocks.
func proposerExcept(m *market, exclude *p2psaves.Identity) *p2psaves.Identity {
	for _, v := range m.verifiers {
		if v != exclude && m.c.Stake(v.PublicHex()) >= m.c.Params().MinStakeMilli {
			return v
		}
	}
	return m.verifiers[0]
}

func proofAnchor(t *testing.T, m *market, anchor Anchor, prover *p2psaves.Identity, root string, violations uint64) Anchor {
	t.Helper()
	tx := sign(t, prover, ProofTx(prover.PublicHex(), anchor.ID, root, violations,
		m.c.Nonce(prover.PublicHex())))
	appendNext(t, m.c, proposerExcept(m, prover), tx)
	got, ok := m.c.Anchor(anchor.ID)
	if !ok {
		t.Fatal("anchor vanished after proof")
	}
	return got
}

func challengeAnchor(t *testing.T, m *market, anchor Anchor, challenger *p2psaves.Identity, root string, violations, bond uint64) Anchor {
	t.Helper()
	tx := sign(t, challenger, ChallengeTx(challenger.PublicHex(), anchor.ID, root, violations, bond,
		m.c.Nonce(challenger.PublicHex())))
	appendNext(t, m.c, proposerExcept(m, challenger), tx)
	got, ok := m.c.Anchor(anchor.ID)
	if !ok {
		t.Fatal("anchor vanished after challenge")
	}
	return got
}

func checkSupply(t *testing.T, m *market) {
	t.Helper()
	if err := m.c.State().CheckSupply(); err != nil {
		t.Fatal(err)
	}
}

// assignedProverAndChallengers returns an assigned prover and two
// other verifiers (challengers need not be assigned).
func assignedProverAndChallengers(t *testing.T, m *market, anchor Anchor) (prover, ch1, ch2 *p2psaves.Identity) {
	t.Helper()
	for _, v := range m.verifiers {
		if anchor.IsAssigned(v.PublicHex()) && prover == nil {
			prover = v
		} else if ch1 == nil {
			ch1 = v
		} else if ch2 == nil {
			ch2 = v
		}
	}
	if prover == nil || ch1 == nil || ch2 == nil {
		t.Fatalf("prover/challengers not found: assigned %v", anchor.Assigned)
	}
	return prover, ch1, ch2
}

func TestChallengeOverturnsDisputedToProofed(t *testing.T) {
	m := phase5Market(t)
	claimed := hashOf('c')
	anchor := placeAnchor(t, m, 1, 1000, claimed)
	prover, ch1, ch2 := assignedProverAndChallengers(t, m, anchor)

	// Prover disputes (mismatched root): escrow held.
	anchor = proofAnchor(t, m, anchor, prover, hashOf('d'), 0)
	if anchor.Status != AnchorDisputed || m.c.EscrowMilli() != 1000 {
		t.Fatalf("after dispute status=%s escrow=%d", anchor.Status, m.c.EscrowMilli())
	}
	// One valid challenge: 1-1, quorum is 2 (k=3), no settle yet.
	anchor = challengeAnchor(t, m, anchor, ch1, claimed, 0, 100)
	if anchor.SettledHeight != 0 || anchor.Status != AnchorDisputed {
		t.Fatalf("settled early: %+v", anchor)
	}
	if m.c.EscrowMilli() != 1100 { // fee + bond
		t.Fatalf("escrow %d, want 1100", m.c.EscrowMilli())
	}
	checkSupply(t, m)
	// Second valid challenge reaches quorum: final valid.
	anchor = challengeAnchor(t, m, anchor, ch2, claimed, 0, 100)
	if anchor.Status != AnchorProofed || anchor.SettledHeight == 0 {
		t.Fatalf("after quorum status=%s settled=%d", anchor.Status, anchor.SettledHeight)
	}
	if m.c.EscrowMilli() != 0 {
		t.Fatalf("escrow %d after settle", m.c.EscrowMilli())
	}
	// Challengers: bond refunded + fee share 450 + slash share 1250.
	for _, ch := range []*p2psaves.Identity{ch1, ch2} {
		if got := m.c.Balance(ch.PublicHex()); got != 11_700 {
			t.Fatalf("challenger balance %d, want 11700", got)
		}
		if got := m.c.Stake(ch.PublicHex()); got != 5000 {
			t.Fatalf("challenger stake %d, want 5000", got)
		}
	}
	// Prover slashed 50%: stake 2500, balance untouched.
	if got := m.c.Stake(prover.PublicHex()); got != 2500 {
		t.Fatalf("prover stake %d, want 2500", got)
	}
	if got := m.c.Balance(prover.PublicHex()); got != 10_000 {
		t.Fatalf("prover balance %d, want 10000", got)
	}
	if got := m.c.Balance(m.payer.PublicHex()); got != 99_000 {
		t.Fatalf("payer balance %d, want 99000", got)
	}
	if got := m.c.State().BurnedMilli; got != 100 {
		t.Fatalf("burned %d, want 100 (fee burn only)", got)
	}
	checkSupply(t, m)
	// Settled anchors cannot be challenged again.
	late := sign(t, ch1, ChallengeTx(ch1.PublicHex(), anchor.ID, claimed, 0, 100,
		m.c.Nonce(ch1.PublicHex())))
	if err := appendErr(m.c, proposerExcept(m, ch1), late); err == nil {
		t.Fatal("challenge after settlement accepted")
	}
}

func TestChallengeOverturnsProofedToInvalid(t *testing.T) {
	m := phase5Market(t)
	claimed := hashOf('c')
	anchor := placeAnchor(t, m, 1, 1000, claimed)
	prover, ch1, ch2 := assignedProverAndChallengers(t, m, anchor)

	anchor = proofAnchor(t, m, anchor, prover, claimed, 0)
	if anchor.Status != AnchorProofed {
		t.Fatalf("status %s, want proofed", anchor.Status)
	}
	if got := m.c.Balance(prover.PublicHex()); got != 10_900 {
		t.Fatalf("prover balance %d after proof payout, want 10900", got)
	}
	// Two invalid challenges reach quorum: final invalid.
	anchor = challengeAnchor(t, m, anchor, ch1, hashOf('d'), 1, 100)
	anchor = challengeAnchor(t, m, anchor, ch2, hashOf('d'), 0, 100)
	if anchor.Status != AnchorInvalid || anchor.SettledHeight == 0 {
		t.Fatalf("status %s settled %d, want invalid/settled", anchor.Status, anchor.SettledHeight)
	}
	// Fee net clawed back from prover to payer.
	if got := m.c.Balance(prover.PublicHex()); got != 10_000 {
		t.Fatalf("prover balance %d, want 10000 after clawback", got)
	}
	if got := m.c.Balance(m.payer.PublicHex()); got != 99_900 {
		t.Fatalf("payer balance %d, want 99900 (fee minus burn refunded)", got)
	}
	// Prover slashed 2500, split to challengers; bonds refunded.
	if got := m.c.Stake(prover.PublicHex()); got != 2500 {
		t.Fatalf("prover stake %d, want 2500", got)
	}
	for _, ch := range []*p2psaves.Identity{ch1, ch2} {
		if got := m.c.Balance(ch.PublicHex()); got != 11_250 {
			t.Fatalf("challenger balance %d, want 11250", got)
		}
	}
	if got := m.c.State().BurnedMilli; got != 100 {
		t.Fatalf("burned %d, want 100", got)
	}
	if m.c.EscrowMilli() != 0 {
		t.Fatalf("escrow %d", m.c.EscrowMilli())
	}
	checkSupply(t, m)
}

func TestFailedChallengeSlashed(t *testing.T) {
	m := phase5Market(t)
	claimed := hashOf('c')
	anchor := placeAnchor(t, m, 1, 1000, claimed)
	prover, loser, winner := assignedProverAndChallengers(t, m, anchor)

	anchor = proofAnchor(t, m, anchor, prover, claimed, 0)
	// Invalid challenge (1-1), then valid challenge: valid reaches
	// quorum 2 (prover + winner), final valid.
	anchor = challengeAnchor(t, m, anchor, loser, hashOf('d'), 0, 100)
	anchor = challengeAnchor(t, m, anchor, winner, claimed, 0, 100)
	if anchor.Status != AnchorProofed || anchor.SettledHeight == 0 {
		t.Fatalf("status %s settled %d", anchor.Status, anchor.SettledHeight)
	}
	// Loser: bond burned, stake halved. Winner: bond back + slash pool.
	if got := m.c.Balance(loser.PublicHex()); got != 9_900 {
		t.Fatalf("loser balance %d, want 9900", got)
	}
	if got := m.c.Stake(loser.PublicHex()); got != 2500 {
		t.Fatalf("loser stake %d, want 2500", got)
	}
	if got := m.c.Balance(winner.PublicHex()); got != 12_500 {
		t.Fatalf("winner balance %d, want 12500", got)
	}
	// Prover keeps fee payout and stake.
	if got := m.c.Balance(prover.PublicHex()); got != 10_900 || m.c.Stake(prover.PublicHex()) != 5000 {
		t.Fatalf("prover balance/stake %d/%d", got, m.c.Stake(prover.PublicHex()))
	}
	if got := m.c.State().BurnedMilli; got != 200 {
		t.Fatalf("burned %d, want 200 (fee burn + losing bond)", got)
	}
	checkSupply(t, m)
}

func TestSettleAfterWindowTieKeepsOriginal(t *testing.T) {
	m := phase5Market(t) // challenge window 10
	claimed := hashOf('c')
	anchor := placeAnchor(t, m, 1, 1000, claimed)
	prover, ch1, ch2 := assignedProverAndChallengers(t, m, anchor)

	anchor = proofAnchor(t, m, anchor, prover, hashOf('d'), 0) // disputed
	anchor = challengeAnchor(t, m, anchor, ch1, claimed, 0, 100)
	// Settle before window end is rejected.
	expire := sign(t, m.faucet, ExpireAnchorTx(m.faucet.PublicHex(), anchor.ID,
		m.c.Nonce(m.faucet.PublicHex())))
	if err := appendErr(m.c, proposerExcept(m, nil), expire); err == nil ||
		!strings.Contains(err.Error(), "challenge window") {
		t.Fatalf("early settle err=%v", err)
	}
	// Advance past the window; a late challenge is rejected.
	for {
		height, _ := m.c.Head()
		if height > anchor.ChallengeWindowEnd(m.c.Params()) {
			break
		}
		appendNext(t, m.c, proposerExcept(m, nil))
	}
	late := sign(t, ch2, ChallengeTx(ch2.PublicHex(), anchor.ID, claimed, 0, 100,
		m.c.Nonce(ch2.PublicHex())))
	if err := appendErr(m.c, proposerExcept(m, ch2), late); err == nil {
		t.Fatal("challenge after window accepted")
	}
	// Permissionless settle: 1-1 tie keeps original (invalid).
	expire = sign(t, m.faucet, ExpireAnchorTx(m.faucet.PublicHex(), anchor.ID,
		m.c.Nonce(m.faucet.PublicHex())))
	appendNext(t, m.c, proposerExcept(m, nil), expire)
	got, _ := m.c.Anchor(anchor.ID)
	if got.Status != AnchorInvalid || got.SettledHeight == 0 {
		t.Fatalf("status %s settled %d, want invalid", got.Status, got.SettledHeight)
	}
	// Payer refunded fee-burn; losing challenger bond burned and
	// slashed with pool burned (no winning challenger).
	if bal := m.c.Balance(m.payer.PublicHex()); bal != 99_900 {
		t.Fatalf("payer balance %d, want 99900", bal)
	}
	if bal := m.c.Balance(ch1.PublicHex()); bal != 9_900 || m.c.Stake(ch1.PublicHex()) != 2500 {
		t.Fatalf("losing challenger balance/stake %d/%d", bal, m.c.Stake(ch1.PublicHex()))
	}
	if got := m.c.State().BurnedMilli; got != 100+100+2500 {
		t.Fatalf("burned %d, want 2700", got)
	}
	checkSupply(t, m)
}

func TestSettleUnchallengedProofedAfterWindow(t *testing.T) {
	m := phase5Market(t)
	claimed := hashOf('c')
	anchor := placeAnchor(t, m, 1, 1000, claimed)
	prover, _, _ := assignedProverAndChallengers(t, m, anchor)
	anchor = proofAnchor(t, m, anchor, prover, claimed, 0)
	for {
		height, _ := m.c.Head()
		if height > anchor.ChallengeWindowEnd(m.c.Params()) {
			break
		}
		appendNext(t, m.c, proposerExcept(m, nil))
	}
	expire := sign(t, m.faucet, ExpireAnchorTx(m.faucet.PublicHex(), anchor.ID,
		m.c.Nonce(m.faucet.PublicHex())))
	appendNext(t, m.c, proposerExcept(m, nil), expire)
	got, _ := m.c.Anchor(anchor.ID)
	if got.Status != AnchorProofed || got.SettledHeight == 0 {
		t.Fatalf("status %s settled %d", got.Status, got.SettledHeight)
	}
	if bal := m.c.Balance(prover.PublicHex()); bal != 10_900 {
		t.Fatalf("prover balance %d, want 10900 (no double payout)", bal)
	}
	checkSupply(t, m)
}

// With fewer than 2 assigned, one challenge cannot auto-resolve.
func TestChallengeNoQuorumWhenAssignedBelowTwo(t *testing.T) {
	params := phase5Params()
	m := setupMarketParams(t, params, 5000, 0) // v1 staked, v2 funded only
	claimed := hashOf('c')
	anchor := placeAnchor(t, m, 1, 1000, claimed)
	if len(anchor.Assigned) != 1 {
		t.Fatalf("assigned %v, want exactly 1", anchor.Assigned)
	}
	prover := m.verifiers[0]
	challenger := m.verifiers[1]
	// Challenger stakes after inclusion (not in snapshot).
	stake := sign(t, challenger, StakeTx(challenger.PublicHex(), 5000, 0))
	appendNext(t, m.c, prover, stake)
	anchor = proofAnchor(t, m, anchor, prover, hashOf('d'), 0)
	anchor = challengeAnchor(t, m, anchor, challenger, claimed, 0, 100)
	if anchor.SettledHeight != 0 {
		t.Fatal("single challenge auto-resolved with k<2")
	}
	// Window-end settle: tie keeps original invalid.
	for {
		height, _ := m.c.Head()
		if height > anchor.ChallengeWindowEnd(m.c.Params()) {
			break
		}
		appendNext(t, m.c, prover)
	}
	expire := sign(t, m.faucet, ExpireAnchorTx(m.faucet.PublicHex(), anchor.ID,
		m.c.Nonce(m.faucet.PublicHex())))
	appendNext(t, m.c, prover, expire)
	got, _ := m.c.Anchor(anchor.ID)
	if got.Status != AnchorInvalid {
		t.Fatalf("status %s, want invalid", got.Status)
	}
	checkSupply(t, m)
}

func TestChallengeValidation(t *testing.T) {
	m := phase5Market(t)
	claimed := hashOf('c')
	anchor := placeAnchor(t, m, 1, 1000, claimed)
	prover, ch1, _ := assignedProverAndChallengers(t, m, anchor)
	// Challenge an open anchor: rejected.
	early := sign(t, ch1, ChallengeTx(ch1.PublicHex(), anchor.ID, claimed, 0, 100, 0))
	if err := appendErr(m.c, proposerExcept(m, ch1), early); err == nil {
		t.Fatal("challenge of open anchor accepted")
	}
	anchor = proofAnchor(t, m, anchor, prover, claimed, 0)
	// Payer and prover cannot challenge; bond below minimum rejected.
	for name, tx := range map[string]Tx{
		"payer":  sign(t, m.payer, ChallengeTx(m.payer.PublicHex(), anchor.ID, hashOf('d'), 0, 100, m.c.Nonce(m.payer.PublicHex()))),
		"prover": sign(t, prover, ChallengeTx(prover.PublicHex(), anchor.ID, hashOf('d'), 0, 100, m.c.Nonce(prover.PublicHex()))),
		"bond":   sign(t, ch1, ChallengeTx(ch1.PublicHex(), anchor.ID, hashOf('d'), 0, 1, m.c.Nonce(ch1.PublicHex()))),
	} {
		if err := appendErr(m.c, proposerExcept(m, nil), tx); err == nil {
			t.Fatalf("%s challenge accepted", name)
		}
	}
	// Double vote rejected.
	anchor = challengeAnchor(t, m, anchor, ch1, hashOf('d'), 0, 100)
	again := sign(t, ch1, ChallengeTx(ch1.PublicHex(), anchor.ID, claimed, 0, 100,
		m.c.Nonce(ch1.PublicHex())))
	if err := appendErr(m.c, proposerExcept(m, ch1), again); err == nil {
		t.Fatal("second challenge by same voter accepted")
	}
	checkSupply(t, m)
}

func TestUnbondingRelease(t *testing.T) {
	m := phase5Market(t) // unbonding 5 blocks
	v := m.verifiers[0]
	unstake := sign(t, v, UnstakeTx(v.PublicHex(), 2000, m.c.Nonce(v.PublicHex())))
	appendNext(t, m.c, m.verifiers[1], unstake)
	height, _ := m.c.Head()
	if got := m.c.Balance(v.PublicHex()); got != 10_000 {
		t.Fatalf("balance %d after unstake, want 10000 (not instant)", got)
	}
	if got := m.c.Unbonding(v.PublicHex()); got != 2000 || m.c.TotalUnbonding() != 2000 {
		t.Fatalf("unbonding %d total %d", got, m.c.TotalUnbonding())
	}
	if got := m.c.Stake(v.PublicHex()); got != 3000 {
		t.Fatalf("stake %d, want 3000", got)
	}
	checkSupply(t, m)
	// Release at height+5: advance to just before, still unbonding.
	for {
		h, _ := m.c.Head()
		if h >= height+4 {
			break
		}
		appendNext(t, m.c, m.verifiers[1])
	}
	if got := m.c.Unbonding(v.PublicHex()); got != 2000 {
		t.Fatalf("unbonding %d before release height", got)
	}
	appendNext(t, m.c, m.verifiers[1]) // release height block
	if got := m.c.Unbonding(v.PublicHex()); got != 0 {
		t.Fatalf("unbonding %d after release", got)
	}
	if got := m.c.Balance(v.PublicHex()); got != 12_000 {
		t.Fatalf("balance %d after release, want 12000", got)
	}
	checkSupply(t, m)
}

// Slashing reaches into unbonding: unstaking after a bad proof
// does not dodge settlement.
func TestSlashFromUnbonding(t *testing.T) {
	m := phase5Market(t)
	claimed := hashOf('c')
	anchor := placeAnchor(t, m, 1, 1000, claimed)
	prover, ch1, ch2 := assignedProverAndChallengers(t, m, anchor)
	anchor = proofAnchor(t, m, anchor, prover, hashOf('d'), 0) // disputed
	// Prover unstakes everything.
	unstake := sign(t, prover, UnstakeTx(prover.PublicHex(), 5000, m.c.Nonce(prover.PublicHex())))
	appendNext(t, m.c, proposerExcept(m, prover), unstake)
	if m.c.Stake(prover.PublicHex()) != 0 || m.c.Unbonding(prover.PublicHex()) != 5000 {
		t.Fatalf("stake/unbonding %d/%d", m.c.Stake(prover.PublicHex()), m.c.Unbonding(prover.PublicHex()))
	}
	anchor = challengeAnchor(t, m, anchor, ch1, claimed, 0, 100)
	anchor = challengeAnchor(t, m, anchor, ch2, claimed, 0, 100)
	if anchor.Status != AnchorProofed {
		t.Fatalf("status %s", anchor.Status)
	}
	if got := m.c.Unbonding(prover.PublicHex()); got != 2500 {
		t.Fatalf("prover unbonding %d, want 2500 after 50%% slash", got)
	}
	checkSupply(t, m)
}

func TestTimestampDriftBound(t *testing.T) {
	m := phase5Market(t)
	height, _ := m.c.Head()
	last := genesisTs + int64(height)*1000 // nextTs convention: block h at genesis+h*1000
	// Exactly +2h is allowed.
	if _, err := m.c.AppendBlock(m.verifiers[0], nil, last+MaxTimestampDriftMs); err != nil {
		t.Fatalf("block at drift bound rejected: %v", err)
	}
	// +2h+1ms past the new parent is rejected.
	if _, err := m.c.AppendBlock(m.verifiers[0], nil, last+2*MaxTimestampDriftMs+1); err == nil ||
		!strings.Contains(err.Error(), "drift") {
		t.Fatalf("over-drift block err=%v", err)
	}
}

// Replay persistence: a settled challenge + unbonding chain
// reloads from disk identically.
func TestChallengeReplayPersistence(t *testing.T) {
	m := phase5Market(t)
	claimed := hashOf('c')
	anchor := placeAnchor(t, m, 1, 1000, claimed)
	prover, ch1, ch2 := assignedProverAndChallengers(t, m, anchor)
	anchor = proofAnchor(t, m, anchor, prover, hashOf('d'), 0)
	anchor = challengeAnchor(t, m, anchor, ch1, claimed, 0, 100)
	anchor = challengeAnchor(t, m, anchor, ch2, claimed, 0, 100)
	unstake := sign(t, ch1, UnstakeTx(ch1.PublicHex(), 1000, m.c.Nonce(ch1.PublicHex())))
	appendNext(t, m.c, proposerExcept(m, ch1), unstake)

	dir := t.TempDir()
	if err := SaveChain(dir, m.c); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadChain(dir)
	if err != nil {
		t.Fatal(err)
	}
	wantHeight, wantHash := m.c.Head()
	gotHeight, gotHash := loaded.Head()
	if wantHeight != gotHeight || wantHash != gotHash {
		t.Fatalf("head %d/%s vs %d/%s", gotHeight, gotHash, wantHeight, wantHash)
	}
	got, ok := loaded.Anchor(anchor.ID)
	if !ok || got.Status != AnchorProofed || len(got.Challenges) != 2 {
		t.Fatalf("loaded anchor %+v ok=%v", got, ok)
	}
	if loaded.Unbonding(ch1.PublicHex()) != 1000 {
		t.Fatalf("loaded unbonding %d", loaded.Unbonding(ch1.PublicHex()))
	}
	if err := loaded.State().CheckSupply(); err != nil {
		t.Fatal(err)
	}
}

func TestNodeStatusEndpoint(t *testing.T) {
	m := phase5Market(t)
	anchor := placeAnchor(t, m, 1, 1000, hashOf('c'))
	_ = anchor
	node, err := NewNode(NodeConfig{Identity: m.verifiers[0], Chain: m.c})
	if err != nil {
		t.Fatal(err)
	}
	// Mempool accepts a challenge-shaped tx (shape only here).
	server := httptest.NewServer(node.Handler())
	defer server.Close()

	req, err := http.NewRequest(http.MethodGet, server.URL+"/chain/status", nil)
	if err != nil {
		t.Fatal(err)
	}
	node.signRequest(req, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status code %d", resp.StatusCode)
	}
	var st StatusInfo
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	height, hash := m.c.Head()
	if st.Height != height || st.HeadHash != hash || st.GenesisHash != node.GenesisHash() {
		t.Fatalf("status head %+v", st)
	}
	if st.SupplyMilli != DefaultParams().SupplyMilli || st.EscrowMilli != 1000 ||
		st.TotalStakedMilli != 20_000 || st.AnchorsByStatus["open"] != 1 ||
		st.BridgeOperator != m.faucet.PublicHex() || st.OwnStakeMilli != 5000 ||
		st.OwnBalanceMilli != 10_000 {
		t.Fatalf("status %+v", st)
	}
	// Unsigned is refused.
	resp2, err := http.Get(server.URL + "/chain/status")
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode == http.StatusOK {
		t.Fatal("unsigned status accepted")
	}
	// Mempool shape: valid challenge accepted, bad bond rejected.
	challenger := m.verifiers[1]
	good := sign(t, challenger, ChallengeTx(challenger.PublicHex(), anchor.ID, hashOf('d'), 0, 100, m.c.Nonce(challenger.PublicHex())))
	if _, err := node.AddTx(good); err != nil {
		t.Fatalf("mempool rejected challenge shape: %v", err)
	}
	bad := sign(t, m.verifiers[2], ChallengeTx(m.verifiers[2].PublicHex(), anchor.ID, hashOf('d'), 0, 1, m.c.Nonce(m.verifiers[2].PublicHex())))
	if _, err := node.AddTx(bad); err == nil {
		t.Fatal("mempool accepted sub-minimum challenge bond")
	}
}

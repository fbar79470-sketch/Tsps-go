package chain

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"osrs-go-server/internal/p2psaves"
)

const genesisTs = int64(1_800_000_000_000)

func mustIdentity(t *testing.T) *p2psaves.Identity {
	t.Helper()
	id, err := p2psaves.GenerateIdentity()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// testChain returns a chain whose genesis signer is also the faucet
// holding the whole default supply, plus a second empty account.
func testChain(t *testing.T) (c *Chain, faucet, alice *p2psaves.Identity) {
	t.Helper()
	faucet = mustIdentity(t)
	alice = mustIdentity(t)
	genesis, err := DefaultGenesis(faucet.PublicHex(), genesisTs, faucet)
	if err != nil {
		t.Fatal(err)
	}
	c, err = NewChain(genesis)
	if err != nil {
		t.Fatal(err)
	}
	return c, faucet, alice
}

func sign(t *testing.T, id *p2psaves.Identity, tx Tx) Tx {
	t.Helper()
	if err := SignTx(id, &tx); err != nil {
		t.Fatal(err)
	}
	return tx
}

func appendOK(t *testing.T, c *Chain, proposer *p2psaves.Identity, ts int64, txs ...Tx) *Block {
	t.Helper()
	b, err := c.AppendBlock(proposer, txs, ts)
	if err != nil {
		t.Fatalf("AppendBlock: %v", err)
	}
	return b
}

func TestGenesisSupply(t *testing.T) {
	c, faucet, _ := testChain(t)
	params := DefaultParams()
	if params.SupplyMilli != 1_000_000_000 {
		t.Fatalf("default supply %d, want 1e9 milli (1M bonds)", params.SupplyMilli)
	}
	if got := c.Balance(faucet.PublicHex()); got != params.SupplyMilli {
		t.Fatalf("faucet balance %d, want full supply %d", got, params.SupplyMilli)
	}
	if height, _ := c.Head(); height != 0 {
		t.Fatalf("head height %d at genesis, want 0", height)
	}
	if err := c.State().CheckSupply(); err != nil {
		t.Fatal(err)
	}

	// Allocations that do not sum to supply are not a genesis.
	signer := mustIdentity(t)
	if _, err := NewGenesis(params, map[string]uint64{signer.PublicHex(): params.SupplyMilli - 1}, genesisTs, signer); err == nil {
		t.Fatal("under-allocated genesis accepted")
	}
	if _, err := NewGenesis(params, map[string]uint64{signer.PublicHex(): params.SupplyMilli + 1}, genesisTs, signer); err == nil {
		t.Fatal("over-allocated genesis accepted")
	}
	// Tampering with a signed genesis breaks validation.
	genesis, err := DefaultGenesis(faucet.PublicHex(), genesisTs, faucet)
	if err != nil {
		t.Fatal(err)
	}
	genesis.Allocations[faucet.PublicHex()]--
	genesis.Allocations[signer.PublicHex()] = 1
	if err := genesis.Validate(); err == nil {
		t.Fatal("tampered genesis validated")
	}
	if _, err := NewChain(genesis); err == nil {
		t.Fatal("chain built on tampered genesis")
	}
}

func TestTransferAndNonceReplay(t *testing.T) {
	c, faucet, alice := testChain(t)
	tx := sign(t, faucet, TransferTx(faucet.PublicHex(), alice.PublicHex(), 5000, 0))
	appendOK(t, c, faucet, genesisTs+1000, tx)
	if got := c.Balance(alice.PublicHex()); got != 5000 {
		t.Fatalf("alice balance %d, want 5000", got)
	}
	if got := c.Nonce(faucet.PublicHex()); got != 1 {
		t.Fatalf("faucet nonce %d, want 1", got)
	}

	// Replaying the exact same signed tx must fail on nonce.
	if _, err := c.AppendBlock(faucet, []Tx{tx}, genesisTs+2000); err == nil || !strings.Contains(err.Error(), "nonce") {
		t.Fatalf("replayed tx: err=%v, want nonce rejection", err)
	}
	// Skipping a nonce fails too.
	skip := sign(t, faucet, TransferTx(faucet.PublicHex(), alice.PublicHex(), 1, 7))
	if _, err := c.AppendBlock(faucet, []Tx{skip}, genesisTs+2000); err == nil {
		t.Fatal("nonce-skipping tx accepted")
	}
	if height, _ := c.Head(); height != 1 {
		t.Fatalf("head %d after rejected blocks, want 1 (state untouched)", height)
	}
	if got := c.Balance(alice.PublicHex()); got != 5000 {
		t.Fatalf("alice balance %d after rejected blocks, want 5000", got)
	}
}

func TestInsufficientFundsAndBadAmounts(t *testing.T) {
	c, faucet, alice := testChain(t)
	// Alice has nothing.
	tx := sign(t, alice, TransferTx(alice.PublicHex(), faucet.PublicHex(), 1, 0))
	if _, err := c.AppendBlock(faucet, []Tx{tx}, genesisTs+1000); err == nil || !strings.Contains(err.Error(), "insufficient") {
		t.Fatalf("overspend: err=%v, want insufficient balance", err)
	}
	// More than the whole supply.
	tx = sign(t, faucet, TransferTx(faucet.PublicHex(), alice.PublicHex(), DefaultParams().SupplyMilli+1, 0))
	if _, err := c.AppendBlock(faucet, []Tx{tx}, genesisTs+1000); err == nil {
		t.Fatal("over-supply transfer accepted")
	}
	// Zero amount.
	tx = sign(t, faucet, TransferTx(faucet.PublicHex(), alice.PublicHex(), 0, 0))
	if _, err := c.AppendBlock(faucet, []Tx{tx}, genesisTs+1000); err == nil {
		t.Fatal("zero transfer accepted")
	}
	// Challenge is real since Phase 5: a challenge for an unknown
	// anchor is rejected on state, not as reserved.
	tx = sign(t, faucet, ChallengeTx(faucet.PublicHex(), strings.Repeat("a", 64), strings.Repeat("b", 64), 0, 10, 0))
	if _, err := c.AppendBlock(faucet, []Tx{tx}, genesisTs+1000); err == nil || !strings.Contains(err.Error(), "unknown anchor") {
		t.Fatalf("challenge tx: err=%v, want unknown-anchor rejection", err)
	}
}

func TestBadSignature(t *testing.T) {
	c, faucet, alice := testChain(t)
	// Signed by alice, claiming to be from faucet.
	tx := TransferTx(faucet.PublicHex(), alice.PublicHex(), 100, 0)
	data, err := tx.SigningBytes()
	if err != nil {
		t.Fatal(err)
	}
	tx.Signature = hex.EncodeToString(alice.Sign(data))
	if _, err := c.AppendBlock(faucet, []Tx{tx}, genesisTs+1000); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatalf("forged tx: err=%v, want signature rejection", err)
	}
	// SignTx refuses a mismatched identity outright.
	tx2 := TransferTx(faucet.PublicHex(), alice.PublicHex(), 100, 0)
	if err := SignTx(alice, &tx2); err == nil {
		t.Fatal("SignTx signed for another account")
	}
	// A block signed by a non-proposer is rejected on AddBlock.
	good := sign(t, faucet, TransferTx(faucet.PublicHex(), alice.PublicHex(), 100, 0))
	b := appendOK(t, c, faucet, genesisTs+1000, good)
	forged := *b
	forged.Signature = hex.EncodeToString(alice.Sign(mustSigningBytes(t, &forged)))
	c2, _, _ := testChainOn(t, c)
	if err := c2.AddBlock(forged); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatalf("forged block: err=%v, want signature rejection", err)
	}
}

func mustSigningBytes(t *testing.T, b *Block) []byte {
	t.Helper()
	data, err := b.SigningBytes()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// testChainOn returns a fresh empty chain on the same genesis as c.
func testChainOn(t *testing.T, c *Chain) (*Chain, *p2psaves.Identity, *p2psaves.Identity) {
	t.Helper()
	genesis := c.Genesis()
	fresh, err := NewChain(&genesis)
	if err != nil {
		t.Fatal(err)
	}
	return fresh, nil, nil
}

func TestStakeUnstakeAndProposerEligibility(t *testing.T) {
	c, faucet, alice := testChain(t)
	// Fund alice, she stakes the minimum in the same block the
	// genesis signer proposes (bootstrap: no stake exists yet).
	fund := sign(t, faucet, TransferTx(faucet.PublicHex(), alice.PublicHex(), 10_000, 0))
	appendOK(t, c, faucet, genesisTs+1000, fund)
	stake := sign(t, alice, StakeTx(alice.PublicHex(), DefaultParams().MinStakeMilli, 0))
	appendOK(t, c, faucet, genesisTs+2000, stake)
	if got := c.Stake(alice.PublicHex()); got != 1000 {
		t.Fatalf("alice stake %d, want 1000", got)
	}
	if got := c.Balance(alice.PublicHex()); got != 9000 {
		t.Fatalf("alice balance %d, want 9000", got)
	}

	// Now stake exists: the genesis signer (unstaked) may no longer
	// propose, alice (staked at minimum) may.
	if _, err := c.AppendBlock(faucet, nil, genesisTs+3000); err == nil || !strings.Contains(err.Error(), "stake") {
		t.Fatalf("unstaked proposer after bootstrap: err=%v", err)
	}
	appendOK(t, c, alice, genesisTs+3000)

	// Unstake more than staked fails; unstaking all moves stake to
	// unbonding (Phase 5, not instant balance) and hands proposal
	// rights back to the genesis signer (total stake is zero;
	// unbonding does not count as stake).
	over := sign(t, alice, UnstakeTx(alice.PublicHex(), 1001, 1))
	if _, err := c.AppendBlock(alice, []Tx{over}, genesisTs+4000); err == nil {
		t.Fatal("over-unstake accepted")
	}
	unstake := sign(t, alice, UnstakeTx(alice.PublicHex(), 1000, 1))
	appendOK(t, c, alice, genesisTs+4000, unstake)
	if got := c.Balance(alice.PublicHex()); got != 9_000 {
		t.Fatalf("alice balance %d after unstake, want 9000 (unbonding)", got)
	}
	if got := c.Unbonding(alice.PublicHex()); got != 1000 {
		t.Fatalf("alice unbonding %d, want 1000", got)
	}
	appendOK(t, c, faucet, genesisTs+5000)
	// Advance past the unbonding delay (default 100 blocks from
	// the unstake block at height 4): release lands in balance.
	for i := 0; i < 100; i++ {
		height, _ := c.Head()
		appendOK(t, c, faucet, genesisTs+int64(height+1)*1000)
	}
	if got := c.Unbonding(alice.PublicHex()); got != 0 {
		t.Fatalf("alice unbonding %d after release, want 0", got)
	}
	if got := c.Balance(alice.PublicHex()); got != 10_000 {
		t.Fatalf("alice balance %d after unbonding release, want 10000", got)
	}
	if err := c.State().CheckSupply(); err != nil {
		t.Fatal(err)
	}
}

func TestTamperedBlockAndStateRoot(t *testing.T) {
	c, faucet, alice := testChain(t)
	tx := sign(t, faucet, TransferTx(faucet.PublicHex(), alice.PublicHex(), 5000, 0))
	b := appendOK(t, c, faucet, genesisTs+1000, tx)

	// Tamper the amount after signing: tx signature no longer checks.
	tampered := *b
	tampered.Txs = append([]Tx{}, b.Txs...)
	tampered.Txs[0].AmountMilli = 6000
	// Re-sign the block so only the tx-level check can catch it.
	if err := SignBlock(faucet, &tampered); err != nil {
		t.Fatal(err)
	}
	fresh, _, _ := testChainOn(t, c)
	if err := fresh.AddBlock(tampered); err == nil {
		t.Fatal("block with tampered tx accepted")
	}

	// A proposer-signed block lying about its state root is caught
	// by recomputation.
	lying := *b
	lying.StateRoot = strings.Repeat("0", 64)
	if err := SignBlock(faucet, &lying); err != nil {
		t.Fatal(err)
	}
	fresh, _, _ = testChainOn(t, c)
	if err := fresh.AddBlock(lying); err == nil || !strings.Contains(err.Error(), "stateRoot") {
		t.Fatalf("lying state root: err=%v", err)
	}

	// Wrong prev-hash / height do not chain.
	unchained := *b
	unchained.PrevHash = strings.Repeat("f", 64)
	if err := SignBlock(faucet, &unchained); err != nil {
		t.Fatal(err)
	}
	fresh, _, _ = testChainOn(t, c)
	if err := fresh.AddBlock(unchained); err == nil {
		t.Fatal("unchained block accepted")
	}
	// The honest block still validates from genesis via replay.
	genesis := c.Genesis()
	if _, err := ValidateChain(&genesis, c.Blocks()); err != nil {
		t.Fatalf("honest chain failed replay: %v", err)
	}
}

func TestPersistenceRoundTrip(t *testing.T) {
	c, faucet, alice := testChain(t)
	appendOK(t, c, faucet, genesisTs+1000,
		sign(t, faucet, TransferTx(faucet.PublicHex(), alice.PublicHex(), 10_000, 0)))
	appendOK(t, c, faucet, genesisTs+2000,
		sign(t, alice, StakeTx(alice.PublicHex(), 1000, 0)))
	appendOK(t, c, alice, genesisTs+3000)

	dir := filepath.Join(t.TempDir(), "chain")
	if err := SaveChain(dir, c); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{genesisFile, blocksFile} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode %o, want 600", name, info.Mode().Perm())
		}
	}
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("chain dir mode %v err %v, want 700", info.Mode().Perm(), err)
	}

	loaded, err := LoadChain(dir)
	if err != nil {
		t.Fatal(err)
	}
	wantHeight, wantHash := c.Head()
	gotHeight, gotHash := loaded.Head()
	if wantHeight != gotHeight || wantHash != gotHash {
		t.Fatalf("loaded head (%d,%s), want (%d,%s)", gotHeight, gotHash, wantHeight, wantHash)
	}
	if loaded.Balance(alice.PublicHex()) != 9000 || loaded.Stake(alice.PublicHex()) != 1000 {
		t.Fatalf("loaded alice balance/stake %d/%d, want 9000/1000",
			loaded.Balance(alice.PublicHex()), loaded.Stake(alice.PublicHex()))
	}

	// Corrupting a stored block makes load fail, not silently pass.
	blocksPath := filepath.Join(dir, blocksFile)
	data, err := os.ReadFile(blocksPath)
	if err != nil {
		t.Fatal(err)
	}
	corrupt := strings.Replace(string(data), `"amountMilli":10000`, `"amountMilli":99999`, 1)
	if corrupt == string(data) {
		t.Fatal("test setup: amount not found in blocks file")
	}
	if err := os.WriteFile(blocksPath, []byte(corrupt), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadChain(dir); err == nil {
		t.Fatal("corrupted chain loaded without error")
	}
}

func TestForkChoiceAndFinality(t *testing.T) {
	c, faucet, alice := testChain(t)
	appendOK(t, c, faucet, genesisTs+1000,
		sign(t, faucet, TransferTx(faucet.PublicHex(), alice.PublicHex(), 100, 0)))

	// A competing fork from the same genesis, also height 1.
	fork, _, _ := testChainOn(t, c)
	appendOK(t, fork, faucet, genesisTs+1000,
		sign(t, faucet, TransferTx(faucet.PublicHex(), alice.PublicHex(), 200, 0)))

	_, hashC := c.Head()
	_, hashFork := fork.Head()
	if hashC == hashFork {
		t.Fatal("test setup: forks have identical head hash")
	}
	winner, err := ChooseFork(c, fork)
	if err != nil {
		t.Fatal(err)
	}
	want := c
	if hashFork < hashC {
		want = fork
	}
	if winner != want {
		t.Fatal("tie-break did not pick lower head hash")
	}
	// Longer beats the tie-break.
	appendOK(t, fork, faucet, genesisTs+2000)
	winner, err = ChooseFork(c, fork)
	if err != nil {
		t.Fatal(err)
	}
	if winner != fork {
		t.Fatal("longer chain did not win fork choice")
	}
	// Different genesis is not a fork.
	other, _, _ := testChain(t)
	if _, err := ChooseFork(c, other); err == nil {
		t.Fatal("ChooseFork accepted different geneses")
	}

	// Finality: depth 6, so height 8 finalizes 2.
	for i := 0; i < 6; i++ {
		appendOK(t, fork, faucet, genesisTs+3000+int64(i)*1000)
	}
	if height, _ := fork.Head(); height != 8 {
		t.Fatalf("fork height %d, want 8", height)
	}
	if got := fork.FinalizedHeight(); got != 2 {
		t.Fatalf("finalized height %d, want 2", got)
	}
	if got := c.FinalizedHeight(); got != 0 {
		t.Fatalf("finalized height %d at height 1, want 0", got)
	}
}

func TestSupplyConservationAcrossOps(t *testing.T) {
	c, faucet, alice := testChain(t)
	bob := mustIdentity(t)
	ops := []struct {
		proposer *p2psaves.Identity
		txs      []Tx
	}{
		{faucet, []Tx{sign(t, faucet, TransferTx(faucet.PublicHex(), alice.PublicHex(), 50_000, 0))}},
		{faucet, []Tx{sign(t, alice, StakeTx(alice.PublicHex(), 20_000, 0))}},
		{alice, []Tx{sign(t, alice, TransferTx(alice.PublicHex(), bob.PublicHex(), 12_345, 1))}},
		{alice, []Tx{sign(t, alice, UnstakeTx(alice.PublicHex(), 5_000, 2))}},
		{alice, []Tx{sign(t, bob, StakeTx(bob.PublicHex(), 2_345, 0))}},
	}
	for i, op := range ops {
		appendOK(t, c, op.proposer, genesisTs+int64(i+1)*1000, op.txs...)
		if err := c.State().CheckSupply(); err != nil {
			t.Fatalf("after block %d: %v", i+1, err)
		}
	}
	// Unstaked 5_000 is unbonding, not balance (Phase 5).
	if c.Balance(alice.PublicHex()) != 50_000-20_000-12_345 {
		t.Fatalf("alice balance %d", c.Balance(alice.PublicHex()))
	}
	if c.Unbonding(alice.PublicHex()) != 5_000 {
		t.Fatalf("alice unbonding %d, want 5000", c.Unbonding(alice.PublicHex()))
	}
	if c.Stake(alice.PublicHex()) != 15_000 || c.Stake(bob.PublicHex()) != 2_345 {
		t.Fatalf("stakes alice=%d bob=%d", c.Stake(alice.PublicHex()), c.Stake(bob.PublicHex()))
	}
	if c.State().BurnedMilli != 0 {
		t.Fatalf("burned %d without anchors, want 0", c.State().BurnedMilli)
	}
}

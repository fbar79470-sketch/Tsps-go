package chain

import (
	"path/filepath"
	"strings"
	"testing"

	"osrs-go-server/internal/p2psaves"
)

// bridgeChain: small supply (100 bonds), genesis signer holds 40,
// a distinct bridge operator holds the 60-bond reserve. Alice starts
// empty. Proposer is the genesis signer (no stake yet).
func bridgeChain(t *testing.T) (c *Chain, signer, operator, alice *p2psaves.Identity) {
	t.Helper()
	signer = mustIdentity(t)
	operator = mustIdentity(t)
	alice = mustIdentity(t)
	params := DefaultParams()
	params.SupplyMilli = 100 * MilliPerBond
	params.BridgeOperator = operator.PublicHex()
	genesis, err := NewGenesis(params, map[string]uint64{
		signer.PublicHex():   40 * MilliPerBond,
		operator.PublicHex(): 60 * MilliPerBond,
	}, genesisTs, signer)
	if err != nil {
		t.Fatal(err)
	}
	c, err = NewChain(genesis)
	if err != nil {
		t.Fatal(err)
	}
	if c.BridgeOperator() != operator.PublicHex() {
		t.Fatalf("operator %s, want %s", c.BridgeOperator(), operator.PublicHex())
	}
	if got := c.BridgeReserveMilli(); got != 60*MilliPerBond {
		t.Fatalf("reserve %d, want 60000", got)
	}
	return c, signer, operator, alice
}

func depositTx(t *testing.T, user, operator *p2psaves.Identity, count uint64, id string, nonce uint64) Tx {
	t.Helper()
	tx := BridgeDepositTx(user.PublicHex(), "alice", count, id, nonce)
	if err := CountersignBridgeTx(operator, &tx); err != nil {
		t.Fatal(err)
	}
	return sign(t, user, tx)
}

func withdrawTx(t *testing.T, user, operator *p2psaves.Identity, count, nonce uint64) Tx {
	t.Helper()
	tx := BridgeWithdrawTx(user.PublicHex(), "alice", count, nonce)
	if err := CountersignBridgeTx(operator, &tx); err != nil {
		t.Fatal(err)
	}
	return sign(t, user, tx)
}

const depositID1 = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const depositID2 = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

func TestBridgeDepositWithdrawRedeem(t *testing.T) {
	c, signer, operator, alice := bridgeChain(t)

	// Deposit 3 bonds: reserve 60k -> 57k, alice 0 -> 3000.
	appendOK(t, c, signer, genesisTs+1, depositTx(t, alice, operator, 3, depositID1, 0))
	if got := c.Balance(alice.PublicHex()); got != 3000 {
		t.Fatalf("alice balance %d, want 3000", got)
	}
	if got := c.BridgeReserveMilli(); got != 57_000 {
		t.Fatalf("reserve %d, want 57000", got)
	}
	if rec, ok := c.Deposit(depositID1); !ok || rec.BondCount != 3 || rec.Account != "alice" {
		t.Fatalf("deposit record %+v ok=%v", rec, ok)
	}
	if err := c.State().CheckSupply(); err != nil {
		t.Fatal(err)
	}

	// Replay of the same deposit id (fresh nonce) is rejected and
	// leaves state untouched.
	if _, err := c.AppendBlock(signer, []Tx{depositTx(t, alice, operator, 3, depositID1, 1)}, genesisTs+2); err == nil ||
		!strings.Contains(err.Error(), "duplicate bridge deposit") {
		t.Fatalf("replayed deposit: err=%v", err)
	}
	if got := c.Balance(alice.PublicHex()); got != 3000 {
		t.Fatalf("alice balance after replay %d, want 3000", got)
	}

	// Withdraw 2 bonds: alice 3000 -> 1000, reserve back up, claim pending.
	wd := withdrawTx(t, alice, operator, 2, 1)
	claimID, err := WithdrawalClaimID(wd)
	if err != nil {
		t.Fatal(err)
	}
	appendOK(t, c, signer, genesisTs+3, wd)
	if got := c.Balance(alice.PublicHex()); got != 1000 {
		t.Fatalf("alice balance %d, want 1000", got)
	}
	if got := c.BridgeReserveMilli(); got != 59_000 {
		t.Fatalf("reserve %d, want 59000", got)
	}
	pending := c.PendingWithdrawals("alice")
	if len(pending) != 1 || pending[0].ID != claimID || pending[0].BondCount != 2 {
		t.Fatalf("pending %+v, want claim %s x2", pending, claimID)
	}
	if err := c.State().CheckSupply(); err != nil {
		t.Fatal(err)
	}

	// Redeem by a non-operator is rejected; by the operator settles;
	// a second redeem (double-mint) is rejected forever.
	badRedeem := sign(t, alice, BridgeRedeemTx(alice.PublicHex(), claimID, 2))
	if _, err := c.AppendBlock(signer, []Tx{badRedeem}, genesisTs+4); err == nil ||
		!strings.Contains(err.Error(), "want bridge operator") {
		t.Fatalf("non-operator redeem: err=%v", err)
	}
	appendOK(t, c, signer, genesisTs+5,
		sign(t, operator, BridgeRedeemTx(operator.PublicHex(), claimID, 0)))
	if rec, ok := c.Withdrawal(claimID); !ok || !rec.Redeemed {
		t.Fatalf("claim after redeem %+v ok=%v", rec, ok)
	}
	if pending := c.PendingWithdrawals("alice"); len(pending) != 0 {
		t.Fatalf("pending after redeem %+v", pending)
	}
	again := sign(t, operator, BridgeRedeemTx(operator.PublicHex(), claimID, 1))
	if _, err := c.AppendBlock(signer, []Tx{again}, genesisTs+6); err == nil ||
		!strings.Contains(err.Error(), "already redeemed") {
		t.Fatalf("double redeem: err=%v", err)
	}
	unknown := sign(t, operator, BridgeRedeemTx(operator.PublicHex(), depositID2, 1))
	if _, err := c.AppendBlock(signer, []Tx{unknown}, genesisTs+7); err == nil ||
		!strings.Contains(err.Error(), "unknown withdrawal claim") {
		t.Fatalf("unknown claim redeem: err=%v", err)
	}
	if err := c.State().CheckSupply(); err != nil {
		t.Fatal(err)
	}
}

func TestBridgeRejections(t *testing.T) {
	c, signer, operator, alice := bridgeChain(t)
	ts := genesisTs
	next := func() int64 { ts++; return ts }
	reject := func(name string, tx Tx, want string) {
		t.Helper()
		if _, err := c.AppendBlock(signer, []Tx{tx}, next()); err == nil ||
			!strings.Contains(err.Error(), want) {
			t.Fatalf("%s: err=%v, want containing %q", name, err, want)
		}
	}

	// No countersignature.
	noCounter := sign(t, alice, BridgeDepositTx(alice.PublicHex(), "alice", 1, depositID1, 0))
	reject("missing countersig", noCounter, "countersignature")
	// Countersigned by the wrong key (alice herself).
	wrongCounter := BridgeDepositTx(alice.PublicHex(), "alice", 1, depositID1, 0)
	if err := CountersignBridgeTx(alice, &wrongCounter); err != nil {
		t.Fatal(err)
	}
	reject("wrong countersigner", sign(t, alice, wrongCounter), "countersignature")
	// Countersignature transplanted onto a bigger deposit.
	big := BridgeDepositTx(alice.PublicHex(), "alice", 50, depositID1, 0)
	small := BridgeDepositTx(alice.PublicHex(), "alice", 1, depositID1, 0)
	if err := CountersignBridgeTx(operator, &small); err != nil {
		t.Fatal(err)
	}
	big.OperatorSignature = small.OperatorSignature
	reject("transplanted countersig", sign(t, alice, big), "countersignature")
	// Insufficient reserve (61 bonds > 60 reserve).
	reject("insufficient reserve", depositTx(t, alice, operator, 61, depositID1, 0), "insufficient bridge reserve")
	// Amount not exactly count*1000.
	mismatch := BridgeDepositTx(alice.PublicHex(), "alice", 1, depositID1, 0)
	mismatch.AmountMilli = 1500
	if err := CountersignBridgeTx(operator, &mismatch); err != nil {
		t.Fatal(err)
	}
	reject("amount mismatch", sign(t, alice, mismatch), "want bondCount")
	// Operator depositing to itself.
	selfDep := BridgeDepositTx(operator.PublicHex(), "alice", 1, depositID1, 0)
	if err := CountersignBridgeTx(operator, &selfDep); err != nil {
		t.Fatal(err)
	}
	reject("operator self-deposit", sign(t, operator, selfDep), "cannot")
	// Unnormalized account.
	unnorm := BridgeDepositTx(alice.PublicHex(), "Alice Smith", 1, depositID1, 0)
	if err := CountersignBridgeTx(operator, &unnorm); err != nil {
		t.Fatal(err)
	}
	reject("unnormalized account", sign(t, alice, unnorm), "not a normalized username")
	// Withdraw more than balance (alice has 0).
	reject("withdraw over balance", withdrawTx(t, alice, operator, 1, 0), "insufficient balance to withdraw")
	// Bridge fields smuggled on a transfer.
	smuggle := TransferTx(signer.PublicHex(), alice.PublicHex(), 1, 0)
	smuggle.BondCount = 1
	reject("bridge fields on transfer", sign(t, signer, smuggle), "must not set anchor/proof/bridge fields")

	// Nothing landed: balances and nonces untouched.
	if got := c.Balance(alice.PublicHex()); got != 0 {
		t.Fatalf("alice balance %d after rejections, want 0", got)
	}
	if got := c.BridgeReserveMilli(); got != 60_000 {
		t.Fatalf("reserve %d after rejections, want 60000", got)
	}
	if err := c.State().CheckSupply(); err != nil {
		t.Fatal(err)
	}
}

// Default operator: a genesis with no bridgeOperator param takes
// the genesis signer as operator (Phase 1-3 geneses keep working).
func TestBridgeOperatorDefaultsToGenesisSigner(t *testing.T) {
	c, faucet, alice := testChain(t)
	if c.BridgeOperator() != faucet.PublicHex() {
		t.Fatalf("operator %s, want genesis signer %s", c.BridgeOperator(), faucet.PublicHex())
	}
	appendOK(t, c, faucet, genesisTs+1, depositTx(t, alice, faucet, 2, depositID1, 0))
	if got := c.Balance(alice.PublicHex()); got != 2000 {
		t.Fatalf("alice balance %d, want 2000", got)
	}
}

type fakeInventory struct {
	bonds int
	slots int // free slots
}

func (f *fakeInventory) BondCount() int     { return f.bonds }
func (f *fakeInventory) FreeBondSlots() int { return f.slots }
func (f *fakeInventory) RemoveBonds(n int) bool {
	if f.bonds < n {
		return false
	}
	f.bonds -= n
	f.slots += n
	return true
}
func (f *fakeInventory) AddBonds(n int) bool {
	if f.slots < n {
		return false
	}
	f.bonds += n
	f.slots -= n
	return true
}

func TestBridgeServiceEndToEnd(t *testing.T) {
	dir := t.TempDir()
	operator := mustIdentity(t)
	params := DefaultParams()
	params.SupplyMilli = 100 * MilliPerBond
	genesis, err := NewGenesis(params, map[string]uint64{
		operator.PublicHex(): params.SupplyMilli,
	}, genesisTs, operator)
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewChain(genesis)
	if err != nil {
		t.Fatal(err)
	}
	node, err := NewNode(NodeConfig{Identity: operator, Chain: c, Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	svc := &BridgeService{
		Node: node, Operator: operator,
		Accounts: &FileBridgeAccounts{Dir: filepath.Join(dir, "bridge-accounts")},
		Ledger:   &FileClaimLedger{Path: filepath.Join(dir, "minted-claims.log")},
		Produce:  true,
	}
	inv := &fakeInventory{bonds: 5, slots: 10}

	// Deposit 3: items burn, milli credit, settled in one step.
	res, err := svc.Deposit("Alice", inv, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Included || res.BalanceMilli != 3000 || inv.bonds != 2 {
		t.Fatalf("deposit result %+v inv %+v", res, inv)
	}
	// Deposit more than held: refused, inventory untouched.
	if _, err := svc.Deposit("alice", inv, 3); err == nil {
		t.Fatal("over-deposit accepted")
	}
	if inv.bonds != 2 {
		t.Fatalf("inv bonds %d after refused deposit, want 2", inv.bonds)
	}

	// Withdraw 2 with no free slots: debit settles, mint waits.
	inv.slots = 0
	res, err = svc.Withdraw("alice", inv, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Included || res.Minted || res.BalanceMilli != 1000 || inv.bonds != 2 {
		t.Fatalf("withdraw result %+v inv %+v", res, inv)
	}
	// Free slots and claim: mints exactly once.
	inv.slots = 5
	minted, pending, err := svc.ClaimPending("alice", inv)
	if err != nil {
		t.Fatal(err)
	}
	if minted != 2 || pending != 0 || inv.bonds != 4 {
		t.Fatalf("claim minted=%d pending=%d inv=%+v", minted, pending, inv)
	}
	minted, pending, err = svc.ClaimPending("alice", inv)
	if err != nil || minted != 0 || pending != 0 || inv.bonds != 4 {
		t.Fatalf("second claim minted=%d pending=%d inv=%+v err=%v", minted, pending, inv, err)
	}
	// Withdraw more than balance: refused.
	if _, err := svc.Withdraw("alice", inv, 2); err == nil {
		t.Fatal("over-withdraw accepted")
	}
	if bal, err := svc.BalanceMilli("alice"); err != nil || bal != 1000 {
		t.Fatalf("balance %d err=%v, want 1000", bal, err)
	}
	// Conservation across the whole flow.
	snapshot, err := node.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if err := snapshot.State().CheckSupply(); err != nil {
		t.Fatal(err)
	}
}

// The claim ledger closes the mint/redeem crash window: a claim
// recorded as minted (items already given, redeem never landed) is
// not minted again by ClaimPending, only redeemed.
func TestBridgeClaimLedgerPreventsDoubleMint(t *testing.T) {
	dir := t.TempDir()
	operator := mustIdentity(t)
	params := DefaultParams()
	params.SupplyMilli = 100 * MilliPerBond
	genesis, err := NewGenesis(params, map[string]uint64{
		operator.PublicHex(): params.SupplyMilli,
	}, genesisTs, operator)
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewChain(genesis)
	if err != nil {
		t.Fatal(err)
	}
	node, err := NewNode(NodeConfig{Identity: operator, Chain: c, Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	ledgerPath := filepath.Join(dir, "minted-claims.log")
	svc := &BridgeService{
		Node: node, Operator: operator,
		Accounts: &FileBridgeAccounts{Dir: filepath.Join(dir, "bridge-accounts")},
		Ledger:   &FileClaimLedger{Path: ledgerPath},
		Produce:  true,
	}
	inv := &fakeInventory{bonds: 1, slots: 10}
	if _, err := svc.Deposit("bob", inv, 1); err != nil {
		t.Fatal(err)
	}
	// Withdraw with a full inventory so the claim pends unminted,
	// then simulate the crash window: a previous process minted
	// the item and ledgered it, but died before redeem landed.
	inv.slots = 0
	res, err := svc.Withdraw("bob", inv, 1)
	if err != nil {
		t.Fatal(err)
	}
	if res.Minted {
		t.Fatal("minted into a full inventory")
	}
	if err := svc.Ledger.MarkMinted(res.ClaimID); err != nil {
		t.Fatal(err)
	}
	inv.bonds++ // the item the crashed process minted
	inv.slots = 5
	// Fresh service + ledger over the same files (restart).
	svc2 := &BridgeService{
		Node: node, Operator: operator,
		Accounts: &FileBridgeAccounts{Dir: filepath.Join(dir, "bridge-accounts")},
		Ledger:   &FileClaimLedger{Path: ledgerPath},
		Produce:  true,
	}
	minted, pending, err := svc2.ClaimPending("bob", inv)
	if err != nil {
		t.Fatal(err)
	}
	if minted != 0 || inv.bonds != 1 {
		t.Fatalf("double mint after restart: minted=%d inv=%+v", minted, inv)
	}
	if pending != 0 {
		t.Fatalf("claim still pending after redeem resubmit: %d", pending)
	}
	if rec, ok := node.Withdrawal(res.ClaimID); !ok || !rec.Redeemed {
		t.Fatalf("claim %+v ok=%v, want redeemed", rec, ok)
	}
}

// Mempool refuses bridge txs without a valid operator
// countersignature, so junk never waits for inclusion.
func TestBridgeMempoolRejectsBadCountersig(t *testing.T) {
	c, signer, operator, alice := bridgeChain(t)
	node, err := NewNode(NodeConfig{Identity: signer, Chain: c})
	if err != nil {
		t.Fatal(err)
	}
	bad := sign(t, alice, BridgeDepositTx(alice.PublicHex(), "alice", 1, depositID1, 0))
	if _, err := node.AddTx(bad); err == nil {
		t.Fatal("mempool accepted deposit without countersignature")
	}
	good := depositTx(t, alice, operator, 1, depositID1, 0)
	if _, err := node.AddTx(good); err != nil {
		t.Fatalf("mempool refused valid deposit: %v", err)
	}
}

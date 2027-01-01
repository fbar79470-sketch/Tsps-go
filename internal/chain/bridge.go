package chain

// Phase 4 bond bridge: the seam between in-game bond items and
// on-chain milli-bonds. See docs/BLOCKCHAIN.md (operator guide and
// trust limits) for the full picture; the short version:
//
//   - Deposit: bond items are burned in game, milli-bonds move from
//     the bridge reserve (the bridge operator's balance — a genesis
//     allocation the operator funds; there is no mint after genesis)
//     to the player's chain account. One whole bond item is exactly
//     MilliPerBond milli-bonds.
//   - Withdraw: whole bonds debit back to the reserve and record a
//     withdrawal claim; the game side mints the items against the
//     claim and an operator-signed redeem tx marks it consumed, so
//     a claim mints at most once.
//   - Both directions require the bridge operator's countersignature
//     (Params.BridgeOperator, default the genesis signer). The chain
//     cannot see the game: the countersignature IS the attestation
//     that items were burned / will be minted. A compromised or
//     dishonest operator can credit itself deposits against the
//     reserve or refuse withdrawals — the bridge is exactly as
//     trustworthy as the operator key. That is inherent to bridging
//     a game item the chain cannot observe; the design goal is that
//     everyone else's balances and the supply stay conserved and
//     auditable regardless.
//   - Player chain accounts in the server wiring are custodial
//     per-username keys the world holds (FileBridgeAccounts): the
//     game client has no signing key, so deposit/withdraw txs are
//     signed by a server-held key for the username. Balances are
//     therefore claims the operator can technically move; treat the
//     chain dir like save data, because it is.

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"osrs-go-server/internal/p2psaves"
	"osrs-go-server/internal/persist"
)

// In-game bond item ids (Bonds plugin, internal/content/smallbatch
// batch194.go). Only the tradeable form bridges: the untradeable
// form must be converted in game first (the existing conversion
// fee applies), so the bridge never creates a back door around it.
const (
	TradeableBondItemID   = 13190
	UntradeableBondItemID = 13192
)

// BridgeDeposit is the state record of one credited deposit, keyed
// by its anti-replay deposit id.
type BridgeDeposit struct {
	ID             string `json:"id"`      // deposit id (tx BridgeID)
	Account        string `json:"account"` // normalized username
	From           string `json:"from"`    // credited chain account
	BondCount      uint64 `json:"bondCount"`
	AmountMilli    uint64 `json:"amountMilli"`
	IncludedHeight uint64 `json:"includedHeight"`
}

// BridgeWithdrawal is one withdrawal claim, keyed by claim id (the
// withdraw tx hash). Redeemed claims stay in state forever: that
// record is what makes double-minting impossible.
type BridgeWithdrawal struct {
	ID             string `json:"id"`      // claim id (withdraw tx hash)
	Account        string `json:"account"` // normalized username to mint for
	From           string `json:"from"`    // debited chain account
	BondCount      uint64 `json:"bondCount"`
	AmountMilli    uint64 `json:"amountMilli"`
	IncludedHeight uint64 `json:"includedHeight"`
	Redeemed       bool   `json:"redeemed,omitempty"`
	RedeemedHeight uint64 `json:"redeemedHeight,omitempty"`
}

// checkBridgeAmount validates the shared deposit/withdraw shape:
// normalized account, positive whole bond count, amount exactly
// count*MilliPerBond, operator countersignature, and From is not
// the operator itself (a self-deposit would move reserve to itself
// while recording a burn that never happened; a self-withdraw would
// mint items against the operator's own reserve).
func (s *State) checkBridgeAmount(tx *Tx) error {
	if tx.Account == "" || persist.NormalizeUsername(tx.Account) != tx.Account {
		return fmt.Errorf("bridge account %q is not a normalized username", tx.Account)
	}
	if tx.BondCount == 0 {
		return fmt.Errorf("bridge bondCount must be positive")
	}
	if tx.BondCount > s.params.SupplyMilli/MilliPerBond {
		return fmt.Errorf("bridge bondCount %d exceeds total supply in whole bonds", tx.BondCount)
	}
	if want := tx.BondCount * MilliPerBond; tx.AmountMilli != want {
		return fmt.Errorf("bridge amount %d, want bondCount*%d = %d", tx.AmountMilli, MilliPerBond, want)
	}
	operator := s.BridgeOperator()
	if tx.From == operator {
		return fmt.Errorf("bridge operator cannot %s to itself", tx.Kind)
	}
	return tx.VerifyOperatorSignature(operator)
}

// applyBridgeDeposit credits From from the reserve. The deposit id
// is single-use ever: replaying a countersigned deposit (even in a
// later block, even after a reorg that kept it) is rejected.
func (s *State) applyBridgeDeposit(tx *Tx, height uint64) error {
	if err := s.checkBridgeAmount(tx); err != nil {
		return err
	}
	if !validHashHex(tx.BridgeID) {
		return fmt.Errorf("bridge deposit id %q is not a hex hash", tx.BridgeID)
	}
	if _, exists := s.Deposits[tx.BridgeID]; exists {
		return fmt.Errorf("duplicate bridge deposit id %s (already credited)", tx.BridgeID)
	}
	operator := s.BridgeOperator()
	if s.Balances[operator] < tx.AmountMilli {
		return fmt.Errorf("insufficient bridge reserve: operator %s has %d milli, deposit needs %d (fund the reserve)",
			operator, s.Balances[operator], tx.AmountMilli)
	}
	if s.Deposits == nil {
		s.Deposits = map[string]*BridgeDeposit{}
	}
	s.Balances[operator] -= tx.AmountMilli
	s.Balances[tx.From] += tx.AmountMilli
	s.Deposits[tx.BridgeID] = &BridgeDeposit{
		ID: tx.BridgeID, Account: tx.Account, From: tx.From,
		BondCount: tx.BondCount, AmountMilli: tx.AmountMilli,
		IncludedHeight: height,
	}
	return nil
}

// applyBridgeWithdraw debits From back to the reserve and records
// the pending claim. Whole bonds only (BondCount), so fractional
// milli-bond balances (anchor fees etc.) stay on chain.
func (s *State) applyBridgeWithdraw(tx *Tx, height uint64) error {
	if tx.BridgeID != "" {
		return fmt.Errorf("bridge-withdraw must not set bridgeId (the claim id is the tx hash)")
	}
	if err := s.checkBridgeAmount(tx); err != nil {
		return err
	}
	if s.Balances[tx.From] < tx.AmountMilli {
		return fmt.Errorf("insufficient balance to withdraw: %s has %d milli, withdraws %d",
			tx.From, s.Balances[tx.From], tx.AmountMilli)
	}
	claimID, err := WithdrawalClaimID(*tx)
	if err != nil {
		return err
	}
	if _, exists := s.Withdrawals[claimID]; exists {
		return fmt.Errorf("duplicate withdrawal claim %s", claimID)
	}
	if s.Withdrawals == nil {
		s.Withdrawals = map[string]*BridgeWithdrawal{}
	}
	s.Balances[tx.From] -= tx.AmountMilli
	s.Balances[s.BridgeOperator()] += tx.AmountMilli
	s.Withdrawals[claimID] = &BridgeWithdrawal{
		ID: claimID, Account: tx.Account, From: tx.From,
		BondCount: tx.BondCount, AmountMilli: tx.AmountMilli,
		IncludedHeight: height,
	}
	return nil
}

// applyBridgeRedeem marks a claim minted. Only the operator may
// redeem, and only once: this is the double-mint guard.
func (s *State) applyBridgeRedeem(tx *Tx, height uint64) error {
	if tx.From != s.BridgeOperator() {
		return fmt.Errorf("bridge-redeem from %s, want bridge operator %s", tx.From, s.BridgeOperator())
	}
	if !validHashHex(tx.BridgeID) {
		return fmt.Errorf("bridge-redeem claim id %q is not a hex hash", tx.BridgeID)
	}
	withdrawal, ok := s.Withdrawals[tx.BridgeID]
	if !ok {
		return fmt.Errorf("bridge-redeem for unknown withdrawal claim %s", tx.BridgeID)
	}
	if withdrawal.Redeemed {
		return fmt.Errorf("withdrawal claim %s already redeemed at height %d", tx.BridgeID, withdrawal.RedeemedHeight)
	}
	withdrawal.Redeemed = true
	withdrawal.RedeemedHeight = height
	return nil
}

// --- game-side bridge service -------------------------------------

// BondInventory is the game-side item seam the bridge needs: count,
// burn and mint tradeable bond items (TradeableBondItemID) in one
// player's carried inventory. Bank/pouch are deliberately not
// bridged (documented gap): the player moves bonds to inventory
// first, which keeps the burn/mint atomic with one container.
type BondInventory interface {
	// BondCount is tradeable bonds currently held.
	BondCount() int
	// RemoveBonds burns n bonds; false (no change) if fewer held.
	RemoveBonds(n int) bool
	// FreeBondSlots is how many more bond items fit right now.
	FreeBondSlots() int
	// AddBonds mints n bonds; false if they do not fit.
	AddBonds(n int) bool
}

// BridgeAccountStore resolves a username to its chain identity.
// The server implementation is custodial (FileBridgeAccounts);
// a future player-held-key scheme implements the same interface
// with a signing round-trip instead of a stored key.
type BridgeAccountStore interface {
	IdentityFor(username string) (*p2psaves.Identity, error)
}

// FileBridgeAccounts stores one custodial Ed25519 key per normalized
// username under Dir (0700, key files 0600 via
// p2psaves.LoadOrCreateIdentity), created on first use. Whoever
// reads Dir can sign for every bridged player: guard it like the
// operator key.
type FileBridgeAccounts struct {
	Dir string

	mu    sync.Mutex
	cache map[string]*p2psaves.Identity
}

// IdentityFor returns (creating if needed) the custodial identity
// for username.
func (f *FileBridgeAccounts) IdentityFor(username string) (*p2psaves.Identity, error) {
	account := persist.NormalizeUsername(username)
	f.mu.Lock()
	defer f.mu.Unlock()
	if id, ok := f.cache[account]; ok {
		return id, nil
	}
	if err := os.MkdirAll(f.Dir, 0o700); err != nil {
		return nil, fmt.Errorf("chain: bridge accounts dir: %w", err)
	}
	// NormalizeUsername output is [a-z0-9_] only, safe as a filename.
	id, err := p2psaves.LoadOrCreateIdentity(filepath.Join(f.Dir, account+".key"))
	if err != nil {
		return nil, err
	}
	if f.cache == nil {
		f.cache = map[string]*p2psaves.Identity{}
	}
	f.cache[account] = id
	return id, nil
}

// ClaimLedger is the write-ahead record of claims already minted in
// game. It closes the crash window between minting items and the
// redeem tx landing: a claim recorded here is never minted again,
// only its redeem is resubmitted.
type ClaimLedger interface {
	Minted(claimID string) bool
	MarkMinted(claimID string) error
	UnmarkMinted(claimID string) error
}

// FileClaimLedger is an append-only claim log (one claim id per
// line, "void <id>" undoes a mark whose mint then failed). Marks
// are fsynced before the mint they guard.
type FileClaimLedger struct {
	Path string

	mu     sync.Mutex
	loaded bool
	minted map[string]bool
}

func (l *FileClaimLedger) loadLocked() error {
	if l.loaded {
		return nil
	}
	l.minted = map[string]bool{}
	data, err := os.ReadFile(l.Path)
	if err != nil {
		if os.IsNotExist(err) {
			l.loaded = true
			return nil
		}
		return fmt.Errorf("chain: reading claim ledger: %w", err)
	}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		switch {
		case line == "":
		case strings.HasPrefix(line, "void "):
			delete(l.minted, strings.TrimSpace(line[len("void "):]))
		default:
			l.minted[line] = true
		}
	}
	l.loaded = true
	return nil
}

func (l *FileClaimLedger) appendLocked(line string) error {
	if err := os.MkdirAll(filepath.Dir(l.Path), 0o700); err != nil {
		return fmt.Errorf("chain: claim ledger dir: %w", err)
	}
	file, err := os.OpenFile(l.Path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("chain: claim ledger: %w", err)
	}
	defer file.Close()
	if _, err := file.WriteString(line + "\n"); err != nil {
		return fmt.Errorf("chain: claim ledger write: %w", err)
	}
	return file.Sync()
}

// Minted reports whether claimID was already minted in game.
func (l *FileClaimLedger) Minted(claimID string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.loadLocked(); err != nil {
		// Fail closed: an unreadable ledger must not double-mint.
		return true
	}
	return l.minted[claimID]
}

// MarkMinted records claimID as minted (fsync) before items move.
func (l *FileClaimLedger) MarkMinted(claimID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.loadLocked(); err != nil {
		return err
	}
	if l.minted[claimID] {
		return nil
	}
	if err := l.appendLocked(claimID); err != nil {
		return err
	}
	l.minted[claimID] = true
	return nil
}

// UnmarkMinted voids a mark whose mint then failed.
func (l *FileClaimLedger) UnmarkMinted(claimID string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.loadLocked(); err != nil {
		return err
	}
	if !l.minted[claimID] {
		return nil
	}
	if err := l.appendLocked("void " + claimID); err != nil {
		return err
	}
	delete(l.minted, claimID)
	return nil
}

// BridgeService drives deposit/withdraw/claim for one world: it
// holds the operator identity (must be the chain's effective bridge
// operator), resolves custodial player accounts, submits txs to the
// node mempool (gossip best-effort) and, when Produce is set,
// immediately tries to produce a block so the operation settles in
// one step. Produce only lands if this node is proposer-eligible
// (staked, or genesis signer while no stake exists); otherwise the
// tx stays pending in the mempool for whoever produces next —
// deposits have already burned the items at that point (the
// countersignature is a commitment), withdrawals mint only once
// included. Operations are serialized: bridge nonces never race.
type BridgeService struct {
	Node     *Node
	Operator *p2psaves.Identity
	Accounts BridgeAccountStore
	Ledger   ClaimLedger // nil: in-memory only (tests); server sets a file
	Produce  bool

	mu          sync.Mutex
	mintedLocal map[string]bool
}

// BridgeResult reports one bridge operation.
type BridgeResult struct {
	TxHash       string
	ClaimID      string // withdraw only
	BondCount    uint64
	Included     bool   // tx is in a block (settled), not just mempooled
	Minted       bool   // withdraw only: items minted against the claim
	BalanceMilli uint64 // player's chain balance after the operation
}

func (b *BridgeService) checkOperator() error {
	if b.Node == nil || b.Operator == nil || b.Accounts == nil {
		return fmt.Errorf("chain: bridge service needs node, operator and accounts")
	}
	if want := b.Node.BridgeOperator(); b.Operator.PublicHex() != want {
		return fmt.Errorf("chain: bridge operator key %s is not this chain's operator %s",
			b.Operator.PublicHex(), want)
	}
	return nil
}

func (b *BridgeService) minted(claimID string) bool {
	if b.Ledger != nil {
		return b.Ledger.Minted(claimID)
	}
	return b.mintedLocal[claimID]
}

func (b *BridgeService) markMinted(claimID string) error {
	if b.Ledger != nil {
		return b.Ledger.MarkMinted(claimID)
	}
	if b.mintedLocal == nil {
		b.mintedLocal = map[string]bool{}
	}
	b.mintedLocal[claimID] = true
	return nil
}

func (b *BridgeService) unmarkMinted(claimID string) error {
	if b.Ledger != nil {
		return b.Ledger.UnmarkMinted(claimID)
	}
	delete(b.mintedLocal, claimID)
	return nil
}

// AccountPubkey returns the chain account for username (creating
// the custodial key on first use).
func (b *BridgeService) AccountPubkey(username string) (string, error) {
	id, err := b.Accounts.IdentityFor(username)
	if err != nil {
		return "", err
	}
	return id.PublicHex(), nil
}

// BalanceMilli returns username's chain balance in milli-bonds.
func (b *BridgeService) BalanceMilli(username string) (uint64, error) {
	pub, err := b.AccountPubkey(username)
	if err != nil {
		return 0, err
	}
	return b.Node.Balance(pub), nil
}

// ReserveMilli returns the bridge reserve (operator balance).
func (b *BridgeService) ReserveMilli() uint64 { return b.Node.BridgeReserveMilli() }

func newDepositID() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("chain: deposit id: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

// submit mempools a signed tx, gossips it best-effort, and tries to
// produce a block when configured. A produce failure (not eligible,
// another tx invalid) is not an error: the tx is pending.
func (b *BridgeService) submit(tx Tx) error {
	if _, err := b.Node.AddTx(tx); err != nil {
		return err
	}
	_ = b.Node.GossipTx(tx)
	if b.Produce {
		if block, err := b.Node.ProduceBlock(0); err == nil {
			_ = block // inclusion is read back from state by callers
		}
	}
	return nil
}

// Deposit burns count tradeable bond items from inv and credits
// count*1000 milli-bonds from the reserve to username's chain
// account. Items burn before the countersigned tx is submitted; if
// submission itself fails the items are refunded, but once the tx
// is mempooled the burn stands even if inclusion waits for a later
// block (Included=false then, credit lands with the block).
func (b *BridgeService) Deposit(username string, inv BondInventory, count uint64) (BridgeResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.checkOperator(); err != nil {
		return BridgeResult{}, err
	}
	if count == 0 || count > 1_000_000 {
		return BridgeResult{}, fmt.Errorf("chain: deposit count %d out of range", count)
	}
	account := persist.NormalizeUsername(username)
	user, err := b.Accounts.IdentityFor(account)
	if err != nil {
		return BridgeResult{}, err
	}
	if user.PublicHex() == b.Operator.PublicHex() {
		return BridgeResult{}, fmt.Errorf("chain: bridge operator account cannot deposit")
	}
	if inv.BondCount() < int(count) {
		return BridgeResult{}, fmt.Errorf("chain: %s holds %d tradeable bonds in inventory, deposit of %d refused",
			account, inv.BondCount(), count)
	}
	if reserve := b.Node.BridgeReserveMilli(); reserve < count*MilliPerBond {
		return BridgeResult{}, fmt.Errorf("chain: bridge reserve %d milli cannot cover deposit of %d bonds (operator must fund the reserve)",
			reserve, count)
	}
	depositID, err := newDepositID()
	if err != nil {
		return BridgeResult{}, err
	}
	tx := BridgeDepositTx(user.PublicHex(), account, count, depositID,
		b.Node.NextNonce(user.PublicHex()))
	if err := CountersignBridgeTx(b.Operator, &tx); err != nil {
		return BridgeResult{}, err
	}
	if err := SignTx(user, &tx); err != nil {
		return BridgeResult{}, err
	}
	if !inv.RemoveBonds(int(count)) {
		return BridgeResult{}, fmt.Errorf("chain: could not burn %d bonds from %s inventory", count, account)
	}
	if err := b.submit(tx); err != nil {
		// Never countersigned into the mempool: refund the burn.
		// The freed slots guarantee room; a failed refund is
		// reported, not hidden.
		if !inv.AddBonds(int(count)) {
			return BridgeResult{}, fmt.Errorf("chain: deposit submit failed (%v) and refunding %d bonds failed too", err, count)
		}
		return BridgeResult{}, err
	}
	hash, err := tx.Hash()
	if err != nil {
		return BridgeResult{}, err
	}
	_, included := b.Node.Deposit(depositID)
	return BridgeResult{
		TxHash: hash, BondCount: count, Included: included,
		BalanceMilli: b.Node.Balance(user.PublicHex()),
	}, nil
}

// Withdraw debits count whole bonds from username's chain account
// to the reserve and, once the withdraw is included, mints count
// bond items into inv and redeems the claim. If inclusion waits
// (Included=false) or the items do not fit (Minted=false), the
// claim stays pending for ClaimPending — the debit is not lost.
func (b *BridgeService) Withdraw(username string, inv BondInventory, count uint64) (BridgeResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.checkOperator(); err != nil {
		return BridgeResult{}, err
	}
	if count == 0 || count > 1_000_000 {
		return BridgeResult{}, fmt.Errorf("chain: withdraw count %d out of range", count)
	}
	account := persist.NormalizeUsername(username)
	user, err := b.Accounts.IdentityFor(account)
	if err != nil {
		return BridgeResult{}, err
	}
	if user.PublicHex() == b.Operator.PublicHex() {
		return BridgeResult{}, fmt.Errorf("chain: bridge operator account cannot withdraw")
	}
	if balance := b.Node.Balance(user.PublicHex()); balance < count*MilliPerBond {
		return BridgeResult{}, fmt.Errorf("chain: %s chain balance %d milli cannot cover withdraw of %d bonds",
			account, balance, count)
	}
	tx := BridgeWithdrawTx(user.PublicHex(), account, count,
		b.Node.NextNonce(user.PublicHex()))
	if err := CountersignBridgeTx(b.Operator, &tx); err != nil {
		return BridgeResult{}, err
	}
	if err := SignTx(user, &tx); err != nil {
		return BridgeResult{}, err
	}
	claimID, err := WithdrawalClaimID(tx)
	if err != nil {
		return BridgeResult{}, err
	}
	if err := b.submit(tx); err != nil {
		return BridgeResult{}, err
	}
	result := BridgeResult{
		TxHash: claimID, ClaimID: claimID, BondCount: count,
		BalanceMilli: b.Node.Balance(user.PublicHex()),
	}
	claim, included := b.Node.Withdrawal(claimID)
	result.Included = included
	if included {
		minted, err := b.mintClaimLocked(claim, inv)
		if err != nil {
			return result, err
		}
		result.Minted = minted
	}
	return result, nil
}

// ClaimPending mints items for every pending withdrawal claim of
// username that fits in inv, redeeming each. Returns bonds minted
// and claims still pending (did not fit, or redeem not yet
// included — those are already minted and only resubmit redeem).
func (b *BridgeService) ClaimPending(username string, inv BondInventory) (mintedBonds int, pendingClaims int, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.checkOperator(); err != nil {
		return 0, 0, err
	}
	account := persist.NormalizeUsername(username)
	user, err := b.Accounts.IdentityFor(account)
	if err != nil {
		return 0, 0, err
	}
	for _, claim := range b.Node.PendingWithdrawals(account) {
		if claim.From != user.PublicHex() {
			continue // another account's claim naming this username
		}
		wasMinted := b.minted(claim.ID)
		minted, err := b.mintClaimLocked(claim, inv)
		if err != nil {
			return mintedBonds, pendingClaims, err
		}
		if minted && !wasMinted {
			mintedBonds += int(claim.BondCount)
		}
		if current, ok := b.Node.Withdrawal(claim.ID); ok && !current.Redeemed {
			pendingClaims++
		}
	}
	return mintedBonds, pendingClaims, nil
}

// mintClaimLocked mints one claim's items (unless the ledger says
// they already minted) and submits the redeem tx. Caller holds b.mu.
// Returns false without error when the items do not fit yet.
func (b *BridgeService) mintClaimLocked(claim BridgeWithdrawal, inv BondInventory) (bool, error) {
	if claim.Redeemed {
		return true, nil
	}
	if !b.minted(claim.ID) {
		if inv.FreeBondSlots() < int(claim.BondCount) {
			return false, nil
		}
		if err := b.markMinted(claim.ID); err != nil {
			return false, err
		}
		if !inv.AddBonds(int(claim.BondCount)) {
			_ = b.unmarkMinted(claim.ID)
			return false, fmt.Errorf("chain: minting %d bonds for claim %s failed", claim.BondCount, claim.ID)
		}
	}
	// Redeem (or resubmit it): operator-signed, zero amount. If a
	// redeem is already mempooled the duplicate nonce is refused
	// by the mempool; that is fine, inclusion settles it.
	tx := BridgeRedeemTx(b.Operator.PublicHex(), claim.ID,
		b.Node.NextNonce(b.Operator.PublicHex()))
	if err := SignTx(b.Operator, &tx); err != nil {
		return true, err
	}
	if err := b.submit(tx); err != nil {
		// Items are minted and ledgered; redeem resubmits on the
		// next ClaimPending. Surface it so operators see a stuck
		// redeem instead of a silent pending claim.
		return true, fmt.Errorf("chain: redeem for claim %s not submitted: %w", claim.ID, err)
	}
	return true, nil
}

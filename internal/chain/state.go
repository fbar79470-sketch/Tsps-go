package chain

import (
	"encoding/json"
	"fmt"
	"math/bits"
	"sort"

	"osrs-go-server/internal/persist"
)

// State is the chain state after genesis plus some prefix of blocks:
// milli-bond balances, stakes, unbonding entries (Phase 5),
// per-account next nonces, anchor records with their escrowed fees
// and challenge bonds, bridge deposit/withdrawal records
// (Phase 4), and the burned total. Supply conservation —
// balances + stakes + unbonding + escrow + burned == genesis
// supply — is checked after every block.

// UnbondingEntry is stake on its way back to balance (Phase 5):
// unstake moves milli here, released to the owner's balance when a
// block at or after ReleaseHeight is applied (before that block's
// txs). Unbonding is slashable (after stake) so exiting cannot
// dodge a challenge settlement.
type UnbondingEntry struct {
	Pubkey        string `json:"pubkey"`
	AmountMilli   uint64 `json:"amountMilli"`
	ReleaseHeight uint64 `json:"releaseHeight"`
}

// MaxTimestampDriftMs bounds how far a block timestamp may jump
// ahead of its parent: 2 hours. Relative only (parent timestamp),
// never wall clock, so replay is deterministic. A chain idle
// longer than that catches up at 2h of claimed time per block;
// Node.ProduceBlock clamps its auto timestamp to the bound.
const MaxTimestampDriftMs = 2 * 60 * 60 * 1000

// A State is bound to its genesis: params, genesis signer and the
// head it has applied up to are carried internally so ApplyBlock
// can validate height, prev-hash, timestamp order and proposer
// eligibility without a separate Chain.
type State struct {
	Balances map[string]uint64 `json:"balances"`
	Stakes   map[string]uint64 `json:"stakes"`
	// UnbondingEntries in unstake order (deterministic by replay).
	UnbondingEntries []UnbondingEntry   `json:"unbonding,omitempty"`
	Nonces           map[string]uint64  `json:"nonces"`  // next expected nonce per account
	Anchors          map[string]*Anchor `json:"anchors"` // anchor ID -> record
	EscrowMilli      uint64             `json:"escrowMilli"`
	BurnedMilli      uint64             `json:"burnedMilli"`
	// Deposits/Withdrawals are the Phase 4 bridge records, keyed by
	// deposit id / withdrawal claim id. They carry no balance of
	// their own (deposit/withdraw move milli-bonds between the
	// operator reserve balance and the player balance), so supply
	// conservation is unchanged; they exist for anti-replay
	// (a deposit id credits once, a claim mints once).
	Deposits    map[string]*BridgeDeposit    `json:"deposits"`
	Withdrawals map[string]*BridgeWithdrawal `json:"withdrawals"`

	params        Params
	genesisSigner string
	height        uint64
	headHash      string
	lastTimestamp int64
}

// NewState validates genesis and returns the state it allocates.
func NewState(genesis *Genesis) (*State, error) {
	if genesis == nil {
		return nil, fmt.Errorf("chain: nil genesis")
	}
	if err := genesis.Validate(); err != nil {
		return nil, err
	}
	headHash, err := genesis.Hash()
	if err != nil {
		return nil, err
	}
	s := &State{
		Balances:      make(map[string]uint64, len(genesis.Allocations)),
		Stakes:        map[string]uint64{},
		Nonces:        map[string]uint64{},
		Anchors:       map[string]*Anchor{},
		Deposits:      map[string]*BridgeDeposit{},
		Withdrawals:   map[string]*BridgeWithdrawal{},
		params:        genesis.Params,
		genesisSigner: genesis.Signer,
		headHash:      headHash,
		lastTimestamp: genesis.Timestamp,
	}
	for pub, amount := range genesis.Allocations {
		s.Balances[pub] = amount
	}
	return s, nil
}

// Clone returns a deep copy, including the internal head tracking.
func (s *State) Clone() *State {
	clone := *s
	clone.Balances = cloneMap(s.Balances)
	clone.UnbondingEntries = append([]UnbondingEntry(nil), s.UnbondingEntries...)
	clone.Stakes = cloneMap(s.Stakes)
	clone.Nonces = cloneMap(s.Nonces)
	clone.Anchors = make(map[string]*Anchor, len(s.Anchors))
	for id, anchor := range s.Anchors {
		copied := anchor.clone()
		clone.Anchors[id] = &copied
	}
	clone.Deposits = make(map[string]*BridgeDeposit, len(s.Deposits))
	for id, deposit := range s.Deposits {
		copied := *deposit
		clone.Deposits[id] = &copied
	}
	clone.Withdrawals = make(map[string]*BridgeWithdrawal, len(s.Withdrawals))
	for id, withdrawal := range s.Withdrawals {
		copied := *withdrawal
		clone.Withdrawals[id] = &copied
	}
	return &clone
}

func cloneMap(m map[string]uint64) map[string]uint64 {
	out := make(map[string]uint64, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// Params returns the genesis params this state is bound to.
func (s *State) Params() Params { return s.params }

// Height returns the height of the last applied block (0 at genesis).
func (s *State) Height() uint64 { return s.height }

// HeadHash returns the hash of the last applied block (the genesis
// hash at height 0).
func (s *State) HeadHash() string { return s.headHash }

// Balance returns pub's spendable milli-bonds.
func (s *State) Balance(pub string) uint64 { return s.Balances[pub] }

// Stake returns pub's staked milli-bonds.
func (s *State) Stake(pub string) uint64 { return s.Stakes[pub] }

// Nonce returns pub's next expected tx nonce.
func (s *State) Nonce(pub string) uint64 { return s.Nonces[pub] }

// Anchor returns a copy of the anchor record for id.
func (s *State) Anchor(id string) (Anchor, bool) {
	anchor, ok := s.Anchors[id]
	if !ok {
		return Anchor{}, false
	}
	return anchor.clone(), true
}

// AnchorsSorted returns copies of all anchor records, sorted by ID
// (the state-root order).
func (s *State) AnchorsSorted() []Anchor {
	ids := make([]string, 0, len(s.Anchors))
	for id := range s.Anchors {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]Anchor, 0, len(ids))
	for _, id := range ids {
		out = append(out, s.Anchors[id].clone())
	}
	return out
}

// OpenAnchors returns copies of the anchors still awaiting a proof
// or expiry, sorted by ID. This is the verifier's work list.
func (s *State) OpenAnchors() []Anchor {
	var out []Anchor
	for _, anchor := range s.AnchorsSorted() {
		if anchor.Status == AnchorOpen {
			out = append(out, anchor)
		}
	}
	return out
}

// BridgeOperator returns the effective bridge operator pubkey:
// Params.BridgeOperator, or the genesis signer when unset. The
// operator's balance is the bridge reserve.
func (s *State) BridgeOperator() string {
	if s.params.BridgeOperator != "" {
		return s.params.BridgeOperator
	}
	return s.genesisSigner
}

// BridgeReserveMilli returns the reserve available to cover
// deposits: the bridge operator's spendable balance.
func (s *State) BridgeReserveMilli() uint64 { return s.Balances[s.BridgeOperator()] }

// Deposit returns a copy of the bridge deposit record for id.
func (s *State) Deposit(id string) (BridgeDeposit, bool) {
	deposit, ok := s.Deposits[id]
	if !ok {
		return BridgeDeposit{}, false
	}
	return *deposit, true
}

// DepositsSorted returns copies of all deposit records, sorted by
// ID (the state-root order).
func (s *State) DepositsSorted() []BridgeDeposit {
	ids := make([]string, 0, len(s.Deposits))
	for id := range s.Deposits {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]BridgeDeposit, 0, len(ids))
	for _, id := range ids {
		out = append(out, *s.Deposits[id])
	}
	return out
}

// Withdrawal returns a copy of the withdrawal claim for id.
func (s *State) Withdrawal(id string) (BridgeWithdrawal, bool) {
	withdrawal, ok := s.Withdrawals[id]
	if !ok {
		return BridgeWithdrawal{}, false
	}
	return *withdrawal, true
}

// WithdrawalsSorted returns copies of all withdrawal claims, sorted
// by ID (the state-root order).
func (s *State) WithdrawalsSorted() []BridgeWithdrawal {
	ids := make([]string, 0, len(s.Withdrawals))
	for id := range s.Withdrawals {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]BridgeWithdrawal, 0, len(ids))
	for _, id := range ids {
		out = append(out, *s.Withdrawals[id])
	}
	return out
}

// PendingWithdrawals returns the unredeemed withdrawal claims for
// one in-game username (normalized), sorted by ID — the game side's
// mint work list for that player.
func (s *State) PendingWithdrawals(account string) []BridgeWithdrawal {
	var out []BridgeWithdrawal
	for _, withdrawal := range s.WithdrawalsSorted() {
		if withdrawal.Account == account && !withdrawal.Redeemed {
			out = append(out, withdrawal)
		}
	}
	return out
}

// TotalStaked returns the sum of all stakes.
func (s *State) TotalStaked() uint64 {
	var sum uint64
	for _, v := range s.Stakes {
		sum += v
	}
	return sum
}

// Unbonding returns pub's total milli currently unbonding.
func (s *State) Unbonding(pub string) uint64 {
	var sum uint64
	for _, e := range s.UnbondingEntries {
		if e.Pubkey == pub {
			sum += e.AmountMilli
		}
	}
	return sum
}

// TotalUnbonding returns the sum of all unbonding entries.
func (s *State) TotalUnbonding() uint64 {
	var sum uint64
	for _, e := range s.UnbondingEntries {
		sum += e.AmountMilli
	}
	return sum
}

// AnchorCounts returns anchor counts keyed by status string.
func (s *State) AnchorCounts() map[string]uint64 {
	out := map[string]uint64{}
	for _, anchor := range s.Anchors {
		out[string(anchor.Status)]++
	}
	return out
}

// CheckSupply verifies balances + stakes + unbonding + escrow +
// burned == supply, and that the escrow total equals the sum of
// per-anchor fee escrow plus challenge-bond escrow, with overflow
// treated as a violation rather than wrapping.
func (s *State) CheckSupply() error {
	var sum uint64
	add := func(v uint64) bool {
		var carry uint64
		sum, carry = bits.Add64(sum, v, 0)
		return carry == 0
	}
	for _, v := range s.Balances {
		if !add(v) {
			return fmt.Errorf("chain: supply accounting overflow")
		}
	}
	for _, v := range s.Stakes {
		if !add(v) {
			return fmt.Errorf("chain: supply accounting overflow")
		}
	}
	for _, e := range s.UnbondingEntries {
		if !add(e.AmountMilli) {
			return fmt.Errorf("chain: supply accounting overflow")
		}
	}
	var anchorEscrow uint64
	for _, anchor := range s.Anchors {
		var carry uint64
		anchorEscrow, carry = bits.Add64(anchorEscrow, anchor.EscrowMilli, 0)
		if carry != 0 {
			return fmt.Errorf("chain: supply accounting overflow")
		}
		anchorEscrow, carry = bits.Add64(anchorEscrow, anchor.ChallengeEscrowMilli, 0)
		if carry != 0 {
			return fmt.Errorf("chain: supply accounting overflow")
		}
	}
	if anchorEscrow != s.EscrowMilli {
		return fmt.Errorf("chain: escrow total %d != sum of anchor escrow %d", s.EscrowMilli, anchorEscrow)
	}
	if !add(s.EscrowMilli) || !add(s.BurnedMilli) {
		return fmt.Errorf("chain: supply accounting overflow")
	}
	if sum != s.params.SupplyMilli {
		return fmt.Errorf("chain: supply not conserved: balances+stakes+unbonding+escrow+burned=%d, supply=%d", sum, s.params.SupplyMilli)
	}
	return nil
}

// stateEntry is one account row in the canonical state encoding.
type stateEntry struct {
	Pubkey  string `json:"pubkey"`
	Balance uint64 `json:"balance"`
	Stake   uint64 `json:"stake"`
	Nonce   uint64 `json:"nonce"`
}

type stateEncoding struct {
	Entries     []stateEntry `json:"entries"`
	BurnedMilli uint64       `json:"burnedMilli"`
	// Anchors and escrow are omitempty so a state with no anchors
	// encodes — and roots — exactly as it did in Phase 1.
	Anchors     []Anchor `json:"anchors,omitempty"`
	EscrowMilli uint64   `json:"escrowMilli,omitempty"`
	// Bridge records are omitempty like anchors: a state with no
	// bridge activity roots exactly as it did before Phase 4.
	Deposits    []BridgeDeposit    `json:"deposits,omitempty"`
	Withdrawals []BridgeWithdrawal `json:"withdrawals,omitempty"`
	// Unbonding is omitempty: no unbonding, same root as before
	// Phase 5.
	Unbonding []UnbondingEntry `json:"unbonding,omitempty"`
}

// StateRoot is the canonical hash of the state: accounts with any
// nonzero balance, stake or nonce, sorted by pubkey, the burned
// total, and (Phase 2) every anchor record sorted by ID plus the
// escrow total. Height and head hash are not part of it — the
// block binds those separately.
func (s *State) StateRoot() (string, error) {
	seen := map[string]bool{}
	var pubs []string
	for _, m := range []map[string]uint64{s.Balances, s.Stakes, s.Nonces} {
		for pub := range m {
			if !seen[pub] {
				seen[pub] = true
				pubs = append(pubs, pub)
			}
		}
	}
	sort.Strings(pubs)
	enc := stateEncoding{Entries: []stateEntry{}, BurnedMilli: s.BurnedMilli}
	for _, pub := range pubs {
		e := stateEntry{Pubkey: pub, Balance: s.Balances[pub], Stake: s.Stakes[pub], Nonce: s.Nonces[pub]}
		if e.Balance == 0 && e.Stake == 0 && e.Nonce == 0 {
			continue
		}
		enc.Entries = append(enc.Entries, e)
	}
	enc.Anchors = s.AnchorsSorted()
	enc.EscrowMilli = s.EscrowMilli
	enc.Deposits = s.DepositsSorted()
	enc.Withdrawals = s.WithdrawalsSorted()
	enc.Unbonding = s.UnbondingEntries
	data, err := json.Marshal(&enc)
	if err != nil {
		return "", err
	}
	return hashHex(data), nil
}

// ApplyBlock validates block against the current state and, only if
// every check passes, commits it. A rejected block leaves the state
// untouched. Checks: version, height/prev-hash chaining, timestamp
// order, proposer signature, proposer eligibility (staked at least
// MinStakeMilli in the pre-block state, or the genesis signer while
// no stake exists yet — the bootstrap path), every tx (kind,
// signature, nonce sequence, positive amount, sufficient
// balance/stake), supply conservation, and that the block's
// StateRoot is the root of the resulting state.
func (s *State) ApplyBlock(block *Block) error {
	return s.applyBlock(block, true, true)
}

// applyBlock is ApplyBlock with optional proposer-signature and
// state-root checks, for Chain.AppendBlock building a block whose
// root and signature do not exist yet. The result is always
// re-validated in full before it joins a chain.
func (s *State) applyBlock(block *Block, checkProposerSig, checkRoot bool) error {
	if block == nil {
		return fmt.Errorf("chain: nil block")
	}
	if block.Version != FormatVersion {
		return fmt.Errorf("chain: block version %d, want %d", block.Version, FormatVersion)
	}
	if block.Height != s.height+1 {
		return fmt.Errorf("chain: block height %d, want %d", block.Height, s.height+1)
	}
	if !validHashHex(block.PrevHash) || block.PrevHash != s.headHash {
		return fmt.Errorf("chain: block %d prevHash %q does not chain to head %q", block.Height, block.PrevHash, s.headHash)
	}
	if block.Timestamp < s.lastTimestamp {
		return fmt.Errorf("chain: block %d timestamp %d goes backwards from %d", block.Height, block.Timestamp, s.lastTimestamp)
	}
	if block.Timestamp-s.lastTimestamp > MaxTimestampDriftMs {
		return fmt.Errorf("chain: block %d timestamp %d is more than %dms ahead of parent %d (drift bound)",
			block.Height, block.Timestamp, MaxTimestampDriftMs, s.lastTimestamp)
	}
	if _, err := canonicalPubHex(block.Proposer); err != nil {
		return fmt.Errorf("chain: block proposer: %w", err)
	}
	if checkProposerSig {
		if err := block.VerifySignature(); err != nil {
			return fmt.Errorf("chain: block %d: %w", block.Height, err)
		}
	}
	if err := s.checkProposerEligible(block.Proposer); err != nil {
		return fmt.Errorf("chain: block %d: %w", block.Height, err)
	}

	next := s.Clone()
	next.releaseUnbonding(block.Height)
	for i := range block.Txs {
		if err := next.applyTx(&block.Txs[i], block.Height); err != nil {
			return fmt.Errorf("chain: block %d tx %d: %w", block.Height, i, err)
		}
	}
	if err := next.CheckSupply(); err != nil {
		return fmt.Errorf("chain: block %d: %w", block.Height, err)
	}
	if checkRoot {
		root, err := next.StateRoot()
		if err != nil {
			return err
		}
		if !validHashHex(block.StateRoot) || block.StateRoot != root {
			return fmt.Errorf("chain: block %d stateRoot %q, computed %q", block.Height, block.StateRoot, root)
		}
	}
	hash, err := block.Hash()
	if err != nil {
		return err
	}
	next.height = block.Height
	next.headHash = hash
	next.lastTimestamp = block.Timestamp
	*s = *next
	return nil
}

// checkProposerEligible enforces stake-based block production.
// Eligibility reads the pre-block state: staking in the same block
// you propose does not count. While total stake is zero nobody can
// meet the minimum, so the genesis signer may propose — that is the
// bootstrap path until the first stake lands (and again if every
// staker unstakes).
func (s *State) checkProposerEligible(proposer string) error {
	if s.TotalStaked() == 0 {
		if proposer == s.genesisSigner {
			return nil
		}
		return fmt.Errorf("proposer %s is not the genesis signer and no stake exists yet", proposer)
	}
	if s.Stakes[proposer] < s.params.MinStakeMilli {
		return fmt.Errorf("proposer %s stake %d below minimum %d", proposer, s.Stakes[proposer], s.params.MinStakeMilli)
	}
	return nil
}

// applyTx applies one tx to s, which the caller has already cloned
// for atomicity, at the given block height (anchor windows and
// expiry are height-based). Every check runs before any mutation
// for that tx.
func (s *State) applyTx(tx *Tx, height uint64) error {
	switch tx.Kind {
	case TxTransfer, TxStake, TxUnstake, TxAnchor, TxProof, TxExpireAnchor,
		TxBridgeDeposit, TxBridgeWithdraw, TxBridgeRedeem, TxChallenge:
	default:
		return fmt.Errorf("unknown tx kind %q", tx.Kind)
	}
	if _, err := canonicalPubHex(tx.From); err != nil {
		return fmt.Errorf("tx from: %w", err)
	}
	if err := tx.VerifySignature(); err != nil {
		return err
	}
	if want := s.Nonces[tx.From]; tx.Nonce != want {
		return fmt.Errorf("tx nonce %d from %s, want %d", tx.Nonce, tx.From, want)
	}
	// Field discipline: each kind sets exactly its own fields, so
	// the signed canonical form cannot smuggle a second meaning.
	// Account is shared by anchor and bridge deposit/withdraw; the
	// rest of the anchor group is anchor-only.
	anchorFields := tx.Profile != "" || tx.EnvelopeSeq != 0 ||
		tx.EnvelopeHash != "" || tx.LogHead != "" || tx.LogLen != 0 || tx.ClaimedStateRoot != ""
	proofFields := tx.AnchorID != "" || tx.ReproducedStateRoot != "" || tx.ViolationCount != 0
	bridgeFields := tx.BondCount != 0 || tx.BridgeID != "" || tx.OperatorSignature != ""

	switch tx.Kind {
	case TxTransfer, TxStake, TxUnstake:
		if tx.AmountMilli == 0 {
			return fmt.Errorf("tx amount must be positive")
		}
		if tx.Account != "" || anchorFields || proofFields || bridgeFields {
			return fmt.Errorf("%s tx must not set anchor/proof/bridge fields", tx.Kind)
		}
	case TxAnchor:
		if tx.To != "" || proofFields || bridgeFields {
			return fmt.Errorf("anchor tx must not set to/proof/bridge fields")
		}
	case TxProof:
		if tx.To != "" || tx.Account != "" || anchorFields || bridgeFields {
			return fmt.Errorf("proof tx must not set to/anchor/bridge fields")
		}
		if tx.AmountMilli != 0 {
			return fmt.Errorf("proof tx amount must be zero (fee comes from escrow)")
		}
	case TxExpireAnchor:
		if tx.To != "" || tx.Account != "" || anchorFields || bridgeFields ||
			tx.ReproducedStateRoot != "" || tx.ViolationCount != 0 {
			return fmt.Errorf("expire-anchor tx must set only anchorId")
		}
		if tx.AmountMilli != 0 {
			return fmt.Errorf("expire-anchor tx amount must be zero (refund goes to the payer)")
		}
	case TxChallenge:
		if tx.To != "" || tx.Account != "" || anchorFields || bridgeFields {
			return fmt.Errorf("challenge tx must not set to/anchor/bridge fields")
		}
		if tx.AmountMilli < s.params.MinAnchorFeeMilli || tx.AmountMilli == 0 {
			return fmt.Errorf("challenge bond %d below minimum %d", tx.AmountMilli, s.params.MinAnchorFeeMilli)
		}
	case TxBridgeDeposit, TxBridgeWithdraw:
		if tx.To != "" || anchorFields || proofFields {
			return fmt.Errorf("%s tx must not set to/anchor/proof fields", tx.Kind)
		}
	case TxBridgeRedeem:
		if tx.To != "" || tx.Account != "" || anchorFields || proofFields ||
			tx.BondCount != 0 || tx.OperatorSignature != "" {
			return fmt.Errorf("bridge-redeem tx must set only bridgeId (the claim id)")
		}
		if tx.AmountMilli != 0 {
			return fmt.Errorf("bridge-redeem tx amount must be zero (the debit happened at withdraw)")
		}
	}

	var err error
	switch tx.Kind {
	case TxTransfer:
		err = s.applyTransfer(tx)
	case TxStake:
		err = s.applyStake(tx, height, true)
	case TxUnstake:
		err = s.applyStake(tx, height, false)
	case TxAnchor:
		err = s.applyAnchor(tx, height)
	case TxProof:
		err = s.applyProof(tx, height)
	case TxExpireAnchor:
		err = s.applyExpireAnchor(tx, height)
	case TxChallenge:
		err = s.applyChallenge(tx, height)
	case TxBridgeDeposit:
		err = s.applyBridgeDeposit(tx, height)
	case TxBridgeWithdraw:
		err = s.applyBridgeWithdraw(tx, height)
	case TxBridgeRedeem:
		err = s.applyBridgeRedeem(tx, height)
	}
	if err != nil {
		return err
	}
	s.Nonces[tx.From]++
	return nil
}

func (s *State) applyTransfer(tx *Tx) error {
	if _, err := canonicalPubHex(tx.To); err != nil {
		return fmt.Errorf("tx to: %w", err)
	}
	if s.Balances[tx.From] < tx.AmountMilli {
		return fmt.Errorf("insufficient balance: %s has %d, sends %d", tx.From, s.Balances[tx.From], tx.AmountMilli)
	}
	credit, carry := bits.Add64(s.Balances[tx.To], tx.AmountMilli, 0)
	if tx.To != tx.From && carry != 0 {
		return fmt.Errorf("balance overflow crediting %s", tx.To)
	}
	s.Balances[tx.From] -= tx.AmountMilli
	if tx.To == tx.From {
		credit = s.Balances[tx.To] + tx.AmountMilli
	}
	s.Balances[tx.To] = credit
	return nil
}

// applyStake moves amount balance->stake (stake=true), or stake ->
// an unbonding entry released UnbondingBlocks after height.
func (s *State) applyStake(tx *Tx, height uint64, stake bool) error {
	if tx.To != "" {
		return fmt.Errorf("%s tx must not set to", tx.Kind)
	}
	if stake {
		if s.Balances[tx.From] < tx.AmountMilli {
			return fmt.Errorf("insufficient balance to stake: %s has %d, stakes %d", tx.From, s.Balances[tx.From], tx.AmountMilli)
		}
		s.Balances[tx.From] -= tx.AmountMilli
		s.Stakes[tx.From] += tx.AmountMilli
	} else {
		if s.Stakes[tx.From] < tx.AmountMilli {
			return fmt.Errorf("insufficient stake to unstake: %s has %d, unstakes %d", tx.From, s.Stakes[tx.From], tx.AmountMilli)
		}
		s.Stakes[tx.From] -= tx.AmountMilli
		s.UnbondingEntries = append(s.UnbondingEntries, UnbondingEntry{
			Pubkey: tx.From, AmountMilli: tx.AmountMilli,
			ReleaseHeight: height + s.params.UnbondingOrDefault(),
		})
	}
	return nil
}

// releaseUnbonding credits every entry due at or before height to
// its owner's balance. Runs before the block's txs, so released
// milli can be spent/staked in that same block. Proposer
// eligibility is read from the pre-block state and is unaffected
// (release credits balance, never stake).
func (s *State) releaseUnbonding(height uint64) {
	if len(s.UnbondingEntries) == 0 {
		return
	}
	kept := s.UnbondingEntries[:0]
	for _, e := range s.UnbondingEntries {
		if e.ReleaseHeight <= height {
			s.Balances[e.Pubkey] += e.AmountMilli
		} else {
			kept = append(kept, e)
		}
	}
	// Nil when empty so the state root encoding stays omitempty.
	if len(kept) == 0 {
		s.UnbondingEntries = nil
	} else {
		s.UnbondingEntries = kept
	}
}

// takeStakeAndUnbonding removes up to amount from pub's stake
// first, then unbonding entries in order, returning how much was
// taken. Slashing and fee clawback share it: exiting to unbonding
// does not dodge either.
func (s *State) takeStakeAndUnbonding(pub string, amount uint64) uint64 {
	taken := uint64(0)
	if amount == 0 {
		return 0
	}
	if s.Stakes[pub] >= amount {
		s.Stakes[pub] -= amount
		return amount
	}
	taken = s.Stakes[pub]
	s.Stakes[pub] = 0
	remaining := amount - taken
	kept := s.UnbondingEntries[:0]
	for _, e := range s.UnbondingEntries {
		if e.Pubkey == pub && remaining > 0 {
			if e.AmountMilli <= remaining {
				taken += e.AmountMilli
				remaining -= e.AmountMilli
				continue
			}
			e.AmountMilli -= remaining
			taken += remaining
			remaining = 0
		}
		kept = append(kept, e)
	}
	if len(kept) == 0 {
		s.UnbondingEntries = nil
	} else {
		s.UnbondingEntries = kept
	}
	return taken
}

// applyAnchor escrows the fee and records the anchor with its
// assigned-verifier snapshot. The snapshot reads stakes as they
// stand when the anchor tx is applied — earlier txs in the same
// block count, later ones do not; replay reproduces it exactly.
func (s *State) applyAnchor(tx *Tx, height uint64) error {
	if tx.Account == "" || persist.NormalizeUsername(tx.Account) != tx.Account {
		return fmt.Errorf("anchor account %q is not a normalized username", tx.Account)
	}
	if !persist.Profile(tx.Profile).Valid() {
		return fmt.Errorf("anchor profile %q invalid", tx.Profile)
	}
	if tx.EnvelopeSeq == 0 {
		return fmt.Errorf("anchor envelopeSeq must be positive")
	}
	if !validHashHex(tx.EnvelopeHash) {
		return fmt.Errorf("anchor envelopeHash %q is not a hex hash", tx.EnvelopeHash)
	}
	if !validHashHex(tx.ClaimedStateRoot) {
		return fmt.Errorf("anchor claimedStateRoot %q is not a hex hash", tx.ClaimedStateRoot)
	}
	if tx.LogLen == 0 && tx.LogHead != "" {
		return fmt.Errorf("anchor logHead set with logLen 0")
	}
	if tx.LogLen > 0 && !validHashHex(tx.LogHead) {
		return fmt.Errorf("anchor logHead %q is not a hex hash", tx.LogHead)
	}
	if tx.AmountMilli < s.params.MinAnchorFeeMilli {
		return fmt.Errorf("anchor fee %d below minimum %d", tx.AmountMilli, s.params.MinAnchorFeeMilli)
	}
	if tx.AmountMilli == 0 {
		return fmt.Errorf("anchor fee must be positive")
	}
	if s.Balances[tx.From] < tx.AmountMilli {
		return fmt.Errorf("insufficient balance for anchor fee: %s has %d, fee %d", tx.From, s.Balances[tx.From], tx.AmountMilli)
	}
	// One anchor per envelope, ever: a second anchor for the same
	// (account, profile, envelopeSeq) is a replay/double-fee, even
	// if the first proofed, disputed or expired.
	for _, existing := range s.Anchors {
		if existing.Account == tx.Account && existing.Profile == tx.Profile &&
			existing.EnvelopeSeq == tx.EnvelopeSeq {
			return fmt.Errorf("duplicate anchor for %s/%s seq %d (existing %s, status %s)",
				tx.Account, tx.Profile, tx.EnvelopeSeq, existing.ID, existing.Status)
		}
	}
	id, err := AnchorID(*tx)
	if err != nil {
		return err
	}
	if _, exists := s.Anchors[id]; exists {
		return fmt.Errorf("duplicate anchor id %s", id)
	}
	if s.Anchors == nil {
		s.Anchors = map[string]*Anchor{}
	}
	s.Balances[tx.From] -= tx.AmountMilli
	s.EscrowMilli += tx.AmountMilli
	s.Anchors[id] = &Anchor{
		ID: id, Payer: tx.From,
		Account: tx.Account, Profile: tx.Profile, EnvelopeSeq: tx.EnvelopeSeq,
		EnvelopeHash: tx.EnvelopeHash, LogHead: tx.LogHead, LogLen: tx.LogLen,
		ClaimedStateRoot: tx.ClaimedStateRoot,
		FeeMilli:         tx.AmountMilli, EscrowMilli: tx.AmountMilli,
		IncludedHeight: height,
		Assigned:       AssignedVerifiers(id, tx.From, s.Stakes, s.params),
		Status:         AnchorOpen,
	}
	return nil
}

// applyProof settles or disputes an open anchor. The prover must
// be staked at least the minimum at proof time (assignment alone
// is not enough if they have since unstaked), must not be the
// payer, and during the claim window must be in the assigned
// snapshot; after the window any staked verifier may claim. A
// reproduced root equal to the claim with no violations proofs the
// anchor: burn slice destroyed, remainder of the fee to the
// prover. Anything else disputes it: escrow stays locked, prover
// and outcome recorded for Phase 5 challenges/slashing.
func (s *State) applyProof(tx *Tx, height uint64) error {
	if !validHashHex(tx.AnchorID) {
		return fmt.Errorf("proof anchorId %q is not a hex hash", tx.AnchorID)
	}
	if !validHashHex(tx.ReproducedStateRoot) {
		return fmt.Errorf("proof reproducedStateRoot %q is not a hex hash", tx.ReproducedStateRoot)
	}
	anchor, ok := s.Anchors[tx.AnchorID]
	if !ok {
		return fmt.Errorf("proof for unknown anchor %s", tx.AnchorID)
	}
	if anchor.Status != AnchorOpen {
		return fmt.Errorf("proof for anchor %s in status %s, want open", tx.AnchorID, anchor.Status)
	}
	if height <= anchor.IncludedHeight {
		return fmt.Errorf("proof for anchor %s in its inclusion block %d; proofs land in a later block",
			tx.AnchorID, anchor.IncludedHeight)
	}
	if height >= anchor.ExpiryHeight(s.params) {
		return fmt.Errorf("proof for anchor %s at height %d, expiry height %d reached",
			tx.AnchorID, height, anchor.ExpiryHeight(s.params))
	}
	if tx.From == anchor.Payer {
		return fmt.Errorf("anchor payer %s cannot proof its own anchor", tx.From)
	}
	if s.Stakes[tx.From] < s.params.MinStakeMilli {
		return fmt.Errorf("prover %s stake %d below minimum %d", tx.From, s.Stakes[tx.From], s.params.MinStakeMilli)
	}
	if height <= anchor.ClaimWindowEnd(s.params) && !anchor.IsAssigned(tx.From) {
		return fmt.Errorf("prover %s not assigned to anchor %s during claim window (ends height %d)",
			tx.From, tx.AnchorID, anchor.ClaimWindowEnd(s.params))
	}

	anchor.Prover = tx.From
	anchor.ReproducedStateRoot = tx.ReproducedStateRoot
	anchor.ViolationCount = tx.ViolationCount
	anchor.ResolvedHeight = height
	if tx.ViolationCount == 0 && tx.ReproducedStateRoot == anchor.ClaimedStateRoot {
		burn := burnFor(anchor.FeeMilli, s.params)
		s.EscrowMilli -= anchor.EscrowMilli
		anchor.EscrowMilli = 0
		s.BurnedMilli += burn
		s.Balances[tx.From] += anchor.FeeMilli - burn
		anchor.Status = AnchorProofed
	} else {
		// Disputed: escrow untouched, fee neither paid nor refunded.
		anchor.Status = AnchorDisputed
	}
	return nil
}

// applyExpireAnchor expires an open anchor past its expiry height
// (burn slice destroyed, remainder back to the payer; anyone may
// send it), and — Phase 5 — settles a proofed/disputed anchor
// whose challenge window has ended without quorum: majority of
// votes cast wins, a tie keeps the original proof outcome. Before
// the window ends it is rejected, so settlement cannot be forced
// early.
func (s *State) applyExpireAnchor(tx *Tx, height uint64) error {
	if !validHashHex(tx.AnchorID) {
		return fmt.Errorf("expire-anchor anchorId %q is not a hex hash", tx.AnchorID)
	}
	anchor, ok := s.Anchors[tx.AnchorID]
	if !ok {
		return fmt.Errorf("expire for unknown anchor %s", tx.AnchorID)
	}
	switch anchor.Status {
	case AnchorOpen:
		if height < anchor.ExpiryHeight(s.params) {
			return fmt.Errorf("anchor %s expires at height %d, current height %d",
				tx.AnchorID, anchor.ExpiryHeight(s.params), height)
		}
		burn := burnFor(anchor.FeeMilli, s.params)
		s.EscrowMilli -= anchor.EscrowMilli
		anchor.EscrowMilli = 0
		s.BurnedMilli += burn
		s.Balances[anchor.Payer] += anchor.FeeMilli - burn
		anchor.Status = AnchorExpired
		anchor.ResolvedHeight = height
		return nil
	case AnchorProofed, AnchorDisputed:
		if anchor.SettledHeight != 0 {
			return fmt.Errorf("anchor %s already settled at height %d", tx.AnchorID, anchor.SettledHeight)
		}
		if height <= anchor.ChallengeWindowEnd(s.params) {
			return fmt.Errorf("anchor %s challenge window ends at height %d, current height %d; settle after it",
				tx.AnchorID, anchor.ChallengeWindowEnd(s.params), height)
		}
		valid, invalid := anchor.VoteCounts()
		finalValid := valid > invalid || (valid == invalid && anchor.ProverValid())
		s.settleAnchor(anchor, height, finalValid)
		return nil
	default:
		return fmt.Errorf("expire for anchor %s in status %s, want open/proofed/disputed", tx.AnchorID, anchor.Status)
	}
}

// applyChallenge records a bonded counter-vote against a
// proofed/disputed anchor inside its challenge window. The
// challenger must be staked at least the minimum, must not be the
// payer or the original prover, and votes once per anchor. The
// bond (at least the minimum anchor fee) escrows from balance.
// When either side reaches quorum the anchor settles in this tx.
func (s *State) applyChallenge(tx *Tx, height uint64) error {
	if !validHashHex(tx.AnchorID) {
		return fmt.Errorf("challenge anchorId %q is not a hex hash", tx.AnchorID)
	}
	if !validHashHex(tx.ReproducedStateRoot) {
		return fmt.Errorf("challenge reproducedStateRoot %q is not a hex hash", tx.ReproducedStateRoot)
	}
	anchor, ok := s.Anchors[tx.AnchorID]
	if !ok {
		return fmt.Errorf("challenge for unknown anchor %s", tx.AnchorID)
	}
	if anchor.Status != AnchorProofed && anchor.Status != AnchorDisputed {
		return fmt.Errorf("challenge for anchor %s in status %s, want proofed/disputed", tx.AnchorID, anchor.Status)
	}
	if anchor.SettledHeight != 0 {
		return fmt.Errorf("anchor %s already settled at height %d", tx.AnchorID, anchor.SettledHeight)
	}
	if height <= anchor.ResolvedHeight || height > anchor.ChallengeWindowEnd(s.params) {
		return fmt.Errorf("challenge for anchor %s at height %d, window is %d..%d",
			tx.AnchorID, height, anchor.ResolvedHeight+1, anchor.ChallengeWindowEnd(s.params))
	}
	if tx.From == anchor.Payer {
		return fmt.Errorf("anchor payer %s cannot challenge its own anchor", tx.From)
	}
	if tx.From == anchor.Prover {
		return fmt.Errorf("prover %s cannot challenge its own proof", tx.From)
	}
	if s.Stakes[tx.From] < s.params.MinStakeMilli {
		return fmt.Errorf("challenger %s stake %d below minimum %d", tx.From, s.Stakes[tx.From], s.params.MinStakeMilli)
	}
	for _, ch := range anchor.Challenges {
		if ch.Challenger == tx.From {
			return fmt.Errorf("challenger %s already voted on anchor %s", tx.From, tx.AnchorID)
		}
	}
	if s.Balances[tx.From] < tx.AmountMilli {
		return fmt.Errorf("insufficient balance for challenge bond: %s has %d, bond %d", tx.From, s.Balances[tx.From], tx.AmountMilli)
	}
	s.Balances[tx.From] -= tx.AmountMilli
	s.EscrowMilli += tx.AmountMilli
	anchor.ChallengeEscrowMilli += tx.AmountMilli
	anchor.Challenges = append(anchor.Challenges, Challenge{
		Challenger: tx.From, ReproducedStateRoot: tx.ReproducedStateRoot,
		ViolationCount: tx.ViolationCount, BondMilli: tx.AmountMilli, Height: height,
	})
	if quorum := anchor.Quorum(); quorum > 0 {
		valid, invalid := anchor.VoteCounts()
		if valid >= quorum {
			s.settleAnchor(anchor, height, true)
		} else if invalid >= quorum {
			s.settleAnchor(anchor, height, false)
		}
	}
	return nil
}

// settleAnchor finalizes a proofed/disputed anchor. Rules (exact,
// supply-conserving; docs/BLOCKCHAIN.md Phase 5):
//
//   - Fee: final-valid from disputed splits fee-minus-burn equally
//     among valid-side voters (remainder milli to the first, prover
//     first then challenges in order); final-valid from proofed
//     moves nothing (the prover was already paid at proof).
//     Final-invalid from disputed refunds fee-minus-burn to the
//     payer from escrow; from proofed it claws fee-minus-burn back
//     from the prover (balance, then stake, then unbonding) to the
//     payer, capped at what the prover still has — a prover who
//     spent the fee and exited stake leaves a shortfall the payer
//     bears, which is why the challenge window and unbonding delay
//     are the same order of magnitude. The burn slice is burned in
//     every path (at proof for proofed, here for disputed).
//   - Challenge bonds: winning challengers refunded, losing
//     challengers' bonds burned.
//   - Slashing: every losing voter (prover included) is slashed
//     SlashBps of stake+unbonding (stake first), computed after any
//     fee clawback. The pool is split equally among winning
//     challengers (remainder to the first); with no winning
//     challenger it is burned.
func (s *State) settleAnchor(anchor *Anchor, height uint64, finalValid bool) {
	wasProofed := anchor.Status == AnchorProofed
	burn := burnFor(anchor.FeeMilli, s.params)
	feeNet := anchor.FeeMilli - burn

	var validVoters, winningChallengers, losingVoters []string
	if anchor.ProverValid() == finalValid {
		// Prover on the winning side.
		if finalValid {
			validVoters = append(validVoters, anchor.Prover)
		}
	} else {
		losingVoters = append(losingVoters, anchor.Prover)
	}
	for _, ch := range anchor.Challenges {
		if ch.Valid(anchor) == finalValid {
			winningChallengers = append(winningChallengers, ch.Challenger)
			if finalValid {
				validVoters = append(validVoters, ch.Challenger)
			}
		} else {
			losingVoters = append(losingVoters, ch.Challenger)
		}
	}

	// Fee.
	switch {
	case finalValid && !wasProofed:
		s.EscrowMilli -= anchor.EscrowMilli
		anchor.EscrowMilli = 0
		s.BurnedMilli += burn
		// validVoters is non-empty: valid won votes, and the prover
		// voted invalid (disputed), so a challenger voted valid.
		share := feeNet / uint64(len(validVoters))
		for i, voter := range validVoters {
			amount := share
			if i == 0 {
				amount += feeNet - share*uint64(len(validVoters))
			}
			s.Balances[voter] += amount
		}
	case !finalValid && !wasProofed:
		s.EscrowMilli -= anchor.EscrowMilli
		anchor.EscrowMilli = 0
		s.BurnedMilli += burn
		s.Balances[anchor.Payer] += feeNet
	case !finalValid && wasProofed:
		// Claw the paid-out fee back: balance, stake, unbonding.
		owed := feeNet
		if s.Balances[anchor.Prover] >= owed {
			s.Balances[anchor.Prover] -= owed
			owed = 0
		} else {
			owed -= s.Balances[anchor.Prover]
			s.Balances[anchor.Prover] = 0
			owed -= s.takeStakeAndUnbonding(anchor.Prover, owed)
		}
		s.Balances[anchor.Payer] += feeNet - owed
	}

	// Challenge bonds.
	for _, ch := range anchor.Challenges {
		if ch.Valid(anchor) == finalValid {
			s.Balances[ch.Challenger] += ch.BondMilli
		} else {
			s.BurnedMilli += ch.BondMilli
		}
	}
	s.EscrowMilli -= anchor.ChallengeEscrowMilli
	anchor.ChallengeEscrowMilli = 0

	// Slashing.
	var pool uint64
	for _, voter := range losingVoters {
		base := s.Stakes[voter] + s.Unbonding(voter)
		pool += s.takeStakeAndUnbonding(voter, bpsOf(base, s.params.SlashBpsOrDefault()))
	}
	if pool > 0 {
		if len(winningChallengers) == 0 {
			s.BurnedMilli += pool
		} else {
			share := pool / uint64(len(winningChallengers))
			for i, voter := range winningChallengers {
				amount := share
				if i == 0 {
					amount += pool - share*uint64(len(winningChallengers))
				}
				s.Balances[voter] += amount
			}
		}
	}

	if finalValid {
		anchor.Status = AnchorProofed
	} else {
		anchor.Status = AnchorInvalid
	}
	anchor.SettledHeight = height
}

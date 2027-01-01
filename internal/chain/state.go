package chain

import (
	"encoding/json"
	"fmt"
	"math/bits"
	"sort"
)

// State is the chain state after genesis plus some prefix of blocks:
// milli-bond balances, stakes, per-account next nonces and the
// burned total. Supply conservation — balances + stakes + burned ==
// genesis supply — is checked after every block. (Anchor escrow
// joins the sum in Phase 2.)
//
// A State is bound to its genesis: params, genesis signer and the
// head it has applied up to are carried internally so ApplyBlock
// can validate height, prev-hash, timestamp order and proposer
// eligibility without a separate Chain.
type State struct {
	Balances    map[string]uint64 `json:"balances"`
	Stakes      map[string]uint64 `json:"stakes"`
	Nonces      map[string]uint64 `json:"nonces"` // next expected nonce per account
	BurnedMilli uint64            `json:"burnedMilli"`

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
	clone.Stakes = cloneMap(s.Stakes)
	clone.Nonces = cloneMap(s.Nonces)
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

// TotalStaked returns the sum of all stakes.
func (s *State) TotalStaked() uint64 {
	var sum uint64
	for _, v := range s.Stakes {
		sum += v
	}
	return sum
}

// CheckSupply verifies balances + stakes + burned == supply, with
// overflow treated as a violation rather than wrapping.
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
	if !add(s.BurnedMilli) {
		return fmt.Errorf("chain: supply accounting overflow")
	}
	if sum != s.params.SupplyMilli {
		return fmt.Errorf("chain: supply not conserved: balances+stakes+burned=%d, supply=%d", sum, s.params.SupplyMilli)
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
}

// StateRoot is the canonical hash of the state: accounts with any
// nonzero balance, stake or nonce, sorted by pubkey, plus the
// burned total. Height and head hash are not part of it — the block
// binds those separately.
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
	for i := range block.Txs {
		if err := next.applyTx(&block.Txs[i]); err != nil {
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
// for atomicity. Every check runs before any mutation for that tx.
func (s *State) applyTx(tx *Tx) error {
	switch tx.Kind {
	case TxTransfer, TxStake, TxUnstake:
	case TxAnchor, TxProof, TxChallenge:
		return fmt.Errorf("tx kind %q is reserved for a later phase", tx.Kind)
	default:
		return fmt.Errorf("unknown tx kind %q", tx.Kind)
	}
	if _, err := canonicalPubHex(tx.From); err != nil {
		return fmt.Errorf("tx from: %w", err)
	}
	if tx.AmountMilli == 0 {
		return fmt.Errorf("tx amount must be positive")
	}
	if err := tx.VerifySignature(); err != nil {
		return err
	}
	if want := s.Nonces[tx.From]; tx.Nonce != want {
		return fmt.Errorf("tx nonce %d from %s, want %d", tx.Nonce, tx.From, want)
	}

	switch tx.Kind {
	case TxTransfer:
		if _, err := canonicalPubHex(tx.To); err != nil {
			return fmt.Errorf("tx to: %w", err)
		}
		if s.Balances[tx.From] < tx.AmountMilli {
			return fmt.Errorf("insufficient balance: %s has %d, sends %d", tx.From, s.Balances[tx.From], tx.AmountMilli)
		}
		s.Balances[tx.From] -= tx.AmountMilli
		credit, carry := bits.Add64(s.Balances[tx.To], tx.AmountMilli, 0)
		if carry != 0 {
			return fmt.Errorf("balance overflow crediting %s", tx.To)
		}
		s.Balances[tx.To] = credit
	case TxStake:
		if tx.To != "" {
			return fmt.Errorf("stake tx must not set to")
		}
		if s.Balances[tx.From] < tx.AmountMilli {
			return fmt.Errorf("insufficient balance to stake: %s has %d, stakes %d", tx.From, s.Balances[tx.From], tx.AmountMilli)
		}
		s.Balances[tx.From] -= tx.AmountMilli
		s.Stakes[tx.From] += tx.AmountMilli
	case TxUnstake:
		if tx.To != "" {
			return fmt.Errorf("unstake tx must not set to")
		}
		if s.Stakes[tx.From] < tx.AmountMilli {
			return fmt.Errorf("insufficient stake to unstake: %s has %d, unstakes %d", tx.From, s.Stakes[tx.From], tx.AmountMilli)
		}
		s.Stakes[tx.From] -= tx.AmountMilli
		s.Balances[tx.From] += tx.AmountMilli
	}
	s.Nonces[tx.From]++
	return nil
}

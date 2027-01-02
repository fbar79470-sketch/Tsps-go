package chain

import (
	"fmt"

	"osrs-go-server/internal/p2psaves"
)

// Chain is a genesis plus its validated block sequence and the
// resulting state. Blocks enter only through AppendBlock (build and
// apply locally) or AddBlock (validate and apply a block built
// elsewhere — the Phase 3 gossip path), so a Chain in hand is
// always fully validated from genesis.
type Chain struct {
	genesis *Genesis
	blocks  []Block
	state   *State
}

// NewChain validates genesis and returns the empty chain on it.
func NewChain(genesis *Genesis) (*Chain, error) {
	state, err := NewState(genesis)
	if err != nil {
		return nil, err
	}
	g := *genesis
	g.Allocations = cloneMap(genesis.Allocations)
	return &Chain{genesis: &g, state: state}, nil
}

// ValidateChain replays blocks from genesis and returns the chain
// if every block validates in sequence.
func ValidateChain(genesis *Genesis, blocks []Block) (*Chain, error) {
	c, err := NewChain(genesis)
	if err != nil {
		return nil, err
	}
	for i := range blocks {
		if err := c.AddBlock(blocks[i]); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// Genesis returns a copy of the chain's genesis.
func (c *Chain) Genesis() Genesis {
	g := *c.genesis
	g.Allocations = cloneMap(c.genesis.Allocations)
	return g
}

// GenesisHash is the genesis identity peers must share.
func (c *Chain) GenesisHash() string {
	hash, err := c.genesis.Hash()
	if err != nil {
		return ""
	}
	return hash
}

// Params returns the genesis params.
func (c *Chain) Params() Params { return c.genesis.Params }

// Blocks returns a copy of the block sequence (height 1 first).
func (c *Chain) Blocks() []Block {
	out := make([]Block, len(c.blocks))
	for i, b := range c.blocks {
		out[i] = b.normalized()
		out[i].Txs = append([]Tx{}, b.Txs...)
	}
	return out
}

// State returns a clone of the current state; mutating it does not
// affect the chain.
func (c *Chain) State() *State { return c.state.Clone() }

// Head returns the head height and hash. At genesis that is height
// 0 and the genesis hash.
func (c *Chain) Head() (height uint64, hash string) {
	return c.state.Height(), c.state.HeadHash()
}

// FinalizedHeight returns head height minus the finality depth,
// floored at 0. Blocks at or below it should not be reorged away;
// Phase 1 only reports it, fork choice below does not enforce it.
func (c *Chain) FinalizedHeight() uint64 {
	head := c.state.Height()
	if head <= c.genesis.Params.FinalityDepth {
		return 0
	}
	return head - c.genesis.Params.FinalityDepth
}

// Balance, Stake and Nonce read the current state for one account.
func (c *Chain) Balance(pub string) uint64 { return c.state.Balance(pub) }
func (c *Chain) Stake(pub string) uint64   { return c.state.Stake(pub) }
func (c *Chain) Nonce(pub string) uint64   { return c.state.Nonce(pub) }

// Unbonding is pub's milli in unbonding (Phase 5); TotalUnbonding
// and TotalStaked sum over all accounts.
func (c *Chain) Unbonding(pub string) uint64 { return c.state.Unbonding(pub) }
func (c *Chain) TotalUnbonding() uint64      { return c.state.TotalUnbonding() }
func (c *Chain) TotalStaked() uint64         { return c.state.TotalStaked() }

// Anchor returns a copy of one anchor record; Anchors and
// OpenAnchors list them sorted by ID (open = awaiting proof or
// expiry). EscrowMilli is the total fee currently escrowed.
func (c *Chain) Anchor(id string) (Anchor, bool) { return c.state.Anchor(id) }
func (c *Chain) Anchors() []Anchor               { return c.state.AnchorsSorted() }
func (c *Chain) OpenAnchors() []Anchor           { return c.state.OpenAnchors() }
func (c *Chain) EscrowMilli() uint64             { return c.state.EscrowMilli }

// BridgeOperator is the effective bridge operator pubkey (Phase 4);
// BridgeReserveMilli is its balance, the deposit reserve. Deposit,
// Withdrawal and PendingWithdrawals read the bridge records.
func (c *Chain) BridgeOperator() string     { return c.state.BridgeOperator() }
func (c *Chain) BridgeReserveMilli() uint64 { return c.state.BridgeReserveMilli() }
func (c *Chain) Deposit(id string) (BridgeDeposit, bool) {
	return c.state.Deposit(id)
}
func (c *Chain) Withdrawal(id string) (BridgeWithdrawal, bool) {
	return c.state.Withdrawal(id)
}
func (c *Chain) PendingWithdrawals(account string) []BridgeWithdrawal {
	return c.state.PendingWithdrawals(account)
}

// AppendBlock builds the next block from txs, signs it with the
// proposer identity, validates it in full and appends it. The txs
// must already be signed (SignTx). On any error the chain is
// unchanged. Timestamp is epoch ms and must not go backwards from
// the previous block (or genesis).
func (c *Chain) AppendBlock(proposer *p2psaves.Identity, txs []Tx, timestamp int64) (*Block, error) {
	if proposer == nil {
		return nil, fmt.Errorf("chain: AppendBlock proposer is nil")
	}
	height, headHash := c.Head()
	block := Block{
		Version:   FormatVersion,
		Height:    height + 1,
		PrevHash:  headHash,
		Timestamp: timestamp,
		Proposer:  proposer.PublicHex(),
		Txs:       append([]Tx{}, txs...),
	}
	// Trial-apply on a clone to learn the state root; eligibility,
	// tx and supply checks all run here, then again in full below.
	trial := c.state.Clone()
	if err := trial.applyBlock(&block, false, false); err != nil {
		return nil, err
	}
	root, err := trial.StateRoot()
	if err != nil {
		return nil, err
	}
	block.StateRoot = root
	if err := SignBlock(proposer, &block); err != nil {
		return nil, err
	}
	if err := c.AddBlock(block); err != nil {
		return nil, err
	}
	return &c.blocks[len(c.blocks)-1], nil
}

// AddBlock validates a block built elsewhere against the current
// head and appends it if valid. This is the sync entry point for
// later phases; Phase 1 uses it for persistence reload and replay.
func (c *Chain) AddBlock(block Block) error {
	if err := c.state.ApplyBlock(&block); err != nil {
		return err
	}
	c.blocks = append(c.blocks, block.normalized())
	return nil
}

// BetterHead reports whether head A beats head B under fork choice:
// longer chain wins, ties break to the lower head hash. Equal heads
// beat neither way.
func BetterHead(heightA uint64, hashA string, heightB uint64, hashB string) bool {
	if heightA != heightB {
		return heightA > heightB
	}
	return hashA < hashB
}

// ChooseFork picks the winning chain of two candidates that share
// a genesis: the longer one, tie-broken by lower head hash. It
// returns one of its arguments. Different geneses are an error —
// that is a different chain, not a fork.
func ChooseFork(a, b *Chain) (*Chain, error) {
	if a == nil || b == nil {
		return nil, fmt.Errorf("chain: ChooseFork needs two chains")
	}
	ga, err := a.genesis.Hash()
	if err != nil {
		return nil, err
	}
	gb, err := b.genesis.Hash()
	if err != nil {
		return nil, err
	}
	if ga != gb {
		return nil, fmt.Errorf("chain: genesis mismatch %s vs %s, not a fork", ga, gb)
	}
	heightA, hashA := a.Head()
	heightB, hashB := b.Head()
	if BetterHead(heightB, hashB, heightA, hashA) {
		return b, nil
	}
	return a, nil
}

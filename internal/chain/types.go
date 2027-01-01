// Package chain is Blockchain Phase 1: the single-node core of a
// stake-based bond chain for osrs-go-server (see docs/BLOCKCHAIN.md
// and docs/BLOCKCHAIN_CENSUS.md).
//
// Fixed genesis supply of milli-bonds (1 bond = 1000 milli-bonds),
// no minting after genesis. Phase 1 is library only: genesis,
// transfers, stake/unstake, block validation, fork choice and
// persistence. It is not wired into the server and nothing here runs
// unless a caller constructs a Chain. Anchor/proof/challenge
// transactions, gossip, the verifier market and the in-game bond
// bridge are later phases; their tx kinds are reserved below and
// rejected by validation until then.
//
// Identities are the Phase 183 p2psaves Ed25519 keypairs: a chain
// account is a hex Ed25519 public key, the same key a world signs
// envelopes with. Canonical encoding is JSON with fixed struct field
// order (encoding/json sorts map keys), signatures are Ed25519 over
// the canonical bytes with the signature field blanked, and hashes
// are hex SHA-256 of the canonical signed form — the same scheme
// internal/p2psaves uses for envelopes.
package chain

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/bits"
	"strings"

	"osrs-go-server/internal/p2psaves"
)

// FormatVersion is the genesis/block/tx format version.
const FormatVersion = 1

// MilliPerBond is the denomination: balances are milli-bonds so
// anchor fees can be fractions of a whole in-game bond item.
const MilliPerBond = 1000

// TxKind identifies a transaction. Anchor, proof and challenge are
// reserved for later phases and rejected by Phase 1 validation.
type TxKind string

const (
	TxTransfer  TxKind = "transfer"
	TxStake     TxKind = "stake"
	TxUnstake   TxKind = "unstake"
	TxAnchor    TxKind = "anchor"    // reserved, Phase 2
	TxProof     TxKind = "proof"     // reserved, Phase 2
	TxChallenge TxKind = "challenge" // reserved, Phase 5
)

// Params are the chain policy knobs, fixed in genesis. Changing any
// of them is a hard fork (a new genesis) by design.
type Params struct {
	// SupplyMilli is the total fixed supply minted in genesis.
	SupplyMilli uint64 `json:"supplyMilli"`
	// MinAnchorFeeMilli is the minimum anchor fee (Phase 2).
	MinAnchorFeeMilli uint64 `json:"minAnchorFeeMilli"`
	// BurnBps is the burned fraction of each anchor fee, in basis
	// points (1000 = 10%). Burned milli-bonds leave circulation
	// forever; supply conservation counts them.
	BurnBps uint64 `json:"burnBps"`
	// MinStakeMilli is the minimum stake to propose blocks (and,
	// later, to verify).
	MinStakeMilli uint64 `json:"minStakeMilli"`
	// FinalityDepth is how many blocks behind the head a block is
	// considered finalized for fork-choice purposes.
	FinalityDepth uint64 `json:"finalityDepth"`
}

// DefaultParams returns the policy defaults Tyler approved for
// Phase 1: 1,000,000 bonds total, 10 milli minimum anchor fee, 10%
// burn, 1000 milli (1 bond) minimum stake, finality depth 6.
func DefaultParams() Params {
	return Params{
		SupplyMilli:       1_000_000 * MilliPerBond,
		MinAnchorFeeMilli: 10,
		BurnBps:           1000,
		MinStakeMilli:     1000,
		FinalityDepth:     6,
	}
}

// Validate checks params are internally sane.
func (p Params) Validate() error {
	if p.SupplyMilli == 0 {
		return fmt.Errorf("chain: supply must be positive")
	}
	if p.BurnBps > 10_000 {
		return fmt.Errorf("chain: burnBps %d exceeds 10000", p.BurnBps)
	}
	if p.MinStakeMilli == 0 {
		return fmt.Errorf("chain: min stake must be positive")
	}
	if p.MinStakeMilli > p.SupplyMilli {
		return fmt.Errorf("chain: min stake %d exceeds supply %d", p.MinStakeMilli, p.SupplyMilli)
	}
	return nil
}

// Genesis is block 0 in all but name: params plus the full initial
// allocation, signed by the genesis signer. The first real block is
// height 1 and chains to the genesis hash. Allocations must sum to
// exactly Params.SupplyMilli — that sum is the entire mint, ever.
type Genesis struct {
	Version     int               `json:"version"`
	Params      Params            `json:"params"`
	Allocations map[string]uint64 `json:"allocations"` // pubkey hex -> milli-bonds
	Timestamp   int64             `json:"timestamp"`   // epoch ms
	Signer      string            `json:"signer"`      // hex Ed25519 public key
	Signature   string            `json:"signature"`   // hex
}

// NewGenesis builds and signs a genesis with the given allocations.
func NewGenesis(params Params, allocations map[string]uint64, timestamp int64, signer *p2psaves.Identity) (*Genesis, error) {
	if signer == nil {
		return nil, fmt.Errorf("chain: genesis signer is nil")
	}
	g := &Genesis{
		Version:     FormatVersion,
		Params:      params,
		Allocations: allocations,
		Timestamp:   timestamp,
		Signer:      signer.PublicHex(),
	}
	if err := g.validateUnsigned(); err != nil {
		return nil, err
	}
	data, err := g.SigningBytes()
	if err != nil {
		return nil, err
	}
	g.Signature = hex.EncodeToString(signer.Sign(data))
	return g, nil
}

// DefaultGenesis builds a genesis with DefaultParams and the entire
// supply allocated to one named faucet/operator pubkey. Distribution
// from there is ordinary signed transfers.
func DefaultGenesis(faucetPubHex string, timestamp int64, signer *p2psaves.Identity) (*Genesis, error) {
	params := DefaultParams()
	return NewGenesis(params, map[string]uint64{faucetPubHex: params.SupplyMilli}, timestamp, signer)
}

func (g *Genesis) validateUnsigned() error {
	if g.Version != FormatVersion {
		return fmt.Errorf("chain: genesis version %d, want %d", g.Version, FormatVersion)
	}
	if err := g.Params.Validate(); err != nil {
		return err
	}
	if g.Timestamp <= 0 {
		return fmt.Errorf("chain: genesis timestamp must be positive")
	}
	if _, err := canonicalPubHex(g.Signer); err != nil {
		return fmt.Errorf("chain: genesis signer: %w", err)
	}
	if len(g.Allocations) == 0 {
		return fmt.Errorf("chain: genesis has no allocations")
	}
	var sum uint64
	for pub, amount := range g.Allocations {
		if _, err := canonicalPubHex(pub); err != nil {
			return fmt.Errorf("chain: genesis allocation key: %w", err)
		}
		if amount == 0 {
			return fmt.Errorf("chain: genesis allocation for %s is zero", pub)
		}
		var carry uint64
		sum, carry = bits.Add64(sum, amount, 0)
		if carry != 0 {
			return fmt.Errorf("chain: genesis allocations overflow")
		}
	}
	if sum != g.Params.SupplyMilli {
		return fmt.Errorf("chain: genesis allocations sum to %d, supply is %d", sum, g.Params.SupplyMilli)
	}
	return nil
}

// Validate checks the genesis fully, including the signer signature.
func (g *Genesis) Validate() error {
	if err := g.validateUnsigned(); err != nil {
		return err
	}
	data, err := g.SigningBytes()
	if err != nil {
		return err
	}
	return verifyHex(g.Signer, data, g.Signature)
}

// SigningBytes is the canonical byte string the genesis signer
// signs: the genesis JSON with the signature blanked.
func (g *Genesis) SigningBytes() ([]byte, error) {
	clone := *g
	clone.Signature = ""
	return json.Marshal(&clone)
}

// Hash is the genesis identity the first block chains to: hex
// SHA-256 of the canonical signed form.
func (g *Genesis) Hash() (string, error) {
	data, err := json.Marshal(g)
	if err != nil {
		return "", err
	}
	return hashHex(data), nil
}

// Tx is one signed state transition. Amounts are milli-bonds.
// Nonce is per-sender sequential starting at 0; a replayed or
// skipped nonce is rejected. To is set only for transfers;
// stake/unstake move between the sender's own balance and stake.
type Tx struct {
	Kind        TxKind `json:"kind"`
	From        string `json:"from"` // hex Ed25519 public key
	To          string `json:"to,omitempty"`
	AmountMilli uint64 `json:"amountMilli"`
	Nonce       uint64 `json:"nonce"`
	Signature   string `json:"signature"` // hex, by From
}

// TransferTx builds an unsigned transfer; sign it with SignTx.
func TransferTx(from, to string, amountMilli, nonce uint64) Tx {
	return Tx{Kind: TxTransfer, From: from, To: to, AmountMilli: amountMilli, Nonce: nonce}
}

// StakeTx builds an unsigned stake (balance -> stake).
func StakeTx(from string, amountMilli, nonce uint64) Tx {
	return Tx{Kind: TxStake, From: from, AmountMilli: amountMilli, Nonce: nonce}
}

// UnstakeTx builds an unsigned unstake (stake -> balance). Phase 1
// has no unbonding period; see docs/BLOCKCHAIN.md gaps.
func UnstakeTx(from string, amountMilli, nonce uint64) Tx {
	return Tx{Kind: TxUnstake, From: from, AmountMilli: amountMilli, Nonce: nonce}
}

// SigningBytes is the canonical byte string From signs.
func (tx *Tx) SigningBytes() ([]byte, error) {
	clone := *tx
	clone.Signature = ""
	return json.Marshal(&clone)
}

// Hash is the tx identity: hex SHA-256 of the canonical signed form.
func (tx *Tx) Hash() (string, error) {
	data, err := json.Marshal(tx)
	if err != nil {
		return "", err
	}
	return hashHex(data), nil
}

// SignTx signs tx in place with id. An empty From is filled from id;
// a From that does not match id is an error, never silently fixed.
func SignTx(id *p2psaves.Identity, tx *Tx) error {
	if id == nil || tx == nil {
		return fmt.Errorf("chain: SignTx needs an identity and a tx")
	}
	if tx.From == "" {
		tx.From = id.PublicHex()
	} else if tx.From != id.PublicHex() {
		return fmt.Errorf("chain: tx from %s does not match signer %s", tx.From, id.PublicHex())
	}
	data, err := tx.SigningBytes()
	if err != nil {
		return err
	}
	tx.Signature = hex.EncodeToString(id.Sign(data))
	return nil
}

// VerifySignature checks the tx signature against From. It does not
// check nonce, balance or kind — that is state validation.
func (tx *Tx) VerifySignature() error {
	data, err := tx.SigningBytes()
	if err != nil {
		return err
	}
	return verifyHex(tx.From, data, tx.Signature)
}

// Block is one proposer-signed batch of txs. StateRoot is the
// canonical hash of the state after applying Txs (see
// State.StateRoot); validators recompute it and reject mismatches,
// so a proposer cannot smuggle a state the txs do not produce.
type Block struct {
	Version   int    `json:"version"`
	Height    uint64 `json:"height"`
	PrevHash  string `json:"prevHash"`  // hex hash of previous block, genesis hash at height 1
	Timestamp int64  `json:"timestamp"` // epoch ms, non-decreasing along the chain
	Proposer  string `json:"proposer"`  // hex Ed25519 public key
	Txs       []Tx   `json:"txs"`
	StateRoot string `json:"stateRoot"` // hex
	Signature string `json:"signature"` // hex, by Proposer
}

// normalized returns a copy with nil Txs as an empty slice, so the
// canonical form does not depend on how the block was constructed.
func (b *Block) normalized() Block {
	clone := *b
	if clone.Txs == nil {
		clone.Txs = []Tx{}
	}
	return clone
}

// SigningBytes is the canonical byte string the proposer signs.
func (b *Block) SigningBytes() ([]byte, error) {
	clone := b.normalized()
	clone.Signature = ""
	return json.Marshal(&clone)
}

// Hash is the block identity the next block chains to: hex SHA-256
// of the canonical signed form.
func (b *Block) Hash() (string, error) {
	clone := b.normalized()
	data, err := json.Marshal(&clone)
	if err != nil {
		return "", err
	}
	return hashHex(data), nil
}

// SignBlock signs b in place with id, with the same From-matching
// rule as SignTx applied to Proposer.
func SignBlock(id *p2psaves.Identity, b *Block) error {
	if id == nil || b == nil {
		return fmt.Errorf("chain: SignBlock needs an identity and a block")
	}
	if b.Proposer == "" {
		b.Proposer = id.PublicHex()
	} else if b.Proposer != id.PublicHex() {
		return fmt.Errorf("chain: block proposer %s does not match signer %s", b.Proposer, id.PublicHex())
	}
	data, err := b.SigningBytes()
	if err != nil {
		return err
	}
	b.Signature = hex.EncodeToString(id.Sign(data))
	return nil
}

// VerifySignature checks the block signature against Proposer.
func (b *Block) VerifySignature() error {
	data, err := b.SigningBytes()
	if err != nil {
		return err
	}
	return verifyHex(b.Proposer, data, b.Signature)
}

func hashHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// canonicalPubHex parses a pubkey hex string and requires it to be
// in canonical form (lowercase, no whitespace), so one account has
// exactly one spelling everywhere it appears as a map key.
func canonicalPubHex(s string) (ed25519.PublicKey, error) {
	pub, err := p2psaves.ParsePublicHex(s)
	if err != nil {
		return nil, err
	}
	if hex.EncodeToString(pub) != s {
		return nil, fmt.Errorf("chain: pubkey %q is not canonical lowercase hex", s)
	}
	return pub, nil
}

// verifyHex checks a hex Ed25519 signature by the canonical hex
// pubkey over msg. Signatures must also be canonical lowercase hex.
func verifyHex(pubHex string, msg []byte, sigHex string) error {
	pub, err := canonicalPubHex(pubHex)
	if err != nil {
		return err
	}
	sig, err := hex.DecodeString(sigHex)
	if err != nil || len(sig) != ed25519.SignatureSize || hex.EncodeToString(sig) != sigHex {
		return fmt.Errorf("chain: signature by %s is not canonical hex Ed25519", pubHex)
	}
	if !ed25519.Verify(pub, msg, sig) {
		return fmt.Errorf("chain: bad signature by %s", pubHex)
	}
	return nil
}

// validHashHex reports whether s is a canonical hex SHA-256 hash.
func validHashHex(s string) bool {
	if len(s) != sha256.Size*2 || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

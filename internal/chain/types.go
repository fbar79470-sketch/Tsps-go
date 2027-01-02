// Package chain is the stake-based bond chain for osrs-go-server
// (see docs/BLOCKCHAIN.md and docs/BLOCKCHAIN_CENSUS.md): Phase 1
// chain core (genesis, transfers, stake/unstake, block validation,
// fork choice, persistence), Phase 2 anchors, proofs, fee escrow,
// verifier assignment and replay logic, Phase 3 gossip sync,
// fetch-by-hash and peer exchange (node.go), and Phase 4 the bond
// bridge (bridge.go) plus server wiring in cmd/server, and Phase 5
// challenges/slashing, unbonding and admin status views.
//
// Fixed genesis supply of milli-bonds (1 bond = 1000 milli-bonds),
// no minting after genesis. Off by default: the server wiring
// (cmd/server/chainwiring.go) only runs with --chain / CHAIN=1, and
// nothing here runs unless a caller constructs a Chain/Node (and,
// for proofs, a Verifier) and serves it itself.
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

// TxKind identifies a transaction.
type TxKind string

const (
	TxTransfer     TxKind = "transfer"
	TxStake        TxKind = "stake"
	TxUnstake      TxKind = "unstake"
	TxAnchor       TxKind = "anchor"
	TxProof        TxKind = "proof"
	TxExpireAnchor TxKind = "expire-anchor"
	// Phase 4 bond bridge kinds (see bridge.go): deposit credits
	// milli-bonds from the bridge reserve against burned in-game
	// bond items, withdraw debits whole bonds back to the reserve
	// and records a withdrawal claim, redeem marks a claim minted
	// in game so it can never mint twice.
	TxBridgeDeposit  TxKind = "bridge-deposit"
	TxBridgeWithdraw TxKind = "bridge-withdraw"
	TxBridgeRedeem   TxKind = "bridge-redeem"
	// Phase 5: a staked verifier counters a proof outcome with a
	// bonded vote; quorum or post-window settlement slashes the
	// losing side (see anchor.go / state.go settleAnchor).
	TxChallenge TxKind = "challenge"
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
	// AssignmentK is how many staked verifiers are assigned to each
	// anchor (Phase 2). Zero means DefaultAssignmentK, so a Phase 1
	// genesis JSON (which has no such field) keeps its hash and
	// signature and simply takes the defaults.
	AssignmentK uint64 `json:"assignmentK,omitempty"`
	// ClaimWindowBlocks is how many blocks after anchor inclusion
	// only the assigned verifiers may proof it; after that any
	// staked verifier may. Zero means DefaultClaimWindowBlocks.
	ClaimWindowBlocks uint64 `json:"claimWindowBlocks,omitempty"`
	// AnchorExpiryBlocks is the height offset from anchor inclusion
	// at which an unproofed, undisputed anchor may be expired for a
	// fee refund minus burn. Zero means DefaultAnchorExpiryBlocks.
	AnchorExpiryBlocks uint64 `json:"anchorExpiryBlocks,omitempty"`
	// BridgeOperator is the hex Ed25519 pubkey whose countersignature
	// authorizes bridge deposit/withdraw txs and whose balance is the
	// bridge reserve (Phase 4, bridge.go). Empty means the genesis
	// signer, so a Phase 1-3 genesis keeps its hash and simply takes
	// the signer as operator. The operator is trusted: its
	// countersignature attests that in-game bond items were burned
	// (deposit) or will be minted (withdraw); the chain cannot see
	// the game. Use a dedicated operator key funded as the reserve.
	BridgeOperator string `json:"bridgeOperator,omitempty"`
	// ChallengeWindowBlocks is how many blocks after a proof height
	// challenges may land (Phase 5). Zero means
	// DefaultChallengeWindowBlocks, so a Phase 1-4 genesis keeps its
	// hash and takes the default.
	ChallengeWindowBlocks uint64 `json:"challengeWindowBlocks,omitempty"`
	// SlashBps is the fraction of a losing voter's stake+unbonding
	// slashed at anchor settlement, in basis points. Zero means
	// DefaultSlashBps (5000 = 50%); a genesis that wants no slashing
	// cannot spell 0 — use 1 bp for near-zero.
	SlashBps uint64 `json:"slashBps,omitempty"`
	// UnbondingBlocks is the delay between unstake and the milli
	// returning to balance (Phase 5). Zero means
	// DefaultUnbondingBlocks.
	UnbondingBlocks uint64 `json:"unbondingBlocks,omitempty"`
}

// Phase 2 assignment / window defaults (documented in
// docs/BLOCKCHAIN.md). They are genesis Params like the rest; the
// constants are what a zero Params field means.
const (
	DefaultAssignmentK           = 3
	DefaultClaimWindowBlocks     = 20
	DefaultAnchorExpiryBlocks    = 200
	DefaultChallengeWindowBlocks = 100
	DefaultSlashBps              = 5000
	DefaultUnbondingBlocks       = 100
)

// AssignmentKOrDefault, ClaimWindowOrDefault and ExpiryOrDefault
// resolve the zero-means-default Params fields above.
func (p Params) AssignmentKOrDefault() uint64 {
	if p.AssignmentK == 0 {
		return DefaultAssignmentK
	}
	return p.AssignmentK
}

func (p Params) ClaimWindowOrDefault() uint64 {
	if p.ClaimWindowBlocks == 0 {
		return DefaultClaimWindowBlocks
	}
	return p.ClaimWindowBlocks
}

func (p Params) ExpiryOrDefault() uint64 {
	if p.AnchorExpiryBlocks == 0 {
		return DefaultAnchorExpiryBlocks
	}
	return p.AnchorExpiryBlocks
}

// ChallengeWindowOrDefault, SlashBpsOrDefault and
// UnbondingOrDefault resolve the Phase 5 zero-means-default fields.
func (p Params) ChallengeWindowOrDefault() uint64 {
	if p.ChallengeWindowBlocks == 0 {
		return DefaultChallengeWindowBlocks
	}
	return p.ChallengeWindowBlocks
}

func (p Params) SlashBpsOrDefault() uint64 {
	if p.SlashBps == 0 {
		return DefaultSlashBps
	}
	return p.SlashBps
}

func (p Params) UnbondingOrDefault() uint64 {
	if p.UnbondingBlocks == 0 {
		return DefaultUnbondingBlocks
	}
	return p.UnbondingBlocks
}

// DefaultParams returns the approved policy defaults: 1,000,000
// bonds total, 10 milli minimum anchor fee, 10% burn, 1000 milli
// (1 bond) minimum stake, finality depth 6, and the Phase 2
// assignment defaults (k=3, 20-block claim window, 200-block
// anchor expiry).
func DefaultParams() Params {
	return Params{
		SupplyMilli:           1_000_000 * MilliPerBond,
		MinAnchorFeeMilli:     10,
		BurnBps:               1000,
		MinStakeMilli:         1000,
		FinalityDepth:         6,
		AssignmentK:           DefaultAssignmentK,
		ClaimWindowBlocks:     DefaultClaimWindowBlocks,
		AnchorExpiryBlocks:    DefaultAnchorExpiryBlocks,
		ChallengeWindowBlocks: DefaultChallengeWindowBlocks,
		SlashBps:              DefaultSlashBps,
		UnbondingBlocks:       DefaultUnbondingBlocks,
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
	if p.AssignmentK > 10_000 {
		return fmt.Errorf("chain: assignmentK %d is absurd", p.AssignmentK)
	}
	if p.ClaimWindowBlocks > 10_000_000 || p.AnchorExpiryBlocks > 10_000_000 {
		return fmt.Errorf("chain: claim window / anchor expiry %d/%d blocks is absurd",
			p.ClaimWindowBlocks, p.AnchorExpiryBlocks)
	}
	if p.SlashBps > 10_000 {
		return fmt.Errorf("chain: slashBps %d exceeds 10000", p.SlashBps)
	}
	if p.ChallengeWindowBlocks > 10_000_000 || p.UnbondingBlocks > 10_000_000 {
		return fmt.Errorf("chain: challenge window / unbonding %d/%d blocks is absurd",
			p.ChallengeWindowBlocks, p.UnbondingBlocks)
	}
	if p.BridgeOperator != "" {
		if _, err := canonicalPubHex(p.BridgeOperator); err != nil {
			return fmt.Errorf("chain: bridgeOperator: %w", err)
		}
	}
	if p.ExpiryOrDefault() <= p.ClaimWindowOrDefault() {
		return fmt.Errorf("chain: anchor expiry %d must exceed claim window %d",
			p.ExpiryOrDefault(), p.ClaimWindowOrDefault())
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
//
// Phase 2 fields (all omitempty, after Nonce): anchor txs set the
// Account..ClaimedStateRoot group and carry the fee in AmountMilli;
// proof txs set AnchorID/ReproducedStateRoot/ViolationCount with a
// zero amount; expire-anchor sets only AnchorID, zero amount. The
// omitempty placement keeps Phase 1 transfer/stake/unstake canonical
// bytes — and therefore their signatures and hashes — byte-identical
// to Phase 1. Validation rejects fields set outside their kind, so
// the canonical form has exactly one meaning per kind.
type Tx struct {
	Kind        TxKind `json:"kind"`
	From        string `json:"from"` // hex Ed25519 public key
	To          string `json:"to,omitempty"`
	AmountMilli uint64 `json:"amountMilli"`
	Nonce       uint64 `json:"nonce"`

	// Anchor fields (TxAnchor only). Account/Profile/EnvelopeSeq
	// identify the p2psaves envelope being anchored; EnvelopeHash
	// and LogHead/LogLen bind the exact bundle; ClaimedStateRoot is
	// the payer's ReplayStateRoot claim a verifier reproduces.
	Account          string `json:"account,omitempty"` // normalized username
	Profile          string `json:"profile,omitempty"` // persist profile
	EnvelopeSeq      uint64 `json:"envelopeSeq,omitempty"`
	EnvelopeHash     string `json:"envelopeHash,omitempty"` // hex hash
	LogHead          string `json:"logHead,omitempty"`      // hex hash, "" iff LogLen 0
	LogLen           uint64 `json:"logLen,omitempty"`
	ClaimedStateRoot string `json:"claimedStateRoot,omitempty"` // hex hash

	// Proof / expire fields. AnchorID is the anchor tx hash (see
	// AnchorID). ReproducedStateRoot and ViolationCount are the
	// verifier's replay outcome (TxProof only).
	AnchorID            string `json:"anchorId,omitempty"`
	ReproducedStateRoot string `json:"reproducedStateRoot,omitempty"`
	ViolationCount      uint64 `json:"violationCount,omitempty"`

	// Bridge fields (Phase 4, bridge.go). Deposit/withdraw set
	// Account (the in-game username, shared with anchor), BondCount
	// (whole bond items; AmountMilli must equal BondCount*1000) and
	// OperatorSignature (the bridge operator's countersignature over
	// OperatorSigningBytes). Deposit also sets BridgeID, a unique
	// anti-replay deposit id; redeem sets only BridgeID, the
	// withdrawal claim id (the withdraw tx hash) it marks minted,
	// and is signed by the operator as From with no countersignature.
	BondCount         uint64 `json:"bondCount,omitempty"`
	BridgeID          string `json:"bridgeId,omitempty"`
	OperatorSignature string `json:"operatorSignature,omitempty"`

	Signature string `json:"signature"` // hex, by From
}

// AnchorRequest is the anchor payload for AnchorTx: the envelope
// identity plus the claimed replay root. FeeMilli is escrowed from
// the payer (Tx.From) on inclusion.
type AnchorRequest struct {
	Account          string
	Profile          string
	EnvelopeSeq      uint64
	EnvelopeHash     string
	LogHead          string
	LogLen           uint64
	ClaimedStateRoot string
	FeeMilli         uint64
}

// AnchorTx builds an unsigned anchor; sign it with SignTx. The
// anchor's identity once signed is AnchorID(tx).
func AnchorTx(from string, req AnchorRequest, nonce uint64) Tx {
	return Tx{
		Kind: TxAnchor, From: from, AmountMilli: req.FeeMilli, Nonce: nonce,
		Account: req.Account, Profile: req.Profile, EnvelopeSeq: req.EnvelopeSeq,
		EnvelopeHash: req.EnvelopeHash, LogHead: req.LogHead, LogLen: req.LogLen,
		ClaimedStateRoot: req.ClaimedStateRoot,
	}
}

// ProofTx builds an unsigned proof for anchorID: the verifier's
// reproduced replay root and violation count. Zero amount — the fee
// comes out of the anchor's escrow, not the verifier.
func ProofTx(from, anchorID, reproducedStateRoot string, violationCount, nonce uint64) Tx {
	return Tx{
		Kind: TxProof, From: from, Nonce: nonce,
		AnchorID: anchorID, ReproducedStateRoot: reproducedStateRoot,
		ViolationCount: violationCount,
	}
}

// ExpireAnchorTx builds an unsigned expiry for anchorID. Anyone may
// send it once the anchor is past its expiry height; the refund
// (fee minus burn) goes to the anchor payer, not the sender.
func ExpireAnchorTx(from, anchorID string, nonce uint64) Tx {
	return Tx{Kind: TxExpireAnchor, From: from, Nonce: nonce, AnchorID: anchorID}
}

// ChallengeTx builds an unsigned challenge (Phase 5): a staked
// verifier (not the payer, not the original prover) counters the
// proof outcome for anchorID with its own reproduced root and
// violation count, escrowing bondMilli (at least the minimum anchor
// fee) from its balance. The vote is valid iff the root equals the
// anchor's claimed root with zero violations. Settlement rules are
// in docs/BLOCKCHAIN.md Phase 5.
func ChallengeTx(from, anchorID, reproducedStateRoot string, violationCount, bondMilli, nonce uint64) Tx {
	return Tx{
		Kind: TxChallenge, From: from, AmountMilli: bondMilli, Nonce: nonce,
		AnchorID: anchorID, ReproducedStateRoot: reproducedStateRoot,
		ViolationCount: violationCount,
	}
}

// BridgeDepositTx builds an unsigned deposit: From (the player's
// chain account) claims bondCount in-game bond items burned for
// username account under unique deposit id bridgeID (hex hash).
// AmountMilli is bondCount*MilliPerBond, moved from the bridge
// reserve (the operator's balance) to From on inclusion. The
// operator must countersign (CountersignBridgeTx) before From signs
// with SignTx; validation rejects a deposit without a valid
// operator countersignature, a replayed bridgeID, or a reserve too
// small to cover it. No supply is minted: the reserve is a genesis
// allocation (or later transfers) the operator funds.
func BridgeDepositTx(from, account string, bondCount uint64, bridgeID string, nonce uint64) Tx {
	return Tx{
		Kind: TxBridgeDeposit, From: from, AmountMilli: bondCount * MilliPerBond,
		Nonce: nonce, Account: account, BondCount: bondCount, BridgeID: bridgeID,
	}
}

// BridgeWithdrawTx builds an unsigned withdraw: From debits
// bondCount whole bonds (AmountMilli = bondCount*MilliPerBond) back
// to the bridge reserve and records a withdrawal claim whose id is
// this tx's hash, authorizing the game side to mint bondCount bond
// items for username account exactly once (see BridgeRedeemTx).
// Operator countersignature required, as for deposits: it attests
// the operator will mint against the claim.
func BridgeWithdrawTx(from, account string, bondCount, nonce uint64) Tx {
	return Tx{
		Kind: TxBridgeWithdraw, From: from, AmountMilli: bondCount * MilliPerBond,
		Nonce: nonce, Account: account, BondCount: bondCount,
	}
}

// BridgeRedeemTx builds an unsigned redeem: the bridge operator
// (From) marks withdrawal claim claimID as minted in game. Zero
// amount, no countersignature — the operator signature as From is
// the authorization. A claim redeems at most once, ever.
func BridgeRedeemTx(operator, claimID string, nonce uint64) Tx {
	return Tx{Kind: TxBridgeRedeem, From: operator, Nonce: nonce, BridgeID: claimID}
}

// WithdrawalClaimID is a withdraw tx's claim identity: its tx hash.
func WithdrawalClaimID(tx Tx) (string, error) {
	if tx.Kind != TxBridgeWithdraw {
		return "", fmt.Errorf("chain: WithdrawalClaimID of %q tx, want bridge-withdraw", tx.Kind)
	}
	return tx.Hash()
}

// OperatorSigningBytes is the canonical byte string the bridge
// operator countersigns: the tx JSON with both signatures blanked.
// From then signs SigningBytes (which keeps the countersignature),
// so the player's signature covers the operator's commitment and
// neither can be transplanted onto a different tx.
func (tx *Tx) OperatorSigningBytes() ([]byte, error) {
	clone := *tx
	clone.Signature = ""
	clone.OperatorSignature = ""
	return json.Marshal(&clone)
}

// CountersignBridgeTx sets tx.OperatorSignature with the operator
// identity. Call before SignTx. It does not check that id is the
// genesis Params bridge operator — state validation does, against
// the chain's effective operator.
func CountersignBridgeTx(id *p2psaves.Identity, tx *Tx) error {
	if id == nil || tx == nil {
		return fmt.Errorf("chain: CountersignBridgeTx needs an identity and a tx")
	}
	if tx.Kind != TxBridgeDeposit && tx.Kind != TxBridgeWithdraw {
		return fmt.Errorf("chain: only bridge deposit/withdraw txs are countersigned, not %q", tx.Kind)
	}
	data, err := tx.OperatorSigningBytes()
	if err != nil {
		return err
	}
	tx.OperatorSignature = hex.EncodeToString(id.Sign(data))
	return nil
}

// VerifyOperatorSignature checks the countersignature against the
// given operator pubkey hex.
func (tx *Tx) VerifyOperatorSignature(operatorPubHex string) error {
	data, err := tx.OperatorSigningBytes()
	if err != nil {
		return err
	}
	if err := verifyHex(operatorPubHex, data, tx.OperatorSignature); err != nil {
		return fmt.Errorf("bridge operator countersignature: %w", err)
	}
	return nil
}

// AnchorID is an anchor tx's identity: its tx hash. It errors for
// non-anchor txs so a transfer hash can never be passed off as an
// anchor reference by mistake.
func AnchorID(tx Tx) (string, error) {
	if tx.Kind != TxAnchor {
		return "", fmt.Errorf("chain: AnchorID of %q tx, want anchor", tx.Kind)
	}
	return tx.Hash()
}

// TransferTx builds an unsigned transfer; sign it with SignTx.
func TransferTx(from, to string, amountMilli, nonce uint64) Tx {
	return Tx{Kind: TxTransfer, From: from, To: to, AmountMilli: amountMilli, Nonce: nonce}
}

// StakeTx builds an unsigned stake (balance -> stake).
func StakeTx(from string, amountMilli, nonce uint64) Tx {
	return Tx{Kind: TxStake, From: from, AmountMilli: amountMilli, Nonce: nonce}
}

// UnstakeTx builds an unsigned unstake: stake moves to an
// unbonding entry released to balance UnbondingBlocks later
// (Phase 5), slashable in the meantime.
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

package chain

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"
)

// AnchorStatus is an anchor's lifecycle state.
//
//	open ──proof, root matches, no violations──▶ proofed (fee paid out)
//	open ──proof, mismatch or violations───────▶ disputed (escrow held)
//	open ──expire at/after expiry height───────▶ expired (fee refunded)
//	proofed/disputed ──challenge quorum or post-window settle──▶
//	    proofed (final valid, SettledHeight set) or invalid
//
// Phase 5: proofed and disputed are challengeable for
// ChallengeWindowBlocks after the proof height. Settlement (by
// quorum at a challenge tx, or permissionlessly via expire-anchor
// after the window) is final: final-valid stays proofed with
// SettledHeight set, final-invalid becomes AnchorInvalid. Expired
// and invalid are terminal, as is a settled proofed anchor.
type AnchorStatus string

const (
	AnchorOpen     AnchorStatus = "open"
	AnchorProofed  AnchorStatus = "proofed"
	AnchorDisputed AnchorStatus = "disputed"
	AnchorExpired  AnchorStatus = "expired"
	// AnchorInvalid is final-invalid after challenge settlement:
	// the claimed root was voted not reproduced (or violations
	// confirmed). The payer was refunded fee-minus-burn (from
	// escrow, or clawed back from the prover when the proof had
	// already paid out).
	AnchorInvalid AnchorStatus = "invalid"
)

// Challenge is one bonded counter-vote against a proof outcome
// (Phase 5), recorded in inclusion order. The vote is valid iff
// ReproducedStateRoot equals the anchor's claimed root and
// ViolationCount is zero. BondMilli is escrowed until settlement:
// refunded to winning challengers, burned for losing ones.
type Challenge struct {
	Challenger          string `json:"challenger"`
	ReproducedStateRoot string `json:"reproducedStateRoot"`
	ViolationCount      uint64 `json:"violationCount,omitempty"`
	BondMilli           uint64 `json:"bondMilli"`
	Height              uint64 `json:"height"`
}

// Valid reports whether this challenge votes the anchor valid.
func (ch Challenge) Valid(anchor *Anchor) bool {
	return ch.ViolationCount == 0 && ch.ReproducedStateRoot == anchor.ClaimedStateRoot
}

// Anchor is the on-chain record of one anchored envelope bundle,
// created by a TxAnchor and mutated only by proof/expire txs. It is
// part of chain state: it is rebuilt by block replay (nothing about
// anchors is persisted separately) and covered by the state root.
type Anchor struct {
	ID               string `json:"id"`    // anchor tx hash
	Payer            string `json:"payer"` // hex pubkey that escrowed the fee
	Account          string `json:"account"`
	Profile          string `json:"profile"`
	EnvelopeSeq      uint64 `json:"envelopeSeq"`
	EnvelopeHash     string `json:"envelopeHash"`
	LogHead          string `json:"logHead,omitempty"`
	LogLen           uint64 `json:"logLen,omitempty"`
	ClaimedStateRoot string `json:"claimedStateRoot"`
	FeeMilli         uint64 `json:"feeMilli"`
	// EscrowMilli is the fee still locked for this anchor: FeeMilli
	// while open or disputed, 0 once proofed or expired. The sum
	// over all anchors is State.EscrowMilli, which supply
	// conservation counts.
	EscrowMilli    uint64 `json:"escrowMilli"`
	IncludedHeight uint64 `json:"includedHeight"`
	// Assigned is the verifier snapshot taken at inclusion (see
	// AssignedVerifiers); later stake changes do not rewrite it.
	Assigned []string     `json:"assigned,omitempty"`
	Status   AnchorStatus `json:"status"`

	// Proof outcome, set by the proof tx that proofed or disputed
	// the anchor. Empty/zero while open or expired.
	Prover              string `json:"prover,omitempty"`
	ReproducedStateRoot string `json:"reproducedStateRoot,omitempty"`
	ViolationCount      uint64 `json:"violationCount,omitempty"`
	// ResolvedHeight is the block height of the proof or expiry
	// that moved the anchor out of open. Zero while open. For a
	// proofed/disputed anchor it is the proof height the challenge
	// window is measured from.
	ResolvedHeight uint64 `json:"resolvedHeight,omitempty"`

	// Phase 5 challenge state, all omitempty so a pre-Phase-5
	// anchor record encodes (and roots) exactly as before.
	// Challenges are the bonded counter-votes in inclusion order;
	// ChallengeEscrowMilli is their bonds still escrowed (the sum
	// of BondMilli until settlement, then 0); SettledHeight is the
	// height challenge settlement finalized the anchor (0 while
	// still challengeable).
	Challenges           []Challenge `json:"challenges,omitempty"`
	ChallengeEscrowMilli uint64      `json:"challengeEscrowMilli,omitempty"`
	SettledHeight        uint64      `json:"settledHeight,omitempty"`
}

// clone returns a deep copy (the Assigned slice is not shared).
func (a *Anchor) clone() Anchor {
	out := *a
	out.Assigned = append([]string(nil), a.Assigned...)
	out.Challenges = append([]Challenge(nil), a.Challenges...)
	return out
}

// ProverValid reports the original proof's vote: valid iff the
// reproduced root equalled the claim with no violations (exactly
// the condition that proofed rather than disputed the anchor).
func (a *Anchor) ProverValid() bool {
	return a.Prover != "" && a.ViolationCount == 0 &&
		a.ReproducedStateRoot == a.ClaimedStateRoot
}

// VoteCounts returns (valid, invalid) votes: the original proof
// plus every challenge, one vote per voter.
func (a *Anchor) VoteCounts() (valid, invalid uint64) {
	if a.Prover != "" {
		if a.ProverValid() {
			valid++
		} else {
			invalid++
		}
	}
	for _, ch := range a.Challenges {
		if ch.Valid(a) {
			valid++
		} else {
			invalid++
		}
	}
	return valid, invalid
}

// ChallengeWindowEnd is the last height a challenge may land:
// proof height + ChallengeWindowBlocks. Settlement via
// expire-anchor is permissionless from the next height.
func (a *Anchor) ChallengeWindowEnd(params Params) uint64 {
	return a.ResolvedHeight + params.ChallengeWindowOrDefault()
}

// Quorum is the vote count a side needs to settle at a challenge
// tx: a majority of the assigned k plus the prover,
// ceil((k+1)/2). With fewer than 2 assigned there is no quorum
// (0): a single challenge cannot auto-resolve and settlement
// waits for the window to end.
func (a *Anchor) Quorum() uint64 {
	k := uint64(len(a.Assigned))
	if k < 2 {
		return 0
	}
	return (k + 2) / 2 // ceil((k+1)/2)
}

// IsAssigned reports whether pub is in the inclusion snapshot.
func (a *Anchor) IsAssigned(pub string) bool {
	for _, assigned := range a.Assigned {
		if assigned == pub {
			return true
		}
	}
	return false
}

// ClaimWindowEnd is the last block height at which only assigned
// verifiers may proof this anchor. Proofs must land in a block
// after inclusion; assigned-only heights are
// IncludedHeight+1 .. IncludedHeight+ClaimWindowBlocks, and any
// staked verifier (except the payer) may proof from the next block
// until the expiry height.
func (a *Anchor) ClaimWindowEnd(params Params) uint64 {
	return a.IncludedHeight + params.ClaimWindowOrDefault()
}

// ExpiryHeight is the first block height at which an open anchor
// may be expired. Proofs must land strictly before it, so proof
// and expiry never race inside one block height: the last proof
// height is ExpiryHeight-1.
func (a *Anchor) ExpiryHeight(params Params) uint64 {
	return a.IncludedHeight + params.ExpiryOrDefault()
}

// AssignedVerifiers deterministically selects up to
// Params.AssignmentKOrDefault verifiers for an anchor from the
// staked set snapshot passed in (pubkey hex -> stake milli).
//
// Eligibility: stake >= Params.MinStakeMilli, and never the payer —
// a payer proofing its own anchor would defeat verification, so
// the payer is excluded from assignment and from proofing alike.
// Selection is stake-weighted sampling without replacement: each
// round hashes (anchorID, round) to a point in the remaining total
// stake and walks the pubkey-sorted eligible set to that point.
// Weighting by stake (not identity count) means splitting stake
// across Sybil identities does not raise selection odds beyond the
// min-stake threshold effect. The result is a pure function of
// (anchorID, payer, stakes, params), so every node replaying the
// anchor block computes the identical assignment; state stores it
// anyway so later stake changes cannot rewrite history.
//
// Known limit: the seed is the anchor tx hash, which the payer
// knows before inclusion, so a payer can grind tx fields (fee,
// nonce, claimed root) to favour a colluding verifier. The burn
// makes a wash loop net-negative and k=3 with an open-claim window
// bounds the damage; seeding from a future block hash instead is
// a Phase 5 hardening option (it would delay assignment knowledge
// by a block). Documented in docs/BLOCKCHAIN.md.
func AssignedVerifiers(anchorID, payer string, stakes map[string]uint64, params Params) []string {
	var eligible []string
	for pub, stake := range stakes {
		if pub == payer || stake < params.MinStakeMilli {
			continue
		}
		eligible = append(eligible, pub)
	}
	sort.Strings(eligible)
	k := int(params.AssignmentKOrDefault())
	if k > len(eligible) {
		k = len(eligible)
	}
	remaining := append([]string(nil), eligible...)
	var assigned []string
	for round := 0; round < k; round++ {
		var total uint64
		for _, pub := range remaining {
			total += stakes[pub]
		}
		if total == 0 {
			break
		}
		seed := sha256.Sum256([]byte(fmt.Sprintf("chain:assign:%s:%d", anchorID, round)))
		point := binary.BigEndian.Uint64(seed[:8]) % total
		var cumulative uint64
		picked := len(remaining) - 1
		for i, pub := range remaining {
			cumulative += stakes[pub]
			if point < cumulative {
				picked = i
				break
			}
		}
		assigned = append(assigned, remaining[picked])
		remaining = append(remaining[:picked], remaining[picked+1:]...)
	}
	return assigned
}

// burnFor is the burned slice of a fee: floor(fee * BurnBps /
// 10000). Rounding favours the verifier on payout and the payer on
// refund by less than one milli-bond. The quotient/remainder split
// keeps the arithmetic exact without overflow for any fee.
func burnFor(feeMilli uint64, params Params) uint64 {
	return bpsOf(feeMilli, params.BurnBps)
}

// bpsOf is floor(amount * bps / 10000), exact without overflow.
func bpsOf(amount, bps uint64) uint64 {
	return amount/10_000*bps + amount%10_000*bps/10_000
}

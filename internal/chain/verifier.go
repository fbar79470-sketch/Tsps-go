package chain

import (
	"encoding/json"
	"fmt"
	"sort"

	"osrs-go-server/internal/p2psaves"
)

// This file is the Phase 2 verifier logic: reproducing an anchored
// bundle's replay state root, building anchors for bundles, and
// scanning a chain for open anchors this verifier may proof.
// There is no networking here — bundles arrive through the
// BundleFetcher interface; Phase 3 gossip supplies a real fetcher
// and a daemon loop around Scan. Nothing runs unless constructed.

// InvalidBundleRoot is the reproduced root a proof carries when
// the fetched bundle cannot even be replayed (broken log chain,
// bad signatures, untrusted signer): there is no replayed state to
// root, so the proof disputes the anchor with this sentinel root
// and a violation count of at least 1. It can never equal an
// honest claimed root in practice, and if a payer claimed it, the
// violation count still disputes the anchor.
var InvalidBundleRoot = hashHex([]byte("chain: invalid bundle, no replayed state"))

// replayStateEncoding is the canonical form ReplayStateRoot hashes.
// Zero-valued entries are dropped and every map becomes a sorted
// slice, so semantically equal replay states root equally however
// their maps were populated.
type replayStateEncoding struct {
	XP              []replayXPEntry    `json:"xp"`
	Items           []replayItemEntry  `json:"items"`
	Quests          []replayQuestEntry `json:"quests"`
	CompletedQuests []string           `json:"completedQuests"`
	Trades          []replayTrade      `json:"trades"`
	CheckpointSeq   uint64             `json:"checkpointSeq"`
	CheckpointHash  string             `json:"checkpointHash"`
}

type replayXPEntry struct {
	Skill int   `json:"skill"`
	XP    int64 `json:"xp"`
}

type replayItemEntry struct {
	ID     int   `json:"id"`
	Amount int64 `json:"amount"`
}

type replayQuestEntry struct {
	Key   string `json:"key"`
	Stage int    `json:"stage"`
}

type replayTrade struct {
	TradeID      string               `json:"tradeId"`
	Counterparty string               `json:"counterparty"`
	Gave         []p2psaves.ItemStack `json:"gave"`
	Received     []p2psaves.ItemStack `json:"received"`
}

// ReplayStateRoot is the canonical hash of a p2psaves replay state:
// XP per skill, item totals, quest stages, completed quests, trade
// attributions (in log order, stacks sorted by item id) and the
// last checkpoint binding. This is the root an anchor claims and a
// proof reproduces; both sides must compute it through this
// function over p2psaves.Replay output for the comparison to mean
// anything.
func ReplayStateRoot(st *p2psaves.State) (string, error) {
	if st == nil {
		return "", fmt.Errorf("chain: ReplayStateRoot of nil state")
	}
	enc := replayStateEncoding{
		XP: []replayXPEntry{}, Items: []replayItemEntry{},
		Quests: []replayQuestEntry{}, CompletedQuests: []string{},
		Trades:         []replayTrade{},
		CheckpointSeq:  st.CheckpointSeq,
		CheckpointHash: st.CheckpointHash,
	}
	for skill, xp := range st.XP {
		if xp != 0 {
			enc.XP = append(enc.XP, replayXPEntry{Skill: skill, XP: xp})
		}
	}
	sort.Slice(enc.XP, func(i, j int) bool { return enc.XP[i].Skill < enc.XP[j].Skill })
	for id, amount := range st.Items {
		if amount != 0 {
			enc.Items = append(enc.Items, replayItemEntry{ID: id, Amount: amount})
		}
	}
	sort.Slice(enc.Items, func(i, j int) bool { return enc.Items[i].ID < enc.Items[j].ID })
	for key, stage := range st.Quests {
		if stage != 0 {
			enc.Quests = append(enc.Quests, replayQuestEntry{Key: key, Stage: stage})
		}
	}
	sort.Slice(enc.Quests, func(i, j int) bool { return enc.Quests[i].Key < enc.Quests[j].Key })
	for key, done := range st.CompletedQuests {
		if done {
			enc.CompletedQuests = append(enc.CompletedQuests, key)
		}
	}
	sort.Strings(enc.CompletedQuests)
	for _, trade := range st.Trades {
		enc.Trades = append(enc.Trades, replayTrade{
			TradeID: trade.TradeID, Counterparty: trade.Counterparty,
			Gave: sortedStacks(trade.Gave), Received: sortedStacks(trade.Received),
		})
	}
	data, err := json.Marshal(&enc)
	if err != nil {
		return "", err
	}
	return hashHex(data), nil
}

func sortedStacks(stacks []p2psaves.ItemStack) []p2psaves.ItemStack {
	out := append([]p2psaves.ItemStack{}, stacks...)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Bundle is one anchored unit as a verifier fetches it: the
// envelope plus its full action log. (Distinct from
// p2psaves.Bundle, the gossip unit with envelope-chain
// intermediates; a verifier needs only the head envelope + log.)
type Bundle struct {
	Envelope *p2psaves.Envelope
	Events   []p2psaves.Event
}

// BundleFetcher supplies bundles for anchors. The anchor's account,
// profile, envelope seq and envelope hash are all passed so an
// implementation can fetch by whichever key it indexes (Phase 3
// gossip fetches by hash). Returning an error means "unavailable":
// Scan skips the anchor without proofing it, and expiry eventually
// refunds the payer — a verifier is never paid for a log it could
// not fetch, and never disputes an anchor it could not check.
type BundleFetcher interface {
	FetchBundle(account, profile string, envelopeSeq uint64, envelopeHash string) (*Bundle, error)
}

// BundleFetcherFunc adapts a plain function to BundleFetcher.
type BundleFetcherFunc func(account, profile string, envelopeSeq uint64, envelopeHash string) (*Bundle, error)

func (f BundleFetcherFunc) FetchBundle(account, profile string, envelopeSeq uint64, envelopeHash string) (*Bundle, error) {
	return f(account, profile, envelopeSeq, envelopeHash)
}

// AnchorForBundle builds and signs an anchor tx for a bundle,
// claiming the replay root of its log. The payer identity signs
// and pays the fee on inclusion; nonce is the payer's next chain
// nonce (Chain.Nonce).
//
// The envelope must already bind the log (LogHead/LogLen matching
// events), as the p2psaves node issues it; an envelope issued
// without a log head cannot anchor a log it does not name. Replay
// here verifies log signatures against the signers named in the
// bundle itself — that checks internal consistency, not trust:
// the claimed root is the payer's assertion, and each verifier
// re-checks the bundle against its own trust set before proofing.
// A bundle with rule violations still anchors (the proof will
// dispute it); a bundle whose log chain does not verify at all is
// an error, since it has no replayed root to claim.
func AnchorForBundle(envelope *p2psaves.Envelope, events []p2psaves.Event, feeMilli uint64, payer *p2psaves.Identity, nonce uint64) (Tx, error) {
	if envelope == nil {
		return Tx{}, fmt.Errorf("chain: AnchorForBundle needs an envelope")
	}
	if payer == nil {
		return Tx{}, fmt.Errorf("chain: AnchorForBundle needs a payer identity")
	}
	if envelope.LogLen != uint64(len(events)) {
		return Tx{}, fmt.Errorf("chain: envelope logLen %d, have %d events", envelope.LogLen, len(events))
	}
	if len(events) > 0 && envelope.LogHead != events[len(events)-1].Hash {
		return Tx{}, fmt.Errorf("chain: envelope logHead %s != log head %s", envelope.LogHead, events[len(events)-1].Hash)
	}
	if len(events) == 0 && envelope.LogHead != "" {
		return Tx{}, fmt.Errorf("chain: envelope names logHead %s but no events supplied", envelope.LogHead)
	}
	signers := []string{envelope.Signer}
	for _, ev := range events {
		signers = append(signers, ev.Signer)
	}
	trust, err := p2psaves.NewTrustSet(nil, signers)
	if err != nil {
		return Tx{}, fmt.Errorf("chain: bundle signers: %w", err)
	}
	st, _, err := p2psaves.Replay(events, trust, p2psaves.Rules{})
	if err != nil {
		return Tx{}, fmt.Errorf("chain: replaying bundle for anchor: %w", err)
	}
	root, err := ReplayStateRoot(st)
	if err != nil {
		return Tx{}, err
	}
	envelopeHash, err := envelope.Hash()
	if err != nil {
		return Tx{}, err
	}
	tx := AnchorTx(payer.PublicHex(), AnchorRequest{
		Account: envelope.Account, Profile: envelope.Profile,
		EnvelopeSeq: envelope.Seq, EnvelopeHash: envelopeHash,
		LogHead: envelope.LogHead, LogLen: envelope.LogLen,
		ClaimedStateRoot: root, FeeMilli: feeMilli,
	}, nonce)
	if err := SignTx(payer, &tx); err != nil {
		return Tx{}, err
	}
	return tx, nil
}

// Verifier is one staked verifier's proof-producing logic. Trust
// is the p2psaves signer allowlist bundles are checked against —
// a bundle signed outside it disputes the anchor, so the trust set
// must cover the worlds whose anchors this verifier proofs. Rules
// zero value takes the p2psaves defaults.
type Verifier struct {
	Identity *p2psaves.Identity
	Fetcher  BundleFetcher
	Trust    *p2psaves.TrustSet
	Rules    p2psaves.Rules
}

// Scan returns signed proof txs for every open anchor this
// verifier may proof in the next block (head height + 1): assigned
// to it during the claim window, or any open anchor once the
// window has passed — provided it is staked at least the minimum,
// is not the payer, and the anchor has not reached its expiry
// height. Anchors whose bundle cannot be fetched, or whose fetched
// bundle does not match the anchor (wrong account/profile/seq/
// hash/log binding — a fetcher serving the wrong data, not
// evidence against the anchor), are skipped silently; expiry
// handles anchors nobody can fetch.
//
// Each proof carries the reproduced ReplayStateRoot and the
// ValidateEnvelopeAndLog violation count; a bundle that fails
// validation outright (bad envelope/log signatures, untrusted
// signer) proofs with InvalidBundleRoot and at least one
// violation, disputing the anchor.
//
// Nonces are assigned sequentially from the verifier's current
// chain nonce, so the returned txs are meant to be included
// together, in order, in the next block. If inclusion is delayed
// or other txs from this verifier land first, rescan instead of
// reusing stale proofs. Scan does not submit anything — Phase 3
// wiring owns submission.
func (v *Verifier) Scan(c *Chain) ([]Tx, error) {
	if v == nil || v.Identity == nil {
		return nil, fmt.Errorf("chain: Verifier needs an identity")
	}
	if v.Fetcher == nil {
		return nil, fmt.Errorf("chain: Verifier needs a BundleFetcher")
	}
	if v.Trust == nil {
		return nil, fmt.Errorf("chain: Verifier needs a trust set")
	}
	if c == nil {
		return nil, fmt.Errorf("chain: Scan needs a chain")
	}
	params := c.Params()
	state := c.State()
	me := v.Identity.PublicHex()
	if state.Stake(me) < params.MinStakeMilli {
		return nil, nil // not staked enough to proof anything
	}
	headHeight, _ := c.Head()
	nextHeight := headHeight + 1
	nonce := state.Nonce(me)
	var proofs []Tx
	for _, anchor := range state.OpenAnchors() {
		if anchor.Payer == me {
			continue
		}
		if nextHeight <= anchor.IncludedHeight || nextHeight >= anchor.ExpiryHeight(params) {
			continue
		}
		if nextHeight <= anchor.ClaimWindowEnd(params) && !anchor.IsAssigned(me) {
			continue
		}
		bundle, err := v.Fetcher.FetchBundle(anchor.Account, anchor.Profile, anchor.EnvelopeSeq, anchor.EnvelopeHash)
		if err != nil || bundle == nil || bundle.Envelope == nil {
			continue // unavailable: no proof, expiry handles it
		}
		if !bundleMatchesAnchor(bundle, &anchor) {
			continue
		}
		root, violationCount := v.reproduce(bundle)
		tx := ProofTx(me, anchor.ID, root, violationCount, nonce)
		if err := SignTx(v.Identity, &tx); err != nil {
			return nil, err
		}
		nonce++
		proofs = append(proofs, tx)
	}
	return proofs, nil
}

// bundleMatchesAnchor checks the fetched bundle is the exact one
// the anchor names, before any of its contents are judged.
func bundleMatchesAnchor(bundle *Bundle, anchor *Anchor) bool {
	env := bundle.Envelope
	if env.Account != anchor.Account || env.Profile != anchor.Profile ||
		env.Seq != anchor.EnvelopeSeq {
		return false
	}
	hash, err := env.Hash()
	if err != nil || hash != anchor.EnvelopeHash {
		return false
	}
	if env.LogHead != anchor.LogHead || env.LogLen != anchor.LogLen {
		return false
	}
	if uint64(len(bundle.Events)) != anchor.LogLen {
		return false
	}
	if anchor.LogLen > 0 && bundle.Events[len(bundle.Events)-1].Hash != anchor.LogHead {
		return false
	}
	return true
}

// reproduce runs full bundle validation plus replay and returns
// the reproduced root and violation count for a proof.
func (v *Verifier) reproduce(bundle *Bundle) (root string, violationCount uint64) {
	violations, validateErr := p2psaves.ValidateEnvelopeAndLog(bundle.Envelope, bundle.Events, v.Trust, v.Rules)
	violationCount = uint64(len(violations))
	if validateErr != nil && violationCount == 0 {
		violationCount = 1
	}
	st, _, replayErr := p2psaves.Replay(bundle.Events, v.Trust, v.Rules)
	if replayErr != nil || st == nil {
		if violationCount == 0 {
			violationCount = 1
		}
		return InvalidBundleRoot, violationCount
	}
	root, err := ReplayStateRoot(st)
	if err != nil {
		if violationCount == 0 {
			violationCount = 1
		}
		return InvalidBundleRoot, violationCount
	}
	return root, violationCount
}

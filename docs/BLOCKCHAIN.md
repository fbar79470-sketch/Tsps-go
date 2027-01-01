# Blockchain — stake-based bond chain

Design census: `docs/BLOCKCHAIN_CENSUS.md` (2027-01-01). This doc
records the decisions taken from its open questions and what each
phase actually built. **Off by default overall** — Phases 1–2 are
a library (`internal/chain`) with no server wiring; nothing runs
unless a caller constructs a chain (and, for proofs, a verifier).

## Decisions (defaults approved 2027-01-01)

| Question (census §5) | Decision |
|---|---|
| Supply + distribution | **1,000,000 bonds = 1,000,000,000 milli-bonds**, minted once in genesis, no mint after. Genesis allocation is configurable; the default allocates everything to one named faucet/operator pubkey supplied at genesis creation, distribution from there is ordinary signed transfers. |
| Stake vs PoW | **Stake-based.** Verification (delta-log replay) is nearly free, so work buys nothing; stake is the scarce resource. |
| Fee / burn / min stake | Min anchor fee **10 milli-bonds**, burn **10%** of each fee (1000 bps), min stake **1000 milli-bonds** (1 bond). All are genesis `Params`; changing them is a new genesis (hard fork). |
| Unanchored progress | **Accepted at operator risk**, the existing Phase 183 p2p rule (genesis seeding / offline play is provisional until anchored and proofed). |
| Replay depth | **Delta-log verification permanently** (existing `p2psaves` replay). No tick-level re-simulation. |

Denomination: balances are milli-bonds (1 bond = 1000) so anchor
fees can be fractions of a whole in-game bond item (9302/9303,
Phase 194). The item bridge is Phase 4.

## Phase 1 — chain core (landed)

`internal/chain`, single-node, library only:

- **Types**: `Params`, `Genesis` (params + allocations map
  pubkey-hex → milli + timestamp + signer), `Tx`
  (transfer/stake/unstake; anchor/proof/challenge kinds were
  reserved then — anchor/proof landed in Phase 2), `Block` (height, prevHash,
  timestamp, proposer, txs, stateRoot, signature).
- **Crypto**: canonical JSON signing bytes (fixed struct field
  order, signature blanked — same scheme as p2psaves envelopes),
  hex SHA-256 hashes, Ed25519 via the Phase 183
  `p2psaves.Identity` / `ParsePublicHex`. Accounts are hex
  Ed25519 pubkeys, canonical lowercase only. `chain` imports
  `p2psaves`, never `cmd/server`.
- **Genesis** is height 0; the first block is height 1 chaining to
  the genesis hash. Allocations must sum to exactly the supply —
  that sum is the entire mint, ever.
- **State**: balances, stakes, per-account next nonces, burned
  total. `State.ApplyBlock` validates version, height/prev-hash
  chaining, non-decreasing timestamps, proposer signature,
  proposer eligibility, every tx (kind, signature, nonce sequence,
  positive amount, sufficient balance/stake), supply conservation
  (balances + stakes + burned == supply; escrow joined in Phase 2),
  and recomputes the state root. Rejected blocks leave state
  untouched (clone-then-commit).
- **Proposer eligibility**: staked ≥ min stake in the *pre-block*
  state (staking in your own block doesn't count), or the genesis
  signer while total stake is zero — the bootstrap path, which
  also reopens if every staker unstakes.
- **Chain**: `NewChain(genesis)`, `AppendBlock(proposer, txs, ts)`
  builds/signs/applies, `AddBlock` validates an externally built
  block (the later gossip entry point), `ValidateChain` replays
  from genesis, `Head()`, `FinalizedHeight()` (head − finality
  depth, default 6, floored at 0; reported only, not enforced),
  fork choice `ChooseFork`/`BetterHead` (longer wins, tie-break
  lower head hash; different genesis is an error, not a fork).
- **Persistence**: `SaveChain`/`LoadChain` on a directory —
  `genesis.json` + `blocks.jsonl`, dir 0700, files 0600,
  write-temp-then-rename. Load replays and fully revalidates;
  disk contents are never trusted. Save rewrites the whole block
  file (fine at single-node scale).
- **Helpers**: `DefaultParams`, `DefaultGenesis(faucet, ts,
  signer)`, `NewGenesis`, `TransferTx`/`StakeTx`/`UnstakeTx`,
  `SignTx`, `SignBlock`.

## Phase 2 — anchors, proofs, fee escrow, verifier (landed)

Library only, still no server wiring or networking.

- **Tx kinds**: `anchor`, `proof`, `expire-anchor` join
  transfer/stake/unstake; `challenge` stays reserved (Phase 5).
  Anchor fields: account, profile, envelopeSeq, envelopeHash,
  logHead, logLen, claimedStateRoot, fee in the amount field.
  Proof fields: anchorId (the anchor tx hash), reproducedStateRoot,
  violationCount, zero amount. Expire sets only anchorId, zero
  amount. All new fields are `omitempty` after the nonce, so
  Phase 1 transfer/stake/unstake canonical bytes, signatures and
  hashes are unchanged; the new genesis params fields are likewise
  omitempty with zero meaning the defaults below, so a Phase 1
  genesis keeps its hash/signature. (DefaultParams now spells the
  Phase 2 defaults out, so a *new* default genesis hashes
  differently from Phase 1's — pre-launch, no live chain.)
  Validation rejects fields set outside their kind.
- **Params defaults**: assignment **k=3** verifiers, claim window
  **20 blocks**, anchor expiry **200 blocks** (all genesis
  `Params`: `assignmentK`, `claimWindowBlocks`,
  `anchorExpiryBlocks`; expiry must exceed the claim window).
- **Assignment**: at anchor inclusion, k verifiers are selected
  deterministically from the staked set (stake ≥ min stake,
  snapshot as the anchor tx is applied — earlier txs in the same
  block count, later ones do not; the snapshot is stored in state
  and covered by the state root). Selection is stake-weighted
  sampling without replacement seeded by the anchor tx hash
  (`AssignedVerifiers`), so Sybil-splitting stake does not raise
  selection odds. The **payer is excluded** from assignment and
  from proofing its own anchor. Fewer eligible than k assigns all
  of them; zero eligible assigns nobody and the anchor waits for
  the open window / expiry. Known limit: the payer knows the
  anchor hash before inclusion and can grind tx fields (fee,
  nonce, root) to favour a colluding verifier — the burn makes a
  wash loop net-negative; seeding from a future block hash is a
  Phase 5 hardening option.
- **Windows** (heights relative to inclusion height H): proofs
  land in blocks after H. Assigned-only for H+1..H+20; any staked
  verifier except the payer may proof H+21..H+199 (open claim);
  at H+200 proofs are too late and anyone may send
  `expire-anchor`. The prover must still be staked ≥ minimum at
  proof time — assignment alone does not survive unstaking.
- **Escrow + burn**: the anchor fee (≥ min anchor fee) moves from
  payer balance to escrow on inclusion; supply conservation is
  now balances + stakes + escrow + burned == supply, checked
  every block, and the escrow total must equal the sum of
  per-anchor escrow. One anchor per (account, profile,
  envelopeSeq) ever — duplicates are rejected even after the
  first proofed/disputed/expired.
- **Proof outcome**: reproduced root == claimed root and zero
  violations → **proofed**: burn `floor(fee × BurnBps/10000)`
  (10% default, rounding favours the verifier by <1 milli),
  remainder of the fee to the prover, escrow released. Mismatched
  root or any violations → **disputed**: escrow stays locked,
  prover/root/violation count recorded, no payout, no refund, and
  a disputed anchor cannot expire — Phase 5 challenges/slashing
  resolve it. Expiry of an open anchor refunds fee minus the
  same burn slice to the payer (whoever sends the expire tx).
- **State**: anchors map + escrow total in `State`, rebuilt by
  block replay (persistence format unchanged: genesis + blocks),
  covered deterministically by the state root (anchors sorted by
  ID; a state with no anchors roots exactly as in Phase 1).
  Accessors: `Chain.Anchor/Anchors/OpenAnchors/EscrowMilli`,
  `AnchorID(tx)`, `AnchorTx/ProofTx/ExpireAnchorTx` constructors
  signed via the existing `SignTx`.
- **Verifier** (`internal/chain/verifier.go`, no networking):
  `ReplayStateRoot(p2psaves.State)` canonical root (zero entries
  dropped, maps sorted; XP/items/quests/completed/trades/
  checkpoint). `AnchorForBundle(envelope, events, fee, payer,
  nonce)` builds the signed anchor claiming the replay root; the
  envelope must bind the log (logHead/logLen), and replay there
  checks signature consistency against the bundle's own signers —
  trust is each verifier's call. `Verifier{Identity, Fetcher,
  Trust, Rules}.Scan(chain)` returns signed proof txs (sequential
  nonces, for inclusion together in the next block; rescan if
  delayed) for open anchors it may proof at head+1, running
  `p2psaves.ValidateEnvelopeAndLog` + `Replay` on bundles from
  the `BundleFetcher` interface (fetch by account/profile/seq/
  hash). Unfetchable or anchor-mismatched bundles are skipped —
  no proof, expiry handles them; a bundle that fails validation
  outright proofs with `InvalidBundleRoot` + ≥1 violation,
  disputing the anchor. Phase 3 supplies the gossip fetcher and
  daemon/submission loop around `Scan`.


## Honest limits / gaps after Phase 2

- No server wiring, no flags, no gossip/sync, no bond-item
  bridge, no admin views. The verifier is logic + a fetcher
  interface; nothing fetches, submits or daemonizes yet (Phase 3).
- Disputed anchors lock their escrow indefinitely until Phase 5
  challenges/slashing exist; there is no resolution path yet, by
  design (refunding a failed bundle would defeat the dispute).
- No unbonding period: unstake is instant, so stake can exit the
  block after a bad proof (a prover must be staked at proof time,
  but not after). Slashing/challenge windows (Phase 5) need an
  unbonding delay or they are unenforceable.
- Assignment seed is the anchor tx hash, grindable by the payer
  (see Phase 2 above); a copied claimed root also proofs fine —
  assignment-only claim plus the burn are the mitigations, there
  is no commit–reveal.
- Duplicate-anchor scan is O(anchors) per anchor tx; fine at
  single-node scale, an index is a later optimization. Anchor
  records are never pruned from state.
- Proposer selection is "anyone staked ≥ minimum may propose" —
  no rotation, weighting or randomness yet; fork choice is
  longest-chain, so two staked proposers can race and the loser
  reorgs. Finality depth is reported, not enforced against
  reorgs. A reorg can therefore un-include an anchor/proof pair;
  windows are height-based and replay-deterministic either way.
- Timestamps are proposer-claimed epoch ms, only checked
  non-decreasing; no drift bound.
- Security is economic and small-scale (census §2.7): meaningful
  at ≥4 independent staked verifiers, a friends-and-operators
  trust system with cryptographic audit below that — not a
  permissionless currency.

## Phase plan (census §4)

1. ✅ Chain core + genesis + transfers + stake, single-node, tests.
2. ✅ Anchors + proofs + fee escrow, verifier logic, assignment.
3. Gossip sync, fetch-by-hash, peer exchange; multi-node test.
4. Bond bridge + in-game deposit/withdraw.
5. Challenges/slashing hardening, admin views, docs.

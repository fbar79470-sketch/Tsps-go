# Blockchain — stake-based bond chain

Design census: `docs/BLOCKCHAIN_CENSUS.md` (2027-01-01). This doc
records the decisions taken from its open questions and what each
phase actually built. **Off by default overall** — Phases 1–3 are
a library (`internal/chain`) with no server wiring; nothing runs
unless a caller constructs a chain/node (and, for proofs, a
verifier) and serves it itself. Phase 4 wires it into the server.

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


## Phase 3 — gossip sync, fetch-by-hash, peer exchange (landed)

Library + node logic only, still no `cmd/server` wiring, flags or
bond-item bridge (Phase 4). `internal/chain/node.go`:

- **Node** (`NewNode(NodeConfig{Identity, Chain, Peers, SelfURL,
  Dir, ...})`) wraps a `Chain` with an identity, a bounded peer
  set, a mempool, an orphan/fork store and a content-addressed
  bundle store. All methods are concurrency-safe; network calls
  never hold the node lock. With `Dir` set, bundles persist under
  `Dir/bundles/<envelopeHash>.json` (p2psaves `Bundle` JSON:
  envelope + events; chain intermediates are refused) and are
  reloaded + re-verified at construction, and the chain is saved
  via `SaveChain(Dir)` on every produced/accepted/adopted block
  (in-memory rollback if the save fails; an existing genesis in
  `Dir` must match). Without `Dir` everything is in-memory.
- **Mempool**: `AddTx` dedupes by tx hash, rejects a conflicting
  (sender, nonce) (first seen wins), bad signatures, reserved/
  unknown kinds, malformed kind fields, already-included nonces
  and nonces >1024 ahead of the chain. Balance/stake/window
  checks are inclusion-time, so a tx funded by an earlier tx can
  wait. Entries prune when included or after a TTL (default 1h);
  cap 4096. `ProduceBlock(ts)` (0 = now) greedily selects mempool
  txs that validate in sequence (multi-pass), signs with the node
  identity — proposer eligibility is the Phase 1 stake rule —
  applies, prunes and gossips best-effort; `ProduceBlockLocal`
  skips gossip. Empty blocks are produced when nothing validates
  (that is how claim windows advance).
- **Fork handling + finality enforced**: `AcceptBlock` applies a
  block extending the head, no-ops a known block, and stashes
  anything else as an orphan. A connected orphan fork is adopted
  only if `ChooseFork` picks it (longer wins, tie lower hash)
  **and** its common ancestor is at or above
  `FinalizedHeight()`; a fork diverging below finality is dropped
  and refused with `ErrFinalizedReorg`, a not-yet-longer/missing-
  parent fork returns `ErrOrphanBlock`. The same finality check
  runs on sync adoption, recomputed against the head as it stands
  at adoption time. This closes the Phase 1–2 "finality reported,
  not enforced" gap for node-mediated adoption (direct
  `Chain.AddBlock`/`ChooseFork` callers can still do what they
  want — the node is the enforcement point).
- **HTTP API** (`Node.Handler()`, signed like p2psaves peer.go —
  `X-Chain-Signer/Time/Signature` over
  `METHOD RequestURI time bodyHash`, ±5 min freshness — but
  **permissionless-by-stake**: any valid signature is accepted,
  stake is enforced by block/tx validation, not transport):
  `GET /chain/head`, `GET /chain/headers?from=&to=`,
  `GET /chain/blocks?from=&to=` (inclusive heights, truncated to
  512 headers / 32 blocks per response by default),
  `POST /chain/block`, `POST /chain/tx`,
  `GET /chain/bundle?envelopeHash=` (local store only),
  `POST /chain/bundle` (envelope hash + log head/len binding
  verified; signature/replay judgement is deliberately left to
  verifiers so a disputable bundle stays fetchable),
  `GET|POST /chain/peers`. Newly seen blocks/txs/bundles relay to
  peers except the sender; dedupe terminates relay cycles.
  Limits: body caps (tx/peers 64 KiB, block 4 MiB, bundle
  16 MiB), per-signer rate limit (3000/min), bounded
  mempool/orphans (1024)/bundles (10000)/peers (64); all are
  `NodeConfig` fields.
- **Client sync**: `SyncFrom(peerURL)` is headers-first — head,
  genesis check (mismatch is an error, not a fork), paged headers
  with chaining verified and finality decided from the common
  ancestor before block bodies move, paged blocks each verified
  against its header, full replay validation of the candidate,
  adoption via the fork/finality rules above. A peer that is not
  ahead is a no-op; >100k blocks ahead is refused. `SyncPeers`
  tries every peer and joins failures. `GossipBlock/GossipTx/
  GossipBundle` push best-effort to all peers.
- **Fetch-by-hash**: `FetchBundleFromPeer(peer, envelopeHash)`
  verifies the served envelope hashes to the request and binds
  its log, then caches it. `Node.FetchBundle(account, profile,
  seq, envelopeHash)` implements `BundleFetcher` across the local
  store then all peers, so `Verifier.Scan` works over the
  network unchanged.
- **Peer exchange**: `ExchangePeersWith(peer)` merges the peer's
  advertised list (peers + self when `SelfURL` is set), sends
  ours, merges the reply; `AddPeer/RemovePeer/Peers/MergePeers`
  manage the bounded list (http(s) `host[:port]` URLs only, no
  path/query/userinfo; self is never merged). **No NAT traversal**
  — peer URLs must be reachable as given (LAN, Tailscale,
  Yggdrasil, forwarded port), and exchanged URLs are dialed on
  later gossip/sync, so only exchange with peers whose lists you
  are willing to dial.
- **Anchor + verifier helpers**: `SubmitAnchor(bundle, fee)`
  stores the bundle, builds the anchor via `AnchorForBundle` at
  the node's next nonce (mempool-aware), mempools it and gossips
  bundle-then-tx. `RunVerifierOnce(node, verifier)` syncs peers,
  scans (setting `verifier.Fetcher` to the node if unset),
  mempools + gossips proof txs, and returns the submitted count
  with sync/gossip failures joined, not fatal.
  `RunVerifier(ctx, node, verifier, interval)` is the thin ticker
  loop around it; Phase 4 owns actually daemonizing it.
- **Tests** (`node_test.go`, 3-node httptest mesh): transfer
  gossip + block sync + lagging-node catch-up, longer-fork
  adoption via orphans and sync, finalized-reorg rejection via
  both sync and gossip, anchor-on-A / verifier-on-B fetch-by-hash
  proof end-to-end with payout after block sync, peer exchange +
  caps, bad-signature/oversize/rate-limit/stranger-signer,
  mempool dedupe/conflict/expiry/inclusion-prune, bundle-store
  persistence + log-binding refusal.


## Honest limits / gaps after Phase 3

- No server wiring, no flags, no bond-item bridge, no admin
  views (Phase 4). The node/verifier loop exist as library logic;
  nothing starts them, binds a port or picks peers yet.
- Sync is headers-from-genesis + full candidate replay every
  time (paged, capped, but O(chain) per sync), and gossip relay
  is synchronous flood with dedupe — fine at friends-and-operators
  scale, not a scalable propagation layer. No NAT traversal, no
  peer scoring/banning, no eclipse protection: peer exchange
  merges claimed URLs (bounded, validated shape) that the node
  will later dial, and any signer can relay/read within the rate
  and size limits. Bind the handler on an intended interface
  (LAN/Tailscale/Yggdrasil) until Phase 5 hardening.
- Bundle/orphan/mempool stores have caps but no eviction policy:
  a full bundle store refuses new bundles (fetch still works),
  and stale finalized-height orphans sit until the orphan cap.
  Anchor records and bundles are never pruned.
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
  reorgs (within the finality depth, now enforced by the node).
  A shallow reorg can still un-include an anchor/proof pair;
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
3. ✅ Gossip sync, fetch-by-hash, peer exchange; multi-node test.
4. Bond bridge + in-game deposit/withdraw.
5. Challenges/slashing hardening, admin views, docs.

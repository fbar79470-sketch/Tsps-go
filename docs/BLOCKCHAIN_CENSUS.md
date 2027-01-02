# Blockchain P2P Verification Census — osrs-go-server

Date: 2027-01-01. Census only, no implementation. Base: HEAD `cd515fa`
(Phase 200, content 685/685). Repo tree was dirty with Phase 201 work
during this census, so this doc lives in the workspace, not the repo;
move to `docs/BLOCKCHAIN_CENSUS.md` when the tree is clean.

Idea (Tyler): genesis-mint a limited number of OSRS bonds before the
epoch and distribute them; players pay bonds to get their signed
action logs verified; verifiers ("miners") race to replay-verify logs
and claim the fee; a blockchain anchors log hashes, state roots, fees
and verifier proofs. Worlds can be hosted on any user's machine,
sessions verified after the fact, offline play verified when back
online.

## 1. What already exists (Phase 183, off by default)

`internal/p2psaves` — 2,350 LOC + 343 test LOC; wiring
`cmd/server/p2pwiring.go` 152 LOC; docs `docs/p2p-saves.md`,
`docs/phases/PHASE183_PLAN.md`. Flags: `--p2p-saves --p2p-dir
--p2p-addr :49620 --p2p-peers --p2p-trusted` (env equivalents).

| File | LOC | Provides |
|---|---|---|
| identity.go | 137 | Ed25519 world keypair, `TrustSet` signer allowlist |
| envelope.go | 358 | Signed sanitized save envelope (no password hash/token, rights zeroed), per-account seq + PrevHash chain, player countersignature slot (verified if present, no client signs yet), `Ledger` head tracking (rollback/fork detection) |
| log.go | 384 | Hash-chained signed action log; event types genesis/xp/item/quest/trade/checkpoint; save-diff event generation; JSONL encode/decode |
| validator.go | 363 | `Replay`, `VerifyAgainstSave`, `ValidateEnvelopeAndLog`, `ValidateTradePair`; caps (5M XP/event, 2M XP/min/skill defaults) |
| node.go | 408 | Node state on disk (identity.key 0600, ledger.json, envelopes/, logs/), accept/export bundles, chain-after fetch |
| peer.go | 349 | HTTP peer API, signed requests, gossip push, DHT-ordered (XOR) peer fetch, no Kademlia/NAT traversal |
| lease.go | 224 | Quorum lease (majority of self+peers) — one account on one world |
| store.go | 127 | SaveStore wrapper: every save → envelope + diff events + gossip |

Also existing: Bonds content (Phase 194, `BondsPlugin` in
`internal/content/smallbatch/batch194.go`): tradeable/untradeable bond
forms (item ids 9302/9303 in tests), bond pouch, redeem for membership
days, convert/gift. So the fee currency already exists in-game.

### Honest correction on "replay"

Current replay is **delta-log replay, not tick re-simulation**. Events
are save-diff aggregates (XP/item/quest deltas between autosaves,
trade events, checkpoints binding log head to save hash). `Replay`
recomputes XP/item/quest totals, checks caps, non-negative balances,
quest monotonicity, trade mirroring, and equality with the envelope
save. That is milliseconds of CPU per session, not seconds–minutes of
headless simulation.

Consequences for mining design:

- Verification is nearly free, so "race to verify" alone is not
  proof-of-work; first-to-claim would be a latency race, trivially
  won by the host itself or a bot next to it.
- The scarce resource must come from somewhere else: stake (bonds
  locked, slashed for false proofs), random assignment with
  commit–reveal deadlines, or deliberately adding a PoW puzzle bound
  to the proof (hashcash-style) — the last is pure waste heat and
  only worth it if Tyler wants mining to feel like mining.
- Full tick-level re-simulation (per-action log + deterministic
  engine replay) is a much larger build and is **not** what Phase 183
  does. It would also require engine determinism guarantees (RNG
  seeding per session, no wall-clock/map-order dependence) that do
  not exist today. Census recommendation: build on delta-log replay
  + stake; treat tick replay as a separate, later decision.

## 2. Design

### 2.1 Chain contents (on-chain vs off-chain)

On-chain per block: prev block hash, height, timestamp, proposer
signature, and transactions of three kinds:

1. `anchor`: account id, envelope seq, envelope hash, log head hash,
   log length, state root (hash of replayed XP/item/quest totals),
   fee paid (bond fractions), payer signature.
2. `proof`: anchor reference, verifier pubkey, replay result
   (state root reproduced / violations found), verifier signature.
   Fee released to verifier when proof is accepted.
3. `transfer`: bond balance moves between pubkeys (fee funding,
   payouts, stake lock/unlock).

Off-chain: full envelopes and logs, gossiped peer-to-peer and fetched
by hash (existing peer API already pushes bundles and fetches chains;
needs fetch-by-hash + availability incentives — see §2.4).

Bond denomination problem: in-game bonds are whole items; fees need
fractions. Keep an on-chain bond balance in milli-bonds (1 bond =
1000 units), with deposit/withdraw bridging to the in-game item:
deposit burns/locks item 9302 in a system account and credits chain
balance; withdraw mints the item back against a chain debit proof.
Bridge is the trust-sensitive seam (§3).

### 2.2 Genesis

- Fixed supply minted in genesis block, e.g. N bonds (Tyler picks N;
  suggest starting small — supply is a policy knob, not a technical
  one). No further minting; fees recycle. Optional fee burn fraction
  (e.g. 10%) for deflation / anti-wash (§2.6).
- Distribution: airdrop to known player pubkeys / world operators,
  remainder in a faucet contract-like account with rate limits, or
  sold for in-game GP through a system shop. Genesis allocation list
  is signed into block 0; changing it later = hard fork, by design.
- Epoch: chain starts at genesis; pre-genesis characters enter via
  the existing genesis event (starting state seeded on issuing
  world's trust — already the Phase 183 rule, unchanged).

### 2.3 Verification market (mining)

1. Player/world finishes a session checkpoint, gossips envelope+log,
   posts `anchor` with fee escrowed.
2. Verifiers fetch log by hash, run `ValidateEnvelopeAndLog`
   (existing code), post `proof` with reproduced state root.
3. First valid proof claims fee; invalid proof (root mismatch with
   majority / later challenge) slashes verifier stake.
4. Assignment anti-race options, pick one:
   - **Random assignment**: anchor hash seeds selection of k
     verifiers from staked set; only they may claim, within a
     deadline; missed deadline → open claim. (Recommended.)
   - **Commit–reveal race**: verifiers commit hash(proof+nonce),
     reveal after window; earliest commit wins. More moving parts.
   - **Open race + PoW**: proof must include hashcash at difficulty
     D. Real mining feel, wasted energy, 51% = hashpower.
5. Stake: verifiers lock bonds (e.g. ≥100× typical fee) to be
   eligible; slashing for false proof, double-signing, withholding
   past deadline (small slash / eligibility cooldown).

Block production: with stake present, simplest is proof-of-stake
proposer rotation (staked verifiers propose blocks in turn /
weighted-random by stake). Pure PoW block production is possible but
buys nothing once verification itself is cheap; it only sets the
51% cost in electricity instead of bonds.

### 2.4 Log distribution

- Existing: static peer list, signed HTTP gossip push on save,
  fetch-on-login ordered by XOR distance. No NAT traversal, no
  Kademlia routing, peers need reachable URLs.
- Needed: fetch envelope/log by hash from any peer; peer discovery
  (bootstrap list + peer exchange gossip is enough at this scale;
  full Kademlia optional); availability: verifiers only get paid for
  logs they could fetch, and anchors whose log is unavailable expire
  with fee refunded minus burn — this punishes withholding by the
  payer, not the network. Long-term storage: every staked verifier
  keeps anchored logs (they are small: JSONL deltas, KBs per
  session); pruning rule = keep logs for latest envelope per account
  plus checkpoint chain hashes.
- Transport reachability for home hosts: Tailscale/Yggdrasil addresses
  already in Tyler's stack; public hosts need a forwarded port or
  tunnel. Chain gossip itself is the same HTTP pattern as peer.go.

### 2.5 Offline play and checkpoints

- Already true in Phase 183 shape: a world (including a local
  single-player host) signs envelopes/logs locally; verification
  happens whenever bundles reach peers. Offline play = play now,
  anchor+pay later; progress is provisional until anchored and
  proofed. Other worlds should treat unanchored progress as
  untrusted (accept at operator risk, like genesis seeding).
- Checkpoints already exist as log events binding log head to save
  hash at each save. Chain anchors should reference checkpoints, so
  a session can anchor incrementally (every autosave) or once at
  logout; fee per anchor incentivizes batching.
- Server dies mid-session: last checkpoint/envelope stands;
  uncheckpointed actions are lost or unverifiable — same as today.
  Mitigation is checkpoint frequency, not chain magic. Client-held
  copy: envelope is safe to hand to the player (sanitized), so the
  client could retain the latest envelope+log and submit it from
  anywhere — player countersignature slot already exists for this;
  needs client signing support (RuneLite fork / web client) to be
  meaningful.

### 2.6 Abuse and mitigations

| Abuse | Mitigation |
|---|---|
| Fake-log farming (junk actions to harvest fees) | Payer pays fee from own bonds; junk verification costs the farmer real bonds. Burn fraction makes wash loops net-negative. |
| Fee loop / wash trading (pay own verifier) | Burn fraction; random assignment so payer can't choose own verifier; stake lockup cost. |
| Sybil verifiers | Stake requirement per identity; assignment weighted by stake, not count. |
| Withholding proof / log | Commit deadlines, reassignment, small slash; unavailable-log anchors expire with partial burn. |
| Shortcut proofs (skip replay, copy root) | Root is cheap to copy once seen — commit–reveal or assignment-only-claim prevents copying; random spot-check challenges: any staked verifier can challenge a proof within window by posting counter-proof; loser slashed. Correct-but-shortcut is harmless to correctness, fatal only to a PoW fairness claim — another reason to use stake, not work. |
| Colluding player+verifier (forge progress) | Forged log must still pass caps/balance/quest rules and match envelope; challenge window with slashing; genesis seeding remains the weak point (trusted first state) — cap genesis-seeded value or require operator attestation. |
| 51% attack | PoS: attacker needs >50% of staked bonds (or >2/3 for finality gadget). With fixed genesis supply, cost = acquiring half the bonds; small supply = cheap attack. PoW variant: 51% of hashpower, likely trivially rentable at this scale — PoS is stronger here. |
| Double-spend of bond balance / replayed anchors | Chain ordering + per-account envelope seq (already monotonic) + anchor uniqueness on (account, seq). |
| Bridge fraud (deposit/withdraw item) | Bridge actions as signed log events in a system account's log, verified like any other; withdraw only against finalized chain debit. |
| Griefing anchors (spam, dust fees) | Minimum fee, burn fraction, per-account anchor rate limit. |

### 2.7 Minimum users

- Technically runs with 1 node (degenerate, no security).
- Meaningful: ≥4 independent staked verifiers (tolerates 1 Byzantine
  under 2/3 finality), ≥7–10 for comfort, dozens for real
  decentralization. Players can be fewer than verifiers early;
  worlds/operators are natural first verifiers.
- Security is economic: it holds while acquiring >50% of staked
  bonds costs more than forged progress is worth. At small scale
  this is a friends-and-operators trust system with cryptographic
  audit, not a permissionless currency — say so plainly in docs.

## 3. Seams in existing code

Reuse as-is: identity/TrustSet (verifier keys = world keys),
envelope+ledger (anchor targets), log+validator (the verification
itself), lease (still prevents concurrent worlds), peer HTTP +
signed requests (gossip transport), BondsPlugin items (currency),
save-diff/checkpoint generation (anchor cadence).

New seams needed:

1. `internal/chain`: block/tx types, genesis, fork choice/finality,
   state (bond balances, stakes, anchors, proofs), persistence,
   gossip sync (headers-first catch-up). Biggest single piece.
2. Verifier daemon mode: watch anchors, fetch logs, replay, post
   proofs; stake management CLI.
3. Anchor submission from node.go save path (optional, fee config).
4. Bond bridge: deposit/withdraw between item 9302 and chain
   balance, via system-account log events + trade/inventory hooks.
5. Fetch-by-hash endpoints + peer exchange in peer.go.
6. Player countersigning in a client (optional, later).
7. WorldAdmin/website views: chain height, anchors, verifier stats
   (optional).

TrustSet change: today signers are operator-allowlisted. Chain mode
replaces allowlist trust for *verification* with stake, but world
signing keys still need identity binding (which pubkey is which
world/player) — genesis allocation doubles as the initial registry.

## 4. Estimate

LOC (Go, incl. tests, calibrated against Phase 183's ~2,700 LOC for
envelope+log+validator+node+peer+lease):

| Piece | LOC |
|---|---|
| internal/chain core (blocks, tx, state, genesis, finality) | 1,800–2,500 |
| Chain gossip/sync + peer fetch-by-hash/discovery | 700–1,000 |
| Verifier daemon + assignment/challenge/slashing | 800–1,200 |
| Anchor submission + fee config in p2psaves wiring | 300–500 |
| Bond bridge (deposit/withdraw, milli-bond balances) | 500–800 |
| CLI/admin/docs | 300–500 |
| **Total** | **~4,400–6,500** |

Usage: recent calibration — 340→685 content entries plus gap fixes
cost ~26M referral tokens over Phases 185–200, but those were
content-transcription heavy. A 5k-LOC systems build with tests is
closer to 3–6M tokens, roughly 4–7 phases at current batch pace.
Tick-level deterministic re-simulation, if ever wanted, is a
separate 10k+ LOC project (per-action logging + determinism audit)
and is not included.

Suggested phase split:

1. Chain core + genesis + transfers, single-node, tests.
2. Anchors + proofs + fee escrow, verifier daemon, assignment.
3. Gossip sync, fetch-by-hash, peer exchange; multi-node test.
4. Bond bridge + in-game deposit/withdraw.
5. Challenges/slashing hardening, admin views, docs.

## 5. Open decisions for Tyler

1. Supply N and genesis distribution (airdrop list? faucet? GP sale?).
2. Stake-based (recommended) vs PoW mining feel.
3. Fee size / burn fraction / minimum stake — policy numbers.
4. Whether unanchored (offline) progress is accepted by other worlds
   at operator risk or rejected until proofed.
5. Tick-level replay ever, or delta-log verification permanently.

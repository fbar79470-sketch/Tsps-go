# Blockchain — stake-based bond chain

Design census: `docs/BLOCKCHAIN_CENSUS.md` (2027-01-01). This doc
records the decisions taken from its open questions and what each
phase actually built. **Off by default overall** — Phase 1 is a
library (`internal/chain`) with no server wiring; nothing runs
unless a caller constructs a chain.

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
  (transfer/stake/unstake; anchor/proof/challenge kinds reserved
  and rejected until their phases), `Block` (height, prevHash,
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
  (balances + stakes + burned == supply; escrow joins in Phase 2),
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

## Honest limits / gaps after Phase 1

- No server wiring, no flags, no gossip/sync, no verifier market,
  no anchors/proofs/escrow/burn yet (burned total exists and is
  always 0), no bond-item bridge, no admin views. Those are
  Phases 2–5 in the census split.
- No unbonding period: unstake is instant, so stake can exit the
  block after a bad proof. Slashing/challenge windows (Phase 5)
  need an unbonding delay or they are unenforceable.
- Proposer selection is "anyone staked ≥ minimum may propose" —
  no rotation, weighting or randomness yet; fork choice is
  longest-chain, so two staked proposers can race and the loser
  reorgs. Finality depth is reported, not enforced against
  reorgs.
- Timestamps are proposer-claimed epoch ms, only checked
  non-decreasing; no drift bound.
- Security is economic and small-scale (census §2.7): meaningful
  at ≥4 independent staked verifiers, a friends-and-operators
  trust system with cryptographic audit below that — not a
  permissionless currency.

## Phase plan (census §4)

1. ✅ Chain core + genesis + transfers + stake, single-node, tests.
2. Anchors + proofs + fee escrow, verifier daemon, assignment.
3. Gossip sync, fetch-by-hash, peer exchange; multi-node test.
4. Bond bridge + in-game deposit/withdraw.
5. Challenges/slashing hardening, admin views, docs.

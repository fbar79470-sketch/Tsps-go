# P2P decentralized saves + signed action log (Phase 183)

Off by default. Worlds replicate character saves peer-to-peer with
no central save service: every save produces a signed envelope
(sanitized character — no password hash, no Discord token, rights
zeroed) chained to the previous one, appends signed hash-chained
action-log events (XP / item / quest deltas from save diffs, trade
events from the trade hook, checkpoints binding log to save), and
gossips envelope+log to peers. Peers accept only trusted signers
whose envelope extends the chain their ledger has seen, and only
when replaying the log reproduces the save exactly — rollback,
fork and forged-save replay fail wherever a newer version is known.
A quorum lease (majority of self+peers) keeps one account on one
world at a time where a majority is reachable.

## Run two worlds

```sh
# world 1 (first boot prints its pubkey in the log)
./server --p2p-saves --p2p-dir data/p2p --p2p-addr :49620 \
  --p2p-peers http://world2:49620 --p2p-trusted <world2-pubkey-hex>

# world 2
./server --p2p-saves --p2p-dir data/p2p --p2p-addr :49620 \
  --p2p-peers http://world1:49620 --p2p-trusted <world1-pubkey-hex>
```

Env equivalents: `P2P_SAVES=1`, `P2P_DIR`, `P2P_ADDR`, `P2P_PEERS`,
`P2P_TRUSTED`. State lives in the p2p dir: `identity.key` (0600,
never commit), `ledger.json`, `envelopes/<account>/<seq>.json`,
`logs/<account>.jsonl`. Bind the peer API to LAN/Tailscale — requests
require a trusted signer, but envelopes contain character progress.

P2P wraps whichever save backend is configured (json/sqlite/memory,
even the central save service); it is a replication/verification
layer, not a replacement store. On login, a world asks peers
(DHT-ordered by XOR distance to the account hash) for a newer
envelope and imports it, preserving local password/rights; a fresh
import sets its password at first login like a new account.

## Verification rules

Replay (`internal/p2psaves` validator) checks chain + signatures,
then: XP gains positive, per-event and per-minute caps; item
removals never exceed the replayed balance; quest stages never
regress, completion needs a prior start; trades carry counterparty
+ id and mirror in the counterparty's log
(`ValidateTradePair`); final replayed XP/item totals must equal the
envelope save. Genesis (first p2p save of an established character)
seeds starting state on the issuing world's trust; everything after
is replay-verifiable.

## Limits

- A world that never saw a newer envelope and cannot reach a quorum
  can still accept a stale fork — fundamental to p2p; quorum lease +
  ledger close the window where peers are reachable.
- Save-diff events aggregate between saves (autosave/disconnect),
  not per action; rate caps are coarse.
- Static peer list, DHT-style ordering only (no Kademlia routing
  table / iterative lookup); no NAT traversal — peers need reachable
  URLs. Accounts/display-names/punishments are not replicated.
- Player countersignature slot exists and is verified when present;
  no client signs yet.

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
never commit), `ledger.json`, `applied.json` (newest envelope
seq written into each local character save), `envelopes/<account>/<seq>.json`,
`logs/<account>.jsonl`, `forks.json` (quarantined fork sightings,
also at `GET /v1/forks` for trusted peers; count in `/v1/health`).
Bind the peer API to LAN/Tailscale — requests require a trusted
signer, but envelopes contain character progress.

P2P wraps whichever save backend is configured (json/sqlite/memory,
even the central save service); it is a replication/verification
layer, not a replacement store. On login, a world asks peers
(DHT-ordered by XOR distance to the account hash) for a newer
envelope and imports it, preserving local password/rights; a fresh
import sets its password at first login like a new account.

Login takes the quorum lease when no central backend owns leases
(`mw.leases` falls back to the p2p node; the session layer
acquires it per account before loading saves). Gossip advances a
peer's ledger head *without* writing its character save, so each
node records in `applied.json` which seq it last wrote into the
local character. `Load` compares head vs applied: a head ahead
of applied is imported before returning — never the stale local
save (visit B, trade items away on A, return to B: the items stay
traded). If that import fails the load fails rather than
resurrecting spent items, and saving a stale character is
refused (`ErrStaleSave`) before the underlying write. Nodes
upgrading from before `applied.json` re-import each head on
first load (idempotent; local password/rights preserved).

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

A log is required on every bundle: the envelope's `logHead`/`logLen`
must match the supplied events exactly, each chain intermediate
must bind to its log prefix checkpoint, and the last checkpoint
must bind the head envelope. The only logless bundle accepted is a
genesis envelope (seq 1, logLen 0) whose save is the empty replay
state, so a forged save with a stripped log is always rejected.
The whole bundle (intermediates + head + log) is validated before
any of it is persisted; a rejected bundle leaves no envelope, log,
or ledger state behind.

## Forks, lease loss, crash safety

Fork resolution is conservative and deterministic: **first-seen
local chain wins**. A bundle that forks (same seq different hash,
extension of a different head, different account id, or a log
diverging inside the committed prefix — the local head's
`logLen` events) is quarantined — never persisted, ledger
untouched — and recorded in `forks.json` / `GET /v1/forks`
with both hashes for manual operator resolution. There is no
automatic merge or higher-seq-wins rule; either could silently
roll back or duplicate a character. The one exception is a local
log tail *past* the committed head: trade events recorded but
never checkpointed into an envelope or gossiped (crash before
the save, player saved elsewhere). That tail is uncommitted by
construction, so a validated peer chain extending the committed
head wins and the tail is truncated instead of quarantining the
good chain as a false fork.

Lease renewal counts grants: if a renewal fails to reach a
majority, the own node granted another holder, or the lease
expires, the lease is marked lost, further saves/trades for the
account are refused (before the underlying store write), and the
server kicks the player so the new holder's world owns the
account. This is fail-closed on purpose — a minority partition
cannot distinguish "peers down" from "majority granted another
world" — so a transient peer outage can kick a player whose lease
nobody else took; they can log back in once quorum is reachable.
Leases are per account, saves/trades name the character: the
node resolves character → account through the accounts registry,
so an alt/renamed character is refused and kicked exactly like
the primary (the registry itself is not replicated, so an alt
created on another world is only known once that world's
accounts file knows it).

Trades commit atomically with the lease: at final confirm,
before items move, both accounts' leases must be held and are
renewed synchronously if inside half their TTL (`EnsureLease`);
a lost/unheld/unrenewable lease cancels the trade with offers
returned. If a post-trade save still fails, both inventories
roll back to pre-trade contents and are re-saved, so the traded
items cannot exist on both sides.

Writes are crash-safe as a group: every file is written via
temp-file + fsync + rename + directory fsync, ordered log →
envelopes → ledger, with the ledger as commit marker. A crash
before the ledger write leaves at most an uncommitted log tail,
which startup recovery truncates back to the committed head
(trade-only tails past the head are kept until a peer chain
supersedes them, above). Imports validate first, write the
character, then commit the ledger and mark the seq applied, so
a crash mid-import re-imports idempotently instead of leaving
the ledger ahead of the local save.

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

# osrs-go-server

A server-only Go port of [TSPS](https://github.com/RSPSApp/tsps) — the
TypeScript Old School RuneScape private server (cache target
`osrs-242_2026-11-03`, rev 242). The TypeScript browser client is kept
as-is; only the game server is ported. Content is Go-native: upstream
plugins are reimplemented piece by piece as Go packages behind a hook
registry, not run through an embedded JS runtime.

This is a fan project, not affiliated with Jagex Ltd. Old School
RuneScape assets belong to their respective owners. Cache data is never
bundled: the server downloads the cache at runtime from the OpenRS2
archive (https://archive.openrs2.org).

## Status (2027-01-01, phase 207)

Playable core and content port complete; gap-fixing ongoing.
685/685 is content-count parity with upstream TSPS, not full
behavioral parity — named gaps/inert seams remain (see below).

| Area | State |
|---|---|
| Engine systems | 11/11 |
| Skills | 23/23 classic skills |
| Combat | PvE complete (melee/ranged/magic formulas, 4 spellbooks, autocast, 30 prayers, specials, poison/venom, skulls, death item-loss, NPC drops, Slayer gate, dragonfire) |
| Content entries | **685/685 upstream plugin entries** (phase 200) |
| Quests | 198/198 registered (all upstream quests) |
| Achievement diaries | 12/12 |
| Areas | 53/53 |
| Combat Achievements | 655 tasks |
| RuneLite gateway | Built in, opt-in via `--gateway=go` (or `--gateway=java` for the Java sidecar; see [docs/gateway.md](docs/gateway.md)); Go gateway phone-verified 2026-12-29 |
| Multiworld / website | Multiworld, cross-world chat/PM/hop, website + highscores + browser client at `/play` |
| P2P saves | Signed action log + delta-log replay verification, off by default (`--p2p-saves`; [docs/p2p-saves.md](docs/p2p-saves.md)) |
| Blockchain | Stake-based bond chain (genesis mint, fee-escrowed anchors, verifier proofs, gossip, bond item bridge, challenges/slashing/unbonding), off by default (`--chain`; [docs/BLOCKCHAIN.md](docs/BLOCKCHAIN.md)) |
| Tests | ~7,900 test functions |
| Size | ~1.33M lines of Go, ~2,670 files |

Remaining work is gaps, not missing entries: a 2027-01-01 census
found 321 documented gap items (realistic total ~600–900 including
bundled sub-gaps), mostly encounter/minigame/raid cores without
exact instances/HUDs/rotations, inert seams, approximations, and
chatbox-driven interfaces. Gap-fixing batches landed in phases
201–207 and continue. Phases 184–207 are suite-verified, not yet
live/phone-verified. See [PORT_STATUS.md](PORT_STATUS.md) for the
full phase-by-phase record and named gaps, and
[docs/SEAMS.md](docs/SEAMS.md) for the seam index. No full OSRS
parity is claimed.

## Quick start

Requires Go 1.25+. Only external dependencies: `golang.org/x/crypto`
(scrypt), `github.com/gorilla/websocket`, `modernc.org/sqlite`
(pure-Go SQLite, no CGO).

```sh
go build ./...
go test ./...

# First start downloads the rev-242 cache from OpenRS2, then serves
# the WebSocket game protocol on WEBSOCKET_PORT (default 43594).
go run ./cmd/server
```

Then run the TSPS TypeScript client (`yarn setup` once, `yarn client`,
open http://localhost:3000). Any username/password creates the account
on first login. Server and client each need their own rev-242 cache
copy; a missing client copy can leave the world black after login.

Full build/run/deploy/env reference: [docs/running.md](docs/running.md).
Design: [docs/architecture.md](docs/architecture.md).
RuneLite gateway: [docs/gateway.md](docs/gateway.md).
P2P saves: [docs/p2p-saves.md](docs/p2p-saves.md).
Blockchain: [docs/BLOCKCHAIN.md](docs/BLOCKCHAIN.md).
Per-phase plans: [docs/phases/](docs/phases/).

## License

BSD 2-Clause, matching upstream. See [LICENSE](LICENSE) and
[NOTICE](NOTICE).

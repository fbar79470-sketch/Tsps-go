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

## Status (2026-12-27, phase 167)

Playable core complete; content porting ongoing.

| Area | State |
|---|---|
| Engine systems | 11/11 |
| Skills | 23/23 classic skills |
| Combat | PvE complete (melee/ranged/magic formulas, 4 spellbooks, autocast, 30 prayers, specials, poison/venom, skulls, death item-loss, NPC drops, Slayer gate, dragonfire) |
| Content entries | 329/685 upstream plugin entries |
| Quests | 195/193 catalogue (193 registered; 5 newer upstream quests remain, denominator stale) |
| Achievement diaries | 12/12 |
| Areas | 53/53 |
| Combat Achievements | 655 tasks |
| RuneLite gateway | Built in, opt-in via `--gateway=go` (or `--gateway=java` for the Java sidecar; see [docs/gateway.md](docs/gateway.md)); login retest pending |
| Tests | ~7,500 top-level + ~1,550 subtests |
| Size | ~1.2M lines of Go (~880k source, ~323k tests), ~2,460 files |

Known gaps include Nex, Balloon Transport, Vale Totems, Giants'
Foundry, Ironman (blocks Group Ironman/Group Storage), LeagueMode
(blocks Echo Bosses), and various quest-instance approximations. See
[PORT_STATUS.md](PORT_STATUS.md) for the full phase-by-phase record and
named gaps. No full OSRS parity is claimed.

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
Per-phase plans: [docs/phases/](docs/phases/).

## License

BSD 2-Clause, matching upstream. See [LICENSE](LICENSE) and
[NOTICE](NOTICE).

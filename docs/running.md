# Building, running, deploying

## Prerequisites

- Go 1.25 or later. No other toolchain, no CGO.
- Dependencies: `golang.org/x/crypto`, `github.com/gorilla/websocket`,
  `modernc.org/sqlite` (pure-Go SQLite).

## Build and test

```sh
go build ./...
go vet ./...
gofmt -l .
go test ./...                    # fixtures only: no network/cache
go test ./... -race              # also passes (known timing flakes:
                                 # TestEngineTicksAtRate,
                                 # TestDisconnectSavesMovedPosition —
                                 # fail under full-suite load, pass
                                 # targeted)
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o server ./cmd/server
```

## Run

The process runs with its working directory at the data root
(`--root`, default `.`), which must contain `target.txt` and
`data/definitions/world.json`. The cache lives under
`caches/<target>/`; on first start it is downloaded from the OpenRS2
archive (`disk.zip` + `keys.json`, under a download lock with atomic
rename). Note the rev-242 OpenRS2 entry ships zero XTEA keys, so
rebuild packets carry all-zero keys.

```sh
go run ./cmd/server              # serves on WEBSOCKET_PORT (43594)
go run ./cmd/server --no-cache   # boot without cache download;
                                 # definition-backed features degrade
go run ./cmd/server --root /srv/tsps --port 43594
```

Flags: `--root DIR`, `--port N` (0 = `WEBSOCKET_PORT`, then 43594),
`--tick MS` (0 = 600), `--save-backend json|memory|sqlite`,
`--gateway go|java|none` (RuneLite gateway; unset = Go gateway iff
`GATEWAY_PORT` is set), `--no-cache`, and multiworld
`--world-id N --worlds worlds.json --shared-saves DIR` /
`--login-server` (see [multiworld.md](multiworld.md)).

Shutdown is graceful on SIGINT/SIGTERM/SIGHUP: HTTP stops, the tick
engine stops, online players are saved, account state is flushed.
Any username/password creates the account on first login. Admin
rights are set in the character save JSON:
`"rights": {"id": 2, "spriteId": 619}` (1 = moderator, 2 = admin,
3 = owner, 4 = developer).

## Clients

- **Browser (TypeScript)**: from a full TSPS checkout, `yarn setup`
  once, then `yarn client`, open http://localhost:3000. Server and
  client each need their own rev-242 cache copy.
- **RuneLite**: enable the built-in gateway — see
  [gateway.md](gateway.md).

## Configuration

World settings: `data/definitions/world.json`, with per-deployment
overrides in `data/definitions/world.local.json` (top-level keys
replace; `pluginConfig` and `plugins` merge key-by-key). Cache target
is read from `target.txt` (`osrs-{revision}_{YYYY-MM-DD}`).

Environment variables (process env only, no `.env` layering):

| Env | Default | Meaning |
|---|---|---|
| `WEBSOCKET_PORT` | 43594 | Game WebSocket/HTTP port |
| `PUBLIC_HOST` | `127.0.0.1` | Host advertised to clients |
| `GATEWAY_PORT` | unset (off); 43594 with `--gateway` | RuneLite gateway TCP port |
| `GATEWAY_BIND_HOST` | `127.0.0.1` (Go), `0.0.0.0` (Java) | Gateway bind address |
| `GATEWAY_RSA_KEY` | `keys/rsa.txt` | Go gateway RSA key file |
| `GATEWAY_BIN` / `GATEWAY_JAR` / `GATEWAY_ROOT` | searched (see gateway.md) | Java sidecar location for `--gateway=java` |
| `WORLD_ADMIN_PORT` | 49600 | WorldAdmin panel port |
| `WORLD_ADMIN_BIND` | loopback | Panel bind (non-loopback needs a strong `WORLD_ADMIN_TOKEN`) |
| `WORLD_ADMIN_TOKEN` | generated to `data/definitions/world-admin.token` | Panel auth token |
| `WEBSITE_PORT` | 8080 | Public website port (homepage/news/highscores/account) |
| `WEBSITE_BIND` | `127.0.0.1` | Website bind (`0.0.0.0` to expose; `WEBSITE=off` disables) |
| `WEBSITE_PLAY_DIR` | auto-detect | Built browser client served at `/play/` |
| `WEBSITE_CACHE_DIR` | `caches` | Game cache served at `/play/caches/` |
| `PLAYER_SAVE_DATABASE_PATH` | `data/saves/players.sqlite` | SQLite save DB |
| `LEGACY_PLAYER_SAVE_DIRECTORY` | — | JSON save directory |
| `OSRS_ACCOUNTS_FILE` / `OSRS_DISPLAY_NAMES_FILE` | — | Account/display-name stores |
| `DISABLE_PLAYER_BOTS` | — | Disable PlayerBots |
| `BOT_LLM_BASE_URL` / `BOT_LLM_MODEL` / `BOT_LLM_API_KEY` | unset | AI bots (fail-closed, disabled by default) |
| `AGENT_MCP` | unset (off) | `1` enables AgentMcp, loopback only |
| `DEV_USERNAME` | — | Developer username |
| `BROWSER_HOST` | — | Missing cache is fatal when set |
| `WORLD_ID` / `WORLDS_FILE` / `SHARED_SAVES_DIR` | — | Multiworld (see multiworld.md) |
| `P2P_SAVES` / `P2P_DIR` / `P2P_ADDR` / `P2P_PEERS` / `P2P_TRUSTED` | off | P2P decentralized saves + signed action log (see p2p-saves.md) |

## Browser client (/play)

The website serves the TS browser client at `/play/` (Phase 181).
Build it once from the TS checkout — `cd client && yarn build`
(the build's homepage is already `/play`) — then either place the
build at `client/build` next to the server or start with
`WEBSITE_PLAY_DIR=/path/to/client/build`. Open
`http://<host>:8080/play/`; world select comes from a generated
`/play/servers.json` (multiworld registry, else this world) naming
the real game WebSocket port, and the cache loads same-origin from
`/play/caches/` (`WEBSITE_CACHE_DIR`, default `caches`). No build
configured: `/play/` shows these setup steps. Behind HTTPS, the
game WebSocket also needs TLS (wss) via your proxy — the game port
itself is plain ws.

## Deploy notes

- Single static binary; cross-compile CGO-free for arm64 (phone-hosted
  VMs, Android sidecar) or amd64.
- Ship `data/` alongside the binary; preserve
  `data/definitions/world-admin.token` and save directories across
  updates.
- Do not run a stale `server` binary left in the repo root — build
  fresh from HEAD.
- WorldAdmin URL form: `http://<host>:49600/?token=<token>`.

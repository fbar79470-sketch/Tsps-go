# Architecture

osrs-go-server is a single Go binary (`cmd/server`) that replaces the TSPS
TypeScript game server. The TypeScript browser client connects over
WebSocket exactly as it does to upstream; optionally, the same binary
also serves RuneLite clients through a built-in gateway
([gateway.md](gateway.md)).

## Layout

```
cmd/server/            startup wiring: flags, boot order, HTTP/WS
                       server, graceful shutdown, and ~90 *wiring.go
                       adapters connecting content packages to the
                       engine (the coordinator owns all wiring)
cmd/gateway-prot-extract/
                       tool that extracts rev-242 opcode tables from
                       rsprot jars (pure-Go class-file parser)
internal/config/       world.json parsing/validation, zones, env vars,
                       game constants
internal/cache/        local cache reading: FileStore sector chains,
                       container decrypt/decompress, XTEA, reference
                       tables, archives, OpenRS2 download, definition
                       decoders + CacheDefinitions facade, maps
internal/protocol/     TSPS wire protocol: framing (1-byte opcode +
                       optional length, big-endian, latin1 strings,
                       no encryption), opcode/length tables, sync and
                       widget encoders, typed decoders
internal/session/      WebSocket/headless channels, login check order
                       and response codes, player bootstrap, per-tick
                       flush (rebuild + player/NPC sync + music +
                       ground items), timeouts
internal/game/         tick engine (600 ms, drift-corrected,
                       no-overlap), world, entities, tasks,
                       visibility, movement queue + route finder +
                       region manager (collision from cache maps),
                       combat, ground-item manager
internal/definition/   JSON definition loaders (items, NPCs, objects,
                       shops, spawns, dialogues, layouts) layered over
                       the cache facade; reads data/definitions/
internal/listeners/    packet-listener dispatch: decodes every turn
                       packet, acts where the target system exists
internal/persist/      scrypt passwords, login tokens, accounts,
                       display names, bans, PlayerSave shape, JSON /
                       SQLite / in-memory save stores, LostCity .sav
                       import converter
internal/plugins/      plugin hub: compile-time content registry,
                       dependency-ordered loading, config validation,
                       world.json switches, lifecycle + custom-event
                       hooks, gate contracts
internal/content/      ported content, one package per piece
                       (~100 packages: skills, quests, areas, diaries,
                       minigames, bosses, PlayerBots, WorldAdmin, …);
                       each registers with the hub and is pulled in by
                       a blank import / wiring file in cmd/server
internal/gateway/      RuneLite gateway: prot (opcode tables),
                       gwcrypto (ISAAC/RSA/XTEA/Huffman), js5 (cache
                       serving), login, bridge (WS client to this
                       server), session (sync + up/down translators)
internal/music/        music area grids + track selection
data/definitions/      JSON definition data (refreshed from upstream
                       2026-12-27; see PORT_STATUS.md phase 162)
docs/phases/           per-phase plan/census documents (phases 3–166)
target.txt             cache target (osrs-242_2026-11-03)
```

## Cross-package rules

- `game` never imports `session`/`protocol`/`persist`/`plugins`; it
  defines the `SessionPort` interface the session layer satisfies. The
  hub calls into `game`, never the reverse.
- `session` never imports `game` in non-test code.
- `cmd/server` owns all wiring and adapters between layers.
- World queues and player/NPC lists are safe for concurrent use from
  network goroutines; everything else in `game` is tick-goroutine-only
  unless documented otherwise.

## Content model

Upstream TSPS has ~685 plugin entries (~790k LOC of JS). They are
ported Go-natively, piece by piece, in migration-plan order
(`CONTENT_MIGRATION_PLAN.md`): engine systems first, then skills,
areas, diaries, minigames, quests. Data is transcribed or read from
the cache; verbatim upstream data files are imported only with
explicit approval, with hashes recorded in the phase plan.

A content package registers hooks with the plugin hub
(`internal/plugins`); `world.json` can switch entries on/off
(e.g. Tutorial Island is off by default, matching upstream:
`{"plugins":{"TutorialIsland":true}}` in `world.local.json`).

## Protocol notes

- Browser client: WebSocket binary, custom TSPS protocol, no
  encryption, no ISAAC. Login rejects clients reporting a revision
  other than 242.
- RuneLite client: classic OSRS TCP protocol (JS5 + RSA/ISAAC login +
  game packets), translated to/from the TSPS protocol by the gateway
  in the same binary. See [gateway.md](gateway.md).
- Tick is 600 ms. Freeze is movement-only, matching TS/OSRS parity.

## Admin surfaces

- **WorldAdmin**: web panel on its own listener (default port 49600,
  token auth) — players, bots, config, plugin zips, LostCity save
  import. Fresh Go-served UI; upstream panel assets are not copied.
- **AgentMcp**: MCP tool surface (86 tools), only when `AGENT_MCP=1`,
  loopback only.
- **PlayerBots**: scripted + optional AI bots (LLM via env keys only,
  fail-closed, disabled by default).

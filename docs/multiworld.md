# Multiworld

One process per world, one shared saves directory, an optional
login/worldlist server. Without these flags the server is the
single-world server it always was.

## worlds.json

```json
{"worlds":[
  {"id":1,"name":"World 1","host":"192.168.161.129","gamePort":43596,"gatewayPort":43594},
  {"id":2,"name":"World 2","host":"192.168.161.130","gamePort":43596,"gatewayPort":43594,"members":true}
]}
```

Fields: `id` (unique), `name`, `activity` (worldlist text, default
name), `host` (bare host/IP clients connect to), `gamePort`
(WebSocket/HTTP), `gatewayPort` (RuneLite gateway, default 43594),
`members`, `flags`, `location`.

Routing: the OSRS worldlist has no port field and the login block
has no world id, so RuneLite routes by the picked world's **host**
(gateway on host:43594). Worlds on one machine need distinct
IPs/hostnames for RuneLite, or a per-world `gatewayPort` set in the
client config. The browser client reads `gamePort` from
`/api/worlds`.

## Run two worlds

```sh
# shared saves: accounts, characters, display names, punishments,
# players.sqlite all live here; every world points at the same dir
mkdir -p /srv/tsps-shared

# world 1
./server --worlds worlds.json --world-id 1 --shared-saves /srv/tsps-shared \
  --port 43596 --gateway=go
# world 2 (own root copy or same root; own ports)
WORLD_ADMIN_PORT=49601 GATEWAY_PORT=43598 ./server \
  --worlds worlds.json --world-id 2 --shared-saves /srv/tsps-shared \
  --port 43597 --gateway=go

# optional login/worldlist server (no game world)
./server --login-server --worlds worlds.json \
  --shared-saves /srv/tsps-shared --port 43595
```

Env equivalents: `WORLD_ID`, `WORLDS_FILE`, `SHARED_SAVES_DIR`.
Each world also needs its own `WORLD_ADMIN_PORT` and gateway port
when sharing a host. Point RuneLite `jav_config` at the login
server (or any world): `http://<host>:43595/gateway/jav_config.ws`.

## Shared state semantics

- Character saves, bank, skills: shared (JSON per character,
  atomic writes; or SQLite WAL with `--save-backend sqlite`).
- Accounts/display names: cross-process file lock + reload on
  structural writes, reload-on-change on reads.
- Punishments: append-safe, reload-on-change.
- One account online at a time across all worlds: a lease in
  `<shared>/leases/` is held from login to disconnect; a second
  login elsewhere gets "already logged in". A crashed world frees
  its accounts after ~45s.
- Population: each world heartbeats to `<shared>/worlds/` every
  10s; worldlist population and `/api/worlds` `online` read it
  (stale >30s = offline).

Cross-world social, hopping and the Grand Exchange are covered
below (Phase 180).

## Central saves over HTTP (Phase 179)

Worlds on different machines share one save service instead of a
shared directory: accounts, characters, display names,
punishments, account leases and population heartbeats all live in
one SQLite database behind an authenticated HTTP API, in the same
binary. `--shared-saves` and `--save-server-url` are alternatives;
pick one per world. Without either, single-world behavior is
unchanged.

```sh
# save service (one machine; the DB file is also a valid
# players.sqlite). Token via env — flags show in ps.
export SAVE_SERVER_TOKEN='pick-a-long-random-token'
./server --save-server --save-server-addr :49610 \
  --save-server-db /srv/tsps/central-saves.sqlite

# migrate existing shared-dir (or data/saves) saves into it.
# Source is not modified; re-running skips what already landed
# (--import-overwrite replaces). Do this before first world boot:
# a world refuses to start empty over local saves the service
# does not have yet.
./server --import-saves /srv/tsps-shared \
  --save-server-url http://saves.example:49610

# world 1 (machine A) and world 2 (machine B)
SAVE_SERVER_TOKEN=... ./server --worlds worlds.json --world-id 1 \
  --save-server-url http://saves.example:49610 \
  --port 43596 --gateway=go
SAVE_SERVER_TOKEN=... ./server --worlds worlds.json --world-id 2 \
  --save-server-url http://saves.example:49610 \
  --port 43596 --gateway=go

# optional login/worldlist server reading populations from it
SAVE_SERVER_TOKEN=... ./server --login-server --worlds worlds.json \
  --save-server-url http://saves.example:49610 --port 43595
```

Env equivalents: `SAVE_SERVER_URL`, `SAVE_SERVER_TOKEN` (worlds,
login server, import, and the service itself).

Auth and transport:

- Every API route needs `Authorization: Bearer <token>`
  (constant-time compare); only `/healthz` is open and it reveals
  nothing. The service refuses to start without a token unless
  `--save-server-insecure-loopback` is passed AND the bind is
  loopback (dev only).
- Plain HTTP by default: run it on a trusted LAN, Tailscale, or
  behind a TLS reverse proxy. Built-in TLS:
  `--save-server-tls-cert cert.pem --save-server-tls-key key.pem`,
  then worlds use an `https://` URL. Character saves contain
  password hashes — do not expose plain HTTP to untrusted
  networks.
- Worlds fail closed at boot when the service is unreachable or
  the token is wrong. Mid-run, logins fail closed through the
  lease/character paths; registry reads keep last-known state
  (≤1s staleness by design, longer only during an outage).

Semantics, matching the shared directory:

- Characters: per-key rows in SQLite (WAL), same history table
  and retention as `--save-backend sqlite`. Saves are synchronous
  HTTP from the tick goroutine (autosave ≤10/tick, 5s timeout) —
  fine on LAN/Tailscale, not a high-latency WAN link.
- Accounts/display names/punishments: whole-registry documents
  with compare-and-swap versions. Structural writes fetch newest
  first; a simultaneous write from another world makes one fail
  with a conflict (retry succeeds) — never a lost update.
- Leases: acquire/heartbeat/release through the service, 45s TTL;
  same account on another world gets "already logged in"; a
  crashed world frees its accounts after the TTL.
- Population: worlds heartbeat to the service every 10s;
  worldlist/`/api/worlds` read it (stale >30s = offline), on
  worlds and on the login server alike.

## Cross-world social, hopping, Grand Exchange (Phase 180)

When worlds share central saves (shared directory or save
service), social state crosses worlds automatically — no extra
flags:

- **Presence/friends**: friends list shows the real world number
  for friends online on other worlds, with the same private-chat
  visibility rules as local presence.
- **Private messages** deliver across worlds (recipient must be
  accepting per their private-chat status/ignore list). No
  offline queue: a recipient who logs out mid-delivery drops the
  message.
- **Friends-chat channels** span worlds: join/leave/kick/bans,
  member lists (with world numbers), owner setup/rank changes
  and channel chat replicate. System channels and public chat
  stay per-world.
- **Hopping**: `::worlds` lists worlds with populations;
  `::hop <id>` logs you out cleanly (save + lease release) and
  names the target host/ports — reconnect there and log back in
  (RuneLite: pick the world at the login screen; browser: the
  world list). There is no in-client auto-reconnect yet.
- **Grand Exchange** is multiworld through the save: offers,
  buy limits, history and the collection box live in the
  character save, so an offer placed on one world completes
  (fills are simulated on a timer) and collects on another,
  exactly once — the account lease prevents two worlds holding
  the character at once. There is no cross-player matching book.

Transport: with `--save-server-url`, messages/presence ride the
save service (`/v1/social/*`, same bearer token, messages pruned
after an hour). With `--shared-saves`, each world appends to
`<shared>/social/world-<id>-<date>.jsonl` and rewrites
`<shared>/social/presence-<id>.json`; presence older than 45s
counts as offline, so a crashed world frees its players'
presence within a minute. Poll latency is ~1-2s either way.

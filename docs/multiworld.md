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

Not yet: cross-world chat/friends/PM, in-game world hopping,
shared Grand Exchange (per-world today).

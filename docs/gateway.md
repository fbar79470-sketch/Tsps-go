# RuneLite gateway

The gateway lets RuneLite (including the Android RSPS fork) play on
this server. It is built into the server binary — no separate process,
no JVM. It replaces the earlier Kotlin/Java sidecar
(`runelite-gateway` in upstream TSPS, ~14k LOC), which remains the
known-working path until the Go gateway is live-verified.

Status: complete (phases 154–160, G0–G6); login disconnect fixed
after first live test, retest pending. Opt-in only: pick it with
`--gateway=go`, the Java sidecar with `--gateway=java`, or neither
with `--gateway=none` (phase 173). With no flag, the old behavior
holds: `GATEWAY_PORT` set enables the Go gateway, unset disables it.

## How it works

```
RuneLite ──TCP 43594──▶ gateway (in server binary)
                          ├─ JS5: serves rev-242 cache groups
                          ├─ login: RSA decrypt, ISAAC seeds, XTEA part
                          └─ session: OSRS game packets ⇄ TSPS packets
                               │ WebSocket (loopback)
                               ▼
                          game server (WEBSOCKET_PORT, e.g. 43596)
```

- One goroutine/session per player; multiple players can log in at the
  same time. Per-player overhead is a TCP+WS connection, ISAAC state,
  and an entity mirror — kilobytes each. JS5 cache serving is the
  heavy part and is shared.
- First byte demuxes the connection: 15 → JS5, 14 → login.
- Login bridges to the game server over WebSocket, mapping TSPS login
  response codes to OSRS codes.
- Down translators: vars/varbits, interfaces/widgets, containers
  (inventory/bank/equipment/shop), full player/NPC sync
  (PLAYER_INFO/NPC_INFO), chat/social/clans, world objects,
  projectiles, sounds, trade, camera.
- Up translators: movement/clicks, NPC/object/player ops, chat and
  `::` commands, interface buttons, dialogs, trade offers, logout.
- HTTP extras on the game port: `/gateway/jav_config.ws`, world list,
  `/api/*` content endpoints (world-info, item prices/alchemy, custom
  items, league content, multi-combat), `/regions` terrain/packs.

## Configuration

| Setting | Meaning |
|---|---|
| `--gateway=go\|java\|none` | Which gateway to run. `go` = in-binary, `java` = launch the Kotlin sidecar as a child process (stopped with the server), `none` = off even if `GATEWAY_PORT` is set. Unset = legacy: Go gateway iff `GATEWAY_PORT` is set. |
| `GATEWAY_PORT` | TCP port for JS5+login+game. Default 43594 when `--gateway` is given. The Go gateway requires a loaded cache (not `--no-cache`). |
| `GATEWAY_BIN` / `GATEWAY_JAR` | Java sidecar location for `--gateway=java`: launcher executable or jar (`java -jar`, `JAVA_BIN` overrides the java binary). Default search: `~/gateway/tsps-gateway/bin/tsps-gateway`, `./tsps-gateway/bin/tsps-gateway`, `./gateway/tsps-gateway/bin/tsps-gateway`, `./runelite-gateway.jar`, `~/gateway/runelite-gateway.jar`. Missing sidecar is a startup error naming what was searched. |
| `GATEWAY_ROOT` | Working directory for the Java sidecar (default: the folder holding `server/` + `tsps-gateway/`). |
| `GATEWAY_BIND_HOST` | Bind address, default `127.0.0.1`. Set `0.0.0.0` to accept LAN clients. |
| `GATEWAY_RSA_KEY` | RSA key file path, default `keys/rsa.txt`. A 1024-bit key is generated on first start; the modulus is logged at startup. |
| `WEBSOCKET_PORT` | Game server port the gateway bridges to (e.g. 43596 when the gateway owns 43594). |
| `PUBLIC_HOST` | Host advertised to clients in jav_config/world list. |

Typical LAN setup (gateway on the default OSRS port, game server
shifted; note the browser client is broken while ports are swapped):

```sh
WEBSOCKET_PORT=43596 PUBLIC_HOST=192.168.1.10 \
GATEWAY_BIND_HOST=0.0.0.0 \
./server --gateway=go
# or the Java sidecar instead:
./server --gateway=java
```

## Client setup (runelite-android-rsps)

Custom-server mode via `custom-server.properties` in
`/sdcard/Android/data/net.runelite.mp/files/`:

```properties
jav_config=http://<PUBLIC_HOST>:43596/gateway/jav_config.ws
modulus=<modulus logged at gateway startup>
```

The modulus must match the gateway's RSA key; if `keys/rsa.txt` is
regenerated, update the client config.

## Live-verify checklist

1. Start with the env above; confirm modulus in the startup log.
2. RuneLite fetches jav_config, downloads cache over JS5.
3. Login with good and bad passwords.
4. In-world: render, move, chat, bank, trade; second client at the
   same time.
5. `curl` `/api/world-info`, `/api/league-content`,
   `/api/item-alchemy`, `/regions`; check ETag 304 revalidation.

## Known gaps

- Custom models endpoint returns an empty list (no Go model pipeline).
- League content rows absent (no league mode); plain-world response.
- Boat/world-entity deck hooks unwired; OPWORLDENTITY6/T/U dropped.
- ClientCachePatches/CustomSprites league refresh unported — plain
  cache is served.
- No JS5 fairness/queue caps.

# Phase 175 — Multiworld

Tyler: "implement multiworld". Census first, then first complete slice.

## Census (HEAD 9e6f6e6)

- One process = one world. `cmd/server/main.go` flags: root/port/tick/
  save-backend/gateway/no-cache. `buildServer` (server.go) loads
  world.json, accounts/display-names/punishments from the saves dir,
  saves via json|sqlite|memory, one tick engine, one HTTP/WS handler.
- World list: `internal/session/gateway.go` GatewayTarget serves
  `/gateway/jav_config.ws` + `/gateway/worldlist.ws` with exactly one
  world (id 1, PUBLIC_HOST, population 0, activity "tsps"). Binary
  format: u32 len, u16 count, per world u16 id, u32 flags, host NUL,
  activity NUL, u8 location, u16 population. **No port field** — the
  RuneLite client connects to host:43594 (gateway port fixed by
  client), so per-world routing is by host (distinct IP/hostname per
  world, or distinct gateway port + client config). The GAMELOGIN
  block (`internal/gateway/login/block.go`) carries no world id, so a
  single front-door gateway cannot route by world choice.
- Login: `session.Authenticate` + LoginDeps; already-online is
  per-process (adapter.onlineKeys + pendingName reservations).
  Reservations release on enter; nothing stops the same account
  logging into two processes sharing saves (dupe risk).
- Saves/accounts: accounts.json + display-names.json whole-file
  temp+rename writes from in-memory state (two processes = lost
  updates); punishment files append/rewrite; JSON saves atomic
  per-character; SQLite WAL + busy_timeout (multi-process safe).
  Paths overridable by env (TSPS_ACCOUNTS_FILE,
  LEGACY_PLAYER_SAVE_DIRECTORY, PLAYER_SAVE_DATABASE_PATH,
  TSPS_DISPLAY_NAMES_FILE) but no single shared-dir switch, and
  punishment dir derives from accounts dir.
- WorldAdmin port via WORLD_ADMIN_PORT env (per-process distinct).
  Gateway `--gateway=go|java|none` + GATEWAY_PORT per process.

## Slice landed this phase

1. `internal/multiworld`: worlds.json config (id/name/activity/host/
   gamePort/gatewayPort/members/flags/location), validation, binary
   worldlist for N worlds, jav_config for a chosen world, JSON world
   list, heartbeat registry (shared dir, TTL population), account
   lease store (shared dir, O_EXCL lease files + expiry + in-process
   refcount).
2. Server flags `--world-id`, `--worlds FILE`, `--shared-saves DIR`;
   env `WORLD_ID`/`WORLDS_FILE`/`SHARED_SAVES_DIR`. With `--worlds`,
   jav_config/worldlist advertise all worlds; `/api/worlds` JSON.
   Default (no flags) byte-identical single-world behavior.
3. `--login-server`: standalone process serving only jav_config /
   worldlist / `/api/worlds` (+health) from worlds.json + heartbeats;
   no game world, no cache.
4. Shared saves: `--shared-saves DIR` points accounts, display
   names, punishments, JSON characters, SQLite DB under DIR;
   accounts/display-names gain cross-process file lock + reload
   (mtime check on reads, lock+reload on structural writes);
   punishments reload on change. Account lease held from login
   through disconnect: same account on another world gets
   already-online (code 5).
5. Heartbeat: each world writes population to shared dir; worldlist
   population + `/api/worlds` online flag read it (stale = offline).

## Gaps / later slices

- RuneLite same-host worlds need distinct IPs (worldlist has no
  port) or per-world gateway port in client config.
- Cross-world chat/friends/PM, world hopping in-game, GE shared
  across worlds (per-process today), clan chat.
- Lease expiry: crashed world frees account after lease TTL
  (heartbeat-refreshed while online).
- Browser client world picker UI is client-side (TS client kept);
  `/api/worlds` gives it the data.

# Phase 76 plan — WorldAdmin admin panel

Upstream read (read-only, behavior only; no panel assets or code copied):
`server/plugins/tools/WorldAdmin.plugin.js` (389 lines),
`worldadmin/{Access,Http,Players,PluginZip}.WorldAdmin.js` (143/240/126/141),
panel asset inventory only (`page.html`, `panel.js`, `panel.css`,
`skill-icons.json`, Plex fonts — NOT copied; fresh UI per Tyler),
`WorldConfigStore.ts` (269), `WorldDefinition.ts` (325),
`WorldConfigCatalog.ts` (220), `WorldConfigDocs.ts` (101 — docs rendering,
not a route), `WorldSettingDeclarations.ts` (world + core declarations).

## Upstream census

### Listener / access (Access.WorldAdmin.js, plugin.js)
- Own HTTP listener, `WORLD_ADMIN_PORT` default 49600 (invalid → 49600;
  unset + `WT_SLOT` 1–99 → 49600+slot), `WORLD_ADMIN_BIND` honored only with
  `WORLD_ADMIN_TOKEN` set, and beyond loopback only if token matches
  `^[A-Za-z0-9_-]{24,}$`; otherwise loopback 127.0.0.1 with a logged note.
- Token: env `WORLD_ADMIN_TOKEN`, else generated 24 random bytes base64url,
  persisted `data/definitions/world-admin.token` mode 0600 (reused if it
  matches the pattern), else per-start memory token. Startup log prints URL
  + token source, never the token.
- Auth on every request: `Authorization: Bearer <token>` or cookie
  `wa_token_<port>` (HttpOnly, SameSite=Strict, Path=/), constant-time
  compare. `GET /?token=<token>` → 302 `/` + Set-Cookie; bad token → 401.
- Loopback mode: Host pinned to `localhost:<port>`/`127.0.0.1:<port>`/
  `[::1]:<port>` (DNS-rebinding guard) → 403. Writes: Origin absent or
  exactly `http://<host>` → else 403. No CORS headers ever.
- Headers: `Cache-Control: no-store`, `nosniff`, `X-Frame-Options: DENY`,
  `Referrer-Policy: no-referrer`. Body cap 1 MiB → 413. JSON routes require
  `application/json` → 415; body must be a plain object; `__proto__`/
  `constructor`/`prototype` keys rejected recursively → 400.
- `BROWSER_HOST=1` disables the listener. Optional Unix socket
  `TSPS_WORLD_ADMIN_SOCKET` (local panel) enables `POST /api/server/shutdown`.

### Routes (Http.WorldAdmin.js + plugin.js dispatch + Players)
| Route | Method | Behavior |
|---|---|---|
| `/` | GET | panel page (auth; `?token=` login redirect above) |
| `/panel/<asset>` | GET | allowlisted assets only: panel.js/css, skill-icons.json, 3 fonts |
| `/api/catalog` | GET | catalog + layers{localHash,localExists,localError?} + cache/map editor URLs (`PORT` env, default 3000, `?cache=1`/`?edit=1`) + mode + onlinePlayers/playerCount/botCount + playerProfile + jsonPlayerSaves + countdown{remainingSeconds,scheduled,available} + pending + lastFailure |
| `/api/preview` | POST | `{changes, localHash}` → plan {nextLocal,diff,warnings,errors} |
| `/api/apply` | POST | `{changes, localHash, seconds=60}` → write/restart (below) |
| `/api/cancel` | POST | cancel GameUpdate countdown → `{cancelled}` |
| `/api/players` | GET | rows for saved ∪ live non-bot players: username,id,online,rights,banned,muted,combat?,total? |
| `/api/players/save?name=` | GET | row + save subset {skills,inventory,equipment,banks,position,appearance,totalKills,deaths,highestKillstreak} (no credentials/tokens) |
| `/api/players/action?name=` | POST | `{action:"rights",rights:0..4}` / `{action:"kick"}` / `{action:"ban"\|"mute",enabled:bool}` → `{ok:true}` |
| `/api/plugins/import` | POST | raw `application/zip` body → 201 {name,version} |
| `/api/plugins/install` | POST | `{packageId,version}` → download GitHub release zip → 201 |
| `/api/plugins/delete` | POST | `{packageId}` → `{deleted:true}` |
| `/api/server/shutdown` | POST | only under `TSPS_WORLD_ADMIN_SOCKET` → 202 {stopping:true} |

Player name pattern `^[a-z0-9][a-z0-9 _-]{0,19}$` (case-insensitive), key =
lowercase with `_`→space. Saved players read from SQLite
(`PLAYER_SAVE_DATABASE_PATH`, profile prefix) or JSON dir
`data/saves/characters[/<profile>]`. Offline combat/total computed from
`skills.maxLevel` (first 7 = att/def/str/hp/ranged/prayer/magic).
Rights: live → setRights + save + flush; offline → updateOffline.
Kick: live only (409 offline), requestLogout. Ban/mute: punishment lists +
flush; ban+enabled also kicks. Action while shutting down / no persistence
→ 409. Unknown player → 404, bad name/rights/action → 400.

### Config (WorldConfigStore / WorldDefinition / declarations)
- Layers: shipped `data/definitions/world.json`, local
  `world.local.json` (hash = sha256 raw bytes, `""` absent; unparseable
  local → localError, page read-only, apply 409). Merge: top-level replace,
  `plugins`/`pluginConfig` merge key-by-key; object-form plugin entries
  normalized to switch + flat `Plugin:setting` pluginConfig.
- Changes: `{world?, plugins?, pluginConfig?}` only; `world` keys only the
  declared settings; `null` (or value equal to shipped) removes the local
  key. Plan validates merged world definition, plugin switches, declared
  option values (world + pluginConfig), warns on undeclared pluginConfig
  keys (kept), members options/plugins on F2P worlds, dependency cut-off
  when turning plugins off, and turning WorldAdmin itself off. Legacy
  `disabledPlugins` in local migrates to explicit `plugins` entries keeping
  the enabled set identical.
- World settings (WORLD_SETTING_DECLARATIONS): `name` string (default
  "Old School RuneScape"), `description` string (default ""), 
  `experienceMultiplier` number >0 (default 1), `spawn` json {x,y,z}
  (required in world.json), `gameframe` enum modern-resizable/modern-fixed/
  317-resizable/317-fixed (client default). Core pluginConfig:
  `commands:permissions` json (default {}). Plugin options come from each
  plugin's declared `config` (namespace:key, typed decl).
- Catalog: every plugin {name,file,area,description,members,dependsOn,
  defaultEnabled,shippedSwitch,localSwitch,enabled,loaded,awaitingLoad?,
  packageId?}, options {key,owner,decl,shipped,local,ownerEnabled} (core
  first, then first loaded declarer, else first unloaded), world options,
  membersWorld. Loaded = enabled ∧ not members-gated ∧ deps loaded
  (fixpoint); imported zips not yet executed are awaitingLoad.
- Apply modes: manual → write now, `{applied:"written",restartNeeded:true,
  plan}`; dev (nodemon) / supervised (`TSPS_SUPERVISED=1`, exit 75) →
  restart after write; players online → GameUpdate countdown (`seconds`
  1..86400) then write after saves, `{applied:"countdown",seconds}` 202;
  no GameUpdate → restart now 202 `{applied:"restarting"}`. Stale localHash
  → 409; plan errors → 400 with plan; pending restart → 409. Write is
  atomic (temp+rename), hash-checked, refuses unparseable current file.
  Plugin mutations refused (409) while a restart is pending/scheduled.

### Plugin zips (PluginZip.WorldAdmin.js)
- Zip = exactly 2 entries: `plugin.json` manifest {format:1,
  id `^[a-z][a-z0-9-]{0,63}$`, name `^[A-Za-z][A-Za-z0-9]{0,63}$`,
  version `^\d{1,6}\.\d{1,6}\.\d{1,6}$`, description ≤500} and
  `<Name>.plugin.js`; each entry 1..1 MiB, stored/deflate, unencrypted,
  UTF-8, CRC checked, JS syntax checked (vm.Script). Anything else → 400.
- Install downloads `github.com/RSPSApp/tsps-plugins/releases/download/
  <id>-v<version>/<id>-<version>.zip`, manual redirect only to
  `release-assets.githubusercontent.com`, 15 s timeout, ≤1 MiB, manifest
  id/version must match request; failures → 502.
- Save to `plugins/imported/<id>/` via staging dir + rename; name collision
  with any installed plugin (normalized) → 409; existing package → 409.
  Delete validates manifest id matches, removes dir; missing → 404.
  Enable/disable is the ordinary `plugins` switch + restart.

## Go seams
- Config: `internal/config` already loads world.json+world.local.json
  (merge/normalize/validate). Needs exported merged-validation for plan.
- Plugins: `internal/plugins` Hub (registered list, switches, loaded names,
  config declarations of loaded plugins, `ResolveEnabled`,
  `checkConfigValue` unexported). Needs a catalog snapshot + exported
  value check. Go plugins are compile-time: no JS execution, ever.
- Players: `game.World.Players()` (tick-owned), `Player.Username/IsBot/
  Skills().CombatLevel/TotalLevel/RequestLogout`; rights live in the
  carried save (`cmd/server` saveCoordinator, read by command gate);
  `persist.SaveStore` (json/sqlite/memory), `persist.Punishment`
  (Ban/Unban/Mute/Unmute/Banned/Muted, synchronous). Live reads/writes
  marshal onto the tick goroutine via the existing tickTaskQueue.
- Live-apply seam: `game.SetExperienceRate` (make atomic) — the only
  setting safely live-appliable. Everything else is read at boot
  (worldDef, hub switches/config, spawn, gameframe, name) → restart.
- Listener precedent: AgentMcp (`StartIfEnabled`, Server.Start/Stop).

## Design
New package `internal/content/worldadmin` (content entry 65/577, registers
plugin "WorldAdmin"; listener starts in Server.Start only if the hub loaded
it, so `plugins: {WorldAdmin: false}` turns the page off), fresh embedded
panel (`panel.html`/`panel.js`/`panel.css` written for this port), seams
injected from `cmd/server/worldadminwiring.go` (fakeable in tests).
Imported zips stored under `data/imported-plugins/<id>/` (Go has no
`plugins/` tree; they are catalogued awaitingLoad and never executed).

## Deviations (named)
1. No GameUpdate countdown / auto-restart (Tyler: no-countdown fallback):
   apply always writes world.local.json immediately and reports
   `restartNeeded` (false only when the diff is solely the live-applied
   experienceMultiplier, or empty); `mode` reports "manual"; countdown
   `{0,false,false}`, pending null; cancel → `{cancelled:false}`.
   `seconds` still validated. Restart is by hand / supervisor.
2. Imported plugin JS is stored + catalogued but never executed (Go
   compile-time plugins); no JS syntax check (no JS parser in stdlib).
   Enabling an imported plugin only flips its switch.
3. No Unix-socket mode / `/api/server/shutdown` (no local-panel supervisor
   in the Go deployment).
4. Panel assets are fresh and minimal: no skill icons / bundled fonts;
   unauthenticated `GET /` serves a static login shell (no data) instead of
   upstream's bare 401, so the token form is reachable, and the fresh
   static panel.js/panel.css load without a token (they carry no data);
   all APIs still require the token. `?token=` login unchanged.
5. Catalog `file`/`area` for compiled-in plugins: file = plugin ID,
   area = "content" (no plugin files on disk).
6. Core `commands:permissions` declaration: Go core declares no
   pluginConfig options (existing hub decision), so it is not catalogued;
   the key can still be written via pluginConfig (undeclared-key warning).
7. Legacy `disabledPlugins` migration converts to explicit false switches
   without the upstream enabled-set-identical refinement pass.
8. Saved-player listing goes through the active SaveStore (json/sqlite/
   memory) instead of reading files/SQL directly; profile is always main
   (Go server runs one profile), `playerProfile:"main"`.

## Verification
Unit tests per route family with fake seams: auth rejection (no/wrong
token, host, origin), catalog, preview/apply persist+hash+live-XP,
players list/save/actions, zip import/install/delete + zip-slip/traversal/
oversize/manifest rejects, access resolution (bind/token rules), panel
serving. Build/vet/gofmt, CGO-free build, full `-p 1` suite counted from
log, race on affected packages.

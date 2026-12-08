# Phase 71b Plan — AgentMcp Load + Perf + Vision

Coordinator plan, 2026-12-08. Builds on Phase 71a (`13455ad`,
7,054 tests, 60 packages, 77 tools). Tyler approved the 70/71
split 2026-12-07; this phase completes Phase 71: Load (3),
Perf (3), Vision (2) — 85 tools total (89 upstream −
QuestHelper 3 excluded − `find_similar_locs` held out).

Grounding: `agentmcp-survey-2026-12-07.md` §2/§4,
`PHASE70_PLAN.md`, `PHASE71A_PLAN.md`, PORT_STATUS gaps
53–54, upstream `~/tsps-bfd81e3/server/plugins/agent/mcp/`
(`Load` 141 lines, `Perf` 79, `Vision` 259) plus the TS core
instrumentation they read (`util/ServerPerf.ts`,
`PluginManager.executeHook`/`callArea` + perf snapshot,
`GameEngine.run`/`logTickLag`, `World.process` phases,
`Player.process` sub-phases). Tool names, schemas, result
shapes, and error strings below are from those sources.

## 1. Held out / excluded (unchanged)

- `loc-sizes.json` import still NOT approved: `find_similar_locs`
  stays excluded; `describe_object.sizes` null; `capture_style`
  wallSize null; `build_house` TS default gaps (gap 54(a)).
  Nothing in 71b touches these.
- QuestHelper tools (3) excluded — unported Java-bridge
  runtime.
- No new dependencies (go.mod stays at 3). Security posture
  unchanged: `AGENT_MCP=1` gate, 127.0.0.1 + Host allowlist.

## 2. Load tools (3)

TS semantics (Load.AgentMcp.js): real headless players (not
bots — bots skip the paths being measured), password
`loadtest`, `bot-skip-persistence` attribute set after login
so accounts are never saved, scattered via 20-probe
unblocked-tile search, wander on a tick-rate interval
dispatching `move` messages, cap 2000, login batches of 25.

| Tool | Inputs | Result |
| --- | --- | --- |
| `load_spawn` | count 1..500, x, y, z 0..3 =0, radius 0..64 =10, wanderChance 0..1 =0.1, prefix `^[a-z]{1,6}$` ="load" | `{spawned, failed, errors[≤5], loadPlayers, playersOnline}`; cap error `At most 2000 load players; <n> already online` |
| `load_despawn` | prefix? (same regex) | `{removed, loadPlayers}` |
| `load_status` | — | `{loadPlayers, playersOnline, spots: {"<x>,<y>,<z> r<radius> wander=<chance>": n}}` |

Go design:

- Login core refactored out of the Session `login` tool into
  `headlessLogin(username, password)` (Connection +
  login/handshake Dispatch + wait `Entered()`/`LoginFailure()`
  + `registerHeadless`); `login` keeps its normal-player drop
  and onboarding emit; load logins do neither (TS parity:
  load players keep the MCP DEVELOPER grant; the
  normal-player drop is the Session tool's).
- `load_spawn` runs logins in batches of 25 concurrent
  goroutines (TS `Promise.all`); each success then marshals
  onto the tick: `SetAttribute("bot-skip-persistence", true)`
  + `SetLocation(randomTile)` (TS `moveTo`). `randomTile`:
  20 probes of `World.RegionManager().Blocked` (the exact
  `RegionManager.blocked` port), fallback the centre tile.
  Names are `prefix<nextIndex+i>`; `nextIndex` = max numeric
  suffix among registry keys with the prefix, +1.
- Registry: `rt.loadPlayers map[string]*loadEntry` under its
  own mutex (TS module-scope Map; Go handlers run on HTTP
  goroutines). Entries hold the `*game.Player` + spec;
  player pointers are only dereferenced on the tick.
- Wander: a step in the existing `TickStart` hook after the
  marshal drain (tick goroutine, once per tick — the Go form
  of TS's tick-rate `setInterval`). Per entry: prune if
  `World.PlayerByName(name) != entry.player`; skip if
  `rand >= wanderChance` or the movement queue
  `HasPendingWork()`; else `sendPackets(buildMovePacket)`
  to a fresh `randomTile`. Empty registry = no-op (TS clears
  its interval; the Go step is one map-length check).
- `load_despawn`: marshaled; matching entries (prefix filter
  or all) that are online get `RequestLogout()` (TS
  `requestLogout`); entries deleted; headless registration
  dropped. Count is entries removed (TS counts deleted
  entries, online or not).
- `load_status`: marshaled count of online entries grouped
  by the TS spot key (JS number formatting for
  wanderChance); `playersOnline` = `World.Players().Len()`.
- Skip-persistence: Go save paths currently proxy the
  attribute with `IsBot` (savewiring struct note). Add
  `skipPersistence(p) = p.IsBot || p.GetAttribute(
  "bot-skip-persistence") == true` and use it at every
  savewiring gate (snapshot, autosave schedule + run,
  shutdown snapshot), so a load player's disconnect/autosave/
  shutdown writes nothing and the carried entry is dropped
  without a write. The attribute is not
  `PersistAttribute`-registered, so it never reaches disk
  itself. Pinned by a savewiring test (attribute holder →
  no save file) and the live load leg (no `loadN` save
  files after despawn).

## 3. Perf tools (3) + instrumentation

TS reads two core collectors. Go has neither (explicit gaps:
`engine.go` header, `hooks.go:451-453`). Build both.

### 3.1 ServerPerf (`internal/game/serverperf.go`)

Port of `util/ServerPerf.ts` minus the snapshot-file writers
(env-gated log files; not read by any tool — named in
gap 55):

- Ring of 300 tick samples `{tickNumber, driftMs,
  durationMs, players, npcs, tasks, phases map[string]ms}`.
- `BeginTick(tick, driftMs, players, npcs, tasks)`,
  `AddPhase(name, d)`, `MeasurePhase(name, fn)`,
  `EndTick(durationMs, players, npcs, tasks)`,
  `Summary(limit)` → TS shape `{ticks, avgTickMs, maxTickMs,
  avgDriftMs, maxDriftMs, lastTickNumber, lastPlayers,
  lastNpcs, lastTasks, topPhases[≤20]{name,totalMs,avgMs,
  maxMs}}` (phase avg = total/actualCount; sort by total
  desc; empty → zeros).
- Owned by `World` (`World.Perf()`), created in `NewWorld`.
  The open sample and phase map are tick-goroutine-owned:
  `Begin/End` and all phase adds run on the tick goroutine;
  `Summary` is only called marshaled onto the tick (MCP
  handlers) — no locks on the hot path. `AddPhase` with no
  open sample is a no-op (TS parity).
- Engine wiring: `Engine` computes drift exactly as
  `logTickLag` (first firing 0; else
  `round(startedAt − expectedAt)`, schedule advance/reset
  already in the loop) and measures tick duration in
  `runTick`. New optional hooks `PerfBegin(tick, driftMs)` /
  `PerfEnd(tick, durationMs)`; `cmd/server` wires them to
  `world.Perf()` with counts from
  `Players().Len()`/`NPCs().Len()`/`Tasks().Count()`
  (recounted at end, TS parity). Skipped firings produce no
  sample and the tick number jumps (TS parity).
- Phase instrumentation: `World.runPhase` measures
  `world.<name>` (Go phase names already mirror TS;
  Go-only phases `tick_start`/`shops`/`npc_activation`
  record under their own names). `Player.Process` measures
  the TS sub-phases at the matching segments:
  `player.process.client_input` (packet drain + turn
  handler), `.combat_hits`, `.timers`,
  `.combat_pre_movement`, `.movement`,
  `.combat_post_movement`, `.npc_aggression`, `.area`,
  `.prayer_drain`, `.stats`. One combat phase:
  `combat.process.can_attack` around
  `CanAttackPermission`. TS's deeper phases
  (`combat.process.can_attack.*` sub-steps, `network.flush.*`,
  `task.*`, `world.collect_nearby_npcs` nesting,
  `player.process.walk_to_interaction` — Go resolves
  walk-to in the world sweep) are not instrumented; named
  in gap 55.
- Overhead discipline: ServerPerf is always collected in TS;
  Go matches — per phase two monotonic clock reads
  (`time.Now`) + one map add on the tick goroutine.
  ~20 world phases + ~10 player sub-phases per player per
  tick; no allocation beyond the per-tick phase map (reused
  across ticks by clearing, TS allocates per tick — Go
  keeps one map, cleared at BeginTick; sample stores a
  copy of phase totals only for phases that ran... samples
  need per-tick phase values for max/avg, so each sample
  keeps its own small map — allocate per tick, 300-ring
  bounded).

### 3.2 PluginPerf (`internal/plugins/perf.go`)

Port of PluginManager's perf branch:

- `perfEnabled atomic.Bool` (default off), stats map
  `{plugin → {calls, errors, totalNs, maxNs, maxEventName,
  maxHandlerName, events{event → {calls, errors, totalNs,
  maxNs, recent[128]}}}}` under a mutex (Go emits run on
  tick + session goroutines; TS is single-threaded).
- `executeHook` gains the TS perf branch: disabled → one
  atomic load, handler runs exactly as today. Enabled →
  time the handler; a recovered panic counts `errors`.
  Event name = the emit label with TS's profile-name
  mapping (`login→player_login`, `logout→player_logout`,
  `disconnect→player_disconnect`,
  `map_square_change→player_map_square_change`; TS
  `custom_event:<name>` profile names — Go labels already
  carry that form). Handler name: TS uses
  `hook.handlerName ?? handler.name`; Go derives the short
  function name via `runtime.FuncForPC` (deviation named in
  gap 55; `withProfileLabel`/`profileName` stay unported).
- Area calls: `isolatingAreaCaller` times each method when
  enabled, event `area:<method>`, plugin = area plugin
  name or area name, handler `<areaName>.<method>` (TS:
  constructor name — Go has no constructor names; named in
  gap 55).
- Dialogue hooks are NOT timed (TS does not route them
  through executeHook — parity).
- Snapshot: TS row shape `{pluginName, calls, errors,
  totalMs, avgMs, maxMs, maxEventName, maxHandlerName,
  topEventName, topEventCalls, topEventTotalMs,
  topEventAvgMs, topEventP95Ms}` (p95 = ceil-rank over the
  last ≤128 durations of the top event), sorted by totalMs
  desc, sliced to limit. Exposed on `Api`
  (`PluginPerfSnapshot/ResetPluginPerf/SetPluginPerfEnabled/
  PluginPerfEnabled`, the `api.core.PluginPerf` analogue)
  for the MCP tools; the hooks.go "no perf profiling" gap
  comment is updated.

### 3.3 Tools

- `server_perf{ticks 1..300 =60}` → marshaled
  `Summary(ticks)` with TS `ms()` rounding (3 decimals) on
  avg/max tick+drift and phase fields.
- `plugin_perf{profiling? on|off, reset=false, limit
  1..50 =15}` → set/reset then `{profiling, plugins:[rows]}`
  with ms() rounding on the ms fields.
- `perf_sample{seconds 5..180 =30, limit =15}` → enable +
  reset (marshaled), sleep `seconds` on the HTTP goroutine,
  then marshaled `{seconds, playersOnline, loadPlayers,
  server: Summary(round(seconds*1000/tickMs)), plugins}`;
  profiling restored off if it was off. `loadPlayers` =
  load registry size (TS `loadPlayerCount()`).

## 4. Vision tools (2)

Direct port of Vision.AgentMcp.js: the Go tool is a spawn
wrapper around the TS client harness
(`client/tests/vision-capture.browser.cjs`, 1,111 lines,
read-only reference in `~/tsps-full`). Results are file
paths as text; the agent reads PNGs back.

- Tools: `vision_screenshot{player, yaw? 0..2047, pitch?
  0..512, run? 1..60, label? 1..60}` and
  `vision_clip{player, yaw?, pitch?, run?, label?,
  seconds 1..30 =8}`. No online pre-check (TS parity: the
  harness logs the player in, taking over any headless
  session). Password: `VISION_BOT_PASSWORD` env, default
  `vision1234`.
- Export layout under `<exportsRoot>/<run>/`:
  `logs/run.log`, `logs/harness-t<TICK>-<label>.json`,
  `screenshots/t<TICK>-<label>.png`,
  `videos/t<TICK>-<label>.mp4` (+ `<base>-frames/` fallback,
  deleted after a video builds unless
  `VISION_KEEP_FRAMES=1`). Run id = sanitized `run` label
  or `<ISO-stamp>-<username>`; tick = world process cycle
  (atomic read; TS `getProcessCycle`), zero-padded to 7.
  `uniquePath` suffixes `-2`, `-3`, …
- Env: `VISION_EXPORTS=0|false|off` → captures to
  `<tmp>/tsps-vision/<run>/`, no logs/harness JSON;
  `VISION_EXPORT_DIR` overrides the exports root (default
  `<cwd>/exports` — the Go form of TS's worktree root);
  `VISION_CLIENT_URL` overrides the client URL (default
  `http://localhost:3000`); `VISION_HARNESS_PATH` overrides
  the harness script (default
  `<cwd>/client/tests/vision-capture.browser.cjs` — the TS
  worktree-relative resolution; the smoke leg points it at
  `~/tsps-full/...`); `VISION_NODE` overrides the node
  binary (default `node` from PATH). `VISION_CHROME_PATH` /
  `VISION_CHROME_FLAGS` are read by the harness itself and
  pass through the environment.
- Harness run: `exec.CommandContext` with budget
  `max(60s, timeoutMs)` (screenshot 240s; clip
  240s + seconds), stdout/stderr captured; summary = last
  stdout JSON line carrying an `ok` key; `wallMs` added.
  Error strings TS-verbatim: `vision harness missing:
  <path>`, `vision harness exceeded <budget>ms`,
  `vision harness failed to run: <err>`, `vision harness
  produced no summary (exit <code>): <stderr[:300]>`,
  `vision capture failed: <error>` (+
  ` (typeDecodeFailures <json>)` when present). The handler
  blocks only its HTTP goroutine — the tick keeps running
  (the Go form of TS's async-spawn deadlock note).
- Results TS-verbatim: screenshot `{run, exported,
  screenshot, tick, camera, client, ms,
  typeDecodeFailures?}`; clip `{run, exported, video,
  videoCodec, videoError, frames, framesDir,
  framesDeleted, screenshot, tick, ms,
  typeDecodeFailures?}`. Run-log lines TS-shaped.
- The harness hard-requires a WebGPU-capable Chromium
  (`navigator.gpu` probe; throws `no WebGPU-capable
  Chromium found. Tried: …`). This VM has no system Chrome;
  the Playwright `chromium_headless_shell-1255` is used via
  `VISION_CHROME_PATH`. WebGPU probe (2026-12-08, 3/3
  runs): `--enable-unsafe-webgpu --use-gl=angle
  --use-angle=swiftshader` yields adapter
  google/swiftshader + device; neither half works alone.
  The harness's own probe gates only on `!!navigator.gpu`
  and would pass adapter-less combos, failing later in the
  renderer — the leg sets
  `VISION_CHROME_FLAGS='["--no-sandbox",
  "--disable-dev-shm-usage","--enable-unsafe-webgpu",
  "--use-gl=angle","--use-angle=swiftshader"]'`. If the
  renderer still fails under SwiftShader, the vision leg
  proves the honest error path and gap 55 names the blocker
  with evidence — results are never faked.

## 5. Live legs (smoke71b, game port 47172, MCP 49700)

Fresh server per leg on smoke-root data copies (71a
`run_leg.sh` pattern); per-leg RESULT lines saved.

- **load**: `load_spawn` 8 at Lumbridge (3222,3218,0)
  radius 10 wander 1.0 → spawned 8; `load_status`
  loadPlayers 8 + spot key; observe a load player near the
  spot; positions change across ~10 ticks (wander proof);
  `load_despawn` prefix → removed 8, status 0; no `loadN`
  save files in the smoke root (skip-persistence proof);
  `list_players` clean.
- **perf**: `server_perf` → ticks >0, avgTickMs >0,
  `world.process_players` in topPhases; `plugin_perf`
  profiling on → rows with calls >0 after a settle;
  `perf_sample` 5s idle vs 5s under `load_spawn` 25
  (wander 1.0): loaded sample reports loadPlayers 25,
  playersOnline ≥25, and plugin hook calls + process
  phase totals move up vs idle (numbers move with load).
- **vision**: static client build (`BUILD_PATH` into
  smoke71b, `REACT_APP_SERVERS_JSON` → 127.0.0.1:47172,
  `REACT_APP_CACHE_BASE_URL=/caches/`) served by a local
  static server with the seed cache linked at `/caches/`;
  MCP `login` visionbot/vision1234 + `::tele` Lumbridge;
  `vision_screenshot` → PNG exists, >10 KB, PNG magic,
  IHDR 1280×800, summary ok; `vision_clip` 3s → MP4
  exists non-empty (ffmpeg present) or frames fallback
  reported honestly. Artifact kept in smoke71b. WebGPU
  failure path per §4 if the probe fails.
- **regression**: handshake (`tools/list` = 85 tools),
  login→observe, one 71a edit tool (`spawn_npc` +
  `remove_npc`) still passes.

Repo `git status` verified clean after legs (smoke-root
copies only; vision exports under smoke71b via
`VISION_EXPORT_DIR`).

## 6. Verification

- `go build ./...`, `go vet ./...`, `gofmt -l .`,
  `CGO_ENABLED=0 go build ./...` clean. go.mod unchanged.
- One serialized verbose suite to
  `~/workspace/phase71b-test.log`, counted from the log.
  Baseline 7,054 tests, 60 packages.
- Full race to `~/workspace/phase71b-race.log`
  (`GOTMPDIR=/home/hatch/.gotmp`, `-timeout 60m`); partial
  log after a restart = re-run in full. Load registry +
  perf stats + wander are the race risk.
- Docs: PORT_STATUS gap 55 (71b residuals); gap 53(a)/
  54(b) updated (Load/Perf/Vision landed); phase paragraph;
  content row stays 57 of 577. Engine/hooks gap comments
  updated where the instrumentation lands.
- Local commit `Phase 71b: AgentMcp Load/Perf/Vision
  (<N> tests)`; parent pushes + archives.

## 7. Completion

**Done 2026-12-08.** All 8 tools live (85 total).

- `go build ./...`, `go vet ./...`, `gofmt -l .`,
  `CGO_ENABLED=0 go build ./...` clean. go.mod unchanged
  (3 deps).
- Serialized suite `~/workspace/phase71b-test.log`:
  exit 0, **7,085 tests** (5,764 top-level + 1,321
  subtests), 60 packages, 0 failures. Baseline 7,054 →
  +31 new tests (ServerPerf 6, PluginPerf 7, Load/Vision
  tools 14, save-skip 1, tick tasks 3).
- Race `~/workspace/phase71b-race.log`: exit 0, 60/60
  ok, 0 DATA RACE warnings. (First race attempt was
  killed by a runtime restart at 36/60 and re-run in
  full.)
- Live legs (smoke71b, port 47172): **4/4 PASS, 65
  checks** — load 19, perf 17, vision 12, regression
  17. RESULT lines in
  `/home/hatch/smoke71b/smoke71b-<leg>-run1.log`.
- Engine fix beyond the plan's tool surface: login
  activation marshaled onto the tick goroutine
  (`cmd/server/ticktasks.go`) after the first load-leg
  run crashed the server (`fatal error: concurrent map
  writes`, farming onPlayerLogin under 8 concurrent
  logins). Enter still returns only after activation
  (emit-before-bootstrap preserved); 10s fallback runs
  inline if no tick drains (shutdown edge).
- Vision findings (evidence in gap 55(d)): WebGPU
  adapter+device work under SwiftShader combo d, but
  the headless shell destroys the device on swapchain
  resize (`SharedImageBackingFactory` has no
  WebgpuSwapChainTexture backing) → blank scene. The
  leg captures through the Go-added `VISION_RENDERER=
  webgl` (default stays webgpu): real 1280×800 scene
  PNG + ffmpeg MP4 clip verified. Screencast frames
  trickle (~1 per few seconds); the 20s clip produced
  a video. /tmp tmpfs (512M) filled by leaked harness
  profiles once starved CacheStorage; the leg clears
  stale vision-cap-* profiles first.
- Save-skip live proof: Go writes no character file
  at account creation, so the leg's control is a
  normal player's logout writing its file while
  load1's never appears.
- Docs: PORT_STATUS gap 55 written; gap 53(a)/54(b)
  updated; phase paragraph added; content row stays
  57 of 577.
- Local commit `Phase 71b: AgentMcp Load/Perf/Vision
  (7085 tests)`; parent pushes + archives. Tree clean
  except parked untracked GATEWAY_SURVEY.md.

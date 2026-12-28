# Phase 171 — WorldAdmin system monitor

HEAD e824b3d (gateway login flush fix). Tyler asked for a system
monitor in WorldAdmin. NOTE: uncommitted Phase 170 quest files are
in the tree (final-5 quests, interrupted for the gateway fix) — this
phase does not touch or commit them; full-suite verification runs in
a clean worktree if they break the build. Server down, no deploy;
parent pushes/archives.

## Census

- Panel: `internal/content/worldadmin/` — fresh Go-served
  panel.html/panel.js/panel.css (embedded), tabs Dashboard / Config /
  Players / Bots / Plugins, routes in handler.go behind the token
  check. Seams installed by `cmd/server/worldadminwiring.go`;
  live-player reads marshal onto the tick goroutine via
  `adapter.tickTasks`.
- Tick facts already collected: `game.ServerPerf` (300-tick ring,
  avg/max tick ms, drift, entity counts, top phases; tick-goroutine
  owned, Summary must run there) bracketed by Engine PerfBegin/
  PerfEnd in cmd/server. No new tick instrumentation needed.
- Players/bots online: existing `Seams.LivePlayers`.
- Gateway sessions: not counted anywhere. `gatewayConn` demuxes
  JS5 (15) vs login (14); `gatewayLogin` runs the in-game session.
  Process-wide atomic counters in cmd/server (gatewaywiring.go)
  are the seam: enabled/port, live connections, live JS5
  connections, live in-game sessions, total successful logins.
- CPU/RAM: no deps allowed beyond stdlib. Linux `/proc` gives real
  numbers (the phone VM / distrobuilder / u-root targets are all
  Linux): `/proc/stat` system CPU, `/proc/self/stat` process CPU
  ticks, `/proc/self/status` RSS/peak/threads, `/proc/meminfo`
  system RAM/swap, `/proc/loadavg`. Go runtime adds goroutines,
  heap/GC (runtime.ReadMemStats), GOMAXPROCS, uptime from a
  package-init timestamp. Non-Linux: `/proc` reads fail and those
  fields report null (panel shows n/a); runtime fields still real.

## Design

- `GET /api/monitor` (token-gated like every API route) returns one
  JSON snapshot: process/system CPU %, load averages, process RSS +
  Go heap/GC, system RAM/swap, goroutines, uptime, players/bots,
  NPCs/tasks, tick rate/avg/max/drift/budget/top phases, gateway
  enabled/port/connections/JS5/sessions/logins.
- CPU % is a delta between successive polls (stateful sampler, no
  background goroutine): first poll after boot reports null, the
  panel's 2 s auto-refresh makes every later poll real. Process %
  is percent of total capacity across all cores (bar-friendly),
  with core count alongside.
- Game-side facts come through a new nil-safe `Seams.Monitor`
  func returning `worldadmin.MonitorInfo`; wiring marshals onto
  the tick for ServerPerf/world counts (existing pattern) and
  reads gateway atomics directly. Nil seam = runtime-only monitor.
- Panel: new Monitor tab, card grid (phone-friendly, wraps to one
  column), usage bars, CPU/tick sparkline from poll history,
  auto-refresh every 2 s only while the tab is visible.
  panel.js cache-bust bumped to ?v=3.

## Method / verification

New `monitor.go` + `monitor_test.go` in worldadmin (proc parsers
and sampler delta math unit-tested on fixtures; endpoint auth +
shape + nil-seam degradation tested through the handler fixture).
Wiring changes in cmd/server (worldadminwiring seam + tickRateMs,
gateway counters). Build/vet/gofmt, CGO-free arm64 build, race on
worldadmin, ONE full suite counted as actually ran (clean worktree
at HEAD + this phase if Phase 170 files break the main tree).
Commit locally only monitor files; never GATEWAY_SURVEY.md /
PHASE139_PLAN.md / caches / Phase 170 quest files. No push/deploy.

Gaps: CPU % needs two polls (first is null); `/proc` fields are
Linux-only (null elsewhere); uptime is process uptime from package
init, not engine start; not live/phone-verified (server down).

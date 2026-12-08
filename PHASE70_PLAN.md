# Phase 70 plan — AgentMcp core

Status: IN PROGRESS (2026-12-07). Parent HEAD `bf28493`
(Phase 69: food eating + hardening, 6,936 tests, 59
packages). Tyler approved this phase 2026-12-07
("Approve import + hand-rolled + 70/71 split").

## 1. Scope

Port the upstream AgentMcp plugin's **core slice**: a
hand-rolled MCP (Model Context Protocol) server over
Streamable HTTP that lets an MCP client drive an online
player for testing, plus the 41 drive-a-player tools
(Session 3, World 14, Travel 1, Dialogue 4, Bank 3,
Shop 3, Social 6, Testing 7). Actions are injected as
wire packets through the normal `Connection.Dispatch`
path, so they behave exactly like a real client's
clicks. A `login` tool brings a player online headlessly.

Upstream sources (commit bfd81e3, read-only):
`server/plugins/agent/AgentMcp.plugin.js` (134 lines),
`mcp/Context.AgentMcp.js` (398), `mcp/Session` (49),
`mcp/World` (319), `mcp/Travel` (403) +
`mcp/TravelRoutes` (295), `mcp/Dialogue` (93),
`mcp/Bank` (65), `mcp/Shop` (59), `mcp/Social` (126),
`mcp/Testing` (161), `data/transports.json`
(657,704 B, SHA-256 `30a0c94c…e557`, BSD-2 in header).

Out of scope (Phase 71): Edit* (33 tools), Cache (4),
Load (3), Perf (3), Vision (2). Out indefinitely:
QuestHelper (3) — needs the unported Java-bridge
runtime. `loc-sizes.json` is NOT imported (Phase 71
decision).

Survey: `~/workspace/goals/tsps-go-server-port/files/
agentmcp-survey-2026-12-07.md`. Dispatch packet:
`phase70-dispatch-packet-2026-12-07.md` (same dir).

## 2. Data import (Tyler-approved 2026-12-07)

`data/definitions/transports.json` — verbatim copy of
upstream `data/transports.json`, 657,704 B, SHA-256
`30a0c94ca6493b4d7536c200d8f04bc9ee825c8284fc3d5a85ff7dc51ef2e557`
(verified before copy; Phase 65/67 hash-pin precedent).
Pinned by test. Loaded at boot by the travel planner;
absent file = travel tools report unavailable (TS
parity is moot — TS bundles it; Go boot must not fail
without it, matching other definition loaders).

## 3. Architecture

Package: `internal/content/agentmcp/` (content entry,
row 57 of 577), registered like other content
(blank import in `cmd/server/pluginwiring.go` +
`cmd/server/agentmcpwiring.go`). The MCP HTTP listener
is started from wiring only when `AGENT_MCP=1`.

### 3.1 Transport (hand-rolled, isolated)

`transport.go`: JSON-RPC 2.0 envelope + MCP methods
`initialize`, `ping`, `tools/list`, `tools/call`,
notifications (202, no body). Stateless: no
`Mcp-Session-Id` issued; one JSON-RPC message per
POST; answers `application/json`. Protocol-version
negotiation: echo the client's version if in
{2024-11-05, 2025-03-26, 2025-06-18, 2025-11-25}, else
answer the latest supported. Unknown method → -32601;
parse error → -32700; invalid request → -32600.
Tool results: `{content:[{type:"text",text:"<JSON>"}]}`,
errors as `isError:true` with the message (TS parity:
error text written for an agent to self-correct).

HTTP layer: own listener, bind `127.0.0.1` only
(refuse any other bind host), paths starting with
`/mcp` only (404 elsewhere; TS `startsWith` parity),
Host allowlist `127.0.0.1:<port>` /
`localhost:<port>` (403 otherwise), port 49700
(`AGENT_MCP_PORT` override). Env gate: `AGENT_MCP=1`
exactly; unset/other → no listener at all.

Android exclusion: the listener starts only from
`cmd/server` wiring behind the env gate, and binds
loopback only. The Android build never sets
`AGENT_MCP`, so no listener exists on-device; the
sidecar pattern cannot expose 49700 because nothing
listens. (Belt-and-braces: wiring refuses to start if
the configured bind host is non-loopback.)

The transport sits behind a small internal interface
(`Tool{Name, Description, Schema, Handler}` +
`ServeHTTP`) so an SDK swap stays a transport-only
change. No new dependencies.

### 3.2 Tick marshaling (the race-risk core)

Game state is tick-goroutine-owned (`World.Process`,
`internal/game/world.go:593`). Every tool handler
executes on the tick goroutine: the HTTP goroutine
enqueues a closure on a marshal queue; `World.Process`
drains it at tick start (a `runPhase`-style hook);
results return over a channel. `sleepTicks` waits on
`World.ProcessCycle()` (atomic, world.go:446) from
the HTTP goroutine between marshaled steps. `settle()`
polls are marshaled reads, never direct field reads.
The race run is the proof.

### 3.3 Context equivalent

- **Session registry**: per-player tracking installed
  on login while MCP is enabled: game messages,
  varp/varbit latest values, interface open/close,
  widget last-text, animation/force-chat recency —
  via recorder hooks on Session send paths.
- **Status object**: every player-acting tool returns
  position, hitpoints, busy reasons, open
  dialogue/interface, area, and messages/client
  updates since the last call (TS field names).
- **settle()**: per tick (1..maxTicks): arrived (x/y
  match, z ignored) > waitingOn (dialogue/interface) >
  idle (2 still ticks → stuck with target, idle
  without); else timeout. TS precedence exactly.
- **nearby()**: NPCs/objects/ground items within
  radius (default 15), multiloc per-player resolution,
  boat-deck dual-space handling.
- **nearest()**: name resolution with self-correcting
  errors ("Nothing named X within N tiles; nearby: …").
- **clicks()**: greedy [50,10,5,1] decomposition for
  shop buy/sell (max 50 clicks). Bank withdraw/deposit
  do NOT decompose: Withdraw-All, or one dispatch of
  dialogue_amount + Withdraw-X (TS Bank.AgentMcp.js).

### 3.4 Packet builders

Go injects wire packets (`protocol.Packet`,
opcode+payload) through `Connection.Dispatch`
(connection.go:292); TS injects decoded objects.
Builders for the ~20 core message types, payload
layouts taken from Go's own listener decoders:
login, handshake, logout, move, npc_option,
object_option, ground_item_action, inventory_action
(+ IF_BUTTON_SUB sub-op), inventory_use_on
(item/npc/loc/ground/player), widget_action, chat,
dialogue continue/choose (widget), dialogue_amount,
dialogue_input, interface_close, player_option,
spell_on_npc, spell_on_player, friends_chat_action,
private_message, clan_chat. `send_packet` covers
every Go-supported type; `plugin_message` /
`movement_input` stay no-ops (Go dispatch drops
them — documented deviation). Unknown fields error
usefully, never silently no-op.

### 3.5 Headless login + rights

`login`: `NewConnection(NewHeadlessChannel(...))` +
Dispatch(login+handshake), wait `Entered()` /
`LoginFailure()`. New name creates the account (TS
parity). `onboarding:"show"` is a documented no-op
(no character-designer content in Go).

Rights: while MCP is enabled, every non-bot login is
granted DEVELOPER for the session; the saved rank is
restored on logout **before persistence**. The
`agent-mcp:normal-player` custom event drops a
headless login back to NONE (normal combat damage);
the `command` tool re-elevates per call only.

**Autosave safety (Go must not ship TS's hazard):**
the granted rank must never reach disk. Mechanism:
the grant lives only in runtime state; every
persistence path (logout save, autosave, shutdown
save) writes the *saved* rank, not the granted one —
implemented by keeping the original rank alongside
and substituting it at save time (grounded against
savewiring at implementation; pinned by test + live
leg: after logout the save file shows the original
rank; an autosave mid-session likewise).

### 3.6 Long-distance planner (plan_route / travel_to)

Go `RouteFinder` is 128-tile and single WALK clicks
over ~64 tiles route nowhere (Phase 12 gap).
`plan_route` (read-only, ≤319 tiles, same plane):
staged RouteFinder chaining over intermediate
waypoints + door/gate candidate scan via
ObjectRegistry. `travel_to`: graph over
transports.json (doors, stairs, ladders, boats,
shortcuts) + walk segments via the staged planner;
every hop is a normal click through Dispatch;
`retryFailed` routes around failed transports;
`skipWalks` hops along the path instead of walking
(except near Area changes / wilderness). Unlock
queries (`canoes:stored-axe`, `diary:is-complete`)
emit hub custom events; unanswered = locked (TS
parity; diaries unported).

### 3.7 advance_time

Emits `agent:advance-time`; returns which consumers
handled it. Consumers shipped: Farming (per-player
time-offset seam over wall-clock growth) and
birdhouses (tick-based, Hunter). TS's other
consumers (DesertHeat, BankPin, Clans,
GnomeRestaurant, GOTR, NMZ, TroubleBrewing) are
unported minigames — named as residuals; unhandled
reports match TS behavior for non-opted plugins.

## 4. Tools (41)

Names, argument shapes, and result shapes match TS
(`mcp/*.AgentMcp.js`). Shared schemas: `player` =
username; `amount` = int ≥1 or `"all"` (default 1);
`ticks` = int 0..50 (default 3).

- Session: `login`, `logout`, `disconnect`.
- World: `list_players`, `observe`, `plan_route`,
  `walk_to`, `interact`, `npc_option`,
  `object_option`, `ground_item_option`,
  `inventory_option`, `use_item`, `close_interface`,
  `chat`, `send_packet`, `wait_ticks`.
- Travel: `travel_to`.
- Dialogue: `dialogue`, `dialogue_continue`,
  `dialogue_choose`, `dialogue_amount`.
- Bank: `bank`, `bank_withdraw`, `bank_deposit`.
- Shop: `shop`, `shop_buy`, `shop_sell`.
- Social: `social`, `friend`, `friend_rank`,
  `private_message`, `clan_chat_setup`, `clan_chat`.
- Testing: `command`, `can_attack`,
  `set_npc_hitpoints`, `can_teleport`,
  `player_option`, `cast_spell`, `advance_time`.

Known partial parity (documented in gap entry):
`player_option` 4–8 dropped (onPlayerOption family
unported); `send_packet` plugin_message /
movement_input no-ops; `clan_chat_setup` setup-screen
flow verified against Go relations widgets at
implementation.

## 5. Verification

- build/vet/gofmt/CGO0 clean; serialized verbose
  suite counted from `~/workspace/phase70-test.log`;
  race (`-timeout 60m`, GOTMPDIR) to
  `~/workspace/phase70-race.log` — partial log after
  restart = re-run.
- Live legs `/home/hatch/smoke70/`, game port 47170,
  MCP 49700, fresh server per leg. Scripted JSON-RPC
  client drives: login → observe → walk → Doric's
  Quest dialogue start → bank deposit/withdraw →
  shop buy → combat kill → travel_to
  Lumbridge→Varrock → logout, save shows original
  rank. Security legs: `AGENT_MCP` unset → port
  closed; bad Host → 403; non-loopback bind refused.
  MCP-client smoke: initialize + tools/list (41
  tools) + one tools/call (curl-shaped; state tool
  used).
- Harness: real 30,827 spawns; spawn drain ~124s;
  cache `/home/hatch/smoke27/seed-root/caches/
  osrs-242_2026-11-03`. Never touch live36 (43594).

## 6. Completion

Status: COMPLETE (2026-12-08). Local commit
"Phase 70: AgentMcp core (6985 tests)" (parent
pushes + archives).

- `go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean.
  No new dependencies (go.mod unchanged: 3 deps).
- Serialized suite (`go test -v -p 1 -count=1
  ./...` to `~/workspace/phase70-test.log`,
  counted from the log): exit 0, 60 packages,
  6,985 passing (5,664 top-level + 1,321
  subtests), 0 failures. +49 top-level over
  Phase 69's 6,936.
- Race: `GOTMPDIR=/home/hatch/.gotmp go test
  -race -p 1 -timeout 60m ./...` to
  `~/workspace/phase70-race.log`: clean (exit
  0, 60/60 ok, 0 DATA RACE warnings; one
  restart-interrupted partial run re-run in
  full).
- Live legs (`/home/hatch/smoke70/`, game 47170,
  MCP 49700, fresh server per leg, Python
  JSON-RPC client `mcp.py`): 11/11 PASS, 74
  checks — handshake 13, login_observe 13,
  dialogue 6 (Doric's Quest started, varp 31),
  bank 5, shop 6, combat 3 (goblin killed,
  player hurt), travel 4 (spawn -> Varrock,
  184 tiles walked), rights 5 (save keeps rank
  0), testing 10, social 8, security 1 (port
  closed without `AGENT_MCP`). Curl-shaped
  MCP-client smoke: initialize + tools/list
  (41) + tools/call list_players via curl.
- Live-found bugs fixed in-phase: command-tool
  rights override restored before the turn
  packet processed; planner clip read unloaded
  regions as blocked before the lazy load;
  wait_ticks/settle drained tracked messages
  before returning them; clan owner not a
  member of their own channel. `::tele` ported
  into AdminCommands (TS AdminCommands:979;
  the command tool's examples lean on it).
- Skipped live (unit-covered): send_packet tail
  types, skipWalks travel, boat-deck nearby,
  player_option trade/follow, disconnect
  combat-linger, non-loopback bind refusal
  (unit test), divine/overload-style timed
  lifecycles under advance_time beyond
  Farming/birdhouse.

## 7. Residuals / gap entry

PORT_STATUS gap 53: Edit*/Cache/Load/Perf/Vision =
Phase 71; QuestHelper excluded (Java-bridge
runtime unported); advance_time consumers beyond
Farming/birdhouse unported; player_option 4–8;
send_packet no-op types; onboarding "show" no-op;
plan_route waypoint choice differs from TS bot
planner (stuck reported honestly).

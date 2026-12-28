# Phase 71a Plan — AgentMcp Edit* + Cache

Coordinator plan, 2026-12-08. Builds on Phase 70 (`f3ce287`, 6,985 tests,
60 packages, 41 core tools). Tyler approved the 70/71 split 2026-12-07;
this phase is Edit* + Cache. Load/Perf/Vision are Phase 71b.

Grounding: `agentmcp-survey-2026-12-07.md`, `PHASE70_PLAN.md`, PORT_STATUS
gap 53, upstream `~/tsps-bfd81e3/server/plugins/agent/mcp/` (read-only).
Exact tool specs were extracted from the upstream Edit*/Cache files
(names, schemas, result shapes, error strings, persistence) before any
code was written.

## 1. Tool inventory (36 new tools; 77 total)

Edit (7): `search_objects`, `describe_object`, `place_object`,
`remove_object`, `clear_area`, `restore_area`, `list_placed_objects`.

EditBuild (5): `place_objects`, `build_shape`, `build_preset`,
`plan_build`, `list_presets`.

EditNpcs (5): `search_npcs`, `describe_npc`, `spawn_npc`, `remove_npc`,
`list_spawned_npcs`.

EditStyles (3): `capture_style`, `list_styles`, `build_wall`.

EditTemplates (4): `find_buildings`, `capture_template`,
`list_templates`, `paste_template`.

EditGenerators (3): `build_house`, `build_graveyard`, `build_farm`.

EditTerrain (5): `describe_tile`, `paint_ground`, `set_height`,
`clear_terrain`, `list_region_packs`.

Cache (4): `cache_kinds`, `cache_inspect`, `cache_search`,
`cache_used_by`.

Total Edit* = 32 (survey said 33 including EditSizes' one tool).

## 2. Held out — loc-sizes.json (Tyler's decision pending)

`loc-sizes.json` (2,214,247 B, SHA-256
`8009d57ba03ffcb1305984b8e0e568538abaa41197ae0bd44016042dd3497274`)
is NOT approved for import. Held out:

- `find_similar_locs` (EditSizes' only tool) — excluded entirely.
  Without the file every TS call throws "no measured model"; there is
  no working part to ship.
- `describe_object.sizes` — always `null` (exactly TS behavior when
  the file is absent).
- `capture_style` size warnings — `wallSize: null`,
  `sizeWarnings: []` (TS absent-file behavior).
- `build_house` storey gaps — TS hard-coded defaults
  (wallGap 37, roofGap 12).

All named in PORT_STATUS gap 54 as "pending loc-sizes.json import
decision". If Tyler approves, a follow-up imports the file
(hash-pinned) and lands `find_similar_locs` + real sizes.

## 3. Persistence (TS parity, explicit)

Edit tools mutate runtime data files exactly as TS does. All paths
resolve per call; env overrides match TS names. Server cwd is the
data root (existing convention).

| File | Default path | Env override | Writers |
|---|---|---|---|
| object spawns | `data/definitions/object-spawns.json` | `AGENT_MCP_SPAWNS_FILE` | place/remove/clear/restore, applyPlacements |
| NPC spawns | `data/definitions/npc-spawns.json` | `AGENT_MCP_NPC_SPAWNS_FILE` | spawn_npc, remove_npc, clear_area |
| region packs | `data/regions/<id>.pack` / `<id>.terrain.dat` | `AGENT_MCP_REGIONS_DIR` | terrain commits |
| styles | `data/agentmcp/edit-styles.json` | `AGENT_MCP_STYLES_FILE` | capture_style |
| templates | `data/agentmcp/templates/<name>.json` | `AGENT_MCP_TEMPLATES_DIR` | capture_template |

Formats:

- Spawn files: line-preserving full rewrite (TS EditSpawnStore):
  one compact JSON entry per line, original lines kept verbatim when
  the entry's compact JSON is unchanged, CRLF + trailing-newline
  preserved, empty array writes `[]`. Object entry:
  `{id, position:{x,y,z}, type, face, source:"agent-mcp"}`; removal
  marker adds `remove:true` before `source`. NPC entry:
  `{level, name, x, y, id, wanderRadius, source:"agent-mcp"}`.
  Field order is load-bearing (compact-JSON line matching), so the
  Go store uses ordered JSON entries.
- Writes are synchronous, on the tick goroutine, after the live
  registration (TS order: live first, then file; a write failure
  propagates with the live change already standing).
- Region packs: 28-byte big-endian header (version 1, objectFile,
  terrainFile, mapX, mapY, object length) + object bytes + terrain
  length + terrain bytes — the format `GetRegionPack` already emits
  and `LoadRegionReplacementDir` already loads at boot. Terrain-only
  fallback writes raw terrain to `.terrain.dat`. When edited terrain
  + objects again equal the cache, both files are deleted
  (`matchesCache`, `persisted:false`).
- Styles: sorted keys, one compact style per line (TS writeStyles).
- Templates: TS `serialize` format (header fields inline, one
  object/tile entry per line).

Startup parity already exists: boot loads object/NPC spawns
(including removal markers) and scans `data/regions` (.pack wins
over .terrain.dat), so edits survive restarts by construction.

## 4. Architecture

- Same package `internal/content/agentmcp`, same transport, same
  tick-marshal mechanism (`WorldHooks.TickStart` drain). Every new
  handler runs its world/file work inside `valueOnTick` /
  `onTickErr`; HTTP goroutines never touch world state or files
  the tick owns. (File reads that TS does per call — spawn store,
  styles, templates — happen inside the tick closure too, keeping
  one writer discipline.)
- `Seams` extended with `Replacements
  *game.MapRegionReplacementManager` and `Regions
  game.RegionDataSource` (the native cache source, unwrapped, for
  base/cache terrain bytes). `installAgentMcpSeams` gains the two
  parameters; `buildServer` passes the manager it already builds
  and the cache `sources` adapter.
- Terrain: full-fidelity tile parser in `terrain.go`
  (patch/decode/restore exactly per EditTerrain: value opcodes
  0/1 terminator, 2–49 overlay, 50–81 flag, ≥82 underlay; wide
  values at revision ≥ 209; trailing bytes preserved). Commit:
  carry prior replacement objects else cache objects,
  `ReplaceMapRegionData(id, terrain, objects, "agent-mcp")`, on a
  "too large" error retry terrain-only (`streamed:"terrain"`),
  then persist pack/terrain file or delete both on matches-cache.
  No immediate stream and no region reload (TS parity: players see
  terrain on scene rebuild; the per-session sender already streams
  visible replacements on window change).
- Objects: `ObjectRegistry.Register/Deregister(obj, true)` with
  `NewGameObject`; tool-placed objects stamped
  `SetSpawnedBy("AgentMcp")` (TS stamps the ambient plugin name;
  boot file spawns carry "" after restart — parity). Tile reads via
  `ObjectsAtTile` (syncs the region, includes map originals).
  `restore_area` re-registers markers (the registry's
  removed-object restore loop reinstates map originals).
- NPCs: `game.NewNPC` + movement radius + definition + hitpoints
  mirroring the boot spawn path, `World.QueueAddNPC`, one tick
  sleep before responding (TS `sleepTicks(1)`). Removal via
  `QueueRemoveNPC(index)`. Spawn-tile matching uses `NPC.Spawn`.
- Geometry: `geometry.go` ports EditGeometry pure functions
  (line/ring/box/tower/repeated/avenue/rotate/facingFor/footprint/
  rotateLoc/rotateOffset/wallPath/hipRoof/levelPlan/furnishPlan)
  with JS `Math.round` semantics (`floor(x+0.5)`).
- Presets/sets: `edit-presets.json` (SHA-256 `c361cd9d…`) and
  `edit-sets.json` (`b2692583…`) transcribed into Go source
  (typed catalog), cited, with expected-value tests — not verbatim
  data files (no import approval needed for transcription; the
  Phase 33 precedent). Deviation named in gap 54: TS re-reads the
  catalog per call; Go serves the embedded transcription.
  `edit-styles.json` seed styles (6 shipped styles) transcribed the
  same way and merged under any runtime-written styles file (file
  wins per name), so `build_wall` works out of the box; capture
  writes the merged set. Templates: none bundled (optional imports
  not approved) — `list_templates` starts empty.
- Cache: `cachefields.go` holds the TS FIELDS table (per-kind
  field name → Go reader + optional ref kind + note). Readers map
  to `cache.CacheDefinitions` types; a TS field with no Go
  counterpart is omitted and named in gap 54. `cache_used_by`
  replicates the TS index including the Map-values quirk (params
  contribute nothing). idk inspects as no-decoder (TS parity,
  though Go can decode ident kits).
- JS semantics helpers: `jsNumber` (Number() parsing for
  search by-id tests), JS-stable most-common ties, capped
  problem lists, TS error strings verbatim.

## 5. Security posture (unchanged from Phase 70)

Env gate `AGENT_MCP=1`, 127.0.0.1 bind + Host allowlist, no auth
(TS parity), no new dependencies (go.mod stays at 3). Android
never sets the env var, so the port never opens there; edit files
live under the server data root the Android bundle does not write
through MCP.

## 6. Verification

- `go build ./...`, `go vet ./...`, `gofmt -l .`,
  `CGO_ENABLED=0 go build ./...` clean.
- One serialized verbose suite to `~/workspace/phase71a-test.log`,
  counted from the log. Baseline 6,985.
- Full race to `~/workspace/phase71a-race.log`
  (`GOTMPDIR=/home/hatch/.gotmp`, `-timeout 60m`).
- Live legs under `/home/hatch/smoke71a/`, game port 47171, MCP
  49700, fresh server per leg, RESULT lines saved per leg:
  (a) npc_edit: spawn → observe → remove → restart persistence;
  (b) object_edit: place → observe → remove/restore → restart;
  (c) terrain: paint/set_height → describe_tile/list_region_packs
  → restart; (d) cache: inspect/search/used_by on real rev-242
  data; (e) build: plan_build/build_preset/build_shape smoke;
  (f) regression: handshake (77 tools) + login_observe.
  Edit legs run on smoke-root data copies; repo `git status`
  verified clean after legs.
- Docs: PORT_STATUS gap 54 + phase paragraph; content row stays
  57 of 577. Local commit
  `Phase 71a: AgentMcp Edit + Cache (<N> tests)`; parent pushes +
  archives.

## 7. Completion

Complete 2026-12-08 (coordinator-verified; parent verification
pending).

- Tools: 36 new (77 total). Held out for loc-sizes:
  `find_similar_locs` (excluded), `describe_object.sizes` null,
  `capture_style` size warnings empty, `build_house` gaps at TS
  defaults 37/12 — pending Tyler's loc-sizes.json import
  decision (gap 54).
- Build: `go build ./...`, `go vet ./...`, `gofmt -l .`,
  `CGO_ENABLED=0 go build ./...` clean. go.mod unchanged (3
  deps).
- Suite (from `~/workspace/phase71a-test.log`): 7,054 tests
  (5,733 top-level + 1,321 subtests), 60 packages, 0 failures.
  Baseline 6,985 → +69 new top-level tests.
- Race (`~/workspace/phase71a-race.log`): exit 0, 60/60 ok,
  0 DATA RACE warnings.
- Live (smoke71a, port 47171; RESULT lines in
  `/home/hatch/smoke71a/smoke71a-<leg>-run1.log`): 6/6 legs
  PASS, 67 checks — regression 12, cache 10, npc_edit 13
  (incl. restart persistence), object_edit 10 (incl. restart),
  terrain 13 (incl. restart + clear), build 9. Repo tree
  verified free of data/ changes after legs (smoke-root copies
  only).
- Live-found fix: `spawn_npc` queued behind the 30,827-spawn
  boot backlog (150/tick drain) and was invisible for minutes;
  added `World.QueueAddNPCFront` and routed spawn_npc through
  it (TS "visible at once" parity). One harness premise fix
  (fresh-account spawn tile) and one transient tele retry;
  no other server bugs.
- Skipped live (unit-covered, named in gap 54): clear_area
  cache-removal/orphan pass, restore_area, paste_template
  live paste, capture_style/capture_template round-trips,
  generator live builds (dry-run live + plan unit tests),
  terrain too-large fallback, cache_inspect multiloc
  resolvedForPlayer.
- Docs: PORT_STATUS gap 54 + phase paragraph + content-row
  note (row stays 57 of 577); gap 53(a) updated.
- Commit: "Phase 71a: AgentMcp Edit + Cache (7054 tests)"
  (local; parent pushes + archives).

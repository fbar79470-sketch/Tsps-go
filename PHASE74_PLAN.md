# Phase 74: NPC region gating (ActiveRegionIndex port)

Tyler ordered this 2026-12-11 ("do it now"), ahead of the queued diaries
phase. HEAD at start: 1aa49b1 (7,145 tests, 60 packages).

## The gap

Go `processNPCs` (internal/game/world.go:1041) iterates `w.npcs.All()`
every tick — all ~30,800 spawned NPCs take a turn every cycle.
`resetNPCs` and `RebuildUpdateBuckets` likewise scan every NPC.
Upstream TS gates all three on the region-collected active set
(`PROCESS_NPCS_BY_ACTIVE_REGIONS = true`, GameConstants.ts:18).

## Upstream grounding (~/tsps-bfd81e3, read-only)

- `ActiveRegionIndex.ts` (147 lines): radius 1 (World.ts:65). Region =
  64×64 tiles (`x>>6, y>>6`), key `z:regionX:regionY`. `update(players,
  includePlayer, cycle, nowMs, alsoAt, allPlanes)` marks the 3×3 region
  block around each included player (plus `alsoAt` second location —
  the main-world tile under a boat-deck player), keeps a 15-minute
  last-active history, prunes it. `isLocationActive`, `getSnapshot`
  (sorted regions + keys), `getLastActiveAtForLocation`.
- `World.ts`:
  - `npcRegionOccupants: Map<key, Set<NPC>>` (:64), maintained by
    `registerNpcPosition`/`unregisterNpcPosition` (MobileList
    onAdded/onRemoved callbacks, :52-56) and `onNpcMoved` (:431-448),
    fired from `Mobile.setLocation` when registered + tile changed
    (Mobile.ts:156-166). Player equivalent `onPlayerMoved` (:309-328):
    region-boundary crossing → refresh + recollect, skipped for
    unwatched bots (`isUnwatchedBot` = bot without network client,
    Player.ts:1538-1540; an admin-driven bot wakes regions).
  - `refreshActiveRegions` (:895-905): includePlayer =
    `shouldRunNetworkUpdates(player) || removePlayerQueue.includes`
    (a disconnect-held player still keeps their region awake);
    alsoAt = boat root location when aboard; allPlanes =
    `CrossFloor.enabled()` (policy registered by CrossFloor plugin —
    NOT ported in Go, visibility.go: no plane policy → false).
    Emits `PluginManager.emitActiveRegionsUpdated(snapshot)`.
  - Refresh triggers: queue_add_players (non-unwatched-bot + session
    connected, :1224-1231), queue_remove_players (non-bot, :1254-1279),
    onPlayerMoved region crossing, MovementQueue.handleRegionChange
    map-square change → markActiveRegionsDirty (MovementQueue.ts:
    794-800, unwatched-bot skip), refreshRegionsUnderBoats (boat
    changed 64-tile square, :876-892).
  - `collectActiveNpcsForUpdate` (:549-592): occupants of active
    regions + deck NPCs of boats whose sea tile is active + carryover
    from previous active set ("finish mechanics that began while
    active": interacting, dying, combat pending, movement pending,
    timers active, coordinator not HOME, HP below definition max) +
    `combatActiveNpcs` with combat/movement pending work (pruned
    otherwise). Sorted by index.
  - `markNpcCombatActive` callers: Combat.attack (:296),
    Combat.preMovementProcess (attacker != null, :690),
    Combat.applyAttacker (attacker||target, :789),
    MovementQueue.addCheckpoint (:317).
  - `hasPendingWork`: Combat = target||attacker||hitQueue
    (Combat.ts:567-568); MovementQueue = externalMovement ||
    points || isMoving || following (MovementQueue.ts:543-551).
  - Tick order: process_npcs collects + clears
    npcsAddedSinceLastCollection + processNpcMechanics (:1356-1362);
    rebuildUpdateBuckets reconciles NPCs registered after collection
    into sync if their (root) location is active (:517-546);
    reset only activeNpcsForUpdate.
  - `getNpcsNear(location, radius, privateArea)` (:712-724): region
    occupants, registered+visible+privateArea match, Chebyshev —
    works anywhere, not just active regions. Consumers: barrage
    spread (MagicCombatMethod.ts:167), AgentMcp context/edit,
    adventure paths, agility pyramid, Burthorpe, skullball.
  - `isLocationActive` consumers: NPCMovementCoordinator wander gate
    (:52, `isLocationActive && rand<0.26` — note Go's wanderChance
    already encodes 0.26), World internals. Plugin API:
    onActiveRegionsUpdated + getActiveRegionSnapshot (consumers:
    CabinFever quest, PlayerBots — both unported).
  - Load.AgentMcp players are "players, not bots" (Load.AgentMcp.js:3)
    — they wake regions in TS; Go load players likewise (not IsBot).
    StressTestBots set playerBot (unported plugin).

## Go design

- `internal/game/active_regions.go`: ActiveRegionIndex port (struct
  region key internally; snapshot keys formatted `z:rx:ry` as TS),
  World fields (index, occupants, activeNPCsForUpdate,
  combatActiveNPCs, npcsAddedSinceLastCollection), register/
  unregister/onNpcMoved/onPlayerMoved, refreshActiveRegions,
  collectActiveNPCsForUpdate, getNpcsNear (exported NPCsNear),
  IsLocationActive, ActiveRegionSnapshot, MarkNPCCombatActive.
- Registration via MobileList OnAdded/OnRemoved set in NewWorld for
  NPCs (TS shape). Players: cmd/server already assigns
  Players().OnAdded (login index notify) — chain: World installs its
  callback in NewWorld and cmd/server wraps? Simpler and equivalent:
  player refresh triggers live in drainAddPlayers/drainRemovePlayers
  (the same queue phases TS refreshes in) + onPlayerMoved hook.
  NPC bucket registration in OnAdded/OnRemoved covers every Add path
  (drains are the only production Add callers; tests Add directly).
- `Mobile.onMoved` hook (installed by World at drainAdd for players
  and NPCs; also for NPCs added directly? OnAdded install covers
  both): SetLocation fires it when registered && tile changed —
  Mobile.setLocation parity. NPC → bucket move; player → region
  crossing refresh+recollect (unwatched-bot skip: IsBot && no open
  session).
- Combat/MovementQueue markNpcCombatActive: Mobile-level hook
  `markCombatActive func(bool)` installed by World on NPC add;
  Combat.Attack/PreMovementProcess/applyAttacker and
  MovementQueue.AddCheckpoint call it (owner-is-NPC check via hook
  presence — players never get the hook, matching TS isNpc() guard).
- MovementQueue.HandleRegionChange → markActiveRegionsDirty: queue
  hook `onRegionChange func()` installed for players at drainAdd;
  unwatched-bot skip inside World.MarkActiveRegionsDirtyFor(player).
- Coordinator wander gate: predicate installed at NPC add
  (`locationActive func(Location) bool` → World.IsLocationActive).
- processNPCs: collect, clear addedSince, process active set
  (preserving npcsAddedThisCycle skip + panic isolation + index
  order). resetNPCs: active set only. RebuildUpdateBuckets: active
  set + addedSince reconciliation (root location active), visible
  only.
- Boats: collect adds deck NPCs (GetDeck(boat).GetNPCs()) when boat
  sea tile (TileX/TileY/Level) is active; refresh alsoAt = root
  location when aboard; sailingwiring Boats hook: RefreshRegions-
  UnderBoats()==true → world.RefreshActiveRegionsAndCollect().
- Hub: onActiveRegionsUpdated family + snapshot payload; World hook
  OnActiveRegionsUpdated wired in cmd/server. (Consumers unported;
  emit is the parity surface.)
- NOT changed: eager spawn drain, content All() scans (farming/
  hunter npcsFunc — TS plugins scan World.getNpcs() likewise; not
  gated upstream), tile occupants (playerTileOccupants/
  npcTileOccupants — separate NOT STARTED system, not needed here),
  spawn activation (NpcSpawnDefinitionLoader.activateNear — separate
  NOT STARTED system; Go spawns eagerly).

## Deviations / limits to name

- CrossFloor allPlanes=false (no plane policy in Go — pre-existing).
- npcsAddedThisCycle skip preserved (TS comment intent; literal TS
  bucket flow would process a same-tick spawn in an active region).
- Tile-occupancy index not ported (separate system).
- getNpcsNear wired where Go seams exist (barrage); other consumers
  are unported content.

## Verification

- Unit tests: index update/snapshot/prune, bucket register/move/
  remove, collect (region, carryover each disjunct, combat-active
  prune, boat deck), refresh triggers (login/logout/crossing/bot),
  frozen NPC does not process, wake on approach, NPCsNear.
- Live legs /home/hatch/smoke74g/ (game 47177, MCP 49700): frozen,
  wake, combat exception, respawn/timer, regression.
- Perf: server_perf process_npcs before/after, full population,
  one headless player.
- Full suite serialized counted from log; race run; gofmt/vet/CGO.

## Completion

Implemented as designed. New: `internal/game/active_regions.go`
(index + world integration), `internal/plugins/activeregions.go`
(onActiveRegionsUpdated family, hub 79/108, `Api.On*` 83),
`internal/game/active_regions_test.go` (7 tests). Wiring:
pluginwiring (snapshot source + emit), sailingwiring
(RefreshRegionsUnderBoats → RefreshActiveRegionsAndCollect),
combatwiring (barrage NPC pool → NPCsNear). Six pre-existing
tests adjusted to gating premises (session/registration/
visibility/view-distance-within-active-block), each commented.

Live legs (smoke74g, fresh server per leg): frozen PASS 4/4
(subjects at Karamja (2800,3100): 3/5 exactly on spawn tiles
after 60 far ticks, max displacement 1 tile = arrival-tick
wander; wake wander observed; an earlier Falador placement
showed guards waking goblins via NPC-vs-NPC combat — faithful
carryover, leg moved), combat PASS 5/5 (hill giant 2098
attacked, player left 120 ticks, subject alive and home,
dist_home=2), respawn PASS 4/4 (goblin respawned while region
inactive — TaskManager-driven, TS parity), regression PASS
9/9 (login_observe, melee kill + bones, Doric's Quest start
varp 31). Total 22 checks.

Performance (server_perf, 100-tick window, full population,
one headless player, idle machine, before = HEAD 1aa49b1
worktree binary):
- BEFORE: 30,969 NPCs, avgTickMs 73.754, process_npcs avg
  54.517 ms (max 98.563), rebuild_update_buckets 14.357,
  reset_npcs 1.739.
- AFTER: 30,966 NPCs, avgTickMs 1.587, process_npcs avg
  0.624 ms (max 1.001), rebuild_update_buckets 0.095,
  reset_npcs below top phases.
- process_npcs ~87x faster, whole tick ~46x faster.

Deviations (named): CrossFloor allPlanes=false (plugin
unported); npcsAddedThisCycle skip preserved over TS's literal
bucket flow; tile-occupant index not ported; getNpcsNear wired
only for barrage (other TS consumers unported); NPC HP regen
unported so damaged-NPC carryover lasts until heal/death
where TS heals out of it; content All() scans (farming/hunter
npcsFunc, AgentMcp observe) not gated, matching TS.

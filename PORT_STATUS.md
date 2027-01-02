# Port status

Server-only Go port of TSPS (cache target `osrs-242_2026-11-03`,
rev 242). The TypeScript client is kept. Status values below mean:
**DONE** (implemented, tests pass), **PARTIAL** (some behavior
ported, gaps listed), **NOT STARTED** (absent — nothing here
pretends otherwise).

Last updated: 2027-01-01 (phase 211: gap-fixing batch 11).
Current state: content 685/685 upstream entries, quests 198/198
registered (all upstream quests; standing catalogue count 200),
diaries 12/12,
areas 53/53, 23/23 skills, PvE combat complete, RuneLite gateway
built in and opt-in via GATEWAY_PORT (not yet live-verified),
~7,974 tests, ~1.2M Go LOC. The phase-by-phase record below is
append-only history; the newest entries are at the end.

## What was verified in this run

- Phase 45 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 867 `.go`
  files, 30 packages (new `internal/content/standardeffects`
  + `internal/content/enchantjewellery`, Ancient spells in
  `internal/game/combat_spells_ancient.go`; hub 63/108
  firable, unchanged in count — the `onSpellCast` +
  `onSpellOnObject` families are now LIVE-VERIFIED, not
  just wired).
- Phase 45 `go test ./... -p 1 -count=1 -v`: all 30 packages
  pass (5,129 passing test cases: 3,910 top-level + 1,219
  subtests, 0 failures, 0 skips — 5,048 from phase 46 + 81
  new: 65 top-level (standard-effects 30, Enchant Jewellery
  21, Ancients 11, spell-cast routing 2, startup-order
  regression 1) + 16 subtests; the temporary phase-45 probe
  tests (`cmd/cacheprobe`, the smoke45 hook plugin) were
  deleted after use).
- Phase 45 `go test -race ./...`: the first full run FAILED
  with 9 genuine DATA RACE warnings in `cmd/server` —
  `TaskManager.Process` (tick goroutine) vs
  `TaskManager.Schedule` from `enchantjewellery.ensureTask`
  during `EmitServerStartup` inside `Server.Start()`
  (`TestShutdownEngineDrivenSavesWalkedPosition`, 10 ms tick
  rate). Root cause: `Start()` started the engine BEFORE
  emitting the startup hooks, so the first tick overlapped
  hook scheduling; `TaskManager` is tick-goroutine-owned
  with no synchronization, and Smithing schedules from
  startup hooks too (same class — not one plugin's bug).
  Fix (coordinator, `cmd/server/server.go`): emit the
  startup hooks BEFORE starting the engine (happens-before:
  every startup-hook write lands before the first tick
  reads it) + regression test
  `TestServerStartHooksBeforeFirstTick`. Production was
  never affected in practice (600 ms ticks vs microsecond
  hooks), but the interleaving was real. Re-run: clean,
  30/30, no DATA RACE warnings; a second full run after
  the leg-(a) fix was also clean 30/30. (This is a second
  `Engine.Start`/`Stop`-era race in the same area as the
  phase-43 `Engine.Stop` fix — see §20.) The parent's
  first full run failed only on a `cmd/server` timing
  flake (`TestReloginRoundTripOverWebSocket`: "timed out
  waiting for disconnect save", no DATA RACE); a re-run
  of `cmd/server` with `-race` passed clean (exit 0, no
  DATA RACE warnings).
- Live phase-45 smoke tests (throwaway harness in
  `/home/hatch/smoke45/`, six legs driving a real
  WebSocket client against the real server binary + real
  rev-242 cache from a temp root outside the repo; legs run
  singly): (a) hub proof — first run FAILED (real port
  bugs, not harness mistakes): `emitSpellCast` had no call
  site and the opcode-2 dispatch dropped instead of
  routing (see below); re-run after the fix PASS 12/12 +
  12/12 + 6/6 across claiming/reporting-only/no-hook runs
  (temp hook chats `SMOKE45-SPELLCAST:Bones to Bananas` /
  `Wind Strike` / `Charge` via IF_BUTTON and
  ClientWidgetAction, `SMOKE45-SPELLONOBJECT:1152:24009`
  after walk-to arrival on furnace 24009; claimed clicks
  consumed — no cast, no XP, no runes spent; unclaimed
  Charge falls through to the self-cast route (Mage Arena
  refusal); no-hook spell-on-object does nothing by design
  — the emit is the action). (b) Bind PASS 8/8 (hold,
  second Bind refused "Your target is already held by a
  magical force.", XP +31); Ice Rush PASS 7/7 (damage 13,
  anim 1978, projectile 360, end gfx 361, `combat:frozen`
  hook reported 8 ticks ice, skeleton held the full 8
  ticks, XP +60 = 34 + 2×13). (c) Ancient combat PASS
  (Smoke Rush damage 5, anim 1978, projectile 384, gfx
  385; Smoke Barrage damage 5, anim 1979, gfx 391; Ice
  Barrage damage 5, gfx 369; skeleton Ice Barrage damage
  27, 32-tick freeze held 19.2 s; XP +266 total, runes
  exact). Barrage multi-target spread NOT verifiable live:
  Lumbridge is single-combat and `world.json` has
  `"zones": []`, so no multi-combat area exists in this
  server config (`SetMultiCombat` has no call sites);
  barrages correctly hit only their primary target
  (TS-faithful for a single-combat area) — unit-tested
  only. (d) Enchant Jewellery PASS (Lvl-1 Enchant on
  sapphire ring → Ring of Recoil ×1, repeat enchanted a
  second ring with no second click at 3.32 s / 7.58 s ≈ 7
  ticks; anim 931, graphic 238, sound 147; XP +34, 17 +
  17 — 17.5 truncated per cast, the known gap). (e)
  Autocast regression PASS (Wind Strike autocast saved +
  persisted across relogin, fires on attack alone, XP
  +10). (f) Failure cases PASS (no-death-runes refusal
  message, no anim/hit/XP; wrong-book silent refusal, no
  anim/hit/XP). Cross-leg correction: Magic XP = base XP
  + 2 XP per damage point (`payBaseExperience` +
  per-damage `rewardExp`, `combat_magic.go:132-148`).
  Two live-found integration fixes landed in this phase
  (see gap 29): (a) the `onSpellCast` emit site in
  `routeWidgetAction` + the opcode-2 route to
  `routeSpellOnObject` (TS chain
  `NetworkBuilder.ts:1060-1075`); (b) the `Server.Start`
  hook-before-engine reorder (the race fix above).
  Observations, not failures: after a 32-tick Ice Barrage
  freeze the skeleton did not resume its approach within
  ~9 s post-thaw (hypothesis: the NPC's combat target
  expires during the 19.2 s freeze); a frozen adjacent NPC
  can still swing (`PerformNewAttack` checks freeze only
  for movement, not for attacking — see gap 29(f)).
- Phase 46 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 852 `.go`
  files, 28 packages (new `internal/content/bank`, 2 hub
  families firable — `onButtonClick` + `onButton`, 63/108;
  the tree also carries the paused Magic work's 2 families,
  `onSpellCast` + `onSpellOnObject`, in the count — see the
  hub row).
- Phase 46 `go test ./... -p 1 -count=1 -v`: all 28 packages
  pass (5,048 passing test cases: 3,845 top-level + 1,203
  subtests, 0 failures, 0 skips — 4,946 from phase 44 + 102
  new: 81 top-level across the bank test files
  (`internal/content/bank/bank_test.go` 19,
  `internal/game/bankflows_test.go` 25,
  `cmd/server/bankopen_test.go` 4,
  `internal/game/bankstate_test.go` 6,
  `internal/game/status_test.go` 4,
  `internal/listeners/bank_test.go` 4,
  `internal/plugins/buttons_test.go` 8,
  `internal/protocol/decode_bank_test.go` 3,
  `internal/session/interface_bankmount_test.go` 4,
  `internal/game/movement_counter_test.go` 4) and 21 new
  subtests (18 in the listeners bank tests, 3 in updated
  listener wiring tests); the temporary phase-46 probe test
  (`cmd/server/probe_booth_clip_test.go`, real-cache clip
  probe) was deleted after use.
- Phase 46 `go test -race ./...`: the coordinator's first
  full run failed only on the known §20 race-load timing
  issue in `cmd/server`
  (`TestShutdownEngineDrivenSavesWalkedPosition`: "timed
  out waiting for walk arrival", no DATA RACE); a re-run of
  `cmd/server` with `-race` passed clean (exit 0, no DATA
  RACE warnings). The parent's first full run failed only
  on the known `TestEngineTicksAtRate` timing flake in
  `internal/game` (TickCount 3 over ~60 ms, no DATA RACE);
  a re-run of `internal/game` with `-race` passed clean
  (exit 0, no DATA RACE warnings).
- Live phase-46 smoke tests (throwaway harness in
  `/home/hatch/smoke46/`, seven modes driving a real
  WebSocket client against the real server binary + real
  rev-242 cache from a temp root outside the repo; legs run
  singly, 44 of 44 checks passing): open-booth PASS 7/7
  (Bank option 2 on booth 10355 at (3091,3243): interfaces
  12 + 15 mounted, varp 548 = 1, script 917, bank snapshot
  capacity 1410, varbit 12393 = 1, player adjacent at
  (3092,3243)), deposit PASS 10/10 (deposit-1 copper, -5
  trout, -all copper via IF_BUTTONn on side inventory
  (15,3): ops 1/4/8; save confirms bank 10 copper + 5
  trout, inventory empty), withdraw PASS 10/10
  (withdraw-1/-5 trout, -all copper via IF_BUTTONn on the
  bank grid (12,12): ops 2/3/7; save confirms), persist
  PASS 3/3 (deposit-all, logout, save holds 10 copper,
  relogin + reopen, snapshot still 10 copper), full PASS
  5/5 (full inventory + 5 trout in bank, withdraw-1
  refused with "You don't have enough inventory space.",
  save confirms), close PASS 2/2 (IF_CLOSE: varp 548 = 0,
  varbit 12393 = 0), open-banker PASS 7/7 (Bank option 3
  on banker 1618 at (3090,3243): same mounts/varps/snapshot
  as the booth leg; player ends at the counter tile
  (3092,3243), within the interact radius). Two live-found
  engine fixes landed in this phase (both TS-grounded, see
  gap 28): (a) `canInteractWithUnreachableNpc`
  (`MovementQueue.ts:1923-1928`) ported in
  `internal/game/movement_queue.go` — an NPC across a
  counter interacts from the route end within radius 2
  with a clear projectile ray; (b) the NPC click path
  (`internal/listeners/npc.go`) switched from `WalkToTile`
  + `ReachedObj` to the queue's `WalkToEntity` at range 1
  (NPCOptionPacketListener.ts:78-93) — the old shape could
  never arrive at a counter NPC, so the first fix alone
  left the banker leg failing with "I can't reach that!".
  The probe work that found (b): a real-cache clip probe
  proved the booth tile (3091,3243) clip 0x4120 blocks
  neither the westward nor the eastward ray, and the
  `WalkToEntity` counter path runs against the real clips —
  so the refusal had to come from the click path, not the
  ray. Harness fixes (harness-side, not port bugs): the
  bank mounts are WIDGET_OPEN_SUB (103), not WIDGET_OPEN
  (100); the open-leg position check wrongly demanded the
  player stay at spawn; non-stackable seeds must spread
  one per slot; the snapshot recorder must reset on a new
  snapshot. One leg-check correction: the banker leg's
  adjacency check now accepts the counter tile (radius 2),
  since no adjacent tile is reachable by design.
- Phase 47 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 867 `.go`
  files, 30 packages (no new package, no new hub family —
  63/108 firable, unchanged; the survey found the
  dialogue engine + Talk-to dispatch already complete, so
  this phase is the bindings: `Predecessors` filled +
  id-index path proven).
- Phase 47 `go test ./... -p 1 -count=1 -v`: all 30 packages
  pass (5,134 passing test cases: 3,915 top-level + 1,219
  subtests, 0 failures, 0 skips — 5,129 from phase 45 + 5
  new, all top-level: `TestLoadDialoguePredecessors` in
  `internal/definition/dialogue_test.go` (12 mappings land
  via `LoadDialogueData`, cross-checked against
  `ParseRetiredNPCSuccessors` over the upstream object,
  per-load map independence) + 4 in
  `internal/game/transcript_test.go` (predecessor fallback
  through the loaded map, multi-page first-playable-wins,
  steps-only page with a variant label, `SpeakerIDByName`
  from a fixture index)).
- Phase 47 `go test -race ./...`: the coordinator's first
  full run failed on two transient `/tmp` write errors
  ("operation not permitted" writing a test temp file in
  `internal/definition` and a `vet.cfg` under the build
  cache in `internal/persist`) — no DATA RACE warnings
  anywhere (0 in the log), 28/30 packages ok on that run;
  a re-run of both packages with `-race` passed clean
  (exit 0, no DATA RACE warnings). Not a code failure.
  The parent's first full run failed only on the known
  §20 race-load timing issue in `cmd/server`
  (`TestShutdownEngineDrivenSavesWalkedPosition`: "timed
  out waiting for walk arrival", no DATA RACE); a re-run
  of `cmd/server` with `-race` passed clean (exit 0, no
  DATA RACE warnings).
- Live phase-47 smoke tests (throwaway harness in
  `/home/hatch/smoke47/`, eight legs driving a real
  WebSocket client against the real server binary + real
  rev-242 cache from a temp root outside the repo; legs run
  singly, 7 of 8 PASS): guide PASS (Lumbridge Guide 306 at
  (3238,3220): 13 lines, 7 menus; line 1 "Greetings,
  adventurer. I am Phileas, the Lumbridge Guide. I am here
  to give information and directions to new players. Is
  there anything I can help you with?"), hans PASS (Hans
  3105 at (3207,3233): 3 lines, 1 menu; line 1 "Hello. What
  are you doing here?"), banker PASS (Banker 1618 at
  (3090,3242), player at the counter tile (3092,3242): 1
  line, 1 menu; line 1 "Good day, how may I help you?" —
  name fallback to the generic `Banker` page), duke PASS
  (Duke Horacio 815 at (3212,3220), level 1: 9 lines, 3
  menus; line 1 "Greetings. Welcome to my castle."; the
  Dragon Slayer option played the Elvarg opening), aereck
  PASS (Father Aereck 2812 at (3244,3205): 9 lines, 2 menus;
  line 1 "Welcome to the church of holy Saradomin."), man
  PASS (Man 3106: the goblin-worry line arrived on attempt
  17 — the Man page starts with a `random` step with 23
  options, so the branch is ~1/23 per Talk-to),
  cook-negative (corrected leg premise, not a port bug:
  Cook 4626 played a real transcript — "What do you want?
  I'm a little busy here, so make it quick!" — because the
  alias fallback maps "Cook" to "Cook (Blue Moon Inn)",
  the first playable `Cook (...)` key in catalogue order;
  the placeholder cannot play for Cook), shopkeeper-index
  PASS (Shop keeper 2813 at (3210,3246) with a fixture
  index overlay in the smoke root only: the exact 2-option
  Lumbridge menu "Can I help you at all?" — the alias
  fallback would have played Al Kharid's 4-option menu —
  proving the id-index path live without the real import;
  the repo's index file verified still the 3-byte starter
  afterwards). Harness notes: Talk-to is clickType 1 =
  opcode 76; option menus arrive on opcode 170
  (`RUN_CLIENT_SCRIPT`), not opcode 110; the server wraps
  dialogue text at 53 chars and joins lines with a space
  (`CharacterPages`), which doubles the space at every wrap
  point on the wire (leg checks compared
  whitespace-normalized text). Supplementary finding (see
  gap 30): Talk-to on Banker 1613 at (3088,3242) fails with
  "I can't reach that!" — the counter branch does not fire
  from the west-side tile.
- Phase 48 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 877 `.go`
  files, 31 packages (new `internal/content/doors`; no new
  hub family — 63/108 firable, unchanged; the existing
  `OnObjectInteractionNamed` / `OnObjectRoute` families
  cover doors, and the `door:toggle` / `door:open` /
  `door:state` custom events are the consumer seam).
- Phase 48 `go test ./... -p 1 -count=1 -v`: all 31 packages
  pass (5,182 passing test cases: 3,963 top-level + 1,219
  subtests, 0 failures, 0 skips — 5,134 from phase 47 + 48
  new, all in `internal/content/doors`: 16 catalog, 22
  engine, 9 pass-through, 1 walldoor `TestCrossingFor`).
- Phase 48 `go test -race ./...`: clean on the first full
  run (exit 0, 0 DATA RACE warnings, 31/31 packages ok).
  No known-flake re-runs needed this phase.
- Live phase-48 smoke tests (throwaway harness in
  `/home/hatch/smoke48/`, four legs driving a real WebSocket
  client against the real server binary + real rev-242 cache
  from a temp root outside the repo; legs run singly, all
  four PASS on run 2): single PASS (Open 1535 at
  (3225,3240,0) face 2: ADD 1536 at (3226,3240,0) rot 3 +
  DEL at (3225,3240) rot 2, sound 62; walk to (3226,3240);
  Close 1536: ADD 1535 at (3225,3240) rot 2, sound 60;
  walk into the doorway from the far side refused),
  double PASS (Open 1521 at (3244,3216,0): ADD 1522 at
  (3244,3215) rot 2 + ADD 1525 at (3243,3215) rot 0, DELs
  at (3244,3216) + (3243,3216) rot 3, sound 62; walk to
  (3244,3215); Close: ADD 1521 + ADD 1524, sound 60),
  wooden-gate PASS (Open 12986 at (3213,3261,0): ADD 12988
  at (3212,3261) rot 3 + ADD 12989 at (3211,3261) rot 3,
  DELs at (3213,3261) + (3213,3262) rot 0, sound 67
  gate-open; walk to (3212,3261); Close: ADD 12986 +
  ADD 12987, sound 66 gate-close), kitchen PASS (Open
  12348 at (3207,3217,0) face 1: ADD **1544** at (3207,3218)
  rot 2 — the override case, not id+1 — + DEL at
  (3207,3217) rot 1, sound 62; walk to (3207,3217)).
  Parent verification note: the run-2 logs' RESULT lines
  still record failed checks — 10 in total — even though
  every BEHAVIOR check passes (open leaf on the wire,
  closed leaf removed, walk-through, close ADD + sound,
  far-side refusal). The 10 break down as: 7 premise
  checks asserting the closed leaf is in the login
  snapshot (wrong premise — upstream skips base-map
  objects in `onRegionChange`, so the snapshot never
  holds them; the report's claim that the premises were
  corrected before run 2 is not what the logs show — the
  checks still ran and failed in the run-2 logs); 2 "open leaf removed
  (dels=0)" on the single and double closes (the gap 31(i)
  first-tick DEL loss, already documented above); 1
  doubleclick check asserting click 2 plays the close
  sound (wrong expectation — silence is correct, since
  1535 no longer exists after a real open; the check
  still ran and failed in the run-2 log). None of the 10
  is a port bug beyond gap 31(i); the "all four PASS"
  verdict stands for the behavior, with the failed checks
  explained as above, not corrected away.
  Run 1 of the same legs failed 0-for-4 and found the bug
  below; run 2 re-ran on the fixed engine. Two harness
  premises were corrected live, not the engine: (a) the
  closed leaf is NOT in the login snapshot — upstream
  `ObjectManager.onRegionChange` skips base-map objects
  (`ObjectManager.ts:230-232`, `matchesBaseMapObject`), so
  swaps are verified via post-click LOC_ADD_CHANGE (134) /
  LOC_DEL (135) deltas only; (b) the doubleclick prediction
  (click 1535 twice, second click re-closes) is invalid
  after a real open — 1535 no longer exists at (3225,3240),
  so the second click correctly targets a non-existent loc
  and is ignored; the real close-click is on the open leaf
  1536. LIVE-FOUND WIRING BUG, fixed in-phase: the doors
  engine captured `api.GetObjectManager()` and
  `api.GetTaskManager()` at Register time, but Register
  runs inside `newPluginHub` (`cmd/server/server.go:185`)
  while `hub.SetObjectManager` runs at :411 and the
  TaskManager arrives with `InstallSkillHooks` at :469 —
  both were nil live, so every swap nil-guarded away while
  the sound still played (the gate leg was silent
  throughout: the partner lookup bailed on nil objects
  before the sound). Fix (the Phase 32 hub contract —
  surfaces installed after Load must be resolved lazily,
  never captured in Register): `resolveObjects` /
  `resolveTasks` closures on the engine, resolved per use
  (`objectManager()` / `taskManager()` in
  `internal/content/doors/doors.go`), caching only non-nil
  results; all 20 direct `e.objects` / `e.tasks` uses in
  `doors.go` + `passthrough.go` converted; regression test
  `TestLazySurfaceResolution`. Reordering boot was not an
  option: the object manager needs `world.GameObjects()`,
  which does not exist until after hub load. LIVE-FOUND
  ENGINE DEFECT, carried forward (see gap 31): a Close
  clicked in the first tick after login silently loses the
  open leaf's LOC_DEL (reproduced deterministically, single
  S3 twice + double S3 once); `FlushTick` drains deltas
  before the first tick's `OnRegionChange` snapshot and
  before `hasReplayedScene` is set, so the removal delta is
  dropped while the snapshot re-sends the closed leaf ADD.
  Server-side state is correct throughout; real-client
  impact assessed as likely nil (the real client rebuilds
  its scene from cache on login) but unproven on the real
  client.
- Phase 49 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 888 `.go`
  files, 32 packages (new `internal/content/ladders`; no new
  hub family — 63/108 firable, unchanged; the existing
  `OnObjectInteractionNamed` family covers the plugin, and
  the `ladders:climb` / `ladders:climbUp` /
  `ladders:climbDown` custom events are the consumer seam).
- Phase 49 `go test ./... -p 1 -count=1 -v`: all 32 packages
  pass (5,247 passing test cases: 4,003 top-level + 1,244
  subtests, 0 failures, 0 skips — 5,182 from phase 48 + 65
  new: Worker A 28 (13 resolver, 9 climb-task, 6 mechanism),
  Worker B 10 top-level + 25 subtests (plugin routing), 2
  coordinator wiring tests; the temporary probe programs
  (`cmd/cacheprobe`, `cmd/probe49tmp`) were deleted after use).
- Phase 49 `go test -race ./...`: clean on the first full
  run (exit 0, 0 DATA RACE warnings, 32/32 packages ok).
  No known-flake re-runs needed this phase.
- Live phase-49 smoke tests (throwaway harness in
  `/home/hatch/smoke49/`, ten legs driving a real WebSocket
  client against the real server binary + real rev-242 cache
  from fresh temp roots, port 47119; legs run singly):
  stairs-up (56230 Climb-up, anim 828, (3206,3207,0) →
  (3206,3208,1)), stairs-down (16672 Climb-down, anim 827,
  back to plane 0), top-floor (56230 Top-floor, anim 828,
  (3206,3207,0) → (3205,3209,2)), trapdoor-down (14880
  Climb-down, anim 827, (3208,3216,0) → (3210,9616,0),
  y +6400), trapdoor-up (17385 Climb-up, anim 828, back to
  the surface), tower-down (2147 Climb-down, anim 827,
  (3103,3162,0) → (3104,9576,0), declared link),
  tower-up (2148 Climb-up, anim 828, back), prompt (16672
  Climb → script 58 "Which way would you like to climb?",
  answered "Climb up" → plane 2), gangplank (55332 Cross,
  no anim, (1455,2968,0) → (1458,2968,1)), no-end (32401
  Climb-up on plane 3, no anim, plane stays 3) — 10 of 10
  PASS, 38 CHECK pass, 0 CHECK FAIL. No port bugs found.
  Two harness premises were corrected live, not the engine:
  (a) the "object in login snapshot" check is invalid — the
  server legitimately omits static locs from the login
  snapshot (the smoke48 artifact); (b) the no-end "player
  did not move" check was too strict — click routing walks
  the player to the ladder before the handler refuses. One
  observation, not a failure: the gangplank landing is 1
  tile past the far half, not the 3 tiles `crossDestination`
  describes — `landingTile` picks the nearest
  walkable/reachable tile to the hint (see gap 32(d)).
- Phase 50 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 897 `.go`
  files, 33 packages (new `internal/content/npcdrops`; no new
  hub family — 63/108 firable, unchanged; `onNpcDeath` was
  already firable and the `npc-drops:*` custom events ride the
  generic `OnCustomEvent` mechanism).
- Phase 50 `go test ./... -p 1 -count=1 -v`: all 33 packages
  pass (5,300 passing test cases: 4,054 top-level + 1,246
  subtests, 0 failures, 0 skips — 5,247 from phase 49 + 53
  new: loader 8, roller 22, integration 18 (17 Worker C +
  the coordinator's lazy-resolution regression test),
  wiring/converter 3 top-level, + 2 subtests from the
  extended loader table cases; a final confirmation run
  after all live legs also passed 33/33, exit 0).
- Phase 50 `go test -race ./...`: clean on the first full
  run (exit 0, 0 DATA RACE warnings, 33/33 packages ok).
  No known-flake re-runs needed this phase.
- Live phase-50 smoke tests (throwaway harness in
  `/home/hatch/smoke50/`, six legs driving a real WebSocket
  client against the real server binary + real rev-242 cache
  from fresh temp roots; legs run singly; the driver observes
  GROUND_ITEMS_DELTA opcode 55 upserts + loot-tracker script
  7192 frames, script args being the exact per-kill record):
  goblin (3036, 8 kills, always Bones 526 + Coins 995 x15 /
  Hammer 2347 / Bronze spear 1237 / Bronze bolts 877 x8 /
  Goblin mail 288; an earlier run also saw the tertiary
  Ensouled goblin head 13448 live), chicken (1174, 8 kills,
  always Bones 526 + Raw chicken 2138 + Feather 314 x5/x15,
  Nothing twice), cow (2790, 6 kills, always Cowhide 1739 +
  Raw beef 2132 + Bones 526, tertiary Clue scroll (beginner)
  23182 on 2 of 6), man (3106, 12 kills, always Bones 526 +
  Coins 995 x3/x5 / Bronze bolts 877 x6/x10 / Earth talisman
  1440, separate-roll Energy potion(3) 3010 on 2 of 12), rat
  (2854, 6 kills, empty main table: Rat bone 7836 once, no
  drops at all on the other 5 — the 1/1 Rat's tail never
  dropped, correctly, with no quest plugin to allow it),
  fire giant (2079, 3 kills, always Big bones 532 + Fire rune
  554 x150 / Coins 995 x60 / Uncut sapphire 1623 — the shared
  `gem` subtable resolving live; earlier runs also saw Fire
  rune 554 x37, Chaos rune 562 x5, tertiary Fire giant bone
  7872) — all six legs PASS, 0 CHECK FAIL on the final runs.
  One live-found wiring bug fixed in-phase (see below); three
  harness premises were corrected live, not the engine: (a)
  the driver filtered ground items to the NPC's attack-time
  tile, but NPCs wander while fighting — fixed to the death
  tile, then to a tile-free collection (the recorded death
  tile lagged the server death tile by up to 11 tiles for
  cows); (b) the server re-sends visible stacks in
  GROUND_ITEMS (54) snapshots, so an earlier kill's stack
  could be counted again — fixed by deduping on (stack id,
  qty), which keeps stackable merges visible; (c) the
  fire-giant leg retried the same unreachable giant (idx 449)
  three times behind dungeon walls — fixed by blacklisting
  timed-out runtime indices. Two single occurrences never
  reproduced on re-run, recorded honestly: the first cow
  run's kill 6 produced 0 script-7192 frames (the NPC left
  the client's sync before dying server-side, or the attack
  never engaged), and the first fire-giant runs' 90 s death
  timeouts. Neither is a drops defect: every landed kill in
  every run dropped correctly. NOT observed live: the rare
  drop table (1/128; 0 hits in 9 fire-giant kills) and the
  herb subtable — both unit-covered with scripted RNG; noted
  drops; `::reloaddrops` live; the 100-tick reveal /
  300-tick despawn timing (see gap 33).
- Phase 50 live-found bug: the NpcDrops plugin was inert on
  the first post-integration goblin leg (8 kills, empty
  ground, 0 script-7192 frames). Root cause: `hub.Load()`
  runs Register at `cmd/server/server.go:185`, but
  `installNpcDropsWiring` runs at :298 (after the Store
  loads), and `newNpcDrops()` snapshotted the nil installed
  source/roller into struct fields — the Phase 32
  hub-contract violation (surfaces installed after plugin
  Load must be resolved lazily, never captured in Register).
  Fix (coordinator, `internal/content/npcdrops/npcdrops.go`):
  seam accessors `tableSource()` / `tableRoller()` /
  `dropReloader()` / `wildernessCheck()` read the currently
  installed seam at call time (field first, for test
  injection) + regression test
  `TestPluginFiresWhenSeamsInstalledAfterLoad`. Also fixed
  in-integration: the loader dropped quantity-alternative
  conditions (the dump carries `preferred_method` /
  `bounty_task` / `perfect_kill` conditions) — added
  `NpcDropQuantityCondition` / `NpcDropQuantityAlternative`
  parsing; behaviorally invisible this phase (empty context
  → base quantity wins) but preserves data fidelity.
- Phase 51 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 914 `.go`
  files, 36 packages (new `internal/content/lunar`,
  `internal/content/spellteleports`, `internal/content/
  wilderness`; no new hub family — 63/108 firable,
  unchanged; the teleport + Lunar routes ride the existing
  `onSpellCast` / `onSpellOnObject` / `onCanAttack`
  families, and the Wilderness gate is the first consumer
  of `onCanAttack`, firable since phase 26).
- Phase 51 `go test ./... -p 1 -count=1 -v`: all 36 packages
  pass (5,383 passing test cases: 4,131 top-level + 1,252
  subtests, 0 failures, 0 skips — 5,300 from phase 50 + 83
  new: Lunar 40, teleports 26 (20 game + 6 spellteleports),
  Wilderness 10, Vengeance-reflect regression 1, + 6
  subtests from the teleport checkReqs branches; the
  temporary cache-probe tests (`zz_probe51*_test.go`) were
  deleted after use, as were the temporary debug `println`s
  in `internal/listeners/player.go` and the Wilderness hook).
- Phase 51 `go test -race ./...`: clean on the first full
  run (exit 0, 0 DATA RACE warnings, 36/36 packages ok).
  No known-flake re-runs needed this phase.
- Live phase-51 smoke tests (throwaway harness in
  `/home/hatch/smoke51/`, ten legs driving a real WebSocket
  client against the real server binary + real rev-242 cache
  from fresh temp roots, port 47151; legs run singly):
  stdtele (Varrock anim 714 + gfx 111, arrival inside
  (3213,3424) 5x5, law 499/air 497/fire 499, XP +35;
  Lumbridge arrival inside (3218,3218) 5x5, XP +41 — 8 of 8),
  ancienttele (Paddewwa anim 1979 + gfx 392, arrival exactly
  (3097,9880), XP +64 — 5 of 5), lunartele (Moonclan anim
  1816 + gfx 747, arrival exactly (2114,3915), XP +66 — 5 of
  5), grouptele (Tele Group Moonclan: alice and bob both
  arrive exactly (2110,3915), XP +67 — 4 of 4), vengeance
  (White Knight 1798: Vengeance cast anim 8316 + gfx 726,
  first damaging hit reflects (floor(1*0.75)=1, armed state
  clears, proven by an instrumented debug run + a
  re-cast succeeding only once spent — 2 casts cost astral
  492/death 496/earth 480, XP +224 — 6 of 6), swap
  (Spellbook Swap op 2: Varrock works while swapped,
  Lumbridge refused after the swap ends on a paid cast,
  refused again after the 200-tick expiry; XP +165 — 5 of
  5), teleblock (bob TeleBlocks alice in the Wilderness:
  victim told, Varrock refused while blocked, ditch cross
  south, block clears outside the Wild, Varrock succeeds;
  bob law/death/chaos 499 each, XP +95 — 6 of 6), failures
  (wrong-book Paddewwa + wrong-runes Varrock refused with
  no movement/XP/runes; Magic Imbue refused below 40
  Defence — 6 of 6), lunarspots (Humidify fills 10 vials,
  XP +65; String Jewellery strings 10 amulets, XP +830
  Magic / +40 Crafting; Bake Pie bakes 10 pies, XP +600
  Magic / +1300 Cooking — 6 of 6), regression (Wind Strike
  hits a goblin, autocast Wind Strike fires on a melee
  attack with a staff equipped, Ice Rush hits + grants 34
  base XP — 5 of 5) — all ten legs PASS, 56 CHECK pass, 0
  CHECK FAIL on the final runs. Scope landed: the teleport
  system + 34 teleport spells (11 standard + 8 Ancient + 15
  Lunar) and the Lunar core (18 non-teleport spells +
  Vengeance + Vengeance Other + Spellbook Swap). Arceuus
  (42 spells) is the next slice, NOT STARTED — see gap 29.
  Three live-found fixes landed in-phase (see below); four
  harness premises were corrected live, not the engine:
  (a) the swap leg sent buttonNum=1 with opId=2, so the
  listener resolved op 1 ("Cast") not op 2 (quick pick) —
  fixed to buttonNum=0; (b) the swap + Humidify legs could
  never cast with the Dream Mentor gate on (no quest system
  in Go, so it fails closed) — the smoke root now writes a
  `world.local.json` overlay switching the world's own
  `quests:equipment-requirements` off; (c) the failures leg
  used Dream to test the Defence gate, but Dream's own
  full-Hitpoints refusal fires before pay in TS and Go
  alike — switched to Magic Imbue, which has no pre-pay
  refusal; (d) the lunarspots leg seeded 10 unstackable
  items in one slot, so one cast converted the whole stack
  — seeded one per slot, and `invAmount` now sums across
  slots instead of reading the first.
- Phase 51 live-found fixes: (1) the Wilderness `canAttack`
  gate (`internal/content/wilderness/`, the first consumer
  of the `onCanAttack` family): player-vs-player combat was
  denied everywhere, so Tele Block (a player-targeted combat
  spell) never fired. Ported the TS rule
  (`Wilderness.plugin.js:469-500`): safe building → false,
  exactly one side in the Wild → false, neither → null,
  both → the level-range rule (min || max, 0 = no
  constraint), with the 2-tick throttled level-difference
  message. (2) The Go `world.json` carried `"zones": []`,
  so `Wilderness.IsInLocation` was false everywhere and the
  gate could never allow anything. Transcribed the 17
  `pvp` zones from the TS `world.json` (308 zones) into
  `data/definitions/world.json` — values only, not a file
  copy (the Phase 33 precedent); TS has zero `safe` /
  `all-buildings-safe` zones, so none were transcribed.
  The remaining 291 zones (duel, multi-combat, f2p, and
  the rest) are NOT imported — a full `world.json` import
  would need Tyler's approval. (3) The Tele Block XP in
  the leg was 80 (from a cache probe) but TS says 95
  (`CombatSpells.ts:1707-1710`, "OSRS update of 2 March
  2017: 95 on a successful cast, 84 on a failed one") —
  the Go table's 95 was right; the leg expectation was
  corrected, not the engine. Also recorded in-phase: a
  player in combat cannot walk away in the Go port (the
  combat tick resets the movement queue every tick while
  in range, and `PreserveMovementForTicks` has no callers)
  — a pre-existing engine gap, worked around in the
  teleblock leg by having bob log out after the refusal;
  see gap 34.
- Phase 52 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 930 `.go`
  files, 37 packages (new `internal/content/prayer`, 7
  files; new `internal/listeners/grounditem.go`; hub
  63/108 → **65/108 firable** — the `onGroundItemPickup`
  (run-all) + `onGroundItemClick` (short-circuit) families,
  fired from the pickup listener and the second-ground-item
  route; `Api.On*` methods 67 → 69).
- Phase 52 `go test ./... -p 1 -count=1 -v`: all 37 packages
  pass (5,468 passing test cases: 4,188 top-level + 1,280
  subtests, 0 failures, 0 skips — 5,383 from phase 51 + 85
  new: prayer content 39 top-level, engine seams + listener
  + wiring tests across `internal/plugins`,
  `internal/listeners`, `internal/game`, `cmd/server`;
  the temporary real-cache probe test was deleted after
  use).
- Phase 52 `go test -race ./...`: clean on the first full
  run (exit 0, 0 DATA RACE warnings, 37/37 packages ok).
  No known-flake re-runs needed this phase.
- Live phase-52 smoke tests (throwaway harness in
  `/home/hatch/smoke52/`, nine legs driving a real WebSocket
  client against the real server binary + real rev-242 cache
  from fresh temp roots, port 47152; legs run singly):
  bury (dig + bury messages, anim 827, sound 2738, +4 XP,
  bone consumed — 6 of 6), sequential (one click buries
  all five bones, +20 XP; walk-away leaves all three
  bones + XP unchanged — 4 of 4), scatter (message, anim
  2295, sound 2444, +10 XP, ashes consumed — 5 of 5),
  ground-only (a Take attempt moves nothing, Yes buries
  with anim 827, No leaves the stack, don't-ask-again +
  direct bury, 3 burials +120 XP — 5 of 5), levelgate
  (superior dragon bones refused below 70 Prayer with the
  TS message, bone kept, no XP — 3 of 3), prayertab
  (Protect from Melee on → varbit 4118 = 1, Piety refused
  below 70, drain 12/tick vs resistance 60 → 0 points in
  ~25 ticks with the run-out message + varbit 0 — 5 of 5),
  altar (East Ardougne church altar: anim 645, recharge
  message, 50 → 99; second click → full message — 4 of 4),
  telegrab (cast refused at cast time: law/air unspent, no
  Magic XP, bone never enters the inventory, stack still
  on the ground — 5 of 5), regression (Wind Strike hits
  the goblin, autocast Wind Strike fires, White Knight
  lands damaging hits without the prayer [1 1 0], every
  knight hit with Protect from Melee active is 0
  [0 0 0] — 5 of 5) — all nine legs PASS, 42 CHECK pass,
  0 CHECK FAIL on the final runs. Scope landed: the
  Prayer entry plugin in full (bury/scatter incl. the
  ground-only ask-first prompt + don't-ask-again, the
  `prayer:bury` / `prayer:bone` / `prayer:bone-restore` /
  `prayer:buried` events), the prayer-book interface
  (group 541 clicks → `CanUsePrayer` level gates, varbit
  glow, activation sounds, `prayer:activated`), and the
  prayer-recharge altar actions (incl. the drain reset on
  recharge) — see gap 35.
- Phase 52 live-found fixes: (1) the 10x Prayer XP bug:
  the content passed table `XPTenths` values raw to
  `AddExperiences`, which takes whole XP — bones granted
  45 XP instead of 4 (superior dragon bones 1500 instead
  of 150). Verified against TS
  (`SkillManager.ts:121-175`, `Prayer.plugin.js:95,151,
  321`): TS stores fractional tenths, Go stores integer
  experience and truncates (the phase-32 precedent).
  Fix: `award` now does `int(float64(xpTenths)*scale)/10`
  (`wholeXP` helper for the scatter/ground paths) + 34
  test-expectation corrections; the table representation
  (`XPTenths`) is unchanged. Go truncates fractional
  Prayer XP to whole XP (4.5 → 4) — recorded here and in
  `docs/phases/PHASE52_PLAN.md` §7. (2) The altar drain reset:
  recharging must zero the drain accumulator or the
  prayer keeps draining from its pre-recharge rate —
  new exported `ResetPrayerDrain` (`combat_prayer.go`)
  called from the altar handler. (3) The dead/dying altar
  guard: the first attempt added `Mobile.IsDying()` —
  wrong, `Mobile.GetCombat()` allocates an unbound Combat
  whose unknown-combatant identity answers Dying()==true,
  so every fresh player read as dying; replaced with
  `Player.IsDying()` (`combatant.go`, binds identity via
  `Player.GetCombat()`). Lesson recorded at the site:
  never read dying off the bare Mobile. (4) The
  ground-bury deregister seam: `buryGroundBone` now calls
  an installed `SetDeregisterGroundItem` (wired to the
  ground-item manager in `server.go`), falling back to
  `PendingRemoval` when unset. Five harness premises were
  corrected live, not the engine: (a) a Take on
  ground-only bones cannot produce the refusal message —
  the cache gives them no Take action
  (`groundActions ["", "", "Bury", "", ""]`, probed from
  the real rev-242 cache), `takeOperation` is 0, and TS
  drops the attempt silently at `canOperate` before any
  plugin hook runs — the legs now assert the attempt
  moves nothing, and the refusal handler stays
  unit-covered; (b) telegrab on a ground-only bone is
  refused at CAST time via `magic:can-telekinetic-grab`
  before any rune is spent (TS order,
  `MagicOnItemPacketListener.ts` castGroundItem) — the
  leg asserts runes unspent + no XP, not spent + XP;
  (c) the telegrab leg dropped from slot 0 but the runes
  occupy slots 0–1 — the bone is in slot 2; (d) the
  regression leg seeded only air runes but Wind Strike
  costs air + mind (558); (e) the regression knight part
  inherited part 1's staff + autocast, so the "melee"
  fight was autocast Wind Strikes from range (max hit 2)
  — the seed now clears both (`clearCombat`) and the
  engagement gate uses the swing anim (422), not damage.
- Phase 53 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 944 `.go`
  files, 38 packages (new `internal/content/firemaking`, 8
  files; the `onItemOnGroundItem` hub family — 66/108
  firable, `Api.On*` 70 — was landed by Worker E's engine
  work in this phase's tree: `GroundItemManager.GetGroundItem`,
  `game.SendGlobalGraphic`, the ObjectManagerAPI additions,
  and the step-away walk verification; Firemaking is its
  first consumer; no new hub family from the content work
  itself).
- Phase 53 `go test ./... -p 1 -count=1 -v`: all 38 packages
  pass (5,542 passing test cases: 4,253 top-level + 1,289
  subtests, 0 failures, 0 skips — 5,486 from the Worker-E
  baseline + 56 new: firemaking content tables/handlers
  tests + `cmd/server` wiring tests; the temporary
  real-cache probe test was deleted after use).
- Phase 53 `go test -race` on the touched packages
  (`internal/content/firemaking`, `cmd/server`): clean
  (exit 0, 0 DATA RACE warnings). Full race run
  (`go test -race ./... -p 1 -count=1`) in the live
  session: exit 0, all 38 packages ok, 0 DATA RACE. The
  known `TestEngineTicksAtRate` timing flake did not
  fire (it passed on the full-suite run; no re-run
  needed).
- Phase 53 has NO live verification in this session (no
  smoke53 run; coordinator work): the skill is
  unit-verified only — the inventory-light flow, bow /
  coloured-log / helmet lighting, ground lighting, campfire
  tend / check / convert / extend, tile-block rules,
  Pyromancer multiplier, and the answerers are all covered
  by unit tests with fixture tables + a real-cache load
  test, but no leg drove a real client against a real
  server — see gap 36.
- Phase 53 LIVE verification (smoke53, port 47153, fresh
  server per leg, this session): 10 of 10 legs PASS, 65
  checks, 0 failures — light (10/10), ground (6/6),
  failures (9/9), bow (3/3), coloured (11/11), helmet
  (4/4), campfire (10/10), pyromancer (2/2), infernal
  (3/3), regression (7/7). One live-found server bug
  fixed in-phase (see below); the other four leg
  failures were corrected leg premises, not server
  bugs (see below). Live legs that could be affected by
  the fix (pyromancer, infernal) were re-run after it
  and pass; the remaining legs ran before it and are
  unaffected (their grants are unmultiplied).
- Phase 53 live-found bug FIXED in-phase: the full
  Pyromancer set paid 40 XP for logs instead of 41.
  `grantFiremakingLogXp` truncated the multiplied
  tenths with a bare `int(...)` cast: float64 reads
  400 x 1.025 as 409.999... tenths, so the set paid
  409/10 = 40. The fix mirrors TS's own epsilon
  (`SkillManager.ts:145-147`: "The epsilon keeps 3.3
  from reading as 3.29999"): the grant now floors
  `float64(XPTenths)*multiplier + 1e-6` before the /10
  truncation (`firemaking.go:744-748`). Regression test
  added (`TestGrantXpTruncatesFractional`: logs + full
  set = 41; verified it fails 654 vs 655 without the
  fix). Same float-truncation class exists un-fixed in
  three other grants — see gap 36 (m).
- Phase 53 corrected leg premises (server correct
  throughout; all grounded in TS
  `Logs.Firemaking.js`): (1) `waitChat` matches ANY
  past chat, so the coloured leg's second-coat check
  passed vacuously on the first coat's message and the
  inventory was asserted before the server had a tick
  to process the click — the leg now waits for the
  SECOND coat message. (2) `selectTendingLog`
  (:964-966) filters `LIGHTABLE_LOGS` (17 plain rows
  only) and ignores which log was used on the fire, so
  red logs on a red fire tend with the plain logs in
  the inventory (converting to the RED campfire via
  `CAMPFIRES_BY_FIRE`) and refuse ("You have no logs
  to add.") only with no plain logs at all — the
  coloured leg now asserts both, and its tend XP is
  +40 (plain logs), not +50. (3) The tend graphic is
  a TILE graphic (SPOT_ANIM 83), not a player
  update-block graphic — the campfire leg now reads
  the recorder's spot-anim channel (new `spotAnimSeen`
  accessor). (4) `handleCheckCampfire` (:925-936)
  stops the tend session, so the campfire leg checks
  AFTER the four tends land (polled live count), not
  before. (5) The second-light click must name a slot
  currently holding logs (the item-on-item listener
  reads items from slots). (6) The infernal axe
  requires Firemaking 85 (woodcutting `tables.go:354`)
  — the infernal leg seeds FM 85, not 1, or no axe is
  usable and nothing chops.
- Phase 53 corrections to the plan/task text (all
  documented at the port sites, none silent): (1) XP
  units — the task text said Go's `AddExperiences` takes
  TENTHS; that is inverted. Verified in
  `internal/game/skills.go` (`AddExperienceWithMultipliers`):
  its `xp` argument is WHOLE XP (passing tenths raw pays
  10x — the Phase 52 Prayer bug). Tables store `XPTenths`
  and grant converts (`int(math.Floor(float64(xpTenths)*
  multiplier+1e-6))/10`; magic 303.8 → 303 XP), and the
  `firemaking:log-xp` answerer answers whole XP (`XPTenths`/10)
  because the woodcutting consumer halves it and passes it
  straight to `AddExperiences`. (The +1e-6 epsilon was
  added during live verification: without it the full
  Pyromancer set pays 40 XP for logs instead of 41 —
  see the live paragraph above.) (2) Gameval names — the TS
  `ItemIdentifiers` / `LocIdentifiers` UPPER_SNAKE names
  are NOT the cache gamevals: the rev-242 cache names the
  same objects/locs differently (FIRE_23 → `fire`,
  FIRE_24/25/26 → `red_fire`/`green_fire`/`blue_fire`,
  FIRE_16/17 → `trail_white_fire`/`trail_purple_fire`,
  PYROMANCER_GARB/ROBE → `pyromancer_top`/`pyromancer_bottom`,
  the `_2` variants → `placeholder_pyromancer_*`,
  RED/GREEN/BLUE_FIRELIGHTER →
  `gnomish_firelighter_red/green/blue`,
  WHITE/PURPLE logs + firelighters →
  `trail_logs_white/purple` +
  `trail_gnomish_firelighter_white/purple`,
  ARCTIC_PINE_LOGS → `arctic_pine_log`,
  MINING_HELMET(_2) →
  `cave_goblin_mining_helmet_lit/unlit`,
  FORESTERS_CAMPFIRE(_2.._6) → `forestry_fire(_red/green/blue/white/purple)`).
  Every corrected name was verified against the real
  rev-242 seed cache (probe, 2026-11-28: each resolves
  to the `ItemIdentifiers.ts` id and the display name
  matches). One name has no gameval at all: KINDLING_2
  (20799, `ItemIdentifiers.ts:19146`) resolves through
  `itemIDConstants` in `tables.go` (the cooking
  precedent), display name verified "Kindling". (3)
  `canLightFireAt` — the plan §1.4 reads a campfire-spacing
  check into it, but TS checks the 5-tile spacing only
  when converting a fire to a campfire (`tendFire`,
  :573–608), not when lighting (`canLightFireAt`,
  :275–298); the TS code was followed. (4) Four tend
  tests failed at first run — a test artifact, not a port
  bug: the harness never ticks the movement queue, so the
  light's step-away walk stayed queued and the
  TS-faithful "moved" check (`processFiremakingTick`:
  no catch tick + non-empty queue stops the session)
  stopped the tend session at the next tick. Fixed in
  the test helper (`lightFire` resets the queue after
  the fire catches, simulating the step completing),
  not in the ported check.
- Phase 55 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 989 `.go`
  files, 40 packages (new `internal/content/herblore`, 11
  files; no new hub family — 68/108 firable, `Api.On*` 72
  methods, unchanged).
- Phase 55 `go test ./... -p 1 -count=1 -v`: all 40 packages
  pass (5,647 passing test cases: 4,359 top-level + 1,288
  subtests, 0 failures, 0 skips — 5,607 from phase 54 + 40
  new: Herblore tables (15 herbs / 200 recipes / 11 grinds,
  round-trip-verified against herblore.json) + handlers +
  answerers; the temporary real-cache probe tests were
  deleted after use).
- Phase 55 `go test -race` on the touched packages
  (`internal/content/herblore`, `cmd/server`,
  `internal/plugins`, `internal/game`, `internal/listeners`):
  clean (exit 0, 5/5 ok, 0 DATA RACE warnings).
- Phase 55 LIVE verification (smoke55, port 47155, fresh
  server per leg, this session): 11 of 11 legs PASS, 50
  checks, 0 failures — clean (4/4), levelgate (4/4),
  unfinished (4/4), finished (3/3), menu (4/4), upgrade
  (5/5), grind (3/3), crystal (4/4), coconut (4/4), silver
  (5/5), regression (10/10). One live-found bug fixed
  in-phase (see below); the other leg failures were
  corrected leg premises, not server bugs (see below).
- Phase 55 live-found bug FIXED in-phase: Herblore's
  `SetItem` swaps never called `RefreshItems()`, so the
  real client never saw the results until relogin:
  `cleanHerb` (the clean herb stayed grimy on the wire),
  `splitCoconut` and `pourMilk` (halves/milk/shell
  invisible live, though the save was correct). TS calls
  `inventory.refreshItems()` after each of those swaps
  (`Cleaning.Herblore.js:31`, `Coconut.Herblore.js:32`
  and `:55`); `SetItem` (`container.go:341`) is a bare
  in-memory mutation with no packet. `inv.RefreshItems()`
  is now called after the swap loop in `cleanHerb` and
  after the swaps in `splitCoconut`/`pourMilk` (the
  coconut leg's live-halves check proves the fix: the
  halves now appear on the wire). Mixing and grinding
  were unaffected — they use Delete/Adds, which refresh.
  A stale `guthix.go` doc citation (`:18-29`) was also
  corrected to `:24` in the same pass.
- Phase 55 corrected leg premises (server correct
  throughout): (1) Unstackable items must be seeded one
  per slot: `DeleteItemContainer`'s unstackable branch
  clears the whole slot, so a stack of N unstackables in
  one slot is wiped by the first Delete(1) — TS does the
  same for that impossible state, so the clean/menu/grind/
  crystal/coconut/silver legs seed one per slot. (2) The
  clean and level-gate messages name the GRIMY herb
  ("You clean the Grimy guam leaf."), not the clean one.
  (3) The antidragon upgrade opens the MAKE menu, not the
  upgrade title: only divine rows carry `menu: "upgrade"`
  in herblore.json; antidragon rows have `upgrade: true`
  but no menu field, so TS opens the MAKE menu for them.
  (4) XP is stored in tenths in the tables: antidragon
  pays 27 XP/potion (275 tenths), not 275. (5) The silver
  leg's tiles: TS's Grinder TILES are PLAYER tiles — the
  loader object stands at (3660,3525,1), one north of the
  load tile — and `BONE_GRINDER` 16650 has no map
  placement anywhere in rev 242 (verified by an
  all-regions cache probe over all 2,950 regions): the
  standing grinder is `BONE_GRINDER_2` 16655 at
  (3659,3525,1), which TS's GuthixBalance does not accept
  (`{16650, 16654}`), so the grinder half is unreachable
  through the wire in TS as in Go; the leg now asserts
  the loader grinds (1 dust, 1 bar left) and the 16655 use
  does nothing (falls through to "Nothing interesting
  happens."). See gap 38(m). (6) The regression leg's
  goblin premise: smoke54 ran it against a 2-spawn overlay
  (`overlays/regression.json`) placing type-655 goblins at
  (3221,3218)/(3223,3218); smoke55 has no overlay and runs
  the real 30,827 spawns, where type 655 spawns only at
  (2955,3507)/(2964,3511) and the nearest goblin of any
  type to Lumbridge castle is 28 tiles away (all goblin
  spawns have wanderRadius 0). The leg now uses the
  Phase-50-grounded goblin, type 3036 at the Lumbridge
  goblin house (3185,3244), and also had to finish the
  part-2 session before reseeding (a second login while
  the first is live is rejected: "Your account is already
  logged in.").
- Phase 57 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 1,032 `.go`
  files, 42 packages (new `internal/content/farming`, 21
  files; no new hub family — 68/108 firable, unchanged;
  the `onButtonClick` family was already registered, only
  its listener seam was unwired until this phase).
- Phase 57 `go test ./... -p 1 -count=1 -v`: all 42 packages
  pass (5,699 passing test cases: 4,411 top-level + 1,288
  subtests, 0 failures, 0 skips — 5,667 from phase 56 + 32
  new: Farming tables (82 crops / 93 timing rows / 110
  patches / 23 state tables / 40 scenery rows,
  round-trip-verified against farming-data.json +
  geomancy-panels.json, transcribed not imported) +
  model/handlers + the Hespori spawn-visibility regression
  test; the temporary real-cache probe tests were deleted
  after use).
- Phase 57 `go test -race ./... -p 1`: clean (exit 0, 42/42
  ok, 0 DATA RACE warnings).
- Phase 57 LIVE verification (smoke57, port 47157, fresh
  server per leg, this session): 19 of 19 legs PASS, 109
  checks, 0 failures — rake (3/3), plant (7/7), water
  (3/3), compost (4/4), growharvest (4/4), tree (8/8),
  herb (7/7), compostbin (11/11), seedling (5/5), tithe
  (5/5), guild (8/8), sacks (4/4), cureplant (5/5),
  fertilesoil (4/4), geomancy (3/3), resurrect (4/4),
  hespori (6/6), redwood (4/4), regression (10/10). Two
  live-found engine fixes in-phase (see below); the other
  leg failures were corrected leg premises, not server bugs
  (see below).
- Phase 57 live-found bugs FIXED in-phase (engine): (1)
  The `onButtonClick` seam was unwired: `EmitButtonClick`
  in the interface-action wiring stayed nil, so no
  `onButtonClick` handler ever ran — the Geomancy spell
  button (the only Farming path on the seam) never
  reached its handler. Fixed by wiring `EmitButtonClick`
  in `cmd/server/interfaceactionwiring.go` (hub emit +
  Handled propagation, the existing button-click seam
  shape). (2) The NPC transcript ran BEFORE the plugin
  emit in `npcOperate` (`internal/listeners/npc.go`): a
  Talk-to click on an NPC with a transcript started the
  dialogue and claimed the click before any content
  handler could run — Jane's contract choose never
  fired. Reordered to TS order (emit first, transcript
  after; a handler that claims the click suppresses the
  transcript, exactly as TS's NpcDialogues any-handler
  runs inside emitNpcInteraction after specific
  handlers). The static-binding position (TS runs it
  BEFORE the emit) has no Go form yet — the seam's
  adapter answers Talk-to clicks only and carries no
  static bindings, so no behavior changes for NPCs
  without a claiming handler.
- Phase 57 data correction (not a code bug): the
  Guildmaster Jane spawn in `data/definitions/
  npc-spawns.json` carried id 8628 — upstream's own file
  has the same id — but the rev-242 cache names NPC 8628
  "null" (no actions) while 8586 is "Guildmaster Jane"
  with Talk-to (`NpcIdentifiers.GUILDMASTER_JANE` =
  8586). One line changed 8628 -> 8586 so Jane can be
  talked to; see gap 40(p).
- Phase 57 corrected leg premises (server correct
  throughout): (1) Hespori: the boss "never spawned" —
  the boss was queued behind the world's eager spawn
  drain (Phase 39 gap: 30,827 spawns at QueueDrainCap
  150/tick take ~124 s), so the 30 s wait was far too
  short; the leg now waits 150 s (the Slayer legs'
  precedent) and the boss registered at index 30828.
  (2) Hespori: the clear after the fight needs a spade
  + 2 free slots — the leg seeded 10 sharks and no
  spade, so the clear was refused; a spade is now seeded
  in slot 10. (3) Hespori: the fighter died mid-fight —
  two vine expiries at 40-50 damage each plus boss hits
  on a 99-HP player who never ate or escaped (the
  expiry damage is TS-exact,
  `Hespori.Farming.js:263`); the leg now eats a shark
  every 15 s and sends 6 world-input clicks per
  entangle line, and the "boss dies" check is now backed
  by the defeat line (a boss merely leaving visibility
  — e.g. after the player's death and respawn — passed
  it vacuously before). The cleared patch paid 12,662
  Farming XP (12,600 harvest + 62 planting).
- Phase 58 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean (the six pre-existing unformatted worker files
  in `internal/content/agility/` were left as-is).
  `CGO_ENABLED=0 go build ./...`: clean. 1,061 `.go`
  files, 43 packages (new `internal/content/agility`, 26
  files; new `onCanTeleport` hub family — 69/108 firable,
  `Api.On*` 73 methods).
- Phase 58 `go test ./... -p 1 -count=1 -v`: all 43 packages
  pass (5,819 passing test cases: 4,528 top-level + 1,291
  subtests, 0 failures, 0 skips — 5,699 from phase 57 + 120
  new: Agility tables (20 courses / 322 shortcuts,
  round-trip-verified against the upstream data, transcribed
  not imported) + the full ObstacleRunner + attempt / marks
  / pyramid handlers + the two live-found-fix regression
  tests; the temporary real-cache probe tests were deleted
  after use).
- Phase 58 `go test -race ./... -p 1`: clean (exit 0, 43/43
  ok, 0 DATA RACE warnings).
- Phase 58 LIVE verification (smoke58, port 47158, fresh
  server per leg, this session): 11 of 11 legs PASS, 44
  checks, 0 failures — gnome (2/2), draynor (1/1),
  varrock (1/1), canifis (1/1), pyramid (8/8), werewolf
  (6/6), wyrm (1/1), shortcut (5/5), fail (4/4), marks
  (5/5), regression (10/10). Two live-found Agility bugs
  fixed in-phase (see below); the other leg failures were
  corrected leg premises, not server bugs (see below).
- Phase 58 live-found bugs FIXED in-phase (Agility):
  (1) `stepContext.Object` was never set: `findObstacle`
  built the context without the clicked object, so
  `ctxObjLoc` always returned (0,0,0) and the pyramid
  stairs landings map never fired — every stairs climb
  used the `pyramidHigher` fallback from the player's
  tile, landing one tile off the map's landing (proven
  live: stair 2 from the north landed at (3356,2837,2)
  before the fix, (3356,2835,2) after). Fixed by
  threading the event object through `findObstacle`
  into `ctx.Object` and `resolvedAttempt.object` (which
  the `finishObstacle` xpFn/onSuccess contexts now also
  carry), with `TestFindObstacleSetsObject` as the
  regression test. (2) A route tile that IS the object's
  own tile (the Falador rough wall, the Slayer Tower
  ivy) was set as the walk destination, but the tile is
  occupied, so the `WalkToTile` there never arrives and
  the attempt silently never runs. Fixed in
  `routeToObstacle` by leaving the destination unset in
  that case so the default object routing approaches the
  object instead, with `TestRouteToObstacleObjectTile`
  as the regression test; the grapple wall now crosses
  live.
- Phase 58 corrected leg premises (server correct
  throughout): (1) Draynor: the player seeded on the
  diagonally-adjacent tile (3102,3278,0) could not route
  to the type-5 wall ("I can't reach that!"); the leg
  now seeds on the orthogonal south tile (3103,3278,0).
  (2) Varrock: the clothes-line run takes 30+ ticks
  (two long `sMove` windows), so the fixed 9 s wait
  expired mid-run and logout cancelled it; obstacle
  waits are now adaptive on the busy varbit (12393).
  (3) Pyramid: the doorway completion XP is 540 whole
  XP at level 30, not 54 — the leg asserted a
  factor-of-10 error. (4) Marks: the first Take
  failure was the leg's own 4 s walk wait for a mark
  ~32 tiles away; the second was real — see gap 41(j).
- Phase 59 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 1,077 `.go`
  files, 44 packages (new `internal/content/runecrafting`,
  13 files; no new hub family — 69/108 firable, `Api.On*`
  73 methods, unchanged).
- Phase 59 `go test ./... -p 1 -count=1 -v`: all 44 packages
  pass (5,854 passing test cases: 4,563 top-level + 1,291
  subtests, 0 failures, 0 skips — 5,819 from phase 58 + 35
  new: Runecrafting tables (ruins rows + Ourania roll
  table, round-trip-verified against the upstream JSONs,
  transcribed not imported) + handlers (altars, essence
  mine, pouches, combination, raiments, dark altar) + the
  two live-found-fix regression tests + the
  TeleportToAbyssRefused / BloodRiftSinsRefused refusal
  tests; the temporary real-cache probe test was deleted
  after use).
- Phase 59 `go test -race ./... -p 1`: clean (exit 0, 44/44
  ok, 0 DATA RACE warnings).
- Phase 59 LIVE verification (smoke59, port 47159, fresh
  server per leg, this session): 15 of 15 legs PASS, 48
  checks, 0 failures — craft (3/3), rclevelgate (2/2),
  multiplier (2/2), tiara (4/4), ruins (4/4), portal
  (2/2), rift (1/1), essence (2/2), abyssrefuse (4/4),
  deathrefuse (2/2), pouches (3/3), combination (5/5),
  ourania (3/3), darkaltar (4/4), regression (7/7). Two
  live-found engine bugs fixed in-phase (see below); the
  other leg failures were corrected leg premises, not
  server bugs (see below).
- Phase 59 live-found bugs FIXED in-phase (engine): (1)
  The NPC sync sent the spawn id for every viewer and
  never the per-viewer transform, so Aubury synced as
  2886 for everyone and the 11435 form (the one with the
  Teleport option) never appeared on the wire — the
  essence leg waited 150 s for a spawn that could not
  arrive. Fixed by resolving the snapshot through the
  listener's `NpcDefinitionSource` per viewer
  (`npcSnapshot(viewer, n, npcDefs)` in
  `cmd/server/syncsource.go`, wired in `server.go`), with
  `TestNpcSnapshotResolvesTransformPerViewer` as the
  regression test; the dialogue playback's `NPCName`
  resolver now resolves transforms the same way. (2)
  `quest.rune_mysteries.stage` was not
  `PersistAttribute`-registered, so `applySaveAttributes`
  dropped it at login and the varp-63 form never
  resolved even with stage 6 in the save. Fixed by
  registering it in `runecrafting.go:register()`, with
  `TestRegisterPersistsStageAttribute` as the regression
  test (Phase 54 Slayer precedent).
- Phase 59 corrected leg premises (server correct
  throughout): (1) Essence: Aubury's Teleport is NPC
  option 4, not 3 — the client maps menu opcodes by
  action SLOT (`WorldMenuBuilder.ts`
  `NPC_MENU_OPCODES[actionIndex]`), and Teleport sits in
  slot 3 of the 11435 form `[Talk-to, "", Trade,
  Teleport, ""]`; option 3 is Trade, which has no
  handler and answers "Nothing interesting happens."
  (2) Essence: the mine portal returns the player to the
  tile recorded at teleport time, not to a fixed tile;
  the leg now reads
  `runecrafting:essence-mine-return` from the save and
  expects exactly that tile. (3) Abyssrefuse: the
  dialogue opens with an NPC line, so the choice menu
  appears only after clicking Continue — and the
  teleport action step runs only after clicking Continue
  past the Mage's "Veniens! Sallakar! Rinnesset!" line.
  (4) Combination: mist pays 8 XP at the Air altar, not
  8.5 — the XP is altar-dependent (Water-altar mist pays
  8.5; `Combination.Runecrafting.js:48-49`). (5)
  Ourania: pure essence is non-stackable per the
  server's item data, so the inventory holds it
  one-per-slot; seeding a single 10-stack made the
  per-unit preview deletion wipe all 10 essence for 1
  rune — the leg now seeds one essence per slot (see
  gap 42(f)).
- Phase 60 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 1,183 `.go`
  files, 45 packages (new `internal/content/construction`,
  105 files; no new hub family — 69/108 firable, `Api.On*`
  73 methods, unchanged).
- Phase 60 `go test ./... -p 1 -count=1 -v`: all 45 packages
  pass (6,116 passing test cases: 4,812 top-level + 1,304
  subtests, 0 failures, 0 skips — 5,854 from phase 59 + 262
  new: Construction tables (all 15 JSONs transcribed with
  line citations + round-trip tests, no verbatim import) +
  house/instance/rooms/furniture/estate/servants/storage/
  mahogany/room-facility/dungeon/menagerie handlers + the
  twelve live-found-fix regression tests + the NoCache
  registration test; the temporary real-cache probe tests
  were deleted after use).
- Phase 60 `go test -race ./... -p 1`: clean (exit 0, 45/45
  ok, 0 DATA RACE warnings).
- Phase 60 LIVE verification (smoke60, port 47160, fresh
  server per leg, this session): 14 of 14 legs PASS, 111
  checks, 0 failures — buyhouse (6/6), enter (8/8),
  buildroom (7/7), buildfurniture (9/9), removefurniture
  (6/6), moveroom (7/7), servant (13/13), mahogany (10/10),
  altar (7/7), lectern (7/7), nexus (8/8), dungeon (12/12),
  maxhouse (5/5), regression60 (6/6). Eleven live-found
  bugs fixed in-phase (see below); the other leg failures
  were corrected leg premises, not server bugs (see below).
- Phase 60 live-found bugs FIXED in-phase: (1)
  `nearbyHouseLocation` looked portal OBJECT ids up with
  `locationByID` (which matches `Locations.ID` 1..13), so
  every lookup missed — fixed with `locationByPortal`
  (matches `Locations[i].Portal`, Yanille diary portal
  special-cased) and returning the location's ID
  (`house_portal_test.go`). (2) `refreshHotspots`
  registered only DOOR hotspot ghosts, so a build-hotspot
  click (garden BIG_TREE ghost 15362) missed the object
  lookup entirely — fixed by registering build-hotspot
  ghosts too, except on a hotspot that already has
  furniture, where the ghost would evict the built piece
  from the registry (the built chair 6752 vanished from
  Find) (`instance_hotspots_test.go`). (3)
  `selectRoomFromInterface` was defined but never called
  from `handleHouseInterface`'s dispatch chain, so picking
  a room from the creation list did nothing — fixed by
  calling it in the chain (`rooms_pick_test.go`). (4)
  `servantMenu` passed bare `func()` callbacks to
  `Api.SendMultiChatboxPrompt`, whose `PromptCallback`
  assertion rejected them, so NO servant menu ever
  appeared — fixed with `adaptMenuPairs`, which wraps
  bare `func()`s (the cooking-gnome precedent)
  (`servants_menu_test.go`). (5) `EnterServantHouse` was
  never called from any house-entry path, so a hired
  servant never appeared in the house — fixed by calling
  it in `enterHouse` and `arriveAsGuest`
  (`servants_entry_test.go`). (6) (Engine) An NPC spawned
  at instance tiles kept a nil private area — a templated
  instance area is never registered with the AreaManager
  — so `UpdateLocalNPCs`' sync-area check filtered it out
  of every player's local list forever. Fixed in
  `cmd/server/spawnnpcwiring.go` by handing the owner's
  private area to the NPC (`pa.Add(npc)`, mirroring
  `tia.Enter`). (7) No teleport-tablet break handler
  existed anywhere, so breaking a made house tablet
  consumed nothing and teleported nowhere — fixed in
  `spellteleports.go` (`breakTablet` +
  `teleportTabletNames`: standard tablets cast their
  teleport, no runes/XP, Magic level + TeleBlock +
  Wilderness gates still apply; the house tablet asks
  Construction first through
  `construction:house-tablet`). (8) The nexus registered
  "Marble/Gilded/Crystalline portal nexus" names that do
  not exist in the cache — all three tiers share the cache
  name "Portal Nexus" (exact lookup) — and the
  "Configure" option, which the cache calls
  "Configuration" (`TestNexusConfigureOptionName`). (9)
  The nexus destination struct stores rune ids at params
  664–667 and amounts at 668–671, paired by index — not
  (item, amount) pairs at consecutive params; the old
  pairing read 554 law runes + 1000 of item 1000, so
  Confirm always refused (`TestNexusDestinationRunes`).
  (10) A teleport out of a house never cleared the house:
  the nexus teleport landed in Varrock but `logoutHouse`
  dragged the player back to the house exit on logout —
  fixed with a `teleportLanded` handler answering
  `game.TeleportLandedEventName` (only when
  `FromInstance`) (`house_teleport_test.go`). (11) House
  staircase Climb-down clicks did nothing, two compounding
  causes: the Ladders plugin's named "Staircase" handler
  runs first in live load order and returns handled once
  Construction claims the click via `ladders:climb`, so
  the gate stops before Construction's handler ever runs;
  and the hub lowercases `ev.Option` ("climb-down") while
  the stairs handler switched on capitalized "Climb-down"
  / "Build". Fixed with an `OnBeforeObjectInteraction`
  hook in `registerStairs` (claims only actual staircase
  buildables in a house) plus lowercase cases
  (`stairs_climb_test.go`).
- Phase 60 corrected leg premises (server correct
  throughout): (1) Dungeon: the guard hotspot is on floor
  0 and cannot be clicked from floor 1 — the leg seeds a
  skill hall with a built oak staircase down, builds the
  corridor beneath it, climbs down, then builds the guard.
  (2) Dungeon: the guard build needs a hammer + saw, and
  the 50,000-coin guard cost is a cache material. (3)
  Regression: `findInvSlot` raced the login inventory
  sync (poll up to 10 s); breaking a Varrock tablet needs
  Magic 25. (4) Dungeon guards never spawn — asserted as
  a documented gap (gap 43(c)), not faked: the leg builds
  the room + skeleton guard and re-enters in normal mode
  confirming no guard NPC appears.
- Phase 60 NoCache fix (found by the full suite, not the
  legs): `registerHouse` dereferenced `s.tables` with nil
  tables, so the plugin panicked at Load and never loaded
  in NoCache mode. Fixed in the `registerServants`
  precedent shape — the table-dependent registrations in
  `registerHouse` / `registerFurniture` / `registerRooms`
  are guarded by `if s.tables != nil`, and empty id lists
  are skipped (the hub logs them as invalid
  registrations). The members-content test's expected load
  order was corrected too: Construction loads between
  Agility and LumbridgeGuide (Go init order), not between
  Doors and GracefulOutfit as first guessed.
- Phase 61 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./cmd/server`: clean.
  1,238 `.go` files, 46 packages (new
  `internal/content/hunter`, 46 files; four new hub
  families — onNpcRoute, onItemOnPlayer, onCanEquip,
  onCanUnequip: 73/108 firable, `Api.On*` 77 methods).
- Phase 61 `go test ./... -p 1 -count=1 -v`: all 46
  packages pass (6,274 passing test cases: 4,970
  top-level + 1,304 subtests, 0 failures, 0 skips — 6,116
  from phase 60 + 158 new: Hunter tables (all 7 JSONs
  transcribed with line citations + round-trip tests, no
  verbatim import) + traps/pitfalls/rabbits/broavs/
  dungeon/catching/implings/magicboxes/tracking/
  birdhouses/aerial/driftnets/crabs/herbiboar/rumours
  handlers + the three live-found-fix regression tests +
  the Annette storage tests; the temporary real-cache
  probe tests were deleted after use).
- Phase 61 `go test -race ./... -p 1`: clean (exit 0,
  46/46 ok, 0 DATA RACE warnings).
- Phase 61 LIVE verification (smoke61, port 47161, fresh
  server per leg, this session): 17 of 17 legs PASS, 69
  checks, 0 failures — snare (3/3), boxtrap (2/2),
  deadfall (3/3), butterfly (2/2), impling (2/2),
  falconry (4/4), birdhouse (4/4), birdhousebuild (7/7),
  pitfall (4/4), tracking (4/4), herbiboar (2/2), rumours
  (4/4), driftnets (8/8), aerial (4/4), crabs (3/3),
  magicbox (3/3), regression (10/10). Three live-found
  bugs fixed in-phase (see below); the other leg failures
  were corrected leg premises, not server bugs (see
  below).
- Phase 61 live-found bugs FIXED in-phase: (1) The trap
  lure used `MovementQueue.RequestWalk`, which is
  player-only and a no-op for NPCs, so no trap ever
  caught live (a snare sat idle 65 s with a swift in
  range) — the lure now steps the NPC one tile per tick
  toward the trap (the drift-net step-towards precedent)
  and the attempt fires on arrival
  (`TestTrapLureStepsNpcToTrap`). (2) The Hunter plugin
  never `PersistAttribute`-registered the two quest
  stages it reads, so `applySaveAttributes` dropped
  seeded stages at login: box traps stayed locked behind
  Eagles' Peak ("You need to learn how to use box traps
  from Nickolaus during Eagles' Peak." despite a seeded
  stage 6) and the herbiboar hunt never started (Bone
  Voyage) — both stages are now registered
  (`TestHunterRegistersQuestStages`). (3) Falcon
  spawn-tick race: the Go spawner queues the falcon
  (`QueueAddNPC`, drained after the Hunter tick in the
  cycle), so at the spawn tick's `processCatching` the
  falcon was not registered yet and its state was removed
  — a registration grace now keeps the state until the
  drain lands (`TestFalconProcessRegistrationGrace`).
- Phase 61 corrected leg premises (server correct
  throughout): (1) Annette: the original leg seeded the
  player inside the drift-net cavern beside Annette, but
  a cavern login is ejected to the outside tile
  (3729,10294,1) — TS `DriftNets.Hunter.js` login:95-102
  re-enters only when permitted, and `driftNetEnter`
  fails closed because the Fossil Island underwater area
  plugin is NOT STARTED (plan §1.6). From Ceto's side
  Annette is genuinely unreachable: the cavern pocket is
  clip-sealed (a route probe from (3729,10294) returns an
  alternative route ending at (3730,10293); entry is
  tunnel-teleport only). The leg was re-aimed at the
  fail-closed flow a real player hits today (the
  driftnets leg: Ceto's instance menu, the 200-numulite
  day pass, the "not reachable yet" refusal, the player
  staying outside — 8/8), and Annette's storage exchange
  is covered by unit tests (`TestAnnetteDepositWithdraw`,
  `TestDriftNetLoginEjects`) as a documented residual:
  live-unobserved until the cavern lands (gap 44). (2)
  Pitfall: a larupia won't jump the same pit twice in a
  row, so the leg re-teases it to a fresh pit; the
  refusal message is the server's correct behavior.
- Phase 62 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 1,336 `.go`
  files, 47 packages (new `internal/content/sailing`, 95
  files; two new hub families — onBeforeNpcInteraction,
  onCanBankItem: 75/108 firable, `Api.On*` 79 methods).
  The Sailing entry plugin in full (36 entry / 108 files /
  20,617 lines upstream) on the Phase 21 engine: boat
  ownership lifecycle, shipyard building/upgrades,
  shipwright buy/recover/destroy + workbench + schematics,
  gangplank boarding, helm/trim/wind, anchor, boat
  teleport/summon, facilities, cargo hold + tools, port
  tasks + bounties, crew, charting, salvaging/shipwrecks,
  sea combat/creatures, static ships, Clue Turtle,
  Barracuda Trials. All 16 upstream JSONs transcribed
  into Go source with SHA-256 verification + round-trip
  tests (no verbatim import). Engine seams added:
  deck reach/usable-from-deck + object-listener deck
  branches, `Api.OnBeforeNpcInteraction`,
  `Api.OnCanBankItem` (wired at the four bank deposit
  sites), the `item:drop-warning` emit, NPC spawn/remove
  + boat registration wiring, the crew transcript-variant
  seam (`DialoguePlayback.VariantSteps`), and the
  `npc-drops:chance`/`npc-drops:context` emits in the
  main NPC roll (phase 50's dormant half, now wired for
  the port-task bounties). Tyler's classic skill queue is
  complete: all 23 skills ported (Arceuus, 42 spells,
  remains from Magic).
- Phase 62 `go test ./... -p 1 -count=1 -v`: all 47
  packages pass (6,411 passing test cases: 5,107
  top-level + 1,304 subtests, 0 failures, 0 skips —
  6,274 from phase 61 + 137 new: Sailing tables (all 16
  JSONs transcribed with SHA-256 verification +
  round-trip tests, no verbatim import) + panel/cargo/
  port-task/crew/charting/salvage/sea-combat/shipyard/
  shipwright/helm/travel/trial handlers + the
  live-found-fix regression tests (private-area Find,
  cargo categories, kill chance/context emits); the
  temporary real-cache probe tests were deleted after
  use).
- Phase 62 `go test -race ./... -p 1`: clean (exit 0,
  47/47 ok, 0 DATA RACE warnings). The first race run
  surfaced two timing flakes, both fixed and re-verified
  under race before the clean rerun: TestPortSlotLimitAndBoard
  accepted a random board row that could sit above the
  test player's level (test now raises the player to 99
  after the slot-limit checks), and
  TestReloginRoundTripOverWebSocket timed out once
  (the known cmd/server timing-flake class; passes on
  rerun).
- Phase 62 LIVE verification (smoke62, port 47162, fresh
  server per leg, this session): 14 of 14 legs PASS, 92
  checks, 0 failures — board (6/6), helm (4/4, boat moved
  under sail), travel (6/6, sailed east 5+ tiles,
  disembarked at the landing), shipyard (8/8, oak hull
  built, Construction XP paid), cargo (11/11, deposit/
  withdraw/quantity modes/tools compartment), porttask
  (6/6, accept + re-accept refused + slot persisted),
  crew (8/8, recruit + helm assignment persisted),
  charting (4/4), trial (8/8, Tempor Tantrum completed,
  HUD + count + XP), salvage (6/6, hook cast, salvage
  reeled + sorted), seacombat (8/8, cannon manned, 5
  cannonballs fired at the pirate ship, repair kit
  applied), shipwright (9/9, recovery fee paid,
  workbench kits crafted, destroy quest-gated), 
  staticship (5/5, tutorial ship boarded/left),
  regression (3/3, goblin kill + boat varbit on login).
  Wind-driven sailing motion was observed live (helm/
  travel legs; gust messages + entity movement) — Phase
  21 had not observed it.
- Phase 62 live-found bugs FIXED in-phase: (1) ENGINE:
  `ObjectRegistry.Find` never resolved private-area locs
  — the MapObjects.find area branches were skipped as
  "no areas exist in Go", so every boat-deck loc click
  (helm, cargo hold, cannon) failed with "Object with id
  59554 does not exist." Find now mirrors TS: get()'s
  exact-id private-area check (a multiloc deck loc's
  packet id is its base id), then the area-candidate
  variant scan, then resolveObject
  (`TestFindPrivateAreaObject`). (2) Cargo categories
  resolved one arbitrary item id per display name
  (duplicate names: "Teak repair kit" 31971 mapped to a
  sibling id), so the hold refused every repair kit and
  cannonball live; resolution now maps every id carrying
  a listed name or prefix, as TS categoryOf matches by
  the item's own name, and `itemIDByName` is
  deterministic (lowest id). The cargohold test's
  skip-mask on this check is now a hard failure. (3)
  `::staticship <id>` developer command added: upstream
  the owning quest/plugin spawns static ships, and no
  quest system exists in Go to spawn the tutorial ship
  or the Red Reef pirates (recorded in gap 45).
- Phase 62 corrected leg premises (server correct
  throughout): static map locs are not sent as LOC_ADDs,
  so gangplank/schematics/portal/workbench/board clicks
  use cache-map ids+tiles (gangplanks 59836/59835,
  notice board 60287 at (3030,3197), schematics 59718
  at (2082,2724), portal 59722 at (2083,2731), workbench
  59724 at (3060,2978)); a docked boat's entity spawns
  on boarding, not before; packed heading 12 sails east
  (4 sails west); `::maxboat` refuses aboard and needs
  an active boat, so legs maxboat before boarding with
  the active slot seeded; a raft carries no crew and a
  sloop's helm needs 3 Helmsmanship (Jobless Jim has 1),
  so the crew leg uses a skiff; tools must be stored
  before they can be taken (the cargo leg stores the
  spyglass via deposit-all first); repair kits are
  non-stackable (seeded as two slots) and Apply is menu
  op 2 (op 1 is shift-click Drop); swamp paste is 1941
  (1939 is swamp tar) and the saw is 8794.
- Phase 63 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. 48 packages (new `internal/content/arceuus`, 11
  files; no new hub family — 75/108 firable, `Api.On*` 79
  methods, unchanged). The Arceuus spellbook in full (42
  spells: 3 grasps, 3 demonbanes, Dark Lure, 10 self-cast
  utilities, 9 Resurrect thralls, 12 teleports, 4
  reanimations) plus the Reanimation entry plugin and the
  A Kingdom Divided quest lock. Engine: Arceuus combat
  spells with grasp binds (delay-30 graphics, ward-shortened
  freezes), demonbane multipliers (accuracy + damage,
  Mark/purging-staff/vulnerability scaling), Ward demon-damage
  reduction, Dark Lure no-retreat, the corruption
  accurate-PvP-hit seam, the thrall NPC system (summon,
  pursuit, 4-tick attacks, duration events), book-aware
  teleport lookup + 12 Arceuus rows with quest gates behind
  a new `Hooks.QuestGate` seam (fail-closed, config-lifted),
  and `LastDamager` captured onto the death events (see
  live-found bugs). Content: cast plumbing mirroring
  `ArceuusSelfSpell.cast`, Mark/corruption/Death Charge
  timers, offerings tables transcribed (23 bones + 5 ashes),
  Degrime via `herblore:clean`, Shadow Veil (Thieving's
  avoid roll now reads it — gap 34(h) closed), Vile Vigour,
  thrall summons, reanimation item spells (exact-tier rule),
  Zealot's-robes head save, owner-kill Prayer XP, and the
  AKD lock (fails closed — no quest system in Go; open set
  + teleport suffix + config/quest/unlock lifts). This
  finishes Tyler's 2026-11-21 "fully add magic and all
  it's spells": all four spellbooks are ported.
- Phase 63 `go test ./... -p 1 -count=1 -v`: all 48
  packages pass (6,501 passing test cases: 5,197
  top-level + 1,304 subtests, 0 failures — 6,411 from
  phase 62 + 90 new: Arceuus combat-spell tables + grasp/
  demonbane/ward/dark-lure/corruption-seam tests, teleport
  rows + quest-gate tests, thrall-system tests, arceuus
  content (cast plumbing, every self-cast effect, AKD lock
  matrix, offerings round-trip, thrall gates, reanimation
  tiers/Zealot/Prayer XP), thieving Shadow Veil tests, and
  the two live-found-fix regression tests (death-event
  LastDamager capture, overlapping-target step-off); the
  temporary real-cache probe tests were deleted after use).
- Phase 63 `go test -race ./... -p 1`: clean (exit 0,
  48/48 ok, 0 DATA RACE warnings).
- Phase 63 LIVE verification (smoke63, port 47163, fresh
  server per leg, this session): 8 of 8 legs PASS, 52
  checks, 0 failures — lock (8/8, LOCK=on: Ward AKD-refused,
  Ghostly Grasp open-set hit, Barrows Priest-in-Peril
  refusal, Library landed), grasp (4/4, bind graphic 1857
  delay 30 observed), demonbane (5/5, refusal on goblin and
  imp — the imp refusal is the monsters-data gap 37(n),
  faithful to TS without the dump; the hit path is
  unit-covered), teleports (10/10, seven landings incl.
  quest-lifted Barrows/Ape Atoll + the Cemetery Wilderness
  trap pinned), selfcasts (11/11, Mark/Veil/Degrime/
  offerings/Death Charge restore), thralls (5/5, book gate,
  summon, thrall hits, expiry), reanimation (7/7, tier
  refusal, spawn, owner-kill Prayer XP), regression (2/2,
  Wind Strike). Effect legs run with the world overlay
  lifting quest requirements (the smoke51 precedent); the
  lock leg observes the refusals live with it off.
- Phase 63 live-found bugs FIXED in-phase: (1) ENGINE:
  Death Charge could never trigger in production —
  `beginDeath`'s `GetKiller(true)` clears the damage map,
  so the content handler's `Combat.LastDamager()` read nil
  at death dispatch. The death events now carry the last
  damager captured at death start (TS NPCDeathTask.ts:42
  captures it the same way), through `CombatDeathEvent` →
  adapter → `NpcDeathEvent.LastDamager`
  (`TestNpcDeathEventCarriesLastDamager`). (2) ENGINE:
  a player could not attack a target standing on their
  tile at range — `RangedDestination` returns the
  attacker's own tile on overlap, so pursuit queued no
  route and gave up ("I can't reach that!"). Found live
  via the reanimated goblin spawning on the player's tile;
  `combatRouteDestination` now steps off overlapping
  targets (TS routes with `calculateEntityRoute`, whose
  destination area sits around the footprint). (3) The
  thrall/reanimation live legs initially read as spawn
  failures: runtime spawns queue behind the 30,827-NPC
  eager-spawn backlog (QueueDrainCap 150/cycle ≈ 124s);
  the legs now wait for the drain (server correct
  throughout; the backlog itself is the known eager-spawn
  caveat).
- Phase 63 corrected leg premises (server correct
  throughout): the Cemetery teleport's TS destination
  (2978,3763) sits inside the world Wilderness box at
  level ~29, so teleporting out is refused in TS and Go
  alike (leg pins the refusal); the Death Charge restored
  line is "Some of your special attack energy has been
  restored."; the offerings share a 9-tick cooldown (the
  leg waits it out between Sinister and Demonic).
- Phase 64 (`go build ./...`, `go vet ./...`,
  `gofmt -l .`: clean. `CGO_ENABLED=0 go build ./...`:
  clean. 51 packages (new `internal/content/ectofuntus`,
  `internal/content/ralosrise`,
  `internal/content/prayerunlocks`; one new hub family
  onPrayerDisabled — 76/108 firable, `Api.On*` 80
  methods — plus the `Api.RemoveNpc` seam and the
  `game.PlayerBusy` export). Content rows 43–47 of
  577: BoneAltars (in the prayer package, with the
  Construction `bone-altars:offer` contract rewritten
  as a typed event), BarbarianPyres (second firemaking
  plugin), Ectofuntus, RalosRise, PrayerUnlocks (with
  the `::unlockprayers` OWNER command).
- Phase 64 `go test ./... -p 1 -count=1 -v`: all 51
  packages pass (6,690 passing test cases: 5,380
  top-level + 1,310 subtests, 0 failures, 0 skips —
  6,501 from phase 63 + 189 new: the hub seams, the
  five plugins' tables + handlers incl. real-cache
  load tests, the Construction rewrite, and three
  live-found-bug regression tests; the temporary
  real-cache probe tests were deleted after use).
- Phase 64 `go test -race ./... -p 1`: clean (exit 0,
  51/51 ok, 0 DATA RACE warnings; the first run was
  lost to a runtime restart at 7/51 and re-run clean).
- Phase 64 LIVE verification (smoke64, port 47164,
  fresh server per leg, this session): 7 of 7 legs
  PASS, 94 checks, 0 failures — bonealtars (9/9:
  Chaos batch offerings with spares, walk-away stop,
  superior refused at 69 / offers at 70 for 525 XP,
  noted refused, Lumbridge strictness), housealtar
  (7/7: 0/1/2-burner tiers, XP 138, Firemaking XP 100
  for two lights), pyres (13/13: build/occupied,
  chewed place/light/restore, mangled spirit spawns
  and is attackable, Crafting 150, Firemaking 606,
  the three refusals), ectofuntus (19/19: the
  automatic grinder round, status, slime ×3, worship
  + varbits + relog, disciple claim with/without
  ghostspeak, ectophial teleport + refill), ralosrise
  (20/20: bless wine/bones incl. superior, breakdown
  loop 116 shards, bowl fill/sacrifice/check/relog,
  soul shards 550 XP with no Prayer drain), unlocks
  (18/18: locked refusals, KR fail-open Chivalry,
  scroll learn/cancel/persist, Deadeye 61/62
  boundary + upgrade varbit, noted scroll inert,
  `::unlockprayers`), regression (8/8: bury, prayer
  toggles, goblin Wind Strike, Pray-at recharge).
- Phase 64 live-found bugs FIXED in-phase: (1)
  Construction burner Light was dead in production —
  `registerAltars` compared the option against "Light"
  but the production listener lowercases it
  (objectaction.go:431); direct-handler tests had
  hidden it (Phase 60 pre-existing). (2) The chapel's
  two burners merged into one lit entry — lit state
  was keyed per hotspot and both burners share the
  LAMP hotspot's two placements; now keyed per
  placement via a location-aware `findFurnitureAt`
  (Phase 60 pre-existing). (3) The ectofuntus
  grinder's first session after boot never ran —
  `startSession` stamped the session with the
  plugin's own tick counter (0) against the world's
  large cycle counter, so the first use never landed;
  the first process tick now stamps the start cycle
  (phase-64 bug). Each fix has a regression test.
- Phase 64 corrected leg premises (server correct
  throughout): TS gates the pyre Firemaking level at
  bones placement as well as lighting (same message);
  TS's bowl Fill keeps sacrificing blessed shards
  only — soul shards start via the Sacrifice option;
  superior dragon bones are blessable (121 shards,
  level 70) and one breakdown yields all of a bone's
  shards at once; the Exposed altar's effective plane
  is 0 (map height-bit plane drop).
- Phase 65 (`go build ./...`, `go vet ./...`,
  `gofmt -l .`: clean. `CGO_ENABLED=0 go build ./...`:
  clean. 51 packages, no new package and no new hub
  family — an engine/data phase: `monsters-complete.json`
  imported verbatim into `data/definitions/`
  (4,126,441 bytes, SHA-256
  `369d4f99adfa0a1760b282f7efff98678ed542626cff6330e43161c964fd996a`,
  Tyler-approved 2026-12-05, hash verified before and
  after the copy and pinned by test). The definition
  loader's dump machinery (`fromMonsterDump` + the
  name-guarded application loop) predates the import;
  the file was the only missing piece. Content rows
  unchanged at 47 of 577.
- Phase 65 `go test ./... -p 1 -count=1 -v`: all 51
  packages pass (6,696 passing test cases: 5,386
  top-level + 1,310 subtests, 0 failures, 0 skips —
  6,690 from phase 64 + 6 new real-file tests in
  `internal/definition/monsters_import_test.go`: the
  approved hash + size, applied=3889/mismatched=0
  against the seed cache, the demon flag (199
  demon-flagged definitions), spirit 5566's stats,
  Slayer-level store-vs-dump agreement on all 317
  level>1 rows, and combat-stat spot checks incl.
  321 ranged / 228 magic attack types. No suite
  fallout: the stat delta broke nothing).
- Phase 65 `go test -race ./... -p 1`: clean (exit 0,
  51/51 ok, 0 DATA RACE warnings).
- Phase 65 LIVE verification (smoke65, port 47165,
  fresh server per leg, this session): 5 of 5 legs
  PASS, 31 checks, 0 failures — demonbane (6/6: goblin
  refused, imp takes an 8-damage demonbane hit with no
  refusal, fire runes spent), ward (5/5: black demon
  hits land unwarded; warded hits cap at 15 = 16 −
  16/10 across 9 landed hits), slayer (5/5: banshee
  gate refuses below Slayer 15 with no damage through,
  hits land at 15 on the dump-sourced level), spirit
  (9/9: pyre flow, spirit hits the player for 11–18
  (dump maxHit 18 vs the old default 1), survives 60+
  damage and dies at exactly 190 cumulative damage),
  regression (6/6: goblin dies to Wind Strike at its
  dump 5 HP with Magic XP gained; dagannoth launches
  NPC projectiles and hits from range). Server boot
  logs `configured stats applied=3889, mismatched=0`.
  No server bugs found: the pre-existing loader applied
  the real file cleanly.
- Phase 65 corrected leg premises (server correct
  throughout): the spirit's dump DPS kills an
  unprotected 99-HP player mid-grind (the leg takes
  the max-hit proof hit first, then prays Protect from
  Melee); the dagannoth room mixes melee dagannoths
  (973/974/975) with ranged ones (970/971/972), and a
  melee neighbour wins the single-combat slot if left
  to aggro first (the leg attacks the tracked ranged
  dagannoth first, then steps back).
- Phase 66 (`go build ./...`, `go vet ./...`,
  `gofmt -l .`: clean. `CGO_ENABLED=0 go build ./...`:
  clean. 55 packages (new `internal/content/
  boltenchanting`, `craftingspells`, `agilitydispenser`,
  `shootingstars`; the Woodcutting Guild landed inside
  the existing woodcutting package). No new hub family:
  all five plugins ride existing seams (`onSpellCast`,
  `onSpellOnObject`, `agility:lap`/
  `agility:obstacle-start`, `door:toggle`,
  `woodcutting:success`, the `mining:*` query family,
  `Api.SpawnNpc`/`RemoveNpc`, the dialogue variant/
  condition families). All tables transcribed with line
  citations + round-trip tests — including the Guild's
  gates/cave/vine/roots/diary JSON sections, closing
  the 2026-11-20 import question by transcription
  (Phase 33 precedent); no verbatim import. Two
  grounding corrections vs the phase-66 plan §1.1:
  AgilityDispenser is the Wilderness Agility Course
  dispenser (Brimhaven Arena is a separate plugin), and
  CraftingSpells' Lunar unit is Spin Flax / Tan Leather
  / Superglass Make only (String Jewellery, Plank Make,
  Bake Pie, Humidify are Phase 51 lunar-package spells).
  Mining gained five additive payload type aliases so
  the star loop's `mining:*` emits reach its answerers
  (type identity preserved). Content rows 48–52 of 577.
- Phase 66 `go test ./... -p 1 -count=1 -v`: all 55
  packages pass (6,831 passing test cases: 5,510
  top-level + 1,321 subtests, 0 failures, 0 skips —
  6,696 from phase 65 + 135 new: BoltEnchanting 21,
  CraftingSpells 26, AgilityDispenser 26, ShootingStars
  35, Guild 27 in woodcutting, plus the pluginwiring
  load-list updates).
- Phase 66 `go test -race ./... -p 1`: clean (exit 0,
  55/55 ok, 0 DATA RACE warnings; the first run was
  SIGTERM'd by a runtime restart at 32/55 with a
  transient probe-file build failure — re-ran clean).
- Phase 66 LIVE verification (smoke66, port 47166,
  fresh server per leg, this session): 8 of 8 legs
  PASS, 75 checks, 0 failures — boltenchant (10/10:
  no-bolts refusal, CreationMenu, 10 opal bolts → (e),
  runes + 9 Magic XP), chargeorb (9/9: air obelisk
  2 orbs via the 6-tick repeat, wrong-obelisk silent,
  earth works), lunarspells (10/10: Spin Flax,
  Superglass, Tan Leather diary refusal verbatim),
  dispenser (18/18: Pay 150,000 + bag, a full paid
  Wilderness lap first attempt, Tag ticket, Redeem
  11 tickets → exactly 2,310 Agility XP), star (15/15:
  `::star spawn`, discovery 300-dust bonus, mining,
  Prospect, noticeboard, ring Charge 50/Check), guild
  (6/6: gate entry at Woodcutting 60, yew logs + XP,
  cave→vine round trip, 59 refusal verbatim, root
  step-over), forecast (4/4: house mahogany telescope
  Observe answers "land in Tirannwn in the next 40 to
  42 minutes" — gap 43(d) closed live), regression
  (3/3: goblin dies to Wind Strike). No server bugs
  found; three harness bugs fixed in the harness.
  Skipped live (unit-covered): Dusuri exchange, the
  +7 guild boost observation, carved-redwood climb.
- Phase 70 (`go build ./...`, `go vet ./...`,
  `gofmt -l .`: clean. `CGO_ENABLED=0 go build ./...`:
  clean. 60 packages, new
  `internal/content/agentmcp`; no new hub family,
  no new dependencies). AgentMcp core, Tyler's
  2026-12-07 approval (transports.json import +
  hand-rolled transport + 70/71 split): a
  hand-rolled MCP server (Streamable HTTP,
  JSON-RPC 2.0, stateless, `AGENT_MCP=1` gate,
  127.0.0.1 bind + Host allowlist, port 49700 /
  `AGENT_MCP_PORT`; the Android build never sets
  the env var, so the port never opens there)
  with the 41 core drive-a-player tools (Session
  3, World 14, Travel 1, Dialogue 4, Bank 3,
  Shop 3, Social 6, Testing 7). Every handler
  marshals onto the engine tick goroutine
  (`WorldHooks.TickStart` drain); actions inject
  as wire packets through the player's turn queue
  (the `Connection.Dispatch` sink), so they
  behave like real client clicks. Headless login
  runs the real login over `HeadlessChannel`;
  the DEVELOPER grant is an in-memory rights
  override consulted before the carried save, so
  autosaves/shutdown snapshots keep the original
  rank by construction (the TS shutdown-save
  hazard does not exist; live-verified in the
  save file). `transports.json` imported
  verbatim on Tyler's approval (657,704 B,
  SHA-256 `30a0c94c…e557`, hash-pinned by test;
  7,300 directed rows). The travel planner ports
  TS TravelRoutes A* (walk edges, wall/door
  rules, transport edges with requirement
  checks) plus the LongRoutePlanner for
  `plan_route`; `travel_to` executes first-leg-
  only with replans, trip-persistent failure
  routing, and `skipWalks` raw placement.
  `advance_time` emits `agent:advance-time` to
  the existing Farming/birdhouse consumers
  (Farming's request type exported for the
  shared payload). Supporting engine work:
  session send recorder (messages/varps/varbits/
  strings/graphics/interface events for
  observe/status), Mobile animation/force-chat
  cycle stamps, PM/channel lines join the
  recorded message stream, `PackChatText` (the
  `textPack` inverse), the first production
  social-packet consumer (friend/ignore/rank/
  PM/clan channel registry + chat filter —
  social packets were no-ops before), `::tele`
  ported into AdminCommands (the command tool's
  examples lean on it), `TeleportRightsSource`
  wired to the same rights source. Content rows
  57 of 577 (AgentMcp core). Residuals: gap 53.
- Phase 70 `go test ./... -p 1 -count=1 -v`: all
  60 packages pass (6,985 passing test cases:
  5,664 top-level + 1,321 subtests, 0 failures,
  0 skips — 6,936 from phase 69 + 49 new
  top-level tests: agentmcp transport/planner/
  transports/packets/marshal/schema/server/
  inventory/rights, session recorder + pack
  round-trip, admincommands tele via the suite,
  plugin-list expectations updated for
  AgentMcp).
- Phase 70 `go test -race ./... -p 1`: clean
  (exit 0, 60/60 ok, 0 DATA RACE warnings; one
  restart-interrupted partial run re-run in
  full).
- Phase 70 LIVE verification (smoke70, game port
  47170, MCP port 49700, fresh server per leg,
  scripted Python JSON-RPC client in
  /home/hatch/smoke70): 11 of 11 legs PASS, 74
  checks, 0 failures — handshake (13/13:
  initialize echo, tools/list 41, ping, -32601/
  -32602, bad Host 403, wrong path 404, GET
  405), login_observe (13/13: headless login,
  observe snapshot, walk_to arrival, logout),
  dialogue (6/6: Doric Talk-to, speaker read,
  quest started varp 31), bank (5/5: deposit
  500, withdraw 200 -> 700, withdraw-all),
  shop (6/6: Trade, stock, buy/sell Pot),
  combat (3/3: goblin killed, player hurt —
  headless takes normal damage), travel (4/4:
  Edgeville spawn -> Varrock arrived, 184 tiles
  walked, plan_route answered), rights (5/5:
  command tool grants for the call, plain
  ::item denied, save file keeps rank 0),
  testing (10/10: can_attack goblin/player,
  set_npc_hitpoints 1 + raise refused,
  can_teleport, Wind Strike XP, advance_time
  handledBy Farming), social (8/8: friend/rank,
  PM delivered, clan setup/join/say/leave,
  ignore after unfriend), security (1/1: port
  closed without AGENT_MCP). Plus a curl-shaped
  MCP-client smoke (initialize + tools/list 41
  + tools/call list_players). Live-found bugs
  fixed in-phase: command-tool override restored
  before the turn packet processed (permission
  denied), planner clip treated unloaded
  regions as blocked before the lazy load
  (no-route), wait_ticks/settle drained tracked
  messages before returning them (PM/clan lines
  lost), clan owner was not a member of their
  own channel. Skipped live (unit-covered):
  send_packet tail types beyond the core set,
  skipWalks travel, boat-deck nearby, player_
  option trade/follow (listener drops 3-8),
  disconnect combat-linger.
- Phase 71a (`go build ./...`, `go vet ./...`,
  `gofmt -l .`: clean. `CGO_ENABLED=0 go build ./...`:
  clean. 60 packages; no new hub family, no new
  dependencies). AgentMcp Edit* + Cache (Tyler's
  70/71 split, 2026-12-07): 36 new tools on Phase
  70's transport/marshal — Edit 7 (search/describe/
  place/remove/clear/restore/list objects), EditBuild
  5 (place_objects, build_shape, build_preset,
  plan_build, list_presets; the 9-material/5-preset
  catalog transcribed from edit-presets.json), EditNpcs
  5, EditStyles 3 (capture/list/build_wall; the 6
  seed styles transcribed and merged under the
  runtime styles file), EditTemplates 4
  (find_buildings roof components, capture/list/paste
  with rotation + flatten), EditGenerators 3
  (house/graveyard/farm on the transcribed edit-sets),
  EditTerrain 5 (full-fidelity tile patch/decode/
  restore; commits register "agent-mcp" replacements
  and persist .pack/.terrain.dat under data/regions),
  Cache 4 (kinds/inspect/search/used_by over the TS
  FIELDS table — every upstream field mapped).
  Persistence is TS-faithful and explicit: object/NPC
  spawn files rewritten line-preservingly (ordered
  JSON entries, CRLF/trailing-newline preserved),
  removal markers, region packs; env overrides
  AGENT_MCP_SPAWNS_FILE / _NPC_SPAWNS_FILE /
  _REGIONS_DIR / _STYLES_FILE / _TEMPLATES_DIR.
  Held out pending Tyler's loc-sizes.json import
  decision: find_similar_locs (excluded),
  describe_object.sizes null, capture_style size
  warnings empty, build_house gaps at TS defaults
  (37/12) — see gap 54. One engine seam added:
  World.QueueAddNPCFront so spawn_npc is visible
  next tick instead of behind the 30,827-spawn boot
  backlog (TS defers boot spawns by region; Go's
  eager queue delayed tool spawns by minutes —
  found live). Content rows 57 of 577 (AgentMcp;
  71a completes the Edit*/Cache families of the
  same entry). Residuals: gap 54.
- Phase 71a `go test ./... -p 1 -count=1 -v`: all
  60 packages pass (7,054 passing test cases:
  5,733 top-level + 1,321 subtests, 0 failures —
  6,985 from phase 70 + 69 new top-level tests:
  spawn-store line preservation + store ops,
  geometry (wallPath/hipRoof/levelPlan/furnishPlan/
  rotation), preset planning + applyPlacements
  guards, terrain patch/decode/restore, cache
  FIELDS coverage + link targets, styles/templates/
  generators planning, NPC tool guards, tool
  inventory 77).
- Phase 71a `go test -race ./... -p 1`: clean
  (exit 0, 60/60 ok, 0 DATA RACE warnings).
- Phase 71a LIVE verification (smoke71a, game port
  47171, MCP port 49700, fresh server per leg,
  restart legs re-boot on the same root; RESULT
  lines saved per leg): 6 of 6 legs PASS, 67
  checks — regression (12: handshake 77 tools,
  find_similar_locs absent, login_observe), cache
  (10: 18 kinds, real rev-242 counts, inspect/
  search/used_by, missing-id + unknown-kind +
  idk no-decoder parity), npc_edit (13: search/
  describe/spawn visible + persisted file entry,
  remove persisted, re-spawn survives restart),
  object_edit (10: place visible, remove, re-place
  survives restart, sizes null), terrain (13:
  paint overlay + set_height visible, pack on
  disk, both survive restart, clear_terrain
  restores), build (9: presets/plan/preset build
  visible, ring shape, seed styles, wall + house
  dry-runs, find_buildings). Skipped live
  (unit-covered): clear_area/restore_area cache-
  object removal + orphan pass, paste_template
  live paste, capture_style/capture_template
  round-trips, build_house/graveyard/farm live
  builds (dry-run + plan unit coverage), terrain
  too-large fallback, cache_inspect multiloc
  resolvedForPlayer.
- Phase 73 (`go build ./...`, `go vet ./...`,
  `gofmt -l .`: clean. `CGO_ENABLED=0 go build
  ./...`: clean. 60 packages, no new packages).
  Combat hardening, Tyler-approved 2026-12-09
  after the combat-residuals review. (a) Barrage
  spread made reachable: the TS zone table
  transcribed into world.json (308 zones, 270
  multi-combat; canonical-JSON SHA-256
  79b3dd6f…9464 pinned by test; the old table
  carried only the 17 pvp zones), the spread
  candidate pool is same-kind (TS), the
  Ancient-book gate and the Burst EdgeDistance
  delay measure match TS, and the blood-drain
  chat line is sent once per cast (singular/
  plural by accurate-hit count) — gap 29(e)(h)
  closed. (b) NPC stat drains ported: the NPC
  drained-levels surface (lazy +1/100-tick
  restoration with anchor-phase preservation,
  immunity/minimum/boost, preview clamp) in
  npc_levels.go; curses (cast-time gate +
  impact), Shadow and god spells drain NPCs;
  lunar basic stats and the sailing cannon read
  drained levels — gap 29(d) closed.
  (c) Freeze closure: freeze is movement-only
  in TS/OSRS — the frozen-NPC swing is correct
  behavior, pinned by unit + live tests (an
  attack-stop would deviate; Tyler decision,
  not taken); post-thaw target expiry confirmed
  as the two unpaused clocks (10-tick attacker
  window, 20-cycle unreachable give-up); the
  Arceuus-grasp freeze kind now starts the PvP
  10-tile release watch — gap 29(f)(g) closed
  as confirmed-TS. (d) Ammo floor drops spawn
  after the projectile's flight time (the slot
  still pays on the firing tick; TaskManager-
  delayed spawn preserving ammo meta; the
  dark-bow one-arrow flight slice fixed).
  (e) Stationary-target retaliation (gap
  35(n)) closed: root cause was the pre-phase-69
  pursuit (checkpoint appends without reset +
  ring-nearest destination returning diagonal
  corners / the NPC's own tile, stranding it
  diagonally adjacent while the safespot
  exemption prevented give-up); phase 69's
  shape-aware destination fixed the engine
  path, phase 73 pinned it (direct +
  retaliation acquisition tests) and fixed the
  player-side route destination to skip clipped
  placements for reachable ones. Live-verified
  on the smoke73 legs (barrage 10/10, curse
  13/13, freeze 8/8, ammo 7/7, stationary 5/5,
  regression 8/8; spawned NPCs via AgentMcp
  spawn_npc, def-driven consumers). Phase 73b
  PvP live verification (docs only — the leg
  exposed no defects): smoke73 pvp 14/14 —
  Wilderness level-difference gate refuses with
  the TS line and deals no damage; a
  deep-Wilderness kill respawns the victim at
  spawn keeping exactly the 3 most valuable
  items and dropping Bones + the 2 cheapest;
  Protect Item (varbit 4112) keeps 4; skull
  proof: the skulled attacker dies to a
  skeleton keeping 0 items. Sceptre/clan/
  PvP-world exemptions remain residuals
  (gap 57(a)).
- Phase 73 `go test ./... -p 1 -count=1 -v`:
  all pass — 7,145 tests (5,818 top-level +
  1,327 subtests), 60 packages.
- Phase 73 `go test -race ./...`: clean 60/60.
- Phase 72b (`go build ./...`, `go vet ./...`,
  `gofmt -l .`: clean. `CGO_ENABLED=0 go build
  ./...`: clean. 60 packages, no new packages;
  tools 85 → 86). Loc-sizes tools, Tyler's pick
  C 2026-12-09 (verbatim import approved):
  loc-sizes.json copied byte-identical
  (2,214,247 B, SHA-256 8009d57b…7274,
  hash-pinned by test; 58,369 measured locs)
  into data/definitions/. ParseLocSizes +
  SizeOf (scenery-shape fallback) / SizesOf /
  difference port EditSizes.AgentMcp.js;
  find_similar_locs registered (exact-shape
  candidates, tolerance/name/interactive
  filters, difference-then-id ranking, TS error
  strings); describe_object sizes real;
  capture_style wallSize + sizeWarnings
  (>48 height delta); build_house storey gaps
  from measured wall/roof heights (defaults
  37/12 unmeasured). Seams.LocSizes wired in
  cmd/server with the AGENT_MCP_LOC_SIZES_FILE
  override (TS parity); a missing file reads as
  TS's absent file. AgentMcp closes at 86/86
  tools (89 upstream − QuestHelper 3 excluded);
  gap 54(a) closed. Live-verified on the
  smoke72 locsizes leg (12/12: inventory 86,
  real matches, describe sizes, wallSize,
  build_house gap 30 from a 240-tall wall).
  Content rows stay 57 of 577 (AgentMcp).
- Phase 72b `go test ./... -p 1 -count=1 -v`:
  all pass — 7,114 tests (5,793 top-level +
  1,321 subtests), 60 packages.
- Phase 72b `go test -race ./...`: clean 60/60.
- Phase 72 (`go build ./...`, `go vet ./...`,
  `gofmt -l .`: clean. `CGO_ENABLED=0 go build
  ./...`: clean. 60 packages, no new packages;
  quests 1 → 5). Four quests in full on the
  Phase 68 runtime, Tyler's pick B 2026-12-09:
  Cook's Assistant (delivered-ingredients bitmask,
  bottomless-milk hooks emitted for the unported
  bucket, 1 QP + 300 Cooking XP; the Lumbridge
  range gate flips live), Witch's Potion
  (condition-prose sets, rat-tail drop on rat
  death, cauldron drink, 1 QP + 325 Magic XP),
  Druidic Ritual (Kaqemeex/Sanfew, four enchanted
  meats via the Cauldron of Thunder, 4 QP + 250
  Herblore XP; Herblore unlocks live), Rune
  Mysteries (Duke/Sedridor/Aubury, talisman
  varbit 13720, package/notes chain, 1 QP + 500
  Runecraft XP + air talisman; Aubury's essence
  teleport flips live). Runtime additions:
  startTranscriptSelect (Select transform +
  DefinitionID fix) and the SetMembersWorld seam.
  ENGINE FIX the rune leg exposed:
  ResolveTranscript leads the index lookup with
  the morph-resolved DefinitionID — Sedridor
  5034 / Aubury 2886 are varp-63 morph
  placeholders indexed under 11432/11434, and
  Talk-to previously fell back to the
  standard-before variant. Live-verified on
  smoke72 (cooks 11/11, witchs 14/14, druidic
  21/21, rune 28/28, regression 11/11 — see
  `docs/phases/PHASE72_PLAN.md`); content rows stay 57 of
  577 (Quests). Residuals: gap 56.
- Phase 72 `go test ./... -p 1 -count=1 -v`: all
  pass — 7,107 tests (5,786 top-level + 1,321
  subtests), 60 packages.
- Phase 72 `go test -race ./...`: clean 60/60.
- Phase 71b (`go build ./...`, `go vet ./...`,
  `gofmt -l .`: clean. `CGO_ENABLED=0 go build
  ./...`: clean. 60 packages, no new packages;
  tools 77 → 85). AgentMcp Load/Perf/Vision,
  completing Phase 71 (85 of 89 upstream tools;
  QuestHelper excluded, find_similar_locs held
  out). Load (3): real headless logins in
  batches of 25 through the Phase 70 login path,
  bot-skip-persistence honoured by every save
  path, tick-start wander. Perf (3): ServerPerf
  (300-tick ring; world.* + player.process.* +
  combat.process.can_attack phases; Engine
  drift/duration hooks) and opt-in PluginPerf
  (hook + area timing in executeHook/callArea,
  p95 over the last 128 samples per event);
  server_perf/plugin_perf/perf_sample match TS
  shapes. Vision (2): spawns the TS capture
  harness (VISION_HARNESS_PATH), exports layout
  + run logs TS-shaped; VISION_RENDERER selects
  the client renderer (default webgpu).
  Engine fix: login activation marshaled onto
  the tick goroutine (ticktasks.go) after the
  load leg crashed the server with concurrent
  map writes from concurrent login hooks.
- Phase 71b `go test ./... -p 1 -count=1 -v`:
  all pass (7,085 tests: 5,764 top-level +
  1,321 subtests; 60 packages).
- Phase 71b `go test -race ./... -p 1`: clean
  (exit 0, 60/60 ok, 0 DATA RACE warnings).
- Phase 71b LIVE verification (smoke71b, game
  port 47172, MCP port 49700, fresh server per
  leg; RESULT lines saved per leg): 4 of 4 legs
  PASS, 65 checks — load (19: spawn 8 at
  Lumbridge, status grouping, scattered +
  wandering positions, count-0 rejected, control
  logout writes a save while load1 never does,
  despawn 8, server still ticking), perf (17:
  server_perf phases present, plugin rows with
  p95, perf_sample 5s idle vs 25 load players —
  plugin calls and process_players totalMs both
  move up, profiling off restores), vision (12:
  real 1280×800 scene screenshot >50KB through
  the WebGL renderer, harness log written,
  20s clip → ffmpeg MP4 with ftyp box),
  regression (17: handshake 85 tools,
  find_similar_locs absent, login_observe, 71a
  spawn_npc/remove_npc). Skipped live
  (unit-covered): see gap 55(e). WebGPU
  captures on this VM return a blank scene
  (headless-shell swapchain limitation, gap
  55(d)); the leg captures through WebGL.
- Phase 69 (`go build ./...`, `go vet ./...`,
  `gofmt -l .`: clean. `CGO_ENABLED=0 go build ./...`:
  clean. 59 packages, new
  `internal/content/consumables`,
  `internal/content/dragonfire`,
  `internal/content/dragons`; new `onCanEat` /
  `onCanDrink` hub families — 78/108 firable,
  `Api.On*` 82). Food eating + hardening, Tyler's
  pick C 2026-12-07. A) Consumables in full: Food
  (248 foods transcribed by SHA-pinned generator
  with round-trip + seed-cache resolution tests;
  bites/leftovers, combo karambwan, heal forms,
  outcomes, delayed heals, the food:eaten counter),
  Potions (all 103 registrations; boot registers
  485 potion entries in 169 groups; drink/pour/
  empty/orb/share/register seams, divine/overload/
  stamina/menaphite/prayer-regeneration/prayer-
  enhance timed processors, boost decay with
  Preserve + drain-timer script 4518, offline
  pause/resume), ConsumableEffects primitives,
  BlightedItems predicates, DragonfireProtection
  (tiers, chromatic resolution), and the Dragons
  combat method. Core additions the port stands on:
  the stat-restoration cycle (`stat_restore.go`:
  drained +1/100 ticks, Rapid Restore/Heal, HP
  regen + overheal decay, restore-timer script
  4517), the run-energy status-modifier registry
  (stamina ticks reach the run-energy packet), and
  the fire immunity SecondsTimer with persistence.
  No verbatim imports (food.json + drink-lines
  SHA-256 verified at generation). B) Hardening:
  B1 walk-away (gap 34(d) — the walk hook resets
  combat per TS `NetworkBuilder.walk`; the live leg
  also exposed an NPC pursuit defect: the naive
  destination picked diagonal corner tiles, fixed
  by porting TS's shape-aware destination +
  `setPursuitCheckpoint`); B2 corrupt-save
  diagnostics (the three login load sites log the
  character + parse error before failing code 8,
  TS-identical client behavior; level-from-XP on
  load pinned TS-identical — XP 5000 floors base
  at 20, current preserved, no behavior change);
  B3 Slayer toggle persistence (gap 37(m) — TS
  snapshot shape + legacy flat-snapshot repair);
  B4 Sailing test isolation (trial score file
  redirected to `t.TempDir()`; suite leaves the
  tree clean); B5 float-truncation epsilons
  (gap 36(m) — +1e-6 at bury/infernal/enttrunk/
  thickvines/chop via shared `xpWhole`, each
  regression-pinned; the undershoot is
  magnitude-dependent, measured). Content rows
  56 of 577 (Food + Potions + Dragons).
  Residuals: gap 52.
- Phase 69 `go test ./... -p 1 -count=1 -v`: all
  59 packages pass (6,936 passing test cases: 5,615
  top-level + 1,321 subtests, 0 failures, 0 skips —
  6,872 from phase 68 + 64 new top-level tests:
  consumables 35 (food table round-trip + seed-
  cache resolution, eat/combo/bites/refusals/
  anglerfish/kebab/delayed-heal/specials/counter,
  registry shape, drink flows, pour/empty/orb/
  share/register seams, divine/overload/stamina/
  menaphite/prayer-regen/prayer-enhance lifecycles,
  boost decay + Preserve, pause/resume), dragonfire
  5, dragons 5, stat restoration + fire timer 5,
  NPC pursuit 2, can-eat/can-drink gates 2, and 10
  in modified packages (walk-away hook, editor-XP
  pin, Slayer snapshot round-trip + legacy repair,
  epsilon pins ×3, status modifiers ×2, Sailing
  isolation; the corrupt-save log assertion extends
  an existing session test). One suite run was
  interrupted by a runtime restart at 37/59 and
  re-run in full.
- Phase 69 `go test -race ./... -p 1`: clean (exit
  0, 59/59 ok, 0 DATA RACE warnings).
- Phase 69 LIVE verification (smoke69, port 47169,
  fresh server per leg, this session): 9 of 9 legs
  PASS, 70 checks, 0 failures — eat (15/15: shark
  +20, FOOD-timer block, combat eat, full-HP eat
  consumes with no heal line), combo (9/9: shark +
  karambwan through the FOOD timer, KARAMBWAN
  block), drink (17/17: super combat 99→118 ×3,
  dose (4)→(3), prayer 10→41, stamina orb
  ticks 200 + energy restored, doses to vial),
  walkaway (4/4: player walks west out of combat,
  goblin pursues 5 tiles to adjacency), corrupt
  (1/1 + the server log names the failed load and
  the parse error), slayer (5/5: legacy flat
  snapshot restores the toggle as varbit 14825,
  the next save carries the `varbits` sub-map),
  restore (8/8: anglerfish 50→72, boost decay
  118→117, drained Ranged 90→91, HP regen 72→73,
  overheal 99→121→120), dragonfire (7/7:
  unprotected breath line, antifire helps line,
  super antifire completely-protects line, player
  alive), regression (4/4: Wind Strike goblin
  kill, `::quest` runtime answers, player moves).
  Leg failures along the way were harness-side
  (eat/drink/restore timer spacing, the slayer
  leg's developer-rights seed, a rotated NPC
  walk-direction decode in the recorder that made
  pursuit read as eastward wandering) plus the
  B1 pursuit defect above, found live and fixed
  in-phase. Skipped live (unit-covered): divine/
  overload/menaphite lifecycles, pour/decant,
  potion shares, keg smash, blighted refusals,
  brutal/metallic breaths.
- Phase 68 (`go build ./...`, `go vet ./...`,
  `gofmt -l .`: clean. `CGO_ENABLED=0 go build ./...`:
  clean. 56 packages, new `internal/content/quests`;
  no new hub family). Quest foundation + Doric's
  Quest, Tyler's pick A 2026-12-07: the quest runtime
  (registerQuest/setStage/complete with QP varp 101,
  jingles, completion scroll 153, withheld-XP
  tracking, shop-version picker), the quest list 399
  (header varbits 1782/6347/11877/14162, row flags
  0..max cache id, OP1-5 actions), the journal 119
  and start overview 782 (45 start sentences
  transcribed from quest-start-text.json into Go
  source with a round-trip test; journal-derived
  sentences for the rest), Show-on-Map (script 3331
  + the session world-map senders), the three
  answerers (`quest:is-complete` / `is-started` /
  `get-stage`) wired through shared game request
  types so the 117 fail-closed references across 18
  content areas now answer from the runtime —
  Doric's Quest state answers; every unported quest
  keeps failing closed, and the King's Ransom gate
  stays unanswered so Chivalry/Piety remain
  fail-open per TS (varbit 3909 untouched, gap 47).
  Cache quest metadata (DB table 0) loads at boot:
  219 rows at rev 242, 187 main quests, 346 total
  QP. Doric's Quest in full (varp 31, started 10,
  complete 100, 1 QP, jingle 154; hand-in 6 clay /
  4 copper ore / 2 iron ore; 180 coins + 1,300
  Mining XP; anvil + whetstone gates through the
  smithing `smithing:anvil-access` request, which
  now propagates `Handled`). `::quest` (ADMINISTRATOR)
  ships as the engine test aid. One live-found engine
  bug fixed in-phase: `player:bootstrap-complete`
  was never emitted in Go (the session bootstrap
  documented step 6 as not ported), so the runtime's
  login hold never released and list refreshes never
  sent; the emit now runs through
  `LoginDeps.OnBootstrapComplete` after the bootstrap
  packets (Sailing's dead handler on the same event
  is live again — its varbit restore is idempotent).
  Content rows 53 of 577 (Doric's Quest +1; the
  runtime is engine). Residuals: gap 51.
- Phase 68 `go test ./... -p 1 -count=1 -v`: all 56
  packages pass (6,872 passing test cases: 5,551
  top-level + 1,321 subtests, 0 failures, 0 skips —
  6,841 from phase 67 + 31 new: 30 quests tests
  (runtime flow, answerers, shop picker, login
  coalescing, row actions, journal/overview/scroll,
  `::quest`, Doric's variant/condition/start/hand-in/
  smithy matrix, metadata incl. the real-cache
  219-row pin, start-text round-trip) + 1 session
  bootstrap-complete hook test; the temporary
  real-cache loc probe was deleted after use). The
  internal/game parallel-load failure seen during
  development did not recur serialized.
- Phase 68 `go test -race ./... -p 1`: clean (exit 0,
  56/56 ok, 0 DATA RACE warnings; one earlier run was
  interrupted by a runtime restart at 9/56 and re-run
  in full).
- Phase 68 LIVE verification (smoke68, port 47168,
  fresh server per leg, this session): 7 of 7 legs
  PASS, 52 checks, 0 failures — start (6/6: dialogue
  start, start message, varp 31 = 10, bronze
  pickaxe, Mining<15 warning, clay line), fullinv
  (3/3: full-inventory refusal, stage stays 0),
  relogin (7/7: stage 10 persists, `::quest`
  describe, journal 119 lines, clay strike-through
  when carried), anvil (4/4: anvil + whetstone
  refusal transcripts, no smithing interface,
  Varrock public-anvil control opens 312), handin
  (14/14: materials consumed, varp 31 = 100, varp
  101 = 1, jingle 154, scroll 153 contents + steel
  pickaxe, 180 coins, 1,300 Mining XP in the save,
  Doric's anvil opens smithing after completion),
  list (13/13: header 187/346 at login, no flags
  before the first refresh, overview 782 + start
  sentence, map mark 3331 [48369018, 726], header
  6347 = 1 + flags 0..219 after `::quest complete`,
  journal struck lines + QUEST COMPLETE), regression
  (5/5: Wind Strike goblin kill, `::quest` set/reset
  round-trip). Materials came from `::item` (owner
  rights; phase-38 precedent). Leg failures along
  the way: the bootstrap-complete engine bug above
  (found live), plus harness-side fixes (statement/
  item-box continues in the dialogue driver, sub-
  interface open signals, cache-probed anvil
  coordinates, a save-edit clobbered by relogin).
  Skipped live (unit-covered): the after-quest
  dialogue variant, wiki OP4/5, the no-cache header
  zeros.
- Phase 67 (`go build ./...`, `go vet ./...`,
  `gofmt -l .`: clean. `CGO_ENABLED=0 go build ./...`:
  clean. 55 packages, no new package, no new hub
  family). The npc-status-immunities.json verbatim
  import Tyler approved 2026-12-07: 544,182 bytes,
  SHA-256 a648aad7da1a64715ee0cbaedf14cc74b1e3f45c4cafd3ed4cffb395f1e66553,
  verified against the upstream file before copying
  and re-verified after; the hash is pinned by a test
  (Phase 65 precedent). The loader already read the
  file optionally; this phase adds boot counters
  (applied/mismatched/unmatched, appended to the boot
  line) and wires the proof: boot applies all 3,947
  entries with 0 name mismatches and 0 unmatched at
  rev 242 (986 poison-immune, 1,098 venom-immune,
  143 freeze-resistant of which 126 at 100). The
  immunity consumers were already wired
  (PoisonEntity, FreezeTicks, Lunar targeting); no
  consumer code changed. Engine/data phase: content
  rows unchanged at 52 of 577. One small system was
  added inside the scope boundary because the live
  proof needs it: `::npc id [amount]` (OWNER rights,
  the faithful TS core: loaded validation with the
  TS refusal text, the 3×3 offset pattern, cap 20,
  HP-10 fix-up, no-model and local-display-limit
  warnings) behind a new `NpcSpawnInfo` hub seam
  (`Store.NPCSpawnInfo` + `Hub.SetNpcSpawnInfoResolver`
  + `Api.NpcSpawnInfo`); `::npcperm`/`::npcs` stay
  unported — see gap 50. Gap 48(a) is CLOSED.
- Phase 67 `go test ./... -p 1 -count=1 -v`: all 55
  packages pass (6,841 passing test cases: 5,520
  top-level + 1,321 subtests, 0 failures, 0 skips —
  6,831 from phase 66 + 10 new: 4 immunities-import
  tests in definition (hash+size pin, real-cache boot
  counts, consumer defs, file counts/schema) and 6
  `::npc` command tests in admincommands).
- Phase 67 `go test -race ./... -p 1`: clean (exit 0,
  55/55 ok, 0 DATA RACE warnings).
- Phase 67 LIVE verification (smoke67, port 47167,
  fresh server per leg, this session): 7 of 7 legs
  PASS, 38 checks, 0 failures — npccmd (6/6: usage,
  non-numeric usage, 65535 not-loaded refusal, spawn
  message + sync visibility, 20-of-25 cap + limit
  text), freeze100 (5/5: Parasite 9452 at 100%
  resistance keeps approaching through Ice Barrage —
  freeze refused), freezecontrol (5/5: Fire giant
  2075 at 0% frozen mid-approach, thaws and
  approaches), freezepartial (5/5: Scarred greater
  demon 12373 at 60% thaws at the shortened duration,
  first movement 4.06s after the hitsplat inside the
  3.5–9s window), poison (8/8: Angry goblin 1065,
  poison+venom immune, takes 12 landed bronze-dagger
  (p++) hits and zero poison ticks in 50s; Giant Mole
  control ticks [6 6 6]), venom (6/6: Dagannoth Rex
  2267, venom-only immune, converts venom to poison
  ticks [6 6 5] — the severity-decay signature;
  Bloodveld control escalates [6 8 10]), regression
  (3/3: goblin dies to Wind Strike, Magic XP gained).
  No server bugs found; the leg failures along the
  way were all harness-side (spawn-drain waits,
  chamber aggro + devil magic killing the player —
  food eating is unported, see gap 50 — dragon-dagger
  bursts killing the control mole before its first
  pulse, walkTo pauses not stopping attacks, demon
  magic triggering auto-retaliate into the tick
  series), fixed in the harness. Skipped live
  (unit-covered): the smoke-devil both-immunity
  subject (dropped live for the goblin — devil magic
  is unsurvivable without food), partial freeze at
  resistances other than 60.
- Phase 56 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 1,009 `.go`
  files, 41 packages (new `internal/content/thieving`, 18
  files; no new hub family — 68/108 firable, `Api.On*` 72
  methods, unchanged).
- Phase 56 `go test ./... -p 1 -count=1 -v`: all 41 packages
  pass (5,667 passing test cases: 4,379 top-level + 1,288
  subtests, 0 failures, 0 skips — 5,647 from phase 55 + 20
  new: Thieving tables (26 targets / 183 loot rows,
  round-trip-verified against pickpocketing.json, SHA-256
  `d0f87a15…`) + handlers + the vars-seam test; the
  temporary real-cache probe tests were deleted after use).
- Phase 56 `go test -race ./... -p 1`: clean (exit 0, 41/41
  ok, 0 DATA RACE warnings).
- Phase 56 LIVE verification (smoke56, port 47156, fresh
  server per leg, this session): 11 of 11 legs PASS, 68
  checks, 0 failures — pickpocket (8/8), fail (4/4),
  picklevelgate (3/3), coinpouch (8/8), stalls (11/11),
  blackjack (4/4), ham (3/3), ardougne (4/4), soulchest
  (5/5), dorgesh (8/8), regression (10/10). One live-found
  engine bug fixed in-phase (see below); the other leg
  failures were corrected leg premises, not server bugs
  (see below).
- Phase 56 live-found bug FIXED in-phase (engine): the
  H.A.M. trapdoor was unclickable for every client. The
  trapdoor 5492 is a varbit-235 multiloc whose default
  (last) transform is -1, and every multiloc resolution
  ran with a nil var reader (the vars seam was
  deliberately not installed: "the varp store is
  per-session while the registry resolves variants
  world-wide"), so `Store.ObjectForPlayer` resolved it to
  nothing and `ObjectRegistry.Find` dropped every click
  on it — silently, 13 clicks in a row, while the object
  stood on its tile. Fixed by installing the vars seam:
  `sessionVarsReader` (`cmd/server/
  objectregistrywiring.go`) reads the player's attached
  session when it implements `game.ObjectVarReader` (the
  real `*session.Session` does, through its
  mutex-guarded varp store); a player with no session,
  or a test fake that only implements `SessionPort`,
  reads nil and keeps the documented nil-reader
  degradation. The same reader now feeds the listener's
  `storeObjectDefinitions.ObjectForPlayer` and the hub's
  `objectDefinitionResolver` — the def lookup after
  `Find` was a second, separate nil-reader resolution
  that dropped the click even after the registry was
  fixed. Lock order is registry.mu -> varpStore.mu, and
  no path takes them in reverse (`SendVarp` takes only
  varpStore.mu); the reader never calls back into the
  registry. Covered by `TestSessionVarsReader`. The
  examine seam still resolves with a nil reader (its
  `ObjectExamine(id)` signature carries no player) —
  see gap 39(o).
- Phase 56 corrected leg premises (server correct
  throughout): (1) Coinpouch Open-all clicked slot 0,
  which the Open had just emptied — the remaining
  pouches sit in slots 1-2. (2) Stalls: the west tile
  (2654,3312) puts the bakery stall itself on the
  eastern guards' projectile line, so the Baker always
  caught the theft; the south-east corner (2656,3312)
  has a clear line from either side. An NPC never lands
  a hit on a stationary target (the smoke52 White
  Knight precedent: 60 s, HP still 99), so after a
  caught click the thief walks two tiles south and the
  guard chases her onto open ground. `ReplaceInPlace`
  deregisters the outgoing stall without playerUpdate,
  so no LOC_DEL is ever sent for the swap — the empty
  634 LOC_ADD is the depletion proof, not a DEL. (3)
  The blackjack fall-through is the engine's
  "Nothing interesting happens." unhandled-interaction
  fallback (`listeners.go:1633`), not silence. (4) The
  SoulChest trap says "You fail to picklock the chest."
  first and the trap line ~2 ticks later — the outcome
  loop must wait for the trap line before calling a
  fail, and the teleport lands a tick after the trap
  line, so the save read waits 2 s. (5) The Dorgesh
  seed (2730,5278,1) was ON the room's west wall — the
  free interior tile east of the chest is (2732,5278,1).
  (6) The man has no `lootLines: "count"` in
  pickpocketing.json, so neither TS nor Go emits a loot
  line for him — pouch landing + XP are the proof.
- Phase 54 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 977 `.go`
  files, 39 packages (new `internal/content/slayer`, 24
  files; the `onItemOnNpc` + `onNpcBeforeDeath` hub
  families — 68/108 firable, `Api.On*` 72 methods, 4 named
  overloads so 68 distinct families; the methods-as-families
  recount is in the phase-54 paragraph of the plan).
- Phase 54 `go test ./... -p 1 -count=1 -v`: all 39 packages
  pass (5,607 passing test cases: 4,319 top-level + 1,288
  subtests, 0 failures, 0 skips — 5,542 from phase 53 + 65
  new: Slayer tables/handlers + engine seams + the two
  live-found engine fixes' regression tests; the temporary
  real-cache probe tests were deleted after use).
- Phase 54 `go test -race` on the touched packages
  (`internal/content/slayer`, `cmd/server`,
  `internal/plugins`, `internal/listeners`, `internal/game`,
  `internal/content/npcdrops`, `internal/content/woodcutting`):
  clean (exit 0, 7/7 ok, 0 DATA RACE warnings).
- Phase 54 LIVE verification (smoke54, port 47154, fresh
  server per leg, this session): 14 of 14 legs PASS, 104
  checks, 0 failures — assignment (8/8), killcount (7/7),
  gate (4/4), gem (4/4), rewards (11/11), mortimer (10/10),
  superior (5/5), keys (8/8), bracelets (7/7), finishers
  (8/8), cavehorror (4/4), dev (13/13), regression (9/9),
  equipment (6/6). Six live-found bugs fixed in-phase (see
  below); the other leg failures were corrected leg
  premises, not server bugs (see below).
- Phase 54 live-found bugs FIXED in-phase: (1) The
  assignment dialogue's speaker was NPC id 0 ("Tool
  Leprechaun"): Slayer's `playSteps`/`playAssignmentBranch`
  built `StartNamedRequest` with NPCID only, and the
  playback renders an NPC line's speaker from
  `event.DefinitionID` (`transcript_steps.go`), while TS's
  `npc-dialogue:start` handler resolves the definition from
  npcId (`NpcDialogues.plugin.js:1380-1381`). Both requests
  now set `DefinitionName` + `DefinitionID`. Engine-side
  gap recorded in gap 37: any future content forgetting
  DefinitionID gets the id-0 speaker. (2) Slayer state did
  not survive a relogin: only `slayer:offered-tasks` was
  registered via `PersistAttribute`, and the persist
  registry gates saving (unregistered attributes never
  reach the save); the shapes were wrong too (`map[int]int`
  snapshots fail the persist validator and abort the whole
  save; loaded values decode as `map[string]any` with
  float64 numbers). All six upstream attributes are now
  registered (`slayer:varps`, both bracelet charges default
  30, task XP, previous-task default 0, offered-tasks as
  `[]map[string]int`); `save()` builds `map[string]int`
  with string keys and skips zero toggle varbits;
  `restore()` parses all three shapes tolerantly via
  `snapshotVarps` + the `attrInt` helper. (3) Task blocking
  was completely dead: `Tables.VarbitIDs` was populated
  only from `requiredVarbits` + `persistedVarbits`, neither
  of which contains any `slayer_blocked_*` name, so
  `hasBlockVarbit` was always false and `blockedTaskIDs`
  always empty. `LoadFromCache` now resolves
  `slayer_blocked_{blocks}_{slot}` per master x slots 1-6 +
  diary via `defs.GetVarbitId`, skipping missing ones
  silently (Mortimer slots 3-6 + diary do not exist in the
  cache); unit test asserts `slayer_blocked_turael_1` ==
  17812 and `slayer_blocked_mortimer_3` is absent. (4) The
  Slayer levels were missing: the definition Store reads
  `npc-combat-defs.json` (963 NPCs, no banshee) and
  `monsters-complete.json` is not in the repo, so the Store
  reported level 0 for every Slayer monster and the combat
  gate passed everyone through. The 317 monsters with
  `slayer_level` > 1 are transcribed into Go source
  (`levels.go`, SHA-256 cited) as the fallback after the
  definition/seam lookup; the banshee is 15, not 5 as the
  plan first said. A verbatim `monsters-complete.json`
  import would also fix it (and other definition gaps) but
  needs Tyler's approval — see gap 37. (5) ENGINE: the
  transcript runner dropped `After` on handled action
  steps with End: Mortimer's task choice (and the
  post-talk offer, the Rewards open, the cancel-task ask)
  never fired, because TS runs them via `queueMicrotask`
  (`Masters.Slayer.js:446`) after the close and Go has no
  microtask. `executeTailStep` now runs `After` after
  `close()` on the handled+End path (regression test
  `TestActionStepAfterRunsAfterClose`). (6) ENGINE:
  `npcCombatant.Hitpoints()` treated 0 as "unset" and fell
  back to the definition maximum, so a finisher monster
  kept alive at 0 HP read back 105 and every later hit
  "healed" it — the rock hammer always saw it as too
  strong, and the queued lethal hit was dropped by
  `AddPendingHit`'s 0-HP guard. `NPC` now carries a
  `hitpointsSet` flag (`NPC.SetHitpoints`, used by the
  spawn/respawn/combat paths); `Hitpoints()` returns the
  field when nonzero or set, else the definition fallback
  (regression test `TestNPCCombatantHitpointsZeroStaysZero`;
  one existing test needed the same treatment —
  `TestHitSnapshotsMapping` assigns the field directly, so
  the nonzero branch preserves it). `lethalHit` raises a
  0-HP monster to 1 HP first, then lands exactly 1 damage
  through the normal death path.
- Phase 54 corrected leg premises (server correct
  throughout): (1) The Rewards interface never re-opens
  after a confirm — TS's `whileOpen` is a guard, not a
  re-open; the interface stays open and varps refresh it,
  so the cancel/block clicks go straight to the still-open
  interface. (2) Main-modal interfaces open via
  WIDGET_OPEN_SUB (103), not WIDGET_OPEN (100):
  `SendInterface` mounts a sub-interface, so the legs now
  check `widgetOpenSubSeen`, not `widgetOpenSeen` (the
  rewards/dev/mortimer legs all had the wrong check; the
  clicks worked throughout, only the observation was
  wrong). (3) The rewards open poll re-clicked every
  500 ms, faster than a tick, restarting the walk to the
  master each time — click once and wait, re-clicking only
  after 3 s without an open. (4) The rolled-master varbit
  is cleared by the pick (`choice.go:227`), so the mortimer
  leg reads it before picking, not after. (5) The superior
  and keys legs asserted Slayer XP == 10x HP without the
  seeded level-99 baseline (13,034,431) — the expectation
  is now baseline + 10x HP. (6) The superior, cavehorror
  and equipment legs seeded combat 99s but not Slayer, so
  the gate refused every attack (abyssal demon 85, cave
  horror 58, banshee 15) and nothing ever fought —
  `seedKit` now seeds Slayer 99 and the two direct-seed
  legs do too. (7) `killCount`'s permanent skip map blocked
  respawns (they reuse the session index) — the bracelets
  leg starved at 8 of 20 kills; the lookup already excludes
  dead NPCs, so the skip map is gone. (8) The bracelet
  Check line is "Your bracelet of slaughter has 30 charges
  left.", not "It has 30 charges left." (9) The regression
  leg read the save the moment the chop animation appeared
  — XP lands when a log is cut, ticks later; it now waits
  for "You get some logs." (10) The equipment leg seeded
  Attack 40 with level-99 XP, so the banshee's drain (10%
  of MAX level per TS) zeroed it in 8 hits; with level-40
  XP the drain is exactly 4/hit and 40 -> 8.
- Phase 44 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 835 `.go`
  files, 27 packages (new `internal/content/crafting`, 26
  files; no new hub family — 59/108 firable, unchanged).
- Phase 44 `go test ./... -p 1 -count=1 -v`: all 27 packages
  pass (4,946 passing test cases: 3,764 top-level + 1,182
  subtests, 0 failures, 0 skips — 4,863 from phase 43 + 83
  new: 5 loader/foundation (all 271 `crafting.json` names
  resolve — 112 via lowercase gameval + 159 via the
  fallback table transcribed from `ItemIdentifiers.ts` with
  display-name verification, enums 4318/4319, varbits
  13892/13893/3207, 12 sequences) and 78 units (leather
  thread accounting, gem crush curve, jewellery
  quantity/varbits/fall-through, pottery crack curve,
  spinning `crafting:spun` + spool absorb, walk-away/member
  filtering); the temporary phase-44 probe tests were
  deleted after use. Zenyte gem-cut XP is 50 in
  `crafting.json` (OSRS says 200) — ported as-is, per the
  verbatim-import rule.
- Phase 44 `go test -race ./...`: the coordinator's run was
  clean, 27/27 packages ok, exit 0, no DATA RACE warnings,
  and the known `TestEngineTicksAtRate` timing flake did
  not appear (coordinator-verified independently; the
  workers' race runs were clean too). The parent's first
  full run failed only on the known §20 race-load timing
  issue in `cmd/server`
  (`TestShutdownEngineDrivenSavesWalkedPosition`: "timed
  out waiting for walk arrival", no DATA RACE); a re-run
  of `cmd/server` with `-race` passed clean.
- Live phase-44 smoke tests (throwaway harness in
  `/home/hatch/smoke44/`, eight modes driving a real
  WebSocket client against the real server binary + real
  rev-242 cache from a temp root outside the repo; legs run
  singly, 68 of 71 checks passing): jewellery PASS 13/13
  (interface 446, varp 2224 1→5, 5 gold rings + 75 XP,
  varbit 13892 moved, 1 sapphire ring + 40 XP), spinning
  PASS 11/11 (menu mode 16, anim 13139, sound 2590, wheel
  loc anim 466; spool absorbed live — varbit 17291 = 5 on
  the wire, `fletching:spool-charges` = 5 in the save, 0
  bow strings left in inventory), cutting PASS 9/9 (3
  sapphires, 150 XP, anim 888, sound 2586), leather PASS
  9/9 (5 gloves, XP 13428 — 13.8→13 truncation confirmed
  — thread reel consumed on the 5th use), pottery PASS
  16/16 (soft-clay mix chat with `<br>`, shape menu mode 0,
  3 unfired pots, fire menu mode 9, 3 pots fired, XP 13399
  — 6+6 per pot), full-inventory 2/5 (see below),
  walkaway PASS 5/5 (count frozen at 1 bow string, no late
  anims), furnace fall-through PASS 3/3 (Smithing bars
  menu opens, Bronze first, with ore and no mould). The
  full-inventory leg's 3 failures are a corrected leg
  premise, not a port bug: with a full inventory, spinning
  still made 1 bow string (+15 XP, flax 5→4) because
  `canGrantAfterConsumption` previews after deleting the
  material, so a 1:1 craft always fits in the freed slot —
  TS-faithful (true in real OSRS too); no Crafting recipe
  can refuse on a full inventory through this path. Two
  harness issues fixed in the harness, not the port:
  seeding non-stackable flax/sapphires as one-slot stacks
  (one `DeleteNumber` clears the whole slot — seed one
  per slot, the smoke43 trap) and the recorder returning
  the first recorded 2046 frame instead of the latest
  (which hid the mode-9 fire menu). Sub-units unit-covered
  only, not observed live: weaving, battlestaves, snelm,
  limestone, light orbs, buttons, gem sickles, perfect
  jewellery (two-mould prompt), amethyst, glassblowing,
  silver jewellery, combine, hunters' pouches. Station
  coordinates probe-verified vs the real cache: Furnace
  24009 at (3226,3256,0); Potter's Wheel 14887 at
  (3087,3409,0); Pottery Oven 11601 at (3084,3407,0);
  Spinning wheel 14889 at (3081,3430,0) and (3209,3212,1).
  No NPC staging was needed (stations are map objects).

- Phase 43 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 808 `.go`
  files, 26 packages (new `internal/content/smithing`, 20
  files; new `onSpellOnItem` hub family, 59/108 firable).
- Phase 43 `go test ./... -p 1 -count=1 -v`: all 26 packages
  pass (4,863 passing test cases: 3,681 top-level + 1,182
  subtests, 0 failures, 0 skips — 4,766 from phase 42 + 97
  new: 10 tables/loader (load-proven vs the real cache, 14
  smelting / 6 cannonballs / 2 blurite / 6 spears / 188
  anvil products, enum-846 zero-means-1, fallback
  constants, steel-cannonball kept via ItemIdentifiers 2),
  28 core loops (smelt timing/XP/iron-fail, anvil
  quantity/product, cannonball batches, spear lock, ring
  charges, session stops), 34 godswords/dragonshields/
  superheat (combinations, dismantle, visage timelines,
  wyvern Magic drain, superheat conversions + 3-tick pace),
  3 onSpellOnItem seam (registration, emit, dispatch),
  1 object-name-resolver wiring test, 3 wiring tests
  updated for the Smithing load order, plus subtests; the
  temporary phase-43 probe tests were deleted after use).
- Phase 43 `go test -race ./...`: the coordinator's run passed
  clean 26/26, but the parent's first full run REPRODUCED the
  phase-37-suspect race — two genuine DATA RACE warnings in
  `cmd/server` (`TestReloginResumesAtWalkedTile`):
  `SetCombatCycleSource` (`combatant.go:484`) and
  `SetAggressionCombatBridge` (`npc_aggression.go:372`) writes
  during a second `buildServer` vs a first test server's
  in-flight tick goroutine reading them. Root cause: `Engine.Stop`
  waited for the scheduler loop but NOT for a tick already in
  flight (`go e.runTick`), so a stopped server's tick could run
  past Stop into the next test's build. Fixed by the parent in
  this phase (`internal/game/engine.go`: a `sync.WaitGroup`
  tracks in-flight ticks; `Stop` waits for it after the loop
  exits; `TestEngineTicksAtRate`'s post-Stop poll became an
  immediate assertion — the regression check for the fix).
  After the fix: full-race run failed only on the known
  pre-existing `TestEngineTicksAtRate` timing flake in
  `internal/game` (TickCount 4 over ~60 ms, no DATA RACE);
  `cmd/server` race runs 2 and 3 clean; `internal/game`
  race re-run clean. Production was never affected: a single
  server installs all sources in `buildServer` before
  `Start`. See also §20, corrected below.
- Live phase-43 smoke tests (throwaway harness in
  `/home/hatch/smoke43/`, seven modes driving a real
  WebSocket client against the real server binary + real
  rev-242 cache from a temp root outside the repo; legs run
  singly, 38 checks, 0 failures): smelt-bronze PASS 7/7
  (1 bronze bar, 6 Smithing XP — 6.2 truncated — anim 899
  + sound 2725, the smelt/retrieve chat lines, Smelt menu
  lists 11 bars, Bronze first), smelt-menu PASS 4/4 (script
  2046 on opcode 110, title "What would you like to
  smelt?", Bronze bar first), anvil-smith PASS 8/8
  (interface 312: varbit 3216 = 1, varp 2224 = 5; 5 bronze
  daggers, 60 XP — 12 each — anim 898, varbits 13894/13895
  = 1, "You hammer the bronze and make a dagger."),
  walkaway PASS 5/5 (exactly 1 bar, 6 XP, 0 furnace anims
  after walking away), ore-on-furnace PASS 3/3 (copper ore
  on Furnace 24009 at (3226,3256) opens the Smelt menu),
  bar-on-anvil PASS 2/2 (bronze bar on Rusted anvil 39620
  at (3227,3250) opens interface 312), full PASS 9/9
  (smelt 1 bronze bar with a 28/28 inventory still
  produces the bar — TS-faithful, no space check in TS;
  smithing nails, 15 per bar, with 2 free slots produces 0
  nails, 0 XP, bar unconsumed). One live-found wiring gap
  fixed in-phase: `SetObjectNameResolver` was never called
  in `cmd/server`, so the item-on-object router was a
  no-op — wired from the cache definitions (cooking's
  `SetObjectInfo` precedent) and re-verified live by the
  ore-on-furnace + bar-on-anvil legs. Two harness bugs
  fixed in the harness, not the port: seeding 5
  non-stackable bars/ores in one slot (one `DeleteNumber`
  clears the whole slot — seed one per slot) and triggering
  walkaway on the first anim 899, which is `beginSmelt`,
  4 ticks before the bar lands (wait for the retrieve
  chat). Sub-units unit-covered only, not observed live:
  Cannonballs, Gear, Godswords, DragonShields, Spears,
  Superheat (incl. the new `onSpellOnItem` seam — built
  but no live spell cast was run). No NPC staging was
  needed (furnaces/anvils are map objects) and no
  eager-spawn wait.

- Phase 42 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 787 `.go`
  files, 25 packages (new `internal/content/mining`).
- Phase 42 `go test ./... -p 1 -count=1 -v`: all 25 packages
  pass (4,766 passing test cases: 3,605 top-level + 1,161
  subtests, 0 failures, 0 skips — 4,713 from phase 41 + 53
  new: 40 mining top-level + 13 subtests (core loop,
  tables/load-proven vs the real cache, depletion/respawn,
  pickaxes, gems, clue geodes, crystal/infernal charges,
  varrock/prospector, saltpetre dig, calcified water cycle,
  ancient essence movement) and the 3 wiring tests updated
  for the Mining load order (F2P: Fishing → Mining →
  Woodcutting; members: Fletching → Mining → Woodcutting);
  the temporary phase-42 probe tests were deleted after
  use).
- Phase 42 `go test -race ./...`: no data race anywhere;
  the coordinator's first full run passed 25/25; the
  parent's first full run failed only on the known
  pre-existing `TestEngineTicksAtRate` timing flake in
  `internal/game` (TickCount 2 over ~60 ms at the 5 ms
  rate), and a re-run of `internal/game` with `-race`
  passed clean. The phase-37-suspect `combatant.go`
  `SetCombatCycleSource` race still does not reproduce.
- Live phase-42 smoke tests (throwaway harness in
  `/home/hatch/smoke42/`, four modes driving a real
  WebSocket client against the real server binary + real
  rev-242 cache from a temp root outside the repo; legs run
  singly, 18 checks, 0 failures): copper-tin PASS 8/8
  (Mine copperrock1 10943 at (3228,3144) then tinrock1
  11360 at (3224,3146) in the Lumbridge Swamp mine: 7
  copper + 7 tin ore, 238 Mining XP, ores-mined varp 4526
  = 14, bronze swing anim 625 + success sound 3600 on the
  wire, the "You manage to mine some copper." / "...tin."
  chat lines), depletion PASS 4/4 (8 copper ores from the
  one rock = 8 depletion + respawn cycles, varp 4526 = 8,
  anim 625 + sound 3600), full PASS 3/3 (full inventory:
  0 ore, 0 XP, no swing anim), walkaway PASS 3/3 (first
  ore at varp 1, walked to (3235,3150), ore count and varp
  frozen at 1 after 30 s). Two harness lessons, both
  harness bugs, not port bugs: a copper rock holds exactly
  one ore and the session stops on depletion (TS-faithful,
  `Mining.plugin.js` ~874/951/974), so the legs re-click
  after each depletion like a player; and the ore chat
  line is "You manage to mine some copper." (first word of
  the rock name, `oreMessage`, plugin.js:649-651), not
  "...copper ore."; and `invAmount` returns only the first
  matching slot, so ore totals sum slots (ores are not
  stackable). No NPC staging was needed (rocks are map
  objects) and no eager-spawn wait.
- Phase 41 (`go build ./...`, `go vet ./...`, `gofmt -l .`:
  clean. `CGO_ENABLED=0 go build ./...`: clean. 772 `.go`
  files, 24 packages (new `internal/content/shopkeepers`).
- Phase 41 `go test ./... -p 1 -count=1 -v`: all 24 packages
  pass (4,713 passing test cases: 3,565 top-level + 1,148
  subtests, 0 failures, 0 skips — 4,696 from phase 40 + 17
  new: 10 shopkeepers (bindings, currencies, point-currency
  clamps, install/open/shared/Default/custom), 2 listener
  arrival-path (wandering-NPC still interacts, transformed
  NPC drops), 5 definition/shop wiring (npcInteractions
  parsing, custom-shop origin); the temporary phase-41
  probe test was deleted after use).
- Phase 41 `go test -race ./...`: no data race anywhere; the
  first full run failed only on the known pre-existing
  `TestEngineTicksAtRate` timing flake in `internal/game`
  (TickCount 3 over ~60 ms at the 5 ms rate — the documented
  flake under race slowness, tolerance never changed), and a
  re-run of `internal/game` with `-race` passed clean; the
  other 23 packages passed on the first run. The
  phase-37-suspect `combatant.go` `SetCombatCycleSource`
  race still does not reproduce.
- Live phase-41 smoke tests (throwaway harness in
  `/home/hatch/smoke41/`, five modes driving a real
  WebSocket client against the real server binary + real
  rev-242 cache from a temp root outside the repo; legs run
  singly, 32 checks, 0 failures): shop-open PASS 7/7
  (Trade on Shop keeper 2821 → shop 1102 Edgeville General
  Store on the wire, id/title/currency 995, the 14 file
  stock rows in order), shop-buy PASS 7/7 (1 pot 1931 for
  1 coin; coins 1000→999, pot in inventory, re-open shows
  stock 5→4), shop-sell PASS 7/7 (pot sold for sellPrice 0;
  pot gone, coins 1000, re-open shows stock 5→6),
  shop-shared PASS 3/3 (Trade on Raum Urda-Stein 1943 → NO
  shop opens — shared trader, no subscriber, no Default
  version — and the player walks to the NPC), shop-tokkul
  PASS 8/8 (Trade on TzHaar-Hur-Lek 2184 → Default shop
  1468, 16 file rows, currency item -1 as TS sends it;
  bought 1 copper ore 438 for 4 Tokkul, 100→96). Two
  live-found bugs fixed in-phase: the NPC-arrival closure
  dropped interactions when a wandering NPC stepped off
  its click-time tile (TS validates identity/HP/plane
  only, `MovementQueue.ts:1696-1704`); `tradeVersion`
  picked only a subscriber's shop and never fell back to
  the ` (Default)` version (TS picks it itself,
  `Shopkeepers.plugin.js:155-171`). Arrival finding: the
  TzHaar gem-store NPC cannot be routed to from 3 tiles
  south (2464,5152) — the counter/wall blocks the route —
  so the tokkul leg seeds adjacent (2464,5150).
- Phase 40 `go test ./... -p 1 -count=1 -v`: all 23 packages
  pass (4,696 passing test cases: 3,548 top-level + 1,148
  subtests, 0 failures, 0 skips — 4,678 from phase 39 + 18
  new: 8 game ForceMovement/click-delay/mobility/OnStop, 8
  wildernessditch resolveJump/guards/flow, 2 sync
  forced-movement views; the temporary gap-11 probe test
  was deleted after use).
- Phase 40 `go test -race ./...`: passes clean, 23/23
  packages, no data race — the phase-37-suspect
  `combatant.go` `SetCombatCycleSource` race still does not
  reproduce.
- Live phase-40 smoke tests (throwaway harness in
  `/home/hatch/smoke40/`, four modes driving a real
  WebSocket client against the real server binary + real
  rev-242 cache from a temp root outside the repo; legs run
  singly): ditch-south PASS 4/4 (Cross on (3090,3521) from
  (3089,3520) → landed (3090,3523), jump anim 6132 and sound
  2462 delay 25 on the wire), ditch-north PASS 4/4 (Cross
  from (3089,3523) → landed (3090,3520)), ditch-turn PASS
  4/4 (Cross on (2996,3530) face 3 from (2995,3531) →
  landed (2998,3530)), ditch-wall PASS (walked north without
  Cross, stayed at (3089,3520)). Arrival-tile finding: a
  diagonal corner tile does not reach a 1x2 solid
  (`reachRectangle1`), so the player steps to the
  side-adjacent tile before jumping and lands 3 tiles from
  the arrival tile, not the click-time tile. Gap 11's wall
  leg is RESOLVED by this phase: the clipped rows are the
  ditch itself (probe evidence in gap 11).
- `go build ./...`, `go vet ./...`, `gofmt -l .`: clean.
  `CGO_ENABLED=0 go build ./...`: clean. 761 `.go` files,
  21 packages (new `internal/session/gateway.go`).
- `go test ./... -p 1 -count=1 -v`: all 21 packages pass
  (4,664 passing test cases: 3,516 top-level + 1,148
  subtests, 0 failures, 0 skips — 4,648 from phase 36 + 16
  new, exactly the 11 gateway tests + 5 handler routing
  tests).
- `go test -race ./...` (full run) does NOT pass cleanly
  on this tree under load — and the same run on the clean
  phase-36 tree (commit `93250d7`, git worktree) fails
  the same way, so this is pre-existing, not a phase-37
  regression: (a) `internal/game` `TestEngineTicksAtRate`
  fails (the known 5 ms timing flake under race
  slowness; it passes serialized, tolerance untouched);
  (b) `cmd/server` timing-sensitive savewiring tests fail
  under race load — on the baseline tree three of them
  time out (`TestShutdownEngineDrivenSavesWalkedPosition`,
  `TestReloginResumesAtWalkedTile`,
  `TestReloginRoundTripOverWebSocket`: "timed out waiting
  for walk arrival / disconnect save"); on this tree
  `TestReloginResumesAtWalkedTile` failed with one genuine
  data-race report instead: package-level combat-cycle
  source written by `SetCombatCycleSource`
  (`internal/game/combatant.go:484`, via
  `InstallCombatSources` in `cmd/server/combatwiring.go:413`
  during a second `buildServer`) while a first server's
  tick goroutine reads it (`combatCycle()`,
  `combatant.go:495`). That race is pre-existing code the
  phase did not touch (the phase diff is only
  `gateway.go`, `handler.go`, `server.go` wiring,
  `main.go`, `doc.go`, and tests) and it does not
  reproduce in isolation: the single test passes 3/3
  with `-race` on both trees. It is a real race worth
  fixing, but it is not this phase's scope; the
  non-race suite above is green. RESOLVED in phase 43
  verification (2026-11-21): the parent's first full-race
  run reproduced it with a second warning alongside it
  (`SetAggressionCombatBridge`, `npc_aggression.go:372`,
  same pattern) and fixed the root cause — `Engine.Stop`
  waited for the scheduler loop but not for a tick already
  in flight, so a stopped server's tick ran past Stop into
  the next test's build. `Engine.Stop` now waits for
  in-flight ticks via a `sync.WaitGroup`
  (`internal/game/engine.go`); after the fix the race
  runs clean (see the phase-43 race line above). The
  single-server production path was never affected. A
  second, distinct race in the same area was found and
  fixed in phase 45 verification (2026-11-22): the first
  full-race run failed with 9 DATA RACE warnings —
  `TaskManager.Process` (tick goroutine) vs
  `TaskManager.Schedule` from a startup hook
  (`enchantjewellery.ensureTask` during
  `EmitServerStartup` in `Server.Start()`). Root cause:
  `Start()` started the engine before emitting the
  startup hooks, so the first tick overlapped hook
  scheduling; Smithing schedules from startup hooks too
  (same class). Fix: emit the hooks before starting the
  engine (`cmd/server/server.go`) + regression test
  `TestServerStartHooksBeforeFirstTick`; race runs clean
  since (see the phase-45 race line above).
- Live phase-37 checks (throwaway roots outside the repo,
  real server binary + real rev-242 cache, roots kept at
  `/home/hatch/live37/` and `/home/hatch/live37-f2p/`):
  server on :49703 with the real cache — `GET
  /gateway/jav_config.ws` → 200, 649 bytes, byte-exact
  against an expectation derived independently from
  `GatewayTarget.ts` (41 parsed lines, host 127.0.0.1,
  port 49703, `param=25=242`); `GET
  /gateway/worldlist.ws` → 200, 30 bytes, decoded
  length=26, count=1, id=1, flags=0x1 (members), host
  127.0.0.1, activity `tsps`, location 0, population 0.
  Routing: query string → 200, POST → 200 (no method
  check, as in TS), `/gateway/jav_config.ws/extra` →
  404, unknown paths → 404, plain `/` → 404, both
  responses carry `Access-Control-Allow-Origin: *` and
  the correct Content-Type. Second server on :49704
  with `PUBLIC_HOST=play.example.com` and an F2P
  world.json (freetoplay plugin enabled + an `f2p`-tagged
  zone covering the spawn, temp root only): codebase
  `http://play.example.com/`,
  `param=17=http://play.example.com:49704/gateway/worldlist.ws`,
  worldlist flags=0x0, host `play.example.com`,
  activity `tsps`, 37 bytes. Both live servers stopped
  afterwards; the `/home/hatch/live36` servers were not
  touched.
  Honest limits: only the three smoke legs were observed
  live; Gnome, Churn, SacredEel, LeapingFish, doughs,
  karambwan, the other 167 recipes, and the infernal-harpoon
  cook are unit-covered only; no SkillLevelUp feedback was
  observed live (no emitter exists yet).
- Live phase-35 smoke tests (throwaway harness in
  `/home/hatch/smoke35/`, four modes driving a real
  WebSocket client against the real server binary + real
  rev-242 cache from temp data roots outside the repo;
  harness + roots kept at `/home/hatch/smoke35/`): 4 modes
  × 3 runs, 0 failures, each from a fresh temp root, runs
  executed singly via a `RUNS` override (a full pass
  exceeds the background-exec wall clock). `fishing`
  (Fishing 1, small net 303, spot 1530 at (3240,3146)):
  Bait at level 1 refused with the level box "You need at
  least level 5 Fishing to bait these fish." and no rod
  animation; Net → "You cast out your net..." + anim 621
  + "You catch some raw shrimps.", save 1 shrimp (317)
  and 10 Fishing XP (skill 10); walking away stops the
  loop (no further shrimp in 30 s, save at (3252,3160,0)).
  `fishing-rod` (Fishing 5, rod 307, bait 313 ×20, same
  spot): "You cast out your line..." + anims 622/623 +
  "You catch a raw sardine.", save 1 sardine (327), bait
  20→19, 20 XP. `fishing-fly` (Fishing 20, fly rod 309,
  feathers 314 ×20, spot 1527 at (3238,3252)): Lure →
  "You catch a raw trout" (no period — TS is explicit,
  `plugin.js:222`) + anims 622/623, save 1–9 trout
  (catch-chance variance), feathers consumed, 50 XP per
  trout; Bait refused at level 20 with "You need at
  least level 25 Fishing to bait these fish." (pike gate).
  `fishing-full` (28 distinct items, same spot):
  "You can't carry any more fish." + sound 2277 on the
  wire, net anim 621 never plays, save still holds only
  the seeded shrimp and 0 XP. Three harness bugs were
  found by the first smoke runs and fixed before the
  passing runs (all harness-side, none in the port):
  (1) the driver wrote no `npc-spawns.json`, so the world
  had zero NPCs — per-mode spawns added in the temp root
  only (smoke27 goblin precedent; coordinates are
  upstream's own); (2) Bait was clicked with opcode 12
  (option 2) — spot 1530's actions are [Net, "", Bait],
  so Bait is action slot 3, opcode 34 (TS
  `getActions()[clickType-1]`); (3) the fly check expected
  a period after "trout" that TS does not send, and the
  full check expected 0 shrimp though the seed itself
  holds one 317. Honest limits: only the four smoke legs
  were observed live; the harpoon/crystal/infernal/
  karambwan/Rada's/spirit-flake/clue-bottle/guild legs are
  unit-covered only; spot depletion/movement (the 1/90
  random move) was not observed live; no SkillLevelUp
  feedback was observed live (no emitter exists yet).
- Live phase-34 smoke tests (throwaway harness in
  `/home/hatch/smoke34/`, `fletching` mode, a copy of the
  phase-32 harness with a `ServerWidgetRunScript` (opcode
  110) recorder case plus `useOnItem` (INVENTORY_USE_ON 241
  kind 4) and `resumeMenu` (RESUME_PAUSEBUTTON 252)
  senders, driving a real WebSocket client against the real
  server binary + real rev-242 cache from temp data roots
  outside the repo, with a Fletching level 5 seed — knife
  946, logs 1511 ×10, bow string 1777, unstrung shortbow
  50, bow string spool 31052; harness + roots kept at
  `/home/hatch/smoke34/`): 3 runs, 11 checks each, 0
  failures, each from a fresh temp root, runs executed
  singly via a `RUNS` override (a full 3-run pass exceeds
  the background-exec wall clock). Knife on logs opened
  the CreationMenu (script 2046 on the wire, alongside
  2379); choosing arrow shafts Make-All produced 10
  "You carefully cut the wood into 15 arrow shafts."
  messages and fletching anim 1248 on the wire, and the
  save held 150 arrow shafts (52) and 50 Fletching XP
  (skill 9). Bow string on the unstrung shortbow strung
  it in one batch with NO second menu (2046 count stayed
  1), "You add a string to the bow." and anim 6678 on the
  wire, and the save held 1 shortbow (841) and 55 total
  Fletching XP. Bow string on the spool filled it —
  "You add 5 bow strings to the spool. It now holds 5."
  on the wire, and the save held
  `fletching:spool-charges` == 5. Honest limits: only
  the three smoke legs were observed live (shafts,
  stringing, spool fill); the other 167 recipes, the
  diary tasks, and the chisel/hammer paths are
  unit-covered only; no SkillLevelUp feedback was
  observed live (no emitter exists yet).
- Live phase-33 smoke tests (the phase-32 harness in
  `/home/hatch/smoke32/`, `woodcutting` mode, re-run as a
  regression on the final code): 3 runs, 9 checks each, 0
  failures, each from a fresh temp root. A real axe
  chopping a real tree: "You swing your axe at the tree."
  on the wire, bronze chop anim 879 (+ 65535 reset), "You
  get some logs." twice, the tree depleting to stump 1342
  at the tree tile, the respawn overlay client script 5474,
  the tree respawning at the same tile, and the save holding
  2 logs (1511, one per slot — logs do not stack), 50
  Woodcutting XP (25 per log, skill 8), and
  `woodcutting:logs-chopped` == 2. The stump 1342 matches
  the load-time memo cross-checked against the real cache
  (temporary probe, deleted): the normal tree 1276 is 2x2
  in the cache, and all 273 tree object ids carry a memo
  entry and a footprint. Honest limits: the six sub-units
  are unit-covered only live — no Ent kill/chop, no vine
  clearing, no clue-nest roll, no crystal/infernal Check
  or charge drain was observed over the wire (the harness
  has no modes for them); nest drops unobserved live (the
  normal tree has `birdNests: false`; the 1/256 rate is
  unit-covered only).
- Live phase-32 smoke tests (throwaway harness in
  `/home/hatch/smoke32/` — a copy of the phase-30 harness
  with a `woodcutting` mode driving a real WebSocket
  client against the real server binary + real rev-242
  cache from temp data roots outside the repo, with staged
  fixtures — a bronze axe (1351) in the inventory, the
  repo's shipped `item-alch.json` + `item-gameplay.json`
  for the weapon interface — nothing copied into the
  repo; harness + roots kept at `/home/hatch/smoke32/`):
  3 runs, 9 checks each, 0 failures, each from a fresh
  temp root. A real axe chopping a real tree: "You swing
  your axe at the tree." on the wire, bronze chop anim
  879 (+ 65535 reset), "You get some logs." twice, the
  tree depleting to stump 1342 at the tree tile, the
  respawn overlay client script 5474, the tree respawning
  at the same tile, and the save holding 2 logs (1511,
  one per slot — logs do not stack), 50 Woodcutting XP
  (25 per log, skill 8), and `woodcutting:logs-chopped`
  == 2. The tree is a normal tree (id 1276 at 3086,3526,
  3 tiles from spawn — the tile was found by a
  cache-map decode probe, since the server never sends
  `LocAddChange` for untouched map trees; the real client
  reads them from its own cache) and depletes on the
  first successful log, per the TS rule. Two bugs were
  found by the first smoke run and fixed before the
  passing runs: (1) `treeAt` never found real map trees
  — it only consulted `ObjectsAt` (runtime
  registrations), so every chop failed with "You can't
  reach that tree right now"; fixed with the
  `ObjectManagerAPI.Get` seam (`MapObjects.get`). (2)
  Register-time capture of the TaskManager/ObjectManager
  read nil (both install on the hub after plugin Load),
  so the loop could never tick; fixed by lazy resolution
  at use time — and the first form of that fix, an
  `OnServerStartup` schedule, raced the tick goroutine
  (`go test -race` caught it in `cmd/server`); the
  startup hook was removed and the 1-tick task now
  schedules on the first chop, which runs on the tick
  goroutine through the turn-packet drain. All three
  passing runs used the final code. Honest limits: nest
  drops unobserved live (the normal tree has
  `birdNests: false`; the 1/256 rate is unit-covered
  only); walk-away/disconnect stop not separately
  observed live (the tree depletes after each log
  anyway; the disconnect save landed normally).
- Live phase-30 smoke tests (throwaway harness in
  `/home/hatch/smoke30/` — an extension of the phase-29
  harness with varp-frame, projectile-height, and
  NPC-hit-timestamp recording plus four new modes —
  driving real WebSocket clients against the real server
  binary + real rev-242 cache from temp data roots
  outside the repo, with staged fixtures — two goblin
  spawns (id 3030) + one `monsters-complete.json` entry
  carrying only `hitpoints: 50` for the goblin (a 5-HP
  goblin dies on a dark bow's first hit, so the second
  hitsplat never lands; smoke28's max_hit 8 / attack 99
  staging was tried first and made the goblin lethal
  across the long fights — corrected to hitpoints-only),
  the repo's shipped `item-alch.json` +
  `item-gameplay.json` for the weapon interfaces —
  nothing copied into the repo; harness + roots kept at
  `/home/hatch/smoke30/`): 3 runs, 8 modes each, 34
  checks per run, 0 failures. Melee 3/3, ranged 3/3
  (bronze-arrow projectile heights 163/146 — 40.75/36.5
  ×4 — on the wire), magic 3/3, profile 3/3 (ascension
  crossbow attack anim 15114, the profile's
  npcAttackAnimation vs an NPC target, never the 4230
  style fallback; ascension bolt projectile 4437),
  darkbow 3/3 (dragon-arrow projectile 1120; the two
  hitsplats of one shot landed 597–601ms apart — exactly
  one tick — in every run), orb 3/3 (varp 300 == 1000
  and varp 301 == 0 at login), crystalbow 3/3
  (projectile 249; the bow stayed equipped, slot 4214,
  after firing), death 3/3 (anims [422 424 836], "Oh
  dear, you are dead!", respawn (3089, 3524, 0), HP
  99/99). Harness corrections during the phase: the
  profile check first expected 15113 (the vs-player
  anim) — the expectation was wrong, the code is
  TS-faithful; the darkbow check first failed on a 5-HP
  goblin (first-hit kill) — fixed by the 50-HP staging.
  A full 3-run driver pass exceeds the background-exec
  wall clock (~520s SIGTERM mid-run-2), so runs were
  executed singly via a `RUNS` override: run 1 8/8,
  run 2 8/8, run 3 8/8, each from a fresh temp root.
  The coordinator applied Worker C's two special-fire-
  sound call-site hunks (melee + ranged `Start`) before
  verification. Honest limits: deathComponents splitting
  is unit-covered only (live PvP still blocked — no PvP
  kill exists to observe it on); the NPC-with-spell
  branch is unit-covered only (no production path sets
  an NPC's cast spell); the queued-graphic losing case
  is unit-covered only.
- Live phase-29 smoke tests (throwaway harness in
  `/home/hatch/smoke29/` driving real WebSocket clients
  against the real server binary + real rev-242 cache from
  temp data roots outside the repo, with staged fixtures —
  two goblin spawns (id 3030), the repo's shipped
  `item-alch.json` + `item-gameplay.json` for the
  bow/scimitar/staff interfaces — nothing copied into the
  repo; harness + roots kept at `/home/hatch/smoke29/`):
  3 runs, 4 modes each. Melee 3/3, 4 checks each, all
  passing — player anims 390 (scimitar chop) + 388
  (scimitar block), goblin attack 6184 + death 836 on the
  wire. Ranged 3/3, 5 checks each, all passing — player
  anim 426, projectile 10 (bronze arrow), fire sound 2702
  (private synth), start graphic 19 at height 100 (the
  coordinator's new check, proving the populated launch
  tables fire), goblin death 836, ammo slot 499 → 497 per
  shot. Magic 3/3, 8 checks each, all passing — cast anim
  1162 (the staff variant of 711), start graphic 90 at
  height 100, projectile 91, impact graphic 92 at height
  100 delay 56, cast sound 220 + impact sound 221, goblin
  death 836, mind runes paid (100 → 98/99). Death 2/3 in
  the driver + 1/1 clean re-run by the coordinator, 4
  checks each — player anims [422 424 836], "Oh dear, you
  are dead!", respawn at (3089, 3524, 0), HP 99/99. The
  single driver failure was run 1's death leg: alice
  survived at HP 2/99 when the harness's 240s deadline
  hit (a timing boundary in the harness, not a defect —
  no code in this phase touches death timing or damage;
  runs 2, 3, and the re-run all died and respawned
  cleanly). The coordinator closed the one open item the
  workers left: ranged launch graphics are now populated
  (all 193 ammunition kinds carry script-extracted
  start/double-start graphics — 82 with a start, 10 with
  a double — plus the venator/dark-bow/blowpipe weapon
  flags), and fixed two stale "no producer sends them yet"
  comments.
- Live phase-28 smoke tests (throwaway harnesses in
  `/home/hatch/smoke27/` (poison, extended by the
  coordinator with a relogin leg) and `/home/hatch/smoke28/`
  (death) plus `/tmp/smoke28/` (skull timer), driving real
  WebSocket clients against the real server binary + real
  rev-242 cache from temp data roots outside the repo, with
  staged fixtures — two cave-crawler spawns (id 406) + one
  `monsters-complete.json` entry carrying the poisonous flag
  for poison; two goblin spawns (id 3030) + one
  `monsters-complete.json` entry (max_hit 8) + one minimal
  `item-alch.json` entry for death; staged skull timers for
  skulls — all in the temp roots, nothing copied into the
  repo; harnesses + roots kept at `/home/hatch/smoke27/`
  and `/home/hatch/smoke28/`): poison 3 runs stable, 5
  checks each, all passing — a real cave crawler poisoned
  alice ("You have been poisoned!" + orb varp 102 == 30 on
  the wire), the disconnect save carried `poisonDamage` 30
  with the poison-clock snapshot (`counter` 0 — the counter
  is the protection dose, and none was taken — with
  `ticksUntilPulse` 30), and after a relogin the orb varp
  showed again (> 0), proving the affliction resumed live
  from the save. In run 3 alice died mid-run and was
  re-poisoned after respawn (orb 29/30, then 0 at death,
  then 30 again) — an accidental live proof that the death
  reset clears poison. Death 3 runs stable, 17 checks each,
  all passing — "Oh dear, you are dead!" + one jingle
  (opcode 132), ground-item frames at the death tile
  (3094, 3524) carrying bones (526) + the three lost items
  (grimy guam 200, grimy marrentill 201, 1,000 coins), the
  disconnect save at the world spawn (3089, 3524, 0) with
  HP 10/10 and exactly the three kept items (rune scimitar
  1333, ranarr potion (unf) 100, irit potion (unf) 101),
  kept ∪ dropped == the 6 seeded items. Skull timer
  re-run by the coordinator against the integrated tree:
  staged red skull timer 3000 counted down to 2984 over
  ~10s online (16 ticks, icon 1 survived), and a staged
  timer 5 expired to exactly 0 with no underflow. The
  coordinator fixed one integration item the workers left
  open: poison live state now round-trips through the save
  (snapshot writes + entry restore, `PlayerSave.ts:656-660`
  / `:764-771` order), and the death attribute reset now
  clears poison (TS `resetAttributes`). The live PvP-attack
  leg is BLOCKED, honestly: `CanAttackByPolicy` denies PvP
  with no opinion, and the allow comes from the Wilderness
  plugin's `canAttack` (`Wilderness.plugin.js:469`), which
  is NOT ported — no live PvP attack can start at all until
  that content lands; the skull trigger is unit-covered
  instead, and the head-skull icon on the wire was not
  directly observed (it needs player-update frame parsing).
- Live phase-27 smoke tests (throwaway harness in
  `/home/hatch/smoke27/` driving a real WebSocket client
  against the real server binary + real rev-242 cache from
  temp data roots outside the repo, with staged fixtures —
  two goblin spawns (id 3030), one ground-item coins stack,
  one `item-alch.json` entry, one `item-gameplay.json`
  entry — all in the temp roots, nothing copied into the
  repo; harness + roots kept at `/home/hatch/smoke27/`):
  3 runs stable, 9 checks each, all passing. Session 1 (one
  login): a real High Alchemy on a rune scimitar paid 15,360
  coins (16,360 with the telegrab coins), consumed 5 fire +
  1 nature, and the scimitar left the inventory; a real
  Telekinetic Grab returned the staged 1,000 coins and
  consumed 1 law rune (its air rune covered by the
  listener's infinite-air staff set); a real Wind Strike on
  goblin A consumed 1 air + 1 mind and granted XP (Magic
  210,000 → 210,116/210,118 = wind strike + 65 alchemy + 43
  telegrab); the autocast pick (combat interface 593 child
  23, then autocast interface 201 slot 1) persisted as
  `autocastSpellId` 1152 in the logout save. Session 2
  (relogin): a plain Attack click on goblin B fired the
  restored autocast spell — 3–4 Wind Strikes in 10s, air +
  mind consumed one pair per cast (99 → 96/95), Magic XP
  +28/+30, autocast still 1152. No projectile frame is
  asserted: `StartCast` is a deliberate no-op this phase
  (Phase 29 owns the producers), so a cast sends no
  opcode-84 frame; casts are proven by runes + XP in the
  save. The coordinator fixed two integration bugs the
  smoke found: `autocastSpellId` was a preserved save field
  and never written from live state (now owned, per
  `PlayerSave.ts:756`), and the listener resolution needed
  the real client's widget-child/item values (High Alchemy
  child 47 / item 3303, Telekinetic Grab child 30 / item
  3290, Wind Strike child 11 / item 3273 — the cache
  spell-name fallback), not spell ids. The repo holds no
  cache directory: the rev-242 cache was downloaded once
  into the smoke seed root (242 MB, OpenRS2) and symlinked
  per run.
- Live SeekingArrows smoke test (phase 24, throwaway test in
  `cmd/server/` driving real WebSocket clients against the
  real rev-242 cache from a temp data root outside the repo,
  with a goblin spawn (id 3030, adjacent to spawn, wander
  radius 0) and a test-only ranged-data resolver registered
  in the test process — production registers none; 3 runs
  stable, 2 invocations; test + temp root since removed):
  the client parsed NPC_INFO frames with a throwaway
  decoder, sent real NPC-option-2 Attack clicks (the
  goblin's cache actions are `["", "Attack", ...]`), and
  observed hitsplat damages on the wire grouped into goblin
  lives bounded by respawn additions. Seeking-arrow lives
  ran `[3 2]` in all three runs of both invocations: every
  non-final hit landed exactly at the floor of 3, the final
  2 cap-bound at remaining HP (each life summing to the
  goblin's 5 HP). Rune-arrow control lives ran
  `[1 1 1 2]`/`[1 2 2]`/`[1 2 1 1]` (and
  `[1 1 2 1]`/`[1 2 1 1]`/`[1 1 1 1 1]` on the second
  invocation), proving sub-floor hits occur without the
  floor. The killing frame shows full health (death resets
  HP before the flush snapshot), so lives — not the health
  entry — classify killing blows; that timing is a
  phase-16 combat observation, not a phase-24 change.
- Earlier live checks stand: phase 23 verified
  LumbridgeGuide live (a real Talk-to click on the spawned
  guide played the NORMAL fixture line with the
  amulet-status query unanswered — proving the hook
  overrode the loader's default — and the LOST fixture line
  with a temporary probe answerer, 3 runs stable, 2
  invocations); phase 22 verified
  GracefulOutfit + WornWeights live (a full graceful set
  restored +19/tick at −25kg, five pieces +17/tick at
  −21kg, boots of lightness weighed −4kg, and six real
  "Wear" packets moved a character from +15/tick to
  +19/tick mid-session, 3 runs stable); phase 21 verified sailing/
  template regions/sounds live (sound + jingle +
  projectile frames on the wire, boat boarding with
  world-entity scene/info frames and a deck-scene
  rebuild, a teleport snap update, and a templated
  instance rebuild carrying the probe chunk, 3 runs
  stable); phase 20 verified skills/XP
  live (a stub skilling action granted XP through the
  framework over real WebSocket, the gate doubled one gain
  and refused another, the level-up and experience-gained
  hooks fired, the action-interval hook paced the grants,
  and a simulated level-up pop-up paused and resumed the
  session, 6 runs stable); phase 19 verified clans/
  social live (three clients: friend/ignore flows with
  TS-verbatim refusals, the ignore gate, PM delivery
  through the packed-bytes path, all social dispatch
  kinds reaching the hub, and a logout/relogin round-trip
  preserving the friends list, over real WebSocket, 3
  runs stable); phase 18 verified the
  interface runtime live (a login hook opened interface
  500, a widget click dispatched to the hub hook and armed
  an amount prompt, answering the prompt reached the hook,
  a varp set through the store reached the client, and
  walking away closed the interface, over real WebSocket, 3
  runs stable); phase 17 verified shops +
  trading live (a hook-opened shop and a dialogue-opened
  shop both showed stock, a buy deducted coins and a sell
  returned them, a two-player trade completed with the
  offered items transferred, and a decline left both
  inventories unchanged, over real WebSocket, 3 runs
  stable); phase 16 verified NPC drivers +
  combat live (wander, aggression, kill, respawn, death
  hooks) against the real rev-242 cache + the real upstream
  definitions directory read-only (30,827 NPC spawns, 1
  object spawn, 1,952 ground-item spawns, 512 shops, 38
  interface layouts, 0 interactions; nothing copied); phase
  5 saves round-tripped live on all three backends; phase 3
  verified the live OpenRS2 download and boot-time definition
  loading against the real rev-242 cache.

- All unit tests use hand-built fixtures only: no live Jagex
  assets, no network, no cache binaries under this repository.
  The exceptions are the live checks above (cache download +
  real music-areas data in temp roots, all cleaned up). The
  shipped `data/definitions/music-areas.json`
  and `music-areas-classic.json` are verbatim imports from the
  upstream TSPS data (SHA-256 verified identical), generated
  by `scripts/import-music-areas.mjs` — never hand-edited.
  The same applies to `data/definitions/item-alch.json`
  (16,750 entries) and `data/definitions/item-gameplay.json`
  (27,407 entries), imported verbatim 2026-11-17 on Tyler's
  approval (SHA-256 verified identical to upstream; a temporary
  load test against the real rev-242 cache proved rune scimitar
  high-alch 15360 and staff of air interface STAFF resolve,
  then the test was deleted) — without them a repo-root run
  refuses all alchemy and never recognises a staff. The same
  applies to `data/definitions/npc-combat-sounds.json`
  (460 NPC entries), imported verbatim 2026-11-19 on Tyler's
  approval (SHA-256 verified identical; a temporary load test
  proved NPC 2 death 274 / hit 275 resolve, then the test was
  deleted) — the definition Store loads it, but the game-level
  seam that would let DeathSoundFor use the captured fallback
  is still NOT STARTED. The same applies to
  `data/definitions/fletching.json` (170 recipes), imported
  verbatim 2026-11-20 on Tyler's approval (SHA-256 verified
  identical, `c9f64bea...`; valid JSON with 170 recipes under
  `recipes` plus `tools`/`alternatives`/`menus`/`groups`/
  `diaryTasks`) — Phase 34 built its Go loader
  (load-proven: 265 distinct names, 278 resolved). The same
  applies to `data/definitions/cooking.json` (122 cookables,
  47 recipes, 2 wines, 3 doughs, churn), imported verbatim
  2026-11-20 on Tyler's approval (SHA-256 verified identical,
  `5760fe60...`) — Phase 36 built its Go loader
  (`internal/content/cooking/tables.go`, `Load` /
  `LoadFromCache` via the definition Store), load-proven
  against the real rev-242 cache by a temporary test, then
  the test was deleted: 122 cookables, 47 recipe rows (40
  distinct products), 2 wines, 4 dough products, churn
  inputs 4 / products 7, 369 item names resolved with zero
  missing gamevals; the loader's knife fallbacks
  (KNIFE_2..5) and the four `ItemIds` constants
  (POISON_KARAMBWAN 3146, COOKING_GAUNTLETS 775, SACRED_EEL
  13339, ZULRAHS_SCALES 12934) are transcriptions from
  `ItemIdentifiers.ts`, not gamevals — the cache has no such
  gamevals (probe 2026-11-21).
  (`internal/content/fletching/tables.go`, `LoadFletching`
  via the definition Store), load-proven against the real
  rev-242 cache by a temporary test, then the test was
  deleted: 170 recipes, 13 groups, 8 menus, 4 diary tasks,
  265 distinct item names, 278 resolved ids (102 via
  lowercase gameval, 176 via the fallback table — 3 of
  those pin gameval mis-resolutions: opal/pearl/barbed
  bolts), 68 sequence names + 3 sounds + 3 varbits all
  resolving. The same applies to
  `data/definitions/npc-spawns.json` (30,828 entries),
  `npc-combat-defs.json` (963 NPC entries + 179 refs rows +
  humanoid defaults), `npc-animations.json` (3,383 id →
  sequence-array entries) and `shops.json` (487 shops,
  5,471 originalStock lines), imported verbatim 2026-11-21
  on Tyler's approval — npc-spawns.json on his "Add npc
  spawns" request, the other three on his "Also add
  npc-combat-defs npc-animations and shops" — SHA-256
  verified identical to upstream (`aa6e04af...` spawns,
  `429e4b06...` combat-defs, `be12ec7d...` animations,
  `60865b1f...` shops); `npc-animations.LICENSE` (BSD
  2-Clause, Adam/sigterm + Null, `5dac153c...`) copied
  alongside so the attribution travels with the data. No
  loader work was needed — all four loaders already
  existed (spawns, `loadNpcDefinitions`, `loadShops`); the
  repo had held `{}` starters for the three animation/shop
  files and no spawn file at all. Load-proven against the
  real rev-242 cache by a temporary test, then the test was
  deleted: spawns accepted 30,827 (candidates 30,828,
  invalid 1 — Elena, see §22, unsupported 0, failures 0);
  combat-defs spot-resolve Rat 2854 attack 2705 / block
  2706 / death 2707, Goblin 3036 6184/6183/6182, Chicken
  1174 5387/5388/5389, Imp 5007 169/170/172, Man 3108
  422/425/836; inferred-from-animations Guard 3254
  386/388/836, Dark wizard 512 711/425/836; Forester
  12119 (in neither file) the TS DEFAULT shape 422/-1/836;
  shops 487 with 5,471 stock lines, shop 0 "General Store"
  stock exactly 590/1351/1265/946/2347/1755 × 2,000,000,000.
  Live-verified in smoke39 (see §22 for the legs). The same
  applies to `data/definitions/smithing.json` (furnace
  recipes + experience, item keys are ItemIdentifiers
  names) and `data/definitions/smithing-anvil-layout.json`
  (anvil product slots, generated by `yarn dump:smithing`),
  imported verbatim 2026-11-21 on Tyler's approval
  (widget tap "Import both Smithing files", SHA-256
  verified identical to upstream, `0ce29227...` smithing,
  `ab2b2222...` anvil-layout) — the Go loader landed in
  Phase 43 (`internal/content/smithing/tables.go`, wired by
  `cmd/server/smithingwiring.go`): load-proven against the
  real rev-242 cache, 14 smelting / 6 cannonballs / 2
  blurite / 6 spears / 188 anvil products; enums 844
  (amount) / 845 (bars) / 846 (level) / 1101 (slotIndex)
  all read from the cache; 5 fallback constants for names
  with no (correct) gameval, incl. STEEL_CANNONBALL → 2
  (ItemIdentifiers.ts:5, cache item 2 "Steel cannonball").
  The same applies to `data/definitions/crafting.json`
  (crafting recipes — levels, XP, materials, menus,
  timings, messages; ItemIdentifiers names), imported
  verbatim 2026-11-21 on Tyler's approval (widget tap
  "Import the Crafting file", SHA-256 verified identical
  to upstream, `bdeeb5b3...`) — the Go loader landed in
  Phase 44 (`internal/content/crafting/tables.go`, wired by
  `cmd/server/craftingwiring.go`): load-proven against the
  real rev-242 cache, all 271 JSON names resolve (112 via
  lowercase gameval + 159 via a fallback table transcribed
  from `ItemIdentifiers.ts`, each display-name-verified);
  enums 4318 (33 entries) / 4319 (20 entries); varbits
  13892 / 13893 / 3207; 12 sequences. The file stays
  verbatim; mismatches are resolved in Go code, never by
  editing the JSON (zenyte gem-cut XP is 50 in the file,
  OSRS says 200 — ported as-is). The same applies to
  `data/definitions/npc-dialogues.json` (NPC dialogue
  transcripts — speaker-keyed step trees), imported verbatim
  2026-11-21 on Tyler's approval (widget tap "Import the
  NPC dialogues file", SHA-256 verified identical to
  upstream, `f50b9906...`, 45,911,508 bytes, 3,374 speaker
  records) — the Go loader already existed from Phase 14
  (`internal/definition/dialogue.go`, `LoadDialogueData`):
  load-proven by test, 3,374 records. The companion
  `npc-dialogue-index.json` (NPC id → transcript pages)
  was imported verbatim 2026-11-22 on Tyler's approval
  (widget tap "Import the dialogue index file", SHA-256
  verified identical to upstream, `0e66e4c4...`,
  4,782,584 bytes, 7,438 NPC ids / 12,450 page entries) —
  load-proven by test (`TestDialogueFilesValid` asserts
  3,374 records and 7,438 index ids; id 306 resolves to
  "Lumbridge Guide"), so the id-index path now works with
  the real data and no code change. The placeholder test
  that asserted the files were empty starters
  (`TestDialogueStarterFilesValid`) was replaced by
  `TestDialogueFilesValid`, which asserts the imported
  catalogue loads with the expected counts. Both files
  stay verbatim; the Talk-to bindings landed in
  phase 47 (`Predecessors` filled, id-index path proven with
  fixtures + live-verified with a smoke-root overlay,
  name/alias fallback live-verified on 6 Lumbridge NPCs —
  see the phase-47 paragraph; gap 30(a) is now closed by
  the index import). The same applies to
  `data/definitions/bank-space.json` (bank capacity curve +
  buy-slots dialogue — capacity, slotsPerBlock, blockCosts,
  banker menu, dialogue), imported verbatim 2026-11-21 on
  Tyler's approval (typed "Import bank-space.json too",
  SHA-256 verified identical to upstream, `614910df...`,
  3,353 bytes) — no Go loader exists yet; the file is data
  for the Bank follow-up (gap 28: real capacity instead of
  the flat 1410). The file stays verbatim.

## Module inventory

| Priority | Module (upstream source) | Go location | Status |
|---|---|---|---|
| P0 | Scaffold: go.mod, LICENSE, NOTICE | `go.mod`, `go.sum`, `LICENSE`, `NOTICE` | DONE |
| P0 | Config: `WorldDefinition`, `WorldPluginConfig`, `GameConstants` (world.json, zones, env, constants) | `internal/config` | DONE |
| P0 | Cache download/validate: `CachePipeline`, `scripts/ensure-cache.ts` (OpenRS2 fetch, lock, validation) | `internal/cache` (`EnsureCache`, `ValidateCacheDir`) | DONE (live download verified 2026-11-14 — see notes; entry ships 0 XTEA keys) |
| P0 | Cache codec: `FileStore`, `Sector*`, `Container`, `ReferenceTable`, `Archive*`, `ByteBuffer`, `Xtea`, `Crc32`, compression | `internal/cache` | DONE (see notes) |
| P0 | Definition decoders: `Loc/Npc/Obj/Seq/SpotAnim/VarBit/Idk/Bas/DbRow` loaders + `CacheDefinitions`, `CacheMaps`, `Gamevals` | `internal/cache` (+ boot wiring in `cmd/server`) | DONE (decoders + facade + maps + gamevals + custom-definition/item overlays; loaded at boot and verified against the real rev-242 cache) |
| P0 | Framing: `ClientProtocol` Reader + decode/encode + opcode/length tables + `BitWriter` | `internal/protocol` | DONE (framing/tables/Reader/BitWriter; sync encoders done — see sync row) |
| P0 | Transport: `BinaryChannel` (WS), `NetworkBuilder` HTTP+WS + `ClientConnection` | `internal/session` | PARTIAL (WS + lifecycle done; WebRTC/TCP/browser-host/HTTP routes not started) |
| P0 | Login/session: login + enterWorld + bootstrap, `LoginTokens`, `PlayerSession` queue/flush, `Misc` names, `PasswordUtil` | `internal/session`, `internal/persist` | PARTIAL (login + enterWorld + bootstrap + per-tick flushClient done, including the music, ground-item, NPC-effect, object, and world-entity blocks and the templated-instance rebuild decision; plugin-owned pieces of those blocks are gaps — see notes) |
| P0 | Tick: `GameEngine`, `World.process` skeleton, `TaskManager`/`Task` | `internal/game` | DONE (skeleton + hooks; phase bodies per inventory below) |
| P0 | Startup wiring: `Server.main` order, `GameBuilder` | `cmd/server` | PARTIAL (boot + serve + shutdown + bootstrap/bridge/logout/flush-source wiring + definition loading + save wiring + JSON definition loading + overlays + spawns + plugin hub loading and lifecycle emits + chat/command/examine wiring (delivery, examine source, command registry, mute + social-packet seams) + object wiring (registry seams, sync source + delta feed, listener + hub adapters, shutdown `removePluginObjects`) + timer/area wiring (AreaManager + Wilderness install, `registerArea` adapter, isolating `callArea` caller, area music source, Wilderness drop seam) + interface wiring (session mount tracking, layout open dispatch, interface-action/prompt/close listener install, varbit resolver, audio-settings replay) + social wiring (relations world/shown-name seams, social-packet hub-emit install, long-username + relations entry load, relations snapshot fields, logout presence-offline call) + skills wiring (game skills seam from the hub, engine TaskManager handle on the hub, world XP rate from world.json, exp-drop hook install at entry) + sailing/instancing/sound wiring (world-scoped boat manager + Sailing runtime, world-entity listener deps, actor-aware collision closures, steering inside the movement request, login/logout/disconnect Sailing calls, region-replacement manager + wrapped region source + per-session replacement sender, instancing install, sound player source) done; no engine systems for content beyond the lifecycle, chat, command, object, zone/area, interface, social, skills, and sailing/instancing hooks) |
| P1 | Entities core: `Entity`, `Mobile`, `MobileList`, `Player`, `NPC`, `Location`, `UpdateFlag` | `internal/game` | PARTIAL (core fields + process skeleton + movement queue + local lists + view distance + static spawn application + live containers/skills/appearance + player attributes (lazy map on `Mobile`, `Get/Set/HasAttribute`, mutex-guarded) + forced chat + chat icons + the command registry/dispatch core + the object registry (`GameObject`/`MapObjects`/`ObjectManager`, region-load population, JSON-spawn registration) + timers (`TimerRepository`/`TimerKey`, session-only, tick-phase placement) + gameplay areas (`Area`/`AreaManager`/`Boundary`, membership + enter/exit evaluation, multi-icon follow) + `Wilderness` helpers + NPC drivers (movement coordinator, aggression/tolerance, following/facing, respawn) + combat state/targeting on `Mobile` (see the combat-core row) + shops/trading state (`ShopManager`, `Trading`, `Duelling`, walk-to-entity — see the shop/trading rows) + interface state (interface id + close gate, entered amount/syntax actions — see the interface-runtime row) + relations state (`PlayerRelations`: friend/ignore lists, ranks, chat modes, presence/PM gates — see the clans/social row) + sailing state (`SailingState`, owned save state) + private-area membership (`Mobile.PrivateArea`, clip stores, destroy-on-empty — see the sailing/instancing notes); no content systems) |
| P1 | Movement/collision: `MovementQueue`, `PathFinder`, `RsmodRouteFinding`, `RegionManager` | `internal/game` + `cmd/server` (regions adapter) | DONE (queue + pathfinder + regions + wiring + run-energy drain/restore + the `EquipmentEffects` run-energy modifier registry (phase 22) + destination-flag encoder/sync + run-toggle listener + walk-to/arrival machinery + FREEZE/STUN/ANIMATION_STALL mobility gates + NPC drivers (wander/retreat/follow) + lazy RouteFinder allocation (phase 16 OOM fix) + actor-aware area-clip threading + boat-deck projected-NPC routing + helm steering inside the movement request (phase 21), live-verified; mobility gates beyond `blockMovement`/freeze/stun/stall are documented gaps — see notes) |
| P1 | Containers/appearance/skills: `ItemContainer`/`Inventory`/`Equipment`/`Bank`, `Appearance`, `SkillManager` | `internal/game` (systems), `internal/session` (skill/appearance senders), `cmd/server` (adapters) | DONE (container core + Inventory/Equipment/Bank + live appearance + full SkillManager + live carried weight with the `equipment:weights` emit site (phase 22), save-integrated and live-verified; XP gate + world rate + level-up/experience-gained emits + `skills:*` custom events + skill slot + `setLevel` guards + skill metadata done since phase 20 (see notes); grounded refusal/overflow text wired through `sendMessage` since phase 12, ungroundable text sites stay silent gaps, SkillLevelUp feedback content, CreationMenu, bank interface flows (plugin content unlocked by the phase 18 runtime, not ported), and the equipment/NPC-combat sound picker call sites (the sound system exists since phase 21; the pickers have no call sites yet) are gaps — see notes) |
| P1 | Sync/visibility: `encodePlayerSync`, `encodeNpcSync`, `encodeInitialPlayerSync`, rebuild variants, `PacketSender` encode paths, `PlayerSession.flushClient`, visibility/update buckets | `internal/protocol` (encoders), `internal/session` (FlushTick), `internal/game` (buckets/local lists), `cmd/server` (flush source) | PARTIAL (encoders + flushClient + buckets + local lists + scene/replay state done and live-verified, including the music, ground-item, and NPC-effect blocks and forced-chat view population; chat-message encoder done (phase 12); loc encoders + per-session object sync done (phase 13: scene snapshots + per-tick deltas, live-verified; merge/animation encoders exist with no producers); multi-icon send via varbit 4605 done (phase 15); combat flush mapping done (phase 16: hitsplat + health-bar snapshots, interaction indices, NPC face tiles, live-verified via update-block frames); shop/trade encoders done (phase 17: shop open/close, trade request/open/update/close, live-verified); interface open/close + run-client-script encoders wired through the interface runtime (phase 18, live-verified); friends-chat-snapshot + clan encoders exist with no producers (phase 19: content sends them); sound/jingle/projectile/camera/world-entity/graphic encoders + senders done (phase 21, live-verified for sound/jingle/projectile/world-entity; camera senders stateless, no state restore); region-replacement framing done (phase 21: manager-built payloads, protocol framing at the sink)) |
| P1 | Music: area tracking + song sending (`Music.ts`, `PlayerSession` music block) | `internal/music` (areas/lengths), `internal/session` (state machine + flush block), `internal/protocol` (play-song encoder), `cmd/server` (data wiring) | DONE (area tracking, mode/varp behavior, keep-track rule, play-song encoder, DbTable 44 lengths verified live; area `getMusicTrack` override wired (phase 15); jingle sending + the templated-instance source tile wired (phase 21, jingles live-verified); shuffle/unlock plugin events, `noteSongSent` NOT STARTED — see notes) |
| P1 | Ground items: `ItemOnGroundManager` + `ItemOnGround` + ground-item sync | `internal/game` (manager), `internal/session` (per-session sync), `internal/protocol` (encoders), `cmd/server` (wiring) | DONE (lifecycle: owner reveal after 100 ticks, despawn after 300, respawn timers, stack merging; region-change snapshots + deltas; static spawns applied at boot; pickup/drop flows implemented and live-verified — see notes) |
| P1 | Persistence: `PlayerPersistence`, `PlayerSave`, `Accounts`, `DisplayNames`, `PlayerPunishment` | `internal/persist` | PARTIAL (shape + JSON/memory/SQLite stores + apply/from-player merge + entry/disconnect/autosave/shutdown wiring done, with containers/skills/appearance/banks owned since phase 9, attributes owned since phase 11 (live persistent-key/defaults registry, TS-order entry application, from-scratch snapshot rebuild), and `specPercentage` owned since phase 16, and friends/ignores/friend-ranks/friends-chat channel state owned since phase 19 (`fightType` owned since phase 30, `autocastSpellId` owned since phase 27), and sailing state owned since phase 21 (entry normalizes + loads, snapshots rebuild from live state, nil-means-preserve); nothing interface/varp/chat-mode persists (verified in phase 18: `PlayerSave` has no varp/varc/interface/prompt fields — varps, interface id, and prompt actions are session-only; verified in phase 19: no chat-mode/private-message-id fields either — modes are session-only, persisting in TS only through the FriendsList plugin's `chat.filters` attribute); `requestSave` coalescing, offline admin ops, snapshot list/restore, legacy JSON import, pid-file guard NOT STARTED) |
| P1 | Definitions JSON loaders + `Item/Npc/Object/ShopDefinition`, `WorldConfigStore` | `internal/definition` | DONE (all 8 core loaders + wrappers + WorldConfigStore, TS-faithful required/optional file behavior; dialogue data loading DONE (phase 14: `npc-dialogues.json`, `npc-dialogue-index.json`, `event-dialogues.json`, validated read-only against the real dir; `dialogue-types.json` has no loader — grounded gap, pet content only — and retired-NPC successors are filled since phase 47 from the 12 mappings transcribed from upstream `plugins/npcs/data/retired-npcs.json` into `internal/definition/dialogue.go`, with `ParseRetiredNPCSuccessors` kept as the tested file-shape parser); ShopManager init DONE (phase 17); interface-layout open dispatch DONE (phase 18: `OpenLayout`, all 7 surfaces, TS errors, validated read-only against the real dir — all 38 layouts open); Sailing init DONE (phase 21: types/docks registries, `initialize()` idempotence); NpcAnimationScanner DONE (phase 29: seq decoder + stall + boot preload — see notes) |
| P1 | Packet listeners: `net/packet/impl/*` (18 files) + turn-packet bridge (connection -> player turn queue) | `internal/listeners`, `internal/session` (bridge), `cmd/server` (dispatch), `internal/protocol` (decoders) | PARTIAL (bridge + WALK/MOVE_GAMECLICK decode/dispatch + movement execution + 11 listeners implemented (equip, drop, switch-slot, item actions, pickup, chat, command, object action, item-on-object paths of UseItem, NPC option incl. Talk-to dialogue dispatch + the combat attack option, interface-action dispatch incl. the shop widget branch) + 1 partial (PlayerOption: attack option 1 + trade option 2 implemented, options 3-8 decode-drop) + the dispatch-inline `varp_transmit` run toggle + the dispatch-inline examine opcodes (9/85) and inventory/ground/worn examine routes + the dispatch-inline dialogue_continue resume (prompt check before manager) + the dispatch-inline entered-amount/syntax prompt answers + the dispatch-inline interface-close case + the dispatch-inline social-packet cases (phase 19: opcodes 181/196/197/198/199 + the CHAT clan/friends-chat kinds, decode + hub emit, no core default action — exactly as TS dispatches them); all other listeners decoded and explicitly dropped — see per-listener table) |
| P2 | Combat core: `game/content/combat/*` | `internal/game` (combat/*, drivers, prayer, specials), `internal/session` (hits snapshots), `internal/listeners` (attack options), `internal/plugins` (combat families + provider registry), `cmd/server` (wiring) | DONE (phase 16, live-verified: NPC drivers + attack cycles + melee/ranged/magic methods + exact damage formulas + hit queue/hitsplat sync + death/respawn + prayer state/drain + special-energy restore + combat XP + combat-method providers + death/hit hook families; session-only except owned `specPercentage`; no drops in core (content's job), no animations, no equipment effects/poison/skulls, spell system NOT STARTED — see notes) + phase 26 first finish-combat slice, live-verified: ranged weapon/ammunition data ported (193 kinds / 253 ids, 102 weapons / 229 ids, resolver registered in production — Seeking Arrows fires in production), combat styles registry + weapon interfaces + BonusManager + varp 43/172/varbit 357 (login + death assign), onCanAttack gate firable, spec-orb varps 300/301 on restore, ranged projectile producers, projectile-flight divergence resolved, dead NPCs now leave the world at the remove point (regression-tested) + phase 27 second finish-combat slice, live-verified: the 36-spell standard book + MagicOnNpc/Player/Item listeners + autocast (58-slot map, varp 664, `autocastSpellId` owned save state) + onSpellDisabled/onSpellRuneBypass firable (48/108) + phase 28 third slice, live-verified: poison/venom (PoisonClock + effect, 258-entry table, orb varp 102, save round-trip) + skulls (WHITE/RED icons, timer, Protect Item interaction) + player-death loss/teleport (kept-items rules, bones 526, respawn at 3089,3524,0) + five death hub families firable (51/108) + phase 29 fourth and last slice, live-verified: NpcAnimationScanner ported + attack/block/death animations + spot animations wired into the combat core and spell casting (`StartCast` live; melee projectiles verified absent in TS, none invented) + ranged launch graphics populated (82 kinds with a start graphic, 10 with a double; venator 2289, dark bow double, blowpipes suppress) + sound pickers at the call sites + `player:dying` custom event (not a hook family — hub counts unchanged at 51/108, 29/95, 12/191). Combat is finished as a planned engine slice; residual gaps — see notes) |
| P2 | Dialogue framework + data loading + transcript playback + MultiChatboxPrompt | `internal/game` (manager/entries/playback/prompts), `internal/definition` (loaders), `internal/protocol` (chatbox encoders), `internal/session` (sender), `cmd/server` (wiring) | DONE (phase 14, live-verified; session-only state, no save fields; shop steps DONE in phase 17 via the ShopManager seams, menus presenter is the prompt registry — see notes) |
| P2 | Timers + gameplay areas/zones: `TimerRepository`/`TimerKey`, `Area`/`AreaManager`/`Boundary`, `Wilderness`, zone hooks | `internal/game` (timers/areas/wilderness), `internal/config` (zone boundaries), `internal/protocol` (multi-icon), `internal/session` (music override), `internal/plugins` (zone families + `registerArea`), `cmd/server` (wiring) | DONE (phase 15, live-verified; session-only state, no save fields, no data files — areas/zones are code-registered; `PrivateArea`/`TemplatedInstanceArea` instancing + the `getAreaManager` query surface DONE in phase 21 (see the sailing/instancing notes); `syncWildernessStateForMovedPlayer` is a gap — see notes) |
| P2 | Skill frameworks, `Trading`, `PrayerHandler` | `internal/game` (prayer, trading) | PARTIAL (combat-facing prayer surface DONE since phase 16: all 30 prayers, conflict groups, protection-prayer mapping in the damage pipeline, drain state/resistance; the interface layer is DONE since phase 52 (group 541 tab clicks → `CanUsePrayer` level gates, varbit glow, activation sounds, `prayer:activated` — see the phase-52 paragraph); `Trading` DONE since phase 17 (requests, offer/confirm stages, transfer, gates, live-verified) + `Duelling` state + the duel-order shuffle exception (Duel Arena gameplay NOT STARTED); skill frameworks NOT STARTED) |
| P2 | Shop system: `ShopManager`, shop stock/pricing/currencies | `internal/game` (shop_*), `internal/protocol` (shop encoders), `internal/session` (sender), `cmd/server` (shop wiring) | DONE (phase 17, live-verified: definitions in TS load order with the `onCanStockItem` veto, stock/restock, rated + legacy pricing, currencies incl. content-registered ones, access rules, NPC Trade dispatch + dialogue shop steps, widget buy/sell with TS-exact refusal text, close behavior; runtime-only stock, no save fields beyond `shop:points`/`shop:quantity-mode` attributes — see notes; Grand Exchange marketplace NOT STARTED, plugin content) |
| P2 | Collision extras: `MapRegionReplacementManager`, template regions, sailing | `internal/game` (private areas, template instances, replacements, sailing, boats), `internal/session` (flush rebuild decision + replacement sender), `internal/plugins` (instancing/sailing members), `cmd/server` (wiring) | DONE (phase 21, live-verified: private areas + templated instances + template-region decoding + region replacements + sailing engine + boat sync; the sailing SKILL and Construction POH content are NOT STARTED — plugin content; residual gaps: `viewedArea` object sync, the `sceneTile` root-location term, deck-object lookup, camera state, destroy-hook splicing — see notes) |
| P2 | HTTP extras: `ContentApi`, `GatewayTarget`, `/regions` routes | `internal/session` (`gateway.go`), `cmd/server` (wiring) | PARTIAL (phase 37: `GatewayTarget` DONE — `GET /gateway/jav_config.ws` byte-exact vs TS (30 lines, `param=25` = cache revision, host from `PUBLIC_HOST` or 127.0.0.1, warn-once on invalid host) + `GET /gateway/worldlist.ws` one-world binary (members flag from the world definition, type flags 0 / activity `tsps` — the Go world definition carries no world-type source, which is the TS default), both live-verified against the real rev-242 cache incl. members/non-members and `PUBLIC_HOST`; `ContentApi` (`/api/*`) and the `/regions` routes still NOT STARTED — handler 404s them) |
| P2 | Interface runtime: `Player` interface id, `PacketSender` interface mounts, `InterfaceLayoutRegistry`, `InterfaceActionClickOpcode`, entered-amount/syntax prompts, the live varp/varbit store | `internal/game` (interface id + close gate, entered actions), `internal/session` (mount tracking + sender surface, varp store), `internal/definition` (layout open dispatch), `internal/listeners` (action dispatch, prompt answers, close case), `internal/plugins` (interface families), `cmd/server` (wiring) | DONE (phase 18, live-verified: interface open/close/layering + close-on-movement/logout/death + layout open dispatch on all 7 surfaces + action dispatch to hub hooks with prompt-first order + entered-amount/syntax prompts + varp/varbit store with change detection, varbit packing, and replay; session-only, nothing persists; `VarManager` transform plumbing, `registerCustomInterface`, bank interface flows, and the per-player vars seam are gaps — see notes) |
| P2 | Clans/social: `PlayerRelations`, social-packet dispatch, friends-chat-snapshot + clan encoders | `internal/game` (relations, names, chat gate), `internal/protocol` (social decoders/encoders), `internal/session` (social senders), `internal/listeners` (social dispatch), `internal/persist` (relations ownership), `internal/plugins` (social-packet variants), `cmd/server` (wiring) | DONE (phase 19, live-verified: whole `PlayerRelations` port + live chat gate + all 8 social-packet kinds emitted to the hub + snapshot/clan encoders + relations owned save state + logout presence-offline; friends-chat channels + the clan system are plugin content (FriendsList/Clans, NOT ported — the engine unlocks them); the legacy friend/ignore presence sends are no-ops, exactly as in TS (`PlayerSession.write` is a no-op upstream) — live presence comes from the snapshot, which content sends; chat modes session-only — see notes) |
| P3 | Plugin hub: `PluginManager`, `PluginTypes` | `internal/plugins` + `cmd/server` (`pluginwiring.go`) | DONE (compile-time registry, dependency-ordered loading, config-declaration validation, world.json switches, members-gating, lifecycle + custom-event + command/social-packet + object-interaction + dialogue + zone + combat + shop/trade + interface + skills + world-entity-interaction hooks with per-hook error isolation, gate contracts, scoped core surface, login extensions; the social-packet family fires all 8 kinds since phase 19 (same family, not a new one — the count is unchanged); onCanAttack became firable in phase 26; onSpellDisabled + onSpellRuneBypass became firable in phase 27; onShouldDropItemsOnDeath + onShouldKeepItemOnDeath + onPlayerDefeated + onPlayerDeathItemDrop + onPlayerDeathDrops became firable in phase 28 (51 of 108); the onItemAction family became firable in phase 32 (onItemAction/onItemActionNamed/onItemFirstAction/onCanUseItem, 54 of 108); the onNpcClick family became firable in phase 33 (onNpcClick, with the NPC remains-delay + transform seams in the death flow) and the onItemOnItem family became firable in phase 33 (onItemOnItem/onItemOnItemNamed, riding INVENTORY_USE_ON kind 4 — there is no separate item-on-item opcode), and the onNpcInteraction family became firable in phase 35 (onNpcInteraction, name hooks after the onNpcClick bindings — TS order, `NPCOptionPacketListener.ts:122/:132` — with the `DefinitionName`/`Action`/`Actions` fields on the hub event; `OnNpcsInteraction`/`OnBeforeNpcInteraction`/`OnNpcRoute` stay table-only), and the onAnyNpcInteraction family became firable in phase 41 (onAnyNpcInteraction, the generic list last after the name hooks — TS order, `PluginManager.ts:1246-1263` — with `Hub.AddNpcClickHook`/`Hub.AddAnyNpcInteractionHook` engine installs that bypass the load seal so Shopkeepers bindings can be installed post-Load; `OnNpcsInteraction`/`OnBeforeNpcInteraction`/`OnNpcRoute` stay table-only), and the onSpellOnItem family became firable in phase 43 (onSpellOnItem, fired from castSpellOnItem in the MagicOnItem listener through the listeners' `SpellHooks.EmitSpellOnItem` seam wired in spellwiring.go; Superheat Item is its first consumer), 59 of 108; the onButtonClick + onButton families became firable in phase 46 (fired by Hub.EmitButtonClick from the widget-action fallthrough's simple-click fallback; the Bank content is the first consumer), and the onSpellCast + onSpellOnObject families became firable in phase 45 (fired through the listeners' SpellHooks seams — wired in the paused Magic work, live-verified in the phase-45 resume via smoke45 leg (a)), 63 of 108; the onGroundItemPickup + onGroundItemClick families became firable in phase 52 (run-all pickup emit from the pickup listener + short-circuit click emit from the second-ground-item route; the Prayer content is the first consumer), 66 of 108; 42 of 108 hook families have no registration method yet — documented in the unfired-family table with the missing system named — and 29 of 95 non-hook members are ported, and 12 of 191 Core members — see notes; hub-count correction in phase 31: earlier versions of this document said 53/108, counting registration *methods* as *families* — Go has 63 `Api.On*` methods but four are named overloads of already-counted families (`OnObjectInteractionNamed`, `OnItemOnObjectNamed`, `OnItemActionNamed`, `OnItemOnItemNamed`), so 66 distinct families are firable (70 methods) and 42 are table-only; `hooks.go`'s header says sixty-six (updated in phase 53 by Worker E; the phase-35 plan's "5 named overloads" was wrong — recount: exactly 4 `*Named` methods). The +4 since phase 43 split two and two: Bank (phase 46) made `onButtonClick` + `onButton` firable (fired by Hub.EmitButtonClick from the widget-action fallthrough's simple-click fallback), and Magic (phase 45) made `onSpellCast` + `onSpellOnObject` firable (wired through the listeners' SpellHooks seams — the emit sites were missing until the phase-45 integration fixed them live; see the phase-45 paragraph); the +2 since phase 46 is Prayer (phase 52): `onGroundItemPickup` + `onGroundItemClick` (see the phase-52 paragraph); the +1 since phase 52 is `onItemOnGroundItem` (Worker E, phase-53 engine work: fired by the inventory-use-on listener's ground-kind route through the cmd/server adapter; Firemaking is its first consumer — see the phase-53 paragraph) |
| P3 | All `plugins/` content (2,907 JS files, 789,355 lines) | Go packages under `internal/content/` | PARTIAL (75 of 577 entries ported: DateMinutes (phase 10), GracefulOutfit + WornWeights (phase 22), LumbridgeGuide (phase 23), SeekingArrows (phase 24), Woodcutting (phases 32–33 + 66 — core loop + all sub-units + the Guild by transcription: gates, cave, vine, roots, +7 in-guild boost live), Fletching (phase 34 — full skill: Shared loop, Recipes, Spool, Diaries, CreationMenu seam, all live-verified), Fishing (phase 35 — core loop + 8 of 10 sub-units, MinnowPlatform / Gita exchange / Guild door deferred, live-verified in 4 modes), Cooking (phase 36 — full skill: Cookers, Recipes, Wine, Churn, SacredEel, LeapingFish, Gnome, live-verified on fire/range/wine legs), AdminCommands (phase 38 — `::item` only, the first registered command, live-verified: admin spawn + denial path), WildernessDitch (phase 40 — `Cross` on object 23271 with the ForceMovement glide + click delay, live-verified: south/north/turn crossings + the wall leg), Shopkeepers (phase 41 — `shops.json` npcInteractions bindings via onAnyNpcInteraction + 19 item / 13 point currencies, live-verified: shop-open/buy/sell/shared/tokkul legs, 32 checks), Mining (phase 42 — full skill: core loop + all 8 sub-units, live-verified: copper/tin, depletion, full-inventory, walk-away legs, 18 checks), Smithing (phase 43 — full skill: smelting + anvil + cannonballs + godswords + dragon shields + spears + Superheat, new onSpellOnItem seam, live-verified: smelt/smith/menu/walkaway/ore-on-furnace/bar-on-anvil/full legs, 38 checks), Crafting (phase 44 — full skill: core loop + all 12 sub-units, `crafting:spun` producer for Fletching's spool, live-verified: jewellery/spinning/cutting/leather/pottery/walkaway/fall-through legs, 68 of 71 checks — the 3 failures are a corrected leg premise, see the phase-44 paragraph), Bank (phase 46 — player-facing banking: open at booths + bankers, deposit/withdraw, bank interface, placeholders, tabs, search, new onButtonClick/onButton hub families; live-verified: open-booth/deposit/withdraw/persist/full/close/open-banker legs, 44 of 44 checks — see the phase-46 paragraph), Magic (phase 45 — standard-book effects: StandardBindings + StandardCurses + Freezes + TeleBlock + ElementalStaves, EnchantJewellery (7 spells, 7-tick repeat), Ancient combat spells in the engine (16 spells, not a content entry); new onSpellCast/onSpellOnObject hub families, live-verified; live-verified: hub-proof/bind/Ice Rush/Ancient combat/Enchant/autocast/failure legs — see the phase-45 paragraph), NpcDialogues (phase 47 — Talk-to bindings: `Predecessors` filled from the transcribed retired-NPC table (12 mappings), id-index resolution proven with fixtures + live-verified with a smoke-root overlay, name/alias fallback live-verified on 6 Lumbridge NPCs; the real `npc-dialogue-index.json` was imported 2026-11-22 on Tyler's approval (7,438 NPC ids / 12,450 page entries), so the id-index path now runs on real data — see gap 30; live-verified: guide/hans/banker/duke/aereck/man/shopkeeper-index legs, 7 of 8 — the 8th is a corrected leg premise, see the phase-47 paragraph), Doors (phase 48 — door mechanism: startup cache-scan catalog (556 closed→open pairs) + toggle engine (single/double/wooden-gate/composite/self-opening/in-place/own-tile) + pass-through gates + `crossingFor`, 500-tick auto-close, `door:toggle`/`door:open`/`door:state` events with no consumers yet; live-verified: single/double/wooden-gate/kitchen legs, all four PASS — see the phase-48 paragraph; one live-found wiring bug fixed in-phase, one first-tick LOC_DEL defect carried forward — see gap 31), Ladders (phase 49 — climb mechanism: ClimbLinks destination resolution (declared links + other-end search + inert-segment chains + underground ±6400 + landing tiles + `toEnd` chaining) + climb task (anim 828/827, 1-cycle delay, movement block) + 38-name plugin registrations + ambiguous-Climb prompt + gangplank Cross + `ladders:climb` / `ladders:climbUp` / `ladders:climbDown` events, boot-wired in `cmd/server`; live-verified: stairs-up/down, top-floor, trapdoor-down/up, tower-down/up, prompt, gangplank, no-end legs, 10 of 10 PASS — see the phase-49 paragraph; area/quest emitters + claimants NOT STARTED — see gap 32), NpcDrops (phase 50 — drop-table system: loader for the three imported files (1,106 tables, 3,193 NPCs, 14,737 entries + 1,592 tertiary) + roller (flat path: always / pre-roll groups / separate rolls / one weighted main roll over `main_max_roll` / tertiary groups / tertiary rolls, shared subtables incl. seed bands + depth cap 4, gem→mega-rare Legends' Quest gate) + `onNpcDeath` integration (loot-tracker script 7192, `::reloaddrops` OWNER command, `npc-drops:*` custom events emitted with no consumers yet); live-verified: goblin/chicken/cow/man/rat/fire-giant legs, all six PASS — see the phase-50 paragraph; ordered path + boss multiplier + Ring of Wealth + diary noted drops NOT STARTED — see gap 33), Lunar (phase 51 — Lunar spellbook core: 18 non-teleport spells + Vengeance + Vengeance Other + Spellbook Swap, live-verified on the vengeance/swap/lunarspots/failures legs — see the phase-51 paragraph; Dream Mentor gates fail closed, Monster Examine click route + potion shares NOT STARTED — see gaps 29/34), SpellTeleports (phase 51 — teleport system + 34 teleport spells across all books + the Wilderness-warning confirm handler + landing-tile pick, live-verified on the std/ancient/lunar/group teleports + teleblock legs — see the phase-51 paragraph; quest locks + tablet/house content NOT STARTED — see gaps 29/34), Wilderness (phase 51 — the `canAttack` PvP gate, first consumer of the `onCanAttack` family; the 17 `pvp` zones transcribed into `world.json` so the gate can read Wilderness membership, live-verified by the teleblock leg — see the phase-51 paragraph; sceptre/clan/PvP-world exemptions + the rest of the Wilderness plugin NOT STARTED — see gap 34), Prayer (phase 52 — the Prayer entry plugin in full: bury/scatter, ground-only bones with the ask-first prompt, altar recharge, prayer-book interface, new onGroundItemPickup/onGroundItemClick hub families; live-verified on nine legs, 42 checks — see the phase-52 paragraph; Quick Prayers runtime landed phase 77 (core, not a content entry — see gap 61); PrayerUnlocks/BoneAltars/BarbarianPyres/Ectofuntus landed in phase 64), Firemaking (phase 53 — the Firemaking entry plugin in full: 17 plain + 5 coloured logs, lighting attempt task, campfire tend / check / convert / extend, Pyromancer outfit, `firemaking:log-xp` + `firemaking:xp-multiplier` answerers closing the Phase 33 infernal-axe loop; live-verified on smoke53 (10 of 10 legs, 65 checks — see the phase-53 paragraph; one live-found XP bug fixed in-phase); BarbarianPyres landed in phase 64, Wintertodt NOT STARTED — see gap 36), Slayer (phase 54 — the Slayer entry plugin in full: tasks/masters/rewards/choice/offer, combat gate, equipment punishments + immunities, cave horror, both bracelets, finishers, superiors, keys, Morytania diary geometry, dev commands; new onItemOnNpc/onNpcBeforeDeath hub families; the 317-row Slayer-level table transcribed from monsters-complete.json (the file itself imported in phase 65; the store is now the primary source and the table the cache-less fallback); live-verified on smoke54 (14 of 14 legs, 104 checks — see the phase-54 paragraph; six live-found bugs fixed in-phase, two of them engine fixes); Grotesque Guardians + Slayer Tower area plugin NOT STARTED — see gap 37), Herblore (phase 55 — the Herblore entry plugin in full: cleaning, mixing (unfinished + finished, upgrades, barbarian), grinding, coconut, silver dust; no new hub family; live-verified on smoke55 (11 of 11 legs — see the phase-55 paragraph; Guthix balance recipes fail closed until a quest system exists, Zahur + Relicym's balm NOT STARTED — see gap 38), Thieving (phase 56 — the Thieving entry plugin in full: pickpocketing (26 targets, 183 loot rows), coin pouches, stalls (guard lookout, depletion/respawn), blackjacking (boundary only — no Knock-Out NPC spawns), H.A.M. trapdoor, Ardougne castle doors, Dorgesh-Kaan rich chest, SoulChest (minimal step-runner seam; full ObstacleRunner is Phase 58); no new hub family; one live-found engine fix in-phase (the multiloc vars seam); live-verified on smoke56 (11 of 11 legs, 68 checks — see the phase-56 paragraph; quest-gated targets + HAM Climb-down + Dorgesh 499-tick refill NOT STARTED — see gap 39), Farming (phase 57 — the Farming entry plugin in full: patches + growth model, compost bins, seedlings/saplings, sacks/baskets, leprechaun noting + tool storage, gardeners, Otto/barbarian training, Cure Plant / Fertile Soil / Resurrect Crops / Geomancy, Tithe Farm, Farming Guild (contracts, seed packs, herb sack, seed box, vault, door guard), Hespori (boss + retrieval), Tithe reward shop in menu form, redwood chopping; no new hub family; the `onButtonClick` listener seam + the transcript/emit order in `npcOperate` were fixed live in-phase; live-verified on smoke57 (19 of 19 legs, 109 checks — see the phase-57 paragraph; auto-harvest / diaries / quests / omnishop / spirit-tree network NOT STARTED — see gap 40), Agility (phase 58 — the Agility entry plugin in full: 20 courses + 322 shortcuts, the full 474-line ObstacleRunner, lap/progress/marks (Mark of Grace rolls + cooldowns + diary rerolls), the Pyramid (stairs landings, tilt blocks, doorway completion XP), Werewolf stick hand-in, Wyrm courses, grapple/barehanded requires, the `ground-items:taken` listener event (emitted on pickup credit) + `onCanTeleport` hub family; live-verified on smoke58 (11 of 11 legs, 44 checks — see the phase-58 paragraph; two live-found Agility bugs fixed in-phase, the `ctx.Object` wiring + the route-is-object-tile skip); AgilityDispenser landed in phase 66; Brimhaven Arena / Hallowed Sepulchre / WerewolfAgility area plugin / ColossalWyrm termites NOT STARTED, and the wall-hole shortcuts (12656) are not in the rev-242 cache — see gap 41), Runecrafting (phase 59 — the Runecrafting entry plugin in full: altars + essence + runes + multipliers, talismans/tiaras (Locate/Hold/Enter), essence-mine teleports (Aubury/Sedridor/Distentor/Brimstail/Cromperty/Jalarast) with the recorded return tile, pouches (fill/empty/check/decay/repair), combination runes (altar-dependent XP), raiments, Ourania altar (weighted rolls + diary extra), Dark Altar (dense→dark essence, Prayer drain), Abyss obstacles + Mage of Zamorak dialogue teleport (quest-gated refusals live-verified); no new hub family; two live-found engine fixes in-phase (the per-viewer NPC transform sync + the Rune Mysteries stage persistence); live-verified on smoke59 (15 of 15 legs, 48 checks — see the phase-59 paragraph; Guardians of the Rift / SkillCapes / Rift guardian pet NOT STARTED — see gap 42), Construction (phase 60 — the Construction entry plugin in full: house core + instance (TIA allocation, palette, doors, furniture placement), rooms/furniture build/remove/move/rotate + viewer, estate agent (9 locations, 13 styles), servants (hire/fire/pay/tasks/fetch/cook/sawmill), storage (plank sack, costume rooms, steel storage), Mahogany Homes contracts, all 22 room facilities (altars, lectern/tablets, kitchen, workbench, workshop, study, bookcase, mounted, trophies, cape hanger, scrying [scry-only], tea, tip jar, throne room + challenge mode, jewellery box, nexus, portals, stairs, superior garden, garden plants, decorations, carpenter outfit), play rooms + dungeon (games room, combat room/rings, ranging games, elemental balance, attack stone, menagerie, treasure hunt, prizes, hangman, jester, clockwork toys) + `::maxhouse`/`::restorehouse`; no new hub family; eleven live-found bugs fixed in-phase (three location/hotspot/interface fixes, two servant fixes, one engine fix in the NPC spawner, the teleport-tablet break handler, two nexus fixes, the teleport-landed house clear, the staircase claim/case fix); live-verified on smoke60 (14 of 14 legs, 111 checks — see the phase-60 paragraph; dungeon guards never spawn, spirit-tree/BoneAltars/diary gates fail closed (ShootingStars forecast answered since phase 66) — see gap 43), Hunter (phase 61 — the Hunter entry plugin in full: traps (bird snare, box trap, deadfall, net trap, magic box), pitfalls + teasing, rabbits + ferret flush, broavs, falconry, butterflies/moths + boost, implings (12 species, overworld + tracker + lucky loot), birdhouses (9 tiers), aerial fishing, drift nets + Annette + Ceto, crab traps, dungeon bats + rope trap, tracking + ring of pursuit, herbiboar, rumours + loot sacks + quetzal whistles; four new hub families (onNpcRoute, onItemOnPlayer, onCanEquip, onCanUnequip); live-verified on smoke61 (17 of 17 legs, 69 checks — see the phase-61 paragraph; three live-found bugs fixed in-phase); the Fossil Island underwater area NOT STARTED so the drift-net cavern fails closed and Annette storage is live-unobserved — see gap 44), Sailing (phase 62 — the Sailing entry plugin in full on the Phase 21 engine: boat lifecycle, shipyard, shipwrights + workbench, gangplank/helm/wind/anchor, facilities, cargo + tools, port tasks + bounties, crew, charting, salvaging/shipwrecks, sea combat, static ships, Clue Turtle, Barracuda Trials; new onBeforeNpcInteraction/onCanBankItem hub families; live-verified on smoke62 (14 of 14 legs, 92 checks — see the phase-62 paragraph; two live-found bugs fixed in-phase, the private-area Find branches + the cargo category resolution); quest/diary gates fail closed so destroy + quest-gated crew are live-unobserved — see gap 45), Arceuus (phase 63 — the Arceuus spellbook in full: 42 spells (grasps/demonbanes/Dark Lure in the engine, 10 self-cast utilities, 9 Resurrect thralls on the new engine thrall system, 12 teleports with quest gates, 4 reanimations) + the A Kingdom Divided lock (fails closed); live-verified on smoke63 (8 of 8 legs, 52 checks — see the phase-63 paragraph; two live-found engine fixes in-phase, the death-event LastDamager capture + the overlapping-target step-off); combat-target Mark/corruption duplicates NOT ported, demon effects live since the phase-65 monsters import — see gaps 46/48), Reanimation (phase 63 — the Reanimation entry plugin: owner-kill Prayer XP for the 23 reanimated NPCs + Zealot's-robes head save; live-verified on the reanimation leg — see the phase-63 paragraph), BoneAltars (phase 64 — altar offerings: the Chaos Temple altar (3.5x, spare rolls) + house-altar tiers via the rewritten Construction `bone-altars:offer` contract, Zealot set spare; live-verified on the bonealtars/housealtar legs — see the phase-64 paragraph), BarbarianPyres (phase 64 — pyre sites: build/place/light/restore, chewed + mangled bones, the ferocious spirit, raw Crafting/Firemaking XP; live-verified on the pyres leg), Ectofuntus (phase 64 — the automatic bone-grinder round, slime pool, worship (4x XP, ecto-tokens), ghost-disciple claims, the ectophial; live-verified on the ectofuntus leg), RalosRise (phase 64 — the Exposed altar (bless wine + bones incl. superior), chisel breakdown loop, the libation bowl (blessed + soul shards, multiloc Fill/Sacrifice/Check); live-verified on the ralosrise leg), PrayerUnlocks (phase 64 — the prayer-book unlock gates on the new onPrayerDisabled family: scrolls, Preserve/Rigour/Augury/Deadeye/Mystic Vigour, the King's Ransom gate fail-open per TS, `::unlockprayers`; live-verified on the unlocks leg — see gap 47 for the cluster residuals), BoltEnchanting (phase 66 — Enchant Crossbow Bolt: CreationMenu of 10 gem rows / 22 recipes, set loop, rune/level/room refusals; live-verified on the boltenchant leg), CraftingSpells (phase 66 — Charge Orbs at the four obelisks + Spin Flax / Tan Leather / Superglass Make with batch casts; the diary gate fails closed; live-verified on the chargeorb/lunarspells legs), AgilityDispenser (phase 66 — the Wilderness Agility Course dispenser: Tag/Pay/Redeem, streaks, ticket→XP tiers, clue + looting-bag emits on TS fallbacks; live-verified on the dispenser leg with a full paid lap), ShootingStars (phase 66 — the star event in full: schedule + forecast answerer (Construction scrying live since), landing/mining/depletion, noticeboard, Dusuri, rewards, Celestial ring, `::star`; live-verified on the star/forecast legs), WoodcuttingGuild (phase 66 — the Guild unit inside the woodcutting package: level-60 gates via door:toggle, cave/redwood/vine/root, isInGuild + invisibleBoost real; live-verified on the guild leg — see gap 49 for the leftovers' residuals), Quests (phase 68 — the quest runtime (registration, stages, completion, scroll 153) + quest list 399 / journal 119 / overview 782 + the three quest answerers wired through shared game types, and Doric's Quest in full (dialogue start, hand-in, anvil gate); live-verified on smoke68 (7 of 7 legs, 52 checks — see the phase-68 paragraph); phase 72 — four more quests in full: Cook's Assistant (Lumbridge range gate flips), Witch's Potion (rat-tail drop + cauldron drink), Druidic Ritual (Herblore unlocks), Rune Mysteries (essence-mine teleport flips), live-verified on smoke72 (5 legs, 85 checks — see the phase-72 paragraph); phase 78 batch 1 — Sheep Shearer, Vampyre Slayer and The Knight's Sword in full plus Learning the Ropes registered inert (9 registered, 8 completable + Druidic members; F2P 8 of 24 completable — see paragraph 63); phase 78 batch 2 — Imp Catcher and Goblin Diplomacy in full on the batch-0 QuestScenes factory (11 registered, 10 completable + Druidic members; F2P 10 of 24 completable — see paragraph 64); phase 78 batch 3 — X Marks the Spot, Prince Ali Rescue, The Restless Ghost and Romeo & Juliet in full (15 registered, 14 completable + Druidic members; F2P 14 of 24 completable — see paragraph 65); phase 78 batch 4 — Black Knights' Fortress, Ernest the Chicken and Pirate's Treasure in full (18 registered, 17 completable + Druidic members; F2P 17 of 24 completable — see paragraph 66); phase 78 batch 5 — Shield of Arrav, The Ides of Milk and The Corsair Curse in full (21 registered, 20 completable + Druidic members; F2P 20 of 24 completable — see paragraph 67); phase 78 batch 6a — Demon Slayer in full (22 registered, 21 completable + Druidic members; F2P 21 of 24 completable — see paragraph 68); phase 78 batch 6b — Misthalin Mystery in full (23 registered, 22 completable + Druidic members; F2P 22 of 24 completable — see paragraph 69); phase 78 batch 6c — Dragon Slayer I in full (24 registered, 23 completable + Druidic members; F2P 23 of 24 completable — see paragraph 70); phase 78 batch 6d (final) — Below Ice Mountain in full (25 registered, 24 completable + Druidic members; F2P 24 of 24 registered, 23 of 24 completable, Learning the Ropes inert until Tutorial Island — see paragraph 71); phase 81 — Tree Gnome Village, The Grand Tree and Monkey Madness I in full (28 registered, 27 completable + Druidic members; see paragraph 74); phase 82 — Lost City in full (29 registered, 28 completable + Druidic members; see paragraph 75); 60 quests registered (59 completable + Learning the Ropes inert) after phases 83-86; the other 133 quests NOT STARTED — see gaps 51/56; SideJournalDefaults + diaries landed phase 75), Food (phase 69 — the Food entry plugin in full: 248 foods transcribed by generator with a round-trip test, bites/leftovers, combo karambwan, outcomes, delayed heals, the food:eaten counter; live-verified on the smoke69 eat/combo legs), Potions (phase 69 — the Potions entry plugin in full: all 103 registrations, drink/pour/empty/orb/share/register seams, divine/overload/stamina/prayer-regen/prayer-enhance/menaphite timed processors + boost decay, CoX gourds, vampyrium; live-verified on the smoke69 drink/restore legs), Dragons (phase 69 — the Dragons combat method + DragonfireProtection: standard/brutal/metallic families, chromatic dragonfire resolution against antifire tiers/shield/prayer; live-verified on the smoke69 dragonfire leg — see gap 52 for the consumables residuals), AgentMcp (phase 70 core — 41 MCP tools over hand-rolled JSON-RPC, transports.json import, travel planner/executor, live-verified: 11 legs, 74 checks; phase 71a — Edit* + Cache 36 tools: object/NPC/terrain editing with TS-faithful spawn-file + region-pack persistence, styles/templates/generators, cache inspect/search/used_by, live-verified: 6 legs, 67 checks incl. restart persistence; phase 71b — Load/Perf/Vision 8 tools, live-verified: 4 legs, 65 checks; phase 72b — loc-sizes.json verbatim import (Tyler approved 2026-12-09, SHA-256 8009d57b…7274) + find_similar_locs + real sizes in describe_object/capture_style/build_house, closing AgentMcp at 86/86 tools (89 upstream − QuestHelper 3 excluded), live-verified on the smoke72 locsizes leg, 12/12 checks — see the phase-72b paragraph), EquipmentStats (2026-12-16 — interface 84 from 387:1: bonus/target/speed/weight strings, worn-slot unequip/examine, per-tick + equipment:changed refresh, equipment:effects producer + worn_items_set_text varbit with 19 transcribed data sets), Settings (2026-12-16 — the full Settings plugin: All Settings browser over the cache catalog + 316 transcribed rows, keybindings panel, layout/attack dropdowns, volume sliders/mute, colours, minimenu spacing, XP drops orb/setup, transmitted-varp + plugin-message dispatch, audio apply/snapshot), AchievementDiaries (phase 75 — diary foundation over the verbatim achievement-diaries.json import (Tyler approved 2026-12-10): progress store/varbits/answerers/::diary, journal 741, reward claim/reclaim + lamps, Lumbridge wiring 33/41 tasks completable; the other 11 diaries' task modules NOT STARTED — see gap 59), XpReward (phase 75 — lamp interface 240), SideJournalDefaults (phase 75 — side-journal tabs/mounts/play time; CustomCharacterSummary gated off, no custom-interface transport — see gap 59), Hans (phase 75 — Age dialogue), Emotes (phase 75 — dispatch/locks/skillcape+quest-cape emotes), all live-verified; WorldAdmin (phase 76 — admin panel on its own listener 49600: token auth, catalog/preview/apply/cancel, players list/save/rights/kick/ban/mute, plugin zip import/install/delete, fresh Go-served panel UI; no GameUpdate countdown/auto-restart and imported JS never executes — see gap 60; unit-verified, not deployed), ToxicBlowpipe (phase 77 — toxic/blazing/drygore pipes: scales+dart charging with swap, check/unload/uncharge/dismantle with the 584 confirm, ground pickup into the pipe, combat method with venom 1/4 that applies and special heal, toxic_blowpipe special drain 50 x1.5/x2.0; Quick Prayers runtime landed in core the same phase — preset selection/setup/toggle/checkActive/persistence + the special-attack activation route; see gap 61), CharterShips (phase 79 — charter NPC travel: sailing map + side list from cache chartering_destinations, script-9104 availability, 404 directed Wiki fares transcribed, charos/Cabin Fever discounts, fare re-ask at confirm, voyage fade/land ticks, rum/bedsheet refusal, Charter-to previous, Trading Post trade), Entrana (phase 82 — ferry monks item search + board/return, entrana:check-items; storage:contents uninspectable containers refuse — see paragraph 75), WarriorsGuild (phase 80 — the Warriors' Guild in full: 130-combined/99 entry gate, token ledger + Claim-Tokens staff dialogues, animated armour (preset refusal, Shanomi lost-set keeping), dummy room, catapult stances + defensive shield, shot put lanes + heavy doors, keg balancing, Cyclopes top/basement rooms (100-token entry, 10/minute drain + grace, relog-resumed clock, defender tiers incl. dragon 1/100, melee-only), guild shops already bound in shops.json (1370/1371/1372), Shanomi/Kamfreena chatter; CA token multiplier + Attack-cape free entry fail closed until Combat Achievements/SkillCapes land — see paragraph 73); the rest per `CONTENT_MIGRATION_PLAN.md`, piece by piece with Tyler's direction; no wholesale port) |
| P3 | Bots: `plugins/bots/` + bot runtime | undecided | NOT STARTED |
| P3 | WebRTC transport | undecided | NOT STARTED |
| P3 | Browser host: `BrowserHostHttpBridge`, IndexedDB persistence | undecided | NOT STARTED |
| Never | Dead legacy: `PacketBuilder`/`Packet`/`PacketEncoder`, `IsaacRandom`, RSA constants, `util/flood/*`, generated `*Identifiers.ts` | — | NOT STARTED (do not port) |

## Notes per area

### Config (`internal/config`) — DONE

`LoadWorld` (world.json + world.local.json layering, strict
validation with TS-identical messages), zone parsing + per-64x64
f2p index, `WorldPluginConfig` normalization, `LoadEnv` (process
env only; `.env` layering unverified upstream), all game
constants. Verified against the real shipped `world.json` (308
zones). Deliberate deviations, all commented at the site:
`ParseTarget`-style strictness is in `internal/cache`;
non-boolean scalar plugin switches are dropped from `Plugins`
(TS validates them at PluginManager read time); identically
normalizing plugin names are nondeterministic in Go maps (TS: last
in file order wins).

### Cache (`internal/cache`) — DONE (codec + definitions library)

Implemented: `Target`/`ParseTarget`, `ValidateCacheDir`,
`Store`/`OpenStore`/`Read` (sector chains incl. extended archive
ids and the meta-index rule), `XTEAValidKey`/`XTEADecryptRange`,
`DecodeContainer` (None/Bzip2/Gzip, optional XTEA),
`ReferenceTable`/`DecodeReferenceTable` (protocols 5-7),
`Archive`/`DecodeArchive`, `Keys`/`LoadKeys`,
`ActiveCache`/`EnsureCache` (OpenRS2 download with lock + atomic
rename), `ByteBuffer`, CRC32, DJB2/old hashes, index/config
constants. The live OpenRS2 download end-to-end was VERIFIED in
phase 3 (temp root, since removed): selection/download/extraction/
lock/manifest all worked, and boot logged real definition counts.
One archive fact discovered there: the rev-242 entry (id 2757)
ships ZERO XTEA keys (`info.json` `valid_keys: 0`, `keys.json` is
`{}`), so `LoadKeys` yields an empty map and rebuild packets carry
all-zero keys — the same result the TS server gets from the same
endpoint. Map data still decodes with zero keys (spawn region
verified: 48,345 terrain + 3,511 object bytes). Real-key handling
is unit-tested with synthetic keys only; a future cache with keys
flows through the same code.

Definitions (phase 2): binary decoders for `Obj`/`Npc`/`Loc`/
`Seq`/`SpotAnim`/`VarBit`/`Idk`/`Bas`/`DbRow` (+ `VarcInt`, inline
struct/enum decoders), generic `TypeLoader` machinery
(archive/index/dat/indexed-dat/dummy loaders, LRU),
`CacheDefinitions` facade (lazy loading over index 2,
`ArchivedDefinitionRegistry` overlay + `PostProcessedObjTypeLoader`,
name/DB/struct/enum/spell lookups), `CacheMaps` (region archives
`mX_Y`/`lX_Y`, XTEA keys), `Gamevals` (index 24), and a
`CacheIndex` facade over the real `Store`
(`NewCacheDefinitionsFromStore`, `NewCacheMapsFromStore`,
`NewGamevalsFromStore`). Verified against hand-built fixtures, a
synthetic store, AND the real rev-242 cache (phase 3 live check:
counts, Coins/stackability, noted items, named NPCs, gamevals
names, spawn-region map data — see "What was verified").
Boot-time loading (phase 3, `cmd/server/definitions.go`): with a
cache present, `buildServer` opens the store, reloads XTEA keys,
constructs all three facades before anything reads definitions,
and logs the counts; any failure fails the boot (a present but
unreadable cache must not silently serve default definitions).
In NoCache mode the facades stay nil and the server still boots
and answers logins (weight 0, zero XTEA keys).
Custom-definition overlays (phase 6, `custom.go`):
`RegisterCustomDefinitions`/`RegisterCustomItems` port
`CacheDefinitions.registerCustomDefinitions`/
`registerCustomItems` (`CacheDefinitions.ts:597,703`), reading
`custom-definitions.json` (`{version, rows}`) and
`custom-items.json` (array of `{id, baseItemId, objType}`) from
the definitions directory; missing files mean zero rows (the
editor's `Document.read` / plugin `existsSync` behavior).
Precedence, verified in the TS getters: custom items > custom
definitions > archived > native. Identity/validation rules
(id ranges, forbidden keys, model-id uniqueness, 5-entry
actions, `specialAttack` shape) are ported; field application
is stricter than TS `Object.assign` (unknown/mistyped fields
are registration errors, matching the editor's save-time
audit). Only custom-definition ids extend loader counts (TS
`getCounts`); custom items do not. Documented deviations:
`GetBaseCounts` shares loader counts (so it reflects customs,
unlike TS), `HasDefinition`/`HasItem` do not consult customs,
custom models are validated but never read/sent (no model
pipeline), and there is no `encodeContentData`/transport
budget (approximated by a JSON-encodability check).
DONE (phase 29): `NpcAnimationScanner` — the seq decoder
(`SequenceScanner`: priority / forced priority / stall
ticks = ceil(clientCycles/30), boot preload via
`InstallSequenceAnimations`), verified against the real
rev-242 cache (last seq 15173; 422 punch forced 6 /
stall 2; 424 block forced 5 / stall 3; 836 death forced
10 / stall 669, capped to 5 by `OnAnimationStarted`;
1658 whip forced 6 / stall 2). `findNpcRigAnimations` is
NOT ported as runtime (tooling-only; its only caller is
the AdminCommands rig-scan command). The animation
producers it feeds (attack/block/death anims + spot
animations at the combat call sites) are DONE in phase 29
too — see the combat row.
One latent TS bug was corrected:
`ArchiveFileReference.ArchiveID` is the archive's id (TS passes
the file id). Hardening where TS silently misbehaves (truncated
inputs, negative sizes, zip-slip) returns errors instead of
garbage; see code comments.

### Definitions JSON (`internal/definition`) — DONE (loaders + wrappers)

All 8 core loaders from `game/definition/loader/` are ported,
in `GameBuilder.loadStartupData()` order: NpcInteraction,
InterfaceLayout, ObjectSpawn, GroundItemSpawn, NpcDefinition,
NpcSpawn, Shop, over the `DefinitionLoader` source-registry
semantics (owner/name/priority, priority-then-name ordering,
per-source failure counting). Wrappers (`ItemDefinition`,
`NpcDefinition`, `ObjectDefinition`, `ShopDefinition`, spawn/
interaction/layout definitions, equipment/NPC-combat sounds)
layer JSON/gameplay data over cache types, nil-safe: with no
cache the JSON still loads, cache-backed filters are skipped,
and wrappers return TS DEFAULT shapes (every degradation site
is commented — TS has no no-cache path). `WorldConfigStore`
(planning, merging, validation, plugin-switch resolution) is
ported as TS structures it. Required-vs-optional file behavior
is TS-faithful, verified per loader: REQUIRED (missing or
malformed fails boot, direct `readFileSync` in TS) —
`interface-layouts.json`, `object-spawns.json`,
`ground-items.json`, `npc-combat-defs.json`,
`npc-animations.json`, `shops.json`, `custom-shops.json`;
TOLERATED when missing — `npc-spawns.json` (a plugin-registered
source in TS, loaded through failure-counting `loadSources`;
the Go port registers it as a built-in source),
`monsters-complete.json`, `npc-status-immunities.json`,
`npc-captured-animations.json` (TS `readOptional`, warn +
empty); item/examine/sound files are optional-when-missing in
Go as a documented deviation (TS requires `item-gameplay.json`
and reads examines/sounds lazily, throwing if missing) so
fixture boots work — malformed-when-present still fails. The
shipped `data/definitions/` carries minimal valid contents for
the required files. `NpcSpawnDefinition` merge semantics
(priority-order sources, one-for-one replacement, remove
markers with freed-slot credits), direction tables
(client/spawn numbering), and the default wander radius (5)
are ported; `key`-based spawns are skipped with a warning
because the generated `NpcIdentifiers` table was never
ported — that is a real 1-entry gap, not TS behavior: TS
resolves the file's only keyed entry (Elena, `key: "ELENA"`
→ id 1102) and spawns her, Go drops her (see §22).
Dialogue data loading is DONE (phase
14, `dialogue.go`): `npc-dialogues.json` is REQUIRED
(missing/malformed fails boot, as the TS loader's throw
fails the NpcDialogues registration), `event-dialogues.json`
missing reads as `{}`, and any index failure yields an empty
index — with order-preserving decode, `PickVariant`
(explicit-activation / flat-steps / named-default /
`standard*` / first-non-`overhead*`), aliases, and the
speaker-id index, validated read-only against the real
definitions dir (3,374 records, 250 aliases, 7,438 index
ids / 12,450 entries, 3,293 speaker ids, 20 event names,
18,315 variant keys, 74,970 top-level steps, zero parse
failures; nothing copied). The repo holds only tiny
hand-written starter files. `dialogue-types.json` has NO
loader — a grounded gap: its only consumer is pet content.
The retired-NPC successor map stays empty: `retired-npcs.json`
is plugin-private data (`plugins/npcs/data/`), never copied,
and no approved read path exists (12 successors upstream).
NOT STARTED:
plugin vetoes (never veto);
`applyCustomCombat` (no-op); `ScopedPluginSettings`; runtime
world state (`WORLD_SPAWN`, zone boundaries, `isMembersArea`).
(`NpcAnimationScanner` / `preloadSequences` /
`preloadEnums` are DONE since phase 29, and
`CombatPoisonData` since phase 28.)
Deviations, all commented at the site: registry tie-break uses
Go string `<` (TS `localeCompare`, differs only for non-ASCII
names); `WorldConfigStore` writes sort JSON keys (Go encoder)
vs TS insertion order; invalid equipment-sound regexes warn
at load and never match (TS throws on first use); weapon
interface names are unvalidated strings (combat style tables
not ported); Barrows variants out of cache range are skipped
(TS would mutate DEFAULT).

### Protocol (`internal/protocol`) — framing + sync encoders DONE

`Reader` (all 15 transform methods, hand-vector tested),
`DecodeFrame`/`EncodePacket` (exact-length assertion,
unknown-opcode/truncation errors), full opcode + length tables
(44 high-level / 63 native / 106 server, verified against the TS
table files), `BitWriter` (MSB-first), `EncodeWelcome`,
`EncodeTick`, `EncodeLoginResponse` (all three strings always
present, as in TS), `EncodeRebuildNormal`/`EncodeRebuildRegion`
(byte-exact, including the inverted reload byte and the region
palette layout), `DecodeLogin`/`DecodeHandshake` (appearance-block
skip grounded)/`DecodePing`/`DecodeWalk`. Findings: `NativeClientPackets`
says APPEARANCE_SET is "len=13" in a comment but the table and
decode branch use 20 — 20 is implemented. `DecodeWalk` drops the
flags byte per its contract signature; `DecodeWalkFull` and
`DecodeMoveGameclick` (phase 2) return the full fields.
Listener decoders (phase 6, `decode_listeners.go`): 25 decoders
covering all 58 recognized listener opcodes, mirroring every
`decodeClientPacket` branch's Reader calls in order (transforms,
read orders, `unsignedItemId`, `readChatStyle` quirks,
`IF_TRIGGEROPLOCAL` block-length validation). Phase 7 added
`DecodeVarpTransmit` (opcode 191, `varpId: short` + `value: int`,
length 6) for the dispatch-inline run-toggle case, which is not
a listener file. Phase 12 added `DecodeExamineNpc` (opcode 9,
shortAdd) and `DecodeExamineLoc` (opcode 85, shortAddLE) for
the dispatch-inline examine cases, bringing the recognized
listener opcodes to 60. No opcode constants were added — every needed
constant already existed in the tables. Traps preserved, not "fixed": opcode 57 decodes as
NPC option 5 and 76 as option 1 (the `ClientPacket` enum is
what the TS switch uses); opcode 50 has a length-table entry
but NO decode branch in TS, so it is deliberately unrecognized;
opcode 94 decodes a ground-item target (Telekinetic Grab), not
a loc.

Sync encoders (phase 2, byte-exact tested incl. bit-level sync
vectors): `EncodePlayerSync`, `EncodeNpcSync` (the real TS name
is `encodeNpcSync`, `ClientProtocol.ts:3611` — earlier status
text saying `encodeNpcInfo` was wrong; `NPC_INFO` is only the
opcode name), `EncodeInitialPlayerSync`, `EncodePlayerAppearance`
(raw block, not a framed packet), `EncodeHandshake`,
`EncodeDefaultAnimations`, `EncodeGameframeBootstrap`,
`EncodeLogoutResponse`, varp/varbit, inventory/bank, skills,
run-energy, and the full widget encoder family. `EncodeVarpBatch`
does not exist: no such encoder exists in TS. Phase 3 added
`EncodeHideNpcOps`/`EncodeHideObjOps` (opcodes 148/149, 1 byte, no
length prefix) for the initial-sync packets flushClient sends.
Phase 7 added `EncodeDestination` (opcode 87, 4-byte payload,
x/y UInt16BE masked to 16 bits, byte-exact per
`ClientProtocol.ts:2214-2218`), sent through the typed
`SessionPort.SendDestination` (the game layer never imports
protocol; `*Session` implements it in `runstatus.go`).
Phase 8 added `EncodePlaySong` (opcode 133, 10-byte payload:
track u16, duration int32, `SongFades` bytes, byte-exact per
`ClientProtocol.ts:2802-2810`) and `EncodeGroundItems`/
`EncodeGroundItemsDelta` (opcodes 54/55, 34-byte stacks:
id int32, itemId u16, quantity int32, x/y u16, level byte,
byte-exact per `ClientProtocol.ts:1490-1530`, over the
`GroundItemView` shape at `ClientProtocol.ts:260-275`).
Phase 12 added `EncodeChatMessage` (opcode 120, var-short,
byte-exact per `ClientProtocol.ts:1185-1217`): 8 message
kinds with default type bytes, 12 `ChatType` channels,
the legacy `@xxx@` colour rewrite for game/server kinds
only, and caller-side highlight resolution. Phase 21 added `EncodeSound` (opcode 131, 8/13 bytes),
`EncodePlayJingle` (opcode 132, 5 bytes, the delay in
shuffled 3-byte IME order), `EncodeProjectiles` (opcode 84,
29 bytes/entry), all 11 camera encoders (opcode 137, leading
discriminator), `EncodeRebuildWorldEntity` (opcode 142) +
`EncodeWorldEntityInfo` (opcode 143), `EncodeTileSpotAnim`
(opcode 83) and `EncodeNpcSpotAnimationSpecific` (opcode
25), all byte-exact per `ClientProtocol.ts`, plus the
world-entity decoders (opcodes 220–225 + 214, dispatch-
inline, emit-only — TS has no listener file for them).
Region-replacement framing stays split by the
game-never-imports-protocol rule: the manager builds
payloads, the session sink frames them (opcodes 144/147).
NOT STARTED (absent, not stubbed): interaction-mode
encoders, the `Graphic`-class encoder family (the two
spot-animation encoders above are ported; the class itself
is not). The `NpcAnimationScanner`-driven animation
producers are DONE (phase 29: attack/block/death
animations + spot animations wired into the sync flush).

### Session/login (`internal/session` + `internal/persist`) — PARTIAL

Ported and tested: `BinaryChannel` interface, WebSocket channel
(no compression, 64 KiB read limit, loopback-only `x-real-ip`) and
headless channel; session queue/flush (64 KiB split, single-frame
concat); connection lifecycle (serialized input, immediate vs
turn packets, 240-packet cap -> 1008, malformed -> 1002, idle 30 s
after first ping, pending-login 5 min -> 1001); login check order
with literal response codes (6/3/4/27/2/5/8, verified verbatim —
`LoginResponses.ts` constants are legacy and deliberately not
used); pending-name reservation; credential fallback
(main -> profile -> other profiles); scrypt passwords (Node
golden vectors verified: N=16384, r=8, p=1, salt passed as hex
string — not verified against a real production hash); SHA-256
token rotation/revocation (30-day, max 5); ban re-check on
enterWorld; `Misc` name functions. Verified against TS source
that `login()` only reads the accounts registry (never creates
entries), matching this port. Per-tick flush (phase 3,
`flush.go`): `FlushTick` ports `flushClient`
(`PlayerSession.ts:355-660`) reduced to ported snapshot state —
hide-ops packets, scene-base init/recentering, scene-change
detection + normal rebuilds with XTEA keys, initial player sync,
player/NPC sync views, tick/player/NPC frame order, scene-replay
bookkeeping, and the appearance cache — reading each tick's view
through the `FlushSource` interface the `cmd/server` adapter
implements. Phase 8 ported the three blocks that were DEFERRED
in phase 3 — music, ground-item region handling, and
NPC-specific effects — described in the paragraphs below and
in the Game notes. Phase 13 ported the object region-change
handling (scene snapshots at both `onRegionChange` sites +
per-tick delta drain, described in the Objects paragraph of
the Game notes). Phase 21 ported the world-entity block (per-viewer sync
state, max 8 boats / 4 new per tick, between the tick frame
and player sync), the templated-instance rebuild decision
(templated -> region rebuild with the scene palette + XTEA
keys, forceReload; plain private area -> no rebuild; the
replay bookkeeping distinguishes them), and the region-
replacement sends (visible replacements on window change).
Also omitted with callouts: the plugin sync events, the
`viewedArea` term in object sync (area objects sync as
main-world objects; template objects are not synced — see
the Game notes), and the `sceneTile` root-location term
(the music tile IS root-location aware since phase 21; the
scene tile is not). One TS-faithful
subtlety, pinned by a test: a pure plane change replays scene
bookkeeping but sends NO rebuild (`sceneRebuildFor` receives the
change flag without the level term). With no `FlushSource`
attached, `FlushTick` degrades to the queue-only flush. NOT
STARTED: character select/create/delete and `login_forget` are
shape-validated then dropped (accounts-plugin owned);
plugin-message/movement-input packets are dropped; bot control,
stalled input, WebRTC, TCP listener, browser-host bridge,
ContentApi/`/regions` are absent (`GatewayTarget` DONE in
phase 37 — see the HTTP extras row). `shownByAnother`
(live-player display-name check) is not implemented. The TS
microtask auto-flush and WS backpressure guards are not
reproduced; `WebSocketChannel.Send` uses a 10 s write deadline
(operational Go necessity, flagged in code).

Music (phase 8, `internal/music` + `session/music.go`): the
`region_updates` music logic (`PlayerSession.ts:375-452`) runs
every flush: the tile's area comes from the RLE area grids
(`tracksAt`/`AreaAt`, 64x64 tiles per region, plane 0 — the
grids are per-plane maps and the port reads the plane-0 map,
as TS does for the area lookup), the mode from varp 18
(0 Area, 1 Shuffle, 2 Single) and the settings varp 19
(loop bit 0, area-type shift 10 for classic/modern), with
the missing-varp defaults from `PlayerSession.ts:391-392`;
a track already playing that belongs to the new area keeps
playing when both the old and new modes are Area
(keep-track rule); otherwise `pickAreaTrack` picks a random
track other than the ended one (in Area mode), falling back
to replaying it when loop is on and it is the only choice.
A finished track sends the silence track (147) and varp
3883 = -1, with the next track 2 ticks later.
Song lengths come from cache DbTable 44 (`SetLengths`: id in
column 4, name in column 1 or 0, length in ticks in column
3, per `Music.cachedTracks`), verified live against the real
cache; with no lengths (NoCache) a started track never ends,
which is the TS behavior when the table is absent. When a
track ends, the TS fallback runs: replay the ended track if
loop is on, else nothing — shuffle depends on the plugin
event `music:shuffle-track` and unlock on
`music:unlock-track`, and no ported content emits either
event yet, so shuffle and unlock are explicit gaps (the
events are never emitted, the queue never advances past
the fallback). Jingles ARE wired (phase 21: `sendJingle`
sends the current track with zero fades first, then the
jingle; no track-first frame when no track is playing);
`noteSongSent` and the
`music:shuffle-track`/`music:unlock-track` handlers are NOT
STARTED. The templated-instance source tile IS wired
(phase 21): in a templated instance the music block asks
the instance for the source tile (chunk-rotation undo),
falling back to the current tile, which keeps the previous
area exactly as the TS NO_TRACKS branch does; outside
instances the music tile is the boat root location (the
entity's own tile when not aboard). The area `getMusicTrack` override IS wired (phase
15): every flush, the music block asks the player's current
gameplay area for a track through the coordinator-installed
source (`CallAreaMusicTrack`, via the hub's isolating caller
in production), and a valid track (integer, 0 <= t < 0xffff)
replaces the music-area track list; an area with no opinion,
an invalid track, or a throwing `getMusicTrack` falls back
to the music-area behavior. Player audio settings (mode, volume, loop, shuffle)
are read from the save (`PlayerSave.ts:650/758`) and carried
through the merge untouched; the `varp_transmit` audio-setting
cases still decode-drop. Verified live: area-30 track at
spawn, track 98 on entering area 188, track 141 on entering
area 55 (see "What was verified").

NPC-specific effects (phase 8, `session/effects.go`): the
effect queue (`NpcSpecificEffects.ts`, ~15 lines) plus the
`FlushTick` take/send checks — effects are taken at the top
of the flush and sent only for NPCs visible and encoded this
tick (visible in the local list AND present in this tick's
`npcSnapshot`). The TS `isRegistered()` check degenerates in
Go: a deregistered NPC cannot appear in local lists or the
snapshot, so no snapshot field was needed (documented at the
site; the only residual gap is a mid-pass panic in
`UpdateLocalNPCs`, which the phase-13 failure isolation turns
into an error + logout). Honest limit: the only TS producers
are `sendNpcHeadIconSpecific` /
`sendNpcAnimationSpecific` / `sendNpcSpotAnimationSpecific`,
all content/plugin-driven — this is plumbing with no visible
effect until a producer exists, and none was invented.
Verified through real `FlushTick` at the session level
(`TestFlushTickPhase8Blocks`): effect delivered for a
visible+encoded NPC, suppressed for a non-visible or
non-encoded one, never repeated.

Bootstrap (phase 2): `Bootstrap()` sends the full
`sendPlayerBootstrap` sequence at the end of `enterWorld`
(handshake, default animations, gameframe bootstrap, spell-unlock
varbits/varps + varbit 4070 + tab-6 mount, interface script 828,
inventory 3214, equipment 94 for native clients only, skills
snapshot, run energy, quick-prayer varbits), deriving every value
from the `PlayerSave` when present and TS new-character defaults
otherwise (all defaults cited in `bootstrap.go`). The bootstrap
also stores the session's own encoded appearance block
(`SetSyncAppearance`, from the save's look/skills with default
animations) so other players' sync views can read it; the
adapter marks snapshots appearance-dirty while no block is
stored, covering the tick that can interleave between world entry
and bootstrap completion. Run-energy weight is now REAL (phase 3):
`carriedWeightKg` sums per-slot definition weights over the
save's equipment + inventory via the optional
`LoginDeps.ItemWeights` source (stackable/noted items weigh 0,
each occupied slot counts once regardless of amount, kg =
trunc(grams/1000) per `Player.getCarriedWeightGrams`/
`getWeightKg`); without definitions (NoCache) it sends 0, and the
`equipment:weights` plugin overrides are omitted (no ported
content emits the event yet). Remaining bootstrap
approximations, all documented at the site: data orbs are
always shown
(the off-setting is restored by the Settings plugin in TS); the
appearance kit sanitize uses the TS no-cache fallback (clamp,
no ident-kit cache check); the `player:bootstrap-complete`
plugin event is not emitted (no emit site: the bootstrap is
sent by the session layer, which has no hub reference); the logout
walk-interaction-mode reset has no encoder and is omitted.
The turn-packet bridge is implemented: `WorldPort`
`AddPlayer` returns a `TurnSink` bound to the admitted player and
`Dispatch` hands entered non-immediate packets to it
(`Player.QueueTurnPacket`, drained by `Player.Process` on the
tick); with no sink, `TurnPackets()` draining still works and
packets are never double-delivered. The wired `TurnHandler`
(phase 6) dispatches WALK/MOVE_GAMECLICK to movement and every
other turn opcode to `listeners.Handle`, which decodes and
either acts or drops with a named reason (see the per-listener
table below); the movement-hook nil guard covers only the
movement cases, so listener dispatch runs for session-less
players too.

### Game (`internal/game`) — skeleton + movement + containers/skills/appearance + NPC drivers + combat + shops/trading DONE, content NOT STARTED

Ported and tested: `Engine` (monotonic drift-corrected schedule,
no-overlap skip, panic -> `onTickError`); `World.Process` with
all 15 phases in TS order, each failure-isolated, with hooks for
unported phases; queue drains (cap 150, backwards remove with
combat-hold semantics); `MobileList` (lowest-free-first, slots
1..capacity); `Task`/`TaskManager` (delay semantics verified: 0/1
= every tick, 2 = every other tick; no Repeat field in TS);
`Player`/`NPC`/`Mobile`/`Entity` cores, `Location`, `Direction`,
`Flags`. Thread-safety (coordinator addition): world queues and
the entity lists are safe for concurrent use from network
goroutines; `World.cycle` is atomic; everything else is
tick-goroutine-only. Corrections grounded in source:
`Location.RegionX()` is `(x>>3)-6`, not `x>>6`; TS `Location`
move/translate drop `z` and were not
ported. Resolved 2026-11-13 (checked against upstream
`Location.ts` at commit `bfd81e3`): it is an upstream bug, not
intended behavior — `move` computes `z` then discards it,
`translate` ignores its `z` parameter entirely, and `getTranslate`
passes 0. No caller in `MovementQueue`, `RegionManager`,
`PathFinder`, or `Mobile` uses translate/getTranslate or relies
on a level reset; movement/collision instead use the
z-preserving `transform()` and reject destinations whose `z`
differs. Decision for the movement phase: preserve `z` in the
Go port (do not reproduce the drop). Caveat: a repo-wide caller
search was not possible (GitHub code search needs sign-in), so
an unchecked caller under `server/plugins/` cannot be ruled
out.

Attributes (phase 11, `attributes.go`): the lazy attribute
map lives on `Mobile`, as in TS (`Mobile.ts:102-110`),
behind a pointer to a mutex-guarded store (login emits run
on the login goroutine, tick work on the tick goroutine).
`GetAttribute` returns nil when absent, `SetAttribute`
stores by reference with no cloning (cloning happens only
at save/load boundaries, in `internal/persist`), a nil
value deletes the key (the Go form of TS
`setAttribute(key, undefined)`, which `fromPlayer` skips),
and `HasAttribute` is a Go-only presence helper (TS
distinguishes via `undefined`). No enumeration and no
remove method exist, matching TS (verified by grep: zero
enumeration/remove sites in TS core or plugins; 346
explicit-null stores exist in TS/plugins but nothing relies
on a stored null being present — loose `== null` checks
treat deleted exactly like null-valued). Appearance
pronouns/skin unlocks, the SkillManager XP lock, bank
placeholders, and switch-slot insert mode read the live
store with TS-identical defaults; `Running` stays a field
and music/ground-item/dateminutes state stays
session/manager/content-local, each verified against TS.
`Player.resetAttributes` does not clear the map (it resets
combat state and sets one attribute) and nothing is wired
to it.

Visibility (phase 3, `visibility.go`): update buckets
(key `z:(x>>3):(y>>3)`, nearest-first ring collection),
`NearbyPlayersForUpdate`/`NearbyNPCsForUpdate`,
`UpdateLocalPlayers`/`UpdateLocalNPCs` (compaction/splice
semantics, 255 caps, 25 new players/cycle), per-player view
distance with shrink/regrow (`ResizeViewDistance`), and the
phase-13 wiring with per-player failure isolation (error +
logout, mirroring the TS try/catch); the `VisibilityBuckets`/
`UpdatePlayersNPCs` hooks remain as overrides. Degenerations,
all commented at the site: CrossFloor has no policy (same-plane
+ Chebyshev only), boats/areas degenerate (root location = own
tile, all areas nil), region gating is absent (every registered
visible NPC is bucketed), `staysInViewWhenPlaced` is always
false, and the pet special-case / owner-only checks are omitted
(no pets/ownership). Local lists are tick-goroutine-only and
must be re-fetched every tick.

Movement/collision (phase 4): `RegionManager` + `Region`
(`regions.go`, `regions_decode.go`) load regions around players
from the cache maps through the `RegionDataSource` seam
(`collision.go`), decode terrain (pre/post-rev-209 formats) and
object placements, and build per-plane clipping grids with
object clipping from Loc definitions. `CanMove`/
`canStepDiagonally` and the directional `Blocked*` helpers port
the TS clipping semantics (flag constants cited to the TS
collision code); missing regions answer 0 (open ground —
upstream never writes `UNLOADED_TILE` into a clip grid,
verified by grep). `RsmodRouteFinding` (`routefinding.go`) is a
full port of the TS route finder (128x128 search map, BFS with
direction bitsets, entity size, moveNear closest-approach,
alternative routes); `PathFinder.WalkRoute` wraps it for
walking. `MovementQueue` (`movement_queue.go`) ports the
queue/stepping core: enqueue a route (with the route-result
handling), step per tick in `Player.Process` (after timers, in
the TS turn order), walk/run stepping, queue clearing,
teleport-reset, facing updates as the queue produces them, and
the `blockMovement` mobility gate. `Player.OnMovementRequest`
is wired (via the existing TurnHandler) so a decoded
WALK/MOVE_GAMECLICK request pathfinds and enqueues; position
changes flow through the per-tick sync machinery, so a client
sees the player move. `Location.Transform` is the z-preserving
helper movement uses; destinations whose `z` differs are
rejected (see the resolved `z` decision above). Verified live
(see "What was verified"): exact arrival, ditch refusal, no
blocked tile occupied, <=2 tiles/tick.

Run energy (phase 7, `runenergy.go`, the queue's
`drainRunEnergy`, the restore branch in `Player.Process`): units
0..10,000, 100 = 1% (`GameConstants.ts:30`); drain per running
tick `floor((60 + floor(67*weight/64)) * (1 - agility/300))`
(weight clamped 0..64, `MovementQueue.ts:803-808`); restore per
tick not spent running `floor(agility/10) + 15`
(`MovementQueue.ts:811-815`); drain only when run-toggled and
`stepsMoved >= 2`, setting `ranThisCycle`; at <= 0 the queue
clamps to 0, clears both run overrides, `setRunning(false)`,
and sends run status AND run energy (the TS double send,
`MovementQueue.ts:817-833`); restore runs after movement
(`Player.ts:559-566`); bots are pinned to max. Since phase 9
both inputs are LIVE: Agility reads the live SkillManager
(current level, sanitized per `SkillManager.ts:425-433`) and
weight reads the live containers (see the containers paragraph
below) — the phase 7/8 entry-time static weight and static
Agility accessors are gone. Since phase 22 the
`EquipmentEffects` drain/restore modifier registries exist
(world-scoped, `equipment_effects.go`, installed on players
at add; the apply step keeps the previous value on a
non-finite/negative modifier result, per
`EquipmentEffects.ts:303-308`): the Phase 7 formulas are
unchanged, and hub-registered modifiers run through them —
`GracefulOutfit` registers the restore modifier; the drain
registry has no registrants yet, and the other
`EquipmentEffects` modifier families (hit/prayer/special/
status) are NOT STARTED. Stamina is always 0 ticks.
Energy accessors follow `Player.ts:1257-1277` exactly,
including the `+1e-6` hair in `setRunEnergy`. Verified live:
depletion, auto-stop, restore (see "What was verified").

Destination flag (phase 7, `destination.go`): `EncodeDestination`
wired through `syncDestinationFlagToRoute`
(`MovementQueue.ts:446-461`) at the route-set, queue-emptied,
and reset-with-clearDestination sites: last queued point or
(0, 0), deduped against the last sent destination, non-players
and bots excluded. Documented deviation: TS excludes only
*unwatched* bots (`Player.ts:1538-1540`); Go excludes all bots
(no has-network-client distinction exists). Verified live: the
walk target, then (0, 0) on arrival.

Containers, appearance, skills (phase 9, `item.go`,
`container.go`, `inventory.go`, `equipment.go`, `bank.go`,
`weight.go`, `skills.go`, `appearance.go`, `itemdef.go`):
`Item` (id/amount/meta, `IsValid` = id>=0 && amount>0, meta
kept byte-for-byte as `json.RawMessage` maps with the 6-key
migration, canonical-JSON equality) and the unexported
`itemContainer` base (full TS method set: add/remove/swap/
move/stack/capacity, value semantics — `Items()` returns deep
copies, read-modify-write via `ItemAt`/`SetItem`),
embedded by distinct `Inventory` (28 slots, interface 3214),
`Equipment` (14 slots, gaps at 6/8/11, refresh flags
appearance), and `Bank` (352 slots growing to 1410, 11 tabs,
search tab 10, placeholders, `Rearrange`). `ShiftSwap` is
ported exactly as the upstream stub (validates, never swaps).
Definition lookups go through the `ItemDefinitionSource`
interface (stackable/noted/weight/equipment slot/requirements/
tradeable/sellable/dropable/un-note/placeholder), nil-safe
with documented no-definition defaults — a nil source answers
false for tradeable/sellable/dropable, matching the TS
DEFAULT definition, so in NoCache mode drops refuse as
undroppable. `EquipmentRequirements` ports the TS structure
(`RequirementLevels` = `MaxLevel` + `CombatLevel`, 24 hardcoded
skill names); requirements depending on unported systems are
gaps. `Appearance` ports the 13-slot look, male/female
defaults, skin unlocks, pronouns with gender fallback, and
head hints; `SyncAnimations` returns the weapon's
stand/walk/run overrides through the optional
`ItemAnimationSource` seam (defaults 808/819/824 when absent).
`SkillManager` ports the EXP_ARRAY verbatim (level 99 =
13,034,431, level 100 = 14,391,160, 200M cap, the
negative-XP->99 fall-through quirk), combat/total level
formulas, drains/restores/boosts, level-up behavior (current
raised by levels gained, `Flag.APPEARANCE`, hook fires once),
and the `CurrentLevel` negative->write-0-return-0 sanitize;
`SetSkills` normalization mirrors TS exactly, including the
HP 1154 floor vs the constructor 1184. Carried weight
(`weight.go`) ports `Player.getCarriedWeightGrams`/
`getWeightKg` exactly (equipment then inventory,
stackable/noted weigh 0, one count per occupied slot, kg
truncates toward zero), including — since phase 22 — the
`equipment:weights` emit before computing: a finite
override for an occupied slot replaces that slot's
definition weight with `int(override * 1000)` grams, even
for stackable/noted items (`Player.ts:1284-1311`).
GracefulOutfit and WornWeights answer the emit; the login
bootstrap frame still computes weight from the save
without the emit (see gap 12). Refreshes and skill updates reach the
client through coordinator-installed hooks (nil-safe no-ops
without a coordinator), never new `SessionPort` methods;
`OnEquipmentChanged` rebuilds the appearance block via the
session builder and stores it with `SetSyncAppearance`, so
equipment changes appear in the next sync frame. Walk-to
machinery (phase 9, `movement_queue.go`, additive only) ports
the minimal faithful subset of `MovementQueue.walkToTile`/
`walkToGroundItem`/`reachedGroundItem` + the `MovementTask`
closure: re-route throttle, fail-when-unreachable, resolution
on the cycle after arrival, exact-tile immediate action,
`ReachedObj` orthogonal adjacency only, and `RequestWalk`
cancelling a pending walk-to. Gaps, all commented at the
site: ungroundable chat messages on full/overflow/refusal
(the 12 TS-grounded text sites were wired through
`sendMessage` in phase 12; the rest stay silent with
comments because TS grounds no exact text or call site),
`forceAdd`, `getTotalValue`, bank interface flows /
`switchsItem` / `bank:*` events, `equipment:changed`,
`BonusManager.update`, weapon interface updates,
`equipment:weights` overrides, level-up messages/graphics
(SkillLevelUp plugin content, NOT STARTED),
skill/render/transformation animation overrides, displayed
equipment, skull overrides, `walkToEntity` (walk-to-object
was ported in phase 13, with the route event + reach
rectangle + repath rules; `walkToEntity` still NOT
STARTED), and the destroy-item widget flow. Bank loading has no
`withoutLimit`: a save holding more than the player's space
loads only what fits (TS loads whole).

Skills shared handlers + XP sources (phase 20, `skill_hooks.go`,
`skillmeta.go`, `skills.go`, `internal/plugins/skills.go`,
`internal/plugins/skillactions`, `cmd/server/skillswiring.go`):
`AddExperience` consults the `onCanGainExperience` gate first
(deny returns before any send, per TS order) and applies
`rate = worldRate * gateMultiplier` when multipliers apply,
with the world rate set once at boot from world.json
`experienceMultiplier` (default 1, invalid values ignored);
the level-up and experience-gained emits fire through the
game-side `SkillsHooks` seam with the two different
experience values TS sends (landed post-cap delta vs
post-rate tenths amount); the `skills:experience-gained`,
`skills:current-level-changed`, and `skills:restore` custom
events fire through `Player.EmitCustomEvent`, with the
restore read-back rule applied. Payload convention, mixed
by necessity: the experience-gained and current-level-
changed payloads are emitted as VALUES (the
interface-state precedent), while the restore payload is
emitted as a POINTER (`*SkillsRestorePayload`) so handler
mutation is visible to the read-back — handlers for
`skills:restore` must type-assert the pointer form. The
skill slot (`GetSkill`/`SetSkill`) plus `StartSkillable`/
`StopSkillable` are ported; `walkToReset` and the Drop/Equip
listeners call `StopSkillable` and are live now that the
slot exists (their comments were updated at phase 20
integration);
`setLevel`'s Wilderness + equipment-requirements guards run
with TS refusal text plus `DeactivatePrayers`, but the
rights bypasses are not applied (no live rights field) and
vengeance / `BonusManager` / `WeaponInterfaceManager` stay
gaps; skill metadata (names, tab buttons, chatbox
interfaces, client ids) is ported for future content.
`pressedSkill` is DEAD CODE in TS (zero callers in the
whole tree) and is deliberately NOT ported. The
`SkillActions` helper ports `SkillActions.js` exactly
(`pauseForLevelUp` with identity-checked resume/cancel,
`actionInterval` with the post-content tool saving and the
floor of 1). The exp-drop is a grounded TS NO-OP at
`bfd81e3`: `sendExpDrop` hands a `PacketBuilder(116)` to the
empty `PlayerSession.write()`, no native encoder exists in
`ClientProtocol.ts`, and legacy opcode 116 collides with
`WIDGET_SET_ROTATE_SPEED` (fixed length 8) — so Go mirrors
it with a layout-only `EncodeExpDrop` (never framed/sent)
and a `Session.SendExpDrop` that builds the layout and
discards it; the hook seam still fires at the TS position,
and live XP display travels on the skills delta packets.
Remaining gaps: SkillLevelUp feedback content, the
`CreationMenu` clear in `stopSkillable` (no `CreationMenu`
type), the core `skills:action-interval` emit site (it rides
the decode-drop MagicOnItem listener, so the event fires
only when content calls the helper), `setLevel`'s
vengeance/`BonusManager`/weapon-interface calls, and the
Emotes/TeleportHandler/MagicOnItem/SecondGroundItem
`stopSkillable` call sites (no Go equivalent — do not
invent them). No skilling content grants XP yet: combat
gains drive the gate/rate/emits in production until skill
ports land, piece by piece.

Mobility gates (phase 7 audit, extended phase 15, verified
against `MovementQueue.ts:337-376` and the `Mobility` class
at 1969-2024): `blockMovement` -> INVALID is implemented
(pre-existing, intact, pinned by `TestMobilityGate`); the
FREEZE timer -> FROZEN_SPELL and STUN timer -> STUNNED gates
are implemented since phase 15 (the `TimerRepository` now
exists; the STUN refusal line "You're stunned!" sends
through `sendTypedMessage`, the FROZEN_SPELL refusal sends
nothing, exactly as TS does), including the frozen-object
exception. Every other gate is a gap, because its state
does not exist in Go: needs-placement -> INVALID (the field
exists but no production code ever sets it — TS setters are
unported teleport/login paths — so consulting it would be
dead behavior); force movement -> INVALID (no `ForceMovement`
system); trading/duel button delay -> BUSY and duel
NO_MOVEMENT -> DUEL_MOVEMENT_DISABLED (no trading/duelling).
The combat animation stall -> ANIMATION_STALL gate IS ported
(phase 16: `Combat.IsAnimationStalled`, full stalls only, via
the movement queue's combat-owner assertion).
`Mobility` itself is not ported (with the implemented gates
it could only answer MOBILE-or-blocked-or-frozen-or-stunned,
which `canMove` already does), and the busy/duel refusal
lines stay unwired: no gate state exists to trigger them.

Gaps, all documented at the site: dynamic occupancy degenerates
to false (no occupancy systems). Template
regions, `MapRegionReplacementManager`, and boats/sailing
are DONE since phase 21 (see the sailing/instancing notes
below). NOT STARTED: NPC
subclasses, persistence hooks, ServerPerf/diagnostics. `Player.Process`
drains input, lands the hit queue, ticks timers, then runs the
movement queue with the combat pre/post-movement phases, the
aggression pass, and area processing, in TS order;
`NPC.Process` runs the TS phase order (hit queue, timers,
coordinator, combat pre/post-movement gated on pending work,
following, interaction clearing, areas).
`TurnHandler`
is installed by the wired server (phase 2): it decodes
WALK/MOVE_GAMECLICK into `MovementRequest` and invokes
`Player.OnMovementRequest`, which pathfinds and enqueues
(phase 4); all other turn opcodes go to `listeners.Handle`
(phase 6), which since phase 16 implements the equip/drop/
switch-slot/item-action/pickup/chat/command/object-action/
item-on-object/NPC-option listeners (incl. the combat attack
option) plus player attack option 1, and drops the rest with
named reasons (see the per-listener table).

NPC drivers + combat (phase 16): `NPCMovementCoordinator`
(HOME/AWAY/RETREATING, wander roll 0.26, Chebyshev radius,
radius-0 stationary rule, walk-home routing through a lazily
allocated `RouteFinder`); `NpcAggression` + `AggressionTolerance`
(two 10-tile centres, 1000-tick cap, combat-level rule,
single/multi engagement, melee/ranged/magic attack
distances); the respawn scheduler (definition delay, default
25, 0 disables, clone lineage, unique claims); following/
facing/interaction with dialogue-hold and scripted-movement
guards; `NPC.Process` in TS phase order. Combat:
`Combat` (target/attacker/hit queue/attack cycles,
pre/post-movement phases, cycle guards), `CombatFactory`
(exact accuracy/max-hit formulas incl. prayer chains and
protection terms, hit resolution with combat XP per
`CombatFactory.ts:1181-1225` — `OSRS_DAMAGE_XP` 4, HP share
(dmg*4)/3), melee/ranged/magic methods, the hit queue (rolls
at construction, reveal at cycle+delay, NPC +1/player +0),
death state machines (players respawn after 4 ticks with
"Oh dear, you are dead!", HP restored, no teleport, no item
loss; NPCs dispatch after death ticks then respawn and leave
the world at the remove point (phase 26: the corpse-removal
half was missing until then — the respawn was scheduled but
the dead NPC stayed registered; `SetNpcRemover` seam,
installed by `InstallNpcRespawnWiring`, regression-tested);
the NPC death event fires only with a killer), `PrayerHandler`
state/drain with the combat-facing protection surface,
specials registry (core never drains; restore +10/50 ticks),
and the combat-method provider registry content consults.
Drops are NOT rolled by core: no `npc-drops:roll` exists in
TS core — drops are plugin content listening to `onNpcDeath`,
and Go dispatches `CombatDeathEvent` through the hook seam.
Phase 50 ported that plugin content (`internal/content/npcdrops`,
1,106 tables) — core still rolls nothing; see the phase-50 paragraph
and gap 33.
Save split: `specPercentage` is owned (restore + snapshot);
`fightType` is owned since phase 30 (login restore via
`applyEntryFightType`, snapshot writes the live fight type,
`persist.OwnedState`); `autocastSpellId` is owned since phase
27. Deliberate deviations, all commented at the
site: provider matching by `npc.ID` only (no `RealID` on Go
NPCs); barrage detection is `SpellRadius() > 0` (TS also
requires the Ancient spellbook); autocast-active is
`AutoCastSpell() != nil` (TS also checks weapon capability);
ranged data is ported since phase 26 (resolver registered in
production; see the ranged notes below); no animations; combat
projectile producers exist for ranged shots since phase 26
(melee/magic producers still NOT STARTED — the phase-21
senders exist; combat calls them only from the ranged method);
no EquipmentEffects, poison/venom, or skulls; ammo floor drops
spawn after the projectile's flight time since phase 73
(the slot still pays on the firing tick; TS specials paying
with delay 0 drop instantly there, Go specials ride the
ranged method and delay — accepted, noted in gap 57); same-Z only
(cross-floor degenerate; sailing/private-area terms are
live since phase 21 for visibility and movement).

Timers (phase 15, `timers.go`): `TimerRepository` + `Timer`
+ `TimerKey` port `util/timers/` exactly — a per-`Mobile`
lazy map of countdowns, all 13 repository methods
(`Register`/`RegisterTimerKey`/`Left`/`WillEndIn`/
`GetTicks`/`Registers`/`ExtendOrRegister`/`AddOrSet`/
`Cancel`/`Process`/`Has`/`HasActive`/`Timers`), the 11
`TimerKey` singletons with the TS default-ticks shape (10
with undefined ticks, `BOT_WAIT_FOR_PLAYERS` with 300), and
the tick rule (decrement while > 0, never below 0, the entry
stays at 0). `ProcessTimers` runs in the TS phase position:
`Player.Process` right after the combat-hits phase and
before movement, `NPC.Process` at its TS position. There is
no callback and no `PluginApi` surface: content polls the
repository through `Mobile.GetTimers()` on event payloads,
as TS content does. Timers are SESSION-ONLY: `PlayerSave`
holds no timer state (verified by grep — the five scalar
save fields like `skullTimer` belong to separate systems),
so nothing persists and no save fields were added. The one
documented deviation: `Timers()` returns a snapshot copy,
not the live map (the TS `getTimers` map is mutable by
reference; the copy is the concurrency-safe reading).

Areas (phase 15, `area.go` + `areamanager.go` +
`boundary.go` + `wilderness.go`): gameplay areas are a
DIFFERENT system from the phase-8 music areas (RLE grids in
JSON) and share nothing with them except the music block's
`getMusicTrack` question. Areas are CODE-REGISTERED via
`registerArea` — no data files, no built-in areas in core,
no loader. `Area` is a concrete struct with hook fields
(`PostEnterHook`/`PostLeaveHook`/`ProcessHook`/
`MusicTrackHook`), not an interface + embedded base, because
TS membership tests depend on object identity. `Boundary`
ports the inclusive rectangle + loose height equality (a
height-less boundary matches nothing — callers must pass
the plane). `AreaManager` ports the bucketed search index
(64-tile buckets, max 1024, registration-order fallback
merge), the per-actor hints, and the `Process` membership
evaluation: it runs from `Player.Process` after movement
(with the TS bot downsampling — bots process every 3rd tick
while idle) and from `NPC.Process` at its TS position, and
the multi-icon update inside it preserves the TS stale-area
subtlety (the icon clears one tick after leaving, because
`setArea` runs after the multi-icon block). The multi-icon
itself is `sendVarbit(4605, 0|1)` (opcode 42), change-
detected, with the unset sentinel sending on the first
tick. On removal, players leave their area with
`logout=true` through the isolating caller (a throwing
leave is logged, never fatal); NPCs never leave on removal,
as in TS; hints are forgotten explicitly (Go has no
`WeakMap`). `Wilderness` ports the static helpers over the
world zone boundaries (`LEVELLED_AREAS` strips, `levelAt`,
`isPvpArea`, `isInLocation`, `isIn`, `isMulti`,
`intersectsArea`, `isInSafeBuilding` with the real
`isUnderRoof` check, named `setLevelSource`); `f2p` zones
are excluded from the boundary source, as in TS.
`PrivateArea`/`TemplatedInstanceArea` instancing and the
`getAreaManager` query surface are DONE since phase 21
(see below). Gap remaining:
`MovementQueue.syncWildernessStateForMovedPlayer`
(wilderness level + "Attack" option on movement — unported,
flagged by the phase-15 area work). The walk-to sweep runs
after `process_players`, so an arrival resolving in the
sweep sees its area update on the next tick (a structural
consequence of the existing phase order, documented at the
site).

Sailing + private areas + template regions (phase 21,
`private_area.go` + `templated_instance_area.go` +
`template_region.go` + `map_region_replacement.go` +
`sailing*.go` + `boat*.go` + `world_entity_sync.go`):
`PrivateArea` embeds `*Area` with an entity list, a clip
store, destroy-on-empty, and the `private-area:entered`
custom event for players; `TemplatedInstanceArea` ports the
chunk grid (420 slots, 6x70, stride 28), chunk packing/
rotation, the scene palette, clip-grid build with the +1
ring, template-object lookup, and the instance source tile;
`TemplateRegion` ports the decode-once region decoding over
the cache maps; `MapRegionReplacementManager` ports replace/
get/remove, packet building (uncompressed + zlib fallback),
`.pack` parsing, and the visible-replacement sends — it is
LIVE upstream (`sendClientPacket`), not a no-op mirror.
`Sailing` ports `initialize()` idempotence, the type/dock
registries, `giveBoat`, boarding/disembark/guest rules, the
`LOST_AT_SEA` text, the `sailing:*` custom events, and the
login/logout calls in TS order; `BoatManager` ports spawn/
dispose, deck-loc CRUD, root location, deck-tile projection,
the sync-area rule, steering, `isSailable`, teleport, and
the per-tick boat process; `BoatDeckArea` is a 104x104
private area with walkable/solid sets; `WorldEntitySync`
ports the per-viewer flush (view distance 32, max 8 boats /
4 new per tick, no respawn on the despawn tick). Sailing
state is OWNED save state (normalized on entry, rebuilt on
snapshot); private areas, template instances, and boats are
session-only (TS `PlayerSave` holds no such fields). Clip
reads/writes thread the actor's private area at the same
layer TS does (explicit `privateArea` argument everywhere);
visibility buckets, NPC sorting, and movement routing use
root locations and the sync-area filter; the 6th
`walkToReset` site (boat-deck projected NPCs) is live, and
helm steering runs first inside the movement request, in TS
order. Scoping rule, fixed after the race detector caught
it: the boat manager and the Sailing runtime are scoped to
the world/hub that owns them — NO process-wide globals,
because engine ticks run in goroutines that outlive
`Engine.Stop` and every-tick global reads race the next
server's initialization. Gaps: the `viewedArea` term in
object sync (area objects sync as main-world objects,
template objects not at all); the `sceneTile` root-location
term (only the music tile is root-aware); deck-object
interaction lookup; destroy-hook splicing (pending NPCs
cannot be removed from the world's add queue, instance
ground items have no area field); `MovePlayerTo` does not
clear following/interaction (half of TS `notifyTeleport`);
the sailing SKILL and Construction POH content are plugin
content, NOT STARTED.

Sounds + projectiles + graphics (phase 21, `sounds.go` +
`projectile.go` + the session senders): `Sound` ports the
constructor argument order and all 161 named statics
(153 + 8 aliases, declaration-order first-wins id
resolution) with `resolveKnownSound`/`knownSoundNames`;
`Sounds` ports `sendSound`, `sendSoundEffect`,
`playAreaSoundAt`, and `playAreaSound` (radius clamped
0..31, broadcast radius `max(15, radius+1)`, same-plane
check, area-pointer matching, bot guard, `exclude`);
`Projectile` ports `createProjectile` + `sendProjectile`
(centre/flight-distance/arrival math, broadcast to viewers
with the area + plane + range gates). The senders port
`PacketSender` exactly, including the dropped volume
argument in `sendSoundEffect`, the forced loop count in
`sendSound`, the track-first jingle send, the projectile
end-cycle fallback + actor lock-on mapping, and all 11
camera senders (stateless — camera state + restore are NOT
STARTED); `sendNpcSpotAnimationSpecific` is the FIRST
producer of the phase-8 NPC-effects queue. Every encoder is
live upstream (all reached via `sendClientPacket`); no
no-op mirrors in this phase. Gaps: combat projectile
producers (combat never calls the senders); the
equipment/NPC-combat sound picker call sites (zero call
sites exist); the `Graphic` class + its Core surface;
camera state (`cameraState`, `getCameraState`,
`restoreCameraState`); `setCurrentMusicTrack`/
`noteSongSent`; the pre-existing `combat_ranged.go`
projectile-flight divergence (unexported duplicates of the
`Projectile` methods with a subtle even-size difference)
is untouched, pending grounding.

Spawns (phase 6, `spawns.go`): `SpawnNPCs` applies loaded
`NpcSpawn` records eagerly via `QueueAddNPC` (picked up on the
first tick), each with `Visible = true` (the TS field default,
`NPC.ts:167`), hitpoints from the full TS chain (JSON
monsters-dump override > cache `NpcType.hitpoints` if > 0 > 10,
clamped to >= 10), and facing from the spawn record; no
movement queue, drivers, or hooks are attached — spawned NPCs
are static. `SpawnObjects`/`SpawnObjectRemovals` register/
deregister through the object registry (phase 13, see the
Objects paragraph below): spawned objects block movement
AND are visible to clients through the loc encoders. TS
defers most spawns per-region near players
(`pendingByRegion`, lineage); the Go port spawns eagerly
and deferred activation is NOT STARTED. Duplicates are
kept, as TS stacks spawns. `WanderRadius` is stored but unused
(no drivers).

Objects (phase 13, `objects.go` + `session/objects.go` +
`protocol/loc.go` + `cmd/server` object wiring): the
`GameObject`/`MapObjects`/`ObjectManager` two-register model
— the tile map (shared ownerless non-instanced objects incl.
map originals) plus the world list with by-tile/by-region
indexes (runtime objects only; map originals are skipped
unless instanced) plus the explicit player-keyed owner map
(TS uses a `WeakMap`; Go cleans up via `DiscardPlayer` on
player removal). `Register`/`Deregister` port the TS
replacement/removal/clipping interplay (same-type predecessor
replacement, removed-list splice, `MarkBaseMap`); `Find` ports
the `getPrivateArea` lookup (owner-first variant-resolved
branch, raw `get`, shared-tile variant scan, bridge-tile z-1
fallback, final forPlayer-null guard, developer notice via
the carried-save rights seam); variant resolution reuses the
Phase 12 `forPlayer` seam with the nil-var degradation
(default transform; the per-player vars seam is unwired —
a phase 18 gap, see the interface notes). Region-load
population imports cache-map placements lazily on lookup as
map-original `GameObject`s (tile map only, no clipping
re-applied, no deltas; reloads drop + re-import; the
replay removed-skip is ported). Deltas are collected per
tick (TS sends synchronously inside `perform()`; Go batches
for the flush layer, ground-items precedent — a spawn+
despawn in one tick reaches the client as two ordered
frames). The per-session sync ports `onRegionChange`
ordering (missed removals, removed-objects removals before
additions, hidden removals, region scan, raw owner sends),
shown/missed-removal/hidden tracking, and the delta fan-out
gated by `IsTileInScene`; the loc encoders (add/change 134,
del 135, anim 136, merge 138) carry absolute world tiles.
No object state persists (runtime-only, re-derived from
`object-spawns.json` at boot; shutdown runs
`removePluginObjects` after the saves). Gaps, all commented
at the site: `ReplaceInPlace` emits no removal delta for the
outgoing loc (no missed-removal for away players until the
session shown-state feeds it back); `spawnedBy` is stamped
by the caller, not by a plugin context (content must call
`SetSpawnedBy` or shutdown cleanup will not recognize its
objects); merge/animation encoders have no producers
(`Player.mergeObject` is agility content,
`GameObject.performAnimation` needs the fan-out seam);
`getDefinition`/`performAnimation`/`performGraphic` not
ported; private-area branches degenerate (no areas);
`wasRemovedOnLoad`/`loadRemovals` bookkeeping NOT STARTED;
region-reload runtime-clipping restore omitted
(pre-existing `ReloadRegion` behavior); owner objects are
excluded from `InScene` (no double-send; TS double-sends,
no client-visible difference).

Dialogue (phase 14, `dialogue_manager.go` /
`dialogue_entries.go` / `dialogue_builders.go` /
`dialogue_expression.go` / `transcript.go` /
`transcript_steps.go` / `multi_chatbox_prompt.go` +
`protocol/dialogue_encode.go` + `session/dialogue_sender.go`
+ `cmd/server` dialogue wiring): the `DialogueManager`
state machine (chains, owner scoping, `handleResume` /
`handleOption` with the 1-based child-index quirk, `reset`
without interface removal) with all 8 entry types (NPC,
player, statement, item/double-item statement, option,
action, multi-NPC) and the 30-value expression set, sending
through the `DialogueSender` seam (the session implements
it: chatbox mount/close frames, chat-text frames, mesbox
lines, head/animation/string/script/flags sends, chatbox
owner scoping). The transcript playback engine ports the
NpcDialogues plugin's `startDialogue`/`run`/`presentMenu`
as an engine-adjacent built-in system (the Phase 6
NpcSpawns precedent): page/variant resolution with
predecessor + name/alias fallback, `[player name]` and
gendered `[.../...]` substitutions, conditions, jumps
(MAX_JUMPS 100), random alternatives, overhead shouts
(2-tick continuation), menus with 5-option pagination,
the placeholder line, and the `npc-dialogue:line/action/
choice/hook/menu/condition` custom events. Menus present
through the `MultiChatboxPrompt` registry (the port of
`sendMultiChatboxPrompt`: 10-minute TTL, ownership checks
against manager activity + the mounted chatbox group,
Cancel padding, callback error isolation), and the
dialogue_continue dispatch checks the registry before the
manager, as TS `emitInterfaceActionClick` does. Dialogue
state is session-only (the manager lives on the player
field initializer; zero references in `PlayerSave`) — no
owned save fields. Gaps, all commented at the site:
`StatementLineHeight` uses the no-cache branch only (full
ChatTextLayout NOT STARTED); no FrameUpdater (every
SendString sends); no `closeChatboxFor` equivalent
(cancel checks ownership itself, then removes unscoped);
`presentOwned` degenerates to unscoped presentation;
NPC transforms unported (base definitions only); the
static-binding registry (`registerPluginInteraction`) has
no Go equivalent; shop steps DONE since phase 17
(`FindShops`/`OpenShop` wired to the ShopManager);
`dialogue-types.json`
unloaded (pet content); retired-NPC successors empty
(plugin-private data, no approved read path).

Shops + trading (phase 17, `shop_*.go`, `trading.go`,
`duelling.go`, `secondstimer.go`, `examine_price.go` +
`protocol/shop.go` + `protocol/trade.go` + the
`cmd/server` shop wiring): `ShopManager` ports the TS shop
system — definitions converted field-for-field from the
loaded `ShopDefinition`s in TS load order, with the
`onCanStockItem` veto firing per stock entry at load time
(before `Load`, since the hub loads first); stock with
initial amounts, the TS restock pass timing (once per tick
while the pending flag is set, stopping on the pass after
balance), and player-sold stock handling; pricing in
float64 as TS (rated buy/sell, legacy sell at
`floor(price x 0.85)`, price <= 1 pays in full, specialist
buyback, per-item price overrides winning for buying
only); currencies (coins/blood-money fallbacks, points via
the `shop:points` attribute, content-registered currencies
through the hub registry); and access rules (members
gating via the definition, the `onCanShop` gate). Shop
flows: NPC Trade-option dispatch (the static shop step
first, then the interaction emit), dialogue `open_shop`
steps, the shop widget frames (groups 300/301: value/buy/
sell/x actions, quantity modes), buy/sell transactions
with inventory/coins checks and TS-exact refusal text,
and close behavior (explicit close on interface loss and
departure; auto-close on movement/logout/death through the
phase 18 runtime). `Trading` ports the TS trade system: the six-state machine
(requested/trade/accepted/confirm/accepted-confirm),
request/acceptance with the 2s request delay and mutual
initiation, the 28-slot offer container, offer/remove with
the `trade:item-eligibility` event, both accept stages
with the accept-delay rule (varbit 13130, live through the
phase 18 varp store), decline/close with offered-item return
or ground fallback, completion transfer with the
`ReceiverCanHold` re-check, the mirrored
`trade-completed` emit, and the post-trade save. Trade
gates: movement/combat/prayer gates read the
Trading-derived status, and the WORLD_INTERACTIONS
TRADING-status preamble drop degenerates to the busy gate
(same observable outcome). `Duelling` ports the shared
state only (8 states, 23 rules, live 28-length rules
slice); Duel Arena gameplay/staking is plugin content, NOT
STARTED. The duel-order shuffle exception in
`shufflePlayerProcessOrder` is implemented (duelling
players keep their slots). Save/state: shop stock is
runtime-only (rebuilt every boot); the only shop save
state is the `shop:points` and `shop:quantity-mode`
attributes, and trades persist only through the escrow
fold (offered items folded back into the inventory at
save time) plus the post-trade save. Gaps, all commented
at the site: no sound system; `canTrade` calls
`area.CanTrade` directly
(panics propagate; TS catches); no `FrameUpdater` clear;
walk-to-entity (ported for the trade request) lacks
facing, unreachable-NPC, pre-step pursuit, and
projected-NPC/boat handling; the Grand Exchange
marketplace is NOT STARTED (plugin content needing
milestone 8; the GE-value accessors ARE ported and feed
shop pricing, trade value sums, and the examine price
line). The phase 17 gaps that the phase 18 runtime closed:
the examine price line is live (the settings gate reads
the varp store), the trade accept-delay triggers (varbit
13130), and buy/sell-X prompts round-trip through the
entered-amount listener.

Interface runtime (phase 18, `game/interface_state.go` +
`enteredaction.go`, `session/interface_state.go` +
`interface_sender.go` + `varps.go`, `definition/layouts_open.go`,
`listeners/interfaceaction.go` + `prompts.go`, `plugins/
interfaces.go`, `cmd/server` wiring): the TS interface system
as core defines it. Per-player state: `Player.interfaceId`
(-1 default) with `SetInterfaceId` emitting
`interface:closed`/`interface:changed` custom events, and the
close gate (`closeInterruptibleInterfaces` semantics: an
interface closes only while the player can move). The sender
side tracks mounted sub-interfaces, chatbox group/owner, and
the gameframe root, with the full `PacketSender` surface
(`sendSubInterface`/`closeSubInterface`, `sendInterface`,
`sendChatboxInterface`, `sendTabInterface`,
`sendSidebarInterface`, `sendInterfaceSet`,
`sendWalkableInterface`, `sendInterfaceRemoval`,
`closeInterface`, and the TS-order `resetInterfaceState`,
which also resets the dialogue manager). Layouts open through
`OpenLayout` on all 7 surfaces with the TS errors, on the
phase 6 layouts loader; validated read-only against the real
definitions dir (all 38 layouts open). Close triggers:
movement (the WORLD_INTERACTIONS move preamble, gated on
`CanMove`), logout (removal before the logout hooks, TS
`Player.onLogout` order), and death. Action dispatch: the
opcode handle with the dead/busy/teleport gates and the
BUSY_MESSAGE refusal, the MultiChatboxPrompt check first
(slot-preferred-over-action, closing the phase 14 slot-form
gap), then the hub emit; the shop widget branch (groups
300/301) is unchanged. Entered-amount/syntax prompts: the
holder actions with accept/cancel, the opcode 192/193/194
answers, the abort frame (opcode 123), and the run-client-
script prompts (scripts 108/110); shop buy/sell-X arms the
amount action. The live varp/varbit store is the
`PacketSender` form: per-player map with change detection,
insertion-order replay, varbit packing over cache
`VarBitType` defs (int32 semantics, endBit inclusive), and
`sendConfig`/`sendVarbit`/`sendToggle`/`sendVarpLong`;
`getVarbit` on an unknown id returns 0 and `sendVarbit`
sends the frame without recording, mirroring TS. The store
unblocks the phase 12/17 gaps: the examine price line reads
the settings gate, the trade accept-delay reads varbit 13130,
and the multi-icon send routes through `SendVarbit(4605)`.
Save/state: nothing persists — `PlayerSave` has no
varp/varc/interface/prompt fields (grep-verified), so varps,
interface id, and prompt actions are session-only and no
owned fields were added. Gaps, all commented at the site:
`VarManager` transform plumbing is NOT STARTED (zero core
instantiations in TS — it is not the live store);
`registerCustomInterface` is NOT STARTED (needs the HTTP
ContentApi endpoint; the Go transport is WS-only); bank
interface flows are plugin content (no core bank listener
exists in TS; `endBankSearch` is a no-op — the Go Bank holds
no search state); the per-player vars seam (`forPlayer`
var resolution) is unwired; bootstrap/music/dialogue-unclamp
varp sends bypass the store; `emitButtonClick` fallback,
animation-stall hold, bank/prayer/combat/spell widget
branches, and spell-on-item routes are gaps; the IF_CLOSE
nothing-open branch is a TS TODO; the teleport gate
degenerates to pass (no teleporting state); audio-setting
application from `varp_transmit` is NOT STARTED (the login
replay of the carried audio settings IS wired).

Clans/social (phase 19, `game/relations.go` + `names.go` +
`socialpacket.go`, `protocol/social.go` + social decoders,
`session/social_sender.go`, `listeners/social.go`,
`plugins/hooks.go` social variants, `cmd/server`
social wiring): the TS social system as core defines it —
and core defines less than the name suggests. `PlayerRelations`
is ported whole: friend/ignore lists as int64 name-hashes
(caps 200/100), friend ranks, friends-chat channel name /
last owner / entry-talk-kick ranks, private-chat status +
public/trade modes with TS clamping, the presence/PM/public-
chat gates, `updateLists`, add/delete with TS-verbatim
refusal text, `message()` PM delivery, `onLogin` sends, and
the private-message id counter. The `Misc` name functions
relations needs (`longToString`, `formatName`/`fixName`) are
ported in the game layer; `stringToLongBigInt` already
existed as `session.NameToLong`. Dispatch decodes the five
social opcodes (181/196/197/198/199) plus the CHAT clan and
friends-chat kinds and emits all 8 `PluginSocialPacketEvent`
variants to the hub — and takes no further action, exactly
as TS dispatches them (`NetworkBuilder.ts:894-911`): there
is no core default social handling, so production
add-friend/PM/filter behavior awaits the FriendsList content
port (the smoke probe played that role in miniature). The
chat gate is live: `CanReceivePublicChatFrom` reads lists +
modes, closing the phase 12 degeneration. Save/state:
friends/ignores/ranks/channel fields are owned (see the
persistence notes); chat modes + the private-message id are
session-only (`PlayerSave` has no such fields — modes persist
in TS only through the plugin's `chat.filters` attribute).
Logout calls `updateLists(false)` in TS `onLogout` order
(after the logout hooks, before the save); the login
`onLogin` sends are exposed but NOT wired by core (TS: the
FriendsList plugin calls them). Two findings, both verified
against TS: (1) the legacy friend/ignore presence sends
(opcodes 50/51/214/215/221) are no-ops in Go because they are
no-ops in TS — `PlayerSession.write` is an empty method
upstream, and live presence travels in the friends-chat
snapshot (opcode 121), which content sends; the snapshot +
clan encoders (121/124-128) are ported with no producers.
(2) TS `Misc.textUnpack` is broken at this commit
(`parseInt` of a letter is NaN, so it returns NULs); Go
ports the intended nibble/table algorithm `textPack`
inverts, a documented deviation with no live TS caller to
diverge from (`message()` has zero callers upstream).
`onFriendAdd`/`onFriendRemove` stay table-only: zero emit
call sites exist in TS core or plugins. Gaps: friends-chat
channels + the clan system (plugin content, NOT ported),
snapshot sending (content's job — no raw-byte content send
path exists on `*game.Player`), the sender-side PM echo
(`private_out`), `chat.filters` attribute persistence
(content's `persistAttribute`), and Core exposure of the
clan encoders (table-only: the signatures would force a
plugins→protocol edge and leak wire structs into content,
and no TS content calls them through `core`).

Ground items (phase 8, `grounditems.go` + `session/grounditems.go`
+ `protocol/grounditems.go`): `GroundItemManager` ports
`ItemOnGroundManager`/`ItemOnGround` — every item is a stack
with an owner, a reveal cycle, and a despawn cycle. Timings,
all verified against the TS source: owner-only for the first
100 ticks (`PUBLIC_REVEAL_DELAY`), then visible to everyone;
despawn 300 ticks after the drop (`DESPAWN_DELAY`); respawn
timers re-create static spawns through one-shot `TaskManager`
tasks; stack merging combines same-item stacks at the same
tile up to `MAX_STACK_AMOUNT` (0x7fffffff) and keeps the
earlier reveal/despawn cycles. The manager runs on the tick
through the `World.Hooks.GroundItems` hook (the phase 6 stub
is now wired); its seams (`GroundItemManagerConfig`: Players,
Sender, Scheduler, Cycle, Stackable, TradeableDropable) keep
`game` free of `session`/`protocol` imports, and the
`cmd/server` adapter supplies them. Per-session sync
(`GroundItemSync`) sends a full snapshot on region/level
change (chunks of 1927 stacks per packet, serial-tracked),
view-gated to 64 tiles (Chebyshev, same plane), plus deltas
for create/alter/remove events collected during the tick.
Static spawns from the phase 6 ground-items loader are
applied at boot through `applyGroundItemSpawns` (respawn 0 =
static, never despawns; `respawn` counts seconds in the JSON
and is converted to ticks). Pickup and drop flows were
implemented in phase 9 (see the per-listener table): dropping
registers a stack through the manager with owner/reveal/
despawn cycles, picking up walks to the stack and transfers
it to the inventory with capacity/merge semantics; both are
live-verified. Verified live: near/far visibility, region-
change resends, and the 64-tile exclusion (see "What was
verified").

### Persist (`internal/persist`) — PARTIAL

Ported and tested: `HashPassword`/`CheckPassword` (scrypt +
legacy plaintext fallback + timing-safe compare),
`TokenEntry`/`HashToken`/`NewToken`/`VerifyAndRotate` (stored
shape `{hash, previousHash?, lastUsed}` exactly as TS),
`Accounts` (full method set, tombstones, whole-file writes),
`DisplayNames` (ownership/hold rules), `Punishment` (four txt
lists, verbatim parsing), `Profile`/`StorageKey`,
`PlayerSave` (every TS field represented with identical JSON
names; `fightType`/`sailing`/attribute values verbatim via
`json.RawMessage`; unknown keys preserved), `SaveStore` +
`MemoryStore` + `JSONFileStore` (atomic write + fsync, validation
mirroring `validateSerializedSave`). A save written by
`JSONFileStore` was verified to parse under the TS reviver in
Node. Phase 5 added the apply/from-player merge (`apply.go`):
`OwnedState`/`WithOwned` (deep-clone merge onto the loaded save),
`SanitizeAppearance`, legacy-field/attribute migration
(`MigrateForEntry`), `Unmake`, `NewCharacterSave`, and the
load-time legacy button-indexed skill unmapping in `store.go`.
Owned-vs-preserved split (the Go player owns only what it can
hold): snapshots overwrite position, running, `runEnergy`
(phase 7: the live units/100, per `PlayerSave.ts:762`
`fromPlayer`; entry loads it per `PlayerSave.ts:654`
`applyToPlayer` via `setRunEnergy` semantics,
`floor(percent*100 + 1e-6)` clamped to 0..10,000, held in
`OwnedState.RunEnergyUnits`), and since phase 9 the live
inventory, equipment, appearance (sanitized on write, per
`fromPlayer`), skills (cloned arrays), and banks (tabs 0–9
via `getValidItems()`, search tab skipped, per
`fromPlayer`; entry loads them per `applyToPlayer`:
`setItems` for inventory/equipment, sanitized appearance,
`setSkills`, banks through `add` for tabs present in the
map), and since phase 11 the live attributes (see below) —
with nil-means-preserve semantics in `WithOwned`, so
a nil slice/map (or all-nil skill arrays, or a nil attribute
map) leaves the carried value untouched. Also overwritten:
`teleblockTimer` (always 0, as TS `fromPlayer` does); the
password hash is overwritten at entry from the pending
login; everything else — displayName, rights, spellbook,
fightType, autocast, timers, quick prayers,
flags, `Extra` — is preserved
verbatim, including unknown keys. Since phase 21 the
sailing state is owned too (entry normalizes + loads it
into live state in `applyToPlayer` order; snapshots rebuild
it from live state in `fromPlayer` order; a nil live state
preserves the carried value). Since phase 19 the
friends/ignores/friend-ranks/friends-chat channel fields
are owned too (entry loads them into live relations in
`applyToPlayer` order; snapshots rebuild them from live
relations in `fromPlayer` order, normalized to positive
unique stringified hashes capped at 200/100; a save that
omits the channel rank fields loads the TS getter defaults
−1/−1/2). The trade-escrow
fold in `fromPlayer` is ported since phase 17
(`persist.FoldTradeEscrow`: offered items fold back into
the inventory at save time; overflow skips the save).
Phase 11 added the persistent-attribute registry
(`attributes.go`): the process-global persistent-key set +
default map mirroring the `PlayerSave` statics
(`PlayerSave.ts:52-101`), seeded with the 26 core keys
(22 legacy-field values + `npc-aggression:tolerance`,
`creation-menu:last-item`, `login:tokens`,
`combat:style-by-category`) and 8 core defaults, extended
at boot by `persistAttribute` registrations
(`PersistAttribute`: TS key validation, `cloneAttribute`
JSON-compatibility rules, defaults stored as canonical
JSON, insertion order kept). Entry loads only persistent
keys present in the (migrated) save, then fills missing
defaults (`applyToPlayer` order; new accounts get defaults
only); snapshots rebuild attributes from scratch from the
live persistent keys minus default-equal values
(`fromPlayer` order) — so a snapshot DROPS attribute keys
the live player does not hold under a registered key,
including unregistered keys the carried save held. This
replaces the pre-phase-11 preserved-verbatim behavior and
is TS-faithful, not a deviation. The kebab-case namespaced
key convention is convention-only: no enforcement exists
beyond `persistAttribute`'s own key validation, and the
scoped-settings "no declared key" warnings concern
pluginConfig keys, not attribute keys, and stay a gap.
Engine-consumed keys the TS content plugins register
(`appearance:pronouns` default -1, the three skin-unlock
keys default false, `client-layout-root` default 161,
`xp-drops:enabled` with no default) are registered at boot
in `cmd/server/attributewiring.go`, mirroring the
MakeOverMage/Settings registrations, so the engine's own
reads keep round-tripping; `client-layout317` and every
other content key stay unregistered until their content
port declares them.
Appearance is sanitized once at entry; `isSelectableKit` is
a clamp-only fallback (the kit table lives in the cache
layer this package cannot import — the same fallback TS uses
with no cache loaded). One known limit: a zero at a legacy
button index reads as absent, so hitpoints experience
exactly 0 loads as the default (1184). The SQLite
backend (`sqlite.go`, `modernc.org/sqlite` v1.57.0, pure Go, no
CGO — the newest release compatible with Go 1.25.1) implements
the TS `player_saves` + `player_save_history` schema with the
exact TS upsert, SHA-1 dedupe, gzip snapshots, and retention
pruning, reusing the JSON encoding and validation (byte-identical
JSON to `JSONFileStore`); writes are synchronous, as with
`JSONFileStore`. NOT STARTED: snapshot listing/restore, pending
restores, legacy JSON import, pid-file single-writer guard,
`requestSave` coalescing, offline admin ops
(`updateOffline`/`copyProfile`/`delete`/`changePassword`);
background 30 s last-played flush timer (callers must call
`Flush()`).

### Wiring (`cmd/server`) — PARTIAL

Boot order (config -> cache -> accounts/saves -> world/engine ->
HTTP+WS), flags (`--root`, `--port`, `--no-cache`, `--tick`,
`--save-backend`), graceful shutdown, and the login<->world
adapter are implemented and integration-tested (including a real
WebSocket round trip). The adapter installs the `TurnHandler`
(WALK/MOVE_GAMECLICK decode + movement-request hook, all other
turn opcodes to `listeners.Handle`), returns the turn-packet sink from `AddPlayer`, sends the LOGOUT_RESPONSE
packet before closing on accepted logout, and wires the
bootstrap's world-level facts (members flag, world-type label,
dev usernames) plus the process cycle. Boot-time definition
loading (phase 3): `buildServer` constructs the
`CacheDefinitions`/`CacheMaps`/`Gamevals` facades from the
ensured cache (see Cache notes), wires the XTEA keys into the
adapter (`XteaKey`, nil-safe) and the item-weight source into
`LoginDeps`, and closes the store on shutdown. Movement wiring (phase 4):
`buildServer` constructs the world's `RegionManager` from the
cache adapter (`regions_adapter.go`), selecting the new terrain
format at revision >= 209; with no cache the manager still
exists but loads nothing (all ground open). The per-tick
flush glue (phase 3, `syncsource.go`): `AddPlayer` attaches a
`FlushSource` snapshotter + the XTEA provider to each entering
session before queueing, so the first `FlushTick` already has a
view; snapshots carry the stored appearance block (or nil for
the session's default fallback) with the bootstrap-race dirty
guard. Save wiring (phase 5, `savewiring.go`): entering players
apply their save (position/running, migrated in place before
the bootstrap reads it; phase 9 also applies the live state
— run-energy units, inventory/equipment contents, sanitized
appearance, skills, pronouns/skin-unlock attributes, and
banks for tabs present in the map — through the
`ItemDefinitionSource` installed first thing on the player,
so stacking consults real definitions; phase 11 applies
the save's persistent attributes onto the live player in TS
login order — transient mobile/native attributes from the
handshake facts first, then the migrated save attributes
present under persistent keys, then registered defaults
for missing keys, then the live `login:tokens` attribute
from the folded pending tokens — with new accounts getting
defaults only; the phase 7/8
entry-time static weight and static Agility accessors are
gone, replaced by the live systems) or start from
a new-character save
(DEVELOPER rights for configured dev usernames, remembered-login
tokens folded for the primary only); the carried save is
registered on entry, activated only when the add-wait succeeds,
and written on disconnect (reason `"logout"`), by the Autosave
task (reason `"autosave"`, name-hash spread, max 10/tick), on
shutdown (reason `"shutdown"`, snapshotted on the tick goroutine
and written after the engine stops — failures log and shutdown
proceeds, a documented deviation from TS, which cancels shutdown
on save failure; at most one tick of movement can be lost
because the snapshot is taken in the first phase of the tick),
and on tick errors (reason `"tick-error"`); snapshots rebuild
the attribute map from live state (phase 11: persistent keys
held live, default-equal values stripped; a non-JSON-compatible
live value fails that player's save with per-player recovery,
as the TS `cloneAttribute` throw fails `fromPlayer`); writes are
synchronous on the tick goroutine, with per-player recovery,
and bots are never saved. The `--save-backend sqlite` case is
wired (`PLAYER_SAVE_DATABASE_PATH`, default
`data/saves/players.sqlite`); `json` remains the default.
Definition/spawn wiring (phase 6, `definitionwiring.go`):
`buildServer` runs overlays, then `definition.Load`, then
spawning — after the `RegionManager` is constructed (object
clipping needs it) and before the engine starts — following
TS boot order (plugin registration before `GameBuilder`, so
spawn-id validation sees extended counts). Load errors are
boot-fatal and returned wrapped, never downgraded; a nil
`Store` is guarded, never a crash. Counts are logged
Phase-3-style. Music/ground-item wiring (phase 8,
`musicwiring.go`/`grounditemswiring.go`): `buildServer`
constructs the `GroundItemManager` with the adapter seams,
applies the loaded ground-item spawns, installs it on
`World.Hooks.GroundItems`, and loads the music data (area
grids from `music-areas.json`/`music-areas-classic.json` plus
track lengths from DbTable 44 when a cache is present) —
music-data failures log and continue, never fail the boot,
because TS degrades to no music when the data is absent;
`AddPlayer` attaches the music data and the ground-item
source to each entering session. The save carry also applies
the player's audio settings (`SetAudioSettings`) so the
flush reads the saved mode/volume/loop/shuffle.
Container/skill/appearance wiring (phase 9,
`containerswiring.go`/`appearancewiring.go`): `buildServer`
constructs the `ItemDefinitionSource` adapter (definition
lookups delegate to the loaded `Store`; inventory/ground
actions and the shift-click index come from the cache
`ObjType` through the optional `ItemActionSource` seam, with
ObjType defaults when no cache is present) and installs it
on every entering player before the save is applied;
`AddPlayer` installs the container refresh hooks (inventory
-> full snapshot, equipment -> worn-inventory run-script for
native clients, bank -> tab-count varbits + bank snapshot +
inventory snapshot) and the skills/appearance wiring (skill
hook -> `EncodeSkillsDelta`, `OnEquipmentChanged` ->
appearance-block rebuild -> `SetSyncAppearance`), all before
queueing, and binds the turn-packet `Deps` (the ground-item
manager, only when present — a nil manager degrades drop/
pickup to a named drop instead of panicking). In NoCache
mode the overlay step is a no-op (files unread) and spawns
still load (nil-cache degradation). Plugin wiring (phase 10,
`pluginwiring.go`): `buildServer` builds the hub from the
compiled-in content registry and the world definition
(switches, plugin config, members flag) and loads it before
the world is built, as TS loads plugins before `GameBuilder`;
the cycle source and the per-tick process emit are installed
on the world once it exists, and the adapter carries the hub
for the login/logout/disconnect emits (login after world
entry, before the bootstrap; logout before the logout
response; disconnect before the disconnect save; shutdown
after the engine stops, before the shutdown saves are
written — matching the TS order in each case; see the Plugin
hub notes). Content packages join the server with one blank
import each in `pluginwiring.go`. Known
wiring limitations, all deliberate and documented in code:
`AddPlayer` waits up to 3 s for the tick loop to assign
an index (TS is synchronous on one event loop; a timeout fails
the login and a late add is immediately removed); the legacy
whole-list `disabledPlugins` form is not honored (the config
package does not carry it); the shipped `data/definitions/` is
a minimal starter (no zones, empty definition files — replace
with the real TSPS files for full content), except the two
music-areas files, which are verbatim imports of the real
TSPS data (see "What was verified").

### Packet listeners (`internal/listeners`) — 11 implemented + 1 partial, rest decode + explicit drop

TS has no listener registry: `decodeClientPackets` produces
typed messages, non-immediate ones queue as turn packets, and
the typed `switch` in `dispatch()` (`NetworkBuilder.ts:719`)
calls listener methods directly. The Go port mirrors that
shape: `listeners.Handle` decodes each turn packet exactly as
the TS branch does and, for the eleven implemented listeners,
acts exactly as the TS listener does (see the table); for
every other listener file it drops with a named reason,
because the target system does not exist in Go. The
`varp_transmit` run toggle is a dispatch-inline case in TS
(`NetworkBuilder.ts:1147-1168`) and is implemented in `Handle`
for varpId 173 (see the last table row). Dialogue_continue
(opcodes 62/252) is a dispatch-inline case in TS
(`NetworkBuilder.ts:913-951`) and is implemented in `Handle`
through the `DialogueAccess` seam: the pending
MultiChatboxPrompt check runs before the manager's
`handleResume`, as `emitInterfaceActionClick` does in TS.
Nothing else is invented: no plugin event is emitted for the
dropped listeners. Chat broadcast and examine answers are
implemented since phase 12 (see the table); examine lives in
TS `dispatch()` itself and is implemented as dispatch-inline
cases in `Handle`.
Malformed payloads yield a named malformed-payload drop,
never a disconnect or panic (TS closes with 1002 at
frame-decode time, but Go framing already enforces table
lengths before `Handle` runs). `InterfaceActionClickOpcode`
is a helper, not a listener (no opcode of its own; reached
from widget/local-trigger cases); Command, FollowPlayer, and
TradeRequest have no opcodes of their own (sub-dispatches of
chat / player-option). Trade-action (180) is implemented
since phase 17 (offer/remove/accept/decline/confirm).
Social packets (181/196-199 + the CHAT clan/friends-chat
kinds) are dispatch-inline cases since phase 19 (decode +
hub emit, no core default action). Opcodes
with no listener mapping in
TS (50, 245, 220-225) return
unrecognized.

| Listener (TS file) | Opcodes | Status |
|---|---|---|
| ChangeAppearancePacketListener | 37 | decode-drop: appearance-change flow NOT STARTED (interface tracking + removal now exist since phase 18; the flow itself does not) |
| ChatPacketListener | 190 | implemented: normalize (strip `<>`, trim, 80 chars), `::` commands dispatched before any gate, `allowChat` (empty silent; muted + blocked-word refusals with TS text), social-packet emit point, `forceChat` with icon prefix, broadcast to speaker + local players + nearby-supplement at the 255 cap with dedup and the live relations gate (lists + modes, since phase 19); clan/friends kinds emit to the hub via the social dispatch (see the SocialPacketDispatch row), game kind no-action; overhead text via the forced-chat sync update blocks; no rate limit / hitpoints gate / sender chat-mode check (none in TS core); chat icons render only when content sets them |
| CommandPacketListener | none (sub-dispatch of 190 on `::`) | implemented: parse (NULs->spaces, trim, JS-`\s+` split, strip leading `[:/]+`, leading `[a-z0-9_]+` lowercased, no quoting), any-command hooks -> base lookup -> rights gate (TS denial text) -> handlers in order; rights floor from world.json `commands:permissions` > override > registration, read from the carried save (no live `Player` rights field); unknown command warns + TS "This command does not exist. Try ::players." reply; hitpoints gate via live skills; first shipped command: `::item` (phase 38, `internal/content/admincommands`, ADMINISTRATOR, `AdminCommands.plugin.js:1623-1635`, live-verified: `::item 882 5` / `::item 995 1000` spawn + messages on the wire, usage on no args, non-admin denial on the wire; `::give`, `::items` and all other admin commands NOT STARTED — see gap 21) |
| DropItemPacketListener | 240 + widget inventory path | implemented: hitpoints/interface/slot/id/amount gates, `stopSkillable`, `isDropable` -> ground-item registration (owner, location, goesGlobal, respawn -1), slot clear + refresh; undroppable -> destroy-widget flow gap (neither dropped nor destroyed); Wilderness check is live (phase 15: `Wilderness.isInLocation` through the `WildernessIn` seam — PvP area minus safe areas and safe buildings — selecting the global registration); the DEVELOPER refusal message is a gap (no rights system), sounds are gaps |
| EquipPacketListener | 240 + widget paths | implemented: hitpoints gate, slot bounds + slot/id check, `stopSkillable`, interface-3214 check, requirements via `GetUnmetRequirement` (refusal text wired through `sendMessage` since phase 12), equipment-slot -1 refusal (TS-exact silence: server-side log only), unequip no-space refusal text wired, stackable-same-stack merge, 2H/shield rule incl. `slotsRequired` and empty-hands case, shield-vs-2H branch, ordinary swap/displace, weapon-slot handling, appearance refresh via `OnEquipmentChanged`; `resetWeapon` (combat), `BonusManager.update`, weapon-interface update, following clear, plugin can-equip/unequip gates (no-hooks default = proceed), sounds are gaps |
| FollowPlayerPacketListener | 46 + 233 (byte 0), via player_option 3 | decode-drop: following/pursuit machinery + World player lookup NOT STARTED |
| InterfaceActionClickOpcode | 251 + native 13, 89, 91, 23, 25, 31, 63, 69, 11, 14, 19, 20, 84 + 90 + 30 | IMPLEMENTED (phase 18): dead/busy/teleport gates + BUSY_MESSAGE, slot-preferred-over-action prompt check first, hub dispatch (generic + per-button + named overloads, stop once handled), no-handler falls through to the dialogue tail; shop widget actions (groups 300/301: value/buy/sell/x + quantity-mode buttons, routed to the ShopManager) implemented since phase 17 and untouched; `emitButtonClick` fallback, animation-stall hold, bank/prayer/combat/spell widget branches, and spell-on-item routes are gaps |
| ItemActionPacketListener | 240 + widget inventory path | implemented: all gates, walk-to cancellation, equip fallback reusing `equip()` (interface 3214 only), widget-op resolution (op 10 Examine, op 1 shift-click, ops 2/3/4/6/7 -> actions 1-5), drop-option detection; plugin actions stay drops (plugin-only); hard-coded special cases 9520/2545/12873/12875/12879/12881/12883/12877 unhandled with gap comments; 9520/2545 messages wired through `sendMessage` since phase 12, interface removal exists since phase 18 but is not wired at these sites |
| MagicOnItemPacketListener | 94 + 90 | decode-drop: spell system (spell-id resolution, CombatSpells table, validation) NOT STARTED; telegrab NOT STARTED |
| MagicOnPlayerPacketListener | 32 | decode-drop: spell system NOT STARTED (no spell-id resolution, CombatSpells table, or validation exists; nothing invented) |
| NPCOptionPacketListener | 76, 12, 34, 70, 57 + 75 | implemented (phase 14, combat option phase 16): all 5 click types walk + dispatch; gates: hitpoints > 0, slot holds the NPC, ≤ 24 tiles same plane; walk uses the queue's `WalkToEntity` at range 1 (phase 46 — was `WalkToTile` + `ReachedObj`; the old shape could never arrive at a counter NPC; range > 1 keeps the old shape); arrival re-validates, then the combat branch (the "attack" option on an attackable NPC: `emitNpcAttackOption` gate, autocast clear, `Combat.attack` — the combat process routes the attacker in, so the combat branch never walks) -> the dialogue seam (Talk-to only) -> interaction emit -> bank branch (claimed by the Bank content, phase 46) -> "Nothing interesting happens." fallback; claimed clicks emit `npc:operated`; spell-on-NPC (75) decode-drop (spell system NOT STARTED); item-on-NPC (36) decode-drop (no item-on-NPC dispatch; walk-to-entity exists since phase 17 for the trade path) |
| ObjectActionPacketListener | 96, 28, 42, 38, 51 + 231 | implemented: hitpoints/busy gates (`busy()` degenerates to the hitpoints term), packet x/y + player's plane, registry lookup (miss = silent return; the DEVELOPER notice fires through the registry's rights seam), definition via `forPlayer` on the object's id, exact click-type/action normalization (valid 1-5 ignores action text; otherwise trim+lowercase match against interactions), route event before mobility checks, walk-to-object with the TS reach rectangle + repath rules + "I can't reach that!" failure, arrival still-stands re-check by packet id + click tile, dispatch order before-hooks (claim skips mains) -> merged generic + `id:clickType` + name hooks in registration order, stop once handled -> `object:operated` emit, no-handler fallback is TS-exact silence; the deck-object interaction lookup (sailing), the `bank` option (Bank.open/status, not the runtime — the phase 18 runtime exists), facing, and the mounted-decoration reach term are gaps |
| PickupItemPacketListener | 102, 43, 103, 56, 82 + 232 | implemented: `takeOperation`/`getOperableGroundItem` (stack-id path + own -> unowned -> any preference, registration order), `canOperate`/`canInteract`, walk-to arrival via `WalkToGroundItem` + `ReachedObj`, `transferToInventory` (capacity via `GetAddableAmount`, before/after matching-amount credit, full -> deregister, partial -> `OldAmount` + decrement + ALTER, pickup-replacement credit, meta preserved), 300ms throttle as a cycle stamp; `busy()` degenerates to the hitpoints term, private-area checks degenerate to equal, plugin pickup/take/reward/taken events -> no-hooks defaults, "I can't reach that!" text wired through `sendMessage` since phase 12; reach animation + sounds are gaps |
| Examine (dispatch-inline cases, not a listener file) | 9 (NPC), 85 (object), + inventory/ground/worn examine routes | implemented: NPC examine (typed, type 28) + object examine (typed, type 29, full multi-loc rule with the `world:object-examine` plugin intercept) + item examine (examine-or-name text) + ground/worn routes + "Nothing interesting happens." + the warn-once backpack message; the item-examine price line is live since phase 18 (value/GE/alch accessors ported in phase 17; the settings gate reads the varp store); unknown ids answer "It's nothing special." |
| DialoguePromptAnswers (dispatch-inline cases, not a listener file) | 192 (amount), 193/194 (input) | IMPLEMENTED (phase 18): exact decoders (amount = single int), prompt-first routing to the armed entered action (amount/syntax), cancel/close abort paths with the trigger frame; Bank/SkillManager prompt consumers unwired (no call sites yet) |
| InterfaceCloseDispatch (dispatch-inline case, not a listener file) | 55 (IF_CLOSE) | IMPLEMENTED (phase 18): strict-empty decoder, closeTrackedInterfaces + interface:closed emit when an interface is open; the nothing-open branch is a TS TODO (no-op) |
| SocialPacketDispatch (dispatch-inline cases, not a listener file) | 181, 196, 197, 198, 199 + CHAT kinds 2/4 | IMPLEMENTED (phase 19): exact decoders (signed rank byte, unknown actions malformed-dropped), nil-player drop after decode, hub `onSocialPacket` emit for all 7 kinds (+ public_chat from the chat listener = all 8 union variants), no further core action regardless of handled — exactly as TS dispatches them; production handling is plugin content (FriendsList/Clans, NOT ported) |
| PlayerOptionPacketListener | 44, 45, 46, 73, 6, 48, 10, 21 + 233 | PARTIAL (phase 16 attack, phase 17 trade): attack option 1 implemented — deliberately NO distance/plane/Wilderness/skull/level checks in the listener (all in `CombatFactory`, per the TS listener); trade option 2 implemented — the shared gates, plane + 20-tile Chebyshev checks, hitpoints/registration gates, `onTradeRequest` emit, walk-to-entity delivery, busy refusals (see TradeRequest row); options 3-8 decode-drop: following, plugin-owned player options NOT STARTED |
| SecondGroundItemOptionPacketListener | same ground opcodes | decode-drop: plugin-only |
| SwitchItemSlotPacketListener | 242 + 1, 253 | implemented: hitpoints gate, bank path `[50300, 50311)` with tab from interface id + `Rearrange(from, to, insertMode)`, inventory swap + refresh for 3214/5064/1688; searching-bank always false, insert mode from the live `bank:insert-mode` attribute (phase 11; default false); `reconfigureTabs` gap |
| TradeRequestPacketListener | 45 + 233 (byte != 0), via player_option 2 | implemented (phase 17): index bounds, 20-tile Chebyshev same-plane check, hitpoints/registration gates, emit-handled short-circuit, `walkToEntity` delivery to the request; trade-action packets (180: offer/remove/accept/decline/confirm_accept/confirm_decline) implemented in the same file |
| UseItemPacketListener | 65, 36, 86, 79 + 2 + 241 | PARTIAL: item-on-object paths implemented (no hitpoints/busy gate, slot bounds + item-id match, `canUse` degenerates to allow, walk-to-object clickType 0, arrival still-stands re-check, hub `onItemOnObject` dispatch, unhandled -> "Nothing interesting happens.", no inventory re-verification of the captured item, no operated emit); item-on-NPC/player (no item-on-NPC/player dispatch; walk-to-entity exists since phase 17 for the trade path), item-on-item / item-on-ground-item (unfired emits), and spell-on-object (spell system NOT STARTED) stay decode-drop with `ReasonUseItem` |
| VarpTransmit run toggle (dispatch-inline case, not a listener file) | 191 (VARP_TRANSMIT): varpId 173 toggles running; other varpIds decode-drop (43 combat style, 172 auto-retaliate, audio settings for every id) | implemented: setRunning(value != 0 && getRunEnergy() > 0), then send run status; player:run-toggled plugin event and audio-setting application NOT STARTED; combat-style varp 43 stays decode-drop (needs weapon→FightType resolution, per-category style memory, autocast config send, `BonusManager.update`) |
| World-entity interaction (dispatch-inline, no TS listener file — `NetworkBuilder.ts:747-762` emits only) | 220–225 (NATIVE_OP_WORLD_ENTITY_1..6) + 214 (SET_HEADING) | implemented (phase 21): byte-exact decoders (all Reader transform forms, the SET_HEADING `& 15` mask), preamble + gate, then a pure hub emit (`onWorldEntityInteraction`, first-handled-wins) — no walk-to, no before→main→operated dispatch, exactly as TS; SET_HEADING routes to the helm-heading seam |

Ground/widget/inventory dispatches ARE split per listener
in `Handle` (phase 9): `routeInventoryAction`,
`routeGroundItemAction`, `routePickup`, and `routeWidgetAction`
mirror the TS `NetworkBuilder` routing branches, resolving by
option text/index, widget id, and container contents through
the `ItemActionSource` seam (ObjType action lists, with
defaults when no cache is present). `Statuses()` reports the
per-listener status per file above.

### Plugin hub (`internal/plugins`) + content (`internal/content`) — DONE (hub + wiring + 5 pieces)

Phase 10 ported the `PluginManager`/`PluginApi` SHAPE to
idiomatic Go, grounded in `PluginManager.ts`/`PluginTypes.ts`
with file:line cites; it did not mirror the 203-member
`PluginApi` / 191-member `PluginCoreApi` surface. The hub
(`internal/plugins`, which the `game` package never imports)
provides:

- Compile-time registration: content packages register a
  `Plugin` value (name, description, members flag,
  dependencies, config declarations, `Register` /
  `RegisterDeferred`) with the package-level registry; the
  server builds its hub from `DefaultPlugins()`. This is the
  deliberate deviation from TS `*.plugin.js` discovery: Go
  has no dynamic loading. Gained: type safety, dead-code
  elimination, no filesystem dependency at boot. Lost:
  drop-in content without a rebuild, and per-file identity
  (the `ID` field is the compile-time analogue of the TS
  filename key; the `--disablePlayerBots` file filter has no
  analogue and is a reserved no-op).
- Dependency-ordered loading with TS
  `loadPluginCandidatesWithDependencies` semantics:
  multi-pass, same-pass loads count, failed `register`
  never marks the name loaded, `registerDeferred` re-queued
  with cleared deps, no-progress break with unresolved-
  dependency warnings, exact unnormalized name matching.
- Config declarations validated BEFORE any plugin registers;
  bad/clashing declarations are logged and dropped, never
  fatal; core-owned keys win (the Go core declaration set is
  empty: the core reads no pluginConfig options today).
  World.json switches resolve by exported name, then file
  name (ID), then the plugin default; members-only plugins
  are skipped on F2P worlds. The scoped-settings "no
  declared key" warnings are NOT ported (the config package
  does not surface `ScopedPluginSettings`), and the legacy
  whole-list `disabledPlugins` form is not honored (the
  config package does not carry it; the hub supports it via
  `ParseDisabledPlugins`).
- Hook registry + emit: typed registrations for the 58
  families the Go engine can fire (server startup/shutdown,
  player login/logout/disconnect/process, command,
  social-packet, custom events, the object families:
  route, interaction + named overload, before-interaction,
  click + first..fifth click, item-on-object, the dialogue
  families: variant, condition, the zone families:
  zone-enter, zone-exit, the combat families:
  npc-death, npc-attack-option, player-attack, player-death,
  player-death-item-drop, player-death-drops,
  combat-hit-prepare/roll/damage/resolved,
  combat-attack-distance, the shop families: can-shop,
  can-stock-item, the trade families: can-trade,
  trade-request, trade-completed, the interface
  families: interface-action-click, interface-action-button,
  the skills families: player-level-up,
  experience-gained, can-gain-experience, and the
  world-entity family: world-entity-interaction)
  with per-hook error isolation (a panicking hook is logged
  with the TS message shape and isolated, never fatal).
  Lifecycle emits carry the TS emit guards (login/logout/
  disconnect require a non-nil player + non-empty username).
  The other 50 `on*` families are enumerated in the
  `hooks.go` table with the missing engine system named for
  each — no registration method exists for them yet, and
  none is silently dropped — along with the 95 non-hook
  `PluginApi` members (24 ported: `persistAttribute` as
  `Api.PersistAttribute` since phase 11, plus
  `registerCommand`, `getRegisteredCommands`, and
  `setCommandRights` since phase 12, plus
  `getObjectManager`, `emitObjectInteraction`, and
  `emitItemOnObject` since phase 13, plus
  `sendMultiChatboxPrompt` since phase 14, plus
  `registerArea` since phase 15, plus
  `emitNpcAttackOption` and `registerNpcCombatMethodProvider`
  since phase 16, plus `registerShopCurrency` and
  `registerItemShopCurrency` since phase 17, plus
  `refuseWhileBusy` since phase 18, plus
  `getTaskManager` since phase 20, plus `getAreaManager`,
  `replaceMapRegion`, `replaceMapRegionData`,
  `restoreMapRegion`, and `emitWorldEntityInteraction`
  since phase 21).
  Custom namespaced events (`domain:event`) subscribe/emit
  with the TS name rule enforced silently on both paths.
  `plugins:loaded` fires at the end of `Load()` with the
  load-ordered names; post-Load registration is refused with
  a warning (no TS equivalent; TS registers only during load
  passes by construction).
- Player attributes (phase 11): content declares persistent
  attributes through `Api.PersistAttribute` (a direct
  passthrough to the `persist` registry, panicking on invalid
  input exactly as the TS throw fails the plugin's register)
  and reads/writes them through the `*game.Player` methods
  (`Get/Set/HasAttribute`) on event payloads — no new `Core`
  accessor, keeping the `game`-never-imports-`plugins` rule
  intact. Attribute-key constants for the transient
  mobile/native client facts and `xp-drops:enabled` do not
  exist yet as Go constants (the keys are string literals at
  their single use sites); defining them belongs with the
  Settings content work that first writes them.
- Chat + commands (phase 12): content sends messages through
  `Player.SendMessage`/`SendTypedMessage` on event payloads
  (the session side is an optional `ChatMessageSender`
  extension interface, asserted — never a new `SessionPort`
  method — keeping `game`-never-imports-`plugins` intact)
  and registers commands through `Api.RegisterCommand` /
  `GetRegisteredCommands` / `SetCommandRights`, with
  `OnCommand` (any-command hooks) and `OnSocialPacket`
  (handled short-circuit) registration methods and
  production emit sites in the chat listener. Command rights
  are read from the carried save (no live `Player` rights
  field exists); the object-examine intercept is a custom
  event (`world:object-examine`), not a hook family. No chat
  or command state persists: registrations and overrides are
  process state, permissions are world.json config, mutes
  are the already-ported `PlayerPunishment` txt lists, and
  `Rights` is preserved verbatim in the save.
- Gate contracts, one helper per TS emit shape (no uniform
  rule): allow-veto (`onCanAttack`), first-answer
  (`onCanTeleport` + 15 inline equivalents), reason-gate
  (`onCanLogout`, default "You can't log out right now."),
  handled short-circuit (NPC interaction, social packets),
  dialogue first-answer, and veto-plus-accumulator (the
  `onCanGainExperience` XP gate since phase 20: every hook
  runs against one shared event, a deny returns immediately
  with the multiplier reset to 1, the final multiplier is
  sanitized finite-and-positive else 1). Run-all-then-read
  and two-phase emit shapes are documented as uncovered.
  The social-packet handled short-circuit has a
  production emit site (phase 12, the chat listener's
  social intercept), as does the XP gate (phase 20,
  `AddExperience` through the skills seam); the other
  gates have no production emit site, and the
  `World.LogoutRefusal` seam has no supplier (nothing in
  `cmd/server` assigns it); the coordinator supplies a
  logout gate through it when one is needed.
- Objects (phase 13): content registers object hooks
  through `OnObjectRoute` (stop-on-destination),
  `OnObjectInteraction` (plain + exact name/actions-map
  overload, false falls through), `OnBeforeObjectInteraction`
  (claim-by-`Handled`, skips mains), `OnObjectClick` +
  `OnObjectFirstClick`..`OnObjectFifthClick` (id validation/
  dedup, `!== false` claims), and `OnItemOnObject` (plain +
  named, noted/fallback filters), with production emit sites
  in the object-action / item-on-object listeners and the
  walk-to path; `emitObjectInteraction` / `emitItemOnObject`
  carry the TS emit contracts (definition/option fill-ins,
  no-hooks early return). The `getObjectManager` /
  `core.ObjectManager` / `core.MapObjects` surface is the
  `ObjectManagerAPI` interface (register/deregister/
  replace/queries/still-stands/shutdown cleanup) behind
  `Api.GetObjectManager` / `Core.ObjectManager()`, wired at
  boot over the world registry; `onSpellOnObject`,
  `setDeckReach`/`setUsableFromDeck` stay table-only (magic
  / sailing). No object state persists: the registry is
  runtime-only and spawns re-derive from JSON at boot.
- Dialogue (phase 14): content registers variant/condition
  handlers through `OnNpcDialogueVariant` /
  `OnNpcDialogueCondition` (first-answer wins,
  throw-and-continue, the TS emit contracts verbatim) with
  production emit sites in the transcript playback; the 8
  `npc-dialogue:*` custom-event names ride the existing
  custom-event surface (line/action/choice/hook/menu/
  condition/start + `npc:operated`, emitted by the NPC-click
  dispatch); `Api.SendMultiChatboxPrompt` ports the
  `sendMultiChatboxPrompt` member over the coordinator-
  installed prompt registry. Verified: `PluginApi` has NO
  dialogue members — `getDialogueManager` is a `Player`
  method, already ported as `Player.GetDialogueManager` —
  so no further member ports belong to this phase. The
  `npc-dialogue:shop` opening was RESOLVED in phase 17
  (the dialogue seams now open shops through the
  ShopManager); the static-binding registry
  (`registerPluginInteraction`) has no Go equivalent.
  Dialogue state does not persist (session-only).
- Timers + areas/zones (phase 15): content registers zone
  hooks through `OnZoneEnter`/`OnZoneExit` (one list, one
  entry per call carrying only enter or only exit, per-player
  active sets keyed by hook index, nil zone/handler silently
  ignored, warn-and-continue on throw), driven by
  `updatePlayerZones` FIRST inside `EmitPlayerProcess`,
  before the process hooks, even with zero process hooks;
  `isInsideZone` is the inclusive rectangle plus the levels
  test (nil levels = all planes, an empty non-nil slice =
  no plane, exactly as TS). Zone state is discarded on
  disconnect (the `WeakMap` analogue — no exit hooks fire).
  Content registers areas through `Api.RegisterArea` over
  the `AreaRegistry` interface (the `ObjectManagerAPI`
  precedent); areas registered before the world exists
  queue and flush in registration order when the boot
  wiring installs the registry, and a nil area panics (the
  TS throw analogue). The isolating `AreaMethodCaller`
  (per-call recover, TS `callArea` log shape, zero values
  on failure) is installed at boot; without it, area
  methods are called directly. Timers have NO `PluginApi`
  surface (verified by audit: `getTimers` is a `Mobile`
  method only) — content reaches them through
  `*game.Player` on event payloads, like attributes.
- Combat (phase 16): content registers death/hit hooks
  through `OnNpcDeath`/`OnPlayerDeath`/`OnPlayerDeathItemDrop`/
  `OnPlayerDeathDrops`/`OnCombatHitPrepare`/`OnCombatHitRoll`/
  `OnCombatHitDamage`/`OnCombatHitResolved`/
  `OnCombatAttackDistance`/`OnNpcAttackOption`/`OnPlayerAttack`
  with production emit sites in the combat core (the death
  and hit pipelines) and the attack listeners; the game-side
  `CombatHooks` seam carries them across the
  `game`-never-imports-`plugins` boundary, populated by
  `InstallCombatHooks`. `Api.EmitNpcAttackOption` ports the
  attack-option gate member, and
  `Api.RegisterNpcCombatMethodProvider` ports the provider
  member over a registry the combat factory consults, with a
  queue-until-installed seam for providers registered before
  the world exists. `onPlayerDeathItemDrop`/
  `onPlayerDeathDrops` gained producers in phase 28 (the
  death item-loss pipeline: `ItemsLost` is populated from
  `dropItems`, and a handled player-death claim suppresses
  the core respawn through the `player:respawn` event);
  `onShouldDropItemsOnDeath`, `onShouldKeepItemOnDeath`,
  and `onPlayerDefeated` are firable since phase 28 (hub
  emit + game seam + `InstallDeathWiring` in
  `cmd/server/combatwiring.go`; `emitPlayerDefeated` fires
  for ALL deaths). `onCanAttack` is firable since phase 26 (game seam +
  hub emit + production wiring; the legacy method-less
  `CanAttack` field is kept as a fallback until its test
  assignments migrate); `onNpcBeforeDeath`,
  `onPlayerBeforeDeath`, `onAttackTiming`, `onAttackSpeed`,
  `onNpcHitModify`, `onPlayerHitModify`,
  `onPlayerDealtDamage`,
  `onNpcAggressionTolerance`, `onPlayerOption`,
  `onItemOnNpc`, and `registerNpcCombatOption` stay
  table-only. (`onSpellDisabled`/`onSpellRuneBypass` became
  firable in phase 27; the list above was not updated then.)
  `getAreaManager` stays table-only (no narrow surface
  designed; zero TS callers outside the hub itself). No
  timer/zone/area state persists.
- Poison/venom + skulls + player death (phase 28): the
  `PoisonClock` (protection-dose counter, 30-tick pulse
  phase, 15/25-tick immunity windows, venom damage
  progression, reduce/spend semantics) and the
  `CombatPoisonEffect` (submit/resume/advance/finish, the
  6-in-11 NPC application roll, 25/50/75 venom tiers, the
  poison orb varp 102, `PoisonSaveState` with the
  258-entry script-extracted weapon/ammunition table) live
  in `internal/game/poison*.go`, with the effect ticking
  from `Combat.ProcessHitQueue` and the live poison fields
  round-tripping through the save (`cmd/server/savewiring.go`,
  `PlayerSave.ts:656-660` / `:764-771` order); the skull
  system (`internal/game/skull.go`: WHITE icon 0 / RED icon
  1, 30-minute timer ticking in the `Player.Process` slot,
  `ApplySkull`/`IsSkulled`/`ExtendSkull`, RED deactivates
  Protect Item) is wired through `InstallCombatHooks`; the
  player-death flow (`internal/game/playerdeath.go` +
  `respawnPlayer` in `combat_death.go`: death message +
  jingle 90, `onShouldDropItemsOnDeath` gate, `player:death-bones`
  + BONES 526 to the ground, `dropItems` with the kept-items
  rules (3 + Protect Item 1, red skull 0, skulled 0,
  `keepValue` = GE else high alch else floor(store × 0.6)),
  `resetAttributes` incl. the poison clear, kept items
  returned, `emitPlayerDefeated` for ALL deaths, save
  "death", the `onPlayerDeath` handled chain, `player:died`,
  `player:respawn` else teleport to the world spawn, save
  "respawn") is wired through `InstallDeathWiring` in
  `cmd/server/combatwiring.go`. The five death hub families
  are firable (51 of 108); poison and skulls add no hub
  surface (poison is reached through `Mobile` methods like
  timers; the skull trigger is the combat core's
  `handleSkull` call, which always applies WHITE — RED has
  no core call site).
- Shops + trading (phase 17): content registers shop/trade
  hooks through `OnCanShop`/`OnCanStockItem`/`OnCanTrade`/
  `OnTradeRequest`/`OnTradeCompleted` (TS gate contracts:
  `*bool` allows, trade-request short-circuits on handled,
  trade-completed runs all, fired twice per completed trade,
  once per player, before either player is saved) with
  production emit sites in the shop open path, the
  shop-definition load, the trade gates, the trade-request
  listener, and the trade completion path, carried across
  the `game`-never-imports-`plugins` boundary by the
  game-side shop/trade seams; the ten `shop:*` custom-event
  names ride the existing custom-event surface, and
  `trade:item-eligibility` rides it too (no hub constant —
  no such TS member). `Api.RegisterShopCurrency` /
  `Api.RegisterItemShopCurrency` port the currency members
  over a queue-until-installed registry (eager panics with
  the TS messages). The scoped core surface gains
  `Core.ShopManager()` (open/close/query/stock over the live
  manager), `Core.ShopDefinition()` (the definition
  registry), and `Core.TradeState(player)` (the read-only
  trade-state view); there is no `Api.GetShopManager` (no
  such TS member). No shop/trade state persists beyond the
  trade-escrow save fold and the `shop:points` /
  `shop:quantity-mode` attributes: shop stock rebuilds every
  boot, and the Grand Exchange marketplace + Duel Arena
  gameplay stay NOT STARTED (plugin content needing
  milestone 8 / duel gameplay respectively).
- Interface runtime (phase 18): content registers
  interface hooks through `OnInterfaceActionClick` (generic
  + per-button + named overloads) and
  `OnInterfaceActionButton` (per-button, with the
  `refuseWhileBusy` member ported as the TS
  `refuseWhileBusy` gate: buttons registered through it are
  refused while the player is busy), with the production
  emit site in the interface-action dispatch (prompt-first
  order, stop once handled, no-handler falls through to the
  dialogue tail). Content opens/closes interfaces through
  `Player.SendInterface`/`CloseInterface` on event payloads
  (the session side is an optional `InterfaceSender`
  extension interface, asserted — never a new `SessionPort`
  method — keeping `game`-never-imports-`plugins` intact),
  and `interface:closed`/`interface:changed` ride the
  custom-event surface. `registerCustomInterface` stays
  table-only (needs the HTTP ContentApi endpoint). No
  interface/varp state persists: varps, interface id, and
  prompt actions are session-only.
- Skills + experience (phase 20): content registers
  skills hooks through `OnPlayerLevelUp`/
  `OnExperienceGained` (run-all, error-isolated) and
  `OnCanGainExperience` (the veto-plus-accumulator gate
  above, `*bool` allow + stacking multiplier) with
  production emit sites in `SkillManager.addExperience`,
  carried across the `game`-never-imports-`plugins`
  boundary by the game-side `SkillsHooks` seam, populated
  by `InstallSkillHooks`; the `skills:experience-gained`,
  `skills:current-level-changed`, and `skills:restore`
  custom events ride the existing custom-event surface
  (value payloads, except `skills:restore`, whose pointer
  payload carries the handler read-back — see the skills
  notes). `Api.GetTaskManager` ports the `getTaskManager`
  member over the world's single `TaskManager`, installed
  at boot (nil until installed); `Schedule` is TS
  `submit`, so content runs session-tick tasks through it.
  The `SkillActions` helper (`internal/plugins/
  skillactions`, no hub import) ports `SkillActions.js`
  for content session loops. `core.Skill` /
  `core.SkillManager` and `getSkillManager` stay
  table-only (no `Skill` type in Go; the manager is
  per-player state reached through `Player.Skills()`).
  SkillLevelUp feedback, `skills:produced` /
  `skills:actions-per-cycle` / `skills:level-boost` /
  `skills:xp-locked` / `skills:combat-xp-locked` producers,
  and all individual skill content stay NOT STARTED. No
  skills state beyond the save's skill arrays persists:
  the skill slot and hook registrations are
  session/process state.
- Sailing + instancing + sounds (phase 21): content
  registers world-entity interaction through
  `OnWorldEntityInteraction` (no guard wrapper, first-
  handled-wins, with the production emit site in the
  world-entity dispatch) and `Api.EmitWorldEntityInteraction`
  ports the emit member; `Api.GetAreaManager` ports the
  query member as a narrow `AreaManagerQuery` interface
  (`Get`/`Inside`/`InMulti` — the engine-internal `Process`
  is excluded); `Api.ReplaceMapRegion` (incl. the pair
  form `ReplaceMapRegionFromFiles`), `ReplaceMapRegionData`,
  and `RestoreMapRegion` port the region-replacement
  members with the TS validation; the scoped core surface
  gains `Core.Sound()`/`Core.Sounds()` (named statics are
  NOT duplicated — content uses the `game.Sound*` vars),
  `Core.Projectile()`, `Core.MapRegionReplacementManager()`,
  `Core.ReadTemplateRegion()`/`Core.GetTemplateRegion()`,
  and `Core.Sailing()`/`Core.BoatMoveMode()` (the Sailing
  runtime is hub-installed, nil-safe, following the
  `TaskManager` precedent — no process-wide global).
  Sailing/private-area signalling rides the custom-event
  surface (`sailing:boarded`, `sailing:left`,
  `sailing:guest-boarded`, `sailing:guest-left`,
  `private-area:entered`); no `on*` families exist for
  sound/projectile/camera/private-area in TS, and none
  were invented. `templateChunkKey`/`rotateChunk*` stay
  table-only (no Core mirror, TimerKey precedent), as do
  `Graphic`/`GraphicHeight`/`Priority`.
- The `api.core` equivalent is scoped to what exists in Go:
  `Hub()`, `Logger()`, `Config()` (full keys verbatim),
  `Cycle()` (via the installed cycle source) — hub
  conveniences, not `PluginCoreApi` members — plus the 12
  ported `PluginCoreApi` members: `ObjectManager()`,
  `ShopManager()`, `ShopDefinition()`, `TradeState()`,
  `Sound()`, `Sounds()`, `Projectile()`,
  `MapRegionReplacementManager()`, `ReadTemplateRegion()`,
  `GetTemplateRegion()`, `Sailing()`, `BoatMoveMode()`.
  All 179 remaining `PluginCoreApi` members are listed by name in `core.go`,
  grouped, with the future engine system named per accessor.
  `PluginContext` is not ported (no thread-locals; errors
  label the plugin name). No perf profiling: hook entries
  omit `profileName`/`handlerName`.
- Login extensions: first-wins registration (a second
  registration panics, as TS throws), fail-closed creation
  (no recover on the factory path). `LoginExtension` is a
  placeholder with no callbacks — the TS callbacks take
  session/persist types this package must not import — and
  no production call site exists.

Boot wiring (`cmd/server/pluginwiring.go`, see the Wiring
notes) emits startup after the engine starts, shutdown after
the engine stops and before the shutdown saves are written,
login after world entry and before the bootstrap, logout
before the logout response, disconnect before the disconnect
save, and process once per non-bot registered player per
tick after `Player.Process` (behind the new
`WorldHooks.PlayerProcess` seam). Shutdown hooks that mutate
live player state are NOT reflected in the shutdown saves:
the snapshots were already taken before the engine stopped.

The proof content piece, `internal/content/dateminutes`, is
a faithful port of `DateMinutes.plugin.js` (varp 3078, login
+ process hooks, per-player dedup), live-verified (see "What
was verified"). Its two deviations are documented at the
site: a mutex-guarded map keyed by `*game.Player` with
disconnect cleanup stands in for the TS `WeakMap`, and the
send goes through the new `SessionPort.SendVarp` seam
(`Player.SendVarp` -> `Session.SendVarp` ->
`protocol.EncodeVarp`, porting `PacketSender.sendConfig`;
the PacketSender-side varp cache is not ported). One Go
package per content piece under `internal/content/<name>`;
see `CONTENT_MIGRATION_PLAN.md` for the measured inventory
(577 entries, 2,907 JS files, 789,355 lines),
engine-systems-first ordering, and porting rules.

Phase 22 ported the first two §3 content pieces (the
engine-systems plan was exhausted in phase 21).
`internal/content/gracefuloutfit` is a faithful port of
`GracefulOutfit.plugin.js`: the PIECES table (hood 3% −3kg,
top 4% −5kg, legs 4% −6kg, gloves 3% −3kg, boots 3% −4kg,
cape 3% −4kg), the 10% full-set bonus, the pure bonus
calculation, the signature-keyed bonus cache (a
mutex-guarded map keyed by `*game.Player` with disconnect
cleanup, standing in for the TS `WeakMap`), the
`skillcape:has-perk` query, and the `equipment:effects` /
`equipment:weights` listeners — members: true, attach-only
register. `internal/content/wornweights` is a faithful port
of `WornWeights.plugin.js`: the worn-weight id map (88→89,
10553→10554, 10069→10073, 10071→10074), the
iterate-all-slots loop, and the first-writer-wins finite
skip — no members flag. Both read names/weights through the
player's installed definition source (`Player.ItemName` /
`ItemDefinitions().WeightGrams`) rather than a Core
`ItemDefinition` surface, which stays table-only. Their
event inventory is documented in each package comment:
`equipment:weights` has a Go producer (the engine weight
calculation) and both pieces answer it;
`equipment:effects` gained its Go producer 2026-12-16
(EquipmentStats ported), so GracefulOutfit's effects handler
fires; `skillcape:has-perk` has NO
Go answerer (the SkillCapes plugin is not ported), so the
Agility-cape substitute path never triggers in production —
the honest no-hooks default. The hub gained the two
grounded register members
(`RegisterRunEnergyRestoreModifier`,
`RegisterRunEnergyDrainModifier`), 26 of 95 non-hook
members; the hook-family count is unchanged (45 of 108
firable).

Phase 23 ported the third §3 content piece.
`internal/content/lumbridgeguide` is a faithful port of
`LumbridgeGuide.plugin.js` + `Dialogue.LumbridgeGuide.js`:
the page/variant constants verbatim, one
`onNpcDialogueVariant` registration whose selector returns
nil when no page entry matches "Lumbridge Guide" and
otherwise emits the `lumbridge-guide:amulet-status` query
and picks the LOST variant when the mutable request comes
back with `reclaim` set, else NORMAL — no members flag,
attach-only register. The shared request type
(`LumbridgeGuideAmuletStatusRequest`) lives in
`internal/game` next to the `SkillcapeHasPerk` precedent,
with the unported GOTR answerer grounded at the site; the
JS module-level `pluginApi` global becomes a struct field
holding the emit function, the only deviation, documented
at the site. Its event inventory is documented in the
package comment: the piece emits exactly one custom event,
`lumbridge-guide:amulet-status`, which has NO Go answerer
(the Guardians of the Rift Amulet unit is not ported), so
in production the query goes unanswered and the NORMAL
variant always plays — the designed default, per the
upstream unit's own header comment. No new hub surface was
needed: the hook-family count (45 of 108 firable), the
non-hook member count (26 of 95), and the Core count (12
of 191) are all unchanged. The guide's dialogue entries
are NOT in the repo's `{}` starters: with starter data
Talk-to yields no pages (existing Phase 14 behavior); the
entries needed are documented in `docs/phases/PHASE23_PLAN.md` and
nothing was copied.

Phase 24 ported the fourth §3 content piece.
`internal/content/seekingarrows` is a faithful port of
`SeekingArrows.plugin.js`: one `onCombatHitDamage`
registration whose handler follows the TS guard order
(accurate, player attacker, RANGED combat type, no active
special, ammunition identity) and raises the damage to at
least 3 via the shared `*game.HitDamage` — members: true,
attach-only register. No weapon/bow check exists upstream
and none was added. The port needed one minimal grounded
seam, `Mobile.IsPlayer()`/`AsPlayer()` in `internal/game`
(backed by the existing `combatantFor` identity mechanism,
mirroring TS `Mobile.isPlayer()`/`getAsPlayer()`,
fail-closed for unbound/nil mobiles); `isNpc`/`getAsNpc`
stay unported. Its event inventory is documented in the
package comment: the piece listens to `onCombatHitDamage`
only and emits nothing. Two deviations forced by the
language change are documented at the site: `Damage`
arrives as `any` and is type-asserted to `*game.HitDamage`
(fail-closed otherwise), and the ammunition identity check
compares `ItemID` against 33595 (the TS singleton has no Go
form; the noted form 33596 does not match). No new hub
surface was needed: the hook-family count (45 of 108
firable), the non-hook member count (26 of 95), and the
Core count (12 of 191) are all unchanged. The handler could not fire in production
until ranged weapon/ammunition data was ported: no
ranged-data resolver was registered (the phase-16 seam left
unset — see the combat notes), so every fighter attacked in
melee; phase 26 ported the tables and registered the
resolver, so the handler fires in production (live-verified:
seeking-arrow hits floored at 3 with a production resolver).
The live runs proved the pipeline plus handler end to end
with a test-only resolver in the throwaway harness, removed
afterwards.

Phase 32 ported the first skill, Woodcutting (Tyler's
pick, 2026-11-19, over the survey's recommended
BarbarianPyres), as the core chopping loop only.
`internal/content/woodcutting` is a faithful port of
`Woodcutting.plugin.js` (1,594 lines): the §1 tables
verbatim with TS `file:line` citations (30 AXES — the
plan said 31, wrong, the plugin has exactly 30 `axe()`
calls; 14 CUT_CHANCE charts; 21 TREES; 24 stump-model
mappings — the plan said 25, wrong; BirdNests/Seeds/
Rings; Lumberjack; constants), gameval-name (string)
source tables resolved through `Load`/`LoadFromCache`
(fail-closed, every unresolved name listed; 393 distinct
names resolved against the rev-242 cache, 0 failures),
the 1-tick global WoodcuttingTask driving per-player
sessions, the 4-tick roll cadence with the first roll at
+2 ticks, axe selection, cut chance, group bonus,
felling/ration energy, the lumberjack multiplier, the
Seers maple diary query, Kandarin headgear log-doubling,
bird nests (1/256, members-only, pre-empting the log),
depletion/respawn (Forestry timers, stump swap, client
script 5474 overlay), the `level-up:popup-opened` pause,
`persistAttribute("woodcutting:logs-chopped", 0)` with
the logs-chopped varp 4525, and 27
`OnObjectInteractionNamed` registrations plus the nest
search on `OnItemFirstAction` — members: true,
attach-only register, one blank import in
`cmd/server/pluginwiring.go`. The port needed two
grounded seams: the `onItemAction` hub family
(`OnItemAction`/`OnItemActionNamed`/`OnItemFirstAction`/
`OnCanUseItem` in `internal/plugins/itemaction.go`, emit
sites in `internal/listeners/itemaction.go`, 54 of 108
families firable) and `ObjectManagerAPI.Get`
(`MapObjects.get`, `MapObjects.ts:94-122`) so content can
see untouched map objects — `ObjectsAt` sees runtime
registrations only. Boot wiring
(`cmd/server/woodcuttingwiring.go`): the cache and
definitions load BEFORE the hub, `SetTables` runs before
hub Load, members gating reads the cache `IsMembers`
flag, and a table-load failure fails boot. Two live bugs
found by the first smoke run and fixed in-phase (see
"What was verified"): `treeAt` never found map trees
(the Get seam), and Register-time hub-surface captures
read nil. The lasting lesson is a hub contract: surfaces
installed after plugin Load (TaskManager, ObjectManager)
must be resolved lazily at use time or on server startup,
never captured in Register — and the TaskManager
additionally allows `Schedule` only from the tick
goroutine, so the 1-tick task schedules on the first
chop, not on startup. The deferred sub-units landed in
phase 33 (Guild excepted — see the Phase 33 paragraph
below); `woodcutting-guild.json` was NOT imported (needs
Tyler's approval). Documented deviations at the time:
XP integer truncation (37.5 → 37), interaction distance
Chebyshev ≤2 vs the TS object footprint, stump-less trees
falling to default stump 1342, no ForceMovement tick-skip,
no face-tree step, `equipment:effects` producerless (the
Lumberjack set-text handler is registered but never
fires), and no SkillLevelUp emitter yet (the level-up
pause never fires). The distance, stump, and face-tree
deviations were closed in phase 33; the rest remain —
see gap 16. No data file was imported; the non-hook member
count (29 of 95) and the Core count (12 of 191) are
unchanged.

Phase 33 finished Woodcutting (all sub-units except the
Guild). `internal/content/woodcutting` gained `guilddata.go`
(the JSON `ents` + `shrine` sections transcribed into Go
tables with JSON line citations — the file itself was NOT
copied into the repo), `enttrunk.go` (Ent death → remains
{103 ticks, respawn 50 guild / 15 wilderness} → transform
at +2 ticks to trunk 9474, 1 HP locked → killer-only
chopping, 3-tick rolls, 25 XP, 1 noted log guild / 2
wilderness, bird nests, `woodcutting:ent-logs` emit),
`shrine.go` (bird's egg on Shrine 29088 → seed nest 22798
or an evil-chicken piece at 1/1200 each, +100 Prayer XP,
`woodcutting-guild:shrine-offerings` attribute, anim 3705,
per-egg projectile + sound), `thickvines.go` (Tar Swamp
chop/clear: any axe, no level gate; rake clear gives
Farming XP 2; 2 XP either way; 49-tick regrow; pending map
keyed by loc), `cluenests.go` (clue rolls per tier off
`petBase`, Wilderness ring doubling, `ownsClue` inventory +
bank scan, open-vessel default path; the
`treasure-trails:*` emits go unanswered and degrade to
documented defaults; the box-true `forceAdd` path has no Go
form and is a gap), `crystalaxe.go` (10,000 start / 20,000
max charges in item meta, shard recharge 100 each, 10%
signet save, empty → inactive, Check), and `infernalaxe.go`
(1/3 burn, 5,000 charges, smokepuff 86 @ 150 + fire sound
2596, Check; the burn never fires until Firemaking lands —
`firemaking:log-xp` has no answerer yet, wired anyway).
The burn and crystal drains replaced the Phase 32 stubs in
the core success block, and the clue-nest roll was wired in
after the `woodcutting:success` emit. Three seams: the
`onNpcClick` family (`internal/plugins/npcinteraction.go`,
first-claim-wins at the head of the emit), the
`onItemOnItem` family (`internal/plugins/itemonitem.go` —
grounded finding: there is NO separate item-on-item opcode,
it rides INVENTORY_USE_ON 241 kind 4, and the Go decode
already handled kind 4, so only the route + family + adapter
were built; no `Api.EmitItemOnItem` was invented — no such
member exists in `PluginTypes.ts`), and the NPC
remains-delay (death hooks setting Remains defer removal
by RemainsTicks while the NPC stays registered) + transform
seam (`ContentID`, `SetNpcTransformationID`, HP lock).
Core-loop residuals closed by the coordinator: the stump
model-map + treeId+1 legs (memo computed at load from the
cache definitions; cross-checked against the real cache —
stump 1342 for tree 1276, all 273 tree object ids memoised),
the footprint interaction distance
(`GameObject.ts:151-155`; the normal tree is 2x2 in the
cache, so the old Chebyshev check was one tile stricter at
the far edge), the face-tree step (new `Player.
ForcePositionToFace` seam; the sync encoder does not yet
send player face updates), and the `treeAt` removed-objects
leg (`RemovedObjects()` on `ObjectManagerAPI`,
`World.ts:1099-1101`). The Guild stays out pending Tyler's
data-import approval. No data file was imported. Hub: 56 of
108 families firable (60 methods, 4 named overloads), 52
table-only; non-hook members 29 of 95, Core 12 of 191,
unchanged. The six sub-units are unit-covered only live —
no Ent kill/chop, vine clearing, clue roll, or crystal/
infernal Check was observed over the wire.

Phase 36 ported Cooking (the fourth skill, F2P, Tyler's
pick 2026-11-20). `internal/content/cooking` holds
`tables.go` (the `cooking.json` loader — `Load` /
`LoadFromCache` via the definition Store — plus the
transcribed knife fallbacks and `itemIDConstants` with TS
line citations; 122 cookables, 47 recipe rows, 2 wines, 4
dough products, churn inputs 4 / products 7, 369 item names
resolved with zero missing gamevals, load-proven against
the real cache, temporary test deleted), `common.go`
(`successChance`, `cookingLevel`, `actionsPerCycle`,
`wearsCookingCape`, `knives()`, `addXP`, `run`, `spam`,
`mesbox`, `sendVarbit`, `sendCreationMenu`, and the
`cooking:raw-xp` / `cooking:cooked` answerers),
`recipes.go` (`makeOne`, `startRecipe`, `offer`,
`offerDough`, `doughRecipe`, `waterFor`, `useItemOnItem`,
`prepareGnomebowl`), `cookers.go` (the core loop:
`sessions`, the ONE global 1-tick task, `cookTick` /
`cookStep` / `cookOne` in exact TS order, CreationMenu mode
6, gates in exact TS order, Hosidius +12, gauntlets, cape,
deliberate burn, karambwan, `countCook` + `cooking:count`),
`wine.go` (make via `Recipes.offer`, `pendingWine`,
`fermentWine` carried + banked, `queueFerment` 20 ticks,
`resumeFermenting`, `forget`), `churn.go`, `sacred_eel.go`
(MIN_LEVEL 72, band `min(4, (level-72)/8)`, scales
`3+band+rand(0..2)`, XP `100+3×scales`), `leaping_fish.go`
(tick source `Api.Core().Cycle()`), `gnome.go` (COCKTAILS /
BATTA / CRUNCHY menus, FINISH, FRUIT, `plan` / `apply`,
`interfaceAction` on `OnInterfaceActionClick`), and
`types.go` (the shared request/event types). Wiring:
`cmd/server/cookingwiring.go` (`installCookingTables` —
members-world flag, cooker ids, members lookup, object
info, gameval resolver; fails the boot on table/load
failure) + `pluginwiring.go`. Hub unchanged: 57 of 108
families firable (61 methods, 4 named overloads), 51
table-only; non-hook members 29 of 95, Core 12 of 191.
No data file was imported in this phase (`cooking.json`
was imported by the parent before the phase began); the
phase built its loader. Coordinator fix: the load-prove
caught a boot-blocking bug — `LoadCookerIDsFromCache`
resolved `poison_karambwan` / `cooking_gauntlets` as cache
gamevals and SacredEel resolved `sacred_eel` /
`zulrahs_scales` the same way, but the rev-242 cache has
no such gamevals (TS reads all four through `core.ItemIds`);
they now come from `itemIDConstants`, transcribed from
`ItemIdentifiers.ts`. Known degradations, all documented
at the port sites: XP integer truncation (structural,
shared with Woodcutting/Fletching/Fishing); unanswered
queries all fail-closed (`skills:level-boost` → 0,
`skills:actions-per-cycle` → 1, `diary:is-complete` →
false, `quest:is-complete` / `quest:is-started` → false,
`hunter:rumours-completed` → 0, `skillcape:has-perk` →
false); the Lumbridge Castle range (object 114) is refused
without Cook's Assistant (`quest:is-complete` has no Go
answerer); `duringQuest` / `rumours` foods never cook;
Hosidius bonus 12, never 25; the infernal cook is
unit-covered only (`TestTryCookFishFiresAnswered` +
`TestAnswerRawXP` — never observed live); no SkillLevelUp
emitter exists (same gap as Woodcutting/Fletching/Fishing),
so `level-up:popup-opened` never fires; no ForceMovement
check (no such system in Go); LeapingFish/Churn offcuts
ground-drop via `DropGroundItem` (no `forceAdd` — the Wiki
outcome, unconfirmed in TS); wine banked leftovers go to
the first tab with a free slot (no Go `GetTabForItem`);
`cooking:cooked` has no Go emitter. Live: 3 modes × 3 runs,
0 failures (see "What was verified").

Phase 35 ported Fishing (the third skill, F2P, Tyler's
pick 2026-11-20). `internal/content/fishing` holds
`tables.go` (the transcribed fish/tool/spot tables with
TS line citations — 50 fish, 24 tools, 7 spot options,
29 spot NPCs, 29 clue-bottle fish, 84 distinct item ids,
84 gameval names, 0-entry fallback: every "missing"
lowercase guess has a true Jagex gameval, so no
`item_ids.go` fallback table was needed; all 84 ids +
29 spot NPC ids load-proven against the real cache,
temporary test deleted), `camdozaal.go`, `fishing.go`
(the core loop: `startFishing`, `hasToolRequirements`
in exact TS order, `catchChance` with the single floor
of the sum, `rollCatch`/`rollTable`, `landCatch`,
`inventoryFull` sound 2277 + statement; the 1-tick task
exactly per Woodcutting; Register attaches
`OnPlayerDisconnect`, `level-up:popup-opened` via
`skillactions.PauseForLevelUp`, and `OnNpcInteraction`
for both spot names × all 10 options), `ids.go` (the
39 gameval names for the sub-units, all probe-verified
against the real cache), `angleroutfit.go` (XP multiplier
hat .4/top .8/waders .6/boots .2% + .5% set), `crystalharpoon.go`
(10,000/20,000/100, signet 10% save, drain, shard recharge),
`infernalharpoon.go` (COOK_CHANCE 3 / MAX 5,000), `karambwan.go`,
`radasblessing.go` (tiers 4→1 at 8/6/4/2%), `spiritflakes.go`
(50%), `cluebottles.go` (tiers 2/17/20/33/100 tenths, 95% CA
adjustment, Wilderness imbued-ring ×2), `guild.go` (`isInGuild`
+ invisible boost +7), and `world.go` (shared Wilderness
handle). The onNpcInteraction engine gap is closed by a new
seam: `internal/plugins/npcinteraction.go` (`Api.OnNpcInteraction`
+ named-hook registry + `Hub.EmitNpcInteraction` running
onNpcClick bindings first, then name hooks) and the
`cmd/server/dialoguewiring.go` adapter (fills
`DefinitionName`/`Action`/`Actions`). Wiring:
`cmd/server/fishingwiring.go` (`installFishingTables` +
`installFishingWilderness`, the latter called from
`buildServer` right after `newAreaManagerAndWilderness` —
the Wilderness does not exist until then and the handle is
only read at catch time, so installing it before the engine
starts is in time) + `pluginwiring.go`. Hub: 57 of 108
families firable (61 methods, 4 named overloads), 51
table-only; non-hook members 29 of 95, Core 12 of 191,
unchanged. No data file was imported in this phase;
Fishing has none (survey §5 row, confirmed by the full
read) and the tables were transcribed, not copied.
Known degradations, all documented at the port sites:
XP integer truncation (structural, shared with
Woodcutting/Fletching); quest gates (Swan Song /
Barbarian Training) always pass — no QuestRuntime exists
yet, and TS's `questAllows` fails OPEN for unregistered
quests, so this is TS-faithful; `cooking:raw-xp` has no
answerer, so the infernal cook never fires (pinned by
test: 200 attempts → all false, 0 charges, 0 Cooking XP;
it fires the moment Cooking lands); clue bottles fall to
the ground, never into the inventory — Go has no
`forceAdd`, so the box-true path is not built (Woodcutting
clue-nest precedent); the Angler set text never fires
(`equipment:effects` has no producer); `level-up:
popup-opened` is never emitted (no SkillLevelUp emitter);
`diary:is-complete`, `fishing:continue`, `fishing:tool`,
`fishing:interval`, `fishing:catch-chance`, `fishing:attempt`,
`fishing:catch`, `fishing:success`, `fishing:junk`, and the
`storage:` queries have no answerer yet (documented
defaults); the session holds the NPC pointer, not the
world NPC index — stricter than TS (a respawned spot
never resumes an old session); `variant.baitless` is
unexpressible (no Baitless field on `ToolVariant`); no
ForceMovement check (no such system in Go). Deferred to
the next phase's brief (plan §7, unchanged):
MinnowPlatform (needs an NPC-relocation seam), the
AnglerOutfit Gita exchange (needs `onItemOnNpc`,
still table-only), and the Guild door (needs
ObstacleRunner / ForceMovement). Live: 4 modes × 3 runs,
0 failures (see "What was verified").

Phase 34 ported Fletching (the second skill, members-only,
Tyler's pick 2026-11-20). `internal/content/fletching`
holds `tables.go` (the `fletching.json` loader —
`LoadFletching` via the definition Store — plus the
transcribed recipe/tool/alternative/menu/group/diary tables
with TS line citations; 170 recipes, 13 groups, 8 menus,
4 diary tasks, 265 distinct item names, 278 resolved ids:
102 via lowercase gameval, 176 via the fallback table,
3 of those pinning gameval mis-resolutions — opal/pearl/
barbed bolts resolve to the unenchanted ids 879/880/881,
not the enchanted 3818/3822/3826 — and bow-string spool
31052, which has no working cache gameval; all 68 sequence
names, 3 sounds (CUTTING 2605, CROSSBOW_LIMBS 2922,
GEM_CUTTING 2586) and 3 varbits resolve against the real
cache), `item_ids.go` (the 176-entry fallback table),
`diaries.go` (4 diary tasks on `fletching:made`), `shared.go`
(the full Shared loop: `handlePair` recipe resolution with
the TS exact priority — `findBestRecipe` then
`bestRecipeByItemIds`, name-only exact for tools, the
level-gate + members check + `onCanFletch` gate, the
5-tick batch interval, the 3-tick ticks-per-item for
non-feather recipes, item-level gate checks on every
batch, the 1-tick `lastItem` varp 2673 update, the
`fletching:made` emit after every batch, the
`crafting:spun` emit, and the CreationMenu open/close
flow), `recipes.go` (the generic item-on-item handler
plus the Celastrus-bark Fletch action), `spool.go` (fill/
check/empty + `fletching:spool-charges` attribute), and
`fletching.go` (unit registration, `members: true`).
The CreationMenu engine gap is closed by a new seam:
`internal/game/creationmenu.go` (menu construction from
`CreationMenu.ts:44-97` + `PacketSender.ts:1370-1418`) and
`internal/session/creationmenu.go` (the sender primitives),
the `routeDialogueResume` creation-menu pre-branch
(`internal/listeners/npc.go`), and `StopSkillable` clearing
(`internal/game/skills.go`). Two plan corrections landed
during the phase, both verified against the TS encoders:
script 2046 travels on opcode 110 (`WIDGET_RUN_SCRIPT`,
4-byte id — `encodeWidgetRunScript`, `ClientProtocol.ts`),
NOT opcode 170 (`RUN_CLIENT_SCRIPT`, 2-byte id); and the
menu mount must NOT route through `SendChatboxInterface`
(TS `sendCreationMenu` never calls it — it uses
`setChatboxUnclamped` + display-state + sub-interface
directly — routing through it would wrongly set
`chatboxGroupId = 270` and emit `interface:closed`; a test
pins `IsChatboxInterface(270) == false` after send). The
frame-byte test compares all 8 queued frames against
hand-computed bytes (2379, varbit 10670=1, modal unhide,
open-sub 270, two flags ranges, varp 2673=1, the full
165-byte 2046 frame). Hub: 56 of 108 families firable
(60 methods, 4 named overloads), 52 table-only; non-hook
members 29 of 95, Core 12 of 191, unchanged — Fletching
rides the Phase 32/33 `onItemAction` + `onItemOnItem`
families and needed no new hook. No data file was
imported in this phase; `fletching.json` was imported by
the parent 2026-11-20 with Tyler's approval and this phase
built its loader (load-proven, temporary test deleted).
Known degradations, all documented at the port sites:
XP integer truncation (structural, shared with
Woodcutting); quest/Slayer-gated recipes locked
fail-closed; `crafting:spun`, `level-up:popup-opened`,
`fletching:shafts`, and `diary:task` have no producer or
consumer yet; no SkillLevelUp emitter; the force-movement
task stop is unported (no Go seam — the same Woodcutting
gap); spool messages are TS's own (no rsprox capture).
Live: 3 runs × 11 checks, 0 failures (see "What was
verified").

Phase 25 ran the first-quest survey (migration plan §3 item 5
prerequisite) as analysis only: no Go code changed, no quest
ported, no quest picked. `QUEST_SURVEY.md` (repo root) holds the
re-measured inventory (193 quests, 261,277 lines of quest files;
195 registered on a members world), the whole-catalogue sweep (25
of 194 files clean of combat, instancing, and cross-quest flags),
the QuestRuntime engine analysis with the minimal subset a first
quest needs, the Go hook-surface mapping, a ranked shortlist of 5
quests read in full, and the recommendation (Doric's Quest) — the
pick is Tyler's. Verification counts are unchanged from phase 24
(3,799 cases, 17 packages, race clean).

## Known gaps (explicit, not silent)

1. A client can render the world around the spawn after login
   (rebuild + initial sync + a sync frame every tick, verified
   live), walk around it with real collision, SEE spawned NPCs
   standing in the world (verified live), SEE spawned objects
   standing in the world and click them through the hub's
   object-interaction hooks (verified live, phase 13), hear
   area music as it moves (verified live), see ground items
   (verified live),
   equip, drop, pick up, and reorder items with live
   containers/skills/appearance/weight (verified live), chat
   with nearby players and run hub-registered commands
   (verified live, phase 12), examine NPCs/objects/items
   (verified live), TALK to NPCs through the transcript
   dialogue system (verified live, phase 14), and react to
   timers, zones, and gameplay areas through hub hooks
   (verified live, phase 15), watch NPCs wander, aggress,
   and fight with hitsplat sync, kill them, and see them
   respawn through hub death hooks (verified live, phase 16),
   and buy from shops, sell to shops, and trade with other
   players (verified live, phase 17), and open interfaces,
   click widget buttons that dispatch to hub hooks, answer
   entered-amount prompts, and watch interfaces close on
   movement (verified live, phase 18), and hear sounds and
   jingles, see projectiles, board boats with world-entity
   sync, and enter templated instances (verified live,
   phase 21), and be poisoned by poisonous NPCs with the
   orb and damage ticks (verified live, phase 28), carry a
   skull timer that counts down (verified live, phase 28),
   and die with item loss and kept items, respawn at home,
   and leave bones on the floor (verified live, phase 28) — but the only content
   is the date_minutes varp sender (phase 10), the graceful
   outfit + worn-weights effects (phase 22), the Lumbridge
   Guide dialogue variant selector (phase 23), and the engine
   systems' built-in behaviors.
2. RESOLVED (phase 5): saves round-trip on all three backends
   (JSON, SQLite, memory) — a player who walks away from spawn
   and logs out resumes at the walked-to tile, with
   shutdown/autosave/disconnect saves writing. `requestSave`
   coalescing and offline admin ops are NOT STARTED.
3. RESOLVED (phase 7): run-energy drain/restore, the
   destination-flag packet, and the run-toggle listener are
   ported and live-verified — running now tires you out.
   RESOLVED in part (phase 15): the FREEZE/STUN mobility
   gates are ported (timers now exist). RESOLVED in part
   (phase 16): the combat animation-stall gate is ported
   (combat now exists) and NPC drivers exist (wandering,
   aggression, following, retreat, respawn). RESOLVED in part
   (phase 17): the trade gates are ported (movement/combat/
   prayer gates read the Trading-derived status) and the
   duel-order shuffle exception is ported (duelling players
   keep their process-order slots). Movement gaps
   remaining: placement/force-movement gates (need
   teleport/login paths, force movement — see the Game
   notes), no
   dynamic occupancy, and
   `syncWildernessStateForMovedPlayer` (wilderness level +
   "Attack" option on movement) is NOT STARTED. No
   skills content or content beyond the date_minutes varp sender.
4. RESOLVED (phase 8): the deferred flush blocks are ported —
   music area tracking + song sending, the ground-item manager
   + sync, and the NPC-specific-effects queue — all verified
   (music and ground items live over the wire, effects through
   real `FlushTick`). Residual gaps inside those blocks:
   shuffle/unlock depend on plugin events that do not exist
   (the TS fallback runs instead). Jingles were RESOLVED in
   phase 21 (wired + live-verified), and the NPC-effects queue
   gained its first producer in phase 21
   (`sendNpcSpotAnimationSpecific`). The
   area `getMusicTrack` override was RESOLVED in phase 15
   (wired through the area system). Ground-item pickup/drop
   was RESOLVED in phase 9 (see gap 10).
5. Scrypt parameters are verified against Node's `crypto.scrypt`
   defaults via golden vectors, not against a real production
   TSPS password hash.
6. RESOLVED (phase 6): custom-definition overlays
   (`registerCustomDefinitions`/`registerCustomItems`) are
   ported with TS precedence. RESOLVED (phase 14): dialogue
   data loading is ported (`npc-dialogues.json`,
   `npc-dialogue-index.json`, `event-dialogues.json`),
   validated read-only against the real dir;
   `dialogue-types.json` has no loader (grounded gap, pet
   content only) and retired-NPC successors stay empty
   (plugin-private data). RESOLVED (phase 17):
   `ShopManager.initialize()` is ported (shop definitions in
   TS load order with the `onCanStockItem` veto). RESOLVED
   (phase 21): `Sailing.initialize()` is ported (type/dock
   registries, idempotent init, boarding rules, boat
   manager, sailing state).
   `NpcAnimationScanner` is NOT
   STARTED; spawn activation is eager (TS defers most spawns
   per-region near players); `key`-based spawns are skipped
   (generated `NpcIdentifiers` never ported).
7. RESOLVED in part (phase 19): 12 of the 18 packet listener
   files are implemented (equip, drop, switch-slot, item
   actions, pickup, chat, command, object action, the
   item-on-object paths of UseItem, NPC option incl.
   Talk-to dialogue dispatch + the combat attack option,
   trade request incl. trade actions, and interface-action
   dispatch incl. the shop widget branch)
   plus 1 partial (PlayerOption: attack option 1 + trade
   option 2) plus the dispatch-inline `varp_transmit` run
   toggle, the dispatch-inline examine cases, the
   dispatch-inline dialogue_continue resume, the
   dispatch-inline entered-amount/syntax prompt answers,
   the dispatch-inline interface-close case, and the
   dispatch-inline social-packet cases (phase 19), and the
   dispatch-inline world-entity interaction cases (phase
   21: opcodes 220–225 + 214, emit-only, no TS listener
   file); the
   remaining 5 decode and drop
   with named reasons (see the per-listener table), because
   every target system (following, spellcasting,
   appearance-change) is NOT STARTED
   and the hook families those listeners need have no emit
   sites (the hub itself is DONE since phase 10, and 53 of
   108 families fire since phase 28, which added the five
   death families).
   Listener packets that need a walk now route it through the
   walk-to/arrival machinery (pickup, object action,
   item-on-object, NPC option, and trade request via
   walk-to-entity).
8. The rev-242 OpenRS2 entry ships zero XTEA keys, so rebuild
   packets carry all-zero keys (verified: map data still decodes).
   Real-key flow is unit-tested only.
9. DECIDED 2026-11-15 (Tyler): plugin content is ported Go-native,
   piece by piece, behind a Go hook registry — no embedded JS
   runtime, no Node sidecar. The full 790k LOC upstream content
   library is therefore out of scope as a wholesale port; content
   is selected and ported incrementally, with the engine systems
   each piece needs built first. RESOLVED (phase 10): the plugin
   hub and content migration plan are DONE (see the Plugin hub
   notes and `CONTENT_MIGRATION_PLAN.md`); 1 of 577 content
   entries is ported (7 of 577 after phase 34: DateMinutes,
   GracefulOutfit, WornWeights, LumbridgeGuide, SeekingArrows,
   Woodcutting, Fletching). RESOLVED (phase 11): player attributes
   exist in Go (live store on `Mobile`, persistent registry,
   owned save state, hub `persistAttribute`), live-verified
   end to end — plugins can now store state on players.
   RESOLVED (phase 12): chat + commands exist in Go (chat
   encoder, `sendMessage`, public-chat broadcast, command
   registry + hub `RegisterCommand`, examine answers),
   live-verified end to end — players can now chat and run
   commands. RESOLVED (phase 13): the object registry +
   object interaction exist in Go (registry, loc encoders +
   object sync, object-action/item-on-object listeners with
   walk-to-object, hub object families + `getObjectManager`),
   live-verified end to end — objects are now visible and
   interactable. RESOLVED (phase 14): dialogue exists in Go
   (DialogueManager + data loading + transcript playback +
   MultiChatboxPrompt + NPC-click dispatch + hub dialogue
   families), live-verified end to end — NPCs can now talk.
   RESOLVED (phase 15): timers + areas/zones exist in Go
   (timer repository + tick-phase firing, code-registered
   areas + membership evaluation, Wilderness helpers, hub
   zone families + `registerArea`), live-verified end to
   end — content can now schedule timers and react to zone
   and area enter/exit. RESOLVED (phase 16): NPC drivers +
   combat exist in Go (movement coordinator, aggression +
   tolerance, following, respawn, attack cycles, damage
   formulas, hit queue + hitsplat sync, death/respawn,
   prayer, specials, combat XP, attack listeners, hub
   combat families + combat-method providers),
   live-verified end to end — NPCs now move and fight, and
   content can hook deaths, hits, and combat methods.
   RESOLVED (phase 17): shops + trading exist in Go
   (ShopManager + shop flows + Trading + Duelling state +
   trade gates + hub shop/trade families + currency
   registration + trade-escrow save fold), live-verified end
   to end — players can now buy, sell, and trade, and
   content can gate shops, veto stock, register currencies,
   and hook trades. RESOLVED (phase 18): the interface
   runtime exists in Go (interface state + close gates,
   mount/sub-interface/chatbox/tab layering, layout open
   dispatch, action dispatch to hub hooks, entered-amount/
   syntax prompts, the live varp/varbit store), live-
   verified end to end — content can now open interfaces,
   receive widget clicks, prompt for amounts, and read/write
   varps. RESOLVED (phase 19): clans/social exists in Go
   (whole `PlayerRelations` port + live chat gate + social-
   packet decode/dispatch to the hub in all 8 variants +
   friends-chat-snapshot/clan encoders + relations owned
   save state + logout presence-offline), live-verified end
   to end — content can now manage friends/ignores, gate
   chat on relations, and receive every social packet; the
   friends-chat channels + clan system themselves are
   plugin content, not engine. RESOLVED (phase 20): skills
   shared handlers + XP sources exist in Go (the XP gate +
   world rate, the level-up / experience-gained hub
   families, the `skills:*` custom events, the skill slot,
   the `setLevel` guards, skill metadata, the
   `SkillActions` helper, and `getTaskManager`),
   live-verified end to end — content can now gate and
   multiply XP, react to level-ups and gains, hold
   sessions through level-up pop-ups, and pace actions
   through the interval helper; individual skill content
   still ports separately, piece by piece. RESOLVED (phase
   21): sailing/template regions/sounds exist in Go (the
   sailing engine + boat manager + deck areas + world-
   entity sync, private areas + templated instances +
   template-region decoding + region replacements, the
   sound/jingle/projectile/camera/world-entity/graphic
   encoders + senders, the world-entity-interaction hub
   family + the instancing members + the scoped Core
   accessors), live-verified end to end — content can now
   register boat types and docks, board players, build
   instanced scenes, replace map regions, and send sounds,
   jingles, projectiles, and camera moves; the sailing
   SKILL and Construction POH content themselves are plugin
   content and stay NOT STARTED. The engine-systems plan
   in §2 is now EXHAUSTED: all 11 milestones are DONE. What
   remains is content ports (per the plan's §3
   recommendations, piece by piece, with Tyler's direction),
   the surviving pre-existing map/routing findings (gap 11
   — the y=3521–3522 wall leg is RESOLVED in phase 40: it
   is the Wilderness Ditch), the residual gaps named in
   this document, and the HTTP/WebRTC extras. RESOLVED
   (phase 28): poison/venom + skulls + player death exist in Go (the poison clock + effect with
   the 258-entry data table, the orb varp, and save
   round-trip; the skull system with timer + icons + Protect
   Item interaction; the death flow with kept-items rules,
   bones, item loss to the floor, and respawn at home, plus
   the five death hub families), live-verified end to end —
   a cave crawler poisoned a player and the affliction
   survived a logout/relogin round-trip, a skull timer
   counted down live and expired to zero, and a killed
   player respawned with exactly the right items kept. The
   finish-combat slices now stand at four of four: ranged
   (phase 26), spells (phase 27), poison/skulls/death
   (phase 28), presentation (phase 29) — combat is
   finished as a planned engine slice. What remains is
   the residual gaps in gap 15 plus the new phase-29 gaps
   (WeaponProfiles profile layers, `npc-combat-sounds.json`
   death sounds, NPC-with-spell casts, special-attack
   fire sounds).
10. RESOLVED (phase 9): containers/appearance/skills are
    ported, save-integrated, and live-verified (equip/drop/
    pickup/switch-slot/save-round-trip). RESOLVED in part
    (phase 12): the chat-message encoder exists and the 12
    TS-grounded refusal/examine/overflow text sites are wired
    through `sendMessage` (live-verified for the probe hook
    message, the mute refusal, and the examine text); the
    ungroundable sites stay silent with comments, and
    level-up feedback belongs to SkillLevelUp plugin content
    (no `sendMessage` in the TS `SkillManager` level-up path).
    Residual gaps inside those systems: no container/skill
    plugin events beyond the skills families that fire
    since phase 20 (the lifecycle, command, social-packet,
    and skills hook families fire, but `onSkillLevelUp`,
    `onItemEquipped`, and the other content families have
    no emit sites), no bank interface flows
    (plugin content unlocked by the phase 18 runtime, not
    ported), no
    destroy-item widget flow (undroppable items are neither
    dropped nor destroyed), no sound picker call sites or
    combat sound/projectile producers (the sound/projectile
    systems exist since phase 21, but no equipment/NPC-
    combat picker call site and no combat producer calls
    them), no SKILLING content
    (combat XP is granted since phase 16 and the XP gate,
    rate, emits, skill slot, and shared helpers exist since
    phase 20 — but no Woodcutting/Fishing/Mining-style
    skill port grants XP yet), no
    `BonusManager`/weapon-interface updates, bank loading without `withoutLimit` (over-
    capacity saves load only what fits). The `equipment:weights`
    emit site was RESOLVED in phase 22 (live, with
    GracefulOutfit + WornWeights answering it). The item-examine
    price line was RESOLVED in phase 18 (live through the
    varp store). The Wilderness drop check was
    RESOLVED in phase 15 (live, through the area system).
11. Pre-existing map/routing findings, NOT fixed (the
    survivors need TS/cache grounding before any fix; both
    are out of scope for phase 23): (a) the far-WALK bug
    recorded in `docs/phases/PHASE12_PLAN.md` — a single WALK click over
    64 tiles routes nowhere (the Phase 4 route finder
    searches a 128×128 map centered on the source and the
    closest-approach fallback fails for far-outside
    destinations); staged clicks work. (b) RESOLVED in
    phase 40 — the "gateless wall" found by the phase 16
    smoke test (two solid clipped rows at y=3521–3522
    spanning x=3038..3347) IS the Wilderness Ditch: a probe
    against the real rev-242 cache (temporary test, since
    deleted) showed def 23271 "Wilderness Ditch" (actions
    ["Cross","","","",""], size 1x2, clipType 1) with 273
    locs in the band y3521–3522, x3042..3327, faces 0 (81)
    and 2 (192), all type 10; clip(3090,3521) =
    clip(3090,3522) = 0x40100 (the exact flags phase 4
    found), clip(3090,3520) = clip(3090,3523) = 0x0; the
    turn section is 4 locs at (2996,3530–3533), face 3.
    The zero-XTEA theory is dead: the rows are real ditch
    objects, crossed only via the Cross interaction (phase
    40 ported it — live-verified south/north/turn, and the
    wall leg proves walking in without Cross still blocks).
    Do not "fix" the far-WALK bug by widening the search
    map or clearing clipping without grounding in TS
    behavior. (c) Found by the phase 27 smoke test, same
    family: the projectile line from the spawn (3089,3524)
    to a goblin at (3086,3528) is blocked — a magic attack
    selects, `CanReach` fails, the combat routes east
    around the obstacle, the route ends with no clear line,
    and the post-movement check cancels with the
    TS-faithful "I can't reach that!". The NE line to
    (3092,3520) in the same map region is clear (the manual
    Wind Strike landed there), so the region is loaded and
    the SW line hits a real map obstacle, not unloaded
    data. No port bug found; the obstacle's identity is map
    trivia, not investigated further. The smoke moved the
    second goblin due east (3095,3524) and the autocast
    attack fired there.
12. Phase 22 residual gaps (all documented at the port sites,
    none silent): (a) `equipment:effects` producer landed 2026-12-16
    with the EquipmentStats port (`describeEffects`), so
    GracefulOutfit's set-effects line reaches the panel. (b) `skillcape:has-perk`
    has no Go answerer — the SkillCapes plugin
    (`answerPerk`) is not ported, so an Agility/max cape
    never counts as the graceful cape. (c) The login
    bootstrap run-energy frame computes weight from the
    save (`carriedWeightKg`, `bootstrap.go`), bypassing
    the `equipment:weights` overrides; the first tick frame
    corrects it. (d) The other `EquipmentEffects` modifier
    families (hit/prayer/special/status) are NOT STARTED,
    and the Core `ItemDefinition` surface stays table-only
    (content reads names/weights through the player's
    installed definition source).
13. Phase 23 residual gaps (all documented at the port sites,
    none silent): (a) `lumbridge-guide:amulet-status` has no
    Go answerer — the Guardians of the Rift Amulet unit
    (`status`, with its `gotr_amulet_of_the_eye_obtained`
    attribute read, `quest:is-complete` query, and four-
    variant ownership check) is not ported, so the NORMAL
    variant always plays in production; the LOST branch is
    unit-covered and was observed live only through the
    removed probe. (b) The repo's `{}` dialogue starters
    lack the guide's entries — the `npc-dialogue-index.json`
    mappings for NPC ids 306, 1179, 1181, 3393 and the
    `npc-dialogues.json` "Lumbridge Guide" record (7
    variants, 14 branches) — so with starter data Talk-to
    yields no pages; the need is documented in
    `docs/phases/PHASE23_PLAN.md` and nothing was copied from upstream.
    (c) The remaining 5 upstream variants (astral-contacts,
    treasure-trails, tarnished-locket) have no selectors in
    Go; they are other content pieces' concern.
14. Phase 27 residual gaps (all documented at the port sites,
    none silent): (a) Ancients/Lunar/Arceuus spellbooks are
    NOT STARTED (tables, handlers, Lunar routing beyond a
    documented drop). (b) Bind/curse/freeze application is
    plugin content — the phase emits `magic:utility-effect`
    and nothing applies a freeze until its plugin ports.
    (c) Vengeance and other Lunar utility spells are NOT
    STARTED. (d) Spell-on-object (opcode 2) is NOT STARTED
    (needs a hub family). (e) `ApplyChargeMaxHit` has no call
    site — it needs the `GetMagicHitBounds` seam; do NOT wire
    it via `ModifyMagicMaxHit` (wrong order). (f) NPC-target
    god drains have no seam (no NPC level setter); TeleBlock
    sends no effect-timer frame (no sender seam). (g) Magic
    Dart Slayer's-staff rules, the ElementalStaves plugin
    (staff rune coverage — without it a staff of air does not
    cover the air rune on combat spells, TS-faithful), and
    the Barrows Ahrim's autocast exception are NOT STARTED.
    (h) Animation/graphic/projectile/sound production is
    Phase 29: `StartCast` is a deliberate no-op, so a cast
    sends no projectile frame. (i) `ItemAliases`, rune-pouch
    sources (no-source default), the alchemy confirm dialogue
    (fail-closed), the click-delay system, and `Player.SendTab`
    are NOT STARTED. (j) Production data gaps, found by the
    smoke test and RESOLVED 2026-11-17 (Tyler-approved
    verbatim import, SHA-256 verified): the repo now ships
    `item-alch.json` (16,750 entries) and
    `item-gameplay.json` (27,407 entries) — without them
    every alchemy cast was refused and no weapon had a
    weapon-interface name. The import also unblocked
    deathComponents splitting (phase 30, gap 15b).
    (k) The alchemy XP
    table values (Low 4000 / High 20000) are verbatim TS
    dead data — TS pays its own listener constants 31/65,
    and Go mirrors that exactly.
15. Phase 28 residual gaps (all documented at the port sites,
    none silent): (a) No live PvP attack can start at all —
    `CanAttackByPolicy` denies PvP with no opinion, and the
    allow comes from the Wilderness plugin's `canAttack`
    (`Wilderness.plugin.js:469`), which is NOT ported; the
    skull trigger is unit-covered only, and the head-skull
    icon on the wire was not directly observed (it needs
    player-update frame parsing). (b) deathComponents
    splitting is DONE since phase 30
    (`splitIntoComponents`, `PlayerDeath.ts:353-360`;
    the 10 gameplay entries — Nightmare staves
    24423–24425, Avernic treads variants 31091–31097 —
    split in Wilderness PvP deaths; unit-covered only,
    since live PvP is still blocked — see (a)). (c) No grave — the `onPlayerDeathDrops` hook
    exists and fires, but no grave content answers it, so
    drops go to the floor; TS `PlayerDeath.ts` itself opens
    no death interface (only `sendInterfaceRemoval`, which
    Go ports), so death presentation is the message + jingle
    90 + the death animation 836 (phase 29). (d) Poison residuals: spell-effect poison has
    no call site, cure items are NOT STARTED (no
    antipoison/serum consumption path), and an NPC's
    `poisonImmunityTimer` is never started by core (nothing
    grants NPCs immunity). (e) RED skull has no core call
    site — `handleSkull` always applies WHITE; item skulls
    (amulet of avarice, cape of skulls) are plugin content.
    (f) Death-rule residuals: `keepsEverything` is always
    false (no rights field), Barrows items are treated as
    ordinary untradeables, and there is no Ironman
    loot-owner rule. (g) Death animation 836 is recorded
    and sent since phase 29 (player death anim + NPC
    definition death anims at the combat call sites). (h) The
    poison clock's counter is the protection dose only —
    a fresh poison has counter 0, which is TS-faithful, not
    a bug; the coordinator's first smoke run failed its own
    check on this before the expectation was corrected.
16. Phase 32 residual gaps, as closed or remaining after
    phase 33 (all documented at the port sites, none
    silent): (a) The Woodcutting sub-units EXCEPT the Guild
    are DONE (EntTrunk, ThickVines, Shrine, ClueNests,
    CrystalAxe, InfernalAxe — phase 33). The Guild is NOT
    STARTED (incl. `data/woodcutting-guild.json`, NOT
    imported: the import needs Tyler's approval; `isInGuild`
    stays false and `invisibleBoost` stays 0 in the core
    (d) CLOSED in phase 66: the Guild landed by
    transcription (gates/cave/vine/roots/diary sections;
    `isInGuild`/`invisibleBoost` real) — see gap 49.
    (e) The Farming slice Woodcutting pulls
    (`Redwood.Farming.js` → `Core.Farming.js`) is 2 constants
    only (`DEPLETION_ROLL` 11, `REGROW_TICKS` 200) — Farming
    itself is NOT ported. (b) CLOSED in phase 33: the stump
    model-map + treeId+1 legs now run from a load-time memo
    (`StumpByTreeID`, cross-checked against the real cache).
    (c) CLOSED in part in phase 33: the face-tree step now
    runs (`Player.ForcePositionToFace`); the ForceMovement
    tick-skip still cannot run — no ForceMovement field or
    system exists in Go — and the player sync encoder does
    not yet send face updates (state + flag are set; clients
    do not see the turn). (d) XP is truncated to an integer
    (37.5 → 37): structural, the Go SkillManager stores
    `[]int` while TS stores tenths as floats — a fix would
    retype the XP pipeline, out of scope. (e) CLOSED in
    phase 33: interaction distance is the TS footprint rule
    (`GameObject.ts:151-155`, sizes from the cache
    definitions at load). (f) CLOSED in phase 33:
    `treeAt`'s template path now checks
    `World.getRemovedObjects()` (new `RemovedObjects()` on
    `ObjectManagerAPI`). (g) `equipment:effects` is
    producerless, so the Lumberjack set-text handler never
    fires. (h) No SkillLevelUp emitter exists yet, so the
    level-up pause never fires. (i) The `onItemAction` seam
    does not port the `item:operated` custom emit or the
    `subOption` fill-in, and the widget-action emit sites
    remain gaps. (j) Nest drops are unit-covered only (1/256,
    members-only; unobserved live) — as are all six phase-33
    sub-units live (no Ent kill/chop, vine clearing, clue
    roll, or crystal/infernal Check observed over the wire).
    The Infernal burn never fires until Firemaking lands
    (`firemaking:log-xp` unanswered). (k) The hub-contract
    lesson from phase 32 is recorded in the Plugin hub notes:
    hub surfaces installed after plugin Load must be resolved
    lazily, and `TaskManager.Schedule` runs only on the tick
    goroutine — content registering a startup hook that
    schedules tasks will race; the race detector caught exactly
    that in-phase. (l) The clue-nest box-true path needs
    `forceAdd`, which Go has no form of, and no answerer can
    set it — rolls always ground-drop. (m) The vine tool-use
    handlers are registered by name (one `OnItemOnObjectNamed`
    per axe display name × chop name + Rake × Vines) because
    `ItemOnObjectEvent` carries no object definition; the
    hub's name match is the group filter. (n) The clue-nest
    Wilderness ring check reads `*game.Wilderness` through a
    type assertion on the Api's AreaManager; if the manager
    is ever wrapped, the ring silently stops doubling — a
    `SetWilderness`-style installer would remove the
    fragility. (o) Respawn is scheduled at death dispatch in
    Go, vs at remove() time in TS — a documented divergence
    in `combat_death.go`.

17. Phase 34 residual gaps (Fletching; all documented at
    the port sites, none silent): (a) XP integer truncation
    is structural (shared with Woodcutting — the Go XP
    grant takes an integer where TS takes a float). (b)
    Quest/Slayer-gated recipes are locked fail-closed
    (no quest/Slayer state exists to check against yet).
    (c) `crafting:spun` HAS a producer since phase 44
    (Spinning emits it per spun item; the spool absorbs
    live — see the phase-44 paragraph), `level-up:
    popup-opened` is never emitted, `fletching:shafts`
    is answered but has no consumer yet, and `diary:task`
    has no consumer — the last three are honest dead ends
    until their counterpart systems land. (d) No SkillLevelUp
    emitter exists (same gap as Woodcutting). (e) The
    force-movement task stop is unported (no Go seam —
    the same Woodcutting gap 16 item). (f) Spool messages
    are TS's own text; no rsprox capture exists to confirm
    the exact live strings. (g) Only the three smoke legs
    (shafts, stringing, spool fill) were observed live;
    the other 167 recipes, the diary tasks, and the
    chisel/hammer paths are unit-covered only. (h) The
    CreationMenu seam sends the menu through the session
    primitives directly (per TS), not through
    `SendChatboxInterface` — see the Phase 34 paragraph
    for the grounding; the `routeDialogueResume`
    pre-branch and `StopSkillable` clearing are the only
    listener/session touch points. (i) The duplicate
    event-name constants the workers produced
    (`FletchingMadeEventName` vs `MadeEventName`, same
    value) were unified by the coordinator — the emit site
    uses `MadeEventName` only.

18. Phase 35 residual gaps (Fishing; all documented at
    the port sites, none silent): (a) XP integer truncation
    is structural (shared with Woodcutting/Fletching — the
    Go XP grant takes an integer where TS takes a float).
    (b) MinnowPlatform is NOT STARTED (needs an
    NPC-relocation seam — Go NPCs have no `moveTo` — plus
    Kylie access, row boats, and the minnow exchange).
    (c) The AnglerOutfit Gita exchange is NOT STARTED
    (needs `onItemOnNpc`, still table-only, plus
    `npc-dialogue:*` emitters and the Gita transcript).
    (d) The Guild door is NOT STARTED as a gate (the door
    mechanism now exists since phase 48 — `door:toggle` +
    the pass-through machinery, door id 422 at (2611,3394,0)
    — but the 68 Fishing guild gate is unported); the Guild
    invisible boost (+7) IS ported. See gap 31(h). (e) The infernal
    cook never fires (`cooking:raw-xp` has no answerer
    until Cooking lands). (f) Clue bottles fall to the
    ground, never into the inventory (no Go `forceAdd`).
    (g) The Angler set text never fires (`equipment:effects`
    has no producer). (h) Quest gates always pass (no
    QuestRuntime; TS-faithful OPEN). (i) No SkillLevelUp
    emitter exists (same gap as Woodcutting/Fletching), so
    `level-up:popup-opened` never fires. (j) `diary:
    is-complete`, `fishing:continue`, `fishing:tool`,
    `fishing:interval`, `fishing:catch-chance`,
    `fishing:attempt`, `fishing:catch`, `fishing:success`,
    `fishing:junk`, and the `storage:` queries have no
    answerer (documented defaults). (k) The session holds
    the NPC pointer, not the world NPC index — stricter
    than TS. (l) `variant.baitless` is unexpressible (no
    Baitless field on `ToolVariant`). (m) No ForceMovement
    check in the loop (no such system in Go). (n) Only the
    four smoke legs (net, bait rod, fly rod, full
    inventory) were observed live; the harpoon/crystal/
    infernal/karambwan/Rada's/spirit-flake/clue-bottle/
    guild legs are unit-covered only, and spot
    depletion/movement (the 1/90 random move) was not
    observed live. (o) `PARK_NET` table chance `[[20,20]]`
    and the minnow chart `[24,148]` are upstream
    estimates, not measured curves; `DARK_CRAB_POT` relies
    on TS defaults.

19. Phase 36 residual gaps (Cooking; all documented at
    the port sites, none silent): (a) XP integer truncation
    is structural (shared with Woodcutting/Fletching/Fishing
    — the Go XP grant takes an integer where TS takes a
    float). (b) Unanswered queries all fail-closed:
    `skills:level-boost` → 0, `skills:actions-per-cycle` →
    1, `diary:is-complete` → false, `quest:is-complete` /
    `quest:is-started` → false, `hunter:rumours-completed`
    → 0, `skillcape:has-perk` → false (documented
    defaults). (c) The Lumbridge Castle range (object 114)
    is refused without Cook's Assistant (no Go answerer for
    `quest:is-complete`). (d) `duringQuest` foods
    (`tbwt_raw_karambwanji`) and `rumours` foods (6 hunter
    meats) never cook. (e) Hosidius Kitchen bonus is 12,
    never 25 (no `diary:is-complete` answerer). (f) The
    infernal-harpoon cook is unit-covered only
    (`TestTryCookFishFiresAnswered` + `TestAnswerRawXP`);
    never observed live. (g) No SkillLevelUp emitter exists
    (same gap as Woodcutting/Fletching/Fishing), so
    `level-up:popup-opened` never fires. (h) No ForceMovement
    check in the loop (no such system in Go). (i)
    LeapingFish/Churn offcuts ground-drop via
    `DropGroundItem` (no Go `forceAdd` — the Wiki outcome,
    unconfirmed in TS). (j) Wine banked leftovers go to the
    first tab with a free slot (no Go `GetTabForItem`).
    (k) `cooking:cooked` has no Go emitter (the cooking
    package defines the request type; nothing emits it).
    (l) Gnome reads the used item from the inventory slot at
    handler time (`PluginItemActionEvent` carries no Item
    reference). (m) Only the three smoke legs (fire, range,
    wine) were observed live; Gnome, Churn, SacredEel,
    LeapingFish, doughs, karambwan, and the other 167 recipes
    are unit-covered only. (n) The Phase 35 gap 18(e) is now
    closed at the unit level: `cooking:raw-xp` HAS an
    answerer (this phase), so the infernal cook can fire;
    it still awaits a live observation.

20. Phase 37 residual gaps (gateway; all documented at
    the port sites, none silent): (a) The external
    runelite-gateway process was NOT run — this phase
    makes the Go server serve what that process reads
    (jav_config + worldlist); running RSProx end to end
    is a separate step. (b) `s.Port(opts.Port)` is computed
    in `buildServer` for the gateway and again in `main.go`
    for `ListenAndServe` — the computation is identical
    and deterministic, but on an invalid port value the
    fallback warning logs twice (invalid-port path only).
    (c) The full `go test -race ./...` run does not pass
    cleanly on this tree under load (see "What was verified
    in this run"): the same run fails on the clean phase-36
    tree, so it is pre-existing — one genuine data race in
    the combat-cycle source (`SetCombatCycleSource` vs
    `combatCycle()`, `internal/game/combatant.go:484-495`)
    plus timing-sensitive savewiring tests and the known
    `TestEngineTicksAtRate` flake. None of it is phase-37
    code. (d) The gateway advertises type flags 0 /
    activity `tsps` (the TS default) because the Go world
    definition carries no world-type source; a game mode
    that claims a world type would need a `setWorldType`
    equivalent wired into the gateway target first.
    (NOTE: the phase-38 race run passed 22/22 clean, so
    the (c) failure did not reproduce there either — the
    combatant race remains unverified, worth a look, not
    this phase's scope.)

21. Phase 38 residual gaps (`::item`; all documented at
    the port sites, none silent): (a) For ids / amounts
    >= 2^63 the Go parser saturates at math.MaxInt64 while
    JS keeps a float, so the success message prints
    `9223372036854775807` where TS prints
    `100000000000000000000` (and ids >= 2^63 do not exist
    in the cache anyway); the inventory behaviour is
    identical — the divergence is the printed number only.
    (b) `::give`, `::items` (search UI) and every other
    admin command in `AdminCommands.plugin.js` are NOT
    STARTED — `::item` is the only command registered.

22. Phase 39 residual gaps (NPC spawns + npc-combat-defs /
    npc-animations / shops; all documented at the port
    sites, none silent): (a) Elena: the spawn file's only
    keyed entry (`{"level":0,"name":"Elena","x":2592,
    "y":3336,"key":"ELENA"}`) is dropped — Go has no
    `NpcIdentifiers` table, so the loader warns `Unknown
    NpcIdentifiers key "ELENA"` and skips her. TS resolves
    ELENA → 1102 and spawns her. The file stays verbatim;
    do not hand-edit an id into it. (b) Tool Leprechaun:
    45 entries carry `"id": 0`. Both TS and Go keep id 0
    (0 < cache NPC count 16,876), so both spawn NPC 0 at
    those tiles — parity, but the upstream data is suspect;
    do not "fix" the ids. (c) Eager spawning: TS defers
    most spawns in `pendingByRegion` and activates them
    near players; Go spawns EAGERLY — every accepted record
    becomes a live NPC via `QueueAddNPC`
    (`internal/game/spawns.go` header). The
    deferred-activation machinery is NOT STARTED.
    Consequence, measured: the add queue drains at
    `QueueDrainCap` 150/tick (600 ms/tick), so 30,827
    spawns take ~206 ticks ≈ 124 s to fully drain, in file
    order (not geographic); Lumbridge-area entries span
    file idx 0–20124 (goblins ~tick 17 / ~10 s, chickens
    ~tick 55 / ~33 s, last Lumbridge entry ~tick 134 /
    ~80 s). Boot cost itself is negligible: 2.85 s → 3.09 s
    to the started line (+0.24 s). (d) No shop opens by NPC
    click: RESOLVED (phase 41) — the Shopkeepers plugin is
    ported (`internal/content/shopkeepers/`;
    `onAnyNpcInteraction` firable; 669 bindings installed
    at boot; 19 item + 13 point currencies registered) and
    shops open, buy, and sell live (see "What was verified").
    The Go loader parses `npcInteractions` now, and the
    ShopManager's 487 shops have a client-reachable trigger
    — including the General Store (shop 0), whose own
    `npcInteractions` is empty in the file. (e) Forester cache name: NPC
    12119's rev-242 cache name is literally `"null"`; the
    spawn file carries "Friendly Forester" and the spawn
    uses the file name. TS reads the same cache, so parity
    holds; noted, not a defect. (f) Live legs (smoke39,
    real rev-242 cache, run singly): presence 7/7
    (Edgeville set in sync; the first attempt failed 2
    checks — Imp 5007 ~30 tiles and Banker 1613 ~35 tiles
    away, beyond the ~15-tile NPC view distance — so the
    presence set was corrected to NPCs within ~13 tiles),
    lumbridge 6/6 (Forester 12119 radius 0 at (3096,3238)
    first-seen 1 s; Dark wizard 512, Banker 1613, Man 9392,
    Fishing spot 1525 all 6 s), chickens PASS (7 chickens
    1174 in view), goblins PASS (5 goblins near
    (3002,3206)), wander PASS (Shop keeper 2821 moved
    (3080,3511) → (3079,3512) within radius 3; Forester
    12119 unmoved in 60 s), respawn PASS (Goblin 3036 died,
    death anim 6182 on the wire, count in the circle 1 → 0
    → 1, i.e. the respawn clone fired for a file-loaded
    spawn), combatanims PASS (Goblin 3036 attack 6184 /
    block 6183 / death 6182 all on the wire — the
    npc-combat-defs.json values, not the cache scanner's
    guesses). The two legs were retargeted from the
    Edgeville rats to the Goblin House goblins because the
    rats live inside a walled pen (cache clip grid + walk
    probe: the player stops at (3117,3485) and combat
    cancels with "I can't reach that!") — correct game
    behavior for attacking through a wall, not a port bug;
    see `docs/phases/PHASE39_PLAN.md` Results. The `walkprobe` mode stays
    in the smoke39 driver as the pen-access diagnostic (it
    FAILs by design).

23. Phase 40 residual gaps (Wilderness Ditch; all
    documented at the port sites, none silent): (a) The
    ForceMovement execution path exists now
    (`internal/game/forcemovement.go`: type, task, click
    delay, mobility INVALID gate, sync view), but the ditch
    is its ONLY consumer — no other ForceMovement
    producers are ported (agility obstacles, knockbacks),
    and there is no general ObstacleRunner. The forced-walk
    area fallback (`requestWalk` 406-413,
    `area.handleForcedWalk`) is still absent, and
    `Player.Busy()` still does not exist (Go has no Busy();
    the object-action listener's `busy()` still
    degenerates to the hitpoints term — the ditch does not
    need it). (b) The needsPlacement INVALID gate
    (`MovementQueue.ts:350-351`) is still not consulted in
    `getMobilityIgnoringFreeze` — deliberate, needs its own
    verification; `MovePlayerTo` now sets NeedsPlacement,
    so the field is live, but the gate stays a gap. (c) No
    Wilderness entry warning or dialogue exists — checked:
    neither `WildernessDitch.plugin.js` nor
    `Wilderness.plugin.js` has one, so first entry is
    silent in TS too; nothing to port. (d) The click-delay
    gate reads the world cycle through the existing
    `combatCycle()` source — no second cycle source was
    added (see `forcemovement.go`); a second Cross within
    250 ms is consumed silently (unit-covered; the live
    legs cross once each). (e) Live legs (smoke40, real
    rev-242 cache, run singly): ditch-south PASS 4/4
    (landed (3090,3523), anim 6132, sound 2462 delay 25),
    ditch-north PASS 4/4 (landed (3090,3520)),
    ditch-turn PASS 4/4 (landed (2998,3530)), ditch-wall
    PASS (walked north without Cross, stayed
    (3089,3520)). Arrival-tile finding, verified live: a
    diagonal corner tile does NOT reach a 1x2 solid
    (`reachRectangle1` — only side-adjacent tiles reach),
    so the player steps to the side-adjacent arrival tile
    before jumping, and lands 3 tiles from the ARRIVAL
    tile, not from the click-time tile; the turn leg's
    north-adjacent tile (2996,3531) is itself a ditch piece
    (walled), so its arrival is the west side (2995,3530).
    (f) `Task.OnStop` is a new general mechanism (fires
    once, only via `Stop()`, never when a task finishes by
    returning done) — only ForceMovementTask uses it so
    far.

24. Phase 41 residual gaps (Shopkeepers; all documented at
    the port sites, none silent): (a) General
    `registerNpcInteraction` (definition contributions incl.
    teleport/dialogue actions, priority-100 loader sources)
    stays table-only — Shopkeepers uses `Hub.
    AddNpcClickHook` for its custom bindings instead, which
    claims the same slots in the same order relative to
    every other hook. (b) `onBeforeNpcInteraction` and
    `onNpcsInteraction` stay table-only (the transcript
    still has NOT moved into the emit, and StartDialogue
    has NOT narrowed to static bindings only — the NPC
    click listener still degenerates Talk-to to the
    dialogue start before the emit). (c) A slot-1 custom
    binding would reach Go's Talk-to-only StartDialogue
    before the emit, while TS runs it in `handle()` first;
    unobservable today (`custom-shops.json` is empty — zero
    custom bindings in production) and documented in
    `shopkeepers.go`. (d) `registerPointCurrency`
    consumers (BountyHunter, LMS, etc.) are NOT ported —
    the export exists for them; only the 13 generic point
    currencies the plugin itself registers are live.
    (e) A shared trader with no subscriber AND no Default
    version leaves the click unhandled (TS-faithful —
    `tradeVersion` returns false and nothing claims the
    click), live-verified on NPC 1943. (f) The shop-open
    frame's currency item is -1 (65535) for every non-COINS/
    non-BLOOD_MONEY currency, Tokkul included — TS
    `currencyItemId` (`ShopManager.ts:1299`) is the same
    hardcoded switch, so the Go port matches it exactly;
    the Tokkul payment itself is live-proven (copper ore
    bought for 4 Tokkul). (g) The two live-found fixes:
    the NPC-arrival closure now validates identity/HP/
    plane only (`listeners/npc.go`, grounded in
    `MovementQueue.ts:1696-1704` — a wandering NPC stepping
    off its click-time tile no longer drops the
    interaction; a transform mid-walk still drops it,
    unit-covered) and `tradeVersion` now falls back to the
    first name ending ` (Default)` when no subscriber picks
    a shop (`Shopkeepers.plugin.js:155-171` — the Default
    fallback lives in tradeVersion itself, not in a
    subscriber). (h) Live legs (smoke41, real rev-242
    cache, run singly, 32 checks, 0 failures): shop-open
    7/7, shop-buy 7/7 (stock 5→4 on re-open), shop-sell
    7/7 (stock 5→6 on re-open), shop-shared 3/3,
    shop-tokkul 8/8. Arrival finding: the TzHaar gem-store
    NPC cannot be routed to from 3 tiles south (2464,5152)
    — the counter/wall blocks the route — so the tokkul leg
    seeds adjacent (2464,5150); a routing observation, not
    a shop bug.

25. Phase 42 residual gaps (Mining; all documented at the
    port sites, none silent): (a) The calcified-water cycle
    and the ancient-essence spot movement run on the
    MiningTask, so they start on the first Mine, not at
    boot (a Register-time TaskManager capture reads nil
    per the hub contract; a startup hook would Schedule
    off the tick goroutine). (b) No `forceAdd` in Go —
    clue geodes (and gems) ground-drop when the inventory
    is full. (c) XP integer truncation (17.5 → 17, infernal
    Smithing 3.6 → 3) — same gap as 16–19. (d)
    `player:interaction-cleared` / `player:emote` /
    `level-up:popup-opened` handlers are registered but
    their emitters do not exist in Go yet (the level-up
    pause never fires); no SkillLevelUp emitter exists.
    (e) `mining:level-boost`, `mining:respawn-ticks`,
    `mining:tool`, `storage:room`/`storage:gather`,
    `pets:skilling-roll`, `treasure-trails:*`,
    `combat-achievements:tier` are answer-only/defaults —
    no producers in this phase (Mining Guild needs the
    level-boost + respawn-ticks answers; the coal bag
    needs storage; geodes fall back to an inventory+bank
    name scan with no CA factor). (f) Motherlode Mine and
    Shooting Stars are separate plugins, NOT STARTED; the
    Mining Guild is NOT STARTED (no data file; needs the
    answers in (e)). (g) No Prospect action on rocks —
    the only Prospect action is Crashed Stars / Shooting
    Stars, a separate plugin; Mining registers Mine only.
    (h) The plugin's `ROCKS[].objectIds` numeric literals
    contradict the rev-242 cache (copper 7453/7484 are a
    door and a wall pile) — TS never reads them in the
    loop, registration is by object name and depletion
    resolves from the runtime loc's gameval, so the Go
    tables store NO rock object ids. (i) Sub-units
    unit-covered only, not observed live: AncientEssence,
    CalcifiedWater, ClueGeodes, CrystalPickaxe,
    InfernalPickaxe, ProspectorOutfit, Saltpetre,
    VarrockArmour (the live legs cover the core loop:
    copper/tin, depletion, full-inventory, walk-away).
    (j) Essence rocks (15410/16687/34773) have NO
    placements in the rev-242 cache — the essence mine
    region appears unloadable, so the essence leg is
    unobservable live. (k) The ores-mined varp is
    `tracking_ore_mined`, cache varp id 4526, load-proven
    against the real cache.
26. Phase 43 residual gaps (Smithing; all documented at
    the port sites, none silent): (a) XP integer truncation
    (smelting 6.2 → 6, gold 22.5 → 22, `xpPerBar` 12.5 → 12;
    superheat steel 17.5 → 17, iron 12.5 → 12, silver 13.7
    → 13; infernal Smithing 3.6 → 3 already noted in gap
    25(c)) — structural, same gap as 16–19/25. (b) No
    `SkillLevelUp` emitter; `level-up:popup-opened` never
    emitted in Go (session pause dead). (c) Quest gates
    fail-closed (`quest:is-complete` unanswered): blurite
    smelting, cannonballs, dragon forge locked; Spears
    fail-open per TS. (d) `skillcape:has-perk` unanswered
    (goldsmith XP boost never applies); coal bag
    `storage:amount`/`storage:take` unanswered;
    `skills:level-boost` / `skills:actions-per-cycle` /
    `skills:produced` unanswered. (e)
    `smithing:anvil-access` unanswered (Dorics Quest
    unported). (f) Full-inventory production is
    TS-faithful: Smelting/Sessions/Anvil contain no
    inventory-space check, so smelting 1 bronze bar with a
    28/28 inventory still produces the bar (consumed
    ingredients free the slot); the refusal only bites for
    multi-output products — smithing nails (15 per bar)
    with 2 free slots produces 0 nails, 0 XP, bar
    unconsumed (live-verified in smoke43). (g) Station
    snapshots hold the location only: Go has no
    getTeleportSerial / getArea, so a teleport that lands
    back on the same tile does not stop a session. (h)
    Dismantle prompt uses Go's `OptionDialogue` (group
    219); TS uses `sendMultiChatboxPrompt` — no Go seam for
    the latter exists. (i) `dialogues.go` helpers belong in
    `common.go` on merge; `Cycle` on the hub
    `SpellOnItemEvent` is a Go-only addition. (j) Blast
    Furnace NOT STARTED (separate minigame phase); Giants'
    Foundry NOT STARTED. (k) Sub-units unit-covered only,
    not observed live: Cannonballs, Gear (ring of forging /
    Varrock armour), Godswords, DragonShields, Spears,
    Superheat (incl. the new `onSpellOnItem` seam — built
    but no live spell cast was run; the live legs cover the
    core loops: smelt, smelt-menu, anvil, walk-away,
    ore-on-furnace, bar-on-anvil, full-inventory).

27. Phase 44 residual gaps (Crafting; all documented at
    the port sites, none silent): (a) XP integer truncation
    (leather gloves 13.8 → 13, snelm 32.5 → 32, pot 6.3 →
    6, gold ring 15 stays 15) — structural, same gap as
    16–19/25/26. (b) No `SkillLevelUp` emitter;
    `level-up:popup-opened` never emitted in Go (session
    pause dead). (c) `skills:level-boost` /
    `skills:actions-per-cycle` / `skills:action-interval` /
    `skills:produced` unanswered (defaults: boost 0, 1
    action per cycle, tabled interval, emit with no
    consumer). (d) Quest gates fail-closed
    (`quest:get-stage` unanswered): pot lids (One Small
    Favour, stage 34) locked; gem sickles
    (`crafting:gem-sickle-allowed` unanswered) never
    allowed. (e) `sendMultiChatboxPrompt` DOES have a Go
    seam after all (`Api.SendMultiChatboxPrompt`, installed
    at boot) — the plan's gap 27(e) premise was outdated:
    perfect jewellery (both moulds) and gem sickles DO
    prompt; recorded here so the plan's correction is
    visible. (f) `diary:is-complete` unanswered: the
    Seers' Village 2-tick flax spin never applies; always
    3 ticks. (g) Limestone carving never fails (live
    failure below 40 has no known rate or line — every
    carve succeeds). (h) Combine counts only plain pieces;
    Go has no presets, so plain == total (simplification,
    not a divergence in this codebase). (i)
    `crafting:made`, `pottery:fired`,
    `crafting:light-orb-made`, `crafting:gem-sickle-made`
    emitted with no Go consumer. (j) CLOSED in phase 66:
    CraftingSpells landed (the hub families it waited on
    arrived in phases 43/45) — see gap 49.
    (k) Sub-units unit-covered only, not observed live:
    weaving, battlestaves, snelm, limestone, light orbs,
    buttons, gem sickles, perfect jewellery (two-mould
    prompt), amethyst, glassblowing, silver jewellery,
    combine, hunters' pouches. (l) Port-site notes: no
    `Api.EmitCanUseItem` passthrough (the jewellery
    `emitCanUseItem(..., "craft")` gate is skipped);
    the wheel object anim is sent to the spinning player
    only; pottery/spinning station snapshots hold the
    location only (no teleport serial / area — same gap
    as 26(g)). (m) Full-inventory refusal cannot bite
    for 1:1 Crafting recipes: `canGrantAfterConsumption`
    previews after deleting the material, so the output
    always fits in the freed slot (TS-faithful; the
    smoke44 full-inventory leg's premise was corrected
    live, not the engine). (n) Zenyte gem-cut XP is 50
    in `crafting.json` (OSRS says 200) — ported as-is
    per the verbatim-import rule.

28. Phase 46 residual gaps (Bank; all documented at the
    port sites, none silent): (a) Bank PIN NOT STARTED
    (`emitCanBank` gate degrades to proceed — the bank
    opens without a PIN, as TS does by default). (b)
    BankSpace capacity always 1410 (the F2P/members
    capacity curve needs `bank-space.json`, flagged for
    Tyler's import approval — see the phase-46 plan §5).
    (c) BankDepositBooth (interface 192, deposit-only)
    NOT STARTED. (d) Platinum-token / rune-pouch-note
    exchanges, banknote un-noting on the banker, and
    Grand Exchange "Collect" NOT STARTED. (e)
    Configure-Charges op 9 NOT STARTED; incinerator
    destroy is an event only. (f) `Bank.withoutLimit`
    approximated via merge-then-grow. (g) Save-request
    hints skipped (no bank save seam). (h)
    `releaseInterfaceInventories` on close is a session
    gap. (i) `bank:withdrawn-items` approximates item
    identity by id presence. (j) The frozen
    `isOnEntityRouteEnd` dry run (MovementQueue.ts:1542)
    is still degenerate: a frozen player at a counter
    gets "I can't reach that!" instead of the route-end
    branch. (k) Talk-to on a banker is handler-only no longer:
    the banker transcript plays since phase 47 (Banker 1618
    live-verified in smoke47 via the name fallback to the
    generic `Banker` page; `npc-dialogues.json` imported,
    45,911,508 bytes, 3,374 records, load-proven). The
    location-specific banker pages (`Banker (Etceteria)`
    etc.) still need the real `npc-dialogue-index.json`
    import — see gap 30. (l) Tabs, search,
    and drag are unit-covered only, not observed live
    (the live legs cover open/deposit/withdraw/persist/
    full/close/banker). (m) LIVE-FOUND ENGINE FIXES in
    this phase, both TS-grounded and live-verified via
    the banker leg: `canInteractWithUnreachableNpc`
    (MovementQueue.ts:1923-1928) ported in
    `internal/game/movement_queue.go`, and the NPC click
    path (`internal/listeners/npc.go`) switched from
    `WalkToTile` + `ReachedObj` to the queue's
    `WalkToEntity` at range 1 (NPCOptionPacketListener
    .ts:78-93) — the old shape could never arrive at a
    counter NPC. Unit tests in
    `internal/game/movement_counter_test.go` (4 tests:
    immediate + arrival-tick + blocked-ray + guards);
    the temporary real-cache probe test was deleted
    after use. Both banker tiles were verified across
    runs (the harness picks a random 1618: (3090,3243)
    ending (3092,3243), and (3090,3242) ending
    (3092,3242)).

29. Phase 45 residual gaps (Magic slice 1; all documented
    at the port sites, none silent): (a) Lunar DONE in phase
    51 (core: 18 non-teleport spells + Vengeance + Vengeance
    Other + Spellbook Swap, live-verified; the Vengeance
    Other XP discrepancy is RESOLVED — `EffectSpells.ts:207`'s
    10000 is a dead value, the only paying path is
    `LunarSpells.ts:253` (108), and the Go table + test now
    agree on 108). Residuals carried to gap 34: Dream Mentor
    gates fail closed (no `quest:is-complete` answers), no
    SendEffectTimer seam (Vengeance cooldown is a
    cycle-stamped attribute, no effect-timer frame),
    Monster Examine's live click route unwired (no
    `onSpellOnNpc` hub family), `potions:share` has no Go
    answerer, Lunar repeats end only on walk/death/logout/
    another Lunar cast (TS cancels on any action; no Go
    seam), no SkillLevelUp emitter. (b) Arceuus NOT STARTED
    (next slice — 42 spells; needs the thrall NPC system,
    offerings/corruption/ward/mark timers, reanimation NPC
    spawn, A Kingdom Divided lock). (c) Teleport system DONE
    in phase 51 (TeleportHandler + TeleportType + 34 teleport
    spells: 11 standard + 8 Ancient + 15 Lunar, live-verified;
    the `spell:teleport-confirm` Wilderness-warning handler
    + landing-tile pick in `internal/content/spellteleports`).
    Residuals carried to gap 34: the TeleBlock-clear path
    outside the Wilderness sends no effect-timer frame (no
    SendEffectTimer seam); `onCanTeleport` hub family does
    not exist (the handler uses a game-side seam, nil = no
    opinion); quest locks unenforced (Kourend Castle /
    Ardougne / Civitas illa Fortis / Trollheim / Ape Atoll
    gates — no `quest:is-complete` answers); teleport
    warnings inert until the Settings plugin lands (fresh
    session reads varbit 0 → no warning; TS "on by default"
    is Settings rows' default); Arceuus Ape Atoll
    shared-name case deferred; tablets / house options /
    alternates out of scope. (d) NPC curse drains +
    Shadow drain on NPCs — CLOSED in phase 73 (the NPC
    drained-levels surface ported: lazy 100-tick
    restoration, immunity/minimum/boost; curses, Shadow
    and god spells drain NPCs; see the phase-73
    paragraph). (e) Blood-drain chat line — CLOSED in
    phase 73 (sent once per cast from Hits, singular/
    plural by accurate-hit count). (f) A frozen
    adjacent NPC can still swing: `PerformNewAttack`
    checks the freeze timer only for movement
    (`combat.go:627`), not for attacking — live-observed
    in smoke45. Phase 73 confirmed this is TS/OSRS
    behavior (freeze is movement-only; TS has no
    freeze gate in the attack path either) and pinned
    it with unit + live tests; an attack-stop would be
    a deviation needing Tyler's explicit call. (g) After
    a 32-tick Ice Barrage freeze the skeleton did not
    resume its approach within ~9 s post-thaw —
    CONFIRMED expected in phase 73: neither expiry
    clock (10-tick attacker window, 20-cycle
    unreachable give-up) pauses for freeze, so a
    disengaged caster's target drops at ~last hit + 30
    and the NPC walks home, exactly as TS; safespotted
    targets resume at thaw. (h) Barrage multi-target
    spread — CLOSED in phase 73: the engine spread
    existed since phase 45 but no multi-combat area
    existed in server config; the TS zone table (308
    zones, 270 multi-combat) is now transcribed into
    `world.json` (hash-pinned), the candidate pool is
    same-kind, the Ancient-book gate and Burst delay
    measure match TS, and spread is live-verified.
    (i) Enchant Jewellery Lvl-2–7 unit-covered only
    (Lvl-1 live); the level-up pause diverges from TS
    (the repeat continues through a level-up — no
    SkillLevelUp emitter exists; the pause handler is
    registered and unit-tested and starts working when
    the emitter lands); the F2P amulet-only nuance is
    unanswered (`magic:enchant-item-policy` has no Go
    answerer); the `magic:enchant-item` fallback is
    unanswered; `magic:enchant-pieces` has no answerer
    (default 1 piece per cast). (j) A successful Charge
    cast with a god cape was not probed live (only the
    Mage Arena refusal); other self-cast spells (Bones to
    Bananas/Peaches, Bake Pie, Vengeance) route to NOT
    STARTED handlers — Charge is the only wired
    self-cast. (k) XP integer truncation (Enchant 17.5→17
    live); no SkillLevelUp emitter. (l) Freeze
    effect-timer frame missing (no SendEffectTimer seam —
    same pre-existing gap as TeleBlock); freeze messages
    are plain, not SPAM-typed; Devil's element offhand
    supply unanswered (needs the Demonic Pacts/Leagues
    seam); `combat:stat-drain-modify` not emitted;
    Swampbark set-text handler never fires (no
    `equipment:effects` producer). (m) `onSpellOnNpc` hub
    family still missing (the listener seam exists —
    cheap follow-up, not this phase). (n) Bolt Enchanting
    still blocked on the `bolt-enchanting.json` import
    (needs Tyler's approval; SHA-256 in `docs/phases/PHASE45_PLAN.md`
    §2); Crafting Spells / Charge Orbs still blocked on
    Lunar + the `crafting-spells.json` import.

30. Phase 47 residual gaps (NPC dialogs; all documented at
    the port sites, none silent): (a) The real
    `npc-dialogue-index.json` import NOT STARTED — needs
    Tyler's approval (`server/data/definitions/
    npc-dialogue-index.json`, 4,782,584 bytes, SHA-256
    `0e66e4c4f5e7b779b595d936dab347f55180d08b2686d4cea64e508e538952d7`,
    7,438 NPC ids / 12,450 page entries). Without it only
    NPCs whose definition name (or alias base) matches a
    transcript page title resolve; with it the id-index path
    this phase proved (fixture unit tests + live smoke-root
    overlay leg) lights up with no code change. (b) The
    placeholder line for a truly transcript-less NPC was
    not observed live (the Cook leg premise was wrong —
    "Cook" aliases to "Cook (Blue Moon Inn)"); a
    no-transcript NPC still needs a live leg. (c) Talk-to
    on Banker 1613 at (3088,3242) fails with "I can't reach
    that!" — the counter branch (`canInteractWithUnreachableNpc`,
    radius 2) does not fire from the west-side tile
    (3087,3242); 1618 on the customer side works. Most
    likely the projectile-ray/clip check reports the banker
    unreachable from there; the Phase 46 counter fix covers
    the customer side only. (d) Ordering deviation:
    `StartDialogue` runs before `EmitNpcInteraction` in Go,
    inside it in TS (`npc.go:56–71`) — unobservable today,
    no shipped handler claims Talk-to. (e) Per-NPC
    variant/condition content: 18 upstream files register
    variant or condition hooks; only Lumbridge Guide is
    ported — quest-gated variants play their
    default/standard variant today. (f)
    `npc-dialogue:start` explicit playback exists but is
    unit-covered only; paired-speaker chathead resolution
    beyond the unit test is unobserved live. (g)
    Event-dialogues: the file is empty; no event transcripts
    exist. (h) 81 dialogue keys are never referenced by any
    index entry (quest/event/object pages — reachable only
    by name or explicit activation). (i) Wire-text caveat:
    `CharacterPages` wraps dialogue text at 53 chars and
    joins lines with a space, which doubles the space at
    every wrap point on the wire — cosmetic, pre-existing,
    leg checks compared whitespace-normalized text. (j)
    Alias first-wins can misroute: "Shop keeper" →
    "Shop keeper (Al Kharid)", "Cook" → "Cook (Blue Moon
    Inn)", "Banker" → "Banker (Al Kharid)" — the first
    playable `Name (...)` key in catalogue order, not the
    nearest one; the id index (a) is the correct fix.

31. Phase 48 residual gaps (Doors; all documented at the
    port sites, none silent): (a) All 74 `door:toggle`
    consumers NOT STARTED (52 quest files, 11 area/guild
    files, 10 minigame/other files) — no lock, pick-lock,
    or Unlock logic exists in Go, so quest/area-locked
    pass-through gates swing for anyone until their guard
    plugins land. (b) Pick-lock (8 consumer implementations)
    + Unlock (4 door-relevant registrations) NOT STARTED.
    (c) BrassKeyDoor, Stronghold of Security doors, Al-Kharid
    gate, Construction dungeon doors NOT STARTED (own `Open`
    handlers elsewhere in TS). (d) Trapdoors that Climb-down
    NOT STARTED (LocTeleports territory — ladders, phase 49).
    (e) Diagonal (type 9) doors: geometry ported +
    unit-tested, live observation open. (f) 500-tick
    auto-close: unit-covered only, not observed live (5
    minutes too long for a live leg). (g) Pass-through gates:
    mechanism + full 29-entry + 15-family tables ported,
    unit-covered only, not observed live (placements are
    quest-gated in TS; a live leg would prove the wrong
    thing). (h) Fishing Guild door still deferred (needs the
    guild gate; the mechanism now exists). (i) LIVE-FOUND
    ENGINE DEFECT (not doors-specific): a Close clicked in
    the first tick after login silently loses the open leaf's
    LOC_DEL — reproduced deterministically live (single S3
    twice, double S3 once: ADD 1535 arrives, sound 60,
    dels = 0), while `closewatch` (same session) and
    `closewatch2` (3 s settle after login) both deliver DEL
    + ADD. Mechanism, verified in code: `FlushTick` drains
    object deltas (`DrainDeltas`,
    `internal/session/flush.go:450`) BEFORE the first tick's
    `OnRegionChange` snapshot and before `hasReplayedScene`
    is set (`flush.go:606, 691-697`); on that first tick
    `IsTileInScene` is false for every tile
    (`internal/session/objects.go:295`), so the removal delta
    is dropped (`objects.go:492-496`) and
    `recordMissedRemoval` no-ops on the fresh session's empty
    shown map, while the same tick's snapshot re-sends the
    closed leaf ADD (the restored copy enters the world list
    via `addToWorld`, `internal/game/objects.go:1069-1072`).
    Server-side state is correct throughout
    (collision/refusal checks pass). Real-client impact
    assessed as likely nil — the real client rebuilds its
    scene from its own cache on login, which holds the closed
    leaf, not the open one — but that is an assessment, not a
    live observation; the ghost is visible to a frame-tracking
    protocol client that carried the open leaf across
    sessions. Needs either a real-client check or a
    flush-ordering fix; any first-tick removal delta would
    drop the same way, so this is a pre-existing engine
    ordering issue, not a doors bug. (j) No `onRegionLoaded`
    re-apply: Go has no region-loaded hook family, so an open
    door is not re-applied after a region reload (state
    survives; leaves return on next click). (k) The wall-door
    route is registered directly in `Register` rather than
    deferred to `onServerStartup`; the auto-close sound goes
    out as an area sound at the closed tile (the opener is
    gone).

32. Phase 49 residual gaps (Ladders; all documented at the
    port sites, none silent): (a) All `ladders:climbUp` /
    `ladders:climbDown` emitters NOT STARTED — 23 upstream
    files (17 climbUp, 11 climbDown; areas Karamja, Keldagrim,
    Misthalin, SlayerTower, WerewolfAgility, Stronghold of
    Security Travel, KingBlackDragon; quests DT2 Prison,
    ClockTower, CurseOfArrav, DefenderOfVarrock, DragonSlayer,
    GrandTree, PriestInPeril, QueenOfThieves, RecipeForDisaster,
    RumDeal, SeaSlug, SongOfTheElves, TheBloodMoonRises,
    TowerOfLife, TribalTotem). The events exist and the
    generic handlers are the fallback; the area/quest plugins
    themselves do not exist in Go. (b) All 63
    `ladders:climb` listeners NOT STARTED (same set plus quest
    claimants; Ladders itself is the only
    `ladders:climbUp`/`ladders:climbDown` listener). No area
    owns a ladder in Go yet, so every climb runs the generic
    path. (c) Quest-gated or instanced-destination ladders
    whose guard systems do not exist are untested and
    unported. (d) Gangplank landing: the live leg landed 1
    tile past the far half, not the 3 tiles `crossDestination`
    describes — `landingTile` picks the nearest
    walkable/reachable tile to the hint. Behavior, not a bug.
    (e) TS task immediacy (`Ladders.plugin.js:116`,
    `!movement.didMovePreviousCycle()`): Go always uses a
    delay-1 non-immediate task; pinned order (anim tick 1,
    move tick 2) matches TS's common case. (f) Grand Tree cave
    down end (climb-links.json:37-39): id 2446 offers only
    "Open", so the resolver refuses climbing down from it —
    exactly as upstream `destination()` does. (g) Unknown
    definitions: TS throws on a null def in `footprint()`; Go
    treats an unknown def as 1×1 with no options.
    `CrossDestination` returns nil when the def name is
    unknown (TS would throw). Neither was observed live.
    (h) Gap 31(d) (trapdoors that Climb-down) is CLOSED by
    this phase: the Lumbridge cellar trapdoor climbs down and
    back up live.

33. Phase 50 residual gaps (NPC Drops; all documented at the
    port sites, none silent): (a) Ordered path NOT STARTED —
    the 4 Forgotten Four tables (`duke_sucellus`,
    `the_leviathan`, `the_whisperer`, `vardorvis`) fail closed
    (main roll skipped with a log line, always + tertiary
    still resolve); no `npc-drops:reward-state` /
    `:reward-state-commit` provider, no cyclic progression,
    no `tertiary_groups` exclusive picks. Quartz/tablet/orb
    scaling curves are unresolved upstream. (b) Boss rare
    multiplier NOT STARTED — world config
    `NpcDrops:bossRareMultiplier` does not exist; at the
    default 1 every entry is in the main pool, so no boost
    logic is exact. The ordered-path <1/100 vs flat-path
    <1/10 unique-entry threshold discrepancy (survey §1.6)
    is unresolved and belongs to this follow-up. (c) Ring of
    Wealth NOT STARTED — `nothing` rows stay in the RDT /
    gem / megaRare pools (OSRS no-RoW behavior) and RoW coin
    auto-collect (995/6529/21555 into inventory) does not
    exist; coins drop on the ground normally. (d) Diary
    noted-drop marking NOT STARTED — no diary system in Go,
    so `npc-drops:roll` has no noted-drop listeners. (e)
    Location filtering NOT STARTED — `drop-locations.json`
    was not imported and `withoutOtherLocations` does not
    exist, so place-gated rows roll anywhere (over-drop; the
    place-gated subset is uncounted, inside the 533 "Only
    dropped…" rows, most of which are quest phrasing).
    (f) `applyWikiCorrections` boss fixes NOT STARTED —
    Zulrah/Vorkath `rolls = 2` (currently roll once), Mad
    Angel / Skotizo / Amoxliatl / Alchemical Hydra bespoke
    fixes, animated bronze armour separate rolls, Kalphite
    Queen noted items. Only the Slayer-key strip landed.
    (g) Side channels with no consumers: the plugin emits
    `npc-drops:extra-rolls`, `:table-rolls`, `:roll-shared`,
    `:roll-table`, `:place` (CoX, chests, multi-player boss
    rewards) but nothing listens. (h)
    `npc-drops-custom.json` world overrides +
    `npc-drops:claim` shared-loot bosses (Wilderness bosses)
    + `npc-drops:location` movers (Zulrah/CoX) NOT STARTED —
    the events are emitted, no listeners exist; also
    `npc-drops:location` `public:true` cannot be honoured on
    the current `DropGroundItem` seam (always owner-only,
    goes global at 100 ticks). (i) Slayer keys (23083
    Brimstone / 23490 Larran's) are stripped from drop tables
    at load; they are rolled by the Slayer plugin when it
    lands. (j) Clue-scroll / ensouled-head / champion-scroll
    tertiary rows roll but no clue/ensouled/champion system
    consumes them. (k) RDT + herb subtable live observation:
    the rare drop table (1/128) was not hit in 9 live
    fire-giant kills and the herb subtable was not hit live
    either — both are unit-covered with scripted RNG only.
    (l) Quest-noted rows roll normally with no quest system
    to answer verdicts — observed live: Fire giant bone 7872
    (Rag and Bone Man II) dropped on 3 of 6 fire-giant kills
    across the runs. The 1/1 conditional-tertiary rule IS
    implemented (Rat's tail never dropped without a quest
    plugin answering `allowed: true`).

34. Phase 51 residual gaps (Magic slice 2 — teleports +
    Lunar; all documented at the port sites, none silent):
    (a) Arceuus NOT STARTED — the next slice (42 spells:
    10 combat, 19 self-cast incl. 9 Resurrect thralls, 12
    teleports, 4 reanimations); needs the thrall NPC system,
    offerings tables, corruption/death-charge/ward/mark
    timers, reanimation NPC spawn, A Kingdom Divided lock.
    CLOSED in phase 63 — see gap 46.
    (b) The Wilderness `canAttack` gate ports ONLY that
    rule: the warped-sceptre built-in-spell exemption is
    NOT ported (no built-in-spell marker on the combat
    method), the bots-sharing-clan-chat exemption is NOT
    ported (no clan-chat membership on the combatant), and
    the PvP-world branch of the level-range rule is NOT
    ported (no PvP world flag in Go). The rest of the
    Wilderness plugin (pvp_icons overlay, webs, obelisks,
    statistics, the `canTeleport` rule — the teleport
    handler already carries its own Wild level-20 check)
    is NOT ported. (c) `world.json` now carries the 17
    `pvp` zones transcribed from the TS `world.json` (see
    the phase-51 paragraph); the other 291 zones are NOT
    imported — a full `world.json` import needs Tyler's
    approval. (d) CLOSED in phase 69: the wired walk()
    hook now resets combat before routing a manual walk
    (TS `NetworkBuilder.walk`), so a player in combat
    walks away; the live leg also exposed an NPC pursuit
    defect (the naive destination picked diagonal corner
    tiles an NPC cannot attack from, stalling pursuit
    until combat gave up) — `naiveEntityDestination` now
    ports TS's shape-aware edge destination and pursuit
    uses `setPursuitCheckpoint` (replace-per-cycle), so
    the NPC pursues and lands further hits; live-verified
    on the smoke69 walkaway leg. (e) Lunar residuals (see
    gap 29(a)): Dream Mentor gates fail closed, no
    SendEffectTimer seam, Monster Examine's live click
    route unwired, `potions:share` unanswered, Lunar
    repeats end only on walk/death/logout/another Lunar
    cast, no SkillLevelUp emitter. (f) Teleport residuals
    (see gap 29(c)): no effect-timer frame on TeleBlock
    clear, no `onCanTeleport` hub family, quest locks
    unenforced, teleport warnings inert until Settings
    lands, Arceuus Ape Atoll shared-name case deferred
    (CLOSED in phase 63: book-aware teleport lookup —
    see gap 46), tablets / house options / alternates
    out of scope.
    (g) The Defence gate is at least 40 Defence, not "40
    max Defence" — the wording was wrong in the phase-51
    plan and both workers' reports; the Go code was already
    correct (`< 40` → refuse) in all three places and the
    plan + two code comments were corrected in-integration.
    (h) The Tele Block XP in the cache probe (80) was
    wrong; TS says 95 and the Go table was right — see the
    phase-51 paragraph. (i) Lunar repeat XP is granted per
    step (live: 830 Magic / 40 Crafting for 10 String
    Jewellery casts); a single inventory stack of an
    unstackable item converts whole in one cast — the
    port follows the stack it is given.

35. Phase 52 residual gaps (Prayer; all documented at the
    port sites, none silent): (a) PrayerUnlocks —
    CLOSED in phase 64 (see gap 47). (b) BoneAltars —
    CLOSED in phase 64. (c) BarbarianPyres — CLOSED in
    phase 64. (d) Ectofuntus — CLOSED in phase 64
    (incl. the 31 bonemeal rows, transcribed with the
    ectofuntus tables). (e) Quick Prayers
    runtime — CLOSED in phase 77 (see gap 61). (f) Spellbook-switching altars + Jaldraocht
    NOT STARTED — Magic follow-up (Jaldraocht returns
    false / falls through in the altar handler).
    (g) `onPrayerDisabled` hub family — CLOSED in phase
    64 (registered by PrayerUnlocks; see gap 47).
    (h) `ground-items:reward`
    (noted-item request) — still a GAP; nothing in this
    phase needs it. (i) The prayer-book Curses interface
    (32500) — no Curses content exists in Go; the tab
    branch only handles the standard book (group 541).
    (j) The Take-refusal message ("I don't think those
    will fit in my backpack...") is unreachable through
    the wire: the cache gives ground-only bones no Take
    action, `takeOperation` is 0, and TS drops the
    attempt silently at `canOperate` before any plugin
    hook runs — the `takeGroundOnlyBones`
    `onGroundItemPickup` handler is unit-covered only.
    The live protections are the missing Take action
    itself and the telegrab cast-time refusal. This is a
    TS-faithful limit, not a port gap. (k) Go truncates
    fractional Prayer XP to whole XP (4.5 → 4) — TS
    stores tenths (`SkillManager.ts:121-175`); the 10x
    bug fix, see the phase-52 paragraph. (l) The
    telegrab landing-time `ground-items:take` refusal is
    the backstop only — the cast-time
    `magic:can-telekinetic-grab` refusal fires first for
    ground-only bones, so a telegrab cast never flies.
    (m) The head-icon (overhead prayer hint) is not
    observable through the smoke recorder — the varbit
    glow is the activation proof live. (n) A stationary
    melee target left the White Knight never landing a
    hit in 60 s (HP still 99) in the regression leg's
    first runs; the smoke51 vengeance shape (attack,
    then walk away so the knight chases) engages it
    reliably. CLOSED in phase 73: the cause was the
    pre-phase-69 pursuit (checkpoint appends without
    reset + a ring-nearest destination returning
    diagonal corners / the NPC's own tile, stranding it
    diagonally adjacent with the safespot exemption
    preventing give-up); phase 69's shape-aware
    destination + replace-per-cycle checkpoint fixed
    the engine path, and phase 73 pinned it with
    stationary-target regression tests (direct +
    retaliation acquisition from diagonal/cardinal
    approaches), fixed the remaining player-side
    route-destination divergence (clipped placements
    are now skipped for reachable ones), and
    re-verified the smoke52 knight shape live without
    the walk-away. The TS-faithful safespot stall
    (walled shared edge, target fighting it) is pinned
    as intended behavior.

36. Phase 53 residual gaps (Firemaking; all documented at
    the port sites, none silent): (a) Live verification
    is DONE (10 of 10 legs, 65 checks — see the phase-53
    paragraph); the live-found Pyromancer epsilon bug was
    fixed in-phase. (b) Ground logs have no
    private-area scoping in Go — instance ground logs
    behave as world-scoped (`GetGroundItem` takes no
    area). (c) `firemaking:can-light` /
    `firemaking:logs-per-action` / `firemaking:light-roll`
    have no Go producers; the defaults apply (allowed, 1
    log, the computed roll). (d) No
    `player:interaction-cleared` /
    `level-up:popup-opened` emitters exist yet; the
    handlers are registered anyway (Prayer/mining
    precedent) — the interaction-cleared handler answers
    the mining-shaped local payload `{Player}` and will
    need teaching if the future emitter uses a different
    payload type. (e) Coloured logs carry no
    `campfireDurationTicks` / `campfireBurnTicks` in TS
    (the load block assigns only level + XP), so both are
    0 here; coloured logs cannot be selected for tending,
    so the zeros are never read. (f)
    `startBotInventoryFiremaking` NOT ported (no bot
    system in Go); BarbarianPyres — CLOSED in phase 64
    (see gap 47); Wintertodt NOT STARTED — a separate
    entry, see the plan §3. (g) Members-only branches (coloured logs,
    bow lighting) and the F2P branches are unit-covered
    only. (h) The tend graphic is sent via
    `game.SendGlobalGraphic` with `player.Area()` as the
    source area; TS filters by private area instead.
    (i) The light-fire animation (733) is sent with no
    FIRE_LIGHT sound — TS bakes sound 2597 into frames 8
    and 10. (j) Go truncates fractional Firemaking XP to
    whole XP (magic 303.8 → 303; full Pyromancer set
    303.8 × 1.025 = 311.395 → 311) — TS stores tenths.
    (k) `isFireTileBlocked` consults BOTH `ObjectsAt`
    and `MapObjectsAt` (Worker E finding: the tile map
    holds only map originals + live spawns registered
    with playerUpdate=true; runtime objects with
    playerUpdate=false are absent from it) — fires and
    campfires are registered with playerUpdate=true so
    the tend still-standing check sees them. (l) The
    kindling id (20799) resolves through
    `itemIDConstants`, not a gameval — see the phase-53
    paragraph; it is the only hardcoded id in the
    package, grounded in `ItemIdentifiers.ts:19146` and
    display-name-verified against the real cache. (m)
    CLOSED in phase 69: the float-truncation class now
    carries the +1e-6 epsilon at every multiplied-float
    grant — Prayer `bury.go`, the infernal-axe burn,
    the Lumberjack grants (`enttrunk.go`,
    `thickvines.go`), and the woodcutting chop grant
    (shared `xpWhole` helper) — each pinned by a
    regression test that fails without it (the
    undershoot is magnitude-dependent: 200/400/800 x
    1.025 undershoot, 80 x 1.025 rounds exact).

37. Phase 54 residual gaps (Slayer; all documented at the
    port sites, none silent): (a) Live verification is
    DONE (14 of 14 legs, 104 checks — see the phase-54
    paragraph); the six live-found bugs were fixed
    in-phase. (b) No-Go-producer events keep the §4.3
    defaults (`slayer:task-offer`, `slayer:always-on-task`,
    `slayer:remote-task`, `slayer:helmet`, `slayer:bracelet`,
    `slayer:task-reward`, `slayer:reward-cost`,
    `slayer:superior-spawn`, `slayer:superior-again`,
    `slayer:superior-rewards`, `slayer:target-eligible`,
    `slayer:task-area-match`; `quest:is-started` /
    `is-complete` tri-state; `diary:is-complete` Morytania
    boost 1; `combat-achievements:tier` bracelets always
    crumble; `persistence:save` no consumer;
    `slayer:leave-task-area` no emitter;
    `magic:thrall-attack` no thrall system). (c)
    Fractional Slayer XP truncates to whole XP (Prayer /
    Firemaking precedent, +1e-6 epsilon where applied).
    (d) Grotesque Guardians + the Slayer Tower area plugin
    NOT STARTED (only coordinate bounds transcribed). (e)
    `onCombatHitDamage` never fires for StatusDamage hits
    (no production caller today); immunity via that hook
    covers all real attacks. (f) The Mobile→NPC blocker
    is RESOLVED by the `Mobile.AsNPC()` seam
    (`combatant.go:459`, mirroring `AsPlayer`); the
    combat gate runs on `OnCanAttack` and the Equipment
    handlers identify monsters via `AsNPC()`. (g)
    `clueChance` cannot push a tertiary rule (no
    multiplier carrier on the drops side). (h) The
    finisher lethal hit raises a 0-HP monster to 1 HP
    first (see the phase-54 paragraph) — a one-tick
    window, not TS's direct `setHitpoints(0)`. (i) No
    `queueMicrotask` / dialogue-end hook in Go: the offer
    opens via the action-step `After` the engine now runs
    after close (see the phase-54 paragraph); the
    skillcape perk is always false (SkillCapes unported);
    `killModifiers` ordering is relied on, not ported.
    (j) The positive block path is live-unobserved: the
    smoke world has 0 quest points (varp 101 is always 0
    in Go — no quest system sets it), so no block slot
    can ever open live; the refusal message + the varbit
    staying 0 are live-verified and the positive path is
    unit-covered only. (k) The main NPC roll does not yet
    emit `npc-drops:chance` (league boosts on normal
    kills unimplemented until a follow-up wires it);
    `onItemOnPlayer` / `onNpcRoute` remain table-only;
    `OnPlayerBeforeDeath` has no hub family yet. (l) The
    engine-side speaker gap: TS resolves a dialogue
    line's speaker definition from npcId; Go requires the
    caller to supply DefinitionID (see the phase-54
    paragraph) — any future content forgetting it gets
    the id-0 speaker. (m) CLOSED in phase 69: the
    snapshot now writes the TS shape (numeric varp keys
    plus the toggle varbits by name in the `varbits`
    sub-object) and restore re-sends varbits as varbits,
    with a legacy repair for flat snapshots written by
    the old shape; live-verified on the smoke69 slayer
    leg. (n) CLOSED in Phase 65:
    `monsters-complete.json` (4,126,441 bytes, SHA-256
    369d4f99adfa0a1760b282f7efff98678ed542626cff6330e43161c964fd996a)
    was imported verbatim on Tyler's 2026-12-05 approval.
    The definition Store is now the primary Slayer-level
    source (all 3,889 dump entries name-match the rev-242
    cache, applied=3889/mismatched=0, and all 317 rows
    read back identical to the transcription); `levels.go`
    stays as the cache-less fallback. The import also
    supplies hitpoints/max hits/levels/bonuses for every
    name-matched NPC — see gap 48. (o) The
    1/200 superior spawn rate and the Larran's key
    denominators are unit-forced unless observed live
    (the keys leg forces the key deterministically via
    the superior path instead).

38. Phase 55 residual gaps (Herblore; all documented at the
    port sites, none silent): (a) Live verification is
    DONE (11 of 11 legs, 50 checks — see the phase-55
    paragraph); one live-found bug fixed in-phase (the
    RefreshItems bug: `SetItem` swaps in `cleanHerb` /
    `splitCoconut` / `pourMilk` never refreshed the client
    inventory until relogin). (b) No-Go-producer events keep the
    §4.3 defaults (`quest:is-complete` / `is-started` —
    Herblore usable without Druidic Ritual, TS's
    "world without the quest system" behaviour;
    `quest:get-stage` — Guthix balance recipes fail closed,
    see (d); `herblore:unlocked` — barbarian mixes allowed;
    `diary:is-complete` — lava-scale 1.5x never applies;
    `skillcape:has-perk` — the cape grimy-herb path is
    dead; `skills:level-boost` / `skills:actions-per-cycle`
    — boost 0, 1 action/cycle; `herblore:mix` /
    `herblore:made` / `skills:produced` — emit-only, no
    consumers, `mix.stop` never set). (c) Fractional XP
    truncates to whole XP (guam clean 2.5 -> 2, divine
    0.5 -> 0; Prayer / Firemaking precedent, +1e-6
    epsilon where applied). (d) The 8 Guthix balance
    recipes are unreachable until a quest system answers
    `quest:get-stage`: the finished step needs stage >=
    280 of In Aid of the Myreque and the seam answers 0,
    so `chooseRecipe` always drops them. (e) Relicym's
    balm is NOT in herblore.json (verified at port time)
    — it needs a Herblore plugin patch upstream, not a
    hand-add here. (f) Zahur is unported: the only
    external consumer of the `herblore:clean` /
    `herblore:unfinished` / `herblore:herbs` answerers.
    (g) `restricted` (preset / untradeable / unbankable)
    degenerates — Go has no item meta, so `plainAmount`
    is `GetAmount` and `takePlain` is `Delete`; the
    preset-refusal branches can never fire. (h) Keyed
    tasks are NOT cancelled by walk/click in the Go
    engine (verified: no CancelTasks caller in
    internal/game or internal/listeners) — a Herblore
    batch runs until the ingredients run out, the player
    starts another action, unregisters or dies; shared
    with cooking/fletching, not Herblore-specific. (i)
    The 4-ingredient combat potion's returns are covered
    by the round-trip test only, not a handler test. (j)
    The silver grinder has no load varbit or capacity:
    GuthixBalance has none in TS (the plan's varbit 1589
    / 32-capacity was a misreading, corrected at port
    time). (k) `herblore:herbs` answers the whole table,
    not held herbs (TS lookup semantics). (l) The
    CreationMenu seam has no "last amount" in Go beyond
    the option field; the menu opens on the computed
    maximum, as TS does for a first open. (m) The silver
    grinder half is unreachable through the wire: TS's
    `BONE_GRINDER` 16650 has no map placement anywhere in
    rev 242 (all-regions cache probe); the standing
    grinder is `BONE_GRINDER_2` 16655 at (3659,3525,1),
    which TS's GuthixBalance does not accept — only the
    LOADER 16654 half (at (3660,3525,1); TS's Grinder
    TILES.load (3660,3524) is the player tile, one south)
    can ever fire, in TS as in Go. The Go handler keeps
    TS's exact set `{16650, 16654}`; widening it to 16655
    would be a deviation, not a fix.
39. Phase 56 residual gaps (Thieving; all documented at the
    port sites, none silent): (a) Live verification is
    DONE (11 of 11 legs, 68 checks — see the phase-56
    paragraph); one live-found engine bug fixed in-phase
    (the multiloc vars seam: the H.A.M. trapdoor, and any
    other multiloc whose last transform is -1, was
    unclickable until the session var reader was wired
    into the registry + listener seams). (b) Blackjack
    Knock-Out / Lure unreachable in Go until quests exist
    (Feud stage 9 gate fails closed); only the refusal is
    live-verifiable, and the leg asserts the boundary
    (the spawned thug is the untransformed 6138 — varbit
    340 is never evaluated at spawn — and the option-5
    click falls through to "Nothing interesting
    happens."); the unconscious-pickpocket consumer is
    likewise unreachable without a knock-out. (c)
    Quest-gated pickpocket targets locked in Go (cave
    goblin, Fremennik citizens, vyres, both elf groups);
    Dig Site `rateAfterQuest` stays at base rates. (d)
    Ardougne +10% diary success and elite Dorgesh wire
    (2) off — no diary system in Go. (e) HAM Climb-down
    transport NOT STARTED (no such transport in Go);
    `loc-teleports:arrived` has no Go equivalent. (f)
    Stun graphic skipped by Go `StunTicks` (pickpocket
    stun shows no graphic; the "You've been stunned!"
    message + damage are ported). (g) Fractional XP
    truncates to whole XP in Go (same class as Herblore
    gap 38): pickpocket 14.5 -> 14, HAM failure 0.5 -> 0.
    (h) Shadow Veil avoid never fires (Arceuus NOT
    STARTED). CLOSED in phase 63 (the spell sets
    `arceuus:shadow-veil-until`; thieving's avoid roll
    reads it — see gap 46). (i) `storage:gather` / `seed-box:gather` /
    `rune-pouch:gather` have no Go answerers — gems/seeds/
    runes always land in the inventory; the gem-bag /
    seed-box / rune-pouch overflow and the Dorgesh wire
    ground-drop paths are live-unobserved (the Dorgesh
    loot fit the inventory live). (j) Guard lookout
    radius (5) is flagged as a shortcut in TS ("verify
    the exact radius against a live stall capture") —
    the port follows the TS constant; LOS uses
    `WithinApproachDistance` (bounds distance +
    projectile line) rather than TS's
    `canProjectileAttackBounds` over the near-query set
    — a small distance-metric deviation. The lookout leg
    proves the guard attacks live (walk-away shape; the
    stationary-target stall behind that shape — the
    smoke52 White Knight precedent — is closed in
    phase 73, see gap 35(n)).
    (k) `RegionManager.CanMove` has no area parameter in
    Go (Ardougne already-open check) — castle doors are
    never instanced, so the check is equivalent in
    practice. (l) Dorgesh 499-tick refill live-unobserved
    (the leg does not wait 499 ticks). (m) SoulChest
    trap-tile walkability: verified live — the trap
    landed at (2323,2932,0) and the save read it. (n) No
    full OSRS parity claimed. No verbatim import used.
    (o) The examine seam still resolves multilocs with a
    nil var reader (`storeExamineSource.ObjectExamine`
    takes no player), so examining a multiloc reads the
    base definition's text — the trapdoor examines as
    its "null" base, not the closed variant. (p) The
    full 474-line `ObstacleRunner.Agility.js` is NOT
    ported — Phase 58 work; the SoulChest step-runner is
    a minimal SoulChest-scoped seam (~150 lines), not a
    generic port. (q) `thieving:stall-watch` is emitted
    with no consumers in Go (the merchant-marking
    answerer lives in a different TS plugin); the
    `thieving:success` / `thieving:loot` /
    `thieving:done` / `thieving:deplete-stall` /
    `thieving:blackjack-knockout` /
    `thieving:stall-thefts` emits likewise have no Go
    consumers yet.

40. Phase 57 residual gaps (Farming; all documented at the
    port sites, none silent): (a) Live verification is
    DONE (19 of 19 legs, 109 checks — see the phase-57
    paragraph); two live-found engine fixes in-phase
    (the `onButtonClick` listener seam was never wired,
    so the Geomancy button never reached its handler;
    and the NPC transcript ran BEFORE the plugin emit
    in `npcOperate`, so Jane's Talk-to transcript
    swallowed the contract choose — both now follow TS
    order) plus the Guildmaster Jane spawn-id data
    correction, see (p). (b) Auto-harvest never runs in
    Go (`farming:auto-harvest-rules` has no emitter — a
    league relic). The function is ported; enablement
    stays off. (c) Falador +10% diary XP never applies
    (no diary answerer); the Harmony herb patch refuses
    (elite Morytania diary); the Kourend Logavano diary
    task is emit-only; quest-gated patches refuse (Troll
    herb, Lletya fruit); the Hespori quest fight never
    starts; spirit-tree Travel emits with no consumer.
    (d) The Tithe reward shop is a menu shop, not the
    native `omnishop_main` interface (§1.6). (e) Bank PIN
    guards are no-ops (no Bank PIN in Go); Settings
    hooks are dead (auto-smash toggles via Otto only;
    gardener "don't ask again" persists in farm state).
    (f) The Hespori reentry warning is a choose menu,
    not the transcript variant. (g)
    `onPlayerMapSquareChange` / `onPlayerDealtDamage`
    are not ported in Go — near-patch sync and flower
    damage use the §1.3 workarounds. (h) Fractional XP
    truncates to whole XP in Go (same class as Herblore
    gap 38): 9.5 -> 9, 91.5 -> 91 (matches the observed
    whole-XP snapshot). (i) `ground-items:taken` is a Go
    listener GAP — sack/box pickups do the transfer
    directly without emitting it. (j) Seed Vault /
    SeedBox / Tools native windows: the `SendInventory`
    seam landed (`Session.SendInventory`;
    `seedbox.go:208` and `vault.go:334` call it) but
    the real client's routing to the native windows is
    live-unobserved — the legs assert storage behavior
    only. (k) Resurrect Crops routing is VERIFIED live:
    the cast resolved on a seeded dead crop (restored,
    90 Magic XP, runes consumed), so Arceuus routes
    through `onSpellOnObject`. (l) Tithe 60-min compost
    rot / 499-tick-style long timers are unit-covered,
    not waited out live. (m) Growth timing is
    wall-clock; the exact 5-min grid alignment with the
    Wiki epoch is unit-covered (fake clock), not
    wall-clock-observed live. (n) No full OSRS parity
    claimed. No verbatim import used. (o) Disease/yield
    "ponytail" estimates in TS (unpublished rates,
    Kronos skip 0.1, barbarian failure 0.5, belladonna
    roll) are ported as TS's explicit estimates, not
    OSRS-verified rates — same honesty as TS. (p) The
    Guildmaster Jane spawn-id correction:
    `data/definitions/npc-spawns.json` line 59 changed
    8628 -> 8586 — upstream's own spawn file carries
    8628, but the rev-242 cache names NPC 8628 "null"
    (no actions) while 8586 is "Guildmaster Jane" with
    Talk-to (`NpcIdentifiers.GUILDMASTER_JANE` = 8586);
    TS matches Jane by name, so the stale id breaks TS
    too. The file is otherwise a verbatim import; this
    one line is a deliberate cache-grounded correction,
    flagged for the parent. (q) Hespori boss/flowers
    queue behind the eager spawn drain (Phase 39 gap):
    30,827 spawns at `QueueDrainCap` 150/tick take
    ~124 s to register, so a dynamically spawned NPC
    is invisible to the client until the drain reaches
    it; the leg waits 150 s (the Slayer legs already
    tolerate the same backlog).

41. Phase 58 residual gaps (Agility; all documented at the
    port sites, none silent): (a) Live verification is
    DONE (11 of 11 legs, 44 checks — see the phase-58
    paragraph); two live-found Agility bugs fixed
    in-phase (the `stepContext.Object` wiring, so the
    pyramid stairs landings map fires; and the
    route-is-object-tile skip, so the Falador grapple
    wall crosses). (b) The Pyramid's upper floors are
    not walkable live: a player on z1 cannot walk at
    all — even a 1-step walk off the stair-1 landing
    fails, and clicking stair 2 from the landing
    answers "I can't reach that!". The leg therefore
    climbs stair 1, then stair 2 from a seeded north
    tile, then the doorway from a seeded top tile; the
    stone-block tile obstacles (stepped on by walking)
    are live-unobserved. The cause is in the movement
    engine (route finding / collision for the pyramid's
    upper floors), not in Agility — engine work, not a
    content fix. (c) The wall-hole shortcuts (object
    12656, Draynor Manor / Falador walls) are NOT in
    the rev-242 cache: 0 placements in the whole
    Draynor/Falador grid at the transcribed tiles, so
    the clicks find no object and silently do nothing.
    The entries stay in the tables (they resolve if the
    objects ever appear); the leg uses the stepping
    stones (16513, 5949) instead. (d) The route fix in
    (a) papers over a movement-engine difference: TS
    sets a route-hook destination to the route tile and
    its pathfinder settles adjacent; the Go `WalkToTile`
    requires exact arrival, so a route tile that is the
    object's own (occupied) tile never arrives. (e) A
    Mark of Grace Take is live-unobserved: the mark
    spawns on a rooftop the player cannot walk to
    directly (the Canifis rooftops connect via
    obstacles, not walkable tiles), so reaching it
    would need re-running the course; the credit path
    (`ground-items:taken` -> `creditMarkTaken`) is
    unit-tested only, and the mark spawn itself is
    proven live (lap 2, tile (3506,3495,2)). (f) A
    diagonal approach to a type-5 wall fails to route
    ("I can't reach that!") — the Draynor wall from
    (3102,3278,0); orthogonal approaches work.
    Movement-engine gap. (g) Render override has NO Go
    seam (the biggest gap); merge/objAnim have NO Go
    producer; the Wilderness ridge swap
    (`openRidgeDoor`/`openRidgeGates`) is a documented
    no-op; `extinguishLights` is a no-op run step; the
    stile axis defaults to "x" for the 2 axis-less
    stiles; function-valued `route` is left nil; diary
    gates never apply (no diary system); `obstacleEntry.
    Start`/`End` and `requireAlt.Start`/`End` are dead
    fields. (h) Diary XP is never payable in Go (no
    diary key in the table) and diary gates never apply;
    the `agility:mark-chance` diary rerolls are
    unit-covered with the first-complete-tier rule.
    (i) No full OSRS parity claimed. No verbatim import
    used. AgilityDispenser CLOSED in phase 66 (the
    Wilderness course dispenser — see gap 49); Brimhaven
    Arena / Hallowed Sepulchre / WerewolfAgility area
    plugin / Colossal Wyrm termites NOT STARTED (out of
    scope, §1.6).
42. Phase 59 residual gaps (Runecrafting; all documented at
    the port sites, none silent): (a) Live verification is
    DONE (15 of 15 legs, 48 checks — see the phase-59
    paragraph); two live-found engine bugs fixed
    in-phase (the per-viewer NPC transform sync, so Aubury
    resolves to 11435 on the wire; and the missing
    `PersistAttribute` for `quest.rune_mysteries.stage`,
    so the stage survives relogin). (b) Guardians of the
    Rift NOT STARTED (out of scope, §1.6); the quest and
    diary systems do not exist, so their gates fail
    closed — the Enter the Abyss and Mourning's End Part
    II refusals are live-verified, and the Death altar
    craft gate always applies. SkillCapes, the Rift
    guardian pet, league stand-in essences, and the
    Combination guardian-extract / Aether / binding
    necklace Check-Destroy paths are NOT STARTED. (c) The
    Blood rift (43824/43825) has no placement anywhere
    in the rev-242 cache, so there is no live leg for it:
    the Kourend mesbox and the Sins of the Father
    refusal are unit-tested only
    (`TestBloodRiftSinsRefused`). (d) Rune and pure
    essence are non-stackable per the server's item data
    (cache stackability 0, `SOMETIMES`; TS
    `item-gameplay.json` says `stackable: false` for
    both, and TS `ItemDefinition.hydrateFromCache` sets
    stackable from `ALWAYS` only) — the inventory holds
    them one-per-slot, as TS does, and a single stacked
    seed is wiped whole by any per-unit deletion. A
    TS-vs-OSRS deviation the port inherits, not a Go
    invention. (e) Combination XP is altar-dependent
    (Air-altar mist 8, Water-altar mist 8.5,
    `Combination.Runecrafting.js:48-49`); the table is
    transcribed exactly. (f) NPC click opcodes follow
    the action SLOT, not the compacted menu position
    (client `WorldMenuBuilder.ts`
    `NPC_MENU_OPCODES[actionIndex]`) — a leg that counts
    visible menu options will click the wrong slot
    whenever an NPC has an empty action slot (Aubury's
    Teleport is option 4). (g) Wrath: 22118 is "Wrath
    talisman" and 22121 "Wrath tiara" in the cache; the
    ruins row works for Wrath, and only the TALISMANS
    map lacks Wrath (plan §1.6 wording corrected on
    update). (h) No verbatim import used:
    `ourania-altar.json` (SHA-256 `fe179370…`) and
    `runecrafting-ruins.json` (SHA-256 `9790bd17…`)
    are transcribed into Go source with line citations
    + round-trip tests. (i) No full OSRS parity claimed.
    No new hub family (69/108, `Api.On*` 73).
43. Phase 60 residual gaps (Construction; all documented at
    the port sites, none silent): (a) Live verification is
    DONE (14 of 14 legs, 111 checks — see the phase-60
    paragraph); eleven live-found bugs fixed in-phase
    (three location/hotspot/interface fixes, two servant
    fixes, one engine fix in the NPC spawner, the
    teleport-tablet break handler, two nexus fixes, the
    teleport-landed house clear, and the staircase
    claim/case fix). (b) Retrieval.Construction.js (36
    lines) NOT ported — required by nothing anywhere in
    the whole server tree (survey §4), dead code as far
    as measurement can tell. (c) Dungeon guards never
    spawn: `refreshMonsters` spawns nothing (the leg
    builds the room + skeleton guard and re-enters in
    normal mode confirming no guard NPC appears); the
    dungeon state, treasure chest, and challenge mode
    are otherwise ported. (d) Scrying is scry-only
    upstream — the plan first claimed pool restore +
    spellbook swap; `Scrying.Construction.js` has
    neither (plan §1.4/§1.6 corrected at port time).
    Spirit-tree travel, BoneAltars offering, and diary
    gates fail closed (gaps 35/40 carry the first two);
    the ShootingStars forecast is ANSWERED since phase 66
    (live-verified through the mahogany telescope — see
    gap 49). (e) `farming:use-water` is
    unanswerable across packages (the request struct is
    unexported), so GardenPlants watering cannot reach
    Farming. (f) No `poh_amulet_glory` loc exists in the
    rev-242 cache (only Xeric/Digsite mounted amulets);
    no `TELESCOPE` / `ADVENTURE_LOG` / `LEVER`
    buildables either (hotspot keys; the real ones are
    `WOODEN_TELESCOPE`, `MAHOGANY_ADVENTURE_LOG`,
    `OAK_LEVER`); the lowest head trophy needs
    Construction 38, so there is no level-1 head trophy.
    (g) A teleport tablet broken in the Wilderness skips
    the `spell:teleport-confirm` warning prompt (the
    hard Wilderness-level and TeleBlock refusals still
    apply). (h) Cosmetic trailing `.s` / `.i` on two
    chat lines (noBedroom mesbox, altar recharge)
    undiagnosed. (i) The Servants' Guild inner door
    (1535) click-to-open is untested live; the
    closed-house-door toggle is wired but never
    exercised live. (j) `houseHasFurniture`-class
    collisions: the five slices defined the same
    package-level helpers and `*shared` methods
    independently; all were unified at merge, with
    challenge mode corrected to live in C2's dungeon
    state (TS `Dungeon.Construction.js` WeakMap), not
    the house save. (k) House allocation uses Go's
    `NewTemplatedInstanceArea(13,13)` slot allocator
    (tiles 8192+), not the TS 16×16 grid at (6400,6400)
    stride 112 — the session's REBUILD_REGION path only
    works through `TemplatedInstanceArea.BuildScenePalette`.
    (l) No `SendPlayerOption` frame exists in Go, so the
    kick option is tracked state-only; no name-input
    resume (`resume_p_namedialog`); no pathfinding query
    (`isHousePortalReachable` returns true); chairs sit
    via the `chair_sit` animation (no skill-animation
    hold); roofs unused (TS `buildPalette` has no roof
    step). (m) No verbatim import used: all 15 JSONs
    transcribed into Go source with line citations +
    round-trip tests (SHA-256s in `docs/phases/PHASE60_PLAN.md`). (n)
    No full OSRS parity claimed. No new hub family
    (69/108, `Api.On*` 73).
44. Phase 61 residual gaps (Hunter; all documented at the
    port sites, none silent): (a) Live verification is
    DONE (17 of 17 legs, 69 checks — see the phase-61
    paragraph); three live-found bugs fixed in-phase (the
    NPC lure walk, the quest-stage persistence, the
    falcon registration grace). (b) The Fossil Island
    underwater area plugin is NOT STARTED, so
    `driftNetEnter` fails closed ("The drift net cavern
    is not reachable yet.") and the cavern session paths
    — drift-net setup/chase/harvest and Annette's net
    storage — are unreachable live; a cavern login ejects
    to the outside tile (3729,10294,1) per TS
    `DriftNets.Hunter.js` login:95-102. Annette's storage
    exchange is unit-tested (`TestAnnetteDepositWithdraw`:
    deposit clamps to inventory and to the 2,000
    capacity, noted/unnoted withdraw, closed-interface
    refusal) but live-unobserved until the cavern lands;
    the driftnets leg verifies the fail-closed Ceto flow
    a real player hits today. (c) Quest/diary gates fail
    closed (stage-attribute fallback, no quest/diary
    system in Go): Eagles' Peak and Bone Voyage stages
    read from player attributes; `x_marks_the_spot`,
    While Guthix Sleeps (broavs), Ardougne diary extra
    rolls, and Rada's blessing (aerial) are unanswered.
    (d) League stand-ins are emit-only (the
    `hunter:catch-chance` relic, guardian-extract style
    answers); Treasure Trails / Collection Log / Combat
    Achievements are emit-only. (e) Pet rolls emit
    through `hunter:success` with the TS pet bases only —
    Go has no pet-follower system. (f) SkillCapes /
    max-cape tiara-equivalence: `skillcape:has-perk` is
    unanswered in Go. (g) `ponytail:` estimates are
    ported as TS's explicit estimates with the comments
    preserved (tatty-fur quality, the Herbiboar 1/100
    tracking failure, birdhouse clue-nest pre-rolls) —
    not OSRS-verified rates. (h) The Farming tree was
    not re-ported: Herbiboar's only Farming touch goes
    through the exported `SplitForOpenHerbSack` /
    `StoreInOpenHerbSack` accessors in
    `internal/content/farming/guild.go`. (i) No verbatim
    import used: all 7 JSONs transcribed into Go source
    with line citations + round-trip tests (SHA-256s in
    `docs/phases/PHASE61_PLAN.md`). (j) No full OSRS parity claimed.
    Four new hub families (onNpcRoute, onItemOnPlayer,
    onCanEquip, onCanUnequip — 73/108, `Api.On*` 77).
45. Phase 62 residual gaps (Sailing; all documented at the
    port sites, none silent): (a) Live verification is
    DONE (14 of 14 legs, 92 checks — see the phase-62
    paragraph); two live-found bugs fixed in-phase (the
    private-area Find branches, the cargo category
    resolution) plus the `::staticship` developer spawner.
    (b) Quest content fails closed (no quest system in
    Go): Pandemonium stages and quest-gated docks/crew/
    trials read `quest:is-complete` defaults. Live
    consequences: shipwright destroy is refused
    (Destroy.Shipwright.js:80 gates on Pandemonium; the
    destroy flow is unit-verified), quest-gated crew
    (Olga, Zarah, Siad, Jenkins, Virginia) cannot be
    recruited through dialogue (`::crew` bypasses, as
    upstream's dev command does), current-duck spots
    other than Catherby Bay answer "You don't spot any
    currents worth tracking.", drink-crate pry-open
    always refuses for want of a crowbar (Prying Times),
    and the Fishier docks at Port Sarim (Fremennik
    Trials fallback). Named shipwrights ("Shipwright …")
    wait for Pandemonium with the fallback line; Junior
    Jim's services run. (c) Diary gates/rewards fail
    closed (no diary system): diary XP/bonuses never
    apply. (d) Skillcape perks beyond the sailing-owned
    rename/teleport event surface are unported; the
    `sailing:cape-*` events are emitted/answered.
    (e) Collection log, combat achievements, treasure
    trails, omnishop, settings and notification
    producers do not exist in Go: emits are kept
    (`notification:show`, `boss-hud:reset`,
    `collection-log:obtain`, the panel's
    `settings:option-chosen`/`quest:stage-changed`
    handlers, the warnings' `settings:set`), answerers
    degrade to the documented no-producer default —
    cargo/port warnings ask every time. (f) Random-events
    teleport content is unported: Spyglass charting's
    side-tab hiding degrades (views/XP/camera ported).
    (g) PoweredStaff staff-charging degrades to the
    unported-item default; cargo storage ports in full.
    (h) Static ships spawn only through `::staticship`
    (upstream the owning quest/plugin spawns them);
    trial ships spawn from the trial master as upstream.
    (i) Barracuda Trials degradations: the Resonance
    headbar (82) is not drawn (Go NPCs carry no
    headbars; strike counting is exact), the area song
    is a no-op (trial songs still send as packets), the
    boat-damage hitsplat on the HP-bar NPC is not sent,
    storm clouds use ignore-clipping only (no
    walk-through-entities flag), cutscene cameras glide
    to tiles. (j) Crew NPC deck walking is checkpoint
    expansion with a place-after-20-ticks fallback (no
    walk-through-entities flag in Go); crew at-sea lines
    run through the wired transcript-variant seam.
    (k) The before-NPC-interaction placement deviates:
    Go runs click → name → before → any, TS runs handle
    → before → generic → any (documented in
    npcinteraction.go). (k2) The Boat Emporium's native
    omnishop interface (819) is NOT STARTED: the
    describe/can-buy/purchase handlers are faithful and
    buying falls back to a chatbox menu over cache stock;
    the workbench's `storage:amount`/`storage:take`
    emits do not yet interop with Construction's
    plank-sack answerer (payload type mismatch), and
    fractional Construction XP from part builds truncates
    to whole XP. (k3) Sea-combat engine gaps:
    `npc-drops:roll-table`/`roll-shared`/`place` have no
    Go answerers, so creature harvest falls back to the
    `extra-rolls` main roll (always/tertiary entries
    lost) and shared salvage lines fall back to their
    empty slot; `combat:burn-immune` is answered but no
    engine emitter exists, so burn immunity is
    unenforced; deck ranged/magic against creatures is
    engine-blocked (Go combat has no CombatPosition
    root-distance; the cannon is the working weapon);
    the HP-bar NPC's custom bar id/width cannot be sent
    (HP is scaled so the default bar fraction tracks);
    pet rolls emit `sailing:success` only (no pet
    system). (l) The sidepanel sends
    varbits/varps before the mount frame (client-visible
    order equivalent); the drop-warning proceed guard
    compares ID+Amount where TS compares reference
    identity. (m) `UseItem` has no deck branches in TS
    (checked 2026-12-05), so none were added. (n) No
    verbatim import used: all 16 JSONs transcribed into
    Go source with SHA-256 verification + round-trip
    tests (SHA-256s in `docs/phases/PHASE62_PLAN.md` §1.3). (o) No
    full OSRS parity claimed. Two new hub families
    (onBeforeNpcInteraction, onCanBankItem — 75/108,
    `Api.On*` 79).

46. Phase 63 residual gaps (Arceuus + Reanimation; all
    documented at the port sites, none silent): (a) Live
    verification is DONE (8 of 8 legs, 52 checks — see
    the phase-63 paragraph); two live-found ENGINE bugs
    fixed in-phase (death-event LastDamager capture;
    overlapping-target step-off routing). (b) The A
    Kingdom Divided lock FAILS CLOSED (no quest system in
    Go): every non-open Arceuus spell (Skeletal/Undead
    Grasp, Superior/Dark Demonbane, Dark Lure, all 10
    utilities, all 9 thralls) refuses in production until
    a quest system answers `quest:is-complete`, a plugin
    answers `magic:spell-unlocked`, or the world config
    lifts `quests:equipment-requirements`. The open set
    (Ghostly Grasp, Inferior Demonbane, Resurrect Crops,
    4 reanimations, all teleports) casts. Live-verified
    both ways (lock leg + overlay legs). (c) Teleport
    quest gates fail closed the same way (Priest in
    Peril ×3, Biohazard, The Great Brain Robbery, Monkey
    Madness I); standard-book teleport quest locks stay
    unenforced (gap 34(f) residual, unchanged — the new
    QuestGate seam serves the Arceuus rows only). Harmony
    Island's quest key is TS's `great_brain_robbery`
    (ArceuusSpells.ts:265). (d) The 3 combat-target
    Mark/Lesser/Greater Corruption spells are NOT ported
    (PHASE51_PLAN §2.4: self-cast forms are canonical);
    casting them at a target falls through unclaimed.
    (e) CLOSED in Phase 65: the demon flag is live. The
    Phase 65 monsters import (gap 37(n)) feeds
    `IsDemon()` from the dump attributes, so demonbane
    lands on demons (live: imp hit for 8 on smoke65) and
    Ward's tenth-reduction triggers (live: black demon
    hits capped at 15). The
    `combat:demonbane-vulnerability` attribute still has
    no content writer — moved to gap 48(b). (f) Death Charge: the
    special-attack bar refresh has no Go seam (energy is
    set; the bar redraws on the next interface update);
    the player-kill path is not ported (TS triggers from
    NPCDeathTask only). (g) Grasp freezes carry kind ""
    (TS's null), so the Freezes consumer's PvP 10-tile
    release watch does not run for grasps. (h) Demonbane/
    Dark Lure end graphics play from FinishCast rather
    than the shared impact-presentation lookup (same tick,
    same order; `spellEndGraphic` knows only standard/
    Ancient tables). Cast/impact sounds exist only for
    Undead Grasp in `combat_sounds.go` (pre-existing table
    gap). (i) Fractional-XP truncation (the known int-XP
    gap): Degrime grants Σtenths/20 truncated once;
    offerings sum tenths before one truncated grant; Vile
    Vigour's sub-1% Prayer cost rounds up to 1 point (Go
    levels are ints; whole percents exact). Degrime/Vile
    Vigour refusal wordings are TS guesses, ported as-is.
    (j) `skills:level-boost` has no answerer in Go yet,
    so Degrime's boost reads 0. (k) The AKD lock's
    `magic:spell-unlocked` emit carries Name (the Go
    payload shape, Charge/Lunar precedent); TS emits
    spellId. (l) If a thrall/reanimation spawn finds no
    world wiring (NoCache-style degradation) the cast
    still pays runes and grants XP with no creature (TS's
    spawn cannot fail, so no TS refusal exists to mirror).
    (m) The exported `LookupTeleportSpell(name)` stays
    name-only first-match for existing content callers
    (spellteleports tablets, construction nexus);
    book-awareness lives in the cast routing — construction
    nexus destinations named after Arceuus teleports now
    resolve tiles from the spell table (construction suite
    passes). (n) The Cemetery teleport lands inside the
    Wilderness box (TS destination, level ~29):
    teleporting out is refused until the player walks
    south — TS-faithful, pinned live. (o) No verbatim
    import used: all tables transcribed with line
    citations + round-trip tests. (p) No full OSRS parity
    claimed. Gap 34(a) (Arceuus NOT STARTED) and gap
    34(h) (Shadow Veil avoid) are CLOSED by this phase;
    gap 34(f)'s Arceuus Ape Atoll shared-name case is
    CLOSED (book-aware lookup, live-verified).

47. Phase 64 residual gaps (Prayer cluster — BoneAltars,
    BarbarianPyres, Ectofuntus, RalosRise, PrayerUnlocks;
    all documented at the port sites, none silent):
    (a) Live verification is DONE (7 of 7 legs, 94
    checks — see the phase-64 paragraph); three
    live-found bugs fixed in-phase (the Construction
    burner Light option compared case-sensitively
    against the listener's lowercased option; burner
    lit state keyed per hotspot, merging the chapel's
    two burners; the ectofuntus grinder's first session
    after boot stamped a stale start cycle and never
    ran). (b) The King's Ransom gate is fail-OPEN,
    TS-faithful ("Disabled or unavailable quests impose
    no requirement", PrayerUnlocks.plugin.js:105):
    Chivalry/Piety are usable until a quest system
    answers the tri-state `QuestCompleteQuery`; varbit
    3909=8 is sent at login. A future quest producer
    must answer `prayerunlocks.QuestCompleteQuery` (not
    the fail-closed `game.QuestCompleteRequest`) and
    must not double-drive varbit 3909. (c) Zeal (84)
    is unreachable: the Fractured Archive content is
    not ported; the `onPrayerDisabled` gate family is
    live for it. (d) CLOSED in Phase 65: the ferocious
    barbarian spirit (5566) fights on dump stats (HP
    190, max hit 18, crush, aggressive) since the
    monsters import landed; live-verified on smoke65
    (died at exactly 190 cumulative damage). (e) The ectophial refill
    immunity covers direct hits only: poison/venom
    pulses bypass `RegisterIncomingDamageModifier`
    (Go has no `combat:damage-apply` seam), so a pulse
    at ticks 3–5 still damages. (f) The bonecrusher
    variant is unreachable in production (no diary
    producer; the diary emit fails closed); the
    bonecrusher's crush behavior is a separate entry —
    Ectofuntus only hands it over. (g) Fractional XP
    truncates to whole XP (Go-wide, gap 35(k)): Chaos
    altar 15 vs 15.7, bat bonemeal 21 vs 21.2, pyre
    fractions, odd soul-shard counts (5.5 each). (h)
    `sendTab(5)` is skipped (no seam, cosmetic);
    level-up pause handlers are registered but inert
    (no SkillLevelUp emitter); the `equipment:effects`
    Zealot set text is inert (no producer);
    `player:interaction-cleared` is inert. (i) Mangled
    bones have no in-world supply: the confused/lost
    barbarian spirits are Barbarian Training spawns
    (unported), so the mangled pyre path is
    `::item`-only until that content lands. (j) Sunfire
    wine is unobtainable in Go (pre-existing;
    production out of scope). (k) The unlock-bypass
    producers (PvP/LMS/Duel/Grimoire) are unported, so
    `prayer:unlocks-bypass` always answers false. (l)
    Pyre state is keyed tile+private-area (a recorded
    safe deviation from TS's tile-only key); the pyre
    ownership two-player path is unit-covered only
    (the harness is single-client). (m) The house
    burners' random lifetime tail (200+level ticks,
    Phase 60) stays unmodelled. (n) The cape hanger's
    `findFurniture` keeps the same object-id collision
    class the altar paths were made location-aware for
    this phase (two same-loc pieces share an id).
    (o) No verbatim import used: every table
    transcribed into Go source with line citations +
    round-trip tests. (p) No full OSRS parity claimed.
    Gap 35(a)–(d), 35(g) and 36(f)'s BarbarianPyres
    are CLOSED. One new hub family (onPrayerDisabled —
    76/108 firable, `Api.On*` 80) plus the `Api.RemoveNpc`
    seam.

48. Phase 65 residual gaps (monsters-complete.json import;
    all documented at the port sites, none silent):
    (a) CLOSED in phase 67: `npc-status-immunities.json`
    imported verbatim (Tyler approved 2026-12-07;
    544,182 B, SHA-256 a648aad7… pinned by test) — poison
    immunity (986 NPCs), venom immunity (1,098), and
    freeze resistance (143, 126 at 100) now apply at boot
    (applied=3947, mismatched=0, unmatched=0); see gap 50
    for the residuals. (b) The `combat:demonbane-vulnerability`
    attribute has no content writer (from gap 46(e)):
    the demonbane accuracy multiplier reads vulnerability
    1 for every demon. (c) Dump fields stored but unread
    by Go content yet: slayer_xp, slayer_masters,
    category; the members bool is stored and read only
    where content already consulted it. (d) The import's
    behavioral delta is dump-wide and TS-faithful by
    construction (the loader machinery predates the
    import): 3,889 NPCs gained real hitpoints, max hits,
    attack speeds/types (321 ranged, 228 magic), bonuses,
    aggression (2,337), poison (164) and venom (23)
    flags, demon (199) and undead (531) attributes, and
    dump examine text. Live verification sampled the
    named consumers (demonbane, Ward, the Slayer gate,
    the spirit, a ranged dagannoth, the goblin
    regression); per-NPC combat balance beyond those
    samples is dump-faithful, not leg-verified. NPC
    ranged accuracy reads the dump ranged_level (the
    dagannoth's is 1, so it rarely lands on 99 Defence —
    TS reads the same dump). (e) No name-mismatch drops
    at rev 242 (mismatched=0); a future cache revision
    whose names drift from the dump would drop entries
    by the name guard, exactly as TS does. (f) No full
    OSRS parity claimed. Gap 37(n), 46(e) and 47(d) are
    CLOSED. Content rows unchanged at 47 of 577 (engine/
    data phase, no new content row).
49. Phase 66 residual gaps (Leftovers — BoltEnchanting,
    CraftingSpells, AgilityDispenser, ShootingStars,
    Woodcutting Guild; all documented at the port sites,
    none silent): (a) `magic:spell-batch` has no Go
    consumer: CraftingSpells implements its batches
    directly and preserves the emit (read back unanswered,
    so the table batch stands). (b) `diary:is-complete`
    unanswered: Tan Leather's Fremennik diary gate fails
    closed (refusal live-verified). (c) Treasure trails
    and looting bag have no Go consumers:
    AgilityDispenser's `treasure-trails:*` /
    `looting-bag:store` emits fire unanswered and TS's
    fallbacks apply (paid Tag answers the no-bag box live;
    the medium scroll is awarded plain unless one is
    carried). (d) `storage:gather` has no gem-bag
    answerer: ShootingStars gems take TS's unanswered
    fallback (inventory, then floor); the shared Go
    payload shape carries no `announce` flag. (e) The
    crashed star's headbar NPC spawns and despawns, but
    Go NPC sync has no headbar state yet (sailing
    crystal-extractor precedent) — fill is tracked, layer
    timing unaffected. (f) Star landing-schedule timing
    is unit-covered (real interval is ~90 minutes);
    live legs used `::star spawn`. Dusuri's exchange is
    unit-covered (dialogue driving skipped live).
    (g) The Guild's busy check reads its own busy map
    plus TS's `agility.obstacle` attribute, which Go's
    Agility never sets (busy lives in its runs map) — a
    player mid-Agility-obstacle won't read busy at the
    guild gate (thieving's seam carries the same limit).
    The guild carries a minimal local step runner
    (Agility's is package-private). The +7 invisible
    boost and redwood climb are unit-covered, not
    live-observed. (h) Fractional XP truncates
    (BoltEnchanting/CraftingSpells 17.5→17 class,
    stardust 32.8→32) — the Go-wide integer-XP class.
    (i) No full OSRS parity claimed. Gap 16(a)'s Guild,
    gap 29(j)'s CraftingSpells, gap 41's
    AgilityDispenser, and gap 43(d)'s ShootingStars
    forecast are CLOSED. Content rows 48–52 of 577.
50. Phase 67 residual gaps (immunities import + `::npc`):
    (a) The TS `::npc` world-capacity refusal is
    unreachable in Go: `QueueAddNPC` never fails, so a
    full world cannot refuse the spawn (the local
    display-limit warning covers the client side).
    (b) `::npc` spawns are unowned (owner=nil); inside
    a house instance an unowned spawn may not sync to
    the house owner (no private-area handoff for
    unowned spawns) — untested live, TS spawns are
    likewise unowned. (c) `::npcperm` and `::npcs`
    stay unported. (d) The ToxicBlowpipe plugin —
    CLOSED in phase 77: blowpipe venom applies (see
    gap 61). (e) The
    `combat:freezable` flag has no Go producer: TS sets
    it only in the unported Phantom Muspah, Whisperer,
    and Wilderness Bears boss plugins, so size>2 NPCs
    at freeze resistance 0 refuse freezes until those
    bosses port (TS-faithful). (f) Per-NPC immunity
    balance beyond the sampled live legs is
    file-faithful by construction (the loader applies
    the file verbatim behind the name guard); a future
    cache revision could name-mismatch entries, which
    the guard drops as TS does. (g) CLOSED in phase 69:
    Food + Potions ported in full (see the phase-69
    paragraph and gap 52). (h) No full OSRS parity
    claimed. Gap 48(a) is CLOSED. Content rows
    unchanged at 52 of 577 (engine/data phase).

51. Phase 68 residual gaps (quest foundation +
    Doric's Quest):
    (a) SideJournalDefaults is unported: the quest
    tab does not open 399 in real play, nothing
    emits `quest:list-refresh`, and the list flags
    first send on a refresh (stage change, level-up)
    rather than at login; the character summary 712
    and diary tab 259 wait on the same plugin. Row
    actions dispatch without the mount, so the
    runtime is fully exercised at packet level.
    (b) Diaries are a separate slice: their 50
    references stay closed and Tan Leather keeps
    refusing until a diary foundation lands.
    (c) 192 quests stay unported and fail closed:
    the 117 references now answer only where a
    ported quest's state decides them (Doric's
    Quest today). The King's Ransom gate stays
    unanswered, so Chivalry/Piety remain fail-open
    per TS and varbit 3909 is never driven by the
    runtime (gap 47 unchanged). (d) Deferred quest
    machinery: books (392/680), the startDialogue
    step runner, ChatheadAnimations, quest-gated
    equipment/shops consumers, SirTiffy, QuestCape,
    QuestHelper, quest locks/scenes, Watchtower.
    (e) `npc-drops:quest-item` stays unanswered
    until a ported quest answers it (TS answers it
    per-quest, not in the runtime). (f) NoCache
    mode: metadata reads as an empty table — header
    stats still send (varp 101 = saved QP, varbit
    totals zero), row flags and row actions skip.
    (g) The world-map marker uses the player's tile;
    TS's boat world-tile nuance is unported. (h) No
    full OSRS parity claimed. Content rows 53 of
    577.

52. Phase 69 residual gaps (food eating + hardening):
    (a) Separate entry plugins stay unported:
    ChuggingBarrel, BlightedItems/BlightedSpellSacks,
    RockCake, PhoenixNecklace, BottomlessMilkBucket,
    and the CameraShake settings-row lock handler
    (the keg-sway gate varbit 16110 is implemented
    inline in Potions). (b) NMZ Overload (11730-11733)
    stays with the unported NightmareZone; Relicym's
    balm drinks for no effect (the disease model is
    unported; its parasite-orb emit fires unanswered).
    (c) Unanswered-by-design emits whose consumers are
    unported: `potions:area` (CoX/vampyrium owners —
    gourds and vampyrium potions refuse outside,
    fail-closed), `potions:stamina-effect` (ring of
    endurance), `skillcape:has-perk` (SkillCapes),
    `stats:boost-decay` / `stats:boost-held` (Rogues'
    Den / saturated heart), `stats:natural-restore` /
    `stats:hitpoints-regen` (area/gear owners),
    `combat:status-apply` / `combat:dragonfire-breath`
    (relic immunity / shield charging),
    `potions:validate-drink`, `poison:cure-from-orb`
    fallbacks. (d) `sendEffectTimer` has no Go seam
    (the TS PacketSender method is a no-op stub, so
    nothing observable is lost). (e) The bot-node food
    exports exist in the Go package for parity; bots
    are unported. (f) Corrupt-save diagnostics: login
    still answers code 8 (TS-identical), but the
    server log now names the character and the parse
    error; level-from-XP on load is TS-identical
    (base level floors at the XP-implied level, the
    current level is preserved and restores
    naturally — pinned by test, no behavior change).
    (g) No full OSRS parity claimed. Content rows 56
    of 577 (Food + Potions + Dragons).
53. Phase 70 residual gaps (AgentMcp core):
    (a) Phase 71 scope: Edit* + Cache landed in
    Phase 71a (see gap 54); Load (3), Perf (3),
    Vision (2) landed in Phase 71b (see gap 55);
    `loc-sizes.json` import decision presented
    2026-12-08, awaiting Tyler (not imported).
    QuestHelper (3) excluded — needs the unported
    Java-bridge runtime. (b) `advance_time`
    consumers: Farming + Hunter birdhouses answer;
    other timed content has no consumer yet
    (handledBy names only those two). (c)
    `player_option` slots 3-8 (Follow and the
    rest) decode and drop in the listeners, as
    before Phase 70; Attack/Trade work. (d)
    `send_packet` no-op tails: packet types whose
    listeners drop by design (plugin_message,
    movement_input, character_*, login_forget,
    teleport/face/pathfind/emote/world_map_click/
    item_spawner_search/interaction_stop,
    appearance) inject faithfully and do nothing,
    matching the core's existing drops; `raw` and
    `local_trigger` Buffer fields are accepted as
    JSON byte arrays or Node Buffer objects (TS
    cannot express them over MCP at all).
    (e) Inventory sub-op clicks build the native
    IfButtonSub packet faithfully, but no content
    consumes SubOpID yet, so submenu choices have
    no effect. (f) The friends-chat setup screen
    does not exist in Go: `clan_chat_setup`
    applies the Relations setters directly (end
    state matches; the 100-tick propagation delay
    TS describes is not reproduced). Clan channel
    state is in-memory only (TS parity: channels
    do not persist). (g) Onboarding "show" is a
    no-op emit: no Go consumer of
    `account:skip-onboarding` exists yet, so new
    headless accounts see whatever first-login
    screens the core presents (none block MCP
    driving today). (h) Interaction-mode sends
    have no Go sender, so the client log's
    interactionModes part stays empty; NPC
    animation/chat ticks report the true stamp
    cycle (TS reports first-observation tick).
    (i) `plan_route` waypoint choice may differ
    from TS on ties (same planner rules, Go map
    iteration order); `travel_to` walk legs use
    the core RouteFinder per hop, so the known
    far-WALK >64-tile gap (Phase 12) is worked
    around by 30-tile hops, not fixed. (j) The
    rights grant sends no chat-crown refresh (Go
    has no StaffCrowns content; crowns are
    content-set only). (k) Bank Withdraw-X/
    Deposit-X send the amount a tick after the
    click (Go arms the prompt on the click; TS
    dispatches both together) — outcome parity.
    (l) No full OSRS parity claimed. Content rows
    57 of 577 (AgentMcp core).
54. Phase 71a residual gaps (AgentMcp Edit* + Cache):
    (a) Held out pending Tyler's loc-sizes.json
    import decision (2,214,247 B, SHA-256
    8009d57b…7274, presented 2026-12-08, not
    imported): `find_similar_locs` excluded
    entirely (no working part without the file);
    `describe_object.sizes` always null;
    `capture_style` wallSize null + sizeWarnings
    empty; `build_house` storey gaps at TS
    defaults (wall 37, roof 12). All four are
    TS's absent-file behavior; approval lands the
    import (hash-pinned) + real sizes. (b) Phase
    71b scope landed (Load/Perf/Vision, gap 55).
    QuestHelper stays excluded (Java-bridge
    runtime unported). (c) Preset/sets catalogs are
    embedded transcriptions (edit-presets.json
    c361cd9d…, edit-sets.json b2692583…); TS
    re-reads them per call, so on-disk edits to
    upstream-shaped files have no Go effect. Seed
    styles merge under the runtime styles file
    (first capture persists the seeds too); seed
    styles lacking roof/window marshal back as
    null (TS consumers treat absent == null). No
    bundled templates (optional imports not
    approved) — list_templates starts empty.
    Styles/templates live under data/agentmcp/
    (TS: plugins/agent/data/) with the same env
    overrides. (d) Terrain commit persists a
    terrain-only fallback as .terrain.dat via
    GetRegionPack(id, nil); TS packs the carried
    objects in that path — restart behavior is
    identical (terrain-only replacement keeps
    cache objects), only the on-disk form differs.
    Terrain edits stream on scene rebuild, not at
    edit time (TS parity); collision follows on
    fresh region loads. (e) Cache ordering
    deviations: param-map link targets and search
    iteration are id-ascending (TS: Map/gameval
    insertion order); result JSON keys marshal in
    Go map order (shapes/values identical).
    Actions render absent slots as JSON null (TS
    sparse arrays). (f) applyPlacements with no
    object registry (tests only) reports skipped
    "no object registry"; Go's Register cannot
    fail, so the TS register-throw skip path is
    unreachable in production. plan_build/
    list_presets answer without tick marshaling
    (pure planning; no world/file state). Spawn-
    file parse errors carry Go json error text
    after the TS `Cannot read <file>: ` prefix.
    (g) remove_npc radius search is Chebyshev
    same-plane (TS getNpcsNear metric unstated);
    tower squares in planWall pass the caller's
    side (TS defaults left — differs only for
    side:"right" walls with towers). (h) Live-
    skipped, unit-covered: clear_area cache-
    removal/orphans, restore_area, paste_template
    live, capture round-trips, generator live
    builds, terrain too-large fallback, multiloc
    resolvedForPlayer. (i) Content spawns through
    Api.SpawnNpc still queue behind the boot
    backlog for the first ~2 minutes (pre-existing
    eager-spawn gap); only spawn_npc takes the
    front-of-queue seam. (j) No full OSRS parity
    claimed. Content rows 57 of 577 (AgentMcp).
55. Phase 71b residual gaps (AgentMcp Load/Perf/
    Vision): Phase 71 complete — 85 tools live (89
    upstream − QuestHelper 3 excluded −
    find_similar_locs held out, gap 54(a)).
    (a) Perf coverage: ServerPerf phases are
    world.* (World.runPhase), player.process.*
    (10 of TS's 11; walk_to_interaction has no Go
    Process segment — the world walk-to sweep
    covers it), and combat.process.can_attack.
    TS's network.flush.*, task.<name>,
    world.activate_npc_spawns, and other combat.*
    sub-phases are not instrumented. The
    SERVER_PERF_* snapshot-file writers are not
    ported (no tool reads them). Drift is
    measured per firing as in TS; the Go engine's
    schedule self-corrects differently after a
    >1-tick stall (TS resets its schedule).
    ServerPerf collection is always on (TS
    parity): a phase measure is two clock reads
    plus a map add on the tick goroutine.
    PluginPerf is opt-in (off = one atomic load
    per hook call); handler names derive from Go
    function values (withProfileLabel/profileName
    unported); area handler names use the area
    name (TS: constructor name); the collector is
    process-wide like TS's statics. Dialogue hooks
    are untimed (TS parity).
    (b) Load: wander runs at tick start (TS: a
    tick-rate interval timer); load players keep
    the DEVELOPER grant (TS parity — TS load
    logins take the same headless path). Save
    skipping now honours the
    bot-skip-persistence attribute on every save
    path (snapshot, disconnect, autosave,
    shutdown); Go writes no character file at
    account creation, so a load player's file
    simply never appears (live-verified against
    a control player's logout write).
    (c) Engine fix the Load leg exposed: login
    activation (save activation, sailing OnLogin,
    EmitPlayerLogin) now runs on the tick
    goroutine via a tick-start task queue
    (cmd/server/ticktasks.go). It previously ran
    on the connection goroutine, so concurrent
    logins raced shared content maps (observed:
    farming onPlayerLogin concurrent map writes
    under an 8-login load_spawn batch). Enter
    still returns only after activation, keeping
    the emit-before-bootstrap order.
    (d) Vision: Go env additions
    VISION_HARNESS_PATH, VISION_NODE, and
    VISION_RENDERER (default webgpu = TS
    behavior). The client URL comes from
    VISION_CLIENT_URL only (TS also reads the
    worktree .env PORT). Tick fields read 0 when
    no world is wired (tests). On this VM the
    Playwright headless shell cannot present a
    WebGPU swapchain under SwiftShader GL: the
    device is destroyed on swapchain resize
    (SharedImageBackingFactory has no
    WebgpuSwapChainTexture backing), so WebGPU
    captures return a blank scene (login/world
    state correct) — the same result TS's tools
    would produce with this browser. The live
    leg therefore captures through
    VISION_RENDERER=webgl (the client's WebGL
    renderer under SwiftShader): real scene
    pixels and an ffmpeg MP4 clip verified.
    Screencast frames trickle in the headless
    shell (~1 frame per few seconds), so short
    clips can legitimately report frames: 0;
    the leg's 20-second clip produced a video.
    Harness browser profiles under /tmp leak on
    kill (TS harness behavior); on a small tmpfs
    they can starve CacheStorage — the leg
    clears stale vision-cap-* profiles first.
    (e) Live-skipped, unit-covered: perf_sample
    profiling-restore on tool error, load_spawn
    partial-failure error list, vision exports-off
    temp path + clip frames-deletion, harness
    timeout path. (f) No full OSRS parity
    claimed. Content rows 57 of 577 (AgentMcp).

56. Phase 72 residual gaps (four quests):
    (a) BottomlessMilkBucket is not ported;
    Cook's Assistant emits the bottomless-milk:
    holds/spend hooks (map payloads) but carries/
    takeOne are inventory-only, so a bottomless
    bucket never satisfies the milk ingredient
    until the bucket lands (gap 52's set).
    (b) One Small Favour and Temple of the Eye
    are not ported; their Sanfew/Sedridor guards
    are ported in shape and answer false, so
    both NPCs always serve Rune Mysteries /
    Druidic Ritual dialogue. (c) Live-skipped,
    unit-covered: Cook's partial hand-overs and
    empty-pot/bucket lines, Witch's some/none
    variants and cauldron-miss line, Druidic
    dip refusal, Rune Mysteries recovery paths
    (lost talisman/package/notes, full-inventory
    refusals, doubted branch, Aubury tea),
    withheld-XP reward. The rat-tail drop is
    live-covered (rat 2854; 1020-1022 carry no
    Attack action in the cache defs, so the leg
    targets 2854). (d) The morph-index engine
    fix (DefinitionID-led index lookup) also
    changes Talk-to resolution for every other
    morph placeholder NPC; the suite + Doric's
    regression leg cover the common paths, but
    morph NPCs beyond Sedridor/Aubury were not
    individually live-driven. (e) No full OSRS
    parity claimed. Content rows 57 of 577
    (Quests).

57. Phase 73 residual gaps (combat hardening):
    (a) Out of scope by Tyler's phase-73 brief,
    still unported: Duel Arena gameplay, Quick
    Prayers runtime, ToxicBlowpipe (gap 50),
    sceptre/clan/PvP-world attack exemptions,
    sea-combat burn-immune/deck ranged-magic
    (gap 45). (b) Freeze attack-stop NOT
    implemented: TS/OSRS freeze is movement-only
    and a frozen in-range NPC keeps swinging;
    stopping attacks would deviate from TS and
    needs Tyler's explicit call. (c) The
    safespot stall (NPC diagonally adjacent
    across a walled shared edge, target fighting
    it) is TS-faithful and pinned, not fixed.
    (d) Dynamic-occupancy degeneration:
    `isDynamicallyOccupied` is always false in
    Go (a parity gap in the engaging direction —
    NPCs engage through tiles TS would treat as
    occupied). (e) TS ranged specials that pay
    ammo with delay 0 drop instantly there; Go
    specials ride the ranged method and delay
    by flight time. (f) `combat:stat-drain-modify`
    is still not emitted (its sole TS consumer,
    the Tome of Water, is unported; the curse
    percent is a fixed constant). (g)
    `NPC.SetMultiCombat` has no production
    callers (TS sets it from boss content; the
    barrage spread gate reads it for NPC
    primaries outside multi zones). (h)
    Live-skipped, unit-covered: barrage spread
    at the 10-target scale and blood-drain
    plural line (live legs cover 2 secondaries
    + singular), freeze disengage after a
    landed freeze (the live leg's freeze cast
    splashed; the disengage/expiry shape is
    unit-pinned), curse restoration beyond the
    first level, god-spell NPC drains (unit
    only), dark-bow flight slice (unit only).
    (i) No full OSRS parity claimed. Content
    rows unchanged (engine phase).

58. Phase 74 (NPC region gating, Tyler ordered 2026-12-11
    ahead of diaries; reverted 2026-12-12, re-landed
    2026-12-16 at Tyler's direction): ActiveRegionIndex ported in full
    (radius 1, 64x64 regions, 3x3 block per player, 15-minute
    last-active history); occupant buckets maintained on
    spawn/despawn/every SetLocation; process_npcs, reset, and
    sync buckets cover the collected active set (buckets +
    boat decks + carryover + combatActiveNpcs, index-sorted);
    refresh on login/logout/boundary crossing/boat-square
    change; unwatched bots do not wake regions, admin-driven
    bots and headless/load players do; wander gate and
    barrage pool (getNpcsNear) wired; onActiveRegionsUpdated
    hub family landed (79/108, `Api.On*` 83). Perf at full
    ~31k population, one player: process_npcs 54.5 -> 0.62
    ms avg, tick 73.8 -> 1.59 ms avg. Residuals: (a)
    CrossFloor allPlanes=false (plugin unported). (b) The
    npcsAddedThisCycle skip is preserved over TS's literal
    bucket flow. (c) Tile-occupant index not ported. (d)
    getNpcsNear wired only for barrage; other TS consumers
    (AgentMcp internals, adventure paths, pyramid, Burthorpe,
    skullball) unported. (e) NPC HP regen unported, so a
    damaged NPC's carryover lasts until heal/death where TS
    heals out of it. (f) Content All() scans (farming/hunter
    npcsFunc, AgentMcp observe) stay ungated, matching TS.
    (g) No full OSRS parity claimed. Content rows unchanged
    (engine phase).

59. Phase 75 (diaries foundation + Lumbridge, Tyler
    ordered 2026-12-16): achievement-diaries.json
    imported verbatim (134,247 B, SHA-256 4ddd4d87…
    a93414, Tyler approved 2026-12-10, re-verified
    before import); progress store with legacy-key
    migration, tier varbits + wilderness mask 4470,
    seven answerers + ::diary, journal 741, reward
    claim/reclaim conversations, lamps via the new
    XpReward interface 240, SideJournalDefaults tabs
    (712/399/259 mounts, play-time tracking, quest/
    diary row clicks), Hans Age, Emotes dispatch
    (56 rows, locks, skillcape + quest-cape emotes,
    ClientEmote opcode 254 route), Bones to Peaches,
    H.A.M. trapdoor climb-down. Lumbridge 33/41
    tasks completable; fail-closed: fairy ring (no
    producer), lava altar (TS dead check object 4091
    copied verbatim), Barrows-gloves chest (RFD
    unported, no shop opener), Ava/train/pylon/
    canoe/Tears of Guthix (unwired). Residuals:
    (a) the other 11 diaries' task modules, Cape/
    Desert/Morytania/NotedDrops NOT STARTED; diary
    answerers answer for all 12 from stored progress.
    (b) Bones to Peaches ungated (Mage Training
    Arena unported; honours the unlock attribute if
    present) — named deviation; Bones to Bananas
    still unhandled. (c) CustomCharacterSummary
    logic ported but gated off: no custom-interface
    transport in the Go hub, and the TS opt-in shape
    (world.plugins.CustomCharacterSummary === true)
    cannot trigger under Go's plugins.Foo.enabled
    config. (d) Ardougne tea-stall tasks read
    thieving:success (Go's thieving:done carries no
    object). (e) gameframe:ready/tab-mounted have
    no Go producer; side-journal restore rides
    player:bootstrap-complete. Content rows 59 ->
    64 of 577 (AchievementDiaries partial 1/12
    diaries, XpReward, SideJournalDefaults, Hans,
    Emotes; CustomCharacterSummary not counted).

60. Phase 76 (WorldAdmin admin panel, Tyler ordered
    2026-12-16; `docs/phases/PHASE76_PLAN.md`): own HTTP listener
    (WORLD_ADMIN_PORT default 49600, WORLD_ADMIN_BIND
    only with a 24+ char WORLD_ADMIN_TOKEN, else
    loopback; generated token persisted
    data/definitions/world-admin.token 0600, never
    logged), token auth on every API (Bearer or
    wa_token_<port> cookie, constant-time, Host pinned
    in loopback mode, same-origin writes, no CORS,
    1 MiB body cap, forbidden-key rejection), routes
    / + fresh embedded panel assets (written for this
    port, no upstream assets copied), /api/catalog,
    /api/preview, /api/apply, /api/cancel,
    /api/players[/save|/action] (rights live via
    carried save + snapshot / offline via store, kick,
    ban/mute via punishment lists, ban kicks),
    /api/plugins/import|install|delete (exactly
    plugin.json + <Name>.plugin.js, each 1..1 MiB,
    UTF-8, CRC, manifest validated, staging+rename
    into data/imported-plugins/<id>/, GitHub release
    download with redirect origin pin). Config:
    world.local.json layers/plan/write with hash
    check, diff, declared-option validation,
    dependency/members/self-off warnings;
    experienceMultiplier live-applies (atomic XP
    rate), every other key restart-required.
    Deviations: (a) no GameUpdate countdown or
    auto-restart — apply writes immediately, mode
    "manual", countdown unavailable, cancel returns
    cancelled:false, restart by hand/supervisor.
    (b) Imported plugin JS stored + catalogued
    awaitingLoad, never executed, no JS syntax check
    (Go compile-time plugins). (c) No Unix-socket
    /api/server/shutdown. (d) Fresh minimal panel:
    no skill icons/fonts; unauthenticated / serves a
    static login shell and static assets load without
    a token (no data); APIs still token-gated.
    (e) Catalog file/area for compiled-in plugins is
    ID/"content". (f) Core commands:permissions not
    catalogued (Go core declares no pluginConfig).
    (g) Legacy disabledPlugins migration without the
    enabled-set-identical refinement. (h) Saved
    players listed through the active SaveStore,
    profile always main. Content rows 64 -> 65 of
    577. Verified: build/vet/gofmt clean, CGO-free
    build clean, full serialized suite 66 packages,
    5,878 top-level + 1,342 subtests pass, 0 fail
    (log ~/workspace/phase76-tests.log), race clean
    on worldadmin/plugins/persist/config/game/
    cmd/server. Not deployed (Tyler VM down).

61. Phase 77 (combat residuals, Tyler picked 2026-12-10,
    `docs/phases/PHASE77_PLAN.md`): Quick Prayers runtime in core
    (internal/game/quickprayers.go — preset selection with
    conflict clears, setup interface 77, prayer-book/orb
    toggle, set-from-active, checkActive, bookPrayer Zeal,
    selection owned by entry/snapshot; closes gap 35(e))
    + the special-attack activation route
    (CombatSpecial.activate port, 593 spec buttons, spec
    orb; no arming route existed) + ToxicBlowpipe content
    (toxic/blazing/drygore: charging/swap, check/unload/
    uncharge/dismantle with the 584 confirm, ground pickup
    into the pipe, combat method speed 3/4 with armed
    spend after the roll, venom 1/4 that applies — closes
    gap 50(d) — special heal, toxic_blowpipe special
    drain 50 x1.5/x2.0) on new game seams (ranged ammo
    resolver/handler registries, bonus providers, blazing
    alias, CheckAmmo amount/silent). Residuals:
    (a) worn-item Check/Unload/Uncharge unreachable
    (listeners equipment branch item-action gap; inventory
    route live-verified). (b) destroy-item:prompt has no
    Go producer (forget handler registered anyway).
    (c) onSpecialAttackDisabled hub family not started
    (seam nil in production). (d) Drygore Leagues passives
    + Rosewood special NOT STARTED (separate entries).
    (e) Item value semantics: armed-spend/confirm identity
    by slot+id+meta vs TS object identity. (f) NoCache
    orb routes inert (541:4/setup/593 still work).
    (g) ActivatePrayer conflict groups narrower than TS
    (pre-existing; preset unaffected). Content rows
    65 -> 66 of 577 (ToxicBlowpipe; QuickPrayers is core).
    Verified: build/vet/gofmt clean, CGO-free build clean,
    full serialized suite 67 packages, 5,902 top-level +
    1,342 subtests pass, 0 fail (log
    ~/workspace/phase77-tests.log), race clean on game/
    listeners/toxicblowpipe/persist/session/cmd/server.
    Live leg (AgentMcp, scratch port, memory saves):
    charge scales+darts with Check lines, QP select/
    toggle on/off/persist across relogin, unload confirm
    Yes returning darts; equip/fire/venom/special not
    live-run (no level command to meet Ranged 75 —
    unit-covered incl. seeded venom + special heal).
    Not deployed (Tyler VM down).

62. Phase 78 batch 0 (F2P quest seams, `docs/phases/PHASE78_PLAN.md`):
    census of the 24 F2P quests (4 ported, 20 remaining,
    17,655 upstream LOC; Learning the Ropes registers
    inert later, Tutorial Island absent — seam S5) and
    the shared seams, no quest content. S1
    QuestRewardLamps content (quest-lamps:give + antique
    lamp rub on xpreward:open; five lamps, combat-or-
    Prayer restriction on two). S3 hook families
    onPlayerMapSquareChange (World.onPlayerMoved
    crossings, bots included), onItemDropPolicy (drop
    listener emit before the droppable check; handled
    owns the drop, dropToGround=false clears without
    landing; item:discarded + DROP_ITEM now fire) and
    onNpcsInteraction (name-list registration) — hub
    families 79 -> 82 of 108, Api.On* 83 -> 86. S2
    QuestScenes factory in the quest runtime (fade
    overlay 174/script 948, cutscene/minimap varbits,
    private + instance-copy scenes with source-tile
    translation and playable-bounds walk-out, actors/
    locs with opFlags through the object sync, camera,
    hide/restore tabs with login setup, scene/player-
    keyed later, recovery attribute + grave-location
    consumer) on new plumbing (MovementQueue.AddSteps,
    GameObject opFlags, SendGameframeTabSetup export).
    S4 book reader (392 two-page + 680 indexed, busy
    varbit, pagepos, onClose once); Shield/Ides page
    data arrives with their batches, no verbatim import
    here. Residuals: (a) scene pet rules
    (allowSummonPet/barsFollowers) stored, not enforced
    — no engine reader. (b) gravestones:grave-location
    has no Go producer yet; consumer registered.
    (c) Book close-animation reset reads LastAnimation
    vs TS current animation. (d) Scenes unit-proven
    only; Goblin Diplomacy + Imp Catcher (batch 2) are
    the first live consumers. (e) Druidic Ritual leaks
    onto an F2P world (no F2P filtering in register()).
    Content rows 66 -> 67 of 577 (QuestRewardLamps;
    scenes/books/hooks are seams). Verified:
    build/vet/gofmt clean, CGO-free build clean, full
    serialized suite 68 packages, 5,935 top-level +
    1,342 subtests (log
    ~/workspace/phase78-seams-tests.log; two runs — the
    first caught the three plugin-catalog lists needing
    QuestRewardLamps, fixed; the second hit the
    pre-existing timing flake in
    TestDisconnectSavesMovedPosition, green isolated
    and per-package). Not deployed,
    not pushed (parent pushes/archives).

63. Phase 78 batch 1 (seam-clean F2P quests,
    `docs/phases/PHASE78_PLAN.md` batch B1): Sheep Shearer in full
    (varp 179, stages 1→21 by balls delivered, Fred
    transcript variants/conditions, shears hand-out,
    partial + final hand-ins, shearing normal/Zanaris
    sheep with transform + regrow, The Thing escape +
    saw-thing flag, 1 QP + 150 Crafting XP + 60
    coins); Vampyre Slayer in full (varp 178, 1→2→3,
    Morgan/Harlow transform ids, beer/stake hand-overs,
    garlic cupboard search/open/close, Count Draynor
    regeneration without stake+hammer and staking
    completion, 3 QP + 4,825 Attack XP); The Knight's
    Sword in full (varp 122, stages 1→7, Squire/Reldo/
    Thurgo variants, Giant Dwarf met-Thurgo skip, pie
    hand-over sequence + stage-3 tail replay, Sir
    Vyvin cupboard portrait with watch check, blurite
    smithing + hand-in, 1 QP + 12,725 Smithing XP);
    Learning the Ropes registered inert (varp 281
    mirror, started 1 / complete 671, journal +
    objective thresholds + other-rewards correct,
    login/bootstrap resync from the tutorial progress
    attribute) — fail-closed: no Tutorial Island
    content exists (seam S5), nothing produces tutorial
    steps, so it cannot progress or complete in play
    until the tutorial lands and wires its step
    listener. Quest count 5 -> 9 registered, 8
    completable + Druidic Ritual members; F2P 4 -> 8
    of 24 completable. Residuals: (a) no showHitsplat
    seam, so Count Draynor's regeneration heal lands
    without its heal hitsplat. (b) Learning the Ropes
    starter kit/mainland access belong to the absent
    tutorial leave flow. (c) Druidic Ritual still leaks
    onto an F2P world (no F2P filtering in register()).
    Content rows unchanged 67 of 577 (quests live
    inside the Quests entry; no hub list change).
    Verified: build/vet/gofmt clean, CGO-free build
    clean, full serialized suite 68 packages, 5,950
    top-level + 1,342 subtests pass, 0 fail (log
    ~/workspace/phase78-b1-tests.log, counted from the
    log), race clean on internal/content/quests. Not
    deployed, not pushed (parent pushes/archives).

64. Phase 78 batch 2 (scene-runner proof quests,
    `docs/phases/PHASE78_PLAN.md` batch B2): Imp Catcher in full
    (varp 160 with the pending-ritual varpValue,
    Mizgog/Grayzag variants, bead conditions, hand-in
    and spare-amulet swap, the bead ritual on the
    batch-0 QuestScenes factory — private scene, Mizgog
    actor, bead deletion + pending attribute at tick 7,
    reward at 17, completion at 19, logout unlock and
    login restore; 1 QP + 875 Magic XP + Amulet of
    Accuracy); Goblin Diplomacy in full (varbit 2378
    wire 3/4/5/6, generals/Grubfoot variants, start
    line, mid-quest menu built from the transcript
    page, armour hand-ins by talk and item-on-NPC, the
    fitting scene — 3x3-chunk instance copy, generals +
    Grubfoot actors with gameval-resolved looks, curtain
    changing sequence, camera/tabs/scene vars, recovery
    attribute, brown completion a tick after the way
    out — orange dye mixing and mail dyeing, village
    crates; 5 QP + 200 Crafting XP + gold bar). Quest
    count 9 -> 11 registered, 10 completable + Druidic
    Ritual members; F2P 8 -> 10 of 24 completable.
    Consumer gaps the two quests exposed, fixed in
    batch: transcript page record access
    (DialoguePlayback.Record + quests.SetTranscriptRecord,
    the loadTranscripts read) and the cache gameval
    name resolver seam (quests.SetGamevalResolver wired
    from the cache definitions); the quest test harness
    gained task-manager/spawner/object recording. The
    QuestScenes factory itself needed no changes: Imp's
    fade/camera stay hand-rolled as upstream
    (per-direction fade cycles, look-at before
    move-to). Residuals: (a) with no cache the gameval
    resolver is uninstalled and Goblin's fitting throws
    as upstream's gameval() does; with no dialogue data
    the mid-quest menu degrades to the hand-in alone.
    (b) The curtain animation reads the instance
    copy's template locs, so it is map-data dependent
    and unit-unobserved. (c) Druidic Ritual still leaks
    onto an F2P world (no F2P filtering in register()).
    Content rows unchanged 67 of 577 (quests live
    inside the Quests entry; no hub list change).
    Verified: build/vet/gofmt clean, CGO-free build
    clean, full serialized suite 68 packages, 5,961
    top-level + 1,342 subtests pass, 0 fail (log
    ~/workspace/phase78-b2-tests.log,
    counted from the log), race clean on
    internal/content/quests. Not deployed, not pushed
    (parent pushes/archives).


65. Phase 78 batch 3 (medium F2P quests, `docs/phases/PHASE78_PLAN.md`
    batch B3): X Marks the Spot in full (varbit 8063 in
    varp 2111, Veos variants/conditions, four dig spots
    behind the spade gate, clue text 203 + map 267, orb
    hot/cold with varbit 8064/varp 3697/script 6473,
    casket hand-in and scroll-close finish, Veos
    visibility varbits, own 300-XP lamp via
    xpreward:open and the beginner clue box
    settle/pending/claimed machine; 1 QP + 200 coins);
    Prince Ali Rescue in full (varp 273, Hassan/Osman/
    Leela/Ned/Aggie/Joe/Keli/Prince variants, wig dye,
    key print and furnace key, rope and dye sales,
    tie-up and Joe's beers, prison gate 2881 open,
    Osman post-quest Sorceress's Garden menu; 3 QP +
    700 coins + 500 Smithing/Crafting XP, free Al
    Kharid gate passage by the varp flip); The
    Restless Ghost in full (varp 107, Aereck/Urhney/
    ghost variants, amulet hand-out, coffin open/
    search/close with the private ghost, altar skull
    and skeleton, the batch-0 drop-policy destroy
    prompt, skull-in-coffin finish and the hand-rolled
    release scene; 1 QP + 1,125 Prayer XP); Romeo &
    Juliet in full (varp 144, Romeo/Juliet/Lawrence/
    Apothecary/Phillipa/Draul variants, message relay,
    saved berries hand-over, mixing and potion-
    drinking beats, sermon timing, Juliet-house and
    crypt romance scenes, antique lamp via
    quest-lamps:give; 5 QP). Quest count 11 -> 15
    registered, 14 completable + Druidic Ritual
    members; F2P 10 -> 14 of 24 completable.
    Residuals: (a) the separate objects/AlKharidGate
    entry (toll dialogue, viewer swing) is NOT ported
    — only the quest's varp passage flip lands; no Go
    forEachNetworkPlayer seam. (b) the Restless Ghost
    altar skeleton's setCombatXpMultiplier(0.025) has
    no Go seam; it pays full combat XP. (c) Druidic
    Ritual still leaks onto an F2P world (no F2P
    filtering in register()). Content rows unchanged
    67 of 577 (quests live inside the Quests entry; no
    hub list change). Verified: build/vet/gofmt clean,
    CGO-free build clean, full serialized suite 68
    packages, 5,981 top-level + 1,342 subtests pass,
    0 fail (log ~/workspace/phase78-b3-tests.log,
    counted from the log), race clean on
    internal/content/quests. Not deployed, not pushed
    (parent pushes/archives).


66. Phase 78 batch 4 (fortress/manor/ship F2P quests,
    `docs/phases/PHASE78_PLAN.md` batch B4): Black Knights' Fortress
    in full (varp 130, 12-QP gate and shared-Amik
    greeting, dossier hand-out/read/explosion, guard
    and black-knight disguises, fortress passages —
    sturdy/banquet/guarded doors and secret wall
    crossed for two ticks, main doors, listening
    grill — banquet warning and knight alert,
    cabbage-on-hole variants, sabotage templated scene
    with cat/witch/captain step table, camera, fades
    and recovery attribute; 3 QP + 2,500 coins + 2
    antique lamps via quest-lamps:give); Ernest the
    Chicken in full (varp 32 with the transformed
    varpValue, Veronica/Oddenstein variants incl. the
    returning-parts matrix, parts hand-in,
    transformation private-area scene, manor/closet/
    bookcase/secret-room crossings, compost key dig,
    fountain piranhas, basement lever/door puzzle in
    varps 33/668 persisted and login-restored, ladder
    and door-toggle claims; 4 QP + 300 coins + antique
    lamp); Pirate's Treasure in full (varp 71,
    Frank/Wydin/Luthas/customs variants and fare/
    apron/rum conditions, employment and hire, rum
    buying, banana-crate pack/stash/wages and
    stock-room retrieval, chest unlock and pirate
    message, onNpcsInteraction seamen Travel, customs
    search/confiscation and gloves/Charos fares,
    ship-at-sea voyage instance under ship_journey
    with tabs closed/restored, spade dig with
    gardener; 2 QP + 800 Cooking XP + Hector's
    casket). Quest count 15 -> 18 registered, 17
    completable + Druidic Ritual members; F2P 14 ->
    17 of 24 completable. Residuals: (a) no exported
    ObstacleRunner surface, so a fortress passage
    crossing walks one queued step (busy still reads
    the agility.obstacle attribute). (b) the
    per-player LOC_ADD_CHANGE variant sends (Ernest
    lever/door visuals, Pirate's opened chest) and
    the gardener entity hint have no Go content seam;
    varp 33/668 sync resolves the puzzle multilocs
    client-side. (c) Druidic Ritual still leaks onto
    an F2P world (no F2P filtering in register()).
    Content rows unchanged 67 of 577 (quests live
    inside the Quests entry; no hub list change).
    Verified: build/vet/gofmt clean, CGO-free build
    clean, full serialized suite 68 packages, 5,997
    top-level + 1,342 subtests pass, 0 fail (log
    ~/workspace/phase78-b4-tests.log, counted from
    the log), race clean on internal/content/quests.
    Not deployed, not pushed (parent pushes/archives).


67. Phase 78 batch 5 (gang/boss/cove F2P quests,
    `docs/phases/PHASE78_PLAN.md` batch B5): Shield of Arrav in full
    (varp 145/varbit 13716, gang choice with the
    Phoenix/Black Arm tasks, certificate halves +
    item-on-player trade and trade eligibility, book
    via the batch-0 reader with pages transcribed,
    antique lamp; registered last among the
    Varrock-sharing quests); The Ides of Milk in full
    (varp 5412/varbit 20106, Brutus boss
    combat-method provider with charge/stomp specials
    and Demonic Brutus, private bull arena, book
    transcribed, cowbell amulet helper, magic lamp,
    login stage-schema migration); The Corsair Curse
    in full (varp 1677/varbit 6071 with the suspect
    sub-state varbits and wire transforms, Ithoi boss
    provider wrapping five strike/curse spells, hut
    arena, ship/Colin/Gnocci/telescope/fire bespoke
    scenes, Yusuf bank + dock access flips). Quest
    count 18 -> 21 registered, 20 completable +
    Druidic Ritual members; F2P 17 -> 20 of 24
    completable. Residuals: (a) the per-player
    LOC_ADD_CHANGE sends (Shield cupboard, Ides arena
    gates, Corsair scene driftwood registers in the
    private area) have no Go content seam. (b) no
    Ironman mode, combat-XP-multiplier NPC seam,
    RegionManager clipping seam, NPC exact-move glide,
    custom TeleportType, or player NPC-transformation
    state (Corsair Colin/Gnocci scenes play
    untransformed). (c) Druidic Ritual still leaks
    onto an F2P world (no F2P filtering in
    register()). Content rows unchanged 67 of 577
    (quests live inside the Quests entry; no hub list
    change). Verified: build/vet/gofmt clean,
    CGO-free build clean, full serialized suite 68
    packages, 6,007 top-level + 1,342 subtests pass,
    0 fail (log ~/workspace/phase78-b5-tests.log,
    counted from the log), race clean on
    internal/content/quests. Not deployed, not
    pushed (parent pushes/archives).

68. Phase 78 batch 6a (Demon Slayer,
    `docs/phases/PHASE78_PLAN.md` batch B6a): Demon Slayer in full
    (varp 222/varbit 2561, Aris's reading + the Wally
    vision scene on a PrivateArea with ForceMovement,
    camera work and songs 196/195, the shuffled
    incantation varbits 2562-2566, Prysin's three
    keys — Rovin's key, Traiborn's 25-bone ritual
    with the wardrobe scene and lost-key recount, the
    palace-kitchen drain washed down with a vessel of
    water to the sewer key placed on login/map-square
    — the Silverlight case scene, buy-back/restore,
    and the stone-circle summoning: owner-only
    Denath + dark wizards, table explosion, Delrith
    weakened at 0 hitpoints via before-death, the
    Banish incantation prompt with wrong-word restore
    and 100-tick escape, Silverlight-equipped attack
    gate, 3 quest points, jingle 152; registered
    before Shield of Arrav, which stays last among
    the Varrock-sharing quests). Quest count 21 ->
    22 registered, 21 completable + Druidic Ritual
    members; F2P 20 -> 21 of 24 completable.
    Residuals: (a) no player NPC-transformation state,
    so the vision plays untransformed (Wally's model
    id is carried on the scene and dropped). (b) the
    session exposes no sendSong/noteSongSent or
    area-track restore to content: songs go out as
    PlaySong packets + the audio:play-song event and
    restoring the area song after a scene is a no-op.
    (c) no ground-item query seam reaches content, so
    the sewer key's placement is tracked locally and
    expires after the 300-tick despawn delay instead
    of querying the ground-item manager. Content rows
    unchanged 67 of 577 (quests live inside the Quests
    entry; no hub list change). Verified:
    build/vet/gofmt clean, CGO-free build clean, full
    serialized suite 68 packages, 6,011 top-level +
    1,342 subtests pass, 0 fail (log
    ~/workspace/phase78-b6a-tests.log, counted from
    the log), race clean on internal/content/quests.
    Not deployed, not pushed (parent pushes/archives).

69. Phase 78 batch 6b (Misthalin Mystery,
    `docs/phases/PHASE78_PLAN.md` batch B6b): Misthalin Mystery in
    full (varp 1535/varbit 3468, 25 stages 5-135,
    Abigale/Hewey briefing, rowboat crossings with
    fades, the owner-only manor PrivateArea with its
    island actors and seven murder/showdown scenes —
    Sid, Tayten, Lacey, Mandy, intro, reveal, rescue —
    camera work, transcript pauses/resumes and the
    captured actor choreography, the barrel/bucket/
    manor-key entry, coloured-key doors claimed
    through door:toggle with captured open visuals,
    the three notes on the group-70 reader, the
    painting slash, the four candle varbits 4039-4042
    persisted as a mask, the fuse and wall explosion,
    the damaged-wall climb, the piano interface 554
    (DEAD) and gem panel 555
    (Sapphire-Diamond-Zenyte-Emerald-Onyx-Ruby) with
    their progress varbits and gem models, the
    mirror-push knife-reflection fight, the Abigale
    knife fight, the godsword table prop with pickup/
    take/telegrab protection, Mandy's post-quest
    spawn, login stage-varbit/candle restore with
    transient-stage resets, 1 quest point, 600
    Crafting XP and the three uncut gems, jingle 153;
    registered before Shield of Arrav, which stays
    last among the Varrock-sharing quests). Quest
    count 22 -> 23 registered, 22 completable +
    Druidic Ritual members; F2P 21 -> 22 of 24
    completable. Residuals: (a) ObstacleRunner has no
    exported Go surface, so door crossings, the
    knife/tinderbox take and the wall climb walk or
    glide one queued step instead of a runner run
    (busy check reads the runner's attribute).
    (b) the ground-item registerLocation seam does
    not reach content, so the godsword prop and the
    killer's knife ride DropGroundItem with local
    tracking: the prop cannot be deregistered when
    Mandy takes it and stays visible but un-takeable,
    and a relog re-places it. (c) no
    sendInterfaceRawModel on the session, so gem
    models go out as widget-set-model packets.
    Content rows unchanged 67 of 577 (quests live
    inside the Quests entry; no hub list change).
    Verified: build/vet/gofmt clean, CGO-free build
    clean, full serialized suite 68 packages, 6,015
    top-level + 1,342 subtests pass, 0 fail (log
    ~/workspace/phase78-b6b-tests.log, counted from
    the log), race clean on internal/content/quests.
    Not deployed, not pushed (parent pushes/archives).

70. Phase 78 batch 6c (Dragon Slayer I,
    `docs/phases/PHASE78_PLAN.md` batch B6c): Dragon Slayer I in
    full (varp 176 with the wire-stage map, stages
    1/2/3/4/5/7/8/9/10, the 32-quest-point
    Guildmaster start with pending-start hook and
    instruction-bit clues, Oziach, Duke Horacio's
    anti-dragon shield hand-over deferring to The
    Ides of Milk's stage-10 permit, the three map
    pieces — Melzar's Maze area (music 365, all
    floors + basement) with coloured-key doors,
    one-way exit doors, the basement ladder claim
    and Melzar the Mad's combat-method provider
    (LostCity attack tables, wrapped Fire Strike/
    Curse/Weaken capped at max hit 5 with
    projectile-timed hits, kick, cabbage cast,
    overhead shouts), Thalzar's piece behind the
    Oracle's four-offering magic door with the lid-
    inscription chest, Lozar's piece from Wormbrain
    by 10,000 coins or his withheld drop — map
    study boxes and piece combining, Klarense's
    ship purchase and the three plank/nails/hammer
    repairs with ship varbits, Ned's map hand-in
    deferring to Prince Ali Rescue's wig request,
    the voyage scene (5x5 templated instance over
    2056,5504, journey 299/route 544/clouds 543/
    Elvarg 545/fly 546 interfaces, Ned/Jenkins
    actors, camera work, fireballs and fires, the
    crash landing on Crandor), Crandor (the Elvarg
    intro scene over 2816,9600 with footsteps and
    camera translate, the low wall with elvarg:enter/
    leave emits, the climbing rope with the diary
    crandor-visited emit, the secret Karamja wall
    and its map-square-change/login unlock), the
    Elvarg kill head-cut scene, completion at
    Oziach, 2 quest points, 18,650 Strength and
    18,650 Defence XP, Elvarg's head taken carried
    or banked, jingle 152; registered before Shield
    of Arrav, which stays last among the
    Varrock-sharing quests). Registering the quest
    flips the rune/dragon platebody equip gate (and
    the other dragon_slayer_i readers) from
    fail-closed to the player's real stage. Quest
    count 23 -> 24 registered, 23 completable +
    Druidic Ritual members; F2P 22 -> 23 of 24
    completable (Below Ice Mountain remains, plus
    Learning the Ropes inert). Residuals: (a) the
    ground-item registerLocation seam does not reach
    content, so Elvarg's head and Melzar's cabbage
    ride DropGroundItem and the cabbage's public
    100-tick despawn is the hook's default.
    (b) no RegionManager blocked-tile seam reaches
    content, so the cabbage tile is picked by a
    wall-blind walk inside the maze basement bounds.
    (c) no exported sendSong on the session, so
    scene songs go out as the play-song packet with
    the audio:play-song event. (d) MapObjects.get
    has no content form, so chest swaps check the
    object manager's ObjectsAt. Content rows
    unchanged 67 of 577 (quests live inside the
    Quests entry; the hub plugin description now
    names Dragon Slayer I). Verified: build/vet/
    gofmt clean, CGO-free build clean, full
    serialized suite 68 packages, 6,018 top-level +
    1,342 subtests pass, 0 fail (log
    ~/workspace/phase78-b6c-tests.log, counted from
    the log), race clean on internal/content/quests.
    Not deployed, not pushed (parent pushes/archives).


71. Phase 78 batch 6d (final; Below Ice Mountain,
    `docs/phases/PHASE78_PLAN.md` batch B6d): Below Ice Mountain
    in full (varp 2951 / main varbit 12063, stages
    1/2/3/4/5, 16-quest-point Willow start, the
    three recruitments — Checkal via Atlas's
    training montage (18x13 templated instance,
    246 transcribed workout cues + 11 palette
    templates, flex emote unlock) and the flex
    emote, Marley via the Cook's steak-sandwich
    recipe (knife-on-bread CreationMenu, knife-on-
    cooked-meat sandwich), Burntof via alcohol and
    the rock-paper-scissors scene — the entrance
    cutscene (fuse/explosion, Marley tripwire,
    inside-ruins crew scene), the guardian arena
    (13x13 templated instance, Ancient Guardian
    fight or four structural pillars at Mining 10,
    10 damage + 10 Mining XP each), Willow's bag,
    the big doors and Ramarno's arrival,
    completion, 1 quest point, 1,200 Mining XP,
    2,000 coins, steak-sandwich scroll, jingle
    152, and the Camdozaal access flip (ruins
    entrance to 2952,5762, exit back to 2996,3494)
    with Ramarno's post-quest dialogue; scenes/
    templates JSON transcribed into Go tables with
    SHA-256 hash notes, no verbatim import;
    registered before Shield of Arrav, which stays
    last among the Varrock-sharing quests). This
    closes Phase 78: F2P 24 of 24 registered, 23 of
    24 completable (Learning the Ropes inert until
    Tutorial Island lands); quests 24 -> 25
    registered including Druidic Ritual members,
    of 193 upstream. Residuals: (a) no player NPC-
    transformation state, so the entrance cutscene's
    Marley stretch plays untransformed. (b) scripted
    actor walks ride AddSteps (no addFirstStep form).
    (c) no exported sendSong, so scene songs go out
    as the play-song packet with the audio:play-song
    event. (d) the arena playable-room contains()
    restriction has no Area hook form; template
    holes stay blocked via the instance clip grid.
    (e) no NPC flag store, so the guardian lacks
    combat:no-regen and regenerates normally.
    (f) training Atlas lines ride the transcript-
    record seam; without a record they drop while
    the montage still plays and completes. (g) the
    pillar-mining 8-tick delay keeps upstream's
    unverified-capture note. Content rows unchanged
    67 of 577 (quests live inside the Quests entry;
    the hub plugin description now names Below Ice
    Mountain). Verified: build/vet/gofmt clean,
    CGO-free build clean, full serialized suite 68
    packages, 6,022 top-level + 1,342 subtests
    pass, 0 fail (log ~/workspace/phase78-b6d-
    tests.log, counted from the log), race clean on
    internal/content/quests. Live leg: scratch
    server (AGENT_MCP=1, memory saves, scratch
    ports, killed after) completed Cook's Assistant
    end-to-end via MCP tools (login, travel, Cook
    dialogue start, hand-in, completion and
    post-quest variant; ingredients via ::item
    because ground-item spawns load 0 definitions).
    Not deployed, not pushed (parent pushes/
    archives).

72. Phase 79 (CharterShips, `docs/phases/PHASE79_PLAN.md`): the
    CharterShips plugin in full — Trader Stan/crew
    Charter opens sailing_menu + chartering_menu_side
    (op1 flags both lists, busy varbit), destinations/
    decks/zones from cache chartering_destinations,
    availability = client script 9104 (quest varp/
    varbit gates, notFrom exclusions, Tempestus/
    Barracuda HQ never, Crandor crew refusal during
    Dragon Slayer I), 404 directed Wiki fares
    transcribed into Go (charter-ships.json 15,552 B
    SHA-256 46a2026b...98fa, not imported verbatim),
    ring of charos(a)/Cabin Fever halving (Mos
    Le'Harmless already included), fare + availability
    re-checked at confirm with same-tick-answer guard,
    skip-confirmation attribute + All Settings row
    294, voyage pay/jingle 171/fade/minimap tick1/
    deck land tick3/fade-in tick4/overlay close tick6,
    DestinationAllowed before fare, interrupted by
    other teleports/logout/death, rum/bedsheet cargo
    refusal via transcript conditions, Talk-to map
    step, Charter-to previous destination (crew
    question at that port), Trade opens Trading Post
    shop 1354 for every variant, persisted previous
    destination + skip-confirmation with login
    restore. Regular ferry routes are transcript
    content, not this plugin — excluded. Deviations:
    fade postScripts mount-then-script (same wire
    order); no cache -> destinations empty, inert.
    Content rows 67 -> 68 of 577. Verified:
    build/vet/gofmt clean, CGO-free build clean, full
    serialized suite 69 packages, 6,033 top-level +
    1,342 subtests pass, 0 fail (log
    ~/workspace/phase79-tests.log, counted from the
    log), race clean on charterships + cmd/server,
    real-cache destinations test (rev-242 seed cache:
    rows/names/deck plane 1/Port Sarim zone/interface
    + component + varbit resolution). Live leg:
    scratch server (AGENT_MCP=1, memory saves, port
    47179, killed after) booted with CharterShips
    active (65 plugins), jav_config answered; sample
    route covered by unit tests, not MCP-driven. Not
    deployed (VM down), not pushed (parent pushes/
    archives).
73. Phase 80 (WarriorsGuild, `docs/phases/PHASE80_PLAN.md`): the
    Warriors' Guild plugin in full (Common/Tokens/
    Entrance/Animator/Dummies/Catapult/ShotPut/Kegs/
    Cyclopes/Chatter transcribed into
    internal/content/warriorsguild, no verbatim
    import) — entry gate base Attack+Strength >=130
    or 99 in either with Ghommal refusal; token
    ledger attribute with minigame:points emit then
    Combat Achievements multiplier (Easy claimed+
    threshold x2, +Medium x3; CA unported so x1
    fail-closed in production), Claim-Tokens staff
    dialogues + transcript conditions/actions/line
    blank-filling; animated armour bronze..rune
    (preset/untradeable/unbankable pieces never
    consumed, plain copies preferred, one at a
    time, 500-tick lifetime, Shanomi lost-set
    keeping with dying-killer certainty, hand-back,
    owner-only token drops); dummy room global
    rounds (7 dummies, right style/type 15 Attack
    XP + 2 tokens, wrong stuns, scroll interfaces
    412/410); catapult 8-tick cycle, 4 shots/
    stances on interface 411, defensive-shield tab
    swap + equip gates + Gamfred claim; shot put
    heavy doors (50 Strength), two lanes, style
    prompt, power/distance formula, fumble, ground
    shot guild-property refusal, ashes grind +
    dusted hands; keg balancing (varbit hides,
    double-click counts once, helmet-in-window
    safe, fall XP + keg ledger, Jimmy scribble
    transfer); Cyclopes top + basement (100 tokens
    carried, 10 on entry + 10/minute, grace minute,
    teleported-in drain, persisted room clock/tier/
    grace resumed on relog, corrupt/no-state login
    shown out, basement unlock by showing rune+
    defender, owned-tier scan incl. bank, top drop
    min(owned+1,6) at 1/50 fixed at entry, dragon
    defender 1/100 basement, table defenders
    stripped before the roll, ranged/magic zeroed
    via onCombatHitDamage); Shanomi/Kamfreena
    chatter; guild shops 1370 armoury/1371 food/
    1372 potion already bound in shops.json via
    Shopkeepers (test pins rows/bindings, no new
    wiring). Deviations/residuals: Ghommal/
    Harrallak/Sloane accept both dialogue-index ids
    (13613/13615/13616) and spawn ids (13646/
    13648/13649) — upstream mismatch; Attack-cape
    free cyclopes entry inert (SkillCapes
    unported, skillcape:has-perk emit fires); keg
    balance render animations absent (no Go
    render-animation state, barrel head item
    shows); per-player door-leaf hide/restore and
    entity-hint sends absent (cross-door glide
    runs, leaf visible during glide); shot-put XP
    integer-truncated (Go XP is int); NPC-near via
    LocalNPCs, global-room viewers via the
    player-process registry. Content rows 68 -> 69
    of 577. Verified: build/vet/gofmt clean,
    CGO-free build clean, full serialized suite 70
    packages, 6,052 top-level + 1,342 subtests
    pass, 0 fail (log ~/workspace/phase80-tests.log,
    counted from the log), race clean on
    warriorsguild + cmd/server. Live leg: scratch
    server (AGENT_MCP=1, memory saves, ports
    47180/49780, killed after) — unqualified door
    refusal dialogue exact and player stayed
    outside; rune set animated (pieces consumed,
    statement, step north, Animated Rune Armour
    2456 spawned, second animate refused, Shanomi
    chatter line observed); Cyclopes top entry
    200 -> 190 tokens with Kamfreena welcome
    dialogue, cyclops combat inside, exit back
    through the door. Qualified entry not
    MCP-driven (no level command exists); covered
    by unit tests. Not deployed (VM down), not
    pushed (parent pushes/archives).

74. Phase 81 (Monkey Madness I + Grand Tree + Tree
    Gnome Village, `docs/phases/PHASE81_PLAN.md`): all three quests
    completable end to end (unit-tested start/
    progress/complete/reward + boss/access legs),
    transcribed into Go tables, no verbatim import.
    Tree Gnome Village (varp 111, stages 1-9, 2 QP,
    11,450 Attack XP, gnome amulet 589): Bolren/
    Montai logs, tracker mask + random ballista
    coordinate (varbits 598-602), ballista launch,
    chest orbs, Elkoy maze guide, stronghold door
    guard, owner-only Khazard warlord, amulet
    reclaim. The Grand Tree (varp 150, stages
    10-160, 5 QP, 18,400 Attack / 7,900 Agility /
    2,150 Magic XP, Daconia rock): bark sample,
    Hazelmere scroll, foundations, Glough/Charlie,
    journal, arrest/prison/Errdo glider escape,
    Femi, shipyard password KaLuMin, foreman lumber
    order, invasion plans, twig pillars, trapdoor
    black-demon scene (owner-only, login resume),
    roots; Grand Tree front doors (open/swap/sound
    62/shut after 5 ticks). Monkey Madness I (varp
    365, saved stages 1-10, completion 9, training
    10, 3 QP, 10,000 coins total + 3 diamonds,
    dragon scimitar + full Ape Atoll access):
    prereq refusal (Grand Tree + Tree Gnome Village),
    seal/shipyard/Caranock/Daero, hangar travel,
    reinitialisation sliding puzzle (interface 306),
    Glough 200k alternative, Waydar/Lumdo travel,
    mm_gnomes varbits 121-127, jail catches +
    pick-lock, crates/banana/denture/temple climbs,
    amulet work, monkey child + talisman, Zooknock
    greegree exchanges (reserve/commit, legacy
    credits, noted refusal), Kruk/elder guards,
    Ardougne Zoo capture, monkey delivery, sigil,
    Jungle Demon arena (owner-only, death flag),
    Daero training both splits + withheld XP.
    Support content: Greegrees (9 forms, zones Ape
    Atoll/dungeons/Ardougne Zoo, persisted form,
    wrench-off, zombie walk-only) on the new player
    NPC-transformation seam (appearance rebuild);
    GnomeGliders (7 destinations, Grand Tree gate,
    map 138, Feldip/Ape Atoll locked behind
    unported One Small Favour/Monkey Madness II,
    fail-closed); SpiritTrees (14 trees, Tree Gnome
    Village network + Grand Tree stronghold gate,
    Farming grown + Construction house trees);
    quest equipment gate (registered rows only:
    Dragon Slayer bodies, dragon scimitar 4587/
    20000; unregistered quests fail open per TS).
    Content rows 69 -> 73 of 577 (Greegrees,
    GnomeGliders, SpiritTrees, GrandTree doors);
    quests 25 -> 28 of 193. Gaps/deviations:
    transformed NPC stand/walk/run sequences not in
    SyncAnimations and worn-inventory 94 send absent;
    greegree manual unequip/refresh (no full equip
    listener); prison/shipyard/tree-door walks step
    via movement queue where TS glides; warlord
    home-tile walkability approximated; full-inventory
    orb/amulet/twig drops via ground-item hook without
    telegrab nuances; demon/Jungle Demon scenes
    simplified (no full cutscene cameras); monkey
    NPCs not made aggressive, no guard patrol,
    Monkey's Aunt catch + item-on-child not simulated,
    child waits 30s timer, fixed-tile teleports,
    squad does not fight, zoo-monkey teleport loss
    not enforced; puzzle scramble not recorded live
    and piece IDs resolve via gameval seam (blank if
    cache gamevals unavailable); quest climb claim
    scopes to object+tile (no clicked-option
    direction); SpiritTrees Talk-to greeting+menu
    without full chathead dialogue. Verified:
    build/vet/gofmt clean, CGO-free build clean,
    full serialized suite 74
    packages, 6,059 top-level + 1,342 subtests
    pass, 0 fail (log
    ~/workspace/phase81-tests.log, counted from the
    log: top-level and subtests separately), race
    clean on quests/greegrees/gnomegliders/
    spirittrees/grandtreedoors/game/session. Live
    leg: scratch server (AGENT_MCP=1, memory saves,
    ports 47181/49781, killed after) booted with 70
    plugins active incl. GnomeGliders/GrandTree/
    Greegrees/SpiritTrees, login + observe OK;
    quest routes covered by unit tests, not
    MCP-driven (no admin/teleport command for a
    fresh account). Not deployed (VM down), not
    pushed (parent pushes/archives).
75. Phase 82 (Lost City, `docs/phases/PHASE82_PLAN.md`): quest
    completable end to end (varp 147, stages 1-6,
    3 QP, 1,500 Woodcutting + 1,500 Crafting XP):
    adventurer variants + low-skill warning
    condition, start hook, leprechaun-tree Shamus
    spawn (owner-only), dramen-tree spirit spawn/
    death, branch via woodcutting:chop, knife staff
    craft, shed-door step + custom Zanaris teleport
    (anim 3265/3266, graphic 569, sound 1098) with
    completion on arrival, cave-monk descent +
    ladder 2408 claim, dragon longsword/dagger
    equip-gate rows. Entrana lands as its own entry:
    ferry monks search (allowed/forbidden/supply
    lists transcribed, wearPos + bonus checks,
    noted exempt, jar/supply/saradomin reasons),
    board/return, entrana:check-items answerer.
    Content 73 -> 74 of 577; quests 28 -> 29 of 193.
    Gaps: storage:contents has no Go answerer, so
    looting bag/tackle box refuse uninspectable
    (TS absent-owner behavior); cosmic-rune access
    is the Zanaris altar reachability, no extra
    gate in TS. Verified: build/vet/gofmt clean,
    CGO-free build clean, full serialized suite 75
    packages, 6,064 top-level + 1,342 subtests
    pass, 0 fail (log ~/workspace/phase82-tests.log;
    first run caught two stale registry-count
    assertions, fixed and re-run in full), race
    clean on quests/entrana/game. Live leg:
    scratch server (AGENT_MCP=1, memory saves, ports
    47182/49782, killed after) booted 71 plugins
    active incl. Entrana, MCP login OK; quest route
    unit-covered. Not deployed (VM down), not
    pushed (parent pushes/archives).

76. Phase 83 batch 1 (Desert Treasure chain plan +
    Priest in Peril, Waterfall Quest, The Dig Site,
    `docs/phases/PHASE83_PLAN.md`): all three quests completable
    end to end (unit-tested start/progress/complete/
    reward + access legs), transcribed into Go
    tables, no verbatim import. Priest in Peril
    (varp 302, saved stages 10-60, wire 1-61, 1 QP,
    1,406 Prayer XP, Wolfbane 2952, Morytania
    access): King Roald/Drezel/guardian variants
    (Shield of Arrav hand-in yield), door knock +
    Mysterious Voice, trapdoors, mausoleum gate +
    golden key, cell gate, coffin seal with blessed
    water, well murky water, seven monuments +
    souvenirs, holy barrier, 50-essence hand-in with
    banked credit and overpay cap, blessing +
    Wolfbane reclaim, guardian-room area gate, and
    temple-monk spell combat (weaken/confuse/curse/
    fire bolt at captured shares, stat drains).
    Waterfall Quest (varp 65, stages 1-10, 1 QP,
    13,750 Attack + 13,750 Strength XP, 2 diamonds/
    2 gold bars/40 mithril seeds, Waterfall Dungeon
    access): Almera/Hudon/Hadley/Gerald/Golrie
    variants + chat varbits, Baxtorian book, raft/
    swim/barrel/tree flood routes, rope-on-rock
    crossing with owner-only scenery, Golrie crate/
    gate, tombstone pebble + restricted-items check,
    amulet/urn, waterfall door, Baxtorian crate/
    door, 18 pillar runes, statue raise, urn on
    chalice completion. The Dig Site (varp 131,
    stages 1-9, 2 QP, 15,300 Mining + 2,000
    Herblore XP, ancient talisman 681): 25
    Thieving/10 Herblore/10 Agility start gate,
    letter stamp/deliver loop + re-issue, three
    student certificates, researcher/Terry/curator/
    guide/workmen/Doug variants, Terry compound ->
    talisman, tea panning permission (varbit 2544),
    tray mud reward table, teddy bush. Content
    unchanged 74 of 577; quests 29 -> 32 of 193.
    Gaps: no walk-route seam, so an ordinary walk
    click does not cancel the rope crossing (object/
    item/NPC/logout/death cancels do); tombstone
    restricted-items check needs real item
    definitions (fake test defs cannot trigger it);
    Dig Site exams are sign-the-certificate and the
    digging/winch minigames are not simulated
    (upstream gaps carried); monk cast shares are
    captured approximations; panning point claims
    by definition name (loc id not in upstream
    quest file). Verified: build/vet/gofmt clean,
    CGO-free build clean, full serialized suite 75
    packages, 6,070 top-level + 1,342 subtests
    pass, 0 fail (log
    ~/workspace/phase83-batch1-tests.log; first run
    caught three stale registry-order/count
    assertions, fixed and re-run in full), race
    clean on quests. No live leg (VM down; quest
    routes unit-covered). Not deployed (VM down),
    not pushed (parent pushes/archives).

77. Phase 83 batch 2 (Temple of Ikov, Death Plateau,
    Troll Stronghold, `docs/phases/PHASE83_PLAN.md` order): all
    three quests completable end to end (unit-tested
    start/progress/complete/reward + access/boss
    legs), tables transcribed into Go, no verbatim
    import. Temple of Ikov (varp 26, stages
    10/50/60/70/80, 1 QP, 10,500 Ranged + 8,000
    Fletching XP, boots of lightness): 42 Thieving /
    40 Ranged start gate, private owner-only Lucien
    spawns (inn from login, house once started,
    reaped on completion/logout), guardians/Lucien
    side choice, Winelda limpwurt roots, Fire
    Warrior door spawn (ranged + ice arrows only),
    push-wall, ice chest, knockback, staff endings.
    Death Plateau (varp 314, stages 10-80, 1 QP,
    3,000 Attack XP, steel claws, climbing-boots
    equip gate incl. ornament copy): Denulth/Eohric/
    Harold/Saba/Tenzing/Dunstan variants with
    Troll-Stronghold arbitration yield, Harold dice
    gamble (entered-amount, death_dice interface,
    bank/IOU, draw refund), stone-ball puzzle with
    owner-only ground balls (new ground-item manager
    seam), spiked boots, map/certificate exchanges,
    scout area, equipment/Harold doors, stairs,
    post-quest 12 gp climbing boots. Troll
    Stronghold (varp 317, stages 10/20/30/40/45/50,
    wire 40 at 45, 1 QP, 2,000 Agility XP, law
    talisman): Death Plateau + 15 Agility start
    gate, Denulth/Tenzing/Dunstan variants, Dad
    arena challenge (missing option text patched),
    surrender instead of death, refight refused
    (attack option, cast, combat permission),
    "Prepare to die!" execution + spectators,
    Troll general prison-key drop context, Twig/
    Berry pickpocket (transcribed 30-81 success
    table, branch-selected transcript, wake-on-
    failure-line) or kill for cell keys, cell doors
    swing/relock, prison/secret doors, cave and
    stronghold entrances, prisoner cell talk,
    1,000-coin law talisman reclaim. Content
    unchanged 74 of 577; quests 32 -> 35 of 193.
    Gaps: upstream shortcuts carried (Transcendent
    archer detour unwired, gamble draw refund);
    pickpocket failure line matched by step
    id/text/presentation (Go steps are values, no
    object identity); cell-door swing is global,
    not per-player (upstream). Verified:
    build/vet/gofmt clean, CGO-free build clean,
    full suite 75 packages, 6,079 top-level +
    1,342 subtests pass (log
    ~/workspace/phase83-batch2-tests.log; one
    timing flake TestEngineTicksAtRate under
    parallel load, passes 3/3 alone), race clean
    on quests. No live leg (VM down; quest routes
    unit-covered). Not deployed (VM down), not
    pushed (parent pushes/archives).

78. Phase 83 batch 3, final (The Tourist Trap, Desert
    Treasure I, `docs/phases/PHASE83_PLAN.md` order): both quests
    completable end to end (unit-tested start/progress/
    complete/reward + boss/access/spellbook legs),
    tables transcribed into Go, no verbatim import.
    The Tourist Trap (varp 197, stages 1-30, 2 QP,
    final two-of-four 4,650 XP choice Agility/
    Fletching/Smithing/Thieving): transform-parent
    varbits 2803/2805/2807/2808/2809 driven from the
    stage (escaping slave, Ana, Irena, winch barrel,
    camp cart), captain metal-key drop context + guard
    key, camp gate search, desert->slave clothes trade,
    mine door/deep mine, Al Shabim Bedabin key, Siad
    bookcase/distraction/chest plans, experimental
    anvil dart-tip smithing + feather fletching (OSRS
    success rolls, failure spends), Tenti pineapple
    guard distraction, Ana barrel route (mine cart,
    winch bucket/winch, camp cart), driver riot or
    100-coin bribe on the accepting line, escape to
    Shantay Pass, legacy stage migration. Desert
    Treasure I (varp 440/varbit 358, stages 1-15, 3 QP,
    20,000 Magic XP + ancient staff): six chain prereqs
    + 50 Magic/50 Firemaking/53 Thieving/10 Slayer
    start gate, Terry Balando yield vs The Dig Site
    (both ways), etchings/translation, bartender brew,
    Eblis mirror materials, bandit secure chest +
    Rasolo ring trade + shadow ladder, four diamond
    bosses (Fareed smoke well/torches/warm key/gate,
    Kamil ice gate/ledge spiked boots/smash-ice
    parents/5-troll thaw, Damis before-death split,
    Dessous pot/garlic/spice tomb), diamond recovery
    ground items + zone reclaims, obelisk placement
    mask + column varbits 387-390, ancient pyramid
    entrance passage (route + owner leaf + ignore-
    clipping walk), ladders/door claims, Azzanadra
    completion. Ancient Magicks access wired as TS:
    completion answers the SpellbookLocks quest gate
    (Lunar Spellbook Swap lock already read it), the
    Ancient Altar Venerate and Jaldraocht pyramid altar
    (6552) toggles landed with the lock refusal +
    prayer drain + desert diary task, and the ancient
    staff equip-gate row (quest-equipment.json)
    transcribed. Content unchanged 74 of 577; quests
    35 -> 37 of 193, closing the Desert Treasure chain
    (8 quests). Gaps: upstream cold/smoke drain, torch
    timer and pyramid traps unmodelled; no
    MapObjects.clear seam (ice-cave scenery
    deregistered, clipping may linger), no walk-route
    cancel (pyramid passage task self-cancels on
    deviation), no blocked-tile read for Damis' split
    spot (first spot); Occult/Lunar/Dark altars stay
    out. Verified: build/vet/gofmt clean, CGO-free
    build clean, full serialized suite 75 packages,
    6,084 top-level + 1,342 subtests pass, 0 fail (log
    ~/workspace/phase83-batch3-tests.log), race clean
    on quests. Live leg: scratch server (AGENT_MCP=1,
    ports 47183/49783, killed after) login, tele to
    Shantay Pass, Irena transform parent 6233 resolved,
    Talk-to dialogue, Tourist Trap started (varp 197
    0 -> 1), logout, no panics. Not deployed (VM
    down), not pushed (parent pushes/archives).

79. Phase 84 (Dwarf Cannon quest + dwarf multicannon,
    `docs/phases/PHASE84_PLAN.md`): quest completable end to end
    (varp 0, stages 1-11, 1 QP, 750 Crafting XP, ammo
    mould kept): Lawgof railings (6, mask+count attrs,
    varbits 2240-2245, 50% repair, failure damage),
    watchtower remains, crate/Lollk rescue, toolkit
    hand-out/replacement/return, cannon repair
    interface 409 (tool/part varbits 2235-2239, model
    sends, gear last), Nulodion notes+mould and lost
    replacements, mud-pile climb, native-varp mapping
    (2->1, 5->6, 6->7); completion flips the already-
    ported cannonball smithing gate. Cannon
    (internal/content/dwarfcannon, members): captured
    setup sequence (busy varbit, parts at 2/2/3/3
    ticks, run-off, auto-load, vars incl. world 45),
    one cannon per owner, plain+ornament kinds,
    granite-first loading, Fire/Empty/Load X (+
    Settings 450), turning N..NW with zone polygons
    (Wiki 49-tile diagram pinned), targeting (immune
    names, sea creatures via sailing query, singles
    foe, projectile ray), accuracy (ranged/powered-
    staff/melee vs Ranged heavy), max hit 30/35,
    2 Ranged XP/damage no HP XP, low/out-of-ammo
    notifications + red line, decay break 2500/lose
    3500, repair, atomic pick-up/empty (stack
    headroom), logout stall + login reattach/world-
    hop loss, Nulodion 750k sale + reclaim with
    recovered ammo, ornament kit/dismantle, 72
    restrictions transcribed into Go tables (no
    verbatim import; Tower of Magic quest gate),
    ::cannondecay. Content 74 -> 75 of 577; quests
    37 -> 38 of 193. Gaps: railing repair revalidates
    at completion instead of upstream's player-keyed
    walk/fight cancel; powered staves read melee
    until PoweredStaff lands (interface check in
    place); Combat Achievements unported so capacity
    is 30 in production (tier logic + tests in);
    notification popup emits notification:show (no
    Go answerer yet, red line works); dynamic NPC
    projectile blockers unported in the shared ray;
    ornament anims + railing chance/animation
    unverified upstream, transcribed as-is.
    Verified: build/vet/gofmt clean, CGO-free build
    clean, full serialized suite 6,096 top-level +
    1,342 subtests pass, 0 fail (log
    ~/workspace/phase84-tests.log), race clean on
    dwarfcannon+quests. Live leg: scratch server
    (AGENT_MCP=1, ports 47184/49784, memory saves,
    killed after, spawn file reverted) login, tele
    3260,3260, parts+balls, Set-up (four part
    messages, load 30, varps stage 4/balls 30,
    run-off to 3259,3258), Fire (flag 1<<20, balls
    30->27, cow kills/drops), Pick-up (message, vars
    cleared), logout, no panics. Not deployed (VM
    down), not pushed (parent pushes/archives).

80. Phase 85 (twelve quests in three batches,
    `docs/phases/PHASE85_PLAN.md`): batch 1 Jungle Potion, Monk's
    Friend, Elemental Workshop I, Gertrude's Cat,
    Fishing Contest (quests 38 -> 43); batch 2 Alfred
    Grimhand's Barcrawl, Horror from the Deep, Enter
    the Abyss, Merlin's Crystal (43 -> 47); batch 3
    Nature Spirit, Plague City, Biohazard (47 -> 50
    of 193, 49 completable + Learning the Ropes
    inert), 19 QP across the phase (batch 3: Nature
    Spirit 2, Plague City 1, Biohazard 3). All
    transcribed into internal/content/quests, no
    verbatim imports; content unchanged 75 of 577
    (every pick a quest entry inside the existing
    Quests plugin, no new content plugin). Nature
    Spirit (varp 307): Restless Ghost + Priest in
    Peril gate, swamp gate, mirror/journal/spell,
    bloom spell + blessed sickle, stones ritual,
    grotto, druid pouch fill/reveal, invisible-ghast
    loop (rot/damage, Morytania diary + legs 4),
    three revealed kills, altar of nature. Plague
    City (varp 165): berries -> gas mask, water x4 ->
    dig -> rope -> grill instance scene -> pipe,
    picture/book/Rehnisons/Milli, clerk/Bravek cure
    (chocolate + snape mixing, bottomless-milk seam)
    -> warrant -> Elena freed, scroll read -> ashes,
    gas mask kept on in West Ardougne until Biohazard
    starts. Biohazard (varp 68): Plague City gate,
    Jerico feed/pigeons, Omart/Kilron rope-ladder
    wall crossings, stew/gown/crate distillator,
    sickest-mourner key (drop-table removal + death
    hand-over), Elena sample/vials, Chemist touch
    paper, courier hand-offs + Chancy refund, guard
    search, Guidor secret, King Lathas completion
    (mourner keys removed; flips the Arceuus West
    Ardougne Teleport lock, Combat Training Camp +
    wall gate open). Gaps: ghast/bloom timing runs on
    a per-player countdown, not the upstream process
    cycle; bloom private-area term and visible-ghast
    respawn flag unmodelled; rotten food replaces by
    delete+add (slot not preserved); grill-scene loc
    removal deregisters template locs (no per-viewer
    hide); fence squeeze is ForceMovement, not the
    upstream ObstacleRunner; bottomless-milk answerer
    absent so that cure path fails closed (as in
    Cook's Assistant); pet follower/raising + catspeak
    (Gertrude's Cat), stored-key check held-or-banked
    only (Elemental Workshop I), god-book/lighthouse
    shop (Horror from the Deep) carried from batches
    1-2. Verified: build/vet/gofmt clean, CGO-free
    build clean, race clean on quests (196 top-level
    pass, 0 races), one full serialized suite
    76 packages, 6,117 top-level + 1,342 subtests
    pass, 0 fail (log ~/workspace/phase85-tests.log;
    first attempt killed by the harness mid-run with
    0 fails, rerun detached to completion). Live leg
    skipped: VM down, unit coverage suffices. Not
    deployed, not pushed (parent pushes/archives).
    Next per plan: In Search of the Myreque, Shilo
    Village, Heroes' Quest, Scorpion Catcher, The
    Fremennik Trials as anchor.

81. Phase 86 (ten quests in three batches,
    `docs/phases/PHASE86_PLAN.md`): batch 1 In Search of the
    Myreque, Shilo Village, Heroes' Quest, Scorpion
    Catcher (quests 50 -> 54); batch 2 The Fremennik
    Trials (54 -> 55); batch 3 Murder Mystery, Family
    Crest, Fight Arena, Clock Tower, Tribal Totem
    (55 -> 60 of 193, 59 completable + Learning the
    Ropes inert), 17 QP across the phase. All
    transcribed into internal/content/quests, no
    verbatim imports; content unchanged 75 of 577.
    Batch 1: Myreque boat/bridge/hellhound, Shilo
    mound/tomb/Nazastarool/Yanni sales, Heroes' both
    gang routes + dragon battleaxe/mace gate,
    Scorpion cage catches + Thormac battlestaff
    enchanting. Batch 2: Fremennik seven trials,
    votes, Koschei/Draugen owner-only fights, lyre
    craft/blessing, equipment gate (16 items);
    enchanted-lyre teleport absent upstream, falls
    through fail-closed. Batch 3: Murder Mystery
    deterministic murderer/evidence, Family Crest
    Chronozon weakening + gauntlet imbues, Fight
    Arena owner-only boss chain, Clock Tower cogs/
    levers/rats, Tribal Totem KURT combination door.
    Gaps named in file headers, mostly upstream's
    own (Koschei four-form chain is transcript prose,
    Witchaven lever puzzle unwired, Fight Arena
    cutscenes simplified, Shilo stored-key/cart
    approximations, Yanni black-prism sale fail-closed
    until Zogre Flesh Eaters). Verified: build/vet/
    gofmt clean, CGO-free build clean, race clean on
    quests each batch, one full serialized suite
    76 packages, 6,131 top-level + 1,342 subtests
    pass, 0 fail (log ~/workspace/phase86-tests.log).
    Live leg skipped: VM down, unit coverage suffices.
    Not deployed, not pushed (parent pushes/archives).
    Next candidates: In Aid of the Myreque,
    Recruitment Drive + Wanted!, Witch's House,
    diaries batch 2, fairy ring arc, Duel Arena.

82. Phase 87 (eight quests in three batches,
    `docs/phases/PHASE87_PLAN.md`): batch 1 In Aid of the Myreque,
    Recruitment Drive (quests 60 -> 62); batch 2 The
    Lost Tribe, Wanted! (62 -> 64); batch 3 Witch's
    House, Holy Grail, Sea Slug, Rag and Bone Man I
    (64 -> 68 of 193, 67 completable + Learning the
    Ropes inert). All transcribed into
    internal/content/quests, no verbatim imports;
    content unchanged 75 of 577. Batch 1: Burgh de
    Rott repairs/bank/furnace, Gadderanks, Ivan
    escort, Rod of Ivandis; Recruitment Drive five-
    of-seven puzzle rooms (Spishyus, Table, Kuam,
    Tinley, Ren, Cheevers key, Hynn riddles) +
    initiate equipment gate. Batch 2: Lost Tribe
    witness/cellar/treaty scene; Wanted! CommOrb,
    seven-stop Solus hunt, scan/finale scenes, white-
    knight equipment row. Batch 3: Witch's House
    mouse/experiment/Nora patrol, Holy Grail Titan/
    Percival, Sea Slug torch/crane/boat repair, Rag
    and Bone Man I wish list + pot-boiler cycle +
    npc-drops quest-item emit. Gaps named in file
    headers: no ObstacleRunner/hint-arrow seams (RD),
    no Darkness plugin (Lost Tribe light check),
    Wanted! scene line pacing, ferries/fairy rings
    unported (Sea Slug/BJR fail closed), Rag and
    Bone Man II deferred on shared varp 714. Verified:
    build/vet/gofmt clean, CGO-free build clean, race
    clean on quests, one full serialized suite
    76 packages, 6,152 top-level + 1,342 subtests
    pass, 0 fail (log ~/workspace/phase87-tests.log;
    first attempt restart-interrupted with 0 fails,
    rerun detached to completion). Live leg skipped:
    VM down, unit coverage suffices. Not deployed,
    not pushed (parent pushes/archives). Next
    candidates: Rag and Bone Man II, diaries batch 2,
    fairy ring arc, Duel Arena, PlayerBots.

83. Phase 88 (all UI interfaces, `docs/phases/PHASE88_PLAN.md`
    census of 57 interface plugins / 10,690 lines +
    CollectionLog/CombatAchievements/AdventurePaths):
    48 interface plugins ported in four batches into
    internal/content/interfaces (content 75 -> 123
    of 577). Batch 1 (24): IgnoreList, Trading,
    WasdCamera, AlchemyWarningThreshold, BossKillCount,
    CloseButtons, LoginTips, StaffCrowns, PoisonTimer,
    FreezeTimer, MaxHitThreshold, AntiDragDelay,
    VengeanceTimer, LootTracker, CameraShake, AcceptAid,
    RunAutoEnable, TabFilters, Notifications,
    WelcomeScreen, BuffBarStart, SkillGuide,
    ValueWarnings, ScreenHighlight. Batches 2+3 (17):
    BankPin, Commands, Grouping, FriendsList,
    SetSkillLevel, WorldMapPosition, HitpointsXpRate,
    WorldMapPlayers, SideChannels, ReportAbuse,
    ItemsKeptOnDeath, DestroyItem, MinigameTeleports,
    ActivityAdviser, TeleportInterface, Teleports,
    SkillLevelUp, plus content-API/can-bank/player-
    option seams. Batch 4 (7): BossHud, BuffTimers,
    BankSpace (bank capacity now enforced: 900
    members/400 F2P + bonuses, was always 1,410),
    PriceChecker, CustomShops, MaxHitsInterface,
    Omnishop. Already ported before phase: Settings,
    EquipmentStats, SideJournalDefaults,
    CustomCharacterSummary, Emotes, XpReward.
    Remainder named, not dropped: GrandExchange is a
    full trading system (1,501 + 235 support + data;
    Go has guide prices only), queued Phase 90 after
    Phase 89 SkillCapes; CollectionLog/
    CombatAchievements/AdventurePaths ~4,700 lines;
    DuelStaking (DuelArena unported) and VoiceChat
    (disabled upstream) skipped-named. Verbatim
    embedded JSON in batches 2+3 (bank-pin, grouping-
    channels, destroy-notes, minigame-teleports,
    teleports, level-up-messages/pictures) flagged
    for Tyler. Gaps in plan: no boss emits boss-hud:*,
    custom-shops.json ships empty, SetSkillLevel inert
    without Presets, BankPin guard sources beyond
    bank-open unemitted. Verified: build/vet/gofmt
    clean, CGO-free clean, race clean interfaces/
    plugins, one full serialized suite 76 packages,
    6,203 top-level + 1,342 subtests pass, 0 fail
    after plugin-list test fix (log
    ~/workspace/phase88-tests.log; initial run 6,200
    pass + 3 stale plugin-list assertions, fixed and
    re-verified). Not deployed, not pushed (parent
    pushes/archives). Next: Phase 89 SkillCapes,
    Phase 90 Grand Exchange.
84. Phase 89 (SkillCapes, `docs/phases/PHASE89_PLAN.md` census:
    12 upstream files / 2,115 JS lines + data
    skillcapes.json transcribed, ids cache-resolved):
    internal/content/skillcapes ports all units —
    Common/Perks (skillcape:has-perk now answered:
    own/max/combined-subset/inventory), Sellers
    (masters, transcript variants, 99k + free hood,
    shop-master copies 1600-1609 added as shops.json
    rows), Trimming (second 99, worn/carried/banked),
    Boost (99->100, HP/Prayer minute cooldown),
    Teleports (guild/house/chinchompa 5/day, Hunter
    gate, Construction menu 187), Options (stamina,
    searches, spellbook swap 5/day, commune, ring-of-
    life/ammo-recovery/junk answerers, Vorkath head),
    Passive (mining extra-ore, HP regen), Metal
    attraction (350-tick, junk-off, vorkath mithril),
    MaxCape (Mac buy 2,376,000/sell-back 80%/combine
    22 variants incl. trouver-locked/disassemble),
    MacIsland obstacles/raft, WornVariants swaps.
    Content 123 -> 124 of 577; quests unchanged
    68/193. Quest cape is a separate upstream plugin
    (210+10 lines), NOT ported — named gap. Other
    gaps in plan: worn-option/submenu-label listener
    path incomplete in Go (inventory options work),
    SpellbookLocks seam absent, ring-of-life/ammo/
    junk emitters absent (answerers complete),
    Construction cape has no master upstream.
    Verified: build/vet/gofmt clean, CGO-free clean,
    race clean skillcapes, one full serialized suite
    78 packages, 6,253 top-level + 1,342 subtests
    pass, 0 fail after plugin-list test fix (log
    ~/workspace/phase89-tests.log; initial run 6,252
    pass + 1 stale plugin-list assertion, fixed and
    re-verified). Not deployed, not pushed (parent
    pushes/archives). Next: Phase 90 Grand Exchange,
    Phase 91 God Wars.
85. Phase 90 (Grand Exchange, `docs/phases/PHASE90_PLAN.md` census:
    GrandExchange.plugin.js 1,501 + Prices 69 + Sets 166
    lines, market data 4,539 entries and 5 price lists
    transcribed with hashes recorded, no verbatim
    import): internal/content/grandexchange ports the
    full system — ge_offers 465/side 467 offer setup
    (buy/sell, search, quantity/price controls, fee
    popup), simulated fills (volume/price-distance
    delay, passive side may never fill, config
    GrandExchange:maxTradeDelay), fill-price refund,
    2% tax cap 5M with exempt list, buy limits 4h
    counted at fill with pending reservation, 8/3
    slots, free-world members-item refusal, 10x price
    warnings, coins+platinum payment inventory-then-
    bank with change rules and preset/one-stack
    refusals, collection box 402 (per-part note/item/
    bank, collect-all, abort), history 383 (40 entries,
    repeat buy), clerk/booth/banker entry + reminder
    toggle + login reminder, bank-pin guard, can-open/
    offer-confirmed/offer-collected events, item sets
    451/430 (enums 1033/1034), pricing experts 237,
    /api/item-prices. Offers/limits/history persist in
    the TS attribute shape. Content 124 -> 125 of 577;
    quests unchanged 68/193. Gaps: pre-adjustable-price
    saves lose the guide fallback in market varps at
    batch-2 call sites (placed offers carry price);
    BankGetTabForItem tab-0 fallback vs TS -1 adapted
    in bank-payment change logic; config-max delay
    path unit-untested. Verified: build/vet/gofmt
    clean, CGO-free clean, race clean grandexchange,
    one full serialized suite 79 packages, 6,287
    top-level + 1,342 subtests pass, 0 fail after
    plugin-list test fix (log
    ~/workspace/phase90-tests.log; initial run 6,284
    pass + 3 stale plugin-list assertions, fixed and
    re-run in full). Not deployed, not pushed (parent
    pushes/archives). Next: Phase 91 God Wars.

86. Phase 91 (God Wars Dungeon + WildernessGodWarsBoulder,
    `docs/phases/PHASE91_PLAN.md` census: GodWars.plugin.js 33 +
    godwars/{Common 207, Dungeon 335, Chambers 335,
    Crossings 171, Combat 170, Bandos 51, Armadyl 47,
    Saradomin 44, Zamorak 71, Keys 73, Rules 60} +
    WildernessGodWarsBoulder 51 lines, godwars.json
    transcribed into Go tables with SHA-256 recorded,
    no verbatim import): internal/content/godwars
    ports the dungeon area (multi, overlay 406,
    essence per follower kill cap 4000 incl. Zaros row
    varbit 13080, aggression unless god item worn,
    generals/bodyguards always, shared-chamber reset
    when empty, rivalries emit, respawn 150 ticks via
    new per-id override), entrance (boulder/crack 60
    Agility with fade/crawl timing/hole rope/rope up,
    Troll Stronghold stage>=20 gate), crossings
    (Bandos gong 70 Str+hammer, Armadyl grapple 70
    Ranged, Saradomin ropes 70 Agility, Zamorak swim
    70 HP + prayer drain) over a new exported agility
    ObstacleRunner facade, chambers (door 40 essence
    before ecumenical key, Peek, private instance
    150k coins via TemplatedInstanceArea with chamber
    spawns from the definition store, altars pray
    +1/god item 10min cooldown / teleport out, login
    recovery), generals+bodyguards captured-spec
    combat (Graardor slam room 15-35 1/3 + smash 60;
    Kree'arra tornado 69/blast 21 accuracyAs ranged
    room; Zilyana strike 27/light 10-20; K'ril swipe
    46/flames 10-30/special vs Protect Melee 1/9
    35-49 through prayer always hits + half prayer
    drain; bodyguard singles) over new
    game.ApplyStyleDamage, Armadyl melee denial
    (halberd/salamander only), engage-on-sight +
    combat:no-retreat, ecumenical key drops in
    Wilderness GWD (1/60, CA-tier and diary-limit
    queries), ::essence admin command,
    godwars:god-items + godwars:kill emits, kills
    varps + boss kill count, login sync (11708=1,
    ropes, kills, overlay), wilderness boulder (60
    Strength, 5.5 XP going in, one move a tick).
    Content 125 -> 127 of 577 (GodWars +
    WildernessGodWarsBoulder); quests unchanged
    68/193. Gaps/residuals, fail-closed: Nex/Ancient
    Prison unported (ancient essence row only);
    NpcRivalries unported (emit unheard); Ironman
    unported (occupied-chamber refusal never fires);
    Combat Achievements unported (key rate stays
    1/60); Wilderness diary unported (key limit stays
    3); allowSummonPet=false has no Go pet seam;
    applyPrayerDrainModifiers absent (K'ril drains
    unmodified half); private NPC unique keys cannot
    pass Api.SpawnNpc; entrance boulder smartMove
    approximated by instant move. Verified:
    build/vet/gofmt clean, CGO-free clean, race clean
    godwars+agility (game targeted respawn race
    clean), one full serialized suite 80 packages,
    6,301 top-level + 1,342 subtests pass, 0 fail
    (log ~/workspace/phase91-tests.log). Not
    deployed, not pushed (parent pushes/archives).
    Next candidates: Nex (separate plugin),
    NpcRivalries, Ironman, Combat Achievements,
    Wilderness diary, PlayerBots/Duel Arena/diaries/
    fairy rings per Tyler's pick.

87. Phase 92 (QuestCape, `docs/phases/PHASE92_PLAN.md` census:
    QuestCape.plugin.js 10 + QuestCape.QuestCape.js
    210 lines, docs/quest-cape.md, upstream test 268
    lines; ids transcribed, no verbatim import):
    internal/content/quests/questcape.go registers a
    second members plugin value beside Quests — Wise
    Old Man seller (claims Talk-to only when eligible,
    prompt, 99,000 coins, two free slots counting the
    freed coin slot, cape 9813 + hood 9814), Trim/
    Untrim (9813 <-> 13068) gated on diary:all-
    complete even while quests incomplete, Teleport
    to the Legends' Guild gate (2727, 3349) through
    checkReqs/confirm/NORMAL, equip gate + login
    removal (unequip, else bank, else destroy;
    ultimate ironman never banks), both skipped under
    quests:equipment-requirements=false or for bots,
    quest:completed claim message, quest-cape:can-use
    answerer (Emotes emote gate now answered).
    Eligibility is the upstream fail-closed catalogue
    match: cache DB table 0 main quests (type 0, no
    parent, questpoints_override > 0 or has_subquests
    — new metadata column — named by sortname,
    canonical-name match incl. the Perlious Moons
    typo) must equal the registered set exactly and
    all be complete; rev 242 requires 187, Go
    registers 68, so the gate stays closed in real
    play as upstream documents until the remaining
    quests land. Content 127 -> 128 of 577; quests
    unchanged 68/193. Gaps, fail-closed: worn Trim/
    Teleport options ride the incomplete worn-option
    label path (inventory options work); Ironman
    unported (ironman:mode never ultimate, invalid
    cape banks when a tab has room). Verified:
    build/vet/gofmt clean, CGO-free clean, race clean
    quests (QuestCape tests), one full serialized
    suite 80 packages, 6,311 top-level + 1,342
    subtests pass, 0 fail (log
    ~/workspace/phase92-tests.log; first attempt
    restart-interrupted at 37 packages 0 fail, re-run
    detached to completion). Not deployed, not pushed
    (parent pushes/archives). Next candidates: Nex,
    Combat Achievements, PlayerBots, deploy Phases
    88-92, or hold big phases until usage resets
    Dec 20, per Tyler's pick.

88. Phase 93 (PestControl, `docs/phases/PHASE93_PLAN.md` census:
    PestControl.plugin.js 1,312 + Bots 613 + Rewards
    189 lines; ids transcribed, no verbatim import):
    internal/content/pestcontrol registers one members
    plugin — three landers (40/70/100 combat gates,
    follower refusal, ladder leave, overlay 407, queue
    5..25, 500-tick countdown, grouping-aware boarding,
    bot fill to 25), instanced match (Void Knight +
    Squire, four shielded portals HP 200/250/250 with
    shield order/drops at 25+50 ticks, pest waves every
    10 ticks cap 100, spinner heal/burst, splatter
    explosion, ravager/splatter structure damage,
    barricade/gate damage+repair, activity/damage
    overlay 408 + varbit 5662, win portals/2,000 ticks,
    lose knight/all-left, commendations 3/4/5 + coins
    combat x10 at activity >= 1), guards (knight/
    squire/shielded-portal attack, teleport, alchemy
    1162/1178, safe death, Squire Leave/Talk-to,
    escape crystal, login-in-bounds), rewards
    interface 243 (21 XP rows, herb/mineral/seed
    packs, 7 void items, void seal, points varp 261
    cap 4,000), and bot roles/behaviour (defenders,
    attacker squads, repairers, gate discipline).
    Content 128 -> 129 of 577; quests unchanged
    68/193. Gaps, fail-closed: PlayerBots unported —
    bot creation is a coordinator seam with a fixed
    melee loadout, not the generated PvP loadout;
    NPC definition stats unwritable (portal defence
    bonuses/pest stat rows read cache definitions);
    grouping/collection-log/escape-crystal/league
    emits unheard; XP tenths truncate in the engine;
    displayed per-point plugin message has no seam.
    Verified: build/vet/gofmt clean, CGO-free clean,
    race clean pestcontrol, one full serialized suite
    6,323 top-level + 1,342 subtests pass, 1 fail
    (plugin-list expectation, fixed and targeted
    rerun pass; log ~/workspace/phase93-tests.log).
    Not deployed, not pushed (parent pushes/archives).

89. Phase 94 (diaries batch 2: Varrock + Falador,
    `docs/phases/PHASE94_PLAN.md` census: VarrockDiary 335 +
    VarrockDiaryFinish 87 + FaladorDiary 356 +
    FaladorDiaryRemainder 117 = 895 lines, plus the
    EdgevilleDungeon pipe/Vannaka fold-ins; ids/bounds
    transcribed, no verbatim import): task listeners in
    internal/content/achievementdiaries/{varrock,falador}.go
    on the Phase 75 foundation — attempt/success skill
    listeners, dialogue action/line/condition (Thessalia,
    Benny newspaper purchase, security book), teleport/
    spirit-tree/balloon/jewellery arrivals, emote sets,
    staged tasks (bowl, yew chop-burn with reset on other
    task progress, rune darts, lunar planks, Taverley
    willow, north-wall grapple), NPC-death kills, altar
    sets, zone-enters (Warriors'/Mining Guild, Rat Pits),
    farming roots/scarecrow, white 2h Wanted! gate.
    Completable: Varrock 26/42, Falador 34/42 (incl. tasks
    already credited elsewhere in Go: tea stall, Aubury,
    estate agent, palace prayer, both rooftop laps).
    Content unchanged 129/577 (same AchievementDiaries
    entry; now 3/12 diaries wired), quests 68/193.
    Fail-closed, listeners wired where event-shaped:
    Varrock — sawmill plank + 20 mahogany, Stronghold L2,
    stray dog, Haig/Orlando (museum:get-kudos unanswered),
    Apothecary, Champions' Guild, kitten colour, Tolna,
    digsite pendant, white tree fruit, balloon, spottier
    cape (Asyff unproduced; equipment:changed carries no
    change detail), waka canoe, skull sceptre; Falador —
    crest identify/change, haircut, pump bucket, Motherlode
    strut, bullseye lantern, crystal chest, Rogues' Den
    wall safe. Deviations: spirit-tree credit only
    travelling TO the Grand Exchange (Go emits after the
    move, TS before); initiate/proselyte sets match worn
    name or id; attempt object names resolve through the
    object manager. Remaining diaries: Ardougne, Desert,
    Fremennik, Kandarin, Karamja, Kourend, Morytania,
    Western Provinces, Wilderness, plus Cape/NotedDrops.
    Verified: build/vet/gofmt clean, CGO-free clean, race
    clean achievementdiaries, one full serialized suite
    81 packages, 6,333 top-level + 1,374 subtests pass,
    0 fail (log ~/workspace/phase94-tests.log). Not
    deployed, not pushed (parent pushes/archives).

90. Phase 95 (all shortcuts, `docs/phases/PHASE95_PLAN.md` census):
    Agility's 322 shortcuts (Phase 58) verified complete
    incl. grapple/barehanded, stepping stones, crevices,
    Slayer Tower/Wyrmscraig/Castle Wars stone/Motherlode
    eastern dark tunnel; gap 41 residuals stand (wall-hole
    12656 absent from rev-242 cache, Pyramid/diagonal
    movement-engine gaps). New internal/content/shortcuts
    ports the standalone slices of four unported parents:
    MotherlodeMine crawl (26654/26655/30374/30375, Mining-60
    guild gate) + western dark-tunnel pair (Agility 54;
    eastern stays Agility's diary-gated entry), Kraken
    crevice Enter/Use (537/538; Private instance remains
    with the boss), StrongholdOfSecurity Travel (entrance,
    warning-579 down-ladders with persisted don't-ask/count,
    up-ladders via ladders:climbUp, bone chain, portals
    gated by claimed floor or combat 26/51/76, Varrock
    diary floor-2 emit; doors/rewards/sceptre remain, so
    only the combat portal path opens today), TearsOfGuthix
    chasm (light-creature Attract/lantern, route range 10,
    rocks climb). Western tunnel + Stronghold ladders claim
    via OnBeforeObjectInteraction (Agility/Ladders register
    first). Remainder belongs to unported parents:
    CastleWars tunnels (7,170), RoguesDen door (1,824),
    Hueycoatl slope (2,382), RoyalTitans (3,036),
    PlayerBots ShortcutCrossing (24,467, scope undecided),
    parent remainders; LocTeleports/Levers/AlKharidGate
    are travel entries, not shortcuts. Content unchanged
    129/577 (partial parents), quests 68/193. Verified:
    build/vet/gofmt clean, CGO-free clean, race clean
    shortcuts, one full serialized suite 82 packages,
    6,338 top-level + 1,374 subtests pass, 0 fail (log
    ~/workspace/phase95-tests.log; first attempt killed by
    a runtime restart mid-suite and re-run in full, which
    also caught the pluginwiring expected-list update).
    Not deployed, not pushed (parent pushes/archives).

91. Phase 96 (Sawmill, `docs/phases/PHASE96_PLAN.md`): upstream
    Sawmill.plugin.js (187) + sawmill.json (28, transcribed,
    no verbatim import) ported as internal/content/sawmill.
    Buy-plank (both operator casings) and Talk-to's
    Plank-making action (menu deferred 1 tick) open the
    skillmulti menu (mode 0, price labels, max = logs
    carried, sawmill:last-amount persisted); conversion
    plank-by-plank: coupon pays the fee before a voucher
    (voucher kept, rosewood has no coupon), else coins,
    voucher doubles one log with >=2 free slots; operator
    refusal dialogues, coupon-redeem spam line, log-on-
    operator converts one (noted:false), sawdust 9468
    ground stack (200-tick despawn, deduped, ground seams
    in cmd/server). Diary emits wired: normal plank and
    20-mahogany-in-one-go complete the Varrock tasks
    (Varrock 26 -> 28/42 completable). Gap: no plank-sack
    storage:gather answerer in Go yet (construction answers
    amount/take only), so planks land in inventory; sawdust
    lookup has no private-area scoping (firemaking
    precedent). Content 129 -> 130/577, quests 68/193.
    Verified: build/vet/gofmt clean, CGO-free clean, race
    clean sawmill, one full serialized suite 83 packages,
    6,344 top-level + 1,374 subtests pass, 2 fail (stale
    plugin-list order, fixed; TestDisconnectSavesMovedPosition
    known timing flake) — both re-verified passing targeted,
    effective 6,346 top-level (log
    ~/workspace/phase96-tests.log). Not deployed, not pushed
    (parent pushes/archives).

92. Phase 97 (Stronghold of Security full, `docs/phases/PHASE97_PLAN.md`):
    Doors/Rewards/Sceptre/Data/Dialogues + data JSON
    transcribed (33 questions generated to Go literals with
    source SHA-256, no verbatim import), extending the
    shortcuts package on Phase 95 Travel. Question doors:
    paired-gap logic (partner via registry/name seams in
    cmd/server), leaving gap asks unless last-answered or
    all floors claimed, any answer passes (busy varbit,
    drag/appear anims, sound, tick moves). Rewards: 2k/3k/5k
    coins, Box of Health full restore, emote varbits
    2309-2312 + jingles, Cradle boots menu mode 23
    repeatable, login restore. Skull sceptre: combines,
    Invoke teleport (Wilderness 20) + Divine, charges
    10 + 4/Varrock tier shared pool, crumble at 0, Solztun
    imbue (transcript conditions/action, converts
    carried/worn/banked to 21276, varbit 5638), imbued
    recharge by pieces/fragments, chisel to fragments;
    Varrock sceptre diary task emits on arrival. Gaps: door
    chathead anim 4281 has no Go expression seam; without
    registry seams doors pass unasked. Content 130 ->
    131/577, quests 68/193. Verified: build/vet/gofmt
    clean, CGO-free clean, race clean shortcuts, ONE full
    serialized suite 83 packages, exit 0, 6,350 top-level
    + 1,374 subtests (log ~/workspace/phase97-tests.log).
    Not deployed, not pushed (parent pushes/archives).

93. Phase 98 (Pickable + Windmill, `docs/phases/PHASE98_PLAN.md`):
    Pickable.plugin.js (154) + pickables.json (60) transcribed:
    Wheat/Potato/Onion/Cabbage/Sweetcorn/Flax/Nettles by name +
    Pick, anim 827, item/message/sound 2581/world:picked a tick
    later, deplete roll (flax 3/16, sweetcorn empty swap),
    respawn counted from pick start, tile claim set, nettles
    gloves rule + 1-2 green sting. Windmill.plugin.js (231,
    Tyler addition): hopper Fill (grain, sweetcorn item-on),
    controls Operate, flour bin Empty into pot (flour/cornflour),
    persisted hopper/bin/kind, count varbits 4920/4923 + state
    5325, login sync, kind/full guards, flour-collected emit.
    Gaps: windmill operate leg does not re-send nearest bin
    (no map-object enumeration; Empty click re-sends its bin);
    sweetcorn rare seed unmodelled upstream too. Content
    131 -> 133/577, quests 68/193. Verified: build/vet/gofmt
    clean, CGO-free clean, race clean pickable, ONE full
    serialized suite 84 packages, exit 0, 6,360 top-level
    + 1,374 subtests (log ~/workspace/phase98-tests.log).
    Not deployed, not pushed (parent pushes/archives).

94. Phase 99 (Guilds batch, `docs/phases/PHASE99_PLAN.md`): CooksGuild,
    CraftingGuild, ChampionsGuild, MiningGuild, RangingGuild
    (+ ticket-exchange data transcribed), MythsGuild and
    MythsGuildBarrier in internal/content/guilds, plus the
    Fishing Guild door (68 Fishing) wired in fishing.
    Doors/bank gates with head-chef/Master-Crafter/
    Guildmaster/doorman transcript variants, diary tasks
    (Varrock champions, Kandarin ranging), diary/99 bank
    gates, Mining members' area +7/halved respawn/
    unidentified minerals with Belona toggle, ticket
    exchange interface 2 replacing shop 1461, statue/
    basement, dog Pet, DS2 barriers. Seams added: session
    SendObject/SendObjectRemoval, agility FaceStep +
    RunObstacleOnFinish, mining RespawnTicksRequest alias.
    Gaps: DS2 unregistered so barriers refuse until it
    lands; minerals plain-add (no forceAdd seam). Content
    133 -> 140/577, quests 68/193. Verified: build/vet/
    gofmt clean, CGO-free clean, race clean guilds/fishing/
    session/agility/mining, ONE full serialized suite 85
    packages, exit 0, 6,372 top-level + 1,382 subtests
    (log ~/workspace/phase99-tests.log). Not deployed, not
    pushed (parent pushes/archives).

95. Phase 100 (Jewellery teleports, `docs/phases/PHASE100_PLAN.md`):
    Jewellery.plugin.js (326) + Teleports.Jewellery.js (350) +
    Recharge.Jewellery.js (123) +
    RechargeDragonstone.Jewellery.js (105) transcribed into
    internal/content/jewellery: glory/(t)/eternal, games,
    dueling, skills, combat, burning (Wilderness confirm),
    digsite, passage, slayer (Check/Teleport sub-ops), returning
    and ring of wealth teleports; Rub prompt paging, worn/named/
    sub-op routing, charge use on arrival with count/crumble
    messages, quest/Kourend/colosseum locks fail-closed.
    Recharging: Fountain of Heroes 4 / Fountain of Rune 6
    (eternal glory 1/25,000, wealth 5, noted skills/combat),
    Legends' totem 4 + Ardougne hard diary task, Recharge
    Dragonstone Lunar spell (89, hard Fremennik diary).
    Seam added: plugins.Api.ObjectDefinition (forPlayer).
    Gaps: worn-option cache params 451+ no Go accessor
    (position fallback); spell XP 97.5 truncates to 97;
    wealth imbue/death/coin-collection stay queued. Content
    140 -> 141/577, quests 68/193. Verified: build/vet/gofmt
    clean, CGO-free clean, race clean jewellery/plugins, ONE
    full serialized suite 86 packages, 6,377 top-level +
    1,382 subtests pass, 2 known timing flakes
    (TestDisconnectSavesMovedPosition, TestEngineTicksAtRate)
    re-verified passing targeted, effective 6,379 top-level
    (log ~/workspace/phase100-tests.log). Not deployed, not
    pushed (parent pushes/archives).

96. Phase 101 (Barrows + BarrowsEquipment, `docs/phases/PHASE101_PLAN.md`):
    Barrows.plugin.js (912) + BarrowsEquipment.plugin.js
    (392) + combat/Barrows.ts table transcribed into
    internal/content/barrows: spade dig (2-tick, looted-run
    reset), sarcophagus search (tunnel dialogue, brother
    spawn/force-chat/hint), stairs, randomised tunnel layout
    (spanning doors + puzzle door + corner exit), tunnel
    doors (locked/puzzle/lockpick charges + Inspect),
    puzzle interface 25 (wrong reshuffles), chest
    open/close/loot (exact reward table, Morytania hard
    diary rune bonus, rewards 155, count, jingle, camera
    shake, reshuffle, periodic tunnel damage), prayer drain
    30 ticks (8+killed, hilt exemption, face script),
    overlay 24 + varbits 457-464, minimap hide 6719,
    kill points/kills, Ahrim spell rotation, cleanup on
    leave/death/logout, persisted "barrows" run,
    collection-log/barrows:chest-looted emits, CA emits
    fail-closed. Tunnel map decoded from region 14231 in
    cmd/server/barrowswiring.go (64 doors/4 ladders/1 chest
    verified at boot against rev-242 cache, no warning).
    Equipment: durability 1000, degrade 1/90 combat ticks
    (immediate on combat start), stage ids, Check/degrade
    messages, broken can't equip, drop/death degrade +
    amulet of the damned, repair Bob/Aneirin/Dunstan/Tindel
    (Talk-to fallthrough) + barrows:repair, costs
    60/100/90/80, set effects (Verac defiler, Ahrim/Karil/
    Dharok/Guthan damned, drains, Torag damned defence,
    Verac damned +7 prayer, equipment:effects texts).
    Seams added: protocol.EncodeHintArrow, game
    RegisterDefenseModifier/RegisterMeleeHitModifier
    (bonus-provider pattern). Gaps: CA unported (emits
    unheard); prayer-drain modifiers no seam (unmodified);
    onPlayerDealtDamage no seam (damned Ahrim/Karil ride
    OnCombatHitDamage per hitsplat); Bob generic axe repair
    NOT this phase (separately queued). Content
    141 -> 143/577, quests 68/193. Verified: build/vet/
    gofmt clean, CGO-free clean, race clean
    barrows/protocol/game, boot smoke (tunnel map counts),
    ONE full serialized suite 87 packages, 6,388 top-level
    + 1,382 subtests pass, 1 failure
    (TestNewPluginHubLoadsMembersContentOnMembersWorld,
    stale plugin list) fixed and re-verified targeted,
    effective 6,389 top-level
    (log ~/workspace/phase101-tests.log). Not deployed, not
    pushed (parent pushes/archives).

97. Phase 102 (Tutorial Island, `docs/phases/PHASE102_PLAN.md`):
    areas/tutorialisland (1,908 lines, 7 units) + data
    tutorial-island.json (1,388 lines, 65 steps) transcribed
    into internal/content/tutorialisland (data.go literals,
    SHA-256 in header, no verbatim import). Plugin
    TutorialIsland OFF by default, mirroring upstream shipped
    world.json ("TutorialIsland": false); enable via
    world.local.json {"plugins":{"TutorialIsland":true}}.
    Config TutorialIsland:allowSkip (default true); answers
    tutorial:availability. Full flow: progress attribute +
    legacy stage migration, league gate, bank coins 25 once,
    experience screen, skip offer at Gielinor Guide, setProgress
    emits tutorial:step/tutorial:completed (Learning the Ropes
    now completable at step 671, quests still 68/193),
    interface (varps 281/406, overlay 614, chatbox text,
    hint arrows entity/tile/rocks, tab unlock/lock sync +
    combat tab, flash/reflash, item/component highlights,
    appearance 679, welcome Play, tab-click completion,
    mobile fallback), all 10 instructors with variant dialogue,
    tool hand-outs, answer conditions, skills (fish/chop/light/
    cook/dough/bake/mine/smelt/smith gate + success listeners),
    combat (equip checks, rat/chicken gates, Wind Strike ->
    LEAVE_TALK, level cap 3, keepAlive prevent-death),
    paths (door exit refusals + door:toggle claim, ladders,
    bank/poll booths), leave (new-account spawn, starter kit +
    bank coins, Lumbridge move, ::tutnext/::tutlast).
    Seams added: plugins OnPlayerBeforeDeath family +
    cmd/server adapter; tutorialisland.SetWorldSeams +
    cmd/server/tutorialwiring.go. Gaps: Ironman unported
    (skip completes directly, ironman:open-setup unheard);
    door walk-through is RequestWalk + arrival poll, not
    upstream ObstacleRunner; NPC hint arrow via LocalNPCs
    fallback; smithing success payloads read by reflection;
    xp 17.5/6.2 truncate to int (Mining precedent). Content
    143 -> 144/577, quests 68/193. Verified: build/vet/gofmt
    clean, CGO-free clean, race clean tutorialisland/plugins,
    ONE full serialized suite 87 packages, 6,396 top-level
    + 1,382 subtests pass, 1 failure (TestEngineTicksAtRate,
    known flake) re-verified targeted green, effective 6,397
    top-level (log ~/workspace/phase102-tests.log; first run
    restart-interrupted, rerun in full). Not deployed, not
    pushed (parent pushes/archives); not live/phone-verified.

98. Phase 103 (Slayer Tower, `docs/phases/PHASE103_PLAN.md`):
    areas/SlayerTower.plugin.js (150 lines) into
    internal/content/slayertower, members. Entrance double
    door (3428,3535): either leaf swings both (closed
    2108/2111 rot 1 <-> open 2112/2113 north rot 0/2) +
    gargoyle statues 5116<->5117, sounds 46/2717/2717 and
    60/2718/2718, shared state, redundant clicks claim
    without re-swinging; claimed via
    OnBeforeObjectInteraction so generic Doors never takes
    the leaves (upstream areas-before-objects ordering).
    Basement ladder 30191->(3412,9932,3) / 30192->
    (3417,3536,0) via ladders:climb claim +
    ladders:climbUp explicit destination. Basement area
    (3392..3455, 9920..9983, plane 3) darkness overlay:
    varbit 278 + sub-interface (161<<16|1) group 97 while
    no light source, sent only on change, process re-check,
    cleared on leave (not logout). Light-source check is
    Darkness.plugin.js hasLightSource transcribed (carried
    lit set, equipped-only set incl. abyssal lanterns,
    Firemaking cape perk query); Darkness plugin proper
    (Lumbridge Swamp Caves damage/attack gate) NOT ported,
    stays with queued Lanterns batch. Content
    144 -> 145/577, quests 68/193. Verified: build/vet/
    gofmt clean, CGO-free clean, race clean
    slayertower/plugins, ONE full serialized suite 89
    packages, 6,402 top-level + 1,382 subtests pass, 0 fail
    (log ~/workspace/phase103-tests.log). Not deployed, not
    pushed (parent pushes/archives); not live/phone-verified.

99. Phase 104 (GiantLairs Bryophyta + Obor, `docs/phases/PHASE104_PLAN.md`):
    bosses/GiantLairs.plugin.js + giantlairs/{Common, Lair,
    Obor, Bryophyta, CombatAchievements} (943 lines) +
    data/giant-boss-lairs.json transcribed (chest tables as
    npcdrops.Table, weights sum 118 each) into
    internal/content/giantlairs; no members flag upstream
    (F2P bosses, loads on free worlds). Key-locked gates
    (key kept, unlock persisted), Bryophyta warning +
    attack-on-entry, Obor fade travel + song 26, private
    areas (Bryophyta multi), boss spawn/respawn (+15 ticks
    from first chest click after kill), chest once per kill
    (key consumed, count varp 1529/1733 persisted, loot
    spill, open object 19 ticks), exit/quick-exit, login
    restore outside gate. Chest loot via new npcdrops
    "npc-drops:roll-table" answerer (installed roller incl.
    shared herb/uncommonSeed). Obor: melee 22, knockback
    1/4 5-tile slide wall-stopped, boulder/stamp ranged 26
    halved through Protect from Missiles, rock line +
    camera shake, pit rocks climb. Bryophyta: melee 16 +
    poison 8, magic 10 projectile, growthlings 1/5 batch 3
    (20-tick cooldown), invulnerable while they live, prune
    with axe/secateurs else hurt-not-kill, logs bronze axe.
    CA/collection-log emits fail-closed (counts answered;
    A Slow Death via last-green-hit tracking). Residuals:
    ground loot owner-only (no private-area term in Go
    ground items), slides via ForceMovement (ObstacleRunner
    unexported), session-end music restore degraded (no
    area-track accessor). Content 145 -> 146/577, quests
    68/193. Verified: build/vet/gofmt clean, CGO-free
    clean, race clean giantlairs/npcdrops, ONE full
    serialized suite 90 packages, 6,409 top-level + 1,382
    subtests pass, 0 fail (log ~/workspace/phase104-tests.log).
    Not deployed, not pushed (parent pushes/archives); not
    live/phone-verified.

100. Phase 105 (Magic Carpets, `docs/phases/PHASE105_PLAN.md`):
    world/MagicCarpets.plugin.js (444 lines) +
    world/data/magic-carpets.json (953 lines, SHA-256 in
    plan) transcribed into internal/content/magiccarpets,
    members. 8 stations (Shantay Pass + Pollnivneach-south
    hubs, spokes back), 12 captured routes (force-movement
    steps + camera shots + land/walk-off). Travel menu +
    Talk-to transcript conditions/travel lines; quest-gated
    Uzer/Sophanem/Menaphos hidden fail-closed. Fares
    200 / Charos(a) 100 / Rogue Trader cheap 100/75
    (query unanswered until Rogue Trader lands) / free
    hard Desert Diary. Ride: walk to takeoff, silence +
    jingle, sit/raise/land anims+sounds, hide-carpets
    varbit 1773, tabs hidden/restored, diary tasks
    Shantay->Pollnivneach/Uzer, teleport blocked riding,
    logout fast-forward, death abandon. New generic
    seams: Player render animations + displayed-equipment
    override (SyncAnimations + liveAppearanceInput).
    Residuals: cheap-flights unheard, jingle resume
    length unmodelled, sendSong via packet precedent.
    Content 146 -> 147/577, quests 68/193. Verified:
    build/vet/gofmt clean, CGO-free clean, race clean
    magiccarpets/game, ONE full serialized suite 91
    packages, 6,415 top-level + 1,382 subtests pass, 1
    known timing flake (TestDisconnectSavesMovedPosition)
    re-verified targeted, effective 6,416 top-level
    (log ~/workspace/phase105-tests.log).
    Not deployed, not pushed (parent pushes/archives);
    not live/phone-verified.

101. Phase 106 (Waterskins + Desert Heat + Water Sources,
    `docs/phases/PHASE106_PLAN.md`): items/Waterskins.plugin.js (155,
    members) + areas/DesertHeat.plugin.js (236, members) +
    areas/data/desert-heat.json (71, SHA-256 in plan,
    transcribed) + world/WaterSources.plugin.js (109)
    into internal/content/desert, three plugin values.
    Cactus cut (knife/slashing weapon, 1-tick landing,
    dry swap + 100-tick regrow, Woodcutting roll 12-99%,
    emptiest skin +1, diary task), pour bucket/bowl/jug/
    vial doses into non-full skins. Heat: boxes minus
    towns, per-map-square follow, 150-tick timer less
    armour category plus resistant clothing (29 items),
    varbit 13137, strike held while busy/dialogue/
    interface: Desert amulet 4 shrugs off,
    desert-heat:protect query (circlet unported),
    emptiest skin drunk, choc-ice heal 7, else thirst
    1-10. Water sources: jug/vial/bucket/bowl/cup/
    fishbowl/kettle/waterskin fill one per tick at
    fountain/sink/well/tap/barrel/pumps (Fallback hook
    order), first-fill spam + water-source:filled emit.
    New generic seams: game.ItemCategorySource +
    cmd/server adapter, Player.HasInterruptibleInterface.
    Residuals: repeat tasks tile-checked not
    click-keyed, 0.4 fail XP truncates in integer store,
    circlet protection unheard. Content 147 -> 150/577,
    quests 68/193. Verified: build/vet/gofmt clean,
    CGO-free clean, race clean desert, ONE full
    serialized suite 92 packages, 6,426 top-level +
    1,382 subtests pass, 1 known timing flake
    (TestEngineTicksAtRate) re-verified targeted,
    effective 6,427 top-level (log
    ~/workspace/phase106-tests.log). Not deployed, not
    pushed (parent pushes/archives); not
    live/phone-verified.
102. Phase 107 (Shantay Pass, `docs/phases/PHASE107_PLAN.md`):
    areas/ShantayPass.plugin.js (16, no members flag) +
    areas/shantaypass/ Common (128) / Gate (216) /
    Jail (270) / Shantay (129) into
    internal/content/shantaypass, one plugin value.
    Gate southbound takes a Shantay pass (elite Desert
    diary exempt), desert warning 565 with varbit 3860
    counting to the don't-ask toggle, two-step crossing,
    guard Pass walk-up, billboard Look-at, desert-robes
    diary task. Shantay transcript conditions (15) and
    actions answered: buy pass / pay fine / unlock /
    jail / bank / Port Sarim teleport, Buy-pass variant,
    met + escaped attributes. Jail arrest to the cell,
    locked/swinging prison door, Port Sarim fade +
    pick-lock (Thieving/lockpick chance, 11-tick retries,
    superseding clicks), cell areas marking escapes.
    Members-world flag via SetMembersWorld in
    pluginwiring (guilds precedent); plugin loads on
    free worlds, pass purchase refused there by
    condition. Residuals: 0.5 pick fail XP truncates in
    integer store; fade mount-then-script; pick ramp is
    upstream's unpublished-rate choice. Content
    150 -> 151/577, quests 68/193. Verified:
    build/vet/gofmt clean, CGO-free clean, race clean
    shantaypass, ONE full serialized suite 93 packages,
    6,443 top-level + 1,382 subtests pass, 0 failures
    (log ~/workspace/phase107-tests.log). Not deployed,
    not pushed (parent pushes/archives); not
    live/phone-verified.
103. Phase 108 (Karamja + Brimhaven Dungeon,
    `docs/phases/PHASE108_PLAN.md`): areas/Karamja.plugin.js (67, no
    members flag) + areas/BrimhavenDungeon.plugin.js (22,
    members) with Entry (237) / Vines (172) +
    areas/data/brimhaven-dungeon.json (12, transcribed)
    into internal/content/karamja, two plugin values.
    Volcano rocks Climb-down to the side landing, cave
    entrance Enter to TzHaar, climbing rope claimed via
    ladders:climb -> ladders:climbUp. Saniboch transcript
    conditions (5 + inverted -AWo6p) and payment lines
    (875 once / 1,000,000 permanent, coins box,
    already-covered and can't-pay legs), Pay variants on
    Saniboch and the entrance (once variant's Yes
    rewritten), entrance Enter with pickup anim, 1-tick
    movement hold, one-visit fee consumed, entry varbits
    synced on login/pay/consume (cache-resolved ids via
    SetDefinitions; NoCache skips sync and Pay dialogue
    fail-closed). Five vines: axe + level going deeper
    (woodcutting:axe per held item, blessed axe excluded,
    transcribed cut-chance chart, roll every 2 ticks),
    by hand going out, deregister/regrow 1 tick, walk
    through ignoring clipping, vines-cut emit, no XP.
    Exit loc teleport karam_dungeon_exit (20878) wired
    in-package — LocTeleports itself remains unported.
    Karamja agility shortcuts verified already in Go
    agility, not duplicated; no diary emits upstream in
    these files. Content 151 -> 153/577, quests 68/193.
    Verified: build/vet/gofmt clean, CGO-free clean, race
    clean karamja, ONE full serialized suite 94 packages,
    6,452 top-level + 1,382 subtests pass, 0 failures
    (log ~/workspace/phase108-tests.log). Not deployed,
    not pushed (parent pushes/archives); not
    live/phone-verified.

104. Phase 109 (Treasure Trails / clue scrolls,
    `docs/phases/PHASE109_PLAN.md`): treasuretrails/ 30 files, 4,047
    lines into internal/content/treasuretrails, five
    plugin values (BeginnerTreasureTrails,
    CasketRewardScreen, ClueCapacity free;
    RewardCaskets, TreasureTrails members). All six
    tiers. Steps load from the installed cache's
    clue-helper DB rows exactly as upstream (no step
    transcription); real-cache probe: beginner 26 steps
    + 5 hot/cold targets + 8 Charlie tasks, easy 165,
    medium 167, hard 186, elite 124 (+25 Sherlock
    tasks), master 265 (129 rollable, 30 three-part
    parts, 136 hot/cold, 20 Falo songs, 27 Sherlock
    tasks). Anagram/cipher/cryptic/music talk targets,
    map/coordinate/fairyring digs, search/key locs,
    kill steps, emote + outfit/group/empty-slot checks
    with Uri and hard+ double-agent encounters, STASH
    build/deposit/withdraw, challenge questions,
    sliding puzzle + light box, Sherlock skill
    challenges (51 transcribed, skill-challenges.json
    SHA-256 892059c9...), Falo songs, master hot/cold
    device, three-part torn parts, Watson hand-ins,
    beginner Charlie/Reldo/strange device. Caskets:
    weighted rolls + tertiaries + milestones + reward
    screen from verbatim reward tables (Tyler's
    2026-12-17 import approval; clue-caskets.json
    SHA-256 87d26369..., reward-caskets.json
    4bf2d9f7...), Entrana filtering, collection-log
    obtains. Capacity: scroll boxes/cases, vessels
    (nest/geode/bottle), missed-clue warnings, Arthur
    vessel toggle. Named residuals: kill-step and
    master-part rollable filters keep steps whose NPCs
    have no world spawn (no Go spawn-registry seam);
    Mimic (treasure-trails:mimic-casket) and pet award
    (pets:award) events emitted but unanswered, as
    upstream without those plugins; encounter/Uri
    free-tile choice has no collision check; NoCache
    catalogues empty and clue reads/casket opens fail
    closed. Content 153 -> 158/577, quests 68/193.
    Verified: build/vet/gofmt clean, CGO-free clean,
    race clean treasuretrails, ONE full serialized
    suite 95 packages, 6,461 top-level + 1,382
    subtests pass; the only failures were the known
    flakes TestDisconnectSavesMovedPosition and
    TestEngineTicksAtRate, both passing on targeted
    rerun (log ~/workspace/phase109-tests.log). Not deployed, not
    pushed (parent pushes/archives); not
    live/phone-verified.

105. Phase 110 (Taverley Dungeon census,
    `docs/phases/PHASE110_PLAN.md`): census correction — upstream
    areas/TaverleyDungeon.plugin.js exists (219 lines);
    agility obstacles (pipe/railing/strange floor/dragon
    rocks), slayer area, spawns and entrance ladder were
    already in. Ported the plugin into
    internal/content/taverleydungeon: key doors via
    door:toggle (jail doors 2631 need jail key 1591, free
    exit from inside; dusty gate 2623 needs dusty key
    1590 both ways; carried or steel key ring;
    key-on-door emits door:open), Velrak the explorer
    dusty-key hand-out (dialogue conditions + receipt
    step sM-0Hv, once, item box), Cauldron of Thunder
    prison-door suits (Open wakes nearest standing suit
    818 as NPC 5043, step-out + attack, first-suit
    message, loc restored on death or 300-tick stand-
    down). Deviations: no private areas in Go (instanced
    skip moot); addFirstStep has no Go form (checkpoint
    step-out). Content 158 -> 159/577, quests 68/193.
    Verified: build/vet/gofmt clean, CGO-free clean,
    race clean taverleydungeon, ONE full suite 96
    packages, 6,465 top-level + 1,382 subtests pass;
    only failure known flake TestEngineTicksAtRate,
    passing on targeted rerun, effective 6,466 (log
    ~/workspace/phase110-tests.log). Not deployed, not
    pushed (parent pushes/archives); not
    live/phone-verified.

106. Phase 111 (Mage Arena I+II, `docs/phases/PHASE111_PLAN.md`): full
    port of MageArena.plugin.js + magearena/ units (2,436
    upstream lines) into internal/content/magearena, one
    file per unit. Spells: 100-cast charging counters,
    outside-arena gate (magic:spell-unlocked lift),
    hit-resolved counting. MageArenaI miniquest (varp 267,
    stages 1/6/7/8, journal): Kolodion intro/duel dialogue
    (60 Magic), five-form duel (transform on before-death,
    magic-only), guardian staff, legacy staff restore.
    Statues: first cape on floor + stage 7, later
    CreationMenu mode-23 multi-take; mage-arena:cape-
    received answerer closes the Charge gate. Levers:
    arena pair 9706/9707 + sparkling pools 2878/2879.
    BattleMages: god-spell method speed 4, per-instance
    aggressive definition wrapper, cape/duel exclusion.
    MageArenaII miniquest (varbit 6067, stages 0-4,
    journal; components varbits 6063-6066): Kolodion
    transcript variants/conditions (cast tiers 51/90/100),
    symbol hand-out, remains hand-ins, cape imbuing,
    holding line. Enchanted symbol locator (17 spawn
    points, temperature bands, 8-16 damage, timer varbit
    6062). Followers: summon forms, god-spell/melee/
    healer/specials combat (barrage, teleblock 120/60s,
    energy ball, shock wave; protection prayers halve),
    god-spell-only damage, remains drop/bank/death rules,
    dismiss paths. Seams added: quests.RegisterQuest
    facade, TeleBlockApplySeconds, agility MoveAnimStep,
    magearena collision wiring. Deviations:
    onNpcHitModify unported (damage zeroing rides
    OnCombatHitDamage); battle-mage cape exclusion rides
    onCanAttack; SpawnNpc unique claim tracked in-package.
    Content 159 -> 160/577, quests 68 -> 70/193 (two
    miniquests). Verified: build/vet/gofmt clean, CGO-free
    clean, race clean magearena, ONE full suite 97
    packages, 6,473 top-level + 1,382 subtests pass;
    failures were the plugin-list expectation (MageArena
    appended, fixed) and known flake
    TestDisconnectSavesMovedPosition, both passing on
    targeted rerun, effective 6,475 (log
    ~/workspace/phase111-tests.log). Not deployed, not
    pushed (parent pushes/archives); not
    live/phone-verified.
107. Phase 112 (Lightbearer + Ring of Wealth,
    `docs/phases/PHASE112_PLAN.md`): Lightbearer.plugin.js (54) +
    RingOfWealth.plugin.js (308) as two plugin values in
    internal/content/jewellery (wealth.go); wealth
    teleports/toggle were Phase 100. Lightbearer: special
    restore 25 vs 50 ticks worn (25975/25976), swap restart
    rules, login remember; game seam SpecialRestoreDelayFor/
    TicksRemaining/RestartSpecialRestore, repeat delay
    re-resolves each cycle. Wealth: scroll imbue (50k coins,
    charged-variant map), death-imbue (unimbued + 50k coins
    to killer/ground/ExtraDrops; death-item mutation
    read-back seam in adapter + DropDeathItems), coin
    collection (995/6529/21555 into pack, remainder ground),
    RDT nothing-row removal (rareDrop/gem/megaRare), imbued
    Wilderness non-beginner clue tertiary x2. Content
    160 -> 162/577, quests 70/193. Verified: build/vet/
    gofmt clean, CGO-free clean, race clean
    jewellery/npcdrops, ONE full suite 97 packages, 6,478
    top-level + 1,382 subtests pass; only failure known
    flake TestEngineTicksAtRate, passing targeted rerun,
    effective 6,479 (log ~/workspace/phase112-tests.log).
    Gaps: npc-drops:roll-shared still unanswered (pre-
    existing, sailing fallback); boss-log remains
    "not available yet" upstream-faithful. Not deployed,
    not pushed (parent pushes/archives); not
    live/phone-verified.

108. Phase 113 (Smalls batch, `docs/phases/PHASE113_PLAN.md`): ten
    upstream plugin values in internal/content/smalls —
    LightSources + OilLights + Darkness (tinderbox/oil
    lighting, candle-lantern assembly, still distil/fill,
    lens fitting, Lumbridge Swamp Caves darkness),
    Tanning (interface 324, Sbott/Eodan prices),
    AlKharidGate (door:toggle claim, 10gp toll, free at
    Prince Ali stage 100; fresh guard dialogue, transcript
    absent), StrayDogs + Gertrude (pet/shoo/feed +
    diary:task varrock dog emit; kitten colour menu),
    AbyssalTentacle (combine/dissolve/check, 10k charges,
    25% poison), SlayerHelmet creation half (assemble/
    imbue/disassemble/check), NeitiznotFaceguard (attach/
    dismantle, Olaf story attribute/varbit 9472) — plus
    fresh HighwaymanToll dialogue and Splitbark creation
    at Wizard Jalarast (not upstream entries, uncounted)
    and the Saradomin sword special (part of upstream
    SpecialAttacks, uncounted). Content 162 -> 172/577,
    quests 70/193. Verified: build/vet/gofmt clean,
    CGO-free clean, race clean smalls, ONE full serialized
    suite 98 packages, 6,490 top-level pass, exit 0 (log
    ~/workspace/phase113-tests.log). Gaps: Bob's repair
    (upstream BrokenItems/Perdu, no generic route);
    slayer helm recolours + boost effects (gameval ids /
    not in Go slayer pkg) and helm-unlock producer;
    darkness equipped-light ids beyond mining helmet;
    gate swing visuals per-player only; tentacle charge
    on hit construction (attack-started unwired);
    splitbark helm fee 6,000 unverified. Not deployed,
    not pushed (parent pushes/archives); not
    live/phone-verified.
109. Phase 114 (King Black Dragon, `docs/phases/PHASE114_PLAN.md`):
    one plugin value in internal/content/kingblackdragon
    (members) — Lava Maze ladder 18987 into the lair
    (echo-boss:entry emit, ladders:climbDown to
    2271,4680, diary:task wilderness lair task on
    arrival), lair lever 1817 lever-teleport back to
    3017,3850, and the fight for NPC ids 239/2642/6502
    resolved from cache display name (12440/_4 excluded
    as upstream): breaths fiery/ice/poison/shock
    (projectiles 393/396/394/395) against KBD's own
    table (fiery 65 / special 50 unprotected, full
    shield/prayer/antifire matrix), breath messages,
    dragonfire-breath shield-charging emit (dragonfire
    EmitBreath exported), special effects 1/2
    unprotected / 1/8 protected (freeze 10t, poison
    severity 40, shock -2 all stats but Hitpoints),
    adjacent 1/3 magic else melee, distant magic,
    breath 50% fiery else specials equally. Content
    172 -> 173/577, quests 70/193. Verified:
    build/vet/gofmt clean, CGO-free clean, race clean
    kingblackdragon+dragonfire, ONE full serialized
    suite 99 packages, 6,500 top-level + 1,382 subtest
    pass, 0 fail, exit 0 (log
    ~/workspace/phase114-tests.log). Gaps: echo-boss
    league entry prompt (no Go consumer, entry
    proceeds); Combat Achievements KBD tasks (separate
    unported entry); no cache tables = combat provider
    unregistered (ladder/lever still wired). Not
    deployed, not pushed (parent pushes/archives); not
    live/phone-verified. Next in queue: Duel Arena
    (last).
110. Phase 115 (Duel Arena, `docs/phases/PHASE115_PLAN.md`): two
    plugin values in internal/content/duelarena —
    DuelArena (dependsOn Shopkeepers) + DuelStaking
    (dependsOn DuelArena; enables the staking UI).
    Legacy Duel: Challenge routing (option 1/4/6,
    duel-zone menu + pvp icon varbits 14017/14022),
    request/reciprocal session, cache rules screen
    755 (rule buttons, presets 89/90/92, bulk 94/96)
    and the server-defined staking interface 30011
    (mounted in 755, hidden children, stake
    add/remove 1/5/10/All/X with snapshot/revision
    revalidation, duelarena:can-stake gate), confirm
    756 (scripts 6177/6193, show-inventories 6190 +
    inv 2000), canStart winnings/equipment/style/
    fun-weapon blocks, arena spawns 3335-3346 x
    3246-3252 (RegionManager.canMove seam), 3-2-1
    countdown, forfeit, death/leave settlement
    (duelarena:duel-won / settle-winnings /
    validate-winnings emits, ground drop on full
    inventory, persistence:save), gates (teleport/
    trade/bank/shop, eat/drink, equip/unequip,
    should-drop, can-attack mutual IN_DUEL,
    phoenix-necklace:eligible, pvp:count-stats).
    Unranked: invite/accept, duel screen 757 (shared
    build, load-out step, copy opponent), templated
    battle arena (chunk 417,578 6x5x4; countdown
    10/FIGHT!, 2000-tick limit, trapdoor/portal,
    death stand, rune-pouch spell source), builds
    Max/Med/Zerker/1 Def Pure with default load-outs
    (enum 4390 indices transcribed from
    pvp-arena.json, SHA-256 in `docs/phases/PHASE115_PLAN.md`),
    supplies chest editor (click/drag/seek/
    spellbook), load-out sharing + copy popup,
    stash (containers/skills/spellbook/timers/
    affliction/character attributes aside and back;
    persistence:snapshot handler registered).
    Ranked (members world): side panel 762 via
    side-channels:replace-grouping, Official 1v1
    Duels group clan snapshots (listened -1 / PvP
    Arena 2, tier ranks), sign-up/pairing closest
    rank, invitation (15 rank up front, 566 ticks,
    reminders/popups), staging area template
    (chunk 419,408), swap to Elo stake/gain (K 50,
    equal ranks 25), weekly build rotation, ready
    via chest top, settlement (stake+gain back,
    16+streak points win / 12 loss, cap 15000),
    lapse/abandon/withdraw refunds, PvP Arena
    Points shop currency + blighted surge sack x50
    delivery, recruitment board rank line. Hospital
    healers (20% + 2) + dialogue conditions;
    scoreboard legacy wins/losses. Content
    173 -> 175/577, quests 70/193. Verified:
    build/vet/gofmt clean, CGO-free clean, race
    clean duelarena + cmd/server plugin-list, ONE
    full serialized suite 100 packages, 6,511
    top-level + 1,382 subtest pass, 1 fail =
    known timing flake TestDisconnectSavesMovedPosition
    (targeted rerun pass; effective 6,512 top-level),
    exit 1 from the flake (log
    ~/workspace/phase115-tests.log). Gaps:
    persistence:snapshot has no Go producer yet
    (mid-fight save still writes arena state);
    clans:release-guest, PlayerBots duel emits,
    phoenix-necklace / pvp:count-stats answerers,
    and the Ironman can-stake answerer have no Go
    consumer (emits fire unheard, staking allowed
    as upstream without Ironman); pet summoning
    has no area seam; effect-timer frames not sent
    (no seam); Combat Achievements / Collection
    Log untouched (separate entries). Not deployed,
    not pushed (parent pushes/archives); not
    live/phone-verified. Queue empty after this;
    next picks unchosen: PlayerBots scope, Nex,
    Combat Achievements, fairy rings, more
    quests/diaries.

111. Phase 116 (Finish smalls, `docs/phases/PHASE116_PLAN.md`):
    BrokenItems plugin ported (PvP-death breaking,
    deep-Wilderness mangled/lost + killer coins,
    Perdu repair/lock/unlock, inventory-then-bank
    pay, ancient sceptre fee + GE Ancient staff);
    Bob generic repair already landed Phase 101
    (census only). Slayer helm recolours (14
    colours, unlock varbits, disassemble returns
    head, Radiant no-disassemble), task boost
    (melee 7/6, imbued ranged/magic 23/20, salve/
    superseded seams, slayer:imbued-active),
    unlock varbit producer read. Stray dogs: pet
    sequence, indoor follow pause (RegionManager
    IsUnderRoof), private-area stop, cat name via
    cache. Lantern equipped-light ids full set.
    Neitiznot Olaf transcript story exact + show
    box. Splitbark helm fee verified 6,000 (OSRS
    Wiki). Content 175 -> 176/577, quests 70/193.
    Verified: build/vet/gofmt clean, CGO-free
    clean, race clean smalls + game, ONE full
    serialized suite 6,516 top-level + 1,382
    subtest pass, 1 fail = known flake
    TestDisconnectSavesMovedPosition (targeted
    rerun pass; effective 6,517 top-level, log
    ~/workspace/phase116-tests.log). Gaps: salve
    amulet plugin unported (seam unanswered),
    uses-melee-strength ranged weapons take ranged
    boost (no Go seam), pets:current unanswered
    (cat detection via cache name only when
    answered), Perdu non-PvP death breaking has
    no upstream producer either. Not deployed,
    not pushed (parent pushes/archives); not
    live/phone-verified. Queue: Diaries resume,
    Edgeville Dungeon, all areas.

112. Phase 117 (diaries batch 3: Desert + Karamja +
    Wilderness + Morytania, `docs/phases/PHASE117_PLAN.md` census:
    Desert 213 + DesertFinish 70 + KaramjaDiary 243 +
    KaramjaDiaryFinish 126 + WildernessDiary 98 +
    WildernessResourceDiary 166 + WildernessTriosDiary
    89 + Morytania 306 + MorytaniaActivities 87 = 1,398
    lines; ids/bounds transcribed, no verbatim import;
    every wired key verified in the catalogue): task
    listeners in internal/content/achievementdiaries/
    {desert,karamja,wilderness,morytania}.go on the
    Phase 75 foundation — skill success listeners,
    counters (clay/potato cactus, bananas/seaweed/palm
    leaves), staged tasks (menaphite thug, mahogany
    chop-burn, Resource Area crab/logs/rune-scimitar
    sequences, boss trios with cross-resets), NPC-death
    kills by name+zone, agility obstacles, ferry/glider/
    charter/cart/boaty arrivals, farming health/harvest/
    scarecrow/fertilize, dialogue line (Emblem Trader),
    combat-hit spells (Ice Barrage, god spells),
    humidify waterskins. Completable incl. tasks
    already credited elsewhere in Go: Desert 28/39,
    Karamja 31/44, Wilderness 17/40, Morytania 34/38.
    Content unchanged 176/577 (same AchievementDiaries
    entry; now 7/12 diaries wired), quests 70/193.
    Fail-closed, listeners wired where event-shaped:
    Desert — Pyramid Plunder three, Kalphite Hive,
    herbalist, phoenix, eagle, statuette, camulet,
    genie, Pollnivneach tablet; Karamja — bananas,
    Ardougne ferry, TzHaar attempt/champion/Ket-Zek,
    arena ticket, machete, cart, favour, Lady of the
    Waves, Brimhaven stairs, charter (from-port slug
    unreadable in Go payload), palm leaves; Wilderness
    — GWD entry, golden helmet, rune scimitar, twenty
    producerless tasks (orbs/chests/dragons/etc.);
    Morytania — Trouble Brewing, cremation,
    Dragontooth, Temple Trek. Deviations: completion
    resets read diary:task-completed (TS diary:task
    completed answer); trio credit is the npc-drops:roll
    Killer only (TS every rewarded player); Wilderness
    level from the levelled strips only; cooked-spider
    id variants all accepted. Remaining diaries:
    Ardougne, Fremennik, Kandarin, Kourend & Kebos,
    Western Provinces, plus Cape/NotedDrops.
    Verified: build/vet/gofmt clean, CGO-free clean,
    race clean achievementdiaries, one full serialized
    suite 6,526 top-level + 1,434 subtests pass, 1 fail
    = known flake TestEngineTicksAtRate (targeted
    rerun pass; effective 6,527 top-level, log
    ~/workspace/phase117-tests.log). Not deployed, not
    pushed (parent pushes/archives); not
    live/phone-verified.
113. Phase 118 (diaries remainder: Ardougne + Fremennik +
    Kandarin + Kourend & Kebos + Western Provinces +
    Cape/NotedDrops, `docs/phases/PHASE118_PLAN.md` census: Ardougne*
    1,850 + Fremennik 485 + Kandarin 696 + Kourend 467 +
    Western 325 + Cape 96 + NotedDrops 128 = 4,047 lines;
    ids/bounds transcribed, no verbatim import; every
    wired key verified in the catalogue): task listeners
    in internal/content/achievementdiaries/{ardougne,
    fremennik,kandarin,kourend,western,cape,noteddrops}.go
    — all twelve diaries now wired. Completable incl.
    tasks already credited elsewhere in Go: Ardougne
    28/42, Fremennik 19/34, Kandarin 38/43, Kourend &
    Kebos 31/43, Western Provinces 35/44. Cape and
    NotedDrops full. Content unchanged 176/577 (same
    AchievementDiaries entry), quests 70/193.
    Fail-closed, listeners wired where event-shaped:
    balloon/Bert sand/death runes/manta/Ice Barrage/
    unicorn/necromancer/Watchtower (Ardougne);
    eagle/Miscellania/Neitiznot shield/lighthouse/fairy
    ring/pet rock + unported-quest gates (Fremennik);
    Barbarian Assault + fairy-ring ALS (Kandarin);
    Arceuus/crane/Ginea/Khaled/Land's End/Tyss/memoirs/
    CIR/Hosidius house (Kourend); eagle/chompy hats/
    gnome restaurant/crystal saw/Zulrah (Western).
    Unwired (no module listener, no Go producer): silk
    trader, Fishing Trawler, Tindel, Ardougne lever,
    Probita, swordchick, Mind helmet, Sandcrab,
    Wintertodt, Chambers of Xeric, Gnomeball.
    Deviations: sequence resets read
    diary:task-completed; teleport:landed/poh:entered/
    equipment:changed payload gaps fail closed as named
    in `docs/phases/PHASE118_PLAN.md`; Fremennik generals accept any
    private area. Verified: build/vet/gofmt clean,
    CGO-free clean, race clean achievementdiaries, one
    full serialized suite exit 0, 100 packages, 6,550
    top-level + 1,535 subtests pass, 0 fail (log
    ~/workspace/phase118-tests.log). Not deployed, not
    pushed (parent pushes/archives); not
    live/phone-verified.
114. Phase 119 (Edgeville Dungeon, `docs/phases/PHASE119_PLAN.md` census:
    EdgevilleDungeon 17 + BrassKeyDoor 84 + Common 25 +
    Diary 37 + data 26 = 189 lines; data transcribed, no
    verbatim import): internal/content/edgevilledungeon —
    brass key door (1804 at 3115,3450) claimed before
    generic Doors: locked without a brass key (carried or
    steel-key-ring stored), unlock message/keyring variant
    + sound 2402, ObstacleRunner wait/swap to invisible
    wall 38848 + open leaf 1539 with sound 62, shut after
    2 ticks, walk through either way, busy clicks claimed
    silently; Wilderness easy Earth warrior diary task
    emitted. Pipe/Vannaka diary tasks already folded into
    achievementdiaries; GiantLairs already Phase 104.
    Content 176 -> 177/577, quests 70/193. Verified:
    build/vet/gofmt clean, CGO-free clean, race clean
    edgevilledungeon, one full serialized suite 101
    packages, 6,552 top-level + 1,535 subtests pass, 1
    fail = known flake TestEngineTicksAtRate (targeted
    rerun pass; effective 6,553 top-level, log
    ~/workspace/phase119-tests.log). Not deployed, not
    pushed (parent pushes/archives); not
    live/phone-verified.

115. Phase 120 (Areas batch 1, `docs/phases/PHASE120_PLAN.md` census of
    all 53 areas plugins: 19 ported before + Stronghold,
    Wilderness partial canAttack-only): new
    internal/content/areas, nine plugin values —
    AgilityPyramid sliding blocks (push down a floor + 8
    damage; gap: no blocks-players flag in Go),
    Ancient Pyramid Mummies fire/water transformations,
    Burthorpe drilling/sparring/eating soldiers,
    DesertQuarry Drew + grinder (buckets/sand persisted,
    25,000 caps, noted sand 50 coins), DraynorGuardTree
    chop complaint/Talk-to/stew-for-30-coins/bowl drop,
    HouseOnTheHillChest numulite notes (open/clunk/spike
    thirds), McGruborsWood locked main gate + Forester
    refusal, Misthalin Edgeville/Varrock manhole/Wizards'
    Tower/Swamp Caves rope, WhiteWolfMountain rock slide
    (50 Mining, staged clear/walk-through/respawn). Data
    transcribed, no verbatim JSON import. Content 177 ->
    186/577, quests 70/193. Verified: build/vet/gofmt
    clean, CGO-free clean, race clean areas + cmd/server,
    one full serialized suite exit 0, 102 packages, 6,562
    top-level + 1,535 subtests pass, 0 fail (log
    ~/workspace/phase120-tests.log). Not deployed, not
    pushed (parent pushes/archives); not
    live/phone-verified.

116. Phase 121 (Areas batch 2, `docs/phases/PHASE121_PLAN.md`): eleven
    more areas plugins in internal/content/areas —
    ForthosDungeon grubby gate (57 Thieving), KalphiteCave
    multi + Buggie off-task refusal, Rellekka tunnel,
    SulphurMine gas clouds, Trollheim thrower anchor,
    WyvernCave Weve refusal, DorgeshuunGuides fade travel,
    Wyrmscraig cave crawl, Keldagrim passages/stairs/
    ferrymen/city zone, PortPhasmatysGhosts ghostspeak
    variants/conditions/wail/quick-bank, ResourceArea
    diary-tier fee gate (swing to crossing player only,
    named gap). Data transcribed, no verbatim import.
    Content 186 -> 197/577, quests 70/193. Remaining
    areas: CatacombsOfKourend, ColossalWyrmAgility,
    DeathsOffice, DorgeshKaanLamps, FeroxEnclave,
    FossilIslandUnderwater, FossilStorage, MorUiRek,
    MotherlodeMine, PortPhasmatysBarrier, RevenantCaves,
    WerewolfAgility, WerewolfSkullball, Wilderness
    remainder, WildernessObelisks. Verified: build/vet/
    gofmt clean, CGO-free clean, race clean areas, one
    full suite exit 0, 102 packages, 6,569 top-level +
    1,535 subtests pass, 0 fail (log
    ~/workspace/phase121-tests.log). Not deployed, not
    pushed (parent pushes/archives); not
    live/phone-verified.

117. Phase 122 (Areas batch 3, `docs/phases/PHASE122_PLAN.md`): eight
    more areas plugins in internal/content/areas —
    CatacombsOfKourend statue/vines/exits/bone restore,
    ColossalWyrmAgility termites + Worm Tongue omnishop,
    DorgeshKaanLamps ten broken lamps/six part areas,
    MorUiRek vent doors/caste titles/fire-cape access,
    WerewolfAgility Charos trapdoor/stick throw,
    WerewolfSkullball goals/timer/scoreboard (collision +
    transcript seams wired in cmd/server),
    PortPhasmatysBarrier toll/guard, FossilStorage crate
    interface/bench/cleaning (archaeology kit query
    fail-closed, no producer yet). Data transcribed, no
    verbatim import. Content 197 -> 205/577, quests
    70/193. Remaining areas: DeathsOffice, FeroxEnclave,
    FossilIslandUnderwater, MotherlodeMine,
    RevenantCaves, Wilderness remainder,
    WildernessObelisks. Verified: build/vet/gofmt clean,
    CGO-free clean, race clean areas, one full suite
    exit 0, 102 packages, 6,578 top-level + 1,535
    subtests pass, 0 fail (log
    ~/workspace/phase122-tests.log). Not deployed, not
    pushed (parent pushes/archives); not
    live/phone-verified.

118. Phase 123 (Areas batch 4, `docs/phases/PHASE123_PLAN.md`):
    RevenantCaves entrances/100k fee/crevice warning/
    exits/teleport scroll/singles-plus, WildernessObelisks
    six + house obelisk (diary-gated destination menu,
    recorded timeline, teleblock stays), FeroxEnclave
    barriers/pool/Clan Wars FFA/Castle Wars portal,
    Wilderness remainder (webs, pvp_icons overlay,
    statistics K/D, diary, Fountain of Rune, Demonic
    Ruins; canAttack already counted). Data transcribed,
    no verbatim import. Content 205 -> 208/577, quests
    70/193. Remaining areas: DeathsOffice,
    FossilIslandUnderwater, MotherlodeMine. Verified:
    build/vet/gofmt clean, CGO-free clean, race clean
    areas, one full suite 101 packages, 6,591 top-level
    + 1,535 subtests pass, 1 known flake
    TestEngineTicksAtRate re-verified targeted (effective
    6,592; log ~/workspace/phase123-tests.log). Not
    deployed, not pushed (parent pushes/archives); not
    live/phone-verified.

119. Phase 124 (Areas final, `docs/phases/PHASE124_PLAN.md`):
    DeathsOffice entrances/private office/Death dialogue/
    retrieval interface/Coffer/tutorial speaking the
    upstream gravestones:* event contract fail-closed
    (no Gravestones producer in Go yet), FossilIsland
    Underwater rowboats/dive/oxygen drowning/tears/
    Training exchange, MotherlodeMine veins/machine/
    sack/rockfalls/crates/upper level/Percy unlocks
    (crawl already in shortcuts; strut-repaired emit
    feeds Falador diary). Data transcribed, no verbatim
    import. Content 208 -> 211/577, quests 70/193.
    Areas 53/53 verified against the PHASE120 census
    (every upstream areas/*.plugin.js name registered;
    AncientPyramidMummies registers as "Ancient Pyramid
    Mummies"). Verified: build/vet/gofmt clean, CGO-free
    clean, race clean areas, one full suite 101
    packages, 6,621 top-level + 1,535 subtests pass, 1
    known flake TestEngineTicksAtRate re-verified
    targeted (effective 6,622; log
    ~/workspace/phase124-tests.log). Not deployed, not
    pushed (parent pushes/archives); not
    live/phone-verified.

120. Phase 125 (PlayerBots + AI slice 1, `docs/phases/PHASE125_PLAN.md`):
    census 111 files / 24,509 lines, 5-slice plan. Runtime +
    AI skeleton: PlayerBots plugin + PlayerBots:ai config
    (defaults transcribed: off, count 3, places, caps
    4/bot/min + 30/min, watchTiles 64), sessionless IsBot
    spawn seam staggered, brain wander tick, public-chat
    hearing (named-bot priority, reply chances, cooldown),
    Anthropic (claude-haiku-4-5) + Ollama (llama3.1) HTTP
    providers env-keys-only fail-closed, say/hang_around
    tools validated + applied on tick, ::aibots owner
    command. Content 211 -> 212/577, quests 70/193. Gaps:
    activities/skilling/combat/PvP, persistence/notes,
    trade/follow/PM, scripted sites, chatbox broadcast
    (overhead ForceChat only). Not deployed/pushed (parent
    pushes/archives); not live/phone-verified.
121. Phase 126 (PlayerBots slice 2, `docs/phases/PHASE126_PLAN.md`):
    scripted activities/skilling/navigation/sites. Tiers +
    12 skilling activities + lumbridge site transcribed;
    PlayerBots:sites config (shipped site disabled upstream,
    boot unchanged; override enables), staggered scripted
    population per mode, AI bots skill when activities:true.
    Brain state machine seek (object scan by definition
    name+option / fishing-spot NPC seam, one-gatherer claims,
    spread over nearest) → segmented walk (door-open emits,
    stuck skip) → interact via plugin emits (Chop down/Mine/
    Net/Lure/Cage/Harpoon) until full/stall 120s →
    disposition drop/bank/cook-then-bank, activity switch on
    switchMinutes. Tools granted, agility 99. Content
    unchanged 212/577 (same PlayerBots entry), quests
    70/193. Gaps: combat training + PvP sites (slice 4),
    sell (drop fallback), smelt/light-fire dispositions,
    long routes/shortcut/climb/ditch, outfits, persistence
    (slice 3). Not deployed/pushed (parent pushes/archives);
    not live/phone-verified.

122. Phase 127 (PlayerBots slice 3, `docs/phases/PHASE127_PLAN.md`):
    AI depth. Persona rolled once + roster persistence
    data/saves/ai-bots.json (notes max 12x120 via remember,
    logout location restored, provider/model recorded);
    tools expanded to upstream list, validated/cleaned
    (say/reply_private/start_activity/follow_player/
    hang_around/trade_request/offer/accept/decline/
    remember); follow walks with target; trade/gift rules
    enforced in Go (perTrade 10,000 / perPlayerPerDay
    25,000 GE value, protected tools, confirm snapshot,
    120s timeout, daily loss counted on completion);
    PM hearing + reply only within 10 min via friends
    events; situation prompt (persona/notes/inventory/
    nearby/trade/chat/events); check-ins [8,15] min
    watchTiles-gated; logoutWhenEmpty park/unpark via
    QueueRemovePlayer seam; disclose both ways. Content
    unchanged 212/577, quests 70/193. Gaps: bot player-save
    persistence, chatbox broadcast, conversation/join-in
    routing, defend/idle holds. Next slice 4 combat/PvP,
    slice 5 runtime depth. Not deployed/pushed (parent
    pushes/archives); not live/phone-verified.

123. Phase 128 (PlayerBots slice 4, `docs/phases/PHASE128_PLAN.md`):
    combat training + PvP. Census ~8,100 upstream lines
    (TrainCombat/PvpController/policies/nodes/chatter) +
    data transcribed to Go literals with sha256 recorded
    (bot-combat-gear melee 7/ranged 6/magic 4 tiers,
    bot-activities combat_training stages, bot-sites 4 PvP
    hotspots + pool 845/16, pvp-bot-loadouts 28 groups /
    103 archetypes / 48 pools); item enum keys resolve via
    cache-gameval seam, fail-closed. Training: site
    combat_training bots spawn, style/levels/gear tier,
    trout x16, stage-band NPC claims (Duck excluded),
    eat 45%, retreat/restock, 300-720s rotation. PvP:
    profile weights 18/48/24/10, style-tag loadout rule +
    combat band + min-profile archetype pick, kit applied,
    seek/bait/fight/escape weighted controller, wilderness
    level-range target selection, eat/spec/smite-or-protect
    prayer/retreat policies, chatter, death respawn fresh
    kit, maxFights replenish; regional pool around real
    players' wilderness regions with
    PlayerBots:activeRegionBotsByRegion overrides; duel
    auto-accept + spell-rune bypass hooks; Api.EmitItemAction
    seam for eating. Deviation named: upstream ships
    hotspots enabled + 845 pool; Go opt-in via
    PlayerBots:sites (boot unchanged, counts capped).
    Content unchanged 212/577, quests 70/193. Gaps:
    freeze/kite/vengeance/PJ/avenge, pressure micro-policies,
    cosmetics/magic packages, ditch crossing, death loot +
    LOD/budget (slice 5 runtime depth). Not deployed/pushed
    (parent pushes/archives); not live/phone-verified.
124. Phase 129 (PlayerBots slice 5 + OpenAI-compatible
    provider, `docs/phases/PHASE129_PLAN.md`): bots complete. Runtime:
    ::bot/::bh/::botname/::botinfo/::bothotspots/::botme/
    ::botstatus commands (upstream rights), diagnostics
    snapshot lines + brain-tick avg/p95/max ring, death
    loot (Wilderness bot drops suppressed unless eligible
    real killer; blood money 75/150/300/500 by profile
    once per death behind BOT_DEATH_BLOOD_MONEY=1, the
    upstream PvP-preset gate), LOD/budget (64 brain
    steps/tick round-robin, far bots every 4th tick),
    stress bots (STRESS_TEST_BOT_COUNT env, cap 2000, GE
    bounds wander/chat/emote); WorldAdmin Bots tab
    (/api/bots + /api/bots/action, tick-marshaled: list/
    status, spawn/despawn/behaviour, AI enable/count live
    reconcile, provider + cap usage). Provider: openai entry
    (aliases groq/gemini/openrouter) POST chat/completions
    with function tools, env-only BOT_LLM_BASE_URL/
    BOT_LLM_MODEL/BOT_LLM_API_KEY, fail-closed, same caps/
    validation; default-listed third so free tiers work
    with env alone. Content unchanged 212/577, quests
    70/193. Gaps: botme wander-only, recruit clan-chat
    join, stuck-diagnosis reduced, stress loadout dressing
    omitted, bot player-save persistence, chatbox
    broadcast. Not deployed/pushed (parent pushes/
    archives); not live/phone-verified.

125. Phase 130 (Combat Achievements slice 1, `docs/phases/PHASE130_PLAN.md`):
    foundation + wiring. Cache-read data (enums 3981-3986/
    3967/3968/3970/3980/3987, struct params): 655 tasks, six
    tiers, thresholds 41/169/436/1100/1965/2697 verified
    against rev-242 cache, 156 plain kill-count tasks;
    bosses/monsters/legacy-keys data transcribed with hashes.
    Progress (completed words, points, tier status, login
    sendAll, complete announce/popup/completed emit, failure
    announce), Kills (counts by monster name + legacy keys,
    NPC-death counting, kill/count/kill-count events, login
    retroactive completion), five interfaces 713-717
    (burger/filters/boss page/personal-best/locate/
    collection-log), events complete/has-task/failed/open/
    tier/summary answering existing Go emits (clue tiers,
    slayer bracelets, warriors guild, cannon, godwars keys,
    barrows, giant lairs, Brutus, teleport KC, summary row),
    ::ca admin command. Content 212 -> 213/577, quests
    70/193. Gaps: Rewards claiming/lamps + Fights/
    DerivedRules + tasks units are slice 2; boss-plugin CA
    units land with their bosses. Not deployed/pushed
    (parent pushes/archives); not live/phone-verified.

126. Phase 131 (Combat Achievements slice 2, `docs/phases/PHASE131_PLAN.md`):
    Rewards + Fights/DerivedRules + tasks units, closing the
    entry. Ghommal/Laidee claim dialogue (variant/conditions/
    hand-over claim, lamp + hilt + Master lucky penny),
    antique lamps via xpreward:open (5k/20 .. 50k/70),
    Master-claimed thrall duration x2; fight tracking from
    first hit either way (dealt/taken/killing blow + prayers/
    Defence-drain credit, idle + history windows) with the
    summary predicates; description-derived rules (29 tasks,
    36 rules on the rev-242 cache leg; 64 fight rules total);
    all nine tasks/ units (Barrows, GiantLairs, KQ, Mole, DKs,
    Vorkath, Sarachnis, Scorpia, KBD — unported bosses'
    rules register as upstream and fire when fought;
    Sarachnis/Scorpia read their boss plugins' NPC
    attributes). New onPlayerDealtDamage hub family + game
    seam + cmd adapter (phase 26/54 precedent). Content
    unchanged 213/577 (same entry), quests 70/193, 6,673
    tests. Gaps: boss-plugin CA units land with their bosses
    (Nex etc.); not deployed/pushed (parent pushes/
    archives); not live/phone-verified.

127. Phase 132 (more quests batch, `docs/phases/PHASE132_PLAN.md`):
    Ten quests ported in three parallel slices: Client of
    Kourend, The Queen of Thieves, The Tale of the
    Righteous, The Depths of Despair (Kourend house chain),
    The Garden of Death, Tears of Guthix, Sheep Herder,
    Hazeel Cult, Observatory Quest, Big Chompy Bird
    Hunting. Dialogue/data transcribed, no verbatim
    imports. Registered quests 68 -> 78; content unchanged
    213/577 (same Quests entry), quests 70 -> 80/193,
    6,705 tests (6,704 pass + known flake
    TestDisconnectSavesMovedPosition re-verified targeted;
    1,535 subtests). Gaps: Tears minigame itself unported;
    no Ferries producer (Veos sailing partially fallback);
    favour varbits untouched; Observatory telescope model
    via EncodeWidgetSetModel; Big Chompy hunt sequence
    lengths fall back without frame data; not deployed/
    pushed (parent pushes/archives); not live/phone-
    verified.

128. Phase 133 (more quests batch 2, `docs/phases/PHASE133_PLAN.md`):
    Ten quests ported in three parallel slices: Bear Your
    Soul, Skippy and the Mogres, Rag and Bone Man II, Vale
    Totems, Troll Romance, Devious Minds, In Search of
    Knowledge, The Ascent of Arceuus, Sleeping Giants,
    Eadgar's Ruse. Dialogue/data transcribed, no verbatim
    imports. Registered quests 78 -> 88; content unchanged
    213/577 (same Quests entry), quests 80 -> 90/193,
    6,737 tests (6,736 pass + known flake
    TestDisconnectSavesMovedPosition re-verified targeted;
    1,535 subtests). Gaps: Vale Totems minigame and
    Giants' Foundry unported (quest seams emitted for
    them); Children of the Sun unported so Vale Totems
    intro refuses in production; tome Read option unbuilt;
    not deployed/pushed (parent pushes/archives); not
    live/phone-verified.

129. Phase 134 (more quests batch 3, `docs/phases/PHASE134_PLAN.md`):
    Ten quests ported: Curse of the Empty Lord, His
    Faithful Servants, The Golem, Daddy's Home, The
    Forsaken Tower, Hand in the Sand, Creature of
    Fenkenstrain, Getting Ahead, A Porcine of Interest,
    Bone Voyage. Dialogue/data transcribed, no verbatim
    imports. Registered quests 88 -> 98; content unchanged
    213/577 (same Quests entry), quests 90 -> 100/193,
    6,744 tests (all pass in one serialized run, no
    flakes; 1,535 subtests). Gaps: no Museum module
    answers museum:get-kudos yet, so Bone Voyage's
    100-Kudos start gate fails closed in production;
    Getting Ahead lair and Porcine cave are owner-only
    spawns on shared tiles, not private areas; Daddy's
    Home lecture songs unreproduced (no session song
    surface); Porcine sharp-weapon check is name-based;
    not deployed/pushed (parent pushes/archives); not
    live/phone-verified.

130. Phase 135 (more quests batch 4, `docs/phases/PHASE135_PLAN.md`):
    Ten quests ported: The Eyes of Glouphrie, Shadows of
    Custodia, Between a Rock..., Fairytale I - Growing
    Pains, Enlightened Journey, Children of the Sun,
    Haunted Mine, Olaf's Quest, Mountain Daughter,
    Eagles' Peak. Plus the Museum plugin (kudos ledger
    max 166, attainable 146; quiz, salvaging, displays,
    Minas reports/lamps) answering museum:get-kudos, so
    Bone Voyage's 100-Kudos gate is reachable. Dialogue/
    data transcribed, no verbatim imports. Registered
    quests 98 -> 108; content 213 -> 214/577 (Museum
    entry), quests 100 -> 110/193, 6,747 tests (6,745
    pass + plugin-list test updated for Museum and known
    flake TestDisconnectSavesMovedPosition, both
    re-verified targeted; 1,535 subtests; race clean
    quests/museum). Gaps: no BalloonTransport producer
    (Enlightened Journey flight stalls at stage 6);
    Shadows rod ground-spawn may duplicate per login;
    Haunted Mine flooded-channel clipping uninstalled;
    eagle transport unported; Minas reports for four
    unported quests fail closed; not deployed/pushed
    (parent pushes/archives); not live/phone-verified.

131. Phase 136 (more quests batch 5, `docs/phases/PHASE136_PLAN.md`):
    Ten quests ported: A Night at the Theatre, At First
    Light, Ribbiting Tale, Meat and Greet, Tai Bwo Wannai
    Trio, My Arm's Big Adventure, Fairytale II - Cure a
    Queen, Rum Deal, Ghosts Ahoy, What Lies Below. Plus
    the FairyRings plugin (dials/travel log, code locks,
    Zanaris rings, ring table cache-read DB 89, gate
    Fairytale II started + stage-40 permission,
    teleport:landed source fairy-ring for diaries).
    Dialogue/data transcribed, no verbatim imports.
    Registered quests 108 -> 118; content 214 -> 215/577
    (FairyRings entry), quests 110 -> 120/193, 6,749
    tests (6,745 pass in ONE full suite + 2 quest-order
    tests updated and re-verified + known flakes
    TestDisconnectSavesMovedPosition/TestEngineTicksAtRate
    re-verified targeted; 1,535 subtests; race clean
    quests/fairyrings/cmd-server). Gaps: Theatre of Blood
    + A Taste of Hope unported (Night start/raid leg fail
    closed); Tai Bwo Wannai Cleanup favour producer absent
    (Murcaily tubers fail closed); fairy coded rings fail
    closed without cache defs; not deployed/pushed
    (parent pushes/archives); not live/phone-verified.

## Next modules, in priority order

1. The engine-systems plan in `CONTENT_MIGRATION_PLAN.md`
   §2 is EXHAUSTED: all 11 milestones are DONE (player
   attributes, chat + commands, object registry +
   interaction, dialogue, timers + areas, NPC drivers +
   combat, shops/trading, interface runtime, clans/social,
   skill handlers + XP, sailing/template regions/sounds).
   Content ports have begun: §3 item 1 (DateMinutes,
   phase 10), item 2 (GracefulOutfit + WornWeights,
   phase 22), item 3 (LumbridgeGuide, phase 23), and item 4
   (SeekingArrows, phase 24) are DONE, and the first skill
   is ported (Woodcutting, phases 32–33 — see
   `docs/phases/PHASE32_PLAN.md` and `docs/phases/PHASE33_PLAN.md`; core loop plus
   all sub-units except the Guild, which needs Tyler's
   `woodcutting-guild.json` import approval), and the
   second skill is ported (Fletching, phase 34 — see
   `docs/phases/PHASE34_PLAN.md`; full skill including the CreationMenu
   seam, live-verified), and the third skill is ported
   (Fishing, phase 35 — see `docs/phases/PHASE35_PLAN.md`; core loop +
   8 of 10 sub-units with the onNpcInteraction seam,
   live-verified in 4 modes; MinnowPlatform, the Gita
   exchange, and the Guild door deferred), and the fourth
   skill is ported (Cooking, phase 36 — see
   `docs/phases/PHASE36_PLAN.md`; full skill — Cookers, Recipes, Wine,
   Churn, SacredEel, LeapingFish, Gnome — live-verified on
   fire/range/wine legs; the `cooking:raw-xp` answerer
   unblocks Phase 35's infernal-harpoon cook at the unit
   level). The next skill is Tyler's pick.
   The first-quest survey
   (phase 25, `QUEST_SURVEY.md`) is also DONE: 5 quests ranked
   with measured evidence, Doric's Quest recommended — Tyler
   picked it, then minutes later instructed to postpone
   quests and finish combat first, so Doric's Quest stays
   picked-but-deferred. Phase 26 landed the first
   finish-combat slice (ranged data, combat styles, onCanAttack,
   spec orb, ranged projectiles, flight divergence, NPC corpse
   removal). Phase 27 landed the second slice (combat spells:
   standard spellbook, MagicOnNpc/MagicOnPlayer/MagicOnItem
   listeners, autocast + spellbook + the spell hub families,
   and the autocast save-split fix). Phase 28 landed the
   third slice (poison/venom + skulls + player-death
   loss/teleport: the poison clock + effect with the
   258-entry data table, the skull system, the death
   kept-items/loss pipeline + five death hub families, all
   live-verified). Phase 29 landed the fourth and last
   finish-combat slice (combat presentation — see
   `docs/phases/PHASE29_PLAN.md`): the NpcAnimationScanner port,
   attack/block/death animations + spot animations at the
   combat call sites, `StartCast` live, ranged launch
   graphics populated, and sound pickers at the call
   sites — all live-verified. Combat is finished as a
   planned engine slice. Phase 30 landed the first
   combat-leftovers slice (see `docs/phases/PHASE30_PLAN.md`):
   WeaponProfiles profile layers, dark-bow second-hit
   delay, exact projectile heights, NPC-with-spell casts
   (engine path open; no producer sets an NPC's cast
   spell), special-attack fire sounds, queued-graphic
   priority, spec-orb sends, deathComponents splitting,
   fightType wired live, the onCanAttack legacy fallback
   removed, and the plugin ammo / crystal-bow charges
   engine part — all live-verified where observable.
   What remains: the gap-14 spellbook residuals
   (Ancients/Lunar/Arceuus, bind/curse/freeze, Vengeance,
   spell-on-object, `ApplyChargeMaxHit`, NPC god drains,
   TeleBlock timer frame, Magic Dart Slayer's-staff rules,
   ElementalStaves, rune pouch, alchemy confirm dialogue);
   `npc-combat-sounds.json` death sounds (import needs
   Tyler's approval); NPC spell selection from NPC combat
   defs; the crystal-bow degradation loop + charge system;
   plugin ammo resolution; `ItemAliases`; the javelin
   weapon-interface seam; and the gap-15 residuals (no
   grave, no live PvP, cure items, RED skull call site,
   keepsEverything, Barrows items, Ironman loot-owner
   rule). Tyler decided 2026-11-17: combat leftovers
   first, then adding all skills.
   After combat, content ports resume piece by piece
   behind the hub per the plan's §3 recommendations and
   only with Tyler's direction. Each phase names which
   piece it ports and what stays unported. The skills
   survey (phase 31, `SKILLS_SURVEY.md`) is DONE:
   29 skill entries measured (393 files, 77,898 lines),
   per-skill require-closure true totals, a lexical
   dependency sweep, a data-file map, a cross-dependency
   map, and the Go skill-engine gaps (NPC-interaction
   family, item-action/item-on-item families,
   spell-on-X/`onSpellCast`, consumable/equipment gates,
   `CreationMenu`, SkillLevelUp feedback, ground-item
   seam + `forceAdd`, `spawnNpc`/`removeNpc`). Ranked
   shortlist of 5, all read in full: 1. BarbarianPyres
   (266 lines, RECOMMENDED — core loop needs no new
   engine system and no data import), 2. BoneAltars
   (269), 3. Ectofuntus (747), 4. Herblore (761),
   5. Fletching (965). Tyler picked Woodcutting as the first
   skill on 2026-11-19 (over the survey's recommended
   BarbarianPyres) and re-confirmed it the same day after a
   conflicting Fletching widget tap — Fletching is NOT
   confirmed as queued next. Phase 32 (2026-11-21,
   `docs/phases/PHASE32_PLAN.md`) ported the Woodcutting core chopping
   loop live-verified, and Phase 33 (2026-11-21,
   `docs/phases/PHASE33_PLAN.md`) finished the skill — all sub-units
   except the Guild (EntTrunk, ThickVines, Shrine,
   ClueNests, CrystalAxe, InfernalAxe), with the
   `onNpcClick` + `onItemOnItem` hub families and the NPC
   remains-delay + transform seams built as part of it.
   What remains of Woodcutting is the Guild, which needs
   Tyler's approval to import `woodcutting-guild.json`
   (asked 2026-11-20, awaiting his answer); the next skill
   after that is Tyler's pick — Fletching is NOT confirmed
   as queued. The `item:operated` emit and `subOption`
   fill-in and the SkillLevelUp emitter are still NOT
   STARTED.
   Residual engine gaps named in this document (the
   `viewedArea` object-sync term, the `sceneTile`
   root-location term, camera state, `VarManager`,
   destroy-hook splicing) are fixed only when a content
   piece needs them, grounded in TS first.
2. The surviving pre-existing map/routing findings (gap 11:
   far-WALK, and the phase-27 projectile-line obstacle) stay
   out of scope until TS/cache grounding exists for a fix.
   The y=3521–3522 wall leg is RESOLVED in phase 40 (it is
   the Wilderness Ditch).
3. HTTP extras (`ContentApi`, `/regions` — `GatewayTarget`
   DONE in phase 37), then WebRTC (needs a Go stack + relay port) if required.

Phase 138 (2026-12-24, `docs/phases/PHASE138_PLAN.md`) — Smalls batch:
Collection Log (cache-read tabs/categories, 125 categories /
1,738 items rev-242, obtain/count/slots/open answered,
npc-drops + reward-shop hooks, interface 621/908),
Cerberus (3 arenas, triple/souls/lava, winch/Key Master,
kill count + Slayer XP), Tears of Guthix minigame (Juna
eligibility/stories, streams, drink rewards, quest-goal
run seam), Eagle transport (hub flights, eyries, vine/
boulder). Content 215 -> 219/577, quests 120/193
unchanged. Phase 137 partial quest work remains
uncommitted and untouched. Full suite as actually ran in
this tree (Phase 137 partial tests present): 109 packages,
6,830 top-level + 1,535 subtests pass, 0 fail
(~/workspace/phase138-tests.log). Named gaps: Pegasian
boots infusion unported (separate entry), echo-boss:entry
no consumer, Tears drink XP tenth truncates, eagle
boulder re-clip startup-only, none live/phone-verified.

Phase 139 (2026-12-24, `docs/phases/PHASE139_UPSTREAM_PLAN.md`) — Upstream
delta batch 1 (Tyler: upstream before Castle Wars; census
~/workspace/upstream-delta-census-2026-12-24.md, denominator
577 -> 685): 21 new entries in internal/content/upstreamdelta —
SalveAmulet, MagicShortbowScroll, Ectoplasmator,
NecklaceOfFaith, MagicFang, ScalyBlueDragonhide, DyeMixing,
Karim, Zogres, Pellem, KourendTalismanDrops,
KillCountMessages, GrimstoneDungeon, CrombwickManor,
RecoilImmunity, FlatArmour, FarmingShed, SpellbookSublist,
StreakInfo, BeautifulScenery, KourendWoodland. Data
transcribed/cache-read, no verbatim imports. Content
219 -> 240/685, quests 120/193 unchanged (stopped).
Phase 137 partial quest work and Castle Wars plan untouched.
Remaining delta: ~88 new entries, 5 new quests, 269 changed
entries triage, engine/protocol selective sync; Castle Wars
after upstream batches.

Phase 140 (2026-12-24, `docs/phases/PHASE140_PLAN.md`) — Upstream
delta batch 2: 20 smallest remaining new entries (mode
systems + admin editors skipped) in
internal/content/upstreamdelta batch2_a/b/c — RottenPotato,
ItemInspects, MeiyerditchTattyNote, CalcifiedMoth,
ZurielsStaff, BurningClaws, TeleportSpheres,
WarningScreens, AldarinCauldron, DairyBuffalo,
MuseumEntrance, ZanarisMarket, FossilBoneMachine,
DarkmeyerWall, ShadowSpiders, Amrod, CommemorativePlaques,
CrystalSaw, CandleSeller, Alpaca. Wiring: batch2c defs,
batch2b members flag, batch2a region/online-players seams;
plugin-list tests updated (F2P +4, members +20). Data
transcribed/cache-read, no verbatim imports. Content
240 -> 260/685, quests 120/193 unchanged (stopped).
Phase 137 partial + Castle Wars plan untouched. Full suite
as actually ran in this tree (Phase 137 partial tests
present): 109 packages, 6,893 top-level + 1,535 subtests
pass, 1 known flake TestEngineTicksAtRate re-verified
passing targeted (~/workspace/phase140-tests.log). Named
gaps: fail-closed emits (random-events, party-room,
construction:random-house/level-boost, combat:burn,
league tasks), warning-screen legacy migration partial,
Darkmeyer climbs not in agility data, none
live/phone-verified. Remaining delta: ~68 new entries,
5 new quests, 269 changed triage, engine/protocol
selective; Castle Wars after upstream batches.

Phase 141 (2026-12-24, `docs/phases/PHASE141_PLAN.md`) — Upstream
delta batch 3: 20 next smallest new entries (mode systems,
admin editors, KnightWaves, GroupStorage,
AccountManagement, LeechfinFishing skipped) in
internal/content/upstreamdelta batch3_a/b/c —
NightmareStaffOrbs, CombinationRunes, NoxiousHalberd,
GuardianBoots, DragonHunterLance, RiteOfVileTransference,
LithkrenVaultNotes, KaruulmSlayerDungeon, MessageScrolls,
LockedDoors, KillerwattPlane, PineapplePlant, BirdBath,
MonkeySpeak, AliLeafletDropper, PopoutPanel, BankTutorial,
Catablepon, Peter, Drakes. Wiring: batch3c defs;
plugin-list tests updated (F2P +7, members +20). Data
transcribed/cache-read, no verbatim imports. Content
260 -> 280/685, quests 120/193 unchanged (stopped).
Phase 137 partial + Castle Wars plan untouched. Full
suite as actually ran in this tree (Phase 137 partial
tests present): 110 packages, 6,921 top-level + 1,535
subtests pass, 0 fail (~/workspace/phase141-tests.log).
Named gaps: standard-book item spells don't emit magic:spell-cost
(combination runes don't pay there), Death Charge doesn't
read the rite upgrade, Harmonised staff dismantle +
Lithkren book Read unported, MessageScrolls approach-range,
BankTutorial ScreenHighlight legs partial, Catablepon
curse-rule seam absent, bird-bath:drank no listener, none
live/phone-verified. Remaining delta: ~48 new entries,
5 new quests, 269 changed triage, engine/protocol
selective; Castle Wars after upstream batches.

Phase 142 (2026-12-24, `docs/phases/PHASE142_PLAN.md`) — Upstream
delta batch 4: 20 next smallest new entries (mode systems,
admin editors, KnightWaves, GroupStorage,
AccountManagement, LeechfinFishing skipped) in
internal/content/upstreamdelta batch4_a/b/c —
SailorsAmulet, QuartzSceptres, Fishbowl,
TeleportAnchoringScroll, TwinflameStaff, BasaltTeleports,
FireOfEternalLight, BabaYagasHouse, MuseumCamp,
CharredIsland, CustomAnimations, Bellshroom,
DorgeshKaanTrain, NpcContact, KillLog, WizardJalarast,
Disease, ElunedEnchant, BasiliskKnights, CivilianCats.
Wiring: batch4a/b/c defs, batch4a/b region, batch4b npcs;
plugin-list tests updated (F2P +1 CustomAnimations,
members +20). Data transcribed/cache-read, no verbatim
imports. Content 280 -> 300/685, quests 120/193 unchanged
(stopped). Phase 137 partial + Castle Wars plan untouched.
Full suite as actually ran in this tree (Phase 137 partial
tests present): 110 packages, 6,947 top-level + 1,535
subtests pass, 1 known flake TestDisconnectSavesMovedPosition
re-verified passing targeted x3 (~/workspace/phase142-tests.log).
Named gaps: ElementalSpells/SmokeStaves unported (Twinflame
weakness bonus inert), lunar NpcContact menu double-open,
Splitbark Talk-to shadows WizardJalarast transcript,
CustomAnimations no cache seq overlay/frame-map source,
Disease splats omitted, Basilisk melee wall check absent,
CivilianCats Pets definitions fallback, none
live/phone-verified. Remaining delta: ~28 new entries,
5 new quests, 269 changed triage, engine/protocol
selective; Castle Wars after upstream batches.

Phase 143 (2026-12-24, `docs/phases/PHASE143_PLAN.md`) — Upstream
delta batch 5: 14 next smallest remaining new entries
(mode systems, admin editors, KnightWaves, GroupStorage,
AccountManagement, LeechfinFishing skipped) in
internal/content/upstreamdelta batch5_a/b/c — Imps,
BryophytasStaff, PrifddinasRabbit, Nechryael, EtchedFangs,
EnchantedValley, DistantWorld, RespawnPoints,
TarSwampMushroom, WaterbirthPressureDoors, Taxidermist,
VikingShouters, BankSettings (incl. DepositLocks +
PotionStorage sub-units), Barlak. Wiring: batch5b/c defs +
members flags, batch5a/b/c region/players/npcs, batch5b
npc-spawn index (godwarswiring), batch5c transcript record
(questwiring); plugin-list tests updated (F2P +5, members
+14). Data transcribed/cache-read, no verbatim imports.
Content 300 -> 314/685, quests 120/193 unchanged
(stopped). Phase 137 partial + Castle Wars plan untouched.
Build/vet/gofmt + CGO-free clean; race clean batch5.
Full suite as actually ran in this tree (Phase 137 partial
tests present): 110 packages, 6,985 top-level + 1,535
subtests pass, 0 fail (~/workspace/phase143-tests.log).
Named gaps: DepositLocks bulk-deposit skip inert (core
CanBankItemEvent lacks container/slot), no emitters for
combat:magic-defence-roll / can-resurrect-thrall /
can-examine-npc (rabbit handlers inert), league:near-bank
unanswered (rupture combine refuses), TarSwamp logout hold
unwired, jewellery respawn reads default directly, none
live/phone-verified. Remaining delta: 14 new entries
(ShiloFurnace, NpcChatter, Vineyard, Hydras + 10 skipped
systems/editors), 5 new quests, 269 changed triage,
engine/protocol selective; Castle Wars after upstream
batches.

Phase 144 (2026-12-24, `docs/phases/PHASE144_PLAN.md`) — Upstream
delta batch 6: last 4 small new entries in
internal/content/upstreamdelta batch6_a/b — ShiloFurnace
(coffer fee/menu, elite Karamja free), NpcChatter
(captured-chatter engine; skip tables transcribed,
document read at runtime from
data/definitions/npc-captured-chatter.json, not placed —
verbatim import needs Tyler approval, fails closed
without it), Vineyard (barrel/pick/payment), Hydras
(style-switch + acid-pool special). Wiring: batch6a/b
defs, chatter active-NPC/location seams, hydra viewers;
plugin-list tests updated (F2P +1 NpcChatter, members
+4). Data transcribed/cache-read, no verbatim imports.
Content 314 -> 318/685, quests 120/193 unchanged
(stopped). Phase 137 partial + Castle Wars plan untouched.
Build/vet/gofmt + CGO-free arm64 clean; race clean
upstreamdelta + cmd/server. Full suite as actually ran
in this tree (Phase 137 partial tests present):
110 packages, 7,009 top-level + 1,535 subtests pass,
0 fail (~/workspace/phase144-tests.log). Named gaps:
item-on-furnace fee gate is a main hook (no before-form
OnItemOnObject; earlier handler can bypass), chatter
document unplaced (above), vineyard full-pack payment
lost without ground manager, hydra status-apply typed
payload only, none live/phone-verified. Remaining
delta: 10 skipped systems/editors (modes x3, KnightWaves,
LeechfinFishing, GroupStorage, AccountManagement,
editors x3), 5 new quests, 269 changed triage,
engine/protocol selective; Castle Wars after upstream
batches.

Phase 145 (2026-12-25, `docs/phases/PHASE145_PLAN.md`) — Upstream
remaining systems batch (Tyler: keep going with
upstream): 7 of the 10 skipped entries in
internal/content/upstreamdelta batch7_a/b/c —
KnightWaves (8-knight room, melee-only/no-Prayer,
drains, safe death, Chivalry/Piety varbit, Camelot
respawn grant; inert until King's Ransom lands,
fail-closed as upstream), EchoBosses (14 roles
cache-resolved, claim/validate/configure/completed/
release sessions, uniques with 2x guarantee, PB/
killcount varbits; inert until LeagueMode sets
league:type and boss adapters claim), LeechfinFishing
(cut 20 Cooking XP + 1/3 blood sac per tick, squeeze
50 sacs + vial, Eat refusal), CustomSprites
(/api/sprites + login-screen), GroundItemsEditor
(map-editor ground_items definition source wired in
definitionwiring), MapEditorCommands (::reloadmap
owner, pack lookup; reloader seam unwired, fail
closed), AccountManagement (interface 109 tabs,
persisted varbit 10060). Wiring: batch7a/b/c defs,
ground-items source; plugin-list tests F2P +4,
members +7 (325 active). Data transcribed/cache-read,
no verbatim imports. Content 318 -> 325/685, quests
120/193 unchanged (stopped). Phase 137 partial +
Castle Wars plan untouched. Build/vet/gofmt +
CGO-free arm64 clean; race clean upstreamdelta +
cmd/server. Full suite as actually ran in this tree
(Phase 137 partial tests present): 110 packages,
7,046 top-level + 1,537 subtests pass, 0 fail
(~/workspace/phase145-tests.log). Named gaps:
KnightWaves/EchoBosses inert behind unported
King's Ransom/LeagueMode (above), prayerunlocks
triage pending, Echo models/recolours no sync seam,
no onWalkRoute (cutting stops on move/logout),
::reloadmap reloader unwired, none live/phone-
verified. Remaining delta: 3 systems (GroupIronman
2,447, GroupStorage 996, DeadmanMode 178), 5 new
quests, 269 changed triage, engine/protocol
selective; Castle Wars after upstream.

Phase 146 (2026-12-25, `docs/phases/PHASE146_PLAN.md`) — WorldAdmin
LostCity save import (Tyler ordered, before Castle
Wars): Players tab form (file, username prefilled from
filename, fresh local password, overwrite checkbox) +
POST /api/players/import-lostcity (token + origin;
existing save without overwrite 409, online player
409). Converter internal/persist/lostcity.go parses
the binary .sav (magic 0x2004, version <=7, CRC32
trailer, fail-closed bounds/caps; v<5 inventories
rejected, no size in file): skills identity-mapped
0-17 + Runecraft 20 (18/19 placeholders dropped),
position/run energy/appearance mapped, inv 93/worn
94/bank 95 (+size fallback, other containers dropped
with warnings), varps/playtime/chat modes preserved
raw under lostcity:* attributes (quest mapping not
invented), item ids as-is. File carries no
credentials: fresh password hashed, rights/donator
reset. Content 325/685, quests 120/193 unchanged.
Phase 137 partial + Castle Wars plan untouched.
Build/vet/gofmt + CGO-free arm64 clean; race clean
persist + worldadmin. Full suite as actually ran in
this tree (Phase 137 partial tests present): 110
packages, 7,050 top-level + 1,537 subtests pass, 0
fail (~/workspace/phase146-tests.log). Named gaps:
quest-progress varps unmapped, 2004 item/identkit ids
untranslated, friends/ignores not in .sav, none
live/phone-verified (server down).

Phase 147 (2026-12-25, `docs/phases/PHASE147_PLAN.md`) — Upstream
remaining systems (Tyler: keep going with upstream;
Castle Wars after): last 3 of the 10 skipped entries
in internal/content/upstreamdelta batch8_a/b/c —
GroupIronman (all 20 units: variants/hardcore/
leaving+wipe/unranked/wealth caps/restrictions/pvm/
unlocks 80->200/chat/::gim/node/armour/tab/settings/
recruiting/houses/store; inert until Ironman lands,
ironman:mode unanswered, Grouping snapshot predates
delta fields, fail-closed), GroupStorage (store/
session lock/access/items/view/buttons, shared_bank
724/725; shut until Ironman + Grouping ironman/
leaving fields land), DeadmanMode (world-type
condition live, preparation locks XP/PvP/stats/
presets, 12h protection + Doomsayer; no deadman
profile seam in persist, enabling config locks
everyone until profile wiring lands). Wiring:
batch8a/b/c defs, batch8b members flag, batch8a/b
online players; plugin-list tests F2P +2, members
+3 (328 active). Data transcribed/cache-read, no
verbatim imports. Content 325 -> 328/685, quests
120/193 unchanged (stopped). Phase 137 partial +
Castle Wars plan untouched. Build/vet/gofmt +
CGO-free arm64 clean; race clean upstreamdelta.
Full suite as actually ran in this tree (Phase 137
partial tests present): 109 packages ok, 7,094
top-level + 1,537 subtests pass, 1 known flake
TestEngineTicksAtRate re-verified passing targeted
x3 (~/workspace/phase147-tests.log). New-entry
upstream delta done. Remaining: 5 new quests
(stopped), 269 changed-entry triage, engine/
protocol selective sync; Castle Wars next.

Phase 148 (2026-12-25, `docs/phases/PHASE148_PLAN.md`) — Castle Wars
slice 1 (Tyler queued; upstream new entries done):
internal/content/castlewars (data/lobby/register/game/
flags) — lobby portals Sara/Zam/Guthix balance, entry
refusals (cape/food via consumables.IsFoodItem seam/
team-full/running), waiting rooms + exit portals, team
colours, waiting/status overlays; 120s countdown (cancel
if side empties), 20-min game, rewards 15-min minimum
tickets 3/2/1/1/2, lobby return + cleanup; multi, no
friendly fire/teleport, safe death respawn, login-inside
to lobby, spawn idle eject; flags take/score/return/
dropped pickup/drop on death-leave-unequip/stepping-
stone/hint arrow/take-from hold. Emits castlewars:*
+ minigame:points fail-closed. Wiring: plugin import +
SetFoodChecker; plugin-list members +1 (329 active).
Data transcribed/cache-read, no verbatim imports.
Content 328 -> 329/685, quests 120/193 unchanged
(stopped). Phase 137 partial untouched. Build/vet/
gofmt + CGO-free arm64 clean; race clean castlewars.
Full suite as actually ran in this tree (Phase 137
partial tests present): 110 packages ok, 7,113
top-level + 1,537 subtests pass, 1 known flake
TestDisconnectSavesMovedPosition re-verified targeted
x3 (~/workspace/phase148-tests.log). Slice 2 next:
doors/tunnels/catapults/barricades/explosives/ropes/
navigation/supplies/bandages/bracelet/cloaks/shop/
scoreboard/settings/god-form; slice 3 bots. Gaps:
bracelet spend, tunnel flag-drop tiles, ground sweep,
take-from clipping, smartMove teleport; none
live/phone-verified (server down).

Phase 149 (2026-12-25, `docs/phases/PHASE149_PLAN.md`) — Castle Wars
slice 2 full (Tyler tapped roll now): mechanics
(doors batter/break/repair + side-door pick/lock,
tunnels mine/collapse/crush, catapults aim/fire/splash/
break/repair, barricades place/burn/extinguish/blow-up
cap via barricadeLimit, explosives drop, ropes,
navigation climbs/trapdoors/barriers/stepping stones,
reset rebuild) + supplies/meta (supply tables, pouch +
rune bypass, brew, bandages, cloak surrender, bracelet
charges/degrade/+20% vs carrier, Lanthus reward shop +
plaudits, scoreboard persisted, settings, practice
tools for slice-3 bots, god-form transformation).
Wiring: SetDefinitions/SetMembersWorld; tunnel flag-drop
tile consulted; slice-1 Disable-XP prompt callback bug
fixed. Data transcribed/cache-read, no verbatim imports.
Content 329/685 unchanged (entry counted slice 1),
quests 120/193 (stopped). Phase 137 partial untouched.
Build/vet/gofmt + CGO-free arm64 clean; race clean
castlewars. Full suite as actually ran (Phase 137
partial tests present): 110 packages ok, 7,146
top-level + 1,537 subtests pass, 1 known flake
TestDisconnectSavesMovedPosition re-verified targeted
x3 (~/workspace/phase149-tests.log). Gaps: spotanim/
catapult digit models no sender, barricades don't block
movement/projectiles, shove/ammo-permission emitters
absent, practice bots slice 3, none live/phone-verified
(server down).

Phase 151 (2026-12-25, `docs/phases/PHASE151_PLAN.md`) — Castle Wars
bots slice 3 (Tyler queued): 10 roles (attacker/flag/
guard/doorman/side-doorman/archer/mage/catapult +
practice scorer/defender) with upstream selector
priorities, transcribed route tables + runner (walk/
climb/barrier/stones/door, stuck timeout), flag cycle/
escort/guard return/doorman close+relock/battlements/
catapult cluster fire/bandage stock+heal, practice
tools driven. Seeding: seedBots dev config (3 bots),
Lanthus practice Join populates role mix 12/6/5/1/1/2/2/1
per teamSize/opponent settings (CWBotS/Z names), 15s
bot countdown, waiting-room gear/wander, no-humans
release, endcw owner command. Loadout: transcribed
role gear + tier stat bands, exact practice sets;
upstream generated PvP preset parity absent (named
gap). Wiring: SetBotSeams spawn/despawn/players +
item definitions threaded. Data transcribed, no
verbatim imports. Content 329/685 unchanged, quests
120/193 (stopped). Phase 137 partial untouched.
Build/vet/gofmt + CGO-free arm64 clean; race clean
castlewars. Full suite as actually ran (Phase 137
partial tests present): 110 packages ok, 7,200
top-level + 1,538 subtests pass, 1 known flake
TestDisconnectSavesMovedPosition re-verified targeted
x3 (~/workspace/phase151-tests.log). Gaps: preset
parity, flag back folds into out, supply stocking
direct in respawn, canEngage LOS fails open unwired,
roster admin deploy unported, none live/phone-verified
(server down).

Phase 152 (2026-12-27, `docs/phases/PHASE152_PLAN.md`) — More quests
(Tyler resumed quests): finished the parked Phase 137 batch —
A Ruff Situation, Elemental Workshop II, Spirits of the Elid,
Scrambled!, Zogre Flesh Eaters, Grim Tales, Throne of
Miscellania, Ethically Acquired Antiquities, Making Friends
with My Arm, Making History, wired in quests.go with worker
tests. Data transcribed/cache-read, no verbatim imports.
Content 329/685 unchanged, quests 120 -> 130/193.
Build/vet/gofmt + CGO-free arm64 clean; race clean quests.
ONE full suite as actually ran: 110 packages ok, 7,200
top-level + 1,538 subtests pass, sole failure known flake
TestDisconnectSavesMovedPosition re-verified targeted x3
(~/workspace/phase152-tests.log). Gaps: A Ruff Situation
post-quest Puppies submodule unported; EW II pipe interface
server-side approximation; Throne Managing Miscellania system
absent; Zogre cutscene not played; none live/phone-verified
(server down).

Phase 153 (2026-12-27, `docs/phases/PHASE153_PLAN.md`) — More quests batch:
Family Pest, The Frozen Door, Prying Times, Current Affairs,
Tower of Life, The Slug Menace, A Soul's Bane, Animal Magnetism,
The Writing's on the Wall, Shades of Mort'ton, wired in quests.go
(Family Pest before Family Crest, Shield of Arrav still last)
with worker tests. Data transcribed/cache-read, no verbatim
imports. Content 329/685 unchanged, quests 130 -> 140/193
(registered 128 -> 138). Build/vet/gofmt + CGO-free arm64 clean;
race clean quests + cmd/server. ONE full suite as actually ran:
111 packages ok, 7,217 top-level + 1,538 subtests pass, 0 fail
(~/workspace/phase153-tests.log). Gaps: Family Pest transcript
page missing from Go dialogue data (data refresh is a verbatim
import, Tyler's call) so its dialogue fails closed; Pandemonium
unported gates Prying Times/Current Affairs starts; Nex seams
fail-closed for Frozen Door; Shades pyre minigame absent so
stages 75/80 unreachable via pyres; none live/phone-verified
(server down).

Phase 160 (2026-12-27, `docs/phases/PHASE160_PLAN.md`) — Go gateway G6
HTTP extras (finish gateway G0-G6): /api/custom-items,
custom-models[/<id>], item-alchemy, league-content
(plain-world {league:null,datasets:[]}), multi-combat
bounds, plus /regions list/.terrain/.pack wired into the
session handler (jav_config/worldlist Phase 37, ContentApi
registry/world-info/interfaces Phase 88 already landed).
Transcribed, no verbatim imports. Content 329/685, quests
140/193 unchanged. Build/vet/gofmt + CGO-free arm64 clean;
race clean cmd/server extras. ONE full suite as actually
ran: 116 packages ok, 7,420 top-level + 1,553 subtests
pass, sole failure known flake
TestDisconnectSavesMovedPosition re-verified targeted x3
(~/workspace/phase160-tests.log). Gaps: custom-models
empty (no Go model pipeline), league rows absent (no
league mode), cache-editor/world editor resources
dev-only unported, LoginBroker deferred per survey;
none live/phone-verified (server down, gateway opt-in
GATEWAY_PORT, Java sidecar stays working path).

Phase 161 (2026-12-27, `docs/phases/PHASE161_PLAN.md`) — More quests
batch: Twilight's Promise, Death to the Dorgeshuun, Royal
Trouble, Icthlarin's Little Helper, Enakhra's Lament, Garden
of Tranquillity, Cold War, Watchtower, Pandemonium, The Feud,
wired in quests.go (Shield of Arrav still last) with worker
tests. Data transcribed/cache-read, no verbatim imports.
Content 329/685 unchanged, quests 140 -> 150/193 (registered
138 -> 148). Build/vet/gofmt + CGO-free arm64 clean; race
clean quests. ONE full suite as actually ran: 116 packages
ok, 7,454 top-level + 1,553 subtests pass, sole failure known
flake TestDisconnectSavesMovedPosition re-verified targeted
x3 (~/workspace/phase161-tests.log). Gaps: no QuestScenes
instance engine (scenes play shared-world owner-only);
Pandemonium sailing seams fail-closed/approximate;
Enakhra spell puzzles resolve on magic hit (no spell-on-NPC
hook); Cold War no transmog; Icthlarin pyramid/traps not
simulated; none live/phone-verified (server down).

Phase 163 (2026-12-27, `docs/phases/PHASE163_PLAN.md`) — More quests
batch: Darkness of Hallowvale, Hopespear's Will, Mudfoot's
Big Adventure, Roving Elves, Mourning's End Part II, The
Heart of Darkness, Regicide, Curse of Arrav, Contact!,
Dream Mentor, wired in quests.go (Shield of Arrav still
last) with worker tests. Data transcribed/cache-read, no
verbatim imports beyond approved data refresh. Content
329/685 unchanged, quests 150 -> 160/193 (registered
148 -> 158). Build/vet/gofmt + CGO-free arm64 clean; race
clean quests. ONE full suite as actually ran: 117 packages
ok, 7,474 top-level + 1,553 subtests pass, 0 fail
(~/workspace/phase163-tests.log). Gaps: Darkness rooftop
route/cutscenes approximated; Mudfoot warrior damage-zeroing
unimplemented; Heart of Darkness letter-chest wheel code
may soft-lock trial 1 (no db-row seam), Amoxliatl fight
fail-closed; ME2 light-mirror not simulated; Regicide
Underground Pass unported; Curse of Arrav two anti-softlock
deviations; none live/phone-verified (server down).

Phase 164 (2026-12-27, `docs/phases/PHASE164_PLAN.md`) — More quests
batch: A Tail of Two Cats, The Red Reef, Swan Song,
Ratcatchers, King's Ransom, Mourning's End Part I,
Troubled Tortugans, Another Slice of H.A.M., Defender of
Varrock, Forgettable Tale of a Drunken Dwarf (Barcrawl
already ported; substituted), wired in quests.go (Shield
of Arrav still last) with worker tests. Data transcribed/
cache-read, no verbatim imports beyond approved data
refresh. Content 329/685 unchanged, quests 160 -> 170/193
(registered 158 -> 168). Build/vet/gofmt + CGO-free arm64
clean; race clean quests. ONE full suite as actually ran:
116 packages ok, 7,487 top-level + 1,553 subtests pass,
sole failure known flake TestDisconnectSavesMovedPosition
re-verified targeted x3 (~/workspace/phase164-tests.log).
Gaps: Red Reef sailing static-ship seam unanswered;
Ratcatchers pets/King's Ransom Knight Waves fail-closed;
HAM ancient-mace special unregistered (showdown gate
fails closed); Forgettable Tale Giant Dwarf prerequisite
unregistered (start refuses); none live/phone-verified
(server down).

Phase 165 (2026-12-27, `docs/phases/PHASE165_PLAN.md`) — More quests
batch: While Guthix Sleeps, The Great Brain Robbery, Fallen
From Grace, Underground Pass, A Taste of Hope, The Fremennik
Isles, One Small Favour, The Path of Glouphrie, Death on the
Isle, The Giant Dwarf, wired in quests.go (Shield of Arrav
still last) with worker tests. Data transcribed/cache-read, no
verbatim imports beyond approved data refresh. Content 329/685
unchanged, quests 170 -> 180/193 (registered 168 -> 178).
Build/vet/gofmt + CGO-free arm64 clean; race clean quests.
ONE full suite as actually ran: 117 packages ok, 7,500
top-level + 1,553 subtests pass, 0 fail
(~/workspace/phase165-tests.log). Gaps: Great Brain Robbery
RFD prerequisite fail-closed (RFD unported); Underground Pass
route table not imported (route landings fail closed); Fallen
From Grace lock UIs absent (unlock on click); Fremennik Isles
stump-shield producer absent; none live/phone-verified
(server down).

Phase 166 (2026-12-27, `docs/phases/PHASE166_PLAN.md`) — Final quests
batch part 1: census found 20 upstream quests remain (193
denominator predates newer upstream quests; CowbellAmulet is
an item module), split smallest 10 now / 10 next. Crab Quest,
Land of the Goblins, Perilous Moons, Legends' Quest, Beneath
Cursed Sands, Monkey Madness II, Secrets of the North, Cabin
Fever, The Fremennik Exiles, Lunar Diplomacy, wired in
quests.go (Shield of Arrav still last) with worker tests.
Data transcribed/cache-read, no verbatim imports beyond
approved data refresh. Content 329/685 unchanged, quests
180 -> 190/193 (registered 178 -> 188). Build/vet/gofmt +
CGO-free arm64 clean; race clean quests. ONE full suite as
actually ran (first attempt SIGTERM-interrupted, void, rerun
serialized): 117 packages ok, 7,512 top-level + 1,553
subtests pass, 0 fail (~/workspace/phase166-tests.log).
Gaps: private instances/cutscene choreography approximated
or transcript-only with anti-softlock fallbacks; MM2 Glough
instance/specials unported; Perilous Moons camp scenery
absent; Cabin Fever static ships; none live/phone-verified
(server down). Remaining 10: A Kingdom Divided, Dragon
Slayer II, The Final Dawn, Shadow of the Storm, Temple of
the Eye, Recipe for Disaster, Sins of the Father, Song of
the Elves, The Blood Moon Rises, Desert Treasure II.

Phase 167 (2026-12-27) — Documentation: README rewritten to current
state (content 329/685, quests 190/193, gateway opt-in, ~1.2M LOC);
docs/architecture.md, docs/gateway.md, docs/running.md added;
PORT_STATUS header refreshed; 164 tracked PHASE*_PLAN.md files moved
to docs/phases/ via git mv with references updated in PORT_STATUS.md
and CONTENT_MIGRATION_PLAN.md (Go source comments still name plan
files by basename). GATEWAY_SURVEY.md and untracked PHASE139_PLAN.md
left in place. Build/vet clean. ONE full suite as actually ran:
117 packages ok, 7,512 top-level + 1,553 subtests pass, 0 fail
(~/workspace/phase167-tests.log).

Phase 169 (2026-12-27) — Finish quests batch 1 of final 10: A
Kingdom Divided, Dragon Slayer II, The Final Dawn, Shadow of
the Storm (registered before The Golem, as upstream), Temple
of the Eye, wired in quests.go (Shield of Arrav still last)
with worker tests. Data transcribed/cache-read, no verbatim
imports beyond approved data refresh. Content 329/685
unchanged, quests 190 -> 195/193 (registered 188 -> 193;
denominator stale). Build/vet/gofmt + CGO-free arm64 clean;
race clean quests. ONE full suite as actually ran: 118
packages ok, 7,548 top-level + 1,553 subtests pass, 0 fail
(~/workspace/phase169-tests.log). Gaps: instances/cutscenes
approximated with anti-softlock fallbacks; Temple of the Eye
template-squares JSON not imported (real squares, owner-only
NPCs); Shadow tome pages summary text (JSON not imported);
Final Dawn chest lockpick fail-open; DS2 XP gated on
experience option; none live/phone-verified (server down).
Remaining 5: Recipe for Disaster, Sins of the Father, Song
of the Elves, The Blood Moon Rises, Desert Treasure II.

Phase 171 (2026-12-28) — WorldAdmin system monitor (Tyler):
new Monitor tab + token-gated GET /api/monitor. Real data:
process/system CPU % (between-polls delta from /proc, first poll
null), load averages, process RSS/peak + Go heap/GC, system
RAM/swap, goroutines/threads, process uptime, players/bots,
NPCs/tasks, tick rate/avg/max/drift/budget/top phases (existing
ServerPerf via new nil-safe Seams.Monitor, tick-marshaled), and
gateway enabled/port/connections/JS5/sessions/total logins
(new process-wide atomic counters in gatewaywiring). Panel:
phone-friendly card grid, usage bars, CPU/tick sparklines,
2s auto-refresh while tab visible; panel.js ?v=3. /proc fields
null off Linux. Phase 170 final-quests files left uncommitted
in tree; verification in clean worktree at e824b3d + this phase:
build/vet/gofmt clean, CGO-free arm64 build clean, race clean
worldadmin, panel.js node --check clean. ONE full suite as
actually ran (~/workspace/phase171-tests.log): 117 packages ok
+ internal/game FAIL on known flake TestEngineTicksAtRate
(re-verified passing targeted x3), 7,548 top-level + 1,553
subtests pass. Live smoke (no-cache, memory saves): monitor
returned real values — RSS ~646 MiB at boot, tick avg ~2.0ms
of 600ms, 900 NPCs, CPU delta on second poll, unauth refused.
Not phone-verified (server down).

Phase 175 (2026-12-28) — Multiworld (Tyler: "implement
multiworld"): census in docs/phases/PHASE175_PLAN.md, guide in
docs/multiworld.md. One process per world + shared saves +
optional login server, all opt-in (single-world default
unchanged). worlds.json registry (id/name/activity/host/
gamePort/gatewayPort/members/flags/location); --world-id/
--worlds/--shared-saves flags + WORLD_ID/WORLDS_FILE/
SHARED_SAVES_DIR env; jav_config/worldlist advertise all worlds
(param=12 = self), /api/worlds JSON with heartbeat population/
online; --login-server serves only jav_config/worldlist/
api/worlds/healthz. Shared dir holds accounts/display-names/
punishments/characters/players.sqlite; accounts+display-names
cross-process file lock + reload (structural) and
reload-on-change (reads), punishments reload-on-change,
last-played dirty merge. Account lease in <shared>/leases held
login->disconnect: same account on another world gets
already-online; crashed world frees after ~45s. Heartbeat
10s to <shared>/worlds, stale >30s offline. Routing limit:
worldlist has no port and GAMELOGIN no world id, so RuneLite
routes by world host (distinct IPs same-host, or per-world
gateway port in client config); browser uses gamePort from
/api/worlds. Not yet: cross-world chat/friends/PM, world
hopping, shared GE. Phase 170 quest files left uncommitted;
verification in clean worktree at 9e6f6e6 + this phase:
build/vet/gofmt clean, CGO-free arm64 build clean, race clean
multiworld/persist/session, live smoke login-server + 2
no-cache worlds sharing saves (both online via heartbeat, w2
jav_config param=12=2, worldlist 2 worlds). ONE full suite as
actually ran (~/workspace/phase175-tests.log; first run
restart-interrupted and void, rerun in full): exit 0, 119
packages ok, 7,568 top-level + 1,567 subtests pass, 0 fail.

Phase 184 (2027-01-01) — Final 5 quests, resumed from the
paused Phase 170/184 partials at Tyler's queue: Recipe for
Disaster, Sins of the Father, Song of the Elves, The Blood
Moon Rises, Desert Treasure II registered (193 -> 198/198,
all upstream quests; standing catalogue count 200 stale),
plus DrakansMedallion so the Sins Darkmeyer teleport reward
is reachable (content 329 -> 330/685). Census in
docs/phases/PHASE184_PLAN.md. Named gaps stand in each file
header: instanced set pieces (DT2 chapters, Song/Blood
PrivateAreas, Sins cutscenes) compressed to transcript
progression + spawned/world bosses; RFD pets/swamp
producers missing (handlers inert), no onCanSpawnNpc;
medallion worn/submenu clicks need live verification.
Transcribed/cache-read, no verbatim imports. Verification:
build/vet/gofmt clean, CGO-free build clean, race clean
quests+drakansmedallion, ONE full suite -p 1 as actually ran
(~/workspace/phase184-tests.log): exit 0, 125 packages ok,
7,658 top-level pass, 0 fail. Not live/phone-verified.

Phase 185 (2027-01-01, `docs/phases/PHASE185_PLAN.md`) — Small
playable batch: census vs tsps-main (685 entries; 363 not
loaded, ~355 truly absent — bosses 44, minigames 49, items
118, npcs 50 missing) in the plan. Ten entries in
internal/content/smallbatch whose producers already emitted
waiting events: DragonboneNecklace (prayer:bone-restore),
RingOfVisibility (shadow_realm_visibility varbit),
MythicalCape (Myths' Guild teleport + catalogue),
BraceletOfClay (mining:ore-yield; payload type exported),
GoblinMail (can-equip + repair), RockCake (Eat/Guzzle),
AvasAccumulator (first assigner of
game.Hooks.AmmoRecoveryPercent; skillcape event; interference
gamevals transcribed, cache-resolved), PhoenixNecklace
(damage-applied + eligible/will-trigger), BananaTree
(stage/regrow + banana-tree:picked), RottenTomatoCrate
(shop 1267). Content 330 -> 340/685, quests 198/198.
Banker dialogue fix (Tyler live report): talkToBanker omitted
DefinitionID, so the banker spoke as NPC id 0 ("Tool
Leprechaun"); set it, and StartNamedVariant now defaults
DefinitionID from NPCID (TS resolves definition from npcId),
covering 17 other call sites with the same omission.
Transcribed, no verbatim imports. Verification:
build/vet clean, gofmt clean on touched files (2 pre-existing
unformatted files at HEAD untouched), CGO-free build clean,
race clean smallbatch+bank+mining+cmd/server, ONE full suite
-p 1 as actually ran (first attempt restart-interrupted at 19
packages, void, rerun in full; ~/workspace/phase185-tests.log):
exit 0, 126 packages ok, 7,667 top-level + 1,567 subtests
pass, 0 fail, 10 skips. Gaps: goblin-form:ended no emitter,
phoenix will-trigger no asker, rock-cake pending-damage no
read seam; none live/phone-verified (server down).

## Phase 186 (2027-01-01): small playable batch 2 + gap fixes

Plan: docs/phases/PHASE186_PLAN.md. Census unchanged from
Phase 185 (363 not loaded, ~355 absent). Eighteen entries
ported Go-native into internal/content/smallbatch
(batch186*.go), members +18 / F2P +9 in the pinned plugin
lists, content 340 -> 358/685: PvpTutorial, RisingSunInn,
SkullPrevention, BountyHunterWeapons,
DesertTreasureScoreboards, ClickTeleport, ChargeFade,
TrainingSkeleton, LeafyPalmTree, SandPits, Spade,
AttackDummies, ZombiePirates, AncientRings, RingOfRecoil,
Baraek, MartinThwait, RingOfLife. Ids/data transcribed,
no verbatim upstream imports.

Gap fixes (Tyler: "Fix gaps") — Phase 185's three named
gaps closed: Land of the Goblins emits goblin-form:ended
on form end; RingOfLife asks phoenix-necklace:will-trigger
before saving (plus skillcape/respawn/can-escape/activate
and Toggle-respawn); rock cake reads the new
game.Player.HitpointsAfterPendingDamage seam. Supporting:
game.CheckTeleportPlayerReqs extracted,
NPC.SkipDefaultRespawn getter. PORT_STATUS gaps census:
12,218 lines append-only; "gap" 361x on 325 lines, "named
gap" 10 lines, "inert" 27 — mostly historical/superseded,
not a current count; 77 Go files carry "Named gaps"
headers as the live per-file record.

Also Tyler-ordered: docs/SEAMS.md seam index +
scripts/test-cache.sh test-result caching (keyed by HEAD +
working diff + untracked Go hashes + Go version; full
suite still uncached at close). gopls v0.25.0
(~/go/bin/gopls) used for diagnostics: per-file check
clean (multi-file check OOM-killed on this VM).

Verified: go build ./..., CGO_ENABLED=0 build, go vet
(affected), gofmt clean on touched files, race clean
(smallbatch, quests goblin emit, cmd/server plugin hub).
Full suite once, counted from ~/workspace/phase186-tests.log:
126 packages ok, 0 FAIL, 7,685 top-level PASS + 1,567
subtests, 10 SKIP. Not live/phone-verified.

Named gaps/deviations: OnCanAttack has no message field
(refusal lines only on method-carrying checks);
AttackDummies defend animation to hitter only (no
world-players broadcast seam); SandPits Chart exclusion
reads base cache actions, skipped without cache;
DesertTreasureScoreboards/PvpTutorial silently skip
without cache gamevals (upstream throws for the former);
LeafyPalmTree ground-item registration is standard
owner-then-global; TrainingSkeleton/RingOfLife depend on
production spawner/teleport submitter, unit-verified only.

## Phase 187 (2027-01-01): small playable batch 3 + gap fixes

Plan: docs/phases/PHASE187_PLAN.md. Census refreshed
(344 not loaded, ~336 truly absent after renames).
Twenty-four entries ported Go-native into
internal/content/smallbatch (batch187*.go), members +16 /
F2P +8 in the pinned plugin lists, content 358 ->
382/685: SpellRuneSaving, DevilsElement, Killerwatt,
CanifisCitizens, CapeOfSkulls,
HarmonisedNightmareStaff, VolcanicForge,
CrystalRecolour, NeverKeptOnDeath,
QuestRewardDeathCoins, EternalTeleportCrystal,
AvernicDefender, Chronicle, Emblems, EmptyContainers,
Chests, Caique, SwampBubbles, Tyss, RuniteGolem,
Bartenders, Signposts, PlayerOnlineTimer,
Monster Inspect (registers with the space, like
Poison Timer). Ids/data transcribed, no verbatim
upstream imports. smallbatch now imports lunar +
upstreamdelta, so its block loads later in the pinned
lists (after Karim / before CastleWars).

Gap fixes: Motherlode gem pre-roll emits typed
mining.GemRollRequest (was an unanswered map);
magic:can-examine-npc and magic:can-resurrect-thrall
gained emitters (Lunar Monster Examine + Monster
Inspect; Arceuus Resurrect), so the Prifddinas rabbit
refusals go live; combat:magic-defence-roll is emitted
from SpecialRolls for magic-vs-magic rolls
(game.MagicDefenceRollPayload), rabbit handler reads
it. Supporting: onSpellOnNpc hub family +
EmitSpellOnNpc wiring (scripted casts gain their claim
path; Monster Inspect first consumer),
mining.NpcRockMinedEvent alias. Three game event-stream
tests updated for the new emit.

Verified: go build ./..., CGO_ENABLED=0 build, go vet
(affected), gofmt clean, gopls per-file check clean
(batch187*.go, plugins/spells.go,
game/combat_formulas.go), race clean (smallbatch,
plugins, upstreamdelta, arceuus, lunar, areas, mining;
cmd/server hub + game magic-defence tests). Full suite
once, counted from ~/workspace/phase187-tests.log:
126 packages ok, 0 FAIL, 7,703 top-level PASS + 1,567
subtests, 10 SKIP. Not live/phone-verified.

Inert/named gaps: DevilsElement until LeagueMode
answers league:profile and the elemental damage path
reads Added; Tyss unlock answer has no Go asker;
cache-less entries fall through (Chests, CrystalRecolour,
CanifisCitizens, EmptyContainers, Monster Inspect,
Signposts); Chests Clans/RandomEvents dependsOn omitted
(not Go plugins); Signposts route has no approachRange
(far click walks adjacent); Chronicle landing tile is
the square centre (no region-blocked seam); Monster
Inspect stats reuse Lunar MonsterStats and 30.5 XP
truncates to 30; Killerwatt max-hit list has no Go
surface (Wiki fallbacks); Canifis wolf HP preserves
missing HP vs human max.

## Phase 188 (2027-01-01): small playable batch 4 + gap fixes

Plan: docs/phases/PHASE188_PLAN.md. Census refreshed
(321 not loaded by filename, ~311 truly absent after
renames). Twenty-four entries ported Go-native into
internal/content/smallbatch (batch188*.go), members +11 /
F2P +13 in the pinned plugin lists, content 382 ->
406/685: AggressionToggle, SaveEvents, Retribution,
PvpStatistics, ExactMoveCommand, HeadbarColourCommands,
TableItems, Wyson, WineOfZamorak, DairyCow, BerryBushes,
NoteExchange, RejuvenationPool, PegasianBoots,
AvernicTreads, MithrilSeeds, HoopSnake, WeaponPoison,
OrnateMaulHandle, GiantsoulAmulet, CrystalHalberd,
Arclight, Pennant, SoulreaperAxe (component Inspect/
assembly only; the Behead special is a separate unit).
Ids/data transcribed, no verbatim upstream imports.

Gap fixes: onNpcAggressionTolerance hub family
(plugins/aggression.go; area override still wins, so
::aggro works standalone); CanAttackEvent.Message with
the core denial-message store (spoken once on the
chosen attack; SkullPrevention/BountyHunterWeapons
migrated off direct sends); Api.WorldPlayers broadcast
seam (AttackDummies defend animation now reaches
viewers within 15 tiles; Retribution targets). Also
Api.MembersWorld for Wyson/NoteExchange. SEAMS.md
updated; its first two known limits are closed.

Verified: go build ./..., CGO_ENABLED=0 build, go vet
(affected), gofmt clean, gopls per-file check clean
(batch188*.go, plugins/aggression.go,
plugins/worldplayers.go, plugins/combat.go,
game/combat_factory.go), race clean (smallbatch,
plugins, game, cmd/server). Full suite once, counted
from ~/workspace/phase188-tests.log: 126 packages ok,
0 FAIL, 7,720 top-level PASS + 1,567 subtests, 10 SKIP.
Not live/phone-verified.

Inert/named gaps: ExactMove glide is a plain move and
Headbar fill shows nothing (no exact-move visual / NPC
headbar state in Go; ::ifcolour live); SaveEvents has
no GE-value term; PvpStatistics counts an NPC killer
as an other death; WineOfZamorak telegrab
(magic:telekinetic-grab-cast) and noted-wine
(ground-items:reward) handlers await Go emitters, and
guards/Retribution NPCs read Player.LocalNPCs (no
world NPC list); DairyCow bottomless-milk asks await
BottomlessMilkBucket; SoulreaperAxe special/stacks not
ported; cache-gameval entries (Soulreaper components,
BerryBushes/MithrilSeeds animations) fall through
without cache definitions.

## Phase 189 (2027-01-01): small playable batch 5 + gap fixes

Plan: docs/phases/PHASE189_PLAN.md. Twenty-four entries
ported Go-native into internal/content/smallbatch
(batch189*.go), members +24 / F2P +5 in the pinned
plugin lists (430 members / 189 F2P active), content
406 -> 430/685: MultiHitWeapons, AscensionCrossbows,
TwistedBow, Keris, VoidEquipment, Burns, SlayersStaff,
IbansStaff, BlightedSpellSacks, GoadingPotion,
SurgePotion, LunarCures, Camulet, BottomlessMilkBucket,
PendantOfAtes, MaxGear, Brutus, LakeMolchBoaty,
LadyOfTheWaves, SilkMerchant, MagicMushtrees, Zahur,
BankDepositBooth, Apothecary. Ids/data transcribed, no
verbatim upstream imports.

Gap fixes: ground-items:reward emitter
(listeners.GroundItemsRewardEvent; noted converts via
the note-id source; WineOfZamorak handlers now answer
typed payloads, telegrab capacity check included);
Api.WorldNPCs world NPC list (WineOfZamorak guards and
Retribution NPC targets migrated off LocalNPCs);
combat:magic-base-max-hit emitter in GetMagicHitBounds
(SlayersStaff answers). Supporting seams:
RegisterCombatEffectiveLevelModifier /
RegisterMagicDamageBonusModifier (VoidEquipment),
consumables CanUseMessageFunc (SurgePotion wait text).
SEAMS.md updated; the world-NPC-list limit is closed.

Verified: go build ./..., CGO_ENABLED=0 build, go vet
(affected), gofmt clean, gopls per-file check clean
(all touched files), race clean (smallbatch, plugins,
listeners, game, consumables, cmd/server). Full suite
once via scripts/test-cache.sh --full, counted from
~/workspace/phase189-tests.log: 126 packages ok,
0 FAIL, 7,742 top-level PASS + 1,567 subtests, 10 SKIP
(first attempt was killed mid-run at 73 packages ok /
0 FAIL and re-run in full). Not live/phone-verified.

Inert/named gaps: Keris sun-partisan accuracy/heal ask
toa:in-tombs (unanswered until Tombs of Amascut) and
the kill heal reads the worn weapon;
BlightedSpellSacks PvP-world tag term unanswered;
GoadingPotion goads from LocalNPCs, no projectile-ray
check; LadyOfTheWaves league destinationAllowed
unanswered; Apothecary interface ids resolve through
the cache (cache-less open refuses, buttons routed by
click component id); BankDepositBooth examine sends
the item name only, container refresh via clear +
inventory refresh; AscensionCrossbows right animation
sent after ranged Start (may send both packets);
MaxGear worn gear banks to tab 0; Burns cycle reads
the core cycle (0 without api).

## Phase 190 (2027-01-01): small playable batch 6 + gap fixes

Plan: docs/phases/PHASE190_PLAN.md. Twenty-four entries
ported Go-native into internal/content/smallbatch
(batch190*.go), members +24 / F2P +4 in the pinned
plugin lists (454 members / 193 F2P active), content
430 -> 454/685: AnimationStalls, NaturesRecurve,
EclipseAtlatl, Frostweaver, VsHelm, DrygoreBlowpipe,
KingsBarrage, Chinchompas, RingOfSuffering,
Salamanders, SerpentineHelm, RingOfEndurance,
AmuletOfBloodFury, GiantEggSac, SulphurNagua,
UndeadDruids, SkeletalWyvern, Wyrms, CamdozaalGolems,
ShiloCart, CountDraynor, SirVyvin, SirRenitee,
PlayerHitSounds. Ids/data transcribed, no verbatim
upstream imports.

Gap fixes: onAnimationStall hook family
(game.Hooks.OnAnimationStall + Api.OnAnimationStall,
consulted in OnAnimationStarted; AnimationStalls row
table empty as upstream); NpcDeathEvent
LastDamagerWeaponID captured at damage time (Keris
heal reads it, not the worn weapon);
PlayerDyingEvent KillerNPC carries the last NPC
damager (PvpStatistics eligibility carries it;
counting unchanged, upstream counts NPC kills as
other deaths). Supporting seam: combat-special:cost
wired over Hooks.SpecialAttackCost with a check/drain
phase carrier (VsHelm free special spent only on
drain). SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build, go vet
(affected), gofmt clean, gopls per-file check clean
(all touched files), race clean (smallbatch, plugins,
game, cmd/server). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase190-tests.log: 126 packages ok,
0 FAIL, 7,752 top-level PASS + 1,567 subtests, 10 SKIP.
Not live/phone-verified.

Inert/named gaps: league-gated entries
(NaturesRecurve, VsHelm, KingsBarrage,
DrygoreBlowpipe) inert until LeagueMode answers
league:profile/pact-echo-hit; weapon profiles
(atlatl/barrage/drygore animation/projectile, King's
barrage impact graphics) have no Go registry;
combat:bolt-proc-chance / combat:extra-hit /
combat:ranged-ice-* and eclipse-atlatl:full-set /
serpentine-helm:protection have no Go askers yet;
GiantEggSac cut-open awaits a league:near-bank
answerer (Remove-eggs/Check/bank Empty live);
CountDraynor is an owner-only spawn without the
PrivateArea canAttack gate, and NPC combat-XP
multipliers (nagua 1.05, Count 0.025) plus Count's
garlic stat override have no Go seam; Camdozaal
golem ids resolve through the cache (cache-less
Awaken refuses); PlayerHitSounds reflected damage
awaits a combat:reflected-damage emitter.

## Phase 191 (2027-01-01): small playable batch 7 + gap fixes

Plan: docs/phases/PHASE191_PLAN.md. Twenty-four entries
ported Go-native into internal/content/smallbatch
(batch191*.go), members +24 / F2P +5 in the pinned
plugin lists (478 members / 198 F2P active), content
454 -> 478/685: PluginPerfCommand, NpcRivalries,
ForgottenFourRewards, Asyff, LostProperty, Bonecrusher,
AshSanctifier, BladeOfSaeldor, BowOfFaerdhinen,
AncientSceptre, ShadowflameQuadrant, FangOfTheHound,
ChaosFanatic, ElderChaosDruid, DerangedArchaeologist,
ScenerySearch, EscapeCrystal, ChaosElemental,
CrazyArchaeologist, ImbuedHeart, AmuletOfChemistry,
BrimstoneRing, EnchantedBolts, HomeTeleports.
Ids/data transcribed, no verbatim upstream imports.

Gap fixes: combat:attack-started/-finished wired from
game hooks to the hub (BladeOfSaeldor swing spend,
crystal last-charge swap); combat:reflected-damage
emitter in the hit queue (PlayerHitSounds hears
rebounds); league:near-bank answerer
(cmd/server/nearbankwiring.go, map + typed payloads).
Supporting seams: combat:damage-apply emitter
(EscapeCrystal), game.PerfSummary, herblore extra-dose
fields, smallbatch region manager. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build, go vet
(affected), gofmt clean, gopls per-file check clean
(all touched files), race clean (smallbatch, game,
cmd/server, herblore). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase191-tests.log: 126 packages ok,
0 FAIL, 7,770 top-level PASS + 1,567 subtests, 10 SKIP.
Not live/phone-verified.

Inert/named gaps: FangOfTheHound inert until LeagueMode
answers league:profile, swing profile has no Go
registry; NpcRivalries hunts wherever watched (no
map-square gating); ForgottenFourRewards has no
npcdrops asker (ordered reward tables still fail
closed); EscapeCrystal settings/claimed/escape depend
on Theatre of Blood/activities answering;
AncientSceptre ice accuracy is a roll scale, not
additive percent points; ShadowflameQuadrant melee
registration is process-global; PluginPerfCommand live
stream is timer-goroutine based; ElderChaosDruid pull
runs on player-process ticks; EnchantedBolts gate is
the equipped bolt name (no weapon boltEffects profile
registry).

## Phase 192 (2027-01-01): small playable batch 8 + gap fixes

Plan: docs/phases/PHASE192_PLAN.md. Twenty-four entries
ported Go-native into internal/content/smallbatch
(batch192*.go), members +24 / F2P +8 in the pinned
plugin lists (502 members / 206 F2P active), content
478 -> 502/685: Altars, EventScheduler, SeasonalRares,
DormantNpcs, Patchy, TindelMarchant, EliteVoidKnight,
ItemStyles, OpenableItems, OrnamentKits, SteelKeyRing,
MasterScrollBook, TransformationRings, RingOfShadows,
AncientRingCrafting, CircletOfWater, ElementalTomes,
FerociousGloves, BoltPouch, VenatorBow,
ToxicStaffOfTheDead, SanguinestiStaff, WarpedSceptre,
ZoryasTome. Ids/data transcribed, no verbatim upstream
imports.

Gap fixes: Altars asks arceuus:is-spellbook-unlocked
(Tyss answers, previously no asker); CircletOfWater
answers desert-heat:protect (previously unanswered);
OrnamentKits answers player-death:cosmetic (previously
unanswered); combat:magic-hit-bounds emitter in
GetMagicHitBounds (game.MagicHitBoundsPayload),
ElementalTomes answers matching elemental spells.
SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build, go vet
(affected), gofmt clean, gopls per-file check clean
(all touched files), race clean (smallbatch, game,
cmd/server). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase192-tests.log: 126 packages ok,
0 FAIL, 7,787 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps: DormantNpcs ticks from player-process
hooks, awake HP/aggression-tolerance/return-home
omitted; ItemStyles cache-less refuses, worn/multi-group
styles and availability rules omitted; Patchy pick slot
approximation; OrnamentKits Barrows degraded/Echo stages
and worn-slot revert omitted; OpenableItems stack
ceilings omitted; ElementalTomes accuracy/stat-drain
boosts have no seam; BoltPouch drag approximated,
ground pickup reads take_ammo_toggle attribute mirror;
Venator bounce max uses plain ranged max, fixed-damage
bounce hits; powered-staff cast graphics best-effort;
SeasonalRares main-profile gate omitted; Tindel/
EliteVoid dialogue outcomes simplified.

## Phase 193 (2027-01-01): small playable batch 9 + gap fixes

Plan: docs/phases/PHASE193_PLAN.md. Twenty-four entries
ported Go-native into internal/content/smallbatch
(batch193*.go), members +24 / F2P +7 in the pinned
plugin lists (526 members / 213 F2P active), content
502 -> 526/685: MultiCombatApi, GameUpdate, FishingCrane,
HolidayRewards, TonalzticsOfRalos, GeDecanters,
BarnabyFerry, PharaohsSceptre, ArcheryCompetition,
HolidayToys, Elvarg, WebweaverBow, TumekensShadow,
RevenantWeapons, Obligator, LithicSceptre, EyeOfAyak,
RingOfElements, DragonfireShield, AccursedSceptre,
GiantMole, Trident, Levers, Music. Ids/data transcribed,
no verbatim upstream imports.

Gap fixes: HolidayRewards answers holiday-rewards:unlock
(SeasonalRares asked, previously unanswered); Elvarg
answers elvarg:enter/-leave (Dragon Slayer asked,
previously unanswered, spawning her in the lair); Music
answers music:unlock-track (quests/sailing asked,
previously unanswered). Supporting seam:
smallbatch.SetMultiCombatBounds from cmd/server zone
boundaries. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build, go vet
(affected), gofmt clean (internal/cmd), gopls per-file
check clean (all touched files), race clean (smallbatch,
cmd/server). Full suite once via scripts/test-cache.sh
--full, counted from ~/workspace/phase193-tests.log:
126 packages ok, 0 FAIL, 7,798 top-level PASS + 1,567
subtests, 9 SKIP (first run hit the timing-dependent
TestDisconnectSavesMovedPosition run-energy bound;
widened and re-run clean). Not live/phone-verified.

Inert/named gaps: GameUpdate countdown is chat notices
(no system-update packet seam) and zero emits
GameUpdate:shutdown-due (no plugin shutdown seam);
HolidayRewards costume-room retrieval is asked, not
owned, cache-less unlock accepts names; GeDecanters
plans per family (no cross-family retry); Barnaby sails
directly until Ferries answers ferries:travel (no fade);
Archery judge dialogue simplified; HolidayToys dialogue
toys emit npc-dialogue:start; Tonalztics second hit and
Obligator Thrust reach approximated by max-hit scaling;
Tumeken accuracy tripling has no seam (damage permille
tripled/quadrupled, capped); Lithic Explosive Shatter
special not registered (stacks tracked); DragonfireShield
blast is Activate/Operate, not a special bar entry;
Elvarg encounter has no private-area canAttack gate;
GiantMole burrow has no hidden phase, instance is a fee
prompt; Levers pull without obstacle-runner reach;
Music playlists/jukebox not driven.

## Phase 194 (2027-01-01): small playable batch 10 + gap fixes

Plan: docs/phases/PHASE194_PLAN.md. Twenty-four entries
ported Go-native into internal/content/smallbatch
(batch194*.go), members +24 / F2P +9 in the pinned
plugin lists (550 members / 222 F2P active), content
526 -> 550/685: MakeOverMage, GolemCrafting, DisplayName,
PlayerCommands, Makeover, Bonds, HardcoreWorld, Ironman,
CreatureCreation, TzhaarFightPits, DemonicGorillas,
IntelligenceGathering, StealingArtefacts, KalphiteQueen,
Canoes, LocTeleports, GnomeRestaurant, Ferries,
CrystalSinging, CrystalArmour, RatBoneWeapons, KeyChests,
DizanasQuiver, ScytheOfVitur. Ids/data transcribed, no
verbatim upstream imports.

Gap fixes: Ferries answers ferries:travel (quest
crossings asked, previously unanswered; transcribed
65-route table, map + typed payloads); Ironman answers
ironman:mode (construction/diaries/bankspace asked);
Canoes answers canoes:stored-axe (agentmcp asked).
SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build, go vet
(affected), gofmt clean, gopls per-file check clean
(all touched files), race clean (smallbatch, cmd/server).
Full suite once via scripts/test-cache.sh --full, counted
from ~/workspace/phase194-tests.log: 126 packages ok,
0 FAIL, 7,810 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps: GolemCrafting upstream register is
empty (registers inert, as upstream); MakeOverMage/
Makeover designer interfaces chatbox-driven;
DisplayName registry in-process not persisted;
PlayerCommands ::changepassword/::thread refuse;
Bonds pouch chatbox-driven; HardcoreWorld inert unless
config enables it; Ironman group/trading/loot beyond
mode+trade gate omitted; encounter cores only (gorilla
boulders, KQ cocoons/workers, Fight Pits monster
schedule/HUD, gnome order catalogue, gang-meeting pins,
LocTeleports captured warps, key-chest full loot
tables, Dizana ammo resolver, scythe secondary hits,
crystal ranged-accuracy modifier).

## Phase 195 (2027-01-01): small playable batch 11 + gap fixes

Plan: docs/phases/PHASE195_PLAN.md. Twenty-four entries
ported Go-native into internal/content/smallbatch
(batch195*.go), members +24 / F2P +5 in the pinned
plugin lists (574 members / 227 F2P active), content
550 -> 574/685: ShadesOfMortton, CorporealBeast,
TzhaarFightCaves, DagannothKings, WildernessChests,
PartyRoom, ThermonuclearSmokeDevil, ShellbaneGryphon,
Revenants, TheMess, Sarachnis, AdventurePaths,
ImpetuousImpulses, TroubleBrewing, Skotizo,
BalloonTransport, TzHaarKetRak, MadAngel, RunePouch,
GrotesqueGuardians, TormentedDemons, Kraken, Leviathan,
EquipmentEffects. Ids/data transcribed, no verbatim
upstream imports.

Gap fixes: BalloonTransport answers
balloon-transport:can-pay (Enlightened Journey asked,
previously unanswered; stored logs count, never a mix)
and balloon-transport:quest-flight (same quest; flies,
spends fuel, emits flight-landed + passenger-arrival for
the quest/diaries); TzhaarFightCaves emits
fight-caves:entered (Karamja diary listened, nothing
emitted it). SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build, go vet
(affected), gofmt clean, gopls per-file check clean (all
touched files), race clean (smallbatch, cmd/server).
Full suite once via scripts/test-cache.sh --full, counted
from ~/workspace/phase195-tests.log: 126 packages ok,
0 FAIL, 7,817 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps: encounter cores only (private
instances, HUDs/scoreboards, echo variants, exact attack
rotations/hazard scripts, Fight Cave healer second wave,
Party Room balloon ground items, Adventure Paths
journal/voucher catalogue, Elnock storage interface,
Trouble Brewing game loop, balloon flight-controls
minigame, RunePouch bank/loadout views, EquipmentEffects
accuracy-roll effects and prayer-drain shields).

## Phase 196 (2027-01-01): small playable batch 12 + gap fixes

Plan: docs/phases/PHASE196_PLAN.md. Twenty-four entries
ported Go-native into internal/content/smallbatch
(batch196*.go), members +24 / F2P +4 in the pinned
plugin lists (598 members / 231 F2P active), content
574 -> 598/685: GnomeBall, Gravestones, StrangePlant,
DrJekyll, SorceresssGarden, FishingTrawler,
AlchemicalHydra, Zalcano, NpcDialogues, PvpMode,
Amoxliatl, Osten, PyramidPlunder, VolcanicMine,
Vardorvis, RoguesDen, MageTrainingArena, Scurrius,
Zulrah, TaiBwoWannaiCleanup, DukeSucellus, Inferno,
AbyssalSire, KillStreaks. Ids/data transcribed, no
verbatim upstream imports.

Gap fixes: Gravestones answers gravestones:state/
-pay-fee/-coffer-adjust/-office-take/-makes-grave/-fee
(DeathsOffice/ItemsKeptOnDeath asked, previously
unanswered; PvM deaths store lost items in the grave);
Amoxliatl answers amoxliatl:quest-fight and emits
quest-won/-defeated (Heart of Darkness asked/listened);
TaiBwoWannaiCleanup answers favour/add-favour/
spend-favour and emits favour-gained (My Arm's asked,
Karamja diary listened). SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build, go vet
(affected), gofmt clean, gopls per-file check clean (all
touched files), race clean (smallbatch, cmd/server).
Full suite once via scripts/test-cache.sh --full, counted
from ~/workspace/phase196-tests.log: 126 packages ok,
0 FAIL, 7,823 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps: encounter/minigame cores only (private
instances, HUDs/scoreboards, echo/awakened variants,
exact attack rotations/hazard scripts, Zulrah rotations,
Sire lungs/tentacles, Inferno wave scripts/Zuk, grave/
preset/Pizazz interfaces chatbox-driven, elemental
patrols, trawler sea simulation); StrangePlant/DrJekyll
register definitions/interactions but the RandomEvents
scheduler is unported, so they do not spawn alone.

## Phase 197 (2027-01-01): small playable batch 13 + gap fixes

Plan: docs/phases/PHASE197_PLAN.md. Twenty-four entries
ported Go-native into internal/content/smallbatch
(batch197*.go), members +24 / F2P +2 in the pinned
plugin lists (622 members / 233 F2P active), content
598 -> 622/685: TempleTrekking, BrimhavenAgilityArena,
The Whisperer, PhantomMuspah, Quetzals, DiaryRewards,
ArceuusLibrary, MasteringMixology, Vorkath,
GemstoneCrab, BarbarianAssault, Yama, WildernessBosses,
Hueycoatl, Araxxor, RoyalTitans, HallowedSepulchre,
StorageItems, Nightmare, Tempoross, DoomOfMokhaiotl,
ChuggingBarrel, Gauntlet, Pets. Ids/data transcribed,
no verbatim upstream imports.

Gap fixes: Pets answers pets:definitions/-current/-award/
-skilling-roll/-owns/-summon/-release (construction,
treasure trails, mining/woodcutting, quests asked,
previously unanswered); StorageItems answers
storage:room/-gather/-amount/-take/-contents (gathering
skills asked); ArceuusLibrary answers
arceuus-library:shelf-claim (Bear Your Soul asked) and
emits arceuus-library:book-handed-in (Kourend diary
listened); BarbarianAssault emits
barbarian-assault:wave-complete/-granite-body-bought
(Kandarin diary listened). SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build, go vet
(affected), gofmt clean, gopls per-file check clean (all
touched files), race clean (smallbatch, cmd/server).
Full suite once via scripts/test-cache.sh --full, counted
from ~/workspace/phase197-tests.log: 126 packages ok,
0 FAIL, 7,830 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps: encounter/minigame cores only (private
instances, HUDs/scoreboards, echo/awakened variants
beyond the orb gate, exact attack rotations/hazard
scripts, group matchmaking, Gauntlet maze generation,
Tempoross sea simulation); quetzal flight is a teleport
core; diary/mixology/chugging/pet interfaces
chatbox-driven; library layout rotates daily; pet
catalogue is the core table (metamorphosis by family,
dialogue transcripts omitted).

## Phase 198 (2027-01-01): small playable batch 14 + gap fixes

Plan: docs/phases/PHASE198_PLAN.md. Twenty-four entries
ported Go-native into internal/content/smallbatch
(batch198*.go), members +24 / F2P +9 in the pinned
plugin lists (646 members / 242 F2P active), content
622 -> 646/685: SaveHistory, KeldagrimMinecarts,
ManagingMiscellania, BirthdayAnniversaryEvents,
EasterEvents, GoblinBook, LovakengjMinecarts, Tutors,
HalloweenEvents, Colosseum, KourendTravelItems,
ChristmasDinner, ChampionsChallenge, GiantsFoundry,
ReadingBooks, LootKeys, LootingBag, BlastFurnace,
Nightmare Zone, Mimic, Camdozaal, RogueTrader, Nex,
Forestry. Ids/data transcribed, no verbatim upstream
imports. QuestCommand not re-claimed (::quest already
registered by the Quests plugin).

Gap fixes: ManagingMiscellania answers miscellania:open/
-collect/-check (Throne of Miscellania emitted, nobody
listened); LootingBag answers looting-bag:owned/-store
(npc drops and the agility dispenser asked);
KourendTravelItems answers xerics-talisman:honour-unlocked/
-unlock-honour (construction asked) and emits
xerics-talisman:teleported (Kourend diary listened);
RogueTrader answers rogue-trader:cheap-flights (magic
carpets asked); Mimic answers treasure-trails:mimic-casket
(treasure trails asked); Nightmare Zone emits
nightmare-zone:imbued (Ardougne diary listened); Nex emits
nex:frozen-key-assembled/-frozen-door-unsealed/-prison-door
(Frozen Door quest listened). SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build, go vet
(affected), gofmt clean, gopls per-file check clean
(all touched files), race clean (smallbatch, cmd/server).
Full suite once via scripts/test-cache.sh --full, counted
from ~/workspace/phase198-tests.log: 126 packages ok,
0 FAIL, 7,838 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps: encounter/minigame cores only (private
instances, HUDs/scoreboards, exact attack rotations/
hazard scripts, group scaling); seasonal scenes/dialogue
transcripts and cutscenes not reproduced (progress/reward
cores off the EventScheduler window); SaveHistory asks a
save-history:* seam no Go persistence plugin answers yet,
so ::snapshots/::rollback refuse as upstream without the
SQLite backend; book reading emits book:open (no exported
book-viewer seam) with a chatbox summary; minecart rides
are teleport cores; Miscellania interface chatbox-driven,
bonus tables core rolls; loot-key contents
attribute-tracked, not item-meta; blast-furnace machinery
jobs and foundry temperature tools simplified to the
smelt/sword cores.

## Phase 199 (2027-01-01): small playable batch 15 + gap fixes

Plan: docs/phases/PHASE199_PLAN.md. Twenty-four entries
ported Go-native into internal/content/smallbatch
(batch199*.go), 24 registered / members active +22 /
F2P active +9 in the pinned plugin lists (668 members /
251 F2P active; CrossFloor and VoiceChat disabled by
default upstream and here), content 646 -> 670/685:
BarbarianTraining, BountyHunter, ClanWars, Clans,
ForestryMembers, OfflineQuestHelper, RandomEvents,
SpecialAttacks, ChambersOfXeric, FracturedArchive,
GuardiansOfTheRift, TheatreOfBlood, TombsOfAmascut,
MaggotKing, MoonsOfPeril, Wintertodt, LastManStanding,
LeagueMode, SoulWars, FreeToPlay, Characters, CrossFloor,
VoiceChat, FreeMovement. Ids/data transcribed, no
verbatim upstream imports. Remaining 15 are
engine/persistence/tool entries (several already live as
engine code): ArceuusQuestLock, Authoring.CacheEditor,
Autosave, Catalog.CacheEditor, DefinitionArchives,
EditModeApi, ElementalSpells, IndexedDbPlayerPersistence,
ItemDefinitionLoader, JsonPlayerPersistence, NpcSpawns,
ProceduralRegionStream, Reanimation,
SqlitePlayerPersistence, StressTestBots.

Gap fixes: RandomEvents answers random-events:list/-start
(rotten-potato chooser asked, previously unanswered) and
collects random-events:definitions; TheatreOfBlood
answers tob:has-completion (A Night at the Theatre asked,
fail-closed), listens tob:bmr-start (The Blood Moon Rises
emitted) and emits tob:completed; GuardiansOfTheRift
answers lumbridge-guide:amulet-status (no handler before);
BarbarianTraining sets barbarian-training:smithing and
barbarian_herblore[:started] (smithing/herblore read
them); ForestryMembers listens forestry:event-spawned/
-completed. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build, go vet
(affected), gofmt clean, gopls per-file check clean
(all touched files), race clean (smallbatch, cmd/server).
Full suite once via scripts/test-cache.sh --full, counted
from ~/workspace/phase199-tests.log: 126 packages ok,
0 FAIL, 7,843 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps: raid/minigame/boss encounter cores only
(private instances, HUDs/scoreboards, exact attack
rotations/hazard scripts, group matchmaking, bots);
LeagueMode is the profile/task/relic/region core, not the
full task catalogue; Clans/ClanWars chat-channel cores
(no clan-tab packet seam); CrossFloor/VoiceChat/
FreeMovement register policy/signalling/step-validation
cores (no visibility/audio/client-input seam yet, first
two default-off); SpecialAttacks is the catalogue over
the already-live engine special-attack system;
OfflineQuestHelper answers plugin messages in-process
(no bridge process seam); Characters registry in-process.

## Phase 200 (2027-01-01): engine/persistence/tool batch + gap fixes

Plan: docs/phases/PHASE200_PLAN.md. The last 15 upstream
entries, content 670 -> 685/685 (members active 668 -> 683,
F2P active 251 -> 265; only Reanimation is members upstream):
ArceuusQuestLock, CacheEditorAuthoring, Autosave,
CacheEditorCatalog, DefinitionArchives, EditModeApi,
Elemental Spells, IndexedDbPlayerPersistence,
ItemDefinitionLoader, JsonPlayerPersistence, NpcSpawns,
ProceduralRegionStream, Reanimation,
SqlitePlayerPersistence, StressTestBots. Ids/data
transcribed, no verbatim upstream imports.

Dispositions: ArceuusQuestLock/Reanimation split out of the
Arceuus registration (own hooks, no double registration);
StressTestBots split out of PlayerBots (arms the spawner,
still STRESS_TEST_BOT_COUNT-gated off by default). Autosave/
Json/Sqlite/IndexedDb/NpcSpawns register over the live
engine systems and answer status queries (backend choice and
autosave scheduling stay engine-owned); Sqlite gains
ListSnapshots/RestoreSnapshot and answers
save-history:list/-restore. ItemDefinitionLoader and
DefinitionArchives add their missing login dataset sends;
DefinitionArchives wires definition-archives:install.
Elemental Spells implements family scaling, matching-amulet
+2, fragment absorption and elemental weakness. Catalog
serves the read-only cache-editor endpoints + login
customDefinitions; Authoring is the loopback writable
service behind CACHE_EDITOR_ENABLED=1; EditModeApi serves
the dev-only world endpoint; ProceduralRegionStream
registers the owner commands over a deterministic seeded
generator core.

Gap fixes: save-history:list/-restore answered (SaveHistory
asked since Phase 198); engine emits combat:magic-max-hit
and combat:magic-attack-roll(-modify) (Zorya's tome
listened, nobody emitted; handler now typed) and
OriginalMaxHit on combat:magic-base-max-hit; Elemental
Spells emits elemental-spells:element/-weakness for the
weakness calc; Mobile.registered is atomic (login hooks
read it off-tick; race found by cmd/server -race).
SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build, go vet
(affected), gofmt clean, gopls per-file check (one test
diagnostic, fixed), race clean (smallbatch, persist,
arceuus, playerbots; cmd/server -race: the registered race
fixed, TestShutdownEngineDrivenSavesWalkedPosition walk
timeout remains under race load, known flake). Full suite
once via scripts/test-cache.sh --full, counted from
~/workspace/phase200-tests.log: 124 packages ok, quests
compile OOM-killed in-suite and rerun ok alone (493 PASS),
internal/game TestEngineTicksAtRate timing flake rerun
pass; 7,849 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps: persistence backend/scheduling and NPC
spawn loading stay engine-owned (disabling those entries
does not switch/stop them); IndexedDB has no sync bridge in
the Go host (PBKDF2 core only, inert outside browser-host);
online pending restores refused; custom-model pipeline and
sampled-animation packets absent; cache-editor asset
upload/extract/library and used-by index not ported,
overlay save needs CACHE_EDITOR_OVERLAY_FILE; EditModeApi
landscape/map-plan/template resources not ported;
ProceduralRegionStream generates plans but does not stream
terrain/object packs to the client (no Go pack encoder).

## Phase 201 (2027-01-01): gap-fixing batch

Plan: docs/phases/PHASE201_PLAN.md. Census: PORT_STATUS
inert paragraphs (Phases 185-200), docs/SEAMS.md known
limits, per-file "Named gaps" headers (76 files, ~239
named-gap clauses). Highest-impact class fixed: unanswered
asks whose answerer core had landed without wiring the
seam, plus one gate bypass. Content stays 685/685. Ids/
thresholds transcribed, no verbatim upstream imports.

Gap fixes (11 asks, 9 groups): LeagueMode answers
league:profile (league number, default 6 on the league
profile; DevilsElement and the Leagues VI weapons live on
league characters) and world:map-flags league bit;
TombsOfAmascut answers toa:in-tombs (both payload keys;
Keris/Tumeken in-tombs bonuses fire); Colosseum answers
colosseum:has-rank from best/current Glory and its title
table is corrected to the rank table (Rookie..Grand
Champion); Ironman answers account:chat-icon and
ironman:set-mode, emits account:refresh-chat-icons on
mode change; construction servant banking asks the hub
EmitCanBank/EmitCanBankItem gates instead of dead custom
events (BankPin no longer bypassed); EscapeCrystal owns
persisted settings (::escapecrystal) and answers
escape-crystal:settings/-claimed (claimed inside raid
cores); cmd/server consumes GameUpdate shutdown-due via
smallbatch.SetGameUpdateShutdownHook and runs graceful
shutdown. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build (affected
packages; full CGO0 build OOM-killed compiling quests
under parallel load, as Phase 200), go vet (affected),
gofmt clean, gopls per-file check clean (all touched
files), race clean (smallbatch), affected package tests
pass (smallbatch, construction). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase201-tests.log: 126 packages ok, 0 FAIL,
7,856 top-level PASS + 1,567 subtests, 9 SKIP. Not
live/phone-verified.

Inert/named gaps remaining (estimate ~230 named-gap
clauses): encounter/minigame cores still lack private
instances, HUDs/scoreboards, exact attack rotations/
hazard scripts and group matchmaking; league:pact-echo-hit
and combat:consume-charge/-melee-charge sparing have no
producer data; escape-crystal:anywhere and book:open
unanswered; chatbox-driven interfaces, in-process
registries and Phase 200 engine-owned persistence limits
stand.

## Phase 202 (2027-01-01): gap-fixing batch 2

Plan: docs/phases/PHASE202_PLAN.md. Census: ~230 named-gap
clauses remaining after Phase 201, 76 named-gap files, hub
census 82 literal emit-only event names (149 with helpers,
mostly notifications). Highest impact fixed: the
instances/HUD seams plus unanswered asks. Content stays
685/685. No verbatim upstream imports.

Gap fixes (4 groups): encounter199 cores (CoX, Fractured
Archive, ToB, ToA, Maggot King) now enter a per-player
PrivateArea instance (entry map square, counts-as-main-
world until templated raid scenes exist) and drive the
boss HUD (boss-hud:show/update/hide; walk-out, ::x leave
and completion tear both down); EscapeCrystal answers
escape-crystal:anywhere where a raid claims it; LeagueMode
listens league:complete-task (deduped persisted task list,
league:task-complete re-emitted, no invented points);
SkillCapes answerPerk answers the map-payload
skillcape:has-perk ask. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build (affected),
go vet (affected), gofmt clean, gopls per-file check clean
(all touched files), race clean (smallbatch, skillcapes).
Full suite once via scripts/test-cache.sh --full, counted
from ~/workspace/phase202-tests.log: 126 packages ok,
0 FAIL, 7,860 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~225 named-gap
clauses): templated raid/minigame scenes (real instance
coords, spawned bosses, exact rotations/hazards),
scoreboard HUDs beyond the boss bar, group matchmaking,
book:open viewer, league:pact-echo-hit and
combat:consume-charge/-melee-charge sparing (no producer
data), PvP-world tag term, chatbox-driven interfaces,
in-process registries, Phase 200 engine-owned persistence
limits stand.

## Phase 203 (2027-01-01): gap-fixing batch 3

Plan: docs/phases/PHASE203_PLAN.md. Census: ~225 named-gap
clauses remaining after Phase 202, 76 named-gap files, hub
census 664 literal emit names / 784 listener names / 229
emit-only (mostly notifications), 9 ask-shaped emit-only
of which most are optional hooks with working fallbacks.
Highest impact fixed: solo-boss instances/HUD, the missing
world-tag seam, one dead interface button. Content stays
685/685. No verbatim upstream imports.

Gap fixes (3 groups, 9 sites): encounter instance + boss
HUD extended from the five encounter199 raids to the solo
boss cores TzHaar-Ket-Rak, Whisperer, Phantom Muspah,
Yama, Nightmare and Nex (entry enter, death/leave exit,
Ket-Rak HUD counts Jads remaining; shared/PvP minigames
deliberately not per-player instanced), plus HUD-only
registration when a real private area already holds the
player so exit can hide the HUD (before, it never hid);
game.SetGlobalWorldTags/HasGlobalWorldTag seam
(boot-installed from unbounded world zones) feeding
BlightedSpellSacks' PvP-world term and the teleport
Wilderness-gate bot exemption on PvP-tagged worlds;
combat-achievements:reset-best answered for Brutus
(clears the stored best). SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build (affected),
go vet (affected), gofmt clean, gopls per-file check clean
(all touched files), race clean (smallbatch full; game and
quests targeted). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase203-tests.log: 125 packages ok,
construction timed out at 967s under parallel-agent load
(~38 load average; cache decode starved in
TestFillAndEmptyPlankSack, untouched by this phase) and
passed rerun alone (251 top-level + 13 subtests);
7,798 top-level PASS in-suite + 1,567 subtests, 9 SKIP,
the only FAIL the construction timeout. Not
live/phone-verified.

Inert/named gaps remaining (estimate ~218 named-gap
clauses): templated raid/minigame scenes (real instance
coords, spawned bosses, exact rotations/hazards),
scoreboard HUDs beyond the boss bar, group matchmaking,
shared/PvP minigame instances, book:open viewer
(interface 680 component ids unknown), league:pact-echo-hit
and combat:consume-charge/-melee-charge sparing (no
producer data), PvP-world map-flags bit and wilderness
attack-range branch (bit/configured range unknown),
league region gating (no boundary data), chatbox-driven
interfaces, in-process registries, Phase 200 engine-owned
persistence limits stand.

## Phase 204 (2027-01-01): gap-fixing batch 4

Plan: docs/phases/PHASE204_PLAN.md. Census: ~218 named-gap
clauses remaining after Phase 203, 76 named-gap files, hub
census 706 literal emit names / 124 emit-only (mostly
notifications / optional hooks). Highest impact fixed:
dead actions whose owner core already landed. Content
stays 685/685, quests 198/198. No verbatim upstream
imports. Previous attempt was restart-killed mid-phase;
its partial work was salvaged (two bugs found and fixed:
grouping:of-account deadlocked on shared.mu via snapshot,
Osman test hub needed MembersWorld).

Gap fixes (4 groups, 12 event sites): Grouping answers
grouping:create/-rename/-kick (marks, stays listed)/
-unkick/-promote (names step-down successor, honoured on
leader leave)/-cancel-step-down/-of-account; group
record, snapshot and groups.json grow name/stepDown/
kicked (omitempty, back-compatible); grouping:can-join
asked at invite and join, refusal reason surfaced
(second invite confirms a GroupIronman warning).
Sorceress's Garden answers osman-help-status/-helped
(persisted flag; map unlocked/asked and struct Asked
shapes) — minigame-teleport gate, Prince Ali menu and
Contact sq'irk line now record. SkillCapes answers
skillcapes:buy/-hood by skill key (99 gate, 99,000
coins, room; hood for cape owners) — Mudfoot's Defence
cape dialogue live. Construction answers
construction:in-menagerie (own house, not building
mode, menagerie room at player tile) — Fremennik diary
pet-rock task unblocked. SEAMS.md updated.

Verified: go build ./..., go vet (affected), gofmt
clean, gopls per-file check clean (all touched files;
one pre-existing hint in menagerie.go:235), race clean
(204 tests in interfaces/construction/skillcapes/
smallbatch). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase204-tests.log: 126 packages ok, 7,430
top-level PASS + 1,567 subtests, 9 SKIP, 0 FAIL;
quests compile OOM-killed under parallel-agent load
(untouched by this phase) and passed rerun alone
(GOGC=20, -gcflags=-c=1). Not live/phone-verified.

Inert/named gaps remaining (estimate ~214 named-gap
clauses): templated raid/minigame scenes, scoreboard
HUDs beyond the boss bar, group matchmaking, shared/PvP
minigame instances, kicked-member removal after a
leaving period and step-down completion timing (no
period data), grouping leave/disband/stay events (no
emitter), book:open viewer, league:pact-echo-hit and
combat:consume-charge/-melee-charge sparing (no producer
data), PvP-world map-flags bit, league region gating,
chatbox-driven interfaces, in-process registries,
Phase 200 engine-owned persistence limits stand.

## Phase 205 (2027-01-01): gap-fixing batch 5

Plan: docs/phases/PHASE205_PLAN.md. Census: ~214 named-gap
clauses remaining after Phase 204, hub census 767 literal
emit names / 257 emit-only by literal scan (mostly
notifications; candidates hand-checked). Highest impact
fixed: a dead prompt seam plus dead actions whose owner
core already landed. Content stays 685/685, quests
198/198. No verbatim upstream imports.

Gap fixes (5 groups): Api.SendMultiChatboxPrompt accepts
func() and func(*Player, int, string) callbacks beside
PromptCallback and paginates >5 options behind "More
options..." — ~100 content call sites (prompt194's 65
plus direct sites) passed func() and every prompt was
silently rejected whole, as were 7-option prompts
(Ironman tutor). Grouping answers grouping:leave/-stay/
-disband (batch8_a emits all three; Phase 204 named them
emitter-less), member leaving flag persisted on record/
snapshot/groups.json (was hardcoded false), leave asks
grouping:leaving-period (formed group marks leaving,
stay cancels, otherwise immediate). Ironman answers
ironman:open-setup (mode prompt, Handled, OnClosed
exactly once) and typed ironman:mode (Mode + Label;
Tutorial Island read mode "" forever, so its skip offer
never appeared). Pets answers pets:wily-cat-status/
-train-wily-cat/-naming-candidate (overgrown 1567-1572/
7581 convert to wily 6555-6560/7585, persisted trained
flag) for Ratcatchers. GiantsFoundry listens
giants-foundry:start-commission/-discard-preform, tool
use emits giants-foundry:step hammered/ground/finished,
and Sleeping Giants answers giants-foundry:access/
-mould-access in the map shape the foundry asks in.
SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build (affected),
go vet (affected), gofmt clean, gopls per-file check
clean (all touched files), race clean (plugins,
interfaces full; smallbatch 205 tests; quests race
compile OOM-killed, SleepingGiants tests pass rerun
alone with GOGC=20 -gcflags=-c=1). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase205-tests.log: 127 packages ok, 0 FAIL,
7,929 top-level PASS + 1,567 subtests, 9 SKIP. Not
live/phone-verified.

Inert/named gaps remaining (estimate ~209 named-gap
clauses): templated raid/minigame scenes, scoreboard
HUDs beyond the boss bar, group matchmaking, shared/PvP
minigame instances, kicked/leaving removal after the
leaving period and step-down completion timing (no
period duration data), book:open viewer,
league:pact-echo-hit and combat:consume-charge/
-melee-charge sparing (no producer data), PvP-world
map-flags bit, league region gating, chatbox-driven
interfaces, in-process registries, Phase 200
engine-owned persistence limits stand.

## Phase 206 (2027-01-01): gap-fixing batch 6

Plan: docs/phases/PHASE206_PLAN.md. Census: ~209 named-gap
clauses remaining after Phase 205, hub census 812 emit /
841 listen names by literal+const scan (235+ emit-only,
mostly optional modifier hooks; ~300 listen-only, mostly
diary-task listeners whose producers emit through helpers
the scan cannot see — candidates hand-checked), plus a
payload-shape census (listener assertion kind vs emitter
payload kind). Highest impact fixed: dead actions whose
owner core already landed, mostly shape mismatches.
Content stays 685/685, quests 198/198. No verbatim
upstream imports.

Gap fixes (11 seams, 8 groups): skillcape:has-perk
Herblore + Consumables (Prayer) local-struct askers alias
game.SkillcapePerkRequest (SkillCapes answered the shared
type + map shape; both cape perks read false forever).
Hunter answers hunter:rumours-completed in Cooking's
typed shape too (rumours-gated cooking read 0). Farming
answers farming:use-water in Construction's map shape
too (POH garden planting always refused). Slayer answers
slayer:check in the map shape too (slayer ring/helm Check
did nothing). Construction answers
construction:random-house (rotten potato Setup POH;
random location/style grant when houseless). PartyRoom
answers party-room:fill-chest (rotten potato party hats;
capacity + Result OK/full). Gravestones answers
item-retrieval:items from grave + office (Hunter rumours
+ Treasure Trails capacity read empty). Sailing answers
port-tasks:assign/-release and sailing:grant-boat
(Pandemonium Jim cargo task 599 + raft grant were
dialogue-only). SEAMS.md updated.

Verified: go build ./..., go vet (affected), gofmt
clean, gopls per-file check clean (all touched files;
one multi-file invocation OOM-killed, rerun per-file),
race clean (skillcapes, smallbatch, herblore,
consumables, slayer full; sailing/construction/farming/
hunter 206 tests). Full suite once via
scripts/test-cache.sh --full (first run interrupted by a
runtime restart at ~20 packages, rerun complete),
counted from ~/workspace/phase206-tests.log: 127
packages ok, 0 FAIL, 7,936 top-level PASS + 1,567
subtests, 9 SKIP. Not live/phone-verified.

Inert/named gaps remaining (estimate ~198 named-gap
clauses): templated raid/minigame scenes, scoreboard
HUDs beyond the boss bar, group matchmaking, shared/PvP
minigame instances, kicked/leaving removal after the
leaving period and step-down completion timing (no
period duration data), book:open viewer,
league:pact-echo-hit and combat:consume-charge/
-melee-charge sparing (no producer data), PvP-world
map-flags bit, league region gating,
giants-foundry:process/-leave (temperature decay
semantics ungrounded), sailing:shipyard-visit and
sailing:pandemonium-tutorial-ship (shipyard-shown boat /
tutorial scene state), quest-song-of-the-elves:
claim-arianwyn, clans:release-guest, chatbox-driven
interfaces, in-process registries, Phase 200
engine-owned persistence limits stand.

## Phase 208 (2027-01-01): gap-fixing batch 8

Plan: docs/phases/PHASE208_PLAN.md. Census: ~188 named-gap
clauses remaining after Phase 207, hub census 239 literal
emit names / 828 listen names, 75 literal emit-only
(mostly notifications; candidates hand-checked), plus a
payload-shape census and a stale-gap scan. Highest impact
fixed: dead actions whose owner core already landed.
Content stays 685/685, quests 198/198. No verbatim
upstream imports. (Phase 207's own entry was never
appended here; its plan is docs/phases/PHASE207_PLAN.md.)

Gap fixes (5 groups): quest scene model swaps apply the
player NPC transformation (landed phase 81) — Demon
Slayer vision (Wally) and Corsair Colin/Gnocci scenes
transform on entry and clear on end, where the model id
was carried and dropped. Transformed players' equipment
refresh also sends the worn inventory
(SendWornInventory). Mortimer's clue modifier pushes a
TertiaryChanceRule multiplier (/^clue scroll/, boost) —
the carrier landed with the imbued ring of wealth rule,
the boost was computed and discarded. equipment:changed
typed shape for Ides of Milk (cowbell charge varbit) and
HolidayRewards (worn scan marks holiday pieces used),
map shape kept. equipment:effects typed shape for the
carpenter outfit (line appended to Lines), map shape
kept. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build (affected),
go vet (affected), gofmt clean, gopls per-file check
clean (all touched files), race clean (game/slayer 208
tests, construction Carpenter tests), affected package
tests pass. Full suite once via scripts/test-cache.sh
--full (first run interrupted by a runtime restart at 98
packages, rerun complete), counted from
~/workspace/phase208-tests.log: 127 packages ok, 0 FAIL,
7,945 top-level PASS + 1,567 subtests, 9 SKIP. Not
live/phone-verified.

Inert/named gaps remaining (estimate ~183 named-gap
clauses): templated raid/minigame scenes, scoreboard
HUDs beyond the boss bar, group matchmaking, shared/PvP
minigame instances, kicked/leaving removal after the
leaving period and step-down completion timing (no
period duration data), book:open viewer,
league:pact-echo-hit and combat:consume-charge/
-melee-charge sparing (no producer data), PvP-world
map-flags bit, league region gating,
giants-foundry:process/-leave (temperature decay
semantics ungrounded), song-of-the-elves:
claims-light-pillar (no player in payload), Below Ice
Mountain Marley stretch (transform step ungrounded),
quest music-track unlock table, chatbox-driven
interfaces, in-process registries, Phase 200
engine-owned persistence limits stand.

## Phase 209 (2027-01-01): gap-fixing batch 9

Plan: docs/phases/PHASE209_PLAN.md. Census: ~183 named-gap
clauses remaining after Phase 208, hub census 241 literal
emit names / 822 listen names, 74 literal emit-only (mostly
notifications / optional modifier hooks), plus a listen-only
scan and an Answered-flag scan. Highest impact fixed: dead
diary tasks and dead asks whose owner core already landed.
Content stays 685/685, quests 198/198. No verbatim upstream
imports.

Gap fixes (8 seams): diary:* answerers set Answered beside
Complete/Started/Done/Claimed (Herblore + Ectofuntus diary
bonuses required it, read false forever). Five diary-task
producers now emit: ferries:departed {player, route, from}
(Karamja), stealing-artefacts:handed-in (Kourend),
gnome-restaurant:delivered (Western), kharedst:teleported
(memoirs menu emit name; payload gains city beside
destination; Kourend), garden-of-tranquillity:
white-tree-fruit (Varrock). diary:tokkul asked before
Fight Cave, Inferno and TzHaar-Ket-Rak (both sites) TokKul
rewards — elite Karamja doubling never applied.
collection-log:kill-count answered from the category tally
(Group Ironman restrictions asked). SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build (affected),
go vet (affected), gofmt clean, gopls per-file check clean
(all touched files), race clean (achievementdiaries +
collectionlog full; smallbatch 209 tests). Full suite once
via scripts/test-cache.sh --full, counted from
~/workspace/phase209-tests.log: 127 packages ok, 0 FAIL,
7,951 top-level PASS + 1,567 subtests, 9 SKIP. Not
live/phone-verified.

Inert/named gaps remaining (estimate ~175 named-gap
clauses): templated raid/minigame scenes, scoreboard HUDs
beyond the boss bar, group matchmaking, shared/PvP
minigame instances, kicked/leaving removal after the
leaving period and step-down completion timing (no period
duration data), book:open viewer, league:pact-echo-hit and
combat:consume-charge/-melee-charge sparing (no producer
data), PvP-world map-flags bit, league region gating,
giants-foundry:process/-leave, song-of-the-elves:
claims-light-pillar, Trouble Brewing game-end producer
(no game loop), random-event completion/rewards (mime
etc.; emotes:unlock askerless), adminpanel:
teleport-destinations contributors (no panel asker),
chatbox-driven interfaces, in-process registries, Phase 200
engine-owned persistence limits stand.

## Phase 210 (2027-01-01): gap-fixing batch 10

Plan: docs/phases/PHASE210_PLAN.md. Census: ~175 named-gap
clauses remaining after Phase 209, hub census 235 literal
emit names / 828 listen names, 73 literal emit-only (mostly
notifications / optional modifier hooks), 175 listen-only by
mention scan, plus a payload-shape census both directions.
Highest impact fixed: dead actions whose owner core already
landed. Content stays 685/685, quests 198/198. No verbatim
upstream imports.

Gap fixes (4 groups, 7 seams): equipment:changed now
carries diffed change detail (Equipped/ItemID/Slot; first
refresh baseline, login-worn gear not credited) — Varrock
spottier-cape diary task reachable, Ardougne salve detail
live; Shadow of the Storm equipment:changed typed shape
(darklight-removal scene). interface:closed typed shape
(value/pointer) for Patchy, Book of scrolls busy varbit and
transform-ring unmorph (shared interfaceClosed210; map
kept). Fallen from Grace bootstrap *game.Player shape (flag
varps on login; map kept). BankPin agent:advance-time typed
shape by reflection (PIN timers move under advance_time,
HandledBy marked; map kept). SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build (affected),
go vet (affected), gofmt clean, gopls per-file check clean
(all touched files), race clean (game equipment tests,
smallbatch/interface 210 tests), affected package tests
pass (game, interfaces, achievementdiaries). Full suite
once via scripts/test-cache.sh --full (first run
sigterm-interrupted at 107 packages with one unrelated
cmd/server run-energy timing flake, TestDisconnectSaves-
MovedPosition, passing rerun alone; rerun complete),
counted from ~/workspace/phase210-tests.log: 127 packages
ok, 0 FAIL, 7,963 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~168 named-gap
clauses): templated raid/minigame scenes, scoreboard HUDs
beyond the boss bar, group matchmaking, shared/PvP minigame
instances, kicked/leaving removal after the leaving period
and step-down completion timing (no period duration data),
book:open viewer, league:pact-echo-hit and
combat:consume-charge/-melee-charge sparing (no producer
data), PvP-world map-flags bit, league region gating,
giants-foundry:process/-leave, song-of-the-elves:
claims-light-pillar, Trouble Brewing game-end producer,
random-event completion/rewards, adminpanel:
teleport-destinations contributors, chatbox-driven
interfaces, in-process registries, Phase 200 engine-owned
persistence limits stand.

## Phase 211 (2027-01-01): gap-fixing batch 11

Plan: docs/phases/PHASE211_PLAN.md. Census: ~168 named-gap
clauses remaining after Phase 210, hub census 234 literal
emit names / 828 listen names, 73 literal emit-only (mostly
notifications / optional modifier hooks), plus a
payload-shape census both directions and a diary-producer
payload check. Highest impact fixed: dead actions whose
owner core already landed. Content stays 685/685, quests
198/198. No verbatim upstream imports.

Gap fixes (3 groups): storage:contents typed answer
(Contents []game.Item + Handled) for StorageItems
containers matched by payload Item name (tackle box etc.;
map amount kept) and the looting bag gated on the payload
Item being the bag — Entrana's ferry refused every bag
and tackle box, empty or not, because the bag answered
[]graveItem196 through reflection and never set Handled,
and StorageItems only answered the map shape.
setPayloadField197 type guard (assignable/convertible
check before reflect Set; mismatch skips, not panics).
charter-ships:arrived from/to as slug strings (was
*destination with unexported slug; Karamja shipyard
charter diary task unreachable). SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build (affected),
go vet (affected), gofmt clean, gopls per-file check clean
(all touched files), race clean (charterships + entrana
full; smallbatch 211 tests), affected tests pass. Full
suite once via scripts/test-cache.sh --full, counted from
~/workspace/phase211-tests.log: 127 packages ok, 0 FAIL,
7,974 top-level PASS + 1,567 subtests, 9 SKIP. Not
live/phone-verified.

Inert/named gaps remaining (estimate ~165 named-gap
clauses): templated raid/minigame scenes, scoreboard HUDs
beyond the boss bar, group matchmaking, shared/PvP minigame
instances, kicked/leaving removal after the leaving period
and step-down completion timing (no period duration data),
book:open viewer, league:pact-echo-hit and
combat:consume-charge/-melee-charge sparing (no producer
data), PvP-world map-flags bit, league region gating,
giants-foundry:process/-leave, song-of-the-elves:
claims-light-pillar, Trouble Brewing game-end producer,
random-event completion/rewards, adminpanel:
teleport-destinations contributors, chatbox-driven
interfaces, in-process registries, Phase 200 engine-owned
persistence limits stand.

## Phase 212 (2027-01-01): gap-fixing batch 12

Plan: docs/phases/PHASE212_PLAN.md. Census: ~165 named-gap
clauses remaining after Phase 211, hub census 240 literal
emit names / 828 listen names, 75 literal emit-only, 110
listen-only by mention scan, plus a diary-producer payload
check (listener field reads vs producer keys). Highest
impact fixed: dead actions whose owner core already
landed. Content stays 685/685, quests 198/198. No verbatim
upstream imports.

Gap fixes (3 groups): combat-achievements:kill emitted
from killCount195 for byEvent labels only (Zulrah,
Scurrius, Skotizo, Vardorvis, Nex, Amoxliatl, Abyssal
Sire, Araxxor, Doom of Mokhaiotl, Royal Titans,
Wintertodt, Moons of Peril, CoX/ToB/ToA; count synced
except Vardorvis (Awakened); non-byEvent silent so the CA
NPC-death counter does not double-count) plus
Callisto/Venenatis/Vet'ion by death NPC name — CA counts
and the Western Zulrah diary task were dead.
fishing-trawler:catch-awarded whole-award fish slice
[{itemId, amount}] once per net payout, empty included
(was per-manta {item: "raw_mantaray"}; Ardougne manta
stage never recorded). Arceuus Library hand-in accepted
by customer name beside npcId (producer sends the name;
Kourend task never completed). SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build (affected),
go vet (affected), gofmt clean, gopls per-file check clean
(all touched files), race clean (smallbatch 212 tests,
achievementdiaries 212/Kourend tests), affected tests pass
(smallbatch, achievementdiaries, combatachievements).
Full suite once via scripts/test-cache.sh --full, counted
from ~/workspace/phase212-tests.log: 127 packages ok, 0 FAIL,
7,977 top-level PASS + 1,567 subtests, 9 SKIP. Not
live/phone-verified.

Inert/named gaps remaining (estimate ~162 named-gap
clauses): byEvent CA producers without a killCount195
label (Tempoross, TzTok-Jad, TzKal-Zuk, TzHaar-Ket-Rak,
Hunllef variants, Fortis Colosseum, wilderness single
variants, raid mode variants), templated raid/minigame
scenes, scoreboard HUDs beyond the boss bar, group
matchmaking, shared/PvP minigame instances, kicked/leaving
removal and step-down timing, book:open viewer,
league:pact-echo-hit and combat charge sparing, PvP-world
map-flags bit, league region gating,
giants-foundry:process/-leave,
song-of-the-elves:claims-light-pillar, Trouble Brewing
game-end producer, random-event completion/rewards,
adminpanel:teleport-destinations contributors,
chatbox-driven interfaces, in-process registries, Phase 200
engine-owned persistence limits stand.

## Phase 213 (2027-01-01): gap-fixing batch 13

Plan: docs/phases/PHASE213_PLAN.md. Census: ~162 named-gap
clauses remaining after Phase 212, hub census 235 literal
emit names / 828 listen names, 73 literal emit-only, 110
listen-only never mentioned elsewhere. Highest impact
fixed: the byEvent Combat Achievements producers Phase 212
named as still missing. Content stays 685/685, quests
198/198. No verbatim upstream imports.

Gap fixes (3 groups): combat-achievements:kill from the
completion cores — Tempoross subdue, Crystalline/Corrupted
Hunllef by Gauntlet mode, Fortis Colosseum Sol kill,
TzKal-Zuk, TzTok-Jad and TzHaar-Ket-Rak finite challenge,
count synced from the persisted tally (new
tzhaar:fight-cave-completions and
tzhaar-ket-rak:completions counters; Ket-Rak infinite
kills silent). Wilderness single variants Artio/Spindel/
Calvar'ion count for Callisto/Venenatis/Vet'ion, per the
CA collection-log pairing. combat-achievements:kill-count
answerer for every smallbatch byEvent monster with a
per-monster tally (Phase 212 + 213 sets), so pre-existing
tallies restore into CA on login; the shared Wilderness
counter (Scorpia included) cannot answer per-monster.
SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build (affected),
go vet (affected), gofmt clean, gopls per-file check clean
(all touched files), race clean (smallbatch 212/213
tests), affected tests pass (smallbatch,
combatachievements). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase213-tests.log: 127 packages ok, 0 FAIL,
7,979 top-level PASS + 1,567 subtests, 9 SKIP. Not
live/phone-verified.

Inert/named gaps remaining (estimate ~158 named-gap
clauses): raid mode variants (CM/EM/HM/XM, cores track no
mode), Ket-Rak infinite kills, Wilderness per-boss
tallies, templated raid/minigame scenes, scoreboard HUDs
beyond the boss bar, group matchmaking, shared/PvP
minigame instances, kicked/leaving removal and step-down
timing, book:open viewer, league:pact-echo-hit and combat
charge sparing, PvP-world map-flags bit, league region
gating, giants-foundry:process/-leave, song-of-the-elves:
claims-light-pillar, Trouble Brewing game-end producer,
random-event completion/rewards, adminpanel:
teleport-destinations contributors, chatbox-driven
interfaces, in-process registries, Phase 200 engine-owned
persistence limits stand.

## Phase 214 (2027-01-01): gap-fixing batch 14

Plan: docs/phases/PHASE214_PLAN.md. Census: ~158 named-gap
clauses remaining after Phase 213, hub census 240 literal
emit names / 828 listen names, 75 literal emit-only, 110
listen-only never mentioned elsewhere, plus a
diary-producer payload check and a reward-shop give check.
Highest impact fixed: dead actions whose owner core already
landed. Content stays 685/685, quests 198/198. No verbatim
upstream imports.

Gap fixes (3 groups): Miscellania approval seam —
miscApproval198 reads the value key (0-127) Throne of
Miscellania answers beside approval (it always fell back
to its own default-100 attribute), and approval-changed
carries value/max beside the percent for the Fremennik
diary. Shades of Mort'ton pyre burn emits
shades-of-mortton:pyre-logs and -cremated {player, wood,
remains, level} and consumes held pyre logs of any wood
(quest stages 75/80, Morytania magic/redwood diary task
and the Treasure Trails challenge were dead; magic/redwood
logs alone did not even pass the old name check).
Reward shops give their items: Barbarian Assault granite
body (10564), Mage Training Arena master wand (6914) /
infinity top (6916), and MTA's Bones to Peaches Magic
check runs before points move. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build (affected),
go vet (affected), gofmt clean, gopls per-file check clean
(all touched files), race clean (smallbatch 214 tests),
affected tests pass (smallbatch, achievementdiaries,
quests). Full suite once via scripts/test-cache.sh --full,
counted from ~/workspace/phase214-tests.log: 127 packages
ok, 0 FAIL, 7,982 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~155 named-gap
clauses): raid mode variants (CM/EM/HM/XM, cores track no
mode), Ket-Rak infinite kills, Wilderness per-boss
tallies, templated raid/minigame scenes, scoreboard HUDs
beyond the boss bar, group matchmaking, shared/PvP
minigame instances, kicked/leaving removal and step-down
timing, book:open viewer, league:pact-echo-hit and combat
charge sparing, PvP-world map-flags bit, league region
gating, giants-foundry:process/-leave, song-of-the-elves:
claims-light-pillar, Trouble Brewing game-end producer,
random-event completion/rewards, adminpanel:
teleport-destinations contributors, chatbox-driven
interfaces, in-process registries, Phase 200
engine-owned persistence limits stand.

## Phase 215 (2027-01-01): gap-fixing batch 15

Plan: docs/phases/PHASE215_PLAN.md. Census: ~155 named-gap
clauses remaining after Phase 214, hub census 226 literal
emit names / 828 listen names, 74 literal emit-only, 110
listen-only never mentioned elsewhere, plus a
quest/smallbatch no-other-mention listener check.
Highest impact fixed: quest seams whose owner core
already landed but never emits or asks. Content stays
685/685, quests 198/198. No verbatim upstream imports.

Gap fixes (3 groups): sailing:port-task-completed
{player, task:{id, name, type}} from courier completion
and bounty hand-in (Prying Times delivery task 600).
Moons of Peril asks moons-of-peril:can-enter before
moon-kill credit and the lunar chest (default allowed
when unanswered) and emits moons-of-peril:killed
{player, moon slug} on a credited kill (Perilous Moons
answers/counts; camps-open still unasked, no camps
core). Giants' Foundry asks giants-foundry:mould-access
at start-sword (default allowed unanswered), enforces
hammer/grind/polish tool order with giants-foundry:
tool-check on wrong-tool work (Sleeping Giants' stop
honoured), and hand-in requires the finished stage;
commission/discard reset tool stage. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch + sailing 215 tests), affected tests pass
(smallbatch, sailing, quests). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase215-tests.log: 127 packages ok, 0 FAIL,
7,985 top-level PASS + 1,567 subtests, 9 SKIP. Not
live/phone-verified.

Inert/named gaps remaining (estimate ~152 named-gap
clauses): raid mode variants (CM/EM/HM/XM, cores track no
mode), Ket-Rak infinite kills, Wilderness per-boss
tallies, templated raid/minigame scenes, scoreboard HUDs
beyond the boss bar, group matchmaking, shared/PvP
minigame instances, kicked/leaving removal and step-down
timing, book:open viewer, league:pact-echo-hit and combat
charge sparing, PvP-world map-flags bit, league region
gating, giants-foundry:process/-leave,
moons-of-peril:camps-open, song-of-the-elves:
claims-light-pillar, Trouble Brewing game-end producer,
random-event completion/rewards, adminpanel:
teleport-destinations contributors, chatbox-driven
interfaces, in-process registries, Phase 200
engine-owned persistence limits stand.

## Phase 216 (2027-01-01): gap-fixing batch 16

Plan: docs/phases/PHASE216_PLAN.md. Census: ~152 named-gap
clauses remaining after Phase 215, hub census 246 literal
emit names / 828 listen names, 75 literal emit-only, 168
listen-only never mentioned elsewhere, plus an owner-core
check. Highest impact fixed: owner cores that landed
without answering, completing or processing. Content stays
685/685, quests 198/198. No verbatim upstream imports.

Gap fixes (3 groups): fishing:barehand-unlocked answered
from Otto's fishing lesson (typed + map; barehand harpoon
fishing was locked forever) and bow firemaking now
requires Otto's firemaking lesson. Random-event NPCs
(Genie, Sergeant Damien, Mime, Rick Turpentine,
Mysterious Old Man, Evil Bob) complete the matching
active event on Talk-to through the shared reward core
and clear unpaid on Dismiss (spawned events could only
expire; Maze/Pillory still message-only). Giants' Foundry
listens to giants-foundry:process/-leave: a live preform
cools 1 per 10 workshop ticks, leave resets the counter,
lava pool heats +30 and waterfall cools -30 post-quest
(clamped 0-100), and the right tool at the wrong
temperature raises giants-foundry:tool-check instead of
progressing (temperature was fixed at 50). SEAMS.md
updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch + firemaking 216/BowLighting tests), affected
tests pass (smallbatch, firemaking, fishing, quests).
Full suite once via scripts/test-cache.sh --full, counted
from ~/workspace/phase216-tests.log: 127 packages ok, 0
FAIL, 7,988 top-level PASS + 1,567 subtests, 9 SKIP. Not
live/phone-verified.

Inert/named gaps remaining (estimate ~149 named-gap
clauses): raid mode variants (CM/EM/HM/XM, cores track no
mode), Ket-Rak infinite kills, Wilderness per-boss
tallies, templated raid/minigame scenes, scoreboard HUDs
beyond the boss bar, group matchmaking, shared/PvP
minigame instances, kicked/leaving removal and step-down
timing, book:open viewer, league:pact-echo-hit and combat
charge sparing, PvP-world map-flags bit, league region
gating, moons-of-peril:camps-open, song-of-the-elves:
claims-light-pillar, Trouble Brewing game-end producer,
Maze/Pillory random-event scenes and per-event reward
tables, adminpanel:teleport-destinations contributors,
chatbox-driven interfaces, in-process registries, Phase
200 engine-owned persistence limits stand.

## Phase 217 (2027-01-02): gap-fixing batch 17

Plan: docs/phases/PHASE217_PLAN.md. Census: ~149 named-gap
clauses remaining after Phase 216, hub census 309 literal
emit names / 845 listen names, 72 literal emit-only, 101
listen names mentioned nowhere else, plus an owner-core
check. Highest impact fixed: cores that landed without
their producer, protection or cold. Content stays
685/685, quests 198/198. No verbatim upstream imports.

Gap fixes (3 groups): Mime completion emits
emotes:unlock walking glassbox/climbrope/lean/glasswall
to the first fresh unlock and Drill Demon emits its
shared varbit (Emotes answered, nothing produced; those
emotes were locked forever). Serpentine helm immunity
now refreshes the player poison clock's brief protection
(poison and venom) only while charged with scales worn;
upkeep previously called StartPoisonImmunity, the NPC
timer player checks never read, even uncharged, so a
charged helm gave no immunity. Wintertodt gains warmth
(100 on entry, drains 1 per 10 ticks inside, brazier
+25, empty warmth bites 2 per 10 ticks) and asks
ring-of-life:activate when a bite would leave a tenth
of Hitpoints (the low-warmth save had no asker; inside
cost nothing). SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 217 + Random216 tests), affected tests pass
(smallbatch, achievementdiaries). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase217-tests.log: 127 packages ok, 0
FAIL, 7,991 top-level PASS + 1,567 subtests, 9 SKIP. Not
live/phone-verified.

Inert/named gaps remaining (estimate ~146 named-gap
clauses): raid mode variants (CM/EM/HM/XM, cores track no
mode), Ket-Rak infinite kills, Wilderness per-boss
tallies, templated raid/minigame scenes, scoreboard HUDs
beyond the boss bar, group matchmaking, shared/PvP
minigame instances, kicked/leaving removal and step-down
timing, book:open viewer, league:pact-echo-hit and combat
charge sparing, PvP-world map-flags bit, league region
gating, moons-of-peril:camps-open, song-of-the-elves:
claims-light-pillar, Trouble Brewing game-end producer,
Maze/Pillory random-event scenes and per-event reward
tables, gravedigger/Stronghold emote unlock producers,
adminpanel:teleport-destinations contributors,
chatbox-driven interfaces, in-process registries, Phase
200 engine-owned persistence limits stand.

## Phase 218 (2027-01-02): gap-fixing batch 18

Plan: docs/phases/PHASE218_PLAN.md. Census: ~146 named-gap
clauses remaining after Phase 217, hub census 665 literal
emit names / 826 listen names, plus an owner-core check.
Highest impact fixed: cores that landed without their
producer or asker. Content stays 685/685, quests 198/198.
No verbatim upstream imports.

Gap fixes (3 groups): gravedigger random event added
(Leo, appended so chooser indices do not shift) and its
completion walks Zombie Walk then Zombie Dance via
emotes:unlock; Stronghold of Security claims and login
now emit emotes:unlock with the sos_emote_* names beside
the raw varbit send (Emotes persistence never recorded
Idea/Stamp/Flap/Doh). Trouble Brewing gains a game loop:
joining starts a game, talking to your captain brews one
rum from a full ingredient set (consumed across slots),
Honest Jimmy ends the game emitting
trouble-brewing:completed {won: brews>0, brews} and
clears the team (the pieces payer and Morytania diary
listener had no producer; vat scene/team score remain
named gaps). ::tele <name>/list now asks
adminpanel:teleport-destinations, merging the map and
typed contributor shapes (typed payload moved to the
leaf teleportdest package, aliased in upstreamdelta, so
the asker does not reorder plugin registration — the
first full-suite run caught exactly that). SEAMS.md
updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 218/Random216, shortcuts/admincommands 218),
affected tests pass (smallbatch, shortcuts,
admincommands, upstreamdelta, achievementdiaries,
cmd/server plugin wiring). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase218-tests.log: 127 packages ok, 0
FAIL, 7,995 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~143 named-gap
clauses): raid mode variants (CM/EM/HM/XM, cores track no
mode), Ket-Rak infinite kills, Wilderness per-boss
tallies, templated raid/minigame scenes, scoreboard HUDs
beyond the boss bar, group matchmaking, shared/PvP
minigame instances, kicked/leaving removal and step-down
timing, book:open viewer, league:pact-echo-hit and combat
charge sparing, PvP-world map-flags bit, league region
gating, moons-of-peril:camps-open,
song-of-the-elves:claims-light-pillar, Trouble Brewing
vat scene/team score, Maze/Pillory random-event scenes
and per-event reward tables, chatbox-driven interfaces,
in-process registries, Phase 200 engine-owned
persistence limits stand.

## Phase 219 (2027-01-02): gap-fixing batch 19

Plan: docs/phases/PHASE219_PLAN.md. Census: ~143 named-gap
clauses remaining after Phase 218, hub census 430 literal
emit names / 840 listen names. Highest impact fixed:
named gaps whose owner core landed without its answerer,
completion or viewer. Content stays 685/685, quests
198/198. No verbatim upstream imports.

Gap fixes (3 groups): Song of the Elves answers
song-of-the-elves:claims-light-pillar while in progress
(Mourning's End Part II payload now carries the player)
and handles the Pillar of Light search itself then;
before/after, ME2's search stands. Maze/Pillory random
events gain completion cores: Maze sets a shrine target
and 180s deadline on start, arrival pays the shared
reward plus time-scaled coins, expiry clears unpaid;
Pillory sets three shape locks answered via
::pillory <shape> (Unlock prompt on a Pillory object),
third lock completes. Scenes remain named gaps.
book:open gains a viewer: ReadingBooks answers with a
dialogue-box page (title + summary, handled=true), chat
fallback without a dialogue manager; the book interface
remains a named gap. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 219/218/Random, quests 219), affected tests
pass (smallbatch, quests). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase219-tests.log: 127 packages ok, 0
FAIL, 7,999 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~140 named-gap
clauses): raid mode variants (CM/EM/HM/XM, cores track no
mode), Ket-Rak infinite kills, Wilderness per-boss
tallies, templated raid/minigame scenes, scoreboard HUDs
beyond the boss bar, group matchmaking, shared/PvP
minigame instances, kicked/leaving removal and step-down
timing, league:pact-echo-hit and combat charge sparing,
PvP-world map-flags bit, league region gating,
moons-of-peril:camps-open, Trouble Brewing vat scene/team
score, Maze/Pillory scenes and per-event reward tables,
chatbox-driven interfaces, in-process registries, Phase
200 engine-owned persistence limits stand.

## Phase 220 (2027-01-02): gap-fixing batch 20

Plan: docs/phases/PHASE220_PLAN.md. Census: ~140 named-gap
clauses remaining after Phase 219; dead-listener census
(OnCustomEvent names with no literal emitter) plus the
Phase 219 remaining list. Highest impact fixed: cores
with a shared/missing tally, an unguarded death counter,
or an answerer nobody asks. Content stays 685/685, quests
198/198. No verbatim upstream imports.

Gap fixes (3 groups): Wilderness bosses gain per-boss
persisted tallies (shared tally kept), per-boss kill-count
message, pet roll from the dead boss's pet item (was
always Callisto's), CA byEvent kill with group count
synced (Callisto+Artio, Venenatis+Spindel,
Vet'ion+Calvar'ion; Scorpia silent), and a
combat-achievements:kill-count restore answerer for the
three group totals. TzHaar-Ket-Rak counts only Jad deaths
(any NPC death advanced a run before); infinite kills
update the boss HUD, and a failed infinite respawn ends
the run with its TokKul instead of stalling forever.
::moons camp in Neypotzli asks moons-of-peril:camps-open
(explicit false refuses, unanswered allowed) and rests
the player (run energy) at an open camp; camp
scene/supplies remain named gaps. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 220/212/213/219), affected tests pass
(smallbatch). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase220-tests.log: 127 packages ok, 0
FAIL, 8,002 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~137 named-gap
clauses): raid mode variants (CM/EM/HM/XM, cores track no
mode), templated raid/minigame scenes, scoreboard HUDs
beyond the boss bar, group matchmaking, shared/PvP
minigame instances, kicked/leaving removal and step-down
timing, league:pact-echo-hit and combat charge sparing,
PvP-world map-flags bit (value unverified), league region
gating, Trouble Brewing vat scene/team score, Maze/
Pillory scenes and per-event reward tables, Moons camp
scene/supplies, chatbox-driven interfaces, in-process
registries, Phase 200 engine-owned persistence limits
stand.

## Phase 221 (2027-01-02): gap-fixing batch 21

Plan: docs/phases/PHASE221_PLAN.md. Census: ~137 named-gap
clauses remaining after Phase 220; highest impact fixed:
a mode the raid cores never track, a grouping removal
that never happens, and a team score that was a solo
tally. Content stays 685/685, quests 198/198. No verbatim
upstream imports.

Gap fixes (3 groups): raid mode variants — CoX challenge,
ToB entry/hard, ToA entry/expert start from the raid
commands (::cox cm, ::tob hard, ::toa expert; em/hm/xm/
story aliases), run mode tracked per player, persisted
per-mode completion counters, mode combat-achievements:
kill emitted count-synced, kill-count restore covers the
five mode monsters, completed payload carries mode,
status lists mode tallies, leave/entry clears the run
mode; mode reward scaling/rooms remain named gaps.
Grouping kicked/leaving removal: marks carry persisted
kickedAt/leavingAt timestamps (legacy marks stamped on
first sweep), a 7-day core removal period, sweep on
login and grouping:get removes lapsed members, leader
handover skips kicked/leaving successors (step-down
first), empty group dissolves. Trouble Brewing team
score: shared red/blue score, brewing adds to the team,
finishing compares the opposing score (won only when
ahead, draw flagged, teamScore/opposingScore in the
payload), scores reset after the last participant
finishes; vat scene remains a named gap. SEAMS.md
updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 221/218, interfaces 221/205/204), affected
tests pass (smallbatch, interfaces). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase221-tests.log: 127 packages ok, 0
FAIL, 8,005 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~134 named-gap
clauses): templated raid/minigame scenes, raid mode
reward scaling and mode rooms, scoreboard HUDs beyond
the boss bar, group matchmaking, shared/PvP minigame
instances, league:pact-echo-hit and combat charge
sparing, PvP-world map-flags bit (value unverified),
league region gating, Trouble Brewing vat scene, Maze/
Pillory scenes and per-event reward tables, Moons camp
scene/supplies, chatbox-driven interfaces, in-process
registries, Phase 200 engine-owned persistence limits
stand.

## Phase 222 (2027-01-02): gap-fixing batch 22

Plan: docs/phases/PHASE222_PLAN.md. Census: ~134 named-gap
clauses remaining after Phase 221; highest impact fixed:
a raid mode that paid like a normal run, a camp with no
supplies, and regions that unlocked for free. Content
stays 685/685, quests 198/198. No verbatim upstream
imports.

Gap fixes (3 groups): raid mode reward scaling — entry
pays half coins and half unique chance, challenge/hard
pay 3/2, expert pays double, normal unchanged, completed
payload carries rewardScale beside mode; mode rooms
remain a named gap. Moons camp supplies: ::moons supplies
at an open Neypotzli camp restores Hitpoints, Prayer and
run energy and hands over a prayer potion and two
monkfish, once per lunar-chest cycle (persisted claim
counter; next claim needs another chest), emitting
moons-of-peril:supplies; camp scene remains a named gap.
League region gating: ::league unlock now requires league
points by unlock order (500 for the third region rising
to 30000 for the last, core table; points gate, not
spent) with the requirement named on refusal, and
LeagueMode answers league:region {player, region,
unlocked} (starters always, unknown never) so content
can gate on it. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 222/221), affected tests pass (smallbatch).
Full suite once via scripts/test-cache.sh --full, counted
from ~/workspace/phase222-tests.log: 127 packages ok, 0
FAIL, 8,008 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~131 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, group
matchmaking, shared/PvP minigame instances,
league:pact-echo-hit and combat charge sparing, PvP-world
map-flags bit (value unverified), league region gating
consumers beyond the league:region answerer, Trouble
Brewing vat scene, Maze/Pillory scenes and per-event
reward tables, Moons camp scene, chatbox-driven
interfaces, in-process registries, Phase 200
engine-owned persistence limits stand.

## Phase 223 (2027-01-02): gap-fixing batch 23

Plan: docs/phases/PHASE223_PLAN.md. Census: ~131 named-gap
clauses remaining after Phase 222; highest impact fixed:
an unanswered pact-echo guard with no producer, sparing
asks with no answerer, and one reward for every random
event. Content stays 685/685, quests 198/198. No verbatim
upstream imports.

Gap fixes (3 groups): league pact echo — ::league pact
echo|none (persisted, league only); a landed accurate hit
queues a marked fixed-damage echo (half total, min 1,
delay 1, no XP), LeagueMode answers league:pact-echo-hit
so Nature's recurve / Drygore blowpipe skip echoes;
echoes never re-echo. Ava's sparing — AvasAccumulator
answers combat:consume-charge (recovery rate 60/72/80,
ranged charged weapons only) and ranged:ammo-saving
(per-unit roll). Per-event random-event rewards — coin
table beside the mystery-box core (maze 2000 down to
talk-to 500), completed payload carries coins. SEAMS.md
updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 223/222), affected tests pass (smallbatch).
Full suite once via scripts/test-cache.sh --full, counted
from ~/workspace/phase223-tests.log: 127 packages ok, 0
FAIL, 8,011 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~128 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, group
matchmaking, shared/PvP minigame instances, other
Demonic Pacts/masteries, melee/magic charge sparing,
PvP-world map-flags bit (value unverified), league region
gating consumers, Trouble Brewing vat scene, Maze/Pillory
scenes, Moons camp scene, chatbox-driven interfaces,
in-process registries, Phase 200 engine-owned persistence
limits stand.

## Phase 224 (2027-01-02): gap-fixing batch 24

Plan: docs/phases/PHASE224_PLAN.md. Census: ~128 named-gap
clauses remaining after Phase 223; highest impact fixed:
two more Demonic Pacts beside echo, the melee/magic half
of charge sparing, and a consumer for region unlocks.
Content stays 685/685, quests 198/198. No verbatim
upstream imports.

Gap fixes (3 groups): leech pact — ::league pact leech;
a landed accurate hit heals a tenth of its total (min 1,
core table), capped at max Hitpoints, overheal never
lowered, echo hits never leech. Sparing pact —
::league pact sparing; LeagueMode answers
combat:melee-charge sparing a melee/magic charge 25%
(core table), Ava's ranged charged weapons excluded so a
swing never rolls twice (every asker emits melee-charge
+ consume-charge with one query map; only the first name
is answered). Region travel — ::league travel <region>
teleports to the region capital (core table) only when
unlocked, locked/unknown/non-league refuse,
league:travelled emitted; walking across a locked border
remains ungated. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 224/223/222), affected tests pass
(smallbatch). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase224-tests.log: 127 packages ok, 0
FAIL, 8,014 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~125 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, group
matchmaking, shared/PvP minigame instances, other
Demonic Pacts/combat masteries beyond echo/leech/
sparing, walking into a locked league region, PvP-world
map-flags bit (value unverified), Trouble Brewing vat
scene, Maze/Pillory scenes, Moons camp scene,
chatbox-driven interfaces, in-process registries, Phase
200 engine-owned persistence limits stand.

## Phase 225 (2027-01-02): gap-fixing batch 25

Plan: docs/phases/PHASE225_PLAN.md. Census: ~125 named-gap
clauses remaining after Phase 224; highest impact fixed:
two more Demonic Pacts beside echo/leech/sparing, a
scoreboard for the Trouble Brewing team score, and group
matchmaking beside invite-only grouping. Content stays
685/685, quests 198/198. No verbatim upstream imports.

Gap fixes (3 groups): siphon pact — ::league pact siphon;
a landed accurate hit restores Prayer a tenth of its
total (min 1, core table), capped at max Prayer, overheal
never lowered. Momentum pact — ::league pact momentum; a
landed accurate hit adds 5 special-attack energy (core
table), capped at 100. Echo hits trigger neither.
Trouble Brewing scoreboard — ::trouble and
trouble-brewing:scoreboard report red/blue scores, in-game
counts, the leader (or level) and the player's team/brews;
vat scene remains a named gap. Group matchmaking —
grouping:matchmake queues groupless/solo players per
activity (target size from payload, activity maxSize, or
2, capped at the group cap), a full queue forms a group
led by the first queued with grouping:can-join gating
joins and grouping:matched emitted; cancel, logout,
::group matchmake and ::group unqueue dequeue; queues are
in-process. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 225/224/223/221, interfaces 225/221),
affected tests pass (smallbatch, interfaces). Full suite
once via scripts/test-cache.sh --full, counted from
~/workspace/phase225-tests.log: 127 packages ok, 0
FAIL, 8,017 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~122 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar and Trouble
Brewing, shared/PvP minigame instances, other Demonic
Pacts/combat masteries beyond echo/leech/sparing/siphon/
momentum, walking into a locked league region, PvP-world
map-flags bit (value unverified), Trouble Brewing vat
scene, Maze/Pillory scenes, Moons camp scene,
chatbox-driven interfaces, in-process registries
(matchmaking queues included), Phase 200 engine-owned
persistence limits stand.

## Phase 226 (2027-01-02): gap-fixing batch 26

Plan: docs/phases/PHASE226_PLAN.md. Census: ~122 named-gap
clauses remaining after Phase 225; highest impact fixed:
walking into a locked league region, two more Demonic
Pacts, and a Soul Wars souls score with scoreboard.
Content stays 685/685, quests 198/198. No verbatim
upstream imports.

Gap fixes (3 groups): locked-region walking gate — a
core-table surface region classifier (unknown, underground
and instance tiles classify as no region and stay open);
on a map-square crossing into a locked region from an
unlocked or unclassified tile, a league character is put
back on the tile they crossed from, their route is
cleared, they are told the region is locked, and
league:region-blocked is emitted; already inside locked
ground is never trapped and non-league characters are
never gated. Swift pact — ::league pact swift; a landed
accurate hit restores 5% run energy (core table), capped
at 100. Greed pact — ::league pact greed; a landed
accurate hit pays coins a tenth of its total (min 1, core
table). Echo hits trigger neither. Soul Wars souls
scoreboard — portal joins register the shared red/blue
counts (rejoin moves, logout removes, last leave resets
the souls score), soul-wars:offer-soul offers a soul for
the player's team while inside, and ::soulwars score /
soul-wars:scoreboard report souls, counts, the leader (or
level) and the player's team; avatar/graveyard scene
remains a named gap. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 226/225/224), affected tests pass
(smallbatch). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase226-tests.log: 127 packages ok, 0
FAIL, 8,021 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~119 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing and Soul Wars, shared/PvP minigame instances,
other Demonic Pacts/combat masteries beyond echo/leech/
sparing/siphon/momentum/swift/greed, region classifier
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, Maze/Pillory scenes, Moons camp
scene, chatbox-driven interfaces, in-process registries
(matchmaking queues, Soul Wars counts included), Phase
200 engine-owned persistence limits stand.

## Phase 227 (2027-01-02): gap-fixing batch 27

Plan: docs/phases/PHASE227_PLAN.md. Census: ~119 named-gap
clauses remaining after Phase 226; highest impact fixed:
a Last Man Standing game that can actually end, two more
Demonic Pacts, and a Clan Wars battle scoreboard.
Content stays 685/685, quests 198/198. No verbatim
upstream imports.

Gap fixes (3 groups): LMS alive registry and
last-standing win — joining registers the fighter
(rejoin idempotent), defeat/logout removes them, and a
lone survivor of a game that peaked at two or more wins
(wins counter, 50-point core bonus, inside flag cleared,
last-man-standing:won emitted, registry reset); a solo
entrant who leaves wins nothing; ::lms score /
last-man-standing:scoreboard report alive count and the
asking player's points/wins/rank; fog/load-out scene
remains a named gap. Fury pact — ::league pact fury; a
landed accurate hit raises current Strength by 1, capped
at max+5 (core table), never lowering a higher boost.
Ward pact — ::league pact ward; a landed accurate hit
grants brief poison+venom protection (10s core table) on
the player poison clock. Echo hits trigger neither. Clan
Wars battle scoreboard — ::clanwars score /
clan-wars:scoreboard report clans in battle, total and
per-clan fighters, the leading clan ("" on a tie), and
clan/personal wins; logout mid-battle removes the ghost
fighter; arena scene remains a named gap. SEAMS.md
updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 227/226/225), affected tests pass
(smallbatch). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase227-tests.log: 127 packages ok, 0
FAIL, 8,024 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~116 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing and Clan Wars,
shared/PvP minigame instances, other Demonic
Pacts/combat masteries beyond echo/leech/sparing/
siphon/momentum/swift/greed/fury/ward, region classifier
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Maze/Pillory scenes, Moons camp scene,
chatbox-driven interfaces, in-process registries
(matchmaking queues, Soul Wars/LMS/Clan Wars counts
included), Phase 200 engine-owned persistence limits
stand.

## Phase 228 (2027-01-02): gap-fixing batch 28

Plan: docs/phases/PHASE228_PLAN.md. Census: ~116 named-gap
clauses remaining after Phase 227; highest impact fixed:
two more Demonic Pacts, a Fight Pits scoreboard with no
ghost participants, and a Barbarian Assault scoreboard.
Content stays 685/685, quests 198/198. No verbatim
upstream imports.

Gap fixes (3 groups): Aegis pact — ::league pact aegis; a
landed accurate hit raises current Defence by 1, capped
at max+5 (core table), never lowering a higher boost.
Precision pact — ::league pact precision; same for
Attack. Echo hits trigger neither. Fight Pits scoreboard
— ::fightpits / fight-pits:scoreboard report champion,
participants, round state and the asking player's wins;
crowns increment the persisted fight-pits:wins; logout
mid-round removes the ghost participant and crowns a
lone survivor of an active round; arena scene remains a
named gap. Barbarian Assault scoreboard — ::ba /
barbarian-assault:scoreboard report current role/wave,
per-role honour points/levels, total points and queen
kills; private arena scene remains a named gap. SEAMS.md
updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 228/227/226), affected tests pass
(smallbatch). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase228-tests.log: 127 packages ok, 0
FAIL, 8,027 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~113 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits and Barbarian Assault, shared/PvP minigame
instances, other Demonic Pacts/combat masteries beyond
echo/leech/sparing/siphon/momentum/swift/greed/fury/
ward/aegis/precision, region classifier core-table
approximation (exact borders, underground and instance
tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Maze/Pillory scenes, Moons camp
scene, chatbox-driven interfaces, in-process registries
(matchmaking queues, Soul Wars/LMS/Clan Wars/Fight Pits
counts included), Phase 200 engine-owned persistence
limits stand.

## Phase 229 (2027-01-02): gap-fixing batch 29

Plan: docs/phases/PHASE229_PLAN.md. Census: ~113 named-gap
clauses remaining after Phase 228; highest impact fixed:
two more Demonic Pacts, a Bounty Hunter scoreboard with
kill/death counters, and a Mage Training Arena
scoreboard. Content stays 685/685, quests 198/198. No
verbatim upstream imports.

Gap fixes (3 groups): Focus pact — ::league pact focus;
a landed accurate hit raises current Ranged by 1, capped
at max+5 (core table), never lowering a higher boost.
Sorcery pact — ::league pact sorcery; same for Magic.
Echo hits trigger neither. Bounty Hunter scoreboard —
::bountyhunter score / bounty-hunter:scoreboard report
points, emblem tier/value, target, crater standing,
teleport unlock and kills/target kills/deaths; crater
kills/deaths now count (persisted), a crater death
clears the target, and logout inside clears the inside
flag and target; crater scene remains a named gap. Mage
Training Arena scoreboard — ::mta /
mage-training-arena:scoreboard report per-room Pizazz
Points, total, hat/Bones to Peaches flags and affordable
headline rewards; room scenes remain named gaps.
SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 229/228/227), affected tests pass
(smallbatch). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase229-tests.log: 126 packages ok, 1 FAIL
package (cmd/server timing flake
TestDisconnectSavesMovedPosition, runEnergy 54.75 want
(42, 50]; isolated re-run passed 3/3 and the full
cmd/server package re-run passed), 8,029 top-level PASS
+ 1 FAIL + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~110 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter and Mage Training
Arena, shared/PvP minigame instances, other Demonic
Pacts/combat masteries beyond echo/leech/sparing/siphon/
momentum/swift/greed/fury/ward/aegis/precision/focus/
sorcery, region classifier core-table approximation
(exact borders, underground and instance tiles ungated),
PvP-world map-flags bit (value unverified), Trouble
Brewing vat scene, Soul Wars avatar/graveyard scene, LMS
fog/load-out scene, Clan Wars arena scene, Fight Pits
arena scene, Barbarian Assault arena scene, Bounty
Hunter crater scene, Mage Training Arena room scenes,
Maze/Pillory scenes, Moons camp scene, chatbox-driven
interfaces, in-process registries (matchmaking queues,
Soul Wars/LMS/Clan Wars/Fight Pits counts included),
Phase 200 engine-owned persistence limits stand.

## Phase 230 (2027-01-02): gap-fixing batch 30

Plan: docs/phases/PHASE230_PLAN.md. Census: ~110 named-gap
clauses remaining after Phase 229; highest impact fixed:
two more Demonic Pacts, a Pyramid Plunder scoreboard with
no ghost run, and a Volcanic Mine scoreboard with no
ghost session. Content stays 685/685, quests 198/198. No
verbatim upstream imports.

Gap fixes (3 groups): Devotion pact — ::league pact
devotion; a landed accurate hit raises current Prayer by
1, capped at max+5 (core table), never lowering a higher
boost. Endurance pact — ::league pact endurance; same for
Agility. Echo hits trigger neither. Pyramid Plunder
scoreboard — ::pyramid / pyramid-plunder:scoreboard
report run room, plays, grand gold chests, deepest room
and next-room Thieving level; logout mid-run clears the
persisted run room; timed-room scene remains a named
gap. Volcanic Mine scoreboard — ::volcanic /
volcanic-mine:scoreboard report banked points, session
points, inside standing, players inside, throws and
larger-vessel flag; the session registry moved from the
plugin closure to package level, and logout inside banks
the session points (no exit XP) and clears the session;
vent/boulder scene remains a named gap. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 230/229/228), affected tests pass
(smallbatch). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase230-tests.log: 127 packages ok, 0
FAIL, 8,033 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~107 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder and Volcanic Mine, shared/PvP
minigame instances, other Demonic Pacts/combat masteries
beyond echo/leech/sparing/siphon/momentum/swift/greed/
fury/ward/aegis/precision/focus/sorcery/devotion/
endurance, region classifier core-table approximation
(exact borders, underground and instance tiles ungated),
PvP-world map-flags bit (value unverified), Trouble
Brewing vat scene, Soul Wars avatar/graveyard scene, LMS
fog/load-out scene, Clan Wars arena scene, Fight Pits
arena scene, Barbarian Assault arena scene, Bounty
Hunter crater scene, Mage Training Arena room scenes,
Pyramid Plunder timed-room scene, Volcanic Mine
vent/boulder scene, Maze/Pillory scenes, Moons camp
scene, chatbox-driven interfaces, in-process registries
(matchmaking queues, Soul Wars/LMS/Clan Wars/Fight
Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 231 (2027-01-02): gap-fixing batch 31

Plan: docs/phases/PHASE231_PLAN.md. Census: ~107 named-gap
clauses remaining after Phase 230; highest impact fixed:
two more Demonic Pacts, a Tempoross scoreboard with no
ghost game, and a Nightmare Zone scoreboard with no ghost
dream. Content stays 685/685, quests 198/198. No verbatim
upstream imports.

Gap fixes (3 groups): Vitality pact — ::league pact
vitality; a landed accurate hit raises current Hitpoints
by 1, capped at max+5 (core table), never lowering a
higher boost. Reaper pact — ::league pact reaper; same
for Slayer. Echo hits trigger neither. Tempoross
scoreboard — ::tempoross / tempoross:scoreboard report
in-game points, energy, permits, subdued count and
permits at subdue; logout mid-game clears the flag and
points and resets energy, banked permits/subdued stand;
cove scene remains a named gap. Nightmare Zone
scoreboard — ::nmz / nightmare-zone:scoreboard report
points, coffer, dream mode/kills and affordable imbues;
waking clears the stale dream-kill count and logout
mid-dream clears the dream and its kills, points/coffer
stand; dream arena scene remains a named gap. SEAMS.md
updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 231/230/229), affected tests pass
(smallbatch). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase231-tests.log: 127 packages ok, 0
FAIL, 8,036 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~104 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross and
Nightmare Zone, shared/PvP minigame instances, other
Demonic Pacts/combat masteries beyond echo/leech/sparing/
siphon/momentum/swift/greed/fury/ward/aegis/precision/
focus/sorcery/devotion/endurance/vitality/reaper, region
classifier core-table approximation (exact borders,
underground and instance tiles ungated), PvP-world
map-flags bit (value unverified), Trouble Brewing vat
scene, Soul Wars avatar/graveyard scene, LMS fog/load-out
scene, Clan Wars arena scene, Fight Pits arena scene,
Barbarian Assault arena scene, Bounty Hunter crater
scene, Mage Training Arena room scenes, Pyramid Plunder
timed-room scene, Volcanic Mine vent/boulder scene,
Tempoross cove scene, Nightmare Zone dream arena scene,
Maze/Pillory scenes, Moons camp scene, chatbox-driven
interfaces, in-process registries (matchmaking queues,
Soul Wars/LMS/Clan Wars/Fight Pits/Volcanic Mine counts
included), Phase 200 engine-owned persistence limits
stand.

## Phase 232 (2027-01-02): gap-fixing batch 32

Plan: docs/phases/PHASE232_PLAN.md. Census: ~104 named-gap
clauses remaining after Phase 231; highest impact fixed:
two more Demonic Pacts (the gathering skills), a Fishing
Trawler scoreboard with no ghost voyage, and a Shades of
Mort'ton scoreboard. Content stays 685/685, quests
198/198. No verbatim upstream imports.

Gap fixes (3 groups): Delver pact — ::league pact delver;
a landed accurate hit raises current Mining by 1, capped
at max+5 (core table), never lowering a higher boost.
Forager pact — ::league pact forager; same for
Woodcutting. Echo hits trigger neither. Fishing Trawler
scoreboard — ::trawler / fishing-trawler:scoreboard
report contribution points, at-sea standing, share
earned, banked reward and fish in the dock net; logout
mid-voyage clears the flag and points, banking the catch
share at the 50-point minimum exactly as the gangplank
return does, an already-banked reward stands; sea scene
remains a named gap. Shades of Mort'ton scoreboard —
::shades / shades-of-mortton:scoreboard report lit
pyres, chests opened and chest coins; the chest handler
now persists the chest counters; catacombs scene remains
a named gap. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 232/231/230), affected tests pass
(smallbatch). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase232-tests.log: 127 packages ok, 0
FAIL, 8,039 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~101 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler and Shades of Mort'ton,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager, region
classifier core-table approximation (exact borders,
underground and instance tiles ungated), PvP-world
map-flags bit (value unverified), Trouble Brewing vat
scene, Soul Wars avatar/graveyard scene, LMS fog/load-out
scene, Clan Wars arena scene, Fight Pits arena scene,
Barbarian Assault arena scene, Bounty Hunter crater
scene, Mage Training Arena room scenes, Pyramid Plunder
timed-room scene, Volcanic Mine vent/boulder scene,
Tempoross cove scene, Nightmare Zone dream arena scene,
Fishing Trawler sea scene, Shades of Mort'ton catacombs
scene, Maze/Pillory scenes, Moons camp scene,
chatbox-driven interfaces, in-process registries
(matchmaking queues, Soul Wars/LMS/Clan Wars/Fight
Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 233 (2027-01-02): gap-fixing batch 33

Plan: docs/phases/PHASE233_PLAN.md. Census: ~101 named-gap
clauses remaining after Phase 232; highest impact fixed:
two more Demonic Pacts (the other gathering skills), a
Wintertodt scoreboard with no ghost round, and a
Guardians of the Rift scoreboard with a live games
counter. Content stays 685/685, quests 198/198. No
verbatim upstream imports.

Gap fixes (3 groups): Angler pact — ::league pact angler;
a landed accurate hit raises current Fishing by 1, capped
at max+5 (core table), never lowering a higher boost.
Trapper pact — ::league pact trapper; same for Hunter.
Echo hits trigger neither. Wintertodt scoreboard —
::wintertodt / wintertodt:scoreboard report points,
kills, inside standing, warmth, crates at current points
and points to the next crate; logout inside clears the
inside flag, warmth and cold ticks like the Doors of Dinh
exit, points/kills stand; arena scene remains a named
gap. Guardians of the Rift scoreboard — ::gotr /
guardians-of-the-rift:scoreboard report points, games
joined, inside standing, affordable searches and amulet
flags; entering now increments the persisted games
counter (never incremented before) and logout inside
clears the inside flag; Temple of the Eye scene remains
a named gap. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 233/232/231), affected tests pass
(smallbatch). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase233-tests.log: 127 packages ok, 0
FAIL, 8,042 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~98 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt and Guardians of the Rift, shared/PvP
minigame instances, other Demonic Pacts/combat masteries
beyond echo/leech/sparing/siphon/momentum/swift/greed/
fury/ward/aegis/precision/focus/sorcery/devotion/
endurance/vitality/reaper/delver/forager/angler/trapper,
region classifier core-table approximation (exact
borders, underground and instance tiles ungated),
PvP-world map-flags bit (value unverified), Trouble
Brewing vat scene, Soul Wars avatar/graveyard scene, LMS
fog/load-out scene, Clan Wars arena scene, Fight Pits
arena scene, Barbarian Assault arena scene, Bounty
Hunter crater scene, Mage Training Arena room scenes,
Pyramid Plunder timed-room scene, Volcanic Mine
vent/boulder scene, Tempoross cove scene, Nightmare Zone
dream arena scene, Fishing Trawler sea scene, Shades of
Mort'ton catacombs scene, Wintertodt arena scene,
Guardians of the Rift Temple of the Eye scene,
Maze/Pillory scenes, Moons camp scene, chatbox-driven
interfaces, in-process registries (matchmaking queues,
Soul Wars/LMS/Clan Wars/Fight Pits/Volcanic Mine counts
included), Phase 200 engine-owned persistence limits
stand.

## Phase 234 (2027-01-02): gap-fixing batch 34

Plan: docs/phases/PHASE234_PLAN.md. Census: ~98 named-gap
clauses remaining after Phase 233; highest impact fixed:
two more Demonic Pacts, a Rogues' Den scoreboard with no
ghost maze run, and a Hallowed Sepulchre scoreboard with
no ghost floor. Content stays 685/685, quests 198/198. No
verbatim upstream imports.

Gap fixes (3 groups): Pilferer pact — ::league pact
pilferer; a landed accurate hit raises current Thieving
by 1, capped at max+5 (core table), never lowering a
higher boost. Runesmith pact — ::league pact runesmith;
same for Runecrafting. Echo hits trigger neither.
Rogues' Den scoreboard — ::rogues / rogues-den:scoreboard
report outfit pieces owned, next crate piece, full-outfit
flag, in-maze standing, maze completions and lobby-safe
cracks; cracking the wall safe now increments the
persisted completions counter (never counted before) and
logout mid-maze clears the in-maze flag, pieces/counters
stand; maze scene remains a named gap. Hallowed
Sepulchre scoreboard — ::sepulchre /
hallowed-sepulchre:scoreboard report marks, completions,
floor, in-run standing, highest floor unlocked and next
floor Agility; logout mid-run clears the floor,
marks/completions stand; floor scenes remain a named
gap. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 234/233/232), affected tests pass
(smallbatch). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase234-tests.log: 127 packages ok, 0
FAIL, 8,045 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~95 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den and
Hallowed Sepulchre, shared/PvP minigame instances, other
Demonic Pacts/combat masteries beyond echo/leech/sparing/
siphon/momentum/swift/greed/fury/ward/aegis/precision/
focus/sorcery/devotion/endurance/vitality/reaper/delver/
forager/angler/trapper/pilferer/runesmith, region
classifier core-table approximation (exact borders,
underground and instance tiles ungated), PvP-world
map-flags bit (value unverified), Trouble Brewing vat
scene, Soul Wars avatar/graveyard scene, LMS fog/load-out
scene, Clan Wars arena scene, Fight Pits arena scene,
Barbarian Assault arena scene, Bounty Hunter crater
scene, Mage Training Arena room scenes, Pyramid Plunder
timed-room scene, Volcanic Mine vent/boulder scene,
Tempoross cove scene, Nightmare Zone dream arena scene,
Fishing Trawler sea scene, Shades of Mort'ton catacombs
scene, Wintertodt arena scene, Guardians of the Rift
Temple of the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Maze/Pillory scenes, Moons camp
scene, chatbox-driven interfaces, in-process registries
(matchmaking queues, Soul Wars/LMS/Clan Wars/Fight
Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 235 (2027-01-02): gap-fixing batch 35

Plan: docs/phases/PHASE235_PLAN.md. Census: ~95 named-gap
clauses remaining after Phase 234; highest impact fixed:
two more Demonic Pacts, a Brimhaven scoreboard with
lifetime tickets, and a Blast Furnace scoreboard with a
permit that actually expires. Content stays 685/685,
quests 198/198. No verbatim upstream imports.

Gap fixes (3 groups): Alchemist pact — ::league pact
alchemist; a landed accurate hit raises current Herblore
by 1, capped at max+5 (core table), never lowering a
higher boost. Artisan pact — ::league pact artisan; same
for Crafting. Echo hits trigger neither. Brimhaven
Agility Arena scoreboard — ::brimhaven /
brimhaven-agility-arena:scoreboard report laps, tickets
held, lifetime tickets earned, ticket XP value and
pirate's-hook standing; tagging the pillar now increments
the persisted lifetime tickets-earned counter (never
counted before, spending no longer erases the record);
flashing-pillar scene remains a named gap. Blast Furnace
scoreboard — ::blastfurnace / blast-furnace:scoreboard
report dispenser bars/kinds, coffer, permit state/minutes
left, lifetime bars smelted, Smithing level and free-use
standing; smelting increments the persisted lifetime
bars counter (never counted before) and the foreman
permit is now a real ten-minute expiry instead of a
never-expiring boolean (legacy flag reads expired);
machinery jobs remain a named gap. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 235/234/233), affected tests pass
(smallbatch). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase235-tests.log: 127 packages ok, 0
FAIL, 8,048 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~92 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan,
region classifier core-table approximation (exact
borders, underground and instance tiles ungated),
PvP-world map-flags bit (value unverified), Trouble
Brewing vat scene, Soul Wars avatar/graveyard scene, LMS
fog/load-out scene, Clan Wars arena scene, Fight Pits
arena scene, Barbarian Assault arena scene, Bounty
Hunter crater scene, Mage Training Arena room scenes,
Pyramid Plunder timed-room scene, Volcanic Mine
vent/boulder scene, Tempoross cove scene, Nightmare Zone
dream arena scene, Fishing Trawler sea scene, Shades of
Mort'ton catacombs scene, Wintertodt arena scene,
Guardians of the Rift Temple of the Eye scene, Rogues'
Den maze scene, Hallowed Sepulchre floor scenes,
Brimhaven flashing-pillar scene, Blast Furnace machinery
jobs, Maze/Pillory scenes, Moons camp scene,
chatbox-driven interfaces, in-process registries
(matchmaking queues, Soul Wars/LMS/Clan Wars/Fight
Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 236 (2027-01-02): gap-fixing batch 36

Plan: docs/phases/PHASE236_PLAN.md. Census: ~92 named-gap
clauses remaining after Phase 235; highest impact fixed:
two more Demonic Pacts, a Pest Control scoreboard with
wins finally counted, and a Giants' Foundry scoreboard
with lifetime reputation. Content stays 685/685,
quests 198/198. No verbatim upstream imports.

Gap fixes (3 groups): Chef pact — ::league pact chef;
a landed accurate hit raises current Cooking by 1,
capped at max+5 (core table), never lowering a higher
boost. Forger pact — ::league pact forger; same for
Smithing. Echo hits trigger neither; Firemaking,
Fletching, Farming and Construction still have no boost
pact. Pest Control scoreboard — ::pestcontrol /
pest-control:scoreboard report commendation points/cap,
lifetime wins, in-match and waiting boat; a rewarded
win now increments the persisted wins counter (never
counted before). Giants' Foundry scoreboard — ::foundry
/ giants-foundry:scoreboard report reputation held/
earned lifetime, swords, preform tier/stage/temperature
and colossal-blade standing; handing in a sword counts
the persisted lifetime reputation-earned total (never
counted before, spending no longer erases the record).
SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 236/235/234, pestcontrol 236), affected
tests pass (smallbatch, pestcontrol). Full suite once
via scripts/test-cache.sh --full, counted from
~/workspace/phase236-tests.log: 127 packages ok, 0
FAIL, 8,051 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~89 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan/
chef/forger, region classifier core-table approximation
(exact borders, underground and instance tiles ungated),
PvP-world map-flags bit (value unverified), Trouble
Brewing vat scene, Soul Wars avatar/graveyard scene, LMS
fog/load-out scene, Clan Wars arena scene, Fight Pits
arena scene, Barbarian Assault arena scene, Bounty
Hunter crater scene, Mage Training Arena room scenes,
Pyramid Plunder timed-room scene, Volcanic Mine
vent/boulder scene, Tempoross cove scene, Nightmare Zone
dream arena scene, Fishing Trawler sea scene, Shades of
Mort'ton catacombs scene, Wintertodt arena scene,
Guardians of the Rift Temple of the Eye scene, Rogues'
Den maze scene, Hallowed Sepulchre floor scenes,
Brimhaven flashing-pillar scene, Blast Furnace machinery
jobs, Maze/Pillory scenes, Moons camp scene,
chatbox-driven interfaces, in-process registries
(matchmaking queues, Soul Wars/LMS/Clan Wars/Fight
Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 237 (2027-01-02): gap-fixing batch 37

Plan: docs/phases/PHASE237_PLAN.md. Census: ~89 named-gap
clauses remaining after Phase 236; highest impact fixed:
two more Demonic Pacts, a Temple Trekking scoreboard
with lifetime points and the abandoned-trek ghost
closed, and a Warriors' Guild scoreboard with lifetime
tokens. Content stays 685/685, quests 198/198. No
verbatim upstream imports.

Gap fixes (3 groups): Pyre pact — ::league pact pyre;
a landed accurate hit raises current Firemaking by 1,
capped at max+5 (core table), never lowering a higher
boost. Fletcher pact — ::league pact fletcher; same for
Fletching. Echo hits trigger neither; Farming and
Construction still have no boost pact. Temple Trekking
scoreboard — ::trek / temple-trekking:scoreboard report
trips, lifetime points earned, the escort in progress
and the unexchanged token's points; finishing a trek
counts the persisted lifetime points-earned total
(never counted before), the reward token's points now
persist across a relog (before, exchanging after logging
back in paid the floor reward), and a fresh escort
starts from zero points (an abandoned trek's persisted
points ghosted into the next one). Warriors' Guild
scoreboard — ::warriors / warriors-guild:scoreboard
report ledger/carried/lifetime-earned tokens, keg
tokens, defender tier and next defender, basement
standing and cyclopes-entry shortfall; crediting tokens
counts the persisted lifetime tokens-earned total,
multiplier included (never counted before, claiming no
longer erases the record). SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch 237/236/235, warriorsguild 237), affected
tests pass (smallbatch, warriorsguild). Full suite once
via scripts/test-cache.sh --full, counted from
~/workspace/phase237-tests.log: 127 packages ok, 0
FAIL, 8,054 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~86 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan/
chef/forger/pyre/fletcher, region classifier core-table
approximation (exact borders, underground and instance
tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing
Trawler sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Brimhaven flashing-pillar scene,
Blast Furnace machinery jobs, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries (matchmaking queues, Soul Wars/LMS/Clan
Wars/Fight Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 238 (2027-01-02): gap-fixing batch 38

Plan: docs/phases/PHASE238_PLAN.md. Census: ~86 named-gap
clauses remaining after Phase 237; highest impact fixed:
the last two Demonic Pacts (Farming/Construction were the
only skills with no boost pact), a Barrows scoreboard
with lifetime points/kills, and a Tears of Guthix
scoreboard with lifetime visits/tears. Content stays
685/685, quests 198/198. No verbatim upstream imports.

Gap fixes (3 groups): Grove pact — ::league pact grove;
a landed accurate hit raises current Farming by 1,
capped at max+5 (core table), never lowering a higher
boost. Mason pact — ::league pact mason; same for
Construction. Echo hits trigger neither; boost pacts now
cover every skill. Barrows scoreboard — ::barrows /
barrows:scoreboard report lifetime chests, points and
tunnel kills earned plus the run in progress (points,
kills, brothers killed, tunnel, looted; read-only,
asking starts no run); looting the chest counts the
run's points and kills into persisted lifetime totals
(never counted before, a fresh run no longer erases the
record). Tears of Guthix scoreboard — ::tears /
tears-of-guthix:scoreboard report lifetime visits, tears
collected, personal best, stories told and last-visit
day; drinking counts the visit and its tears into
persisted lifetime totals (never counted before; a
zero-tear drink still counts the visit). SEAMS.md
updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch/barrows/tearsofguthix 238+237), affected
tests pass (smallbatch, barrows, tearsofguthix). Full
suite once via scripts/test-cache.sh --full, counted
from ~/workspace/phase238-tests.log: 127 packages ok, 0
FAIL, 8,057 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~83 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan/
chef/forger/pyre/fletcher/grove/mason, region classifier
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing
Trawler sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Brimhaven flashing-pillar scene,
Blast Furnace machinery jobs, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries (matchmaking queues, Soul Wars/LMS/Clan
Wars/Fight Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 239 (2027-01-02): gap-fixing batch 39

Plan: docs/phases/PHASE239_PLAN.md. Census: ~83 named-gap
clauses remaining after Phase 238; boost pacts cover every
skill, so highest impact fixed: a God Wars scoreboard
with lifetime essence, an Ectofuntus scoreboard with
lifetime tokens/worships, and a Treasure Trails
scoreboard. Content stays 685/685, quests 198/198. No
verbatim upstream imports.

Gap fixes (3 groups): God Wars scoreboard — ::godwars /
godwars:scoreboard report lifetime essence earned, total
and per-faction general kills, current per-faction and
Zaros essence, and the boss-door essence requirement;
a follower kill granting essence counts the persisted
lifetime essence-earned total (never counted before,
entry reset/door spend no longer erase the record, admin
::essence counts nothing). Ectofuntus scoreboard —
::ecto / ectofuntus:scoreboard report unclaimed tokens
and cap, lifetime tokens earned, worships, and grinder
status/bone; worshipping counts its tokens and itself
into persisted lifetime totals (never counted before,
claiming no longer erases the record). Treasure Trails
scoreboard — ::clues / treasure-trails:scoreboard report
per-tier casket completions (beginner through master),
the total across tiers, and STASH units built
(read-only). SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(godwars/ectofuntus/treasuretrails 239), affected tests
pass (godwars, ectofuntus, treasuretrails). Full suite
once via scripts/test-cache.sh --full, counted from
~/workspace/phase239-tests.log: 127 packages ok, 0
FAIL, 8,060 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~80 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan/
chef/forger/pyre/fletcher/grove/mason, region classifier
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing
Trawler sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Brimhaven flashing-pillar scene,
Blast Furnace machinery jobs, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries (matchmaking queues, Soul Wars/LMS/Clan
Wars/Fight Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 240 (2027-01-02): gap-fixing batch 40

Plan: docs/phases/PHASE240_PLAN.md. Census: ~80 named-gap
clauses remaining after Phase 239; boost pacts cover every
skill, so highest impact fixed: a Castle Wars scoreboard
command with lifetime tickets, a Slayer scoreboard with
lifetime points/tasks, and a Shooting Stars scoreboard
with lifetime dust/successes. Content stays 685/685,
quests 198/198. No verbatim upstream imports.

Gap fixes (3 groups): Castle Wars scoreboard —
::castlewars / castlewars:scoreboard report games, wins,
losses, derived ties, tickets carried and earned
lifetime, and both teams' season wins; tickets delivered
at game end count the persisted lifetime tickets-earned
total (never counted before, shop spending no longer
erases the record, bots earn no record). Slayer
scoreboard — ::slayer / slayer:scoreboard report points
and cap, lifetime points earned and tasks completed, the
standard/wilderness/Mortimer streaks, and the current
task; capped grants and every completed task (Mortimer
included) count into persisted lifetime totals (never
counted before, Rewards spending/streak resets no longer
erase the record, admin ::slayerpoints counts nothing).
Shooting Stars scoreboard — ::stars /
shooting-stars:scoreboard report stardust carried and
mined lifetime, successes, stars personally found,
bonus dust left, and trader/mined flags; every
successful attempt counts its dust and itself into
persisted lifetime totals (never counted before).
SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(castlewars/slayer/shootingstars 240), affected tests
pass (castlewars, slayer, shootingstars). Full suite
once via scripts/test-cache.sh --full, counted from
~/workspace/phase240-tests.log: 127 packages ok, 0
FAIL, 8,063 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~77 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan/
chef/forger/pyre/fletcher/grove/mason, region classifier
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing
Trawler sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Brimhaven flashing-pillar scene,
Blast Furnace machinery jobs, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries (matchmaking queues, Soul Wars/LMS/Clan
Wars/Fight Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 241 (2027-01-02): gap-fixing batch 41

Plan: docs/phases/PHASE241_PLAN.md. Census: ~77 named-gap
clauses remaining after Phase 240; boost pacts cover every
skill and the minigame scoreboards are done, so highest
impact fixed: a Duel Arena scoreboard with lifetime reward
points, a Combat Achievements scoreboard with next-tier
threshold, and an Achievement Diaries scoreboard with
cross-diary totals. Content stays 685/685, quests 198/198.
No verbatim upstream imports.

Gap fixes (3 groups): Duel Arena scoreboard — ::duel /
duel-arena:scoreboard report legacy/unranked/ranked
records (losses derived from participation), rank and
title, reward points carried and earned lifetime, and win
streak; ranked-match grants count their capped amount
into the persisted lifetime points-earned total (never
counted before, reward-shop spending no longer erases the
record, shop credits/refunds count nothing). Combat
Achievements scoreboard — ::achievements /
combat-achievements:scoreboard report points and tasks
against totals, per-tier completed counts, tiers claimed
and claimable, and the next unclaimed tier's threshold;
read-only (points derived, never spent). Achievement
Diaries scoreboard — ::diaries / diary:scoreboard report
tasks, tiers and diaries completed against totals,
per-tier-name completed counts, and rewards claimed;
read-only (derived from stored records). SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(duelarena/combatachievements/achievementdiaries 241),
affected tests pass (duelarena, combatachievements,
achievementdiaries). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase241-tests.log: 127 packages ok, 0
FAIL, 8,066 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~74 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan/
chef/forger/pyre/fletcher/grove/mason, region classifier
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing
Trawler sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Brimhaven flashing-pillar scene,
Blast Furnace machinery jobs, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries (matchmaking queues, Soul Wars/LMS/Clan
Wars/Fight Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 242 (2027-01-02): gap-fixing batch 42

Plan: docs/phases/PHASE242_PLAN.md. Census: ~74 named-gap
clauses remaining after Phase 241; boost pacts cover every
skill and the minigame scoreboards are done, so highest
impact fixed: a Collection Log scoreboard with completed
categories, a Quests scoreboard with quest-point totals,
and a Varrock Museum scoreboard with per-source Kudos
progress. Content stays 685/685, quests 198/198.
No verbatim upstream imports.

Gap fixes (3 groups): Collection Log scoreboard —
::collection / collection-log:scoreboard report slots
filled against the log total, categories fully filled
(never derived before), total items obtained, category
tally total and recent items; read-only. Quests
scoreboard — ::quests / quest:scoreboard report quests
completed, in progress and not started against the
registered total, and quest points against the summed
registered total; read-only. Varrock Museum scoreboard —
::kudos / museum:scoreboard report Kudos against the 166
maximum and the remainder, artefacts displayed, Minas
reports given, quiz cases done and reward claimed, and
salvaging relics claimed, each against its total;
read-only. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(collectionlog/quests/museum 242; quests race compile
needed serialized low-memory flags), affected tests
pass (collectionlog, quests, museum). Full suite
once via scripts/test-cache.sh --full, counted from
~/workspace/phase242-tests.log: 126 packages ok, 1 FAIL
(sailing hit the 10m package timeout under throttling
at TestTrialOutOfBounds, no test failure), 8,057
top-level PASS + 1,567 subtests, 9 SKIP; sailing rerun
separately (not folded in) passes, 335.6s.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~71 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan/
chef/forger/pyre/fletcher/grove/mason, region classifier
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing
Trawler sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Brimhaven flashing-pillar scene,
Blast Furnace machinery jobs, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries (matchmaking queues, Soul Wars/LMS/Clan
Wars/Fight Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 243 (2027-01-02): gap-fixing batch 43

Plan: docs/phases/PHASE243_PLAN.md. Census: ~71 named-gap
clauses remaining after Phase 242; boost pacts cover every
skill and the minigame scoreboards are done, so highest
impact fixed: a PvP scoreboard with derived totals, a
Fairy Ring scoreboard with codes-used remainder, and a
Prayer unlocks scoreboard with gated total. Content stays
685/685, quests 198/198. No verbatim upstream imports.

Gap fixes (3 groups): PvP scoreboard — ::pvp /
pvp:scoreboard report player/bot kills and total, deaths
by source and total, KDR, Elo and killstreaks; read-only
(record was custom-summary-interface/query only). Fairy
Ring scoreboard — ::fairyrings / fairy-rings:scoreboard
report destination codes used against the total and the
remainder, favourites set against the cap, and last
destination; read-only. Prayer unlocks scoreboard —
::prayers / prayer-unlocks:scoreboard report scroll
prayers unlocked (locking/upgrade split, per-prayer
state) and Knight Waves against the gated total;
read-only effective state, live bypasses included.
SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(smallbatch/fairyrings/prayerunlocks 243, serialized
low-memory flags after a parallel race compile stalled
under throttling), affected tests pass (smallbatch 243,
fairyrings, prayerunlocks). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase243-tests.log: 128 packages ok, 0
FAIL, 8,072 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~68 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan/
chef/forger/pyre/fletcher/grove/mason, region classifier
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing
Trawler sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Brimhaven flashing-pillar scene,
Blast Furnace machinery jobs, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries (matchmaking queues, Soul Wars/LMS/Clan
Wars/Fight Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 244 (2027-01-02): gap-fixing batch 44

Plan: docs/phases/PHASE244_PLAN.md. Census: ~68 named-gap
clauses remaining after Phase 243; boost pacts cover every
skill and the minigame scoreboards are done, so highest
impact fixed: a Mage Arena scoreboard with spells-unlocked
total, a Hunter rumours scoreboard with torn-blueprint
distance, and a Tithe Farm scoreboard with lifetime
points/fruit. Content stays 685/685, quests 198/198.
No verbatim upstream imports.

Gap fixes (3 groups): Mage Arena scoreboard —
::magearena / mage-arena:scoreboard report per-god
charges against the 100-cast requirement and unlock
state, spells unlocked against the total, cape receipt
and remains Kolodion holds; read-only. Hunter rumours
scoreboard — ::rumours / hunter-rumours:scoreboard
report rumours completed, assignments held, active
hunter/tier, outfit pieces and whistle-blueprint state
with rumours left to the 100/250 thresholds; read-only,
state not allocated. Tithe Farm scoreboard — ::tithe /
tithe-farm:scoreboard report points against the cap,
lifetime points earned and fruit deposited, sack score,
Bologa unlock and in-farm state; deposits count their
capped credited points/fruit lifetime, outfit refunds
count nothing. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(magearena/hunter/farming 244, serialized low-memory
flags), affected tests pass (magearena, hunter,
farming). Full suite once via scripts/test-cache.sh
--full, counted from ~/workspace/phase244-tests.log:
128 packages ok, 0 FAIL, 8,075 top-level PASS + 1,567
subtests, 9 SKIP. Not live/phone-verified.

Inert/named gaps remaining (estimate ~65 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan/
chef/forger/pyre/fletcher/grove/mason, region classifier
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing
Trawler sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Brimhaven flashing-pillar scene,
Blast Furnace machinery jobs, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries (matchmaking queues, Soul Wars/LMS/Clan
Wars/Fight Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 245 (2027-01-02): gap-fixing batch 45

Plan: docs/phases/PHASE245_PLAN.md. Census: ~65 named-gap
clauses remaining after Phase 244; boost pacts cover every
skill and the minigame scoreboards are done, so highest
impact fixed: a Mahogany Homes scoreboard with lifetime
points, a Motherlode Mine scoreboard with lifetime
nuggets and next-unlock distance, and a Tai Bwo Wannai
Cleanup scoreboard with lifetime favour and Gabooty-gate
distance. Content stays 685/685, quests 198/198.
No verbatim upstream imports.

Gap fixes (3 groups): Mahogany Homes scoreboard —
::mahogany / mahogany-homes:scoreboard report points
held/earned lifetime, contracts completed against the
cap, active contract home/city/tier and work left, last
tier, and rewards affordable; finished contracts count
credited points lifetime, shop spending counts nothing.
Motherlode Mine scoreboard — ::motherlode /
motherlode:scoreboard report nuggets held/collected
lifetime, sack ore against capacity, pay-dirt held and
washing, unlocks owned and the cheapest unowned unlock
with nuggets to go; sack searches count nuggets actually
collected lifetime. Tai Bwo Wannai Cleanup scoreboard —
::taibwo / tai-bwo-wannai-cleanup:scoreboard report
favour points/percentage, lifetime favour credited, and
Gabooty's 60% gate state with distance; gains count
capped credited points lifetime, spending counts
nothing. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(construction/areas/smallbatch 245, serialized
low-memory flags), affected tests pass (construction,
areas, smallbatch 245). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase245-tests.log: 128 packages ok, 0 FAIL,
8,078 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~62 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan/
chef/forger/pyre/fletcher/grove/mason, region classifier
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing
Trawler sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Brimhaven flashing-pillar scene,
Blast Furnace machinery jobs, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries (matchmaking queues, Soul Wars/LMS/Clan
Wars/Fight Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 246 (2027-01-02): gap-fixing batch 46

Plan: docs/phases/PHASE246_PLAN.md. Census: ~62 named-gap
clauses remaining after Phase 245; boost pacts cover every
skill and the minigame scoreboards are done, so highest
impact fixed: an Agility scoreboard with lifetime marks,
a Sawmill scoreboard with lifetime conversions, and a
Charter Ships scoreboard with lifetime voyages. Content
stays 685/685, quests 198/198.
No verbatim upstream imports.

Gap fixes (3 groups): Agility scoreboard —
::agility / agility:scoreboard report total laps,
courses lapped, best course, marks held/banked/collected
lifetime, and mark cooldown minutes left; credited
course marks count lifetime, dropped marks count
nothing. Sawmill scoreboard — ::sawmill /
sawmill:scoreboard report planks made, coins spent,
coupons redeemed and vouchers used lifetime, logs/
planks/coins held, remembered amount and cheapest
plank; conversions count lifetime, refused counts
nothing. Charter Ships scoreboard — ::charter /
charter-ships:scoreboard report voyages and fares paid
lifetime, previous destination, current port,
skip-confirmation, and destinations total/available;
paid fares count lifetime, unpaid counts nothing.
SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(agility/sawmill/charterships 246, serialized
low-memory flags), affected tests pass (agility,
sawmill, charterships 246). Full suite once via
scripts/test-cache.sh --full, counted from
~/workspace/phase246-tests.log: 128 packages ok, 0 FAIL,
8,081 top-level PASS + 1,567 subtests, 9 SKIP.
Not live/phone-verified.

Inert/named gaps remaining (estimate ~59 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan/
chef/forger/pyre/fletcher/grove/mason, region classifier
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing
Trawler sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Brimhaven flashing-pillar scene,
Blast Furnace machinery jobs, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries (matchmaking queues, Soul Wars/LMS/Clan
Wars/Fight Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 247 (2027-01-02): gap-fixing batch 47

Plan: docs/phases/PHASE247_PLAN.md. Census: ~59 named-gap
clauses remaining after Phase 246; boost pacts cover every
skill and the minigame scoreboards are done, so highest
impact fixed: a Grand Exchange scoreboard with lifetime
trades beyond the 40-row history cap, a Magic Carpets
scoreboard with lifetime flights/fares, and an Enchant
Jewellery scoreboard with lifetime pieces/casts/XP.
Content stays 685/685, quests 198/198.
No verbatim upstream imports.

Gap fixes (3 groups): Grand Exchange scoreboard —
::exchange / grand-exchange:scoreboard report trades,
buys/sells, quantities, coin totals and tax paid lifetime,
history rows against the cap, and offer slots by state;
recorded history rows count lifetime, unfinished/aborted
count nothing. Magic Carpets scoreboard — ::carpet /
magic-carpets:scoreboard report flights, fares paid and
free flights lifetime, last route, current station/fare
and destinations from here; departures count lifetime,
refused counts nothing. Enchant Jewellery scoreboard —
::enchant / enchant-jewellery:scoreboard report pieces,
casts and Magic XP lifetime, last enchant, spells
unlocked of seven with the next spell/level, and
enchantable pieces/cosmic runes held; successful casts
count lifetime, refused counts nothing. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(grandexchange/magiccarpets/enchantjewellery 247,
serialized low-memory flags), affected tests pass
(grandexchange, magiccarpets, enchantjewellery 247).
Full suite once via scripts/test-cache.sh --full,
counted from ~/workspace/phase247-tests.log: 128
packages ok, 0 FAIL, 8,084 top-level PASS + 1,567
subtests, 9 SKIP. Not live/phone-verified.

Inert/named gaps remaining (estimate ~56 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan/
chef/forger/pyre/fletcher/grove/mason, region classifier
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing
Trawler sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Brimhaven flashing-pillar scene,
Blast Furnace machinery jobs, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries (matchmaking queues, Soul Wars/LMS/Clan
Wars/Fight Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 248 (2027-01-02): gap-fixing batch 48

Plan: docs/phases/PHASE248_PLAN.md. Census: ~56 named-gap
clauses remaining after Phase 247; boost pacts cover every
skill and the minigame scoreboards are done, so highest
impact fixed: a Gnome Gliders scoreboard with lifetime
flights, a Spirit Trees scoreboard with lifetime trips,
and a Bolt Enchanting scoreboard with lifetime bolts.
Content stays 685/685, quests 198/198.
No verbatim upstream imports.

Gap fixes (3 groups): Gnome Gliders scoreboard —
::glider / gnome-gliders:scoreboard report flights and
quick flights lifetime, last route, previous stop, stops
unlocked of seven, Grand Tree gate and current stop;
departures count lifetime, refused counts nothing.
Spirit Trees scoreboard — ::spirittree /
spirit-trees:scoreboard report trips lifetime, last
origin/destination, trees available of fourteen with
grown/house availability, network gates and current
tree; departures count lifetime, refused counts nothing.
Bolt Enchanting scoreboard — ::bolts /
bolt-enchanting:scoreboard report bolts, casts and Magic
XP lifetime, last enchant, gems unlocked of ten with the
next gem/level, and enchantable/enchanted bolts and
cosmic runes held; successful casts count lifetime,
refused counts nothing. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean on touched files (one pre-existing
EqualFold hint at boltenchanting/cast.go:32, untouched),
race clean (gnomegliders/spirittrees/boltenchanting 248,
serialized low-memory flags), affected tests pass
(gnomegliders, spirittrees, boltenchanting 248).
Full suite once via scripts/test-cache.sh --full,
counted from ~/workspace/phase248-tests.log: 128
packages ok, 0 FAIL, 8,087 top-level PASS + 1,567
subtests, 9 SKIP. Not live/phone-verified.

Inert/named gaps remaining (estimate ~53 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan/
chef/forger/pyre/fletcher/grove/mason, region classifier
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing
Trawler sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Brimhaven flashing-pillar scene,
Blast Furnace machinery jobs, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries (matchmaking queues, Soul Wars/LMS/Clan
Wars/Fight Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 249 (2027-01-02): gap-fixing batch 49

Plan: docs/phases/PHASE249_PLAN.md. Census: ~53 named-gap
clauses remaining after Phase 248; boost pacts cover every
skill and the minigame scoreboards are done, so highest
impact fixed: an Eagle Transport scoreboard with lifetime
flights, a Crafting Spells scoreboard with lifetime casts,
and a Dwarf Cannon scoreboard with lifetime setups/shots.
Content stays 685/685, quests 198/198.
No verbatim upstream imports.

Gap fixes (3 groups): Eagle Transport scoreboard —
::eagles / eagle-transport:scoreboard report flights by
direction lifetime, last route, quest/rope gates and the
eyrie stood in; departures count lifetime, refused counts
nothing. Crafting Spells scoreboard — ::craftspells /
crafting-spells:scoreboard report casts by family, items
made and Magic/Crafting XP lifetime, last spell, spells
unlocked of seven with the next spell/level, and materials
held; successful casts count lifetime, refused or queued
counts nothing until it lands. Dwarf Cannon scoreboard —
::cannon / dwarf-cannon:scoreboard report setups, shots
by ball, damage and Ranged XP lifetime, and the placed
cannon's kind, stage, load, capacity and decay; completed
setups, shots and resolved-hit XP count lifetime, refused
setup counts nothing. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(eagletransport/craftingspells/dwarfcannon 249,
serialized low-memory flags), affected tests pass
(eagletransport, craftingspells, dwarfcannon 249).
Full suite once via scripts/test-cache.sh --full,
counted from ~/workspace/phase249-tests.log: 128
packages ok, 0 FAIL, 8,090 top-level PASS + 1,567
subtests, 9 SKIP. Not live/phone-verified.

Inert/named gaps remaining (estimate ~50 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan/
chef/forger/pyre/fletcher/grove/mason, region classifier
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing
Trawler sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Brimhaven flashing-pillar scene,
Blast Furnace machinery jobs, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries (matchmaking queues, Soul Wars/LMS/Clan
Wars/Fight Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 250 (2027-01-02): gap-fixing batch 50

Plan: docs/phases/PHASE250_PLAN.md. Census: ~50 named-gap
clauses remaining after Phase 249; boost pacts cover every
skill and the minigame scoreboards are done, so highest
impact fixed: a Shantay Pass scoreboard with lifetime
crossings, a Drakan's medallion scoreboard with lifetime
teleports, and a Greegrees scoreboard with lifetime
transforms. Content stays 685/685, quests 198/198.
No verbatim upstream imports.

Gap fixes (3 groups): Shantay Pass scoreboard —
::shantay / shantay-pass:scoreboard report crossings by
direction, passes bought/taken, fines, jailings,
transfers, escapes and lock picks lifetime, plus desert
gate, warnings and jailed/escaped/prisoner standing;
completed crossings/purchases count lifetime, refused
counts nothing. Drakan's medallion scoreboard —
::drakan / drakan-medallion:scoreboard report teleports,
last destination, Slepe unlocks, tablets inspected/
crumbled and locked attempts lifetime, and destinations
unlocked of four; teleports proceeding past confirm
count lifetime, refused/locked counts no teleport.
Greegrees scoreboard — ::greegree / greegree:scoreboard
report transforms, reverts, wrenches and equip refusals
lifetime, current/last form and greegrees worn/held;
non-silent transforms count lifetime, silent bootstrap
re-apply counts nothing. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(shantaypass/drakansmedallion/greegrees 250,
serialized low-memory flags), affected tests pass
(shantaypass, drakansmedallion, greegrees 250).
Full suite once via scripts/test-cache.sh --full,
counted from ~/workspace/phase250-tests.log: 128
packages ok, 0 FAIL, 8,093 top-level PASS + 1,567
subtests, 9 SKIP. Not live/phone-verified.

Inert/named gaps remaining (estimate ~47 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan/
chef/forger/pyre/fletcher/grove/mason, region classifier
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing
Trawler sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Brimhaven flashing-pillar scene,
Blast Furnace machinery jobs, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries (matchmaking queues, Soul Wars/LMS/Clan
Wars/Fight Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 251 (2027-01-02): gap-fixing batch 51

Plan: docs/phases/PHASE251_PLAN.md. Census: ~47 named-gap
clauses remaining after Phase 250; boost pacts cover every
skill and the minigame scoreboards are done, so highest
impact fixed: an Entrana scoreboard with lifetime ferry
crossings, a Wilderness Ditch scoreboard with lifetime
jumps, and a Graceful outfit scoreboard with lifetime
activations. Content stays 685/685, quests 198/198.
No verbatim upstream imports.

Gap fixes (3 groups): Entrana scoreboard — ::entrana /
entrana:scoreboard report boardings, returns and
refusals (with last reason) lifetime, plus live
admissibility and boarded standing; completed
boardings/returns and refused boardings count lifetime.
Wilderness Ditch scoreboard — ::ditch /
wilderness-ditch:scoreboard report crossings by
direction and blocked clicks lifetime, plus
north-of-ditch/force-moving/click-delay standing;
scheduled jumps count lifetime, guarded clicks count
blocked only. Graceful outfit scoreboard — ::graceful /
graceful:scoreboard report activations, full-set
activations and best pieces lifetime, pieces worn of
six, substitute cape, live bonus percent and worn
weight; signature changes onto a positive bonus count
lifetime, unchanged restore calls count nothing.
SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(entrana/wildernessditch/gracefuloutfit 251,
serialized low-memory flags), affected tests pass
(entrana, wildernessditch, gracefuloutfit 251).
Full suite once via scripts/test-cache.sh --full,
counted from ~/workspace/phase251-tests.log: 128
packages ok, 0 FAIL, 8,096 top-level PASS + 1,567
subtests, 9 SKIP. Not live/phone-verified.

Inert/named gaps remaining (estimate ~44 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan/
chef/forger/pyre/fletcher/grove/mason, region classifier
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing
Trawler sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Brimhaven flashing-pillar scene,
Blast Furnace machinery jobs, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries (matchmaking queues, Soul Wars/LMS/Clan
Wars/Fight Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 252 (2027-01-02): gap-fixing batch 52

Plan: docs/phases/PHASE252_PLAN.md. Census: ~44 named-gap
clauses remaining after Phase 251; boost pacts cover every
skill and the minigame scoreboards are done, so highest
impact fixed: a toxic blowpipe scoreboard with lifetime
loads, a skillcape scoreboard with lifetime boosts, and a
Stronghold of Security scoreboard with lifetime entries,
descents, portal uses and claims. Content stays 685/685,
quests 198/198. No verbatim upstream imports.

Gap fixes (3 groups): blowpipe scoreboard — ::blowpipe /
toxic-blowpipe:scoreboard report scales/darts loaded,
checks and dismantles lifetime, plus pipes held/worn and
the focused pipe's live scales, darts and readiness;
actual loads, Check actions and dismantles count lifetime.
Skillcape scoreboard — ::skillcape / skillcape:scoreboard
report boosts lifetime, skills at 99 of 24, maxed
standing, capes/hoods carried or worn and the worn cape's
skill; a boost that raises a skill counts lifetime,
refused boosts count nothing. Stronghold of Security
scoreboard — ::stronghold /
stronghold-of-security:scoreboard report entries,
descents, portal uses/refusals and claims lifetime, plus
floors claimed of four, completion, sceptre charges and
boots held; entrance, scheduled descent, portal use or
refusal and first-time claim count lifetime.
SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(toxicblowpipe/skillcapes/shortcuts 252, serialized
low-memory flags), affected tests pass (toxicblowpipe,
skillcapes, shortcuts 252).
Full suite once via scripts/test-cache.sh --full,
counted from ~/workspace/phase252-tests.log: 128
packages ok, 0 FAIL, 8,099 top-level PASS + 1,567
subtests, 9 SKIP. (First attempt interrupted by a
runtime restart at 40 packages, kept separate as
~/workspace/phase252-tests-interrupted.log and rerun
in full; counts are from the rerun only.) Not
live/phone-verified.

Inert/named gaps remaining (estimate ~41 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/swift/
greed/fury/ward/aegis/precision/focus/sorcery/devotion/
endurance/vitality/reaper/delver/forager/angler/trapper/
pilferer/runesmith/alchemist/artisan/chef/forger/pyre/
fletcher/grove/mason, region classifier core-table
approximation (exact borders, underground and instance
tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing Trawler
sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed Sepulchre
floor scenes, Brimhaven flashing-pillar scene, Blast
Furnace machinery jobs, Maze/Pillory scenes, Moons camp
scene, chatbox-driven interfaces, in-process registries
(matchmaking queues, Soul Wars/LMS/Clan Wars/Fight
Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

## Phase 253 (2027-01-02): gap-fixing batch 53

Plan: docs/phases/PHASE253_PLAN.md. Census: ~41 named-gap
clauses remaining after Phase 252; boost pacts cover every
skill and the minigame scoreboards are done, so highest
impact fixed: a charged jewellery scoreboard with lifetime
teleports, a Prayer scoreboard with lifetime burials, and
a spell teleport scoreboard with lifetime tablets.
Content stays 685/685, quests 198/198.
No verbatim upstream imports.

Gap fixes (3 groups): jewellery scoreboard — ::jewellery /
jewellery:scoreboard report teleports, charges used,
crumbles, checks and pieces recharged lifetime, plus
pieces held/worn by charge standing and total charges;
arrived teleport, spent finite charge, Check and actual
recharge count lifetime. Prayer scoreboard — ::prayer /
prayer:scoreboard report bones buried (hand/ground/
remote), ashes scattered, XP earned and altar prays/
points restored lifetime, plus live points and bones/
ashes held; consumed bone, scattered ashes, granted XP
and restoring/full altar pray count lifetime. Spell
teleport scoreboard — ::tablets /
spell-teleports:scoreboard report tablets broken/refused
and Wilderness warnings shown/confirmed/declined
lifetime, plus tablets held and warnings still on;
broken/refused tablet and answered warning count
lifetime. SEAMS.md updated.

Verified: go build ./..., CGO_ENABLED=0 build
(affected), go vet (affected), gofmt clean, gopls
per-file check clean (all touched files), race clean
(jewellery/prayer/spellteleports 253, serialized
low-memory flags), affected tests pass (jewellery,
prayer, spellteleports 253).
Full suite once via scripts/test-cache.sh --full,
counted from ~/workspace/phase253-tests.log: 128
packages ok, 0 FAIL, 8,102 top-level PASS + 1,567
subtests, 9 SKIP. Not live/phone-verified.

Inert/named gaps remaining (estimate ~38 named-gap
clauses): templated raid/minigame scenes, raid mode
rooms, scoreboard HUDs beyond the boss bar, Trouble
Brewing, Soul Wars, Last Man Standing, Clan Wars, Fight
Pits, Barbarian Assault, Bounty Hunter, Mage Training
Arena, Pyramid Plunder, Volcanic Mine, Tempoross,
Nightmare Zone, Fishing Trawler, Shades of Mort'ton,
Wintertodt, Guardians of the Rift, Rogues' Den, Hallowed
Sepulchre, Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts/combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan/
chef/forger/pyre/fletcher/grove/mason, region classifier
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing Trawler
sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed Sepulchre
floor scenes, Brimhaven flashing-pillar scene, Blast
Furnace machinery jobs, Maze/Pillory scenes, Moons camp
scene, chatbox-driven interfaces, in-process registries
(matchmaking queues, Soul Wars/LMS/Clan Wars/Fight
Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits stand.

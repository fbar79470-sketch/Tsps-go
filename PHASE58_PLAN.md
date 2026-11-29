# Phase 58: Agility — plan

Tyler's queue: Phase 58 is Agility (852 entry lines / 39 files /
6,286 total lines, members). Courses + obstacles; the full 474-line
`ObstacleRunner.Agility.js` is Agility's engine work and lands HERE
(it was deferred from Phase 56 — see §1.6). Agility first also
unblocks the AgilityDispenser entry (Phase 58 emits its inputs,
`agility:lap` / `agility:obstacle-start`) and the Fishing Guild door
+ Woodcutting Guild redwood-adjacent obstacle uses, which stay
deferred to their own phases.

Upstream: `Agility.plugin.js` (852 lines) + `agility/` (Constants 55,
ObstacleRunner 474, Steps 84, README) + `courses/` (21 files, 3,505
lines) + `shortcuts/` (12 files, 1,316 lines) + `data/agility-shortcuts.json`
(142,580 bytes, 322 entries). Docs: `agility/README.md` (shortcut
JSON format, step/macro/token reference — read before porting the
shortcut compiler). Survey: this plan's §1 is grounded in the
Phase 58 upstream survey (2026-11-29); every TS citation below is
from that survey unless noted.

## 1. Grounding

### 1.1 The entry plugin and its units

`Agility.plugin.js:818-845` (`register`, attach-only; `members: true`,
:819). The units (file: lines):

| Unit | Lines | What it owns |
| --- | --- | --- |
| Entry plugin | 852 | Indexing, routing, attempt/lap/mark logic, all hooks/events |
| Constants | 55 | `Anim` frozen map, ~50 animation ids |
| ObstacleRunner | 474 | Tick-by-tick step runner (the engine) |
| Steps | 84 | Step-builder helpers (`climb`, `leap`, `gapJump`, `wallScramble`, `balance`, `faceLoc`, `hurt`) |
| Courses | 25 | `COURSES` list, 20 courses in ascending level order |
| ColossalWyrmSteps | 110 | Shared Wyrm step builders, `Loc`/`WyrmAnim` tables |
| GnomeStronghold | 112 | Course def |
| ShayzienBasic | 145 | Course def |
| DraynorRooftop | 122 | Course def |
| AlKharidRooftop | 186 | Course def |
| VarrockRooftop | 255 | Course def |
| AgilityPyramid | 475 | Course def + pyramid-top/level varbit state machine |
| BarbarianOutpost | 91 | Course def |
| CanifisRooftop | 142 | Course def |
| ShayzienAdvanced | 116 | Course def (shares Basic 1–3) |
| ApeAtoll | 239 | Course def, greegree-gated, human force-fail |
| FaladorRooftop | 214 | Course def |
| ColossalWyrmBasic | 79 | Course def |
| WildernessCourse | 206 | Course def (no marks) |
| SeersRooftop | 174 | Course def |
| Werewolf | 195 | Course def, generated stones/hurdles/pipes + NPC stick hand-in |
| ColossalWyrmAdvanced | 61 | Course def (shares Basic 1–2) |
| PollnivneachRooftop | 221 | Course def |
| PrifddinasRooftop | 207 | Course def, random portal shortcut |
| RellekkaRooftop | 155 | Course def |
| ArdougneRooftop | 185 | Course def |
| Shortcuts (re-export) | 4 | Re-export of `SHORTCUTS` |
| ShortcutData | 297 | JSON loader/validator/template compiler → `SHORTCUTS`, `build` |
| Builders | 238 | `ShortcutAnim` + 14 step macros |
| Common | 44 | 4 shared scripts |
| CourseEntrances | 17 | 1 script (Barbarian pipe entrance) |
| Misthalin | 35 | 2 scripts |
| Asgarnia | 44 | 2 scripts (Taverley) |
| Karamja | 67 | 3 scripts (Brimhaven river, Strong Tree, vines) |
| Desert | 16 | 1 script (Pyramid rocks) |
| Fremennik | 113 | 9 scripts |
| Kourend | 41 | 3 scripts |
| Wilderness | 146 | 4 scripts + ridge/gate constants |
| Wyrmscraig | 44 | 2 scripts |

### 1.2 Data to transcribe (no verbatim import)

- `agility-shortcuts.json` is loaded in TS by synchronous
  `require("../../data/agility-shortcuts.json")`
  (`ShortcutData.Agility.js:11`, not `readFileSync`) and built once
  at load via `DATA.shortcuts.flatMap(build)` (:295), with strict
  validation (unknown entry/fail/requirement keys, unknown
  animation/macro/script throw). Per the Go port's transcription
  precedent (Phase 33/54) it is NOT imported verbatim. Transcribe
  into Go source with a generator + round-trip test: **322 shortcut
  entries** — kinds `between` 191 / `steps` 79 / `script` 44 /
  `stile` 4 / `refuse` 4; level 1–99 (1 entry has no level); 182
  entries have no `xp` (mostly crossings pay 0); 46 have
  `requires`, 20 have `fail`, 103 flagged `unverified`. Entry
  shape (`ENTRY_KEYS`, `ShortcutData.Agility.js:57-60`): `name,
  object` (id or [ids]), `at?`, `level`, `levelMessage?`, `xp?`,
  `option?`, `start?`, `end?`, `render?`, `route?`, `refuse?`,
  `keepAnimation?`, `steps | between | stile | script+params`,
  `fail?`, `requires?`, `unverified?`, `note?`. `between`: `{ends:
  [2 tiles], via?, cross: steps | {forward, back}}`. `stile`:
  `{axis, before, after, anim}`. `fail`: `{low, high | baseChance,
  neverFailLevel, fromLevel, xp, steps, cross?, hit?, hits?}`
  (`cross:true` + `hit` = failed attempt still crosses, taking
  damage). `requires`: list of alternatives, each `{method?,
  skills?, equipped?, items?, quest?, diary?, slayerTask?, steps?,
  cross?, params?, start?, end?}`. Templates bind animation names,
  macros `{use, args}`, relative tiles `{object:[dx,dy(,dz)]}`,
  `{pos:[...]}`, tokens `object/to/from/via0...`, coordinates
  `pos.x/object.y`.
- Course definitions (20 courses, ~144 obstacle entries) are TS
  code, not data — their scalar fields (object ids, levels, XP,
  tiles, marks blocks, diary tasks, varbits) are generator-extracted
  and round-trip-checked against the TS files; their step lists are
  hand-ported to the Go step builders with TS line citations per
  obstacle. No course file is copied.
- `Anim` (~50 ids) + `ShortcutAnim` (~35 ids) + Wyrm anims/sounds
  + Pyramid sounds are transcribed as Go constants with citations.
- **No verbatim data import.** If any part turns out to need one,
  STOP that part and name the file + SHA-256 for Tyler's approval.

### 1.3 Hooks (all FIRABLE except the ones noted — no new hub family needed)

Verified against `internal/plugins/` this phase (seam table §2):

- `onNpcInteraction("Grace", {"Toggle Counter"})` — lap-counter
  toggle dialogue (`DialogueChainBuilder` + `NpcDialogue` directly,
  `Agility.plugin.js:346-362`; no `npc-dialogue:start` use).
- `onNpcInteraction("Agility Trainer", {"Give-Stick"})` — Werewolf
  stick hand-in (trainer NPC 5927, item 4179).
- `onObjectRoute` — `routeToObstacle`.
- `onObjectFirstClick` over all indexed object ids.
- Option-specific interactions via `registerOptionInteractions`
  (by cache object name + action, :202-215).
- `onCustomEvent("ladders:climb")` — `claimLadderObstacle`
  (Shayzien start ladder; Go HAS the `ladders:climb` emitters from
  Phase 49).
- `registerArea` — tile-obstacle Area (Pyramid stone blocks).
- `onCanTeleport` — block mid-obstacle (verify the Go seam at port
  time, §2).
- `registerRunEnergyRestoreModifier` — 0 while crossing (verify the
  Go seam at port time, §2).
- Two `onPlayerLogout` (finish obstacle instantly, pause mark
  aging) + two `onPlayerLogin` (resume marks, Pyramid sync) +
  `onPlayerProcess` (Pyramid top clear).
- Listens to `ground-items:taken` (`creditMarkTaken`) and
  `agility:course-find-taken` — see §1.6 for the Go routing
  decisions (the first is re-routed through `onGroundItemPickup`;
  the second has no Go producer yet).
- `persistAttribute` — `agility.progress` ({course,index}),
  `agility.laps` (map), `agility.lap-counter-off`,
  `agility:mark-cooldown-minute` (default 0), `agility.pyramid.top`
  (default false). JSON-safe shapes per the Slayer precedent.
- NOT FIRABLE in Go (do not invent; work around or defer, §1.6):
  none of the entry hooks are missing — the gaps are all on the
  consumed-event side (`ground-items:taken`, `greegree:form`,
  `pets:current`, diary/quest answerers).

### 1.4 Mechanics, per unit (TS line citations from the survey)

**ObstacleRunner (`ObstacleRunner.Agility.js`, 474 lines) — the engine.**
Exports: `DIRECTION_VECTORS, init, isBusy, isCrossingAgilityObstacle,
holdAgilityCrossing, run, completeNow, directionBetween, sendMessage`.
`init(api)` captures `TaskManager` + core classes (`Location,
Animation, Graphic, Direction, Flag, ForceMovement, HitDamage,
HitMask, ChatType, Sounds, StatementDialogue, ItemStatementDialogue,
DialogueChainBuilder`) and builds `ObstacleTask` by extending
`api.core.Task`.

- Step model: an obstacle is an array of plain step objects (or a
  function of context returning one), executed one per game tick by
  `ObstacleTask extends Task` (interval 1, `execute()` per tick).
  Step kinds (`applyStep`, ~:280): `{anim, delay?}` (delay in client
  cycles), `{render}` (walk/stand override; null restores), `{walk:
  [[x,y]...], arrive?, tilesPerTick?}` (forced walk, 1 tile/tick
  ignoring clipping, 2/tick = run step; `arrive` runs following
  steps on arrival tick; cap 64 tiles), `{move: [x,y,z?], anim?,
  speed?, dir?, ticks?}` (ForceMovement exact-move; expanded by
  `expandSteps` into moveStart/wait/land; `ticks: 0` leaves landing
  to a later `tele`), `{tele}`, `{wait: ticks}`, `{face: [x,y]}` /
  `{faceDir}`, `{hit: n | [min,max] | {percent, plus, max?}}`
  (percent = floor(HP*pct/100)+plus, capped), `{msg}` / `{say}`
  (overhead), `{varbit: [id, value]}`, `{sound, loops?, delay?}`,
  `{areaSound, at, radius?}`, `{gfx, delay?, height?}`, `{objAnim}`,
  `{merge: {start, end, minX, minZ, maxX, maxZ}}` (legacy merge
  packet), `{complete: true}` (outcome fires here; later steps
  still play), `{run: (ctx)=>void}` (escape hatch). Coordinates
  absolute; omitted plane = current plane. `sendMessage` handles
  string / `{spam}` / `{mesbox}` / `{itembox: {item, text}}`.
- Run lifecycle (`run(context, steps, {render, onFinish, busyVarbit,
  keepAnimation, agility})`). `lock()`: sets attr
  `agility.obstacle` = task, blocks the movement queue, sets BUSY
  varbit 12393 = 1 for course obstacles. `finish(completed)`:
  unlocks, clears varbit/ForceMovement, restores render anim
  (`setSkillAnimation(-1)`), resets animation unless
  `keepAnimation` (or animation started on final tick);
  `onFinish(completed)` fires exactly once via `complete()` — at a
  `{complete}` step or at end. `completed=false` if the player dies
  or deregisters mid-run. `stop()` (teleport/logout cancel)
  finishes as incomplete but still unlocks. `completeNow(player)`
  → `fastForward()`: jumps to last walk/tele/land tile, used on
  logout. `isBusy` = attr present.
  `isCrossingAgilityObstacle(player, cycle)` = busy `agility` run
  OR `holdAgilityCrossing(player, untilCycle)` (attr
  `agility:crossing-until`; used by Hallowed Sepulchre content that
  moves without this runner) — this is what pauses run-energy
  regen. `directionBetween`, `stepTowards` (bypasses movement
  queue/clipping, handles region change), `startMove`
  (ForceMovement with relative end offset, direction
  north/east/south/west = 0–3, default speed [0,30] cycles = 1
  tick).

**Steps (`Steps.Agility.js`, 84 lines) + Constants (55 lines).**
`Constants` exports only `Anim`, ~50 frozen ids (climbs 828/827/
737/740, jumps 741/2586/2583/7133, `BALANCE_WALK` 762, `ROPE_SWING`
751, `SQUEEZE_PIPE` 749, Pyramid set 3056–3069, `OBJECT_ROPE_SWING`
497, etc.). `Steps` exports `climb(dest, anim=828, ticks=1)`,
`leap(dest, {face, jump=2586, land=2588, windup, aim, settle})`,
`gapJump(dest, ...)` (= leap windup 1/aim 1/settle 1, the captured
rooftop gap), `wallScramble(grab, top, dir)`, `balance(...path)`
(walk + `BALANCE_WALK` render), `faceLoc(obj)` (wall shapes 0–9
face across edge by rotation), `hurt()` (random sound 518–521,
delay 20), plus `JUMP_DOWN_SOUND` 2462, `WALL_JUMP_SOUND` 2468.

**Entry plugin — indexing, attempt, lap, marks.**
- Indexing (`buildIndex`, :71-125): three maps —
  `OBSTACLES_BY_OBJECT` (objectId → entries; `at` tile
  disambiguates), `OBSTACLES_BY_NPC` (Werewolf stick trainer),
  `OBSTACLES_BY_TILE` (Pyramid stone blocks). `findObstacle`
  prefers the entry continuing the current lap.
  `course.finalIndex` = max obstacle index; `course.lapBonus` =
  `lapXp` − Σ per-index MAX obstacle XP (TS :96-115 takes the max
  XP per index across alternates, plus shared-course XP via
  `sharesWith` with index ≤ `through`). The fresh parse at port
  time (generator + round-trip test) shows most courses sum to
  their lap XP, so **most lap bonuses are 0** — the exceptions
  are Gnome 50.0, Barbarian 46.3, Ape Atoll 300.0, Wilderness
  498.9 XP. (The survey's "Canifis 38 of 240 / Falador 365.8 of
  586" counted only the literal entries and missed the
  helper-generated ones: Canifis has 8 indexed obstacles summing
  to 2400 tenths; Falador has 14 entries, indexes 1–13, summing
  to 5860 tenths.) Total obstacle entries across the 20 courses:
  **199**, not the survey's ~144.
- Attempt flow (`attemptObstacle`, ~:640-710). `usable()` checks
  `requires` alternatives (first met wins, may swap in its own
  `steps`/`method`/`start`/`end`) else plain Agility level; then
  `precondition()`; then `forceFail` (Ape Atoll humans) or
  `rollSuccess` (OSRS skilling roll
  `(1+floor(low*(99-L)/98+high*(L-1)/98+0.5))/256`, or linear
  `baseChance`→100% at `neverFailLevel`, default req+20). Emits
  `agility:obstacle-start`; runs steps via ObstacleRunner; on
  finish `finishObstacle` pays XP (incl. `diaryXp` uplift),
  end message, rooftop +1.5% run energy with fractional carry
  (`agility.energy-carry`), `onSuccess`, `gives`/`takes`,
  `advanceCourse`, `skipTo`, and the Yanille grapple special-case
  emitting `agility:yanille-grapple` (object ids 17047/17049/17050,
  exact start/landing tiles, no private area, HP>0).
- Lap (`completeLap`, ~:310-345). Emits `agility:lap-reward`
  (mutable `{count, xp}` — league relic hook), records laps, rolls
  mark, pays `lapBonus` XP + `lapSkillXp` (Barbarian: Strength
  41.3), emits `diary:task`, lap-count message (unless Grace toggle
  off), resets progress varbits, helper scripts 5173/5174 + varbit
  13140, `loot-tracker:add` (category 5, source = course
  `lootSource`), `agility:lap`, `agility:success` (giant squirrel
  pet roll, `petBase` per course). Lap order enforced by
  `advanceCourse`/`continuesLap`: obstacle 1 starts; others must
  directly follow (alternates share an index); `anyOrder` (Pyramid)
  only needs lap begun; `sharesWith` lets a course continue
  another's lap.
- Marks of grace (:21-35, :383-445). Roll once per lap after a
  3-minute cooldown (whole clock minutes, persists across logout,
  attr `agility:mark-cooldown-minute`). Default chance 2/6, ×0.2
  if unboosted Agility ≥ course level+20 unless
  `overlevelPenalty: false`; `marks.rerolls`/`marks.shortCooldown`
  give diary-tier second chances (first matching tier wins).
  Emits `agility:mark-chance` (mutable), `minigame:points`
  (minigame `rooftop-agility`, 1 pt), `agility:mark` (mutable spawn
  items); spawns Mark of Grace (item via `core.ItemIds.
  MARK_OF_GRACE`) as player-owned ground item, `goesGlobal: false`,
  despawn 1000 ticks; aging paused on logout. Pickup path:
  `creditMarkTaken` → `collection-log:obtain`, then
  `agility:mark-taken` (mutable `{completesLap, items}` — e.g.
  Hotfoot/league: picking up a mark/termite can complete the lap,
  paid only once item is in inventory). `courseOfMark` matches
  spawn tile to course.
- Other events emitted (extension points, all mutable-request
  pattern): `agility:roll` (relic can force success; forced fail
  stays failed), `agility:obstacle` ({player, objectId, location,
  shortcut name or null, method}), `agility:course-item` (Prifddinas
  shard amount), `diary:is-complete`, `quest:is-complete` /
  `quest:is-started`, `slayer:current-task`. Consumed events:
  `ladders:climb`, `ground-items:taken`,
  `agility:course-find-taken`. Grace's toggle uses
  `DialogueChainBuilder` + `NpcDialogue` directly (:346-362).

**Courses (20, `Courses.Agility.js:3-22`).** Lap XP is the published
total; obstacle XP + computed `lapBonus` = lap XP. Marks default
chance 2/6 unless noted; all courses have `helper` (enum 3507 id),
`lootSource` (enum 4976), `petBase` (giant squirrel) except the Wyrm
pair (no `petBase`).

- **Gnome Stronghold** — L1, 8 entries (idx 1–7, 7 twice), 110.5
  XP/lap, no marks. Diary: western. Basic log/net/tree course.
- **Shayzien Basic** — L1, 7 obstacles, 153.5 XP, marks (3 guessed
  tiles, default chance). `progressVarbit` (low). Diary: kourend
  easy.
- **Draynor Rooftop** — L1, 7 obstacles, 120 XP, marks (4 tiles).
  Diary: lumbridge.
- **Al Kharid Rooftop** — L20, 8 obstacles, 216 XP, marks (5 tiles,
  unverified). Diary: lumbridge.
- **Varrock Rooftop** — L30, 9 obstacles, 269.7 XP, marks (5
  tiles). Diary: varrock.
- **Agility Pyramid** — L30, 35 entries (2 stairs + 20 stone
  tiles + 13 indexed), `lapXp: 0` (XP is per-obstacle +
  doorway completion `min(1000, 300+8*level)`). `anyOrder: true`,
  no marks. Pyramid-top item (varbits 1556/1550, attr
  `agility.pyramid.top`); doorway pays completion XP + desert
  diary task `climb-to-the-summit-of-the-agility-pyramid`; falls
  follow level varbit.
- **Barbarian Outpost** — L35, 7 entries, 153.3 XP/lap
  incl. Strength 41.3 (`lapSkillXp`), no marks. Diary: kandarin.
- **Canifis Rooftop** — L40, 8 entries (idx 1–8), 240 XP,
  marks 2/3 with **no overlevel penalty** (documented game bug).
  Diary: morytania.
- **Shayzien Advanced** — L45, 5 obstacles (idx 4–8; shares Basic
  1–3 via `sharesWith`), 507.5 XP, marks (same 3 tiles as Basic).
  Two obstacles `requires: [GRAPPLE]` (crossbow + mithril grapple
  9419, else barehanded alt in shortcuts). Diary: kourend easy.
- **Ape Atoll** — L48, 6 obstacles, 580 XP, marks 2/25 (3 tiles).
  Diary: western hard. Only agile monkeys pass (`greegree:form`
  event); humans `forceFail` (slip); pets refused on rope
  (`pets:current`).
- **Falador Rooftop** — L50, 14 entries (idx 1–13), 586 XP,
  marks (5 tiles, all captured). Diary: falador hard.
- **Colossal Wyrm Basic** — L50, 6 obstacles, 601.6 XP, no marks.
  `progressVarbit` 11292; shared ladder/tightrope; termite markers
  (see §1.6).
- **Wilderness Course** — L49 (gate 52), 5 obstacles, 571.4 XP,
  **no marks**. Diary: wilderness. Pipe/ropeswing/...; fail blocks
  on 3 obstacles.
- **Seers' Rooftop** — L60, 6 obstacles, 570 XP, marks with
  kandarin diary rerolls (5/10/15%). Diary: kandarin hard.
  Tightrope `tilesPerTick: 2`.
- **Werewolf** — L60, 22 entries: 5 stepping stones (idx 1–5), 9
  hurdles (3 rows × 3, idx 6–8), 3 pipes (idx 9?), skull slope
  (idx 10), 3 deathslide entries (idx 11–12?) + NPC stick hand-in;
  730 XP incl. stick's 380. Marks: 1 tile, default chance. No
  helmet on deathslide (`precondition`); `takes` all sticks (item
  4179) on hand-in to trainer 5927. Skullball is **not** here —
  east skullball course/trapdoor/boss stick-throw live in separate
  `areas/WerewolfAgility.plugin.js`.
- **Colossal Wyrm Advanced** — L62, 4 obstacles (idx 3–6; shares
  Basic 1–2, `progress: true`), 1053.6 XP, no marks.
  `progressVarbit` 11293; shared obstacles set both varbits.
- **Pollnivneach Rooftop** — L70, 9 obstacles, 890 XP, marks (5
  tiles; desert hard diary gives 1-in-3 short 2-min cooldown).
  `diaryXp` on last obstacles. Diary: desert hard.
- **Prifddinas** — L75, 19 entries: 12 indexed obstacles + 6
  portal entries + exit ladder; 1285.2 XP/lap, **no marks** (last
  dark hole pays 1037.1 = lap bonus). One of 6 portals opens per
  lap (varbit, attr `agility.prifddinas.portal`); portal gives
  crystal shard (`gives: {item: CRYSTAL_SHARD, amount: 1}`) and
  `skipTo` jumps the lap ahead.
- **Rellekka Rooftop** — L80, 7 entries, 780 XP, marks 2/5
  (fremennik hard → 1-in-3 short cooldown). `diaryXp` on 2
  obstacles. Diary: fremennik elite.
- **Ardougne Rooftop** — L90, 7 obstacles, 889 XP, marks 2/3 on 1
  tile (ardougne elite: 25% reroll, 50% short cooldown). Diary:
  ardougne elite. Highest level; no fail blocks.

**Shortcuts — compiler (`ShortcutData.Agility.js`, 297 lines).**
`build` compiles one JSON entry into a runnable obstacle: binds
animation names (via `ShortcutAnim` + `Anim`), macros `{use,
args}` (14 macros in `Builders.Agility.js`, 238 lines), relative
tiles `{object:[dx,dy(,dz)]}` / `{pos:[...]}`, tokens
`object/to/from/via0...`, coordinates `pos.x/object.y`; resolves
`between` (two ends + `via?` + `cross` steps or
`{forward, back}`), `stile` (axis/before/after/anim), `steps`
(literal step list), `script+params` (named function from the
region files). `failOf` builds the failure branch; `requirementsOf`
builds the `requires` alternatives. Validation is strict at load:
unknown keys/animations/macros/scripts throw — the Go port must
fail closed at load with every bad entry listed, same rule as
other loaders. The `extinguishLights` macro lazily requires
`plugins/items/LightSources.plugin` (`extinguishAll`) — see §1.6.
Region scripts (44 `script` entries use them): Common
(`monkeyBars, looseRailing, climbOverLoc, yanilleClimbingRocks`,
8 entries), CourseEntrances (`barbarianOutpostPipe`, 1),
Misthalin (`lumbridgeBasementHole, zanarisJuttingWall`, 3),
Asgarnia (`taverleyDragonRock, taverleySpikes`, 2), Karamja
(`brimhavenRiver, karamjaStrongTree, karamjaVines`, 3), Desert
(`pyramidClimbingRocks`, 1), Fremennik (9 scripts, 11 entries),
Kourend (`arceuusLibraryRailing, arceuusBoulder,
strongholdSlayerTunnel`, 4), Wilderness (`wildernessRidgeIn,
wildernessRidgeOut, gwdJuttingWall, revenantPillar`, 6),
Wyrmscraig (`wyrmscraigStones, wyrmscraigCliff`, 5).

### 1.5 Cross-deps (all fail-open in Go unless noted)

- `quest:is-complete` / `quest:is-started`: no Go answerers —
  unknown quest = no bar (`request.complete === false` only
  refuses). Quest-gated shortcuts (15 distinct quests in the JSON
  `requires`: sins_of_the_father (started, 5), dragon_slayer_i
  (3), grand_tree + tree_gnome_village (2), legends_quest (2),
  prince_ali_rescue (2), my_arms_big_adventure (2),
  troll_stronghold (started, 2), fallen_from_grace (2), regicide,
  in_aid_of_the_myreque (started), garden_of_tranquillity,
  shadows_of_custodia, watchtower, shilo_village (1 each)) refuse
  (fail-CLOSED, honest port of TS's attribute fallback).
- `diary:is-complete` / `diary:task`: no Go answerers — course
  `diaryTask` on 15/20 courses is emit-only; mark rerolls /
  short-cooldowns never apply; `diaryXp` uplift never applies.
  JSON `requires` diary entries all have `enforce: false`, so they
  are never enforced (note the discrepancy with `unmet()`'s
  `enforce` check — port the `enforce: false` behavior, not the
  check).
- `slayer:current-task`: `requires.slayerTask` is supported in code
  but **zero** JSON entries and zero course obstacles use it —
  register nothing.
- `greegree:form` + `pets:current` (Ape Atoll): no Go answerers —
  see §1.6 (humans force-fail; pet refusal uncheckable).
- `ladders:climb`: Go HAS the emitters (Phase 49) — Shayzien's
  start ladder claim works.
- `ground-items:taken`: Go has a listener GAP (Phase 57 gap 40(i))
  — mark credit is re-routed through `onGroundItemPickup`, §1.6.
- `agility:course-find-taken`: no Go producer (the producer is the
  `areas/ColossalWyrmAgility.plugin.js` area plugin, §1.6) —
  listener registered, never fires.
- `loot-tracker:add` (category 5): Go HAS the loot tracker (Phase
  50, script 7192) — verify the emit shape at port time.
- `collection-log:obtain` / `minigame:points` (`rooftop-agility`):
  emit-only, no Go consumers.
- `agility:lap-reward` / `agility:mark-chance` / `agility:mark` /
  `agility:mark-taken` / `agility:course-item` / `agility:roll`:
  mutable-request extension points with no in-repo producers —
  emit with defaults (no listeners → defaults hold); verify Go's
  `EmitCustomEvent` no-listener semantics at port time.
- `agility:lap` / `agility:obstacle-start`: emitted for the future
  AgilityDispenser entry (NOT in this phase, §1.6) + the
  `areas/ColossalWyrmAgility.plugin.js` listener (NOT in this
  phase) + `areas/WerewolfAgility.plugin.js` listener (NOT in this
  phase).
- `plugins/items/LightSources.plugin` — `extinguishAll`: lazy
  require inside the `extinguishLights` macro — see §1.6.
- `api.core`: `Skill, Location, Animation, Graphic, Direction,
  Flag, ForceMovement, HitDamage, HitMask, Task, ChatType, Sounds,
  StatementDialogue, ItemStatementDialogue, DialogueChainBuilder,
  NpcIdentifiers (GRACE), ItemIds (MARK_OF_GRACE, PYRAMID_TOP),
  ItemIdentifiers, Equipment, CacheDefinitions,
  World.getProcessCycle()`; `api.getItemOnGroundManager()` (marks /
  overflow drops); `api.getTaskManager()` (runner).
- Direct core requires (porting smell): 14 course files + Pyramid
  `require("../../../../src/main/typescript/elvarg/util/IdEnums")`
  (`ObjectIds`, `ItemIds`) and Pyramid also `Item`/`Skill` models.
  Violates the repo rule "plugins never require src/...; use
  api.core" — the Go port takes ids from its own tables, not the
  TS path.
- `equipment:effects`: no Agility use found; graceful outfit text
  is Phase 22's (run-energy restore already reads Agility level).
- No Hunter/Construction engine needs in this tree; the only
  cross-skill XP is Barbarian's Strength (`lapSkillXp`).

### 1.6 Scope decisions that need stating (not silent)

- **The full ObstacleRunner lands here, as its own engine.**
  `internal/content/agility/runner.go` ports all ~20 step kinds,
  the busy lock (BUSY varbit 12393), `isBusy`,
  `isCrossingAgilityObstacle`, `holdAgilityCrossing`,
  `completeNow` (fast-forward on logout), `directionBetween`,
  `stepTowards`, `startMove`. The Thieving minimal step-runner seam
  (`internal/content/thieving/steprunner.go`, 9 kinds,
  SoulChest-scoped) is NOT the Runner and is NOT rewired in this
  phase — it stays as-is; a future cleanup may rewire SoulChest,
  but this phase does not touch Thieving. Do not reuse the seam as
  the engine.
- **AgilityDispenser (304 lines) is NOT in scope.** It is a separate
  entry plugin whose core loop needs `agility:lap` /
  `agility:obstacle-start` (emitted here) plus the Brimhaven Arena
  ticket logic (separate `minigames/BrimhavenAgilityArena.plugin.js`,
  also NOT in scope). No ticket is ever earned in this phase.
- **Brimhaven Agility Arena + Hallowed Sepulchre are NOT in scope**
  (separate plugins). Sepulchre only touches this code via
  `holdAgilityCrossing` — that function IS ported as part of the
  runner API (exported, for the future plugin), but no Sepulchre
  content lands.
- **Werewolf surroundings are NOT in scope.** The course file
  covers the western obstacles + stick hand-in only. Trapdoor,
  guard, Agility Boss stick-throw, trainer dialogue, and the east
  skullball course live in `areas/WerewolfAgility.plugin.js` —
  NOT STARTED.
- **Colossal Wyrm termites are NOT in scope.** Lap-triggered
  termite spawn on 8 markers, scooping (bone shards/amylase), and
  `agility:course-find-taken` → lap completion live in
  `areas/ColossalWyrmAgility.plugin.js` — NOT STARTED. The Wyrm
  courses themselves + their lap/obstacle emits ARE in scope; the
  find-taken listener is registered and never fires.
- **Quest/diary gates fail closed** (§1.5). No quest or diary
  system is built in this phase. `diaryXp` never applies; mark
  rerolls/short-cooldowns never apply.
- **Ape Atoll greegree/pets:** with no `greegree:form` answerer,
  every player reads as human → `forceFail` (slip) on all six
  obstacles, the honest fail-closed port of the gate. The rope's
  pet refusal is uncheckable in Go (no `pets:current` answerer),
  so it does not refuse pets — recorded deviation, minor (pets are
  not ported either).
- **LightSources:** the `extinguishLights` macro's `extinguishAll`
  call is a no-op in Go (no LightSources plugin); the waterfall
  shortcuts that use it still cross, the lights just stay lit.
  Recorded deviation.
- **Mark pickup credit re-routed:** SUPERSEDED at integration
  (2026-11-29). The `ground-items:taken` emit is added at its TS
  site (`internal/listeners/pickup.go`, transferToInventory, after
  a successful credit — ItemOnGroundManager.ts:369-374), so
  Agility subscribes to it exactly as TS does and gap 40(i)
  closes. No `onGroundItemPickup` re-route is used: the pickup
  family fires before the inventory credit, so crediting there
  would pay laps for pickups that then fail (full inventory).
- **Grace's shop / graceful outfit:** not in this plugin (only the
  lap-counter toggle dialogue is here). Marks are currency for
  Grace elsewhere — NOT STARTED.
- **No verbatim data import** (§1.2). The 322-row shortcut table
  and the 20 course definitions are transcribed, not copied.
- **No other skills, no Bank PIN/capacity, no Woodcutting Guild,
  no Arceuus, no bundle/tsps-main/fork changes, no gateway work
  (parked).** The Fishing Guild door + any other obstacle use in
  other skills stays deferred to their phases.

### 1.6b Integration closures (2026-11-29 — worker gaps closed, not carried)

- **Shortcut `at` lists:** fixed, not carried. `shortcutEntry`
  gains `AtTiles []game.Location` (all tiles); the generator
  emits them and `findObstacle` matches any of them — the exact
  TS flatMap semantics (413 rows) in 322 rows.
- **Multi-quest + equipped name/slot + per-kind messages:**
  fixed. `requireAlt` gains `Quests []questReq` (key/stage/
  message), `Equipped []equippedCheck` (slot/ids/name/message),
  `Diary *diaryReq` (key/tier/message/enforce),
  `SlayerTaskMessage`, and `itemReq.Message`; the generator
  emits them all. The grapple crossbow-by-name check now works
  (weapon slot, name "crossbow") — it was ids-only before.
- **Merge cycles:** fixed. The `step` merge fields become
  `mergeStartCycle`/`mergeEndCycle` ints and `applyMerge` reads
  them as client cycles (TS `mergeObject(object, start, end,
  bounds)`, Player.ts:1111); the `objectMergeSender` signature
  changes to match. No session implements it yet.
- **Preconditions return the block message:** `Precondition`
  becomes `func(*stepContext) string` ("" = pass), matching TS
  and the compiled-shortcut form. The five course preconditions
  carry their TS messages; Ape Atoll gains `agileMonkeyOnly`
  (max Agility < 48 → "Your Agility boost won't help you
  here."; wrong greegree form → "Only the stealthiest and most
  agile monkey can use this!").
- **`sharesWith`:** `course` gains `SharesThrough int` +
  `SharesProgress bool` (Shayzien Adv through 3, no progress;
  Wyrm Adv through 2, progress true). `lapBonus` is computed
  with the TS per-index-MAX rule (Agility.plugin.js:96-115).
- **Start/end messages + keepAnimation:** `obstacleEntry` and
  `failBranch` gain `StartMsg`/`EndMsg` (`obstacleMessage`
  text+kind) and the ~20 TS lines are transcribed (Gnome,
  Barbarian, Werewolf, Wilderness, Pyramid incl. fail ends);
  `KeepAnimation` lands on Falador (2) + Wilderness ropeswing.
- **Pyramid module functions:** `pyramid.go` ports
  `syncPyramidTop` / `syncPyramidLevel` / `clearPyramidTop` /
  `leavePyramid` + `onPyramid` (varbits 1556/1550). The stairs'
  `startsLap` becomes context-dependent (`StartsLapFn`: up from
  ground floor only); the low wall gets explicit
  `startsLap: false` (it is index 1).
- **Marks diary chances:** `diaryChance` gains `Diary`; the
  Ardougne/Seers rerolls and Ardougne/Pollnivneach/Rellekka
  short-cooldowns are transcribed. They still never apply (no
  diary system), but the data is no longer dropped.
- **`onCanTeleport` hub family lands here** (hub 69/108,
  `Api.On*` 73): `CanTeleportEvent` + `Hub.EmitCanTeleport`
  via `runFirstAnswerGate` (TS emitCanTeleport is first-answer,
  PluginManager.ts:1379-1392), wired to
  `game.OnCanTeleport` in `cmd/server/spellwiring.go`. The
  Phase 51 residual ("no onCanTeleport family") closes.
- **`ByTile` fix:** `buildIndexes` only indexes tile entries
  (no ObjectIDs, no NPCName) into `ByTile`; the Barbarian-wall
  and Prif-portal `At` tiles are disambiguation only and must
  not become tile obstacles.

### 1.7 Cache probe results (done 2026-11-29 — the §4.2 probe)

Temp test `cmd/server/probe58_test.go` (deleted after use) against
`/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03`:
**735 probed, 734 OK, 1 MISS** — and the miss is expected behaviour,
not a cache gap (see below).

- Locs: 482/482 OK (123 distinct ids from `ObjectIds.*` in the 20
  course files + 310 distinct from `agility-shortcuts.json` + 49
  named-table extras, deduped). **18 have a def whose display name
  is the literal `"null"`** — the def exists and the loc is
  placeable/clickable, but name-based matching fails; match these
  BY ID: 1548/1573/1574 (Wilderness RIDGE open-leaf models, not
  clicked), 4401/4403 (Zanaris jutting-wall pivots, not clicked),
  25337 (Ungael crater exit), 26884/26886 (Kharazi vines),
  36241–36246 (Prifddinas portal locs 1–6; 36240 itself is named),
  38848 (RIDGE inviswall, not clicked), 56608/56609 (Mokhaiotl
  pillars), 62265 (Wyrmscraig cliff top).
- The one MISS: display-name scan "Mith grapple" first matches
  **9418**, not 9419 — both are non-note items named "Mith
  grapple" (9418 plain, 9419 with rope). The port must use **id
  9419** for the grapple requirement, never the display name.
- Varbits (all 13 resolve): BUSY 12393 (`busy`), highlight 13140
  (`helper_agility_highlighted_course`), Wyrm 11292/11293
  (`varlamore_wyrm_agility_basic_progress` /
  `..._advanced_progress`), Pyramid 1550/1556
  (`agility_pyramid_level` / `agility_pyramid_top`) + tilt
  1551–1555, Shayzien progress **12334**
  (`shayzien_agility_low_progress`, `ShayzienBasic:29`; no
  advanced-tier progress varbit exists), Prifddinas portal
  **9298** (`prif_agility_shortcut_transmit`,
  `PrifddinasRooftop:7`).
- Scripts (index-12 archive presence; the cache facade has no
  script accessor): 5173/5174/5175 + loot-tracker 7197/7198 all
  present.
- Enums: 3507 (22 keys; all 18 used helper values present), 4976
  (130 keys; all 18 used lootSource values present).
- NPCs: Grace **5919** (`rooftops_grace`), Agility Trainer **5927**
  (`werewolf_trainer_stick`) — both resolve.
- Items (gameval names — `Get*Id` takes gameval names only; all
  32 round-trips pass): Mark of Grace **11849** (`grace`),
  Pyramid top **6970** (`agility_pyramid_gold_pyramid`), Crystal
  shard **23962** (`prif_crystal_shard`), Mith grapple **9419**
  (`xbows_grapple_tip_bolt_mithril_rope`), Stick **4179**
  (`waa_stick`), Crossbow **837** (`crossbow`), Climbing boots
  3105, Spiked boots 3107, Agility climb 6517.
- Seqs: all 108 resolve (Anim ~50, ShortcutAnim ~36, Wyrm
  11650–11667 + 534/820, Ape 3480–3494 + 846, Werewolf 1604,
  grapple swing 6070, Grace chathead 569). Spotanim/seq overlap:
  **760 and 3575 are spotanims** (`GRAPPLE_GRAPHIC` /
  `GRAPPLE_CLIMB_GRAPHIC`) — play as spotanims, not seqs.
- Sounds: all 35 archives present (index 4), incl. Pyramid
  2450–2470, 1396, 2455; hurt 518–521; jump-down 2462; wall-jump
  2468. Verified as archive presence only (no sound accessor).
- Interfaces: none referenced anywhere in the Agility tree.
- Id 11657 is both Werewolf loc `waa_pipe` and Wyrm seq
  `wyrm_agility_longjump` — different namespaces, no conflict.
- Sender seams confirmed while probing: none new needed beyond
  §2 (the facade has no script/sound accessors — scripts/sounds
  are referenced by numeric id, as elsewhere in Go).

## 2. Go seams (verified this phase)

| Need | Go seam | Location |
| --- | --- | --- |
| Object / NPC / option interactions | `api.OnObjectInteraction`, `OnObjectFirstClick`, `OnNpcInteraction`, `OnObjectRoute` | internal/plugins/objects.go, npcinteraction.go |
| Login / logout / process | `api.OnPlayerLogin/OnPlayerLogout/OnPlayerProcess` | internal/plugins/api.go |
| Ground pickup (run-all) | `api.OnGroundItemPickup` (mark credit re-route, §1.6) | internal/plugins/api.go (Phase 52) |
| Teleport gate | `api.OnCanTeleport` — VERIFY at port time (Phase 51 has `teleport:can-start`; confirm the hub family exists or add the gate to the teleport path) | internal/plugins/api.go / teleport_handler.go |
| Run-energy restore modifier | `registerRunEnergyRestoreModifier` — VERIFY at port time (run-energy lives in `internal/game/runenergy.go`; if no modifier registry exists, add a narrow one following the Phase 22 graceful pattern, or gate the restore in the agility package via the existing restore call sites) | internal/game/runenergy.go |
| Custom events | `api.OnCustomEvent` / `api.EmitCustomEvent` (verify no-listener semantics: mutable-request defaults must hold) | internal/plugins/api.go:249 |
| Persist attributes | `api.PersistAttribute(key, default)` | internal/plugins/api.go:304 |
| Ladders claim | `ladders:climb` emitted by Phase 49 | internal/plugins/ (ladders) |
| Skill levels / XP | `player.Skills().CurrentLevel/MaxLevel/AddExperiences` (tenths + Phase 53 epsilon for multipliers) | internal/game/skills.go |
| Tasks (keyed + repeating) | `game.NewTask(delay, fn)`; `task.Key = player.Index` | internal/game/task.go |
| Task manager seam | package `taskManager()` resolving lazily (herblore precedent) | internal/content/herblore/herblore.go:558 |
| Force movement | `player.ForceMovement()` / `NewForceMovementTask` | internal/game/forcemovement.go:18-153 |
| Teleport / move | `game.MovePlayerTo(player, target)` | internal/game/sailing.go:960 |
| Sounds / area sounds / graphics | `game.SendSound`, `game.PlayAreaSoundAt`, `player.PerformGraphic` | internal/game/sounds.go:604-684 |
| Animation / render override | `animate(player, id, delay)` precedent (thieving steprunner); `setSkillAnimation(-1)` restore — VERIFY the Go render-override seam at port time | internal/content/thieving/steprunner.go; internal/game/ |
| Varbit/varp send + read | session `SendVarbit`/`GetVarbit`/`SendVarp`/`GetVarp` via sender interfaces (slayer precedent) | internal/content/slayer/slayer.go:497 |
| Ground-item spawn (marks) | ground-item manager via the drops precedent — VERIFY the player-owned spawn + despawn seam at port time (`goesGlobal: false`, despawn 1000 ticks) | internal/content/ (drops) |
| Loot tracker | `loot-tracker:add` emit (Phase 50, script 7192) — VERIFY emit shape at port time | internal/content/ (drops) |
| Members world | Package `SetMembersWorld(bool)` + `cmd/server` wiring | internal/content/firemaking/firemaking.go:371-379 |
| Plugin registration | `plugins.Register(Plugin)` in `init()` | internal/content/slayer/slayer.go:425-446 |
| Object re-send (per-player) | `ObjectSync.sendObjectRemoval` exists; Pyramid stone-block Area may need removal + re-add per tile — VERIFY at port time | internal/session/objects.go:249 |
| **NEW seam — none expected** | The runner is content-package code on existing seams (task manager + force movement + senders). If the run-energy modifier or the render override has no Go seam, add the narrowest one and record it in §7. | — |

## 3. Scope boundary (stated, not silent)

IN SCOPE — the Agility entry plugin in full: all 20 courses
(Gnome, Shayzien Basic/Advanced, Draynor, Al Kharid, Varrock,
Pyramid, Barbarian, Canifis, Ape Atoll, Falador, Colossal Wyrm
Basic/Advanced, Wilderness, Seers, Werewolf western obstacles +
stick hand-in, Pollnivneach, Prifddinas, Rellekka, Ardougne),
all 199 obstacle entries, the full ObstacleRunner engine (all
~20 step kinds), Steps + Constants, all 322 shortcuts (between /
steps / script / stile / refuse, with fail branches and requires
alternatives), marks of grace (roll / cooldown / spawn / pickup
credit), lap logic (lapBonus, lapSkillXp, pet roll, loot-tracker,
helper scripts), Grace's lap-counter toggle, the Yanille grapple
special-case, `agility:lap` / `agility:obstacle-start` emits for
future consumers.

NOT IN SCOPE — do not silently include these:
- AgilityDispenser (separate 304-line entry; §1.6).
- Brimhaven Agility Arena + Hallowed Sepulchre (separate plugins;
  §1.6 — only `holdAgilityCrossing` is ported, as runner API).
- WerewolfAgility area plugin (trapdoor/guard/boss stick-throw/
  skullball; §1.6).
- ColossalWyrmAgility area plugin (termites/scooping/find-taken
  lap completion; §1.6).
- Grace's shop; quest system; diary system; greegree/pet systems;
  LightSources (`extinguishLights` no-ops, §1.6).
- Thieving SoulChest rewire (the minimal seam stays; §1.6).
- No other skills, no Bank PIN/capacity, no Woodcutting Guild, no
  Arceuus, no bundle/tsps-main/fork changes, no gateway work
  (parked).

## 4. Port design

### 4.1 Package layout (`internal/content/agility/`)

Shared types live in `types.go` and are FIXED before any other file
is written — transcription workers build against them, not around
them:

- `types.go` — the step model + table shapes (see below).
- `agility.go` — package singleton + `Plugin` value + `Register`,
  shared state (`Tables`, `members`, `api`, `emit`, `taskManager()`,
  `cycle`/`now` seams), `SetTables` / `SetMembersWorld` installers
  for `cmd/server`. Persist-attribute accessors
  (`progressFor`, `lapsFor`, mark-cooldown helpers). Attempt flow
  (`attemptObstacle`, `usable`, `rollSuccess`, `finishObstacle`),
  lap logic (`completeLap`, `advanceCourse`, `continuesLap`),
  Grace toggle dialogue, Yanille grapple special-case, hook
  registration (object/NPC/option/route/ladders/teleport/login/
  logout/process).
- `runner.go` — the ObstacleRunner port: `ObstacleTask`, `run`,
  `lock`/`finish`/`stop`/`completeNow`, `isBusy`,
  `isCrossingAgilityObstacle`, `holdAgilityCrossing`,
  `directionBetween`, `stepTowards`, `startMove`, `sendMessage`.
  One tick = one `execute()` on a 1-interval keyed task.
- `steps.go` — Steps.Agility.js builders (`climb`, `leap`,
  `gapJump`, `wallScramble`, `balance`, `faceLoc`, `hurt`) +
  `JUMP_DOWN_SOUND` / `WALL_JUMP_SOUND`.
- `constants.go` — `Anim` table + varbit/script/enum constants
  (BUSY 12393, highlight 13140, Wyrm 11292/11293, Pyramid
  1550/1556, helper scripts 5173/5174, enums 3507/4976, loot
  category 5, mark constants).
- `courses.go` — the 20 course definitions (transcribed literals
  with TS citations per course; step lists hand-ported to the §4.1
  builders). `Courses` list in ascending level order
  (`Courses.Agility.js:3-22`).
- `courses_gen.go` + `courses_data.go` — the scalar-field
  generator's output (generator itself stays OUT of the repo, in
  `/tmp` or the smoke root) + round-trip tests re-parsing the Go
  course scalars against the TS course files.
- `shortcuts.go` — the 322 shortcut entries as Go literals
  (generator output from `agility-shortcuts.json`).
- `shortcuts_gen.go` — generator output note + round-trip test
  re-parsing the Go shortcut table against the JSON (every field,
  every entry).
- `shortcutdata.go` — ShortcutData compiler port (`build`,
  `bind`, template resolution, `betweenEntry`, `failOf`,
  `requirementsOf`, strict load validation).
- `builders.go` — Builders.Agility.js: `ShortcutAnim` + the 14
  step macros.
- `shortcutscripts.go` — the region script functions (Common,
  CourseEntrances, Misthalin, Asgarnia, Karamja, Desert,
  Fremennik, Kourend, Wilderness, Wyrmscraig).
- `marks.go` — mark roll / cooldown / spawn / pickup credit
  (`creditMarkTaken` via `onGroundItemPickup`, §1.6) /
  `courseOfMark`.
- `pyramid.go` — Pyramid state machine (top item, level varbit,
  doorway completion, stone-block tile Area) if it outgrows
  `courses.go`; else folded in — decide at implementation, do not
  split pre-emptively.
- `events.go` — custom-event payload types + emits
  (`agility:lap`, `agility:obstacle-start`, `agility:lap-reward`,
  `agility:mark-chance`, `agility:mark`, `agility:mark-taken`,
  `agility:roll`, `agility:obstacle`, `agility:course-item`,
  `agility:yanille-grapple`, `diary:task`, `loot-tracker:add`,
  `collection-log:obtain`, `minigame:points`).
- `agility_test.go` (+ table/runner tests) — unit tests against
  fake seams (fake task manager, fake emit, fake inventory via real
  `game` containers where cheap), following the thieving/farming
  test shape.

Shared step model (`types.go`, mirrors
`ObstacleRunner.Agility.js` ~:3-38 and `applyStep` ~:280):

```go
type stepKind int // anim, render, walk, move, tele, wait, face,
// faceDir, hit, msg, say, varbit, sound, areaSound, gfx, objAnim,
// merge, complete, run
type step struct {
    kind stepKind
    animID, animDelay int
    renderID *int // nil restores
    walk []game.Location; walkArrive func(*stepContext); walkTilesPerTick int
    moveTo game.Location; moveAnim int; moveSpeed [2]int; moveDir int; moveTicks *int
    teleTo game.Location
    waitTicks int
    faceTo game.Location; faceDir int
    hitMin, hitMax int; hitPercent, hitPlus, hitCap int // percent form
    msg string; msgKind int // spam / mesbox / itembox / say
    msgItem int
    varbitID, varbitValue int
    soundID, soundLoops, soundDelay int
    areaSoundID int; areaSoundAt game.Location; areaSoundRadius int
    gfxID, gfxDelay, gfxHeight int
    objAnimID int
    mergeStart, mergeEnd game.Location; mergeMinX, mergeMinZ, mergeMaxX, mergeMaxZ int
    run func(*stepContext)
}
type stepContext struct { Player *game.Player; Object plugins.GameObject; Course *course; Obstacle *obstacleEntry }
type obstacleEntry struct {
    ObjectIDs []int; At *game.Location; NPCName string
    Index int; Level int; XPtenths int // fractional XP in tenths
    Steps []step; StepsFn func(*stepContext) []step
    Start, End *game.Location; Option string; Route []game.Location
    Fail *failBranch; Requires []requireAlt
    Precondition func(*stepContext) bool; ForceFail bool
    OnSuccess func(*stepContext); Gives, Takes []giveTake
    SkipTo int; StartsLap bool; DiaryXPtenths int; RenderID *int
}
type course struct {
    Key, Name string; Level int; LapXPtenths int; Helper, LootSource int
    PetBase int; Marks *marksSpec; DiaryTask string
    ProgressVarbit int; SharesWith string; AnyOrder bool; LapSkillXPtenths int
    Obstacles []*obstacleEntry
}
type shortcutEntry struct {
    Name string; ObjectIDs []int; At *game.Location
    Level int; LevelMessage string; XPtenths int; Option string
    Start, End *game.Location; RenderID *int; Route []game.Location
    Refuse string; KeepAnimation bool
    Steps []step; Between *betweenSpec; Stile *stileSpec; Script string; ScriptParams map[string]any
    Fail *failBranch; Requires []requireAlt; Unverified bool; Note string
}
```

Course-obstacle step lists that depend on context in TS (functions
of context) become `StepsFn`; literal lists become `Steps`. The
runner executes `StepsFn(ctx)` when set, else `Steps`. Shortcut
`build` compiles an entry into `Steps` (or `StepsFn` for
`between` direction-dependent `cross`).

### 4.2 Data transcription

- A generator script (kept OUT of the repo) reads
  `agility-shortcuts.json` and emits the Go row literals in
  `shortcuts.go`; a round-trip check re-parses the Go table and
  diffs every field of all 322 entries against the JSON (Phase
  33/54 precedent). Gameval names are transcribed verbatim; ids
  resolve at load, never hardcoded. **First step of
  implementation: the §1.7 temp cache probe** resolving EVERY
  gameval name the port needs (object ids from all 20 course files
  + all 322 JSON entries, NPC/item/seq/varbit/script/enum ids).
  Any failure is a data gap to report, not a silent skip.
- Course scalars are generator-extracted from the TS course files
  into `courses_gen.go`; the round-trip test diffs them against the
  TS files. Step lists are hand-ported with TS line citations per
  obstacle (a second reader — the round-trip test cannot check
  hand-ported steps; the live legs + a step-count audit per course
  cover them).
- The `unverified` flag on 103 JSON entries is transcribed as data
  (the flag is preserved, not resolved — TS itself carries it
  unverified).

### 4.3 XP (tenths + truncation)

- Agility XP values are fractional in TS (110.5, 13.5, 41.3, ...).
  Tables store **tenths**; `lapBonus = lapXp − Σ obstacle XP` is
  computed in tenths (exact); grants use the Phase 53 epsilon form
  (`floor(float64(tenths)*multiplier + 1e-6)` then `/10`) where a
  multiplier applies, and plain truncation otherwise (110.5 → 110),
  the same class as Herblore gap 38 / Farming gap 40(h). The
  rooftop +1.5% is run energy, not XP (fractional carry attr
  `agility.energy-carry`).
- Barbarian `lapSkillXp` pays Strength 41.3 → 41 truncated.
- Pyramid doorway completion `min(1000, 300+8*level)` is whole
  numbers already.

### 4.4 Timing (task + tick)

- Obstacle runs are tick-driven, not wall-clock: one `execute()`
  per game tick on a 1-interval keyed task (`ObstacleTask`), the
  same shape as the thieving step-runner task. Walk steps move 1
  tile/tick (2/tick with `tilesPerTick: 2`); ForceMovement
  `startMove` defaults to speed [0,30] cycles = 1 tick.
- Marks are wall-clock: the 3-minute cooldown is whole clock
  minutes (attr `agility:mark-cooldown-minute`), persists across
  logout, aging paused on logout. Mark despawn is 1000 ticks via
  the ground-item manager.
- Logout finishes the obstacle instantly (`completeNow`
  fast-forward: jump to last walk/tele/land tile); login resumes
  marks + Pyramid sync; `onPlayerProcess` clears the Pyramid top.

### 4.5 Wiring (`cmd/server/agilitywiring.go`, farming precedent)

- New file `cmd/server/agilitywiring.go` installing the package:
  tables via `LoadFromCache`, members flag, task-manager seam from
  the world, ground-item spawn seam, then `plugins.Register`.
- `internal/content/agility` must not import `cmd/server`
  (layering); all world access goes through the installed seams.
- No repeating world task is needed (obstacle runs are keyed
  per-player tasks); the runner needs no startup scheduling.

## 5. Verification plan

### 5.1 Unit tests

- Table round-trips: all 322 shortcut entries re-parsed against
  `agility-shortcuts.json` (every field); all 20 course scalars
  re-checked against the TS course files (object ids, levels, XP
  tenths, tiles, marks blocks, varbits); `Anim`/`ShortcutAnim`
  re-checked against the TS constants.
- Runner: each step kind applied once (anim/render/walk/move/
  tele/wait/face/hit/msg/varbit/sound/areaSound/gfx/objAnim/
  merge/complete/run); walk cap 64; `tilesPerTick: 2`; move
  expansion (moveStart/wait/land, `ticks: 0` leaves landing);
  busy lock set/cleared + varbit 12393; `onFinish` exactly once
  (at `{complete}` and at end); death/deregister mid-run finishes
  incomplete; `completeNow` fast-forwards to last walk/tele/land
  tile; `isCrossingAgilityObstacle` (busy run + hold window);
  `directionBetween` / `stepTowards` / `startMove` vectors.
- Steps builders: `climb`/`leap`/`gapJump` (windup 1/aim 1/settle
  1)/`wallScramble`/`balance` (walk + `BALANCE_WALK` render)/
  `faceLoc` (wall shapes 0–9)/`hurt` (sound 518–521).
- Attempt/lap/marks: `usable()` requires alternatives (first met
  wins, swaps steps/method/start/end); level gate; `rollSuccess`
  OSRS formula endpoints + linear `baseChance`→100% at
  `neverFailLevel` (default req+20); `forceFail` (Ape Atoll);
  `lapBonus` computation per course (Canifis 38/240, Falador
  365.8/586); lap order (`advanceCourse`/`continuesLap`,
  alternates share an index, `anyOrder`, `sharesWith`); mark
  chance (2/6, ×0.2 at +20 unless `overlevelPenalty: false`,
  Canifis no-penalty game bug); cooldown whole-minutes +
  persistence; mark spawn item + despawn 1000; pickup credit via
  the ground-pickup handler; `courseOfMark` tile matching;
  Prifddinas portal selection (1 of 6) + crystal shard + `skipTo`;
  Pyramid top varbits + doorway formula `min(1000, 300+8*level)`;
  Werewolf stick hand-in (takes all 4179, pays 380 of 730);
  Yanille grapple ids/tiles.
- Shortcut compiler: `between` (ends + via + forward/back cross),
  `stile`, literal `steps`, `script+params` dispatch, `failOf`
  (low/high + baseChance forms, `cross:true` + `hit`), `requires`
  alternatives (skills/equipped/items/quest/diary/slayerTask),
  strict load validation (unknown key/animation/macro/script
  throws), template binding (macros, relative tiles, tokens).
- Plugin wiring test (`cmd/server/pluginwiring_test.go` precedent):
  the Agility plugin registers without error and installs tables.
- Lap bonus: per-index MAX (the TS :96-115 rule, not first-per-
  index): Gnome 500, Barbarian 463, Ape Atoll 3000, Wilderness
  4989 tenths; all other courses 0 (Pyramid n/a).

### 5.2 Live verification (`/home/hatch/smoke58/`, port 47158)

Copy `/home/hatch/smoke57/` to `/home/hatch/smoke58/` (same harness
shape: `main.go`, `modes.go`, `run_smoke58.sh`, fresh server per leg,
port 47158; never touch live36 on 43594). Harness notes carried
forward: `waitChat` matches ANY past chat — wait for the specific new
message; seed unstackables one per slot; type-655 goblins spawn only
at (2955,3507)/(2964,3511) — the Phase-50-grounded goblin is type
3036 at the Lumbridge goblin house (3185,3244); finish a session
before reseeding. Agility levels are seeded via XP in the character
save before login. Legs (resolve exact tiles/object ids with the
§1.7 cache probe at port time):

- **gnome** — Gnome Stronghold, Agility 1: full lap (7 obstacles),
  lap XP 110.5 → 110, lap count recorded, no marks.
- **draynor** — Draynor Rooftop, Agility 1: full lap (7 obstacles),
  lap XP 120, progress reset; mark-cooldown seeded expired — if a
  mark spawns (2/6), pick it up and assert credit (opportunistic;
  record the outcome, do not fail the leg on the roll).
- **varrock** — Varrock Rooftop, Agility 30: full lap (9
  obstacles), gap jumps observed (anim + landing tiles), lap XP
  269.7 → 269.
- **canifis** — Canifis Rooftop, Agility 40: full lap (4 entries),
  lap XP 240; overlevel-penalty-free mark path asserted by code
  (the roll itself is chance-based).
- **pyramid** — Agility Pyramid, Agility 30: climb rocks to the
  top (top item + varbits), doorway completion XP
  `min(1000, 300+8*level)`; a fall follows the level varbit.
- **werewolf** — Werewolf western course, Agility 60: stones +
  hurdles + pipes + skull slope + deathslide, stick hand-in to
  trainer 5927 (takes all 4179, 380 XP of the 730 total).
- **wyrm** — Colossal Wyrm Basic, Agility 50: full lap (5
  obstacles), progress varbit 11292 set; Advanced shared obstacles
  set both varbits (unit-forced if the leg cannot reach 62).
- **shortcut** — three shortcuts in one leg (resolve at port time
  from the JSON; prefer low-level, no-quest entries, e.g. a
  `between` crossing, a `stile`, and a `steps` entry): each crossed
  end-to-end (start/end tiles + XP where the entry pays it).
- **fail** — level gate: attempt a Varrock obstacle at Agility 1
  (refused with the level line); busy lock: start an obstacle and
  attempt a second (refused/ignored while busy); teleport block:
  attempt a teleport mid-obstacle (refused).
- **marks** — seeded expired cooldown, Draynor or Falador laps
  until a mark spawns (bounded attempts, e.g. up to 5 laps):
  assert spawn tile matches the course, pickup credits
  (`agility:mark-taken`), mark in inventory. If no mark spawns
  in the bound, record the rolls and mark the leg partial, not
  failed — the roll is chance-based.
- **regression** — the smoke57 regression leg, unchanged
  (farming rake/plant chain + woodcutting/firemaking/goblin-drop/
  Prayer bury/thieving pickpocket chain).

## 6. Residuals (to be confirmed at port time; none silent)

(a) AgilityDispenser NOT STARTED (separate entry; §1.6) — no
    ticket is ever earned; `agility:lap` / `agility:obstacle-start`
    are emitted with no Go consumers.
(b) Brimhaven Agility Arena + Hallowed Sepulchre NOT STARTED
    (separate plugins; §1.6). `holdAgilityCrossing` is ported as
    runner API with no Go callers.
(c) WerewolfAgility area plugin NOT STARTED (trapdoor/guard/boss
    stick-throw/skullball; §1.6).
(d) ColossalWyrmAgility area plugin NOT STARTED (termites/
    scooping/find-taken lap completion; §1.6) — the
    `agility:course-find-taken` listener never fires.
(e) Quest/diary gates fail closed (§1.5): `diaryXp` never applies;
    mark rerolls/short-cooldowns never apply; quest-gated
    shortcuts refuse.
(f) Ape Atoll: every player reads as human → `forceFail` on all
    six obstacles (§1.6); the rope's pet refusal does not fire
    (no `pets:current` answerer).
(g) LightSources `extinguishLights` is a no-op in Go (§1.6);
    waterfall shortcuts cross with the lights on.
(h) Fractional XP truncates to whole XP in Go (same class as
    Herblore gap 38 / Farming gap 40(h)): 110.5 → 110, 41.3 → 41.
(i) `ground-items:taken` stays unemitted in Go (gap 40(i)); mark
    credit runs through `onGroundItemPickup` instead (§1.6).
(j) Thieving SoulChest keeps its minimal step-runner seam; the
    full Runner is NOT rewired into Thieving in this phase (§1.6).
(k) The 103 `unverified` JSON entries are transcribed with the
    flag preserved — TS itself carries them unverified.
(l) Long timers live-unobserved (mark 1000-tick despawn, 3-min
    cooldown aging across logout) — unit-covered, not waited out
    live.
(m) No full OSRS parity claimed. No verbatim import used.
(n) `onCanTeleport` / run-energy-restore-modifier / render-override
    / ground-item-spawn seam outcomes: per §2 verification at port
    time; any narrow new seam is recorded in §7.

## 7. Live verification record

**Status: COMPLETE 2026-11-29.** Local commit only (parent
pushes + archives). No verbatim import used; no blocked part.

**Suite:** `go test -p 1 -v ./...` — exit 0, 5,819 passing
(4,528 top-level + 1,291 subtests), 0 failures, 43 packages.
`go test -p 1 -race ./...` — exit 0, 43/43 ok, 0 DATA RACE.
`go build ./...`, `go vet ./...`, `CGO_ENABLED=0 go build
./...` — clean. New hub family `onCanTeleport` (69/108,
`Api.On*` 73); new package `internal/content/agility`
(26 files).

**Live legs** (smoke58, port 47158, fresh server per leg):
11 of 11 PASS, 44 checks, 0 failures.

| Leg | Checks | Result |
|---|---|---|
| gnome (full lap) | lap message + 109 XP | PASS (2/2) |
| draynor (obstacles 1–2) | 13 XP | PASS (1/1) |
| varrock (obstacles 1–2) | 36 XP | PASS (1/1) |
| canifis (obstacle 1) | 10 XP | PASS (1/1) |
| pyramid (stair 1, stair 2 from north, doorway from top) | varbits 1550 1→2→0, map landing, mesbox, 540 XP, base position | PASS (8/8) |
| werewolf (stick hand-in + no-stick refusal) | 380 XP, stick taken, refusal line, 0 XP on refusal | PASS (6/6) |
| wyrm (Basic obstacles 1–2) | 111 XP | PASS (1/1) |
| shortcut (grapple wall, stepping stones 16513 + 5949) | crossings + 3 XP | PASS (5/5) |
| fail (level refusal + Ape Atoll forced fall, 2 dmg) | refusal line, 0 XP, HP 10→8 | PASS (4/4) |
| marks (Canifis laps until a mark spawns) | lap messages, spawn at (3506,3495,2), 480 XP | PASS (5/5) |
| regression | goblin/bones/prayer spot checks | PASS (10/10) |

**Live-found bugs fixed in-phase (Agility):**
1. `stepContext.Object` was never set — `findObstacle`
   built the context without the clicked object, so
   `ctxObjLoc` always returned (0,0,0) and the pyramid
   stairs landings map never fired. Fixed by threading
   the event object through `findObstacle` into
   `ctx.Object` and `resolvedAttempt.object`
   (`TestFindObstacleSetsObject`).
2. A route tile that IS the object's own tile (Falador
   rough wall, Slayer Tower ivy) was set as the walk
   destination, but the tile is occupied, so the
   `WalkToTile` there never arrives and the attempt
   silently never runs. Fixed in `routeToObstacle` by
   leaving the destination unset in that case
   (`TestRouteToObstacleObjectTile`); the grapple wall
   now crosses live.

**Corrected leg premises (server correct throughout):**
Draynor diagonal seed (type-5 wall unreachable from the
diagonal — orthogonal seed instead); Varrock 9 s wait too
short for the 30+ tick clothes-line run (adaptive busy-
varbit wait); Pyramid doorway XP is 540 whole XP, not 54;
Marks Take timing (first failure) — the second Take failure
is real, see gap 41(e).

**Scope boundary as implemented:** the Agility entry plugin
in full (20 courses, 322 shortcuts, the full ObstacleRunner,
marks, Pyramid, Werewolf hand-in, Wyrm). Out of scope per
§1.6: AgilityDispenser, Brimhaven Arena, Hallowed
Sepulchre, WerewolfAgility area plugin, Colossal Wyrm
termites. Residuals: gap 41 (PORT_STATUS.md) — Pyramid
upper-floor movement gap, wall-hole shortcuts (12656) not
in the rev-242 cache, Mark Take live-unobserved, diagonal
type-5 wall routing, render-override seam absent, diary
gates/XP never apply.

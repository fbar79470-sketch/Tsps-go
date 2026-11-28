# Phase 53 — Firemaking

## 0. Baseline and goal

- Baseline: HEAD `835e5bd` (Phase 52 Prayer). Verified suite at baseline:
  **5,468 tests, 37 packages** (re-verify at start; any drift is the worker's
  first finding). Hub: **65 of 108 families firable**, 69 `Api.On*` methods.
  Content row **30 of 577**.
- Goal: port the Firemaking entry plugin — `Firemaking.plugin.js` +
  `firemaking/Logs.Firemaking.js` (1,206 lines) — behind the Go hook registry:
  lighting logs (inventory + ground), fire lifetimes, tinderbox / bow /
  firelighter / mining-helmet use, Forester campfire tending, Pyromancer
  outfit XP, and the `firemaking:log-xp` / `firemaking:xp-multiplier`
  answerers. Unit tests + live verification under `/home/hatch/smoke53/`.
  Content row **31 of 577** when it lands.
- No verbatim data import is needed. All tables are transcribed into Go
  source with line citations (Phase 33 precedent); ids resolve at load
  through the rev-242 cache gamevals (`GetObjId` / `GetLocId`), never
  hardcoded. If any gameval fails to resolve, that is a data gap to report,
  not a silent skip.

## 1. Upstream survey (grounded)

### 1.1 File map

| File | Lines | Role |
| --- | --- | --- |
| `server/plugins/skills/Firemaking.plugin.js` | 10 | Entry plugin; re-exports `firemaking/Logs.Firemaking.js`. |
| `server/plugins/skills/firemaking/Logs.Firemaking.js` | 1,196 | The whole skill. |
| `server/plugins/skills/firemaking/BarbarianPyres.plugin.js` | 266 | **Separate entry plugin — NOT in scope (§3).** |
| `server/plugins/minigames/Wintertodt.plugin.js` + `wintertodt/` (18 files) | — | Separate minigame — **NOT in scope (§3).** It consumes `firemaking:xp-multiplier`, which this phase answers. |

`Logs.Firemaking.js` imports only `../SkillActions`
(`pauseForLevelUp`, `actionInterval`) — both already exist in Go
(`internal/game/skillactions.go`: `PauseForLevelUp`, `ActionInterval`).
Everything else it uses is gamevals (`ItemIds`, `ObjectIds`), the plugin
API, and engine managers — no other TS module.

### 1.2 Constants (`Logs.Firemaking.js:11-60`)

- `FIRE_OBJECT_TYPE = 10`, `FIRE_OBJECT_FACE = 0` (:12-13).
- Lighting cadence (:23-31): `LIGHT_ATTEMPT_INTERVAL_TICKS = 4`,
  `FIRST_LIGHT_ROLL_TICKS = 3`, `FIRE_CATCH_DELAY_TICKS = 1`,
  `TEND_INTERVAL_TICKS = 9`. First roll 3 ticks after the click; a hit
  lights 1 tick later; attempts repeat every 4 ticks.
- `MAX_ACTION_DISTANCE = 25` (:31); ground logs are Take (op3) / Light
  (op4): `LIGHT_GROUND_OPTION = 4` (:33).
- Lifetimes (:35-41): `FIRE_MIN_LIFETIME_TICKS = 100`,
  `FIRE_MAX_LIFETIME_TICKS = 198` (60–119 s, log-independent, Mod Ash),
  `CAMPFIRE_MAX_LIFETIME_TICKS = 300`, `CAMPFIRE_MIN_SPACING_TILES = 5`.
- Pyromancer: `PYROMANCER_SET_BONUS = 0.005` (:43), set text 20 in
  enum 3047 (:44-45).
- Check tiers (:47-60): 58 "The embers glow softly." / 118 "The flames
  flicker gently." / 178 "The fire burns steadily." / 238 "The fire burns
  brightly." / ∞ "The roaring fire crackles invitingly."
- `CAMPFIRE_BURN_GRAPHIC = 2582` (forestry_campfire_burning_spotanim,
  :22). Fire/campfire loc ids resolve at load: `FIRE_OBJECT_ID =
  ObjectIds.FIRE_23`, `CAMPFIRE_OBJECT_ID = ObjectIds.FORESTERS_CAMPFIRE`
  (:1094-1095); coloured pairs FIRE_24→CAMPFIRE_2, FIRE_25→CAMPFIRE_3,
  FIRE_26→CAMPFIRE_4, FIRE_16→CAMPFIRE_5, FIRE_17→CAMPFIRE_6 (:1155-1160).

### 1.3 Tables (transcribe at port time; worker reads the load block :1060-1173)

- `LIGHTABLE_LOGS` (:14) + `LIGHTABLE_LOGS_BY_ID` (:15) — **17 rows**:
  kindling 48 XP, logs 40, achey 40, oak 60 (15), willow 90 (30),
  teak 105 (35), jatoba 120 (40), arctic pine 125 (42), maple 135 (45),
  mahogany 157.5 (50), yew 202.5 (60), blisterwood 96 (62), camphor 180
  (66), magic 303.8 (75), ironwood 220.5 (80), redwood 350 (90),
  rosewood 268 (92). Each row also carries `campfireDurationTicks` and
  `campfireBurnTicks` (read them off the load block, do not guess).
  **XP convention — corrected 2026-11-28 (coordinator verification
  against `AddExperienceWithMultipliers`, `internal/game/skills.go:488-530`):
  the `xp` parameter is WHOLE XP** — `gained = floor(xp*rate*10)/10`.
  The TS table stores whole XP (logs = 40 XP, magic = 303.8 XP), so the
  Go table stores `XPTenths` (logs 400, magic 3038) and the grant
  converts with truncation (`wholeXP = tenths/10`, Prayer `bury.go:137`
  precedent): logs pay 40, magic pays 303 (Go truncates the fraction;
  TS stores tenths). Passing tenths raw would pay 10x — that was the
  Phase 52 Prayer bug, do not repeat it. The `firemaking:log-xp`
  answerer likewise answers whole XP (the Woodcutting infernal-axe
  consumer halves `request.XP` as whole XP, `infernalaxe.go:200`).
- `COLOURED_LOGS` (:16) — red/green/blue/white/purple, 50 XP, level 1,
  **members-only**; light to fire locs 24/25/26/16/17, campfires 2–6.
- `FIRELIGHTERS` (:17) — coloured log → firelighter item id.
- `PYROMANCER_OUTFIT` (:18) — hood/garb/robe/boots, each with a `_2`
  variant item id; per-piece bonuses 0.004 / 0.008 / 0.006 / 0.002
  (read exact assignment off the load block); full set +0.005
  (total 2.5%). Multiplier = `1 + pieces + (full set ? 0.005 : 0)`
  (:115-128).
- `TENDING_ANIMATIONS` (:21, filled :1097-1108) — 17 item→seq entries
  (10561–10573, 13666–13669).
- `NON_FIREMAKING_BOWS` (:91-96) — twisted bow, cursed goblin bow, dark
  bow, crystal bow, ogre bow, rain bow, starter bow, signed oak bow.
  `isFiremakingBow` (:97-108): name ends with "bow", not "crossbow",
  not in the exclusion set.

### 1.4 Mechanics (function map, `Logs.Firemaking.js`)

- Success roll (:133-137): succeeds when `rand(0..255) < 65 +
  (level-1)*448/98` — 65/256 at level 1 rising linearly to 513/256 at
  99, **capped at 256/256 from level 43**. Bow lighting adds 20 levels,
  capped at 99 (`lightingLevel`, :354-357).
- `startFiremakingAttempt` (:358-450): INVENTORY mode drops the log
  underfoot first (registerLocation semantics — a player drop: seen by
  player, goes global, `drop.go:184` precedent), GROUND mode uses the
  ground stack in place; then a `FiremakingTask` (1-tick global task,
  `createFiremakingTask` :714-730) runs `processFiremakingTick` (:613-713)
  and `rollLightingSuccess` (:609-612) until the fire catches or the
  session is cancelled. The task emits `firemaking:light-roll` (:696)
  and `firemaking:can-light` (:275) — custom events with no Go
  producers; emit with the defaults (see §4.3).
- `spawnFire` (:322-336) + `processFires` (:337-353): fire object
  (type 10, face 0), random lifetime 100–198 ticks
  (`rollFireLifetimeTicks` :139-141), `onFireBurntOut` deregisters it
  and `dropAshes` (:166-184) leaves ashes on the tile.
- Tile rules (:240-298): `blocksFireTile` — any object on the tile
  blocks, **except** shape-22 objects whose definition is NOT a clipped
  decoration (`IsClippedDecoration`); `hasObjectAtLocation` loads map
  files first, then reads map objects; `isFireTileBlocked` = runtime
  objects (`ObjectManager.objectsAt`) OR static map objects; `canLightFireAt`
  refuses only on a blocked tile (plus the `firemaking:can-light` gate).
  **The 5-tile campfire spacing is NOT checked at light time** — it is
  enforced by `findNearbyCampfire` (:217-239) when *converting* a fire to a
  campfire. Blocked → "You can't light a fire here." (the
  `onFiremakingBlocked` custom event has no Go handler; the default
  message is sent directly).
- `stepAwayFromFire` (:299-321): after lighting, the player steps one
  tile away — west, east, north, south in that order, first walkable.
- Campfires: `startTendFire` (:455-497) converts a fire to a campfire
  (`convertFireToCampfire` :532-542), then `tendFire` (:573-608) adds
  one log every 9 ticks (`tendInterval` :451-454, via `actionInterval`),
  playing the per-log tending animation and the global burn graphic
  (2582, :601); `extendCampfireTicks` (:147-149) caps at 300.
  `checkCampfire` (:925-936, via `handleCheckCampfire`) sends the tier
  message for the remaining ticks (:151-158).
- Log selection: `findBestBurnableLog` (:937-963, highest-level log in
  inventory, optional preferred id), `selectTendingLog` (:964-985,
  preferred log else best burnable, via the CreationMenu when several
  are available — CreationMenu already exists in Go, Fletching
  precedent `fletching/shared.go:1581-1600`).
- XP: `grantFiremakingLogXp` (:160-165) applies the Pyromancer
  multiplier; `answerLogXp` (:1010-1016) answers `firemaking:log-xp`
  (the infernal axe's auto-burn — **this closes the Phase 33 loop**:
  Woodcutting's infernal axe already emits it); `answerXpMultiplier`
  (:1018-1022) answers `firemaking:xp-multiplier` (Wintertodt's
  consumer — the minigame itself is out of scope, the answerer lands).
  `addPyromancerSetText` (:115-122) answers `equipment:effects`
  (Graceful precedent).
- `requiresTinderbox` (:86-96): always true for real players; the
  `startBotInventoryFiremaking` export (:992-1009) is a **bot API — NOT
  ported** (no bot system in Go; `IsBot` players never light).
- `canPlayerBurnLog` (:78-85): level gate only ("You need a Firemaking
  level of X to burn these logs." / bow variant with +20).

### 1.5 Hook registrations (`Logs.Firemaking.js:1174-1192`)

- `onCustomEvent("firemaking:log-xp")`, `("firemaking:xp-multiplier")`,
  `("equipment:effects")`; `onPlayerDisconnect`; `onCustomEvent
  ("player:interaction-cleared")`, `("level-up:popup-opened")`.
- `onItemOnItem(handler, {noted: false})` — tinderbox / bow /
  firelighter / mining helmet vs logs.
- `onItemOnGroundItem(handler, {noted: false})` — tinderbox on a
  ground log. **This is the one family Go does not fire yet (§2).**
- `onGroundItemClick(logIds, 4, handler)` — Light (op4) on a ground log.
- `onItemOnObject(logName, "Fire" | "Forester's Campfire", handler,
  {noted: false})` — one registration per lightable log name.
- `onObjectInteraction("Forester's Campfire", {Tend-to, Check})`.

Handlers: `handleItemOnItem` :731-828, `handleItemOnGroundItem`
:829-874, `handleGroundItemLight` :875-908, `handleItemOnObject`
:909-924, `handleCheckCampfire` :925-936, `handleTendToCampfire`
:986-991, `handleInteractionCleared` :1023-1035, event adapters
:1036-1058, `handlePlayerDisconnect` + `handlePlayerLevelUp` (read off
the file at port time).

## 2. Go seam survey (verified this session)

### 2.1 Exists — reuse as-is

- `Api.OnItemOnItem(handler, *ItemUseFilter)` (`plugins/itemonitem.go:81`)
  — handlers run for every item-on-item use until one claims; the
  Firemaking handler must check the pair itself and **not claim
  unrelated pairs**. Fletching precedent: `fletching/recipes.go:19`.
  `ItemUseFilter{Noted *bool}` (`plugins/objects.go:177`); TS
  `{noted: false}` → `&ItemUseFilter{Noted: BoolPtr(false)}`.
- `Api.OnGroundItemClick(itemIDs, clickType, handler)` — Phase 52
  (`plugins/grounditem.go:120`); clickType 4 via
  `routeSecondGroundItemOption` (`listeners/grounditem.go:171-195`).
- `Api.OnItemOnObject` / `OnItemOnObjectNamed`
  (`plugins/objects.go:248-310`); `Api.OnObjectInteractionNamed`
  (`plugins/objects.go:486`).
- `Api.OnPlayerDisconnect` (`plugins/skills.go:345`); `Api.OnCustomEvent`
  (`plugins/hooks.go:1080`) + `Api.EmitCustomEvent`
  (`plugins/api.go:249`).
- `skillactions.PauseForLevelUp` + `ActionInterval`
  (`game/skillactions.go:17,64`) — the TS `pauseForLevelUp` /
  `actionInterval` surface. Register the level-up pause handler even
  though no `SkillLevelUp` emitter exists yet (Prayer precedent).
- CreationMenu: `game.NewCreationMenu` + the session's
  `CreationMenuSender` (Fletching `shared.go:1581-1600`).
- `player.ItemName(id)` — name-based bow detection (Woodcutting
  `woodcutting.go:1424` precedent).
- `TaskManager.Schedule` + `game.NewTask(delay, func(cycle int64)
  (done bool))` (`game/task.go:42-110`); the 1-tick repeating-task
  shape is the doors auto-close precedent
  (`doors/doors.go:514-525`: `NewTask(ticks, ...)`, `task.Name`,
  `task.Key`, `tasks.Schedule(task)`). `Api.GetTaskManager()`
  (`plugins/skills.go:383`) resolves the manager lazily at call time
  — never capture it at Load (Phase 32/48/50 lesson).
- Object runtime: `ObjectManagerAPI.Register/Deregister/ReplaceInPlace`
  via the `registryObjectManager` adapter (`cmd/server/objectwiring.go`).
  `ObjectDefinition.IsClippedDecoration()` exists
  (`definition/object.go:167`).
- Ground items: `GroundItemManager.Register/Deregister`
  (`game/grounditems.go:442,464`); the player-drop constructor shape is
  `game.NewItemOnGround(game.GroundItemSeenByPlayer, username, loc,
  itemID, amount, meta, true, -1, false, nil)` (`listeners/drop.go:184`).
- `game.SendSoundEffect(player, id, loop, delay, volume)` + constant
  `SoundFireSuccessful` (2596, `game/sounds.go:216`).
- `SkillFiremaking = 11` (`game/skills.go:50`); `AddExperiences(skill,
  tenths)`; `StopSkillable()` (`game/skills.go:1300`).
- `MovementQueue.WalkToGroundItem(pos, action, cycle)`, `Size()`,
  `Reset()`, `CanWalkTo()` (`game/movement.go:1223-1333`).
- `Player.SetPositionToFace`, `ForceMovement()`, `PrivateArea()`,
  `IsRegistered()`, `Hitpoints()`.
- Members world: `MembersWorld` bool on config (`cmd/server/pluginwiring.go:71`)
  + the per-package `SetMembersWorld(bool)` pattern (Prayer
  `prayer.go:201-205`; installed in `pluginwiring.go` before hub Load).
  Firemaking is F2P (`Members: false`) but coloured logs and bow
  lighting are members-only branches — the package needs the flag.
- `firemaking:log-xp` emit site already exists (Woodcutting infernal
  axe); `equipment:effects` emit site exists (Graceful).
- `player:interaction-cleared` / `level-up:popup-opened` emitters do
  NOT exist yet — register the handlers anyway (same as Prayer).

### 2.2 Missing — Worker E builds these (§5)

1. **`onItemOnGroundItem` family (new hub family, 66/108).**
   `internal/listeners/useitem.go:150-173` drops the INVENTORY_USE_ON
   ground kind (kind 2) with `ReasonUseItem`; the decode
   (`DecodeInventoryUseOn`, kinds 0–4, `protocol/inventoryuseon.go`)
   already handles it. TS contract
   (`UseItemPacketListener.itemOnGroundItem`, upstream
   `server/src/game/packet/listener/item/UseItemPacketListener.ts:94-113`):
   verify the inventory contains the item, resolve the inventory item
   by slot then by find, `canUse` degenerates to allow, emit
   immediately — **no walk; the handler walks**. Worker E adds:
   `Api.OnItemOnGroundItem`, the hub emit, the listener route, and the
   `cmd/server` adapter. `OnItemOnGroundItemNamed` is NOT needed
   (Firemaking matches by id in the handler).
2. **Ground-item lookup seam.** No `GetGroundItem` accessor exists.
   Worker E adds a lookup on the ground-item manager (owner + item id +
   tile), used by GROUND-mode start and completion. Note: Go ground
   items carry no private-area scoping (`NewItemOnGround` doc) — a
   ground log in an instance is a documented gap (§7), not a silent
   deviation.
3. **Ground-item register seam.** `SetRegisterGroundItem` in the
   firemaking package + `cmd/server` install, mirroring the existing
   `SetDeregisterGroundItem` pattern (Prayer `prayer.go:148-153`). Used
   by the inventory-mode log drop and by `dropAshes`.
4. **Global tile graphic seam.** `session.SendGlobalGraphic` exists
   (`session/session.go:139`) but takes an explicit viewer list, and
   `game` cannot import `session`. Mirror the `PlayAreaSound` shape
   exactly (`game/sounds.go:724-841`: `networkPlayers()` +
   area/view checks + a small sender interface asserted on the session):
   a game-layer `SendGlobalGraphic(graphicID, height, delay, loc,
   sourceArea)` for the tend graphic (2582). The player-only
   `SendGraphic` is NOT a substitute — TS sends it to everyone who can
   see the tile.
5. **Object-manager additions for the tile rules.** `MapObjectsAt(loc)`
   — a region-syncing tile lookup (the static-map half of
   `isFireTileBlocked`; `ObjectsAt` alone does not sync the region);
   `Definition(id, player)` — def lookup for `blocksFireTile`; and
   `IsClippedDecoration() bool` on the `plugins.ObjectDefinition`
   interface (`plugins/objects.go:76` — the concrete
   `*definition.ObjectDefinition` already has it). For
   `MapObjects.exists(object)` (tendFire's still-standing check):
   verify `objects.Get(id, loc)` + identity comparison serves it; if
   not, add `ExistsObject` to the interface.
6. **Step-away walk.** No `WalkStep`/`AddStep` exists on
   `MovementQueue`. Verify at port time that `CanWalkTo(next, source)`
   + a 1-step `RequestWalk` (or `AddCheckpoint`) reproduces the TS
   order west, east, north, south, first walkable
   (`Logs.Firemaking.js:299-321`).

## 3. Scope boundary

**IN:** `Firemaking.plugin.js` + `Logs.Firemaking.js` in full —
inventory lighting, ground lighting, ground-item tinderbox use, coloured
logs + firelighters, mining-helmet lighting, bow lighting, campfire
tending + check, fire lifetimes + ashes, Pyromancer outfit XP,
`firemaking:log-xp` + `firemaking:xp-multiplier` answerers,
`equipment:effects` pyromancer text, the `firemaking:can-light` /
`firemaking:logs-per-action` / `firemaking:light-roll` emits (defaults;
no Go producers exist), the `onFiremakingBlocked` default message.

**OUT (follow-ups, do not silently include):**

- **BarbarianPyres** — separate entry plugin (266 lines, members). Own
  module.exports, own per-tile state, own `PYRE_LOGS` table (14 rows)
  whose Firemaking XP **differs** from lighting XP (camphor 245 vs 180,
  ironwood 320 vs 220.5, rosewood 420 vs 268; jatoba/blisterwood
  absent). Own port, survey §10 already planned it.
- **Wintertodt** — separate minigame (`plugins/minigames/`, 18 files).
  Only its `firemaking:xp-multiplier` consumer is answered here.
- `startBotInventoryFiremaking` — bot-only API; no bot system in Go.
- No quests, no other skills, no Bank PIN/capacity, no Woodcutting
  Guild, no Arceuus, no bundle/tsps-main/fork changes, no gateway work.

## 4. Port design

### 4.1 Package

`internal/content/firemaking/` — `firemaking.go` (Load, plugin entry,
tables, seams), `lighting.go` (attempt task, roll, spawn, burnout,
ashes, step-away), `campfire.go` (tend, check, convert, extend),
`handlers.go` (the five hook handlers + disconnect / interaction-cleared
/ level-up handlers), `firemaking_test.go`. Mirrors the Prayer package
shape (`internal/content/prayer/`): a `shared` struct holding the
resolved ids/tables, package-level `Set*` seam installers, `Load(api
*plugins.Api)` returning nothing (errors are logged, never fatal —
Prayer precedent).

### 4.2 Id resolution (load time, via cache gamevals — never hardcoded)

- Items: tinderbox, the 17 lightable logs, the 5 coloured logs, the 5
  firelighters, the 8 Pyromancer piece ids (4 pieces × 2 variants),
  ashes, mining helmet (lit + unlit — read the exact gamevals off
  `Logs.Firemaking.js:1060-1173`).
- Locs: `FIRE_23`, `FORESTERS_CAMPFIRE`, `FIRE_24/25/26/16/17`,
  `FORESTERS_CAMPFIRE_2..6`.
- Animation: the light-fire animation id (`LIGHT_FIRE_ANIMATION`,
  resolved in the load block); tending animation seqs from
  `TENDING_ANIMATIONS`.

### 4.3 Events with no Go producers — emit with defaults, do not invent

- `firemaking:can-light` — no Go producer; the attempt proceeds
  (TS default when the event is unanswered).
- `firemaking:logs-per-action` — no Go producer; one log per action.
- `firemaking:light-roll` — no Go producer; the roll stands as computed.
- `onFiremakingBlocked` — no Go handler; send "You can't light a fire
  here." directly.
- `onCanUseItem` — table-only; `canUse` degenerates to allow (TS
  `UseItemPacketListener` contract).

### 4.4 State

Per-player active sessions keyed by player (INVENTORY / GROUND / TEND),
a 1-tick global `TaskManager` task per active attempt (doors precedent),
and a plugin-level `activeFires` map keyed by `GameObject` instance
(TS :63) holding owner + remaining ticks + fire/campfire kind. All
session state is cancelled on disconnect, on interaction-cleared, and on
level-up popup (TS handlers :1023+). The task is the single source of
truth for the lighting cadence — no per-tick polling elsewhere.

### 4.5 Wiring (`cmd/server`)

`installFiremakingTables()` (same shape as `installPrayerTables`):
`SetMembersWorld`, `SetRegisterGroundItem`, `SetDeregisterGroundItem`
(the deregister seam already exists in the ground-item wiring — verify
it is the shared one, not prayer's private copy), the
`onItemOnGroundItem` listener adapter from Worker E, and the plugin
registration in the load order next to Prayer. `Members: false`.

## 5. Worker split

- **Worker E (engine)** — §2.2 items 1–6. Unit tests for each seam
  (the ground-kind route, the lookup, the graphic broadcast shape, the
  object-manager additions). No content logic. Lands first; Worker C
  builds on its interfaces. If a seam cannot be built as specified,
  Worker E reports the nearest working shape — it does not silently
  narrow the content.
- **Worker C (content)** — §4 package + tables + handlers + unit tests.
  Reads `Logs.Firemaking.js` in full (esp. :731-1035 handlers,
  :1060-1173 load block) and ports function by function. Records every
  deviation in the file header + PORT_STATUS gap 36.
- **Coordinator (this session)** — integrates E + C, runs the full
  verification (§6), live-verifies under smoke53, updates PORT_STATUS +
  MEMORY.md (via parent), LOCAL commit only.

## 6. Verification plan

### 6.1 Unit + suite

- `go vet ./...`, `gofmt -l`, `CGO_ENABLED=0 go build ./...`.
- Full suite serialized: `go test ./... -p 1` (known flake
  `TestEngineTicksAtRate`: re-run the package once before reporting).
  Any DATA RACE is a real finding. Race run on the touched packages.
- Unit coverage: the 17-row log table (ids resolve, XP tenths, levels),
  the success-chance curve (65/256 @1, 256/256 @43, 513/256 @99
  pre-cap), bow +20 cap, campfire tick math (create/extend, 300 cap),
  check-tier messages, pyromancer multiplier (pieces + set), the
  tile-block rules (shape-22 clipped-decoration exception), the
  coloured-log/firelighter mapping, the ground-item handler's
  no-claim-on-unrelated-pairs behaviour.

### 6.2 Live (smoke53, `/home/hatch/smoke53/`, own root + ports — do NOT touch live36 on 43594)

Copy the smoke52 harness (`/home/hatch/smoke52/`: `main.go`,
`modes.go`, `protocol/`, `run_smoke52.sh`) to smoke53 and adapt.
Harness traps (Phases 51/52): gorilla `readErr` is sticky — a failed
read poisons the connection, reconnect; send `ClientHandshake` after
LOGIN; per-mode `npc-spawns.json` in the temp root; eager NPC spawning
takes ~2 min after boot. Server port: the next free 471xx port (verify
no clash with live36 43594 or other smoke servers at run time).

Legs (each: setup → action → assert on the wire + server state):

1. **Inventory light** — tinderbox + logs: log leaves inventory, stack
   appears underfoot, first roll at +3 ticks, fire spawns on success,
   Firemaking XP lands (tenths), player steps away one tile, fire burns
   out in 100–198 ticks → ashes on the tile.
2. **Ground light, two ways** — drop logs, then (a) tinderbox on the
   ground log (walk-to, `onItemOnGroundItem`); (b) Light op4 click
   (`onGroundItemClick`, clickType 4). Both reach the same attempt.
3. **Failures** — below-level log (level message), no tinderbox in
   inventory, tile blocked (light next to a solid object), campfire
   within 5 tiles ("You can't light a fire here.").
4. **Bow lighting** — bow + logs: requirement is log level + 20
   (capped 99); a non-firemaking bow (e.g. dark bow) refuses.
5. **Coloured logs** — firelighter + logs → coloured logs (members
   world); light → coloured fire loc; convert to the matching campfire.
6. **Mining helmet** — tinderbox on an unlit mining helmet at 65
   Firemaking → lit helmet (verify the exact messages/ids off the file).
7. **Campfire tend + check** — tend a fire with logs: converts to a
   Forester's Campfire, one log per 9 ticks, XP per log, burn graphic
   2582 visible, Check returns the right tier message for the
   remaining ticks, lifetime caps at 300.
8. **Pyromancer** — outfit pieces worn: XP multiplier matches the
   piece + set math (2.5% full set).
9. **Infernal axe loop** — Woodcutting with an infernal axe equipped
   burns a log via `firemaking:log-xp` (closes the Phase 33 loop).
10. **Regression** — Woodcutting still chops, Cooking still cooks,
    Prayer still buries (no interference from the new handlers; the
    item-on-item handler claims nothing it should not).

F2P refusal branches (coloured logs, bow lighting on a F2P world) are
unit-covered; if the harness cannot run a F2P world overlay, record
that as a gap-36 residual rather than claiming live coverage.

## 7. Residuals to record (PORT_STATUS gap 36)

- Ground logs carry no private-area scoping in Go — a ground log in an
  instance behaves as world-scoped (§2.2.2).
- `firemaking:can-light` / `firemaking:logs-per-action` /
  `firemaking:light-roll` have no Go producers; defaults apply (§4.3).
- `player:interaction-cleared` / `level-up:popup-opened` emitters do
  not exist; handlers registered anyway (Prayer precedent).
- F2P-world refusal branches unit-covered only, unless the harness
  runs a F2P overlay (§6.2).
- BarbarianPyres + Wintertodt remain NOT STARTED (separate entries, §3).
- `startBotInventoryFiremaking` not ported (no bot system in Go).
- Whatever the live legs cannot observe (list honestly; no silent
  shrinkage).

## 8. Commit

LOCAL commit only: `Phase 53: Firemaking (<tests> tests)`. Do NOT push,
do NOT upload to Drive — the parent verifies, pushes, and archives.

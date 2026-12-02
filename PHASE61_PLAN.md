# Phase 61: Hunter — plan

**Status: IN PROGRESS** — plan written; implementation in slices (§1.7).

## 1. Grounding

### 1.1 The entry plugin and its units

Upstream: `server/plugins/skills/Hunter.plugin.js` (**127 lines**, members:
true) + 24 unit files under `server/plugins/skills/hunter/` (**4,324 lines**
by `wc -l`). SKILLS_SURVEY.md says 9,927 — the survey counts the borrowed
Farming tree (5,446 lines) and `SkillActions.js`; Farming is already ported
(Phase 57) and SkillActions is engine (Phase 20), so the Hunter-only port
is the 4,324 lines below plus the 7 data JSONs (§1.2). The entry's
`register` (`Hunter.plugin.js:27-127`) is attach-only: lifecycle,
persistAttribute, custom events, and the hook table; all behaviour lives
in the units.

| Unit | Lines | What it is |
|---|---|---|
| `Hunter.plugin.js` (entry) | 127 | `members: true`; hook table only (§1.3) |
| `Context.Hunter.js` | 305 | Shared `H` state + every helper (level, exchange, chance, begin/processActions, hide/reveal, choose, drop, xp, outfit bonus, quest/ownsClue fallbacks) |
| `Data.Hunter.js` | 142 | `build(core)` — traps, creatures, catchLines, butterflies, implings, falconry, birdhouses, aerialFish; fails load on a stale cache id |
| `Runtime.Hunter.js` | 88 | `start` (per-tick `HunterTask`), `tick` (process* fan-out), `cleanup`, `catchNpc`, `npcRoute`, `objectUse`/`itemUse`/`inspect`/`attack`/`npcUse`/`pitBuild`/`dismantle` dispatch, `release` |
| `Traps.Hunter.js` | 558 | Trap families: bird snare, box trap, deadfall, net trap, magic box; lay/check/dismantle/reset/investigate/build, bait, lure-interval, rewards event |
| `Pitfalls.Hunter.js` | 449 | Pitfall traps: build, tease, jump (spiked pit), chinchompa/kyatt pitfalls |
| `Catching.Hunter.js` | 381 | Falconry (hire/catch), butterflies + moths, implings (catch/loot), released-butterfly boost (`onItemOnPlayer`), equipment gate (falcon) |
| `Birdhouses.Hunter.js` | 362 | 9 birdhouse tiers: craft, build, seed, 50-min wall-clock growth, empty/reset, nest/ring/egg/clue rewards; `agent:advance-time` hook |
| `DriftNets.Hunter.js` | 342 | Drift-net fishing: anchors, chase, passive capture, harvest, Annette storage use, exit; fossil/clue rewards |
| `Rumours.Hunter.js` | 259 | Hunter's Guild rumours: 6 hunters, eligibility, consecutive settings, loot sacks, quetzal whistles, guild armour |
| `Context` (above) | 305 | — |
| `Herbiboar.Hunter.js` | 166 | Herbiboar: 5 starts, cache trail graph, fossil/numulite inspections, tunnel flush, herb harvest (Herblore-gated), Herbi pet |
| `Broavs.Hunter.js` | 152 | Broav pit trapping (While Guthix Sleeps), wild capture, train, release/pick-up |
| `Crabs.Hunter.js` | 146 | Crab traps (built with Construction), bait, auto-rebait, empty, meat/paste cutting |
| `Aerial.Hunter.js` | 141 | Aerial fishing: cormorant hire, feeding, Molch pearls, golden tench, spirit flakes, Rada's blessing, fish cutting, clue bottles |
| `Annette.Hunter.js` | 133 | Annette: drift-net storage (2,000), nets interface, dialogue |
| `MagicBoxes.Hunter.js` | 125 | Imp-in-a-box: Bank form (widget 478), imp banks 2 items/stacks, Tele Block / Wilderness-30 / banned-item refusals |
| `Tracking.Hunter.js` | 118 | Tracking: 5 pursuit species, noose wand, ring of pursuit (10 persisted charges), trail varbits |
| `Dungeon.Hunter.js` | 105 | Chambers of Xeric bats (7) + Neypotzli moss-lizard rope trap |
| `Ceto.Hunter.js` | 98 | Ceto: pay (numulite), tunnel enter/pay, dialogue |
| `Rabbits.Hunter.js` | 67 | Rabbit snares + ferret flush |
| `Overworld.Hunter.js` | 66 | Overworld impling spawns / catch routing |
| `ImplingTracker.Hunter.js` | 65 | Impling catch totals (persisted), check-totals on butterfly nets |
| `Matthias.Hunter.js` | 43 | Matthias: falcon hire dialogue/condition |
| `LuckyLoot.Hunter.js` | 13 | Lucky-impling loot roll (table in `lucky-loot.json`) |

Farming borrow (survey §4 trap): `Herbiboar.Hunter.js:129` requires
`farming/Guild.Farming.js` for exactly one function,
`Guild.splitForOpenSack(player, rewards)` — splitting herb rewards
between the herb sack and the inventory. The Go farming package already
has it (`internal/content/farming/guild.go:658-661`, method on the
unexported `shared`). Do NOT re-port the Farming tree. At port time,
either add a small exported accessor on the farming package for the
split, or reimplement the (small) split in hunter — whichever the
worker finds smaller; say which in the report. Every other
`hunter/*` require is inside the hunter tree, `Context`, or `Data`.

### 1.2 Data files (transcribe, do not import verbatim)

All seven JSONs live in `server/plugins/skills/data/`. Transcribe into Go
source with line citations + round-trip tests (Phase 33/54/59 precedent —
a generator that emits Go from the JSON is acceptable, as in Phase 54;
keep the generator, cite the SHA-256). No verbatim import is needed; if
any part genuinely needs one, STOP that part and report file + SHA-256.

| File | Bytes | SHA-256 |
|---|---|---|
| `herbiboar-data.json` | 1,383 | `d1cee97cc956c00290807aaee7b27f9f9559a2208c08746d03b3e21aa12423f2` |
| `impling-loot.json` | 6,255 | `73d499572f3c9b75e7a67d256d5cf5fcf33ed2f553c2ee2e0e168ea9bd5b089a` |
| `impling-spawns.json` | 658 | `e8b6c3d2e548cff5fba180676b8173249c0a07eda5ab8e1ffc52a8a5c594b393` |
| `lucky-loot.json` | 52,315 | `43f22634bf5eac112e346586fbdf1a8975d13dc761ea7e62e06c404e44915c76` |
| `rumour-data.json` | 4,627 | `ad55aa7c2cfa986b1544981097ddf6b3ca2ad238e893755768ad788e8520102e` |
| `sack-loot.json` | 4,032 | `0e807dc5c6453a17cb1ae28b20f2f08434e0dc6ab635afabeaf774e30a9b8ef3` |
| `tracking-data.json` | 8,797 | `3ca8c385ac6cccfeb70e043eef6fd52b69cf92fffcdb7b10caf1740d090b6d33` |

`Data.Hunter.js` tables (traps/creatures/butterflies/implings/falconry/
birdhouses/aerialFish) are built from the cache at load and validated
(`Data.Hunter.js:121-141` — a non-integer id fails the load); transcribe
with the cache-id resolution the same way Runecrafting did (cache DB /
gamevals resolved at load, never hardcoded ids).

### 1.3 Hub families

Hunter's entry uses (survey §7 + `Hunter.plugin.js`): CustomEvent,
Dialogue, Interface, SkillActions, Timer, onCanEquip, onGroundItemPickup,
onInterfaceAction, onInterfaceActionButton, onItemAction, onItemOnItem,
onItemOnNpc, onItemOnObject, onNpcDeath, onNpcInteraction,
onObjectInteraction, onPlayerLogin, onSpellOnObject, persistAttribute —
plus, from the register body itself: onServerStartup, onServerShutdown,
onPlayerLogout, onPlayerDisconnect, onPlayerDeath, onAnyNpcInteraction,
onNpcRoute, onItemOnPlayer, onNpcDialogueCondition, onGroundItemClick,
onItemOnPlayer. Of these, all are firable in Go today EXCEPT four:

| Family | Why new (Phase 60 §1.3 bar: no existing seam fires at the right point) | Prepared site |
|---|---|---|
| `onNpcRoute` | `Runtime.npcRoute` sets range 9 (aerial fishing spot 12) and range 8 (falconry prey); without it the player walks adjacent and the ranged catch never starts | `internal/listeners/npc.go:622-644` — the route event already exists with `Range` clamped 1..24 and a "no hub emit exists yet" note; item-on-NPC already fires the same seam table-only |
| `onItemOnPlayer` | `Catching.boost` — use a butterfly jar on another player | `internal/listeners/useitem.go` + `listeners.go:942` — `DecodeItemOnPlayer` exists, click-run override set; item-on-NPC (Phase 54) proves the walkToEntity + arrival-emit shape to copy |
| `onCanEquip` | `Catching.equipment` — block weapon/shield/hands equip while holding a falcon ("Return your falcon to Matthias first.") | `internal/listeners/equip.go:213` — documented GAP at the emitCanEquip site; first-answer gate helper already in `internal/plugins/gates.go` |
| `onCanUnequip` | `Aerial.equipment` — same block while holding a cormorant ("Return your cormorant to Alry first.") | Same as onCanEquip (emitCanUnequip site in equip.go) |

Adding all four: **73/108 firable families, `Api.On*` 77 methods**
(from 69/108, 73). Named overloads do not count separately (Phase 31
recount). Each new family needs: `Api.On*` registration + `Hub.Emit*`
in `internal/plugins` + an emit site in the engine + wiring in
`cmd/server` (follow the Phase 58 `onCanTeleport` pattern). Regression
tests: a hook that raises the NPC route range is honoured live; equip
refused while a falcon is held; butterfly boost fires on item-on-player.

Already firable and used: onAnyNpcInteraction (Catch/Tease/Retrieve),
onNpcInteraction (Matthias, Alry, Herbiboar, Broav, Ceto, guild hunters,
Verity), onObjectInteraction (all trap/birdhouse/drift-net objects),
onItemAction (snares, box traps, nets, jars, ferrets/salamanders,
imp-in-a-box, loot sacks, whistles), onGroundItemClick (trap Lay, op 4),
onItemOnObject / onItemOnItem / onItemOnNpc (Runtime dispatch),
onPlayerLogin/Logout/Disconnect/Death (cleanup), onServerStartup/
Shutdown (Runtime task), onNpcDeath (via `npc-drops:generated` emit —
see §1.5), onSpellOnObject (Herbiboar/Tracking inspect routes through
Runtime.inspect — verify at port time; if the spell path is only the
Arceuus Resurrect-style route, port it as the inspect dispatch does),
onInterfaceActionButton (Annette + MagicBoxes form), onNpcDialogue-
Condition + `npc-dialogue:*` custom events (Ceto/Annette/Matthias),
onGroundItemPickup (ground-items:taken credit for marks-style drops —
verify; the Phase 58 `ground-items:taken` listener event exists),
onCanUseItem (gates `itemUse` dispatch — table-only today, unchanged).

### 1.4 Shared context — the `H` object and the Go shape

`Context.Hunter.js` is the whole skill's standard library; port it as
`internal/content/hunter/context.go` on the package `shared` struct
(model: `internal/content/farming/farming.go` — `shared` singleton,
`SetTables` / `SetMembersWorld` / `SetWorldSeams`, `plugin()`):

- State (`H`): `tick int64`; `players map[*game.Player]bool`;
  `actions map[*game.Player]*hunterAction` (due tick, location, area,
  finish/cancel, reset flag, one mid-action `step`); `reserved
  map[*game.NPC]bool`; `hidden map[*game.NPC]*hiddenState` (due,
  blocked, untargetable, hideAt).
- Helpers: `level` / `requireLevel` (message `You need level N <skill>
  to do this.`); `hasTool` (hammer/imcando, knife/fletching knife —
  inventory OR equipment); `distance` (Chebyshev, z-mismatch =
  Infinity); `footprintDistance` (rotated loc footprint); `nearby`
  (same private area + reach ≤ range); `active` (registered + HP > 0);
  `available` (registered, visible, HP > 0, not dying, not reserved,
  not hidden); `roll` / `rewardItems`; `slotsAfter` + `exchange`
  (preflight incl. freed slots; never partially commit); `catchExchange`
  (preflight, then per-item `storage:gather` — the meat/fur pouch
  answerer lives in this package, §1.5 — remainder to inventory);
  `catchRefusal` (`You don't have enough inventory space. You need N
  more free slot(s).`); `drop` (stackable vs per-unit ground items);
  `xp` (Hunter XP + `hunter:success` emit with chinchompa pet bases
  131395 / 98373 / 82758); `probability` (Wiki 256-roll interpolation);
  `outfit` / `outfitCatchBonus` (guild hunter pieces 0.2/0.8/0.6/0.4%
  + 0.5% full set) + `addOutfitSetText` on the existing
  `equipment:effects` custom event (`game.EquipmentEffectsEventName`,
  enum 3047 text id 47 — follow gracefuloutfit/woodcutting precedent);
  `chance` (level gate + `hunter:catch-chance` answerable request);
  `choose` (OptionDialogue, one-based, re-checks nearby on pick);
  `cancel` / `begin` / `processActions` (cancel on move/area-change/
  combat-target; mid-action step; animation reset unless `reset:
  false`); `hide` / `reveal` / `processHidden` (movement block +
  untargetable + `setVisible(false)` — Go has
  `Combat.SetUntargetable`; find the NPC visibility seam at port time,
  cf. `internal/game/npc.go:30`); `removeObject` (registry deregister
  + private-area detach — `ObjectRegistry.Register` is the runtime
  object seam, `internal/game/objects.go:1024`); `ownsClue` /
  `questComplete` / `questStage` (no quest system in Go: follow the
  fletching `QuestStateRequest` pattern — answerable request, fallback
  to the `quest.<key>.stage` attribute ≥ 2; clue fallback is the
  inventory/bank name check, cf. woodcutting `CanReceiveClueRequest`).
- Runtime tick: a `game.NewTask(1, ...)` per-tick task (farming
  `patches.go:2567` / agility `runner.go:398` pattern), submitted at
  `onServerStartup`, stopped at shutdown; each tick runs
  `processActions`, every unit's `process`, and every 50 ticks the
  birdhouse sync for logged-in non-bot players. Cleanup on logout /
  disconnect / death cancels the action and every unit's state.
- Persisted attributes (entry `persistAttribute`, exact keys — verify
  against the `ATTRIBUTE` constants in each unit): `hunter.birdhouses`
  (`{}`), `hunter.crabs` (`{}`), `hunter.drift-nets` (`{nets:{},
  stored:0, until:0}`), `hunter.rumours` (NO default),
  `hunter.pursuit-charges` (NO default), `hunter.aerial-feed` (NO
  default), `hunter.herbiboars` (NO default), `hunter:falconry-invested`
  (false), `hunter:impling-totals` (`{}`). `hunter.aerial-catches`
  is session-only (`Aerial.Hunter.js:57-60` sets it without a
  `persistAttribute` entry) and must NOT be PersistAttribute-
  registered. Register every persisted one with
  `Api.PersistAttribute` (Phase 54/59 lesson: an unregistered
  attribute is dropped at login).
- Seams (`SetWorldSeams`, farming/agility pattern): TaskManager, cycle,
  players, npcs; object registry add/remove; NPC spawn
  (`Api.SpawnNpc`); varbit/varp send (copy farming's `sendVarbit` /
  `sendVarp` / `getVarbit` helpers); dialogue (OptionDialogue /
  mesbox — copy farming's dialogue helpers).

### 1.5 Custom events — internal, answered, emit-only

- Internal to hunter (answerer + listener both in this package):
  `hunter:success` (Rumours.success — pet rolls: baby chinchompa,
  Herbi, Quetzin; follow the fishing `fishing:success` pet pattern),
  `hunter:impling-caught` (Overworld.caught + ImplingTracker.caught),
  `hunter:rumours-completed` (Rumours.completedCount), `hunter:lucky-loot`
  (LuckyLoot.roll), `hunter:impling-loot` (Catching loot answer),
  `hunter:jar-kept`, `hunter:rewards`, `hunter:lure-interval`,
  `hunter:catch-chance`, `hunter:impling-clue-chance`,
  `hunter:rumour-reward`, `hunter:rumour-completed`, `hunter:sack-rolls`.
  `storage:gather` — Hunter is the answerer for its own meat/fur
  pouches (open pouch with room stores the catch; the answerer is
  `plugins/items/storage/HunterPouches.StorageItems.js`, 203 lines,
  + the Common helpers it needs from `Common.StorageItems.js` —
  Worker B ports it as `pouches.go`, NOT as a re-port of the whole
  storage framework; follow woodcutting's `StorageGatherRequest`
  shape and farming `guild.go:1033`'s listener pattern);
  the emit side is `catchExchange`.
- Answered elsewhere in Go (emit with the established request shape):
  `npc-drops:generated` (npcdrops package emits it; farming listens —
  Catching emits for the loot tracker), `fishing:success` (Aerial
  emits; fishing package owns the event name — verify the payload
  shape matches fishing's listener before emitting), `treasure-trails:
  vessel-chance` / `missed-clue` / `can-receive` (woodcutting's
  `CanReceiveClueRequest` pattern; no trail system — emit-only),
  `collection-log:obtain` (emit-only, farming/agility precedent),
  `npc-dialogue:start` (Annette/Ceto dialogue requests — the dialogue
  system consumes this; follow the existing producer shape),
  `quest:is-complete` (fletching pattern, §1.4), `equipment:effects`
  (§1.4), `agent:advance-time` (Birdhouses.advanceTime rides the same
  test hook farming uses, `farming.go:772`).
- Emit-only (no Go consumer; emit with the TS payload, do not invent
  one): `minigame:chance` (DriftNets fossils), `combat-achievements:
  tier` (Aerial clue bottles), `gravestones:state` /
  `item-retrieval:items` (Rumours pre-checks — no consumer in Go, so
  both answer empty and the rumour path proceeds as TS does with no
  grave/items).

### 1.6 Scope boundary (as implemented — stated, not silent)

Ported in full: the Hunter entry plugin (all 24 units above) — traps
(bird snare, box trap, deadfall, net trap, magic box), pitfalls +
teasing, rabbits + ferret flush, broavs, falconry, butterflies/moths +
boost, implings (12 species, overworld + tracker + lucky loot),
birdhouses (9 tiers), aerial fishing, drift nets + Annette + Ceto,
crab traps, dungeon bats + rope trap, tracking + ring of pursuit,
herbiboar, rumours + loot sacks + quetzal whistles, magic boxes.

NOT STARTED / deferred:
- **Farming tree re-port**: Herbiboar's only Farming touch is
  `splitForOpenSack` (§1.1); the Farming skill itself is Phase 57,
  reused, not re-ported.
- **Fossil Island underwater area**: DriftNets' sea floor is reached
  by rowboats in `plugins/areas/FossilIslandUnderwater.plugin.js`, a
  separate area plugin NOT in this tree; drift-net anchors/chase/
  harvest port as the Hunter units, the underwater entry itself stays
  NOT STARTED (gates fail closed — verify at port time).
- **Quest/diary gates fail closed**: `x_marks_the_spot` (scroll box vs
  clue bottle), While Guthix Sleeps (broavs), Ardougne diary (Ourania
  analogue: none here — diary extra rolls), Rada's blessing (aerial) —
  no quest/diary system in Go; `questComplete` falls back to the stage
  attribute (§1.4).
- **League stand-ins**: `hunter:catch-chance` relic, guardian-extract
  style answers — emit-only, no league system.
- **Treasure Trails / Collection Log / Combat Achievements systems**:
  emit-only (§1.5).
- **Pets as NPC followers**: pet rolls emit through `hunter:success`
  with the TS pet bases; if Go has no pet-follower system, the roll
  records as the success event only — say so in the report.
- **SkillCapes / max-cape tiara-equivalence**: `skillcape:has-perk`
  unanswered in Go (Runecrafting §1.6 precedent).
- **`ponytail:` estimates**: TS marks Wiki-unpublished numbers
  (tatty-fur quality, Herbiboar 1/100 tracking failure, birdhouse
  clue-nest pre-rolls, etc.) — port the estimates as TS's explicit
  estimates with the comment preserved, not OSRS-verified rates.

### 1.7 Work split (coordinator: skeleton first, then slices in parallel)

Worker A (engine seams + core, FIRST — slices B–D depend on its API):
`internal/plugins` + `internal/listeners` + `cmd/server` wiring for the
four families in §1.3; `internal/content/hunter/hunter.go` (shared
struct, `SetTables`/`SetMembersWorld`/`SetWorldSeams`, `plugin()`,
`register()` calling the slice registrars), `context.go`, `data.go` +
`tables.go` + `tables_data.go` (generator for the 7 JSONs + Data tables,
round-trip tests), `runtime.go` (start/tick/cleanup/login/equipment/
dispatch/release). Worker A defines the shared struct COMPLETE with one
state field per slice; the state TYPES are declared as minimal
placeholder empty structs in `hunter.go` — slices EXPAND those
declarations, never redeclare them. The coordinator corrected Worker
A's dispatch after its report (see §7).

Worker B (traps): `traps.go`, `pitfalls.go`, `rabbits.go`, `broavs.go`,
`dungeon.go` + tests. Owns the runtime-object trap lifecycle and the
`storage:gather` pouch answerer.

Worker C (catching): `catching.go` (falconry, butterflies/moths,
implings, boost), `implings.go` (Overworld + ImplingTracker + LuckyLoot),
`magicboxes.go`, `matthias.go`, `tracking.go` + tests.

Worker D (world): `birdhouses.go`, `aerial.go`, `annette.go`, `ceto.go`,
`crabs.go`, `driftnets.go`, `herbiboar.go`, `rumours.go` + tests.

Coordinator integrates: build/vet/gofmt, full suite + race, live legs
(§4), docs (§6), local commit. Workers own ONLY their listed files
(plus the shared `hunter.go` registrar call for their slice, added by
Worker A as a named `registerTraps`/`registerCatching`/… stub that each
worker fills in its own file — Worker A writes the stubs).

## 2. Implementation notes

- Go-native port behind the hook registry; transcribe tables with line
  citations; round-trip tests for every transcribed table (Phase 54/59
  generator precedent). Cache ids resolved at load via
  `cache.CacheDefinitions` (never hardcoded); a failed resolution fails
  the load, as TS does.
- One `shared` singleton; per-slice state structs on it (Worker A
  declares the fields; slice files declare the types). No package-level
  mutable state.
- Timers are ticks (0.6s), except birdhouses (50-min wall-clock growth
  — follow farming's wall-clock growth model, Phase 57) and rumour
  timers (verify at port time).
- NPC drivers: implings wander (Overworld), tracking prey flees,
  falconry prey is stationary-ish; use `Api.SpawnNpc` + the
  hide/reveal helpers; do not invent a driver the engine lacks.
- Dialogue: OptionDialogue / mesbox via the farming dialogue helpers;
  Ceto/Annette/Matthias dialogue conditions ride
  `onNpcDialogueCondition` + `npc-dialogue:*` events as TS does.
- Interfaces: Annette's stored-nets interface + MagicBoxes form
  (widget 478) ride `onInterfaceActionButton` with cache-resolved
  component ids; if a component id cannot be resolved from the cache,
  fail closed and record it in the gap entry.

## 3. Unit tests

- Round-trip tests for every transcribed table (Data + all 7 JSONs).
- Context helpers: exchange preflight (freed-slot accounting, partial
  commit never happens), probability interpolation spot values,
  begin/processActions cancel rules (move / combat-target / area
  change), hide/reveal round-trip.
- Per-slice behaviour tests with fake seams (the farming/agility test
  pattern): trap lay → catch → loot, falconry hire → catch, impling
  catch → loot roll, birdhouse build → seed → advance-time → empty,
  rumour assignment → sack open, herbiboar trail → harvest.
- Hub-family regression tests (§1.3): route range raised by a hook,
  equip refused with falcon held, item-on-player boost fires.

## 4. Live verification (smoke61, port 47161, fresh server per leg)

Copy the smoke60 harness (`/home/hatch/smoke60/`, `go.mod` + `modes.go`
pattern) to `/home/hatch/smoke61/`; never touch live36 (port 43594).
Seed a test character save with the Hunter levels each leg needs
(smoke harnesses seed character JSON — do not hand-level in-leg).
Candidate legs (coordinator finalises at integration; a leg that cannot
run for a documented engine reason becomes a residual, not a fake
pass): snare (crimson swift catch), boxtrap (chinchompa catch),
deadfall (wild kebbit), butterfly (ruby harvest catch + jar), impling
(baby impling catch + loot), falconry (hire + spotted kebbit catch),
birdhouse (build + seed + advance-time + empty), pitfall (tease +
catch), tracking (trail + noose catch), herbiboar (trail + harvest),
rumours (guild hunter dialogue + rumour assignment), driftnets
(anchor setup + chase, or Annette storage if the underwater entry
blocks it — §1.6), aerial (borrow cormorant + bluegill catch), crabs
(build + bait + empty), magicbox (Bank form open), regression (Phase
50 goblin 3036 at (3185,3244) + a Farming patch leg, proving no
regression from the shared seams).

## 5. Verification bar

- `go build ./...`, `go vet ./...`, `gofmt -l .` empty,
  `CGO_ENABLED=0 go build ./cmd/server` — all clean.
- ONE serialized verbose full-suite run to a log, counted FROM THE LOG
  (top-level `^--- PASS` + 4-space-indented subtests ` --- PASS`),
  0 failures, 0 skips; race run clean (`-timeout 60m`,
  `GOTMPDIR=/home/hatch/.gotmp` — the race run is slow, ~30 min).
- Live legs per §4, fresh server per leg, checks counted honestly;
  corrected leg premises documented (server correct throughout).
- No `data/definitions/` changes (no verbatim import); `git status`
  clean except untracked `GATEWAY_SURVEY.md` (parked).

## 6. Docs

- `PORT_STATUS.md`: new gap entry (residuals, §1.6 deferrals +
  live-unobserved paths) + content table row **39 of 577**.
- This file: §7 completion status with commit, counts, legs, fixes.

## 7. Completion status

IN PROGRESS — plan written 2026-11-30. Worker A (engine seams + core)
COMPLETE: 4 hub families (onNpcRoute, onItemOnPlayer, onCanEquip,
onCanUnequip — 73/108 firable, `Api.On*` 77 methods), hunter package
skeleton + context + data tables (aliases.go generated for cache-name
resolution) + runtime, 850 PASS in touched packages, nothing committed.
Coordinator corrections after Worker A's report (verified against
`Hunter.plugin.js:27-127`, which EXISTS in the checkout — Worker A
wrongly believed it absent): (1) item-on-object dispatch now calls the
`objectUse` chain and item-on-item dispatch (previously missing) calls
`itemUse` — Worker A had them swapped/missing; (2) generic
`OnObjectInteraction` option-name routing removed — the entry wires
object clicks per-name, slices use `OnObjectInteractionNamed`;
(3) `OnAnyNpcInteraction` is Catch/Tease/Retrieve, not Catch/Attack;
(4) `attack()` is an OBJECT "Attack" handler
(`*plugins.ObjectInteractionEvent`), not an NPC handler;
(5) the falcon/cormorant equip gates are `OnCanEquip`/`OnCanUnequip`
handlers (slices C/D register them), NOT `equipment:effects` handlers —
`onEquipmentEffects` now only adds the outfit set-text; (6) persist
calls match the TS entry exactly (rumours/herbiboars no default,
`hunter.aerial-catches` NOT persisted — session-only);
(7) hooks.go counts corrected to 77 methods / 73 families / 35
table-only (Worker A wrote 74/34 from a stale header — verified by
counting `func (a *Api) On` in the tree: 77 methods − 4 Named
overloads = 73 families). Slices B–D dispatched next.

COMPLETE 2026-12-01 (slices B–D merged; coordinator close-out).
`go build ./...`, `go vet ./...`, `gofmt -l .` clean;
`CGO_ENABLED=0 go build ./cmd/server` clean. Full suite
(`go test -p 1 -count=1 -v ./...`, counted from the log):
6,274 passing (4,970 top-level + 1,304 subtests), 46
packages, 0 failures, 0 skips — 6,116 from Phase 60 + 158
new. Race run clean. Live (smoke61, port 47161, fresh
server per leg): 17 of 17 legs PASS, 69 checks, 0 failures
— snare (3), boxtrap (2), deadfall (3), butterfly (2),
impling (2), falconry (4), birdhouse (4), birdhousebuild
(7), pitfall (4), tracking (4), herbiboar (2), rumours
(4), driftnets (8), aerial (4), crabs (3), magicbox (3),
regression (10). Content row 39 of 577. Residuals: gap 44.

Live-found bugs FIXED in-phase: (1) The trap lure used
`MovementQueue.RequestWalk`, which is player-only and a
no-op for NPCs, so no trap ever caught live (a snare sat
idle 65 s with a swift in range) — the lure now steps the
NPC one tile per tick toward the trap (the drift-net
step-towards precedent) and the attempt fires on arrival
(`TestTrapLureStepsNpcToTrap`). (2) The Hunter plugin
never `PersistAttribute`-registered the two quest stages
it reads, so `applySaveAttributes` dropped seeded stages
at login: box traps stayed locked behind Eagles' Peak and
the herbiboar hunt never started (Bone Voyage) — both
stages are now registered (`TestHunterRegistersQuestStages`).
(3) Falcon spawn-tick race: the Go spawner queues the
falcon (`QueueAddNPC`, drained after the Hunter tick), so
at the spawn tick's `processCatching` the falcon was not
registered yet and its state was removed — a registration
grace now keeps the state until the drain lands
(`TestFalconProcessRegistrationGrace`).

Corrected leg premises (server correct throughout): (4)
Annette: the original leg seeded the player inside the
drift-net cavern beside Annette, but a cavern login is
ejected to the outside tile (3729,10294,1) — TS
`DriftNets.Hunter.js` login:95-102 re-enters only when
permitted, and `driftNetEnter` fails closed because the
Fossil Island underwater area plugin is NOT STARTED
(§1.6). From Ceto's side Annette is genuinely unreachable:
the cavern pocket is clip-sealed (route probe from
(3729,10294) returns an alternative route ending at
(3730,10293); entry is tunnel-teleport only). Per §4 the
leg was re-aimed at the fail-closed flow a real player
hits today (the driftnets leg: Ceto's instance menu, the
200-numulite day pass, the "not reachable yet" refusal,
the player staying outside — 8/8), and Annette's storage
exchange is covered by unit tests
(`TestAnnetteDepositWithdraw`, `TestDriftNetLoginEjects`)
as a documented residual: live-unobserved until the
cavern lands (gap 44). (5) Pitfall: a larupia won't jump
the same pit twice in a row, so the leg re-teases it to a
fresh pit; the refusal message is the server's correct
behavior.

Close-out skip fixes: the aliases generator probe
(`probe_test.go`) was deleted after use (the Phase 57
probe57 precedent; regeneration method recorded in
`aliases.go`), and `TestNpcRouteRange`'s non-Catch case
moved from the aerial fishing spot (whose only action is
Catch) to Ceto's Pay option. The temporary `zz_temp`
real-cache probe tests were deleted after use; the tree
is clean except the parked `GATEWAY_SURVEY.md`.

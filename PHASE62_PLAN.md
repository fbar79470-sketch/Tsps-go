# Phase 62: Sailing — plan

Status: IN PROGRESS. Working base: `cbae7d5` (Phase 61 Hunter, 6,274 tests).
This plan is grounded in `SKILLS_SURVEY.md`, `PORT_STATUS.md`,
`CONTENT_MIGRATION_PLAN.md`, the Phase 21 sailing engine, and the upstream
Sailing tree at `~/tsps-bfd81e3/server/plugins/skills/sailing` (read-only).

## 1. Grounding

### 1.1 The entry plugin and its units

`Sailing.plugin.js` is a 36-line members-only registrar. It registers, in this
order: DropWarning, Anchor, BarracudaTrials, BoatSelection, BoatTeleport,
CargoHold, Charting, ClueTurtle, Crew, CrystalExtractor, Gangplank, Helm,
Kegs, PortTasks, Panel, Commands, Salvaging, Schematics, SeaCombat,
Shipwright, ShipwrightRepairs, ShipwrightsWorkbench, Shipyard,
ShipyardFacilities, StaticShipHooks, SummonBoat, and TeleportWarning
(`Sailing.plugin.js:8-35`).

The measured upstream scope is 108 JavaScript files / 20,617 lines plus 16 JSON
files / 387,986 bytes. The implementation is grouped as follows; line counts
below are upstream JS only and are used for slice sizing, not as a Go LOC
target.

| Slice | Upstream units | JS lines | Go destination |
|---|---|---:|---|
| A. Core/data/panel | `SailingContent`, `BoatVarbits`, `BoatParts`, `BoatFacilities`, `BoatSelection`, `Panel`, `Sidepanel`, `StaticShips`, `ShipCombat`, `StaticShipHooks`, `DropWarning`, `TeleportWarning`, `Commands` | 3,391 | `sailing.go`, `context.go`, `tables*.go`, `varbits.go`, `parts.go`, `facilities.go`, `selection.go`, `panel.go`, `staticships.go`, `warnings.go`, `commands.go` |
| B. Shipyard/shipwright | `Shipyard`, `ShipyardFacilities`, `Shipwright`, `ShipShop`, `ShipwrightsWorkbench`, `shipwright/*`, `shipwrightrepairs/*`, `schematics/*` | 2,466 | `shipyard.go`, `shipwright.go`, `workbench.go`, `schematics.go`, `repairs.go` |
| C. Sailing/helm/travel | `Gangplank`, `Helm`, `Trim.Helm`, `WindCatcher.Helm`, `Anchor`, `BoatTeleport`, `SummonBoat`, `CrystalExtractor`, `Kegs` | 2,987 | `gangplank.go`, `helm.go`, `trim.go`, `windcatcher.go`, `anchor.go`, `travel.go`, `crystal.go`, `kegs.go` |
| D. Cargo/port tasks | `Cargo`, `CargoHold`, `porttasks/*` | 2,169 | `cargo.go`, `cargohold.go`, `porttasks.go`, `porttask_*.go` |
| E. Crew | `crew/*` (13 files) | 2,475 | `crew.go`, `crew_assign.go`, `crew_jobs.go`, `crew_cargo.go` |
| F. Charting | `charting/*` (16 files) | 2,746 | `charting.go`, `charting_spots.go`, `charting_effects.go` |
| G. Salvage/sea combat | `Salvaging`, `Shipwrecks.Salvaging`, `seacombat/*`, `ClueTurtle` | 2,643 | `salvaging.go`, `shipwrecks.go`, `seacombat.go`, `cannon.go`, `creatures.go`, `clueturtle.go` |
| H. Barracuda Trials | `barracudatrials/*` (15 files) | 2,740 | `trials.go`, `trial_run.go`, `trial_hazards.go`, `trial_courses.go`, `trial_scoreboard.go` |

The Go package is `internal/content/sailing`. It registers one plugin named
`Sailing`, `Members: true`, through the normal `plugins.Register` init path.
Registration is attach-only: it records hooks, commands, persistent keys, and
custom-event handlers; cache-dependent tables and runtime seams are installed
by `cmd/server` after definitions/world construction, following Hunter and
Construction.

### 1.2 Phase 21 engine reuse

This phase does **not** re-port the sailing engine. It reuses:

- `game.Sailing`: owned-boat transitions, boarding/disembarking, guest rules,
  docking, Escape, recovery, login/logout handling, type/dock registries, and
  the spec-resolver seam (`internal/game/sailing.go`).
- `game.BoatManager` / `game.Boat`: world-entity spawn/dispose, deck scenes,
  deck locs, visibility, steering, helm heading, teleport, tick movement, and
  region refresh (`internal/game/boat_manager.go`, `boat.go`).
- `game.BoatMovement`, `HeadingUtils`, `BoatCollision`, private areas,
  template regions, world-entity sync, and the Phase 21 protocol/session
  wiring.
- `game.SailingState` / `OwnedBoat`: the persisted boat records, parts,
  facilities, hotspot data, cargo slots, tools, motes, anchor/crystal state,
  and return/dock history (`internal/game/sailing_state.go`).
- `plugins.Core.Sailing()` and `plugins.Core.BoatMoveMode()` plus
  `Api.OnWorldEntityInteraction` (`internal/plugins/sailing.go`).

Content supplies what Phase 21 deliberately left out: boat-type/dock
registration, the parts/facilities spec resolver, shipyard and shipwright
flows, helm controls and XP, cargo and port tasks, crew, charting, salvage,
sea combat, static ships, trials, interfaces/varbits, and content commands.

### 1.3 Data files (transcribe, do not import verbatim)

All 16 upstream JSON files are transcribed into Go source by a generator with
line/file citations and round-trip tests. No JSON file is copied into the Go
repo as an asset, and no Tyler approval is needed for this route. The upstream
SHA-256 values are recorded here and in `gen_tables.go` so the transcription
can be audited:

| File | Bytes | SHA-256 | Main consumers |
|---|---:|---|---|
| `barracuda-trials.json` | 14,046 | `7d7396defa32fd795a742068e1e8a4fc8ca4e3159afd5cfa474eeee25739eacb` | Trials courses, ranks, rewards |
| `boats.json` | 6,625 | `8102a3ee7b56f34fa2dcfb2e05b34b3e7a6777bdfaef391b9f3f8d50601f0906` | Boat specs, parts, facilities, animations |
| `charting.json` | 114,757 | `b393d609c429c9c89b8f1e6dd7e06baa0fcffff9e8e81452d7ed4e445811516a` | Charting spots and XP |
| `lost-schematics.json` | 8,771 | `efd9d4557cec5783ea5ac7156b0b5261d7f41d1e3be87cdc1da834f22309cf04` | Schematic sources/unlocks |
| `port-reward-bags.json` | 38,417 | `ea02f54c962915483ed0bc22a8fb1223b56e33d3d01e83f1ea1c958ca1b7baba` | Port-task reward bags |
| `port-tasks.json` | 115,696 | `94d0283f12fbecd2a1a1d0457c405515d1f1eb40a263963407334f4e69751f0b` | Port tasks, boards, coin/reward bags |
| `sailing-boat-names.json` | 2,163 | `28a488ec071b130909cb52f2b500aae870e16db132097078f856c0b07d5f026b` | Boat naming words |
| `sailing-cargo.json` | 3,543 | `9333446aafe59f8951a06741c0797ec1a7255d3424260d1c6d63fac7ea2d3e94` | Tools and cargo categories |
| `sailing-crew.json` | 8,156 | `d993eed9a8daf119944ed24070004d7b46255498096d4f135bce1cf976f0907a` | Crew roster, jobs, levels |
| `sailing-docks.json` | 1,049 | `d4a27daedc2cfd50ff015b355521a68436ff9e243e1496ccebd6da17d1ae61fa` | Shipwright/shipyard dock extras |
| `sailing-parts.json` | 2,205 | `17021e882e2eedd91daa21b5d7af1709cf47fd9f872540c6458eb95f15a072dc` | Part/facility Construction XP |
| `sailing-ports.json` | 27,355 | `8d9062d0bb752ca9788bfe8f994e39fc046e5d80d4631f74394442a650fa5df5` | 61 ports/mooring points |
| `sailing-salvage.json` | 26,341 | `0a51c3647f3b3637653c26ecf876a3570c1229cf1dead2a1327c2e10bc204dbc` | Wrecks, salvage, sites |
| `sea-combat.json` | 4,659 | `852bcafd7a7ec3da5cd8b58de2dae2a25455d191f90c7aed19ff07667ff3d596` | Cannonballs and sea creatures |
| `shipwrights-workbench.json` | 6,012 | `1fe1a4eaa29930f2b421cab6cf2bbe89f47c3c72485f502c1d74d87287de49c7` | Workbench recipes/menus |
| `static-ships.json` | 8,191 | `dca8b1b2baef109cb4465c5ed58fa352ef48ee92ad56c3d0531f0b3ddfd17317` | 9 static ships |

Cache-resolved data is resolved at load, not hardcoded where the cache is the
source: item/NPC/object names and ids, boat part/facility DB rows, varbits,
interface components/scripts, animations/sounds where upstream reads them from
cache definitions, and static-ship template/walkable data. Numeric values that
upstream itself carries in plugin JSON or JS constants are transcribed with
citations.

### 1.4 Hub families and engine seams

Already firable and used: `onServerStartup`, `onPlayerLogin`,
`onPlayerLogout`, `onCustomEvent`, `onObjectInteraction`,
`onBeforeObjectInteraction`, `onObjectRoute`, `onItemOnObject`,
`onItemAction`, `onNpcInteraction`, `onAnyNpcInteraction`, `onNpcRoute`,
`onNpcDialogueVariant`, `onNpcDialogueCondition`, `onInterfaceActionClick`,
`onSpellCast`, `onCanGainExperience`, `onCanAttack`, `onCanEquip`,
`onCanUnequip`, `onNpcBeforeDeath`, `onNpcDeath`, `onPlayerDeath`,
`onCombatHitResolved`, `onWorldEntityInteraction`, `RegisterCommand`,
`RegisterNpcCombatMethodProvider`, `SpawnNpc`, `SendMultiChatboxPrompt`, and
`PersistAttribute`.

Engine work required by this phase (small, generic seams; no feature logic in
the engine):

1. **`Api.SetDeckReach` / `Api.SetUsableFromDeck`** and the object listener's
   boat-deck branch. TS stores main-world loc reach/usable sets in
   `PluginManager.deckReach` / `usableFromDeck`
   (`PluginManager.ts:301-304`, `3458-3463`) and the object listener uses them
   when the player is on a deck (`ObjectActionPacketListener.ts:141-144`).
   Go currently leaves both table-only and the listener ports only the
   main-world path. Phase 62 implements: own-deck loc lookup, main-world locs
   usable from deck, per-id deck reach, and the other-deck wait/search path
   where the existing boat/private-area model can support it; any unsupported
   sub-branch is recorded in gap 45 rather than faked.
2. **`Api.OnBeforeNpcInteraction`**. TS runs before-hooks at the head of
   `emitNpcInteraction`; Go's emit currently runs click bindings, name hooks,
   then any-hooks. Sailing's schematic source (`Sources.Schematics.js:50`)
   needs the before position. The Go emit gains the before list in TS order.
3. **`Api.OnCanBankItem`** if the cargo-hold bank gate needs a firable answerer
   rather than a content-side check. TS registers `onCanBankItem` from
   CargoHold; Go's bank flow currently treats the gate as emit-only/allow.
   The phase wires the smallest firable form consistent with the existing
   bank-flow seam, or records the exact unreachable part in gap 45.
4. **NPC removal / deck NPC seams** through `cmd/server` world wiring (the
   Hunter `SetNpcSpawnSeams` precedent): crew, static-ship deck NPCs, sea
   creatures, and trial NPCs need spawn/remove in private deck areas and
   cleanup on boat disposal/logout.
5. **Boat registration wiring**: after `InstallSailing`, `cmd/server`
   registers the transcribed boat types/docks and installs the content spec
   resolver (`game.Sailing.SetSpecResolver`) so owned parts/facilities build
   the live deck spec. Plugin registration happens before the world exists, so
   this is a post-`InstallSailing` wiring call, not a Register-time read of
   `Core.Sailing()`.

Persistent attributes registered (exact keys; defaults from upstream):
`sailing:last-teleported-boat`, `sailing:last-summoned-boat`,
`sailing:cargo-draw-stacked`, `sailing:cargo-quantity-mode`,
`sailing:cargo-warning-dismissed`, `sailing:recovery-cost-warning-dismissed`,
`sailing:schematics`, `charting:duck-reset-at`, `charting:drink-no-warning`,
`charting:fishier-arena`, `charting:fishier-rewards`, `charting:poteen-reward`,
`charting:weather-station`, `port-tasks:pending-bag-rewards`,
`port-tasks:pending-coin-bags`, `port-tasks:log-first-opened`,
`port-tasks:log-tab`, plus the Commands tools-unlocked key (its literal is
read from `Commands.Sailing.js` during implementation). Boat-owned state
itself persists through `SailingState`, not attributes.

### 1.5 Custom events

Sailing-internal events (emitted and answered inside the package):
`sailing:boarded`, `sailing:left`, `sailing:guest-boarded`,
`sailing:guest-left` (engine-emitted, content-consumed),
`sailing:cargo-changed`, `sailing:crew-changed`, `sailing:crew-trim`,
`sailing:helm-taken`, `sailing:leave-helm`, `sailing:take-helm`,
`sailing:sail-mode-changed`, `sailing:trimmed`, `sailing:gust`,
`sailing:lull`, `sailing:hook-taken`, `sailing:cannon-taken`,
`sailing:board-supplied-panel`, `sailing:leave-supplied-panel`,
`sailing:set-supplied-sails`, `sailing:facility-built`,
`sailing:facility-cost`, `sailing:schematic-can-build`,
`sailing:can-take-tool`, `sailing:can-use-hands`, `sailing:can-board`,
`sailing:can-destroy-boat`, `sailing:cape-rename-boat`,
`sailing:cape-teleport`, `sailing:ship-attacked`, `sailing:ship-hit`,
`sailing:ship-sunk`, `sailing:shipyard-exited`,
`sailing:shipyard-visit-ended`, `sailing:success`,
`sailing:has-port-task-slot`, `port-tasks:*`, `charting:*`,
`barracuda-trials:*`, `sea-combat:*`.

External events answered or emitted where Go has the counterpart:
`quest:is-complete` / `quest:stage-changed` (no quest system — fail closed),
`diary:is-complete` (no diary system — fail closed), `bank-pin:guard` (no Bank
PIN — no-op guard), `collection-log:obtain`, `npc-drops:*` (Phase 50 system),
`magic:spell-unlocked`, `music:unlock-track`, `notification:show`,
`settings:*`, `storage:*`, `teleport:confirm`, `treasure-trails:*`,
`combat-achievements:tier`, `destroy-item:prompt`, `item:drop-warning`,
`boss-hud:reset`, `interface:changed`, `interface:closed`,
`player:bootstrap-complete`, `player:widget-action`,
`npc-dialogue:action/line/start`, `omnishop:*`. Each is wired only where the
Go counterpart exists; otherwise the handler degrades exactly as the
no-producer default and the residual is named in gap 45.

### 1.6 Scope boundary (as implemented — stated, not silent)

In scope: the Sailing entry plugin in full — boat ownership lifecycle,
shipyard building/upgrades, shipwright buy/sell/recover/destroy, workbench,
schematics, gangplank boarding, helm/trim/wind, anchor, boat teleport/summon,
facilities (cargo hold, kegs, crystal extractor, cannons, hooks, nets),
cargo and tools, port tasks and bounties, crew recruitment/assignment/jobs,
charting, salvaging and shipwrecks, sea combat and creatures, static ships,
Clue Turtle, and Barracuda Trials.

Deferred, with the reason stated in gap 45:

- **Quest content** (Pandemonium quest stages, quest-gated docks/crew/trials):
  no quest system exists in Go; gates fail closed through
  `quest:is-complete` defaults. The shipwright/dialogue surfaces still port.
- **Diary gates/rewards** (Karamja/Ardougne/etc. sailing diary effects): no
  diary system; diary checks fail closed and diary XP/bonuses never apply.
- **Skillcape perks** beyond the sailing-owned rename/teleport event surface:
  the cape content itself is not ported; the `sailing:cape-*` events are
  emitted/answered so a future cape port can hook them.
- **Collection log, combat achievements, treasure trails, omnishop, settings
  and notification producers** that do not exist in Go: emits are kept,
  answerers degrade to the documented no-producer default.
- **Random-events teleport content** (`Teleports.RandomEvents.js`, required by
  Spyglass charting): the random-events plugin is not ported; the Spyglass
  leg that needs it fails closed.
- **PoweredStaff item content** (required by CargoHold for staff charge
  handling): the staff-charging sub-behaviour degrades to the unported-item
  default; cargo storage itself ports in full.
- **Dev-only trial/charting/crew commands** that exist only as upstream dev
  helpers are ported as commands where upstream registers them for players;
  purely diagnostic upstream dev files with no player surface are recorded,
  not silently dropped.

No verbatim data import is planned. If implementation finds a part that
genuinely needs one, that part stops and the file + SHA-256 are reported for
Tyler's approval.

### 1.7 Work split (coordinator: skeleton first, then slices in parallel)

1. **Skeleton (coordinator):** package registration, shared context, table
   generator + round-trip tests, varbit/panel plumbing, boat/dock
   registration wiring, spec resolver, and the engine seams in §1.4. The tree
   stays buildable after the skeleton.
2. **Slice B/C (shipyard + sailing/helm):** the core loop — build a boat,
   board, sail, dock, recover.
3. **Slice D/E (cargo/port tasks + crew):** the task economy.
4. **Slice F/G (charting + salvage/sea combat):** the XP activities.
5. **Slice H (Barracuda Trials):** the timed trials on top of A–G.
6. **Integration (coordinator):** cross-slice events, commands, docs, live
   legs, full verification.

Each slice lands with unit tests for its tables and core flows. Slices write
disjoint files; shared state lives in the skeleton's `shared` struct with one
field per slice, following the Hunter precedent.

## 2. Implementation notes

- Handlers degrade to no-ops while tables are uninstalled (NoCache mode), the
  same degradation as the rest of the server.
- Randomness goes through a package-level replaceable source (the Hunter
  `mathRandFloat64` precedent) so unit tests seed deterministically; live legs
  force outcomes through seeded state or dev commands where upstream provides
  them, never by patching the server.
- XP grants use the whole-XP truncation precedent (fractional Sailing XP
  truncates; the Phase 53 `+1e-6` epsilon applies wherever a multiplier feeds
  a tenths value).
- Boat hitpoints/damage are `float64` in `SailingState`; content preserves
  fractional values exactly and never re-derives level from XP.
- Interfaces are opened with `Player.SendInterface` and driven through
  `onInterfaceActionClick` + varbit sends (`game.SendVarbit` and the session
  script/flags seams), following Construction's interface patterns.
- NPC dialogue uses the transcript/dialogue-variant surfaces (Phase 14/47);
  shipwright and crew dialogue is content dialogue, not imported transcript
  data.
- Deck object interactions route through the §1.4 listener branch; content
  handlers key on object name/action (the `OnObjectInteractionNamed`
  precedent) so deck locs and main-world locs share handlers where TS does.

## 3. Unit tests

- Table round-trips: every transcribed JSON re-emits and compares equal;
  counts pinned (3 boat types, 61 ports, 16 dock extras, 9 static ships,
  port-task/bag/charting/salvage row counts).
- Spec resolver: base spec per type; part tiers change stats/locs; facilities
  add/remove deck locs and blocking; trim/flag/brazier cosmetics.
- Lifecycle: give/board/dock/disembark/recover/destroy through content entry
  points; guest boarding refusals; sunk recovery fee path.
- Helm: sail modes, trim timing, wind motes, anchor, XP ticks.
- Cargo/port tasks: hold capacity by facility tier, tool compartment,
  task accept/complete/cancel, courier delivery, bounty, reward bags.
- Crew: recruit/assign/unassign, slot level gates, job effects (helm, trim,
  salvage, cannon, courier, bank cargo), upkeep.
- Charting: spot completion, sea/ocean/full bonuses, duck/weather/drink
  sub-units, spyglass.
- Salvage/sea combat: hook tiers, wreck rolls, creature combat, cannon
  damage/HP, repairs, loot.
- Trials: course timing, hazards, rank thresholds, scoreboard persistence.
- Engine seams: deck-reach/usable-from-deck routing, before-NPC-interaction
  order, bank-item gate.

## 4. Live verification (smoke62, port 47162, fresh server per leg)

Legs (each asserts server state, not just chat text; `waitChat` waits for the
specific new message):

1. `shipyard` — buy/build a raft at the Pandemonium shipyard; parts/facility
   upgrade pays Construction XP; boat record + spec correct.
2. `board` — gangplank board/disembark at Port Sarim; dock/undock; guest
   refusal paths.
3. `helm` — take helm, sail modes, trim, wind motes, Sailing XP; anchor.
4. `travel` — boat teleport + summon boat; teleport warning flow.
5. `cargo` — cargo hold deposit/withdraw, tools compartment, capacity gates.
6. `porttask` — accept a courier task, deliver, reward bag + coins; bounty.
7. `crew` — recruit, assign helm/trim, crew effects observed; unassign.
8. `charting` — chart a spot for XP; completion bonus path.
9. `salvage` — hook a wreck, salvage rolls, station processing.
10. `seacombat` — cannon fire at a sea creature/static ship; boat HP/repair.
11. `shipwright` — recover a sunk boat for the fee; destroy flow; workbench
    recipe.
12. `trial` — start a Barracuda trial, run a course leg, rank/scoreboard.
13. `staticship` — board a static ship, deck NPC interaction, leave.
14. `regression` — Phase 50 goblin drops (type 3036 at (3185,3244)), a
    Construction house leg spot-check, and a Hunter trap spot-check.

## 5. Verification bar

- `go build ./...`, `go vet ./...`, `gofmt -l .` clean, `CGO_ENABLED=0` build.
- ONE serialized verbose suite run (`go test -v -p 1 ./...`) to a log,
  counted from the log (top-level `^--- PASS` + four-space-indented subtests).
- Race run with `-timeout 60m` and `GOTMPDIR=/home/hatch/.gotmp`; any DATA
  RACE is a real finding.
- No `data/definitions/` changes (no verbatim import); no writes outside the
  Go repo except the smoke62 harness.
- Local commit only: `Phase 62: Sailing (<N> tests)`.

## 6. Docs

- `PORT_STATUS.md`: phase-62 paragraph, content row 40 of 577, new gap 45.
- This plan's §7 filled with the verified result.

## 7. Completion status

COMPLETE (2026-12-05). Commit: "Phase 62: Sailing
(6411 tests)", one commit on top of `cbae7d5`, local only
(parent pushes + archives).

- Scope as implemented: the §1.6 boundary held. The Sailing
  entry plugin in full on the Phase 21 engine — boat
  lifecycle, shipyard, shipwrights + workbench +
  schematics, gangplank/helm/wind/anchor, boat
  teleport/summon, facilities, cargo + tools, port tasks
  + bounties, crew, charting, salvaging/shipwrecks, sea
  combat/creatures, static ships, Clue Turtle, Barracuda
  Trials. All 16 JSONs transcribed (SHA-256 verified,
  round-trip tests); no verbatim import was needed, so
  nothing stops for Tyler's approval.
- Engine seams: deck reach/usable-from-deck + object
  deck branches, `Api.OnBeforeNpcInteraction`,
  `Api.OnCanBankItem` at the four bank sites, the
  `item:drop-warning` emit, NPC spawn/remove + boat
  registration wiring, `DialoguePlayback.VariantSteps`
  (crew at-sea lines), `npc-drops:chance` +
  `npc-drops:context` emits in the main NPC roll.
  Hub: 75/108 firable, `Api.On*` 79.
- Tests: `go test ./... -p 1 -count=1 -v` — all 47
  packages pass, 6,411 passing test cases (5,107
  top-level + 1,304 subtests, 0 failures, 0 skips;
  6,274 from phase 61 + 137 new). Race: `go test -race ./... -p 1` clean (exit 0,
  47/47 ok, 0 DATA RACE warnings; two timing flakes
  fixed and re-verified under race first — the port
  board test's random-row level refusal and one
  cmd/server relogin timeout).
- Live (smoke62, port 47162, fresh server per leg): 14 of
  14 legs PASS, 92 checks — board 6, helm 4, travel 6,
  shipyard 8, cargo 11, porttask 6, crew 8, charting 4,
  trial 8, salvage 6, seacombat 8, shipwright 9,
  staticship 5, regression 3. Wind-driven sailing
  observed live (gust messages + entity movement).
- Live-found bugs fixed in-phase: (1) ENGINE —
  `ObjectRegistry.Find` skipped the MapObjects.find
  private-area branches, so no boat-deck loc click
  resolved; Find now mirrors TS (exact-id area check,
  area variant scan, resolveObject)
  (`TestFindPrivateAreaObject`). (2) Cargo categories
  resolved one arbitrary id per display name, refusing
  repair kits/cannonballs live; resolution now maps
  every id with a listed name/prefix (TS categoryOf
  semantics), `itemIDByName` deterministic, and the
  cargohold test's skip-mask is a hard failure. (3)
  `::staticship <id>` developer spawner (upstream the
  owning quest/plugin spawns static ships; no quest
  system exists in Go).
- Corrected leg premises (server correct): static locs
  are not LOC_ADDs (cache-map ids/tiles used); docked
  boat entities spawn on boarding; packed heading 12 =
  east; `::maxboat` needs an active, unboarded boat;
  raft carries no crew, sloop helm needs 3 Helmsmanship
  (skiff leg); tools must be stored before taking;
  repair kits non-stackable, Apply = op 2; swamp paste
  1941, saw 8794; plugin load order (Sailing after
  Runecrafting) and the cargo-category count assertion
  corrected in tests.
- Residuals: PORT_STATUS gap 45. Headlines: quest/diary
  gates fail closed (destroy + quest-gated crew
  live-unobserved, unit-verified), static ships spawn
  via `::staticship` only, trials headbar/area-song/
  hitsplat degradations, spyglass tab-hiding degraded,
  PoweredStaff charging degraded, settings/notification
  producers absent (warnings ask every time).
- Tyler's classic skill queue is complete: all 23 skills
  ported. Arceuus (42 spells) remains from Magic.

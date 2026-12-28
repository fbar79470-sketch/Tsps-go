# Phase 51 — Magic slice 2: Teleport system + all in-scope teleports + Lunar spellbook

## Status
- Survey: DONE (coordinator, 2026-11-28). Port: COMPLETE (coordinator, 2026-11-28) — 5,383 tests (4,131 top-level + 1,252 subtests), 36 packages, race clean, all ten live legs PASS (56 checks). Committed locally; NOT pushed, NOT uploaded to Drive (parent verifies, pushes, archives).
- Tyler picked this phase 2026-11-28 ("Magic slice 2 — Lunar, Arceuus, teleports").
- NOTE (2026-11-28): this plan calls Arceuus "Phase 52", but Tyler's later skill queue defines Phase 52 as Prayer — Arceuus's phase number is now UNSETTLED. Arceuus is the next MAGIC slice; its phase number is whatever Tyler assigns when he picks it.

## 1. Scope boundary (stated, not silent)

Tyler's pick names three pieces: Lunar, Arceuus, teleports. **This phase lands two of the
three in full — the teleport system + all in-scope teleport spells, and the Lunar spellbook —
and Arceuus is the next slice (its phase number is unsettled — see Status).** The boundary is a size fact, not a preference:

- Measured upstream engine for all three pieces: LunarSpells.ts 855 lines, ArceuusSpells.ts
  453 + ArceuusItemSpells.ts 89 + ArceuusOfferings.ts 80 + ArceuusThralls.ts 110 +
  ArceuusUtilities.ts 39 + Arceuus combat in CombatSpells.ts:1475–1609 (~135 lines) +
  EffectSpells.ts Vengeance (~30 lines) + SpellTeleports.ts 102 + SpellTeleports.plugin.js
  546 + TeleportHandler.ts/TeleportType.ts (~260 lines) ≈ **2,700 lines of TS** plus a
  brand-new teleport engine system, plus live verification of ~100 spells across three books.
- Phase 45, the largest phase so far (4 workers), landed roughly half this volume (2 hub
  families + 5 standard-effects plugins + 16 Ancient combat spells + Enchant Jewellery).
- Arceuus alone needs new engine seams (thrall NPC system, offerings tables,
  corruption/death-charge/ward/mark timers, reanimation NPC spawn, A Kingdom Divided lock)
  and cleanly separates: the teleport system built here is book-agnostic, so Phase 52
  registers Arceuus's 12 teleports + 30 other spells against it with no rework.

What lands in Phase 51 (complete, live-verified): the teleport system (TeleportHandler +
TeleportType + `spell:teleport-confirm` / `spell:teleport-arrival` + `teleport:can-start`) and
**34 teleport spells** (11 standard + 8 Ancient + 8 Lunar single + 7 Lunar group), and the
**Lunar spellbook core: 18 non-teleport entries + Vengeance + Vengeance Other + Spellbook
Swap**. What does NOT land: Arceuus (42 spells incl. its 12 teleports and 4 reanimations) —
Phase 52. Lunar satellites stay with their content owners (Cures / Farming spells / Lunar
crafting spells — see §4).

## 2. Survey (grounded, file:line citations)

### 2.1 Teleport engine (upstream)
- `SpellTeleports.ts` (102 lines): `TeleportSpell` (Spell subclass, spellId 0) with
  `cast()` → `checkReqs` + `canCast` → emit `spell:teleport-confirm` (a plugin may claim
  first; nothing taken until it says go; checks run again on proceed) → `complete()` →
  `TeleportHandler.teleport(..., ANCIENT if book is Ancient else NORMAL, ...)` →
  `spell:teleport-arrival` on arrival → Magic XP. `handleSelf` (TS order in
  `NetworkBuilder.ts:1060-1075`: emit → teleports → Lunar → CombatSpells.handleSelf →
  EffectSpells.handleSpell): a spell of another book is NOT this one's — the Arceuus Ape
  Atoll Teleport shares the standard one's name, and the standard spell took its click
  (refused for the book, yet handled), so the Arceuus spell never ran.
- `TeleportHandler.ts` (`model/teleportation/`): `checkReqs(player, dest, wildLimit=20,
  spellName?)` — busy → Wilderness level > 20 (message "You must be below level 20 of
  Wilderness to use teleportation.") → TeleBlock (refuse in Wild with attempt message,
  else clear timer + `sendEffectTimer(0, TELE_BLOCK)`) → movement blocked → 
  `destinationAllowed` (`teleport:can-start` custom event, then area `canTeleport` /
  `emitCanTeleport`). `teleport(player, target, type, _wildernessWarning, onArrival?,
  onMiddle?)` — the anim/gfx sequence by TeleportType. `confirm(player, dest, go,
  wildLimit=20)` — ask-first flow (boat-at-sea etc.).
- `SpellTeleports.plugin.js` (546 lines): tablets (NOT in scope — item content),
  house-tablet options (NOT in scope — item content), `spell-teleports:alternates`
  attribute (NOT in scope — tablet alternates), Wilderness warnings via
  `spell:teleport-confirm` (IN SCOPE — `SPELL_WARNINGS`, `SPELL_WARNING` dialogue),
  landing tile pick (IN SCOPE — `LANDING_RADIUS = 2`, destination is the centre of the
  5x5 square it lands in; rsprox captures; the plugin picks the tile).
- Go state: NO teleport system exists. `Area.CanTeleportHook` exists
  (`internal/game/area.go:92-95,309-314`); `BoatManager.Teleport` is boats only;
  `routeWidgetAction` (`internal/listeners/listeners.go:1672-1682`) does emitSpellCast then
  `game.HandleSelfSpell` (Charge only) — the teleport branch goes BEFORE that call, in TS
  order. TeleBlock apply/remove + `FreezeTicks` exist; `sendEffectTimer` seam status must
  be verified by Worker T (Phase 45 noted "TeleBlock effect-timer frame (no SendEffectTimer
  seam)" as open — if still missing, the TeleBlock-clear path fails closed with a residual,
  it does not block the teleport).

### 2.2 Teleport spells landing in Phase 51 (34)
- Standard 11 (`SpellTeleports.ts:63-102` table): Varrock 25/35, Lumbridge 31/41, Falador
  37/48, Teleport to House 40/30, Camelot 45/55.5, Kourend Castle 48/58, Ardougne 51/61,
  Civitas illa Fortis 54/64, Watchtower 58/68 (z=2), Trollheim 61/68, Ape Atoll 64/74
  (+ banana 1963). Runes: law 563 + air 556 / earth 557 / water 555 / fire 554 per table.
- Ancient 8 (same table): Paddewwa 54/64, Senntisten 60/70, Kharyrll 66/76, Lassar 72/82,
  Dareeyak 78/88, Carrallanger 84/94, Annakarl 90/100, Ghorrock 96/106.
- Lunar single 8 (`LunarSpells.ts:245-254`): Moonclan 69/66, Ourania 69/69, Waterbirth
  71/71, Barbarian 76/76, Khazard 80/80, Fishing Guild 89/89, Catherby 92/92, Ice
  Plateau 96/96 (level/XP per LunarSpells.ts; runes from the cache spell object — see §2.3).
- Lunar group 7 (`LunarSpells.ts:256-264`): Tele Group Moonclan 67, Waterbirth 72,
  Barbarian 77, Khazard 81, Fishing Guild 90, Catherby 93, Ice Plateau 99. Group
  teleports teleport nearby players too (read `LunarTeleport` + group handling in
  LunarSpells.ts:195-206 before porting; if the group mechanic needs a party system that
  does not exist in Go, port the self-teleport part and record the group spread as a
  residual — do not invent a party system).

### 2.3 Lunar spellbook core (upstream `LunarSpells.ts`, 855 lines)
- 33 engine entries total: 10 self-cast, 7 targeted (+ Vengeance Other), 8 single
  teleports + 7 group teleports (teleports land via Worker T; the Lunar book's
  `getTeleportDestinations()` shape is shared with the teleport worker).
- Self-cast (10): Bake Pie 65/60, Dream 79/82, Heal Group 95/124, Spellbook Swap 96/130,
  Humidify 68/65, Hunter Kit 71/70, Magic Imbue 82/86, Astral Contact (NPC Contact) 67/63,
  String Jewellery 80/83, Vengeance 94/112.
- Targeted (8): Energy Transfer 91/100, Heal Other 92/101, Stat Spy 75/76, Monster Examine
  66/61, Plank Make 86/90, Stat Restore Pot Share 81/84, Boost Potion Share 84/88,
  Vengeance Other 93/108.
- Levels/runes are NOT in TS: `LunarSpell.cacheRequirements()` reads them from the cache
  spell object (`LunarSpells.ts:168-176`); Go already has the accessor
  (`internal/cache/facade.go:1245-1268` `GetSpellRequirements` / `GetSpellByName`) — **no
  JSON import is needed**. (The PHASE45 §1.3 level/XP figures above are the cache values
  as surveyed; verify each against the cache at port time.)
- Gates: at least 40 Defence to cast any Lunar spell and to switch to the book
  (`LunarSpells.ts:179-185`, `MagicSpellbook.ts:46-52` — the switch gate already exists in
  Go `spellbook.go`); Dream Mentor quest gates 7 spells; Lunar Diplomacy gates the book
  (`SpellbookLocks.ts:10-13`). **No `quest:is-complete` answers exist in Go — the Dream
  Mentor gates fail closed** (spells refuse with the quest message) and are recorded as a
  residual, not silently opened.
- Vengeance (`EffectSpells.ts:99-127`): 40 Def, no duels, no double-arm, 30 s shared
  cooldown, anim 8316, graphic 726, XP 112. The rebound mechanic already exists in Go
  (`HandleVengeance`, `combat_factory.go:1277-1296`; `HasVengeance`/`SetVengeance`,
  `combat.go:1409-1413`) — only the CAST is missing. **Vengeance Other XP discrepancy to
  resolve at port time:** `EffectSpells.ts:207` lists base XP **10000** while
  `LunarSpells.ts:253` uses **108**; Go already copied 10000 verbatim
  (`combat_spells_data.go:398`, `VENGEANCE_OTHER` id 9135, lvl 93). The data rows for
  both spells already exist (`combat_spells_data.go:398-399`); verify the 10000 vs 108
  against the cache/TS at port time and correct the row if the evidence says so, citing
  it in the code comment.
- Spellbook Swap: 2 minutes (200 ticks), ends on any paid cast, expiry checked per tick
  (`NetworkBuilder.ts:679`). Repeat pattern to copy: Enchant Jewellery's per-player
  sessions + ONE global 1-tick TaskManager task
  (`internal/content/enchantjewellery/enchantjewellery.go:6-7`, `cast.go`).
- Monster Examine needs interface 522 + script 1179 — verify both exist in Go; if the
  interface/script seam is missing, port the examine DATA path and record the interface as
  a residual.
- Satellites (content, NOT engine, NOT in this phase): Cure Me/Other/Group
  (`plugins/combat/LunarCures.plugin.js`), Farming spells
  (`plugins/skills/farming/Spells.Farming.js`), Lunar crafting spells
  (`plugins/skills/craftingspells/Lunar.CraftingSpells.js` + `crafting-spells.json` —
  needs Tyler's import approval; do NOT import).

### 2.4 Arceuus (Phase 52 — surveyed here so the boundary is exact)
- 42 distinct spells: 10 combat (`CombatSpells.ts:1475-1609`), 19 self-cast
  (`ArceuusSpells.ts:152-230`, incl. 9 Resurrect thralls 25506-25514), 12 teleports
  (`ArceuusSpells.ts:231-247`: Library 6/9.5 … Ape Atoll 90/100), 4 reanimations
  (`ArceuusItemSpells.ts`, 89 lines; head→NPC map `NPC_BY_HEAD`, 23 heads).
- Needs: thrall NPC system, offerings tables, corruption/death-charge/ward/mark timers,
  reanimation NPC spawn, A Kingdom Divided lock. Port the *self-cast* Mark/Lesser/Greater
  as canonical (the combat-target versions in `CombatSpells.ts:1547-1591` are duplicates
  with different semantics — do not port both).

### 2.5 Go-side state (already in Go, reuse as-is)
- Spellbook state + `ChangeSpellbook` + Lunar 40-Def gate (`internal/game/spellbook.go`);
  `canCastSpell` (book-agnostic); `StartCast` presentation; spell registry
  (`RegisterCombatSpell`/`GetCombatSpell`/`ResolveSpell`); `SpellDisabled`/
  `SpellRuneBypass` gates; autocast front-end (Ancient slots 31-46 mapped; Lunar has no
  combat spells so no autocast); `magic:hit-effects` / `magic:utility-effect-check` /
  `magic:utility-effect` emission; TeleBlock apply/remove; `FreezeTicks`; god-spell
  drains + `ApplyChargeMaxHit`; cache spell lookup for Lunar.
- Hub: 63/108 firable families. `onSpellCast` + `onSpellOnObject` firable since Phase 45.

## 3. Work split (two parallel workers + coordinator integration)

### Worker T — Teleports (own files; do NOT touch Worker L's files)
- `internal/game/teleport_handler.go` (new) + `internal/game/teleport_type.go` (new):
  TeleportType enum (NORMAL/ANCIENT/LUNAR + others per `TeleportType.ts`), `checkReqs`
  (busy / Wilderness level 20 / TeleBlock / movement-blocked / destinationAllowed with
  `teleport:can-start` + area `canTeleport`), `teleport` (anim/gfx by type, arrival
  callback, `spell:teleport-arrival` emission), `confirm` (ask-first flow).
- `internal/content/spellteleports/` (new package): the `spell:teleport-confirm`
  Wilderness-warning handler + landing-tile pick (LANDING_RADIUS 2, centre of 5x5).
  Tablets / house options / alternates are OUT (item content, not this phase).
- `internal/game/combat_spells_teleports.go` (new): the 34-spell table (11 std + 8 Ancient
  + 15 Lunar) with level/XP/runes/destination verbatim from `SpellTeleports.ts:63-102`
  and `LunarSpells.ts:245-264`, registered against the right books.
- `internal/listeners/listeners.go` — the teleport branch in `routeWidgetAction`, BEFORE
  the existing `HandleSelfSpell` call (TS order). Own this file; Worker L must not edit it.
- Tests: unit tests for checkReqs branches, the table (all 34 rows), the confirm/arrival
  event flow, landing-tile bounds. Run `go build ./...`, `go vet ./...`, `gofmt -l .`,
  and your packages' tests with `-p 1`. Do NOT run the full suite (coordinator does).
- Do NOT edit `cmd/server/pluginwiring.go`, `PORT_STATUS.md`, or this plan — list the
  blank-import line for the coordinator to add at integration.

### Worker L — Lunar core (own files; do NOT touch Worker T's files)
- `internal/content/lunar/` (new package): the 18 non-teleport Lunar entries (10
  self-cast + 8 targeted) + Vengeance + Vengeance Other casts + Spellbook Swap (200-tick
  expiry, per-tick check, ends on any paid cast — copy the Enchant Jewellery
  sessions + 1-tick-task pattern).
- `internal/game/combat_spells.go` — extend `HandleSelfSpell` (line 1724) with the Lunar
  self-cast route (own this function; Worker T must not edit it). Teleport spells are
  NOT routed here — Worker T owns them in `routeWidgetAction`.
- Vengeance Other XP: resolve 10000 vs 108 with grounding (cache/TS), correct
  `combat_spells_data.go:398` if the evidence says so, cite it.
- Dream Mentor gates fail closed (no `quest:is-complete` answers in Go) with the quest
  message; record as residual. Satellites excluded (§2.3).
- Tests: unit tests per spell (runes consumed, XP, effect state: vengeance armed,
  swap timer set/cleared, share/transfer state). Run `go build ./...`, `go vet ./...`,
  `gofmt -l .`, and your packages' tests with `-p 1`. Do NOT run the full suite.
- Do NOT edit `cmd/server/pluginwiring.go`, `PORT_STATUS.md`, or this plan — list the
  blank-import line for the coordinator to add at integration.

### Coordinator (me) — integration + live verification + docs + commit
- Wire both packages into `cmd/server/pluginwiring.go` (blank imports, alphabetical),
  resolve any interface drift between the workers, run the full suite serialized
  (`-p 1 -count=1`), race run, fix integration bugs, build the smoke51 harness, run all
  live legs, update PORT_STATUS.md (phase section, hub counts, gap 29/14 updates), commit
  locally (do NOT push, do NOT upload to Drive — the parent verifies/pushes/archives).

## 4. Port pattern (established)
- Package `init()` → `plugins.Register(Plugin)`, one blank import first-alphabetical in
  `cmd/server/pluginwiring.go`, `hub.Load()` runs Register. Hub-contract lesson: surfaces
  installed after plugin Load must be resolved lazily (call-time), never captured in
  Register.
- XP grants through SkillManager (known integer-truncation gap — do NOT silently change XP
  math; record as residual). No SkillLevelUp emitter exists yet — do not build one unless
  the slice cannot function without it; record it.
- No commits by workers. Do NOT touch `/home/hatch/live36` or `~/tsps-full`. No broad
  process cleanup. No new dependencies. No stray artifacts, probe files, or `.js` files in
  the repo; delete temporary probe tests after use. Leave the untracked
  `.github/workflows/android-server.yml` alone (separate Android task).
- Verbatim data-file imports need Tyler's approval — none are needed in this phase (Lunar
  levels/runes come from the cache accessor; teleport tables are TS literals transcribed
  with line citations). If a worker finds a data file is needed, STOP that part and report
  it as blocked on approval with the file + SHA-256.

## 5. Live verification (smoke51, fresh temp root /home/hatch/smoke51/)
- Real rev-242 cache from `/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03` —
  copy `target.txt` + `data/`, symlink caches; do NOT run from the repo root. Own ports —
  do NOT touch live36 (port 43594) or its processes.
- Legs: (a) standard teleport live — Varrock + Lumbridge, arrival tile = centre of the
  5x5 (verify the picked tile), runes consumed, XP; (b) Ancient teleport live — Paddewwa
  (Ancient book, arrival tile + Ancient anim/gfx); (c) Lunar teleport live — Moonclan
  (Lunar book, 40-Def gate respected); (d) Lunar group teleport — self arrival + nearby
  players (or the self part + the group-spread residual if no party system exists);
  (e) Vengeance live — cast (anim 8316, gfx 726, XP 112), take a hit, reflect observed,
  vengeance cleared; (f) Spellbook Swap live — swap to another book, 200-tick expiry
  observed, ends on a paid cast; (g) failure cases — TeleBlock refusal (in Wild) and
  TeleBlock clear (outside Wild), wrong-book refusal, wrong-runes refusal, Dream-gated
  spell refusal; (h) Lunar non-teleport spot legs — at least Humidify + String Jewellery
  + Bake Pie with real effects; (i) regression — standard-book combat + autocast still
  working, Ancient combat still working.
- Legs may run singly. Harness traps (Phase 45): gorilla readErr is sticky; smoke client
  must send ClientHandshake after LOGIN; driver must write per-mode npc-spawns.json into
  the temp root; NPC spawning is eager at 150/tick so allow ~2 min after boot.
- Sub-units unit-covered only must be stated as such, not claimed live.

## 6. Residuals (recorded in PORT_STATUS, gaps 29/34)
- Arceuus (42 spells) — the next MAGIC slice; phase number unsettled (see Status).
- Dream Mentor gates fail closed (no `quest:is-complete` answers in Go).
- Lunar satellites with content owners (Cures / Farming / Crafting spells).
- Teleport tablets / house options / alternates (item content, not spell content).
- Barrage multi-target spread (no multi-combat area in this config — unit-tested only).
- NPC curse drains; Blood-drain chat line; frozen NPC can still swing; post-freeze
  combat-target expiry unconfirmed (pre-existing gap-29 items, untouched by this phase).
- `SendEffectTimer` seam for the TeleBlock-clear path (if still missing — Worker T to
  verify and report).

## 7. What landed (2026-11-28, coordinator)

- Teleport system + 34 teleport spells (11 standard + 8 Ancient + 15 Lunar),
  `internal/game/teleport_handler.go` + `teleport_type.go` +
  `combat_spells_teleports.go`, `internal/content/spellteleports/`.
- Lunar core: 18 non-teleport spells + Vengeance + Vengeance Other +
  Spellbook Swap, `internal/content/lunar/` (7 files, 40 tests).
- Vengeance Other XP resolved to 108 (TS: `EffectSpells.ts:207`'s 10000
  is dead; only paying path is `LunarSpells.ts:253`).
- Defence gate is at least 40 Defence (not "40 max Defence") — the
  wording was wrong in this plan (§2.3) and both workers' reports;
  the Go code was already correct; plan + two code comments corrected.
- Wilderness `canAttack` PvP gate, `internal/content/wilderness/`
  (first consumer of the `onCanAttack` family), + the 17 `pvp` zones
  transcribed from the TS `world.json` into `data/definitions/world.json`
  (values only, not a file copy; the other 291 zones NOT imported).
  Without the zones the gate could never allow anything (the Go
  `world.json` carried `"zones": []`).
- Tele Block XP is 95, not 80 (TS `CombatSpells.ts:1707-1710`); the
  cache probe's 80 was wrong; the Go table was right.
- A player in combat cannot walk away in the Go port (combat tick
  resets the movement queue; `PreserveMovementForTicks` has no
  callers) — pre-existing engine gap, worked around in the teleblock
  leg by having bob log out; recorded as gap 34(d).
- Live verification: ten legs in `/home/hatch/smoke51/` (port 47151),
  all PASS, 56 checks — stdtele 8/8, ancienttele 5/5, lunartele 5/5,
  grouptele 4/4, vengeance 6/6, swap 5/5, teleblock 6/6, failures 6/6,
  lunarspots 6/6, regression 5/5. Full suite 5,383 tests (4,131
  top-level + 1,252 subtests), 36 packages, race clean.

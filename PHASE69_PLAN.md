# Phase 69 plan — food eating + hardening

Status: IN PROGRESS (2026-12-07). Parent HEAD `1fcec09`
(Phase 68: quest foundation + Doric's Quest, 6,872 tests,
56 packages). Tyler picked this phase 2026-12-07
("C — Food eating + hardening").

## 1. Scope

Two halves. **A) Consumables:** players cannot eat or drink
at all today (gap 50(g), found live in Phase 67). Port the
Food and Potions entry plugins in full, plus the two shared
modules they stand on (ConsumableEffects, BlightedItems
predicates), the DragonfireProtection module antifire
potions write to, and the Dragons NPC combat method that
makes dragonfire protection observable. **B) Hardening:**
five grounded fixes (combat walk-away, corrupt-save
diagnostics, Slayer toggle persistence, Sailing test
isolation, float-truncation epsilons), each with a
regression test.

Upstream sources (commit bfd81e3, read-only):

- `plugins/items/Food.plugin.js` (424 lines) +
  `plugins/items/data/food.json` (21,167 B, SHA-256
  `c1398cdde601feb5aa89dbb8f877360817c8c71905bd4649c023387ef3250d15`,
  248 foods): name/id-keyed foods, multi-bite + leftovers,
  eat/combo timers, heal forms (number, {min,max},
  {flat,percent}, lowestOf, anglerfish), overheal rules,
  stat effects, kebab outcomes, hunter-meat delayed heals,
  food-eaten counter (varp 4518).
- `plugins/items/Potions.plugin.js` (2,440 lines) +
  `plugins/items/data/potion-drink-lines.json` (3,542 B,
  44 lines): 103 dose-chain registrations (ales, teas,
  house ales, mature brews, combat/skill potions, prayer
  restores, brews, energy/stamina, antipoison/anti-venom,
  antifire, 27 barbarian mixes, moonlight, 8 divines,
  Overload (+), ancient/forgotten brews, menaphite remedy,
  Relicym's balm, 24 CoX gourds), drink flow with vial
  smash + dose lines, pour/decant + Empty, health-orb
  cure, Lunar potion shares, content registration seams,
  and the timed-effects machinery (stamina, divine,
  overload, menaphite, prayer regeneration, prayer
  enhance, boost decay with Preserve, offline pause).
- `plugins/items/ConsumableEffects.js` (90 lines): the
  shared primitives (boost/lower/restore formulas,
  curePoison conversion, run-energy restore).
- `plugins/items/BlightedItems.js` (37 lines): the
  name-based blighted predicate + allowed-places rule the
  food/potion refusals call.
- `plugins/combat/DragonfireProtection.js` (253 lines):
  protection tiers, expiry/warning messages, chromatic
  dragonfire damage resolution.
- `plugins/npcs/Dragons.plugin.js` (182 lines): the
  dragon NPC combat method (melee + dragonfire breath;
  brutal/metallic long-range variants).
- Core: `Player.processStatRestoration`
  (Player.ts:586-645) — **missing in Go** (see §2.1);
  `Combat.getFireImmunityTimer` (SecondsTimer, persisted
  as secondsRemaining) — **missing in Go** (see §2.2);
  `PacketSender.sendRunEnergy` status modifiers — the
  status-modifier registry is **missing in Go** (§2.3);
  `PlayerHitSounds.plugin.js` (divine shock hurt voice).

Data handling: **no verbatim imports.** food.json and
potion-drink-lines.json are transcribed by generator
(Phase 62 precedent: `//go:generate` generator in the
package, SHA-256 verified at generation, round-trip
tests). Potion dose-chain item ids are generated from
`ItemIdentifiers.ts` (key → id + expected cache name)
with a seed-cache name round-trip test. Everything else
is transcribed with line citations.

### 1.6 Scope boundary

In scope, in full: Food (248 foods), Potions (all 103
registrations + drink/pour/empty/orb/share/register
seams + all timed processors), ConsumableEffects,
BlightedItems predicates, DragonfireProtection, Dragons
combat method, the core stat-restoration cycle, the fire
immunity timer, the run-energy status-modifier registry,
and hardening B1–B5. Content rows +3 (Food, Potions,
Dragons) → 56 of 577.

Out of scope (named residuals, gap 52):

- ChuggingBarrel, BlightedItems/BlightedSpellSacks entry
  plugins, RockCake, PhoenixNecklace, BottomlessMilkBucket
  (separate entry plugins; the blighted *predicates* are
  ported because food/potion refusals need them).
- CameraShake entry plugin (the settings-row lock
  handler); the keg-sway shake gate (atmospheric master
  varbit 16110) is implemented inline in Potions.
- Nightmare Zone Overload (11730–11733) — TS assigns it
  to NightmareZone.plugin.js, not Potions.
- Relicym's balm disease model (TS drinks it for no
  effect outside the Nightmare parasite; the parasite
  orb-eligibility emit fires unanswered).
- Unanswered-by-design emits whose consumers are
  unported content: `potions:area` (Chambers of Xeric /
  vampyrium area owners — gourd and vampyrium potions
  refuse outside, fail-closed as TS does without the
  area plugins), `potions:stamina-effect` (ring of
  endurance), `skillcape:has-perk` (SkillCapes),
  `stats:boost-decay` / `stats:boost-held` (Rogues' Den /
  saturated heart), `stats:natural-restore` /
  `stats:hitpoints-regen` (area/gear owners),
  `combat:status-apply` / `combat:dragonfire-breath`
  (relic immunity / dragonfire shield charging),
  `potions:validate-drink` (content unlocks),
  `poison:cure-from-orb` fallback consumers.
- Bot-node food exports (`isFoodItem` etc. are exported
  from the Go package for parity; player bots are
  unported).
- `sendEffectTimer` — TS's is a no-op stub
  (PacketSender.ts:1091); no Go seam is added.

## 2. Grounding findings (2026-12-07)

### 2.1 Core stat restoration is missing in Go

TS `Player.process` runs, after prayer drain and only
when HP > 0: lowered stats (≠ HP/Prayer) +1 per 100
ticks toward the resting level; Rapid Restore adds its
own +1/100 ticks from switch-on; `stats:natural-restore`
can pause the non-HP part; HP +1 per 100 ticks (50 with
Rapid Heal or the `stats:hitpoints-regen` gear answer,
amount from the same answer); HP above base −1 per 100
ticks (not for bots); Rapid Heal toggle restarts the HP
countdown; restore-timer script 4517 every 25 ticks +
`stats:restore-timer-sent`; Rapid Restore start/stop
sends script 4517 (1,100,100)/(1,0,0). Go
`Player.Process` (player.go:1020) has none of it — no HP
regen, no drained-stat restore, no overheal decay. This
phase adds `internal/game/stat_restore.go` mirroring TS
order (after `ProcessDrain`, HP > 0 guard), with player
fields initialised to -1 as TS (Player.ts:105-109) and
`onEquipmentChanged` clearing the regen cache
(Player.ts:661-664). Payload types live in `game`
(`NaturalRestoreRequest`, `HitpointsRegenRequest`,
`RestoreTimerSentEvent`) so Potions can answer
`stats:restore-timer-sent` with the boost-drain timer.

### 2.2 Fire immunity timer is missing in Go

TS `Combat.getFireImmunityTimer()` is a wall-clock
SecondsTimer, persisted via PlayerSave as
secondsRemaining (offline time does not consume it).
Go has the `secondsTimer` type and the NPC poison timer
but no fire timer. Add `fireImmunityTimer` to Combat +
`FireImmunityTimer()` accessor + persist field
(mirroring the PoisonClock persistence pattern).
DragonfireProtection's wall-clock `endsAt` is *not*
persisted in TS either — the tier attribute is, and
`normalizeState` rebuilds the state from the fire timer
after relogin. Ported faithfully.

### 2.3 Run-energy status modifiers are missing in Go

TS `PacketSender.sendRunEnergy` applies
`registerRunEnergyStatusModifier` answers
(`staminaTicks`/`staminaMultiplier`) before encoding;
only `staminaTicks` reaches the packet. Go has drain +
restore modifier registries but no status registry, and
every send passes staminaTicks 0. Add the registry
(`game.RunEnergyStatus`, `Player.StaminaTicks()`),
`Api.RegisterRunEnergyStatusModifier`, and route the
Process restore send + content `restoreRunEnergy`
through it. Stamina's drain cut uses the existing drain
modifier (`floor(amount*0.3)` while active).

### 2.4 B1 — combat walk-away (gap 34(d))

Root cause: TS `walk()` (NetworkBuilder.ts:1739-1752)
steers a boat helm, then calls `player.getCombat().reset()`,
then requests the walk. Go's walk hook
(cmd/server/server.go:1323) explicitly omits the combat
reset. Fix: `pl.GetCombat().Reset()` after the
`SteerToward` check, before `RequestWalk`. Go
`Combat.Reset` (combat.go:894) already mirrors TS
(ClearInteraction + queue.Reset(true)); the combat tick
stops resetting the queue once the interaction is gone,
and the NPC keeps its target and pursues. Regression
test at the hook level + live leg.

### 2.5 B2 — corrupt-save diagnostics + level-from-XP

Go `JSONFileStore.Load` already returns errors naming
the file ("persist: parsing save %s: %w"), but the three
load sites in `Authenticate` (login.go:373/381/397)
discard them. TS logs the main-load failure
(`console.error('[login] failed to load …', error)`,
NetworkBuilder.ts:1486-1498) and fails with code 8; the
alt-character load catch is silent. Fix: `LoginDeps`
gains a `Logger *log.Logger` (nil → `log.Default()`);
the three load sites log username + error before
failing with code 8 (client-visible behavior unchanged).
Level-from-XP: TS `SkillManager.setSkills` recomputes
maxLevel upward from XP and preserves current level raw
(HP floors apply); Go `SetSkills` (skills.go:1347)
already mirrors this exactly, and `MaxLevel` applies
the XP floor at read time. So the editor observation
(XP 5000, level stayed 1) is TS-faithful: max becomes
17, current stays 1 until natural restoration (now
ported) ticks it up. Deliverable: a pinning regression
test + this statement; no behavior change.

### 2.6 B3 — Slayer toggle varbits (gap 37(m))

Go `save()` (slayer/state.go:419-448) stores the three
toggle varbits by numeric id in the flat snapshot map;
`restore()` sends everything via `setVarp`. TS
State.Slayer.js stores `{<varpId>: v, …, varbits:
{<name>: v}}` and restores varbits via `sendVarbit`.
Fix: save writes the TS shape (varbits sub-map keyed by
name); restore sends numeric keys via setVarp and the
sub-map via setVarbit. Legacy repair: a numeric key
equal to one of the three toggle varbit ids (and not a
persisted varp id) restores via setVarbit, repairing
existing saves. Regression test: toggle → save →
restore → varbit set, no phantom varp.

### 2.7 B4 — Sailing test isolation

`trialScoreboardRecord` writes through
`s.trialState.scoreFile`, defaulting to the tracked
relative path `data/saves/barracuda-trials.json`
(trials.go:174). Only `TestTrialScoreboardPersistence`
overrides it; completions in other trial tests churn
the fixture. Fix: `newSailingTestWorld`
(panel_test.go:105) points `scoreFile` at a
`t.TempDir()` file for every sailing test world.
Verified by `git status` clean after the suite.

### 2.8 B5 — float-truncation epsilons (gap 36(m))

Sites: prayer/bury.go:129, woodcutting/infernalaxe.go:200,
enttrunk.go:353, thickvines.go:417 — plus the same
class at woodcutting.go chopSuccess (`int(xp)` on a
float product), included and stated. Fix form mirrors
Phase 53 Firemaking: `int(math.Floor(x*mult + 1e-6))`
(TS SkillManager.ts:145-147). Regression cases:
400×1.025 = 409.999… → 409 without, 410 with. Bury:
crafted scale at the `award` unit (xpTenths 1600,
scale 1.025 → 164 vs 163; measured 2026-12-08: the
undershoot is magnitude-dependent — 80×1.025 and
4000×1.025 round exact, 200/400/800/1600×1.025
undershoot). Infernal axe: request XP
800 with multiplier 1.025 → 410 vs 409. Enttrunk/
thickvines: current table inputs (25 XP, 2 XP, full-set
1.025) never undershoot, so the two sites share a
`lumberjackXP` helper pinned by unit tests
(80×1.025 → 82, 400×1.025 → 410); stated plainly.
chopSuccess: `int(math.Floor(xp + 1e-6))` with a helper
test on the integral-undershoot case.

### 2.9 Consumables seams (all confirmed present)

FOOD/KARAMBWAN/POTION/STUN timer keys; `Combat.DelayAttack`;
`PoisonClock.Start/SecondsRemaining/ProtectBriefly`;
`SkillManager.Increase/DecreaseCurrentLevel`,
`RestingLevel`, `SetCurrentLevels`; `AddRunEnergyUnits`;
drain/restore modifier registries; `HitDamage.OnApplied`
+ `AddPendingDamage`; `PrayerActive`; `World.ProcessCycle`
via `api.Core().Cycle()`; `OnItemFirstAction` (bury
precedent), plain `OnItemAction` with manual option
check (sailing drink precedent); `OnItemOnItem` with
noted filter; `OnInterfaceActionButton` by component id
(`GetComponentId("orbs:healthbutton")`); cache
`GetEnumValues` (dose enum 5583), `GetVarbitId` by name,
`GetNpcNames` (dragon families), `GetObjNames`;
`RegisterNpcCombatMethodProvider` + `BaseCombatMethod`
+ `NewPendingHitConfig` + `ArrivalCycles`/`TicksToLand`
+ `CreateProjectile`; session assertions for varbit
read/send, client script, interface removal, camera
shake/reset; `game.SendVarbit`; Lunar's
`PotionShareRequest` already emitted and waiting.
Missing and added by this phase: §2.1–2.3, fire timer,
`Player.SetHitpoints` equivalent is
`Skills().SetCurrentLevel(SkillHitpoints, …)` (existing
precedent, no new API).

Wall-clock: TS timed effects run on `Date.now()` ms
with offline pause via persisted `potions:paused-at`.
Go mirrors with an injectable `now()` (ms) on the
potions shared state; state attributes are JSON-shaped
maps with tolerant numeric reads (Slayer snapshot
precedent), written back on mutation (TS mutates live
objects; Go must re-set).

## 3. Implementation slices

1. **Hardening** B4, B5, B3, B2, B1 — each fix +
   regression test, package tests green per slice.
2. **Core**: stat restoration + payloads; run-energy
   status registry; fire immunity timer + persistence.
3. **Shared consumable layer**: ConsumableEffects
   primitives, blighted predicates, dragonfire package
   (`internal/content/dragonfire`).
4. **Food**: generator + table, index build at
   LoadFromCache (name→sorted ids scan, notes/
   placeholders excluded), eat handler, delayed heals,
   counter, events (`food:eaten`, `food:delayed-heal`,
   `food:area` typed payloads).
5. **Potions**: id generator, registry + effect ops +
   named specials, drink flow, timed processors, boost
   decay + Preserve + drain-timer script 4518, pour/
   empty/orb/share/register seams, pause/resume.
6. **Dragons**: method + provider registration, family
   id resolution at LoadFromCache.
7. **Wiring**: blank imports + `installConsumablesTables`
   / dragons wiring in cmd/server; LoginDeps logger.

## 4. Live legs (smoke69, port 47169, fresh server per leg)

Harness copied from smoke68 (main.go/modes.go/protocol);
real 30,827 spawns; cache
`/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03`;
`::item` supplies (owner rights); late-NPC legs wait
~150 s for the spawn drain.

- **eat**: damage taken from goblin 3036 (3185,3244),
  eat shark → +20 HP, item consumed; immediate second
  eat blocked (FOOD timer); eat after delay works;
  eating in combat works; full-HP eat consumes with no
  heal line.
- **combo**: shark + karambwan same tick → both eaten
  (+20/+18), attack delay 2 vs 3 observed via hit
  timing where measurable, else unit-pinned.
- **drink**: super combat → Attack/Strength/Defence
  boosted by table amounts, dose (4)→(3), drink to
  empty → vial; prayer potion restores drained Prayer;
  stamina drink → run-energy packet carries stamina
  ticks and drain slows.
- **walkaway** (B1): engage goblin, walk away → player
  moves, goblin pursues.
- **corrupt** (B2): corrupt character JSON seeded →
  login code 8 + server log names the file + parse
  error.
- **slayer** (B3): toggle set → logout → save JSON
  carries the `varbits` sub-map → login → varbit resent
  (no phantom varp).
- **restore**: boost decays after the 60 s cycle;
  drained stat restores +1; HP regen +1; overheal
  decays (anglerfish/saradomin brew path).
- **dragonfire**: `::npc` green dragon — breaths land
  unprotected; super antifire → breaths 0 with the
  super message; antifire → breaths reduced with the
  antifire message; melee unaffected.
- **regression**: login, move, goblin kill, quest list
  opens.

## 5. Verification

Per slice: package tests. Final: `go build ./...`,
`go vet ./...`, `gofmt -l .` clean, `CGO_ENABLED=0 go
build`, one serialized verbose suite counted from the
log, full race run (`-race -p 1 -timeout 60m`,
GOTMPDIR=/home/hatch/.gotmp, log under ~/workspace/),
`git status` clean after the suite (B4 proof).
PORT_STATUS.md: close gaps 50(g), 34(d), 36(m), 37(m);
new gap 52 for residuals; content rows 53 → 56.
Local commit only: "Phase 69: food eating + hardening
(<N> tests)". Parent pushes/archives.

## 6. Completion

Landed in full as scoped (§1.6): Food (248 foods),
Potions (all 103 registrations; boot registers 485
potion entries in 169 groups), ConsumableEffects,
BlightedItems predicates, DragonfireProtection,
Dragons, the core stat-restoration cycle, the fire
immunity timer, the run-energy status-modifier
registry, and hardening B1–B5. Content rows
53 → 56 of 577 (Food + Potions + Dragons). New hub
families `onCanEat` / `onCanDrink` (78/108 firable,
`Api.On*` 82). No verbatim imports: food.json
(SHA-256 `c1398cdd…`) and potion-drink-lines.json
(`3a51e531…`) transcribed by SHA-pinned generators
with round-trip tests; potion ids generated from
ItemIdentifiers with seed-cache name round-trips.
Residuals: gap 52 (unported entry plugins, NMZ
Overload, Relicym disease model, unanswered-by-
design emits, `sendEffectTimer` no seam).

Hardening outcomes: B1 — walk hook resets combat
(TS `NetworkBuilder.walk`); the live leg exposed a
second defect in the same class: NPC pursuit used a
nearest-ring-tile destination that could pick a
diagonal corner the NPC cannot attack from,
stalling pursuit until combat gave up.
`naiveEntityDestination` now ports TS's shape-aware
edge destination (PathFinder.ts:367-410) and pursuit
uses `setPursuitCheckpoint` (replace-per-cycle,
MovementQueue.ts:321-330); pinned by
`TestNPCPursuesPlayerWhoWalksAway` +
`TestNaiveEntityDestinationEdgeTiles`. B2 — login
load sites log `[login] failed to load <name>: <err>`
before failing code 8 (client behavior unchanged);
level-from-XP pinned TS-identical (XP 5000 → base
20, current preserved — §2.5's "17" was wrong; the
test pins 20). B3 — TS snapshot shape + legacy
flat-snapshot repair. B4 — trial score file in
`t.TempDir()`; suite leaves the tree clean. B5 —
+1e-6 epsilons at bury/infernal/enttrunk/
thickvines/chop via shared `xpWhole`; the
undershoot is magnitude-dependent (80×1.025 is
exact; 200/400/800/1600×1.025 undershoot), measured
and pinned per site.

Live verification (smoke69, port 47169, fresh
server per leg): 9 of 9 legs PASS, 70 checks —
eat 15/15, combo 9/9, drink 17/17, walkaway 4/4,
corrupt 1/1 (+ log diagnostic), slayer 5/5,
restore 8/8, dragonfire 7/7, regression 4/4.
Harness-side failures fixed along the way: eat/
drink/restore timer spacing, the slayer leg's
developer-rights seed, and a rotated NPC
walk-direction decode in the smoke recorder
(clientDirection inverse) that made westward
pursuit read as eastward wandering. Unit-covered
only: divine/overload/menaphite lifecycles,
pour/decant, shares, keg smash, blighted
refusals, brutal/metallic breaths. The eat leg
seeds HP 50 directly rather than taking goblin
damage first (equivalent proof: table heal, delay,
combat eat, full-HP behavior); the regression leg
proves the quest runtime answers via `::quest`
rather than reopening list 399 (live-verified in
Phase 68).

Verification: `go build ./...`, `go vet ./...`,
`gofmt -l .`, `CGO_ENABLED=0 go build ./...` clean.
Serialized verbose suite: all 59 packages pass,
6,936 test cases (5,615 top-level + 1,321
subtests, 0 failures, 0 skips; +64 top-level over
Phase 68; one run interrupted by a runtime restart
at 37/59 and re-run in full). Race run clean
(exit 0, 59/59 ok, 0 DATA RACE warnings).
`git status`
clean after the suite except parked
`GATEWAY_SURVEY.md` (B4 proof).
Commit: "Phase 69: food eating + hardening
(6936 tests)" (local only; parent pushes/archives).

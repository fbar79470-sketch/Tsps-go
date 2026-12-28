# Phase 65: monsters-complete.json import — plan

Tyler approved this verbatim import on 2026-12-05 (tapped
"Approve the monsters import"). The file is
`monsters-complete.json`, SHA-256
`369d4f99adfa0a1760b282f7efff98678ed542626cff6330e43161c964fd996a`,
verified against the upstream copy at
`~/tsps-bfd81e3/server/data/definitions/monsters-complete.json`
(4,126,441 bytes) before copying. Working at HEAD `07a707c`
(Phase 64 Prayer cluster, 6,690 tests, 51 packages).

## 1. Grounding

### 1.1 The file and how TS consumes it

`monsters-complete.json` is the osrsreboxed monster dump: a
JSON object keyed by NPC id string, 3,889 entries. Each entry
carries name, examine, combat_level, size, hitpoints, max_hit,
attack_type (list), attack_speed, aggressive, poisonous,
venomous, immune_poison/venom, attributes (e.g. `["demon"]`,
`["spectral","undead"]`), category, slayer_monster,
slayer_level, slayer_xp, slayer_masters, the five combat
levels, attack bonuses, defence bonuses (incl. the three
ranged splits), and elemental weakness type/percent.

TS consumes it in exactly one place:
`NpcDefinitionLoader.ts`. `fromMonsterDump` (lines 208–259)
translates one entry into `CombatStats`; `load()` (lines
301–493) reads the file optionally and applies each entry
**name-guarded** (`normalizeName(stat.name) ===
normalizeName(cached.name)`), with `?? existing` fallbacks per
field. TS's own comment: "Combat stats, including aggression,
come straight from the vendored dump. Animations are not in it
and keep coming from the files below." The demon flag is
`attributes.includes("demon")` (line 230); the Slayer level is
`slayer_monster === true && slayer_level > 0 ? slayer_level :
undefined`. Status immunities (immune_poison/venom,
freeze_resistance) come from a **different** file
(`npc-status-immunities.json`), not from the dump.

### 1.2 What Go already has (the loader is already ported)

`internal/definition/npc.go` already contains the full port:

- `fromMonsterDump` (line 658) — the TS translation, pointer
  fields nil where the dump has no usable value.
- `loadNpcDefinitions` (line 1180) — reads
  `monsters-complete.json` optionally from the definitions
  directory; when absent it logs "monsters-complete.json
  missing - NPC combat stats will fall back to defaults".
- The application loop (~line 1566) — name-guarded, builds an
  `npcOverlay` per matched id (stats slots 0–4 levels, 5/7/9
  attack bonuses, 10–14 defence bonuses, ranged light/heavy,
  weakness, examine, hitpoints, attackSpeed, maxHit,
  aggressive, poisonous, venomous, demon, members, attackType,
  attackStyle, slayerLevel, attributes), counted as
  applied/mismatched.
- `overlay.apply` (~line 536) — pointer fields override when
  non-nil; the booleans and attackType always apply, matching
  TS (`fromMonsterDump` always produces them).

So the import itself is: copy the file into
`data/definitions/` and the existing machinery applies it.
What is missing today is only the file. Without it, every NPC
definition is cache hydration (name, size, attackable,
combatLevel, cache hitpoints, cache stat levels 0–4) over
`newDefaultNpcDefinition` (maxHit 1, attackSpeed 4, melee,
bonuses 0, aggressive/demon/poisonous false, slayerLevel 0,
attributes empty).

Existing tests cover the machinery with fixtures
(`loader_test.go`: missing-file warning, malformed-file
failure; `npc_test.go`: fixture application). No test loads
the real file today.

### 1.3 The three named consumers

**(a) Demon flag (gap 46(e)).** Two production consumers read
`NpcDefinition.IsDemon()`:

- Demonbane gate: `combat_spells_arceuus.go`
  `CanCastOnTarget` refuses a non-demon target with "This
  spell only affects demons." In Phase 63 live verification,
  demonbane refused the imp because no definition carried the
  flag. The dump flags 199 entries as demon, including Imp
  3134.
- Ward of Arceuus: `combat_factory.go` reduces a demon NPC's
  damage against a warded player by a tenth
  (`damage -= damage / 10`). Never triggers today.

**(b) Slayer levels (gap 37(n)).** Phase 54 transcribed a
317-row table (`internal/content/slayer/levels.go`: every
monster with `slayer_monster=true` and `slayer_level > 1`)
because the store reported 0. `slayer/data.go`'s
`npcSlayerLevel` reads the store seam first
(`SetNpcSlayerLevel`, installed by
`cmd/server/slayerwiring.go`) and falls back to the table.
Diffed 2026-12-06: **all 317 transcribed rows match the dump
exactly, and the dump has no level>1 row the table lacks.**
The one open question is the name guard: an id whose dump
name does not normalize-match the rev-242 cache name is
dropped by the loader, and the store would still report 0 —
the table fallback covers exactly that case.

**(c) Ferocious barbarian spirit 5566 (gap 47(d)).** The
spirit has no `npc-combat-defs.json` row (that file carries
animations only in any case), so it fights on defaults
(maxHit 1, HP from cache). The dump entry: "Ferocious
barbarian spirit", hitpoints 190, max_hit 18, attack_speed 4,
attack_type ["crush"], aggressive true, attributes
["spectral"], combat_level 166.

### 1.4 Other already-ported consumers the import activates

Importing the file also changes values read by systems that
are already ported and already consume definition fields.
This is TS parity (TS applies the same dump the same way),
not new systems, but it is a real behavioral delta and is
stated here plainly rather than left silent:

- Combat core: maxHit, attackSpeed, attackType (pure
  ranged/magic NPCs will attack at range instead of meleeing),
  attack/defence bonuses, hitpoints (dump overrides cache
  where present), stat levels.
- `IsAggressive` → `npc_aggression.go` (the aggression
  driver) and sailing creatures. Aggressive NPCs will
  actually aggro.
- `IsPoisonous`/`IsVenomous` → `poison.go` (NPC poison
  infliction on hit).
- `ElementalWeakness` → lunar `target.go` (Monster Examine
  weakness display).
- Examine text: dump examine overrides the cache Desc where
  present (TS: the dump is the only examine source; Go's
  cache Desc is the fallback).

The `attributes` list itself has no production consumer yet
beyond the derived demon bool; `combat:demonbane-vulnerability`
still has no content writer (gap 46(e) tail). Status
immunities stay absent: `npc-status-immunities.json` is a
separate file, not part of this import, and its loader path
already exists (optional, warns when missing).

## 2. Scope boundary

In scope:

1. Copy `monsters-complete.json` verbatim into
   `data/definitions/` (hash-verified before and after the
   copy), following the Phase 39/50 import precedent
   (npc-combat-defs.json, npc-drops.json): the file lands as
   an asset, cited in PORT_STATUS with size + SHA-256.
2. Prove the existing loader applies the real file correctly
   against the real rev-242 cache: applied/mismatched counts,
   the imp's demon flag, 5566's stats, and Slayer-level
   coverage for all 317 transcribed ids.
3. Reconcile Slayer: the imported file (via the store seam)
   becomes the primary source; `levels.go` stays as the
   name-guard fallback with its header rewritten to say so,
   or is removed if the probe proves every row name-matches
   and the fallback is dead. Behavior must be identical or
   better; whichever is chosen is stated plainly.
4. Fix any loader defect the real file exposes (the machinery
   was ported against fixtures; the real 3,889-entry dump
   against the real cache is new ground).
5. Tests: real-file loader tests (counts + the three named
   consumers' values) in the existing fixture style, plus any
   suite fallout from the stat delta fixed at its root (a
   test encoding "maxHit 1 because the dump is absent" is
   updated to the dump value with a citation; a test encoding
   real behavior that breaks is a bug to fix, not a test to
   edit).
6. Live verification (smoke65): demonbane hits a demon,
   Ward reduction against a demon, the Slayer combat gate on
   a dump-sourced level, the 5566 spirit fighting with dump
   stats, and regression legs (goblin kill + drops, a
   ranged NPC attacking at range).

Out of scope (deferred plainly, not silently ported):

- `npc-status-immunities.json` import (separate file,
  separate approval; poison/venom immunity + freeze
  resistance stay at defaults).
- New consumers of dump fields beyond the ones already wired
  (e.g. a `combat:demonbane-vulnerability` writer, slayer_xp /
  slayer_masters / category readers, members gating). The
  loader stores what TS stores; content that reads more of it
  is future phases.
- Any change to the loader's TS-parity semantics (name guard,
  fallbacks, ResolveAttackType) beyond fixing a demonstrated
  defect.

Content table rows are unchanged (47 of 577): this is an
engine/data phase, not a content row.

## 3. Design

No new design: the loader port already exists. The work is
import + proof + reconciliation + fallout fixes.

1. **Import.** `cp` the upstream file to
   `data/definitions/monsters-complete.json`; `sha256sum`
   both copies and compare; `git status` must show exactly
   one new data file.
2. **Probe.** A temporary `_test.go` in `internal/definition`
   (deleted after use, per the cache-probe technique) loads
   the real definitions dir against the seed cache
   (`/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03`)
   and reports: applied/mismatched counts; `NPC(3134).IsDemon()`;
   `NPC(5566)` hitpoints/maxHit/attackSpeed/attackType/
   aggressive; for each of the 317 levels.go ids,
   `NPC(id).SlayerLevel()` vs the table; demon-flagged count;
   how many NPCs change maxHit/attackType/aggressive vs the
   no-dump baseline. The probe numbers go into §7 and
   PORT_STATUS.
3. **Reconcile.** Based on the probe: if all 317 ids return
   the table value from the store, `levels.go` becomes
   redundant — keep it or remove it? Decision rule: the
   fallback also protects cache-less operation (the store
   returns defaults with no cache, and tests run cache-less);
   removing it would change cache-less Slayer behavior. Keep
   the table as fallback, rewrite its header: primary source
   is now the imported file via the store; the table is the
   cache-less / name-mismatch fallback, values identical
   (diffed). `data.go`'s seam comment updated to match.
4. **Tests.** Add real-file tests to `internal/definition`:
   load `../../data/definitions` with the seed cache behind
   the existing cache-test guard pattern (skip when the seed
   cache is absent, matching how other cache tests behave —
   check the convention in fixtures_test.go first); assert
   applied > 0, imp demon, 5566 stats, banshee 414 → 15,
   goblin 3036 stats sane. Add a slayer test asserting the
   317-row table still agrees with the store when the dump is
   loaded (or, if the probe finds name-mismatch rows, assert
   the fallback covers exactly those).
5. **Fallout.** Run the full suite; triage every failure:
   (i) test asserted the missing-dump default → update to the
   dump value, citing the dump entry; (ii) real behavior
   regression → fix the code; (iii) timing flake → re-run the
   package once (known flakes: TestEngineTicksAtRate, §20
   cmd/server timing tests).
6. **Docs.** PORT_STATUS: phase-65 paragraph; gap 37(n)
   closed (note the import + reconciliation); gap 46(e)
   closed except the `combat:demonbane-vulnerability` writer
   tail, which moves to the new gap; gap 47(d) closed; new
   gap 48 for residuals (name-mismatch drops if any,
   status-immunities still absent, vulnerability writer,
   whatever the probe/live legs surface). Content table
   unchanged at 47 of 577 — say so.

## 4. Slices

1. Import + probe (counts, three consumers, 317-row check).
2. Reconciliation (levels.go header + data.go comment) +
   real-file tests.
3. Full suite triage + race.
4. Live smoke65 legs.
5. Docs + commit.

## 5. Tests and live verification

- `go test -p 1 ./...` serialized verbose to
  `~/workspace/phase65-suite.log`, counted from the log
  (top-level `^--- PASS` + four-space subtests). Baseline:
  6,690 (Phase 64).
- Race: `GOTMPDIR=/home/hatch/.gotmp go test -race -p 1
  -timeout 60m ./...` to `~/workspace/phase65-race.log`; a
  partial log (runtime restart) means re-run.
- `gofmt -l .` clean before committing.
- Live (smoke65, port 47165, fresh server per leg):
  1. **demonbane** (headline): cast a demonbane at an imp —
     must hit (Phase 63 refused it). Also cast at a goblin —
     must still refuse ("This spell only affects demons.").
  2. **ward**: Ward of Arceuus up, take imp hits — damage
     reduced by a tenth vs unwarded (unit-covered already;
     live-check the flag path end to end if the harness can
     observe damage numbers; otherwise pin via the demonbane
     leg + unit test and say so).
  3. **slayer gate**: attack a banshee (414, level 15) below
     Slayer 15 — refused; at/above 15 — allowed. Level now
     sourced from the store/dump.
  4. **spirit**: light a pyre, fight the ferocious spirit
     5566 — HP 190 / max hit 18 behavior (observe a hit > 1
     and HP pool > cache default), crush attacks.
  5. **regression**: goblin 3036 kill + drop roll still
     works; a pure-ranged NPC (from the probe list) attacks
     from range instead of walking into melee.
  Harness notes: waitChat matches ANY past chat — wait for
  the specific new message. Real spawns, not overlays;
  goblin 3036 at (3185,3244). Eager spawn drain ~124 s —
  legs needing late-registered NPCs wait ~150 s. Never touch
  live36 (port 43594).

## 6. Residuals expected

- Name-mismatch drops: some dump entries will not
  name-match the rev-242 cache (the dump is newer than the
  cache); those NPCs keep cache/default stats — TS behaves
  identically. Count them in the probe; list the Slayer-
  relevant ones if any.
- `npc-status-immunities.json` still absent: poison/venom
  immunity and freeze resistance remain defaults (separate
  import decision).
- `combat:demonbane-vulnerability` still has no writer
  (multiplier reads 1).
- Dump fields with no Go consumer yet (slayer_xp,
  slayer_masters, category, members gating beyond the stored
  bool) stay stored-but-unread, as in TS where content reads
  them piecemeal.

## 7. Completion status

DONE (2026-12-06). Import verified: the upstream file's
SHA-256 matched Tyler's approved hash before copying, the
copy in `data/definitions/` matches after, and
`TestMonstersCompleteImportHash` pins both hash and size
(4,126,441 bytes). The pre-existing loader applied the
real file with no defects found: boot logs
`configured stats applied=3889, mismatched=0` — every
dump entry name-matches the rev-242 cache, so there are
no name-guard drops to reconcile around.

Verification (this session):

- `go build ./...`, `go vet ./...`, `gofmt -l .`,
  `CGO_ENABLED=0 go build ./...`: clean.
- Suite: 6,696 passing (5,386 top-level + 1,310
  subtests), 51 packages, 0 failures — counted from
  `~/workspace/phase65-suite.log` (the first run was
  lost to a runtime restart at 30/51 and re-run clean).
  +6 over Phase 64's 6,690: the six real-file tests in
  `internal/definition/monsters_import_test.go`. No
  fallout: the dump-wide stat delta broke no test.
- Race: clean (exit 0, 51/51 ok, 0 DATA RACE;
  `~/workspace/phase65-race.log`).
- Live (smoke65, port 47165, fresh server per leg):
  **5/5 legs PASS, 31 checks, 0 failures.**
  - demonbane 6/6 — goblin refused; imp takes an
    8-damage Inferior Demonbane hit, no refusal, fire
    runes spent (Phase 63 refused this imp).
  - ward 5/5 — black demon hits land unwarded; warded
    hits cap at 15 (16 − 16/10) across 9 landed hits.
    The unwarded sample max was 12, so the live evidence
    is the cap holding across landed volume; the exact
    tenth math is unit-pinned (Phase 63 tests).
  - slayer 5/5 — banshee gate refuses below Slayer 15
    (exact message, no damage through); hits land at
    15 on the dump-sourced level.
  - spirit 9/9 — pyre flow; spirit hits the player for
    11 (18 in the first run) vs the old default max 1;
    survives 60+ damage; dies at exactly 190 cumulative
    damage (dump HP 190).
  - regression 6/6 — goblin dies to Wind Strike at its
    dump 5 HP, Magic XP gained; dagannoth launches NPC
    projectiles and hits from range (tile distance 4).
- No live-found server bugs. Two corrected leg premises
  (server correct throughout): the spirit's dump DPS
  kills an unprotected player mid-grind (leg takes the
  proof hit, then prays Protect from Melee); the
  dagannoth room's melee neighbours (973/974/975) win
  the single-combat slot if left to aggro first (leg
  attacks the tracked ranged dagannoth first, then
  steps back — an early leg version measured the melee
  neighbour's hits and saw 0 projectiles).

Scope as implemented: the verbatim import + proof +
reconciliation, exactly §2. Slayer reconciliation:
store primary, `levels.go` kept as the cache-less
fallback (header rewritten; all 317 values identical,
diffed and test-pinned). No new systems wired beyond
the three named consumers; the broader stat delta
(aggression, poison/venom, attack types, examine,
weakness) flows through consumers that were already
ported and already read definition fields — TS parity,
stated in §1.4 and PORT_STATUS gap 48(d).

Residuals: PORT_STATUS gap 48 (status-immunities file
still absent; `combat:demonbane-vulnerability` writer
missing; slayer_xp/masters/category unread; delta
sampled live, not leg-verified per NPC). Gaps 37(n),
46(e), 47(d) CLOSED. Content rows unchanged: 47 of
577.

Commit: local only, parent pushes + archives.

# Phase 73 — Combat hardening

Tyler approved 2026-12-09 after the combat-residuals list. HEAD at
dispatch: 9c066d5 (Phase 72b, 7,114 tests). Two commits: engine
fixes, then PvP live verification (folded into commit 1's legs if
commit 2 would otherwise be empty).

Grounding ran 2026-12-09/10 against ~/tsps-bfd81e3 + PORT_STATUS
gaps 34/35(n)/45/46/54/56. Headline: most of the "residuals" are
narrower than the gap entries suggest — the barrage engine and the
freeze behavior already match TS; the real defects are zone data,
a missing NPC drain surface, a discarded delay parameter, and a
player route-destination divergence.

## (a) Barrage multi-target spread

TS (MagicCombatMethod.ts:145-180, CombatFactory.ts:699-702,
878-918): all 8 Ancient area spells (Bursts + Barrages, radius 1)
spread when the primary hit is accurate and areaAttackSpreads
(always-multi NPC either side, or primary target in multi).
Secondaries: same-kind pool (player primary → players, NPC primary
→ NPCs), Chebyshev ≤ radius from primary's SW tile, same plane,
candidate itself in multi, per-target independent accuracy/damage
rolls + onHitCalc effects at cast tick, no cap, no after-hit
presentation. Base XP once per cast keyed to primary; per-damage
XP per hit. Blood spells send one drain line per cast.

Go state: Hits() secondaries, CanAttackSecondaryTarget,
SpellAreaTargets wiring, multi source — all present and unit-tested
(combat_magic.go:82-127, combatwiring.go:433-478). Divergences:
1. **Zone data (blocker):** world.json has 17 zones / 6 multi vs
   TS 308 / 270. Spread is unreachable outside Wilderness caves.
2. Candidate pool scans both kinds (combatwiring.go:466-477).
3. Ancient-book gate missing (radius > 0 alone spreads).
4. Burst hit delay uses SW-tile distance; TS uses edge distance
   below level 86.
5. Blood drain line missing (combat_magic.go:126).

Fix:
- world.json: transcribe TS's multi-combat zones into Go's file
  (keep 17 pvp zones; dedupe 6 overlaps merging tags). Generator
  + hash-pin round-trip test per Phase 51/62 transcription
  precedent (values transcribed, no file copied). Check what Go
  reads from zone tags before deciding on f2p/duel-tagged zones.
- combatwiring.go SpellAreaTargets: same-kind filter.
- combat_magic.go: Ancient-book gate via spellbookOfSpell;
  magicHitDelay barrage = radius > 0 && level ≥ 86 (ancientSpellDefOf),
  Bursts use EdgeDistance; blood line via SendTypedMessage.
- Tests: extend TestAncientBarrageMultiTarget (splash→1 hit,
  diagonal in / dx=2 out / z+1 out, single-zone candidate excluded,
  no cap at 10, ice freeze on secondaries, blood heal sum + line,
  base XP once, Burst vs Barrage delay vs 2×2). Wiring test for
  same-kind pool. Zone loader test: multi count + spot tiles
  (Falador multi, Lumbridge single).

## (b) NPC curse drains + Shadow spells

TS (StandardCurses.plugin.js:2-76, CombatSpells.ts:336-373,
366-373, NPC.ts:567-663): curses drain Attack/Strength/Defence
5%/10% of current (floored); no reapply while below base (cast-time
gate refuses with weakened/immune lines); Shadow Rush/Burst 10%,
Blitz/Barrage 15% Attack drain on NPCs, same guard, no cast gate;
god spells Claws→Defence / Flames→Magic 1+floor(5%), player casters
only. NPC model: per-instance drainedLevels {level, cycle anchor},
base = def stat + boost, preview clamp [min(base,minimum), base],
immune → base. Restoration lazy in getCurrentLevel: +1 level per
100 ticks, anchor phase preserved. Formulas read getCurrentLevel
everywhere; Strength/Ranged drains lower max hit via
getCurrentMaxHit; Magic drains affect rolls, not magic max hit.

Go state: npcCombatant.CurrentLevel returns raw def stat
(combatant.go:307-324); formulas already read CurrentLevel
(combat_formulas.go:239-498) and npcCurrentMaxHit has the dormant
drained branch (:747-781). Curse on NPC pays runes/XP and does
nothing (curses.go:139-142); shadowAttackDrain returns on NPC
(combat_spells_ancient.go:389-403); godSpellDrain player-only.

Fix:
- New internal/game/npc_levels.go: NPC fields (drained[5],
  statDrainImmune, statMinimum[5], maxLevelBoost[5],
  statRestoreTicks 0→100) + MaxLevel/CurrentLevel (lazy restore
  via combatCycle)/PreviewCurrentLevel/SetCurrentLevels + setters
  (full NPC.ts surface — preview semantics needed by the curse
  gate; setters unblock future drain specials).
- npcCombatant.CurrentLevel delegates; npcCurrentMaxHit full-level
  comparison → MaxLevel. Read-site switches: lunar basic stats
  (target.go:452,488-492), sailing npcStatOf (cannon.go:364-372).
- Application: curses.go curseImpact NPC branch + curseDisabled
  NPC gate (immune/weakened lines); shadowAttackDrain NPC branch;
  godSpellDrain NPC branch. Skip combat:stat-drain-modify (no Go
  consumer; note for tome port).
- Tests: game drain/restore (anchor phase, clamp, immune, minimum,
  boost, drained rolls/max-hit, clone fresh); standardeffects NPC
  curse assertions with a stat-bearing fake def (trap: bare NewNPC
  reads stats of 1 — 5% floors to 0, vacuous); shadow + god NPC
  legs. Live leg via Monster Examine oracle.

## (c) Frozen NPC swing + post-freeze expiry — TS-faithful closure

Grounding verdict: **freeze is movement-only in TS and OSRS; a
frozen in-range NPC swinging is correct behavior, and Go already
matches TS on every point** (application guards, movement stop,
no attack gate, in-flight hits land, retaliation ungated, thaw
ordering, both expiry clocks: attacker window 10 ticks,
unreachable give-up 20 cycles with safespot exemption — neither
paused by freeze). Gap 29(g)'s "no resume after barrage" is the
expected TS outcome when the caster disengages (target cancels at
~last hit + 30). The brief's "make freeze stop NPC attacks per TS"
resolves to current behavior; an attack-stop would be a deliberate
deviation needing Tyler's explicit call — NOT taken here, flagged
in the report.

Real work:
- freezes.go: grasp kind "" loses the PvP 10-tile release watch
  (standardeffects/freezes.go:63-66 early-return; TS runs the watch
  regardless of kind). Treat unknown kind as zero messages, still
  start the watch. (~5 lines + test extension.)
- Unit tests pinning the clocks: frozen adjacent NPC keeps
  swinging (tile static); frozen out-of-reach safespotted → target
  retained, pursuit resumes at thaw; disengaged → target drops by
  ~t0+30, NPC walks home; in-flight hit lands through freeze;
  retaliation while frozen.
- Live legs: barrage approaching NPC (no steps, no hits, resume at
  thaw); freeze adjacent (hits continue — TS-parity assertion);
  barrage + disengage (target drop, no resume).

## (d) Ammo flight-time landing

TS (RangedCombatMethod.ts:171-214, CombatFactory.ts:1775-1950):
roll + slot payment immediate at finished(); only the ground spawn
waits — Task(delayTicks) with delayTicks = max hit delay +
processingOrder; lands on the hit's reveal cycle; target/attacker
liveness irrelevant; landing tile cloned at start().

Go state: flightTicks computed and threaded to DecrementAmmo,
then discarded (_ = delayTicks, combat_factory.go:1617). Hit
already lands late. Task/TaskManager ported; world tick order
matches TS (tasks → ground items → NPCs → players).

Fix:
- DecrementAmmo: if landed > 0 && delayTicks > 0 && task wiring
  present, schedule NewTask(delayTicks, drop) else immediate
  (TS delayTicks==0 branch). Preserve item meta (firedMeta).
- Wiring: ammoDropTasks + World.InstallAmmoDropWiring mirroring
  special_restore.go:91-98; nil → immediate fallback.
- combat_ranged.go Start: slice playerHitDelays to shotLimit
  before max (TS:173; dark-bow one-arrow off-by-one).
- Tests: delayed drop (paid now, spawns at +3), delay 0 immediate,
  break roll never drops, full-pipeline (target dies mid-flight,
  drop on original tile at reveal cycle), dark-bow slice.
- Note: TS specials paying with delay 0 drop instantly; Go specials
  ride RangedMethod so their drops will delay — accepted, noted in
  PORT_STATUS (TS's own Magic Longbow comment says "like an
  ordinary shot").

## (e) Stationary-target retaliation (gap 35(n))

Grounding verdict: the Phase 52 symptom was caused by two pursuit
defects Phase 69 already fixed (checkpoint append-without-reset;
ring-nearest destination picking diagonal corners / own tile —
stationary target ⇒ destination == current tile forever, safespot
exemption prevented give-up, 60 s no hit). Current code: no
open-ground stationary stall found; retaliation, pursuit, gating,
give-up are faithful TS transcriptions. Remaining: (C2) TS-faithful
safespot geometry stall — no change; (C3) real divergence:
player-side combatRouteDestination pre-selects one placement tile
treating clipping as a tiebreak (combat_range.go:293-348) — a
clipped/walled placement strands the player, no first hit lands,
NPC never retaliates, presenting as the same symptom with the NPC
blameless. TS routes to the footprint rectangle (PathFinder.ts:
265-282).

Fix:
- C3: combatRouteDestination skips clipped placements when any
  unclipped open-edge placement exists; try placements in distance
  order until WalkRoute ends on the placement. L-corner regression
  test (nearest placement clipped, farther open → player lands hit).
- Stationary unit tests: NPC at (3005,3005) diagonal, (3001,3001)
  diagonal-adjacent (C1 trap), (3006,3000) cardinal vs stationary
  silent player; acquisition via Attack() and via retaliation;
  assert distance strictly decreases to 1, CanReach by
  distance+flinch+1, HP drops within 30 cycles. C2 pin (wall on
  shared edge: target retained, no hit). C4 pin (AWAY NPC hit →
  walks home, retaliates after HOME).
- Live leg: smoke52 knight shape without walk-away (seed
  2960,3340, attack White Knight, stand still 60 s; melee +
  autocast variants).

## (f) PvP live verification (commit 2)

AgentMcp leg: two headless players in the Wilderness — attack gate
(level difference vs Wilderness depth), skull on first attack,
death item loss (3 kept / 4 with Protect Item, bones, respawn),
Protect Item interaction. Fix defects exposed (CombatFactory
policy checks, skull timers). Sceptre/clan/PvP-world exemptions
stay residuals. If no defects and no code change, fold leg into
commit 1 and make one commit.

## Out of scope (residuals)

Duel Arena gameplay, Quick Prayers runtime, ToxicBlowpipe,
sceptre/clan/PvP-world exemptions, sea-combat burn-immune/deck
ranged-magic (gap 45), combat:stat-drain-modify consumer (tomes),
freeze attack-stop deviation (Tyler decision, not taken),
NPC path-around on destination==current (C2, TS parity kept),
dynamic-occupancy degeneration (isDynamicallyOccupied always
false — parity gap in the engaging direction, noted).

## Verification

Per commit: build/vet/gofmt/CGO=0; one serialized verbose suite
counted from the log; race on final state (re-run in full if
restart-interrupted; cmd/server timing flake re-run once).
Live legs (smoke73, port 47174): barrage, curse, freeze, ammo,
stationary, pvp, regression. Eager spawn drain ~124 s; ::npc
spawns acceptable where consumer is def-driven (say so).

## Completion

### Commit 1 — Phase 73: Combat hardening (7145 tests)

- Suite: `go test -v -p 1 ./...` exit 0 — 7,145 tests
  (5,818 top-level + 1,327 subtests), 60 packages
  (log ~/workspace/phase73-suite1.log). build/vet/
  gofmt/CGO=0 clean.
- Live legs (smoke73, AgentMcp, fresh server per leg;
  NPCs via spawn_npc — def-driven consumers):
  barrage 10/10 (Falador spread: primary + adjacent +
  diagonal damaged, dx=2 control untouched, frozen
  secondaries held; Lumbridge single-combat control),
  curse 13/13 (Curse/Vulnerability/Confuse drains via
  cast-time gate oracle, restoration after ~100 ticks,
  Shadow Rush drain proven by Confuse refusal),
  freeze 8/8 (approaching NPC held then resumed,
  adjacent frozen NPC keeps swinging — TS parity,
  disengage drops target + returns home; the
  disengage cast splashed live, the frozen-disengage
  shape is unit-pinned), ammo 7/7 (slot pays on shot
  tick, ground arrow lands delta=2 ticks at range 7,
  3 drops), stationary 5/5 (White Knight lands hits
  on a stationary player, no walk-away), regression
  8/8 (login_observe, melee goblin kill + bones,
  ranged chicken kill).
- Stationary-target root cause (gap 35(n)): the
  pre-phase-69 pursuit appended checkpoints without
  reset and its ring-nearest destination could return
  a diagonal corner or the NPC's own tile, stranding
  the NPC diagonally adjacent forever while the
  safespot exemption prevented give-up; the
  walk-away cured it by changing the destination.
  Phase 69's shape-aware destination + per-cycle
  checkpoint replacement fixed the engine path.
  Phase 73 pinned stationary engagement (direct +
  retaliation, diagonal/cardinal approaches) and
  fixed the player-side route destination to skip
  clipped placements for reachable ones.
- Freeze premise correction: freeze is movement-only
  in TS/OSRS; the frozen swing is correct. An
  attack-stop would deviate — Tyler decision, not
  taken (gap 57(b)).

### Commit 2 — PvP live verification

- PvP leg (smoke73 pvp): PASS 14/14 — Wilderness
  level-difference gate refuses with the TS line and
  deals no damage; deep-Wilderness kill: B respawns
  at spawn keeping exactly the 3 most valuable items
  (Rune platelegs, Rune scimitar, Adamant platebody),
  dropping Bones + Bronze dagger + Bronze mace;
  Protect Item activates (varbit 4112) and B keeps 4
  (only the Bronze dagger drops); skull proof: A
  (skulled from attacking B) dies to a skeleton and
  keeps 0 items (empty inventory and equipment).
- No PvP defects exposed; no code changes in this
  commit (docs only). Sceptre/clan/PvP-world attack
  exemptions remain residuals (gap 57(a)).
- Race: `GOTMPDIR=/home/hatch/.gotmp go test -race
  -timeout 60m ./...` — see the phase-73b
  PORT_STATUS line for the result.

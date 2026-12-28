# Phase 67 plan — npc-status-immunities.json import

Status: IN PROGRESS (2026-12-07). Parent HEAD `510c29e`
(Phase 66 Leftovers, 6,831 tests, 55 packages). Tyler approved
this verbatim import on 2026-12-07 (tapped "Approve the
immunities import"). Prepared plan:
`~/workspace/goals/tsps-go-server-port/files/phase67a-immunities-plan-2026-12-06.md`.

## 1. Scope

Import `npc-status-immunities.json` verbatim and prove its
consumers live. The Go loader already reads the file
optionally (`internal/definition/npc.go:1189`,
`readJSONValueOptional`, name-guarded overlay at
`npc.go:1618-1645`, mirroring `applyStatusImmunities`,
NpcDefinitionLoader.ts:280-290); the file is the only
missing piece. Consumers already wired:

- Poison/venom immunity: `PoisonEntity`
  (`internal/game/poison.go:270,277`) — venom on a
  venom-immune NPC converts to poison (severity ×5);
  poison on a poison-immune NPC is refused outright.
- Freeze resistance: `FreezeTicks`
  (`internal/game/combat_factory.go:1481`) — resistance
  ≥100 refuses the freeze; partial resistance shortens
  it (floor, minimum 1 tick).
- Lunar spell targeting reads `IsPoisonImmune`
  (`internal/content/lunar/target.go:460`).

Verified upstream file (2026-12-07, before copying):
`~/tsps-bfd81e3/server/data/definitions/npc-status-immunities.json`,
544,182 bytes, SHA-256
`a648aad7da1a64715ee0cbaedf14cc74b1e3f45c4cafd3ed4cffb395f1e66553`
— matches the hash Tyler approved. Contents recounted:
3,947 entries; 986 poison-immune; 1,098 venom-immune;
1,122 either (962 both, 136 venom-only, 24 poison-only);
143 freeze resistance >0 (126 at 100, 17 partial).

Work items:

1. Copy the file verbatim to `data/definitions/`; pin the
   approved SHA-256 + size in a test (Phase 65 pattern,
   `monsters_import_test.go`).
2. Boot observability: the status overlay application
   currently logs no counts (only the monsters
   applied/mismatched line exists). Add status counters —
   applied (name matched), mismatched (entry present,
   name guard dropped it), unmatched ids (file entries
   the cache loop never visits: id out of range or no
   cache type) — appended to the existing
   `[npc-definitions]` boot line (appended at the end so
   the Phase 65 substring assertion still matches).
   TS counts none of this; the counters are Go-side
   observability only, no behavior change.
3. Real-cache tests: application counts against the
   rev-242 seed cache; consumer definitions (Kurask
   410 poison+venom immune; Giant Mole 5779 venom-only;
   a freeze-100 and a partial-freeze definition; goblin
   3036 control all-false/0); the file no longer reads
   as missing.
4. `::npc id [amount]` admin command (upstream
   AdminCommands.plugin.js:361-371, OWNER rights):
   needed as live-proof tooling — the real spawn set
   contains exactly one freeze-100 NPC (Vampyre Snail
   16344, open sea at 2957,7858, unreachable on foot)
   and zero partial-freeze NPCs, so freeze legs cannot
   run on real spawns. Port the faithful core: usage
   line, `validateNpcSpawn` (id 0..0xffff + cache
   definition loaded, TS refusal message), spawn at the
   player's tile with the TS offset pattern for i>0,
   cap 20/command, success message with name/id/coords
   (+ limit suffix), HP-10 fix-up. New seams: a
   name/loaded resolver on the Hub (mirroring
   `SetObjectDefinitionResolver`), installed from the
   Store in `spawnnpcwiring.go`; spawns go through the
   existing `Api.SpawnNpc`.
5. Live legs (smoke67, port 47167, fresh server per
   leg):
   - poison: Smoke devil 498 (real spawn, both-immune)
     — Ancient Smoke spells land hits but poison never
     applies across a hit budget that poisons the
     goblin control.
   - venom: Giant Mole 5779 (real spawn, venom-only) —
     Noxious halberd venom converts to poison (poison
     ticks, no venom escalation); goblin control takes
     escalating venom; Kurask-class both-immune takes
     nothing (folded check where practical).
   - freeze100: `::npc` a freeze-100 NPC — Ice Barrage
     lands but the NPC never freezes (keeps moving/
     attacking); goblin control freezes.
   - freeze-partial: `::npc` Scurrius 7221 (50%) —
     Ice Barrage freeze lasts ~16 ticks vs 32 control.
   - npc-command: usage, refusal for an unloaded id,
     spawn + success message, cap message at >20.
   - regression: goblin poison + freeze controls (also
     embedded in the legs above).
6. PORT_STATUS: close gap 48(a); phase-67 paragraph;
   new gap 50 for residuals. Content rows unchanged at
   52 of 577 (engine/data phase — `::npc` is an
   AdminCommands increment, not a content row).

### 1.6 Scope boundary

Import + proof only. In scope: the verbatim file, its
hash pin, boot counters, consumer proof (unit + live),
and the `::npc` command core the freeze proof needs.
Out of scope, plainly: `::npcperm` and `::npcs` (search
UI) — separate AdminCommands commands, not ported here;
the ToxicBlowpipe plugin (its venom path stays unported;
the Noxious halberd covers the venom leg); any new
status system beyond the three existing consumers
(poison, venom, freeze). TS warning paths with no Go
seam today — world NPC capacity (Go `QueueAddNPC` never
fails), no-visible-model (no model-ids accessor on the
definition), local display limit (no local-count seam
on the command path) — are documented as residuals, not
silently dropped. `::npc` spawns unowned like TS
`NPC.create`; the house-instance private-area handoff
(TS `privateArea.add`) has no Go content seam for
unowned spawns, so a command spawn inside a house
instance may not sync — documented residual, legs run
on open ground.

## 2. Verification bar

- `go build ./...`, `go vet ./...`, `gofmt -l .` clean,
  `CGO_ENABLED=0 go build ./cmd/server`.
- One serialized verbose suite run (`-p 1`) to a log
  under `~/workspace/`, counted from the log
  (top-level `^--- PASS` + four-space subtests).
- Race run `-timeout 60m`, `GOTMPDIR=/home/hatch/.gotmp`,
  log under `~/workspace/`; a partial log (restart)
  means re-run, not failure. Any DATA RACE is a finding.
- Restore `barracuda-trials.json` fixture churn before
  committing if a run dirties it.
- Live legs under `/home/hatch/smoke67/`, port 47167,
  fresh server per leg; real spawns for poison/venom,
  `::npc` for freeze (stated above). waitChat matches
  any past chat — legs wait on specific new messages /
  counts.
- Local commit only: "Phase 67: immunities import
  (<N> tests)". Parent pushes/archives.

## 7. Completion status

COMPLETE 2026-12-07 (local commit; parent verifies,
pushes, archives).

- Import: `data/definitions/npc-status-immunities.json`
  copied verbatim from `~/tsps-bfd81e3` after SHA-256
  verification against the approved hash
  (a648aad7da1a64715ee0cbaedf14cc74b1e3f45c4cafd3ed4cffb395f1e66553,
  544,182 bytes), re-verified after copying; hash
  pinned by test.
- Boot: `status immunities applied=3947, mismatched=0,
  unmatched=0` — every entry name-matches at rev 242.
  File contents: 3,947 entries; 986 poison-immune;
  1,098 venom-immune; 143 freeze resistance >0 (126
  at 100, 17 partial).
- Wiring: boot counters in `internal/definition/npc.go`
  (log line extended at the end); `Store.NPCSpawnInfo`
  + `NpcSpawnInfoResolver` hub seam + `Api.NpcSpawnInfo`
  + `cmd/server` wiring; `::npc id [amount]` in
  admincommands (OWNER rights, faithful TS core).
  Immunity consumers (PoisonEntity, FreezeTicks,
  Lunar targeting) were already wired; no consumer
  code changed.
- Tests: `go test ./... -p 1 -count=1 -v` — 55/55
  packages, 6,841 passing (5,520 top-level + 1,321
  subtests), 0 failures, 0 skips (6,831 + 10 new).
  gofmt clean; vet clean; CGO_ENABLED=0 build clean.
- Race: `go test -race -p 1 -timeout 60m` clean
  (exit 0, 55/55 ok, 0 DATA RACE warnings;
  `~/workspace/phase67-race.log`).
- Live legs (smoke67, port 47167, fresh server per
  leg): 7 of 7 PASS, 38 checks — npccmd 6/6,
  freeze100 5/5 (Parasite 9452 freeze refused at
  100%), freezecontrol 5/5 (Fire giant 2075 frozen
  and thaws), freezepartial 5/5 (Scarred greater
  demon 12373 at 60% thaws shortened), poison 8/8
  (Angry goblin 1065 zero ticks after 12 landed
  hits; Giant Mole control [6 6 6]), venom 6/6
  (Dagannoth Rex 2267 converts to [6 6 5]; Bloodveld
  control escalates [6 8 10]), regression 3/3.
- Boundary as implemented: import + proof only, as
  §1.6 states. One deviation from §2's leg design,
  recorded honestly: poison/venom subjects were
  `::npc` spawns (goblin, rex, bloodveld), not real
  world spawns — the real-spawn smoke-devil subject
  proved unsurvivable (chamber-wide aggro, devil
  magic through Protect from Melee, and food eating
  unported in the Go server, so no healing exists);
  the immunity consumer is def-driven, so a runtime
  spawn proves the same path, and the poison control
  (Giant Mole) was a real world spawn. `::npcperm`/
  `::npcs` and the ToxicBlowpipe plugin stay
  unported. Content rows unchanged at 52 of 577.
- Bugs: no server bugs found. Harness-side fixes
  during the legs: spawn-drain waits (runtime spawns
  materialize ~124s after boot behind 30,827 boot
  spawns), freeze observed via tiles/hits (NPC attack
  anims unobservable; freeze stops movement, not
  attacks — subjects frozen mid-approach), relogin
  tick observation (walkTo pauses did not reliably
  stop attacks), bronze dagger for the mole control
  (dragon-dagger bursts killed it before its first
  pulse), unarmed observation for venom (demon magic
  triggered auto-retaliate into the tick series),
  melee-only subjects (goblin/bloodveld) replacing
  magic-attacking devil/demon subjects.
- Residuals: PORT_STATUS gap 50 (capacity refusal
  unreachable, unowned-spawn house sync, `::npcperm`/
  `::npcs`, ToxicBlowpipe, `combat:freezable` has no
  Go producer, food eating unported). Gap 48(a)
  CLOSED.

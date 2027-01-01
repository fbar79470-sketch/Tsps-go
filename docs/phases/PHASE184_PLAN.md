# Phase 184 — Final 5 quests (resumed 2027-01-01)

HEAD ea3bdfc. Tyler queued 2027-01-01, resuming Phase 170/184
partial files (14,638 Go lines salvaged into clean worktree
~/workspace/tsps-go-finalq, branch final-quests). Parent
pushes/archives; no deploy.

## Census (per quest, upstream -> partial Go)

| Quest | Upstream | Partial Go | Tests | Seams |
|---|---|---|---|---|
| Recipe for Disaster | 3,995 | 6,169 | none -> add | scene factory, owner spawns; pets/swamp producers missing (inert handlers), no onCanSpawnNpc, no base-anim/spotanim seam |
| Sins of the Father | 4,027+212 fires | 3,962 | none -> add | dialogue cutscenes, follow route, SendObject swaps; Darkmeyer gating unwired (upstream gap) |
| Song of the Elves | 4,309 | 1,399 | 4 | PrivateAreas set pieces compressed to transcript progression + spawned bosses |
| The Blood Moon Rises | 9,049 | 872 | 4 | PrivateAreas/bmr set pieces compressed likewise |
| Desert Treasure II | 9,127 | 1,598 | 5 | instanced chapters/bosses compressed to world NPCs + talk chains |

All five registered before Shield of Arrav. Registered
193 -> 198; corrected denominator 198/198 (standing
catalogue count 200, stale +2). Content 329/685 unchanged
(Quests plugin counted once). Transcribed/cache-read; no
verbatim upstream data imports.

## Method / verify

Three disjoint-file workers (RFD / Sins / DT2+Song+BloodMoon),
coordinator wires counts/docs, build/vet/gofmt, CGO-free,
race quests package, ONE full suite -p 1 counted from log
as actually ran. Commit locally only phase files; never
GATEWAY_SURVEY.md/PHASE139_PLAN.md/caches.

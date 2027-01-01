# Phase 170 — Final quests batch

HEAD 012739e, quests 195/193 (193 registered; denominator stale).
Server down, no deploy; parent pushes/archives.
Queue after: multiworld, website+highscores+news+account,
u-root tsnet+SSH.

## Census / pick

Final 5 upstream quests remain:

| Quest | Lines |
|---|---|
| Recipe for Disaster | 3995 |
| Sins of the Father | 4027 (+ fires 212) |
| Song of the Elves | 4309 |
| The Blood Moon Rises | 9049 |
| Desert Treasure II | 9127 |

Quests 195 -> 200 by standing count; corrected denominator
198 (193 registered + 5), so 200/198 stale-count, registered
193 -> 198, i.e. all upstream quests registered. Transcribed/
cache-read; no verbatim imports beyond approved data refresh.

## Method

Three workers, disjoint files in `internal/content/quests/`, each
quest `register<Name>(rt, api)` following existing patterns, with
tests. Coordinator wires quests.go (before Shield of Arrav, last),
updates counts/description, PORT_STATUS+README recount with
corrected denominator, build/vet/gofmt, CGO-free, race, ONE full
suite counted as actually ran. Commit locally only phase files;
never GATEWAY_SURVEY.md/PHASE139_PLAN.md/caches. No push/deploy.

# Phase 163 — More quests batch

HEAD 46b9ce3, quests 150/193 (148 registered). Server down, no
deploy; parent pushes/archives.

## Census / pick

Smallest unported upstream quests
(`~/workspace/tsps-main/server/plugins/quests/quests/*.Quest.js`):

| Quest | Lines |
|---|---|
| Darkness of Hallowvale | 303 |
| Hopespear's Will | 303 |
| Mudfoot's Big Adventure | 310 |
| Roving Elves | 476 |
| Mourning's End Part II | 1052 |
| The Heart of Darkness | 1075 |
| Regicide | 1180 |
| Curse of Arrav | 1206 |
| Contact! | 1253 |
| Dream Mentor | 1364 |

Quests 150 -> 160/193, registered 148 -> 158. Transcribed/
cache-read; no verbatim imports beyond approved data refresh.

## Method

Three workers, disjoint files in `internal/content/quests/`, each
quest `register<Name>(rt, api)` following existing patterns, with
tests. Coordinator wires quests.go (before Shield of Arrav, last),
updates counts/description, PORT_STATUS recount, build/vet/gofmt,
CGO-free, race, ONE full suite counted as actually ran. Commit
locally only phase files; never GATEWAY_SURVEY.md/PHASE139_PLAN.md/
caches. No push/deploy.

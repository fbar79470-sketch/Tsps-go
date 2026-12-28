# Phase 165 — More quests batch

HEAD d19c54a, quests 170/193 (168 registered). Server down, no
deploy; parent pushes/archives.

## Census / pick

True unported upstream quests (filename census vs Go register
funcs, false positives excluded): 30 remain of 198 upstream
files. Smallest 10:

| Quest | Lines |
|---|---|
| While Guthix Sleeps | 206 |
| The Great Brain Robbery | 1818 |
| Fallen From Grace | 1879 |
| Underground Pass | 1966 |
| A Taste of Hope | 1982 |
| The Fremennik Isles | 2045 |
| One Small Favour | 2046 |
| The Path of Glouphrie | 2054 |
| Death on the Isle | 2090 |
| The Giant Dwarf | 2112 |

Giant Dwarf unblocks Forgettable Tale prerequisite;
Underground Pass unblocks Regicide route. Quests 170 -> 180/193,
registered 168 -> 178. Transcribed/cache-read; no verbatim
imports beyond approved data refresh.

## Method

Three workers, disjoint files in `internal/content/quests/`, each
quest `register<Name>(rt, api)` following existing patterns, with
tests. Coordinator wires quests.go (before Shield of Arrav, last),
updates counts, PORT_STATUS recount, build/vet/gofmt, CGO-free,
race, ONE full suite counted as actually ran. Commit locally only
phase files; never GATEWAY_SURVEY.md/PHASE139_PLAN.md/caches.
No push/deploy.

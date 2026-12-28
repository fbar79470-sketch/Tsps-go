# Phase 164 — More quests batch

HEAD 0eee28a, quests 160/193 (158 registered). Server down, no
deploy; parent pushes/archives.

## Census / pick

Smallest unported upstream quests
(`~/workspace/tsps-main/server/plugins/quests/quests/*.Quest.js`):

| Quest | Lines |
|---|---|
| Forgettable Tale of a Drunken Dwarf | 1771 |
| A Tail of Two Cats | 1390 |
| Red Reef | 1446 |
| Swan Song | 1464 |
| Ratcatchers | 1468 |
| King's Ransom | 1498 |
| Mourning's End Part I | 1605 |
| Troubled Tortugans | 1661 |
| Another Slice of H.A.M. | 1711 |
| Defender of Varrock | 1747 |

Quests 160 -> 170/193, registered 158 -> 168 (Barcrawl already ported; Forgettable Tale substituted). Transcribed/
cache-read; no verbatim imports beyond approved data refresh.

## Method

Three workers, disjoint files in `internal/content/quests/`, each
quest `register<Name>(rt, api)` following existing patterns, with
tests. Coordinator wires quests.go (before Shield of Arrav, last),
updates counts, PORT_STATUS recount, build/vet/gofmt, CGO-free,
race, ONE full suite counted as actually ran. Commit locally only
phase files; never GATEWAY_SURVEY.md/PHASE139_PLAN.md/caches.
No push/deploy.

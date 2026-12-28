# Phase 166 — Final quests batch (part 1 of 2)

HEAD 74706bb, quests 180/193 (178 registered). Server down, no
deploy; parent pushes/archives.

## Census / pick

Filename census vs Go register funcs: 20 upstream quest files
remain unported (CowbellAmulet.Quest.js is an item module, not a
quest; the 193 denominator predates newer upstream quests, so
180 + 20 = 200 by file count). All 20 in one phase is ~55k
upstream lines (DT2 + Blood Moon alone ~18k), so split: smallest
10 now, remaining 10 next phase.

| Quest | Lines |
|---|---|
| Crab Quest | 2138 |
| Land of the Goblins | 2181 |
| Perilous Moons | 2186 |
| Legends' Quest | 2279 |
| Beneath Cursed Sands | 2280 |
| Monkey Madness II | 2301 |
| Secrets of the North | 2447 |
| Cabin Fever | 2629 |
| The Fremennik Exiles | 2671 |
| Lunar Diplomacy | 2733 |

Remaining after: A Kingdom Divided, Dragon Slayer II, The Final
Dawn, Shadow of the Storm, Temple of the Eye, Recipe for
Disaster, Sins of the Father, Song of the Elves, The Blood Moon
Rises, Desert Treasure II.

Quests 180 -> 190/193 (registered 178 -> 188) by the standing
count. Transcribed/cache-read; no verbatim imports beyond
approved data refresh.

## Method

Three workers, disjoint files in `internal/content/quests/`, each
quest `register<Name>(rt, api)` following existing patterns, with
tests. Coordinator wires quests.go (before Shield of Arrav, last),
updates counts/description, PORT_STATUS recount, build/vet/gofmt,
CGO-free, race, ONE full suite counted as actually ran. Commit
locally only phase files; never GATEWAY_SURVEY.md/PHASE139_PLAN.md/
caches. No push/deploy.

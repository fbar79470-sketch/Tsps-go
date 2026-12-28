# Phase 169 — Finish quests, batch 1 of final 10

HEAD 10b5288, quests 190/193 (188 registered). Server down, no
deploy; parent pushes/archives.

## Census / pick

10 upstream quests remain (~44k lines; DT2 + Blood Moon alone
~18k). Smallest 5 this phase, remaining 5 next.

| Quest | Lines |
|---|---|
| A Kingdom Divided | 2799 |
| Dragon Slayer II | 2853 |
| The Final Dawn | 3081 |
| Shadow of the Storm | 3368 |
| Temple of the Eye | 3645 |

Remaining after: Recipe for Disaster (3995), Sins of the Father
(4027 + fires 212), Song of the Elves (4309), The Blood Moon
Rises (9049), Desert Treasure II (9127).

Quests 190 -> 195/193 by the standing count (denominator stale;
registered 188 -> 193). Transcribed/cache-read; no verbatim
imports beyond approved data refresh.

## Method

Three workers, disjoint files in `internal/content/quests/`, each
quest `register<Name>(rt, api)` following existing patterns, with
tests. Coordinator wires quests.go (before Shield of Arrav, last),
updates counts/description, PORT_STATUS recount, build/vet/gofmt,
CGO-free, race, ONE full suite counted as actually ran. Commit
locally only phase files; never GATEWAY_SURVEY.md/PHASE139_PLAN.md/
caches. No push/deploy.

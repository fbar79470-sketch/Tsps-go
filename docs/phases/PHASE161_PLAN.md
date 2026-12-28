# Phase 161 — More quests batch

HEAD 095bb1e, quests 140/193 (138 registered). Server down, no
deploy; parent pushes/archives.

## Census / pick

Smallest unported upstream quests with prerequisites ported
(upstream `server/plugins/quests/quests/*.Quest.js` lines):

| Quest | Lines | Prereq |
|---|---|---|
| Twilight's Promise | 1710 | Children of the Sun (ported) |
| Death to the Dorgeshuun | 1810 | Lost Tribe (ported) |
| Royal Trouble | 1810 | Throne of Miscellania (ported) |
| Icthlarin's Little Helper | 1830 | Gertrude's Cat (ported) |
| Enakhra's Lament | 1928 | skill reqs |
| Garden of Tranquillity | 1930 | Creature of Fenkenstrain (ported) |
| Cold War | 1933 | skill reqs |
| Watchtower | 2003 | skill reqs |
| Pandemonium | 2004 | skill reqs |
| The Feud | 2007 | skill reqs |

Quests 140 -> 150/193, registered 138 -> 148. Transcribed/
cache-read; no verbatim imports without Tyler approval.

## Method

Three workers, disjoint files in `internal/content/quests/`, each
quest `register<Name>(rt, api)` following existing patterns, with
tests. Coordinator wires quests.go (before Shield of Arrav, last),
updates counts/description, PORT_STATUS recount, build/vet/gofmt,
CGO-free, race, ONE full suite counted as actually ran. Commit
locally only phase files; never GATEWAY_SURVEY.md/PHASE139_PLAN.md/
caches. No push/deploy.

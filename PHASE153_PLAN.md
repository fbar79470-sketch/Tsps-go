# Phase 153 — More quests batch

HEAD 57fca8a, content 329/685, quests 130/193 (128 registered).
Server down, no deploy; parent pushes/archives.

## Census / pick

Upstream `server/plugins/quests/quests/*.Quest.js` sized (plus
companion unit dirs); smallest unported with prerequisites ported.
Skipped: Hopespear's Will (Land of the Goblins), Roving Elves /
Mourning's End (Regicide chain), Dream Mentor (Lunar Diplomacy),
Tail of Two Cats / Ratcatchers / Contact! (Icthlarin's Little
Helper), Swan Song / King's Ransom (One Small Favour), Heart of
Darkness (Twilight's Promise), Mudfoot's Big Adventure
(310 + 1,882 companion lines).

| Quest | Upstream lines | Notes |
|---|---|---|
| Family Pest | 330 | miniquest, Family Crest (ported) |
| The Frozen Door | 407 | miniquest, Desert Treasure I (ported); Nex unported, door seam fail-closed |
| Prying Times | 953 | Knight's Sword (ported) |
| Current Affairs | 1,082 | sailing charting seams |
| Tower of Life | 1,215 + 777 | skill reqs |
| The Slug Menace | 1,551 + 999 | Wanted! + Sea Slug (ported) |
| A Soul's Bane | 1,573 | skill reqs |
| Animal Magnetism | 1,592 | Restless Ghost/Ernest/Priest (ported) |
| The Writing's on the Wall | 1,604 | skill reqs |
| Shades of Mort'ton | 1,670 | Priest in Peril (ported); pyre minigame seam |

Quests 130 -> 140/193, registered 128 -> 138. Content unchanged
329/685 (Quests is one entry). Transcribed/cache-read; no verbatim
imports without Tyler approval.

## Method

Three workers, disjoint files in `internal/content/quests/`, each
quest exposing `register<Name>(rt, api)`, following existing quest
patterns (e.g. whatliesbelow.go / rumdeal.go), each with tests.
Coordinator wires `quests.go` + plugin description (new quests
before Shield of Arrav, which registers last), updates registered
count tests, recounts PORT_STATUS, build/vet/gofmt, CGO-free,
race, ONE full suite counted as actually ran. Commit locally only
phase files; never commit GATEWAY_SURVEY.md / PHASE139_PLAN.md /
caches. No push/deploy.

# Phase 135 — More quests batch 4

HEAD d9070c1, content 213/577, quests 100/193, 6,744 tests. VM down, no deploy.

## Census / pick

Upstream `server/plugins/quests/quests/*.Quest.js` sized; smallest
unported with prerequisites ported (or none). Skipped: Current
Affairs (1,082, Pandemonium), Meat and Greet (1,164, Children of
the Sun — this batch), Curse of Arrav (1,203, Defender of Varrock),
Contact! (1,259, Icthlarin's Little Helper).

| Quest | Lines | Notes |
|---|---|---|
| The Eyes of Glouphrie | 1,148 | req Grand Tree (ported) |
| Shadows of Custodia | 1,148 | skill reqs only |
| Between a Rock... | 1,194 | req Dwarf Cannon + Fishing Contest (ported) |
| Fairytale I - Growing Pains | 1,199 | req Nature Spirit + Lost City (ported) |
| Enlightened Journey | 1,204 | 20 QP + skills |
| Children of the Sun | 1,210 | no quest prereq |
| Haunted Mine | 1,224 | req Priest in Peril (ported) |
| Olaf's Quest | 1,237 | req Fremennik Trials (ported) |
| Mountain Daughter | 1,248 | skill reqs |
| Eagles' Peak | 1,275 | skill reqs only |

Plus Museum kudos producer (`world/Museum.plugin.js` 965 +
museum/ 537): answers `museum:get-kudos`, unblocking Bone
Voyage's 100-Kudos gate (fail-closed at 0 since Phase 134).

Total ~12,087 quest lines + 1,502 Museum. Transcribed; no
verbatim imports beyond Tyler-approved tables.

## Method

Three workers, disjoint files in `internal/content/quests/`
(+ Museum in its own package if upstream-shaped), each quest
exposing `register<Name>(rt, api)`. Coordinator wires
`quests.go`, tests, recounts PORT_STATUS, full suite, commits
locally. No push/deploy (parent pushes/archives).

# Phase 133 — More quests batch 2

HEAD 2a2849c, content 213/577, quests 80/193, 6,705 tests. VM down, no deploy.

## Census / pick

Upstream `server/plugins/quests/quests/*.Quest.js` sized; smallest
unported with prerequisites already ported (or none):

| Quest | Upstream lines | Notes |
|---|---|---|
| Bear Your Soul | 330 | miniquest, Arceuus |
| Skippy and the Mogres | 487 | miniquest, no requirements |
| Rag and Bone Man II | 558 | req Rag and Bone Man I (ported) |
| Vale Totems | 585 + 295 scenes | miniquest |
| Troll Romance | 594 | req Troll Stronghold (ported) |
| Devious Minds | 722 | req Enter the Abyss/Wanted!/Troll Stronghold/Doric's (all ported) |
| In Search of Knowledge | 808 | miniquest, Forthos |
| The Ascent of Arceuus | 857 | req Client of Kourend (ported) |
| Sleeping Giants | 997 | no quest prereq |
| Eadgar's Ruse | 1,022 | req Druidic Ritual + Troll Stronghold (ported) |

Total ~6,960 upstream lines + subfiles. Dialogue/data transcribed
into Go; no verbatim imports beyond Tyler-approved tables.

## Method

Three parallel workers, disjoint files in `internal/content/quests/`,
each exposing a register func; parent wires `quests.go`, recounts
PORT_STATUS, runs full suite, commits. Workers do not edit quests.go,
PORT_STATUS.md, or each other's files.

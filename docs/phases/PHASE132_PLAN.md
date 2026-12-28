# Phase 132 — More quests batch

HEAD 09c6c54, content 213/577, quests 70/193, 6,673 tests. VM down, no deploy.

## Census / pick

Upstream `server/plugins/quests/quests/*.Quest.js` sized; smallest
unported with prerequisites already ported (or none) preferred, chains
unlocking content first. Kourend house chain (Client of Kourend is the
gate for the rest) plus five small standalone quests:

| Quest | Upstream lines | Notes |
|---|---|---|
| Client of Kourend | 733 | req X Marks the Spot (ported); unlocks Kourend houses |
| Queen of Thieves | 718 | req Client, 20 Thieving |
| The Tale of the Righteous | 712 | req Client, 16 Str / 10 Mining |
| Garden of Death | 743 | 20 Farming; data/garden-of-death.json transcribed |
| Depths of Despair | 977 | req Client, 18 Agility |
| Tears of Guthix | 444 | skill reqs; unlocks Tears minigame access |
| Sheep Herder | 627 | 4 QP, no quest prereq |
| Hazeel Cult | 997 | 1 QP, Ardougne |
| Observatory Quest | 924 | 2 QP + observatory/ cutscene subfiles |
| Big Chompy Bird Hunting | 910 | 2 QP + Hunt subfile; unlocks chompy hats |

Total ~7,785 upstream lines + subfiles. Dialogue/data transcribed into
Go; no verbatim imports beyond Tyler-approved tables.

## Method

Three parallel workers, disjoint files in `internal/content/quests/`,
each exposing a register func; parent wires `quests.go`, recounts
PORT_STATUS, runs full suite, commits. Workers do not edit quests.go,
PORT_STATUS.md, or each other's files.

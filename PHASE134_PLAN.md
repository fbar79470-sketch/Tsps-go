# Phase 134 — More quests batch 3

HEAD fb5a43c, content 213/577, quests 90/193, 6,737 tests. VM down, no deploy.

## Census / pick

Upstream `server/plugins/quests/quests/*.Quest.js` sized; smallest
unported with prerequisites already ported (or none). Skipped for
unported prerequisites: While Guthix Sleeps (204 + `wgs/` subfiles,
many prereqs), A Night at the Theatre (378, Taste of Hope), Roving
Elves (476, Regicide), At First Light (905, Children of the Sun +
Eagles' Peak), Prying Times (951, Pandemonium), Mourning's End
Part II (954, Part I), The Ribbiting Tale (971, Children of the
Sun), The Heart of Darkness (1,069, Twilight's Promise).

| Quest | Upstream lines | Notes |
|---|---|---|
| Curse of the Empty Lord | 314 | miniquest; DT I + Restless Ghost ported (ring/amulet) |
| His Faithful Servants | 359 | miniquest, req Priest in Peril (ported) |
| The Golem | 1,028 | no quest prereq |
| Daddy's Home | 1,054 | no quest prereq, Construction |
| The Forsaken Tower | 1,084 | req Client of Kourend (ported) |
| Hand in the Sand | 1,100 | skill reqs only |
| Creature of Fenkenstrain | 1,129 | req Priest in Peril + Restless Ghost (ported) |
| Getting Ahead | 1,142 | skill reqs only |
| A Porcine of Interest | 1,142 | no quest prereq |
| Bone Voyage | 1,146 | req The Dig Site (ported) + 100 Kudos |

Total ~9,498 upstream lines + subfiles. Dialogue/data transcribed
into Go; no verbatim imports beyond Tyler-approved tables.

## Method

Single worker, disjoint files in `internal/content/quests/`, each
exposing a register func; wire `quests.go`, recount PORT_STATUS,
run full suite, commit locally. No push/deploy (parent pushes/archives).

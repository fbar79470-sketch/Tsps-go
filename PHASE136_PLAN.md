# Phase 136 — More quests batch 5 + Fairy Rings

HEAD 952ad4b, content 214/577, quests 110/193, 6,747 tests. VM down, no deploy.

## Census / pick

Upstream `server/plugins/quests/quests/*.Quest.js` sized; smallest
unported with prerequisites ported. Skipped: While Guthix Sleeps
(204, prereqs unported), Roving Elves (476, Regicide), Prying Times
(951, Pandemonium), Heart of Darkness (1,069, Twilight's Promise),
Current Affairs (1,082, Pandemonium), Regicide (1,116, Underground
Pass), Curse of Arrav (1,203, Defender of Varrock), Contact!
(1,259, Icthlarin's Little Helper).

| Quest | Lines | Notes |
|---|---|---|
| A Night at the Theatre | 378 | skill reqs |
| At First Light | 905 | Children of the Sun + Eagles' Peak (ported) |
| Ribbiting Tale | 971 | Children of the Sun (ported) |
| Meat and Greet | 1,164 | Children of the Sun (ported) |
| Tai Bwo Wannai Trio | 1,260 | skill reqs |
| My Arm's Big Adventure | 1,287 | Eadgar's Ruse (ported) |
| Fairytale II - Cure a Queen | 1,288 | Fairytale I (ported) |
| Rum Deal | 1,344 | Priest in Peril (ported) |
| Ghosts Ahoy | 1,352 | Priest in Peril (ported) |
| What Lies Below | 1,353 | Rune Mysteries (ported) |

Plus Fairy Rings (`world/FairyRings.plugin.js` 829): gate requires
Fairytale II started (this batch), diary teleport:landed source
"fairy-ring" producers already listened for. Content +1.

Total ~11,302 quest lines + 829 Fairy Rings. Transcribed; no
verbatim imports beyond Tyler-approved tables.

## Method

Three workers, disjoint files in `internal/content/quests/`
(+ Fairy Rings own package if upstream-shaped), each quest
exposing `register<Name>(rt, api)`. Coordinator wires
`quests.go`, tests, recounts PORT_STATUS, full suite, commits
locally. No push/deploy (parent pushes/archives).

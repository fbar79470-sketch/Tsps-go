# Phase 137 — More quests batch 6

HEAD dc41d42, content 215/577, quests 120/193, 6,749 tests. VM down, no deploy.

## Census / pick

Upstream `server/plugins/quests/quests/*.Quest.js` sized; smallest
unported with prerequisites ported. Skipped: Dream Mentor (1,363,
Lunar Diplomacy), Tail of Two Cats (1,390) / Ratcatchers (1,435)
(Icthlarin's Little Helper), Fallen from Grace (1,444, Pandemonium),
The Red Reef (1,447, Troubled Tortugans), Swan Song / King's Ransom
(One Small Favour).

| Quest | Lines | Notes |
|---|---|---|
| A Ruff Situation | 1,357 | Gertrude's Cat (ported) |
| Elemental Workshop II | 1,367 | EW I (ported) |
| Spirits of the Elid | 1,377 | skill reqs |
| Scrambled! | 1,392 | Children of the Sun (ported) |
| Zogre Flesh Eaters | 1,397 | Big Chompy (ported) |
| Grim Tales | 1,416 | Witch's House (ported) |
| Throne of Miscellania | 1,493 | Fremennik Trials + Heroes' (ported) |
| Ethically Acquired Antiquities | 1,494 | Children of the Sun + Shield of Arrav (ported) |
| Making Friends with My Arm | 1,503 | My Arm's Big Adventure (ported) |
| Making History | 1,541 | Priest in Peril + Restless Ghost (ported) |

Total ~14,337 upstream lines. Transcribed; no verbatim imports
beyond Tyler-approved tables.

## Method

Three workers, disjoint files in `internal/content/quests/`, each
quest exposing `register<Name>(rt, api)`, following existing quest
patterns (see e.g. whatliesbelow.go / rumdeal.go). Coordinator
wires `quests.go` + plugin description, tests, recounts
PORT_STATUS, full suite, commits locally. No push/deploy.

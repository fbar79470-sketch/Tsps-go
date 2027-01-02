# Phase 225 — Gap-fixing batch 25 (2027-01-02)

HEAD 29be4f9 (Phase 224, content 685/685, quests 198/198,
~125 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 224 remaining list. Highest impact fixable — two
more Demonic Pacts beside echo/leech/sparing, a
scoreboard for the Trouble Brewing team score, and group
matchmaking beside invite-only grouping:

1. Other Demonic Pacts/combat masteries: only echo,
   leech and sparing existed; `::league pact` refused
   everything else.
2. Scoreboard HUDs beyond the boss bar: Trouble Brewing
   gained a shared team score (Phase 221) but players
   could not see either team's score or count mid-game.
3. Group matchmaking: groups formed only by direct
   invite; no queue existed for an activity.

## Fixes

- smallbatch/batch225.go + batch223.go + batch199_world.go:
  siphon pact — `::league pact siphon`; a landed accurate
  hit restores Prayer a tenth of its total (min 1, core
  table), capped at max Prayer, overheal never lowered.
  Momentum pact — `::league pact momentum`; a landed
  accurate hit adds 5 special-attack energy (core table),
  capped at 100. Echo hits trigger neither.
- smallbatch/batch225.go + batch195_world.go: Trouble
  Brewing scoreboard — `::trouble` reports red/blue
  scores, in-game counts, the leader (or level) and the
  player's team/brews; `trouble-brewing:scoreboard`
  {player, red, blue, redPlayers, bluePlayers, leader,
  team, brews} answers the same snapshot. Vat scene
  remains a named gap.
- interfaces/phase225.go + groupingpanel.go: group
  matchmaking — `grouping:matchmake` {player, activity,
  size, queued, matched, position, reason} queues a
  groupless/solo player (already-grouped and
  queued-elsewhere refuse); at the target size (payload
  size, else the activity's registered maxSize, else 2,
  capped at the group cap) the first queued player leads
  a formed group, `grouping:can-join` still gates each
  join, `grouping:matched` is emitted and formed players
  leave the queue. `grouping:matchmake-cancel`, logout,
  `::group matchmake <activity>` and `::group unqueue`
  dequeue. Queues are in-process (restart clears them).

## Remaining (named, not hidden)

Templated raid/minigame scenes, raid mode rooms,
scoreboard HUDs beyond the boss bar and Trouble Brewing,
shared/PvP minigame instances, other Demonic Pacts and
combat masteries beyond echo/leech/sparing/siphon/
momentum, walking into a locked league region, PvP-world
map-flags bit (bit value unverified), Trouble Brewing
vat scene, Maze/Pillory scenes, Moons camp scene,
chatbox-driven interfaces, in-process registries
(matchmaking queues included), Phase 200 engine-owned
persistence limits. None live/phone-verified.

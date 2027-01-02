# Phase 227 — Gap-fixing batch 27 (2027-01-02)

HEAD 8e5eaad (Phase 226, content 685/685, quests 198/198,
~119 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 226 remaining list. Highest impact fixable — a Last
Man Standing game that can actually end, two more Demonic
Pacts, and a Clan Wars battle scoreboard:

1. Last Man Standing tracked no shared alive count and
   never ended: joining set a flag, defeat cleared it and
   paid the killer points, but `last-man-standing:wins`
   was never incremented and nobody could see how many
   remained.
2. Other Demonic Pacts/combat masteries: only echo, leech,
   sparing, siphon, momentum, swift and greed existed;
   `::league pact` refused everything else.
3. Scoreboard HUDs beyond the boss bar, Trouble Brewing
   and Soul Wars: Clan Wars tracked per-clan fighters and
   clan wins in-process with no scoreboard, and a logout
   mid-battle left a ghost fighter blocking the win.

## Fixes

- smallbatch/batch227.go + batch199_world.go: LMS alive
  registry and last-standing win — joining registers the
  player (rejoin idempotent), defeat/logout removes them;
  when a removal leaves exactly one fighter from a game
  that peaked at two or more, the survivor wins (wins
  counter, 50-point core bonus, inside flag cleared,
  `last-man-standing:won` emitted, registry reset).
  `::lms score` and `last-man-standing:scoreboard`
  {player, alive, inside, points, wins, rank} report the
  alive count and the asking player's standing. A solo
  entrant who leaves wins nothing. Fog/load-out scene
  remains a named gap.
- smallbatch/batch227.go + batch223.go: fury pact —
  `::league pact fury`; a landed accurate hit raises
  current Strength by 1, capped at max+5 (core table),
  never lowering a higher boost. Ward pact —
  `::league pact ward`; a landed accurate hit grants
  brief poison+venom protection (10s core table) on the
  player poison clock. Echo hits trigger neither.
- smallbatch/batch227.go + batch199.go: Clan Wars battle
  scoreboard — `::clanwars score` and
  `clan-wars:scoreboard` {player, clan, fighting, clans,
  totalFighting, leader, clanWins, wins} report per-clan
  fighters, the leading clan ("" on a tie), and clan /
  personal wins; logout mid-battle now removes the ghost
  fighter and clears the inside flag. Arena scene remains
  a named gap.

## Remaining (named, not hidden)

Templated raid/minigame scenes, raid mode rooms,
scoreboard HUDs beyond the boss bar, Trouble Brewing,
Soul Wars, Last Man Standing and Clan Wars, shared/PvP
minigame instances, other Demonic Pacts and combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward, region classifier is a core-table
approximation (exact borders, underground and instance
tiles ungated), PvP-world map-flags bit (bit value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Maze/Pillory scenes, Moons camp scene,
chatbox-driven interfaces, in-process registries
(matchmaking queues, Soul Wars/LMS/Clan Wars counts
included), Phase 200 engine-owned persistence limits.
None live/phone-verified.

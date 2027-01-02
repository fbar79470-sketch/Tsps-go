# Phase 228 — Gap-fixing batch 28 (2027-01-02)

HEAD 984014b (Phase 227, content 685/685, quests 198/198,
~116 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 227 remaining list. Highest impact fixable — two
more Demonic Pacts, a Fight Pits scoreboard with no ghost
participants, and a Barbarian Assault scoreboard:

1. Other Demonic Pacts/combat masteries: only echo, leech,
   sparing, siphon, momentum, swift, greed, fury and ward
   existed; `::league pact` refused everything else.
2. Scoreboard HUDs beyond the boss bar: TzHaar Fight Pits
   tracked participants/champion in-process with no
   scoreboard and no wins counter, and a logout mid-round
   left a ghost participant blocking the champion.
3. Scoreboard HUDs beyond the boss bar: Barbarian Assault
   tracked per-role honour points/levels and queen kills
   with no way to see them outside the reward dialogue.

## Fixes

- smallbatch/batch228.go + batch223.go: aegis pact —
  `::league pact aegis`; a landed accurate hit raises
  current Defence by 1, capped at max+5 (core table),
  never lowering a higher boost. Precision pact —
  `::league pact precision`; same for Attack. Echo hits
  trigger neither.
- smallbatch/batch228.go + batch194_world.go: Fight Pits
  scoreboard — `::fightpits` and `fight-pits:scoreboard`
  {player, champion, participants, active, inside, wins}
  report the champion, round state and the asking
  player's wins; champion crowns now increment the
  persisted `fight-pits:wins`; logout mid-round removes
  the ghost participant and crowns a lone survivor of an
  active round (an emptied round deactivates). Arena
  scene remains a named gap.
- smallbatch/batch228.go + batch197_world.go: Barbarian
  Assault scoreboard — `::ba` and
  `barbarian-assault:scoreboard` {player, role, wave,
  queenKills, totalPoints, points, levels} report the
  asking player's current role/wave, per-role honour
  points and levels, and queen kills. Private arena
  scene remains a named gap.

## Remaining (named, not hidden)

Templated raid/minigame scenes, raid mode rooms,
scoreboard HUDs beyond the boss bar, Trouble Brewing,
Soul Wars, Last Man Standing, Clan Wars, Fight Pits and
Barbarian Assault, shared/PvP minigame instances, other
Demonic Pacts and combat masteries beyond echo/leech/
sparing/siphon/momentum/swift/greed/fury/ward/aegis/
precision, region classifier is a core-table
approximation (exact borders, underground and instance
tiles ungated), PvP-world map-flags bit (bit value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Maze/Pillory scenes, Moons camp
scene, chatbox-driven interfaces, in-process registries
(matchmaking queues, Soul Wars/LMS/Clan Wars/Fight Pits
counts included), Phase 200 engine-owned persistence
limits. None live/phone-verified.

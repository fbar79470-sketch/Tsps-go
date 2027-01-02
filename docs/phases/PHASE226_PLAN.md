# Phase 226 — Gap-fixing batch 26 (2027-01-02)

HEAD b376f44 (Phase 225, content 685/685, quests 198/198,
~122 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 225 remaining list. Highest impact fixable — walking
into a locked league region, two more Demonic Pacts, and a
Soul Wars souls score with scoreboard:

1. Walking into a locked league region was ungated:
   `::league travel` refused locked regions (Phase 224)
   but crossing the border on foot did not.
2. Other Demonic Pacts/combat masteries: only echo, leech,
   sparing, siphon and momentum existed; `::league pact`
   refused everything else.
3. Scoreboard HUDs beyond the boss bar and Trouble
   Brewing: Soul Wars tracked no team souls score and no
   in-game counts; players could not see either side.

## Fixes

- smallbatch/batch226.go + batch199_world.go: locked-region
  walking gate — a core-table region classifier over surface
  tiles (unknown/underground/instance tiles classify as no
  region and stay open); on a map-square crossing into a
  locked region from an unlocked or unclassified tile, a
  league character is put back on the tile they crossed
  from, their route is cleared, they are told the region is
  locked, and `league:region-blocked` is emitted. Already
  inside a locked region (spawn/teleport) is never trapped:
  crossings out, or between locked regions, stay open.
  Non-league characters are never gated.
- smallbatch/batch226.go + batch223.go: swift pact —
  `::league pact swift`; a landed accurate hit restores 5%
  run energy (core table), capped at 100. Greed pact —
  `::league pact greed`; a landed accurate hit pays coins
  equal to a tenth of its total (min 1, core table). Echo
  hits trigger neither.
- smallbatch/batch226.go + batch199_world.go: Soul Wars
  souls score and scoreboard — joining through a portal
  registers the player in the shared red/blue counts
  (rejoining moves the registration, logout removes it);
  `soul-wars:offer-soul` {player, accepted, red, blue}
  offers a soul for the player's team while inside;
  `::soulwars score` and `soul-wars:scoreboard` {player,
  red, blue, redPlayers, bluePlayers, leader, team} report
  souls, counts, the leader (or level) and the player's
  team. Scores reset when the last registered player
  leaves. Avatar/graveyard scene remains a named gap.

## Remaining (named, not hidden)

Templated raid/minigame scenes, raid mode rooms,
scoreboard HUDs beyond the boss bar, Trouble Brewing and
Soul Wars, shared/PvP minigame instances, other Demonic
Pacts and combat masteries beyond echo/leech/sparing/
siphon/momentum/swift/greed, region classifier is a
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (bit
value unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, Maze/Pillory scenes, Moons camp
scene, chatbox-driven interfaces, in-process registries
(matchmaking queues, Soul Wars counts included), Phase 200
engine-owned persistence limits. None live/phone-verified.

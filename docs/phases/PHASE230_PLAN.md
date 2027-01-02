# Phase 230 — Gap-fixing batch 30 (2027-01-02)

HEAD 52ebe79 (Phase 229, content 685/685, quests 198/198,
~110 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 229 remaining list. Highest impact fixable — two
more Demonic Pacts, a Pyramid Plunder scoreboard with no
ghost run, and a Volcanic Mine scoreboard with no ghost
session:

1. Other Demonic Pacts/combat masteries: only echo, leech,
   sparing, siphon, momentum, swift, greed, fury, ward,
   aegis, precision, focus and sorcery existed;
   `::league pact` refused everything else, and Prayer/
   Agility had no boost pact beside the five combat stats.
2. Scoreboard HUDs beyond the boss bar: Pyramid Plunder
   tracked run room/plays/grand gold chests with no
   scoreboard, and a logout mid-run left the persisted run
   room set for the next session.
3. Scoreboard HUDs beyond the boss bar: Volcanic Mine
   tracked banked points/throws/larger vessel with no
   scoreboard; the in-mine session lived in a plugin
   closure (unreportable) and a logout inside left a ghost
   session entry.

## Fixes

- smallbatch/batch230.go + batch223.go: devotion pact —
  `::league pact devotion`; a landed accurate hit raises
  current Prayer by 1, capped at max+5 (core table),
  never lowering a higher boost. Endurance pact —
  `::league pact endurance`; same for Agility. Echo hits
  trigger neither.
- smallbatch/batch230.go + batch196_world.go: Pyramid
  Plunder scoreboard — `::pyramid` and
  `pyramid-plunder:scoreboard` {player, room, inRun,
  played, grandGoldChests, deepestRoom, nextRoomLevel}
  report the asking player's standing; logout mid-run
  clears the run room. Timed-room scene remains a named
  gap.
- smallbatch/batch230.go + batch196_world.go: Volcanic
  Mine scoreboard — `::volcanic` and
  `volcanic-mine:scoreboard` {player, points,
  sessionPoints, inside, playersInside, throws,
  largerVessel, throwCap} report banked and in-mine
  standing; the session registry moves to package level
  so it can be reported, and logout inside banks the
  session points (no exit XP) and clears the session.
  Vent/boulder scene remains a named gap.

## Remaining (named, not hidden)

Templated raid/minigame scenes, raid mode rooms,
scoreboard HUDs beyond the boss bar, Trouble Brewing,
Soul Wars, Last Man Standing, Clan Wars, Fight Pits,
Barbarian Assault, Bounty Hunter, Mage Training Arena,
Pyramid Plunder and Volcanic Mine, shared/PvP minigame
instances, other Demonic Pacts and combat masteries
beyond echo/leech/sparing/siphon/momentum/swift/greed/
fury/ward/aegis/precision/focus/sorcery/devotion/
endurance, region classifier is a core-table
approximation (exact borders, underground and instance
tiles ungated), PvP-world map-flags bit (bit value
unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Maze/Pillory
scenes, Moons camp scene, chatbox-driven interfaces,
in-process registries (matchmaking queues, Soul Wars/
LMS/Clan Wars/Fight Pits/Volcanic Mine counts included),
Phase 200 engine-owned persistence limits. None
live/phone-verified.

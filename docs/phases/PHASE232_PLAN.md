# Phase 232 — Gap-fixing batch 32 (2027-01-02)

HEAD 4acfa97 (Phase 231, content 685/685, quests 198/198,
~104 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 231 remaining list. Highest impact fixable — two
more Demonic Pacts (the gathering skills), a Fishing
Trawler scoreboard with no ghost voyage, and a Shades of
Mort'ton scoreboard:

1. Other Demonic Pacts/combat masteries: only echo, leech,
   sparing, siphon, momentum, swift, greed, fury, ward,
   aegis, precision, focus, sorcery, devotion, endurance,
   vitality and reaper existed; `::league pact` refused
   everything else, and the gathering skills had no boost
   pact beside the combat-adjacent stats.
2. Scoreboard HUDs beyond the boss bar: Fishing Trawler
   tracked contribution points, the at-sea flag and the
   banked dock-net reward with no scoreboard, and a logout
   mid-voyage left the at-sea flag and points set (sea
   actions still paid out ashore).
3. Scoreboard HUDs beyond the boss bar: Shades of Mort'ton
   tracked lit funeral pyres with no scoreboard, and
   catacomb chest loot was untracked.

## Fixes

- smallbatch/batch232.go + batch223.go: delver pact —
  `::league pact delver`; a landed accurate hit raises
  current Mining by 1, capped at max+5 (core table),
  never lowering a higher boost. Forager pact —
  `::league pact forager`; same for Woodcutting. Echo
  hits trigger neither.
- smallbatch/batch232.go + batch196.go: Fishing Trawler
  scoreboard — `::trawler` and
  `fishing-trawler:scoreboard` {player, points, atSea,
  shareEarned, reward, fishInNet} report the asking
  player's standing; logout mid-voyage ends the voyage
  (flag/points cleared), banking the catch share exactly
  as the gangplank return does when the 50-point minimum
  was met, an already-banked reward stands. Trawler sea
  scene remains a named gap.
- smallbatch/batch232.go + batch195.go: Shades of Mort'ton
  scoreboard — `::shades` and
  `shades-of-mortton:scoreboard` {player, pyresLit,
  chestsOpened, chestCoins} report lit pyres and catacomb
  chest loot; the chest handler now persists the chest
  counters. Catacombs scene remains a named gap.

## Remaining (named, not hidden)

Templated raid/minigame scenes, raid mode rooms,
scoreboard HUDs beyond the boss bar, Trouble Brewing,
Soul Wars, Last Man Standing, Clan Wars, Fight Pits,
Barbarian Assault, Bounty Hunter, Mage Training Arena,
Pyramid Plunder, Volcanic Mine, Tempoross, Nightmare
Zone, Fishing Trawler and Shades of Mort'ton,
shared/PvP minigame instances, other Demonic Pacts and
combat masteries beyond echo/leech/sparing/siphon/
momentum/swift/greed/fury/ward/aegis/precision/focus/
sorcery/devotion/endurance/vitality/reaper/delver/
forager, region classifier is a core-table approximation
(exact borders, underground and instance tiles ungated),
PvP-world map-flags bit (bit value unverified), Trouble
Brewing vat scene, Soul Wars avatar/graveyard scene, LMS
fog/load-out scene, Clan Wars arena scene, Fight Pits
arena scene, Barbarian Assault arena scene, Bounty
Hunter crater scene, Mage Training Arena room scenes,
Pyramid Plunder timed-room scene, Volcanic Mine
vent/boulder scene, Tempoross cove scene, Nightmare Zone
dream arena scene, Fishing Trawler sea scene, Shades of
Mort'ton catacombs scene, Maze/Pillory scenes, Moons camp
scene, chatbox-driven interfaces, in-process registries
(matchmaking queues, Soul Wars/LMS/Clan Wars/Fight
Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits. None live/phone-verified.

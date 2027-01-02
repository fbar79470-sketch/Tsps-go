# Phase 238 — Gap-fixing batch 38 (2027-01-02)

HEAD 763a4fc (Phase 237, content 685/685, quests 198/198,
~86 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 237 remaining list. Highest impact fixable — the
last two Demonic Pacts (Farming/Construction were the
only skills with no boost pact), a Barrows scoreboard
whose lifetime points/kills survive the fresh-run reset,
and a Tears of Guthix scoreboard whose lifetime
visits/tears survive the last-visit overwrite:

1. Other Demonic Pacts/combat masteries: only echo, leech,
   sparing, siphon, momentum, swift, greed, fury, ward,
   aegis, precision, focus, sorcery, devotion, endurance,
   vitality, reaper, delver, forager, angler, trapper,
   pilferer, runesmith, alchemist, artisan, chef, forger,
   pyre and fletcher existed; `::league pact` refused
   everything else, and Farming/Construction had no boost
   pact — the last two skills without one.
2. Scoreboard HUDs beyond the boss bar: Barrows tracked
   reward points, tunnel kills, brothers killed and the
   lifetime chest count with no scoreboard, and a fresh
   run after looting reset points and kills with no
   lifetime record of either.
3. Scoreboard HUDs beyond the boss bar: Tears of Guthix
   tracked only the personal best and overwrote the
   last-visit record on drinking, so visits and tears
   collected had no lifetime record and no scoreboard.

## Fixes

- smallbatch/batch238.go + batch223.go: grove pact —
  `::league pact grove`; a landed accurate hit raises
  current Farming by 1, capped at max+5 (core table),
  never lowering a higher boost. Mason pact —
  `::league pact mason`; same for Construction. Echo
  hits trigger neither. Every skill now has a boost pact.
- barrows/scoreboard238.go + run.go: Barrows scoreboard
  — `::barrows` and `barrows:scoreboard` {player, chests,
  pointsEarned, killsEarned, points, kills,
  brothersKilled, brothersTotal, tunnel, looted} report
  the standing (read-only; asking starts no run);
  looting the chest counts the run's points and tunnel
  kills into persisted lifetime totals (never counted
  before).
- tearsofguthix/scoreboard238.go + cave.go: Tears of
  Guthix scoreboard — `::tears` and
  `tears-of-guthix:scoreboard` {player, visits,
  tearsCollected, personalBest, stories, lastVisitDay}
  report the standing; drinking counts the visit and its
  tears into persisted lifetime totals (never counted
  before; a zero-tear drink still counts the visit).

## Remaining (named, not hidden)

Templated raid/minigame scenes, raid mode rooms,
scoreboard HUDs beyond the boss bar, Trouble Brewing,
Soul Wars, Last Man Standing, Clan Wars, Fight Pits,
Barbarian Assault, Bounty Hunter, Mage Training Arena,
Pyramid Plunder, Volcanic Mine, Tempoross, Nightmare
Zone, Fishing Trawler, Shades of Mort'ton, Wintertodt,
Guardians of the Rift, Rogues' Den, Hallowed Sepulchre,
Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts and
combat masteries beyond echo/leech/sparing/siphon/
momentum/swift/greed/fury/ward/aegis/precision/focus/
sorcery/devotion/endurance/vitality/reaper/delver/
forager/angler/trapper/pilferer/runesmith/alchemist/
artisan/chef/forger/pyre/fletcher/grove/mason (boost
pacts now cover every skill), region classifier is a
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (bit
value unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing
Trawler sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Brimhaven flashing-pillar scene,
Blast Furnace machinery jobs, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries (matchmaking queues, Soul Wars/LMS/Clan
Wars/Fight Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits.
None live/phone-verified.

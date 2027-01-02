# Phase 248 — Gap-fixing batch 48 (2027-01-02)

HEAD c8983ec (Phase 247, content 685/685, quests 198/198,
~56 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 247 remaining list. Boost pacts cover every skill
and the minigame scoreboards are done, so this batch is
three more standings whose record was menu/pilot-bound
or product-only:

1. Scoreboard HUDs beyond the boss bar: Gnome Gliders
   flights left no record — the previous stop was visible
   only as the pilots' "Glider-to" option, and locked
   stops (Feldip Hills, Ape Atoll) were indistinguishable
   from unlocked ones away from the map.
2. Scoreboard HUDs beyond the boss bar: Spirit Trees
   trips left no record — only the last destination was
   remembered, visible only in the travel menu, and which
   of the fourteen trees were available (grown patches,
   house tree, quest/skill gates) was menu-only.
3. Scoreboard HUDs beyond the boss bar: Bolt Enchanting
   bolts were visible only as the product in the
   inventory; casts, bolts and Magic XP earned left no
   record, and gem unlocks were spellbook/menu-only.

## Fixes

- gnomegliders/scoreboard248.go + gnomegliders.go: Gnome
  Gliders scoreboard — `::glider` and
  `gnome-gliders:scoreboard` {player, flights,
  quickFlights, lastFrom, lastTo, previousDestination,
  previousIndex, destinationsTotal, destinationsUnlocked,
  destinationsLocked, grandTreeComplete, currentStop,
  atStop, flying, mapOpen, pilotsTotal} report the
  standing anywhere; a departure counts the flight, quick
  flag and route lifetime (a refused departure counts
  nothing).
- spirittrees/scoreboard248.go + spirittrees.go: Spirit
  Trees scoreboard — `::spirittree` and
  `spirit-trees:scoreboard` {player, trips, lastFrom,
  lastDestination, lastDestinationIndex, treesTotal,
  treesAvailable, grownAvailable, grownTotal,
  houseTreeBuilt, networkUnlocked,
  strongholdLeaveUnlocked, currentTree, atTree, menuOpen}
  report the standing; a departure counts the trip and
  origin lifetime (a refused departure counts nothing).
- boltenchanting/scoreboard248.go + cast.go +
  boltenchanting.go: Bolt Enchanting scoreboard —
  `::bolts` and `bolt-enchanting:scoreboard` {player,
  boltsEnchanted, casts, xpEarned, lastGem, lastInputID,
  lastOutputID, magicLevel, gemsUnlocked, gemsTotal,
  recipesTotal, nextGem, nextGemLevel, enchantableHeld,
  enchantedHeld, cosmicRunesHeld, enchanting,
  setsRemaining} report the standing; a successful cast
  counts its bolts and granted XP lifetime (a refused
  cast counts nothing).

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
pacts cover every skill), region classifier is a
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

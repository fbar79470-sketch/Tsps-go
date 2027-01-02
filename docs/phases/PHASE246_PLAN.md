# Phase 246 — Gap-fixing batch 46 (2027-01-02)

HEAD 6f6faf7 (Phase 245, content 685/685, quests 198/198,
~62 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 245 remaining list. Boost pacts cover every skill
and the minigame scoreboards are done, so this batch is
three more standings whose record was message/menu/
trader-bound or spent without a lifetime total:

1. Scoreboard HUDs beyond the boss bar: Agility lap
   counts were visible only in the lap-counter message
   (and only while Grace's counter was on), marks of
   grace held were an inventory/bank count with no
   lifetime collected record, and the mark cooldown
   was invisible.
2. Scoreboard HUDs beyond the boss bar: Sawmill planks
   made were visible only in the inventory, coins and
   coupons spent left no record, and the remembered
   amount was menu-only.
3. Scoreboard HUDs beyond the boss bar: Charter Ships
   voyages and fares paid left no record — only the
   previous destination and skip-confirmation persisted,
   both visible only at a trader.

## Fixes

- agility/scoreboard246.go + marks.go + hooks.go:
  Agility scoreboard — `::agility` and
  `agility:scoreboard` {player, totalLaps,
  coursesLapped, bestCourse, bestCourseLaps, marksHeld,
  marksBanked, marksCollected,
  markCooldownMinutesLeft, lapCounterOff, pyramidTop}
  report the standing anywhere; a credited course mark
  counts into the persisted lifetime total (dropped
  marks count nothing).
- sawmill/scoreboard246.go + sawmill.go: Sawmill
  scoreboard — `::sawmill` and `sawmill:scoreboard`
  {player, planksMade, coinsSpent, couponsRedeemed,
  vouchersUsed, logsHeld, planksHeld, coinsHeld,
  lastAmount, cheapestPlank, cheapestCost} report the
  standing; a conversion counts its planks, coins,
  coupons and vouchers lifetime (refused counts
  nothing).
- charterships/scoreboard246.go + charterships.go:
  Charter Ships scoreboard — `::charter` and
  `charter-ships:scoreboard` {player, voyages,
  coinsSpent, previousDestination,
  previousDestinationName, currentPort,
  currentPortName, atPort, skipConfirmation,
  destinationsTotal, destinationsAvailable, coinsHeld}
  report the standing; a paid fare counts the voyage
  and coins lifetime (unpaid counts nothing).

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

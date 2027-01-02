# Phase 247 — Gap-fixing batch 47 (2027-01-02)

HEAD d9df0cc (Phase 246, content 685/685, quests 198/198,
~59 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 246 remaining list. Boost pacts cover every skill
and the minigame scoreboards are done, so this batch is
three more standings whose record was interface/menu-bound
or capped without a lifetime total:

1. Scoreboard HUDs beyond the boss bar: Grand Exchange
   trade history is capped at 40 rows, so lifetime trades,
   quantities, coin totals and tax paid aged out with the
   rows, and the standing was visible only inside the
   exchange interface.
2. Scoreboard HUDs beyond the boss bar: Magic Carpets
   flights and fares paid left no record — the fare was
   travel-menu-only at a station, and a free Desert-diary
   flight was indistinguishable from never having flown.
3. Scoreboard HUDs beyond the boss bar: Enchant Jewellery
   pieces were visible only as the product in the
   inventory; casts, pieces and Magic XP earned left no
   record, and spell unlocks were spellbook-only.

## Fixes

- grandexchange/scoreboard247.go + core.go +
  grandexchange.go: Grand Exchange scoreboard —
  `::exchange` and `grand-exchange:scoreboard` {player,
  trades, buys, sells, buyQuantity, sellQuantity, buyTotal,
  sellTotal, taxPaid, historyEntries, historyLimit,
  activeOffers, finishedOffers, abortedOffers, slotsTotal,
  slotsFree, coinsHeld} report the standing anywhere; a
  recorded history row counts into the persisted lifetime
  totals (unfinished/aborted offers count nothing).
- magiccarpets/scoreboard247.go + magiccarpets.go: Magic
  Carpets scoreboard — `::carpet` and
  `magic-carpets:scoreboard` {player, flights, coinsSpent,
  freeFlights, lastFrom, lastFromName, lastTo, lastToName,
  currentStation, currentStationName, atStation, riding,
  currentFare, destinationsFromHere, stationsTotal,
  routesTotal, coinsHeld} report the standing; a departure
  counts the flight, fare and route lifetime (a refused
  departure counts nothing).
- enchantjewellery/scoreboard247.go + cast.go +
  enchantjewellery.go: Enchant Jewellery scoreboard —
  `::enchant` and `enchant-jewellery:scoreboard` {player,
  piecesEnchanted, casts, xpEarned, lastSpell, lastItemID,
  lastProductID, magicLevel, spellsUnlocked, spellsTotal,
  nextSpell, nextSpellLevel, enchantableHeld,
  cosmicRunesHeld} report the standing; a successful cast
  counts its pieces and granted XP lifetime (a refused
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

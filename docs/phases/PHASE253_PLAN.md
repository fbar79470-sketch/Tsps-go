# Phase 253 — Gap-fixing batch 53 (2027-01-02)

HEAD 640799c (Phase 252, content 685/685, quests 198/198,
~41 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 252 remaining list. Boost pacts cover every skill
and the minigame scoreboards are done, so this batch is
three more standings whose record was on-the-item/at-the-
object only:

1. Scoreboard HUDs beyond the boss bar: jewellery charges
   were visible only in the Check line on the piece
   itself, and teleports, spent charges and recharges
   left no record.
2. Scoreboard HUDs beyond the boss bar: bones buried,
   ashes scattered and altar recharges were visible only
   in the moment, and current Prayer points were
   skills-tab only.
3. Scoreboard HUDs beyond the boss bar: teleport tablets
   broken and Wilderness warnings answered left no
   record, and tablets carried / warnings still on were
   inventory/All-Settings only.

## Fixes

- jewellery/scoreboard253.go + jewellery.go + recharge.go:
  charged jewellery scoreboard — `::jewellery` and
  `jewellery:scoreboard` {player, teleports, chargesUsed,
  crumbles, checks, piecesRecharged, eternalCreated,
  rechargeSpellCasts, lastPiece, lastDestination,
  piecesHeld, piecesWorn, chargedPieces, spentPieces,
  eternalPieces, totalCharges, kindsHeld, kinds,
  wealthWorn, wealthAutoCollect} report the standing
  anywhere; a teleport that arrives, a finite charge
  spent (and a crumble), a Check and a piece actually
  recharged at a fountain/totem or by Recharge
  Dragonstone count lifetime (a refused recharge counts
  nothing).
- prayer/scoreboard253.go + bury.go + ground.go +
  altars.go + prayer.go: Prayer scoreboard — `::prayer`
  and `prayer:scoreboard` {player, bonesBuried,
  groundBonesBuried, remoteBuried, totalBuried,
  ashesScattered, xpEarned, altarPrays, pointsRestored,
  fullAltarPrays, lastBoneID, prayerLevel, currentPoints,
  maxPoints, pointsMissing, full, bonesHeld, ashesHeld,
  burying, buryWithoutAsking} report the standing; a bone
  actually consumed (hand, ground-only or remote
  bonecrusher/altar/league), ashes actually scattered,
  XP actually granted and an altar pray that restores
  (or finds Prayer full, counted separately) count
  lifetime.
- spellteleports/scoreboard253.go + spellteleports.go:
  spell teleport scoreboard — `::tablets` and
  `spell-teleports:scoreboard` {player, tabletsBroken,
  tabletRefusals, warningsShown, warningsConfirmed,
  warningsDeclined, lastTablet, tabletsHeld,
  tabletKindsHeld, tabletKinds, houseTabletsHeld,
  tabletKindsTotal, warningsOn, warningsTotal,
  warningSpellsOn, magicLevel} report the standing; a
  tablet actually broken, a refused break (Magic level,
  house refusal, teleport gates) and a Wilderness
  warning shown, confirmed or declined count lifetime.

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

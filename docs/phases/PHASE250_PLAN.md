# Phase 250 — Gap-fixing batch 50 (2027-01-02)

HEAD c2a6e38 (Phase 249, content 685/685, quests 198/198,
~50 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 249 remaining list. Boost pacts cover every skill
and the minigame scoreboards are done, so this batch is
three more standings whose record was gate/prompt/
at-the-object only:

1. Scoreboard HUDs beyond the boss bar: Shantay Pass
   crossings, passes bought/taken, jailings and lock
   picks left no record — whether the player may enter
   the desert, warnings seen and jailed/escaped/prisoner
   standing were visible only at the gate or in the cell.
2. Scoreboard HUDs beyond the boss bar: Drakan's
   medallion teleports left no record — unlocked
   destinations were prompt-only, and Slepey tablets
   inspected or crumbled were gone without a trace.
3. Scoreboard HUDs beyond the boss bar: Greegree
   transforms left no record — the current form answered
   only the greegree:form query, and wrenches and refused
   equips were gone without a trace.

## Fixes

- shantaypass/scoreboard250.go + shantaypass.go: Shantay
  Pass scoreboard — `::shantay` and
  `shantay-pass:scoreboard` {player, crossings,
  desertEntries, desertExits, passesBought, passesTaken,
  finesPaid, jailings, portSarimTransfers, escapes,
  pickAttempts, locksPicked, lastCrossing, met, jailed,
  escaped, portSarimPrisoner, warningsShown, warningOff,
  passesHeld, coinsHeld, bankedCoins, canEnterDesert,
  eliteDiary, wearsDesertRobes, inShantayCell,
  inPortSarimCell, atGate, membersWorld, passPrice}
  report the standing anywhere; a completed crossing,
  purchase, fine, jailing, transfer, escape and pick
  attempt count lifetime (a refused crossing or purchase
  counts nothing).
- drakansmedallion/scoreboard250.go +
  drakansmedallion.go: Drakan's medallion scoreboard —
  `::drakan` and `drakan-medallion:scoreboard` {player,
  teleports, lastDestination, slepeUnlocks,
  tabletsInspected, sparesCrumbled, lockedAttempts,
  destinationsUnlocked, destinationsTotal, unlocked,
  slepeUnlocked, castleShrinePrayed, medallionHeld,
  medallionWorn, tabletsHeld, wildernessLimit} report
  the standing; a teleport proceeding past the confirm
  flow, a Slepe unlock, a tablet inspection and a
  crumbled spare count lifetime (a refused or locked
  teleport counts no teleport).
- greegrees/scoreboard250.go + greegrees.go: Greegrees
  scoreboard — `::greegree` and `greegree:scoreboard`
  {player, transforms, reverts, wrenches,
  equipRefusals, lastForm, formsTotal, form,
  transformed, walkOnly, npcID, wornGreegreeID,
  wornForm, greegreesHeld, formsHeld, inTransformZone,
  inApeAtoll, monkeyMadnessII, bootstrapped} report the
  standing; a non-silent transform to a new form, a
  revert, a wrench and a refused equip count lifetime
  (the silent bootstrap re-apply counts nothing).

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

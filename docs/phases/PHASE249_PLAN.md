# Phase 249 — Gap-fixing batch 49 (2027-01-02)

HEAD 5efcf5e (Phase 248, content 685/685, quests 198/198,
~53 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 248 remaining list. Boost pacts cover every skill
and the minigame scoreboards are done, so this batch is
three more standings whose record was gate/product/
at-the-object only:

1. Scoreboard HUDs beyond the boss bar: Eagle Transport
   flights left no record — quest completion and the rope
   were visible only at the eagle, and which eyrie the
   player stood in was nowhere reported.
2. Scoreboard HUDs beyond the boss bar: Crafting Spells
   products were visible only in the inventory; casts,
   items made and Magic/Crafting XP earned left no
   record, and spell unlocks were spellbook-only.
3. Scoreboard HUDs beyond the boss bar: Dwarf Cannon
   setups, shots and damage left no record — the placed
   cannon's stage, load and decay were visible only at
   the cannon, and balls spent were gone without a trace.

## Fixes

- eagletransport/scoreboard249.go + flight.go +
  eagletransport.go: Eagle Transport scoreboard —
  `::eagles` and `eagle-transport:scoreboard` {player,
  flights, outboundFlights, returnFlights, lastFrom,
  lastTo, questComplete, ropeHeld, eyriesTotal,
  destinationsTotal, currentEyrie, atEyrie, travelling,
  desertUnblocked, vineStage} report the standing
  anywhere; a departure counts the flight, direction and
  route lifetime (a refused departure counts nothing).
- craftingspells/scoreboard249.go + chargeorbs.go +
  lunar.go + craftingspells.go: Crafting Spells
  scoreboard — `::craftspells` and
  `crafting-spells:scoreboard` {player, casts, orbCasts,
  lunarCasts, itemsMade, magicXpEarned,
  craftingXpEarned, lastSpell, magicLevel,
  spellsUnlocked, spellsTotal, nextSpell,
  nextSpellLevel, unpoweredOrbsHeld, chargedOrbsHeld,
  flaxHeld, hidesHeld, sandHeld, charging,
  chargingSpell, queuedSpell} report the standing; a
  successful cast counts its items and granted XP
  lifetime (a refused or queued cast counts nothing
  until it lands). spinOrTan/superglass/castEffect now
  return items made and Crafting XP granted.
- dwarfcannon/scoreboard249.go + setup.go + firing.go +
  dwarfcannon.go: Dwarf Cannon scoreboard — `::cannon`
  and `dwarf-cannon:scoreboard` {player, setups, shots,
  steelShots, graniteShots, damageDealt,
  rangedXpEarned, lastKind, placed, kind, stage, broken,
  firing, ballsLoaded, steelLoaded, graniteLoaded,
  capacity, loadX, steelBallsHeld, graniteBallsHeld,
  partsHeld, ticksToBreak} report the standing; a
  completed setup, each shot fired (with its rolled
  damage) and the Ranged XP a resolved hit pays count
  lifetime (a refused setup counts nothing).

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

# Phase 245 — Gap-fixing batch 45 (2027-01-02)

HEAD 4dd11e6 (Phase 244, content 685/685, quests 198/198,
~65 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 244 remaining list. Boost pacts cover every skill
and the minigame scoreboards are done, so this batch is
three more standings whose record was dialogue/object-
bound or spent/reset:

1. Scoreboard HUDs beyond the boss bar: Mahogany Homes
   Carpenter points were spent in Amy's reward shop and
   the contract standing (active home/tier, work left,
   contracts completed) was visible only in contractor
   dialogue and the completion message — no player
   scoreboard, no lifetime points-earned record, and
   rewards affordable were never derived.
2. Scoreboard HUDs beyond the boss bar: Motherlode Mine
   nuggets held, sack ore, pay-dirt washing and Percy's
   three unlocks were visible only at the sack, the
   machine HUD and Percy's dialogue — no player
   scoreboard, no lifetime nuggets-collected record,
   and the distance to the next unlock was never
   derived.
3. Scoreboard HUDs beyond the boss bar: Tai Bwo Wannai
   Cleanup village favour was visible only in the hack
   message and Gabooty's dialogue, favour spent erased
   the earning record, and the distance to Gabooty's
   60% trading gate was never derived.

## Fixes

- construction/scoreboard245.go + mahoganyhomes.go:
  Mahogany Homes scoreboard — `::mahogany` and
  `mahogany-homes:scoreboard` {player, points,
  pointsEarned, contractsCompleted, contractsCap,
  activeContract, contractHome, contractCity,
  contractTier, contractTierIndex, contractRemaining,
  contractWorkTotal, lastTier, lastTierIndex,
  rewardsAffordable, rewardsTotal} report the standing
  anywhere; a finished contract counts its credited
  points into the persisted lifetime total (shop
  spending counts nothing, repeat rewards count
  nothing).
- areas/scoreboard245.go + motherlode.go: Motherlode
  Mine scoreboard — `::motherlode` and
  `motherlode:scoreboard` {player, nuggets,
  nuggetsCollected, sackTotal, sackCapacity, sackSpace,
  nuggetsInSack, payDirtHeld, payDirtWashing,
  upperLevel, biggerSack, upperHopper, unlocksOwned,
  unlocksTotal, nextUnlock, nextUnlockCost,
  nuggetsToNextUnlock, inMine} report the standing;
  searching the sack counts the nuggets actually
  collected lifetime (read-only otherwise, state not
  allocated).
- smallbatch/batch245.go + batch196_world.go: Tai Bwo
  Wannai Cleanup scoreboard — `::taibwo` and
  `tai-bwo-wannai-cleanup:scoreboard` {player,
  favourPoints, favourMax, favourPercentage,
  favourEarned, gabootyGate, gabootyUnlocked,
  percentageToGabooty, pointsToGabooty, askedGabooty}
  report the standing; a favour gain counts its capped
  credited points lifetime (spending counts nothing).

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

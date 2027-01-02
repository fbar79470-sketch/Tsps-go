# Phase 244 — Gap-fixing batch 44 (2027-01-02)

HEAD e465f9e (Phase 243, content 685/685, quests 198/198,
~68 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 243 remaining list. Boost pacts cover every skill
and the minigame scoreboards are done, so this batch is
three more standings whose record was dialogue/object-
bound or spent/reset:

1. Scoreboard HUDs beyond the boss bar: Mage Arena
   god-spell charging (casts toward the 100 each spell
   needs), cape receipt and Mage Arena II remains held
   were visible only through the refusal message, the
   statues and Kolodion — no player scoreboard, and
   spells unlocked against the total were never derived.
2. Scoreboard HUDs beyond the boss bar: Hunter rumours
   completed, assignments held, guild outfit pieces and
   quetzal-whistle blueprint progress were visible only
   in guild dialogue and sack rewards — no player
   scoreboard, and the distance to the 100/250-rumour
   torn-blueprint thresholds was never derived.
3. Scoreboard HUDs beyond the boss bar: Tithe Farm
   reward points were spent in Gricoller's shop (and
   refunded for outfit pieces) and the sack score reset
   on leaving — no player scoreboard, no lifetime
   points-earned or fruit-deposited record.

## Fixes

- magearena/scoreboard244.go + magearena.go: Mage Arena
  scoreboard — `::magearena` and `mage-arena:scoreboard`
  {player, castsRequired, saradominCharges,
  saradominUnlocked, guthixCharges, guthixUnlocked,
  zamorakCharges, zamorakUnlocked, spellsUnlocked,
  spellsTotal, capeReceived, remainsHeld, remainsTotal}
  report the standing anywhere; read-only (derived from
  the persisted charge counters, cape flag and
  components bits; charges clamped at the requirement).
- hunter/scoreboard244.go + hunter.go: Hunter rumours
  scoreboard — `::rumours` and
  `hunter-rumours:scoreboard` {player, completed,
  assignments, activeHunter, activeTier, outfitPieces,
  outfitTotal, outfitComplete, enhanced, perfected,
  tornEnhanced, tornPerfected, rumoursToEnhanced,
  rumoursToPerfected} report the standing; read-only
  (the stored rumour state is read without allocating
  or defaulting it).
- farming/scoreboard244.go + farming.go + tithe.go:
  Tithe Farm scoreboard — `::tithe` and
  `tithe-farm:scoreboard` {player, points, pointsCap,
  pointsEarned, fruitDeposited, sackScore,
  bologaUnlocked, inFarm} report the standing; a fruit
  deposit counts its capped credited points and fruit
  into the persisted lifetime totals (never counted
  before; outfit refunds count nothing).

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

# Phase 243 — Gap-fixing batch 43 (2027-01-02)

HEAD 8a78f19 (Phase 242, content 685/685, quests 198/198,
~71 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 242 remaining list. Boost pacts cover every skill
and the minigame scoreboards are done, so this batch is
three more standings whose record was interface-bound:

1. Scoreboard HUDs beyond the boss bar: the PvP record
   (kills, deaths, streaks, Elo) was visible only in the
   custom Character Summary side journal — off unless
   enabled, interface transport still a named gap — plus
   the `pvp:stats` plugin query. No player scoreboard,
   and total kills/deaths were never derived.
2. Scoreboard HUDs beyond the boss bar: Fairy Ring
   travel-log progress was visible only inside the
   dial/travel-log interfaces at a ring — no player
   scoreboard, and codes used against the destination
   total (or the remainder) were never derived.
3. Scoreboard HUDs beyond the boss bar: which gated
   prayers were unlocked was visible only in the prayer
   book — no player scoreboard, and the unlocked count
   against the gated total was never derived.

## Fixes

- smallbatch/batch243.go + batch188.go: PvP scoreboard
  — `::pvp` and `pvp:scoreboard` {player, playerKills,
  botKills, totalKills, pvpDeaths, botDeaths,
  otherDeaths, totalDeaths, kdr, elo, killstreak,
  playerKillstreak, botKillstreak} report the standing
  anywhere; read-only (derived from the persisted
  `pvp:*` counters).
- fairyrings/scoreboard243.go + fairyrings.go: Fairy
  Ring scoreboard — `::fairyrings` and
  `fairy-rings:scoreboard` {player, codesUsed,
  codesTotal, codesRemaining, favourites,
  favouritesMax, lastCode} report the standing;
  read-only (derived from the stored used/favourites/
  last records and the loaded ring table; placeholder
  combinations with no destination do not count).
- prayerunlocks/scoreboard243.go + prayerunlocks.go:
  Prayer unlocks scoreboard — `::prayers` and
  `prayer-unlocks:scoreboard` {player, scrollsUnlocked,
  scrollsTotal, lockingUnlocked, lockingTotal,
  upgradesUnlocked, upgradesTotal, preserve, rigour,
  augury, deadeye, mysticvigour, knightWaves,
  gatedUnlocked, gatedTotal} report the standing;
  read-only (the effective unlock state the book shows,
  live bypasses included, exactly as syncUnlocks sends
  it; never a grant).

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

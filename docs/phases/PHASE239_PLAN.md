# Phase 239 — Gap-fixing batch 39 (2027-01-02)

HEAD c81a3b5 (Phase 238, content 685/685, quests 198/198,
~83 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 238 remaining list. Boost pacts now cover every
skill, so this batch is three scoreboards whose lifetime
record was erased by a reset/claim or never reported:

1. Scoreboard HUDs beyond the boss bar: God Wars essence
   was wiped on climbing down into the dungeon and spent
   at the boss doors, and the four generals' kill counts
   lived only in their varps — no scoreboard, no lifetime
   essence-earned record.
2. Scoreboard HUDs beyond the boss bar: Ectofuntus
   unclaimed ecto-tokens were zeroed when a ghost disciple
   handed them over — no scoreboard, no lifetime record
   of tokens earned or worships performed.
3. Scoreboard HUDs beyond the boss bar: Treasure Trails
   completed-casket counts were tracked per tier and STASH
   units built persisted, but nothing reported the
   standing — no total across tiers, no scoreboard.

## Fixes

- godwars/scoreboard239.go + dungeon.go + godwars.go:
  God Wars scoreboard — `::godwars` and
  `godwars:scoreboard` {player, essenceEarned, totalKills,
  bandos/armadyl/saradomin/zamorak Kills+Essence,
  ancientEssence, doorEssenceRequired} report the
  standing; a follower kill granting essence counts the
  persisted lifetime essence-earned total (never counted
  before; the admin `::essence` set counts nothing).
- ectofuntus/scoreboard239.go + worship.go +
  ectofuntus.go: Ectofuntus scoreboard — `::ecto` and
  `ectofuntus:scoreboard` {player, tokens, tokensCap,
  tokensEarned, worships, grinderStatus, grinderBone}
  report the standing; worshipping counts its 5 tokens
  and itself into persisted lifetime totals (never
  counted before, claiming no longer erases the record).
- treasuretrails/scoreboard239.go + register.go: Treasure
  Trails scoreboard — `::clues` and
  `treasure-trails:scoreboard` {player, beginner, easy,
  medium, hard, elite, master, total, stashBuilt} report
  per-tier completions, the total and STASH units built
  (read-only; asking opens nothing).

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

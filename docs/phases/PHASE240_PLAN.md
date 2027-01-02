# Phase 240 — Gap-fixing batch 40 (2027-01-02)

HEAD 06a00e6 (Phase 239, content 685/685, quests 198/198,
~80 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 239 remaining list. Boost pacts cover every skill,
so this batch is three more scoreboards whose lifetime
record was spent/reset or never reported:

1. Scoreboard HUDs beyond the boss bar: Castle Wars
   games/wins/losses lived only on the lobby scoreboard
   object, and tickets were spent in the reward shop —
   no scoreboard command, no lifetime tickets-earned
   record, ties never derived.
2. Scoreboard HUDs beyond the boss bar: Slayer points
   were spent in the Rewards shop and each master's
   streak ran on its own track — no scoreboard, no
   lifetime points-earned or tasks-completed record
   across masters.
3. Scoreboard HUDs beyond the boss bar: Shooting Stars
   stardust was spent with Dusuri and charged into
   celestial rings — only the owner `::star` world
   report existed, no player scoreboard, no lifetime
   dust-mined or successes record.

## Fixes

- castlewars/scoreboard240.go + scoreboard.go + game.go:
  Castle Wars scoreboard — `::castlewars` and
  `castlewars:scoreboard` {player, games, wins, losses,
  ties, ticketsCarried, ticketsEarned,
  saradominSeasonWins, zamorakSeasonWins} report the
  standing anywhere; tickets delivered at game end count
  the persisted lifetime tickets-earned total (never
  counted before; bots earn no record, matching the
  player-result record).
- slayer/scoreboard240.go + slayer.go + state.go +
  tasks.go: Slayer scoreboard — `::slayer` and
  `slayer:scoreboard` {player, points, pointsCap,
  pointsEarned, tasksCompleted, streak,
  wildernessStreak, mortimerStreak, task, taskRemaining,
  taskOriginal, master} report the standing; grants
  count their capped amount and every completed task
  (Mortimer included, single complete() site) counts
  into persisted lifetime totals (never counted before;
  admin `::slayerpoints` counts nothing).
- shootingstars/scoreboard240.go + shootingstars.go +
  mining.go: Shooting Stars scoreboard — `::stars` and
  `shooting-stars:scoreboard` {player, stardustCarried,
  stardustEarned, successes, starsFound, bonusDust,
  traderMet, mined} report the standing; every
  successful attempt counts its dust and itself into
  persisted lifetime totals (never counted before).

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

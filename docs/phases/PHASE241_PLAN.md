# Phase 241 — Gap-fixing batch 41 (2027-01-02)

HEAD 2dc83e1 (Phase 240, content 685/685, quests 198/198,
~77 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 240 remaining list. Boost pacts cover every skill
and the minigame scoreboards are done, so this batch is
three more standings whose record was object/interface-
bound or spent/reset:

1. Scoreboard HUDs beyond the boss bar: the Duel Arena
   legacy record lived only on the hospital scoreboard
   object, ranked/unranked losses were never derived from
   participation, and Arena Reward Points were spent in
   the reward shop — no scoreboard command, no lifetime
   points-earned record.
2. Scoreboard HUDs beyond the boss bar: Combat
   Achievements points, per-tier task counts and tier
   claim state were visible only inside the CA interfaces
   (plus the admin `::ca`) — no player scoreboard, no
   next-tier threshold report.
3. Scoreboard HUDs beyond the boss bar: Achievement
   Diary task/tier progress was visible only in the diary
   journal (plus the admin `::diary`) — no player
   scoreboard of the totals across all twelve diaries.

## Fixes

- duelarena/scoreboard241.go + register.go +
  matchmaking.go: Duel Arena scoreboard — `::duel` and
  `duel-arena:scoreboard` {player, legacyWins,
  legacyLosses, legacyDuels, unrankedWins,
  unrankedParticipation, unrankedLosses, rankedWins,
  rankedParticipation, rankedLosses, rank, rankTitle,
  rewardPoints, rewardPointsCap, rewardPointsEarned,
  winStreak} report the standing anywhere; ranked-match
  grants (winner and loser) count their capped amount
  into the persisted lifetime points-earned total (never
  counted before; shop currency credits/refunds count
  nothing).
- combatachievements/scoreboard241.go +
  combatachievements.go: Combat Achievements scoreboard
  — `::achievements` and
  `combat-achievements:scoreboard` {player, points,
  totalPoints, tasksCompleted, tasksTotal, per-tier
  <tier>Tasks/<tier>TasksTotal, tiersClaimed,
  tiersClaimable, nextTier, nextTierThreshold,
  pointsToNextTier} report the standing; read-only
  (points derived from completed tasks, never spent).
- achievementdiaries/scoreboard241.go +
  achievementdiaries.go: Achievement Diaries scoreboard
  — `::diaries` and `diary:scoreboard` {player,
  tasksCompleted, tasksTotal, tiersCompleted, tiersTotal,
  diariesCompleted, diariesTotal, rewardsClaimed,
  easy/medium/hard/eliteTiersCompleted} report the
  standing; read-only (derived from stored task/reward
  records).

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

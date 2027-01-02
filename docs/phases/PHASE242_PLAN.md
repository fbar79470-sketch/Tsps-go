# Phase 242 — Gap-fixing batch 42 (2027-01-02)

HEAD 4088e00 (Phase 241, content 685/685, quests 198/198,
~74 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 241 remaining list. Boost pacts cover every skill
and the minigame scoreboards are done, so this batch is
three more standings whose record was interface/object-
bound:

1. Scoreboard HUDs beyond the boss bar: Collection Log
   slots filled were visible only in the log/overview
   interfaces (plus the admin `::clog`) — no player
   scoreboard, and completed categories were never
   derived at all.
2. Scoreboard HUDs beyond the boss bar: quest progress
   was visible only in the quest list (plus the admin
   `::quest`, one quest at a time) — no player scoreboard
   of completed/in-progress/not-started or quest points
   against the registered total.
3. Scoreboard HUDs beyond the boss bar: Varrock Museum
   Kudos were visible only on the museum HUD / Check
   Kudos object inside the museum — no player scoreboard,
   and no report of which of the four Kudos sources still
   had Kudos left.

## Fixes

- collectionlog/scoreboard242.go + collectionlog.go:
  Collection Log scoreboard — `::collection` and
  `collection-log:scoreboard` {player, slotsFilled,
  slotsTotal, categoriesCompleted, categoriesTotal,
  totalObtained, categoryCountsTotal, recentItems}
  report the standing anywhere; read-only (derived from
  stored item/count/recent records).
- quests/scoreboard242.go + quests.go: Quests scoreboard
  — `::quests` and `quest:scoreboard` {player,
  questsCompleted, questsTotal, questsStarted,
  questsNotStarted, questPoints, questPointsTotal}
  report the standing; read-only (derived from stored
  stages/points).
- museum/scoreboard242.go + museum.go: Varrock Museum
  scoreboard — `::kudos` and `museum:scoreboard`
  {player, kudos, kudosMax, kudosRemaining,
  artefactsDisplayed, artefactsTotal, reportsCompleted,
  reportsTotal, quizCasesCompleted, quizCasesTotal,
  quizRewarded, relicsClaimed, relicsTotal} report the
  standing; read-only (derived from the stored ledger
  and per-source records).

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

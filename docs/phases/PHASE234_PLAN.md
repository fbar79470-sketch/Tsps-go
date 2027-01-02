# Phase 234 — Gap-fixing batch 34 (2027-01-02)

HEAD 4e7d5d2 (Phase 233, content 685/685, quests 198/198,
~98 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 233 remaining list. Highest impact fixable — two
more Demonic Pacts, a Rogues' Den scoreboard with no
ghost maze run, and a Hallowed Sepulchre scoreboard with
no ghost floor:

1. Other Demonic Pacts/combat masteries: only echo, leech,
   sparing, siphon, momentum, swift, greed, fury, ward,
   aegis, precision, focus, sorcery, devotion, endurance,
   vitality, reaper, delver, forager, angler and trapper
   existed; `::league pact` refused everything else, and
   Thieving/Runecrafting had no boost pact.
2. Scoreboard HUDs beyond the boss bar: Rogues' Den
   tracked the outfit-piece mask, the persisted in-maze
   flag and lobby-safe cracks with no scoreboard and no
   maze-completion counter, and a logout mid-maze left
   the in-maze flag set (the wall safe could be cracked
   next session without a run).
3. Scoreboard HUDs beyond the boss bar: Hallowed
   Sepulchre tracked marks, completions and the current
   floor with no scoreboard beyond a marks line, and a
   logout mid-run left the floor set (coffins outside
   still paid marks next session).

## Fixes

- smallbatch/batch234.go + batch223.go: pilferer pact —
  `::league pact pilferer`; a landed accurate hit raises
  current Thieving by 1, capped at max+5 (core table),
  never lowering a higher boost. Runesmith pact —
  `::league pact runesmith`; same for Runecrafting.
  Echo hits trigger neither.
- smallbatch/batch234.go + batch196_world.go: Rogues'
  Den scoreboard — `::rogues` and
  `rogues-den:scoreboard` {player, piecesOwned,
  nextPiece, fullOutfit, inMaze, completions,
  lobbySafeCracked} report the asking player's standing;
  cracking the wall safe counts a persisted maze
  completion (never counted before) and logout mid-maze
  clears the in-maze flag, pieces/counters stand. Maze
  scene remains a named gap.
- smallbatch/batch234.go + batch197_world.go: Hallowed
  Sepulchre scoreboard — `::sepulchre` and
  `hallowed-sepulchre:scoreboard` {player, marks,
  completions, floor, inRun, highestFloorUnlocked,
  nextFloorAgility} report the standing; logout mid-run
  clears the floor, marks/completions stand. Floor
  scenes remain a named gap.

## Remaining (named, not hidden)

Templated raid/minigame scenes, raid mode rooms,
scoreboard HUDs beyond the boss bar, Trouble Brewing,
Soul Wars, Last Man Standing, Clan Wars, Fight Pits,
Barbarian Assault, Bounty Hunter, Mage Training Arena,
Pyramid Plunder, Volcanic Mine, Tempoross, Nightmare
Zone, Fishing Trawler, Shades of Mort'ton, Wintertodt,
Guardians of the Rift, Rogues' Den and Hallowed
Sepulchre, shared/PvP minigame instances, other Demonic
Pacts and combat masteries beyond echo/leech/sparing/
siphon/momentum/swift/greed/fury/ward/aegis/precision/
focus/sorcery/devotion/endurance/vitality/reaper/delver/
forager/angler/trapper/pilferer/runesmith, region
classifier is a core-table approximation (exact borders,
underground and instance tiles ungated), PvP-world
map-flags bit (bit value unverified), Trouble Brewing
vat scene, Soul Wars avatar/graveyard scene, LMS
fog/load-out scene, Clan Wars arena scene, Fight Pits
arena scene, Barbarian Assault arena scene, Bounty
Hunter crater scene, Mage Training Arena room scenes,
Pyramid Plunder timed-room scene, Volcanic Mine
vent/boulder scene, Tempoross cove scene, Nightmare Zone
dream arena scene, Fishing Trawler sea scene, Shades of
Mort'ton catacombs scene, Wintertodt arena scene,
Guardians of the Rift Temple of the Eye scene, Rogues'
Den maze scene, Hallowed Sepulchre floor scenes,
Maze/Pillory scenes, Moons camp scene, chatbox-driven
interfaces, in-process registries (matchmaking queues,
Soul Wars/LMS/Clan Wars/Fight Pits/Volcanic Mine counts
included), Phase 200 engine-owned persistence limits.
None live/phone-verified.

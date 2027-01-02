# Phase 251 — Gap-fixing batch 51 (2027-01-02)

HEAD 210ed00 (Phase 250, content 685/685, quests 198/198,
~47 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 250 remaining list. Boost pacts cover every skill
and the minigame scoreboards are done, so this batch is
three more standings whose record was dialogue/at-the-
object/equipment-panel only:

1. Scoreboard HUDs beyond the boss bar: Entrana ferry
   crossings left no record — whether the monks would
   admit the player now, and why not, was visible only
   in the boarding dialogue, and refusals were gone
   without a trace.
2. Scoreboard HUDs beyond the boss bar: Wilderness
   Ditch jumps left no record — crossings by direction
   and clicks swallowed by the ForceMovement/click-delay
   guards were gone without a trace.
3. Scoreboard HUDs beyond the boss bar: the Graceful
   outfit left no record — pieces worn, the live restore
   bonus and full-set standing were visible only
   indirectly through run energy and the equipment panel.

## Fixes

- entrana/scoreboard251.go + entrana.go: Entrana
  scoreboard — `::entrana` and `entrana:scoreboard`
  {player, boardings, returns, refusals,
  lastRefusalReason, boarded, admissible, refusalReason,
  carriedItems} report the standing anywhere; a completed
  boarding, a return trip and a refused boarding (with
  its saradomin/gear/jar/supply reason) count lifetime.
- wildernessditch/scoreboard251.go +
  wildernessditch.go: Wilderness Ditch scoreboard —
  `::ditch` and `wilderness-ditch:scoreboard` {player,
  crossings, northbound, southbound, eastbound,
  westbound, blocked, lastDirection, northOfDitch,
  forceMoving, clickDelayReady} report the standing; a
  jump that actually schedules counts lifetime by
  direction, a guarded click counts blocked only (a
  nil-TaskManager failure counts nothing).
- gracefuloutfit/scoreboard251.go +
  gracefuloutfit.go: Graceful outfit scoreboard —
  `::graceful` and `graceful:scoreboard` {player,
  activations, fullSetActivations, bestPieces,
  piecesWorn, piecesTotal, fullSet, substituteCape,
  bonusPercent, weightKg, wornPieces} report the
  standing; a worn-signature change landing on a
  positive bonus counts one activation lifetime (full
  six-piece set counted separately, substitute cape
  derived from the bonus so the skillcape query is not
  re-run; unchanged per-tick restore calls count
  nothing).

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

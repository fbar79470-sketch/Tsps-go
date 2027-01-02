# Phase 216 — Gap-fixing batch 16 (2027-01-01)

HEAD 39b6f19 (Phase 215, content 685/685, quests 198/198,
~152 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Hub census: 246 literal EmitCustomEvent names / 828
OnCustomEvent names, 75 literal emit-only, 168 listen-only
never mentioned elsewhere (constant-name emits/asks hide
from the literal count, so candidates were owner-checked
by hand). Highest impact fixable — owner cores that landed
without answering, completing or processing:

1. Barbarian Training: Otto's lessons set the fishing and
   firemaking unlock attributes, and Smithing/Herblore read
   theirs, but Fishing's `fishing:barehand-unlocked` query
   had no answerer (barehand harpoon fishing locked
   forever) and Firemaking let anyone light logs with a
   bow, lesson or not.
2. RandomEvents: the scheduler spawns Genie, Sergeant
   Damien, Mime, Rick Turpentine, the Mysterious Old Man
   and Evil Bob, but none had Talk-to/Dismiss handlers —
   the active event could only expire after ten minutes,
   never complete or pay the shared reward core
   StrangePlant/DrJekyll already use. Maze/Pillory are
   message-only cores and stay so.
3. Giants' Foundry: Sleeping Giants emits
   `giants-foundry:process` every workshop tick and
   `giants-foundry:leave` on exit, but the foundry listened
   to neither. Preform temperature was set to 50 at the
   crucible and never moved, so the 40-60 quality band and
   the tool-check temperature term always passed.

## Fixes

- smallbatch/batch216.go: `fishing:barehand-unlocked`
  answerer (typed + map shapes) from the fishing lesson
  attribute, registered by BarbarianTraining.
- firemaking/handlers.go: bow lighting refused without
  Otto's firemaking lesson (members check first, as
  before); TestBowLighting sets the lesson and gains the
  untaught refusal case.
- smallbatch/batch216.go: Talk-to completes the matching
  active random event through the shared reward core
  (emits `random-events:completed`, clearing active;
  wrong-kind or inactive pays nothing), Dismiss clears it
  unpaid; registered by RandomEvents for the six spawned
  NPCs (Strange plant/Dr Jekyll keep their own handlers).
- smallbatch/batch216.go: `giants-foundry:process` cools a
  live preform one point per ten ticks, `-leave` resets
  the counter (preform kept), lava pool (44631) heats +30
  and waterfall (44632) cools -30 post-quest only (the
  quest's inspect clicks keep the tutorial), clamped
  0-100; registered by GiantsFoundry.
- batch198_items.go: right tool at the wrong temperature
  raises `giants-foundry:tool-check` (stop honoured) with
  a heat/cool hint instead of progressing.

## Remaining (named, not hidden)

Raid mode variants (CM/EM/HM/XM — cores track no mode),
Ket-Rak infinite kills, Wilderness per-boss tallies,
templated raid/minigame scenes, scoreboard HUDs beyond
the boss bar, group matchmaking, shared/PvP minigame
instances, kicked/leaving removal and step-down timing,
book:open viewer, league:pact-echo-hit and combat charge
sparing, PvP-world map-flags bit, league region gating,
moons-of-peril:camps-open (no camps core to ask),
song-of-the-elves:claims-light-pillar, Trouble Brewing
game-end producer, Maze/Pillory random-event scenes and
per-event reward tables beyond the shared core,
adminpanel:teleport-destinations contributors,
chatbox-driven interfaces, in-process registries, Phase
200 engine-owned persistence limits. None
live/phone-verified.

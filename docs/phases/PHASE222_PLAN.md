# Phase 222 — Gap-fixing batch 22 (2027-01-02)

HEAD a8c9ca1 (Phase 221, content 685/685, quests 198/198,
~134 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 221 remaining list. Highest impact fixable — a mode
that pays like a normal run, a camp with no supplies, and
regions that unlock for free:

1. Raid mode reward scaling: Phase 221 tracked modes and
   tallies, but a Challenge/Hard/Expert completion rolled
   the normal coin/unique reward and an Entry completion
   paid full — mode choice changed nothing material.
2. Moons camp supplies: Phase 220's ::moons camp only
   restored run energy; the Neypotzli camps' supplies
   (food/prayer restore) had no core.
3. League region gating: ::league unlock granted any
   region free, in any order, at zero points, and nothing
   answered whether a region was unlocked, so no content
   could gate on it.

## Fixes

- smallbatch/batch222.go + batch199.go advance: mode
  reward scaling (core table) — entry pays half coins and
  half unique chance, challenge/hard pay 3/2, expert pays
  double; normal runs unchanged. The completed payload
  carries rewardScale beside mode. Mode rooms remain a
  named gap.
- smallbatch/batch222.go + batch199_raids.go: ::moons
  supplies at an open Neypotzli camp restores Hitpoints,
  Prayer and run energy and hands over a prayer potion
  and two monkfish, once per lunar-chest cycle (a claim
  counter persisted beside chests; the next claim needs
  another chest), emitting moons-of-peril:supplies. Camp
  scene remains a named gap.
- smallbatch/batch222.go + batch199_world.go: region
  unlocks cost league points by unlock order (core table:
  500 for the third region rising to 30000 for the last;
  points are a threshold, not spent), refusing with the
  requirement named; LeagueMode answers league:region
  {player, region, unlocked} (starters always unlocked,
  unknown regions locked) so content can gate on it.

## Remaining (named, not hidden)

Templated raid/minigame scenes, raid mode rooms,
scoreboard HUDs beyond the boss bar, group matchmaking,
shared/PvP minigame instances, league:pact-echo-hit and
combat charge sparing, PvP-world map-flags bit (bit value
unverified), league region gating consumers beyond the
league:region answerer, Trouble Brewing vat scene, Maze/
Pillory scenes and per-event reward tables, Moons camp
scene, chatbox-driven interfaces, in-process registries,
Phase 200 engine-owned persistence limits. None
live/phone-verified.

# Phase 220 — Gap-fixing batch 20 (2027-01-02)

HEAD 44080d4 (Phase 219, content 685/685, quests 198/198,
~140 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Dead-listener census (OnCustomEvent names with no literal
emitter) plus the Phase 219 remaining list. Highest
impact fixable — cores that landed with a shared or
missing tally, an unguarded death counter, or an answerer
nobody asks:

1. Wilderness bosses share one `wilderness-bosses:kills`
   tally, so Combat Achievements cannot sync or restore
   per-monster counts (batch213 named this), and the pet
   roll always awards Callisto's pet item.
2. TzHaar-Ket-Rak counts ANY NPC death while a run is
   live (not just Jads); the infinite challenge never
   updates its HUD, and a failed respawn stalls the run
   forever with no reward or exit.
3. `moons-of-peril:camps-open` is answered by Perilous
   Moons but nothing asks it; the Neypotzli camps have
   no core (MoonsOfPeril description claims camps).

## Fixes

- smallbatch/batch220.go + batch197_bosses.go:
  per-boss persisted tallies
  (`wilderness-bosses:<boss>:kills`, shared tally kept),
  per-boss kill-count message, pet roll uses the dead
  boss's pet item, CA kill emit carries the group count
  (Callisto+Artio, Venenatis+Spindel,
  Vet'ion+Calvar'ion; Scorpia silent as before), and a
  `combat-achievements:kill-count` answerer restores
  the three group totals (never lowering).
- smallbatch/batch195_bosses.go + batch220.go: only Jad
  deaths advance a Ket-Rak run; infinite kills update
  the boss HUD (kills so far) and track best; a failed
  infinite respawn ends the run, pays the kill-scaled
  TokKul and exits the instance instead of stalling.
- smallbatch/batch220.go + batch199_raids.go:
  `::moons camp` in Neypotzli asks
  `moons-of-peril:camps-open` (explicit false refuses,
  unanswered allowed as can-enter); open camps rest the
  player (run energy restored). Camp scene/supplies
  remain named gaps.

## Remaining (named, not hidden)

Raid mode variants (CM/EM/HM/XM — cores track no mode),
templated raid/minigame scenes, scoreboard HUDs beyond
the boss bar, group matchmaking, shared/PvP minigame
instances, kicked/leaving removal and step-down timing,
league:pact-echo-hit and combat charge sparing, PvP-world
map-flags bit (bit value unverified), league region
gating, Trouble Brewing vat scene/team score, Maze/
Pillory scenes and per-event reward tables, Moons camp
scene/supplies, chatbox-driven interfaces, in-process
registries, Phase 200 engine-owned persistence limits.
None live/phone-verified.

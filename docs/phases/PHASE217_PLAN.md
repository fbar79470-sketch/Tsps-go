# Phase 217 — Gap-fixing batch 17 (2027-01-02)

HEAD 446ae45 (Phase 216, content 685/685, quests 198/198,
~149 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Hub census: 309 literal EmitCustomEvent names / 845
OnCustomEvent names, 72 literal emit-only (excl. test
names), 101 listen names mentioned nowhere else in the
tree (constant-name emits/asks hide from the literal
count, so candidates were owner-checked by hand).
Highest impact fixable — cores that landed without their
producer, protection or cold:

1. Emotes answers `emotes:unlock` for the mime and Drill
   Demon varbits, but nothing emitted it. Completing the
   Mime or Sergeant Damien random event (Phase 216) paid
   the shared reward and unlocked nothing; Glass Box,
   Climb Rope, Lean, Glass Wall and the Drill Demon
   emotes stayed locked forever.
2. SerpentineHelm upkeep called StartPoisonImmunity, the
   NPC immunity timer player poison checks never read
   (they read the poison clock), and did so even for an
   uncharged helm. A charged helm gave no poison or
   venom immunity at all; `serpentine-helm:protection`
   answered a question nobody asked.
3. Wintertodt had points and crates but no cold, and
   RingOfLife's `ring-of-life:activate` low-warmth save
   had no asker. Standing inside cost nothing.

## Fixes

- smallbatch/batch217.go: Mime completion emits
  `emotes:unlock` walking glassbox, climbrope, lean,
  glasswall until the answerer reports a fresh unlock;
  Drill Demon emits its shared varbit. Wired into
  completeRandom216 after the reward core; dismiss and
  other kinds unlock nothing.
- smallbatch/batch217.go + batch190_items.go: upkeep
  refreshes the poison clock's brief protection (poison
  and venom, 2s) only while a charged helm with scales
  remains worn; the protection answerer shares the same
  predicate. Uncharged helms grant nothing.
- smallbatch/batch217.go + batch199_raids.go: warmth
  100 on entry, drains 1 per 10 process ticks inside, a
  lit brazier restores 25 (clamped), empty warmth bites
  2 Hitpoints per 10 ticks, and a bite leaving a tenth
  of Hitpoints asks `ring-of-life:activate` first (a
  save clears inside instead of biting). Doors Exit
  clears inside/warmth.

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
gravedigger/Stronghold emote unlock producers,
adminpanel:teleport-destinations contributors,
chatbox-driven interfaces, in-process registries, Phase
200 engine-owned persistence limits. None
live/phone-verified.

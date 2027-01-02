# Phase 223 — Gap-fixing batch 23 (2027-01-02)

HEAD 68e8bea (Phase 222, content 685/685, quests 198/198,
~131 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 222 remaining list. Highest impact fixable — an
unanswered guard with no producer, sparing asks with no
answerer, and one reward for every random event:

1. league:pact-echo-hit: Nature's recurve / Drygore
   blowpipe asked it (batch190) but nothing answered and
   no echo hit existed, so the guard could never trip
   and the Demonic Pacts echo did not exist.
2. Combat charge/ammo sparing: combat:consume-charge
   (charged weapons) and ranged:ammo-saving
   (chinchompas) were asked with no answerer; Ava's
   devices recovered fired arrows but never spared a
   thrown chinchompa or a ranged charged weapon's charge.
3. Per-event random-event rewards: every event paid the
   same core (a mystery-box chance), Maze/Pillory
   included.

## Fixes

- smallbatch/batch223.go + batch199_world.go: LeagueMode
  pact core — ::league pact echo|none (persisted
  league:pact, league characters only); an echo-pact
  player's landed accurate hit queues a fixed-damage
  echo hit (half the total, min 1, delay 1, no XP,
  status damage) marked in a registry; LeagueMode
  answers league:pact-echo-hit {hit, echo} for marked
  hits, so recurve/drygore procs skip echoes; echoes
  never re-echo and the marker drops on resolve. Other
  pacts/masteries remain a named gap.
- smallbatch/batch223.go + items.go: AvasAccumulator
  answers combat:consume-charge (skip at the worn
  device's 60/72/80 recovery rate, ranged charged
  weapons only — venator/webweaver/Tonalztics; melee
  and magic charges never spared) and
  ranged:ammo-saving (each thrown unit rolls the rate).
- smallbatch/batch223.go + batch196.go: per-event coin
  table beside the mystery-box core (maze 2000,
  pillory/evil-bob 1500, mime/drill-demon/gravedigger
  1000, genie/plant 750, others 500; core table);
  random-events:completed payload carries coins.

## Remaining (named, not hidden)

Templated raid/minigame scenes, raid mode rooms,
scoreboard HUDs beyond the boss bar, group matchmaking,
shared/PvP minigame instances, other Demonic Pacts and
combat masteries, melee/magic charge sparing, PvP-world
map-flags bit (bit value unverified), league region
gating consumers beyond the league:region answerer,
Trouble Brewing vat scene, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries, Phase 200 engine-owned persistence limits.
None live/phone-verified.

# Phase 224 — Gap-fixing batch 24 (2027-01-02)

HEAD b90fca7 (Phase 223, content 685/685, quests 198/198,
~128 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 223 remaining list. Highest impact fixable — two
more Demonic Pacts beside echo, the melee/magic half of
charge sparing, and a consumer for region unlocks:

1. Other Demonic Pacts: only the echo pact existed;
   `::league pact` refused everything else.
2. Melee/magic charge sparing: Ava's devices spare ranged
   charges (Phase 223), but crystal halberd / Arclight /
   tentacle / powered-staff charges asked
   combat:melee-charge + combat:consume-charge with no
   answerer for their half. Every asker emits both names
   with the same query map (consumeChargeAsk188, tentacle),
   so answering both would double-roll one swing.
3. League region gating consumers: league:region answered
   (Phase 222) but nothing consumed it; unlocking a region
   changed nothing a player could use.

## Fixes

- smallbatch/batch224.go + batch223.go + batch199_world.go:
  leech pact — `::league pact leech`; a landed accurate
  hit heals the attacker a tenth of its total (min 1,
  core table), capped at max Hitpoints, never lowering an
  overheal. Echo hits never leech.
- smallbatch/batch224.go: sparing pact —
  `::league pact sparing`; LeagueMode answers
  combat:melee-charge (the first of the ask pair, so one
  roll per swing) sparing a melee/magic charge 25% of the
  time (core table). Ava's ranged charged weapons are
  excluded — Phase 223's answerer owns those, no double
  roll. Non-league / other pacts never spare.
- smallbatch/batch224.go + batch199_world.go: region
  travel consumer — `::league travel <region>` teleports
  a league character to the region's capital tile (core
  table) only when leagueRegionUnlocked222 says unlocked;
  locked regions refuse naming the unlock, unknown regions
  refuse, non-league characters refuse. Emits
  league:travelled {player, region}.

## Remaining (named, not hidden)

Templated raid/minigame scenes, raid mode rooms,
scoreboard HUDs beyond the boss bar, group matchmaking,
shared/PvP minigame instances, other Demonic Pacts and
combat masteries beyond echo/leech/sparing, walking into
a locked league region (travel is gated, borders are
not), PvP-world map-flags bit (bit value unverified),
Trouble Brewing vat scene, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries, Phase 200 engine-owned persistence limits.
None live/phone-verified.

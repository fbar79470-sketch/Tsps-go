# Phase 162 — data/definitions refresh from upstream

Tyler approved verbatim import ("do it", 2026-12-27). Source:
`~/workspace/tsps-main/server/data/definitions/` (a2f38f71). Only files
with a Go loader/consumer were copied; `world-admin.token` and Go-only
files preserved untouched. PAUSE after this phase.

## New (8) — loader existed, file was absent/stub upstream-side

| File | Bytes | SHA-256 |
|---|---:|---|
| custom-definitions.json | 33 | e4dd91440397c613126d4c083297feff7fb5815c7231e225ee6f9c849180c55a |
| custom-items.json | 969 | 48d9443171351468e0ef6f8d294c450d9fed0f27b6ec517e341528bd1d924f45 |
| equipment-sounds.json | 3544 | 39e80b8e9a4b49dc34076b1cbf99add1f18ae70be5922912f21957359bf9295a |
| item-prices.json | 343802 | 2266a7aa7695c0a07f749a93abce2be1867df80b26497ce0d8c51c31ce67192d |
| npc-captured-animations.json | 224341 | 54ab2142a34a8f2ea28707f3cf2a6e809dbbfe7f30e2f5a9d358030bfa07f7f0 |
| npc-examines.json | 400902 | 0a54903eb8b8504a5d1c58b46ce144b23a6ec5d3fca4701b5be9d4a29d78d38d |
| object-examine-overrides.json | 4230 | cc9ca0594ee99926ab5a403990f42329dd5f3e19e7273865c3e418d5b9736f11 |
| object-examines.json | 683252 | 3aa4bdabac0f14b2c647c8ee7d77586f6cf9a18752517212368e8b260105faa6 |

## Updated (18)

| File | Bytes | SHA-256 |
|---|---:|---|
| custom-shops.json | 32891 | a246ee265e9cb73aef9ea730e7c57b23c66ce3a556fe9dcee8ca41a036d7fe51 |
| event-dialogues.json | 581224 | c062b9040784902ce1a1fd68c453e03e6b4b51d86e87a1387e8d86537fd61b86 |
| ground-items.json | 334917 | 77daecaaed3f4aac761709f1fe4022bc9cb16bde8a5de0aafe5ed13ffeec1448 |
| interface-layouts.json | 4184 | 56289f52345eecdd0e7ca56af4e28115935864a54e32b90c39b2dbb3543520fd |
| item-combat-styles.json | 32850 | 7c98425cb2a681378e734983b4c35437dfc2b049d65883813e875422ab4e6279 |
| item-gameplay.json | 11567940 | f6c4e99dee91682953a0fbd4594525bc070f6e69bfb60b4e4897f5300c6bdd3d |
| monsters-complete.json | 4187897 | 407c1ea40294f90abe40738773c65a6fcbd975a02e2356b9b993adca843d0cff |
| npc-combat-defs.json | 105317 | 5da8de44429582b4a70ab8df9dc70541b3c370124885f13d03215385cf337ad9 |
| npc-combat-sounds.json | 44095 | d9179dda4b7afcc135a521b7a5304d827ca6a4c0f6f460add0819925d718ea4a |
| npc-dialogue-index.json | 4790679 | 12212beb8d5aa5385a37f290615144113e03cab168c86999303bdc84f63becdd |
| npc-dialogues.json | 54228484 | a799f8f1c7ddc7bb03116056071d3e2a8229c57f595203ac14c0a08ae96c3d68 |
| npc-drop-overrides.json | 2930 | a9883bab6a24308c40d33448af14beedcde51bfb0174b1e5f1316272de0bbdf6 |
| npc-drop-subtables.json | 27566 | 1a7818129d739a922dd129e5d35496f44701535232e1e6c723da1f3f7afd51b4 |
| npc-drops.json | 5836596 | 0de5f16dd40991d090016679ba7ed908b18e330ee2405323dca71a941514393b |
| npc-spawns.json | 2125040 | ab82011149dbd3b44fb900d91e28fede0f311e48636ba947ababaf5f1078d047 |
| object-spawns.json | 75 | a060711dcaa477f0c2c5fab2831eedf4d809ff776ea663fc6fb4a37a4427dd65 |
| shops.json | 325889 | 3c36012e06fe09db2d3f9d9dd2d93b21f3f6be18c5bfbc824e753fe7dbd7c16c |
| world.json | 41638 | 48fc43e33dca19e4a7d2b1db5aa7305a2bfc73abc9503176e4c4675242a42a2c |

Notes: several Go files were 3-byte stubs (custom-shops,
event-dialogues, ground-items, interface-layouts, object-spawns) —
now real upstream data. npc-drop-overrides addNpcs shrinks 114→6 and
shops 497→487 per upstream; npc-dialogues grows 45.9MB→54.2MB
(3374→3375 records). world.json gains plugins{TutorialIsland:false}
and one zone (308→309).

## Already identical (6, not copied)

item-alch.json, music-areas.json, music-areas-classic.json,
npc-animations.json, npc-captured-chatter.json,
npc-status-immunities.json.

## Skipped — no Go loader reads them (transcribed/embedded instead)

bot-activities.json, bot-combat-gear.json, bot-routine-names.json,
bot-sites.json, clue-caskets.json, dialogue-types.json,
dormant-npcs.json, item-guide-prices.json,
item-player-tradeability.json, npc-captured-death-ticks.json,
npc-encounter-variants.json, npc-max-hits.json, npc-rivalries.json,
npc-spawn-sync.json, pvp-bot-loadouts.json, reward-caskets.json,
sequence-names.json, shop-inventories.json, weapon-stats.json,
and LICENSE files.

## Preserved (Go-only / local)

world-admin.token (never copied/committed), achievement-diaries.json,
bank-space.json, cooking.json, crafting.json, fletching.json,
loc-sizes.json, smithing.json, smithing-anvil-layout.json,
transports.json.

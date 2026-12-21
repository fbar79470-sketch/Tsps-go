# Phase 130 — Combat Achievements slice 1 (foundation + wiring)

Tyler picked Combat Achievements 2026-12-20. HEAD 14a8c47,
content 212/577, quests 70/193, 6,657 tests. VM down, no deploy.

## Census (upstream ~/tsps-bfd81e3, read-only)

Core plugin `achievements/CombatAchievements.plugin.js` (156) +
`combatachievements/`: Data 195, Progress 199, Kills 149,
Interface 302, Rewards 270, Fights 347, DerivedRules 80,
tasks/ 9 units 121 — 1,819 lines total (the earlier ~3,697
estimate included boss-plugin CA units under bosses/*, which
belong to those bosses' ports). 111 upstream files mention
combat achievements; most are content emitting
complete/kill/tier.

Task definitions are **cache-read, not a data table**: enums
3981–3986 (tier → task structs), struct params 1306/1308/1309/
1310/1311/1312, tier/type/monster name enums 3967/3968/3970,
reward enum 3980, boss list enum 3987. 655 tasks, six tiers,
points = tier, thresholds cumulative (41/169/436/1100/1965/
2697 at rev 241). Go cache facade already has GetEnumValues /
GetStructParams — no verbatim import needed, no Tyler approval
gate. Small plugin data transcribed as Go literals with hashes:
data/bosses.json (92 bosses, kill varps + tasks varbit,
sha256 cf422058…), data/monsters.json (countedByEvent/npcs/
collectionLog/ownRules, f3cc8315…), data/legacy-monster-keys
.json (91 names, 1a52fe63…).

## Go emits currently fail-closed (wiring targets)

- `combat-achievements:tier` struct payloads {Player, Tier,
  Unlocked?, Claimed, CurrentThresholdMet} — woodcutting,
  fishing, mining, hunter, sailing, slayer bracelets,
  warriorsguild, dwarfcannon, godwars keys.
- `combat-achievements:kill` maps {player, monster, count?,
  announce?} → total — barrows, giantlairs, quests/ides
  (Brutus), achievementdiaries/western (listener).
- `combat-achievements:complete` maps {player, task} — barrows,
  giantlairs.
- `combat-achievements:kill-count` answerers — barrows,
  giantlairs (login catch-up).
- `combat-achievements:count` map → total — interfaces
  teleportinterface.
- `combat-achievements:open` map — sidejournaldefaults row.
- `combat-achievements:personal-best` answerer — quests/ides.

## Slice 1 (this phase)

`internal/content/combatachievements`: Data (cache load,
kill-count target parsing, npc-name mapping), Progress
(completed words attribute, points, tier status, login sendAll,
complete + announce/popup/completed emit, failure announce,
reset), Kills (counts attribute by monster name + legacy keys,
NPC-death counting, kill/count/kill-count events, login
restore + retroactive silent completion), Interface (five
screens 713–717, burger/filters/boss page/rewards tier,
personal-best/reset-best/collection-log emits, locate),
plugin events (complete/has-task/failed/open/tier/summary),
`::ca` admin command. Wiring: blank import + SetDefinitions
in cmd/server, plugin-list tests (not members-gated upstream).

## Later slices

- Slice 2: Rewards (Ghommal/Laidee claim dialogue, lamps,
  thrall duration) + Fights/DerivedRules (fight tracking,
  description-derived rules, tasks/ units for ported content:
  Barrows/GiantLairs/KQ/Mole/DKs/Vorkath/Sarachnis/Scorpia/KBD
  as applicable).
- Boss-plugin CA units land with their bosses (Nex etc.).

# Phase 110 — Taverley Dungeon census

Tyler queued 2026-12-17. Parent found no plugin; census correction:
`areas/TaverleyDungeon.plugin.js` exists upstream (219 lines).

## Census (upstream vs Go at HEAD 124052c, content 158/577)

Already in Go, no work:
- Agility obstacles: obstacle pipe (70), loose railing (63), strange
  floor/spikes (80, Falador diary task wired), blue-dragon rocks (70)
  — `internal/content/agility/shortcuts.go`.
- Slayer area box, lava-eel fishing spot, generic NPC spawns/drops,
  entrance ladder (generic ladders), Cerberus lair is its own plugin
  (unported, separate pick).

Missing = the whole TaverleyDungeon plugin (219 lines), port it:
1. Key doors via `door:toggle` claim: jail doors DOOR_99 (2631) at
   (2931,9690)/(2931,9694) need Jail key 1591, free exit from inside
   tiles; dusty gate GATE_57 (2623) at (2924,9803) needs Dusty key
   1590 both ways. Locked: "The door is locked." + handled. Key check
   = carried or steel key ring (`steel-key-ring:contains`, the
   shield/dragonslayer precedent). Key-on-door emits `door:open`.
2. Velrak the explorer (4925) dusty-key hand-out: dialogue condition
   answers for the with/without-key prose (page "Velrak the
   explorer"), receipt step `sM-0Hv` gives Dusty key once (refuses if
   held/stored, full-inventory message), item box.
3. Cauldron of Thunder prison-door suits: Open on PRISON_DOOR_4/3
   (2144/2143) at (2889,9830)/(2889,9831) wakes nearest standing
   suit loc SUIT_OF_ARMOUR_2 (818) at (2887,9829)/(2887,9832):
   loc deregistered, Suit of armour NPC 5043 spawned (wander 3,
   skip respawn), first-suit message, steps out to (2887,9830)/
   (2887,9831) then attacks; door handled until no suit stands.
   Watch task restores loc when NPC gone, or stands down after
   300 ticks awake + 10 idle ticks (remove NPC, restore loc).

## Seams (all exist)
`door:toggle`/`door:open` (doors pkg), OnItemOnObject (noted:false),
OnNpcDialogueCondition, `npc-dialogue:action`, Api.SpawnNpc/
RemoveNpc, ObjectManager Get/Register/Deregister, GetTaskManager.

## Deviations / gaps to name
- Private areas: Go has none; upstream skips suits in instanced
  copies — moot in Go (shared world only).
- `addFirstStep` has no Go form; step-out uses AddCheckpoint.
- SpawnNpc positional shape: wander radius set on NPC directly.
- Not live/phone-verified (VM down).

Content 158 -> 159/577 expected. ONE full suite.

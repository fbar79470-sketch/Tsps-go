# Phase 119 — Edgeville Dungeon census

Upstream (read-only, bfd81e3):
`plugins/areas/EdgevilleDungeon.plugin.js` 17 +
`edgevilledungeon/{BrassKeyDoor 84, Common 25, Diary 37}` +
`data/edgeville-dungeon.json` 26 = 189 lines. Data transcribed
to Go literals, no verbatim import. Content 176 -> 177/577,
quests 70/193.

Already in Go (not duplicated): GiantLairs (Obor/Bryophyta,
Phase 104); the Diary unit's obstacle-pipe (Varrock hard) and
Vannaka (Varrock medium) tasks, folded into
achievementdiaries/varrock.go in earlier phases; generic
spawns/drops/ladders/agility obstacles.

Ported here (`internal/content/edgevilledungeon`):
- Brass key door (1804 at 3115,3450 face 3, shed west of the
  Cooks' Guild): Open claimed before generic Doors
  (OnBeforeObjectInteraction, SlayerTower precedent). Busy
  (ObstacleRunner) clicks claim silently. Without a brass key
  (983, carried or steel-key-ring stored via
  `steel-key-ring:contains`): "The door is locked." With one
  (kept): unlock message (keyring variant when not carried),
  sound 2402, then ObstacleRunner wait 1 / swap closed door for
  invisible wall 38848 + open door 1539 at 3115,3449 face 0,
  sound 62, shut again after 2 ticks / walk through to the
  other side (inside 3115,3450 <-> outside 3115,3449, by the
  player's exact tile as upstream).
- Diary remainder: Wilderness easy Earth warrior kill in the
  dungeon's Wilderness part (3100-3140, 9970-10010) emits
  `diary:task` (struct payload, achievementdiaries answerer).

Gaps: none named beyond not live/phone-verified; way-out
behaviour mirrors upstream's own assumption.

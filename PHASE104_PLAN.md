# Phase 104 — GiantLairs (Bryophyta + Obor)

Upstream: `plugins/bosses/GiantLairs.plugin.js` (19) +
`giantlairs/{Common 56, Lair 372, Obor 242, Bryophyta 232,
CombatAchievements 41}` + `data/giant-boss-lairs.json` (178,
transcribed to Go literals, no verbatim import; chest tables
become `npcdrops.Table` values). No `members` flag upstream
(F2P bosses) — plugin loads on free worlds too.

## Census / seams

- Lair: key-locked gate (key kept, unlock persisted
  `giant-lairs:*-unlocked`), warning statement (Bryophyta),
  enter/leave multi prompts, private area over real tiles
  (`game.NewPrivateArea`, Bryophyta multi), boss spawn
  (`Api.SpawnNpc`, skip-default-respawn, face south),
  attack-on-entry (Bryophyta), Obor fade travel (overlay 174,
  script 948, busy varbit 12393, move +2, fade-in +1, close +2)
  + song 26, exit/quick-exit, chest once per kill (key
  consumed, anim 536/sound 52, +1 tick count varp 1529/1733,
  persisted `giant-lairs:*-chests-opened`, loot spill to floor,
  chest open object 19 ticks), first chest click after kill
  respawns boss +15 ticks, login restore (count varp; in-bounds
  without session → outside gate), session ends on
  leave/teleport/death/logout (area PostLeave wrap).
- Chest loot: upstream emits `npc-drops:roll-table` — no Go
  answerer existed; this phase adds one in npcdrops
  (`RollTableEvent{Player, Table, Source, Drops, Answered}`,
  installed roller incl. shared herb/uncommonSeed subtables).
  Drops placed owner-only on ground (Go ground items carry no
  private-area term — named gap), noted via NoteID optional
  seam, stackable single stack else per-item,
  `collection-log:obtain` per drop,
  `collection-log:category-count` answered.
- Combat Achievements unit: emits only (CA unported,
  fail-closed): `combat-achievements:kill` on chest,
  `:complete` Fighting as Intended (I/II) on free world,
  A Slow Death on green killing blow (hitmask read from
  NpcDeathEvent if exposed, else named gap),
  `:kill-count` answered from chest counts.
- Obor method (non-singleton provider): melee 4666 max 22
  hit +1, knockback 1/4 (5-tile slide, anim 12212, busy,
  hit +2, wall stop via collision seam), boulder ranged
  max 26 (impact gfx 98/anim 7210/sound 2841/shake),
  stamp 7183 (1/3 adjacent, 1/2 distant; rock line gfx
  140 origin, 60 per tile 6 cycles apart, anim 7212,
  sounds 860/1464, shake, hit +2), ranged halved through
  Protect from Missiles (bypass + halve), reach 1 or 8
  coin flip. Pit rocks 29491 climb slide 1148 (busy,
  sound 2454, messages, boss aggro).
- Bryophyta method: melee 4658 max 16 (adjacent coin flip)
  poison 8 at 1/4 on damaging hit, magic 7173 projectile
  139 (landing 46+10/tile, impact gfx 140/sounds 128/129)
  max 10; growthlings 1/5 per attack, batch 3, 20-tick
  cooldown, radius 5 free tiles (blocked seam), attack
  target; invulnerable while growthlings live; growthling
  prune with axe/secateurs (name rule) else hurt-not-kill
  + message — via OnCombatHitDamage (onNpcHitModify has no
  Go family; slayer/warriors precedent). Logs 32536
  Take-axe: bronze axe if none carried/worn, dialogue,
  logs swap 5582, return 49 ticks.
- Collision seams (blocked/canMove) installed by
  cmd/server/giantlairswiring.go from RegionManager
  (Barrows precedent); nil seams fail open/closed as noted.
- ObstacleRunner not exported from agility: knockback/climb
  slides use game.ForceMovement directly (cycles as
  Speed/ReverseSpeed) — named approximation.
- Music restore on session end: no area-track accessor in
  Go (sailing precedent) — song 26 sent on entry via
  EncodePlaySong packet; restore degraded, named gap.

Content 145 → 146/577. Tests: gate/chest/respawn/login,
Obor choices/knockback path/rock line/ranged halve,
Bryophyta summon/prune/invulnerable/logs.

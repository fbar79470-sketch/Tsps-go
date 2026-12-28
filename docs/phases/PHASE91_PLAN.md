# Phase 91 — God Wars Dungeon

Port of upstream `GodWars` (server/plugins/bosses/GodWars.plugin.js
+ godwars/ units + data/godwars.json) and
`WildernessGodWarsBoulder` (server/plugins/areas/) at bfd81e3.
TS is source of truth. HEAD at dispatch: f547e44 (Phase 90,
content 125/577, quests 68/193, 6,287 tests). Tyler queued
2026-12-17; VM down, no deploy; parent pushes/archives.
Usage high: ONE full serialized suite at end, race only
affected packages.

## Census (upstream lines, wc -l)

| File | Lines | Go owner |
| --- | ---: | --- |
| GodWars.plugin.js | 33 | godwars.go (plugin value) |
| godwars/Common.GodWars.js | 207 | common.go + data.go |
| godwars/Dungeon.GodWars.js | 335 | dungeon.go |
| godwars/Chambers.GodWars.js | 335 | chambers.go |
| godwars/Crossings.GodWars.js | 171 | crossings.go |
| godwars/Combat.GodWars.js | 170 | combat.go |
| godwars/Bandos.GodWars.js | 51 | generals.go |
| godwars/Armadyl.GodWars.js | 47 | generals.go |
| godwars/Saradomin.GodWars.js | 44 | generals.go |
| godwars/Zamorak.GodWars.js | 71 | generals.go |
| godwars/Keys.GodWars.js | 73 | keys.go |
| godwars/Rules.GodWars.js | 60 | rules.go |
| areas/WildernessGodWarsBoulder.plugin.js | 51 | boulder.go (second plugin value) |
| godwars/data/godwars.json | 9,412 B | data.go, transcribed by generator |

Data hash (recorded, NOT verbatim-imported):
godwars.json SHA-256
93535230727fbaf110dc58a2e05c4b678f856de9f77e667033dc20b8b69117c9.
Protection item name lists (incl. Zaros/ancient, varbit 13080)
transcribed as Go literals; item names resolve at runtime
through Player.ItemName (installed definition source), ids for
the heraldic/scimitar rows carried as data.

Content recount: GodWars + WildernessGodWarsBoulder are two
577 entries, so 125 -> 127. Nex (Nex.plugin.js + nex/ units,
the Ancient Prison) is a SEPARATE entry, out of scope — next
candidate. NpcRivalries (146 lines) likewise separate.

## System shape (TS)

- Dungeon area: box 2816-2943 x 5248-5375, planes 0-2, multi.
  Overlay 406 at (161<<16)|1 while inside (or in a chamber
  instance / god-wars area). Essence +1 per follower kill
  (generals/bodyguards included), cap 4000, per-god varbits
  3972/3973/3975/3976 + ancient 13080; kept on logout, reset
  on climbing down. Aggression: followers attack unless a god
  item is worn; generals/bodyguards always. Shared chamber
  empties -> general+bodyguards heal, stats reset, combat
  reset. Rivalries emit `npc-rivalries:add` (four armies,
  generals/bodyguards excluded). Respawn 150 ticks for
  generals/bodyguards. `godwars:kill` + `godwars:god-items`
  emits; general kills varps 1503-1506 + boss kill count
  message; `::essence [amount] [god]` admin command; login
  sync (privateDoorVarbit 11708=1, entrance/Saradomin ropes,
  kills, overlay).
- Entrance: boulder 26415 (Troll Stronghold stage >= 20 via
  `quest.troll_stronghold.stage`, 60 Strength or Agility,
  smartMove to 2898,3718), Little crack 26382 (60 Agility,
  fade 174/script 948 at +1, crawl anim 7041 at +3, move +6,
  close +7, boss-hud:hide emit, agility crossing hold), hole
  26419 (rope tie first time, varbit 3966, essence reset,
  land 2882,5311,2), rope 26370 up to 2916,3745,0.
- Crossings: Bandos gong door 26461 (70 Strength + hammer,
  anim 7214, sound 71, walk west; from west walk east first),
  Armadyl pillar 26380 (70 Ranged, mithril grapple 9419 +
  crossbow, anim 6067, gfx 1036, objAnim 6072, exact-moves),
  Saradomin ropes 26561/26562 (70 Agility, tie-rope spends
  rope, varbits 3967/3968, climb down), Zamorak bridge 26518
  (70 Hitpoints swim, anim 6993, prayer drain northward).
- Chambers: doors 26502-26505 Open (40 essence spent first,
  else ecumenical key 11942 melts; ironman refused while
  occupied), Open (private) second click (150,000 coins +
  essence/key, fader script 343, TemplatedInstanceArea copy
  13x9 chunks, varbit 11709, spawns from npc-spawns.json
  rows in the room box, respawn-in-instance 150 ticks, ends
  on leave/logout-to-outside, login recovery), Peek third
  click. Altars 26363-26366 Pray (out of combat, +1 Prayer
  per god item worn over max, 10-min cooldown attribute
  `godwars:altar-prayed-at` — already read by interfaces
  BuffTimers), Teleport out (in combat too).
- Combat: captured specs per general/bodyguard (anim, sound,
  npc/target gfx, projectile start/base/perTile/angle/
  progress/heights, room-wide, min/max, accuracyAs,
  alwaysHits/throughPrayer). Graardor slam 15-35 room 1/3 +
  smash 60; Kree'arra tornado 69 / blast 21 accuracyAs
  ranged, room; Zilyana strike 27 / light 10-20 hitDelay 1;
  K'ril swipe 46 / flames 10-30 / special vs Protect Melee
  1/9 of melee: 35-49 through prayer, always hits, half
  Prayer drained. Bodyguard singles. Engage-on-sight in
  chamber + `combat:no-retreat` flag. Armadyl melee denial
  (halberd/salamander only) via area canAttack.
- Keys: Wilderness GWD box (3010-3065 x 10110-10170, z 0)
  ecumenical key 1/60 via `npc-drops:add`, CA tiers
  1/55/50/45/40, limit 3 (Wilderness diary medium 4, hard
  5), counted inventory+bank, over-limit message.
- Wilderness boulder: NPC 6621 at 3053,10165,3, Move op1,
  60 Strength (boostable), 5.5 XP going in, one move/tick.

## Go seams found

- plugins.Api: RegisterArea, OnObjectFirst/Second/ThirdClick,
  OnNpcDeath, OnPlayerLogin, OnCustomEvent, RegisterCommand,
  PersistAttribute, OnServerStartup,
  RegisterNpcCombatMethodProvider(ids, ctor, singleton),
  SpawnNpc/RemoveNpc, GetObjectManager, GetTaskManager,
  Core().Cycle. Object events carry ObjectID + Location.
- game.Area hook fields (PostEnter/PostLeave/Process/
  CanAttack/NpcAggression/IsMulti) + NewBoundary;
  TemplatedInstanceArea (NewTemplatedInstanceArea, SetChunk,
  Tile, Enter/Leave via embedded PrivateArea, Destroy,
  GetPlayers, Entities, Detach) — Construction precedent.
  PrivateArea postLeave destroys when empty; godwars wraps
  the hooks as Construction does.
- Combat: BaseCombatMethod embed, PendingHitConfig
  (Delay/RollAccuracy/BypassProtectionPrayer), CreateProjectile
  + WithAngle/WithProgress + TicksToLand, CentreOf/
  FlightDistance, PrayerActive, SetCombatFlag
  (CombatFlagNoRetreat), InCombat, Combat.Attack/Target/Reset,
  SendSound/NewSound, interfaces.SendBossKillCount,
  npcdrops.AddEvent, MovePlayerTo, ResetPrayerDrain.
- Agility ObstacleRunner exists but is unexported: this phase
  adds a small exported facade (agility.RunObstacle step
  constructors + IsBusy + HoldAgilityCrossing) so crossings
  share the busy lock and step timings upstream shares.
- Chamber spawns: definition.Store.NPCSpawns() already loads
  npc-spawns.json; cmd/server installs the filtered rows via
  godwars.SetChamberSpawns after loadGameDefinitions (the
  Slayer definition-seams precedent). Item names need no
  wiring: Player.ItemName reads the installed source.
- diary:is-complete has a live answerer (achievementdiaries,
  struct-or-map payload). ironman:mode / combat-achievements:
  tier / npc-rivalries:add / boss-hud:hide have no Go
  answerer/consumer yet: emits fire with TS shapes and read
  defaults (not ironman, base key rate, armies idle) —
  fail-closed, named below.

## Seams missing -> built this phase

- CombatFactory.applyStyleDamage has no Go form: add
  game.ApplyStyleDamage (bounds ride as flat bonuses through
  GetHitDamage, protection bypass mark, HP cap).
- NpcDefinition.setRespawn(150) has no Go form: add a
  per-id respawn override registry in game (consulted by
  NPC.BeginRespawn), registered at server startup.
- ObstacleRunner facade (above).
- smartMove (boulder): no Go form; MovePlayerTo to the
  passed tile (instant, named deviation — TS smartMove
  walks the last tiles).

## Residuals (fail-closed, named)

- Nex / Ancient Prison unported (separate entry, next
  candidate); ancient essence only accrues if a future Nex
  port credits it — the god row, varbit and protection list
  are here.
- NpcRivalries unported: `npc-rivalries:add` emits, armies
  do not fight each other yet.
- Ironman mode unported: `ironman:mode` unanswered reads
  "none", so the occupied-chamber ironman refusal never
  fires until Ironman lands.
- Combat Achievements unported: key rate stays 1/60.
- Wilderness diary tiers beyond Lumbridge unported:
  diary:is-complete answers false for wilderness, key limit
  stays 3 until that diary lands.
- allowSummonPet=false on the chamber instance: no Go pet
  seam on PrivateArea; pets unported, nothing to refuse.
- applyPrayerDrainModifiers absent in Go (TS guards with
  typeof): K'ril drains the unmodified half.
- Private-instance NPC unique keys: Api.SpawnNpc has no
  unique-key parameter; chamber NPCs spawn ownerless with
  skip-default-respawn + own 150-tick respawn, as TS.
- Instance door/altar clicks inside the copy resolve by
  object id (same ids as shared), as upstream.

## Batches

1. Plan + data/common/rules + engine seams (ApplyStyleDamage,
   respawn override, agility facade).
2. Dungeon + entrance + crossings + wilderness boulder.
3. Chambers (doors/instances/altars) + keys.
4. Combat methods + generals/bodyguards.
5. Wiring (pluginwiring blank import, godwars wiring for
   chamber spawns + world NPC list), plugin-list test,
   PORT_STATUS para 86, content 125 -> 127.

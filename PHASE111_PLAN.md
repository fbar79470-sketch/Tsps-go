# Phase 111 — Mage Arena I+II

Tyler queued 2026-12-17. Upstream `minigames/MageArena.plugin.js`
(48) + `magearena/` units (2,388 lines): BattleMages 157,
Followers 657, Kolodion 305, Levers 134, MageArenaI 362,
MageArenaII 190, Spells 128, Statues 161, Symbol 246.
HEAD a724f72, content 159/577, 6,466 tests. Full port attempted.

## Census (upstream vs Go)

Already in Go, no work: god spells + Charge gate (answers via
`mage-arena:cape-received`, unanswered until now), Chamber
guardian staff shop, bank lever pair + chest (world content),
transcript playback for Kolodion/MA2 pages, ObstacleRunner
exported facade (agility), quest runtime (internal to quests
pkg — needs a small exported `quests.RegisterQuest` facade,
runner_export precedent), combat-method providers,
PendingHit/ApplyStyleDamage, FreezeTicks, TeleBlock, Projectile,
CreationMenu, destroy-item:prompt, npc-drops:roll, dialogue
variant/condition/choice/action/line + npc-dialogue:start
(StartNamedRequest with Select).

Missing = the whole plugin. Port into
`internal/content/magearena`, one file per unit:
1. Spells: 100-cast charging counters per god (persisted),
   onSpellDisabled gate outside arena (magic:spell-unlocked
   lift), onCombatHitResolved counting vs battle mages in arena.
2. MageArenaI: miniquest (varp 267, stages 1/6/7/8, journal),
   Kolodion intro/duel dialogue (60 Magic), guardian staff
   dialogue, zone enter/exit duel spawn (5 forms 1605-1609,
   transform on before-death, magic-only via canAttack +
   hit-damage zeroing), return to bank, legacy staff restore.
3. Statues: pray-at 2873/2874/2875, first cape on floor +
   cape-received attribute + stage 7, later CreationMenu
   mode 23 multi-take; cape-received answerer (closes Charge).
4. Levers: arena pair 9706/9707 (gate: duel started; teleblock
   via CheckTeleportReqs), sparkling pools 2878/2879
   (statement box, exact-move jump, chamber gate stage>=6).
5. BattleMages: 1610/1611/1612 god-spell method (speed 4,
   spell set/previous-cast), aggression via per-instance
   definition wrapper (aggressive, no tolerance) patched on
   player-process in arena; cape-wearer + unfinished-duel
   exclusion via onCanAttack (no isAggressiveTo instance seam).
6. MageArenaII: miniquest (varbit 6067, stages 0-4, journal),
   components attribute + varbits 6063-6066, login sync, owns().
7. Kolodion: transcript variant picker by MA2 stage, condition
   answers (cast tiers 51/90/100, mastered, 75 Magic, symbol
   room/owned), accept choice, symbol hand-out, remains
   hand-ins (chain same conversation, tail select), cape imbue
   (item-on-NPC, capeSteps select), holding line fill.
8. Symbol: Activate locator (17 spawn points transcribed,
   temperature bands, warmer/colder, 8-16 damage, timer
   varbit 6062 stepping 18 ticks in Wilderness, rotate/moved),
   destroy prompt, login timer resume.
9. Followers: summon (spawn form + anim, sound, attack),
   combat method (speed 6, distance 10; god spell w/ drain,
   melee beside, Derwen healer summons + heal projectiles,
   specials: barrage/teleblock/energy ball/shock wave,
   protection-prayer halving via bypass+scale), god-spell-only
   damage, remains drop gate + untradeable line, dismiss on
   logout/disconnect/defeat/rotate/owner leaves Wilderness,
   remains unbankable + lost on death + destroy prompt.

## Seams to add (small)
- `quests.RegisterQuest(api, def)` exported facade on shared
  runtime (MA I/II register from the minigame plugin, as
  upstream). Quest count 68 -> 70/193 (two miniquests).
- `magearena.SetBlockedSeam` + cmd/server wiring
  (regions.BlockedInArea, barrows precedent) for follower
  spawnTile/dragTile; nil seam reads open (tests).
- TeleBlock 120/60s: game TeleBlockApply is 300/150 fixed;
  add seconds-parameterised apply in game, spell path unchanged.

## Deviations / gaps to name
- onNpcHitModify unported: protectDuel/godSpellOnly ride
  OnCombatHitDamage (per hitsplat, spell read from attacker's
  selected/previous cast, as Spells.spellOf does).
- Battle-mage cape aggression exclusion rides onCanAttack,
  not an isAggressiveTo instance override (none in Go);
  definition aggression is a per-instance wrapper, not a
  startup definition mutation (no store setter).
- SpawnNpc positional shape: ownerOnly/wander set on NPC;
  unique spawn-point claim has no Go form — one-per-point
  enforced in-package by tracking active followers per point.
- Attribute locations object: persisted as JSON-shaped map;
  reads normalise map[string]any (diary precedent).
- Not live/phone-verified (VM down).

Content 159 -> 160/577 expected. ONE full suite.

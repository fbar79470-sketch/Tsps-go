# Phase 114 — King Black Dragon

Tyler queued (last before Duel Arena). HEAD 16a1388,
content 172/577, quests 70/193, 6,490 tests. One package
`internal/content/kingblackdragon`, one plugin value
(members); data transcribed, no verbatim JSON.

## Census (upstream vs Go)

Upstream: bosses/KingBlackDragon.plugin.js (286 lines),
no subfiles/data. Uses combat/DragonfireProtection
(already ported as internal/content/dragonfire).
CombatAchievements task file is a separate entry, not
this plugin — unported, named gap.

Landing (1 upstream entry, 172 -> 173/577):
1. Lava Maze ladder 18987 first-click: echo-boss:entry
   emit (no Go consumer — league echo orb unported,
   fail-closed: entry proceeds, hespori precedent), then
   ladders:climbDown to lair (2271,4680,0) with
   onArrival diary:task wilderness
   enter-the-king-black-dragon-s-lair (diaries answer).
2. Lair lever 1817 first-click: lever teleport to
   (3017,3850,0) via game.Teleport TeleportTypeLever
   (runecrafting precedent; no lever:teleport consumer
   in Go).
3. Combat method for KING_BLACK_DRAGON{,_2,_3} ids
   resolved from cache display name (dragons precedent;
   tables installed in cmd/server before hub Load):
   starts MAGIC/dragon breath; anim 84 + projectile
   393/396/394/395 (dragon/ice/poison/shock), delay 40,
   heights 43->31; melee anim 91; attack distance 8.
   Breath hit: no accuracy roll, protection bypassed,
   delay = projectile arrival ticks; damage uniform
   0..max from KBD's own tables (fiery 65 unprotected,
   special 50; shield/prayer/antifire/super-antifire
   matrix transcribed), breath messages (spam channel
   except burn), dragonfire-breath emit for shield
   charging (needs exported dragonfire.EmitBreath).
   NPC target: uniform 0..unprotected max.
   Special effect on damaging hit: 1/2 unprotected,
   1/8 with shield and/or Protect from Magic — ice
   freeze 10 ticks, poison severity 40 (first hit 8),
   shock drains 2 from every stat except Hitpoints
   (floor 1).
   Finished: adjacent (footprint distance <=1) 1/3 magic
   else melee; distant always magic; breath pick 50%
   fiery, else ice/poison/shock equally.

Gaps (named, fail-closed): echo-boss league entry
prompt (no consumer); Combat Achievements KBD tasks
(separate unported entry); without cache tables the
combat provider is unregistered (dragons precedent),
ladder/lever still wired.

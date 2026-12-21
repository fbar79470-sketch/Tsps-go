# Phase 128 — PlayerBots slice 4: combat training + PvP

Tyler ordered bots (2026-12-20); slice plan in PHASE125_PLAN.md.
HEAD 9cbbbf9 (content 212/577, quests 70/193, 6,640 tests).
VM down: no deploy, no push (parent pushes/archives).

## Census (upstream slice-4 surface, ~/tsps-bfd81e3)

Code (~8,100 lines): TrainCombat 547, PvpCombat 65,
brain/pvp PvpController 1,409 + PvpSeekIndex 174;
behaviours/pvp Assignment 217, Chatter 283, LoadoutRegistry
73, ProfileRegistry 166, TargetFilters 23, TierLoadouts 139,
RegionDensity 25, WildernessHotspotRegistry 192;
behaviours/policies Avenge 237, RuntimeCache 405, JumpOnKill
183, Loadout 525, Pressure 504, SpecialAttack 558,
TargetSelection 125, Timing 59; behaviours/nodes/pvp
Execution 692, Defensive 181, FreezeAndKite 396,
JumpKilledTarget 176, ValidateEngagement 125, Vengeance 120,
ReplenishAfterKill 112; nodes/actions EatFood 189,
MaintainBoosts 101; PlayerAttackReaction 114.
PlayerBots.plugin.js: duel auto-accept (scripted), spell-rune
bypass, PvP weights (profile 18/48/24/10, loadout + hotspot
weights, PJ window 6s/chances), eatAtHpRatio 0.45,
playerAttackFleeChance 0.5.

Data (transcribed to Go literals, no verbatim JSON import):
- bot-combat-gear.json sha256
  4ce5effbc34f63e2e55612706bb6681851bd99d9785c5161476e1ac44184e05a
  melee 7 tiers / ranged 6 / magic 4 (minLevel 1..60).
- bot-activities.json sha256
  e077f4b2ca63bcc1bd4805bbb69dd3d2001c22382416189cbe7be8c9c7f317f2
  combat_training (food TROUT x16, styles melee/ranged/magic,
  duration 300–720s, maxFailedTargets 6, exclude Duck/
  Duckling, 5 stages beginner..expert npcLevels 1-5..45-100),
  pvp / pvp_engage activities (capacity 64).
- bot-sites.json sha256
  0d1843380cab64c1bccfc5ea095cab2cf2e0bae24da0251c6fe417d361e0031f
  PvP hotspots edge_low (3073,3531 pure 55–85), edge_mid
  (3090,3531 mid 88–100), edge_mains (3108,3531 main
  115–126) 5 bots each smiteOnly, varrock_ditch (3243,3526
  f2p) 10 bots; weights seek/bait/fight/escape, roam,
  lingerMs, maxFights; pvp pool botPool 845,
  activeRegionBotsPerRegion 16, inset 1, smiteOnlyRegions
  0:47:54/0:48:54/0:47:55/0:48:55.
- pvp-bot-loadouts.json sha256
  c4d4bf071855528566796e0bdbeceec3232e7d109555149a06f44fcd2d54384d
  28 loadout groups (tags + archetype lists), 103 archetypes
  (stats [atk,def,str,hp,range,pray,magic], spellbook,
  equipment choices, inventory), combat pools, cosmetics,
  magic packages.

Deviation (named): upstream ships PvP sites enabled + an
845-bot regional pool, i.e. boot spawns them. Slices 1–3 kept
boot unchanged (AI off, lumbridge site disabled); slice 4
keeps that: hotspots/pool are transcribed with upstream
counts but spawn only when PlayerBots:sites opts in
({"edge_low":{"enabled":true}} per hotspot, or
{"pvp":{"enabled":true,"pool":N,"perRegion":N}} for the
regional pool). Counts are operator-capped, never 845 by
surprise on Tyler's phone-hosted VM.

## Slice 4 design (Go, reduced form)

- combatdata.go: generated Go literals for gear tiers,
  stages, loadout groups, archetypes (equipment/inventory as
  enum-key choice lists), hotspots, profiles (novice/
  standard/veteran/elite key params), chatter lines. Item
  enum keys resolve through a cmd/server seam over cache
  gamevals (lowercased key, hunter precedent), fail-closed:
  unresolved keys are skipped, never guessed ids.
- Combat training: lumbridge combat_training site bots now
  spawn (novices/intermediates counts summed as slice 2);
  style rolled melee/ranged/magic, levels in tier band,
  gear tier by level equipped slot-wise, trout x16, ammo/
  runes granted; brain seeks attackable NPCs in the stage
  npcLevel band (NPC seam extended with combat level +
  actions; Duck/Duckling excluded, one claim per NPC),
  attacks via Combat().Attack, eats at 45% HP (item-action
  emit, new Api.EmitItemAction seam), retreats to site at
  low HP/no food, re-gears/restocks, activity duration
  300–720s then switch like other modes. Magic autocast:
  spell-rune bypass hook (bots) + autocast set when the
  combat seam allows; else melee fallback named.
- PvP assignment: profile by upstream weights (or hotspot
  allowedProfiles), loadout by style tags (f2p rule from
  WildernessHotspotRegistry.siteToHotspot) + combat band,
  archetype weighted; stats/equipment/inventory applied.
- PvP controller per bot: seek/bait/fight/escape weighted
  states around hotspot anchor/area (roam radius, linger,
  maxFights then replenish/leave), target selection =
  wilderness level-range rule (game.Wilderness via
  AreaManager, wilderness-package precedent) + nearest +
  not-already-multi-attacked preference, engage via
  Combat().Attack, eat at profile ratio, spec when target
  low + energy (SetSpecialActivated), smite at smiteOnly
  hotspots/regions else protect prayer by opponent style
  guess, retreat below profile ratio toward anchor/south,
  chatter lines on engage/kill/death/safing (ForceChat),
  death → respawn at hotspot after delay with fresh kit
  (replenish), fights counted.
- Regional pool: when opted in, maintain up to perRegion
  bots in each real player's wilderness region (3x3 active
  regions, inset), capped by pool; bots assigned nearest
  hotspot loadout/profile, despawn when region empties.
  PlayerBots:activeRegionBotsByRegion config declaration
  read as per-region overrides.
- Plugin glue: scripted-bot duel auto-accept custom events,
  spell-rune bypass for bots (PlayerBots.plugin.js).

## Gaps named in slice 4

Freeze/kite + vengeance + PJ/jump-on-kill/avenge policies,
pressure/timing micro-policies (1-tick switches, combo eats
beyond profile chance), loadout pools/cosmetics/magic
packages (archetype kit only, first-choice equipment),
deep-wild navigation/ditch crossing (anchor roam only),
death loot (slice 5), LOD/budget (slice 5), unresolved
item enum keys skipped (alias table not transcribed).
Next: slice 5 runtime depth (commands/diagnostics/status,
death loot, LOD/budget, stress bots).

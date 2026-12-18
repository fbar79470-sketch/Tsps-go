# Phase 93 — PestControl census

Upstream (read-only, bfd81e3): `plugins/minigames/PestControl.plugin.js`
(1,312) + `pestcontrol/Bots.PestControl.js` (613) +
`pestcontrol/Rewards.PestControl.js` (189); tests
`tests/pest-control-{bots,collection-log,leave,xp-gate}.test.cjs`.
One plugin value, members: true. Content 128 -> 129.

## Surface

- Landers: 3 boats (novice 40+/3pts, intermediate 70+/4, veteran
  100+/5), gangplank join (combat gate, follower refusal), ladder
  leave ("You leave the lander.", spam-typed), waiting areas with
  overlay 407, queue 5..25, 500-tick countdown, grouping-aware
  boardingParty, bot fill to 25 (`botsNeeded`), bots log out when
  no real player remains.
- Match (PrivateArea over game bounds): Void Knight (2950-53) +
  Squire (2949), 4 portals (shielded ids, HP 200/250/250, shield
  order one of 6, drops at tick 25 + 50 each, message), pest waves
  every 10 ticks (1 per live portal, cap 100, weighted types, tier
  id tables), activity 100 decaying 1/5 ticks, +damage (x2 portals/
  spinners), repair +10; win = portals dead or 2,000 ticks, lose =
  knight dead / all left; rewards activity>=1: boat points (through
  `minigame:points`), `pest-control:won`, coins combat*10; overlay
  408 + activity varbit 5662.
- Pests: shifter teleport-to-knight, torcher/defiler custom combat
  methods (projectiles 647/656, distance-scaled landing), spinner
  heals its portal 10-20/4 ticks + poison burst on portal death,
  splatter explodes (structures/players/NPCs 5-24), ravager breaks
  structures, brawler plain melee. Structures: barricades/gates
  from map objects in bounds, damage states, gate open/close by
  group, repair click (hammer+logs, 5 Crafting XP), island ladder
  climb. Guards: no attacking knight/squire/shielded portal, no
  teleport out, alchemy spells 1162/1178 refused, safe death
  (respawn at landing, no item drop, incl. death-during-finish),
  Squire Leave/Talk-to (+ dialogue leave step), escape crystal,
  login inside bounds -> outpost.
- Rewards (interface 243, varp 261, cap 4,000, persisted
  `pest-control:points` already in persist allowlist): 21 XP rows
  (7 stats x 1/10/100 pts, +1%/+10%, floor(level^2/600)*35/32/18,
  level 25 gate, xp-lock + can-gain gate refusals), herb/mineral/
  seed packs (noted, seed table weights), 7 void items (42s + 22
  Prayer), void seal(8); inventory-space check, collection-log emit.
- Bots: roles (defenders 1-4, repairers at 8/12, attacker squads
  per portal), behaviour (defend knight / attack spinner>portal>
  pests / repair, gate open+close-behind, staging posts, stuck
  detours), repairer hammer+12 logs.

## Go seams / deviations (named, fail-closed)

- PlayerBots is unported: no bot factory, generated PvP loadout, or
  roaming metadata. Bot fill goes through a coordinator seam
  (`SetBotFactory`, cmd/server) creating sessionless IsBot players
  with a fixed melee loadout scaled to the boat; bot behaviour is
  ported in-package and driven from the match tick. Without the
  seam, landers simply wait for real players.
- `onPlayerDealtDamage`/`onPlayerBeforeDeath` have no hub family:
  activity/damage read `OnCombatHitResolved` (PendingHit total);
  dying-in-match mark reads the game-side
  `CombatHooks.OnPlayerBeforeDeath` chain via coordinator wiring
  only if free — otherwise death safety rests on the match check +
  ShouldDropItemsOnDeath (see code; chained, never clobbering).
- NPC definition stats are copy-out/no-setter: portal defence
  bonuses (120 def, 100s, weak style 0) and pest stat rows cannot
  be written; cache definition stats stand. Pest HP floor
  (max(def, level*2)) and portal HP are set per-NPC. Portal
  no-retaliate flag: set via attribute if the engine reads it,
  else named residual.
- Structures enumerated by scanning MapObjectsAt over game bounds
  once (cached); replacements register through ObjectManager.
- Grouping / collection-log / escape-crystal / league consumers
  are unported: emits fire with typed payloads, unheard.
- XP rewards: engine AddExperience is int/tenths-truncating, so
  the exact .5 tenths (353.5) land as 353 — pre-existing engine
  deviation. Displayed per-point plugin message
  (`pest-control` xpPerPoint) has no Go plugin-message seam: the
  cache interface draws its own rows; named residual.
- Bot walk uses MovementQueue.RequestWalk (pather); combat
  permission via CanAttack emit equivalent is the match guard.

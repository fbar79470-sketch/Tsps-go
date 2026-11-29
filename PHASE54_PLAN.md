# Phase 54 — Slayer skill: tasks, masters, points, rewards, superiors, finishers, bracelets

## 0. Baseline and goal

- Baseline: HEAD `819990e` (Phase 53 Firemaking). Verified suite at baseline:
  **5,542 tests, 38 packages** (re-verify at start; any drift is the worker's
  first finding). Hub: **66 of 108 families firable** (Phase 53 added
  `onItemOnGroundItem`), content row **31 of 577**.
- Goal: port the Slayer entry plugin — `Slayer.plugin.js` (34 lines, 18 units)
  + `slayer/*.Slayer.js` (3,570 lines) — behind the Go hook registry:
  task assignment (weighted pick, eligibility, boss tasks, Konar areas,
  Krystilia Wilderness rule), kill counting + Slayer XP, streaks + points,
  the Rewards interface (unlocks, extend-all, cancel, block/unblock, buy),
  Mortimer's task choice, the Offer choice, master dialogues
  (Assignment/Talk-to/transcript conditions), the Slayer-level attack gate,
  gem/ring checks, protective gear + kurask/turoth immunity, finishers,
  superiors + uniques, Slayer keys, bracelets, Cave Horror combat, the
  Morytania Diary tower boost, and the Dev commands. Unit tests + live
  verification under `/home/hatch/smoke54/`. Content row **32 of 577**
  when it lands.
- **No verbatim data import is needed.** The five `plugins/skills/data/
  slayer-*.json` files are hand-authored plugin data (not generated dumps);
  their values are transcribed into Go source tables (§4.2) with a
  generator script + round-trip verification (Phase 33 precedent), never
  copied as assets. The cache's own Slayer tables are read from the cache
  at load, exactly as TS does (`Data.Slayer.js`). If any gameval fails to
  resolve, that is a data gap to report, not a silent skip.

## 1. Upstream survey (grounded)

### 1.1 File map

| File | Lines | Role |
| --- | --- | --- |
| `server/plugins/skills/Slayer.plugin.js` | 34 | Entry plugin; `register` calls `init` then `attach` on 18 units in order. `members: true`. |
| `slayer/Data.Slayer.js` | 301 | Cache tables + `slayer-masters.json` + `slayer-areas.json`; task/master/boss/area/unlock/modifier indexes; `npcTaskId` (param 50), `npcCountsFor`, `isTaskMonster`, `taskLevel` (mode level over attackable NPCs), `inArea`. |
| `slayer/State.Slayer.js` | 143 | Slayer state in varps/varbits; `slayer:varps` snapshot attribute; login restore; old-attribute cleanup. |
| `slayer/Tasks.Slayer.js` | 633 | Assign / count / complete / cancel; `current`, `eligible`, `weightedPick`, `rollAmount`, `rollBoss`, `stillHunting`, `clear`, `countsFor`, `npcKilled`, `complete`, `grantPoints`; answers `slayer:on-task`, `slayer:current-task`, `slayer:has-unlock`, `slayer:grant-points`, `slayer:leave-task-area`; emits `slayer:task-kill`, `slayer:task-assigned`, `slayer:task-completed`. |
| `slayer/Choice.Slayer.js` | 167 | Mortimer's 2-or-3 task choice (`slayer_task_choice`, content component `slayer_task_choice:content`); roll into `slayer_choose_task_*` varbits; pick → `Tasks.assignChosen` → `slayer:task-chosen`. |
| `slayer/Offer.Slayer.js` | 173 | League-relic task offer: `slayer:task-offer` query, chatbox menu, amount prompt, `slayer:offered-tasks` attribute. No Go producer for `slayer:task-offer` — offers never fire (§4.3). |
| `slayer/Masters.Slayer.js` | 602 | Assignment option (op3), Talk-to assignment, transcript conditions/actions/line-fill/choice hooks, Turael replacement, Mortimer choice flow, Trade (equipment shop) + Rewards (op4/op5) via `onAnyNpcInteraction`. |
| `slayer/Combat.Slayer.js` | 34 | `onCanAttack`: Slayer level gate (`You need a higher Slayer level to know how to wound this monster.`). |
| `slayer/Checks.Slayer.js` | 87 | Enchanted gem Check/Activate + Slayer ring Check; streak/points lines; `slayer:check`; remote-task menu (`slayer:remote-task`, no producer — menu never shows, §4.3). |
| `slayer/Rewards.Slayer.js` | 337 | Rewards interface 426: unlock/extend-all/cancel/block/unblock/buy; task-list sub-interface 924; Yes/No popup (script 4212); `slayer:open-rewards`, `slayer:cancel-task`, `slayer:reward-cost` (no producer — costs stand). |
| `slayer/Equipment.Slayer.js` | 176 | Protective gear (punish unprotected: force-accurate/max hit, bypass prayer, drain, forceChat); kurask/turoth immunity (`leaf-bladed` weapons, `broad` ammo, `MAGIC_DART`); `needsWorn` (harpie bug swarm); thrall immunity (`magic:thrall-attack`). |
| `slayer/CaveHorror.Slayer.js` | 112 | Custom combat method for 5 cave-horror NPC ids: scream (guaranteed 1/10 max HP, Protect from Melee only) vs kick; icon coin toss; magical-melee accuracy. |
| `slayer/SlaughterBracelet.Slayer.js` | 88 | 30 shared charges, 25% proc prevents decrement; Check/Break item actions. |
| `slayer/ExpeditiousBracelet.Slayer.js` | 87 | 30 shared charges, 25% proc credits a second kill; Check/Break. |
| `slayer/Finishers.Slayer.js` | 137 | Gargoyles/Dusk/Dawn/rockslugs/lizards/zygomites: `onNpcBeforeDeath` (kept alive at 0 HP until finished), `onItemOnNpc` (finish), `onItemOnItem` (fungicide refill). |
| `slayer/Superiors.Slayer.js` | 241 | 1/200 superior spawn on task kill (Bigger and Badder, bit 35); superior XP = 10× HP; unique tables; `npc-drops:add` uniques; `slayer:superior-spawned/killed/again/rewards`, `slayer:is-superior`. |
| `slayer/Keys.Slayer.js` | 92 | Brimstone key (Konar, 23083) + Larran's key (Krystilia, 23490) on `slayer:task-kill`; combat-level denominators; superior always drops. Closes the Phase 50 gap 33(i) (keys stripped from drop tables at load). |
| `slayer/MorytaniaDiary.Slayer.js` | 61 | Diary tier XP boost (1.025/1.05/1.075/1.1) in the Slayer Tower; `diary:is-complete` has no Go producer — boost is 1 until diaries exist (§4.3). Needs Slayer area 9's first box + `SlayerTower.plugin.js` basement bounds + Grotesque Guardians roof bounds (coordinates only, transcribed with citations — the boss itself is out of scope). |
| `slayer/Dev.Slayer.js` | 99 | `::completetask`, `::slayerpoints`, `::clearunlocks`, `::superior`, `::slayertask`, `::mortimertasks` (DEVELOPER). |

Outside `skills/` the entry touches (read, do not port): `plugins/areas/
SlayerTower.plugin.js` (basement bounds only), `plugins/bosses/data/
grotesque-guardians.json` (roof bounds only), `plugins/npcs/NpcDialogues.
plugin.js` (transcript engine — already in Go, Phase 47).

### 1.2 Cache tables (probe-verified 2026-11-28 against the rev-242 cache at `/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03`, temp probe deleted after use)

| Table | Id | Rows | Columns (as returned by `GetDbColumns`) |
| --- | --- | --- | --- |
| `slayer_task` | 113 | 164 | id, min_comlevel, min_stat_requirement_all, min_stat_requirement_any, leagues_min_comlevel, leagues_max_comlevel, quests_required_all, quests_required_any, regions, name_lowercase, name_uppercase, slayer_tip, twisted_min_comlevel, equipment_required, task_sublist, extension_min_max, extension_additive, unlock_weighting, block_unlock, restricted_content |
| `slayer_master_task` | 114 | 361 | master_id, task, weight, min_amount, max_amount, areas, task_unlock, modifier, skill_guide_icon |
| `slayer_task_sublist` | 116 | 33 | subtable_id, task_subtable_id, slayer_master_exclusive, exclude_slayer_master, task |
| `slayer_area` | 115 | 56 | area_id, world_region, area_text, area_name_in_helper, area_hint, min_stat_requirement_all, min_stat_requirement_any, quests_required_all, restricted_content |
| `slayer_unlock` | 117 | 67 | bit, cost, icon, name, description, refundable, list_position, related_task |
| `slayer_modifiers` | 131 | 6 | id, name, description, requirement, sprite |

TS reads only a subset (`Data.Slayer.js:82-158`): task `id`,
`name_lowercase`, `name_uppercase`, `min_comlevel`,
`min_stat_requirement_all/any`, `extension_min_max` or
`extension_additive`, `block_unlock`; master-task `master_id`, `task`,
`weight`, `min_amount`, `max_amount`, `areas`, `task_unlock`,
`modifier`; sublist rows with `subtable_id == 1` (Boss task, id 98);
area `area_id`, `area_text`, `area_name_in_helper`, `area_hint`;
unlock `bit`, `cost`, `name`, `description`, `refundable`,
`related_task`, `list_position` (tab: 0 Unlock, 1 Extend, -1 neither);
modifier `id`, `name`, `requirement`. The leagues/twisted/quests/
regions/equipment/restricted columns are NOT read by TS — do not read
them in Go either (a cache update moving columns must not change
behaviour; read by column NAME, as TS does).

### 1.3 Varps / varbits / components / enums (probe-verified, same probe)

- Varps (by gameval name → id): `slayer_count` 394, `slayer_target` 395,
  `slayer_count_original` 4258, `slayer_area` 2096,
  `slayer_rewards_unlocks` 1076, `slayer_rewards_unlocks1` 1344,
  `slayer_rewards_unlocks2` 5587, `slayer_mortimer_tasks_completed` 5720,
  `slayer_league_relic_culling_spree` 5529, `if1`–`if6` 261–266.
  `slayer_master`, `slayer_points`, `slayer_tasks_completed`,
  `slayer_wilderness_tasks_completed` are **varbits, not varps**
  (4067, 4068, 4069, 5617) — the probe confirmed `GetVarpId` fails for
  them, as TS's `State.varbit` use implies.
- Varbits: `slayer_target_bossid` 4723, `slayer_modifier_id` 15776,
  `slayer_modifier_value` 15777, `slayer_modifier_negative` 15778,
  `slayer_choose_rolled_master` 15786, `slayer_choose_task_1` 15799,
  `slayer_choose_task_1_boss_id` 15803, `slayer_choose_task_1_modifier_id`
  15789 (slots 2–3 follow the same naming), `slayer_toggleoff_superiormobs`
  14825, `slayer_toggleoff_fossilwyvernblock` 14824,
  `slayer_toggleoff_longerrevenants` 14823, `combat_level_reqs_disabled`
  4745, `mortimer_introduction` 15785, `slayer_master_in_focus` 17868,
  `slayer_blocked_turael_1` 17812, `slayer_blocked_duradel_1` 17848.
  Block varbits are `slayer_blocked_<master.blocks>_<1..6|diary>` — resolve
  each at use time; a missing one is skipped (TS: `getVarbitId(...) ==
  null` → continue). `slayer_killerwatt_var` does NOT resolve as a varp
  in rev 242 — `State.save` must skip unresolvable persisted ids, as TS
  does (`filter((id) => id != null)`).
- Components: `slayer_task_choice:content` 15466499 (group 236),
  `slayer_task_choice:close_button` 15466500.
- Enums: 840 (6 entries: buy items), 841 (2 entries: amounts per
  purchase), 842 (6 entries: prices) — read the actual key→value pairs
  off the cache at port time; do not assume 841 is per-item.
- Objs (gameval → id): `konar_key` 23083, `slayer_wilderness_key`
  23490, `bracelet_of_slaughter` 21183, `expeditious_bracelet` 21177,
  `slayer_ring_8` 11866, `witchwood_icon` 8923. `enchanted_gem`,
  `rock_hammer`, `bag_of_salt`, `ice_cooler`, `fungicide_spray_10`
  do NOT resolve by those gameval names — the gem/rings resolve by
  NAME through `onItemActionNamed` (as TS does), finishers resolve by
  the numeric ids in the transcribed `slayer-finishers.json`.
- NPCs: `slayer_master_steve` 6798 resolves. Plain master names
  (`turael`, `duradel`…) are NOT NPC gamevals — masters resolve by
  cache NAME via `slayer-masters.json` (`masterForNpcName`).
- NPC params (probe): 16,876 NPCs total; **2,238 carry param 50 ≥ 0**
  (task id), **376 carry param 1361 ≥ 0** (boss param). The
  `taskSlayerLevels` full-NPC scan is feasible in Go at load.

### 1.4 The five JSON data files (transcribe, §4.2)

| File | Bytes | Content |
| --- | --- | --- |
| `slayer-masters.json` | 8,409 | 10 masters (id → names, blocks, combat, slayer, points, blockCost, replacesTasks?, wilderness?, locations?, bosses?); `bosses` 33 boss ids → name lists; `taskNpcs` 14 task ids → name sets; `taskQuests` ~40 task ids → `{any:[quest keys], started?}`; `freeTasks` 4; `streakMultipliers` [[1000,50],[250,35],[100,25],[50,15],[10,5]]; `cancelCost` 30. Masters: 1 Turael/Aya (combat 0, slayer 1, points 0, blockCost 40, replacesTasks), 2 Mazchna/Achtryn (20/1/6/50), 3 Vannaka (40/1/8/60), 4 Chaeldar (70/1/10/70), 5 Duradel/Kuradal (100/50/15/100), 6 Nieve/Steve (85/1/12/90), 7 Krystilia (0/1/25/100, wilderness, bosses [9..15]), 8 Konar quo Maten (75/1/18/80, locations), 9 Spria (0/1/0/40, blocks `turael`), 10 Mortimer (100/70/0/120). |
| `slayer-areas.json` | 4,956 | 54 areas: id → `{name, boxes:[[minX,minY,maxX,maxY], …]}`. Konar's areas. |
| `slayer-finishers.json` | 2,730 | 6 finishers (Gargoyle/Marble gargoyle, Dusk, Dawn, Rockslug/Giant rockslug, Lizard/Small/Desert Lizard, Zygomite/Ancient Zygomite) + `fungicide` 7432. Fields: names, threshold (9/9/9/4/4/7), unlockBit (0/0/0/1/2/3), items/consumed/sprays/emptySpray, weapons ([11037] brine sabre, rockslugs only), animation 401, finished/tooStrong/lastLegs/empty messages, wastedEarly (salt/cooler only). |
| `slayer-gear.json` | 4,204 | 9 monsters (Banshee, Aberrant spectre, Dust devil, Smoke devil, Thermonuclear smoke devil, Basilisk…, Wall beast, Sourhog, Fever spider) with protection prefixes, hit / hitRange [20,30] / hitHitpointsPercent 12.5, bypassPrayer, drain / drainTo / drainPercent / drainOfCurrent, forceChat (`Argh! My eyes!`); `immune` (names Kurask/Turoth/King kurask/Spiked Turoth; weapons `Leaf-bladed`; ammo `broad`; spells `MAGIC_DART`); `needsWorn` (Harpie Bug Swarm → `Lit bug lantern`); `thrallImmune` (Kurask, Turoth, Vyrewatch Sentinel). |
| `slayer-superiors.json` | 2,443 | 38 normal→superior name pairs; `chance` 200; `unlockBit` 35; `xpPerHitpoint` 10; `message` `<col=ff0000>A superior foe has appeared...</col>`; `uniques` 2 tables of 16: `{IMBUED_HEART:2, DUST_BATTLESTAFF:7, MIST_BATTLESTAFF:7}`, `{ETERNAL_GEM:2, NOTHING:14}` (item names resolve via `GetObjId` on the lowercased gameval name — verify at port time). |

### 1.5 Mechanics (function map)

- **State** (`State.Slayer.js`): every Slayer varp/varbit is the
  client's; the server keeps them current and persists a snapshot
  (`slayer:varps` attribute, non-zero varps only + the 3 toggle varbits
  by name). On login the snapshot is re-sent and the old plugin's
  attributes (`slayer:task`, `slayer:points`, `slayer:streak`) are
  cleared. `slayer_points` writes also emit `persistence:save`
  (`slayer-points` reason).
- **Assignment** (`Tasks.Slayer.js:assign`): eligible rows = master's
  `slayer_master_task` rows whose task the player has the Slayer level
  for (`taskLevel`: most common level among attackable monsters counting
  for it, lower on tie; disguises without Attack excluded; bosses
  sharing a task id excluded), the combat level (unless checks off,
  Krystilia, or Slayer cape worn), the stat requirements (client stat
  ids index `Skill.values()`), the required unlock bought, no bought
  unlock removing it, not blocked. Weighted pick; amount min..max (or
  the extension range with its unlock; additive extensions add a second
  roll). Slayer cape (worn: bypass combat; worn-or-carried: 10% repeat
  of the previous task). Boss task → one qualifying boss task
  (`rollBoss`, 3–35 kills, rolled not chosen). Konar → one of the
  task's areas (`slayer_area` varp). Mortimer → `assignChosen` with a
  modifier (points / quantity / clues / superior-uniques / XP).
- **Kills** (`npcKilled`): counts when `npcCountsFor` (param 50, or a
  named-task monster) + Konar area match + Krystilia Wilderness match.
  Slayer XP = the monster's hitpoints (whole XP; §4.3 for the Go
  truncation rule). `slayer:task-kill` is emitted BEFORE the count falls
  (Superiors/Keys listen to it). Slaughter bracelet may prevent the
  decrement; expeditious bracelet may credit a second kill; count never
  goes below 0. At 0: `complete` — completion message (task XP total,
  `toLocaleString("en-US")`), streaks (`slayer_tasks_completed`, or
  `slayer_wilderness_tasks_completed` for Krystilia, or
  `slayer_mortimer_tasks_completed` for Mortimer), points: none for the
  first 4 tasks, then the master's points × streak multiplier (10th ×5,
  50th ×15, 100th ×25, 250th ×35, 1000th ×50 — check order: highest
  divisor first, `streakMultipliers` is stored descending), × the
  `slayer:task-reward` multiplier (no producer — 1). No-points masters
  (Turael/Aya, Spria: points 0) say so. Mortimer tasks give only their
  points modifier (no multiplier, no standard streak).
- **Blocking** (`Rewards.block`): costs the master's `blockCost`; slots
  `1..6` need 50–300 quest points (varp 101), `diary` needs the
  Lumbridge & Draynor elite diary (varbit 4538); blocking a task the
  master doesn't offer asks Yes/No first (popup script 4212, answer via
  the entered-amount action, 1 = Yes). Unblock is free. Cancel costs 30
  (100 Mortimer — `CANCEL_COST[master]`, `slayer_master` varbit).
- **Rewards** (interface 426): confirm_button (426:11) slots 0–66 =
  unlock bits (locked: buy for cost; unlocked: lock again, no refund;
  bits 35/43/53 toggle their varbit instead), 67 cancel, 68 block,
  75 extend-all, 76/77 store/unstore (NOT built — "Task storage isn't
  available yet."), 69–73 + 78 unblock slots 1–5 + 6, 74 diary slot.
  view_tasks (426:36) opens the task list (924). buy_items (426:25):
  enums 840/841/842, ops 2–5 buy 1/5/10/50. Opening sets
  `slayer_master_in_focus` + if1–if3 (count, task id, boss id) + if4–if6
  = 0, and `sendInterfaceFlagsRange` on confirm (0–78, op1), view_tasks
  (0–1, op1), buy_items (0–5, op2|op3|op4|op5|op10). Buttons answer only
  while the interface is open (`whileOpen` — the Phase 52/53
  `getInterfaceId` guard).
- **Choice** (`Choice.Slayer.js`): 2 tasks, 3 after 50 Mortimer tasks;
  each with one modifier from the row's ranges whose
  `slayer_modifiers.requirement` the player meets; value a multiple of
  5 in range (or the range itself). Roll persists in varbits until
  picked. Pick (slot 0/10/20, `resume_pausebutton`) → `assignChosen`,
  clear roll, close interface, `slayer:task-chosen` (Masters says the
  line). While another master's choice waits, other masters refuse
  (`CHOICE_WAITING`).
- **Masters dialogue**: Assignment is op3 (clickType 3, label must be
  `Assignment` when present). Talk-to `I need another assignment.` plays
  the transcript branch (conditions answered by `answerCondition` —
  20 regex conditions over has-task / master-list / combat-checks /
  Krystilia-first / Mortimer-introduction / modifier-kind / Mortimer
  task-count bands <25 / 25–39 / 40–49 / 50+). Line-fill replaces
  `[amount]`, `[number]`, `[task monster]`, `[task streak amount]`,
  `[X]`. Stage directions: combat-check toggles, `slayer_assignment`
  steps, cancel action, `open_shop` (Slayer Rewards), task-tip text,
  Turael's replace (`Yes, please.` → new task, standard streak reset),
  Mortimer's choice interface + picked-task line + XP-modifier line +
  cancel. Steve's master form uses variant
  `standard-dialogue-slayer-master` (NPC id `slayer_master_steve`,
  6798). Trade (op4) opens the `Slayer Equipment (shop)` shop (forms
  `shops.json` misses, e.g. Nieve 1455). Rewards (op5) opens interface
  426.
- **Combat gate** (`Combat.Slayer.js`): NPC Slayer level > 1 and the
  player's current Slayer level below it → message + `allow = false`
  (once per attempt; resets combat).
- **Checks**: gem Check/Activate + ring Check → task line + streak line
  (`You've completed N tasks in a row and currently have a total of P
  points.`). No task → `You need something new to hunt.`
- **Equipment**: unprotected monster attack → `forceAccurate = true`;
  `forceMaxHit` when the rule sets hit/hitRange/hitHitpointsPercent;
  `bypassProtectionPrayer` when set. Landed unprotected hit = the
  rule's damage (fixed hit, hitRange roll, or % of max HP — Sourhog
  20–30, Fever spider 12.5% of max HP). After the hit resolves: drains
  (halve, or drain to 0, or % of current/max) + `forceChat`. Kurask/
  turoth: only leaf-bladed weapons, broad ammo, Magic Dart hurt them
  (melee/ranged/magic branches); harpie bug swarm needs `Lit bug
  lantern` worn; thralls deal no damage to Kurask/Turoth/Vyrewatch
  Sentinel (`magic:thrall-attack` — no Go producer of that event yet;
  register the handler anyway, §4.3).
- **Cave Horror**: without a witchwood icon every attack is the scream
  (always hits, 1/10 max HP rounded down, only Protect from Melee stops
  it; howl anim 4237, player anim 2835, sound 497, every 4 ticks). With
  the icon: kick (4 ticks) or scream (5 ticks) at random; the scream
  rolls as a regular attack. Regular attacks are magical melee (accuracy
  vs Magic defence, Protect from Melee blocks).
- **Bracelets**: shared player charges (attribute, default 30). Slaughter:
  25% on an eligible task kill prevents the decrement (not TzTok-Jad /
  TzKal-Zuk). Expeditious: 25% credits a second kill. On the last charge
  the bracelet crumbles (or 10% regenerates if the Elite Combat
  Achievement rewards are claimed — `combat-achievements:tier` has no Go
  producer, so it crumbles). Check reports remaining charges; Break (not
  from the inventory interface) destroys it and resets the next
  bracelet to 30.
- **Finishers**: at 0 HP a finisher monster is kept alive
  (`preventDeath`) unless finished by an item, the autokill unlock
  (bit in `unlockBit`, item carried), or a brine sabre (rockslugs,
  weapon 11037). Item-on-NPC at/below threshold finishes it (consumed
  items spent; sprays step to the next charge, then the empty spray
  7431; `wastedEarly` salt/cooler used too early is consumed with no
  effect). Zygomite `lastLegs` message once. Fungicide (7432) on a spray
  refills it to full (7421).
- **Superiors**: on-task kill, Bigger and Badder bought (bit 35) and not
  toggled off → 1/200 spawn of the task monster's superior where it
  died, attacking the player. Superior XP = 10× its hitpoints (on task
  through the task kill, so Mortimer's XP modifier counts it; off task
  paid directly). Uniques: each of the 2 tables rolled once at
  `boost / uniqueChance(npc)` where `uniqueChance = 200 − (level+55)²/125`
  (level = the superior's Slayer level, min 1); a won slot rolls 0–15
  over the table weights (`NOTHING` wins nothing). Mortimer's superior-
  uniques modifier multiplies the chance. `npc-drops:add` adds the won
  uniques to the superior's drops; `slayer:superior-rewards` may add
  extra rolls of the normal monster's table (no producer — 0).
- **Keys**: on `slayer:task-kill` (not off-task kills). Brimstone
  denominator: ≥350 → 50; ≥100 → 120 − ⌊L/5⌋; else 100 + ⌊(100−L)²/5⌋.
  Larran's: >350 → 50; >80 → ⌊(−5/27)·L⌋ + 115; else ⌊(3/10)·(80−L)²⌋
  + 100. Monsters with a Slayer level requirement: ×1.2. Larran's
  inside the Wilderness Slayer Cave (x 3328–3455, y 10048–10175): ×1.15.
  A superior on such a task always drops the key (Larran's only inside
  the cave). Placed with the kill's loot at the death location.
- **Dev commands**: see §1.1 Dev row. `::slayertask` defaults to Duradel
  unless the player's last master is known (`slayer_master` varbit).

### 1.6 Hook registrations (all 18 units)

- `onPlayerLogin` (State restore) + `persistAttribute("slayer:varps")`,
  `persistAttribute("slayer:task-xp")`, `persistAttribute
  ("slayer:previous-task", 0)`, `persistAttribute
  ("slayer:offered-tasks", [])`, `persistAttribute
  ("slayer:slaughter-charges", 30)`, `persistAttribute
  ("slayer:expeditious-charges", 30)`.
- `onNpcDeath` (Tasks.npcKilled + Superiors.npcKilled — two handlers,
  registration order is the TS unit order: Tasks before Superiors).
- `onCanAttack` (Combat gate). `onAnyNpcInteraction` (Trade/Rewards) +
  `onNpcInteraction` (Assignment op3) + `onNpcDialogueCondition` +
  `onNpcDialogueVariant` + `npc-dialogue:start/line/action/choice`
  custom events (Masters) + `slayer:assignment`, `slayer:task-tip`,
  `slayer:task-chosen` custom events.
- `onInterfaceActionButton` (Choice content + close_button; Rewards
  confirm/view_tasks/buy_items).
- `onItemActionNamed` (Enchanted gem Check/Activate; 9 Slayer ring
  names Check; Bracelet of slaughter / Expeditious bracelet Check/Break).
- `onItemOnNpc` (Finishers) — **not fired in Go (§2.2.1)**.
- `onItemOnItem` (Finishers fungicide refill — filter by pair, do not
  claim unrelated pairs).
- `onNpcBeforeDeath` (Finishers) — **no Api method in Go (§2.2.2)**.
- `onCombatHitRoll` + `onCombatHitResolved` + incoming-damage modifier
  + `onPlayerDealtDamage` + `onNpcHitModify` (Equipment) — roll/resolved
  exist; the modifier has an engine hook but **no Api method (§2.2.3)**;
  dealt/hit-modify are **NOT STARTED (§2.2.4 — immunity via
  `onCombatHitDamage` instead)**.
- `registerNpcCombatMethodProvider` (CaveHorror, 5 ids — resolve by
  NAME `CAVE_HORROR`…`CAVE_HORROR_5` gamevals at load; verify the names
  resolve, do not hardcode the ids).
- `registerCommand` × 6 (Dev).
- Custom events answered: `slayer:on-task`, `slayer:current-task`,
  `slayer:has-unlock`, `slayer:grant-points`, `slayer:leave-task-area`,
  `slayer:cancel-task`, `slayer:open-rewards`, `slayer:check`,
  `slayer:task-offer` (asks only — Offer answers nothing without a
  producer), `slayer:task-assigned` (Offer clears), `slayer:task-kill`
  (Superiors + Keys listen), `slayer:task-completed`,
  `slayer:target-eligible`, `slayer:task-area-match`,
  `slayer:always-on-task`, `slayer:superior-spawn`,
  `slayer:superior-spawned`, `slayer:superior-killed`,
  `slayer:superior-again`, `slayer:superior-rewards`,
  `slayer:is-superior`, `slayer:helmet`, `slayer:bracelet`,
  `slayer:remote-task`, `slayer:reward-cost`, `slayer:unlocked`,
  `slayer:task-reward`, `npc-drops:tertiary-chance` (Tasks.clueChance),
  `npc-drops:add` (Superiors uniques), `magic:thrall-attack`
  (Equipment). Plus the dialogue custom events above.

## 2. Go seam survey (verified this session)

### 2.1 Exists — reuse as-is

- Cache DB tables: `CacheDefinitions.GetDbTableId/GetDbColumns/
  GetDbTableRows` (`internal/cache/facade.go:602-680`) — probe-verified
  above; a facade test already references `slayer_task`
  (`facade_test.go:287`).
- NPC params: `cache.ParamInt(params, key)` (`internal/cache/
  definitions.go:120`); cache `NpcType.Params` via `GetNpc(id)`
  (`facade.go:383`).
- NPC Slayer level: `definition.NpcDefinition.SlayerLevel()`
  (`internal/definition/npc.go:357`); combat level `CombatLevel()`,
  hitpoints `Hitpoints()` on the same type. The game-layer
  `NPCDefinition` interface (`internal/game/npc.go:232`) exposes
  `CombatLevel()` + `Hitpoints()` but NOT the Slayer level or the name
  — Data's task-level scan and the Combat gate read the Slayer level
  through the `definition` package (Lunar `target.go:397-459`
  precedent: `*definition.NpcDefinition` satisfies the reader
  interface); the NPC display name comes from the cache `NpcType.Name`
  via the defs facade (verify at port time which accessor the
  implementer uses — do not invent one).
- Varp/varbit by name: `GetVarpId` / `GetVarbitId` (`facade.go:744-750`);
  `GetEnumValues` (`facade.go:994`); `GetObjId` (`facade.go:771`);
  `GetComponentId` (`facade.go:894`); `GetNpcId` (`facade.go:766`).
- Varp/varbit send + read: the Fletching/Cooking/Lunar sender/reader
  interface pattern (`fletching/shared.go:1137-1159`,
  `cooking/common.go:139-155`, `lunar/lunar.go:477`): a small
  `SendVarbit(id, value)` / `GetVarbit(id)` / `SendConfig` / `GetVarp`
  interface installed by a package-level setter, implemented by the
  session (`session/runstatus.go:65,80,94`). State follows it exactly.
  `game.SendVarbit(p, id, value)` (`internal/game/combat_prayer.go:328`)
  is the game-layer form.
- `Api.OnCanAttack` (`plugins/combat.go:927`) — `CanAttackEvent
  {Attacker, Target, Method, Allow *bool}` (`combat.go:433`).
- `Api.OnNpcDeath` (`plugins/combat.go:655`) — `NpcDeathEvent {Killer,
  Damagers, NPC, NpcID, Location, Remains}` (`combat.go:206`).
- `Api.OnCombatHitRoll` (`plugins/combat.go:871`) — `CombatHitRollEvent
  {Attacker, Target, CombatType, ForceAccurate, ForceMaxHit,
  BypassProtectionPrayer}` (`combat.go:369`) — Equipment's hitRoll ports
  as-is. `Api.OnCombatHitResolved` (`combat.go:901`) — `{Attacker,
  Target, Hit any}` (`combat.go:401`) — drain + forceChat port as-is
  (`Mobile.ForceChat`, `SkillManager.SetCurrentLevel(skill, level,
  refresh)` at `skills.go:1027`).
- `Api.OnCombatHitDamage` (`plugins/combat.go`) — `{Attacker, Target,
  CombatType, Hit any, Damage any, Accurate bool}` — handlers may change
  Damage; this is the immunity-zeroing site (§2.2.4).
- `Api.OnNpcInteraction` / `OnAnyNpcInteraction`
  (`plugins/npcinteraction.go:294,358`) — `NpcInteractionEvent
  {Player, NPC, NpcID, NpcIndex, ClickType, Location, DefinitionName,
  Action, ...}` (`npcinteraction.go:59`).
- `Api.OnNpcDialogueCondition` / `OnNpcDialogueVariant`
  (`plugins/dialogue.go:261,245`) + the transcript engine's
  `npc-dialogue:start/line/action/choice` custom events
  (`plugins/dialogue.go:69-77`, `internal/game/transcript.go`) —
  `StartNamedRequest.Select func([]definition.DialogueStep)
  []definition.DialogueStep` (`transcript.go:1160`) is the Masters
  `select` shape. `DialogueChainBuilder` / `NpcDialogue` /
  `EndDialogue` / `OptionDialogue` are exposed through the dialogue
  adapter (`plugins/dialogue.go:92`).
- `Api.OnInterfaceActionButton` (`plugins/interfaces.go`) —
  `InterfaceActionButtonHandler func(*InterfaceActionClickEvent) bool`
  (`interfaces.go:133`); `Player.GetInterfaceId()` exists
  (`internal/game/interface_state.go:64`) for the `whileOpen` guard.
  Session senders: `SendInterface`, `SendInterfaceFlagsRange`,
  `SendClientScript`, `SendInterfaceRemoval`, `SendSubInterface`,
  `CloseSubInterface` (`internal/session/*_sender.go`).
- `Api.OnItemActionNamed` (`plugins/...`) — name-based item actions
  (Prayer precedent); `Api.OnItemOnItem(handler, *ItemUseFilter)`
  (`plugins/itemonitem.go:81`); `Api.OnItemOnObjectNamed` /
  `OnObjectInteractionNamed` (not needed by Slayer — listed for the
  record).
- `Api.OnPlayerLogin` + `Api.PersistAttribute` (Prayer precedent).
- `Api.OnCustomEvent` + `Api.EmitCustomEvent` (`plugins/hooks.go:1080`,
  `plugins/api.go:249`) — all `slayer:*` events ride this.
- `Api.RegisterNpcCombatMethodProvider(npcIDs, ctor, singleton...)`
  (`plugins/combat.go:1427`); the Go `CombatMethod` interface
  (`internal/game/combat_method.go:15`) covers Cave Horror:
  `AttackSpeed(attacker)`, `AccuracyDefenceType(combatType)
  *CombatType`, `Hits`, `Start`, `PlaysBlockAnimation`, with
  `BaseCombatMethod` to embed. The guaranteed-damage PendingHit shape
  (TS `{damage, rollAccuracy: false}`) is a port-time verification —
  read `internal/game/combat_hitqueue.go` before writing the method.
- `Api.RegisterCommand(command, handler, minimumRights, description)`
  — Phase 38 `::item` precedent; DEVELOPER rank constant as TS uses
  it (`Dev.Slayer.js`).
- `Api.SendMultiChatboxPrompt(player, title, pairs ...any)`
  (`plugins/dialogue.go:425`) — Offer's menu. Entered-amount listener
  EXISTS (`internal/listeners/prompts.go`) — Offer's amount prompt and
  Rewards' Yes/No popup have a return path; `Player.
  SetEnteredAmountAction` (`internal/game/enteredaction.go:73`).
  (The `shop_manager.go:327` comment claiming otherwise is stale.)
- `skillcape:has-perk` producer EXISTS (`internal/game/
  equipment_effects.go:230-239`, `SkillcapeHasPerkEventName`) —
  Tasks' cape checks work. Graceful precedent
  (`gracefuloutfit.go:126`).
- `npc-drops:add` IS emitted by the drops system
  (`internal/content/npcdrops/npcdrops.go:359`) — Superiors' uniques
  join drops as-is. The drops system strips Brimstone/Larran's keys
  from tables at load (PORT_STATUS gap 33(i)) — Keys closes that gap.
- `game.Wilderness.IsInLocation(location)` (`internal/game/
  wilderness.go:162`) — Krystilia's rule; install via a `SetWilderness`
  seam mirroring `fishing.SetWilderness` (`cmd/server/
  fishingwiring.go:68`) / `npcdrops.SetWildernessChecker`
  (`npcdropswiring.go:267`).
- `game.Hooks.DropGroundItem func(item Item, loc Location, owner
  *Player)` (`internal/game/combat_hooks.go:314`) — Keys places keys
  through this seam directly (the `npc-drops:place` custom event has
  no Go listener; do not emit into the void).
- `World.QueueAddNPC(n)` (`internal/game/world.go:514`) +
  `game.NewNPC(id, loc)` (`internal/game/npc.go:287`) + `Mobile.
  GetCombat().Attack(target)` (`internal/game/combat.go:378`,
  `npc.go:550`) — the runtime-NPC-spawn building blocks for the
  Worker E `spawnNpc` seam (§2.2.5). `NPC.SetOwner` / `Owner()`
  (`npc.go:461-464`) for the superior's owner.
- `SkillManager.CombatLevel()` (`skills.go:743`), `MaxLevel` /
  `CurrentLevel` (`skills.go:916,899`), `AddExperiences(skill, xp)`
  (`skills.go:455`) — the XP parameter is WHOLE XP (Phase 53 §1.3
  correction): Slayer XP = monster hitpoints, passed whole; superior
  XP = hitpoints × 10, passed whole. Fractional boosts (Mortimer XP
  modifier, Morytania diary 1.025–1.1) truncate to whole XP in Go
  (Prayer `bury.go:137` precedent — TS stores tenths, Go truncates);
  record the truncation in the file header + gap 37, do not round.
- Members world: `MembersWorld` bool on config + the per-package
  `SetMembersWorld(bool)` pattern (Prayer `prayer.go:201-205`;
  Firemaking `firemaking.go:375`); installed in `pluginwiring.go`
  before hub Load. Slayer is `Members: true`.
- `Wilderness.isInLocation` for the `slayer:task-kill` Konar/Krystilia
  checks is the same seam as above.
- Fletching already emits `slayer:has-unlock`
  (`fletching/shared.go:742-746`, fail-closed today) — Slayer's
  answerer closes that loop.

### 2.2 Missing — Worker E builds these (§5)

1. **`onItemOnNpc` family (new hub family, 67/108).** Decode exists
   (`DecodeItemOnNpc`, `protocol/decode_listeners.go:619`); the
   listener drops it (`internal/listeners/listeners.go:948-956`,
   "unfired onItemOnNpc/onNpcRoute families — NOT STARTED"). TS
   contract (`UseItemPacketListener.itemOnNpc`): verify the inventory
   contains the item, walk-to-entity, emit on arrival. Worker E adds:
   `Api.OnItemOnNpc`, the hub emit, the listener route, and the
   `cmd/server` adapter — mirroring Phase 53's `onItemOnGroundItem`
   (§2.2.1 of PHASE53_PLAN.md). Finishers is the only consumer.
2. **`onNpcBeforeDeath` Api method (no new family — the engine hook
   exists).** `game.Hooks.OnNpcBeforeDeath` + `CombatBeforeDeathEvent
   {PreventDeath}` exist (`internal/game/combat_hooks.go:58-64,180-182`,
   fired at `combat_death.go:176-188`) but no `Api` method exposes
   them (hooks.go:190 lists it NOT STARTED). Worker E adds
   `Api.OnNpcBeforeDeath` + the `cmd/server` wiring, mirroring
   `OnCanAttack`. Finishers is the only consumer.
3. **Incoming-damage-modifier Api method (no new family — the engine
   hook exists).** `game.Hooks.ModifyIncomingDamage func(target
   *Mobile, hit *HitDamage, damage int) *int` exists
   (`combat_hooks.go:292-296`, applied at `combat_factory.go:281`)
   but no `Api` method exposes it. Worker E adds
   `Api.RegisterIncomingDamageModifier` (or the nearest name the
   wiring supports) + `cmd/server` wiring. Equipment is the only
   consumer. Note the signature difference: TS's modifier receives
   `(victim, hitDamage, context)` and calls `hitDamage.setDamage`;
   Go's returns `*int` — Worker E documents the mapping; Worker C
   uses it as specified.
4. **Kurask/turoth immunity WITHOUT new families.** `onNpcHitModify`
   / `onPlayerDealtDamage` are NOT STARTED (hooks.go:191-198) and are
   NOT ported in this phase. Immunity zeroing goes through the ported
   `onCombatHitDamage` hook (handlers may change `Damage`). Worker E
   verifies at build time that the hook fires on both the queued-hit
   path and the landing path for hits that skip the queue; if the
   landing path skips it, Worker E reports it and Worker C records
   the landing-path re-check as a gap-37 residual — it does not
   silently narrow Equipment.
5. **`spawnNpc` seam (no plugin seam exists — hooks.go:346).**
   Worker E adds `Api.SpawnNpc(id int, loc game.Location, owner
   *game.Player) *game.NPC` (or the nearest shape the world wiring
   supports), built on `game.NewNPC` + `World.QueueAddNPC`, plus the
   attack hookup the superior needs (`GetCombat().Attack`). Superiors
   + Dev `::superior` are the consumers. The spawned superior must
   appear to other players / sync like a normal NPC — if
   `QueueAddNPC` alone does not achieve that, Worker E says so.
6. **Drops-side emits for the Slayer listeners.** No Go emit sites or
   listeners exist for `npc-drops:tertiary-chance`, `drops:chance`,
   `npc-drops:place`, `npc-drops:extra-rolls` (verified this session).
   Worker E adds: (a) a `npc-drops:tertiary-chance` emit in the drops
   roller where tertiary chances are decided, so Tasks.clueChance can
   push its clue-scroll rule; (b) a `drops:chance` emit at the point
   Superiors asks for chance rules (or confirms the roller's existing
   chance-rule path serves it); (c) an `npc-drops:extra-rolls`
   listener in npcdrops that rolls extra rolls of a named NPC's table
   into the drops (Superiors' `rewards.extraRolls` path). If any
   cannot be built as specified, Worker E reports the nearest working
   shape — it does not silently narrow the content. (Keys does NOT
   need (a)–(c): it places keys via `game.Hooks.DropGroundItem`
   directly, §2.1.)

## 3. Scope boundary

**IN:** `Slayer.plugin.js` + all 18 units in §1.1 in full — State, Data,
Tasks, Choice, Offer (query + menu + amount prompt; the offer itself
never fires without a producer, §4.3), Masters (Assignment, Talk-to,
transcript conditions/actions/line-fill, Turael replacement, Mortimer
choice flow, Trade + Rewards options), Combat gate, Checks, Rewards
interface (unlock/extend/cancel/block/unblock/buy/view-tasks; store/
unstore answer "Task storage isn't available yet." as TS does),
Equipment (protection/drain/forceChat + immunity via §2.2.4 + thrall
handler), CaveHorror, both bracelets, Finishers, Superiors (+ uniques),
Keys, MorytaniaDiary (geometry + tier lookup; boost 1 until diaries
exist), Dev commands. The `slayer:on-task` / `slayer:current-task` /
`slayer:has-unlock` answerers (Agility + Fletching consumers).

**OUT (follow-ups, do not silently include):**

- **Grotesque Guardians** — boss content (`plugins/bosses/`). Only the
  roof-bounds coordinates are transcribed for MorytaniaDiary (§1.1).
- **Slayer Tower area** (`plugins/areas/SlayerTower.plugin.js`) — only
  the basement bounds are read for MorytaniaDiary. The area plugin
  itself is separate work.
- **Diaries** (`diary:is-complete` producer), **quests**
  (`quest:is-started` / `quest:is-complete` producers), **Combat
  Achievements** (`combat-achievements:tier` producer), **Leagues**
  relics (`slayer:task-offer`, `slayer:always-on-task`,
  `slayer:remote-task`, `slayer:helmet`, `slayer:bracelet`,
  `slayer:task-reward`, `slayer:reward-cost`, `slayer:superior-spawn`,
  `slayer:superior-again`, `slayer:superior-rewards`,
  `slayer:target-eligible`, `slayer:task-area-match` producers) —
  the Slayer side of every one of these is ported (queries emitted,
  defaults applied); the other side does not exist in Go yet.
- **BarbarianPyres / Wintertodt / other skills / Bank PIN / Woodcutting
  Guild / Arceuus / bundle / tsps-main / fork / gateway** — as ever.
- No quests (Doric's Quest stays deferred).

## 4. Port design

### 4.1 Package

`internal/content/slayer/` — `slayer.go` (Load, plugin entry, seams),
`data.go` (cache-table load + transcribed JSON tables + `taskLevel`
scan), `state.go` (varp/varbit snapshot + login restore),
`tasks.go` (assign/count/complete/cancel + kill counting + answerers),
`masters.go` (Assignment/Talk-to/conditions/actions/line-fill),
`choice.go` (Mortimer), `offer.go`, `rewards.go` (interface 426),
`combat.go` (Slayer-level gate), `checks.go`, `equipment.go`,
`cavehorror.go`, `bracelets.go`, `finishers.go`, `superiors.go`,
`keys.go`, `diary.go`, `dev.go`, `slayer_test.go` (+ per-file tests
where useful). Mirrors the Prayer/Firemaking package shape: a `shared`
struct holding resolved ids/tables, package-level `Set*` seam
installers, `Load(api *plugins.Api)` returning nothing (errors are
logged, never fatal — Prayer precedent). `Members: true`.

### 4.2 Id resolution + the JSON transcription

- Load time, via cache gamevals — never hardcoded: all varp/varbit ids
  (§1.3), component ids, enum ids, `konar_key` / `slayer_wilderness_key`
  / bracelet / ring / icon obj ids, `slayer_master_steve` NPC id,
  CaveHorror NPC ids by gameval name (`CAVE_HORROR`…`CAVE_HORROR_5`).
  `LoadFromCache(defs *cache.CacheDefinitions)` builds the Data tables
  from the six cache tables (§1.2) — the `installSlayerTables` wiring
  mirrors `installFiremakingTables` (`cmd/server/firemakingwiring.go`)
  and runs before hub Load.
- The five JSON files (§1.4) are transcribed into Go source tables by
  a **generator script** (checked into the repo under the slayer
  package as `gen_tables.go` — `//go:generate` — or run once and
  deleted with its output verified; the coordinator decides and records
  it): the script reads the upstream JSON and emits Go literals, and a
  unit test round-trips the result (decode the Go tables, compare
  against the JSON field by field). Hand-typing 54 area boxes, 38
  superior pairs and 40 task-quest rows invites typos; the generator +
  round-trip test is the verification. The plan cites the source file
  for every table (`slayer-masters.json`, `slayer-areas.json`,
  `slayer-finishers.json`, `slayer-gear.json`, `slayer-superiors.json`).
  Grotesque Guardians roof bounds + SlayerTower basement bounds are
  transcribed the same way, with file:line citations in the table
  comments.
- `taskLevel` scan: at load, scan all NPCs via `defs.GetNpc(id)` +
  `cache.ParamInt(params, 50)` (2,238 NPCs carry it) + the named-task
  sets; the mode level per task, lower on tie. Bosses (param 1361 ≥ 0)
  excluded. This runs once at boot, not per assignment.

### 4.3 Events with no Go producers — emit with defaults, do not invent

- `slayer:task-offer` — no producer; `offerFor` returns null; masters
  assign as usual. (Offer.Slayer.js ported in full regardless.)
- `slayer:always-on-task` / `slayer:target-eligible` /
  `slayer:task-area-match` — no producers; defaults false / eligible /
  area-match-as-computed. `slayer:on-task` answers from the current
  task only.
- `slayer:remote-task` — no producer; the gem/ring check sends the task
  + streak lines only, no menu.
- `slayer:helmet` / `slayer:bracelet` / `slayer:task-reward` /
  `slayer:reward-cost` / `slayer:superior-spawn` /
  `slayer:superior-again` / `slayer:superior-rewards` — no producers;
  defaults: no helmet given, bracelet chance 0.25 + charges consumed,
  reward freeTasks 4 + multiplier 1, costs stand, superior chance 1/200
  when unlocked, no re-spawn, no extra rolls.
- `quest:is-started` / `quest:is-complete` — no producers; `meetsQuests`
  passes when every answer is null (TS behaviour — a quest no plugin
  answers for doesn't block the task).
- `diary:is-complete` — no producer; MorytaniaDiary boost is 1.
- `combat-achievements:tier` — no producer; bracelets crumble on the
  last charge (no 10% regen).
- `magic:thrall-attack` — no producer yet (no thrall system in Go);
  register the Equipment handler anyway.
- `slayer:task-kill` listeners (Superiors, Keys) run on the custom
  event Tasks emits before the count falls; `npc-drops:add` (Superiors
  uniques) is emitted by the drops system on death — Worker C verifies
  the ordering against `npcKilled` at port time (the superior spawn
  must precede the drops roll it feeds, as in TS).
- `persistence:save` (`slayer-points`) — emit on points writes as TS
  does; no Go consumer exists yet (same as Prayer).
- `slayer:leave-task-area` — answered (clears the task when the named
  monster is the current task); no Go emitter exists yet.
- `equipment:effects` — Slayer answers nothing; the emit site exists
  (Graceful).

### 4.4 State

Per-player Slayer state is the varp/varbit snapshot (`slayer:varps`
attribute) + the task attributes (`slayer:task-xp`,
`slayer:previous-task`, `slayer:offered-tasks`,
`slayer:slaughter-charges`, `slayer:expeditious-charges`). No other
per-player server state except the superior bookkeeping TS keeps in
`WeakMap`/`WeakSet` (`killModifiers`, `onTaskKills`, `spawnedFrom`) —
port as maps keyed by the NPC pointer with the same lifetime (cleared
on NPC removal; verify the Go NPC lifecycle gives a removal hook, or
key by NPC id + death tick and document the approximation). Choice
roll state lives in varbits (no server state). Offer state lives in
the `slayer:offered-tasks` attribute.

### 4.5 Wiring (`cmd/server`)

`installSlayerTables()` (same shape as `installFiremakingTables`):
`SetMembersWorld`, `SetTables` (cache tables + transcribed JSON),
the varp/varbit sender+reader seam (Fletching pattern), the Wilderness
checker seam, the `DropGroundItem` seam (already global —
`game.Hooks`), the spawn seam from Worker E (§2.2.5), the shop-manager
access for Masters' Trade (mirror how `shopkeepers` receives its
manager — read `cmd/server/shopwiring.go` + `server.go:310,914-919`
before wiring; if the manager is not reachable from a content package,
Worker E adds the accessor), and the plugin registration in the load
order next to Firemaking. `Members: true`.

## 5. Worker split

- **Worker E (engine)** — §2.2 items 1–6. Unit tests for each seam
  (the item-on-NPC route, the before-death gate, the incoming-damage
  modifier, the spawn seam, the drops-side emits/listener). No content
  logic. Lands first; Worker C builds on its interfaces. If a seam
  cannot be built as specified, Worker E reports the nearest working
  shape — it does not silently narrow the content.
- **Worker C (content)** — §4 package + tables + handlers + unit tests.
  Reads every file in §1.1 in full (esp. `Tasks.Slayer.js`,
  `Masters.Slayer.js`, `Rewards.Slayer.js`, `Data.Slayer.js`) and ports
  function by function. Records every deviation in the file header +
  PORT_STATUS gap 37.
- **Coordinator (this session)** — integrates E + C, runs the full
  verification (§6), live-verifies under smoke54, updates PORT_STATUS +
  MEMORY.md (via parent), LOCAL commit only.

## 6. Verification plan

### 6.1 Unit + suite

- `go vet ./...`, `gofmt -l`, `CGO_ENABLED=0 go build ./...`.
- Full suite serialized: `go test ./... -p 1` (known flake
  `TestEngineTicksAtRate`: re-run the package once before reporting).
  Any DATA RACE is a real finding. Race run on the touched packages.
- Unit coverage: the six cache tables (row counts 164/361/33/56/67/6,
  column-name reads); the JSON round-trip test (§4.2); weighted pick
  (weights respected, zero-weight never picked); eligibility (level /
  combat / stats / unlock / block gates); amount rolls (min..max,
  extension ranges, additive extensions); boss amount 3–35; streak
  multipliers (10/50/100/250/1000) + free-tasks-4 rule + no-points
  masters; points cap 131071; key denominators (brimstone/larran
  curves at L=1/80/100/350); superior unique chance
  `200 − (level+55)²/125` + table rolls; finisher thresholds +
  spray stepping (7421→…→7430→7431) + fungicide refill; bracelet
  charge math (30, proc, crumble); Choice modifier stepping (multiples
  of 5); block-slot QP gates (50–300) + diary slot; Rewards slot
  dispatch (67/68/75/69–73/78/74/76–77); the Combat gate (level >
  1); gear rules (9 monsters, drain math, immunity predicates);
  CaveHorror scream damage ⌊maxHP/10⌋; Morytania tower geometry.

### 6.2 Live (smoke54, `/home/hatch/smoke54/`, own root + ports — do NOT touch live36 on 43594)

Copy the smoke53 harness (`/home/hatch/smoke53/`: `main.go`,
`modes.go`, `protocol/`, `run_smoke53.sh`) to smoke54 and adapt.
Harness traps (Phases 51–53): gorilla `readErr` is sticky — a failed
read poisons the connection, reconnect; send `ClientHandshake` after
LOGIN; per-mode `npc-spawns.json` in the temp root; eager NPC spawning
takes ~2 min after boot. Server port: the next free 471xx port (verify
no clash with live36 43594 or other smoke servers at run time).
**`waitChat` matches ANY past chat** — a leg waiting on a repeated
message can pass vacuously; wait for the specific new message
(Phase 53 harness note). `smoke53/modes.go` has corrected
coloured/campfire/infernal legs and a `spotAnimSeen` accessor worth
reusing if relevant.

Legs (each: setup → action → assert on the wire + server state):

1. **Assignment (Turael)** — fresh character talks to Turael
   (Assignment op3): a task is assigned (weighted pick from his list),
   `slayer_count`/`slayer_target`/`slayer_count_original` varps set,
   master line received. Talk-to with a task → `stillHunting` line
   with the remaining count.
2. **Kill counting + XP** — kill the assigned monsters (spawned via the
   per-mode `npc-spawns.json`): count falls by 1 per kill, Slayer XP =
   monster HP per kill, task completes at 0 with the completion message
   + streak 1 + the free-task message (no points for the first 4).
3. **Combat gate** — attack a monster with a Slayer level above the
   player's (e.g. a banshee at Slayer 1): refused with `You need a
   higher Slayer level to know how to wound this monster.`
4. **Gem check** — Enchanted gem Check → task line + streak line;
   with no task → `You need something new to hunt.`
5. **Rewards interface** — master's Rewards option opens 426;
   buy an unlock with granted points (via `::slayerpoints`) and verify
   the unlock bit varp flips; cancel the task for 30 points and verify
   the varps clear; block the task and verify the block varbit holds
   the task id (and the next assignment excludes it).
6. **Mortimer choice** — `::mortimertasks 0` then talk to Mortimer:
   the choice interface (236) opens with 2 tasks; pick one → task set
   with its modifier varbits; `::mortimertasks 50` → 3 choices.
7. **Superior** — `::superior` with a task whose monster has a
   superior spawns it beside the player, attacking; kill it → 10× HP
   Slayer XP.
8. **Keys** — kill on a Konar task (assign via `::slayertask` +
   Konar area, or a live Konar assignment) and observe the Brimstone
   key roll path (unit-forced if the live rate does not hit; record
   honestly which it was).
9. **Bracelets** — wear a bracelet of slaughter on task kills:
   charges fall only on procs (25%), count holds on a proc; Check
   reports the remaining charges.
10. **Finishers** — a gargoyle at ≤9 HP without a rock hammer stays
    alive at 0 HP (`preventDeath`); rock hammer on it finishes it.
11. **Cave Horror** — attack a cave horror without a witchwood icon:
    scream hits land for ⌊maxHP/10⌋ through armour; with the icon the
    attack varies.
12. **Equipment** — attack a banshee without earmuffs: the hit is
    forced accurate/max and drains stats; with earmuffs, normal.
13. **Dev commands** — `::slayertask 20 abyssal demons`,
    `::slayerpoints`, `::clearunlocks`, `::completetask` (points +
    streak + messages).
14. **Regression** — Firemaking still lights, Prayer still buries,
    Woodcutting still chops, drops still roll (no interference from the
    new `onNpcDeath` handlers; the Slayer kill handler claims nothing
    it should not).

Members-only branches (coloured logs analogue: none — Slayer is
wholly members) are live-covered on the members-world harness; if the
harness cannot run a members world overlay, record that as a gap-37
residual rather than claiming live coverage.

## 7. Residuals to record (PORT_STATUS gap 37)

- `slayer:task-offer` / `slayer:always-on-task` / `slayer:remote-task` /
  `slayer:helmet` / `slayer:bracelet` / `slayer:task-reward` /
  `slayer:reward-cost` / `slayer:superior-spawn` /
  `slayer:superior-again` / `slayer:superior-rewards` /
  `slayer:target-eligible` / `slayer:task-area-match` have no Go
  producers; defaults apply (§4.3).
- `quest:is-started` / `quest:is-complete` / `diary:is-complete` /
  `combat-achievements:tier` have no Go producers; quest-gated tasks
  pass, MorytaniaDiary boost is 1, bracelets always crumble (§4.3).
- `persistence:save` (`slayer-points`) has no Go consumer.
- `slayer:leave-task-area` has no Go emitter.
- `magic:thrall-attack` has no Go producer (no thrall system).
- Fractional Slayer XP truncates in Go (TS stores tenths) — same class
  as Prayer/Firemaking (§2.1).
- Grotesque Guardians + Slayer Tower area plugin remain NOT STARTED
  (only coordinate bounds transcribed).
- Whatever the live legs cannot observe (list honestly; no silent
  shrinkage). In particular: the 1/200 superior spawn and the key
  denominators are unit-forced unless observed live; the Boss-task
  assignment path needs a player with the boss-task levels; Konar area
  matching needs a Konar task in its area.

## 8. Commit

LOCAL commit only: `Phase 54: Slayer (<tests> tests)`. Do NOT push,
do NOT upload to Drive — the parent verifies, pushes, and archives.

## 9. Coordinator addendum — the Mobile.AsNPC seam (post-verification)

Worker C could not wire the Combat gate or the Equipment combat
hooks because it believed no Mobile→NPC resolution existed from
content. Coordinator verification proved that wrong in one narrow
place: the only missing piece was an exported accessor.

- **Seam: `Mobile.AsNPC() *NPC`** (`internal/game/combatant.go`,
  mirroring `AsPlayer` exactly — same bound-identity mechanism
  via `combatantFor(m).NPC()`, nil-safe; TS `Mobile.ts:992
  getAsNpc`). Typed `NPC.AsNPC()` / `Player.AsNPC()` already
  existed (shadowing); only the Mobile form was missing.
  Unit-tested in `combatant_identity_test.go` (NPC returns the
  NPC, player/nil/unbound return nil).
- **Combat gate rewired** (`internal/content/slayer/combat.go`):
  from the click-only `OnNpcAttackOption` handler to
  `Api.OnCanAttack`, exactly as TS (`Combat.Slayer.js`).
  Click-path trace verified: NPC-option click →
  `deps.CombatAttack` (`listeners/npc.go:612`) → `combatAttack`
  (`cmd/server/combatwiring.go:162`) → `Combat.Attack`
  (`game/combat.go:378`) → `PreMovementProcess` / `PostMovementProcess`
  (`:512`, `:674`) → `CanAttackPermission` (`:565`, `:692`) →
  `onCanAttack` (duel branch directly, else `CanAttackByPolicy`'s
  global hook, `combat_factory.go:578,676`). Retaliation and
  re-attacks go through the same permission check, so the
  `OnNpcAttackOption` handler is dropped, not kept. No second
  message: `handleAttackDenied` sends nothing for
  `CanAttackCantAttackInArea`, and the denial is not transient.
- **Equipment wired** (`internal/content/slayer/equipment.go`):
  `onCombatHitRoll` (unprotected forceAccurate/forceMaxHit/
  bypassPrayer), `onCombatHitDamage` (kurask/turoth + harpie-bug-
  swarm zeroing via `Damage.SetDamage(0)`, and the unprotected-hit
  value override), `onCombatHitResolved` (drains + forceChat).
  Monster identified via `Attacker.AsNPC()` / `Target.AsNPC()`.
  `slayer:helmet` and `magic:thrall-attack` unchanged.
- **NOT wired — `registerIncomingDamageModifier`**: its event
  cannot identify the monster. The TS context attacker has no Go
  carrier, and `hit.Source()` is nil when every modifier runs —
  Source is set in `ApplyResolvedHitDamage`
  (`combat_factory.go:969`), after the incoming-damage
  application in `ExecuteHit` (`:887`, `:895` precede `:920`),
  and `GetHitDamage`'s own call (`:189`) runs on a fresh,
  unsourced `HitDamage`. The unprotected-hit value therefore
  runs through `onCombatHitDamage` instead. Deviation: the value
  override runs at hit construction, before ExecuteHit's Elysian
  reduction, where TS's modifier runs after it — an Elysian
  spirit shield can still reduce an unprotected hit in Go.
- **Residual (unchanged):** `onCombatHitDamage` fires at
  hit-roll/construction time only; StatusDamage hits never fire
  it, so kurask/turoth immunity does not apply to StatusDamage
  (no production caller today). §2.2 item 4's landing-path
  re-check is answered by this: the hook fires on the
  queued-hit path only.
- **Block varbits (follow-up fix):** `LoadFromCache`
  (`internal/content/slayer/data.go`) never resolved the
  `slayer_blocked_*` varbits — `VarbitIDs` was populated only
  from `requiredVarbits` + `persistedVarbits`, so
  `hasBlockVarbit` was always false, `blockNow` could never
  find an open slot, and `blockedTaskIDs` always returned
  empty (task blocking completely dead). The load now resolves
  them per master Blocks name over slots 1-6 + diary, skipping
  unresolvable names silently (Mortimer legitimately lacks
  3-6 + diary; 58 of 63 resolve in rev 242). No load-order
  issue: masters are built before the resolved-ids section.
  Pinned by `TestCacheBlockVarbits` (turael_1 = 17812,
  mortimer_3 absent) and `TestBlockedTaskIDs` (blocked task
  excluded from assignment).

## 10. Coordinator addendum — live verification (2026-11-29)

All 14 smoke54 legs pass (104 checks, 0 failures): assignment,
killcount, gate, gem, rewards, mortimer, superior, keys,
bracelets, finishers, cavehorror, dev, regression, equipment.
Suite 5,607 tests (4,319 top-level + 1,288 subtests), 39
packages, race clean on the 7 touched packages. Six live-found
bugs fixed in-phase (PORT_STATUS phase-54 paragraph); the
corrections below amend the plan where it was wrong.

- **Slayer levels (§6.2, §4.2): the plan's level source was
  wrong.** It said the levels come from the definition Store.
  The Store reads `npc-combat-defs.json` (963 NPCs, no
  banshee); the levels live in `monsters-complete.json`
  (3,889 entries), which is NOT in the repo and the loader
  only reads when present. No verbatim import was made (it
  needs Tyler's approval — see gap 37(n)); instead the 317
  monsters with `slayer_level` > 1 are transcribed into Go
  source (`internal/content/slayer/levels.go`, SHA-256 of the
  upstream file cited in the header) as the fallback after
  the definition/seam lookup (`npcSlayerLevel`, data.go).
  The banshee is **15, not 5** — the plan's "Slayer 5" (and
  the gate leg's premise) came from the task list and was
  corrected live. The table also fixes the task-level scan
  (`computeTaskLevels`), which reads the same lookup.
- **Dialogue `After` (§4, dialogue-defer gap): the plan's
  "offer opens immediately / via action After" was wrong in
  the second half.** `request.After` on a handled action
  step with End was NEVER run by the engine — TS runs it
  via `queueMicrotask` after the close
  (`Masters.Slayer.js:446`) and Go has no microtask. Five
  Slayer `After` users were dead (Mortimer's choice, the
  post-talk offer, the Rewards open, the cancel-task ask).
  Engine fix: `executeTailStep` (`transcript_steps.go`)
  runs `After` after `close()` on the handled+End path
  (regression test `TestActionStepAfterRunsAfterClose`).
  This closes the dialogue-defer gap for the action-step
  shape; the offer no longer "opens immediately".
- **NPC hitpoints (§2.2, engine): `npcCombatant.Hitpoints()`
  treated 0 as "unset" and fell back to the definition
  maximum.** A finisher monster kept alive at 0 HP read
  back 105, so every later hit "healed" it and the rock
  hammer always saw it as too strong; the queued lethal
  hit was also dropped by `AddPendingHit`'s 0-HP guard.
  Engine fix: `NPC.hitpointsSet` + `NPC.SetHitpoints`
  (`npc.go`, `combatant.go`); `Hitpoints()` returns the
  field when nonzero or set, else the definition fallback
  (regression test
  `TestNPCCombatantHitpointsZeroStaysZero`; the nonzero
  branch preserves direct field assignments in tests,
  e.g. `TestHitSnapshotsMapping`). `lethalHit`
  (`finishers.go`) raises a 0-HP monster to 1 HP first,
  then lands exactly 1 damage through the normal death
  path.
- **Speaker + persistence (content, found live):** the
  assignment dialogue's speaker was NPC id 0 because the
  named requests carried NPCID but not DefinitionID (the
  playback renders the speaker from `event.DefinitionID`);
  both requests now set both. Slayer state did not survive
  a relogin: only one of six attributes was registered and
  the snapshot shapes were unserializable / mis-decoded;
  all six are registered now with `map[string]int`
  snapshots and tolerant restore. Both are in the phase-54
  paragraph; the toggle-varbit snapshot wart (varbit ids
  re-sent via `setVarp`) is gap 37(m), NOT fixed.
- **Harness corrections (smoke54, not server bugs):** the
  Rewards interface never re-opens (TS `whileOpen` is a
  guard); main-modal interfaces open via WIDGET_OPEN_SUB
  (103), so legs check `widgetOpenSubSeen`; the open poll
  must click once and wait (re-clicking every 500 ms
  restarts the walk); the rolled-master varbit is cleared
  by the pick, so it is read before picking; superior/keys
  XP expectations need the seeded level-99 baseline;
  `seedKit` and the direct-seed combat legs now seed
  Slayer 99 (the gate refused every attack without it);
  `killCount`'s permanent skip map blocked respawns;
  the regression leg waits for "You get some logs." before
  reading the save; the equipment leg seeds Attack 40 with
  level-40 XP (the drain is 10% of MAX level per TS).

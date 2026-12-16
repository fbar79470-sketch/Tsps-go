# Phase 75 — Achievement Diaries foundation + Lumbridge & Draynor

Tyler 2026-12-16: "keep going to next phase" (Phase 75 hold lifted).
HEAD c70f083, content 59/577, 5,845 tests. VM server down (battery):
no deploy this phase; parent pushes/archives.

## Approved data import

`achievement-diaries.json` verbatim import approved 2026-12-10.
Verified 2026-12-16: 134,247 B, SHA-256
`4ddd4d87013a55f4a6ad471c574ff143f1afacb072a961dd7dcebc8982a93414`
(matches approval). Destination `data/definitions/achievement-diaries.json`
(fletching/cooking precedent), loader validates 12 diaries / 48 tiers /
492 unique task keys.

## Census findings (2026-12-16, two read-only censuses)

Foundation (TS `AchievementDiaries.plugin.js` + `diaries/{Progress,
Journal,Rewards,Lamps,Actions}.AchievementDiaries.js`):

- Storage: persisted attrs `achievement-diaries:tasks`
  `{diaryKey:[taskKey]}`, `achievement-diaries:rewards`
  `{diaryKey:[tier]}`; legacy `diary.<key>.tasks/rewards` migrated +
  cleared on login. Empty diary entry deleted, never `[]`.
- Varbits all in JSON: per diary `startedVarbit`; per tier
  `countVarbit`, `completeVarbit` (`completeValue ?? 1`, Karamja
  e/m/h = 2), `rewardVarbit`. Hardcoded wilderness any-complete mask
  varbit 4470. Login restore sends only non-zero; reset sends zeros.
- `completeTask`: idempotent; chat message same tick; count varbit;
  started varbit on first; tier complete → `persistence:save`
  (diary-tier-completion) + 3-tick delayed announce (complete varbit,
  mask, `diary:tier-complete {player, diary: NAME, tier}`, statement
  dialogue unless claimed/dialogue/prompt), generation-guarded;
  emits `diary:task-completed {player, diary: key, task, tier}`.
  `notifyTaskProgress` → `diary:task-progressed` for valid unfinished.
- Answerers: `diary:task`, `diary:is-complete`, `diary:is-started`,
  `diary:has-task`, `diary:is-reward-claimed`, `diary:all-complete`
  (48 tiers), `diary:tokkul` (Karamja elite doubles). Invalid input
  leaves answer untouched (fail-closed).
- Go payload heterogeneity: `diary:task`/`diary:is-complete` arrive as
  6+ distinct struct types plus `map[string]any`; no struct has a
  `Completed` field. Answerer normalises via reflection + maps
  (quest-runtime dual-shape precedent); do not churn emitters.
- Journal: 259:2 row click (slot = diary index, op 1) → scroll 741
  (config 334, busy varbit 12393, scripts 6844/2524/6845, title/lines,
  tracked mount 161:16, close 741:205, busy cleared on
  interface:closed). Lines per TS Journal rules verbatim.
- Rewards: Talk-to on 12 reward NPC names; claimable = lowest
  complete-unclaimed tier with all lower tiers complete; claim
  conversation from JSON steps (player/npc/reward exec); skill
  requirement (Ardougne elite Smithing 91) + free-slot pre-checks;
  grant re-validates; reclaim via `npc-dialogue:action`
  /gives you (another|some more)/ → highest claimed `rewardItems[0]`
  if owned nowhere. Lumbridge: Mikasi, Explorer's ring 13125-28.
- Lamps: Antique lamp Rub → `xpreward:open`; needs XpReward plugin
  (interface 240, varps 261/262, enums 680/681/81) — unported in Go,
  fold in as `internal/content/xpreward`.
- SideJournalDefaults (252 + Layout/Summary): mounts 712/399/259 into
  629:43, varbit 8168, 259:2 row flags every mount, tab icons,
  summary rows, play-time attrs. Without it neither quest nor diary
  tab opens in real play (bootstrap only mounts 712). Port it
  (own package `sidejournaldefaults`); quest rows themselves are
  native CS2 + quest-runtime flags on `quest:list-refresh`.
- `::diary <name> [tier|all] [complete|reset]` admin command.

Lumbridge & Draynor (41 tasks; TS `LumbridgeDraynorDiary` 295 lines +
Actions/Hans/agility/runecrafting/quest/canoe/tears producers):

- Wire-only (25): both laps, Sedridor, rich chest (already emit
  `diary:task`), cave bug, zombie, pickpocket man/woman + Martin,
  oak chop+burn, anchovies, salmon, bread, iron ore, River Lum
  grapple, Lumbridge teleport, coif, willow, impling, jutting wall,
  Barrows gloves purchase (chest access in Go unverified — live-check
  before claiming), belladonna, mining helmet, Emir's Arena Smite
  recharge, amulet-of-power sequence, magic logs MTA.
- Emit tweaks (5 tasks, 3 files): export runecrafting success event
  (water/cosmic-56/water-140), export smithing success event (adamant
  platebody), add `Master` to slayer task-assigned (Chaeldar).
- New handlers in scope: Bones to Peaches fold-in (spell 15877/6884,
  Magic 60, 35.5 XP, 2 nature + 4 water + 4 earth; convert all held
  fruit bones → peaches 6883; emit `magic:spell-effect-succeeded`;
  MTA unlock gate has no Go producer — cast ungated, deviation named,
  attribute check honoured if set by future MTA port), Hans age
  dialogue (play-time from SideJournalDefaults), H.A.M. trapdoor
  climb-down arrival, emote dispatch + quest-cape emote resolve
  (ClientEmote 254 currently unhandled).
- Fail-closed / not completable this phase (named honestly):
  fairy-ring DIS (rings unported), lava runes (TS check itself dead:
  object 4091 vs altar 34764 + surface bounds vs interior — copy TS
  checks verbatim for parity), Dorgesh-Kaan train and pylon grapple
  (no credit path in TS either), Ava upgraded device (Animal
  Magnetism unported), Waka canoe (canoes unported), Tears of Guthix
  (minigame unported).
- Completable after this phase: 34/41 (25 wire + 5 tweak + Bones +
  Hans + H.A.M. + emote), assuming Barrows-gloves chest access works;
  33/41 if it does not. The earlier "40/41" estimate did not survive
  the census — TS itself cannot credit train/pylon/lava.

## Plan

1. Import JSON + `internal/content/achievementdiaries` foundation:
   data/loader, progress store + varbits + login restore/migration,
   answerers, `::diary`.
2. Journal 741 + Rewards claim/reclaim + Lamps.
3. `internal/content/xpreward` (XpReward plugin).
4. `internal/content/sidejournaldefaults` (mounts, flags, play-time).
5. Lumbridge task wiring (Actions subset + LumbridgeDraynorDiary) +
   3 emit tweaks.
6. Bones to Peaches handler; Hans; H.A.M. climb-down; emote dispatch.
7. Tests per family; full serialized suite; race affected packages;
   live leg via AgentMcp (AGENT_MCP=1, scratch ports) or unit tests —
   state which. PORT_STATUS: diaries 1/12 partial (Lumbridge wiring,
   34/41 completable), content row recount (AchievementDiaries +
   SideJournalDefaults + XpReward entries as applicable).

Deviations to name in close-out: Bones to Peaches ungated (no MTA),
lava parity-dead, SideJournal `side-journal:resolve-content`
substitution behaviour, any dialogue-runner differences in claim flow.

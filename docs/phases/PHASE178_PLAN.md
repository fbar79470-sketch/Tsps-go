# Phase 178 — AI bot goals + progressive leveling/planning

Tyler: "Do it" (AI bot with goals and progressive leveling/planning).

## Census (HEAD 801cc8d)

- PlayerBots slices 1–5 exist: AI chat bots (persona/notes roster
  persisted to `data/saves/ai-bots.json`), scripted activities
  (woodcutting/mining/fishing, 12 activities with level gates),
  combat training, PvP, trade/gifts, admin commands. Disabled by
  default; provider env-only, fail-closed.
- Gaps this phase closes: bot levels are rolled fake on assignment
  (`assignWork`/`assignTrain` SetLevel) and lost on restart; no
  goals, no planner, no progression. Named gap in package doc:
  "bot player-save persistence".
- Quest state is queryable via `quest:is-complete` /
  `quest:is-started` custom events (`game.QuestStateRequest`).

## Deliverables

1. **Persistent bot progress** in the roster file: per-skill XP,
   goal, current routine, target skill/level, plan count. Restored
   on spawn (XP → level via ExpArray), snapshotted periodically
   and on every plan. Inventory/bank/quest progress still not
   persisted (named gap).
2. **State reader**: snapshot of levels/XP/total/combat + curated
   quest started/complete probe for planner + admin display.
3. **Routine library**: derived from the activity registry
   (per-skill gathering routines with level gates) + combat
   training routine. No PvP/wilderness routines.
4. **Planner loop**: every `planMinutes` (min 5) or on target
   reached, pick next routine — LLM picks from the eligible list
   when a provider is configured (validated, rate-capped by the
   existing limiter), scripted fallback (lowest trainable skill,
   balanced leveling) otherwise or on any model failure.
   Goal bots train at their real level (no fake level rolls).
5. **Safety caps**: goals off by default (`PlayerBots:ai`
   `"goals":{"enabled":true}`), `maxBots` cap, `maxLevel` target
   cap, plan interval floor, existing LLM call caps apply.
6. `::aibots` shows goal/routine/total level for goal bots.

## Not in scope / gaps

- Quest *doing* (no quest solver); quest state is read-only input.
- Full player-save persistence (inventory/bank/equipment).
- Java gateway in u-root image: needs JRE + gateway jar baked in
  (~100–200 MB), not quick; deferred, Go gateway remains in image.

# Phase 129 — PlayerBots slice 5: runtime depth + OpenAI-compatible provider

Tyler ordered bots + a free provider (2026-12-20). HEAD
c41003c (content 212/577, quests 70/193, 6,650 tests).
VM down: no deploy; parent pushes/archives. Bots complete
after this slice.

## Census (upstream runtime/ + stress)

- RegisterBotCommands 424: `::bot` (developer; recruit/
  activity/auto spawn at caller), `::botme` (admin; drive
  own character), `::bh` (admin; set behaviour/manual),
  `::botname` (developer; display-name rename),
  `::botinfo` (developer; live brain state),
  `::bothotspots` (admin; hotspot/loadout/profile counts).
- DeathLoot 208: Wilderness bot deaths suppress default
  drops unless a real player killer (both in Wilderness,
  not the recruit owner) is eligible, in which case
  drop-eligible items fall for the killer; blood money by
  PvP profile (novice 75 / standard 150 / veteran 300 /
  elite 500) paid once per death — upstream only when the
  PvP-mode preset is on.
- DiagnosticsSnapshot 438 + StatusReporter 156 +
  TickMetrics 208: per-bot snapshot (mode, frames, walk,
  queue, target, stuck diagnosis), periodic tick-duration
  percentiles.
- StressTestBots 188 + Movement 41: env
  STRESS_TEST_BOT_COUNT, GE bounds 3152-3176/3476-3500,
  batch spawn, wander + chat (14-40 ticks) + emote
  (20-60 ticks, anims 855-866 set), no PvP/economy.
- Registry 1,271 spawn pacing/budget: batched spawns.
  No upstream distance LOD; Go adds one (below) as the
  budget throttle for phone-hosted servers.

## This slice

1. **OpenAI-compatible provider** (`openai` entry, also
   default-listed third): POST {base}/chat/completions,
   function tools, tool_calls parsing (arguments string or
   object). Env only: BOT_LLM_BASE_URL / BOT_LLM_MODEL /
   BOT_LLM_API_KEY (key optional for keyless local
   endpoints; base+model required, fail-closed). Entry
   model/baseUrl in pluginConfig override env model/base.
   Free tiers: Groq
   (https://api.groq.com/openai/v1), Gemini
   (https://generativelanguage.googleapis.com/v1beta/openai),
   OpenRouter (https://openrouter.ai/api/v1). Same caps,
   timeout, tool validation as Anthropic/Ollama. No keys
   in repo/config.
2. **Commands**: ::bot, ::bh, ::botname, ::botinfo,
   ::bothotspots, ::botme (wander drive), ::botstatus
   (diagnostics summary: counts by kind, providers, tick
   metrics). Rights mirror upstream.
3. **Death loot**: OnPlayerDeathItemDrop — Wilderness bot
   victim: suppress default drop unless eligible real
   killer + DropEligible (then default floor drop stands,
   killer-owned by the death pipeline); blood money by
   profile once per death, only when env
   BOT_DEATH_BLOOD_MONEY=1 (upstream PvP-preset gate; no
   Go PvP-mode flag exists). Plan cleared on
   OnPlayerDefeated.
4. **LOD/budget**: brain tick steps at most 64 bots/tick
   round-robin; bots with no real player within 64 tiles
   step every 4th tick (staggered). Pending model results
   and PvP death-respawn still apply promptly (stepBot
   cheap paths run before LOD gate via pending check).
   Tick duration ring (last 240) for avg/p95/max.
5. **WorldAdmin Bots tab** (Tyler addition): GET
   /api/bots + POST /api/bots/action (token + origin
   checks like other routes), tick-marshaled seams;
   bot list/status, spawn/despawn/behaviour, AI
   enable/count live reconcile, provider status +
   cap usage, tick metrics, stress counts.
6. **Stress bots**: STRESS_TEST_BOT_COUNT env (cap 2000),
   staggered 10/tick at GE bounds, wander/chat/emote,
   excluded from AI/scripted/PvP systems.

## Gaps named

- botme drives wander only (no activity attach for real
  players); recruit clan-chat join not ported (follow
  only); diagnostics stuck-diagnosis reduced to
  mode/walk/queue/target/idle lines; stress loadout
  dressing omitted (plain bots, load generation only);
  blood money behind env opt-in (above).

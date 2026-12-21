# Phase 125 — PlayerBots + AI layer, slice 1

Tyler ordered "Add player ai bots" (2026-12-20). HEAD b1fa331
(content 211/577, quests 70/193, 6,622 tests, areas 53/53).
VM down: no deploy; parent pushes/archives.

## Census (upstream ~/tsps-bfd81e3/server/plugins/bots/)

111 files, 24,509 lines total (scripted + AI + data):

- `PlayerBots.plugin.js` 335 — config declarations
  (`PlayerBots:ai`, `:sites`, `:activeRegionBotsByRegion`),
  BOT_CONFIG (botCount 0 scripted; PvP pool from bot-sites),
  duel auto-accept for scripted bots, spell-rune bypass.
- `brain/` — Brain 597, ActivityRegistry 481, actions
  (Bank 361, Fish 315, Cook 208, TrainCombat 547, Wander 229,
  FollowOwner 261, InteractObject 487, PvpCombat, …),
  DoorOpening 409, ShortcutCrossing 223, SiteSpawner 268.
- `behaviours/` — BehaviorTask 1,279, State 447, Navigation
  591, PvP nodes/policies (~4,500), spawn factory/layout.
- `runtime/` — Registry 1,271, RegisterBotEvents 452,
  RegisterBotCommands 424, Diagnostics 438, PluginBoot 303,
  DeathLoot 208, TickMetrics 208.
- `brain/pvp/PvpController` 1,409; `lib/TraversalAssist` 784.
- `ai/` (~3,300) — Config, Mind 402, RegisterAiBots 329,
  Chat, Trade 252, Persona, Prompt, Tools, Observer,
  Presence, Roster, Names, Activities, Providers +
  Anthropic/Ollama providers. Docs: server/docs/ai-bots.md.
- `data/` — ai-places.json (10 places), ai-bot-names.json,
  object-index.json. (bot-activities/sites/gear data live in
  definitions per server AGENTS rule 15.)

AI defaults (ai/Config.PlayerBots.js, transcribed): enabled
false, count 3, places lumbridge/draynor_village/varrock,
names realistic, disclose false, providers anthropic
claude-haiku-4-5 then ollama llama3.1, chat radius 15 /
replyChance 0.35 / question 0.6 / joinIn 0.1 / conversation
60s / cooldown 6s / botReply 0.15 / maxBotChain 2, limits
4 calls/bot/min + 30/min total + 45s timeout, checkIn
8–15 min, watchTiles 64, logoutWhenEmpty 0, pacing ranges,
gifts 10,000/trade + 25,000/player/day. Keys from env only
(ANTHROPIC_API_KEY, OLLAMA_URL), never world config.

## Slice plan (multi-phase)

1. **Slice 1 (this phase): runtime + AI skeleton.** Plugin
   value + `PlayerBots:ai` config declaration/read (defaults
   above), sessionless IsBot spawn seam (PestControl
   precedent: cmd/server factory, QueueAddPlayer), staggered
   spawn (1 per ~1.5s ≈ 3 ticks), brain tick task (wander
   within place radius via MovementQueue.RequestWalk, idle
   pauses), overhead chat via ForceChat, public-chat hearing
   (OnSocialPacket, radius/cooldown/reply-chance, named-bot
   priority), AI provider interface with Anthropic + Ollama
   HTTP clients (env keys only, fail-closed: no provider ⇒
   bots wander, never call), call caps (per-bot + global,
   rolling minute), watchTiles 64 gate for self-initiated
   calls, tools `say` + `hang_around` validated before apply,
   results applied on tick (never block game loop),
   `::aibots` owner command. Content 211 → 212/577.
2. Slice 2: scripted activities — ActivityRegistry +
   bot-activities data transcription, skilling actions
   (woodcut/mine/fish/cook/bank), navigation/door/shortcut
   crossing, site spawner for scripted population.
3. Slice 3: AI depth — persona/notes persistence
   (ai-bots.json analogue), follow_player, trade/gift rules,
   private messages, check-ins, logoutWhenEmpty, disclose.
4. Slice 4: combat training + PvP (loadouts, policies,
   controller, chatter, wilderness hotspots/regional pool).
5. Slice 5: runtime depth — commands/diagnostics/status
   interaction, death loot, LOD/budget, stress bots.

## Slice 1 design notes

- Bots are sessionless `IsBot` players (no save persistence
  yet — slice 3; names deterministic per index so saves can
  attach later). Ordinary rights, no crown.
- Enabled only via pluginConfig `PlayerBots:ai`
  `{"enabled":true}` in world.local.json; default off, so
  boot behaviour is unchanged without opt-in.
- No API keys in code/repo/config: ANTHROPIC_API_KEY /
  OLLAMA_URL from process env only. Provider errors are
  swallowed (bot keeps wandering), rate-limited logging.
- Chat sent to a bot goes to the configured provider
  (upstream privacy note applies).

## Gaps named in slice 1

No activities/skilling/combat/PvP, no persistence/notes, no
trade/follow/PM, no scripted site population (botCount 0
upstream default anyway), public chat is overhead-only
(ForceChat; no chatbox broadcast seam for sessionless
players yet), names are a small transcribed subset.

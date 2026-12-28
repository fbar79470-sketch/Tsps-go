# Phase 88 — UI interfaces census + plan

HEAD 9228389. Tyler: port all UI interfaces. Upstream read-only
`~/tsps-bfd81e3/server/plugins/interface/*.plugin.js` (57 files,
10,690 lines) + achievements CollectionLog/CombatAchievements/
AdventurePaths. Status verified by Go code (registered plugin
names / engine systems), not name grep alone. No deploy, no push
from implementers; `GATEWAY_SURVEY.md`/`caches/` never commit.

Already ported (6): Settings, EquipmentStats, SideJournalDefaults,
CustomCharacterSummary (off by default), Emotes, XpReward.
Engine-partial: Trading (trade engine in internal/game/trading.go,
plugin leg missing), Friends/Ignore (relations/social packets in
engine, FriendsChatManager unported), GrandExchange (GE prices in
definition/shop code, exchange unported).

## Census

| Plugin | Lines | Interface ids / components | Handlers | Seams / notes | Status | Batch |
|---|---:|---|---|---|---|---|
| DuelStaking | 10 | — | — | depends DuelArena (unported); dependsOn "DuelArena" | SKIPPED (named) | — |
| VoiceChat | 10 | — | — | enabled:false + Signalling.VoiceChat.js 87; client mic support | SKIPPED (named, disabled upstream) | — |
| IgnoreList | 12 | — | — | — | batch 1 | 1 |
| CustomCharacterSummary | 17 | — | — | sidejournaldefaults/summary.go, enabled:false; dependsOn "SideJournalDefaults" | ported | — |
| Trading | 19 | 334,335,336 | CustomEvent [interface:closed] | engine trading.go exists; plugin close-on-interface-closed missing | batch 1 | 1 |
| BankPin | 21 | — | — | +bankpin/ 552 | batch 2 | 2 (seam/support) |
| WasdCamera | 28 | — | PlayerLogin | — | batch 1 | 1 |
| AlchemyWarningThreshold | 30 | 66 | CustomEvent [settings:setting-clicked] | — | batch 1 | 1 |
| BossKillCount | 32 | — | ServerStartup | exported sender; boss consumers unwired | batch 1 | 1 |
| CloseButtons | 33 | gauntlet_recipes:close indexed_book:close_button trailblazer_areas:close_button warguild_defence:close | InterfaceActionButton | — | batch 1 | 1 |
| LoginTips | 33 | — | CustomEvent [welcome-screen:greeted] | — | batch 1 | 1 |
| HitpointsXpRate | 35 | — | CustomEvent,PlayerLogin [skills:experience-gained] | sendContentData seam missing | batch 2 | 2 (seam/support) |
| WorldMapPlayers | 38 | — | PlayerProcess | sendContentData + world player list seam missing | batch 2 | 2 (seam/support) |
| StaffCrowns | 45 | — | CustomEvent,PlayerLogin [account:refresh-chat-icons] | — | batch 1 | 1 |
| PoisonTimer | 49 | — | PlayerLogin,PlayerLogout,PlayerProcess | — | batch 1 | 1 |
| FreezeTimer | 53 | — | CombatHitResolved,PlayerLogin,PlayerLogout,PlayerProcess | — | batch 1 | 1 |
| MaxHitThreshold | 53 | 280 | CustomEvent,PlayerLogin,persistAttribute [settings:setting-clicked] | — | batch 1 | 1 |
| AntiDragDelay | 54 | 236 | CustomEvent [settings:setting-clicked] | — | batch 1 | 1 |
| VengeanceTimer | 54 | — | PlayerLogin,PlayerLogout,PlayerProcess | — | batch 1 | 1 |
| LootTracker | 59 | — | CustomEvent,persistAttribute [loot-tracker:add,loot-tracker:add-npc] | — | batch 1 | 1 |
| Grouping | 63 | — | CustomEvent,InterfaceActionButton,ObjectInteraction,PlayerLogin,PlayerLogout,ServerStartup,persistAttribute,registerCommand,registerCustomInterface [friends-chat:joined,grouping:activity,grouping:get,grouping:invite…] | +grouping/ 1560; registerCustomInterface seam missing | batch 2 | 2 (seam/support) |
| CameraShake | 69 | — | CustomEvent [settings:setting-clicked] | exported send/allowed; direct session shake callers bypass | batch 1 | 1 |
| WorldMapPosition | 70 | — | PlayerProcess | boat after-tick seam missing | batch 2 | 2 (seam/support) |
| AcceptAid | 76 | —settings_side:acceptaid | CustomEvent,InterfaceActionButton,PlayerLogin,persistAttribute [ironman:mode-changed,settings:setting-clicked] | — | batch 1 | 1 |
| RunAutoEnable | 91 | 389 | CustomEvent,PlayerLogin,PlayerProcess,persistAttribute [settings:setting-clicked] | — | batch 1 | 1 |
| TabFilters | 91 | — | CustomEvent,InterfaceActionButton,PlayerLogin,persistAttribute [tutorial:completed,tutorial:started] | — | batch 1 | 1 |
| Commands | 92 | 30004 | CustomEvent,registerCommand,registerCustomInterface [commands:open] | registerCustomInterface seam missing (HTTP content API) | batch 2 | 2 (seam/support) |
| Notifications | 99 | — | CustomEvent [notification:show] | — | batch 1 | 1 |
| SetSkillLevel | 99 | — | CustomEvent [skills:stat-clicked] | Presets/PvP mode seam missing (inert without it) | batch 2 | 2 (seam/support) |
| WelcomeScreen | 102 | 378 welcome_screen:esckey | CustomEvent,InterfaceActionButton,PlayerDisconnect,PlayerLogin,PlayerLogout [player:widget-action] | login greeting/root 378; world name/label/wilderness injected; dependsOn "Wilderness" | batch 1 | 1 |
| BuffBarStart | 107 | — | CustomEvent,PlayerLogin,PlayerLogout,PlayerProcess [abyssal-sire:stunned] | — | batch 1 | 1 |
| SkillGuide | 141 | — | InterfaceActionClick | — | batch 1 | 1 |
| ValueWarnings | 142 | — | CustomEvent [drops:received,item:drop-warning,magic:alchemy-warning,npc-drops:roll…] | — | batch 1 | 1 |
| XpReward | 145 | —xpreward:open | CustomEvent,InterfaceActionClick [interface:closed,xpreward:open] | content/xpreward | ported | — |
| ScreenHighlight | 147 | 664 group:child | CustomEvent,InterfaceActionButton [interface:closed,screen-highlight:close,screen-highlight:show] | — | batch 1 | 1 |
| FriendsList | 150 | 429 | CanAttack,CustomEvent,InterfaceActionClick,PlayerLogin,PlayerLogout,SocialPacket,persistAttribute [display-names:changed,friends-chat:channel,friends-chat:join,friends-chat:leave…] | +FriendsChatManager.js 914 | batch 2 | 2 (seam/support) |
| SideChannels | 160 | 3,30,7,707,76 | CustomEvent,InterfaceActionClick,PlayerLogin,persistAttribute [gameframe:ready,gameframe:tab-mounted,player:bootstrap-complete,side-channels:replace-chat-channel…] | — | batch 3 | 3 |
| ReportAbuse | 175 | 875 | CustomEvent,InterfaceActionButton,PlayerLogin,PlayerOption,SocialPacket [settings:setting-clicked] | — | batch 3 | 3 |
| ItemsKeptOnDeath | 188 | 4,468,584 | InterfaceActionButton | — | batch 3 | 3 |
| CustomShops | 211 | 30009 | CustomEvent,InterfaceActionButton,ServerStartup,persistAttribute,registerCommand,registerCustomInterface [shop:delivery] | registerCustomInterface seam | batch 4 | 4 |
| DestroyItem | 223 | 584 | CustomEvent,InterfaceActionButton,ItemDropPolicy [destroy-item:confirm] | — | batch 3 | 3 |
| MaxHitsInterface | 227 | 30008 | PlayerProcess,registerCommand,registerCustomInterface | registerCustomInterface seam | batch 4 | 4 |
| MinigameTeleports | 250 | 32,76,848,951 | CustomEvent,InterfaceActionClick,PlayerLogin,persistAttribute [interface:closed,keldagrim:entered-city,tithe-farm:entered] | — | batch 3 | 3 |
| SideJournalDefaults | 252 | 161,259,3970,399,43,629,712 | CustomEvent,InterfaceActionButton,PlayerLogin,PlayerLogout,persistAttribute [account:play-time,gameframe:ready,gameframe:tab-mounted,player:bootstrap-complete…] | content/sidejournaldefaults (+Summary) | ported | — |
| EquipmentStats | 257 | 84 | CustomEvent,InterfaceActionButton,PlayerLogin,PlayerProcess | content/equipmentstats | ported | — |
| ActivityAdviser | 258 | — | CustomEvent,InterfaceActionClick,PlayerLogin,persistAttribute [interface:opened] | — | batch 3 | 3 |
| TeleportInterface | 277 | — | CustomEvent,InterfaceActionButton,persistAttribute,registerCommand,registerCustomInterface [teleports:open] | +teleportinterface/ 251; registerCustomInterface seam | batch 3 | 3 |
| BossHud | 307 | 303 | CustomEvent [boss-hud:extra,boss-hud:fade,boss-hud:hide,boss-hud:reset…] | — | batch 4 | 4 |
| Emotes | 311 | 216 | CustomEvent,InterfaceActionButton,PlayerLogin,persistAttribute [emotes:unlock,gameframe:tab-mounted] | achievementdiaries/emotes.go | ported | — |
| BuffTimers | 323 | 15347,15348,4007,96 | PlayerLogin,PlayerLogout,PlayerProcess | — | batch 4 | 4 |
| BankSpace | 344 | 12,947 | CustomEvent,InterfaceActionClick,NpcDialogueCondition,PlayerLogin,persistAttribute [bank:capacity,bank:full,bank:opened,interface:closed…] | — | batch 4 | 4 |
| PriceChecker | 351 | 238,464,90 | CustomEvent,InterfaceActionButton [interface:closed] | — | batch 4 | 4 |
| Teleports | 417 | —count_draynor:pending_instance | Button,InterfaceActionButton | — | batch 3 | 3 |
| SkillLevelUp | 444 | 233 | CanUseItem,CustomEvent,InterfaceActionButton,PlayerDeath,PlayerDisconnect,PlayerLevelUp,PlayerLogin,PlayerLogout [interface:closed,player:world-input] | — | batch 3 | 3 |
| Omnishop | 513 | —omnishop:currency omnishop:describe omnishop:open omnishop:purchase | CustomEvent,InterfaceActionButton [omnishop:open] | — | batch 4 | 4 |
| Settings | 1332 | 1077,116,121,122,134,137,161,288,743 herblore:unlocked orbs:xp_drops orbs_osm:xp_drops varbit:13113 | CustomEvent,InterfaceActionButton,InterfaceActionClick,PlayerLogin,persistAttribute,registerCommand [gameframe:tab-mounted,interface:closed,network:plugin-message,player:varp-transmit…] | content/settings | ported | — |
| GrandExchange | 1501 | 289 | AnyNpcInteraction,CustomEvent,InterfaceActionButton,ItemFirstAction,NpcDialogueCondition,NpcInteraction,ObjectInteraction,PlayerLogin,PlayerLogout,PlayerProcess,persistAttribute,registerCommand,registerContentEndpoint [interface:closed,npc-dialogue:action,npc-dialogue:line] | +grandexchange/ 235 (Prices 69 + Sets 166) + data/grand-exchange.json. **NOT interface-only: a full trading system** — persisted offers (`grand-exchange-offers`), buy/sell limits, history, collection box/reminders, guide/market prices + fill-price/simulated-fill logic, 2% sale tax capped 5,000,000 with exemptions, 8 members / 3 F2P slots, clerk dialogue, collect interface, content endpoint, commands, process/login/logout hooks. Go has guide-price code only (internal/game/examine_price.go); no offer/trading engine. Queued as its own phase AFTER Phase 89 SkillCapes (Tyler 2026-12-17); do NOT expand Phase 88 into the GE engine. | missing (full system) | 5 / post-89 |
| CollectionLog (achievements) | 168+587 support | collection log/overview groups (cache) | npc-drops:roll, collection-log:* | cache DB data, Notifications, npc-drops | missing | 6 |
| CombatAchievements (achievements) | 156+1542 support+tasks | five CA interfaces (cache) | combat-achievements:* | cache tasks, boss content events, Notifications | missing | 6 |
| AdventurePaths (achievements) | 16+1234 support | journal/interface (cache) | Progress/Interface/Items/Dialogue/Journal attach | Adventurer Jon dialogue, items, journal | missing | 6 |

Support dirs not owned by one interface plugin: clans/ 4,018 and
partychest/ 374 (no interface/*.plugin.js requires them; other
plugin families), data/*.json (settings/emotes/teleports/etc.),
widgetGroup.js 134 (custom-interface builder), ValueWarning.js
(shared by AlchemyWarningThreshold/ValueWarnings — batch 1),
SettingVarpTransmit.js 28, FriendsChatManager.js 914.

## Batch 1 (this batch) — small/simple, existing seams

24 plugins, 1,619 upstream lines: IgnoreList (no-op register,
TS-faithful), Trading, WasdCamera, AlchemyWarningThreshold,
BossKillCount, CloseButtons, LoginTips, StaffCrowns, PoisonTimer,
FreezeTimer, MaxHitThreshold, AntiDragDelay, VengeanceTimer,
LootTracker, CameraShake, AcceptAid, RunAutoEnable, TabFilters,
Notifications, WelcomeScreen, BuffBarStart, SkillGuide,
ValueWarnings, ScreenHighlight. One package
`internal/content/interfaces`, one file per plugin (+ shared
sender/prompt/value helpers, login-tips data transcribed),
registered in cmd/server/pluginwiring.go; world/wilderness
injection for WelcomeScreen in cmd/server. SkillGuide journal
leg uses new exported quests.HasQuestJournal/OpenQuestJournal.
Tests per plugin in the package. Build/vet/gofmt + package
tests per batch; ONE full suite at phase close by coordinator.

Named gaps kept honest: BossKillCount/CameraShake exported
senders have no Go boss/shake consumers yet (direct session
SendCameraShake callers bypass CameraShake.allowed);
VengeanceTimer reads the Lunar cooldown attribute
(`lunar:vengeance-ready-at`) + Combat.HasVengeance.

## Batches 2+3 (landed)

Batch 2: BankPin (+552 support), Commands, Grouping (+1,560),
FriendsList (+FriendsChatManager 914), SetSkillLevel,
WorldMapPosition, HitpointsXpRate, WorldMapPlayers.
DuelStaking SKIPPED (DuelArena unported), VoiceChat SKIPPED
(disabled upstream) — both named, neither stubbed.
Batch 3: SideChannels, ReportAbuse, ItemsKeptOnDeath,
DestroyItem, MinigameTeleports, ActivityAdviser,
TeleportInterface (+251), Teleports, SkillLevelUp.
Seams built: content-data + player-option packets, session
content/tab/prompt sends, /api content API
(registerCustomInterface/registerContentEndpoint/world-info),
onCanBank gate, player options 4-8 listener leg, home-teleport
cast, quest-table adviser columns. Upstream data files embedded
verbatim in internal/content/interfaces/data/ (bank-pin,
grouping-channels, destroy-notes, minigame-teleports, teleports,
level-up-messages, level-up-pictures).
Named gaps: SetSkillLevel inert without Presets/PvP mode;
ItemsKeptOnDeath grave/fee/never-kept events have no Go
answerers yet (fail-closed defaults); Teleports PvP hotspots
read PlayerBots' registry upstream — only varrock_ditch is
enabled in bot-sites.json, the other three options close the
dialogue as a missing hotspot does; BankPin guard sources other
than bank-open (deposit-box/seed-vault/GE/etc.) have no Go
emitters yet; FriendsList recruitBot helper not ported
(PlayerBots unported).

## Batch 4 (landed)

BossHud 307, BuffTimers 323, BankSpace 344, PriceChecker 351,
CustomShops 211, MaxHitsInterface 227, Omnishop 513 (2,276
upstream lines). Seams built: interface colour + inventory
snapshot sends, combat hit-rolled/damage-applied custom events,
bank capacity/full enforcement (BankSpace capacity now answers
bank:capacity, so the 1,410 default only stands with no
answerer), named combat-spell registry listing, shared
omnishop:* payload types (Farming/Sailing alias them), custom
shop list/opener injection (cmd/server re-reads
custom-shops.json). No verbatim data embedded: bank-space.json
and the God Wars altar cooldown transcribed.
Named gaps: no Go boss emits boss-hud:* yet (standard overlay
leg live); shipped data/definitions/custom-shops.json is empty
(upstream 32,891 bytes not imported), so ::shops reports none
until shops are added; Farming rewards still open their menu
shop instead of omnishop:open; Omnishop button/varp ids resolve
by gameval name at register/open (fail-closed with no cache
definitions); MaxHits special rows read a nil-method special
as matching every style (the game.specialMethodMatches rule);
BossHud delayed hide/idle fade count PlayerProcess ticks
instead of TaskManager tasks (±1 tick).

## Remainder

- Batch 5: GrandExchange 1,501+235 = 1,736 lines + data —
  FULL trading system, not interface-only (see census row).
  Queued after Phase 89 SkillCapes (Tyler 2026-12-17).
- Batch 6: CollectionLog 168+587, CombatAchievements
  156+1,542, AdventurePaths 16+1,234 (achievements;
  ~4,700 lines with support). Named remainder, not trivial.
- Skipped, named: DuelStaking (DuelArena unported),
  VoiceChat (disabled upstream).

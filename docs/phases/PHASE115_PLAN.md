# Phase 115 — Duel Arena (PvP Arena)

Tyler queued last. HEAD 8a6954c, content 173/577,
quests 70/193, 6,500 tests. One package
`internal/content/duelarena`, TWO plugin values
(DuelArena + DuelStaking, dependsOn DuelArena):
173 -> 175/577. Data transcribed to Go literals from
minigames/data/pvp-arena.json (13,523 bytes,
SHA-256 4aa67bf30bf49dab1936ee256af31538f554fb45a018c4ab7c6d0055312dc8f6);
no verbatim JSON import.

## Census (upstream vs Go)

Upstream 3,785 lines: minigames/DuelArena.plugin.js
(871, Legacy Duel + menu/icon + gates), duelarena/
Battle (449), Common (168), Group (188), Hospital
(87), Loadouts (649), Matchmaking (635), Rank (144),
Scoreboard (62), Stash (250), UnrankedDuel (256);
interface/DuelStaking.plugin.js (10, enableStaking).
modes/ironman/Duelling.Ironman.js (16) is Ironman's,
not counted: the duelarena:can-stake emit is ported,
its answerer arrives with Ironman (fail-closed:
no answerer = staking allowed, as upstream without
the Ironman plugin).

Go already has: Dueling state/rules + combat/movement/
prayer gates (internal/game/duelling.go), duel zone
boundaries (config ZoneBoundaries "duel"), templated
instance areas, configured interfaces duel-offer 755 /
duel-confirm 756 (interface-layouts.json), widget-group
builder precedent (interfaces), clan settings/channel
encoders (protocol/social.go), shop currency registry,
spell rune sources, prayer unlock bypass/sync emits,
player:option-route, interface:closed,
player:widget-action (drag), notification:show,
side-channels:replace-grouping, death-bones,
item:fill-charges (toxic blowpipe), dragonfire
protection state, entered amount/syntax prompts.

Landing:
1. Legacy Duel: Challenge menu in duel zone (options
   1 Challenge/Attack, 4 Load-outs, 6 Forfeit), duel
   icon varbits 14017/14022 + script 386, request/
   reciprocal session, options screen (cache 755, or
   staking custom group 30011 over it when DuelStaking
   loaded), rules mask varp 286, presets (store/recall/
   last/bulk 94/96), confirm 756 (scripts 6177/6190/
   6193, show-inventories), accept varbits 14027/
   14030, equipment removal, fun weapons, countdown
   3..FIGHT!! in arena boundary, stakes settle to
   inventory/ground, scoreboard record emit, gates
   (teleport/trade/bank/shop/eat/drink/equip/unequip/
   attack/death-drop), phoenix-necklace:eligible and
   pvp:count-stats emits (no Go answerer yet:
   fail-closed as upstream without those plugins).
2. Staking (DuelStaking): custom interface 30011
   (stake panels, equipment widgets, rule rows),
   stake add/remove 1/5/10/All/X, tradeable-or-coins
   rule, snapshot invalidation, can-stake emit,
   winnings capacity checks, settle-winnings /
   validate-winnings emits.
3. Unranked: invite (chat 101/102/103, 100 ticks),
   duel screen 757 two steps (build pair-shared,
   load-outs, copy opponent), Battle in templated
   copy of arena chunks 417-422 x 578-582 (countdown
   10/2 ticks, 2000-tick limit, HUD 761, trapdoor
   forfeit prompts, portal exit, death stand tile,
   participation/wins counters, win jingle 98).
4. Loadouts: 3 builds (levels/defaults transcribed),
   supplies chest 758 editor (click/drag/seek/
   spellbook menu, varbits pvpa_loadout_*), sharing
   screen 421 + copy popup 289, equip with build-level
   equipment-requirement check, item:fill-charges.
5. Stash: character put aside (containers+meta,
   combat skills, spellbook, spec/run, autocast,
   character attributes, timers incl. dragonfire/
   poison clock/vengeance, affliction) and restored;
   persistence:snapshot emit answered if the persist
   layer fires it (see gaps).
6. Ranked: side panel 762 via grouping 76:2, Find/
   Sign up, Group clan snapshots (1v1Duels, setting
   33=1006), pairing by closest rank every 5 ticks,
   invitation (15 rank upfront, reminders/popup,
   566-tick lapse), staging copy (chunks 419-422 x
   408-410), swap to loss stake (Elo K50), ready via
   chest top, 299-tick timer, weekly build rotation,
   rank/points/streak settlement, abandon/withdraw/
   lapse/shutdown refunds, Rank board dialogue,
   PvP Arena Points shop currency + surge-sack x50
   delivery.
7. Hospital nurses heal (20% + 2), scoreboard 767
   legacy wins/losses.

Gaps (named, fail-closed): persistence:snapshot has
no Go producer yet (persist/apply.go gap) — stash
snapshot handler registered, mid-fight save still
writes arena state until the producer lands;
clans:release-guest unheard (guest clan tab not
released on group view); PlayerBots accept/request
emits fire unheard (bots unported); Combat
Achievements / Collection Log untouched (separate
entries); pet follower: arena allowSummonPet has no
Go area seam (pets unported); equipment preset
widgets transcribed from PresetsWidget.PvpMode
(PvP mode itself unported); members-world check for
ranked via plugin config fallback if no world seam
reaches content; ground stake drop via ground-item
manager seam if available, else inventory-or-message.

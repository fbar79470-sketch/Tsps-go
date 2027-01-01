# Phase 188 — Small playable batch 4 + gap fixes (2027-01-01)

HEAD 536180b (Phase 187, content 382/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. Worktree
~/workspace/tsps-go-phase188, branch phase188-smallbatch4.
Upstream reference ~/workspace/tsps-main (685 `*.plugin.js`
entries), read-only; nothing copied verbatim — ids/data
transcribed, logic reimplemented. gopls ~/go/bin/gopls
per file (multi-file check can OOM, docs/SEAMS.md).

## Census (remaining)

Method as Phase 185: upstream entry filenames vs the
members-world loaded list in
cmd/server/pluginwiring_test.go (382 loaded). 321 upstream
entries are not loaded by filename; ~10 are renames
already counted (WorldMapPlayers, HitpointsXpRate,
PoisonTimer, FreezeTimer, VengeanceTimer,
StandardBindings, StandardCurses, AncientPyramidMummies,
BuffBarStart, MonsterInspect), so ~311 are truly absent.
True size measured by following local `require()`s from
each entry. This phase takes genuinely small
self-contained entries whose Go seams already exist or
whose missing seam is one of this phase's gap fixes:

- `persistence:save` is emitted by many entries with no
  answerer (SaveEvents); `player:dying` is emitted by the
  death path with thieving answering `retribution:trigger`
  but no Retribution/PvpStatistics consumer;
  `npc-dialogue:action`/condition/variant are live
  (Wyson, Pennant); item/object/npc named hooks
  (PegasianBoots, AvernicTreads, OrnateMaulHandle,
  WeaponPoison, GiantsoulAmulet, CrystalHalberd,
  Arclight, MithrilSeeds, HoopSnake, BerryBushes,
  RejuvenationPool, DairyCow, TableItems, NoteExchange);
  ground-item pickup (WineOfZamorak); commands
  (AggressionToggle, ExactMoveCommand,
  HeadbarColourCommands).

## Batch (24 entries)

Extends internal/content/smallbatch (batch188*.go).
Members flags as upstream: 11 members, 13 free.
Plugin-list tests: members +24, F2P +13 (the third list
is a members-off variant, +13). Content 382 -> 406/685
if all land.

| Entry | Seam |
|---|---|
| AggressionToggle | ::aggro + new onNpcAggressionTolerance family (gap 1) |
| SaveEvents | persistence:save/quest:completed/shop:purchase/item:discarded/npc-drops:roll -> Hooks.RequestSave |
| Retribution | player:dying + retribution:trigger ask |
| PvpStatistics | player:dying + pvp:stats/count-stats |
| ExactMoveCommand | ::exactmove developer command |
| HeadbarColourCommands | ::headbar / ::ifcolour developer commands |
| TableItems | onItemOnObject fallback, drop policy, ground register |
| Wyson | dialogue variant/condition/action |
| WineOfZamorak | onGroundItemPickup + diary:is-complete |
| DairyCow | object Milk/Steal-cowbell, bottomless-milk asks |
| BerryBushes | object Pick-from stages + regrow task |
| NoteExchange | onItemOnNpc banknote merchants |
| RejuvenationPool | object Drink tiers, rejuvenation-pool:restored emit |
| PegasianBoots | item-on-item crystal infusion |
| AvernicTreads | item-on-item pairs + Dismantle |
| MithrilSeeds | item Plant + object Pick dialogue |
| HoopSnake | npc Stun/Pick-up, item Roll/Release |
| WeaponPoison | item-on-item coating/cleaning (family table transcribed) |
| OrnateMaulHandle | item-on-item attach + Revert |
| GiantsoulAmulet | Charge/Check/Rub + adminpanel destinations |
| CrystalHalberd | charges, shard charging, combat:melee-charge ask |
| Arclight | altar creation, shard charges, infusion |
| Pennant | dialogue condition/action seed trade |
| SoulreaperAxe | component Inspect + assembly (special is elsewhere) |

(Frostweaver is not taken: its instant-melee seam does
not exist in Go yet.)

## Gap fixes (named in file headers / SEAMS.md)

1. `onNpcAggressionTolerance` has no hub surface
   (game/player.go aggressionEnv leaves the emit nil):
   add the plugin family + `Hooks.OnNpcAggressionTolerance`
   seam + cmd/server wiring, so AggressionToggle (and the
   area override chain) goes live.
2. `OnCanAttack` has no message field (docs/SEAMS.md
   known limits): add `CanAttackEvent.Message` +
   decision emit + denial-message store taken once by
   the combat denial path; SkullPrevention and
   BountyHunterWeapons set the field instead of sending
   only on method-carrying checks.
3. No world-players broadcast seam (docs/SEAMS.md):
   `Hub.SetWorldPlayersSource` / `Api.WorldPlayers`,
   wired from the world player list; AttackDummies'
   defend animation goes to viewers within 15 tiles.

## Named gaps expected

SaveEvents' valuable-drop check reads GE value through
item definitions where available and otherwise only the
collection-log answer; WineOfZamorak's telegrab/note
events (`magic:telekinetic-grab-cast`,
`ground-items:reward`) have no Go emitter, so those two
paths are handlers awaiting emitters (hand-take is
live); DairyCow's bottomless bucket asks are unanswered
until BottomlessMilkBucket lands (empty-bucket milking
and cowbell stealing are live); Retribution's
area-policy check reuses CanAttackByPolicy without the
upstream packet-sender mute (the Go policy sends no
message itself; denial messages now ride the store and
are only taken by the chosen-attack path);
ExactMove/Headbar need NPC exact-move/headbar/colour
packet seams — checked per file, named where absent.
None live/phone-verified (server down).

## Verify

build/vet/gofmt, CGO-free build, gopls per touched file,
race on smallbatch + affected packages, ONE full suite
via scripts/test-cache.sh --full counted from the log.
Commit locally only; never GATEWAY_SURVEY.md /
PHASE139_PLAN.md / caches (main tree, untouched).

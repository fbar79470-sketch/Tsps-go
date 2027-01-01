# Phase 187 — Small playable batch 3 + gap fixes (2027-01-01)

HEAD 654eb24 (Phase 186, content 358/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. Worktree
~/workspace/tsps-go-phase187, branch phase187-smallbatch3.
Upstream reference ~/workspace/tsps-main (685 `*.plugin.js`
entries), read-only; nothing copied verbatim — ids/data
transcribed, logic reimplemented. gopls ~/go/bin/gopls
per file (multi-file check can OOM, docs/SEAMS.md).

## Census (remaining)

Method as Phase 185: upstream entry filenames vs the
members-world loaded list in
cmd/server/pluginwiring_test.go (358 loaded, 341 matching
an upstream filename, 17 Go splits/renames). 344 upstream
entries are not loaded; ~8 of those are renames already
counted (WorldMapPlayers, HitpointsXpRate, PoisonTimer,
FreezeTimer, VengeanceTimer, StandardBindings,
StandardCurses, AncientPyramidMummies, BuffBarStart —
loaded under spaced/split names), so ~336 are truly
absent: items 105, minigames 49, npcs 45, bosses 44,
world 33, combat 18, objects 11, interface 10,
commands 7, persistence 5, modes 5, areas 3, tools 2,
quests 2, and single accounts/achievements/bots/events/
skills entries. True size measured by following local
`require()`s from each entry (most small entries wrap
large unit trees). This phase takes the genuinely small
self-contained entries whose Go seams already exist and
whose producers/answerers are already live:

- magic:rune-saving is emitted by every cast path with no
  subscriber (SpellRuneSaving); elemental-spells:weakness
  is asked by TwinflameStaff (DevilsElement, league-gated);
  onCombatHitDamage/onCombatHitPrepare fire in the hit
  pipeline (Killerwatt, CanifisCitizens);
  onShouldKeepItemOnDeath/onPlayerDeathItemDrop with
  ExtraDrops (NeverKeptOnDeath, QuestRewardDeathCoins,
  Emblems); npc-dialogue:action + onNpcDialogueCondition
  are live (Bartenders, Tyss); mining:mine-npc-rock is
  answered and mining:npc-rock-mined emitted (RuniteGolem);
  adminpanel:teleport-destinations is asked
  (EternalTeleportCrystal, Chronicle); equipment:changed,
  onCanEquip, onPlayerLogin (CapeOfSkulls, Tyss);
  object/item named hooks (Chests, EmptyContainers,
  SwampBubbles, Signposts, Caique, VolcanicForge,
  CrystalRecolour, AvernicDefender).
- Monster Inspect needs the onSpellOnNpc hub family,
  which does not exist yet (cmd/server/spellwiring.go
  leaves EmitSpellOnNpc unset; lunar header gap (c)).
  Adding that family + wiring is part of this phase, so
  the entry lands playable and scripted casts gain their
  hook claim path.

## Batch (24 entries, ~1,900 upstream lines incl. data)

Extends internal/content/smallbatch (batch187*.go).
Members flags as upstream: 16 members, 8 free.
Plugin-list tests: members +16, F2P +8 (the third list
is a members-off variant, +8). Content 358 -> 382/685
if all land. "Monster Inspect" registers under its
upstream plugin name (with the space), so the filename
census keeps counting MonsterInspect as missing, like
PoisonTimer/"Poison Timer".

| Entry | Up | Seam |
|---|---|---|
| SpellRuneSaving | 49 | magic:rune-saving answerer |
| DevilsElement | 69 | elemental-spells:weakness + league:profile ask |
| Killerwatt | 64 | onCombatHitDamage re-roll |
| CanifisCitizens | 44 | onCombatHitPrepare transform |
| CapeOfSkulls | 88 | onCanEquip warn + equipment:changed/login skull |
| HarmonisedNightmareStaff | - | attack-speed chain + Dismantle (added: DevilsElement doubly inert) |
| VolcanicForge | 92 | onItemOnObject shard sets |
| CrystalRecolour | 126 | onItemOnItem clan crystals (cache gamevals) |
| Caique | 105 | onNpcInteraction Pet task |
| NeverKeptOnDeath | 82 | should-keep + death-drop + items:never-kept-on-death |
| QuestRewardDeathCoins | 67 | death-drop -> ExtraDrops coins |
| EternalTeleportCrystal | 93 | item Lletya/Prifddinas/Toggle + login varbit |
| AvernicDefender | 86 | item-on-item combine, Dismantle, Inspect |
| SwampBubbles | 102 | object Suck fills bellows (task) |
| Tyss | 99 | Spellbook option, dialogue condition/choice, unlock query |
| RuniteGolem | 81 | onNpcDeath remains rock, mine-npc-rock |
| Chests | 60 | object Open/Shut/Search generic pairs (cache loc names) |
| Monster Inspect | 66 | magic:resolve-spell + new onSpellOnNpc family |
| PlayerOnlineTimer | 126 | login/logout/shutdown/startup fold + seconds queries |
| Bartenders | 109 | dialogue condition + npc-dialogue:action purchases |
| EmptyContainers | 83 | item Empty (cache obj gamevals) |
| Chronicle | 121 | item Teleport/Check + card charging |
| Emblems | 116 | should-keep + death-drop downgrade |
| Signposts | 113+data | object Read compass + route range + interface:closed |

## Gap fixes (named in file headers)

1. Motherlode gem pre-roll (areas/motherlode.go): export
   mining.GemRollRequest alias (the RollIntervalRequest
   precedent) and emit the typed payload, so veins can
   yield uncut gems through Mining's answerer.
2. magic:can-examine-npc / magic:can-resurrect-thrall
   have no emitter (upstreamdelta/batch5_a.go): Lunar
   Monster Examine and Arceuus Resurrect thrall pre-check
   now ask before paying; Monster Inspect asks too
   (upstream). The Prifddinas rabbit refusals go live.
3. combat:magic-defence-roll has no emitter
   (batch5_a.go / combat_formulas.go): SpecialRolls emits
   it for magic-defence rolls through the attacker's (or
   target's) EmitCustomEvent, typed payload in game,
   batch5 handler learns the typed shape. The rabbit's
   Defence-based Magic defence goes live.

## Named gaps expected

DevilsElement is inert until a LeagueMode answers
league:profile (upstream-faithful fail-closed);
PlayerOnlineTimer's fold task needs the task manager +
world player list seam (login/logout/shutdown folds and
the queries work without it); Chests' Clans/RandomEvents
dependsOn names are not Go plugins (load order already
puts quests/giantlairs chest handlers first; generic
pairs only claim cache chestclosed/chestopen locs);
cache-gameval entries (Chests, CrystalRecolour,
EmptyContainers, CanifisCitizens, Caique, Signposts,
Tyss varbit, EternalTeleportCrystal varbit) skip/fall
through without cache definitions, as upstream throws or
no-ops per entry; Monster Inspect's stats string reuses
Lunar MonsterStats (includeMaxHit/attack-style options
upstream passes are not modelled there). None
live/phone-verified (server down).

## Verify

build/vet/gofmt, CGO-free build, gopls per touched file,
race on smallbatch + affected packages, ONE full suite
via scripts/test-cache.sh --full counted from the log.
Commit locally only; never GATEWAY_SURVEY.md /
PHASE139_PLAN.md / caches (main tree, untouched).

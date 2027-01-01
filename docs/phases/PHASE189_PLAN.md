# Phase 189 — Small playable batch 5 + gap fixes (2027-01-01)

HEAD db853e8 (Phase 188, content 406/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. Worktree
~/workspace/tsps-go-phase189, branch phase189-smallbatch5.
Upstream reference ~/workspace/tsps-main (685 `*.plugin.js`
entries), read-only; nothing copied verbatim — ids/data
transcribed, logic reimplemented. gopls ~/go/bin/gopls
per file (multi-file check can OOM, docs/SEAMS.md).

## Census (remaining)

Method as Phase 185: upstream entry filenames vs the
members-world loaded list in
cmd/server/pluginwiring_test.go (406 loaded). 297 upstream
entries are not loaded by filename; ~10 are renames
already counted, and a few more are already live as
engine/builtin code without a plugin registration
(Autosave in savewiring, ArceuusQuestLock/Reanimation
inside Arceuus, MultiCombatApi's builtin endpoint) — not
re-claimed here. True size measured by following local
`require()`s from each entry. This phase takes small
self-contained entries whose Go seams already exist or
whose missing seam is one of this phase's gap fixes:
combat-method resolver (MultiHitWeapons,
AscensionCrossbows), hit/accuracy modifiers (TwistedBow,
Keris), effective-level modifiers (VoidEquipment),
`magic:spell-cost` (BlightedSpellSacks),
`potions:register` (GoadingPotion, SurgePotion),
spell-cast/spell-on-player (LunarCures), dialogue
variant/condition/line/choice/action (LadyOfTheWaves,
SilkMerchant, IbansStaff recharge), object/interface
travel menus (LakeMolchBoaty, MagicMushtrees),
`combat:burn` answerer (Burns — EclipseAtlatl/Drygore
ask it), item charges/meta (Camulet attribute charges,
BottomlessMilkBucket, PendantOfAtes, SlayersStaff,
IbansStaff), herblore clean/unfinished answerers
(Zahur), bank deposit flow (BankDepositBooth),
interface buttons (Apothecary), commands (MaxGear),
`slayer:task-kill` (Brutus).

## Batch (24 entries)

Extends internal/content/smallbatch (batch189*.go).
Members flags as upstream: 19 members, 5 free.
Plugin-list tests: members +24, F2P +5. Content
406 -> 430/685 if all land.

| Entry | Seam |
|---|---|
| MultiHitWeapons | combat-method resolver, twin-hit PendingHit |
| AscensionCrossbows | resolver wrapping ranged method, alternating anim |
| TwistedBow | ranged hit/accuracy modifiers vs combat target |
| Keris | melee hit/accuracy modifiers, OnNpcDeath sun heal |
| VoidEquipment | effective-level + magic-damage-bonus modifiers (new registries) |
| Burns | combat:burn/-remaining/consume/clear answerer |
| SlayersStaff | onSpellDisabled, combat:magic-base-max-hit (gap 3), hit-effects-applied, enchant |
| IbansStaff | onSpellDisabled, magic:cast-committed, Check, Dark Mage dialogue |
| BlightedSpellSacks | magic:spell-cost, bootstrap/process varbit sync |
| GoadingPotion | potions:register, OnPlayerProcess timer/goad |
| SurgePotion | potions:register, process/login/reset events |
| LunarCures | onSpellCast + magic:spell-on-player |
| Camulet | item action Rub/Check, dung recharge, adminpanel destinations |
| BottomlessMilkBucket | Check/Fill/Empty, milk-on-bucket, bottomless-milk:* answerer |
| PendantOfAtes | statue Activate, Rub/worn teleports, tear charges |
| MaxGear | ::maxgear developer command |
| Brutus | slayer:task-kill, item-on-npc, outfit death line, Demonic phase two |
| LakeMolchBoaty | object Board menu + fade travel |
| LadyOfTheWaves | dialogue variant/condition/line/menu/action |
| SilkMerchant | dialogue variant/choice/line sale |
| MagicMushtrees | object Use interface 608 + buttons, discovery attribute |
| Zahur | npc Make unfinished/Clean, herblore answerers |
| BankDepositBooth | object Deposit interface 192, buttons, item-on-object |
| Apothecary | npc Potions interface, buy buttons, dialogue open_shop |

## Gap fixes (named in file headers / SEAMS.md)

1. `ground-items:reward` has no emitter (listeners/
   pickup.go GAP) and WineOfZamorak's telegrab/reward
   handlers read a map payload the typed emitters never
   send: emit a typed reward event in transferToInventory
   (noted -> note id via ItemNoteIDSource), and teach the
   Wine handlers the typed payloads.
2. No world NPC list for plugins (docs/SEAMS.md):
   `Hub.SetWorldNPCsSource` / `Api.WorldNPCs`, wired from
   the world NPC list; WineOfZamorak guards and
   Retribution NPC targets read it (LocalNPCs fallback).
3. `combat:magic-base-max-hit` is skipped in
   GetMagicHitBounds: emit it (typed payload) before the
   magic damage bonus, so SlayersStaff's Magic Dart
   scaling (and ChaosGauntlets/ElementalSpells later)
   goes live.

Supporting seams for batch entries (not counted as gap
fixes): effective-level and magic-damage-bonus modifier
registries in game formulas (VoidEquipment);
consumables RegisterRequest dynamic can-use message
(SurgePotion refusal).

## Named gaps expected

Keris sun-partisan heal/accuracy ask `toa:in-tombs`
(no Go answerer until Tombs of Amascut) and read the
worn weapon at death, not lastDamagerWeaponId;
BlightedSpellSacks area term reads Wilderness level +
Mage Arena bank region + area names where the area
manager answers, PvP-world tag unanswered;
GoadingPotion goad reads LocalNPCs and CanAttackByPolicy
(no projectile-ray seam); Burns manipulateHit style
reductions ride Hooks.ManipulateHit where installed;
LadyOfTheWaves destinationAllowed (league area lock)
unanswered; MagicMushtrees/LakeMolchBoaty fade overlay
via session mount where available; Apothecary interface
ids resolve through cache definitions (cache-less open
refuses); BankDepositBooth examine reads item name only.
None live/phone-verified (server down).

## Verify

build/vet/gofmt, CGO-free build, gopls per touched file,
race on smallbatch + affected packages, ONE full suite
via scripts/test-cache.sh --full counted from the log.
Commit locally only; never GATEWAY_SURVEY.md /
PHASE139_PLAN.md / caches (main tree, untouched).

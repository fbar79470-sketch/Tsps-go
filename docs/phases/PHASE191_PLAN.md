# Phase 191 — Small playable batch 7 + gap fixes (2027-01-01)

HEAD cd7d428 (Phase 190, content 454/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. Worktree
~/workspace/tsps-go-phase191, branch phase191-smallbatch7.
Upstream reference ~/workspace/tsps-main (685 `*.plugin.js`
entries), read-only; nothing copied verbatim — ids/data
transcribed, logic reimplemented. gopls ~/go/bin/gopls
per file (multi-file check can OOM, docs/SEAMS.md).

## Census (remaining)

Method as Phase 185/190: upstream entry filenames vs the
members-world loaded list in
cmd/server/pluginwiring_test.go (454 loaded). 249 upstream
entries are not loaded by filename; ~18 are renames already
counted and a few more are live as engine/builtin code
without a plugin registration — not re-claimed here. True
size measured by following local `require()`s from each
entry. This phase takes the smallest self-contained
entries whose Go seams already exist or whose missing seam
is one of this phase's gap fixes: commands/perf
(PluginPerfCommand), NPC rivalries + reward state
(NpcRivalries, ForgottenFourRewards), dialogue/shop
(Asyff, LostProperty), charge items (Bonecrusher,
AshSanctifier, BladeOfSaeldor, BowOfFaerdhinen,
AmuletOfChemistry, BrimstoneRing, ImbuedHeart), magic
passives (AncientSceptre, ShadowflameQuadrant,
FangOfTheHound, EnchantedBolts, HomeTeleports,
EscapeCrystal), NPC combat method providers
(ChaosFanatic, ElderChaosDruid, DerangedArchaeologist,
ChaosElemental, CrazyArchaeologist), object search
(ScenerySearch).

## Batch (24 entries)

Extends internal/content/smallbatch (batch191*.go).
Members flags as upstream: 19 members, 5 free
(PluginPerfCommand, LostProperty, ScenerySearch,
EscapeCrystal, HomeTeleports). Plugin-list tests:
members +24, F2P +5. Content 454 -> 478/685 if all land.

## Gap fixes

1. combat:attack-started / combat:attack-finished have
   game hooks (Hooks.OnCombatAttackStarted/Finished) but
   no cmd/server wiring to the hub, so no content hears a
   swing (AbyssalTentacle/BarrowsEquipment work around it;
   BladeOfSaeldor needs it). Wire both in
   InstallCombatHooks with the upstream payload shape
   {attacker, target, method} (typed struct).
2. combat:reflected-damage is skipped in
   HitQueue.applyDamage (no hook field): add
   Hooks.OnReflectedDamage, fire it for reflected hits
   that cost health, wire it in cmd/server, and
   PlayerHitSounds (Phase 190) listens.
3. league:near-bank has five Go askers (hunter pouches,
   GiantEggSac, ScalyBlueDragonhide, EtchedFangs,
   ChuggingBarrel) and no answerer: answer it in
   cmd/server (engine subscription) from the object
   registry (Bank-option locs, bank chests unless
   chests:false, distance 8 default) and local NPCs with
   a Bank option, handling both payload shapes (map and
   typed struct).

## Named gaps expected

League-gated FangOfTheHound inert until LeagueMode
answers league:profile; weapon profiles (fang swing
animation) have no Go registry; NpcRivalries reads the
definition files through the installed definitions
(cache-less/definitions-less worlds hunt only added
rivalries); LostProperty rows resolve item names through
the cache (cache-less rows hide); EscapeCrystal settings
ask escape-crystal:settings (Theatre of Blood answers);
HomeTeleports cast sequence reuses the interfaces
sequence shape; PluginPerfCommand log files follow
upstream paths. None live/phone-verified (server down).

## Verify

build/vet/gofmt, CGO-free build, gopls per touched file,
race on smallbatch + affected packages, ONE full suite
via scripts/test-cache.sh --full counted from the log.
Commit locally only; never GATEWAY_SURVEY.md /
PHASE139_PLAN.md / caches (main tree, untouched).

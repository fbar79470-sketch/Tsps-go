# Phase 196 — Small playable batch 12 + gap fixes (2027-01-01)

HEAD 57630a1 (Phase 195, content 574/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. Upstream reference
~/workspace/tsps-main (685 `*.plugin.js` entries), read-only;
nothing copied verbatim — ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per file.

## Census (remaining)

Method as Phase 195: upstream entry filenames vs Go plugin
registrations (normalized names). 113 upstream entries have
no Go registration by that name (137 before Phase 195, minus
its 24); the smallest are engine/persistence/tool entries
(CrossFloor, DefinitionArchives, Autosave, VoiceChat,
SaveHistory, NpcSpawns, FreeToPlay, FreeMovement,
Characters, ItemDefinitionLoader, the three persistence
backends, Catalog.CacheEditor) and a few already live as
engine code (ArceuusQuestLock/Reanimation inside Arceuus,
ElementalSpells in combat) — skipped/not re-claimed. True
size measured by following local `require()`s from each
entry. This phase takes the 24 smallest remaining playable
entries.

## Batch (24 entries)

Extends internal/content/smallbatch (batch196*.go):
GnomeBall, Gravestones, StrangePlant, DrJekyll,
SorceresssGarden, FishingTrawler, AlchemicalHydra,
Zalcano, NpcDialogues, PvpMode, Amoxliatl, Osten,
PyramidPlunder, VolcanicMine, Vardorvis, RoguesDen,
MageTrainingArena, Scurrius, Zulrah,
TaiBwoWannaiCleanup, DukeSucellus, Inferno, AbyssalSire,
KillStreaks.
Members flags as upstream (members +24 / F2P +4);
plugin-list tests updated by the observed split.
Content 574 -> 598/685 if all land.

## Gap fixes

1. `gravestones:state` / `:pay-fee` / `:coffer-adjust` /
   `:office-take` / `:makes-grave` / `:fee` have askers
   (DeathsOffice, ItemsKeptOnDeath) and no answerer:
   Gravestones answers them from its persisted grave/office/
   coffer storage, and PvM deaths store lost items in the
   grave instead of dropping them.
2. `amoxliatl:quest-fight` has an asker (The Heart of
   Darkness) and no answerer, and the quest listens for
   `amoxliatl:quest-won`/`-defeated` with no emitter:
   Amoxliatl starts the quest fight and emits both.
3. `tai-bwo-wannai-cleanup:favour` / `:add-favour` /
   `:spend-favour` have askers (My Arm's Big Adventure) and
   no answerer, and the Karamja diary listens for
   `:favour-gained` with no emitter: TaiBwoWannaiCleanup
   answers from its favour points and emits the gain.

## Named gaps expected

Boss/minigame entries port the playable core (entry, kill
counts, signature mechanics, rewards); full upstream scripts
(private instances, HUDs/scoreboards, echo/awakened variants,
exact attack rotations/projectile profiles, patrols) are
named per entry. Interface-heavy entries (presets, Pizazz
shop, grave interface, dialogue transcripts) drive chatbox
prompts/native seams where they exist. Random-event entries
register their definitions and interactions; the scheduler
(RandomEvents) is not ported yet, so they do not spawn on
their own. None live/phone-verified (server down).

## Verify

build/vet/gofmt, CGO-free build, gopls per touched file,
race on smallbatch + affected packages, ONE full suite
via scripts/test-cache.sh --full counted from the log.
Commit locally only; never GATEWAY_SURVEY.md /
PHASE139_PLAN.md / caches (main tree, untouched).

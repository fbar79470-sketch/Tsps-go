# Phase 194 — Small playable batch 10 + gap fixes (2027-01-01)

HEAD 79a7037 (Phase 193, content 526/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. Upstream reference
~/workspace/tsps-main (685 `*.plugin.js` entries), read-only;
nothing copied verbatim — ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per file.

## Census (remaining)

Method as Phase 193: upstream entry filenames vs Go plugin
registrations (normalized names). 160 upstream entries have
no Go registration by that name; a few are live as
engine/builtin code without a registration
(ArceuusQuestLock/Reanimation inside Arceuus,
ElementalSpells in combat) — not re-claimed here. True size
measured by following local `require()`s from each entry.
This phase takes the smallest self-contained playable
entries whose Go seams already exist or whose missing seam
is one of this phase's gap fixes, skipping engine/
persistence entries (CrossFloor, DefinitionArchives,
Autosave, VoiceChat, SaveHistory, NpcSpawns, FreeToPlay,
FreeMovement, Characters, ItemDefinitionLoader).

## Batch (24 entries)

Extends internal/content/smallbatch (batch194*.go):
MakeOverMage, GolemCrafting, DisplayName, PlayerCommands,
Makeover, Bonds, HardcoreWorld, Ironman, CreatureCreation,
TzhaarFightPits, DemonicGorillas, IntelligenceGathering,
StealingArtefacts, KalphiteQueen, Canoes, LocTeleports,
GnomeRestaurant, Ferries, CrystalSinging, CrystalArmour,
RatBoneWeapons, KeyChests, DizanasQuiver, ScytheOfVitur.
Members flags as upstream (members +24 / F2P +9);
plugin-list tests updated by the observed split.
Content 526 -> 550/685 if all land.

## Gap fixes

1. `ferries:travel` has askers (quest crossings, Barnaby)
   and no answerer: Ferries answers it from the transcribed
   route table, claiming the crossing.
2. `ironman:mode` has askers (construction, diaries,
   bankspace) and no answerer: Ironman answers it from the
   persisted mode attribute.
3. `canoes:stored-axe` has an asker (agentmcp unlocks) and
   no answerer: Canoes answers it from the stored-axe
   attribute the stations set.

## Named gaps expected

Interface-heavy entries (MakeOverMage, Makeover, Bonds,
DizanasQuiver) drive native interfaces through existing
seams where they exist and otherwise use chatbox prompts,
named per entry. Boss/minigame encounters
(KalphiteQueen, DemonicGorillas, TzhaarFightPits,
GnomeRestaurant, StealingArtefacts, IntelligenceGathering)
port the playable core (entry, rounds/tasks, rewards);
full mechanics tables are named per entry. GolemCrafting's
upstream register is empty; it registers with no behaviour,
as upstream. LocTeleports covers the captured-data seam
only where Go data exists. None live/phone-verified
(server down).

## Verify

build/vet/gofmt, CGO-free build, gopls per touched file,
race on smallbatch + affected packages, ONE full suite
via scripts/test-cache.sh --full counted from the log.
Commit locally only; never GATEWAY_SURVEY.md /
PHASE139_PLAN.md / caches (main tree, untouched).

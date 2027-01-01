# Phase 195 — Small playable batch 11 + gap fixes (2027-01-01)

HEAD db9fde4 (Phase 194, content 550/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. Upstream reference
~/workspace/tsps-main (685 `*.plugin.js` entries), read-only;
nothing copied verbatim — ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per file.

## Census (remaining)

Method as Phase 194: upstream entry filenames vs Go plugin
registrations (normalized names). 137 upstream entries have
no Go registration by that name; the smallest are engine/
persistence entries (CrossFloor, DefinitionArchives,
Autosave, VoiceChat, SaveHistory, NpcSpawns, FreeToPlay,
FreeMovement, Characters, ItemDefinitionLoader, the three
persistence backends) and a few already live as engine code
(ArceuusQuestLock/Reanimation inside Arceuus, ElementalSpells
in combat) — skipped/not re-claimed. True size measured by
following local `require()`s from each entry. This phase
takes the 24 smallest remaining playable entries.

## Batch (24 entries)

Extends internal/content/smallbatch (batch195*.go):
ShadesOfMortton, CorporealBeast, TzhaarFightCaves,
DagannothKings, WildernessChests, PartyRoom,
ThermonuclearSmokeDevil, ShellbaneGryphon, Revenants,
TheMess, Sarachnis, AdventurePaths, ImpetuousImpulses,
TroubleBrewing, Skotizo, BalloonTransport, TzHaarKetRak,
MadAngel, RunePouch, GrotesqueGuardians, TormentedDemons,
Kraken, Leviathan, EquipmentEffects.
Members flags as upstream (members +24 / F2P +5);
plugin-list tests updated by the observed split.
Content 550 -> 574/685 if all land.

## Gap fixes

1. `balloon-transport:can-pay` has an asker (Enlightened
   Journey flight fuel) and no answerer: BalloonTransport
   answers it from stored logs (ten stored OR ten carried,
   never a mix).
2. `balloon-transport:quest-flight` has an asker (same quest)
   and no answerer: BalloonTransport flies it, consuming the
   fuel and emitting `balloon-transport:flight-landed` (the
   quest listens; previously nothing emitted it), and regular
   flights emit `balloon-transport:passenger-arrival`
   (Ardougne/Varrock diaries listen, nothing emitted it).
3. `fight-caves:entered` has a listener (Karamja diary) and
   no emitter: TzhaarFightCaves emits it on entry.

## Named gaps expected

Boss/minigame entries port the playable core (entry, kill
counts, signature mechanics, rewards); full upstream scripts
(private instances, HUDs, echo variants, exact attack
rotations/projectile profiles, scoreboards) are named per
entry. Interface-heavy entries (PartyRoom offer screen,
RunePouch, AdventurePaths journal, ImpetuousImpulses storage,
TroubleBrewing lobby) drive chatbox prompts/native seams
where they exist. EquipmentEffects covers the sets whose
seams exist; accuracy-roll-only effects are named. None
live/phone-verified (server down).

## Verify

build/vet/gofmt, CGO-free build, gopls per touched file,
race on smallbatch + affected packages, ONE full suite
via scripts/test-cache.sh --full counted from the log.
Commit locally only; never GATEWAY_SURVEY.md /
PHASE139_PLAN.md / caches (main tree, untouched).

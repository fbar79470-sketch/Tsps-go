# Phase 193 — Small playable batch 9 + gap fixes (2027-01-01)

HEAD d271ebe (Phase 192, content 502/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. Upstream reference
~/workspace/tsps-main (685 `*.plugin.js` entries), read-only;
nothing copied verbatim — ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per file.

## Census (remaining)

Method as Phase 192: upstream entry filenames vs Go plugin
registrations (normalized names, so renames already counted
are excluded). 184 upstream entries have no Go registration
by that name; a few are live as engine/builtin code without
a registration (ArceuusQuestLock/Reanimation inside Arceuus,
ElementalSpells in combat) — not re-claimed here. True size
measured by following local `require()`s from each entry.
This phase takes the smallest self-contained playable
entries whose Go seams already exist or whose missing seam
is one of this phase's gap fixes, skipping engine/
persistence entries (Autosave, DefinitionArchives,
ItemDefinitionLoader, persistence backends, Characters,
FreeToPlay, CrossFloor, FreeMovement, VoiceChat).

## Batch (24 entries)

Extends internal/content/smallbatch (batch193*.go):
MultiCombatApi, GameUpdate, FishingCrane, HolidayRewards,
TonalzticsOfRalos, GeDecanters, BarnabyFerry,
PharaohsSceptre, ArcheryCompetition, HolidayToys, Elvarg,
WebweaverBow, TumekensShadow, RevenantWeapons, Obligator,
LithicSceptre, EyeOfAyak, RingOfElements,
DragonfireShield, AccursedSceptre, GiantMole, Trident,
Levers, Music. Members flags as upstream; plugin-list
tests updated by the observed split. Content 502 -> 526/685
if all land.

## Gap fixes

1. `holiday-rewards:unlock` has an asker (SeasonalRares)
   and no answerer: HolidayRewards answers it.
2. `elvarg:enter`/`elvarg:leave` have an asker (Dragon
   Slayer quest) and no answerer: Elvarg answers them,
   spawning/aggroing her.
3. `music:unlock-track` has askers (quests/sailing) and no
   answerer: Music answers it, recording the unlock.

## Named gaps expected

Weapon swing profiles (animations/projectiles) have no Go
registry for the new charge weapons; interface-heavy
entries (HolidayRewards, GeDecanters, Music, Archery)
drive native interfaces through existing seams where they
exist and otherwise use chatbox prompts, named per entry.
GameUpdate's final shutdown needs a server shutdown seam.
None live/phone-verified (server down).

## Verify

build/vet/gofmt, CGO-free build, gopls per touched file,
race on smallbatch + affected packages, ONE full suite
via scripts/test-cache.sh --full counted from the log.
Commit locally only; never GATEWAY_SURVEY.md /
PHASE139_PLAN.md / caches (main tree, untouched).

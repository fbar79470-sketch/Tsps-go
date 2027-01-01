# Phase 199 — Small playable batch 15 + gap fixes (2027-01-01)

HEAD d79d824 (Phase 198, content 646/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. Upstream reference
~/workspace/tsps-main (685 `*.plugin.js` entries), read-only;
nothing copied verbatim — ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per file.

## Census (remaining)

Method as Phase 198: upstream entry filenames vs Go plugin
registrations (normalized names). 43 upstream entries have
no Go registration by that name; 4 are name mismatches
already counted (BirthdayAnniversary /
BirthdayAnniversaryEvents, Whisperer / "The Whisperer",
WorldAdmin, QuestCommand — `::quest` already registered by
Quests), leaving the 39 uncounted entries. This phase takes
the 24 remaining playable/player-facing entries; the 15 left
after are engine/persistence/tool entries (ArceuusQuestLock,
Authoring.CacheEditor, Autosave, Catalog.CacheEditor,
DefinitionArchives, EditModeApi, ElementalSpells,
IndexedDbPlayerPersistence, ItemDefinitionLoader,
JsonPlayerPersistence, NpcSpawns, ProceduralRegionStream,
Reanimation, SqlitePlayerPersistence, StressTestBots),
several already live as engine code.

## Batch (24 entries)

Extends internal/content/smallbatch (batch199*.go):
BarbarianTraining, BountyHunter, ClanWars, Clans,
ForestryMembers, OfflineQuestHelper (QuestHelper entry),
RandomEvents, SpecialAttacks, ChambersOfXeric,
FracturedArchive, GuardiansOfTheRift, TheatreOfBlood,
TombsOfAmascut, MaggotKing, MoonsOfPeril, Wintertodt,
LastManStanding, LeagueMode, SoulWars, FreeToPlay,
Characters, CrossFloor, VoiceChat, FreeMovement.
Members flags as upstream (24 registered; members
active +22 / F2P active +9, 668/251 in the pinned lists);
CrossFloor and VoiceChat are disabled by default upstream
and stay so. Plugin-list tests updated by the observed
split. Content 646 -> 670/685 if all land.

## Gap fixes

1. `random-events:list` / `random-events:start` are asked by
   the rotten-potato chooser and answered by nobody, and
   StrangePlant/DrJekyll definitions are collected by nobody:
   RandomEvents answers both and runs the scheduler core
   (eligibility query, spawn, completion reward).
2. `tob:has-completion` is asked by A Night at the Theatre
   (fail-closed) and `tob:bmr-start` is emitted by The Blood
   Moon Rises, nobody listening: TheatreOfBlood answers,
   listens, and emits `tob:completed`.
3. `lumbridge-guide:amulet-status` has no handler (documented
   in internal/game/lumbridge_guide.go): GuardiansOfTheRift
   answers it from the obtained setting + quest + ownership.
4. BarbarianTraining sets the unlock attributes smithing
   (`barbarian-training:smithing`) and herblore
   (`barbarian_herblore[:started]`) already read; ForestryMembers
   listens for `forestry:event-spawned/-completed`.

## Named gaps expected

Raid/minigame/boss entries port the playable core (entry,
party/queue state, room/boss progression, kill counts,
rewards); full upstream scripts (private instances, HUDs/
scoreboards, exact attack rotations/hazard scripts, group
matchmaking, bots) are named per entry. LeagueMode is the
profile/task/relic core, not the full task catalogue.
Clans/ClanWars are chat-channel cores (no clan tab packet
seam). CrossFloor/VoiceChat/FreeMovement register their
policy/signalling cores; the client/visibility seams they
need are named. SpecialAttacks registers the weapon/drain
catalogue over the engine special-attack system (already
live), it does not re-register combat methods. None
live/phone-verified (server down).

## Verify

build/vet/gofmt, CGO-free build, gopls per touched file,
race on smallbatch + affected packages, ONE full suite
via scripts/test-cache.sh --full counted from the log.
Commit locally only; never GATEWAY_SURVEY.md /
PHASE139_PLAN.md / caches (main tree, untouched).

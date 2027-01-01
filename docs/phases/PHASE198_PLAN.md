# Phase 198 — Small playable batch 14 + gap fixes (2027-01-01)

HEAD e9fa50f (Phase 197, content 622/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. Upstream reference
~/workspace/tsps-main (685 `*.plugin.js` entries), read-only;
nothing copied verbatim — ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per file.

## Census (remaining)

Method as Phase 197: upstream entry filenames vs Go plugin
registrations (normalized names). 66 upstream entries have
no Go registration by that name (89 before Phase 197, minus
its 24, plus name mismatches such as BirthdayAnniversary /
BirthdayAnniversaryEvents and NightmareZone / "Nightmare
Zone"). The smallest are engine/persistence/tool entries
(CrossFloor, DefinitionArchives, Autosave, VoiceChat,
NpcSpawns, FreeToPlay, FreeMovement, Characters,
ItemDefinitionLoader, the three persistence backends,
Catalog/Authoring CacheEditor, EditModeApi) and a few
already live as engine/quest code (ArceuusQuestLock and
Reanimation inside Arceuus, ElementalSpells in combat,
Whisperer as "The Whisperer", WorldAdmin, and QuestCommand
— `::quest` is already registered by the Quests plugin in
internal/content/quests/command.go) — skipped/not
re-claimed. True size measured by following local
`require()`s from each entry. This phase takes the 24
smallest remaining playable entries.

## Batch (24 entries)

Extends internal/content/smallbatch (batch198*.go):
SaveHistory, KeldagrimMinecarts, ManagingMiscellania,
BirthdayAnniversaryEvents, EasterEvents, GoblinBook,
LovakengjMinecarts, Tutors, HalloweenEvents, Colosseum,
KourendTravelItems, ChristmasDinner, ChampionsChallenge,
GiantsFoundry, ReadingBooks, LootKeys, LootingBag,
BlastFurnace, Nightmare Zone, Mimic, Camdozaal,
RogueTrader, Nex, Forestry.
Members flags as upstream (members +24 / F2P +9);
plugin-list tests updated by the observed split.
Content 622 -> 646/685 if all land.

## Gap fixes

1. `miscellania:open` is emitted by Throne of Miscellania
   and listened to by nobody: ManagingMiscellania opens
   the kingdom (coffers, workers, daily collection).
2. `looting-bag:owned` (npc drops asks) and
   `looting-bag:store` (agility dispenser asks) have no
   answerer: LootingBag answers both from the bag state.
3. `xerics-talisman:honour-unlocked` /
   `xerics-talisman:unlock-honour` are asked by
   construction's mounted talisman with no answerer, and
   the Kourend diary listens for
   `xerics-talisman:teleported`: KourendTravelItems
   answers and emits them. (RogueTrader likewise answers
   `rogue-trader:cheap-flights`, which magic carpets ask;
   Mimic answers `treasure-trails:mimic-casket`, which
   treasure trails ask; Nightmare Zone emits
   `nightmare-zone:imbued`, which the Ardougne diary
   listens for.)

## Named gaps expected

Boss/minigame entries port the playable core (entry, kill
counts, signature mechanics, rewards); full upstream
scripts (private instances, HUDs/scoreboards, exact attack
rotations/hazard scripts, group matchmaking) are named per
entry. Seasonal events run off the EventScheduler
`events:active` window with progress/reward cores; their
scenes/dialogue transcripts are not reproduced. SaveHistory
commands ask a `save-history:*` seam no Go persistence
plugin answers yet, so they refuse as upstream does
without the SQLite backend. Book reading emits `book:open`
(no exported book-viewer seam) with a chatbox summary.
None live/phone-verified (server down).

## Verify

build/vet/gofmt, CGO-free build, gopls per touched file,
race on smallbatch + affected packages, ONE full suite
via scripts/test-cache.sh --full counted from the log.
Commit locally only; never GATEWAY_SURVEY.md /
PHASE139_PLAN.md / caches (main tree, untouched).

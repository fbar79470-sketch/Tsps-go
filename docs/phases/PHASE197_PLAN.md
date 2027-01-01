# Phase 197 — Small playable batch 13 + gap fixes (2027-01-01)

HEAD cb97be2 (Phase 196, content 598/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. Upstream reference
~/workspace/tsps-main (685 `*.plugin.js` entries), read-only;
nothing copied verbatim — ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per file.

## Census (remaining)

Method as Phase 196: upstream entry filenames vs Go plugin
registrations (normalized names). 89 upstream entries have
no Go registration by that name (113 before Phase 196, minus
its 24); the smallest are engine/persistence/tool entries
(CrossFloor, DefinitionArchives, Autosave, VoiceChat,
SaveHistory, NpcSpawns, FreeToPlay, FreeMovement,
Characters, ItemDefinitionLoader, the three persistence
backends, Catalog/Authoring CacheEditor) and a few already
live as engine code (ArceuusQuestLock/Reanimation inside
Arceuus, ElementalSpells in combat) — skipped/not
re-claimed. True size measured by following local
`require()`s from each entry. This phase takes the 24
smallest remaining playable entries.

## Batch (24 entries)

Extends internal/content/smallbatch (batch197*.go):
TempleTrekking, BrimhavenAgilityArena, The Whisperer,
PhantomMuspah, Quetzals, DiaryRewards, ArceuusLibrary,
MasteringMixology, Vorkath, GemstoneCrab,
BarbarianAssault, Yama, WildernessBosses, Hueycoatl,
Araxxor, RoyalTitans, HallowedSepulchre, StorageItems,
Nightmare, Tempoross, DoomOfMokhaiotl, ChuggingBarrel,
Gauntlet, Pets.
Members flags as upstream (members +24 / F2P +2 —
DoomOfMokhaiotl and Pets carry no members flag upstream);
plugin-list tests updated by the observed split.
Content 598 -> 622/685 if all land.

## Gap fixes

1. `pets:definitions` / `pets:current` / `pets:award` /
   `pets:skilling-roll` have askers (construction
   menagerie, treasure trails, mining/woodcutting, quests)
   and no answerer: Pets answers them from its definition
   table and owned/current attributes, and awards pets
   into inventory or Probita insurance.
2. `storage:room` / `storage:gather` / `storage:amount` /
   `storage:take` have askers (mining, woodcutting,
   fishing) and no answerer: StorageItems answers them
   from its container contents (typed and map payloads).
3. `arceuus-library:shelf-claim` has an asker (Bear Your
   Soul) and no answerer, and the Kourend diary listens
   for `arceuus-library:book-handed-in` with no emitter:
   ArceuusLibrary claims library shelves and emits the
   hand-in. (BarbarianAssault likewise emits
   `barbarian-assault:wave-complete`, which the Kandarin
   diary listened for with no emitter.)

## Named gaps expected

Boss/minigame entries port the playable core (entry, kill
counts, signature mechanics, rewards); full upstream
scripts (private instances, HUDs/scoreboards,
echo/awakened variants, exact attack rotations/projectile
profiles, group matchmaking) are named per entry.
Interface-heavy entries (mixology orders, diary reward
menus, pet metamorphosis catalogue, chugging barrel
interface) drive chatbox prompts/native seams where they
exist. None live/phone-verified (server down).

## Verify

build/vet/gofmt, CGO-free build, gopls per touched file,
race on smallbatch + affected packages, ONE full suite
via scripts/test-cache.sh --full counted from the log.
Commit locally only; never GATEWAY_SURVEY.md /
PHASE139_PLAN.md / caches (main tree, untouched).

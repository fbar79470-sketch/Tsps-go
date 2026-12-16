# Phase 78 plan — all F2P quests (batch 0: seams)

Scope: port every remaining free-to-play quest. Census:
`~/workspace/phase78-census.md` (HEAD 3dd6aae, upstream read-only
`~/tsps-bfd81e3/server/plugins/quests/`). This batch (batch 0) builds
only the shared seams S1–S4; no quest content lands here. Commit
locally, do not push; parent pushes/archives. No verbatim data
imports (book page text arrives with its quest batch, transcribed or
approved then — not here).

## The F2P list (24)

Authority is upstream's explicit `F2P_QUESTS` set
(`Quests.plugin.js:73-80`); there is no members flag in
`registerQuest` and no members column in the cache quest DB table, so
that set is the only source. It matches the OSRS F2P list including
Below Ice Mountain, The Corsair Curse, Misthalin Mystery, X Marks
the Spot, The Ides of Milk and Learning the Ropes. Gertrude's Cat and
Monk's Friend are members (not in the set) — the pet-kitten follower
seam is therefore not a Phase 78 blocker.

Ported (4/24): Cook's Assistant, Doric's Quest, Witch's Potion, Rune
Mysteries. (Druidic Ritual is also ported but members, so it does
not count toward F2P; note Go `quests.register()` registers every
ported quest unconditionally — there is no F2P-world filtering yet,
so Druidic Ritual would leak onto an F2P world. Named residual, not
a batch-0 item.)

Remaining (20, 17,655 upstream LOC): Sheep Shearer (511), Learning
the Ropes (181), Imp Catcher (251), Vampyre Slayer (330), The
Knight's Sword (500), The Restless Ghost (461), Romeo & Juliet
(599), Goblin Diplomacy (679), X Marks the Spot (630), Prince Ali
Rescue (826), Black Knights' Fortress (776), Ernest the Chicken
(807), Pirate's Treasure (925), Shield of Arrav (1,055), The Ides of
Milk (1,081 + 128 helper), The Corsair Curse (1,203), Demon Slayer
(1,340), Misthalin Mystery (1,700), Dragon Slayer I (1,758), Below
Ice Mountain (2,042 + 306 JSON). Go ports of the first four ran
~1.3–1.6× upstream LOC before tests; expect roughly 23–28k Go LOC +
tests for the 20.

Learning the Ropes decision: **register inert later** (with batch B1
at the earliest). Tutorial Island content is absent in Go (S5), and
the quest file is only a 181-LOC mirror of tutorial varp 281, so it
can register but can never progress or complete until Tutorial
Island exists. Registering it inert keeps the quest list honest
without pretending the tutorial works; the alternative (defer the
whole quest past Tutorial Island) was not chosen.

## Seam gaps

| # | Seam | Upstream | Needed by | Batch 0 |
|---|------|----------|-----------|---------|
| S1 | Quest reward lamps (`quest-lamps:give` → `items/QuestRewardLamps.plugin.js`, 87 LOC) | 5 antique lamps: Shield/Ernest/Romeo 500 XP any skill; Black Knights'/Demon Slayer 1,000 XP combat-or-Prayer | Black Knights' Fortress (×2), Ernest, Romeo & Juliet, Shield of Arrav (+ Demon Slayer's lamp). X Marks/Ides roll their own on `xpreward:open` | Port as its own content entry on the diary-lamp precedent (`xpreward:open`) |
| S2 | Quest scene runner (`QuestScenes.js`, 358 LOC): fade overlay 174/script 948, cutscene 542 + gravestone-hide 12139 + minimap 6719 varbits, hide npc/obj ops, private/instance area, actors/locs, camera, tabs, hold, recovery attribute + grave-at-exit | One factory per quest | Directly Goblin Diplomacy + Imp Catcher; hand-rolled equivalents in 9 more (Below Ice Mountain, Black Knights', Corsair, Demon Slayer, Dragon Slayer, Ernest, Misthalin, Ides, Pirate's, Restless Ghost, Romeo & Juliet) | Port the factory on existing primitives (PrivateArea/TemplatedInstanceArea, camera sender, mount-with-postScripts). Biggest seam; next batch (B2) proves it on its two direct consumers |
| S3 | Hook families `onPlayerMapSquareChange`, `onItemDropPolicy`, `onNpcsInteraction` (plural name-list) | Documented unported in `internal/plugins/hooks.go` | Demon/Dragon Slayer (map-square), Restless Ghost (drop policy), Pirate's Treasure (NPCs interaction) | Registration + emit sites, TS-faithful signatures |
| S4 | Books reader (QuestRuntime book half: group 392 two-page + 680 indexed) | Deferred gap 51 in `quests.go` | Shield of Arrav + Ides of Milk books (66-LOC JSON each) | Port the 392 reader if cheap (it is: sender primitives exist); indexed 680 has no F2P consumer — port only if trivial, else name deferred. Book page data itself is not imported here |
| S5 | Tutorial Island (`areas/tutorialisland/*`) | Not censused | Learning the Ropes | Absent; quest registers inert later (above) |

Already available (census): quest runtime (stages, varp/varbit
mirroring, QP, scroll/journal/overview, answerers, `::quest`),
transcript dialogue, most plugin hooks, private/instance areas,
camera sender, `xpreward:open` lamp interface, diary lamps as the
S1 precedent.

Per-quest one-offs are content, not seams: boss combat-method
providers (Corsair/Ithoi, Dragon/Melzar, Ides/Brutus), clue-scroll
reward state (X Marks), gang choice + certificate trade (Shield),
ship/voyage instances, piano/gem-panel interfaces (Misthalin),
lever/door puzzle varps (Ernest), dig/orb/map interface (X Marks).

## Batch order (from the census)

0. **Seams (this batch):** S1 lamps + S3 hook families + S2
   QuestScenes factory + S4 book reader (392).
1. **B1 seam-clean small (1,561):** Sheep Shearer, Vampyre Slayer,
   The Knight's Sword — plus Learning the Ropes registered inert.
2. **B2 scene-runner proof (930):** Imp Catcher, Goblin Diplomacy —
   validates S2 on its two direct consumers.
3. **B3 medium (2,517):** X Marks the Spot, Prince Ali Rescue, The
   Restless Ghost, Romeo & Juliet (hand-rolled scenes on the S2
   pattern + S1 lamps).
4. **B4 fortress/manor/ship (2,508):** Black Knights' Fortress,
   Ernest the Chicken, Pirate's Treasure.
5. **B5 gang + boss + cove (3,339):** Shield of Arrav (register last
   among Varrock-sharing quests; S4 book), The Ides of Milk (+128
   helper, S4 book), The Corsair Curse.
6. **B6 big four, one per phase recommended:** Demon Slayer;
   Misthalin Mystery; Dragon Slayer I; Below Ice Mountain last
   (largest, most instance-heavy).

## Batch 0 build list

1. S1: `internal/content/questrewardlamps` — LAMP_IDS, rub on
   `xpreward:open` (pending-request identity, skill restriction,
   XP-no-gain refusal keeps the lamp, exact grant line),
   `quest-lamps:give` {player, lamp, count} force-add with floor
   overflow, `given` flag. Coexists with diary lamps on the same
   "Antique lamp" Rub: unknown ids fall through both ways.
2. S3: `internal/plugins` families + emit sites —
   `OnPlayerMapSquareChange` (World.onPlayerMoved crossing, via a
   WorldHooks seam wired in cmd/server), `OnItemDropPolicy`
   (drop listener, via Deps seam wired in cmd/server; handled +
   dropToGround=false + item:discarded/DROP_ITEM sound terms),
   `OnNpcsInteraction` (name-list registration into the existing
   name-hook list, invalid-name warning). Update the hooks.go
   unfired-family table.
3. S2: `internal/content/quests/scenes.go` factory —
   `NewQuestScenes(api, SceneOptions{OnEnd, RecoveryAttribute})`
   with Open/Get/End, Actor/RemoveActor, Loc, Fade/CloseFade,
   Controls, HideTabs/RestoreTabs, Hold, Face, Camera, Place, Walk,
   TileFor/ToSource, Later/Cancel, ChatOpen; scene rules
   (canTeleport/process/npcAggression/canAttack/multi/
   allowSummonPet/barsFollowers/musicTrack/beforeEnd) on Area hook
   fields; instance scenes (source-chunk copy, bounds walk-out ends
   on the source tile, exit required, recovery attribute at login,
   grave-at-exit). Plumbing it needs: MovementQueue.AddSteps,
   GameObject opFlags through object sync, exported
   SendGameframeTabSetup. Named limits where Go has no equivalent
   (pet summon/follower enforcement has no engine reader yet).
4. S4: `internal/content/quests/books.go` — group-392 reader
   (openBook/pages-from-spreads/turn/close, busy varbit, reading +
   turn animations/graphic, onClose once, interface:closed route).
   Indexed book 680: no F2P consumer; deferred and named unless
   trivial.
5. Tests per seam; build/vet/gofmt, CGO-free build, package tests +
   full serialized suite counted from
   `~/workspace/phase78-seams-tests.log`. PORT_STATUS paragraph +
   content count (QuestRewardLamps is a new entry: 66 → 67 of 577;
   scenes/books are quest-runtime pieces, not entries).

Risks for next batches: S2 is proven only by unit tests here — B2
(Goblin/Imp) is the first live consumer and may surface sync/area
ordering issues (actor visibility, instance palette, tab restore);
the drop-policy emit changes drop behavior for every existing
consumer once content registers one (none does yet); map-square
hooks fire on teleport crossings too (TS-faithful), so B6 consumers
must guard their own tiles.

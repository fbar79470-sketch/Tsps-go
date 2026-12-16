# Phase 85 — quest batch census + plan (step 1 only, no implementation)

Upstream (read-only `~/tsps-bfd81e3`, commit bfd81e3):
`server/plugins/quests/quests/*.Quest.js` (193 files, 261,277 lines).
HEAD 74eba7c, quests 38/193, content 75/577. This step is census +
plan only; no quest code lands with it. Local commit only, no push
(parent pushes/archives). Tyler's VM down: no deploy.

## Method

- Ported set taken from the `Key:` rows in
  `internal/content/quests/*.go` (38 keys, matches PORT_STATUS);
  remaining = 155 quest files.
- Per candidate: `wc -l`, header comment, `registerQuest` block
  (QP/rewards), start-hook/prereq greps (`quest:is-complete`,
  requirement functions), hook inventory (`on[A-Z]…` tokens), and a
  downstream-reference count = number of other upstream plugin files
  mentioning the quest key (includes QuestHelper/Recipe-for-Disaster
  helper mentions, so it is a rough unlock proxy, not a prereq count).
- Seam checks against Go: `internal/plugins/` hub families,
  `internal/content/quests/{runtime,scenes,widgets,metadata}.go`,
  and targeted greps for the custom events each candidate emits
  (`door:toggle`, `ladders:climb`, `teleport:landed`,
  `quest:is-complete`, `quest:stage-changed`, `interface:closed`,
  `player:bootstrap-complete`, `npc-drops:roll`, `diary:is-complete`)
  — all of those have Go producers/consumers today.
- Existing quest seams already proven by Phases 67–84: transcript
  variant/condition/action routing, start hooks, journal, varp/varbit
  + native-progress mapping, persisted attributes, owner-only NPC
  spawns, quest scenes (private area/template, camera, fade, actors,
  locs), player NPC-transformation (Greegrees) and NPC
  `SetNpcTransformationID`, interface mount/button handling,
  ground-item manager, door/ladder claims, equipment-gate rows,
  cross-quest `quest:is-complete` queries.

## Census — mandated candidates

| Quest | Upstream lines | Prereqs (ported?) | Missing seams | Unlock value |
|---|---|---|---|---|
| Gertrude's Cat | 576 | none | Pet follower/raising + catspeak unported, but **not needed**: upstream `grantReward` hands over a kitten *item* (+ cake/stew, 1,525 Cooking XP, 1 QP). Crate search/mews = area + persisted attribute. | 7 downstream files (Ratcatchers, Icthlarin's, My Arm's, RFD…); "ability to raise cats" stays a named gap. |
| Monk's Friend | 436 | none | None new: area-spawned hidden ladder (object register/deregister, cf. Waterfall owner-only scenery), dancing cutscene = dialogue action + overheads, party window attribute. 1 QP, 2,000 Woodcutting XP, 8 law runes. | 0 downstream files — picked for seam-cleanliness/QP, not unlock. |
| Nature Spirit | 1,355 | Restless Ghost + Priest in Peril (both ported) | Largest seam work in the batch, all quest-local: invisible-ghast attacker loop (food rotting / 1–3 dmg, pouch-charge reveal, `diary:is-complete` Morytania-easy 50% ignore — answerer exists), Bloom spell on rotting log, blessed-sickle bloom → druid-pouch charges. No ghast/bloom/pouch code in Go today (crafting only knows silver sickle (b) gem variants). 2 QP, silver sickle (b), Mort Myre produce, ghast fighting. | 7 downstream (In Search/In Aid of the Myreque chain, Fairytale I, RFD); gates the whole Myreque line. |
| In Search of the Myreque | 822 | Nature Spirit (in this batch) + 25 Agility | Boat/rope-bridge traversal, Curpile quiz (upstream itself flattens it to one question), owner-only Skeleton Hellhound, bridge-rung varbits. Seam-clean. 2 QP, Hollows access. | 3 downstream (In Aid…, fairy rings). **Deferred to Phase 86 head**: it is the natural next step after Nature Spirit, but adding it pushes the phase past ~10.5k upstream lines; Nature Spirit must land first anyway. |
| Shilo Village | 1,773 | Jungle Potion (in this batch) + 20 Crafting/32 Agility (header; start condition also reads 45 Hitpoints) | Scene-prop replays (mound/fissure/gallows/dolmens), `npc-drops:roll` Nazastarool drops (seam exists), Yanni shop sales gated on completion (shop seam exists; Shilo cart/lady-of-waves content unported), KeyAvailability stored-key check (no Go equivalent — see seams). 2 QP, Shilo access. | 7 downstream (Legends', Lunar, One Small Favour, RFD). **Deferred**: biggest single file evaluated after Fremennik Trials; Jungle Potion landing now unblocks it for Phase 86. |
| Plague City | 1,225 | none | `door:toggle` pass-through gates (seam exists, used by Ernest/Priest/etc.), `ladders:climb`, instance grill scene (scenes seam exists), gas-mask kept on in West Ardougne (equip/unequip hooks exist), Ardougne teleport scroll reward. 1 QP, 2,425 Mining XP. | 8 downstream; unlocks Biohazard + Ardougne teleport diary/spell content already partly in Go. |
| Biohazard | 1,515 | Plague City (in this batch, ordered before it) | Quest scenes (upstream plays a transcript scene per object action), mourner disguise/courier vial hand-offs, wall crossings, guard search. No new engine seam identified. 3 QP, Combat Training Camp + West Ardougne gate passage. | 5 downstream (Underground Pass, RFD); Go already gates Arceuus West Ardougne Teleport on `biohazard` (`internal/game/combat_spells_teleports.go`) — completion flips a live lock. |
| The Fremennik Trials | 2,139 | none (skill reqs only) | Seven bespoke trials (maze portals, Seer puzzle, merchant chain attribute, Koschei 4-form owner-only fight, lyre blessing — enchanted-lyre teleport content unported). No single missing seam; sheer size + per-trial state. 3 QP, 8×2,812.4 XP. | 11 downstream — highest unlock evaluated (Lunar, Fremennik Isles/Exiles, Throne of Miscellania, Mountain Daughter, Olaf's, fairy rings, diary). **Deferred as a Phase 86 anchor**, not squeezed in: alone it is ~22% of this phase's line budget. |
| Horror from the Deep | 910 | **Alfred Grimhand's Barcrawl (not ported — added to this batch)** + 35 Agility | Dagannoth Mother 6-phase weakness cycle: NPC transformation + `onNpcHitModify` damage gating, both seams exist. God-book purchase/reclaim + lighthouse shop unported upstream too (named gaps carried). 2 QP, rusty casket, Dagannoth caves access. | 3 downstream (RFD, Fremennik diary); Barcrawl also gates Scorpion Catcher later. |
| Elemental Workshop I | 538 | 20 Mining/Smithing/Crafting (journal; upstream notes the level-requirement check as a gap) | Object/item-driven, no NPC transcript. Bitfield stage on varp 299 varbits (runtime supports varbit + wire mapping). Battered-key `KeyAvailability.ownsStoredKey` check has no Go equivalent (see seams). Post-quest elemental-shield making is inside the quest file (lava smelt + workbench), so no smithing-plugin dependency; Go smithing already knows elemental ore/shield ids. 1 QP, 5,000 Crafting + 5,000 Smithing XP, elemental shield. | 1 downstream (EW II); Go slayer tables already reference `elemental_workshop_i`. |
| Recruitment Drive | 314 + 1,952 support (`recruitmentdrive/` 8 files) = 2,266 | Black Knights' Fortress + Druidic Ritual (both ported) | Five-of-seven puzzle rooms, each bespoke (Cheevers 562, Course 560, five observer rooms 90–194); agility ObstacleRunner exists in Go but the rooms are interface/puzzle logic, not obstacles. Session-only run state. 1 QP, initiate sallet/armour access. | 3 downstream (Wanted!, Sir Tiffy). **Deferred**: headline 314 lines is misleading — true cost is the largest evaluated; better as its own phase or paired with Wanted!. |

## Census — additional seam-clean candidates found

Smallest remaining files are mostly newer/miniquest content with
support-file or chain baggage (While Guthix Sleeps 204 and Curse of
the Empty Lord 314 are stubs into huge chains; Bear Your Soul 330 /
His Faithful Servants 359 feed Desert Treasure II; Vale Totems 585
needs its minigame files). The genuinely seam-clean extras:

| Quest | Lines | Prereqs | Seams / notes | Unlock | Verdict |
|---|---|---|---|---|---|
| Jungle Potion | 365 | Druidic Ritual (ported) | Herb search/clean hand-ins; freshness branch always false upstream. 1 QP. | 6 downstream; **gates Shilo Village** | **Pick** |
| Alfred Grimhand's Barcrawl | 595 | none | Ten bar interceptions while card held, persisted signature mask, `door:toggle` guard gate, settings auto-smash hook. 0 QP miniquest. | Gates Horror (this batch) + Scorpion Catcher | **Pick** (forced by Horror) |
| Fishing Contest | 721 | 10 Fishing | Contest fishing spots bespoke in-quest, pipe route override (`onObjectRoute` exists), garlic/Sinister Stranger. 1 QP, White Wolf Mountain tunnel. | 6 downstream | **Pick** |
| Enter the Abyss | 701 | Rune Mysteries (ported) | `teleport:landed` attribution — producer exists in Go runecrafting; Abyss gate in Go runecrafting already reads `enter_the_abyss` and refuses entry, so completion flips live content. 0 QP, small pouch + Abyssal book. | 3 downstream (Temple of the Eye, Devious Minds) + live Go lock | **Pick** |
| Merlin's Crystal | 822 | none | Crate cutscene (scenes seam), Mordred-death → Morgan spawn, Excalibur equip-gate row to add. 6 QP — best QP/line in the census. | 6 downstream; gates Heroes'/Holy Grail | **Pick** |
| Murder Mystery | 611 | none | Evidence/attribute state only. 3 QP. | 4 downstream (King's Ransom, RFD) | Reserve #1 |
| Clock Tower | 635 | none | Cog loop, lever transforms. 1 QP. | 0 downstream | Reserve (filler) |
| Tribal Totem | 493 | 21 Thieving | Combination door, trapped stairs. 1 QP. | 0 downstream | Reserve (filler) |
| Family Crest | 501 | 59 Magic/40 Mining/40 Smithing/40 Crafting | Chronozon blast-weakening (`onNpcHitModify`), gauntlet enchant service (25k re-enchant) quest-local; Witchaven lever puzzle unwired upstream. 1 QP. | 4 downstream (Legends', Defender of Varrock) | Reserve #2 |
| Heroes' Quest | 562 | Shield of Arrav + Lost City + **Merlin's Crystal (this batch)** + Dragon Slayer I (others ported), 55 QP, 53 Cooking/Fishing, 50 Mining, 25 Herblore | Gang-route state from Shield of Arrav; lava-eel spot gap upstream. | 5 downstream | Phase 86 (Merlin landing unblocks it; 55 QP gate — this batch adds 19 QP) |
| Witch's House | 1,005 | combat-level gate | Nora patrol/catch area logic, shapeshifter forms, `door:toggle`. 4 QP. | 3 downstream | Reserve #3 |
| Fight Arena | 883 | none | Arena boss chain + jail teleports; cutscenes simplified upstream. 2 QP, 12,175 Attack XP. | 1 downstream | Reserve #4 |
| Hazeel Cult | 997 | none | Side-choice attribute + `hazeel-cult:get-side` answerer needed for Tears of Guthix later. 1 QP. | 3 downstream | Reserve (pair with Tears) |
| Tears of Guthix | 444 | 43 QP, 49 Firemaking, 20 Mining/Crafting | Quest itself small, but the weekly Tears minigame/access is the real content and is not in this file's budget. | 3 downstream | Defer with minigame |
| Sea Slug | 632 | 30 Firemaking | Platform/crane scenes (`seaslug/Scenes` support), torch-lighting odds. 1 QP. | 3 downstream (Slug Menace, Rum Deal) | Reserve |
| Scorpion Catcher | 486 | Barcrawl (this batch) + 31 Prayer to reach Thormac | Cage-on-scorpion, Thormac battlestaff interface 332 post-quest service. 1 QP. | 0 downstream | Phase 86 filler (Barcrawl landing unblocks it) |
| Sheep Herder | 627 | none | Sheep herding/prodding NPC control. 4 QP. | 1 downstream (Mourning's End I) | Reserve |
| Rag and Bone Man I | 623 | none | Bone collection/vinegar; II (558) must follow. 1 QP. | 1 downstream (II) | Reserve as a pair |

## Picked batch — 12 quests, 9,759 upstream lines, 19 QP

Quests 38 → 50/193 if all land (Enter the Abyss and Barcrawl are
miniquests but counted in the 193). Content rows expected unchanged
at 75/577: every pick is a quest entry, and support behaviour
(ghasts, pouch, contest spots, mother phases) stays inside
`internal/content/quests` rather than new content plugins — flag at
close-out if any piece is registered as its own content entry.
Line budget is in line with Phase 83 (8 quests, ~9,400 upstream
lines) spread over more, smaller quests.

Justification in one line each: Jungle Potion (cheap, gates Shilo),
Monk's Friend (cheapest clean QP), Elemental Workshop I (object-only,
EW II chain), Gertrude's Cat (cheap; kitten is an item, no follower
seam needed), Fishing Contest (tunnel access, 6 downstream),
Barcrawl (forced Horror prereq, also unblocks Scorpion Catcher),
Horror from the Deep (mother fight on existing transform/hit seams),
Enter the Abyss (flips a live Go runecrafting lock), Merlin's
Crystal (6 QP, gates Heroes'/Holy Grail), Nature Spirit (gates the
Myreque chain), Plague City → Biohazard (Ardougne access chain;
Biohazard flips the live West Ardougne Teleport lock).

### Batch split (implementation order)

1. **Batch 1 — seam-clean smalls (2,636 lines):** Jungle Potion,
   Monk's Friend, Elemental Workshop I, Gertrude's Cat, Fishing
   Contest. No new seams; establishes the phase's quest files/tests.
   The one seam decision (stored-key check, below) is made here
   because EW I is its first consumer.
2. **Batch 2 — prereq pairs + live-lock flips (3,028 lines):**
   Alfred Grimhand's Barcrawl → Horror from the Deep (ordered),
   Enter the Abyss, Merlin's Crystal.
3. **Batch 3 — chains with bespoke world logic (4,095 lines):**
   Nature Spirit (ghast/bloom/pouch loop), Plague City → Biohazard
   (ordered; shared Ardougne door/gate/disguise state). Largest
   batch; if it must split, Nature Spirit slips to the end of
   batch 2 and Plague/Biohazard stand alone — no other reordering
   is safe (Biohazard reads Plague City completion for Elena
   arbitration, Horror reads Barcrawl at its start hook).

## Seams needed

No new engine system. Quest-local work plus two small decisions:

1. **Stored-key check** (`items/KeyAvailability.ownsStoredKey`,
   EW I battered key; also Shilo deferred): no Go keyring/stored-key
   equivalent found. Options: (a) answer held-or-banked only and
   name the gap (upstream behaviour when the key is on a keyring —
   content that is itself unported, so nothing in Go can put it
   there), or (b) a tiny quest-runtime helper other quests can
   reuse. Recommend (a) with the gap named in PORT_STATUS; revisit
   if a keyring lands.
2. **Pet follower** — explicitly *not* built. Gertrude's Cat
   completes with a kitten item; raising/catspeak/`pets:current`
   (queried by Construction, no Go producer) stay unported gaps,
   same shape as other fail-closed pet queries.
3. Quest-local bespoke loops, all on existing seams: ghast attacker
   + food rotting + pouch reveal (area + task + `diary:is-complete`),
   Bloom/sickle-bloom produce, Dagannoth Mother phase transform +
   weakness damage gate, contest fishing spots, Barcrawl bar
   interceptions, Plague/Biohazard door/gate claims + disguise
   checks, Monk's Friend area-spawned ladder, Merlin crate scene.
4. Registration chores per quest: metadata row, start-text,
   equipment-gate rows where upstream has them (Excalibur, elemental
   shield, beads/gas mask if gated), registry-count test updates,
   PORT_STATUS entry at close-out. Transcribe into Go tables citing
   source; no verbatim import (standing rule).

## Verification (per batch, Phase 83/84 shape)

- Unit tests per quest: start gate (prereq/skill refusals), stage
  progression, completion + reward (QP/XP/items), journal lines,
  plus the bespoke leg (ghast reveal/rotting, mother weakness gate,
  Abyss gate flip, West Ardougne Teleport lock flip, contest win,
  Barcrawl signature mask, EW I bitfield wire mapping).
- `go build ./...`, `go vet ./...`, `gofmt -l .`, CGO-free build;
  full serialized suite at phase close; race on `quests` (+ any
  package touched for gate flips, e.g. runecrafting).
- Live leg only if a server is available (VM down at plan time):
  scratch-server login + one start/complete route per batch, as in
  Phase 83 batch 3 / Phase 84. Not a blocker for landing batches.
- No deploy, no push from the implementing agent; parent
  pushes/archives (Drive archive after the phase, standing rule).

## Deferred, with the unlock this batch buys them

Phase 86 candidates in rough order: In Search of the Myreque (822,
Nature Spirit done), Shilo Village (1,773, Jungle Potion done),
Heroes' Quest (562, Merlin done; check 55 QP reachability),
Scorpion Catcher (486, Barcrawl done), The Fremennik Trials (2,139,
anchor), Recruitment Drive (2,266 true cost, pair with Wanted!),
Murder Mystery / Family Crest / Witch's House / Fight Arena
(reserves above). Huge chains (DT II, Song of the Elves, Recipe for
Disaster full, While Guthix Sleeps) stay out of scope.

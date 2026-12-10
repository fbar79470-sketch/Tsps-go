# Phase 72 — Four quests + loc-sizes tools

Dispatched 2026-12-09 (Tyler tapped "B+C — quests + loc-sizes
(approve import)" 18:41 PST). Base: b0a1f17 (Phase 71b, 7,085
tests, 60 packages). Grounding:
`~/workspace/goals/tsps-go-server-port/files/phase72-coordinator-breakdown-2026-12-09.md`
(all seams resolved there). Usage 80% at dispatch; budget
guard: if usage passes ~85% after the quests, loc-sizes slips
post-reset (reset Sat 2026-12-12 09:56 PST).

## Scope

Commit 1 — "Phase 72: Four quests (Cook's Assistant, Witch's
Potion, Druidic Ritual, Rune Mysteries) (<N> tests)":
all four quests in full on the Phase 68 runtime
(`internal/content/quests/`), following dorics.go's pattern
(variant selector, condition answers, line/action hooks,
journal, reward). No verbatim imports.

Commit 2 — "Phase 72b: loc-sizes tools (<N> tests)":
loc-sizes.json verbatim import (Tyler approved 2026-12-09;
2,214,247 B, SHA-256
8009d57ba03ffcb1305984b8e0e568538abaa41197ae0bd44016042dd3497274,
hash-pinned by test) + find_similar_locs + real sizes in
describe_object / capture_style (wallSize, sizeWarnings) /
build_house storey gaps. AgentMcp closes at 86/86.

Out of scope: diaries, SideJournalDefaults, Bones to Peaches
listener, BottomlessMilkBucket port (hooks only), any other
import.

## Verified ids (cache probe 2026-12-09 + TS identifiers)

NPCs: Cook 4626 (COOK_7), Hetty 4619, Kaqemeex 5045,
Sanfew 5044, Duke Horacio 815, Sedridor 5034/11432/11433,
Aubury 2886/11434/11435, rats 1020/1021/1022/2492/2513/2854/
2855/4610–4618 + 6224–6229.
Items: bucket of milk 1927, egg 1944, pot of flour 1933,
pot 1931, bucket 1925, cake 1891, eye of newt 221, rat's
tail 300, onion 1957, burnt meat 2146, raw beef 2132, raw
rat meat 2134, raw bear meat 2136, raw chicken 2138,
enchanted beef 522, enchanted rat 523, enchanted bear 524,
enchanted chicken 525, air talisman 1438, research package
290, research notes 291.
Objects: cooking range 114, Hetty's cauldron 2024
(Drink-from), Cauldron of Thunder 2142.

## Gate facts (read in code 2026-12-09)

- Lumbridge range: cooking/cookers.go:780 refuses unless
  quest:is-complete `cooks_assistant` answers complete
  (message lumbridgeRangeMessage). Registering the quest
  flips it.
- Herblore: herblore.go:311 canUseHerblore — an UNANSWERED
  quest:is-complete passes (questCompleted returns true), so
  Herblore is usable today; registering `druidic_ritual`
  makes incomplete players refused. (The breakdown's
  "refuses everyone today" is wrong; code comment wins.)
- Aubury essence teleport: runecrafting.go:1430 + dialogue
  steps 1665–1671 gate on stage attr
  `quest.rune_mysteries.stage` >= 6 — the runtime writes the
  same attribute for key `rune_mysteries`. Runecrafting also
  answers quest:is-complete/get-stage for rune_mysteries
  from the same attribute; both answerers agree by
  construction, so no runecrafting change.

## Quest specs (upstream, read 2026-12-09)

### Cook's Assistant (247 lines)
Varp 29, stages 1/2, 1 QP, jingle 152, scroll cake 1891,
300 Cooking XP. Delivered-ingredients bitmask attr
`cooks-assistant:delivered-ingredients` (persisted, bits in
REQUIRED_ITEMS order: milk, egg, flour). carries/takeOne
inventory-only + emit `bottomless-milk:holds` /
`bottomless-milk:spend` for milk (request {player, type,
holds/spent}). Variants (page to confirm): starting-off /
talking-to-the-cook-again /
standard-dialogue-after-cook-s-assistant. Conditions: empty
pot/bucket ±, already has/doesn't have the necessary items,
has not obtained anything yet, hasn't handed in at least one
item, has (not) brought all the ingredients, has the
ingredients (any-or-all-delivered), F2P/members world.
Start: hook `quest:cook-s-assistant:start` → pendingStart;
line "Yes, I'll help you." → after: stage 1 + start message.
Hand-over lines "Here's a bucket of milk." / "Here's a pot
of flour." / "Here's a fresh egg." → skip when delivered or
not carried, else after: deliverIngredient. Line "Maybe,
but I won't be holding my breath." → after: complete when
stage 1 and all delivered. Action qPWhXs (stage 1, has all):
box items [flour, milk], after: deliver all. Action UxCH5X:
missing-list statement text ("You still need to get:<br>…"
in milk/flour/egg order, capitalized labels). Login:
refreshQuestList (runtime already refreshes on login flow;
TS handleLogin is redundant with runtime's — check).

### Witch's Potion (249 lines)
Varp 67, stages 1/2/3, 1 QP, jingle 154, scroll eye of
newt 221, 325 Magic XP. Pages "Witch's Potion" / "Hetty";
variants per stage + held count (none/some/all) +
before-drinking + complete. Conditions: "if the player
only has …" prose → mentioned-set == held-set (keywords:
rat's tail/rats tail, burnt meat, onion, eye of newt).
Start hook `quest:witch-s-potion:start` → accepted; line
prefix "You need an eye of newt, a rat's tail, an onion..."
before: stage 1 + message. Hand-in action Q5Eb7j: statement
box when all held, else handled+end. Line "Ok, now drink
from the cauldron." before: consume 4 items, stage 2.
Cauldron (2024) click: stage 2 → transcript
acquiring-the-items-drinking-from-the-cauldron; else plain
player line "As nice as that looks, I think I'll give it a
miss for now." Cauldron actions: oLsPKg → statement box;
OpbvIv at stage 2 → complete (handled+end). Rat death:
stage 1–2, rat id set, no tail carried → drop rat's tail at
rat location for killer.

### Druidic Ritual (222 lines, members)
Varp 80, stages 1/2/3/4, 4 QP, default jingle, 250
Herblore XP, otherRewards "Access to the Herblore skill".
Page "Druidic Ritual". Kaqemeex variants: starting-the-quest
/ ...-talking-to-kaqemeex-again / finishing-up /
after-druidic-ritual. Sanfew: talking-to-sanfew (stage 1),
gathering-the-ingredients (stage 2), after-druidic-ritual
(stage 3 unless One Small Favour needs him — OSF unported,
so the guard is inert; port the guard shape via
questByKey("one_small_favour") for TS parity), complete →
nil (post-quest Sanfew owned elsewhere). Conditions
(Sanfew): doesn't/does have all four meats; raw
chicken/beef/rat meat/bear meat held. Start hook
`quest:druidic-ritual:start` → stage 1 immediately (no
pending). Line "Ok, I'll do that then." (Sanfew, page
Druidic Ritual, stage 1) → stage 2. Condition step zWTpyU
chosen + all meats → consume 4, stage 3. Action 0QWHJ-
(Kaqemeex, stage >= 3, not complete) → complete. Item on
Cauldron of Thunder (2142): raw→enchanted map; stage != 2 →
"You have no reason to dip that in the cauldron." handled;
stage 2 → swap + message, handled.

### Rune Mysteries (506 lines)
Varp 63, stages 1–6, 1 QP, jingle 154, reward air talisman
1438 ("An Air Talisman"), otherRewards "Rune Essence Mine
Access", 500 Runecraft XP (withheld-aware: TS
grantRunecraftExperience checks options.experience === false
→ Go OnReward must check opts.Experience). Attrs (all
persisted): rune-mysteries:talisman-received,
:doubted-sedridor, :package-issued, :notes-issued,
:notes-delivered. Talisman varbit 13720 sent on login
(received || started). Three NPC groups (Duke 815;
Sedridor 5034/11432/11433; Aubury 2886/11434/11435).
Variant logic per stage + carried items + attrs (see TS
selectVariant). Temple of the Eye Sedridor guard: attr
quest.temple_of_the_eye.stage in [60,130) → nil variant
(ToTE unported; port the guard shape). Duke defers (nil)
at stage >= 2 and complete. Conditions: talisman/package/
notes lost/does-not-have/has (stage-gated), without/while
doubting. Start hook `quest:rune-mysteries:start` →
pendingStart; line "Sure, no problem." → stage 1 (TS sends
no start message here — check: handleLine sets stage only;
the start message… TS RuneMysteries sends none; Doric's
sends one. Port TS as-is). Choice "No,…Sedridor" →
doubted=1. Lines: "Yes, certainly." (Sedridor, stage 2→3);
"Here, take these notes back to Sedridor." prefix (Aubury,
before: stage 4→5); "I'd love a cup of tea." → message +
anim 829 + sound 2401. Actions: 3lxHRr box talisman;
EpfUcz/134Rji/5g64gx restart transcript at tail anchors
DvfTKd/44bs50 (5g64gx → single message step INsogy);
G8M8tV give talisman (stage 1, not carried; full → message
+ end; sets talisman attr + varbit); iRfiOS Duke replace
talisman; DvfTKd/5_dl0N hand talisman → stage 2;
Lq9FZ3/K0zo47 box + sound 142; FAcf6y box package;
-N0E2K/UDdwCx/786vQx give package (stage 2–3; full →
message; sets package attr; stage→3); 44bs50 hand package
→ stage 4; INsogy/3o9zfG/5g64gx give notes (stage 4–5, not
delivered; full → message; sets notes attr; stage→5);
XMgO9a take notes → delivered=1; 3-8qg3 → complete when
stage 5 + delivered (handled, transcript stays open).

## Open seam questions (research dispatched)

PHASE72_TRANSCRIPTS.md + PHASE72_SEAMS.md (children):
transcript pages/variants/step ids/condition prose; Go
npc-dialogue:hook / :choice / :condition(stepId) events;
line Skip/After; action Text override; transcript
resume-at-step (tailAfter); plain startDialogue equivalent;
OnNpcDeath; OnItemOnObject; object first-click; members
world; ground-item drop; sound sender.

## Verification plan

- go build/vet/gofmt/CGO_ENABLED=0; one serialized verbose
  suite counted from the log per commit; full race run
  (re-run in full if interrupted).
- Live legs (AgentMcp, /home/hatch/smoke72/, game 47173,
  MCP 49700): per quest start → relogin stage → hand-in →
  scroll + QP/XP; gates: range refuse→work, Herblore
  refuse→work, Aubury refuse→teleport; loc-sizes legs;
  regression login_observe + Doric's. Fresh server per leg,
  RESULT lines saved. Spawn drain ~124 s — wait for it.

## Progress log

- 2026-12-09 ~18:45 PST: breakdown + 4 upstream quests +
  runtime/dorics read; ids probed (probe deleted); gates
  read; loc-sizes hash verified
  (8009d57b…7274, 2,214,247 B). Research children
  dispatched (transcripts, seams).
- 2026-12-09 ~18:54 PST: research complete. Transcripts:
  all 4 start hooks + all 26 step ids verified present;
  Cook's complete variant lives on page "Cook (Lumbridge)";
  Druidic after-variants on "Kaqemeex"/"Sanfew" pages.
  Seams: zero engine changes needed; two quests-package
  additions (startTranscriptSelect with DefinitionID fix;
  SetMembersWorld). Start sentences already transcribed
  for Cook's/Rune Mysteries/Witch's (Druidic journal-
  derived). Implementation: cooks.go, witchs.go,
  druidic.go, runemysteries.go + tests; quests package
  green; herblore/cooking/runecrafting packages green.
  Object probe: range 114 "Cooking range"/Cook; cauldron
  2024 "Cauldron"/Drink-from; Cauldron of Thunder 2142
  (no actions). smoke72 harness written (legs cooks,
  witchs, druidic, rune, regression; locsizes after
  commit 2). Cooks leg running.
- 2026-12-09 ~19:10 PST: cooks leg PASS (11 checks, 0
  failures; first run's single failure was harness
  message-drain, fixed). Commit 2 code written ahead of
  commit 1's suite/race (will stage separately):
  loc-sizes.json copied (SHA-256 re-verified
  8009d57b…7274), sizes.go (ParseLocSizes/SizeOf/
  SizesOf/difference + find_similar_locs),
  Seams.LocSizes + wiring (AGENT_MCP_LOC_SIZES_FILE
  override), describe_object sizes, capture_style
  wallSize/sizeWarnings, build_house real gaps,
  inventory 86. agentmcp + quests packages green.
  locsizes live leg written. witchs leg running.
- 2026-12-09 ~20:50 PST: all live legs PASS —
  cooks 11/11, witchs 14/14 (rat-tail drop live on
  rat 2854; 1020-1022 carry no Attack action in the
  cache defs), druidic 21/21 (Cauldron of Thunder
  2893,9831; harness plane fixes), rune 28/28,
  regression 11/11, locsizes 12/12. ENGINE FIX the
  rune leg exposed: ResolveTranscript now leads
  the index lookup with the morph-resolved
  DefinitionID — Sedridor 5034 / Aubury 2886 are
  varp-63 morph placeholders indexed under
  11432/11434; before the fix Talk-to fell back
  to the standard-before variant (regression test
  TestResolveTranscriptMorphDefinitionIndex).
  Commit 2 stashed (phase72b-wip) for the commit-1
  suite/race; commit-1 build/vet/gofmt/CGO clean.

## Completion (2026-12-09)

Scope landed in two local commits (parent pushes +
archives):

- Commit 1 `ac943c2` — "Phase 72: Four quests
  (Cook's Assistant, Witch's Potion, Druidic
  Ritual, Rune Mysteries) (7107 tests)".
  Serialized suite: 7,107 tests (5,786 top-level
  + 1,321 subtests), 60 packages, 0 failures
  (~/workspace/phase72-suite1.log; first run
  restart-interrupted at 38/60 packages and
  re-run in full). Race: clean 60/60, no data
  races (~/workspace/phase72-race1.log).
  build/vet/gofmt/CGO_ENABLED=0 clean.
- Commit 2 — "Phase 72b: loc-sizes tools (7114
  tests)". Serialized suite: 7,114 tests (5,793
  + 1,321), 60 packages, 0 failures
  (~/workspace/phase72-suite2.log). Race: clean
  60/60 (~/workspace/phase72-race2.log).
  build/vet/gofmt/CGO_ENABLED=0 clean.
  loc-sizes.json: 2,214,247 B, SHA-256
  8009d57ba03ffcb1305984b8e0e568538abaa41197ae0bd44016042dd3497274
  (verified before copy, hash-pinned by test).

Live legs (AgentMcp, /home/hatch/smoke72/, fresh
server per leg; RESULT lines in
smoke72-<leg>-run1.log):

- cooks PASS — 11 checks, 0 failures (range
  refuses before, accepts after; stage persists
  across relogin; QP/XP land).
- witchs PASS — 14 checks, 0 failures (rat-tail
  drop live on rat 2854 with set_npc_hitpoints;
  cauldron drink completes).
- druidic PASS — 21 checks, 0 failures
  (Herblore refuses before, Clean works after;
  four dips at Cauldron of Thunder 2893,9831).
- rune PASS — 28 checks, 0 failures (Aubury
  teleport refused before, lands at the essence
  mine after; talisman persists across relogin).
- regression PASS — 11 checks, 0 failures
  (login_observe + Doric's Quest end-to-end).
- locsizes PASS — 12 checks, 0 failures (86
  tools, find_similar_locs real matches + error
  strings, describe_object sizes, capture_style
  wallSize, build_house wall gap 30 from a
  240-tall wall via describe_tile height).

Engine fix (commit 1): ResolveTranscript leads
the dialogue index lookup with the
morph-resolved DefinitionID. Sedridor 5034 and
Aubury 2886 are varp-63 morph placeholders
indexed under 11432/11434; before the fix,
Talk-to fell back to the standard-before
variant and Rune Mysteries could not progress
past stage 1 live. Regression test:
TestResolveTranscriptMorphDefinitionIndex.

Residuals (PORT_STATUS gap 56): BottomlessMilk-
Bucket unported (hooks emitted, unanswered);
One Small Favour / Temple of the Eye guards
ported in shape, quests unported; dialogue
recovery/partial paths unit-covered only
(Cook's partial hand-overs, Witch's some/none
variants, Druidic dip refusal, Rune Mysteries
lost-item/full-inventory/doubted/tea paths,
withheld-XP reward); morph NPCs beyond
Sedridor/Aubury not individually live-driven.
Content rows stay 57 of 577. AgentMcp 86/86
(QuestHelper's 3 tools remain excluded).

# Phase 68 plan — quest foundation + Doric's Quest

Status: IN PROGRESS (2026-12-07). Parent HEAD `57b2144`
(Phase 67 immunities import, 6,841 tests, 55 packages).
Tyler picked this phase 2026-12-07 ("A — Quest foundation
+ Doric's Quest"). Dispatch packet:
`~/workspace/goals/tsps-go-server-port/files/phase68-dispatch-packet-2026-12-07.md`.
Background: `QUEST_SURVEY.md` (Phase 25) and the quest-gate
census (`quest-gate-census-2026-12-06.md`): 117 fail-closed
quest references across 18 content areas (is-complete
77/35 files, is-started 22/9, get-stage 18/9), plus 50
separate diary references.

## 1. Scope

Port the quest runtime and exactly one quest, Doric's
Quest, so the three quest query answerers
(`quest:is-complete`, `quest:is-started`,
`quest:get-stage`) answer from live quest state and the
117 fail-closed references start resolving. Unported
quests keep failing closed (unanswered), exactly as an
unregistered quest does upstream.

Upstream sources (commit bfd81e3, read-only):

- `plugins/quests/QuestRuntime.js` (1,007 lines): quest
  registry + handle, `complete()` reward flow, quest list
  399 + header stats, journal 119, overview 782, completed
  scroll 153, `startTranscript`, the three answerers, the
  `npc-dialogue:shop` quest-shop picker, login varp/list
  flow.
- `plugins/quests/QuestList.QuestRuntime.js` (50 lines):
  cache DB table 0 metadata (219 rows at rev 242,
  probe-verified 2026-12-07; Doric's Quest is row id 11,
  endstate 100, questpoints_override 1, startcoord
  48369018, mapelement 726).
- `plugins/quests/Quests.plugin.js` (156 lines):
  registration mechanics only (widgets + quest
  registration; the 193-quest list arrives one quest per
  phase).
- `plugins/quests/quests/DoricsQuest.Quest.js` (188
  lines): varp 31, started 10, complete 100, 1 QP, jingle
  154, scroll item Steel pickaxe 1269; hand-in 6 clay
  (434) / 4 copper ore (436) / 2 iron ore (440); reward
  180 coins + 1,300 Mining XP; anvil gate via
  `smithing:anvil-access` + object handlers; dialogue
  variant/condition/line/action/menu hooks over the
  already-imported `npc-dialogues.json` (pages
  "Doric's Quest" 5 variants + "Doric", step ids
  wEuzw0/M4gVPX/NpBbL9/n6fQmN/UgCEfK present, Doric 3893
  spawns at 2952,3451 — all verified 2026-12-07).
- `plugins/quests/QuestCommand.plugin.js` (85 lines):
  `::quest` admin test aid (engine tooling, no content
  row).
- `plugins/quests/data/quest-start-text.json` (6,312 B,
  47 entries): transcribed into Go source with citation +
  round-trip test (normal methodology, not a verbatim
  import).

### 1.6 Scope boundary

IN: the runtime above; Doric's Quest in full; the shared
quest query types in `internal/game` and the emitter
migration (§2.1); the smithing anvil-access `Handled`
propagation (§2.4); the npcdrops Legends'-Quest emit
wiring (§2.5); session world-map senders for Show-on-Map
(§2.6); `::quest`.

OUT (stated plainly, recorded in gap 51):

- The other 192 quests. A second quest is a scope change
  for Tyler, not a freebie.
- Diaries: the 50 `diary:*` references stay unanswered;
  Tan Leather keeps refusing until a diary slice lands.
- `SideJournalDefaults.plugin.js` (side-journal tab
  mounting: 399/712/259 into 629:43, tab clicks, restore).
  The runtime sends login varps + header stats, refreshes
  list flags on stage change, answers row actions, and
  listens for `quest:list-refresh` (nothing emits it yet),
  but the quest tab does not open 399 in real play until
  SideJournalDefaults lands. Legs verify 399 at packet
  level (interface-action dispatch has no mount/flags
  gate — verified in `EmitInterfaceActionClick`).
- Books 392/680 (openBook/openIndexedBook), the
  `startDialogue` step runner (Doric's does not use it),
  ChatheadAnimations, quest-gated Equipment/Shops gates,
  SirTiffy, QuestCape, QuestHelper, quest locks/scenes,
  Watchtower ground items.
- `npc-drops:quest-item` answering: upstream quest
  plugins answer it per-quest (e.g. Recipe for Disaster
  hands out the dragon token); the runtime does not.
  Go's `QuestVerdictFunc` seam stays nil until a ported
  quest needs it.

## 2. Design

### 2.1 Shared quest query types (game) + emitter migration

Today every content area defines its own request struct
for the same three events, plus construction emits a
`map[string]any` (the TS shape). The runtime answers ONE
typed shape per event plus the map shape:

- `game.QuestStateRequest{Player, Key, Started, Complete,
  Answered}` — `quest:is-complete` / `quest:is-started`.
- `game.QuestStageRequest{Player, Key, Stage, Answered}`
  — `quest:get-stage`.
- `game.QuestStageChangedEvent{Player, Key, Stage}` —
  `quest:stage-changed`.
- `game.QuestCompletedEvent{Player, Key}` —
  `quest:completed`.

Unknown quest → leave `Answered` false (TS semantics:
tri-state readers apply their own unanswered reading;
plain-bool readers fail closed). King's Ransom stays
unanswered until ported, so Chivalry/Piety remain
fail-open exactly as upstream (gap 47(b)); the runtime
never sends varbit 3909 itself — prayerunlocks owns it,
driven by `quest:stage-changed` when King's Ransom lands.

Migration (aliases where field sets match, small edits
where they do not; no unkeyed literals exist — verified):

- Alias: fletching/cooking/lunar/thieving
  `QuestStateRequest`, thieving `QuestStageRequest`,
  prayerunlocks `QuestStageChangedEvent` (gains Stage;
  handler reads Key only).
- Replace: prayerunlocks `QuestCompleteQuery` (tri-state
  fields map onto Answered+Complete), slayer
  `questStateQuery` Value→Started/Complete at 2 sites,
  smithing `questStateRequest`, herblore/farming/
  runecrafting/hunter/sailing unexported request types,
  crafting `QuestStageRequest` (field `Quest`→`Key`),
  agility `QuestRequest` (*bool pointers → Answered+bool
  reads), arceuus + cmd/server combatwiring off
  `game.QuestCompleteRequest` (deleted after; one arceuus
  test asserts the old type — updated).
- Sailing's `questCompletedEvent` consumer asserts the
  game type (its map-payload case is dropped if no test
  needs it; checked at migration time).
- Construction's map payload stays; the answerer answers
  `map[string]any` with player/key/complete/started/stage
  keys (TS answerer shape).

### 2.2 Package layout

`internal/content/quests/` — one plugin ("Quests",
mirroring Quests.plugin.js), registered by blank import
in `cmd/server/pluginwiring.go`; cache metadata + NPC
name resolver installed by `cmd/server/questwiring.go`
before hub Load (the installXTables precedent). Files:

- `quests.go` — plugin value, Register (widgets +
  Doric's), attribute registration.
- `runtime.go` — registry, handle (getStage/setStage/
  isStarted/isComplete/complete/giveReward), answerers,
  login flow, `startTranscript` analogue (emits
  `npc-dialogue:start` with `*game.StartNamedRequest`).
- `widgets.go` — quest list flags + header stats, row
  actions, journal 119, overview 782, Show-on-Map,
  completed scroll 153 (deferred via `api.GetTaskManager`
  countdown polling chatbox state, TS order).
- `metadata.go` — DB table 0 model + seam
  (`SetMetadata`), name normalization, row lookup,
  native-quest index (parent_quest walk).
- `starttext.go` — quest-start-text transcription.
- `command.go` — `::quest` (ADMINISTRATOR).
- `dorics.go` — Doric's Quest content.

Metadata seam: cmd/server builds rows from
`CacheDefinitions.GetDbTableRows(0)` with columns resolved
by name (`GetDbColumn`). Nil metadata (NoCache mode):
queries still answer; list flags + header stats are
skipped (documented degradation; no existing test asserts
quest header varbits). The runtime resolves seams at call
time (Phase 50 lesson), never snapshots nil at Load.

Sender access: the package defines a `questSender`
interface asserted on `player.Session` (SendString,
SendInterfaceFlagsRange, SendItemOnInterfaces,
SendInterfaceScriptWithArgs, SendSubInterface,
CloseSubInterface, SendInterface, SendInterfaceRemoval,
SendJingle, SendVarp/GetVarp, SendVarbit, ToggleWorldMap,
IsWorldMapOpen), following the prayer/session precedent.
Tests use a fake session embedding `game.SessionPort`.

Quest state: stage attribute `quest.<key>.stage`
(persisted, default 0), `quest.points` (persisted,
default 0), `quest.experience-withheld` (persisted
`[]any` of strings; read normalizes `[]any`/`[]string` —
persist validation accepts non-byte slices, verified).
`complete()` in TS order: guard → withheld bookkeeping →
setStage(completion) (attr + varp/varbit send +
`quest:stage-changed` + list refresh) → QP add + varp
101 → onReward → reward item (forceAdd: fill then floor
overflow via `game.Hooks.DropGroundItem`, thieving
precedent) → jingle → announce message → deferred scroll
→ `quest:completed`.

Login flow (TS order): OnPlayerLogin → hold list +
header stats + sendQuestVarps; `player:bootstrap-complete`
(payload `*game.Player`) → sendQuestVarps again +
sendQuestList(true) if held; OnPlayerLogout → release
hold. Bots skipped (`player.IsBot`, the forPlayers
wrapper). F2P/members: Doric's is F2P; the plugin loads
on both world types (members gating arrives with members
quests).

### 2.3 Doric's Quest

Def: key `dorics_quest`, varp 31, started 10, complete
100, QP 1, jingle 154, scrollItemId 1269, reward label
"Use of Doric's anvils", xpRewards [{Mining(14), 1300}].
Reward (onReward): 180 coins + 1,300 Mining XP.

Hooks (all TS-faithful): variant selector (Doric 3893
only; complete → {Doric, after-doric-s-quest}; started →
returning-with-all-the-materials /
talking-to-doric-without-all-of-the-materials; else
starting-off); condition answers (materials exact/any,
Mining < 15 via `SkillManager.CurrentLevel`); line hook
("Clay is what I use more than anything" → Before: full
inventory refuses via `Inventory.Full()` with no start
commit, else setStage(10) + start message + Bronze
pickaxe 1265); action hooks (UgCEfK statement box;
hand-in messages NpBbL9/n6fQmN → item box + anims
3071/3072 with Doric world-scan fallback within 8 tiles;
hand-in actions wEuzw0/M4gVPX → consume materials +
complete); menu hook (Mining < 15 warning on "Start
Doric's Quest"); smithy gate (`smithing:anvil-access` +
OnObjectInteractionNamed "Anvil"{Smith} /
"Doric's Whetstone"{Use} → deny + transcript until
complete, fall through after).

### 2.4 Smithing anvil-access Handled propagation

Smithing's `anvilAccessRequest` is unexported and carries
no Handled bit, so a denied "Smith" click falls through
to the default object handling after Doric's transcript
plays. Export `smithing.AnvilAccessRequest`, add
`Handled bool`; `smith()` propagates `event.Handled =
true` when the denier handled (mirrors TS's single event
object). The bar-on-anvil path already claims
unconditionally. Exactly one transcript plays regardless
of registration order (claim stops fallthrough).

### 2.5 npcdrops Legends'-Quest wiring

`Roller.LegendsQuestComplete func() bool` cannot answer
per-killer. `legendsComplete(ctx)` now emits
`quest:is-complete` with the TS map payload
`{player, key: "legends_quest", complete: false}` via
`ctx.Emit` when a killer is present, falling back to the
seam for roller-only use. Unanswered (Legends' Quest
unported) → false, unchanged behavior.

### 2.6 Session world-map senders

Add `ToggleWorldMap` / `IsWorldMapOpen` /
`SendWorldMapPosition` to `internal/session`
(PacketSender.ts:1635-1659; group 595, target
(161<<16)|18, script 1749, packWorldMapCoord
(level<<28)|((x&0x3fff)<<14)|(y&0x3fff)). Show-on-Map
sends script 3331 on (595<<16)|3 with startcoord +
mapelement. SideJournalDefaults will reuse these.

## 3. Work items (in order)

1. game: shared quest types; migrate emitters
   package-by-package; delete `game.QuestCompleteRequest`.
   Affected package tests green as I go.
2. smithing: `AnvilAccessRequest` export + Handled
   propagation.
3. npcdrops: legends emit wiring.
4. session: world-map senders.
5. quests package: metadata model + seam, runtime,
   widgets, answerers, `::quest`, Doric's Quest.
6. cmd/server: blank import + `questwiring.go`
   (metadata from cache, NPC name resolver).
7. Unit tests: runtime (stage thresholds, complete()
   order/idempotency/options, answerers incl.
   unknown-quest unanswered + fuzzy name + map payload,
   header-stat counts, rewardLines, journalText,
   startSentence), metadata (normalize, parent walk),
   Doric's (variant/condition matrix, hand-in, smithy
   claim/deny/fallthrough), start-text round-trip,
   real-cache metadata test (seed cache, skip-if-absent
   pattern).
8. Full suite → fix → race → gofmt.
9. smoke68 live legs (§4).
10. PORT_STATUS.md: gap 51 + content row 53 (Doric's
    Quest; runtime is engine) + phase-68 paragraph; plan
    §7. Restore barracuda fixture. Commit.

## 4. Live legs (smoke68, port 47168, fresh server per leg)

Harness cloned from smoke67 (real 30,827 spawns, seed
cache, ~150s drain waits where late NPCs matter; Doric
is an early spawn but legs still wait for spawn drain
before talking). Materials via `::item` (admin, Phase 38
precedent — noted in the leg log).

- start: talk to Doric → start menu (Mining<15 warning
  leg variant: fresh account Mining 1 → warning shows) →
  stage 10, varp 31=10, start message, Bronze pickaxe
  received. Full-inventory refusal: fill inventory first
  → full message, stage stays 0, no pickaxe.
- relogin: stage 10 persists (varp 31 resent, `::quest`
  describes stage 10), journal 119 via row op2 shows
  started lines with struck materials as carried.
- anvil: pre-completion "Smith" on Doric's anvil 2031 →
  refusal transcript plays, no smithing interface;
  whetstone 10641 "Use" → whetstone refusal variant;
  a non-Doric anvil still opens smithing (fallthrough
  control).
- handin: give 6 clay/4 copper/2 iron → returning
  variant → hand-in consumes exactly, completion:
  varp 31=100, varp 101=1, jingle 154, scroll 153
  packets (title/name/Steel pickaxe/points lines), 180
  coins, Mining XP 1300 in save; post-completion anvil
  opens smithing interface; talk → after-doric-s-quest.
- list: login header stats (varbit 6347=0 before, =1
  after; 11877 = main-quest count from table 0; 1782 =
  QP total); row op1 pre-start → overview 782 packets;
  row op2 post-completion → journal 119 struck lines +
  QUEST COMPLETE; op3 → world map script 3331.
- regression: goblin kill (combat + drops unaffected),
  `::quest dorics_quest` describe/reset round-trip on a
  scratch account.

## 5. Verification bar

- `go build ./...`, `go vet ./...`, `gofmt -l .` clean,
  CGO_ENABLED=0 build.
- Suite: `go test -v -p 1` to a log under ~/workspace/,
  counted FROM THE LOG (top-level `^--- PASS`, subtests
  indented four spaces). No temp probe tests alive at
  count time.
- Race: `go test -race -p 1 -timeout 60m`,
  GOTMPDIR=/home/hatch/.gotmp.
- Live legs §4 all pass with check counts.
- Commit: "Phase 68: quest foundation + Doric's Quest
  (<N> tests)"; barracuda fixture restored; tree clean
  except parked GATEWAY_SURVEY.md (excluded).

## 6. Residuals preview (gap 51)

- (a) SideJournalDefaults unported: quest tab does not
  open 399 in real play; `quest:list-refresh` has no
  emitter; character summary 712 + diary tab 259 also
  wait on it.
- (b) Diaries: 50 references stay closed; Tan Leather
  refuses.
- (c) Unported quests fail closed (117 references now
  answer only for Doric's Quest state; King's Ransom
  fail-open preserved, varbit 3909 untouched).
- (d) Books, startDialogue runner, ChatheadAnimations,
  Equipment/Shops gates, QuestCape/Helper deferred.
- (e) `npc-drops:quest-item` unanswered until a ported
  quest answers it.
- (f) NoCache mode: metadata reads as an empty table;
  header stats still send (varp 101 = saved QP, varbit
  totals zero), row flags + row actions skip.

## 7. Completion

Landed 2026-12-07. Suite: 6,872 tests (5,551
top-level + 1,321 subtests, counted from
~/workspace/phase68-suite.log), 56 packages, 0
failures; gofmt/vet/CGO_ENABLED=0 clean. Race: clean (56/56 ok, 0 DATA RACE;
one restart-interrupted run re-run in full). Live: smoke68 7/7 legs, 52 checks
(start 6, fullinv 3, relogin 7, anvil 4, handin
14, list 13, regression 5); materials via ::item
(owner rights). Content rows 53 of 577.

What shipped, per §3: the runtime (registration,
stages, completion + scroll, shop picker), metadata
from cache DB table 0 (219 rows; 187 main, 346 QP),
list 399 / journal 119 / overview 782 / map mark,
the three answerers on shared game types (117
references answer; unported quests fail closed;
King's Ransom fail-open preserved), Doric's Quest
in full, `::quest`. Start-text: 45 entries
transcribed with round-trip test (no verbatim
import; no data/ changes).

Live-found engine bug, fixed in-phase:
`player:bootstrap-complete` was never emitted in
Go, so the login hold never released; the emit now
runs via LoginDeps.OnBootstrapComplete after the
bootstrap packets (session playerbind + cmd/server
wiring; Sailing's handler on the event is live
again, idempotent). Harness-side fixes along the
way: statement/item-box continues, sub-interface
open signals, cache-probed loc coordinates
(anvils (2950,3451-2), whetstone (2953,3451),
Varrock (3188,3424)).

Residuals: gap 51 in PORT_STATUS.md (SideJournal
unported so flags send on first refresh, not at
login; diaries' 50 refs closed, Tan Leather
refuses; 192 quests unported; books/startDialogue/
QuestCape deferred; npc-drops:quest-item
unanswered; NoCache header zeros; boat-tile map
nuance). Skipped live (unit-covered): after-quest
dialogue variant, wiki OP4/5.

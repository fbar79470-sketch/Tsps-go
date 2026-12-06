# Phase 64: Prayer cluster — plan

Base: `719f360` (Phase 63 Arceuus, 6,501 tests, 48 packages).
Step 2 of Tyler's order A (picked 2026-12-05): the five Prayer-related
entry plugins — BoneAltars, BarbarianPyres, Ectofuntus, RalosRise,
PrayerUnlocks — 2,203 upstream lines. Content rows 43–47 of 577.
Closes PORT_STATUS gap 35(a)–(d) and gap 36's BarbarianPyres.

## 1. Grounding

Surveyed 2026-12-05 by five parallel read-only workers (one per entry);
findings below are theirs, cited to upstream (`~/tsps-bfd81e3`, HEAD
bfd81e3) and Go sources. Two premise corrections from the survey:

- **BarbarianPyres has no Prayer XP, shades, or blessed axes.** Those
  belong to Shades of Mort'ton (`Pyres.ShadesOfMortton.js`, 307 lines),
  a separate entry tied to that quest/minigame — out of scope. Pyres
  grant Crafting + Firemaking XP only, have no data files and no quest
  gate.
- **Ectofuntus and RalosRise have no quest gates upstream.** The
  "Ghost Disciples stage gates" and "Children of the Sun" gates do not
  exist in the plugins; Ectofuntus gates on ghostspeak equipment + the
  Morytania diary (fail-closed), RalosRise on Prayer levels only.
- **The Ralos exposed altar blesses bones and wine, not ashes.**
  Ashes are scatter-only (Phase 52, done); RalosRise touches ashes
  nowhere.

### 1.1 BoneAltars (`BoneAltars.plugin.js` 239 + `bone-altars.json` 23)

One data altar: the Western Chaos Altar (2947, 3820, 0), loc gameval
`chaosaltar`, xpScale 3.5, spareChance 0.5 ("The Dark Lord spares your
sacrifice but still rewards you for your efforts."). Match is strict
id + tile (BA:50–53). Offering loop: immediate offering, repeats every
4 ticks (`intervalTicks`), one offering per world cycle across
re-clicks, bones taken from the top-left slot of that kind, XP before
animation, seq `human_bone_sacrifice`, spotanim `poh_bone_sacrifice`,
sound 958, graphic on the footprint tile nearest the player. Spare
rolls: altar chance first, then Zealot's robes (0.0125/worn piece,
silent keep). Consumes `prayer:bone` (Go answerer exists,
`prayer/bury.go:85`). Two contracts: `bone-altars:offer` (producer →
BoneAltars; Construction's house altars are the producer — Go's current
emit at `construction/altars.go:575` snapshots multiplier/lit/message
at click time and must be rewritten to a typed request with a per-bone
blessing closure) and `bone-altars:offering` (BoneAltars → content;
no Go answerer — Golden God league relic unported — fails closed).
Equipment-effects set text 27 registered (no Go producer yet). No
quest/diary gates. `members: true`.

### 1.2 BarbarianPyres (`firemaking/BarbarianPyres.plugin.js` 266)

Cache-placed "Pyre site" 25286 around Otto's Grotto lake (fixture tile
2503,3498). State machine 25286 → 25265 (boat) → 25266 (boat+bones) →
25267 (lit) → 25293 (floating) → 25286, tile-keyed per-player state.
Build: Construct action or log-on-site; axe rule is name-based (ends
"axe", exclusions pickaxe/battleaxe/thrownaxe/halberd), no Woodcutting
gate. 14-row PYRE_LOGS table (craft/firemaking levels + XP, differs
from Go's lighting rows — own transcription). Only chewed (11338) /
mangled (11337) bones; **no Prayer XP**. Light with tinderbox 590 or a
firemaking bow; raw Firemaking XP (no Pyromancer query upstream);
6-tick two-step task; mangled bones spawn ferocious barbarian spirit
NPC 5566 (owner, wander 0, 300-tick lifetime). Emits
`barbarian-pyre:built {player, logsId, bonesId}` for magic+chewed
(Kandarin diary consumer; no Go diary package — emit anyway). No quest
gate; `members: true`. Go gaps: no `Api.RemoveNpc` seam; NPC 5566 has
no row in `npc-combat-defs.json` (defaults apply — the
monsters-complete.json import Tyler approved 2026-12-05 22:43 PST is
queued as its own phase after this one and is the fix path).

### 1.3 Ectofuntus (747: entry 25 + Common 144, Grinder 205, Slime 42, Worship 91, Disciples 102, Ectophial 138)

Persisted attrs `ectofuntus:tokens`, `ectofuntus:grinder-status`,
`ectofuntus:grinder-bone`; token display varbits (base/more split,
cap 255 shown / 1000 unclaimed); grinder status varbit. Grinder: load
→ wind → fill stage machine on level 1 at (3660/3659/3658, 3524),
Loader 16654, Bin 16656, "Bone grinder" 16650/16655; bones → bonemeal
pots (31 rows in `bones.json:44–74`, 35 grindable bones, ground-only
excluded). Slime: Bucket on Pool of Slime (17116–17119), 4-tick fills.
Worship: bonemeal + bucket of slime → XP = pot row (already 4× bury),
+5 tokens, slot swaps, Zealot's 1.25%/piece single roll saving both
ingredients, one worship per tick, message-box refusals verbatim,
superior bonemeal needs 70 Prayer (silently passed over below).
Disciples: Ghost disciple 2988 Talk-to via the imported transcript
(all 4 variants present in `npc-dialogue-index.json`); variant pick by
ghostspeak (552/4250 or Morytania legs 13113–13115) → tokens → hard
Morytania diary (`diary:is-complete`, no Go producer → fail-closed,
bonecrusher variant unreachable in production); `[number]` line
rewrites; claim adds ecto-tokens 4278; bonecrusher 13116 hand-over
only (its charges/crush behavior is a separate entry). Ectophial:
4251/4252, Empty → Wilderness-20 confirm → pour sequence (landing
3658–3661, 3522), auto-refill, refill-window damage immunity
(`onPlayerHitModify` + `combat:damage-apply` upstream; Go seam is
`RegisterIncomingDamageModifier` — poison/venom routing to verify).
Emits `ectofuntus:worshipped`, `ectophial:arrived` (no Go consumers).
`members: true`.

### 1.4 RalosRise (577 + `ralos-rise.json` 69; reads `bones.json` blessed rows + `bone-altars.json` zealot rows)

Exposed altar (Bless): one click blesses every blessable bone/wine in
inventory in place; Prayer 30 gate precedes nothing-to-bless; superior
held back below 70 with its own box; 20 blessable bone rows + 2 wines.
BlessedBones: chisel break-down, 5 Crafting XP, 4-tick loop,
one-per-tick guard, name-based registration with id-checks (name
collisions real: "Dagannoth bones", "Blessed bone statuette"); extras
sun-kissed 45 / statuettes 125 shards. LibationBowl: persisted
`libation-bowl:charge` + `libation-bowl:wine-type`; multiloc on the
charge varbit (empty: Fill; full: Sacrifice/Check); jug = 400 charges;
sacrifice ≤100 shards/action, 2 Prayer points/action, 5 XP/shard
(6 sunfire), Zealot's per-shard save rolls (charges drop by full
count); auto-refill from carried jug; soul shards (league item) at
5.5 XP with no points/charges. Placements exist in rev 242 (Varlamore
in map; bowl 52797/52798/53016/53017, altar 52799/52800/55262).
`members: true`. No quest/diary gates; no custom events except
`skills:action-interval` / `level-up:popup-opened` (the latter has no
Go producer — register anyway).

### 1.5 PrayerUnlocks (314 + core `PrayerHandler.ts` PrayerData)

Locked: Preserve (55, torn scroll 21047, varbit 5453), Rigour (74/70
Def, dexterous 21034, 5451), Augury (77/70, arcane 21079, 5452) —
attribute-gated; Chivalry (60/65) + Piety (70/70) — King's Ransom,
shared varbit 3909 = 8. Upgrades: Deadeye (scroll 30626, read 62,
varbits 16097/16090) and Mystic Vigour (30627, read 63, 16098/16091)
replace Eagle Eye/Mystic Might in-slot. The gate is core
`canUse` → `onPrayerDisabled` first-answer (lock message beats level
message): `"You have not unlocked that prayer."` /
`"Complete King's Ransom to unlock ${name}."` Scroll Read flow:
busy → already-learnt → read-level → confirm prompt → consume, set
attribute, sync varbit, learned feedback (chat line; upgrades get
seq/spotanim/sound 2655/item box with `<col=7f0000>` names). Noted
scrolls unreadable (parity). `prayer:unlock` admin event
(`::unlockprayers` upstream). Bypass query `prayer:unlocks-bypass`
(no Go answerers — PvP/LMS/Duel/Grimoire unported; emit anyway).
Sync on login / `prayer:sync-unlocks` / `ironman:mode-changed` /
`quest:stage-changed`, incl. deactivate-on-unlock-loss.

**King's Ransom gate is fail-OPEN upstream** ("Disabled or unavailable
quests impose no requirement", :105): `quest:is-complete` tri-state,
unanswered → treated complete. Faithful port: Chivalry/Piety usable
in Go until a quest system answers `kings_ransom` false. This is a
deliberate TS-faithful choice, recorded here (contrast the AKD lock,
where TS fails closed and Go does too).

**Zeal is out of scope**: it is Fractured Archive content upstream
(bookPrayer substitution + Horn of Bran unlock), not PrayerUnlocks.
Zeal stays unreachable (buttonId −1, no Go bookPrayer); the
onPrayerDisabled family built here serves it later. Recorded as a
residual.

Go gap confirmed by survey: **locked prayers activate freely today**
(`CanUsePrayer` checks levels only; `Hooks.PrayerDisabled` exists but
is never assigned and is bool-only/silent).

### 1.6 Go seams (surveyed)

Exists: `prayer:bone` answerer; per-player sessions + 1-tick task loop
pattern (prayer burying, smithing); `skillactions.PauseForLevelUp` /
`ActionInterval`; `OnObjectInteractionNamed`, `OnItemOnObject` (+
noted filter), `OnItemOnObjectNamed`, `OnItemActionNamed`,
`OnItemOnItemNamed`, `OnNpcDialogueVariant/Condition` +
`NpcDialogueLineEvent{Text,Before}`; `game.ConfirmTeleport` +
`CheckTeleportReqs`; `SendStatementDialogue` / item statement
dialogues; `RegisterIncomingDamageModifier`; `game.SendVarbit` +
varbit-store multiloc dispatch (`ObjectForPlayer`); cache gameval
facade (Obj/Loc/Seq/Spotanim/Varbit); `api.SpawnNpc`;
`PersistAttribute`; tri-state quest precedent (slayer
`questStateQuery`).

Missing (this phase builds): `onPrayerDisabled` hub family +
message-carrying game wiring consulted before level checks;
`Api.RemoveNpc` seam; prayer-name accessor + upgrade-sync helper
exports; a `busy()` assembly for scroll reading; Construction's
`bone-altars:offer` contract rewrite.

## 2. Scope boundary

In scope: the five entry plugins in full (all sub-units above), the
`onPrayerDisabled` hub family + game wiring, the `RemoveNpc` seam,
the Construction offer-contract rewrite, `::unlockprayers`, and the
transcribed tables (bone-altars.json, PYRE_LOGS, 31 bonemeal rows +
bone→pot links, ralos-rise.json + 20 blessed rows, scroll/unlock
rows).

Out of scope (deferred, not silently ported):
- Shades of Mort'ton pyres/shades/blessed axes/shade keys (separate
  entry, quest/minigame dependencies).
- Zeal (Fractured Archive content) — gate family built, Zeal itself
  stays unreachable; residual recorded.
- Quest content (King's Ransom, Ghosts Ahoy, Barbarian Training) —
  KR gate fail-open per TS; ectophial ownership/barrier entry are
  quest scope; pyres ungated per TS.
- Diary content — `diary:is-complete` unanswered (fail-closed);
  bonecrusher hand-over unit-tested via injected answerer.
- Bonecrusher charges/crush behavior (separate entry); Ectofuntus
  only hands the item over.
- monsters-complete.json import (Tyler approved 2026-12-05; queued
  as its own phase after this one) — spirit 5566 combat def and
  demonbane/Ward demon flags stay residual until it lands.
- Quick Prayers runtime (gap 35(e), unchanged) — the lock wiring
  covers book clicks now and Quick Prayers later if it routes through
  CanUsePrayer.
- `sendTab(5)` on upgrade learn (no Go tab-send seam; cosmetic,
  residual).
- Sunfire wine production (no Go content makes `jug_sunfire_wine`;
  pre-existing gap outside RalosRise).
- Virilis un-noting NPC (NPC content, not this plugin).

No verbatim data-file import is needed: all tables are transcribed
into Go source with line citations + round-trip tests. If
implementation finds a part that needs a verbatim import, that part
stops and is reported with file + SHA-256 for Tyler's approval.

Faithful-port decisions (recorded, not deviations): KR fail-open;
pyres raw XP (no Pyromancer multiplier, matching upstream); pyres no
Barbarian Training gate; XP tenths truncation per Go precedent
(whole-XP grants; e.g. Chaos bones 15 vs TS 15.7, bat bonemeal 21 vs
21.2, soul shards (55·n)/10). Recorded safe deviation: pyre state
keyed by tile + private area (TS keys tile only; sites are world
tiles, collision impact nil, keying is strictly safer).

## 3. Design

Packages:
- **BoneAltars**: second `plugins.Plugin` ("BoneAltars",
  `Members: true`) inside `internal/content/prayer`, reusing
  `sendSpam`/`prayerLevel`/tables; own sessions + lastOffering maps;
  tables installer for resolved altar/seq/spotanim/zealot ids.
  Typed offer contract in `prayer/events.go`
  (`BoneAltarsOfferRequest{Player, Object, ObjectID, Location, ItemID,
  Altar *BoneAltar, Handled}`, `BoneAltar{Blessing func(*BoneRow)
  *Blessing; SpareChance; SpareMessage}`, nil blessing = altar gone).
  Construction rewrites its emit to build the closure (re-query house
  + furniture + lit burners per bone). Offering loop: sessions map +
  1-tick task, elapsed-tick counter (pause freezes cadence, TS
  shape), one-per-cycle via a `cycleFunc` seam fed by
  `World.ProcessCycle` (Construction precedent). Injectable rand.
- **BarbarianPyres**: `pyres.go` (+ table rows) in
  `internal/content/firemaking`, own Plugin "BarbarianPyres"
  `Members: true`, sharing `isFiremakingBow` and lazy seams. One-shot
  `game.NewTask(6)` two-step + `Task(300)` spirit expiry; object swaps
  via `ObjectManagerAPI.Register`; spirit via `api.SpawnNpc` +
  `SetRadius(0)`, expiry via new `Api.RemoveNpc`.
- **Ectofuntus**: new `internal/content/ectofuntus` (members),
  files mirroring upstream units (`ectofuntus.go`, `tables.go`,
  `common.go`, `grinder.go`, `slime.go`, `worship.go`,
  `disciples.go`, `ectophial.go`). Grinder round is a session that
  drives its own movement (stage tiles recorded; cancel on foreign
  destination/session replacement/death/logout — not on any movement).
  Ectophial pour is movement-blocked, non-cancellable, immunity via
  `RegisterIncomingDamageModifier` during the refill window.
- **RalosRise**: new `internal/content/ralosrise` (members):
  `ralosrise.go`, `tables.go`, `common.go`, `altar.go`, `bones.go`,
  `bowl.go`. Two loop sessions (elapsed-tick counters), bowl state in
  persisted attrs + varbit sends, breakable names derived from cache
  defs at load.
- **PrayerUnlocks**: new `internal/content/prayerunlocks` (members):
  gate handler, scroll Read actions, sync/deactivate, `prayer:unlock`
  handler. Engine slice first: `Api.OnPrayerDisabled` (first-answer
  runner exists), event `{Player, Prayer int, Disabled *bool, Message
  string, MessageBox bool}`; `game.Hooks.PrayerDisabled` reworked to
  return (disabled, message, messageBox), consulted at the head of
  `CanUsePrayer` **and** in `ActivatePrayer` (TS precedence: lock
  before levels; direct content callers bypass CanUsePrayer).
  `::unlockprayers` added to admincommands (OWNER).
- Wiring: new `cmd/server/{ectofuntus,ralosrise,prayerunlocks}wiring.go`
  mirroring `prayerwiring.go` (SetTables before hub Load; nil defs
  no-op; boot-fail on unresolved gamevals); blank imports in
  `pluginwiring.go` added by the coordinator at integration.

Cache probes run 2026-12-05 (coordinator, temp tests in
`internal/game`, deleted after): **all gamevals resolve** in rev 242
(locs, 12 seqs, 2 spotanims, 6 varbits, sampled objs). Placements:
Chaos altar **411 at (2947,3820,0) dir 3**, 2×1, Pray-at. Pyre sites
25286 ×6: (2503,3498), (2503,3499), (2506,3518), (2507,3518),
(2518,3519), (2519,3519), type 22; boat locs 25265/25266/25267
"funeral pyre" 1×2, 25293 "Pyre boat" 3×2. Ectofuntus 16648 at
(3658,3518,0) 4×4 Worship; grinder z=1: Loader 16654 (3660,3525),
Bone grinder 16655 (3659,3525) Wind/Status, Bin 16656 (3658,3525)
Empty (16650 is the silver grinder elsewhere, not placed here);
slime pool underground x3676–3683, y9882–9894. Ralos: Exposed altar
52799 at (1433,3142,1) 6×6 Bless; bowl base 53018 at (1457,3187,0)
dir 2; Shrine of Ralos 52405 (1449,3171,0). Bowl multiloc transforms
resolve through the definition Store (`internal/definition/object.go`
ObjectForPlayer — the listener path), not `cache.GetObject` (which
populates no transforms); Ralos membership set resolves the 3 loc
gamevals as TS does, option routing rides ObjectForPlayer, live
Leg C proves the flip. Scrolls: Read present on 21034/21047/21079/
30626/30627, absent on noted 21035. NPC 5566 Attack, 2988 Talk-to.
Load fails closed on any unresolved gameval.

## 4. Slices

- **A. Engine/hub seams**: `onPrayerDisabled` family + game wiring
  (message precedence), `Api.RemoveNpc`, prayer-name + upgrade-sync
  exports, busy assembly. Unit tests (gate precedence: lock message
  beats level message; messageBox path).
- **B. BoneAltars** (+ Construction contract rewrite + its test).
  Unit tests mirror `bone-altars.test.cjs` (spare boundaries scripted
  rolls, one-per-tick, burner expiry mid-batch, leave-house stop).
- **C. PrayerUnlocks** (needs A): gate, scrolls, sync, deactivate,
  `::unlockprayers`. Unit tests mirror upstream `_test` exports
  (kingsRansomComplete null→true/false→false, read/learn flows).
- **D. BarbarianPyres** (needs A's RemoveNpc): build/bones/light/
  spirit, diary emit. Unit tests mirror `barbarian-pyres.test.cjs`
  (9 tests) + spirit/ownership/FM-gate cases upstream lacks.
- **E. Ectofuntus**: tables + five units. Unit tests mirror
  `ectofuntus-worship.test.cjs` (cap, same-tick guard, slot swaps,
  Zealot boundary) + grinder stage machine + disciples variants.
- **F. RalosRise**: tables + three units. Unit tests mirror
  `ralos-rise.test.cjs` (17 tests).

## 5. Tests and live verification

Unit tests per slice (round-trip tests for transcribed tables). Full
suite serialized `-p 1 -v` counted from the log; race run
`-timeout 60m`, GOTMPDIR=/home/hatch/.gotmp, logs under ~/workspace.
`gofmt -l .` clean before commit.

Live legs under /home/hatch/smoke64/, port 47164, fresh server per
leg; waitChat waits for the specific new message. Legs:
- **bonealtars**: Chaos altar offering (XP 15/bone Go-truncated,
  spare line, 4-tick cadence, one-per-tick double-use, level gate at
  69/70, strictness on wrong altars/noted); house gilded altar
  0/1/2 burners (11/13/15 XP, messages), burner expiry mid-batch,
  leave-house stop.
- **pyres**: placement-probed site; build→bones→light→float→restore
  with messages/XP; refusals (axe/logs/Crafting/Firemaking levels,
  occupied, ownership); redwood 19669 builds / 19672 refused;
  mangled spirit spawns, attackable, expiry; logout releases site.
- **ectofuntus**: slime fills; grinder full round + Status states +
  refusals; worship XP/tokens/varbits + mesbox refusals + cap +
  same-tick guard; disciples no-amulet/claim/no-room; ectophial
  teleport + refill + manual refill; relog restores tokens/grinder.
- **ralosrise**: breakdown loop + fall-throughs; Bless (wine+bones,
  held superior, refusals); bowl fill/sacrifice/refill/out-of-wine,
  Check, relog mid-charge (multiloc flip proof), refusals; soul
  shards.
- **unlocks**: locked refusals + precedence (lock message at
  Prayer 1), Chivalry/Piety activate (fail-open asserted explicitly),
  scroll learn flows (Rigour full cycle, already-learnt, cancel),
  persistence across relog, Deadeye/Mystic Vigour level gates +
  learn feedback, noted-scroll fall-through.
- **regression**: bury bones + Pray-at altar + a standard prayer
  toggle (Prayer core untouched by the gate wiring).

## 6. Residuals expected

- KR fail-open: Chivalry/Piety usable until quests land (faithful).
- Zeal unreachable (Fractured Archive content not ported).
- Spirit 5566 combat defaults until the approved
  monsters-complete.json import phase lands.
- Ectophial refill immunity: direct-hit coverage via
  RegisterIncomingDamageModifier; poison/venom pulse routing to
  verify — residual if pulses bypass the seam.
- Bonecrusher variant unreachable in production (no diary producer);
  bonecrusher item behavior is a separate entry.
- XP tenths truncation (Go-wide class): Chaos 15 vs 15.7, bat
  bonemeal 21 vs 21.2, pyre fractions, soul-shard odd counts.
- `sendTab(5)` skipped (no seam); level-up pause handlers registered
  but inert (no SkillLevelUp emitter); `equipment:effects` set text
  inert (no producer).
- Mangled-bones supply: confused/lost barbarian spirits are
  Barbarian Training spawns; if Go doesn't spawn them, the mangled
  path is `::item`-only until that content lands.
- Sunfire wine unobtainable in Go (pre-existing, outside this phase).

## 7. Completion status

COMPLETE (2026-12-06). All five entry plugins ported in full
(content rows 43–47 of 577), plus the `onPrayerDisabled` hub
family, the `Api.RemoveNpc` seam, the `game.PlayerBusy` export,
the Construction `bone-altars:offer` contract rewrite, and
`::unlockprayers`. No verbatim import; every table transcribed
with line citations + round-trip tests.

- Verification: `go build ./...`, `go vet ./...`,
  `gofmt -l .` clean; `CGO_ENABLED=0` build clean; serialized
  verbose suite: 6,690 tests (5,380 top-level + 1,310
  subtests), 0 failures, 0 skips, 51 packages (was 6,501/48).
  Race run: clean (51/51 ok, 0 DATA RACE warnings; the first
  run was lost to a runtime restart at 7/51 and re-run).
- Live (smoke64, port 47164, fresh server per leg): 7 of 7
  legs PASS, 94 checks — bonealtars 9/9, housealtar 7/7,
  pyres 13/13, ectofuntus 19/19, ralosrise 20/20, unlocks
  18/18, regression 8/8.
- Live-found bugs fixed in-phase (each with a regression
  test): (1) Construction burner Light compared the
  listener-lowercased option against "Light" — dead in
  production since Phase 60; (2) burner lit state keyed per
  hotspot merged the chapel's two burners — now keyed per
  placement; (3) the ectofuntus grinder's first session
  after boot stamped a stale start cycle and never ran.
- Corrected leg premises (server correct): TS gates the pyre
  Firemaking level at bones placement too; TS's bowl Fill
  keeps sacrificing blessed shards only (soul shards start
  via Sacrifice); superior dragon bones are blessable (121
  shards, level 70); one breakdown yields all of a bone's
  shards; the Exposed altar's effective plane is 0.
- Scope boundary held as §2: Shades of Mort'ton, Zeal
  (Fractured Archive), quest/diary content, Quick Prayers
  runtime, sunfire production, and the bonecrusher's crush
  behavior stay out; the King's Ransom gate is fail-open per
  TS. Residuals: PORT_STATUS gap 47. Gap 35(a)–(d), 35(g)
  and 36(f)'s BarbarianPyres are closed.

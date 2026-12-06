# Phase 66: Leftovers — plan

Step 3 of Tyler's order A (picked 2026-12-05): Arceuus (63),
Prayer cluster (64), monsters import (65) done; now the five
leftover entry plugins. Working at HEAD `e973f42` (Phase 65,
6,696 tests, 51 packages). Local commit only; the parent
pushes and archives.

## 1. Grounding

### 1.1 Upstream inventory (measured 2026-12-06 at bfd81e3)

- **BoltEnchanting** — `BoltEnchanting.plugin.js` (13) +
  `boltenchanting/Cast.BoltEnchanting.js` (172). One hook:
  `api.onSpellCast(castBoltEnchantments)`. Enchant Crossbow
  Bolt (standard book) opens a CreationMenu of enchantable
  bolt types; casting consumes runes + bolts and produces
  enchanted bolts with Magic XP. The spell itself is already
  in the standard book (Phase 27); what is missing is the
  menu + conversion behaviour.
- **CraftingSpells** — `CraftingSpells.plugin.js` (14) +
  `craftingspells/Data` (20), `ChargeOrbs` (118),
  `Lunar` (194). Hooks: `onSpellOnObject` (charge orb at the
  four obelisks, emits `crafting:made`), `onSpellCast`
  (the plugin's three Lunar crafting spells: Spin Flax,
  Tan Leather, Superglass Make — String Jewellery, Plank
  Make, Bake Pie, Humidify are LunarSpells.ts core spells
  already ported in Phase 51's lunar package; "Make
  Leather" does not exist upstream). Batch casts via the
  `magic:spell-batch` emit (no Go consumer — batches run
  directly, emit preserved); diary completion asked via
  `diary:is-complete`, unanswered in Go → Tan Leather's
  Fremennik gate fails closed.
- **AgilityDispenser** — `AgilityDispenser.plugin.js` (304,
  single file). The **Wilderness Agility Course** ticket
  dispenser (not Brimhaven — the Brimhaven Arena is a
  separate unported plugin): listens to `agility:lap` /
  `agility:obstacle-start` (both emitted by the Phase 58
  Agility port, and the Wilderness course obstacles are
  live), `onObjectInteraction` ("Agility dispenser":
  Tag/Pay/Redeem), login/logout. Persists
  deposit/reward/ticket/warning/streak attributes.
  Tagging mid-lap earns arena tickets + loot; Pay handles
  the entry fee + warning prompt; Redeem exchanges tickets
  for tiered Agility XP. Medium clue scrolls
  (`treasure-trails:*` emits) and looting-bag store emits
  are unanswered in Go → TS fallbacks.
- **ShootingStars** — `ShootingStars.plugin.js` (37) + 9
  units (1,292): Common (star state, landing schedule,
  forecast answers), Landing (schedule + `::star` OWNER
  command + `shooting-stars:forecast` answerer — Construction
  scrying already emits it and fails closed today, gap 43),
  Star (object registration + headbar NPC via
  Api.SpawnNpc/RemoveNpc, `shooting-stars:landed`),
  Mining (Mine on "Crashed Star": stardust, Mining XP via
  `mining:xp-multiplier`, `mining:success`, `minigame:points`,
  `mining:count-ore` — all answered by the Phase 42 Mining
  port), Prospect, Noticeboard (Read + landed listener),
  Dusuri (dialogue variant/condition + `npc-dialogue:action`
  — both hub families exist), Rewards (stardust exchange via
  `storage:gather`, unanswered in Go → TS fallback),
  CelestialRing (ring charge/check/uncharge, stardust
  charging, Singing bowl, `mining:level-boost` +
  `mining:extra-ore` answerers — Mining emits level-boost;
  extra-ore consumer status to be checked in-phase).
  Plugin-level: login varbit restore, `shooting-stars:current`
  answerer, `random-events:eligibility` denial.
- **Woodcutting Guild** — `woodcutting/Guild.Woodcutting.js`
  (189) + `GuildData` (14) + `data/woodcutting-guild.json`.
  Phase 33 already transcribed the `ents` + `shrine` sections
  into `guilddata.go`; the `gates`, `cave`, `vine`, `roots`,
  `diary` sections were left for this unit. Hooks:
  `door:toggle` (guild gates — Doors emits it since Phase
  48), `woodcutting:success` (redwood diary emit),
  object interactions Cave/Carved redwood/Vine/Root.
  The Guild unit replaces the `isInGuild`/`invisibleBoost`
  stubs in woodcutting.go (both return false/0 today):
  +7 invisible boost inside the guild, group-bonus exclusion
  live. Diary emits (`diary:task`) are fire-and-forget.

### 1.2 Go seams already present

`OnSpellCast`, `OnSpellOnObject`, `OnSpellOnItem` (spells.go);
`agility:lap` + `agility:obstacle-start` emits (Phase 58);
`mining:level-boost`/`best-pickaxe`/`roll-interval`/
`count-ore`/`success`/`xp-multiplier` (Phase 42);
`door:toggle` emit (Phase 48); `Api.SpawnNpc`/`RemoveNpc`;
`OnNpcDialogueVariant`/`OnNpcDialogueCondition`;
`RegisterCommand`; `shooting-stars:forecast` emit
(Construction study.go). No new hub family is expected; if
one proves necessary it is added firable, with the hub count
updated in PORT_STATUS.

### 1.3 Data

All tables transcribed into Go source with line citations +
round-trip tests (Phase 33 precedent). The Woodcutting
Guild JSON sections are transcribed the same way — the
2026-11-20 import question is moot. No verbatim import is
planned; if one proves necessary, that part stops and the
file + SHA-256 are named in the report.
`npc-status-immunities.json` (gap 48(a)) is NOT part of
this phase.

### 1.4 Scope boundary (§1.6-style)

In scope: the five entry plugins in full, including their
units, commands, and custom-event answerers named above.
Out of scope (deferred plainly, fail closed where TS gates
on them): quest content and diary completion systems
(`diary:is-complete`, `diary:task` consumers), treasure
trails (`treasure-trails:*` consumers), looting bag
(`looting-bag:store` consumer), storage gathering
(`storage:gather` consumer), random events (the
`random-events:eligibility` denial registers; no random
event system exists to deny), Brimhaven Arena
(separate plugin, untouched here — AgilityDispenser is
the Wilderness course dispenser and its course is live
since Phase 58), the
`magic:spell-batch` engine consumer if absent (checked
in-phase; if the batch cast path has no Go consumer, the
Lunar crafting spells implement their batches directly and
the deviation is recorded).

## 2. Implementation shape

One package per plugin, following the ralosrise precedent
(per-registration state struct, attach-only Register,
call-time seam resolution, `init()` → `plugins.Register`,
blank import in `cmd/server/pluginwiring.go`, tables via
`LoadFromCache` + `SetTables` where cache names are
needed):

- `internal/content/boltenchanting` — onSpellCast handler +
  CreationMenu; bolt table transcribed.
- `internal/content/craftingspells` — onSpellOnObject
  (ChargeOrbs) + onSpellCast (Lunar); spell tables
  transcribed.
- `internal/content/agilitydispenser` — Wilderness-course
  lap/obstacle listeners, Tag/Pay/Redeem, attributes,
  streak/reward logic.
- `internal/content/shootingstars` — star state machine
  (schedule → land → mine down → despawn), object + headbar
  NPC lifecycle, Mining/Prospect/Noticeboard/Dusuri/
  Rewards/CelestialRing units, `::star` command.
- Woodcutting Guild lands inside
  `internal/content/woodcutting` (guild.go + guild data
  completion in guilddata.go): gates via door:toggle,
  cave/redwood/vine/root interactions, isInGuild +
  invisibleBoost real implementations, redwood diary emit.

## 3. Verification bar

- `go build ./...`, `go vet ./...`, `gofmt -l .` clean,
  `CGO_ENABLED=0 go build`.
- ONE serialized verbose suite run (`-p 1`) to a log under
  ~/workspace, counted from the log (top-level `^--- PASS`
  + four-space subtests).
- Race run `-race -p 1 -timeout 60m`,
  `GOTMPDIR=/home/hatch/.gotmp`, log under ~/workspace;
  a partial log (runtime restart) means re-run.
- Live: smoke66, port 47166, fresh server per leg. Legs:
  boltenchant (menu + conversion + rune/bolt refusal),
  chargeorb (obelisks), lunarspells (Spin Flax +
  Superglass + Tan Leather diary refusal), dispenser
  (Wilderness course: pay, lap, tag, redeem), star (spawn via
  ::star, mine, prospect, noticeboard, dusuri exchange,
  celestial ring), guild (gate entry at 60 Woodcutting,
  refusal below, cave/vine/root, in-guild boost observed
  via chop rate or session state), forecast (Construction
  scrying now answered by ShootingStars), regression
  (Wind Strike). Real spawns, not overlays; goblin type
  3036 at (3185,3244) where a generic NPC is needed.

## 4. Docs

PORT_STATUS.md: phase-66 paragraph, new gap entry (49),
content rows 48–52 of 577, closure notes on gaps 32/33
(Guild), 41 (AgilityDispenser), 43 (ShootingStars forecast
fail-closed), 46-era BoltEnchanting/CraftingSpells notes.
This plan gains a §7 completion section with honest
results.

## 5. Residuals expected

Diary/quest/treasure-trail/looting-bag/storage consumers
absent (emits fire unanswered, TS fallbacks where TS has
them); star landing schedule timing unit-covered
(real interval is hours); fractional-XP truncation class
where it applies.

## 7. Completion status

DONE (2026-12-06). All five leftovers ported; content
rows 48–52 of 577.

- **Tests:** 6,831 passing (5,510 top-level + 1,321
  subtests), 55 packages, 0 failures — counted from the
  serialized verbose log (`~/workspace/phase66-suite.log`).
  +135 new over Phase 65's 6,696 (BoltEnchanting 21,
  CraftingSpells 26, AgilityDispenser 26, ShootingStars
  35, Guild 27 in woodcutting, pluginwiring load-list
  updates). Race clean (55/55, 0 DATA RACE; first run
  SIGTERM'd by a runtime restart at 32/55 — re-ran
  clean). Build/vet/gofmt/CGO_ENABLED=0 clean.
- **Live (smoke66, port 47166, fresh server per leg):
  8/8 legs PASS, 75 checks, 0 failures** — boltenchant
  10/10, chargeorb 9/9, lunarspells 10/10, dispenser
  18/18 (a full paid Wilderness lap first attempt;
  Redeem 11 tickets → exactly 2,310 Agility XP), star
  15/15 (`::star spawn`, discovery bonus, noticeboard,
  ring charge/check), guild 6/6 (gate entry at 60,
  refusal at 59, cave→vine round trip, root step-over),
  forecast 4/4 (house telescope Observe answers the
  forecast — gap 43(d) closed live), regression 3/3.
  No server bugs found; three harness bugs fixed in the
  harness. Skipped live (unit-covered): Dusuri
  exchange, +7 guild boost observation, carved-redwood
  climb.
- **Grounding corrections** (§1.1 amended in-phase):
  AgilityDispenser is the Wilderness Agility Course
  dispenser, not Brimhaven (Brimhaven Arena is a
  separate plugin); CraftingSpells' Lunar unit is Spin
  Flax / Tan Leather / Superglass Make only.
- **Scope boundary as implemented:** the five plugins
  in full; diary/quest/treasure-trail/looting-bag/
  storage consumers absent → emits fire unanswered with
  TS fallbacks (Tan Leather refuses; paid Tag answers
  the no-bag box). No verbatim import needed — the
  Guild JSON sections were transcribed (Phase 33
  precedent), closing the 2026-11-20 question.
  `npc-status-immunities.json` untouched (gap 48(a)).
- **Residuals:** PORT_STATUS gap 49 (a)–(i). Headlines:
  `magic:spell-batch` consumer absent (batches run
  directly, emit preserved); star headbar invisible (no
  NPC headbar sync yet); guild busy check can't see
  Agility's runs map; fractional-XP truncation class.

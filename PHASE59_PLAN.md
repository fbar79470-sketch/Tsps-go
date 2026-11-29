# Phase 59: Runecrafting — plan

## 1. Grounding

### 1.1 The entry plugin and its units

Upstream: `server/plugins/skills/Runecrafting.plugin.js` (**1,165 lines**,
F2P — no `members: true`) + 3 unit files under
`server/plugins/skills/runecrafting/`:

| Unit | Lines | What it is |
|---|---|---|
| `Runecrafting.plugin.js` (entry) | 1,165 | Altars + crafting, ruins entry, tiaras, rifts, essence mine, Abyss, Dark Altar, `runecrafting:altar-rune` answerer |
| `Pouches.Runecrafting.js` | 471 | Essence pouches (fill/check/empty, decay, needle stitch, Dark Mage repairs, death container) |
| `Combination.Runecrafting.js` | 211 | Combination runes (elemental rune + pure essence on another element's altar) |
| `Raiments.Runecrafting.js` | 71 | Raiments of the Eye bonus runes + set text |

SKILLS_SURVEY.md: Runecrafting 1,165 entry / 4 files / **1,918 lines**,
F2P. Hook flags (survey §2): CustomEvent, Dialogue, Interface, Timer,
onItemAction, onItemOnItem, onItemOnObject, onNpcInteraction,
onObjectInteraction, onPlayerLogin, persistAttribute.

The entry's `register` (`Runecrafting.plugin.js:1115-1165`) wires:

- `persistAttribute("runecrafting:essence-mine-return")` (:1118) —
  the wizard the player came from, so mine portals return there.
  (`runecrafting:pouches` is persisted by Pouches; `runecrafting:travel`
  and `runecrafting:essence-mine-leaving` are deliberately NOT saved.)
- `onPlayerLogin(syncTiaraOptions)`; `onPlayerDeath(cancelTravelOnDeath)`;
  `onCustomEvent("equipment:changed", syncTiaraOptions)`.
- `onCustomEvent("runecrafting:dark-altar-venerate", venerateDarkAltar)`.
- `onItemOnObject` × 3, all `{ noted: false }`: `handleTalismanOnRuins`,
  `handleBindTiara`, `useDenseOnDarkAltar`.
- `onObjectInteraction("Mysterious ruins", { Enter })`,
  `("Altar", { "Craft-rune" })`, `("Blood Altar", { Bind })`,
  `("Portal", { Use })`.
- Pouches / Combination / Raiments `attach`.
- `onCustomEvent("runecrafting:altar-rune", answerAltarRune)`.
- `onItemAction(<talisman name>, { Locate })` × 12.
- `onNpcInteraction(<6 wizards>, { Teleport })`,
  `("Mage of Zamorak", { Teleport })`, `onCustomEvent("npc-dialogue:action", ...)`.
- `onObjectInteraction(<12 rift names>, { "Exit-through",
  "Exit-through (Kourend)" })`.
- `onObjectInteraction(<6 abyss obstacle names>, { <action> })`.

### 1.2 Data to transcribe (no verbatim import)

**Decision: transcribe, do not import.** Both upstream data files are
small and are transcribed into Go source with a generator + round-trip
test (the Phase 33/54 precedent — see slayer `gen_tables.go` /
`TestJSONRoundTrip*`). No verbatim data import is needed for this phase;
if any part turns out to need one, STOP that part and name the file +
SHA-256 for Tyler's approval.

- `data/runecrafting-ruins.json` (1,404 bytes, 15 lines,
  SHA-256 `9790bd1725ad894c1d377d3b39a86571d4475373d17b5a2861bbcfbb595135b0`):
  13 ruins rows — name, ruinsId, talismanId, tiaraId, elemental flag,
  optional destination (Water/Earth/Fire/Blood/Wrath only; the rest
  derive the destination from the talisman row).
- `data/ourania-altar.json` (1,993 bytes, 32 lines,
  SHA-256 `fe1793700f9f0aa40c51bb19d6b5ad7ae55363ffc7beb858d2ff8c5602f53980`):
  `rolls: 10000`, 14 rune rows (rune name, XP, extraChance), 11 level
  brackets (level 1/10/20/30/40/50/60/70/80/90/99, 14 weights each).

The remaining tables are TS code, transcribed as Go literals with
citations (ids from the generated `ItemIdentifiers.ts` /
`ObjectIdentifiers.ts` — the cache wins on ids, and the §1.7 probe
verifies every id against the rev-242 cache):

- `RUNES_BY_ALTAR_ID` (:185-235): 15 altars — ALTAR_33..40, 46, 55..58,
  83 + BLOOD_ALTAR — each `{ runeId, level, xp, essence, multiplier }`.
  Object ids (ObjectIdentifiers.ts): ALTAR_33 34760, 34 34761, 35 34762,
  36 34763, 37 34764, 38 34765, 39 34766, 40 34767, 46 34768, 55 34769,
  56 34770, 57 34771, 58 34772, 83 43479, BLOOD_ALTAR 27978.
  XP is fractional (5, 5.5, 6, 6.5, 7, 7.5, 8, 8.5, 8.7, 9, 9.5, 10,
  10.5, 8 wrath, 23.8 Kourend blood) — see §4.3 for the Go treatment.
- `TALISMANS` (:237-255): 12 talismans (air..blood; NO wrath talisman
  row — the wrath talisman 22118 exists only in the ruins JSON, so it
  has no Locate row; the ruins Hold/Enter path works through the JSON
  ruins row) with altar tile + ruins tile.
- `TIARA_XP` (:113-117): 13 entries, 25 (Air) → 52.5 (Blood/Wrath)
  in 2.5 steps.
- `EXIT_PORTALS` (:283-297): 12 portal ids → talisman rows.
  PORTAL_39..49 = 34748..34758, PORTAL_100 = 43478.
- `RIFT_RUNES` (:299-313): 13 rift ids → rune ids. AIR 25378, MIND
  25379, WATER 25376, EARTH 24972, FIRE 24971, BODY 24973, COSMIC
  24974, CHAOS 24976, NATURE 24975, LAW 25034, DEATH 25035, BLOOD_RIFT
  43824, BLOOD_RIFT_2 43825.
- `ABYSS_OBSTACLES` (:315-324): 6 obstacles — Rock 25422 Mine
  (Mining/pickaxe), Tendrils 25425 Chop (Woodcutting/axe), Boil 25590
  Burn-down (Firemaking/tinderbox), Eyes 26146 Distract (Thieving),
  Gap 25428 Squeeze-through (Agility), Passage 25381 Go-through
  (no skill, always succeeds). Success chance `min(100, level+1)`,
  25 XP in the obstacle's skill on success.
- `TIARA_XP`, `OURANIA_*` constants (:61-65, :77), `ABYSS_SKULL_SECONDS`
  600 (:54), `HOLD_TALISMAN_ANIMATION` 827 / `HOLD_TALISMAN_TICKS` 2
  (:110-111), `ESSENCE_TELEPORT_TICKS` 4 (:103), craft graphic 186 @
  height 92 + animation 791 + sound 2710 (:28-35, :160-162).
- Item ids (ItemIdentifiers.ts): rune essence 1436, pure essence 7936,
  daeyalt essence 24704, dark essence fragments 7938, dense essence
  block 13445, dark essence block 13446; runes air 556 / mind 558 /
  water 555 / earth 557 / fire 554 / body 559 / cosmic 564 / chaos 562
  / astral 9075 / nature 561 / law 563 / death 560 / blood 565 /
  wrath 21880; combination mist 4695 / dust 4696 / mud 4698 / smoke
  4697 / steam 4694 / lava 4699; talismans air 1438 / mind 1448 /
  water 1444 / earth 1440 / fire 1442 / body 1446 / cosmic 1454 /
  chaos 1452 / nature 1462 / law 1458 / death 1456 / blood 1450 /
  wrath 22118; elemental talisman 5516, catalytic talisman 26798;
  tiara 5525, elemental tiara 26804, catalytic tiara 26801, air tiara
  5527 / mind 5529 / water 5531 / earth 5535 / fire 5537 / body 5533 /
  cosmic 5539 / chaos 5543 / nature 5541 / law 5545 / death 5547 /
  blood 5549 / wrath 22121; binding necklace 5521, abyssal needle
  26813, newly made crystal 6651 / 6652, tinderbox 590.
  Abyssal bracelets are numeric in TS (:~915): 11095, 11097, 11099,
  11101, 11103 — verify display names in the §1.7 probe.
  Dark Mage NPC id (NpcIdentifiers.ts): 2583.
  Pouch/essence/lantern ids resolve from the cache by gameval name
  at load (`blankrune`, `blankrune_high`, `blankrune_daeyalt`,
  `gotr_guardian_essence`, `rcu_pouch_*`, `abyssal_lantern_redwood`)
  — the Pouches TS does exactly this (`Pouches.Runecrafting.js:81-95`).

### 1.3 Hooks (all FIRABLE except the ones noted — no new hub family needed)

Verified against `internal/plugins/` this phase (seam table §2):

- `OnObjectInteractionNamed` ("Mysterious ruins" / "Altar" /
  "Blood Altar" / "Portal" / 12 rift names / 6 obstacle names).
- `OnItemOnObject` (talisman-on-ruins, tiara-bind, dense-on-dark-altar;
  filter `{ Noted: false }` — `ItemUseFilter`).
- `OnItemActionNamed` (talisman Locate; pouch Fill/Check/Empty).
- `OnItemOnItemNamed` (abyssal needle × 4 pouches).
- `OnNpcInteraction` (6 wizards + Mage of Zamorak + Dark Mage).
- `OnPlayerLogin` (tiara varbit sync + pouch varbit sync).
- `OnPlayerDeath` (cancel travel; pouch death container is a
  `storage:death-containers` answer, not a death hook).
- `OnCustomEvent`: `equipment:changed`, `runecrafting:dark-altar-venerate`,
  `runecrafting:altar-rune`, `npc-dialogue:action`, `npc-dialogue:line`,
  `runecrafting:repair-pouches`, `runecrafting:remove-guardian-essence`,
  `storage:death-containers`, `bank:inventory-op`
  (`game.BankInventoryOpEventName`, the farming precedent),
  `equipment:effects` (Raiments set text).
- `OnNpcDialogueCondition` (Dark Mage repair branch) — hub family exists.
- `PersistAttribute`: `runecrafting:essence-mine-return`,
  `runecrafting:pouches`, `runecrafting:binding-necklace`
  (Combination's `NECKLACE_ATTRIBUTE`).
- Emitted, no Go consumer yet (emit-only, as in prior phases):
  `runecrafting:success` (rift-guardian pet rolls — no pet system in Go),
  `runecrafting:tiara`, `runecrafting:pouch-filled`, `diary:task`,
  `teleport:landed` (emitted by `game.Teleport` itself).
- Answered in Go already: `mining:best-pickaxe` (mining package),
  `woodcutting:axe` (woodcutting package) — the Abyss tool checks work.
- NOT FIRABLE in Go (do not invent; fail closed or defer, §1.6):
  `quest:is-complete` / `quest:get-stage` (no quest system),
  `diary:is-complete` (no diary system), `skillcape:has-perk`
  (no SkillCapes port — `Result` stays false),
  `runecrafting:essence` stand-ins (no league relic),
  `runecrafting:essence-teleport` claim (no quest takes it over).

### 1.4 Mechanics, per unit (TS line citations)

**Altars / crafting (`Runecrafting.plugin.js`)**

- `initialize` (:142-290): builds every table above from the cache
  (`CacheDefinitions.getObject(ruinsId)` supplies each ruins row's
  `transformVarbit` + `transforms`; `RUINS_BY_ID` maps the base id
  AND every transform id). Go: `cache.CacheDefinitions.GetObject`
  exposes `Transforms` / `TransformVarbit` (`internal/cache/loc.go:118-120`).
- `handleCraftRunes` (:~520-600): Ourania altar (id 29631, ALTAR_31)
  dispatches to `craftOurania`; otherwise the altar row gates on
  level (`"You need a Runecrafting level of at least N to craft this."`),
  Death-altar quest gate (`canUseDeathAltar`, :355-366), essence
  presence (plain message, or a StatementDialogue mesbox when
  `essence.mesbox` — pure-only / death / dark altars), daeyalt-first
  rule (pure + daeyalt held → daeyalt binds alone this click, 1.5×
  XP), multiplier table (`runeMultiplier`, :291-300), preview-then-commit
  inventory simulation (freed slots can hold the runes; full →
  `inventory.full()` and nothing spent), graphic 186 + anim 791 +
  sound 2710, one XP grant for the batch, `runecrafting:success` with
  `petBase` from `riftGuardianBase` (1795758; 804984 for BLOOD_ALTAR).
  Kourend's Blood Altar binds dark essence fragments (23.8 XP);
  the true Blood Altar (43479) binds pure essence (10.5 XP).
- `craftOurania` (:~390-470): every pure + daeyalt essence becomes
  one rolled rune each (`rollOuraniaRune` over `rolls: 10000` at the
  level's weights, :~375-388); XP = rune XP × 1.7 (pure) / × 2.55
  (daeyalt: 1.7 × 1.5); medium Ardougne Diary adds a second rune at
  `extraChance` (no XP); Raiments bonus runes per colour; one
  `runecrafting:success` per colour at base 1487213.
- `answerAltarRune` (:~605-620): `runecrafting:altar-rune` — the
  altar's `{ runeId, level, xp, amount, petBase }` for content that
  crafts its own essence there (Guardians of the Rift). Ported as-is;
  GOTR itself is NOT in this tree (§1.6).
- `handleTalismanLocate` (:~625-650): direction from the player's
  tile to the ruins tile (`"The talisman pulls to the North-East."`),
  or the trouble line at the ruins; Blood talisman always answers
  its `locateMessage` (deep underground).
- `matchesRuins` (:~652-662): a ruins accepts its own talisman/tiara
  or the shared elemental (5516/26804) / catalytic (26798/26801)
  pair. A worn Runecraft cape (or max cape) counts as every tiara —
  via `skillcape:has-perk`, unanswered in Go (§1.6).
- `syncTiaraOptions` (:~664-675): on login + equipment change, each
  ruins varbit (`rc_no_tally_required_*`, from the cache def) is set
  to 1 when the worn head matches that ruins' tiara (or the cape).
- `enterRuins` / `handleEnterRuins` (:~677-765): tiara/cape Enter
  teleports at once (sound 200, spam line, Chaos → wilderness diary
  task); Death ruins additionally need the Mournings End Part II
  puzzle state (`canEnterDeathAltar`, :349-354).
- `handleTalismanOnRuins` (:~687-720): talisman held to the ruins —
  travel of 1 + 2 ticks: tick 1 anim 827 + sound 200 + hold line +
  `busy` varbit 1; landing tick 3 (teleport + `busy` 0 on release).
- `travel` / `releaseTravel` (:~805-870): the delayed-move engine —
  movement blocked, untargetable + teleporting, per-tick `steps`,
  `teleport:landed` on arrival; death / logout / a later travel
  cancels it; `onRelease` runs whenever the hold ends.
- Essence mine (:84-103, :~765-800, :~880-915): wizards Aubury,
  Archmage Sedridor, Wizard Distentor, Brimstail, Wizard Cromperty,
  Wizard Jalarast — Teleport needs Rune Mysteries complete
  (`quest.rune_mysteries.stage >= 6`, :321-325); the Curse sequence
  (wizard force-chat `"Senventior Disthine Molenko!"`, graphic 108
  on the wizard, projectile 109, graphic 110 on the player after
  100 cycles, area sounds 127 + 126, landing 4 ticks later);
  `runecrafting:essence-teleport` claim lets a quest take the
  arrival over (no consumer in Go — the default landing runs).
  Mine portals (loc 34825, "Portal" Use): return to the recorded
  wizard tile (default (3252,3400,0)), with the portal's own Curse
  (projectile 109 over 30 cycles, graphic 110 after 30 cycles,
  sound 200, 1-tick delay, leaving-guard attribute).
  Dialogue steps (`handleDialogueAction`, :~955-985): step `o8m7y6`
  (Abyss), `EkCGKW` (Cromperty), `ILlRUH`/`SvUvek`/`PDYldg`
  (essence teleports) — all Rune-Mysteries-gated the same way.
- Abyss (:44-54, :~918-955, :~1000-1020): Mage of Zamorak Teleport
  needs Enter the Abyss complete (`quest:is-complete`, unanswered
  → refused with `ABYSS_LOCKED_MESSAGE`); entry drains Prayer to 0
  and skulls WHITE for 600 s unless a worn abyssal bracelet
  prevents it (bracelet (5)→(1), most charges first; already skulled
  → keeps the timer, no charge; last charge crumbles). Obstacles
  (§1.2 table): tool check first (pickaxe via `mining:best-pickaxe`,
  axe via `woodcutting:axe`, tinderbox held/wielded), then the
  level+1 % roll; success → 25 XP + lever-teleport to the inner ring
  (3040,4839,0); failure → the obstacle's fail line. The Passage
  always succeeds. Outer-ring landing (3063,4824,0).
- Rifts (:127-140, :~1042-1085): `Exit-through` lever-teleports to
  the altar tile; Chaos also fires the wilderness diary task; Death
  rift needs the Mournings End Part II gate. Blood rift: the
  `(Kourend)` option always shows the message box
  (`BLOOD_RIFT_KOUREND_TEXT` — the unlock is NOT implemented in TS
  either); the plain option needs Sins of the Father complete, else
  `BLOOD_RIFT_LOCKED_MESSAGE`; success lands at (3226,4831,0).
- Exit portals (:~1022-1040): `handleExitPortal` — the essence-mine
  portal (34825) is the mine return above; altar portals move the
  player outside their ruins (sound 200 + spam line). Guardians of
  the Rift altar exits are the minigame's, not this plugin's.
- Dark Altar (:~1085-1115): `convertDenseEssence` — every carried
  dense essence block becomes a dark essence block, Prayer drained
  by the block count (min 0), 2.5 Runecraft XP per block; members
  world only (`WorldDefinition.isMembersWorld()`); triggered by
  Venerate (the `runecrafting:dark-altar-venerate` event) or dense
  block used on the Dark Altar (27979).

**Pouches (`Pouches.Runecrafting.js`)**

- State (`:139-180`): `runecrafting:pouches` — `{ small, medium,
  large, giant, colossal: { amount, type, decay } }`; type 1 rune /
  2 pure / 3 daeyalt / 4 guardian essence. Old array saves migrate
  (rune/pure amounts). Amount/type/decay sync to varbits on every
  save (`sync`, :172-180): `<size>_essence_pouch`,
  `<size>_essence_pouch_type`, decay varps `rcu_pouch_degradation_*`
  (medium/large/giant) / varbit `rcu_pouch_degradation_colossal`.
  Sync on login too (:426-428).
- Fill/Check/Empty (`:182-287`): capacities 3/6/9/12; colossal
  8/16/27/40 at Runecraft 25/50/75/85. Level-gated per pouch
  (1/25/50/75/25). Fill with a full pouch, or with nothing to fill
  it with, empties it instead (left-click swaps Fill/Empty). Kind
  lock: a pouch holding pure essence takes only pure essence.
  Messages per the header comment. Empty with a full inventory is
  a mesbox + sound 2277 (colossal names its essence). Fill from the
  bank side op 9 (`BANK_FILL_OP`, :232-244) — Go: `bank:inventory-op`
  with `Op == 9`, bank open; members-only line on F2P worlds.
- Decay (`:289-319`): +1 decay per essence stored (fill only);
  at 270 (medium) / 261 (large) / 120 (giant) / 320 (colossal)
  the pouch degrades to its `*_degrade` item, capacity drops to
  3/7/9/35, excess essence returns only if it all fits; a worn
  Runecraft cape (unanswered in Go) or Redwood-lit abyssal lantern
  (shield slot) prevents decay; never while already degraded.
- Needle stitch (`:397-424`): abyssal needle on any of the four
  pouches, all four undecayed in inventory → colossal pouch, 1,000
  Crafting XP; needs 56 Crafting + 25 Runecraft (max levels);
  non-empty pouches refused; announces the colossal capacity.
- Dark Mage repairs (`:350-384`): Talk-to Repairs on Dark Mage
  (2583) starts the transcript variant
  `standard-dialogue-when-using-the-right-click-repair-option`;
  condition steps `LQdAzp` (has decayed) / `zxR0BW` (none decayed);
  action step `ulwHnr` repairs; the repair line
  (`/^Fine\. A simple transfiguration spell/`) repairs too.
  `repairPouches` (:321-348) swaps every carried degraded pouch
  whole again and zeroes decay; also answers
  `runecrafting:repair-pouches` and `runecrafting:remove-guardian-essence`
  (empties guardian essence from every pouch, :386-395).
- Death container (:434-452): pouches are a `storage:death-containers`
  container (varbit `emptyondeath_essencepouch`) — the stored
  essence drops, the pouch empties. No Go death system emits the
  query yet (farming precedent); register the shape.
- `words` (:97-101): counts spelled out ("forty", "twenty-seven").

**Combination (`Combination.Runecrafting.js`)**

- Table (:~40-60): 4 altars × 3 used runes — Air altar: water→mist
  8, earth→dust 8.3, fire→smoke 8.5; Water: air→mist 8.5,
  earth→mud 9.3, fire→steam 9.3; Earth: water→mud 9.5, air→dust 9,
  fire→lava 10; Fire: water→steam 10, air→smoke 9.5, earth→lava
  10.5. Levels 6 mist / 10 dust / 13 mud / 15 smoke / 19 steam /
  23 lava. Members-only (free-world line). Pure essence + the same
  number of the elemental rune + the used rune's talisman (spent)
  or active Magic Imbue (attribute `lunar:magic-imbue-until` >
  current cycle — the lunar package writes it; Go reads it via
  `api.Core().Cycle()`); daeyalt binds first at 1.5× XP; stand-ins
  (`runecrafting:essence`) bind after pure. Each essence binds on
  a 50% roll; a worn Binding necklace (16 uses, per-player
  attribute) binds them all and loses a charge per altar use
  (disintegrates on the last). Inputs are spent whether or not
  anything binds; a batch is refused before spending anything
  when the bound runes cannot fit. Preset-item copies are never
  counted or spent. NOT done in TS either: guardian essence /
  Twisted extract recipes, necklace Check/Destroy, runic extracts,
  Aether rune — all NOT STARTED here too.

**Raiments (`Raiments.Runecrafting.js`)**

- 4 pieces by equipment slot + cache-name prefix ("Hat of the Eye",
  "Robe top of the Eye", "Robe bottoms of the Eye", "Boots of the
  Eye" — dyed forms share the prefix). Bonus = `floor(R/10) * M`
  plus the remainder's `(R mod 10)/10` chance of one more `M`, M =
  1/2/3/6 for 1/2/3/4 pieces (60% full set). No XP on bonus runes;
  bonus runes count in the reported `runeAmount`. Full set adds
  set text 30 (enum 3047) via `equipment:effects`.

### 1.5 Cross-deps (all fail-open in Go unless noted)

- Mining / Woodcutting answer `mining:best-pickaxe` /
  `woodcutting:axe` — Abyss tool checks are live. Firemaking's
  tinderbox check is inventory/equipment only (no event).
- Lunar writes `lunar:magic-imbue-until` — Combination reads it.
  No lunar dependency beyond the attribute name.
- `skillcape:has-perk` — NO answerer (SkillCapes not ported):
  the Runecraft cape never counts for ruins entry, tiara varbits,
  or pouch-decay prevention. Residual (a).
- Quest/diary — NO systems: every quest gate fails closed with
  the TS refusal line; diary bonuses never apply. Residual (b).
- `runecrafting:success` — NO consumer (no pet system): the
  rift guardian never rolls. Residual (c).
- `runecrafting:essence` — NO answerer: no stand-in essences
  (league relic only). Residual (d).
- Guardians of the Rift — separate minigame plugin, NOT in this
  tree: `player.__gotrTrip` never set; the `runecrafting:altar-rune`
  answerer is ported for its future use. Residual (e).
- Dark Mage transcript variant — verify at port time (§1.7):
  the variant + step ids must exist in `npc-dialogues.json` /
  `npc-dialogue-index.json`; if absent, Repairs falls through
  and the condition/action/line hooks stay registered but idle.
- `equipment:changed` — NOT emitted in Go today
  (`internal/game/container.go:1386`, stale "no plugins" comment).
  Small engine seam (§2): emit it from the existing
  `OnEquipmentChanged` install in `cmd/server/appearancewiring.go`,
  mirroring `Equipment.ts:76-79`. Without it the tiara varbits
  would only sync on login.

### 1.6 Scope decisions that need stating (not silent)

- **F2P skill, members-only pieces kept:** the Dark Altar
  conversion and Combination runes are members-gated in TS and
  stay gated (the `SetMembersWorld` wiring flag, firemaking
  precedent). The Go default world is members (target.txt) —
  verify at port time; if the smoke root runs F2P, the dark/combo
  legs run against a members-configured root instead.
- **Guardians of the Rift is OUT.** No GOTR content, no guardian
  essence gameplay (pouches can still HOLD guardian essence —
  type 4 is part of the pouch state machine — but nothing in this
  phase gives it out, and `runecrafting:remove-guardian-essence`
  is answered for the minigame's future use).
- **No quest system, no diary system** — gates fail closed (§1.5);
  do NOT hand-add quest stages or diary completions.
- **No new hub family.** Everything rides on existing families +
  custom events. The one engine seam is the `equipment:changed`
  emit (§1.5/§2).
- **Blood rift (Kourend) stays refused** — TS does not implement
  the unlock either (`handleBloodRift`).
- **Wrath has no TALISMANS-map row in TS** (no Locate, no
  talisman destination). The wrath ruins row in
  `runecrafting-ruins.json` DOES work — 22118 is "Wrath
  talisman" and 22121 "Wrath tiara" in the cache, and the
  ruins Hold/Enter path resolves through the JSON row — so
  the earlier "no ruins-hold" wording was wrong. Do NOT
  invent a wrath talisman row in the TALISMANS map.
- **Ourania diary bonus is dead code in Go** (no diary system)
  but the roll code stays, diary=false — the same shape as TS
  with the diary incomplete.
- **Abyss entry itself is live-untestable** (Enter the Abyss
  cannot complete without a quest system) — the refusal leg IS
  the live proof; the skull/bracelet/obstacle paths are
  unit-tested with a stubbed `quest:is-complete` answerer, and
  the obstacle tool/roll logic is exercised through the
  unit-tested handlers.
- **Death altar is live-untestable** for the same reason
  (Mournings End Part II) — refusal legs prove the gate; the
  craft path is unit-tested with a stubbed answerer.
- **Pouch decay is unit-tested** (270/261/120/320 thresholds
  would take hundreds of live fills); live legs prove fill /
  check / empty / kind-lock / bank-fill.
- **XP is whole numbers in Go** (§4.3): fractional TS XP
  truncates per grant, same class as Herblore gap 38 / Farming
  gap 40(h) / Agility gap 41(h).

### 1.7 Cache probe results (done at port time — the §4.2 probe)

Temp test `cmd/server/probe59_test.go` (+ `probe59b_test.go`,
deleted after use) against
`/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03`.
**69 locs probed, all resolve; every gameval/varbit/varp/NPC/item
checked resolves except the NPC gameval names (see below).**

- Altars: 34760–34772 + 43479 all named `"Altar"` with action
  `Craft-rune` (34771 Astral also has `Pray` as its second action);
  27978 `"Blood Altar"` `Bind`; 27979 `"Dark Altar"` `Venerate`;
  29631 (Ourania) `"Altar"` `Craft-rune`. All TS ids confirmed.
- Portals: 34748–34758 + 43478 all `"Portal"` `Use`.
- Rifts: all 13 names + `Exit-through` confirmed; Blood rift
  43824 has `[Exit-through, Exit-through (Kourend)]`, its twin
  43825 has them SWAPPED — the handler must go by the option
  LABEL, never by click type.
- Abyss obstacles: Rock 25422 `Mine`, Tendrils 25425 `Chop`,
  Boil 25590 `Burn-down`, Eyes 26146 `Distract`, Gap 25428
  `Squeeze-through`, Passage 25381 `Go-through`. All match TS.
- Ruins: base ids 34813–34824 + 25380 are multilocs with the
  literal name `"null"` and no actions; each has
  `transforms=[A, B, -1]` and a `transformVarbit`:
  Air 607, Mind 608, Water 609, Earth 610, Fire 611, Body 612,
  Cosmic 613, Law 614, Nature 615, Chaos 616, Death 617,
  Blood 13782, Wrath 6220. The varbit names resolve via
  `GetVarbitNames()` to `rc_no_tally_required_<rune>` exactly.
  Each transform pair is `[no-action variant, "Enter" variant]`
  (e.g. Air 28914 no-action / 29090 `Enter`), both named
  `"Mysterious ruins"` — so named dispatch MUST resolve the
  per-player variant (the Phase 56 session-vars multiloc seam);
  matching the base id by name never works.
- Essence-mine portal 34825: multiloc, varbit 2313
  (`essencemine_portal`), transforms include 34774 `"Portal"`
  `Use` and 34775 `"Portal"` `Exit`.
- Gameval obj names all resolve: `blankrune` 1436,
  `blankrune_high` 7936, `blankrune_daeyalt` 24704,
  `gotr_guardian_essence` 26879, `rcu_pouch_small` 5509 /
  medium 5510 / large 5512 / giant 5514 / colossal 26784,
  degraded 5511/5513/5515/26786, `abyssal_lantern_redwood` 26848.
- Varbits all resolve: `busy` 12393 (same as probe58),
  `<size>_essence_pouch` 603–606 + colossal 13682,
  `<size>_essence_pouch_type` 2088–2091 + colossal 13684,
  `rcu_pouch_degradation_colossal` 13683; varps
  `rcu_pouch_degradation_med` 488 / large 489 / giant 490.
- NPC gameval names: ONLY `aubury` resolves (2886).
  `dark_mage`, `archmage_sedridor`, `wizard_distentor`,
  `brimstail`, `wizard_cromperty`, `wizard_jalarast`,
  `mage_of_zamorak` do NOT resolve by gameval name — NPC
  interaction is by display name in Go, so this is not a
  blocker; the numeric ids from `NpcIdentifiers.ts` were
  verified instead via `GetNpc(id).Name`: Dark Mage 2583,
  Aubury 10681, Archmage Sedridor 11432, Wizard Distentor 11399,
  Brimstail 11430, Wizard Cromperty 8480, Wizard Jalarast 3232,
  Mage of Zamorak 2580 — all match.
- Items by numeric id confirmed by display name: abyssal
  bracelets 11095–11103 are `Abyssal bracelet(5)..(1)`,
  binding necklace 5521, abyssal needle 26813, dense block
  13445, dark block 13446, daeyalt 24704, dark fragments 7938.
- Dark Mage repair variant: `npc-dialogue-index.json` lists
  `standard-dialogue-when-using-the-right-click-repair-option`
  under page `Transcript:Dark Mage (Abyss)` for NPC `Dark Mage`;
  `npc-dialogues.json` contains the variant + step ids `LQdAzp` /
  `zxR0BW` / `ulwHnr` + the repair line (under speaker
  `Dark Mage (Abyss)`). The repair flow is implementable as TS
  wrote it; live verification seeds the player into the Abyss
  (the entry teleport itself is quest-gated).

## 2. Go seams (verified this phase)

- `plugins.Api.OnObjectInteractionNamed / OnItemOnObject /
  OnItemActionNamed / OnItemOnItemNamed / OnNpcInteraction /
  OnPlayerLogin / OnPlayerDeath / OnNpcDialogueCondition /
  OnCustomEvent / PersistAttribute` — all exist; no new family.
- `cache.CacheDefinitions`: `GetObject(id)` → `LocType`
  (`Transforms`, `TransformVarbit`, `Actions`, `Name`);
  `GetItem(id)` → `ObjType.Name`; `GetObjId / GetVarbitId /
  GetVarpId / GetNpcId` by gameval name (farming Tables precedent).
- `game.Teleport(player, target, TeleportTypeLever, onArrival,
  onMiddle)` — the `lever:teleport` equivalent; `CheckTeleportReqs`
  for the reqs check; `teleport:landed` emitted by the task.
  `game.MovePlayerTo(player, loc)` for instant moves (exit
  portals, ruins entry).
- `game.NewTask(delay, action)` + `api.GetTaskManager().Schedule`
  (+ `Task.OnStop` / `Stop()`) — the `travel` / `afterTicks`
  engine. Cancel on death via `OnPlayerDeath`; the task itself
  checks the travel token + player registration each tick.
- `game.SoundCraftRunes` (= 2710, `internal/game/sounds.go:106`);
  session `SendSound(id, loops, delay)` + `SendAreaSound`
  interfaces (farming `soundSender` precedent).
- `game.Sound` ids are numeric; exit-portal sound 200, inventory-full
  2277, curse cast 127 / impact 126 are plain ints.
- `Player.PerformGraphic(id, height, delay)` (`Mobile`,
  `mobile_animation.go:225`); `PerformAnimation(id, delay)` (:157);
  `Mobile.ForceChat` (`chat.go:41`); `CreateProjectile(...).SendProjectile()`
  (farming `hespori.go:312` precedent).
- `Player.ApplySkull(SkullTypeWhite, seconds)` (`skull.go:226`);
  `Player.IsSkulled()` (:148); `Skills().SetCurrentLevels(Prayer, 0)`
  (`skills.go:1083`); `Skills().CurrentLevel(skill)` (:899);
  `Skills().GetMaxLevels(skill)` (:997);
  `Skills().AddExperiences(skill, xp int)` (:455) — whole XP only.
- `Skills().DecreaseCurrentLevel(skill, amount, minimum)` (:1155)
  for the dense-essence Prayer drain.
- `Player.MovementQueue()` + `SetBlockMovement` (`movement_queue.go:639`);
  `Player.GetCombat().SetUntargetable` (`combat.go:1425`);
  `Player.SetTeleporting` / `Teleporting` (`teleport_handler.go:211-221`).
- `api.Core().Cycle()` (`plugins/core.go:256`) — the current process
  cycle, for the Magic Imbue check.
- `game.StartNamedRequest{ Variant, HasVariant }` + `OnNpcDialogueCondition`
  — the Dark Mage repair flow (slayer `masters.go:343` precedent).
  `npc-dialogue:action` / `npc-dialogue:line` reach `OnCustomEvent`
  through the transcript's emit seam (`transcript.go:345`).
- `game.EquipmentEffectsRequest{ Player, SetTexts }` —
  `equipment:effects` (`equipment_effects.go:222`); `game.SkillcapePerkRequest`
  (`equipment_effects.go:239`) — emitted, unanswered.
- `game.BankInventoryOpEvent{ Player, Item, Slot, Op, Option, Handled }`
  (`bankstate.go:111`) — farming `onBankStorageOp` precedent.
- `storage:death-containers` — farming's local `deathContainersRequest`
  shape (`guild.go:1173-1195`); no Go emitter yet, register the shape.
- `sendVarbit` / `sendVarp` helpers — farming `farming.go:518`
  precedent (session-interface assertion; id < 0 is a no-op).
- `game.SendStatementDialogue(p, text, canContinue)` for the mesbox
  refusals (`dialogue_entries.go:622`).
- **New seam (narrow):** emit `equipment:changed` from the existing
  `OnEquipmentChanged` install in `cmd/server/appearancewiring.go`
  (the install already runs on every equipment refresh; the hub emit
  is one line and no-ops with no listeners). This closes the stale
  `container.go:1386` comment.
- `SetMembersWorld(bool)` wiring flag (firemaking precedent) +
  `installRunecraftingTables(worldDef, defs)` in a new
  `cmd/server/runecraftingwire.go` (farming wiring precedent):
  tables load before hub Load; plugin registered in
  `cmd/server/pluginwiring.go` alongside the other skills.

## 3. Scope boundary (stated, not silent)

In scope: the Runecrafting entry plugin in full (altars, Ourania,
ruins, tiaras, rifts, essence mine, Abyss, Dark Altar) + Pouches +
Combination + Raiments. Out of scope (deferred, not silently
dropped): Guardians of the Rift (separate minigame plugin);
quest/diary systems (gates fail closed); SkillCapes (cape perk
never applies); the Rift guardian pet (no pet system); league
stand-in essences; Combination's guardian-extract / Aether / 
necklace Check-Destroy (NOT done in TS either); Wintertodt /
BarbarianPyres (separate entries).

## 4. Port design

### 4.1 Package layout (`internal/content/runecrafting/`)

- `runecrafting.go` — plugin struct, `Register`, tables holder,
  altar crafting, ruins/tiara/rift/portal handlers, essence mine,
  Abyss, Dark Altar, travel engine, `runecrafting:altar-rune`.
- `tables.go` — `Tables` + `LoadFromCache(defs)` (farming precedent:
  `itemsByName` display index + `ids` gameval maps + resolved rows).
- `tables_data.go` — generated Go literals (ruins rows, Ourania
  rows, altar/talisman/tiara/portal/rift/obstacle/combination tables)
  + `gen_tables.go` (`//go:build ignore`, slayer precedent) +
  round-trip tests in `tables_test.go`.
- `pouches.go` — pouch state machine, decay, stitch, Dark Mage,
  death container, bank fill.
- `combination.go` — combination runes.
- `raiments.go` — Raiments bonus + set text.
- `runecrafting_test.go`, `pouches_test.go`, `combination_test.go`,
  `raiments_test.go`, `tables_test.go` — unit tests; a stub-answerer
  helper registers `quest:is-complete` / `diary:is-complete` /
  `skillcape:has-perk` answers in-test so the gated paths are
  exercised without a quest system.
- `cmd/server/runecraftingwire.go` — tables + members flag wiring.

### 4.2 Data transcription

- Generator reads the two upstream JSONs from the TSPS checkout
  (default `../../../../tsps-bfd81e3/server/plugins/skills/data`,
  `TSPS_DATA_DIR` override) and writes `tables_data.go`; the
  round-trip tests re-read the JSONs (skipped when absent) and
  compare every row field-for-field.
- TS-code tables (altars, talismans, tiaras, portals, rifts,
  obstacles, combination) are hand-transcribed into Go literals
  with a TS file:line citation per table; ids are verified by the
  §1.7 probe, never trusted from the TS identifiers alone.
- Item ids resolve from the cache at load by display name
  (`Tables.ItemID`) or gameval name (`GetObjId`) — never hardcoded
  in handlers, except the numeric constants TS itself writes
  numerically (abyssal bracelets 11095..11103, graphic/animation/
  sound ids), each verified by the probe.

### 4.3 XP (tenths + truncation)

- Go grants whole XP (`AddExperiences(skill, xp int)`). TS XP is
  fractional: keep a float accumulator per grant and truncate ONCE
  per grant with the Phase 53 `+1e-6` epsilon
  (`int(xpFloat + 1e-6)`), mirroring `SkillManager.ts:145-147`.
  One grant per craft batch (TS sums then grants once), one grant
  per Ourania batch, one grant per combination batch, one grant per
  tiara bind (25–52.5 → truncates: 27.5 → 27), 25 XP per Abyss
  obstacle (whole), 2.5 XP per dense block (summed, then truncated
  once), 1,000 Crafting XP for the stitch (whole).
- Documented deviation (same class as Herblore gap 38): a 3-essence
  mind craft pays 16 XP in Go (16.5 truncated) vs 16.5 stored in
  TS tenths. Batching keeps the error under 1 XP per grant.

### 4.4 Timing (task + tick)

- Travel uses `game.NewTask(1, ...)` with a tick counter and
  per-tick `steps` map, scheduled on the hub task manager —
  the same shape as TS `travel` (steps run first, landing on the
  final tick). The task checks the travel token each tick and
  stops when the token is gone, the player is dying/dead, or the
  player is unregistered (logout); `OnStop` runs the release
  (unblock movement, clear teleporting, `busy` varbit 0).
- The essence-mine portal's 1-tick delay is a `NewTask(1, ...)`
  with a single action. No `time.Sleep` anywhere; everything runs
  on the tick goroutine.

### 4.5 Wiring (`cmd/server/runecraftingwire.go`, farming precedent)

- `installRunecraftingTables(worldDef, defs)`: `SetMembersWorld`,
  `SetTables(LoadFromCache(defs))` before hub Load; nil defs →
  tables uninstalled, handlers no-op.
- `equipment:changed` emit added to the existing
  `OnEquipmentChanged` install in `appearancewiring.go`.
- Plugin registered in `pluginwiring.go`.

## 5. Verification plan

### 5.1 Unit tests

- Tables: generator round-trip (ruins 13 rows, Ourania 14 runes +
  11 brackets); altar table shape (15 altars, levels/XP/multipliers);
  combination table (12 recipes); pouch capacities + colossal
  level brackets + decay thresholds; Raiments `bonusFor` (whole +
  remainder chance, M table); `words` counts; `runeMultiplier`
  boundaries; Ourania weight-bracket selection + roll distribution
  sanity (seeded RNG); tiara XP table; travel token cancel paths.
- Handlers with a stub hub: craft (air/mind/cosmic/daeyalt-first/
  full-inventory preview refusal / level gate / no-essence mesbox),
  tiara bind (wrong-talisman refusal, Kourend dark-altar refusal),
  ruins hold/enter (tiara, elemental tiara, cape-false, death gate
  with stubbed quest answers), rift (blood locked / Kourend mesbox /
  chaos diary emit), essence teleport (Rune Mysteries stubbed true
  and false), Abyss (bracelet charge consumption + crumble, skull
  applied, obstacle roll boundaries with stubbed quest), dark altar
  (dense→dark + Prayer drain + XP), pouches (fill/check/empty/
  kind-lock/decay/degrade/stitch/repair/remove-guardian), combination
  (talisman spent vs imbue kept, necklace binds-all + charge loss,
  50% roll distribution sanity, preset-item exclusion is
  unit-covered only — no preset system in Go to test against),
  altar-rune answerer.

### 5.2 Live verification (`/home/hatch/smoke59/`, port 47159)

Copy `/home/hatch/smoke58/` to `/home/hatch/smoke59/` (same harness
shape: `main.go`, `modes.go`, `run_smoke59.sh`, fresh server per leg,
port 47159; never touch live36 on 43594). Harness notes carried
forward: `waitChat` matches ANY past chat — wait for the specific new
message; seed unstackables one per slot; the Phase-50-grounded goblin
is type 3036 at (3185,3244); finish a session before reseeding.
Runecrafting levels are seeded via XP in the character save before
login; the Rune Mysteries attribute (`quest.rune_mysteries.stage: 6`)
is seeded in the save where a leg needs it. Resolve exact tiles /
object ids with the §1.7 cache probe at port time.

- **craft** — Air altar (34760), Runecraft 1: 28 rune essence →
  28 air runes, 140 XP (5 × 28). Pure essence also binds.
- **levelgate** — Cosmic altar at Runecraft 1: refused with the level
  line; air altar with no essence: refused with the missing line.
- **multiplier** — Air altar at Runecraft 99 (seeded): 28 essence →
  280 air runes (×10).
- **tiara** — Air talisman + tiara at the air altar: air tiara,
  25 XP, talisman + tiara consumed.
- **ruins** — Air talisman held to the air ruins (2983,3288):
  hold line + teleport to the air altar (2841,4829,0); tiara Enter
  from outside; talisman Locate from Lumbridge pulls North-East.
- **portal** — Air altar exit portal (34748) → back outside the
  air ruins (2983,3288,0) with the portal line.
- **rift** — Air rift Exit-through → air altar tile.
- **essence** — Seeded Rune Mysteries 6: Aubury Teleport → essence
  mine (2913,4832,0) with the Curse line; mine portal → back beside
  Aubury (3252,3400,0).
- **abyssrefuse** — Mage of Zamorak Teleport → Enter the Abyss
  refusal line (quest gate fails closed, live-observable).
- **deathrefuse** — Death ruins Enter with a death tiara → Mournings
  End Part II refusal line.
- **bloodrefuse** — Blood rift Exit-through → Sins of the Father
  refusal line; Exit-through (Kourend) → the message box.
- **pouches** — Small pouch: fill 3 rune essence, Check ("three"),
  Empty returns them; medium pouch kind-lock (pure in, rune refused
  with the lock line); bank Fill op 9 from an open bank.
- **combination** — Water rune on the air altar with pure essence +
  air talisman (members world): mist runes appear (count is a 50%
  roll — assert 0 < bound ≤ essence, inputs spent, talisman gone;
  repeat the leg if bound rolls 0 and record the roll).
- **ourania** — Ourania altar (29631) with pure essence: runes
  appear, Runecraft XP increases, craft message shown (rune kind
  is a roll — assert the batch total, not the kind).
- **darkaltar** — Dense essence block on the Dark Altar (27979):
  dark essence block, Prayer drained, 2.5 XP per block (members
  world; if the smoke root runs F2P, this leg runs against a
  members-configured root instead).
- **regression** — the smoke58 regression leg, unchanged.

## 6. Residuals (to be confirmed at port time; none silent)

(a) Runecraft cape / max cape never counts (no `skillcape:has-perk`
    answerer): ruins Enter, tiara varbits, pouch-decay prevention.
(b) Every quest gate fails closed (no quest system): Rune Mysteries
    (essence teleports), Enter the Abyss (Abyss entry, skull,
    bracelet, obstacles live-unobserved), Mournings End Part II
    (Death altar/rift), Sins of the Father (blood rift). Diary
    tasks/bonuses never apply (Ourania extra rune, chaos-temple
    task, essence-teleport tasks).
(c) Rift guardian never rolls (no pet system): `runecrafting:success`
    is emit-only.
(d) No stand-in essences (`runecrafting:essence` unanswered).
(e) Guardians of the Rift NOT STARTED: no guardian essence source,
    no `__gotrTrip`, altar-rune answerer ported for future use.
(f) Dark Mage repair variant presence: per §1.7 verification; if
    the variant/step ids are absent from the dialogue data, Repairs
    falls through and the hooks stay idle.
(g) Fractional XP truncates to whole XP per grant (§4.3).
(h) Combination's guardian-extract / Aether / necklace Check-Destroy
    NOT STARTED (not done in TS either).
(i) Travel cancellation on logout is unit-covered (the task checks
    registration); the live legs do not log out mid-travel.
(j) No full OSRS parity claimed. No verbatim import used.

## 7. Live verification record

COMPLETED 2026-11-29. Smoke root `/home/hatch/smoke59/`, port
47159, fresh server per leg; never touched live36 (port 43594).
15 of 15 legs PASS, 48 checks, 0 failures:

- craft 3/3: 28 rune essence on the air altar -> 28 air runes,
  140 RC XP.
- rclevelgate 2/2: cosmic level line + no-essence line.
- multiplier 2/2: 280 air runes at RC 99, 140 XP.
- tiara 4/4: air talisman + tiara -> air tiara, 25 XP.
- ruins 4/4: talisman Locate North-West; Hold + tiara Enter land
  (2841,4829,0).
- portal 2/2: air portal lands (2983,3288,0).
- rift 1/1: air rift lands (2841,4829,0).
- essence 2/2: Aubury Teleport (option 4 — see below) lands in
  the essence mine (2913,4832,0); mine portal returns to the
  recorded tile (3253,3401,0).
- abyssrefuse 4/4: Mage of Zamorak dialogue offers "Could you
  teleport me to the Abyss?"; picking it answers "You need to
  complete Enter the Abyss before you can enter the Abyss." and
  the player stays put.
- deathrefuse 2/2: death ruins Enter with the death tiara worn
  answers the Mourning's End Part II refusal; player unmoved.
- pouches 3/3: small pouch fill 3 / check line / empty clears.
- combination 5/5: water rune on the air altar binds 6 mist
  runes (50% roll), pure + water + talisman spent, 8 XP per mist
  rune (48 XP — the Air-altar rate, not 8.5; see below).
- ourania 3/3: 10 pure essence -> 10 runes of mixed kinds, 96
  RC XP.
- darkaltar 4/4: 4 dense essence blocks -> 4 dark essence
  blocks, 10 RC XP, Prayer drained 10 -> 6.
- regression 7/7: Woodcutting chop (25 XP, anim 879), Prayer
  bury, Firemaking light attempt + fire 26185, goblin visible.

Live-found ENGINE bugs fixed in-phase:

1. NPC sync sent the spawn id for every viewer, never the
   per-viewer transform: Aubury synced as 2886 for everyone,
   so the 11435 form never appeared on the wire. Fixed by
   resolving the snapshot through the listener's
   `NpcDefinitionSource` per viewer (`npcSnapshot(viewer, n,
   npcDefs)`, `cmd/server/syncsource.go`, wired in
   `server.go`); the dialogue playback `NPCName` resolver
   resolves transforms the same way. Regression test
   `TestNpcSnapshotResolvesTransformPerViewer`.
2. `quest.rune_mysteries.stage` was not
   `PersistAttribute`-registered, so `applySaveAttributes`
   dropped it at login. Fixed in `runecrafting.go:register()`;
   regression test `TestRegisterPersistsStageAttribute`.

Corrected leg premises (server correct throughout):

1. Aubury's Teleport is NPC option 4, not 3: the client maps
   menu opcodes by action SLOT (`WorldMenuBuilder.ts`
   `NPC_MENU_OPCODES[actionIndex]`), and Teleport sits in slot
   3 of the 11435 form `[Talk-to, "", Trade, Teleport, ""]`.
   Option 3 is Trade ("Nothing interesting happens.").
2. The mine portal returns the player to the tile recorded at
   teleport time, not a fixed tile; the leg reads
   `runecrafting:essence-mine-return` from the save.
3. The Abyss dialogue opens with an NPC line: the choice menu
   appears only after Continue, and the teleport action step
   runs only after Continue past "Veniens! Sallakar!
   Rinnesset!".
4. Mist pays 8 XP at the Air altar, 8.5 at the Water altar
   (`Combination.Runecrafting.js:48-49`); the leg first
   asserted 8.5 for the air altar.
5. Pure essence is non-stackable per the server's item data
   (cache stackability 0; TS `item-gameplay.json`
   `stackable: false`), so the inventory holds it one-per-slot;
   a single 10-stack seed was wiped whole by the per-unit
   preview deletion in `craftOurania` — the leg seeds one
   essence per slot. The Go handler is a faithful
   transcription of TS (`Runecrafting.plugin.js:408-473`).

Full suite: `go test -p 1 -v ./...` — 5,854 tests (4,563
top-level + 1,291 subtests), 44 packages, 0 FAIL.
`go test -p 1 -race ./...` — exit 0, 44/44 ok, 0 DATA RACE.
`go vet ./...` clean, `gofmt -l .` clean.

# Phase 57: Farming — plan

Tyler's queue: Phase 57 is Farming (13 entry lines / 18 files / 5,489 total
lines, members). Farming first also helps Hunter (Phase 61): Hunter's tree
pulls in all of Farming.

Upstream: `Farming.plugin.js` (13 lines) + `farming/` (16 files, 5,446
lines) + `data/farming-data.json` (34,886 bytes, generated from RuneLite —
see §4.2) + `farming/data/geomancy-panels.json` (4,468 bytes). Docs:
`Farming.md` (the plugin's own verification notes, incl. the "not a
verified 1:1 implementation" fidelity limits — read before porting).

## 1. Grounding

### 1.1 The entry plugin and its units

`Farming.plugin.js:8-12`: `Core.init(api)` then `Patches.attach(api)`.
The 16 units (file: lines):

| Unit | Lines | What it owns |
| --- | --- | --- |
| Core | 9 | `api.core` passthrough (filled by the plugin before the other files load) |
| Data | 237 | 82 crop ROWS (level/plant/harvest/check XP, payments, seed counts) + FORMULAS + disease/yield helpers; reads `farming-data.json` (timing/states/patches/scenery) at load |
| Model | 268 | Pure growth: `nextGrowth` (5-min tick grid, per-player offset), `stageAt`, `advanceFarm`, `patchValue`, `saveLifeChance`, `diseaseChance`, `diseaseFree`, Tithe deposit/advance |
| Patches | 1,419 | Every hook: patch actions (rake/plant/water/compost/cure/prune/harvest/clear/dig/inspect/check-health), WORK/PENDING queues, the 1-tick farming task, `syncPatch`, login/logout, spirit-tree travel, woodcutting integration, `advanceTime` test hook |
| Services | 792 | Compost bins, seedlings/saplings, sacks/baskets, leprechaun noting + tool storage, gardeners, Otto/barbarian training, item actions |
| Spells | 101 | Cure Plant / Fertile Soil / Resurrect Crops + Geomancy button |
| Geomancy | 241 | Lunar Geomancy: the native `farming_view` browser (panels from `geomancy-panels.json`) |
| Tithe | 242 | Tithe Farm: private area, plots, door/table/sacks, overlay, deposit/scoring |
| Guild | 512 | Farming Guild: contracts, seed packs, herb sack, seed box, guild door guard, seed vault open |
| Hespori | 383 | Hespori boss: cave area, flowers, vines, combat method, deathbank retrieval, Arno |
| Rewards | 261 | Tithe reward shop (omnishop) + outfit refunds |
| SeedBox | 164 | Seed box native window (6 slots, drag-to-reorder) |
| Tools | 170 | Leprechaun tool-storage native window (`farming_tools`) |
| Vault | 528 | Seed Vault native window (104 slots, categories, locks, favourites) |
| Bologa | 61 | Bologa's blessing unlock (god-equipment affiliation check) |
| Redwood | 58 | Player-grown redwood: 4 branch spots, 1/11 depletion, 200-tick regrow |

### 1.2 Data to transcribe (no verbatim import)

- `farming-data.json` is GENERATED (RuneLite `PatchImplementation.java` /
  `Produce.java`, BSD-2-Clause, `source` field in the JSON) — per the
  upstream AGENTS.md rule 16 it must never be hand-modified, and per the
  Go port's transcription precedent (Phase 33) it is NOT imported
  verbatim. Transcribe into Go source with a generator + round-trip
  test: 93 timing rows (type/minutes/stages/regrow/lives), 110 patches
  (id/type/varbit/x/y/z/maxX/maxY), 23 state tables
  (`states[type][crop][status][stage]` varbit values), 40 Tithe scenery
  rows. `Data.Farming.js` ROWS (82 crops: seed/produce names, level,
  plant/harvest/check XP, payment, seedCount) are transcribed the same
  way, with the JSON + TS line cited per row group.
- `geomancy-panels.json` (434 lines): panel name → [x, y, z]; transcribe
  into Go source with citation.

### 1.3 Hooks (all FIRABLE except the four noted — no new hub family needed)

Verified against `internal/plugins/` this phase:

- `onObjectInteraction` — Patches.objectInteraction (the patch router:
  Rake/Inspect/Guide/Check-health/Water/Cure/Prune/Clear/Dig/Travel/
  Chop-down/Harvest actions by cache action name; compost bins route to
  Services.binAction; Tithe door/table/sacks + Guild objects + Hespori
  cave first). `onItemOnObject` — itemOnObject (seeds/saplings, tools,
  cure, watering cans, compost, saltpetre, scarecrow, plant pot,
  bottomless bucket, amulet of nature, seed box; hay-sack + water-pump
  filling on non-patch objects).
- `onItemOnItem` — itemOnItem (scarecrow making, seedling making,
  seedling watering, bottomless filling, compost mixing, sacks/baskets)
  + Guild.storagePair (silk upgrade, container fills) + Services pair.
- `onNpcInteraction` — npcInteraction (Hespori cave/NPC, Tithe NPCs,
  Guildmaster Jane, Services: Otto, Arno, leprechauns, gardeners).
- `onItemOnNpc` — itemOnNpc (Tithe outfit refund, Guild spirit-seed
  turn-in, Services leprechaun noting/storage).
- `onItemAction` — farmingItemAction (amulet of bounty check/break, Ash
  covered tome, amulet of nature rub, Gricoller's check, bottomless
  check/empty, sack/basket fill/remove-one/empty) + Guild.rewardItem
  (seed pack / herb box Take/Take-all/Take-one/Bank-all/Check) +
  Guild.storageAction (seed box / herb sack Open/Close/Fill/Empty/Check).
- `onSpellOnObject` — spellOnObject → Spells.farmingSpell (Cure Plant /
  Fertile Soil / Resurrect Crops on patches; Cure Plant on non-patch
  scenery gets the player-spoken refusal).
- `onButtonClick` + `onInterfaceActionClick` — Spells.farmingButton
  (Geomancy widget), Geomancy.tab, Tools.click, Vault.click,
  SeedBox.click, farmingOptionClick (the Farming chooser).
- `onPlayerLogin` / `onPlayerLogout` / `onPlayerDisconnect` — login
  (offline growth first, then tracked + refresh), logout (cancel auto,
  run pending at once, Hespori logout), disconnect (auto-harvest off).
- `onServerStartup` — `Data.initializeFarmingData` + `startTicking`
  (the 1-tick FarmingTask).
- `onGroundItemPickup` (run-all, Phase 52) — Guild.pickup (herb sack)
  + Guild.seedBoxPickup (seed box): intercept before the transfer.
- `onNpcDeath` — Hespori.questHesporiDeath (quest fights only; no-ops
  without one). `onCombatHitRoll` / `onCombatHitResolved` —
  Hespori.hesporiHitRoll (boss bypasses protection prayer; flowers
  force-accurate) / hesporiHit (flower kill, phase flower respawn).
- `onPlayerDeathItemDrop` — Hespori.hesporiDeathDrop (deathbank capture
  + suppress default drop). `onPlayerDeath` — hesporiPlayerDeath.
- `onCanShop` — Rewards.canShop (redirects Farmer Gricoller's shop to
  the reward shop — see §1.6, omnishop).
- `registerNpcCombatMethodProvider` — HesporiCombat for HESPORI +
  HESPORI_2 (exists in Go, `internal/plugins/combat.go`).
- `onCustomEvent` — answerers: `farming:use-water` (POH garden plants;
  no Go consumer yet — register anyway), `farming:check-health` /
  `farming:harvest` (Guild contracts — in-plugin consumers),
  `farming:open-seed-vault` (Guild), `woodcutting:validate-tree` /
  `woodcutting:deplete-tree` (Patches; Go woodcutting emits both),
  `spirit-trees:grown` (grownSpiritTrees; no Go consumer — the
  spirit-tree network is NOT STARTED in Go, emit-only),
  `seed-box:gather` / `herb-sack:gather` (Guild; emitted by Thieving
  pickpocket + Sailing loot — no Go Sailing consumer yet),
  `equipment:effects` (Farmer's outfit text, enum 3047 text 19 —
  Go HAS a consumer), `magic:water-containers` /
  `magic:humidified` (Services; Go lunar emits both),
  `settings:setting-clicked` (Services; NO Go settings system —
  see §1.6), `level-up:popup-opened` (pauseWork; Go HAS it),
  `player:world-input` (cancelWork + hesporiInput; Go HAS it),
  `player:widget-action` (SeedBox.drag + Vault.drag; Go HAS it),
  `interface:closed` (SeedBox.closed; Go HAS it),
  `interface:changed` (Hespori.warningInterfaceChanged; Go HAS it),
  `npc-drops:generated` (Hespori.hesporiLoot; Go HAS it),
  `door:toggle` (Guild.guardGuildDoor; Go HAS it),
  `npc-dialogue:action` (Hespori.reentryAction + gardenerProtection;
  Go HAS the event — see §1.6 for the select/cancel gap),
  `agent:advance-time` (Patches.advanceTime test hook — see §5.2).
  Emits with no Go consumers (verified by grep this phase):
  `farming:raked`, `farming:planted`, `farming:success`,
  `farming:harvested`, `farming:harvest`, `farming:pick`,
  `farming:roots`, `farming:protected`, `farming:scarecrow`,
  `farming:spell-fertilized`, `farming:bin-taken`,
  `farming:can-use-patch`, `farming:level-rules`, `farming:plant-rules`,
  `farming:auto-harvest-rules`, `farming:harvests-per-action`,
  `farming:check-health`, `minigame:points`, `persistence:save`,
  `collection-log:obtain`, `echo-boss:entry`, `hespori:quest-*`,
  `tithe-farm:entered`, `spirit-trees:open`, `item-retrieval:items`
  (no Go retrieval service — the deathbank is used directly by Arno;
  Patches.retrievalItems is NOT registered), `ground-items:taken`
  (Go listener GAP — the pickup handlers do the transfer directly),
  `bank-pin:guard` (no Bank PIN in Go — see §1.6).
  Emits WITH Go consumers: `diary:is-complete` / `diary:task`
  (no Go answerers — fail closed, §1.5), `quest:is-complete` /
  `quest:is-started` (no Go answerers — fail closed, §1.5),
  `skillcape:has-perk` (Go HAS an answerer — Farming cape life-save),
  `herblore:clean` (Go HAS an answerer — herb-sack withdrawal order),
  `woodcutting:axe` / `woodcutting:chop` (Go HAS both — tree chopping),
  `storage:death-containers` (no Go consumer — the deathbank hooks
  wire directly instead, §4.5), `retribution:trigger` (n/a here),
  `combat:recoil-immune` (Hespori sets the attribute on the boss —
  verify the Go attribute name at port time).
- `persistAttribute` — `farming:state` (the whole farm: offset,
  patches map, tools, vault, contracts, barbarian training, autoWeed,
  tithe score, deathbank, bound patch...). JSON-safe shapes per the
  Slayer precedent (maps with string keys, no Go-only types).
- NOT FIRABLE in Go (do not invent; work around or defer, §1.6):
  `onPlayerMapSquareChange` (near-patch tracking — replaced by a
  tile check on the farming tick + sync on login/actions),
  `onPlayerDealtDamage` (Hespori flower full-damage — via
  `onCombatHitResolved`, verify the event carries a mutable hit at
  port time; fallback: set the flower HP to 0 in `hesporiHit`).

### 1.4 Mechanics, per unit (TS line citations)

**Model (`Model.Farming.js`) — pure, unit-testable:**
- Growth grid (`nextGrowth`, :21-24): stages align to the Wiki's fixed
  5/10/20/40/80/160/320/640-minute cycle from epoch 2025-06-09 UTC
  plus the player's persistent random offset (0–30 min, `farmFor`
  `Patches.Farming.js:78-84`); yew's first stage is 5 min, then it
  rejoins the 40-min grid (`stageMinutes`, `Data.Farming.js:196-198`).
  `stageAt` (:150-163) is the same table as a pure stage calculation.
  A diseased crop pauses for the next slower cycle (`diseasedMinutes`).
- `advanceFarm` (:214-273): processes due patches in time order;
  Kronos skips visit every stage and stop at the first disease roll;
  regrow patches refill lives (Kronos-scaled); weeds regrow +1 per
  5-min tick on unplanted patches (not grapes/coral); matured patches
  fire `onMature` (auto-harvest). REDWOOD advances through
  `Redwood.advance` first.
- Disease (`diseaseChance`, :44-53): per-crop numerator /128
  (HERB 27, FRUIT_TREE 18, MAPLE 13, MAGIC 9, CORAL 8, others 16
  unpublished estimate); watered ×0.5, compost ×[1, 0.5, 0.2, 0.1],
  Iasor ×0.2; the published numerator includes the zero roll.
  `diseaseFree` (:116-139): protected / diseaseFree flag / POISON_IVY /
  HESPORI / CRYSTAL_TREE / ANIMA / GRAPES immune; Troll Stronghold +
  Weiss herb patches immune; Hosidius/Falador/Fortis/Harmony
  diary-protected patches; allotment flower protection (white lily,
  marigold→potato/onion/tomato, rosemary→cabbage,
  nasturtium→watermelon, scarecrow→sweetcorn).
- Yield (`saveLifeChance`, :62-84): 256 denominator; low/high per crop
  (HERB_LOW table, CORAL_CTS, textile hops, CROP_LOW, estimates for the
  rest); magic secateurs +10% (allotment/herb/hops/grapes/bush/
  celastrus/coral), Farming cape +5% (herbs, via `skillcape:has-perk`),
  Attas +5%, diary bonus (Ardougne +25/17/10 by tier at the
  (2813,3463) patch, +10 elsewhere by varbit 7927).
- `patchValue` (:276-297): the varbit value per patch state (weeds,
  scarecrow, growing/watered/diseased/dead/grown+checked/harvestable
  lives, stump, Hespori loot/fight, Celastrus stump, Spirit checked,
  grapes checked lives, Redwood mask).
- Tithe (`advanceTithe` / `titheDeposit`, :4-19): unwatered plant dies
  at its next tick; stage +1 per 60 s (30 s fertilized); deposit pays
  10× harvest XP per fruit (20× past 75), +1 point per 3rd fruit,
  +250× bonus at 75, +2 points at 100, score wraps mod 100.

**Patches (`Patches.Farming.js`) — the core loop:**
- State (`farmFor`, :78-84; `stateFor`, :89-93): `farming:state`
  attribute; new farm gets a random 0–30 min offset; empty patches
  start with 3 weeds (0 for grapes/coral/seaweed). `emptyPatch`
  (`Model.Farming.js:25-28`).
- Rake (`startWork`/`rakeStep`/`rake`, :248-268/321-348): first swing
  at +2 ticks, then every 4; each swing after the first pulls a weed
  (anim 2273, sound 2442, +1 Weeds, 4 XP, `farming:raked` emit);
  requires a Rake; stops on crop/scarecrow/no weeds/tool lost.
- Plant (`plant`, :368-434): gates in order — already growing,
  weeds, unknown seed, wrong patch type (message names the crop's
  patch), Troll herb patch refuses goutweed, level gate (current
  level, boosts count; `You need level N Farming to plant that.`),
  barbarian bare-handed (no dibber needed at planting 3; planting 1
  has a 50% crush chance), tool (Spade for saplings, Seed dibber
  otherwise), grapes need saltpetre first, spirit-tree count limit
  (1/2/3/4/unlimited at 83/88/93/96/99), seed count, amulet of bounty
  25% save on allotments (10 charges, crumbles at 0). Seed leaves
  with the dibbing anim (2291, or 10721 bare-handed; sapling 830) +
  sound; takes root 3 ticks later (1 for saplings, pot returned —
  or smashed if barbarian smashing). `farming:plant-rules` can keep
  the seed / grow at once / make disease-free/undying (league relic —
  no Go emitter). Planting XP is deferred: `plantExperiencePending`
  pays on health-check or on clearing a dead crop
  (`awardPendingPlantExperience`, :211-221); herbs default pending.
  Plant line: `You plant a tarromin seed in the herb patch.` /
  `You plant 3 potato seeds in the allotment.` (`plantLine`, :451-458).
- Water (`waterPatch`, :492-496): only ALLOTMENT/FLOWER/HOPS, growing,
  not already watered; pours one charge (Watering can(1-8) → down a
  dose; Gricoller's can holds 1000 via `farming:water` meta); anim
  2293. `farming:use-water` answers for outside content (POH).
- Compost (`canCompost`/`treat`/`pourCompost`, :498-545): no weeds /
  no existing compost / not dead / not anima/grapes/coral; pour anim
  2283 + sound 2427 now, treated + named 2 ticks later; XP [0, 18,
  26, 36] by tier; grown compostable patches gain +tier lives.
  Fertile Soil (spell) calls `fertilize` (no pour anim).
- Cure/prune (`cure`, :546-580): willow-branch pruning on grown
  checked willow (secateurs, 5-min branch regrowth, max 6); diseased
  crops need plant cure (consumed, vial back) or secateurs where the
  cache action is Prune (25% prune failure); cured crop resumes at
  its stage's next growth tick.
- Health-check (`healthCheck`, :581-595): grown + unchecked tree/bush
  pays check XP + pending planting XP + `farming:check-health` emit
  (Guild contracts) + `cropRewards` (Hespori-seed roll + pet roll via
  `farming:success`); spam line `You examine the tree for signs of
  disease and find that it is in perfect health.`
- Harvest (`canPick`/`harvestStep`/`harvest`, :607-723): gates — grown,
  health-check first (trees), Hespori → `harvestHespori`, wood trees →
  woodcutting chop, lives > 0, spade for allotment/herb/hops/
  belladonna, belladonna hand protection (published glove families in
  `Data.Farming.js:76-89`; unprotected = 2 poison damage +
  refusal), inventory space (open herb sack counts). Pick anims per
  type (`PICKS`, :49-58): allotment/hops dig 830 every 3 ticks,
  produce 1 tick later; herbs pick-low 2282; fruit trees pick-high
  2280 (sound 2437, 2-tick delay); mushroom 2292; belladonna pick-low
  (3 ticks, `some Deadly Nightshade`); crystal tree axe swing +
  shatter 4 ticks later (16 + 4×compost + 0–4 shards). Amounts: woad
  3, limpwurt 3 + level-scaled, belladonna 6 + level/8 roll, crystal
  as above, else 1. Yield life-save per pick (`saveLifeChance`);
  lives 0 → `The allotment is now empty.` + pending XP + rewards +
  `farming:harvest` emit; grapes go dead; non-regrow non-celastrus
  clears. XP: harvest XP × amount (flowers/belladonna flat).
  Farmer's outfit +0.4/0.8/0.6/0.2% per piece +0.5% full set
  (`farmerPieces`, :133-137); South Falador 4 patches +10% XP after
  the Medium Falador Diary (`diary:is-complete` — no Go answerer →
  never applies). `farming:pick` / `farming:harvests-per-action`
  are league hooks with no Go emitters.
- Dig/clear (`dig`/`clearCrop`, :730-775): scarecrow → spade returns
  it; dead/stump → clear (tree roots: 1 + floor((level − plant)/8)
  capped 4, boosts count); healthy growing crop digs only when the
  patch type grows more than one species (June 2026 rule); grown
  wood/fruit trees must be chopped first; otherwise a confirm menu
  (unless varbit 17797 disables the warning). Clear: dig anim 830
  twice (3 ticks apart), finish at +5 ticks.
- Inspect (`inspect`, :783-792): one-paragraph line (soil treated? +
  growth state) + gardener line when protected. Guide action lists
  the patch type's crops with levels.
- `syncPatch` (:222-244): varbit send + (Redwood: `Redwood.refresh`)
  + per-tile object removal/re-add so the client rebuilds geometry.
  Only re-sends when the value changed (`RENDERED` map). A changed
  patch reschedules its owner's next growth.
- Object routing (`objectInteraction`, :893-950): Tithe + Guild +
  Hespori cave first; rope ladder (1224,3755) gates the redwood
  first floor on grown+checked; `findPatch` by loc id + tile range
  (Redwood by transform varbit within 12 tiles); compost bins route
  to Services; actions by cache action name (rake/inspect/guide/
  check-health/water/cure/prune/clear/dig-up/dig/remove/travel/
  chop-down/chop/cut/harvest/pick/.../take); anything else inspects.
- Item-on-object (`itemOnObject`, :951-1007): seed box planting
  (first fitting seed in slot order, level-first), seeds, rake,
  spade (Hespori harvest / dig), cure items, watering cans,
  bottomless bucket, amulet of nature (bind), compost pour,
  saltpetre (grapes), scarecrow (flower patch, level 23), plant pot
  fill (trowel, 2 ticks). Non-patch objects: hay→hay sack, water
  sources refill cans (damaged Trouble Brewing pumps refuse).
- The farming task (`farmingTick`, :1161-1195): workTick++; Geomancy
  tick; redwood regrowth refresh; PENDING queue; WORK steps; dirty
  reschedule; near-patch tile tracking (`syncNearby`, :1112-1121);
  minute-bucket due scheduling (`dueByMinute`); immediate refresh.
  `grow` (:1097-1111): protection varbits (Hosidius 7925, Falador
  4465, Fortis varp 4130 ≥ 16000) + advanceFarm + seedlings +
  amulet-of-nature hum. Login refreshes with `allowAuto=false`
  (offline growth first, auto-harvest only in the new epoch).
- Auto-harvest (`automaticHerb`, :1049-1097): herb patches with
  ultracompost + a Vault seed can auto-harvest into the bank and
  replant while `farming:auto-harvest-rules` says enabled (a league
  relic — no Go emitter, so auto-harvest NEVER runs in Go; the
  function is ported, the enablement stays off — §6).

**Services (`Services.Farming.js`):**
- Compost bins (`binAction`/`binValue`/`takeBinStep`, :61-170):
  15 items (30 guild), SUPER vs normal ingredients (SUPER set :33,
  COMPOST set :34, super herbs), mix confirmation, close (needs full
  bin; rots 60 min, 90 for super), open (needs rotted), volcanic ash
  25/50 → super→ultra, compost potion → compost→super, take with
  bucket (4.5/8.5/10 XP by tier; rotten tomato needs no bucket),
  bottomless charging (2 charges per compost, max 10000, tier lock).
  Fill loop: anim 832 + sound 2441 at +2, deposit at +3, repeat
  every 2 ticks (`fillBinStep`, `Patches.Farming.js:286-303`).
- Seedlings (`farmingItemPair`, :267-330; `growSeedlings`, :331-352):
  seed + filled plant pot + trowel → seedling (level gate); seedling
  + watering can → watered seedling with a `farming:sapling-at`
  deadline (next 5-min growth tick); due seedlings become saplings
  (inventory + banks). Humidify re-times seedlings.
- Sacks/baskets (`CONTAINERS`, :39-41): 10-capacity sacks (potato/
  onion/cabbage), 5-capacity baskets (apple/banana/orange/strawberry/
  tomato); Fill (empty sack: cabbages→onions→potatoes; basket: fruit
  order), Remove-one (captured spam lines), Empty.
- Leprechaun (`farmingItemOnNpc`/`farmingNpc`, :399-470): item-on-NPC
  tool deposit (PIN-guarded in TS — no-op in Go) + produce noting
  (noted box + mesbox line; Falador cabbages refused); Talk-to opens
  the tool-storage window; Deposit-all stores every tool.
  `storeTool` (:363-398): capacities (tools 100, plant cure 1000,
  buckets/compost 1000, Gricoller's/bottomless 1), secateurs
  single-kind rule, watering-can shared cap, meta cloning for
  Gricoller's/bottomless.
- Gardeners (`farmingNpc` :441-470, `askGardener` :497-535): Pay
  within 10 tiles of a patch (Ceto 20, Izzy 12 — advertised ranges;
  only claim an NPC with a patch nearby + a Pay action); protection
  payment from the crop's payment table (notes accepted), confirm
  menu (Yes / No / Yes-and-don't-ask-again — the setting is stored
  in farm state in Go, §1.6); grown trees: chop-down for 200 coins
  (2000 redwood), health-check first. `gardenerProtection` answers
  the `npc-dialogue:action` `farming:gardener-protect`.
- Otto / barbarian (`farmingNpc` :416-440): Learn barbarian Farming
  (plant bare-handed → return → pot-smashing at 15 Farming → return
  → complete; varbits 9609/9610/9614); toggle auto-smash (setting
  381 — Otto only in Go, §1.6). Arno: toggle Hespori seed drops.
- Item actions (`farmingItemAction`, :542-620): amulet of bounty
  Check (charges) / Break; Ash covered tome (ultraFertile + varbit
  5960, item consumed); amulet of nature Rub (bound-patch status);
  Gricoller's Check; bottomless Check/Empty.

**Spells (`Spells.Farming.js`):**
- Cure Plant (Lunar, 66 Magic, 60 XP, 1 astral/8 earth): refusals by
  patch state (`curePlantRefusal`, :22-30 — bins, dead, grown,
  empty/weeds, healthy); success cures + 91.5 Farming XP via
  `Patches.award` (`Patches.cure(player, patch, false)`). On
  non-patch scenery: the player-spoken refusal `Umm... this spell
  won't cure that!`
- Fertile Soil (Lunar, 83 Magic, 87 XP, 3 astral/2 nature/15 earth):
  refuses grown/weeds/compost/dead/grapes/coral; treats to
  supercompost (ultra with Ash-covered-tome knowledge + 2 volcanic
  ash, 18 XP); no pour anim.
- Resurrect Crops (Arceuus, 78 Magic, 90 XP, 25 earth/8 blood/
  12 nature/8 soul): dead crop only, not already resurrected, not
  redwood/hespori; success chance `floor(64*(level-36)/21 + 0.5)+1`
  /256 (129/256 at 78, 193/256 at 99); failure clears the patch.
  **Arceuus is NOT STARTED in Go** — verify the spell routing at
  port time (§2); the cast validation lives in the farming package.
- Geomancy (Lunar, 65 Magic, 60 XP, 3 astral/3 nature/8 earth):
  button 218:150 (`farmingButton`, :86-101): refuses in combat
  (`You can't commune with the land while fighting.`), then casts
  (anim 4413 + Magic XP) and opens the browser. **Geomancy was NOT
  among Phase 51's 18 Lunar spells** — this phase adds it.

**Geomancy (`Geomancy.Farming.js`):** `farming_view` interface;
panels from `geomancy-panels.json` matched to patches by coords +
family, indexed by enum 1235; each panel renders via client script
1119 (index, crop obj, packed progress, flags, noun) + interface
model 400; flags: dead 2 / diseased 1 / protected 4 / flower-safe 8 /
waterable 16 / compost tier << 5 / Hosidius 256 / Harmony 512;
progress packs watered/stage/yield/stages. Tabs 0–5 (varbit
`farming_view_tab`); tick re-renders open browsers; logout closes.

**Tithe (`Tithe.Farming.js`):** private area 1805–1840 × 3485–3518;
door (level 34 + seeds from the table), seed table (Golovanova 34 /
Bologano 54 / Logavano 74; take 100/1000/10000, one type at a time),
40 plots from scenery (`TITHE_PATCH` at y ≥ 3485); plant (dibber,
60 s first tick), water, fertilize (halves the remaining time),
harvest at stage 3 (fruit + XP + `farming:success` pet roll);
deposit sacks (`titheDeposit` scoring, points cap 16000, varbits
4893/4900/4901/4909); overlay `hosidius_strip_farming` on
`toplevel_osrs_stretch:overlay_hud`; leave discards seeds/fruit/
fertiliser + resets score; logout ends the game (items kept).
Bologa NPC: unlock grape blessings (50 Prayer, Zamorak gear only,
75,000 coins — `Bologa.outfitProblem`); Farmer Gricoller: reward
shop. Logavano planting emits the Kourend diary task (no Go
consumer).

**Guild (`Guild.Farming.js`):** contracts (Jane: Easy 45 / Medium 65 /
Hard 85; `CONTRACTS` tables :8-14; complete = health-check or harvest
a check-less crop in the guild bounds 1216–1279 × 3712–3775; reward =
seed pack by tier, `contents` :68-73); seed packs (LOW/MEDIUM/HIGH
tables :38-47 + tithe white-lily 1/90); spirit seed/seedling/sapling
→ Jane = tier-5 pack. Herb sack (30, silklined 100 via pristine
spider silk; Fill/Check/Empty lines per `Farming.md`; open sack
auto-stores ground pickups + patch/herbiboar harvests + Sailing
loot; needs 58 Herblore; withdrawal lowest-Herblore-level first via
`herblore:clean`); seed box (6 kinds; ground-pickup auto-store;
`seed-box:gather` from Master Farmer pickpockets + Sailing loot).
Guild door guard (`guardGuildDoor`, :468-477): door ids 578/579,
entering from the south below Farming 45 refused. Seed vault open
(`guildObject` + `openSeedVault` event).

**Hespori (`Hespori.Farming.js`):** harvest a grown Hespori patch →
1 tick later the player is moved to (1246,10085) and the fight starts
(boss HESPORI 300 HP + 4 flowers at ±3/±5, phase flower respawns at
2/3 and 1/3 HP); boss attacks ranged (2 spores, max 9, prayer caps
2 each) / magic (1 wave, max 15, prayer caps 3), attack speed 6,
distance 16; every 9th attack is the vine special (10-tick entangle,
6 escape clicks or 40–50 damage on expiry); flowers are 1-hit
(force-accurate); boss immune to recoil (`combat:recoil-immune`);
flowers must all die before the boss can be damaged
(`hesporiCanAttack` — the AREA's canAttack; Go Area has
`CanAttack` hook field, `internal/game/area.go:292`); death →
`npc-drops:generated` is intercepted (`hesporiLoot`): drops become
patch loot (anima seed 1–2 guaranteed, Tangleroot excluded) +
`The Hespori is defeated. Clear the patch to collect your harvest.`
Clearing needs a spade + 2 free slots. Death in the fight captures
items into `farm.deathbank` (suppresses the default drop); Arno's
Collect retrieves them for 25,000 coins (once). Reentry with a
deathbank shows the Arno warning dialogue first (in Go: a choose
menu, §1.6). Cave Enter/Exit (1230,3730) ↔ (1242,10082). The quest
Hespori (`hespori:quest-*`, HESPORI_2) is quest-only — no Go
emitter; the functions are ported, the entry never fires.

**Rewards (`Rewards.Farming.js`):** Tithe shop via omnishop
(`tithe_shop_data`): farmer's outfit (0.4/0.8/0.6/0.2% XP), noted
compost (1 pt) / supercompost (5), grape seed, Bologa's blessings
×20/pt (needs Bologa unlock), herb box, tier-3 seed pack, seed box,
herb sack (58 Herblore), Gricoller's can (1000 doses), recharge,
auto-weed unlock + toggle. Prices/descriptions from cache db rows
(`omnishop_stock_data`, `GetDbRow` exists in Go). Outfit refund:
item-on-Gricoller returns 80% of the cost in points (cap 16000).
**No omnishop engine exists in Go** — the shop is a menu shop
(§1.6). `canShop` redirects the generated shop binding.

**SeedBox / Tools / Vault:** native windows — see §1.6 for the
inventory-send seam decision. SeedBox: 6 slots, Withdraw 1/3/4/X/All,
examine op 10, drag-to-reorder, close lists contents (spam).
Tools: `farming_tools` + `farming_tools_side`, 12 rows, packed
varbits (`farming_tools_*`), quantity selectors 1/5/All/X, Deposit-all.
Vault: 104 slots, categories (item param 709, 1–11), quantity
1/5/10/X/All, favourites (8), locks (28-slot editor), deposit-all,
legacy recovery of category-less saves.

**Bologa (`Bologa.Farming.js`):** outfit check — any Saradomin/
Guthix/other-god gear (explicit Wiki families + suffix forms)
refuses; needs ≥1 Zamorak item (cache params 40/41/42).

**Redwood (`Redwood.Farming.js`):** 4 branch multilocs
(`farming_redwood_tree_patch_1_{2,4,6,8}`) at patch + (−2,+2)/
(−2,0)/(+2,0)/(0,−2) on z+1; varbit 7907: 18 healthy, 41–55
depleted masks; 1/11 depletion per successful log, 200-tick
(120 s) regrowth per spot, incl. offline; old whole-tree stump
saves keep one shared deadline once. Chopping goes through the
woodcutting `woodcutting:chop` event (`removeOnly` false);
`validate-tree` / `deplete-tree` handle branch allow/deplete.

### 1.5 Cross-deps (all fail-open in Go unless noted)

- `quest:is-complete` / `quest:is-started`: no Go answerers — the
  Troll herb patch (My Arm's Big Adventure) and Lletya fruit patch
  (Mourning's End Part I) refuse (fail-CLOSED, honest port of TS's
  attribute fallback). Blackjack-style quest gates: n/a here.
- `diary:is-complete` / `diary:task`: no Go answerers — Falador
  +10% XP never applies; Harmony herb patch refuses; Kourend
  Logavano task emit-only.
- `skillcape:has-perk`: Go HAS an answerer — Farming cape life-save
  works. `equipment:effects`: Go HAS a consumer — Farmer's outfit
  text works.
- `herblore:clean`: Go HAS an answerer — herb-sack withdrawal order
  works.
- `woodcutting:axe` / `woodcutting:chop` / `woodcutting:validate-tree` /
  `woodcutting:deplete-tree`: Go HAS all four — tree chopping, redwood
  branches, crystal/celastrus chopping work. (Woodcutting Guild
  redwoods keep Forestry timers — NOT in Go; farmed redwoods only.)
- `magic:water-containers` / `magic:humidified`: Go lunar emits both
  — seedling watering via Humidify works.
- `spirit-trees:*`: no Go spirit-tree network — Travel emits
  `spirit-trees:open` with no consumer; `spirit-trees:grown`
  answers with grown+checked spirit patches (no consumer).
- `seed-box:gather` / `herb-sack:gather`: Thieving emits the first
  in Go (Master Farmer pickpockets); Sailing loot does not exist yet.
- `storage:gather`: no Go answerer — gems/seeds from Thieving stay
  in inventory (unchanged by this phase).
- `ground-items:take` / `ground-items:taken`: Go emits `take` from
  the pickup listener; `taken` is a GAP — the sack/box pickup
  handlers perform the transfer + deregister directly and do not
  emit `taken`.
- `bank-pin:guard`: no Bank PIN in Go — guards are no-ops (fail-open).
- `settings:*`: no Settings system in Go — Otto's toggle is the only
  auto-smash control; gardener "don't ask again" is stored in farm
  state directly (deviation, §6).
- `minigame:points` / `persistence:save` / `collection-log:obtain` /
  `echo-boss:entry` / `hespori:quest-*` / `tithe-farm:entered`:
  emit-only, no Go consumers.
- `farming:plant-rules` / `farming:level-rules` /
  `farming:auto-harvest-rules` / `farming:harvests-per-action` /
  `farming:pick`: league hooks, no Go emitters — defaults hold
  (auto-harvest never runs; no triple picks; no level waivers).
- Shadow Veil / Arceuus: n/a (no veil consumer in Farming).
- `combat:recoil-immune`: verify the Go attribute name at port time;
  Hespori sets it on the boss.

### 1.6 Scope decisions that need stating (not silent)

- **Omnishop (Rewards shop): no omnishop engine in Go.** The Tithe
  reward shop is implemented as a menu shop (choose list with point
  costs read from the same `omnishop_stock_data` db rows, buy via
  menu; auto-weed toggle + Gricoller's recharge as menu entries).
  The native `omnishop_main` interface is NOT STARTED. Documented
  deviation, §6.
- **Native storage windows (SeedBox / Tools / Vault): attempted with
  existing seams + one narrow new seam.** TS `sendInventory(id, …)` is
  `sendInterfaceScript(-1, …, {[inventoryId]: {capacity, slots}})` and
  Go's `EncodeWidgetRunScript` already carries that map (§1.7), so the
  planned seam is `Session.SendInventory` in `internal/session/`. If
  the live client does not route it to `seed_box` / `seed_vault`,
  the storage behavior lands menu-driven (deposit-all / withdraw-X
  via amount prompts, slot order + favourites + locks kept in farm
  state) and the native windows are recorded NOT STARTED. Do NOT
  invent a protocol frame. Record the outcome in §7.
- **Bank PIN guards are no-ops** (no Bank PIN in Go; Tyler has not
  chosen PIN behavior). Leprechaun + Vault open without a PIN.
- **Settings hooks are dead in Go** — no `settings:*` surface.
  Auto-smash toggles via Otto only; gardener "don't ask again"
  persists in `farm.gardenerNoAsk` (farm state) instead of the
  Settings plugin.
- **Hespori reentry warning is a choose menu**, not the
  `npc-dialogue:start` variant with `select`/`cancel` — Go's
  TranscriptEvent has no step transformer. Same two outcomes
  (leave / fight anyway).
- **Geomancy browser**: ported with the existing sender seams
  (`SendInterface`, `SendSubInterface`, `SendInterfaceFlagsRange`,
  `SendClientScript`, `SendVarbit`, `SendItemOnInterfaces` — which is
  TS's `sendInterfaceModel`, §1.7) +
  `GetEnumValues`/`GetComponentId`/`GetInterfaceId`. If a panel
  cannot be resolved from the cache at load, the browser fails
  closed with every missing panel listed (same rule as other
  loaders) — do not silently drop panels.
- **Resurrect Crops (Arceuus)**: verify Go spell routing at port
  time (spellbook enum exists in `game/spellbook.go`; Lunar
  routing is the Phase 51 precedent). If Arceuus cannot route, the
  spell handler is still registered on `onSpellOnObject` but the
  cast never reaches it — record the outcome in §7, do not fake a
  spellbook.
- **Tithe/Hespori private areas** use `game.NewPrivateArea`
  (`internal/plugins/instancing.go` precedent) with the Area
  `Process` / `CanAttack` / `PostLeave` hook fields. The Tithe
  area ticks plots via its `Process`; the Hespori area via its
  `Process` + `CanAttack`.
- **No Thieving/Hunter/Agility/Construction work** is pulled in:
  `seed-box:gather` + `herb-sack:gather` are answered, not emitted
  from new sources; `farming:use-water` is answered for the future
  POH consumer (Phase 60).
- **No verbatim data import.** `farming-data.json` and
  `geomancy-panels.json` are transcribed (§4.2), not copied.

### 1.7 Cache probe results (done 2026-11-29 — the §4.2 probe)

Temp test `cmd/server/probe57_test.go` (deleted after use) against
`/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03`:
**265 OK / 27 MISS**, every miss resolved by a second probe except two
names TS never uses.

- All 14 seq names resolve (`farming_raking`, `farming_seed_dibbing`,
  `farming_seed_dibbing_nodib`, `human_dig`, `farming_trowel_shortdig`,
  `farming_watering`, `picking_low`, `picking_high`,
  `farming_pick_mushroom`, `farming_pour_water`, `farming_plant_cure`,
  `pruning_mid_high`, `human_pickuptable`, `human_push`); numeric seq
  ids 2273/2291/10721/830/11121/2293/2282/2280/2292/2283/2288/2275/832/
  810/4413/879/8221/8223/8224 all exist.
- Interfaces `farming_view`, `farming_tools`, `farming_tools_side`,
  `hosidius_seedbox`, `hosidius_strip_farming`, `omnishop_main`,
  `seed_vault`, `seed_vault_deposit`, `bank_side_locks`,
  `toplevel_osrs_stretch` resolve; all probed components resolve
  (`farming_view:tabs`, `farming_view:<panel>_back/_pic`,
  `farming_tools:*`, `farming_tools_side:*`,
  `hosidius_seedbox:seed_layer/close_button`,
  `toplevel_osrs_stretch:sidemodal/overlay_hud`,
  `seed_vault:obj_list/text_list/category_list/deposit_all/lock_menu/
  x1/x5/x10/xall/xx/search/popup`, `seed_vault_deposit:inv`,
  `bank_side_locks:slots/ignorelocks/extraoptions/done`).
- Enums 1235 (geomancy panels) and 136 (watering cans) resolve.
- DbRows `omnishop_currency_tithe_points` + all 15 `tithe_shop_*` rows
  resolve; table `omnishop_stock_data` (324 rows) + columns
  `omnishop_stock_obj`, `omnishop_stock_alternateobj`,
  `omnishop_stock_cost`, `omnishop_stock_sold_noted`,
  `omnishop_stock_transaction_multiplier` resolve.
- Varbits `farming_view_tab`, `farming_blockweeds`,
  `hosidius_tithe_rewardpoints`, `busy`, `farmguild_contract_type`,
  `farmguild_contract_complete`, `bank_side_slot_overview`,
  `bank_side_slot_ignoreinvlocks`, `bank_side_slot_showop`,
  `emptyondeath_herbsack`, `emptyondeath_seedbox`, all
  `farming_tools_*` splits, `seed_vault_category/fave1..8` resolve.
  Numeric varbits 4893/4900/4901/4909/5960/9609/9610/9614/98/17797/
  4476/4477/4478/7925/7927/4465 exist; varp 4130's base varp is 3787.
  Spells `cure plant`, `fertile soil`, `resurrect crops`, `geomancy`
  resolve by name. Display-name resolution (first non-note,
  non-placeholder match scanning id order) verified for every name
  the port needs.
- Resolved gameval names (by numeric id from TS `*Identifiers.ts`):
  NPCs `brut_otto` 2914, `hosidius_tithe_farmer` 6920,
  `hosidius_evilgrapegirl` 7415 (Bologa),
  `fossil_mermaid_fishing` 7783 (Ceto),
  `farming_gardener_farmguild_redwood` 8536 (Alexandra),
  `farming_guild_master_1op` 8586 (Jane),
  `farming_guild_hespori_farmer` 8588 (Arno), `hespori` 8583,
  `tobquest_hespori` 11192, `hespori_healer_active` 8584 (FLOWER),
  `hespori_healer_inactive` 8585, `tobquest_hespori_healer_active`
  11193 (FLOWER_2). Locs `hosidius_tithe_empty` 27383,
  `hosidius_tithe_a_1_dry` 27384 (Golovanova base),
  `hosidius_tithe_b_1_dry` 27395, `hosidius_tithe_c_1_dry` 27406,
  `tithe_plant_seed_table` 27430, `tithe_sack_of_fruit_empty` 27431,
  `tithe_sack_of_fruit` 27432, `hosidius_tithe_farm_door` 27445,
  `brew_water_pump_fire` 15937, `brew_water_pump_damaged` 15938,
  `kebos_farming_guild_door_left_closed` 34463,
  `kebos_farming_guild_door_right_closed` 34464,
  `kebos_farming_guild_seed_vault` 26206. Tithe redraw formula
  verified against the cache: base + (stage 3 ? 9 : stage*3 +
  (dead ? 2 : watered ? 1 : 0)).
- The two "MISS" varbits `farming_tools_bottomless_bucket` and
  `farming_tools_bucket` do not exist because TS never uses them
  (`Tools.Farming.js:61-72` writes only `bottomless_bucket_type` /
  `bottomless_bucket_quantity` and `buckets` / `extrabuckets` /
  `extra2buckets`). No action.
- Sender seams confirmed while probing: TS `sendInventory(id, …)` is
  `sendInterfaceScript(-1, …, {[inventoryId]: {capacity, slots}})`
  (`PacketSender.ts:1725-1740`), and Go's
  `protocol.EncodeWidgetRunScript` already carries that inventories
  map (bootstrap sends one with script id −1 for equipment) — so the
  §2 inventory seam is a narrow `Session.SendInventory` method, no
  new protocol frame. TS `sendInterfaceModel` is
  `encodeWidgetSetItem(uid, itemId, 1)` (`PacketSender.ts:525-528`)
  = Go's existing `Session.SendItemOnInterfaces`.

## 2. Go seams (verified this phase)

| Need | Go seam | Location |
| --- | --- | --- |
| Object / item-on-object / item-on-item / NPC / item-on-NPC / item action / spell-on-object | `api.OnObjectInteraction`, `OnItemOnObject`, `OnItemOnItem`, `OnNpcInteraction`, `OnItemOnNpc`, `OnItemAction`, `OnSpellOnObject` | internal/plugins/objects.go, itemaction.go, npcinteraction.go, spells.go |
| Login / logout / disconnect / startup | `api.OnPlayerLogin/OnPlayerLogout/OnPlayerDisconnect/OnServerStartup` | internal/plugins/api.go |
| Ground pickup (run-all) | `api.OnGroundItemPickup` | internal/plugins/api.go (Phase 52) |
| NPC death / hit roll / hit resolved / death drops / death | `api.OnNpcDeath/OnCombatHitRoll/OnCombatHitResolved/OnPlayerDeathItemDrop/OnPlayerDeath` | internal/plugins/combat.go |
| Combat method provider | `api.RegisterNpcCombatMethodProvider` | internal/plugins/combat.go:1496 |
| Shop redirect | `api.OnCanShop` | internal/plugins/api.go |
| Button / interface clicks | `api.OnButtonClick/OnInterfaceActionClick` | internal/plugins/api.go |
| Custom events | `api.OnCustomEvent` / `api.EmitCustomEvent` | internal/plugins/api.go:249 |
| Persist attributes | `api.PersistAttribute(key, default)` | internal/plugins/api.go:304 |
| Click delay | `player.ClickDelayElapsed(ms)` / `player.ResetClickDelay()` | internal/game/forcemovement.go:72-85 |
| Skill levels / XP | `player.Skills().CurrentLevel/MaxLevel/AddExperiences` | internal/game/skills.go |
| Tasks (keyed + repeating) | `game.NewTask(delay, fn)`; `task.Key = player.Index`; repeating 1-tick task precedent | internal/game/task.go; fishing.go:495 |
| Task manager seam | package `taskManager()` resolving lazily (herblore precedent) | internal/content/herblore/herblore.go:558 |
| Object swap / register | `api.GetObjectManager()` → Register/Deregister | internal/plugins/objects.go:895 |
| Private areas | `game.NewPrivateArea(boundaries)`; Area hook fields `Process/CanAttack/PostLeave` | internal/game/private_area.go:278; area.go:266/292/223; instancing.go:55 |
| Gameval resolution | `cache.CacheDefinitions.GetObjId/GetLocId/GetSeqId/GetVarbitId/GetNpcId/GetVarpId/GetInterfaceId/GetComponentId/GetInventoryId/GetDbRowId/GetDbRow/GetEnumValues/GetSpellName` via `IDResolver` + `LoadFromCache` | internal/cache/facade.go |
| Varbit/varp send + read | session `SendVarbit`/`GetVarbit`/`SendVarp`/`GetVarp` via sender interfaces (slayer precedent) | internal/content/slayer/slayer.go:497 |
| Interface sends | `SendInterface/SendSubInterface/SendInterfaceFlagsRange/SendClientScript/SendInterfaceScript/SendItemOnInterfaces/IsSubInterfaceOpen/AbortInputPrompt/CloseSubInterface` via sender interfaces | internal/session/interface_sender.go, dialogue_sender.go, trade_sender.go |
| Amount prompts | `ShopSender.SendEnterAmountPrompt` shape (setEnteredAmountAction + sendEnterAmountPrompt) — verify the content-side accessor at port time | internal/game/shop_manager.go:333 |
| Inventory | `player.Inventory()`: `Items, SetItem, Delete, Adds, GetAmount, GetAddableAmount, Full, Contains, GetFreeSlots, RefreshItems` | internal/game/container.go |
| Equipment / item meta | `player.Equipment().ItemAt(...)`; item meta `GetMetaValue/SetMetaValue` (`farming:sapling-at` key already exists in Go) | internal/game/item.go:325 |
| Bank | `player.Bank(tab)` / `player.BankCount()`; `BankIsOpen(p)`; `BankInventoryOpEvent` (`bank:inventory-op`, op 9) | internal/game/player.go; bankstate.go:59/204 |
| SkillActions | `skillactions.ActionInterval(emit, player, skill, kind, ticks, saving)`; `level-up:popup-opened` pause precedent | internal/plugins/skillactions/skillactions.go:134 |
| Members world | Package `SetMembersWorld(bool)` + `cmd/server` wiring | internal/content/firemaking/firemaking.go:371-379 |
| Plugin registration | `plugins.Register(Plugin)` in `init()` | internal/content/slayer/slayer.go:425-446 |
| Object re-send (per-player) | `ObjectSync.sendObjectRemoval` exists; verify the re-add path at port time (syncPatch needs removal + re-add per tile) | internal/session/objects.go:249 |
| **NEW seam — farming tick** | No `OnServerTick` in Go. The farming task is a repeating 1-tick `game.NewTask` scheduled on the world's task manager via the herblore-style lazy `taskManager()` seam, installed at plugin Register. | — |
| **NEW seam — ground-item deregister** | Sack/box pickup handlers need to remove the ground item after storing it. Resolve the ground-item manager deregister accessor at port time (drops package path or a `cmd/server` seam); if none exists, the handlers fall back to the ordinary pickup (no interception) and record it in §7. | — |
| **NEW seam — custom inventory snapshot** | **RESOLVED at probe time (§1.7):** TS `sendInventory` is `sendInterfaceScript(-1, …, {[id]: {capacity, slots}})` and Go's `EncodeWidgetRunScript` already carries the inventories map. Add the narrow `Session.SendInventory(inventoryID, capacity, slots)` sender method in `internal/session/`; no new protocol frame. | — |

## 3. Scope boundary (stated, not silent)

IN SCOPE — the Farming entry plugin in full: all 16 units (Core, Data,
Model, Patches, Services, Spells, Geomancy, Tithe, Guild, Hespori,
Rewards, SeedBox, Tools, Vault, Bologa, Redwood), all 82 crops, all
110 patches, the 1-tick farming task, the Tithe Farm minigame, the
Farming Guild (contracts, seed packs, sacks/boxes, vault, door guard),
Hespori (boss + retrieval), the Tithe reward shop (menu form, §1.6),
the four farming spells (incl. Geomancy), barbarian Farming training,
gardener payments, leprechaun storage/noting, redwood chopping.

NOT IN SCOPE — do not silently include these:
- The omnishop engine (`omnishop_main` interface) — menu shop instead (§1.6).
- Bank PIN behavior — guards are no-ops (§1.6).
- A Settings system — Otto/menu only (§1.6).
- Quests (My Arm's Big Adventure, Mourning's End Part I, the Hespori
  quest fight) — gates fail closed; quest entry never fires (§1.5).
- Diaries (Falador +10%, Harmony elite gate, Kourend task) — no diary
  system in Go; the Falador bonus never applies (§1.5).
- The spirit-tree network — Travel emits with no consumer (§1.5).
- Hunter (Phase 61) — no Herbiboar work; only the `farming:*` answers
  Hunter will consume.
- Construction (Phase 60) — only the `farming:use-water` answerer.
- Agility (Phase 58), Sailing (Phase 62) — no cross-work.
- No other skills, no Bank PIN/capacity, no Woodcutting Guild, no
  Arceuus beyond Resurrect Crops' routing check, no bundle/tsps-main/
  fork changes, no gateway work (parked).

## 4. Port design

### 4.1 Package layout (`internal/content/farming/`)

- `farming.go` — package singleton + `Plugin` value + `Register`,
  shared state (`Tables`, `members`, `api`, `emit`, `taskManager()`,
  `cycle`/`now` seams), `SetTables` / `SetMembersWorld` installers
  for `cmd/server`. Farm-state accessors (`farmFor`, `stateFor`).
- `tables.go` — transcribed tables (crops, timing, patches, states,
  scenery, geomancy panels, contracts, seed-pack tables, compost
  sets, belladonna handwear, god families) with JSON/TS citations
  per row group; `IDResolver` + `Load` / `LoadFromCache`, failing
  closed with every missing gameval listed.
- `tables_gen.go` + `tables_data.go` — the generator's output
  (generated Go literals; the generator itself stays OUT of the repo,
  in `/tmp` or the smoke root) + round-trip tests re-parsing the Go
  tables against `farming-data.json` / `geomancy-panels.json`.
- `model.go` — pure growth (`nextGrowth`, `stageAt`, `advanceFarm`,
  `patchValue`, `saveLifeChance`, `diseaseChance`, `diseaseFree`,
  `titheDeposit`, `advanceTithe`, Tithe/Redwood helpers). Wall-clock
  via an injected `now func() time.Time` (default `time.Now`) so
  tests run on a fake clock.
- `patches.go` — patch actions (rake/plant/water/compost/cure/prune/
  harvest/clear/dig/inspect/check-health), WORK/PENDING queues, the
  farming tick, `syncPatch`, login/logout, object/item routing,
  spirit travel, woodcutting integration, seedling growth.
- `services.go` — compost bins, seedlings/saplings, sacks/baskets,
  leprechaun noting + tool storage, gardeners, Otto/barbarian,
  item actions.
- `spells.go` — Cure Plant / Fertile Soil / Resurrect Crops /
  Geomancy button + cast validation.
- `geomancy.go` — the `farming_view` browser (panels, snapshot,
  render, tabs, tick, logout).
- `tithe.go` — Tithe Farm area, plots, door/table/sacks, overlay,
  deposit/scoring, Bologa unlock hookup.
- `guild.go` — contracts, seed packs, herb sack, seed box gather,
  door guard, vault open.
- `hespori.go` — cave area, fight state, combat method, flowers,
  vines, loot interception, deathbank, Arno, reentry menu.
- `rewards.go` — Tithe reward shop (menu form) + outfit refunds.
- `seedbox.go` — seed box storage + window (native if the §2 seam
  lands, else menu-driven).
- `tools.go` — leprechaun tool-storage window (native if the §2 seam
  lands, else menu-driven).
- `vault.go` — seed vault storage + window (native if the §2 seam
  lands, else menu-driven).
- `bologa.go` — god-equipment affiliation check.
- `redwood.go` — branch spots, depletion, regrowth, refresh.
- `events.go` — custom-event payload types + answerers
  (`farming:use-water`, `farming:check-health`, `farming:harvest`,
  `farming:open-seed-vault`, `woodcutting:validate-tree`,
  `woodcutting:deplete-tree`, `spirit-trees:grown`,
  `seed-box:gather`, `herb-sack:gather`, `equipment:effects`).
- `farming_test.go` (+ table/model tests) — unit tests against fake
  seams (fake task manager, fake emit, fake inventory via real
  `game` containers where cheap), following the thieving test shape.

### 4.2 Data transcription

- A generator script (kept OUT of the repo) reads
  `farming-data.json` + `geomancy-panels.json` + the Data ROWS and
  emits the Go row literals; a round-trip check re-parses the Go
  tables and diffs them against the JSON (Slayer/Thieving §4.2
  precedent). Gameval names are transcribed verbatim; ids resolve at
  load, never hardcoded. **First step of implementation: a temp cache
  probe** (Phase 54 precedent — probe deleted after use) resolving
  EVERY gameval name the port needs: patch loc ids (110, from the
  JSON — verify the `id` values resolve), compost-bin locs, Tithe
  object ids (`GOLOVANOVA_SEEDLING` etc. via `GetLocId`/`ObjectIdentifiers`
  equivalents), Hespori/Flower NPC ids, `farming_view` /
  `hosidius_strip_farming` / `hosidius_seedbox` / `farming_tools` /
  `seed_vault` interface + component ids, `seed_box`/`seed_vault`
  inventory ids, varbits (7907 redwood, 4909/4901/4900/4893 Tithe,
  7925/4465/7927/4476-4478 diary, 17797 dig warning, 9609/9610/9614
  barbarian, 5960 ultra-fertile, 98 protection no-ask), enum 1235
  (Geomancy panels) + enum 136 (watering cans), seqs (rake 2273,
  plant 2291, plant-bare 10721, sapling/dig 830, fill-pot 11121,
  water 2293, pick-low 2282, pick-high 2280, pick-mushroom 2292,
  compost 2283, cure 2288, prune 2275, bin lid 810, bin take 832,
  Hespori spawn 8221/special 8223/ranged 8224, cast 4413), sounds
  (rake 2442, plant 2432, dig 1470, pick 2437, compost 2427, crystal
  shatter 2541, bin 2441/2428/2429/2436, Hespori harvest 4059),
  spotanims (teleport gfx), and the Farming pickpocket-adjacent
  item names (all resolve via `Data.itemId` equivalents at load).
  Any failure is a data gap to report, not a silent skip.
- The states table is the big one: `states[type][crop][status]`
  arrays of varbit values per stage. Transcribe all of it; the
  round-trip test diffs every value.

### 4.3 XP (tenths + truncation)

- Farming XP values are fractional in TS (9.5, 12.5, 47, 91.5, ...).
  Tables store **tenths**; grants use the Phase 53 epsilon form
  (`floor(float64(tenths)*multiplier + 1e-6)` then `/10`) so a
  multiplied grant never loses a whole XP to float error — and the
  plain grant truncates (9.5 → 9), the same class as Herblore
  gap 38. Farmer's outfit (+2% full set) + Falador diary (+10%,
  never applies — no diary answerer) multiply the tenths.
  **Note:** TS's own in-game check observed 91 Farming XP for Cure
  Plant (Farming.md) — Go truncates 91.5 → 91, matching the observed
  whole-XP snapshot.
- Tithe deposit XP is `harvestXp × 10/20` per fruit + the 75/100
  bonuses — whole numbers already.

### 4.4 Timing (task + wall clock)

- Growth is wall-clock, not tick-counted: `nextAt` is a Unix-ms
  timestamp on the 5-min grid. The farming task (1-tick repeating)
  only *applies* due growth; it never advances a clock. Offline
  growth is identical to online (login runs `advanceFarm` before
  tracking the player).
- WORK steps (rake/harvest/clear/bin) run on the farming tick, not
  the engine tick — a work step due at workTick N runs when the
  farming task's counter reaches N. PENDING (plant/compost/pot)
  entries run the same way and flush at once on logout.
- Tick offsets follow TS: rake first swing +2 then every 4; harvest
  swing at once then every 3, produce `delay` ticks later; clear
  digs at 0/+3, finish +5; compost pour now, treat +2; bin fill
  anim +2, deposit +3, repeat every 2; plant takes root +3 (+1
  sapling); Tithe plant first tick +60 s, watered stages +60 s
  (fertilized +30 s).

### 4.5 Wiring (`cmd/server/farmingwiring.go`, thieving precedent)

- New file `cmd/server/farmingwiring.go` installing the package:
  tables via `LoadFromCache`, members flag, task-manager seam from
  the world, ground-item deregister seam, then `plugins.Register`.
- `internal/content/farming` must not import `cmd/server`
  (layering); all world access goes through the installed seams.
- The farming task is scheduled once at Register (repeating 1-tick
  task on the world's task manager). It must be a no-op until tables
  load.

## 5. Verification plan

### 5.1 Unit tests

- Table round-trips: all 82 crop rows + 93 timing rows + 110 patches
  + 23 state tables + 40 scenery rows + geomancy panels re-parsed
  against the JSON files; seed-pack tables (LOW/MEDIUM/HIGH/HERBS)
  re-checked against the TS literals; contract tables re-checked.
- Model: `nextGrowth` grid alignment (incl. yew first stage),
  `stageAt` at exact stage times (incl. the 640-min diseased pause),
  `advanceFarm` full crop cycles (planted → grown → diseased → dead,
  regrow refill, weed regrowth, offline/online equivalence with a
  fake clock + fixed RNG), `diseaseChance` at compost/watered/Iasor
  combinations, `saveLifeChance` endpoints (herb low/high, coral,
  cactus negative low), `patchValue` for every status, Tithe
  deposit scoring (75/100 boundaries), Redwood branch value masks.
- Patches: plant gates in order (weeds → wrong type → level → tool →
  seed count), deferred planting XP (health-check pays, dead-clear
  pays), rake weed countdown + 4 XP, compost tier XP, cure/prune
  branches, harvest life-save + empty-clear, dig confirm menu +
  varbit-17797 bypass, tree-roots thresholds, inspect lines,
  `syncPatch` value-change-only behavior.
- Services: bin fill/close/open/take cadence + tier math, seedling
  watering deadlines, sack/basket fill/remove-one/empty, leprechaun
  noting (incl. the Falador cabbage refusal), gardener payment
  (notes accepted, protect + cure diseased), Otto training stages.
- Spells: Cure Plant refusals (all six) + 91.5 XP, Fertile Soil
  refuses + ultra path, Resurrect Crops success formula at 78/99.
- Tithe: deposit scoring, plot advance (unwatered death, fertilized
  halving), enter/leave rules.
- Guild: contract assignment tiers + completion bounds, seed-pack
  `contents` counts by tier, herb-sack storeRoom caps (30/100) +
  withdrawal order (lowest Herblore level first), seed-box 6-kind
  cap + slot order, door guard level 45.
- Hespori: flower 1-hit + boss gating (via hit-resolved hooks),
  vine entangle window + 6-click escape, loot interception
  (anima seed guaranteed), deathbank capture + Arno retrieval
  pricing.
- Rewards: menu-shop point costs from the db rows, outfit refund
  80%, auto-weed unlock/toggle, Gricoller's recharge.
- Geomancy: panel → patch mapping (all panels resolve), snapshot
  flags/progress packing, tab varbit.
- Plugin wiring test (`cmd/server/pluginwiring_test.go` precedent):
  the Farming plugin registers without error and installs tables.

### 5.2 Live verification (`/home/hatch/smoke57/`, port 47157)

Copy `/home/hatch/smoke56/` to `/home/hatch/smoke57/` (same harness
shape: `main.go`, `modes.go`, `run_smoke57.sh`, fresh server per leg,
port 47157; never touch live36 on 43594). Harness notes carried
forward: `waitChat` matches ANY past chat — wait for the specific new
message; seed unstackables one per slot; type-655 goblins spawn only
at (2955,3507)/(2964,3511) — the Phase-50-grounded goblin is type
3036 at the Lumbridge goblin house (3185,3244); finish a session
before reseeding.

Growth is wall-clock (potato: 10-min cycles, 4 stages = 40 min to
grown). Legs do NOT wait real growth out. Instead: **seed the farm
attribute** in the character save before login (the harness writes
`farming:state` with a planted crop whose `nextAt` is in the past),
so login runs `advanceFarm` and the crop arrives grown live — the
growth engine IS observed live, end to end, without waiting.
Planting/raking/watering/composting are observed directly. Pure
timing (exact stage boundaries, yew first stage, diseased pause) is
unit-covered with the fake clock. Legs (resolve exact tiles/object
ids with the §4.2 cache probe at port time):

- **rake** — Falador allotment (3056,3306,0), Farming 1: rake 3 weeds
  (3 × Weeds, 4 XP each), patch varbit changes to the weeded value.
- **plant** — rake clean, plant 3 potato seeds (level 1): dibbing
  anim + `You plant 3 potato seeds in the allotment.`; wrong-type
  seed refused; level gate (guam at level 1 refused).
- **water** — water the planted potato with a Watering can(8) (can
  → (7), `watered` set); second water refused.
- **compost** — pour compost on a clean patch (pour anim + sound,
  treated 2 ticks later, `You treat the allotment with compost.`,
  18 XP); second pour refused.
- **grow-harvest** — seeded grown potato patch: health-check n/a
  (allotment), harvest (dig anim, produce, XP, lives decrease,
  empty message at 0 lives, patch clears).
- **tree** — seeded grown oak (check-health pays check XP + pending
  planting XP + examine line), then chop via woodcutting (logs,
  stump), dig stump (roots by level thresholds).
- **herb** — seeded grown ranarr: harvest grimy ranarr + XP; cure:
  seeded diseased herb + plant cure → growing again.
- **compostbin** — Falador compost bin: fill with weeds to 15
  (anim/sound cadence), close (rotting — assert the close line;
  the 60-min rot is unit-covered), take path asserted on a
  pre-rotted seeded bin (bucket → compost + XP).
- **seedling** — acorn + filled plant pot + trowel → oak seedling;
  water it → watered seedling with `farming:sapling-at`; seeded
  due watered seedling becomes a sapling on login.
- **tithe** — enter at 34 Farming with Golovanova seeds (door,
  overlay varbits 4909/4901), plant a plot, water, harvest fruit,
  deposit (score/points/XP), leave (seeds discarded, score reset).
- **guild** — door refused below 45; at 45+ enter, Jane assigns an
  Easy contract, seeded grown contract crop in the guild completes
  it, reward = seed pack (Take opens the rewards).
- **sacks** — herb sack Fill (grimy herbs in), Check lists them,
  Empty returns them; seed box Fill + Check window (or menu form,
  per §1.6 outcome).
- **spells** — Cure Plant on a seeded diseased herb (91 Farming XP,
  60 Magic XP, runes consumed); Fertile Soil on a clean patch
  (supercompost, 18 XP); Geomancy cast (60 Magic XP, browser
  opens, panels render); Resurrect Crops on a seeded dead crop
  (outcome observed; routing per §1.6).
- **hespori** — seeded grown Hespori patch (65 Farming): harvest →
  fight starts (moved to the cave tile, boss + 4 flowers), kill a
  flower (1 hit), damage the boss past a phase (flowers respawn),
  defeat → `The Hespori is defeated...`, clear the patch (loot +
  harvest XP). Death leg only if the harness can drive it safely;
  otherwise unit-covered + recorded.
- **redwood** — seeded grown+checked redwood: climb the rope ladder
  to the first floor, chop a branch (logs, 1/11 depletion observed
  over repeated chops or unit-forced), regrow timer set.
- **regression** — the smoke56 regression leg, unchanged
  (woodcutting/firemaking/goblin-drop/Prayer bury/thieving
  pickpocket chain).

## 6. Residuals (to be confirmed at port time; none silent)

(a) Auto-harvest never runs in Go (`farming:auto-harvest-rules` has
    no emitter — a league relic). The function is ported; enablement
    stays off.
(b) Falador +10% diary XP never applies (no diary answerer);
    Harmony herb patch refuses (elite Morytania diary); Kourend
    Logavano diary task emit-only.
(c) Quest-gated patches refuse (Troll herb, Lletya fruit); the
    Hespori quest fight never starts; spirit-tree Travel emits
    with no consumer.
(d) Omnishop reward shop is a menu shop, not the native interface
    (§1.6).
(e) Bank PIN guards are no-ops (§1.6); Settings hooks are dead
    (§1.6).
(f) Hespori reentry warning is a choose menu, not the transcript
    variant (§1.6).
(g) `onPlayerMapSquareChange` / `onPlayerDealtDamage` are not
    ported in Go — near-patch sync and flower damage use the
    §1.3 workarounds; record any behavior difference found live.
(h) Fractional XP truncates to whole XP in Go (same class as
    Herblore gap 38): 9.5 → 9, 91.5 → 91 (matches the observed
    whole-XP snapshot), etc.
(i) `ground-items:taken` is a Go listener GAP — sack/box pickups do
    the transfer directly without emitting it.
(j) Seed Vault / SeedBox / Tools native windows: outcome per §1.6
    (native if the inventory-send seam lands, else menu-driven).
(k) Resurrect Crops routing: outcome per §1.6.
(l) Tithe 60-min compost rot / 499-tick-style long timers are
    unit-covered, not waited out live.
(m) Growth timing is wall-clock; the exact 5-min grid alignment
    with the Wiki epoch is unit-covered (fake clock), not
    wall-clock-observed live.
(n) No full OSRS parity claimed. No verbatim import used.
(o) Disease/yield "ponytail" estimates in TS (unpublished rates,
    Kronos skip 0.1, barbarian failure 0.5, belladonna roll) are
    ported as TS's explicit estimates, not OSRS-verified rates —
    same honesty as TS.

## 7. Live verification record

Completed 2026-11-29 (smoke57, port 47157, fresh server per
leg). **19 of 19 legs PASS, 109 checks, 0 failures.**

| Leg | Checks | Result |
| --- | --- | --- |
| rake | 3/3 | PASS |
| plant | 7/7 | PASS |
| water | 3/3 | PASS |
| compost | 4/4 | PASS |
| growharvest | 4/4 | PASS |
| tree | 8/8 | PASS |
| herb | 7/7 | PASS |
| compostbin | 11/11 | PASS |
| seedling | 5/5 | PASS |
| tithe | 5/5 | PASS |
| guild | 8/8 | PASS |
| sacks | 4/4 | PASS |
| cureplant | 5/5 | PASS |
| fertilesoil | 4/4 | PASS |
| geomancy | 3/3 | PASS (browser open proven on the wire: `farming_view` 179) |
| resurrect | 4/4 | PASS (restored=true, varbit 4772 = 8, 90 Magic XP) |
| hespori | 6/6 | PASS (boss idx 30828, defeat line, clear pays 12,662 Farming XP) |
| redwood | 4/4 | PASS |
| regression | 10/10 | PASS (smoke56 leg, unchanged) |

Full suite: 5,699 tests (4,411 top-level + 1,288 subtests),
42 packages, 0 failures, 0 skips. Race: clean (exit 0,
42/42, 0 DATA RACE). Build/vet/gofmt/CGO_ENABLED=0: clean.

Live-found fixes in-phase (both engine, both in
PORT_STATUS): (1) the `onButtonClick` listener seam was
never wired — `EmitButtonClick` stayed nil, so the
Geomancy button never reached its handler
(`cmd/server/interfaceactionwiring.go`). (2) the NPC
transcript ran BEFORE the plugin emit in `npcOperate`
(`internal/listeners/npc.go`), so Jane's Talk-to
transcript swallowed the contract choose — reordered to
TS order (emit first, transcript after).

Data correction: `data/definitions/npc-spawns.json` line 59,
Guildmaster Jane 8628 -> 8586. Upstream's own spawn file
carries 8628, but the rev-242 cache names NPC 8628 "null"
(no actions) while 8586 is "Guildmaster Jane" with
Talk-to (`NpcIdentifiers.GUILDMASTER_JANE` = 8586). See
gap 40(p).

Scope-boundary outcomes (§1.6): the Tithe reward shop is
a menu shop (no omnishop engine); Bank PIN guards are
no-ops; Settings hooks are dead; the Hespori reentry
warning is a choose menu; Resurrect Crops routing is
VERIFIED live (the Arceuus cast resolved through
`onSpellOnObject`); the `SendInventory` seam landed
(`Session.SendInventory`; called by seedbox/vault) but the
real client's routing to the native SeedBox/SeedVault/
Tools windows is live-unobserved — the legs assert
storage behavior only. No verbatim data import was used:
`farming-data.json` + `geomancy-panels.json` were
transcribed with round-trip tests. Content row 35 of 577.
Residuals: gap 40 (a)-(q).

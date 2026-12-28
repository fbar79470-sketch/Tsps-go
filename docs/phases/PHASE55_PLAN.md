# Phase 55 — Herblore skill: cleaning herbs, mixing potions, grinding secondaries

## 0. Baseline and goal

- Baseline: HEAD `57f5790` (Phase 54 Slayer). Verified suite at baseline:
  **5,607 tests, 39 packages** (4,319 top-level + 1,288 subtests, 0
  failures — re-verified at start of this phase, `/tmp/phase55-baseline.log`;
  any drift is the worker's first finding). Hub: **68 of 108 families
  firable**, `Api.On*` 72 methods. Content row **32 of 577**.
- Goal: port the Herblore entry plugin — `Herblore.plugin.js` (19 lines)
  + `herblore/*.Herblore.js` (742 lines) — behind the Go hook registry:
  cleaning grimy herbs, mixing potions via item-on-item with a make-many
  `CreationMenu` (unfinished → secondary → upgrades, 1–3 tick batches,
  cape-cleaning path, barbarian mixes), grinding secondaries with pestle
  & mortar (0/2/3-tick loop, crystal-shard quantity prompt), coconut
  splitting/milking, and silver-dust grinding on the Ectofuntus grinder.
  Unit tests + live verification under `/home/hatch/smoke55/`. Content
  row **33 of 577** when it lands.
- **No verbatim data import is needed.** `plugins/skills/data/herblore.json`
  (234 lines, 49,732 B) is hand-authored plugin data, not a generated
  dump; its values are transcribed into Go source tables with a
  generator script + round-trip verification (Phase 33 precedent, Slayer
  §4.2 precedent), never copied as an asset. Every gameval resolves
  through the rev-242 cache at load (the firemaking/slayer
  `LoadFromCache` shape); if any name fails to resolve, that is a data
  gap to report, not a silent skip.

## 1. Upstream survey (grounded)

### 1.1 File map

| File | Lines | Role |
| --- | --- | --- |
| `server/plugins/skills/Herblore.plugin.js` | 19 | Entry plugin; `register` requires Events, Cleaning, Mixing, Grinding, Coconut, GuthixBalance in order. `members: true`. |
| `herblore/Common.Herblore.js` | 252 | Shared module: data indexes, skill/quest checks, animation/sound/message helpers, keyed step runner, preset/restricted-item guards. |
| `herblore/Events.Herblore.js` | 16 | `init` + three `onCustomEvent` answerers (`herblore:clean/unfinished/herbs`). |
| `herblore/Cleaning.Herblore.js` | 39 | "Clean" on a grimy herb: instant swap, random sound, spam message. |
| `herblore/Mixing.Herblore.js` | 218 | Item-on-item potion making: recipe choice, make-one, make-many menu, batch timing. |
| `herblore/Grinding.Herblore.js` | 115 | Pestle & mortar (or alternate tool) on a secondary: 0/2/3-tick loop, quantity prompt. |
| `herblore/Coconut.Herblore.js` | 61 | Hammer splits coconut (1/tick); half coconut + empty vial = coconut milk + shell. |
| `herblore/GuthixBalance.Herblore.js` | 41 | Silver bar on the Ectofuntus bone grinder → silver dust. |
| `server/plugins/skills/data/herblore.json` | 234 | 15 herbs, 200 recipes, 11 grinding rows. |

### 1.2 Data tables (`herblore.json`, values cited by row)

- **Herbs (15):** guam 3/2.5, marentill 5/3.8, tarromin 11/5, harralander
  20/6.3, ranarr 25/7.5, toadflax 30/8, irit 40/8.8, avantoe 48/10,
  kwuarm 54/11.3, huasca 58/11.8, snapdragon 59/11.8, cadantine 65/12.5,
  lantadyme 67/13.1, dwarf weed 70/13.8, torstol 75/15
  (level / cleaning XP; `herblore.json:2-18`). Grimy names are
  `unidentified_<herb>`; clean names are the plain herb names.
- **Recipes (200, `herblore.json:19-222`):** every row is
  `{product, level, xp, ticks, ingredients [[name, count]...], message}`
  plus optional `nonBoostable`, `manual`, `upgrade`, `menu: "upgrade"`,
  `quest`, `questKey` + `questStage`, `unlock`, `repeatMessage`,
  `returns`. Categories, in data order:
  - Unfinished potions (xp 0, ticks 1): herb + vial of water (14 rows),
    herb + vial of blood (cadantine, level 80), herb + vial of coconut
    milk (toadflax 68, irit 79, cactus spine 73, nightshade 82 ×2 —
    `nightshade` and `stackable_nightshade` rows).
  - Finished potions (ticks 2): unfinished + secondary, levels 3–89,
    XP 5–205 (attack/strength/defence/restore/antipoison/energy/agility/
    combat/prayer/antifire/magic/ranging/saradomin/zamorak/stamina
    families, weapon poison(+)/(++), antidote+/++, super combat,
    ancient brew, bastion/battlemage, goading, haemostatic, surge).
  - Upgrades (`upgrade: true`, ticks 2 unless noted): dose upgrades
    with per-dose ingredient counts (super energy 66, divine 70–97,
    stamina 77, extended stamina 85, extended antifire 84/92/98,
    antivenom 87, extended anti-venom+ 94 at ticks 3, forgotten brew
    91 at ticks 3, super antifire 92/98 with `quest:
    "dragon_slayer_ii"`).
  - Sanfew serum (12 rows, level 65, `quest: "zogre_flesh_eaters"` for
    the final step, `quest: "zogre_flesh_eaters:started"` + `manual`
    for steps 1–2; step-1 rows carry `repeatMessage`: "I've already
    used this item in the mixture. I don't need to use it again.").
  - Barbarian mixes (30 rows, `unlock: "barbarian_herblore"` or
    `"barbarian_herblore:started"`, `manual`, ticks 1): 2-dose potion +
    roe/caviar → brutal 2-dose, levels 4–99, XP 8–78.
  - Imp repellent (12 rows, level 3, `nonBoostable`, `manual`, ticks 0):
    anchovy oil + one of 12 flowers → `ii_imp_repellent`, 5 XP.
  - Guthix balance (8 rows, level 22, `questKey:
    "in_aid_of_the_myreque"`, `questStage: 280`): restore(1–4) + garlic
    → unfinished Guthix balance (25 XP), then + silver dust → Guthix
    balance (25 XP).
  - Combat potion (2 rows, level 90, `upgrade`, 4 ingredients, returns
    2 or 3 empty vials): super attack/defence/strength (4) + torstol
    OR torstol vial → super combat (4), 150 XP.
  - Misc: supercompost (22, 60 XP), Relicym's balm is NOT in this
    table (its rows live elsewhere — verify at port time; if absent
    from the data, it is not in scope).
- **Grinding (11 rows, `herblore.json:223-233`):** anchovies →
  anchovy paste; unicorn horn → dust; chocolate bar → dust
  (`alternateTool: "knife"`); bird nest → crushed nest; blue dragon
  scale → dragon scale dust; desert goat horn → ground horn; kebbit
  teeth → dust; lava scale → lava shard, `amount: [3, 6]`,
  `diaryBonus: ["wilderness", "hard"]`; superior dragon bones →
  crushed bones; nihil shard → nihil dust; crystal shard → crushed
  crystal shard, `amount: [10, 10]`, `quantityPrompt: "How many shards
  would you like to crush? (0 - {count})"`, `partialMessage` + `message`.
  Default amount is `[1, 1]` (Common.Herblore.js:60).

### 1.3 Hooks (all FIRABLE — no new hub family needed)

- `onItemFirstAction` — Cleaning.Herblore.js:37 (clickType 1 only,
  itemaction.go:29-31).
- `onItemOnItem` ×3, all `{ noted: false }` — Mixing.Herblore.js:216,
  Grinding.Herblore.js:113, Coconut.Herblore.js:59
  (itemonitem.go:81; the filter skips noted copies of either item).
- `onItemOnObject` ×1, `{ noted: false }` — GuthixBalance.Herblore.js:37
  (objects.go:692).
- `onCustomEvent` ×3 answerers — Events.Herblore.js:13-15:
  `herblore:clean` `{ grimyId, clean, level, xp }`,
  `herblore:unfinished` `{ herbId, baseId?, potion }`,
  `herblore:herbs` `{ herbs }` (every herb, for a league relic).

### 1.4 Mechanics, per unit (TS line citations)

**Common (Common.Herblore.js):**
- Indexes built lazily at first use (`index()`, :40-68): herbs by grimy
  id; recipes by every ingredient id; unfinished-by-herb keyed on
  (herb, base) where base ∈ {vial of water, vial of blood} and the
  recipe has exactly 2 ingredients; grinds by item id. Zahur's bases
  are water/blood (:64).
- `level(player)` (:119-124): current Herblore level + the
  `skills:level-boost` answer (league relic +12); no Go producer, so
  the boost is 0.
- `actionsPerCycle(player, kind, recipe)` (:126-133):
  `skills:actions-per-cycle`, default 1; no Go producer.
- `questDone(player, requirement)` (:136-147): splits `key:state`,
  emits `quest:is-complete` or `quest:is-started`; **unanswered counts
  as done** (`answer !== false`). `questStage` (:156-161) returns null
  with no answerer. `unlocked(player, unlock)` (:149-154):
  `herblore:unlocked`, unanswered counts as allowed.
- `canUseHerblore` (:163-167): Druidic Ritual gate; without the quest
  it sends `"You must complete the Druidic Ritual quest to unlock the
  Herblore skill."` and returns false. **In Go there is no quest
  answerer, so the gate passes** — the TS comment says a world without
  the quest system does not lock Herblore away (:170-172 is the
  comment inside `questDone`'s doc block).
- `wearsHerbloreCape` (:169-173): emits `skillcape:has-perk`
  `{player, skill: "HERBLORE", result: false}`; **no Go answerer, so
  the cape path never fires** (GracefulOutfit answers nothing for
  HERBLORE — it only emits the AGILITY query for itself).
- `mesbox` (:179-182): `DialogueChainBuilder` + `StatementDialogue(0,
  text)`; Go has both (`NewDialogueChainBuilder`,
  `NewStatementDialogue`, dialogue_builders.go / dialogue_entries.go:559;
  cooking/common.go:131 precedent).
- `animate`/`sound` (:184-190): seq gameval + `sendSound(id, 1, 0)`.
  Mix animation `human_herbing_vial`, mix sound 2608 (Common:9-11);
  grind animation `human_herbing_grind` (Grinding:9); silver-grind
  animation `ahoy_bone_dump`, sound 1133 (GuthixBalance:24-25).
- `addXp` (:192-194): `addExperiences(HERBLORE, xp)`; Go
  `AddExperiences(skill, xp int)` takes whole XP — see §4.3.
- `run(player, step)` (:202-211): a 1-tick `Task` keyed to the player
  index; stops when the player unregisters, dies, or `step` returns
  false. Go: cooking's `run` (cooking/common.go:195-214) is the exact
  precedent — `game.NewTask(1, ...)`, `task.Key = player.Index`,
  `tm.Schedule(task)`, `CancelTasks(player.Index)` to cancel.
- `restricted(item)` / `plainAmount` / `takePlain` (:222-245): preset,
  untradeable and unbankable copies are never consumed; amounts count
  unrestricted copies only; taking goes slot by slot skipping
  restricted copies. **Go inventory has no preset/untradeable/
  unbankable meta** (verify at port time — if no such meta exists,
  `restricted` is always false and the helpers degenerate to plain
  amount/take; record the finding in §7, do not invent meta).
- `PRESET_REFUSAL` (:219): `"Preset items cannot be used for this."`

**Cleaning (Cleaning.Herblore.js):**
- `clean` (:11-35): no herb row → return false (falls through);
  Druidic gate first; level gate with
  `"You need level ${level} Herblore to clean the ${name}."`; slot must
  still hold the item; `actionsPerCycle(player, "clean")` cleans that
  many matching slots starting from the clicked one; each swap is
  `setItem(slot, clean, 1)` + cleaning XP + a `skills:produced`
  emit `{kind: "clean"}`; one random sound from [3920, 3921, 3922,
  3923]; spam `"You clean the ${name}."`. No delay: several clicks in
  one tick each clean a herb.

**Mixing (Mixing.Herblore.js):**
- `recipesWith(first, second)` (Common:82-88): recipes taking both
  items, in data order (lowest level first); same-item pairs need
  count ≥ 2.
- `repeatMessage` (Common:90-100): a recipe can refuse its last
  ingredient used again on its product (Sanfew step 1); checked in
  `mix` (:200-213) BEFORE recipe lookup; refusal claims the use and
  sends the message.
- `chooseRecipe` (:105-131): Druidic gate; filter to known recipes
  (quest/unlock/stage); none known → super antifire quest message if
  any recipe has `quest === "dragon_slayer_ii"`, else `"Nothing
  interesting happens."`; level filter uses the max (base) level for
  `nonBoostable` rows, boosted level otherwise; none able → the
  lowest known row's message (`"You need a Herblore level of ${level}
  to combine those."` for normal, `"You need level ${level} Herblore
  to upgrade the potion."` for upgrades); no ingredients → preset
  refusal if restricted copies alone would cover it, else the
  missing-ingredients mesbox (`"You don't have the right ingredients:
  ${count} x ${name} ..."`).
- `makeOne` (:41-71): `hasIngredients` check; `herblore:mix` emit
  (listeners may change consume/returns/product — **no Go consumers,
  so the request passes through unchanged**); re-check consume against
  unrestricted amounts; take consume, refresh, add product + returns;
  cape-cleaned grimy herb: spam clean line + cleaning XP, NO animation
  or sound; otherwise mix animation + sound 2608; spam `message(recipe)`
  (`{count}` = last ingredient count, `{doses}` = product dose count
  from its name `"...(4)"`); XP; `herblore:made` emit (a listener may
  set `stop` — **no Go consumers, so batches never stop early**);
  `skills:produced` emit `{kind: "mix"}`.
- `capeRecipes` (:80-96): grimy herb + vial of water/blood/coconut
  milk, only when the player wears the Herblore cape AND could clean
  the herb; maps the clean herb's unfinished recipes onto the grimy
  id and marks `cleaned: herb`. **Dead in Go (no cape answerer)** —
  port the code path, it simply never matches.
- `offer` (:181-197): `makeable` = min over ingredients of
  floor(plain/inventory ÷ count); manual recipes (or ≤1 makeable) are
  made at once; otherwise the CreationMenu (`"How many do you wish
  to make?"`, mode 0; `"How many would you like to upgrade?"`, mode
  15 for `menu: "upgrade"` rows, showing the potion being upgraded);
  the menu opens on `most` and caps at `most`; barbarian mixes use
  the menu only when varbit 5983
  (`settings_barbarian_potion_makex`) is 1.
- `start` (:144-167): `cancelTasks(player index)` first; cape-cleaned
  recipes make the first potion at once then continue every tick;
  otherwise animation + sound as the menu closes, first potion a
  tick later (`wait = 1`), then every `recipe.ticks` (1 unfinished,
  2 most, 3 forgotten brew + extended anti-venom+); each cycle makes
  `actionsPerCycle(player, "mix", recipe)` potions; stops when
  ingredients run out or `remaining` hits 0.

**Grinding (Grinding.Herblore.js):**
- `grind` (:64-111): pestle & mortar on a grindable, OR a grindable
  on its `alternateTool` (chocolate + knife); `handled = true`;
  cancel tasks; preset-only → preset refusal; `quantityPrompt` rows
  (crystal shards) arm an enter-amount action and send the prompt
  (`"How many shards would you like to crush? (0 - {count})"`,
  clamped to held); otherwise grind one at once (with feedback
  unless the alternate tool was used), then a `run` loop: second
  grind 2 ticks on, then every 3 ticks (`wait = 2`, then `wait = 3`).
- `grindOne` (:35-62): needs the tool (pestle, or the alternate tool
  id when given); `amount` rolls evenly in `[low, high]` per item
  (equal bounds = one roll × count); lava-scale diary bonus:
  `diary:is-complete` {wilderness, hard} → ×1.5 floored (**no Go
  answerer, so the bonus never applies**); full-inventory guard
  (`getAddableAmount` + the frees-slot exception, `MAX_ITEM_AMOUNT =
  2^31-1`); take plain, add product; feedback = animation + sound
  2608 + spam message (`{count}` replaced; `partialMessage` when
  fewer than held were ground).
- `amount` (:16-28): `low + floor(random() * (high - low + 1))`.

**Coconut (Coconut.Herblore.js):**
- `splitCoconut` (:16-38): hammer + coconut either way round; members
  world check (`"To use this item please login to a members' world."`);
  cancel tasks; split the clicked coconut at once, then one a tick
  via `run` until no coconuts or no hammer; silent (no message/XP).
- `pourMilk` (:40-57): half coconut + empty vial either way round;
  slots must still hold the items; restricted copies refused with the
  preset message; vial slot becomes coconut milk, half slot becomes
  coconut shell; silent.

**GuthixBalance (GuthixBalance.Herblore.js):**
- `grindSilver` (:24-35): silver bar + bone grinder or loader
  (object ids from `ObjectIdentifiers.BONE_GRINDER` / `LOADER`);
  no XP; animation `ahoy_bone_dump`, sound 1133, spam `"You grind the
  silver bar into dust."`. The grinder's own bone round ignores
  non-bones, so this hook only ever takes silver bars. **Object ids
  resolve through the cache's own loc gamevals (temp probe, this
  phase, rev-242 seed cache): `ahoy_grinder` = 16650 and
  `ahoy_grinder_loader` = 16654 — exactly TS's generated
  `ObjectIdentifiers.BONE_GRINDER` / `LOADER`
  (ObjectIdentifiers.ts:9421/9425). The names `bone_grinder` /
  `loader` do NOT resolve as gamevals.**

### 1.5 Cross-deps (all fail-open in Go unless noted)

| TS event / query | Go state |
| --- | --- |
| `quest:is-complete`, `quest:is-started` | No answerer → `questDone` returns true (Herblore usable without Druidic Ritual; Sanfew / divine / super-antifire recipes allowed). |
| `quest:get-stage` | No answerer → stage null → 0. **Guthix balance recipes FAIL CLOSED** (`0 >= 280` false in `chooseRecipe`): the 8 rows exist in the table but can never be chosen until a quest system exists. |
| `herblore:unlocked` | No answerer → barbarian mixes allowed. |
| `diary:is-complete` | No answerer → lava-scale grind never gets the 1.5×. |
| `skillcape:has-perk` | No answerer → Herblore-cape grimy-herb path dead. |
| `skills:level-boost`, `skills:actions-per-cycle` | No producers → boost 0, 1 action/cycle. |
| `herblore:mix`, `herblore:made`, `skills:produced` | Emit-only in Go (no consumers yet); `mix.stop` never set. |
| `herblore:clean/unfinished/herbs` | Answered by this phase itself (Zahur is the only external consumer, unported, harmless). |

## 2. Go seams (verified this phase)

| TS need | Go seam | Evidence |
| --- | --- | --- |
| `onItemFirstAction` | `Api.OnItemFirstAction` (clickType 1, bool return claims) | internal/plugins/itemaction.go:293-304 |
| `onItemOnItem` + `{noted:false}` | `Api.OnItemOnItem(handler, &ItemUseFilter{...})` | internal/plugins/itemonitem.go:69-81; filter skips noted copies of either item |
| `onItemOnObject` + `{noted:false}` | `Api.OnItemOnObject(handler, filter)` | internal/plugins/objects.go:684-692; event carries `ObjectID`, `ItemID`, `ItemSlot`, `Handled` |
| `onCustomEvent` answerers | `Api.OnCustomEvent(name, handler)` + `Api.EmitCustomEvent` | internal/plugins/api.go:244-253, events.go |
| `CreationMenu` | `game.NewCreationMenu(...)` + `CreationMenuSender` seam | internal/game/creationmenu.go; fletching/shared.go:1605 |
| `Task` keyed to player, cancel on new action | `game.NewTask(1, ...)`, `task.Key = player.Index`, `tm.CancelTasks(player.Index)`; `Api.GetTaskManager()` | internal/game/task.go:42-80, 216, 380; cooking/common.go:195-214; cooking/recipes.go:278 |
| `mesbox` | `dm.StartDialogues(game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text)))` | cooking/common.go:131 |
| Enter-amount prompt | Arm `p.SetEnteredAmountAction(&game.EnteredAmountAction{Execute: ...})`, send script 108 via `p.Session.SendPacket(protocol.EncodeRunClientScript(108, ...))` when `Session != nil` | internal/content/slayer/offer.go:342-352 |
| `sendSound(id, 1, 0)` | `game.SendSound(player, game.NewSound(id, 1, 0, 0))` | internal/game/sounds.go:604 |
| Spam message | `player.SendTypedMessage(105, text, "")` (spamChatType const, cooking precedent) | internal/game/message.go:122 |
| Level checks | `player.Skills().CurrentLevel(game.SkillHerblore)` / `GetMaxLevels` | internal/game/skills.go:899, 997 |
| XP grant | `player.Skills().AddExperiences(game.SkillHerblore, wholeXP)` | internal/game/skills.go:455 |
| Item names / stackable | `player.ItemName(id)`; item definition `IsStackable` (verify accessor at port time) | internal/game/player.go:677 |
| Inventory | `player.Inventory()`: `Items`, `SetItem`, `Delete`, `Adds`, `GetAmount`, `GetAddableAmount`, `Full`, `Contains`, `ForSlot`, `GetFreeSlots` | internal/game/container.go |
| Varbit read (5983) | Session `VarbitReader` interface (crafting/helpers.go:61-76 precedent) | internal/content/crafting/helpers.go:61-76 |
| Members world | Package `SetMembersWorld(bool)` + `cmd/server` wiring (firemaking/slayer precedent) | internal/content/firemaking/firemaking.go:371-379 |
| Gameval resolution | `cache.CacheDefinitions.GetObjId / GetLocId / GetSeqId` via an `IDResolver` + `LoadFromCache` (firemaking tables.go:349-359; cooking tables.go:421) | — |
| Animation | `player.PerformAnimation(seqID, 0)` | internal/game/player.go:712 |
| Plugin registration | `plugins.Register(Plugin)` in `init()`, `plugins.Plugin{Name, Description, Members: true, Register}` | internal/content/slayer/slayer.go:425-446 |
| `quest:is-complete` etc. | No Go answerers (verified by grep this phase) — the fail-open/fail-closed behaviour in §1.5 is the port, not a gap to fill. | — |

## 3. Scope boundary (stated, not silent)

IN SCOPE — the Herblore entry plugin in full: all 7 units
(Events, Cleaning, Mixing, Grinding, Coconut, GuthixBalance) + Common,
all 15 herbs, all 200 recipes, all 11 grinding rows, the three
`herblore:*` answerers, and the `skills:produced` / `herblore:mix` /
`herblore:made` emits.

NOT IN SCOPE — do not silently include these:
- Zahur (the only external consumer of `herblore:clean/unfinished`) —
  unported NPC shop, harmless without it.
- Barbarian Training (`herblore:unlocked` producer) and Druidic Ritual
  (the quest itself) — the gates fail open without them, as TS does
  in a quest-less world; the quests stay deferred per Tyler.
- The Ectofuntus itself (the grinder's bone round, `Grinder.Ectofuntus.js`)
  — only the silver-bar item-on-object hook lands here.
- Relicym's balm / any recipe NOT in `herblore.json` — if a Wiki recipe
  is missing from the data, that is a data gap to list in §6, not a
  reason to hand-add rows.
- `monsters-complete.json` import (the Slayer levels fix) — still needs
  Tyler's approval; unrelated to Herblore.
- No other skills, no Bank PIN/capacity, no Woodcutting Guild, no
  Arceuus, no bundle/tsps-main/fork changes, no gateway work (parked).

## 4. Port design

### 4.1 Package layout (`internal/content/herblore/`)

- `herblore.go` — package singleton + `Plugin` value + `Register`
  (slayer.go:425-446 precedent), shared state (`Tables`, `members`,
  `api`, `emit`, `taskManager()`), `SetTables` / `SetMembersWorld`
  installers for `cmd/server`.
- `tables.go` — transcribed tables (`herbRows`, `recipeRows`,
  `grindRows`) with `herblore.json` line citations per row group;
  `IDResolver` + `Load` / `LoadFromCache` (firemaking tables.go:349
  shape), failing closed with every missing gameval listed.
  Resolved indexes: herbs by grimy id, recipes by ingredient id,
  unfinished by (herb, base), grinds by item id.
- `common.go` — `level` (boosted), `baseLevel`, `boost`,
  `actionsPerCycle(player, kind, recipe)`, `questCompleted` /
  `questStarted` / `questStage` (tri-state), `diaryComplete`,
  `hasSkillcapePerk`, `hasUnlock` (full unlock string),
  `canUseHerblore`, `meetsQuest` / `meetsQuestStage` /
  `meetsUnlock` / `canMix`, `hasItemIngredients` (plain amount =
  GetAmount — Go has no restricted item meta, confirmed by
  grep: no getMetaValue/preset on game.Item), `formatMessage`,
  `doses`, `emitMix` / `emitMade` / `emitProduced`, `run` /
  `cancelTasks` / `taskManager`, `sound` / `animate` / `spam` /
  `message` / `mesbox`, `grantXp` (epsilon form). There are no
  grinder-load helpers: the Ectofuntus load varbit is not in
  this plugin (see §1.4 GuthixBalance). The `restricted` /
  `plainAmount` / `takePlain` helpers degenerate to plain
  amount/take inline (Delete/Adds), not separate functions.
- `events.go` — the three answerers as named methods
  (`answerClean` / `answerUnfinished` / `answerHerbs`, the
  cooking answerRawXP precedent) plus the query payload types
  (`questStateRequest`, `questStageRequest`,
  `diaryCompleteRequest`, `skillcapePerkRequest`,
  `levelBoostRequest`, `actionsPerCycleRequest`,
  `herbloreUnlockRequest`, `HerbloreMixEvent`,
  `HerbloreMadeEvent`, `SkillsProducedEvent`).
- `cleaning.go`, `mixing.go`, `grinding.go`, `coconut.go`,
  `guthix.go`, `events.go` — one file per upstream unit, in upstream
  order.
- `herblore_test.go` (+ table tests) — unit tests against fake seams
  (fake task manager, fake emit, fake inventory via real `game`
  containers where cheap), following the fletching/cooking test shape.

### 4.2 Data transcription

- A generator script (kept OUT of the repo, in `/tmp` or the smoke
  root) reads `herblore.json` and emits the Go row literals; a
  round-trip check re-parses the Go tables and diffs them against the
  JSON (Slayer §4.2 precedent). Gameval names are transcribed
  verbatim; ids resolve at load, never hardcoded.
- **First step of implementation: a temp cache probe** (Phase 54
  precedent — probe deleted after use) resolving EVERY gameval name
  in the JSON (obj names incl. `ii_anchovy_oil`,
  `flowers_waterfall_quest_*`, `brut_roe`/`brut_caviar`,
  `prif_crystal_shard_crushed`, `vial_blood`, `silver_dust`,
  `lava_shard`; seq names `human_herbing_vial`,
  `human_herbing_grind`, `ahoy_bone_dump`; loc names for the grinder
  `bone_grinder`/`loader`) against the rev-242 seed cache. **Probe
  result (this phase): 359/359 obj names resolve, 3/3 seq names
  resolve (`human_herbing_vial` 363, `human_herbing_grind` 364,
  `ahoy_bone_dump` 1649); the grinder locs resolve as
  `ahoy_grinder` 16650 / `ahoy_grinder_loader` 16654 — the
  `bone_grinder`/`loader` names do not exist as gamevals. No missing
  names; Load has nothing to fail closed on for this data.**

### 4.3 XP (tenths + epsilon)

- Tables store XP in tenths (`XPTenths int`), following the
  firemaking/prayer precedent. Grants use the firemaking epsilon
  form — `int(math.Floor(float64(tenths)+1e-6)) / 10` — NOT the bare
  `int(float64(tenths)*scale)/10` of prayer/bury.go:129, which is
  the known un-fixed float-truncation class (gap 36(m)).
- Honest limit (Prayer/Firemaking precedent): Go stores whole XP,
  TS stores tenths, so fractional XP truncates — cleaning a guam
  pays 2 XP (2.5 in TS), a divine potion pays 0 XP (0.5 in TS).
  Legs assert whole-XP deltas.

### 4.4 Timing (Common.run semantics)

- `run` submits a 1-tick task keyed to `player.Index`
  (cooking/common.go:195-214). The first step runs the tick after
  the click. Mixing: `wait = 1` first potion, then `wait =
  recipe.ticks`. Grinding: first grind at once, `wait = 2`, then
  `wait = 3`. Coconut split: first split at once, then one per tick.
  Every `start`/`grind`/`split` cancels the player's tasks first
  (`CancelTasks(player.Index)`); a walk or click does NOT cancel
  the batch in Go — verified at port time: no caller of
  `TaskManager.CancelTasks` exists in `internal/game` or
  `internal/listeners`, only content starting a new action
  (cooking, doors, herblore). TS's "a click or walk cancels it"
  (Common.run doc) has no Go engine equivalent; the batch runs
  until the ingredients run out, the player starts another
  action, unregisters or dies. Recorded as residual (i) in §6,
  shared with cooking/fletching — not Herblore-specific.

### 4.5 Wiring (`cmd/server/herblorewiring.go`, firemaking/slayer precedent)

- `installHerbloreTables`: `LoadFromCache(defs)` → `SetTables`.
- `SetMembersWorld(worldDef.MembersWorld)` before hub Load.
- No other seams: no Wilderness checker, no NPC tables, no varbit
  table (varbit 5983 is read raw through the session reader).

## 5. Verification plan

### 5.1 Unit tests

- Tables: every gameval in the transcribed tables resolves under a
  fake resolver; indexes (herbs by grimy, recipes by ingredient,
  unfinished by (herb, base), grinds by item) return the right rows;
  `recipesWith` same-item count-2 rule; `repeatMessage` only for
  Sanfew step 1.
- Cleaning: level gate message, slot-mismatch no-op, multi-clean via
  actions-per-cycle, sound/message/XP per herb (whole-XP deltas).
- Mixing: `chooseRecipe` ordering (quest/unlock/stage filter, level
  messages, missing-ingredients mesbox); the preset-refusal branch
  is dead in Go (no item meta) and covered by code, not by a test;
  `makeOne` consume/returns/product/XP; cape path dead without an
  answerer (tested: grimy guam + vial falls through); `makeable`
  math; menu vs manual (incl. barbarian varbit 5983 off → at once,
  on → menu); batch timing (1/2/3 ticks); repeat-message refusal.
  The 4-ingredient combat potion's returns are covered by the
  round-trip test (row data), not by a handler test.
- Grinding: amount rolls (equal bounds = one roll × count), diary
  bonus off, quantity prompt for crystal shards, alternate-tool
  (knife) no-feedback path, full-inventory guard, 0/2/3 timing.
- Coconut: split loop + hammer-gone stop, pour-milk slot swap,
  members-world refusal, preset refusal.
- Guthix: silver bar → dust, non-silver / wrong-object fall-through,
  no XP.
- Events: the three answerers fill their requests; unanswered
  cross-deps keep defaults (quest fail-open, Guthix fail-closed).

### 5.2 Live verification (`/home/hatch/smoke55/`, port 47155)

Copy the smoke54 harness shape (fresh server per leg, fresh temp
root, real rev-242 cache via the seed-root symlink, `alice` seed).
Legs (each with explicit checks; XP proven through the save
position after logout, messages/anims/sounds asserted from the wire
recorder — the smoke52 README pattern):

| Leg | What it proves |
| --- | --- |
| clean | Grimy guam → clean guam in-slot, +2 XP, clean sound, spam line |
| levelgate | Grimy torstol at Herblore 1 → level message, no swap, no XP |
| unfinished | Clean guam + vial of water → guam potion (unf), +0 XP, 1-tick batch |
| finished | Guam (unf) + eye of newt → attack (3), +25 XP, menu offers make-many |
| menu | 10× guam (unf) + 10× eye of newt → CreationMenu, confirm All → 10 potions over ticks |
| upgrade | Super energy (2) + amylase → stamina (2), upgrade menu wording |
| grind | Unicorn horn + pestle → dust at once, then 2 ticks, then every 3 |
| crystal | Crystal shard + pestle → amount prompt, enter 5 → 50 crushed shards |
| coconut | Hammer + coconut → halves 1/tick; half + vial → coconut milk + shell |
| silver | Silver bar on Ectofuntus grinder → silver dust, no XP |
| regression | Firemaking light + Prayer bury still work (prior skills unbroken) |

Harness notes from Phase 53: `waitChat` matches ANY past chat — wait
for the specific new message. `smoke53/modes.go` has corrected legs
and a `spotAnimSeen` accessor worth reusing if relevant. The
`INVENTORY_USE_ON` (241) helper lives in smoke54/modes.go:464.

## 6. Residuals (to be confirmed at port time; none silent)

- (a) Fractional XP truncates to whole XP (see §4.3); divine potions
  (0.5 XP) pay 0 XP in Go.
- (b) Guthix balance recipes (8 rows) can never be chosen until a
  quest system answers `quest:get-stage` — the rows exist, the gate
  fails closed.
- (c) Herblore-cape grimy-herb path is dead (no `skillcape:has-perk`
  answerer for HERBLORE).
- (d) Lava-scale diary bonus never applies (no `diary:is-complete`
  answerer).
- (e) Druidic Ritual is not enforced in Go (quest gate fails open);
  the message path is ported and fires if a quest system ever
  answers false.
- (f) Zahur unported (only external consumer of the answerers).
- (g) `restricted` (preset/untradeable/unbankable) degenerates:
  CONFIRMED at port time — Go has no item meta (no
  getMetaValue/preset on game.Item), so `plainAmount` is
  `GetAmount` and `takePlain` is `Delete`; the preset-refusal
  branches can never fire.
- (h) Any gameval name the temp probe finds unresolvable, with the
  affected rows named. (Probe result: none — 359/359 obj, 3/3 seq,
  grinder locs via the cache's own ahoy_ names.)
- (i) Keyed tasks are NOT cancelled by walk/click in the Go engine
  (verified: no CancelTasks caller in internal/game or
  internal/listeners). A Herblore batch runs until the ingredients
  run out, the player starts another action, unregisters or dies.
  Shared with cooking/fletching; not Herblore-specific.

## 7. Live verification record (fill in at the end)

- Suite: 5,647 tests (4,359 top-level + 1,288 subtests), 0 failures, 40 packages (5,607 from Phase 54 + 40 new: Herblore tables + handlers + answerers).
- Race: `go test -race` on the touched packages (`internal/content/herblore`, `cmd/server`, `internal/plugins`, `internal/game`, `internal/listeners`): clean, exit 0, 5/5 ok, 0 DATA RACE warnings.
- Live: 11 of 11 legs, 50 checks, 0 failures (smoke55, port 47155, fresh server per leg): clean (4/4), levelgate (4/4), unfinished (4/4), finished (3/3), menu (4/4), upgrade (5/5), grind (3/3), crystal (4/4), coconut (4/4), silver (5/5), regression (10/10).
- Live-found bugs fixed in-phase: (1) The RefreshItems bug — Herblore's `SetItem` swaps (`cleanHerb`, `splitCoconut`, `pourMilk`) never called `RefreshItems()`, so the real client never saw the results until relogin (the save was correct throughout); TS calls `inventory.refreshItems()` at `Cleaning.Herblore.js:31` and `Coconut.Herblore.js:32`/`:55`. Fixed with `inv.RefreshItems()` after the swaps; the coconut leg's live-halves check proves it. Mixing/grinding were unaffected (Delete/Adds refresh). A stale `guthix.go` doc citation (`:18-29`) was corrected to `:24` in the same pass.
- Corrected leg premises (server correct throughout): (1) Unstackable items must be seeded one per slot (`DeleteItemContainer`'s unstackable branch clears the whole slot; TS does the same for that impossible state). (2) Clean/level-gate messages name the GRIMY herb. (3) The antidragon upgrade opens the MAKE menu, not the upgrade title (only divine rows carry `menu: "upgrade"`). (4) XP is stored in tenths in the tables (antidragon 275 tenths = 27 XP). (5) The silver leg's tiles: TS's Grinder TILES are player tiles — the loader stands at (3660,3525,1); `BONE_GRINDER` 16650 has no map placement anywhere in rev 242 (all-regions cache probe) — the standing grinder is `BONE_GRINDER_2` 16655, not in TS's accepted set, so only the loader half is reachable through the wire in TS as in Go (leg asserts the 16655 use does nothing). (6) The regression leg's goblin premise: smoke54 ran it against a 2-spawn overlay placing type-655 goblins at (3221,3218)/(3223,3218); smoke55 has no overlay and runs the real 30,827 spawns, where type 655 spawns only at (2955,3507)/(2964,3511) and the nearest goblin of any type to the castle is 28 tiles away. The leg now uses the Phase-50-grounded goblin, type 3036 at the Lumbridge goblin house (3185,3244), and finishes the part-2 session before reseeding (a second login while the first is live is rejected).
- Residuals: gap 38 (a)–(m) in PORT_STATUS.md.

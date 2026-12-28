# Phase 89 — SkillCapes

Port of upstream `SkillCapes` (server/plugins/items/SkillCapes.plugin.js +
skillcapes/ units + data/skillcapes.json) at bfd81e3. TS is source of truth.
HEAD at dispatch: fafef2a (Phase 88 close-out, content 123/577).

## Census (upstream lines, wc -l)

| File | Lines | Owner |
| --- | ---: | --- |
| SkillCapes.plugin.js | 27 | worker 1 (skillcapes.go) |
| skillcapes/Common.SkillCapes.js | 258 | worker 1 (common.go) |
| skillcapes/Perks.SkillCapes.js | 11 | worker 1 (answerPerk wiring) |
| skillcapes/Sellers.SkillCapes.js | 278 | worker 1 (sellers.go) |
| skillcapes/Trimming.SkillCapes.js | 63 | worker 1 (trimming.go) |
| skillcapes/Boost.SkillCapes.js | 83 | worker 2/3 |
| skillcapes/Teleports.SkillCapes.js | 256 | worker 2/3 |
| skillcapes/Options.SkillCapes.js | 339 | worker 2/3 |
| skillcapes/Passive.SkillCapes.js | 34 | worker 2/3 |
| skillcapes/MetalAttraction.SkillCapes.js | 81 | worker 2/3 |
| skillcapes/MaxCape.SkillCapes.js | 432 | worker 2/3 |
| skillcapes/MacIsland.SkillCapes.js | 191 | worker 2/3 |
| skillcapes/WornVariants.SkillCapes.js | 62 | worker 2/3 |
| data/skillcapes.json | 127 (10,077 B) | transcribed into common.go |
| tests/skillcapes.test.cjs | 440 | reference for Go tests |

Total plugin surface: 2,115 lines JS + 127 data + 440 test.

Data file contents: price 99,000; 24 cape rows (skill, cape/trimmed/hood
gamevals, Agility also worn/trimmedWorn, masters with with99/without99/
bought/shop/saleLine/hoodLine); skillcapeShopIds.first = 1600; teleports
(8 tiles) and housePortals (9 tiles); chinchompaTeleportsPerDay 5;
metalAttraction (350 ticks, 3 tiles, steel/mithril weighted tables);
max cape (price 2,376,000, sellBackPercent 80); 22 combined rows
(item/label/cape/hood, 8 of them `_trouver` locked); combinedNotBlessed
`dizanas_quiver_charged`; combinedPerks [COOKING, CRAFTING, RUNECRAFTING,
FIREMAKING].

## Quest cape: absent from SkillCapes

No quest cape in the SkillCapes plugin or its data (grep: only diary task
text and the Emotes plugin reference it). Upstream sells it from a separate
plugin, `plugins/quests/QuestCape.plugin.js` (10) +
`QuestCape.QuestCape.js` (210), which is NOT part of this phase and is not
invented here. Gap: quest cape buying/perk/trimming stays unported until
that plugin is ported; Trimming upstream explicitly leaves the Quest point,
Achievement diary and Music capes alone (they trim by their own option).

## Contract (worker 1 defines, workers 2/3 code against it)

Package `internal/content/skillcapes`, files skillcapes.go / common.go /
sellers.go / trimming.go (+ tests). `Plugin` var, `init()` registers it
(members: true, upstream name/description). Register order: answerPerk on
`game.SkillcapeHasPerkEventName`, sellers, trimming, then
attachBoost/attachTeleports/attachOptions/attachPassive/attachMetal/
attachMaxCape/attachMacIsland/attachWornVariants, each `func(*state)`.

- `type cape struct { SkillKey string; Cape, Trimmed, Hood, Worn, TrimmedWorn int; Masters map[string]master }`
  (Worn/TrimmedWorn -1 when the row has none — only Agility has them).
- `type master struct { With99, Without99, Bought, Shop, SaleLine, HoodLine string }`
- Vars: `capes []cape` (24, JSON order), `capeBySkill`, `capeByItem`
  (cape/trimmed/worn/trimmedWorn ids), `hoodIDs`, `price` = 99000,
  `maxCapeID` 13280, `maxWornID` 13342, `maxHoodID` 13281,
  `maxPrice` = 2376000, `maxSellBack` = 1900800 (80%),
  `combined []combinedCape{Item, Cape, Hood int; Label string; Locked bool}`
  (22), `combinedByCape`, `combinedByItem` (first row wins, as upstream),
  `combinedPerks`, `combinedNotBlessed` 28951.
- Helpers: `isMaxCape(id)`, `capeSlotID(p)`, `baseLevel(p, skillKey)`,
  `count99s(p)`, `maxed(p)`, `capeHasPerk(itemID, skillKey)`,
  `hasPerk(p, skillKey, inventory)`, `answerPerk(payload any)`
  (*game.SkillcapePerkRequest), `dailyUses(p, key)` / `useDaily(p, key)`,
  `itemName(p, id)` (player's definition source, then installed defs, then
  the verified cape-name table; "item" fallback), `itemOption(ev)
  (option, sub string)`, `skillIndex(key)`, `objID(name)` / `seqID(name)`
  (-1 uninstalled), free `talk(p, []talkStep)` / `messageBox(p, text)` /
  `teleport(p, loc, onArrival)` / `later(owner, ticks, action)` /
  `playTranscript(p, npc, variant)`.
- State: `api`, `emit`, `tasks`, `defs *cache.CacheDefinitions`
  (coordinator installs via `SetDefinitions`), test seams
  cycleFn/promptFn/openShopFn. Methods: `s.talk`, `s.messageBox`,
  `s.playTranscript`, `s.teleport(p, loc, onArrival...)`, `s.later`,
  `s.menu`, `s.wornSubOption(itemID, op, sub)`,
  `s.wornSubOptions(itemID, op)`, `s.emitEvent`, `s.cycle()`,
  `s.taskManager()`.
- Constants: `dailyAttr` = "skillcapes:daily",
  `junkOffAttr` = "skillcapes:accumulator-junk-off",
  `vorkathAttr` = "skillcapes:vorkath-head-upgrade", `maxLevel` = 99.
  (Options persists daily/junk/vorkath upstream; Sellers persists
  "skillcapes:sailing-purchased" false.)

Item ids are hardcoded, resolved 2026-12-17 from the repo rev-242 cache
(`caches/osrs-242_2026-11-03`, cache.CacheDefinitions.GetObjId over every
gameval in skillcapes.json; all 24x3 + worn pair + max trio + 22x3 combined
+ combinedNotBlessed resolved, names checked). Go content has no
CacheDefinitions accessor on plugins.Core, so runtime resolution (upstream
Common.init) has no seam; the table is the verified transcription.
Further gamevals (metal tables, vorkath_head, animations, worn submenu
params, varbits) resolve through the installed definitions facade
(`SetDefinitions`, state.defs); uninstalled they answer -1 / no params
(fail closed).

## Seams used (worker 1 units)

- Dialogue transcripts: Api.OnNpcDialogueVariant / OnNpcDialogueCondition
  (master name from Definition.Name()), custom events
  "npc-dialogue:action" / "npc-dialogue:line"
  (*game.NpcDialogueActionEvent / *game.NpcDialogueLineEvent, DefinitionName),
  "npc-dialogue:start" (*game.StartNamedRequest) for playTranscript.
- Talk/messageBox: game dialogue chain (Npc/Player/Statement/Action/End
  entries, DialogueManager.StartDialogues), MultiChatboxPrompt pending
  check via Api.MultiChatboxPrompt() before interface removal.
- Shops: Api.OnCanShop + Core.ShopManager().Open for the skillcape copies;
  "shop:buy-limit" / "shop:purchase" (*game.ShopBuyLimitEvent /
  *game.ShopPurchaseEvent). Base shop ids from data/definitions/shops.json
  (Aaron's 1000, Aubury's 1028, Hickton's 1166, Magic Guild 1226,
  Martin Thwait's 1228); copies take ids 1600-1609 in cape order
  (Ranged, Magic, Fletching, Thieving, Runecrafting; untrimmed then trimmed).
- Attributes: Player Get/SetAttribute; daily stored as
  map[string]any{"day": "2006-01-02", "counts": map[string]any{...}} so it
  survives persist JSON cloning (counts read back as float64 — handled).
  UTC day, as upstream.
- Containers: Inventory/Equipment/Bank items are values — trimming rewrites
  slots via SetItem + RefreshItems (inventory/equipment; bank upstream does
  not refresh). Ground pickup mutates ItemOnGround.ItemID.
- Teleport: game.CheckTeleportReqs (wilderness limit 20, TS default) +
  game.ConfirmTeleport + game.Teleport(TeleportTypeNormal).
- Cycle: Api.Core().Cycle() (hood repeat guard, 5 ticks).
- Varbit: session sender seam SendVarbit; sailing varbit id 19570 resolved
  from the rev-242 cache (skillcape_sailing_purchased).
- Level-up/login/pickup: Api.OnPlayerLevelUp / OnPlayerLogin /
  OnGroundItemPickup.

## Gaps / residuals

1. Shop copies: upstream registers them through
   `api.registerDefinitionSource("shops", ...)` (no Go plugin seam);
   coordinator instead added the 1600-1609 copy rows to
   data/definitions/shops.json (base stock + cape amount 1 at price
   99,000, npcInteractions emptied, cape order Ranged/Magic/Fletching/
   Thieving/Runecrafting). Buy-limit (2 free slots per cape) and
   hood-with-cape purchase handlers are wired and tested.
2. Worn submenu labels (cache params 451+/661+/2066+) need the definitions
   facade installed (SetDefinitions); also the listeners' widget path currently supplies
   SubOpID 0 / SubOption "" (internal/listeners/itemaction.go header), so
   submenu clicks do not reach content yet. itemOption reads the event's
   Option/SubOption and applies the worn click-type guard.
3. Quest cape: separate upstream plugin, not this phase (above).
4. Construction cape has no master in the data (masters: {}) — upstream
   behaviour, transcribed as-is; nobody sells it.
5. playTranscript needs the NPC's definition name/id; with only a name the
   request carries DefinitionName and no id (StartNamedRequest requires an
   id or a live NPC) — callers pass the live NPC where they have one.

## Tests (worker 1)

common_test.go: has-perk (own/trimmed/worn/max/combined-perk subset/
inventory flag/answerPerk), table shape (24 capes, maps, combined),
daily allowances (count, UTC day reset, float64 reload shape), count99s/
maxed/baseLevel. sellers_test.go: buy success (99k, hood, trimmed with
second 99, exact-coins room), refusals (poor, full), conditions table,
variant selection (with99/without99/sailing bought), hood reclaim +
repeat guard, sale/hood lines, Brother Jered blessing, shop copy mapping
+ buy-limit + hood purchase, trimming (level-up second 99 trims
worn/inventory/bank, one 99 does not, login, pickup).

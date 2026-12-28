# Phase 60: Construction — plan

**Status: COMPLETE 2026-11-30** — all five slices merged, live-verified
14/14 legs (111 checks, smoke60, port 47160), 6,116 tests (4,812
top-level + 1,304 subtests), 45 packages, race clean, one commit on
top of `c79617e` (see §7). Content row 38 of 577.

## 1. Grounding

### 1.1 The entry plugin and its units

Upstream: `server/plugins/skills/Construction.plugin.js` (**13 lines**,
members: true) + 53 unit files under `server/plugins/skills/construction/`
(**12,306 lines** by `wc -l`; SKILLS_SURVEY.md says 12,270 — the survey
excludes the 13-line entry and counts slightly differently; the tree
below is the measured truth). The entry's `register`
(`Construction.plugin.js:6-12`) wires only two things:
`Core.Construction.init(api)` (fills the shared `api.core`, which every
other construction file destructures at load time) and
`House.Construction.attach(api)` (every hook). One orphan:
`construction/Retrieval.Construction.js` (36 lines) is required by
**nothing anywhere in the whole server tree** (survey §4) — dead code;
see §1.6, NOT ported.

| Unit | Lines | What it is |
|---|---|---|
| `Construction.plugin.js` (entry) | 13 | `members: true`; Core.init + House.attach |
| `Core.Construction.js` | 10 | Shared `api.core` filler (destructured by all units) |
| `Ids.Construction.js` | 25 | Cache-name → id lookups (loc/npc/obj/seq/spotanim/varbit/varp/iface/component); a missing name fails the load |
| `Data.Construction.js` | 116 | Tables: cache DB `furniture` (110) / `poh_room` (111) / `poh_hotspot` (112) + hand JSONs; viewer furniture order; door-hotspot ids |
| `StorageState.Construction.js` | 16 | `HOUSE_ATTRIBUTE = "construction:house"`; `DECORATIONS_ATTRIBUTE`; default house save |
| `Estate.Construction.js` | 26 | House locations (9) + styles (13) data; `houseLocation` / `houseExit` / `houseStyleIndex` |
| `House.Construction.js` | 1,993 | The core: entry/exit/visit, adverts, room build/remove/move, furniture build/remove, chairs, house options, viewer, portals, commands |
| `Instance.Construction.js` | 1,005 | `PlayerHouseInstance extends PrivateArea`: allocation, palette/chunks, doors, furniture placement, rebuild, enter/exit |
| `Servants.Construction.js` | 831 | Servants: hire/fire, pay, tasks (fetch bank, cook, un-note, sawmill, garden), dialogue |
| `Storage.Construction.js` | 716 | House storage: `storage:amount` / `storage:take` answerers, servant bank runs, tool stores |
| `MahoganyHomes.Construction.js` | 540 | Mahogany Homes contracts: clients, planks, repairs, rewards |
| `Nexus.Construction.js` | 389 | Portal Nexus: teleport destinations, directing |
| `Dungeon.Construction.js` | 364 | Dungeon rooms: guards, traps, doors, treasure room |
| `EstateAgent.Construction.js` | 299 | Estate agent NPC: buy/move house dialogue |
| `Lectern.Construction.js` | 297 | Lecterns: teleport tablets (world + house lecterns) |
| `CombatRings.Construction.js` | 289 | Combat ring: challenge/duel in the house |
| `Trophies.Construction.js` | 287 | Trophy cases: mount heads, XP (trophy-experience.json) |
| `Workbench.Construction.js` | 254 | Workbench: clockwork, planks, flatpacks (workbench.json) |
| `Menagerie.Construction.js` | 246 | Menagerie: pets in the house |
| `RangingGames.Construction.js` | 236 | Ranging pedestal / games: target practice |
| `Decorations.Construction.js` | 236 | Holiday decorations in the house |
| `ClockworkToys.Construction.js` | 233 | Clockwork toys (soldier, etc.) |
| `Stairs.Construction.js` | 232 | Staircases: up/down between floors |
| `Kitchen.Construction.js` | 217 | Kitchen: larders, shelves, barrels, cooking |
| `Portals.Construction.js` | 197 | Portal chambers: directing portals, scrying pool portal |
| `Hangman.Construction.js` | 191 | Hangman game (games room) |
| `Mounted.Construction.js` | 185 | Mounted heads / magic heads (mounted glory etc.) |
| `JewelleryBox.Construction.js` | 174 | Jewellery box: teleport jewellery storage |
| `CapeHanger.Construction.js` | 165 | Cape rack: skillcape storage |
| `Tea.Construction.js` | 161 | Tea: servant serves tea, stat boosts |
| `Jester.Construction.js` | 161 | Jester: games-room entertainment |
| `MaxHouse.Construction.js` | 160 | `::maxhouse` / `::restorehouse` (dev): one of every room, fully furnished |
| `TipJar.Construction.js` | 151 | Tip jar: servant tips |
| `ElementalBalance.Construction.js` | 151 | Elemental balance (study) |
| `AttackStone.Construction.js` | 148 | Attack stone (combat room) |
| `Study.Construction.js` | 145 | Study: bookcases, lecterns, telescopes |
| `Scrying.Construction.js` | 139 | Scrying pool: scry only (CORRECTED — see §1.6: the plan first claimed spellbook swap + restore; upstream is scry-only) |
| `Prizes.Construction.js` | 135 | Prize chest / games-room prizes |
| `TreasureHunt.Construction.js` | 128 | Treasure room / hunt |
| `ThroneRoom.Construction.js` | 122 | Throne room: sitting, phantom muspah? (verify at port time) |
| `Data` (above) | 116 | — |
| `Workshop.Construction.js` | 91 | Workshop: tool store, clockmaker's bench |
| `Bookcase.Construction.js` | 86 | Bookcases: search/read |
| `Menu.Construction.js` | 81 | `messageBox` helper (used by Instance) |
| `Altars.Construction.js` | 81 | House altars: pray, offer bones (via `bone-altars:offer`, producer unported — see §1.5) |
| `Commands.Construction.js` | 79 | Dev commands: `::hotspots`, `::housemats`, `::deletehouse` |
| `CombatRoom.Construction.js` | 72 | Combat room: rings, dummies |
| `GardenPlants.Construction.js` | 69 | Garden plants: watering, picking |
| `CarpenterOutfit.Construction.js` | 56 | Carpenter outfit: XP bonus while building |
| `PetForms.Construction.js` | 47 | Menagerie pet forms |
| `GamesRoom.Construction.js` | 45 | Games room: hub for the games |
| `Palette.Construction.js` | 42 | House-viewer palette helper (used by Instance) |
| `Retrieval.Construction.js` | 36 | **ORPHAN — NOT ported (§1.6)** |
| `SuperiorGarden.Construction.js` | 35 | Superior garden: spirit tree, fairy ring (travel fails closed — §1.5) |
| `Layout` data (below) | 83 | `data/Layouts.Construction.js` — house layouts |
| `Worklist` data (below) | 20 | `data/Worklist.Construction.js` — build worklist |

SKILLS_SURVEY.md: Construction 13 entry / 54 files / **12,270 lines**,
members. Hook flags (survey §2): Area, CustomEvent, Interface, Timer,
onInterfaceAction, onInterfaceActionButton, onItemAction, onItemOnItem,
onItemOnNpc, onItemOnObject, onNpcDeath, onNpcInteraction,
onObjectInteraction, onPlayerLogin, persistAttribute.

The entry attach (`House.Construction.js:1914-1990`) wires:

- Portal clicks by id: `onObjectFirstClick(HOUSE_PORTAL_IDS,
  openPortalMenu)`, SecondClick → `enterNormalHouse`, ThirdClick →
  `enterBuildingHouse`, FourthClick → `promptVisit`.
- `onObjectInteraction("House Advertisement", { View, Add-House,
  Visit-Last })`; exit portal 1st/2nd/3rd click (leave / lock / remove
  advert).
- Commands: `house` (NONE), `hotspots` (DEVELOPER),
  `housemats` (DEVELOPER), `deletehouse` (DEVELOPER),
  `maxhouse` / `restorehouse` (DEVELOPER).
- `onObjectFirstClick` + FifthClick on room-door hotspot ids →
  `openRoomDoor`; furniture-object ids 1st/2nd/5th click →
  `tryRemoveFurniture`; hotspot ids 1st/2nd/5th click → `onObject`
  (build menu); `onObjectInteraction(handleFurnitureAction)` (all
  furniture uses); `onObjectRoute(routeHouseChair)` +
  `onObjectRoute(notePortalClick)`; `onItemOnObject(handleHouseItem,
  { noted: false })`; `onInterfaceActionClick(handleHouseInterface)`
  (furniture select / room select / advert board / house options /
  house viewer).
- Custom events: `player:option-route` (kickGuest),
  `door:toggle` (openHouseDoor), `interface:close`
  (closeHouseSettings), `interface:closed` (closeFurnitureMenu),
  `spell:teleport-arrival` (houseTeleportArrival),
  `construction:house-tablet` (houseTablet),
  `construction:owns-house` (ownsHouse),
  `construction:grant-house` (grantHouse),
  `construction:spirit-tree` (spiritTreeHouse),
  `construction:spirit-tree-travel` (spiritTreeTravel),
  `construction:exit-house` (exitHouseTo).
- `onSpellDisabled(refuseHouseVengeance)` (Vengeance cannot be cast
  in a house); `onPlayerBeforeDeath(safeHouseDeath)` (death in a house
  is safe); `onPlayerLogin(loginHouse)`;
  `onPlayerMapSquareChange(recordRegionVisit)`;
  `onPlayerDisconnect(logoutHouse)` + `onPlayerLogout(logoutHouse)`.

### 1.2 Data to transcribe (no verbatim import)

**Decision: transcribe, do not import.** All 15 upstream data files
are transcribed into Go source with a generator + round-trip tests
(the Phase 33/54/59 precedent — see slayer `gen_tables.go` /
`TestJSONRoundTrip*` and runecrafting `gen_tables.go`). No verbatim
data import is needed for this phase; if any part turns out to need
one, STOP that part and name the file + SHA-256 for Tyler's approval.

Cache-derived fields (TS `Data.Construction.js:1-60`) resolve from the
rev-242 cache DB tables at load — Go has the full API
(`CacheDefinitions.GetDbTableId/GetDbTableRows/GetDbRow/GetDbColumn`,
`internal/cache/facade.go`): table `furniture` (110: name, level,
materials, menu icon, hidden flag), `poh_room` (111: cost, level,
hotspot rows), `poh_hotspot` (112: `builddata` — the viewer furniture
choices in house-viewer slot order). A cache name the port needs but
the cache lacks fails the load (the `Ids.Construction.js` rule — a
cache update can't leave a stale id behind); mirror it in
`LoadFromCache`.

| File | Bytes | SHA-256 | Rows | What it is |
|---|---|---|---|---|
| `furniture.json` | 68,672 | `b4724cd9f0d11aa8848610631a9682add15f50e2c77feee7d1b4137ff71c97b0` | 482 | Buildables: key, menuRowId, experience, buildAnimationId, materials, objectIds |
| `hotspots.json` | 17,802 | `0ef72fe6048796377dc269c0ebb3ac0ac060bbe05b871c408583ee9f3e7fa82d` | 146 | Hotspots: key, objectIds, buildables |
| `servants.json` | 21,988 | `63b633e9798c8e87f7a1c76742f4d7f85c80c6d86f340143b5845429437ab791` | dict | Servant types (dogsbody, cook, maid, butler, demon, etc.) + player/chief rows |
| `rooms.json` | 6,677 | `dbcdce4b4c8d3ed5d6b46cdf38ed0a7f3b8ed50bfb4c79f5f746f4309b3e0340` | 28 | Rooms: key, id, name, hotspots, sourceChunkX/Y, basement/outdoors flags |
| `workbench.json` | 7,034 | `2f99d100f5ce180f5c7b8a797ea908fb2f0e96fc5e98252ec1dbf2fee989877d` | dict | Benches + categories |
| `workshop.json` | 3,261 | `cdb1fc12336e7c78838f896d057ef3baba7fc102813fafd5d2664d36f59019e2` | dict | Tool stores + clockmaker |
| `mahogany-homes.json` | 4,175 | `1d254cef7e59e59476328714f5da01e20b59229f631c32849959d842b56ae203` | dict | Planks, steel repairs, clients, descriptions |
| `lectern.json` | 3,850 | `ccf8e7197b9d7fd84ebcf5cbdc43347613586c592146000bda6a1a00b530bbf2` | dict | World lecterns, lecterns, tablets |
| `house-styles.json` | 2,219 | `a7002428da00a2582f2872e63b5ce649f5be5811a7cff09be57f92896c5396de` | 13 | Styles: cost, level, doors, doorHotspots, wall, window, loadingJingle, blueprint |
| `kitchen.json` | 2,053 | `ac464a417f547c9378dfef43457e4d989a8e46b3370a045f972a46ee71dd1a38` | dict | Larders, shelves, barrels |
| `jewellery-box.json` | 1,975 | `e5721b103da41c9b35981c45ea87938733b2dd3bd0d9803f6611ae15c3c8bf85` | dict | Boxes + destinations |
| `house-locations.json` | 915 | `17fed470ab037f873907b59bf5c188d0c37bd3c80cbd0bd210c2e8889e976c11` | 9 | Locations: id, name, x, y, portal, board, cost, level |
| `trophy-experience.json` | 1,314 | `4a2aaa9ee470494812b812452e73eb1edd4d054b79d4fba0f7b84e12f5257d97` | dict | Trophy head → XP |
| `holiday-decorations.json` | 1,966 | `18bfdb27c28dcd21a0ee4f4b5ad9d8ab1a13a4049a6f1943d081401c91afa703` | dict | Decorations |
| `template-chunks.json` | 439 | `feb69336304b88ba52b179943ea4865d28ab2db0deeb9794d44ff154003f0c80` | dict | Blank/roof/floor chunks |

Plus the two JS data modules, transcribed as Go literals with
citations: `data/Layouts.Construction.js` (83 lines) and
`data/Worklist.Construction.js` (20 lines).

### 1.3 Hooks (firable in Go unless noted)

Verified against `internal/plugins/` (73 `Api.On*` methods at the
Phase 59 end; hub 69/108 firable families):

- `OnObjectFirstClick/SecondClick/ThirdClick/FourthClick/FifthClick`
  (portal ids, exit portal, door hotspots, furniture ids, hotspot ids).
- `OnObjectInteraction` / `OnObjectInteractionNamed`
  ("House Advertisement", furniture actions).
- `OnObjectRoute` (chair routing, portal-click noting).
- `OnItemOnObject` (filter `{ Noted: false }`).
- `OnInterfaceActionClick` + `OnInterfaceActionButton` (house
  viewer / furniture menu / room menu / advert board / options).
- `OnCustomEvent` (all `construction:*`, `poh:entered`,
  `storage:amount`, `storage:take`, `door:toggle`,
  `interface:close` / `interface:closed`, `spell:teleport-arrival`,
  `player:option-route`).
- `OnSpellDisabled` (Vengeance refusal).
- `OnPlayerLogin` / `OnPlayerLogout` / `OnPlayerDisconnect`.
- `OnCommand` (house/hotspots/housemats/deletehouse/maxhouse/
  restorehouse, with the TS ranks).
- `OnNpcInteraction` (estate agent, servants, Mahogany Homes clients)
  — verify each unit's registrations at port time.
- `OnItemAction` / `OnItemOnItem` / `OnItemOnNpc` (servant items,
  workbench, clockwork — verify per unit at port time).
- **NOT FIRABLE in Go (do not invent; work around or defer, §1.6):**
  - `onPlayerBeforeDeath` — Go has `OnPlayerDeath`,
    `OnPlayerDefeated`, `OnShouldDropItemsOnDeath`,
    `OnPlayerDeathItemDrop`, `OnPlayerDeathDrops`, but no
    before-death family. Safe-house-death must land on one of
    those (prefer `OnShouldDropItemsOnDeath` — verify it fires
    before drops are decided) or a new family is needed.
  - `onPlayerMapSquareChange` — Go has `OnZoneEnter`/`OnZoneExit`
    but no map-square family. `recordRegionVisit` (Yanille portal
    entry context) must land on a zone or a new family is needed.
  - New hub families need a seam in `internal/plugins` + an emit
    site in the engine; only add one if no existing seam fires at
    the right point, and say so in the report.

### 1.4 Mechanics, per slice (TS line citations)

**Slice A — data + state.** `Data.Construction.js`: furniture rows
overlay hand data with cache rows (`menuRowId` → `getDbRow`);
`cacheLevels` (:28-44) validates client-stat/level pairs, exactly one
Construction pair, else level 1 + `invalidLevels`; `cacheMaterials`
(:19-27) pairs `(itemId, amount)`, item 32923 = any nails (`NAILS`
source). Rooms: level/cost from `poh_room`, hotspot choices from
`poh_hotspot.builddata` in viewer slot order. `StorageState`:
`createDefaultHouseSave` — rooms grid `[3][8][8]`, ground floor
(`rooms[1]`) has GARDEN at (4,4) with `furniture: {CENTERPIECE:
"EXIT_PORTAL"}` and PARLOUR at (4,5); `defaultHouse` adds
`owned: false, defaultBuildingMode: false`. `Estate`: 9 locations,
13 styles; `houseExit` is the location's (x, y, 0).

**Slice B — house core + instance.** `Instance.Construction.js`:
allocation is a 16×16 grid, stride 112, base (6400, 6400)
(`allocateHouse` :27-35, `releaseHouse` :37-43);
`HOUSE_SIZE = 104`; `PlayerHouseInstance extends PrivateArea` with
`getRoom` / `getDoorTarget` / `getFurnitureAt` / `setFurniture` /
`removeFurniture` / `placeRoom` / `rotateRoom` / `moveRoom` /
`removeRoom` / `canPlaceRoom` / `getOnlyCopy` / door masks
(`getRoomDoorMask`, `templateDoorMask`, `getAdjacentDoorMask`) /
`previewObjects` / `refreshHotspots` / `refreshDoors` /
`applyTemplateCollision` / `enterHouse` / `rebuild` / `exitHouse` /
`process` / `postLeave` / `destroy` / `getSceneCenter` /
`getEntryLocation` / `hotspotTiles` / `isTemplateHotspot`.
`House.Construction.js`: `defaultHouse` (:153), `houseStateFor`
(:157), `moveLegacyStarterHouse` (:173), `houseFor` (:186),
`isBuildingMode` (:191), `releaseHouse` (:196), `ownsHouse` /
`grantHouse` (:209-229, custom-event answers), `enterHouse`
(:264-283, teleport + loading overlay + `syncHouseOptions` +
`syncKickOption`), `openHouse` (:292), loading jingle (:302-330,
`HOME_SWEET_HOME_TRACK = 454`, style jingles, default 112),
`loadHouse` (:342, stepped load), `teleportIntoHouse` (:379),
`visitHouse` (:426, refusals :403-425 — locked, ironman, offline),
`arriveAsGuest` (:448), `promptVisit` (:458, name input script 109),
adverts (:486-638: level 50 to advertise, 30 minutes,
`ADVERT_TICKS = 30 * 100`, board interface `poh_board`, row script
3110, rows 1–200), `saveHouse` (:645), `rebuildHouse` / `rebuildRooms`
(:649-683), room choose/build (:686-861: room list interface
`ROOM_CREATION_INTERFACE`, `startingRotation`, `roomMenu`,
`roomProblem`, `offerRoomMove`, preview via `previewObjects`,
`buildRoom`, `removeRoomPrompt`, door open :862-878), house viewer
(:1106-1244: `openHouseViewer`, `refreshHouseViewer`,
`syncViewerSelection`, `syncRoomPreview`, `handleRoomPreview`,
`handleHouseViewer`), furniture build (:1245-1460: `formatBuildable`,
`getBuildMaterials`, hammer/saw checks, `storedAmount` via
`storage:amount`, `useMaterial`/`useMaterials` via `storage:take`
+ `construction:materials`, `hammerNails`, `completeFurniture`
emits `construction:furniture-built`, `furnitureCreationText`),
furniture choose/remove (:1461-1568: `hotspotChoices`, `chooseFurniture`,
`selectFurnitureFromInterface`, `openBuildMenu`, `tryRemoveFurniture`
emits `construction:furniture-removing` / `-removed`), chairs
(:1600-1690: `sitOnChair`, `processChair`, `standFromChair`,
`routeHouseChair`), doors (:1691, `openHouseDoor` via `door:toggle`),
portals (:1696-1824: `enterAtPortal`, `loadOwnHouse` emits
`poh:entered`, `walkedToPortal`, `enterNormalHouse` /
`enterBuildingHouse`), safe death (:1825), leave (:1842), house
options (:1854 `houseCommand`, `openHouseSettings` — interface
`poh_options`, varbits location/style/buildingMode/teleportOutside/
defaultBuildingMode/doors), login/logout (:1857-1867), occupants
(:1869-1903: `processOccupant`, `leftHouse`, `recordRegionVisit`),
Vengeance refusal (:1904-1912). Constants: `HAMMERS` (hammer,
imcando, imcando off-hand), `SAWS` (saw, crystal, Amy's, Amy's
off-hand), `NAIL_IDS` dragon→bronze, `BUILD_ANIMATION =
human_poh_build`, `BUILD_SOUND = 938`, `PORTAL_SOUND = 984`,
`OPTION_SOUND = 2266`, `REMOVE_ANIMATION = human_throw_away`,
`HOUSE_BOARD_LAST_ROW = 200`, `ADVERT_LEVEL = 50`,
`MINUTE_MS = 60000`, `FURNITURE_ENTRY_SCRIPT = 1404`,
`FURNITURE_LIST_SCRIPT = 1406`, `NAME_INPUT_SCRIPT = 109`
(meslayer_mode8, `resume_p_namedialog`).

**Slice C1 — room facilities.** Altars (81): pray + offer bones
through the `bone-altars:offer` producer (unported — fails closed,
§1.5). Lectern (297): tablet making on lecterns + world lecterns.
Kitchen (217): larders/shelves/barrels. Workbench (254):
clockwork/planks/flatpacks. Workshop (91): tool store, clockmaker.
Study (145): bookcases, telescopes. Bookcase (86). Mounted (185):
mounted heads/glory. Trophies (287): mount + XP table.
CapeHanger (165): skillcape storage. Scrying (139): scrying pool —
scry only (CORRECTED at port time: the plan first claimed spellbook
swap + restore + shooting-stars forecast; `Scrying.Construction.js`
is scry-only — no restore, no swap, and the forecast branch fails
closed with ShootingStars NOT STARTED).
Tea (161): servant tea service. TipJar (151). ThroneRoom (122).
JewelleryBox (174): box destinations. Nexus (389): portal nexus
destinations + directing. Portals (197): portal chamber directing.
Stairs (232): staircases between floors. SuperiorGarden (35):
spirit tree + fairy ring (travel fails closed, §1.5). GardenPlants
(69): watering/picking. Decorations (236): holiday decorations
(`DECORATIONS_ATTRIBUTE`). CarpenterOutfit (56): XP bonus while
building. (All line counts are the unit files'; verify each unit's
hooks at port time.)

**Slice C2 — play rooms, dungeon, menagerie.** GamesRoom (45):
games-room hub. Hangman (191). Jester (161). CombatRoom (72).
CombatRings (289): ring challenges. RangingGames (236): ranging
pedestal. ElementalBalance (151). AttackStone (148). Dungeon (364):
guards, traps, doors, treasure room. TreasureHunt (128).
Prizes (135). Menagerie (246): pets housed. PetForms (47).
ClockworkToys (233).

**Slice D — people + services.** Servants (831): hire/fire/pay,
tasks (bank fetch, cook, un-note, sawmill, garden), dialogue.
Storage (716): `storage:amount` / `storage:take` answerers + servant
bank runs + tool stores (the `construction:materials` consumer).
MahoganyHomes (540): contracts, clients, planks, steel repairs,
rewards. EstateAgent (299) is Slice B (entry flow), not D.
Menu (81) + Palette (42) are Slice B helpers.

### 1.5 Cross-deps (all fail-open in Go unless noted)

- `storage:amount` / `storage:take` — House emits, Storage (Slice D)
  answers. The seam is the custom event: B emits, D answers; the
  two slices integrate through the event bus, not through shared
  code. If Storage is not yet merged, the events go unanswered and
  `storedAmount` reads 0 (TS order preserved: inventory first, then
  storage).
- `construction:materials` — House emits after taking materials;
  Storage consumes. Same event-bus seam.
- `construction:furniture-built` / `-removed` / `-removing` —
  emitted, no consumers in this tree (other skills may consume
  later); emit-only.
- `poh:entered` — emitted on `loadOwnHouse`; no consumer in this
  tree yet.
- `construction:owns-house` / `construction:grant-house` — answerers
  for other systems (e.g. quests granting a house); implemented.
- `construction:house-tablet` — the house teleport tablet path;
  the tablet item itself is a Magic teleport (Phase 51 system) that
  emits this event; `houseTablet` + `spell:teleport-arrival`
  (`houseTeleportArrival`) are implemented.
- `construction:spirit-tree` / `construction:spirit-tree-travel` —
  the Farming spirit-tree network is NOT STARTED (gap 40): the
  handlers exist but travel has no network to route through, so
  travel fails closed with the TS refusal. Do not build a
  spirit-tree network here.
- `bone-altars:offer` — BoneAltars is NOT STARTED (gap 35): house
  altars offer through this producer; with no producer the offer
  path fails closed (prayer at the altar itself still works).
- `farming:use-water` — Construction → Farming: garden watering
  (GardenPlants) consumes the Farming watering answerer, which
  exists (Phase 57). Verify at port time.
- `shooting-stars:forecast` — Construction → ShootingStars: the
  scrying pool forecasts; ShootingStars is NOT STARTED, so the
  forecast branch fails closed. (CORRECTED: the scrying pool itself
  is scry-only upstream — there is no restore/swap to keep working.)
- Diary: `enter-your-poh-from-yanille` (Ardougne hard) gates the
  Yanille portal change (`poh_portal_op`, `DIARY_PORTAL_ID`); no
  diary system in Go, so the diary branch fails closed and the
  portal stays in its default form.
- `door:toggle` — the Doors engine (Phase 48) emits it; house
  doors consume it (`openHouseDoor`). Verify the emit still reaches
  the house handler at port time.
- Teleport tablets / jewellery-box destinations / nexus: all route
  through the Phase 51 teleport system (`TeleportHandler`,
  `teleport:can-start`); the `onCanTeleport` family (Phase 58)
  blocks teleports mid-obstacle — a house teleport is a normal
  teleport and is not blocked by it.
- XP: Construction XP is whole-XP in TS (furniture `experience`
  values are integers in furniture.json); the Firemaking +1e-6
  epsilon class (gap 36(m)) does not apply unless a fractional
  multiplier appears — the Carpenter outfit bonus is a whole-XP
  multiplier path; verify at port time and use the same epsilon
  treatment if any fractional grant appears.

### 1.6 Scope decisions that need stating (not silent)

- **Retrieval.Construction.js is NOT ported.** It is required by
  nothing anywhere in the whole server tree (survey §4) — dead code
  as far as measurement can tell. If a consumer turns up at port
  time, say so in the report instead of silently porting it.
- **Spirit-tree network: NOT built here.** The SuperiorGarden
  handlers exist; travel fails closed (gap 40 carries the network).
- **BoneAltars / Ectofuntus offering: NOT built here.** House
  altars pray; the bone-offer producer stays unanswered (gap 35).
- **ShootingStars forecast: NOT built here.** Scrying is scry-only
  upstream (CORRECTED — the plan first claimed pool restore and
  spellbook swap work; `Scrying.Construction.js` has neither, so
  there is nothing to keep); the forecast branch fails closed.
- **Diary gates: fail closed.** No diary system in Go; the Yanille
  portal stays default, advert/visit diary checks (if any) refuse.
- **House viewer / furniture-build interfaces are CS2-driven in TS**
  (scripts 1404/1406 populate the furniture list; 3110 populates
  board rows). Go has no CS2 runner: drive the interfaces with the
  explicit frames the rest of the server uses (see how the bank/shop
  interfaces populate lists in Go) and verify against the live
  client at port time. If the client requires the CS2 scripts to
  populate a list, that menu degrades to an explicit text list or
  fails closed — do not invent CS2, and say which in the report.
- **Safe death / map-square visit:** if neither an existing hub
  family nor a new family lands the `onPlayerBeforeDeath` /
  `onPlayerMapSquareChange` behaviour, the two handlers fail closed
  and the gap entry says so — do not silently drop them.
- **`::maxhouse` / `::restorehouse` ARE ported** (dev commands,
  the test scaffold for the whole skill — the live legs use them).
- **No verbatim import.** §1.2 decision stands.
- **No new hub family unless §1.3's bar is met** (no existing seam
  fires at the right point); any new family is named in the report.

## 2. Go seams (verified this phase)

Scaffold pattern (read before writing code):
`internal/content/agility/agility.go` (the `shared` singleton,
`var plugin = newShared()`, `init() { plugins.Register(Plugin) }`,
`var Plugin = plugin.plugin()`, `SetTables` / `SetMembersWorld` /
`SetWorldSeams`, `taskManager()` / `cycle()` fallbacks) and
`cmd/server/runecraftingwire.go` (install-tables-before-Load,
world seams after the RegionManager, members flag). Farming's
`internal/content/farming/farming.go` header carries the persist
constraint that binds this phase: **the persist layer rejects
structs** (`persist/attributes.go: validateAttributeValue`) — the
house save (`construction:house`) MUST be a `map[string]any`, never
a Go struct, with numbers read back through the num helpers that
tolerate both int and float64 shapes (the farming precedent).

Engine seams the port stands on:

- `internal/game.TemplatedInstanceArea` + `internal/game.PrivateArea`
  (Phase 21): template-region allocation, chunk copy/rotate,
  `BuildScenePalette`, per-viewer scene. The TS `PrivateArea`
  subclass maps here; read `templated_instance_area.go`,
  `private_area.go`, `template_region.go`, `map_region_replacement.go`,
  and how Sailing (`sailing.go:358-371`, `InstanceAboard` /
  `InstanceFor`) and the Farming Hespori use them before designing
  the house instance.
- `Api.PersistAttribute` (Phase 11): `construction:house` (default:
  the `defaultHouse()` map) + `construction:holiday-decorations`.
  House state is owned save state; relogin must restore the house.
- `game.TaskManager` (herblore/farming precedent): the hammer-nails
  build task, the loading steps (`loadHouse`), the advert timer.
- `Api.EmitCustomEvent` / `Api.OnCustomEvent`: the whole
  cross-unit surface (§1.5). Construction units talk to each other
  through custom events, never through direct calls across slices.
- `Api.OnCanTeleport` (Phase 58): house teleports are normal
  teleports; do not add a house-specific block.
- NPC dialogue: the `DialogueManager` / transcript engine (Phase
  14/47) for the estate agent, servants, Mahogany Homes clients.
  Named-playback speakers need `DefinitionName` + `DefinitionID`
  set (the Phase 54 lesson — speaker id 0 otherwise).
- `Session.SendInventory` / `RefreshItems` (Phase 55/57 lesson):
  any inventory swap (materials taken, furniture built) must
  refresh the client, or the real client never sees the result
  until relogin.
- Interface frames: `PacketSender` forms (Phase 18); the house
  viewer / furniture-build / board / options interfaces are driven
  with explicit frames — see §1.6 on CS2.

## 3. Scope boundary (stated, not silent)

The Construction entry plugin in full: house ownership + entry/exit/
visit, rooms (build/remove/move/rotate), furniture (build/remove,
materials, hammer task), house options + adverts, all room-facility
units (§1.4 C1), all play/dungeon/menagerie units (§1.4 C2),
servants + storage + Mahogany Homes (§1.4 D), estate agent, dev
commands. Out of scope per §1.6: Retrieval (orphan, dead code);
spirit-tree network; BoneAltars/Ectofuntus offering; ShootingStars
forecast; diary gates (fail closed); CS2 interface scripts (explicit
frames instead). No new hub family unless §1.3's bar is met.

## 4. Port design

### 4.1 Package layout (`internal/content/construction/`)

Scaffold per `internal/content/agility/agility.go`:

- `construction.go` — `shared` singleton, `Plugin` (Name
  "Construction", Members: true), `SetTables`, `SetMembersWorld`,
  `SetWorldSeams`, `taskManager()` / `cycle()` / `now()` fallbacks,
  `register(api)` calling every slice's `registerXxx`.
- `types.go` — `Room`, `Hotspot`, `Buildable`, `HouseStyle`,
  `HouseLocation`, `ServantDef`, `House` (runtime, wraps the save
  map), `RoomSave` (map-backed accessors).
- `consts.go` — ids resolved at load (portal/exit/door-hotspot ids,
  varbits, interfaces, sounds, animations) + the fixed constants
  from §1.4 (advert level/minutes, tracks, scripts).
- `tables.go` — `Tables` + `LoadFromCache(defs)` (cache DB tables
  110/111/112 + hand-JSON overlays, the `Ids` fail-fast rule) +
  lookup maps (`ROOM_BY_KEY`, `HOTSPOT_BY_OBJECT_ID`,
  `BUILDABLE_BY_KEY`, `HOTSPOTS_BY_ROOM`, `hotspotIn`).
- `tables_data.go` + `gen_tables.go` — the transcribed JSONs +
  the generator (Phase 54/59 precedent) + round-trip tests.
- `state.go` — `HOUSE_ATTRIBUTE`, `defaultHouse()` map,
  `houseFor` / `setActiveHouse` registry (per-player active
  house, the cross-slice seam — B populates it on enter, clears
  on exit; C/D read it), `isBuildingMode`.
- Slice files per §4.2. `cmd/server/constructionwire.go` —
  `installConstructionTables` (before hub Load) +
  `installConstructionWorldSeams` (after the RegionManager) +
  the blank import in `pluginwiring.go` (runecraftingwire.go
  precedent). Members: true.

### 4.2 Slice plan (land in order; files are owned, not shared)

| Slice | Owner files (only these) | Depends on | What lands |
|---|---|---|---|
| **A — data + state + scaffold** | `types.go`, `consts.go`, `tables.go`, `tables_data.go`, `gen_tables.go`, `tables_test.go`, `state.go`, `state_test.go`, `construction.go` | HEAD c79617e | All 15 JSONs transcribed + round-trip tests; cache DB 110/111/112 resolution; lookup maps; default house; `House`/`RoomSave` map-backed types; `houseFor` registry; plugin scaffold + `register()` (A's own registrations only) |
| **B — house core + instance + wiring** | `house.go`, `instance.go`, `rooms.go`, `furniture.go`, `estate.go`, `commands.go`, `maxhouse.go`, `menu.go`, `palette.go`, `construction_test.go`, `cmd/server/constructionwire.go`, `cmd/server/pluginwiring.go` (blank import) | A merged | Entry/exit/visit/adverts/options/loading; `PlayerHouseInstance` port; room build/remove/move/rotate + viewer; furniture build/remove + materials + hammer task; estate agent; dev commands; `::maxhouse`/`::restorehouse`; wiring |
| **C1 — room facilities** | `altars.go`, `lectern.go`, `kitchen.go`, `workbench.go`, `workshop.go`, `study.go`, `bookcase.go`, `mounted.go`, `trophies.go`, `capehanger.go`, `scrying.go`, `tea.go`, `tipjar.go`, `throneroom.go`, `jewellerybox.go`, `nexus.go`, `portals.go`, `stairs.go`, `superiorgarden.go`, `gardenplants.go`, `decorations.go`, `carpenteroutfit.go` (+ `*_test.go`) | A merged | All §1.4 C1 units |
| **C2 — play rooms, dungeon, menagerie** | `gamesroom.go`, `combatroom.go`, `combatring.go`, `ranginggames.go`, `elementalbalance.go`, `attackstone.go`, `menagerie.go`, `petforms.go`, `dungeon.go`, `treasurehunt.go`, `prizes.go`, `hangman.go`, `jester.go`, `clockworktoys.go` (+ `*_test.go`) | A merged | All §1.4 C2 units |
| **D — people + services** | `servants.go`, `mahoganyhomes.go`, `storage.go` (+ `*_test.go`) | A merged | Servants, Mahogany Homes, house storage answerers |

**Cross-slice contract (do not deviate):**

- Every slice implements its registrations as methods on the
  `shared` struct: B: `registerHouse`, `registerRooms`,
  `registerFurniture`, `registerEstate`, `registerCommands`;
  C1: `registerAltars`, `registerLectern`, `registerKitchen`,
  `registerWorkbench`, `registerWorkshop`, `registerStudy`,
  `registerBookcase`, `registerMounted`, `registerTrophies`,
  `registerCapeHanger`, `registerScrying`, `registerTea`,
  `registerTipJar`, `registerThroneRoom`, `registerJewelleryBox`,
  `registerNexus`, `registerPortals`, `registerStairs`,
  `registerSuperiorGarden`, `registerGardenPlants`,
  `registerDecorations`, `registerCarpenterOutfit`; C2:
  `registerGamesRoom`, `registerCombatRoom`, `registerCombatRing`,
  `registerRangingGames`, `registerElementalBalance`,
  `registerAttackStone`, `registerMenagerie`, `registerPetForms`,
  `registerDungeon`, `registerTreasureHunt`, `registerPrizes`,
  `registerHangman`, `registerJester`, `registerClockworkToys`;
  D: `registerServants`, `registerMahoganyHomes`,
  `registerStorage`. Each takes `(api *plugins.Api)` and does
  nothing else. Uncalled methods compile fine — the coordinator
  wires the `register()` calls at merge; **do not edit
  `construction.go`'s `register()` in slices B/C1/C2/D**.
- Slices never call each other's unexported functions. Cross-slice
  traffic goes through `Api.OnCustomEvent` / `EmitCustomEvent`
  (the TS rule, §1.5) or through the `houseFor` registry and the
  `Tables` lookups in A.
- Handlers degrade to a no-op while the tables are uninstalled
  (NoCache mode), the same as every other skill.
- `gofmt -l .` must be clean in every slice before it is handed
  back — the parent rejects unformatted files.
- Work in a git worktree branched from the coordinator's merge
  commit (the coordinator creates it); do not touch the main
  checkout, do not push, do not commit to main. Report back with
  the worktree path + `git diff --stat` + test counts.

### 4.3 XP

Construction XP is whole-XP in TS (furniture `experience` integers
in furniture.json; trophy XP integers). The Carpenter outfit bonus
is a whole-XP multiplier path — verify at port time; if any
fractional grant appears, use the Firemaking +1e-6 epsilon
treatment (gap 36(m)) with a regression test.

### 4.4 Timing (task + tick)

Builds run on the TaskManager (hammer-nails task); house loading
is stepped (`loadHouse`); adverts tick on the world cycle
(30 min = 3000 ticks at 100 ticks/min — verify the tick rate at
port time; TS `ADVERT_TICKS = 30 * 100`).

### 4.5 Wiring (`cmd/server/constructionwire.go`, runecrafting precedent)

`installConstructionTables` runs before hub Load (Register builds
portal/furniture click registrations from the tables, so a call
after Load is too late). `installConstructionWorldSeams` runs after
the RegionManager is installed and before the engine starts
(TaskManager, process cycle, ground-item registration if the
house needs it, RegionManager/PrivateArea access for instances).

## 5. Verification plan

### 5.1 Unit tests

Per slice, in the slice's `*_test.go`: table round-trips (every
JSON re-serialises to the upstream bytes' parsed form), cache-DB
resolution (levels/costs/materials from tables 110/111/112 against
a fixture or the real cache), default-house shape, room
place/remove/move/rotate rules (door masks, `getOnlyCopy`,
level/cost gates), furniture build gates (level, hammer, saw,
materials, nails order dragon→bronze), servant hire/pay/tasks,
Mahogany Homes contract flow, storage amount/take, portal/nexus
destinations, altar/lectern/kitchen/workbench behaviours. One
serialized verbose full-suite run to a log, counted from the log
(top-level `^--- PASS` + 4-space-indented subtests); race run
clean; `go vet` + `gofmt -l .` clean.

### 5.2 Live verification (`/home/hatch/smoke60/`, port 47160)

Fresh server per leg (the smoke59 harness pattern:
`/home/hatch/smoke59/` — `main.go` + `*_modes.go` + `run_smoke59.sh`;
copy it to `/home/hatch/smoke60/`, port 47160, never touch
live36 on 43594). Legs (each with explicit checks, no vacuous
`waitChat` — wait for the specific new message):

- buyhouse: estate agent buys a house (coins deducted, `owned`
  true, house options open).
- enter: portal enter (normal + building mode), loading overlay,
  landing tile, Home Sweet Home track; exit portal returns
  outside the portal tile.
- buildroom: build a room in building mode (coins, level gate,
  viewer list, room appears, door opens, walk-through).
- buildfurniture: build a chair (materials consumed, hammer
  task, XP, furniture clickable, client sees it without relogin).
- removefurniture: remove it (animation, materials NOT refunded
  per TS — verify), hotspot empty again.
- moveroom: move a room (rotation preserved, doors re-masked).
- servant: hire a servant (coins, servant appears, fetch-from-bank
  task works, fire removes).
- mahogany: take a contract, deliver planks, reward paid.
- altar: pray at a built altar (prayer restored); bone offer
  fails closed (BoneAltars unported — assert the refusal, not a
  crash).
- lectern: make a teleport tablet (runes consumed, tablet in
  inventory); tablet teleports to the house.
- nexus: direct a portal, teleport through it.
- dungeon: build a dungeon room + guard, enter, guard attacks.
- maxhouse: `::maxhouse` builds one of every room furnished;
  `::restorehouse` brings the old house back.
- regression: goblin type 3036 at (3185,3244) still drops loot;
  a non-house teleport still works; relogin restores the house.

## 6. Residuals (to be confirmed at port time; none silent)

- Retrieval orphan not ported (§1.6).
- Spirit-tree travel fails closed (gap 40); BoneAltars offer fails
  closed (gap 35); ShootingStars forecast fails closed;
  diary gates fail closed.
- `onPlayerBeforeDeath` / `onPlayerMapSquareChange` landing (or
  failing closed) per §1.3.
- House-viewer/furniture-build CS2 scripts → explicit frames (§1.6);
  which menus degraded, if any.
- Eager NPC spawning (~124 s world population, Phase 39 gap) also
  gates house NPCs (servants, estate agent) on a fresh server —
  live legs must wait for the drain or seed the NPCs they need.
- No full OSRS parity claimed. No verbatim import.

## 7. Live verification record

**COMPLETE 2026-11-30** (smoke60, port 47160, fresh server per leg):
**14 of 14 legs PASS, 111 checks, 0 failures** — buyhouse (6/6),
enter (8/8), buildroom (7/7), buildfurniture (9/9),
removefurniture (6/6), moveroom (7/7), servant (13/13), mahogany
(10/10), altar (7/7), lectern (7/7), nexus (8/8), dungeon (12/12),
maxhouse (5/5), regression60 (6/6: goblin type 3036 at (3185,3244)
drops bones; Varrock tablet teleports to (3213,3424); house
survives relogin).

**Live-found bugs FIXED in-phase (11):**

1. `nearbyHouseLocation` looked portal OBJECT ids (15478, 15477,
   …) up with `locationByID`, which matches `Locations.ID`
   (1..13), so every lookup missed and the board/portal never
   resolved a location. Fixed with `locationByPortal` (matches
   `Locations[i].Portal`, Yanille diary portal special-cased)
   and returning the location's ID, not the portal id
   (`house_portal_test.go`).
2. `refreshHotspots` registered only DOOR hotspot ghosts, so a
   click on a build hotspot (garden BIG_TREE ghost 15362) missed
   the object lookup entirely ("Object with id … does not
   exist") and no build menu could open. Fixed by registering
   build-hotspot ghosts too — except on a hotspot that already
   has furniture, where the ghost would evict the built piece
   from the registry (the built chair 6752 vanished from Find)
   (`instance_hotspots_test.go`).
3. `selectRoomFromInterface` was defined but never called —
   nothing in `handleHouseInterface`'s dispatch chain invoked
   it, so picking a room from the creation list did nothing.
   Fixed by calling it in the chain (`rooms_pick_test.go`).
4. `servantMenu` passed bare `func()` callbacks to
   `Api.SendMultiChatboxPrompt`, whose `PromptCallback`
   assertion rejected them, so NO servant menu ever appeared.
   Fixed with `adaptMenuPairs`, which wraps bare `func()`s
   (the cooking-gnome precedent) (`servants_menu_test.go`).
5. `EnterServantHouse` was never called from any house-entry
   path, so a hired servant never appeared in the house.
   Fixed by calling it in `enterHouse` and `arriveAsGuest`
   (`servants_entry_test.go`).
6. (Engine) An NPC spawned at instance tiles kept a nil
   private area — a templated instance area is never
   registered with the AreaManager — so `UpdateLocalNPCs`'
   sync-area check filtered it out of every player's local
   list forever: a hired servant spawned in a house never
   appeared. Fixed in `cmd/server/spawnnpcwiring.go` by
   handing the owner's private area to the NPC
   (`pa.Add(npc)`, mirroring `tia.Enter`).
7. No teleport-tablet break handler existed anywhere, so
   breaking a made house tablet consumed nothing and
   teleported nowhere. Fixed in `spellteleports.go`
   (`breakTablet` + `teleportTabletNames`: standard tablets
   cast their teleport, no runes/XP, Magic level + TeleBlock
   + Wilderness gates still apply; the house tablet asks
   Construction first through `construction:house-tablet`).
   Residual: a tablet break skips the
   `spell:teleport-confirm` Wilderness warning.
8. The nexus registered "Marble/Gilded/Crystalline portal
   nexus" names that do not exist in the cache — all three
   tiers share the cache name "Portal Nexus" (exact lookup)
   — and the "Configure" option, which the cache calls
   "Configuration". Fixed (`nexus_test.go`
   `TestNexusConfigureOptionName`).
9. The nexus destination struct stores rune ids at params
   664–667 and amounts at 668–671, paired by index — not
   (item, amount) pairs at consecutive params. The old
   pairing read 554 law runes + 1000 of item 1000, so
   Confirm always refused. Fixed (`nexus_test.go`
   `TestNexusDestinationRunes`).
10. A teleport out of a house never cleared the house: the
    nexus teleport landed in Varrock but `logoutHouse`
    dragged the player back to the house exit on logout.
    Fixed with a `teleportLanded` handler answering
    `game.TeleportLandedEventName` (only when
    `FromInstance`; the house tablet's arrival is
    untouched) (`house_teleport_test.go`).
11. House staircase Climb-down clicks did nothing, two
    compounding causes: (a) the Ladders plugin's named
    "Staircase" handler runs first in live load order and
    returns handled once Construction claims the click via
    `ladders:climb`, so the gate stops before
    Construction's handler ever runs — the emit returned
    handled=true with nobody doing anything; (b) the hub
    lowercases `ev.Option` ("climb-down"), but the stairs
    handler switched on capitalized "Climb-down" /
    "Build" and could never match. Fixed with an
    `OnBeforeObjectInteraction` hook in `registerStairs`
    (claims only actual staircase buildables in a house;
    before-hooks run before all normal handlers, so it is
    order-independent) plus lowercase cases in both the
    before-hook and the generic handler
    (`stairs_climb_test.go`, hub ordered [Ladders,
    Construction] to mirror live). The Ladders
    `TestClaimedElsewhere` contract is untouched.

**Leg-premise corrections (server correct):** dungeon — the
guard hotspot is on floor 0 and cannot be clicked from floor
1 (the leg seeds a skill hall + oak staircase down, builds
the corridor beneath, climbs down, then builds the guard);
the guard build needs a hammer + saw; the 50,000-coin guard
cost is a cache material. Regression — `findInvSlot` raced
the login inventory sync (poll up to 10 s); breaking a
Varrock tablet needs Magic 25.

**Documented gap (asserted, not faked):** dungeon guards
never spawn — `refreshMonsters` spawns nothing (gap 43).
The leg builds the room + skeleton guard (save + coins
verified) and re-enters in normal mode confirming no guard
NPC appears.

**NoCache fix (found by the full suite, not the legs):**
`registerHouse` dereferenced `s.tables.HousePortalIDs`
with nil tables, so the plugin panicked at Load and never
loaded in NoCache mode
(`TestNewPluginHubLoadsMembersContentOnMembersWorld`).
Fixed in the `registerServants` precedent shape — the
table-dependent registrations in `registerHouse` /
`registerFurniture` / `registerRooms` are guarded by
`if s.tables != nil` (empty id lists are also skipped:
the hub logs them as invalid registrations). The test's
expected load order was corrected too: Construction loads
between Agility and LumbridgeGuide (Go init order), not
between Doors and GracefulOutfit as first guessed.

**Merge collisions (coordinator, same class as the Phase 54
`houseHasFurniture` fix):** C1/C2/D/B defined the same
package-level helpers and `*shared` methods independently
(`sendVarbit`/`varbitSender`/`varbitGetter`/`getVarbit`/
`packetSender`/`boolToInt`/`interfaceSender`/
`dialogueOptionActionFunc`/`formatCoins`/`minInt`/
`tablesOK`/`emitEvent`/`isIronman`/`hasHammer`); all were
unified on one canonical copy, with two real semantic
fixes — challenge mode lives in C2's dungeon state, not
the house save (TS `Dungeon.Construction.js` WeakMap;
the missing "Challenge-mode" lever option was wired to
it), and `sendVarbit` now drops id 0 (`varbitID` returns
0 for unknown names; sending varbit 0 would write a real
varbit). C1's `FurnitureMap` usages were checked and use
the buildable value correctly.

**Slices:** all five merged (A data+state, B house core +
instance + wiring, C1 room facilities, C2 play rooms +
dungeon + menagerie, D servants + storage + Mahogany
Homes); the WIP stack was squashed to one commit on
`c79617e`. No new hub family (69/108 firable, `Api.On*`
73 methods, unchanged): safe house death lands on
`OnShouldDropItemsOnDeath` + `OnPlayerDeath`, region
visits on `OnZoneEnter`. No verbatim import.

**Residuals confirmed (gap 43):** Retrieval orphan not
ported; spirit-tree travel / BoneAltars offer /
ShootingStars forecast / diary gates fail closed;
dungeon guards never spawn; `farming:use-water`
unanswerable across packages (unexported request
struct); no `poh_amulet_glory` loc in rev-242; tablet
break skips the Wilderness warning; cosmetic trailing
`.s`/`.i` on two chat lines (noBedroom mesbox, altar
recharge) undiagnosed; Servants' Guild inner door
(1535) click-to-open untested; closed-house-door toggle
wired but never exercised live.

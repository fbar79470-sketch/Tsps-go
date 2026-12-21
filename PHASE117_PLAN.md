# Phase 117 — Diaries batch 3 (Desert + Karamja + Wilderness + Morytania) census

Upstream (read-only, bfd81e3):
`plugins/achievements/diaries/{Desert 213, DesertFinish 70,
KaramjaDiary 243, KaramjaDiaryFinish 126, WildernessDiary 98,
WildernessResourceDiary 166, WildernessTriosDiary 89,
Morytania 306, MorytaniaActivities 87}.AchievementDiaries.js`
= 1,398 lines. Same AchievementDiaries entry as Phases 75/94,
so content rows stay 176/577; quests 70/193. Catalogue data
already imported (achievement-diaries.json, Tyler approved
2026-12-10); ids and bounds transcribed, no verbatim import.
Every wired task key verified against the catalogue:
Desert 22, Karamja 42, Wilderness 15, Morytania 35 keys
(catalogue totals 39/44/40/38). completeDiaryTask is
idempotent (completeTask returns false on a task already
done), so tasks already credited elsewhere cannot double-fire.

## Surface

- Desert (39 tasks, 22 wired): hunter (golden warbler, orange
  salamander), clay x5 at Uzer mine (soft clay counts),
  granite, teak near Uzer, yew burn on Nardah balcony (plane
  1), mithril platebody in Nardah, wild pie at clay oven
  10377, combat potion in desert box, NPC-death kills
  (vulture, desert lizard, Kalphite Queen, dust devil in
  Smoke Dungeon wearing slayer helmet, locust rider in
  Sophanem dungeon wielding keris), menaphite thug
  knockout-then-pickpocket, potato cactus x5 from Kalphite
  Lair ground spawns, Sophanem altar >= 85 Prayer restored,
  Pyramid Plunder three (Simon artefacts, sarcophagus room 1,
  grand gold chest room 8), DesertFinish humidify (waterskin
  vessel in heat boxes, same process cycle) + Ice Barrage
  accurate hit with attacker and foe in the heat.
- Karamja (44 tasks, 42 wired): bananas x5 (tree tile in
  plantation), seaweed x5 on Karamja map squares, gold in
  north Brimhaven mine, red topaz, karambwan catch/cook,
  banana-plantation fishing spots, spider on stick, teak/
  mahogany logs, nature runes + 56 simultaneously, antivenom
  in the mine, oomlie wrap, fire/infernal cape in Mor Ul Rek,
  horned graahk, Shilo slayer master (5), kills (jogre,
  death wing, metal dragon, Ket-Zek), agility obstacles
  (Cairn Isle rock slides, Moss Giant rope swing, Strong Tree
  grapple, Brimhaven stepping stones), Musa Point ferry
  arrival, Barnaby departure, gnome glider destination 1,
  charter from shipyard, Fight Pits/Cave entry + champion,
  Tai Bwo Wannai 100 favour, Finish: hidden wall, Crandor,
  Shilo cart, Lady of the Waves, palm leaves x5, entrance
  vine inward, Brimhaven stairs, farming health checks
  (fruit tree/palm at patch 7964, calquat at 2795,3100).
- Wilderness (40 tasks, 15 wired): GWD kills (bloodveld,
  spiritual warrior/mage in the 3010-3065/10110-10170 box at
  Wilderness level > 0), GWD crevice entry, Trollheim rocks
  shortcut, god spells (1190-1192) accurate against another
  player with both in the Wilderness, fallen-Ent yew logs,
  Emblem Trader dialogue line (NPC 308), Resource Area
  (3174-3197/3925-3944): golden helmet, adamant scimitar,
  fish+cook dark crab, cut+burn magic logs, rune scimitar
  from scratch (2 golems mined, 2 runite bars smelted,
  smith), boss trios (Crazy archaeologist/Chaos Fanatic/
  Scorpia; Callisto/Venenatis/Vet'ion incl. Artio/Spindel/
  Calvar'ion ids) with cross-trio and other-task resets.
- Morytania (38 tasks, 35 wired): thin snail on Port
  Phasmatys range 16641, Mazchna (master 2), Sbott tanning,
  Ectofuntus bonemeal, Mort Myre swamp entry (area event +
  map-square + login), scarecrow at flower patch 7850,
  nature altar (+ Piety variant), swamp lizard, bark,
  mahogany chop+burn on Mos Le'Harmless, steel cannonballs
  at Port Phasmatys furnace, ectophial landing tile,
  Kharyrll POH portal, advanced spike chain (3447,3576),
  Mort Myre rocks shortcut, watermelon/mushroom harvests,
  Fertile Soil on herb patch 8153, mithril in Abandoned
  Mine, shade cremation (magic/redwood), black d'hide body
  in Canifis bank, Barrows chest in a full set (worn names),
  kills (banshee/abyssal demon in Slayer Tower, ghoul,
  terror dog, fever spider on Braindeath, cave horror,
  human-form werewolf with Wolfbane), Activities: snelm
  outside Mort Myre, Trouble Brewing, Swamp Boaty from the
  Hollows, Guthix balance in Morytania, barehand shark at
  Burgh de Rott.

## Completable (honest count, incl. already credited elsewhere)

- Desert 28/39. Wired-live 19; already elsewhere 9 (desert
  robes, cactus waterskin, Shantay->Pollnivneach + Uzer
  carpets, Agility Pyramid summit, Pollnivneach lap, dragon
  darts at Bedabin, ancient magicks altar, KQ head).
  Fail-closed 11: Simon artefacts, sarcophagus, grand gold
  chest (no Pyramid Plunder), Kalphite Hive entry, Nardah
  herbalist, desert phoenix feather, eagle travel, Elidinis
  statuette, camulet teleport, genie, redirected
  Pollnivneach tablet (no TS listener here, no Go producer).
- Karamja 31/44. Fail-closed 13: bananas (banana-tree:picked
  unproduced), Ardougne ferry (ferries:departed unproduced),
  TzHaar attempt + Fight Pits champion + Ket-Zek (no Fight
  Pits/Cave, no Ket-Zek spawn), Agility Arena ticket +
  gem-for-machete (no TS listener), Shilo cart, Tai Bwo
  Wannai favour, Lady of the Waves (events unproduced),
  Brimhaven stairs (loc-teleports:arrived only from H.A.M.
  trapdoor), charter from shipyard (Go payload's from-port
  slug is inside an unexported struct, unreadable), palm
  leaves (no palm picking/ground spawn producer).
- Wilderness 17/40. Wired-live 12; already elsewhere 5
  (chaos altar, chaos temple, KBD lair, Mage of Zamorak,
  Wilderness lap). Fail-closed 23: GWD entry
  (loc-teleports:arrived), golden helmet (no smithing
  producer), rune scimitar (runite-golem:mined unproduced),
  and twenty with no listener in these modules and no Go
  producer (Fountain of Rune low alchemy, lever entry,
  mammoth, earth warrior, Demonic Ruins, red spiders' eggs,
  iron ore, team cape, mithril ore, green dragon, ankou,
  earth/air orb charging, muddy chest, black salamander,
  lava dragon, Chaos Elemental, lava eel, Ghorrock teleport,
  rogues' chest).
- Morytania 34/38. Wired-live 33; already elsewhere 1
  (Canifis lap). Fail-closed 4: Trouble Brewing, shade
  cremation (events unproduced), Dragontooth Isle, Temple
  Trek hard companion (no TS listener, no Go producer).
  Listeners for every event-shaped fail-closed task are wired
  anyway (TS shape), so they complete the day a producer
  lands.

## Go seams / deviations (named)

- Task-completion resets (Resource cut/rune, boss trios)
  read diary:task-completed, Go's newly-completed emit,
  where TS reads diary:task's `completed` answer: same
  newly-completed semantics without depending on listener
  registration order. Progress resets read
  diary:task-progressed as in TS.
- Trio credit reads npc-drops:roll's Killer (Go rolls once
  per kill); TS credits every rewarded player. Only the
  killer advances a trio in Go.
- Wilderness level reads the levelled strips only (no
  level-source registry access from this package); the GWD
  box and surface Wilderness are inside the strips, so the
  wired checks are unaffected.
- Charter from-port: Go's charter-ships:arrived carries the
  port as an unexported struct; the slug check reads an
  exported Slug/string form only, so the task is fail-closed
  until that payload exports it (named above).
- Gnome glider destination is Go's destination index int
  (TS destination.index); 1 is Gandius.
- Cooked spider ids accept every same-name variant
  (6293/6295/6297/6299/6303); cooking:success only fires
  for the cooked product, so raw variants cannot credit.
- Slayer-helmet/keris/Barrows-set checks match worn item
  names via Player.ItemName (TS name checks); no item
  definitions installed = fail-closed.
- Diary attribute keys keep their TS names
  (achievement-diaries:desert-*, karamja-diary:*,
  wilderness-diary:*, morytania-diary:*), persisted with TS
  defaults (resource/trios persist null, as in TS).
- Remaining diaries after this phase: Ardougne, Fremennik,
  Kandarin, Kourend & Kebos, Western Provinces (5 of 12),
  plus Cape/NotedDrops.

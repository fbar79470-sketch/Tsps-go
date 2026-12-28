# Phase 94 — Diaries batch 2 (Varrock + Falador) census

Upstream (read-only, bfd81e3):
`plugins/achievements/diaries/{VarrockDiary 335,
VarrockDiaryFinish 87, FaladorDiary 356,
FaladorDiaryRemainder 117}.AchievementDiaries.js` = 895 lines,
plus the EdgevilleDungeon diary unit (pipe + Vannaka, credited
there in TS; both producers already exist in Go). Same
AchievementDiaries entry as Phase 75, so content rows stay
129/577; quests 68/193. Catalogue data already imported
(achievement-diaries.json, Tyler approved 2026-12-10); ids and
bounds transcribed, no verbatim import.

## Surface

- Varrock (42 tasks): mining/woodcutting attempt listeners
  (iron SE mine, dying tree, yew chop-then-burn at the church
  top with reset on any other task complete/progress), fence
  shortcut, trout, earth runes (+100), pottery bowl two-stage,
  Thessalia browse + Benny newspaper purchase (50 coins, dialogue
  condition guard) off npc-dialogue:action, Haig/Orlando kudos
  off npc-dialogue:line + museum:get-kudos, Varrock/Paddewwa
  teleport arrivals, GE spirit tree, balloon + digsite-pendant
  arrivals, 4 Stronghold emotes (slots 28-31), super combat in
  west bank, summer pie in Cooking Guild, rune dart tips +
  darts counted to 10 in the city, lunar Plank Make 20 mahogany
  at the lumber yard (batch resets on end/login), and the
  Finish five (Apothecary, kitten colour, white tree fruit,
  spottier cape trade-then-equip, yew roots >= 2 at patch 8390).
  Fold-ins with live Go producers: Edgeville pipe (object
  16511, y 9906, x 3149-3155) and Vannaka (master 3). Already
  credited elsewhere in Go: tea stall (Actions), Aubury,
  estate agent, palace Smite prayer, rooftop lap.
- Falador (42 tasks): NPC-death kills by name+zone (duck,
  mogre, skeletal wyvern, blue dragon, giant mole), Sarah's
  shop open, pump bucket, mind tiara, Entrana boat, Motherlode
  strut, makeover haircut, security book dialogue (guard 5442,
  condition + give), blurite limbs at Doric's anvil, bullseye
  lantern at the chemist, telegrab wine, fruit basket weaving,
  crafting-guild gold, saradomin brew east bank, mind 140 /
  air 252 runes, Taverley willow chop+burn (10 min window),
  Falador teleport, Falador guard pickpocket, agility objects
  (crumbling wall 24222, crevice 16543, strange floor 16510),
  Guthix/Port Sarim altar prayer in initiate/proselyte sets,
  dwarven helmet equip in the mines, skillcape emote (slot 43)
  on the castle top, zone-enters (Warriors' Guild, Mining
  Guild + entrances with prospector helm, Port Sarim Rat
  Pits), and the Remainder seven (crest identify/change,
  scarecrow, north-wall grapple+jump, Rogues' Den wall safe,
  magic roots >= 3, white 2h purchase gated on Wanted!).
  Already credited elsewhere in Go: rooftop lap.

## Completable (honest count)

- Varrock 26/42. Fail-closed (no Go producer/system): sawmill
  plank + 20 mahogany (no Sawmill), Stronghold level 2, stray
  dog bone, Haig + Orlando (museum:get-kudos unanswered),
  Apothecary, Champions' Guild entry, kitten colour, Tolna,
  digsite pendant (jewellery:teleport-arrival unproduced),
  white tree fruit, balloon, spottier cape (Asyff trade
  unproduced; equipment:changed also carries no change detail
  in Go), waka canoe, skull sceptre. Listeners for the
  event-shaped ones are wired anyway (TS shape), so they
  complete the day a producer lands.
- Falador 34/42. Fail-closed: crest identify + crest change
  (Sir Renitee unported), haircut (makeover:applied
  unproduced), pump bucket (water-source:filled unproduced),
  Motherlode strut (mine unported), bullseye lantern
  (oil-lights:lit unproduced), crystal chest, Rogues' Den
  wall safe. Same wired-anyway rule.

## Go seams / deviations (named)

- Attempt payloads carry no object name: mining reads the
  attempt's Rock name ("Iron rocks") + OreID; woodcutting
  resolves the object definition name through
  Api.GetObjectManager().Definition (dying/yew tree). No
  resolver installed = fail-closed.
- spirit-trees:travelled fires after the move in Go (before
  it in TS), so travelling TO the Grand Exchange credits via
  the tree name; travelling FROM it does not (TS credits
  both). Task completable either way.
- Initiate/proselyte sets: TS matches worn item names; Go
  accepts the name (Player.ItemName) or any item id carrying
  that name in item-gameplay.json.
- Diary attribute keys keep their TS names
  (varrock-diary:*, falador-diary:*), persisted with TS
  defaults where TS persists them; the willow/grapple
  timestamps stay unpersisted session attributes, as in TS.
- Remaining diaries after this phase: Ardougne, Desert,
  Fremennik, Kandarin, Karamja, Kourend, Morytania, Western
  Provinces, Wilderness (9 of 12), plus Cape/NotedDrops.

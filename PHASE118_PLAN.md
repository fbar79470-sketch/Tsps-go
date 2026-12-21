# Phase 118 — Diaries remainder (Ardougne, Fremennik, Kandarin, Kourend & Kebos, Western Provinces + Cape/NotedDrops) census

Upstream (read-only, bfd81e3):
`plugins/achievements/diaries/{Ardougne* 1850, FremennikDiary 405,
FremennikLighthouseDiary 80, KandarinDiary 173,
KandarinDiaryFinish 523, KourendKebosDiary 201,
KourendDiaryActivitiesFinish 102, KourendDiarySkillsFinish 79,
KourendDiaryTravelFinish 85, WesternProvincesDiary 325,
Cape 96, NotedDrops 77, NotedDrops.FremennikDiary 51}
.AchievementDiaries.js` = 4,047 lines. Same AchievementDiaries
entry as Phases 75/94/117, so content rows stay 176/577; quests
70/193. Catalogue already imported (achievement-diaries.json,
Tyler approved 2026-12-10); ids/bounds transcribed, no verbatim
import. Every wired task key verified programmatically against
the catalogue: Ardougne 29, Fremennik 33, Kandarin 37, Kourend
35, Western 39 keys (catalogue totals 42/34/43/43/44).
completeDiaryTask is idempotent, so tasks already credited
elsewhere cannot double-fire. All twelve diaries now wired.

## Completable (honest count, incl. already credited elsewhere)

- Ardougne 28/42. Wired-live 21; already elsewhere 7
  (Cromperty, cake stall, East Ardougne altar, Legends' Guild
  totem, monkey cage, Yanille POH portal, rooftop lap).
  Wired fail-closed 8: balloon to Castle Wars, Bert sand,
  death runes, manta ray, Ice Barrage in Castle Wars, unicorn
  pen, necromancer island, Watchtower teleport (no producer,
  teleport:landed carries no source/code, no fairy rings, no
  Castle Wars area, unported quest gates). Unwired 6 (no
  module listener, no Go producer): silk trader, Fishing
  Trawler, Tindel Marchant, Ardougne lever, Probita,
  swordchick. Content-bearing modules included: Bert daily
  sand, Iban upgrade, castle chest, Yanille pick-lock door,
  Combat Training Camp / Magic Guild crossings, elite stages.
- Fremennik 19/34. Wired-live 18; already elsewhere 1
  (Rellekka lap). Wired fail-closed: eagle, Miscellania
  approval, Neitiznot shield, lighthouse (gate live),
  fairy ring (teleport:landed payload), pet rock (no
  construction menagerie query — invented
  construction:in-menagerie unanswered), quest-gated on
  unported Giant Dwarf / Eadgar's Ruse / Lunar Diplomacy /
  Fremennik Isles. Fremennik Trials gates work.
- Kandarin 38/43. Wired-live 33; already elsewhere 5
  (Galahad's tea, Barbarian + Seers' laps, Ranging Guild
  entry, maple shortbow). Wired fail-closed 4: Barbarian
  Assault wave/granite body/blackboard, fairy-ring ALS.
  Unwired 1: Mind helmet (Elemental Workshop II unported).
- Kourend & Kebos 31/43. Wired-live 26; already elsewhere 5
  (castle altar, Shayzien lap, Woodcutting Guild entry +
  redwood logs, Logavano seeds). Wired fail-closed 9:
  Arceuus book, Piscarilius crane, Ginea intelligence, Khaled
  artefact, Land's End boat, Tyss spellbook, Kharedst's
  memoirs, CIR fairy ring, Hosidius house entry (poh:entered
  payload carries tile, not portal index). No listener 3:
  Sandcrab, Wintertodt, Chambers of Xeric.
- Western Provinces 35/44. Wired-live 31; already elsewhere
  4 (Gnome Stronghold + Ape Atoll laps, oak/magic bows).
  Wired fail-closed 8: eagle, 4 chompy-hat tasks, gnome
  restaurant, crystal saw, Zulrah. Unwired 1: Gnomeball goal.
- Cape: full (Twiggy variant/condition/sale/hood/receipt,
  all-complete from package progress, trimmed via
  quest-cape:can-use). NotedDrops: full both files (Desert
  horns, Falador mole, Karamja hide/bars, Wilderness dragon
  bones ex-KBD, Fremennik Dagannoth King bones, aviansie
  bars + GWD always-noted; toggles absent as in TS).

## Go seams / deviations (named)

- Sequence/stage resets read diary:task-completed (newly
  completed) where TS reads diary:task's completed answer
  (Phase 117 precedent): Kandarin ordered sequences, Western
  chop-burn pairs, Fremennik tiara/kings, Ardougne elite
  stages. Package-level pending/stage stores; shared state
  struct untouched.
- Payload adaptations, fail-closed where the Go payload lacks
  the TS field: teleport:landed has no source/code (fairy-ring
  tasks closed until fairy rings land); poh:entered carries
  entry tile not portal index (Hosidius house closed);
  equipment:changed has no change detail (salve equip reads
  worn amulet); crafting:spun has no station (crossbow string
  reads tile beside Witchaven wheel); mining:success location
  is the rock tile (Western mining).
- Fremennik generals accept any private area (godwars:kill
  producer already gates inGodWars; no chamber query).
- NotedDrops mutates typed *npcdrops.RollEvent in place;
  tier completion read from package progress; Wilderness
  membership via levelled strips (Phase 117 precedent).
- Diary attribute keys keep TS names, persisted with TS
  defaults.

# Phase 124 — Areas final

Tyler: port all areas. HEAD 50bc85f (content 208/577,
quests 70/193, 6,592 tests). Remaining 3 of 53 upstream
areas/*.plugin.js (PHASE120_PLAN.md census; 50 ported
incl. Wilderness remainder Phase 123):

- DeathsOffice: plugin 19 + deathsoffice/ Coffer 228,
  Common 195, Death 311, Entrances 94, Instance 274,
  Retrieval 215, Tutorial 213 + data/deaths-office.json
  18 transcribed.
- FossilIslandUnderwater: plugin 295 +
  fossilislandunderwater/ Tears 239, Training 127 +
  data/fossil-island-underwater.json 75 transcribed.
- MotherlodeMine: plugin 248 + motherlode/ Crates 54,
  Machine 372, Rockfalls 111, State 147, Veins 222,
  World 49. Crawl/dark tunnel already in shortcuts
  (Phase 95); Falador diary already listens for
  motherlode:strut-repaired.

Data transcribed to Go literals; no verbatim import.
Content 208 -> 211/577 expected; areas 53/53 verified
against census at close-out.

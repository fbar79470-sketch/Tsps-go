# Phase 123 — Areas batch 4

Tyler: port all areas. HEAD 05935da (content 205/577,
quests 70/193, 6,578 tests). Remaining 7 from
PHASE122_PLAN.md. This batch: RevenantCaves 410,
WildernessObelisks 367 + data 49, FeroxEnclave 25 +
ferox/ 667, Wilderness remainder (Wilderness.plugin.js
770 — canAttack already in internal/content/wilderness —
plus wilderness/ Statistics 52, Diary 136,
FountainOfRune 138, DemonicRuins 112). Data transcribed
to Go literals; no verbatim import (wilderness-obelisks
JSON included).

- RevenantCaves: three entrances + 100k fee (inventory/
  bank, prompt/don't-ask, paid until death in caves or
  PvP death in Wilderness, killer loot), crevice warning
  720, two exits, teleport scroll (sub-options, Config,
  level-20 limit, stored-scroll events), singles-plus
  varbit 5961, login varbits.
- WildernessObelisks: six obelisks + house obelisk,
  Activate random / Teleport to Destination + Set
  Destination menu 187 after hard Wilderness diary,
  recorded timeline (glow/smoke/portal/teleport at 13),
  pad travellers, teleblock stays, house warning screen.
- FeroxEnclave: barriers (warning, teleblock entry
  refusal, safe town/buffer varbits), Pool of
  Refreshment restore, Clan Wars FFA (portals, overlay,
  XP disable, safe death/respawn, meteors), Castle Wars
  portal + F2P return, random-events eligibility.
- Wilderness remainder: web slashing (chance by blade,
  aranea wade, regrow), pvp_icons overlay sync,
  canTeleport/aggression, statistics K/D, demonic ruins,
  fountain/diary remainders not already wired.

Content 205 -> 208/577 expected (Wilderness already
counted; remainder extends it).

Remaining after batch (3): DeathsOffice 1567,
FossilIslandUnderwater 736, MotherlodeMine 1203.

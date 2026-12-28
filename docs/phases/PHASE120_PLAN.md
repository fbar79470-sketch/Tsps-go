# Phase 120 — Areas census + batch 1

Tyler: port all areas. Upstream (read-only, bfd81e3)
`server/plugins/areas/`: 53 `*.plugin.js` (8,689 lines) +
subdirectories (brimhavendungeon 409, deathsoffice 1,530,
edgevilledungeon 146, ferox 667, fossilislandunderwater 366,
moruirek 36, motherlode 955, shantaypass 743,
strongholdofsecurity 860, tutorialisland 1,908,
warriors-guild 1,805, wilderness 438, wyrmscraig 109) +
`data/*.json` 2,605. Sizes below are plugin + owned
subdirectory + owned data file. Verified against Go plugin
registrations at HEAD 08bbd75 (content 177/577, quests
70/193). Data transcribed to Go literals; no verbatim JSON
import (desert-quarry.json included).

## Already ported (19/53 + Stronghold)

BrimhavenDungeon 22+409+12 (karamja pkg), ChampionsGuild 57,
CooksGuild 155, CraftingGuild 143, DesertHeat 236+71
(desert pkg), EdgevilleDungeon 17+146+26 (Phase 119),
GrandTree 102 (grandtreedoors), Karamja 67, MiningGuild 165,
MythsGuild 56, MythsGuildBarrier 99, RangingGuild 196+8,
ShantayPass 16+743, SlayerTower 150, TaverleyDungeon 219,
TutorialIsland 41+1,908+1,388, WarriorsGuild 28+1,805,
WildernessGodWarsBoulder 51 (godwars pkg), Wilderness
770+438 PARTIAL (internal/content/wilderness is the
canAttack PvP gate only; wildernessditch is separate —
webs/obelisks/statistics/Ferox/Resource helpers and the
wilderness/ units remain), plus StrongholdOfSecurity
(subdirectory plugin 860+747, folded into shortcuts pkg,
Phase 97; not one of the 53).

## This batch (9, all verified unported; content 177 -> 186)

New package `internal/content/areas`, one file per area,
nine plugin values; cache gameval ids resolved via
SetDefinitions (karamja precedent, fail-closed without
cache), identifier ids transcribed from upstream
Npc/Object/ItemIdentifiers.

- AgilityPyramid 107 (members): sliding blocks 5788/5787,
  slide offsets [1,2,2,2,1], periods 15/13, area sound
  1395 r5, outward push down a floor + 8 damage, varbit
  1550 sync. Gap: Go has no NPC blocks-players flag, so a
  block does not stop player pathing (upstream capture);
  slide/push/sound ported.
- AncientPyramidMummies 74 (members, name "Ancient Pyramid
  Mummies"): mummies 720-723 <-> alight 725-728 on
  accurate fire spell (damage > 0) / lit fire arrow from
  the ammo slot; water spell douses; league task emit.
- Burthorpe 136 (members): drill sergeant 4084 + soldiers
  4086 every 5 ticks (weighted punch/kick/block/defend,
  40-cycle delay), sparring 4087 every 4-6, eating
  4089-4091 every 4-7; busy (combat target) skipped.
- DesertQuarry 229+67 data (members): Drew (grinder_drew)
  Talk-to/Claim Sand/Check/Deposit buckets + grinder
  Deposit + sandstone-on-grinder; buckets/sand persisted
  attributes, 25,000 caps, noted sand 50 coins each,
  deliverable-amount rule. No diary emit upstream.
- DraynorGuardTree 305: wom_tree Chop down (axe swing,
  complaint after 2 ticks, no logs), Talk-to branches
  (heard-robbery persisted attribute + wom_bankjob varbit
  via npc-dialogue:line listener), stew for 30 coins,
  bowl dropped after 25 ticks, other items waved away.
- HouseOnTheHillChest 202 (members): stone chest 30720
  Search; numulite 21555 hole discovery persisted, then
  100-numilite tries: open/clunk/spike thirds, notes
  21664-21682 lowest unowned (inventory/equipment/bank),
  spike damage 5+HP/20 capped below lethal,
  collection-log:obtain emit. Gap (upstream's own): Fossil
  Island note book ownership not counted (no note book).
- McGruborsWood 46: main gate 52/53 at 2649-2650,3470
  locked via door:toggle claim; outside approach starts
  Forester 4076 refusal dialogue variant.
- Misthalin 248: Edgeville ladder/trapdoor, Varrock
  manhole 881<->882 + sewer, Wizards' Tower basement
  ladders 2147/2148, Lumbridge Swamp Caves dark hole
  5947 rope (persisted, varbit 279, sound 1774, side
  landings) — climbs via ladders:climbUp/Down.
- WhiteWolfMountain 181 (members): rock slide
  (herorockslide) Investigate/Mine, pickaxe via
  mining:best-pickaxe + 50 Mining (boostable), stage locs
  at +1/+3, cleared +5, walk-through +6, respawn +9 once
  footprint clear, no XP.

No diary:task emits exist in these nine upstream files.

## Remaining after this batch (25/53)

CatacombsOfKourend 272, ColossalWyrmAgility 272,
DeathsOffice 19+1,530+18=1,567, DorgeshKaanLamps
206+66=272, DorgeshuunGuides 116, FeroxEnclave 25+667=692,
ForthosDungeon 58, FossilIslandUnderwater 295+366+75=736,
FossilStorage 330+52=382, KalphiteCave 86, Keldagrim 147,
MorUiRek 230+36=266, MotherlodeMine 248+955=1,203,
PortPhasmatysBarrier 344, PortPhasmatysGhosts 139,
Rellekka 30, ResourceArea 196, RevenantCaves 410,
SulphurMine 81, Trollheim 51, WerewolfAgility 250,
WerewolfSkullball 308+17=325, Wilderness remainder
(770+438, partial — see above), WildernessObelisks
367+49=416, Wyrmscraig 18+109+9=136, WyvernCave 73.

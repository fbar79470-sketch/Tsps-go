# Phase 121 — Areas batch 2

Tyler: port all areas. HEAD 8ef34fa (content 186/577,
quests 70/193). Batch from PHASE120_PLAN.md remaining 25:
the small/medium eleven. All members:true upstream.
Data transcribed to Go literals; no verbatim import
(wyrmscraig.json included). Identifier ids transcribed
from upstream elvarg/util/{Npc,Object,Item}Identifiers.ts.

- ForthosDungeon 58: Grubby Door 34840 Pick-lock, 57
  Thieving, 10 XP, human_pickuptable seq (cache-resolved,
  skipped without cache), handed across gateway tile,
  DOOR_OPEN sound.
- KalphiteCave 86: multi area x3267-3340 y9474-9542;
  canAttack refuses off-task (slayer:on-task query),
  Buggie message + transcript variant by ghostspeak worn,
  refusal aloud only for player's own non-retaliating
  target.
- Rellekka 30: Tunnel Enter at 2731,3712 -> 2773,10162.
- SulphurMine 81: area process, gas clouds 7070 3x3,
  1 dmg filtered (gas mask/facemask/slayer helmet name)
  else 1-3 per cloud per tick, bank-chest safe box.
  Gap: cloud spawn tiles are world spawns, not plugin.
- Trollheim 51: area process anchors Thrower trolls
  (movement blocked + queue reset) while targeted.
- WyvernCave 73: north cave canAttack, wyvern names,
  Weve message + line (chatang3 seq cache-resolved),
  same silent-probe rule.
- DorgeshuunGuides 116: Kazgar/Mistag/Dartog routes,
  spam line, fade 174/948 alpha 200, move +3, fade-in
  +4, close +6, movement blocked; transcript message
  steps, watermill gated on death_to_the_dorgeshuun
  complete (quest:is-complete).
- Wyrmscraig 18+109+9: cave Enter 62219 / Exit 62220,
  crawl anim 2796 + sound 2454, busy varbit 12393,
  fade alpha 255, move +2 facing, fade-in +3, close +5.
- Keldagrim 147: passages 5014/5973/5998, house stairs
  6085-6089 via ladders:climbUp/Down, city zone enter
  emits keldagrim:entered-city, ferrymen 4896/4897
  Travel + transcript variant/conditions/crossing,
  2-coin fare (1-coin exception, Charos free steps),
  refusal select of no-fare condition branch.
- PortPhasmatysGhosts 139: town ghosts variant +
  ghostspeak conditions (understandsGhosts transcribed
  from barrier plugin: amulet 552/4250 or Morytania
  legs 13113-13115), innkeeper wail, shopkeeper Trade
  wail, banker/booth quick-bank variant + statement box
  step. Gap: town bank booth loc id cache-resolved
  (ahoy_bankbooth), fail-closed without cache.
- ResourceArea 196: gate 26760 click, fee by Wilderness
  diary tier (diary:is-complete: 7500/6000/3750/free),
  prompt, pay + spam message, sounds 71/2400, swing
  visuals, obstacle walk across, leave free with delay,
  login inside -> outside. Gap: swing shown to crossing
  player only (AlKharidGate precedent; upstream shows
  all viewers in scene); Peek unported upstream too.

Content 186 -> 197/577 expected.

Remaining after batch (14): CatacombsOfKourend 272,
ColossalWyrmAgility 272, DeathsOffice 1567,
DorgeshKaanLamps 272, FeroxEnclave 692,
FossilIslandUnderwater 736, FossilStorage 382,
MorUiRek 266, MotherlodeMine 1203,
PortPhasmatysBarrier 344, RevenantCaves 410,
WerewolfAgility 250, WerewolfSkullball 325,
Wilderness remainder, WildernessObelisks 416.
(That is 15 lines counting Wilderness remainder.)

# Phase 139 — Upstream delta batch 1

Tyler: upstream before Castle Wars. `PHASE139_PLAN.md` in tree is the
cancelled Castle Wars dispatch's plan — left untouched; this file is
the upstream batch plan.

Census: `~/workspace/upstream-delta-census-2026-12-24.md`.
Old upstream bfd81e3 (577 entries) → new a2f38f71 (685 entries,
+109/−1, cache still rev 242). Go content 219/577 recounts
219/685 before this phase; quests 120/193 (quests stopped).

## Batch 1 (smallest/highest-value new entries, seam-censused)

Items: SalveAmulet (named gap), MagicShortbowScroll, Ectoplasmator,
NecklaceOfFaith, MagicFang, ScalyBlueDragonhide, DyeMixing.
Npcs/areas/bosses/achievements: Karim, Zogres, Pellem,
KourendTalismanDrops, KillCountMessages, GrimstoneDungeon,
CrombwickManor.
Combat/objects/interface/areas: RecoilImmunity, FlatArmour,
FarmingShed, SpellbookSublist, StreakInfo, BeautifulScenery,
KourendWoodland.

21 entries. Data transcribed/cache-read; no verbatim imports.
Generic-covered behaviour is not duplicated — plugin registers and
answers the upstream emits/seams only.

## Remaining delta queue (after batch 1)

- ~88 new entries: areas (BabaYagasHouse, CharredIsland,
  DarkmeyerWall, EnchantedValley, FossilBoneMachine,
  KaruulmSlayerDungeon, KillerwattPlane, MuseumCamp/Entrance,
  WaterbirthPressureDoors), items (~22 more incl. BurningClaws,
  DragonHunterLance, NoxiousHalberd, TwinflameStaff,
  CombinationRunes, TeleportAnchoringScroll, BryophytasStaff),
  npcs (~20 incl. Hydras, BasiliskKnights, Nechryael, Drakes,
  Taxidermist, NpcChatter), world (14 incl. RespawnPoints,
  DorgeshKaanTrain, DistantWorld, Vineyard, ShiloFurnace),
  objects (~6), interface (BankSettings, NpcContact, KillLog,
  GroupStorage, AccountManagement, PopoutPanel, BankTutorial),
  modes (DeadmanMode, EchoBosses, GroupIronman — systems, own
  phases), KnightWaves, LeechfinFishing, Disease,
  PrifddinasRabbit, RottenPotato, ItemInspects, WarningScreens,
  editors/commands (MapEditorCommands, GroundItemsEditor,
  CustomSprites/Animations — admin tooling, low priority).
- 5 new quests (quests stopped at Tyler's word).
- 269 changed ported entries: triage player-visible fixes only.
- Engine/protocol selective sync where new content needs it.
- Castle Wars queued after upstream batches (Tyler order).

package main

import (
	"bytes"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/config"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestNewPluginHubLoadsCompiledInContent(t *testing.T) {
	// A free world (MembersWorld unset) loads the compiled-in
	// content except the members-only GracefulOutfit and
	// SeekingArrows, which the members gate drops: AdminCommands
	// (phase 38, no members flag) loads first, then BankBooths
	// (phase 46, no members flag — F2P), then DateMinutes
	// (phase 10), Doors (phase 48, no members flag) between
	// DateMinutes and LumbridgeGuide, Ladders (phase 49, no
	// members flag) between Doors and LumbridgeGuide,
	// LumbridgeGuide (phase 23, no members flag), NpcDrops
	// (phase 50, no members flag) between LumbridgeGuide and
	// Shopkeepers (phase 41, no members flag), the phase-45
	// standard-book effects (Standard Bindings, Standard Curses,
	// Freezes, TeleBlock, ElementalStaves, no members flags)
	// load between Shopkeepers and Wilderness (phase 51, no
	// members flag), WildernessDitch (phase 40,
	// no members flag), WorldAdmin (phase 76, no members
	// flag), WornWeights (phase 22), Enchant
	// Jewellery (phase 45, no members flag — F2P) between
	// WornWeights and Fishing, and Woodcutting (phase 32, no
	// members flag). Fishing (phase 35, no members flag — F2P)
	// loads between EnchantJewellery and Mining. Woodcutting
	// loads after WornWeights in the observed load order (Go
	// init order, not the order of the blank imports in
	// pluginwiring.go). Mining (phase 42, no members flag —
	// F2P) loads between Fishing and Woodcutting. Cooking
	// (phase 36, no members flag — F2P) loads after
	// Woodcutting. Crafting (phase 44, no members flag — F2P)
	// loads between Cooking and Smithing. SpellTeleports
	// (phase 51, no members flag — F2P) loads between
	// Shopkeepers and the phase-45 standard-book effects.
	// Prayer (phase 52, no members flag — F2P) loads between
	// Mining and Woodcutting. Firemaking (phase 53, no members
	// flag — F2P) loads between Woodcutting and Cooking.
	// Quests (phase 68, no members flag — Doric's Quest is
	// F2P) loads after Smithing; the Phase 88 batch-1 interface
	// plugins (no members flags) load last, in registration order.
	hub, err := newPluginHub(&config.World{}, log.Default(), nil)
	if err != nil {
		t.Fatalf("newPluginHub: %v", err)
	}
	loaded := hub.Loaded()
	want := []string{"BankBooths", "CollectionLog", "DateMinutes", "WaterSources", "Doors", "Dragons", "ArceuusQuestLock", "Ladders", "EdgevilleDungeon", "LumbridgeGuide", "Food", "Potions", "NpcDrops", "Pickable", "Windmill", "PlayerBots", "StressTestBots", "AdminCommands", "Settings", "ShantayPass", "Shopkeepers", "SideJournalDefaults", "SpellTeleports", "Standard Bindings", "Standard Curses", "Freezes", "TeleBlock", "ElementalStaves", "BeginnerTreasureTrails", "CasketRewardScreen", "ClueCapacity", "Wilderness", "WildernessDitch", "WorldAdmin", "WornWeights", "XpReward", "Hans", "Emotes", "QuestRewardLamps", "EnchantJewellery", "Fishing", "Mining", "ChampionsGuild", "CooksGuild", "CraftingGuild", "MiningGuild", "Prayer", "Woodcutting", "Firemaking", "Karamja", "Runecrafting", "ShootingStars", "AgentMcp", "Cooking", "Crafting", "DuelArena", "DuelStaking", "GiantLairs", "GrandExchange", "DraynorGuardTree", "McGruborsWood", "Misthalin", "FeroxEnclave", "WildernessRemainder", "DeathsOffice", "CombatAchievements", "EquipmentStats", "Darkness", "Tanning", "AlKharidGate", "StrayDogs", "HighwaymanToll", "BrokenItems", "Smithing", "Quests", "IgnoreList", "Trading", "WasdCamera", "AlchemyWarningThreshold", "BossKillCount", "CloseButtons", "LoginTips", "StaffCrowns", "Poison Timer", "Freeze Timer", "MaxHitThreshold", "AntiDragDelay", "Vengeance Timer", "LootTracker", "CameraShake", "AcceptAid", "RunAutoEnable", "TabFilters", "Notifications", "WelcomeScreen", "Buff Bar Start", "SkillGuide", "ValueWarnings", "ScreenHighlight", "BankPin", "Commands", "Grouping", "FriendsList", "SetSkillLevel", "WorldMapPosition", "Hitpoints XP Rate", "World Map Players", "SideChannels", "ReportAbuse", "ItemsKeptOnDeath", "DestroyItem", "MinigameTeleports", "ActivityAdviser", "TeleportInterface", "Teleports", "SkillLevelUp", "BossHud", "Buff Timers", "BankSpace", "PriceChecker", "CustomShops", "MaxHitsInterface", "Omnishop", "RottenPotato", "WarningScreens", "MuseumEntrance", "CommemorativePlaques", "MessageScrolls", "LockedDoors", "MonkeySpeak", "AliLeafletDropper", "PopoutPanel", "BankTutorial", "Catablepon", "CustomAnimations", "Imps", "BryophytasStaff", "DistantWorld", "RespawnPoints", "BankSettings", "NpcChatter", "CustomSprites", "GroundItemsEditor", "MapEditorCommands", "AccountManagement", "GroupIronman", "GroupStorage", "DyeMixing", "FlatArmour", "FarmingShed", "SpellbookSublist", "StreakInfo", "Karim", "GoblinMail", "AvasAccumulator", "BananaTree", "PvpTutorial", "RisingSunInn", "SkullPrevention", "ClickTeleport", "TrainingSkeleton", "Spade", "AttackDummies", "Baraek", "MartinThwait", "Chronicle", "Emblems", "EmptyContainers", "Chests", "Bartenders", "Signposts", "PlayerOnlineTimer", "Monster Inspect", "AggressionToggle", "SaveEvents", "Retribution", "PvpStatistics", "ExactMoveCommand", "HeadbarColourCommands", "TableItems", "Wyson", "WineOfZamorak", "DairyCow", "BerryBushes", "NoteExchange", "RejuvenationPool", "MultiHitWeapons", "MaxGear", "Brutus", "BankDepositBooth", "Apothecary", "AnimationStalls", "CamdozaalGolems", "CountDraynor", "PlayerHitSounds", "PluginPerfCommand", "LostProperty", "ScenerySearch", "EscapeCrystal", "HomeTeleports", "Altars", "EventScheduler", "SeasonalRares", "ItemStyles", "OpenableItems", "OrnamentKits", "SteelKeyRing", "TransformationRings", "MultiCombatApi", "GameUpdate", "HolidayRewards", "HolidayToys", "Elvarg", "Levers", "Music", "MakeOverMage", "DisplayName", "PlayerCommands", "Makeover", "Bonds", "HardcoreWorld", "Ironman", "Canoes", "LocTeleports", "CorporealBeast", "WildernessChests", "PartyRoom", "AdventurePaths", "EquipmentEffects", "Gravestones", "NpcDialogues", "PvpMode", "KillStreaks", "DoomOfMokhaiotl", "Pets", "SaveHistory", "BirthdayAnniversaryEvents", "EasterEvents", "Tutors", "HalloweenEvents", "ChristmasDinner", "LootKeys", "Camdozaal", "Forestry", "ClanWars", "Clans", "OfflineQuestHelper", "RandomEvents", "SpecialAttacks", "LastManStanding", "FreeToPlay", "Characters", "FreeMovement", "Elemental Spells", "Autosave", "JsonPlayerPersistence", "SqlitePlayerPersistence", "IndexedDbPlayerPersistence", "NpcSpawns", "ItemDefinitionLoader", "DefinitionArchives", "CacheEditorCatalog", "CacheEditorAuthoring", "EditModeApi", "ProceduralRegionStream"}
	if len(loaded) != len(want) {
		t.Fatalf("Loaded() = %v, want %v", loaded, want)
	}
	for i, name := range want {
		if loaded[i] != name {
			t.Fatalf("Loaded() = %v, want %v", loaded, want)
		}
	}
}

func TestNewPluginHubLoadsMembersContentOnMembersWorld(t *testing.T) {
	// A members world loads GracefulOutfit too (members: true,
	// GracefulOutfit.plugin.js), between DateMinutes and
	// LumbridgeGuide in blank-import order, Ladders (phase 49,
	// no members flag) between GracefulOutfit and LumbridgeGuide,
	// and SeekingArrows
	// (members: true, SeekingArrows.plugin.js, phase 24)
	// between LumbridgeGuide and WornWeights; Shopkeepers
	// (phase 41, no members flag) loads between SeekingArrows
	// and the phase-45 standard-book effects (Standard
	// Bindings, Standard Curses, Freezes, TeleBlock,
	// ElementalStaves, no members flags), which load between
	// Shopkeepers and Wilderness; Wilderness (phase 51, no
	// members flag) loads between the standard-book effects
	// and WildernessDitch; WildernessDitch (phase
	// 40, no members flag) loads between the standard-book
	// effects and WornWeights; EnchantJewellery (phase 45, no
	// members flag — F2P) loads between WornWeights and
	// Fishing; Fletching (members: true, phase 34) loads
	// between Fishing and Mining; Fishing (phase 35, no members
	// flag — F2P) loads between EnchantJewellery and Fletching,
	// and Woodcutting (phase 32, no members flag) loads before
	// Cooking (phase 36, no members flag — F2P). Mining (phase
	// 42, no members flag — F2P) loads between Fletching and
	// Woodcutting. Smithing (phase 43, no members flag — F2P)
	// loads last, after Crafting (phase 44, no members flag —
	// F2P), which loads between Cooking and Smithing.
	// AdminCommands (phase 38, no members flag) loads first,
	// before DateMinutes, and BankBooths (phase 46, no members
	// flag — F2P) loads second, between AdminCommands and
	// DateMinutes. Lunar (phase 51, members: true) loads between
	// LumbridgeGuide and NpcDrops; SpellTeleports (phase 51, no
	// members flag — F2P) loads between Shopkeepers and the
	// phase-45 standard-book effects. Firemaking (phase 53, no
	// members flag — F2P) loads between Woodcutting and Cooking.
	// Slayer (phase 54, members: true) loads between Crafting
	// and Smithing. Herblore (phase 55, members: true) loads
	// between GracefulOutfit and Ladders. Thieving (phase 56,
	// members: true) loads between the standard-book effects
	// (ElementalStaves) and Wilderness. Farming (phase 57,
	// members: true) loads between Woodcutting and Firemaking.
	// Agility (phase 58, members: true) loads between Ladders
	// and LumbridgeGuide. Runecrafting (phase 59, no members
	// flag — F2P) loads between Firemaking and Cooking.
	// Construction (phase 60, members: true) loads between
	// Agility and LumbridgeGuide. Load order is Go init order
	// (alphabetical wiring files in cmd/server first import
	// each content package), not the blank-import order in
	// pluginwiring.go: constructionwire.go's import lands it
	// here — the B slice's first guess (between Doors and
	// GracefulOutfit) did not match the observed order.
	// Hunter (phase 61, members: true) loads between
	// Firemaking and Runecrafting. Sailing (phase 62,
	// members: true) loads between Runecrafting and
	// Cooking (observed Go init order). The Prayer cluster
	// (phase 64, all members: true) loads: Ectofuntus
	// between Doors and GracefulOutfit, PrayerUnlocks
	// between NpcDrops and AdminCommands, BoneAltars
	// between Mining and Prayer, RalosRise between
	// Construction and Woodcutting, BarbarianPyres between
	// Firemaking and Hunter. AdminCommands now loads after
	// NpcDrops (its prayer:unlock emit imports the
	// prayerunlocks payload type, shifting init order);
	// Construction loads after Prayer.
	hub, err := newPluginHub(&config.World{MembersWorld: true}, log.Default(), nil)
	if err != nil {
		t.Fatalf("newPluginHub: %v", err)
	}
	loaded := hub.Loaded()
	want := []string{"BankBooths", "Barrows", "BarrowsEquipment", "BoltEnchanting", "CollectionLog", "DateMinutes", "Waterskins", "DesertHeat", "WaterSources", "Doors", "Dragons", "DrakansMedallion", "DwarfCannon", "Ectofuntus", "Entrana", "GnomeGliders", "GracefulOutfit", "GrandTree", "Greegrees", "Herblore", "Arceuus", "ArceuusQuestLock", "Reanimation", "Jewellery", "RingOfWealth", "Lightbearer", "Ladders", "Agility", "AgilityDispenser", "EdgevilleDungeon", "KingBlackDragon", "LumbridgeGuide", "Lunar", "Food", "Potions", "MagicCarpets", "NpcDrops", "PestControl", "Pickable", "Windmill", "PlayerBots", "StressTestBots", "PrayerUnlocks", "AdminCommands", "SeekingArrows", "Settings", "ShantayPass", "Shopkeepers", "Shortcuts", "SideJournalDefaults", "SlayerTower", "SpellTeleports", "Standard Bindings", "Standard Curses", "Freezes", "TeleBlock", "ElementalStaves", "TaverleyDungeon", "TearsOfGuthix", "Thieving", "ToxicBlowpipe", "BeginnerTreasureTrails", "CasketRewardScreen", "ClueCapacity", "RewardCaskets", "TreasureTrails", "WarriorsGuild", "Wilderness", "WildernessDitch", "WorldAdmin", "WornWeights", "XpReward", "AchievementDiaries", "Hans", "Emotes", "Museum", "QuestRewardLamps", "EnchantJewellery", "Fishing", "Fletching", "Mining", "ChampionsGuild", "CooksGuild", "CraftingGuild", "MiningGuild", "MythsGuild", "MythsGuildBarrier", "RangingGuild", "BoneAltars", "Prayer", "Construction", "RalosRise", "Woodcutting", "Farming", "Firemaking", "BarbarianPyres", "Hunter", "Karamja", "BrimhavenDungeon", "Runecrafting", "Sailing", "Sawmill", "ShootingStars", "SkillCapes", "SpiritTrees", "AgentMcp", "CharterShips", "Cooking", "Crafting", "CraftingSpells", "DuelArena", "DuelStaking", "EagleTransport", "GiantLairs", "GrandExchange", "Slayer", "AgilityPyramid", "Ancient Pyramid Mummies", "Burthorpe", "DesertQuarry", "DraynorGuardTree", "HouseOnTheHillChest", "McGruborsWood", "Misthalin", "WhiteWolfMountain", "ForthosDungeon", "KalphiteCave", "Rellekka", "SulphurMine", "Trollheim", "WyvernCave", "DorgeshuunGuides", "Wyrmscraig", "Keldagrim", "PortPhasmatysGhosts", "ResourceArea", "CatacombsOfKourend", "ColossalWyrmAgility", "DorgeshKaanLamps", "MorUiRek", "WerewolfAgility", "WerewolfSkullball", "PortPhasmatysBarrier", "FossilStorage", "RevenantCaves", "WildernessObelisks", "FeroxEnclave", "WildernessRemainder", "DeathsOffice", "FossilIslandUnderwater", "MotherlodeMine", "CombatAchievements", "EquipmentStats", "LightSources", "OilLights", "Darkness", "Tanning", "AlKharidGate", "StrayDogs", "AbyssalTentacle", "SlayerHelmet", "NeitiznotFaceguard", "SaradominSword", "HighwaymanToll", "Splitbark", "BrokenItems", "Smithing", "Quests", "QuestCape", "FairyRings", "IgnoreList", "Trading", "WasdCamera", "AlchemyWarningThreshold", "BossKillCount", "CloseButtons", "LoginTips", "StaffCrowns", "Poison Timer", "Freeze Timer", "MaxHitThreshold", "AntiDragDelay", "Vengeance Timer", "LootTracker", "CameraShake", "AcceptAid", "RunAutoEnable", "TabFilters", "Notifications", "WelcomeScreen", "Buff Bar Start", "SkillGuide", "ValueWarnings", "ScreenHighlight", "BankPin", "Commands", "Grouping", "FriendsList", "SetSkillLevel", "WorldMapPosition", "Hitpoints XP Rate", "World Map Players", "SideChannels", "ReportAbuse", "ItemsKeptOnDeath", "DestroyItem", "MinigameTeleports", "ActivityAdviser", "TeleportInterface", "Teleports", "SkillLevelUp", "BossHud", "Buff Timers", "BankSpace", "PriceChecker", "CustomShops", "MaxHitsInterface", "Omnishop", "Cerberus", "GodWars", "WildernessGodWarsBoulder", "MageArena", "RottenPotato", "ItemInspects", "MeiyerditchTattyNote", "CalcifiedMoth", "ZurielsStaff", "BurningClaws", "TeleportSpheres", "WarningScreens", "AldarinCauldron", "DairyBuffalo", "MuseumEntrance", "ZanarisMarket", "FossilBoneMachine", "DarkmeyerWall", "ShadowSpiders", "Amrod", "CommemorativePlaques", "CrystalSaw", "CandleSeller", "Alpaca", "NightmareStaffOrbs", "CombinationRunes", "NoxiousHalberd", "GuardianBoots", "DragonHunterLance", "RiteOfVileTransference", "LithkrenVaultNotes", "KaruulmSlayerDungeon", "MessageScrolls", "LockedDoors", "KillerwattPlane", "PineapplePlant", "BirdBath", "MonkeySpeak", "AliLeafletDropper", "PopoutPanel", "BankTutorial", "Catablepon", "Peter", "Drakes", "SailorsAmulet", "QuartzSceptres", "Fishbowl", "TeleportAnchoringScroll", "TwinflameStaff", "BasaltTeleports", "FireOfEternalLight", "BabaYagasHouse", "MuseumCamp", "CharredIsland", "CustomAnimations", "Bellshroom", "DorgeshKaanTrain", "NpcContact", "KillLog", "WizardJalarast", "Disease", "ElunedEnchant", "BasiliskKnights", "CivilianCats", "Imps", "BryophytasStaff", "PrifddinasRabbit", "Nechryael", "EtchedFangs", "EnchantedValley", "DistantWorld", "RespawnPoints", "TarSwampMushroom", "WaterbirthPressureDoors", "Taxidermist", "VikingShouters", "BankSettings", "Barlak", "ShiloFurnace", "NpcChatter", "Vineyard", "Hydras", "KnightWaves", "EchoBosses", "LeechfinFishing", "CustomSprites", "GroundItemsEditor", "MapEditorCommands", "AccountManagement", "GroupIronman", "GroupStorage", "DeadmanMode", "SalveAmulet", "MagicShortbowScroll", "Ectoplasmator", "NecklaceOfFaith", "MagicFang", "ScalyBlueDragonhide", "DyeMixing", "RecoilImmunity", "FlatArmour", "FarmingShed", "SpellbookSublist", "StreakInfo", "BeautifulScenery", "KourendWoodland", "Karim", "Zogres", "Pellem", "KourendTalismanDrops", "KillCountMessages", "GrimstoneDungeon", "CrombwickManor", "DragonboneNecklace", "RingOfVisibility", "MythicalCape", "BraceletOfClay", "GoblinMail", "RockCake", "AvasAccumulator", "PhoenixNecklace", "BananaTree", "RottenTomatoCrate", "PvpTutorial", "RisingSunInn", "SkullPrevention", "BountyHunterWeapons", "DesertTreasureScoreboards", "ClickTeleport", "ChargeFade", "TrainingSkeleton", "LeafyPalmTree", "SandPits", "Spade", "AttackDummies", "ZombiePirates", "AncientRings", "RingOfRecoil", "Baraek", "MartinThwait", "RingOfLife", "SpellRuneSaving", "DevilsElement", "Killerwatt", "CanifisCitizens", "CapeOfSkulls", "HarmonisedNightmareStaff", "VolcanicForge", "CrystalRecolour", "NeverKeptOnDeath", "QuestRewardDeathCoins", "EternalTeleportCrystal", "AvernicDefender", "Chronicle", "Emblems", "EmptyContainers", "Chests", "Caique", "SwampBubbles", "Tyss", "RuniteGolem", "Bartenders", "Signposts", "PlayerOnlineTimer", "Monster Inspect", "AggressionToggle", "SaveEvents", "Retribution", "PvpStatistics", "ExactMoveCommand", "HeadbarColourCommands", "TableItems", "Wyson", "WineOfZamorak", "DairyCow", "BerryBushes", "NoteExchange", "RejuvenationPool", "PegasianBoots", "AvernicTreads", "MithrilSeeds", "HoopSnake", "WeaponPoison", "OrnateMaulHandle", "GiantsoulAmulet", "CrystalHalberd", "Arclight", "Pennant", "SoulreaperAxe", "MultiHitWeapons", "AscensionCrossbows", "TwistedBow", "Keris", "VoidEquipment", "Burns", "SlayersStaff", "IbansStaff", "BlightedSpellSacks", "GoadingPotion", "SurgePotion", "LunarCures", "Camulet", "BottomlessMilkBucket", "PendantOfAtes", "MaxGear", "Brutus", "LakeMolchBoaty", "LadyOfTheWaves", "SilkMerchant", "MagicMushtrees", "Zahur", "BankDepositBooth", "Apothecary", "AnimationStalls", "NaturesRecurve", "EclipseAtlatl", "Frostweaver", "VsHelm", "DrygoreBlowpipe", "KingsBarrage", "Chinchompas", "RingOfSuffering", "Salamanders", "SerpentineHelm", "RingOfEndurance", "AmuletOfBloodFury", "GiantEggSac", "SulphurNagua", "UndeadDruids", "SkeletalWyvern", "Wyrms", "CamdozaalGolems", "ShiloCart", "CountDraynor", "SirVyvin", "SirRenitee", "PlayerHitSounds", "PluginPerfCommand", "NpcRivalries", "ForgottenFourRewards", "Asyff", "LostProperty", "Bonecrusher", "AshSanctifier", "BladeOfSaeldor", "BowOfFaerdhinen", "AncientSceptre", "ShadowflameQuadrant", "FangOfTheHound", "ChaosFanatic", "ElderChaosDruid", "DerangedArchaeologist", "ScenerySearch", "EscapeCrystal", "ChaosElemental", "CrazyArchaeologist", "ImbuedHeart", "AmuletOfChemistry", "BrimstoneRing", "EnchantedBolts", "HomeTeleports", "Altars", "EventScheduler", "SeasonalRares", "DormantNpcs", "Patchy", "TindelMarchant", "EliteVoidKnight", "ItemStyles", "OpenableItems", "OrnamentKits", "SteelKeyRing", "MasterScrollBook", "TransformationRings", "RingOfShadows", "AncientRingCrafting", "CircletOfWater", "ElementalTomes", "FerociousGloves", "BoltPouch", "VenatorBow", "ToxicStaffOfTheDead", "SanguinestiStaff", "WarpedSceptre", "ZoryasTome", "MultiCombatApi", "GameUpdate", "FishingCrane", "HolidayRewards", "TonalzticsOfRalos", "GeDecanters", "BarnabyFerry", "PharaohsSceptre", "ArcheryCompetition", "HolidayToys", "Elvarg", "WebweaverBow", "TumekensShadow", "RevenantWeapons", "Obligator", "LithicSceptre", "EyeOfAyak", "RingOfElements", "DragonfireShield", "AccursedSceptre", "GiantMole", "Trident", "Levers", "Music", "MakeOverMage", "GolemCrafting", "DisplayName", "PlayerCommands", "Makeover", "Bonds", "HardcoreWorld", "Ironman", "CreatureCreation", "TzhaarFightPits", "DemonicGorillas", "IntelligenceGathering", "StealingArtefacts", "KalphiteQueen", "Canoes", "LocTeleports", "GnomeRestaurant", "Ferries", "CrystalSinging", "CrystalArmour", "RatBoneWeapons", "KeyChests", "DizanasQuiver", "ScytheOfVitur", "Shades of Mort'ton", "CorporealBeast", "TzhaarFightCaves", "DagannothKings", "WildernessChests", "PartyRoom", "ThermonuclearSmokeDevil", "ShellbaneGryphon", "Revenants", "TheMess", "Sarachnis", "AdventurePaths", "ImpetuousImpulses", "TroubleBrewing", "Skotizo", "BalloonTransport", "TzHaarKetRak", "MadAngel", "RunePouch", "GrotesqueGuardians", "TormentedDemons", "Kraken", "Leviathan", "EquipmentEffects", "GnomeBall", "Gravestones", "StrangePlant", "DrJekyll", "Sorceress's Garden", "FishingTrawler", "AlchemicalHydra", "Zalcano", "NpcDialogues", "PvpMode", "Amoxliatl", "Osten", "PyramidPlunder", "VolcanicMine", "Vardorvis", "Rogues' Den", "MageTrainingArena", "Scurrius", "Zulrah", "TaiBwoWannaiCleanup", "DukeSucellus", "Inferno", "AbyssalSire", "KillStreaks", "TempleTrekking", "BrimhavenAgilityArena", "The Whisperer", "PhantomMuspah", "Quetzals", "DiaryRewards", "ArceuusLibrary", "MasteringMixology", "Vorkath", "GemstoneCrab", "BarbarianAssault", "Yama", "WildernessBosses", "Hueycoatl", "Araxxor", "RoyalTitans", "HallowedSepulchre", "StorageItems", "Nightmare", "Tempoross", "DoomOfMokhaiotl", "ChuggingBarrel", "Gauntlet", "Pets", "SaveHistory", "KeldagrimMinecarts", "ManagingMiscellania", "BirthdayAnniversaryEvents", "EasterEvents", "GoblinBook", "LovakengjMinecarts", "Tutors", "HalloweenEvents", "Colosseum", "KourendTravelItems", "ChristmasDinner", "ChampionsChallenge", "GiantsFoundry", "ReadingBooks", "LootKeys", "LootingBag", "BlastFurnace", "Nightmare Zone", "Mimic", "Camdozaal", "RogueTrader", "Nex", "Forestry", "BarbarianTraining", "BountyHunter", "ClanWars", "Clans", "ForestryMembers", "OfflineQuestHelper", "RandomEvents", "SpecialAttacks", "ChambersOfXeric", "FracturedArchive", "GuardiansOfTheRift", "TheatreOfBlood", "TombsOfAmascut", "MaggotKing", "MoonsOfPeril", "Wintertodt", "LastManStanding", "LeagueMode", "SoulWars", "FreeToPlay", "Characters", "FreeMovement", "Elemental Spells", "Autosave", "JsonPlayerPersistence", "SqlitePlayerPersistence", "IndexedDbPlayerPersistence", "NpcSpawns", "ItemDefinitionLoader", "DefinitionArchives", "CacheEditorCatalog", "CacheEditorAuthoring", "EditModeApi", "ProceduralRegionStream", "CastleWars", "Gertrude"}
	if len(loaded) != len(want) {
		t.Fatalf("Loaded() = %v, want %v", loaded, want)
	}
	for i, name := range want {
		if loaded[i] != name {
			t.Fatalf("Loaded() = %v, want %v", loaded, want)
		}
	}
}

func TestNewPluginHubSwitchDisablesDateMinutes(t *testing.T) {
	// A world.json switch turning DateMinutes off keeps it out of
	// the loaded set, and the hub logs it as disabled. AdminCommands,
	// BankBooths, Doors, Ladders, LumbridgeGuide, Shopkeepers, WildernessDitch, WornWeights,
	// Crafting, Woodcutting, Fishing, Mining, Cooking and Smithing (no switches)
	// still load (AdminCommands first; BankBooths second, between
	// AdminCommands and LumbridgeGuide; NpcDrops (phase 50, no
	// members flag) between LumbridgeGuide and Shopkeepers;
	// Shopkeepers between NpcDrops and SpellTeleports (phase 51,
	// no members flag); SpellTeleports between Shopkeepers and
	// the phase-45 standard-book effects
	// (Standard Bindings, Standard Curses, Freezes, TeleBlock,
	// ElementalStaves), which load between SpellTeleports and
	// Wilderness; Wilderness between the standard-book effects
	// and WildernessDitch; EnchantJewellery between WornWeights and
	// Fishing; Fishing between EnchantJewellery and Mining;
	// Smithing after Crafting, Quests (phase 68) last);
	// GracefulOutfit stays gated out of the free world.
	// Crafting loads between Cooking and Smithing.
	var buf bytes.Buffer
	hub, err := newPluginHub(&config.World{Plugins: map[string]bool{"DateMinutes": false}}, log.New(&buf, "", 0), nil)
	if err != nil {
		t.Fatalf("newPluginHub: %v", err)
	}
	want := []string{"BankBooths", "CollectionLog", "WaterSources", "Doors", "Dragons", "ArceuusQuestLock", "Ladders", "EdgevilleDungeon", "LumbridgeGuide", "Food", "Potions", "NpcDrops", "Pickable", "Windmill", "PlayerBots", "StressTestBots", "AdminCommands", "Settings", "ShantayPass", "Shopkeepers", "SideJournalDefaults", "SpellTeleports", "Standard Bindings", "Standard Curses", "Freezes", "TeleBlock", "ElementalStaves", "BeginnerTreasureTrails", "CasketRewardScreen", "ClueCapacity", "Wilderness", "WildernessDitch", "WorldAdmin", "WornWeights", "XpReward", "Hans", "Emotes", "QuestRewardLamps", "EnchantJewellery", "Fishing", "Mining", "ChampionsGuild", "CooksGuild", "CraftingGuild", "MiningGuild", "Prayer", "Woodcutting", "Firemaking", "Karamja", "Runecrafting", "ShootingStars", "AgentMcp", "Cooking", "Crafting", "DuelArena", "DuelStaking", "GiantLairs", "GrandExchange", "DraynorGuardTree", "McGruborsWood", "Misthalin", "FeroxEnclave", "WildernessRemainder", "DeathsOffice", "CombatAchievements", "EquipmentStats", "Darkness", "Tanning", "AlKharidGate", "StrayDogs", "HighwaymanToll", "BrokenItems", "Smithing", "Quests", "IgnoreList", "Trading", "WasdCamera", "AlchemyWarningThreshold", "BossKillCount", "CloseButtons", "LoginTips", "StaffCrowns", "Poison Timer", "Freeze Timer", "MaxHitThreshold", "AntiDragDelay", "Vengeance Timer", "LootTracker", "CameraShake", "AcceptAid", "RunAutoEnable", "TabFilters", "Notifications", "WelcomeScreen", "Buff Bar Start", "SkillGuide", "ValueWarnings", "ScreenHighlight", "BankPin", "Commands", "Grouping", "FriendsList", "SetSkillLevel", "WorldMapPosition", "Hitpoints XP Rate", "World Map Players", "SideChannels", "ReportAbuse", "ItemsKeptOnDeath", "DestroyItem", "MinigameTeleports", "ActivityAdviser", "TeleportInterface", "Teleports", "SkillLevelUp", "BossHud", "Buff Timers", "BankSpace", "PriceChecker", "CustomShops", "MaxHitsInterface", "Omnishop", "RottenPotato", "WarningScreens", "MuseumEntrance", "CommemorativePlaques", "MessageScrolls", "LockedDoors", "MonkeySpeak", "AliLeafletDropper", "PopoutPanel", "BankTutorial", "Catablepon", "CustomAnimations", "Imps", "BryophytasStaff", "DistantWorld", "RespawnPoints", "BankSettings", "NpcChatter", "CustomSprites", "GroundItemsEditor", "MapEditorCommands", "AccountManagement", "GroupIronman", "GroupStorage", "DyeMixing", "FlatArmour", "FarmingShed", "SpellbookSublist", "StreakInfo", "Karim", "GoblinMail", "AvasAccumulator", "BananaTree", "PvpTutorial", "RisingSunInn", "SkullPrevention", "ClickTeleport", "TrainingSkeleton", "Spade", "AttackDummies", "Baraek", "MartinThwait", "Chronicle", "Emblems", "EmptyContainers", "Chests", "Bartenders", "Signposts", "PlayerOnlineTimer", "Monster Inspect", "AggressionToggle", "SaveEvents", "Retribution", "PvpStatistics", "ExactMoveCommand", "HeadbarColourCommands", "TableItems", "Wyson", "WineOfZamorak", "DairyCow", "BerryBushes", "NoteExchange", "RejuvenationPool", "MultiHitWeapons", "MaxGear", "Brutus", "BankDepositBooth", "Apothecary", "AnimationStalls", "CamdozaalGolems", "CountDraynor", "PlayerHitSounds", "PluginPerfCommand", "LostProperty", "ScenerySearch", "EscapeCrystal", "HomeTeleports", "Altars", "EventScheduler", "SeasonalRares", "ItemStyles", "OpenableItems", "OrnamentKits", "SteelKeyRing", "TransformationRings", "MultiCombatApi", "GameUpdate", "HolidayRewards", "HolidayToys", "Elvarg", "Levers", "Music", "MakeOverMage", "DisplayName", "PlayerCommands", "Makeover", "Bonds", "HardcoreWorld", "Ironman", "Canoes", "LocTeleports", "CorporealBeast", "WildernessChests", "PartyRoom", "AdventurePaths", "EquipmentEffects", "Gravestones", "NpcDialogues", "PvpMode", "KillStreaks", "DoomOfMokhaiotl", "Pets", "SaveHistory", "BirthdayAnniversaryEvents", "EasterEvents", "Tutors", "HalloweenEvents", "ChristmasDinner", "LootKeys", "Camdozaal", "Forestry", "ClanWars", "Clans", "OfflineQuestHelper", "RandomEvents", "SpecialAttacks", "LastManStanding", "FreeToPlay", "Characters", "FreeMovement", "Elemental Spells", "Autosave", "JsonPlayerPersistence", "SqlitePlayerPersistence", "IndexedDbPlayerPersistence", "NpcSpawns", "ItemDefinitionLoader", "DefinitionArchives", "CacheEditorCatalog", "CacheEditorAuthoring", "EditModeApi", "ProceduralRegionStream"}
	loaded := hub.Loaded()
	if len(loaded) != len(want) {
		t.Fatalf("Loaded() = %v, want %v", loaded, want)
	}
	for i, name := range want {
		if loaded[i] != name {
			t.Fatalf("Loaded() = %v, want %v", loaded, want)
		}
	}
	if !strings.Contains(buf.String(), "disabled=") {
		t.Errorf("hub log %q does not report the disabled plugin", buf.String())
	}
}

func TestInstallPluginWorldSeamsEmitsProcess(t *testing.T) {
	var processCalls int
	var core *plugins.Core
	hub := plugins.NewHub([]plugins.Plugin{{
		Name: "Recorder",
		Register: func(api *plugins.Api) {
			core = api.Core()
			api.OnPlayerProcess(func(*plugins.PlayerProcessEvent) { processCalls++ })
		},
	}}, plugins.HubOptions{})
	hub.Load()
	if core == nil {
		t.Fatal("Register did not run: no Core captured")
	}

	spawn := game.Location{X: 3200, Y: 3200, Z: 0}
	world := game.NewWorld(spawn)
	installPluginWorldSeams(hub, world)
	if world.Hooks.PlayerProcess == nil {
		t.Fatal("PlayerProcess hook not installed")
	}
	// The cycle source reads the world's process cycle.
	if got := core.Cycle(); got != 0 {
		t.Fatalf("cycle before any tick = %d, want 0", got)
	}
	p := game.NewPlayer("recorder", spawn)
	world.QueueAddPlayer(p)
	world.Process()
	if processCalls != 1 {
		t.Fatalf("processCalls = %d, want 1", processCalls)
	}
	if got := core.Cycle(); got != 1 {
		t.Fatalf("cycle after one tick = %d, want 1", got)
	}
}

package main

import (
	"log"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	// Compiled-in content packages. Each blank import runs the
	// package's init, which registers its plugin value with the
	// hub's default registry (plugins.Register). Adding a ported
	// content piece to the server is adding one import line here;
	// removing one is deleting it. There is no file discovery: Go
	// has no dynamic plugin loading, so registration is
	// compile-time by design (see internal/plugins/doc.go).
	_ "osrs-go-server/internal/content/achievementdiaries"
	_ "osrs-go-server/internal/content/admincommands"
	_ "osrs-go-server/internal/content/agentmcp"
	_ "osrs-go-server/internal/content/agilitydispenser"
	"osrs-go-server/internal/content/areas"
	_ "osrs-go-server/internal/content/bank"
	_ "osrs-go-server/internal/content/barrows"
	_ "osrs-go-server/internal/content/boltenchanting"
	"osrs-go-server/internal/content/castlewars"
	_ "osrs-go-server/internal/content/cerberus"
	_ "osrs-go-server/internal/content/charterships"
	"osrs-go-server/internal/content/collectionlog"
	"osrs-go-server/internal/content/combatachievements"
	_ "osrs-go-server/internal/content/construction"
	"osrs-go-server/internal/content/consumables"
	_ "osrs-go-server/internal/content/cooking"
	_ "osrs-go-server/internal/content/crafting"
	_ "osrs-go-server/internal/content/craftingspells"
	_ "osrs-go-server/internal/content/dateminutes"
	_ "osrs-go-server/internal/content/desert"
	_ "osrs-go-server/internal/content/doors"
	_ "osrs-go-server/internal/content/dragons"
	_ "osrs-go-server/internal/content/drakansmedallion"
	"osrs-go-server/internal/content/duelarena"
	_ "osrs-go-server/internal/content/dwarfcannon"
	"osrs-go-server/internal/content/eagletransport"
	_ "osrs-go-server/internal/content/ectofuntus"
	_ "osrs-go-server/internal/content/edgevilledungeon"
	_ "osrs-go-server/internal/content/enchantjewellery"
	_ "osrs-go-server/internal/content/entrana"
	_ "osrs-go-server/internal/content/equipmentstats"
	_ "osrs-go-server/internal/content/fairyrings"
	_ "osrs-go-server/internal/content/firemaking"
	_ "osrs-go-server/internal/content/fishing"
	_ "osrs-go-server/internal/content/fletching"
	_ "osrs-go-server/internal/content/giantlairs"
	_ "osrs-go-server/internal/content/gnomegliders"
	_ "osrs-go-server/internal/content/godwars"
	_ "osrs-go-server/internal/content/gracefuloutfit"
	_ "osrs-go-server/internal/content/grandexchange"
	_ "osrs-go-server/internal/content/grandtreedoors"
	_ "osrs-go-server/internal/content/greegrees"
	"osrs-go-server/internal/content/guilds"
	_ "osrs-go-server/internal/content/herblore"
	_ "osrs-go-server/internal/content/hunter"
	_ "osrs-go-server/internal/content/interfaces"
	_ "osrs-go-server/internal/content/jewellery"
	"osrs-go-server/internal/content/karamja"
	_ "osrs-go-server/internal/content/kingblackdragon"
	_ "osrs-go-server/internal/content/ladders"
	_ "osrs-go-server/internal/content/lumbridgeguide"
	_ "osrs-go-server/internal/content/lunar"
	_ "osrs-go-server/internal/content/magearena"
	_ "osrs-go-server/internal/content/magiccarpets"
	_ "osrs-go-server/internal/content/mining"
	_ "osrs-go-server/internal/content/museum"
	_ "osrs-go-server/internal/content/npcdrops"
	_ "osrs-go-server/internal/content/pestcontrol"
	_ "osrs-go-server/internal/content/pickable"
	_ "osrs-go-server/internal/content/playerbots"
	_ "osrs-go-server/internal/content/prayer"
	_ "osrs-go-server/internal/content/prayerunlocks"
	_ "osrs-go-server/internal/content/questrewardlamps"
	_ "osrs-go-server/internal/content/quests"
	_ "osrs-go-server/internal/content/ralosrise"
	_ "osrs-go-server/internal/content/runecrafting"
	_ "osrs-go-server/internal/content/sailing"
	_ "osrs-go-server/internal/content/sawmill"
	_ "osrs-go-server/internal/content/seekingarrows"
	_ "osrs-go-server/internal/content/settings"
	"osrs-go-server/internal/content/shantaypass"
	_ "osrs-go-server/internal/content/shootingstars"
	_ "osrs-go-server/internal/content/shopkeepers"
	_ "osrs-go-server/internal/content/shortcuts"
	_ "osrs-go-server/internal/content/sidejournaldefaults"
	_ "osrs-go-server/internal/content/skillcapes"
	_ "osrs-go-server/internal/content/slayer"
	_ "osrs-go-server/internal/content/slayertower"
	"osrs-go-server/internal/content/smallbatch"
	_ "osrs-go-server/internal/content/smalls"
	_ "osrs-go-server/internal/content/smithing"
	_ "osrs-go-server/internal/content/spellteleports"
	_ "osrs-go-server/internal/content/spirittrees"
	_ "osrs-go-server/internal/content/standardeffects"
	_ "osrs-go-server/internal/content/taverleydungeon"
	_ "osrs-go-server/internal/content/tearsofguthix"
	_ "osrs-go-server/internal/content/toxicblowpipe"
	"osrs-go-server/internal/content/treasuretrails"
	_ "osrs-go-server/internal/content/tutorialisland"
	"osrs-go-server/internal/content/upstreamdelta"
	_ "osrs-go-server/internal/content/warriorsguild"
	_ "osrs-go-server/internal/content/wilderness"
	_ "osrs-go-server/internal/content/wildernessditch"
	_ "osrs-go-server/internal/content/woodcutting"
	_ "osrs-go-server/internal/content/worldadmin"
	_ "osrs-go-server/internal/content/wornweights"
	_ "osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// newPluginHub builds the plugin hub from the compiled-in content
// registry and the world definition, and loads it: dependency
// ordering, config-declaration validation, switches, and
// members-gating all run inside Load, in TS loadFromDirectory
// order (PluginManager.ts:681-793). It runs before the world is
// built, as TS loads plugins before GameBuilder constructs the
// game; plugin Register functions are attach-only, so nothing
// they do needs the world to exist yet. A nil worldDef loads with
// no switches and no plugin config (tests only).
//
// defs carries the loaded cache definitions (nil in NoCache mode
// and in tests): content tables that resolve gameval names
// against the cache — Woodcutting's — must be installed before
// Load (see installWoodcuttingTables). A table load failure
// fails the boot. Callers pass the defs loaded by
// loadDefinitions, which buildServer runs before this call.
//
// The legacy whole-list disabledPlugins form is NOT honored: the
// config package does not carry it (see config.World), so there
// is nothing to feed HubOptions.DefaultEnabled with. The hub
// supports the form (plugins.ParseDisabledPlugins) for when a
// future config change surfaces it.
func newPluginHub(worldDef *config.World, logger *log.Logger, defs *cache.CacheDefinitions) (*plugins.Hub, error) {
	opts := plugins.HubOptions{Logger: logger}
	if worldDef != nil {
		opts.Switches = worldDef.Plugins
		opts.PluginConfig = worldDef.PluginConfig
		opts.MembersWorld = worldDef.MembersWorld
	}
	hub := plugins.NewHub(plugins.DefaultPlugins(), opts)
	// Global world tags before any table install reads
	// them (Phase 203 gap fix).
	installGlobalWorldTags(worldDef)
	// Engine-consumed attribute keys register before plugin loads
	// (see attributewiring.go): content ports of MakeOverMage /
	// Settings re-register the same keys with the same defaults.
	registerEngineAttributeKeys(logger)
	if err := installWoodcuttingTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installFletchingTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installFishingTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installCookingTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installCraftingTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installMiningTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installSmithingTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installPrayerTables(worldDef, defs); err != nil {
		return nil, err
	}
	// Prayer cluster (Phase 64): BoneAltars rides
	// installPrayerTables; Ectofuntus, Ralos' Rise, and
	// PrayerUnlocks install their own tables (BarbarianPyres
	// rides installFiremakingTables).
	if err := installEctofuntusTables(defs); err != nil {
		return nil, err
	}
	if err := installRalosRiseTables(defs); err != nil {
		return nil, err
	}
	if err := installPrayerUnlocksTables(defs); err != nil {
		return nil, err
	}
	if err := installFiremakingTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installSlayerTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installHerbloreTables(worldDef, defs); err != nil {
		return nil, err
	}
	// Arceuus (Phase 63): the AKD lock's spell-name
	// resolver + Death Charge varbit resolver.
	installArceuusResolvers(defs)
	// Quests (Phase 68): the cache quest table.
	if err := installQuestTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installThievingTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installFarmingTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installAgilityTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installRunecraftingTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installConstructionTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installHunterTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installSailingTables(worldDef, defs); err != nil {
		return nil, err
	}
	// Phase 66 leftovers: AgilityDispenser, CraftingSpells,
	// and ShootingStars tables + members flags
	// (BoltEnchanting needs no tables).
	if err := installLeftoversTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installDoorsCatalog(defs); err != nil {
		return nil, err
	}
	// Consumables (Phase 69): Food + Potions tables and
	// the Dragons family id sets.
	if err := installConsumablesTables(worldDef, defs); err != nil {
		return nil, err
	}
	if err := installDragonsTables(defs); err != nil {
		return nil, err
	}
	// King Black Dragon (Phase 114): the KBD NPC id set.
	if err := installKingBlackDragonTables(defs); err != nil {
		return nil, err
	}
	// Cerberus (Phase 138): cache-resolved boss tables.
	if err := installCerberusTables(defs); err != nil {
		return nil, err
	}
	// Duel Arena (Phase 115): cache ids, members flag, duel zone.
	if err := installDuelArenaTables(worldDef, defs); err != nil {
		return nil, err
	}
	installEnchantJewellery(worldDef)
	installSettingsTables(worldDef, defs)
	// Achievement diaries (Phase 75): diary data + Emotes /
	// XpReward cache definitions.
	if err := installAchievementDiariesTables(worldDef, defs); err != nil {
		return nil, err
	}
	// SkillCapes (Phase 89): cache definitions for gameval,
	// worn-submenu and item-name lookups.
	installSkillCapesTables(defs)
	// Karamja + Brimhaven Dungeon (Phase 108): cache
	// definitions for Saniboch / varbit / loc id resolution.
	castlewars.SetFoodChecker(consumables.IsFoodItem)
	castlewars.SetDefinitions(defs)
	castlewars.SetMembersWorld(worldDef.MembersWorld)
	karamja.SetDefinitions(defs)
	// Areas batch 1 (Phase 120): cache definitions for Drew /
	// grinder / guard-tree / rock-slide gameval resolution.
	areas.SetDefinitions(defs)
	// Treasure Trails (Phase 109): cache definitions for the
	// clue-helper catalogue.
	treasuretrails.SetDefinitions(defs)
	// Combat Achievements (Phase 130): cache definitions for
	// task/tier/monster enum + struct reads.
	combatachievements.SetDefinitions(defs)
	// Collection Log (Phase 138): cache definitions for
	// tab/category struct reads.
	collectionlog.SetDefinitions(defs)
	// Eagle transport (Phase 138): cache definitions for
	// gameval id resolution.
	eagletransport.SetDefinitions(defs)
	// Upstream delta batch 1 (Phase 139): cache definitions
	// for flat-armour gamevals / shed / streak / scenery ids.
	upstreamdelta.SetDefinitionsC(defs)
	// Upstream delta batch 2 (Phase 140): plaque/alpaca/
	// varbit gamevals + MuseumEntrance members flag.
	upstreamdelta.SetDefinitionsBatch2C(defs)
	// Upstream delta batch 3 (Phase 141): popout/bank-
	// tutorial/Peter varbit gamevals.
	upstreamdelta.SetDefinitionsBatch3C(defs)
	// Upstream delta batch 4 (Phase 142): pet-fish/basalt/
	// sailors gamevals, custom-animation graphic validation,
	// npc-contact/kill-log/disease gamevals.
	upstreamdelta.SetDefinitionsBatch4A(defs)
	upstreamdelta.SetDefinitionsBatch4B(defs)
	upstreamdelta.SetDefinitionsBatch4C(defs)
	// Upstream delta batch 5 (Phase 143): distant-world /
	// taxidermist gamevals, members flags for respawn-point
	// gates and potion-storage deposits.
	upstreamdelta.SetDefinitionsBatch5B(defs)
	upstreamdelta.SetDefinitionsBatch5C(defs)
	// Upstream delta batch 6 (Phase 144): Shilo furnace /
	// chatter gamevals, vineyard busy varbit + pick seq.
	upstreamdelta.SetDefinitionsBatch6A(defs)
	upstreamdelta.SetDefinitionsBatch6B(defs)
	// Upstream delta batch 7 (Phase 145): KnightWaves
	// varbit, EchoBosses roles, Leechfin item gamevals.
	upstreamdelta.SetDefinitionsBatch7A(defs)
	upstreamdelta.SetDefinitionsBatch7B(defs)
	upstreamdelta.SetDefinitionsBatch7C(defs)
	// Upstream delta batch 8 (Phase 147): GroupIronman
	// unlock enum, GroupStorage shared-bank ids,
	// DeadmanMode varbit.
	upstreamdelta.SetDefinitionsBatch8A(defs)
	upstreamdelta.SetDefinitionsBatch8B(defs)
	upstreamdelta.SetDefinitionsBatch8C(defs)
	// Small batch (Phase 185): shadow-realm varbit + Ava's
	// interference gameval resolution.
	smallbatch.SetCacheDefinitions(defs)
	if worldDef != nil {
		// MultiCombatApi (Phase 193): public multi-combat
		// zone bounds for the content endpoint.
		bounds := []map[string]int{}
		for _, boundary := range worldDef.ZoneBoundaries()["multi-combat"] {
			bounds = append(bounds, map[string]int{
				"minX": boundary.MinX, "maxX": boundary.MaxX,
				"minY": boundary.MinY, "maxY": boundary.MaxY,
				"z": boundary.Z,
			})
		}
		smallbatch.SetMultiCombatBounds(bounds)
	}
	if worldDef != nil {
		upstreamdelta.SetBatch8BMembersWorld(worldDef.MembersWorld)
	}
	if worldDef != nil {
		upstreamdelta.SetBatch5BMembersWorld(worldDef.MembersWorld)
		upstreamdelta.SetBatch5CMembersWorld(worldDef.MembersWorld)
	}
	if worldDef != nil {
		upstreamdelta.SetBatch2BMembersWorld(worldDef.MembersWorld)
	}
	if tables, err := upstreamdelta.LoadNpcsBFromCache(defs); err == nil {
		upstreamdelta.SetNpcsBTables(tables)
	}
	// Grand Exchange (Phase 90): cache definitions for
	// validItem / isMembers / item-set enums, and the
	// members-world flag for offer slots.
	installGrandExchangeTables(worldDef, defs)
	// Guilds (Phase 99): the Mining Guild inner doors read
	// the members-world flag.
	if worldDef != nil {
		guilds.SetMembersWorld(worldDef.MembersWorld)
		// Shantay Pass (Phase 107): the pass-purchase
		// conditions read the members-world flag.
		shantaypass.SetMembersWorld(worldDef.MembersWorld)
		// Treasure Trails (Phase 109): capacity/vessel gates.
		treasuretrails.SetMembersWorld(worldDef.MembersWorld)
	}
	hub.Load()
	return hub, nil
}

// installPluginWorldSeams wires the hub to the built world: the
// cycle source Core.Cycle() reads, and the per-tick player-process
// emit behind WorldHooks.PlayerProcess (TS: emitPlayerProcess,
// World.ts:1372). The emit's event carries no cycle, as in TS;
// content reads the cycle through Core.Cycle().
func installPluginWorldSeams(hub *plugins.Hub, world *game.World) {
	if hub == nil || world == nil {
		return
	}
	duelarena.SetRegionManager(world.RegionManager())
	smallbatch.SetRegionManager(world.RegionManager())
	eagletransport.SetRegions(world.RegionManager())
	upstreamdelta.SetBatch2ARegion(world.RegionManager())
	upstreamdelta.SetBatch2AOnlinePlayers(func() []*game.Player {
		return world.Players().All()
	})
	// Upstream delta batch 4 (Phase 142): anchoring landing
	// tiles, Baba Yaga exit blocked-check/house lookup.
	upstreamdelta.SetBatch4ARegion(world.RegionManager())
	upstreamdelta.SetBatch4BRegion(world.RegionManager())
	upstreamdelta.SetBatch4BNpcs(world.NPCs().All)
	// Upstream delta batch 5 (Phase 143): imp landing tiles,
	// distant-world coverage, viking guard discovery.
	upstreamdelta.SetBatch5ARegion(world.RegionManager())
	upstreamdelta.SetBatch5AOnlinePlayers(func() []*game.Player {
		return world.Players().All()
	})
	upstreamdelta.SetBatch5ANpcs(world.NPCs().All)
	upstreamdelta.SetBatch5BRegion(world.RegionManager())
	upstreamdelta.SetBatch5BPlayers(func() []*game.Player {
		return world.Players().All()
	})
	upstreamdelta.SetBatch5BNpcs(world.NPCs().All)
	upstreamdelta.SetBatch5CNpcs(world.NPCs().All)
	// Upstream delta batch 6 (Phase 144): chatter discovery
	// over active NPCs/regions, hydra tile-effect viewers.
	upstreamdelta.SetBatch6AActiveNpcs(world.ActiveNPCsForUpdate)
	upstreamdelta.SetBatch6ALocationActive(world.IsLocationActive)
	upstreamdelta.SetBatch6BOnlinePlayers(func() []*game.Player {
		return world.Players().All()
	})
	// Upstream delta batch 8 (Phase 147): group messages,
	// storage session holder checks.
	upstreamdelta.SetBatch8AOnlinePlayers(func() []*game.Player {
		return world.Players().All()
	})
	upstreamdelta.SetBatch8BOnlinePlayers(func() []*game.Player {
		return world.Players().All()
	})
	// Castle Wars bots (Phase 151 slice 3): sessionless IsBot
	// factory, despawn and world player list, the
	// playerbotswiring precedent. Bots spawn only for the
	// seedBots dev config or a Lanthus practice join.
	castlewars.SetBotSeams(func(username string, loc game.Location) *game.Player {
		bot := game.NewPlayer(username, loc)
		bot.IsBot = true
		bot.DisplayName = username
		if castleWarsBotItemDefs != nil {
			bot.SetItemDefinitions(castleWarsBotItemDefs)
		}
		if hub != nil {
			bot.EmitCustomEvent = hub.EmitCustomEvent
		}
		world.QueueAddPlayer(bot)
		return bot
	}, func(p *game.Player) {
		if p != nil && p.IsRegistered() {
			world.QueueRemovePlayer(p.GetIndex())
		}
	}, world.Players().All)
	hub.SetCycleSource(world.ProcessCycle)
	hub.SetWorldPlayersSource(world.Players().All)
	hub.SetWorldNPCsSource(world.NPCs().All)
	hub.SetActiveRegionSnapshotSource(world.ActiveRegionSnapshot)
	world.Hooks.OnActiveRegionsUpdated = func(snapshot game.ActiveRegionSnapshot) {
		hub.EmitActiveRegionsUpdated(snapshot)
	}
	world.Hooks.OnPlayerMapSquareChange = func(p *game.Player, previous, location game.Location) {
		hub.EmitPlayerMapSquareChange(&plugins.PlayerMapSquareChangeEvent{Player: p, Previous: previous, Location: location})
	}
	world.Hooks.PlayerProcess = func(p *game.Player, cycle int64) {
		_ = cycle // See above: the event carries no cycle.
		hub.EmitPlayerProcess(&plugins.PlayerProcessEvent{Player: p})
	}
}

// castleWarsBotItemDefs is threaded in by server.go once the
// adapter's item definition source exists (installPluginWorldSeams
// runs before it); the spawn closure above reads it per bot.
var castleWarsBotItemDefs game.ItemDefinitionSource

func installCastleWarsBotItemDefinitions(itemDefs game.ItemDefinitionSource) {
	castleWarsBotItemDefs = itemDefs
}

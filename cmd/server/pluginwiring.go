package main

import (
	"log"

	"tsps-go/internal/cache"
	"tsps-go/internal/config"
	// Compiled-in content packages. Each blank import runs the
	// package's init, which registers its plugin value with the
	// hub's default registry (plugins.Register). Adding a ported
	// content piece to the server is adding one import line here;
	// removing one is deleting it. There is no file discovery: Go
	// has no dynamic plugin loading, so registration is
	// compile-time by design (see internal/plugins/doc.go).
	_ "tsps-go/internal/content/achievementdiaries"
	_ "tsps-go/internal/content/admincommands"
	_ "tsps-go/internal/content/agentmcp"
	_ "tsps-go/internal/content/agilitydispenser"
	"tsps-go/internal/content/areas"
	_ "tsps-go/internal/content/bank"
	_ "tsps-go/internal/content/barrows"
	_ "tsps-go/internal/content/boltenchanting"
	"tsps-go/internal/content/castlewars"
	_ "tsps-go/internal/content/cerberus"
	_ "tsps-go/internal/content/charterships"
	"tsps-go/internal/content/collectionlog"
	"tsps-go/internal/content/combatachievements"
	_ "tsps-go/internal/content/construction"
	"tsps-go/internal/content/consumables"
	_ "tsps-go/internal/content/cooking"
	_ "tsps-go/internal/content/crafting"
	_ "tsps-go/internal/content/craftingspells"
	_ "tsps-go/internal/content/dateminutes"
	_ "tsps-go/internal/content/desert"
	_ "tsps-go/internal/content/doors"
	_ "tsps-go/internal/content/dragons"
	"tsps-go/internal/content/duelarena"
	_ "tsps-go/internal/content/dwarfcannon"
	"tsps-go/internal/content/eagletransport"
	_ "tsps-go/internal/content/ectofuntus"
	_ "tsps-go/internal/content/edgevilledungeon"
	_ "tsps-go/internal/content/enchantjewellery"
	_ "tsps-go/internal/content/entrana"
	_ "tsps-go/internal/content/equipmentstats"
	_ "tsps-go/internal/content/fairyrings"
	_ "tsps-go/internal/content/firemaking"
	_ "tsps-go/internal/content/fishing"
	_ "tsps-go/internal/content/fletching"
	_ "tsps-go/internal/content/giantlairs"
	_ "tsps-go/internal/content/gnomegliders"
	_ "tsps-go/internal/content/godwars"
	_ "tsps-go/internal/content/gracefuloutfit"
	_ "tsps-go/internal/content/grandexchange"
	_ "tsps-go/internal/content/grandtreedoors"
	_ "tsps-go/internal/content/greegrees"
	"tsps-go/internal/content/guilds"
	_ "tsps-go/internal/content/herblore"
	_ "tsps-go/internal/content/hunter"
	_ "tsps-go/internal/content/interfaces"
	_ "tsps-go/internal/content/jewellery"
	"tsps-go/internal/content/karamja"
	_ "tsps-go/internal/content/kingblackdragon"
	_ "tsps-go/internal/content/ladders"
	_ "tsps-go/internal/content/lumbridgeguide"
	_ "tsps-go/internal/content/lunar"
	_ "tsps-go/internal/content/magearena"
	_ "tsps-go/internal/content/magiccarpets"
	_ "tsps-go/internal/content/mining"
	_ "tsps-go/internal/content/museum"
	_ "tsps-go/internal/content/npcdrops"
	_ "tsps-go/internal/content/pestcontrol"
	_ "tsps-go/internal/content/pickable"
	_ "tsps-go/internal/content/playerbots"
	_ "tsps-go/internal/content/prayer"
	_ "tsps-go/internal/content/prayerunlocks"
	_ "tsps-go/internal/content/questrewardlamps"
	_ "tsps-go/internal/content/quests"
	_ "tsps-go/internal/content/ralosrise"
	_ "tsps-go/internal/content/runecrafting"
	_ "tsps-go/internal/content/sailing"
	_ "tsps-go/internal/content/sawmill"
	_ "tsps-go/internal/content/seekingarrows"
	_ "tsps-go/internal/content/settings"
	"tsps-go/internal/content/shantaypass"
	_ "tsps-go/internal/content/shootingstars"
	_ "tsps-go/internal/content/shopkeepers"
	_ "tsps-go/internal/content/shortcuts"
	_ "tsps-go/internal/content/sidejournaldefaults"
	_ "tsps-go/internal/content/skillcapes"
	_ "tsps-go/internal/content/slayer"
	_ "tsps-go/internal/content/slayertower"
	_ "tsps-go/internal/content/smalls"
	_ "tsps-go/internal/content/smithing"
	_ "tsps-go/internal/content/spellteleports"
	_ "tsps-go/internal/content/spirittrees"
	_ "tsps-go/internal/content/standardeffects"
	_ "tsps-go/internal/content/taverleydungeon"
	_ "tsps-go/internal/content/tearsofguthix"
	_ "tsps-go/internal/content/toxicblowpipe"
	"tsps-go/internal/content/treasuretrails"
	_ "tsps-go/internal/content/tutorialisland"
	"tsps-go/internal/content/upstreamdelta"
	_ "tsps-go/internal/content/warriorsguild"
	_ "tsps-go/internal/content/wilderness"
	_ "tsps-go/internal/content/wildernessditch"
	_ "tsps-go/internal/content/woodcutting"
	_ "tsps-go/internal/content/worldadmin"
	_ "tsps-go/internal/content/wornweights"
	_ "tsps-go/internal/content/xpreward"
	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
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

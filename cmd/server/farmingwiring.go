package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/farming"
	"osrs-go-server/internal/game"
)

// installFarmingTables resolves the Farming content tables
// against the loaded cache definitions and installs them on
// the registered Farming plugin, plus the members-world flag.
// It runs before hub Load (see newPluginHub): Register builds
// the patch, Tithe and guild registrations from the tables,
// so a call after Load is too late for it. With nil defs
// (NoCache mode) the tables stay uninstalled and every
// Farming handler degrades to a no-op, the same
// no-definitions degradation as the rest of the server; the
// members-world flag is still installed, as it does not
// depend on the cache.
//
// Farming is members-only (Members: true on the plugin) —
// the flag gates the members-only branches as TS does it.
// LoadFromCache never fails: unresolvable names stay -1 and
// the handlers degrade, the Phase 33 table precedent.
func installFarmingTables(worldDef *config.World, defs *cache.CacheDefinitions) error {
	if worldDef != nil {
		farming.SetMembersWorld(worldDef.MembersWorld)
	}
	if defs == nil {
		return nil
	}
	farming.SetTables(farming.LoadFromCache(defs))
	return nil
}

// installFarmingWorldSeams installs the world seams on the
// Farming plugin (the thievingwiring.go precedent): the task
// manager, the world process cycle, the player list (the
// farming tick sweeps tracked players) and the NPC list (the
// Tithe reward shop and the Hespori flower scans). It runs
// after the RegionManager is installed and before the engine
// starts.
func installFarmingWorldSeams(world *game.World) {
	if world == nil {
		return
	}
	farming.SetWorldSeams(world.Tasks(), world.ProcessCycle, world.Players().All, world.NPCs().All)
}

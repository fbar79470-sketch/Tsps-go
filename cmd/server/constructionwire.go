package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/construction"
	"osrs-go-server/internal/game"
)

// installConstructionTables resolves the Construction
// content tables against the loaded cache definitions and
// installs them on the registered Construction plugin, plus
// the members-world flag. It runs before hub Load (see
// newPluginHub): Register builds the hotspot/furniture
// registrations from the tables, so a call after Load is
// too late for it. With nil defs (NoCache mode) the tables
// stay uninstalled and every Construction handler degrades
// to a no-op, the same no-definitions degradation as the
// rest of the server; the members-world flag is still
// installed, as it does not depend on the cache.
//
// Construction is members-only (the plugin exports
// members: true) — the flag gates the members-only
// branches as TS does it. LoadFromCache fails the boot on
// an unresolvable name: the tables must resolve for the
// skill to work at all.
func installConstructionTables(worldDef *config.World, defs *cache.CacheDefinitions) error {
	if worldDef != nil {
		construction.SetMembersWorld(worldDef.MembersWorld)
	}
	if defs == nil {
		return nil
	}
	tables, err := construction.LoadFromCache(defs)
	if err != nil {
		return err
	}
	construction.SetTables(tables)
	return nil
}

// installConstructionWorldSeams installs the world seams on
// the Construction plugin (the farmingwiring.go /
// runecraftingwire.go precedent): the task manager and the
// world process cycle (advert countdowns, loading-screen
// rebuilds, hammer-nails tasks), the players list (advert
// listings, region visits, expelling guests), the region
// manager (house-object clipping) and the object registry
// (house-object click registration). It runs after the
// RegionManager is installed and before the engine starts.
func installConstructionWorldSeams(world *game.World) {
	if world == nil {
		return
	}
	construction.SetWorldSeams(world.Tasks(), world.ProcessCycle, world.Players().All, world.RegionManager(), world.GameObjects())
}

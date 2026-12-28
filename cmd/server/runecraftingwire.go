package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/runecrafting"
	"osrs-go-server/internal/game"
)

// installRunecraftingTables resolves the Runecrafting
// content tables against the loaded cache definitions and
// installs them on the registered Runecrafting plugin, plus
// the members-world flag. It runs before hub Load (see
// newPluginHub): Register builds the talisman Locate
// registrations from the tables, so a call after Load is
// too late for it. With nil defs (NoCache mode) the tables
// stay uninstalled and every Runecrafting handler degrades
// to a no-op, the same no-definitions degradation as the
// rest of the server; the members-world flag is still
// installed, as it does not depend on the cache.
//
// Runecrafting is free-to-play (no Members flag on the
// plugin) — the flag gates only the members-only branches
// (combination runes, the Dark Altar) as TS does it.
// LoadFromCache fails the boot on an unresolvable name:
// the tables must resolve for the skill to work at all.
func installRunecraftingTables(worldDef *config.World, defs *cache.CacheDefinitions) error {
	if worldDef != nil {
		runecrafting.SetMembersWorld(worldDef.MembersWorld)
	}
	if defs == nil {
		return nil
	}
	tables, err := runecrafting.LoadFromCache(defs)
	if err != nil {
		return err
	}
	runecrafting.SetTables(tables)
	return nil
}

// installRunecraftingWorldSeams installs the world seams on
// the Runecrafting plugin (the farmingwiring.go precedent):
// the task manager and the world process cycle (travel
// tasks and the Magic Imbue check). It runs after the
// RegionManager is installed and before the engine starts.
func installRunecraftingWorldSeams(world *game.World) {
	if world == nil {
		return
	}
	runecrafting.SetWorldSeams(world.Tasks(), world.ProcessCycle)
}

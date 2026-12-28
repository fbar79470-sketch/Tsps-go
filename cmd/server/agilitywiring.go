package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/game"
)

// installAgilityTables resolves the Agility content tables
// against the loaded cache definitions and installs them on
// the registered Agility plugin, plus the members-world flag.
// It runs before hub Load (see newPluginHub): Register builds
// the first-click, option-interaction and tile-area
// registrations from the tables, so a call after Load is too
// late for it. With nil defs (NoCache mode) the tables stay
// uninstalled and every Agility handler degrades to a no-op,
// the same no-definitions degradation as the rest of the
// server; the members-world flag is still installed, as it
// does not depend on the cache.
//
// Agility is members-only (Members: true on the plugin) —
// the flag gates the members-only branches as TS does it.
// LoadFromCache never fails: unresolvable names stay -1 and
// the handlers degrade, the Phase 33 table precedent.
func installAgilityTables(worldDef *config.World, defs *cache.CacheDefinitions) error {
	if worldDef != nil {
		agility.SetMembersWorld(worldDef.MembersWorld)
	}
	if defs == nil {
		return nil
	}
	agility.SetTables(agility.LoadFromCache(defs))
	return nil
}

// installAgilityWorldSeams installs the world seams on the
// Agility plugin (the farmingwiring.go precedent): the task
// manager and the world process cycle (the runner's busy
// windows and the lap clock read the cycle). It runs after
// the RegionManager is installed and before the engine
// starts. The ground-item seam (marks and obstacle finds)
// is installed in server.go next to Firemaking's, where the
// ground-item manager lives.
func installAgilityWorldSeams(world *game.World) {
	if world == nil {
		return
	}
	agility.SetWorldSeams(world.Tasks(), world.ProcessCycle)
}

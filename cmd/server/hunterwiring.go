package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/hunter"
	"osrs-go-server/internal/game"
)

// installHunterTables resolves the Hunter content tables
// against the loaded cache definitions and installs them on
// the registered Hunter plugin, plus the members-world flag.
// It runs before hub Load (see newPluginHub): Register builds
// the hook registrations from the tables, so a call after
// Load is too late for it. With nil defs (NoCache mode) the
// tables stay uninstalled and every Hunter handler degrades
// to a no-op, the same no-definitions degradation as the rest
// of the server; the members-world flag is still installed,
// as it does not depend on the cache.
//
// Hunter is members-only (Members: true on the plugin) — the
// flag gates the members-only branches as TS does it.
// LoadFromCache fails the boot on an unresolvable name (the
// Construction precedent): TS fails the load the same way
// (Data.Hunter.js:121-141).
func installHunterTables(worldDef *config.World, defs *cache.CacheDefinitions) error {
	if worldDef != nil {
		hunter.SetMembersWorld(worldDef.MembersWorld)
	}
	if defs == nil {
		return nil
	}
	tables, err := hunter.LoadFromCache(defs)
	if err != nil {
		return err
	}
	hunter.SetTables(tables)
	return nil
}

// installHunterWorldSeams installs the world seams on the
// Hunter plugin (the farmingwiring.go / constructionwire.go
// precedent): the task manager, the world process cycle, the
// player list (the birdhouse sync sweep) and the NPC list,
// the object registry (trap objects register/deregister
// through it) and the NPC spawn queues (impling spawns). It
// runs after the RegionManager is installed and before the
// engine starts.
func installHunterWorldSeams(world *game.World) {
	if world == nil {
		return
	}
	hunter.SetWorldSeams(world.Tasks(), world.ProcessCycle, world.Players().All, world.NPCs().All)
	hunter.SetObjectSeams(world.GameObjects().Register, world.GameObjects().Deregister)
	hunter.SetNpcSpawnSeams(world.QueueAddNPC, func(n *game.NPC) { world.QueueRemoveNPC(n.Index) })
}

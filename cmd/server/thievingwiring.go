package main

import (
	"fmt"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/thieving"
	"osrs-go-server/internal/game"
)

// installThievingTables resolves the Thieving content tables
// against the loaded cache definitions and installs them on
// the registered Thieving plugin, plus the members-world flag.
// It runs before hub Load (see newPluginHub): Register builds
// the pickpocket, stall, and merchant registrations from the
// tables, so a call after Load is too late for it. A table
// load failure fails the boot, matching loadDefinitions: a
// cache whose gameval names do not resolve is a config error,
// not a degradation. With nil defs (NoCache mode) the tables
// stay uninstalled and every Thieving handler degrades to a
// no-op, the same no-definitions degradation as the rest of
// the server; the members-world flag is still installed, as
// it does not depend on the cache.
//
// Thieving is members-only (Members: true on the plugin) —
// the flag gates the members-only branches as TS does it.
func installThievingTables(worldDef *config.World, defs *cache.CacheDefinitions) error {
	if worldDef != nil {
		thieving.SetMembersWorld(worldDef.MembersWorld)
	}
	if defs == nil {
		return nil
	}
	tables, err := thieving.LoadFromCache(defs)
	if err != nil {
		return fmt.Errorf("loading thieving tables: %w", err)
	}
	thieving.SetTables(tables)
	return nil
}

// installThievingWorldSeams installs the world seams on the
// Thieving plugin (the Slayer SetWilderness precedent): the
// task manager fallback, the world process cycle, the
// nearby-NPC lookup for the stall guard lookout, and the
// region manager for the Ardougne doors and the SoulChest
// trap tiles. It runs after the RegionManager is installed
// (the adapters capture it) and before the engine starts.
//
// The nearby-NPC lookup is the Go form of
// World.getNpcsNear (visibility.go:49, unported in Go): the
// NPCs within radius tiles (Chebyshev, same plane) whose
// private area matches the caller's. Nil means no guards
// are ever found (fail-open).
func installThievingWorldSeams(world *game.World) {
	if world == nil {
		return
	}
	npcsNear := func(loc game.Location, radius int, area *game.PrivateArea) []*game.NPC {
		var out []*game.NPC
		for _, npc := range world.NPCs().All() {
			if npc == nil {
				continue
			}
			n := npc.Location()
			if n.Z != loc.Z {
				continue
			}
			if n.X-loc.X > radius || loc.X-n.X > radius || n.Y-loc.Y > radius || loc.Y-n.Y > radius {
				continue
			}
			if npc.PrivateArea() != area {
				continue
			}
			out = append(out, npc)
		}
		return out
	}
	thieving.SetWorldSeams(world.Tasks(), world.ProcessCycle, npcsNear, world.RegionManager())
}

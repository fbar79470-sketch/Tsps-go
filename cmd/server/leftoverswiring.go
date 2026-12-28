package main

import (
	"fmt"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/agilitydispenser"
	"osrs-go-server/internal/content/boltenchanting"
	"osrs-go-server/internal/content/craftingspells"
	"osrs-go-server/internal/content/shootingstars"
	"osrs-go-server/internal/game"
)

// installLeftoversTables resolves the Phase 66 leftovers'
// content tables against the loaded cache definitions and
// installs them on the registered plugins (the
// ralosrisewiring.go shape): AgilityDispenser,
// CraftingSpells, and ShootingStars resolve gameval names
// at Load; BoltEnchanting carries transcribed ids and
// needs no tables. The members-world flag installs on the
// three spell/star plugins that gate on it directly (the
// agilitywiring.go shape). It runs before hub Load (see
// newPluginHub); a table load failure fails the boot.
// With nil defs (NoCache mode) the tables stay
// uninstalled and the handlers degrade, the same
// no-definitions degradation as the rest of the server.
func installLeftoversTables(worldDef *config.World, defs *cache.CacheDefinitions) error {
	if worldDef != nil {
		boltenchanting.SetMembersWorld(worldDef.MembersWorld)
		craftingspells.SetMembersWorld(worldDef.MembersWorld)
		shootingstars.SetMembersWorld(worldDef.MembersWorld)
	}
	if defs == nil {
		return nil
	}
	dispenserTables, err := agilitydispenser.LoadFromCache(defs)
	if err != nil {
		return fmt.Errorf("loading agilitydispenser tables: %w", err)
	}
	agilitydispenser.SetTables(dispenserTables)
	craftingTables, err := craftingspells.LoadFromCache(defs)
	if err != nil {
		return fmt.Errorf("loading craftingspells tables: %w", err)
	}
	craftingspells.SetTables(craftingTables)
	starTables, err := shootingstars.LoadFromCache(defs)
	if err != nil {
		return fmt.Errorf("loading shootingstars tables: %w", err)
	}
	shootingstars.SetTables(starTables)
	return nil
}

// installShootingStarsWorldSeams installs the world seams
// on the ShootingStars plugin (the agilitywiring.go
// precedent): the task manager (the landing schedule and
// mining loops), the world process cycle, and the online
// players enumeration (the landing announcement and the
// star's per-player state). It runs after the world is
// built and before the engine starts.
func installShootingStarsWorldSeams(world *game.World) {
	if world == nil {
		return
	}
	shootingstars.SetWorldSeams(world.Tasks(), world.ProcessCycle, func() []*game.Player {
		return world.Players().All()
	})
}

package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/giantlairs"
	"osrs-go-server/internal/game"
)

// installGiantLairsWiring installs the GiantLairs collision
// seams (Phase 104): RegionManager blocked/canMove for the
// knockback wall stop and growthling free tiles (the Barrows
// precedent), plus the members-world flag for the Combat
// Achievements free-world task.
func installGiantLairsWiring(world *game.World, worldDef *config.World, defs *cache.CacheDefinitions) {
	if worldDef != nil {
		giantlairs.SetMembersWorld(worldDef.MembersWorld)
	}
	if world == nil || world.RegionManager() == nil {
		return
	}
	regions := world.RegionManager()
	giantlairs.SetCollisionSeams(regions.BlockedInArea,
		func(from, to game.Location, area *game.PrivateArea) bool {
			return regions.CanMoveStartInArea(from, to, 1, area)
		})
}

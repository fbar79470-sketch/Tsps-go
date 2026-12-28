package main

import (
	"osrs-go-server/internal/content/magearena"
	"osrs-go-server/internal/game"
)

// installMageArenaWiring installs the Mage Arena collision
// seam (Phase 111): follower spawn-tile and shock-wave drag
// tile checks read the region manager's blocked tiles, as
// upstream getRegionManager().blocked. Without a region
// manager (NoCache) the seam stays nil and tiles read open.
func installMageArenaWiring(world *game.World) {
	if world == nil || world.RegionManager() == nil {
		return
	}
	magearena.SetBlockedSeam(world.RegionManager().BlockedInArea)
}

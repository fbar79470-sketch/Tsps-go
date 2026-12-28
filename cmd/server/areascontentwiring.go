package main

// areascontentwiring.go installs the Areas batch-1 world
// seams (Phase 120): the NPC/player lists the pyramid
// blocks, Burthorpe soldiers and rock-slide footprint read.

import (
	"osrs-go-server/internal/content/areas"
	"osrs-go-server/internal/game"
)

func installAreasContentWiring(world *game.World, membersWorld bool) {
	areas.SetWorldSeams(world.NPCs().All, world.Players().All)
	areas.SetRegions(world.RegionManager())
	areas.SetMembersWorld(membersWorld)
}

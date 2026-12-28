package main

// godwarswiring.go installs the God Wars seams (Phase 91):
// chamber spawn rows from the loaded definition store and the
// world NPC/player lists.

import (
	"osrs-go-server/internal/content/godwars"
	"osrs-go-server/internal/content/upstreamdelta"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
)

func installGodWarsWiring(world *game.World, store *definition.Store) {
	rows := make([]godwars.ChamberSpawn, 0)
	if store != nil {
		for _, spawn := range store.NPCSpawns() {
			rows = append(rows, godwars.ChamberSpawn{ID: spawn.ID, X: spawn.X, Y: spawn.Y, Z: spawn.Z})
		}
	}
	godwars.SetChamberSpawns(rows)
	// Upstream delta batch 5 (Phase 143): DistantWorld
	// spawn index from the loaded definition store.
	if store != nil {
		upstreamdelta.SetBatch5BNpcSpawns(store.NPCSpawns())
	}
	godwars.SetWorldSeams(world.NPCs().All, world.Players().All)
}
